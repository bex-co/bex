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

// Package httpclient owns the operator's bounded, pooled HTTP dependency
// policy. Registry and Prometheus calls share one transport instead of creating
// unbounded default clients or inheriting the net/http zero-timeout defaults.
package httpclient

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/bex-co/bex/lego/types/netutil"
)

const (
	RequestTimeout = 5 * time.Second
	MaxBodyBytes   = 1 << 20
)

// Shared is safe for concurrent use and reuses idle connections across every
// reconciler. Tests may still inject a client at the owning seam.
var Shared = New(RequestTimeout)

func New(totalTimeout time.Duration) *http.Client {
	return &http.Client{
		Transport: newDirectTransport(),
		Timeout:   totalTimeout,
	}
}

func newDirectTransport() *http.Transport {
	return &http.Transport{
		// No ambient proxy (w1/m66 F9): this client's destination policy is
		// implemented at dial time (below), and ProxyFromEnvironment would hand
		// the dialer the PROXY's address while the proxy resolved and fetched the
		// tenant-influenced target — silently bypassing the metadata guard. A
		// dial-time guard and an ambient proxy are incompatible.
		Proxy: nil,
		// SSRF guard (w1/m53): block the cloud-metadata endpoint / link-local
		// while still permitting the private ClusterIP services this client
		// legitimately reaches (Zot registry, Prometheus) and loopback — so a
		// tenant-influenced image host can never steer an operator dial at
		// 169.254.169.254.
		DialContext:           netutil.SafeDialContextFunc(2*time.Second, netutil.UnsafeMetadataIP),
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		MaxIdleConnsPerHost:   10,
		IdleConnTimeout:       60 * time.Second,
		TLSHandshakeTimeout:   2 * time.Second,
		ResponseHeaderTimeout: 3 * time.Second,
		ExpectContinueTimeout: time.Second,
	}
}

// NewExternalRegistryClient builds the bounded HTTP client for external OCI
// registry reads (ADR125 D12, w4/m717). When proxyRaw is empty it returns
// New(totalTimeout) so local/dev clusters keep dialing directly with Proxy: nil.
// When set, proxyRaw must be a valid http://<host>[:port] URL (failing closed
// otherwise), and external HTTPS requests tunnel through it while preserving
// client-side target guards and ErrBlockedAddress propagation. Internal Zot
// reads never use this client.
func NewExternalRegistryClient(totalTimeout time.Duration, proxyRaw string) (*http.Client, error) {
	proxyURL, err := netutil.ParseHTTPProxyURL(proxyRaw)
	if err != nil {
		return nil, err
	}
	if proxyURL == nil {
		return New(totalTimeout), nil
	}
	return &http.Client{
		Transport: netutil.NewGuardedProxyTransport(newDirectTransport(), proxyURL, 2*time.Second),
		Timeout:   totalTimeout,
	}, nil
}

// WithTimeout adds the operator's total request deadline while preserving an
// earlier caller deadline or cancellation.
func WithTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, RequestTimeout)
}

func ReadAll(body io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(body, MaxBodyBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxBodyBytes {
		return nil, fmt.Errorf("HTTP response body exceeds %d bytes", MaxBodyBytes)
	}
	return data, nil
}

func DecodeJSON(body io.Reader, dst any) error {
	data, err := ReadAll(body)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, dst); err != nil {
		return err
	}
	return nil
}
