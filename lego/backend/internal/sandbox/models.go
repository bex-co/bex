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

// Package sandbox is the bex-api feature for hosted agent sandboxes (pillar 5,
// re-opened ADR042/w3/m32). It owns an in-package OpenSandbox lifecycle client
// (the operator's runtime/opensandbox client is unimportable — Go internal +
// the operator→types←backend arrow), an authorized service that stamps caller
// ownership and per-workspace scoping, and the REST/GraphQL/MCP adapters that
// make `render ea sandbox create/exec/list/stop` work unmodified
// (docs/render-artifacts/ea-sandbox.md). Env-gated by BEX_OPENSANDBOX_URL —
// unset means the verbs 503 and no OpenSandbox client is constructed, so the
// binary is byte-identical to before this feature.
package sandbox

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// Plan is the Render-compatible sandbox compute size (SandboxPlan in the CLI's
// OpenAPI client). Each plan fixes the sandbox container's CPU and memory limit
// (planResources); billing follows those resources through the weighted
// compute meter, so a plan needs no pricing entry of its own.
type Plan string

const (
	// Render's spec-named plans (CLI v2.35 help: `--plan 1c-2g|2c-4g|4c-8g|8c-16g`).
	Plan1C2G  Plan = "1c-2g"
	Plan2C4G  Plan = "2c-4g"
	Plan4C8G  Plan = "4c-8g"
	Plan8C16G Plan = "8c-16g"
	// Render's deprecated names, kept as accepted aliases. They size like the
	// Workflow plans of the same name: starter 0.5 CPU / 512 MB (no spec-named
	// equivalent), standard ≡ 1c-2g, pro ≡ 2c-4g.
	PlanStarter  Plan = "starter"
	PlanStandard Plan = "standard"
	PlanPro      Plan = "pro"

	// DefaultPlan is the plan of a sandbox created without one: Render's
	// default, 1 CPU and 2 GB (ADR104 § Groups, plans and limits). bex used
	// to default to the deprecated starter, half a CPU and 512 MB (w8/247).
	DefaultPlan = Plan1C2G
)

// planSize is the CPU and memory limit a plan gives the sandbox container.
type planSize struct {
	CPU    string
	Memory string
}

// planResources maps every accepted plan onto its compute size. The
// spec-named plans are exactly their names; the deprecated names keep the
// sizes Render documents for them.
var planResources = map[Plan]planSize{
	Plan1C2G:     {CPU: "1", Memory: "2Gi"},
	Plan2C4G:     {CPU: "2", Memory: "4Gi"},
	Plan4C8G:     {CPU: "4", Memory: "8Gi"},
	Plan8C16G:    {CPU: "8", Memory: "16Gi"},
	PlanStarter:  {CPU: "500m", Memory: "512Mi"},
	PlanStandard: {CPU: "1", Memory: "2Gi"},
	PlanPro:      {CPU: "2", Memory: "4Gi"},
}

// plansWithoutNode are Render's sandbox plans bex has no node for, with the
// size each needs (w41/001). Render added them after 2026-12-14 (the pinned
// OpenAPI of 2026-12-21, render.com/docs/sandboxes-limits). A user sandbox
// lands on the sandbox pool's cpx42, 8 vCPU / 16 GB, so a create naming one is
// refused by name instead of reading as a typo; they are accepted once a
// sandbox node can run them (w41/blocked/013).
var plansWithoutNode = map[Plan]string{
	"16c-32g":  "16 CPUs and 32 GB of memory",
	"32c-64g":  "32 CPUs and 64 GB of memory",
	"32c-128g": "32 CPUs and 128 GB of memory",
}

// planNames lists the accepted plans in Render's order (sandboxPlan enum):
// the current spec-named plans, then the deprecated aliases.
func planNames() []string {
	return []string{
		string(Plan1C2G), string(Plan2C4G), string(Plan4C8G), string(Plan8C16G),
		string(PlanStarter), string(PlanStandard), string(PlanPro),
	}
}

// PlanLimits returns the CPU and memory limit of a known plan.
func PlanLimits(p Plan) (cpu, memory string, ok bool) {
	size, ok := planResources[p]
	return size.CPU, size.Memory, ok
}

// planOfSize is the plan whose size is exactly cpu and memory, a spec-named
// plan before the deprecated alias of the same size; "" for a size no plan has.
func planOfSize(cpu, memory string) Plan {
	wantCPU, wantMemory := quantity(cpu), quantity(memory)
	for _, name := range planNames() {
		size := planResources[Plan(name)]
		if wantCPU.Cmp(quantity(size.CPU)) == 0 && wantMemory.Cmp(quantity(size.Memory)) == 0 {
			return Plan(name)
		}
	}
	return ""
}

// planByWeight maps each plan's meter weight (computeWeightMilli) to the plan
// planOfSize names for its size.
var planByWeight = func() map[int64]Plan {
	out := map[int64]Plan{}
	for _, name := range planNames() {
		size := planResources[Plan(name)]
		if w, err := computeWeightMilli(size.CPU, size.Memory); err == nil {
			if _, taken := out[w]; !taken {
				out[w] = Plan(name)
			}
		}
	}
	return out
}()

// PlanOfWeight is the plan whose size meters at weight. Until w6/m565 every
// agent sandbox was stamped starter whatever its size, and its recorded weight
// is what still says which plan it ran at.
func PlanOfWeight(weight int64) (Plan, bool) {
	plan, ok := planByWeight[weight]
	return plan, ok
}

// ValidPlan reports whether p is a known Render sandbox plan.
func ValidPlan(p Plan) bool {
	_, ok := planResources[p]
	return ok
}

// Status is the Render-compatible sandbox lifecycle status (SandboxStatus).
// bex maps its OpenSandbox states onto these: Pausing⇄suspending,
// Paused⇄suspended, Resuming⇄resuming, delete⇄terminated
// (docs/render-artifacts/ea-sandbox.md, w2/m278).
type Status string

const (
	StatusCreating   Status = "creating"
	StatusRunning    Status = "running"
	StatusSuspended  Status = "suspended"
	StatusResuming   Status = "resuming"
	StatusErrored    Status = "errored"
	StatusTerminated Status = "terminated"
	// StatusSuspending is a sandbox whose idle (or explicit) pause is
	// committing its root filesystem: OpenSandbox's Pausing phase.
	StatusSuspending Status = "suspending"
)

// Sandbox is the Render-compatible resource returned on the REST/GraphQL/MCP
// surfaces. Id is a bex typed id (sbx-<xid>); Owner is the resolved caller
// identity (ADR014 D7 ownership); Workspace scopes list/get to the tenant. The
// Render CLI's Sandbox model also carries region/timeout/networkPolicy/timestamps
// (docs/render-artifacts/ea-sandbox.md); bex fills what it knows and reflects the
// rest so `render ea sandbox` renders a faithful record.
type Sandbox struct {
	ID string `json:"id"`
	// Name is Render's optional, non-unique sandbox label (w5/m287); null
	// when the sandbox has none, as Render answers.
	Name   *string `json:"name"`
	Plan   Plan    `json:"plan"`
	Status Status  `json:"status"`
	Region string  `json:"region,omitempty"`
	// TimeoutSeconds is the effective lifetime in seconds; 0 means no timeout,
	// as on Render (w2/m263 D3=A). Legacy metadata without a bound reads as
	// 86400 (w5/m99); see timeoutFromMetadata.
	TimeoutSeconds int `json:"timeoutSeconds"`
	// IdleTimeoutSeconds is the inactivity window after which the sandbox
	// suspends; 0 disables idle suspension, as on Render (w2/m278). See
	// resolveIdleTimeout.
	IdleTimeoutSeconds int            `json:"idleTimeoutSeconds"`
	NetworkPolicy      *NetworkPolicy `json:"networkPolicy,omitempty"`
	Owner              string         `json:"owner"`
	Workspace          string         `json:"workspace,omitempty"`
	CreatedAt          *time.Time     `json:"createdAt,omitempty"`
	// TerminatedAt is when a terminated or errored sandbox ended (Render's
	// nullable terminatedAt, w3/m318); null while it lives, and for an errored
	// one OpenSandbox gives no time for.
	TerminatedAt *time.Time `json:"terminatedAt"`
	// Image is the template image the sandbox started from, or the sbb- id of
	// the imported image it started from (w2/m358) — informational, a bex
	// extension Render's schema does not have.
	Image string `json:"image,omitempty"`
	// SandboxGroupID is the group the sandbox belongs to (Render's
	// `sandboxGroupId`, w22/m311). Empty, so omitted, for an agent-session
	// sandbox, which has none, and when the deployment has no group store.
	SandboxGroupID string `json:"sandboxGroupId,omitempty"`
	// ExposedPorts are the sandbox's public ports and their URLs (w22/m939),
	// on a detail read only (create and get), as Render's
	// sandboxDetailResponse carries them and its list items do not. nil,
	// omitted, on a list and where no sandbox URL is served.
	ExposedPorts *[]ExposedPort `json:"exposedPorts,omitempty"`
	// agentSession is the agent session the sandbox is bound to: its
	// metadataAgentSession stamp while it lives, its record's AgentSessionID
	// once it ended; "" for a Render sandbox. Such a sandbox belongs to no
	// group, and a bex API key sees it only with the agents permissions
	// (agentSessionGate, w33/m974). It is not part of any wire shape.
	agentSession string
	// details are what the dashboard's sandbox drawer reads (w1/m658), on
	// GraphQL alone.
	details sandboxDetails
	// sharedFilesystems are the shared filesystems the sandbox mounts
	// (w6/m888), which REST answers (RESTSandbox). GraphQL and MCP neither
	// take nor answer them, as Render's MCP server has no sandbox tool and its
	// dashboard creates no mount (w6/m888/t010), so they are not part of this
	// type's own wire shape.
	sharedFilesystems []SandboxSharedFilesystem
}

// RESTSandbox is a sandbox as Render's REST API answers it: the sandbox and
// its shared filesystems, "Absent when there are none" (pinned CLI
// sandboxes_gen.go Sandbox.sharedFilesystems, omitempty).
type RESTSandbox struct {
	Sandbox
	SharedFilesystems []SandboxSharedFilesystem `json:"sharedFilesystems,omitempty"`
	// ConnectHost is Render's sandboxDetailResponse.connectHost: the host of
	// the URIs the connect endpoints return, which the SDKs' create warms with
	// GET https://<connectHost>/warmup (w2/m1159). A detail read (create and
	// get) answers it; a list item, like Render's, does not.
	ConnectHost string `json:"connectHost,omitempty"`
}

// restView is box's REST answer.
func restView(box Sandbox) RESTSandbox {
	return RESTSandbox{Sandbox: box, SharedFilesystems: box.sharedFilesystems}
}

// restDetailView is box's REST detail answer (create and get): restView plus
// the connect host.
func (s *Service) restDetailView(box Sandbox, r *http.Request) RESTSandbox {
	view := restView(box)
	if u, err := url.Parse(s.connectBaseURL(r)); err == nil {
		view.ConnectHost = u.Host
	}
	return view
}

// NetworkPolicy mirrors Render's per-sandbox outbound posture (w32/m283,
// ADR042 § Sandbox network policies): `allow-all` (Render's default) reaches
// any public destination on any protocol, `allow-list` reaches only the listed
// hostnames over HTTPS, and `deny-all` reaches nothing. Under every policy the
// platform floor stays denied (cluster, node, metadata, private ranges, other
// tenants); Cilium enforces it outside the gVisor guest.
//
// Render renamed the field to `type` and kept `default` as a deprecated alias
// that requests may send and responses always echo (Render CLI v2.29 sends
// `type`). Requests may carry either; normalizeNetworkPolicy folds them into
// Default, and MarshalJSON writes both.
type NetworkPolicy struct {
	Default NetworkPolicyDefault `json:"default,omitempty" jsonschema:"deprecated alias of type; send type"`
	Type    NetworkPolicyDefault `json:"type,omitempty" jsonschema:"allow-all (any public destination), deny-all (no outbound traffic) or allow-list (only HTTPS to the hosts in rules)"`
	// Rules are the allow-list destinations: required for allow-list and
	// refused for any other policy, as on Render.
	Rules []NetworkPolicyRule `json:"rules,omitempty" jsonschema:"the hosts an allow-list reaches: 1 to 100, each once. Required with allow-list and refused with any other type"`
}

// NetworkPolicyRule is one Render allow-list destination. Protocol is always
// `https` (Render accepts no other value and defaults to it).
type NetworkPolicyRule struct {
	Domain   string `json:"domain" jsonschema:"a public hostname in lower case, at most 253 characters, matched exactly; *.example.com matches one level of subdomains and not example.com"`
	Protocol string `json:"protocol,omitempty" jsonschema:"https, the default and the only one"`
}

// MarshalJSON writes Render's response shape: `type`, its `default` alias and,
// for an allow-list, its rules.
func (p NetworkPolicy) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Type    NetworkPolicyDefault `json:"type"`
		Default NetworkPolicyDefault `json:"default"`
		Rules   []NetworkPolicyRule  `json:"rules,omitempty"`
	}{p.Default, p.Default, p.Rules})
}

// NetworkPolicyProtocolHTTPS is the only allow-list rule protocol Render accepts.
const NetworkPolicyProtocolHTTPS = "https"

// NetworkPolicyDefault is Render's exact sandboxNetworkPolicy.type enum.
type NetworkPolicyDefault string

const (
	NetworkPolicyAllowAll  NetworkPolicyDefault = "allow-all"
	NetworkPolicyDenyAll   NetworkPolicyDefault = "deny-all"
	NetworkPolicyAllowList NetworkPolicyDefault = "allow-list"
)

// SandboxEnvelope wraps a Sandbox for the Render CLI's list surface, which reads
// a cursor-paginated array of `{ sandbox, cursor }` items, not a bare array
// (docs/render-artifacts/ea-sandbox.md — `ea sandbox list`).
type SandboxEnvelope struct {
	Sandbox RESTSandbox `json:"sandbox"`
	Cursor  string      `json:"cursor"`
}

// mapOpenSandboxStatus maps an OpenSandbox lifecycle state string onto the
// Render-compatible Status vocabulary. Unknown states report errored rather
// than inventing a healthy status.
func mapOpenSandboxStatus(s string) Status {
	status, _ := openSandboxStatus(s)
	return status
}

// openSandboxStatus is mapOpenSandboxStatus plus whether bex knows the state
// at all. A view reports an unknown state as errored, but the agent-session
// Completer must not read one as a dead sandbox and delete it: it waits for
// a state it knows.
func openSandboxStatus(s string) (Status, bool) {
	switch s {
	case "Running", "running", "Ready", "ready":
		return StatusRunning, true
	case "Creating", "creating", "Pending", "pending", "Allocated", "allocated":
		return StatusCreating, true
	case "Pausing", "pausing", "Suspending", "suspending":
		return StatusSuspending, true
	case "Paused", "paused", "Stopped", "stopped", "Suspended", "suspended":
		return StatusSuspended, true
	case "Resuming", "resuming":
		return StatusResuming, true
	case "Terminated", "terminated", "Deleted", "deleted":
		return StatusTerminated, true
	case "Failed", "failed", "Error", "error", "Errored", "errored":
		return StatusErrored, true
	default:
		return StatusErrored, false
	}
}

// renderListStatuses is Render's list-sandboxes `status` enum.
var renderListStatuses = []string{
	string(StatusCreating), string(StatusRunning), string(StatusSuspending), string(StatusSuspended),
	string(StatusResuming), string(StatusErrored), string(StatusTerminated),
}

// parseStatusFilter checks Render's list `status` filter values (REST splits
// its comma/repeated form with core.QueryList). Empty means Render's default —
// every status except terminated. An unknown status is refused by name, never
// dropped, so a filter is never silently widened (w2/m263); an empty one too.
func parseStatusFilter(values []string) (map[Status]bool, error) {
	if err := CheckSandboxStatuses(values); err != nil {
		return nil, err
	}
	want := make(map[Status]bool, len(values))
	for _, status := range values {
		want[Status(status)] = true
	}
	return want, nil
}

// CheckSandboxStatuses, CheckSnapshotStatuses and CheckBuildStatuses refuse
// the first value outside the sandbox, snapshot or build list's statuses in
// Render's sentence, `invalid status "<v>"` (read live 2026-12-24, w6/378).
// The Service verbs run them, and REST's gate runs them first, because
// Render judges a status before a limit and a cursor. The sandbox list keeps
// the code a sandbox client of GraphQL and MCP keys on, which REST drops, as
// Render's refusal there carries none; the snapshot and build lists' is
// Render's invalid_status.
func CheckSandboxStatuses(statuses []string) error {
	return checkStatuses(statuses, renderListStatuses, "SANDBOX_STATUS_INVALID")
}

func CheckSnapshotStatuses(statuses []string) error {
	return checkStatuses(statuses, snapshotStatuses, CodeInvalidSnapshotStatus)
}

func CheckBuildStatuses(statuses []string) error {
	return checkStatuses(statuses, buildStatuses, CodeInvalidBuildStatus)
}

// checkStatuses names the refused value only when it is made of an id's
// characters (core.IDCharacters, ADR006 § A refusal names the field), and
// its params the statuses the list takes.
func checkStatuses(statuses, vocabulary []string, code string) error {
	for _, status := range statuses {
		if slices.Contains(vocabulary, status) {
			continue
		}
		message := "invalid status"
		if core.IDCharacters.MatchString(status) {
			message = fmt.Sprintf("invalid status %q", status)
		}
		return core.NewBadRequestError(code, message, map[string]any{"field": "status", "supported": vocabulary})
	}
	return nil
}

// filterStatuses keeps the sandboxes whose status is wanted, or every
// non-terminated one when no status was named.
func filterStatuses(in []Sandbox, want map[Status]bool) []Sandbox {
	return core.Filter(in, func(sb Sandbox) bool {
		if len(want) == 0 {
			return sb.Status != StatusTerminated
		}
		return want[sb.Status]
	})
}
