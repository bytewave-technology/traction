package proxy

import (
	"context"
	"errors"
	"testing"

	"github.com/traction-analytics/traction/internal/store"
)

type fakeDNS struct {
	cnames map[string]string
	hosts  map[string][]string
}

func (f fakeDNS) LookupCNAME(_ context.Context, host string) (string, error) {
	if c, ok := f.cnames[host]; ok {
		return c, nil
	}
	return "", errors.New("no such host")
}

func (f fakeDNS) LookupHost(_ context.Context, host string) ([]string, error) {
	if ips, ok := f.hosts[host]; ok {
		return ips, nil
	}
	return nil, errors.New("no such host")
}

func TestValidateDomain(t *testing.T) {
	valid, err := ValidateDomain("https://E.Acme.IO/", "https://usetraction.com.br")
	if err != nil || valid != "e.acme.io" {
		t.Fatalf("expected e.acme.io, got %q (err=%v)", valid, err)
	}

	for _, bad := range []string{
		"",
		"localhost",
		"127.0.0.1",
		"usetraction.com.br",
		"invalid_label.example.com",
		"nodot",
	} {
		if _, err := ValidateDomain(bad, "https://usetraction.com.br"); err == nil {
			t.Fatalf("expected validation error for %q", bad)
		}
	}
}

func TestVerifyDNSCNAMEAndFlattening(t *testing.T) {
	mgr := NewManager(nil)
	mgr.SetResolver(fakeDNS{
		cnames: map[string]string{
			"e.acme.io":      "dal.tryhangar.run.",
			"wrong.acme.io":  "other.provider.net.",
			"flat.acme.io":   "flat.acme.io.",
		},
		hosts: map[string][]string{
			"flat.acme.io":      {"198.51.100.42"},
			"dal.tryhangar.run": {"198.51.100.42", "198.51.100.43"},
			"wrong.acme.io":     {"203.0.113.9"},
		},
	})

	ctx := context.Background()

	// Exact CNAME match
	r1 := mgr.VerifyDNS(ctx, &store.ManagedProxy{Domain: "e.acme.io", TargetCNAME: "dal.tryhangar.run"})
	if !r1.Verified {
		t.Fatalf("expected CNAME match to verify, got %+v", r1)
	}

	// Cloudflare CNAME flattening IP match
	r2 := mgr.VerifyDNS(ctx, &store.ManagedProxy{Domain: "flat.acme.io", TargetCNAME: "dal.tryhangar.run"})
	if !r2.Verified {
		t.Fatalf("expected flattened IP match to verify, got %+v", r2)
	}

	// Wrong target fails cleanly
	r3 := mgr.VerifyDNS(ctx, &store.ManagedProxy{Domain: "wrong.acme.io", TargetCNAME: "dal.tryhangar.run"})
	if r3.Verified {
		t.Fatalf("expected wrong target not to verify, got %+v", r3)
	}
}
