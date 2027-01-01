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

// Package api is the composition root of bex-api: it wires the feature services
// (apps, logs, metrics, apikeys, postgres) behind one auth gate and assembles
// the three transports as SINGLE artifacts — one REST router, one GraphQL
// schema, one MCP registry. Each feature contributes registration fragments
// (RegisterREST / GraphQLQuery+GraphQLMutation / RegisterMCP); the root merges
// them, so a verb reachable over one surface is reachable over all three and the
// surfaces cannot drift. The root imports the features + core; features never
// import the root (no cycle).
package api

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/graphql-go/graphql"
	"github.com/graphql-go/graphql/gqlerrors"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/accounts"
	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/agentsessions"
	"github.com/bex-co/bex/lego/backend/internal/agentsetup"
	"github.com/bex-co/bex/lego/backend/internal/apikeys"
	"github.com/bex-co/bex/lego/backend/internal/appearance"
	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/audit"
	"github.com/bex-co/bex/lego/backend/internal/avatars"
	"github.com/bex-co/bex/lego/backend/internal/bandwidth"
	"github.com/bex-co/bex/lego/backend/internal/billing"
	"github.com/bex-co/bex/lego/backend/internal/buildminutes"
	"github.com/bex-co/bex/lego/backend/internal/cliauth"
	"github.com/bex-co/bex/lego/backend/internal/clitelemetry"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/crashloop"
	"github.com/bex-co/bex/lego/backend/internal/datastorelogs"
	"github.com/bex-co/bex/lego/backend/internal/deploys"
	"github.com/bex-co/bex/lego/backend/internal/diskusage"
	"github.com/bex-co/bex/lego/backend/internal/documents"
	"github.com/bex-co/bex/lego/backend/internal/egressquery"
	"github.com/bex-co/bex/lego/backend/internal/envgroups"
	"github.com/bex-co/bex/lego/backend/internal/environments"
	"github.com/bex-co/bex/lego/backend/internal/events"
	"github.com/bex-co/bex/lego/backend/internal/freehours"
	"github.com/bex-co/bex/lego/backend/internal/github"
	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
	"github.com/bex-co/bex/lego/backend/internal/highegress"
	"github.com/bex-co/bex/lego/backend/internal/jobs"
	"github.com/bex-co/bex/lego/backend/internal/keyvalue"
	"github.com/bex-co/bex/lego/backend/internal/logs"
	"github.com/bex-co/bex/lego/backend/internal/logstreams"
	"github.com/bex-co/bex/lego/backend/internal/mcputil"
	"github.com/bex-co/bex/lego/backend/internal/members"
	"github.com/bex-co/bex/lego/backend/internal/metrics"
	"github.com/bex-co/bex/lego/backend/internal/metricsstream"
	"github.com/bex-co/bex/lego/backend/internal/notifications"
	"github.com/bex-co/bex/lego/backend/internal/objectstorage"
	"github.com/bex-co/bex/lego/backend/internal/objectstorage/publichost"
	"github.com/bex-co/bex/lego/backend/internal/oidcissuer"
	"github.com/bex-co/bex/lego/backend/internal/planfee"
	"github.com/bex-co/bex/lego/backend/internal/postgres"
	"github.com/bex-co/bex/lego/backend/internal/pricing"
	"github.com/bex-co/bex/lego/backend/internal/projects"
	"github.com/bex-co/bex/lego/backend/internal/registrycreds"
	"github.com/bex-co/bex/lego/backend/internal/registryread"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/rollout"
	"github.com/bex-co/bex/lego/backend/internal/router"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
	"github.com/bex-co/bex/lego/backend/internal/secrets"
	"github.com/bex-co/bex/lego/backend/internal/signins"
	"github.com/bex-co/bex/lego/backend/internal/sshkeys"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/tenancy"
	"github.com/bex-co/bex/lego/backend/internal/usage"
	"github.com/bex-co/bex/lego/backend/internal/webhooks"
	"github.com/bex-co/bex/lego/backend/internal/workspaces"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const (
	mcpServerName = "bex"
	mcpVersion    = "0.1.0"
)

const errNoHydraURL = "bex-api: BEX_HYDRA_ADMIN_URL must be set (refusing to serve without a token validator)"

// Server wires the feature services over one auth gate and assembles the three
// surfaces. All surfaces mount on the same mux, share the auth middleware, and
// call identical Service methods — so they cannot diverge in behavior.
type Server struct {
	Apps          *apps.Service
	Logs          *logs.Service
	Metrics       *metrics.Service
	APIKeys       *apikeys.Service
	Accounts      *accounts.Service
	Appearance    *appearance.Service
	Avatars       *avatars.Service
	Documents     *documents.Service
	Router        *router.Service
	SSHKeys       *sshkeys.Service
	Sandbox       *sandbox.Service
	AgentSessions *agentsessions.Service
	// AgentSessionCompleter is the trusted background loop that finalizes
	// fire-and-forget agent sessions (ADR047 D4, w3/m41). nil (or its deps
	// unwired) ⇒ the loop is a no-op; main.go starts it with the serve context.
	AgentSessionCompleter *agentsessions.Completer
	// BlueprintRecovery is the background loop that settles Blueprint sync
	// runs abandoned by process loss (w8/m37 t004). nil (or its store
	// unwired) ⇒ the loop is a no-op; main.go starts it with the serve
	// context.
	BlueprintRecovery *apps.BlueprintRecoverer
	// BlueprintAutoSync is the bounded worker that executes durable
	// auto-sync intents accepted at the signed git webhook (w8/m38).
	// nil / store-off ⇒ no-op.
	BlueprintAutoSync *apps.BlueprintAutoSyncWorker
	CheckedDeploys    *apps.CheckedDeployWorker
	// DeferredDeploys runs each deploy that waited, under Render's Wait
	// overlap policy, for the deploy in flight: a Restart (w5/m284), a
	// Rollback or an image override (w4/652). Store-off ⇒ no-op.
	DeferredDeploys *deploys.DeferredDeployWorker
	// DomainVerification is the sweep that promotes a pending custom-domain
	// claim once its traffic DNS points at the service — Render's automatic
	// verification (w5/m137). nil / store-off ⇒ no-op.
	DomainVerification *apps.DomainVerificationWorker
	// InitialServicePorts completes a Blueprint's first image-port discovery.
	InitialServicePorts *apps.InitialServicePorts
	// RepoIdentities resolves GitHub's repository id for services and
	// Blueprints that have none, so their pushes match by it (w10/m490).
	// main.go starts it with the serve context; store-off ⇒ no-op.
	RepoIdentities *apps.RepoIdentityBackfill
	Postgres       *postgres.Service
	// PostgresExpiry expires and deletes free Postgres databases (ADR009
	// §Free-plan expiry, w8/m126). main.go starts it with the serve context.
	PostgresExpiry *postgres.FreeExpirySweeper
	// StandbySlots drops the logical slots an HA publisher's standby kept from
	// its time as the primary, so its slot synchronization runs again (ADR009
	// § Logical replication › Lifecycle, w34/008). main.go starts it with the
	// serve context.
	StandbySlots *postgres.StandbySlotSweeper
	// FreeHours suspends Free web services once a workspace has used its
	// monthly Free instance hours (w8/m139). main.go starts it with the serve
	// context.
	FreeHours *freehours.Sweeper
	// BuildMinutes stops builds of a workspace out of included pipeline
	// minutes with no way to pay for more (w6/m308); nil without billing.
	BuildMinutes *buildminutes.Sweeper
	// Bandwidth spins down the services of a workspace out of included
	// outbound bandwidth with no payment method (w6/m319); nil without billing.
	Bandwidth *bandwidth.Sweeper
	// PlanFeeNotices tells the workspaces already on a plan with a monthly fee
	// before it is charged (w4/m689); nil without billing.
	PlanFeeNotices *planfee.Noticer
	// HighEgress suspends Free web services that send an uncommonly high
	// volume of traffic to the public internet (w5/m777); nil without a
	// meter. main.go starts it with the serve context.
	HighEgress *highegress.Sweeper
	// CrashLoop suspends services that keep failing to start (w2/m253).
	// main.go starts it with the serve context.
	CrashLoop *crashloop.Sweeper
	// DiskUsageAlerts watches service disks cross 80% of their size
	// (w2/m255). main.go starts it with the serve context.
	DiskUsageAlerts *diskusage.Sweeper
	KeyValue        *keyvalue.Service
	Secrets         *secrets.Service
	EnvGroups       *envgroups.Service
	Workspaces      *workspaces.Service
	Members         *members.Service
	Billing         *billing.Service
	Usage           *usage.Service
	Deploys         *deploys.Service
	Events          *events.Service
	Audit           *audit.Service
	GitHub          *github.Service
	Notifications   *notifications.Service
	Projects        *projects.Service
	Environments    *environments.Service
	RegistryCreds   *registrycreds.Service
	Webhooks        *webhooks.Service
	LogStreams      *logstreams.Service
	MetricsStream   *metricsstream.Service
	Jobs            *jobs.Service
	RenderObjects   *renderObjects
	ObjectAdmin     *objectStorageAdmin // ADR112 D3, D4: access keys, a bucket's facts and publishing
	CLITelemetry    *clitelemetry.Service
	// StripeWebhook is the signature-verifying public billing callback. It is
	// nil unless BEX_STRIPE_WEBHOOK_SECRET is configured.
	StripeWebhook http.Handler
	// OIDCIssuer answers every request whose Host is the Managed OIDC issuer
	// host (docs/ADR116-managed-oidc.md D1, D2). nil unless BEX_OIDC_ISSUER_URL
	// and the control-plane store are configured.
	OIDCIssuer *oidcissuer.Issuer
	// DeviceRateLimiter guards the official Render CLI's three
	// credential-less device-flow routes (w4/m31/t002) — nil disables
	// limiting. Set by the composition root once BEX_DEVICE_RATE_LIMIT is
	// known, BEFORE calling Handler(), the same convention RateLimiter
	// itself uses; Handler() wires it onto the cliauth.Service it
	// constructs internally (which needs the auth gate's invalidate
	// callback, so it can't itself be built any earlier than Handler()).
	DeviceRateLimiter *cliauth.DeviceRateLimiter
	// CLIRefreshes collapses concurrent official-CLI refreshes through the
	// control-plane Postgres. nil retains the DB-free direct-proxy path.
	CLIRefreshes     cliauth.RefreshIdempotencyStore
	OAuthRevocations RevocationStore
	// OAuthAccess audits the dashboard's OAuth consent approvals and carries out
	// its Connected agents revocations (w4/m454); nil does neither.
	OAuthAccess cliauth.OAuthAccess
	// SignIns records a member's sign-ins (the auth gate's first sight of a
	// new Kratos session) and sign-outs (the dashboard's recordSignOut and the
	// CLI's logout) as Render's LoginEvent and LogoutEvent (w9/m452); nil
	// records neither and leaves recordSignOut unmounted.
	SignIns *signins.Recorder

	// TrustedProxies (BEX_TRUSTED_PROXY_CIDRS) are the edge proxies whose
	// forwarding headers this process may believe. Set by the composition root
	// alongside the IP-keyed limiters; withSecurityHeaders consults it so HSTS
	// is only emitted for a genuinely-TLS request and never from a spoofed
	// X-Forwarded-Proto (codex-security target #10). nil ⇒ trust nobody.
	TrustedProxies core.TrustedProxies

	CORSOrigin string // comma-separated allowed origins; empty => no CORS

	HydraAdminURL string // Hydra admin base URL (introspection); required
	KratosURL     string // Kratos public base URL (whoami); empty disables sessions

	// RequireVerifiedEmail (BEX_REQUIRE_VERIFIED_EMAIL, on unless 0) refuses
	// a person with an unverified email and the API keys they made (ADR075 D8
	// revision, w2/m168). EmailVerification answers for a bearer token's subject
	// (workspaces.CredentialOwners); nil fails every human's token closed (503).
	RequireVerifiedEmail bool
	EmailVerification    func(ctx context.Context, subject string) (human, verified bool, err error)

	// OAuth 2.1 resource-server discovery (w4/m9, MCP authorization spec).
	// OAuthIssuer is Hydra's public issuer (e.g. https://oauth.bex.co);
	// OAuthResource is this API's canonical resource URI (e.g.
	// https://api.bex.co/mcp) — advertised via RFC 9728 protected-resource
	// metadata. When set, the introspected token's `aud` must include the
	// resource and its `iss` must match the issuer (w6/m6). Both unset =>
	// behavior is byte-identical to before (no metadata endpoint, bare
	// WWW-Authenticate, no audience/issuer check).
	OAuthIssuer   string
	OAuthResource string
	// DashboardURL (BEX_DASHBOARD_URL) is where the agent setup documents send
	// a human for an API key; empty keeps production's dashboard.
	DashboardURL string
	// OAuthRequireAudience (BEX_OAUTH_REQUIRE_AUDIENCE=1) narrows the empty-audience
	// token exception to bex-provisioned OAuth clients (w1/m67 F1).
	OAuthRequireAudience bool
	// OAuthPlatformClients is the operator-owned client-ID registry used for
	// platform-only compatibility and durable-credential minting. It must never
	// be derived from a Hydra client record.
	OAuthPlatformClients []string
	// OAuthAPIScope is retained for constructor/env compatibility
	// (BEX_OAUTH_API_SCOPE). The closed vocabulary is not overridable: a
	// deployment cannot invent a second semantic matrix. Discovery advertises
	// bex.read / bex.write / bex.sensitive; bex.api is a platform-client
	// compatibility alias only (w8/m27).
	OAuthAPIScope string
	// AuthAdmission, when set, bounds the upstream identity-provider work an
	// unauthenticated caller can impose (w1/m67 F1, authadmission.go): a
	// per-client-IP budget on INVALID credentials plus a global in-flight cap on
	// upstream auth calls. It is deliberately not a request-rate limiter in front
	// of the gate — that would throttle the dashboard's SSR traffic, which
	// arrives from one pod IP with every user's forwarded session. nil disables
	// both bounds.
	AuthAdmission *AuthAdmission

	// WebhookSecret is the shared HMAC-SHA256 key the git push webhook verifies
	// signatures against; empty disables the endpoint (it 503s). The webhook sits
	// OUTSIDE the OAuth gate — its signature is its authentication.
	WebhookSecret string
	// GitHubWebhookSecret is the GitHub App's webhook HMAC key
	// (BEX_GITHUB_WEBHOOK_SECRET) — a second accepted key on the same endpoint so
	// app-signed pushes redeploy hands-free. The endpoint 503s only when both
	// this and WebhookSecret are empty (docs/ADR026-github-integration.md).
	GitHubWebhookSecret string

	// MultitenantWebhook, when true, rejects the shared manual webhook secret
	// (BEX_WEBHOOK_SECRET) on the git push endpoint because it carries no
	// per-workspace binding and would authorize cross-tenant deployment mutations
	// (codex #4). The GitHub App key is unaffected — its deliveries are confined
	// via Installations. Set when the control-plane store is active.
	MultitenantWebhook bool

	// WebhookReplays durably claims each processed signed git-webhook body so the
	// exact bytes cannot be replayed into repeated deploys (codex round-8 #9).
	// The control-plane store implements it; nil (store-less operation) keeps the
	// prior replayable behavior — there is nothing durable to claim with.
	WebhookReplays apps.WebhookReplayGuard
	// WebhookInbox queues each verified git delivery that does work, so the
	// endpoint answers 202 within GitHub's 10 s and the redeploys run in the
	// worker GitWebhook().RunInbox starts (w3/m248). The control-plane store
	// implements it; nil processes every delivery inside the request.
	WebhookInbox apps.GitWebhookInbox
	// gitWebhook is the git endpoint Handler mounted, for RunInbox.
	gitWebhook *apps.GitWebhook
	// PRFeedback turns comments, reviews and failed CI on agent-session pull
	// requests into steering turns (w9/m344, ADR047 D11); nil leaves those
	// GitHub App events ignored.
	PRFeedback *agentsessions.PRFeedback
	// PRStates reads every agent-session pull request's state from GitHub
	// and applies pull_request deliveries (w9/m386); nil leaves states unread.
	PRStates *agentsessions.PRStates

	// RateLimitStore, when set (control-plane Postgres, w8/m579), backs
	// RateLimiter, RenderRateLimits, Sandbox.RateLimits, and deploy-hook
	// buckets across replicas with fail-open fallback to local buckets.
	RateLimitStore core.RateLimitStore
	// RateLimiter, when set, enforces per-caller token-bucket limits on the three
	// auth-gated surfaces (REST, GraphQL, MCP). nil disables rate limiting. The
	// healthz endpoint is intentionally exempt; the webhook intakes get their own
	// WebhookRateLimiter below (they mount outside this gate).
	RateLimiter *RateLimiter
	// RenderRateLimits, when set (LimitRenderOperations), charges the
	// Render-contract REST operations and MCP tools to Render's per-endpoint
	// rows instead of RateLimiter's general budget (w8/410).
	RenderRateLimits *RenderRateLimits
	// WebhookRateLimiter, when set, meters the two unauthenticated webhook intakes
	// (POST /v1/webhooks/git, /v1/webhooks/stripe) with an IP-keyed token bucket so
	// a flood sheds with 429 BEFORE the body read and HMAC/signature verification
	// (w7/m60). These routes mount outside the auth gate, so the identity-keyed
	// RateLimiter never sees them; a separate instance keeps a webhook flood from
	// draining an IP's API budget and vice-versa. Requests here carry no Identity,
	// so RateLimiter.callerKey degrades to pure IP keying. nil disables (the
	// default is generous — see cmd/api). The device-flow routes have their own
	// DeviceRateLimiter because they need the OAuth slow_down 429 dialect; a
	// webhook sender only needs a plain 429 + Retry-After, so it reuses this one.
	WebhookRateLimiter *RateLimiter
	// DeployHookLookupRateLimiter is the IP-keyed outer budget for the public
	// deploy-hook prefix. It runs before token lookup, complementing the inner
	// per-token limiter: random well-formed credentials cannot force unbounded
	// Kubernetes API reads or grow arbitrary token buckets. nil disables it.
	DeployHookLookupRateLimiter *RateLimiter
	// SandboxConnectRateLimiter is the IP-keyed budget of the public sandbox
	// connect redeem routes, which sit outside the auth gate. Only a refused
	// token spends it (RefusedCredentialMiddleware): a redeemed token was
	// minted under Render's per-user exec or file-transfer rate, and counting
	// redeems here held a caller to 60 execs a minute. nil disables it.
	SandboxConnectRateLimiter *RateLimiter
	// MaxBodyBytes, when positive, caps request bodies, a GET's included, at this
	// many bytes, returning 413 for oversized payloads. 0 disables the check.
	MaxBodyBytes int64

	// Onboard, when set (the control-plane store is wired), mints a personal
	// tenant for a human identity on first login. nil => store off: no mint.
	Onboard tenancy.Onboarding

	// MCPGoingAway, once closed, ends every held MCP GET stream, so its
	// client opens it again on another replica and shutdown is not held up
	// by it (w37/m990). nil holds each one until its client leaves.
	MCPGoingAway <-chan struct{}
	// StreamLeaseStore, when set (control-plane Postgres), holds the caps of
	// MCP's listening streams across every replica; nil keeps them per
	// replica. mcpListens is this replica's count of them.
	StreamLeaseStore core.StreamLeaseStore
	mcpListens       core.StreamLeases
	// MCPListenCaps are the caps of MCP's listening streams (zero:
	// DefaultMCPListenCaps).
	MCPListenCaps core.StreamCaps

	// OriginMetrics, when set, records bex-api's own request telemetry — the
	// per-route HTTP histogram plus the GraphQL-operation and MCP-tool
	// dimensions (docs/ADR088 §6). nil (tests) observes nothing;
	// the HTTP families are recorded by the middleware cmd/api wraps each
	// listener with, not from here. See httpmetrics.go.
	OriginMetrics *OriginMetrics

	schema graphql.Schema
	// gqlValidationRules can append observation rules in tests. Nil uses the
	// standard server rules.
	gqlValidationRules []graphql.ValidationRuleFn
	// gqlBudget overrides gqlExecTimeout in tests; zero means gqlExecTimeout.
	gqlBudget time.Duration
	// requestBudget overrides core.RequestBudget in tests; zero means it.
	requestBudget time.Duration

	mcpOnce   sync.Once
	mcpServer *mcp.Server
	// mcpSessions is Deps.MCPSessions, or this process's own store.
	mcpSessions MCPSessionStore
	// toolsetServers holds the narrow per-toolset MCP servers (ADR094 D1),
	// built once on first use like mcpServer.
	toolsetMu      sync.Mutex
	toolsetServers map[string]*mcp.Server
}

type accountStore interface {
	accounts.Store
	members.AccountMemberStore
}

// Deps bundles the injected backends the feature services need — the seams that
// keep the domain layer clientset/HTTP-free (nil leaves a verb reporting its
// "…Unavailable" sentinel). NewServer wires them onto the services in one place.
type Deps struct {
	PodLogs       logs.PodLogSource
	PodLogsFollow logs.PodLogStream
	// LogHistory, when set (BEX_LOKI_URL), backs QueryLogs/Logs with durable Loki
	// history that survives pod restarts. nil => those reads use live pod logs
	// (byte-identical to before). The SSE tail always stays on pod logs.
	LogHistory logs.LogHistorySource
	// LogLabelValues, when set (BEX_LOKI_URL), backs list_log_label_values /
	// GET /v1/logs/values — filter-value discovery over the store's labels.
	LogLabelValues logs.LogLabelValuesSource
	// LogFirstLines, when set (BEX_LOKI_URL), reads when a cron job's runs
	// began, many runs at once, to list them in that order (w6/373).
	LogFirstLines        logs.LogFirstLinesSource
	ResourceMetrics      metrics.ResourceMetricsSource
	ResourceMetricsRange metrics.ResourceMetricsRangeSource
	// ResourceLimitRange, when set (BEX_PROM_URL, same Prometheus as the usage
	// history), backs percentage mode's per-timestamp denominators
	// (kube-state-metrics limit history, w5/m90). nil => percentage mode
	// divides by the pods' current spec limits.
	ResourceLimitRange metrics.ResourceLimitRangeSource
	RequestMetrics     metrics.RequestMetricsSource
	// RequestLogMetrics, when set (BEX_LOKI_URL), serves host/path-filtered
	// request metrics from the Traefik access log in Loki — the only store with a
	// per-request host/path axis (w5/m58). nil => a host/path-filtered read
	// reports core.ErrLogStoreUnavailable (the Logs-tab 503 pattern).
	RequestLogMetrics metrics.RequestMetricsSource
	// PathFilterSuggestions, when set (BEX_LOKI_URL), backs
	// GET /v1/metrics/filters/path and GraphQL metricsPathFilterSuggestions
	// from the most recent 5,000 matching Traefik access-log lines (w34/m587).
	// nil => core.ErrLogStoreUnavailable (503).
	PathFilterSuggestions metrics.PathFilterSuggestionsSource
	MonthToDateBandwidth  metrics.MonthToDateBandwidthSource
	// EgressAttackWindows, when set (BEX_CP_DB_URI), takes the hours of a
	// DDoS attack window out of the Outbound Bandwidth footer, as they are
	// out of the bill (w4/m709).
	EgressAttackWindows metrics.AttackWindowReader
	// RouterHistory, when set (BEX_CP_DB_URI), keeps a removed custom
	// domain's or disabled subdomain's traffic in a service's metrics
	// (w6/m869).
	RouterHistory       egressquery.RouterHistory
	MetricsFilterValues metrics.MetricsFilterValuesSource
	// InstanceFilterValues, when set (BEX_PROM_URL), discovers historical pod
	// names from Prometheus cAdvisor series over [start, end] (w34/m588).
	InstanceFilterValues metrics.InstanceFilterValuesSource
	// HTTPFilterValues, when set (BEX_LOKI_URL), discovers observed HTTP hosts
	// and status codes (including host/statusCode cross-filtering) from Loki's
	// Traefik access-log streams (w34/m588).
	HTTPFilterValues metrics.HTTPFilterValuesSource
	// DiskUsage/DBConnections/ReplicationLag (w3/m10) back the datastore-scoped
	// metrics (Database/KeyValue disk usage; Postgres connections + replication
	// lag). nil => those metrics report core.ErrMetricsUnavailable, same as the
	// App-scoped Prometheus-backed metrics above.
	DiskUsage      metrics.DiskUsageSource
	DBConnections  metrics.DBConnectionsSource
	PostgresGauges metrics.PostgresGaugeSource
	ReplicationLag metrics.ReplicationLagSource
	KeyValueStats  metrics.KeyValueStatsSource
	// DatastoreResource backs a datastore's own cpu/memory and their limits
	// (w1/m180). nil => ErrMetricsUnavailable.
	DatastoreResource metrics.DatastoreResourceSource
	// DatastoreActivity (Prometheus) and LockWaits (Loki) back Render's
	// database-activity and disk graphs (w7/m430). nil => ErrMetricsUnavailable
	// and ErrLogStoreUnavailable respectively.
	DatastoreActivity metrics.DatastoreActivitySource
	LockWaits         metrics.LockWaitsSource
	APIKeys           apikeys.APIKeyStore
	// Account deletion is durable control-plane orchestration. These seams are
	// nil in DB-less mode, leaving the stable API available but unavailable.
	AccountStore  accountStore
	AccountOAuth  accounts.SubjectCleaner
	AccountKratos accounts.IdentityCleaner
	// SSHKeysStore persists identity-scoped public keys and resolves their
	// fingerprints for the separately deployed SSH gateway. nil => management
	// verbs report ErrSSHKeysUnavailable.
	SSHKeysStore sshkeys.Store
	// AppearanceStore keeps an account's Dashboard and Log Explorer themes
	// (w3/m531). nil => the verbs report THEME_SETTINGS_UNAVAILABLE.
	AppearanceStore appearance.Store
	// AvatarStore keeps account and workspace avatars and their upload slots
	// (w1/m648). nil => the verbs report AVATARS_UNAVAILABLE and every
	// avatarDownload reads null.
	AvatarStore   avatars.Store
	RouterURL     string
	RouterSecret  string
	RouterMembers router.MemberStore
	// SandboxClient is the OpenSandbox lifecycle client (pillar 5, ADR042/w3/m32);
	// nil (BEX_OPENSANDBOX_URL unset) => the sandbox verbs report
	// ErrSandboxesUnavailable and the feature is not registered. SandboxTemplates
	// fixes the registered image(s); SandboxKeys mints per-workspace tenant keys
	// (nil => single-tenant OpenSandbox).
	SandboxClient          *sandbox.Client
	SandboxTemplates       map[string]sandbox.Template
	SandboxKeys            sandbox.KeyProvider
	SandboxDefaultPlan     sandbox.Plan
	SandboxDefaultTemplate string
	SandboxMeter           *sandbox.Meter
	// SandboxActivity is the exec/file activity record behind sandbox idle
	// suspension (w2/m278); nil (store off) disables idle suspension.
	SandboxActivity sandbox.ActivityStore
	// SandboxNames holds Render sandbox names (w5/m287); nil refuses --name.
	SandboxNames sandbox.NameStore
	// SandboxRecords keeps each sandbox's record past its end (w3/m318); nil
	// answers an ended sandbox as not found.
	SandboxRecords sandbox.RecordStore
	// SandboxExposedPorts is the exposed set the sandbox-ports edge serves
	// (w22/m937) and the ports verbs write (w22/m939); nil exposes nothing.
	SandboxExposedPorts sandbox.ExposedPortStore
	// SandboxPortsDomain is the domain of sandbox port hosts; empty serves no
	// ports verb (w22/m939).
	SandboxPortsDomain string
	// SandboxLifecycle holds each sandbox's lifecycle events, the timeline of
	// the dashboard's sandbox drawer (w1/m658); nil records none.
	SandboxLifecycle sandbox.LifecycleStore
	// SandboxBilledUsage reads what the bill charges one sandbox, a sandbox
	// drawer's Cost (w1/m759); nil answers no cost.
	SandboxBilledUsage sandbox.BilledUsageStore
	// SandboxExecutions holds Render's sandbox execution history (w32/m298);
	// nil answers the /execs reads as unavailable.
	SandboxExecutions sandbox.ExecutionStore
	// SandboxGroups holds Render's sandbox groups and each sandbox's group
	// (w22/m311); nil (store off) serves no group route, refuses a create that
	// names a group and enforces no concurrency limit.
	SandboxGroups sandbox.GroupStore
	// SandboxSharedFilesystems holds Render's shared filesystems (w6/m888);
	// nil (store off) answers their routes 503.
	SandboxSharedFilesystems sandbox.SharedFilesystemStore
	// SandboxSharedFilesystemAgent is the shared filesystem store's agent
	// (BEX_SFS_AGENT_URL, w6/m888 t004); nil refuses a sandbox create that
	// mounts a shared filesystem with 503 SHARED_FILESYSTEMS_UNAVAILABLE.
	SandboxSharedFilesystemAgent *sandbox.SharedFilesystemAgent
	// SandboxImages imports Render's sandbox images into the sandbox registry
	// (w2/m358); nil answers the image routes 503.
	SandboxImages *sandbox.Images
	// SandboxSnapshots keeps Render's sandbox snapshots (w32/m285); nil answers
	// the snapshot routes 503. It needs SandboxImages.
	SandboxSnapshots *sandbox.Snapshots
	// SandboxCredentials holds Render's sandbox group credentials metadata and
	// version history (w2/m532, ADR122); nil answers the credential routes 503.
	SandboxCredentials sandbox.CredentialStore
	// SandboxBroker makes allow-all and allow-list /v1/sandboxes Pods trust
	// bex-ssh-gateway's credential broker (w2/m535, ADR122 D6); with nil, every
	// Pod trusts public roots alone.
	SandboxBroker *sandbox.BrokerConfig
	// SandboxMaxGroups caps a workspace's groups (BEX_SANDBOX_MAX_GROUPS_PER_WORKSPACE,
	// Render's 10; 0 = uncapped), SandboxMaxGroupConcurrency is the ceiling and
	// default of a group's concurrencyLimit (BEX_SANDBOX_MAX_GROUP_CONCURRENCY,
	// Render's 10,000; 0 = none; the plan's per-group number caps it below that)
	// and SandboxMaxActive is a platform ceiling on a workspace's active
	// sandboxes across its groups (BEX_SANDBOX_MAX_ACTIVE_PER_WORKSPACE; 0 =
	// none, as on Render).
	SandboxMaxGroups           int
	SandboxMaxGroupConcurrency int
	SandboxMaxActive           int
	// SandboxStorage reads a workspace's retained sandbox image bytes and
	// SandboxMaxStorageBytes caps them (BEX_SANDBOX_MAX_STORAGE_GB_PER_WORKSPACE,
	// ADR104 D11; 0 = none): past it a suspend answers 429 SANDBOX_STORAGE_LIMIT.
	SandboxStorage         sandbox.StorageUsage
	SandboxMaxStorageBytes int64
	// SandboxExec wires `render ea sandbox exec` (w3/m33) — bex-api authorizes and
	// reverse-proxies the SSE from the isolated gateway; nil => the exec verb 503s.
	SandboxExec *sandbox.ExecConfig
	// SandboxSessionEgress renders the namespaced Cilium policy before an agent
	// session sandbox starts and narrows it at the setup→agent boundary.
	SandboxSessionEgress sandbox.SessionEgress
	// SandboxEgress installs a Render allow-list sandbox's per-sandbox Cilium
	// policy (w32/m283); nil refuses allow-list creates.
	SandboxEgress sandbox.SandboxEgress
	// Agent sessions are durable control-plane resources that delegate runtime
	// mechanism to SandboxClient. All five dependencies are mandatory: the DB
	// row, first-class OpenFGA tuple writer, sandbox lifecycle, HMAC signer, and
	// browser-reachable gateway origin form one fail-closed feature.
	AgentSessionStore agentsessions.Store
	// AgentEnvironmentStore persists each workspace's agent environment
	// (w10/m17); nil ⇒ defaults only.
	AgentEnvironmentStore agentsessions.EnvironmentStore
	// AgentMetaRouteMaxSessions caps live muse sessions across every workspace
	// on the one Meta key (BEX_AGENT_META_ROUTE_MAX_SESSIONS); 0 ⇒ default.
	AgentMetaRouteMaxSessions int
	// AgentSpendStore reads the agent-model spend controls (ADR091 D5,
	// D10.1): the trust tier's session limit and the environment's spend
	// fields; nil ⇒ neither.
	AgentSpendStore agentsessions.SpendStore
	// AgentSpendCharging reports whether the mint's threshold charger is
	// wired (the agent-model meter is released), so the environment view
	// promises no threshold charge a held-meter deployment cannot make.
	AgentSpendCharging bool
	// AgentModelCostStore reads a session's platform-route model cost per
	// turn (ADR091 D6); nil ⇒ every session reads zero cost.
	AgentModelCostStore agentsessions.ModelCostStore
	// AgentComputeStore reads the sandbox compute attributed to a session
	// (w9/m178); nil ⇒ outcome.cost carries model cost only.
	AgentComputeStore agentsessions.ComputeStore
	// AgentModelKeyChanged is told when a workspace's own model key is set or
	// cleared (agentsessions.Service.ModelKeyChanged); nil ⇒ nobody listens.
	AgentModelKeyChanged func(workspaceID string)
	// AgentAttachments and AgentAttachmentStore are the ADR095 attachment
	// bucket and table; either nil ⇒ attachments are unavailable.
	AgentAttachments     agentsessions.AttachmentObjects
	AgentAttachmentStore agentsessions.AttachmentStore
	// AgentSkillStore is the ADR099 workspace skills table; nil ⇒ skills
	// unavailable.
	AgentSkillStore agentsessions.SkillStore
	// AgentSecretScopeStore holds workspace agent secret scopes (w9/m385,
	// ADR098 D9); nil ⇒ every agent secret is explicit.
	AgentSecretScopeStore agentsessions.SecretScopeStore
	// AgentRepoEnvironmentStore holds repository environments (ADR109); nil ⇒
	// none, and the verbs answer unavailable.
	AgentRepoEnvironmentStore agentsessions.RepoEnvironmentStore
	// AgentRepoEnvironmentBuildStore holds repository environment builds
	// (ADR111); nil ⇒ no build runs and sessions run their setup steps.
	AgentRepoEnvironmentBuildStore agentsessions.RepoEnvironmentBuildStore
	// AgentAutomationStore is the ADR101 agent automations table; nil =>
	// automations unavailable.
	AgentAutomationStore agentsessions.AutomationStore
	// AgentFeedbackStore reads the PR feedback behind steering turns
	// (w9/m344, ADR047 D11); nil leaves turnOrigins out.
	AgentFeedbackStore agentsessions.FeedbackReader
	// AgentQueueStore is the durable queue of messages sent while an agent
	// turn runs (ADR047 D12); nil answers such a message with the
	// in-flight refusal.
	AgentQueueStore agentsessions.QueueStore
	// AgentRetainedImageStore holds the handles of stopped turns' retained
	// disks (ADR047 D12, w22/m413); nil keeps nothing, and every turn starts
	// from a fresh sandbox.
	AgentRetainedImageStore agentsessions.RetainedImageStore
	// AgentInterruptRetention is how long a stopped turn's disk is kept
	// (BEX_AGENT_INTERRUPT_RETENTION); 0 keeps nothing.
	AgentInterruptRetention time.Duration
	// AgentRegistryHosts is the session-egress package-registry catalog,
	// reported by the agent environment for display.
	AgentRegistryHosts       []string
	AgentSessionTuples       agentsessions.TupleWriter
	AgentSessionTicketSecret []byte
	AgentSessionGatewayURL   string
	AgentGitProxyURL         string
	// AgentModelProxyURL (BEX_AGENT_MODEL_PROXY_URL) is the mandatory internal
	// gateway model-proxy origin (ADR062/ADR064). Sessions receive a placeholder
	// model credential + this per-session base URL, and the session egress policy
	// admits the proxy in place of the vendor host. Empty disables session mutation.
	AgentModelProxyURL string
	// AgentEgressProxyURL (BEX_AGENT_EGRESS_PROXY_URL) is the gateway egress
	// proxy origin full-tier sandboxes use (w10/m19); empty uses the default.
	AgentEgressProxyURL string
	// AgentSandboxIdleTTL is the idle grace (w2/m67, w10/m15, w6/m563): a
	// finished turn's sandbox of a session a person started is terminated once
	// it has been idle this long (an Enterprise workspace may set its own; an
	// automation's or a child's closes at once). Zero ⇒ no grace (reap as soon
	// as no editor is connected, ADR054 D6 behavior).
	AgentSandboxIdleTTL time.Duration
	// AgentTurnTimeout bounds one agent turn (w5/m80 t002, BEX_AGENT_TURN_TIMEOUT).
	// Injected into the sandbox as BEX_AGENT_TURN_TIMEOUT_MS so a hung turn is
	// bounded here, not by the driver's 4h fallback. Zero ⇒ the 30m default.
	AgentTurnTimeout time.Duration
	// AgentTurnIdleTimeout bounds how long one turn may make no progress
	// (BEX_AGENT_TURN_IDLE_TIMEOUT), injected as BEX_AGENT_TURN_IDLE_TIMEOUT_MS;
	// AgentTurnTimeout is its ceiling. Zero ⇒ the 30m default.
	AgentTurnIdleTimeout time.Duration
	// AgentToolCallTimeout bounds how long one tool call may pause the idle
	// bound (BEX_AGENT_TOOL_CALL_TIMEOUT), injected as
	// BEX_AGENT_TOOL_CALL_TIMEOUT_MS. Zero ⇒ the 2h default.
	AgentToolCallTimeout time.Duration
	// AgentStatusRetryWindow is the Completer's window for transient
	// status-read failures (BEX_AGENT_STATUS_RETRY_WINDOW). Zero ⇒ the 10m
	// default.
	AgentStatusRetryWindow time.Duration
	// FreeInstanceHours overrides the monthly Free instance-hours allowance
	// (BEX_FREE_INSTANCE_HOURS, w8/m139); 0 means 750.
	FreeInstanceHours float64
	// CrashLoopSuspendAfter overrides the crash-loop suspension window
	// (BEX_CRASHLOOP_SUSPEND_AFTER, w2/m253); 0 means 24h.
	CrashLoopSuspendAfter time.Duration
	// DirectEgress reads each service's traffic to the public internet for
	// the Free high-egress sweeper (w5/m777); nil (no BEX_PROM_URL) leaves the
	// sweeper off.
	DirectEgress highegress.Meter
	// FreeHighEgressBytes overrides the traffic in a rolling day that
	// suspends a Free web service (BEX_FREE_HIGH_EGRESS_BYTES, w5/m777); 0
	// means highegress.DefaultThresholdBytes.
	FreeHighEgressBytes int64
	// MaxBlueprintGroupings caps a workspace's durable Blueprint project and
	// environment counts (BEX_MAX_BLUEPRINT_GROUPINGS, default 1000; 0
	// disables) — the w1/049 #5 abuse bound, refused with
	// BLUEPRINT_GROUPING_LIMIT identically across REST/GraphQL/MCP.
	MaxBlueprintGroupings int
	// ImageCompatibilityWorkspaces opts newly created Docker/image apps in these
	// workspaces ("*" for all) into the render-v1 container policy (w6/m149).
	ImageCompatibilityWorkspaces map[string]bool
	// PrivateImagePortsDisabled is BEX_PRIVATE_IMAGE_PORTS=off: the rollback
	// switch for image-derived private ports (ADR089 § Port slice decisions).
	PrivateImagePortsDisabled bool
	// OutboundIPs is BEX_OUTBOUND_IPS, the published egress set every tenant
	// service's outbound IPs answer (ADR125 D2); nil reads the tenant nodes.
	OutboundIPs []string
	// MaxEnvGroupsPerWorkspace caps a workspace's environment-group count
	// (BEX_MAX_ENV_GROUPS_PER_WORKSPACE, default 100; 0 disables) — round-11 #3:
	// group metadata shares one index, so the cap bounds every tenant's
	// list/name-resolution sweep; refused with ENV_GROUP_LIMIT across surfaces.
	MaxEnvGroupsPerWorkspace int

	// AgentMaxLiveSandboxesPerWorkspace caps the concurrent live agent-session
	// sandboxes one workspace may hold (ADR059 D6 / w2/m67). Zero ⇒ uncapped.
	AgentMaxLiveSandboxesPerWorkspace int
	// SSHHost is the public gateway hostname advertised through Render's
	// serviceDetails.sshAddress field. Empty disables SSH address advertising.
	SSHHost string
	// ShellTicketSecret and ShellWSURL wire the Browser Web Shell
	// (docs/ADR035-ssh.md § Browser Web Shell): the HMAC key shared only with the
	// isolated gateway (BEX_SHELL_TICKET_SECRET) and the browser-reachable gateway
	// WebSocket origin (BEX_SHELL_WS_URL) handed to the terminal. Either empty =>
	// the ticket verb returns 503; native `ssh` is unaffected. bex-api never gains
	// pods/exec.
	ShellTicketSecret []byte
	// DiskSnapshots lists the objects the operator's nightly disk-snapshot Job
	// writes, and DiskSnapshotSecret signs the 24-hour keys a listing hands out
	// (docs/ADR082-persistent-disks.md D5). Either unset ⇒ the snapshot verbs
	// report unavailable; disks themselves are unaffected.
	DiskSnapshots      apps.DiskSnapshotLister
	DiskSnapshotSecret []byte
	ShellWSURL         string
	Store              apps.IntentStore
	AppPlacements      apps.PlacementReader
	// Secrets is the shared OpenBao-backed store both the env-vars/secret-files
	// feature and the env-groups feature read/write through (docs/ADR013-secrets.md). One
	// instance, wired into both services below. nil => those verbs 503.
	Secrets core.SecretKV
	// DeployStore, when set (the control-plane store is wired), backs the
	// deploy-history feature (w2/m5). nil => its verbs answer
	// core.ErrDeploysUnavailable (deploy history has no CR-only equivalent).
	DeployStore deploys.DeployStore
	// DeployBuildNamespace is BEX_BUILD_NAMESPACE (w2/m10) — the namespace
	// Cancel looks for a repo-backed App's in-flight build Job in; must match
	// the operator's own BEX_BUILD_NAMESPACE for the Job identity to resolve.
	// Empty falls back to the App's own namespace (the operator's own default).
	DeployBuildNamespace string
	// DeployKpackNamespace is BEX_KPACK_BUILD_NAMESPACE: where the operator has
	// kpack build a buildpack release, for its Cancel and its build log. Empty
	// is in DeployBuildNamespace.
	DeployKpackNamespace string
	// DeployHookBaseURL is BEX_API_PUBLIC_URL — the externally reachable API
	// origin used to make secret deploy-hook URLs copy-ready for CI systems.
	DeployHookBaseURL string
	// EventStore, when set (the control-plane store is wired), backs the
	// per-service events feed — a view over deploys, audit_events, and typed
	// service_event_facts. nil => the feed answers core.ErrEventsUnavailable.
	EventStore events.EventStore
	EventFacts store.EventFactWriter
	// CronRunHistory reads cron runs past the App.status.runs window (w3/m366).
	CronRunHistory store.CronRunHistory
	// CronRunActors records who triggered and canceled each cron run (w4/631).
	CronRunActors store.CronRunActors
	// BaseDomain is BEX_BASE_DOMAIN (the PSL-safe platform wildcard domain)
	// — the apps service names custom-domain DNS targets `<app>.<BaseDomain>` from it.
	// Empty falls back to deriving the platform host from an App's status URLs.
	BaseDomain string
	// ReservedDomains is BEX_RESERVED_DOMAINS: the zones no tenant may claim a
	// custom domain at or under, replacing the default around the platform
	// hosts. Empty keeps the default.
	ReservedDomains []string
	// ACMEDelegationZone is BEX_ACME_DELEGATION_ZONE: where a wildcard custom
	// domain's `_acme-challenge` CNAME points (w4/m326). Empty refuses
	// wildcards.
	ACMEDelegationZone string
	// EdgeIPv4 is BEX_EDGE_IPV4: the committed edge address an apex custom
	// domain's A-record fallback names (w4/740). Empty shows none.
	EdgeIPv4 string
	// MCPEgressIPs is BEX_MCP_EGRESS_IPS: the addresses query_render_postgres
	// names when a database's IP allowlist misses one (w37/m944). nil: unknown.
	MCPEgressIPs []netip.Addr
	// ProxiedHosts detects Cloudflare-proxied custom domains so the service
	// and environment allowlist responses can warn that the allowlist sees
	// Cloudflare's edge there (w1/m171). nil (tests) detects nothing.
	ProxiedHosts *core.ProxiedHostDetector
	// Region is BEX_REGION, the platform's placement. Only sandboxes read it,
	// by its public alias (resourcemeta.RenderRegion); a service, Postgres or
	// Key Value reads back the region it records (resourcemeta.ResourceRegion,
	// ADR128). It is never inferred from an object-store or provider setting.
	Region string
	// Workspace lifecycle (w6/m1): the control-plane store seam + the OpenFGA
	// grant/revoke sides + the projector nudge. All nil when BEX_CP_DB_URI is
	// unset — the workspace verbs then answer ErrWorkspacesUnavailable.
	WorkspaceStore           workspaces.WorkspaceStore
	WorkspaceCreationStore   workspaces.WorkspaceCreationStore
	WorkspaceCreationBilling workspaces.WorkspaceCreationBilling
	// WorkspaceCustomerEmail keeps the Stripe Customer's email in step with
	// the workspace's billing email (w6/m627). Nil when Stripe is off.
	WorkspaceCustomerEmail workspaces.CustomerEmailSetter
	// WorkspaceCustomerName renames the Stripe Customer, its invoices'
	// Bill-to, when the workspace is renamed (w6/m628). Nil when Stripe is
	// off.
	WorkspaceCustomerName workspaces.CustomerNameFollower
	WorkspaceGranter      workspaces.WorkspaceGranter
	WorkspaceRevoker      workspaces.WorkspaceRevoker
	// OrgTuples keeps OpenFGA's org tuples in step with the organization rows
	// (w7/m464, ADR115 D5): the OpenFGA checker when authz is wired.
	OrgTuples core.OrganizationTupleWriter
	// EnterpriseEntitlement is the operator-approved allow-list for the custom
	// Enterprise workspace tier. Nil keeps that tier unavailable by default.
	EnterpriseEntitlement workspaces.EnterpriseEntitlement
	// OpsWorkspaceID pins the platform ops workspace (BEX_OPS_WORKSPACE,
	// docs/ADR088-platform-observability-ui.md §4): the workspaces service
	// refuses to delete it (its membership is the observability-UI operator
	// ACL). Empty (unset) => no pin, byte-identical behavior.
	OpsWorkspaceID string
	WorkspaceKick  func()
	// WorkspacePreCascadePurgers run in workspaces.Service.Delete BEFORE the
	// tenant row is dropped (retry-safe teardown of secrets, env groups,
	// Databases/KeyValues, sandboxes, Stripe); WorkspacePostCascadePurgers run
	// after it (the App CRs, which the projector would otherwise resurrect). See
	// workspaces.WorkspacePurger.
	WorkspacePreCascadePurgers  []workspaces.WorkspacePurger
	WorkspacePostCascadePurgers []workspaces.WorkspacePurger
	// WorkspaceBillingPurger cancels the Stripe Subscription; NewServer runs it
	// after every other pre-cascade purger (ADR091 D10.4: a retry after it has
	// run settles nothing). Nil when Stripe is disabled.
	WorkspaceBillingPurger workspaces.WorkspacePurger
	// WorkspaceSettler charges a workspace's unbilled usage before workspace
	// or account deletion (ADR091 D10.4); nil when Stripe is disabled.
	WorkspaceSettler workspaces.WorkspaceSettler
	// Workspace members & roles (w4/m12): the same control-plane store + OpenFGA
	// role grant/revoke sides, plus the invite Mailer and the dashboard origin the
	// invite email links to. Store nil (BEX_CP_DB_URI unset) => the member verbs
	// answer ErrMembersUnavailable; Mailer nil (no SMTP) => invites are recorded
	// but not emailed.
	MembersStore   members.MembersStore
	MembersGranter members.RoleGranter
	MembersRevoker members.RoleRevoker
	Mailer         members.Mailer
	InviteBaseURL  string
	// MembersRequireVerifiedInviteEmail refuses accepting an invite until the
	// caller's email is Kratos-verified (BEX_REQUIRE_VERIFIED_INVITE_EMAIL).
	MembersRequireVerifiedInviteEmail bool
	// KeyBinder, when set (the control-plane store is wired), ties each minted
	// API key to the caller's tenant (w1/m9). nil => keys mint unbound (store off).
	KeyBinder apikeys.KeyBinder
	// OrganizationKeys holds an organization's audit-log keys (w1/m657); nil
	// (store off) => those verbs answer unavailable.
	OrganizationKeys apikeys.OrganizationKeyStore
	// Onboard, when set (the control-plane store is wired), mints a personal
	// tenant for a human identity on first login (w1/m9). nil => store off: no mint.
	Onboard          tenancy.Onboarding
	OAuthRevocations RevocationStore
	// OAuthAccess: see Server.OAuthAccess. Built with the control-plane store
	// and Hydra's admin URL.
	OAuthAccess cliauth.OAuthAccess
	// SignIns: see Server.SignIns. Built with the control-plane store.
	SignIns *signins.Recorder
	// Usage is the month-to-date usage verb (w8/m2), built with the
	// control-plane store. nil => NewServer mounts it store-less, answering
	// core.ErrUsageUnavailable (503).
	Usage *usage.Service
	// Billing is the Stripe-hosted customer-onboarding provider. nil preserves a
	// stable REST/GraphQL/MCP contract whose verbs fail with 503 while Stripe is
	// disabled, instead of making the schema depend on process environment.
	Billing      billing.HostedProvider
	BillingState billing.LifecycleReader
	// BillingEligibility is the payment-eligibility read billing readiness
	// takes the card refusal at binding from (ADR091 D10.5–D10.6); nil
	// reports none.
	BillingEligibility billing.PaymentEligibilityStore
	// BillingRemoval removes a workspace's payment method (w10/m1209); nil
	// answers 503, as Billing does.
	BillingRemoval *billing.PaymentMethodRemoval
	// BillingInfo reads and writes the company name, address and tax ID on
	// the workspace's Stripe Customer (w6/m628); nil answers 503, as Billing
	// does.
	BillingInfo billing.BillingInfoProvider
	// Identities resolves owner/member email + MFA for the owners/members read
	// API (w6/m2) — Kratos' admin API (BEX_KRATOS_ADMIN_URL). Nil omits those
	// fields (honest subset) rather than failing the request.
	Identities workspaces.IdentityReader
	// TwoFactorChanged drops the enforcement gate's cached copy of a
	// workspace's "require two-factor" setting the moment an admin changes it
	// (w22/m402). cmd/api wires it to twofactor.Gate.Invalidate; nil when
	// nothing enforces.
	TwoFactorChanged func(key string)
	// GoogleLogin is the Google-login setting's lock-out guard (w7/m465):
	// twofactor.Gate's own check for the acting admin. Nil when the gate
	// cannot look up Google accounts, which refuses turning the setting on.
	GoogleLogin workspaces.GoogleLoginChecker
	// LoginAssessor is the gate's assessment behind the enable confirmation of
	// a login requirement (w7/m471): twofactor.Gate. Nil answers that read
	// with "could not check".
	LoginAssessor workspaces.LoginAssessor
	// TwoFactorReminders keeps each workspace's last day of 2FA reminders
	// (w1/m647): *store.PGStore. Nil (or a nil Mailer) leaves Send reminders
	// answering WORKSPACE_2FA_REMINDERS_UNAVAILABLE.
	TwoFactorReminders workspaces.TwoFactorReminderDays
	// Audit backs the audit-log read verb (w4/m10). cmd/api/main.go builds it
	// and starts its retention loop when BEX_CP_DB_URI is set. nil => NewServer
	// mounts it store-less, answering core.ErrAuditUnavailable (503).
	Audit *audit.Service
	// StripeWebhook mounts outside OAuth because Stripe authenticates with its
	// webhook signature. The handler itself must fail closed on a bad signature.
	StripeWebhook http.Handler
	// OIDCIssuer is the Managed OIDC issuer (ADR116); nil leaves it unmounted.
	OIDCIssuer *oidcissuer.Issuer
	// GitHub App integration (docs/ADR026-github-integration.md). GitHubClient is the
	// GitHub REST client (nil when BEX_GITHUB_APP_* unset); GitHubStore is the
	// git_connections store (nil when BEX_CP_DB_URI unset). Either nil => the
	// git-connect verbs report core.ErrGitHubUnavailable. GitHubStateSecret is
	// the app private key's PEM bytes, reused to HMAC-sign the short-lived browser
	// callback state. DashboardURL is where the install callback redirects.
	GitHubClient      github.APIClient
	GitHubStore       github.ConnectionStore
	GitHubStateSecret []byte
	// GitHubInstallVerifier makes the browser callback prove installation
	// administration (F2). nil leaves existing connections available but makes
	// every new installation binding fail closed.
	GitHubInstallVerifier github.InstallationVerifier
	DashboardURL          string
	// MaxGitConnectionsPerWorkspace caps how many GitHub installations one
	// workspace may connect (BEX_MAX_GIT_CONNECTIONS_PER_WORKSPACE, ADR078 §2;
	// default 10, 0 disables).
	MaxGitConnectionsPerWorkspace int
	// MaxWorkspacesPerGitInstallation is its mirror under N:N: how many
	// workspaces ONE installation may serve (BEX_MAX_WORKSPACES_PER_GIT_INSTALLATION,
	// ADR078 §2; default 10, 0 disables), which also bounds the push webhook's
	// fan-out (§4a).
	MaxWorkspacesPerGitInstallation int

	// RegistryCredsStore, when set (the control-plane store is wired), backs
	// the registry-credentials feature (w2/m14) — CRUD for a workspace's
	// stored external-registry credentials. nil => those verbs report
	// core.ErrRegistryCredentialsUnavailable. The secret store is the shared
	// `Secrets` field above (same OpenBao instance the env-vars feature uses).
	RegistryCredsStore registrycreds.CredentialStore
	// LogStreamStore, when set, backs Render's log stream settings
	// (/logs/streams, w6/m1002); nil answers 503. Tokens go to `Secrets`.
	LogStreamStore logstreams.Store
	// MetricsStreamStore, when set, backs Render's metrics stream
	// (/metrics-stream/{ownerId}, w6/m1003); nil answers 503. Tokens go to `Secrets`.
	MetricsStreamStore metricsstream.Store
	// MaxRegistryCredentialsPerWorkspace caps stored external-registry
	// credentials per workspace (default 50, 0 disables). Over-cap creates are
	// refused with REGISTRY_CREDENTIAL_LIMIT across all surfaces.
	MaxRegistryCredentialsPerWorkspace int
	// ImagePlatform is the hosting node pool's image platform
	// (BEX_IMAGE_PLATFORM), which isDeployableImage checks an image against
	// (w1/m673). Zero is linux/amd64.
	ImagePlatform v1.Platform
	// ImageRegistryTransport overrides the transport used by isDeployableImage
	// (BEX_IMAGE_REGISTRY_PROXY_URL, ADR125 D12, w4/m717). Nil uses
	// registryread.GuardedTransport directly.
	ImageRegistryTransport http.RoundTripper
	// CLITelemetryStore, when set (the control-plane store is wired), backs
	// the CLI-telemetry ingest feature (w5/m92) — one row per
	// `POST /v1/cli-telemetry-events` delivery. Concrete *store.PGStore (not
	// the interface) so a store-off nil stays a comparable nil instead of a
	// typed-nil trap; nil => the verb reports
	// core.ErrCLITelemetryUnavailable.
	CLITelemetryStore *store.PGStore

	// MaxCustomDomainsPerService and MaxCustomDomainsPerWorkspace cap
	// custom-domain cardinality (codex-security round 18; defaults 100/500, 0
	// disables). Over-cap claims are refused with CUSTOM_DOMAIN_LIMIT across
	// all surfaces.
	MaxCustomDomainsPerService   int
	MaxCustomDomainsPerWorkspace int
	// CustomDomainMeter (BEX_STRIPE_CUSTOM_DOMAIN_METER=1): an add past the
	// plan's included custom domains asks for a payment method (w33/m919).
	CustomDomainMeter bool

	// NotificationsStore, when set (the control-plane store is wired), backs
	// the deploy-notification settings verbs (w3/m9). nil => those verbs
	// report core.ErrNotificationsUnavailable (503). Delivery reuses Mailer
	// above (mailer.SMTP satisfies both members.Mailer and
	// notifications.Mailer structurally) — nil Mailer leaves NotifyDeploy a
	// silent no-op, same degrade-quietly shape as invite delivery.
	NotificationsStore notifications.NotificationsStore
	// SlackApp is bex's Slack app for Connect Slack (w6/m1034); the zero value
	// leaves the Slack destination unavailable.
	SlackApp notifications.SlackApp
	// PushAvailable is true only when an explicitly configured transport passed
	// startup validation. It lets clients distinguish permission denial from a
	// server-disabled channel without exposing provider configuration.
	PushAvailable bool
	// WebPushAvailable is true only when VAPID composition passed startup
	// validation. Independent of Expo so native availability stays byte-identical.
	WebPushAvailable bool
	// WebPushVAPIDPublicKey is the browser applicationServerKey. Empty when unset.
	WebPushVAPIDPublicKey string
	// ProjectsStore, when set (the control-plane store is wired), backs the
	// project grouping verbs (w1/m31). nil => those verbs report
	// projects.ErrProjectsUnavailable (503).
	ProjectsStore projects.ProjectStore
	// EnvironmentsStore, when set (the control-plane store is wired), backs the
	// environment grouping verbs layered on top of Projects. nil => those
	// verbs report environments.ErrEnvironmentsUnavailable (503).
	EnvironmentsStore environments.EnvironmentStore
	// EnvGroupsStore, when set (the control-plane store is wired), holds every
	// non-secret fact about an environment group (w8/m114). nil => the env-group
	// verbs report core.ErrSecretsUnavailable (503), as with OpenBao unset.
	EnvGroupsStore envgroups.GroupStore
	// BlueprintsStore, when set (the control-plane store is wired), backs the
	// blueprint list/sync verbs (w2/m15). nil => list/sync report
	// ErrBlueprintsUnavailable (503); validate is always available (stateless).
	BlueprintsStore apps.BlueprintStore
	// WebhookStore, when set (the control-plane store is wired), backs the
	// outbound-webhook endpoint CRUD + delivery-history verbs (w3/m11). nil =>
	// those verbs report core.ErrWebhooksUnavailable (503). The delivery
	// worker itself is constructed and started in cmd/api/main.go (a
	// background loop, the usage/audit-sweep shape), not here.
	WebhookStore   webhooks.EndpointStore
	WebhookMetrics *webhooks.Metrics
	// JobStore, when set (the control-plane store is wired), backs the
	// one-off jobs feature (Render's /services/{id}/jobs). nil => every job
	// verb reports jobs.ErrJobsUnavailable (503).
	JobStore jobs.JobStore
	// ObjectStorage is the ADR112 object store behind Render's /v1/objects
	// routes. nil, or a service with no stores, answers the named "not offered"
	// 404 until the Wasabi credential is installed.
	ObjectStorage *objectstorage.Service
	// ObjectAccessKeys holds the S3 access keys (ADR112 D3). Nil, with no OpenBao, leaves
	// the key routes answering 503 and the disposal of a person's keys a no-op.
	ObjectAccessKeys *objectstorage.AccessKeys
	// MCPSessions holds each MCP session's selected workspace (w37/m946) where
	// every replica reads it: the control-plane store. Nil keeps it in this
	// process's memory.
	MCPSessions MCPSessionStore
}

// hostOf extracts the bare hostname (no scheme/port) from a URL like
// BEX_DASHBOARD_URL, for the apps service's reserved-host guard. Empty in,
// unparseable, or hostless => "" (guard inert for the dashboard host).
func hostOf(rawURL string) string {
	if rawURL == "" {
		return ""
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

// instanceRestarts is a deploy row's recorded restarts as the deploy log
// narrates them (w6/m772, w6/227).
func instanceRestarts(restarts []store.AppRestart) []logs.InstanceRestart {
	var out []logs.InstanceRestart
	for _, r := range restarts {
		out = append(out, logs.InstanceRestart{At: r.At, ObservedAt: r.ObservedAt, Instance: r.Instance})
	}
	return out
}

func queuedWaits(waits []store.DeployQueuedWait) []logs.QueuedWait {
	var out []logs.QueuedWait
	for _, w := range waits {
		out = append(out, logs.QueuedWait(w))
	}
	return out
}

// unpublished is what a static deploy row records its publish left out
// (w8-routine/m988), as the deploy log narrates it.
func unpublished(rec *store.DeployUnpublished) logs.Unpublished {
	if rec == nil {
		return logs.Unpublished{}
	}
	out := logs.Unpublished{More: rec.More, Files: make([]logs.UnpublishedFile, len(rec.Files))}
	for i, f := range rec.Files {
		out.Files[i] = logs.UnpublishedFile(f)
	}
	return out
}

// datastoreLogsAdapter projects the shared log service onto the datastore log
// seam. Postgres and Key Value both alias datastorelogs.Query/Entry, so one
// concrete adapter serves both fields rather than a copy per datastore.
func datastoreLogsAdapter(logSvc *logs.Service) func(context.Context, string, datastorelogs.Query) ([]datastorelogs.Entry, error) {
	return func(ctx context.Context, name string, q datastorelogs.Query) ([]datastorelogs.Entry, error) {
		entries, err := logSvc.QueryLogs(ctx, logs.LogQuery{
			App:       name,
			Search:    []string{q.Search},
			Since:     q.Since,
			End:       q.End,
			Limit:     q.Limit,
			Direction: q.Direction,
			Instance:  q.Instance,
			Resolve: func(dst *logs.LogQuery) error {
				if err := q.Resolve(); err != nil {
					return err
				}
				dst.Since, dst.End, dst.Limit = q.Since, q.End, q.Limit
				return nil
			},
		})
		if err != nil {
			return nil, err
		}
		out := make([]datastorelogs.Entry, len(entries))
		for i := range entries {
			out[i] = datastorelogs.Entry{
				Timestamp: entries[i].Timestamp,
				Message:   entries[i].Message,
				Labels:    entries[i].Labels,
			}
		}
		return out, nil
	}
}

// NewServer wires the five feature services over one core.Base + deps. Callers
// set the HTTP config fields (CORSOrigin/HydraAdminURL/KratosURL) on the result.
func NewServer(base *core.Base, d Deps) *Server {
	wireNewServerMemberWorkspaces(base, d)
	workspaceSvc := &workspaces.Service{
		Base:                  base,
		Store:                 d.WorkspaceStore,
		CreationStore:         d.WorkspaceCreationStore,
		CreationBilling:       d.WorkspaceCreationBilling,
		CustomerEmail:         d.WorkspaceCustomerEmail,
		CustomerName:          d.WorkspaceCustomerName,
		Granter:               d.WorkspaceGranter,
		Revoker:               d.WorkspaceRevoker,
		OrgTuples:             d.OrgTuples,
		EnterpriseEntitlement: d.EnterpriseEntitlement,
		OpsWorkspaceID:        d.OpsWorkspaceID,
		Kick:                  d.WorkspaceKick,
		PreCascadePurgers:     preCascadePurgers(d),
		PostCascadePurgers:    d.WorkspacePostCascadePurgers,
		Settler:               d.WorkspaceSettler,
		Identities:            d.Identities,
		TwoFactorChanged:      d.TwoFactorChanged,
		GoogleLogin:           d.GoogleLogin,
		LoginAssessor:         d.LoginAssessor,
		LoginImpactKeys:       newLoginImpactKeys(d.APIKeys, d.WorkspaceStore),
		Mailer:                d.Mailer,
		Reminders:             d.TwoFactorReminders,
		DashboardURL:          d.DashboardURL,
		// APIKeys satisfies workspaces.KeyOwnerReader structurally (KeyOwner has
		// the identical signature) — no adapter, and no cache: the lookup runs at
		// most once per GET /v1/users (cold path), only for API-key callers.
		KeyOwners: d.APIKeys,
	}
	resourceMetadata := resourcemeta.Config{DashboardBaseURL: d.DashboardURL}
	// The GitHub-connect service is also the apps deploy path's clone-token seam
	// (docs/ADR026-github-integration.md), so build it once and share it. Always
	// non-nil; its verbs 503 until BEX_GITHUB_APP_* + the store are wired.
	gh := &github.Service{
		Base:                         base,
		GitHub:                       d.GitHubClient,
		Store:                        d.GitHubStore,
		Verifier:                     d.GitHubInstallVerifier,
		StateSecret:                  d.GitHubStateSecret,
		DashboardURL:                 d.DashboardURL,
		MaxConnections:               d.MaxGitConnectionsPerWorkspace,
		MaxWorkspacesPerInstallation: d.MaxWorkspacesPerGitInstallation,
	}
	// The registry-credentials service is also the apps deploy path's
	// pull-secret seam (w2/m14), so build it once and share it, same as gh
	// above. Always non-nil; its verbs 503 until the control-plane store +
	// OpenBao are both wired.
	rc := &registrycreds.Service{
		Base: base, Store: d.RegistryCredsStore, Secret: d.Secrets,
		MaxCredentials: d.MaxRegistryCredentialsPerWorkspace,
		ImageCheck:     &registryread.Checker{Platform: d.ImagePlatform, Transport: d.ImageRegistryTransport},
		Emails:         identityEmailLookup{d.Identities},
	}
	// The CLI-telemetry ingest service is always non-nil; its verb 503s until
	// the control-plane store is wired (same convention as rc above).
	var telStore clitelemetry.TelemetryStore
	if d.CLITelemetryStore != nil {
		telStore = d.CLITelemetryStore
	}
	telSvc := &clitelemetry.Service{Base: base, Store: telStore}
	// pg and kv are also the projects and environments features' Database/
	// KeyValue grouping seam (w1/m31 extension, internal/projects.DatabaseIndex/
	// KeyValueIndex; w6/m20 extension, internal/environments' counterparts) —
	// built once and shared, same as gh/rc above.
	var exportSigner postgres.ExportURLSigner
	if base != nil {
		exportSigner = postgres.NewS3ExportSigner(base.Client)
	}
	logSvc := &logs.Service{Base: base, PodLogs: d.PodLogs, PodLogsFollow: d.PodLogsFollow, History: d.LogHistory, LabelValues: d.LogLabelValues, FirstLines: d.LogFirstLines, BuildNamespace: d.DeployBuildNamespace, KpackNamespace: d.DeployKpackNamespace}
	// A cron job's runs past status.runs write their run lines from their
	// facts (w6/393).
	if d.CronRunHistory != nil {
		logSvc.CronRuns = d.CronRunHistory.CronRunsBetween
	}
	// A one-off job's lines are read by its id through its service (w6/m998).
	if d.JobStore != nil {
		logSvc.Jobs = d.JobStore
	}
	wireNewServerDeployProgress(logSvc, d)
	var protectionStore core.EnvironmentProtectionStore
	if candidate, ok := d.Store.(core.EnvironmentProtectionStore); ok {
		protectionStore = candidate
	}
	// Datastores have no store row to retire on deletion, so their delete verbs
	// record it for usage metering (w4/m173).
	var retirements store.UsageRetirementRecorder
	if candidate, ok := d.Store.(store.UsageRetirementRecorder); ok {
		retirements = candidate
	}
	logStreams := &logstreams.Service{Base: base, Store: d.LogStreamStore, Secret: d.Secrets}
	// A deleted service's, Key Value's or Postgres's log stream override goes
	// with it, as on Render (w22/m1041, w22/081).
	logStreamOverrides := &logstreams.OverrideRemover{Service: logStreams}
	pg := &postgres.Service{
		Base:               base,
		Retirements:        retirements,
		Protection:         protectionStore,
		ExportSigner:       exportSigner,
		Owners:             workspaceSvc,
		Metadata:           resourceMetadata,
		PodLogs:            d.PodLogs,
		MCPEgressIPs:       d.MCPEgressIPs,
		LogStreamOverrides: logStreamOverrides,
	}
	pg.DatabaseLogs = datastoreLogsAdapter(logSvc)
	// The almost-full warning's usage read: the disk graph's own series
	// (w3/m656).
	if d.DiskUsage != nil {
		pg.StorageUsed = metrics.DatabaseStorageUsed(d.DiskUsage)
	}
	kv := &keyvalue.Service{Base: base, Retirements: retirements, Protection: protectionStore, Owners: workspaceSvc, Metadata: resourceMetadata, LogStreamOverrides: logStreamOverrides}
	kv.PodLogs = d.PodLogs
	kv.KeyValueLogs = datastoreLogsAdapter(logSvc)
	workspaceSvc.IPLayerTargets = []workspaces.IPLayerTarget{pg, kv}
	// secrets + env-groups are also the blueprint apply path's seams (w1/m35:
	// apps.EnvSeeder / apps.EnvGroupApplier) — built once and shared. They are
	// wired onto Apps ONLY when OpenBao (d.Secrets) is on, so a nil seam is the
	// honest "unavailable" signal the stack pre-flight rejects against (a bex.yml
	// using envVarGroups/fromGroup/sync:false/generateValue then fails before any
	// write, never silently drops the var).
	// One recorder shared by every writer that patches an App CR outside the
	// deploy verbs (w6/m51): a config write that rolls a new release opens the
	// same deploy-history row an explicit deploy does.
	rollouts := &rollout.Tracker{Store: d.DeployStore}
	if base != nil {
		// A deploy an API key's write opens names the key's creator (w1/m805).
		rollouts.KeyCreators = base.KeyCreators
		// A write that would roll a release under billing enforcement is
		// refused or held (ADR040 §7, w22/m1211).
		rollouts.RequireBillingMutation = base.RequireBillingMutation
	}
	secretsSvc := &secrets.Service{Base: base, Store: d.Secrets, Rollout: rollouts}
	envGroupsSvc := &envgroups.Service{Base: base, Store: d.Secrets, Groups: d.EnvGroupsStore, Rollout: rollouts, Protection: protectionStore, MaxEnvGroups: d.MaxEnvGroupsPerWorkspace}
	if apps, ok := d.Store.(interface {
		GetApp(context.Context, string) (store.App, error)
	}); ok {
		envGroupsSvc.ServiceEnvironment = func(ctx context.Context, serviceID string) (string, error) {
			a, err := apps.GetApp(ctx, serviceID)
			if err != nil {
				return "", store.MapError(err)
			}
			return a.EnvironmentID, nil
		}
	}
	var envSeeder apps.EnvSeeder
	var envCopier apps.EnvCopier
	var envNames apps.EnvNameSource
	var createSecrets apps.CreateSecretsSeeder
	var envGroupApplier apps.EnvGroupApplier
	var envGroupExport apps.EnvGroupExportSource
	if d.Secrets != nil {
		envSeeder = secretsSvc
		envCopier = secrets.NewEnvCopier(secretsSvc)
		envNames = secretsSvc
		createSecrets = secrets.NewCreateSecretsSeeder(secretsSvc)
		envGroupApplier = envGroupsSvc
		envGroupExport = envGroupsSvc
	}
	billingSvc := &billing.Service{Base: base, Provider: d.Billing, State: d.BillingState, Eligibility: d.BillingEligibility, Removal: d.BillingRemoval, Info: d.BillingInfo}
	var environmentEnvGroups environments.EnvGroupIndex
	if d.Secrets != nil {
		environmentEnvGroups = envGroupsSvc
	}
	environmentsSvc := &environments.Service{
		Base:      base,
		Store:     d.EnvironmentsStore,
		Databases: pg,
		KeyValues: kv,
		EnvGroups: environmentEnvGroups,
		// Environment deletes remove contained datastores (w6/m290).
		PostgresDeleter: pg,
		KeyValueDeleter: kv,
		// The direct-create grouping quota shares the Blueprint bound
		// (codex-security round 12, finding 5).
		MaxGroupings: d.MaxBlueprintGroupings,
		ProxiedHosts: d.ProxiedHosts,
	}
	// Render's environment-resources routes move sandbox groups too (w22/m603).
	if groups, ok := d.SandboxGroups.(environments.SandboxGroupIndex); ok {
		environmentsSvc.SandboxGroups = groups
	}
	// Placement writers outside environments check the environments their
	// write leaves through its one seam (w4/m232); projects reach it through
	// ProjectMemberClearer.
	envGroupsSvc.ExitGuards = environments.ExitGuards(environmentsSvc)
	environmentCreateResolver := environments.NewCreateResolver(environmentsSvc)
	pg.Environments = environmentCreateResolver
	kv.Environments = environmentCreateResolver
	envGroupsSvc.Environments = environmentCreateResolver
	var blueprintGroups apps.BlueprintGroupingStore
	if groups, ok := d.Store.(apps.BlueprintGroupingStore); ok {
		blueprintGroups = groups
	}
	// The same store, when it can, also supplies the transactional grouping
	// runner (w8/m20 t001) so a blueprint sync's grouping writes are atomic.
	var blueprintGroupsTx apps.BlueprintGroupingTxRunner
	if runner, ok := d.Store.(apps.BlueprintGroupingTxRunner); ok {
		blueprintGroupsTx = runner
	}
	var groupingReclaim apps.GroupingReclaimer
	if reclaimer, ok := d.Store.(apps.GroupingReclaimer); ok {
		groupingReclaim = reclaimer
	}
	// Environment membership is stored with the env group, while validation
	// belongs to environments.Service. Wire the two narrow seams once here so
	// create_env_group(environmentId) and update_environment(envGroupIds) share the
	// same workspace authorization and lookup behavior without a package cycle.
	envGroupsSvc.EnvironmentWorkspace = environmentsSvc.OwnerWorkspace
	pg.EnvironmentWorkspace = environmentsSvc.OwnerWorkspace
	kv.EnvironmentWorkspace = environmentsSvc.OwnerWorkspace
	notificationsSvc := &notifications.Service{
		Base:   base,
		Store:  d.NotificationsStore,
		Mailer: d.Mailer,
		// Unwrapped, so no identity provider (BEX_KRATOS_ADMIN_URL unset)
		// leaves a nil lookup: the notifier logs each notice it cannot
		// address instead of retrying it forever (w5/m136).
		Identities:       d.Identities,
		DashboardBaseURL: d.DashboardURL,
		PushAvailable:    &d.PushAvailable,
		WebPushAvailable: &d.WebPushAvailable,
		VAPIDPublicKey:   d.WebPushVAPIDPublicKey,
		Secret:           d.Secrets,
		SlackApp:         d.SlackApp,
	}
	// The same store holds the Slack connection; a store-less API has none.
	notificationsSvc.SlackStore, _ = d.NotificationsStore.(notifications.SlackConnectionStore)
	sshHost := ""
	if d.SSHKeysStore != nil {
		// Advertising an SSH address without the identity-key store would send
		// every client to a gateway they cannot enroll a key for. The activation
		// ConfigMap is necessary, but the backing key feature must be live too.
		sshHost = d.SSHHost
	}
	sandboxSvc := sandboxService(base, d, environmentCreateResolver, protectionStore)
	if sandboxSvc != nil && environmentsSvc.SandboxGroups != nil {
		// A group's GraphQL and MCP moves are Render's environment-resources
		// verb, as REST serves it (w22/m603).
		sandboxSvc.PlaceGroup = func(ctx context.Context, environmentID, groupID string, add bool) error {
			_, err := environmentsSvc.ChangeResources(ctx, environmentID, []string{groupID}, add)
			return err
		}
		// Environment and project deletes remove contained non-default sandbox
		// groups through sandbox.Service.DeleteGroup (w22/044).
		environmentsSvc.SandboxGroupDeleter = sandboxSvc
	}
	// Keep the agent-session lifecycle a genuine nil interface when OpenSandbox is
	// off, so enabled() checks are honest instead of holding a typed-nil pointer.
	var agentLifecycle agentsessions.SandboxLifecycle
	var agentCopier agentsessions.AttachmentCopier
	var agentBuilders agentsessions.BuildSandboxes
	var agentRetention *agentsessions.Retention
	if sandboxSvc != nil {
		lifecycle := sandbox.NewAgentSessionLifecycle(sandboxSvc)
		agentLifecycle, agentCopier, agentBuilders = lifecycle, lifecycle, lifecycle
		if d.AgentRetainedImageStore != nil {
			// The Service and the Completer share it: one continues from and
			// releases the kept disks, the other saves and expires them.
			agentRetention = &agentsessions.Retention{Store: d.AgentRetainedImageStore, Sandboxes: lifecycle, TTL: d.AgentInterruptRetention}
		}
	}
	deploysSvc := &deploys.Service{
		Base:              base,
		Store:             d.DeployStore,
		Emails:            identityEmailLookup{d.Identities},
		UserIDs:           userIDLookup(d.EventStore),
		Kick:              d.WorkspaceKick,
		Commits:           gh.DeployCommitSource(),
		BuildNamespace:    d.DeployBuildNamespace,
		KpackNamespace:    d.DeployKpackNamespace,
		DeployHookBaseURL: d.DeployHookBaseURL,
		DeployHookLimiter: deploys.NewDeployHookRateLimiter(deploys.DefaultDeployHookRPM, deploys.DefaultDeployHookBurst),
		DeploySavedChange: func(ctx context.Context, a *appv1alpha1.App, trigger string, req store.DeferredRequest) error {
			return rollouts.DeploySavedChange(ctx, base.Client, a, trigger, req)
		},
		EnvironmentKeys:   secrets.EnvironmentKeysAccess(secretsSvc),
		EnvGroupIDsByName: envGroupsSvc.GroupIDsByName,
	}
	// An environment save's rebuild is a configuration change, not a Manual
	// Deploy, for a group and a service alike (w4/347). A link's rebuild
	// answers its deploy, which the dashboard opens (w4/773).
	envGroupsSvc.RebuildService = func(ctx context.Context, serviceID string) (string, error) {
		d, err := deploysSvc.Rebuild(ctx, serviceID)
		return d.ID, err
	}
	// A build source's "Link and rebuild" (w4/m740) and its Environment's
	// "Save and rebuild" (w1/m700) are each one build of the source, as its own
	// Trigger build is.
	buildBuildSource := func(ctx context.Context, buildSourceID string) (string, error) {
		build, err := deploysSvc.TriggerBuild(ctx, buildSourceID, deploys.BuildRequest{})
		return build.ID, err
	}
	envGroupsSvc.BuildBuildSource = buildBuildSource
	secretsSvc.BuildBuildSource = buildBuildSource
	secretsSvc.RebuildService = func(ctx context.Context, serviceID string) (string, json.RawMessage, error) {
		d, err := deploysSvc.Rebuild(ctx, serviceID)
		if err != nil {
			return "", nil, err
		}
		if d.Status == store.DeployQueued {
			return d.ID, nil, nil
		}
		deploy, err := deploys.RenderJSON(d)
		return d.ID, deploy, err
	}
	secretsSvc.DeployJSON = func(ctx context.Context, serviceID, deployID string) (json.RawMessage, error) {
		d, err := deploysSvc.Get(ctx, serviceID, deployID)
		if err != nil {
			return nil, err
		}
		if d.Status == store.DeployQueued {
			return nil, nil
		}
		return deploys.RenderJSON(d)
	}
	// REST and MCP restart (in apps) run the same deploys verb as GraphQL
	// restartServer, so every surface keeps the running commit (w1/m148).
	// Without a deploy store there is no live commit, and apps answers 503.
	var restartDeploy func(ctx context.Context, service string) error
	// Every surface's Resume brings a service back through a new
	// service_resumed deploy, as Render's does (w3/m643, w5/m773).
	var resumeDeploy apps.ResumeDeployFunc
	// Settings → Update Source triggers one deploy immediately when deploy=true
	// (w4/m593), matching Render's dashboard flow while REST/MCP stay save-only.
	var triggerSourceDeploy func(ctx context.Context, service string) (string, bool, error)
	// A git push waits behind a deploy the operator has not adopted, as the
	// deploy verbs do (w8/390).
	var deferNewCommit func(ctx context.Context, a *appv1alpha1.App, commit store.CommitInfo) (bool, error)
	var newServiceBuild func(ctx context.Context, a *appv1alpha1.App) (*appv1alpha1.BuildSourceLink, store.CommitInfo, error)
	if d.DeployStore != nil {
		restartDeploy = func(ctx context.Context, service string) error {
			_, err := deploysSvc.Restart(ctx, service)
			return err
		}
		resumeDeploy = deploysSvc.ResumeDeploy
		triggerSourceDeploy = func(ctx context.Context, service string) (string, bool, error) {
			dep, err := deploysSvc.TriggerManual(ctx, service, deploys.TriggerParams{})
			if err != nil {
				return "", false, err
			}
			return dep.ID, dep.Status == store.DeployQueued, nil
		}
		deferNewCommit = deploysSvc.DeferNewCommit
		newServiceBuild = deploysSvc.NewServiceBuild
	}
	accountKeyStore, _ := d.WorkspaceStore.(apikeys.AccountWorkspaceStore)
	apiKeysSvc := &apikeys.Service{
		Base: base, APIKeys: d.APIKeys, Binding: d.KeyBinder, AccountWorkspaces: accountKeyStore,
		CreationLimiter: apikeys.NewCreationRateLimiter(), Organizations: d.OrganizationKeys,
		UserIDs: userIDLookup(d.EventStore),
	}
	if d.OrganizationKeys != nil && d.APIKeys != nil {
		workspaceSvc.OrganizationKeys = organizationKeys{list: apiKeysSvc,
			OrganizationPurger: apikeys.OrganizationPurger{Store: d.APIKeys, Keys: d.OrganizationKeys}}
	}
	// One machine-credential teardown adapter, shared by the account worker and
	// the membership-exit path (w2/m163) so the fail-closed unbind-before-delete
	// order cannot drift between them. Nil when no key registry is wired.
	var keyTeardown *apikeys.AccountTeardown
	if d.APIKeys != nil && d.KeyBinder != nil {
		keyTeardown = &apikeys.AccountTeardown{Store: d.APIKeys, Binding: d.KeyBinder}
	}
	membersSvc := &members.Service{
		Base: base, Store: d.MembersStore, Granter: d.MembersGranter,
		Revoker: d.MembersRevoker, Mailer: d.Mailer, InviteBaseURL: d.InviteBaseURL,
		Identities: identityEmailLookup{d.Identities}, OrgTuples: d.OrgTuples,
		RequireVerifiedInviteEmail: d.MembersRequireVerifiedInviteEmail,
	}
	if statuses, ok := d.Identities.(members.LoginStatusReader); ok {
		membersSvc.LoginStatuses = statuses
	}
	// The S3 access keys a person made are disposed of with their API keys
	// (ADR112 D3): one teardown, so neither can outlive the membership.
	keyDisposal := newCredentialDisposal(keyTeardown, d.ObjectAccessKeys)
	if keyDisposal != nil {
		membersSvc.Keys = keyDisposal
	}
	workspaceSvc.Members = memberMutator{membersSvc}
	var workspaceResolver core.WorkspaceResolver
	if base != nil {
		workspaceResolver = base.Workspace
	}
	var accountKeys accounts.MachineCredentials
	if keyDisposal != nil {
		accountKeys = keyDisposal
	}
	accountSvc := &accounts.Service{
		Base: base, Store: d.AccountStore,
		Workspaces: workspaces.AccountTeardown{Service: workspaceSvc},
		APIKeys:    accountKeys,
		OAuth:      d.AccountOAuth, Kratos: d.AccountKratos,
		Settler: d.WorkspaceSettler, Mailer: d.Mailer, Emails: identityEmailLookup{d.Identities},
	}
	// The User and session reads ask the setters' own lock-out guards whether
	// the caller meets each login requirement (w1/m755).
	appearanceSvc := &appearance.Service{Base: base, Store: d.AppearanceStore}
	appearanceSvc.OTPEnabled, appearanceSvc.SignedInWithGoogle = workspaceSvc.OwnLoginGuards()
	appsSvc := &apps.Service{Base: base, ProxiedHosts: d.ProxiedHosts, ImageCompatibilityWorkspaces: d.ImageCompatibilityWorkspaces, PrivateImagePortsDisabled: d.PrivateImagePortsDisabled, OutboundIPSet: d.OutboundIPs, Store: d.Store, EnvironmentProtection: protectionStore, Placements: d.AppPlacements, EventFacts: d.EventFacts, CronRunHistory: d.CronRunHistory, CronRunActors: d.CronRunActors, ActorEmails: identityEmailLookup{d.Identities}, BaseDomain: d.BaseDomain, DashboardHost: hostOf(d.DashboardURL), PlatformHosts: []string{hostOf(d.DeployHookBaseURL), sshHost}, ReservedDomains: d.ReservedDomains, OpsWorkspace: d.OpsWorkspaceID, SandboxPortsDomain: d.SandboxPortsDomain, ACMEDelegationZone: d.ACMEDelegationZone, EdgeIPv4: d.EdgeIPv4, MaxCustomDomainsPerService: d.MaxCustomDomainsPerService, MaxCustomDomainsPerWorkspace: d.MaxCustomDomainsPerWorkspace, CustomDomainMeter: d.CustomDomainMeter, SSHHost: sshHost, ShellTicketSecret: d.ShellTicketSecret, ShellWSURL: d.ShellWSURL, DiskSnapshots: d.DiskSnapshots, SnapshotSecret: d.DiskSnapshotSecret, GitHub: gh.DeployTokenSource(), Commits: gh.DeployCommitSource(), Ancestry: gh.DeployCommitSource(), CommitList: gh.DeployCommitSource(), Checks: gh.DeployChecksSource(), RegistryCreds: rc.DeployPullSecretSource(), Blueprints: d.BlueprintsStore, GitFetcher: gh.BlueprintFileFetcher(), BlueprintGroups: blueprintGroups, BlueprintGroupsTx: blueprintGroupsTx, MaxGroupings: d.MaxBlueprintGroupings, GroupingReclaim: groupingReclaim, EnvGroups: envGroupApplier, EnvGroupLinks: &envgroups.WorkspacePurger{Service: envGroupsSvc}, EnvSeeder: envSeeder, EnvCopier: envCopier, EnvNames: envNames, EnvGroupExport: envGroupExport, CreateSecrets: createSecrets, Environments: environmentCreateResolver, EnvironmentWorkspace: environmentsSvc.OwnerWorkspace, ExitGuards: environments.ExitGuards(environmentsSvc), Owners: workspaceSvc, Metadata: resourceMetadata, RestartDeploy: restartDeploy, ResumeDeploy: resumeDeploy, TriggerSourceDeploy: triggerSourceDeploy, DeferNewCommit: deferNewCommit, NewServiceBuild: newServiceBuild, ManagedOIDC: d.OIDCIssuer != nil}
	wireFreeHoursGate(appsSvc, d)
	wireBandwidthGate(appsSvc, d)
	wireBuildMinutesGate(appsSvc, d)
	appsSvc.LogStreamOverrides = logStreamOverrides
	jobsSvc := &jobs.Service{Base: base, Store: d.JobStore, EventFacts: d.EventFacts, Protection: appsSvc.ProtectionGuard()}
	appsSvc.StartCronShell = jobsSvc.CronShellStarter()
	rc.RebindService = appsSvc.RegistryCredentialRebinder()
	workspaceSvc.DisableWorkspaceAutoscaling = appsSvc.WorkspaceAutoscalingCleanup()
	// Environment deletes call the normal service delete (w4/m264); the apps
	// service is built after environments, so the seam is closed here.
	environmentsSvc.Services = appsSvc
	// Render's link-services-to-build-source links each service as its
	// update-service buildSourceId does, then deploys them (w2/m914).
	deploysSvc.CheckBuildSourceLinks = appsSvc.BuildSourceLinksCheck()
	deploysSvc.LinkBuildSource = func(ctx context.Context, serviceID, buildSourceID string) error {
		_, err := appsSvc.LinkBuildSource(ctx, serviceID, buildSourceID, nil, false)
		return err
	}
	appsSvc.EnvironmentKeys = secrets.EnvironmentKeysAccess(secretsSvc)
	if d.Secrets != nil {
		appsSvc.EnvStoreHeld = secrets.BlueprintEnvHeld(secretsSvc)
		appsSvc.EnvSeedsFit = secrets.BlueprintSeedsFit(secretsSvc)
	}
	if envGroupApplier != nil {
		appsSvc.EnvGroupPlacements = envgroups.GroupPlacements(envGroupsSvc)
		appsSvc.EnvGroupProtectedLink = envgroups.GroupProtectedLink(envGroupsSvc)
		appsSvc.EnvGroupWritesOwed = envgroups.GroupWritesOwed(envGroupsSvc)
		appsSvc.EnvGroupRollTargets = envgroups.GroupRollTargets(envGroupsSvc)
		appsSvc.EnvGroupCreatesFit = envgroups.GroupCreatesFit(envGroupsSvc)
		appsSvc.EnvGroupRename = envgroups.GroupRename(envGroupsSvc)
	}
	// Whether a workspace reaches a repository is asked before a session or an
	// automation on it is accepted, and again when a clone fails.
	var agentRepos agentsessions.RepoAccess
	if d.GitHubClient != nil && d.GitHubStore != nil {
		agentRepos = agentsession.RepoAccess{GitHub: d.GitHubClient, Connections: d.GitHubStore}
	}
	agentStops := &agentsessions.StopSignal{}
	agentSessionsSvc := &agentsessions.Service{
		Stops: agentStops,
		Base:  base, Store: d.AgentSessionStore, Tuples: d.AgentSessionTuples,
		Sandbox: agentLifecycle, TicketSecret: d.AgentSessionTicketSecret,
		GatewayURL: d.AgentSessionGatewayURL, APIPublicURL: d.DeployHookBaseURL,
		GitProxyURL:    d.AgentGitProxyURL,
		ModelProxyURL:  d.AgentModelProxyURL,
		EgressProxyURL: d.AgentEgressProxyURL,
		SSHHost:        sshHost, ModelKeys: d.Secrets, GitHub: gh, Repos: agentRepos,
		// The session page's Terminal rides the Browser Web Shell (w10/m615).
		ShellTicketSecret: d.ShellTicketSecret, ShellWSURL: d.ShellWSURL,
		MaxLiveSandboxes: d.AgentMaxLiveSandboxesPerWorkspace,
		TurnTimeout:      d.AgentTurnTimeout,
		TurnIdleTimeout:  d.AgentTurnIdleTimeout,
		ToolCallTimeout:  d.AgentToolCallTimeout,
		Environments:     d.AgentEnvironmentStore,
		Spend:            d.AgentSpendStore,
		SpendCharging:    d.AgentSpendCharging,
		ModelCosts:       d.AgentModelCostStore,
		Compute:          d.AgentComputeStore,
		ModelKeyChanged:  d.AgentModelKeyChanged,
		RegistryHosts:    d.AgentRegistryHosts,
		Attachments:      d.AgentAttachments,
		AttachmentRows:   d.AgentAttachmentStore,
		AttachmentCopier: agentCopier,
		Skills:           d.AgentSkillStore,
		UserIDs:          cmp.Or(userIDLookup(d.AgentSkillStore), userIDLookup(d.AgentSessionStore), userIDLookup(d.EventStore)),
		SecretScopes:     d.AgentSecretScopeStore,
		RepoEnvs:         d.AgentRepoEnvironmentStore,
		RepoBuilds:       d.AgentRepoEnvironmentBuildStore,
		Builders:         agentBuilders,
		Automations:      d.AgentAutomationStore,
		Feedback:         d.AgentFeedbackStore,
		Queue:            d.AgentQueueStore,
		Retention:        agentRetention,

		MetaRouteMaxSessions: d.AgentMetaRouteMaxSessions,
	}
	agentCompleter := &agentsessions.Completer{
		Store: d.AgentSessionStore, Sandbox: agentLifecycle, Builds: d.AgentRepoEnvironmentBuildStore,
		IdleTTL:              d.AgentSandboxIdleTTL,
		StatusReadFailureTTL: d.AgentStatusRetryWindow,
		TurnTimeout:          d.AgentTurnTimeout,
		InventoryInterval:    time.Minute,
		Stops:                agentStops,
		Repos:                agentRepos,
		Retention:            agentRetention,
	}
	agentSessionsSvc.Completer = agentCompleter
	agentCompleter.Waits = agentSessionsSvc
	agentCompleter.IdleTimeouts = agentsessions.IdleTimeouts{Service: agentSessionsSvc}
	// A membership exit, and a role that may start none, end the member's turns.
	memberExit := agentsessions.MemberExit{Service: agentSessionsSvc}
	membersSvc.Sessions = memberExit
	accountSvc.Members = members.AccountOffboarder{
		Store: d.AccountStore, Revoker: d.MembersRevoker, Workspace: workspaceResolver, Sessions: memberExit,
	}
	objectAdmin := newObjectStorageAdmin(base, d.ObjectStorage, d.ObjectAccessKeys, d.BaseDomain)
	objectAdmin.userIDs = userIDLookup(d.EventStore)
	srv := &Server{
		Apps: appsSvc,
		Logs: logSvc,
		Metrics: &metrics.Service{
			Base:                        base,
			ResourceMetrics:             d.ResourceMetrics,
			ResourceMetricsRange:        d.ResourceMetricsRange,
			ResourceLimitRange:          d.ResourceLimitRange,
			RequestMetrics:              d.RequestMetrics,
			RequestLogMetrics:           d.RequestLogMetrics,
			PathFilterSuggestionsSource: d.PathFilterSuggestions,
			MonthToDateBandwidthSource:  d.MonthToDateBandwidth,
			AttackWindows:               d.EgressAttackWindows,
			RouterHistory:               d.RouterHistory,
			MetricsFilterValuesSource:   d.MetricsFilterValues,
			InstanceFilterValuesSource:  d.InstanceFilterValues,
			HTTPFilterValuesSource:      d.HTTPFilterValues,
			DiskUsage:                   d.DiskUsage,
			DBConnections:               d.DBConnections,
			PostgresGauges:              d.PostgresGauges,
			ReplicationLag:              d.ReplicationLag,
			KeyValueStats:               d.KeyValueStats,
			DatastoreResource:           d.DatastoreResource,
			DatastoreActivity:           d.DatastoreActivity,
			LockWaits:                   d.LockWaits,
		},
		APIKeys:               apiKeysSvc,
		Accounts:              accountSvc,
		Router:                &router.Service{Base: base, URL: d.RouterURL, Secret: d.RouterSecret, Members: d.RouterMembers},
		SSHKeys:               &sshkeys.Service{Base: base, Store: d.SSHKeysStore},
		Appearance:            appearanceSvc,
		Avatars:               &avatars.Service{Base: base, Store: d.AvatarStore, PublicURL: d.DeployHookBaseURL},
		Documents:             &documents.Service{Base: base, Documents: documents.Published, PublicURL: d.DeployHookBaseURL},
		Sandbox:               sandboxSvc,
		AgentSessions:         agentSessionsSvc,
		BlueprintRecovery:     &apps.BlueprintRecoverer{Store: d.BlueprintsStore},
		PostgresExpiry:        &postgres.FreeExpirySweeper{Service: pg, Notifier: notifications.DatabaseExpiryNotifier{Service: notificationsSvc}},
		StandbySlots:          &postgres.StandbySlotSweeper{Service: pg},
		FreeHours:             newFreeHours(appsSvc, d, notificationsSvc),
		BuildMinutes:          newBuildMinutes(appsSvc, d, notificationsSvc),
		Bandwidth:             newBandwidth(appsSvc, d, notificationsSvc),
		PlanFeeNotices:        newPlanFeeNoticer(base, d, notificationsSvc),
		HighEgress:            newHighEgress(appsSvc, d),
		CrashLoop:             newCrashLoop(appsSvc, d),
		DiskUsageAlerts:       newDiskUsage(appsSvc, d),
		BlueprintAutoSync:     &apps.BlueprintAutoSyncWorker{Svc: appsSvc},
		CheckedDeploys:        &apps.CheckedDeployWorker{Svc: appsSvc},
		DeferredDeploys:       &deploys.DeferredDeployWorker{Svc: deploysSvc},
		DomainVerification:    &apps.DomainVerificationWorker{Svc: appsSvc},
		InitialServicePorts:   &apps.InitialServicePorts{Svc: appsSvc},
		RepoIdentities:        &apps.RepoIdentityBackfill{Svc: appsSvc},
		AgentSessionCompleter: agentCompleter,
		Postgres:              pg,
		KeyValue:              kv,
		Secrets:               secretsSvc,
		EnvGroups:             envGroupsSvc,
		Deploys:               deploysSvc,
		Events:                &events.Service{Base: base, Store: d.EventStore, Identities: identityEmailLookup{d.Identities}, UserIDs: userIDLookup(d.EventStore)},
		Workspaces:            workspaceSvc,
		Members:               membersSvc,
		Billing:               billingSvc,
		Notifications:         notificationsSvc,
		Projects: &projects.Service{
			Base:               base,
			Store:              d.ProjectsStore,
			Databases:          pg,
			KeyValues:          kv,
			Environments:       &environments.ProjectMemberClearer{Service: environmentsSvc},
			ServiceRegions:     appsSvc,
			Services:           appsSvc,
			BuildSourceDeleter: appsSvc,
			PostgresDeleter:    pg,
			KeyValueDeleter:    kv,
			ExitGuards:         environments.ExitGuards(environmentsSvc),
			Owners:             workspaceSvc,
			// The direct-create grouping quota shares the Blueprint bound
			// (codex-security round 12, finding 5).
			MaxGroupings: d.MaxBlueprintGroupings,
		},
		Environments:     environmentsSvc,
		GitHub:           gh,
		RegistryCreds:    rc,
		LogStreams:       logStreams,
		MetricsStream:    &metricsstream.Service{Base: base, Store: d.MetricsStreamStore, Secret: d.Secrets},
		Webhooks:         &webhooks.Service{Base: base, Store: d.WebhookStore, Metrics: d.WebhookMetrics, UserIDs: userIDLookup(d.EventStore)},
		Jobs:             jobsSvc,
		RenderObjects:    &renderObjects{base: base, svc: d.ObjectStorage},
		ObjectAdmin:      objectAdmin,
		CLITelemetry:     telSvc,
		Onboard:          d.Onboard,
		OAuthRevocations: d.OAuthRevocations,
		OAuthAccess:      d.OAuthAccess,
		SignIns:          d.SignIns,
		// main.go builds Usage and Audit only with the control-plane store.
		// Without it they mount store-less and answer 503 (w5/113).
		Usage:         cmp.Or(d.Usage, &usage.Service{Base: base}),
		Audit:         cmp.Or(d.Audit, &audit.Service{Base: base}),
		StripeWebhook: d.StripeWebhook,
		OIDCIssuer:    d.OIDCIssuer,
		mcpSessions:   cmp.Or[MCPSessionStore](d.MCPSessions, newMemMCPSessions()),
	}
	// Request-time deploy-start notifications use the same feature service as
	// the reconciler's close-time success/failure fan-out, but are wired at the
	// two seams that actually initiate deploys.
	// Manual triggers + deploy hooks refresh the private-repo clone credential
	// through the same bridge the control-plane reconciler uses — installation
	// tokens live an hour, so every deploy-initiating seam must remint, never
	// build with the previous deploy's token.
	srv.Deploys.CloneSecrets = srv.Apps.ReconcilerCloneSecreter()
	// So does an environment or env-group write whose release builds
	// (w32/047): the Tracker they share mints before its generation bump.
	rollouts.CloneSecrets = srv.Apps.ReconcilerCloneSecreter()
	// A protected environment restricts variables and secret files to Admins (w8/193).
	secretsSvc.Protection = srv.Apps.ProtectionGuard()
	srv.Deploys.PullSecrets = srv.Apps.DeployPullSecretPreparer()
	// A project's log views (w3/m505) and its Service Metrics view (w3/m508)
	// read the resources the projects feature lists.
	srv.Logs.Projects = srv.Projects
	srv.Metrics.Projects = srv.Projects
	// A sandbox group's logs resolve its sandboxes as their execution
	// history does (w1/m757).
	if sandboxSvc != nil {
		srv.Logs.Sandboxes = sandboxLogSource{sandboxSvc}
	}
	return srv
}

// wireNewServerMemberWorkspaces gives the base its workspace-membership reads
// from the workspace store.
func wireNewServerMemberWorkspaces(base *core.Base, d Deps) {
	if base != nil && d.WorkspaceStore != nil {
		base.MemberWorkspaceIDs = func(ctx context.Context, identity core.Identity) ([]string, error) {
			members, err := d.WorkspaceStore.ListTenantsForSubject(ctx, identity.Subject)
			if err != nil {
				return nil, err
			}
			ids := make([]string, len(members))
			for i, member := range members {
				ids[i] = member.ID
			}
			return ids, nil
		}
		if orgVis, ok := d.WorkspaceStore.(interface {
			CanSeeOrgWorkspace(ctx context.Context, subject, workspaceID string) (bool, error)
		}); ok {
			base.CanSeeOrgWorkspace = orgVis.CanSeeOrgWorkspace
		}
		if queue, ok := d.WorkspaceStore.(core.RoleQueue); ok {
			base.QueuedRole = queue.QueuedRole
			base.AnyRoleQueued = core.GlanceAtRoleQueue(queue.AnyRoleQueued)
		}
	}
}

// A store that stopped matching would leave the question unasked.
var _ core.RoleQueue = (*store.PGStore)(nil)

// wireNewServerDeployProgress gives the logs service its platform progress
// lines from the deploy store.
func wireNewServerDeployProgress(logSvc *logs.Service, d Deps) {
	if d.DeployStore == nil {
		return
	}
	// Platform progress lines (w1/m48): adapt the deploy store into the logs
	// domain's own shape — newest-first, coarse created-before bound, page-
	// capped; the logs service applies the exact window per line.
	ds := d.DeployStore
	// w4/m110 t004: the narrator must not claim a build the Events tab has
	// no record of, and a deploy row's timestamps cannot tell a build from
	// a reuse rollout. Optional capability — a store without it (tests,
	// CR-only mode) simply narrates no builds rather than fabricating them.
	builtIDs, _ := ds.(interface {
		BuiltDeployIDs(ctx context.Context, appID string, limit int) (map[string]bool, error)
	})
	logSvc.DeployProgress = func(ctx context.Context, resource string, end time.Time) ([]logs.DeployProgress, error) {
		rows, err := ds.ListDeploys(ctx, resource, store.DeployFilter{CreatedBefore: end, Limit: core.MaxPageLimit})
		if err != nil {
			return nil, err
		}
		built := map[string]bool{}
		if builtIDs != nil {
			if got, err := builtIDs.BuiltDeployIDs(ctx, resource, core.MaxPageLimit); err != nil {
				// Provenance, not content: a failed lookup must not fail the
				// log read. Narrate the rollout instead of inventing a build.
				log.Printf("logs: build evidence for %s: %v", resource, err)
			} else {
				built = got
			}
		}
		deploys := make([]store.LogDeploy, len(rows))
		for i, r := range rows {
			deploys[i] = store.LogDeploy{Deploy: r, Built: built[r.ID]}
		}
		return deployProgress(deploys), nil
	}
	// A history read's own deploys, however many are newer (w3-routine/345).
	windowed, ok := ds.(interface {
		DeploysInWindow(ctx context.Context, appID string, w store.DeployWindow) ([]store.LogDeploy, time.Time, error)
		DeploysOfReleases(ctx context.Context, appID string, deployIDs []string, generations ...int64) ([]store.LogDeploy, error)
	})
	if !ok {
		return
	}
	logSvc.DeployReads = &logs.DeployReads{
		InWindow: func(ctx context.Context, resource string, w store.DeployWindow) ([]logs.DeployProgress, time.Time, error) {
			rows, reached, err := windowed.DeploysInWindow(ctx, resource, w)
			return deployProgress(rows), reached, err
		},
		OfReleases: func(ctx context.Context, resource string, deployIDs []string, generations ...int64) ([]logs.DeployProgress, error) {
			rows, err := windowed.DeploysOfReleases(ctx, resource, deployIDs, generations...)
			return deployProgress(rows), err
		},
	}
}

// deployProgress is rows, read now, in the logs domain's shape.
func deployProgress(rows []store.LogDeploy) []logs.DeployProgress {
	out := make([]logs.DeployProgress, 0, len(rows))
	readAt := time.Now()
	at := func(t *time.Time) time.Time {
		if t == nil {
			return time.Time{}
		}
		return *t
	}
	for _, r := range rows {
		var deactivatedAt time.Time
		if r.Status == store.DeployDeactivated {
			deactivatedAt = r.UpdatedAt
		}
		out = append(out, logs.DeployProgress{ID: r.ID, Generation: r.Generation, Status: r.Status, Image: store.PublicImageRef(r.Image), PlatformImage: store.PlatformImage(r.Image), Rollback: r.Trigger == store.TriggerRollback, Repo: r.Repo, Branch: r.Branch, Commit: r.Commit, FailureReason: r.FailureReason, DetectedHTTPPort: r.DetectedHTTPPort, DeactivatedAt: deactivatedAt, CreatedAt: r.CreatedAt, Built: r.Built,
			StartedAt: at(r.StartedAt), FinishedAt: at(r.FinishedAt), PortScanSince: at(r.PortScanSince), PortScanUntil: at(r.PortScanUntil),
			PortScanFound: r.PortScanFound, PortScanFoundAt: at(r.PortScanFoundAt), TimedOut: r.End.TimedOutSeconds > 0, ExitCode: r.End.ExitCode, OOMKilled: r.End.OOMKilled,
			RolloutStartedAt: at(r.Rollout.StartedAt), AppStartedAt: r.Rollout.AppStarts, AppRestarts: instanceRestarts(r.Rollout.AppRestarts), StartCommand: r.Rollout.Command, InstanceAnnounces: r.Rollout.InstanceAnnounces, WebConcurrencyDefault: r.Rollout.WebConcurrency, FirstExitAt: at(r.Rollout.FirstExitAt), FirstExitCode: r.Rollout.FirstExitCode, LiveURLs: r.LiveURLs, CloneLines: r.CloneLines, CloneAccessLost: r.CloneAccessLost, CloneStartedAt: at(r.CloneStartedAt), CloneCheckedOutAt: at(r.CloneCheckedOutAt), CloneCheckoutOutput: r.CloneCheckoutOutput, RollbackRuntimeNote: r.RollbackRuntimeNote,
			PreDeploy: logs.PreDeployRun{Status: r.PreDeployStatus, StartedAt: at(r.PreDeployRun.StartedAt), ContainerStartedAt: at(r.PreDeployRun.ContainerStartedAt), FinishedAt: at(r.PreDeployRun.FinishedAt),
				Command: r.PreDeployRun.Command, Native: r.PreDeployRun.Native, ExitCode: r.PreDeployRun.ExitCode, OOMKilled: r.PreDeployRun.OOMKilled},
			QueuedWaits: queuedWaits(r.QueuedWaits), Unpublished: unpublished(r.Unpublished), ReadAt: readAt})
	}
	return out
}

// preCascadePurgers is the workspace teardown's pre-cascade order: the API
// keys bound there first (w9/120), so no credential outlives a failed delete,
// and the Stripe purger last, so nothing can fail after the Subscription is
// cancelled.
func preCascadePurgers(d Deps) []workspaces.WorkspacePurger {
	var purgers []workspaces.WorkspacePurger
	if binding, ok := d.KeyBinder.(apikeys.WorkspaceKeyBinding); ok && d.APIKeys != nil {
		purgers = append(purgers, apikeys.WorkspacePurger{Store: d.APIKeys, Binding: binding})
	}
	purgers = append(purgers, d.WorkspacePreCascadePurgers...)
	if d.WorkspaceBillingPurger != nil {
		purgers = append(purgers, d.WorkspaceBillingPurger)
	}
	return purgers
}

// organizationKeys composes the workspaces side of an org's audit-log keys
// (w1/m657): apikeys' Owner list behind Organization.organizationAPITokens,
// and its purger for an org that ended.
type organizationKeys struct {
	list *apikeys.Service
	apikeys.OrganizationPurger
}

func (k organizationKeys) ListOrganizationAPITokens(ctx context.Context, orgID string) ([]core.OrganizationAPIToken, error) {
	return k.list.ListOrganizationAPITokens(ctx, orgID)
}

// identityEmailLookup adapts workspaces.IdentityReader to
// members.IdentityLookup and notifications.EmailLookup (the packages can't
// share the interface directly — IdentityReader.LookupMany returns
// workspaces.IdentityAttrs, a type members doesn't import). A nil Identities
// (BEX_KRATOS_ADMIN_URL unset) degrades to an honest miss rather than
// panicking on a nil interface call.
type identityEmailLookup struct {
	Identities workspaces.IdentityReader
}

func (a identityEmailLookup) LookupIdentities(ctx context.Context, subjects []string) map[string]members.IdentityAttrs {
	if a.Identities == nil {
		return nil
	}
	found := a.Identities.LookupMany(ctx, subjects)
	out := make(map[string]members.IdentityAttrs, len(found))
	for subject, attrs := range found {
		out[subject] = memberAttrs(attrs)
	}
	return out
}

func (a identityEmailLookup) LookupEmails(ctx context.Context, subjects []string) (map[string]string, error) {
	if a.Identities == nil {
		return nil, nil
	}
	return a.Identities.LookupEmails(ctx, subjects)
}

// AddressHolder fails closed: without an identity provider that answers it, no
// account holds the address.
func (a identityEmailLookup) AddressHolder(ctx context.Context, address string) (string, error) {
	verifier, ok := a.Identities.(core.AddressVerifier)
	if !ok {
		return "", nil
	}
	return verifier.AddressHolder(ctx, address)
}

func memberAttrs(attrs workspaces.IdentityAttrs) members.IdentityAttrs {
	return members.IdentityAttrs{Email: attrs.Email, EmailVerified: attrs.EmailVerified, Name: attrs.Name, MFAEnabled: attrs.MFAEnabled}
}

// Feature registration contracts. A feature implements the fragments it has; the
// root type-asserts each service against these when assembling the surfaces, so a
// feature with no mutations (logs, metrics) simply omits GraphQLMutation.
type (
	restRegistrar       interface{ RegisterREST(*http.ServeMux) }
	gqlQueryProvider    interface{ GraphQLQuery() graphql.Fields }
	gqlMutationProvider interface{ GraphQLMutation() graphql.Fields }
	gqlTypesProvider    interface{ GraphQLTypes() []graphql.Type }
	mcpRegistrar        interface{ RegisterMCP(*mcp.Server) }
)

// sandboxService constructs the sandbox feature when an OpenSandbox client is
// wired (BEX_OPENSANDBOX_URL set), else nil so features() skips it and the verbs
// report ErrSandboxesUnavailable — byte-identical to before pillar 5 (ADR042).
func sandboxService(base *core.Base, d Deps, resolver core.EnvironmentResolver, protection core.EnvironmentProtectionStore) *sandbox.Service {
	if d.SandboxClient == nil {
		return nil
	}
	return &sandbox.Service{
		Base:              base,
		ShellTicketSecret: d.ShellTicketSecret,
		ShellWSURL:        d.ShellWSURL,
		Client:            d.SandboxClient,
		Keys:              d.SandboxKeys,
		Templates:         d.SandboxTemplates,
		DefaultPlan:       d.SandboxDefaultPlan,
		DefaultTemplate:   d.SandboxDefaultTemplate,
		Exec:              d.SandboxExec,
		Meter:             d.SandboxMeter,
		SessionEgress:     d.SandboxSessionEgress,
		SandboxEgress:     d.SandboxEgress,
		Region:            resourcemeta.RenderRegion(d.Region),
		Activity:          d.SandboxActivity,
		AgentSessions:     d.AgentSessionStore,
		Names:             d.SandboxNames,
		Records:           d.SandboxRecords,
		ExposedPorts:      d.SandboxExposedPorts,
		PortsDomain:       d.SandboxPortsDomain,
		Lifecycle:         d.SandboxLifecycle,
		BilledUsage:       d.SandboxBilledUsage,
		Executions:        d.SandboxExecutions,
		UserIDs:           userIDLookup(d.SandboxExecutions),
		Emails:            identityEmailLookup{d.Identities},

		Groups:                d.SandboxGroups,
		SharedFilesystems:     d.SandboxSharedFilesystems,
		SharedFilesystemAgent: d.SandboxSharedFilesystemAgent,
		Environments:          resolver,
		Protection:            protection,
		Images:                d.SandboxImages,
		Snapshots:             d.SandboxSnapshots,
		Credentials:           d.SandboxCredentials,
		CredentialVault:       sandbox.NewCredentialVault(d.Secrets),
		Broker:                d.SandboxBroker,
		MaxGroups:             d.SandboxMaxGroups,
		MaxGroupConcurrency:   d.SandboxMaxGroupConcurrency,
		MaxActive:             d.SandboxMaxActive,
		Storage:               d.SandboxStorage,
		MaxStorageBytes:       d.SandboxMaxStorageBytes,

		// The pod-ready timeout's cause (ADR047 § w10/m497): the Kubernetes
		// client reads the create's pod through bex-tenant-sandbox-api.
		Pods: base.Client,
	}
}

// appendFeature adds a wired feature service to the registration list. It takes
// the concrete *T so the nil test happens BEFORE boxing: a nil *apps.Service
// stored in an `any` is a non-nil interface, so collecting the fields into an
// []any first and filtering on != nil would register every unwired feature and
// hand the surface type-assertions a nil receiver.
func appendFeature[T any](out []any, feature *T) []any {
	if feature == nil {
		return out
	}
	return append(out, feature)
}

// features lists the wired feature services in Server field order. The three
// surface builders each type-assert every entry for the fragments it implements
// (restRegistrar, gqlQueryProvider, mcpRegistrar), so a feature appears on
// exactly the surfaces it registers for.
func (s *Server) features() []any {
	var out []any
	out = appendFeature(out, s.Apps)
	out = appendFeature(out, s.Logs)
	out = appendFeature(out, s.Metrics)
	out = appendFeature(out, s.APIKeys)
	out = appendFeature(out, s.Accounts)
	out = appendFeature(out, s.Appearance)
	out = appendFeature(out, s.Avatars)
	out = appendFeature(out, s.Documents)
	out = appendFeature(out, s.SSHKeys)
	out = appendFeature(out, s.Router)
	out = appendFeature(out, s.Sandbox)
	out = appendFeature(out, s.AgentSessions)
	out = appendFeature(out, s.Postgres)
	out = appendFeature(out, s.KeyValue)
	out = appendFeature(out, s.Secrets)
	out = appendFeature(out, s.EnvGroups)
	out = appendFeature(out, s.Workspaces)
	out = appendFeature(out, s.Members)
	out = appendFeature(out, s.Billing)
	out = appendFeature(out, s.Usage)
	out = appendFeature(out, s.Deploys)
	out = appendFeature(out, s.Events)
	out = appendFeature(out, s.Audit)
	out = appendFeature(out, s.GitHub)
	out = appendFeature(out, s.Notifications)
	out = appendFeature(out, s.Projects)
	out = appendFeature(out, s.Environments)
	out = appendFeature(out, s.RegistryCreds)
	out = appendFeature(out, s.CLITelemetry)
	out = appendFeature(out, s.Webhooks)
	out = appendFeature(out, s.LogStreams)
	out = appendFeature(out, s.MetricsStream)
	out = appendFeature(out, s.Jobs)
	out = appendFeature(out, s.RenderObjects)
	out = appendFeature(out, s.ObjectAdmin)
	out = appendFeature(out, s.SignIns)
	return out
}

// GitWebhook is the git push endpoint Handler mounted (nil before Handler, or
// without the apps service): main runs its inbox worker.
func (s *Server) GitWebhook() *apps.GitWebhook { return s.gitWebhook }

// Handler returns the fully wired http.Handler, or an error if misconfigured
// (missing Hydra URL, or an invalid GraphQL schema). Routes:
//
//	GET  /healthz                              (open)
//	GET  /v1/services, /v1/services/{id}       (auth)   REST
//	POST /v1/services/{id}/{suspend|resume|restart}  (auth)   REST
//	POST /graphql                              (auth)   GraphQL
//	     /mcp                                  (auth)   MCP (streamable-http)
func (s *Server) Handler() (http.Handler, error) {
	muxes, err := s.composedMuxes()
	if err != nil {
		return nil, err
	}
	// The mounts build their MCP server on first use. Build both here, so a
	// broken tool schema fails at startup and no request waits for one.
	s.MCPServer()
	s.MCPToolsetServer(ToolsetCloudAgents)
	// withBodyLimit is applied PER ROUTE inside composedMuxes, never as a blanket outer
	// wrapper (codex F11): buffering every body at the top read up to
	// MaxBodyBytes for each request BEFORE the route's cheap admission (the
	// unauthenticated webhook/deploy-hook IP limiters, the auth gate) could shed
	// it. Each mounted body-bearing handler now runs its limiter/auth first and
	// caps the body last.
	// withGzip is outermost so it observes Accept-Encoding and compresses the
	// final body; it self-exempts streaming (text/event-stream) responses so the
	// SSE live-tail / agent-session / sandbox-exec proxies still flush per event
	// (w9/m61).
	return s.wrapMuxes(muxes), nil
}

const restMountPattern = "/v1/"

type serverMuxes struct {
	root *http.ServeMux
	rest *http.ServeMux
}

func (m serverMuxes) corsRoutes() corsRoutes {
	return corsRoutes{
		root: m.root,
		delegated: map[string]*http.ServeMux{
			restMountPattern: m.rest,
		},
	}
}

func (s *Server) wrapMuxes(m serverMuxes) http.Handler {
	// The route recorder is outside the API's wrappers so the telemetry label is
	// a registered pattern of the product mux even when CORS answers a preflight
	// itself. Outermost, every request runs under a held-rows buffer, so no
	// route can be mounted where a refused write still records `success`
	// (w37/m947).
	api := withGzip(withSecurityHeaders(s.TrustedProxies, withRenderRequestID(s.TrustedProxies, withCORS(s.CORSOrigin, m.corsRoutes()))))
	return withHeldAuditRows(s.withOIDCIssuerHost(recordRoutePattern(m.root, api)))
}

// withOIDCIssuerHost gives the Managed OIDC issuer (ADR116 D1, D2) its whole
// host: on oidc.<root domain> only the issuer's documents answer, and the
// issuer answers nowhere else. The host is matched as a name, whatever its
// letter case, port or trailing dot, which a ServeMux host pattern does not do.
//
// The issuer is served past the API's CORS, security-header and gzip wrappers:
// Render's answers OPTIONS with its own 405 and sends none of their headers
// (w8-routine/436). Its documents are public by design (a provider fetches them
// with no credential); the shared limiter keys them on the client address
// without naming the budget, and the gzip says Vary only on what it compresses,
// as Render's issuer.
func (s *Server) withOIDCIssuerHost(api http.Handler) http.Handler {
	if s.OIDCIssuer == nil {
		return api
	}
	host := s.OIDCIssuer.Host()
	route := host + "/"
	issuer := withGzipVaryOnCompress(s.quietRateLimitMiddleware()(s.OIDCIssuer))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if publichost.NormalizeHost(r.Host) != host {
			api.ServeHTTP(w, r)
			return
		}
		routeRecorderFrom(r.Context()).record(route)
		issuer.ServeHTTP(w, r)
	})
}

// composedMuxes returns both routing layers needed by Handler: the root mux it
// serves and the method-qualified REST mux mounted behind root's /v1/ wildcard.
// CORS consults both so its answer comes from the actual registered routes.
func (s *Server) composedMuxes() (serverMuxes, error) {
	authGate, err := s.newAuthGate()
	if err != nil {
		return serverMuxes{}, err
	}
	auth := authGate.middleware
	schema, err := s.newSchema()
	if err != nil {
		return serverMuxes{}, err
	}
	s.schema = schema

	mux := http.NewServeMux()
	// Per-route body cap (codex F11): mounted AFTER each route's cheap admission
	// so an over-budget or unauthenticated caller is shed before its body is
	// buffered. Zero/disabled MaxBodyBytes makes this a pass-through.
	bodyLimit := withBodyLimit(s.MaxBodyBytes)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	// GET /warmup (w2/m1159): Render's SDKs open a connection to a sandbox's
	// connectHost while it starts, so the first exec reuses it. bex's connect
	// host is the API host, so this answers 204 with no body, no credential and
	// no tenant data, and reads nothing; the SDKs ignore its status. It sits
	// behind the client-address limiter without RateLimit headers, as a
	// constant-cost route an unauthenticated caller may call freely.
	mux.Handle("GET /warmup", s.quietRateLimitMiddleware()(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})))
	// The public price sheet (bex-native; Render publishes prices only as a web
	// page): bex.co fetches it so its pricing page quotes what bex charges.
	// Constant bytes built at init, no credential.
	mux.HandleFunc("GET /pricing", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "public, max-age=300")
		_, _ = w.Write(pricing.Default.PublicJSON())
	})
	// The agent setup procedure, its seven setup contracts and the task routing
	// page (w4/m632): bex's render.com/agents.md, unauthenticated markdown as
	// Render's, carrying this install's MCP URL. Without a configured MCP URL
	// there is no server to point an agent at, so nothing mounts.
	if setup, err := agentsetup.New(s.OAuthResource, s.DashboardURL); err == nil {
		mux.Handle("GET /agents.md", setup)
		mux.Handle("GET /agents/{doc}", setup)
	}
	// The official Render CLI starts unauthenticated and speaks Render's wrapper
	// endpoints rather than Hydra's RFC 8628 paths directly. Mount only those
	// exact protocol routes outside the gate; they can mint tokens but cannot
	// reach a bex resource without completing Hydra's browser authorization.
	// Its authenticated revoke route registers into the one REST router below;
	// authGate.invalidate lets logout evict this pod's introspection cache.
	cliAuth := cliauth.New(s.OAuthIssuer, s.APIKeys, authGate.invalidate)
	cliAuth.RateLimiter = s.DeviceRateLimiter
	cliAuth.Refreshes = s.CLIRefreshes
	cliAuth.Access = s.OAuthAccess
	if s.SignIns != nil {
		cliAuth.SignOuts = s.SignIns
	}
	cliAuth.RegisterPublic(mux, bodyLimit)
	// The git push webhook authenticates by HMAC signature, not the OAuth gate,
	// so it mounts directly (ahead of the /v1/ wildcard — a more specific pattern
	// wins in net/http's mux). A git host can't present a bearer token. The
	// IP-keyed webhook limiter wraps the handler so a flood sheds with 429 before
	// the body read + HMAC verification (w7/m60). The arrival stamp sits outside
	// the limiter, so a slow acknowledgement can name the limiter's wait (w3/m248).
	// The handler caps its own body at GitHub's 25 MB instead of bodyLimit, and
	// reads it once under its byte budget (apps.MaxWebhookBody, w2/m1207).
	webhookLimit := s.webhookRateLimitMiddleware()
	if s.Apps != nil {
		wh := &apps.GitWebhook{Svc: s.Apps, Secret: s.WebhookSecret, GitHubSecret: s.GitHubWebhookSecret, Multitenant: s.MultitenantWebhook, Replays: s.WebhookReplays}
		// codex #7: confine a GitHub-App-signed delivery to its installation's
		// workspace. Only wire the resolver when the GitHub service is present —
		// assigning a nil *github.Service would trap a typed-nil in the interface.
		if s.GitHub != nil {
			wh.Installations = s.GitHub.InstallationResolver()
			wh.PushFiles = s.GitHub.PushFiles()
		}
		if s.PRStates != nil {
			wh.PRStates = s.PRStates
		}
		if s.PRFeedback != nil {
			wh.PRFeedback = s.PRFeedback
		}
		if s.WebhookInbox != nil {
			wh.UseInbox(s.WebhookInbox)
		}
		s.gitWebhook = wh
		mux.Handle("POST /v1/webhooks/git", apps.StampDeliveryArrival(webhookLimit(wh)))
	}
	// Stripe cannot present a bex bearer token; its timestamped HMAC signature
	// is the route's authentication. The injected handler verifies it before
	// decoding or acting on any event; the limiter sheds a flood ahead of that.
	if s.StripeWebhook != nil {
		mux.Handle("POST /v1/webhooks/stripe", webhookLimit(bodyLimit(s.StripeWebhook)))
	}
	// Deploy hooks authenticate with the unguessable URL token itself. Mount the
	// whole prefix outside OAuth so malformed credentials containing an extra
	// slash still reach the hook handler's uniform 404 instead of falling through
	// to the authenticated /v1 wildcard and becoming a distinguishing 401.
	if s.Deploys != nil {
		// The hook opens the same deploy the authenticated trigger verb does
		// (a token lookup, the billing gate, then the trigger), so it ends a
		// stalled dependency at the same request budget with an answer
		// instead of hanging past the write timeout into the edge's 502
		// (w3/176).
		hook := s.withRequestBudget(s.deployHookLookupRateLimitMiddleware()(bodyLimit(s.Deploys.DeployHookHandler())))
		mux.Handle("/v1/deploy-hooks", hook)
		mux.Handle("/v1/deploy-hooks/", hook)
		// Render's URL shape, https://api.render.com/deploy/srv-…?key=….
		mux.Handle("/deploy/", hook)
	}
	// The pinned Render CLI redeems a sandbox run connect token (minted by the
	// gated `POST /v1/sandboxes/{id}/runs/{operation}/token`) at the `uri` bex
	// returned, carrying that HMAC token — not an OAuth credential — as its
	// Bearer, so the redeem route mounts outside the gate (w7/m147). The token
	// itself binds workspace, sandbox, execution, and command, is single-use,
	// and expires within 60s, and its mint is rate limited per user (Render's
	// exec and file-transfer rates, w22/m443), so a redeem that succeeds needs
	// no second budget: an IP-keyed budget sheds only a flood of tokens that
	// do not redeem.
	if s.Sandbox != nil {
		refused := s.sandboxConnectRateLimitMiddleware()
		mux.Handle(sandbox.ConnectStreamPattern, refused(bodyLimit(s.Sandbox.ConnectStreamHandler())))
		// Render's `session` run (w22/m1208): the same token, redeemed by a
		// WebSocket upgrade, carries the command's stdin and signals.
		mux.Handle(sandbox.ConnectSessionPattern, refused(s.Sandbox.ConnectSessionHandler()))
		// File bodies have their own streaming bounds; the JSON request limit
		// would truncate otherwise valid uploads before they reach the gateway.
		files := refused(s.Sandbox.ConnectFileHandler())
		mux.Handle(sandbox.ConnectFileUploadPattern, files)
		mux.Handle(sandbox.ConnectFileDownloadPattern, files)
	}
	// Avatars (w1/m648): the upload URL avatarPresignedUpload mints carries its
	// own single-use token, as Render's presigned PUT carries a signature, and
	// an avatar image is shown wherever its owner is, by a 128-bit key. Both
	// mount outside the gate, behind the shared client-address limiter so a
	// flood of guessed tokens or keys sheds before it reaches the store.
	if s.Avatars != nil {
		limit := s.rateLimitMiddleware()
		mux.Handle(avatars.UploadPattern, limit(s.Avatars.UploadHandler()))
		mux.Handle(avatars.DownloadPattern, limit(s.Avatars.DownloadHandler()))
	}
	// All three adapters sit behind the same auth gate, with rate limiting inside
	// the auth wrapper so the limiter keys on the resolved caller Identity. The
	// gate itself recognizes github's one exact signed-state callback exception;
	// keeping the mount here ensures every other /v1 route stays covered.
	rl := s.rateLimitMiddleware()
	restMux := s.restHandler(cliAuth)
	rest, err := newRenderRequestValidator(restMux)
	if err != nil {
		return serverMuxes{}, err
	}
	restRL := s.restRateLimitMiddleware(restMux, rest.contract)
	// bodyLimit is innermost: auth (bearer/cookie — never the body) and the
	// identity-keyed rate limiter both admit the request before its body is
	// buffered, so an unauthenticated or throttled caller is rejected without the
	// server reading up to MaxBodyBytes (codex F11). The operation-class gate
	// sits outside the OpenAPI validator so a read-only token is refused
	// before schema work runs.
	// recordRoutePattern sits innermost, right against the REST mux: the
	// wrappers outside it clone the request, so reading r.Pattern after the
	// fact would only ever see the outer `/v1/` mount, not the specific route
	// the telemetry needs (w3/m84). withRenderErrorCodes is outermost, so the
	// gate's and every middleware's refusal on a Render operation answers only
	// Render's codes (w8/411), and withRenderNotFound beside it Render's
	// sentence for a resource a route cannot find (w6/390). withPathAsSent
	// wraps them all, so each reads the path's ids the handler does (w6/457).
	// The request budget sits in front of the gate on all three surfaces, so
	// the gate's own dependency calls end inside the write timeout too (w3/176).
	// core.AnswerHangUps is outermost, holding the request's own context, so an
	// error that is its caller hanging up is answered 499 and not logged
	// (w37/078). withRoutes is in front of the budget and the gate, which log
	// the route of a request that never reaches the mux, and
	// withUnmatchedBodyUnread in front of the body limit, the first to read a
	// body.
	gatedREST := core.AnswerHangUps(withPathAsSent(restMux, rest.contract, withRenderNotFound(restMux, withRenderErrorCodes(restMux, rest.contract, withRoutes(restMux, s.withRequestBudget(auth(restRL(withUnmatchedBodyUnread(restMux, restBodyLimit(s.MaxBodyBytes)(s.withRESTGates(restMux, s.withCLIWorkspace(recordRoutePattern(restMux, rest)))))))))))))
	mux.Handle(restMountPattern, gatedREST)
	// A document bex offers (w4/m1211), at the address documentDownloadURL
	// answers: behind the gate, which reads the browser's session cookie.
	if s.Documents != nil {
		mux.Handle(documents.DownloadPattern, s.withRequestBudget(auth(rl(s.Documents.DownloadHandler()))))
	}
	// A signed-out invitee's sign-up page previews the emailed invite with
	// no credential, as Render's reads teamInvite(code) (w10/m1207,
	// signed_out_invites.go). The token in the body is the credential; the
	// shared limiter keys the request on its client address.
	mux.Handle("POST /v1/invites/preview", withSignedOut(gatedREST,
		s.withRequestBudget(rl(bodyLimit(s.Members.SignedOutInvitePreviewHandler())))))
	// GraphQL is body-bearing JSON and supports POST only. A method-qualified
	// pattern makes ServeMux return 405 before auth/body decoding for GET. Both
	// carry the environment editor's and agents' secret-file writes
	// (patchServiceEnvironment, patch_service_environment), and the operation is
	// unknown until the body is read, so both take the environment cap.
	environmentBody := withBodyLimit(environmentBodyLimit(s.MaxBodyBytes))
	gatedGraphQL := auth(rl(environmentBody(s.graphqlHandler())))
	signedOutSchema, err := s.newSignedOutSchema()
	if err != nil {
		return serverMuxes{}, err
	}
	mux.Handle("POST /graphql", s.withRequestBudget(withSignedOut(gatedGraphQL,
		rl(s.signedOutGraphQLHandler(signedOutSchema, gatedGraphQL)))))
	mux.Handle("/mcp", s.withRequestBudget(auth(rl(environmentBody(s.mcpHTTPHandler())))))
	// The cloud-agents toolset (ADR094 D1): the same server, auth gate, rate
	// limiter, workspace binding and scope gate, serving only the nine
	// cloud-agent tools plus list_workspaces and list_repos. Its handler caps
	// a body at Devin's 4 MiB itself, in that server's words, whatever
	// BEX_MAX_BODY_BYTES says (admitDevinRequest, w37/091).
	mux.Handle(cloudAgentsMountPath, s.withRequestBudget(auth(rl(s.mcpToolsetHTTPHandler(ToolsetCloudAgents)))))

	// RFC 9728 protected-resource metadata (w4/m9): open by design — it's how an
	// unauthenticated MCP client discovers the authorization server (the MCP
	// authorization spec requires it). One list (protectedResources) decides
	// both these mounts and the 401 challenges that point at them, so a hint
	// and its document can't drift. scopes_supported advertises the closed
	// least-privilege vocabulary (w8/m27): discovery-driven clients request
	// exactly these; bex.api is a platform-client compatibility alias and is
	// not advertised.
	for _, pr := range s.protectedResources() {
		scopes := core.AdvertisedScopes()
		if pr.scope != "" {
			scopes = []string{pr.scope}
		}
		doc := map[string]any{
			"resource":                 pr.resource,
			"authorization_servers":    []string{s.OAuthIssuer},
			"bearer_methods_supported": []string{"header"},
			"scopes_supported":         scopes,
		}
		pattern := "GET " + protectedResourceMetadataPath + pr.path
		if pr.path == cloudAgentsMountPath {
			pattern = cloudAgentsMetadataPath // Devin's answers every method (w37/101)
		}
		mux.HandleFunc(pattern, func(w http.ResponseWriter, _ *http.Request) {
			core.WriteJSON(w, http.StatusOK, doc)
		})
	}

	return serverMuxes{root: mux, rest: restMux}, nil
}

// rateLimitMiddleware returns the rate-limiting middleware when a RateLimiter
// is configured, or a no-op pass-through when it is nil (disabled).
func (s *Server) rateLimitMiddleware() func(http.Handler) http.Handler {
	if s.RateLimiter == nil {
		return func(h http.Handler) http.Handler { return h }
	}
	return s.RateLimiter.Middleware
}

// quietRateLimitMiddleware is rateLimitMiddleware without the RateLimit
// headers on an admitted request (RateLimiter.QuietMiddleware).
func (s *Server) quietRateLimitMiddleware() func(http.Handler) http.Handler {
	if s.RateLimiter == nil {
		return func(h http.Handler) http.Handler { return h }
	}
	return s.RateLimiter.QuietMiddleware
}

// LimitSandboxOperations gives sandbox operations Render's per-user,
// per-operation rate limits in place of the general budget (w22/m443, ADR104
// D7), on REST, GraphQL and MCP alike. A user's API keys share that user's
// buckets through the lookup that caps a key at its creator's role
// (core.Base.KeyCreators); without one each key is a caller of its own. It
// does nothing without a general limiter (BEX_RATE_LIMIT=0 turns both off) or
// without the sandbox feature, and must run before Handler().
func (s *Server) LimitSandboxOperations() {
	if s.RateLimiter == nil || s.Sandbox == nil {
		return
	}
	var keys core.KeyCreatorResolver
	if s.Sandbox.Base != nil {
		keys = s.Sandbox.KeyCreators
	}
	limits := sandbox.NewRateLimits(keys)
	if s.RateLimitStore != nil {
		limits.SetSharedStore(s.RateLimitStore)
	}
	s.Sandbox.RateLimits = limits
	s.RateLimiter.Operations = limits
}

// webhookRateLimitMiddleware returns the IP-keyed limiter that wraps the two
// unauthenticated webhook intakes, or a no-op pass-through when disabled. It
// runs OUTSIDE the auth gate, so RateLimiter.Middleware keys on IP (no Identity
// is ever attached to a webhook request) — shedding a flood before the handler
// reads the body or verifies the HMAC.
func (s *Server) webhookRateLimitMiddleware() func(http.Handler) http.Handler {
	if s.WebhookRateLimiter == nil {
		return func(h http.Handler) http.Handler { return h }
	}
	return s.WebhookRateLimiter.Middleware
}

// deployHookLookupRateLimitMiddleware returns the IP-keyed outer limiter for
// deploy hooks. It wraps the complete handler so shedding happens before token
// validation, digest-index lookup, and the inner per-token bucket.
func (s *Server) deployHookLookupRateLimitMiddleware() func(http.Handler) http.Handler {
	if s.DeployHookLookupRateLimiter == nil {
		return func(h http.Handler) http.Handler { return h }
	}
	return s.DeployHookLookupRateLimiter.Middleware
}

// sandboxConnectRateLimitMiddleware returns the IP-keyed budget of refused
// sandbox connect tokens, or a pass-through when it is disabled.
func (s *Server) sandboxConnectRateLimitMiddleware() func(http.Handler) http.Handler {
	if s.SandboxConnectRateLimiter == nil {
		return func(h http.Handler) http.Handler { return h }
	}
	return s.SandboxConnectRateLimiter.RefusedCredentialMiddleware
}

func (s *Server) newAuthGate() (*oryAuth, error) {
	if s.HydraAdminURL == "" {
		return nil, core.Err(errNoHydraURL)
	}
	// Feed the gate the api-key last-used recorder when the feature is wired, so a
	// successful API-key introspection stamps the key off the request path (w4/m13).
	var touch func(string)
	if s.APIKeys != nil {
		touch = s.APIKeys.TouchAPIKey
	}
	gate := newOryAuth(s.HydraAdminURL, s.KratosURL, s.OAuthResource, s.OAuthIssuer, s.resourceMetadataURL(), s.OAuthRequireAudience, s.AuthAdmission, s.Onboard, touch, s.apiScope())
	gate.setPlatformClientIDs(s.OAuthPlatformClients)
	gate.mcpChallenges = s.mcpChallenges()
	gate.revocations = s.OAuthRevocations
	gate.metrics = s.OriginMetrics
	gate.requireVerifiedEmail = s.RequireVerifiedEmail
	gate.emailVerification = s.EmailVerification
	gate.trustOrigins(s.CORSOrigin)
	if s.SignIns != nil {
		gate.signIns = s.SignIns
	}
	// The durable-credential mint verbs' class gate (round-7 F3) resolves
	// platform clients through the same operator-owned registry the audience rule
	// uses. Every feature service shares this one Base.
	if s.APIKeys != nil && s.APIKeys.Base != nil && s.APIKeys.Base.PlatformClients == nil {
		s.APIKeys.Base.PlatformClients = gate
	}
	return gate, nil
}

// apiScope is retained so existing constructors and round-14 tests keep
// compiling. Discovery no longer advertises it; the closed vocabulary is
// core.AdvertisedScopes.
func (s *Server) apiScope() string {
	return cmp.Or(s.OAuthAPIScope, DefaultAPIScope)
}

// protectedResourceMetadataPath is RFC 9728's well-known path, which a
// resource's own path follows (§3.1).
const protectedResourceMetadataPath = "/.well-known/oauth-protected-resource"

// cloudAgentsMetadataPath is the one document that answers as Devin's server's
// does (admitDevinOrigin), where the others answer as Render's.
const cloudAgentsMetadataPath = protectedResourceMetadataPath + cloudAgentsMountPath

// isProtectedResourceMetadata reports whether path is one protectedResources
// serves a document at: the root or an MCP endpoint's path-inserted URL.
func isProtectedResourceMetadata(path string) bool {
	suffix, ok := strings.CutPrefix(path, protectedResourceMetadataPath)
	return ok && (suffix == "" || slices.Contains(mcpEndpointPaths, suffix))
}

// resourceOrigin is the resource URI's scheme and host, where bex-api serves
// its RFC 9728 metadata. Empty when discovery isn't configured or the resource
// URI doesn't parse.
func (s *Server) resourceOrigin() string {
	if s.OAuthIssuer == "" || s.OAuthResource == "" {
		return ""
	}
	u, err := url.Parse(s.OAuthResource)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

// resourceMetadataURL is the public URL of this API's root RFC 9728 metadata
// document — what a 401 outside the MCP endpoints advertises. Empty when
// discovery isn't configured.
func (s *Server) resourceMetadataURL() string {
	if origin := s.resourceOrigin(); origin != "" {
		return origin + protectedResourceMetadataPath
	}
	return ""
}

// protectedResource is one RFC 9728 metadata document bex-api serves: at the
// well-known path followed by path, naming resource.
type protectedResource struct {
	path, resource string
	// scope is the one scope the endpoint's 401 asks for and its document
	// lists, as Devin's server asks for `devin` (w37/050). Empty for the root
	// document and /mcp, which list every advertised scope and whose 401, like
	// Render's, asks for none.
	scope string
}

// protectedResources are the documents bex-api serves, none when discovery
// isn't configured. The root one names BEX_OAUTH_RESOURCE, as Render's root
// names its /mcp. Each MCP endpoint has its own at its path-inserted URL,
// naming the endpoint's URL, which is what RFC 9728 §3.3 has a client check
// (w37/m1144). Every token is bound to BEX_OAUTH_RESOURCE, the /mcp URL
// (agentsetup), and the consent page grants it for the /cloud-agents
// resource too, so the cloud-agents document mints no second audience. That
// endpoint asks for bex.cloud_agents alone, the scope its toolset needs
// (ADR094 D9).
func (s *Server) protectedResources() []protectedResource {
	origin := s.resourceOrigin()
	if origin == "" {
		return nil
	}
	out := []protectedResource{{resource: s.OAuthResource}}
	for _, path := range mcpEndpointPaths {
		pr := protectedResource{path: path, resource: origin + path}
		if path == cloudAgentsMountPath {
			pr.scope = core.ScopeCloudAgents
		}
		out = append(out, pr)
	}
	return out
}

// mcpChallenges is the WWW-Authenticate challenge of each MCP endpoint's 401,
// by path, as Render's server words its own: the endpoint's URL as the realm
// and its path-inserted metadata URL (w37/m1144), then the endpoint's own
// scope when it has one, as Devin's server names `devin` (w37/050).
func (s *Server) mcpChallenges() map[string]string {
	metadata := s.resourceMetadataURL()
	out := map[string]string{}
	for _, pr := range s.protectedResources() {
		if pr.path == "" {
			continue
		}
		challenge := `Bearer realm="` + pr.resource + `", resource_metadata="` + metadata + pr.path + `"`
		if pr.scope != "" {
			challenge += `, scope="` + pr.scope + `"`
		}
		out[pr.path] = challenge
	}
	return out
}

// restHandler mounts every feature's REST fragment on one mux — the single REST
// router (Render-public-API compatible), served under /v1.
// restHandler assembles the single REST router from every feature's fragment.
// extra carries registrars constructed inside Handler() itself (cliauth's
// authenticated revoke route needs the auth gate's cache hook), so even those
// stay inside the one router rather than becoming parallel root mounts.
func (s *Server) restHandler(extra ...restRegistrar) *http.ServeMux {
	mux := http.NewServeMux()
	for _, f := range s.features() {
		if r, ok := f.(restRegistrar); ok {
			r.RegisterREST(mux)
		}
	}
	for _, r := range extra {
		r.RegisterREST(mux)
	}
	// Render supports "workflows" as a resource type; the official CLI probes
	// GET /v1/workflows when resolving --resources for multi-resource log queries.
	// bex does not implement workflows, so stub the list endpoint to return an
	// empty array rather than 404 (which the CLI treats as a fatal resolution
	// error). The {id} sub-routes are omitted — only the list is probed. An
	// owner the caller cannot find is 404 `not found: owners <ids>`, as on
	// Render (read live 2026-12-27, w6/m1173).
	mux.HandleFunc("GET /v1/workflows", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		_, _, err := core.FindOwners(r.Context(), core.OwnersNotFound, core.ListedValues(r.URL.Query(), "ownerId"), func(ctx context.Context, owner string) error {
			return s.Apps.AuthorizeAs(core.WithWorkspace(ctx, owner), "api.ListWorkflows", core.RelCanView)
		})
		return []struct{}{}, err
	}))
	return mux
}

// newSchema merges every feature's GraphQL fragments into the single root Query
// and Mutation objects — the one schema the /graphql handler serves.
func (s *Server) newSchema() (graphql.Schema, error) {
	schema, err := s.composeSchema()
	if err != nil {
		return schema, err
	}
	// Each root field settles its own audit rows: a refused mutation in a
	// document leaves no `success` row, a sibling that wrote keeps its own.
	holdAuditRowsPerRootField(&schema)
	refuseBlankOwnerOnceAuthorized(&schema)
	return schema, nil
}

// composeSchema is newSchema without the held audit rows: the schema the
// held-rows guard drives as its control.
func (s *Server) composeSchema() (graphql.Schema, error) {
	query := graphql.Fields{}
	mutation := graphql.Fields{}
	var types []graphql.Type
	for _, f := range s.features() {
		if p, ok := f.(gqlQueryProvider); ok {
			maps.Copy(query, p.GraphQLQuery())
		}
		if p, ok := f.(gqlMutationProvider); ok {
			maps.Copy(mutation, p.GraphQLMutation())
		}
		// An interface's implementations reach the schema only when named:
		// no field returns them by their own type (w1/m658's SandboxEvent).
		if p, ok := f.(gqlTypesProvider); ok {
			types = append(types, p.GraphQLTypes()...)
		}
	}
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: query}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: mutation}),
		Types:    types,
	})
	if err != nil {
		return schema, err
	}
	// An errored field must resolve to null. graphql-go leaks the resolver's
	// un-completed return value into the response instead, which turned every
	// `(SomeView, error)` read verb's not-found into a zero-value object rather
	// than null (w6/m44) — see gqlutil.NilOnError.
	gqlutil.NilOnError(&schema)
	return schema, nil
}

// graphqlHandler serves POST /graphql over the compiled schema, timing each
// document into the operation histogram (w3/m84 — GraphQL answers 200 with an
// `errors` array, so the HTTP metrics alone cannot say whether a mutation
// worked).
func (s *Server) graphqlHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, o := range s.serveGraphQL(w, r) {
			s.OriginMetrics.observeGraphQL(o.operation, o.opType, o.outcome, o.took)
		}
	})
}

// graphqlObservation is one document's telemetry: its bounded dimensions and
// how long it took.
type graphqlObservation struct {
	operation, opType, outcome string
	took                       time.Duration
}

// graphqlRequestBody is one GraphQL-over-HTTP operation (single or batch element).
type graphqlRequestBody struct {
	Query         string         `json:"query"`
	OperationName string         `json:"operationName"`
	Variables     map[string]any `json:"variables"`
}

// serveGraphQL answers one GraphQL request and returns the telemetry of each
// document it ran. The request context already carries the caller Identity
// (attached by the auth middleware), which the feature resolvers' authorize
// gate reads.
//
// Bodies may be a single operation object or a JSON array of operations (the
// Apollo BatchHttpLink shape). A batch shares one auth admission slot — which
// is what stops the Metrics page's fan-out from shedding the session (w4/m100)
// — but each member costs a rate-limit token, as it would sent alone, and the
// members share one validation budget (gqlBudget).
//
// A single operation is timed from the start of the request. Each member of a
// batch is timed on its own, under its own operation: the members run one after
// another, so timing the whole POST under its first member credited that
// member with every other member's cost (w22/m1090). A request refused before
// any document runs is one observation with no operation to name.
func (s *Server) serveGraphQL(w http.ResponseWriter, r *http.Request) []graphqlObservation {
	start := time.Now()
	refused := func(outcome string) []graphqlObservation {
		return []graphqlObservation{{gqlOperationOther, gqlTypeQuery, outcome, time.Since(start)}}
	}
	limit := graphqlBodyLimit(s.MaxBodyBytes)
	raw, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if err != nil {
		core.WriteErrStatus(w, http.StatusBadRequest, "bad request")
		return refused(gqlOutcomeInvalid)
	}
	if int64(len(raw)) > limit {
		core.WriteErrStatus(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("request body exceeds %d bytes", limit))
		return refused(gqlOutcomeInvalid)
	}
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		core.WriteErrStatus(w, http.StatusBadRequest, "bad request")
		return refused(gqlOutcomeInvalid)
	}
	if raw[0] == '[' {
		var bodies []graphqlRequestBody
		if err := json.Unmarshal(raw, &bodies); err != nil || len(bodies) == 0 {
			core.WriteErrStatus(w, http.StatusBadRequest, "bad request")
			return refused(gqlOutcomeInvalid)
		}
		// Cap batch size so one POST cannot amplify into unbounded resolver work.
		const maxGraphQLBatch = 32
		if len(bodies) > maxGraphQLBatch {
			core.WriteErrStatus(w, http.StatusBadRequest, "bad request")
			return refused(gqlOutcomeInvalid)
		}
		// The limiter charged the request one token; each further member
		// costs one more, before any of them runs.
		batchUsedStore := false
		if len(bodies) > 1 && s.RateLimiter != nil {
			var ok bool
			ok, batchUsedStore = s.RateLimiter.admit(w, r, len(bodies)-1)
			if !ok {
				return refused(gqlOutcomeRejected)
			}
		}
		// One execution deadline for the whole array: the HTTP write deadline
		// covers the response, not each member, so per-member budgets could sum
		// past it and lose every result to an edge 502 (w4/m211). Each member
		// runs within what is left.
		ctx, cancel := context.WithTimeout(r.Context(), s.execBudget())
		defer cancel()
		results := make([]*graphql.Result, len(bodies))
		observations := make([]graphqlObservation, len(bodies))
		budget := &gqlBudget{}
		for i := range bodies {
			memberCtx := ctx
			if i > 0 {
				// Each further member paid a general token of its own, and a
				// sandbox-only member gives its own back (w22/m443).
				memberCtx = core.WithRateLimitScope(ctx, core.RateLimitScopeFrom(ctx).Another(batchUsedStore))
			}
			began := time.Now()
			op, typ, out, result := s.executeGraphQL(memberCtx, bodies[i], budget)
			results[i] = result
			observations[i] = graphqlObservation{op, typ, out, time.Since(began)}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(results)
		return observations
	}
	var body graphqlRequestBody
	if err := json.Unmarshal(raw, &body); err != nil {
		core.WriteErrStatus(w, http.StatusBadRequest, "bad request")
		return refused(gqlOutcomeInvalid)
	}
	operation, opType, outcome, result := s.executeGraphQL(r.Context(), body, &gqlBudget{})
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
	return []graphqlObservation{{operation, opType, outcome, time.Since(start)}}
}

// executeGraphQL runs one document against the compiled schema, drawing its
// validation on budget, which the request's other documents share.
func (s *Server) executeGraphQL(parent context.Context, body graphqlRequestBody, budget *gqlBudget) (operation, opType, outcome string, result *graphql.Result) {
	operation, opType = gqlOperationOther, gqlTypeQuery
	if strings.TrimSpace(body.Query) == "" {
		return operation, opType, gqlOutcomeInvalid, graphqlErrorResult(errors.New("query is required"))
	}
	if err := checkGraphQLText(body.Query); err != nil {
		return operation, opType, gqlOutcomeInvalid, graphqlErrorResult(err)
	}
	if err := budget.spendDocument(body.Query); err != nil {
		return operation, opType, gqlOutcomeInvalid, graphqlErrorResult(err)
	}
	// One parse feeds telemetry dims, the cost gate, the scope check and
	// execution.
	doc, parseErr := parseGraphQL(body.Query)
	if parseErr == nil {
		fragments, ops, err := graphqlDefinitions(doc)
		if err != nil {
			return operation, opType, gqlOutcomeInvalid, graphqlErrorResult(err)
		}
		operation, opType = graphqlOperationDimsFrom(fragments, ops, body.OperationName)
		// Cost gate (w1/m65 F9): reject an over-budget document before execution.
		if err := validateGraphQLComplexityParsed(fragments, ops, budget); err != nil {
			return operation, opType, gqlOutcomeInvalid, graphqlErrorResult(err)
		}
		if err := countGraphQLIntrospection(&s.schema, fragments, ops, body.Variables, budget); err != nil {
			return operation, opType, gqlOutcomeInvalid, graphqlErrorResult(err)
		}
		if err := s.requireGraphQLScopeFrom(parent, fragments, ops, body.OperationName, body.Variables); err != nil {
			return operation, opType, graphqlOutcome(err), graphqlErrorResult(err)
		}
		if _, bad := invalidGraphQLText(&s.schema, fragments, ops, body.Variables); bad {
			err := core.NewInvalidTextError("argument")
			return operation, opType, graphqlOutcome(err), graphqlErrorResult(err)
		}
	}
	// Env-var reads nest under the apps Service type but live in the secrets
	// feature; inject the reader so those resolvers reach it via context (the
	// shared Service GraphQL type stays stateless — no per-server closure).
	// Each document reads through its own budget (gqlMaxNestedReads).
	ctx := parent
	reads := &nestedReads{}
	if s.Secrets != nil {
		reads.envVars, reads.secretFiles = s.Secrets, s.Secrets
		ctx = core.WithEnvVars(ctx, reads)
		ctx = core.WithSecretFiles(ctx, reads)
	}
	// Every avatarDownload field of the document reads through one batch, so a
	// members list costs one store read, not one per member (w1/m648).
	if s.Avatars != nil {
		ctx = core.WithAvatarBatch(ctx, core.NewAvatarBatch(s.Avatars.URLs()))
	}
	// The outboundIps field nests the apps Service's own outbound-IPs verb
	// under the same stateless type through the matching reader seam.
	if s.Apps != nil {
		reads.outboundIPs = s.Apps
		ctx = core.WithOutboundIPs(ctx, reads)
		// So do a service's commit reads, the Deploy a specific commit
		// picker's list and lookup (w2/m861).
		reads.repoCommits = s.Apps
		ctx = core.WithRepoCommits(ctx, reads)
	}
	// graphql-go starts resolving before it looks at ctx, so an expired
	// context alone does not keep a write from starting: refuse here, at the
	// last point before dispatch (w4/m211).
	if parent.Err() != nil {
		return operation, opType, gqlOutcomeUnavailable, graphqlErrorResult(errOperationNotStarted)
	}
	// Bound execution time so a single expensive document can't tie up a
	// resolver goroutine indefinitely (F9).
	ctx, cancel := context.WithTimeout(ctx, s.execBudget())
	defer cancel()
	result = s.runGraphQL(ctx, body, doc, parseErr)
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		noteGraphQLOutOfTime(parent, opType, operation, body.OperationName)
	}
	result.Errors = sanitizeGraphQLErrors(parent, result.Errors, opType == gqlTypeMutation)
	return operation, opType, graphqlResultOutcome(parent, result.Errors), result
}

// execBudget is the GraphQL execution budget: per document, and shared by
// every member of a batch.
func (s *Server) execBudget() time.Duration {
	if s.gqlBudget > 0 {
		return s.gqlBudget
	}
	return gqlExecTimeout
}

// errOperationNotStarted answers a batch member that never ran. Earlier
// members may have committed, so it points at a re-read.
var errOperationNotStarted = core.NewUnavailableError(core.CodeOperationNotStarted,
	"this operation did not start because the request ran out of time; earlier operations in the same request may have completed, so reload to see their outcome before trying again", nil)

// graphqlErrorResult is the pre-execution error envelope (input / cost gate / scope)
// for both single-document and batch execute paths.
func graphqlErrorResult(err error) *graphql.Result {
	fe := gqlerrors.FormattedError{Message: err.Error()}
	var coded *core.CodedError
	if errors.As(err, &coded) {
		if ext := coded.Extensions(); len(ext) > 0 {
			fe.Extensions = ext
		}
	}
	return &graphql.Result{Errors: []gqlerrors.FormattedError{fe}}
}

// graphqlResultOutcome classifies a completed document by its FIRST error —
// graphql-go reports one entry per failed field, and the first is the one a
// client acts on. A parse/validation error (no wrapped resolver error) is an
// invalid document, not a server fault, and a resolver the caller of ctx
// abandoned is canceled (core.CallerCanceled).
func graphqlResultOutcome(ctx context.Context, errs []gqlerrors.FormattedError) string {
	if len(errs) == 0 {
		return gqlOutcomeOK
	}
	resolverErr := resolverError(errs[0].OriginalError())
	if resolverErr == nil {
		return gqlOutcomeInvalid
	}
	if core.CallerCanceled(ctx, resolverErr) {
		return gqlOutcomeCanceled
	}
	return graphqlOutcome(resolverErr)
}

// queryTimeoutMessage is what a GraphQL client reads when a resolver hits
// its execution budget.
const queryTimeoutMessage = "query timed out; narrow the time range or the search and try again"

// writeOutcomeUnknownMessage is what a GraphQL client reads when a mutation
// hits its execution budget. The work is not rolled back and may still be finishing,
// so the query advice ("narrow it and try again") would be wrong here.
const writeOutcomeUnknownMessage = "the change ran out of time and may have been applied in part or in full; reload to see its outcome before trying again"

// sanitizeGraphQLErrors applies core.WriteErr's redaction policy on the GraphQL
// surface: a resolver error that is not a public/classified error (a raw
// pgx/Kubernetes failure) has its message replaced with a generic string and the
// real cause logged, so internal detail — constraint names, connection strings,
// paths — never reaches the client. Pure parse/validation errors (which wrap no
// resolver error) keep their client-needed message, as do coded and sentinel
// errors. Shares core.IsPublicError with WriteErr so REST and GraphQL redact the
// exact same set. ctx is the request's own context: its caller's cancellation
// is not logged (core.CallerCanceled).
func sanitizeGraphQLErrors(ctx context.Context, errs []gqlerrors.FormattedError, mutation bool) []gqlerrors.FormattedError {
	for i := range errs {
		resolverErr := resolverError(errs[i].OriginalError())
		// nil → a parse/validation error that wraps no resolver error: keep it,
		// minus any variable value it echoes.
		if resolverErr == nil {
			errs[i].Message = redactInvalidValue(errs[i].Message)
			continue
		}
		// graphql-go's operation selection fails with plain errors (no path, no
		// locations) that wrap no resolver; they are the caller's to fix (w4/484).
		if isOperationSelectionError(errs[i]) {
			continue
		}
		if core.IsPublicError(resolverErr) {
			// graphql-go reads extensions off the returned error only, so a
			// CodedError a resolver wrapped (fmt.Errorf("…: %w", coded)) would
			// lose its code on GraphQL alone: REST and MCP find it with
			// errors.As (w5/m118).
			var coded *core.CodedError
			if _, has := errs[i].Extensions["code"]; !has && errors.As(resolverErr, &coded) {
				errs[i].Extensions = coded.Extensions()
			}
			if wsID := core.JoinHintWorkspaceID(resolverErr); wsID != "" {
				if errs[i].Extensions == nil {
					errs[i].Extensions = map[string]any{}
				}
				if _, has := errs[i].Extensions["joinHint"]; !has {
					errs[i].Extensions["joinHint"] = map[string]any{"workspaceId": wsID}
				}
			}
			continue
		}
		// A resolver that ran out of the execution budget is the caller's
		// signal to narrow the request, not an internal fault (w4/m140). Nor
		// is one whose caller went away (w37/055): it is answered alike, for
		// nobody, and not logged, and the operation histogram counts it under
		// the canceled outcome.
		if errors.Is(resolverErr, context.DeadlineExceeded) || core.CallerCanceled(ctx, resolverErr) {
			errs[i].Message = queryTimeoutMessage
			errs[i].Extensions = core.CodeExtensions(core.CodeQueryTimeout)
			// A write that timed out is not known to have done nothing.
			if mutation {
				errs[i].Message = writeOutcomeUnknownMessage
				errs[i].Extensions = core.CodeExtensions(core.CodeWriteOutcomeUnknown)
			}
			continue
		}
		log.Printf("bex-api graphql: internal error: %v", resolverErr)
		errs[i].Message = "internal error"
		errs[i].Extensions = core.CodeExtensions(core.CodeInternal)
	}
	return errs
}

// invalidValuePrefix matches the head of graphql-go's two value-echoing
// errors: variable coercion (`Variable "$name" got invalid value <JSON>.`)
// and an inline argument literal (`Argument "name" has invalid value
// <literal>.`), each followed by one reason per line.
var invalidValuePrefix = regexp.MustCompile(`^(Variable "\$|Argument ")([_A-Za-z][_0-9A-Za-z]*)" (?:got|has) invalid value `)

// The reason lines graphql-go's value checks produce, behind any number of
// `In field "x": ` / `In element #n: ` prefixes: kept whole, or kept up to
// the `, found <value>.` tail that echoes the value.
var (
	invalidValueReasonPath  = `^((?:In (?:field "[_A-Za-z][_0-9A-Za-z]*"|element #[0-9]+): )*)`
	invalidValueReasonWhole = regexp.MustCompile(invalidValueReasonPath + `(?:Unknown field\.|Expected "[_A-Za-z][_0-9A-Za-z]*!", found null\.|Expected "[_A-Za-z][_0-9A-Za-z]*", found not an object\.)$`)
	invalidValueReasonTyped = regexp.MustCompile(invalidValueReasonPath + `(Expected type "[_A-Za-z][_0-9A-Za-z]*"), found `)
)

// redactInvalidValue drops the value from a graphql-go variable or argument
// value error, keeping the variable or argument name and each reason: the
// value may be a write-only secret (an agent environment's modelApiKey) and
// a client never needs it echoed. A reason line in any other shape —
// including a fragment of a multi-line value — is dropped. Every other
// message is returned as is.
func redactInvalidValue(msg string) string {
	head := invalidValuePrefix.FindStringSubmatch(msg)
	if head == nil {
		return msg
	}
	out := head[1] + head[2] + `" has an invalid value.`
	_, reasons, _ := strings.Cut(msg, "\n")
	for _, line := range strings.Split(reasons, "\n") {
		if invalidValueReasonWhole.MatchString(line) {
			out += "\n" + line
		} else if m := invalidValueReasonTyped.FindStringSubmatch(line); m != nil {
			out += "\n" + m[1] + m[2] + "."
		}
	}
	return out
}

// isOperationSelectionError matches the two errors graphql-go raises before
// executing anything when operationName does not select exactly one operation.
// The wording is pinned by a test against the real executor, so an upgrade that
// rewords it fails loudly instead of reverting to "internal error".
func isOperationSelectionError(e gqlerrors.FormattedError) bool {
	if len(e.Path) > 0 || len(e.Locations) > 0 {
		return false
	}
	return e.Message == "Must provide operation name if query contains multiple operations." ||
		strings.HasPrefix(e.Message, "Unknown operation named ")
}

// resolverError peels graphql-go's *gqlerrors.Error wrapper to recover the error
// a resolver actually returned. That wrapper does not implement Unwrap, so
// errors.Is/As cannot see the underlying core sentinel/CodedError through it.
// Returns nil for a pure parse/validation error (its OriginalError field is nil).
func resolverError(orig error) error {
	var ge *gqlerrors.Error
	if errors.As(orig, &ge) {
		return ge.OriginalError
	}
	return orig
}

// MCPServer returns the MCP server with every feature's tools registered. It is
// stateless w.r.t. sessions, so one instance per Server serves every HTTP
// session and in-memory test sessions alike (w5/107). It is built once, on
// first use, which Handler makes at startup: a broken tool schema still fails
// there, and the Server's fields must be final by then.
func (s *Server) MCPServer() *mcp.Server {
	s.mcpOnce.Do(func() { s.mcpServer = s.buildMCPServer() })
	return s.mcpServer
}

// mcpSchemaCache shares tools' inferred and resolved JSON schemas across the
// MCP servers one process builds: they depend only on each tool's Go types.
// Production builds one server, but the api tests build one per test server,
// and resolving every tool's schemas each time was most of their CPU (w5/107).
var mcpSchemaCache = mcp.NewSchemaCache()

// mcpProtocolVersions are the MCP protocol versions bex speaks: the
// session-based ones, before 2026-07-28 removed sessions. Render's server
// restricts HTTP to them (mcp.LegacyProtocolVersions, render-mcp-server
// cmd/server.go) so that workspace selection, which lives in the session, keeps
// working; a client that would speak 2026-07-28 falls back to initialize and
// gets a session (w37/m946).
var mcpProtocolVersions = slices.DeleteFunc(mcp.SupportedProtocolVersions(), func(v string) bool { return v >= mcpSessionlessProtocol })

// mcpServerInstructions is what /mcp's initialize answers as instructions:
// Render's own (render-mcp-server #316, cmd/server.go baseServerInstructions,
// sent on every initialize over HTTP and stdio) after its Workflows sentence,
// which names create_workflow, a tool bex declines (mcpKnownUpstreamOnly), and
// opens "Choosing a Render resource:", which bex cannot say of itself (w22/088).
const mcpServerInstructions = "Use `create_web_service` for HTTP/public web apps, " +
	"`create_static_site` for static sites, and `create_cron_job` for simple recurring schedules. For untouched third-party " +
	"queue workers (such as Celery or BullMQ) or multi-service stacks, use a Blueprint (`create_blueprint`)."

func (s *Server) buildMCPServer() *mcp.Server { return s.buildMCPServerFor(nil) }

// buildMCPServerFor builds the MCP server with every feature registered; a
// non-nil toolset narrows it to those tool names (list and call), so a narrow
// mount can never drift from /mcp: it is the same registration, filtered.
func (s *Server) buildMCPServerFor(toolset map[string]struct{}) *mcp.Server {
	opts := &mcp.ServerOptions{
		SchemaCache:               mcpSchemaCache,
		SupportedProtocolVersions: mcpProtocolVersions,
		PageSize:                  mcpListingPageSize,
		// Without this the go-sdk declares logging, which bex does not serve
		// (mcpRefusedMethods). It adds tools for the ones registered.
		Capabilities: &mcp.ServerCapabilities{},
	}
	if toolset == nil {
		// A narrow mount serves tools the instructions do not name.
		opts.Instructions = mcpServerInstructions
	}
	srv := mcp.NewServer(&mcp.Implementation{Name: mcpServerName, Version: mcpVersion}, opts)
	for _, f := range s.features() {
		if r, ok := f.(mcpRegistrar); ok {
			r.RegisterMCP(srv)
		}
	}
	// The one narrow mount, /mcp/cloud-agents, answers a call with no
	// workspace without pointing at select_workspace, which it does not serve.
	gate := mcpWorkspaceGate{sessions: mcpSessions{store: s.mcpSessions, now: time.Now}, cloudAgents: toolset != nil}
	if s.Apps != nil {
		gate.base = s.Apps.Base
		if gate.base != nil {
			gate.sessions.now = gate.base.Now
		}
		if s.Apps.Blueprints != nil {
			gate.blueprints = s.Apps.Blueprints.BlueprintWorkspace
		}
	}
	registerMCPSessionTools(srv, gate)
	// Innermost: the SDK validates the call it hands over.
	srv.AddReceivingMiddleware(mcpNormalizeRenderArguments)
	srv.AddReceivingMiddleware(mcpArgumentRefusal(s.DashboardURL))
	srv.AddReceivingMiddleware(mcpWorkspaceMiddleware(gate, s.requireMCPScope))
	// Outside the workspace and scope gate, as the REST limiter is: a Render
	// tool call spends its row whether or not the gate then refuses it.
	srv.AddReceivingMiddleware(s.mcpRenderRateLimits)
	// A tool call's allowed audit rows wait for its result: written when it
	// succeeded, dropped when it was refused or answered isError (w37/m947).
	srv.AddReceivingMiddleware(mcpHeldAuditRows)
	// Added last => outermost (the SDK wraps the current handler), so a call the
	// workspace/scope gate above refuses is still timed, as denied.
	if s.OriginMetrics != nil {
		srv.AddReceivingMiddleware(mcpMetricsMiddleware(s.OriginMetrics))
	}
	if toolset != nil {
		// Outside them all: a tool outside the toolset is neither listed nor
		// reachable, and never counts as a call.
		srv.AddReceivingMiddleware(mcpToolsetMiddleware(toolset))
	}
	// Outside every gate, which meets the call as the tool does.
	srv.AddReceivingMiddleware(mcpUnreadArguments)
	// Outside the toolset: a cursor names a place among the tools this server
	// lists.
	srv.AddReceivingMiddleware(mcpGoListCursor)
	// Outside the toolset: what is shared is what this server lists.
	srv.AddReceivingMiddleware(mcpShareListing)
	// Outside every gate, whose store and authorization calls it bounds too.
	srv.AddReceivingMiddleware(mcpCallBudget)
	// Outermost: a middleware added after it is not covered.
	srv.AddReceivingMiddleware(mcpRecoverPanics)
	return srv
}

// mcpNormalizeRenderArguments applies Render's pre-validation normalizations:
//   - reads every argument number as a float64, on every tool
//     (mcpArgumentsAsFloat64);
//   - drops undeclared keys from envVars entries (w5/212; Render's validate.EnvVars
//     ignores them, whereas approve_blueprint.manualEnvVars is excluded because
//     Render explicitly refuses unsupported fields, w9/m797);
//   - treats list_services(mode: "") as omitted (default "full") before SDK enum
//     validation, matching pkg/service/tools.go:96-102 while keeping tools/list
//     enum ["full", "compact"] intact (only an exact empty JSON string is
//     normalized; null, numbers, and non-empty invalid strings stay refused).
func mcpNormalizeRenderArguments(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		if call, ok := req.(*mcp.CallToolRequest); ok && call.Params != nil {
			if args, changed := mcpArgumentsAsFloat64(call.Params.Arguments); changed {
				call = withMCPArguments(call, args)
				req = call
			}
			if args, changed := mcputil.DropUndeclaredEnvVarKeys(call.Params.Name, call.Params.Arguments); changed {
				req = withMCPArguments(call, args)
			} else if call.Params.Name == "list_services" && bytes.Contains(call.Params.Arguments, []byte(`"mode"`)) {
				var top map[string]json.RawMessage
				if json.Unmarshal(call.Params.Arguments, &top) == nil {
					if rawMode, exists := top["mode"]; exists {
						var v any
						if json.Unmarshal(rawMode, &v) == nil {
							if s, isStr := v.(string); isStr && s == "" {
								delete(top, "mode")
								if out, err := json.Marshal(top); err == nil {
									req = withMCPArguments(call, out)
								}
							}
						}
					}
				}
			}
		}
		return next(ctx, method, req)
	}
}

// mcpArgumentsAsFloat64 re-encodes a tool call's arguments with every number
// read as a float64, as Render's server reads them: mcp-go decodes
// params.arguments into a map[string]any. So 1.0 and 1e2 are the integers 1
// and 100, and an integer past 2^53 is the float64 nearest it. go-sdk v1.8.0
// read them so too, before validating the input schema; v1.9.0 keeps each
// literal, which refused {"limit":1.0} for an integer argument (w37/047).
// Arguments whose numbers all read back as written, and arguments that are
// not one JSON object, are left as sent.
func mcpArgumentsAsFloat64(args json.RawMessage) (json.RawMessage, bool) {
	dec := json.NewDecoder(bytes.NewReader(args))
	dec.UseNumber()
	var literal any
	if dec.Decode(&literal) != nil {
		return args, false
	}
	if _, ok := literal.(map[string]any); !ok || !float64RewritesANumber(literal) {
		return args, false
	}
	// A number past float64's range, or bytes after the object, stay as sent
	// for the SDK to refuse.
	var floats any
	if json.Unmarshal(args, &floats) != nil {
		return args, false
	}
	out, _ := json.Marshal(floats) // re-encoding decoded JSON values cannot fail
	return out, true
}

// float64RewritesANumber reports whether some number in v, decoded with
// UseNumber, is written otherwise once read as a float64.
func float64RewritesANumber(v any) bool {
	switch v := v.(type) {
	case json.Number:
		f, err := v.Float64()
		if err != nil {
			return true
		}
		written, _ := json.Marshal(f) // f is finite: Float64 refused ±Inf
		return string(written) != v.String()
	case map[string]any:
		for _, e := range v {
			if float64RewritesANumber(e) {
				return true
			}
		}
	case []any:
		for _, e := range v {
			if float64RewritesANumber(e) {
				return true
			}
		}
	}
	return false
}

// mcpArgumentRefusal rewrites the SDK's input schema refusal ("validating
// \"arguments\": …") and post-schema JSON unmarshal errors ("json: …"). A tool
// that shares Render's name answers Render's own sentence where Render has one
// (renderArgumentRefusal, w5/208). A bex-only tool names what its schema takes
// for an undeclared argument or an off-enum value, as a shared tool does for an
// argument only bex takes (bexArgumentRefusal, w34-routine/561,
// w34-routine/587). Any other refusal drops the argument value, adjacent
// payload bytes, unknown property names, and Go struct/type names the SDK
// echoes, the MCP side of redactInvalidValue: the value may be a write-only
// secret (an agent environment's modelApiKey) put in the wrong field.
// dashboardURL is BEX_DASHBOARD_URL, which a sentence naming Render's
// dashboard names instead. A call the workspace gate let through with only the
// arguments Render reads before the workspace (mcputil.Refusal) answers that
// refusal where Render's handler would read past the SDK's (w37/m971).
func mcpArgumentRefusal(dashboardURL string) mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		registry := &mcpToolRegistry{list: next}
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			result, err := next(ctx, method, req)
			res, ok := result.(*mcp.CallToolResult)
			if !ok || res == nil || !res.IsError {
				return result, err
			}
			call, ok := req.(*mcp.CallToolRequest)
			if !ok || call.Params == nil {
				call = &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{}} // names no tool: redact only
			}
			for _, c := range res.Content {
				if text, ok := c.(*mcp.TextContent); ok {
					if sentence, ok := renderArgumentRefusal(call.Params.Name, call.Params.Arguments, text.Text, dashboardURL, mcputil.Refusal(ctx)); ok {
						text.Text = sentence
					} else if sentence, ok := bexArgumentRefusal(ctx, registry, call, text.Text); ok {
						text.Text = sentence
					} else {
						text.Text = redactArgumentValue(text.Text)
					}
				}
			}
			return result, err
		}
	}
}

// argumentValueKeyword matches the first jsonschema keyword whose message
// prints the instance; argumentTypeTail keeps a type refusal's expectation;
// argumentAdditionalPropsPat strips caller-supplied unknown property names;
// safeArgumentFieldName matches a plain JSON field name extracted from a Go
// json.UnmarshalTypeError.
var (
	argumentValueKeyword       = regexp.MustCompile(`(?s)\b(type|enum|const|multipleOf|minimum|maximum|exclusiveMinimum|exclusiveMaximum|minLength|maxLength|pattern|contains): .*$`)
	argumentTypeTail           = regexp.MustCompile(`(?s) (has type "[^"]*", want [^\n]*)$`)
	argumentAdditionalPropsPat = regexp.MustCompile(`(?s)unexpected additional properties \[.*\]`)
	safeArgumentFieldName      = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]*$`)
)

// redactArgumentValue rewrites an SDK argument-validation or JSON-unmarshal
// message so it never echoes caller values, adjacent JSON payload bytes,
// unknown property names, or internal Go package/struct/type names; any
// other text is returned as is.
func redactArgumentValue(text string) string {
	if rest, ok := strings.CutPrefix(text, `validating "arguments": unmarshaling arguments: `); ok {
		return redactJSONUnmarshalError(rest)
	}
	if rest, ok := strings.CutPrefix(text, `unmarshaling "arguments": `); ok {
		return redactJSONUnmarshalError(rest)
	}
	if strings.HasPrefix(text, "json: ") {
		return redactJSONUnmarshalError(text)
	}
	if !strings.HasPrefix(text, `validating "arguments": `) {
		return text
	}
	text = argumentAdditionalPropsPat.ReplaceAllString(text, "unexpected additional properties")
	return argumentValueKeyword.ReplaceAllStringFunc(text, func(tail string) string {
		keyword, _, _ := strings.Cut(tail, ":")
		if m := argumentTypeTail.FindStringSubmatch(tail); keyword == "type" && m != nil {
			return "type: the value " + m[1]
		}
		return keyword + ": the value is not allowed"
	})
}

// redactJSONUnmarshalError rewrites a Go/SDK JSON decode error (such as
// "json: cannot unmarshal <raw> into Go struct field <pkg.Struct.field> of
// type <T>") into a value-free, type-free message keeping at most the leaf
// JSON field name.
func redactJSONUnmarshalError(text string) string {
	if field := jsonUnmarshalFieldName(text); field != "" {
		return fmt.Sprintf("invalid argument %q: invalid value", field)
	}
	return "invalid arguments"
}

func jsonUnmarshalFieldName(text string) string {
	if !strings.HasPrefix(text, "json: cannot unmarshal ") {
		return ""
	}
	const fieldMarker = " into Go struct field "
	const typeMarker = " of type "
	idx := strings.LastIndex(text, fieldMarker)
	if idx < 0 {
		return ""
	}
	rest := text[idx+len(fieldMarker):]
	typeIdx := strings.LastIndex(rest, typeMarker)
	if typeIdx <= 0 {
		return ""
	}
	structField := rest[:typeIdx]
	goType := rest[typeIdx+len(typeMarker):]
	// Reject caller-spoofed substrings, quotes/whitespace, and map paths
	// (segmentio/encoding/json appends caller-supplied map keys into Field
	// alongside "map[" in Struct).
	if strings.ContainsAny(structField, " \t\n\r\"'") ||
		strings.Contains(structField, "map[") ||
		strings.ContainsAny(goType, "\"\n\r") ||
		strings.Contains(goType, " into Go ") {
		return ""
	}
	parts := strings.Split(structField, ".")
	for len(parts) > 2 && isASCIIDigits(parts[len(parts)-1]) {
		parts = parts[:len(parts)-1]
	}
	if len(parts) < 2 {
		return ""
	}
	field := parts[len(parts)-1]
	if !safeArgumentFieldName.MatchString(field) {
		return ""
	}
	return field
}

func isASCIIDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// MCPToolsetServer returns the narrow MCP server for a named toolset, or nil
// for an unknown name.
func (s *Server) MCPToolsetServer(name string) *mcp.Server {
	tools, ok := mcpToolsets[name]
	if !ok {
		return nil
	}
	s.toolsetMu.Lock()
	defer s.toolsetMu.Unlock()
	if srv, ok := s.toolsetServers[name]; ok {
		return srv
	}
	if s.toolsetServers == nil {
		s.toolsetServers = map[string]*mcp.Server{}
	}
	srv := s.buildMCPServerFor(tools)
	s.toolsetServers[name] = srv
	return srv
}

func (s *Server) mcpToolsetHTTPHandler(name string) http.Handler {
	return mcpStreamableHandler(func() *mcp.Server { return s.MCPToolsetServer(name) }, s.mcpEndpoint("/mcp/"+name))
}

// mcpEndpoint is the MCP mount at path. Every mount shares the server's
// listening-stream leases, so one caller's streams count against one cap on
// all of them.
func (s *Server) mcpEndpoint(path string) mcpEndpoint {
	return mcpEndpoint{path: path, metrics: s.OriginMetrics, goingAway: s.MCPGoingAway, listens: &s.mcpListens, listenCaps: s.MCPListenCaps, listenStore: s.StreamLeaseStore, workspaceOf: s.callerWorkspace}
}

// callerWorkspace is the caller's own workspace, "" for a caller with none.
func (s *Server) callerWorkspace(ctx context.Context) string {
	base := s.scopeBase()
	id, ok := core.IdentityFrom(ctx)
	if base == nil || base.Workspace == nil || !ok {
		return ""
	}
	workspace, _ := base.Workspace.Tenant(ctx, id)
	return workspace
}

// mcpHTTPHandler serves the MCP streamable-HTTP transport (mounted at /mcp behind
// the same auth gate as REST/GraphQL).
func (s *Server) mcpHTTPHandler() http.Handler {
	return mcpStreamableHandler(s.MCPServer, s.mcpEndpoint("/mcp"))
}

// Blueprint validation owns a manifest limit and a JSON/multipart envelope
// allowance. Enforce its named refusal before OpenAPI reads the body, even
// when the configurable global limit is lower, higher, or disabled. Routes
// that write secret-file contents get environmentBodyLimit instead.
func restBodyLimit(global int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		narrow := withBodyLimit(global)(next)
		environment := withBodyLimit(environmentBodyLimit(global))(next)
		blueprint := withBodyLimitMessage(apps.MaxBlueprintValidationBodyBytes, apps.ErrBlueprintTooLarge.Error())(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost && r.URL.Path == apps.BlueprintValidationPath {
				blueprint.ServeHTTP(w, r)
				return
			}
			// The attachment upload streams and bounds its own body (ADR095 D2).
			if r.Method == http.MethodPost && r.URL.Path == agentsessions.AttachmentUploadPath {
				next.ServeHTTP(w, r)
				return
			}
			if writesSecretFiles(r) {
				environment.ServeHTTP(w, r)
				return
			}
			narrow.ServeHTTP(w, r)
		})
	}
}

// environmentBodyLimit is the body cap where a request carries secret-file
// contents (w4/m363): the global cap, raised to secrets.MaxEnvironmentBodyBytes
// so a Render-valid environment write fits even when JSON escaping doubles
// every byte. A disabled global cap stays disabled.
func environmentBodyLimit(global int64) int64 {
	if global <= 0 {
		return global
	}
	return max(global, secrets.MaxEnvironmentBodyBytes)
}

// graphqlBodyLimit is how much of a body serveGraphQL reads: the environment
// cap its route takes, since the dashboard saves secret files through it
// (w36/005), and that cap's own size when the global cap is disabled, so the
// read stays bounded.
func graphqlBodyLimit(global int64) int64 {
	if limit := environmentBodyLimit(global); limit > 0 {
		return limit
	}
	return secrets.MaxEnvironmentBodyBytes
}

// writesSecretFiles reports whether a REST request is one of the environment
// writes whose body is secret-file contents: a service's or build source's
// secret-files PUTs, a service's or group's batch environment PATCH, a group's
// secret-file PUT and its contents PATCH, and the creates that seed secret
// files: a service, a group and a build source (w4/657).
func writesSecretFiles(r *http.Request) bool {
	path := r.URL.Path
	switch r.Method {
	case http.MethodPost:
		return path == "/v1/services" || path == "/v1/env-groups" || path == "/v1/build-sources"
	case http.MethodPut:
		return strings.Contains(path, "/secret-files")
	case http.MethodPatch:
		return strings.HasSuffix(path, "/environment") ||
			(strings.HasPrefix(path, "/v1/env-groups/") && strings.HasSuffix(path, "/contents"))
	}
	return false
}

// memberMutator drops members.MemberView: the Render member routes answer
// workspaces' teamMember shape.
type memberMutator struct{ svc *members.Service }

func (m memberMutator) ChangeRole(ctx context.Context, workspaceID, subject, role string) error {
	_, err := m.svc.ChangeRole(ctx, workspaceID, subject, role)
	return err
}

func (m memberMutator) Remove(ctx context.Context, workspaceID, subject string) error {
	return m.svc.Remove(ctx, workspaceID, subject)
}

// userIDLookup is the store's non-minting user-id read when it has one
// (*store.PGStore), else nil (w5/m277).
func userIDLookup(st any) core.UserIDLookup {
	if lookup, ok := st.(core.UserIDLookup); ok {
		return lookup
	}
	return nil
}

// withRESTGates is the order REST judges a request in once it is authenticated:
// the scope and key-permission gate, then the text guard on the query, then the
// strict body decode and its text guard. A caller refused for what it may not do
// is told so whatever its strings hold, as GraphQL's and MCP's are (w2/112).
func (s *Server) withRESTGates(mux *http.ServeMux, next http.Handler) http.Handler {
	return s.withScopeClassREST(mux, withValidQueryText(withRESTJSONBody(next)))
}
