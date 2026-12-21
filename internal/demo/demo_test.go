package demo_test

import (
	"context"
	"testing"
	"time"

	"github.com/traction-analytics/traction/internal/demo"
	"github.com/traction-analytics/traction/internal/store"
	"github.com/traction-analytics/traction/internal/store/sqlite"
)

// Every screen of a sample project must have something to show.
func TestSeedFillsEveryScreen(t *testing.T) {
	ctx := context.Background()
	b, err := sqlite.Open(":memory:", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	now := time.Now().UTC()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(b.Meta.CreateUser(ctx, &store.User{ID: "u", Email: "a@b.c", CreatedAt: now}))
	must(b.Meta.CreateOrganization(ctx, &store.Organization{ID: "o", Slug: "o", OwnerID: "u", CreatedAt: now}))
	must(b.Meta.CreateProject(ctx, &store.Project{ID: "p", OrganizationID: "o", PublicWriteKey: "pk", SecretAPIKey: "sk", IsDemo: true, CreatedAt: now}))
	start := time.Now()
	must(demo.Seed(ctx, b, "p", "u"))
	t.Logf("seeded in %s", time.Since(start))

	if n, _ := b.Meta.CountProjects(ctx, "o"); n != 0 {
		t.Errorf("a sample project counts toward the plan's project limit")
	}
	web, err := b.Events.QueryWebAnalytics(ctx, store.WebQuery{ProjectID: "p", Start: now.AddDate(0, 0, -30), End: now})
	must(err)
	t.Logf("%+v", web.KPIs)
	if web.KPIs.UniqueVisitors < 500 || len(web.Referrers) < 4 || len(web.Countries) < 5 {
		t.Errorf("thin traffic: %+v", web.KPIs)
	}
	replays, err := b.Replays.ListReplays(ctx, "p", now.AddDate(0, 0, -30), now.Add(time.Minute), 50)
	must(err)
	if len(replays) < 10 {
		t.Errorf("replays = %d", len(replays))
	}
	issues, err := b.Observability.ListErrorIssues(ctx, "p", "open", "", 50)
	must(err)
	if len(issues) != 5 {
		t.Errorf("issues = %d", len(issues))
	}
	dashes, err := b.Analytics.ListDashboards(ctx, "p")
	must(err)
	if len(dashes) != 1 {
		t.Fatalf("dashboards = %d", len(dashes))
	}
	exps, err := b.Experiments.ListExperiments(ctx, "p")
	must(err)
	if len(exps) != 1 {
		t.Fatalf("experiments = %d", len(exps))
	}
	health, err := b.Experiments.QueryExperimentHealth(ctx, &exps[0], "onboarding-checklist")
	must(err)
	t.Logf("exposed: %v", health.CountsByVariant)
	if health.TotalUsers < 150 || health.MultipleExposed != 0 {
		t.Errorf("health = %+v", health)
	}
	surveys, err := b.Observability.ListSurveys(ctx, "p")
	must(err)
	if len(surveys) != 1 || surveys[0].ResponseCount < 30 {
		t.Errorf("surveys = %+v", surveys)
	}
}
