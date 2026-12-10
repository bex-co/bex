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

// Package sandboxhost is the one place that knows what a sandbox port's public
// host looks like (docs/ADR104-sandbox-render-parity.md § Ports and public
// URLs): "<sandboxId>--<port>", one DNS label under the sandbox ports domain,
// as Render serves https://{SANDBOX_ID}--{PORT_NUMBER}.onrender.run. It also
// holds the resolve verb's wire shape, the one question the sandbox-ports edge
// asks bex-api about such a host.
//
// It is a leaf (it imports only internal/id and publichost, another leaf) so
// that the edge proxy, bex-api and the store that mints service slugs agree on
// the shape without importing each other.
package sandboxhost

import (
	"strconv"
	"strings"
	"time"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/objectstorage/publichost"
)

// separator joins the sandbox id and the port in the label. A sandbox id never
// holds two dashes in a row, so the first "--" is the split.
const separator = "--"

// The port range Render accepts: "an integer between 1 and 65535, inclusive".
const (
	MinPort = 1
	MaxPort = 65535
)

// How long the edge keeps serving a port after its row is gone. One resolve
// answers new requests for CacheTTL, and every WatchInterval the edge re-asks
// about each port with open requests, past its cache, and ends those the new
// answer no longer serves. So a hidden port stops serving, open WebSockets
// included, within RevokeWithin of its row's delete: the watch interval and a
// second for the resolve. A hide waits that long before it answers, as
// Render's "returns only after routing to the port is revoked and its open
// connections ... are disconnected".
const (
	CacheTTL      = 2 * time.Second
	WatchInterval = 2 * time.Second
	RevokeWithin  = max(CacheTTL, WatchInterval) + time.Second
)

// ExecdPort is the port of the OpenSandbox execution daemon inside every
// sandbox pod (docs/ADR042-sandbox-cluster-substrate.md). It runs commands for
// whoever reaches it, so no public URL ever forwards to it, whatever a
// sandbox's exposed set says, and the edge's network policy denies it too.
const ExecdPort = 44772

// Label is the host label of one sandbox port, "<sandboxId>--<port>". ok is
// false for anything but a well-formed sbx- id and a port Render accepts.
func Label(sandboxID string, port int) (label string, ok bool) {
	if !isSandboxID(sandboxID) || port < MinPort || port > MaxPort {
		return "", false
	}
	return sandboxID + separator + strconv.Itoa(port), true
}

// Parse is the sandbox id and port a host label names, the inverse of Label.
// It accepts exactly Label's output: a well-formed sbx- id, "--", and a
// decimal port with no sign and no leading zero, so one sandbox port has one
// host and no label names some other id.
func Parse(label string) (sandboxID string, port int, ok bool) {
	sandboxID, digits, found := strings.Cut(label, separator)
	if !found || !isSandboxID(sandboxID) || !canonicalPort(digits) {
		return "", 0, false
	}
	port, err := strconv.Atoi(digits)
	if err != nil || port < MinPort || port > MaxPort {
		return "", 0, false
	}
	return sandboxID, port, true
}

// ParseHost is the sandbox id and port a request host names: its first label,
// after letter case, a port and a trailing dot are normalized away. The domain
// under the label is the route's to check, not this function's (the edge
// route matches the whole host).
func ParseHost(host string) (sandboxID string, port int, ok bool) {
	label, _, _ := strings.Cut(publichost.NormalizeHost(host), ".")
	return Parse(label)
}

// Reserved reports whether a service slug has the shape of a sandbox port's
// host label. A slug is the label of the service's own host under the shared
// domain, so a service can never take one; such a name takes a suffixed slug,
// as a taken subdomain does. Only the exact shape is reserved, in any letter
// case (a host is matched without it): a service called "sbx-demo" keeps its
// name.
func Reserved(slug string) bool {
	_, _, ok := Parse(strings.ToLower(slug))
	return ok
}

// ResolvePattern is the verb the edge asks bex-api where a host goes, on
// bex-api's sandbox-ports listener (never the public API).
const ResolvePattern = "GET /v1/sandbox-ports/{sandboxId}/{port}"

// ResolvePath is ResolvePattern's path for one sandbox port.
func ResolvePath(sandboxID string, port int) string {
	return "/v1/sandbox-ports/" + sandboxID + "/" + strconv.Itoa(port)
}

// Target is the resolve verb's answer: where a request for one exposed
// sandbox port goes. The verb answers 404 for a port that serves nothing.
type Target struct {
	// Workspace owns the sandbox.
	Workspace string `json:"workspace"`
	// Namespace is the workspace's sandbox namespace, the label the edge
	// meters a workspace's bytes and open requests under: the egress meter's
	// own label for the same workspace's sandboxes (w22/m938).
	Namespace string `json:"namespace,omitempty"`
	// Status is the sandbox's Render status; empty when Held.
	Status string `json:"status,omitempty"`
	// PodIP is set only while the sandbox is running and its pod is ready.
	// Without it the edge answers 503, as Render answers "Requests to any URL
	// of a suspended sandbox receive a 503 response."
	PodIP string `json:"podIP,omitempty"`
	// Held is an operator's hold on the sandbox's or its workspace's public
	// URLs (w22/m938, docs/runbooks/sandbox-port-abuse.md): the edge answers
	// 503 and ends the port's open requests, whatever the sandbox's state.
	Held bool `json:"held,omitempty"`
}

// Serves reports whether the edge may forward to the target.
func (t Target) Serves() bool { return t.PodIP != "" && !t.Held }

// isSandboxID reports a well-formed sbx- id.
func isSandboxID(s string) bool {
	kind, ok := ids.KindOf(s)
	return ok && kind == ids.Sandbox
}

// canonicalPort reports one to five ASCII digits with no leading zero.
func canonicalPort(s string) bool {
	if s == "" || len(s) > 5 || s[0] == '0' {
		return false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
