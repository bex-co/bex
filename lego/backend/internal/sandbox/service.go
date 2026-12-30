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
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/sessionegress"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
	"golang.org/x/sync/errgroup"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/apimachinery/pkg/util/validation"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	metadataOwner = "bex.co/owner"
	// metadataWorkspace aliases the agent-session service's LabelWorkspace:
	// the same OpenSandbox create-metadata key, so the two stamps can never
	// drift apart.
	metadataWorkspace     = agentsession.LabelWorkspace
	metadataNetworkPolicy = "bex.co/network-policy"
	// metadataEgress is the label the platform egress policies select a Render
	// sandbox by (w32/m283). It is separate from metadataNetworkPolicy because
	// sandboxes created before it, and agent sessions, also report deny-all but
	// must stay off these policies (they keep the legacy allowlist or their
	// session policy); enforcedPolicyStamp relies on that difference.
	metadataEgress        = sessionegress.EgressLabel
	metadataPlan          = "bex.co/plan"
	metadataTimeout       = "bex.co/timeout-seconds"
	metadataComputeWeight = "bex.co/compute-weight-milli"
	// metadataMemoryMiB is the allocated memory the memory meter bills;
	// a sandbox created before it was stamped falls back to its plan (memoryMiBOf).
	metadataMemoryMiB = "bex.co/memory-mib"
	metadataTemplate  = "bex.co/template"
	// metadataRegime and metadataSandboxRegime alias the canonical regime keys
	// in lego/types (v1alpha1), which bex-api's NamespaceReconciler stamps and
	// the operator also reads.
	metadataRegime        = appv1alpha1.LabelRegime
	metadataSandboxRegime = appv1alpha1.RegimeSandbox
	// metadataPublicID carries the tenant-facing bex id (`sbx-<xid>`) of a
	// sandbox the EA verbs minted. OpenSandbox mints its own opaque substrate id
	// and accepts no client-supplied one, so the public identity rides the
	// metadata bex already stamps (persisted by the server as a pod label) —
	// which keeps OpenSandbox the single source of truth with no bex-side
	// mapping table to drift (ADR042 D4). Absent ⇒ a legacy (pre-w9/m94) or
	// agent-session sandbox, whose canonical id stays the substrate id.
	metadataPublicID     = appv1alpha1.LabelSandboxID
	metadataSandboxGroup = sessionegress.SandboxGroupLabel
	metadataAgentSession = agentsession.LabelSession
	// metadataHTTPS says whether an allow-all group sandbox's TCP 443 reaches
	// the credential broker (sandboxHTTPS).
	metadataHTTPS = appv1alpha1.LabelSandboxHTTPS
	// metadataSourceImage carries the immutable origin identifier when a
	// sandbox starts from an imported image (`sbb-…`) or a snapshot (`snp-…`),
	// so suspend/resume commits (`snap-gen<N>`) overwriting raw.Image.URI never
	// hide its display image or leak internal registry DNS (w33/m1059).
	metadataSourceImage = "bex.co/source-image"
	// metadataSourceBuild carries the immutable imported build id (`sbb-…`) a
	// sandbox descends from — either directly or through a restored snapshot —
	// so post-resume snapshot capture and delete-sandbox-build 409 image_in_use
	// preserve lineage across suspend/resume (w33/m1059).
	metadataSourceBuild = "bex.co/source-build-id"
)

// KeyProvider mints/looks up a workspace's OpenSandbox tenant key (OSEP-0014):
// the value bex-api sends as OPEN-SANDBOX-API-KEY so the server scopes lifecycle
// ops to that workspace's `<ws>-sandbox` namespace (ADR042 D4, m32 t006).
// Implemented by the bex-api key store; nil => no key (dev/single-tenant), in
// which case the server must run single-tenant.
type KeyProvider interface {
	WorkspaceKey(ctx context.Context, workspaceID string) (string, error)
	// PurgeKeyLookup's never-minting read is also the by-id verbs' routing
	// probe (w4/m172). Required, so a provider cannot drop by-id routing by
	// lacking it (w5/m115).
	PurgeKeyLookup
}

// Template fixes a sandbox's image, entrypoint, and resource limits at
// registration time — bex's Create is template-based (ADR014 D2), never an
// arbitrary caller image. The OpenSandbox server requires an entrypoint when an
// image is given and resource limits when no pool is referenced (validated live).
type Template struct {
	Image      string
	Entrypoint []string
	CPU        string
	Memory     string
	// EphemeralStorage caps the sandbox's writable layer; "" keeps the
	// namespace LimitRange's default.
	EphemeralStorage string
	// Env is the template's own environment, under the caller's create env
	// (a caller's variable of the same name wins).
	Env map[string]string
	// SessionOnly marks a template only an agent session's sandbox runs: its
	// entrypoint needs the session env (model-proxy URL, session id,
	// placeholder key) that a public create cannot set, since every BEX_* name
	// is reserved, so the public create treats it as unknown (w7/063).
	SessionOnly bool
}

// limits is the CPU and memory limit t gives its sandbox: its own, else half a
// CPU and 512Mi.
func (t Template) limits() (cpu, memory string) {
	return cmp.Or(t.CPU, "500m"), cmp.Or(t.Memory, "512Mi")
}

// SessionEgress is the network-mechanism seam used by the agent-session
// lifecycle (ADR047 D5). Implementations must install setup policy before Pod
// creation, make the setup→agent transition one-way, and leave the structural
// sandbox default-deny in place during cleanup.
type SessionEgress interface {
	PrepareSetup(ctx context.Context, namespace, sessionID, modelEndpoint string, egress sessionegress.Egress) error
	PrepareBuild(ctx context.Context, namespace, buildID string, egress sessionegress.Egress) error
	TransitionToAgent(ctx context.Context, namespace, sessionID, modelEndpoint string, egress sessionegress.Egress) error
	Delete(ctx context.Context, namespace, sessionID string) error
}

// SandboxEgress is the network-mechanism seam for a Render allow-list sandbox
// (sessionegress.SandboxManager): Apply runs before the sandbox exists (a
// sandbox in a group also has its 443 handed to the credential broker), Rules
// reads the list back for reads, Delete runs after terminate.
type SandboxEgress interface {
	Apply(ctx context.Context, namespace, sandboxID, groupID string, domains []string) error
	Rules(ctx context.Context, namespace, sandboxID string) ([]string, error)
	Delete(ctx context.Context, namespace, sandboxID string) error
}

// Service is the authorized sandbox feature. It is stateless: the per-workspace
// tenant key scopes OpenSandbox's own list to the workspace, so OpenSandbox is
// the source of truth and bex keeps no sandbox table (ADR042 D4). Client nil =>
// every verb returns ErrSandboxesUnavailable (BEX_OPENSANDBOX_URL unset).
type Service struct {
	*core.Base
	// ShellTicketSecret and ShellWSURL mint the sandbox drawer's Shell
	// ticket and name the gateway's WebSocket (w8-routine/m991), as for a
	// service's Shell (BEX_SHELL_TICKET_SECRET, BEX_SHELL_WS_URL). Unset,
	// createSandboxShellSession answers the shell unavailable.
	ShellTicketSecret []byte
	ShellWSURL        string
	Client            *Client
	Keys              KeyProvider
	Templates         map[string]Template
	DefaultPlan       Plan
	// DefaultTemplate is used when a create names no template — the Render CLI's
	// `ea sandbox create` sends only a plan (no template flag exists), so an empty
	// template must resolve to a registered default rather than 400 (w3/m32 t009).
	DefaultTemplate string
	// Exec wires `render ea sandbox exec` (w3/m33); nil => the exec verb 503s.
	Exec *ExecConfig
	// Meter records durable lifecycle observations. nil keeps the pre-metering
	// path byte-identical for store-off deployments.
	Meter *Meter
	// SessionEgress is required only for agent-session lifecycle mechanics.
	// Ordinary Render
	// sandboxes retain the m35 compatibility policy when it is nil.
	SessionEgress SessionEgress
	// Region is the public Render region sandboxes run in (BEX_REGION through
	// resourcemeta.RenderRegion), which every sandbox and group reads (region).
	Region string
	// SandboxEgress installs a Render allow-list sandbox's per-sandbox policy
	// (w32/m283). allow-all and deny-all need none (static platform policies
	// select them by label). nil refuses allow-list creates by name.
	SandboxEgress SandboxEgress
	// Pods reads a create's pod in the workspace's sandbox namespace while
	// the create waits, so a pod-ready timeout names its cause (ADR047 §
	// w10/m497): bex-tenant-sandbox-api's pods get/list there, and the
	// namespace's ResourceQuotas. nil names every timeout's cause unknown.
	Pods client.Reader
	// ExposedPorts is the exposed set the sandbox-ports edge serves (w22/m937)
	// and the ports verbs write (w22/m939); nil exposes nothing.
	ExposedPorts ExposedPortStore
	// PortsDomain is the domain a sandbox port's host is a label of
	// (BEX_SANDBOX_PORTS_DOMAIN, else BEX_BASE_DOMAIN), set where the
	// sandbox-ports edge can resolve hosts. Empty serves no ports verb, as
	// Render answers a workspace that "can't use sandbox ingress".
	PortsDomain string
	// PortRevokeWait is how long a hide of a running sandbox's port waits for
	// the edge to stop serving it; zero waits sandboxhost.RevokeWithin.
	PortRevokeWait time.Duration
	// RateLimits holds Render's per-user, per-operation rate limits
	// (w22/m443). nil limits nothing, as BEX_RATE_LIMIT=0 asks.
	RateLimits *RateLimits
	// Metrics reports /v1/sandboxes lifecycle outcomes (w5/m95). nil is a
	// working no-op, so a Service built without a registry needs no guard.
	Metrics *Metrics
	// Activity records exec and file activity for idle suspension (w2/m278).
	// nil (store off) disables idle suspension; wake-on-exec still works.
	Activity ActivityStore
	// AgentSessions reads the session a sandbox is bound to, which decides
	// whether people may use that sandbox (requireAgentSessionAccess); nil
	// (store off) has no agent sessions.
	AgentSessions AgentSessionStore
	// Names holds Render sandbox names (w5/m287); nil (store off) refuses a
	// named create and lists every sandbox unnamed.
	Names NameStore
	// Executions holds Render's execution history (w32/m298); nil serves none.
	Executions ExecutionStore
	// Records keeps each sandbox's record past its end (w3/m318); nil (store
	// off) keeps none, and an ended sandbox is not found.
	Records RecordStore
	// Lifecycle keeps each sandbox's lifecycle events, the timeline Render's
	// drawer reads (w1/m658); nil records none, and the timeline reads only
	// what the sandbox's record says (its creation and its end).
	Lifecycle LifecycleStore
	// BilledUsage reads what the bill charges one sandbox, the drawer's Cost
	// (w1/m759); nil (store off) answers no cost.
	BilledUsage BilledUsageStore
	// Groups holds Render's sandbox groups and each sandbox's group (w22/m311);
	// nil (store off) serves no group route, refuses a create that names a group
	// and enforces no concurrency limit.
	Groups GroupStore
	// MaxGroups caps a workspace's groups (Render: 10; 0 = uncapped), past which a
	// group create answers 400 sandbox_group_limit_reached.
	MaxGroups int
	// Environments is the resource-create environment resolver every other kind
	// places through (environments.NewCreateResolver; w22/m412): a group created
	// with an environmentId is validated there, so another workspace's
	// environment is not found and a protected one needs an Admin (w3/m281). nil
	// refuses a create that names an environment.
	Environments core.EnvironmentResolver
	// Protection resolves whether a group's environment is protected so deleting
	// a group placed in a protected environment requires a workspace Admin
	// (PROTECTED_ENVIRONMENT_ADMIN_REQUIRED), matching CreateGroup and
	// SetGroupEnvironment (w34-routine/082).
	Protection core.EnvironmentProtectionStore
	// PlaceGroup is the environment-resources verb behind POST (add) and
	// DELETE /environments/{id}/resources, which Render's CLI and SDK move a
	// group with (environments.Service.ChangeResources, w22/m603). The group's
	// GraphQL and MCP moves go through it too, so the three surfaces answer
	// alike. nil refuses a move.
	PlaceGroup func(ctx context.Context, environmentID, groupID string, add bool) error
	// Images imports Render's sandbox images and resolves a create's buildId or
	// buildName (w2/m358); nil answers the image routes 503.
	Images *Images
	// Snapshots keeps Render's sandbox snapshots and resolves a create's
	// snapshotId or snapshotName (w32/m285); nil answers the snapshot routes
	// 503. It needs Images, whose registry holds the snapshots too.
	Snapshots *Snapshots
	// SharedFilesystems holds Render's shared filesystems (w6/m888); nil
	// (store off) answers their routes 503.
	SharedFilesystems SharedFilesystemStore
	// SharedFilesystemAgent makes a shared filesystem's directory and quota on
	// the store before a pod that mounts it starts (BEX_SFS_AGENT_URL,
	// w6/m888 t004). nil refuses a create that mounts one with 503
	// SHARED_FILESYSTEMS_UNAVAILABLE; the shared-filesystem routes need none.
	SharedFilesystemAgent *SharedFilesystemAgent
	// Credentials holds sandbox group credential metadata & version history
	// (w2/m532, ADR122); CredentialVault holds their write-only secret values
	// in OpenBao. Either nil answers the credential routes 503.
	Credentials     CredentialStore
	CredentialVault *CredentialVault
	// Broker sets Render's TLS variables in every /v1/sandboxes Pod and the file
	// they name: public roots, and the Sandbox Broker CA in allow-all and
	// allow-list Pods (w2/m535, ADR122 D6). With nil or an empty ProxyURL no Pod
	// gets that CA.
	Broker *BrokerConfig
	// MaxGroupConcurrency is the ceiling and default of a group's concurrencyLimit
	// (Render: 10,000; 0 = no ceiling). A higher requested value is capped to it,
	// and the workspace's plan caps it below that (groupCap: Render's 100 per
	// group on Hobby, 5,000 on Pro).
	MaxGroupConcurrency int
	// MaxActive is a platform ceiling on the active sandboxes of one workspace
	// across all its groups (0 = none, as on Render, whose plan number caps
	// each group and not the workspace: w22/039). Past it a create or resume
	// answers 429 SANDBOX_WORKSPACE_CONCURRENCY_LIMIT.
	MaxActive int
	// Storage reads a workspace's retained image bytes for the storage cap, and
	// MaxStorageBytes is that cap (bex's own bound, ADR104 D11; 0 = uncapped):
	// past it a suspend is refused with 429 SANDBOX_STORAGE_LIMIT, because it
	// would commit one more image. The image's size is unknown until it exists,
	// so a workspace can pass the cap by one image.
	Storage         StorageUsage
	MaxStorageBytes int64
	// UserIDs shows an execution or lifecycle event's caller as its public id.
	UserIDs core.UserIDLookup
	Emails  core.EmailLookup
	// pendingCreates, when set, counts the creates still running after their
	// answer (finishCreate), so a test can wait for them; nil counts nothing.
	pendingCreates *sync.WaitGroup
	// ResumePoll and ActivityHeartbeat override the wake-on-exec poll interval
	// and the open-stream activity heartbeat; zero uses the defaults.
	ResumePoll        time.Duration
	ActivityHeartbeat time.Duration
	// portWakes spaces the resumes URL requests start (wakeForPort); nil until
	// the first, so a Service stays copyable.
	portWakes *core.TTLCache[bool]
}

// CreateRequest is the caller's create input. OwnerID binds the workspace (as
// every create does); Template selects a registered image (empty ⇒ the default,
// since the Render CLI sends no template); Plan/TimeoutSeconds/NetworkPolicy
// are Render CLI create fields echoed back on the resource, and Region is a
// label-safe compatibility value the sandbox does not read back (region). A named Plan sizes
// the sandbox (planResources); an omitted one keeps the template's own size.
// TimeoutSeconds nil is an omitted timeout (see resolveTimeout), and
// IdleTimeoutSeconds nil an omitted idle timeout (see resolveIdleTimeout).
type CreateRequest struct {
	OwnerID            string
	Template           string
	Plan               Plan
	Region             string
	TimeoutSeconds     *int
	IdleTimeoutSeconds *int
	NetworkPolicy      *NetworkPolicy
	// Name is Render's sandbox name; empty means none.
	Name string
	// Env is Render's create-time `env`: injected into the sandbox, never
	// returned by a read.
	Env map[string]string
	// invalid is an argument the caller's surface could not read (an Env that
	// does not decode, a blank sentSource name). Create refuses with it after
	// authorizing, so a caller with no access never reads it and the create
	// metrics count both refusals.
	invalid error
	// SandboxGroupID is the group to create in (Render's `sandboxGroupId`); empty
	// means the workspace's default group.
	SandboxGroupID string
	// BuildID or BuildName starts the sandbox from an image imported into its
	// group (Render's `--image`, w2/m358); both empty means the template image.
	BuildID   string
	BuildName string
	// SnapshotID or SnapshotName starts the sandbox from a snapshot of its
	// group (Render's `--snapshot-id` and `--from`, w32/m285). The sandbox
	// then inherits the snapshot's source's plan, network policy and timeouts
	// wherever the request leaves them out.
	SnapshotID   string
	SnapshotName string
	// ExposedPorts is Render's `exposedPorts` (CLI `--expose-ports`): the
	// ports to serve at public URLs from the start (w22/m939).
	ExposedPorts []PortRequest
	// SharedFilesystems is Render's `--shared-filesystem` (w6/m888 t004): at
	// most one shared filesystem to mount, by name, created when the
	// workspace has none by it. A create from a snapshot mounts only these,
	// never its source's.
	SharedFilesystems []SandboxSharedFilesystem
}

// sentSource is the group a GraphQL or MCP create named and the image or
// snapshot it starts from, nil where it left one out. REST's request gate
// refuses a blank one itself.
type sentSource struct {
	SandboxGroupID, BuildID, BuildName, SnapshotID, SnapshotName *string
}

// request is the create the source belongs to. A blank name is refused once
// the caller is authorized: read as left out, it started a base sandbox, or
// one in the default group with that group's credentials (w34-routine/619).
func (in sentSource) request() CreateRequest {
	var req CreateRequest
	for _, arg := range []struct {
		sent, into           *string
		code, field, refusal string
	}{
		{in.SandboxGroupID, &req.SandboxGroupID, CodeInvalidSandboxGroupID, "sandboxGroupId", "sandboxGroupId must name the group to create the sandbox in; leave it out to use the workspace's default group"},
		{in.BuildID, &req.BuildID, CodeSandboxImageInvalid, "buildId", "buildId must name the image to start from; leave it out to start from the template's"},
		{in.BuildName, &req.BuildName, CodeSandboxImageInvalid, "buildName", "buildName must name the image to start from; leave it out to start from the template's"},
		{in.SnapshotID, &req.SnapshotID, CodeInvalidSnapshotID, "snapshotId", "snapshotId must name the snapshot to start from; leave it out to start from an image"},
		{in.SnapshotName, &req.SnapshotName, CodeInvalidSnapshotName, "snapshotName", "snapshotName must name the snapshot to start from; leave it out to start from an image"},
	} {
		if arg.sent != nil {
			*arg.into = *arg.sent
			req.invalid = cmp.Or(req.invalid, core.CodedBlankArgument(arg.sent, arg.code, arg.field, arg.refusal))
		}
	}
	return req
}

func (s *Service) enabled() bool { return s.Client != nil }

// workspaceKey resolves the caller's workspace tenant key. Empty when no key
// provider is wired (single-tenant OpenSandbox). It keys off the RESOLVED
// workspace (s.Tenant — the caller's default when they named none, or the named
// one after the membership check), never the raw named value: a create with no
// ownerId must mint the key for the caller's own workspace, not an empty one.
func (s *Service) workspaceKey(ctx context.Context) (string, error) {
	if s.Keys == nil {
		return "", nil
	}
	ws, ok := s.Tenant(ctx)
	if !ok {
		// Multi-tenant OpenSandbox but the caller resolves to no workspace (store
		// off, or an unbound machine key): there is no `<ws>-sandbox` to scope to.
		return "", fmt.Errorf("%w: no workspace resolved for the sandbox tenant key", core.ErrForbidden)
	}
	return s.Keys.WorkspaceKey(ctx, ws)
}

// normalizeNetworkPolicy resolves a create's network policy in Render's
// semantics: omitted means allow-all; `type` and its deprecated `default`
// alias must agree; allow-list requires rules and every other policy refuses
// them. Allow-list domains are validated and canonicalized (sorted, protocol
// `https`).
func normalizeNetworkPolicy(policy *NetworkPolicy) (*NetworkPolicy, error) {
	if policy == nil {
		return &NetworkPolicy{Default: NetworkPolicyAllowAll}, nil
	}
	if policy.Type != "" && policy.Default != "" && policy.Type != policy.Default {
		return nil, core.NewBadRequestError(
			sessionegress.CodeSandboxPolicyInvalid,
			"sandbox networkPolicy.type and its alias networkPolicy.default disagree; send one of them",
			map[string]any{"field": "networkPolicy.type"},
		)
	}
	kind := policy.Default
	if policy.Type != "" {
		kind = policy.Type
	}
	if kind == "" {
		// Render: "Either `type` or `default` is required when `networkPolicy`
		// is provided."
		return nil, core.NewBadRequestError(sessionegress.CodeSandboxPolicyInvalid,
			"sandbox networkPolicy needs a type: "+strings.Join(supportedNetworkPolicies, ", "),
			map[string]any{"field": "networkPolicy.type", "supported": supportedNetworkPolicies})
	}
	switch kind {
	case NetworkPolicyAllowAll, NetworkPolicyDenyAll:
		if policy.Rules != nil {
			return nil, core.NewBadRequestError(sessionegress.CodeSandboxPolicyInvalid,
				fmt.Sprintf("sandbox networkPolicy.rules are only accepted with %q", NetworkPolicyAllowList),
				map[string]any{"field": "networkPolicy.rules"})
		}
		return &NetworkPolicy{Default: kind}, nil
	case NetworkPolicyAllowList:
		domains := make([]string, 0, len(policy.Rules))
		for i, rule := range policy.Rules {
			if rule.Protocol != "" && rule.Protocol != NetworkPolicyProtocolHTTPS {
				return nil, core.NewBadRequestError(sessionegress.CodeSandboxPolicyInvalid,
					fmt.Sprintf("sandbox networkPolicy.rules[%d].protocol is unsupported; only %q is accepted", i, NetworkPolicyProtocolHTTPS),
					map[string]any{"field": "networkPolicy.rules", "reason": "protocol", "index": i})
			}
			domains = append(domains, rule.Domain)
		}
		canonical, err := sessionegress.SandboxAllowList(domains)
		if err != nil {
			return nil, err
		}
		return &NetworkPolicy{Default: NetworkPolicyAllowList, Rules: policyRules(canonical)}, nil
	}
	return nil, core.NewBadRequestError(sessionegress.CodeSandboxPolicyInvalid,
		"sandbox networkPolicy.type must be one of "+strings.Join(supportedNetworkPolicies, ", "),
		map[string]any{"field": "networkPolicy.type", "supported": supportedNetworkPolicies})
}

// egressCleanupTimeout bounds a best-effort policy removal that outlives its
// request, so a hung API server cannot stall a create or terminate response.
const egressCleanupTimeout = 10 * time.Second

var supportedNetworkPolicies = []string{string(NetworkPolicyAllowAll), string(NetworkPolicyDenyAll), string(NetworkPolicyAllowList)}

func policyRules(domains []string) []NetworkPolicyRule {
	rules := make([]NetworkPolicyRule, 0, len(domains))
	for _, domain := range domains {
		rules = append(rules, NetworkPolicyRule{Domain: domain, Protocol: NetworkPolicyProtocolHTTPS})
	}
	return rules
}

func ruleDomains(rules []NetworkPolicyRule) []string {
	domains := make([]string, 0, len(rules))
	for _, rule := range rules {
		domains = append(domains, rule.Domain)
	}
	return domains
}

// CodeSandboxEnvInvalid refuses a create-time `env` bex cannot inject.
const CodeSandboxEnvInvalid = "SANDBOX_ENV_INVALID"

// Render's sandbox env limits (render.com/docs/sandboxes-limits, checked
// 2026-11-09): "100 variables, with a combined size of 256 KB across names
// and values".
const (
	maxSandboxEnvVars  = 100
	maxSandboxEnvBytes = 256 * 1024
)

// validateSandboxEnv applies Render's limits and a service's env rules. Render
// reserves no name, and neither does bex: OpenSandbox's server and the
// sandbox's start leave every name the caller sets alone (w22/m1088, ADR042 §
// Sandbox environment variables). A refusal names the variable, never its
// value: values are often secrets.
func validateSandboxEnv(env map[string]string) error {
	if len(env) > maxSandboxEnvVars {
		return core.NewBadRequestError(CodeSandboxEnvInvalid,
			fmt.Sprintf("a sandbox takes at most %d environment variables, got %d", maxSandboxEnvVars, len(env)),
			map[string]any{"field": "env", "max": maxSandboxEnvVars})
	}
	size := 0
	// Sorted so a refusal is the same for the same input.
	for _, name := range slices.Sorted(maps.Keys(env)) {
		// A service's env rules: a Secret-key name, and a value a process
		// environment can carry.
		if err := core.CheckEnvKey(name); err != nil {
			return err
		}
		value := env[name]
		if !core.ValidEnvValue(value) {
			return core.NewBadRequestError(CodeSandboxEnvInvalid, core.EnvValueSentence(name), map[string]any{"field": "env", "name": name})
		}
		if len(name)+len("=")+len(value)+len("\x00") > core.MaxEnvEntryBytes {
			return core.NewBadRequestError(CodeSandboxEnvInvalid,
				fmt.Sprintf("environment variable %q is too large: a process cannot start with a NAME=value entry over %d bytes", name, core.MaxEnvEntryBytes-1),
				map[string]any{"field": "env", "name": name, "maxBytes": core.MaxEnvEntryBytes - 1})
		}
		size += len(name) + len(value)
	}
	if size > maxSandboxEnvBytes {
		return core.NewBadRequestError(CodeSandboxEnvInvalid,
			fmt.Sprintf("sandbox environment variables total %d bytes; the limit is %d across names and values", size, maxSandboxEnvBytes),
			map[string]any{"field": "env", "maxBytes": maxSandboxEnvBytes})
	}
	return nil
}

// shellOptionsEnv is the variable a shell takes its options from as it starts.
const shellOptionsEnv = "SHELLOPTS"

// authorizeEnv decides whether the caller may set the variables a create
// names. bex starts a sandbox through its image's own shell, so whoever sets
// that shell's options has a say in what the image runs: it takes the class
// importing the image takes (ADR012 §7). Every other name is open to whoever
// may create the sandbox, and no name is refused to everybody, since Render
// reserves none (w22/m1088).
func (s *Service) authorizeEnv(ctx context.Context, env map[string]string) error {
	if _, named := env[shellOptionsEnv]; !named {
		return nil
	}
	if err := s.AuthorizeExportClass(ctx); err != nil {
		// Named, so a caller refused one variable does not read that it may
		// create no sandbox.
		return fmt.Errorf("setting %s in env: %w", shellOptionsEnv, err)
	}
	return nil
}

// Render's create-sandbox refusal codes (its pinned errorCode vocabulary).
const (
	CodeInvalidSandboxName    = "invalid_sandbox_name"
	CodeInvalidSandboxPlan    = "invalid_sandbox_plan"
	CodeInvalidTimeoutSeconds = "invalid_timeout_seconds"
	// CodeInvalidIdleTimeoutSeconds is in the pinned OpenAPI's errorCode
	// vocabulary since the round 11 re-pin (w7/m905), so REST carries it as
	// GraphQL and MCP have since w8/424.
	CodeInvalidIdleTimeoutSeconds = "invalid_idle_timeout_seconds"
)

// maxSandboxName is Render's name bound, in characters.
const maxSandboxName = 64

// validateSandboxName is Render's rule: at most 64 characters and never an
// `sbx-` id, so the id stays the unambiguous handle.
func validateSandboxName(name string) error {
	if utf8.RuneCountInString(name) > maxSandboxName || strings.HasPrefix(name, ids.Sandbox.Prefix()+"-") {
		return InvalidSandboxNameError()
	}
	return nil
}

// InvalidSandboxNameError is the name refusal, shared with the REST gate,
// which refuses an over-long name before the Service sees it (w8/312).
func InvalidSandboxNameError() error {
	return core.NewBadRequestError(CodeInvalidSandboxName,
		fmt.Sprintf("sandbox name must be at most %d characters and must not start with %q", maxSandboxName, ids.Sandbox.Prefix()+"-"),
		map[string]any{"field": "name", "maxLength": maxSandboxName})
}

// invalidPlan is Render's invalid_sandbox_plan refusal: the message lists the
// accepted plans, and says why for a Render plan bex has no node for.
func invalidPlan(plan Plan) error {
	// An unknown plan is not repeated (ADR006, w22/m1214); one of Render's
	// plans bex has no node for is one of a closed set, and named.
	why := "unknown sandbox plan"
	if size, ok := plansWithoutNode[plan]; ok {
		why = fmt.Sprintf("sandbox plan %q is not available on bex yet: it needs %s, and bex has no sandbox node of that size", plan, size)
	}
	supported := planNames()
	return core.NewBadRequestError(CodeInvalidSandboxPlan,
		fmt.Sprintf("%s; use one of %s", why, strings.Join(supported, ", ")),
		map[string]any{"field": "plan", "supported": supported})
}

func validateRegion(region string) error {
	if region != "" && len(validation.IsValidLabelValue(region)) != 0 {
		return core.NewBadRequestError(
			"SANDBOX_REGION_INVALID",
			"sandbox region must be a Kubernetes label-safe value",
			map[string]any{"field": "region"},
		)
	}
	return nil
}

// ownerID is stable and Kubernetes-label-safe because OpenSandbox persists
// request metadata as labels. Normal identity ids round-trip unchanged; an
// unusual subject is represented by a non-reversible digest instead of being
// rejected or written into metadata in an invalid form.
func ownerID(ctx context.Context) string {
	id, _ := core.IdentityFrom(ctx)
	return ownerLabel(id.Subject)
}

// ownerLabel is a subject as a sandbox's owner label: the subject when it is a
// valid label value, else a stable hash of it; "local" for none.
func ownerLabel(subject string) string {
	if subject == "" {
		return "local"
	}
	if len(validation.IsValidLabelValue(subject)) == 0 {
		return subject
	}
	sum := sha256.Sum256([]byte(subject))
	return "subject-" + hex.EncodeToString(sum[:20])
}

func (s *Service) sandboxMetadata(ctx context.Context, workspace, template string, plan Plan, timeout int, policy *NetworkPolicy, weight, memoryMiB int64) map[string]string {
	metadata := map[string]string{
		metadataOwner:         s.actingOwner(ctx),
		metadataWorkspace:     workspace,
		metadataNetworkPolicy: string(policy.Default),
		metadataPlan:          string(plan),
		metadataTimeout:       timeoutMetadata(timeout),
		metadataTemplate:      template,
		metadataRegime:        metadataSandboxRegime,
		metadataComputeWeight: strconv.FormatInt(weight, 10),
		metadataMemoryMiB:     strconv.FormatInt(memoryMiB, 10),
	}
	return metadata
}

// sandboxNotFound is a lookup's answer for a sandbox it cannot find. Its kind,
// "sandbox", is what REST's reads answer in Render's sentence (w6/411).
func sandboxNotFound(id string) error {
	return core.NewResourceNotFoundError("sandbox", "SANDBOX_NOT_FOUND", "sandbox not found", idParams(ids.Sandbox, id))
}

// unknownTemplate refuses a template a create cannot start from by naming the
// ones it can, never repeating what the caller sent (ADR006, w22/m1214).
func (s *Service) unknownTemplate() error {
	var names []string
	for name, t := range s.Templates {
		if !t.SessionOnly {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return fmt.Errorf("%w: unknown template", core.ErrBadRequest)
	}
	slices.Sort(names)
	return fmt.Errorf("%w: unknown template; use one of %s", core.ErrBadRequest, strings.Join(names, ", "))
}

// idParams is a not-found refusal's params: the id looked up when it is a
// well-formed id of the kind looked up, and none otherwise, so a value pasted
// into an id argument never comes back in a REST body's params or a GraphQL
// error's extensions (ADR006, w22/m1214).
func idParams(kind ids.Kind, id string) map[string]any {
	if got, ok := ids.KindOf(id); ok && got == kind {
		return map[string]any{"id": id}
	}
	return nil
}

// CodeSandboxCapacityLimit is the stable machine code the capacity refusal
// carries; callers that record it as a session failure (or a client keying an
// upgrade CTA) match on this rather than the message.
const CodeSandboxCapacityLimit = "SANDBOX_CAPACITY_LIMIT"

// CapacityFailureReason is the sentence an async caller records on a session
// when a create is refused for capacity. It records CodeSandboxCapacityLimit
// beside it, and a client offering an upgrade action decides by that code,
// never by this wording (w5/m132).
const CapacityFailureReason = "sandbox capacity reached"

// sandboxCapacityError is the typed refusal for the server's pod-ready-timeout
// create failure (.pm/w3/011.md fix #1). bex-api cannot see the BatchSandbox
// controller's quota condition (server + controller are external), so it names
// only what it knows — the pod did not become ready within the platform's wait —
// with workspace sandbox capacity as the likely cause and the actionable remedy,
// instead of the opaque 500 the plain upstream error mapped to. 409 matches the
// codebase's capacity-limit precedent (AGENT_SESSION_LIVE_LIMIT, ENV_GROUP_LIMIT).
func sandboxCapacityError() error {
	return core.NewConflictError(CodeSandboxCapacityLimit,
		"the sandbox did not become ready within the platform's wait; the likely cause is this workspace's sandbox capacity (plan limit) — stop an existing sandbox or upgrade the plan, then retry",
		nil)
}

// IsCapacityLimit reports whether err is (or wraps) the sandbox capacity refusal
// — the signal an async create failure uses to record CapacityFailureReason and
// CodeSandboxCapacityLimit.
func IsCapacityLimit(err error) bool {
	var coded *core.CodedError
	return errors.As(err, &coded) && coded.Code == CodeSandboxCapacityLimit
}

// CodeSandboxStartFailed is the code for a sandbox that did not become ready
// while the workspace still had sandbox capacity: the cause is on the platform
// side (a node without the sandbox runtime, a stuck controller), so a client
// must not offer a plan upgrade for it (w9/074).
const CodeSandboxStartFailed = "SANDBOX_START_FAILED"

// StartFailureReason is the session failure sentence recorded beside
// CodeSandboxStartFailed.
const StartFailureReason = "sandbox did not start (platform issue)"

// sandboxStartError is the platform-side start failure for cause, carried as
// params.cause (ADR047 § w10/m497).
func sandboxStartError(cause StartCause) error {
	message := "the sandbox did not become ready within the platform's wait, and this workspace's sandbox capacity is not exhausted, so the cause is on bex's side, not your plan; retry in a few minutes and contact support if it keeps failing"
	switch cause {
	case StartCausePoolFull:
		message = "the sandbox did not start within the platform's wait because no sandbox machine had room for it; retry in a few minutes"
	case StartCauseImagePull, StartCauseRuntime, StartCauseQuota:
		message = startCauseWords[cause]
	}
	return core.NewUnavailableError(CodeSandboxStartFailed, message, map[string]any{startCauseParam: string(cause)})
}

// IsStartFailure reports whether err is (or wraps) the platform-side start
// failure.
func IsStartFailure(err error) bool {
	var coded *core.CodedError
	return errors.As(err, &coded) && coded.Code == CodeSandboxStartFailed
}

// podReadyTimeoutError names the cause of the server's pod-ready timeout.
// cause is what the pod showed while the create waited (startWatch). A pod
// the scheduler saw, or one placed on a machine, was admitted by the quota,
// so a full pool, an image pull and the runtime never blame the plan. Without
// one of those, bex-api falls back on the workspace's plan limits and its live
// sandboxes: when they leave room for this sandbox, the quota did not refuse
// it and blaming the plan would send the customer to an upgrade that fixes
// nothing (w9/074: a node without gVisor failed every session as "capacity
// reached"). Anything bex-api cannot read keeps the capacity answer it gave
// before.
func (s *Service) podReadyTimeoutError(ctx context.Context, key, workspace, cpu, mem string, cause StartCause) error {
	switch cause {
	case StartCausePoolFull, StartCauseImagePull, StartCauseRuntime:
		return sandboxStartError(cause)
	}
	if s.capacityExhausted(ctx, key, workspace, cpu, mem) {
		return sandboxCapacityError()
	}
	return sandboxStartError(cause)
}

func (s *Service) capacityExhausted(ctx context.Context, key, workspace, cpu, mem string) bool {
	plan, _, err := s.WorkspacePlanOf(ctx, workspace)
	if err != nil {
		log.Printf("sandbox create: pod-ready timeout: plan lookup failed (workspace=%s): %v", workspace, err)
		return true
	}
	perCPU, cpuErr := resource.ParseQuantity(cpu)
	perMem, memErr := resource.ParseQuantity(mem)
	if cpuErr != nil || memErr != nil {
		return true
	}
	live, err := s.Client.List(ctx, key)
	if err != nil {
		log.Printf("sandbox create: pod-ready timeout: list sandboxes failed (workspace=%s): %v", workspace, err)
		return true
	}
	// The timed-out sandbox may or may not be listed yet; count at least it.
	n := max(int64(len(live)), 1)
	limCPU, limMem := store.SandboxComputeLimits(plan)
	return perCPU.MilliValue()*n > limCPU.MilliValue() || perMem.Value()*n > limMem.Value()
}

// isWorkspaceAdmin answers the cross-owner admin override with an authoritative
// (uncached) decision whenever the wired checker supports core.FreshChecker
// (round-11 #5): the override gates exec-ticket minting and lifecycle mutation
// in another member's sandbox, so a just-demoted admin must not ride a positive
// cached on a different API replica for up to core.PositiveTTL. An uncached
// checker is already authoritative and degrades to plain Check. It also
// composes the relation's mapped OAuth capability (Identity.RequireCapability):
// a third-party human token carrying only bex.read fails closed to non-admin
// even when OpenFGA grants the delegated admin's can_manage. A capability
// refusal is NOT an error — callers fall back to owner-only behavior, and the
// helper stays audit-silent (no denial audit row per viewer).
func (s *Service) isWorkspaceAdmin(ctx context.Context, workspace string) (bool, error) {
	if s.Authz == nil {
		return false, nil
	}
	id, ok := core.IdentityFrom(ctx)
	if !ok {
		return false, core.ErrForbidden
	}
	if err := id.RequireCapability(core.RelCanManage); err != nil {
		return false, nil
	}
	// HoldsFresh, not the raw checker: an API key's answer is capped by its
	// creator's (w9/m481).
	allowed, err := s.HoldsFresh(ctx, core.RelCanManage, core.WorkspaceObject(workspace))
	if err != nil {
		log.Printf("sandbox: workspace authorization unavailable: %v", err)
		return false, core.ErrAuthzUnavailable
	}
	return allowed, nil
}

func validOwnedSandbox(raw osSandbox, workspace string) bool {
	return raw.ID != "" &&
		raw.Metadata[metadataOwner] != "" &&
		raw.Metadata[metadataWorkspace] == workspace &&
		raw.Metadata[metadataRegime] == metadataSandboxRegime &&
		enforcedPolicyStamp(raw.Metadata)
}

// enforcedPolicyStamp reports whether a sandbox's network-policy stamp names a
// posture the platform enforces: a w32/m283 sandbox whose egress selector
// label equals its reported policy, or a legacy deny-all sandbox (no selector
// label), which the legacy platform allowlist selects.
func enforcedPolicyStamp(metadata map[string]string) bool {
	policy, egress := metadata[metadataNetworkPolicy], metadata[metadataEgress]
	if egress == "" {
		return policy == string(NetworkPolicyDenyAll)
	}
	return policy == egress && slices.Contains(supportedNetworkPolicies, policy)
}

func (s *Service) mayAccessSandbox(ctx context.Context, workspace string, raw osSandbox) (bool, error) {
	if !validOwnedSandbox(raw, workspace) {
		return false, nil // legacy, foreign, or incompletely hardened metadata fails closed
	}
	return s.ownerCheck(ctx, workspace)(raw.Metadata[metadataOwner])
}

// ownerCheck is the caller's sandbox boundary in workspace: a sandbox the
// caller owns, or any one for a workspace admin. A list can hold many other
// members' sandboxes, so the admin check runs once, on the first of them, not
// once per sandbox.
func (s *Service) ownerCheck(ctx context.Context, workspace string) func(owner string) (bool, error) {
	acting, credential := s.actingOwner(ctx), ownerID(ctx)
	admin, checked := false, false
	return func(owner string) (bool, error) {
		if owner == acting || owner == credential || s.createdByCaller(ctx, owner, acting) {
			return true, nil
		}
		if !checked {
			var err error
			if admin, err = s.isWorkspaceAdmin(ctx, workspace); err != nil {
				return false, err
			}
			checked = true
		}
		return admin, nil
	}
}

// agentSessionGate is the caller's agents-area boundary on sandboxes bound to
// an agent session (w33/m974): it answers whether the caller may take action
// on the sandbox id bound to session. Agent sessions follow Devin (ADR047): a
// session's sandbox belongs to the agents area, not to generic sandboxes, so a
// bex API key needs the agents permissions on top of the sandbox ones its
// operation already needed. Without agents.view it cannot see the sandbox,
// which is the same not-found as a sandbox it cannot see, with nothing that
// tells it exists; with agents.view but not action (agents.manage for a
// lifecycle verb) it is refused naming action, as an exec is. A sandbox bound
// to no session, and a caller that is not a scoped key, need nothing more.
type agentSessionGate func(session, id string, action core.KeyAction) error

// agentSessionGate is the caller's gate. It reads the caller's grant once, on
// the first bound sandbox it is asked about, so a list pays one read whatever
// its length and a list of Render sandboxes none; a grant that cannot be read
// refuses every bound sandbox (ErrAuthzUnavailable, never a silent All).
func (s *Service) agentSessionGate(ctx context.Context) agentSessionGate {
	var grant core.KeyGrant
	var grantErr error
	read := false
	return func(session, id string, action core.KeyAction) error {
		if session == "" {
			return nil
		}
		if !read {
			grant, grantErr = s.KeyGrant(ctx)
			read = true
		}
		switch {
		case grantErr != nil:
			return grantErr
		case !grant.Allows(core.KeyAgentsView):
			return sandboxNotFound(id)
		case !grant.Allows(action):
			return core.NewKeyPermissionDeniedError([]core.KeyAction{action})
		}
		return nil
	}
}

// sees is the gate as a list asks it: whether the caller sees a sandbox bound
// to session, an error only when the grant cannot be read.
func (gate agentSessionGate) sees(session string) (bool, error) {
	err := gate(session, "", core.KeyAgentsView)
	if errors.Is(err, core.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

// canonicalID is the tenant-facing id of a sandbox: the stamped public
// `sbx-` id when the object carries one, else the substrate id it was minted
// with. Every surface (REST/GraphQL/MCP, metering) reads an id through here, so
// one sandbox has exactly one public identity everywhere.
//
// Agent-session sandboxes are deliberately NOT stamped: their identity is
// load-bearing INSIDE the platform — the exec gateway derives the pod name as
// `<id>-0` (internal/sandboxexec.Claims.PodName, internal/agentsession/mint.go)
// and the usage display-name join matches `agent_sessions.sandbox_id` — so
// their canonical id stays the substrate id the pod is actually named after.
// They are addressed by session id on their own surfaces, never by `sbx-`.
func canonicalID(raw osSandbox) string {
	if public := raw.Metadata[metadataPublicID]; public != "" {
		return public
	}
	return raw.ID
}

// isPublicSandboxID reports whether a caller-supplied id is a bex public
// sandbox id (rather than a substrate id), which decides how it is resolved.
func isPublicSandboxID(idStr string) bool {
	return strings.HasPrefix(idStr, ids.Sandbox.Prefix()+"-")
}

// resolveSandbox fetches one OpenSandbox object by either id form (w9/m94
// dual-accept). A substrate id is a direct Get; a public `sbx-` id is found
// through OpenSandbox's metadata filter on the tenant key's own list (the key
// scopes it to the caller's `<ws>-sandbox` namespace, so it never sees another
// tenant's object), re-checked here in case a server ignores the filter. It
// performs no authorization; ownedSandbox owns the ownership boundary.
func (s *Service) resolveSandbox(ctx context.Context, key, idStr string) (osSandbox, error) {
	if !validOpenSandboxID(idStr) {
		return osSandbox{}, errOpenSandboxNotFound
	}
	if !isPublicSandboxID(idStr) {
		return s.Client.Get(ctx, key, idStr)
	}
	rows, err := s.Client.ListByMetadata(ctx, key, map[string]string{metadataPublicID: idStr})
	if err != nil {
		return osSandbox{}, err
	}
	for _, raw := range rows {
		if raw.Metadata[metadataPublicID] == idStr {
			return raw, nil
		}
	}
	return osSandbox{}, errOpenSandboxNotFound
}

// ownedSandbox resolves one durable OpenSandbox object and applies the shared
// owner/admin boundary used by reads, lifecycle verbs, and exec. Returning the
// same named not-found for absent, foreign, legacy, or incompletely hardened
// objects prevents every adapter from becoming an existence oracle.
//
// A sandbox that a terminate ended during its create is not found either while
// OpenSandbox still lists what that create made: its record answers for it
// (liveOrRecorded). The meter's sample, which every lookup writes, tells, and
// reads no record for a sandbox it has seen running (w6/485).
func (s *Service) ownedSandbox(ctx context.Context, key, workspace, id string) (osSandbox, error) {
	raw, err := s.resolveSandbox(ctx, key, id)
	if err != nil {
		if errors.Is(err, errOpenSandboxNotFound) {
			return osSandbox{}, sandboxNotFound(id)
		}
		return osSandbox{}, err
	}
	allowed, err := s.mayAccessSandbox(ctx, workspace, raw)
	if err != nil {
		return osSandbox{}, err
	}
	if !allowed {
		return osSandbox{}, sandboxNotFound(id)
	}
	if s.Meter.Observe(ctx, raw) {
		return osSandbox{}, sandboxNotFound(id)
	}
	return raw, nil
}

// sandboxView is a sandbox's public read shape. Render requires `region` on
// every sandbox, and the Render SDK refuses a response without it.
func (s *Service) sandboxView(raw osSandbox) Sandbox {
	box := sandboxFromOpenSandbox(raw)
	if box.Image == "" && isInternalImageURI(raw.Image.URI) {
		box.Image = s.templateImage(raw)
	}
	box.Region = s.region()
	return box
}

// templateImage returns the configured public image of the template stamped on
// raw, or "" if unknown or internal.
func (s *Service) templateImage(raw osSandbox) string {
	if s == nil {
		return ""
	}
	if tmpl, ok := s.Templates[raw.Metadata[metadataTemplate]]; ok {
		return displayImage(tmpl.Image)
	}
	return ""
}

// region is the one region every sandbox and sandbox group reads, so a
// sandbox and its group always agree, as on Render, where "every sandbox
// belongs to a sandbox group, which scopes it to a region" (w32/016): the
// platform's region as Render names it (BEX_REGION through
// resourcemeta.RenderRegion, as services read it), or Render's `oregon` when
// the deployment names none. A create's `region` is a compatibility value that
// does not affect placement, as the Render SDK documents it.
func (s *Service) region() string {
	if s.Region != "" {
		return s.Region
	}
	return store.SandboxGroupRegion
}

func sandboxFromOpenSandbox(raw osSandbox) Sandbox {
	policy := &NetworkPolicy{Default: NetworkPolicyDefault(raw.Metadata[metadataNetworkPolicy])}
	if policy.Default == "" {
		policy = nil
	}
	details := sandboxDetails{lostInSuspension: lostInSuspension(raw)}
	status := mapOpenSandboxStatus(raw.Status.State)
	var terminatedAt *time.Time
	switch status {
	case StatusCreating, StatusRunning, StatusResuming:
		// Render's timeoutAt: when the running sandbox's timeout ends it.
		if deadline, ok := lifetimeDeadline(raw); ok {
			details.timeoutAt = &deadline
		}
	case StatusErrored:
		// Render dates an errored sandbox's end in terminatedAt too. A
		// terminated one's end is its record's (recordEnded).
		terminatedAt = raw.transitionAt()
	}
	return Sandbox{
		details:        details,
		ID:             canonicalID(raw),
		Plan:           Plan(raw.Metadata[metadataPlan]),
		Status:         status,
		TimeoutSeconds: timeoutFromMetadata(raw.Metadata[metadataTimeout]),
		// Agent-session sandboxes carry no stamp and read 0: they never
		// idle-suspend (their feature owns their lifecycle).
		IdleTimeoutSeconds: idleTimeoutFromMetadata(raw.Metadata[metadataIdleTimeout]),
		NetworkPolicy:      policy,
		Owner:              raw.Metadata[metadataOwner],
		Workspace:          raw.Metadata[metadataWorkspace],
		CreatedAt:          raw.Created,
		TerminatedAt:       terminatedAt,
		Image:              displayImageFor(raw),
		agentSession:       raw.Metadata[metadataAgentSession],
	}
}

// Create authorizes, resolves the template, and starts a sandbox scoped to the
// caller's workspace. It answers the sandbox `creating` once nothing can refuse
// it any more, as Render's create does, and the create goes on after the
// answer (creating.go, w22/m791).
func (s *Service) Create(ctx context.Context, req CreateRequest) (Sandbox, error) {
	started := s.Now()
	box, err := s.create(ctx, req, started)
	if err == nil {
		box, err = s.nameOwner(ctx, box)
	}
	// Measured here rather than in createResolved so agent-session sandboxes,
	// which enter through their own dispatch path, stay out of this surface's
	// signal (see Metrics). A create that starts its sandbox is measured when
	// the pod's start ends (createNow, finishCreate), however long after the
	// answer that is.
	if err != nil {
		s.Metrics.observeCreate(err, s.Now().Sub(started))
	}
	return box, err
}

// validateSentCreate judges what the caller sent, as sent, before
// restoreSource resolves the group and looks the snapshot up: pure
// validation answers ahead of lookups and writes, so a refused create
// changes nothing. A snapshot can fill the plan, the timeouts and the
// policy, so create judges only those again after it fills them.
func (s *Service) validateSentCreate(req CreateRequest) error {
	if req.Plan != "" && !ValidPlan(req.Plan) {
		return invalidPlan(req.Plan)
	}
	if err := validateRegion(req.Region); err != nil {
		return err
	}
	if _, err := resolveTimeout(req.TimeoutSeconds); err != nil {
		return err
	}
	if _, err := resolveIdleTimeout(req.IdleTimeoutSeconds); err != nil {
		return err
	}
	if _, err := normalizeNetworkPolicy(req.NetworkPolicy); err != nil {
		return err
	}
	if err := validateSandboxName(req.Name); err != nil {
		return err
	}
	if err := validateSandboxEnv(req.Env); err != nil {
		return err
	}
	if req.Name != "" && s.Names == nil {
		return fmt.Errorf("%w: sandbox names need the control-plane store", core.ErrSandboxesUnavailable)
	}
	return nil
}

func (s *Service) create(ctx context.Context, req CreateRequest, started time.Time) (Sandbox, error) {
	if err := s.authorizeEnv(ctx, req.Env); err != nil {
		return Sandbox{}, err
	}
	ctx = core.WithWorkspace(ctx, req.OwnerID)
	// The allowed row waits for the sandbox, so it can name it (Render's
	// CreateSandboxEvent, w2/138). Only this authorization defers: any other
	// row the create's later steps write is theirs.
	if err := s.Authorize(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate); err != nil {
		return Sandbox{}, err
	}
	// A mount, read-only included, can create the filesystem it names, so an
	// API key also needs Shared filesystems Read & write, as Render's create()
	// asks: "Only required if you provide sharedFilesystems" (w2/142). It is
	// asked before the mounts are judged, as a route's grant is asked before
	// its body is read.
	if len(req.SharedFilesystems) > 0 {
		if err := s.RequireKeyGrant(ctx, core.KeySharedFilesystemsCreate); err != nil {
			return Sandbox{}, err
		}
	}
	if req.invalid != nil {
		return Sandbox{}, req.invalid
	}
	ports, err := createPorts(req.ExposedPorts)
	if err != nil {
		return Sandbox{}, err
	}
	if len(ports) > 0 && !s.portsOffered() {
		return Sandbox{}, core.NewBadRequestError(CodeSandboxIngressNotFound,
			portsUnavailableMessage+": create the sandbox without exposedPorts (--expose-ports)",
			map[string]any{"field": "exposedPorts", "flag": "--expose-ports"})
	}
	mounts, err := validateSharedFilesystemMounts(req.SharedFilesystems)
	if err != nil {
		return Sandbox{}, err
	}
	req.SharedFilesystems = mounts
	if !s.enabled() {
		return Sandbox{}, core.ErrSandboxesUnavailable
	}
	if len(mounts) > 0 {
		if err := s.requireSharedFilesystemMounts(); err != nil {
			return Sandbox{}, err
		}
	}
	ws := s.WorkspaceOrDefault(ctx)
	if err := s.validateSentCreate(req); err != nil {
		return Sandbox{}, err
	}
	name := req.Template
	if name == "" {
		name = s.DefaultTemplate // Render CLI create sends no template — use the default.
	}
	tmpl, ok := s.Templates[name]
	if !ok || tmpl.SessionOnly {
		return Sandbox{}, s.unknownTemplate()
	}
	// A snapshot's source sets what the request leaves out, so it is resolved
	// before anything is defaulted.
	restored, restoredImage, err := s.restoreSource(ctx, ws, req)
	if err != nil {
		return Sandbox{}, err
	}
	if restored != nil {
		if req, err = inheritFromSnapshot(req, *restored); err != nil {
			return Sandbox{}, err
		}
	}
	plan := req.Plan
	if plan == "" {
		plan = s.DefaultPlan
	}
	if plan != "" && !ValidPlan(plan) {
		return Sandbox{}, invalidPlan(plan)
	}
	timeout, err := resolveTimeout(req.TimeoutSeconds)
	if err != nil {
		return Sandbox{}, err
	}
	idle, err := resolveIdleTimeout(req.IdleTimeoutSeconds)
	if err != nil {
		return Sandbox{}, err
	}
	policy, err := normalizeNetworkPolicy(req.NetworkPolicy)
	if err != nil {
		return Sandbox{}, err
	}
	// A plan the caller names is the sandbox's size, as on Render; an omitted
	// plan keeps the template's registered size (the default plan only labels).
	if size, named := planResources[req.Plan]; named {
		tmpl.CPU, tmpl.Memory = size.CPU, size.Memory
	}
	// The image selection's pure part (both names, a malformed build id) and
	// the form of the group id are judged here with the other pure
	// validation; their lookups run after the gates below (w22/160).
	if err := s.validateCreateImage(req.BuildID, req.BuildName); err != nil {
		return Sandbox{}, err
	}
	if req.SandboxGroupID != "" {
		if err := validateGroupID(req.SandboxGroupID); err != nil {
			return Sandbox{}, err
		}
	}
	// Every pure validation has passed; the payment and billing gates judge
	// before the build lookup resolves its group, before group admission
	// resolves or creates a group or takes a slot, and before listing live
	// sandboxes — as both resume verbs already judge billing before
	// admitResume — so a refused create changes nothing. A snapshot create
	// is the exception above: restoreSource already ran its capture
	// authorization (requireAgentSessionAccess) before these gates.
	if err := s.requireCreateGates(ctx, ws); err != nil {
		return Sandbox{}, err
	}
	// An imported image replaces the template's image and keeps its entrypoint,
	// environment and size, so the sandbox behaves as a base one does. Its saved
	// WorkingDir travels to the base sh -c entrypoint as $1 (never as an env var)
	// so WORKDIR / is distinguished from an image with no WORKDIR (w3-routine/m828).
	image, workingDir, err := s.createImage(ctx, ws, req.SandboxGroupID, req.BuildID, req.BuildName)
	if err != nil {
		return Sandbox{}, err
	}
	if image != "" {
		tmpl.Image = image
		if restoredImage == "" {
			tmpl.Entrypoint = withImageWorkingDir(tmpl.Entrypoint, workingDir)
		}
	}
	// A snapshot's image replaces it the same way: the snapshot holds the
	// source's whole root filesystem.
	if restoredImage != "" {
		tmpl.Image = restoredImage
	}
	// Mint the tenant-facing id here: OpenSandbox accepts no client-supplied id,
	// so bex stamps its own and carries it as durable metadata (metadataPublicID).
	publicID := ids.New(ids.Sandbox)
	// The group's slot is taken before anything is created, under the workspace's
	// admission lock, so a group at its concurrency limit answers 429 without
	// starting a pod, and parallel creates cannot all fit into one slot.
	group, err := s.admitCreate(ctx, ws, req.SandboxGroupID, publicID)
	if err != nil {
		return Sandbox{}, err
	}
	p, err := s.prepareCreate(ctx, req, ws, publicID, group.ID, name, tmpl, plan, timeout, idle, policy, ports, restored)
	if err != nil {
		s.releaseSlot(ctx, ws, publicID)
		return Sandbox{}, err
	}
	p.started = started
	var box Sandbox
	if s.Records == nil {
		box, err = s.createNow(ctx, p)
	} else {
		box, err = s.answerCreate(ctx, p)
	}
	if err != nil {
		return Sandbox{}, err
	}
	s.RecordAllowedWrite(ctx, "sandbox.Create", core.RelCanCreate, ws, core.SandboxTarget(box.ID), req.Name)
	if s.portsOffered() {
		views := s.portViews(box.ID, ports)
		box.ExposedPorts = &views
	}
	return box, nil
}

// withImageWorkingDir passes a build's saved OCI Config.WorkingDir to a
// `sh -c <script>` template entrypoint as its first positional parameter
// (`_ <workdir>`), never as an environment variable visible to tenant commands
// (w3-routine/m828). Absolute paths are cleaned (e.g. `//` or `/.` becomes `/`)
// while nil or empty WorkingDir leaves the entrypoint untouched.
func withImageWorkingDir(entry []string, workingDir *string) []string {
	if workingDir == nil || *workingDir == "" {
		return entry
	}
	if len(entry) != 3 || (entry[0] != "/bin/sh" && entry[0] != "sh") || entry[1] != "-c" {
		return entry
	}
	wd := *workingDir
	if strings.HasPrefix(wd, "/") {
		wd = path.Clean(wd)
	}
	out := make([]string, 0, len(entry)+2)
	out = append(out, entry...)
	out = append(out, "_", wd)
	return out
}

// maxConcurrentRuleReads bounds a list's parallel policy reads against the
// Kubernetes API.
const maxConcurrentRuleReads = 8

// withRules fills an allow-list sandbox's `networkPolicy.rules` from its
// per-sandbox policy, which is where they live (labels cannot hold them).
func (s *Service) withRules(ctx context.Context, workspace string, box Sandbox) (Sandbox, error) {
	if box.NetworkPolicy == nil || box.NetworkPolicy.Default != NetworkPolicyAllowList || s.SandboxEgress == nil {
		return box, nil
	}
	domains, err := s.SandboxEgress.Rules(ctx, store.SandboxNamespace(workspace), box.ID)
	if err != nil {
		return Sandbox{}, err
	}
	policy := *box.NetworkPolicy
	policy.Rules = policyRules(domains)
	box.NetworkPolicy = &policy
	return box, nil
}

// createResolved starts a sandbox whose timeout is already resolved in
// Render's semantics (0 = no timeout; see resolveTimeout) and waits for its
// pod: an agent session's sandbox, whose dispatch runs outside any request
// budget and repeats a create the runtime did not serve (ADR042 D2). poolFull,
// when set, is called once while the create waits, as soon as its pod is seen
// waiting for room on the sandbox pool.
func (s *Service) createResolved(ctx context.Context, workspace, template string, tmpl Template, plan Plan, timeout int, policy *NetworkPolicy, env, extraMetadata map[string]string, poolFull func()) (Sandbox, error) {
	if err := s.requireCreateGates(ctx, workspace); err != nil {
		return Sandbox{}, err
	}
	spec, err := s.resolveCreate(ctx, workspace, template, tmpl, plan, timeout, policy, env, extraMetadata)
	if err != nil {
		return Sandbox{}, err
	}
	raw, err := s.startSandbox(ctx, workspace, spec, poolFull)
	if err != nil {
		return Sandbox{}, err
	}
	s.Meter.Observe(ctx, raw)
	s.Meter.Label(ctx, raw)
	return s.sandboxView(raw), nil
}

// createSpec is a create every check has passed: what OpenSandbox is asked
// for, under the workspace's tenant key.
type createSpec struct {
	key, image string
	cpu, mem   string
	entrypoint []string
	limits     osResourceLimits
	// timeout is the lifetime in Render's semantics (resolveTimeout).
	timeout       int
	env, metadata map[string]string
	// volumes are the sandbox's storage mounts: its shared filesystem, if any.
	volumes []osVolume
}

// requireCreateGates judges a create's payment and billing gates. Both
// create entries call it after authorization and pure validation, before
// any admission or store side effect: create before admitCreate, and the
// agent-session synchronous create before resolveCreate.
func (s *Service) requireCreateGates(ctx context.Context, workspace string) error {
	if err := s.RequirePaymentMethod(ctx, workspace); err != nil {
		return err
	}
	// codex #6: enforce the billing lifecycle gate — a delinquent/enforced
	// workspace must not start new sandbox compute, not just lack a payment method.
	return s.RequireBillingMutation(ctx, workspace)
}

// resolveCreate builds the create's request. Its metadata carries the
// sandbox's creation time.
func (s *Service) resolveCreate(ctx context.Context, workspace, template string, tmpl Template, plan Plan, timeout int, policy *NetworkPolicy, env, extraMetadata map[string]string) (createSpec, error) {
	cpu, mem := tmpl.limits()
	weight, err := computeWeightMilli(cpu, mem)
	if err != nil {
		return createSpec{}, fmt.Errorf("sandbox template resources: %w", err)
	}
	key := ""
	if s.Keys != nil {
		key, err = s.Keys.WorkspaceKey(ctx, workspace)
		if err != nil {
			return createSpec{}, err
		}
	}
	entry := tmpl.Entrypoint
	if len(entry) == 0 {
		entry = []string{"sleep", "infinity"}
	}
	metadata := s.sandboxMetadata(ctx, workspace, template, plan, timeout, policy, weight, memoryMiBOf(mem))
	for k, v := range extraMetadata {
		metadata[k] = v
	}
	metadata[metadataCreatedAt] = stampCreatedAt(s.Now())
	if len(tmpl.Env) > 0 {
		merged := maps.Clone(tmpl.Env)
		maps.Copy(merged, env)
		env = merged
	}
	return createSpec{
		key: key, image: tmpl.Image, cpu: cpu, mem: mem, entrypoint: entry,
		limits:  osResourceLimits{CPU: cpu, Memory: mem, EphemeralStorage: tmpl.EphemeralStorage},
		timeout: timeout, env: env, metadata: metadata,
	}, nil
}

// startSandbox sends the create to OpenSandbox, whose create answers once the
// pod runs, and names the cause of a pod that did not become ready in time.
func (s *Service) startSandbox(ctx context.Context, workspace string, spec createSpec, poolFull func()) (osSandbox, error) {
	watch := s.watchStart(ctx, workspace, startSelector(spec.metadata), poolFull)
	raw, err := s.Client.Create(ctx, spec.key, spec.image, spec.entrypoint, spec.limits, spec.timeout, spec.env, spec.metadata, spec.volumes...)
	if err != nil {
		if errors.Is(err, errPodReadyTimeout) {
			return osSandbox{}, s.podReadyTimeoutError(ctx, spec.key, workspace, spec.cpu, spec.mem, watch.cause(ctx))
		}
		watch.end()
		return osSandbox{}, err
	}
	watch.end()
	return spec.filled(raw), nil
}

// filled is raw, OpenSandbox's answer for the sandbox, with the values bex
// sent. The create response is informational; use the exact server-bound
// values even when an OpenSandbox version omits or partially echoes metadata.
// Durable list/get authorization still reads the separately persisted
// upstream copy.
func (spec createSpec) filled(raw osSandbox) osSandbox {
	if raw.Metadata == nil {
		raw.Metadata = make(map[string]string, len(spec.metadata))
	}
	for key, value := range spec.metadata {
		raw.Metadata[key] = value
	}
	if raw.Image.URI == "" {
		raw.Image.URI = spec.image
	}
	raw.Created = metadataMicroTime(spec.metadata[metadataCreatedAt])
	return raw
}

// pending is the sandbox as OpenSandbox lists it while its pod starts.
func (spec createSpec) pending() osSandbox {
	raw := spec.filled(osSandbox{})
	raw.Status.State = "Pending"
	return raw
}

// AgentSessionLifecycle is intentionally separate from Service's public API
// verb method set. Its caller (agentsessions.Service) owns authorization and
// audit; exposing these mechanics as sandbox verbs would create a second policy
// entry point and make the repository's verb guard correctly reject them.
type AgentSessionLifecycle struct{ service *Service }

func NewAgentSessionLifecycle(service *Service) *AgentSessionLifecycle {
	if service == nil {
		return nil
	}
	return &AgentSessionLifecycle{service: service}
}

// DefaultAgentTemplate is the template an agent sandbox that names none
// runs on, and a session's when its workspace sets no default template of
// its own (w10/m519).
const DefaultAgentTemplate = "agent"

// AgentTemplate is a template an agent session can name
// (agentConfig.template): its name and the CPU and memory limit, as
// Kubernetes quantities, its sandbox gets.
type AgentTemplate struct {
	Name, CPU, Memory string
}

// quantity is q parsed, zero when it is not a quantity.
func quantity(q string) resource.Quantity {
	parsed, _ := resource.ParseQuantity(q)
	return parsed
}

// Cores is t's CPU limit in cores (2, or 0.5 for "500m").
func (t AgentTemplate) Cores() float64 {
	cpu := quantity(t.CPU)
	return cpu.AsApproximateFloat64()
}

// MemoryGB is t's memory limit in GB, binary as Kubernetes counts it ("8Gi"
// is 8).
func (t AgentTemplate) MemoryGB() float64 {
	memory := quantity(t.Memory)
	return float64(memory.Value()) / (1 << 30)
}

// Size words t's limits for a person: "4 CPU, 8 GB".
func (t AgentTemplate) Size() string {
	return strconv.FormatFloat(t.Cores(), 'f', -1, 64) + " CPU, " +
		strconv.FormatFloat(t.MemoryGB(), 'f', -1, 64) + " GB"
}

// compareMemory orders t and u by the memory their sandboxes get.
func (t AgentTemplate) compareMemory(u AgentTemplate) int {
	memory := quantity(t.Memory)
	return memory.Cmp(quantity(u.Memory))
}

// HasMoreMemory reports whether t's sandbox gets more memory than u's.
func (t AgentTemplate) HasMoreMemory(u AgentTemplate) bool { return t.compareMemory(u) > 0 }

// AgentTemplates lists the templates an agent session can name, the
// session-only ones (w10/017), by memory and then name, so the first is the
// smallest.
func (l *AgentSessionLifecycle) AgentTemplates() []AgentTemplate {
	var out []AgentTemplate
	for name, t := range l.service.Templates {
		if t.SessionOnly {
			out = append(out, AgentTemplate{Name: name, CPU: t.CPU, Memory: t.Memory})
		}
	}
	slices.SortFunc(out, func(a, b AgentTemplate) int { return cmp.Or(a.compareMemory(b), strings.Compare(a.Name, b.Name)) })
	return out
}

// ModelAPIKeyEnvVar is the exact env var name the agent-image driver reads its
// BYO model provider credential from (lego/agent-image/driver/src/config.mjs,
// ADR047 D7). The tenant secret's OpenBao value must be stored under this same
// key so the fetch-to-injection path needs no translation.
const ModelAPIKeyEnvVar = agentsession.ModelKeyField

// AgentSessionSandbox is one dispatch's sandbox: the session and its
// repository branch, the model endpoint and the session-bound model key
// placeholder, the egress, the driver's run env, and the repository
// environment build image to boot instead of the template's (ADR111 D4).
type AgentSessionSandbox struct {
	WorkspaceID   string
	Template      string
	SessionID     string
	Repository    string
	Branch        string
	ModelEndpoint string
	ModelAPIKey   string
	Egress        sessionegress.Egress
	DriverEnv     map[string]string
	Image         AgentImage
	// PoolFull, when set, is called once while the create waits, as soon as
	// the pod is seen waiting for room on the sandbox pool (ADR047 §
	// w10/m497), so the session can say it is waiting before the create ends.
	PoolFull func()
	// Repeat marks a create sent again after one the runtime could not serve
	// (IsTransientCreateFailure), which may have made the turn's sandbox all
	// the same: a running sandbox of the turn is this create's answer, and
	// any other is ended before the new create, so a turn never has two
	// (w3/m405). DriverEnv must name the turn.
	Repeat bool
}

// CreateAgentSessionSandbox is the narrow trusted lifecycle seam used by the
// agent-sessions feature after it has performed the first-class session FGA
// check. It preserves every reserved sandbox hardening stamp and adds the
// durable session id, without re-checking can_create (session creation is
// intentionally can_operate per ADR047 D3).
func (l *AgentSessionLifecycle) CreateAgentSessionSandbox(ctx context.Context, spec AgentSessionSandbox) (Sandbox, error) {
	s := l.service
	if err := s.requireAgentSandboxes(spec.WorkspaceID, spec.SessionID); err != nil {
		return Sandbox{}, err
	}
	if !agentsession.IsModelKeyPlaceholder(spec.ModelAPIKey, spec.SessionID) {
		return Sandbox{}, fmt.Errorf("%w: agent session model-proxy placeholder is required", core.ErrAgentSessionsUnavailable)
	}
	// The driver env carries the non-secret run env (prompt, agent, branch,
	// repo, delivery toggle — ADR047 D4). The model key is required to be the
	// exact session-bound proxy placeholder above; the reusable BYO key never
	// enters a sandbox Pod spec. Metadata lands in status reads and audit, so
	// neither value is stamped there.
	env := maps.Clone(spec.DriverEnv)
	if env == nil {
		env = map[string]string{}
	}
	env[ModelAPIKeyEnvVar] = spec.ModelAPIKey
	return s.createAgentSandbox(ctx, agentSandbox{
		workspaceID: spec.WorkspaceID, template: spec.Template, principal: spec.SessionID,
		repository: spec.Repository, branch: spec.Branch, env: env, image: spec.Image, poolFull: spec.PoolFull, repeat: spec.Repeat,
		// Setup policy belongs to the session, not this attempt. A late
		// failure must not delete a newer generation's policy; durable
		// dispatch recovery removes this attempt's sandbox independently.
		prepareEgress: func(namespace string) error {
			return s.SessionEgress.PrepareSetup(ctx, namespace, spec.SessionID, spec.ModelEndpoint, spec.Egress)
		},
	})
}

// requireAgentSandboxes is every agent sandbox create's precondition.
func (s *Service) requireAgentSandboxes(workspaceID, principal string) error {
	if !s.enabled() {
		return core.ErrSandboxesUnavailable
	}
	if s.SessionEgress == nil {
		return core.ErrAgentSessionsUnavailable
	}
	if workspaceID == "" || principal == "" {
		return fmt.Errorf("%w: workspace and agent session id are required", core.ErrBadRequest)
	}
	return nil
}

// agentSandbox is an agent template sandbox and the principal its binding
// labels name: a session, or a repository environment build. prepareEgress
// installs the principal's policy before the Pod exists. repeat is
// AgentSessionSandbox.Repeat.
type agentSandbox struct {
	workspaceID, template, principal, repository, branch string
	env                                                  map[string]string
	image                                                AgentImage
	prepareEgress                                        func(namespace string) error
	poolFull                                             func()
	repeat                                               bool
}

func (s *Service) createAgentSandbox(ctx context.Context, a agentSandbox) (Sandbox, error) {
	template := cmp.Or(a.template, DefaultAgentTemplate)
	tmpl, ok := s.Templates[template]
	if !ok {
		return Sandbox{}, fmt.Errorf("%w: unknown agent sandbox template %q", core.ErrBadRequest, template)
	}
	if a.image.ID != "" {
		ref, err := s.agentImageRef(a.workspaceID, a.image)
		if err != nil {
			return Sandbox{}, err
		}
		tmpl.Image = ref
	}
	// An agent session's sandbox is the agent template's own size, and its
	// plan names that size, whatever a Render sandbox defaults to (w8/247):
	// `agent` is 2c-4g and `agent-4c-8g` is 4c-8g, so its charge reads what
	// ran (w6/m565). What it costs is its weight's, not its plan's (ADR047 D6).
	plan := planOfSize(tmpl.limits())
	bindings, err := agentsession.BindingLabels(a.principal, a.repository, a.branch)
	if err != nil {
		return Sandbox{}, fmt.Errorf("%w: invalid agent session binding: %v", core.ErrBadRequest, err)
	}
	if turn := a.env["BEX_AGENT_TURN"]; turn != "" {
		bindings[agentsession.LabelDispatchTurn] = turn
	}
	if err := a.prepareEgress(store.SandboxNamespace(a.workspaceID)); err != nil {
		return Sandbox{}, err
	}
	if a.repeat {
		if box, ok, err := s.earlierAttempt(ctx, a.workspaceID, bindings); err != nil || ok {
			return box, err
		}
	}
	policy := &NetworkPolicy{Default: NetworkPolicyDenyAll}
	// The egress allowlist (a JSON array) and model endpoint (a URL) are NOT
	// stamped as sandbox metadata: OpenSandbox persists metadata as Kubernetes
	// labels, and `[]`/`https://…` are invalid label values (a `[]` empty
	// allowlist is rejected outright — caught live on prod, w3/m43). The phase
	// transition instead receives both values directly from the caller
	// (EnterAgentSessionPhase), which already holds them, so nothing needs to
	// round-trip through a label.
	// Agent-session sandboxes keep the 86400 s bound on every plan (w5/m99).
	return s.createResolved(ctx, a.workspaceID, template, tmpl, plan, defaultSandboxTimeout, policy, a.env, bindings, a.poolFull)
}

// EnterAgentSessionPhase moves the egress policy of one exact session sandbox
// from the setup phase to the agent phase. Both phases admit the same
// destinations, package registries included (ADR047 D5). What the move guards
// is that they stay the prepared ones: it is refused unless the caller's model
// endpoint and egress are those the setup policy was prepared with.
func (l *AgentSessionLifecycle) EnterAgentSessionPhase(ctx context.Context, workspaceID, sessionID, sandboxID, modelEndpoint string, egress sessionegress.Egress) error {
	s := l.service
	if s.SessionEgress == nil {
		return core.ErrAgentSessionsUnavailable
	}
	key, err := s.agentSessionKey(ctx, workspaceID)
	if err != nil {
		return err
	}
	// Re-validate that the sandbox is the exact one bound to this session before
	// moving its policy (target integrity), but take the model endpoint and
	// allowlist from the caller — they are not (and cannot be) stored as labels.
	if _, err := s.agentSessionSandbox(ctx, key, workspaceID, sessionID, sandboxID); err != nil {
		return err
	}
	return s.SessionEgress.TransitionToAgent(ctx, store.SandboxNamespace(workspaceID), sessionID, modelEndpoint, egress)
}

// CancelAgentSessionSandbox terminates the exact session sandbox. OpenSandbox's
// terminate is idempotent, so a retry can safely converge a canceling record.
func (l *AgentSessionLifecycle) CancelAgentSessionSandbox(ctx context.Context, workspaceID, sessionID, sandboxID string) error {
	return l.service.terminateAgentSandbox(ctx, workspaceID, sessionID, sandboxID)
}

// terminateAgentSandbox terminates the exact sandbox bound to principal and
// deletes the principal's egress policy.
func (s *Service) terminateAgentSandbox(ctx context.Context, workspaceID, sessionID, sandboxID string) error {
	return s.endAgentSandbox(ctx, workspaceID, sessionID, sandboxID, true)
}

// endAgentSandbox terminates the exact sandbox bound to principal. Its egress
// policy goes with it only when withPolicy: a session's policy is the
// session's, shared by every sandbox of its turns, so a caller that cannot tell
// whether a newer turn is using it leaves it (CleanupAgentDispatches does the
// same).
func (s *Service) endAgentSandbox(ctx context.Context, workspaceID, sessionID, sandboxID string, withPolicy bool) error {
	deletePolicy := func() error {
		if withPolicy && s.SessionEgress != nil {
			return s.SessionEgress.Delete(ctx, store.SandboxNamespace(workspaceID), sessionID)
		}
		return nil
	}
	key, err := s.agentSessionKey(ctx, workspaceID)
	if err != nil {
		return err
	}
	raw, err := s.agentSessionSandbox(ctx, key, workspaceID, sessionID, sandboxID)
	if err != nil {
		if errors.Is(err, core.ErrNotFound) {
			// Already absent is the desired terminal state. A mismatched/foreign
			// object is also deliberately indistinguishable from absent and is
			// never touched; the authorized durable session may still converge.
			return deletePolicy()
		}
		return err
	}
	if err := s.terminateObserved(ctx, key, &raw); err != nil {
		return err
	}
	if err := deletePolicy(); err != nil {
		return fmt.Errorf("delete terminated session egress policy: %w", err)
	}
	return nil
}

// terminateObserved meters the live sandbox, terminates it, then meters the
// terminal state so usage closes the compute window. Shared by cancel, dispatch
// cleanup, and inventory reconcile.
func (s *Service) terminateObserved(ctx context.Context, key string, raw *osSandbox) error {
	s.Meter.Observe(ctx, *raw)
	if err := s.Client.Terminate(ctx, key, raw.ID); err != nil {
		return err
	}
	raw.Status.State = string(StatusTerminated)
	s.Meter.Observe(ctx, *raw)
	s.recordEnded(ctx, raw.Metadata[metadataWorkspace], *raw)
	return nil
}

// agentSessionStatusPath is the driver's machine-readable status file inside the
// sandbox (BEX_AGENT_STATUS_FILE default, lego/agent-image/driver/src/config.ts).
const agentSessionStatusPath = "/var/run/bex-agent/status.json"

// ReadSessionStatus returns the raw driver status-file contents from the exact
// session sandbox through the gateway exec boundary — the trusted completion
// signal the agent-sessions Completer polls (ADR047 D4). It re-validates the
// sandbox binding but intentionally performs no user-facing authorization: its
// only caller is a system loop that already owns the durable session. Empty
// output means the file is not present yet (the headless turn is still running).
func (l *AgentSessionLifecycle) ReadSessionStatus(ctx context.Context, workspaceID, sessionID, sandboxID string) (string, error) {
	return l.service.readAgentStatus(ctx, workspaceID, sessionID, sandboxID)
}

// readAgentStatus reads the driver status file of the sandbox bound to
// principal: a session's turn, or a repository environment build.
func (s *Service) readAgentStatus(ctx context.Context, workspaceID, sessionID, sandboxID string) (string, error) {
	status, err := s.sessionSandboxState(ctx, workspaceID, sessionID, sandboxID)
	if err != nil {
		return "", err
	}
	// A sandbox whose pod has exited (a crashed/hung driver, a failed adapter
	// start) can never report a success status, and exec-ing into the dead pod
	// fails forever — which silently stranded the session in `running` (w3/m43
	// live E2E, the nonexistent-adapter crash leg). Surface it as NotFound so the
	// Completer finalizes it as a failed turn instead of retrying every tick.
	switch status {
	case StatusTerminated:
		return "", sandboxNotFound(sandboxID)
	case StatusErrored:
		// Its container ended. One no-op exec fails, and while the Pod is still
		// there the gateway's target check answers how (OOMKilled, an exit
		// code), so the session fails with its cause before the sandbox is
		// deleted. NotFound either way.
		_, err := s.sessionExec(ctx, workspaceID, sessionID, sandboxID, "true")
		if _, ok := TerminationOf(err); ok {
			return "", err
		}
		return "", sandboxNotFound(sandboxID)
	}
	result, err := s.sessionExec(ctx, workspaceID, sessionID, sandboxID,
		"cat "+agentSessionStatusPath+" 2>/dev/null || true")
	if err != nil {
		return "", err
	}
	return result.Stdout, nil
}

// AgentSessionSandboxUp reports whether the exact session sandbox runs, or is
// on its way up. It is not once it is gone, its container ended, or it is
// paused: nothing pauses an agent sandbox but the save of its disk, which then
// ends it. An error means the runtime cannot say, never that it is down.
func (l *AgentSessionLifecycle) AgentSessionSandboxUp(ctx context.Context, workspaceID, sessionID, sandboxID string) (bool, error) {
	status, err := l.service.sessionSandboxState(ctx, workspaceID, sessionID, sandboxID)
	if errors.Is(err, core.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	switch status {
	case StatusSuspending, StatusSuspended, StatusErrored, StatusTerminated:
		return false, nil
	}
	return true, nil
}

// agentSessionInterruptPath is the sentinel file that ends the running turn
// (ADR047 D12): it sits beside the driver's status file, holds the number of
// the turn to end, and the driver watches it (lego/agent-image/driver/src/
// interrupt.ts). A sentinel naming another turn is ignored, so a stale one can
// never end a later turn.
const agentSessionInterruptPath = "/var/run/bex-agent/interrupt"

// agentSessionResultPath is the driver's record of the structured result a
// turn submitted, beside the status file (lego/agent-image/driver/src/
// config.ts resultRecordPath). A stopped turn's disk is retained without it.
const agentSessionResultPath = "/var/run/bex-agent/result.json"

// InterruptSessionTurn asks the driver in the exact session sandbox to end
// turn, and only that turn, by writing the sentinel the driver watches. There
// is no bex-api to driver push channel, so it rides the gateway exec boundary
// that ReadSessionStatus uses, as the same system subject: it re-validates the
// sandbox binding and performs no user-facing authorization (its caller,
// agentsessions.Service.Interrupt, has already authorized the member). The
// sentinel is written whole, so the driver never reads a partial number. A
// sandbox that is gone surfaces as NotFound.
func (l *AgentSessionLifecycle) InterruptSessionTurn(ctx context.Context, workspaceID, sessionID, sandboxID string, turn int) error {
	s := l.service
	status, err := s.sessionSandboxState(ctx, workspaceID, sessionID, sandboxID)
	if err != nil {
		return err
	}
	if status == StatusTerminated || status == StatusErrored {
		return sandboxNotFound(sandboxID)
	}
	result, err := s.sessionExec(ctx, workspaceID, sessionID, sandboxID,
		fmt.Sprintf("printf %%d %d > %[2]s.tmp && mv -f %[2]s.tmp %[2]s", turn, agentSessionInterruptPath))
	if err != nil {
		return err
	}
	if result.ExitCode != 0 {
		return fmt.Errorf("%w: writing the interrupt sentinel exited %d", core.ErrSandboxesUnavailable, result.ExitCode)
	}
	return nil
}

// agentCheckoutScript reads the session checkout's state with read-only Git
// commands, in the sandbox's working directory. The sandbox is the tenant's,
// so its Git configuration is not trusted to run anything: the hooks a status
// could fire (fsmonitor) are off, and any owner is accepted, since the exec
// user need not be the driver's. It prints "git <dirty lines> <unpushed>", or
// "files" / "empty" for a directory that is not a checkout, where any file
// counts as uncommitted (a session with no repository).
const agentCheckoutScript = `cd /workspace 2>/dev/null || { echo empty; exit 0; }
g() { git -c safe.directory='*' -c core.fsmonitor=false -c core.untrackedCache=false "$@"; }
if g rev-parse --is-inside-work-tree >/dev/null 2>&1; then
  dirty=$(g status --porcelain 2>/dev/null | head -n 1 | wc -l | tr -d ' ')
  unpushed=$(g rev-list --count HEAD --not --remotes 2>/dev/null || echo 0)
  echo "git $dirty $unpushed"
elif [ -n "$(ls -A 2>/dev/null)" ]; then
  echo files
else
  echo empty
fi`

// ReadSessionCheckout reads what the exact session sandbox's checkout holds
// that the turn did not deliver (ADR047 D12, w10/m491): uncommitted changes
// and local commits that no remote-tracking ref has, through the gateway exec boundary the status
// read uses and as the same system subject: it re-validates the sandbox
// binding and performs no user-facing authorization (its caller decides
// whether to keep the sandbox's disk). The answer is the untrusted sandbox's
// word, believed only to decide whether its own disk is worth keeping. A
// sandbox that is gone surfaces as NotFound.
func (l *AgentSessionLifecycle) ReadSessionCheckout(ctx context.Context, workspaceID, sessionID, sandboxID string) (store.TurnCheckout, error) {
	s := l.service
	status, err := s.sessionSandboxState(ctx, workspaceID, sessionID, sandboxID)
	if err != nil {
		return store.TurnCheckout{}, err
	}
	if status == StatusTerminated || status == StatusErrored {
		return store.TurnCheckout{}, sandboxNotFound(sandboxID)
	}
	result, err := s.sessionExec(ctx, workspaceID, sessionID, sandboxID, agentCheckoutScript)
	if err != nil {
		return store.TurnCheckout{}, err
	}
	if result.ExitCode != 0 {
		return store.TurnCheckout{}, fmt.Errorf("%w: reading the checkout exited %d", core.ErrSandboxesUnavailable, result.ExitCode)
	}
	return parseSessionCheckout(result.Stdout)
}

// parseSessionCheckout reads agentCheckoutScript's answer.
func parseSessionCheckout(out string) (store.TurnCheckout, error) {
	fields := strings.Fields(out)
	switch {
	case len(fields) == 1 && fields[0] == "empty":
		return store.TurnCheckout{}, nil
	case len(fields) == 1 && fields[0] == "files":
		return store.TurnCheckout{Dirty: true}, nil
	case len(fields) == 3 && fields[0] == "git":
		dirty, err1 := strconv.Atoi(fields[1])
		unpushed, err2 := strconv.Atoi(fields[2])
		if err1 == nil && err2 == nil && dirty >= 0 && unpushed >= 0 {
			return store.TurnCheckout{Dirty: dirty > 0, UnpushedCommits: unpushed}, nil
		}
	}
	return store.TurnCheckout{}, fmt.Errorf("%w: unreadable checkout state %q", core.ErrSandboxesUnavailable, truncate([]byte(out)))
}

// agentSessionLogPath is the driver's per-part conversation log inside
// the sandbox (BEX_AGENT_SESSION_LOG default, lego/agent-image/driver/src/config.mjs).
const agentSessionLogPath = "/var/log/bex-agent/session.jsonl"

// maxTranscriptLogBytes bounds the exec payload when harvesting the log (the tail
// is read; the parser drops a partial leading line). A turn's transcript is far
// smaller in practice; this only guards a pathological driver.
const maxTranscriptLogBytes = 16 << 20

// ReadSessionTranscript streams the driver's session log (JSONL, one
// UI-message part per line) from the exact session sandbox through the SAME
// gateway pods/exec boundary the Completer already uses for ReadSessionStatus
// (ADR051). Harvesting the on-disk log rides the proven status-read path instead
// of a separate driver-stream dial. A terminated/errored pod (its log gone with
// it) surfaces as NotFound so the caller treats it as "nothing to capture".
//
// Each complete line goes to line, without its newline, as it arrives; the
// slice is only valid during the call. Nothing holds the whole log, so a
// harvest's memory follows what its caller keeps (w4/677). It returns the
// log's size. On an error, the lines already delivered are not the whole log.
func (l *AgentSessionLifecycle) ReadSessionTranscript(ctx context.Context, workspaceID, sessionID, sandboxID string, line func([]byte)) (int64, error) {
	s := l.service
	status, err := s.sessionSandboxState(ctx, workspaceID, sessionID, sandboxID)
	if err != nil {
		return 0, err
	}
	if status == StatusTerminated || status == StatusErrored {
		return 0, sandboxNotFound(sandboxID)
	}
	// The public buffered-exec cap is 2 MiB, but the driver's own log is
	// bounded at 16 MiB: read the 16 MiB tail under a budget 1 MiB over it, and
	// fail explicitly if even that truncates it.
	resp, err := s.mintAndDial(ctx, workspaceID, sandboxID, sessionID, "", []string{"/bin/sh", "-c",
		fmt.Sprintf("tail -c %d %s 2>/dev/null || true", maxTranscriptLogBytes, agentSessionLogPath)})
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	lines := lineSplitter{emit: line}
	result, err := streamExecWithLimit(resp, maxTranscriptLogBytes+1<<20, func(stream, data string) {
		if stream != "stderr" {
			lines.write(data)
		}
	})
	if err != nil {
		return lines.size, err
	}
	if result.Truncated {
		return lines.size, fmt.Errorf("%w: agent session transcript exceeded harvest limit", core.ErrSandboxesUnavailable)
	}
	lines.flush()
	return lines.size, nil
}

// lineSplitter cuts a byte stream into lines in one reused buffer that only
// ever holds the line still being received.
type lineSplitter struct {
	buf  []byte
	size int64
	emit func([]byte)
}

func (l *lineSplitter) write(data string) {
	l.size += int64(len(data))
	l.buf = append(l.buf, data...)
	start := 0
	for {
		i := bytes.IndexByte(l.buf[start:], '\n')
		if i < 0 {
			break
		}
		l.emit(l.buf[start : start+i])
		start += i + 1
	}
	l.buf = l.buf[:copy(l.buf, l.buf[start:])]
}

// flush emits a final line the stream ended without a newline.
func (l *lineSplitter) flush() {
	if len(l.buf) > 0 {
		l.emit(l.buf)
		l.buf = l.buf[:0]
	}
}

// sessionSandboxState re-validates a session read's sandbox binding and
// returns its lifecycle state. A state bex does not know is refused as
// errStateUnknown, retried and never read as a dead sandbox. Exec
// configuration is checked after a terminated state, so a sandbox past its
// lifetime still reads as gone when exec is not configured.
func (s *Service) sessionSandboxState(ctx context.Context, workspaceID, sessionID, sandboxID string) (Status, error) {
	if !s.enabled() {
		return "", core.ErrSandboxesUnavailable
	}
	key, err := s.agentSessionKey(ctx, workspaceID)
	if err != nil {
		return "", err
	}
	sb, err := s.agentSessionSandbox(ctx, key, workspaceID, sessionID, sandboxID)
	if err != nil {
		return "", err
	}
	status, known := openSandboxStatus(sb.Status.State)
	switch {
	case !known:
		return "", errStateUnknown
	case status != StatusTerminated && !s.execEnabled():
		return "", core.ErrSandboxesUnavailable
	}
	return status, nil
}

// sessionExec runs one trusted Completer command in the session sandbox
// through the gateway and buffers its output up to limit.
func (s *Service) sessionExec(ctx context.Context, workspaceID, sessionID, sandboxID, command string) (ExecResult, error) {
	return s.systemExec(ctx, workspaceID, sandboxID, sessionID, []string{"/bin/sh", "-c", command})
}

// systemExec runs one trusted argv of bex-api's own in a sandbox and buffers
// its output up to limit: no caller-facing wrapper, record or activity.
func (s *Service) systemExec(ctx context.Context, ws, sandboxID, agentSessionID string, argv []string) (ExecResult, error) {
	resp, err := s.mintAndDial(ctx, ws, sandboxID, agentSessionID, "", argv)
	if err != nil {
		return ExecResult{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	return bufferExec(resp)
}

func (s *Service) agentSessionKey(ctx context.Context, workspaceID string) (string, error) {
	if !s.enabled() {
		return "", core.ErrSandboxesUnavailable
	}
	if s.Keys == nil {
		return "", nil
	}
	return s.Keys.WorkspaceKey(ctx, workspaceID)
}

// agentSessionKeyLookup is agentSessionKey without the mint: found is false
// for a workspace that has no key, and so no sandbox in OpenSandbox.
func (s *Service) agentSessionKeyLookup(ctx context.Context, workspaceID string) (key string, found bool, err error) {
	if !s.enabled() {
		return "", false, core.ErrSandboxesUnavailable
	}
	if s.Keys == nil {
		return "", true, nil
	}
	return s.Keys.SandboxKeyLookup(ctx, workspaceID)
}

func (s *Service) agentSessionSandbox(ctx context.Context, key, workspaceID, sessionID, sandboxID string) (osSandbox, error) {
	raw, err := s.Client.Get(ctx, key, sandboxID)
	if err != nil {
		if errors.Is(err, errOpenSandboxNotFound) {
			return osSandbox{}, sandboxNotFound(sandboxID)
		}
		return osSandbox{}, err
	}
	if !validOwnedSandbox(raw, workspaceID) || raw.Metadata[metadataAgentSession] != sessionID {
		return osSandbox{}, sandboxNotFound(sandboxID)
	}
	return raw, nil
}

// List returns the caller's workspace's sandboxes (tenant-key-scoped).
func (s *Service) List(ctx context.Context) ([]Sandbox, error) {
	if err := s.Authorize(ctx, core.RelCanView); err != nil {
		return nil, err
	}
	out, err := s.list(ctx, true, s.agentSessionGate(ctx))
	if err != nil {
		return nil, err
	}
	return out, s.nameOwners(ctx, out)
}

// list is List for a caller that has authorized the read; rules false leaves
// allow-list sandboxes' rules unread, a Kubernetes read each, for a caller
// that reads them for a page only. It leaves out every sandbox bound to an
// agent session that gate hides from the caller.
func (s *Service) list(ctx context.Context, rules bool, gate agentSessionGate) ([]Sandbox, error) {
	if !s.enabled() {
		return nil, core.ErrSandboxesUnavailable
	}
	key, err := s.workspaceKey(ctx)
	if err != nil {
		return nil, err
	}
	ws := s.WorkspaceOrDefault(ctx)
	creating, err := s.createsInFlight(ctx, ws)
	if err != nil {
		return nil, err
	}
	raw, err := s.Client.List(ctx, key)
	if err != nil {
		return nil, err
	}
	out := make([]Sandbox, 0, len(raw))
	kept := make([]osSandbox, 0, len(raw))
	ended := endedCreates(creating)
	visible := s.ownerCheck(ctx, ws)
	for _, r := range raw {
		if !validOwnedSandbox(r, ws) || ended[canonicalID(r)] {
			continue
		}
		if ok, err := visible(r.Metadata[metadataOwner]); err != nil {
			return nil, err
		} else if !ok {
			continue
		}
		if ok, err := gate.sees(r.Metadata[metadataAgentSession]); err != nil {
			return nil, err
		} else if ok {
			kept = append(kept, r)
			out = append(out, s.sandboxView(r))
		}
	}
	if err := s.withOriginImages(ctx, ws, kept, out); err != nil {
		return nil, err
	}
	if rules {
		var err error
		if out, err = s.withAllRules(ctx, ws, out); err != nil {
			return nil, err
		}
	}
	if out, err = s.withCreating(ctx, ws, out, creating, gate); err != nil {
		return nil, err
	}
	named, err := s.withNames(ctx, ws, out)
	if err != nil {
		return nil, err
	}
	return s.withGroups(ctx, ws, named)
}

// withAllRules fills every allow-list sandbox's rules. Each is one policy
// read; they run side by side so a list costs about one round trip, not one
// per sandbox.
func (s *Service) withAllRules(ctx context.Context, ws string, out []Sandbox) ([]Sandbox, error) {
	group, groupCtx := errgroup.WithContext(ctx)
	group.SetLimit(maxConcurrentRuleReads)
	for i := range out {
		group.Go(func() error {
			box, err := s.withRules(groupCtx, ws, out[i])
			out[i] = box
			return err
		})
	}
	if err := group.Wait(); err != nil {
		return nil, err
	}
	return out, nil
}

// withGroups fills each Render sandbox's group: the one it was created in, or
// the workspace's default for a sandbox with no binding (one created before
// groups existed). A workspace with such a sandbox gets its default group here
// if it has none yet. Agent-session sandboxes are not Render sandboxes and have
// no group.
func (s *Service) withGroups(ctx context.Context, workspace string, boxes []Sandbox) ([]Sandbox, error) {
	if s.Groups == nil || len(boxes) == 0 {
		return boxes, nil
	}
	members, err := s.Groups.SandboxGroupMembers(ctx, workspace)
	if err != nil {
		return nil, store.MapError(err)
	}
	var defaultID string
	for i := range boxes {
		if boxes[i].agentSession != "" {
			continue
		}
		if member, bound := members[boxes[i].ID]; bound {
			boxes[i].SandboxGroupID = member.GroupID
			continue
		}
		if defaultID == "" {
			def, err := s.defaultGroup(ctx, workspace)
			if err != nil {
				return nil, err
			}
			defaultID = def.ID
		}
		boxes[i].SandboxGroupID = defaultID
	}
	return boxes, nil
}

// AgentSessionStore reads agent sessions; *store.PGStore implements it.
type AgentSessionStore interface {
	GetAgentSession(ctx context.Context, id string) (store.AgentSession, error)
}

// NameStore is where Render sandbox names live; *store.PGStore implements it.
type NameStore interface {
	SetSandboxName(ctx context.Context, workspaceID, sandboxID, name string) error
	DeleteSandboxName(ctx context.Context, workspaceID, sandboxID string) error
	SandboxNames(ctx context.Context, workspaceID string) (map[string]string, error)
	PruneSandboxNames(ctx context.Context, workspaceID string, live []string) error
}

// withNames fills each sandbox's Render name.
func (s *Service) withNames(ctx context.Context, workspace string, boxes []Sandbox) ([]Sandbox, error) {
	if s.Names == nil || len(boxes) == 0 {
		return boxes, nil
	}
	names, err := s.Names.SandboxNames(ctx, workspace)
	if err != nil {
		return nil, err
	}
	for i := range boxes {
		if name, ok := names[boxes[i].ID]; ok {
			boxes[i].Name = &name
		}
	}
	return boxes, nil
}

// listFiltered is List narrowed by Render's status filter, newest first — the
// one helper the REST, GraphQL and MCP list adapters share, so all three apply
// the same default, order and refusals. Authorization runs before filter
// validation so unauthorized callers read the authorization's refusal instead
// of a 400 naming a bad filter.
func (s *Service) listFiltered(ctx context.Context, status []string, name, groupID string) ([]Sandbox, error) {
	return s.listFilteredRules(ctx, status, name, groupID, true)
}

// listFilteredRules is listFiltered; rules as for list.
func (s *Service) listFilteredRules(ctx context.Context, status []string, name, groupID string, rules bool) ([]Sandbox, error) {
	if rules {
		// Authorize before judging status or sandboxGroupId; the As seam
		// keeps the sandbox.List audit verb that List records.
		if err := s.authorizeList(ctx, "sandbox.List"); err != nil {
			return nil, err
		}
	}
	want, err := parseStatusFilter(status)
	if err != nil {
		return nil, err
	}
	if groupID != "" {
		if err := validateGroupID(groupID); err != nil {
			return nil, err
		}
		if err := s.requireGroups(); err != nil {
			return nil, err
		}
		// Render: "the group must belong to ownerId". A group of another
		// workspace is the same not-found as one that does not exist. It is
		// loaded before any sandbox is listed, so a refused list ensures no
		// default group (listing stamps legacy sandboxes into it), as a
		// refused create does.
		if _, err := s.storedGroup(ctx, groupID); err != nil {
			return nil, err
		}
	}
	// The ended sandboxes are gated as the live ones are (agentSessionGate).
	gate := s.agentSessionGate(ctx)
	out, err := s.list(ctx, rules, gate)
	if err != nil {
		return nil, err
	}
	// A sandbox whose create failed after its answer reads errored from its
	// record, in the default list as in status=errored (w22/m791); a terminated
	// one only when the filter names it.
	if want[StatusTerminated] || want[StatusErrored] || len(want) == 0 {
		endedBoxes, err := s.endedSandboxes(ctx, s.WorkspaceOrDefault(ctx), out, !want[StatusTerminated], gate)
		if err != nil {
			return nil, err
		}
		out = append(out, endedBoxes...)
	}
	out = filterStatuses(out, want)
	if groupID != "" {
		out = core.Filter(out, func(sb Sandbox) bool { return sb.SandboxGroupID == groupID })
	}
	if name != "" {
		// Render's exact-match name filter; names are not unique.
		out = core.Filter(out, func(box Sandbox) bool { return box.Name != nil && *box.Name == name })
	}
	if out, err = s.withSharedFilesystems(ctx, s.WorkspaceOrDefault(ctx), out); err != nil {
		return nil, err
	}
	if err := s.nameOwners(ctx, out); err != nil {
		return nil, err
	}
	slices.SortFunc(out, newestFirst)
	return out, nil
}

// newestFirst orders sandboxes as Render lists them (render.com/docs/sandboxes,
// read 2026-11-12: "Lists sandboxes in the specified workspace, newest
// first"). OpenSandbox lists oldest first. The id breaks a tie (ids are
// unique), so a cursor page is stable; a sandbox with no creation time sorts
// last.
func newestFirst(a, b Sandbox) int {
	switch {
	case a.CreatedAt == nil && b.CreatedAt != nil:
		return 1
	case a.CreatedAt != nil && b.CreatedAt == nil:
		return -1
	case a.CreatedAt != nil && !a.CreatedAt.Equal(*b.CreatedAt):
		return b.CreatedAt.Compare(*a.CreatedAt)
	}
	return strings.Compare(b.ID, a.ID)
}

// Get returns one sandbox's status. With no workspace named in ctx it acts in
// the sandbox's own workspace when the caller is a member there (w4/m172).
func (s *Service) Get(ctx context.Context, id string) (Sandbox, error) {
	box, _, err := s.getLive(ctx, id)
	if err != nil {
		return Sandbox{}, err
	}
	box, err = s.withExposedPorts(ctx, box)
	if err != nil {
		return Sandbox{}, err
	}
	// The sandbox's own workspace: the one getLive scoped the read to.
	out, err := s.withSharedFilesystems(ctx, box.Workspace, []Sandbox{box})
	if err != nil {
		return Sandbox{}, err
	}
	return s.nameOwner(ctx, out[0])
}

// getLive is Get, with the live sandbox it read: nil for one still being
// created or already ended.
func (s *Service) getLive(ctx context.Context, id string) (Sandbox, *osSandbox, error) {
	return s.getLiveAs(ctx, id, core.CurrentVerb(ctx))
}

// getLiveAs is getLive with the audit verb named by the caller, for a
// GraphQL adapter that authorizes before judging its time arguments: the
// verb the calling verb recorded, not the closure's frame.
func (s *Service) getLiveAs(ctx context.Context, id, verb string) (Sandbox, *osSandbox, error) {
	ctx, err := s.authorizeSandbox(ctx, id, verb, core.RelCanView)
	if err != nil {
		return Sandbox{}, nil, err
	}
	if !s.enabled() {
		return Sandbox{}, nil, core.ErrSandboxesUnavailable
	}
	key, err := s.workspaceKey(ctx)
	if err != nil {
		return Sandbox{}, nil, err
	}
	ws := s.WorkspaceOrDefault(ctx)
	raw, recorded, err := s.liveOrRecorded(ctx, key, ws, id)
	if err != nil || raw == nil {
		return recorded, nil, err
	}
	if err := s.agentSessionGate(ctx)(raw.Metadata[metadataAgentSession], id, core.KeyAgentsView); err != nil {
		return Sandbox{}, nil, err
	}
	boxes := []Sandbox{s.sandboxView(*raw)}
	if err := s.withOriginImages(ctx, ws, []osSandbox{*raw}, boxes); err != nil {
		return Sandbox{}, nil, err
	}
	box, err := s.withRules(ctx, ws, boxes[0])
	if err != nil {
		return Sandbox{}, nil, err
	}
	named, err := s.withNames(ctx, ws, []Sandbox{box})
	if err != nil {
		return Sandbox{}, nil, err
	}
	grouped, err := s.withGroups(ctx, ws, named)
	if err != nil {
		return Sandbox{}, nil, err
	}
	return grouped[0], raw, nil
}

// Suspend/Resume/Terminate are the lifecycle verbs; suspend/resume need operate,
// terminate needs create (delete) — matching the other resource features.
func (s *Service) Suspend(ctx context.Context, id string) error {
	return s.lifecycle(ctx, core.RelCanOperate, id, StatusSuspended, s.clientSuspend)
}
func (s *Service) Resume(ctx context.Context, id string) error {
	return s.lifecycle(ctx, core.RelCanOperate, id, StatusResuming, s.clientResume)
}
func (s *Service) Terminate(ctx context.Context, id string) error {
	err := s.lifecycle(ctx, core.RelCanCreate, id, StatusTerminated, s.clientTerminate)
	s.Metrics.observeTerminate(err)
	return err
}

func (s *Service) clientSuspend(ctx context.Context, key string, raw osSandbox) error {
	return s.Client.Suspend(ctx, key, raw.ID)
}
func (s *Service) clientResume(ctx context.Context, key string, raw osSandbox) error {
	return s.Client.Resume(ctx, key, raw.ID)
}
func (s *Service) clientTerminate(ctx context.Context, key string, raw osSandbox) error {
	if err := s.Client.Terminate(ctx, key, raw.ID); err != nil {
		return err
	}
	// Render finalizes a terminated sandbox's open executions.
	if s.Executions != nil {
		stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), executionStopTimeout)
		defer cancel()
		if err := s.Executions.StopOpenSandboxExecutions(stopCtx, raw.Metadata[metadataWorkspace], canonicalID(raw), s.Now()); err != nil {
			log.Printf("sandbox: stop executions of terminated %s: %v", canonicalID(raw), err)
		}
	}
	// A terminated allow-list sandbox's policy selects nothing any more; remove
	// it so the namespace does not accumulate them. Failure only leaks an inert
	// object, so it never fails the terminate.
	if s.SandboxEgress != nil && raw.Metadata[metadataEgress] == string(NetworkPolicyAllowList) {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), egressCleanupTimeout)
		defer cancel()
		if err := s.SandboxEgress.Delete(cleanupCtx, store.SandboxNamespace(raw.Metadata[metadataWorkspace]), canonicalID(raw)); err != nil {
			log.Printf("sandbox: remove allow-list policy of terminated %s: %v", canonicalID(raw), err)
		}
	}
	return nil
}

// endTerminated is what a terminate does after OpenSandbox accepted it, for a
// sandbox ended without a caller's lifecycle verb (its group was deleted,
// w2/m359): its slot, its meter and its record.
func (s *Service) endTerminated(ctx context.Context, workspace string, raw osSandbox) {
	s.releaseSlot(ctx, workspace, canonicalID(raw))
	raw.Status.State = string(StatusTerminated)
	s.recordEnded(ctx, workspace, raw) // before the meter's sample (settleCreated)
	s.Meter.Observe(ctx, raw)
	s.recordLifecycle(ctx, workspace, canonicalID(raw), LifecycleTerminated, systemCause)
}

// recordedLifecycle is a lifecycle verb on a sandbox only its record answers
// for: one still being created, or an ended one. It reports whether that was
// the whole verb (creatingLifecycle).
func (s *Service) recordedLifecycle(ctx context.Context, ws string, box Sandbox, phase Status) (bool, error) {
	switch {
	case box.Status == StatusCreating:
		return s.creatingLifecycle(ctx, ws, box, phase)
	case phase != StatusTerminated:
		return true, sandboxEndedError(box)
	case box.Status == StatusErrored:
		// Render: terminate is idempotent, 204 from any state; an errored
		// sandbox reads terminated from then on.
		s.terminateErrored(ctx, ws, box)
	}
	return true, nil
}

// lifecycleTarget is the live sandbox a lifecycle verb acts on, or nil when its
// record alone answered the verb (recordedLifecycle). A terminate that found
// the create no longer in flight looks the sandbox up again. A create never
// starts over, so that lookup finds it live or ended.
func (s *Service) lifecycleTarget(ctx context.Context, key, ws, id string, phase Status) (*osSandbox, error) {
	for {
		live, recorded, err := s.liveOrRecorded(ctx, key, ws, id)
		if err != nil {
			return nil, err
		}
		session := recorded.agentSession
		if live != nil {
			session = live.Metadata[metadataAgentSession]
		}
		// An agent session's sandbox answers a lifecycle verb only to a caller
		// that may manage the session (w33/m974), live or recorded, before
		// anything about its state.
		if err := s.agentSessionGate(ctx)(session, id, core.KeyAgentsManage); err != nil {
			return nil, err
		}
		if live != nil {
			return live, nil
		}
		if done, err := s.recordedLifecycle(ctx, ws, recorded, phase); done || err != nil {
			return nil, err
		}
	}
}

func (s *Service) lifecycle(ctx context.Context, relation, id string, phase Status, op func(context.Context, string, osSandbox) error) error {
	ctx, err := s.scopeSandbox(ctx, "", id)
	if err != nil {
		return err
	}
	if err := s.Authorize(ctx, relation); err != nil {
		return err
	}
	if !s.enabled() {
		return core.ErrSandboxesUnavailable
	}
	key, err := s.workspaceKey(ctx)
	if err != nil {
		return err
	}
	ws := s.WorkspaceOrDefault(ctx)
	live, err := s.lifecycleTarget(ctx, key, ws, id, phase)
	if err != nil || live == nil {
		return err
	}
	raw := *live
	s.observeLifecycle(ctx, ws, raw)
	phaseAt := s.Now()
	undoAdmission := func() {}
	if phase == StatusResuming {
		// Generic retained sandboxes and agent-session sandboxes share this
		// trusted seam; the billing decision must be made immediately before the
		// provider resume, not only in an outer REST/GraphQL adapter.
		if err := s.RequireResumeBilling(ctx, ws, true); err != nil {
			return err
		}
		// A resume needs a free slot in the sandbox's group, like the implicit one
		// an exec starts (resumeForActivity).
		var groupID string
		if groupID, undoAdmission, err = s.admitResume(ctx, key, ws, raw); err != nil {
			return err
		}
		if err := s.beforeResume(ctx, key, ws, raw, groupID); err != nil {
			undoAdmission()
			return err
		}
	}
	if phase == StatusSuspended {
		switch status := mapOpenSandboxStatus(raw.Status.State); status {
		case StatusSuspending, StatusSuspended:
			// Render: suspend-sandbox answers 202 when the sandbox is already
			// suspending or suspended (round 9, w4/m596 t003).
			return nil
		case StatusRunning:
		default:
			if raw.Status.State != "" {
				return core.NewConflictError(CodeSandboxNotRunning,
					fmt.Sprintf("sandbox %s is %s, not running", canonicalID(raw), status),
					map[string]any{"id": canonicalID(raw), "status": string(status)})
			}
		}
		if err := s.beforeSuspend(ctx, key, raw); err != nil {
			return err
		}
	}
	if err := op(ctx, key, raw); err != nil {
		undoAdmission()
		switch {
		case errors.Is(err, errOpenSandboxNotFound):
			return sandboxNotFound(id)
		case errors.Is(err, errOpenSandboxConflict):
			if phase == StatusSuspended {
				return core.NewConflictError(CodeSandboxNotRunning,
					fmt.Sprintf("sandbox %s is %s, not running", canonicalID(raw), mapOpenSandboxStatus(raw.Status.State)),
					map[string]any{"id": canonicalID(raw), "status": string(mapOpenSandboxStatus(raw.Status.State))})
			}
			return core.NewConflictError("SANDBOX_LIFECYCLE_CONFLICT",
				fmt.Sprintf("sandbox %s is %s; wait for it to settle and retry", id, mapOpenSandboxStatus(raw.Status.State)),
				map[string]any{"id": id, "status": string(mapOpenSandboxStatus(raw.Status.State))})
		}
		return err
	}
	if phase == StatusResuming && idleTracked(raw) {
		// A resumed sandbox restarts its runtime timeout and its idle window,
		// and any idle-sweeper claim on it is spent.
		s.afterResume(ctx, key, raw)
		s.touchActivity(ctx, ws, raw.ID)
		s.clearSuspendClaim(ctx, ws, raw.ID)
	}
	if idleTracked(raw) {
		switch phase {
		case StatusSuspended:
			s.afterSuspend(ctx, raw)
			// A suspended sandbox holds no slot.
			s.clearSlotLease(ctx, ws, canonicalID(raw))
		case StatusTerminated:
			s.releaseSlot(ctx, ws, canonicalID(raw))
		}
	}
	raw.Status.State = string(phase)
	if phase == StatusTerminated {
		s.recordEnded(ctx, ws, raw) // before the meter's sample (settleCreated)
	}
	s.Meter.Observe(ctx, raw)
	if idleTracked(raw) {
		if phase == StatusTerminated {
			phaseAt = s.Now()
		}
		s.recordLifecycleAt(ctx, ws, canonicalID(raw), phaseLifecycle[phase], manualCause(ctx), phaseAt)
	}
	if phase == StatusTerminated && s.SessionEgress != nil {
		if sessionID := raw.Metadata[metadataAgentSession]; sessionID != "" {
			if err := s.SessionEgress.Delete(ctx, store.SandboxNamespace(ws), sessionID); err != nil {
				return fmt.Errorf("delete terminated session egress policy: %w", err)
			}
		}
	}
	return nil
}
