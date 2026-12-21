package server

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/traction-analytics/traction/internal/auth"
	"github.com/traction-analytics/traction/internal/billing"
	"github.com/traction-analytics/traction/internal/config"
	"github.com/traction-analytics/traction/internal/flags"
	"github.com/traction-analytics/traction/internal/ingest"
	"github.com/traction-analytics/traction/internal/metering"
	"github.com/traction-analytics/traction/internal/proxy"
	"github.com/traction-analytics/traction/internal/sdk"
	"github.com/traction-analytics/traction/internal/store"
)

type ctxKey string

const userCtxKey ctxKey = "user"

type Server struct {
	cfg         *config.Config
	bundle      *store.Bundle
	flusher     *ingest.BatchFlusher
	evaluator   *flags.Evaluator
	meter       *metering.Meter
	proxyMgr    *proxy.Manager
	ingestH     *ingest.Handler
	billingSvc  *billing.Service
	authLimiter *auth.RateLimiter
	webFS       fs.FS
	mux         *http.ServeMux
}

func New(
	cfg *config.Config,
	bundle *store.Bundle,
	flusher *ingest.BatchFlusher,
	evaluator *flags.Evaluator,
	meter *metering.Meter,
	billingSvc *billing.Service,
	webFS fs.FS,
) *Server {
	s := &Server{
		cfg:         cfg,
		bundle:      bundle,
		flusher:     flusher,
		evaluator:   evaluator,
		meter:       meter,
		proxyMgr:    proxy.NewManager(bundle.Meta),
		ingestH:     ingest.NewHandler(bundle.Meta, bundle.Replays, flusher, evaluator, meter),
		billingSvc:  billingSvc,
		authLimiter: auth.NewRateLimiter(30, 15),
		webFS:       webFS,
		mux:         http.NewServeMux(),
	}
	s.registerRoutes()
	return s
}

func (s *Server) ProxyManager() *proxy.Manager {
	return s.proxyMgr
}

func (s *Server) Close() {
	s.authLimiter.Close()
}

func (s *Server) Handler() http.Handler {
	return s.securityHeaders(s.proxyHostGuard(s.mux))
}

func (s *Server) proxyHostGuard(next http.Handler) http.Handler {
	allowedProxyPaths := map[string]bool{
		"/sdk.js":       true,
		"/t.js":         true,
		"/ingest/batch": true,
		"/ingest/flags": true,
		"/ingest/replay": true,
		"/e":            true,
		"/f":            true,
		"/r":            true,
		"/healthz":      true,
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p := s.proxyMgr.LookupHost(r.Context(), r.Host); p != nil {
			w.Header().Set("X-Traction-Proxy", p.ID)
			if !allowedProxyPaths[r.URL.Path] {
				writeError(w, http.StatusNotFound, "not found on analytics proxy host")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Ingestion and SDK endpoints have their own CORS headers and may be loaded cross-origin.
		p := r.URL.Path
		isPublicIngest := strings.HasPrefix(p, "/ingest/") || p == "/sdk.js" || p == "/t.js" || p == "/e" || p == "/f" || p == "/r"
		if !isPublicIngest {
			w.Header().Set("X-Frame-Options", "DENY")
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) registerRoutes() {
	// Health check
	s.mux.HandleFunc("GET /healthz", s.handleHealthz)

	// Embedded JS SDK (standard + adblock-resilient short alias)
	s.mux.HandleFunc("GET /sdk.js", sdk.ServeHTTP)
	s.mux.HandleFunc("GET /t.js", sdk.ServeHTTP)

	// Public high-performance ingestion & flag evaluation (standard + short proxy aliases)
	s.mux.HandleFunc("POST /ingest/batch", s.ingestH.HandleBatch)
	s.mux.HandleFunc("OPTIONS /ingest/batch", s.ingestH.HandleBatch)
	s.mux.HandleFunc("POST /e", s.ingestH.HandleBatch)
	s.mux.HandleFunc("OPTIONS /e", s.ingestH.HandleBatch)

	s.mux.HandleFunc("POST /ingest/flags", s.ingestH.HandleFlags)
	s.mux.HandleFunc("OPTIONS /ingest/flags", s.ingestH.HandleFlags)
	s.mux.HandleFunc("POST /f", s.ingestH.HandleFlags)
	s.mux.HandleFunc("OPTIONS /f", s.ingestH.HandleFlags)

	s.mux.HandleFunc("POST /ingest/replay", s.ingestH.HandleReplay)
	s.mux.HandleFunc("OPTIONS /ingest/replay", s.ingestH.HandleReplay)
	s.mux.HandleFunc("POST /r", s.ingestH.HandleReplay)
	s.mux.HandleFunc("OPTIONS /r", s.ingestH.HandleReplay)

	// Stripe webhook (raw body, verified via Stripe-Signature)
	s.mux.HandleFunc("POST /api/webhooks/stripe", s.billingSvc.HandleWebhook)
	s.mux.HandleFunc("GET /api/billing/plans", s.handleListPlans)

	// Auth routes (rate-limited)
	s.mux.HandleFunc("POST /api/auth/signup", s.rateLimitAuth(s.handleSignup))
	s.mux.HandleFunc("POST /api/auth/login", s.rateLimitAuth(s.handleLogin))
	s.mux.HandleFunc("POST /api/auth/logout", s.handleLogout)
	s.mux.HandleFunc("GET /api/auth/me", s.requireAuth(s.handleMe))

	// Organizations & RBAC
	s.mux.HandleFunc("GET /api/orgs", s.requireAuth(s.handleListOrgs))
	s.mux.HandleFunc("POST /api/orgs", s.requireAuth(s.handleCreateOrg))
	s.mux.HandleFunc("GET /api/orgs/{orgId}/usage", s.requireAuth(s.handleGetOrgUsage))
	s.mux.HandleFunc("GET /api/orgs/{orgId}/members", s.requireAuth(s.handleListMembers))
	s.mux.HandleFunc("POST /api/orgs/{orgId}/members", s.requireAuth(s.handleAddMember))
	s.mux.HandleFunc("DELETE /api/orgs/{orgId}/members/{userId}", s.requireAuth(s.handleRemoveMember))

	// Managed Reverse Proxies
	s.mux.HandleFunc("GET /api/orgs/{orgId}/proxies", s.requireAuth(s.handleListProxies))
	s.mux.HandleFunc("POST /api/orgs/{orgId}/proxies", s.requireAuth(s.handleCreateProxy))
	s.mux.HandleFunc("POST /api/orgs/{orgId}/proxies/{proxyId}/verify", s.requireAuth(s.handleVerifyProxy))
	s.mux.HandleFunc("DELETE /api/orgs/{orgId}/proxies/{proxyId}", s.requireAuth(s.handleDeleteProxy))

	// Billing
	s.mux.HandleFunc("POST /api/billing/checkout", s.requireAuth(s.handleBillingCheckout))
	s.mux.HandleFunc("POST /api/billing/portal", s.requireAuth(s.handleBillingPortal))

	// Projects
	s.mux.HandleFunc("GET /api/orgs/{orgId}/projects", s.requireAuth(s.handleListProjects))
	s.mux.HandleFunc("POST /api/orgs/{orgId}/projects", s.requireAuth(s.handleCreateProject))
	s.mux.HandleFunc("PATCH /api/projects/{projectId}", s.requireAuth(s.handleUpdateProject))
	s.mux.HandleFunc("POST /api/projects/{projectId}/rotate-keys", s.requireAuth(s.handleRotateProjectKeys))
	s.mux.HandleFunc("DELETE /api/projects/{projectId}", s.requireAuth(s.handleDeleteProject))
	s.mux.HandleFunc("POST /api/projects/{projectId}/test-event", s.requireAuth(s.handleSendTestEvent))

	// Analytics
	s.mux.HandleFunc("GET /api/projects/{projectId}/analytics/web", s.requireAuth(s.handleWebAnalytics))
	s.mux.HandleFunc("GET /api/projects/{projectId}/events", s.requireAuth(s.handleListEvents))
	s.mux.HandleFunc("GET /api/projects/{projectId}/events/names", s.requireAuth(s.handleListEventNames))
	s.mux.HandleFunc("POST /api/projects/{projectId}/analytics/funnel", s.requireAuth(s.handleFunnel))
	s.mux.HandleFunc("GET /api/projects/{projectId}/analytics/retention", s.requireAuth(s.handleRetention))

	// Session Replays
	s.mux.HandleFunc("GET /api/projects/{projectId}/replays", s.requireAuth(s.handleListReplays))
	s.mux.HandleFunc("GET /api/projects/{projectId}/replays/{replayId}", s.requireAuth(s.handleGetReplay))

	// Feature Flags
	s.mux.HandleFunc("GET /api/projects/{projectId}/flags", s.requireAuth(s.handleListFlags))
	s.mux.HandleFunc("POST /api/projects/{projectId}/flags", s.requireAuth(s.handleCreateFlag))
	s.mux.HandleFunc("PATCH /api/projects/{projectId}/flags/{flagId}", s.requireAuth(s.handleUpdateFlag))
	s.mux.HandleFunc("DELETE /api/projects/{projectId}/flags/{flagId}", s.requireAuth(s.handleDeleteFlag))

	// Frontend SPA (served from embedded Vite dist/)
	s.mux.HandleFunc("/", s.handleSPA)
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	dbOK := true
	dbErr := ""
	if err := s.bundle.Ping(ctx); err != nil {
		dbOK = false
		dbErr = err.Error()
	}

	status := http.StatusOK
	if !dbOK {
		status = http.StatusServiceUnavailable
	}

	writeJSON(w, status, map[string]any{
		"status":      map[bool]string{true: "ok", false: "degraded"}[dbOK],
		"db":          map[string]any{"connected": dbOK, "error": dbErr},
		"ingestion":   s.flusher.Stats(),
		"mode":        s.cfg.Mode,
		"self_hosted": s.cfg.SelfHosted,
	})
}

func (s *Server) handleSPA(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/ingest/") {
		writeError(w, http.StatusNotFound, "endpoint not found")
		return
	}
	if s.webFS == nil {
		writeJSON(w, http.StatusOK, map[string]any{"service": "traction", "status": "api-only"})
		return
	}

	clean := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if clean == "" || clean == "." {
		clean = "index.html"
	}

	// Serve static file if it exists in embedded FS; otherwise fallback to index.html for React Router.
	if f, err := s.webFS.Open(clean); err == nil {
		stat, statErr := f.Stat()
		_ = f.Close()
		if statErr == nil && !stat.IsDir() {
			if strings.HasPrefix(clean, "assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			http.FileServer(http.FS(s.webFS)).ServeHTTP(w, r)
			return
		}
	}

	indexBytes, err := fs.ReadFile(s.webFS, "index.html")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(indexBytes)
}

func (s *Server) rateLimitAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ip := auth.ClientIP(r)
		if !s.authLimiter.Allow(ip) {
			writeError(w, http.StatusTooManyRequests, "too many authentication attempts; please wait a moment")
			return
		}
		next(w, r)
	}
}

func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := auth.ReadSessionToken(r)
		if token == "" {
			writeError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		sess, err := s.bundle.Meta.GetSession(r.Context(), auth.HashToken(token))
		if err != nil || sess.ExpiresAt.Before(time.Now().UTC()) {
			writeError(w, http.StatusUnauthorized, "invalid or expired session")
			return
		}
		u, err := s.bundle.Meta.GetUserByID(r.Context(), sess.UserID)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "user not found")
			return
		}
		ctx := context.WithValue(r.Context(), userCtxKey, u)
		next(w, r.WithContext(ctx))
	}
}

func currentUser(r *http.Request) *store.User {
	u, _ := r.Context().Value(userCtxKey).(*store.User)
	return u
}

func (s *Server) requireOrgRole(r *http.Request, orgID, minRole string) (string, error) {
	u := currentUser(r)
	if u == nil {
		return "", store.ErrForbidden
	}
	role, err := s.bundle.Meta.GetMemberRole(r.Context(), orgID, u.ID)
	if err != nil {
		return "", store.ErrForbidden
	}
	if store.RoleRank(role) < store.RoleRank(minRole) {
		return role, store.ErrForbidden
	}
	return role, nil
}

func (s *Server) requireProjectRole(r *http.Request, projectID, minRole string) (*store.Project, string, error) {
	proj, err := s.bundle.Meta.GetProject(r.Context(), projectID)
	if err != nil {
		return nil, "", err
	}
	role, err := s.requireOrgRole(r, proj.OrganizationID, minRole)
	if err != nil {
		return nil, "", err
	}
	return proj, role, nil
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		return err
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		slog.Error("writeJSON failed", "err", err)
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}

func handleStoreErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "resource not found")
	case errors.Is(err, store.ErrForbidden):
		writeError(w, http.StatusForbidden, "insufficient permissions for this resource")
	case errors.Is(err, store.ErrConflict):
		writeError(w, http.StatusConflict, "resource already exists")
	default:
		slog.Error("internal api error", "err", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
	}
}

func parseTimeRange(rangeStr string) (time.Time, time.Time) {
	end := time.Now().UTC()
	switch strings.ToLower(strings.TrimSpace(rangeStr)) {
	case "24h", "1d":
		return end.Add(-24 * time.Hour), end
	case "7d":
		return end.AddDate(0, 0, -7), end
	case "90d":
		return end.AddDate(0, 0, -90), end
	default:
		return end.AddDate(0, 0, -30), end
	}
}
