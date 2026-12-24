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

// ExecdPort is the port OpenSandbox's execution daemon listens on in a sandbox
// pod created before w22/m957 (docs/ADR042-sandbox-cluster-substrate.md). It
// runs commands for whoever reaches it, so a pod that may still run it never
// has this port served, and the edge's network policy denies it there too.
// Every other pod runs none, and 44772 is the user's like any other port, as
// on Render.
const ExecdPort = 44772

// ExecdLabel, with the value ExecdNone, marks a sandbox pod that runs no
// execd. The BatchSandbox template (deploy/opensandbox/batchsandbox-template.yaml)
// stamps it together with the pinned execd image whose execd exits at once,
// and a resumed pod keeps the template its sandbox was created with, so the
// label is on exactly the pods that run no execd. Cilium's
// sandbox-ports-execd-free-ingress selects the same label.
const (
	ExecdLabel = "bex.co/execd"
	ExecdNone  = "none"
)

// RunsExecd reports whether a sandbox pod with these labels may run execd on
// ExecdPort: every pod not marked ExecdNone.
func RunsExecd(podLabels map[string]string) bool { return podLabels[ExecdLabel] != ExecdNone }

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

// WakeHold bounds how long the edge holds a request to a waking sandbox
// before it answers what a new request would get then: the no-listener 502
// for a sandbox that runs with nothing on the port, the not-running 503 for one
// that still does not run (w8-routine/m990). Render names no bound. It is
// bex's resume wait for an exec over GraphQL and MCP (the sandbox package's
// defaultResumeWait); production resumed a sandbox for an exec in 4.2 s on
// 2026-12-24 (w8-routine/493).
const WakeHold = 20 * time.Second

// WakeParam is the resolve verb's query parameter a request to the port sends
// (w8-routine/m990): "1" lets the resolve of a suspended sandbox's exposed port
// resume it and answer it resuming, as Render's "A request to a suspended
// sandbox's public URL automatically resumes the sandbox." The edge's watch of
// open connections never sends it, so a sandbox that suspends under an open
// WebSocket is not woken by the re-ask that ends it. A bex-api that predates
// the parameter ignores it and answers suspended.
const WakeParam = "wake"

// WakePath is ResolvePath asking the verb to wake a suspended sandbox.
func WakePath(sandboxID string, port int) string {
	return ResolvePath(sandboxID, port) + "?" + WakeParam + "=1"
}

// The Render statuses the edge reads off a Target to hold a request: a sandbox
// that suspends or resumes, or a suspended one a wake may resume
// (w8-routine/m990). They are the sandbox package's Status values.
const (
	StatusRunning    = "running"
	StatusSuspending = "suspending"
	StatusSuspended  = "suspended"
	StatusResuming   = "resuming"
)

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
	// Without it the edge answers 503 for a sandbox that is not running, or
	// holds the request while the sandbox suspends or resumes (w8-routine/m990).
	PodIP string `json:"podIP,omitempty"`
	// Held is an operator's hold on the sandbox's or its workspace's public
	// URLs (w22/m938, docs/runbooks/sandbox-port-abuse.md): the edge answers
	// 503 and ends the port's open requests, whatever the sandbox's state.
	Held bool `json:"held,omitempty"`
	// NoListener is a running sandbox whose port nothing of the user's can
	// answer: ExecdPort on a pod that may still run execd. The edge answers
	// as it does when nothing listens, 502, and PodIP is left empty, so an
	// edge that predates the field answers 503 and never forwards.
	NoListener bool `json:"noListener,omitempty"`
}

// Serves reports whether the edge may forward to the target.
func (t Target) Serves() bool { return t.PodIP != "" && !t.Held && !t.NoListener }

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
