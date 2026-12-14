package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"
)

const (
	// MaxExternalCoverBytes caps remote cover image downloads to prevent memory exhaustion.
	MaxExternalCoverBytes = 20 << 20
	maxExternalRedirects  = 5
)

var (
	ErrInvalidExternalURL    = errors.New("invalid URL: only http/https schemes are allowed")
	ErrBlockedExternalURL    = errors.New("blocked URL: private or local network addresses are not allowed")
	ErrExternalImageTooLarge = errors.New("cover image exceeds maximum allowed size")
)

var blockedExternalPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),       // "this" network
	netip.MustParsePrefix("100.64.0.0/10"),   // CGNAT / shared address space
	netip.MustParsePrefix("192.0.0.0/24"),    // IETF protocol assignments
	netip.MustParsePrefix("192.0.2.0/24"),    // TEST-NET-1
	netip.MustParsePrefix("198.18.0.0/15"),   // benchmarking
	netip.MustParsePrefix("198.51.100.0/24"), // TEST-NET-2
	netip.MustParsePrefix("203.0.113.0/24"),  // TEST-NET-3
	netip.MustParsePrefix("240.0.0.0/4"),     // reserved + broadcast
	netip.MustParsePrefix("64:ff9b::/96"),    // NAT64 well-known prefix
	netip.MustParsePrefix("64:ff9b:1::/48"),  // NAT64 local-use prefix
	netip.MustParsePrefix("100::/64"),        // IPv6 discard-only
	netip.MustParsePrefix("2001:db8::/32"),   // IPv6 documentation
}

// IsBlockedExternalIP reports whether ip belongs to a non-public, loopback,
// private, link-local, CGNAT, NAT64, or reserved range that server-side URL
// fetchers must refuse to contact.
func IsBlockedExternalIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return true
	}
	return isBlockedExternalAddr(addr)
}

func isBlockedExternalAddr(addr netip.Addr) bool {
	if !addr.IsValid() {
		return true
	}
	addr = addr.Unmap()
	if !addr.IsGlobalUnicast() || addr.IsPrivate() || addr.IsLoopback() ||
		addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() ||
		addr.IsInterfaceLocalMulticast() || addr.IsMulticast() || addr.IsUnspecified() {
		return true
	}
	for _, prefix := range blockedExternalPrefixes {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

func validateExternalHostName(host string) error {
	host = strings.TrimSpace(host)
	if host == "" {
		return ErrInvalidExternalURL
	}
	normalized := strings.ToLower(strings.TrimSuffix(host, "."))
	if normalized == "" ||
		normalized == "localhost" ||
		strings.HasSuffix(normalized, ".localhost") ||
		strings.HasSuffix(normalized, ".local") ||
		strings.HasSuffix(normalized, ".internal") {
		return fmt.Errorf("%w: host %q", ErrBlockedExternalURL, host)
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		if isBlockedExternalAddr(addr) {
			return fmt.Errorf("%w: IP %s", ErrBlockedExternalURL, addr)
		}
		return nil
	}
	return nil
}

// ValidateExternalURL verifies that rawURL uses http or https and does not
// directly target localhost, local/internal domains, or non-public IP literals.
func ValidateExternalURL(rawURL string) (*url.URL, error) {
	rawURL = strings.TrimSpace(rawURL)
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, ErrInvalidExternalURL
	}
	scheme := strings.ToLower(u.Scheme)
	if (scheme != "http" && scheme != "https") || u.Hostname() == "" {
		return nil, ErrInvalidExternalURL
	}
	u.Scheme = scheme
	if err := validateExternalHostName(u.Hostname()); err != nil {
		return nil, err
	}
	return u, nil
}

func resolveAndVerifyExternalHost(ctx context.Context, host string) error {
	if err := validateExternalHostName(host); err != nil {
		return err
	}
	if _, err := netip.ParseAddr(host); err == nil {
		return nil
	}
	addrs, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil || len(addrs) == 0 {
		if err != nil {
			return fmt.Errorf("%w: resolve %q: %v", ErrBlockedExternalURL, host, err)
		}
		return fmt.Errorf("%w: no public IP for %q", ErrBlockedExternalURL, host)
	}
	for _, addr := range addrs {
		if isBlockedExternalAddr(addr) {
			return fmt.Errorf("%w: host %q resolved to %s", ErrBlockedExternalURL, host, addr)
		}
	}
	return nil
}

type safeExternalRoundTripper struct {
	direct *http.Transport
	proxied *http.Transport
}

func (rt *safeExternalRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	if req == nil || req.URL == nil {
		return nil, ErrInvalidExternalURL
	}
	if _, err := ValidateExternalURL(req.URL.String()); err != nil {
		return nil, err
	}
	proxyURL, err := http.ProxyFromEnvironment(req)
	if err != nil {
		return nil, err
	}
	if proxyURL != nil {
		// When the operator configured an environment HTTP(S) proxy (often running
		// on 127.0.0.1 or a LAN host), verify the destination host resolves strictly
		// to public IPs before forwarding via the proxy.
		if err := resolveAndVerifyExternalHost(req.Context(), req.URL.Hostname()); err != nil {
			return nil, err
		}
		return rt.proxied.RoundTrip(req)
	}
	return rt.direct.RoundTrip(req)
}

// NewSafeExternalHTTPClient returns an HTTP client that blocks SSRF targets
// (loopback, private, link-local, CGNAT, NAT64, reserved ranges, and localhost)
// both at URL/redirect validation time and at TCP connect time via Dialer.Control
// to defeat DNS rebinding.
func NewSafeExternalHTTPClient(timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	safeDialer := &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
		Control: func(network, address string, c syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			addr, parseErr := netip.ParseAddr(host)
			if parseErr != nil || isBlockedExternalAddr(addr) {
				return fmt.Errorf("%w: refusing connection to %s", ErrBlockedExternalURL, host)
			}
			return nil
		},
	}

	directTransport := &http.Transport{
		Proxy:                 nil,
		DialContext:           safeDialer.DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          16,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}

	proxyDialer := &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	proxiedTransport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           proxyDialer.DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          16,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}

	return &http.Client{
		Timeout: timeout,
		Transport: &safeExternalRoundTripper{
			direct:  directTransport,
			proxied: proxiedTransport,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxExternalRedirects {
				return fmt.Errorf("too many redirects")
			}
			_, err := ValidateExternalURL(req.URL.String())
			return err
		},
	}
}

// FetchSafeExternalImage downloads a remote image using NewSafeExternalHTTPClient
// while enforcing MaxExternalCoverBytes and guaranteed response body cleanup.
func FetchSafeExternalImage(rawURL string, timeout time.Duration) ([]byte, int, error) {
	return fetchSafeExternalImageWithLimit(rawURL, timeout, MaxExternalCoverBytes)
}

func fetchSafeExternalImageWithLimit(rawURL string, timeout time.Duration, maxBytes int64) ([]byte, int, error) {
	parsedURL, err := ValidateExternalURL(rawURL)
	if err != nil {
		return nil, 0, err
	}
	if maxBytes <= 0 {
		maxBytes = MaxExternalCoverBytes
	}

	req, err := http.NewRequest(http.MethodGet, parsedURL.String(), nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("User-Agent", "NowenReader/1.0")

	client := NewSafeExternalHTTPClient(timeout)
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode, fmt.Errorf("remote server returned HTTP %d", resp.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	if len(data) == 0 {
		return nil, resp.StatusCode, fmt.Errorf("empty image response")
	}
	if int64(len(data)) > maxBytes {
		return nil, resp.StatusCode, ErrExternalImageTooLarge
	}
	return data, resp.StatusCode, nil
}
