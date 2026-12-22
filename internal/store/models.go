package store

import (
	"context"
	"encoding/json"
	"time"
)

// --- Identity, Persons, Groups & Cohorts ---

type Person struct {
	ID             string         `json:"id"`
	ProjectID      string         `json:"project_id"`
	PropertiesJSON string         `json:"-"`
	Properties     map[string]any `json:"properties"`
	DistinctIDs    []string       `json:"distinct_ids,omitempty"`
	FirstSeenAt    time.Time      `json:"first_seen_at"`
	LastSeenAt     time.Time      `json:"last_seen_at"`
}

type Group struct {
	ProjectID      string         `json:"project_id"`
	GroupType      string         `json:"group_type"`
	GroupKey       string         `json:"group_key"`
	PropertiesJSON string         `json:"-"`
	Properties     map[string]any `json:"properties"`
	UpdatedAt      time.Time      `json:"updated_at"`
}

// MaxGroupTypes is how many group types (workspace, organization...) a
// project may have: each one is a column of the events table.
const MaxGroupTypes = 5

// GroupType maps a project's group type to the events column that holds its
// key (group_0 .. group_4).
type GroupType struct {
	GroupType  string    `json:"group_type"`
	GroupIndex int       `json:"group_index"`
	CreatedAt  time.Time `json:"created_at"`
}

type CohortCondition struct {
	Kind     string `json:"kind"`               // "property", "group_property", "event"
	Property string `json:"property,omitempty"` // property name for property/group_property
	Operator string `json:"operator,omitempty"` // equals, not_equals, contains, gt, gte, lt, lte, exists
	Value    any    `json:"value,omitempty"`
	Event    string `json:"event,omitempty"` // event name for kind=event
	MinCount int    `json:"min_count,omitempty"`
	Days     int    `json:"days,omitempty"`
}

type CohortDefinition struct {
	Match      string            `json:"match"` // "all" (AND) or "any" (OR)
	Conditions []CohortCondition `json:"conditions"`
}

type Cohort struct {
	ID             string           `json:"id"`
	ProjectID      string           `json:"project_id"`
	Name           string           `json:"name"`
	Description    string           `json:"description"`
	DefinitionJSON string           `json:"-"`
	Definition     CohortDefinition `json:"definition"`
	MemberCount    int64            `json:"member_count"`
	UpdatedAt      time.Time        `json:"updated_at"`
	CreatedAt      time.Time        `json:"created_at"`
}

type ProjectSettings struct {
	ProjectID         string  `json:"project_id"`
	PersistenceMode   string  `json:"persistence_mode"` // "cookieless" | "localStorage"
	IgnoredIPs        string  `json:"ignored_ips"`
	Autocapture       bool    `json:"autocapture"`
	ReplaySampleRate  float64 `json:"replay_sample_rate"` // 0.0..1.0
	ReplayErrorsOnly  bool    `json:"replay_errors_only"`
	MaskTextSelectors string  `json:"mask_text_selectors"`
	BlockSelectors    string  `json:"block_selectors"`
	CaptureConsole    bool    `json:"capture_console"`
	CaptureNetwork    bool    `json:"capture_network"`
	RetentionDays     int     `json:"retention_days"`
	// Timezone (an IANA name) and WeekStart ("monday" | "sunday") say where a
	// day and a week begin in every report.
	Timezone  string `json:"timezone"`
	WeekStart string `json:"week_start"`
	// TestAccountFilters leave internal traffic out of a query that asks
	// for it (filter_test_accounts).
	TestAccountFilters []PropertyFilter `json:"test_account_filters"`
	// PathCleaningRules turn URLs with ids into one path each:
	// /w/ws_123/p/9 and /w/ws_456/p/1 both read /w/:workspace/p/:project.
	PathCleaningRules []PathCleaningRule `json:"path_cleaning_rules"`
}

type PathCleaningRule struct {
	Regex string `json:"regex"`
	Alias string `json:"alias"`
}

// --- Environments & Feature Flags ---

const (
	FlagTypeBoolean = "boolean"
	FlagTypeString  = "string"
	FlagTypeNumber  = "number"
	FlagTypeJSON    = "json"
)

type Environment struct {
	ID             string    `json:"id"`
	ProjectID      string    `json:"project_id"`
	Key            string    `json:"key"` // development, staging, production
	Name           string    `json:"name"`
	PublicWriteKey string    `json:"public_write_key"`
	SecretAPIKey   string    `json:"secret_api_key"`
	IsDefault      bool      `json:"is_default"`
	SortOrder      int       `json:"sort_order"`
	CreatedAt      time.Time `json:"created_at"`
}

// APIKeyContext identifies the project, environment, and key privilege level (pk vs sk).
type APIKeyContext struct {
	Project     *Project
	Environment *Environment
	IsSecret    bool
	Key         string
}

type FlagVariant struct {
	Key         string `json:"key"`
	Name        string `json:"name,omitempty"`
	Value       any    `json:"value"`
	Payload     any    `json:"payload,omitempty"`
	Description string `json:"description,omitempty"`
}

type FlagCondition struct {
	Source   string `json:"source,omitempty"` // "user" (default), "group", "person"
	Property string `json:"property"`
	Operator string `json:"operator"` // equals, not_equals, contains, not_contains, starts_with, ends_with, regex, in, not_in, gt, gte, lt, lte, semver_*, exists, not_exists, is_true, is_false, in_segment, in_cohort, in_group
	Value    any    `json:"value"`
}

// FlagRuleGroup represents a single rule with OR-joined groups of AND-joined conditions.
type FlagRuleGroup struct {
	ID          string            `json:"id,omitempty"`
	Description string            `json:"description,omitempty"`
	Conditions  []FlagCondition   `json:"conditions"`
	OrGroups    [][]FlagCondition `json:"or_groups,omitempty"` // optional OR alternatives of AND clauses
	VariantKey  string            `json:"variant_key,omitempty"`
	Weights     map[string]int    `json:"weights,omitempty"` // variant -> basis points (0..10000)
	RolloutBps  int               `json:"rollout_bps,omitempty"`
}

type FlagPrerequisite struct {
	FlagKey    string `json:"flag_key"`
	VariantKey string `json:"variant_key,omitempty"` // empty means truthy/enabled
}

type FlagOverride struct {
	Attribute  string `json:"attribute"` // distinct_id, email, org_id, group_key...
	Value      string `json:"value"`
	VariantKey string `json:"variant_key"`
}

type FlagScheduleStep struct {
	At         time.Time      `json:"at"`
	Enabled    *bool          `json:"enabled,omitempty"`
	VariantKey string         `json:"variant_key,omitempty"`
	Weights    map[string]int `json:"weights,omitempty"` // variant -> bps (0..10000)
	RolloutBps *int           `json:"rollout_bps,omitempty"`
	Applied    bool           `json:"applied,omitempty"`
}

type FlagConfig struct {
	ID                string             `json:"id"`
	FlagID            string             `json:"flag_id"`
	EnvironmentID     string             `json:"environment_id"`
	Enabled           bool               `json:"enabled"`
	DefaultVariantKey string             `json:"default_variant_key"`
	OffVariantKey     string             `json:"off_variant_key"`
	DefaultWeights    map[string]int     `json:"default_weights"` // variant -> bps (0..10000)
	RolloutBps        int                `json:"rollout_bps"`     // 0..10000 (0.01% precision)
	Rules             []FlagRuleGroup    `json:"rules"`
	Overrides         []FlagOverride     `json:"overrides"`
	Prerequisites     []FlagPrerequisite `json:"prerequisites"`
	Schedule          []FlagScheduleStep `json:"schedule"`
	Version           int                `json:"version"`
	UpdatedBy         string             `json:"updated_by"`
	UpdatedAt         time.Time          `json:"updated_at"`
}

type FeatureFlag struct {
	ID            string        `json:"id"`
	ProjectID     string        `json:"project_id"`
	Key           string        `json:"key"`
	Name          string        `json:"name"`
	Description   string        `json:"description"`
	Type          string        `json:"type"` // boolean, string, number, json
	Tags          []string      `json:"tags"`
	Owner         string        `json:"owner"`
	IsKillSwitch  bool          `json:"is_kill_switch"`
	Temporary     bool          `json:"temporary"`
	ExpiresAt     *time.Time    `json:"expires_at,omitempty"`
	ArchivedAt    *time.Time    `json:"archived_at,omitempty"`
	Salt          string        `json:"salt"`
	HashAttribute string        `json:"hash_attribute"` // default "distinct_id"
	NamespaceID    string        `json:"namespace_id,omitempty"`
	NamespaceKey   string        `json:"namespace_key,omitempty"`
	NamespaceRange *[2]int       `json:"namespace_range,omitempty"`
	Variants       []FlagVariant `json:"variants"`
	Config        *FlagConfig   `json:"config,omitempty"`
	EvalCount7d   int64         `json:"eval_count_7d"`
	LastEvalAt    *time.Time    `json:"last_eval_at,omitempty"`
	IsStale       bool          `json:"is_stale"`
	CreatedAt     time.Time     `json:"created_at"`
	UpdatedAt     time.Time     `json:"updated_at"`
}

type FlagSegment struct {
	ID          string            `json:"id"`
	ProjectID   string            `json:"project_id"`
	Key         string            `json:"key"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Conditions  []FlagCondition   `json:"conditions"`
	OrGroups    [][]FlagCondition `json:"or_groups,omitempty"`
	IncludedIDs []string          `json:"included_ids"`
	ExcludedIDs []string          `json:"excluded_ids"`
	UpdatedAt   time.Time         `json:"updated_at"`
	CreatedAt   time.Time         `json:"created_at"`
}

type FlagRevision struct {
	ID            string    `json:"id"`
	FlagID        string    `json:"flag_id"`
	EnvironmentID string    `json:"environment_id"`
	Version       int       `json:"version"`
	SnapshotJSON  string    `json:"snapshot_json"`
	ActorID       string    `json:"actor_id"`
	ActorEmail    string    `json:"actor_email,omitempty"`
	Reason        string    `json:"reason"`
	CreatedAt     time.Time `json:"created_at"`
}

type FlagDefinitionsBundle struct {
	EnvironmentID  string                 `json:"environment_id"`
	EnvironmentKey string                 `json:"environment_key"`
	ProjectID      string                 `json:"project_id"`
	Version        int64                  `json:"version"`
	GeneratedAt    time.Time              `json:"generated_at"`
	Flags          []FeatureFlag          `json:"flags"`
	Segments       map[string]FlagSegment `json:"segments"`
	Cohorts        map[string]Cohort      `json:"cohorts,omitempty"`
	Namespaces     map[string]Namespace   `json:"namespaces,omitempty"`
	ReplayEnabled  bool                   `json:"replay_enabled"`
}

// --- Experiments, Namespaces & Metrics ---

type Namespace struct {
	ID          string            `json:"id"`
	ProjectID   string            `json:"project_id"`
	Key         string            `json:"key"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Allocations map[string][2]int `json:"allocations"` // experiment_id -> [startBps, endBps)
	CreatedAt   time.Time         `json:"created_at"`
}

const (
	MetricTypeBinomial   = "binomial"
	MetricTypeCount      = "count"
	MetricTypeRevenue    = "revenue"
	MetricTypeContinuous = "continuous"
	MetricTypeFunnel     = "funnel"
	MetricTypeRetention  = "retention"
	MetricTypeRatio      = "ratio"

	MetricDirIncrease = "increase_is_good"
	MetricDirDecrease = "decrease_is_good"
)

type Metric struct {
	ID               string    `json:"id"`
	ProjectID        string    `json:"project_id"`
	Name             string    `json:"name"`
	Description      string    `json:"description"`
	Type             string    `json:"type"`
	EventName        string    `json:"event_name"`
	DenominatorEvent string    `json:"denominator_event,omitempty"`
	PropertyName     string    `json:"property_name,omitempty"`
	FunnelSteps      []string  `json:"funnel_steps,omitempty"`
	WindowHours      int       `json:"window_hours"`
	Direction        string    `json:"direction"`
	IsGuardrail      bool      `json:"is_guardrail"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

const (
	ExperimentStatusDraft     = "draft"
	ExperimentStatusRunning   = "running"
	ExperimentStatusPaused    = "paused"
	ExperimentStatusConcluded = "concluded"
)

type ExperimentMetricRef struct {
	MetricID string `json:"metric_id"`
	Role     string `json:"role"` // "primary", "secondary", "guardrail"
}

type ExperimentVariant struct {
	Key       string `json:"key"`
	Name      string `json:"name"`
	IsControl bool   `json:"is_control"`
	WeightBps int    `json:"weight_bps"` // 0..10000
}

type Experiment struct {
	ID                   string                `json:"id"`
	ProjectID            string                `json:"project_id"`
	EnvironmentID        string                `json:"environment_id"`
	FlagID               string                `json:"flag_id"`
	FlagKey              string                `json:"flag_key,omitempty"`
	Name                 string                `json:"name"`
	Hypothesis           string                `json:"hypothesis"`
	Status               string                `json:"status"`
	Salt                 string                `json:"salt"`
	HashAttribute        string                `json:"hash_attribute"`
	NamespaceID          string                `json:"namespace_id,omitempty"`
	NamespaceStartBps    int                   `json:"namespace_start_bps"`
	NamespaceEndBps      int                   `json:"namespace_end_bps"`
	TrafficAllocationBps int                   `json:"traffic_allocation_bps"`
	Variants             []ExperimentVariant   `json:"variants"`
	Metrics              []ExperimentMetricRef `json:"metrics"`
	MinSampleSize        int                   `json:"min_sample_size"`
	MinDays              int                   `json:"min_days"`
	SignificanceLevel    float64               `json:"significance_level"`
	AutoStopOnGuardrail  bool                  `json:"auto_stop_on_guardrail"`
	WinnerVariant        string                `json:"winner_variant,omitempty"`
	StartedAt            *time.Time            `json:"started_at,omitempty"`
	EndedAt              *time.Time            `json:"ended_at,omitempty"`
	CreatedAt            time.Time             `json:"created_at"`
	UpdatedAt            time.Time             `json:"updated_at"`
}

type ExperimentRawVariantData struct {
	VariantKey  string
	Users       int64
	Conversions int64
	Sum         float64
	SumSquares  float64
	DenomSum    float64
	DenomSumSq  float64
	CrossSum    float64
	Values      []float64
}

type ExperimentHealthData struct {
	TotalUsers       int64                       `json:"total_users"`
	MultipleExposed  int64                       `json:"multiple_exposed"`
	ExposuresByDay   map[string]map[string]int64 `json:"exposures_by_day"` // date -> variant -> users
	CountsByVariant  map[string]int64            `json:"counts_by_variant"`
	BreakdownOptions []string                    `json:"breakdown_options"`
}

// --- Actions, Dashboards, Insights, Product Analytics & SQL ---

type ActionStep struct {
	EventName   string `json:"event_name"`
	URLContains string `json:"url_contains,omitempty"`
	Selector    string `json:"selector,omitempty"`
	Text        string `json:"text,omitempty"`
	Property    string `json:"property,omitempty"`
	Operator    string `json:"operator,omitempty"`
	Value       string `json:"value,omitempty"`
}

type Action struct {
	ID          string       `json:"id"`
	ProjectID   string       `json:"project_id"`
	Name        string       `json:"name"`
	Description string       `json:"description"`
	Steps       []ActionStep `json:"steps"`
	UpdatedAt   time.Time    `json:"updated_at"`
	CreatedAt   time.Time    `json:"created_at"`
}

type EventMeta struct {
	ProjectID   string    `json:"project_id"`
	EventName   string    `json:"event_name"`
	Description string    `json:"description"`
	Tags        []string  `json:"tags"`
	Verified    bool      `json:"verified"`
	Hidden      bool      `json:"hidden"`
	Volume30d   int64     `json:"volume_30d"`
	LastSeenAt  time.Time `json:"last_seen_at"`
}

type Dashboard struct {
	ID          string    `json:"id"`
	ProjectID   string    `json:"project_id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Pinned      bool      `json:"pinned"`
	Insights    []Insight `json:"insights,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type Insight struct {
	ID          string         `json:"id"`
	ProjectID   string         `json:"project_id"`
	DashboardID string         `json:"dashboard_id,omitempty"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Kind        string         `json:"kind"` // "trends", "funnel", "retention", "paths", "stickiness", "sql"
	QueryConfig map[string]any `json:"query_config"`
	ColSpan     int            `json:"col_span"` // 1 or 2
	SortOrder   int            `json:"sort_order"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
}

// PropertyFilter narrows the events a query reads.
//
// Source "event" (the default) reads the event's own properties and columns,
// "person" the properties of the event's person, "group" the properties of
// the event's group of GroupType, and "cohort" membership of the cohort whose
// id is Value (operator "in" or "not_in").
//
// Operators: equals, not_equals (a list value means any of / none of),
// contains, not_contains (case-insensitive), regex, not_regex, gt, gte, lt,
// lte, exists, not_exists.
type PropertyFilter struct {
	Source    string `json:"source,omitempty"`
	Property  string `json:"property"`
	Operator  string `json:"operator"`
	Value     any    `json:"value"`
	GroupType string `json:"group_type,omitempty"`
}

type FunnelQuery struct {
	ProjectID     string           `json:"project_id"`
	Steps         []string         `json:"steps"`
	Start         time.Time        `json:"start"`
	End           time.Time        `json:"end"`
	WindowSeconds int64            `json:"window_seconds"` // 0 = entire range
	OrderMode     string           `json:"order_mode"`     // "strict" | "any"
	Breakdown     string           `json:"breakdown"`      // e.g. "device_type", "country", "utm_source", "prop:plan", "flag:new-checkout"
	Filters       []PropertyFilter `json:"filters"`
	CohortID      string           `json:"cohort_id"`
	// GroupType counts groups of that type (workspaces) instead of persons.
	GroupType          string `json:"group_type"`
	FilterTestAccounts bool   `json:"filter_test_accounts"`
}

type FunnelBreakdownReport struct {
	Overall    *FunnelReport            `json:"overall"`
	Breakdowns map[string]*FunnelReport `json:"breakdowns,omitempty"`
	DropOffIDs map[int][]string         `json:"drop_off_sessions,omitempty"`
}

type RetentionQuery struct {
	ProjectID   string           `json:"project_id"`
	Start       time.Time        `json:"start"`
	End         time.Time        `json:"end"`
	Granularity string           `json:"granularity"` // "day" | "week" | "month"
	Periods     int              `json:"periods"`
	StartEvent  string           `json:"start_event"`  // "" = any
	ReturnEvent string           `json:"return_event"` // "" = any
	Filters     []PropertyFilter `json:"filters"`
	CohortID    string           `json:"cohort_id"`
	// GroupType follows groups of that type instead of persons.
	GroupType          string `json:"group_type"`
	FilterTestAccounts bool   `json:"filter_test_accounts"`
}

type TrendsQuery struct {
	ProjectID string        `json:"project_id"`
	Start     time.Time     `json:"start"`
	End       time.Time     `json:"end"`
	Interval  string        `json:"interval"` // "hour" | "day" | "week" | "month"
	Series    []TrendSeries `json:"series"`
	// Formulas combine the series by letter, A being the first:
	// "B / A * 100" is the share of A that did B.
	Formulas []string `json:"formulas"`
	// Breakdown splits each series by a property: an event property or
	// column ("$pathname", "plan"), "person:<key>" or "group:<type>:<key>".
	Breakdown      string `json:"breakdown"`
	BreakdownLimit int    `json:"breakdown_limit"`
	// Filters apply to every series, on top of each series' own.
	Filters            []PropertyFilter `json:"filters"`
	FilterTestAccounts bool             `json:"filter_test_accounts"`
	// CompareToPrevious adds each series over the period just before.
	CompareToPrevious bool `json:"compare_to_previous"`
}

// TrendSeries is one line of a trend: which events, and how to count them.
type TrendSeries struct {
	Event string `json:"event"`
	Name  string `json:"name,omitempty"`
	// Math: "total" (events), "unique_users", "unique_groups" (of
	// MathGroupType), "unique_sessions", or "sum", "avg", "min", "max" of
	// MathProperty.
	Math          string           `json:"math"`
	MathProperty  string           `json:"math_property,omitempty"`
	MathGroupType string           `json:"math_group_type,omitempty"`
	Filters       []PropertyFilter `json:"filters,omitempty"`
}

// UnmarshalJSON also takes a bare event name: "series": ["$pageview"].
func (t *TrendSeries) UnmarshalJSON(b []byte) error {
	var name string
	if err := json.Unmarshal(b, &name); err == nil {
		*t = TrendSeries{Event: name}
		return nil
	}
	type plain TrendSeries
	return json.Unmarshal(b, (*plain)(t))
}

type TrendSeriesResult struct {
	// Label is the series letter (A, B...) or the formula.
	Label          string `json:"label"`
	Name           string `json:"name"`
	Event          string `json:"event,omitempty"`
	Math           string `json:"math,omitempty"`
	BreakdownValue string `json:"breakdown_value,omitempty"`
	IsFormula      bool   `json:"is_formula,omitempty"`
	// Compare is "previous" for a series over the period before; its points
	// are keyed by the current period's buckets, in order.
	Compare string             `json:"compare,omitempty"`
	Points  map[string]float64 `json:"points"`
	Total   float64            `json:"total"`
}

type TrendsReport struct {
	Buckets []string            `json:"buckets"`
	Series  []TrendSeriesResult `json:"series"`
}

type PathLink struct {
	Step   int    `json:"step"`
	Source string `json:"source"`
	Target string `json:"target"`
	Count  int64  `json:"count"`
}

type PathsReport struct {
	Mode  string     `json:"mode"` // "pages" | "events"
	Links []PathLink `json:"links"`
	Nodes []string   `json:"nodes"`
}

type StickinessBucket struct {
	Days  int     `json:"days"`
	Users int64   `json:"users"`
	Pct   float64 `json:"pct"`
}

type StickinessReport struct {
	EventName  string             `json:"event_name"`
	TotalUsers int64              `json:"total_users"`
	MaxDays    int                `json:"max_days"`
	Buckets    []StickinessBucket `json:"buckets"`
}

type SQLQueryResult struct {
	Columns    []string `json:"columns"`
	Rows       [][]any  `json:"rows"`
	RowCount   int      `json:"row_count"`
	Truncated  bool     `json:"truncated"`
	DurationMs int64    `json:"duration_ms"`
}

// --- Error Tracking & Source Maps ---

type ErrorFrame struct {
	Filename string `json:"filename"`
	Function string `json:"function"`
	Line     int    `json:"line"`
	Col      int    `json:"col"`
}

type ErrorIssue struct {
	ID              string                      `json:"id"`
	ProjectID       string                      `json:"project_id"`
	Fingerprint     string                      `json:"fingerprint"`
	Type            string                      `json:"type"`
	Title           string                      `json:"title"`
	Culprit         string                      `json:"culprit"`
	Status          string                      `json:"status"` // open, resolved, ignored
	Release         string                      `json:"release"`
	FirstSeenAt     time.Time                   `json:"first_seen_at"`
	LastSeenAt      time.Time                   `json:"last_seen_at"`
	Occurrences     int64                       `json:"occurrences"`
	AffectedUsers   int64                       `json:"affected_users"`
	FlagCorrelation map[string]map[string]int64 `json:"flag_correlation,omitempty"`
}

type ErrorEvent struct {
	ID          string         `json:"id"`
	IssueID     string         `json:"issue_id"`
	ProjectID   string         `json:"project_id"`
	Message     string         `json:"message"`
	StackTrace  string         `json:"stack_trace"`
	Frames      []ErrorFrame   `json:"frames"`
	DistinctID  string         `json:"distinct_id"`
	SessionID   string         `json:"session_id"`
	ReplayID    string         `json:"replay_id,omitempty"`
	URL         string         `json:"url"`
	Browser     string         `json:"browser"`
	OS          string         `json:"os"`
	Release     string         `json:"release"`
	ActiveFlags map[string]any `json:"active_flags"`
	Context     map[string]any `json:"context"`
	Timestamp   time.Time      `json:"timestamp"`
}

type SourceMapRecord struct {
	ID          string    `json:"id"`
	ProjectID   string    `json:"project_id"`
	Release     string    `json:"release"`
	Filename    string    `json:"filename"`
	StoragePath string    `json:"-"`
	SizeBytes   int64     `json:"size_bytes"`
	CreatedAt   time.Time `json:"created_at"`
}

// --- Surveys & Webhooks ---

type SurveyQuestion struct {
	ID       string   `json:"id"`
	Type     string   `json:"type"` // "nps", "rating", "single_choice", "multi_choice", "yes_no", "open_text"
	Question string   `json:"question"`
	Choices  []string `json:"choices,omitempty"`
	Required bool     `json:"required,omitempty"`
}

type SurveyTargeting struct {
	URLContains string `json:"url_contains,omitempty"`
	EventName   string `json:"event_name,omitempty"`
	FlagKey     string `json:"flag_key,omitempty"`
	FlagVariant string `json:"flag_variant,omitempty"`
	CohortID    string `json:"cohort_id,omitempty"`
}

type Survey struct {
	ID            string           `json:"id"`
	ProjectID     string           `json:"project_id"`
	Name          string           `json:"name"`
	Description   string           `json:"description"`
	Active        bool             `json:"active"`
	Questions     []SurveyQuestion `json:"questions"`
	Targeting     SurveyTargeting  `json:"targeting"`
	ResponseCount int64            `json:"response_count"`
	CreatedAt     time.Time        `json:"created_at"`
	UpdatedAt     time.Time        `json:"updated_at"`
}

type SurveyResponse struct {
	ID          string         `json:"id"`
	SurveyID    string         `json:"survey_id"`
	ProjectID   string         `json:"project_id"`
	DistinctID  string         `json:"distinct_id"`
	SessionID   string         `json:"session_id"`
	Answers     map[string]any `json:"answers"`
	ActiveFlags map[string]any `json:"active_flags"`
	URL         string         `json:"url"`
	CreatedAt   time.Time      `json:"created_at"`
}

type Webhook struct {
	ID          string     `json:"id"`
	ProjectID   string     `json:"project_id"`
	Name        string     `json:"name"`
	URL         string     `json:"url"`
	Secret      string     `json:"secret,omitempty"`
	Format      string     `json:"format"` // "json", "slack", "discord"
	Events      []string   `json:"events"` // flag.updated, experiment.srm, experiment.guardrail, error.created, error.spike, survey.response, event.*
	Enabled     bool       `json:"enabled"`
	LastStatus  int        `json:"last_status"`
	LastError   string     `json:"last_error,omitempty"`
	LastFiredAt *time.Time `json:"last_fired_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

// --- Extended Store Interfaces ---

type IdentityStore interface {
	UpsertPerson(ctx context.Context, projectID, distinctID string, props map[string]any, ts time.Time) (*Person, error)
	AliasDistinctID(ctx context.Context, projectID, oldDistinctID, newDistinctID string) (*Person, error)
	GetPerson(ctx context.Context, projectID, personID string) (*Person, error)
	GetPersonByDistinctID(ctx context.Context, projectID, distinctID string) (*Person, error)
	ListPersons(ctx context.Context, projectID, search string, limit, offset int) ([]Person, int64, error)
	UpsertGroup(ctx context.Context, g *Group) error
	GetGroup(ctx context.Context, projectID, groupType, groupKey string) (*Group, error)
	ListGroups(ctx context.Context, projectID, groupType, search string, limit, offset int) ([]Group, int64, error)
	CreateCohort(ctx context.Context, c *Cohort) error
	GetCohort(ctx context.Context, projectID, cohortID string) (*Cohort, error)
	ListCohorts(ctx context.Context, projectID string) ([]Cohort, error)
	UpdateCohort(ctx context.Context, c *Cohort) error
	DeleteCohort(ctx context.Context, projectID, cohortID string) error
	EvaluateCohortMembers(ctx context.Context, projectID string, def CohortDefinition) (map[string]bool, error)
	CountCohort(ctx context.Context, projectID string, def CohortDefinition) (int64, error)
	// GroupTypeIndex gives the events column of a group type, mapping the
	// type to the next free column the first time it is seen.
	GroupTypeIndex(ctx context.Context, projectID, groupType string) (int, error)
	ListGroupTypes(ctx context.Context, projectID string) ([]GroupType, error)
	GetProjectSettings(ctx context.Context, projectID string) (*ProjectSettings, error)
	UpsertProjectSettings(ctx context.Context, s *ProjectSettings) error
}

type FlagStore interface {
	ListEnvironments(ctx context.Context, projectID string) ([]Environment, error)
	GetEnvironment(ctx context.Context, projectID, envID string) (*Environment, error)
	GetEnvironmentByKey(ctx context.Context, projectID, key string) (*Environment, error)
	CreateEnvironment(ctx context.Context, env *Environment) error
	RotateEnvironmentKeys(ctx context.Context, projectID, envID, pubKey, secKey string) (*Environment, error)
	ResolveAPIKey(ctx context.Context, apiKey string) (*APIKeyContext, error)

	ListFlags(ctx context.Context, projectID, envID string, includeArchived bool) ([]FeatureFlag, error)
	GetFlag(ctx context.Context, projectID, flagID, envID string) (*FeatureFlag, error)
	GetFlagByKey(ctx context.Context, projectID, flagKey, envID string) (*FeatureFlag, error)
	CreateFlag(ctx context.Context, flag *FeatureFlag, cfg *FlagConfig, actorID, reason string) error
	UpdateFlagMeta(ctx context.Context, flag *FeatureFlag) error
	UpdateFlagConfig(ctx context.Context, projectID, flagID, envID string, cfg *FlagConfig, actorID, reason string) (*FlagConfig, error)
	CopyFlagConfig(ctx context.Context, projectID, flagID, fromEnvID, toEnvID, actorID, reason string) (*FlagConfig, error)
	ArchiveFlag(ctx context.Context, projectID, flagID string, archived bool) error
	DeleteFlag(ctx context.Context, projectID, flagID string) error
	ListFlagRevisions(ctx context.Context, flagID, envID string, limit int) ([]FlagRevision, error)
	RollbackFlagConfig(ctx context.Context, projectID, flagID, envID string, targetVersion int, actorID, reason string) (*FlagConfig, error)
	BuildDefinitionsBundle(ctx context.Context, envID string) (*FlagDefinitionsBundle, error)
	ApplyDueFlagSchedules(ctx context.Context, now time.Time) ([]struct {
		ProjectID     string
		EnvironmentID string
		FlagKey       string
	}, error)

	ListSegments(ctx context.Context, projectID string) ([]FlagSegment, error)
	GetSegment(ctx context.Context, projectID, segID string) (*FlagSegment, error)
	CreateSegment(ctx context.Context, seg *FlagSegment) error
	UpdateSegment(ctx context.Context, seg *FlagSegment) error
	DeleteSegment(ctx context.Context, projectID, segID string) error
}

type ExperimentStore interface {
	ListNamespaces(ctx context.Context, projectID string) ([]Namespace, error)
	CreateNamespace(ctx context.Context, ns *Namespace) error
	DeleteNamespace(ctx context.Context, projectID, nsID string) error

	ListMetrics(ctx context.Context, projectID string) ([]Metric, error)
	GetMetric(ctx context.Context, projectID, metricID string) (*Metric, error)
	CreateMetric(ctx context.Context, m *Metric) error
	UpdateMetric(ctx context.Context, m *Metric) error
	DeleteMetric(ctx context.Context, projectID, metricID string) error

	ListExperiments(ctx context.Context, projectID string) ([]Experiment, error)
	ListRunningGuardrailExperiments(ctx context.Context) ([]Experiment, error)
	GetExperiment(ctx context.Context, projectID, expID string) (*Experiment, error)
	CreateExperiment(ctx context.Context, exp *Experiment) error
	UpdateExperiment(ctx context.Context, exp *Experiment) error
	DeleteExperiment(ctx context.Context, projectID, expID string) error
	QueryExperimentHealth(ctx context.Context, exp *Experiment, flagKey string) (*ExperimentHealthData, error)
	QueryExperimentMetricData(ctx context.Context, exp *Experiment, flagKey string, metric *Metric, breakdown string) ([]ExperimentRawVariantData, map[string][]ExperimentRawVariantData, error)
	QueryMetricBaseline(ctx context.Context, projectID string, metric *Metric, days int) (rate float64, mean float64, stddev float64, users int64, err error)
}

type AnalyticsStore interface {
	ListActions(ctx context.Context, projectID string) ([]Action, error)
	CreateAction(ctx context.Context, a *Action) error
	UpdateAction(ctx context.Context, a *Action) error
	DeleteAction(ctx context.Context, projectID, actionID string) error

	ListEventMeta(ctx context.Context, projectID string) ([]EventMeta, error)
	UpsertEventMeta(ctx context.Context, m *EventMeta) error

	ListDashboards(ctx context.Context, projectID string) ([]Dashboard, error)
	GetDashboard(ctx context.Context, projectID, dashID string) (*Dashboard, error)
	CreateDashboard(ctx context.Context, d *Dashboard) error
	UpdateDashboard(ctx context.Context, d *Dashboard) error
	DeleteDashboard(ctx context.Context, projectID, dashID string) error

	GetInsight(ctx context.Context, projectID, insightID string) (*Insight, error)
	ListInsights(ctx context.Context, projectID, dashID string) ([]Insight, error)
	CreateInsight(ctx context.Context, ins *Insight) error
	UpdateInsight(ctx context.Context, ins *Insight) error
	DeleteInsight(ctx context.Context, projectID, insightID string) error

	QueryFunnel(ctx context.Context, q FunnelQuery) (*FunnelBreakdownReport, error)
	QueryRetention(ctx context.Context, q RetentionQuery) (*RetentionReport, error)
	QueryTrends(ctx context.Context, q TrendsQuery) (*TrendsReport, error)
	QueryPaths(ctx context.Context, projectID, mode string, start, end time.Time, maxSteps int) (*PathsReport, error)
	QueryStickiness(ctx context.Context, projectID, eventName string, start, end time.Time) (*StickinessReport, error)
	ExecuteReadOnlySQL(ctx context.Context, projectID, query string, maxRows int) (*SQLQueryResult, error)
}

type ObservabilityStore interface {
	IngestErrorEvent(ctx context.Context, ev *ErrorEvent, errType, title, culprit, fingerprint string) (*ErrorIssue, bool, error)
	ListErrorIssues(ctx context.Context, projectID, status, search string, limit int) ([]ErrorIssue, error)
	GetErrorIssue(ctx context.Context, projectID, issueID string) (*ErrorIssue, []ErrorEvent, error)
	UpdateErrorIssueStatus(ctx context.Context, projectID, issueID, status string) error
	SaveSourceMap(ctx context.Context, sm *SourceMapRecord, content []byte) error
	ListSourceMaps(ctx context.Context, projectID, release string) ([]SourceMapRecord, error)
	LoadSourceMapContent(ctx context.Context, projectID, release, filename string) ([]byte, error)

	ListSurveys(ctx context.Context, projectID string) ([]Survey, error)
	ListActiveSurveys(ctx context.Context, projectID string) ([]Survey, error)
	GetSurvey(ctx context.Context, projectID, surveyID string) (*Survey, error)
	CreateSurvey(ctx context.Context, s *Survey) error
	UpdateSurvey(ctx context.Context, s *Survey) error
	DeleteSurvey(ctx context.Context, projectID, surveyID string) error
	RecordSurveyResponse(ctx context.Context, r *SurveyResponse) error
	ListSurveyResponses(ctx context.Context, projectID, surveyID string, limit int) ([]SurveyResponse, error)

	ListWebhooks(ctx context.Context, projectID string) ([]Webhook, error)
	CreateWebhook(ctx context.Context, w *Webhook) error
	UpdateWebhook(ctx context.Context, w *Webhook) error
	DeleteWebhook(ctx context.Context, projectID, hookID string) error
	RecordWebhookDelivery(ctx context.Context, hookID string, status int, lastErr string, firedAt time.Time) error

	PruneExpiredData(ctx context.Context, defaultRetentionDays int) (eventsDeleted int64, replaysDeleted int64, err error)
	BackupDatabase(ctx context.Context, destPath string) error
	ListSessionTimeline(ctx context.Context, projectID, sessionID string) ([]Event, error)
}

// Unused import guard for json.RawMessage.
var _ = json.RawMessage(nil)
