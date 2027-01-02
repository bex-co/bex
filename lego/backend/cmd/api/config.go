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

package main

import (
	"errors"
	"fmt"
	"maps"
	"net"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"k8s.io/apimachinery/pkg/util/validation"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/agentsessions"
	"github.com/bex-co/bex/lego/backend/internal/api"
	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/audit"
	"github.com/bex-co/bex/lego/backend/internal/billing"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/highegress"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/logs"
	pushtransport "github.com/bex-co/bex/lego/backend/internal/notifications/push"
	"github.com/bex-co/bex/lego/backend/internal/objectstorage"
	"github.com/bex-co/bex/lego/backend/internal/objectstorage/publichost"
	"github.com/bex-co/bex/lego/backend/internal/oidcissuer"
	"github.com/bex-co/bex/lego/backend/internal/postgres"
	"github.com/bex-co/bex/lego/backend/internal/registryread"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
	"github.com/bex-co/bex/lego/backend/internal/sessionegress"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/usage"
	"github.com/bex-co/bex/lego/backend/internal/webhooks"
	"github.com/bex-co/bex/lego/types/netutil"
)

// Config is every environment-derived value bex-api runs on, parsed and
// validated by loadConfig BEFORE main performs any irreversible side effect
// (store.Migrate, background loops, the listeners). Before this existed,
// main.go interleaved env parsing with startup: migrations had already run and
// workers were already started when a later parse could still log.Fatalf, so a
// typo'd knob crashlooped the pod repeating migrations and partial serving on
// every restart (.pm/w1/070.md). cmd/ is the only env reader — packages under
// internal/ receive values, never call os.Getenv.
//
// Fields gated behind a feature (Stripe, dunning, OpenSandbox)
// are parsed only when their gate is on, exactly as the inline reads they
// replaced were: a deployment with a stale, malformed value for an inert
// feature keeps starting.
type Config struct {
	// Core surface.
	APIAddr      string // BEX_API_ADDR, default ":8090"
	Namespace    string // BEX_API_NAMESPACE, default "default"
	CPDBURI      string // BEX_CP_DB_URI, required: the control plane's database
	DashboardURL string
	CORSOrigin   string
	// BEX_BASE_DOMAIN names custom-domain DNS targets `<app>.<base>`
	// (docs/ADR005-custom-domain.md); unset falls back to deriving the platform
	// host from an App's status URLs.
	BaseDomain string
	// BEX_RESERVED_DOMAINS replaces the zones no tenant may claim a custom
	// domain at or under; unset reserves each platform host's registrable
	// domain other than BEX_BASE_DOMAIN's (docs/ADR005-custom-domain.md).
	ReservedDomains []string
	// BEX_ACME_DELEGATION_ZONE is the DNS zone a wildcard custom domain's
	// `_acme-challenge` CNAME points into (`<slug>.<zone>`), where cert-manager
	// answers its DNS-01 challenge (w4/m326, docs/ADR005-custom-domain.md). It
	// must host nothing else. Unset: wildcard custom domains are refused.
	ACMEDelegationZone string
	// BEX_EDGE_IPV4 is the committed public IPv4 of the tenant edge: an apex
	// custom domain's A-record fallback names it for a registrar without
	// ALIAS, ANAME or CNAME flattening, as Render names `216.24.57.1`
	// (docs/ADR005-custom-domain.md, w4/740). Production sets the Terraform
	// load balancer's address (output traefik_load_balancer_ipv4). Unset: no
	// A-record fallback is shown. Not a public IPv4: startup is refused.
	EdgeIPv4 string
	// BEX_MCP_EGRESS_IPS is Render's MCP_EGRESS_IPS (render-mcp-server #301,
	// w37/m944): the comma-separated addresses the MCP server would connect to
	// databases from. Set, query_render_postgres refuses a database whose IP
	// allowlist, or its environment's or workspace's, misses any of them and
	// names the missing /32 or /128 blocks, as Render's hosted server does.
	// bex-api queries in-cluster and never connects from them, so an address
	// here is only the entry that admits MCP. Production names its edge load
	// balancer's IPv4, which no connection starts from. Unset, only an empty
	// allowlist is refused. Anything but distinct plain IPv4 or IPv6 addresses
	// refuses startup, as Render's server does.
	MCPEgressIPs []netip.Addr
	// BEX_PUBLIC_IMAGE_REGISTRIES ("true" unless "false") accepts images from
	// any public registry, as on Render (w5/171). A cluster whose nodes do not
	// all carry the containerd link-local deny yet pins it false.
	PublicImageRegistries bool
	// BEX_IMAGE_PLATFORM is the hosting node pool's image platform, the
	// operator's own setting: the image check before create (w1/m673) wants
	// what a deploy will resolve. Unset is linux/amd64 (production); the arm64
	// local cluster sets linux/arm64. Any other value refuses startup.
	ImagePlatform v1.Platform
	// BEX_IMAGE_REGISTRY_PROXY_URL is the optional cluster-internal HTTP CONNECT
	// proxy (http://bex-image-pull-proxy.bex-system.svc.cluster.local:3128 in
	// production, ADR125 D12, w4/m717) through which isDeployableImage reads
	// external OCI registries so checks leave from the published outbound IPs.
	// Unset keeps direct dialing through GuardedTransport.
	ImageRegistryProxyURL string
	RouterURL             string
	RouterSecret          string
	// BEX_REGION is the platform's placement, which sandboxes read back
	// (api.Deps.Region). Empty is honestly omitted.
	Region       string
	APIPublicURL string // BEX_API_PUBLIC_URL (deploy-hook base URL)
	// OIDCIssuerURL (BEX_OIDC_ISSUER_URL) is the Managed OIDC issuer origin,
	// https://oidc.bex.co in production (docs/ADR116-managed-oidc.md D2): each
	// workspace's issuer is <origin>/<tea-…>. It needs the control-plane store,
	// which holds the signing key set. Unset leaves the issuer off.
	OIDCIssuerURL string
	SSHHost       string
	// ADR047 D2 / m33: the gateway-shared HMAC secret for sandbox exec and the
	// internal mint verbs.
	SandboxExecSecret string
	// w1/m53 + w1/m65 F13, w10/m1104: gate accepting an invite on a
	// Kratos-verified email. Secure by DEFAULT (true); BEX_REQUIRE_VERIFIED_INVITE_EMAIL=0
	// only for local dev without a verification UX (docs/ADR024-members.md).
	RequireVerifiedInviteEmail bool
	// RequireVerifiedEmail gates every human caller on a Kratos-verified email
	// (ADR075 D8 revision, w2/m168). Secure by DEFAULT (true);
	// BEX_REQUIRE_VERIFIED_EMAIL=0 only for a local stack without a courier.
	RequireVerifiedEmail bool

	// Push transports (ADR048): validated at construction in main, which runs
	// before any side effect.
	PushProvider           string
	ExpoPushAccessToken    string
	ExpoPushURL            string
	WebPushVAPIDPublicKey  string
	WebPushVAPIDPrivateKey string
	WebPushSubscriber      string

	// Observability sources (docs/ADR010-observability.md).
	LokiURL string
	PromURL string

	// Auth (docs/ADR012-auth.md).
	HydraAdminURL  string
	KratosURL      string
	KratosAdminURL string
	OpenFGAURL     string
	OpenFGAToken   string
	OAuthIssuer    string
	OAuthResource  string
	// w1/m67 F1: narrow the empty-audience token exception to bex-provisioned
	// OAuth clients. Opt-in — see the F6 warning loadConfig emits when off.
	OAuthRequireAudience bool
	// BEX_OAUTH_PLATFORM_CLIENTS is the operator-owned comma-separated registry
	// of platform client IDs. It is deliberately outside Hydra client records.
	OAuthPlatformClients []string
	OAuthAPIScope        string

	// Ops-workspace pin (docs/ADR088-platform-observability-ui.md §4). The
	// workspace id alone arms the lifecycle guards (delete/suspend refusal,
	// invite seat/plan-gate exemption); the internal ops-role verb on the
	// cluster-internal listener additionally needs the static bearer — either
	// unset leaves that route unregistered (the internal mux's normal 404).
	OpsWorkspace string // BEX_OPS_WORKSPACE — the pinned tea-* ops workspace id
	OpsRoleToken string // BEX_OPS_ROLE_TOKEN — static bearer for the ops-role verb
	// KratosSettingsGuardToken (BEX_KRATOS_SETTINGS_GUARD_TOKEN) is the bearer
	// Kratos's settings web hook presents to the Google-login settings guard
	// (internal/settingsguard, w7/m465). Unset leaves the verb unmounted.
	KratosSettingsGuardToken string

	// Tenant secrets (docs/ADR013-secrets.md).
	OpenBaoURL string
	// BEX_OPENBAO_JWT_PATH overrides the pod's projected ServiceAccount token
	// path so bex-api can run off-cluster (local dev, scripts/secrets-verify.sh).
	OpenBaoJWTPath string

	// GitHub App (docs/ADR026-github-integration.md). Key parse happens at
	// construction in wireGitHubApp, before any side effect.
	GitHubAppID           string
	GitHubAppPrivateKey   string
	GitHubAppSlug         string
	GitHubAppClientID     string
	GitHubAppClientSecret string
	// Slack app for Connect Slack (w6/m1034). Unset leaves the Slack
	// destination unavailable. SlackOAuthBaseURL is dev-only: refused on the
	// default control plane.
	SlackClientID     string
	SlackClientSecret string
	SlackOAuthBaseURL string

	// Invite delivery (w4/m12): the same SMTP relay Kratos's courier uses.
	SMTPAddr     string
	SMTPFrom     string
	SMTPUsername string
	SMTPPassword string

	// Billing (w7/m47–m50, ADR040/ADR046/ADR075). Stripe secondary knobs are
	// parsed only when the gate (BEX_STRIPE_SECRET_KEY) is on, keeping a
	// deployment with stale BEX_STRIPE_* values completely inert.
	RequirePaymentMethod        paymentMethodMode
	StripeSecretKey             string
	StripeEpoch                 time.Time
	StripeEnabled               bool
	StripePublishableKey        string
	StripeAPIURL                string
	StripeCompCouponID          string
	StripePortalConfigurationID string
	StripeTaxCode               string
	StripeTaxBehavior           string
	// StripeAgentModelMeter (BEX_STRIPE_AGENT_MODEL_METER=1) says the Stripe
	// catalog carries the agent_model_cost_microusd Price (ADR091 D3). Unset,
	// that meter is held: off every Subscription and pending in the outbox.
	StripeAgentModelMeter bool
	// StripeCustomDomainMeter (BEX_STRIPE_CUSTOM_DOMAIN_METER=1) says the
	// Stripe catalog carries the custom_domain_hours Price (docs/ADR030 §16).
	// Unset, that meter is held: off every Subscription and its
	// custom_domain_seconds rows pending in the outbox.
	StripeCustomDomainMeter bool
	// StripePlanFeeStart (BEX_STRIPE_PLAN_FEE_START, RFC 3339) is the instant
	// the Pro and Scale plans' monthly fees go live (w4/m689, docs/ADR030 §2):
	// from it a new subscriber is charged at once and a workspace already on the
	// plan 30 days after its notice. Zero, the default, charges no plan fee.
	StripePlanFeeStart time.Time
	StripeSealHours    int
	StripeSealHoursSet bool
	// StripeExportSettled (BEX_STRIPE_EXPORT_SETTLED) sends a usage row once
	// settled, minutes after its hour (on), stamps when it would have (shadow),
	// or waits for the 48-hour ceiling (off, the default; w2/m1204).
	StripeExportSettled     billing.SettledMode
	StripeDunningEnabled    bool
	StripeGracePeriod       time.Duration
	StripeReconcileInterval time.Duration
	StripeWebhookSecret     string

	// Control plane (w1/m2).
	CPAppsNamespace                  string        // BEX_CP_APPS_NAMESPACE, falls back to Namespace
	CPResync                         time.Duration // valid only when CPResyncSet
	CPResyncSet                      bool
	CPToken                          string
	CPAddr                           string // BEX_CP_ADDR, default ":8091"
	CPIdentity                       string // validated as a Kubernetes label value (ADR043 D9)
	CPPrunePaused                    bool   // BEX_CP_PRUNE_PAUSED: both prunes delete nothing (w10/m778)
	SandboxPodSecurity               string // BEX_SANDBOX_POD_SECURITY: "", baseline or privileged (w9/m1116)
	BuildNamespace                   string
	KpackNamespace                   string // BEX_KPACK_BUILD_NAMESPACE, "" being BuildNamespace
	UsageRetention                   int    // BEX_USAGE_RETENTION_MONTHS; valid only when UsageRetentionSet
	UsageRetentionSet                bool
	AuditRetention                   int // BEX_AUDIT_RETENTION_DAYS; valid only when AuditRetentionSet
	AuditRetentionSet                bool
	AuditEventRetention              int // BEX_AUDIT_EVENT_RETENTION_DAYS; valid only when AuditEventRetentionSet
	AuditEventRetentionSet           bool
	WebhookBackoff                   []time.Duration // BEX_WEBHOOK_BACKOFF (dev/verification knob)
	WebhookRetention                 int             // BEX_WEBHOOK_RETENTION_DAYS (w1/m67 F3)
	WebhookKeep                      int             // BEX_WEBHOOK_RETENTION_KEEP
	MaxWebhookDeliveriesPerWorkspace int

	// Git webhooks (codex round-8 #9: replay protection needs the durable store).
	WebhookSecret       string
	GitHubWebhookSecret string

	// Hosted agent sandboxes + sessions (ADR042/ADR047/ADR059/ADR062).
	AgentModelProxyURL string
	OpenSandboxURL     string
	// Dev-only model route (ADR090): BEX_AGENT_DEV_MODEL_ROUTE=openrouter
	// points the claude profile at OpenRouter with BEX_AGENT_DEV_MODEL. Refused
	// unless BEX_CP_IDENTITY names a non-production control plane.
	AgentDevModelRoute string
	AgentDevModel      string
	// PLATFORM model route (ADR090, production-capable):
	// BEX_AGENT_PLATFORM_MODEL_ROUTE=openrouter runs the claude profile of every
	// workspace without its own model key on OpenRouter with the
	// platform-owned BEX_AGENT_PLATFORM_MODEL_KEY, each session pinned to the
	// catalog model it chose: BEX_AGENT_PLATFORM_MODEL (the default) or one of
	// the comma-separated BEX_AGENT_PLATFORM_MODELS (w10/m516). A missing key
	// disables the route (warning) instead of failing startup.
	// AgentPlatformModelKey is a secret: never log or print it (or this
	// struct).
	AgentPlatformModelRoute string
	AgentPlatformModel      string
	AgentPlatformModels     string
	AgentPlatformModelKey   string
	// AgentPlatformMetaKey (BEX_AGENT_PLATFORM_META_KEY, a secret: never log
	// it) runs the platform-only muse profile on Meta's API in every
	// workspace (ADR108); empty ⇒ muse is
	// offered nowhere. AgentMetaRouteMaxSessions
	// (BEX_AGENT_META_ROUTE_MAX_SESSIONS) caps live muse sessions across every
	// workspace on that one key; 0 ⇒ the service default.
	AgentPlatformMetaKey      string
	AgentMetaRouteMaxSessions int
	// Derived from AgentModelProxyURL's origin (ADR062) so egress narrowing and
	// the agentsessions Service always agree on the port; validated only when
	// the OpenSandbox leg is on, like the inline parse it replaced.
	ModelProxyPort uint16
	// AgentEgressProxyURL (BEX_AGENT_EGRESS_PROXY_URL) is the gateway egress
	// proxy origin full-tier sandboxes use (w10/m19); empty uses the in-cluster
	// default on :8085. EgressProxyPort is derived from it so the session
	// policy and the sandbox's HTTPS_PROXY always agree on the port.
	AgentEgressProxyURL     string
	EgressProxyPort         uint16
	SandboxImage            string
	AgentSessionImage       string
	AgentSetupRegistries    string
	SandboxExecURL          string
	SandboxBrokerURL        string
	SandboxBrokerCACertPath string
	SandboxBrokerCACertURL  string
	// SandboxPortsResolveAddr (BEX_SANDBOX_PORTS_RESOLVE_ADDR) is the listener
	// the sandbox-ports edge asks where a public sandbox port goes (w22/m937,
	// ADR104 § Ports and public URLs). It is a port of its own so the Cilium
	// policy that admits only the edge's identity covers it and nothing else.
	SandboxPortsResolveAddr string
	// SandboxPortsDomain is the domain a sandbox port's host is a label of
	// (BEX_SANDBOX_PORTS_DOMAIN, else BEX_BASE_DOMAIN; w22/m939), where the
	// ports verbs print a port's URL. The edge's route serves the same one.
	SandboxPortsDomain string

	// SFSAgentURL is the shared filesystem store's agent
	// (BEX_SFS_AGENT_URL, w6/m888 t004; production
	// http://sfs-store.bex-sfs.svc:8080). Unset, a sandbox create that mounts
	// a shared filesystem answers 503 SHARED_FILESYSTEMS_UNAVAILABLE and
	// everything else works.
	SFSAgentURL string

	ShellTicketSecret      string
	ShellWSURL             string
	AgentSessionGatewayURL string
	AgentGitProxyURL       string
	AgentSandboxIdleTTL    time.Duration
	// AgentInterruptRetention is how long a turn's kept disk is kept for the
	// session's next message, whatever ended the turn
	// (BEX_AGENT_INTERRUPT_RETENTION, ADR047 D12, w10/m491); 0 keeps nothing.
	AgentInterruptRetention time.Duration
	AgentTurnTimeout        time.Duration
	// AgentTurnIdleTimeout bounds how long one turn may go without progress
	// (BEX_AGENT_TURN_IDLE_TIMEOUT); AgentTurnTimeout is its ceiling.
	AgentTurnIdleTimeout time.Duration
	// AgentToolCallTimeout bounds how long one tool call may pause the idle
	// bound (BEX_AGENT_TOOL_CALL_TIMEOUT).
	AgentToolCallTimeout time.Duration
	// AgentStatusRetryWindow is how long the Completer's status reads may keep
	// failing transiently before a session fails
	// (BEX_AGENT_STATUS_RETRY_WINDOW).
	AgentStatusRetryWindow time.Duration
	// FreeInstanceHours is the monthly Free instance-hours allowance per
	// workspace (BEX_FREE_INSTANCE_HOURS, w8/m139); 0 means Render's 750.
	FreeInstanceHours float64
	// CrashLoopSuspendAfter is how long a service must fail to start and become
	// healthy before it is suspended (BEX_CRASHLOOP_SUSPEND_AFTER, w2/m253);
	// 0 means Render's 24h.
	CrashLoopSuspendAfter time.Duration
	// FreeHighEgressBytes is the traffic a Free web service may send to the
	// public internet in a rolling day before it is suspended
	// (BEX_FREE_HIGH_EGRESS_BYTES, w5/m777); 0 means 10 GiB.
	FreeHighEgressBytes int64

	AgentMaxLiveSandboxesPerWorkspace int
	// Sandbox groups (w22/m311): the group cap per workspace, the ceiling and
	// default of a group's concurrency limit, and a ceiling on the plan's cap on
	// active sandboxes across a workspace's groups (w7/069). 0 disables each; the
	// plan's cap applies whatever the ceiling.
	SandboxMaxGroupsPerWorkspace int
	SandboxMaxGroupConcurrency   int
	SandboxMaxActivePerWorkspace int
	// The storage meter's registry reader (w22/m313, ADR023 § Sandbox snapshot
	// storage): the in-cluster Zot that holds suspended sandboxes' images, a
	// read-only credential scoped to the snapshot prefix, and the controller's
	// repository layout. An empty URL turns sizing off.
	SandboxSnapshotRegistryURL string
	// SandboxMaxStorageGBPerWorkspace caps the image bytes a workspace's
	// suspended sandboxes retain, in decimal GB (ADR104 D11). 0, the default,
	// is no cap, as on Render (w4/855); a set value is the operator's own bound.
	// The GC credential, with the delete action on the snapshot prefix, turns
	// on deleting a gone sandbox's images.
	SandboxMaxStorageGBPerWorkspace int
	// SandboxImportPlatformBudgetGB bounds the imported sandbox image bytes of
	// every workspace together, stored and in flight, in decimal GB (0
	// disables); one workspace may hold a quarter of it. The default sits
	// below the shared Zot volume (deploy/gitops/base/zot.yaml, 100Gi), which
	// suspended sandboxes' snapshots share, uncounted here (w5/m383).
	SandboxImportPlatformBudgetGB int
	// SandboxMaxSnapshotsPerGroup caps the snapshots one sandbox group holds,
	// and SandboxSnapshotCapturesInFlight the captures one workspace may have
	// creating at once (bex's own bounds, ADR104 D4 and D11; 0 disables each).
	SandboxMaxSnapshotsPerGroup     int
	SandboxSnapshotCapturesInFlight int
	// SandboxSnapshotRegistrySecret ("<namespace>/<name>") names the Secret the
	// operator mints with the meter's two Zot users; bex-api reads it instead of
	// the user and password variables, which stay as an override for a registry
	// the operator does not manage. With the Secret, a gone sandbox's images are
	// deleted with its reaper user.
	SandboxSnapshotRegistrySecret string
	SandboxSnapshotRegistryGCUser string
	SandboxSnapshotRegistryGCPass string
	// SandboxOrphanSweepSandboxes is what the orphan sweep does with a rootfs
	// image no owner claims in a workspace that exists (ADR130 D2): report
	// (the default) or delete (BEX_SANDBOX_ORPHAN_SWEEP_SANDBOXES).
	SandboxOrphanSweepSandboxes        sandbox.SandboxSweepMode
	SandboxSnapshotRegistryUser        string
	SandboxSnapshotRegistryPassword    string
	SandboxSnapshotRepoPrefix          string
	SandboxSnapshotContainer           string
	MaxBlueprintGroupings              int
	ImageCompatibilityWorkspaces       map[string]bool
	PrivateImagePortsDisabled          bool
	OutboundIPs                        []string
	MaxEnvGroupsPerWorkspace           int
	MaxGitConnectionsPerWorkspace      int
	MaxWorkspacesPerGitInstallation    int
	MaxRegistryCredentialsPerWorkspace int
	MaxCustomDomainsPerService         int
	MaxCustomDomainsPerWorkspace       int

	// Disk snapshots (docs/ADR082-persistent-disks.md D5).
	DiskSnapshot apps.S3DiskSnapshotConfig
	// AgentAttachments is the ADR095 attachments bucket; unset ⇒ attachments
	// are unavailable.
	AgentAttachments agentsessions.S3AttachmentConfig
	// ObjectStorage is bex-api's Wasabi credential for object storage (ADR112
	// D9): the only object-storage setting that is an environment variable.
	// Endpoints, buckets, regions and caps are constants in internal/objectstorage.
	// Unset ⇒ the object routes answer "not offered".
	ObjectStorage objectstorage.Credentials
	// ObjectGatewayToken is the bearer objectgw presents on bex-api's internal
	// listener (ADR112 D4, D9): BEX_OBJECT_STORAGE_GATEWAY_TOKEN. Unset ⇒ the
	// gateway's two verbs are not mounted and public buckets are never served.
	ObjectGatewayToken string

	// Serving knobs.
	//
	// PprofAddr (BEX_PPROF_ADDR) is where net/http/pprof listens, on a server
	// of its own (w22/m1089); unset serves none. pprof is unauthenticated, so
	// anything but a loopback IP and a port refuses startup: in a pod, only
	// `kubectl port-forward` reaches loopback.
	PprofAddr                    string
	MaxBodyBytes                 int64
	MaxQueryHours                int
	MaxSSEConns                  int64
	MaxSSEConnsPerSubject        int
	MaxSSEConnsPerWorkspace      int
	MCPListenCaps                core.StreamCaps
	BlueprintStreamCaps          core.StreamCaps
	LogStreamRevalidateInterval  time.Duration
	TrustedProxies               core.TrustedProxies
	RateLimitRPM                 float64
	RateLimitBurst               int
	DeviceRateRPM                float64
	DeviceRateBurst              int
	WebhookRateRPM               float64
	WebhookRateBurst             int
	DeployHookLookupRPM          float64
	DeployHookLookupBurst        int
	AuthFailureRPM               float64
	AuthFailureBurst             int
	AuthMaxInflight              int
	AuthMaxInflightPerCredential int
}

// loadConfig parses and validates the complete environment contract. It is
// pure over getenv/now/args (table-testable), collects every fatal problem
// instead of dying on the first, and returns startup warnings for main to log
// once. No side effects happen until it has returned nil error.
func loadConfig(getenv func(string) string, now time.Time, args []string) (*Config, []string, error) {
	p := &parser{getenv: getenv}
	cfg := &Config{}

	p.command(args)
	cfg.CPDBURI = getenv("BEX_CP_DB_URI")
	if cfg.CPDBURI == "" {
		p.errorf("BEX_CP_DB_URI is unset: bex-api keeps every workspace, service, membership and audit row in its control-plane database (docs/ADR003-control-plane.md) and serves nothing without it. Set it to that Postgres database's connection string")
	}

	p.coreSurface(cfg)

	// Push transports.
	cfg.PushProvider = getenv("BEX_PUSH_PROVIDER")
	cfg.ExpoPushAccessToken = getenv("BEX_EXPO_PUSH_ACCESS_TOKEN")
	cfg.ExpoPushURL = getenv("BEX_EXPO_PUSH_URL")
	cfg.WebPushVAPIDPublicKey = getenv("BEX_WEBPUSH_VAPID_PUBLIC_KEY")
	cfg.WebPushVAPIDPrivateKey = getenv("BEX_WEBPUSH_VAPID_PRIVATE_KEY")
	cfg.WebPushSubscriber = p.str("BEX_WEBPUSH_SUBSCRIBER", pushtransport.DefaultSubscriber)

	// Observability.
	cfg.LokiURL = getenv("BEX_LOKI_URL")
	cfg.PromURL = getenv("BEX_PROM_URL")

	p.auth(cfg)

	// Secrets.
	cfg.OpenBaoURL = getenv("BEX_OPENBAO_URL")
	cfg.OpenBaoJWTPath = getenv("BEX_OPENBAO_JWT_PATH")

	// GitHub App.
	cfg.GitHubAppID = getenv("BEX_GITHUB_APP_ID")
	cfg.GitHubAppPrivateKey = getenv("BEX_GITHUB_APP_PRIVATE_KEY")
	cfg.GitHubAppSlug = getenv("BEX_GITHUB_APP_SLUG")
	cfg.GitHubAppClientID = getenv("BEX_GITHUB_APP_CLIENT_ID")
	cfg.GitHubAppClientSecret = getenv("BEX_GITHUB_APP_CLIENT_SECRET")

	// Slack app (w6/m1034). The OAuth base override points the install at a
	// fake Slack on a dev control plane and is refused on production's.
	cfg.SlackClientID = getenv("BEX_SLACK_CLIENT_ID")
	cfg.SlackClientSecret = getenv("BEX_SLACK_CLIENT_SECRET")
	cfg.SlackOAuthBaseURL = strings.TrimSpace(getenv("BEX_SLACK_OAUTH_BASE_URL"))
	// The client ID is a setting; the secret is what turns Connect Slack on.
	if cfg.SlackClientID == "" && cfg.SlackClientSecret != "" {
		p.errorf("BEX_SLACK_CLIENT_SECRET is set without BEX_SLACK_CLIENT_ID")
	}

	// SMTP.
	cfg.SMTPAddr = getenv("BEX_SMTP_ADDR")
	cfg.SMTPFrom = getenv("BEX_SMTP_FROM")
	cfg.SMTPUsername = getenv("BEX_SMTP_USERNAME")
	cfg.SMTPPassword = getenv("BEX_SMTP_PASSWORD")

	// Payment gate (ADR046/ADR075 D7): validated up front regardless of mode,
	// as before.
	mode, err := paymentMethodGate(getenv)
	p.err(err)
	cfg.RequirePaymentMethod = mode
	if v := strings.TrimSpace(getenv("BEX_REQUIRE_PAYMENT_METHOD")); err == nil && mode == paymentMethodOff && v != "" && v != "0" {
		p.warnf("WARNING: BEX_REQUIRE_PAYMENT_METHOD=%s is not enforced: there is no Stripe key, so nothing is billed and nobody can add a payment method", v)
	}

	p.controlPlane(cfg, now)
	// The cluster-internal listener: the control plane's API and the ADR088
	// ops-role verb.
	cfg.CPAddr = p.str("BEX_CP_ADDR", ":8091")
	cfg.BuildNamespace = getenv("BEX_BUILD_NAMESPACE")
	cfg.KpackNamespace = getenv("BEX_KPACK_BUILD_NAMESPACE")

	// Git webhook secrets (codex round-8 #9: each delivery's replay claim is
	// durable in the control-plane store).
	cfg.WebhookSecret = getenv("BEX_WEBHOOK_SECRET")
	cfg.GitHubWebhookSecret = getenv("BEX_GITHUB_WEBHOOK_SECRET")

	p.hostedSandboxes(cfg)

	p.agentSessions(cfg)
	p.sandboxLimits(cfg)
	// Round-11 #3, ADR075 §2, codex-security geyRc8 F1 + round 18 quotas.
	cfg.MaxEnvGroupsPerWorkspace = p.zeroableInt("BEX_MAX_ENV_GROUPS_PER_WORKSPACE", 100)
	cfg.MaxGitConnectionsPerWorkspace = p.zeroableInt("BEX_MAX_GIT_CONNECTIONS_PER_WORKSPACE", 10)
	// ADR078 §2 (N:N): the mirror of the cap above — how many workspaces ONE
	// installation may serve, and therefore how wide one push delivery fans out.
	cfg.MaxWorkspacesPerGitInstallation = p.zeroableInt("BEX_MAX_WORKSPACES_PER_GIT_INSTALLATION", 10)
	cfg.MaxRegistryCredentialsPerWorkspace = p.zeroableInt("BEX_MAX_REGISTRY_CREDS_PER_WORKSPACE", 50)
	cfg.MaxCustomDomainsPerService = p.zeroableInt("BEX_MAX_CUSTOM_DOMAINS_PER_SERVICE", 100)
	cfg.MaxCustomDomainsPerWorkspace = p.zeroableInt("BEX_MAX_CUSTOM_DOMAINS_PER_WORKSPACE", 500)

	p.storage(cfg)

	p.serving(cfg)

	return cfg, p.warnings, errors.Join(p.errs...)
}

// mcpOverHTTP is what an agent that launched bex-api's removed stdio MCP
// server does instead (w22/m1227).
const mcpOverHTTP = "connect the agent to bex-api's /mcp endpoint over HTTP, signed in with OAuth or a bex API key (docs/ADR025-connect-an-agent.md)"

// command refuses an argument bex-api has no command for, which would
// otherwise start a server, and the removed stdio MCP server, by argument or
// by BEX_MCP_STDIO.
func (p *parser) command(args []string) {
	if p.getenv("BEX_MCP_STDIO") != "" {
		p.errorf("BEX_MCP_STDIO is set, but bex-api no longer serves MCP over stdio: unset it, and %s", mcpOverHTTP)
	}
	if len(args) < 2 {
		return
	}
	switch name := args[1]; {
	case name == "mcp-stdio":
		p.errorf("`api mcp-stdio` is gone, and bex-api serves MCP over HTTP only: %s", mcpOverHTTP)
	case oneShotCommands[name] == nil:
		p.errorf("unknown command %q: run bex-api with no argument to serve, or with one of its one-shot commands: %s", name, strings.Join(slices.Sorted(maps.Keys(oneShotCommands)), ", "))
	}
}

// coreSurface reads the addresses, domains, registries and identity knobs
// every mode serves with.
func (p *parser) coreSurface(cfg *Config) {
	getenv := p.getenv
	cfg.APIAddr = p.str("BEX_API_ADDR", ":8090")
	cfg.Namespace = p.str("BEX_API_NAMESPACE", "default")
	cfg.DashboardURL = getenv("BEX_DASHBOARD_URL")
	cfg.CORSOrigin = getenv("BEX_API_CORS_ORIGIN")
	cfg.BaseDomain = getenv("BEX_BASE_DOMAIN")
	if zones, err := apps.ParseReservedDomains(getenv("BEX_RESERVED_DOMAINS")); err != nil {
		p.errorf("invalid BEX_RESERVED_DOMAINS: %v", err)
	} else {
		cfg.ReservedDomains = zones
	}
	if zone := getenv("BEX_ACME_DELEGATION_ZONE"); zone != "" {
		if canonical, err := apps.ParseACMEDelegationZone(zone); err != nil {
			p.errorf("invalid BEX_ACME_DELEGATION_ZONE: %v", err)
		} else {
			cfg.ACMEDelegationZone = canonical
		}
	}
	cfg.EdgeIPv4 = p.edgeIPv4("BEX_EDGE_IPV4")
	if ips, err := postgres.ParseMCPEgressIPs(getenv(postgres.MCPEgressIPsEnv)); err != nil {
		p.err(err)
	} else {
		cfg.MCPEgressIPs = ips
	}
	cfg.PublicImageRegistries = getenv("BEX_PUBLIC_IMAGE_REGISTRIES") != "false"
	if platform, err := registryread.ParsePlatform(getenv("BEX_IMAGE_PLATFORM")); err != nil {
		p.errorf("invalid BEX_IMAGE_PLATFORM: %v", err)
	} else {
		cfg.ImagePlatform = platform
	}
	if proxyURL, err := netutil.ParseHTTPProxyURL(getenv("BEX_IMAGE_REGISTRY_PROXY_URL")); err != nil {
		p.errorf("invalid BEX_IMAGE_REGISTRY_PROXY_URL: %v", err)
	} else if proxyURL != nil {
		cfg.ImageRegistryProxyURL = proxyURL.String()
	}
	cfg.RouterURL = getenv("BEX_ROUTER_URL")
	cfg.RouterSecret = getenv("BEX_ROUTER_ASSERTION_SECRET")
	if cfg.RouterURL != "" {
		u, err := url.Parse(cfg.RouterURL)
		if err != nil || u.Host == "" || u.User != nil || u.Fragment != "" || (u.Scheme != "https" && u.Scheme != "http") {
			p.errorf("invalid BEX_ROUTER_URL")
		}
		if len(cfg.RouterSecret) < 32 {
			p.errorf("BEX_ROUTER_ASSERTION_SECRET must have at least 32 bytes when Router is configured")
		}
	}
	cfg.Region = getenv("BEX_REGION")
	cfg.APIPublicURL = getenv("BEX_API_PUBLIC_URL")
	if raw := getenv("BEX_OIDC_ISSUER_URL"); raw != "" {
		base, host, err := oidcissuer.ParseBaseURL(raw)
		apiURL, _ := url.Parse(cfg.APIPublicURL)
		switch {
		case err != nil:
			p.errorf("invalid BEX_OIDC_ISSUER_URL: %v", err)
		case apiURL != nil && publichost.NormalizeHost(apiURL.Host) == host:
			p.errorf("BEX_OIDC_ISSUER_URL's host %s is BEX_API_PUBLIC_URL's: the issuer answers every request to its host, so it needs its own", host)
		default:
			cfg.OIDCIssuerURL = base
		}
	}
	cfg.SSHHost = getenv("BEX_SSH_HOST")
	cfg.SandboxExecSecret = getenv("BEX_SANDBOX_EXEC_SECRET")
	cfg.RequireVerifiedInviteEmail = defaultOnFlag(getenv("BEX_REQUIRE_VERIFIED_INVITE_EMAIL"))
	cfg.RequireVerifiedEmail = defaultOnFlag(getenv("BEX_REQUIRE_VERIFIED_EMAIL"))
}

// auth reads OpenFGA, Kratos, Hydra and OAuth, and the ops-workspace pin. An
// unset OpenFGA refuses startup unless BEX_ALLOW_INSECURE_AUTHZ=1.
func (p *parser) auth(cfg *Config) {
	getenv := p.getenv
	cfg.HydraAdminURL = getenv("BEX_HYDRA_ADMIN_URL")
	cfg.KratosURL = getenv("BEX_KRATOS_URL")
	cfg.KratosAdminURL = getenv("BEX_KRATOS_ADMIN_URL")
	cfg.OpenFGAURL = getenv("BEX_OPENFGA_URL")
	cfg.OpenFGAToken = getenv("BEX_OPENFGA_TOKEN")
	// w1/m53 + w1/m65 F16: with OpenFGA off, checkAuthz allows every relation
	// (fail-open) AND the explicit-workspace verbs bypass membership
	// resolution, so cross-tenant isolation does not hold. A multi-tenant API
	// must FAIL CLOSED (refuse to start) rather than warn.
	// BEX_ALLOW_INSECURE_AUTHZ=1 is the documented single-member/local-dev
	// override (mirrors BEX_CP_INSECURE for BEX_CP_TOKEN).
	if cfg.OpenFGAURL == "" {
		if getenv("BEX_ALLOW_INSECURE_AUTHZ") != "1" {
			p.errorf("BEX_OPENFGA_URL is unset: authorization would be FAIL-OPEN — every workspace member gets admin-equivalent rights AND explicit-workspace verbs bypass membership resolution, so cross-tenant isolation does not hold. Refusing to start a multi-tenant API without enforced authorization. Set BEX_OPENFGA_URL, or set BEX_ALLOW_INSECURE_AUTHZ=1 to override in single-member/local dev only (docs/ADR012-auth.md).")
		} else {
			p.warnf("WARNING: BEX_OPENFGA_URL is unset and BEX_ALLOW_INSECURE_AUTHZ=1 — authorization is FAIL-OPEN (every member admin-equivalent; explicit-workspace verbs bypass membership isolation). Safe ONLY for a single-member workspace / local dev.")
		}
	}
	cfg.OAuthIssuer = getenv("BEX_OAUTH_ISSUER")
	cfg.OAuthResource = getenv("BEX_OAUTH_RESOURCE")
	cfg.OAuthRequireAudience = getenv("BEX_OAUTH_REQUIRE_AUDIENCE") == "1"
	for _, clientID := range strings.Split(getenv("BEX_OAUTH_PLATFORM_CLIENTS"), ",") {
		if clientID = strings.TrimSpace(clientID); clientID != "" {
			cfg.OAuthPlatformClients = append(cfg.OAuthPlatformClients, clientID)
		}
	}
	cfg.OAuthAPIScope = getenv("BEX_OAUTH_API_SCOPE")
	// codex F6: an opt-in security control that ships off is invisible — a LOUD
	// WARNING on every start, not a fail-closed refusal (a hard refusal would
	// crashloop the API or force BEX_ALLOW_INSECURE_AUTHZ=1). Track: docs/ADR055.
	if cfg.OAuthResource != "" && !cfg.OAuthRequireAudience {
		p.warnf("WARNING: BEX_OAUTH_REQUIRE_AUDIENCE is off while BEX_OAUTH_RESOURCE=%q — an audience-less token "+
			"from ANY self-registered OAuth client a user consents to carries that user's full workspace rights here (codex F6, cross-tenant). "+
			"Activate: configure BEX_OAUTH_PLATFORM_CLIENTS with the operator-provisioned client IDs, then set it to 1 "+
			"(docs/ADR012-auth.md §7)", cfg.OAuthResource)
	}

	// Ops-workspace pin (docs/ADR088-platform-observability-ui.md §4).
	cfg.OpsWorkspace = getenv("BEX_OPS_WORKSPACE")
	cfg.OpsRoleToken = getenv("BEX_OPS_ROLE_TOKEN")
	if (cfg.OpsWorkspace == "") != (cfg.OpsRoleToken == "") {
		p.warnf("WARNING: exactly one of BEX_OPS_WORKSPACE/BEX_OPS_ROLE_TOKEN is set — the internal ops-role verb (docs/ADR088-platform-observability-ui.md §4) stays disabled until both are (BEX_OPS_ROLE_TOKEN alone still mounts the identity-claims verb); the ops-workspace lifecycle guards key on BEX_OPS_WORKSPACE alone")
	}

	cfg.KratosSettingsGuardToken = getenv("BEX_KRATOS_SETTINGS_GUARD_TOKEN")
}

// controlPlane reads the control plane's namespace, token and identity,
// retention, Stripe and the outbound-webhook worker.
func (p *parser) controlPlane(cfg *Config, now time.Time) {
	getenv := p.getenv
	cfg.CPAppsNamespace = p.str("BEX_CP_APPS_NAMESPACE", cfg.Namespace)
	if d := getenv("BEX_CP_RESYNC"); d != "" {
		v, err := time.ParseDuration(d)
		if err != nil {
			p.errorf("bad BEX_CP_RESYNC %q: %v", d, err)
		}
		cfg.CPResync, cfg.CPResyncSet = v, err == nil
	}
	cfg.CPToken = getenv("BEX_CP_TOKEN")
	// w1/m53: the internal control-plane API grants workspace-admin and
	// cross-tenant writes — an empty BEX_CP_TOKEN must abort startup rather
	// than silently serve open. requireCPAuth logs the loud BEX_CP_INSECURE=1
	// local-dev warning itself.
	if err := requireCPAuth(cfg.CPToken, getenv("BEX_CP_INSECURE")); err != nil {
		p.errs = append(p.errs, fmt.Errorf("control plane: %w", err))
	}
	// ADR043 D9: BEX_CP_IDENTITY is projected into a label; an invalid value
	// would fail every namespace apply while ReconcileOnce collects those
	// errors per-workspace without exiting — the process would come up
	// healthy, provision nothing, and keep pruning.
	cfg.CPIdentity = getenv("BEX_CP_IDENTITY")
	if cfg.CPIdentity != "" && len(validation.IsValidLabelValue(cfg.CPIdentity)) != 0 {
		p.errorf("BEX_CP_IDENTITY %q is not a valid Kubernetes label value", cfg.CPIdentity)
	}
	// w10/m778: the first step of a control-plane restore cutover
	// (docs/runbooks/control-plane-restore.md). A malformed value refuses
	// startup: a typo must never leave the prunes running mid-restore.
	cfg.CPPrunePaused = p.trueFalse("BEX_CP_PRUNE_PAUSED")
	// w9/m1116: a typo refuses startup rather than relabel every sandbox
	// namespace with a level the namespace admission policy refuses.
	switch v := getenv("BEX_SANDBOX_POD_SECURITY"); v {
	case "", store.PodSecurityBaseline, store.PodSecurityPrivileged:
		cfg.SandboxPodSecurity = v
	default:
		p.errorf("BEX_SANDBOX_POD_SECURITY %q must be %s or %s", v, store.PodSecurityBaseline, store.PodSecurityPrivileged)
	}
	cfg.UsageRetention, cfg.UsageRetentionSet = p.positiveInt("BEX_USAGE_RETENTION_MONTHS", usage.DefaultRetentionMonths)
	cfg.AuditRetention, cfg.AuditRetentionSet = p.positiveInt("BEX_AUDIT_RETENTION_DAYS", audit.DefaultRetentionDays)
	cfg.AuditEventRetention, cfg.AuditEventRetentionSet = p.positiveInt("BEX_AUDIT_EVENT_RETENTION_DAYS",
		fmt.Sprintf("BEX_AUDIT_RETENTION_DAYS where set, else %d", audit.DefaultEventRetentionDays))

	// Stripe (w7/m47–m50, ADR040): the gate resolves before any secondary
	// knob so a deployment with no runtime key stays completely inert.
	secret, epoch, stripeEnabled, err := stripeBillingGate(getenv, now)
	p.err(err)
	cfg.StripeSecretKey, cfg.StripeEpoch, cfg.StripeEnabled = secret, epoch, stripeEnabled
	if stripeEnabled {
		pk, err := stripePublishableKey(getenv, secret, cfg.RequirePaymentMethod != paymentMethodOff)
		p.err(err)
		cfg.StripePublishableKey = pk
		cfg.StripeAPIURL = getenv("BEX_STRIPE_API_URL")
		cfg.StripeCompCouponID = getenv("BEX_STRIPE_COMP_COUPON_ID")
		cfg.StripePortalConfigurationID = getenv("BEX_STRIPE_PORTAL_CONFIGURATION_ID")
		cfg.StripeTaxCode = getenv("BEX_STRIPE_TAX_CODE")
		cfg.StripeTaxBehavior = getenv("BEX_STRIPE_TAX_BEHAVIOR")
		cfg.StripeAgentModelMeter = getenv("BEX_STRIPE_AGENT_MODEL_METER") == "1"
		cfg.StripeCustomDomainMeter = getenv("BEX_STRIPE_CUSTOM_DOMAIN_METER") == "1"
		cfg.StripePlanFeeStart, err = stripeInstant(getenv, "BEX_STRIPE_PLAN_FEE_START")
		p.err(err)
		cfg.StripeSealHours, cfg.StripeSealHoursSet = p.positiveInt("BEX_STRIPE_SEAL_HOURS", billing.DefaultSealHours)
		cfg.StripeExportSettled, err = billing.ParseSettledMode(getenv("BEX_STRIPE_EXPORT_SETTLED"))
		p.err(err)
		// The livemode parameter mirrors billing.NewStripe's derivation; the
		// gate deliberately ignores it (any mode is supported since w4/m81
		// t002 — the contract is pinned by TestDunningGate so a reintroduced
		// live fence must fail there, not in an untestable Fatal here).
		cfg.StripeDunningEnabled = dunningGate(getenv, !strings.Contains(secret, "_test_"))
		if cfg.StripeDunningEnabled {
			cfg.StripeGracePeriod = p.minuteDuration("BEX_STRIPE_GRACE_PERIOD", "168h")
			cfg.StripeReconcileInterval = p.minuteDuration("BEX_STRIPE_RECONCILE_INTERVAL", "5m")
		}
		cfg.StripeWebhookSecret = getenv("BEX_STRIPE_WEBHOOK_SECRET")
	}

	// Outbound-webhook delivery worker knobs (w3/m11 + w1/m67 F3).
	backoff, err := webhooks.ParseBackoff(getenv("BEX_WEBHOOK_BACKOFF"))
	p.err(err)
	cfg.WebhookBackoff = backoff
	cfg.WebhookRetention = p.quietInt("BEX_WEBHOOK_RETENTION_DAYS", "0")
	cfg.WebhookKeep = p.quietInt("BEX_WEBHOOK_RETENTION_KEEP", "0")
	cfg.MaxWebhookDeliveriesPerWorkspace = p.zeroableInt(
		"BEX_MAX_WEBHOOK_DELIVERIES_PER_WORKSPACE", webhooks.DefaultMaxDeliveriesPerWorkspace)
}

// hostedSandboxes reads the agent model routes and, once OpenSandbox is
// configured, the sandbox images, broker and egress proxies
// (ADR042/ADR047/ADR062).
func (p *parser) hostedSandboxes(cfg *Config) {
	getenv := p.getenv
	cfg.AgentModelProxyURL = getenv("BEX_AGENT_MODEL_PROXY_URL")
	cfg.AgentDevModelRoute = strings.TrimSpace(getenv("BEX_AGENT_DEV_MODEL_ROUTE"))
	cfg.AgentDevModel = strings.TrimSpace(getenv("BEX_AGENT_DEV_MODEL"))
	p.err(agentsession.ValidateDevModelRoute(cfg.AgentDevModelRoute, cfg.AgentDevModel, cfg.CPIdentity))
	if cfg.SlackOAuthBaseURL != "" && (cfg.CPIdentity == "" || cfg.CPIdentity == store.DefaultControlPlaneIdentity) {
		p.errorf("BEX_SLACK_OAUTH_BASE_URL is dev-only and refused on the %q control plane (set BEX_CP_IDENTITY to a dev identity)", store.DefaultControlPlaneIdentity)
	}
	p.platformModelRoute(cfg)
	cfg.OpenSandboxURL = getenv("BEX_OPENSANDBOX_URL")
	if cfg.OpenSandboxURL != "" {
		// Both defaults are digest-pinned (w7/m85): a sandbox template names an
		// image bex RUNS. BEX_AGENT_SESSION_IMAGE normally comes from the
		// agent-image= pin in deploy/gitops/base/bex.yaml — this default is the
		// floor for a deployment that omits it, not the production value. The base
		// image is bex's own (deploy/sandbox-base, w22/m447): Node 24 on
		// Debian 12 with curl, wget, git and busybox, what Render's agent
		// templates install their executors with. sandbox-base-image.yml
		// publishes it and never pins; this default is the reviewed pin, and
		// ADR104 D2 "Image" names the same reference.
		cfg.SandboxImage = p.str("BEX_SANDBOX_IMAGE", "ghcr.io/bex-co/bex-operator:sandbox-base-e8047365cbc2ed65da2cd317074ba21d42d6846a@sha256:fa4f9eb7be1714068a25874c1a6ca7502f438d176032fc65e807f4ff04a30940")
		cfg.AgentSessionImage = p.str("BEX_AGENT_SESSION_IMAGE", "ghcr.io/bex-co/bex-agent-sandbox@sha256:4faafb4ad14e6d76be076fecffe1b02c06d21ec23d9ce1bba780da2af37c698a")
		cfg.AgentSetupRegistries = getenv("BEX_AGENT_SETUP_REGISTRIES")
		cfg.SandboxExecURL = getenv("BEX_SANDBOX_EXEC_URL")
		// The sandbox-ports edge's resolve listener (w22/m937): unset, no
		// listener and no public sandbox port serves.
		cfg.SandboxPortsResolveAddr = strings.TrimSpace(getenv("BEX_SANDBOX_PORTS_RESOLVE_ADDR"))
		cfg.SandboxPortsDomain = strings.TrimSpace(getenv("BEX_SANDBOX_PORTS_DOMAIN"))
		if cfg.SandboxPortsDomain == "" {
			cfg.SandboxPortsDomain = strings.TrimSpace(cfg.BaseDomain)
		}
		brokerURL, err := sandbox.ValidateBrokerProxyURL(getenv("BEX_SANDBOX_BROKER_URL"))
		p.err(err)
		cfg.SandboxBrokerURL = brokerURL
		cfg.SandboxBrokerCACertPath = strings.TrimSpace(getenv("BEX_SANDBOX_BROKER_CA_CERT_PATH"))
		cfg.SandboxBrokerCACertURL = strings.TrimSpace(getenv("BEX_SANDBOX_BROKER_CA_CERT_URL"))
		if cfg.SandboxBrokerCACertURL != "" {
			if u, parseErr := url.Parse(cfg.SandboxBrokerCACertURL); parseErr != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				p.err(fmt.Errorf("BEX_SANDBOX_BROKER_CA_CERT_URL=%q must be a valid http(s) URL", cfg.SandboxBrokerCACertURL))
			}
		}
		cfg.SFSAgentURL = strings.TrimSpace(getenv("BEX_SFS_AGENT_URL"))
		if cfg.SFSAgentURL != "" {
			if u, parseErr := url.Parse(cfg.SFSAgentURL); parseErr != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				p.err(fmt.Errorf("BEX_SFS_AGENT_URL=%q must be a valid http(s) URL", cfg.SFSAgentURL))
			}
		}
		if cfg.SandboxBrokerURL != "" && cfg.SandboxBrokerCACertPath == "" && cfg.SandboxBrokerCACertURL == "" && cfg.SandboxExecURL != "" {
			if u, parseErr := url.Parse(cfg.SandboxExecURL); parseErr == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" {
				u.Path, u.RawPath = sandbox.GatewayBrokerCACertPath, ""
				u.RawQuery, u.Fragment = "", ""
				cfg.SandboxBrokerCACertURL = u.String()
			}
		}
		port, err := modelProxyPort(cfg.AgentModelProxyURL)
		p.err(err)
		cfg.ModelProxyPort = port
		cfg.AgentEgressProxyURL = getenv("BEX_AGENT_EGRESS_PROXY_URL")
		egressPort, err := egressProxyPort(cfg.AgentEgressProxyURL)
		p.err(err)
		cfg.EgressProxyPort = egressPort
		// These are exactly the inputs sessionegress.NewManager will normalize
		// at wiring time — reject a malformed registry catalog here, before
		// any side effect.
		if err := (sessionegress.Config{
			SetupRegistryDomains: sessionegress.RegistryConfig(cfg.AgentSetupRegistries),
			ModelProxyPort:       cfg.ModelProxyPort,
			EgressProxyPort:      cfg.EgressProxyPort,
		}).Validate(); err != nil {
			p.err(err)
		}
	}
}

// agentSessions reads the Browser Web Shell and agent-session knobs
// (docs/ADR035-ssh.md, ADR047), the Free instance and egress allowances, and
// the crash-loop suspension.
func (p *parser) agentSessions(cfg *Config) {
	getenv := p.getenv
	cfg.ShellTicketSecret = getenv("BEX_SHELL_TICKET_SECRET")
	cfg.ShellWSURL = getenv("BEX_SHELL_WS_URL")
	cfg.AgentSessionGatewayURL = getenv("BEX_AGENT_SESSION_GATEWAY_URL")
	cfg.AgentGitProxyURL = getenv("BEX_AGENT_GIT_PROXY_URL")
	// w10/m15, w6/m563: a finished turn's sandbox of a session a person
	// started is terminated after 5 minutes idle, as a Devin session sleeps
	// (an automation's or a child's at once); the transcript stays and the next
	// message continues in a fresh sandbox.
	cfg.AgentSandboxIdleTTL = p.zeroableDuration("BEX_AGENT_SANDBOX_IDLE_TTL", agentsessions.DefaultIdleTimeout)
	// w22/m413: a turn a person stopped keeps its disk this long, and the
	// session's next message continues from it (ADR047 D12); 0 keeps nothing.
	// Never longer than the cap below Devin's 14 days.
	cfg.AgentInterruptRetention = p.zeroableDuration("BEX_AGENT_INTERRUPT_RETENTION", agentsessions.DefaultRetentionTTL)
	if clamped, capped := agentsessions.ClampRetentionTTL(cfg.AgentInterruptRetention); capped {
		p.warnf("BEX_AGENT_INTERRUPT_RETENTION=%s is over the %s cap (Devin keeps a sleeping session 14 days); using the cap", cfg.AgentInterruptRetention, clamped)
		cfg.AgentInterruptRetention = clamped
	}
	if hours, err := strconv.ParseFloat(strings.TrimSpace(getenv("BEX_FREE_INSTANCE_HOURS")), 64); err == nil && hours > 0 {
		cfg.FreeInstanceHours = hours
	}
	if after, err := time.ParseDuration(strings.TrimSpace(getenv("BEX_CRASHLOOP_SUSPEND_AFTER"))); err == nil && after > 0 {
		cfg.CrashLoopSuspendAfter = after
	}
	if bytes, ok := p.positiveInt("BEX_FREE_HIGH_EGRESS_BYTES", highegress.DefaultThresholdBytes); ok {
		cfg.FreeHighEgressBytes = int64(bytes)
	}
	// w5/m80 t002: one turn's wall-clock bound. A 0/invalid value falls back to
	// the Service's 30m default (the bound is never disabled — that is the
	// 4h-hang bug this fixes).
	cfg.AgentTurnTimeout = p.defaultedDuration("BEX_AGENT_TURN_TIMEOUT", 30*time.Minute)
	// A turn fails once it has made no progress this long (the ceiling above
	// stays), and one tool call may pause that clock only so long. How far real
	// turns stay from the three bounds: ADR047 § w36/040, measured 2026-12-24.
	cfg.AgentTurnIdleTimeout = p.defaultedDuration("BEX_AGENT_TURN_IDLE_TIMEOUT", 30*time.Minute)
	cfg.AgentToolCallTimeout = p.defaultedDuration("BEX_AGENT_TOOL_CALL_TIMEOUT", 2*time.Hour)
	// The Completer's retry window for transient status-read failures (a node
	// stall, a gateway restart).
	cfg.AgentStatusRetryWindow = p.defaultedDuration("BEX_AGENT_STATUS_RETRY_WINDOW", 10*time.Minute)
	cfg.AgentMaxLiveSandboxesPerWorkspace = p.zeroableInt("BEX_AGENT_MAX_LIVE_SANDBOXES_PER_WORKSPACE", 5)
	cfg.MaxBlueprintGroupings = p.zeroableInt("BEX_MAX_BLUEPRINT_GROUPINGS", 1000)
}

// sandboxLimits reads the sandbox caps and snapshot registry, the image
// compatibility set and the outbound IPs.
func (p *parser) sandboxLimits(cfg *Config) {
	getenv := p.getenv
	// Render's sandbox numbers (render.com/docs/sandboxes-limits, read
	// 2026-11-10, 2026-12-05 and 2026-12-21) are targets, not capacity (ADR104
	// D7): 10 groups per workspace and the plan's concurrent sandboxes per group
	// (core.ConcurrentSandboxes: 100 on Hobby, 5,000 on Pro, 10,000 on Scale and
	// Enterprise; w22/039, w41/002). Render has no cap across groups;
	// BEX_SANDBOX_MAX_ACTIVE_PER_WORKSPACE is a platform ceiling that adds one,
	// and is unset by default.
	cfg.SandboxMaxGroupsPerWorkspace = p.zeroableInt("BEX_SANDBOX_MAX_GROUPS_PER_WORKSPACE", sandbox.RenderMaxSandboxGroups)
	cfg.SandboxMaxGroupConcurrency = p.zeroableInt("BEX_SANDBOX_MAX_GROUP_CONCURRENCY", sandbox.RenderMaxGroupConcurrency)
	cfg.SandboxMaxActivePerWorkspace = p.zeroableInt("BEX_SANDBOX_MAX_ACTIVE_PER_WORKSPACE", 0)
	cfg.SandboxSnapshotRegistryURL = strings.TrimRight(strings.TrimSpace(getenv("BEX_SANDBOX_SNAPSHOT_REGISTRY_URL")), "/")
	if u := cfg.SandboxSnapshotRegistryURL; u != "" {
		if parsed, err := url.Parse(u); err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			p.warnf("BEX_SANDBOX_SNAPSHOT_REGISTRY_URL=%q is not an http(s) URL; sandbox storage is not metered", u)
			cfg.SandboxSnapshotRegistryURL = ""
		}
	}
	cfg.SandboxMaxStorageGBPerWorkspace = p.zeroableInt("BEX_SANDBOX_MAX_STORAGE_GB_PER_WORKSPACE", sandbox.DefaultMaxStorageGBPerWorkspace)
	cfg.SandboxImportPlatformBudgetGB = p.zeroableInt("BEX_SANDBOX_IMPORT_PLATFORM_BUDGET_GB", 80)
	cfg.SandboxMaxSnapshotsPerGroup = p.zeroableInt("BEX_SANDBOX_MAX_SNAPSHOTS_PER_GROUP", sandbox.DefaultSnapshotsPerGroup)
	cfg.SandboxSnapshotCapturesInFlight = p.zeroableInt("BEX_SANDBOX_SNAPSHOT_CAPTURES_IN_FLIGHT", sandbox.DefaultSnapshotCapturesInFlight)
	cfg.SandboxSnapshotRegistrySecret = strings.TrimSpace(getenv("BEX_SANDBOX_SNAPSHOT_REGISTRY_SECRET"))
	if ref := cfg.SandboxSnapshotRegistrySecret; ref != "" {
		if _, err := parseSecretRef(ref); err != nil {
			p.warnf("BEX_SANDBOX_SNAPSHOT_REGISTRY_SECRET: %v; sandbox storage is not metered from it", err)
			cfg.SandboxSnapshotRegistrySecret = ""
		}
	}
	cfg.SandboxSnapshotRegistryGCUser = getenv("BEX_SANDBOX_SNAPSHOT_REGISTRY_GC_USER")
	cfg.SandboxSnapshotRegistryGCPass = getenv("BEX_SANDBOX_SNAPSHOT_REGISTRY_GC_PASSWORD")
	switch mode := sandbox.SandboxSweepMode(strings.TrimSpace(getenv("BEX_SANDBOX_ORPHAN_SWEEP_SANDBOXES"))); mode {
	case "", sandbox.SandboxSweepReport:
		cfg.SandboxOrphanSweepSandboxes = sandbox.SandboxSweepReport
	case sandbox.SandboxSweepDelete:
		cfg.SandboxOrphanSweepSandboxes = mode
	default:
		p.warnf("BEX_SANDBOX_ORPHAN_SWEEP_SANDBOXES=%q is not report or delete; the sweep reports", mode)
		cfg.SandboxOrphanSweepSandboxes = sandbox.SandboxSweepReport
	}
	cfg.SandboxSnapshotRegistryUser = getenv("BEX_SANDBOX_SNAPSHOT_REGISTRY_USER")
	cfg.SandboxSnapshotRegistryPassword = getenv("BEX_SANDBOX_SNAPSHOT_REGISTRY_PASSWORD")
	cfg.SandboxSnapshotRepoPrefix = strings.Trim(p.str("BEX_SANDBOX_SNAPSHOT_REPO_PREFIX", sandbox.DefaultSnapshotRepoPrefix), "/")
	cfg.SandboxSnapshotContainer = p.str("BEX_SANDBOX_SNAPSHOT_CONTAINER", sandbox.DefaultSnapshotContainer)
	cfg.ImageCompatibilityWorkspaces = p.imageCompatibilityWorkspaces("BEX_IMAGE_COMPATIBILITY_WORKSPACES")
	cfg.PrivateImagePortsDisabled = !p.onOff("BEX_PRIVATE_IMAGE_PORTS", true)
	cfg.OutboundIPs = p.outboundIPs("BEX_OUTBOUND_IPS")
}

// storage reads the disk-snapshot, agent-attachment and object-storage
// credentials, refusing one configured by half.
func (p *parser) storage(cfg *Config) {
	getenv := p.getenv
	// Disk snapshots (ADR082 D5).
	cfg.DiskSnapshot = apps.S3DiskSnapshotConfig{
		Endpoint:  getenv("BEX_DISK_SNAPSHOT_ENDPOINT"),
		Bucket:    getenv("BEX_DISK_SNAPSHOT_BUCKET"),
		Prefix:    getenv("BEX_DISK_SNAPSHOT_PREFIX"),
		Region:    getenv("BEX_DISK_SNAPSHOT_REGION"),
		AccessKey: getenv("BEX_DISK_SNAPSHOT_ACCESS_KEY"),
		SecretKey: getenv("BEX_DISK_SNAPSHOT_SECRET_KEY"),
	}

	// Agent attachments (ADR095 D1).
	cfg.AgentAttachments = agentsessions.S3AttachmentConfig{
		Endpoint:  getenv("BEX_AGENT_ATTACHMENTS_S3_ENDPOINT"),
		Bucket:    getenv("BEX_AGENT_ATTACHMENTS_S3_BUCKET"),
		Region:    getenv("BEX_AGENT_ATTACHMENTS_S3_REGION"),
		AccessKey: getenv("BEX_AGENT_ATTACHMENTS_S3_ACCESS_KEY"),
		SecretKey: getenv("BEX_AGENT_ATTACHMENTS_S3_SECRET_KEY"),
	}
	// Half a credential, or one without its bucket, would silently disable
	// attachments; refuse it.
	if cfg.AgentAttachments.Configured() {
		if missing := cfg.AgentAttachments.Missing(); len(missing) > 0 {
			slices.Sort(missing)
			p.errorf("agent attachments are partly configured; also set %s", strings.Join(missing, ", "))
		}
	}

	// Object storage (ADR112 D9): a credential and nothing else.
	cfg.ObjectStorage = objectstorage.Credentials{
		AccessKey: getenv("BEX_OBJECT_STORAGE_ACCESS_KEY"),
		SecretKey: getenv("BEX_OBJECT_STORAGE_SECRET_KEY"),
	}
	// Half a credential would silently turn the store off; refuse it.
	if missing := cfg.ObjectStorage.Missing(); len(missing) > 0 {
		p.errorf("object storage is partly configured; also set %s", strings.Join(missing, ", "))
	}
	// The gateway's bearer (ADR112 D4): the one credential public hosting adds.
	// A short value guards a route that reads every public bucket's location, so
	// it must be a real secret (scripts/object-storage-s3-credentials.sh mints 64
	// hex characters).
	const minObjectGatewayTokenBytes = 32
	cfg.ObjectGatewayToken = getenv("BEX_OBJECT_STORAGE_GATEWAY_TOKEN")
	if cfg.ObjectGatewayToken != "" && len(cfg.ObjectGatewayToken) < minObjectGatewayTokenBytes {
		p.errorf("BEX_OBJECT_STORAGE_GATEWAY_TOKEN must be at least %d characters", minObjectGatewayTokenBytes)
	}
}

// serving reads the HTTP surface's limits.
func (p *parser) serving(cfg *Config) {
	getenv := p.getenv
	cfg.PprofAddr = p.loopbackAddr("BEX_PPROF_ADDR")
	cfg.MaxBodyBytes = int64(p.quietInt("BEX_MAX_BODY_BYTES", "2097152"))
	cfg.MaxQueryHours = p.quietInt("BEX_MAX_QUERY_HOURS", "720")
	cfg.MaxSSEConns = int64(p.quietInt("BEX_MAX_SSE_CONNS", "100"))
	cfg.MaxSSEConnsPerSubject = p.quietInt("BEX_MAX_SSE_CONNS_PER_SUBJECT", "5")
	cfg.MaxSSEConnsPerWorkspace = p.quietInt("BEX_MAX_SSE_CONNS_PER_WORKSPACE", "20")
	cfg.MCPListenCaps = p.streamCaps("BEX_MAX_MCP_STREAMS", api.DefaultMCPListenCaps)
	cfg.BlueprintStreamCaps = p.streamCaps("BEX_MAX_BLUEPRINT_STREAMS", apps.DefaultBlueprintStreamCaps)
	// w4/034: the live log tail's authorization watchdog cadence. Negative
	// disables.
	cfg.LogStreamRevalidateInterval = p.signedDuration("BEX_LOG_STREAM_REVALIDATE_INTERVAL", logs.DefaultRevalidateInterval)
	// Trusted-proxy CIDRs for rate-limit identity (w4/m33 P2 register).
	// Malformed ⇒ fail closed.
	proxies, err := core.ParseTrustedProxies(getenv("BEX_TRUSTED_PROXY_CIDRS"))
	if err != nil {
		p.errorf("bad BEX_TRUSTED_PROXY_CIDRS: %v", err)
	}
	cfg.TrustedProxies = proxies
	// Rate limiting + request caps (w7/m3, w4/m31, w7/m60, w1/m67 F1). A
	// rate of 0 disables the limiter in question.
	cfg.RateLimitRPM, cfg.RateLimitBurst = p.rateLimit("BEX_RATE_LIMIT", "500", "BEX_RATE_BURST", "0")
	cfg.DeviceRateRPM, cfg.DeviceRateBurst = p.rateLimit("BEX_DEVICE_RATE_LIMIT", "30", "BEX_DEVICE_RATE_BURST", "0")
	cfg.WebhookRateRPM, cfg.WebhookRateBurst = p.rateLimit("BEX_WEBHOOK_RATE_LIMIT", "600", "BEX_WEBHOOK_RATE_BURST", "0")
	cfg.DeployHookLookupRPM, cfg.DeployHookLookupBurst = p.rateLimit("BEX_DEPLOY_HOOK_LOOKUP_RATE_LIMIT", "60", "BEX_DEPLOY_HOOK_LOOKUP_RATE_BURST", "10")
	cfg.AuthFailureRPM, cfg.AuthFailureBurst = p.rateLimit("BEX_AUTH_FAILURE_LIMIT", "60", "BEX_AUTH_FAILURE_BURST", "0")
	inflight, err := strconv.Atoi(p.str("BEX_AUTH_MAX_INFLIGHT", "64"))
	if err != nil {
		p.errorf("bad BEX_AUTH_MAX_INFLIGHT: %v", err)
	}
	cfg.AuthMaxInflight = inflight
	perCred, err := strconv.Atoi(p.str("BEX_AUTH_MAX_INFLIGHT_PER_CREDENTIAL", "64"))
	if err != nil {
		p.errorf("bad BEX_AUTH_MAX_INFLIGHT_PER_CREDENTIAL: %v", err)
	}
	cfg.AuthMaxInflightPerCredential = perCred
}

// modelProxyPort derives the sessionegress model-proxy port from the
// BEX_AGENT_MODEL_PROXY_URL origin (ADR062), so the egress narrowing and the
// agentsessions Service always agree on the port. Empty ⇒ 0 and agent-session
// mutation stays unavailable; a URL without an explicit port defaults to the
// gateway's :8084 listener. A malformed URL or port fails startup.
func modelProxyPort(raw string) (uint16, error) {
	if raw == "" {
		return 0, nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return 0, fmt.Errorf("bad BEX_AGENT_MODEL_PROXY_URL %q: %v", raw, err)
	}
	port := u.Port()
	if port == "" {
		return 8084, nil
	}
	n, err := strconv.ParseUint(port, 10, 16)
	if err != nil || n == 0 {
		return 0, fmt.Errorf("bad BEX_AGENT_MODEL_PROXY_URL port %q", port)
	}
	return uint16(n), nil
}

// egressProxyPort derives the session-policy port from
// BEX_AGENT_EGRESS_PROXY_URL. Unset is the in-cluster default (:8085); a set
// value must be a plain-HTTP origin, the scheme sandbox proxy clients speak.
func egressProxyPort(raw string) (uint16, error) {
	if raw == "" {
		return sessionegress.DefaultEgressProxyPort, nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" || u.Hostname() == "" || u.User != nil || (u.Path != "" && u.Path != "/") {
		return 0, fmt.Errorf("bad BEX_AGENT_EGRESS_PROXY_URL %q: want http://host:port", raw)
	}
	if u.Port() == "" {
		return 80, nil
	}
	n, err := strconv.ParseUint(u.Port(), 10, 16)
	if err != nil || n == 0 {
		return 0, fmt.Errorf("bad BEX_AGENT_EGRESS_PROXY_URL port %q", u.Port())
	}
	return uint16(n), nil
}

// parser accumulates the three failure policies every env knob resolves to
// (.pm/w1/070.md — previously seven near-duplicate parsers with silently
// different failure semantics):
//
//   - fatal: the error is collected and startup aborts before any side effect;
//   - warn: the default is kept and the message is logged once at startup;
//   - quiet: best-effort — unset/malformed silently become the knob's
//     documented disabled/default sentinel.
type parser struct {
	getenv   func(string) string
	warnings []string
	errs     []error
}

func (p *parser) errorf(format string, args ...any) {
	p.errs = append(p.errs, fmt.Errorf(format, args...))
}

func (p *parser) err(e error) {
	if e != nil {
		p.errs = append(p.errs, e)
	}
}

func (p *parser) warnf(format string, args ...any) {
	p.warnings = append(p.warnings, fmt.Sprintf(format, args...))
}

// imageCompatibilityWorkspaces — policy "fail": a comma-separated set of
// workspace ids, or "*" for every workspace. Unset ⇒ every workspace (Render
// parity first, ADR008: unchanged root-init images must run on self-hosted bex
// too); "off" ⇒ nil, the strict ADR089 policy. A malformed entry refuses
// startup rather than silently granting render-v1 capabilities to the wrong
// set of workspaces.
func (p *parser) imageCompatibilityWorkspaces(name string) map[string]bool {
	switch v := strings.TrimSpace(p.getenv(name)); v {
	case "":
		return map[string]bool{"*": true}
	case "off":
		return nil
	}
	var set map[string]bool
	for _, v := range strings.Split(p.getenv(name), ",") {
		if v = strings.TrimSpace(v); v == "" {
			continue
		}
		if kind, ok := ids.KindOf(v); v != "*" && (!ok || kind != ids.Workspace) {
			p.errorf("%s: %q is not a workspace id or *", name, v)
			continue
		}
		if set == nil {
			set = map[string]bool{}
		}
		set[v] = true
	}
	return set
}

// outboundIPs — policy "fail": the published egress set (ADR125 D2), the
// comma-separated public addresses tenant egress leaves from, each written as
// an address or a single-address prefix and answered as a /32 (/128). Unset ⇒
// nil, and services' outbound IPs are read from the tenant nodes. A malformed
// or non-public entry, or a wider prefix, refuses startup: an allowlist built
// from a wrong answer refuses the customer's own traffic.
func (p *parser) outboundIPs(name string) []string {
	var set []string
	seen := map[string]bool{}
	for _, v := range strings.Split(p.getenv(name), ",") {
		if v = strings.TrimSpace(v); v == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(v)
		if err != nil {
			addr, addrErr := netip.ParseAddr(v)
			if addrErr != nil {
				p.errorf("%s: %q is not an IP address", name, v)
				continue
			}
			prefix = netip.PrefixFrom(addr, addr.BitLen())
		}
		addr := prefix.Addr()
		if !prefix.IsSingleIP() || addr.Zone() != "" || !addr.IsGlobalUnicast() || addr.IsPrivate() {
			p.errorf("%s: %q is not a single public address", name, v)
			continue
		}
		if cidr := prefix.String(); !seen[cidr] {
			seen[cidr] = true
			set = append(set, cidr)
		}
	}
	slices.Sort(set)
	return set
}

// edgeIPv4 — policy "fail": an apex domain's A-record fallback is a record
// the tenant keeps, so a value that is not one public IPv4 refuses startup
// rather than hand out an address nothing serves on (w4/740). "Public" is the
// shared netutil.UnsafeOriginIP policy, not merely !IsPrivate: netip's
// IsGlobalUnicast/IsPrivate still accept the IANA special-purpose ranges
// (shared CGNAT space, documentation, benchmarking, reserved), none of which
// is publicly routable.
func (p *parser) edgeIPv4(name string) string {
	v := strings.TrimSpace(p.getenv(name))
	if v == "" {
		return ""
	}
	addr, err := netip.ParseAddr(v)
	if err != nil || !addr.Is4() || netutil.UnsafeOriginIP(net.IP(addr.AsSlice())) {
		p.errorf("%s: %q is not a public IPv4 address", name, v)
		return ""
	}
	return addr.String()
}

// loopbackAddr — policy "fail": unset ⇒ ""; otherwise a loopback IP and a
// port, because what listens there is unauthenticated. A hostname, a wildcard
// or a pod-network address refuses startup.
func (p *parser) loopbackAddr(name string) string {
	v := strings.TrimSpace(p.getenv(name))
	if v == "" {
		return ""
	}
	addr, err := netip.ParseAddrPort(v)
	if err != nil || !addr.Addr().IsLoopback() || addr.Port() == 0 {
		p.errorf("%s: %q is not a loopback IP and port such as 127.0.0.1:6060; what listens there is unauthenticated", name, v)
		return ""
	}
	return addr.String()
}

// platformModelRoute — policy "fail" for the route and its catalog (an
// unknown route, a malformed model id or a repeated catalog entry refuses
// startup), but "warn" for a missing
// key: the key arrives from the optional Secret bex-agent-platform-model, and
// its absence must not crash-loop bex-api. The route is then disabled and the reason logged. The
// key's value is never part of any message.
func (p *parser) platformModelRoute(cfg *Config) {
	const routeEnv = "BEX_AGENT_PLATFORM_MODEL_ROUTE"
	cfg.AgentPlatformModelRoute = strings.TrimSpace(p.getenv(routeEnv))
	cfg.AgentPlatformModel = strings.TrimSpace(p.getenv("BEX_AGENT_PLATFORM_MODEL"))
	cfg.AgentPlatformModels = strings.TrimSpace(p.getenv("BEX_AGENT_PLATFORM_MODELS"))
	cfg.AgentPlatformModelKey = strings.TrimSpace(p.getenv("BEX_AGENT_PLATFORM_MODEL_KEY"))
	cfg.AgentPlatformMetaKey = strings.TrimSpace(p.getenv("BEX_AGENT_PLATFORM_META_KEY"))
	cfg.AgentMetaRouteMaxSessions, _ = p.positiveInt("BEX_AGENT_META_ROUTE_MAX_SESSIONS", agentsessions.DefaultMetaRouteMaxSessions)
	if cfg.AgentPlatformModelRoute == "" {
		return
	}
	if err := agentsession.ValidatePlatformModelRoute(cfg.AgentPlatformModelRoute, cfg.AgentPlatformModel, cfg.AgentPlatformModels); err != nil {
		p.err(err)
		return
	}
	if cfg.AgentPlatformModelKey == "" {
		p.warnf("ERROR: %s=%s is set but BEX_AGENT_PLATFORM_MODEL_KEY is empty (is Secret bex-agent-platform-model/openrouter-api-key missing?); the platform model route is DISABLED and every workspace falls back to its own model key",
			routeEnv, cfg.AgentPlatformModelRoute)
		cfg.AgentPlatformModelRoute = ""
	}
}

// onOff — policy "fail": "on" or "off"; unset ⇒ def. Any other value refuses
// startup, so a typo can never silently flip a creation default.
func (p *parser) onOff(name string, def bool) bool {
	switch v := strings.TrimSpace(p.getenv(name)); v {
	case "":
		return def
	case "on":
		return true
	case "off":
		return false
	default:
		p.errorf("%s: %q is not on or off", name, v)
		return def
	}
}

// trueFalse — policy "fail": "true" or "false"; unset ⇒ false. Any other
// value refuses startup.
func (p *parser) trueFalse(name string) bool {
	switch v := strings.TrimSpace(p.getenv(name)); v {
	case "", "false":
		return false
	case "true":
		return true
	default:
		p.errorf("%s: %q is not true or false", name, v)
		return false
	}
}

// str: unset ⇒ def (no failure mode).
func (p *parser) str(name, def string) string {
	if v := p.getenv(name); v != "" {
		return v
	}
	return def
}

// quietInt — policy "quiet": an integer tuning knob parsed best-effort; unset
// ⇒ the default, malformed ⇒ 0 (each such knob's documented disabled/default
// sentinel).
func (p *parser) quietInt(name, def string) int {
	n, _ := strconv.Atoi(p.str(name, def))
	return n
}

// positiveInt — policy "warn": an integer ≥ 1 knob; set-but-invalid keeps the
// caller's default and warns; unset is silently ok=false.
func (p *parser) positiveInt(name string, def any) (int, bool) {
	v := p.getenv(name)
	if v == "" {
		return 0, false
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		p.warnf("%s=%q invalid (want integer ≥ 1); using default %v", name, v, def)
		return 0, false
	}
	return n, true
}

// streamCaps — policy "warn": one kind of held stream's caps, in all (name), for
// one subject and in one workspace. A cap is never turned off, so each knob is a
// positiveInt over def.
func (p *parser) streamCaps(name string, def core.StreamCaps) core.StreamCaps {
	caps := def
	if n, ok := p.positiveInt(name, def.Max); ok {
		caps.Max = int64(n)
	}
	if n, ok := p.positiveInt(name+"_PER_SUBJECT", def.PerSubject); ok {
		caps.PerSubject = n
	}
	if n, ok := p.positiveInt(name+"_PER_WORKSPACE", def.PerWorkspace); ok {
		caps.PerWorkspace = n
	}
	return caps
}

// zeroableDuration — policy "warn": a duration knob that accepts an explicit
// disabling zero; unset ⇒ def; malformed or negative ⇒ warn and keep def.
func (p *parser) zeroableDuration(name string, def time.Duration) time.Duration {
	v := p.getenv(name)
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil || d < 0 {
		p.warnf("%s=%q invalid (want a non-negative Go duration, 0 to disable); using default %s", name, v, def)
		return def
	}
	return d
}

// defaultedDuration — policy "warn": a bound that is never disabled. Unset
// or 0 ⇒ def; negative or unparseable ⇒ warn and keep def.
func (p *parser) defaultedDuration(name string, def time.Duration) time.Duration {
	v := p.getenv(name)
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil || d < 0 {
		p.warnf("%s=%q invalid (want a positive Go duration; unset or 0 uses the default); using default %s", name, v, def)
		return def
	}
	if d == 0 {
		return def
	}
	return d
}

// zeroableInt — policy "warn": an integer ≥ 0 knob (0 disables); invalid ⇒
// warn and keep def.
func (p *parser) zeroableInt(name string, def int) int {
	v := p.getenv(name)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		p.warnf("%s=%q invalid (want an integer >= 0, 0 to disable); using default %d", name, v, def)
		return def
	}
	return n
}

// signedDuration — policy "fatal": a duration knob whose NEGATIVE value
// disables the feature rather than being invalid (the revalidation watchdogs);
// malformed is fatal.
func (p *parser) signedDuration(name string, def time.Duration) time.Duration {
	v := p.getenv(name)
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		p.errorf("bad %s %q: %v", name, v, err)
	}
	return d
}

// minuteDuration — policy "fatal": a duration knob with a floor of one minute.
func (p *parser) minuteDuration(name, def string) time.Duration {
	d, err := time.ParseDuration(p.str(name, def))
	if err != nil || d < time.Minute {
		p.errorf("%s must be a duration >= 1m: %v", name, err)
	}
	return d
}

// rateLimit — one of the requests/min rate-limit env pairs: the fill rate
// (fatal when malformed) plus its best-effort burst companion (policy "quiet").
func (p *parser) rateLimit(limitVar, limitDef, burstVar, burstDef string) (float64, int) {
	raw := p.str(limitVar, limitDef)
	rpm, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		p.errorf("bad %s %q: %v", limitVar, raw, err)
	}
	return rpm, p.quietInt(burstVar, burstDef)
}

// defaultOnFlag parses a secure-by-default switch: only an explicit 0/false
// turns it off.
func defaultOnFlag(v string) bool {
	return v != "0" && !strings.EqualFold(v, "false")
}
