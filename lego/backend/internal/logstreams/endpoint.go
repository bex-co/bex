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

// Package logstreams is Render's log stream settings (/logs/streams, w6/m1002,
// docs/ADR129-telemetry-streams.md): a workspace's default stream (an
// endpoint, an optional token and Render's `preview` setting) and per-resource
// overrides that drop a resource's logs (Pro and higher) or send them
// elsewhere (Scale and higher). The settings live in the control-plane
// database; a token lives in OpenBao and is never read back. The forwarder
// (internal/logforward, cmd/log-forwarder) delivers the lines.
package logstreams

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/types/netutil"
)

// Setting values: Render's `setting` and `preview` enum.
const (
	SettingSend = "send"
	SettingDrop = "drop"
)

// OwnerResource is the resource_id of the workspace default in the store.
const OwnerResource = ""

// maxEndpointLen bounds a stored endpoint.
const maxEndpointLen = 2048

// SecretPath is where a stream's token is kept in OpenBao: the workspace's own
// path, one entry for its default and one per overriding resource.
func SecretPath(workspaceID, resourceID string) string {
	if resourceID == OwnerResource {
		resourceID = "owner"
	}
	return "log-streams/" + workspaceID + "/" + resourceID
}

// SecretKey is the key of the token inside that entry, and secretEndpointKey
// that of the endpoint it was saved for.
const (
	SecretKey         = "token"
	secretEndpointKey = "endpoint"
)

// TokenFor reads the token out of the OpenBao entry of a stream that sends to
// endpoint, "" when the entry holds none. ok is false for an entry saved for
// another endpoint: a save writes the entry and then the row, so a reader can
// find one without the other (ADR129 D4). An entry that names no endpoint was
// written before entries did, and is the stream's. The key's presence says
// so, not its value: a default may store a token with an empty endpoint.
func TokenFor(entry map[string]string, endpoint string) (token string, ok bool) {
	if savedFor, named := entry[secretEndpointKey]; named && savedFor != endpoint {
		return "", false
	}
	return entry[SecretKey], true
}

// SaveContext is what a stream's save writes its token, its row and its audit
// row on. It outlives the request, so a caller who leaves midway does not
// leave one without the others, and it ends by itself.
func SaveContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
}

// Resolver answers a host's addresses; net.DefaultResolver in production.
type Resolver func(ctx context.Context, host string) ([]net.IP, error)

func defaultResolver(ctx context.Context, host string) ([]net.IP, error) {
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	out := make([]net.IP, 0, len(addrs))
	for _, a := range addrs {
		out = append(out, a.IP)
	}
	return out, nil
}

// CheckEndpoint validates and normalizes a stream endpoint: a syslog
// `host:port`, or an `https://` provider URL (ADR129). A host that is, or
// resolves to, a loopback, private, link-local or otherwise non-public address
// is refused (the forwarder checks again at every dial). resolve nil uses the
// system resolver; a name that does not resolve is refused too, as no line
// could reach it.
// CheckEndpointForm is CheckEndpoint's pure half: the endpoint's syntax
// (non-empty, bounded length, an https URL without credentials or a
// host:port with a port in range), deciding nothing about the host. It
// returns the trimmed endpoint and its host. Plan-gated writers judge it
// before their gate, so a malformed endpoint answers its 400 on any plan;
// resolution and the public-host refusal stay behind the gate, as
// metricsstream keeps its URL check's lookup half there.
func CheckEndpointForm(endpoint string) (string, string, error) {
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" {
		return "", "", fmt.Errorf("%w: endpoint must not be empty", core.ErrBadRequest)
	}
	if len(endpoint) > maxEndpointLen {
		return "", "", fmt.Errorf("%w: endpoint is longer than %d characters", core.ErrBadRequest, maxEndpointLen)
	}
	var host string
	if strings.Contains(endpoint, "://") {
		u, err := url.Parse(endpoint)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
			return "", "", fmt.Errorf("%w: endpoint must be host:port, or an https:// URL without credentials", core.ErrBadRequest)
		}
		host = u.Hostname()
	} else {
		h, port, err := net.SplitHostPort(endpoint)
		if err != nil {
			return "", "", fmt.Errorf("%w: endpoint must be host:port, for example logs.example.com:6514", core.ErrBadRequest)
		}
		if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
			return "", "", fmt.Errorf("%w: endpoint port must be between 1 and 65535", core.ErrBadRequest)
		}
		host = h
	}
	return endpoint, host, nil
}

func CheckEndpoint(ctx context.Context, endpoint string, resolve Resolver) (string, error) {
	endpoint, host, err := CheckEndpointForm(endpoint)
	if err != nil {
		return "", err
	}
	if netutil.UnsafeOriginHost(host) {
		return "", errNotPublic()
	}
	if net.ParseIP(host) == nil {
		if resolve == nil {
			resolve = defaultResolver
		}
		ips, err := resolve(ctx, host)
		if err != nil || len(ips) == 0 {
			return "", fmt.Errorf("%w: endpoint host %q does not resolve", core.ErrBadRequest, host)
		}
		for _, ip := range ips {
			if netutil.UnsafeOriginIP(ip) {
				return "", errNotPublic()
			}
		}
	}
	return endpoint, nil
}

func errNotPublic() error {
	return fmt.Errorf("%w: endpoint must be a public address; private, loopback and link-local addresses are refused", core.ErrBadRequest)
}
