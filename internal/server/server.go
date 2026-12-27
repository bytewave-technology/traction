package server

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/traction-analytics/traction/internal/access"
	"github.com/traction-analytics/traction/internal/auth"
	"github.com/traction-analytics/traction/internal/billing"
	"github.com/traction-analytics/traction/internal/config"
	"github.com/traction-analytics/traction/internal/flags"
	"github.com/traction-analytics/traction/internal/ingest"
	"github.com/traction-analytics/traction/internal/mcp"
	"github.com/traction-analytics/traction/internal/metering"
	"github.com/traction-analytics/traction/internal/oauth"
	"github.com/traction-analytics/traction/internal/proxy"
	"github.com/traction-analytics/traction/internal/sdk"
	"github.com/traction-analytics/traction/internal/store"
	"github.com/traction-analytics/traction/internal/webhooks"
)

type ctxKey string

const userCtxKey ctxKey = "user"

type Server struct {
	cfg         *config.Config
	bundle      *store.Bundle
	flusher     *ingest.BatchFlusher
	evaluator   *flags.Evaluator
	streamHub   *flags.StreamHub
	scheduler   *flags.Scheduler
	webhooks    *webhooks.Dispatcher
	meter       *metering.Meter
	proxyMgr    *proxy.Manager
	ingestH     *ingest.Handler
	billingSvc  *billing.Service
	authLimiter *auth.RateLimiter
	webFS       fs.FS
	mux         *http.ServeMux
	stopBg      chan struct{}
	demoMu      sync.Mutex
	oauth       *oauth.Server
	mcp         *mcp.Server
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
	hub := flags.NewStreamHub()
	wh := webhooks.NewDispatcher(bundle.Observability)
	ingestH := ingest.NewHandler(bundle, flusher, evaluator, meter, hub, wh)
	sched := flags.NewScheduler(bundle.Flags, hub, time.Minute)
	sched.Start()

	s := &Server{
		cfg:         cfg,
		bundle:      bundle,
		flusher:     flusher,
		evaluator:   evaluator,
		streamHub:   hub,
		scheduler:   sched,
		webhooks:    wh,
		meter:       meter,
		proxyMgr:    proxy.NewManager(bundle.Meta),
		ingestH:     ingestH,
		billingSvc:  billingSvc,
		authLimiter: auth.NewRateLimiter(30, 15),
		webFS:       webFS,
		mux:         http.NewServeMux(),
		stopBg:      make(chan struct{}),
	}
	s.oauth = oauth.NewServer(bundle.Access, cfg.AppURL)
	s.mcp = mcp.NewServer(mcp.Options{
		AppURL: cfg.AppURL, Meta: bundle.Meta, Flags: bundle.Flags, Access: bundle.Access,
		Dispatch: s.dispatch, MetadataURL: s.oauth.ResourceMetadataURL(),
	})
	s.registerRoutes()
	s.startGuardrailMonitor()
	s.startAccessCleanup()
	return s
}

func (s *Server) startGuardrailMonitor() {
	go func() {
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				s.CheckGuardrails(ctx)
				cancel()
			case <-s.stopBg:
				return
			}
		}
	}()
}

func (s *Server) ProxyManager() *proxy.Manager {
	return s.proxyMgr
}

func (s *Server) Close() {
	if s.stopBg != nil {
		close(s.stopBg)
		s.stopBg = nil
	}
	if s.scheduler != nil {
		s.scheduler.Stop()
	}
	s.authLimiter.Close()
	s.mcp.Close()
	s.oauth.Close()
}

func (s *Server) Handler() http.Handler {
	return s.securityHeaders(s.proxyHostGuard(compress(s.mux)))
}

func (s *Server) proxyHostGuard(next http.Handler) http.Handler {
	allowedProxyPaths := map[string]bool{
		"/sdk.js":                   true,
		"/t.js":                     true,
		"/rrweb.js":                 true,
		"/r.js":                     true,
		"/ingest/batch":             true,
		"/ingest/flags":             true,
		"/ingest/flags/definitions": true,
		"/ingest/flags/stream":      true,
		"/ingest/replay":            true,
		"/ingest/error":             true,
		"/ingest/surveys":           true,
		"/ingest/survey":            true,
		"/e":                        true,
		"/f":                        true,
		"/r":                        true,
		"/healthz":                  true,
		"/batch/":                   true,
		"/capture/":                 true,
		"/e/":                       true,
		"/i/v0/e/":                  true,
		"/decide/":                  true,
		"/flags/":                   true,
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

var postHogPaths = map[string]bool{"/batch/": true, "/capture/": true, "/e/": true, "/i/v0/e/": true, "/decide/": true, "/flags/": true}

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Ingestion and SDK endpoints have their own CORS headers and may be loaded cross-origin.
		p := r.URL.Path
		isPublicIngest := strings.HasPrefix(p, "/ingest/") || p == "/sdk.js" || p == "/t.js" || p == "/rrweb.js" || p == "/r.js" || p == "/e" || p == "/f" || p == "/r" ||
			postHogPaths[p]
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

	// Embedded JS SDK & self-hosted rrweb (standard + adblock-resilient short aliases)
	s.mux.HandleFunc("GET /sdk.js", sdk.ServeHTTP)
	s.mux.HandleFunc("GET /t.js", sdk.ServeHTTP)
	s.mux.HandleFunc("GET /rrweb.js", sdk.ServeRRWeb)
	s.mux.HandleFunc("GET /r.js", sdk.ServeRRWeb)

	// Public high-performance ingestion, flag evaluation, SSE streaming, errors & surveys
	// PostHog-compatible: a PostHog SDK pointed at this host works unchanged.
	for _, p := range []string{"/batch/", "/capture/", "/e/", "/i/v0/e/"} {
		s.mux.HandleFunc("POST "+p, s.ingestH.HandlePostHogCapture)
		s.mux.HandleFunc("OPTIONS "+p, s.ingestH.HandlePostHogCapture)
	}
	for _, p := range []string{"/decide/", "/flags/"} {
		s.mux.HandleFunc("POST "+p, s.ingestH.HandlePostHogFlags)
		s.mux.HandleFunc("OPTIONS "+p, s.ingestH.HandlePostHogFlags)
	}
	s.mux.HandleFunc("POST /ingest/batch", s.ingestH.HandleBatch)
	s.mux.HandleFunc("OPTIONS /ingest/batch", s.ingestH.HandleBatch)
	s.mux.HandleFunc("POST /e", s.ingestH.HandleBatch)
	s.mux.HandleFunc("OPTIONS /e", s.ingestH.HandleBatch)

	s.mux.HandleFunc("POST /ingest/flags", s.ingestH.HandleFlags)
	s.mux.HandleFunc("OPTIONS /ingest/flags", s.ingestH.HandleFlags)
	s.mux.HandleFunc("POST /f", s.ingestH.HandleFlags)
	s.mux.HandleFunc("OPTIONS /f", s.ingestH.HandleFlags)
	s.mux.HandleFunc("GET /ingest/flags/definitions", s.ingestH.HandleFlagDefinitions)
	s.mux.HandleFunc("OPTIONS /ingest/flags/definitions", s.ingestH.HandleFlagDefinitions)
	s.mux.HandleFunc("GET /ingest/flags/stream", s.ingestH.HandleFlagStream)
	s.mux.HandleFunc("OPTIONS /ingest/flags/stream", s.ingestH.HandleFlagStream)

	s.mux.HandleFunc("POST /ingest/replay", s.ingestH.HandleReplay)
	s.mux.HandleFunc("OPTIONS /ingest/replay", s.ingestH.HandleReplay)
	s.mux.HandleFunc("POST /r", s.ingestH.HandleReplay)
	s.mux.HandleFunc("OPTIONS /r", s.ingestH.HandleReplay)

	s.mux.HandleFunc("POST /ingest/error", s.ingestH.HandleErrorIngest)
	s.mux.HandleFunc("OPTIONS /ingest/error", s.ingestH.HandleErrorIngest)
	s.mux.HandleFunc("GET /ingest/surveys", s.ingestH.HandleActiveSurveys)
	s.mux.HandleFunc("OPTIONS /ingest/surveys", s.ingestH.HandleActiveSurveys)
	s.mux.HandleFunc("POST /ingest/survey", s.ingestH.HandleSurveyResponse)
	s.mux.HandleFunc("OPTIONS /ingest/survey", s.ingestH.HandleSurveyResponse)
	s.mux.HandleFunc("POST /api/sourcemaps/upload", s.handleUploadSourceMap)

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
	s.mux.HandleFunc("POST /api/orgs/{orgId}/demo-project", s.requireAuth(s.handleCreateDemoProject))
	s.mux.HandleFunc("PATCH /api/projects/{projectId}", s.requireAuth(s.handleUpdateProject))
	s.mux.HandleFunc("POST /api/projects/{projectId}/rotate-keys", s.requireAuth(s.handleRotateProjectKeys))
	s.mux.HandleFunc("DELETE /api/projects/{projectId}", s.requireAuth(s.handleDeleteProject))
	s.mux.HandleFunc("POST /api/projects/{projectId}/test-event", s.requireAuth(s.handleSendTestEvent))

	// Analytics
	s.mux.HandleFunc("GET /api/projects/{projectId}/analytics/web", s.requireAuth(s.handleWebAnalytics))
	s.mux.HandleFunc("GET /api/projects/{projectId}/events", s.requireAuth(s.handleListEvents))
	s.mux.HandleFunc("GET /api/projects/{projectId}/events/names", s.requireAuth(s.handleListEventNames))

	// Session Replays
	s.mux.HandleFunc("GET /api/projects/{projectId}/replays", s.requireAuth(s.handleListReplays))
	s.mux.HandleFunc("GET /api/projects/{projectId}/replays/{replayId}", s.requireAuth(s.handleGetReplay))

	// Identity, Persons, Groups, Cohorts & Project Settings
	s.mux.HandleFunc("GET /api/projects/{projectId}/persons", s.requireAuth(s.handleListPersons))
	s.mux.HandleFunc("GET /api/projects/{projectId}/persons/{personId}", s.requireAuth(s.handleGetPerson))
	s.mux.HandleFunc("GET /api/projects/{projectId}/groups", s.requireAuth(s.handleListGroups))
	s.mux.HandleFunc("GET /api/projects/{projectId}/group-types", s.requireAuth(s.handleListGroupTypes))
	s.mux.HandleFunc("POST /api/projects/{projectId}/groups", s.requireAuth(s.handleUpsertGroup))
	s.mux.HandleFunc("GET /api/projects/{projectId}/cohorts", s.requireAuth(s.handleListCohorts))
	s.mux.HandleFunc("POST /api/projects/{projectId}/cohorts", s.requireAuth(s.handleCreateCohort))
	s.mux.HandleFunc("PATCH /api/projects/{projectId}/cohorts/{cohortId}", s.requireAuth(s.handleUpdateCohort))
	s.mux.HandleFunc("DELETE /api/projects/{projectId}/cohorts/{cohortId}", s.requireAuth(s.handleDeleteCohort))
	s.mux.HandleFunc("GET /api/projects/{projectId}/settings", s.requireAuth(s.handleGetProjectSettings))
	s.mux.HandleFunc("PUT /api/projects/{projectId}/settings", s.requireAuth(s.handleUpdateProjectSettings))

	// Environments, Feature Flags, Revisions, Playground & Segments
	s.mux.HandleFunc("GET /api/projects/{projectId}/environments", s.requireAuth(s.handleListEnvironments))
	s.mux.HandleFunc("POST /api/projects/{projectId}/environments", s.requireAuth(s.handleCreateEnvironment))
	s.mux.HandleFunc("POST /api/projects/{projectId}/environments/{envId}/rotate-keys", s.requireAuth(s.handleRotateEnvKeys))
	s.mux.HandleFunc("GET /api/projects/{projectId}/flags", s.requireAuth(s.handleListFlags))
	s.mux.HandleFunc("POST /api/projects/{projectId}/flags", s.requireAuth(s.handleCreateFlag))
	s.mux.HandleFunc("PATCH /api/projects/{projectId}/flags/{flagId}", s.requireAuth(s.handleUpdateFlagMeta))
	s.mux.HandleFunc("PUT /api/projects/{projectId}/flags/{flagId}/environments/{envId}", s.requireAuth(s.handleUpdateFlagConfig))
	s.mux.HandleFunc("POST /api/projects/{projectId}/flags/{flagId}/copy-config", s.requireAuth(s.handleCopyFlagConfig))
	s.mux.HandleFunc("POST /api/projects/{projectId}/flags/{flagId}/archive", s.requireAuth(s.handleArchiveFlag))
	s.mux.HandleFunc("DELETE /api/projects/{projectId}/flags/{flagId}", s.requireAuth(s.handleDeleteFlag))
	s.mux.HandleFunc("GET /api/projects/{projectId}/flags/{flagId}/environments/{envId}/revisions", s.requireAuth(s.handleListFlagRevisions))
	s.mux.HandleFunc("POST /api/projects/{projectId}/flags/{flagId}/environments/{envId}/rollback", s.requireAuth(s.handleRollbackFlagConfig))
	s.mux.HandleFunc("POST /api/projects/{projectId}/flags/playground", s.requireAuth(s.handleFlagPlayground))
	s.mux.HandleFunc("GET /api/projects/{projectId}/segments", s.requireAuth(s.handleListSegments))
	s.mux.HandleFunc("POST /api/projects/{projectId}/segments", s.requireAuth(s.handleCreateSegment))
	s.mux.HandleFunc("PATCH /api/projects/{projectId}/segments/{segmentId}", s.requireAuth(s.handleUpdateSegment))
	s.mux.HandleFunc("DELETE /api/projects/{projectId}/segments/{segmentId}", s.requireAuth(s.handleDeleteSegment))

	// Experiments, Namespaces, Metrics & Power Calculator
	s.mux.HandleFunc("GET /api/projects/{projectId}/namespaces", s.requireAuth(s.handleListNamespaces))
	s.mux.HandleFunc("POST /api/projects/{projectId}/namespaces", s.requireAuth(s.handleCreateNamespace))
	s.mux.HandleFunc("DELETE /api/projects/{projectId}/namespaces/{namespaceId}", s.requireAuth(s.handleDeleteNamespace))
	s.mux.HandleFunc("GET /api/projects/{projectId}/metrics", s.requireAuth(s.handleListMetrics))
	s.mux.HandleFunc("POST /api/projects/{projectId}/metrics", s.requireAuth(s.handleCreateMetric))
	s.mux.HandleFunc("PATCH /api/projects/{projectId}/metrics/{metricId}", s.requireAuth(s.handleUpdateMetric))
	s.mux.HandleFunc("DELETE /api/projects/{projectId}/metrics/{metricId}", s.requireAuth(s.handleDeleteMetric))
	s.mux.HandleFunc("GET /api/projects/{projectId}/experiments/power", s.requireAuth(s.handlePowerCalculator))
	s.mux.HandleFunc("GET /api/projects/{projectId}/experiments", s.requireAuth(s.handleListExperiments))
	s.mux.HandleFunc("POST /api/projects/{projectId}/experiments", s.requireAuth(s.handleCreateExperiment))
	s.mux.HandleFunc("POST /api/projects/{projectId}/experiments/{experimentId}/{action}", s.requireAuth(s.handleUpdateExperimentAction))
	s.mux.HandleFunc("GET /api/projects/{projectId}/experiments/{experimentId}/results", s.requireAuth(s.handleExperimentResults))
	s.mux.HandleFunc("DELETE /api/projects/{projectId}/experiments/{experimentId}", s.requireAuth(s.handleDeleteExperiment))

	// Actions, Event Dictionary, Dashboards, Insights, Product Analytics & SQL Explorer
	s.mux.HandleFunc("GET /api/projects/{projectId}/actions", s.requireAuth(s.handleListActions))
	s.mux.HandleFunc("POST /api/projects/{projectId}/actions", s.requireAuth(s.handleCreateAction))
	s.mux.HandleFunc("PATCH /api/projects/{projectId}/actions/{actionId}", s.requireAuth(s.handleUpdateAction))
	s.mux.HandleFunc("DELETE /api/projects/{projectId}/actions/{actionId}", s.requireAuth(s.handleDeleteAction))
	s.mux.HandleFunc("GET /api/projects/{projectId}/events/meta", s.requireAuth(s.handleListEventMeta))
	s.mux.HandleFunc("PUT /api/projects/{projectId}/events/meta", s.requireAuth(s.handleUpsertEventMeta))
	s.mux.HandleFunc("GET /api/projects/{projectId}/dashboards", s.requireAuth(s.handleListDashboards))
	s.mux.HandleFunc("GET /api/projects/{projectId}/dashboards/{dashboardId}", s.requireAuth(s.handleGetDashboard))
	s.mux.HandleFunc("POST /api/projects/{projectId}/dashboards", s.requireAuth(s.handleCreateDashboard))
	s.mux.HandleFunc("PATCH /api/projects/{projectId}/dashboards/{dashboardId}", s.requireAuth(s.handleUpdateDashboard))
	s.mux.HandleFunc("DELETE /api/projects/{projectId}/dashboards/{dashboardId}", s.requireAuth(s.handleDeleteDashboard))
	s.mux.HandleFunc("GET /api/projects/{projectId}/insights", s.requireAuth(s.handleListInsights))
	s.mux.HandleFunc("POST /api/projects/{projectId}/insights", s.requireAuth(s.handleCreateInsight))
	s.mux.HandleFunc("PATCH /api/projects/{projectId}/insights/{insightId}", s.requireAuth(s.handleUpdateInsight))
	s.mux.HandleFunc("GET /api/projects/{projectId}/insights/{insightId}/result", s.requireAuth(s.handleRunInsight))
	s.mux.HandleFunc("DELETE /api/projects/{projectId}/insights/{insightId}", s.requireAuth(s.handleDeleteInsight))
	s.mux.HandleFunc("POST /api/projects/{projectId}/analytics/funnel", s.requireAuth(s.serveQuery("funnel", nil)))
	s.mux.HandleFunc("GET /api/projects/{projectId}/analytics/retention", s.requireAuth(s.serveQuery("retention", retentionFromURL)))
	s.mux.HandleFunc("POST /api/projects/{projectId}/analytics/trends", s.requireAuth(s.serveQuery("trends", nil)))
	s.mux.HandleFunc("GET /api/projects/{projectId}/analytics/paths", s.requireAuth(s.serveQuery("paths", pathsFromURL)))
	s.mux.HandleFunc("GET /api/projects/{projectId}/analytics/stickiness", s.requireAuth(s.serveQuery("stickiness", stickinessFromURL)))
	s.mux.HandleFunc("POST /api/projects/{projectId}/query", s.requireAuth(s.handleRunQuery))
	s.mux.HandleFunc("POST /api/projects/{projectId}/sql", s.requireAuth(s.serveQuery("sql", nil)))

	// Error Tracking, Source Maps, Replay Timeline, Surveys, Webhooks & Maintenance
	s.mux.HandleFunc("GET /api/projects/{projectId}/errors", s.requireAuth(s.handleListErrorIssues))
	s.mux.HandleFunc("GET /api/projects/{projectId}/errors/{issueId}", s.requireAuth(s.handleGetErrorIssue))
	s.mux.HandleFunc("PATCH /api/projects/{projectId}/errors/{issueId}", s.requireAuth(s.handleUpdateErrorIssueStatus))
	s.mux.HandleFunc("GET /api/projects/{projectId}/sourcemaps", s.requireAuth(s.handleListSourceMaps))
	s.mux.HandleFunc("POST /api/projects/{projectId}/sourcemaps", s.requireAuth(s.handleUploadSourceMap))
	s.mux.HandleFunc("GET /api/projects/{projectId}/replays/{replayId}/timeline", s.requireAuth(s.handleReplayTimeline))
	s.mux.HandleFunc("GET /api/projects/{projectId}/surveys", s.requireAuth(s.handleListSurveys))
	s.mux.HandleFunc("POST /api/projects/{projectId}/surveys", s.requireAuth(s.handleCreateSurvey))
	s.mux.HandleFunc("PATCH /api/projects/{projectId}/surveys/{surveyId}", s.requireAuth(s.handleUpdateSurvey))
	s.mux.HandleFunc("DELETE /api/projects/{projectId}/surveys/{surveyId}", s.requireAuth(s.handleDeleteSurvey))
	s.mux.HandleFunc("GET /api/projects/{projectId}/surveys/{surveyId}/responses", s.requireAuth(s.handleListSurveyResponses))
	s.mux.HandleFunc("GET /api/projects/{projectId}/webhooks", s.requireAuth(s.handleListWebhooks))
	s.mux.HandleFunc("POST /api/projects/{projectId}/webhooks", s.requireAuth(s.handleCreateWebhook))
	s.mux.HandleFunc("PATCH /api/projects/{projectId}/webhooks/{webhookId}", s.requireAuth(s.handleUpdateWebhook))
	s.mux.HandleFunc("DELETE /api/projects/{projectId}/webhooks/{webhookId}", s.requireAuth(s.handleDeleteWebhook))
	s.mux.HandleFunc("POST /api/projects/{projectId}/webhooks/{webhookId}/test", s.requireAuth(s.handleTestWebhook))
	s.mux.HandleFunc("POST /api/orgs/{orgId}/maintenance/backup", s.requireAuth(s.handleBackupNow))
	s.mux.HandleFunc("POST /api/orgs/{orgId}/maintenance/prune", s.requireAuth(s.handlePruneNow))

	// AI agents: the MCP server, the sign-in of its apps, and what people see
	// and control about both.
	s.registerAccessRoutes()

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

	// A page left open across an upgrade asks for scripts that are gone, and a
	// development build has no SDK packages: say so, instead of answering with a
	// page.
	if strings.HasPrefix(clean, "assets/") || strings.HasPrefix(clean, "sdk/") {
		http.NotFound(w, r)
		return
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
		if currentUser(r) != nil { // a call from the MCP server, already checked
			next(w, r)
			return
		}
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
	if g := access.GrantFrom(r.Context()); g != nil && (g.OrganizationID != orgID || !access.OrgWide(g)) {
		return "", store.ErrForbidden
	}
	return s.memberRole(r, orgID, minRole)
}

// memberRole is the role of the person in an organization, when it is enough.
func (s *Server) memberRole(r *http.Request, orgID, minRole string) (string, error) {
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
	if g := access.GrantFrom(r.Context()); g != nil && (g.OrganizationID != proj.OrganizationID || !access.AllowsProject(g, proj.ID)) {
		return nil, "", store.ErrForbidden
	}
	role, err := s.memberRole(r, proj.OrganizationID, minRole)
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
	if scope, ok := access.MissingScope(err); ok {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": err.Error(), "missing_scope": scope})
		return
	}
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "resource not found")
	case errors.Is(err, store.ErrForbidden):
		writeError(w, http.StatusForbidden, "insufficient permissions for this resource")
	case errors.Is(err, store.ErrConflict):
		writeError(w, http.StatusConflict, "resource already exists")
	case errors.Is(err, store.ErrInvalid):
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		slog.Error("internal api error", "err", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
	}
}

// parseTimeRange reads a range ending now: "24h", "7d", "12w", "6m" (months),
// "1y", "mtd" (this month) or "ytd". Anything else is the last 30 days. Ranges
// of days start at midnight in the project's time zone and include today: "7d"
// is today and the six days before it, so a chart has no partial first day.
func parseTimeRange(cal store.Calendar, rangeStr string, now time.Time) (time.Time, time.Time) {
	end := now.UTC()
	year, month, day := now.In(cal.Loc).Date()
	r := strings.ToLower(strings.TrimSpace(rangeStr))
	switch r {
	case "mtd":
		return cal.StartOfDay(year, month, 1), end
	case "ytd":
		return cal.StartOfDay(year, time.January, 1), end
	}
	if m := rangeRe.FindStringSubmatch(r); m != nil {
		n, _ := strconv.Atoi(m[1])
		if n > 0 && n <= 3650 {
			switch m[2] {
			case "h":
				return end.Add(-time.Duration(n) * time.Hour), end
			case "d":
				return cal.StartOfDay(year, month, day+1-n), end
			case "w":
				return cal.StartOfDay(year, month, day+1-7*n), end
			case "m":
				return cal.StartOfDay(year, month-time.Month(n), day+1), end
			case "y":
				return cal.StartOfDay(year-n, month, day+1), end
			}
		}
	}
	return cal.StartOfDay(year, month, day-29), end
}

// timeRange reads a range in the project's own calendar.
func (s *Server) timeRange(ctx context.Context, projectID, rangeStr string) (start, end time.Time, err error) {
	ps, err := s.bundle.Identity.GetProjectSettings(ctx, projectID)
	if err != nil {
		return start, end, err
	}
	start, end = parseTimeRange(ps.Calendar(), rangeStr, time.Now())
	return start, end, nil
}

var rangeRe = regexp.MustCompile(`^(\d+)([hdwmy])$`)
