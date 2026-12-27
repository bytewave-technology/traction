// Package access says what a connected agent may do: the permissions there
// are, which of them a grant holds, and how a request can only narrow them.
//
// A call is allowed when three things agree: the person's role in the
// organization (checked by the API handlers, on every call), the grant's
// permissions and projects (this package), and the organization's policy.
package access

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/traction-analytics/traction/internal/store"
)

// Level is one step of access to a resource. The levels of a resource are
// ordered, and each includes the ones before it.
type Level struct {
	Action      string `json:"action"`
	Description string `json:"description"`
	// Role is the lowest role that can use this level.
	Role string `json:"role"`
	// Sensitive levels are never part of a preset other than full access.
	Sensitive bool `json:"sensitive"`
}

// Resource is one part of the product. A permission is written
// "resource:action", like "flags:write".
type Resource struct {
	Key    string  `json:"key"`
	Title  string  `json:"title"`
	Group  string  `json:"group"`
	Levels []Level `json:"levels"`
	// OrgWide resources belong to the organization: a grant limited to some
	// projects cannot use them.
	OrgWide bool `json:"org_wide"`
}

const (
	v  = store.RoleViewer
	mb = store.RoleMember
	ad = store.RoleAdmin
	ow = store.RoleOwner
)

// Resources is the whole catalog, in the order people see it.
var Resources = []Resource{
	{Key: "analytics", Title: "Analytics", Group: "Data", Levels: []Level{
		{"read", "Read web analytics, events, trends, funnels, retention and paths", v, false}}},
	{Key: "sql", Title: "SQL", Group: "Data", Levels: []Level{
		{"read", "Run read-only SQL over all data of the project, people, replays and errors included", mb, false}}},
	{Key: "people", Title: "People and groups", Group: "Data", Levels: []Level{
		{"read", "Read people, groups and cohorts, with their properties", v, false},
		{"write", "Create and change cohorts and group properties", mb, false}}},
	{Key: "replays", Title: "Session replays", Group: "Data", Levels: []Level{
		{"read", "Read the list of recordings and what happened in each", v, false}}},
	{Key: "errors", Title: "Errors", Group: "Data", Levels: []Level{
		{"read", "Read errors, stack traces and source maps", v, false},
		{"write", "Resolve, ignore and reopen errors, and upload source maps", mb, false}}},

	{Key: "insights", Title: "Dashboards and insights", Group: "Product", Levels: []Level{
		{"read", "Open dashboards and saved insights", v, false},
		{"write", "Create, change and delete dashboards and insights", mb, false}}},
	{Key: "definitions", Title: "Event dictionary", Group: "Product", Levels: []Level{
		{"read", "Read event descriptions and actions", v, false},
		{"write", "Describe events, and create, change and delete actions", mb, false}}},
	{Key: "flags", Title: "Feature flags", Group: "Product", Levels: []Level{
		{"read", "Read flags, segments, history and test a flag for one person", v, false},
		{"write", "Create flags, switched off, and change them outside production", mb, false},
		{"release", "Change what people get in production, and archive or delete flags", mb, true}}},
	{Key: "experiments", Title: "Experiments", Group: "Product", Levels: []Level{
		{"read", "Read experiments, results and metrics", v, false},
		{"write", "Create and delete drafts and metrics. Running one in production also needs feature flags in production", mb, false}}},
	{Key: "surveys", Title: "Surveys", Group: "Product", Levels: []Level{
		{"read", "Read surveys and answers", v, false},
		{"write", "Create, change, publish and delete surveys", mb, false}}},

	{Key: "project", Title: "Projects and settings", Group: "Administration", Levels: []Level{
		{"read", "Read project settings and environments", v, false},
		{"write", "Create projects and environments, and change settings", ad, true},
		{"delete", "Delete a project with all its data", ow, true}}},
	{Key: "webhooks", Title: "Alerts", Group: "Administration", Levels: []Level{
		{"read", "Read where alerts are sent", v, false},
		{"write", "Create, change and delete alerts, which send data out of Traction", ad, true}}},
	{Key: "keys", Title: "Secret keys", Group: "Administration", Levels: []Level{
		{"read", "Reveal secret API keys", ad, true},
		{"write", "Replace API keys, which stops the old ones at once", ad, true}}},
	{Key: "members", Title: "Members", Group: "Administration", OrgWide: true, Levels: []Level{
		{"read", "Read who is in the organization and their roles", v, false},
		{"write", "Add and remove people, and change roles", ad, true}}},
	{Key: "domains", Title: "Proxy domains", Group: "Administration", OrgWide: true, Levels: []Level{
		{"read", "Read proxy domains", v, false},
		{"write", "Add, check and delete proxy domains", ad, true}}},
	{Key: "billing", Title: "Usage and billing", Group: "Administration", OrgWide: true, Levels: []Level{
		{"read", "Read usage, limits and plans", v, false},
		{"write", "Create checkout and billing links for a person to open", ad, true}}},
	{Key: "maintenance", Title: "Backups and cleanup", Group: "Administration", OrgWide: true, Levels: []Level{
		{"write", "Back up the whole server, and delete data past its retention", ow, true}}},
}

// Preset is a ready choice of permissions.
type Preset struct {
	Key         string   `json:"key"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Scopes      []string `json:"scopes"`
}

const (
	PresetRead  = "read"
	PresetBuild = "build"
	PresetFull  = "full"
)

// Presets go from the least access to the most.
func Presets() []Preset {
	pick := func(keep func(Level) bool) []string {
		var out []string
		for _, r := range Resources {
			best := ""
			for _, l := range r.Levels {
				if keep(l) {
					best = r.Key + ":" + l.Action
				}
			}
			if best != "" {
				out = append(out, best)
			}
		}
		return out
	}
	return []Preset{
		{PresetRead, "Read only", "Answer questions about your data. Changes nothing.", pick(func(l Level) bool { return l.Action == "read" && !l.Sensitive })},
		{PresetBuild, "Read and create", "Also create dashboards, flags, experiments and surveys. Cannot change flags in production, settings or members.", pick(func(l Level) bool { return !l.Sensitive })},
		{PresetFull, "Full access", "Everything your role can do, production flags, keys and deletions included.", pick(func(Level) bool { return true })},
	}
}

// PresetScopes are the permissions of a preset, or nil when there is none
// with this key.
func PresetScopes(key string) []string {
	for _, p := range Presets() {
		if p.Key == key {
			return p.Scopes
		}
	}
	return nil
}

func find(scope string) (Resource, int, bool) {
	key, action, _ := strings.Cut(scope, ":")
	for _, r := range Resources {
		if r.Key == key {
			for i, l := range r.Levels {
				if l.Action == action {
					return r, i, true
				}
			}
		}
	}
	return Resource{}, 0, false
}

// RoleFor is the lowest role that can use a permission.
func RoleFor(scope string) string {
	if r, i, ok := find(scope); ok {
		return r.Levels[i].Role
	}
	return store.RoleViewer
}

// Known says if a permission exists.
func Known(scope string) bool { _, _, ok := find(scope); return ok }

// Describe is what a permission lets one do, for people.
func Describe(scope string) string {
	r, i, ok := find(scope)
	if !ok {
		return scope
	}
	return r.Levels[i].Description
}

// Has says if a set of permissions includes one, on its own or through a
// higher level of the same resource.
func Has(scopes []string, need string) bool {
	nr, ni, ok := find(need)
	if !ok {
		return false
	}
	for _, s := range scopes {
		if r, i, ok := find(s); ok && r.Key == nr.Key && i >= ni {
			return true
		}
	}
	return false
}

// Normalize drops unknown permissions and keeps the highest level of each
// resource, in the catalog's order.
func Normalize(scopes []string) []string {
	best := map[string]int{}
	for _, s := range scopes {
		if r, i, ok := find(strings.TrimSpace(s)); ok {
			if cur, seen := best[r.Key]; !seen || i > cur {
				best[r.Key] = i
			}
		}
	}
	out := []string{}
	for _, r := range Resources {
		if i, ok := best[r.Key]; ok {
			out = append(out, r.Key+":"+r.Levels[i].Action)
		}
	}
	return out
}

// ReadOnly lowers a set of permissions to reading. Revealing secret keys goes
// away too: nothing that only looks needs them.
func ReadOnly(scopes []string) []string {
	var out []string
	for _, s := range scopes {
		if r, _, ok := find(s); ok && r.Levels[0].Action == "read" && !r.Levels[0].Sensitive {
			out = append(out, r.Key+":read")
		}
	}
	return Normalize(out)
}

// Union joins two sets of permissions.
func Union(a, b []string) []string { return Normalize(append(slices.Clone(a), b...)) }

// AllowsProject says if a grant reaches a project of its organization.
func AllowsProject(g *store.AccessGrant, projectID string) bool {
	return len(g.ProjectIDs) == 0 || slices.Contains(g.ProjectIDs, projectID)
}

// OrgWide says if a grant reaches the organization itself, not only some of
// its projects.
func OrgWide(g *store.AccessGrant) bool { return len(g.ProjectIDs) == 0 }

// Narrow applies what a request asks for itself: less than the grant, never
// more.
func Narrow(g *store.AccessGrant, readOnly bool, projectID string) (*store.AccessGrant, error) {
	out := *g
	if readOnly {
		out.Scopes = ReadOnly(g.Scopes)
	}
	if projectID != "" {
		if !AllowsProject(g, projectID) {
			return nil, fmt.Errorf("%w: this connection does not reach project %s", store.ErrForbidden, projectID)
		}
		out.ProjectIDs = []string{projectID}
	}
	return &out, nil
}

// ErrScope is a permission the grant does not hold.
type ErrScope struct{ Scope string }

func (e *ErrScope) Error() string { return "this connection has no " + e.Scope + " permission" }
func (e *ErrScope) Unwrap() error { return store.ErrForbidden }

// MissingScope gives the permission an error asks for, if it is about one.
func MissingScope(err error) (string, bool) {
	var e *ErrScope
	if errors.As(err, &e) {
		return e.Scope, true
	}
	return "", false
}

type ctxKey struct{}

// WithGrant marks a request as made by a connected agent. The API handlers
// then hold it to the grant as well as to the person's role.
func WithGrant(ctx context.Context, g *store.AccessGrant) context.Context {
	return context.WithValue(ctx, ctxKey{}, g)
}

// GrantFrom is the grant a request runs under, or nil for a person signed in.
func GrantFrom(ctx context.Context) *store.AccessGrant {
	g, _ := ctx.Value(ctxKey{}).(*store.AccessGrant)
	return g
}

// Require fails when the request runs under a grant without a permission. A
// person signed in has no grant, and passes: their role is what counts.
func Require(ctx context.Context, scope string) error {
	if g := GrantFrom(ctx); g != nil && !Has(g.Scopes, scope) {
		return &ErrScope{Scope: scope}
	}
	return nil
}

// AllScopes lists every permission, sorted.
func AllScopes() []string {
	var out []string
	for _, r := range Resources {
		for _, l := range r.Levels {
			out = append(out, r.Key+":"+l.Action)
		}
	}
	sort.Strings(out)
	return out
}

// Policy modes: what an organization lets agents do, whatever their grants.
const (
	PolicyFull     = "full"
	PolicyReadOnly = "read_only"
	PolicyOff      = "off"
)

// ValidPolicy says if a policy mode exists.
func ValidPolicy(mode string) bool {
	return mode == PolicyFull || mode == PolicyReadOnly || mode == PolicyOff
}

// ErrPolicyOff is returned when an organization turned agents off.
var ErrPolicyOff = errors.New("this organization does not allow connected agents")
