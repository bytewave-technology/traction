package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

var (
	ErrNotFound     = errors.New("record not found")
	ErrConflict     = errors.New("record already exists")
	ErrForbidden    = errors.New("forbidden")
	ErrUnsupported  = errors.New("storage backend not configured")
)

// Role levels for organization RBAC.
const (
	RoleOwner  = "owner"
	RoleAdmin  = "admin"
	RoleMember = "member"
	RoleViewer = "viewer"
)

// Plan tiers.
const (
	PlanFree       = "free"
	PlanPro        = "pro"
	PlanTeam       = "team"
	PlanEnterprise = "enterprise"
)

type PlanLimits struct {
	Tier         string `json:"tier"`
	EventLimit   int64  `json:"monthly_event_limit"`
	ReplayLimit  int64  `json:"monthly_replay_limit"`
	ProjectLimit int    `json:"project_limit"` // 0 = unlimited
	ProxyLimit   int    `json:"proxy_limit"`   // 0 = unlimited
	RetentionDay int    `json:"retention_days"`
}

func LimitsForPlan(tier string) PlanLimits {
	switch tier {
	case PlanPro:
		return PlanLimits{
			Tier:         PlanPro,
			EventLimit:   1_000_000,
			ReplayLimit:  5_000,
			ProjectLimit: 5,
			ProxyLimit:   2,
			RetentionDay: 365,
		}
	case PlanTeam:
		return PlanLimits{
			Tier:         PlanTeam,
			EventLimit:   5_000_000,
			ReplayLimit:  25_000,
			ProjectLimit: 0,
			ProxyLimit:   5,
			RetentionDay: 730,
		}
	case PlanEnterprise:
		return PlanLimits{
			Tier:         PlanEnterprise,
			EventLimit:   100_000_000,
			ReplayLimit:  1_000_000,
			ProjectLimit: 0,
			ProxyLimit:   0,
			RetentionDay: 3650,
		}
	default:
		return PlanLimits{
			Tier:         PlanFree,
			EventLimit:   100_000,
			ReplayLimit:  500,
			ProjectLimit: 1,
			ProxyLimit:   1,
			RetentionDay: 30,
		}
	}
}

func RoleRank(role string) int {
	switch role {
	case RoleOwner:
		return 4
	case RoleAdmin:
		return 3
	case RoleMember:
		return 2
	case RoleViewer:
		return 1
	default:
		return 0
	}
}

// --- Core Entities ---

type User struct {
	ID           string    `json:"id"`
	Email        string    `json:"email"`
	Name         string    `json:"name"`
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"created_at"`
}

type Session struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user_id"`
	ExpiresAt time.Time `json:"expires_at"`
	CreatedAt time.Time `json:"created_at"`
}

type Organization struct {
	ID                   string    `json:"id"`
	Name                 string    `json:"name"`
	Slug                 string    `json:"slug"`
	OwnerID              string    `json:"owner_id"`
	PlanTier             string    `json:"plan_tier"`
	MonthlyEventLimit    int64     `json:"monthly_event_limit"`
	MonthlyReplayLimit   int64     `json:"monthly_replay_limit"`
	StripeCustomerID     string    `json:"stripe_customer_id,omitempty"`
	StripeSubscriptionID string    `json:"stripe_subscription_id,omitempty"`
	SubscriptionStatus   string    `json:"subscription_status"`
	CreatedAt            time.Time `json:"created_at"`
	Role                 string    `json:"role,omitempty"`
}

type OrganizationMember struct {
	OrganizationID string    `json:"organization_id"`
	UserID         string    `json:"user_id"`
	Email          string    `json:"email"`
	Name           string    `json:"name"`
	Role           string    `json:"role"`
	CreatedAt      time.Time `json:"created_at"`
}

type Project struct {
	ID             string    `json:"id"`
	OrganizationID string    `json:"organization_id"`
	Name           string    `json:"name"`
	PublicWriteKey string    `json:"public_write_key"`
	SecretAPIKey   string    `json:"secret_api_key"`
	ReplayEnabled  bool      `json:"replay_enabled"`
	AllowedDomains string    `json:"allowed_domains"`
	CreatedAt      time.Time `json:"created_at"`
}

type Event struct {
	ID             string    `json:"id"`
	ProjectID      string    `json:"project_id"`
	EventName      string    `json:"event_name"`
	DistinctID     string    `json:"distinct_id"`
	SessionID      string    `json:"session_id"`
	URL            string    `json:"url"`
	Pathname       string    `json:"pathname"`
	Referrer       string    `json:"referrer"`
	UTMSource      string    `json:"utm_source"`
	UTMMedium      string    `json:"utm_medium"`
	UTMCampaign    string    `json:"utm_campaign"`
	DeviceType     string    `json:"device_type"`
	Browser        string    `json:"browser"`
	OS             string    `json:"os"`
	Country        string    `json:"country"`
	PropertiesJSON string    `json:"properties_json"`
	Timestamp      time.Time `json:"timestamp"`
}

type Replay struct {
	ID          string    `json:"id"`
	ProjectID   string    `json:"project_id"`
	SessionID   string    `json:"session_id"`
	DistinctID  string    `json:"distinct_id"`
	StartedAt   time.Time `json:"started_at"`
	EndedAt     time.Time `json:"ended_at"`
	DurationMs  int64     `json:"duration_ms"`
	EventsCount int       `json:"events_count"`
	HasErrors   bool      `json:"has_errors"`
	StoragePath string    `json:"-"`
	CreatedAt   time.Time `json:"created_at"`
}

type FlagRule struct {
	Property string `json:"property"`
	Operator string `json:"operator"` // "equals", "contains", "ends_with"
	Value    string `json:"value"`
}

type FeatureFlag struct {
	ID                string     `json:"id"`
	ProjectID         string     `json:"project_id"`
	Key               string     `json:"key"`
	Description       string     `json:"description"`
	Enabled           bool       `json:"enabled"`
	RolloutPercentage int        `json:"rollout_percentage"`
	RulesJSON         string     `json:"-"`
	Rules             []FlagRule `json:"rules"`
	UpdatedAt         time.Time  `json:"updated_at"`
	CreatedAt         time.Time  `json:"created_at"`
}

type UsageMonthly struct {
	OrganizationID string `json:"organization_id"`
	YearMonth      string `json:"year_month"`
	EventsCount    int64  `json:"events_count"`
	ReplaysCount   int64  `json:"replays_count"`
}

const (
	ProxyStatusWaitingDNS = "waiting_for_dns"
	ProxyStatusActive     = "active"
	ProxyStatusError      = "error"
)

type ManagedProxy struct {
	ID             string     `json:"id"`
	OrganizationID string     `json:"organization_id"`
	Domain         string     `json:"domain"`
	TargetCNAME    string     `json:"target_cname"`
	Status         string     `json:"status"`
	LastError      string     `json:"last_error,omitempty"`
	VerifiedAt     *time.Time `json:"verified_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
}

// --- Analytics Read Models ---

type WebAnalyticsReport struct {
	KPIs       WebKPIs         `json:"kpis"`
	Timeseries []TimeBucket    `json:"timeseries"`
	TopPages   []BreakdownItem `json:"top_pages"`
	Referrers  []BreakdownItem `json:"referrers"`
	UTMSources []BreakdownItem `json:"utm_sources"`
	Devices    []BreakdownItem `json:"devices"`
	Browsers   []BreakdownItem `json:"browsers"`
	OS         []BreakdownItem `json:"os"`
	Countries  []BreakdownItem `json:"countries"`
}

type WebKPIs struct {
	UniqueVisitors     int64   `json:"unique_visitors"`
	Pageviews          int64   `json:"pageviews"`
	TotalEvents        int64   `json:"total_events"`
	BounceRate         float64 `json:"bounce_rate"`
	AvgSessionSeconds  float64 `json:"avg_session_seconds"`
	VisitorsDeltaPct   float64 `json:"visitors_delta_pct"`
	PageviewsDeltaPct  float64 `json:"pageviews_delta_pct"`
	BounceRateDeltaPct float64 `json:"bounce_rate_delta_pct"`
}

type TimeBucket struct {
	Timestamp string `json:"timestamp"`
	Visitors  int64  `json:"visitors"`
	Pageviews int64  `json:"pageviews"`
	Events    int64  `json:"events"`
}

type BreakdownItem struct {
	Name       string  `json:"name"`
	Count      int64   `json:"count"`
	Visitors   int64   `json:"visitors"`
	Percentage float64 `json:"percentage"`
}

type EventQuery struct {
	ProjectID  string
	Start      time.Time
	End        time.Time
	EventName  string
	DistinctID string
	Search     string
	Limit      int
	Offset     int
}

type EventListResult struct {
	Events []Event `json:"events"`
	Total  int64   `json:"total"`
}

type FunnelStepResult struct {
	StepIndex         int     `json:"step_index"`
	EventName         string  `json:"event_name"`
	UsersCount        int64   `json:"users_count"`
	ConversionRate    float64 `json:"conversion_rate"`     // relative to step 0
	StepConversion    float64 `json:"step_conversion"`     // relative to previous step
	DropOffRate       float64 `json:"drop_off_rate"`       // 100 - step_conversion
	MedianTimeSeconds float64 `json:"median_time_seconds"` // median seconds from previous step
}

type FunnelReport struct {
	Steps             []FunnelStepResult `json:"steps"`
	OverallConversion float64            `json:"overall_conversion"`
}

type RetentionCohort struct {
	CohortWeek  string    `json:"cohort_week"`
	CohortSize  int64     `json:"cohort_size"`
	Retention   []float64 `json:"retention"` // Week 0 (100%), Week 1..N percentages
	Counts      []int64   `json:"counts"`
}

type RetentionReport struct {
	Weeks   int               `json:"weeks"`
	Cohorts []RetentionCohort `json:"cohorts"`
}

// --- Pluggable Store Interfaces ---

type MetadataStore interface {
	// Users & Sessions
	CreateUser(ctx context.Context, u *User) error
	GetUserByEmail(ctx context.Context, email string) (*User, error)
	GetUserByID(ctx context.Context, id string) (*User, error)
	CreateSession(ctx context.Context, s *Session) error
	GetSession(ctx context.Context, tokenHash string) (*Session, error)
	DeleteSession(ctx context.Context, tokenHash string) error
	DeleteExpiredSessions(ctx context.Context, before time.Time) error

	// Organizations & RBAC
	CreateOrganization(ctx context.Context, org *Organization) error
	GetOrganization(ctx context.Context, orgID string) (*Organization, error)
	GetOrganizationByStripeCustomer(ctx context.Context, customerID string) (*Organization, error)
	ListUserOrganizations(ctx context.Context, userID string) ([]Organization, error)
	UpdateOrganizationBilling(ctx context.Context, orgID, planTier, stripeCustomerID, stripeSubID, status string, eventLimit, replayLimit int64) error
	UpdateOrganizationStripeCustomer(ctx context.Context, orgID, stripeCustomerID string) error
	GetMemberRole(ctx context.Context, orgID, userID string) (string, error)
	ListOrganizationMembers(ctx context.Context, orgID string) ([]OrganizationMember, error)
	UpsertOrganizationMember(ctx context.Context, orgID, userID, role string) error
	RemoveOrganizationMember(ctx context.Context, orgID, userID string) error

	// Projects
	CreateProject(ctx context.Context, p *Project) error
	GetProject(ctx context.Context, projectID string) (*Project, error)
	GetProjectByPublicKey(ctx context.Context, publicKey string) (*Project, error)
	GetProjectByAPIKey(ctx context.Context, apiKey string) (*Project, error)
	ListProjects(ctx context.Context, orgID string) ([]Project, error)
	CountProjects(ctx context.Context, orgID string) (int, error)
	UpdateProject(ctx context.Context, p *Project) error
	RotateProjectKeys(ctx context.Context, projectID, publicKey, secretKey string) error
	DeleteProject(ctx context.Context, projectID string) error

	// Feature Flags
	CreateFeatureFlag(ctx context.Context, f *FeatureFlag) error
	GetFeatureFlag(ctx context.Context, projectID, flagID string) (*FeatureFlag, error)
	ListFeatureFlags(ctx context.Context, projectID string) ([]FeatureFlag, error)
	UpdateFeatureFlag(ctx context.Context, f *FeatureFlag) error
	DeleteFeatureFlag(ctx context.Context, projectID, flagID string) error

	// Usage Metering
	GetUsageMonthly(ctx context.Context, orgID, yearMonth string) (*UsageMonthly, error)
	IncrementUsageMonthly(ctx context.Context, orgID, yearMonth string, eventsDelta, replaysDelta int64) error

	// Managed Reverse Proxies
	CreateManagedProxy(ctx context.Context, p *ManagedProxy) error
	GetManagedProxy(ctx context.Context, orgID, proxyID string) (*ManagedProxy, error)
	GetManagedProxyByDomain(ctx context.Context, domain string) (*ManagedProxy, error)
	ListManagedProxies(ctx context.Context, orgID string) ([]ManagedProxy, error)
	CountManagedProxies(ctx context.Context, orgID string) (int, error)
	UpdateManagedProxyStatus(ctx context.Context, proxyID, status, lastError string, verifiedAt *time.Time) error
	DeleteManagedProxy(ctx context.Context, orgID, proxyID string) error
}

type EventStore interface {
	InsertEventsBatch(ctx context.Context, events []Event) error
	QueryWebAnalytics(ctx context.Context, projectID string, start, end time.Time) (*WebAnalyticsReport, error)
	QueryEvents(ctx context.Context, q EventQuery) (*EventListResult, error)
	ListEventNames(ctx context.Context, projectID string, start, end time.Time) ([]string, error)
	QueryFunnel(ctx context.Context, projectID string, steps []string, start, end time.Time) (*FunnelReport, error)
	QueryRetention(ctx context.Context, projectID string, start, end time.Time, weeks int) (*RetentionReport, error)
}

type ReplayStore interface {
	AppendReplayEvents(ctx context.Context, projectID, sessionID, distinctID string, events []json.RawMessage, hasErrors bool, startedAt, endedAt time.Time) (*Replay, bool, error)
	ListReplays(ctx context.Context, projectID string, start, end time.Time, limit int) ([]Replay, error)
	GetReplay(ctx context.Context, projectID, replayID string) (*Replay, error)
	ReadReplayEvents(ctx context.Context, replay *Replay) ([]json.RawMessage, error)
}

// Bundle combines all pluggable storage interfaces plus lifecycle helpers.
type Bundle struct {
	Meta          MetadataStore
	Events        EventStore
	Replays       ReplayStore
	Identity      IdentityStore
	FlagsV2       FlagsV2Store
	Experiments   ExperimentStore
	AnalyticsV2   AnalyticsV2Store
	Observability ObservabilityStore
	Ping          func(ctx context.Context) error
	Close         func() error
}
