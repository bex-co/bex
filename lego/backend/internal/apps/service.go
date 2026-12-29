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

// Package apps is the App-lifecycle feature: the list/get read side and the
// restart/suspend/resume write side, projected as Render's "service" shape. The
// Service holds the business logic once; the rest/graphql/mcp files are thin
// registration fragments over it, so the three surfaces cannot drift.
package apps

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"maps"
	"math/rand/v2"
	"net"
	"net/url"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/robfig/cron/v3"
	"golang.org/x/net/http/httpguts"
	corev1 "k8s.io/api/core/v1"
	apiequality "k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/pricing"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/rollout"
	"github.com/bex-co/bex/lego/backend/internal/shellticket"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/types/datacenters"
	"github.com/bex-co/bex/lego/types/netutil"
	"github.com/bex-co/bex/lego/types/routepattern"
	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// ResumeDeployFunc opens the deploy the already-authorized, suspended App a,
// named name, resumes through (trigger service_resumed, w5/m773) and returns
// its id with opened true. resume is the resume's own App change, which rides
// the deploy's release write; the App stays suspended until that deploy is
// live. An id with opened false is a resume deploy already in flight, and ""
// with opened false means it wrote nothing: the caller resumes a at once.
type ResumeDeployFunc func(ctx context.Context, name string, a *appv1alpha1.App, resume func(*appv1alpha1.App)) (deployID string, opened bool, err error)

// Service turns user intent (restart / suspend / resume) into App CR spec
// patches, and reads Apps as the Render service shape. It is a thin policy layer
// — the operator does the mechanism.
type Service struct {
	*core.Base
	// ManagedOIDC reports that this bex-api runs the Managed OIDC issuer: a
	// new App of a Pro-or-higher workspace is born with LabelManagedOIDC, so
	// its first release already mounts the tokens its trigger variables
	// (AWS_ROLE_ARN, GCP_WORKLOAD_IDENTITY_PROVIDER, ANTHROPIC_FEDERATION_RULE_ID,
	// OPENAI_IDENTITY_PROVIDER_ID, MONGODB_ATLAS_OIDC_AUDIENCE)
	// ask for (store.ManagedOIDCLabel; the projector keeps the label in step with the
	// plan afterwards).
	ManagedOIDC bool
	// ImageCompatibilityWorkspaces gives new Docker/image services in these
	// workspaces ("*" for every workspace) the render-v1 container policy,
	// Render's measured capability set (ADR089 § Privilege slice decisions,
	// w6/m149). Persisted policies survive removal from the set; it never
	// changes an existing service's privileges.
	ImageCompatibilityWorkspaces map[string]bool
	// PrivateImagePortsDisabled turns off image-derived ports as the creation
	// default for new Git-built Docker private services (BEX_PRIVATE_IMAGE_PORTS
	// =off, the w6/m148 rollback switch). Existing rows keep their port mode.
	PrivateImagePortsDisabled bool
	// OutboundIPSet is the published egress set (BEX_OUTBOUND_IPS, ADR125
	// D2) as /32 prefixes: when set, every service's outbound IPs answer it
	// instead of the tenant nodes' addresses.
	OutboundIPSet []string
	// DomainTraffic checks whether a custom domain's traffic DNS points at the
	// service before any custom host enters App.spec and becomes routable
	// (ADR005: the traffic record is the verification). nil uses the system
	// resolver; tests inject a deterministic checker.
	DomainTraffic DomainTrafficChecker
	// EdgeIPv4 is BEX_EDGE_IPV4, the committed edge address an apex domain's
	// A-record fallback names (ADR005, w4/740), as Render names its load
	// balancer IP. Empty shows no A-record fallback.
	EdgeIPv4 string
	// ProxiedHosts detects custom domains that resolve into Cloudflare's edge,
	// where an inbound IP allowlist sees Cloudflare instead of the client
	// (w1/m171). nil detects nothing, so the warning field stays empty.
	ProxiedHosts *core.ProxiedHostDetector
	// DiskSnapshots lists the objects the operator's nightly snapshot Job
	// writes, and SnapshotSecret signs the 24-hour keys a listing hands out and
	// a restore hands back (docs/ADR082-persistent-disks.md D5). Either unset ⇒
	// the two snapshot verbs report unavailable; disks themselves still work.
	DiskSnapshots  DiskSnapshotLister
	SnapshotSecret []byte
	// Owners and Metadata are the shared Render resource-metadata dependencies.
	// The neutral AppView stays independent of nested REST owner wire shapes.
	Owners   resourcemeta.OwnerResolver
	Metadata resourcemeta.Config
	// BaseDomain is the PSL-safe platform wildcard domain (BEX_BASE_DOMAIN)
	// — the same value the operator computes app URLs from. The custom-domain DNS
	// instructions need it to name the CNAME/ALIAS target `<app>.<BaseDomain>` the
	// tenant points their record at. Empty falls back to deriving the platform host
	// from the App's status URLs (docs/ADR005-custom-domain.md).
	BaseDomain string
	// DashboardHost is the bare hostname of BEX_DASHBOARD_URL (e.g.
	// "dashboard.bex.co"), reserved so no tenant can claim the control-plane
	// dashboard host as a custom domain (w7/m6). Empty => not reserved (the
	// base-domain guard still covers the `*.<BaseDomain>` platform namespace).
	DashboardHost string
	// PlatformHosts are the platform's other public hosts (the API and SSH
	// gateway, from their configured public URLs). Together with DashboardHost
	// they are reserved, and by default so is everything under their
	// registrable apex (bex.co): no tenant may claim api.bex.co as a custom
	// domain (w4/190, reservedZones).
	PlatformHosts []string
	// ReservedDomains, from BEX_RESERVED_DOMAINS, replaces the default zones
	// reserved around the platform hosts (reservedZones).
	ReservedDomains []string
	// SandboxPortsDomain is the domain public sandbox URLs are served under
	// (BEX_SANDBOX_PORTS_DOMAIN; empty where no sandbox URL is served). No
	// custom domain may sit at or under it, whatever ReservedDomains says
	// (reservedHost).
	SandboxPortsDomain string
	// ACMEDelegationZone, from BEX_ACME_DELEGATION_ZONE, is where a wildcard
	// custom domain's `_acme-challenge` CNAME points (challengeTarget). Empty
	// refuses wildcards: no certificate could be issued for one.
	ACMEDelegationZone string
	// MaxCustomDomainsPerService and MaxCustomDomainsPerWorkspace cap
	// custom-domain cardinality (codex-security round 18;
	// BEX_MAX_CUSTOM_DOMAINS_PER_SERVICE / BEX_MAX_CUSTOM_DOMAINS_PER_WORKSPACE,
	// defaults 100/500; 0 disables). Every verified host fans out into an
	// Ingress rule, a cert-manager TLS entry, and activator/static-server
	// host-cache entries, so unbounded churn would exhaust shared
	// certificate/routing/control-plane resources. A claim beyond either cap is
	// refused with the coded CUSTOM_DOMAIN_LIMIT (409), identical across
	// REST/GraphQL/MCP; a create/blueprint host set over the per-service cap is
	// a 400 (the CRD schema's MaxItems is the admission backstop). The
	// per-workspace count needs the control-plane store; storeless mode keeps
	// only the per-service cap.
	MaxCustomDomainsPerService   int
	MaxCustomDomainsPerWorkspace int
	// CustomDomainMeter (BEX_STRIPE_CUSTOM_DOMAIN_METER=1) says custom domains
	// past a plan's included count are charged. Only then does an add past
	// the allowance ask for a payment method (requireCustomDomainPayment).
	CustomDomainMeter bool
	// SSHHost is the public SSH gateway hostname (BEX_SSH_HOST). When set,
	// eligible paid, long-running services advertise Render-compatible
	// serviceDetails.sshAddress values. Authorization and runtime readiness are
	// still checked by the gateway for every connection.
	SSHHost string
	// ShellTicketSecret and ShellWSURL wire the Browser Web Shell
	// (docs/ADR035-ssh.md § Browser Web Shell). Secret is the HMAC key
	// (BEX_SHELL_TICKET_SECRET) shared only with the isolated gateway;
	// ShellWSURL (BEX_SHELL_WS_URL) is the browser-reachable gateway WebSocket
	// origin handed to the terminal. Either empty => CreateShellSession returns
	// ErrShellUnavailable (503) and native `ssh` is unaffected. bex-api mints the
	// ticket but never gains pods/exec.
	ShellTicketSecret []byte
	ShellWSURL        string
	// StartCronShell starts the temporary instance a cron job's Shell opens
	// (jobs.Service.StartCronShell, w6/m1001) for a cron job the caller is
	// authorized to shell into, and answers its shl-… id. nil => a cron job's
	// Shell is refused as unavailable.
	StartCronShell func(ctx context.Context, a *appv1alpha1.App) (shellID string, err error)
	// Store is the Postgres source of truth for store-managed Apps (those carrying
	// both the managed-by and app-id labels). Suspend/Resume write the row first — the row owns
	// spec.suspended, and the projection loop reverts CR patches it didn't
	// originate — then patch the CR as the fast-converge path. Nil (tests, DB-less
	// mode) falls back to CR-only patches, safe only for hand-applied Apps.
	Store IntentStore
	// Placements reads committed membership; nil retains CR-only reads.
	Placements PlacementReader
	// FreeInstanceSeconds reads a workspace's Free service run-seconds in
	// [monthStart, now), the meter the Free instance-hours sweeper reads
	// (store.PGStore.FreeInstanceSecondsOf), and FreeInstanceHours is the
	// monthly budget (BEX_FREE_INSTANCE_HOURS; non-positive means 750). A
	// write that starts a Free web service is refused once the budget is
	// spent (requireFreeHoursLeft, w4/m725). nil (store off) refuses none.
	FreeInstanceSeconds func(ctx context.Context, workspaceID string, monthStart, now time.Time) (int64, error)
	FreeInstanceHours   float64
	// EgressBytesForWorkspace reads one workspace's month-to-date egress
	// bytes and whether it can pay for more, the meter the
	// included-bandwidth sweeper reads for that workspace
	// (store.PGStore.EgressBytesForWorkspace). requireBandwidthAvailable
	// reads it when a service carries no current-month bandwidth hold, so a
	// manual resume refuses a workspace that already spent this month's
	// included bandwidth before the sweeper's next pass stamps (or
	// restamps) the hold, as Resume reads the Free instance-hours meter
	// (w5/m929). The zero MonthUsage (no row) reads as allowance left on
	// that path. nil (store off) reads as allowance left, as before.
	EgressBytesForWorkspace func(ctx context.Context, workspaceID string, monthStart, now time.Time) (store.MonthUsage, error)
	// BandwidthSweeperWired says the included-bandwidth sweeper runs (Stripe
	// billing and the payment gate present, its own wiring conditions): a
	// service born into a spent month is born suspended with the sweeper's
	// hold (stampBandwidthHoldAtBirth). Unwired, nothing lifts that hold, so
	// no newborn takes it — the sweeper suspends no existing service either.
	BandwidthSweeperWired bool
	// BuildSecondsForWorkspace reads one workspace's month-to-date build
	// seconds and whether it can buy more, the meter the build-minutes
	// sweeper reads (store.PGStore.BuildSecondsForWorkspace). A create whose
	// workspace no living sibling marks stopped reads it, so a service born
	// into a stopped month — its only sibling deleted, or the crossing
	// after the sweeper's last pass — carries the stop from birth instead
	// of getting the first build the stop exists to refuse
	// (stoppedBuildMinutesMonth). The zero MonthUsage (no row) reads as
	// minutes left. nil (store off) stamps from siblings only, as before.
	BuildSecondsForWorkspace func(ctx context.Context, workspaceID string, monthStart, now time.Time) (store.MonthUsage, error)
	// EventFacts persists closed, non-secret service activity that cannot be
	// represented by an ordinary authorization audit row. nil in store-less mode.
	EventFacts store.EventFactWriter
	// CronRunHistory reads a cron job's finished runs from their durable facts,
	// past the ten App.status.runs keeps (w3/m366). nil in store-less mode,
	// where run reads see the status window only.
	CronRunHistory store.CronRunHistory
	// CronRunActors records who triggered and who canceled each cron run
	// (w4/631), and ActorEmails names them: a run reads triggeredBy/canceledBy
	// as the person's email. Either nil (store-less mode, no Kratos) and runs
	// name no one.
	CronRunActors store.CronRunActors
	ActorEmails   EmailLookup
	// GitHub, when set (the GitHub App + control-plane store are wired), mints a
	// fresh installation token and writes the <app>-clone Secret on every deploy
	// trigger whose repo belongs to the workspace's connection, so private repos
	// clone (docs/ADR026-github-integration.md). nil => public-clone only, unchanged.
	GitHub CloneTokenSource
	// ManualWebhookDisabled mirrors the webhook handler refusing the shared
	// BEX_WEBHOOK_SECRET (multitenant installs). The service read then reports
	// pushDeliveryMethod "unavailable" instead of "manual_webhook" for repos the
	// GitHub App does not cover (w4/483).
	ManualWebhookDisabled bool
	// Commits resolves a repo-backed deploy's triggering ref to the exact
	// commit it points at (w9/001) — github.Service's DeployCommitSource, the
	// same seam deploys.Service.Commits wires. nil => the deploy rows this
	// package opens carry no commit metadata.
	Commits CommitResolver
	// Ancestry relates two commits of a repository, so a checksPass commit
	// behind its branch tip still deploys once its checks pass (w2/m1205),
	// the same github seam as Commits.
	Ancestry CommitAncestry
	// CommitList lists a branch's newest commits for Render's Deploy a
	// specific commit picker (w2/m861), the same github seam as Commits. nil
	// => RepoCommits answers core.ErrRepoCommitsUnlistable.
	CommitList CommitLister
	// Checks reads a commit's GitHub check runs for autoDeployTrigger
	// checksPass (w1/m181). nil => checksPass is refused and never deploys.
	Checks ChecksSource
	// RegistryCreds, when set (registrycreds.Service is wired), materializes a
	// dockerconfigjson pull Secret for an App that selects a workspace-stored
	// credential (w2/m14). nil =>
	// registry credentials are off, unchanged (no external pull secret is
	// ever set).
	RegistryCreds PullSecretSource
	// Kick, when set (the reconciler is wired), schedules an immediate projection
	// pass after a store-managed create/redeploy so intent reaches the cluster in
	// milliseconds instead of on the next resync period. nil => no nudge (store off
	// or tests).
	Kick func()
	// RestartDeploy, when set (the composition root wires deploys.Service.Restart),
	// is what REST POST .../restart and MCP restart_service run: a deploy pinned
	// to the live deploy's commit, the same verb as GraphQL restartServer, so no
	// restart surface picks up the branch head (w1/m148). nil (tests, store off)
	// => Restart answers ErrDeploysUnavailable.
	RestartDeploy func(ctx context.Context, name string) error
	// ResumeDeploy, when set (the composition root wires
	// deploys.Service.ResumeDeploy), resumes a service through a new deploy, as
	// Render's resume does (w3/m643, w5/m773). nil (tests, store off) =>
	// Resume opens no deploy.
	ResumeDeploy ResumeDeployFunc
	// NewServiceBuild, when set (the composition root wires
	// deploys.Service.NewServiceBuild), is the build a new service linked to a
	// build source that has built deploys first: the link selecting it, and the
	// build id and commit the first deploy records, as every later deploy of
	// the service does (w34-routine/639). nil (tests, store off) => the first
	// deploy ships the build the plan selected and names none.
	NewServiceBuild func(ctx context.Context, a *appv1alpha1.App) (*appv1alpha1.BuildSourceLink, store.CommitInfo, error)
	// TriggerSourceDeploy starts one deploy after a dashboard Update Source save
	// (w4/m593). Wired in the composition root to deploys.Service.TriggerManual
	// when the deploy store is active; returns the opened deploy's id, and
	// whether it waits for the deploy in progress. nil (tests, store off) skips
	// the deploy.
	TriggerSourceDeploy func(ctx context.Context, name string) (id string, waits bool, err error)
	// DeferNewCommit, when set (the composition root wires
	// deploys.Service.DeferNewCommit), opens a git push's deploy as a queued
	// deploy behind one the operator has not adopted yet, as a deploy trigger
	// waits (w8/387, w8/390); true means it waits and the App is left alone.
	// nil (tests, store off) => the push writes through.
	DeferNewCommit func(ctx context.Context, a *appv1alpha1.App, commit store.CommitInfo) (bool, error)
	// ServiceDeployRate is Render's deploy row, ten a minute per service,
	// keyed by canonical service id. The composition root wires the same
	// limiter deploys.Service spends (its ServiceDeployRate) and the deploy
	// hook spends, so REST, MCP and the hook share one budget however the
	// caller spells the service. Nil (tests, rate limiting off) settles
	// nothing.
	ServiceDeployRate *core.KeyedRateLimiter[string]
	// Blueprints, when set (the control-plane store is wired), persists blueprint
	// rows (w2/m15): auto-upserted on every repo-backed deploy, and queried by the
	// list/sync verbs. nil => list/sync return ErrBlueprintsUnavailable; validate
	// is always available (stateless).
	Blueprints BlueprintStore
	// StreamLeaseStore, when set (control-plane Postgres), holds the caps of
	// the dashboard's Blueprint update streams across every replica; nil keeps
	// them per replica.
	StreamLeaseStore core.StreamLeaseStore
	// BlueprintStreamCaps are the caps of those streams (zero:
	// DefaultBlueprintStreamCaps).
	BlueprintStreamCaps core.StreamCaps
	// GoingAway, once closed, ends every Blueprint update stream, so its page
	// opens it again on another replica (logs.Service.GoingAway). nil never
	// fires.
	GoingAway <-chan struct{}
	// GitFetcher, when set (the GitHub App is wired), fetches the render.yaml manifest
	// from a Git repository so CreateBlueprint and SyncBlueprint can pull the
	// latest file without a local clone (w2/m62 — Git-connected Blueprints). nil
	// => create and sync fall back to the supplied/stored manifest.
	GitFetcher BlueprintFetcher
	// BlueprintGroups resolves/creates Render Blueprint projects and
	// environments by name for projects[].environments[] manifests.
	BlueprintGroups BlueprintGroupingStore
	// EnvironmentProtection resolves an environment's protectedStatus for
	// datastore access-control checks on member-authenticated Blueprint
	// deploys (w31/220). Falls back to Store when it implements
	// core.EnvironmentProtectionStore.
	EnvironmentProtection core.EnvironmentProtectionStore
	// BlueprintGroupsTx, when set (*store.PGStore), makes the grouping apply
	// atomic: every grouping row from one sync commits together or rolls back
	// together (w8/m20 t001). nil (test fakes) applies non-transactionally.
	BlueprintGroupsTx BlueprintGroupingTxRunner
	// MaxGroupings caps a workspace's durable project and environment counts
	// at Blueprint-apply time (BEX_MAX_BLUEPRINT_GROUPINGS, default 1000) — an
	// abuse bound, not a plan tier (w1/049 #5). 0 disables.
	MaxGroupings int
	// GroupingReclaim, when set (*store.PGStore), lets DisconnectBlueprint
	// sweep the empty grouping rows the blueprint minted (w8/m20 t004).
	GroupingReclaim GroupingReclaimer
	// SecretsEraser, when set, purges the app's OpenBao env-var and secret-file
	// paths on delete. nil => OpenBao paths are not purged on service delete
	// (they are purged on workspace delete via WorkspacePurger). Satisfied
	// structurally by *secrets.WorkspacePurger so apps never imports secrets.
	SecretsEraser AppSecretsEraser
	// EnvGroupLinks, when set, removes a deleted service from every env group
	// its spec mounts (w5/m120).
	EnvGroupLinks AppEnvGroupUnlinker
	// LogStreamOverrides removes a deleted service's log stream override
	// (w22/081). nil removes none.
	LogStreamOverrides core.LogStreamOverrideRemover
	// EnvGroups, when set (OpenBao is wired), materializes a render.yaml's
	// envVarGroups: and links them to services via fromGroup (w1/m35), riding the
	// env-groups feature through a narrow seam. nil => a manifest using
	// envVarGroups/fromGroup is rejected before any write (env groups unavailable),
	// never silently dropped.
	EnvGroups EnvGroupApplier
	// EnvGroupPlacements reads the acting workspace's env groups by name, each
	// mapped to its environment ("" for workspace scope), for the Blueprint
	// protected-placement check (w3/m281). The composition root wires
	// envgroups.GroupPlacements; nil counts every declared group as moving,
	// failing closed.
	EnvGroupPlacements func(ctx context.Context) (map[string]string, error)
	// EnvGroupProtectedLink is the protected environment of a service that the
	// env group groupID links, "" when none is in one, for the Blueprint reach
	// check (requireStackReach). The composition root wires
	// envgroups.GroupProtectedLink; nil has no protected environments.
	EnvGroupProtectedLink func(ctx context.Context, groupID string) (string, error)
	// EnvGroupWritesOwed reports whether EnvGroups.ApplyEnvGroup would write
	// any variable of the existing group it names, from the apply's own diff
	// and without returning values, so a current-state plan of an unchanged
	// group reads no change (w8/376). core.ErrForbidden means the caller may
	// not read the group's values. The composition root wires
	// envgroups.GroupWritesOwed; nil plans every existing group's variables
	// as changed, failing closed.
	EnvGroupWritesOwed func(ctx context.Context, name string, literals map[string]string, generates []string) (bool, error)
	// EnvGroupRollTargets names, by public id, the linked services the roll
	// EnvGroups.ApplyEnvGroup returns for the existing group it names would
	// deploy, writing nothing, so a plan that writes the group's variables
	// names each redeploy (w7/115). The composition root wires
	// envgroups.GroupRollTargets; nil names none.
	EnvGroupRollTargets func(ctx context.Context, name string) ([]string, error)
	// EnvGroupCreatesFit reports how many of creates new groups fit under
	// the workspace's group limit, and the refusal the first past it gets,
	// so a plan refuses a file whose groups fit one at a time but not
	// together before the sync's first write (w22/m1210). The composition
	// root wires envgroups.GroupCreatesFit; nil leaves the limit to the apply.
	EnvGroupCreatesFit func(ctx context.Context, creates int) (int, error)
	// EnvGroupRename renames the env group groupID, for a Blueprint sync that
	// gives a group it applied its declared name back after a rename outside
	// the file (w8/382). The composition root wires envgroups.GroupRename;
	// nil refuses such a sync rather than mint a second group.
	EnvGroupRename func(ctx context.Context, groupID, name string) error
	// EnvSeeder, when set (OpenBao is wired), seeds a render.yaml's sync:false and
	// generateValue vars into the mutable env-vars store SEED-ONCE (w1/m35), so a
	// later dashboard edit wins and a re-sync never overwrites/re-mints. nil => a
	// manifest using those forms is rejected before any write.
	EnvSeeder EnvSeeder
	// EnvCopier, when set (OpenBao is wired), writes a fromService.envVarKey
	// copy of a sibling's generateValue into the consumer's env store once the
	// apply has minted it (w1/m175). nil => such a manifest is rejected before
	// any write.
	EnvCopier EnvCopier
	// EnvStoreHeld reports which of a service's declared Blueprint literals its
	// env store already holds with the same value, and its effective key names,
	// so the plan and the sync leave out what the service already runs with
	// (dropStoreHeldEnv, w8-routine/439). core.ErrForbidden means the caller may
	// not read the service's values. The composition root wires
	// secrets.BlueprintEnvHeld; nil compares spec.Env alone, as before.
	EnvStoreHeld func(ctx context.Context, service string, literals map[string]string) (matches, names map[string]bool, err error)
	// EnvSeedsFit reports whether an existing service's sync:false and
	// generateValue variables fit its variable limits once merged with the
	// variables it holds, with the seed's own refusal when not, so a plan
	// refuses them before the sync's first write (w22/m1210).
	// core.ErrForbidden means the caller may not read the service's values.
	// The composition root wires secrets.BlueprintSeedsFit; nil leaves the
	// limits to the apply.
	EnvSeedsFit func(ctx context.Context, service string, literals map[string]string, generates []string) error
	// EnvNames lists a service's mutable-store env var NAMES for Blueprint
	// generation (w8/m22) — never values. nil ⇒ those vars are omitted from
	// generated manifests.
	EnvNames EnvNameSource
	// EnvironmentKeys checks the service's Environment page access without
	// loading values or reconstructing a stored plan from today's variables.
	EnvironmentKeys func(ctx context.Context, service string) error
	// EnvGroupExport lists selected env groups' names + env key names for
	// Blueprint generation (w4/040) — never values. nil ⇒ env-group selection
	// and fromGroup linkage are omitted from generated manifests.
	EnvGroupExport EnvGroupExportSource
	// CreateSecrets, when set (OpenBao is wired), persists and materializes what
	// a service is born with: the official CLI's create-time secretFiles payload
	// and the create request's literal env vars (w6/m45). nil makes a create
	// carrying secretFiles fail before the App is written rather than silently
	// discarding it, and leaves literal env vars on spec.Env exactly as before.
	CreateSecrets CreateSecretsSeeder
	// Environments is the shared create-time assignment resolver. It owns the
	// unknown-versus-foreign classification and project lookup for all resource
	// kinds, so service/Postgres/Key Value creates cannot drift.
	Environments core.EnvironmentResolver
	// EnvironmentWorkspace resolves an environment id to its workspace under
	// can_view, so GET /v1/services?environmentId= without ownerId lists the
	// environment's own workspace (w4/500). nil keeps the default-workspace list.
	EnvironmentWorkspace func(ctx context.Context, environmentID string) (string, error)
	// ExitGuards authorizes a Blueprint regroup that takes a service or
	// datastore out of an environment: a protected one needs a fresh
	// can_manage (w4/m232). Nil (environments unwired) has nothing to protect.
	ExitGuards core.ExitGuardLoader
	// pushDelivery memoizes the per-repo GitHub-grant answer behind
	// AppView.PushDeliveryMethod (w6/m99) so projecting a whole workspace's
	// services doesn't cost a GitHub round-trip per service. Unexported and
	// built on first use (pushDeliveryCache): it is a read-path cache, never
	// configuration, so no Service literal has to construct it.
	pushDelivery *pushDeliveryState
}

// withClient is s with every Kubernetes read and write routed through cl —
// how ApplyServicePatch runs its setters against a rollout.Stage. The copy
// shares s's caches and dependencies; only the client differs.
func (s *Service) withClient(cl client.Client) *Service {
	s.pushDeliveryCache()
	pushDeliveryInit.Lock()
	routed := *s
	pushDeliveryInit.Unlock()
	base := *s.Base
	base.Client = cl
	routed.Base = &base
	return &routed
}

// managedAppID distinguishes a projected control-plane App from a direct CR.
// Every App has a stable public app-id, including store-less API creates; only
// the managed-by label proves that the id names a Postgres source row.
func managedAppID(a *appv1alpha1.App) string {
	if a == nil {
		return ""
	}
	return store.ManagedAppID(a.Labels)
}

// AppSecretsEraser clears per-app secrets from the external store on service
// delete. Satisfied structurally by *secrets.WorkspacePurger.
type AppSecretsEraser interface {
	PurgeApp(ctx context.Context, a *appv1alpha1.App) error
}

// AppEnvGroupUnlinker removes a service being deleted from the env groups its
// spec mounts. Satisfied structurally by *envgroups.WorkspacePurger.
type AppEnvGroupUnlinker interface {
	UnlinkApp(ctx context.Context, a *appv1alpha1.App) error
}

// CreateSecretsSeeder is the narrow create-time seam onto the secrets feature:
// the secret files and literal env vars a new service is born with, written
// (and referenced from the spec) before the App CR so the first reconcile
// already carries them. *secrets.Service's adapter satisfies it structurally,
// avoiding an apps -> secrets dependency cycle.
type CreateSecretsSeeder interface {
	// CheckCreateSecrets is PrepareCreateSecrets' refusals without its writes.
	CheckCreateSecrets(files []core.SecretFile, env map[string]string) error
	PrepareCreateSecrets(ctx context.Context, service string, app *appv1alpha1.App, files []core.SecretFile, env map[string]string) error
	CommitCreateSecrets(ctx context.Context, service string, app *appv1alpha1.App) error
	AbortCreateSecrets(ctx context.Context, service string, app *appv1alpha1.App) error
}

// IntentStore is the slice of the source of truth Service writes through — kept
// to the methods the create + lifecycle verbs need, so the service can't grow
// into a second store client and tests fake a minimal set. *store.PGStore satisfies it.
type IntentStore interface {
	// CreateApp writes the app row and opens its first deploy row in one
	// transaction — so every store-managed App has a deploy record from the
	// moment the public-surface create returns (unified create path, w2/m11).
	// ErrConflict if (tenant_id, name) already exists.
	CreateApp(ctx context.Context, a store.App) (store.App, error)
	// ServiceNameTaken and DomainHostsClaimed are the refusals CreateApp and
	// ReplaceDomainClaims make, read ahead of them so a create's plan meets
	// them before its first write (w5/m116).
	ServiceNameTaken(ctx context.Context, tenantID, selfID, name string) (bool, error)
	DomainHostsClaimed(ctx context.Context, hosts []string) ([]string, error)
	// DomainHostsClaimedExcept is DomainHostsClaimed excluding one service's
	// own rows, so Blueprint validation of an existing service refuses what
	// its apply's ReplaceDomainClaims will without tripping on the hosts the
	// service already holds.
	DomainHostsClaimedExcept(ctx context.Context, hosts []string, exceptAppID string) ([]string, error)
	// CreateDeploy opens a new deploy row (created when idle, queued behind an
	// active release) — called on redeploy of a store-managed App so the deploys
	// API reflects the push.
	// generation is the App CR's metadata.generation this deploy runs under,
	// captured after the redeploy's own patch (w2/m10: Cancel's build-Job
	// identity is derived from this stored value, not a fresh re-fetch, so it
	// must be the generation this deploy actually runs under). commit is the
	// resolved commit this deploy runs (w9/001), zero when unresolvable. The
	// reconciler's write-back closes the row once the CR reaches Running/Failed.
	CreateDeploy(ctx context.Context, appID, trigger, image string, generation int64, commit store.CommitInfo, triggeredBy string, clearCache ...bool) (store.Deploy, error)
	EnsureCheckedDeploy(ctx context.Context, appID string, generation int64, commit store.CommitInfo) (store.Deploy, error)
	CheckedDeploySourceVersion(ctx context.Context, appID, repo, branch, image string) (int64, bool, error)
	ClearCheckedDeployImage(ctx context.Context, appID, repo, branch, image string, version int64) (bool, error)
	// LatestDeployCommit returns the newest non-empty commit for the app — the
	// rollout.Tracker seam that carries a prior release's provenance onto
	// config_change re-rolls (w4/m100). Zero when none exists.
	LatestDeployCommit(ctx context.Context, appID string) (store.CommitInfo, error)
	// HasDeployFromRepo reports whether a deploy of the app was opened from a
	// commit of repo, whatever became of it: proof that repo is not empty
	// (RepoEmpty, w4/865).
	HasDeployFromRepo(ctx context.Context, appID, repo string) (bool, error)
	// DeployIDByGeneration names the deploy row of a release generation, ""
	// when none records it: the deploy an instance runs (ListInstanceDeploys,
	// w1/m661).
	DeployIDByGeneration(ctx context.Context, appID string, generation int64) (string, error)
	// DeleteApp removes the apps row — the single writer of intent for a
	// store-managed App's existence. Delete keeps this durable row until every
	// external, name-keyed secret has been purged, then removes it before the CR.
	// ErrNotFound for unknown ids.
	DeleteApp(ctx context.Context, id string) error
	// CompleteAppCreation releases a row CreateApp wrote withheld from the
	// projector, once the create's own App exists (w33/029).
	CompleteAppCreation(ctx context.Context, id string) error
	// Persistent service disks (docs/ADR082-persistent-disks.md). The row is
	// intent — the projector turns it into spec.disk — and simultaneously the
	// billing record the provisioned-capacity meter integrates.
	CreateDisk(ctx context.Context, tenantID, appID, name, mountPath string, sizeGB int32) (store.Disk, error)
	GetDisk(ctx context.Context, id string) (store.Disk, error)
	ListDisks(ctx context.Context, tenantID, appID string) ([]store.Disk, error)
	UpdateDisk(ctx context.Context, id string, name, mountPath *string, sizeGB *int32) (store.Disk, error)
	DeleteDisk(ctx context.Context, id string) error
	SetAppSuspended(ctx context.Context, id string, suspended bool) error
	// SetAppTier, SetAppReplicas and SetAppSource report whether the row changed:
	// false when it already held the value (w9/092).
	SetAppTier(ctx context.Context, id string, tier string) (bool, error)
	SetAppPort(ctx context.Context, id string, port int32, mode string) error
	SetAppContainerPolicy(ctx context.Context, id, policy string) error
	SetAppReplicas(ctx context.Context, id string, replicas int32) (bool, error)
	// SetAppIdleTTL updates the row's idle-TTL — the single write path for the
	// idle-timeout verb on store-managed Apps, same row-first rationale as
	// SetAppReplicas (the projector owns spec.idleTTLSeconds).
	SetAppIdleTTL(ctx context.Context, id string, seconds int32) error
	// SetAppDisplayName mirrors spec.displayName onto the row. The CR stays the
	// writer of truth (the projector doesn't own the field) — this is the read
	// projection the workspace-wide webhook feed joins, so a renamed service's
	// deliveries carry the same label the dashboard shows (w6/m101).
	SetAppDisplayName(ctx context.Context, id string, displayName string) error
	// SetAppSource updates the projector-owned repo/image/branch tuple in one
	// row write so a source PATCH cannot be reverted on the next resync.
	SetAppSource(ctx context.Context, id, repo, image, branch string, registryCredentialID *string) (bool, error)
	// SetAppImage updates the projector-owned image field. Source redeploys use
	// it to clear the exact-image override a prior rollback installed.
	SetAppImage(ctx context.Context, id string, image string) error
	// AddDomain appends or updates a custom-domain row. redirectForName is empty
	// for a directly-served host and names the canonical host for an auto-paired
	// redirect. The projector carries both into the App spec on the next resync.
	AddDomain(ctx context.Context, appID, host, redirectForName string) error
	// RemoveDomain removes a custom domain row and any platform-generated row
	// that redirects to it. A generated redirect row is identified by its
	// redirectForName; an explicitly re-added sibling has that field cleared and
	// is therefore preserved. Idempotent — not-found is silently ignored.
	RemoveDomain(ctx context.Context, appID, host string) error
	// ReplaceDomains atomically makes the database's globally-unique domain rows
	// match the requested primary + additional hosts. The unique host constraint
	// is the authoritative concurrent-claim boundary used by Blueprint re-sync.
	ReplaceDomains(ctx context.Context, appID, primary string, hosts []string) error
	// GetAppProtectedStatus resolves an App's protectedStatus via its
	// Environment (w6/m19) — "unprotected" when it has none. The read side of
	// the destructive-verb guard, apps/protection.go.
	GetAppProtectedStatus(ctx context.Context, appID string) (string, error)
}

// CronRunView is one execution of a cron_job — the neutral projection of the
// App's status run history the adapters render (Render exposes cron runs at
// /cron-jobs/{id}/runs). Newest first.
type CronRunView struct {
	// ID is a stable crr- id derived from Name through internal/id. Name remains
	// an internal/legacy projection for the nested Service.runs field; the
	// first-class run APIs expose ID and never leak the Kubernetes Job name.
	ID         string `json:"id"`
	Name       string `json:"name,omitempty"`
	StartedAt  string `json:"startedAt,omitempty"`
	FinishedAt string `json:"finishedAt,omitempty"`
	Status     string `json:"status"` // pending | successful | unsuccessful | canceled
	// TriggeredBy / CanceledBy are the emails of the users who triggered and
	// canceled the run (w4/631), Render's cronJobRun fields; empty for a
	// scheduled run, a run nobody canceled, and runs from before they were
	// recorded.
	TriggeredBy string `json:"triggeredBy,omitempty"`
	CanceledBy  string `json:"canceledBy,omitempty"`
}

// Stable machine-readable cron action failures. REST exposes these in `code`,
// GraphQL in `extensions.code`, and the MCP adapter prefixes them to error text.
const (
	CronErrorSuspended   = "CRON_SUSPENDED"
	CronErrorRunNotFound = "CRON_RUN_NOT_FOUND"
	CronErrorRunTerminal = "CRON_RUN_TERMINAL"
	// CronErrorRunActive is MCP run_cron_job's refusal while a run is in
	// progress and the caller did not pass cancelActiveRun (w3/068).
	CronErrorRunActive = "CRON_RUN_ACTIVE"
	// CronErrorNoSuccessfulBuild is TriggerCronRun's refusal before the cron
	// job's first release has served (w22/m845).
	CronErrorNoSuccessfulBuild = "CRON_NO_SUCCESSFUL_BUILD"
)

// ServiceInstanceView is Render's complete public service-instance shape. It
// deliberately carries no Pod name, namespace, node, IP, phase, labels, or
// container state: Kubernetes is the mechanism behind the two-field contract,
// not part of it.
type ServiceInstanceView struct {
	ID        string    `json:"id"`
	CreatedAt time.Time `json:"createdAt"`
	// Status is the instance's state, PENDING, RUNNING, SUCCEEDED, FAILED or
	// UNKNOWN, and Ready whether it passes its readiness checks: the two
	// optional fields Render's 2026-12-14 OpenAPI adds to serviceInstance
	// (round 14, w2/m1156).
	Status string `json:"status"`
	Ready  bool   `json:"ready"`
}

// ServiceInstanceDeployView is a service instance as GraphQL answers it
// (w1/m661): Render's public fields, plus the deploy the instance runs, which
// Render's dashboard reads (`serverInstances`) to count a deploy page's
// Scaling fact, and whether a shell opens on it (w1/m691). REST and MCP keep
// Render's public fields (ListInstances).
type ServiceInstanceDeployView struct {
	ID        string
	CreatedAt time.Time
	// DeployID is the deploy (dep-…) of the release the instance's pod was
	// created for; "" when no deploy row records that release.
	DeployID string
	// Status is Render's instance status, pending, running, succeeded, failed
	// or unknown (instanceStatus).
	Status string
	// Ready is Kubernetes' Ready condition: the instance passes its readiness
	// checks.
	Ready bool
	// AcceptsShell reports whether a shell can open on the instance: the rule
	// ResolveSSHSession picks its targets by (readyCurrentAppPod), so a
	// running pod of a release that does not serve yet takes none (w1/m691).
	AcceptsShell bool
	// revision is the pod's release revision (rev-<generation>), which names
	// DeployID.
	revision string
}

// AppView is the neutral, bex-native projection of an App — spec intent +
// observed status. Service returns this; each adapter maps it to its own wire
// format (the REST/GraphQL adapters render it in Render's Service shape).
type AppView struct {
	// ID is the Render-shaped typed service id (srv-<xid>). Store-managed Apps
	// carry it in core.LabelAppID; store-less API creates mint the same label.
	// Legacy hand-applied CRs fall back to Name for backwards compatibility.
	ID   string `json:"id"`
	Name string `json:"name"`
	// Slug is the globally-unique platform-host segment (Render's "slug"
	// field on the service object; bex's spec.subdomain, minted w4/m19) —
	// the bare service name when free platform-wide, or "<name>-<4-char
	// suffix>" when a cross-tenant collision required one. Distinct from
	// Name: Name is workspace-unique (what the tenant called it), Slug is
	// platform-unique (what the public host is built from,
	// AppSpec.PlatformSubdomain) — previously only observable by parsing it
	// out of URL/URLs (w4/m20/t002).
	Slug string `json:"slug"`
	// DisplayName is the App's mutable, human-facing label (spec.displayName).
	// Empty means clients should display Name, preserving existing Apps while
	// keeping Name available as the immutable resource id.
	DisplayName string `json:"displayName"`
	// Type is the Render serviceType (web_service | private_service |
	// background_worker | cron_job); empty spec.type projects as web_service.
	Type  string `json:"type"`
	Phase string `json:"phase"`
	// UndeployedChanges reports saved configuration that differs from the
	// serving release, or from the one being built before any has served,
	// including Save only, canceled deploys and historical release selection. Read from the operator-owned status, never re-derived
	// here or inferred from a save notification alone.
	UndeployedChanges bool `json:"undeployedChanges"`
	// UndeployedChangesApplying: a rolling release already carries those saved
	// changes, so they go live when it finishes (w4/m184), which the operator
	// reports, or a deploy waiting behind it does (markWaitingChanges).
	UndeployedChangesApplying bool `json:"undeployedChangesApplying"`
	// UndeployedChangesReason is why UndeployedChanges is set (w4/414):
	// "saved" | "image_override" | "historical_release"; empty when false.
	UndeployedChangesReason string `json:"undeployedChangesReason"`
	// ServingImage is the image the service runs when it differs from the
	// saved one: a deploy's own image, a rollback's, or the one still live
	// under an image saved since (w4/414). Empty otherwise, and here also when
	// unsettled is set: the answer then takes it from the live deploy.
	ServingImage string   `json:"servingImage,omitempty"`
	URL          string   `json:"url"`
	URLs         []string `json:"urls"`
	// VerifiedDomains is Render's GraphQL Server.verifiedDomains, the hosts of
	// URLs, which Render's Logs page names in the Request host filter's
	// example (w4/817). None for a deleting or private service.
	VerifiedDomains []string `json:"-"`
	// PublicRoutingNotice explains why a service that asked to be publicly
	// reachable has no public address (bex extra, w7/m79). Empty when the
	// service is routed, or is not the kind that carries a public URL.
	//
	// Read from the operator's PublicRouting condition rather than recomputed
	// here on purpose: bex-api and the operator each carry their own
	// BEX_BASE_DOMAIN and can disagree (.pm/w7/026.md), and the truth the user
	// needs is what the component that actually writes Ingresses decided.
	PublicRoutingNotice string `json:"publicRoutingNotice,omitempty"`
	Image               string `json:"image"`
	// SourceImage is the configured prebuilt image. Image above is observed
	// deployment state (status.image), which can be empty until the operator has
	// reconciled; Render's imagePath is configuration and must be available
	// immediately so clients can clone an image-backed service. It reads in
	// Render's qualified form (store.RenderImagePath: `nginx` is
	// `docker.io/library/nginx:latest`); spec.image keeps the value as written.
	SourceImage string `json:"sourceImage,omitempty"`
	// RegistryCredentialID is the durable explicit private-registry binding.
	// nil means none was selected; pointer-to-empty means explicitly unbound.
	// Adapters expose the string value and treat nil as omitted.
	RegistryCredentialID *string `json:"registryCredentialId,omitempty"`
	// Runtime/build/start mirror Render's native source-build contract.
	Runtime      string `json:"runtime,omitempty"`
	BuildCommand string `json:"buildCommand,omitempty"`
	StartCommand string `json:"startCommand,omitempty"`
	// Builder selects the internal repo build strategy (auto | buildpack |
	// dockerfile | native). Render-facing clients normally use Runtime instead.
	// Empty only occurs on legacy Apps created before the CRD default existed.
	Builder  string `json:"builder,omitempty"`
	Replicas int32  `json:"replicas"`
	// RunningInstances is the live ready instance count for Deployment-backed
	// services (web_service, private_service, background_worker): 0 when
	// deleting, suspended, hibernated, or never served; status.runningReplicas
	// when stamped by the operator, with pre-rollout fallback to the
	// autoscale-replicas annotation (when autoscaling is enabled) or
	// spec.replicas; nil for static_site, cron_job, and build_source. Exposed
	// on GraphQL only so REST serviceDetails.numInstances stays equal to
	// spec.replicas per Render's pinned OpenAPI contract (w10/m802).
	RunningInstances *int32 `json:"-"`
	Suspended        bool   `json:"suspended"`
	// BillingSuspension names the cause of the service's "billing" suspender,
	// as REST and MCP report it: BillingSuspensionFreeHours for the
	// workspace's Free instance hours (w8/m139), BillingSuspensionBandwidth
	// for its included outbound bandwidth without a payment method (w6/m319),
	// BillingSuspensionHighEgress for a Free web service's high
	// service-initiated traffic (w5/m777); "" for none. GraphQL exposes it as
	// billingSuspension, so the dashboard can show Render's own banner for
	// each (w3/125).
	BillingSuspension string `json:"-"`
	// BillingEnforced: the overdue-invoice enforcer suspended the service
	// (core.AnnotBillingEnforcement). It reports the "billing" suspender with
	// no named allowance — the dashboard's "Suspended by Render" fallback —
	// agreeing with the edge, which serves the platform suspension page for
	// it (App.PlatformSuspended).
	BillingEnforced bool `json:"-"`
	// CrashLoopSuspended: the platform suspended the service after it failed
	// to start and become healthy for a whole window (w2/m253).
	CrashLoopSuspended bool `json:"-"`
	// UserSuspended: its owner holds a suspension (App.UserSuspended), beside
	// any of the platform's above (w5/m776).
	UserSuspended bool `json:"-"`
	// ResumeRolling: a Resume's deploy is rolling while the service still
	// reads suspended (App.ResumeRolling, w5/m773). A Suspend now ends that
	// resume, so MCP's suspend_service suspends it rather than answer
	// already_suspended (w5/m774).
	ResumeRolling bool `json:"-"`
	// Schedule is the cron expression for a cron_job (spec.schedule), empty otherwise.
	Schedule string `json:"schedule,omitempty"`
	// Command overrides a cron_job's default entrypoint (spec.command), empty
	// otherwise (the image's own command runs unmodified).
	Command string `json:"command,omitempty"`
	// Runs is a cron_job's recent run history (status.runs), newest first.
	Runs []CronRunView `json:"runs,omitempty"`
	// LastSuccessfulRunAt is Render's cronJobDetails.lastSuccessfulRunAt,
	// derived from the newest successful status.runs entry.
	LastSuccessfulRunAt string `json:"lastSuccessfulRunAt,omitempty"`
	// NextRunAt is the next scheduled fire time of a cron_job (RFC3339 UTC),
	// computed from spec.schedule with the same parser the Kubernetes CronJob
	// controller uses. A bex extension (Render has no next-run field); omitted
	// for a suspended cron, a non-cron service, or an unparseable schedule.
	NextRunAt string `json:"nextRunAt,omitempty"`
	// Plan is Render's public spelling of the App's tier (e.g. "pro_plus" for
	// spec.tier "pro-plus"), sourced from lego/types/tiers. Omitted — not
	// faked as "" — when spec.tier is empty or not a recognized tier, so a
	// Render-shaped client sees a real superset rather than a bogus plan.
	Plan string `json:"plan,omitempty"`
	// RunningPlan is Render's public spelling of the tier the App's instances
	// currently run (App.RunningTier), equal to Plan except during a save-only
	// compute-plan change awaiting the next deploy (w2/m770).
	RunningPlan string `json:"runningPlan,omitempty"`
	Revision    string `json:"revision"`
	// SSHAddress is Render's raw OpenSSH target (`srv-…@host`). It is populated
	// only by Service projections because it depends on the configured gateway.
	SSHAddress string `json:"sshAddress,omitempty"`
	// InternalAddress is the private-network address sibling services connect
	// to: "<slug>:<port>", scheme-less — the exact string Render's Connect →
	// Internal tab shows (docs/ADR041-service-addresses.md D4). Addressable
	// types only (web/private); empty otherwise. A documented bex extension:
	// Render's REST has no internal-address field (consumers derive it from
	// slug + port), so surfacing it is additive on the Render-compatible
	// surfaces.
	InternalAddress string `json:"internalAddress,omitempty"`
	// Port is the port the container listens on (spec.port), which the operator
	// injects as PORT and targets with the Service, the Ingress backend and the
	// health probe. Addressable types only (web/private); zero otherwise.
	//
	// A bex extension, like InternalAddress: Render has no port field. It is
	// read-only (w1/m1203): the service's PORT variable sets it.
	Port int32 `json:"port,omitempty"`
	// OpenPorts is Render's serviceDetails.openPorts (`serverPort[]`, required
	// on web and private services): the TCP ports the stable hostnames serve.
	// nil for types without a network address; while an image-port service's
	// discovery is pending, its ServicePort alone: Render's default 10000
	// unless it names a port of its own (w6/m148, w9/104).
	OpenPorts []ServerPortView `json:"openPorts,omitempty"`
	// ImagePorts reports a service whose port set comes from its image
	// (spec.HasImagePorts: an image-port private service, or a web service
	// created without a port since w4/m243). A bex extension: the dashboard
	// reads it to describe the port (w4/m243 t010).
	ImagePorts bool `json:"imagePorts,omitempty"`
	// ConfiguredPort is the port the Settings row shows: an image-port
	// service's configured primary (App.ConfiguredImagePort), else Port. Port
	// moves only at promotion (w4/m243 t007), so a save would otherwise read
	// back the old port until the deploy is live (w4/433). GraphQL only.
	ConfiguredPort int32 `json:"-"`
	// PortConfigured reports an image-port service whose port is set (a
	// *-configured-v1 mode), which Settings can clear to use the image's port
	// again (w4/m323). ConfiguredPort alone cannot say so: it falls back to
	// the resolved port. GraphQL only.
	PortConfigured bool `json:"-"`
	// PortDetected reports that ConfiguredPort is the listener bex detected
	// (App.SavedPortDetected), not a saved port: PORT stays 10000, so Settings
	// shows it as detected rather than as a value to keep (w8/338). GraphQL
	// only.
	PortDetected bool   `json:"-"`
	CreatedAt    string `json:"createdAt"`
	UpdatedAt    string `json:"updatedAt,omitempty"`
	// lastDeployed reads the last deploy times of the services one GraphQL
	// answer holds, by service id, once and only when lastDeployedAt is
	// selected (gqlServices).
	lastDeployed func() (map[string]time.Time, error)
	// unsettled is the App when it does not tell which image runs, as while an
	// image deploy rolls out and after one was canceled or failed
	// (runningImages, w34-routine/648).
	unsettled *appv1alpha1.App
	// DashboardURL is the control-plane detail route, in Render's
	// `/{web|worker|pserv|static|cron}/{id}` shape (docs/render-artifacts/
	// dashboard-routes.md). URL above remains the hosted data-plane endpoint;
	// the two are never interchangeable.
	DashboardURL string `json:"dashboardUrl,omitempty"`
	Region       string `json:"region,omitempty"`
	// DataCenter is where the App runs (resourcemeta.ResourceDataCenter),
	// served on GraphQL only (ADR128).
	DataCenter datacenters.DataCenter `json:"-"`
	// OwnerID is the workspace (tenant) this App belongs to — Render's `ownerId`
	// scoping field (w6/m2/t004), read from the App CR's core.LabelTenant label
	// (the same label List uses to scope to the caller's own tenant). Omitted
	// for Apps the control-plane projector didn't stamp (the hand-applied path,
	// scripts/app-apply.sh) — an honest superset rather than a faked id.
	OwnerID string `json:"ownerId,omitempty"`
	// ProjectID/EnvironmentID use committed membership on managed Get/List
	// reads; CR-only views use labels. Empty values remain omitted for REST.
	ProjectID     string `json:"projectId,omitempty"`
	EnvironmentID string `json:"environmentId,omitempty"`
	// BlueprintID names the Git-connected Blueprint that manages this service,
	// or is absent when nothing does (w4/m125). A bex extension — Render's
	// Blueprint model does not enforce single ownership at all, which ADR018
	// records as a deliberate divergence, so there is no Render field to match.
	//
	// Projected from the CR label rather than read from blueprint_resource_
	// claims, which is why it is on the LIST read as well as the single read:
	// the label is the claim's mirror, written inside the same fenced window as
	// the claim and cleared alongside it, so the projection costs nothing per
	// resource. A per-resource store lookup would have made lists N queries and
	// forced the single-vs-list split Service.pushDeliveryMethod has for a real
	// reason (a GitHub round-trip); this has no such reason.
	BlueprintID string `json:"blueprintId,omitempty"`
	// RootDir is the subdirectory of the repo this App builds from (Render's
	// Root Directory setting, for monorepos; spec.rootDir). Empty is the repo root.
	RootDir        string `json:"rootDir,omitempty"`
	DockerfilePath string `json:"dockerfilePath,omitempty"`
	// DockerContext is Render's Docker Build Context Directory, relative to
	// RootDir as on Render ("." is RootDir itself; w8/m128, docker_context.go).
	DockerContext string `json:"dockerContext,omitempty"`
	// Repo and Branch are the build-from-git source (spec.repo/spec.branch),
	// empty for an image-backed App. The dashboard's Settings → Build & Deploy
	// section reads all three; only RootDir is editable after create
	// (SetRootDir) — Repo/Branch are fixed at create time.
	Repo   string `json:"repo,omitempty"`
	Branch string `json:"branch,omitempty"`
	// BuildFilter is Render's Build Filters object (spec.buildFilter): the glob
	// patterns gating git-push auto-deploys. nil when unset. The Settings → Build
	// & Deploy section reads it and writes it via SetBuildFilter.
	BuildFilter *BuildFilterView `json:"buildFilter,omitempty"`
	// BuildSourceID is the Render Build Source the service builds and deploys
	// from, if any (w2/m254 t005).
	BuildSourceID string `json:"buildSourceId,omitempty"`
	// Autoscaling is the current per-service autoscaling config (nil when
	// spec.autoscaling is unset, i.e. disabled and unconfigured).
	Autoscaling *AutoscalingView `json:"autoscaling,omitempty"`
	// Disk is the attached persistent disk, nil when the service has none
	// (docs/ADR082-persistent-disks.md). Projected from spec.disk so it reflects
	// what the operator is actually running, not only what was requested; the
	// disk's own id comes from the control-plane row via the /v1/disks surface.
	Disk *ServiceDiskView `json:"disk,omitempty"`
	// LinkedEnvGroupIDs are the environment groups linked to this service, in
	// PRECEDENCE order: spec.envFromSecrets order (with any staged links in the
	// place their release gives them). The operator emits those Secrets as
	// envFrom sources in this order and Kubernetes lets the LAST source win a
	// key collision, so the last entry here is the group whose value the
	// service runs. Secret files follow the same rule (w2/m94/t002).
	//
	// The link writers keep the groups oldest-created first, so the most
	// recently CREATED group wins, as Render documents (w4/m355). A service
	// linked before that rule adopts it at its next release.
	LinkedEnvGroupIDs []string `json:"linkedEnvGroupIds,omitempty"`
	// AutoDeploy is whether a signed git push to Branch redeploys this App
	// (spec.autoDeploy, Render's Auto-Deploy toggle). The Settings → Build &
	// Deploy section reads it to render the toggle and writes it via SetAutoDeploy.
	AutoDeploy bool `json:"autoDeploy"`
	// AutoDeployTrigger is Render's enum for the same setting: off, commit or
	// checksPass (w1/m181).
	AutoDeployTrigger string `json:"autoDeployTrigger"`
	// AutoDeployDisabledReason is why a rollback or a specific-commit deploy
	// turned auto-deploy off: rollback or manual_deploy, empty otherwise
	// (Render's server.autoDeployDisabledReason, GraphQL only, w4/m992).
	AutoDeployDisabledReason string `json:"autoDeployDisabledReason,omitempty"`
	// PushDeliveryMethod is how a push to Branch can REACH bex for this specific
	// repo — github_app | manual_webhook | unavailable | none | unknown (see pushdelivery.go).
	// AutoDeploy above is the on/off setting; this is whether the setting has a
	// delivery path at all, which the setting alone cannot express (w6/m99).
	//
	// Answering it costs GitHub round-trips, so only Get computes it — the one
	// verb REST's by-id GET, GraphQL server(id)/service(id) and MCP get_service
	// all route through. It is EMPTY on every other projection (List, and the
	// views mutations and previews return): absent means "not computed on this
	// projection", never "no" — read the service by id for the answer.
	PushDeliveryMethod string `json:"pushDeliveryMethod,omitempty"`
	// RepoAccessLost is true when bex's GitHub App connected this service's
	// repository (it carries the repository's GitHub id) and the workspace's
	// installation can no longer read it, by the same live grant check as
	// PushDeliveryMethod: the repository moved to an account the App is not
	// installed on, or its grant was revoked, so GitHub sends bex none of its
	// pushes (w10/m490). Computed by Get only, like PushDeliveryMethod. A bex
	// extension read by the dashboard's Settings → Source: GraphQL only.
	RepoAccessLost bool `json:"-"`
	// NotifyOnFail is Render's per-service deploy-failure notification override
	// (spec.notifyOnFail): default | notify | ignore (docs/render-artifacts/
	// notify-on-fail.md). Empty is reported as "default". The Settings →
	// Notifications section reads it and writes it via SetNotifyOnFail.
	NotifyOnFail string `json:"notifyOnFail"`
	// NotificationsToSend is Render's richer service notification policy:
	// default | none | failure | all.
	NotificationsToSend string `json:"notificationsToSend"`
	// PreviewNotificationsEnabled is the rest of Render's per-service
	// notification override: default | false (w9/112).
	PreviewNotificationsEnabled string `json:"previewNotificationsEnabled"`
	// RenderSubdomainPolicy is Render's renderSubdomainPolicy field
	// (enabled|disabled): whether the platform subdomain under BEX_BASE_DOMAIN is
	// active for this service. "enabled" (default) keeps it; "disabled" drops
	// it so only custom domains in spec.hosts[] serve the App. The Settings →
	// Custom Domains section reads it and writes it via SetSubdomainPolicy.
	RenderSubdomainPolicy string `json:"renderSubdomainPolicy"`
	// HealthCheckPath is the HTTP path the health probes GET (spec.healthCheckPath,
	// Render's healthCheckPath), on a web service only. Empty selects the TCP
	// default — the platform checks only that the process is listening. The
	// Settings → Health Checks section reads/writes it via SetHealthCheckPath
	// (w5/009).
	HealthCheckPath string `json:"healthCheckPath,omitempty"`
	// MaxShutdownDelaySeconds is the effective SIGTERM grace window for a
	// long-running service. Existing CRs leave the underlying pointer unset, so
	// view() reports Render/Kubernetes' shared 30-second default without mutating
	// their spec; a service with a disk reports that default whatever its spec
	// holds, as the operator runs it (w6/m548). Zero means not applicable
	// (cron_job/static_site).
	MaxShutdownDelaySeconds int32 `json:"maxShutdownDelaySeconds,omitempty"`
	// CacheProfile is a web service's edge caching profile (Render's
	// serviceDetails.cache.profile; "no-cache" when unset, w5/m151).
	CacheProfile string `json:"cacheProfile,omitempty"`
	// SavedCacheProfile is a web service's saved edge caching profile judged on
	// the saved plan (spec.tier), so GraphQL clients can show what will take
	// effect on the next deploy during a save-only plan change (w2/m770).
	SavedCacheProfile string `json:"savedCacheProfile,omitempty"`
	// PreDeployCommand is Render's Pre-Deploy Command (spec.preDeployCommand): a
	// command run to completion against the new revision's image before it serves
	// traffic (typically a DB migration); a non-zero exit fails the deploy. Empty
	// means no pre-deploy step. The Settings → Build & Deploy section reads/writes
	// it via SetPreDeployCommand.
	PreDeployCommand string `json:"preDeployCommand,omitempty"`
	// InitialDeployHook is the blueprint-only one-time first-deploy command (Render's
	// initialDeployHook, w2/m45). Echoed from the bex.co/initial-deploy-hook
	// annotation; empty on services not created from a blueprint or where no hook
	// was declared.
	InitialDeployHook string `json:"initialDeployHook,omitempty"`
	// PublishPath is the built output directory a static_site serves as its
	// document root (spec.publishPath, Render's "Publish Directory"). Empty for
	// every other type.
	PublishPath string `json:"publishPath,omitempty"`
	// Routes are a static_site's ordered redirect/rewrite rules (spec.routes,
	// Render's /routes). Empty for every other type.
	Routes []StaticRouteView `json:"routes,omitempty"`
	// Headers are a static_site's custom response-header rules (spec.headers,
	// Render's /headers). Empty for every other type.
	Headers []StaticHeaderView `json:"headers,omitempty"`
	// IPAllowList is Render's inbound IP rule set for web_service and
	// static_site (core.ServiceAllowList). Both CIDR and description persist;
	// enforcement projects only CIDRs. Empty means every public request is
	// refused, and a service nobody restricted reads Render's default rule. Nil
	// (omitted) for a type with no public endpoint.
	IPAllowList []core.IPAllowListEntry `json:"ipAllowList,omitzero"`
	// IPAllowListProxiedDomains is a bex extension (w1/m171): the custom
	// domains proxied by Cloudflare while IPAllowList restricts traffic. On
	// those hosts the allowlist matches Cloudflare's edge address, not the
	// client's — m150 Decision 2's warning, chosen over refusing so an existing
	// allowlist keeps saving. It costs DNS lookups, so only Get (REST by-id GET,
	// GraphQL service(id), MCP get_service) and the allowlist writes compute
	// it; like PushDeliveryMethod, absent elsewhere means "not computed".
	IPAllowListProxiedDomains []string `json:"ipAllowListProxiedDomains,omitempty"`
	// MaintenanceMode is Render's maintenanceMode object (spec.maintenanceMode):
	// {enabled, uri}. web_service only — every other type reports the zero
	// value. The Settings → Maintenance Mode section reads it and writes it via
	// SetMaintenanceMode. See docs/render-artifacts/maintenance-mode.md.
	MaintenanceMode MaintenanceModeView `json:"maintenanceMode"`
	// LatestDeployID is the id of the deploy row a write just opened: Create's
	// first deploy (w3/m14), a deploying source change (w4/m593), a settings
	// or plan save (patchFetchedLocked, w7/m1098) and a resume (w3/m643). The
	// dashboard uses it to navigate to that in-flight deploy's page. Empty on
	// Get/List, and for a save that opened none.
	//
	// Both surfaces must keep that emptiness INVISIBLE rather than render it as
	// a value: `omitempty` drops the key from REST (which carries the id in the
	// serviceAndDeploy create envelope instead), and the GraphQL resolver
	// returns null rather than "" for the same reason — an empty string reads as
	// "this service has no deploy", which is false for every service that has
	// ever deployed (w4/131).
	LatestDeployID string `json:"latestDeployId,omitempty"`
	// latestDeployWaits is that the deploy a settings, plan or source save
	// opened waits for the one in progress. Render's saves answer no deploy
	// then, and its dashboard stays on the page (w7/m1098). GraphQL alone
	// answers it.
	latestDeployWaits bool
}

// StaticRouteView is the neutral projection of one static_site redirect/rewrite
// rule — Render's route shape (type/source/destination).
type StaticRouteView struct {
	Type        string `json:"type"` // redirect | rewrite
	Source      string `json:"source"`
	Destination string `json:"destination"`
}

// StaticHeaderView is the neutral projection of one static_site custom response
// header — Render's header shape (path/name/value).
type StaticHeaderView struct {
	Path  string `json:"path"`
	Name  string `json:"name"`
	Value string `json:"value"`
}

// staticRouteViews / staticHeaderViews project the CR spec lists onto the neutral
// view shapes; the fromView helpers convert the surface input back to CR types.
func staticRouteViews(routes []appv1alpha1.StaticRoute) []StaticRouteView {
	if len(routes) == 0 {
		return nil
	}
	out := make([]StaticRouteView, len(routes))
	for i, r := range routes {
		out[i] = StaticRouteView{Type: r.Type, Source: r.Source, Destination: r.Destination}
	}
	return out
}

func staticHeaderViews(headers []appv1alpha1.StaticHeader) []StaticHeaderView {
	if len(headers) == 0 {
		return nil
	}
	out := make([]StaticHeaderView, len(headers))
	for i, h := range headers {
		out[i] = StaticHeaderView{Path: h.Path, Name: h.Name, Value: h.Value}
	}
	return out
}

// MaintenanceModeView is the neutral projection of Render's maintenanceMode
// object (spec.maintenanceMode): {enabled, uri}, byte-identical across every
// surface. Unlike BuildFilterView, a value type (never nil) — nil/unset
// spec.maintenanceMode reads back as the zero value {enabled:false, uri:""},
// matching docs/render-artifacts/maintenance-mode.md ("nil/unset is the same
// as {enabled: false, uri: \"\"}"), so a read never has to distinguish "never
// configured" from "explicitly disabled" the way BuildFilter does.
type MaintenanceModeView struct {
	Enabled bool   `json:"enabled"`
	URI     string `json:"uri"`
}

// maintenanceModeView projects the CR spec onto the neutral view; nil => the
// zero value.
func maintenanceModeView(m *appv1alpha1.MaintenanceModeSpec) MaintenanceModeView {
	if m == nil {
		return MaintenanceModeView{}
	}
	return MaintenanceModeView{Enabled: m.Enabled, URI: m.URI}
}

// maintenanceModeSpec is maintenanceModeView's inverse: the neutral view back
// onto the CR spec. Used by the writers that already validated the view, so it
// deliberately does no validation of its own (validatedMaintenanceModeSpec is
// the checking direction).
func maintenanceModeSpec(in MaintenanceModeView) *appv1alpha1.MaintenanceModeSpec {
	return &appv1alpha1.MaintenanceModeSpec{Enabled: in.Enabled, URI: in.URI}
}

// normalizeMaintenanceMode validates Render's maintenanceMode input and
// projects it onto the CRD spec type. nil input means unset (create didn't
// mention it) => nil spec, the same as never having enabled it. A non-empty
// uri must be an absolute http(s) URL (docs/render-artifacts/
// maintenance-mode.md). Service-level validation additionally rejects a URI
// that points back at any host owned by the same service, avoiding a fetch
// loop before the change reaches the CR.
func normalizeMaintenanceMode(in *MaintenanceModeView) (*appv1alpha1.MaintenanceModeSpec, error) {
	if in == nil {
		return nil, nil
	}
	return validatedMaintenanceModeSpec(in.Enabled, in.URI)
}

func validatedMaintenanceModeSpec(enabled bool, rawURI string) (*appv1alpha1.MaintenanceModeSpec, error) {
	uri := strings.TrimSpace(rawURI)
	if uri != "" && !core.ValidAbsoluteHTTPURL(uri) {
		return nil, core.ErrNotAbsoluteHTTPURL("maintenanceMode.uri")
	}
	return &appv1alpha1.MaintenanceModeSpec{Enabled: enabled, URI: uri}, nil
}

// imageBackedAutoDeploy reports whether git-push auto-deploy is active for
// spec: false for a prebuilt image, which has no repository to watch.
func imageBackedAutoDeploy(spec appv1alpha1.AppSpec) bool {
	return spec.AutoDeploy && !prebuiltImageSource(spec)
}

// renderAutoDeployTrigger is Render's autoDeployTrigger in force for spec, as
// the service view reports it: off for a prebuilt image.
func renderAutoDeployTrigger(spec appv1alpha1.AppSpec) string {
	return core.RenderAutoDeployTrigger(imageBackedAutoDeploy(spec), spec.AutoDeployTrigger)
}

func imageBackedBranch(a *appv1alpha1.App) string {
	if a.Spec.Repo == "" {
		return ""
	}
	return a.Spec.Branch
}

// viewRootDir reports the root directory a service actually builds from: empty
// when it runs a prebuilt image or links a build source, since spec.RootDir is
// retained only for a later switch back to Git (w4/m202, w32/103) and a build
// source owns its own rootDir.
func viewRootDir(spec appv1alpha1.AppSpec) string {
	if prebuiltImageSource(spec) || spec.BuildSource != nil {
		return ""
	}
	return spec.RootDir
}

// validateMaintenanceEligibility gates activating maintenance mode or setting a
// custom maintenance page URI, not carrying the inert default value. Only
// `{enabled: false, uri: ""}` (trimmed) is a no-op on any plan and service
// type — Render's schema requires maintenanceMode on webServiceDetails
// (w4/125, render.go), so `services create --from <free web service>` echoes
// `{enabled: false, uri: ""}` back on create (w9/068), and a downgraded free
// web service uses the same empty shape to clear a legacy URI. Any write that
// enables maintenance mode or sets a non-empty URI requires a paid web service
// (w32/112).
func validateMaintenanceEligibility(serviceType, tier string, mode *MaintenanceModeView) error {
	if mode == nil || (!mode.Enabled && strings.TrimSpace(mode.URI) == "") {
		return nil
	}
	if serviceType != appv1alpha1.TypeWebService {
		return fmt.Errorf("%w: maintenanceMode is available only for web services", core.ErrBadRequest)
	}
	if !core.PaidPlan(tier) {
		return fmt.Errorf("%w: maintenanceMode requires a paid web service plan", core.ErrBadRequest)
	}
	return nil
}

func (s *Service) validateMaintenanceMode(ctx context.Context, a *appv1alpha1.App, mode MaintenanceModeView) error {
	if err := validateMaintenanceEligibility(effectiveType(a.Spec.Type), a.Spec.Tier, &mode); err != nil {
		return err
	}
	u, err := parseMaintenanceURI(mode.URI)
	if err != nil || u == nil {
		return err
	}
	host := canonicalHost(u.Hostname())
	if host == "" {
		return fmt.Errorf("%w: maintenanceMode.uri must be an absolute HTTP(S) URL", core.ErrBadRequest)
	}
	if netutil.UnsafeOriginHost(host) {
		return fmt.Errorf("%w: maintenanceMode.uri must be a publicly accessible URL, not a private, loopback, link-local or cluster-internal address", core.ErrBadRequest)
	}
	for owned := range s.maintenanceHosts(a) {
		if host == owned {
			return fmt.Errorf("%w: maintenanceMode.uri cannot point to the same service", core.ErrBadRequest)
		}
	}
	// Cross-service loop guard: every maintenance-page fetch is a synchronous
	// public request through the shared activator, so a URI pointing at ANY
	// platform-routed host (not just this service's own) can close an
	// amplifying fetch cycle between two services. Reject platform-reserved
	// hosts (`*.<base>`, dashboard — reservedHost) and any custom host claimed
	// by another App cluster-wide (the same sweep AddDomain enforces).
	if s.reservedHost(s.ownPlatformHost(a), host) {
		return fmt.Errorf("%w: maintenanceMode.uri cannot point to a platform hostname", core.ErrBadRequest)
	}
	if claimed, err := s.hostClaimedElsewhere(ctx, a, host); err != nil {
		return err
	} else if claimed {
		return fmt.Errorf("%w: maintenanceMode.uri cannot point to another service on this platform", core.ErrBadRequest)
	}
	return nil
}

// validateNewSpecMaintenanceMode runs validateMaintenanceMode over a NEW
// service's desired spec — before any App exists — via a name-only probe
// object. No-ops when the spec carries no maintenanceMode; shared by create
// and the Blueprint validate/apply paths so the probe shape can't drift.
func (s *Service) validateNewSpecMaintenanceMode(ctx context.Context, name string, desired appv1alpha1.AppSpec) error {
	if desired.MaintenanceMode == nil {
		return nil
	}
	probe := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: desired}
	return s.validateMaintenanceMode(ctx, probe, maintenanceModeView(desired.MaintenanceMode))
}

func parseMaintenanceURI(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || !core.ValidOptionalPort(u.Port()) || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, fmt.Errorf("%w: maintenanceMode.uri must be an absolute HTTP(S) URL", core.ErrBadRequest)
	}
	if u.User != nil {
		return nil, fmt.Errorf("%w: maintenanceMode.uri must not contain credentials", core.ErrBadRequest)
	}
	return u, nil
}

func (s *Service) maintenanceHosts(a *appv1alpha1.App) map[string]struct{} {
	hosts := make(map[string]struct{})
	add := func(value string) {
		if u, err := url.Parse(value); err == nil && u.Hostname() != "" {
			hosts[canonicalHost(u.Hostname())] = struct{}{}
			return
		}
		if host := canonicalHost(value); host != "" {
			hosts[host] = struct{}{}
		}
	}
	add(a.Spec.Host)
	for _, host := range a.Spec.Hosts {
		add(host)
	}
	add(a.Status.URL)
	for _, value := range a.Status.URLs {
		add(value)
	}
	if s.BaseDomain != "" {
		add(a.Spec.PlatformSubdomain(a.Name) + "." + s.BaseDomain)
	}
	return hosts
}

func canonicalHost(value string) string {
	if host, _, err := net.SplitHostPort(value); err == nil {
		value = host
	}
	return strings.ToLower(strings.TrimSuffix(value, "."))
}

// BuildFilterView is the neutral projection of Render's Build Filters object
// (spec.buildFilter): the repository-root-relative glob patterns that gate
// git-push auto-deploys. Its JSON shape ({paths, ignoredPaths}) is byte-identical
// across every surface (Render create/PATCH body, service response, render.yaml
// blueprint), so the one type serves as create input, PATCH input, read-back
// output, and blueprint decode — no per-surface duplicate. Both arrays are
// present (never null) when the object is, matching Render's required fields.
type BuildFilterView struct {
	Paths        []string `json:"paths" jsonschema:"include globs relative to the repository root, such as src/**, at most 100: a push builds only when a changed file matches one, even outside rootDir. [] includes every file under rootDir"`
	IgnoredPaths []string `json:"ignoredPaths" jsonschema:"exclude globs relative to the repository root, such as docs/**, at most 100: a changed file that matches one never starts a build, even if it also matches paths. [] excludes none"`
}

// buildFilterView projects the CR spec onto the neutral view. A nil or all-empty
// filter projects as nil (the canonical "unset" — every matching push deploys),
// so a read-back never shows an empty-but-present object. The slices are copied
// (and forced non-nil when present) so the response marshals arrays, not null.
func buildFilterView(bf *appv1alpha1.BuildFilterSpec) *BuildFilterView {
	if bf == nil || (len(bf.Paths) == 0 && len(bf.IgnoredPaths) == 0) {
		return nil
	}
	return &BuildFilterView{
		Paths:        append([]string{}, bf.Paths...),
		IgnoredPaths: append([]string{}, bf.IgnoredPaths...),
	}
}

// normalizeBuildFilter validates and canonicalizes Render's Build Filters input:
// each glob must pass store.ValidGlob (a compilable, repo-root-relative pattern,
// ≤100 per list); empty/whitespace entries are dropped. When both lists end up
// empty the whole filter is nil (the canonical "unset"), so setting an all-empty
// filter clears it. Shared by create (specFromCreate) and SetBuildFilter so the
// two entry points enforce one rule.
func normalizeBuildFilter(in *BuildFilterView) (*appv1alpha1.BuildFilterSpec, error) {
	if in == nil {
		return nil, nil
	}
	paths, err := cleanGlobs("paths", in.Paths)
	if err != nil {
		return nil, err
	}
	ignored, err := cleanGlobs("ignoredPaths", in.IgnoredPaths)
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 && len(ignored) == 0 {
		return nil, nil
	}
	return &appv1alpha1.BuildFilterSpec{Paths: paths, IgnoredPaths: ignored}, nil
}

// maxBuildFilterGlobs bounds each buildFilter list; BuildFilterView states it.
const maxBuildFilterGlobs = 100

// cleanGlobs trims and validates one buildFilter list, dropping empty entries and
// rejecting a malformed or over-long glob at the API boundary (so the webhook
// matcher never sees a pattern it can't compile). A refusal names the entry's
// index in the caller's list, never the pattern (w34-routine/437).
func cleanGlobs(field string, globs []string) ([]string, error) {
	var out []string
	for i, g := range globs {
		g = strings.TrimSpace(g)
		if g == "" {
			continue
		}
		if !store.ValidGlob(g) {
			return nil, core.BadEntry("buildFilter."+field, i, "is not a valid glob pattern")
		}
		out = append(out, g)
	}
	if len(out) > maxBuildFilterGlobs {
		return nil, fmt.Errorf("%w: buildFilter.%s has too many patterns (max %d)", core.ErrBadRequest, field, maxBuildFilterGlobs)
	}
	return out, nil
}

// effectiveType resolves spec.type to Render's serviceType, defaulting an
// empty value to web_service — the one place that default is decided, so
// view()/toRenderService() can't drift on it.
func effectiveType(specType string) string {
	if specType == "" {
		return appv1alpha1.TypeWebService
	}
	return specType
}

func viewAt(a *appv1alpha1.App, now time.Time) AppView {
	serving, settled := rollout.ServingImage(a)
	var unsettled *appv1alpha1.App
	if !settled {
		unsettled = a
	}
	name := core.AppPublicName(a)
	appID := publicID(a)
	created := ""
	if at := core.CreatedAt(a); !at.IsZero() {
		created = at.UTC().Format(time.RFC3339)
	}
	plan := ""
	if t, ok := tiers.Compute.ByID(a.Spec.Tier); ok {
		plan = t.RenderPlan
	}
	runningPlan := ""
	if t, ok := tiers.Compute.ByID(a.RunningTier()); ok {
		runningPlan = t.RenderPlan
	}
	svcType := effectiveType(a.Spec.Type)
	var asView *AutoscalingView
	if a.Spec.Autoscaling != nil {
		v := autoscalingView(a)
		asView = &v
	}
	policy := a.Spec.EffectiveNotificationsToSend()
	notifyOnFail := appv1alpha1.NotifyOnFailForNotificationsToSend(policy)
	// normalizeSubdomainPolicy's error is unreachable: the CRD enum guarantees
	// a.Spec.SubdomainPolicy is "", "enabled", or "disabled".
	subdomainPolicy, _ := normalizeSubdomainPolicy(a.Spec.SubdomainPolicy)
	// renderSubdomainPolicy describes whether the platform subdomain serves this
	// service — a property only a web service or static site HAS. Render declares
	// it solely on webServiceDetails/staticSiteDetails; a private service, worker
	// or cron job has no ingress, so the field is not applicable and reads back
	// empty (omitted on REST, null on GraphQL), never "enabled" while the same
	// payload has no url and the host 404s at the edge (w6/m130). Emptying the
	// VALUE here is what lets GraphQL's flat field agree with REST/MCP's omission
	// — GraphQL reads this AppView, not renderServiceDetails (which gates again at
	// the emission site, belt-and-suspenders like ipAllowList).
	if !appv1alpha1.TypePubliclyRoutable(svcType) {
		subdomainPolicy = ""
	}
	phase := string(a.Status.Phase)
	url := a.Status.URL
	urls := a.Status.URLs
	// `url` means the PUBLIC URL. The operator fills status.URL with the
	// cluster-internal address whenever an App has no public host — always for
	// a private_service, and also for an exposed service whose platform
	// subdomain is off with no custom domain — so projecting it unconditionally
	// hands back `http://<slug>:<port>` in the field that promises a public
	// address (w4/124). REST already gates private_service at its emission site
	// and MCP inherits that gate, but GraphQL reads this AppView, so the VALUE
	// has to be emptied here — exactly the remedy w6/m130 applied to
	// renderSubdomainPolicy a few lines above, and the fourth member of the
	// family disk / ipAllowList / renderSubdomainPolicy started.
	//
	// The test is the scheme, not the type: every public URL the operator
	// publishes is "https://"+host (setStatusURLs), and every internal form it
	// falls back to is http://. That covers the exposed-but-unrouted case the
	// type gate alone would miss, and any internal shape added later.
	// InternalAddress still carries the address, which is the point — it travels
	// in the field that says what it is, and publicRoutingNotice explains the
	// absence (w7/m79).
	if !strings.HasPrefix(url, "https://") {
		url = ""
	}
	if !a.DeletionTimestamp.IsZero() {
		// A deleting App's route and certificate are withdrawn by the ownerRef
		// cascade within seconds, so its serving URL is dead. Never project it.
		// By-id verbs already 404 in this state (core.NotFoundIfDeleting), so this
		// is defense-in-depth that keeps the shared projection itself honest — a
		// deleting App, if ever projected, reads Deleting with no URL, never the
		// stale Running/dead-URL pair the w3/m81 fixture served for 2+ hours.
		phase = "Deleting"
		url = ""
		urls = nil
	}
	// Switching from Git to a prebuilt image retains Git-only build settings on
	// App.Spec for a switch back (w4/m202, w32/056), but a prebuilt-image
	// service has no build and create refuses those fields
	// (prebuiltImageSourceFields). Hide them on every read surface here — like
	// Branch (w9/069) and AutoDeploy (w4/418) — so REST, GraphQL, MCP and
	// `services create --from` never read values create rejects (w32/103).
	buildCommand := a.Spec.BuildCommand
	builder := a.Spec.Builder
	dockerfilePath := viewDockerfilePath(a.Spec)
	buildFilter := buildFilterView(a.Spec.BuildFilter)
	if prebuiltImageSource(a.Spec) || a.Spec.BuildSource != nil {
		buildCommand, builder, buildFilter = "", "", nil
	}
	return AppView{
		ID:                        appID,
		Name:                      name,
		Slug:                      a.Spec.PlatformSubdomain(a.Name),
		DisplayName:               a.Spec.DisplayName,
		CacheProfile:              viewCacheProfile(a, svcType),
		SavedCacheProfile:         viewSavedCacheProfile(a, svcType),
		Type:                      svcType,
		Phase:                     phase,
		UndeployedChanges:         a.Status.UndeployedChanges,
		UndeployedChangesApplying: a.Status.UndeployedChanges && a.Status.UndeployedChangesApplying,
		UndeployedChangesReason:   a.Status.UndeployedChangesReason,
		ServingImage:              serving,
		unsettled:                 unsettled,
		URL:                       url,
		PublicRoutingNotice:       publicRoutingNotice(a),
		// The contract-level derivation (types/v1alpha1) the operator's slug
		// Service answers — surfaced string and resolvable hostname cannot
		// drift (ADR041 D2/D4).
		InternalAddress:      a.InternalAddress(),
		Port:                 addressablePort(a),
		ConfiguredPort:       settingsPort(a),
		PortConfigured:       appv1alpha1.IsConfiguredPortMode(a.Spec.PortMode),
		PortDetected:         a.Spec.InternallyAddressable() && a.SavedPortDetected(),
		OpenPorts:            serverPorts(a.OpenPorts()),
		ImagePorts:           a.Spec.HasImagePorts(),
		URLs:                 urls,
		VerifiedDomains:      verifiedDomains(urls),
		Image:                store.PublicImageRef(a.Status.Image),
		SourceImage:          store.RenderImagePath(a.Spec.Image),
		RegistryCredentialID: clonePtr(a.Spec.RegistryCredentialID),
		Runtime:              core.EffectiveRuntime(a.Spec, svcType),
		BuildCommand:         buildCommand,
		StartCommand:         a.Spec.StartCommand,
		Builder:              builder,
		Replicas:             a.Spec.Replicas,
		RunningInstances:     runningInstances(a, svcType),
		Suspended:            a.Spec.Suspended,
		BillingSuspension:    billingSuspension(a),
		BillingEnforced:      a.Annotations[core.AnnotBillingEnforcement] != "",
		CrashLoopSuspended:   a.Annotations[core.AnnotCrashLoopSuspended] != "",
		UserSuspended:        a.UserSuspended(),
		ResumeRolling:        a.ResumeRolling(),
		Schedule:             a.Spec.Schedule,
		Command:              cronCommand(a.Spec),
		Runs:                 cronRunViews(cronRunsOf(a, now)),
		LastSuccessfulRunAt:  lastSuccessfulCronRunAt(a.Status),
		Plan:                 plan,
		RunningPlan:          runningPlan,
		Revision:             a.Status.ActiveRevision,
		CreatedAt:            created,
		UpdatedAt:            resourcemeta.UpdatedAt(a),
		OwnerID:              a.Labels[core.LabelTenant],
		ProjectID:            a.Labels[core.LabelProject],
		EnvironmentID:        ids.EnvironmentPublicID(a.Labels[core.LabelEnvironment]),
		BlueprintID:          ids.BlueprintPublicID(a.Labels[core.LabelBlueprint]),
		RootDir:              viewRootDir(a.Spec),
		DockerfilePath:       dockerfilePath,
		DockerContext:        viewDockerContext(a.Spec),
		// Redact any legacy embedded userinfo before the URL reaches a viewer
		// (round-6 #13); create/update now reject such URLs outright.
		Repo: store.RedactRepoURL(a.Spec.Repo),
		// A branch is the build-from-git source and is meaningless without a
		// repo, which is what AppView.Branch already documents ("empty for an
		// image-backed App"). The CRD defaults spec.branch to main regardless,
		// so a prebuilt-image or build-source-linked service used to READ BACK
		// branch:"main" that create/update then refused (prebuiltImageSourceFields
		// and w32/110's next.repo == "" rule), breaking `services create --from`
		// and read-back/write parity (w9/069, w34-routine/017).
		// Same class as w9/068: never publish a value the write side rejects.
		Branch:            imageBackedBranch(a),
		BuildFilter:       buildFilter,
		BuildSourceID:     core.BuildSourceIDOf(a),
		Autoscaling:       asView,
		Disk:              serviceDiskView(a.Spec.Disk),
		LinkedEnvGroupIDs: linkedEnvGroupIDs(a),
		// Like Branch: an image service stored with auto-deploy on (writable
		// before w4/418) has no repository to watch, and create refuses it.
		AutoDeploy:                  imageBackedAutoDeploy(a.Spec),
		AutoDeployTrigger:           renderAutoDeployTrigger(a.Spec),
		AutoDeployDisabledReason:    core.AutoDeployDisabledReason(a),
		NotifyOnFail:                notifyOnFail,
		NotificationsToSend:         policy,
		PreviewNotificationsEnabled: previewNotificationsEnabled(a.Spec),
		RenderSubdomainPolicy:       subdomainPolicy,
		// A path stored on a private service before w8/406 has no effect and
		// is not read back: Render's private-service schema has no such field.
		HealthCheckPath: a.Spec.HTTPHealthCheckPath(),
		MaxShutdownDelaySeconds: effectiveMaxShutdownDelaySeconds(
			svcType, a.Spec.ShutdownDelaySeconds(),
		),
		PreDeployCommand:  a.Spec.PreDeployCommand,
		InitialDeployHook: a.Annotations[initialDeployHookAnnotation],
		PublishPath:       a.Spec.PublishPath,
		Routes:            staticRouteViews(a.Spec.Routes),
		Headers:           staticHeaderViews(a.Spec.Headers),
		IPAllowList:       serviceAllowList(a.Spec),
		MaintenanceMode:   maintenanceModeView(a.Spec.MaintenanceMode),
	}
}

func (s *Service) view(a *appv1alpha1.App) AppView {
	v := viewAt(a, s.Now())
	v.NextRunAt = s.nextCronRunAt(a)
	// Don't synthesize the pending intent URL for a deleting App — its host is
	// being torn down, so the derived URL would be as dead as the withdrawn
	// status.URL that view() already blanks (w3/m81).
	if v.URL == "" && a.DeletionTimestamp.IsZero() {
		v.URL = s.pendingPublicURL(a)
	}
	v.DashboardURL = s.Metadata.DashboardURL(resourcemeta.ServiceDashboardRoute(v.Type), v.ID)
	v.Region = resourcemeta.ResourceRegion(a)
	v.DataCenter = resourcemeta.ResourceDataCenter(a)
	if host := core.AdvertisedSSHHost(s.SSHHost); host != "" && sshEligible(v) && ids.IsServiceID(v.ID) {
		v.SSHAddress = v.ID + "@" + host
	}
	return v
}

// SSHAddressGauge is bex_api_ssh_address_advertised: 1 while view gives
// eligible services an sshAddress, 0 while none can carry one. Production
// lost BEX_SSH_HOST in the 2026-12-18 rebuild and every paid service's Shell
// read unavailable while the gateway answered (w3-routine/252);
// SSHAddressNotAdvertised pages on 0.
func (s *Service) SSHAddressGauge() prometheus.GaugeFunc {
	return prometheus.NewGaugeFunc(prometheus.GaugeOpts{
		Namespace: "bex", Subsystem: "api", Name: "ssh_address_advertised",
		Help: "1 while bex-api gives paid web services, private services and background workers serviceDetails.sshAddress (BEX_SSH_HOST is a DNS name and the SSH key store is wired); 0 while no service can carry one.",
	}, func() float64 {
		if core.AdvertisedSSHHost(s.SSHHost) == "" {
			return 0
		}
		return 1
	})
}

// pendingPublicURL derives the URL the operator will serve a public service at
// before the first successful deploy has materialized status.url — Render shows
// a service's URL from the moment it's created (w5/m48/t003), so the API's url
// field must not wait for a publish. The layer decision is deliberate: the CR's
// status stays the operator's observed truth (what is actually served), while
// the API projects the deterministic intent — the same host the operator's
// status derivation will pick, via the one precedence rule on the CRD contract
// (types.AppSpec.EffectiveHosts). Only web_service and static_site carry a
// public URL. Returns "" when no public host is derivable (e.g. the platform
// subdomain is disabled and no custom host is set, or BEX_BASE_DOMAIN is unset).
func (s *Service) pendingPublicURL(a *appv1alpha1.App) string {
	if !a.Spec.PubliclyRoutable() {
		return ""
	}
	if host := appv1alpha1.PublicURLHost(a.Spec.EffectiveHosts(a.Name, s.BaseDomain)); host != "" {
		return "https://" + host
	}
	return ""
}

// publicRoutingNotice surfaces the operator's PublicRouting condition when it
// reports that an exposed service has no public address. The operator sets it
// only for services meant to carry a public URL and never for a state the owner
// chose (a worker, a private service, or renderSubdomainPolicy: disabled), so
// this needs no second policy — reproducing that judgement here would be a
// place for the two to drift.
func publicRoutingNotice(a *appv1alpha1.App) string {
	c := meta.FindStatusCondition(a.Status.Conditions, appv1alpha1.ConditionPublicRouting)
	if c == nil || c.Status != metav1.ConditionFalse {
		return ""
	}
	return c.Message
}

// Suspenders is Render's suspenders array for v: every holder of its
// suspension (core.SuspendersFor), the one REST, GraphQL and MCP report.
func (v AppView) Suspenders() []string {
	return core.SuspendersFor(v.Suspended, v.UserSuspended, v.BillingSuspension != "" || v.BillingEnforced, v.CrashLoopSuspended)
}

// verifiedDomains is Render's Server.verifiedDomains for a service's public
// URLs: the hosts it serves, its platform subdomain and verified custom
// domains, in the URLs' order. An internal address is no domain.
func verifiedDomains(urls []string) []string {
	domains := make([]string, 0, len(urls))
	for _, u := range urls {
		if host, ok := strings.CutPrefix(u, "https://"); ok && host != "" {
			domains = append(domains, host)
		}
	}
	return domains
}

func publicID(a *appv1alpha1.App) string {
	if appID := a.Labels[core.LabelAppID]; appID != "" {
		return appID
	}
	return core.AppPublicName(a)
}

// sshTypeHasInstances: the service kinds a shell or SSH session can attach to.
func sshTypeHasInstances(t string) bool {
	switch t {
	case appv1alpha1.TypeWebService, appv1alpha1.TypePrivateService, appv1alpha1.TypeBackgroundWorker:
		return true
	default:
		return false
	}
}

// sshPaidPlan: Render only offers SSH on paid services. A missing/unknown plan
// is ineligible instead of accidentally turning an unclassified service into a
// paid one.
func sshPaidPlan(plan string) bool {
	p, known := tiers.Compute.ByRenderPlan(plan)
	return known && p.ID != "free"
}

// sshEligible judges the plan the service's instances run (RunningPlan,
// App.RunningTier), not a plan saved for the next deploy: Shell and SSH attach
// to the running instance, and Render's plan "does not change until the first
// successful deploy after you update it" (w5/m928).
func sshEligible(v AppView) bool {
	return !v.Suspended && sshPaidPlan(v.RunningPlan) && sshTypeHasInstances(v.Type)
}

// Shell refusal reasons: a stable code for each runtime gate that refuses a
// shell, so a transport can name why a live session ended without parsing the
// sentence (w4/m352). Each is reachable only after the caller passed
// authorization, so naming it discloses no more than their own
// GET /v1/services/{id} would.
const (
	ShellRefusalSuspended    = "suspended"
	ShellRefusalIneligible   = "ineligible"
	ShellRefusalInstanceGone = "instance_gone"
	ShellRefusalStartFailed  = "start_failed"
)

// ShellRefusal is a runtime-gate refusal of a shell or SSH session. It wraps
// the same 409/404 error the API returns, so status mapping and the message
// are unchanged; Reason is one of the ShellRefusal* codes.
type ShellRefusal struct {
	Reason string
	err    error
}

func (e *ShellRefusal) Error() string { return e.err.Error() }
func (e *ShellRefusal) Unwrap() error { return e.err }

func shellRefusal(reason string, err error) error {
	return &ShellRefusal{Reason: reason, err: err}
}

// sshSessionReady is the shared runtime gate both pods/exec transports
// (ResolveSSHSession's native SSH and CreateShellSession's browser shell)
// apply on top of sshEligible: the service must have a live release — an
// active revision and its image — before a session can target one of its pods.
//
// The App phase is deliberately not consulted (w4/m352): it tracks the LATEST
// deploy, Building or Deploying while one runs, while ActiveRevision and
// Status.Image keep describing the release still serving. Render keeps a
// zero-downtime deploy's old instance up until the new one is healthy, and its
// shell attaches to that running instance; readySSHInstances then admits only
// Ready pods of the serving release, so build and pre-deploy pods and a new
// revision's pods are never targets, and a session lives until its pod stops.
//
// Every refusal stays a 409 but names its own blocker, so a client can tell
// which remedy applies (w4/506). The type is checked before the plan because a
// static site or cron job is not helped by a paid plan. The plan is the one the
// instances run (sshEligible): a Free-running service with a paid plan saved
// is told to deploy it (w5/m928).
func sshSessionReady(v AppView) error { return sessionReady(v, sshTypeHasInstances(v.Type)) }

// cronShellReady is sshSessionReady for a cron job's temporary instance
// (w6/m1001): a cron job has no instances of its own, so only its type and
// the same suspension, plan and live-release gates apply.
func cronShellReady(v AppView) error { return sessionReady(v, v.Type == appv1alpha1.TypeCronJob) }

func sessionReady(v AppView, typeOK bool) error {
	switch {
	case v.Suspended:
		return shellRefusal(ShellRefusalSuspended, fmt.Errorf("%w: shell access is unavailable while the service is suspended; resume it first", core.ErrConflict))
	case !typeOK:
		return shellRefusal(ShellRefusalIneligible, fmt.Errorf("%w: shell access is available for web services, private services and background workers", core.ErrConflict))
	case !sshPaidPlan(v.RunningPlan) && sshPaidPlan(v.Plan):
		return shellRefusal(ShellRefusalIneligible, fmt.Errorf("%w: shell access needs a paid compute plan; deploy the saved %s plan first", core.ErrConflict, v.Plan))
	case !sshPaidPlan(v.RunningPlan):
		return shellRefusal(ShellRefusalIneligible, fmt.Errorf("%w: shell access needs a paid compute plan; Free services have no SSH or shell", core.ErrConflict))
	case v.Revision == "" || v.Image == "":
		return shellRefusal(ShellRefusalInstanceGone, fmt.Errorf("%w: the service has no live deploy yet; deploy it first, or wait for a running deploy to go live", core.ErrConflict))
	}
	return nil
}

// cronRunAckWindow bounds how long an acknowledged manual run absent from
// history is still taken to be on its way there: the operator writes the Job's
// history entry in the reconcile that acknowledges it, and evicting the
// current runAt's entry takes ten newer runs, far longer than this.
const cronRunAckWindow = 2 * time.Minute

// cronRunsOf is the run history every read serves (w4/m300): the operator's
// status.runs, plus the run a trigger acknowledged that has not reached it yet
// (pending, or canceled once spec.cancelRun names it), plus a run canceled or
// replaced before its Job existed that the operator has not recorded yet.
// Render's POST /cron-jobs/{id}/runs answers the run, so it must be readable,
// cancellable and accounted for from that moment.
func cronRunsOf(a *appv1alpha1.App, now time.Time) []appv1alpha1.CronRun {
	pendingCancels := appv1alpha1.PendingCronRunCancellations(a.Spec)
	var cancelByName map[string]appv1alpha1.CronRunCancellation
	if len(pendingCancels) > 0 {
		cancelByName = make(map[string]appv1alpha1.CronRunCancellation, len(pendingCancels))
		for _, c := range pendingCancels {
			cancelByName[c.Name] = c
		}
	}

	runs := a.Status.Runs
	copied := false
	if len(cancelByName) > 0 {
		for i, run := range runs {
			if appv1alpha1.CronRunStatusTerminal(run.Status) {
				continue
			}
			if c, ok := cancelByName[run.Name]; ok {
				if !copied {
					runs = slices.Clone(runs)
					copied = true
				}
				runs[i].Status = appv1alpha1.CronRunCanceled
				runs[i].FinishedAt = c.RequestedAt
			}
		}
	}

	known := func(name string) bool {
		return slices.ContainsFunc(runs, func(run appv1alpha1.CronRun) bool { return run.Name == name })
	}
	var synthetic []appv1alpha1.CronRun
	// Walk newest-first so multiple unmaterialized cancellations match
	// status.runs's newest-first order.
	for i := len(pendingCancels) - 1; i >= 0; i-- {
		c := pendingCancels[i]
		if c.Unmaterialized && !known(c.Name) && recentRFC3339(c.RequestedAt, now) && !appv1alpha1.CronRunCancelRecorded(a.Status, c) {
			synthetic = append(synthetic, appv1alpha1.CronRun{Name: c.Name, Status: appv1alpha1.CronRunCanceled, FinishedAt: c.RequestedAt})
		}
	}
	if a.Spec.RunAt != "" && releaseServed(a) {
		name := appv1alpha1.ManualCronRunJobName(a.Name, a.Spec.RunAt)
		pendingWindow := a.Status.ManualRunHandledAt != a.Spec.RunAt || recentRFC3339(a.Spec.RunAt, now)
		recordedCancel := false
		if c, ok := cancelByName[name]; ok && c.Unmaterialized && appv1alpha1.CronRunCancelRecorded(a.Status, c) {
			recordedCancel = true
		}
		if !known(name) && pendingWindow && !recordedCancel && !slices.ContainsFunc(synthetic, func(run appv1alpha1.CronRun) bool { return run.Name == name }) {
			run := appv1alpha1.CronRun{Name: name, Status: appv1alpha1.CronRunRunning}
			if c, ok := cancelByName[name]; ok {
				run.Status, run.FinishedAt = appv1alpha1.CronRunCanceled, c.RequestedAt
			}
			synthetic = append([]appv1alpha1.CronRun{run}, synthetic...)
		}
	}
	if len(synthetic) == 0 {
		return runs
	}
	return append(synthetic, runs...)
}

// recordPendingCronCancel merges cancel into a.Spec.CancelRuns (preserving
// unacknowledged prior intents) while pruning settled/stale entries and capping
// to MaxCronRunCancellations, and mirrors the newest intent onto legacy
// a.Spec.CancelRun for rolling compatibility with older operators (w22/m847).
func recordPendingCronCancel(a *appv1alpha1.App, cancel *appv1alpha1.CronRunCancellation, now time.Time) {
	if cancel == nil || cancel.Name == "" {
		return
	}
	statusByName := make(map[string]appv1alpha1.CronRun, len(a.Status.Runs))
	for _, run := range a.Status.Runs {
		statusByName[run.Name] = run
	}
	prior := appv1alpha1.PendingCronRunCancellations(a.Spec)
	out := make([]appv1alpha1.CronRunCancellation, 0, len(prior)+1)
	for _, c := range prior {
		if c.Name == cancel.Name {
			continue
		}
		run, known := statusByName[c.Name]
		switch {
		case known && (run.Status == appv1alpha1.CronRunSucceeded || run.Status == appv1alpha1.CronRunFailed):
			continue
		case c.Unmaterialized && appv1alpha1.CronRunCancelRecorded(a.Status, c):
			continue
		case known && run.Status == appv1alpha1.CronRunCanceled && !recentRFC3339(c.RequestedAt, now):
			continue
		case !known && !recentRFC3339(c.RequestedAt, now):
			continue
		}
		out = append(out, c)
	}
	out = append(out, *cancel)
	// Enforce MaxCronRunCancellations while preferring to keep materialized
	// cancellations (active Jobs) over older unmaterialized bursts.
	for len(out) > appv1alpha1.MaxCronRunCancellations {
		drop := 0
		for i := 0; i < len(out)-1; i++ {
			if out[i].Unmaterialized {
				drop = i
				break
			}
		}
		out = slices.Delete(out, drop, drop+1)
	}
	a.Spec.CancelRuns = out
	legacy := *cancel
	a.Spec.CancelRun = &legacy
}

// unmaterializedRun reports a run the operator has not recorded yet: its
// cancellation must say so, or a run whose Job never existed is lost.
func unmaterializedRun(a *appv1alpha1.App, name string) bool {
	return !slices.ContainsFunc(a.Status.Runs, func(run appv1alpha1.CronRun) bool { return run.Name == name })
}

// cronRunCancel is the spec.cancelRun intent that cancels a's run name, asked
// for at at (RFC3339Nano).
func cronRunCancel(a *appv1alpha1.App, name, at string) *appv1alpha1.CronRunCancellation {
	return &appv1alpha1.CronRunCancellation{Name: name, RequestedAt: at, Unmaterialized: unmaterializedRun(a, name)}
}

func recentRFC3339(at string, now time.Time) bool {
	t, err := time.Parse(time.RFC3339Nano, at)
	return err == nil && now.Sub(t) < cronRunAckWindow
}

// cronRunViews projects the CR's status run history onto the neutral view shape.
func cronRunViews(runs []appv1alpha1.CronRun) []CronRunView {
	if len(runs) == 0 {
		return nil
	}
	out := make([]CronRunView, len(runs))
	for i, r := range runs {
		out[i] = cronRunView(r)
	}
	return out
}

func cronRunView(r appv1alpha1.CronRun) CronRunView {
	return CronRunView{
		ID:         ids.Derive(ids.CronRun, r.Name),
		Name:       r.Name,
		StartedAt:  r.EffectiveStartedAt(),
		FinishedAt: r.FinishedAt,
		Status:     renderCronRunStatus(r.Status),
	}
}

// The Render-facing cron-run status vocabulary (CronRunView.Status), produced
// only by renderCronRunStatus and the cancel/trigger verbs.
const (
	cronRunPending      = "pending"
	cronRunSuccessful   = "successful"
	cronRunUnsuccessful = "unsuccessful"
	cronRunCanceled     = "canceled"
)

func renderCronRunStatus(status string) string {
	switch strings.ToLower(status) {
	case "succeeded", cronRunSuccessful:
		return cronRunSuccessful
	case "failed", cronRunUnsuccessful:
		return cronRunUnsuccessful
	case cronRunCanceled, "cancelled":
		return cronRunCanceled
	default:
		return cronRunPending
	}
}

// lastSuccessfulCronRunAt is the operator's durable status.lastSuccessfulRunAt,
// which outlives the ten-run history (w3/m366), or the newest success still in
// status.runs when that is newer (an operator from before the field).
func lastSuccessfulCronRunAt(st appv1alpha1.AppStatus) string {
	return appv1alpha1.NewestSuccessfulRunAt(st.LastSuccessfulRunAt, st.Runs)
}

// nextCronRunAt computes a cron_job's next scheduled fire time (RFC3339 UTC)
// from spec.schedule, using the same parser the Kubernetes CronJob controller
// evaluates the schedule with (cron.ParseStandard) so the projection matches
// what the cluster will actually do. A bex extension — Render exposes no
// next-run field. Empty for a non-cron service, a suspended cron (the CronJob
// is paused, so there is no next run), an empty schedule, or one that does not
// parse (which the create/update validation already refuses, but a legacy or
// hand-edited App could still carry).
func (s *Service) nextCronRunAt(a *appv1alpha1.App) string {
	if effectiveType(a.Spec.Type) != appv1alpha1.TypeCronJob || a.Spec.Suspended {
		return ""
	}
	sched, err := cron.ParseStandard(strings.TrimSpace(a.Spec.Schedule))
	if err != nil {
		return ""
	}
	next := sched.Next(s.Now().UTC())
	if next.IsZero() {
		// A schedule with no matching date (Feb 31): no next run, not Go's
		// zero time rendered as "now" (w4/197) — legacy Apps may still carry one.
		return ""
	}
	return next.UTC().Format(time.RFC3339)
}

// List returns the caller's Apps, optionally narrowed to a single owning
// workspace via ownerID — Render's `ownerId` list-filter contract (w6/m2/t004).
// ownerID == "" is the caller's own resolved tenant: with the store on, only
// its projected Apps (labeled core.LabelTenant=<id>) are visible, and a caller
// with no resolvable tenant sees an empty list rather than an unfiltered one;
// store off lists every App in the namespace, as before. A non-empty ownerID
// names the workspace to list (core.WithWorkspace), authorized+membership-
// checked by the same resolveWorkspace mechanism every other verb uses
// (w6/m17 — previously an OpenFGA-only AuthorizeOn check with no IsMember,
// weaker than the resource-scoped gates) — so a caller who belongs to more
// than one workspace can pick one (an ownerId the caller can't access, or
// isn't a MEMBER of, is ErrForbidden), the same override Render's real API
// supports for a multi-workspace key.
func (s *Service) List(ctx context.Context, ownerID string) ([]AppView, error) {
	ctx = core.WithWorkspace(ctx, ownerID)
	if err := s.Authorize(ctx, core.RelCanView); err != nil {
		return nil, err
	}
	// Resolve the workspace this list targets — the one named by ownerID or, when
	// unnamed, the caller's own — BEFORE picking the namespace: with per-tenant
	// namespaces (ADR043) each workspace's Apps live in AppNamespace(tenantID), so
	// the list must be scoped there, not the shared s.Namespace.
	tenantID := ownerID
	if tenantID == "" && s.Workspace != nil {
		t, ok := s.Tenant(ctx)
		if !ok {
			return []AppView{}, nil
		}
		tenantID = t
	}
	opts := []client.ListOption{client.InNamespace(s.AppNamespace(tenantID))}
	if tenantID != "" {
		opts = append(opts, client.MatchingLabels{core.LabelTenant: tenantID})
	}
	var list appv1alpha1.AppList
	if err := s.Client.List(ctx, &list, opts...); err != nil {
		return nil, err
	}
	return s.readViews(ctx, core.ServiceApps(list.Items))
}

// ServiceRegions maps each of tenantID's services to the Render region it
// reads back (resourcemeta.ResourceRegion), for a project or environment
// logs and metrics scope (w8/426, projects.ServiceRegionIndex). It is
// authorized as List is, on the workspace it names, as the scope's
// ListPostgres and ListKeyValues are.
func (s *Service) ServiceRegions(ctx context.Context, tenantID string) (map[string]string, error) {
	ctx = core.WithWorkspace(ctx, tenantID)
	if err := s.Authorize(ctx, core.RelCanView); err != nil {
		return nil, err
	}
	var list appv1alpha1.AppList
	if err := s.Client.List(ctx, &list, client.InNamespace(s.AppNamespace(tenantID)),
		client.MatchingLabels{core.LabelTenant: tenantID}); err != nil {
		return nil, err
	}
	services := core.ServiceApps(list.Items)
	regions := make(map[string]string, len(services))
	for i := range services {
		if core.IsRegionlessApp(&services[i]) {
			continue
		}
		regions[core.AppPublicID(&services[i])] = resourcemeta.ResourceRegion(&services[i])
	}
	return regions, nil
}

// InstanceType is the display-shaped projection of one lego/types/tiers
// compute tier — the bex extension backing the dashboard's plan picker.
// Render's own dashboard hardcodes its instance-type list (no public REST/MCP
// equivalent exists to mirror byte-for-byte), so this is new surface, not a
// captured-live shape; ID is Render's plan spelling (what SetPlan accepts),
// matching the picker's other fields.
type InstanceType struct {
	ID string
	// PlanID is Render's spec-based plan ID ("0.5c-512mb" for starter), shown
	// beside the legacy name since Render's 2026-08-26 plan rename (w6/m483).
	PlanID     string
	Name       string
	CPU        string
	Memory     string
	MonthlyUSD string
	// USDPerMinute is the rate per minute of run time, a cron job's price:
	// it is billed per second only while a run executes (w4/546).
	USDPerMinute string
	// Available is false for a paused tier (w2/m250): listed so a service
	// already on it still renders, but refused as a new selection.
	Available bool
	// UnavailableReason is the refusal's customer-facing message, "" when
	// Available.
	UnavailableReason string
}

// InstanceTypes lists every tier in the shared compute catalog, in ladder
// order — never a hardcoded copy (the ladder already existed in three such
// copies before w1/m8 collapsed them; the dashboard must not become a fourth).
func (s *Service) InstanceTypes(ctx context.Context) ([]InstanceType, error) {
	if err := s.Authorize(ctx, core.RelCanView); err != nil {
		return nil, err
	}
	ids := tiers.Compute.IDs()
	out := make([]InstanceType, len(ids))
	for i, id := range ids {
		t, _ := tiers.Compute.ByID(id)
		monthlyUSD, _ := pricing.Default.InstanceMonthlyUSD(id, store.ResourceKindService)
		perMinute, _ := pricing.Default.InstanceUSDPerMinute(id, store.ResourceKindService)
		reason := pausedTierMessage(id)
		out[i] = InstanceType{
			ID: t.RenderPlan, PlanID: tiers.ComputeSpecID(id), Name: tierDisplayName(id), CPU: t.CPU,
			Memory: t.Memory, MonthlyUSD: monthlyUSD, USDPerMinute: perMinute,
			Available: reason == "", UnavailableReason: reason,
		}
	}
	return out, nil
}

// tierDisplayName turns a hyphenated tier id into Render's display spelling,
// e.g. "pro-plus" -> "Pro Plus" (matches the names captured live from
// Render's plan picker: Free, Starter, Standard, Pro, Pro Plus, Pro Max, Pro Ultra).
func tierDisplayName(id string) string {
	words := strings.Split(id, "-")
	for i, w := range words {
		if w == "" {
			continue
		}
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	return strings.Join(words, " ")
}

// Get returns one App, or core.ErrNotFound. With the store on, a cross-tenant
// Get is core.ErrForbidden (the App exists, the caller just doesn't own it) —
// not ErrNotFound, matching the existing error convention — enforced by the
// shared GetApp, not a re-check here. A deleting App is ErrNotFound too
// (AuthorizeApp, w3/m81): the `terminating` quota counter (workspaceLimits,
// w6/m129) is the aggregate signal that cleanup is still in flight, and a stuck
// finalizer surfaces to operators as a DeletionStalled App condition
// (docs/ADR029 § Deletion and finalizer bound).
func (s *Service) Get(ctx context.Context, name string) (AppView, error) {
	a, err := s.AuthorizeApp(ctx, core.RelCanView, name)
	if err != nil {
		return AppView{}, err
	}
	views, err := s.readViews(ctx, []appv1alpha1.App{*a})
	if err != nil {
		return AppView{}, err
	}
	if len(views) == 0 {
		return AppView{}, core.ErrServiceNotFound
	}
	v := views[0]
	// Push deliverability is computed HERE and nowhere else (w6/m99): this one
	// verb backs REST GET /v1/services/{id}, GraphQL server(id)/service(id), and
	// MCP get_service, so all three agree — while List and the projections
	// mutations and previews return, which the field is no part of the contract
	// for, keep paying nothing for a lookup that costs GitHub round-trips.
	v.PushDeliveryMethod = s.pushDeliveryMethod(ctx, a)
	v.RepoAccessLost = repoAccessLost(a, v.PushDeliveryMethod)
	v.IPAllowListProxiedDomains = s.allowListProxiedDomains(ctx, a)
	// A cron job's nested runs name their actors here too (w4/631), so
	// GraphQL service(id).runs agrees with cronJobRuns; List leaves them out.
	v.Runs = s.withCronRunActors(ctx, a.Labels[store.LabelAppID], v.Runs)
	return v, nil
}

// writtenView reads service name back for a verb that wrote it through another
// one. A token without bex.read would read Get's 403 for a change that is
// already live (w36/037), so it is asked for verb's own relation and answered
// what the other writes answer: the view without what Get adds.
func (s *Service) writtenView(ctx context.Context, verb, relation, name string) (AppView, error) {
	if id, _ := core.IdentityFrom(ctx); id.RequireCapability(core.RelCanView) == nil {
		return s.Get(ctx, name)
	}
	a, err := s.AuthorizeAppAs(core.WithDeferredAllowedWriteAudit(ctx), verb, relation, name)
	if err != nil {
		return AppView{}, err
	}
	return s.view(a), nil
}

// ListInstances projects a long-running App's live replica Pods into Render's
// service-instance contract. Authorization and App resolution happen before
// the Pod list, against the App's own workspace through AuthorizeApp.
//
// Inclusion policy is explicit:
//   - Pending, Running, and Unknown Pods are included, so both active sides of
//     a Deployment rollout remain observable while Kubernetes converges.
//   - terminating Pods and terminal Succeeded/Failed Pods are excluded.
//   - cron_job and static_site Apps return no service instances; their Job Pods
//     or shared static server are not replicas of the service.
//   - suspended and observed-Hibernated Apps return [] immediately, even during
//     the short interval before Kubernetes finishes deleting old Pods. The
//     latter includes auto-sleep's scale-to-zero state.
func (s *Service) ListInstances(ctx context.Context, name string) ([]ServiceInstanceView, error) {
	_, instances, err := s.listInstances(ctx, name)
	if err != nil {
		return nil, err
	}
	out := make([]ServiceInstanceView, len(instances))
	for i, instance := range instances {
		out[i] = ServiceInstanceView{ID: instance.ID, CreatedAt: instance.CreatedAt, Status: strings.ToUpper(instance.Status), Ready: instance.Ready}
	}
	return out, nil
}

// ListInstanceDeploys is ListInstances with each instance's deploy and status
// (w1/m661), and whether a shell opens on it (w1/m691): GraphQL's
// serviceInstances. The deploy is the row of the release generation the pod's
// revision label names; a release no deploy row records answers no deploy
// rather than a guess. DeployID is withheld (without querying the deploy
// store) when the caller lacks RelCanViewActivity (Billing) or the
// core.KeyDeploysView scoped API-key grant (w33/m1049).
func (s *Service) ListInstanceDeploys(ctx context.Context, name string) ([]ServiceInstanceDeployView, error) {
	a, instances, err := s.listInstances(ctx, name)
	if err != nil {
		return nil, err
	}
	if len(instances) == 0 || s.Store == nil {
		return instances, nil
	}
	workspace := cmp.Or(a.Labels[core.LabelTenant], s.WorkspaceOrDefault(ctx))
	if !s.CanDecisionOn(ctx, core.RelCanViewActivity, core.WorkspaceObject(workspace)).Allowed() {
		return instances, nil
	}
	if granted, err := s.KeyGrantAllows(ctx, core.KeyDeploysView); err != nil || !granted {
		return instances, nil
	}
	deploys := map[string]string{}
	for i := range instances {
		revision := instances[i].revision
		deployID, known := deploys[revision]
		if !known {
			if deployID, err = s.releaseDeployID(ctx, a, revision); err != nil {
				return nil, err
			}
			deploys[revision] = deployID
		}
		instances[i].DeployID = deployID
	}
	return instances, nil
}

// releaseDeployID is the deploy row of the release revision names, "" when it
// names no release generation or no row records one: an environment group
// link re-rolls a release without a deploy (w2/m94).
func (s *Service) releaseDeployID(ctx context.Context, a *appv1alpha1.App, revision string) (string, error) {
	generation, ok := appv1alpha1.RevisionGeneration(revision)
	appID := a.Labels[core.LabelAppID]
	if !ok || appID == "" || s.Store == nil {
		return "", nil
	}
	return s.Store.DeployIDByGeneration(ctx, appID, generation)
}

// listInstances authorizes name and lists its instances newest first, under
// ListInstances' inclusion policy.
func (s *Service) listInstances(ctx context.Context, name string) (*appv1alpha1.App, []ServiceInstanceDeployView, error) {
	a, err := s.AuthorizeApp(ctx, core.RelCanView, name)
	if err != nil {
		return nil, nil, err
	}

	out := make([]ServiceInstanceDeployView, 0)
	serviceType := effectiveType(a.Spec.Type)
	if a.Spec.Suspended || a.Status.Phase == appv1alpha1.PhaseHibernated {
		return a, out, nil
	}
	switch serviceType {
	case appv1alpha1.TypeWebService, appv1alpha1.TypePrivateService, appv1alpha1.TypeBackgroundWorker:
		// These are the Deployment-backed service types.
	default:
		return a, out, nil
	}

	pods, err := s.OwnAppPods(ctx, a)
	if err != nil {
		return nil, nil, err
	}
	instanceIDs := listedInstanceIDs(publicID(a), pods)
	for i := range pods {
		pod := &pods[i]
		if !listedPod(pod) {
			continue
		}
		out = append(out, ServiceInstanceDeployView{
			ID:           instanceIDs[pod.Name],
			CreatedAt:    pod.CreationTimestamp.Time,
			Status:       instanceStatus(pod),
			Ready:        podReady(pod),
			AcceptsShell: readyCurrentAppPod(pod, a.Status.Image, a.Status.ActiveRevision),
			revision:     pod.Labels[core.PodLabelRevision],
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return a, out, nil
}

// listedPod reports whether ListInstances lists pod: not terminating, and not
// in a terminal phase.
func listedPod(pod *corev1.Pod) bool {
	return pod.DeletionTimestamp == nil && pod.Status.Phase != corev1.PodSucceeded && pod.Status.Phase != corev1.PodFailed
}

// listedInstanceIDs names the pods ListInstances lists (w4/m736): each gets
// its 5-character id, lengthened only where two of them collide. The SSH
// targets take their ids from the same set, so the listing and the gateway
// name one pod alike.
func listedInstanceIDs(serviceID string, pods []corev1.Pod) map[string]string {
	names := make([]string, 0, len(pods))
	for i := range pods {
		if listedPod(&pods[i]) {
			names = append(names, pods[i].Name)
		}
	}
	return ids.ServiceInstanceIDs(serviceID, names)
}

// instanceStatus is a pod's status in Render's instance vocabulary, whose five
// values are Kubernetes' pod phases, in lower case. An instance runs once it
// is Ready: one still starting or failing its health check (a crash-looping
// container keeps its pod's phase Running) is pending, so a deploy's Scaling
// count grows as its instances start serving. A phase Kubernetes has not
// reported is unknown.
func instanceStatus(pod *corev1.Pod) string {
	switch phase := pod.Status.Phase; phase {
	case corev1.PodRunning:
		if podReady(pod) {
			return "running"
		}
		return "pending"
	case corev1.PodPending, corev1.PodSucceeded, corev1.PodFailed:
		return strings.ToLower(string(phase))
	default:
		return "unknown"
	}
}

// podReady reports Kubernetes' Ready condition: every container is up and
// passing its readiness probe.
func podReady(pod *corev1.Pod) bool {
	for _, condition := range pod.Status.Conditions {
		if condition.Type == corev1.PodReady {
			return condition.Status == corev1.ConditionTrue
		}
	}
	return false
}

// SSHInstanceTarget is one Ready pod selected for an interactive session.
// PodName remains internal; ID is the Render-compatible public instance id.
type SSHInstanceTarget struct {
	ID        string
	CreatedAt string
	ServiceID string
	OwnerID   string
	Namespace string
	PodName   string
	Container string
	// podUID is retained only so ResolveSSHSession can accept pre-m87
	// UID-derived selectors; it is never serialized on the wire.
	podUID string
	// Sandbox marks an agent-session sandbox target (ADR054): the transport then
	// permits Zed's multi-channel remoting, which stays banned for ordinary
	// App-instance (srv-…) targets, and answers `sftp` with the sandbox
	// image's sftp-server rather than bex's ssh-helper (w6/m996). Resolved
	// server-side (never from caller input) by the agent-session SSH resolver.
	Sandbox bool `json:"Sandbox,omitempty"`
	// Ephemeral marks an ephemeral shell instance (w6/m1000): ID is then the
	// username that selected it (`<shellId>.<serviceId>`), PodName its pod,
	// and the gateway deletes the instance when the connection ends
	// (EndEphemeralShell).
	Ephemeral bool `json:"Ephemeral,omitempty"`
	// HostedSandbox marks a /v1/sandboxes sandbox target (w8-routine/m991):
	// ID and ServiceID are its sbx- id. It gets one shell or command per
	// connection, in the directory its exec commands start in, no file
	// channel and no forward, never Sandbox's carve-outs. Set only by the
	// gateway's sandbox resolver from bex-api's answer, never from caller
	// input. SessionBound marks one an agent session owns, reached by its
	// sbx- id: its shell starts in /workspace and nothing holds it active.
	HostedSandbox bool `json:"HostedSandbox,omitempty"`
	SessionBound  bool `json:"SessionBound,omitempty"`
}

// ResolveSSHSession performs resource-scoped authorization and resolves a raw
// SSH username to a Ready instance. A bare service id picks a random Ready
// replica; a compound id returned by ListInstances targets that exact replica.
func (s *Service) ResolveSSHSession(ctx context.Context, username string) (SSHInstanceTarget, error) {
	serviceID, instanceID, parseErr := parseSSHUsername(username)
	shellID, shellService, ephemeral := parseShellUsername(username)
	if ephemeral {
		serviceID, instanceID, parseErr = shellService, "", nil
	}
	lookup := serviceID
	if parseErr != nil {
		// AuthorizeApp remains the first policy boundary even for a malformed
		// username, preserving the repository-wide 403-before-400/404 rule.
		lookup = strings.TrimSpace(username)
	}
	// SECURITY (codex round-4 #8): native SSH and the Browser Web Shell reach the
	// SAME pods/exec sink, so they must enforce the SAME relation. CreateShellSession
	// below requires can_view_sensitive because a shell is `printenv` on the pod's
	// env vars and mounted secrets; gating this transport on the weaker can_operate
	// let a contributor — who holds can_operate AND can_manage_ssh_keys — enroll a
	// key and walk around that boundary with `ssh`. The relation belongs to the sink,
	// not the transport.
	a, err := s.AuthorizeApp(ctx, core.RelCanViewSensitive, lookup)
	if err != nil {
		return SSHInstanceTarget{}, err
	}
	// codex round-7 F7: this resolver runs on the separately deployed gateway
	// and converts a verified credential (SSH key or browser ticket) into a NEW
	// hours-long pods/exec session, so the relation is re-asserted UNCACHED —
	// a member revoked on another replica within PositiveTTL must not open one
	// last shell off this gateway's stale cached positive (the agent-attach
	// revalidator's pattern, ADR057 #11).
	if err := s.AuthorizeAppFresh(ctx, core.RelCanViewSensitive, a); err != nil {
		return SSHInstanceTarget{}, err
	}
	// Render: shell access to a protected environment's service is an Admin's
	// (w8/193).
	if err := s.requireUnprotected(ctx, a, "shell"); err != nil {
		return SSHInstanceTarget{}, err
	}
	if parseErr != nil {
		return SSHInstanceTarget{}, parseErr
	}
	v := s.view(a)
	if ephemeral && v.Type == appv1alpha1.TypeCronJob {
		// A cron job's temporary instance is the Web Shell's alone: SSH to a
		// cron job stays unsupported, as on Render.
		if id, _ := core.IdentityFrom(ctx); id.Method != core.MethodShell {
			return SSHInstanceTarget{}, shellRefusal(ShellRefusalIneligible, fmt.Errorf("%w: shell access is available for web services, private services and background workers over SSH", core.ErrConflict))
		}
		if err := cronShellReady(v); err != nil {
			return SSHInstanceTarget{}, err
		}
		return s.resolveEphemeralShell(ctx, a, v, shellID)
	}
	if err := sshSessionReady(v); err != nil {
		return SSHInstanceTarget{}, err
	}
	if ephemeral {
		return s.resolveEphemeralShell(ctx, a, v, shellID)
	}
	targets, err := s.readySSHInstances(ctx, a, v)
	if err != nil {
		return SSHInstanceTarget{}, err
	}
	if instanceID == "" {
		if len(targets) == 0 {
			return SSHInstanceTarget{}, shellRefusal(ShellRefusalInstanceGone, fmt.Errorf("%w: service has no Ready instance", core.ErrConflict))
		}
		return targets[rand.IntN(len(targets))], nil
	}
	// The id the listing gives (target.ID), Render's slug and any longer
	// prefix of the 20-character id bex issued before w4/m736, the legacy
	// UID-derived id and a raw pod name all resolve through
	// MatchServiceInstance, over the serving release's Ready pods only.
	matched, ambiguous := uniqueSSHTarget(targets, func(t *SSHInstanceTarget) bool {
		return ids.MatchServiceInstance(instanceID, t.ServiceID, t.PodName, t.podUID)
	})
	if ambiguous {
		// Two pods sharing a legacy UID hash, or a short form that begins two
		// running instances' ids: never fall through to an arbitrary replica.
		return SSHInstanceTarget{}, core.ErrNotFound
	}
	if matched == nil {
		// After authorization: the requested replica is not a Ready pod of the
		// serving release (gone, or replaced by a newer live release).
		return SSHInstanceTarget{}, shellRefusal(ShellRefusalInstanceGone, core.ErrNotFound)
	}
	return *matched, nil
}

// uniqueSSHTarget returns the one target match accepts. ambiguous reports that
// more than one did, and then no target is returned.
func uniqueSSHTarget(targets []SSHInstanceTarget, match func(*SSHInstanceTarget) bool) (matched *SSHInstanceTarget, ambiguous bool) {
	for i := range targets {
		if !match(&targets[i]) {
			continue
		}
		if matched != nil {
			return nil, true
		}
		matched = &targets[i]
	}
	return matched, false
}

// shellTicketTTL bounds a Browser Web Shell exec ticket. It is short because
// the dashboard opens the gateway WebSocket immediately after minting it; a
// tight window limits the value of a leaked ticket and the single-use nonce
// makes reuse a no-op on a given gateway replica.
const shellTicketTTL = 90 * time.Second

// ShellKeyActions are what a bex API key's shell ticket names (w9/125): the
// actions its mint needs (the api package's apiActions), which the
// gateway then holds the shell to for as long as it runs. A shell reads
// every environment variable and secret file (printenv, /etc/secrets), so
// Services Read & write is not enough: it also needs Render's "View
// environment variables and secret files" (w33/m974).
var ShellKeyActions = []core.KeyAction{core.KeyServicesJobs, core.KeyServicesEnv}

// ShellSessionView is the minted exec ticket the dashboard terminal presents to
// the gateway WebSocket to open a Browser Web Shell (docs/ADR035-ssh.md
// § Browser Web Shell). It carries no terminal content and no SSH key.
type ShellSessionView struct {
	Ticket    string `json:"ticket"`
	URL       string `json:"url"`
	ExpiresAt string `json:"expiresAt"`
}

// CreateShellSession authorizes can_operate on the service and mints a
// short-lived exec ticket the isolated gateway validates to open a browser
// terminal. bex-api never gains pods/exec — it only authorizes and signs; the
// gateway re-authorizes and re-resolves the instance for every connection. The
// eligibility gate mirrors sshAddress (paid, non-suspended web/private/worker)
// plus a live release (an active revision and image, whatever the latest
// deploy is doing — w4/m352); a specific instanceID, when given, must belong
// to the service.
//
// The mint does not list pods: whether a Ready pod of the serving release
// exists is decided once, by the gateway's connect-time ResolveSSHSession,
// which refuses with "service has no Ready instance" (or not-found for a
// pinned replica). Listing here too would only race that authoritative check.
//
// blank is a refusal of the instance the adapter found before the verb ran
// (REST's ?instance= or GraphQL's instanceId sent blank, w7/114). It is
// answered after every authorization check below, so a non-Admin in a
// protected environment reads that refusal first; nil when there is none.
func (s *Service) CreateShellSession(ctx context.Context, name, instanceID string, blank error) (ShellSessionView, error) {
	// SECURITY (codex #1): an interactive shell yields arbitrary code execution in
	// the running pod, including reading its env vars and secret files — exactly
	// what can_view_sensitive gates on the API. Gating the shell on the weaker
	// can_operate would let a contributor `printenv` their way around that boundary,
	// so shell mint requires can_view_sensitive (developer and up).
	a, err := s.AuthorizeApp(ctx, core.RelCanViewSensitive, name)
	if err != nil {
		return ShellSessionView{}, err
	}
	// Render: shell access to a protected environment's service is an Admin's
	// (w8/193).
	if err := s.requireUnprotected(ctx, a, "shell"); err != nil {
		return ShellSessionView{}, err
	}
	// A bex API key opens a shell only when its grant covers the pair the
	// ticket names and the gateway holds the shell to (w33/m974): refusing
	// here, before the temporary instance a cron job's Shell starts, instead
	// of minting a ticket the gateway would kill on connect.
	if err := s.RequireMissingKeyGrants(ctx, ShellKeyActions...); err != nil {
		return ShellSessionView{}, err
	}
	if blank != nil {
		return ShellSessionView{}, blank
	}
	if len(s.ShellTicketSecret) == 0 || strings.TrimSpace(s.ShellWSURL) == "" {
		return ShellSessionView{}, core.ErrShellUnavailable
	}
	v := s.view(a)
	cron := v.Type == appv1alpha1.TypeCronJob
	ready := sshSessionReady
	if cron {
		ready = cronShellReady
	}
	if err := ready(v); err != nil {
		return ShellSessionView{}, err
	}
	instanceID = strings.TrimSpace(instanceID)
	if cron && (instanceID != "" || s.StartCronShell == nil) {
		return ShellSessionView{}, fmt.Errorf("%w: a cron job has no instance to pick; its Shell opens a temporary one", core.ErrBadRequest)
	}
	if instanceID != "" && !strings.HasPrefix(instanceID, v.ID+"-") {
		return ShellSessionView{}, fmt.Errorf("%w: instance does not belong to this service", core.ErrBadRequest)
	}
	id, _ := core.IdentityFrom(ctx)
	if id.Subject == "" {
		return ShellSessionView{}, core.ErrForbidden
	}
	// The ticket reveals what can_view_sensitive guards, so the decision is
	// re-asked uncached right before it is signed: a positive one cached on
	// another replica must not outlive a demotion (as every reveal does).
	if err := s.AuthorizeAppFresh(ctx, core.RelCanViewSensitive, a); err != nil {
		return ShellSessionView{}, err
	}
	// A cron job's Shell starts its temporary instance now; the gateway waits
	// for it to run (render.com/docs/ssh).
	var shellID string
	if cron {
		if shellID, err = s.StartCronShell(ctx, a); err != nil {
			return ShellSessionView{}, err
		}
	}
	now := s.Now()
	expires := now.Add(shellTicketTTL)
	token, err := shellticket.Mint(s.ShellTicketSecret, shellticket.Claims{
		Subject:    id.Subject,
		ServiceID:  v.ID,
		InstanceID: instanceID,
		ShellID:    shellID,
		KeyActions: core.KeyStreamActions(ctx, ShellKeyActions),
		IssuedAt:   now.Unix(),
		ExpiresAt:  expires.Unix(),
	})
	if err != nil {
		return ShellSessionView{}, err
	}
	return ShellSessionView{Ticket: token, URL: s.ShellWSURL, ExpiresAt: expires.UTC().Format(time.RFC3339)}, nil
}

// parseShellUsername reads `<shellId>.<serviceId>`, the username the pinned
// CLI's `ssh --ephemeral` dials (render-oss/cli pkg/tui/views/ssh.go).
func parseShellUsername(username string) (shellID, serviceID string, ok bool) {
	shellID, rest, found := strings.Cut(strings.TrimSpace(username), ".")
	if !found {
		return "", "", false
	}
	if kind, isKind := ids.KindOf(shellID); !isKind || kind != ids.Shell {
		return "", "", false
	}
	serviceID, instanceID, err := parseSSHUsername(rest)
	if err != nil || instanceID != "" {
		return "", "", false
	}
	return shellID, serviceID, true
}

// EphemeralShellUsername is the username that selects shellID on a service.
func EphemeralShellUsername(shellID, serviceID string) string { return shellID + "." + serviceID }

// resolveEphemeralShell is ResolveSSHSession's target for an ephemeral shell
// instance: the pod of the `shell` AppJob shellID, which must belong to the
// authorized service and be running. The instance is reached under the same
// authorization as the service's own instances (the caller passed it).
func (s *Service) resolveEphemeralShell(ctx context.Context, a *appv1alpha1.App, v AppView, shellID string) (SSHInstanceTarget, error) {
	job := &appv1alpha1.AppJob{}
	err := s.Client.Get(ctx, client.ObjectKey{Namespace: a.Namespace, Name: shellID}, job)
	switch {
	case apierrors.IsNotFound(err):
		return SSHInstanceTarget{}, shellRefusal(ShellRefusalInstanceGone, core.ErrNotFound)
	case err != nil:
		return SSHInstanceTarget{}, err
	case job.Spec.Kind != appv1alpha1.AppJobKindShell || job.Spec.AppName != a.Name || !job.DeletionTimestamp.IsZero():
		// Another service's shell, or not a shell: as if it did not exist.
		return SSHInstanceTarget{}, shellRefusal(ShellRefusalInstanceGone, core.ErrNotFound)
	case job.Status.Phase == appv1alpha1.AppJobFailed && (job.Status.StartedAt == nil || job.Status.PodName == ""):
		// The temporary instance failed before a running pod was ever observed
		// (e.g. ImagePullFailed, ConfigUnavailable, ReleaseUnavailable, or an
		// immediate startup crash), distinct from a running shell stopping.
		return SSHInstanceTarget{}, shellRefusal(ShellRefusalStartFailed, core.ErrNotFound)
	case job.Status.Phase.Terminal():
		return SSHInstanceTarget{}, shellRefusal(ShellRefusalInstanceGone, core.ErrNotFound)
	}
	target := SSHInstanceTarget{
		ID:        EphemeralShellUsername(shellID, v.ID),
		CreatedAt: job.CreationTimestamp.UTC().Format(time.RFC3339),
		ServiceID: v.ID,
		OwnerID:   v.OwnerID,
		Namespace: a.Namespace,
		Container: core.AppContainer,
		Ephemeral: true,
	}
	if job.Status.Phase != appv1alpha1.AppJobRunning || job.Status.PodName == "" {
		return SSHInstanceTarget{}, shellRefusal(ShellRefusalInstanceGone, &ShellStarting{Target: target})
	}
	target.PodName = job.Status.PodName
	return target, nil
}

// ShellStarting is a resolution's refusal while the ephemeral instance has
// no running pod yet. It carries the instance, so a gateway that gives up
// waiting can still delete it.
type ShellStarting struct{ Target SSHInstanceTarget }

func (e *ShellStarting) Error() string {
	return fmt.Sprintf("%v: the ephemeral instance is still starting", core.ErrConflict)
}
func (e *ShellStarting) Unwrap() error { return core.ErrConflict }

// EphemeralShells is the gateway's end of an ephemeral shell instance's
// life (w6/m1000). It is its own type, not a verb of Service: it authorizes
// nothing, because a connection that opened the shell already passed
// ResolveSSHSession, and only the gateway holds it.
type EphemeralShells struct {
	Client client.Client
}

// EndEphemeralShell deletes the ephemeral shell instance a connection to
// target opened, as the connection ends (render.com/docs/ssh: "immediately
// deletes the ephemeral instance"). The operator's finalizer stops its pod;
// bex-api's sync bills the connection from the session's own record. A
// target that is not a shell, or an instance already gone, is not an error.
func (e *EphemeralShells) EndEphemeralShell(ctx context.Context, target SSHInstanceTarget) error {
	if !target.Ephemeral {
		return nil
	}
	shellID, _, ok := parseShellUsername(target.ID)
	if !ok {
		return nil
	}
	job := &appv1alpha1.AppJob{ObjectMeta: metav1.ObjectMeta{Namespace: target.Namespace, Name: shellID}}
	if err := e.Client.Delete(ctx, job); err != nil && !apierrors.IsNotFound(err) {
		return fmt.Errorf("delete ephemeral shell %s: %w", shellID, err)
	}
	return nil
}

func parseSSHUsername(username string) (serviceID, instanceID string, err error) {
	parts := strings.Split(strings.TrimSpace(username), "-")
	if len(parts) < 2 {
		return "", "", core.ErrBadRequest
	}
	serviceID = strings.Join(parts[:2], "-")
	if !ids.IsServiceID(serviceID) {
		return "", "", core.ErrBadRequest
	}
	if len(parts) > 2 {
		instanceID = strings.Join(parts, "-")
	}
	return serviceID, instanceID, nil
}

func (s *Service) readySSHInstances(ctx context.Context, a *appv1alpha1.App, v AppView) ([]SSHInstanceTarget, error) {
	pods, err := s.OwnAppPods(ctx, a)
	if err != nil {
		return nil, err
	}
	// Two pods whose 5-character ids collide both stay targets, each under the
	// lengthened id the listing gives it (w4/m736).
	instanceIDs := listedInstanceIDs(v.ID, pods)
	targets := make([]SSHInstanceTarget, 0, len(pods))
	for i := range pods {
		pod := &pods[i]
		// The pod runs the raw status image; v.Image is the public form, which
		// strips the in-cluster registry host from every bex-built image.
		if !readyCurrentAppPod(pod, a.Status.Image, v.Revision) {
			continue
		}
		targets = append(targets, SSHInstanceTarget{
			ID:        instanceIDs[pod.Name],
			CreatedAt: pod.CreationTimestamp.UTC().Format(time.RFC3339),
			ServiceID: v.ID,
			OwnerID:   v.OwnerID,
			Namespace: pod.Namespace,
			PodName:   pod.Name,
			podUID:    string(pod.UID),
			Container: core.AppContainer,
		})
	}
	sort.Slice(targets, func(i, j int) bool {
		if targets[i].CreatedAt == targets[j].CreatedAt {
			return targets[i].ID < targets[j].ID
		}
		return targets[i].CreatedAt < targets[j].CreatedAt
	})
	return targets, nil
}

func readyCurrentAppPod(pod *corev1.Pod, activeImage, activeRevision string) bool {
	if activeImage == "" || activeRevision == "" || pod.DeletionTimestamp != nil || pod.Status.Phase != corev1.PodRunning {
		return false
	}
	if pod.Labels[core.PodLabelRevision] != activeRevision || !podReady(pod) {
		return false
	}
	for _, container := range pod.Spec.Containers {
		if container.Name == core.AppContainer {
			return container.Image == activeImage
		}
	}
	return false
}

// CreateRequest is the neutral create-or-update input the three surfaces (and
// the render.yaml deploy mapper) share — Render's create body projected onto the
// App CR spec. One of Repo/Image is required. Zero values fall back to the
// platform defaults the operator would apply (branch main, port 3000, one
// replica, the catalog's default tier). Plan accepts either Render's spelling
// ("pro_plus") or a bex tier id ("pro-plus"). Hosts are external FQDNs, the
// first canonical (spec.host); only a web_service is additionally exposed at the
// platform hostname <name>.<BEX_BASE_DOMAIN>.
type CreateRequest struct {
	// BuildSourceID links the new service to a Render Build Source (w2/m254
	// t005): the source provides all source and build configuration.
	BuildSourceID string
	// buildSource marks the create of a Render Build Source carrier
	// (w2/m254); only CreateBuildSource and a Blueprint's buildSources set it.
	buildSource *buildSourceCreate
	// blueprintBuildSource is a Blueprint service's buildSource name, which
	// the apply resolves to BuildSourceID before any write (ADR097 §
	// Blueprints).
	blueprintBuildSource string
	// startIsDockerCommand reports that StartCommand (a cron's Command) was
	// given as Render's dockerCommand, the container command, rather than
	// startCommand. A build source link reads it: a Docker or image source
	// takes that spelling and a native one refuses it (w3/069). So does a
	// refusal, to name the one that was sent (startCommandField).
	startIsDockerCommand bool
	// replicasKey is the name Replicas was sent under where that is not Render's
	// numInstances (replicasField).
	replicasKey string
	// githubRepoID is GitHub's id for Repo when the workspace's installation
	// grants it, read by Create's repository check (w10/m490): the row and the
	// App carry it from the start, so the first push already matches by it.
	githubRepoID int64
	// label is the name the new service is shown as when it is not Name: a
	// free-form name, or a name whose resource name another service keeps
	// (w8/367). The create's plan refuses it as it refuses Name, and its first
	// App and row carry it.
	label string
	// unnamedFileAfterWrite answers a secret file with no name as Render's
	// service create does, once the service is written (w7/125): the REST and
	// MCP creates set it, and GraphQL refuses such a file before any write.
	unnamedFileAfterWrite bool
	// noFirstDeploy creates the service with no deploy; Create sets it.
	noFirstDeploy bool
	// nameRefusal is the refusal of an empty name (serviceNameLabel), which
	// create answers after every other argument's.
	nameRefusal error
	// adminApp links the new service to the database whose admin app it is
	// (DeployPostgresAdminApp, w4/m551); never decoded from public input.
	adminApp *postgresAdminAppLink
	// Blueprint-only group names; never decoded from public create input.
	initialEnvGroups []string
	// groupLinks are the groups the Blueprint entry of an existing service or
	// build source declares.
	groupLinks *stackGroupLinks
	// initialSeedEnv is a new Blueprint service's or build source's env-store
	// content, written with its first write (createdServicesSeedEnv).
	initialSeedEnv map[string]string
	// waitForServices are same-sync Blueprint sibling App CR names whose first
	// deploy must go live before this service starts its release (w6/189).
	waitForServices []string
	// storeEnvKeys are Blueprint-declared keys whose value lives in the env
	// store (copies of a sibling's generated value), never on spec.Env.
	storeEnvKeys []string
	// blueprintLiterals are the entry's plain `value:` env vars, by name: the
	// only ones dropStoreHeldEnv may find already in the env store. A resolved
	// reference rides Env as a literal too, but is not one of them.
	blueprintLiterals  map[string]string
	applyCopiedEnv     func(*appv1alpha1.App) error
	copiedEnvCommitted *bool
	// referencePass marks the forward-reference pass's re-apply of a service
	// the same Blueprint apply's first pass already wrote, and recorded: it
	// only adds the references, so it records no setting change (w9/092).
	referencePass bool
	// buildMinutesStop is a pre-assessed stop mark for the write tail: the
	// month ("2006-01") when a sibling already carries this month's
	// build-minutes stop, "" when the assessor found none. nil means no
	// assessor ran and the tail lists the tenant itself. Only the stack
	// apply sets it, from its shared listing, so a sync creating many
	// services adds no read per service; every other create lists once.
	buildMinutesStop *string
	// implicitRepo marks a Git-backed Blueprint service whose repository is
	// the enclosing one a read-only validation does not know
	// (blueprintReadSpec); only that projection sets it.
	implicitRepo bool
	// currentTier is the tier the service already runs when a Blueprint sync
	// re-applies this request to an existing App ("" for a new service), so a
	// paused tier (w2/m250) stays accepted for the services already on it.
	currentTier string
	// currentDiskSizeGB is the size of the disk that existing App already has
	// (0 for none), so a disk support raised above the 1 TB cap stays
	// accepted when the file re-declares its size (w4/732).
	currentDiskSizeGB int32
	// Disk attaches a persistent volume at create time — the Blueprint path's
	// only way in, since render.yaml declares a disk inline with its service.
	// nil means no disk is being declared, which on a sync PRESERVES whatever
	// the service already has (ADR082 D7).
	Disk *ServiceDiskView `json:"disk,omitempty"`

	// OwnerID is the workspace to create the service IN — Render's `ownerId`
	// (w6/m14). Empty means the caller's default workspace (their oldest
	// membership), so a single-workspace client never has to say it; a workspace
	// the caller is not a member of is core.ErrForbidden, never a create that
	// silently lands somewhere else. All three surfaces fill it (REST body,
	// GraphQL arg, or MCP's per-call workspaceId), so the workspace a
	// create targets is decided in exactly one place: Create.
	OwnerID string
	// EnvironmentID optionally assigns the new service to an existing
	// environment (and therefore that environment's project).
	EnvironmentID string
	// EnvironmentSpecified distinguishes a Blueprint resource explicitly nested
	// under ungrouped: (clear membership) from a create that simply omitted the
	// field (preserve current behavior on idempotent stack re-apply).
	EnvironmentSpecified bool
	// Region is the caller's Render region (REST serviceDetails.region, the
	// GraphQL/MCP region argument, a Blueprint's region). bex runs one region,
	// so Create checks it against the shared policy
	// (resourcemeta.CheckRequestedRegion: Render's region enum only) and
	// records it on the App with the data center it maps to
	// (resourcemeta.StampRegion), so it is read back, as on Render; an omitted
	// one is recorded and read back as frankfurt (resourcemeta.DefaultRegion,
	// ADR128, w10/m1020).
	Region string
	Name   string
	// Type is the Render serviceType: web_service (default), private_service,
	// background_worker, cron_job. Empty defaults to web_service.
	Type string
	// Schedule is the cron expression, required when Type is cron_job.
	Schedule string
	// Command overrides a cron_job's default entrypoint (spec.command); empty
	// runs the image's own command. Ignored for every other type.
	Command string
	Repo    string
	Image   string
	// RegistryCredentialID follows Render's registryCredentialId semantics.
	// nil means omitted, which selects none; a pointer to an empty string
	// explicitly selects no credential; any other value binds that exact
	// credential after workspace validation and, for image-backed sources,
	// image-host validation.
	RegistryCredentialID *string
	Branch               string
	Builder              string
	Runtime              string
	BuildCommand         string
	StartCommand         string
	// RootDir scopes build-from-git to a subdirectory of Repo (Render's Root
	// Directory setting, for monorepos; spec.rootDir). Empty is the repo root.
	RootDir string
	// BuildFilter is Render's Build Filters at create time (spec.buildFilter):
	// glob patterns gating git-push auto-deploys. nil means unset (every matching
	// push deploys). Validated + canonicalized by normalizeBuildFilter; editable
	// later via SetBuildFilter.
	BuildFilter    *BuildFilterView
	DockerfilePath string
	// DockerContext is Render's Docker build context directory, relative to
	// RootDir as on Render (docker builds only). specFromCreate stores it as
	// the repository-root path the build reads (w8/m128).
	DockerContext   string
	Port            int32
	Replicas        int32
	Plan            string
	HealthCheckPath string
	// MaxShutdownDelaySeconds is Render's per-service SIGTERM grace window.
	// nil means omitted (the shared Render/Kubernetes default of 30 seconds);
	// non-nil values must be 1-300 and only apply to web/private/worker services.
	MaxShutdownDelaySeconds *int32
	Env                     []appv1alpha1.EnvVar
	// SecretFiles are Render's create-time secret files. They live in OpenBao,
	// not the App spec, and are materialized by CreateSecrets before the App CR
	// is written, so the first pod already mounts them.
	SecretFiles []core.SecretFile
	Hosts       []string
	// AutoDeploy controls whether a signed git push to Branch redeploys this App
	// (the webhook honors spec.autoDeploy). nil => the default: on for a
	// repo-backed service (Render's default too), off for an image-backed one
	// (nothing to rebuild on push).
	AutoDeploy *bool
	// AutoDeployChecksPass makes an enabled Auto-Deploy wait for the pushed
	// commit's GitHub checks (autoDeployTrigger checksPass, w1/m181). nil or
	// false => deploy on push.
	AutoDeployChecksPass *bool
	// NotifyOnFail is Render's per-service deploy-failure notification override
	// (spec.notifyOnFail): default | notify | ignore, docs/render-artifacts/
	// notify-on-fail.md. Empty means "default" (defer to each member's own
	// w3/m9 preference). An unrecognized value is core.ErrBadRequest.
	NotifyOnFail string
	// SubdomainPolicy is Render's renderSubdomainPolicy: "enabled" (default,
	// platform host active) or "disabled" (platform host dropped; only custom
	// hosts in Hosts[] serve the App). Cannot be "disabled" with no Hosts —
	// that would leave the service unreachable. An unrecognized value is
	// core.ErrBadRequest.
	SubdomainPolicy string
	// PreDeployCommand is Render's Pre-Deploy Command (spec.preDeployCommand): a
	// command run to completion against the new revision's image before it serves
	// traffic (typically a DB migration); a non-zero exit fails the deploy. Empty
	// means no pre-deploy step. Ignored for cron_job/static_site.
	PreDeployCommand string
	// InitialDeployHook is Render's initialDeployHook (w2/m45): a blueprint-only
	// command that runs exactly once, after the service's first successful
	// deploy, beside PreDeployCommand and never in its place (w33/m435).
	// REST/GraphQL/MCP callers leave this empty; it is populated only by the
	// blueprint parse path. The operator records its completion
	// (status.initialDeployHookCompleted, mirrored by the
	// bex.co/initial-deploy-hook-ran annotation); no later deploy or blueprint
	// re-sync runs it again.
	InitialDeployHook string
	// PublishPath is the built output directory a static_site serves (Render's
	// "Publish Directory", spec.publishPath). Required when Type is static_site,
	// ignored otherwise.
	PublishPath string
	// Routes / Headers are a static_site's edge rules at create time (spec.routes /
	// spec.headers). Ignored for every other type; editable later via
	// SetRoutes/SetHeaders.
	Routes  []StaticRouteView
	Headers []StaticHeaderView
	// IPAllowList is Render's inbound IP allowlist. Both CIDR and description
	// persist on the App CR; enforcement consumes CIDRs only. Empty means open
	// to all source IPs (Render's default). Only meaningful for web_service and
	// static_site.
	IPAllowList []core.IPAllowListEntry
	// MaintenanceMode is Render's maintenanceMode object at create time
	// (spec.maintenanceMode): {enabled, uri}. nil means unset (disabled).
	// web_service only — a non-nil value for any other type is core.ErrBadRequest.
	// A later toggle is SetMaintenanceMode, never re-applied by a redeploy
	// (applyCreateToSpec deliberately leaves it alone — it's a runtime state,
	// not desired build config; see that function's doc comment).
	MaintenanceMode *MaintenanceModeView
	// Autoscaling enables autoscaling at creation with the same validation as
	// SetAutoscaling. REST and Blueprint callers can supply it.
	Autoscaling *SetAutoscalingRequest
	// autoscalingDisabled remembers an explicit disabled config from REST so
	// the create validator can still check whether the service type supports it.
	autoscalingDisabled bool
	// EnvGroupIDs are the environment groups (`evg-` ids) the new service
	// links before its first deploy, so that deploy already carries their
	// values: Render's create form's Linked Environment Groups (w4/731). Only
	// GraphQL createService, the dashboard's create, sets it; REST and MCP
	// take none, as Render's POST /v1/services has no such field.
	EnvGroupIDs []string
	// DryRun, when true, resolves the spec and returns a preview without any
	// Kubernetes or control-plane-store writes — zero side effects (w2/m29).
	// The response shape is identical to a live create; the caller knows it is a
	// dry-run because they set this flag. Validation (specFromCreate) still runs,
	// so an invalid request still returns an error.
	DryRun bool
}

// stampEnvironmentMembership applies an environment assignment onto a newborn
// App CR: project/environment labels, the inherited inbound-IP layer
// (w4/m28), and the isolation label when the environment demands it — one
// helper for every create path so a new environment-derived field can't be
// stamped in some paths and forgotten in others. Callers initialize Labels
// before calling; a zero assignment is a no-op.
func stampEnvironmentMembership(a *appv1alpha1.App, environment core.EnvironmentAssignment) {
	if environment.ID == "" {
		return
	}
	a.Labels[core.LabelProject] = environment.ProjectID
	a.Labels[core.LabelEnvironment] = environment.ID
	// Newborn members inherit the environment's inbound-IP layer.
	a.Spec.EnvironmentIPAllowList = core.EnvironmentLayerCIDRs(environment.IPAllowList)
	if environment.NetworkIsolationEnabled {
		a.Labels[core.LabelNetworkIsolation] = environment.ID
	}
}

// stampWorkspaceLayer gives a newborn web service or static site its
// workspace's inbound-IP layer (w9/m388), on every create path that stamps the
// environment layer. Render's rules do not cover private services, background
// workers or cron jobs, which have no public entry point, so they carry none.
func (s *Service) stampWorkspaceLayer(ctx context.Context, a *appv1alpha1.App, tenantID string) error {
	if !a.Spec.PubliclyRoutable() {
		return nil
	}
	layer, err := s.WorkspaceIPLayer(ctx, tenantID)
	if err != nil {
		return err
	}
	a.Spec.WorkspaceIPAllowList = layer
	return nil
}

// createKeyGrantNeeds names which composite-create scoped-key grants a
// create composes, read off the wire inputs before any of them is validated:
// the head below must judge grants from presence alone, exactly as
// Create judges them from the resolved request.
type createKeyGrantNeeds struct {
	envOrSecrets bool
	buildSource  bool
	envGroups    bool
	environment  bool
}

func createKeyGrantNeedsFor(req CreateRequest) createKeyGrantNeeds {
	return createKeyGrantNeeds{
		envOrSecrets: len(req.Env) > 0 || len(req.SecretFiles) > 0,
		buildSource:  strings.TrimSpace(req.BuildSourceID) != "",
		envGroups:    len(req.EnvGroupIDs) > 0,
		// DeployPostgresAdminApp inherits the source database's environment
		// rather than taking a caller-chosen environmentId, so it does not
		// require projects.move (mirroring postgres.Service.Recover).
		environment: strings.TrimSpace(req.EnvironmentID) != "" && req.adminApp == nil,
	}
}

// authorizeCreate is Create's authorize head: the workspace is bound and
// resolved once for the authorization, the write and the audit row — the
// create never acts in another workspace — then the can_create check and
// the composite scoped-key grants run under deferred allowed-write audit,
// named with the create verb for the service type, so a denial records at
// once and an allowed head stays silent for Create's one row. Adapters that
// judge arguments before calling the verb (every create transport's
// wire-to-request step) run it first, so unauthorized callers read the
// authz refusal instead of the argument's 400.
func (s *Service) authorizeCreate(ctx context.Context, ownerID, serviceType string, needs createKeyGrantNeeds) (context.Context, error) {
	ctx = core.WithWorkspace(ctx, ownerID)
	ctx = s.WithResolvedWorkspace(ctx)
	ctx = core.WithAuditVerb(core.WithDeferredAllowedWriteAudit(ctx), createVerb(serviceType))
	if err := s.Authorize(ctx, core.RelCanCreate); err != nil {
		return ctx, err
	}
	if err := s.requireCreateKeyGrants(ctx, needs); err != nil {
		return ctx, err
	}
	return ctx, nil
}

// Create writes the App CR for a new service, or updates it in place when one
// of the same name already exists — the same verb "deploy this" rides (Deploy
// maps a repo + render.yaml onto a CreateRequest, docs/ADR006-bex-api.md). Repeating the
// call for an existing service is a redeploy, not a duplicate: the spec fields
// the request carries are re-applied and spec.restartedAt is bumped, so a
// repo-backed App re-runs its build-from-git. Intent only — the operator
// converges the CR into a running service with a live URL.
//
// When the control-plane store is configured and the caller has a resolved
// tenant, it writes a store row first (unified create path, w2/m11): the row
// opens a deploy record so history is populated from the first create, and the
// store labels (managed-by + app-id) are stamped on the CR so the projector
// and lifecycle verbs recognise it as store-managed. Without the store, or when
// no tenant resolves, the CR is written directly (the hand-applied path
// scripts/app-apply.sh uses) — behaviour unchanged from before.
// req.OwnerID names the workspace to create in. It is bound to the context
// BEFORE the authorization check, which is what makes it safe: Authorize then
// checks can_create against THAT workspace (403 for a caller who is not a
// member of it), and the same resolution flows through s.Tenant below into the
// App's tenant label and its store row — so a create can never be authorized
// against one workspace and land in another.
func (s *Service) Create(ctx context.Context, req CreateRequest) (AppView, error) {
	req.RootDir = store.NormalizeRootDir(req.RootDir) // `./`, `server/` and `/server` are one directory (w8/165)
	// The one CreateServerEvent is written once the service exists, naming
	// it: a dry-run (w5/m116) and a create refused after authorization (a
	// name in use, a region, a plan) record none, while a denial is still
	// recorded here (w4/m321 t011, t012).
	headCtx, err := s.authorizeCreate(ctx, req.OwnerID, req.Type, createKeyGrantNeedsFor(req))
	if err != nil {
		return AppView{}, err
	}
	ctx = headCtx
	if err := resourcemeta.CheckRequestedRegion(req.Region); err != nil {
		return AppView{}, err
	}
	// Render's create writes the service before it judges a secret file with
	// no name, so the refusal leaves a service with no deploy, which keeps the
	// name (read live 2026-12-29, w7/116). None of the call's files are kept.
	unnamedFile := req.unnamedFileAfterWrite && slices.ContainsFunc(req.SecretFiles, func(f core.SecretFile) bool { return f.Name == "" })
	if unnamedFile {
		req.SecretFiles, req.noFirstDeploy = nil, true
	}
	if len(req.SecretFiles) > 0 {
		for i := range req.SecretFiles {
			req.SecretFiles[i].Name = strings.TrimSpace(req.SecretFiles[i].Name)
			if err := core.CheckSecretFileNameAt(i, req.SecretFiles[i].Name); err != nil {
				return AppView{}, err
			}
		}
		if s.CreateSecrets == nil {
			return AppView{}, core.ErrSecretsUnavailable
		}
	}
	// Render's create takes any name but an empty one, keeps it as typed and
	// derives the resource's slug; a name that is not a resource name becomes
	// the service's label, mapped onto one as a Blueprint name is (w5/m153,
	// w6/465).
	var label string
	label, req.nameRefusal = serviceNameLabel(req.Name)
	req.Name = blueprintResourceSlug(req.Name)
	// Uniqueness holds the names services are shown as (w8/367), compared as
	// typed: beside `parity-probe`, Render creates ` parity-probe ` (read live
	// 2026-12-28, w6/465), and a renamed service's creation name is free. A
	// create whose resource name another service keeps takes a suffixed one and
	// is labelled with the name typed, as a free-form name is.
	shown := cmp.Or(label, req.Name)
	if held, err := s.resourceNameHeld(ctx, req.Name, shown); err != nil {
		return AppView{}, err
	} else if held {
		label, req.Name = shown, suffixedResourceName(req.Name)
	}
	req.label = label
	v, err := s.create(ctx, req)
	if label != "" && refusesServiceName(err, req.Name) {
		return v, errServiceNameInUse(label) // the name typed, not the resource name it maps to
	}
	if err != nil {
		return v, err
	}
	if !req.DryRun {
		s.RecordAllowedWrite(ctx, createVerb(v.Type), core.RelCanCreate, s.WorkspaceOrDefault(ctx),
			core.ServiceTarget(cmp.Or(v.ID, v.Name)), cmp.Or(label, req.Name))
	}
	if unnamedFile {
		return AppView{}, errUnnamedSecretFile
	}
	return v, nil
}

// errUnnamedSecretFile is Render's service create's answer to a secret file
// with no name (CreateRequest.unnamedFileAfterWrite).
var errUnnamedSecretFile = resourcemeta.ServiceCreateEnvKeyRequired()

// requireCreateKeyGrants enforces scoped API-key grants for composite create
// inputs ahead of validation, lookup, or mutation (w34-routine/061): plain
// service creates need only services.manage, while initial env vars or secret
// files need services.env.set, build-source linking needs buildsources.manage,
// initial env-group links need envgroups.manage + envgroups.values.view
// (w34-routine/083), and explicit environment
// placement needs projects.move. DeployPostgresAdminApp inherits the source
// database's environment rather than taking a caller-chosen environmentId, so
// it does not require projects.move (mirroring postgres.Service.Recover).
func (s *Service) requireCreateKeyGrants(ctx context.Context, needs createKeyGrantNeeds) error {
	needed := []core.KeyAction{core.KeyServicesManage}
	if needs.envOrSecrets {
		needed = append(needed, core.KeyServicesEnvSet)
	}
	if needs.buildSource {
		needed = append(needed, core.KeyBuildSourcesManage)
	}
	if needs.envGroups {
		needed = append(needed, core.KeyEnvGroupsManage, core.KeyEnvGroupsValues)
	}
	if needs.environment {
		needed = append(needed, core.KeyProjectsMove)
	}
	return s.RequireMissingKeyGrants(ctx, needed...)
}

// create is the unauthorized core of Create — a same-workspace duplicate name
// is rejected (Render-style, w4/m19), never silently redeployed; that's what
// the deploy/restart verbs and the stack path's applyCreate (deploy.go, an
// idempotent upsert by design) are for.
func (s *Service) create(ctx context.Context, req CreateRequest) (AppView, error) {
	// One index of the platform's host claims serves the plan's host check and
	// the write's (hostClaimIndex).
	ctx = core.WithRequestMemo(ctx)
	desired, err := specFromCreate(req)
	if err != nil {
		return AppView{}, err
	}
	if req.buildSource != nil {
		req.buildSource.shape(&desired)
	}
	if err := s.validateNewSpecMaintenanceMode(ctx, req.Name, desired); err != nil {
		return AppView{}, err
	}
	// The workspace this create acts in: the one named by req.OwnerID (already
	// membership-checked by Create's Authorize) or the caller's default. Empty
	// when the store is off or the caller is unbound. Resolved BEFORE the
	// existence probe, because it is what makes that probe workspace-correct.
	tenantID, _ := s.Tenant(ctx)
	if err := s.requireServiceInboundRules(ctx, tenantID, desired, nil); err != nil {
		return AppView{}, err
	}
	if err := s.requireAutoscalingPlan(ctx, tenantID, desired.Autoscaling, nil, ""); err != nil {
		return AppView{}, err
	}
	var carrier *appv1alpha1.App
	if req.BuildSourceID != "" {
		start := linkStartCommand(desired.Type, req.StartCommand, req.Command)
		link, normalized, linked, err := s.buildSourceLink(ctx, tenantID, req.BuildSourceID, desired.Type, &start, req.startIsDockerCommand, "", bothCommands)
		if err != nil {
			return AppView{}, err
		}
		if err := s.checkBuildSourceLinkedServicesCap(ctx, tenantID, linked, req.BuildSourceID, nil); err != nil {
			return AppView{}, err
		}
		desired.BuildSource, carrier = link, linked
		if desired.Type == appv1alpha1.TypeCronJob {
			desired.Command = normalized
		} else {
			desired.StartCommand = normalized
		}
	}
	// After the link: a linked service's image rules read its build source
	// (sourceForImageRules).
	if err := s.configureNewImageCompatibility(ctx, &desired, sourceForImageRules(desired, carrier), req.Port > 0); err != nil {
		return AppView{}, err
	}
	environment, err := core.ResolveEnvironmentForCreate(ctx, s.Environments, req.EnvironmentID, tenantID)
	if err != nil {
		return AppView{}, err
	}

	// Refuse at create what every later env write refuses: a malformed name
	// or an unrepresentable value. This is a pure function of the requested
	// spec, so it answers on its own merits before the billing gate below —
	// as an invalid build-source create and custom domain do — never masked
	// by the billing refusal a valid create meets. The duplicate-name probe
	// and the repository check stay behind the gate: they are store and
	// network lookups, not pure reads of the request.
	if err := checkSpecEnv(desired.Env); err != nil {
		return AppView{}, err
	}
	// Last of the arguments, for GraphQL: a REST or MCP create has refused an
	// empty name in Render's words and order by now (judgeName, w6/439).
	if req.nameRefusal != nil {
		return AppView{}, req.nameRefusal
	}

	// Every check below, up to the dry-run return, is read-only — they run for
	// a dry-run exactly as for the real create, so a preview never answers
	// "would succeed" for a create the real call refuses (w8/045): the billing
	// gate (402s included — real-create parity), the duplicate name, an
	// inaccessible repository, a registry credential that cannot
	// apply, and the custom-domain gate (reserved/dashboard host, caps, a host
	// another service owns). Only the writes after the return are skipped.
	// A build source runs no instance, so no plan is billed for it, and it
	// spends no Free instance hours.
	if req.buildSource == nil {
		if err := s.RequirePlanBilling(ctx, tenantID, desired.Tier); err != nil {
			return AppView{}, err
		}
		if err := s.requireFreeHoursLeft(ctx, tenantID, desired, nil); err != nil {
			return AppView{}, err
		}
	} else if err := s.RequireBillingMutation(ctx, tenantID); err != nil {
		return AppView{}, err
	}

	// Duplicate check, scoped to exactly the target workspace (w4/m19) —
	// deliberately NOT GetApp, whose cross-workspace fallback exists so a
	// caller can reach one of their OTHER workspaces' Apps by bare name; reused
	// here it would make a create in workspace B see workspace A's same-named
	// App as "taken" merely because the caller also belongs to A, refusing a
	// creation the milestone exists to allow (two workspaces both owning
	// "web").
	holder, err := s.nameHolder(ctx, tenantID, req.Name)
	if err != nil {
		return AppView{}, err
	}
	releasing := holder != nil && !holder.DeletionTimestamp.IsZero()
	if holder != nil && !releasing {
		return AppView{}, errServiceNameInUse(req.Name)
	}

	// Refuse an inaccessible repository before anything is written (w4/105).
	// SetSourceAndRegistryCredential had been ValidateRepo's ONLY production
	// caller, so the edit path failed fast with an actionable 400 while create
	// accepted the same URL, returned 201, and surfaced the problem minutes
	// later as the clone step's `fatal: could not read Username for
	// 'https://github.com'` — which reads as a platform auth fault rather than
	// a bad URL, and repeats identically on every manual redeploy.
	//
	// Placed after the duplicate check so a name conflict still wins (it is
	// the cheaper, more specific answer) and before the first write, so a
	// refused create leaves nothing behind. ValidateRepo is a no-op when
	// GitHub is unconfigured for a github.com repo, so this cannot refuse a
	// repo it has no opinion about — and the deliberate tradeoff it already
	// carries on the edit path applies here too: a GitHub outage fails the
	// create loudly instead of failing the build later. Another Git host is
	// read as public Git (w8/343): its answer that no repository is there
	// refuses the create, and its outage has no opinion.
	//
	// An omitted branch resolves to the default that lookup reported (w8/m76,
	// w8/343) here, once, before the row, the first deploy's commit and the
	// build ref all read desired.Branch. With no opinion (GitHub off, a Git
	// host that did not answer) the legacy DefaultBranch from specFromCreate
	// stays.
	if desired.Repo != "" && s.GitHub != nil {
		defaultBranch, repoID, err := s.GitHub.ValidateRepo(ctx, tenantID, desired.Repo)
		if err != nil {
			return AppView{}, err
		}
		req.githubRepoID = repoID
		if req.Branch == "" {
			if err := useRepositoryDefaultBranch(&desired, defaultBranch); err != nil {
				return AppView{}, err
			}
		}
	}

	// A storage refusal that met a just-deleted service's App, which the name
	// probe missed in a race with that delete, is retried once under a
	// suffixed object name (w2/m365).
	v, err := s.createNamed(ctx, req, desired, tenantID, environment, appObjectName(tenantID, req.Name, releasing))
	if errors.Is(err, errNameReleasing) {
		v, err = s.createNamed(ctx, req, desired, tenantID, environment, appObjectName(tenantID, req.Name, true))
	}
	if errors.Is(err, errNameReleasing) {
		return AppView{}, errServiceNameInUse(req.Name)
	}
	return v, err
}

// createNamed names, plans and writes a new service's App: create's tail,
// which a race with a delete runs twice.
func (s *Service) createNamed(ctx context.Context, req CreateRequest, desired appv1alpha1.AppSpec, tenantID string, environment core.EnvironmentAssignment, objectName string) (AppView, error) {
	a := &appv1alpha1.App{}
	a.Name = objectName
	switch {
	case tenantID != "":
		// LabelServiceName is what lets GetApp find this App from one of the
		// caller's OTHER workspaces by its public name (w4/m19) — metadata.Name
		// alone no longer serves that purpose once it's tenant-prefixed.
		a.Labels = map[string]string{core.LabelTenant: tenantID, core.LabelServiceName: req.Name}
	case objectName != req.Name:
		// Unbound, a suffixed App still answers to its public name.
		a.Labels = map[string]string{core.LabelServiceName: req.Name}
	}
	a.Namespace = s.AppNamespace(tenantID)
	a.Spec = *desired.DeepCopy()
	resourcemeta.StampRegion(a, req.Region)
	stampEnvironmentMembership(a, environment)
	req.adminApp.stamp(a)
	if err := s.stampWorkspaceLayer(ctx, a, tenantID); err != nil {
		return AppView{}, err
	}
	seed := createSeed{files: req.SecretFiles}
	// A nil seeder (OpenBao off) keeps the pre-w6/m45 spec-only behavior.
	if s.CreateSecrets != nil {
		seed.env = takeCreateEnvLiterals(&a.Spec)
		if len(req.initialSeedEnv) > 0 { // a Blueprint build source's; its literals win
			env := maps.Clone(req.initialSeedEnv)
			maps.Copy(env, seed.env)
			seed.env = env
		}
	}
	if err := s.planNewApp(ctx, req, a, tenantID, seed); err != nil {
		return AppView{}, s.nameStorageRefusal(ctx, tenantID, req.Name, err)
	}
	// Declared domains past the plan's allowance ask for a payment method, as
	// the add verb does (w33/024). Not in planNewApp: a Blueprint asks once for
	// its whole stack (requireStackBilling).
	if err := s.requireNewDomainsPayment(ctx, tenantID, countedDeclarations(s.claimDeclarations(a)), 0); err != nil {
		return AppView{}, err
	}
	// Dry-run: the plan above is every refusal the real create meets, so stop
	// here, before its first write (w2/m29, w5/m116). The preview keeps the
	// bare request name (no tenant-prefixed object name, no minted id) so its
	// id reads back as the requested name, as it always has.
	if req.DryRun {
		preview := &appv1alpha1.App{}
		preview.Name = req.Name
		preview.Namespace = s.AppNamespace(tenantID)
		preview.Spec = desired
		resourcemeta.StampRegion(preview, req.Region)
		if tenantID != "" {
			preview.Labels = map[string]string{core.LabelTenant: tenantID}
		}
		stampEnvironmentMembership(preview, environment)
		// As the create's own answer reports it (materializeNewApp).
		preview.Status.EnvPort = provisionalEnvPort(a, seed)
		// The preview carries the birth hold the real create stamps, so
		// the two answers agree on suspended — unless billing is hidden
		// from this preview's caller, as every meter-reading gate is.
		if !core.BillingHiddenFromPreview(ctx) {
			s.stampBandwidthHoldAtBirth(ctx, preview, tenantID)
		}
		return s.view(preview), nil
	}
	v, err := s.materializeNewApp(ctx, req, a, tenantID, environment, seed)
	if err != nil {
		return AppView{}, s.nameStorageRefusal(ctx, tenantID, req.Name, err)
	}
	return v, nil
}

// nameStorageRefusal answers a create whose App the API server's storage
// refused as already existing: admission passed, then storage met the name
// still held (dry-run and write alike check it last). The probe above misses
// such a holder only in a race, so the holder is read again and named; with
// no holder found (the conflict was another object's) err stands. A raw
// AlreadyExists would otherwise answer 500 (w2/075).
func (s *Service) nameStorageRefusal(ctx context.Context, tenantID, name string, err error) error {
	if !apierrors.IsAlreadyExists(err) {
		return err
	}
	holder, readErr := s.nameHolder(ctx, tenantID, name)
	if readErr != nil || holder == nil {
		return err
	}
	if !holder.DeletionTimestamp.IsZero() {
		return errNameReleasing
	}
	return errServiceNameInUse(name)
}

// errNameReleasing is a write that met a deleted service's App still holding
// the object name it chose; create retries it under a suffixed name.
var errNameReleasing = errors.New("the service name's previous App is still being torn down")

// appObjectName is the App object name a new service called name gets in
// tenantID. Collision-free across workspaces (w4/m19): CRName(tenant, name),
// or the bare name with the store off or the caller unbound. While a deleted
// service's App still holds that name in its teardown (releasing), a random
// suffix, so the create goes ahead at once as on Render and the old App
// finishes beside it (w2/m365). A suffix that is somehow taken too fails
// storage like any held name.
func appObjectName(tenantID, name string, releasing bool) string {
	base := name
	if tenantID != "" {
		base = core.CRName(tenantID, name)
	}
	if releasing {
		return base + "-" + store.NewNameSuffix()
	}
	return base
}

// suffixedObjectName is objectName when it differs from the CRName a row
// otherwise projects as (store.App.ObjectName), else empty.
func suffixedObjectName(objectName, tenantID, name string) string {
	if objectName == core.CRName(tenantID, name) {
		return ""
	}
	return objectName
}

// planNewApp is every refusal a create meets, run before its first write: the
// real create commits afterwards, and a dry-run stops here (w5/m116). The
// checks come in the order the writes meet them — the service row (a name
// another service was created or is displayed as), the custom-domain gate,
// the domain claims (a host some service claims, verified or still pending),
// the registry credential, the checksPass gate, the create-time secrets — and
// end in admission of the App the create writes: its schema and CEL rules, and
// the plan's cap.
// The writes keep their own constraints as the backstop for a race.
func (s *Service) planNewApp(ctx context.Context, req CreateRequest, a *appv1alpha1.App, tenantID string, seed createSeed) error {
	managed := s.Store != nil && tenantID != ""
	if managed {
		for _, name := range []string{req.Name, req.label} {
			if name == "" {
				continue
			}
			taken, err := s.Store.ServiceNameTaken(ctx, tenantID, "", name)
			if err != nil {
				return fmt.Errorf("checking service name: %w", err)
			}
			if taken {
				return errServiceNameInUse(name)
			}
		}
	}
	ownHost := s.ownPlatformHost(a)
	if managed {
		ownHost = ""
	}
	s.pruneUnpairableSiblings(&a.Spec, ownHost)
	if err := s.previewHostsClaimable(ctx, a, req.Name); err != nil {
		return err
	}
	if err := s.checkDeclaredServingDomain(a); err != nil {
		return err
	}
	if managed {
		declarations := s.claimDeclarations(a)
		hosts := make([]string, 0, len(declarations))
		for _, declaration := range declarations {
			hosts = append(hosts, declaration.Host)
		}
		claimed, err := s.Store.DomainHostsClaimed(ctx, hosts)
		if err != nil {
			return errClaimServiceDomains(err)
		}
		if len(claimed) > 0 {
			// Names the caller's own host, as the host gate does, so a
			// Blueprint preview locates it at its domains entry (w5/m126).
			return fmt.Errorf("%w: %q", errDomainInUse(), claimed[0])
		}
	}
	if err := s.validateExternalRegistryCredential(ctx, a); err != nil {
		return err
	}
	if checksGated(a.Spec) {
		if err := s.requireChecksPermitted(ctx, a); err != nil {
			return err
		}
	}
	if s.CreateSecrets != nil && !seed.empty() {
		if err := s.CreateSecrets.CheckCreateSecrets(seed.files, seed.env); err != nil {
			return err
		}
	}
	// The App as the create writes it, with a stand-in for the store row's id,
	// which does not exist yet.
	probe := a.DeepCopy()
	stampAppIdentity(probe, tenantID, ids.New(store.ServiceIDKind(a.Spec.Type)), managed)
	resourcemeta.StampRelease(probe, store.FirstDeployGeneration, s.Now())
	if req.buildSource != nil {
		// Its own ceiling; the App count quota gains room for it only once
		// its row exists (roomForBuildSources), so no quota dry-run here.
		return s.checkBuildSourceCeiling(ctx, tenantID)
	}
	if len(req.EnvGroupIDs) > 0 {
		if s.EnvGroups == nil {
			return core.ErrSecretsUnavailable
		}
		if err := s.EnvGroups.CheckInitialEnvGroupIDs(ctx, req.EnvGroupIDs, probe); err != nil {
			return err
		}
	}
	if err := s.DryRunCreate(ctx, probe); err != nil {
		return serviceCountCap.CreateError(err)
	}
	return nil
}

// createSeed is what a new service is born with that does NOT live on its App
// spec: the create request's secret files and its literal env vars, both
// written to the mutable stores (and referenced from the spec) before the CR
// exists. Bundled so the two always travel together through the create tail.
type createSeed struct {
	files []core.SecretFile
	env   map[string]string
}

func (s createSeed) empty() bool { return len(s.files) == 0 && len(s.env) == 0 }

// checkSpecEnv refuses a create whose spec carries a literal environment
// variable no later env write would accept: a malformed name or an
// unrepresentable value.
func checkSpecEnv(env []appv1alpha1.EnvVar) error {
	for _, item := range env {
		// A name every later env write refuses is refused at create too
		// (w8/027): stored, it became a var no verb could edit or delete.
		// No index: the spec's list is assembled from several sources, so
		// its position is not the caller's envVars[i], which toEnvVars
		// already checked.
		if err := core.CheckEnvKey(item.Name); err != nil {
			return err
		}
		if err := core.CheckEnvValue(item.Name, item.Value); err != nil {
			return err
		}
	}
	return nil
}

// provisionalEnvPort is the port a new service's literal PORT variable will
// select once the operator resolves it (env_port.go), 0 when it sets none. An
// image-port service's PORT, web or private, selects its primary
// (App.ConfiguredImagePort, w3/m273 t010). A PORT that only a linked group
// supplies stays unknown until the operator runs.
func provisionalEnvPort(a *appv1alpha1.App, seed createSeed) int32 {
	value, set := seed.env["PORT"]
	for _, item := range a.Spec.Env {
		if item.Name == "PORT" && item.ValueFrom == nil {
			value, set = item.Value, true
		}
	}
	if !set || !core.ValidPortValue(value) {
		return 0
	}
	port, _ := strconv.Atoi(value)
	return int32(port)
}

// takeCreateEnvLiterals removes a newborn spec's literal env vars from spec.Env
// and returns them as the map the create-time seeder writes into the mutable
// env store. Moving rather than copying is the whole point (w6/m45): the store
// becomes the single writer, so the Environment tab and the envVars/envVar
// REST/GraphQL/MCP reads list, reveal, edit, export and delete a var set at
// creation time exactly like one added later. A copy left on spec.Env would
// also SHADOW the projected Secret in the running container — Kubernetes `env`
// beats `envFrom` — so every later edit or delete would be silently ignored by
// the process.
//
// A ValueFrom entry stays exactly where it is: it is a Secret key reference,
// not a literal (the shape a bex.yml fromDatabase reference resolves to). A
// name outside core.ValidEnvKey never reaches here — create refuses it
// (checkSpecEnv, w8/027) instead of leaving it on spec.Env, where it
// read as Blueprint-managed and no env verb could remove it.
func takeCreateEnvLiterals(spec *appv1alpha1.AppSpec) map[string]string {
	var literals map[string]string
	kept := make([]appv1alpha1.EnvVar, 0, len(spec.Env))
	for _, item := range spec.Env {
		if item.ValueFrom != nil {
			kept = append(kept, item)
			continue
		}
		if literals == nil {
			literals = map[string]string{}
		}
		literals[item.Name] = item.Value
	}
	if literals == nil {
		return nil
	}
	if len(kept) == 0 {
		kept = nil
	}
	spec.Env = kept
	return literals
}

// nameHolder is the App that already claims name in the exactly-one
// workspace this create targets (w4/m19): tenantID's own object name
// (CRName(tenantID, name)) first, then the bare name IF it belongs to that
// SAME tenant — a store-managed App created before this scheme shipped is
// still object-named bare (never renamed in place), so its own workspace must
// still see it as taken; a bare-named App belonging to a DIFFERENT tenant (or
// none) must not. tenantID == "" (store off / unbound caller) falls back to
// the single flat bare-name probe, the pre-migration behavior for that mode.
// A holder still being deleted is returned too: its object keeps the name
// until its teardown finishes, so the create takes a suffixed object name
// beside it (appObjectName, w2/m365) — unless a live service already took
// the name that way, which holds it instead. nil means the name is free.
func (s *Service) nameHolder(ctx context.Context, tenantID, name string) (*appv1alpha1.App, error) {
	holder, err := s.nameObjectHolder(ctx, tenantID, name)
	if err != nil || holder == nil {
		return holder, err
	}
	return s.LiveSuccessor(ctx, tenantID, name, holder)
}

// resourceNameHeld reports whether a live service keeps resource name name
// while none is shown as shown, the name the create is to show: it was renamed
// (w8/367), or its own name only maps onto the same one, as `parity-probe` and
// ` parity-probe ` do (w6/465). A deleted holder's name is free at once anyway
// (w2/m365).
func (s *Service) resourceNameHeld(ctx context.Context, name, shown string) (bool, error) {
	tenantID, _ := s.Tenant(ctx)
	holder, err := s.nameHolder(ctx, tenantID, name)
	if err != nil || holder == nil || !holder.DeletionTimestamp.IsZero() {
		return false, err
	}
	if core.DisplayedAppName(holder) == shown {
		return false, nil
	}
	// Under a suffixed resource name the create meets no holder, so a name
	// another service is shown as is refused here, with the store off too.
	taken, err := s.tenantNames(ctx)
	return !taken[shown], err
}

func (s *Service) nameObjectHolder(ctx context.Context, tenantID, name string) (*appv1alpha1.App, error) {
	get := func(objName string) (*appv1alpha1.App, error) {
		var a appv1alpha1.App
		err := s.Client.Get(ctx, client.ObjectKey{Namespace: s.AppNamespace(tenantID), Name: objName}, &a)
		if apierrors.IsNotFound(err) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		return &a, nil
	}
	if tenantID == "" {
		return get(name)
	}
	if a, err := get(core.CRName(tenantID, name)); a != nil || err != nil {
		return a, err
	}
	a, err := get(name)
	if err != nil || a == nil || a.Labels[core.LabelTenant] != tenantID {
		return nil, err
	}
	return a, nil
}

// stackAppPlan is a stack create that passed its plan: the App as the create
// writes it, with the workspace, environment and seed its write tail needs.
type stackAppPlan struct {
	app         *appv1alpha1.App
	tenantID    string
	environment core.EnvironmentAssignment
	seed        createSeed
}

// planStackApp is a stack create up to its first write: it stamps the tenant
// labels and runs the interactive create's plan (planNewApp, w5/m116). A
// Blueprint preview runs it for each service the apply would create (w5/m126).
func (s *Service) planStackApp(ctx context.Context, req CreateRequest, desired appv1alpha1.AppSpec) (stackAppPlan, error) {
	if err := s.validateNewSpecMaintenanceMode(ctx, req.Name, desired); err != nil {
		return stackAppPlan{}, err
	}
	a := &appv1alpha1.App{}
	a.Name = req.Name
	a.Namespace = s.Namespace
	a.Spec = desired
	resourcemeta.StampRegion(a, req.Region)
	// Resolve the caller's tenant; used both for the tenant label and the
	// store row. Empty when the store is off or the caller is unbound.
	tenantID := ""
	if s.Workspace != nil {
		if t, ok := s.Tenant(ctx); ok {
			tenantID = t
		}
	}
	if tenantID != "" {
		// The stack path shares create's naming so it never re-introduces the
		// bare-name collision create() closed. A live holder is the plan's to
		// refuse (its admission dry-run meets the name).
		holder, err := s.nameHolder(ctx, tenantID, req.Name)
		if err != nil {
			return stackAppPlan{}, err
		}
		a.Name = appObjectName(tenantID, req.Name, holder != nil && !holder.DeletionTimestamp.IsZero())
		a.Labels = map[string]string{core.LabelTenant: tenantID, core.LabelServiceName: req.Name}
		// Land the CR (and its clone/pull Secrets, written to a.Namespace) in the
		// workspace's own namespace under per-tenant isolation (ADR043), matching
		// where the projector projects it; AppNamespace == s.Namespace when off.
		a.Namespace = s.AppNamespace(tenantID)
	}
	if err := s.resolveBlueprintBranch(ctx, tenantID, req, &a.Spec); err != nil {
		return stackAppPlan{}, err
	}
	environment, err := core.ResolveEnvironmentForCreate(ctx, s.Environments, req.EnvironmentID, tenantID)
	if err != nil {
		return stackAppPlan{}, err
	}
	stampEnvironmentMembership(a, environment)
	if err := s.stampWorkspaceLayer(ctx, a, tenantID); err != nil {
		return stackAppPlan{}, err
	}
	// A Blueprint service's buildSource, resolved by the apply before any
	// write; a preview leaves a link to a build source the apply has yet to
	// create unresolved (its rules were checked at parse).
	var carrier *appv1alpha1.App
	if req.BuildSourceID != "" {
		start := linkStartCommand(a.Spec.Type, req.StartCommand, req.Command)
		link, _, linked, err := s.buildSourceLink(ctx, tenantID, req.BuildSourceID, a.Spec.Type, &start, req.startIsDockerCommand, "", bothCommands)
		if err != nil {
			return stackAppPlan{}, err
		}
		a.Spec.BuildSource, carrier = link, linked
	}
	if err := s.configureNewImageCompatibility(ctx, &a.Spec, sourceForImageRules(a.Spec, carrier), req.Port > 0); err != nil {
		return stackAppPlan{}, err
	}
	// Persist the initialDeployHook command for echo-back on reads (w2/m45).
	// The ran-once annotation is added by a later apply once the operator has
	// recorded the hook's success; planStackApp only stores the command.
	if req.InitialDeployHook != "" {
		if a.Annotations == nil {
			a.Annotations = map[string]string{}
		}
		a.Annotations[initialDeployHookAnnotation] = req.InitialDeployHook
	}
	if len(req.waitForServices) > 0 {
		metav1.SetMetaDataAnnotation(&a.ObjectMeta, appv1alpha1.AnnotationWaitForServices, strings.Join(req.waitForServices, ","))
	}
	// No env-literal move here: this is the Blueprint/stack create path, where
	// spec.Env is manifest-owned and re-applied on every sync
	// (applyCreateToSpec's `dst.Env = want.Env`). Seeding those into the mutable
	// store would make two writers of the same key and revert a dashboard edit
	// on the next sync — which is exactly what render.yaml's `sync: false` (and
	// bex's existing EnvSeeder for it) exists to opt out of. Only the
	// store-owned values (initialSeedEnv) go there.
	seed := createSeed{files: req.SecretFiles, env: req.initialSeedEnv}
	if err := s.planNewApp(ctx, req, a, tenantID, seed); err != nil {
		return stackAppPlan{}, err
	}
	return stackAppPlan{app: a, tenantID: tenantID, environment: environment, seed: seed}, nil
}

// materializeNewApp is the shared write tail of create and createFromStack, run
// once the caller has shaped the CR (object name, namespace, spec, tenant +
// environment labels, and any annotations): the store row + its first deploy
// record when the store is on — with the UNIQUE(tenant_id, name) ErrConflict
// backstop behind both callers' duplicate pre-checks (a concurrent duplicate
// create that slips past them still surfaces as ErrConflict here, never an
// unclassified 500) and the managed-by/app-id/workspace/slug stamps — then the
// LabelAppID fallback mint for a store-less create, the clone + external-
// registry pull Secrets, and Touch → writeNewApp → Kick → view.
//
// The source-of-truth row is written before the CR so the CR can be stamped
// with the row id and its initial deploy history exists as soon as create
// succeeds; if any later step fails, remove that row again — otherwise the
// projector can resurrect a service the API reported as failed, potentially
// from the store's narrower projection of the desired spec (for example after
// a stale CRD rejects a newly added field). That applies to the stack path
// too: "the next apply re-converges" only helps if a next apply ever comes.

// provisionAppIdentity opens the control-plane row (when the store is on and a
// tenant is resolved) and stamps the CR's identity: the managed-by/app-id/
// workspace labels the projector and lifecycle verbs key on, plus the globally
// unique slug that drives the platform host. It pins the first build to the
// commit the first deploy row records. It returns the created row's id (empty
// when no row was written, so the caller knows whether to roll back) and the
// first deploy id the create opened.
func (s *Service) provisionAppIdentity(ctx context.Context, req CreateRequest, a *appv1alpha1.App, tenantID string, environment core.EnvironmentAssignment) (createdRowID, firstDeployID string, err error) {
	if a.Labels == nil {
		a.Labels = map[string]string{}
	}
	if s.Store != nil && tenantID != "" {
		// The branch tip this create will build, resolved best-effort.
		firstCommit := s.resolveDeployCommit(ctx, tenantID, req.Repo, a.Spec.Branch)
		// A linked service builds nothing: its first deploy names the source's
		// build. CreateApp finds the one of a source that has not built yet.
		if s.NewServiceBuild != nil && buildSourceLinkImage(a.Spec.BuildSource) != "" {
			var err error
			if a.Spec.BuildSource, firstCommit, err = s.NewServiceBuild(ctx, a); err != nil {
				return "", "", err
			}
		}
		// A repository with no commits has nothing to build: the service waits
		// for its first deploy instead of opening one that can only fail, as
		// Render's isGithubRepoEmpty does (w4/m995).
		repoEmpty := firstCommit.Hash == "" && core.AppRepoEmpty(ctx, s.Commits, tenantID, a)
		if repoEmpty {
			metav1.SetMetaDataAnnotation(&a.ObjectMeta, appv1alpha1.AnnotationRepoEmpty, "true")
		}
		createCtx := ctx
		if req.Repo != "" {
			createCtx = store.WithDeployRuntime(ctx, core.EffectiveRuntime(a.Spec, a.Spec.Type))
		}
		row, err := s.Store.CreateApp(createCtx, store.App{
			ID:               req.buildSource.rowID(),
			DisplayName:      a.Spec.DisplayName,
			ScopeProjectID:   req.buildSource.scope(),
			BuildSourceID:    cmp.Or(core.BuildSourceIDOf(a), req.BuildSourceID),
			BuildSourceImage: buildSourceLinkImage(a.Spec.BuildSource),
			TenantID:         tenantID,
			Name:             req.Name,
			// The service type the projector needs to derive spec.expose
			// (w6/m46 t001). Recorded once here — spec.type is immutable, so
			// no later write path revisits it.
			Type:                 a.Spec.Type,
			ContainerPolicy:      a.Spec.ContainerPolicy,
			PortMode:             a.Spec.PortMode,
			InitialDisk:          a.Spec.Disk.DeepCopy(),
			Repo:                 req.Repo,
			GitHubRepoID:         req.githubRepoID,
			Image:                req.Image,
			RegistryCredentialID: clonePtr(a.Spec.RegistryCredentialID),
			Branch:               a.Spec.Branch,
			Port:                 a.Spec.Port,
			Replicas:             a.Spec.Replicas,
			Tier:                 a.Spec.Tier,
			ProjectID:            environment.ProjectID,
			EnvironmentID:        environment.ID,
			// Provenance for the first deploy row CreateApp opens (w9/001).
			FirstDeployCommit: firstCommit,
			SkipFirstDeploy:   repoEmpty || req.noFirstDeploy,
			// Withheld from the projector until this create's own App exists
			// (writeInitialApp completes it). A pass in between would create
			// the App from the row's narrower projection, and this create's
			// write would then meet it as a name already in use (w33/029).
			CreationPending: true,
			// A re-created service's App beside its predecessor's (w2/m365).
			ObjectName: suffixedObjectName(a.Name, tenantID, req.Name),
		})
		if err != nil {
			// A build source's taken name keeps its own sentinel for
			// createBuildSourceCarrier's refusal (w9/m180 t004).
			if errors.Is(err, store.ErrBuildSourceNameTaken) {
				return "", "", err
			}
			if errors.Is(err, store.ErrServiceLabelTaken) {
				return "", "", errServiceNameInUse(req.label)
			}
			if errors.Is(err, store.ErrConflict) {
				return "", "", errServiceNameInUse(req.Name)
			}
			return "", "", fmt.Errorf("creating service record: %w", err)
		}
		// Stamp the managed-by + app-id labels so the projector's byID index
		// finds this CR on its next pass (avoiding a duplicate create) and
		// lifecycle verbs (suspend/scale/plan) have an app-id to write through.
		stampAppIdentity(a, tenantID, row.ID, true)
		core.SetGitHubRepoID(a, row.GitHubRepoID)
		s.stampManagedOIDC(ctx, a, tenantID)
		// Build the commit the row records, as every later trigger does: a
		// push landing before the build starts must not leave the row naming a
		// commit that was never built (w5/138). An unresolved tip builds the
		// branch.
		if firstCommit.Hash != "" {
			a.Spec.BuildCommit = firstCommit.Hash
		}
		// If the build source's first build went live between buildSourceLink
		// and CreateApp, CreateApp adopted that build's image on the row;
		// mirror it onto the CR before writeInitialApp creates it (w37/031).
		if a.Spec.BuildSource != nil && a.Spec.BuildSource.Image == "" && row.BuildSourceImage != "" {
			a.Spec.BuildSource.Image = row.BuildSourceImage
		}
		// The globally-unique slug (w4/m19) drives the platform host
		// (operator effectiveHosts) — never req.Name, which is only
		// workspace-unique and can collide across tenants.
		a.Spec.Subdomain = row.Slug
		createdRowID, firstDeployID = row.ID, row.FirstDeployID
	}
	// The control-plane row already supplied its canonical id above. A direct
	// API create has no row, so persist an equally Render-shaped service id on
	// the CR; all later reads and lifecycle verbs can resolve it by label.
	if a.Labels[core.LabelAppID] == "" {
		stampAppIdentity(a, tenantID, cmp.Or(req.buildSource.rowID(), ids.New(store.ServiceIDKind(a.Spec.Type))), false)
	}
	return createdRowID, firstDeployID, nil
}

// Resolve creation defaults before dry-run or any durable write. Existing
// services never pass through this helper during Blueprint synchronization.
//
// Two independent decisions (ADR089 § Port slice decisions, w6/m148): every
// new service but a static site, native runtimes included (w32/m462), gets the
// render-v1 container policy where BEX_IMAGE_COMPATIBILITY_WORKSPACES admits
// its workspace, while only a new Docker or image web or private service —
// Git-built or prebuilt (w6/095) — serves on its image's TCP ports, in every
// workspace unless BEX_PRIVATE_IMAGE_PORTS=off.
//
// source carries the fields that decide it (repo, image, runtime, builder):
// spec itself, or for a service linked to a build source its carrier's
// (sourceForImageRules).
func (s *Service) configureNewImageCompatibility(ctx context.Context, spec *appv1alpha1.AppSpec, source appv1alpha1.AppSpec, explicitPort bool) error {
	if runsContainerPolicy(source) && s.imageCompatibilityAdmits(ctx) {
		spec.ContainerPolicy = appv1alpha1.ContainerPolicyRenderV1
	}
	if !followsImagePortRules(source) || (source.Repo == "" && source.Image == "") || s.PrivateImagePortsDisabled {
		return nil
	}
	mode, err := imagePortModeFor(spec.Type, spec.Port, explicitPort)
	if err != nil {
		return err
	}
	if mode != "" {
		spec.PortMode = mode
	}
	return nil
}

// imagePortModeFor selects the image-port mode for a web or private service
// and refuses reserved explicit ports (ADR089, w4/m243, w36/m834).
func imagePortModeFor(svcType string, port int32, explicitPort bool) (string, error) {
	if explicitPort && (svcType == appv1alpha1.TypePrivateService || svcType == appv1alpha1.TypeWebService) {
		if err := validateServicePort(port); err != nil {
			return "", err
		}
	}
	switch svcType {
	case appv1alpha1.TypePrivateService:
		if explicitPort {
			return appv1alpha1.PortModeImageConfiguredV1, nil
		}
		return appv1alpha1.PortModeImageV1, nil
	case appv1alpha1.TypeWebService:
		if explicitPort {
			return appv1alpha1.PortModeWebImageConfiguredV1, nil
		}
		return appv1alpha1.PortModeWebImageV1, nil
	default:
		return "", nil
	}
}

// runsContainerPolicy is the one predicate for which services a widened
// container policy applies to: every service but a static site, whose files
// bex serves itself. Docker and image services run it since w6/m149, native
// runtimes since w32/m462: Render runs both under its measured capability set,
// and Passenger Standalone's watchdog cannot start without SETGID. Creation
// and the operator-run migration share it.
func runsContainerPolicy(spec appv1alpha1.AppSpec) bool {
	return spec.Type != appv1alpha1.TypeStaticSite
}

// followsImagePortRules is whether a new web or private service serves on its
// image's ports (ADR089 § Port slice decisions): Docker and image services
// only. A native runtime keeps its configured port, as on Render.
func followsImagePortRules(spec appv1alpha1.AppSpec) bool {
	return spec.Type != appv1alpha1.TypeStaticSite &&
		(spec.Image != "" || spec.Runtime == "docker" || spec.Builder == "dockerfile")
}

// reconcilePortMode transitions spec.PortMode (and spec.Port when clearing an
// unconfigured image-discovered port) when a web or private service moves
// between a native runtime and a Docker/image source (w36/m834 t005,
// mirroring configureNewImageCompatibility's create-time rules).
func reconcilePortMode(spec *appv1alpha1.AppSpec, source appv1alpha1.AppSpec, privateImagePortsDisabled bool) (port int32, mode string, changed bool, err error) {
	if spec.Type != appv1alpha1.TypeWebService && spec.Type != appv1alpha1.TypePrivateService {
		return spec.Port, spec.PortMode, false, nil
	}
	beforePort, beforeMode := spec.Port, spec.PortMode
	if followsImagePortRules(source) && (source.Repo != "" || source.Image != "") && !privateImagePortsDisabled {
		if !spec.HasImagePorts() {
			explicit := spec.Port != 0 && spec.Port != appv1alpha1.DefaultPort
			nextMode, err := imagePortModeFor(spec.Type, spec.Port, explicit)
			if err != nil {
				return spec.Port, spec.PortMode, false, err
			}
			spec.PortMode = nextMode
		}
	} else if !followsImagePortRules(source) && spec.HasImagePorts() {
		spec.PortMode = ""
		if !appv1alpha1.IsConfiguredPortMode(beforeMode) {
			spec.Port = appv1alpha1.DefaultPort
		}
	}
	return spec.Port, spec.PortMode, spec.Port != beforePort || spec.PortMode != beforeMode, nil
}

func (s *Service) imageCompatibilityAdmits(ctx context.Context) bool {
	if s.ImageCompatibilityWorkspaces["*"] {
		return true
	}
	tenantID, ok := s.Tenant(ctx)
	return ok && s.ImageCompatibilityWorkspaces[tenantID]
}

// workspaceCreateLeaser serializes the service and build source creates of
// one workspace (store.PGStore.WithWorkspaceCreateLease).
type workspaceCreateLeaser interface {
	WithWorkspaceCreateLease(ctx context.Context, tenantID string, fn func() error) error
}

// materializeNewApp writes a new service or build source holding the
// workspace's create lease. A build source widens the namespace's App quota
// and then writes its App; a service create racing in between could otherwise
// take that slot and land one over the plan cap (ADR097 quota residual,
// w9/m180 t005). The lease is a row, not a Postgres lock, so a create holds no
// pooled connection while it waits or works, and Postgres and Key Value
// creates in the workspace do not queue behind it.
func (s *Service) materializeNewApp(ctx context.Context, req CreateRequest, a *appv1alpha1.App, tenantID string, environment core.EnvironmentAssignment, seed createSeed) (AppView, error) {
	leaser, ok := s.Store.(workspaceCreateLeaser)
	if !ok || tenantID == "" {
		return s.materializeNewAppLocked(ctx, req, a, tenantID, environment, seed)
	}
	var view AppView
	err := leaser.WithWorkspaceCreateLease(ctx, tenantID, func() error {
		var err error
		view, err = s.materializeNewAppLocked(ctx, req, a, tenantID, environment, seed)
		return err
	})
	return view, err
}

func (s *Service) materializeNewAppLocked(ctx context.Context, req CreateRequest, a *appv1alpha1.App, tenantID string, environment core.EnvironmentAssignment, seed createSeed) (AppView, error) {
	// A freshly minted workspace's tea-* namespace may not exist yet (the
	// NamespaceReconciler only converges it on its resync tick) — ensure it
	// before any write below (projection Secrets included) lands there (w2/026).
	if err := s.EnsureWorkspaceNamespace(ctx, tenantID); err != nil {
		return AppView{}, err
	}
	var createdRowID string
	rollbackStoreRow := func(cause error) error {
		if createdRowID == "" || s.Store == nil {
			return cause
		}
		rollbackCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		var err error
		if rollback, ok := s.Store.(interface {
			RollbackAppCreation(context.Context, string) error
		}); ok {
			err = rollback.RollbackAppCreation(rollbackCtx, createdRowID)
		} else {
			err = s.Store.DeleteApp(rollbackCtx, createdRowID)
		}
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return errors.Join(cause, fmt.Errorf("rolling back service record: %w", err))
		}
		createdRowID = ""
		if s.Kick != nil {
			s.Kick()
		}
		return cause
	}
	rowID, firstDeployID, err := s.provisionAppIdentity(ctx, req, a, tenantID, environment)
	if err != nil {
		return AppView{}, err
	}
	createdRowID = rowID
	if req.buildSource != nil && s.EnsureNamespaces != nil {
		// Widen the App count quota for the carrier row just written, so its
		// App fits beside the services (roomForBuildSources) — and narrow it
		// again if the create rolls back.
		rollbackRow := rollbackStoreRow
		rollbackStoreRow = func(cause error) error {
			cause = rollbackRow(cause)
			if err := s.EnsureNamespaces(context.WithoutCancel(ctx), tenantID); err != nil {
				cause = errors.Join(cause, fmt.Errorf("return the build source's quota room: %w", err))
			}
			return cause
		}
		if err := s.EnsureNamespaces(ctx, tenantID); err != nil {
			return AppView{}, rollbackStoreRow(fmt.Errorf("make room for the build source: %w", err))
		}
	}
	s.pruneUnpairableSiblings(&a.Spec, s.ownPlatformHost(a))
	if err := s.ensureHostsClaimable(ctx, a); err != nil {
		return AppView{}, rollbackStoreRow(err)
	}
	if createdRowID != "" {
		if claims, _, ok := s.managedDomainClaims(a); ok {
			declarations := s.claimDeclarations(a)
			rows, err := claims.ReplaceDomainClaims(ctx, createdRowID, declarations)
			if err != nil {
				return AppView{}, rollbackStoreRow(errClaimServiceDomains(err))
			}
			applyVerifiedDomainClaims(&a.Spec, rows)
		} else if err := s.Store.ReplaceDomains(ctx, createdRowID, a.Spec.Host, a.Spec.Hosts); err != nil {
			return AppView{}, rollbackStoreRow(errClaimServiceDomains(err))
		}
	}
	if err := s.checkServingDomain(ctx, a); err != nil {
		return AppView{}, rollbackStoreRow(err)
	}
	// A private-connection repo gets a fresh clone token + spec.cloneSecret so
	// its first build authenticates. create-owned only: never set on a spec
	// that already hand-pointed cloneSecret elsewhere.
	if a.Spec.CloneSecret == "" {
		secretName, err := s.ensureCloneSecret(ctx, a)
		if err != nil {
			return AppView{}, rollbackStoreRow(err)
		}
		a.Spec.CloneSecret = secretName
	}
	if checksGated(a.Spec) {
		if err := s.requireChecksPermitted(ctx, a); err != nil {
			return AppView{}, rollbackStoreRow(err)
		}
	}
	pullSecretName, err := s.ensureExternalRegistryPullSecret(ctx, a)
	if err != nil {
		return AppView{}, rollbackStoreRow(err)
	}
	a.Spec.ExternalRegistryPullSecret = pullSecretName
	// A service born into a workspace whose builds the sweeper stopped this
	// month carries the stop from birth: otherwise its first build starts
	// before the next sweep marks it, and a started build runs to completion.
	// Covers every create funnel — the interactive create, build-source
	// carriers, and the stack upsert — which all share this write tail. The
	// stack apply seeds the assessment from its shared listing (adding no
	// read); every other caller lists the tenant here.
	s.stampInheritedBuildMinutesStop(ctx, a, tenantID, req.buildMinutesStop)
	// A service born into a workspace the included-bandwidth sweeper has
	// spun down this month is born suspended with the sweeper's hold, as
	// every existing service of the workspace is: without it the newborn's
	// first deploy runs and serves traffic until the next sweep. The store
	// row owns spec.suspended (the projector carries it onto the CR), so a
	// stamped hold lands on the row too, before writeInitialApp completes
	// its pending release — as suspendForBilling writes both. Carriers are
	// never stamped (stampBandwidthHoldAtBirth). The suspender_added fact
	// the sweeper's hold records is recorded after the write lands, below.
	bornBandwidthHeld := s.stampBandwidthHoldAtBirth(ctx, a, tenantID)
	if bornBandwidthHeld && createdRowID != "" {
		if err := s.Store.SetAppSuspended(ctx, createdRowID, true); err != nil {
			return AppView{}, rollbackStoreRow(err)
		}
	}
	// Every other deploy-opening path stamps this; create was the one that left
	// the operator to infer the release from whatever metadata generation it
	// read first — so a write racing its first reconcile made it report a
	// release the deploy row had never heard of, which reads as a supersede and
	// closed brand-new deploys canceled (w6/m46 t004).
	resourcemeta.StampRelease(a, store.FirstDeployGeneration, s.Now())
	if req.noFirstDeploy {
		metav1.SetMetaDataAnnotation(&a.ObjectMeta, appv1alpha1.AnnotationAwaitingFirstDeploy, "true")
	}
	labelNewBlueprintResource(ctx, a)
	if err := s.writeInitialApp(ctx, req, a, seed, createdRowID, func(cause error) (error, bool) {
		cause = rollbackStoreRow(cause)
		return cause, createdRowID == ""
	}); err != nil {
		return AppView{}, err
	}
	if bornBandwidthHeld {
		// The birth hold's suspender_added, as the sweeper's hold records
		// one (suspendForBilling): recorded only once the create landed.
		s.recordPlatformSuspenders(ctx, a, nil)
	}
	if s.Kick != nil {
		s.Kick()
	}
	// The operator has not run yet, so the response would describe the default
	// port; report the one a literal PORT selects, as the next read will
	// (w8/169). Local to this response: status is the operator's to write.
	a.Status.EnvPort = provisionalEnvPort(a, seed)
	if req.buildSource != nil {
		req.buildSource.created = a.DeepCopy()
	}
	v := s.view(a)
	v.LatestDeployID = firstDeployID
	// A build source is not a service (w2/m254).
	if req.buildSource == nil {
		s.RecordServiceCreated(ctx, tenantID)
	}
	s.ObserveProductActivity(ctx, core.ProductActivity{WorkspaceID: tenantID, ResourceID: a.Labels[core.LabelAppID], ResourceType: effectiveType(a.Spec.Type), EventType: "created"})
	return v, nil
}

// stampAppIdentity stamps the labels a new App's CR is written with: its app id,
// and — when the store manages it — the managed-by and workspace labels the
// projector's byID index and the lifecycle verbs key on.
func stampAppIdentity(a *appv1alpha1.App, tenantID, appID string, managed bool) {
	if a.Labels == nil {
		a.Labels = map[string]string{}
	}
	if managed {
		a.Labels[store.LabelManagedBy] = store.ManagedByValue
		a.Labels[store.LabelWorkspace] = tenantID
	}
	a.Labels[core.LabelAppID] = appID
}

// stampManagedOIDC gives a new managed App the projector's Managed OIDC
// label before its first release: the operator reads it once per release, so
// waiting for the next projector pass would leave a Pro service created with
// a provider's trigger variable without its token until it deployed again. A failed plan read
// is logged and leaves the label to that pass: the row already exists, and a
// create is not refused over a token.
func (s *Service) stampManagedOIDC(ctx context.Context, a *appv1alpha1.App, tenantID string) {
	if !s.ManagedOIDC || core.IsBuildSource(a) {
		return
	}
	plan, ok, err := s.WorkspacePlanOf(ctx, tenantID)
	if err != nil {
		log.Printf("apps: Managed OIDC label for %s: %v (the projector stamps it)", a.Name, err)
		return
	}
	if v := store.ManagedOIDCLabel(ok, plan); v != "" {
		a.Labels[appv1alpha1.LabelManagedOIDC] = v
	}
}

// errServiceNameInUse is the refusal of a name another service in the
// workspace was created as or is displayed as — one wording for a create's
// plan, its store write and a rename, so a dry-run answers what the call does.
func errServiceNameInUse(name string) error {
	return core.NewNameInUseError(name, fmt.Sprintf("name %q is already in use", name))
}

// renderNameInUse is Render's service create's answer to a name in use, 400
// `name: (<name>) already in use`, when that is what err refuses, else nil.
// REST answers it and the MCP create tools relay it; GraphQL keeps CONFLICT.
func renderNameInUse(err error) error {
	var inUse *core.NameInUseError
	if !errors.As(err, &inUse) {
		return nil
	}
	return resourcemeta.ServiceCreateNameInUse(inUse.Name)
}

// refusesServiceName reports whether err is errServiceNameInUse for name: a
// create is refused for its resource name or for its label.
func refusesServiceName(err error, name string) bool {
	var inUse *core.NameInUseError
	return errors.As(err, &inUse) && inUse.Name == name
}

// errClaimServiceDomains wraps a failure to claim a new service's hosts; a
// host another service holds is errDomainInUse. The create's plan and its
// claim write answer with it alike.
func errClaimServiceDomains(err error) error {
	if errors.Is(err, store.ErrConflict) {
		err = errDomainInUse()
	}
	return fmt.Errorf("claim service domains: %w", err)
}

// serviceCountCap is the plan's cap on services per workspace (the
// count/apps.app.bex.co quota that replaced the app-code BEX_MAX_SERVICES
// check, ADR043 D3, w3/m34). Its refusal, like an invalid field's, maps to the
// Render-shaped error docs/ADR006-bex-api.md § Per-workspace resource caps
// names, instead of a raw Kubernetes admission error surfacing as a 500.
var serviceCountCap = core.CountCap{Key: store.AppsQuotaCountKey, Noun: "service"}

// linksInitialGroups reports that the new service links environment groups
// as its App is written: a Blueprint's fromGroup names or the create form's
// EnvGroupIDs.
func (r CreateRequest) linksInitialGroups() bool {
	return len(r.initialEnvGroups) > 0 || len(r.EnvGroupIDs) > 0
}

// writeInitialApp writes a new App and then releases its row to the projector,
// keeping group attachment and that release inside the create compensation
// boundary. Existing Apps never enter this path; their normal link/rollout
// policy continues to apply.
func (s *Service) writeInitialApp(ctx context.Context, req CreateRequest, a *appv1alpha1.App, seed createSeed, rowID string, rollbackRow func(error) (error, bool)) error {
	var operationalSecrets []*corev1.Secret
	captureOperational := func(cause error) error {
		captureCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		for _, own := range []struct {
			name string
			ok   bool
		}{
			{a.Spec.CloneSecret, a.Spec.CloneSecret == appv1alpha1.CloneSecretName(a.Name)},
			{a.Spec.ExternalRegistryPullSecret, appv1alpha1.IsExternalRegistryPullSecretName(a.Name, a.Spec.ExternalRegistryPullSecret)},
		} {
			if !own.ok {
				continue
			}
			secret := &corev1.Secret{}
			if err := s.Client.Get(captureCtx, client.ObjectKey{Namespace: a.Namespace, Name: own.name}, secret); err != nil {
				if !apierrors.IsNotFound(err) {
					cause = errors.Join(cause, err)
				}
				continue
			}
			operationalSecrets = append(operationalSecrets, secret)
		}
		return cause
	}
	cleanupOperational := func(cause error) error {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		for _, secret := range operationalSecrets {
			// Releasing the durable name allows a replacement to reuse or
			// update this Secret. Its newer version belongs to that request.
			err := s.Client.Delete(cleanupCtx, secret, client.Preconditions{UID: &secret.UID, ResourceVersion: &secret.ResourceVersion})
			if err != nil && !apierrors.IsNotFound(err) && !apierrors.IsConflict(err) {
				cause = errors.Join(cause, err)
			}
		}
		return cause
	}
	linksGroups := req.linksInitialGroups()
	fail := func(cause error) error {
		if cause != nil && rollbackRow != nil {
			if rowID != "" && linksGroups {
				cause = captureOperational(cause)
			}
			var removed bool
			cause, removed = rollbackRow(cause)
			if removed && rowID != "" && linksGroups {
				cause = cleanupOperational(cause)
			}
		}
		return cause
	}
	// The row was written withheld from the projector (provisionAppIdentity):
	// it is released once the App below exists and enforces what its workspace
	// and its environment have saved by then.
	complete := func() error {
		if err := s.SettleNew(ctx, s.Environments, a, a.Spec.EnvironmentIPAllowList); err != nil {
			return err
		}
		if rowID == "" {
			return nil
		}
		return s.Store.CompleteAppCreation(ctx, rowID)
	}
	created := false
	var err error
	if !linksGroups {
		if err = s.writeNewApp(ctx, req.Name, a, seed); err != nil {
			return fail(err)
		}
		created = true
		err = complete()
	} else {
		if s.EnvGroups == nil {
			return fail(core.ErrSecretsUnavailable)
		}
		// A Blueprint names its groups; the create form names them by id.
		withGroups, refs := s.EnvGroups.WithInitialEnvGroups, req.initialEnvGroups
		if len(req.EnvGroupIDs) > 0 {
			withGroups, refs = s.EnvGroups.WithInitialEnvGroupIDs, req.EnvGroupIDs
		}
		err = withGroups(ctx, refs, a, func() error {
			if err := requireDeployAuthority(ctx, s); err != nil {
				return err
			}
			if err := s.writeNewApp(ctx, req.Name, a, seed); err != nil {
				return err
			}
			created = true
			return nil
		}, func() error {
			if err := requireDeployAuthority(ctx, s); err != nil {
				return err
			}
			return complete()
		})
	}
	if err == nil {
		return nil
	}
	if rowID != "" || created {
		err = captureOperational(err)
	}
	// The create's seeds were prepared with the first write: erase their
	// name-addressed paths while the durable identity still prevents a
	// same-name replacement.
	if created && !seed.empty() && s.CreateSecrets != nil {
		seedCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		err = errors.Join(err, s.CreateSecrets.AbortCreateSecrets(seedCtx, req.Name, a))
		cancel()
	}
	// A completion write can commit before its connection fails. Remove the
	// durable row before the CR so the projector cannot recreate a narrower
	// fallback spec. If removal fails, retain the CR rather than allow reconstruction.
	if rollbackRow != nil {
		var removed bool
		err, removed = rollbackRow(err)
		if !removed {
			return err
		}
	}
	// Only this request's fresh durable identity or successfully created App
	// authorizes deleting its generated operational credentials. Arbitrary
	// caller-supplied references and reusable group Secrets are never touched.
	if rowID != "" || created {
		err = cleanupOperational(err)
	}
	if !created {
		return err
	}
	rollbackCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	var deleteOptions []client.DeleteOption
	if a.UID != "" {
		deleteOptions = append(deleteOptions, client.Preconditions{UID: &a.UID})
	}
	if deleteErr := s.Client.Delete(rollbackCtx, a, deleteOptions...); deleteErr != nil && !apierrors.IsNotFound(deleteErr) {
		err = errors.Join(err, fmt.Errorf("rollback initial App: %w", deleteErr))
	}
	return err
}

// writeNewApp makes create-time secret files AND literal env vars visible to
// the very first pod. Both projection Secrets and their App references are
// prepared before the App exists; after Kubernetes assigns the App UID, Commit
// adopts them. Every failure removes the pre-created projections and their
// OpenBao paths. A create that seeds neither still prepares, so the leftovers
// of a crashed create under its name are released before it (w5/148).
func (s *Service) writeNewApp(ctx context.Context, publicName string, a *appv1alpha1.App, seed createSeed) error {
	if s.CreateSecrets == nil {
		if !seed.empty() {
			return core.ErrSecretsUnavailable
		}
		return s.createAppWithAutoscalingGate(ctx, a)
	}
	// The prepared Secrets' whole ownerless life, prepare to commit, stays
	// within the bound past which another create may take them over (w5/135).
	ctx, cancel := context.WithTimeout(ctx, core.CreateSecretsTimeout)
	defer cancel()
	if err := s.CreateSecrets.PrepareCreateSecrets(ctx, publicName, a, seed.files, seed.env); err != nil {
		if core.IsPublicError(err) {
			return err // its message is the caller's answer
		}
		return fmt.Errorf("prepare create secrets: %w", err)
	}
	abort := func(cause error) error {
		// Detached, so a client gone mid-create cannot strand the prepared
		// Secrets, and kept out of cause, whose message may be the answer.
		abortCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		if err := s.CreateSecrets.AbortCreateSecrets(abortCtx, publicName, a); err != nil {
			return core.HideCause(cause, fmt.Errorf("abort create secrets: %w", err))
		}
		return cause
	}
	if err := s.createAppWithAutoscalingGate(ctx, a); err != nil {
		return abort(err)
	}
	if err := s.CreateSecrets.CommitCreateSecrets(ctx, publicName, a); err != nil {
		cause := fmt.Errorf("commit create secrets: %w", err)
		if deleteErr := s.Client.Delete(ctx, a); deleteErr != nil && !apierrors.IsNotFound(deleteErr) {
			cause = errors.Join(cause, fmt.Errorf("roll back App: %w", deleteErr))
		}
		return abort(cause)
	}
	return nil
}

// Delete removes a service — the single implementation the three adapters
// delegate to. With the store on and the App store-managed (it carries the
// store's app-id label), it keeps the apps row as a durable retry anchor while
// deleting every external, name-keyed secret. The still-present row also blocks
// a same-name replacement from inheriting a partially purged OpenBao path. Only
// after cleanup succeeds is the row removed, followed by the CR; once the row is
// gone the projector makes a failed CR delete converge without resurrection.
// Store-less
// (or a hand-applied App with no row) deletes the CR directly, the same split
// suspend/resume follow. The operator's ownerRefs cascade everything it derived
// (Deployment/Service/Ingress/CronJob/NetworkPolicy); the one orphan left is the
// cert-manager TLS Secret (documented in docs/ADR006-bex-api.md). Unknown id =>
// core.ErrNotFound; unauthorized => core.ErrForbidden.
func (s *Service) Delete(ctx context.Context, name string) error {
	// The allowed row waits for the delete, which names it by the service's
	// type (deleteVerb, w9/m449); a refusal still records at once.
	//
	// An App already being deleted is ErrNotFound here, as a service that never
	// existed is (w8/366). The App's own delete is the last step below, so such
	// an App had every earlier one done, and repeating them would purge the
	// OpenBao paths, keyed by the service's name, of a service re-created under
	// that name beside this teardown (w2/m365).
	a, err := s.AuthorizeApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, name)
	if err != nil {
		return err
	}
	if err := s.requireUnprotected(ctx, a, "delete"); err != nil {
		return err
	}
	// codex round-8 #8: deletion is irreversible (store row + CR cascade + OpenBao
	// purge) — re-assert can_create uncached so a member revoked inside
	// PositiveTTL cannot tear down one last service.
	if err := s.AuthorizeAppFresh(ctx, core.RelCanCreate, a); err != nil {
		return err
	}
	// Unlink it from its env groups before anything irreversible: a failure
	// fails the delete, which a retry completes, so no group lists a deleted
	// service.
	if s.EnvGroupLinks != nil {
		if err := s.EnvGroupLinks.UnlinkApp(ctx, a); err != nil {
			return fmt.Errorf("unlink env groups: %w", err)
		}
	}
	// Remove the private-repo clone Secret bex-api wrote for it (docs/github-
	// integration.md) — the operator doesn't own it (no ownerRef), so the CR
	// delete cascade wouldn't. Best-effort: an absent Secret (public app) is fine.
	if err := s.deleteCloneSecret(ctx, a.Namespace, a.Name); err != nil {
		return fmt.Errorf("delete clone secret: %w", err)
	}
	// Same for the external-registry pull Secret (w2/m14) — no ownerRef (see
	// pullsecret.go), so it needs the same explicit delete.
	if err := s.deleteExternalRegistryPullSecrets(ctx, a.Namespace, a.Name); err != nil {
		return fmt.Errorf("delete registry pull secret: %w", err)
	}
	// Purge OpenBao env-var and secret-file paths — not owned by the App CR, so
	// they don't cascade with the CR delete and would otherwise linger forever.
	if s.SecretsEraser != nil {
		if err := s.SecretsEraser.PurgeApp(ctx, a); err != nil {
			return fmt.Errorf("purge app secrets: %w", err)
		}
	}
	if s.Store != nil {
		if id := managedAppID(a); id != "" {
			s.recordEgressIdentity(ctx, a, id)
			runs := s.cronRunsBeforeDelete(ctx, a)
			// An already-gone row is the intended end state, not an error (a
			// prior attempt may have completed the cleanup and row delete) —
			// fall through to delete the orphaned CR.
			if err := s.Store.DeleteApp(ctx, id); err != nil && !errors.Is(err, store.ErrNotFound) {
				return fmt.Errorf("delete source of truth: %w", err)
			}
			s.recordRetiredCronRuns(ctx, id, runs)
		}
	}
	// IgnoreNotFound: the CR may already be gone (a racing projector pass, or a
	// store-managed App whose row delete triggered a Kick) — the end state is
	// what matters.
	if err := client.IgnoreNotFound(s.Client.Delete(ctx, a)); err != nil {
		return err
	}
	// Its log stream override goes with it, as on Render. A failure is
	// logged, not returned: the service is gone, and the override list names
	// no resource that is gone.
	if s.LogStreamOverrides != nil {
		if err := s.LogStreamOverrides.RemoveOverrides(ctx, a.Labels[core.LabelTenant], core.AppPublicID(a)); err != nil {
			log.Printf("apps: %s: remove log stream override: %v", core.AppPublicID(a), err)
		}
	}
	// A caller that deferred allowed rows (a build source's delete) records
	// the action itself.
	if !core.DefersAllowedWriteAudit(ctx) {
		s.RecordAllowedWrite(ctx, deleteVerb(a.Spec.Type), core.RelCanCreate,
			cmp.Or(a.Labels[core.LabelTenant], core.DefaultTenant), core.ServiceTarget(core.AppPublicID(a)), core.AppPublicName(a))
	}
	return nil
}

// createVerb and deleteVerb name a service's create and delete in the audit
// log: a cron job's are Render's CreateCronJobEvent and DeleteCronJobEvent,
// every other type's CreateServerEvent and DeleteServerEvent (w9/m449).
func createVerb(serviceType string) string {
	return cronOr(serviceType, core.AuditVerbCreateCronJob, "apps.Create")
}

func deleteVerb(serviceType string) string {
	return cronOr(serviceType, core.AuditVerbDeleteCronJob, "apps.Delete")
}

func cronOr(serviceType, cronVerb, verb string) string {
	if serviceType == appv1alpha1.TypeCronJob {
		return cronVerb
	}
	return verb
}

// egressIdentityRecorder is an optional IntentStore extension, implemented by
// *store.PGStore: the usage meter's record of each App's egress identity.
type egressIdentityRecorder interface {
	RecordAppEgressIdentity(ctx context.Context, appID string, identity store.EgressIdentity) error
}

// Recording turns off silently if the production store stops implementing it.
var _ egressIdentityRecorder = (*store.PGStore)(nil)

// egressIdentityTimeout bounds the Ingress lookup so it cannot hold the
// delete or host change that records it.
const egressIdentityTimeout = 5 * time.Second

// recordEgressIdentity records the router names a's Ingresses carry now,
// before a change takes them away. A delete records them so the App's last
// hours of egress can still be metered (w6/121); a change that takes a host
// off it records them so the traffic the host served stays in its metrics
// (w6/m869, store.AppRouterNamesSince). The hourly meter records them too, but
// never sees an App or a host that came and went between two rollups.
// Best-effort: a failure is logged and never fails the change.
func (s *Service) recordEgressIdentity(ctx context.Context, a *appv1alpha1.App, appID string) {
	recorder, ok := s.Store.(egressIdentityRecorder)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, egressIdentityTimeout)
	defer cancel()
	routers, err := s.TraefikRouterNames(ctx, a)
	if err != nil {
		log.Printf("apps: %s: resolve egress routers: %v", appID, err)
		return
	}
	identity := store.EgressIdentity{Routers: routers, Direct: a.Spec.Type != appv1alpha1.TypeStaticSite}
	if err := recorder.RecordAppEgressIdentity(ctx, appID, identity); err != nil {
		log.Printf("apps: %s: record egress identity: %v", appID, err)
	}
}

// retiredCronRunRecorder is an optional IntentStore extension, implemented by
// *store.PGStore: the runs a deleted cron job's last hours are billed from.
type retiredCronRunRecorder interface {
	RecordRetiredCronRuns(ctx context.Context, appID string, runs []appv1alpha1.CronRun) error
}

var _ retiredCronRunRecorder = (*store.PGStore)(nil)

// cronRunsBeforeDelete reads the runs a cron job's status shows right before
// its row goes (w4/870). It reads them again because the steps since a was read
// take seconds, in which a run can end. Best-effort: without them the runs with
// an ended fact are still billed.
func (s *Service) cronRunsBeforeDelete(ctx context.Context, a *appv1alpha1.App) []appv1alpha1.CronRun {
	if a.Spec.Type != appv1alpha1.TypeCronJob {
		return nil
	}
	var fresh appv1alpha1.App
	if err := s.Client.Get(ctx, client.ObjectKeyFromObject(a), &fresh); err != nil {
		log.Printf("apps: %s: read cron runs before delete: %v", core.AppPublicID(a), err)
		return nil
	}
	return fresh.Status.Runs
}

// recordRetiredCronRuns keeps runs for the usage meter once the cron job's row
// is gone. Best-effort: a failure is logged and never fails the delete.
func (s *Service) recordRetiredCronRuns(ctx context.Context, appID string, runs []appv1alpha1.CronRun) {
	recorder, ok := s.Store.(retiredCronRunRecorder)
	if !ok || len(runs) == 0 {
		return
	}
	if err := recorder.RecordRetiredCronRuns(ctx, appID, runs); err != nil {
		log.Printf("apps: %s: record cron runs at delete: %v", appID, err)
	}
}

// recordRoutersBeforeHostChange is recordEgressIdentity for a store-managed
// App about to lose a host.
func (s *Service) recordRoutersBeforeHostChange(ctx context.Context, a *appv1alpha1.App) {
	if id := managedAppID(a); id != "" {
		s.recordEgressIdentity(ctx, a, id)
	}
}

// specFromCreate validates a CreateRequest and projects it onto a fresh App
// spec. Validation mirrors the internal create API (store/api.go) so both paths
// agree on what a valid App is: DNS-label name, one of repo/image, a known
// plan, sane port/replica bounds.
func specFromCreate(req CreateRequest) (appv1alpha1.AppSpec, error) {
	if err := core.CheckResourceName("name", req.Name); err != nil {
		return appv1alpha1.AppSpec{}, err
	}
	if err := validateCreateSource(req); err != nil {
		return appv1alpha1.AppSpec{}, err
	}
	svcType, err := normalizeType(req.Type)
	if err != nil {
		return appv1alpha1.AppSpec{}, err
	}
	if err := validateTypeSpecificCreate(svcType, req); err != nil {
		return appv1alpha1.AppSpec{}, err
	}
	healthCheckPath, err := normalizeHealthCheckPath(req.HealthCheckPath)
	if err != nil {
		return appv1alpha1.AppSpec{}, err
	}
	tier, err := normalizeTierForType(svcType, req.Plan, req.currentTier)
	if err != nil {
		return appv1alpha1.AppSpec{}, err
	}
	if err := checkPreDeployPlan(tier, req.PreDeployCommand); err != nil {
		return appv1alpha1.AppSpec{}, err
	}
	if err := validateMaintenanceEligibility(svcType, tier, req.MaintenanceMode); err != nil {
		return appv1alpha1.AppSpec{}, err
	}
	port, replicas, branch, autoDeploy, err := normalizeCreateDefaults(req)
	if err != nil {
		return appv1alpha1.AppSpec{}, err
	}
	// A Blueprint declares a disk inline with its service, so eligibility is
	// checked here rather than on a later attach — there is no moment when the
	// service exists without it.
	disk, err := validateCreateDisk(svcType, tier, replicas, req.Autoscaling != nil, req.Disk, req.currentDiskSizeGB)
	if err != nil {
		return appv1alpha1.AppSpec{}, err
	}
	// Create sets replicas directly, without going through Scale — gate it by the
	// same plan cap (w6/m118 t003) so a caller cannot simply create at N instead
	// of scaling to N. Autoscaling min/max is capped separately in autoscalingSpec.
	if err := checkInstanceCap(req.replicasField(), tier, replicas); err != nil {
		return appv1alpha1.AppSpec{}, err
	}
	runtime, builder, err := resolveBuildStrategy(svcType, req)
	if err != nil {
		return appv1alpha1.AppSpec{}, err
	}
	// The Dockerfile-build settings, refused as update refuses them where no
	// Dockerfile is built (w5/090), and on every static site (w33/m972).
	build := buildStrategy(appv1alpha1.AppSpec{Type: svcType, Repo: req.Repo, Image: req.Image, Runtime: runtime,
		Builder: builder, BuildCommand: req.BuildCommand})
	if refuse := dockerBuildSettingRefusal(svcType, build); refuse != nil {
		switch {
		case strings.TrimSpace(req.DockerfilePath) != "":
			return appv1alpha1.AppSpec{}, refuse("dockerfilePath")
		case strings.TrimSpace(req.DockerContext) != "":
			return appv1alpha1.AppSpec{}, refuse("dockerContext")
		}
	}
	// A build command only a native build runs, refused as update refuses it
	// (w33/m972). A prebuilt image refuses it with its own sentence.
	if req.Repo != "" {
		if err := checkBuildCommandRuns(build, req.BuildCommand); err != nil {
			return appv1alpha1.AppSpec{}, err
		}
	}
	// A static site that declares buildCommand builds through the native
	// toolchain so the declared command actually runs (Render's static build
	// environment); the auto/CNB path would silently ignore it (ADR029). The
	// toolchain default is the build plane's choice — runtime stays empty so
	// Render-shaped reads never surface an internal toolchain name.
	if svcType == appv1alpha1.TypeStaticSite && strings.TrimSpace(req.BuildCommand) != "" &&
		strings.TrimSpace(req.DockerfilePath) == "" && runtime == "" &&
		(builder == "" || builder == "auto") {
		builder = buildNative
	}
	buildFilter, err := normalizeBuildFilter(req.BuildFilter)
	if err != nil {
		return appv1alpha1.AppSpec{}, err
	}
	maintenanceMode, err := normalizeMaintenanceMode(req.MaintenanceMode)
	if err != nil {
		return appv1alpha1.AppSpec{}, err
	}
	notifyOnFail, err := normalizeNotifyOnFail(req.NotifyOnFail)
	if err != nil {
		return appv1alpha1.AppSpec{}, err
	}
	subdomainPolicy, err := normalizeSubdomainPolicy(req.SubdomainPolicy)
	if err != nil {
		return appv1alpha1.AppSpec{}, err
	}
	if err := core.ValidateAllowList(req.IPAllowList); err != nil {
		return appv1alpha1.AppSpec{}, err
	}
	spec := appv1alpha1.AppSpec{
		Type:            svcType,
		DisplayName:     req.label,
		Repo:            req.Repo,
		Image:           req.Image,
		Branch:          branch,
		Runtime:         runtime,
		BuildCommand:    commandText(req.BuildCommand),
		StartCommand:    commandText(req.StartCommand),
		Builder:         builder,
		RootDir:         req.RootDir,
		BuildFilter:     buildFilter,
		MaintenanceMode: maintenanceMode,
		DockerfilePath:  req.DockerfilePath,
		DockerContext:   storedDockerContext(req.RootDir, req.DockerContext),
		Port:            port,
		Replicas:        replicas,
		Tier:            tier,
		HealthCheckPath: healthCheckPath,
		Disk:            disk,
		MaxShutdownDelaySeconds: storedMaxShutdownDelaySeconds(
			disk != nil, req.MaxShutdownDelaySeconds,
		),
		// A copy: a Blueprint sync plans, then applies, one parsed request,
		// and an in-place edit of this spec's env must not reach the next
		// step's read of it (w8/302).
		Env:               slices.Clone(req.Env),
		AutoDeploy:        autoDeploy,
		AutoDeployTrigger: createAutoDeployTrigger(autoDeploy, req.AutoDeployChecksPass),
		NotifyOnFail:      notifyOnFail,
		SubdomainPolicy:   subdomainPolicy,
		PreDeployCommand:  commandText(req.PreDeployCommand),
		// The one-time hook keeps its own role (w8/m63): the operator runs it
		// after the first release is live, beside preDeployCommand (w33/m435).
		InitialDeployHook: commandText(req.InitialDeployHook),
		// A web service and a static site are public: expose them at
		// <name>.<BEX_BASE_DOMAIN> so the caller gets a live URL with no custom
		// domain. Every other type opts out (private has no platform host;
		// worker/cron have no HTTP endpoint at all). On the CRD contract's
		// helper rather than a second copy of the rule — the projector kept its
		// own copy and got it wrong (w6/m46 t001).
		Expose: appv1alpha1.TypePubliclyRoutable(svcType),
	}
	// An omitted list leaves the service open; an explicitly empty one blocks
	// it (w8/m157).
	if req.IPAllowList != nil && appv1alpha1.TypePubliclyRoutable(svcType) {
		spec.SetIPAllowListEntries(core.ServiceAllowListToSpec(req.IPAllowList))
	}
	if err := applyOptionalCreateSpec(&spec, svcType, req); err != nil {
		return appv1alpha1.AppSpec{}, err
	}
	return spec, nil
}

// repoBacked reports a Git source: an authored repo, or a Blueprint's implicit
// enclosing one, which is never a prebuilt image.
func (req CreateRequest) repoBacked() bool { return req.Repo != "" || req.implicitRepo }

// validateCreateSource checks the create's source inputs: one of repo/image,
// no build-from-git field alongside a prebuilt image, and — because the
// operator never forwards an unchecked repo/branch/rootDir into the
// BuildKit context string (w6/m6 t003) — the git inputs' shape. A bare image
// deploy skips those (no build).
func validateCreateSource(req CreateRequest) error {
	if req.BuildSourceID != "" || req.blueprintBuildSource != "" {
		return validateBuildSourceLinkCreate(req)
	}
	if !req.repoBacked() && req.Image == "" {
		// A static site takes no image (validateTypeSpecificCreate), and
		// create_static_site has no such argument.
		if req.Type == appv1alpha1.TypeStaticSite {
			return fmt.Errorf("%w: repo is required", core.ErrBadRequest)
		}
		return fmt.Errorf("%w: one of repo or image is required", core.ErrBadRequest)
	}
	if req.Image != "" {
		for _, sourceField := range prebuiltImageSourceFields {
			if sourceField.declaredInCreate != nil && sourceField.declaredInCreate(req) {
				return errPrebuiltImageField(sourceField.createName)
			}
		}
	}
	if req.Repo != "" && !store.ValidRepo(req.Repo) {
		return fmt.Errorf("%w: %s", core.ErrBadRequest, store.RepoRule)
	}
	if req.Branch != "" && !store.ValidGitRef(req.Branch) {
		return fmt.Errorf("%w: branch must be a git ref (no shell metacharacters)", core.ErrBadRequest)
	}
	if req.Image != "" {
		if err := store.ValidateImage(req.Image); err != nil {
			return fmt.Errorf("%w: %v", core.ErrBadRequest, err)
		}
	}
	if problem := store.RootDirProblem(req.RootDir); problem != "" {
		return fmt.Errorf("%w: rootDir %s", core.ErrBadRequest, problem)
	}
	if err := checkRepoPath("dockerfilePath", req.DockerfilePath); err != nil {
		return err
	}
	return checkDockerContextPath("dockerContext", req.DockerContext)
}

// validateTypeSpecificCreate enforces the create fields tied to the service
// type: the shutdown grace window only applies to types that run continuously;
// a cron_job needs a schedule; a private/worker/cron has no public ingress, so it can't carry
// custom domains (same rule the deploy manifest enforces for private
// services); a static_site builds from a Git repo — a prebuilt image is
// rejected (ADR029; Render parity) — with publish/edge fields required for it
// and rejected for every other type.
func validateTypeSpecificCreate(svcType string, req CreateRequest) error {
	if err := validateMaxShutdownDelaySeconds(svcType, req.Disk != nil, req.MaxShutdownDelaySeconds); err != nil {
		return err
	}
	// The update checks' applicability rules (settings_check.go), so create
	// refuses — by type, before any unrelated guard — what update refuses.
	switch {
	case req.Replicas != 0 && req.buildSource != nil:
		return refuseScaleType(appv1alpha1.TypeBuildSource)
	case req.Replicas != 0 && !appv1alpha1.TypeSupportsScaling(svcType):
		return refuseScaleType(svcType)
	case (req.Autoscaling != nil || req.autoscalingDisabled) && !appv1alpha1.TypeSupportsScaling(svcType):
		return refuseAutoscalingType(svcType)
	case strings.TrimSpace(req.HealthCheckPath) != "" && !appv1alpha1.TypeHasHTTPHealthCheck(svcType):
		return errHealthCheckPathNotApplicable(svcType)
	case strings.TrimSpace(req.PreDeployCommand) != "" && !preDeployCommandApplies(svcType):
		return errPreDeployCommandNotApplicable(svcType)
	case strings.TrimSpace(req.SubdomainPolicy) != "" && !appv1alpha1.TypePubliclyRoutable(svcType):
		return errSubdomainPolicyNotApplicable(svcType)
	case len(req.IPAllowList) > 0 && !appv1alpha1.TypePubliclyRoutable(svcType):
		return errIPAllowListNotApplicable(svcType)
	case strings.TrimSpace(req.StartCommand) != "" && !startCommandApplies(svcType):
		return errStartCommandNotApplicable(req.startCommandField(), svcType)
	// A cron job's command and schedule mean nothing to any other type, and
	// were dropped without a word: a web service sent `command` as its Docker
	// Command then crash-looped on the image's default (w4/424).
	case strings.TrimSpace(req.Command) != "" && svcType != appv1alpha1.TypeCronJob:
		return errCronFieldNotApplicable("command", svcType)
	case strings.TrimSpace(req.Schedule) != "" && svcType != appv1alpha1.TypeCronJob:
		return errCronFieldNotApplicable("schedule", svcType)
	}
	if svcType == appv1alpha1.TypeCronJob {
		if err := checkCronJobSchedule(req.Schedule); err != nil {
			return err
		}
	}
	// Only a type served at a public host can carry custom domains. This named
	// background_worker and cron_job explicitly and so let a private_service
	// through, accepting a domain the platform will never serve (w6/m46 t002).
	if !appv1alpha1.TypePubliclyRoutable(svcType) && len(req.Hosts) > 0 {
		return errNoPublicIngress(svcType)
	}
	// A static_site needs a publish directory, and its edge rules must be valid.
	if svcType == appv1alpha1.TypeStaticSite {
		if req.Image != "" {
			return fmt.Errorf("%w: a static_site builds from a Git repo; a prebuilt image is not supported", core.ErrBadRequest)
		}
		if strings.TrimSpace(req.PublishPath) == "" {
			return fmt.Errorf("%w: publishPath is required for a static_site", core.ErrBadRequest)
		}
		if err := validateRoutes(req.Routes); err != nil {
			return err
		}
		return validateHeaders(req.Headers)
	}
	if strings.TrimSpace(req.PublishPath) != "" || len(req.Routes) > 0 || len(req.Headers) > 0 {
		return fmt.Errorf("%w: publishPath/routes/headers only apply to a static_site", core.ErrBadRequest)
	}
	return nil
}

// useRepositoryDefaultBranch gives spec, whose branch the caller omitted, the
// default branch its repository reported, per Render's Create service, source
// switch, and Blueprint branch contracts (w8/m76, w8/m80, w32/108). With no
// opinion ("": GitHub off, a Git host that did not answer or names no HEAD
// branch) the request-shape DefaultBranch stays. The build passes the ref to
// git, so only a safe ref is built; an unusable default is the caller's to
// override, never a guess.
func useRepositoryDefaultBranch(spec *appv1alpha1.AppSpec, reported string) error {
	if reported == "" {
		return nil
	}
	if !store.ValidGitRef(reported) {
		return fmt.Errorf("%w: the repository's default branch %q cannot be built; specify a branch", core.ErrBadRequest, reported)
	}
	spec.Branch = reported
	return nil
}

// createAutoDeployTrigger is spec.autoDeployTrigger for a create: checksPass
// only on an enabled Auto-Deploy.
func createAutoDeployTrigger(autoDeploy bool, checksPass *bool) string {
	if autoDeploy && checksPass != nil && *checksPass {
		return checksPassTrigger
	}
	return ""
}

// validateInstanceCount is Render's bound on a manual instance count: its
// pinned numInstances has minimum 1, and a service on any bex plan scales to
// at most store.MaxReplicas (Render's 100 for plans up to 8 CPU / 32 GB).
// field is the name the caller sent the count under (w8/364).
func validateInstanceCount(field string, n int32) error {
	if n < 1 || n > store.MaxReplicas {
		return fmt.Errorf("%w: %s must be 1-%d", core.ErrBadRequest, field, store.MaxReplicas)
	}
	return nil
}

// replicasField is the name req's instance count was sent under.
func (req CreateRequest) replicasField() string { return cmp.Or(req.replicasKey, "numInstances") }

// optionalReplicas is GraphQL's and MCP's optional replicas: omitted it is 0
// (Create's default of 1), present it must pass validateInstanceCount, so an
// explicit 0 is refused as Render's pinned minimum refuses it. REST judges its
// numInstances in Render's words (judgeAfterEnvironment).
func optionalReplicas(n *int32) (int32, error) {
	if n == nil {
		return 0, nil
	}
	return *n, validateInstanceCount("replicas", *n)
}

// normalizeCreateDefaults bounds-checks the create's port/replica values and
// resolves the fields with request-shape defaults: port (DefaultPort),
// replicas (1), branch ("main" for a repo-backed service), and autoDeploy.
// The branch default is the request-shape fallback only: a direct create and
// a Blueprint create or source switch replace it with the repository's real
// default branch when its Git host reports one (w8/m76, w8/m80, w8/343).
func normalizeCreateDefaults(req CreateRequest) (port, replicas int32, branch string, autoDeploy bool, err error) {
	// 0 is "unset" here (the default applies below). Only bex's own creates
	// name a port (checkCreatePort); it must be one the container can bind.
	if req.Port != 0 {
		if err := validateServicePort(req.Port); err != nil {
			return 0, 0, "", false, err
		}
	}
	// Replicas 0 is "unset" (default 1). REST, GraphQL and MCP check an
	// explicit count under their own field name; this backstop is what a
	// Blueprint's numInstances reaches (w8/364).
	if req.Replicas != 0 {
		if err := validateInstanceCount(req.replicasField(), req.Replicas); err != nil {
			return 0, 0, "", false, err
		}
	}
	port = req.Port
	if port == 0 {
		port = appv1alpha1.DefaultPort
	}
	replicas = req.Replicas
	if replicas == 0 {
		replicas = 1
	}
	repoBacked := req.repoBacked()
	branch = req.Branch
	if branch == "" && repoBacked {
		branch = appv1alpha1.DefaultBranch
	}
	// AutoDeploy: default on for a repo-backed service (a push should redeploy,
	// Render's default), off for an image-backed one (no repo to rebuild from).
	// An explicit request value wins.
	// A build source's builds are what a linked service deploys; Render's
	// Auto-Deploy defaults on for it too (w2/m254 t005).
	autoDeploy = repoBacked || req.BuildSourceID != "" || req.blueprintBuildSource != ""
	if req.AutoDeploy != nil {
		autoDeploy = *req.AutoDeploy
	}
	return port, replicas, branch, autoDeploy, nil
}

// resolveBuildStrategy folds the create's runtime/builder pair into the
// effective builder: runtime wins (docker → dockerfile, image → auto, a
// Blueprint-native runtime → native with its command requirements), and a
// bare builder value is validated as-is.
func resolveBuildStrategy(svcType string, req CreateRequest) (string, string, error) {
	builder := req.Builder
	runtime := strings.ToLower(strings.TrimSpace(req.Runtime))
	if runtime != "" && builder != "" && builder != "auto" {
		return "", "", fmt.Errorf("%w: runtime and builder cannot both select a build strategy", core.ErrBadRequest)
	}
	switch runtime {
	case "":
		if builder != "" && builder != "auto" && builder != "buildpack" && builder != "dockerfile" {
			return "", "", fmt.Errorf("%w: builder must be auto, buildpack, or dockerfile", core.ErrBadRequest)
		}
	case "docker":
		// It builds the repo's Dockerfile: beside an image it would store a
		// builder the image never uses (w5/090).
		if req.Image != "" {
			return "", "", fmt.Errorf("%w: runtime docker requires repo and no image", core.ErrBadRequest)
		}
		builder = "dockerfile"
	case "image":
		if req.Image == "" || req.Repo != "" {
			return "", "", fmt.Errorf("%w: runtime image requires image and no repo", core.ErrBadRequest)
		}
		builder = "auto"
	default:
		if !blueprintNativeRuntime(runtime) {
			return "", "", fmt.Errorf("%w: runtime must be one of %s", core.ErrBadRequest, strings.Join(append([]string{"docker", "image"}, nativeRuntimes...), "|"))
		}
		if !req.repoBacked() {
			return "", "", fmt.Errorf("%w: native runtime %s requires repo", core.ErrBadRequest, runtime)
		}
		// Refused here rather than failed at every build (w2/m254 t016). An
		// empty build command builds with none, as on Render (w6/m782).
		if nativeStartMissing(svcType, req.buildSource != nil, req.StartCommand) {
			return "", "", errNativeStart(runtime)
		}
		builder = "native"
	}
	return runtime, builder, nil
}

// applyOptionalCreateSpec projects the create's type-specific and optional
// fields onto the spec: the trimmed registry credential, cron
// schedule/command, static-site publish/edge rules, custom domains, and
// autoscaling.
func applyOptionalCreateSpec(spec *appv1alpha1.AppSpec, svcType string, req CreateRequest) error {
	if registryCredentialID := clonePtr(req.RegistryCredentialID); registryCredentialID != nil {
		*registryCredentialID = strings.TrimSpace(*registryCredentialID)
		spec.RegistryCredentialID = registryCredentialID
	}
	if svcType == appv1alpha1.TypeCronJob {
		spec.Schedule = strings.TrimSpace(req.Schedule)
		spec.Command = commandText(req.Command)
	}
	if svcType == appv1alpha1.TypeStaticSite {
		spec.PublishPath = strings.TrimSpace(req.PublishPath)
		spec.Routes = routesFromViews(req.Routes)
		spec.Headers = headersFromViews(req.Headers)
	}
	if len(req.Hosts) > 0 {
		host, hosts, redirects, err := expandPairedDomains(req.Hosts)
		if err != nil {
			return err
		}
		spec.Host = host
		spec.Hosts = hosts
		spec.HostRedirects = redirects
	}
	if req.Autoscaling != nil {
		as, err := autoscalingSpec(*req.Autoscaling, svcType, spec.Tier)
		if err != nil {
			return err
		}
		spec.Autoscaling = &as
	}
	return nil
}

// canonicalHosts canonicalizes every requested custom hostname (trimmed,
// terminal dot dropped, lowercased, DNS-1123 validated with labels of at most
// 63 octets and a non-numeric TLD, not a public suffix: claimableHostname) so
// the cross-App
// uniqueness sweep and every downstream consumer compare like with like — a
// case/trailing-dot variant of another tenant's host must collapse to the
// same value here instead of slipping past as a distinct string.
func canonicalHosts(raw []string) ([]string, error) {
	hosts := make([]string, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for i, r := range raw {
		h, err := claimableHostname(r)
		if err != nil {
			return nil, errInvalidHostnameAt(i, err)
		}
		if _, ok := seen[h]; ok {
			continue
		}
		seen[h] = struct{}{}
		hosts = append(hosts, h)
	}
	return hosts, nil
}

// notifyOnFailDefault is Render's own default enum value for spec.notifyOnFail
// — "defer to the workspace/member notification preference" (docs/render-
// artifacts/notify-on-fail.md). Empty is normalized to this both at create
// time and by view(), so an App created before this field existed reports the
// same "default" behavior it always had.
const notifyOnFailDefault = "default"

// normalizeSubdomainPolicy validates Render's exact renderSubdomainPolicy enum
// (enabled|disabled); empty means "enabled" (the platform subdomain is always
// present unless explicitly opted out). An unrecognized value is a named 400.
func normalizeSubdomainPolicy(v string) (string, error) {
	switch v {
	case "", appv1alpha1.SubdomainPolicyEnabled:
		return appv1alpha1.SubdomainPolicyEnabled, nil
	case appv1alpha1.SubdomainPolicyDisabled:
		return appv1alpha1.SubdomainPolicyDisabled, nil
	default:
		return "", fmt.Errorf("%w: renderSubdomainPolicy must be enabled or disabled", core.ErrBadRequest)
	}
}

// normalizeNotifyOnFail validates Render's exact notifyOnFail enum
// (default|notify|ignore, docs/render-artifacts/notify-on-fail.md); empty
// means "default". An unrecognized value is a named 400, matching
// normalizeType/SetPlan's enum-validation convention.
func normalizeNotifyOnFail(v string) (string, error) {
	switch v {
	case "":
		return notifyOnFailDefault, nil
	case notifyOnFailDefault, "notify", "ignore":
		return v, nil
	default:
		return "", fmt.Errorf("%w: notifyOnFail must be one of default|notify|ignore", core.ErrBadRequest)
	}
}

// errEmptyEnum refuses a setting sent as "" with Render's enum values. An
// omitted setting keeps its stored value on update and takes its default on
// create; an explicit "" is neither, and Render's enums have no "" member
// (w2/m1038).
func errEmptyEnum(field, values string) error {
	return fmt.Errorf("%w: %s must be one of %s", core.ErrBadRequest, field, values)
}

// parseNotifyOnFail is normalizeNotifyOnFail for a value the caller sent: "" is
// refused instead of read as "default".
func parseNotifyOnFail(v string) (string, error) {
	if v == "" {
		return "", errEmptyEnum("notifyOnFail", "default|notify|ignore")
	}
	return normalizeNotifyOnFail(v)
}

// parseSubdomainPolicy refuses a value the caller sent that
// normalizeSubdomainPolicy would refuse, and "" as well.
func parseSubdomainPolicy(v string) error {
	if v == "" {
		return errEmptyEnum("renderSubdomainPolicy", "enabled|disabled")
	}
	_, err := normalizeSubdomainPolicy(v)
	return err
}

// normalizeType resolves the requested service type, tracking Render's
// serviceType vocabulary. Empty defaults to web_service; an unrecognized type is
// rejected.
func normalizeType(t string) (string, error) {
	switch t {
	case "":
		return appv1alpha1.TypeWebService, nil
	case appv1alpha1.TypeWebService, appv1alpha1.TypePrivateService,
		appv1alpha1.TypeBackgroundWorker, appv1alpha1.TypeCronJob, appv1alpha1.TypeStaticSite:
		return t, nil
	default:
		return "", fmt.Errorf("%w: type must be one of "+serviceTypes, core.ErrBadRequest)
	}
}

// serviceTypes is every type normalizeType takes.
const serviceTypes = "web_service|private_service|background_worker|cron_job|static_site"

const (
	defaultMaxShutdownDelaySeconds int32 = 30
	minMaxShutdownDelaySeconds     int32 = 1
	maxMaxShutdownDelaySeconds     int32 = 300
)

// supportsMaxShutdownDelay reports whether the service owns a continuously
// running pod whose process receives SIGTERM during rollout/scale-down. Empty
// is the legacy spelling of web_service.
func supportsMaxShutdownDelay(serviceType string) bool {
	switch serviceType {
	case "", appv1alpha1.TypeWebService, appv1alpha1.TypePrivateService, appv1alpha1.TypeBackgroundWorker:
		return true
	default:
		return false
	}
}

// validateMaxShutdownDelaySeconds refuses a delay the service cannot take. A
// service with a disk keeps the 30-second default, as on Render ("You can't
// change the shutdown delay for a service with a persistent disk"), so it
// takes only that value, which changes nothing (storedMaxShutdownDelaySeconds):
// bex reports 30 for it, and a client writing back what it read is not
// refused for a value it cannot change. A Blueprint refuses the field at any
// value, as Render's validator does (validateManifestServiceFields).
func validateMaxShutdownDelaySeconds(serviceType string, hasDisk bool, seconds *int32) error {
	if seconds == nil {
		return nil
	}
	if !supportsMaxShutdownDelay(serviceType) {
		return fmt.Errorf("%w: maxShutdownDelaySeconds is not applicable to a %s", core.ErrBadRequest, serviceType)
	}
	if hasDisk && *seconds != defaultMaxShutdownDelaySeconds {
		return fmt.Errorf("%w: %s", core.ErrBadRequest, diskShutdownDelayRefusal)
	}
	if *seconds < minMaxShutdownDelaySeconds || *seconds > maxMaxShutdownDelaySeconds {
		return fmt.Errorf("%w: maxShutdownDelaySeconds must be %d-%d", core.ErrBadRequest, minMaxShutdownDelaySeconds, maxMaxShutdownDelaySeconds)
	}
	return nil
}

// storedMaxShutdownDelaySeconds is the spec value an accepted delay is saved
// as: none for a service with a disk, which runs the default whatever it holds
// (AppSpec.ShutdownDelaySeconds), so its spec and a Blueprint exported from it
// never carry the field.
func storedMaxShutdownDelaySeconds(hasDisk bool, seconds *int32) *int32 {
	if hasDisk {
		return nil
	}
	return clonePtr(seconds)
}

func effectiveMaxShutdownDelaySeconds(serviceType string, seconds *int32) int32 {
	if !supportsMaxShutdownDelay(serviceType) {
		return 0
	}
	if seconds == nil {
		return defaultMaxShutdownDelaySeconds
	}
	return *seconds
}

func clonePtr[T any](value *T) *T {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}

// applyCreateToSpec copies the create-owned fields of want onto an existing
// spec, leaving fields owned by the operator or other features (EnvFromSecret,
// Suspended, IdleTTLSeconds, RestartedAt) untouched. MaintenanceMode is
// Blueprint-owned only when explicitly present; omission preserves an active
// maintenance window across ordinary deploys.
func applyCreateToSpec(dst *appv1alpha1.AppSpec, want appv1alpha1.AppSpec) {
	dst.Type = want.Type
	dst.Schedule = want.Schedule
	dst.Command = want.Command
	dst.Repo = want.Repo
	dst.Image = want.Image
	dst.Branch = want.Branch
	dst.Runtime = want.Runtime
	dst.BuildCommand = want.BuildCommand
	dst.StartCommand = want.StartCommand
	dst.Builder = want.Builder
	dst.RootDir = want.RootDir
	dst.BuildFilter = want.BuildFilter
	dst.DockerfilePath = want.DockerfilePath
	dst.DockerContext = want.DockerContext
	dst.Port = want.Port
	dst.Replicas = want.Replicas
	dst.Tier = want.Tier
	if !blueprintDropsHealthCheckPath(want.Type) {
		dst.HealthCheckPath = want.HealthCheckPath
	}
	dst.MaxShutdownDelaySeconds = clonePtr(want.MaxShutdownDelaySeconds)
	dst.Env = want.Env
	dst.AutoDeploy = want.AutoDeploy
	dst.AutoDeployTrigger = want.AutoDeployTrigger
	dst.NotifyOnFail = want.NotifyOnFail
	dst.NotificationsToSend = want.NotificationsToSend
	dst.SubdomainPolicy = want.SubdomainPolicy
	dst.PreDeployCommand = want.PreDeployCommand
	dst.InitialDeployHook = want.InitialDeployHook
	if want.MaintenanceMode != nil {
		dst.MaintenanceMode = want.MaintenanceMode.DeepCopy()
	}
	dst.SetIPAllowListEntries(want.EffectiveIPAllowListEntries())
	dst.Expose = want.Expose
	dst.Host = want.Host
	dst.Hosts = want.Hosts
	dst.HostRedirects = canonicalStringMap(want.HostRedirects)
	dst.PublishPath = want.PublishPath
	dst.Routes = want.Routes
	dst.Headers = want.Headers
}

// normalizeTierOrPlan resolves a plan/tier string to a bex tier id, accepting
// either Render's plan spelling or the bex id. Empty => the catalog's default
// tier, matching the internal create API.
func normalizeTierOrPlan(v string) (string, error) {
	if v == "" {
		return tiers.Compute.Default().ID, nil
	}
	// render.yaml spells multi-word plans with spaces ("pro plus") while the
	// REST plan spelling uses underscores; the capability registry marks the
	// schema spelling translated, so accept both (w8/m22 round-trip fix).
	if t, ok := tiers.Compute.ByRenderPlan(strings.ReplaceAll(v, " ", "_")); ok {
		return t.ID, nil
	}
	if t, ok := tiers.Compute.ByRenderPlan(v); ok {
		return t.ID, nil
	}
	if _, ok := tiers.Compute.ByID(v); ok {
		return v, nil
	}
	return "", errUnknownPlanForType("", v)
}

// normalizeTierForType resolves a create's plan for its (already normalized)
// service type. An omitted plan follows Render: its Blueprint spec gives a new
// service the 0.5c-512mb compute plan, which is bex's cheapest paid rung, and
// bex does the same for every type that runs an instance (w1/122, user
// decision 2026-10-15); a static site runs none and keeps the catalog default.
// A paid-only type (w6/025, w1/111, w8/048) also refuses an explicit free plan,
// and its hint for an unrecognized one never offers free (w4/352).
//
// A paused tier (tiers.ComputeTier.Paused, w2/m250) is refused with 400
// INSTANCE_TYPE_UNAVAILABLE unless it is current — the tier the service
// already runs ("" for a new service) — so a Blueprint sync re-declaring an
// existing service's plan leaves that service alone.
func normalizeTierForType(svcType, plan, current string) (string, error) {
	tier, err := resolveTierForType(svcType, plan)
	if err != nil {
		return "", err
	}
	if err := errPausedTier(tier, current); err != nil {
		return "", err
	}
	return tier, nil
}

// InstanceTypeUnavailableCode is the stable code for a request selecting a
// paused compute tier (w2/m250): REST `code`, GraphQL `extensions.code`, MCP
// message prefix.
const InstanceTypeUnavailableCode = "INSTANCE_TYPE_UNAVAILABLE"

// pausedTierMessage is the one customer-facing sentence for a paused tier,
// shared by every refusal and by InstanceTypes' unavailableReason; "" when the
// tier is selectable.
func pausedTierMessage(tierID string) string {
	if !tiers.Compute.Paused(tierID) {
		return ""
	}
	return fmt.Sprintf("%q is temporarily unavailable; choose %s or a smaller compute plan.", tierDisplayName(tierID), tierDisplayName(largestSelectableTierID()))
}

// largestSelectableTierID is the top rung that is not paused — the catalog is
// ordered smallest-first.
func largestSelectableTierID() string {
	ids := tiers.Compute.IDs()
	for i := len(ids) - 1; i >= 0; i-- {
		if !tiers.Compute.Paused(ids[i]) {
			return ids[i]
		}
	}
	return tiers.Compute.Default().ID
}

// errPausedTier refuses a new selection of a paused tier: nil when the tier is
// not paused or is the one the service already runs (current; "" for a new
// service), so an existing service may re-send its own plan.
func errPausedTier(tierID, current string) error {
	if tierID == current {
		return nil
	}
	msg := pausedTierMessage(tierID)
	if msg == "" {
		return nil
	}
	t, _ := tiers.Compute.ByID(tierID)
	// field locates a Blueprint refusal at plan: the message names a "compute
	// plan", the plan field rather than the type field (w8/231).
	return core.NewBadRequestError(InstanceTypeUnavailableCode, msg, map[string]any{"plan": t.RenderPlan, "field": "plan"})
}

// PausedTierError is errPausedTier for another verb that selects a compute
// tier, so a one-off job's planId (w6/m998) is refused with the plan
// change's own code and sentence.
func PausedTierError(tierID, current string) error { return errPausedTier(tierID, current) }

// ShellTier is the compute tier an ephemeral shell's --plan names (w6/m1000),
// resolved as a plan change resolves it: an unknown plan is refused with the
// change's sentence, and a plan bex has no nodes for with its own
// INSTANCE_TYPE_UNAVAILABLE, unless it is the tier the service runs (current).
func ShellTier(svcType, plan, current string) (string, error) {
	return normalizeTierForType(svcType, plan, current)
}

// selectableRenderPlans is the catalog's Render plan spellings a caller may
// choose, so no hint advertises a paused tier.
func selectableRenderPlans() []string {
	plans := tiers.Compute.RenderPlans()
	out := make([]string, 0, len(plans))
	for _, plan := range plans {
		if t, ok := tiers.Compute.ByRenderPlan(plan); ok && t.Paused {
			continue
		}
		out = append(out, plan)
	}
	return out
}

// resolveTierForType is normalizeTierForType without the paused-tier gate:
// what tier a declared plan resolves to, for classification (is the stack
// paid, is the service free, what does it cost) rather than selection.
func resolveTierForType(svcType, plan string) (string, error) {
	if svcType == appv1alpha1.TypeStaticSite {
		if plan == "" {
			return tiers.Compute.Default().ID, nil
		}
		if tier, err := normalizeTierOrPlan(plan); err == nil && !core.PaidPlan(tier) {
			return tier, nil
		}
		return "", errStaticSitePlanNotApplicable
	}
	if plan == "" {
		return core.DefaultPaidComputeTier(), nil
	}
	tier, err := normalizeTierOrPlan(plan)
	if err != nil {
		return "", errUnknownPlanForType(svcType, plan)
	}
	if paidOnlyServiceType(svcType) && !core.PaidPlan(tier) {
		return "", errFreePlanForType(svcType)
	}
	return tier, nil
}

// paidOnlyServiceType reports whether a service type may never run on the
// compute `free` tier.
//
// Render sells neither a free background worker nor a free private service
// (render.com/docs/your-first-deploy#explore-other-service-types, checked
// 2026-09-28). ADR030 §7 decided the worker half on 2026-09-06 (w6/025) and
// left the sibling type accepting free, which is the divergence w1/111 closes:
// a private service created with no plan came out `free` while a worker came out
// `starter`, from this one function, for no recorded reason.
//
// Cron jobs joined them on 2026-10-15 (w8/048, user decision): Render's API
// types every cron plan as paidPlan and its docs sell no free cron. Only a web
// service may still choose free explicitly, and a static site runs no
// instance at all, so the rule is an allowlist rather than "everything but
// web".
func paidOnlyServiceType(svcType string) bool {
	switch svcType {
	case appv1alpha1.TypeBackgroundWorker, appv1alpha1.TypePrivateService, appv1alpha1.TypeCronJob:
		return true
	}
	return false
}

// errFreePlanForType refuses the free plan on a paid-only service type
// (paidOnlyServiceType). Built in one place so the create path, both
// plan-change verbs, Blueprint validation and export word the refusal
// identically, listing only the plans that type may use.
func errFreePlanForType(svcType string) error {
	return &freePlanForTypeError{svcType: svcType}
}

// freePlanForTypeError is a paid-only type's refusal of the free plan: a bad
// request whose type a Blueprint rewords in its own spelling (w8/241).
type freePlanForTypeError struct{ svcType string }

func (e *freePlanForTypeError) Error() string {
	return core.ErrBadRequest.Error() + ": " + freePlanForTypeMessage(e.svcType)
}

func (e *freePlanForTypeError) Unwrap() error { return core.ErrBadRequest }

// freePlanForTypeMessage names the type the caller actually asked for, not a
// fixed noun: a message naming the wrong paid-only type sends the reader to
// the wrong docs (w1/111).
func freePlanForTypeMessage(svcType string) string {
	return fmt.Sprintf("a %s requires a paid plan; plan must be one of %s", svcType, strings.Join(paidRenderPlans(), "|"))
}

// paidRenderPlans is the selectable compute ladder without free.
func paidRenderPlans() []string {
	plans := selectableRenderPlans()
	paid := make([]string, 0, len(plans))
	for _, plan := range plans {
		if core.PaidPlan(plan) {
			paid = append(paid, plan)
		}
	}
	return paid
}

// errStaticSitePlanNotApplicable refuses a compute plan on a static_site
// (w34-routine/057): static sites run no compute instance and carry no plan
// property in Render's OpenAPI spec or Blueprint schema.
var errStaticSitePlanNotApplicable = fmt.Errorf("%w: plan is not applicable to a static_site; static sites have no compute plan", core.ErrBadRequest)

// errUnknownPlanForType refuses a plan the ladder does not carry. A static
// site has no compute plan at all (w34-routine/057); a paid-only type's hint
// lists only its own plans, so following it never meets the free refusal; a
// mistyped free ("FREE", " free ") is that refusal (w4/352). Every other type,
// and a create whose type is not known yet, gets the full ladder.
func errUnknownPlanForType(svcType, plan string) error {
	if svcType == appv1alpha1.TypeStaticSite {
		return errStaticSitePlanNotApplicable
	}
	if !paidOnlyServiceType(svcType) {
		return fmt.Errorf("%w: plan must be one of %s", core.ErrBadRequest, strings.Join(selectableRenderPlans(), "|"))
	}
	if strings.EqualFold(strings.TrimSpace(plan), "free") {
		return errFreePlanForType(svcType)
	}
	return fmt.Errorf("%w: plan is not a %s plan; plan must be one of %s", core.ErrBadRequest, svcType, strings.Join(paidRenderPlans(), "|"))
}

// redeployFetched bumps spec.restartedAt to force the operator to roll a new
// revision — for a repo-backed App this changes artifact/release identity and
// re-runs the build-from-git. Unauthorized on purpose: its only caller is the
// HMAC-verified git webhook, whose signature check is the authorization (there
// is no OpenFGA identity on a git-host callback).
//
// The caller has already resolved the App. Besides avoiding a redundant API
// lookup, this preserves the App's tenant namespace: webhook matching lists
// cluster-wide when ADR043 is on, while an identity-less name lookup would
// otherwise fall back to the shared BEX_API_NAMESPACE and miss the matched App.
//
// A store-managed App also gets a deploy row (trigger "new_commit"), stamped
// with the release generation this bump requests — the same discipline as
// deploys.Trigger. That both puts push-to-deploy in the deploy history and lets
// CreateDeploy's latest-pending slot replace any older queued trigger without
// preempting the release already executing. Without the row, the pending
// release would have no history record to adopt after the active release
// settles. commit is the pushed head commit from the webhook payload; empty
// falls back to the GitHub resolver. A CR-only App (no store id) keeps the
// plain bump.
//
// rollout.ErrAutoDeployOff means that the service's auto-deploy has been turned
// off since the push matched it, and the push deploys nothing.
func (s *Service) redeployFetched(ctx context.Context, a *appv1alpha1.App, commit store.CommitInfo) (AppView, error) {
	appID := managedAppID(a)
	// Written to the App before the operator adopted the deploy ahead, the
	// push's release would replace that deploy, which then never runs. It
	// waits at the row level instead and runs, with the pushed commit, once
	// the deploy ahead has ended (Render's Wait, w8/390).
	if s.DeferNewCommit != nil && appID != "" && a.Spec.Repo != "" {
		deferred, err := s.DeferNewCommit(ctx, a, commit)
		if err != nil {
			return AppView{}, err
		}
		if deferred {
			return s.view(a), nil
		}
	}
	// A rollback of a repo-backed App installs the selected deploy's resolved
	// image as a temporary override. Push-to-deploy is a source build, so clear
	// that override in the projector's row before patching the CR. Leaving it in
	// place makes the operator prefer an old (eventually retained-away) tag over
	// every newly built artifact.
	if s.Store != nil && appID != "" && a.Spec.Repo != "" {
		if err := s.Store.SetAppImage(ctx, appID, ""); err != nil {
			return AppView{}, fmt.Errorf("clear rollback image override: %w", err)
		}
	}
	// Refresh the clone token so the push-triggered rebuild clones the private
	// repo with a token minted seconds ago.
	secretName, err := s.ensureCloneSecret(ctx, a)
	if err != nil {
		return AppView{}, err
	}
	pullSecretName, err := s.ensureExternalRegistryPullSecret(ctx, a)
	if err != nil {
		return AppView{}, err
	}
	// The App write and the deploy row are one step under the trigger lock, as
	// every deploy trigger's are, so a rollback comes before both or after both.
	if err := s.withTriggerLock(ctx, appID, func(ctx context.Context) error {
		return s.releasePush(ctx, a, appID, commit, secretName, pullSecretName)
	}); err != nil {
		return AppView{}, err
	}
	return s.view(a), nil
}

// withTriggerLock runs fn holding the per-app lock deploys.Service's triggers
// take, where the store provides it.
func (s *Service) withTriggerLock(ctx context.Context, appID string, fn func(context.Context) error) error {
	locker, ok := s.Store.(store.AppLocker)
	if !ok || appID == "" {
		return fn(ctx)
	}
	return locker.WithAppAdvisoryLock(ctx, appID, fn)
}

// releasePush requests a push's release on a and opens its deploy row.
//
// Untracked patch: this path opens its OWN deploy row, with pushed-commit
// provenance that a generic config_change row cannot carry. Auto-deploy is
// judged on the App the write lands on: a rollback turns it off, and one made
// since the push was matched must stay (w34-routine/665).
func (s *Service) releasePush(ctx context.Context, a *appv1alpha1.App, appID string, commit store.CommitInfo, cloneSecret, pullSecret string) error {
	var previousGeneration int64
	if err := rollout.PatchAppLocked(ctx, s.Client, a, func(a *appv1alpha1.App) error {
		if err := rollout.RequireAutoDeploy(a); err != nil {
			return err
		}
		previousGeneration = a.Generation
		s.applyChange(a, func(a *appv1alpha1.App) {
			resourcemeta.StampRelease(a, previousGeneration+1, s.Now())
			// The first push to a repository that had no commits ends the wait
			// (w4/m995).
			delete(a.Annotations, appv1alpha1.AnnotationRepoEmpty)
			// Env-group links staged on a Build Source carrier (or an Auto-Deploy-off
			// service) ship in the next release, keeping group refs in creation order,
			// and staged save-only env/file projection references activate into spec.
			rollout.PrepareGroupRefsForRelease(a)
			rollout.ActivatePendingProjectionReferences(a)
			if cloneSecret != "" {
				a.Spec.CloneSecret = cloneSecret
			}
			a.Spec.ExternalRegistryPullSecret = pullSecret
			if a.Spec.Repo != "" {
				a.Spec.Image = ""
				// A webhook's authenticated `after` is the immutable source of
				// provenance. Replace the previous one-shot pin on every source
				// deploy; never let the operator silently follow a moving branch.
				a.Spec.BuildCommit = commit.Hash
			}
			a.Spec.RestartedAt = s.Now().UTC().Format(time.RFC3339)
		})
		return nil
	}); err != nil {
		return err
	}
	if s.Store == nil || appID == "" {
		return nil
	}
	if commit.Hash == "" {
		commit = s.resolveDeployCommit(ctx, s.AppWorkspace(ctx, a), a.Spec.Repo, a.Spec.Branch)
	}
	// max(after, before+1): a real API server has already incremented
	// metadata.generation on the patch; the fake client has not
	// (deploys.patchedGeneration, the same monotonic fallback).
	releaseGeneration := max(a.Generation, previousGeneration+1)
	// Row failure is logged, not returned: the CR bump above already
	// succeeded (the rebuild is rolling), and propagating a 5xx would
	// make the git host redeliver the push, re-bumping every matched App.
	// The reconciler's superseded-row cancel is the backstop for the
	// open row this row would have replaced.
	rowCtx := store.WithReleasePlan(store.WithAdoptedRelease(ctx, a), a)
	if _, err := s.Store.CreateDeploy(store.WithDeployRuntime(rowCtx, core.EffectiveRuntime(a.Spec, a.Spec.Type)), appID, store.TriggerNewCommit, a.Spec.Image, releaseGeneration, commit, "", false); err != nil {
		log.Printf("webhook: recording redeploy of %s: %v", a.Name, err)
	}
	return nil
}

// Restart restarts a service on the release it is running — Render's "the exact
// same Git commit and configuration as the running instance": RestartDeploy
// opens a deploy pinned to the live commit through the same verb as GraphQL
// restartServer, so REST, MCP and GraphQL cannot drift (w1/m148). Without the
// deploy store there is no live commit to restart on (w22/m1227): a caller
// the verb's gate admits gets the 503, and anyone else the gate's refusal.
func (s *Service) Restart(ctx context.Context, name string) (AppView, error) {
	if s.RestartDeploy == nil {
		if _, err := s.AuthorizeApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanOperate, name); err != nil {
			return AppView{}, err
		}
		return AppView{}, core.ErrDeploysUnavailable
	}
	if err := s.RestartDeploy(ctx, name); err != nil {
		return AppView{}, err
	}
	return s.writtenView(ctx, core.AuditVerbDeploysRestart, core.RelCanOperate, name)
}

// TriggerCronRun requests a one-off run of a cron_job now (Render's
// POST /cron-jobs/{id}/runs). Render guarantees one active cron execution: a
// manual trigger cancels the current run before starting its replacement, so
// the same spec patch carries both pieces of intent when status has an active
// run. The operator materializes the deterministic Job and owns cancellation.
// The pending run object can be returned synchronously because both its public
// crr- id and backing Job name are deterministic functions of runAt.
//
// REST and GraphQL always replace an active run (cancelActive true). Render
// MCP's run_cron_job (render-mcp-server #268) passes its cancelActiveRun:
// without it, a run in progress refuses with CRON_RUN_ACTIVE instead of being
// replaced. replaced is the run the trigger canceled, if any, which
// run_cron_job reports as canceledRun.
func (s *Service) TriggerCronRun(ctx context.Context, name string, cancelActive bool) (run CronRunView, replaced *CronRunView, err error) {
	a, err := s.AuthorizeApp(ctx, core.RelCanOperate, name)
	if err != nil {
		return CronRunView{}, nil, err
	}
	if isMCPCronRules(ctx) {
		if err := mcpCronJobRefusal(a); err != nil {
			return CronRunView{}, nil, err
		}
	}
	if a.Spec.Type != appv1alpha1.TypeCronJob {
		return CronRunView{}, nil, fmt.Errorf("%w: service %q is not a cron_job", core.ErrBadRequest, name)
	}
	if a.Spec.Suspended {
		return CronRunView{}, nil, core.NewConflictError(
			CronErrorSuspended,
			fmt.Sprintf("cron job %q is suspended", name),
			map[string]any{"serviceId": publicID(a)},
		)
	}
	if err := s.RequireBillingMutation(ctx, a.Labels[core.LabelTenant]); err != nil {
		return CronRunView{}, nil, err
	}
	if !releaseServed(a) {
		return CronRunView{}, nil, core.NewConflictError(
			CronErrorNoSuccessfulBuild,
			fmt.Sprintf("cron job %q has no successful deploy yet; wait for its first deploy to go live before triggering a run", name),
			map[string]any{"serviceId": publicID(a)},
		)
	}
	now := s.Now().UTC()
	if active, ok := pendingCronRun(a, now); ok && !cancelActive {
		return CronRunView{}, nil, core.NewConflictError(
			CronErrorRunActive,
			fmt.Sprintf("cron job %q already has a run in progress (run %s). Starting a new run cancels it. "+
				"Wait for it to finish, or, if the user agrees to cancel it, call run_cron_job again with cancelActiveRun set to true",
				name, active.ID),
			map[string]any{"serviceId": publicID(a), "runId": active.ID},
		)
	}
	runAt := now.Format(time.RFC3339Nano)
	jobName := appv1alpha1.ManualCronRunJobName(a.Name, runAt)
	runID := ids.Derive(ids.CronRun, jobName)
	// The actor is recorded first, under the run's derived id, so a run that
	// exists always names its trigger; a patch that then fails leaves a row
	// for a run that never existed, which nothing reads.
	appID := a.Labels[store.LabelAppID]
	if err := s.recordCronRunTrigger(ctx, appID, runID); err != nil {
		return CronRunView{}, nil, err
	}
	_, err = s.patchFetched(ctx, a, func(a *appv1alpha1.App) {
		replaced = nil
		if active, ok := pendingCronRun(a, now); ok {
			recordPendingCronCancel(a, cronRunCancel(a, active.Name, runAt), now)
			replaced = &active
		}
		a.Spec.RunAt = runAt
	})
	if err != nil {
		return CronRunView{}, nil, err
	}
	// The trigger's caller canceled the run it replaced (ADR038). The trigger
	// has landed, so a failure here costs only that run's canceledBy.
	if replaced != nil {
		if err := s.recordCronRunCancel(ctx, appID, replaced.ID); err != nil {
			log.Printf("apps: cron %s: record preempting cancel of %s: %v", a.Name, replaced.ID, err)
		}
	}
	run = CronRunView{ID: runID, Name: jobName, Status: cronRunPending}
	return s.withCronRunActors(ctx, appID, []CronRunView{run})[0], replaced, nil
}

// ListCronRuns returns a cron_job's first-class run history, newest first. The
// status slice is already bounded by the operator; Page supplies Render-style
// cursor/limit semantics and an unknown cursor yields an empty tail. Runs are
// Render's cron_job_run_started/ended service events, so the history is
// can_view_activity: every role but Billing (w9/m621).
func (s *Service) ListCronRuns(ctx context.Context, name, cursor string, limit int) ([]CronRunView, error) {
	a, err := s.authorizeCronRunsList(ctx, name)
	if err != nil {
		return nil, err
	}
	return s.listCronRunsFetched(ctx, a, cursor, limit)
}

// authorizeCronRunsList is the cron-run list head: it authorizes
// can_view_activity on the service before any limit argument is judged,
// returning the app the fetched tail reads. Adapters run it before judging
// the limit so an unauthorized caller reads the authz refusal, never the
// limit's 400. The verb is explicit so every path audits as the
// ListCronRuns call recorded.
func (s *Service) authorizeCronRunsList(ctx context.Context, name string) (*appv1alpha1.App, error) {
	return s.AuthorizeAppAs(ctx, "apps.ListCronRuns", core.RelCanViewActivity, name)
}

// listCronRunsFetched reads the run history of an already-authorized
// service: ListCronRuns for a caller the adapter already authorized
// (authorizeCronRunsList), which still judges the limit here so a direct
// verb call and an adapter call refuse out-of-range limits identically.
func (s *Service) listCronRunsFetched(ctx context.Context, a *appv1alpha1.App, cursor string, limit int) ([]CronRunView, error) {
	if a.Spec.Type != appv1alpha1.TypeCronJob {
		return nil, notCronJob(ctx, a, core.NotFound("cron job"))
	}
	if limit == 0 {
		limit = core.DefaultPageLimit
	} else if err := core.CheckLimitRange(int64(limit), core.MaxPageLimit); err != nil {
		return nil, err
	}
	page, err := s.cronRunPage(ctx, a, cursor, limit)
	if err != nil {
		return nil, err
	}
	return s.withCronRunActors(ctx, a.Labels[store.LabelAppID], page), nil
}

// cronRunPage pages the status window first (live runs, triggers not yet in
// status), then the finished runs it has evicted, read from their facts
// (w3/m366). The cursor is a run id in either part; an unknown one yields an
// empty tail.
func (s *Service) cronRunPage(ctx context.Context, a *appv1alpha1.App, cursor string, limit int) ([]CronRunView, error) {
	head := cronRunViews(cronRunsOf(a, s.Now()))
	appID := a.Labels[store.LabelAppID]
	if s.CronRunHistory == nil || appID == "" {
		return core.Page(head, cursor, limit, func(run CronRunView) string { return run.ID }), nil
	}
	start, after := 0, ""
	if cursor != "" {
		start = slices.IndexFunc(head, func(run CronRunView) bool { return run.ID == cursor }) + 1
		if start == 0 { // not in the window: page the facts past it
			start, after = len(head), cursor
		}
	}
	end := min(start+limit, len(head))
	page := head[start:end:end] // capped, so the appends below never write into head
	if len(page) == limit {
		return page, nil
	}
	exclude := make([]string, len(head))
	for i, run := range head {
		exclude[i] = run.ID
	}
	recs, err := s.CronRunHistory.ListCronRunRecords(ctx, appID, after, exclude, limit-len(page))
	if err != nil {
		return nil, err
	}
	for _, rec := range recs {
		page = append(page, cronRunRecordView(rec))
	}
	return page, nil
}

// findCronRun finds a run in the status window, then among the finished runs
// it has evicted.
func (s *Service) findCronRun(ctx context.Context, a *appv1alpha1.App, runID string) (CronRunView, error) {
	run, err := cronRunByID(cronRunsOf(a, s.Now()), runID)
	if err == nil {
		return run, nil
	}
	appID := a.Labels[store.LabelAppID]
	if kind, ok := ids.KindOf(runID); s.CronRunHistory == nil || appID == "" || !ok || kind != ids.CronRun {
		return CronRunView{}, err
	}
	rec, found, herr := s.CronRunHistory.CronRunRecord(ctx, appID, runID)
	if herr != nil {
		return CronRunView{}, herr
	}
	if !found {
		return CronRunView{}, err
	}
	return cronRunRecordView(rec), nil
}

func cronRunRecordView(rec store.CronRunRecord) CronRunView {
	// RFC3339Nano, as status carries a canceled run's cancel time, so a run
	// reads the same before and after eviction (to the microsecond Postgres keeps).
	view := CronRunView{ID: rec.ID, Name: rec.Name, Status: renderCronRunStatus(rec.Status)}
	if !rec.StartedAt.IsZero() {
		view.StartedAt = rec.StartedAt.Format(time.RFC3339Nano)
	}
	if !rec.FinishedAt.IsZero() {
		view.FinishedAt = rec.FinishedAt.Format(time.RFC3339Nano)
	}
	return view
}

// GetCronRun fetches one run by its stable derived id, scoped to its cron_job.
// A run from another service, an unknown id, or a non-cron service is the same
// 404 shape so ids cannot be used to probe across resources; MCP names the type
// of a non-cron service instead (notCronJob). can_view_activity, as
// ListCronRuns.
func (s *Service) GetCronRun(ctx context.Context, name, runID string) (CronRunView, error) {
	a, err := s.AuthorizeApp(ctx, core.RelCanViewActivity, name)
	if err != nil {
		return CronRunView{}, err
	}
	if a.Spec.Type != appv1alpha1.TypeCronJob {
		return CronRunView{}, notCronJob(ctx, a, cronRunNotFound(runID))
	}
	run, err := s.findCronRun(ctx, a, runID)
	if err != nil {
		return CronRunView{}, err
	}
	return s.withCronRunActors(ctx, a.Labels[store.LabelAppID], []CronRunView{run})[0], nil
}

// CancelCronRun records cancellation intent for one pending run. Terminal runs
// return 409; cancellation is never a successful no-op. The operator deletes
// the backing Job and owns the authoritative status write-back. The returned
// object reflects the accepted terminal intent immediately, while subsequent
// reads settle on the operator-written identical status/timestamp.
func (s *Service) CancelCronRun(ctx context.Context, name, runID string) (CronRunView, error) {
	a, err := s.AuthorizeApp(ctx, core.RelCanOperate, name)
	if err != nil {
		return CronRunView{}, err
	}
	if isMCPCronRules(ctx) {
		// Only MCP lets runId be left out, so only there does a blank one need
		// telling from that: it would stop the run at work (w34-routine/619).
		if err := cmp.Or(mcpCronJobRefusal(a),
			core.BlankArgument(&runID, "runId must name the run to cancel; leave it out to cancel the run in progress")); err != nil {
			return CronRunView{}, err
		}
	}
	if a.Spec.Type != appv1alpha1.TypeCronJob {
		return CronRunView{}, cronRunNotFound(runID)
	}
	// An evicted run is finished, so its cancel is the same 409 as any
	// terminal run's, never a 404 that reads as an unknown id.
	run, err := s.findCronRun(ctx, a, runID)
	if err != nil {
		return CronRunView{}, err
	}
	return s.cancelCronRunFetched(ctx, a, run)
}

// CancelCurrentCronRun implements Render's current DELETE
// /cron-jobs/{id}/runs contract. It selects the sole pending run; the operator
// configures CronJob concurrency as Forbid and manual triggers cancel before
// replacement, so more than one active run is not a supported steady state.
func (s *Service) CancelCurrentCronRun(ctx context.Context, name string) (CronRunView, error) {
	a, err := s.AuthorizeApp(ctx, core.RelCanOperate, name)
	if err != nil {
		return CronRunView{}, err
	}
	if isMCPCronRules(ctx) {
		if err := mcpCronJobRefusal(a); err != nil {
			return CronRunView{}, err
		}
	}
	if a.Spec.Type != appv1alpha1.TypeCronJob {
		return CronRunView{}, core.NotFound("cron job")
	}
	if run, ok := pendingCronRun(a, s.Now()); ok {
		return s.cancelCronRunFetched(ctx, a, run)
	}
	return CronRunView{}, fmt.Errorf("%w: cron job %q has no active run", core.ErrConflict, name)
}

// pendingCronRun selects the sole pending run (the operator forbids
// concurrency, so more than one is not a supported steady state) — the
// predicate CancelCurrentCronRun and the capability projection share.
func pendingCronRun(a *appv1alpha1.App, now time.Time) (CronRunView, bool) {
	for _, raw := range cronRunsOf(a, now) {
		if run := cronRunView(raw); run.Status == cronRunPending {
			return run, true
		}
	}
	return CronRunView{}, false
}

func (s *Service) cancelCronRunFetched(ctx context.Context, a *appv1alpha1.App, run CronRunView) (CronRunView, error) {
	if run.Status != cronRunPending {
		return CronRunView{}, core.NewConflictError(
			CronErrorRunTerminal,
			fmt.Sprintf("cron run %q is already %s", run.ID, run.Status),
			map[string]any{"runId": run.ID, "status": run.Status},
		)
	}
	// Recorded before the intent, as the trigger's actor is. A cancel whose
	// patch fails names a canceler for a run it never stopped, which reads
	// only if a later cancel stops it, and that cancel's caller replaces it.
	appID := a.Labels[store.LabelAppID]
	if err := s.recordCronRunCancel(ctx, appID, run.ID); err != nil {
		return CronRunView{}, err
	}
	nowTime := s.Now().UTC()
	now := nowTime.Format(time.RFC3339Nano)
	if _, err := s.patchFetched(ctx, a, func(a *appv1alpha1.App) {
		recordPendingCronCancel(a, cronRunCancel(a, run.Name, now), nowTime)
	}); err != nil {
		return CronRunView{}, err
	}
	run.Status = cronRunCanceled
	run.FinishedAt = now
	return s.withCronRunActors(ctx, appID, []CronRunView{run})[0], nil
}

// suspendCancelsCronRun is the cancellation a suspend of a writes for its run
// in progress and that run's public id, or (nil, "") when a is no cron job or
// has none. Pure: suspend records the canceler row only once its row and App
// writes land (w37/027), so a refused suspend leaves no actor row for a run
// nothing canceled.
func suspendCancelsCronRun(a *appv1alpha1.App, now time.Time) (*appv1alpha1.CronRunCancellation, string) {
	if a.Spec.Type != appv1alpha1.TypeCronJob {
		return nil, ""
	}
	run, ok := pendingCronRun(a, now)
	if !ok {
		return nil, ""
	}
	return cronRunCancel(a, run.Name, now.UTC().Format(time.RFC3339Nano)), run.ID
}

func cronRunByID(runs []appv1alpha1.CronRun, runID string) (CronRunView, error) {
	if kind, ok := ids.KindOf(runID); !ok || kind != ids.CronRun {
		return CronRunView{}, cronRunNotFound(runID)
	}
	for _, raw := range runs {
		run := cronRunView(raw)
		if run.ID == runID {
			return run, nil
		}
	}
	return CronRunView{}, cronRunNotFound(runID)
}

func cronRunNotFound(runID string) error {
	return core.NewNotFoundError(
		CronErrorRunNotFound,
		fmt.Sprintf("cron run %q was not found", runID),
		map[string]any{"runId": runID},
	)
}

// Suspend adds its owner's hold to the App's suspension (spec.suspended =
// true): scaled to 0, host/certs kept. Beside a platform hold it keeps the
// service down once the platform lifts its own (w5/m776).
//
// Under Render's API rules (withAPIRules, REST's) it reports whether it
// changed anything: Render's API answers 200 instead of 202 when a user
// already held the suspension and nothing was done (#291).
func (s *Service) Suspend(ctx context.Context, name string) (AppView, error) {
	view, changed, err := s.suspend(ctx, name, false)
	if rules := apiRulesFrom(ctx); rules != nil {
		rules.changed = changed
	}
	return view, err
}

// Resume brings a suspended App back. As on Render, most services come back
// through a new deploy (ResumeDeploy, w5/m773): a service built from a Git repo
// builds the latest commit on its branch, the App reads suspended and serves
// nothing until that deploy is live, and the deploy is returned as
// LatestDeployID so the dashboard can open it (w3/m643). A web service on the
// Free plan resumes without a deploy, as Render's does, from the release it
// served (spec.suspended = false; the operator restores spec.replicas).
//
// It lifts its owner's hold and a crash loop's, as Render's dashboard resumes
// a crash-looped service, and refuses while a billing hold still applies,
// saying what lifts it. Under Render's API rules (withAPIRules, REST's) it
// answers as Render's API does instead (resumeService).
func (s *Service) Resume(ctx context.Context, name string) (AppView, error) {
	mode := resumeDefault
	if apiRulesFrom(ctx) != nil {
		mode = resumeREST
	}
	view, _, err := s.resumeService(ctx, name, mode)
	return view, err
}

// apiRules marks a Suspend or Resume made through Render's REST API (w5/m776)
// and carries what the call did back to the handler that answers it.
type apiRules struct{ changed bool }

type apiRulesKey struct{}

// withAPIRules is ctx under Render's API rules for Suspend and Resume, and a
// func that reports, once Suspend returns, whether it changed anything.
func withAPIRules(ctx context.Context) (context.Context, func() bool) {
	rules := &apiRules{}
	return context.WithValue(ctx, apiRulesKey{}, rules), func() bool { return rules.changed }
}

func apiRulesFrom(ctx context.Context) *apiRules {
	rules, _ := ctx.Value(apiRulesKey{}).(*apiRules)
	return rules
}

// SetPlan changes the App's instance size (Render's `plan`, spelled per
// lego/types/tiers). Unknown plans are rejected before any write — the
// caller maps core.ErrInvalid to 400/a GraphQL error, listing the valid
// plans. A plan change resizes the pod (new requests==limits), which is a
// Deployment rollout — the same restart-shaped cost as Render's own plan
// changes. The dashboard's Compute page (GraphQL updateServicePlan) deploys
// it at once, as Render's dashboard does ("Render automatically triggers a
// deploy to apply the new compute plan"). Under rollout.WithSaveOnly, a REST
// or MCP Update Service row, it is saved for the next deploy instead (w6/m609;
// render.com/docs/compute-plans: "The Update service endpoint does not
// trigger a new deploy"), and the service keeps running, and being billed
// on, the plan it runs until a deploy applies it.
//
// The answer names the deploy the change opened and says that it applies the
// saved plan (patchFetchedLocked), so the dashboard can open it as Render's
// does (w3/105, w3-routine/280). A held change opens none.
//
// A paid service moving to Free loses its pre-deploy command in the same
// write (planClearsPreDeploy, w4/762), recorded as the command's own change.
func (s *Service) SetPlan(ctx context.Context, name, plan string) (AppView, error) {
	_, a, err := s.authorizeToChange(ctx, name, false)
	if err != nil {
		return AppView{}, err
	}
	tier, err := checkPlanPolicy(a, plan)
	if err != nil {
		return AppView{}, err
	}
	// A service patch's preflight judged these gates once, after every row
	// (w22/160).
	if !patchJudged(ctx) {
		if err := s.requirePlanGates(ctx, a, tier); err != nil {
			return AppView{}, err
		}
	}
	fromTier := a.Spec.Tier
	clearsPreDeploy := planClearsPreDeploy(a, tier)
	saved := rollout.SaveOnly(ctx)
	// Upgrading a service its Free plan suspended (the monthly Free instance
	// hours, w8/m139, or its high egress, w5/m777) lets it run at once. A
	// saved upgrade leaves it on the Free plan, as Render's plan "does not
	// change until the first successful deploy after you update it", so the
	// deploy that applies the paid plan lifts the suspension
	// (core.DeployLiftsFreePlanSuspension).
	if core.PaidPlan(tier) && !saved {
		if err := s.resumeFromBilling(ctx, a, core.FreePlanHolds()...); err != nil {
			return AppView{}, err
		}
	}
	// The edge cache runs on the plan the instances run (App.RunsEdgeCache),
	// so a plan that applies at once starts or stops it from there. A saved
	// plan moves it only with the deploy that applies it, which records no
	// edge_cache_enabled or _disabled: the toggle is bex's own (w9/088), and
	// recording it at the save would name a change that has not happened.
	var edgeCacheTo *bool
	if !saved {
		running, next := a.Spec, a.Spec
		running.Tier, next.Tier = a.RunningTier(), tier
		edgeCacheTo = planEdgeCacheToggle(&running, &next)
	}
	result, err := s.writeThroughStoreFetched(ctx, a,
		func(ctx context.Context, id string) error {
			_, err := s.Store.SetAppTier(ctx, id, tier)
			return err
		},
		func(a *appv1alpha1.App) {
			a.Spec.Tier = tier
			if clearsPreDeploy {
				a.Spec.PreDeployCommand = ""
			}
		})
	if err != nil {
		return AppView{}, err
	}
	// Same no-op guard as Scale: a plan change to the current plan, by any of
	// its spellings, emits no plan_changed audit row or webhook (the
	// allowed-write audit is deferred here). The row names Render's plan
	// spelling of each tier, as a Blueprint's plan change does (w9/091). A
	// saved plan records it at the save, from the plan saved before, as every
	// save-only write records its change when the member makes it (w8/m135).
	if tier != fromTier {
		s.RecordPlanChanged(ctx, a, renderPlanName(fromTier), renderPlanName(tier), edgeCacheTo)
	}
	if clearsPreDeploy {
		s.RecordAppConfigChanged(ctx, a, core.AuditVerbSetPreDeployCommand)
	}
	return result, nil
}

// renderPlanName is Render's `plan` spelling of a spec.tier, empty for an
// untiered or unknown one: plan_changed's from/to.
func renderPlanName(tier string) string {
	if t, ok := tiers.Compute.ByID(tier); ok {
		return t.RenderPlan
	}
	return ""
}

// planEdgeCacheToggle is what a plan change from spec before to spec after
// turned the edge cache to, nil when it left the cache as it was. Edge caching
// needs a paid plan: the saved profile is kept, but a move to Free stops the
// cache and a move back starts it, Render's system-triggered
// edge_cache_disabled / _enabled (w9/088). SetPlan and a Blueprint sync or
// deploy that changes the plan (w9/091) both record it beside plan_changed.
func planEdgeCacheToggle(before, after *appv1alpha1.AppSpec) *bool {
	cached := after.ServesEdgeCache()
	if cached == before.ServesEdgeCache() {
		return nil
	}
	return &cached
}

// SetPlanDryRun is SetPlan stopped before its first write (w5/m116): a service
// patch that changes only the plan, run as a dry-run.
func (s *Service) SetPlanDryRun(ctx context.Context, name, plan string) (AppView, error) {
	return s.applyServicePatchDryRun(ctx, name, ServicePatch{Plan: &plan})
}

// authorizeToChange is AuthorizeApp for a verb that changes name's settings,
// which needs can_create: Render's Contributor cannot modify service
// configuration (w9/m619). The real call defers its allowed audit row to the
// write. Its dry-run authorizes can_view, so a viewer can still preview, and
// shows billing refusals only to a caller who holds can_create
// (core.PreviewOf). The context it returns is the one the verb's checks run
// under.
func (s *Service) authorizeToChange(ctx context.Context, name string, dryRun bool) (context.Context, *appv1alpha1.App, error) {
	if dryRun {
		a, err := s.AuthorizeApp(ctx, core.RelCanView, name)
		if err != nil {
			return ctx, nil, err
		}
		return s.PreviewOf(ctx, a.Labels, core.RelCanCreate), a, nil
	}
	a, err := s.AuthorizeApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, name)
	return ctx, a, err
}

// diskPlanError mirrors the paid-tier disk constraint before any intent write.
func diskPlanError(a *appv1alpha1.App, tier string) error {
	if a.Spec.Disk != nil && !core.PaidPlan(tier) {
		return fmt.Errorf("%w: detach the disk before changing to the free plan", core.ErrBadRequest)
	}
	return nil
}

// planLabel returns Render's public plan spelling for tier, falling back to
// tier itself for unknown/untiered inputs.
func planLabel(tier string) string { return cmp.Or(renderPlanName(tier), tier) }

// checkInstanceCap refuses a requested instance count above the plan's ceiling
// (w6/m118), and returns nil for no-cap tiers (every paid plan, and an
// untiered/bare-CR App). The refusal names field, what the write sent the count
// as (w34-routine/604), the limit and the plan's public Render spelling. The
// limit lives in the reviewed tier catalog, so every write path that can set an
// instance count — Scale, create, autoscaling — reads the same bound rather than
// testing for the literal "free" (see t003).
func checkInstanceCap(field, tier string, requested int32) error {
	limit, ok := tiers.Compute.InstanceCap(tier)
	if !ok || requested <= limit {
		return nil
	}
	allowed := "1"
	if limit > 1 {
		allowed = fmt.Sprintf("1-%d", limit)
	}
	return fmt.Errorf("%w: %s must be %s on the %s plan", core.ErrBadRequest, field, allowed, planLabel(tier))
}

// checkAppInstanceCap checks requested against both the saved plan
// (a.Spec.Tier) and, when a save-only plan change waits for deploy (w6/m609),
// the running plan (a.RunningTier(), w6/m795). A Free-running service with a
// saved paid upgrade stays capped at 1 until the deploy applies the paid plan,
// and a paid-running service with a saved Free downgrade cannot scale above 1
// before deploying Free.
func checkAppInstanceCap(a *appv1alpha1.App, requested int32) error {
	if err := checkInstanceCap("numInstances", a.Spec.Tier, requested); err != nil {
		return err
	}
	if running := a.RunningTier(); running != a.Spec.Tier {
		if err := checkInstanceCap("numInstances", running, requested); err != nil {
			return fmt.Errorf("%w; deploy the saved %s plan first", err, planLabel(a.Spec.Tier))
		}
	}
	return nil
}

// planDowngradeError refuses a plan change that would leave autoscaling
// enabled on a free plan (w6/m795, including 1..1) or strand a service above
// the target plan's instance cap (w6/m118 t003) — the same "disable/reduce
// first" shape as the maintenance-mode guard, telling the caller to turn
// autoscaling off or scale down rather than silently disabling or shrinking a
// running service. It considers the fixed replica count and, when autoscaling
// is on, its max — either can exceed the cap. plan is the target's public
// Render spelling.
func planDowngradeError(a *appv1alpha1.App, tier, plan string) error {
	cap, ok := tiers.Compute.InstanceCap(tier)
	if !ok {
		return nil
	}
	if !core.PaidPlan(tier) && autoscalingOn(a.Spec.Autoscaling) {
		return fmt.Errorf("%w: disable autoscaling before changing to the %s plan", core.ErrBadRequest, plan)
	}
	current := a.Spec.Replicas
	if current < 1 {
		current = 1
	}
	if as := a.Spec.Autoscaling; as != nil && as.Enabled && as.MaxReplicas > current {
		current = as.MaxReplicas
	}
	if current > cap {
		return fmt.Errorf("%w: scale to %d instance(s) or fewer before changing to the %s plan (currently %d)", core.ErrBadRequest, cap, plan, current)
	}
	return nil
}

// Scale sets the App's desired running instance count (Render's manual-scaling
// verb; the REST body field is numInstances). It writes spec.replicas the same
// row-first way as Suspend/SetPlan — the projector owns the field. The count is
// what the operator runs when the App is active: suspend still wins (it forces
// 0 in the operator's effectiveReplicas without rewriting spec.replicas), so
// scaling a suspended App takes visible effect on resume. Autoscaling wins
// the same way: while it is on the count is stored but the operator runs the
// autoscaler's count, and the stored count takes effect when autoscaling is
// turned off, as Render ignores a manual scale under autoscaling (w4/m364). This is the
// degenerate, human-driven case of m3 (bin-pack/autoscale); the field
// semantics settled here must stay compatible with it.
//
// The count must be 1..store.MaxReplicas (the shared upper bound the create
// path also enforces). 0 is rejected, not scale-to-zero: today the operator
// maps spec.replicas 0 to 1 (the default), so 0 is ambiguous — scale-to-zero
// (m4) owns redefining that, and will keep this 1-based verb valid.
func (s *Service) Scale(ctx context.Context, name string, replicas int32) (AppView, error) {
	a, err := s.AuthorizeApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, name)
	if err != nil {
		return AppView{}, err
	}
	tenantID := a.Labels[core.LabelTenant]
	if tenantID == "" || tenantID == core.DefaultTenant {
		return s.scale(ctx, a, replicas)
	}
	// Serialize direct Scale calls through both the saved intent and its CR
	// patch. The row independently guards reductions against a stale CR.
	var result AppView
	err = core.WithTenantAdvisoryLock(ctx, s.Workspace, tenantID, func(ctx context.Context) error {
		if err := core.RereadApp(ctx, s.Client, a); err != nil {
			return err
		}
		if a.Labels[core.LabelTenant] != tenantID {
			return core.ErrServiceReplaced
		}
		if err := core.NotFoundIfDeleting(a); err != nil {
			return err
		}
		var err error
		result, err = s.scale(ctx, a, replicas)
		return err
	})
	return result, err
}

func (s *Service) scale(ctx context.Context, a *appv1alpha1.App, replicas int32) (AppView, error) {
	if !appv1alpha1.TypeSupportsScaling(a.Spec.Type) {
		return AppView{}, refuseScaleType(a.Spec.Type)
	}
	if a.Spec.Disk != nil && replicas > 1 {
		return AppView{}, fmt.Errorf("%w: a service with a disk cannot run more than one instance; detach the disk first", core.ErrBadRequest)
	}
	// Validation first (the type and disk checks above already ran so):
	// an out-of-range or over-cap count is a 400 on its own merits, never
	// masked by the billing refusal a valid increase meets below, as
	// UpdateDisk's validation does (#486).
	if err := validateInstanceCount("numInstances", replicas); err != nil {
		return AppView{}, err
	}
	if err := checkAppInstanceCap(a, replicas); err != nil {
		return AppView{}, err
	}
	fromReplicas := a.Spec.Replicas
	increasing := replicas > fromReplicas
	if increasing {
		if err := s.RequireBillingMutation(ctx, a.Labels[core.LabelTenant]); err != nil {
			return AppView{}, err
		}
	}
	if replicas == fromReplicas {
		return s.view(a), nil
	}
	result, err := s.writeThroughStoreFetched(ctx, a,
		func(ctx context.Context, id string) error {
			if reducer, ok := s.Store.(interface {
				ReduceAppReplicas(context.Context, string, int32) (int32, error)
			}); ok && !increasing {
				before, err := reducer.ReduceAppReplicas(ctx, id, replicas)
				if !errors.Is(err, store.ErrAppReplicaIncrease) {
					fromReplicas = before
					return err
				}
				// The saved row was already lower than the CR. Only the
				// billing-authorized write may increase it again.
				if err := s.RequireBillingMutation(ctx, a.Labels[core.LabelTenant]); err != nil {
					return err
				}
				fromReplicas = before
			}
			_, err := s.Store.SetAppReplicas(ctx, id, replicas)
			return err
		},
		func(a *appv1alpha1.App) { a.Spec.Replicas = replicas })
	if err != nil {
		return AppView{}, err
	}
	// Only record the effect when the count actually changed. A scale to the
	// current replica count is a no-op, and Render's instance_count_changed
	// semantics are "changed" — recording it would emit a spurious audit row and
	// webhook delivery. Because the allowed-write audit is deferred to this call,
	// skipping it means a no-op scale produces no event at all, closing a cheap
	// repeatable amplifier of the shared outbound-webhook queue (scan finding #3).
	//
	s.recordInstanceCountChange(ctx, a, fromReplicas, replicas, a.Spec.Autoscaling)
	return result, nil
}

// recordInstanceCountChange records instance_count_changed for a stored count
// that changed what the service runs. With autoscaling on the running count
// does not change: "Render ignores this value as long as autoscaling is
// enabled for the service". The count is stored, and is what the service runs
// once autoscaling is turned off; the operator keeps running the autoscaler's
// count (w4/m364). A Scale and a Blueprint's numInstances (w4/m694) alike.
func (s *Service) recordInstanceCountChange(ctx context.Context, a *appv1alpha1.App, from, to int32, autoscaling *appv1alpha1.AutoscalingSpec) {
	if from != to && !autoscalingOn(autoscaling) {
		s.RecordScaleEffect(ctx, a, from, to)
	}
}

// SetIdleTTL clears a service's stored spin-down window (spec.idleTTLSeconds)
// back to 0, the platform's fixed 15 minutes. It used to set a bex-only window
// (w1/m4.5); Render's window is fixed, so every value but 0 is refused
// (checkIdleTTL, w1/m1124) and this verb survives only so a client that echoes
// 0 keeps working. It writes row-first, as Scale does (the projector owns the
// field), and records idle_timeout_changed only when the stored value changed.
func (s *Service) SetIdleTTL(ctx context.Context, name string, seconds int32) (AppView, error) {
	a, err := s.AuthorizeApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, name)
	if err != nil {
		return AppView{}, err
	}
	if err := checkIdleTTL(seconds); err != nil {
		return AppView{}, err
	}
	previous := a.Spec.IdleTTLSeconds
	view, err := s.writeThroughStoreFetched(ctx, a,
		func(ctx context.Context, id string) error { return s.Store.SetAppIdleTTL(ctx, id, seconds) },
		func(a *appv1alpha1.App) { a.Spec.IdleTTLSeconds = seconds })
	if err != nil {
		return AppView{}, err
	}
	// Re-saving the same intent is not an idle_timeout_changed effect. Keep
	// the write-through path so it can still repair a stale row or projection.
	if previous != seconds {
		s.RecordAppConfigChanged(ctx, a, core.AuditVerbSetIdleTTL)
	}
	return view, nil
}

// SetRootDir changes the subdirectory of Repo a build-from-git App builds
// from (spec.rootDir, Render's Root Directory) and bumps spec.restartedAt so
// the change takes effect as a fresh build scoped to the new subdirectory —
// otherwise a rootDir-only change would sit unbuilt until the next unrelated
// push. Not projection-owned (mirrors Builder): the control-plane row never
// carries it, so this is a direct CR patch like Restart, not
// writeThroughStore. Rejected for an image-backed App (nothing to build),
// except that the App's own root directory is a no-op on any App (w9/113).
// Release identity (codex round-9 #8): rootDir selects which repository
// subtree BuildKit executes, so it is a can_create (developer) input like
// Builder — not an operational can_operate one a contributor holds.
func (s *Service) SetRootDir(ctx context.Context, name, rootDir string) (AppView, error) {
	rootDir = store.NormalizeRootDir(rootDir)
	a, err := s.AuthorizeApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, name)
	if err != nil {
		return AppView{}, err
	}
	changed, err := s.checkRootDir(ctx, a, name, rootDir)
	if err != nil {
		return AppView{}, err
	}
	if !changed {
		return s.view(a), nil
	}
	return s.recordedPatch(ctx, core.AuditVerbSetRootDir, a, func(a *appv1alpha1.App) {
		a.Spec.DockerContext = rebaseDockerContext(a.Spec.RootDir, rootDir, a.Spec.DockerContext)
		a.Spec.RootDir = rootDir
		a.Spec.RestartedAt = s.Now().UTC().Format(time.RFC3339)
	})
}

// setRootDirWithSettings judges a root-directory change together with the
// root-relative fields Render's Verify Settings dialog edits (buildCommand,
// startCommand/command/dockerCommand, publishPath, dockerfilePath,
// dockerContext) exactly as REST PATCH judges them: servicePatchTable's rows
// against one probe (RootDir ahead of DockerContext), then the finished
// service whole and through admission. Any refused field writes nothing; the
// accepted change lands in one patch with at most one settings_change deploy,
// recording only the settings that changed.
func (s *Service) setRootDirWithSettings(ctx context.Context, name string, p ServicePatch, conflictingCommands bool) (AppView, error) {
	ctx = core.WithAuditVerb(core.WithRequestMemo(ctx), core.AuditVerbSetRootDir)
	if conflictingCommands {
		if _, err := s.AuthorizeApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, name); err != nil {
			return AppView{}, err
		}
		return AppView{}, fmt.Errorf("%w: cannot combine startCommand, command, and dockerCommand", core.ErrBadRequest)
	}
	ctx, a, probe, err := s.preflightServicePatch(ctx, name, p, false)
	if err != nil {
		return AppView{}, err
	}
	if reflect.DeepEqual(a.Spec, probe.Spec) {
		return s.view(a), nil
	}
	before := a.Spec.DeepCopy()
	restarts := probe.Spec.RootDir != before.RootDir ||
		probe.Spec.PublishPath != before.PublishPath ||
		probe.Spec.DockerfilePath != before.DockerfilePath ||
		probe.Spec.DockerContext != before.DockerContext
	view, err := s.patchFetched(ctx, a, func(a *appv1alpha1.App) {
		applySpecChange(&a.Spec, before, &probe.Spec)
		if restarts {
			a.Spec.RestartedAt = s.Now().UTC().Format(time.RFC3339)
		}
	})
	if err != nil {
		return AppView{}, err
	}
	var verbs []string
	for _, setting := range stackConfigSettings {
		if setting.changed(before, &probe.Spec) {
			verbs = append(verbs, setting.verb)
		}
	}
	s.RecordAppConfigChanges(ctx, a, verbs...)
	return view, nil
}

// SetDockerfilePath changes the Dockerfile used by a repo-backed Docker build.
// The path is relative to spec.rootDir (or the repository root when rootDir is
// empty), matching Render's Dockerfile Path setting. Empty restores the default
// "Dockerfile" lookup. Like SetRootDir, changing it starts a fresh build by
// bumping restartedAt. Explicit native/buildpack runtimes are rejected; legacy
// auto/dockerfile Apps remain supported because they can still be Dockerfile
// builds without carrying spec.runtime="docker". Release identity (codex
// round-9 #8): the Dockerfile is the exact instruction set BuildKit executes,
// so the verb requires can_create (developer) like Builder and SetRootDir.
func (s *Service) SetDockerfilePath(ctx context.Context, name, dockerfilePath string) (AppView, error) {
	a, err := s.AuthorizeApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, name)
	if err != nil {
		return AppView{}, err
	}
	dockerfilePath, changed, err := s.checkDockerfilePath(ctx, a, name, dockerfilePath)
	if err != nil {
		return AppView{}, err
	}
	if !changed {
		return s.view(a), nil
	}
	return s.recordedPatch(ctx, core.AuditVerbSetDockerfilePath, a, func(a *appv1alpha1.App) {
		a.Spec.DockerfilePath = dockerfilePath
		a.Spec.RestartedAt = s.Now().UTC().Format(time.RFC3339)
	})
}

// SetDockerContext changes a repo-backed Docker build's context directory,
// relative to spec.rootDir as on Render (dockerDetailsPATCH.dockerContext,
// w8/m128). Empty restores the default, rootDir itself. Like
// SetDockerfilePath it starts a fresh build and needs can_create: the context
// is the file tree BuildKit executes against.
func (s *Service) SetDockerContext(ctx context.Context, name, dockerContext string) (AppView, error) {
	a, err := s.AuthorizeApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, name)
	if err != nil {
		return AppView{}, err
	}
	dockerContext, changed, err := s.checkDockerContext(ctx, a, name, dockerContext)
	if err != nil {
		return AppView{}, err
	}
	if !changed {
		return s.view(a), nil
	}
	return s.recordedPatch(ctx, core.AuditVerbSetDockerContext, a, func(a *appv1alpha1.App) {
		a.Spec.DockerContext = storedDockerContext(a.Spec.RootDir, dockerContext)
		a.Spec.RestartedAt = s.Now().UTC().Format(time.RFC3339)
	})
}

// SetBuildFilter replaces the git-push auto-deploy filter (spec.buildFilter,
// Render's Build Filters): the repository-root-relative glob patterns deciding
// whether a push redeploys this App. Passing all-empty (or all-whitespace)
// lists clears the filter, so every matching push deploys again. A direct CR
// patch, not projection-owned (mirrors Builder/RootDir), and — unlike SetRootDir
// — no restartedAt bump: the filter changes only which FUTURE pushes redeploy, it
// does not itself rebuild the current revision. Rejected for an image-backed App
// (no repo, so no push to filter).
func (s *Service) SetBuildFilter(ctx context.Context, name string, filter *BuildFilterView) (AppView, error) {
	a, err := s.AuthorizeApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, name)
	if err != nil {
		return AppView{}, err
	}
	bf, changed, err := checkBuildFilter(a, name, filter)
	if err != nil {
		return AppView{}, err
	}
	if !changed {
		return s.view(a), nil
	}
	return s.recordedPatch(ctx, core.AuditVerbSetBuildFilter, a, func(a *appv1alpha1.App) {
		a.Spec.BuildFilter = bf
	})
}

// SetPreDeployCommand changes the pre-deploy command (spec.preDeployCommand,
// Render's Pre-Deploy Command) — a command run to completion against the new
// revision's image before it serves traffic (typically a migration). An empty
// command clears the step. Rejected for cron_job (its own Command already runs
// the image) and static_site (no running container) — the operator ignores the
// field there, so accepting it would be a silent no-op. Direct CR patch, not
// projection-owned (mirrors Builder/RootDir); the spec change bumps generation,
// so the command runs on the resulting rollout with no explicit restart.
func (s *Service) SetPreDeployCommand(ctx context.Context, name, command string) (AppView, error) {
	// SECURITY (codex round-5 F2): a pre-deploy command is attacker-chosen code
	// the service executes with its runtime identity and secret projections, so
	// it is create-like for exactly the reason SetCommands below is — gate on
	// can_create (developer and up), not can_operate.
	a, err := s.AuthorizeApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, name)
	if err != nil {
		return AppView{}, err
	}
	if err := s.checkPreDeployCommand(ctx, a, command); err != nil {
		return AppView{}, err
	}
	next := commandText(command)
	if next == a.Spec.PreDeployCommand {
		return s.view(a), nil
	}
	return s.recordedPatch(ctx, core.AuditVerbSetPreDeployCommand, a, func(a *appv1alpha1.App) {
		a.Spec.PreDeployCommand = next
	})
}

// SetCommands applies Render's runtime-specific build/start command PATCH.
// The official CLI sends these inside serviceDetails.envSpecificDetails; cron
// jobs call their start command `command`, while the other runtime-backed
// service types persist it as spec.startCommand.
func (s *Service) SetCommands(ctx context.Context, name string, buildCommand, startCommand *string) (AppView, error) {
	// SECURITY (codex #1): build/start commands are attacker-chosen code the
	// service executes with its runtime identity, so this is create-like, not
	// lifecycle — gate on can_create (developer and up), not can_operate.
	a, err := s.AuthorizeApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, name)
	if err != nil {
		return AppView{}, err
	}
	if err := s.checkCommands(ctx, a, buildCommand, startCommand, ""); err != nil {
		return AppView{}, err
	}
	set := func(spec *appv1alpha1.AppSpec) {
		if buildCommand != nil && !imageBuildCommandEcho(*spec, buildCommand) {
			setBuildCommand(spec, *buildCommand)
		}
		if startCommand != nil {
			strategy := targetBuildStrategy(*spec, patchTargetRuntime(ctx))
			if !(spec.Type == appv1alpha1.TypeCronJob && !nativeBuild(strategy) && commandText(*startCommand) == cronCommand(*spec)) {
				setStartCommandForStrategy(spec, *startCommand, strategy)
			}
		}
	}
	after := a.Spec.DeepCopy()
	set(after)
	if !patchJudged(ctx) {
		if err := checkNativeCommandsKept(a.Spec, *after); err != nil {
			return AppView{}, err
		}
	}
	if after.BuildCommand == a.Spec.BuildCommand &&
		after.StartCommand == a.Spec.StartCommand &&
		after.Command == a.Spec.Command &&
		after.Builder == a.Spec.Builder {
		return s.view(a), nil
	}
	return s.recordedPatch(ctx, core.AuditVerbSetCommands, a, func(a *appv1alpha1.App) { set(&a.Spec) })
}

// sourcePatch is SetSourceAndRegistryCredential's field set — Render's PATCH
// source object plus its context-sensitive registryCredentialId. Every field
// follows the same pointer convention: nil means omitted (preserve current).
type sourcePatch struct {
	Repo                 *string
	Image                *string
	Branch               *string
	RegistryCredentialID *string
	ImageOwnerID         *string

	expectedRegistryCredentialID *string
}

// SetRegistryCredential sets, changes, or clears an image-backed service's or
// Dockerfile build's explicit registry credential. An empty id is the
// explicit-clear operation.
// All adapters call this same verb so membership, host validation, Secret
// materialization, and error classification cannot drift.
func (s *Service) SetRegistryCredential(ctx context.Context, name, credentialID string) (AppView, error) {
	return s.SetSourceAndRegistryCredential(ctx, name, sourcePatch{RegistryCredentialID: &credentialID})
}

// RegistryCredentialRebinder is the workspace credential rotation flow's
// conditional use of the normal source-setting path.
func (s *Service) RegistryCredentialRebinder() func(context.Context, string, string, string) error {
	return func(ctx context.Context, id, oldID, newID string) error {
		_, err := s.SetSourceAndRegistryCredential(ctx, id, sourcePatch{
			RegistryCredentialID: &newID, expectedRegistryCredentialID: &oldID,
		})
		return err
	}
}

// SetSourceAndRegistryCredential applies Render's PATCH source object and its
// context-sensitive registryCredentialId together. The combined verb matters
// for `image:{imagePath,registryCredentialId}`: the credential is validated
// against the proposed image host before either source field reaches the App.
// A nil credential pointer preserves the current binding; pointer-to-empty
// clears it. Switching to a repo clears an old image credential unless the
// request explicitly supplies one for a Dockerfile build.
func (s *Service) SetSourceAndRegistryCredential(ctx context.Context, name string, patch sourcePatch) (AppView, error) {
	// SECURITY (codex #1): repointing a service at a new repo or image chooses the
	// executable the operator runs with the service identity — create-like, so gate
	// on can_create (developer and up), not the lifecycle-oriented can_operate.
	//
	// Deferred audit (w4/m122): this verb has the most post-authorization exits
	// of any in the map — an owner mismatch, a malformed repo URL, an image on a
	// static site, a bad branch, an unresolvable registry credential, an
	// inaccessible repository — plus an explicit no-op return when the resolved
	// source already matches. Every one of them used to report "Source changed".
	a, err := s.AuthorizeApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, name)
	if err != nil {
		return AppView{}, err
	}
	if patch.expectedRegistryCredentialID != nil {
		binding := a.Spec.RegistryCredentialID
		if !sameStringPtr(binding, patch.expectedRegistryCredentialID) {
			if sameStringPtr(binding, patch.RegistryCredentialID) {
				return s.view(a), nil
			}
			return AppView{}, registryBindingChanged()
		}
	}
	next, changed, err := s.checkSourcePatch(ctx, a, patch)
	if err != nil {
		return AppView{}, err
	}
	if !changed {
		return s.view(a), nil
	}
	if !patchJudged(ctx) {
		after := a.DeepCopy()
		next.applySourceChange(after)
		if err := checkNativeCommandsKept(a.Spec, after.Spec); err != nil {
			return AppView{}, err
		}
	}
	// Stamp the pending generation before writing the projector-owned source
	// row. If the following CR patch loses a race or the API becomes unavailable,
	// a later projector resync still cannot deploy the new source accidentally.
	conditional := patch.expectedRegistryCredentialID != nil
	if err := s.markSourcePendingWithLock(ctx, a, conditional); err != nil {
		return AppView{}, err
	}
	if s.Store != nil {
		if id := managedAppID(a); id != "" {
			if conditional {
				conditionalStore, ok := s.Store.(interface {
					ReplaceAppRegistryCredential(context.Context, string, string, string, string, string, string) (bool, error)
				})
				if !ok {
					return AppView{}, core.ErrRegistryCredentialsUnavailable
				}
				matched, err := conditionalStore.ReplaceAppRegistryCredential(ctx, id, a.Spec.Repo, a.Spec.Image, a.Spec.Branch,
					*patch.expectedRegistryCredentialID, *next.registryCredentialID)
				if err != nil {
					return AppView{}, fmt.Errorf("update registry credential binding: %w", err)
				}
				if !matched {
					return AppView{}, registryBindingChanged()
				}
			} else {
				if _, err := s.Store.SetAppSource(ctx, id, next.repo, next.image, next.branch, clonePtr(next.registryCredentialID)); err != nil {
					return AppView{}, fmt.Errorf("update source of truth: %w", err)
				}
				s.recordGitHubRepoID(ctx, id, next)
			}
		}
	}
	previousRepo := a.Spec.Repo
	previousBranch := a.Spec.Branch
	previousBuildSourceID := core.BuildSourceIDOfLink(a.Labels[core.LabelTenant], a.Spec.BuildSource)
	// SECURITY (codex #5): when the repository origin changes, the retained GitHub
	// clone token is scoped to the OLD origin. Static publisher and kpack would send
	// it to the new (possibly attacker-controlled) origin. Atomically clear the old
	// clone Secret and spec.cloneSecret; a replacement (if the new repo is a
	// connected private one) is minted on the next deploy.
	repoChanged := next.repo != a.Spec.Repo
	oldCloneSecret := a.Spec.CloneSecret
	// Render saves Update Source without deploying it. Deliberately bypass
	// patchFetched's rollout tracker; the pending marker tells the operator to
	// keep the active artifact until a later deploy verb stamps
	// AnnotationReleaseGeneration at this generation or newer.
	var updated AppView
	if conditional {
		updated, err = s.patchUntrackedWithLock(ctx, a, next.applySourceChange, true)
	} else {
		updated, err = s.patchHeldSource(ctx, a, next.applySourceChange)
	}
	if err != nil {
		return AppView{}, err
	}
	if repoChanged && oldCloneSecret != "" {
		if err := s.deleteCloneSecret(ctx, a.Namespace, a.Name); err != nil {
			log.Printf("apps: clear stale clone secret for %s after repo change: %v", a.Name, err)
		}
	}
	// The source really moved: past the no-op return above, past every
	// validation, and the CR patch landed. Detaching from a build source
	// records Render's artifact_source_changed (toBuildSourceId omitted)
	// instead of bex's source_changed (w4/m510).
	if previousBuildSourceID != "" && (next.repo != "" || next.image != "") {
		s.RecordServiceBuildSourceLinked(ctx, a, previousBuildSourceID, "")
	} else {
		s.recordSourceChanged(ctx, a, previousRepo, next.repo, previousBranch, next.branch, updated.UpdatedAt)
	}
	return updated, nil
}

func registryBindingChanged() error {
	return core.NewConflictError("REGISTRY_CREDENTIAL_BINDING_CHANGED",
		"the service's registry credential changed during replacement; retry to pick up its current binding", nil)
}

// triggerSourceDeploy starts one deploy after a dashboard Update Source save
// (w4/m593) and stamps its id, and whether it waits, onto the view. A
// suspended service (or a storeless server with no TriggerSourceDeploy hook)
// saves cleanly with no deploy. The deploy carries the save the view answers;
// behind an image override nothing saved waits.
func (s *Service) triggerSourceDeploy(ctx context.Context, id string, view AppView) (AppView, error) {
	if err := s.RequireKeyGrant(ctx, core.KeyDeploysRun); err != nil {
		return AppView{}, err
	}
	if s.TriggerSourceDeploy == nil || view.Suspended {
		return view, nil
	}
	depID, waits, err := s.TriggerSourceDeploy(ctx, id)
	if err != nil {
		return AppView{}, err
	}
	view.LatestDeployID, view.latestDeployWaits = depID, waits
	view.UndeployedChangesApplying = view.UndeployedChanges && view.UndeployedChangesReason != appv1alpha1.UndeployedReasonImageOverride
	return view, nil
}

// recordSourceChanged records a service's source change: source_changed, and
// the branch_changed fact, at updatedAt, when the change moved a tracked branch
// from fromBranch to toBranch on a repo-backed service (both before and after
// have a Git repository, w32/110). Switching to or from a prebuilt image, or
// touching an image service, never emits branch_changed.
// SetSourceAndRegistryCredential and a Blueprint apply (w9/092) record through
// it; a link to a build source, which tracks no branch of its own, passes none.
func (s *Service) recordSourceChanged(ctx context.Context, a *appv1alpha1.App, fromRepo, toRepo, fromBranch, toBranch, updatedAt string) {
	if fromRepo != "" && toRepo != "" && fromBranch != "" && toBranch != "" && fromBranch != toBranch {
		s.recordBranchChangedFact(ctx, a, fromBranch, toBranch, updatedAt)
	}
	s.RecordAppConfigChanged(ctx, a, core.AuditVerbSetSourceAndRegistryCredential)
}

// markSourcePending stamps the generation a source change will land at, so the
// operator keeps the active release serving until a deploy verb stamps
// AnnotationReleaseGeneration at that generation or newer. Behind a deploy
// the operator has not adopted yet, the same write records the spec that
// deploy was requested with, which a's stored spec still is
// (rollout.StoredSpec), so the operator runs it on that spec rather than
// holding it with the marker (core.HoldForNextDeploy, w22/m787). It
// never waits.
func (s *Service) markSourcePending(ctx context.Context, a *appv1alpha1.App) error {
	return s.markSourcePendingWithLock(ctx, a, false)
}

func (s *Service) markSourcePendingWithLock(ctx context.Context, a *appv1alpha1.App, conditional bool) error {
	before := a.DeepCopy()
	if err := core.HoldForNextDeploy(a, rollout.StoredSpec(s.Client, a)); err != nil {
		return err
	}
	// Under a rollout.Stage a is the staged copy, which may already carry the
	// record an earlier held row of the same patch decided. This write goes
	// straight to the API server, so it carries the record whatever a held.
	if _, recorded := a.Annotations[appv1alpha1.AnnotationRequestedRelease]; recorded {
		delete(before.Annotations, appv1alpha1.AnnotationRequestedRelease)
	}
	return s.Client.Patch(ctx, a, sourceMergePatch(before, conditional))
}

func sourceMergePatch(before *appv1alpha1.App, conditional bool) client.Patch {
	if conditional {
		return client.MergeFromWithOptions(before, client.MergeFromWithOptimisticLock{})
	}
	return client.MergeFrom(before)
}

func sameStringPtr(a, b *string) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}

// sourceFields is the validated source a sourcePatch resolves to — the four
// spec fields that must move together so a half-applied switch is impossible.
type sourceFields struct {
	repo                 string
	image                string
	branch               string
	registryCredentialID *string
	// githubRepoID is GitHub's id for repo when the workspace's installation
	// grants it (w10/m490): the id a push matches the service by. It follows
	// repo: a new repo starts at 0 and checkSourcePatch's repository check
	// supplies it.
	githubRepoID int64
	// nativeLink reports that the service leaves a native build source, whose
	// start command the build baked into its image (settleSourceSwitch).
	// checkSourcePatch reads it from the carrier.
	nativeLink bool
	// resolveDefaultBranch reports that the patch switched to a different
	// repository without specifying a non-empty branch, so checkSourcePatch
	// adopts ValidateRepo's reported default branch (w32/108).
	resolveDefaultBranch bool
}

// resolvesRepoDefaultBranch reports whether switching from currentRepo to
// nextRepo with patchBranch should resolve nextRepo's default branch from
// ValidateRepo rather than preserving the previous branch (w32/108).
func resolvesRepoDefaultBranch(currentRepo, nextRepo string, patchBranch *string) bool {
	return nextRepo != "" &&
		core.CanonicalRepo(nextRepo) != core.CanonicalRepo(currentRepo) &&
		(patchBranch == nil || strings.TrimSpace(*patchBranch) == "")
}

// applyTo writes the resolved source onto a's spec. One writer for all three
// places that need it — the credential probe's scratch App, the preflight's
// probe, and the real patch — because "these four move together" is the whole
// reason the type exists; a fifth source field added to sourceFields must not
// be able to reach the write while the two probes still validate the old four.
// applySourceChange moves a to f: the source fields and, when the repository
// origin changes, the clone token scoped to the old origin (codex #5), reminted
// on the next deploy.
func (f sourceFields) applySourceChange(a *appv1alpha1.App) {
	if f.repo != a.Spec.Repo {
		a.Spec.CloneSecret = ""
	}
	// A pinned commit belongs to the repository and branch it was resolved
	// from; the next deploy builds the new source's own (w5/138).
	if f.repo != a.Spec.Repo || f.branch != a.Spec.Branch {
		a.Spec.BuildCommit = ""
	}
	f.applyTo(a)
}

func (f sourceFields) applyTo(a *appv1alpha1.App) {
	before := a.Spec
	// A service given its own repo or image no longer builds from a build
	// source (w2/m254 t005).
	if f.repo != "" || f.image != "" {
		a.Spec.BuildSource = nil
	}
	a.Spec.Repo = f.repo
	a.Spec.Image = f.image
	a.Spec.Branch = f.branch
	a.Spec.RegistryCredentialID = clonePtr(f.registryCredentialID)
	core.SetGitHubRepoID(a, f.githubRepoID)
	keepSwitchBackCommands(a, before, settleSourceSwitch(before, &a.Spec, f.nativeLink))
}

// resolveSourcePatch folds a sourcePatch onto the App's current source,
// validating each supplied field. Repo and image are mutually exclusive: a
// single patch cannot supply both, and setting either clears the other.
func resolveSourcePatch(a *appv1alpha1.App, patch sourcePatch) (sourceFields, error) {
	if patch.Repo != nil && patch.Image != nil {
		return sourceFields{}, errPrebuiltImageField("repo")
	}
	next := sourceFields{
		repo:                 a.Spec.Repo,
		image:                a.Spec.Image,
		branch:               a.Spec.Branch,
		registryCredentialID: clonePtr(a.Spec.RegistryCredentialID),
		githubRepoID:         core.GitHubRepoID(a),
	}
	if patch.Repo != nil {
		next.repo = strings.TrimSpace(*patch.Repo)
		if next.repo == "" || !store.ValidRepo(next.repo) {
			return sourceFields{}, fmt.Errorf("%w: %s", core.ErrBadRequest, store.RepoRule)
		}
		next.image = ""
	}
	if patch.Image != nil {
		// The same rule the create path enforces: a static site is built from
		// its repo and published to the object-store origin (ADR029), so
		// repointing one at a prebuilt image would strand it.
		if a.Spec.Type == appv1alpha1.TypeStaticSite {
			return sourceFields{}, fmt.Errorf("%w: a static_site builds from a Git repo; a prebuilt image is not supported", core.ErrBadRequest)
		}
		next.image = strings.TrimSpace(*patch.Image)
		if next.image == "" {
			return sourceFields{}, fmt.Errorf("%w: image path is required", core.ErrBadRequest)
		}
		if err := store.ValidateImage(next.image); err != nil {
			return sourceFields{}, fmt.Errorf("%w: %v", core.ErrBadRequest, err)
		}
		// The current image written back in another spelling, such as the
		// qualified form reads return, keeps the stored one and so changes
		// nothing (w34-routine/382).
		if store.SameImageRef(next.image, a.Spec.Image) {
			next.image = a.Spec.Image
		}
		next.repo = ""
	}
	next.resolveDefaultBranch = resolvesRepoDefaultBranch(a.Spec.Repo, next.repo, patch.Branch)
	if next.repo == "" {
		// A service with no Git repository (prebuilt image or build-source link)
		// cannot declare a non-empty branch (w32/110); echoing empty "" stays a
		// no-op and preserves any retained spec.Branch for a switch back to Git.
		if patch.Branch != nil && strings.TrimSpace(*patch.Branch) != "" {
			if next.image != "" {
				return sourceFields{}, errPrebuiltImageField("branch")
			}
			return sourceFields{}, errNoRepoToBuild(a.Name, "branch only applies to build-from-git")
		}
	} else {
		if patch.Branch != nil {
			next.branch = strings.TrimSpace(*patch.Branch)
			// An explicit empty means "back to the default" — the setter family's
			// convention (empty clears to the default, cf. SetCommands); on a repo
			// switch checkSourcePatch resolves the new repository's default branch,
			// otherwise the fallback below restores DefaultBranch. Only a non-empty
			// ref is validated.
			if next.branch != "" && !store.ValidGitRef(next.branch) {
				return sourceFields{}, fmt.Errorf("%w: invalid branch", core.ErrBadRequest)
			}
		} else if next.resolveDefaultBranch {
			// A branch names a ref of one repository, so switching to another
			// repository without specifying a branch starts from the new repo's
			// default (resolved by checkSourcePatch, falling back to DefaultBranch
			// when ValidateRepo has no opinion) instead of keeping an image's
			// placeholder "main" or the old repository's branch (w32/108).
			next.branch = ""
		}
		if next.branch == "" {
			next.branch = appv1alpha1.DefaultBranch
		}
	}
	if patch.RegistryCredentialID != nil {
		value := strings.TrimSpace(*patch.RegistryCredentialID)
		next.registryCredentialID = &value
	} else if patch.Repo != nil {
		// A source-kind switch stops using the former image credential. This is
		// omission-as-preserve for ordinary PATCHes, but an explicit repo switch
		// cannot retain image-only authentication intent.
		next.registryCredentialID = nil
	}
	// The id names the repository it was read for; any other forgets it.
	if next.repo != a.Spec.Repo {
		next.githubRepoID = 0
	}
	return next, nil
}

// recordBranchChangedFact appends the branch_changed fact after a source
// patch moved the tracked branch, stamped with the patch's own UpdatedAt so
// the feed matches the write (mirrors GitWebhook.recordBranchDeletedFact).
func (s *Service) recordBranchChangedFact(ctx context.Context, a *appv1alpha1.App, from, to, updatedAt string) {
	if s.EventFacts == nil {
		return
	}
	appID := managedAppID(a)
	if appID == "" {
		return
	}
	at := s.Now().UTC()
	if updatedAt != "" {
		if parsed, parseErr := time.Parse(time.RFC3339Nano, updatedAt); parseErr == nil {
			at = parsed
		}
	}
	fact := store.ServiceEventFact{
		SourceKey: fmt.Sprintf("branch:%s:%d", appID, at.UnixNano()),
		AppID:     appID, Type: store.EventFactBranchChanged, At: at,
		BranchFrom: from, BranchTo: to,
	}
	if _, err := s.EventFacts.InsertServiceEventFact(ctx, fact); err != nil {
		log.Printf("events: record branch change for %s: %v", appID, err)
	}
}

// SetCronJob changes a cron_job's schedule and/or command (spec.schedule +
// spec.command). Rejected for a non-cron service. Both args are optional — nil
// means "keep existing," which lets REST PATCH update one field without
// re-reading the other. A non-nil schedule must be a non-empty 5-field crontab;
// a non-nil command of "" clears the entrypoint override, including a legacy
// startCommand fallback (setCronCommand). Direct CR patch, not
// projection-owned (mirrors Builder/RootDir).
func (s *Service) SetCronJob(ctx context.Context, name string, schedule, command *string) (AppView, error) {
	// SECURITY (codex round-5 F2): the command IS the code the cron runs, so
	// supplying one (including clearing it, which changes what executes) is
	// create-like. A schedule-only change is a service setting, which Render's
	// Contributor cannot modify either (w9/m619), so both need can_create.
	a, err := s.AuthorizeApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, name)
	if err != nil {
		return AppView{}, err
	}
	if err := s.checkCronJob(ctx, a, name, schedule, command); err != nil {
		return AppView{}, err
	}
	set := func(spec *appv1alpha1.AppSpec) {
		if schedule != nil {
			spec.Schedule = strings.TrimSpace(*schedule)
		}
		if command != nil && commandText(*command) != cronCommand(*spec) {
			setCronCommand(spec, *command)
		}
	}
	after := a.Spec.DeepCopy()
	set(after)
	if after.Schedule == a.Spec.Schedule &&
		after.Command == a.Spec.Command &&
		after.StartCommand == a.Spec.StartCommand {
		return s.view(a), nil
	}
	return s.recordedPatch(ctx, core.AuditVerbSetCronJob, a, func(a *appv1alpha1.App) { set(&a.Spec) })
}

// checkCronJobSchedule is a cron job create's schedule check: present, then
// checkCronSchedule's.
func checkCronJobSchedule(schedule string) error {
	sched := strings.TrimSpace(schedule)
	if sched == "" {
		return core.NewBadRequestError(cronScheduleInvalid, "schedule is required for a cron_job", map[string]any{"field": "schedule"})
	}
	return checkCronSchedule(sched)
}

// checkCronSchedule refuses s unless it is a valid standard 5-field cron
// expression. It first requires exactly 5 whitespace-separated fields (bex's
// contract, matching Render — descriptors like @daily are not accepted), then
// parses the fields with the SAME parser the Kubernetes CronJob controller uses
// (github.com/robfig/cron/v3, cron.ParseStandard). Parsing here is the whole
// point: a field-count-only check let malformed-but-5-field schedules like
// "99 99 * * *" through to convergence, where the apiserver rejected the
// CronJob (minute/hour out of range) and flipped the App to Failed with no
// caller feedback. Validating with the operator's own parser guarantees "if
// bex accepts it, the CronJob accepts it."
//
// A schedule that parses but can never fire — a date that does not exist,
// like February 30/31 or April 31, or a field whose list is only empty items
// (", * * * *") — is refused too (w4/197): the CronJob would
// accept it and silently never run, while the header promised "Next run:
// now". robfig/cron's Next reports that as the zero time after searching
// five years, so a leap-day schedule (Feb 29) still passes.
func checkCronSchedule(s string) error {
	if len(strings.Fields(s)) != 5 {
		return errCronScheduleFormat
	}
	sched, err := cron.ParseStandard(s)
	if err != nil {
		return errCronScheduleFormat
	}
	if sched.Next(time.Now().UTC()).IsZero() {
		return core.NewBadRequestError(cronScheduleNeverFires,
			fmt.Sprintf("schedule %q never fires: no date and time matches all of its fields (e.g. February 31)", s),
			map[string]any{"field": "schedule"})
	}
	return nil
}

// The codes a schedule's refusal carries: one that is missing or not a 5-field
// cron expression, and one no date matches. The dashboard's
// cronScheduleProblem answers the same two (testdata/cron-schedule-vectors.json).
const (
	cronScheduleInvalid    = "SCHEDULE_INVALID"
	cronScheduleNeverFires = "SCHEDULE_NEVER_FIRES"
)

var errCronScheduleFormat = core.NewBadRequestError(cronScheduleInvalid,
	"schedule must be a valid 5-field cron expression (e.g. '0 * * * *')", map[string]any{"field": "schedule"})

// SetHealthCheckPath changes spec.healthCheckPath — what the operator wires
// into the container's startup and readiness probes (w1/m23/t001). A direct CR
// patch, not projection-owned (mirrors Builder/RootDir). Rejected for service
// types that have no HTTP port (cron_job, background_worker) since those never
// serve a health endpoint.
//
// An empty path CLEARS the field, selecting the TCP probe — it does not reset
// to "/" (w7/m80). That coercion used to make the field one-way: once any path
// was set, no surface could express "unset" again, so no caller could reach the
// TCP mode that is now the platform default and Render's. Clearing is also the
// documented migration for a service created before m80, which still carries a
// "/" the CRD default persisted at write time.
func (s *Service) SetHealthCheckPath(ctx context.Context, name string, path string) (AppView, error) {
	a, err := s.AuthorizeApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, name)
	if err != nil {
		return AppView{}, err
	}
	trimmed, err := checkHealthCheckPath(a, path)
	if err != nil {
		return AppView{}, err
	}
	if trimmed == a.Spec.HealthCheckPath {
		return s.view(a), nil
	}
	return s.recordedPatch(ctx, core.AuditVerbSetHealthCheckPath, a, func(a *appv1alpha1.App) {
		a.Spec.HealthCheckPath = trimmed
	})
}

// SetMaxShutdownDelay changes the maximum time Kubernetes gives a service's
// process to exit after SIGTERM before SIGKILL. It is a direct CR patch because
// the control-plane row does not own this field. Kubernetes rolls the Deployment
// when the pod template's terminationGracePeriodSeconds changes.
//
// A service with a disk takes only the default (validateMaxShutdownDelaySeconds)
// and stores none: a value it still holds from before the rule is cleared, and
// otherwise nothing is written.
func (s *Service) SetMaxShutdownDelay(ctx context.Context, name string, seconds int32) (AppView, error) {
	a, err := s.AuthorizeApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, name)
	if err != nil {
		return AppView{}, err
	}
	hasDisk := a.Spec.Disk != nil
	if err := validateMaxShutdownDelaySeconds(a.Spec.Type, hasDisk, &seconds); err != nil {
		return AppView{}, err
	}
	if hasDisk && a.Spec.MaxShutdownDelaySeconds == nil {
		return s.view(a), nil
	}
	if !hasDisk && effectiveMaxShutdownDelaySeconds(a.Spec.Type, a.Spec.MaxShutdownDelaySeconds) == seconds {
		return s.view(a), nil
	}
	return s.recordedPatch(ctx, core.AuditVerbSetMaxShutdownDelay, a, func(a *appv1alpha1.App) {
		a.Spec.MaxShutdownDelaySeconds = storedMaxShutdownDelaySeconds(a.Spec.Disk != nil, &seconds)
	})
}

// SetPort clears a port stored before w1/m1203 (port 0), and accepts the port
// the service already has as a no-op; any other port is refused, because PORT
// sets it, as on Render (portChange). Like SetIdleTTL, it survives only so a
// client that echoes the value it read keeps working. A stored port stays on
// spec.port, where the operator injects it as PORT and targets it with the
// Service, the Ingress backend and the health probe.
//
// Only an internally-addressable type has a port: web_service (the empty-type
// default included) and private_service.
//
// restartedAt is bumped: the port is release identity. Clearing it must roll
// the pods, or the running container keeps the old PORT while the Service,
// Ingress and probe have already moved.
func (s *Service) SetPort(ctx context.Context, name string, port int32) (AppView, error) {
	a, err := s.AuthorizeApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, name)
	if err != nil {
		return AppView{}, err
	}
	next, mode, changed, err := portChange(a, port)
	if err != nil {
		return AppView{}, err
	}
	// Nothing to change writes and deploys nothing (w34-routine/130).
	if !changed {
		return s.view(a), nil
	}
	result, err := s.writeThroughStoreFetched(ctx, a, func(ctx context.Context, id string) error {
		return s.Store.SetAppPort(ctx, id, next, mode)
	}, func(a *appv1alpha1.App) {
		a.Spec.Port, a.Spec.PortMode = next, mode
		a.Spec.RestartedAt = s.Now().UTC().Format(time.RFC3339)
	})
	if err != nil {
		return AppView{}, err
	}
	s.RecordAppConfigChanged(ctx, a, core.AuditVerbSetPort)
	return result, nil
}

// ServerPortView is Render's `serverPort`: one open port and its protocol.
// bex discovers TCP ports only, so protocol is always "TCP" today.
type ServerPortView struct {
	Port     int32  `json:"port"`
	Protocol string `json:"protocol"`
}

// serverPorts renders App.OpenPorts in Render's shape, keeping nil (no network
// address) nil.
func serverPorts(ports []int32) []ServerPortView {
	if ports == nil {
		return nil
	}
	out := make([]ServerPortView, len(ports))
	for i, port := range ports {
		out[i] = ServerPortView{Port: port, Protocol: string(corev1.ProtocolTCP)}
	}
	return out
}

// addressablePort reports the port a read surface publishes: the effective
// listening port for a type that has one, and zero for the types that do not.
// Kept beside InternalAddress's derivation so the published number and the
// `<slug>:<port>` string can never disagree — they are the same field, read
// twice, and a reader who compares them is entitled to find them equal.
func addressablePort(app *appv1alpha1.App) int32 {
	if !app.Spec.InternallyAddressable() {
		return 0
	}
	return app.ServicePort()
}

// settingsPort is AppView.ConfiguredPort: the saved port (App.SavedPort), which
// the serving network adopts only once a deploy promotes it, and which a
// Restart or rollback leaves pending (w4/m433).
func settingsPort(app *appv1alpha1.App) int32 {
	if !app.Spec.InternallyAddressable() {
		return 0
	}
	return app.SavedPort()
}

// validateServicePort checks a port about to be stored: PgHero's, and one a
// service carries from a native runtime to an image (imagePortModeFor). No
// client sends one (portChange).
//
// Ports below 1024 are accepted, as on Render: containerd 2.x's CRI default
// sets net.ipv4.ip_unprivileged_port_start=0 inside every pod, so a process
// binds :80 without NET_BIND_SERVICE — measured on production for the strict
// policy (docs/render-artifacts/container-privileges.md, w6/m149).
func validateServicePort(port int32) error {
	if port < 1 || port > 65535 {
		return fmt.Errorf("%w: port must be 1-65535", core.ErrBadRequest)
	}
	if appv1alpha1.IsReservedImagePort(port) {
		return fmt.Errorf("%w: port %d is reserved; clear it by sending port 0, then set the PORT environment variable to a different port", core.ErrBadRequest, port)
	}
	return nil
}

// SetAutoDeploy flips whether a signed git push to the tracked branch redeploys
// this App (spec.autoDeploy, Render's Auto-Deploy toggle). A direct CR patch,
// not projection-owned (mirrors Builder/RootDir), and no restartedAt bump —
// flipping the toggle changes future push behavior, it does not itself redeploy.
func (s *Service) SetAutoDeploy(ctx context.Context, name string, enabled bool) (AppView, error) {
	a, err := s.AuthorizeApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, name)
	if err != nil {
		return AppView{}, err
	}
	return s.setAutoDeployFetched(ctx, a, enabled, nil)
}

// SetAutoDeployTrigger sets Auto-Deploy from Render's autoDeployTrigger enum:
// off, commit, or checksPass, which waits for the pushed commit's GitHub
// checks (w1/m181) and needs the GitHub App's Checks: read permission.
func (s *Service) SetAutoDeployTrigger(ctx context.Context, name, trigger string) (AppView, error) {
	a, err := s.AuthorizeApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, name)
	if err != nil {
		return AppView{}, err
	}
	enabled, checksPass, err := parseTrigger(trigger)
	if err != nil {
		return AppView{}, err
	}
	if enabled == nil {
		return AppView{}, fmt.Errorf("%w: autoDeployTrigger is required", core.ErrBadRequest)
	}
	return s.setAutoDeployFetched(ctx, a, *enabled, checksPass)
}

// setAutoDeployFetched writes spec.autoDeploy and, when checksPass is non-nil,
// the checks gate, on an App its caller authorized. Turning checksPass on first
// proves the gate can work.
func (s *Service) setAutoDeployFetched(ctx context.Context, a *appv1alpha1.App, enabled bool, checksPass *bool) (AppView, error) {
	if enabled && prebuiltImageSource(a.Spec) {
		return AppView{}, errPrebuiltImageField(autoDeployField(checksPass))
	}
	fromTrigger := renderAutoDeployTrigger(a.Spec)
	trigger, err := s.gatedAutoDeployTrigger(ctx, a, enabled, checksPass)
	if err != nil {
		return AppView{}, err
	}
	result, err := s.patchFetched(ctx, a, func(a *appv1alpha1.App) {
		a.Spec.AutoDeploy = enabled
		a.Spec.AutoDeployTrigger = trigger
		core.SetAutoDeployDisabledReason(a, "")
		if !enabled || trigger != checksPassTrigger {
			clearCheckedPending(a)
		}
	})
	if err != nil {
		return AppView{}, err
	}
	s.recordAutoDeployChange(ctx, a, fromTrigger, result.AutoDeployTrigger)
	return result, nil
}

// gatedAutoDeployTrigger is the trigger an auto-deploy write of enabled and
// checksPass leaves on a: checksPass when it asks for it, else a's own.
// Turning checksPass on first proves the gate can work on a's repository.
func (s *Service) gatedAutoDeployTrigger(ctx context.Context, a *appv1alpha1.App, enabled bool, checksPass *bool) (string, error) {
	trigger := a.Spec.AutoDeployTrigger
	if checksPass != nil {
		trigger = createAutoDeployTrigger(true, checksPass)
	}
	if enabled && trigger == checksPassTrigger && !checksGated(a.Spec) {
		if err := s.requireChecksPermitted(ctx, a); err != nil {
			return "", err
		}
	}
	return trigger, nil
}

// recordAutoDeployChange records a setting change that moved a's auto-deploy
// trigger from one Render trigger to another: auto_deploy_enabled with the
// trigger now in force, or auto_deploy_disabled with the one it turned off.
// An unchanged trigger changes nothing Render would announce. SetAutoDeploy,
// SetAutoDeployTrigger and a Blueprint apply (w9/092) all record through it.
// A change between two triggers that both deploy is Render's
// UpdateAutoDeployTriggerEvent in the workspace audit log, and turning it on
// or off its UpdateAutoDeployEvent (w9/m449).
func (s *Service) recordAutoDeployChange(ctx context.Context, a *appv1alpha1.App, from, to string) {
	switch {
	case to == from:
	case from != core.AutoDeployTriggerOff && to != core.AutoDeployTriggerOff:
		s.RecordAutoDeployTriggerChanged(ctx, a, to)
	case to != core.AutoDeployTriggerOff:
		s.RecordAutoDeployEnabled(ctx, a, to)
	default:
		s.RecordAutoDeployDisabled(ctx, a, from, core.AutoDeployReasonSettingChange)
	}
}

// SetNotifyOnFail changes an App's deploy-failure notification override
// (spec.notifyOnFail, Render's exact name/enum — docs/render-artifacts/
// notify-on-fail.md). A direct CR patch, not projection-owned (mirrors
// AutoDeploy/DisplayName). Unrecognized value ⇒ core.ErrBadRequest.
func (s *Service) SetNotifyOnFail(ctx context.Context, name, value string) (AppView, error) {
	// Authorize first, so a caller who may not write is told so before any
	// word about the value; then parseNotifyOnFail refuses "" and the unknown.
	a, err := s.AuthorizeApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, name)
	if err != nil {
		return AppView{}, err
	}
	normalized, err := parseNotifyOnFail(value)
	if err != nil {
		return AppView{}, err
	}
	if appv1alpha1.EffectiveNotificationsToSendFor("", normalized) == a.Spec.EffectiveNotificationsToSend() {
		return s.view(a), nil
	}
	return s.recordedPatch(ctx, core.AuditVerbSetNotifyOnFail, a, func(a *appv1alpha1.App) {
		a.Spec.NotifyOnFail = normalized
		a.Spec.NotificationsToSend = ""
	})
}

// SetNotificationsToSend changes Render's authoritative service notification
// override. notifyOnFail remains a compatibility projection.
func (s *Service) SetNotificationsToSend(ctx context.Context, name, value string) (AppView, error) {
	// Authorize first, so a caller who may not write is told so before any
	// word about the value; then parseNotificationsToSend refuses "" and the unknown.
	a, err := s.AuthorizeApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, name)
	if err != nil {
		return AppView{}, err
	}
	normalized, err := parseNotificationsToSend(value)
	if err != nil {
		return AppView{}, err
	}
	if normalized == a.Spec.EffectiveNotificationsToSend() {
		return s.view(a), nil
	}
	return s.recordedPatch(ctx, core.AuditVerbSetNotificationsToSend, a, func(a *appv1alpha1.App) {
		a.Spec.NotificationsToSend = normalized
		a.Spec.NotifyOnFail = appv1alpha1.NotifyOnFailForNotificationsToSend(normalized)
	})
}

// SetPreviewNotificationsEnabled changes the other half of Render's service
// notification override (w9/112): default or false. bex has no preview
// environments, so the value is only kept and read back; true is refused.
func (s *Service) SetPreviewNotificationsEnabled(ctx context.Context, name, value string) (AppView, error) {
	// Authorize first, so a caller who may not write is told so before any
	// word about the value; then parsePreviewNotificationsEnabled refuses "" and the unknown.
	a, err := s.AuthorizeApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, name)
	if err != nil {
		return AppView{}, err
	}
	normalized, err := parsePreviewNotificationsEnabled(value)
	if err != nil {
		return AppView{}, err
	}
	if normalized == a.Spec.PreviewNotificationsEnabled {
		return s.view(a), nil
	}
	return s.recordedPatch(ctx, core.AuditVerbSetPreviewNotificationsEnabled, a, func(a *appv1alpha1.App) {
		a.Spec.PreviewNotificationsEnabled = normalized
	})
}

// SetSubdomainPolicy changes Render's renderSubdomainPolicy (enabled|disabled):
// whether the platform host <slug>.<domain> appears in the Ingress and status
// URL. "disabled" needs the service to have a custom domain, pending or
// verified, as on Render (checkSubdomainPolicy, w4/m965); until one verifies,
// the service has no public address, which Render's confirmation also warns of.
func (s *Service) SetSubdomainPolicy(ctx context.Context, name, policy string) (AppView, error) {
	// Authorize first, so a caller who may not write is told so before any
	// word about the value; then parseSubdomainPolicy refuses "" and the unknown.
	a, err := s.AuthorizeApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, name)
	if err != nil {
		return AppView{}, err
	}
	if err := parseSubdomainPolicy(policy); err != nil {
		return AppView{}, err
	}
	var view AppView
	err = s.withServingDomainLock(ctx, a, func(ctx context.Context, fresh *appv1alpha1.App) error {
		normalized, err := s.checkSubdomainPolicy(ctx, fresh, policy)
		if err != nil {
			return err
		}
		if effectiveSubdomainPolicy(fresh.Spec.SubdomainPolicy) == normalized {
			view = s.view(fresh)
			return nil
		}
		if normalized == appv1alpha1.SubdomainPolicyDisabled {
			s.recordRoutersBeforeHostChange(ctx, fresh)
		}
		view, err = s.recordedPatch(ctx, core.AuditVerbSetSubdomainPolicy, fresh, func(a *appv1alpha1.App) {
			a.Spec.SubdomainPolicy = normalized
		})
		return err
	})
	return view, err
}

// SetIPAllowList replaces the App's inbound rule set. CIDRs are validated;
// descriptions persist as metadata and never influence enforcement. An empty
// list blocks every public request, as on Render ("If you delete all rules,
// Render blocks all inbound traffic"); the allow-all rule opens the service
// again (core.ServiceAllowListToSpec, w8/m157). Only meaningful for
// web_service and static_site.
// authorizeSetIPAllowList is SetIPAllowList's authorize head: the
// can_create check under deferred allowed-write audit, named with the
// verb, so a denial records at once and an allowed head stays silent for
// the verb's one row. Adapters that judge arguments before calling the
// verb (the GraphQL resolver's shape checks) run it first, so unauthorized
// callers read the authz refusal instead of the argument's 400 — the
// ordering authorizeCreate established for the creates.
func (s *Service) authorizeSetIPAllowList(ctx context.Context, name string) (context.Context, *appv1alpha1.App, error) {
	ctx = core.WithAuditVerb(core.WithDeferredAllowedWriteAudit(ctx), core.AuditVerbSetIPAllowList)
	a, err := s.AuthorizeApp(ctx, core.RelCanCreate, name)
	return ctx, a, err
}

func (s *Service) SetIPAllowList(ctx context.Context, name string, entries []core.IPAllowListEntry) (AppView, error) {
	ctx, a, err := s.authorizeSetIPAllowList(ctx, name)
	if err != nil {
		return AppView{}, err
	}
	// CIDRs are judged only once the caller is known to be allowed to
	// write: an unauthorized caller reads the authz refusal above, never
	// this 400 (stageIPAllowList re-judges them on the app below).
	if err := core.ValidateAllowList(entries); err != nil {
		return AppView{}, err
	}
	saved, err := s.stageIPAllowList(ctx, a, entries)
	if err != nil {
		return AppView{}, err
	}
	var v AppView
	if slices.Equal(a.Spec.EffectiveIPAllowListEntries(), saved) {
		v = s.view(a)
	} else {
		v, err = s.recordedPatch(ctx, core.AuditVerbSetIPAllowList, a, func(a *appv1alpha1.App) {
			a.Spec.SetIPAllowListEntries(saved)
		})
		if err != nil {
			return AppView{}, err
		}
	}
	// The save is accepted either way (m150 Decision 2 warns, never refuses);
	// the response names the hosts where the new list sees Cloudflare.
	v.IPAllowListProxiedDomains = s.allowListProxiedDomains(ctx, a)
	return v, nil
}

// allowListProxiedDomains is AppView.IPAllowListProxiedDomains for a: the
// Cloudflare-proxied custom domains, but only while a's own allowlist
// actually restricts traffic.
func (s *Service) allowListProxiedDomains(ctx context.Context, a *appv1alpha1.App) []string {
	if !core.AllowListRestricts(serviceAllowList(a.Spec)) {
		return nil
	}
	return s.ProxiedHosts.CloudflareProxied(ctx, core.AppCustomDomains(a))
}

// ConfigureMaintenanceMode is the explicit atomic-object spelling used by the
// REST and Blueprint adapters. SetMaintenanceMode remains the canonical Core
// verb name recorded by audit, activity, and webhook projections.
func (s *Service) ConfigureMaintenanceMode(ctx context.Context, name string, in MaintenanceModeView) (AppView, error) {
	return s.SetMaintenanceMode(ctx, name, in)
}

// SetMaintenanceMode validates and writes Render's two-key object in one
// patch. Field-level audit/activity/webhook effects are emitted only after the
// patch succeeds, URI first and then enabled when both changed.
func (s *Service) SetMaintenanceMode(ctx context.Context, name string, in MaintenanceModeView) (AppView, error) {
	return s.setMaintenanceMode(ctx, name, in)
}

// setMaintenanceMode is deliberately unexported so callerVerb walks through
// it to SetMaintenanceMode, including for denied writes entering through the
// Configure alias above.
func (s *Service) setMaintenanceMode(ctx context.Context, name string, in MaintenanceModeView) (AppView, error) {
	auditCtx := core.WithDeferredAllowedWriteAudit(ctx)
	a, err := s.AuthorizeApp(auditCtx, core.RelCanCreate, name)
	if err != nil {
		return AppView{}, err
	}
	in, err = s.checkMaintenanceMode(ctx, a, in)
	if err != nil {
		return AppView{}, err
	}
	current := maintenanceModeView(a.Spec.MaintenanceMode)
	if current == in {
		return s.view(a), nil
	}
	var uri *core.MaintenanceURIChange
	if current.URI != in.URI {
		uri = &core.MaintenanceURIChange{From: current.URI, To: in.URI}
	}
	var enabledChanged *bool
	if current.Enabled != in.Enabled {
		enabled := in.Enabled
		enabledChanged = &enabled
	}
	result, err := s.patchFetched(ctx, a, func(a *appv1alpha1.App) {
		a.Spec.MaintenanceMode = maintenanceModeSpec(in)
	})
	if err != nil {
		return AppView{}, err
	}
	s.RecordMaintenanceModeEffects(ctx, a, uri, enabledChanged)
	return result, nil
}

// SetDisplayName changes the human-facing label for an App without changing
// its immutable Kubernetes object name or any identity derived from that name
// (including platform hostnames and TLS secret names). The label is kept as
// typed, as Render's rename keeps a name, and only an empty one is refused
// (core.CheckTypedName, w6/465).
//
// The CR remains the writer of truth — displayName is not projector-owned, so
// unlike suspend/scale/plan a resync will never revert the patch. The row write
// alongside it is a read projection (w6/m101): the workspace-wide event feed
// joins apps at dispatch time and has no CR to read, so without the mirror
// every webhook and push notification for a renamed service reports the
// immutable creation-time name.
func (s *Service) SetDisplayName(ctx context.Context, name, displayName string) (AppView, error) {
	a, err := s.AuthorizeApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, name)
	if err != nil {
		return AppView{}, err
	}
	label, err := checkDisplayName(a, displayNameField, displayName)
	if err != nil {
		return AppView{}, err
	}
	from := core.DisplayedAppName(a)
	view, err := s.writeThroughStoreFetched(ctx, a,
		func(ctx context.Context, id string) error {
			// The store refuses a name another service in the workspace is
			// shown as (w8/m47, w8/367) — create's rule and answer, naming the
			// name the service would show.
			if err := s.Store.SetAppDisplayName(ctx, id, label); errors.Is(err, store.ErrConflict) {
				return errServiceNameInUse(store.ShownServiceName(label, core.AppPublicName(a)))
			} else if err != nil {
				return err
			}
			return nil
		},
		func(a *appv1alpha1.App) { a.Spec.DisplayName = label })
	if err != nil {
		return AppView{}, err
	}
	if to := core.DisplayedAppName(a); from != to {
		s.RecordDisplayNameChanged(ctx, a, from, to)
	}
	return view, nil
}

// displayNameField is the label's name on GraphQL and MCP, and bex's own on REST
// (ServicePatch.DisplayNameKey).
const displayNameField = "displayName"

// checkDisplayName is the label a stores for value, which may not be empty. A
// value that shows the name a already shows is no rename and keeps a's own
// label, "" included: a PATCH may repeat the name it read of a service that has
// none. field is the name the write sent it as, for the refusal.
func checkDisplayName(a *appv1alpha1.App, field, value string) (string, error) {
	if err := core.NotFoundIfDeleting(a); err != nil {
		return "", err
	}
	if err := core.CheckTypedName(field, value); err != nil {
		return "", err
	}
	if value == core.DisplayedAppName(a) {
		return a.Spec.DisplayName, nil
	}
	return value, nil
}

// The REST resume's refusals (w5/m776). Render's API resumes a service only
// when a user is one of its suspenders, and answers anything else, a service
// that is not suspended included, with a 400 (#291, read from its API source).
const (
	ResumeErrorNotSuspended     = "SERVICE_NOT_SUSPENDED"
	ResumeErrorNotUserSuspended = "SERVICE_NOT_SUSPENDED_BY_USER"
)

// suspend adds its owner's hold to name's suspension, with the row as the
// single writer of intent. changed is false when the owner already held it:
// nothing is written, which Render's API answers 200 instead of 202 (#291,
// w5/m776). When anySuspendedNoOp is true (MCP suspend_service), any existing
// suspension (including billing/crash-loop) is also a no-op with changed=false
// so the caller gets already_suspended without modifying holds. Otherwise on a
// service the platform suspended, it adds the owner's hold beside the
// platform's, as Render's API does, so the service stays down once the
// platform lifts its own. Suspending a member App of a
// protectedStatus=protected Environment is guarded (w6/m19,
// requireUnprotected).
func (s *Service) suspend(ctx context.Context, name string, anySuspendedNoOp bool) (view AppView, changed bool, err error) {
	// Deferred audit (w4/m122): the guard below runs AFTER authorization and
	// refuses in ordinary use (suspending a member of a protected environment
	// without confirmation), which used to put "Service suspended" in the feed
	// for a service whose state never moved.
	a, err := s.AuthorizeAppAs(core.WithDeferredAllowedWriteAudit(ctx), core.AuditVerbSuspend, core.RelCanOperate, name)
	if err != nil {
		return AppView{}, false, err
	}
	// Once authorized, a Render-surface suspend spends the service's deploy
	// row, whatever its spelling (core.SettleDeployRowSpend).
	if err := core.SettleDeployRowSpend(ctx, s.ServiceDeployRate, s.Now(), core.AppPublicID(a)); err != nil {
		return AppView{}, false, err
	}
	if err := s.requireUnprotected(ctx, a, "suspend"); err != nil {
		return AppView{}, false, err
	}
	// Already suspended: a repeated suspend changes nothing, so it writes
	// nothing, logs no suspension event and emits no audit/activity-feed
	// entry, matching Scale and setMaintenanceMode (no-op writes must not
	// amplify events or webhooks). The sibling Postgres and KeyValue verbs
	// answer the current state the same way. A Suspend while a Resume's
	// deploy is in flight is the exception (w5/m773): it ends that resume,
	// dropping its mark, which ends the deploy as a suspend ends any rollout
	// and parks the service again.
	endsResume := a.ResumeRolling()
	if !endsResume && (a.UserSuspended() || (anySuspendedNoOp && a.Spec.Suspended)) {
		return s.view(a), false, nil
	}
	wasSuspended := a.Spec.Suspended
	now := s.Now()
	// A suspend cancels a cron job's run in progress in its own write, as
	// Render's does (#291, w5/m775).
	cancelRun, canceledRunID := suspendCancelsCronRun(a, now)
	// The Resume this ends, and the crash loop's hold its audit row logged
	// lifted for a user who held none (w37/028), which stays.
	resume, kept := "", ""
	view, err = s.writeThroughStoreFetched(ctx, a,
		func(ctx context.Context, id string) error { return s.Store.SetAppSuspended(ctx, id, true) },
		func(a *appv1alpha1.App) {
			resume, kept = "", ""
			if a.ResumeRolling() {
				resume, kept = a.Annotations[appv1alpha1.AnnotationResumeReleaseGeneration], store.ResumeLoggedSuspender(a)
			}
			a.HoldSuspension(core.AnnotUserSuspended, now.UTC().Format(time.RFC3339), now)
			if cancelRun != nil {
				recordPendingCronCancel(a, cancelRun, now)
			}
		})
	if err != nil {
		return AppView{}, false, err
	}
	s.endDeploysInProgress(ctx, a)
	// Record the canceler only once the suspend has landed (w37/027):
	// cron_job_run_ended joins cron_run_actors at read time, so a write here
	// still names the caller even if the operator settles the run first, while
	// a refused suspend never leaves a canceler row. A failed record costs
	// only the run's canceledBy: the suspend already canceled it.
	if canceledRunID != "" {
		if err := s.recordCronRunCancel(ctx, a.Labels[store.LabelAppID], canceledRunID); err != nil {
			log.Printf("apps: cron %s: record the suspend's cancel of %s: %v", a.Name, canceledRunID, err)
		}
	}
	s.RecordAppConfigChanged(ctx, a, core.AuditVerbSuspend)
	// The user's hold this adds is the Suspend's own suspender_added; the
	// crash loop's the ended Resume logged lifted is logged back (w5/203).
	if appID := managedAppID(a); kept != "" && s.EventFacts != nil && appID != "" {
		if _, err := s.EventFacts.InsertServiceEventFact(ctx, store.ResumeKeptHoldFact(appID, resume, kept, now)); err != nil {
			log.Printf("apps: %s: log the suspender a resume keeps: %v", a.Name, err)
		}
	}
	// A service that was running stops: logged after the audit row, so the
	// feed reads "Suspended by" before "Service suspended" (w21/065). One the
	// platform or a rolling resume already held suspended changes no state.
	if !wasSuspended {
		s.logSuspensionChange(ctx, name, a, true)
	}
	if s.Kick != nil {
		s.Kick()
	}
	return view, true, nil
}

// endDeploysInProgress ends a's deploys in progress with the suspend that just
// landed, as Render's suspend does. The control plane's next pass ends them too
// while the service still reads suspended, so a failure is left to it.
func (s *Service) endDeploysInProgress(ctx context.Context, a *appv1alpha1.App) {
	deploys, ok := s.Store.(rollout.DeployLister)
	id := managedAppID(a)
	if !ok || id == "" {
		return
	}
	open, err := deploys.ListDeploys(ctx, id, store.DeployFilter{Statuses: store.OpenDeployStatuses()})
	var newest int64
	for _, d := range open {
		newest = max(newest, d.Generation)
	}
	if newest > 0 {
		err = store.StampSuspendedRelease(ctx, s.Client, a.DeepCopy(), newest)
	}
	// A release that already serves is live, not canceled.
	if err != nil && !errors.Is(err, store.ErrReleaseServes) {
		log.Printf("apps: %s: end the deploy in progress at its suspend: %v", a.Name, err)
	}
}

type resumeMode int

const (
	resumeDefault resumeMode = iota
	resumeREST
	resumeMCP
)

// resumeService lifts the holds a resume lifts from name's suspension: its
// owner's and a crash loop's, as Render's resume does, and a spent
// allowance's or an unpaid invoice's once it no longer applies (the month
// ended, the service runs a paid plan, the workspace can pay). Once no hold
// remains the service comes back (resume).
//
// mode selects surface rules: resumeREST selects Render's API rules (#291,
// w5/m776) where a service that is not suspended or whose owner holds no
// suspension is refused 400 and a billing hold that still applies stays;
// resumeMCP selects Render's MCP rules (w5/m774, w9/m801) where a running
// service returns resumed=false without a write and a non-user or billing hold
// refuses 409 via resumeBlocked, strictly after RelCanOperate and
// requireUnprotected; resumeDefault (GraphQL, the dashboard) answers a running
// service as it is, lifts a crash loop alone, logged as the crash loop's
// suspender_removed with the caller as resumedByUser (w37/028), and refuses
// an active billing hold with what lifts it.
func (s *Service) resumeService(ctx context.Context, name string, mode resumeMode) (AppView, bool, error) {
	// Deferred audit (w4/m122): the guards below run AFTER authorization, and
	// refuse in ordinary use (resuming into a delinquent workspace), which
	// used to put "Service resumed" in the feed for a service whose state
	// never moved.
	a, err := s.AuthorizeAppAs(core.WithDeferredAllowedWriteAudit(ctx), core.AuditVerbResume, core.RelCanOperate, name)
	if err != nil {
		return AppView{}, false, err
	}
	// Once authorized, a Render-surface resume spends the service's deploy
	// row, whatever its spelling (core.SettleDeployRowSpend).
	if err := core.SettleDeployRowSpend(ctx, s.ServiceDeployRate, s.Now(), core.AppPublicID(a)); err != nil {
		return AppView{}, false, err
	}
	if err := s.requireUnprotected(ctx, a, "resume"); err != nil {
		return AppView{}, false, err
	}
	if mode == resumeREST {
		if err := apiResumeRefusal(a); err != nil {
			return AppView{}, false, err
		}
	}
	// Already running: a resume changes nothing, so it writes nothing, opens
	// no deploy, and logs no event, on every surface and before any billing
	// refusal (w37/m977). The projection disables it (PrecondNotSuspended).
	// In particular it must not open a service_resumed deploy for a service
	// that never stopped.
	if !a.Spec.Suspended {
		return s.view(a), false, nil
	}
	if mode == resumeMCP {
		v := s.view(a)
		if err := resumeBlocked(v, v.Suspenders()); err != nil {
			return AppView{}, false, err
		}
	}
	lifted, err := s.resumeLifts(ctx, a, mode == resumeREST)
	if err != nil {
		return AppView{}, false, err
	}
	// A crash loop's hold on a service its owner never suspended is the one
	// suspender this Resume logs, on its own audit row with the caller as
	// resumedByUser, and no platform fact logs it again (w37/028).
	logged, suspenders := store.ResumeLoggedSuspender(a), store.ResumePlatformSuspenders(a)
	if a.SuspensionHeldWithout(lifted...) {
		// A billing hold that still applies keeps the service down: the
		// resume lifts the owner's hold, and the crash loop's, and nothing
		// comes back.
		view, err := s.patchFetched(ctx, a, func(a *appv1alpha1.App) { a.LiftSuspension(lifted...) })
		if err != nil {
			return AppView{}, false, err
		}
		s.RecordResumed(ctx, a, logged)
		s.recordPlatformSuspenders(ctx, a, suspenders)
		if s.Kick != nil {
			s.Kick()
		}
		return view, true, nil
	}
	view, outcome, err := s.resume(ctx, name, a, lifted)
	if err != nil {
		return AppView{}, false, err
	}
	// A Resume repeated while its deploy is in flight changes nothing.
	if outcome == resumePending {
		return view, true, nil
	}
	s.RecordResumed(ctx, a, logged)
	// Logged after the audit row, so the feed reads "Resumed by" before
	// "Service resumed" (w21/065, from w5/m369 and w4/604), and the
	// platform's holds this lifted as the platform's (w37/m977). A resume
	// that opened a deploy has not lifted the suspension yet: the control
	// plane logs the change, and the platform's holds, when it lifts them,
	// once that deploy is live (w5/m773), and logs the user's suspender back
	// if it never goes live (w5/203).
	if outcome == resumedNow {
		s.recordPlatformSuspenders(ctx, a, suspenders)
		s.logSuspensionChange(ctx, name, a, false)
	}
	if s.Kick != nil {
		s.Kick()
	}
	return view, true, nil
}

// apiResumeRefusal is Render's API's 400 for a resume of a: one that is not
// suspended, and one whose owner holds no suspension.
func apiResumeRefusal(a *appv1alpha1.App) error {
	id := publicID(a)
	if !a.Spec.Suspended {
		return core.NewBadRequestError(ResumeErrorNotSuspended,
			fmt.Sprintf("service %s is not suspended, so there is nothing to resume", id),
			map[string]any{"serviceId": id})
	}
	if !a.UserSuspended() {
		suspenders := core.AppSuspenders(a)
		return core.NewBadRequestError(ResumeErrorNotUserSuspended,
			fmt.Sprintf("service %s is suspended, but not by a user (suspenders: %s); the API resumes only "+
				"a service a user suspended", id, strings.Join(suspenders, ", ")),
			map[string]any{"serviceId": id, "suspenders": suspenders})
	}
	return nil
}

// resumeLifts is the marks a resume of a lifts. The dunning gate refuses a
// resume while the workspace's invoices are overdue, so past it an
// overdue-invoice hold no longer applies and goes with the rest. A spent
// allowance's hold, and a Free web service's high egress (w5/m777), goes once
// it no longer applies; while it does, it refuses the resume with what lifts
// it, or under api stays in place. Spent Free hours the sweeper has not held
// the service for yet (w5/m929) leave no hold to keep, so they refuse under
// api too.
func (s *Service) resumeLifts(ctx context.Context, a *appv1alpha1.App, api bool) ([]string, error) {
	if err := s.RequireBillingMutation(ctx, a.Labels[core.LabelTenant]); err != nil {
		return nil, err
	}
	lifted := []string{core.AnnotUserSuspended, core.AnnotCrashLoopSuspended, core.AnnotCrashLoopObserved, core.AnnotBillingEnforcement}
	// In billingSuspension's order (Render's banner checks Monthly Quota
	// Exceeded first): when several holds apply, the refusal names the same
	// first cause the banner and the action-capability projection name.
	for _, allowance := range []struct {
		annotation string
		check      func() error
	}{
		{core.AnnotBandwidthSuspended, func() error { return s.requireBandwidthAvailable(ctx, a) }},
		{core.AnnotFreeHoursSuspended, func() error { return s.requireFreeHoursAvailable(ctx, a) }},
		{core.AnnotHighEgressSuspended, func() error { return s.requireHighEgressLifted(a) }},
	} {
		err := allowance.check()
		var coded *core.CodedError
		switch {
		case err == nil:
			lifted = append(lifted, allowance.annotation)
		case !api || !a.HeldByAny(allowance.annotation) || !errors.As(err, &coded) || !slices.Contains(billingHoldCodes, coded.Code):
			return nil, err
		}
	}
	// Last, so a spent allowance still names itself. The workspace of a paid
	// service may have removed its card since the service was suspended.
	if core.PaidService(a) {
		if err := s.RequirePaymentMethod(ctx, a.Labels[core.LabelTenant]); err != nil {
			return nil, err
		}
	}
	return lifted, nil
}

// billingHoldCodes are the refusals of a billing hold that a REST resume
// leaves in place rather than refuses with (w5/m776).
var billingHoldCodes = []string{FreeHoursErrorCode, BandwidthErrorCode, HighEgressErrorCode}

// logSuspensionChange logs a's suspension moving to suspended for the event
// feed, which replays every action in order, so two actions closer together
// than one reconcile pass still report two events each, and push and
// webhooks send them all.
func (s *Service) logSuspensionChange(ctx context.Context, name string, a *appv1alpha1.App, suspended bool) {
	marker, ok := s.Store.(store.SuspensionLogger)
	if !ok {
		return
	}
	if appID := managedAppID(a); appID != "" {
		if err := marker.RecordServiceSuspensionChange(ctx, appID, suspended, s.Now()); err != nil {
			log.Printf("apps: %s: %v", a.Name, err)
		}
	}
}

// markResumeLifts records the platform's marks among lifted that a carries
// (appv1alpha1.AnnotationResumeLifts). They stay, as its owner's does, until
// the resume deploy's settle lifts them once it is live (w5/m773, w37/m977),
// so a deploy that fails or is canceled leaves a crash loop's or a billing
// cause's hold in place.
func markResumeLifts(a *appv1alpha1.App, lifted []string) {
	held := slices.DeleteFunc(slices.Clone(lifted), func(key string) bool {
		return key == core.AnnotUserSuspended || a.Annotations[key] == ""
	})
	if len(held) == 0 {
		delete(a.Annotations, appv1alpha1.AnnotationResumeLifts)
		return
	}
	a.Annotations[appv1alpha1.AnnotationResumeLifts] = strings.Join(held, ",")
}

// resumeOutcome is how a Resume was written.
type resumeOutcome int

const (
	// resumedNow: the suspension lifted in this write.
	resumedNow resumeOutcome = iota
	// resumeOpened: a deploy opened, and the suspension lifts once it is live.
	resumeOpened
	// resumePending: a deploy of an earlier Resume is in flight; nothing was
	// written.
	resumePending
)

// resumesThroughDeploy reports whether a Resume of a opens a deploy (resume).
func (s *Service) resumesThroughDeploy(a *appv1alpha1.App) bool {
	return s.ResumeDeploy != nil && s.Store != nil && managedAppID(a) != "" && !core.FreeWebService(a.Spec.Type, a.Spec.Tier)
}

// resume writes a's resume, lifting the marks lifted, once none of its holds
// remains. Most services come back through the deploy ResumeDeploy opens,
// returned as LatestDeployID, as on Render (w5/m773); its owner's mark stays
// until that deploy settles. A Free web service resumes without one, as
// Render's "A service on the free plan resumes without a new deploy": its
// plan is the one it reports (spec.tier), so one with a paid plan saved comes
// back through the deploy that applies it. So does a service ResumeDeploy
// opens none for (the store is off, or its repository has no commits): the
// plain write every other intent verb makes.
func (s *Service) resume(ctx context.Context, name string, a *appv1alpha1.App, lifted []string) (AppView, resumeOutcome, error) {
	if s.resumesThroughDeploy(a) {
		if err := core.NotFoundIfDeleting(a); err != nil {
			return AppView{}, resumedNow, err
		}
		deployID, opened, err := s.ResumeDeploy(ctx, name, a, func(a *appv1alpha1.App) {
			markResumeLifts(a, lifted)
		})
		if err != nil {
			return AppView{}, resumedNow, err
		}
		if deployID != "" {
			view := s.view(a)
			view.LatestDeployID = deployID
			if !opened {
				return view, resumePending, nil
			}
			return view, resumeOpened, nil
		}
	}
	view, err := s.writeThroughStoreFetched(ctx, a,
		func(ctx context.Context, id string) error { return s.Store.SetAppSuspended(ctx, id, false) },
		func(a *appv1alpha1.App) {
			a.LiftSuspension(lifted...)
			a.EndResume()
		})
	return view, resumedNow, err
}

// writeThroughStoreFetched is the shared shape of every intent-field verb
// with a row as the single writer of truth (suspend/resume, plan, …): for
// store-managed Apps the row is updated first — the projection loop owns the
// field and would revert a bare CR patch on the next resync — then the CR
// patch after it makes the change converge immediately; if the row write
// fails, the CR is left untouched (the row is already wrong, so retrying is
// safe). Unmanaged (bare-CR) Apps skip the row entirely and go straight to
// the CR patch. SetDisplayName reuses it for the opposite ownership — its row
// is a read projection, not intent — because the ordering matters there too: a
// half-applied rename is exactly the drift it closes. Every caller
// (setSuspended, SetPlan, Scale, SetIdleTTL, …)
// authorizes+fetches its own App first via AuthorizeApp (against the App's
// own workspace, w6/m17) — some validate the request or run a guard (e.g.
// setSuspended's requireUnprotected) against it before reaching here — then
// hands the already-fetched App to this shared write, so it's never
// authorized or fetched twice.
func (s *Service) writeThroughStoreFetched(
	ctx context.Context, a *appv1alpha1.App,
	writeRow func(ctx context.Context, id string) error,
	mutate func(*appv1alpha1.App),
) (AppView, error) {
	if err := core.NotFoundIfDeleting(a); err != nil {
		return AppView{}, err
	}
	if s.Store != nil {
		if id := managedAppID(a); id != "" {
			if err := writeRow(ctx, id); err != nil {
				// A refusal the row write already phrased for the caller (a
				// coded 4xx) passes through unprefixed.
				var coded *core.CodedError
				if errors.As(err, &coded) {
					return AppView{}, err
				}
				return AppView{}, fmt.Errorf("update source of truth: %w", err)
			}
		}
	}
	return s.patchFetched(ctx, a, mutate)
}

// patchFetched applies mutate to an already-fetched App and merge-patches —
// only spec fields change; the operator reconciles the rest. The single write
// path every lifecycle verb ultimately shares.
//
// It is also the deploy-history gate (w6/m51). A mutation that moves the
// operator's release identity (start/build command, root dir, Dockerfile path,
// pre-deploy command, health check path, plan, disks, shutdown delay) is a
// release: by default it is saved and deployed at once, as a dashboard
// Settings save is, and gets its own settings_change deploy row. Under
// rollout.WithSaveOnly — the REST PATCH /v1/services/{id} and MCP
// update_service rows, Render's Update Service contract (w8/m135) — the same
// mutation is saved and held for the next deploy instead: no row, no roll,
// and the operator keeps serving the release it runs while undeployedChanges
// reads true. A purely operational mutation (scale, autoDeploy, custom
// domains, notification policy) changes nothing the operator rebuilds for and
// mints no row either way. Update Source is held the same way through its own
// path (SetSourceAndRegistryCredential).
//
// It writes under an optimistic lock (PatchLocked), so mutate runs again on
// the live App when the write loses a race, and must decide from the App it is
// given: a save that waited for the deploy ahead always loses one, and then
// chooses its build from what that deploy left (w4/880).
func (s *Service) patchFetched(ctx context.Context, a *appv1alpha1.App, mutate func(*appv1alpha1.App)) (AppView, error) {
	view, _, err := s.patchFetchedLocked(ctx, a, func(a *appv1alpha1.App) error {
		mutate(a)
		return nil
	})
	return view, err
}

// recordedPatch is patchFetched plus the deferred audit row its caller owes
// (w4/m122). These verbs authorize under WithDeferredAllowedWriteAudit — a
// denial still records, an allowed write records nothing yet — so the row is
// written here, only once the patch has actually landed. A verb that refuses
// after authorization (the wrong service type, a value out of range, a repo
// requirement on an image-backed service) never reaches this function, and so
// no longer tells the Activity feed it succeeded.
func (s *Service) recordedPatch(ctx context.Context, verb string, a *appv1alpha1.App, mutate func(*appv1alpha1.App)) (AppView, error) {
	view, err := s.patchFetched(ctx, a, mutate)
	if err != nil {
		return AppView{}, err
	}
	s.RecordAppConfigChanged(ctx, a, verb)
	return view, nil
}

// errPatchNoOp lets a patchFetchedLocked mutate callback signal that the fresh
// CR already matches the desired state: PatchLocked stops without sending a
// patch, advancing updatedAt, or emitting an allowed-write audit row.
var errPatchNoOp = errors.New("patch no-op")

// patchFetchedLocked is patchFetched for a mutate that can refuse: it runs
// again against the latest CR on each 409 Conflict retry. Returning
// errPatchNoOp stops without patching, touching updatedAt, or marking the call
// as changed.
//
// The view answers for the deploy the patch opened, as Render's settings
// mutations return theirs: LatestDeployID names it, and the undeployed-changes
// fields say that it applies the save (w7/m1098). A patch that opened none (a
// held or operational change, a suspended service) names none.
func (s *Service) patchFetchedLocked(ctx context.Context, a *appv1alpha1.App, mutate func(*appv1alpha1.App) error) (AppView, bool, error) {
	ctx, openedDeploy := rollout.WithOpenedDeploy(ctx)
	err := s.rollouts().PatchLocked(ctx, s.Client, a, store.TriggerSettingsChange, func(a *appv1alpha1.App) error {
		// A service being deleted answers every write the way reads do (w8/023):
		// 404, before a deploy row or CR patch lands on it.
		if err := core.NotFoundIfDeleting(a); err != nil {
			return err
		}
		var err error
		s.applyChange(a, func(a *appv1alpha1.App) { err = mutate(a) })
		return err
	})
	if errors.Is(err, errPatchNoOp) {
		return s.view(a), false, nil
	}
	if mapped, ok := core.InvalidFieldsError(err); ok {
		return AppView{}, false, mapped
	}
	if apierrors.IsNotFound(err) {
		return AppView{}, false, core.NotFound("service")
	}
	if err != nil {
		return AppView{}, false, err
	}
	if d := openedDeploy(); d.ID != "" {
		return s.openedView(ctx, a, d), true, nil
	}
	return s.savedView(ctx, a), true, nil
}

// openedView is savedView for a write that opened deploy d.
func (s *Service) openedView(ctx context.Context, a *appv1alpha1.App, d store.Deploy) AppView {
	saved := a.DeepCopy()
	s.rollouts().SettleOpenedChange(ctx, s.Client, saved)
	v := s.view(saved)
	v.LatestDeployID, v.latestDeployWaits = d.ID, d.Status == store.DeployQueued
	return v
}

// recordedPatchLocked is recordedPatch for a mutate that can refuse. When it
// returns errPatchNoOp, no patch lands and no audit row is recorded.
func (s *Service) recordedPatchLocked(ctx context.Context, verb string, a *appv1alpha1.App, mutate func(*appv1alpha1.App) error) (AppView, error) {
	view, changed, err := s.patchFetchedLocked(ctx, a, mutate)
	if err != nil {
		return AppView{}, err
	}
	if changed {
		s.RecordAppConfigChanged(ctx, a, verb)
	}
	return view, nil
}

// patchUntracked applies a CR-only mutation without opening a generic deploy
// row or stamping a release generation. A source saved for the next deploy goes
// through patchHeldSource.
func (s *Service) patchUntracked(ctx context.Context, a *appv1alpha1.App, mutate func(*appv1alpha1.App)) (AppView, error) {
	return s.patchUntrackedWithLock(ctx, a, mutate, false)
}

func (s *Service) patchUntrackedWithLock(ctx context.Context, a *appv1alpha1.App, mutate func(*appv1alpha1.App), conditional bool) (AppView, error) {
	base := sourceMergePatch(a.DeepCopy(), conditional)
	s.applyChange(a, mutate)
	if err := s.PatchObject(ctx, a, base, false); err != nil {
		return AppView{}, err
	}
	return s.view(a), nil
}

// applySpecChange sets on spec the fields that differ between read and changed,
// so a write judged on a copy of the service keeps every other field as the App
// it lands on has it.
func applySpecChange(spec, read, changed *appv1alpha1.AppSpec) {
	to, from, next := reflect.ValueOf(spec).Elem(), reflect.ValueOf(read).Elem(), reflect.ValueOf(changed.DeepCopy()).Elem()
	for i := range next.NumField() {
		if !apiequality.Semantic.DeepEqual(from.Field(i).Interface(), next.Field(i).Interface()) {
			to.Field(i).Set(next.Field(i))
		}
	}
}

// applyChange makes mutate's change to a: a commit waiting for the checks of a
// source the change leaves waits no longer, and updatedAt moves. A save that
// repeats what a stores leaves updatedAt alone, as on Render (w34-routine/592);
// its caller may still write it through, to repair a row that drifted.
func (s *Service) applyChange(a *appv1alpha1.App, mutate func(*appv1alpha1.App)) {
	before := a.DeepCopy()
	mutate(a)
	if a.Spec.Repo != before.Spec.Repo || a.Spec.Branch != before.Spec.Branch {
		clearCheckedPending(a)
	}
	if !apiequality.Semantic.DeepEqual(before, a) {
		resourcemeta.Touch(a, s.Now())
	}
}

// patchHeldSource is the App write of a source saved for the next deploy, made
// once markSourcePending and the source row are in. It decides the hold again
// on the live App (rollout.PatchHeld): a deploy that landed since the save read
// the App has taken the generation the first marker names, and would run the
// saved source (w36/018).
func (s *Service) patchHeldSource(ctx context.Context, a *appv1alpha1.App, mutate func(*appv1alpha1.App)) (AppView, error) {
	err := rollout.PatchHeld(ctx, s.Client, a, func(a *appv1alpha1.App) { s.applyChange(a, mutate) })
	if mapped, ok := core.InvalidFieldsError(err); ok {
		return AppView{}, mapped
	}
	if err != nil {
		return AppView{}, err
	}
	return s.savedView(ctx, a), nil
}

// savedView is view for an App this service just wrote. A change the write held
// for the next deploy reads as undeployed at once, and as applying while the
// deploy waiting for the one in progress carries it (markWaitingChanges), as
// the next read has it: the operator's own word comes a moment later
// (rollout.Tracker.SettleSavedChange). A patch of several settings writes to a
// stage, and answers once that is published (publishServicePatch).
func (s *Service) savedView(ctx context.Context, a *appv1alpha1.App) AppView {
	if _, staged := s.Client.(*rollout.Stage); staged {
		return s.view(a)
	}
	saved := a.DeepCopy()
	s.rollouts().SettleSavedChange(ctx, s.Client, saved)
	views := []AppView{s.view(saved)}
	if err := s.markWaitingChanges(ctx, views); err != nil {
		log.Printf("apps: read the deploy waiting on %s: %v", a.Name, err)
	}
	return views[0]
}

// rollouts adapts the service's own store slice to the deploy-row recorder.
// Deriving it from Store rather than wiring a separate field is what keeps a
// second composition root (cmd/ssh-gateway, the workspace purger) from silently
// building an untracked Service. A nil Store (CR-only mode) yields a tracker
// that records nothing. A rolling write mints the clone credential the way a
// deploy trigger does (w32/047), and is refused under billing enforcement
// (ADR040 §7, w22/m1211): a settings save has no field to say a change waits.
func (s *Service) rollouts() *rollout.Tracker {
	if s.Store == nil {
		return nil
	}
	return &rollout.Tracker{Store: s.Store, CloneSecrets: s.ReconcilerCloneSecreter(), KeyCreators: s.KeyCreators,
		RequireBillingMutation: s.RequireBillingMutation}
}

// routesFromViews / headersFromViews convert surface input (neutral views) into
// the CR spec types, trimming whitespace.
func routesFromViews(views []StaticRouteView) []appv1alpha1.StaticRoute {
	if len(views) == 0 {
		return nil
	}
	out := make([]appv1alpha1.StaticRoute, len(views))
	for i, v := range views {
		out[i] = appv1alpha1.StaticRoute{
			Type:        strings.TrimSpace(v.Type),
			Source:      strings.TrimSpace(v.Source),
			Destination: strings.TrimSpace(v.Destination),
		}
	}
	return out
}

func headersFromViews(views []StaticHeaderView) []appv1alpha1.StaticHeader {
	if len(views) == 0 {
		return nil
	}
	out := make([]appv1alpha1.StaticHeader, len(views))
	for i, v := range views {
		out[i] = appv1alpha1.StaticHeader{
			Path:  strings.TrimSpace(v.Path),
			Name:  strings.TrimSpace(v.Name),
			Value: v.Value,
		}
	}
	return out
}

// Static edge-rule budgets (codex-security round 12, finding 3): the shared
// static server linearly scans a site's routes on every unauthenticated request
// and applies every matching header rule, so the durable per-site rule state
// must stay bounded before it reaches that path. The CRD schema carries the
// same numbers (MaxItems/MaxLength in lego/types/v1alpha1/app_types.go); this
// is the surface-side rejection so an over-budget config is a clean 400 across
// REST/GraphQL/MCP before any CR write.
const (
	maxStaticRoutes         = 100
	maxStaticHeaders        = 100
	maxStaticPathLen        = 2048
	maxStaticHeaderNameLen  = 256
	maxStaticHeaderValueLen = 4096
)

func isHTTPURLPrefix(dest string) bool {
	lower := strings.ToLower(dest)
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
}

// validateExternalRedirect accepts an absolute http(s) redirect destination
// whose host is literal: a valid DNS hostname or canonical IP literal
// (optionally with a numeric port), no userinfo, no wildcard or :splat before
// the path. Captures expand only in the path, so they can never change the
// host the Location names.
func validateExternalRedirect(i int, dest string) error {
	bad := func(why string) error {
		return fmt.Errorf("%w: routes[%d].destination %s", core.ErrBadRequest, i, why)
	}
	if len(dest) > maxStaticPathLen {
		return bad(fmt.Sprintf("must not exceed %d bytes", maxStaticPathLen))
	}
	if strings.ContainsAny(dest, "\\") || hasControlChar(dest) {
		return bad("must be a valid URL without backslashes or control characters")
	}
	parsed, err := url.Parse(dest)
	if err != nil {
		return bad("must be a valid URL")
	}
	if _, err := url.QueryUnescape(parsed.RawQuery); err != nil {
		return bad("must be a valid URL")
	}
	if !netutil.ValidLiteralURLHost(parsed) {
		return bad("must name a literal host (no wildcard, placeholder or credentials) in an http(s) URL")
	}
	if !core.ValidOptionalPort(parsed.Port()) {
		return bad("must use a valid port (1-65535)")
	}
	if parsed.Path != "" && (!strings.HasPrefix(parsed.Path, "/") || isNetworkPathReference(parsed.Path)) {
		return bad("must be a valid URL")
	}
	return nil
}

// validatePublicRewriteHost refuses a rewrite destination whose literal host
// can never be a public one: an IP in a non-public range, or a name that is a
// single label or ends in a local, internal or cluster suffix. DNS names that
// merely resolve to a non-public address are caught at fetch time.
func validatePublicRewriteHost(i int, dest string) error {
	parsed, err := url.Parse(dest)
	if err != nil {
		return fmt.Errorf("%w: routes[%d].destination must be a valid URL", core.ErrBadRequest, i)
	}
	if netutil.UnsafeOriginHost(parsed.Hostname()) {
		return fmt.Errorf("%w: routes[%d].destination must be a publicly accessible URL, not a private, loopback, link-local or cluster-internal address", core.ErrBadRequest, i)
	}
	return nil
}

func validateRoutePlaceholders(i int, source, dest string) error {
	declared := map[string]bool{}
	for _, seg := range strings.Split(source, "/") {
		name, ok := routepattern.PlaceholderName(seg)
		if !ok {
			continue
		}
		if declared[name] {
			return fmt.Errorf("%w: routes[%d].source repeats :%s", core.ErrBadRequest, i, name)
		}
		declared[name] = true
	}
	path := dest
	if parsed, err := url.Parse(dest); err == nil && parsed.Path != "" {
		path = parsed.Path
	} else if idx := strings.IndexAny(path, "?#"); idx >= 0 {
		path = path[:idx]
	}
	for j := 0; j < len(path); {
		if path[j] != ':' {
			j++
			continue
		}
		k := j + 1
		for k < len(path) && (path[k] == '_' || path[k] >= 'a' && path[k] <= 'z' || path[k] >= 'A' && path[k] <= 'Z' || path[k] >= '0' && path[k] <= '9') {
			k++
		}
		name := path[j+1 : k]
		if _, ok := routepattern.PlaceholderName(":" + name); ok && name != "splat" && !declared[name] {
			return fmt.Errorf("%w: routes[%d].destination references :%s, which the rule's source does not declare", core.ErrBadRequest, i, name)
		}
		if k == j {
			j++
		} else {
			j = k
		}
	}
	return nil
}

// routeTypes are Render's two route types.
var routeTypes = []string{"redirect", "rewrite"}

// validateRoutes rejects a malformed redirect/rewrite list: each rule needs a
// known type, a rooted source, and a destination that is a path or an http(s)
// URL (Render's contract), and the whole list stays inside the edge-rule
// budgets above.
func validateRoutes(routes []StaticRouteView) error {
	if len(routes) > maxStaticRoutes {
		return fmt.Errorf("%w: routes must not exceed %d items", core.ErrBadRequest, maxStaticRoutes)
	}
	for i, r := range routes {
		t := strings.TrimSpace(r.Type)
		if !slices.Contains(routeTypes, t) {
			return fmt.Errorf("%w: routes[%d].type must be redirect or rewrite", core.ErrBadRequest, i)
		}
		source := strings.TrimSpace(r.Source)
		if !strings.HasPrefix(source, "/") {
			return fmt.Errorf("%w: routes[%d].source must be a path starting with /", core.ErrBadRequest, i)
		}
		if hasControlChar(r.Source) {
			return fmt.Errorf("%w: routes[%d].source must not contain control characters", core.ErrBadRequest, i)
		}
		if len(source) > maxStaticPathLen {
			return fmt.Errorf("%w: routes[%d].source must not exceed %d bytes", core.ErrBadRequest, i, maxStaticPathLen)
		}
		dest := strings.TrimSpace(r.Destination)
		if dest == "" {
			return fmt.Errorf("%w: routes[%d].destination is required", core.ErrBadRequest, i)
		}
		// A destination that is neither rooted nor http(s) is kept as written:
		// Render's own redwoodjs template deploys the placeholder
		// "replace_with_api_url/*" (w33/007). It must still be an RFC 3986
		// relative reference, so another scheme (javascript:, ftp:) stays
		// refused. The static server serves only a rooted destination: a
		// request such a rule matches answers 400 (ADR029).
		if !isHTTPURLPrefix(dest) && firstSegmentHasColon(dest) {
			return fmt.Errorf("%w: routes[%d].destination must be a path or an http(s) URL", core.ErrBadRequest, i)
		}
		if err := validateRoutePlaceholders(i, source, dest); err != nil {
			return err
		}
		// Render lets a redirect leave the site (a CDN, a moved domain, w8/162),
		// and a rewrite serve a full, publicly accessible URL's content at the
		// original path (w8/184). A rewrite's host must also be public: the
		// static server fetches it, so a literal private, loopback, link-local
		// or cluster-internal host is refused here and every resolved address
		// again at fetch time (staticserver/proxy.go).
		if isHTTPURLPrefix(dest) {
			if hasControlChar(r.Destination) {
				return fmt.Errorf("%w: routes[%d].destination must be a valid URL without backslashes or control characters", core.ErrBadRequest, i)
			}
			if err := validateExternalRedirect(i, dest); err != nil {
				return err
			}
			if t == "rewrite" {
				if err := validatePublicRewriteHost(i, dest); err != nil {
					return err
				}
			}
			continue
		}
		if len(dest) > maxStaticPathLen {
			return fmt.Errorf("%w: routes[%d].destination must not exceed %d bytes", core.ErrBadRequest, i, maxStaticPathLen)
		}
		if hasControlChar(r.Destination) {
			return fmt.Errorf("%w: routes[%d].destination must be a valid local URL", core.ErrBadRequest, i)
		}
		// round-5 finding 11: a leading "/" is not enough. "//host" (protocol-
		// relative) and "/\host" (browsers normalize backslash to slash) are
		// network-path references the static server's http.Redirect turns into an
		// off-site open redirect. Require a genuine local path.
		parsed, parseErr := url.Parse(dest)
		if parseErr != nil {
			return fmt.Errorf("%w: routes[%d].destination must be a valid local URL", core.ErrBadRequest, i)
		}
		// Parse validates path/fragment escapes but leaves RawQuery untouched.
		if _, err := url.QueryUnescape(parsed.RawQuery); err != nil {
			return fmt.Errorf("%w: routes[%d].destination must be a valid local URL", core.ErrBadRequest, i)
		}
		if parsed.Host != "" || parsed.Scheme != "" || isNetworkPathReference(dest) || isNetworkPathReference(parsed.Path) {
			return fmt.Errorf("%w: routes[%d].destination must be a local path, not a network-path reference", core.ErrBadRequest, i)
		}
	}
	return nil
}

// firstSegmentHasColon reports whether a destination's first path segment,
// before any query or fragment, holds a colon. RFC 3986 reads that as a
// scheme, so such a destination is not a relative reference. A rooted
// destination's first segment is empty.
func firstSegmentHasColon(dest string) bool {
	if i := strings.IndexAny(dest, "?#"); i >= 0 {
		dest = dest[:i]
	}
	first, _, _ := strings.Cut(dest, "/")
	return strings.Contains(first, ":")
}

// isNetworkPathReference reports whether a "/"-rooted redirect destination would
// actually send a browser off-site: a protocol-relative "//host" (or its "/\host"
// backslash variant), or any embedded backslash/CR/LF/NUL that a downstream
// parser could renormalize into one.
func isNetworkPathReference(p string) bool {
	if strings.HasPrefix(p, "//") || strings.HasPrefix(p, `/\`) {
		return true
	}
	return strings.ContainsRune(p, '\\') || hasControlChar(p)
}

// validateHeaders rejects a malformed custom-header list: each rule needs a
// rooted path pattern and a well-formed header name + value. Name/value are
// token/CRLF-validated so a rule cannot inject a second header or split the
// response once the static server emits it via h.Set (round-5 finding 11), and
// the whole list stays inside the edge-rule budgets above.
// SECURITY (finding-5): on a shared registrable suffix (e.g. onbex.co, which
// is not a private PSL suffix) a tenant Set-Cookie with Domain=onbex.co is
// sent to every sibling tenant. Reject such cross-tenant cookie injection
// while the hosting suffix remains unlisted; host-only cookies remain allowed.
func validateHeaders(headers []StaticHeaderView) error {
	if len(headers) > maxStaticHeaders {
		return fmt.Errorf("%w: headers must not exceed %d items", core.ErrBadRequest, maxStaticHeaders)
	}
	for i, h := range headers {
		path := strings.TrimSpace(h.Path)
		if !strings.HasPrefix(path, "/") {
			return fmt.Errorf("%w: headers[%d].path must be a path starting with /", core.ErrBadRequest, i)
		}
		if hasControlChar(h.Path) {
			return fmt.Errorf("%w: headers[%d].path must not contain control characters", core.ErrBadRequest, i)
		}
		if len(path) > maxStaticPathLen {
			return fmt.Errorf("%w: headers[%d].path must not exceed %d bytes", core.ErrBadRequest, i, maxStaticPathLen)
		}
		if name := strings.TrimSpace(h.Name); name == "" {
			return fmt.Errorf("%w: headers[%d].name is required", core.ErrBadRequest, i)
		} else if len(name) > maxStaticHeaderNameLen {
			return fmt.Errorf("%w: headers[%d].name must not exceed %d characters", core.ErrBadRequest, i, maxStaticHeaderNameLen)
		}
		if !httpguts.ValidHeaderFieldName(h.Name) {
			return fmt.Errorf("%w: headers[%d].name %q is not a valid HTTP header name", core.ErrBadRequest, i, h.Name)
		}
		if appv1alpha1.ReservedStaticHeader(h.Name) {
			return fmt.Errorf("%w: headers[%d].name %q is set by the server and cannot be overridden (it frames the response body or the connection)", core.ErrBadRequest, i, h.Name)
		}
		if len(h.Value) > maxStaticHeaderValueLen {
			return fmt.Errorf("%w: headers[%d].value must not exceed %d bytes", core.ErrBadRequest, i, maxStaticHeaderValueLen)
		}
		if !httpguts.ValidHeaderFieldValue(h.Value) {
			return fmt.Errorf("%w: headers[%d].value contains an invalid character", core.ErrBadRequest, i)
		}
		if appv1alpha1.CrossTenantSetCookie(h.Name, h.Value) {
			return fmt.Errorf("%w: headers[%d].value Set-Cookie with Domain attribute is not allowed on shared hosting (cross-tenant cookie injection)", core.ErrBadRequest, i)
		}
	}
	return nil
}

// validatePublishPath rejects an empty or control-character publishPath. The
// value reaches the operator's extract/clone Job via env — never interpolated
// into a shell — so it cannot inject a command; control bytes are rejected as
// obvious garbage. Absolute paths are intentionally ALLOWED: an image-backed
// static_site serves a known in-image directory (e.g. /usr/share/nginx/html),
// and the repo-backed checkout-escape guard already lives in the operator
// (publish.srcDir). The real authorization control for this verb is can_create
// (round-5 finding 11), enforced by the caller.
func validatePublishPath(publishPath string) error {
	pp := strings.TrimSpace(publishPath)
	if pp == "" {
		return fmt.Errorf("%w: publishPath must not be empty", core.ErrBadRequest)
	}
	if strings.ContainsAny(pp, "\r\n\x00") {
		return fmt.Errorf("%w: publishPath must not contain control characters", core.ErrBadRequest)
	}
	return nil
}

// requireRepoBacked refuses a build-settings verb on a service with no repo.
// rule names the setting and what it applies to — the sibling of
// requireStaticSite.
func requireRepoBacked(a *appv1alpha1.App, name, rule string) error {
	if a.Spec.Repo == "" {
		return errNoRepoToBuild(name, rule)
	}
	return nil
}

func errNoRepoToBuild(name, rule string) error {
	return fmt.Errorf("%w: %s; service %q has no repo to build", core.ErrBadRequest, rule, name)
}

// errOtherServiceType refuses a setting on a service of a type it does not
// apply to. rule comes first and names the setting, so a call that sent several
// can tell which one was wrong (w34-routine/599).
func errOtherServiceType(a *appv1alpha1.App, name, rule string) error {
	return fmt.Errorf("%w: %s; service %q is a %s", core.ErrBadRequest, rule, name, effectiveType(a.Spec.Type))
}

// requireStaticSite returns ErrBadRequest unless a is a static_site — the edge
// writes (routes/headers/publishPath) apply only to that type. The route and
// header lists answer every service (w22/075). rule is errOtherServiceType's.
func requireStaticSite(a *appv1alpha1.App, name, rule string) error {
	if a.Spec.Type != appv1alpha1.TypeStaticSite {
		return errOtherServiceType(a, name, rule)
	}
	return nil
}

// ListRoutes returns a service's ordered redirect/rewrite rules (Render's
// GET /v1/services/{id}/routes) and its public id. Each rule's id derives from
// that id, so it is the same whatever name addressed the service (w8/380).
// Render documents the list for any service, with no 400 (w22/075); rules
// apply only to a static_site, so any other service lists none.
func (s *Service) ListRoutes(ctx context.Context, name string) (serviceID string, routes []StaticRouteView, err error) {
	a, err := s.AuthorizeApp(ctx, core.RelCanView, name)
	if err != nil {
		return "", nil, err
	}
	if a.Spec.Type != appv1alpha1.TypeStaticSite {
		return publicID(a), nil, nil
	}
	return publicID(a), staticRouteViews(a.Spec.Routes), nil
}

// SetRoutes replaces a static_site's redirect/rewrite rules (Render's bulk
// PUT /v1/services/{id}/routes). Routes live on the CR spec and the
// static-server reads them live, so the change takes effect on the next resolver
// refresh — no rebuild/republish. Direct CR patch (not projection-owned).
func (s *Service) SetRoutes(ctx context.Context, name string, routes []StaticRouteView) (AppView, error) {
	// round-5 finding 11: routes change what the public origin serves (redirects
	// can be off-site), so this is a content/security mutation — can_create
	// (developer), not the can_operate a lifecycle-only contributor holds.
	a, err := s.authorizeStaticSiteEdit(ctx, name, routesStaticOnly)
	if err != nil {
		return AppView{}, err
	}
	if err := validateRoutes(routes); err != nil {
		return AppView{}, err
	}
	next := routesFromViews(routes)
	if slices.Equal(a.Spec.Routes, next) {
		return s.view(a), nil
	}
	return s.recordedPatch(ctx, core.AuditVerbSetRoutes, a, func(a *appv1alpha1.App) {
		a.Spec.Routes = next
	})
}

// ListHeaders returns a service's custom response-header rules (Render's
// GET /v1/services/{id}/headers) and its public id, as ListRoutes: any service
// but a static_site lists none.
func (s *Service) ListHeaders(ctx context.Context, name string) (serviceID string, headers []StaticHeaderView, err error) {
	a, err := s.AuthorizeApp(ctx, core.RelCanView, name)
	if err != nil {
		return "", nil, err
	}
	if a.Spec.Type != appv1alpha1.TypeStaticSite {
		return publicID(a), nil, nil
	}
	return publicID(a), staticHeaderViews(a.Spec.Headers), nil
}

// SetHeaders replaces a static_site's custom response-header rules (Render's bulk
// PUT /v1/services/{id}/headers). Same live-read semantics as SetRoutes.
func (s *Service) SetHeaders(ctx context.Context, name string, headers []StaticHeaderView) (AppView, error) {
	// round-5 finding 11: response headers are a security control (CSP, HSTS,
	// framing) the public server emits, so require can_create (developer), not
	// the can_operate a lifecycle-only contributor holds.
	a, err := s.authorizeStaticSiteEdit(ctx, name, headersStaticOnly)
	if err != nil {
		return AppView{}, err
	}
	if err := validateHeaders(headers); err != nil {
		return AppView{}, err
	}
	next := headersFromViews(headers)
	if slices.Equal(a.Spec.Headers, next) {
		return s.view(a), nil
	}
	return s.recordedPatch(ctx, core.AuditVerbSetHeaders, a, func(a *appv1alpha1.App) {
		a.Spec.Headers = next
	})
}

// SetPublishPath changes the built output directory a static_site serves
// (spec.publishPath) and bumps spec.restartedAt so the release identity changes
// and the publish plane runs again.
// Rejected for a non-static_site or an empty path.
func (s *Service) SetPublishPath(ctx context.Context, name, publishPath string) (AppView, error) {
	// round-5 finding 11: the served output directory is content, not lifecycle —
	// require can_create (developer), not the can_operate a contributor holds.
	a, err := s.AuthorizeApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, name)
	if err != nil {
		return AppView{}, err
	}
	if err := checkPublishPath(a, name, publishPath); err != nil {
		return AppView{}, err
	}
	publishPath = strings.TrimSpace(publishPath)
	// The path the site already publishes changes nothing, so it writes and
	// deploys nothing (w34-routine/133).
	if publishPath == a.Spec.PublishPath {
		return s.view(a), nil
	}
	return s.recordedPatch(ctx, core.AuditVerbSetPublishPath, a, func(a *appv1alpha1.App) {
		a.Spec.PublishPath = publishPath
		a.Spec.RestartedAt = s.Now().UTC().Format(time.RFC3339)
	})
}

// AutoscalingView is the neutral projection of a service's autoscaling config —
// Render's Scaling tab shape (minInstances/maxInstances/targetCPUPercent/
// targetMemoryPercent) mapped from spec.autoscaling.
type AutoscalingView struct {
	Enabled             bool   `json:"enabled"`
	MinInstances        int32  `json:"minInstances"`
	MaxInstances        int32  `json:"maxInstances"`
	TargetCPUPercent    *int32 `json:"targetCPUPercent,omitempty"`
	TargetMemoryPercent *int32 `json:"targetMemoryPercent,omitempty"`
	// DisabledCPUPercent and DisabledMemoryPercent are the percentages kept
	// for a criterion that is turned off (spec.autoscaling's, w9/111): Render
	// reads them back in criteria.{cpu,memory}.percentage. They never scale.
	DisabledCPUPercent    *int32 `json:"disabledCPUPercent,omitempty"`
	DisabledMemoryPercent *int32 `json:"disabledMemoryPercent,omitempty"`
	// MetricsUnavailable reports autoscaling that is on but paused: the
	// operator cannot read the service's utilization, so it holds the
	// instance count (the App's AutoscalingMetricsAvailable=False condition,
	// w4/m364). A bex extension; Render documents no such state.
	MetricsUnavailable bool `json:"metricsUnavailable,omitempty"`
}

// SetAutoscalingRequest is the input for SetAutoscaling — Render's PUT
// /v1/services/{id}/autoscaling request body projected onto spec.autoscaling.
type SetAutoscalingRequest struct {
	MinInstances        int32  `json:"minInstances"`
	MaxInstances        int32  `json:"maxInstances"`
	TargetCPUPercent    *int32 `json:"targetCPUPercent,omitempty"`
	TargetMemoryPercent *int32 `json:"targetMemoryPercent,omitempty"`
	// DisabledCPUPercent and DisabledMemoryPercent are the percentages given
	// to a criterion turned off, Render's {enabled: false, percentage: N}
	// (w9/111). REST, GraphQL and MCP can set them. Zero clears a saved
	// percentage, and an omitted field keeps the previously saved one.
	DisabledCPUPercent    *int32 `json:"disabledCPUPercent,omitempty"`
	DisabledMemoryPercent *int32 `json:"disabledMemoryPercent,omitempty"`
	// fields are the names the call sent the settings under, for a refusal; zero
	// is this struct's own, as GraphQL, MCP and a Blueprint spell them.
	fields autoscalingFields
}

// autoscalingFields names an autoscaling request's settings as one surface
// spells them. A criterion's target and kept percentage are one field on REST.
type autoscalingFields struct {
	min, max, cpu, memory, cpuOff, memoryOff string
}

// flatAutoscalingFields are SetAutoscalingRequest's own names.
var flatAutoscalingFields = autoscalingFields{
	min: "minInstances", max: "maxInstances",
	cpu: "targetCPUPercent", memory: "targetMemoryPercent",
	cpuOff: "disabledCPUPercent", memoryOff: "disabledMemoryPercent",
}

// renderAutoscalingFields are the names of Render's REST body, under at: ""
// for the body itself, or the path of the object that holds it.
func renderAutoscalingFields(at string) autoscalingFields {
	cpu, memory := at+"criteria.cpu.percentage", at+"criteria.memory.percentage"
	return autoscalingFields{min: at + "min", max: at + "max", cpu: cpu, memory: memory, cpuOff: cpu, memoryOff: memory}
}

// runningInstances projects the live running instance count for GraphQL
// Service.runningInstances (w10/m802). Non-instance service types return nil;
// deleting, suspended, hibernated, or never-served services return 0; live
// services prefer operator-stamped status.runningReplicas and fall back on
// pre-rollout CRs to the positive autoscale-replicas annotation (when
// autoscaling is enabled) or spec.replicas.
func runningInstances(a *appv1alpha1.App, svcType string) *int32 {
	if !appv1alpha1.TypeSupportsScaling(svcType) {
		return nil
	}
	if !a.DeletionTimestamp.IsZero() || a.Spec.Suspended ||
		a.Status.Phase == appv1alpha1.PhaseHibernated || a.Status.ActiveRevision == "" {
		return new(int32(0))
	}
	if a.Status.RunningReplicas != nil {
		n := *a.Status.RunningReplicas
		if n < 0 {
			n = 0
		}
		return new(n)
	}
	if a.Spec.Autoscaling != nil && a.Spec.Autoscaling.Enabled {
		if raw := a.Annotations[appv1alpha1.AnnotationAutoscaleReplicas]; raw != "" {
			if n, err := strconv.ParseInt(raw, 10, 32); err == nil && n > 0 {
				return new(int32(n))
			}
		}
	}
	return new(a.Spec.Replicas)
}

func refuseAutoscalingType(serviceType string) error {
	if serviceType == "" {
		serviceType = appv1alpha1.TypeWebService
	}
	return fmt.Errorf("%w: a %s cannot use autoscaling; autoscaling is supported on web services, private services and background workers",
		core.ErrBadRequest, serviceType)
}

const scaleTypeRefusal = "cannot be scaled"

func refuseScaleType(serviceType string) error {
	return fmt.Errorf("%w: a %s %s; manual scaling is supported on web services, private services and background workers",
		core.ErrBadRequest, effectiveType(serviceType), scaleTypeRefusal)
}

// autoscalingSpec validates a SetAutoscalingRequest and returns the
// corresponding AutoscalingSpec (Enabled:true). Shared by SetAutoscaling and
// specFromCreate (the Blueprint scaling: block path, w2/m49) so validation
// is identical regardless of entry point. tier is the App's spec.tier: the
// autoscaler drives replicas up to maxInstances, so an uncapped maxInstances
// would reintroduce the over-cap outcome by a different door (w6/m118 t003).
// serviceType is checked first so ineligible types never store a config the
// reconciler cannot honor (w4/m101).
func autoscalingSpec(req SetAutoscalingRequest, serviceType, tier string) (appv1alpha1.AutoscalingSpec, error) {
	if !appv1alpha1.TypeSupportsScaling(serviceType) {
		return appv1alpha1.AutoscalingSpec{}, refuseAutoscalingType(serviceType)
	}
	// Autoscaling is paid-only (Render offers none on free instance types,
	// and the dashboard says so): refuse on the plan before the range, so a
	// free service gets this reason at 1..1 as at 1..3 instead of passing
	// under the free plan's 1-instance cap (w4/365).
	if !core.PaidPlan(tier) {
		return appv1alpha1.AutoscalingSpec{}, fmt.Errorf("%w: autoscaling requires a paid compute plan", core.ErrBadRequest)
	}
	names := cmp.Or(req.fields, flatAutoscalingFields)
	// Render's instance range (w4/739): its Blueprint schema requires
	// minInstances ≥ 1 and its dashboard's slider runs 1–100. The operator
	// always runs at least one instance, so a stored minimum of 0 would read
	// back a floor that never runs.
	if req.MinInstances < 1 || req.MinInstances > store.MaxReplicas {
		return appv1alpha1.AutoscalingSpec{}, fmt.Errorf("%w: %s must be 1–%d", core.ErrBadRequest, names.min, store.MaxReplicas)
	}
	if req.MaxInstances < 1 || req.MaxInstances > store.MaxReplicas {
		return appv1alpha1.AutoscalingSpec{}, fmt.Errorf("%w: %s must be 1–%d", core.ErrBadRequest, names.max, store.MaxReplicas)
	}
	if req.MinInstances > req.MaxInstances {
		return appv1alpha1.AutoscalingSpec{}, fmt.Errorf("%w: %s must be ≤ %s", core.ErrBadRequest, names.min, names.max)
	}
	// The plan cap bounds the range the autoscaler may drive into: both ends,
	// since a minInstances above the cap is equally unrunnable.
	if err := checkInstanceCap(names.max, tier, req.MaxInstances); err != nil {
		return appv1alpha1.AutoscalingSpec{}, err
	}
	if err := checkInstanceCap(names.min, tier, req.MinInstances); err != nil {
		return appv1alpha1.AutoscalingSpec{}, err
	}
	if req.TargetCPUPercent != nil && (*req.TargetCPUPercent < 1 || *req.TargetCPUPercent > maxTargetPercent) {
		return appv1alpha1.AutoscalingSpec{}, fmt.Errorf("%w: %s must be 1–%d", core.ErrBadRequest, names.cpu, maxTargetPercent)
	}
	if req.TargetMemoryPercent != nil && (*req.TargetMemoryPercent < 1 || *req.TargetMemoryPercent > maxTargetPercent) {
		return appv1alpha1.AutoscalingSpec{}, fmt.Errorf("%w: %s must be 1–%d", core.ErrBadRequest, names.memory, maxTargetPercent)
	}
	if req.TargetCPUPercent == nil && req.TargetMemoryPercent == nil {
		return appv1alpha1.AutoscalingSpec{}, fmt.Errorf("%w: at least one of targetCPUPercent or targetMemoryPercent is required", core.ErrBadRequest)
	}
	cpuOff, err := disabledPercent(names.cpuOff, req.TargetCPUPercent, req.DisabledCPUPercent)
	if err != nil {
		return appv1alpha1.AutoscalingSpec{}, err
	}
	memoryOff, err := disabledPercent(names.memoryOff, req.TargetMemoryPercent, req.DisabledMemoryPercent)
	if err != nil {
		return appv1alpha1.AutoscalingSpec{}, err
	}
	return appv1alpha1.AutoscalingSpec{
		Enabled:               true,
		MinReplicas:           req.MinInstances,
		MaxReplicas:           req.MaxInstances,
		TargetCPUPercent:      req.TargetCPUPercent,
		TargetMemoryPercent:   req.TargetMemoryPercent,
		DisabledCPUPercent:    cpuOff,
		DisabledMemoryPercent: memoryOff,
	}, nil
}

// maxTargetPercent is the highest utilization a criterion may name: Render's
// Blueprint schema bounds targetCPUPercent and targetMemoryPercent at 90, and
// its dashboard's Target CPU and Target Memory sliders run 1–90 (w4/739).
const maxTargetPercent = 90

// disabledPercent is the percentage to keep for a criterion: none while the
// criterion is on (target set), and none for 0, which reads back the same.
// It is held to a target's ceiling, since Render's dashboard keeps the
// slider's 1–90 value when a criterion is turned off (w4/739). field is the
// name percent was sent under.
func disabledPercent(field string, target, percent *int32) (*int32, error) {
	if target != nil || percent == nil || *percent == 0 {
		return nil, nil
	}
	if *percent < 0 || *percent > maxTargetPercent {
		return nil, fmt.Errorf("%w: %s must be 0–%d", core.ErrBadRequest, field, maxTargetPercent)
	}
	return percent, nil
}

// keptPercent is the percentage a write keeps for a criterion: the one it
// names, or the previously saved one for a criterion left off without naming
// a percentage. Blueprint fields and older API clients can leave it unset.
func keptPercent(named, target, before *int32) *int32 {
	if named == nil && target == nil {
		return before
	}
	return named
}

// autoscalingView projects spec.autoscaling onto the neutral view. Nil
// spec.autoscaling => disabled with zero bounds (never configured); settings
// a disable kept read with enabled false (w4/597).
// Ineligible types always report disabled even if a stale enabled config was
// stored before the type gate existed (w4/m101) — echoing enabled:true made
// the accept-then-discard invisible.
func autoscalingView(a *appv1alpha1.App) AutoscalingView {
	if !appv1alpha1.TypeSupportsScaling(a.Spec.Type) {
		return AutoscalingView{}
	}
	as := a.Spec.Autoscaling
	if as == nil {
		return AutoscalingView{}
	}
	return AutoscalingView{
		Enabled:               as.Enabled,
		MinInstances:          as.MinReplicas,
		MaxInstances:          as.MaxReplicas,
		TargetCPUPercent:      as.TargetCPUPercent,
		TargetMemoryPercent:   as.TargetMemoryPercent,
		DisabledCPUPercent:    as.DisabledCPUPercent,
		DisabledMemoryPercent: as.DisabledMemoryPercent,
		MetricsUnavailable: as.Enabled && meta.IsStatusConditionFalse(a.Status.Conditions,
			appv1alpha1.ConditionAutoscalingMetricsAvailable),
	}
}

// GetAutoscaling returns the current autoscaling configuration for a service.
// Returns AutoscalingView{Enabled:false} when no autoscaling spec is set.
func (s *Service) GetAutoscaling(ctx context.Context, name string) (AutoscalingView, error) {
	a, err := s.AuthorizeApp(ctx, core.RelCanView, name)
	if err != nil {
		return AutoscalingView{}, err
	}
	return autoscalingView(a), nil
}

// SetAutoscaling enables autoscaling on a service (Render's PUT
// .../autoscaling). Validates min ≤ max and that at least one target is set.
// The autoscaling config is written directly to the CR spec (not row-first,
// like SetRootDir) — autoscaling is not a projection-owned field.
// authorizeSetAutoscaling is SetAutoscaling's authorization head: REST's
// autoscaling PUT adapter runs it before judging the Render body's criteria,
// so an unauthorized caller reads the authz refusal, never that 400.
// SetAutoscaling re-runs the head on its own path, so it changes nothing for
// an authorized caller. The verb is explicit so the denial audits as the
// SetAutoscaling call recorded.
func (s *Service) authorizeSetAutoscaling(ctx context.Context, name string) error {
	_, err := s.AuthorizeAppAs(core.WithDeferredAllowedWriteAudit(ctx), "apps.SetAutoscaling", core.RelCanCreate, name)
	return err
}

func (s *Service) SetAutoscaling(ctx context.Context, name string, req SetAutoscalingRequest) (AutoscalingView, error) {
	a, err := s.AuthorizeApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, name)
	if err != nil {
		return AutoscalingView{}, err
	}
	// ApplyServicePatch already holds the lock through its staged publish.
	if patchJudged(ctx) {
		return s.setAutoscaling(ctx, a, req)
	}
	var result AutoscalingView
	tenantID := a.Labels[core.LabelTenant]
	err = core.WithTenantAdvisoryLock(ctx, s.Workspace, tenantID, func(ctx context.Context) error {
		if err := core.RereadApp(ctx, s.Client, a); err != nil {
			return err
		}
		if a.Labels[core.LabelTenant] != tenantID {
			return core.ErrServiceReplaced
		}
		var err error
		result, err = s.setAutoscaling(ctx, a, req)
		return err
	})
	return result, err
}

func (s *Service) setAutoscaling(ctx context.Context, a *appv1alpha1.App, req SetAutoscalingRequest) (AutoscalingView, error) {
	if err := core.NotFoundIfDeleting(a); err != nil {
		return AutoscalingView{}, err
	}
	as, err := s.checkAutoscaling(ctx, a, req)
	if err != nil {
		return AutoscalingView{}, err
	}
	if current := a.Spec.Autoscaling; current != nil && reflect.DeepEqual(*current, as) {
		return autoscalingView(a), nil
	}
	from := a.Spec.Autoscaling.DeepCopy() // nil, running, or kept by a disable
	_, err = s.patchFetched(ctx, a, func(a *appv1alpha1.App) {
		a.Spec.Autoscaling = &as
	})
	if err != nil {
		return AutoscalingView{}, err
	}
	if autoscalingChanged(from, as) {
		s.RecordAutoscalingChanged(ctx, a, from, &as)
	}
	return autoscalingView(a), nil
}

// autoscalingChanged reports whether turning autoscaling on with settings to
// changes how the service scales from the settings before: a save that
// changes nothing records no event. A turned-off criterion's kept percentage
// scales nothing, so changing it alone is no change (w9/111). SetAutoscaling
// and a Blueprint `scaling:` (w9/092) share it.
func autoscalingChanged(from *appv1alpha1.AutoscalingSpec, to appv1alpha1.AutoscalingSpec) bool {
	if from == nil {
		return true
	}
	before := *from
	before.DisabledCPUPercent, before.DisabledMemoryPercent = to.DisabledCPUPercent, to.DisabledMemoryPercent
	return !reflect.DeepEqual(before, to)
}

// autoscalingOn reports whether settings as are running, not absent or kept
// by a disable: what DeleteAutoscaling, and a Blueprint that turns
// autoscaling off (w9/092), turn off.
func autoscalingOn(as *appv1alpha1.AutoscalingSpec) bool {
	return as != nil && as.Enabled
}

// DeleteAutoscaling disables autoscaling on a service (Render's DELETE
// .../autoscaling): the service reverts to its fixed spec.replicas count, and
// spec.autoscaling keeps its range and targets turned off, as Render keeps
// them for the next enable (w4/597). A type autoscaling never applies to has
// its stale settings cleared instead. Idempotent — already-disabled is a no-op.
func (s *Service) DeleteAutoscaling(ctx context.Context, name string) error {
	_, err := s.deleteAutoscaling(ctx, name, false)
	return err
}

// deleteAutoscaling returns the service as the disable left it.
func (s *Service) deleteAutoscaling(ctx context.Context, name string, requireEligible bool) (*appv1alpha1.App, error) {
	a, err := s.AuthorizeAppAs(core.WithDeferredAllowedWriteAudit(ctx), core.AuditVerbDeleteAutoscaling, core.RelCanCreate, name)
	if err != nil {
		return nil, err
	}
	if requireEligible && !appv1alpha1.TypeSupportsScaling(a.Spec.Type) {
		return nil, refuseAutoscalingType(a.Spec.Type)
	}
	saved, err := s.disableAutoscaling(ctx, a, !requireEligible)
	if mapped, ok := core.InvalidFieldsError(err); ok {
		return nil, mapped
	}
	return saved, err
}

// turnOffAutoscaling returns spec to manual scaling. Its settings stay,
// turned off, for the next enable, as Render keeps them (w4/597); a type
// autoscaling never applies to has its stale settings cleared. It assigns a
// copy, so a caller's earlier snapshot of spec still differs from the result.
func turnOffAutoscaling(spec *appv1alpha1.AppSpec) {
	if spec.Autoscaling == nil {
		return
	}
	if !appv1alpha1.TypeSupportsScaling(spec.Type) {
		spec.Autoscaling = nil
		return
	}
	kept := spec.Autoscaling.DeepCopy()
	kept.Enabled = false
	spec.Autoscaling = kept
}

// linkedEnvGroupIDs projects spec.envFromSecrets back to the group ids that
// produced it, preserving order — which IS the precedence order (see
// AppView.LinkedEnvGroupIDs). Each linked group contributes a "<evg-id>-env"
// Secret; the service's own "<name>-env" Secret is spec.envFromSecret, a
// different field, so it can never appear here.
//
// The suffix is stripped rather than matched against the group list because
// this projection must not depend on the env-group service being reachable: a
// service read stays correct when the group store is down, and the ids are
// exactly what the caller needs to join against a group list it already has.
func linkedEnvGroupIDs(a *appv1alpha1.App) []string {
	var out []string
	refs, _ := rollout.EffectiveGroupSecrets(a)
	for _, name := range refs {
		if gid, ok := strings.CutSuffix(name, "-env"); ok && gid != "" {
			out = append(out, gid)
		}
	}
	return out
}
