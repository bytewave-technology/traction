package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPasswordsHashAndCheck(t *testing.T) {
	hash, err := HashPassword("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(hash, "correct horse") {
		t.Fatal("hash contains the password")
	}
	if !CheckPassword(hash, "correct horse") {
		t.Error("right password refused")
	}
	if CheckPassword(hash, "correct horsE") || CheckPassword(hash, "") {
		t.Error("wrong password accepted")
	}
	again, _ := HashPassword("correct horse")
	if again == hash {
		t.Error("two hashes of one password are equal: no salt")
	}
}

func TestIDsKeysAndTokens(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 200; i++ {
		for _, v := range []string{NewID("prj"), NewAPIKey("pk"), GenerateToken()} {
			if seen[v] {
				t.Fatalf("%q generated twice", v)
			}
			seen[v] = true
		}
	}
	if id := NewID("prj"); !strings.HasPrefix(id, "prj_") || len(id) != len("prj_")+24 {
		t.Errorf("NewID = %q", id)
	}
	if k := NewAPIKey("sk"); !strings.HasPrefix(k, "sk_") || len(k) != len("sk_")+40 {
		t.Errorf("NewAPIKey = %q", k)
	}
	tok := GenerateToken()
	if HashToken(tok) != HashToken(tok) || HashToken(tok) == tok || HashToken(tok) == HashToken(GenerateToken()) {
		t.Error("HashToken must be stable, differ from the token, and differ between tokens")
	}
}

func TestSessionCookie(t *testing.T) {
	rec := httptest.NewRecorder()
	SetSessionCookie(rec, "tok", true)
	c := rec.Result().Cookies()[0]
	if c.Name != SessionCookieName || c.Value != "tok" || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.Path != "/" {
		t.Errorf("session cookie = %+v", c)
	}

	rec = httptest.NewRecorder()
	ClearSessionCookie(rec, false)
	if c := rec.Result().Cookies()[0]; c.MaxAge >= 0 || c.Value != "" {
		t.Errorf("cleared cookie = %+v", c)
	}

	r := httptest.NewRequest("GET", "/", nil)
	if ReadSessionToken(r) != "" {
		t.Error("token from an empty request")
	}
	r.Header.Set("Authorization", "Bearer  abc ")
	if got := ReadSessionToken(r); got != "abc" {
		t.Errorf("bearer token = %q", got)
	}
	r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: "from-cookie"})
	if got := ReadSessionToken(r); got != "from-cookie" {
		t.Errorf("the cookie must win over the header, got %q", got)
	}
}

func TestRateLimiterBurstThenRefuses(t *testing.T) {
	rl := NewRateLimiter(60, 3)
	defer rl.Close()
	for i := 0; i < 3; i++ {
		if !rl.Allow("ip-a") {
			t.Fatalf("request %d of the burst refused", i+1)
		}
	}
	if rl.Allow("ip-a") {
		t.Error("request past the burst allowed")
	}
	if !rl.Allow("ip-b") {
		t.Error("another key shares the first one's bucket")
	}
	// One token a second comes back.
	rl.mu.Lock()
	rl.buckets["ip-a"].lastSeen = rl.buckets["ip-a"].lastSeen.Add(-1100 * 1e6)
	rl.mu.Unlock()
	if !rl.Allow("ip-a") {
		t.Error("no token back after a second")
	}
	if rl.Allow("ip-a") {
		t.Error("more than one token back after a second")
	}
}

func TestClientIP(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "10.0.0.1:5555"
	if got := ClientIP(r); got != "10.0.0.1" {
		t.Errorf("remote addr = %q", got)
	}
	r.Header.Set("X-Real-IP", "10.0.0.2")
	if got := ClientIP(r); got != "10.0.0.2" {
		t.Errorf("x-real-ip = %q", got)
	}
	r.Header.Set("X-Forwarded-For", "203.0.113.7, 10.0.0.3")
	if got := ClientIP(r); got != "203.0.113.7" {
		t.Errorf("x-forwarded-for = %q", got)
	}
	r.Header.Set("CF-Connecting-IP", "198.51.100.4")
	if got := ClientIP(r); got != "198.51.100.4" {
		t.Errorf("cf-connecting-ip = %q", got)
	}
}
