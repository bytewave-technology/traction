package server

import (
	"errors"
	"net/http"
	"time"

	"github.com/traction-analytics/traction/internal/auth"
	"github.com/traction-analytics/traction/internal/proxy"
	"github.com/traction-analytics/traction/internal/store"
)

func (s *Server) handleListProxies(w http.ResponseWriter, r *http.Request) {
	orgID := r.PathValue("orgId")
	if _, err := s.requireOrgRole(r, orgID, store.RoleViewer); err != nil {
		handleStoreErr(w, err)
		return
	}
	org, err := s.bundle.Meta.GetOrganization(r.Context(), orgID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	proxies, err := s.bundle.Meta.ListManagedProxies(r.Context(), orgID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	limits := store.LimitsForPlan(org.PlanTier)
	writeJSON(w, http.StatusOK, map[string]any{
		"proxies":       proxies,
		"proxy_limit":   limits.ProxyLimit,
		"target_domain": s.cfg.ProxyTargetDomain,
		"self_hosted":   s.cfg.SelfHosted,
	})
}

func (s *Server) handleCreateProxy(w http.ResponseWriter, r *http.Request) {
	orgID := r.PathValue("orgId")
	if _, err := s.requireOrgRole(r, orgID, store.RoleAdmin); err != nil {
		handleStoreErr(w, err)
		return
	}

	var req struct {
		Domain string `json:"domain"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}

	domain, err := proxy.ValidateDomain(req.Domain, s.cfg.AppURL)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	org, err := s.bundle.Meta.GetOrganization(r.Context(), orgID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	limits := store.LimitsForPlan(org.PlanTier)
	if !s.cfg.SelfHosted && limits.ProxyLimit > 0 {
		count, err := s.bundle.Meta.CountManagedProxies(r.Context(), orgID)
		if err != nil {
			handleStoreErr(w, err)
			return
		}
		if count >= limits.ProxyLimit {
			writeError(w, http.StatusForbidden, "managed reverse proxy limit reached for your current plan; upgrade to add more proxies")
			return
		}
	}

	p := &store.ManagedProxy{
		ID:             auth.NewID("prx"),
		OrganizationID: orgID,
		Domain:         domain,
		TargetCNAME:    s.cfg.ProxyTargetDomain,
		Status:         store.ProxyStatusWaitingDNS,
		CreatedAt:      time.Now().UTC(),
	}
	if err := s.bundle.Meta.CreateManagedProxy(r.Context(), p); err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(w, http.StatusConflict, "this proxy domain is already registered")
			return
		}
		handleStoreErr(w, err)
		return
	}
	s.proxyMgr.InvalidateDomain(p.Domain)

	writeJSON(w, http.StatusCreated, map[string]any{"proxy": p})
}

func (s *Server) handleVerifyProxy(w http.ResponseWriter, r *http.Request) {
	orgID := r.PathValue("orgId")
	proxyID := r.PathValue("proxyId")
	if _, err := s.requireOrgRole(r, orgID, store.RoleAdmin); err != nil {
		handleStoreErr(w, err)
		return
	}

	p, err := s.bundle.Meta.GetManagedProxy(r.Context(), orgID, proxyID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}

	res := s.proxyMgr.VerifyDNS(r.Context(), p)
	now := time.Now().UTC()
	if res.Verified {
		p.Status = store.ProxyStatusActive
		p.LastError = ""
		p.VerifiedAt = &now
	} else {
		p.Status = store.ProxyStatusWaitingDNS
		p.LastError = res.Message
	}

	if err := s.bundle.Meta.UpdateManagedProxyStatus(r.Context(), p.ID, p.Status, p.LastError, p.VerifiedAt); err != nil {
		handleStoreErr(w, err)
		return
	}
	s.proxyMgr.InvalidateDomain(p.Domain)

	writeJSON(w, http.StatusOK, map[string]any{
		"proxy":        p,
		"verification": res,
	})
}

func (s *Server) handleDeleteProxy(w http.ResponseWriter, r *http.Request) {
	orgID := r.PathValue("orgId")
	proxyID := r.PathValue("proxyId")
	if _, err := s.requireOrgRole(r, orgID, store.RoleAdmin); err != nil {
		handleStoreErr(w, err)
		return
	}
	existing, err := s.bundle.Meta.GetManagedProxy(r.Context(), orgID, proxyID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	if err := s.bundle.Meta.DeleteManagedProxy(r.Context(), orgID, proxyID); err != nil {
		handleStoreErr(w, err)
		return
	}
	s.proxyMgr.InvalidateDomain(existing.Domain)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
