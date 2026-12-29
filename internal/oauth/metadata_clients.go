package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/traction-analytics/traction/internal/store"
)

// metadataClients reads apps that identify themselves with the address of a
// document about them (Client ID Metadata Documents) instead of registering.
// The address comes from whoever opens the authorization page, so fetching it
// must never reach this server's own network.
type metadataClients struct {
	http  *http.Client
	mu    sync.Mutex
	cache map[string]cachedClient
}

type cachedClient struct {
	client  *store.OAuthClient
	expires time.Time
}

const (
	metadataTTL     = 10 * time.Minute
	metadataMaxSize = 64 << 10
	metadataMaxKept = 500
)

func newMetadataClients() *metadataClients {
	dialer := &net.Dialer{Timeout: 5 * time.Second, Control: refusePrivate}
	return &metadataClients{
		cache: map[string]cachedClient{},
		http: &http.Client{
			Timeout:       8 * time.Second,
			Transport:     &http.Transport{DialContext: dialer.DialContext, TLSHandshakeTimeout: 5 * time.Second, DisableKeepAlives: true},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

// refusePrivate runs after the name is resolved, on the address about to be
// dialed, so a name that points inside is refused too.
func refusePrivate(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return err
	}
	if !publicAddr(ap.Addr()) || ap.Port() != 443 {
		return fmt.Errorf("address %s is not public", address)
	}
	return nil
}

var reserved = func() (out []netip.Prefix) {
	for _, p := range []string{
		"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4",
		"64:ff9b::/96", "64:ff9b:1::/48", "2001::/23", "2001:db8::/32", "2002::/16", "fec0::/10",
	} {
		out = append(out, netip.MustParsePrefix(p))
	}
	return out
}()

func publicAddr(a netip.Addr) bool {
	a = a.Unmap()
	if !a.IsGlobalUnicast() || a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast() {
		return false
	}
	for _, p := range reserved {
		if p.Contains(a) {
			return false
		}
	}
	return true
}

func (m *metadataClients) get(ctx context.Context, id string) (*store.OAuthClient, error) {
	u, err := url.Parse(id)
	if err != nil || u.Scheme != "https" || u.Host == "" || strings.Trim(u.Path, "/") == "" || u.Fragment != "" || u.User != nil || len(id) > 500 {
		return nil, errors.New("client_id is not the address of a client document")
	}
	now := time.Now()
	m.mu.Lock()
	c, ok := m.cache[id]
	m.mu.Unlock()
	if ok && c.expires.After(now) {
		return c.client, nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, id, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	res, err := m.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("client document answered %d", res.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, metadataMaxSize+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > metadataMaxSize {
		return nil, errors.New("client document is too large")
	}
	client, err := parseMetadata(id, raw)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	if len(m.cache) >= metadataMaxKept {
		clear(m.cache)
	}
	m.cache[id] = cachedClient{client, now.Add(metadataTTL)}
	m.mu.Unlock()
	return client, nil
}

func parseMetadata(id string, raw []byte) (*store.OAuthClient, error) {
	var doc struct {
		ClientID     string   `json:"client_id"`
		Name         string   `json:"client_name"`
		RedirectURIs []string `json:"redirect_uris"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("client document: %w", err)
	}
	if doc.ClientID != id {
		return nil, errors.New("client document is about another client")
	}
	if len(doc.RedirectURIs) == 0 {
		return nil, errors.New("client document has no redirect_uris")
	}
	for _, r := range doc.RedirectURIs {
		if err := validRedirect(r); err != nil {
			return nil, err
		}
	}
	c := &store.OAuthClient{ID: id, Name: cleanName(doc.Name), RedirectURIs: doc.RedirectURIs}
	if c.Name == "" {
		u, _ := url.Parse(id)
		c.Name = u.Hostname()
	}
	return c, nil
}
