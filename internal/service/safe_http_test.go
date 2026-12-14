package service

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"
)

func TestIsBlockedExternalIP(t *testing.T) {
	blocked := []string{
		"0.0.0.0",
		"0.1.2.3",
		"127.0.0.1",
		"127.255.255.254",
		"10.0.0.1",
		"172.16.0.1",
		"172.31.255.254",
		"192.168.1.1",
		"169.254.169.254", // cloud IMDS
		"100.64.0.1",      // CGNAT / Tailscale
		"198.18.0.1",      // benchmarking
		"224.0.0.1",       // multicast
		"240.0.0.1",       // reserved
		"255.255.255.255",
		"::",
		"::1",
		"fe80::1",
		"fc00::1",
		"fd12:3456:789a::1",
		"::ffff:127.0.0.1",
		"::ffff:10.0.0.1",
		"::ffff:169.254.169.254",
		"::ffff:100.64.0.1",
		"64:ff9b::7f00:1", // NAT64 loopback
	}
	for _, raw := range blocked {
		ip := net.ParseIP(raw)
		if !IsBlockedExternalIP(ip) {
			t.Errorf("expected IP %s to be blocked", raw)
		}
	}

	allowed := []string{
		"1.1.1.1",
		"8.8.8.8",
		"93.184.216.34",
		"2606:4700:4700::1111",
		"2001:4860:4860::8888",
	}
	for _, raw := range allowed {
		ip := net.ParseIP(raw)
		if IsBlockedExternalIP(ip) {
			t.Errorf("expected public IP %s to be allowed", raw)
		}
	}
}

func TestValidateExternalURL(t *testing.T) {
	invalid := []string{
		"",
		"file:///etc/passwd",
		"ftp://example.com/a.jpg",
		"gopher://127.0.0.1:70/",
		"http:///no-host",
	}
	for _, raw := range invalid {
		if _, err := ValidateExternalURL(raw); !errors.Is(err, ErrInvalidExternalURL) {
			t.Errorf("ValidateExternalURL(%q) err = %v, want ErrInvalidExternalURL", raw, err)
		}
	}

	blocked := []string{
		"http://localhost/cover.jpg",
		"http://localhost./cover.jpg",
		"https://sub.localhost/cover.jpg",
		"http://nas.local/cover.jpg",
		"http://metadata.google.internal/computeMetadata/v1/",
		"http://127.0.0.1:8080/internal",
		"http://[::1]:8080/internal",
		"http://169.254.169.254/latest/meta-data/",
		"http://10.0.0.1/internal.png",
		"http://100.64.0.1/internal.png",
		"http://[::ffff:127.0.0.1]/internal.png",
	}
	for _, raw := range blocked {
		if _, err := ValidateExternalURL(raw); !errors.Is(err, ErrBlockedExternalURL) {
			t.Errorf("ValidateExternalURL(%q) err = %v, want ErrBlockedExternalURL", raw, err)
		}
	}

	valid := []string{
		"https://example.com/cover.jpg",
		"http://cdn.example.org:8080/img.webp?v=1",
		"https://1.1.1.1/logo.png",
	}
	for _, raw := range valid {
		if u, err := ValidateExternalURL(raw); err != nil || u == nil {
			t.Errorf("ValidateExternalURL(%q) unexpected error: %v", raw, err)
		}
	}
}

func TestSafeExternalHTTPClientBlocksLoopbackAndRedirects(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	// Ensure environment proxies do not interfere with direct-mode test.
	t.Setenv("HTTP_PROXY", "")
	t.Setenv("HTTPS_PROXY", "")
	t.Setenv("http_proxy", "")
	t.Setenv("https_proxy", "")

	client := NewSafeExternalHTTPClient(5 * time.Second)
	if _, err := client.Get(srv.URL + "/probe"); !errors.Is(err, ErrBlockedExternalURL) {
		t.Fatalf("expected ErrBlockedExternalURL for loopback target, got %v", err)
	}
	if hits.Load() != 0 {
		t.Fatalf("expected 0 hits on loopback server, got %d", hits.Load())
	}

	// Verify CheckRedirect rejects redirect targets to localhost/loopback/non-http and >5 hops.
	redirectReq := &http.Request{URL: &url.URL{Scheme: "http", Host: "127.0.0.1:8080", Path: "/secret"}}
	if err := client.CheckRedirect(redirectReq, []*http.Request{{}}); !errors.Is(err, ErrBlockedExternalURL) {
		t.Fatalf("expected redirect to loopback to fail with ErrBlockedExternalURL, got %v", err)
	}
	fileRedirect := &http.Request{URL: &url.URL{Scheme: "file", Path: "/etc/passwd"}}
	if err := client.CheckRedirect(fileRedirect, []*http.Request{{}}); !errors.Is(err, ErrInvalidExternalURL) {
		t.Fatalf("expected redirect to file:// to fail with ErrInvalidExternalURL, got %v", err)
	}
	pubReq := &http.Request{URL: &url.URL{Scheme: "https", Host: "example.com", Path: "/ok"}}
	if err := client.CheckRedirect(pubReq, make([]*http.Request, maxExternalRedirects)); err == nil {
		t.Fatal("expected error when redirect chain exceeds limit")
	}

	// Verify Dialer.Control rejects loopback IP even if invoked directly (defeats DNS rebinding).
	rt := client.Transport.(*safeExternalRoundTripper)
	if _, err := rt.direct.DialContext(context.Background(), "tcp", srv.Listener.Addr().String()); !errors.Is(err, ErrBlockedExternalURL) {
		t.Fatalf("expected Dialer.Control to block loopback connect, got %v", err)
	}
	if hits.Load() != 0 {
		t.Fatalf("expected 0 hits after direct dial attempt, got %d", hits.Load())
	}
}
