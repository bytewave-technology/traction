package store

import (
	"context"
	"errors"
	"time"
)

// Kinds of grant.
const (
	GrantOAuth    = "oauth" // an app connected through the browser
	GrantPersonal = "token" // a token made by hand, for clients without OAuth
)

// AccessGrant is what one person let one agent do in one organization. It
// never gives more than the person's own role.
type AccessGrant struct {
	ID             string     `json:"id"`
	UserID         string     `json:"user_id"`
	UserEmail      string     `json:"user_email"`
	UserName       string     `json:"user_name"`
	OrganizationID string     `json:"organization_id"`
	Kind           string     `json:"kind"`
	Name           string     `json:"name"`
	ClientID       string     `json:"-"`
	Scopes         []string   `json:"scopes"`
	ProjectIDs     []string   `json:"project_ids"` // none: every project, the future ones included
	TokenHint      string     `json:"token_hint,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	ExpiresAt      *time.Time `json:"expires_at,omitempty"`
	LastUsedAt     *time.Time `json:"last_used_at,omitempty"`
	RevokedAt      *time.Time `json:"revoked_at,omitempty"`
}

// Active says if a grant can still be used.
func (g *AccessGrant) Active(now time.Time) bool {
	return g.RevokedAt == nil && (g.ExpiresAt == nil || g.ExpiresAt.After(now))
}

// Kinds of token.
const (
	TokenPersonal = "personal"
	TokenAccess   = "access"
	TokenRefresh  = "refresh"
)

// AccessToken is a secret of a grant. Only its hash is kept.
type AccessToken struct {
	Hash      string
	Kind      string
	ExpiresAt time.Time // zero: it lasts as long as the grant
}

// OAuthClient is an app that registered itself.
type OAuthClient struct {
	ID           string
	Name         string
	RedirectURIs []string
	CreatedAt    time.Time
}

// OAuthCode is an approved request waiting to be exchanged for tokens.
type OAuthCode struct {
	Hash        string
	ClientID    string
	RedirectURI string
	Challenge   string
	Grant       AccessGrant
	ExpiresAt   time.Time
}

// AgentActivity is one call made by an agent.
type AgentActivity struct {
	ID             string    `json:"id"`
	OrganizationID string    `json:"organization_id"`
	GrantID        string    `json:"grant_id"`
	GrantName      string    `json:"grant_name"`
	UserID         string    `json:"user_id"`
	UserEmail      string    `json:"user_email"`
	ProjectID      string    `json:"project_id,omitempty"`
	ProjectName    string    `json:"project_name,omitempty"`
	Tool           string    `json:"tool"`
	Access         string    `json:"access"` // read, write, destructive
	Arguments      string    `json:"arguments"`
	Status         string    `json:"status"` // ok, error, denied, waiting, declined
	Message        string    `json:"message,omitempty"`
	DurationMs     int64     `json:"duration_ms"`
	CreatedAt      time.Time `json:"created_at"`
}

// ActivityQuery filters the activity of an organization's agents.
type ActivityQuery struct {
	OrganizationID string
	UserID         string // "" for everyone's
	GrantID        string
	ChangesOnly    bool
	Before         time.Time
	Limit          int
}

// ErrTokenReused says a refresh token was used twice, which means it leaked:
// its grant is revoked.
var ErrTokenReused = errors.New("refresh token was already used")

// AccessStore keeps the agents people connect, their secrets, and what they
// did.
type AccessStore interface {
	CreateGrant(ctx context.Context, g *AccessGrant, tokens ...AccessToken) error
	// GetGrantByToken finds the live grant of a live token of a kind.
	GetGrantByToken(ctx context.Context, hash string, now time.Time, kinds ...string) (*AccessGrant, error)
	GetGrant(ctx context.Context, id string) (*AccessGrant, error)
	// ListGrants lists the live grants of an organization, of one person when
	// userID is set.
	ListGrants(ctx context.Context, orgID, userID string, now time.Time) ([]AccessGrant, error)
	RevokeGrant(ctx context.Context, id string, at time.Time) error
	TouchGrant(ctx context.Context, id string, at time.Time) error

	// RotateRefreshToken spends a refresh token of a client and stores the new
	// pair. A token spent longer than grace ago revokes the grant.
	RotateRefreshToken(ctx context.Context, hash, clientID string, now time.Time, grace time.Duration, grantExpires time.Time, tokens ...AccessToken) (*AccessGrant, error)

	CreateOAuthClient(ctx context.Context, c *OAuthClient) error
	GetOAuthClient(ctx context.Context, id string) (*OAuthClient, error)
	SaveOAuthCode(ctx context.Context, c *OAuthCode) error
	GetOAuthCode(ctx context.Context, hash string) (*OAuthCode, error)
	// SpendOAuthCode turns a code into its grant, once. A second use revokes
	// the grant and gives ErrTokenReused.
	SpendOAuthCode(ctx context.Context, hash string, now time.Time, g *AccessGrant, tokens ...AccessToken) error

	// AgentPolicy is what an organization lets agents do.
	AgentPolicy(ctx context.Context, orgID string) (string, error)
	SetAgentPolicy(ctx context.Context, orgID, mode string) error

	RecordAgentActivity(ctx context.Context, a *AgentActivity) error
	ListAgentActivity(ctx context.Context, q ActivityQuery) ([]AgentActivity, error)

	// PruneAccess deletes what no longer serves: spent and expired secrets,
	// clients nobody connected, and activity older than activityBefore.
	PruneAccess(ctx context.Context, now, activityBefore time.Time) error
}
