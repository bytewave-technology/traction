package proxy

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strings"
	"sync"

	"github.com/traction-analytics/traction/internal/store"
)

var domainLabelRe = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)

type DNSResolver interface {
	LookupCNAME(ctx context.Context, host string) (string, error)
	LookupHost(ctx context.Context, host string) ([]string, error)
}

type netDNSResolver struct{}

func (netDNSResolver) LookupCNAME(ctx context.Context, host string) (string, error) {
	return net.DefaultResolver.LookupCNAME(ctx, host)
}

func (netDNSResolver) LookupHost(ctx context.Context, host string) ([]string, error) {
	return net.DefaultResolver.LookupHost(ctx, host)
}

type VerificationResult struct {
	Verified       bool     `json:"verified"`
	ExpectedTarget string   `json:"expected_target"`
	ResolvedCNAME  string   `json:"resolved_cname,omitempty"`
	ResolvedIPs    []string `json:"resolved_ips,omitempty"`
	Message        string   `json:"message"`
}

// Manager caches Managed Reverse Proxy hosts in memory and performs DNS verification.
type Manager struct {
	meta     store.MetadataStore
	resolver DNSResolver

	mu           sync.RWMutex
	byDomain     map[string]*store.ManagedProxy
	negativeMiss map[string]struct{}
}

func NewManager(meta store.MetadataStore) *Manager {
	return &Manager{
		meta:         meta,
		resolver:     netDNSResolver{},
		byDomain:     make(map[string]*store.ManagedProxy),
		negativeMiss: make(map[string]struct{}),
	}
}

func (m *Manager) SetResolver(r DNSResolver) {
	m.resolver = r
}

func (m *Manager) InvalidateAll() {
	m.mu.Lock()
	m.byDomain = make(map[string]*store.ManagedProxy)
	m.negativeMiss = make(map[string]struct{})
	m.mu.Unlock()
}

func (m *Manager) InvalidateDomain(domain string) {
	d := normalizeHost(domain)
	m.mu.Lock()
	delete(m.byDomain, d)
	delete(m.negativeMiss, d)
	m.mu.Unlock()
}

// LookupHost returns the ManagedProxy for an incoming HTTP Host header, or nil if it is not a proxy host.
func (m *Manager) LookupHost(ctx context.Context, rawHost string) *store.ManagedProxy {
	host := normalizeHost(rawHost)
	if host == "" {
		return nil
	}

	m.mu.RLock()
	if p, ok := m.byDomain[host]; ok {
		m.mu.RUnlock()
		return p
	}
	if _, missed := m.negativeMiss[host]; missed {
		m.mu.RUnlock()
		return nil
	}
	m.mu.RUnlock()

	p, err := m.meta.GetManagedProxyByDomain(ctx, host)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			m.mu.Lock()
			if len(m.negativeMiss) > 2048 {
				m.negativeMiss = make(map[string]struct{})
			}
			m.negativeMiss[host] = struct{}{}
			m.mu.Unlock()
		}
		return nil
	}

	m.mu.Lock()
	delete(m.negativeMiss, host)
	m.byDomain[host] = p
	m.mu.Unlock()
	return p
}

// VerifyDNS checks whether p.Domain points to p.TargetCNAME directly (CNAME) or via CNAME flattening (shared IPs).
func (m *Manager) VerifyDNS(ctx context.Context, p *store.ManagedProxy) VerificationResult {
	expected := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(p.TargetCNAME)), ".")
	res := VerificationResult{
		ExpectedTarget: expected,
	}

	cname, cnameErr := m.resolver.LookupCNAME(ctx, p.Domain)
	if cnameErr == nil {
		cleaned := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(cname)), ".")
		res.ResolvedCNAME = cleaned
		if cleaned == expected {
			res.Verified = true
			res.Message = fmt.Sprintf("CNAME verified (%s -> %s)", p.Domain, expected)
			return res
		}
	}

	// Fallback for DNS providers using CNAME flattening / ALIAS (e.g. Cloudflare): compare resolved IPs.
	domainIPs, hostErr := m.resolver.LookupHost(ctx, p.Domain)
	if hostErr == nil {
		res.ResolvedIPs = domainIPs
	}
	targetIPs, targetErr := m.resolver.LookupHost(ctx, expected)

	if hostErr == nil && targetErr == nil && hasCommonIP(domainIPs, targetIPs) {
		res.Verified = true
		res.Message = fmt.Sprintf("DNS verified via flattened A/AAAA match to %s", expected)
		return res
	}

	if cnameErr != nil && hostErr != nil {
		res.Message = fmt.Sprintf("No DNS record found for %s yet. Create a CNAME pointing to %s and retry.", p.Domain, expected)
		return res
	}
	if res.ResolvedCNAME != "" && res.ResolvedCNAME != p.Domain {
		res.Message = fmt.Sprintf("CNAME currently points to %s instead of %s.", res.ResolvedCNAME, expected)
		return res
	}
	res.Message = fmt.Sprintf("DNS for %s does not point to %s yet.", p.Domain, expected)
	return res
}

// ValidateDomain normalizes and validates a user-supplied custom proxy hostname.
func ValidateDomain(raw, appURL string) (string, error) {
	s := strings.TrimSpace(strings.ToLower(raw))
	if s == "" {
		return "", errors.New("proxy domain is required")
	}
	if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		if err != nil {
			return "", errors.New("invalid domain URL")
		}
		s = strings.ToLower(u.Hostname())
	}
	s = strings.TrimSuffix(normalizeHost(s), ".")
	if s == "" || len(s) > 253 {
		return "", errors.New("invalid domain length")
	}
	if net.ParseIP(s) != nil {
		return "", errors.New("IP addresses cannot be used as a managed proxy domain")
	}
	if s == "localhost" || strings.HasSuffix(s, ".localhost") || strings.HasSuffix(s, ".local") {
		return "", errors.New("local hostnames cannot be used as a managed proxy domain")
	}
	if appU, err := url.Parse(appURL); err == nil {
		appHost := strings.ToLower(appU.Hostname())
		if appHost != "" && s == appHost {
			return "", errors.New("proxy domain cannot be the same as Traction's primary host")
		}
	}

	labels := strings.Split(s, ".")
	if len(labels) < 2 {
		return "", errors.New("enter a valid subdomain such as e.yourdomain.com")
	}
	for _, lbl := range labels {
		if !domainLabelRe.MatchString(lbl) {
			return "", fmt.Errorf("invalid domain label %q", lbl)
		}
	}
	return s, nil
}

func normalizeHost(raw string) string {
	h := strings.TrimSpace(strings.ToLower(raw))
	if idx := strings.LastIndex(h, ":"); idx != -1 && !strings.Contains(h, "]") {
		h = h[:idx]
	}
	return strings.TrimSuffix(h, ".")
}

func hasCommonIP(a, b []string) bool {
	if len(a) == 0 || len(b) == 0 {
		return false
	}
	set := make(map[string]struct{}, len(b))
	for _, ip := range b {
		set[ip] = struct{}{}
	}
	for _, ip := range a {
		if _, ok := set[ip]; ok {
			return true
		}
	}
	return false
}
