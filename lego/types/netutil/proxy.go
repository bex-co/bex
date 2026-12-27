/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package netutil

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// ProxyErrorHeader is set on HTTP CONNECT error responses emitted by
// bex-image-pull-proxy so platform callers (bex-operator and bex-api) can
// distinguish an SSRF refusal from a generic upstream failure without
// scraping free-form status text.
const (
	ProxyErrorHeader         = "X-Bex-Proxy-Error"
	ProxyErrorBlockedAddress = "blocked-address"
	ProxyErrorDisallowedPort = "disallowed-port"
)

// ErrDisallowedPort is the error a guarded proxy transport returns when the
// egress proxy refuses the CONNECT target's port. Like ErrBlockedAddress it
// is definitive: the proxy repeats the refusal on every retry, so callers
// must classify it as a refusal, never as a transient failure. Its text is
// part of the transport contract; match it with errors.Is.
var ErrDisallowedPort = errors.New("destination port is not allowed by the egress proxy")

// ErrProxyAtCapacity is the error a guarded proxy transport returns when the
// egress proxy has no tunnel left for the CONNECT. It passes on a retry, and
// like a proxy nobody could reach it says nothing about the destination
// (ProxyFailed).
var ErrProxyAtCapacity = errors.New("the egress proxy has no tunnel left")

// ParseHTTPProxyURL validates a configured cluster-internal HTTP CONNECT proxy
// URL (such as BEX_IMAGE_REGISTRY_PROXY_URL). An empty string returns (nil, nil)
// meaning direct dialing is used. Non-empty values must be plain http://<host>[:port]
// with no credentials, path, query, or fragment.
func ParseHTTPProxyURL(raw string) (*url.URL, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return nil, fmt.Errorf("invalid proxy URL: %w", err)
	}
	if u.Scheme != "http" {
		return nil, fmt.Errorf("invalid proxy URL scheme %q: only http is supported", u.Scheme)
	}
	if u.Opaque != "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("invalid proxy URL %q: credentials, query, and fragment are not allowed", trimmed)
	}
	if u.Path != "" && u.Path != "/" {
		return nil, fmt.Errorf("invalid proxy URL %q: path is not allowed", trimmed)
	}
	host := u.Hostname()
	if host == "" {
		return nil, fmt.Errorf("invalid proxy URL %q: host is required", trimmed)
	}
	if portStr := u.Port(); portStr != "" {
		port, perr := strconv.Atoi(portStr)
		if perr != nil || port < 1 || port > 65535 {
			return nil, fmt.Errorf("invalid proxy URL %q: port %q is out of range", trimmed, portStr)
		}
	}
	return &url.URL{Scheme: "http", Host: u.Host}, nil
}

// ValidateExternalProxyTarget enforces client-side guards before an external
// registry request (or any redirect hop it follows) is sent to the egress
// CONNECT proxy: only HTTPS destinations are admitted, and localhost or
// literal non-public IP destinations are refused with ErrBlockedAddress.
func ValidateExternalProxyTarget(req *http.Request) error {
	if req == nil || req.URL == nil {
		return fmt.Errorf("missing target URL")
	}
	if !strings.EqualFold(req.URL.Scheme, "https") {
		return fmt.Errorf("external registry proxy requires https scheme, got %q", req.URL.Scheme)
	}
	host := req.URL.Hostname()
	if host == "" {
		return fmt.Errorf("external registry proxy target host is empty")
	}
	if strings.EqualFold(host, "localhost") {
		return ErrBlockedAddress
	}
	// A legacy spelling (127.1, 0177.0.0.1, one integer) is refused
	// outright: ParseIP cannot read it, but a resolver may.
	if ip := net.ParseIP(host); ip != nil {
		if UnsafeOriginIP(ip) {
			return ErrBlockedAddress
		}
	} else if IsLegacyIPv4Literal(host) {
		return ErrBlockedAddress
	}
	return nil
}

// ProxyConnectError translates a proxy CONNECT refusal header into
// ErrBlockedAddress (or ErrDisallowedPort) so callers classify DNS-resolved
// private/metadata targets — and ports the egress proxy does not serve —
// identically whether or not the egress proxy is configured. A refusal the
// proxy repeats on every retry must never surface as a bare transport error:
// without the header translation the RoundTrip fails with an untyped
// "Forbidden" that callers misread as a transient upstream failure. The
// proxy's own 503 is ErrProxyAtCapacity, for the same reason.
func ProxyConnectError(res *http.Response) error {
	if res != nil && res.StatusCode == http.StatusServiceUnavailable {
		return ErrProxyAtCapacity
	}
	if res == nil || res.StatusCode != http.StatusForbidden {
		return nil
	}
	switch res.Header.Get(ProxyErrorHeader) {
	case ProxyErrorBlockedAddress:
		return ErrBlockedAddress
	case ProxyErrorDisallowedPort:
		return ErrDisallowedPort
	default:
		return nil
	}
}

// ProxyFailed reports a request its own proxy did not carry: the proxy could
// not be reached (net/http names that dial "proxyconnect" and any other
// "dial") or had no tunnel left. No destination was asked, so the failure says
// nothing about it.
func ProxyFailed(err error) bool {
	if errors.Is(err, ErrProxyAtCapacity) {
		return true
	}
	op, ok := errors.AsType[*net.OpError](err)
	return ok && op.Op == "proxyconnect"
}

// NewGuardedProxyTransport returns an http.RoundTripper that routes external
// HTTPS requests through proxyURL while preserving client-side target guards,
// metadata-safe dialing to the in-cluster proxy, and ErrBlockedAddress
// propagation from the proxy's CONNECT response.
func NewGuardedProxyTransport(base *http.Transport, proxyURL *url.URL, dialTimeout time.Duration) http.RoundTripper {
	var tr *http.Transport
	if base != nil {
		tr = base.Clone()
	} else {
		tr = http.DefaultTransport.(*http.Transport).Clone()
	}
	tr.Proxy = http.ProxyURL(proxyURL)
	// The configured proxy lives on a cluster-internal ClusterIP (or loopback
	// in tests), so UnsafeMetadataIP permits dialing the proxy while still
	// refusing link-local cloud metadata addresses.
	tr.DialContext = SafeDialContextFunc(dialTimeout, UnsafeMetadataIP)
	tr.OnProxyConnectResponse = func(_ context.Context, _ *url.URL, _ *http.Request, res *http.Response) error {
		return ProxyConnectError(res)
	}
	return guardedProxyRoundTripper{next: tr}
}

type guardedProxyRoundTripper struct {
	next *http.Transport
}

func (g guardedProxyRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	if err := ValidateExternalProxyTarget(req); err != nil {
		return nil, err
	}
	return g.next.RoundTrip(req)
}

func (g guardedProxyRoundTripper) CloseIdleConnections() {
	g.next.CloseIdleConnections()
}
