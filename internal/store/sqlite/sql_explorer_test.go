package sqlite_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/traction-analytics/traction/internal/store"
	"github.com/traction-analytics/traction/internal/store/sqlite"
)

// explorerBundle opens a store with two projects in one organization, each
// with its own events.
func explorerBundle(t *testing.T, dbPath string) *store.Bundle {
	t.Helper()
	bundle, err := sqlite.Open(dbPath, t.TempDir())
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = bundle.Close() })

	ctx := context.Background()
	now := time.Now().UTC()
	u := &store.User{ID: "usr_1", Email: "a@test.dev", Name: "A", PasswordHash: "x", CreatedAt: now}
	if err := bundle.Meta.CreateUser(ctx, u); err != nil {
		t.Fatal(err)
	}
	org := &store.Organization{ID: "org_1", Name: "T", Slug: "t", OwnerID: u.ID, PlanTier: store.PlanFree, SubscriptionStatus: "active", CreatedAt: now}
	if err := bundle.Meta.CreateOrganization(ctx, org); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"prj_a", "prj_b"} {
		p := &store.Project{ID: id, OrganizationID: org.ID, Name: id, PublicWriteKey: "pk_" + id, SecretAPIKey: "sk_" + id, CreatedAt: now}
		if err := bundle.Meta.CreateProject(ctx, p); err != nil {
			t.Fatal(err)
		}
		if err := bundle.Events.InsertEventsBatch(ctx, []store.Event{
			{ID: "ev_" + id, ProjectID: id, EventName: "secret_of_" + id, DistinctID: "u", PropertiesJSON: `{"plan":"pro"}`, Timestamp: now},
		}); err != nil {
			t.Fatal(err)
		}
	}
	return bundle
}

func TestSQLExplorerKeepsEachProjectToItself(t *testing.T) {
	for name, path := range map[string]string{
		"file":   filepath.Join(t.TempDir(), "traction.db"),
		"memory": ":memory:",
	} {
		t.Run(name, func(t *testing.T) {
			bundle := explorerBundle(t, path)
			ctx := context.Background()
			run := func(q string) (*store.SQLQueryResult, error) {
				return bundle.Analytics.ExecuteReadOnlySQL(ctx, "prj_a", q, 100)
			}

			res, err := run("SELECT event_name, json_extract(properties_json, '$.plan') AS plan FROM events")
			if err != nil {
				t.Fatalf("own events: %v", err)
			}
			if res.RowCount != 1 || res.Rows[0][0] != "secret_of_prj_a" || res.Rows[0][1] != "pro" {
				t.Fatalf("own events: got %v", res.Rows)
			}
			if _, err := run("SELECT key FROM events, json_each(events.properties_json)"); err != nil {
				t.Fatalf("json_each over own events: %v", err)
			}
			if _, err := run("WITH x AS (SELECT distinct_id FROM events) SELECT COUNT(*) AS users FROM x"); err != nil {
				t.Fatalf("CTE and an alias named users: %v", err)
			}

			for _, q := range []string{
				"SELECT event_name FROM main.events",
				`SELECT event_name FROM "main".events`,
				`SELECT event_name FROM "main"."events"`,
				"SELECT event_name FROM [main].events",
				"SELECT event_name FROM `main`.`events`",
				"SELECT event_name FROM main . events",
				"SELECT * FROM projects",
				"SELECT * FROM organizations",
				"SELECT * FROM cohorts",
				"SELECT * FROM survey_responses",
				"SELECT * FROM sqlite_master",
				"SELECT * FROM pragma_table_list",
				"SELECT load_extension('x')",
				"WITH x AS (SELECT 1) DELETE FROM events",
				"SELECT 1; DELETE FROM events",
			} {
				res, err := run(q)
				if err == nil {
					t.Errorf("%s: allowed, returned %v", q, res.Rows)
					continue
				}
				if strings.Contains(err.Error(), "secret_of_prj_b") {
					t.Errorf("%s: error leaks the other project: %v", q, err)
				}
			}

			// The views never outlive the query, and the store still writes.
			if err := bundle.Events.InsertEventsBatch(ctx, []store.Event{
				{ID: "ev_after", ProjectID: "prj_b", EventName: "after", DistinctID: "u", PropertiesJSON: "{}", Timestamp: time.Now().UTC()},
			}); err != nil {
				t.Fatalf("write after explorer: %v", err)
			}
			res, err = bundle.Analytics.ExecuteReadOnlySQL(ctx, "prj_b", "SELECT COUNT(*) FROM events", 10)
			if err != nil || res.Rows[0][0] != int64(2) {
				t.Fatalf("project b sees its own 2 events: %v %v", res, err)
			}
		})
	}
}
