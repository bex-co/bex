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

package sandbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"strconv"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/sandboxhost"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// Render's sandbox ports API (w22/m939; docs/ADR104-sandbox-render-parity.md
// § Ports and public URLs). The wire contract is Render's generated clients
// (render-oss/sdk at ede1be76, CLI v2.43.0 pkg/client), frozen in
// testdata/sdk-v1.18.0-contract.json: `GET /sandboxes/{id}/ports` lists the
// exposed set, `GET …/ports/{port}` reads one port (404 port_not_exposed when
// it is not), `PUT …/ports/{port}` exposes one (Render: "Returns the same URL
// if already exposed"; 409 port_limit_exceeded past 10) and `DELETE
// …/ports/{port}` hides one (204, "Succeeds if the port is already closed").
// A create's `exposedPorts` exposes its ports as the sandbox starts, and a
// sandbox's detail read (create and get) carries `exposedPorts`. The set lives
// in the store (sandbox_exposed_ports), where the sandbox-ports edge reads it
// (ports.go): it outlives a suspend, starts empty on a snapshot restore (a
// restore is a new sandbox id), and is dropped when the sandbox ends.

const (
	// MaxExposedPorts is Render's limit: "at most 10 ports may be exposed".
	MaxExposedPorts = 10
	// PortProtocolTCP is the one value of Render's sandboxPortProtocol.
	PortProtocolTCP = "tcp"

	// CodePortLimitExceeded is Render's 409 for an expose past the limit; its
	// body carries limit and usage (sandboxPortLimitError), and both SDKs
	// raise their port-limit error class on it.
	CodePortLimitExceeded = "port_limit_exceeded"
	// CodePortNotExposed is the 404 of a port read whose port is not exposed;
	// both SDKs raise their port-not-exposed error class on it.
	CodePortNotExposed = "port_not_exposed"
	// CodeSandboxPortInvalid is Render's invalid_port: the 400 for a port
	// outside 1-65535 and for a create's malformed exposedPorts.
	CodeSandboxPortInvalid = "invalid_port"
	// CodeSandboxIngressNotFound is Render's sandbox_ingress_not_found, the 404
	// of every ports operation whose "sandbox doesn't exist, has terminated,
	// isn't visible to the caller, or its workspace can't use sandbox ingress"
	// (a deployment that serves no sandbox URL is the last).
	CodeSandboxIngressNotFound = "sandbox_ingress_not_found"
	// CodePortRoutingUnavailable is Render's 503 for a port change that
	// "failed or couldn't be confirmed. Retry the request".
	CodePortRoutingUnavailable = "port_routing_unavailable"
)

// PortRequest is one port a create asks to expose: Render's sandboxPort.
type PortRequest struct {
	Protocol string `json:"protocol" jsonschema:"tcp, the only one"`
	Port     int    `json:"port" jsonschema:"the port a process in the sandbox listens on, 1 to 65535"`
}

// ExposedPort is one exposed port and its public URL: Render's
// sandboxExposedPort.
type ExposedPort struct {
	Protocol string `json:"protocol"`
	Port     int    `json:"port"`
	URL      string `json:"url"`
}

// portsOffered reports whether this deployment serves sandbox URLs: the
// exposed set has a store and the hosts have a domain the edge answers.
func (s *Service) portsOffered() bool {
	return s.ExposedPorts != nil && s.PortsDomain != ""
}

const portsUnavailableMessage = "public sandbox URLs are not available on this deployment"

func portsUnavailable() error {
	return core.NewNotFoundError(CodeSandboxIngressNotFound, portsUnavailableMessage, nil)
}

// ingressNotFound is the 404 of a ports operation whose sandbox is not there
// for the caller: missing, in another workspace, or terminated.
func ingressNotFound(id string) error {
	return core.NewResourceNotFoundError("sandbox", CodeSandboxIngressNotFound, "sandbox not found", idParams(ids.Sandbox, id))
}

// portRoutingUnavailable is the 503 of a port write the store did not take.
func portRoutingUnavailable(sandboxID string, port int, err error) error {
	log.Printf("sandbox: port %d of %s: routing change failed: %v", port, sandboxID, err)
	return core.NewUnavailableError(CodePortRoutingUnavailable,
		fmt.Sprintf("the routing change for port %d of sandbox %s failed or could not be confirmed: retry the request", port, sandboxID),
		map[string]any{"id": sandboxID, "port": port})
}

// portURL is the public URL of one sandbox port.
func (s *Service) portURL(sandboxID string, port int) string {
	label, _ := sandboxhost.Label(sandboxID, port)
	return "https://" + label + "." + s.PortsDomain
}

func (s *Service) portView(sandboxID string, port int) ExposedPort {
	return ExposedPort{Protocol: PortProtocolTCP, Port: port, URL: s.portURL(sandboxID, port)}
}

// portViews lists the ports' views, lowest port first.
func (s *Service) portViews(sandboxID string, ports []int) []ExposedPort {
	ports = slices.Sorted(slices.Values(ports))
	out := make([]ExposedPort, 0, len(ports))
	for _, port := range ports {
		out = append(out, s.portView(sandboxID, port))
	}
	return out
}

// validatePort refuses a port Render would not accept. Render reserves none,
// and neither does bex (w22/m957, ADR104 § Ports and public URLs).
func validatePort(port int) error {
	if port < sandboxhost.MinPort || port > sandboxhost.MaxPort {
		return portOutOfRange(port)
	}
	return nil
}

// InvalidPortError is portOutOfRange for the REST schema gate, which refuses a
// path's port outside 1-65535 before the verbs run.
func InvalidPortError(port any) error { return portOutOfRange(port) }

// InvalidExposedPortsError is a create's invalid_port for the REST schema
// gate, which refuses an exposedPorts that breaks Render's sandboxPorts schema
// before the Service reads it (w6/298). Render answers every such list with
// invalid_port. A list that decodes gets the Service's own refusal, so REST
// words it as GraphQL and MCP do; one the Service would take (an entry with
// no protocol, which Render's schema requires) or that does not decode is
// refused with the schema's rule.
func InvalidExposedPortsError(value any) error {
	var req []PortRequest
	if raw, err := json.Marshal(value); err == nil && json.Unmarshal(raw, &req) == nil {
		if _, err := createPorts(req); err != nil {
			return err
		}
	}
	return core.NewBadRequestError(CodeSandboxPortInvalid,
		fmt.Sprintf("exposedPorts must list at most %d entries of {\"protocol\": %q, \"port\": %d-%d}, each port once",
			MaxExposedPorts, PortProtocolTCP, sandboxhost.MinPort, sandboxhost.MaxPort),
		map[string]any{"field": "exposedPorts", "limit": MaxExposedPorts})
}

// portOutOfRange is the 400 for a port path or field that is not a port from
// MinPort to MaxPort. It quotes a number the caller sent (the pinned CLI's
// "port 0 is outside the supported range", lego/cli/testdata/
// sandbox-ports-contract.json), and nothing else: a path segment or a JSON
// value that is no number may be a secret pasted into the wrong place
// (ADR006, w22/m1214).
func portOutOfRange(port any) error {
	numeric := false
	switch p := port.(type) {
	case int, int64, float64:
		numeric = true
	case string:
		_, err := strconv.Atoi(p)
		numeric = err == nil
	}
	if !numeric {
		return core.NewBadRequestError(CodeSandboxPortInvalid,
			fmt.Sprintf("port must be an integer from %d to %d", sandboxhost.MinPort, sandboxhost.MaxPort),
			map[string]any{"min": sandboxhost.MinPort, "max": sandboxhost.MaxPort})
	}
	return core.NewBadRequestError(CodeSandboxPortInvalid,
		fmt.Sprintf("port %v is outside the supported range: use a port from %d to %d", port, sandboxhost.MinPort, sandboxhost.MaxPort),
		map[string]any{"port": port, "min": sandboxhost.MinPort, "max": sandboxhost.MaxPort})
}

// createPorts checks a create's exposedPorts as Render's sandboxPorts schema
// states it: "Each port may appear once, and at most 10 ports may be
// exposed", each `tcp` (an omitted protocol is tcp) and in range.
func createPorts(req []PortRequest) ([]int, error) {
	if len(req) > MaxExposedPorts {
		return nil, core.NewBadRequestError(CodeSandboxPortInvalid,
			fmt.Sprintf("a sandbox can expose at most %d ports; %d were given", MaxExposedPorts, len(req)),
			map[string]any{"field": "exposedPorts", "limit": MaxExposedPorts})
	}
	ports := make([]int, 0, len(req))
	seen := make(map[int]bool, len(req))
	for _, p := range req {
		if p.Protocol != "" && p.Protocol != PortProtocolTCP {
			return nil, core.NewBadRequestError(CodeSandboxPortInvalid,
				fmt.Sprintf("port %d: protocol is not supported; only %q is", p.Port, PortProtocolTCP),
				map[string]any{"field": "exposedPorts", "port": p.Port})
		}
		if err := validatePort(p.Port); err != nil {
			return nil, err
		}
		if seen[p.Port] {
			return nil, core.NewBadRequestError(CodeSandboxPortInvalid,
				fmt.Sprintf("port %d is listed more than once", p.Port),
				map[string]any{"field": "exposedPorts", "port": p.Port})
		}
		seen[p.Port] = true
		ports = append(ports, p.Port)
	}
	return ports, nil
}

// portLimitError is Render's 409: its body carries the limit and the set's
// size beside the message and code (sandboxPortLimitError).
func portLimitError(sandboxID string, usage int) error {
	fields := map[string]any{"limit": MaxExposedPorts, "usage": usage}
	err := core.NewConflictError(CodePortLimitExceeded,
		fmt.Sprintf("sandbox %s already exposes %d ports, the most a sandbox can expose: hide one before you expose another", sandboxID, usage),
		fields)
	err.Fields = fields
	return err
}

func portNotExposed(sandboxID string, port int) error {
	return core.NewNotFoundError(CodePortNotExposed,
		fmt.Sprintf("port %d of sandbox %s is not exposed", port, sandboxID),
		map[string]any{"id": sandboxID, "port": port})
}

// portSandbox authorizes relation in the sandbox's workspace, then refuses a
// port the verb names that no URL can serve, and reads the sandbox: live,
// still being created, or ended. An agent session's sandbox has no public
// ports and is not found here.
func (s *Service) portSandbox(ctx context.Context, relation, id string, ports ...int) (string, Sandbox, error) {
	ws, box, err := s.readPortSandbox(ctx, relation, id, ports...)
	if errors.Is(err, core.ErrNotFound) {
		// Render's ports operations carry one 404 code for a sandbox that is
		// not there, whatever the reason.
		return "", Sandbox{}, ingressNotFound(id)
	}
	if err == nil && box.Status == StatusTerminated {
		return "", Sandbox{}, ingressNotFound(id)
	}
	return ws, box, err
}

// refusePort answers refusal, a path port that is not a number, where a port
// write refuses one out of range: once the caller is authorized for it, so a
// caller with no access reads that refusal and its denied audit row, never
// the port's (w22/m1212). verb is the verb's audit name.
func (s *Service) refusePort(ctx context.Context, verb, id string, refusal error) error {
	_, err := s.authorizeSandbox(ctx, id, verb, core.RelCanOperate)
	switch {
	case errors.Is(err, core.ErrNotFound):
		return ingressNotFound(id)
	case err != nil:
		return err
	}
	return refusal
}

// refusePortRead answers refusal, the read's path port that is not a number,
// once the sandbox is found, as Render's retrieve-sandbox-port looks the
// sandbox up first (w6/420): a sandbox that is not there reads its 404
// whatever the port. verb is the read's audit name.
func (s *Service) refusePortRead(ctx context.Context, verb, id string, refusal error) error {
	if _, _, err := s.portSandbox(core.WithAuditVerb(ctx, verb), core.RelCanView, id); err != nil {
		return err
	}
	return refusal
}

func (s *Service) readPortSandbox(ctx context.Context, relation, id string, ports ...int) (string, Sandbox, error) {
	ctx, err := s.authorizeSandbox(ctx, id, core.CurrentVerb(ctx), relation)
	if err != nil {
		return "", Sandbox{}, err
	}
	for _, port := range ports {
		if err := validatePort(port); err != nil {
			return "", Sandbox{}, err
		}
	}
	if !s.enabled() {
		return "", Sandbox{}, core.ErrSandboxesUnavailable
	}
	if !s.portsOffered() {
		return "", Sandbox{}, portsUnavailable()
	}
	key, err := s.workspaceKey(ctx)
	if err != nil {
		return "", Sandbox{}, err
	}
	ws := s.WorkspaceOrDefault(ctx)
	raw, err := s.ownedSandbox(ctx, key, ws, id)
	if err != nil {
		if box, creating, cerr := s.creatingSandbox(ctx, ws, id, err); cerr != nil || creating {
			return ws, box, cerr
		}
		box, err := s.orEnded(ctx, ws, id, err)
		return ws, box, err
	}
	if !idleTracked(raw) {
		return "", Sandbox{}, sandboxNotFound(id)
	}
	return ws, s.sandboxView(raw), nil
}

// exposedSet is the box's exposed ports, lowest first. An ended sandbox
// exposes none: Render deletes its ports with it, and one the sweeper ended
// (OpenSandbox deleted it at its deadline) may still have rows.
func (s *Service) exposedSet(ctx context.Context, ws string, box Sandbox) ([]int, error) {
	if box.Status == StatusTerminated || box.Status == StatusErrored {
		return []int{}, nil
	}
	ports, err := s.ExposedPorts.SandboxExposedPorts(ctx, ws, box.ID)
	if err != nil {
		return nil, store.MapError(err)
	}
	return ports, nil
}

// ListPorts is the sandbox's exposed ports and their URLs, lowest port
// first; an empty list when it exposes none (Render's list-sandbox-ports).
func (s *Service) ListPorts(ctx context.Context, id string) ([]ExposedPort, error) {
	ws, box, err := s.portSandbox(ctx, core.RelCanView, id)
	if err != nil {
		return nil, err
	}
	ports, err := s.exposedSet(ctx, ws, box)
	if err != nil {
		return nil, err
	}
	return s.portViews(box.ID, ports), nil
}

// GetPort is one exposed port and its URL (Render's retrieve-sandbox-port):
// 404 port_not_exposed when the sandbox does not expose it. The port is
// judged once the sandbox is found, as Render's read judges it (w6/420).
func (s *Service) GetPort(ctx context.Context, id string, port int) (ExposedPort, error) {
	ws, box, err := s.portSandbox(ctx, core.RelCanView, id)
	if err != nil {
		return ExposedPort{}, err
	}
	if err := validatePort(port); err != nil {
		return ExposedPort{}, err
	}
	ports, err := s.exposedSet(ctx, ws, box)
	if err != nil {
		return ExposedPort{}, err
	}
	if !slices.Contains(ports, port) {
		return ExposedPort{}, portNotExposed(box.ID, port)
	}
	return s.portView(box.ID, port), nil
}

// ExposePort serves the sandbox's port at its public URL and returns it
// (Render's expose-sandbox-port). It works while the sandbox is creating,
// running, resuming, suspending or suspended: one without a running VM serves
// the port once it runs, and a request to a suspended one's URL wakes it
// (wakeForPort). An exposed port is no change, and an expose past
// MaxExposedPorts is Render's 409 port_limit_exceeded.
func (s *Service) ExposePort(ctx context.Context, id string, port int) (ExposedPort, error) {
	ws, box, err := s.portSandbox(ctx, core.RelCanOperate, id, port)
	if err != nil {
		return ExposedPort{}, err
	}
	if box.Status == StatusErrored {
		return ExposedPort{}, sandboxEndedError(box)
	}
	usage, exceeded, err := s.ExposedPorts.ExposeSandboxPort(ctx, ws, box.ID, port, MaxExposedPorts)
	if err != nil {
		return ExposedPort{}, portRoutingUnavailable(box.ID, port, err)
	}
	if exceeded {
		return ExposedPort{}, portLimitError(box.ID, usage)
	}
	return s.portView(box.ID, port), nil
}

// HidePort stops serving the sandbox's port (Render's hide-sandbox-port). It
// works in any status but errored and succeeds when the port is not exposed.
// While the sandbox runs it answers once the edge has stopped routing to the
// port and closed its open connections, as Render's does: the edge re-asks
// about every port it serves within sandboxhost.RevokeWithin.
func (s *Service) HidePort(ctx context.Context, id string, port int) error {
	ws, box, err := s.portSandbox(ctx, core.RelCanOperate, id, port)
	if err != nil {
		return err
	}
	if box.Status == StatusErrored {
		return sandboxEndedError(box)
	}
	removed, err := s.ExposedPorts.HideSandboxPort(ctx, ws, box.ID, port)
	if err != nil {
		return portRoutingUnavailable(box.ID, port, err)
	}
	if removed && box.Status == StatusRunning {
		s.waitPortRevoked(ctx)
	}
	return nil
}

// waitPortRevoked waits until the edge can no longer serve a port whose row
// is gone; a caller that leaves first stops the wait, not the hide.
func (s *Service) waitPortRevoked(ctx context.Context) {
	wait := s.PortRevokeWait
	if wait == 0 {
		wait = sandboxhost.RevokeWithin
	}
	_ = sleepCtx(ctx, wait)
}

// exposeCreatePorts writes a create's exposed set under the id about to be
// created, before the sandbox starts, so its first read already carries it.
func (s *Service) exposeCreatePorts(ctx context.Context, ws, sandboxID string, ports []int) error {
	for _, port := range ports {
		if _, _, err := s.ExposedPorts.ExposeSandboxPort(ctx, ws, sandboxID, port, MaxExposedPorts); err != nil {
			return store.MapError(err)
		}
	}
	return nil
}

// withExposedPorts adds the sandbox's exposed set to a detail read, as Render
// adds `exposedPorts` to its sandboxDetailResponse "when the workspace can use
// sandbox ingress"; a deployment that serves no sandbox URL leaves it out.
func (s *Service) withExposedPorts(ctx context.Context, box Sandbox) (Sandbox, error) {
	if !s.portsOffered() || box.Workspace == "" {
		return box, nil
	}
	ports, err := s.exposedSet(ctx, box.Workspace, box)
	if err != nil {
		return Sandbox{}, err
	}
	views := s.portViews(box.ID, ports)
	box.ExposedPorts = &views
	return box, nil
}

// dropExposedPorts empties an ended sandbox's set. A failure only leaves rows
// the edge never serves (the sandbox no longer runs), so it fails nothing.
func (s *Service) dropExposedPorts(ctx context.Context, ws, sandboxID string) {
	if s.ExposedPorts == nil {
		return
	}
	dropCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), recordWriteTimeout)
	defer cancel()
	if err := s.ExposedPorts.DropSandboxExposedPorts(dropCtx, ws, sandboxID); err != nil {
		log.Printf("sandbox: drop exposed ports of ended %s: %v", sandboxID, err)
	}
}
