package billing

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stripe/stripe-go/v80"
	"github.com/stripe/stripe-go/v80/webhook"

	"github.com/traction-analytics/traction/internal/config"
	"github.com/traction-analytics/traction/internal/store"
	"github.com/traction-analytics/traction/internal/store/sqlite"
)

// A made-up secret: the test signs its own events with it.
const testWebhookSecret = "whsec_test_only"

func billingService(t *testing.T) (*Service, store.MetadataStore) {
	t.Helper()
	bundle, err := sqlite.Open(":memory:", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = bundle.Close() })
	ctx := context.Background()
	now := time.Now().UTC()
	u := &store.User{ID: "usr_1", Email: "a@test.dev", Name: "A", PasswordHash: "x", CreatedAt: now}
	if err := bundle.Meta.CreateUser(ctx, u); err != nil {
		t.Fatal(err)
	}
	free := store.LimitsForPlan(store.PlanFree)
	if err := bundle.Meta.CreateOrganization(ctx, &store.Organization{
		ID: "org_1", Name: "T", Slug: "t", OwnerID: u.ID, PlanTier: store.PlanFree, SubscriptionStatus: "active",
		MonthlyEventLimit: free.EventLimit, MonthlyReplayLimit: free.ReplayLimit, CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{
		StripeWebhookSecret:    testWebhookSecret,
		StripePriceProMonthly:  "price_pro_m",
		StripePriceProYearly:   "price_pro_y",
		StripePriceTeamMonthly: "price_team_m",
	}
	return NewService(cfg, bundle.Meta), bundle.Meta
}

func sendEvent(t *testing.T, s *Service, eventType string, object any, secret string) int {
	t.Helper()
	raw, _ := json.Marshal(object)
	payload, _ := json.Marshal(map[string]any{
		"id": "evt_1", "object": "event", "type": eventType, "api_version": stripe.APIVersion,
		"data": map[string]any{"object": json.RawMessage(raw)},
	})
	signed := webhook.GenerateTestSignedPayload(&webhook.UnsignedPayload{Payload: payload, Secret: secret})
	req := httptest.NewRequest("POST", "/api/billing/webhook", bytes.NewReader(payload))
	req.Header.Set("Stripe-Signature", signed.Header)
	rec := httptest.NewRecorder()
	s.HandleWebhook(rec, req)
	return rec.Code
}

func TestWebhookUpgradesAndDowngradesTheOrganization(t *testing.T) {
	s, meta := billingService(t)
	ctx := context.Background()
	org := func() *store.Organization {
		o, err := meta.GetOrganization(ctx, "org_1")
		if err != nil {
			t.Fatal(err)
		}
		return o
	}

	// A forged event is refused and changes nothing.
	if code := sendEvent(t, s, "checkout.session.completed", map[string]any{"client_reference_id": "org_1"}, "whsec_wrong"); code != http.StatusBadRequest {
		t.Fatalf("forged event = %d", code)
	}
	if org().PlanTier != store.PlanFree {
		t.Fatal("a forged event changed the plan")
	}

	// Checkout completes: the plan and its limits apply.
	code := sendEvent(t, s, "checkout.session.completed", map[string]any{
		"id": "cs_1", "client_reference_id": "org_1", "metadata": map[string]string{"plan_tier": store.PlanTeam},
		"customer": "cus_1", "subscription": "sub_1",
	}, testWebhookSecret)
	if code != http.StatusOK {
		t.Fatalf("checkout event = %d", code)
	}
	team := store.LimitsForPlan(store.PlanTeam)
	if o := org(); o.PlanTier != store.PlanTeam || o.MonthlyEventLimit != team.EventLimit || o.StripeCustomerID != "cus_1" || o.StripeSubscriptionID != "sub_1" {
		t.Fatalf("after checkout: %+v", o)
	}

	// The subscription moves to the Pro price: found by customer, plan from the price.
	code = sendEvent(t, s, "customer.subscription.updated", map[string]any{
		"id": "sub_1", "status": "active", "customer": "cus_1",
		"items": map[string]any{"data": []any{map[string]any{"price": map[string]any{"id": "price_pro_y"}}}},
	}, testWebhookSecret)
	if code != http.StatusOK || org().PlanTier != store.PlanPro {
		t.Fatalf("after update: %d %+v", code, org())
	}

	// An unpaid subscription falls back to the free limits.
	sendEvent(t, s, "customer.subscription.updated", map[string]any{"id": "sub_1", "status": "unpaid", "customer": "cus_1"}, testWebhookSecret)
	if o := org(); o.PlanTier != store.PlanFree || o.SubscriptionStatus != "unpaid" {
		t.Fatalf("after unpaid: %+v", o)
	}

	// Deleted: free, canceled, no subscription.
	sendEvent(t, s, "customer.subscription.deleted", map[string]any{"id": "sub_1", "customer": "cus_1"}, testWebhookSecret)
	if o := org(); o.PlanTier != store.PlanFree || o.SubscriptionStatus != "canceled" || o.StripeSubscriptionID != "" {
		t.Fatalf("after delete: %+v", o)
	}
}

func TestWebhookNeedsASecret(t *testing.T) {
	s, _ := billingService(t)
	s.cfg.StripeWebhookSecret = ""
	rec := httptest.NewRecorder()
	s.HandleWebhook(rec, httptest.NewRequest("POST", "/api/billing/webhook", bytes.NewReader([]byte("{}"))))
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("without a secret = %d", rec.Code)
	}
}

func TestPricesMapToPlans(t *testing.T) {
	s, _ := billingService(t)
	for _, tc := range []struct{ plan, interval, price string }{
		{store.PlanPro, "monthly", "price_pro_m"},
		{store.PlanPro, "yearly", "price_pro_y"},
		{store.PlanTeam, "yearly", "price_team_m"}, // no yearly price: falls back to monthly
		{store.PlanFree, "monthly", ""},
	} {
		if got := s.priceIDForPlan(tc.plan, tc.interval); got != tc.price {
			t.Errorf("priceIDForPlan(%s, %s) = %q, want %q", tc.plan, tc.interval, got, tc.price)
		}
	}
	for price, plan := range map[string]string{"price_pro_m": store.PlanPro, "price_pro_y": store.PlanPro, "price_team_m": store.PlanTeam, "": "", "price_other": ""} {
		if got := s.planForPriceID(price); got != plan {
			t.Errorf("planForPriceID(%q) = %q, want %q", price, got, plan)
		}
	}
	if s.IsConfigured() {
		t.Error("configured without a secret key")
	}
	if _, err := s.CreateCheckoutSession(context.Background(), &store.Organization{ID: "org_1"}, "a@test.dev", store.PlanPro, "monthly"); err == nil {
		t.Error("checkout without Stripe configured should fail")
	}
}
