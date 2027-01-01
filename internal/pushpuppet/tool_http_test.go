package pushpuppet

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/original-flipster69/koko/internal/config"
)

func testHTTPConfig() config.HttpConfig {
	return config.HttpConfig{
		Enabled:      true,
		MaxBodyBytes: 1024,
		TimeoutSecs:  5,
	}
}

func okResponse() (*http.Response, error) {
	return &http.Response{
		Status: "200 OK",
		Header: http.Header{"Content-Type": []string{"text/plain"}},
		Body:   io.NopCloser(strings.NewReader("hello")),
	}, nil
}

func TestHTTPDisabled(t *testing.T) {
	cfg := testHTTPConfig()
	cfg.Enabled = false
	h := NewHTTP(cfg, nil)
	if _, err := h.Request(context.Background(), "GET", "https://example.com", "", nil); err == nil {
		t.Fatal("expected error when disabled")
	} else if !strings.Contains(err.Error(), "disabled") {
		t.Fatalf("expected disabled error, got: %v", err)
	}
}

func TestHTTPRejectsNonHTTPS(t *testing.T) {
	h := NewHTTP(testHTTPConfig(), nil)
	for _, u := range []string{"http://example.com", "ftp://example.com", "file:///etc/passwd"} {
		if _, err := h.Request(context.Background(), "GET", u, "", nil); err == nil {
			t.Errorf("expected %q to be rejected (https only)", u)
		}
	}
}

func TestHTTPRejectsIPsAndLocalhost(t *testing.T) {
	h := NewHTTP(testHTTPConfig(), func(host string) bool { return true })
	for _, u := range []string{
		"https://127.0.0.1/", "https://192.168.1.1/", "https://[::1]/",
		"https://10.0.0.5/x", "https://localhost/", "https://foo.local/",
		"https://printer.internal/",
	} {
		if _, err := h.Request(context.Background(), "GET", u, "", nil); err == nil {
			t.Errorf("expected %q to be rejected (IP or local host)", u)
		}
	}
}

func TestHTTPDeniedHosts(t *testing.T) {
	cfg := testHTTPConfig()
	cfg.DeniedHosts = []string{"evil.com", "*.malware.net"}
	h := NewHTTP(cfg, func(host string) bool { return true })
	for _, u := range []string{"https://evil.com/", "https://sub.evil.com/", "https://x.malware.net/"} {
		if _, err := h.Request(context.Background(), "GET", u, "", nil); err == nil {
			t.Errorf("expected %q to be denied", u)
		} else if !strings.Contains(err.Error(), "denied") {
			t.Errorf("expected denied-list error for %q, got: %v", u, err)
		}
	}
}

func TestHTTPAllowedHostsRestricts(t *testing.T) {
	cfg := testHTTPConfig()
	cfg.AllowedHosts = []string{"api.example.com"}
	h := NewHTTP(cfg, func(host string) bool { return true })
	h.do = func(req *http.Request) (*http.Response, error) { return okResponse() }
	if _, err := h.Request(context.Background(), "GET", "https://api.example.com/v1", "", nil); err != nil {
		t.Errorf("allowed host should pass, got: %v", err)
	}
	if _, err := h.Request(context.Background(), "GET", "https://other.com/", "", nil); err == nil {
		t.Error("non-listed host should be rejected when allowlist is set")
	}
}

func TestHTTPFirstUseConfirmation(t *testing.T) {
	cfg := testHTTPConfig()
	asked := 0
	h := NewHTTP(cfg, func(host string) bool {
		asked++
		if host != "example.com" {
			t.Errorf("unexpected host %q", host)
		}
		return true
	})
	h.do = func(req *http.Request) (*http.Response, error) { return okResponse() }
	if _, err := h.Request(context.Background(), "GET", "https://example.com/", "", nil); err != nil {
		t.Fatalf("first request: %v", err)
	}
	if _, err := h.Request(context.Background(), "GET", "https://example.com/x", "", nil); err != nil {
		t.Fatalf("second request: %v", err)
	}
	if asked != 1 {
		t.Errorf("confirm should be asked exactly once per host, asked %d times", asked)
	}
}

func TestHTTPConfirmationDeclined(t *testing.T) {
	h := NewHTTP(testHTTPConfig(), func(host string) bool { return false })
	h.do = func(req *http.Request) (*http.Response, error) { return okResponse() }
	if _, err := h.Request(context.Background(), "GET", "https://example.com/", "", nil); err == nil {
		t.Fatal("expected error when user declines host")
	} else if !strings.Contains(err.Error(), "denied by user") {
		t.Fatalf("expected user-denied error, got: %v", err)
	}
}

func TestHTTPMethodAllowlist(t *testing.T) {
	h := NewHTTP(testHTTPConfig(), func(host string) bool { return true })
	h.do = func(req *http.Request) (*http.Response, error) { return okResponse() }
	for _, m := range []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD"} {
		if _, err := h.Request(context.Background(), m, "https://example.com/", "", nil); err != nil {
			t.Errorf("method %s should be allowed, got: %v", m, err)
		}
	}
	for _, m := range []string{"TRACE", "CONNECT", "OPTIONS", "MKCOL"} {
		if _, err := h.Request(context.Background(), m, "https://example.com/", "", nil); err == nil {
			t.Errorf("method %s should be rejected", m)
		}
	}
}

func TestHTTPRedirectFollowsHostPolicy(t *testing.T) {
	cfg := testHTTPConfig()
	cfg.DeniedHosts = []string{"evil.com"}
	h := NewHTTP(cfg, func(host string) bool { return true })
	// the same closure the real client's CheckRedirect uses
	checkRedirect := func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return fmt.Errorf("too many redirects")
		}
		if err := h.checkHost(req.URL.Hostname()); err != nil {
			return err
		}
		return h.approveHost(req.URL.Hostname())
	}
	good, _ := http.NewRequest("GET", "https://ok.example.com/", nil)
	if err := checkRedirect(good, nil); err != nil {
		t.Errorf("redirect to allowed host should pass: %v", err)
	}
	bad, _ := http.NewRequest("GET", "https://evil.com/", nil)
	if err := checkRedirect(bad, nil); err == nil {
		t.Error("redirect to denied host must fail")
	}
	ip, _ := http.NewRequest("GET", "https://127.0.0.1/", nil)
	if err := checkRedirect(ip, nil); err == nil {
		t.Error("redirect to an IP literal must fail")
	}
}

func TestHostMatches(t *testing.T) {
	cases := []struct {
		host, pattern string
		want          bool
	}{
		{"example.com", "example.com", true},
		{"api.example.com", "example.com", true},
		{"notexample.com", "example.com", false},
		{"example.com", "*.example.com", true},
		{"api.example.com", "*.example.com", true},
		{"example.com", ".example.com", true},
		{"api.example.com", ".example.com", true},
	}
	for _, c := range cases {
		if got := hostMatches(c.host, c.pattern); got != c.want {
			t.Errorf("hostMatches(%q, %q) = %v, want %v", c.host, c.pattern, got, c.want)
		}
	}
}
