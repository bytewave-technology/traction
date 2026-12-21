package billing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/stripe/stripe-go/v80"
	portalSession "github.com/stripe/stripe-go/v80/billingportal/session"
	checkoutSession "github.com/stripe/stripe-go/v80/checkout/session"
	"github.com/stripe/stripe-go/v80/customer"
	"github.com/stripe/stripe-go/v80/webhook"

	"github.com/traction-analytics/traction/internal/config"
	"github.com/traction-analytics/traction/internal/store"
)

type PlanInfo struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	PriceMonthly  int      `json:"price_monthly"` // USD; -1 for custom
	PriceYearly   int      `json:"price_yearly"`  // USD/mo billed yearly; -1 for custom
	EventLimit    int64    `json:"monthly_event_limit"`
	ReplayLimit   int64    `json:"monthly_replay_limit"`
	ProjectLimit  int      `json:"project_limit"`
	RetentionDays int      `json:"retention_days"`
	Features      []string `json:"features"`
}

func PlanCatalog() []PlanInfo {
	return []PlanInfo{
		{
			ID:            store.PlanFree,
			Name:          "Free / Self-Host",
			PriceMonthly:  0,
			PriceYearly:   0,
			EventLimit:    100_000,
			ReplayLimit:   500,
			ProjectLimit:  1,
			RetentionDays: 30,
			Features: []string{
				"Up to 100,000 events/month",
				"500 session replays/month",
				"1 project",
				"Unlimited feature flags",
				"30-day data retention",
			},
		},
		{
			ID:            store.PlanPro,
			Name:          "Pro",
			PriceMonthly:  19,
			PriceYearly:   15,
			EventLimit:    1_000_000,
			ReplayLimit:   5_000,
			ProjectLimit:  5,
			RetentionDays: 365,
			Features: []string{
				"Up to 1,000,000 events/month",
				"5,000 session replays/month",
				"5 projects",
				"Funnels & retention cohorts",
				"1-year data retention",
				"Priority support",
			},
		},
		{
			ID:            store.PlanTeam,
			Name:          "Team",
			PriceMonthly:  49,
			PriceYearly:   39,
			EventLimit:    5_000_000,
			ReplayLimit:   25_000,
			ProjectLimit:  0,
			RetentionDays: 730,
			Features: []string{
				"Up to 5,000,000 events/month",
				"25,000 session replays/month",
				"Unlimited projects",
				"Team RBAC (owner, admin, member, viewer)",
				"Audit logs & 2-year retention",
			},
		},
		{
			ID:            store.PlanEnterprise,
			Name:          "Enterprise",
			PriceMonthly:  -1,
			PriceYearly:   -1,
			EventLimit:    0,
			ReplayLimit:   0,
			ProjectLimit:  0,
			RetentionDays: 3650,
			Features: []string{
				"Unlimited event & replay volume",
				"Dedicated ClickHouse/S3 cluster",
				"SSO / SAML authentication",
				"Custom data retention",
				"Dedicated SLA & onboarding",
			},
		},
	}
}

type Service struct {
	cfg  *config.Config
	meta store.MetadataStore
}

func NewService(cfg *config.Config, meta store.MetadataStore) *Service {
	if cfg.StripeSecretKey != "" {
		stripe.Key = cfg.StripeSecretKey
	} else {
		slog.Warn("STRIPE_SECRET_KEY is not set; Stripe billing runs in development fallback mode")
	}
	return &Service{cfg: cfg, meta: meta}
}

func (s *Service) IsConfigured() bool {
	return s.cfg.StripeSecretKey != ""
}

func (s *Service) priceIDForPlan(plan, interval string) string {
	isYearly := strings.EqualFold(interval, "yearly") || strings.EqualFold(interval, "annual")
	switch strings.ToLower(plan) {
	case store.PlanPro:
		if isYearly && s.cfg.StripePriceProYearly != "" {
			return s.cfg.StripePriceProYearly
		}
		return s.cfg.StripePriceProMonthly
	case store.PlanTeam:
		if isYearly && s.cfg.StripePriceTeamYearly != "" {
			return s.cfg.StripePriceTeamYearly
		}
		return s.cfg.StripePriceTeamMonthly
	default:
		return ""
	}
}

func (s *Service) planForPriceID(priceID string) string {
	switch priceID {
	case s.cfg.StripePriceProMonthly, s.cfg.StripePriceProYearly:
		if priceID != "" {
			return store.PlanPro
		}
	case s.cfg.StripePriceTeamMonthly, s.cfg.StripePriceTeamYearly:
		if priceID != "" {
			return store.PlanTeam
		}
	}
	return ""
}

func (s *Service) CreateCheckoutSession(ctx context.Context, org *store.Organization, userEmail, plan, interval string) (string, error) {
	if !s.IsConfigured() {
		return "", errors.New("Stripe is not configured on this instance. Set STRIPE_SECRET_KEY and STRIPE_PRICE_* environment variables to enable live checkout.")
	}
	priceID := s.priceIDForPlan(plan, interval)
	if priceID == "" {
		return "", fmt.Errorf("no Stripe price configured for plan %q (%s)", plan, interval)
	}

	customerID := org.StripeCustomerID
	if customerID == "" {
		cust, err := customer.New(&stripe.CustomerParams{
			Email: stripe.String(userEmail),
			Name:  stripe.String(org.Name),
			Metadata: map[string]string{
				"organization_id": org.ID,
			},
		})
		if err != nil {
			return "", fmt.Errorf("create stripe customer: %w", err)
		}
		customerID = cust.ID
		_ = s.meta.UpdateOrganizationStripeCustomer(ctx, org.ID, customerID)
	}

	params := &stripe.CheckoutSessionParams{
		Customer:          stripe.String(customerID),
		Mode:              stripe.String(string(stripe.CheckoutSessionModeSubscription)),
		ClientReferenceID: stripe.String(org.ID),
		SuccessURL:        stripe.String(s.cfg.AppURL + "/app/settings?tab=billing&checkout=success"),
		CancelURL:         stripe.String(s.cfg.AppURL + "/app/settings?tab=billing&checkout=cancelled"),
		LineItems: []*stripe.CheckoutSessionLineItemParams{
			{
				Price:    stripe.String(priceID),
				Quantity: stripe.Int64(1),
			},
		},
		Metadata: map[string]string{
			"organization_id": org.ID,
			"plan_tier":       strings.ToLower(plan),
		},
		SubscriptionData: &stripe.CheckoutSessionSubscriptionDataParams{
			Metadata: map[string]string{
				"organization_id": org.ID,
				"plan_tier":       strings.ToLower(plan),
			},
		},
	}

	sess, err := checkoutSession.New(params)
	if err != nil {
		return "", fmt.Errorf("create checkout session: %w", err)
	}
	return sess.URL, nil
}

func (s *Service) CreatePortalSession(ctx context.Context, org *store.Organization) (string, error) {
	if !s.IsConfigured() {
		return "", errors.New("Stripe is not configured on this instance. Set STRIPE_SECRET_KEY to enable the billing portal.")
	}
	if org.StripeCustomerID == "" {
		return "", errors.New("no active Stripe customer found for this organization")
	}

	sess, err := portalSession.New(&stripe.BillingPortalSessionParams{
		Customer:  stripe.String(org.StripeCustomerID),
		ReturnURL: stripe.String(s.cfg.AppURL + "/app/settings?tab=billing"),
	})
	if err != nil {
		return "", fmt.Errorf("create portal session: %w", err)
	}
	return sess.URL, nil
}

func (s *Service) HandleWebhook(w http.ResponseWriter, r *http.Request) {
	if s.cfg.StripeWebhookSecret == "" {
		slog.Warn("received Stripe webhook but STRIPE_WEBHOOK_SECRET is unset")
		http.Error(w, `{"error":"stripe webhook secret not configured"}`, http.StatusServiceUnavailable)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	payload, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, `{"error":"failed to read body"}`, http.StatusBadRequest)
		return
	}

	sig := r.Header.Get("Stripe-Signature")
	event, err := webhook.ConstructEvent(payload, sig, s.cfg.StripeWebhookSecret)
	if err != nil {
		slog.Warn("invalid stripe webhook signature", "err", err)
		http.Error(w, `{"error":"invalid signature"}`, http.StatusBadRequest)
		return
	}

	ctx := r.Context()
	switch event.Type {
	case "checkout.session.completed":
		var cs stripe.CheckoutSession
		if err := json.Unmarshal(event.Data.Raw, &cs); err != nil {
			http.Error(w, `{"error":"invalid event data"}`, http.StatusBadRequest)
			return
		}
		orgID := cs.ClientReferenceID
		if orgID == "" {
			orgID = cs.Metadata["organization_id"]
		}
		planTier := cs.Metadata["plan_tier"]
		if planTier == "" {
			planTier = store.PlanPro
		}
		custID := ""
		if cs.Customer != nil {
			custID = cs.Customer.ID
		}
		subID := ""
		if cs.Subscription != nil {
			subID = cs.Subscription.ID
		}
		if orgID != "" {
			limits := store.LimitsForPlan(planTier)
			if err := s.meta.UpdateOrganizationBilling(ctx, orgID, limits.Tier, custID, subID, "active", limits.EventLimit, limits.ReplayLimit); err != nil {
				slog.Error("failed updating org after checkout", "org_id", orgID, "err", err)
			}
		}

	case "customer.subscription.created", "customer.subscription.updated":
		var sub stripe.Subscription
		if err := json.Unmarshal(event.Data.Raw, &sub); err != nil {
			http.Error(w, `{"error":"invalid subscription data"}`, http.StatusBadRequest)
			return
		}
		s.syncSubscription(ctx, &sub)

	case "customer.subscription.deleted":
		var sub stripe.Subscription
		if err := json.Unmarshal(event.Data.Raw, &sub); err != nil {
			http.Error(w, `{"error":"invalid subscription data"}`, http.StatusBadRequest)
			return
		}
		org := s.resolveOrgForSub(ctx, &sub)
		if org != nil {
			limits := store.LimitsForPlan(store.PlanFree)
			_ = s.meta.UpdateOrganizationBilling(ctx, org.ID, limits.Tier, org.StripeCustomerID, "", "canceled", limits.EventLimit, limits.ReplayLimit)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"received":true}`))
}

func (s *Service) syncSubscription(ctx context.Context, sub *stripe.Subscription) {
	org := s.resolveOrgForSub(ctx, sub)
	if org == nil {
		return
	}

	planTier := sub.Metadata["plan_tier"]
	if planTier == "" && sub.Items != nil && len(sub.Items.Data) > 0 && sub.Items.Data[0].Price != nil {
		planTier = s.planForPriceID(sub.Items.Data[0].Price.ID)
	}
	if planTier == "" {
		planTier = org.PlanTier
	}

	status := string(sub.Status)
	effectiveTier := planTier
	if status == "canceled" || status == "unpaid" || status == "incomplete_expired" {
		effectiveTier = store.PlanFree
	}
	limits := store.LimitsForPlan(effectiveTier)
	custID := org.StripeCustomerID
	if sub.Customer != nil && sub.Customer.ID != "" {
		custID = sub.Customer.ID
	}
	if err := s.meta.UpdateOrganizationBilling(ctx, org.ID, limits.Tier, custID, sub.ID, status, limits.EventLimit, limits.ReplayLimit); err != nil {
		slog.Error("failed syncing subscription", "org_id", org.ID, "err", err)
	}
}

func (s *Service) resolveOrgForSub(ctx context.Context, sub *stripe.Subscription) *store.Organization {
	if orgID := sub.Metadata["organization_id"]; orgID != "" {
		if org, err := s.meta.GetOrganization(ctx, orgID); err == nil {
			return org
		}
	}
	if sub.Customer != nil && sub.Customer.ID != "" {
		if org, err := s.meta.GetOrganizationByStripeCustomer(ctx, sub.Customer.ID); err == nil {
			return org
		}
	}
	return nil
}
