// Package tools implements the hardened, dedicated tool implementations that
// replace raw shell access: http_request for outbound HTTP and git for
// repository operations (via a Go library, not the git CLI).
package tools

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/original-flipster69/koko/internal/config"
)

const (
	maxURLLen        = 2048
	maxHeaderBytes   = 32 * 1024
	maxResponseBytes = 512 * 1024
)

var allowedMethods = map[string]bool{
	http.MethodGet: true, http.MethodPost: true, http.MethodPut: true,
	http.MethodPatch: true, http.MethodDelete: true, http.MethodHead: true,
}

// HTTP is the hardened HTTP-request tool. Host policy (allow/deny lists,
// IP/localhost blocking, first-use confirmation) is enforced here, so the
// tool is safe by construction instead of relying on shell command policy.
type HTTP struct {
	cfg      config.HttpConfig
	confirm  func(host string) bool
	approved map[string]bool
	// do performs the request; nil uses a real http.Client. Replaceable in tests.
	do func(req *http.Request) (*http.Response, error)
}

func NewHTTP(cfg config.HttpConfig, confirm func(host string) bool) *HTTP {
	return &HTTP{cfg: cfg, confirm: confirm, approved: map[string]bool{}}
}

func (h *HTTP) Enabled() bool { return h.cfg.Enabled }

// Request performs a policy-checked HTTP request and returns a bounded summary.
func (h *HTTP) Request(ctx context.Context, method, rawURL, body string, headers map[string]string) (string, error) {
	if !h.cfg.Enabled {
		return "", fmt.Errorf("http tool is disabled (tools.http.enabled = false)")
	}
	method = strings.ToUpper(strings.TrimSpace(method))
	if !allowedMethods[method] {
		return "", fmt.Errorf("method %q not allowed (allowed: GET, POST, PUT, PATCH, DELETE, HEAD)", method)
	}
	if len(rawURL) > maxURLLen {
		return "", fmt.Errorf("url too long (%d > %d bytes)", len(rawURL), maxURLLen)
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("invalid url: %w", err)
	}
	if u.Scheme != "https" {
		return "", fmt.Errorf("only https urls are allowed (got scheme %q)", u.Scheme)
	}
	host := u.Hostname()
	if host == "" {
		return "", fmt.Errorf("url has no host")
	}
	if err := h.checkHost(host); err != nil {
		return "", err
	}
	port := u.Port()
	if port == "" {
		port = "443"
	}
	if err := h.approveHost(host); err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, method, u.String(), strings.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("building request: %w", err)
	}
	req.Header.Set("User-Agent", "koko-http-tool/1.0")
	for k, v := range headers {
		if len(k)+len(v) > 8192 || strings.ContainsAny(k, "\r\n:") || strings.ContainsAny(v, "\r\n") {
			return "", fmt.Errorf("header %q rejected (illegal characters or too long)", k)
		}
		req.Header.Set(k, v)
	}

	do := h.do
	if do == nil {
		client := &http.Client{
			Timeout: time.Duration(h.cfg.TimeoutSecs) * time.Second,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 5 {
					return fmt.Errorf("too many redirects")
				}
				if err := h.checkHost(req.URL.Hostname()); err != nil {
					return err
				}
				if err := h.approveHost(req.URL.Hostname()); err != nil {
					return err
				}
				return nil
			},
			Transport: &http.Transport{
				DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
					hostPart, _, err := net.SplitHostPort(addr)
					if err != nil {
						hostPart = addr
					}
					if err := h.checkHost(hostPart); err != nil {
						return nil, err
					}
					d := net.Dialer{Timeout: 10 * time.Second}
					return d.DialContext(ctx, network, addr)
				},
			},
		}
		do = client.Do
	}

	resp, err := do(req)
	if err != nil {
		return "", fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	limited := io.LimitReader(resp.Body, maxResponseBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return "", fmt.Errorf("reading response: %w", err)
	}
	truncated := ""
	if len(data) > maxResponseBytes {
		data = data[:maxResponseBytes]
		truncated = fmt.Sprintf("\n...(body truncated at %d bytes; tools.http.max_body_bytes=%d caps requests, this cap is the response limit)", maxResponseBytes, h.cfg.MaxBodyBytes)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "status: %s\n", resp.Status)
	hdrLen := 0
	for k, vs := range resp.Header {
		for _, v := range vs {
			hdrLen += len(k) + len(v) + 4
			if hdrLen > maxHeaderBytes {
				break
			}
			fmt.Fprintf(&b, "%s: %s\n", k, v)
		}
	}
	b.WriteString("\n")
	b.Write(data)
	b.WriteString(truncated)
	return b.String(), nil
}

// checkHost enforces the static host policy: denied hosts always block,
// IP literals and local names always block, and an allowlist (when set)
// restricts to listed hosts (suffix match, so "example.com" also covers
// "api.example.com"; a leading dot requires an exact-or-subdomain match).
func (h *HTTP) checkHost(host string) error {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if ip := net.ParseIP(host); ip != nil {
		return fmt.Errorf("direct IP addresses are not allowed (host %q) — use a hostname", host)
	}
	lower := strings.ToLower(host)
	if lower == "localhost" || strings.HasSuffix(lower, ".localhost") || strings.HasSuffix(lower, ".local") || strings.HasSuffix(lower, ".internal") {
		return fmt.Errorf("local hostnames are not allowed (host %q)", host)
	}
	for _, d := range h.cfg.DeniedHosts {
		if hostMatches(host, d) {
			return fmt.Errorf("host %q is on the denied list", host)
		}
	}
	if len(h.cfg.AllowedHosts) > 0 {
		ok := false
		for _, a := range h.cfg.AllowedHosts {
			if hostMatches(host, a) {
				ok = true
				break
			}
		}
		if !ok {
			return fmt.Errorf("host %q is not on the allowed list", host)
		}
	}
	return nil
}

// approveHost asks for confirmation the first time a host is used (unless it
// is already in the allowed list, which counts as pre-approved).
func (h *HTTP) approveHost(host string) error {
	host = strings.ToLower(host)
	for _, a := range h.cfg.AllowedHosts {
		if hostMatches(host, a) {
			return nil
		}
	}
	if h.approved[host] {
		return nil
	}
	if h.confirm == nil {
		return fmt.Errorf("host %q is not pre-approved and no confirmation handler is available — add it to tools.http.allowed_hosts", host)
	}
	if !h.confirm(host) {
		return fmt.Errorf("host %q denied by user", host)
	}
	h.approved[host] = true
	return nil
}

func hostMatches(host, pattern string) bool {
	pattern = strings.ToLower(strings.TrimSpace(pattern))
	if strings.HasPrefix(pattern, "*.") {
		return host == strings.TrimPrefix(pattern, "*.") || strings.HasSuffix(host, pattern[1:])
	}
	if strings.HasPrefix(pattern, ".") {
		return host == pattern[1:] || strings.HasSuffix(host, pattern)
	}
	return host == pattern || strings.HasSuffix(host, "."+pattern)
}
