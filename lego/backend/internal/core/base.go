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

package core

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	pathvalidation "k8s.io/apimachinery/pkg/api/validation/path"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/selection"
	"k8s.io/apimachinery/pkg/util/validation"
	"sigs.k8s.io/controller-runtime/pkg/client"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/types/renderenv"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Pod label + container name the controller stamps on an App's pods. The
// labels alias the operator-visible canonicals in lego/types (v1alpha1), so
// the stamp and these selectors can never drift apart. The logs and metrics
// features both select on these, so they live in the shared kernel.
const (
	PodLabelApp      = appv1alpha1.LabelApp
	PodLabelRevision = appv1alpha1.LabelRevision
	AppContainer     = "app"
	// PodLabelPreDeploy + PreDeployContainer name the pre-deploy step's Job pod
	// (w1/m33, lego/operator/internal/predeploy) so the logs feature can read a
	// migration's output. Aliases the v1alpha1 canonical.
	PodLabelPreDeploy  = appv1alpha1.LabelPreDeploy
	PreDeployContainer = "predeploy"
	// PodLabelComponent marks a pod an App's execution step runs in (the
	// pre-deploy Job, a build or publish in the App's namespace), which also
	// carries PodLabelApp; the App's own instances never carry it
	// (execution.PodLabels in the operator). Aliases the v1alpha1 canonical.
	PodLabelComponent = appv1alpha1.LabelComponent
	// PodLabelCNPGCluster + CNPGPostgresContainer identify CNPG pods for a
	// managed Postgres. CNPG stamps every cluster pod with cnpg.io/cluster=<cr-name>;
	// the main postgres container is always named "postgres". The database logs
	// feature (w3/m28) uses the label for exact pod fallback and durable-log
	// instance discovery.
	PodLabelCNPGCluster   = "cnpg.io/cluster"
	CNPGPostgresContainer = "postgres"
	// PodLabelCNPGInstanceRole is the role CNPG keeps on each instance pod
	// and moves at every failover: CNPGPrimaryRole on the primary, which a
	// read replica's one instance also is (its replica cluster's designated
	// primary), and CNPGReplicaRole on an HA standby.
	PodLabelCNPGInstanceRole = "cnpg.io/instanceRole"
	CNPGPrimaryRole          = "primary"
	CNPGReplicaRole          = "replica"
	// PodLabelKeyValue + ValkeyContainer identify Valkey pods for a managed Key
	// Value store. The KeyValue reconciler stamps app.bex.co/keyvalue=<name> on
	// every StatefulSet pod template; the main Valkey server container is always
	// named "valkey". The keyvalue logs feature (w3/m30) uses these for exact
	// pod fallback and Loki instance discovery. The label aliases the canonical
	// key in lego/types (v1alpha1), which the operator stamps.
	PodLabelKeyValue = appv1alpha1.LabelKeyValue
	ValkeyContainer  = "valkey"
)

// PodLogSource fetches the raw (timestamped) log stream for one pod container.
// Defined in core (not the logs package) so the postgres feature can inject it
// without importing logs — the cross-feature import rule (w3/m28). Production
// wires it via logs.NewPodLogSource; nil => log verbs report ErrLogsUnavailable.
type PodLogSource func(ctx context.Context, namespace, pod, container string, tail int64) (io.ReadCloser, error)

// SplitPodLogLine splits the "<RFC3339Nano> <message>" prefix the kubelet
// stamps on every container line read with Timestamps: true, returning the
// stamp in UTC. ok is false for a line without one, which is the kubelet's own
// answer, such as its body once a container's log is gone (w5/m122).
func SplitPodLogLine(line string) (ts, msg string, ok bool) {
	i := strings.IndexByte(line, ' ')
	if i <= 0 {
		return "", line, false
	}
	t, err := time.Parse(time.RFC3339Nano, line[:i])
	if err != nil {
		return "", line, false
	}
	return t.UTC().Format(time.RFC3339Nano), line[i+1:], true
}

// Checker is the feature services' seam to the authorization service
// (docs/ADR012-auth.md): may `subject` act with `relation` on `object`? OpenFGA in
// production (internal/authz), a fake in tests. nil Base.Authz => every verb is
// allowed — the single-operator mode bex ran in before authorization existed.
type Checker interface {
	Check(ctx context.Context, subject, relation, object string) (bool, error)
}

// FreshChecker is an optional Checker capability: an authoritative decision that
// bypasses the positive-check cache. Every write relation uses it at the shared
// authorization seam, while AuthorizeFreshOn remains available for sensitive
// reads and for a second sink-adjacent assertion. This closes the recurring class
// where one mutation path forgot an ad-hoc fresh check and a recently revoked
// caller rode another replica's cached allow (round-10 finding 5).
// A checker that does not implement it (e.g. a test fake with no cache) is
// already authoritative, so AuthorizeFreshOn falls back to the cached path.
type FreshChecker interface {
	CheckFresh(ctx context.Context, subject, relation, object string) (bool, error)
}

type BillingMutationGate interface {
	CheckBillingMutationAllowed(context.Context, string) error
}

// PaymentGate is the local, provider-neutral paid-intent seam. Feature
// packages depend only on this core interface; internal/billing implements it
// over the webhook-stamped control-plane marker.
type PaymentGate interface {
	RequirePaymentMethod(context.Context, string) error
}

// The relations feature verbs require, matching deploy/gitops/authz/model.fga
// (Render's workspace roles). Each check targets the caller's workspace —
// workspace:tea-<id> when the control-plane store resolves the caller to a
// tenant (w1/m9), workspace:default otherwise (the platform bootstrap tenant,
// and the legacy single-tenant mode when the store is off).
//
// Adding a RelCan… constant also requires a follow-on audit_events CHECK
// migration (0089's relation list; do not rewrite 0089 after it has shipped).
// recordAudit swallows sink errors, so a CHECK miss silently drops the row —
// TestAuditRelationCheckMatchesRelCan pins the latest CHECK to RelCanRelations.
const (
	RelCanView          = "can_view"            // every member role: lists and details
	RelCanViewActivity  = "can_view_activity"   // viewer and up, not billing: events, deploy history, metrics (Render's "View service events/metrics", w9/m621)
	RelCanViewLogs      = "can_view_logs"       // contributor and up (Render: viewers can't see logs)
	RelCanOperate       = "can_operate"         // contributor and up: runtime actions (deploy, restart, suspend/resume, cron runs, cache purge, failover)
	RelCanCreate        = "can_create"          // developer and up: create/delete resources and change their settings (w9/m619)
	RelCanViewSensitive = "can_view_sensitive"  // developer and up: connection strings
	RelCanManageKeys    = "can_manage_keys"     // developer and up: workspace API keys
	RelCanManageSSHKeys = "can_manage_ssh_keys" // any workspace member: their own SSH public keys and API keys (w9/m514)
	RelCanManage        = "can_manage"          // admin only: manage the workspace itself (rename/delete)
	RelCanManageBilling = "can_manage_billing"  // billing or admin: customer-billing setup/portal (Render's BILLING role)
	RelCanViewBilling   = "can_view_billing"    // developer, admin or billing: usage, cost, invoices, billing readiness (Render's "View billing details", w9/m620)
	// The org workspace joins (w7/m464, ADR115 D5): a Member adding themselves
	// to a Public workspace, and an Owner adding themselves to any org
	// workspace as admin. Both derive through the workspace's org tuples.
	RelCanJoin        = "can_join"
	RelCanJoinAsAdmin = "can_join_as_admin"

	DefaultWorkspace = "workspace:default"
	// DefaultTenant is the tenant/workspace id used when no control-plane tenant
	// resolves for a caller (the single-workspace fallback) — the bare id form of
	// DefaultWorkspace ("workspace:" + DefaultTenant). Features that key
	// per-workspace state by tenant id (github connections, secrets) share this
	// so their fallback key can't drift.
	DefaultTenant = "default"
)

// WorkspaceObject is the OpenFGA object for a workspace (tenant) id — the target
// the workspace lifecycle verbs authorize against, e.g. workspace:tea-abc.
func WorkspaceObject(tenantID string) string { return WorkspaceObjectPrefix + tenantID }

// AgentSessionObject is the OpenFGA object for one durable agent session
// (deploy/gitops/authz/model.fga's agent_session type), e.g.
// agent_session:ags-abc. It lives on the leaf so the checker (internal/authz)
// and the gateway's exec revalidator reach the identical string without a
// feature package; agentsession.SessionObject delegates to it.
func AgentSessionObject(sessionID string) string {
	return AgentSessionObjectPrefix + sessionID
}

// The OpenFGA object prefixes the two-factor funnel branches on: a workspace
// object names its workspace, an agent-session object (core.AgentSessionObject)
// names none and is resolved.
const (
	WorkspaceObjectPrefix    = "workspace:"
	AgentSessionObjectPrefix = "agent_session:"
)

// LabelTenant carries a projected App CR's owning tenant id (tea-<id>) —
// stamped by internal/store's reconciler (its LabelTenant references this
// constant, single source of truth) and by apps.Create for a directly-created
// App (see GetApp). GetApp checks it against the caller's resolved tenant, so
// every feature that fetches an App by name (apps/logs/metrics/secrets)
// inherits the same cross-tenant gate from the one shared fetch.
// LabelTenant aliases the canonical key in lego/types (v1alpha1), which the
// operator also reads — the stamp and the read can never drift apart.
const LabelTenant = appv1alpha1.LabelTenant

// LabelAppID carries a service's Render-shaped typed id (srv-<xid>). The
// control-plane store mints it and stamps it on projected App CRs; API-created
// Apps in store-less mode receive one too. Aliases the canonical key in
// lego/types (renderenv) so backend and operator resolve the same label.
const LabelAppID = renderenv.LabelAppID

// LabelServiceName carries an App CR's PUBLIC name (w4/m19) — the workspace-
// scoped name a caller creates and reaches it by, as opposed to metadata.Name,
// which for a store-managed App is now CRName(tenant, name) and so no longer
// equals it. Stamped alongside LabelTenant by apps.Create and store's
// projector (single source: LabelTenant's own doc). GetApp's cross-workspace
// fallback selects on this label — the only way it can find "web" in a
// workspace other than the one its object name is prefixed with.
const LabelServiceName = "bex.co/service-name"

// LabelWorkspace carries the owning workspace (tenant) id on App CRs, Database
// CRs, and KeyValue CRs and their descendant pods. The operator reads it and
// propagates it to pod templates so NetworkPolicy selectors can express
// "same-workspace" rules without touching Deployments or StatefulSets directly.
// Value is the tenant id ("tea-<xid>") — DNS/label-safe by design (hyphen, not
// underscore). Absent on hand-applied CRs (legacy mode): those run without
// NetworkPolicy enforcement, consistent with prior behavior.
//
// Aliases the canonical key in lego/types (v1alpha1), which the operator also
// reads, so the two sides can never drift apart.
const LabelWorkspace = appv1alpha1.LabelWorkspace

// LabelProject carries a Database or KeyValue CR's project assignment (w1/m31
// extension): the owning Project's id (prj-<xid>), or absent when unassigned.
// Services group via apps.project_id and the projector mirrors it onto this
// label for read-side adapters. Database/KeyValue CRs have no store row, so
// this label is their source of association —
// set/cleared by postgres.Service.SetProjectID / keyvalue.Service.SetProjectID.
const LabelProject = "app.bex.co/project-id"

// LabelEnvironment carries a Database or KeyValue CR's environment assignment
// (w6/m20 extension, LabelProject's sibling): the owning Environment's id
// (env-<xid>), or absent when unassigned. Services group via
// apps.environment_id and the projector mirrors it onto this label for
// read-side adapters. Database/KeyValue CRs have no store row, so this label
// is their source of association — set/
// cleared by postgres.Service.SetEnvironmentID / keyvalue.Service.SetEnvironmentID.
//
// It is also every member pod's network identity (w4/m342): the operator
// carries it onto App, Postgres and Key Value pods, and an isolated
// environment's boundary selects pods by it. Membership writes stamp it on the
// App CR synchronously (environments.Service.stampServices, the
// create and Blueprint paths) as well as through the projector.
const LabelEnvironment = appv1alpha1.LabelEnvironment

// LabelBlueprint records the Git-connected Blueprint that manages a Service,
// Database, or KeyValue (w8/m23): stamped on blueprint create/adopt, cleared
// on disconnect (resources become unmanaged, Render semantics). A second
// blueprint naming the same resource is refused with
// BLUEPRINT_RESOURCE_CONFLICT unless the takeover confirmation transfers it.
const LabelBlueprint = "bex.co/blueprint-id"

// AnnotationBlueprintEnv lists, on a Blueprint-managed App, the env var names
// the Blueprint's manifest declared with a value of their own at its last
// sync (comma-joined, sorted; present, possibly empty, once a sync has stamped
// it). A literal on spec.Env that is not listed was declared by an earlier
// manifest and left out of this one: Render keeps such a variable on the
// service as an ordinary one, so env writes may change or delete it
// (w21/m421). An App with the label and no annotation (synced before it
// existed) treats every variable on spec.Env as declared, and the first env
// write that takes one off spec.Env records them here. A disconnect, or a sync that stops
// declaring the service, sets it to "" with the label's removal, and an App
// without the label declares nothing, whatever it carries (w8/381).
const AnnotationBlueprintEnv = "bex.co/blueprint-env"

// LabelNetworkIsolation carries an App CR's environment id (w6/m19
// protected-environment ACLs), but ONLY while that environment currently has
// networkIsolationEnabled=true — unlike LabelEnvironment above (unconditional
// DB/KV environment membership, w6/m20), this label's mere PRESENCE is itself
// the signal, not just its value. Stamped/cleared by environments.Service
// whenever service membership changes (SetServices) or the isolation flag
// flips (SetACL). Read by the operator (app_controller.go's
// reconcileNetworkPolicy, which shares this canonical v1alpha1 key)
// to scope that App's NetworkPolicy to same-environment peers instead of
// same-workspace ones. Absent: no environment, or the environment has
// isolation off — the App keeps ordinary same-workspace connectivity.
//
// Since w4/m342 the boundary itself selects pods by LabelEnvironment
// (store.sameNamespaceNetworkPolicy); this label reaches App pods only as an
// in-place relabel, never through a pod template, so a toggle restarts nothing.
//
// A distinct label from LabelEnvironment (not a reuse) because the two
// features that separately needed "an environment id on a label" this same
// week (w6/m19, w6/m20) landed different semantics: m20's is unconditional
// membership (App/DB/KV all belong to at most one environment, mirroring
// LabelProject); m19's is conditional on a policy flag and, today, App-only.
const LabelNetworkIsolation = appv1alpha1.LabelNetworkIsolation

// HasNetworkIsolation reports whether labels carry LabelNetworkIsolation.
func HasNetworkIsolation(labels map[string]string) bool {
	_, ok := labels[LabelNetworkIsolation]
	return ok
}

// WithNetworkIsolation returns the isolation label value a member of
// environmentID carries: environmentID while isolated, "" (absent) otherwise.
func WithNetworkIsolation(environmentID string, isolated bool) string {
	if isolated {
		return environmentID
	}
	return ""
}

// Render's protectedStatus enum on an Environment (w6/m19). Live in this
// shared leaf, not the environments feature package, because apps.Service's
// destructive-verb guard (apps/protection.go) needs to compare against it too
// — a cross-feature import for two string constants would be the wrong
// direction (apps -> environments); both features importing core instead
// keeps neither depending on the other.
const (
	ProtectedStatusProtected   = "protected"
	ProtectedStatusUnprotected = "unprotected"
)

// WorkspaceResolver maps an authenticated caller to its workspace: the tenant
// id ("tea-<id>") for a tenant member or a bound API key (ok=true). ok=false
// means the store is on but the caller resolves to no tenant — an unbound
// machine key, or the platform bootstrap — and the caller is left on the
// default workspace (bootstrap is seeded admin there; a tuple-less key 403s).
// A nil Base.Workspace means the store is off: every caller stays on
// workspace:default, the legacy single-tenant mode (byte-identical to before).
//
// Tenant answers the caller's DEFAULT workspace — the oldest membership
// (store.TenantForIdentity), deterministic since w6/m14 — used when the caller
// names no workspace. IsMember answers "may this caller act in THAT workspace",
// the gate for a workspace the caller DID name (core.WithWorkspace) and for an
// App that belongs to one of the caller's other workspaces (GetApp): a caller
// belongs to many workspaces, so neither an override nor a cross-workspace App
// can be honored on the strength of the default resolution alone.
type WorkspaceResolver interface {
	Tenant(ctx context.Context, id Identity) (tenantID string, ok bool)
	IsMember(ctx context.Context, id Identity, tenantID string) (bool, error)
}

// Render's suspended enum (a string, NOT a bool) — shared by the service and
// database projections, so it lives in the kernel both features import.
const (
	RenderSuspended    = "suspended"
	RenderNotSuspended = "not_suspended"
)

// SuspendedEnum maps a bool onto Render's suspended string enum.
func SuspendedEnum(suspended bool) string {
	if suspended {
		return RenderSuspended
	}
	return RenderNotSuspended
}

// Render's suspenderType values bex reports for a service or a datastore.
const (
	SuspenderUser      = "user"
	SuspenderBilling   = "billing"
	SuspenderCrashLoop = "stuck_crashlooping"
	// SuspenderAdmin is a suspension Render makes itself: a Postgres the
	// operator suspended because its storage was full (w6/m730).
	SuspenderAdmin = "admin"
)

// AnnotFreeHoursSuspended marks an App the workspace's monthly Free instance
// hours suspended (w8/m139); its value is the UTC month ("2006-01") the budget
// ran out in. Such an App reports the "billing" suspender, cannot be resumed
// by hand while the budget is spent, and resumes when the month ends or the
// App leaves the free plan.
const AnnotFreeHoursSuspended = appv1alpha1.AnnotationFreeHoursSuspended

// AnnotHighEgressSuspended marks a Free web service the platform suspended
// because it sent an uncommonly high volume of traffic to the public internet
// over a rolling day (w5/m777, render.com/docs/free § Service-initiated
// traffic threshold); its value is the RFC 3339 suspension time. Such an App
// reports the "billing" suspender, cannot be resumed by hand while it runs
// the free plan, and resumes only once it runs a paid one: nothing lifts it
// with time.
const AnnotHighEgressSuspended = appv1alpha1.AnnotationHighEgressSuspended

// FreePlanHolds are the holds a move to a paid plan lifts: spent Free instance
// hours and a Free web service's high egress, each of which Render restores
// "by moving it to any paid compute plan" (render.com/docs/free).
func FreePlanHolds() []string {
	return []string{AnnotFreeHoursSuspended, AnnotHighEgressSuspended}
}

// DeployLiftsFreePlanSuspension reports whether a deploy of a lifts the
// suspension its Free plan alone put on it (FreePlanHolds): it still runs
// Free, and a paid plan saved through Render's Update Service waits for that
// deploy (w6/m609). Render lifts the suspension when the service moves "to any
// paid compute plan" (render.com/docs/free), and an API plan change "does not
// change until the first successful deploy after you update it"
// (render.com/docs/compute-plans). A plan that applies at once (the dashboard's
// Compute page) lifts it at once instead (apps.SetPlan).
//
// The Free plan's holds must be the suspension's only ones: a deploy lifts
// none of the others, its owner's included (w5/m776).
func DeployLiftsFreePlanSuspension(a *appv1alpha1.App) bool {
	return a.Spec.Suspended && a.HeldByAny(FreePlanHolds()...) &&
		!a.SuspensionHeldWithout(FreePlanHolds()...) &&
		PaidPlan(a.Spec.Tier) && !PaidPlan(a.RunningTier())
}

// AnnotBandwidthSuspended marks an App suspended because its workspace, with
// no payment method, used its plan's included outbound bandwidth (w6/m319,
// docs/ADR030 §14); its value is the UTC month ("2006-01"). Such an App reports
// the "billing" suspender, cannot be resumed by hand that month until a
// payment method is added, and resumes when the month ends or one is.
const AnnotBandwidthSuspended = appv1alpha1.AnnotationBandwidthSuspended

// AnnotBillingEnforcement marks a resource the overdue-invoice enforcer
// suspended (billing.BillingEnforcementAnnotation); its value is the
// enforcement marker id. Such a resource reports the "billing" suspender
// with no named allowance, cannot be resumed by hand while enforcement
// holds, and is released by the enforcer's recovery. An App's manual resume
// past the dunning gate lifts it with the rest (the enforcer's recovery
// releases a marker it no longer finds), and a recovery leaves an App its
// owner also suspended suspended (w5/m776).
const AnnotBillingEnforcement = appv1alpha1.AnnotationBillingEnforcement

// AnnotCrashLoopSuspended marks an App the platform suspended because it
// failed to start and become healthy for a whole window (w2/m253, Render's
// "stuck_crashlooping" suspender); its value is the RFC 3339 suspension time.
// A manual resume clears it.
const AnnotCrashLoopSuspended = appv1alpha1.AnnotationCrashLoopSuspended

// AnnotCrashLoopObserved records when the crash-loop sweeper first saw an App
// failing to start at its current spec generation: "<generation>@<RFC 3339>"
// (w2/m253). A resume or deploy changes the generation and so restarts the
// window, which the Ready condition alone cannot do (it stays False while a
// service is suspended, keeping its old transition time).
const AnnotCrashLoopObserved = "app.bex.co/crashloop-observed"

// AnnotUserSuspended marks an App its owner suspended (w5/m776), the "user"
// suspender, kept beside the platform's marks so a platform lift leaves it in
// place (App.UserSuspended reads a suspension with no mark at all as the
// owner's too).
const AnnotUserSuspended = appv1alpha1.AnnotationUserSuspended

// SuspendersFor is Suspenders for an App, whose suspension is a set of holds
// (w5/m776): its owner's (user), a billing cause (a spent monthly allowance, a
// Free web service's high egress or overdue-invoice enforcement) and a crash
// loop, each listed once while it holds, in the order Render's suspenderType
// enum lists them. A running App has none.
func SuspendersFor(suspended, user, billing, crashLoop bool) []string {
	out := []string{}
	if !suspended {
		return out
	}
	if billing {
		out = append(out, SuspenderBilling)
	}
	if user {
		out = append(out, SuspenderUser)
	}
	if crashLoop {
		out = append(out, SuspenderCrashLoop)
	}
	return out
}

// AnnotFreeExpirySuspended marks a free Postgres the free-plan expiry
// suspended (w8/m126), so a plan upgrade resumes it and never a suspension its
// owner made.
const AnnotFreeExpirySuspended = "app.bex.co/free-expiry-suspended"

// DatabaseSuspenders is a managed Postgres's suspenders, Render's required
// suspenders array: billing for a suspension billing enforcement or the
// free-plan expiry made, admin for one the operator made because its storage
// was full, else its owner's. Billing outranks admin, since only billing
// refuses the owner's resume. A running database has [] (never null, w4/014,
// w8/129). Enum values bex has no source for (parent_service, …) are omitted,
// never faked. The Postgres read serves it, and the control plane records
// each change of the platform's as a database event (w37/m1013).
func DatabaseSuspenders(d *appv1alpha1.Database) []string {
	switch {
	case !d.Spec.Suspended:
		return []string{}
	case d.Annotations[AnnotBillingEnforcement] != "" || d.Annotations[AnnotFreeExpirySuspended] != "":
		return []string{SuspenderBilling}
	case d.Annotations[appv1alpha1.AnnotationStorageFullSuspended] != "":
		return []string{SuspenderAdmin}
	}
	return []string{SuspenderUser}
}

// KeyValueSuspenders is a Key Value instance's suspenders: billing for a
// suspension billing enforcement made, the one platform hold a store can have,
// else its owner's. A running store has [].
func KeyValueSuspenders(kv *appv1alpha1.KeyValue) []string {
	switch {
	case !kv.Spec.Suspended:
		return []string{}
	case kv.Annotations[AnnotBillingEnforcement] != "":
		return []string{SuspenderBilling}
	}
	return []string{SuspenderUser}
}

// AppSuspenders is SuspendersFor read from a's marks: the platform event
// producers diff it around a hold they add or lift (w5/m776).
func AppSuspenders(a *appv1alpha1.App) []string {
	billing := a.HeldByAny(AnnotFreeHoursSuspended, AnnotBandwidthSuspended, AnnotHighEgressSuspended, AnnotBillingEnforcement)
	return SuspendersFor(a.Spec.Suspended, a.UserSuspended(), billing, a.Annotations[AnnotCrashLoopSuspended] != "")
}

// Base is the shared kernel every feature service embeds: the apiserver-thin
// client, the watched namespace, an injectable clock, and the authorization
// gate. Feature services embed *Base and call Authorize / Now / GetApp / AppPods.
type Base struct {
	Client    client.Client
	Namespace string
	// Clock supplies the current time; injectable for tests. nil => time.Now.
	Clock func() time.Time
	// Authz decides what the authenticated caller may do (OpenFGA); nil => every
	// verb allowed (pre-authorization behavior).
	Authz Checker
	// Workspace resolves the caller's tenant (workspace:tea-<id>) when the
	// control-plane store is wired; nil => every check targets workspace:default
	// (the legacy store-off mode). See WorkspaceResolver for the ok contract.
	Workspace WorkspaceResolver
	// MemberWorkspaceIDs narrows unselected service-name lookup to membership
	// labels before listing CRs. Membership remains subject to the verb's authz.
	// Nil keeps compatibility for store-off and standalone resolver adapters.
	MemberWorkspaceIDs func(context.Context, Identity) ([]string, error)
	// CanSeeOrgWorkspace reports whether subject belongs to workspaceID's
	// organization as an Owner or Member (not a Guest) and is not already a
	// member of workspaceID. Feeds Render's GraphQL-only extensions.joinHint on
	// refused reads (w3/158); nil disables hints (store-off mode).
	CanSeeOrgWorkspace func(ctx context.Context, subject, workspaceID string) (bool, error)
	// QueuedRole answers whether OpenFGA is still owed subject's role in
	// workspaceID, and the role their membership has. Every relation that some
	// role lacks asks it (queuedrole.go). nil => nothing is asked: the store-off
	// mode, where no role is queued.
	QueuedRole func(ctx context.Context, workspaceID, subject string) (role string, queued bool, err error)
	// AnyRoleQueued answers from memory whether any role is queued
	// (GlanceAtRoleQueue), so that a cached decision reads the member's row
	// only then. nil => it always reads it.
	AnyRoleQueued func(ctx context.Context) (bool, error)
	// Audit records write-verb authorization decisions (w4/m10); nil => audit.go's
	// NoopAuditSink, the store-off degrade every other store-backed feature uses.
	Audit AuditSink
	// ProductActivity records successful product effects, never authorization decisions.
	ProductActivity func(context.Context, ProductActivity) error
	// MarkFirstServiceCreated records, for good, that a workspace has created a
	// service, a Postgres or a Key Value (w1/m686, RecordServiceCreated). nil
	// records nothing, the store-off degrade.
	MarkFirstServiceCreated func(ctx context.Context, workspaceID string) error
	// Billing gates only explicitly billable feature mutations. Reads and
	// payment/Portal recovery remain available while enforcement is active.
	Billing BillingMutationGate
	// Plans reads a workspace's plan for plan-gated features (w8/m137). nil
	// leaves them open, the store-off degrade.
	Plans WorkspacePlanReader
	// WorkspaceIPRules reads a workspace's stored inbound-IP rules, the layer
	// every create path stamps (w9/m388, WorkspaceIPLayer). nil means no
	// workspace has a layer, the store-off degrade.
	WorkspaceIPRules WorkspaceIPRulesReader
	// Payment gates only mutations whose target tier is non-free. nil preserves
	// the pre-ADR046 behavior exactly (BEX_REQUIRE_PAYMENT_METHOD unset).
	Payment PaymentGate
	// PaymentAllPlans widens the Payment gate to every billable create/plan
	// change, free tier included (ADR075 D7, BEX_REQUIRE_PAYMENT_METHOD=all):
	// RequireBillingFor (behind RequirePlanBilling) then consults the marker
	// regardless of PaidPlan.
	// Meaningless while Payment is nil.
	PaymentAllPlans bool
	// PlatformClients proves an OAuth client id is one bex provisioned itself;
	// the composition root wires it from operator-owned configuration. Consumed by
	// AuthorizeMintClass; nil => a delegated (OAuth) caller can never pass that
	// gate — fail closed (codex round-7 F3).
	PlatformClients PlatformClientResolver
	// EnsureNamespaces synchronously provisions one workspace's per-tenant
	// namespaces (hosting + sandbox, ADR043) on demand; the composition root
	// wires it to store.NamespaceReconciler.EnsureWorkspace. Consumed by
	// EnsureWorkspaceNamespace; nil => creates race the async reconciler
	// (pre-w2/026 behavior).
	EnsureNamespaces NamespaceEnsurer
	// EnforceIsolation synchronously converges only one workspace's
	// environment-isolation NetworkPolicies (w4/648); the composition root
	// wires it to store.NamespaceReconciler.EnsureEnvironmentIsolation.
	// Consumed by EnforceEnvironmentIsolation; nil => a toggle waits for the
	// namespace resync.
	EnforceIsolation NamespaceEnsurer
	// TwoFactor enforces a workspace's "require two-factor authentication"
	// setting: the authorization funnel asks it after every positive decision.
	// nil => no workspace can enforce 2FA (the store-off mode). The SSH gateway
	// wires a gate that asks bex-api over an HMAC verb.
	TwoFactor TwoFactorGate
	// KeyCreators names the person who minted a bex API key, so an API key
	// caller is never allowed what its creator is not (keyrole.go, w9/m481).
	// nil => API keys are decided by their own role tuple alone: the store-off
	// mode, where keys are unbound and hold no tuple, and the SSH gateway,
	// which never authenticates an API key.
	KeyCreators KeyCreatorResolver
	// StreamKeyCreators is KeyCreators for a gateway ticket, a sandbox connect
	// token or a native SSH key (Identity.MayBeAPIKey), in bex-api and the SSH
	// gateway alike. It is asked about people too, so it reads the membership
	// rows in Postgres, which every such stream already needs, and never
	// Hydra. nil => the store-off mode, as KeyCreators.
	StreamKeyCreators KeyCreatorResolver
	// KeyGrants reads the permissions a bex API key was granted (keygrant.go,
	// w9/m496): the dispatch gate refuses an operation outside them. nil =>
	// every key acts with All, the store-off mode, where no key can be scoped.
	KeyGrants KeyGrantResolver
	// OrganizationKeys decides what an organization's audit-log key reads
	// (orgkey.go, w1/m657). nil => no such key reads anything.
	OrganizationKeys OrganizationKeyAuthority
}

// NamespaceEnsurer provisions one workspace's per-tenant namespaces
// synchronously — the on-demand twin of the NamespaceReconciler's resync loop.
type NamespaceEnsurer func(ctx context.Context, workspaceID string) error

// EnsureWorkspaceNamespace guarantees a workspace's hosting namespace exists
// before a create writes into it. The NamespaceReconciler is level-triggered
// on a resync period and nothing kicks it on workspace mint, so a first
// service/postgres/keyvalue/env group create within one resync of onboarding
// otherwise fails with a namespace NotFound from the API server, surfacing as
// a 500 (w2/026, w4/733). One cheap GET fast-paths the steady state; only a
// missing namespace pays for the synchronous ensure. A nil ensurer (store off,
// tests) or an empty/default tenant is a no-op, and a non-NotFound GET error
// is ignored so the create itself surfaces the real failure exactly as before.
func (b *Base) EnsureWorkspaceNamespace(ctx context.Context, tenantID string) error {
	if !b.ensuresNamespacesFor(tenantID) {
		return nil
	}
	err := b.Client.Get(ctx, client.ObjectKey{Name: b.TenantNamespace(tenantID)}, &corev1.Namespace{})
	if err == nil || !apierrors.IsNotFound(err) {
		return nil
	}
	return b.EnsureNamespaces(ctx, tenantID)
}

// EnforceEnvironmentIsolation re-converges a workspace's namespace
// NetworkPolicies after one of its environments' network isolation changed:
// turned on or off, or an isolated environment created or deleted. The
// boundary is those policies alone (store.environmentIsolationPolicies), so
// converging them synchronously is what makes a toggle hold the moment the
// request returns, rather than one namespace resync later (w4/m342). Only
// those policies are converged, not the whole namespace (w4/648). A nil
// EnforceIsolation or an empty/default tenant is a no-op.
func (b *Base) EnforceEnvironmentIsolation(ctx context.Context, tenantID string) error {
	if b == nil || b.EnforceIsolation == nil || tenantID == "" || tenantID == DefaultTenant {
		return nil
	}
	err := b.EnforceIsolation(ctx, tenantID)
	if err != nil && !errors.Is(err, ErrConflict) { // a conflict already says what the caller needs
		return fmt.Errorf("enforcing environment network isolation: %w", err)
	}
	return err
}

// ensuresNamespacesFor reports whether tenantID's namespaces are this
// process's to ensure: an ensurer is wired and the tenant is a real one.
func (b *Base) ensuresNamespacesFor(tenantID string) bool {
	return b.EnsureNamespaces != nil && tenantID != "" && tenantID != DefaultTenant
}

// TenantNamespace returns the namespace a workspace's hosting workloads live
// in — store.WorkspaceNamespace(tenantID), which is the workspace id itself
// (ADR043 D1) — so every App / Database / KeyValue read/write and pod lookup
// must resolve there. An empty or default tenant (store off / unbound caller)
// has no workspace namespace to resolve, so it maps to b.Namespace instead.
//
// This covers datastores as well as Apps since ADR043 D8 (w7/m77). Until then
// only Apps moved, which silently broke every fromDatabase/fromService link: a
// secretKeyRef resolves same-namespace only, the tenant default-deny grants no
// path out of the namespace, and CNPG's bare-Service-name host does not resolve
// across one. Co-location is what fixes all three.
func (b *Base) TenantNamespace(tenantID string) string {
	if tenantID != "" && tenantID != DefaultTenant {
		return tenantID
	}
	return b.Namespace
}

// AppNamespace is TenantNamespace under its historical name. Kept because the
// App-side call sites read naturally as "the App's namespace"; new datastore
// call sites should say TenantNamespace, which is what it has always computed.
func (b *Base) AppNamespace(tenantID string) string { return b.TenantNamespace(tenantID) }

// DatastoreListOptions scopes a Database/KeyValue List to one workspace.
//
// For a resolved workspace the list runs CLUSTER-WIDE with a server-side
// LabelTenant selector rather than being pinned to a namespace — the same shape
// App lists take, and for the same reason (see the note above AuthorizeApp):
// under ADR043 D8 a workspace's datastores are in its own namespace, while
// un-migrated ones are still in the shared one, so no single namespace holds
// them all. The label selector, not the namespace, is what enforces the tenant
// boundary here — and it is applied by the API server, not in memory.
//
// With no workspace resolved (store off / unbound caller) there are no tenant
// namespaces at all, so the list stays scoped to the shared namespace exactly
// as before.
func (b *Base) DatastoreListOptions(tenantID string) []client.ListOption {
	if tenantID == "" || tenantID == DefaultTenant {
		return []client.ListOption{client.InNamespace(b.Namespace)}
	}
	return []client.ListOption{client.MatchingLabels{LabelTenant: tenantID}}
}

// DatastoreNamespaces returns the namespaces a Database/KeyValue CR may live
// in, most-likely first: the acting workspace's own hosting namespace (ADR043
// D8), then the shared apps namespace where every datastore lived before D8 and
// where un-migrated ones still do.
//
// Resolution is by lookup rather than computation — the same choice the App
// path makes (see appNamespaceByName) — so a not-yet-migrated datastore keeps
// working through the identical code path, with no `if legacy` branch anywhere
// and no flag day. See docs/runbooks/datastore-namespace-cutover.md.
func (b *Base) DatastoreNamespaces(tenantID string) []string {
	own := b.TenantNamespace(tenantID)
	if own == b.Namespace {
		return []string{b.Namespace}
	}
	return []string{own, b.Namespace}
}

// DatastoreInOwnWorkspaceNamespace is the datastore twin of
// AppInOwnWorkspaceNamespace: a labeled Database/KeyValue CR is in its canonical
// ADR043 D8 placement when its namespace IS its workspace id (the non-default
// branch of TenantNamespace). A CR that carries a workspace label but sits
// elsewhere is a stray — the cutover (docs/runbooks/datastore-namespace-cutover.md)
// deliberately leaves such a twin behind in the shared namespace between its
// Step 5 and Step 9. An unlabeled CR (hand-applied, store-off) has no canonical
// namespace and is never demoted.
func DatastoreInOwnWorkspaceNamespace(obj client.Object) bool {
	ws := obj.GetLabels()[LabelTenant]
	return ws == "" || obj.GetNamespace() == ws
}

// DedupDatabaseTwins collapses the same-name Database duplicates the ADR043 D8
// cutover leaves behind: between Step 5 and Step 9 of the cutover runbook a
// workspace legitimately has TWO Database CRs with the same metadata.name — the
// live one in its own `<ws>` namespace, the stale one in the shared namespace —
// and every label-scoped List (DatastoreListOptions) returns both. Keep one
// item per metadata.name, preferring the copy in its own workspace namespace,
// first-seen otherwise, and log the stray (the nag is the point — the loser
// needs the runbook's manual removal). The same policy store's indexManagedApps
// applies to App CRs; both sides must agree on which twin is live.
func DedupDatabaseTwins(items []appv1alpha1.Database) []appv1alpha1.Database {
	return dedupDatastoreTwins("Database", items)
}

// DedupKeyValueTwins is DedupDatabaseTwins' KeyValue twin.
func DedupKeyValueTwins(items []appv1alpha1.KeyValue) []appv1alpha1.KeyValue {
	return dedupDatastoreTwins("KeyValue", items)
}

func dedupDatastoreTwins[T any, PT interface {
	*T
	client.Object
}](kind string, items []T) []T {
	byName := make(map[string]int, len(items))
	out := make([]T, 0, len(items))
	for i := range items {
		candidate := PT(&items[i])
		prev, dup := byName[candidate.GetName()]
		if !dup {
			byName[candidate.GetName()] = len(out)
			out = append(out, items[i])
			continue
		}
		keep, drop := PT(&out[prev]), candidate
		if !DatastoreInOwnWorkspaceNamespace(keep) && DatastoreInOwnWorkspaceNamespace(drop) {
			keep, drop = drop, keep
		}
		log.Printf("core: duplicate %s CRs named %s: keeping %s/%s, ignoring stray %s/%s — "+
			"an ADR043 D8 cutover leftover; remove it per docs/runbooks/datastore-namespace-cutover.md",
			kind, candidate.GetName(), keep.GetNamespace(), keep.GetName(), drop.GetNamespace(), drop.GetName())
		out[prev] = *keep
	}
	return out
}

// An App List that must reach ANY workspace (an exact srv-id, a service-name
// collision search, a host-claim or deploy-hook-token sweep) always runs
// cluster-wide (label-filtered by the caller), exactly as the projector does
// (store/reconciler.go): App CRs are spread across every workspace's own
// namespace (ADR043), and bex-api's role grants cluster-wide App list for
// precisely this reason — so such a List call takes no namespace option.

// RequireBillingMutation refuses a mutation while dunning enforcement holds the
// workspace. Like every billing gate, it passes a dry-run by a caller who may
// not perform the real verb (PreviewOf).
func (b *Base) RequireBillingMutation(ctx context.Context, workspaceID string) error {
	if b == nil || b.Billing == nil || workspaceID == "" || workspaceID == DefaultTenant || BillingHiddenFromPreview(ctx) {
		return nil
	}
	err := b.Billing.CheckBillingMutationAllowed(ctx, workspaceID)
	if !errors.Is(err, ErrBillingEnforced) {
		return err
	}
	// Preserve an already-coded gate implementation; normalize the store's
	// historical plain sentinel so every caller gets the same transport code.
	var coded *CodedError
	if errors.As(err, &coded) {
		return err
	}
	return NewBillingEnforcedError()
}

// RequirePaymentMethod consults the injected local marker gate. A configured
// gate also sees an unexpectedly unresolved workspace and fails closed; the
// store-off compatibility path remains byte-identical because its gate is nil.
// It passes a dry-run by a caller who may not perform the real verb
// (PreviewOf). An app a person connected over OAuth, which Checkout refuses,
// is offered no Checkout tool.
func (b *Base) RequirePaymentMethod(ctx context.Context, workspaceID string) error {
	if b == nil || b.Payment == nil || BillingHiddenFromPreview(ctx) {
		return nil
	}
	err := b.Payment.RequirePaymentMethod(ctx, workspaceID)
	if offersCheckout(err) && b.ConnectedApp(ctx) {
		return newPaymentRequiredWithoutCheckoutError(PaymentRequiredMessage)
	}
	return err
}

// RequirePlanBilling is the paid-intent gate every billable create and plan
// change runs (a dry-run included, core.PreviewOf): a non-free plan additionally requires a bound payment method
// (ADR046) — or ANY plan when PaymentAllPlans widens the gate (ADR075 D7) —
// and every mutation is refused while dunning enforcement is active. Both
// checks in one seam so a new billable resource kind cannot wire only one of
// them — the drift class this exists to close.
func (b *Base) RequirePlanBilling(ctx context.Context, workspaceID, plan string) error {
	return b.RequireBillingFor(ctx, workspaceID, PaidPlan(plan))
}

// RequireFreePlanBilling is RequirePlanBilling for a move onto the free plan
// that adds nothing billed: the payment gate as PaymentAllPlans widens it
// (ADR075 D7), without the dunning check, so a workspace under enforcement
// can stop paying for an instance (w5/m1058).
func (b *Base) RequireFreePlanBilling(ctx context.Context, workspaceID string) error {
	if b == nil || !b.PaymentAllPlans {
		return nil
	}
	return b.RequirePaymentMethod(ctx, workspaceID)
}

// RequireBillingFor is RequirePlanBilling for a request that carries several
// plans at once (a Blueprint stack): paidIntent reports whether any of them is
// paid. The PaymentAllPlans widening and the dunning check live only here, so
// a path that creates resources without a single plan still cannot skip them.
func (b *Base) RequireBillingFor(ctx context.Context, workspaceID string, paidIntent bool) error {
	if paidIntent || (b != nil && b.PaymentAllPlans) {
		if err := b.RequirePaymentMethod(ctx, workspaceID); err != nil {
			return err
		}
	}
	return b.RequireBillingMutation(ctx, workspaceID)
}

// RequireResumeBilling is the gate a Resume runs: every resume is refused while
// dunning enforcement is active, and one of a paid resource also needs a
// payment method, as Render restores no paid service of a workspace that
// removed its card (ADR046 § 7).
func (b *Base) RequireResumeBilling(ctx context.Context, workspaceID string, paid bool) error {
	if err := b.RequireBillingMutation(ctx, workspaceID); err != nil || !paid {
		return err
	}
	return b.RequirePaymentMethod(ctx, workspaceID)
}

// Now returns the (injectable) current time.
func (b *Base) Now() time.Time {
	if b.Clock != nil {
		return b.Clock()
	}
	return time.Now()
}

// Authorize gates a verb on the caller's permission against its OWN
// workspace: workspace:tea-<id> when the resolver (Workspace) finds a tenant
// for the caller, workspace:default otherwise (store off, or an unbound
// machine caller that 403s on the default workspace's tuples unless it is the
// seeded bootstrap). Every App/logs/metrics/apikeys verb starts here — it is
// the caller-scoped case of AuthorizeOn, which every one of those verbs uses
// implicitly by never naming a workspace itself. This is also the audit
// interception point (w4/m10, audit.go): the caller two frames up is the verb
// itself (docs/... every verb calls Authorize/AuthorizeOn exactly once, per
// AGENTS.md), so it's resolved here rather than threaded through 80+ call
// sites — a write-relation verb can't opt out of being recorded.
// A caller who NAMES a workspace (core.WithWorkspace — REST/GraphQL ownerId, an
// MCP's per-call workspaceId) is checked against THAT workspace instead of
// their default one, but only once they are shown to be a member of it: naming a
// workspace the caller does not belong to is ErrForbidden, never a silent
// fall-back to their own (that fall-back is the confused-deputy shape — the
// caller asks for B, gets served A, and a write lands in the wrong workspace).
func (b *Base) Authorize(ctx context.Context, relation string) error {
	object, err := b.callerWorkspace(ctx)
	return b.authorizeAndAudit(ctx, relation, object, "", callerVerb(ctx, verbFrameSkip), err)
}

// AuthorizeTarget is Authorize for a verb that acts on one named
// sub-resource of the caller's acting workspace. It preserves Authorize's
// named-workspace membership check while recording the non-secret resource
// identity in the audit event. Use AuthorizeOnTarget only when the caller is
// authorizing an explicitly supplied OpenFGA object rather than the acting
// workspace resolved from context.
func (b *Base) AuthorizeTarget(ctx context.Context, relation, target string) error {
	object, err := b.callerWorkspace(ctx)
	return b.authorizeAndAudit(ctx, relation, object, target, callerVerb(ctx, verbFrameSkip), err)
}

// Can reports whether the caller holds relation on their acting workspace,
// without Authorize's audit side effect. It is a response-shaping probe for
// optional sensitive fields (a viewer listing blueprints did not ASK for the
// manifest, so the missing capability is not a recordable denial) — never a
// verb gate: a verb still opens with Authorize/AuthorizeApp. Fails closed: a
// resolution or checker error reads as "no". CanDecision (decision.go) is the
// same probe with the outcome preserved for callers that must tell a refusal
// from an unanswerable check.
func (b *Base) Can(ctx context.Context, relation string) bool {
	return b.CanDecision(ctx, relation).Allowed()
}

// callerWorkspace is the OpenFGA object of the workspace the caller is acting
// in: workspace:tea-<id> for the workspace they NAMED (once membership-checked)
// or, naming none, for the one the resolver resolves them to; workspace:default
// otherwise (store off, or an unbound machine caller that 403s there unless it
// is the seeded bootstrap). The error is the membership refusal — returned
// alongside the object the caller ASKED for, so the denial is audited against
// the workspace they tried to reach rather than the one they came from.
func (b *Base) callerWorkspace(ctx context.Context) (string, error) {
	tenantID, err := b.resolveWorkspace(ctx)
	if err != nil {
		named, _ := WorkspaceFrom(ctx)
		return WorkspaceObject(named), err
	}
	if tenantID == "" {
		return DefaultWorkspace, nil
	}
	return WorkspaceObject(tenantID), nil
}

// resolveWorkspace is the ONE place a request's effective workspace is decided
// (w6/m14) — every gate on Base (Authorize, Tenant, GetApp) reads it, so the
// three surfaces cannot drift on which workspace a request acts in:
//
//   - the caller NAMED one (core.WithWorkspace): honored once IsMember confirms
//     they belong to it; a non-member is ErrForbidden and an unreachable
//     membership store is ErrAuthzUnavailable — fail closed either way, never a
//     fall-back to the caller's own workspace.
//   - the caller named none: their default workspace (the resolver's oldest
//     membership — deterministic since w6/m14's TenantForIdentity ORDER BY).
//
// "" (no error) means no workspace resolves — the store is off, the caller has
// no identity, or it is an unbound machine key / the bootstrap — which leaves
// the caller on workspace:default, exactly as before.
// resolveWorkspace returns the workspace this request acts in: the caller's
// default, or the one they explicitly named. It is the ONE place a request's
// effective workspace is decided (w6/m14) — every gate on Base reads it, so the
// three surfaces cannot drift on which workspace a request acts in.
//
// The result is memoized in the context: callers that need to resolve once and
// then evaluate many candidates (GetApp's name-collision fallback loop) should
// call resolveWorkspaceMemo instead and propagate the returned context, so each
// downstream AuthorizeLabeled/resourceWorkspaceFor call reuses the same result
// without redundant Workspace.Tenant / IsMember round trips (w4/027).
func (b *Base) resolveWorkspace(ctx context.Context) (string, error) {
	if cached, ok := resolvedWorkspaceFrom(ctx); ok {
		return cached.acting, cached.err
	}
	return b.resolveWorkspaceUncached(ctx)
}

// ValidateNamedWorkspace verifies the membership behind an adapter-supplied
// explicit workspace before a typed handler runs. It deliberately does
// nothing when no workspace was named: the handler will resolve the caller's
// normal default through the same Base path. An explicit workspace cannot be
// validated in store-off mode and therefore fails closed.
func (b *Base) ValidateNamedWorkspace(ctx context.Context) error {
	if _, named := WorkspaceFrom(ctx); !named {
		return nil
	}
	if b == nil || b.Workspace == nil {
		return ErrAuthzUnavailable
	}
	_, err := b.resolveWorkspace(ctx)
	return err
}

// resolveWorkspaceMemo is resolveWorkspace plus context memoization. Use it when
// the resolved workspace must be reused across multiple downstream calls in the
// same request.
func (b *Base) resolveWorkspaceMemo(ctx context.Context) (context.Context, string, error) {
	if cached, ok := resolvedWorkspaceFrom(ctx); ok {
		return ctx, cached.acting, cached.err
	}
	acting, err := b.resolveWorkspaceUncached(ctx)
	return withResolvedWorkspace(ctx, acting, err), acting, err
}

func (b *Base) resolveWorkspaceUncached(ctx context.Context) (string, error) {
	if b.Workspace == nil {
		return "", nil // store off: one workspace, nothing to resolve or override
	}
	if id, ok := IdentityFrom(ctx); ok {
		tenantID, _ := b.Workspace.Tenant(ctx, id)
		named, ok := WorkspaceFrom(ctx)
		if !ok || named == tenantID {
			// Named none, or named the one they'd get anyway (the dashboard sends the
			// switcher's workspace on every create, which for most callers IS their
			// default). No membership round-trip: the default workspace is DERIVED from
			// tenant_members, so resolving to it already proves the membership.
			return tenantID, nil
		}
		if !validWorkspaceName(named) {
			return "", fmt.Errorf("%w: invalid query parameter \"ownerId\"", ErrBadRequest)
		}
		if err := b.requireMember(ctx, id, named); err != nil {
			return "", err
		}
		return named, nil
	}
	// Platform background caller (w1/m69): no request identity, but the work was
	// triggered by a durable store row naming its workspace. Honor the acting
	// tenant — the value is server-derived, so it needs no membership round-trip —
	// but only when it agrees with (or stands in for) the named workspace; a
	// disagreement is a programming error and fails closed rather than silently
	// picking one.
	if acting, ok := ActingTenantFrom(ctx); ok {
		if named, namedOK := WorkspaceFrom(ctx); namedOK && named != acting {
			log.Printf("core: acting tenant %q conflicts with named workspace %q", acting, named)
			return "", ErrAuthzUnavailable
		}
		return acting, nil
	}
	return "", nil
}

// AuthorizeOn gates a verb on the caller's permission against a specific object
// (e.g. workspace:tea-abc) — the seam for verbs scoped to a named workspace
// rather than the caller's own (the workspaces lifecycle verbs check `admin` on
// the exact workspace being renamed/deleted, which may differ from the
// caller's default — the cross-tenant case the audit log's denial events cover
// for the RelCanManage/RelCanCreate/RelCanOperate/RelCanManageKeys verbs that
// call this directly). Same audit interception as Authorize.
func (b *Base) AuthorizeOn(ctx context.Context, relation, object string) error {
	return b.authorizeAndAudit(ctx, relation, object, "", callerVerb(ctx, verbFrameSkip), nil)
}

// AuthorizeOnOwner is AuthorizeOn for a resource fetched by its id whose
// owning workspace is owner (a project). A workspace the request names
// explicitly decides, as resourceWorkspaceFor does for Apps and datastores
// (ADR072's by-id matrix, w5/086): when it is not owner, a non-member of it is
// refused and a member is told kind is not found in it (see verbFrameSkip for
// why this calls callerVerb itself).
func (b *Base) AuthorizeOnOwner(ctx context.Context, relation, owner, kind string) error {
	verb := callerVerb(ctx, verbFrameSkip)
	if named, explicit := WorkspaceFrom(ctx); explicit && named != owner {
		_, err := b.resolveWorkspace(ctx)
		if err == nil {
			err = NotInNamedWorkspace(kind)
		}
		return b.authorizeAndAudit(ctx, relation, WorkspaceObject(named), "", verb, err)
	}
	return b.authorizeAndAudit(ctx, relation, WorkspaceObject(owner), "", verb, nil)
}

// AuthorizeOnOwnerAs is AuthorizeOnOwner with the verb named by the caller;
// see AuthorizeAs. Authorize-first list heads call it so the project-owner
// gate audits as the list verb instead of the adapter closure's frame.
func (b *Base) AuthorizeOnOwnerAs(ctx context.Context, verb, relation, owner, kind string) error {
	if named, explicit := WorkspaceFrom(ctx); explicit && named != owner {
		_, err := b.resolveWorkspace(ctx)
		if err == nil {
			err = NotInNamedWorkspace(kind)
		}
		return b.authorizeAndAudit(ctx, relation, WorkspaceObject(named), "", verb, err)
	}
	return b.authorizeAndAudit(ctx, relation, WorkspaceObject(owner), "", verb, nil)
}

// AuthorizeOnScoped is AuthorizeOn for an object (e.g. agent_session:<id>)
// whose owning workspace must match any explicitly named workspace in ctx
// (core.WithWorkspace, ADR072's by-id matrix). When ctx names no workspace, it
// authorizes relation on object directly, identically to AuthorizeOn.
//
// When ctx names workspace W:
//   - OAuth capability and membership of W are checked first (refusals are
//     audited against workspace:W before owner is called).
//   - owner returns the object's owning workspace ("" when missing or invalid,
//     or a store error). When owner is nil, relation is checked on object.
//   - If owner returns W, relation is authorized on object directly (one FGA
//     check and one audit row, identical to an unnamed call).
//   - Otherwise, relation (fresh for freshRelations) and 2FA are checked on
//     workspace:W first so a caller unauthorized in W gets that refusal
//     (audited against workspace:W) instead of distinguishing missing, invalid,
//     and foreign IDs. Once authorized in W:
//   - a store error from owner is returned as-is;
//   - a foreign workspace (actualOwner != "") returns notInNamedWorkspace
//     (defaulting to ErrNotInNamedWorkspace), audited as a denial against
//     workspace:W with no allowed write row;
//   - an empty owner ("") returns nil with no allowed write row so the verb
//     returns its own validation or not-found error.
func (b *Base) AuthorizeOnScoped(ctx context.Context, relation, object string, owner func(context.Context) (string, error), notInNamedWorkspace error) error {
	return b.authorizeOnScoped(ctx, callerVerb(ctx, verbFrameSkip), relation, object, owner, notInNamedWorkspace)
}

// AuthorizeOnScopedAs is AuthorizeOnScoped with the verb named by the caller;
// see AuthorizeAs.
func (b *Base) AuthorizeOnScopedAs(ctx context.Context, verb, relation, object string, owner func(context.Context) (string, error), notInNamedWorkspace error) error {
	return b.authorizeOnScoped(ctx, verb, relation, object, owner, notInNamedWorkspace)
}

func (b *Base) authorizeOnScoped(ctx context.Context, verb, relation, object string, owner func(context.Context) (string, error), notInNamedWorkspace error) error {
	named, explicit := WorkspaceFrom(ctx)
	if !explicit {
		return b.authorizeAndAudit(ctx, relation, object, "", verb, nil)
	}
	namedObj := WorkspaceObject(named)
	if err := checkCapability(ctx, relation); err != nil {
		if auditsDenial(relation) {
			b.emit(ctx, verb, relation, namedObj, "", err)
		}
		return err
	}
	if _, err := b.resolveWorkspace(ctx); err != nil {
		return b.authorizeAndAudit(ctx, relation, namedObj, "", verb, err)
	}
	if owner == nil {
		return b.authorizeAndAudit(ctx, relation, object, "", verb, nil)
	}
	actualOwner, ownerErr := owner(ctx)
	if ownerErr == nil && actualOwner == named {
		return b.authorizeAndAudit(ctx, relation, object, "", verb, nil)
	}
	authzErr := b.checkAuthzFor(ctx, relation, namedObj)
	if authzErr == nil {
		authzErr = b.requireTwoFactor(ctx, namedObj)
	}
	if authzErr != nil {
		return b.authorizeAndAudit(ctx, relation, namedObj, "", verb, authzErr)
	}
	if ownerErr != nil {
		return ownerErr
	}
	if actualOwner != "" {
		if notInNamedWorkspace == nil {
			notInNamedWorkspace = ErrNotInNamedWorkspace
		}
		return b.authorizeAndAudit(ctx, relation, namedObj, "", verb, notInNamedWorkspace)
	}
	return nil
}

// AuthorizeOnTarget is AuthorizeOn for a verb that acts on ONE named
// sub-resource of the named workspace — AuthorizeTarget's explicit-object
// sibling (the members verbs act on a member/invite OF a workspace the caller
// administers, which may not be their default one). The target (e.g.
// core.MemberTarget(subject)) is recorded on the audit event exactly as
// AuthorizeTarget records a service name: the identifier the caller ASKED to
// act on, resolved before any fetch, never a verb argument's value. Calls
// callerVerb itself rather than delegating to a sibling entry point — see
// verbFrameSkip's comment for why delegation would silently rename every
// recorded verb.
func (b *Base) AuthorizeOnTarget(ctx context.Context, relation, object, target string) error {
	return b.authorizeAndAudit(ctx, relation, object, target, callerVerb(ctx, verbFrameSkip), nil)
}

// authorizeAndAudit runs the OpenFGA check and records the outcome
// (audit.go) — the one place Authorize, AuthorizeTarget and AuthorizeOn
// funnel through, so a verb is recorded exactly once regardless of which
// entry point it calls. A write relation records allowed or denied, except
// for a verb in readVerbs, which changes nothing; a read relation records
// only when denied (audit.go's readRelations — an allowed read stays
// unrecorded, volume-prohibitive).
// resolveErr is a refusal that happened BEFORE the check (the caller named a
// workspace they are not a member of): it short-circuits the check but is
// still audited, so a cross-workspace attempt leaves the same denial trail
// an OpenFGA "no" does.
func (b *Base) authorizeAndAudit(ctx context.Context, relation, object, target, verb string, resolveErr error) error {
	return b.authorizeAndRecord(ctx, relation, object, target, verb, resolveErr, true, nil)
}

// authorizeAndRecord is authorizeAndAudit with the DENIAL recording
// suppressible (recordDenial=false): AuthorizeApp's name-collision fallback
// loop caps how many rejected candidates it individually audits (w4/015), so
// its beyond-the-cap checks run through here without a per-candidate row. An
// ALLOWED write still records — the write-audit invariant is never
// suppressible by recordDenial. An allowed row is skipped only for a read verb
// (readVerbs) or under the caller's own WithDeferredAllowedWriteAudit (a verb
// that records its one row once the mutation lands, RecordAllowedWrite or a
// typed recorder — denials stay visible either way). An allowed row that is
// recorded waits in the call's HeldWrites, when it has one, until the call
// answered: written once its write landed, dropped when it was refused.
//
// recorded, when set, is AuthorizeWorkspaceOrRecorded's second decision, asked
// only after OpenFGA refused (admitRecorded).
func (b *Base) authorizeAndRecord(ctx context.Context, relation, object, target, verb string, resolveErr error, recordDenial bool, recorded RecordedWorkspaceDecision) error {
	// OAuth capability first, even when membership already refused: a narrowed
	// token must not reach OpenFGA, and the insufficient-scope code must not
	// depend on whether the named workspace exists.
	if err := checkCapability(ctx, relation); err != nil {
		if recordDenial && auditsDenial(relation) {
			b.emit(ctx, verb, relation, object, target, err)
		}
		return err
	}
	err := resolveErr
	if err == nil {
		err = b.checkAuthzFor(ctx, relation, object)
		if recorded != nil && errors.Is(err, ErrForbidden) {
			err = admitRecorded(ctx, object, recorded, err)
		}
		if err == nil {
			// A positive decision is not yet access when the workspace requires
			// 2FA and the principal has none: a refusal here is audited as the
			// denial it is, never as an allowed write.
			err = b.requireTwoFactor(ctx, object)
		}
	}
	switch {
	case err == nil:
		// An argument the adapter refused waits for the caller to be admitted
		// (RefuseOnceAuthorized). Nothing is done, so nothing is recorded.
		if refusal, ok := ctx.Value(refuseOnceAuthorizedKey{}).(error); ok {
			return refusal
		}
		if writeRelations[relation] && !readVerbs[verb] && !defersAllowedWriteAudit(ctx) {
			b.emit(ctx, verb, relation, object, target, nil)
		}
	case recordDenial && auditsDenial(relation):
		b.emit(ctx, verb, relation, object, target, err)
	}
	if recordDenial {
		err = b.withJoinHint(ctx, relation, object, err)
	}
	return err
}

// withJoinHint attaches Render's GraphQL-only joinHint.workspaceId when a
// read against an org workspace is refused with plain ErrForbidden and the
// caller is an Owner or Member of that workspace's organization (w3/158).
// A failed lookup logs and leaves the plain ErrForbidden untouched.
func (b *Base) withJoinHint(ctx context.Context, relation, object string, err error) error {
	if err == nil || b == nil || b.CanSeeOrgWorkspace == nil || !readRelations[relation] || !IsRoleRefusal(err) {
		return err
	}
	wsID, ok := strings.CutPrefix(object, WorkspaceObjectPrefix)
	if !ok || wsID == "" || wsID == DefaultTenant {
		return err
	}
	id, ok := IdentityFrom(ctx)
	if !ok || id.Subject == "" {
		return err
	}
	visible, checkErr := b.CanSeeOrgWorkspace(ctx, id.Subject, wsID)
	if checkErr != nil {
		log.Printf("core: join hint check for %s on %s: %v", id.Subject, wsID, checkErr)
		return err
	}
	if !visible {
		return err
	}
	return WithJoinHint(err, wsID)
}

// checkCapability is the OAuth half of every authorization path. A denial is
// the shared insufficient-scope error; OpenFGA is not consulted.
//
// The relation alone names the scope, also for a verb that only reads: one
// whose relation also gates writes needs bex.write (the user's decision of
// 2026-12-28, w36/050).
func checkCapability(ctx context.Context, relation string) error {
	id, ok := IdentityFrom(ctx)
	if !ok {
		return nil
	}
	return id.RequireCapability(relation)
}

// RequireVerbCapability is the OAuth half of the calling verb's own gate on
// relation, for a verb that must refuse a narrowed token before it asks OpenFGA
// anything else. It records nothing: the verb's Authorize call does.
func (b *Base) RequireVerbCapability(ctx context.Context, relation string) error {
	return checkCapability(ctx, relation)
}

// checkAuthzFor is the decision every gate makes: uncached for freshRelations,
// so a mutation, a secret's reveal or a bill never rides a positive another
// replica cached before a revoke, and cached for the other reads. Deciding it
// here, from one set, keeps a new verb from reopening that window by
// forgetting its own fresh check; the explicit AuthorizeFresh calls beside a
// sink stay as defense in depth.
func (b *Base) checkAuthzFor(ctx context.Context, relation, object string) error {
	if freshRelations[relation] {
		return b.checkAuthzFresh(ctx, relation, object)
	}
	return b.checkAuthz(ctx, relation, object)
}

// checkAuthz is the raw OpenFGA decision, no audit side effect: nil checker
// allows (authorization not enforced); with a checker wired, no identity in
// context (but for a Blueprint's own sync, admitBlueprintSync) or a negative
// check is ErrForbidden, and an unreachable checker fails closed with
// ErrAuthzUnavailable — never a pass-through, so the three surfaces stay
// authorization-identical.
func (b *Base) checkAuthz(ctx context.Context, relation, object string) error {
	return b.decide(ctx, relation, object, false)
}

// decide is checkAuthz, and checkAuthzFresh when fresh.
func (b *Base) decide(ctx context.Context, relation, object string, fresh bool) error {
	if object == WorkspaceObject("") {
		return fmt.Errorf("%w: workspace id is required", ErrBadRequest)
	}
	if err := checkCapability(ctx, relation); err != nil {
		return err
	}
	if b.Authz == nil {
		return nil
	}
	id, ok := IdentityFrom(ctx)
	if !ok {
		return admitBlueprintSync(ctx, relation, object)
	}
	if !validFGAObject(object) {
		return ErrForbidden // an id OpenFGA cannot hold names nothing the caller may touch (w4/481)
	}
	if err := b.holds(ctx, id.Subject, "your", relation, object, fresh); err != nil {
		return err
	}
	// An API key is never allowed what its creator is not (keyrole.go).
	return b.keyCeiling(ctx, id, relation, object, fresh)
}

// authzUnavailable is the refusal of an OpenFGA check that could not be made.
func authzUnavailable(ctx context.Context, err error) error {
	return checkUnavailable(ctx, "authorization", err)
}

// checkUnavailable is the refusal of a check that could not be made, its cause
// logged under the name of what was checked unless the caller went away: then
// no one was refused and nothing is down.
func checkUnavailable(ctx context.Context, checked string, err error) error {
	if CallerCanceled(ctx, err) {
		return errAuthzAbandoned
	}
	log.Printf("core: %s unavailable: %v", checked, err)
	return ErrAuthzUnavailable
}

// checkAuthzFresh is checkAuthz that bypasses the positive-check cache when the
// wired checker supports it (FreshChecker; one without a cache is already
// authoritative), for the caller and for an API key's creator alike. Same
// fail-closed contract.
func (b *Base) checkAuthzFresh(ctx context.Context, relation, object string) error {
	return b.decide(ctx, relation, object, true)
}

// AuthorizeFreshOn re-checks relation against a specific object with an
// authoritative (uncached) decision and NO audit side effect. A security-
// critical issuance verb calls it AFTER its normal auditing Authorize/AuthorizeOn
// so a caller whose membership or key was revoked within the last PositiveTTL
// cannot ride a stale positive to mint durable replacement access (round-5
// finding 4). The preceding Authorize already recorded the verb, so this second
// gate stays audit-silent; only its allow/deny decision matters.
func (b *Base) AuthorizeFreshOn(ctx context.Context, relation, object string) error {
	// checkAuthzFresh already allows a nil checker (its FreshChecker assertion
	// fails and it falls back to checkAuthz, which returns nil) — no guard here.
	if err := b.checkAuthzFresh(ctx, relation, object); err != nil {
		return err
	}
	return b.requireTwoFactor(ctx, object)
}

// AuthorizeFresh is AuthorizeFreshOn against the caller's own workspace — the
// object a plain Authorize resolves. A workspace-resolution error is returned as
// a refusal, matching Authorize.
func (b *Base) AuthorizeFresh(ctx context.Context, relation string) error {
	object, err := b.callerWorkspace(ctx)
	if err != nil {
		return err
	}
	return b.AuthorizeFreshOn(ctx, relation, object)
}

// AuthorizeAppFresh reasserts a relation against an already-authorized App's
// own workspace without another fetch or audit event. Credential reveal/mint
// verbs call this immediately before their irreversible sink so a positive
// decision cached by another API replica cannot survive membership revocation.
func (b *Base) AuthorizeAppFresh(ctx context.Context, relation string, app *appv1alpha1.App) error {
	if app == nil {
		return ErrForbidden
	}
	return b.authorizeLabeledFresh(ctx, relation, app.Labels)
}

// authorizeLabeledFresh is the uncached re-check the three Fresh seams share:
// resolve the resource's OWN workspace from its labels, then decide against it
// bypassing the decision cache. Held in one place for the same reason
// authorizeDatastore is — resolving against the caller's workspace instead of
// the resource's would reintroduce the w6/m17 intersection bug, and that
// mistake neither fails to compile nor shows up in a diff of one sibling.
func (b *Base) authorizeLabeledFresh(ctx context.Context, relation string, labels map[string]string) error {
	object, err := b.resourceWorkspace(ctx, labels)
	if err != nil {
		return err
	}
	return b.AuthorizeFreshOn(ctx, relation, object)
}

// AuthorizeDatabaseFresh is AuthorizeAppFresh for a managed Database — the
// datastore credential sinks (connection-info reveals, login minting) reassert
// against the Database's own workspace, uncached (codex round-8 #8).
func (b *Base) AuthorizeDatabaseFresh(ctx context.Context, relation string, d *appv1alpha1.Database) error {
	if d == nil {
		return ErrForbidden
	}
	return b.authorizeLabeledFresh(ctx, relation, d.Labels)
}

// AuthorizeKeyValueFresh is AuthorizeDatabaseFresh for a managed KeyValue.
func (b *Base) AuthorizeKeyValueFresh(ctx context.Context, relation string, kv *appv1alpha1.KeyValue) error {
	if kv == nil {
		return ErrForbidden
	}
	return b.authorizeLabeledFresh(ctx, relation, kv.Labels)
}

// AuthorizeMintClass gates a durable-credential mint verb (API-key creation,
// SSH-key enrollment) on the caller's CREDENTIAL CLASS, not a relation: the
// minted key later authenticates independently, so whatever mints it must
// itself be an authority that does not silently outlive revocation. Only a
// direct Kratos session, or a human OAuth token from a client bex provisioned
// itself (PlatformClients), passes (codex round-7 F3) — a machine
// (client_credentials) token must not self-replicate, and a consented
// third-party client must not persist past its consent. Call it BEFORE the
// verb's auditing Authorize: a class refusal is not a workspace decision and
// deliberately leaves no event, the same way an unauthenticated request does.
// MintClass reports whether id is of the credential class AuthorizeMintClass
// admits, read from the already-authenticated identity without its fresh
// re-checks (bearer revalidation, the live platform-registry lookup). It is
// for display decisions on hot read paths, such as whether a reader sees an
// export's secret; a verb that issues anything still calls AuthorizeMintClass.
func (id Identity) MintClass() bool {
	switch id.Method {
	case "session":
		return true
	case "oauth2":
		return id.Human && id.PlatformClient && HasGranularCapability(id.CanonicalScopes)
	default:
		return false
	}
}

func (b *Base) AuthorizeMintClass(ctx context.Context) error {
	if err := revalidateBearer(ctx); err != nil {
		return err
	}
	id, ok := IdentityFrom(ctx)
	if !ok {
		return nil // no identity to classify; the verb's Authorize denies anyway
	}
	switch id.Method {
	case "session":
		// The session method exists only for a direct human Kratos login.
		return nil
	case "oauth2":
		if !id.Human {
			return ErrAPIKeyRefused
		}
		if !HasGranularCapability(id.CanonicalScopes) {
			return NewInsufficientScopeError("")
		}
		return b.requirePlatformClient(ctx, id.ClientID)
	default:
		return ErrForbidden
	}
}

// RefuseConnectedApp gates a read that an app a person connected over OAuth
// does not make, as on Render, whose OAuth reaches only an MCP server without
// it: the billing reads, and the billing figures and the spend cap inside other
// answers, which then read null or refuse (ADR012 §7). It refuses that app
// alone, with the class gates' errConnectedApp, so the read keeps its read
// class: a session, a client bex provisioned and any API key read it under the
// scope and the relation the verb asks. Like the class gates it asks the
// platform registry uncached, fails closed when the registry cannot answer,
// and is called before the verb's auditing Authorize: a refusal is no
// workspace decision.
func (b *Base) RefuseConnectedApp(ctx context.Context) error {
	id, ok := IdentityFrom(ctx)
	if !ok || id.Method != MethodOAuth2 || !id.Human {
		return nil
	}
	return b.requirePlatformClient(ctx, id.ClientID)
}

// requirePlatformClient admits a person's OAuth token only from a client the
// platform registry lists, asked through the resolver's strongest path. The
// operator-owned registry is immutable, so it has no upstream marker or
// positive cache to go stale. A registry that is not wired or cannot answer
// refuses: trust cannot be established.
func (b *Base) requirePlatformClient(ctx context.Context, clientID string) error {
	if b == nil || b.PlatformClients == nil {
		return ErrForbidden
	}
	platform, err := b.PlatformClients.IsPlatformClientFresh(ctx, clientID)
	if err != nil {
		return authzUnavailable(ctx, err)
	}
	if !platform {
		return errConnectedApp
	}
	return nil
}

// ConnectedApp reports whether the caller is an app a person connected over
// OAuth, which the class gates and RefuseConnectedApp refuse (errConnectedApp):
// a person's OAuth token from a client the platform registry does not list. It
// shapes what such an app is shown (the paid-create 402, the MCP tool list)
// without the gates' uncached lookup. A registry that is not wired or cannot
// answer counts it as one, as the gates refuse it then too.
func (b *Base) ConnectedApp(ctx context.Context) bool {
	id, ok := IdentityFrom(ctx)
	if !ok || id.Method != MethodOAuth2 || !id.Human || id.PlatformClient {
		return false
	}
	if b == nil || b.PlatformClients == nil {
		return true
	}
	platform, err := b.PlatformClients.IsPlatformClient(ctx, id.ClientID)
	return err != nil || !platform
}

// Tenant returns the workspace this request acts in: the one the caller named
// (core.WithWorkspace), else their default (resolveWorkspace). It is what a
// create stamps its new resource with, so naming a workspace is what puts a new
// service in it. ok=false when there is no resolver (store off), the caller has
// no tenant, or the named workspace is refused; callers that filter to the
// caller's workspace check b.Workspace != nil first to distinguish "store off
// (no filter)" from "store on (filter, maybe empty)".
//
// A refused override cannot reach a verb's body: every verb calls Authorize
// first (AGENTS.md), which fails the request with the same ErrForbidden — so
// ok=false here means "no workspace", never "a workspace you may not use".
func (b *Base) Tenant(ctx context.Context) (string, bool) {
	tenantID, err := b.resolveWorkspace(ctx)
	if err != nil || tenantID == "" {
		return "", false
	}
	return tenantID, true
}

// WorkspaceOrDefault is Tenant collapsed to the single-workspace default when
// the caller has none — the form a verb wants when it must name SOME workspace
// to scope a store row by, rather than branching on absence.
func (b *Base) WorkspaceOrDefault(ctx context.Context) string {
	if tenantID, ok := b.Tenant(ctx); ok {
		return tenantID
	}
	return DefaultTenant
}

// ListOwnerIDs is the workspaces a Render list answers for (w8/m149): the
// owners the request named, or — when it named none — every workspace the
// caller belongs to. Render's lists span all of the user's workspaces when
// `ownerId` is omitted, and the pinned CLI's name resolvers depend on it
// (`ListAllAccessibleProjects`, an unfiltered GET /projects). nil keeps the
// single-workspace default for a caller with no membership of its own (an API
// key's machine identity) and for the store-off mode. ListOwners still lists
// each workspace through the caller's authorized per-workspace list.
func (b *Base) ListOwnerIDs(ctx context.Context, owners []string) ([]string, error) {
	if len(owners) > 0 || b.Workspace == nil || b.MemberWorkspaceIDs == nil {
		return owners, nil
	}
	identity, identified := IdentityFrom(ctx)
	if !identified {
		return nil, nil
	}
	members, err := b.MemberWorkspaceIDs(ctx, identity)
	if err != nil {
		return nil, ErrAuthzUnavailable
	}
	return members, nil
}

// AuthorizeWorkspace gates a verb whose workspace argument is optional. An
// omitted argument resolves the caller's selected/default workspace; resolution
// failures are audited against the requested workspace and never fall back.
func (b *Base) AuthorizeWorkspace(ctx context.Context, relation, workspaceID string) (string, error) {
	workspaceID, resolveErr := b.workspaceArgument(ctx, workspaceID)
	err := b.authorizeAndAudit(ctx, relation, WorkspaceObject(workspaceID), "", callerVerb(ctx, verbFrameSkip), resolveErr)
	return workspaceID, err
}

// RecordedWorkspaceDecision answers from the source of truth whether subject, a
// person OpenFGA has just refused on workspaceID, may act there all the same.
// An error means it could not answer.
type RecordedWorkspaceDecision func(ctx context.Context, workspaceID, subject string) (bool, error)

// AuthorizeWorkspaceOrRecorded is AuthorizeWorkspace for the one verb that has
// to outlive the OpenFGA tuples it takes away itself (w9/121). A workspace
// delete revokes every member's tuple before its teardown runs, so when a step
// of the teardown fails, its admin's identical retry has nothing left in
// OpenFGA to pass. When OpenFGA's decision is a plain refusal of a person
// signed in directly, recorded decides instead: true admits them as a positive
// OpenFGA decision would, so the workspace's login requirements and the audit
// row apply to them exactly as to one, and the OAuth capability was already
// checked first. Every other refusal stands, and an error from recorded fails
// closed with ErrAuthzUnavailable.
func (b *Base) AuthorizeWorkspaceOrRecorded(ctx context.Context, relation, workspaceID string, recorded RecordedWorkspaceDecision) (string, error) {
	workspaceID, resolveErr := b.workspaceArgument(ctx, workspaceID)
	err := b.authorizeAndRecord(ctx, relation, WorkspaceObject(workspaceID), "", callerVerb(ctx, verbFrameSkip), resolveErr, true, recorded)
	return workspaceID, err
}

// admitRecorded is AuthorizeWorkspaceOrRecorded's second decision. refusal
// stands unless the object is a workspace and the caller is a person signed in
// directly — a Kratos session or a human OAuth token, never an API key or a
// credential acting for someone (an SSH key, a ticket, an S3 key) — whom
// recorded admits.
func admitRecorded(ctx context.Context, object string, recorded RecordedWorkspaceDecision, refusal error) error {
	id, ok := IdentityFrom(ctx)
	if !ok || id.AuditSubject != "" || id.AuditMethod != "" ||
		(id.Method != MethodSession && (id.Method != MethodOAuth2 || !id.Human)) {
		return refusal
	}
	workspaceID, isWorkspace := strings.CutPrefix(object, WorkspaceObjectPrefix)
	if !isWorkspace || !validFGAObject(object) {
		return refusal
	}
	admitted, err := recorded(ctx, workspaceID, id.Subject)
	if err != nil {
		log.Printf("core: recorded workspace decision unavailable: %v", err)
		return ErrAuthzUnavailable
	}
	if !admitted {
		return refusal
	}
	return nil
}

// AuthorizeWorkspaceTarget is AuthorizeWorkspace with a named sub-resource
// target, preserving member/invite identity in both allowed and denied audits.
func (b *Base) AuthorizeWorkspaceTarget(ctx context.Context, relation, workspaceID, target string) (string, error) {
	workspaceID, resolveErr := b.workspaceArgument(ctx, workspaceID)
	err := b.authorizeAndAudit(ctx, relation, WorkspaceObject(workspaceID), target, callerVerb(ctx, verbFrameSkip), resolveErr)
	return workspaceID, err
}

// AuthorizeAs is Authorize with the verb named by the caller, for a path whose
// stack holds no verb method for callerVerb to read: an HTTP adapter's route
// closure, or a helper that every surface's closure calls. callerVerb would
// record the closure ("api.route.func1", "usage.RegisterREST.func1"), which tells
// a reader of the audit log nothing. verb is spelled "<feature>.<Action>", as a
// derived one is (objectstorage.AuditVerbPutObject).
func (b *Base) AuthorizeAs(ctx context.Context, verb, relation string) error {
	object, err := b.callerWorkspace(ctx)
	return b.authorizeAndAudit(ctx, relation, object, "", verb, err)
}

// AuthorizeOnAs is AuthorizeOn with the verb named by the caller; see
// AuthorizeAs.
func (b *Base) AuthorizeOnAs(ctx context.Context, verb, relation, object string) error {
	return b.authorizeAndAudit(ctx, relation, object, "", verb, nil)
}

// AuthorizeOnTargetAs is AuthorizeOnTarget with the verb named by the
// caller; see AuthorizeAs.
func (b *Base) AuthorizeOnTargetAs(ctx context.Context, verb, relation, object, target string) error {
	return b.authorizeAndAudit(ctx, relation, object, target, verb, nil)
}

// AuthorizeTargetAs is AuthorizeTarget with the verb named by the caller; see
// AuthorizeAs.
func (b *Base) AuthorizeTargetAs(ctx context.Context, verb, relation, target string) error {
	object, err := b.callerWorkspace(ctx)
	return b.authorizeAndAudit(ctx, relation, object, target, verb, err)
}

// AuthorizeWorkspaceAs is AuthorizeWorkspace with the verb named by the caller;
// see AuthorizeAs.
func (b *Base) AuthorizeWorkspaceAs(ctx context.Context, verb, relation, workspaceID string) (string, error) {
	workspaceID, resolveErr := b.workspaceArgument(ctx, workspaceID)
	err := b.authorizeAndAudit(ctx, relation, WorkspaceObject(workspaceID), "", verb, resolveErr)
	return workspaceID, err
}

// AuthorizeWorkspaceTargetAs is AuthorizeWorkspaceAs with a named sub-resource
// target (AuthorizeWorkspaceTarget's twin that takes the verb), for a route that
// acts on one bucket or object of the workspace and knows which from its path
// (core.BucketTarget, core.ObjectTarget). The target is recorded on the allowed
// and the denied row alike; see AuthorizeAs.
func (b *Base) AuthorizeWorkspaceTargetAs(ctx context.Context, verb, relation, workspaceID, target string) (string, error) {
	workspaceID, resolveErr := b.workspaceArgument(ctx, workspaceID)
	err := b.authorizeAndAudit(ctx, relation, WorkspaceObject(workspaceID), target, verb, resolveErr)
	return workspaceID, err
}

func (b *Base) workspaceArgument(ctx context.Context, workspaceID string) (string, error) {
	if workspaceID != "" {
		return workspaceID, nil
	}
	resolved, err := b.resolveWorkspace(ctx)
	if err != nil {
		requested, _ := WorkspaceFrom(ctx)
		return requested, err
	}
	if resolved == "" {
		resolved = DefaultTenant
	}
	return resolved, nil
}

// AppWorkspace resolves the workspace whose GitHub connection owns an App's
// clone token. The App's OWN tenant label wins over the caller's: a trigger
// carrying no identity (the push webhook, a deploy hook) must still resolve the
// App's real connection instead of falling back to the default workspace.
func (b *Base) AppWorkspace(ctx context.Context, a *appv1alpha1.App) string {
	if t := a.Labels[LabelTenant]; t != "" {
		return t
	}
	return b.WorkspaceOrDefault(ctx)
}

// AuthorizeApp is the single seam for a verb scoped to ONE named App (w6/m17):
// fetch it, authorize `relation` against ITS OWN workspace once, and record
// exactly one audit event (target = core.ServiceTarget(name)). It replaces the
// old Authorize(relation) + GetApp(relation, name) pair, whose independent
// caller-workspace and resource-workspace checks made effective permission the
// INTERSECTION of two unrelated workspaces' roles (w6/013): a caller who is
// admin of their OWN workspace but was invited as a viewer elsewhere could not
// operate their own service whenever the invited workspace happened to be
// their default (the oldest membership — the common case for someone who
// signed up BECAUSE they were invited, while EnsureTenant still redeemed the
// pending invite before minting their personal tenant, until w10/m1104).
// Authorize alone could only
// ever produce a false negative here: it checked the wrong workspace.
//
// 403-before-404: TestAuthzGuardsEveryVerb sweeps every verb against an empty
// fake client and expects ErrForbidden, not ErrNotFound. A missing App has no
// workspace to derive, so it is authorized against the workspace the REQUEST
// is ACTING in (callerWorkspace) — the same object the old standalone
// Authorize call used — before reporting absence; a resource that exists is
// authorized against its OWN workspace instead (resourceWorkspace), which is
// what fixes the caller-default/resource-workspace intersection bug above.
//
// name first resolves as an exact LabelAppID (the Render-compatible srv- id),
// then follows the same three-tier name lookup as GetApp (w4/m19, see
// appCandidateNames + GetApp's own doc): the acting workspace's own object name,
// the bare name (hand-applied or pre-w4/m19 CRs), then — only if neither direct
// candidate exists — every App carrying `name` as LabelServiceName, authorized
// in turn via resourceWorkspace/authorizeAndRecord so a denied candidate still
// leaves its own audit trail (consistent with the resolveErr-before-the-check
// case above) until one the caller may access is found or the search is
// exhausted. Per-candidate denial rows are capped at
// maxFallbackCandidateAudits per request, with one aggregate row past the cap
// (w4/015 — see the constant's doc for the latency/amplification rationale).
//
// A service whose delete was accepted answers ErrNotFound once the caller is
// authorized, for every verb (w8/366, see authorizeApp).
func (b *Base) AuthorizeApp(ctx context.Context, relation, name string) (*appv1alpha1.App, error) {
	return b.authorizeApp(ctx, callerVerb(ctx, verbFrameSkip), relation, name)
}

// AuthorizeAppAs is AuthorizeApp with the verb named by the caller, for a path
// that reaches the seam through a closure or a plain function, where callerVerb
// would record that frame's name ("agentsessions.RunOnce.func1"); see AuthorizeAs.
func (b *Base) AuthorizeAppAs(ctx context.Context, verb, relation, name string) (*appv1alpha1.App, error) {
	return b.authorizeApp(ctx, verb, relation, name)
}

type unseenAsMissingKey struct{}

// WithUnseenAsMissing marks ctx for a caller that must not learn of a resource
// they may not see: a by-id verb then answers a service, a Postgres, a Key
// Value or a Blueprint held where they cannot view it as one that exists
// nowhere, in place of the typed-id 403 ADR072 #8 keeps on REST and GraphQL.
// The MCP gate marks every tool call (w6/500). A resource the caller may see
// and not act on this way (a Billing member's own service, for its activity)
// stays forbidden.
func WithUnseenAsMissing(ctx context.Context) context.Context {
	return context.WithValue(ctx, unseenAsMissingKey{}, true)
}

// UnseenAsMissing reports whether WithUnseenAsMissing marked ctx.
func UnseenAsMissing(ctx context.Context) bool {
	marked, _ := ctx.Value(unseenAsMissingKey{}).(bool)
	return marked
}

// hideUnseen is refused, relation's answer on the resource target names, as a
// ctx marked by WithUnseenAsMissing answers it. view reads whether the caller
// may see the resource. For one they may not, and for one outside the
// workspace the request names, relation is asked of the acting workspace, as
// it is for a resource that exists nowhere, and absent answers a caller who
// holds it there. Each denial leaves its row: the hidden resource's own
// workspace's, then the acting one's.
func (b *Base) hideUnseen(ctx context.Context, verb, relation, target string, refused, absent error, view func() error) error {
	if !UnseenAsMissing(ctx) {
		return refused
	}
	switch {
	case errors.Is(refused, ErrNotInNamedWorkspace):
	case IsRoleRefusal(refused):
		switch hidden := view(); {
		case hidden == nil || errors.Is(hidden, ErrNotFound):
			return refused
		case !IsRoleRefusal(hidden):
			return hidden // an outage: whether the caller may see it is unknown
		}
	default:
		return refused
	}
	object, actingErr := b.callerWorkspace(ctx)
	if err := b.authorizeAndAudit(ctx, relation, object, target, verb, actingErr); err != nil {
		return err
	}
	return absent
}

// authorizeApp is the body AuthorizeApp and AuthorizeAppAs share. verb is a
// parameter, not derived here: see verbFrameSkip.
//
// An App whose deletion Kubernetes has accepted answers ErrNotFound, like a
// service that never existed, once the caller is authorized (so a forbidden
// caller still sees forbidden, and the check is no existence oracle). Every
// verb scoped to one named service goes through here, so its reads and writes
// all agree with List and with Render the moment a delete returns (w3/m81,
// w4/503, w8/366), with no per-verb check to forget.
func (b *Base) authorizeApp(ctx context.Context, verb, relation, name string) (*appv1alpha1.App, error) {
	a, err := b.resolveAuthorizedApp(ctx, verb, relation, name)
	if err != nil {
		none := missingApp(ctx, name)
		return nil, b.hideUnseen(ctx, verb, relation, ServiceTarget(name), none.name(err), none.absent, func() error {
			_, err := b.GetApp(ctx, RelCanView, name)
			return err
		})
	}
	if err := NotFoundIfDeleting(a); err != nil {
		return nil, err
	}
	return a, nil
}

// resolveAuthorizedApp resolves name to an App and authorizes relation on it;
// see AuthorizeApp.
func (b *Base) resolveAuthorizedApp(ctx context.Context, verb, relation, name string) (*appv1alpha1.App, error) {
	acting, actingErr := b.resolveWorkspace(ctx)
	if actingErr != nil {
		named, _ := WorkspaceFrom(ctx)
		if err := b.authorizeAndAudit(ctx, relation, WorkspaceObject(named), ServiceTarget(name), verb, actingErr); err != nil {
			return nil, err
		}
	}
	// Render clients address services by their typed srv- id. The App CR keeps
	// that public id in LabelAppID while metadata.Name may be tenant-prefixed,
	// so resolve the unique id before trying the name-compatible fallbacks.
	// Legacy CR names may exceed a label's length limit. Skip only the label
	// lookups for empty or invalid values; direct name resolution and authz still apply.
	validLabel := validLabelLookupValue(name)
	var byID appv1alpha1.AppList
	if validLabel {
		if err := b.listAppsByID(ctx, name, &byID); err != nil {
			return nil, err
		}
		byID.Items = serviceAppsFor(ctx, byID.Items)
	}
	preferOwnWorkspaceNamespace(byID.Items)
	if len(byID.Items) > 0 {
		var lastErr error
		for i := range byID.Items {
			object, resolveErr := b.resourceWorkspaceFor(ctx, acting, actingErr, byID.Items[i].Labels)
			if err := b.authorizeAndAudit(ctx, relation, object, canonicalAppTarget(&byID.Items[i]), verb, resolveErr); err == nil {
				return &byID.Items[i], nil
			} else {
				lastErr = err
			}
		}
		return nil, lastErr
	}
	if shown, err := b.appByDisplayedName(ctx, acting, name); err != nil {
		return nil, err
	} else if shown != nil {
		object, resolveErr := b.resourceWorkspaceFor(ctx, acting, actingErr, shown.Labels)
		if err := b.authorizeAndAudit(ctx, relation, object, canonicalAppTarget(shown), verb, resolveErr); err != nil {
			if _, named := WorkspaceFrom(ctx); !named && shown.Labels[LabelTenant] != acting && errors.Is(err, ErrForbidden) {
				if err := b.authorizeAndAudit(ctx, relation, WorkspaceObject(acting), ServiceTarget(name), verb, nil); err != nil {
					return nil, err
				}
				return nil, ErrNotFound
			}
			return nil, err
		}
		return shown, nil
	}
	var a appv1alpha1.App
	for _, candidate := range appCandidateNames(acting, name) {
		if !validCRLookupName(candidate) {
			continue // client-go rejects empty or invalid path segment names before reaching the apiserver
		}
		getErr := notServiceAppFor(ctx, b.Client.Get(ctx, client.ObjectKey{Namespace: b.AppNamespace(acting), Name: candidate}, &a), &a)
		if getErr == nil {
			found, err := b.LiveSuccessor(ctx, acting, name, &a)
			if err != nil {
				return nil, err
			}
			object, resolveErr := b.resourceWorkspaceFor(ctx, acting, actingErr, found.Labels)
			if err := b.authorizeAndAudit(ctx, relation, object, canonicalAppTarget(found), verb, resolveErr); err != nil {
				return nil, err
			}
			if err := b.refuseAmbiguousName(ctx, name, found); err != nil {
				return nil, err
			}
			return found, nil
		}
		if !apierrors.IsNotFound(getErr) {
			return nil, getErr
		}
	}
	if acting != "" && validLabel {
		var list appv1alpha1.AppList
		opts := []client.ListOption{client.MatchingLabels{LabelServiceName: name}}
		if _, named := WorkspaceFrom(ctx); named {
			opts = append(opts, client.InNamespace(b.AppNamespace(acting)), client.MatchingLabels{LabelTenant: acting})
		}
		if err := b.Client.List(ctx, &list, opts...); err != nil {
			return nil, err
		}
		list.Items = preferLive(serviceAppsFor(ctx, list.Items))
		// Every colliding candidate is a distinct authorization decision, but
		// individually auditing an unbounded number of them would let one GET
		// against a common colliding name serialize one synchronous audit
		// write (bounded by auditRecordTimeout EACH) per tenant sharing it
		// (w4/015, a concern since w4/m20/t001 widened denied-READ recording
		// to this loop). So: the first maxFallbackCandidateAudits denials
		// record per-candidate as before; the remainder are still fully
		// checked but unrecorded, and ONE aggregate denial row against the
		// caller's own workspace marks that the probe went past the cap. An
		// allowed candidate always records per the normal relation rules
		// regardless of position (authorizeAndRecord).
		//
		// BatchCheck assessment (w4/m30/t003, verify-first): NOT adopted. This
		// loop's per-candidate cost was two round trips each — the
		// Workspace.Tenant store query resourceWorkspaceFor now hoists above the
		// loop (this milestone), and one OpenFGA checkAuthz call. Only the
		// latter is a genuine per-candidate OpenFGA decision (distinct
		// resource objects, not redundant), and core.Checker's single
		// Check(ctx, relation, object) method is satisfied by fakes across
		// every feature's test suite — widening it to a batch shape would
		// ripple through the whole authz surface to save HTTP round trips on
		// a denial-path-only, name-collision-only fallback that already
		// short-circuits on the first ALLOWED candidate (the common case: a
		// caller collides with exactly one workspace they belong to) and
		// already bounds its audit-write amplification via
		// maxFallbackCandidateAudits. Revisit only if collision-heavy tenants
		// make this loop's OpenFGA round-trip count a measured latency
		// problem — it is not one today.
		var lastErr error
		denied := 0
		for i := range list.Items {
			object, resolveErr := b.resourceWorkspaceFor(ctx, acting, actingErr, list.Items[i].Labels)
			record := denied < maxFallbackCandidateAudits
			if err := b.authorizeAndRecord(ctx, relation, object, canonicalAppTarget(&list.Items[i]), verb, resolveErr, record, nil); err == nil {
				if err := b.refuseAmbiguousName(ctx, name, &list.Items[i]); err != nil {
					return nil, err
				}
				return &list.Items[i], nil
			} else {
				lastErr = err
				denied++
			}
		}
		if lastErr != nil {
			if denied > maxFallbackCandidateAudits && auditsDenial(relation) {
				// acting was already resolved above (and is non-empty in this
				// branch) — no need for callerWorkspace's second store round-trip
				// on what is already the worst-case-latency path.
				b.emit(ctx, verb, relation, WorkspaceObject(acting), ServiceTarget(name), lastErr)
			}
			if !errors.Is(lastErr, ErrForbidden) {
				return nil, lastErr // an authz outage is not absence — fail closed
			}
			// codex round-7 F8: every workspace running an App with this NAME
			// denied the caller. A name says what a workspace runs, so this tier
			// collapses to the absent-resource answer — authorize against the
			// acting workspace (already resolved above; no second store
			// round-trip on the worst-case path, w4/m30/t003), then ErrNotFound —
			// and a by-name probe cannot distinguish "a foreign workspace runs
			// `web`" from "nobody does". The per-candidate denial rows above keep
			// the forensic trail. The typed-id and direct-candidate tiers above
			// keep their 403 (see GetApp's doc).
			if err := b.authorizeAndAudit(ctx, relation, WorkspaceObject(acting), ServiceTarget(name), verb, nil); err != nil {
				return nil, err
			}
			return nil, ErrNotFound
		}
	}
	object, resolveErr := b.callerWorkspace(ctx)
	if err := b.authorizeAndAudit(ctx, relation, object, ServiceTarget(name), verb, resolveErr); err != nil {
		return nil, err
	}
	return nil, ErrNotFound
}

// appByDisplayedName resolves a by-NAME argument against the name each
// visible service is SHOWN as (w8/m47): its display name when
// renamed, else its creation name. Every list, the dashboard and the CLI show
// that name, but resolution used to match only the hidden creation name, so
// after two services swapped names `bex deploys list a` answered with the
// service listed as `b`. One match wins; none falls through to the
// creation-name lookups (an old name keeps working until another service is
// shown under it); more than one — duplicates that predate the rename
// uniqueness rule — is refused with every id rather than guessed.
func (b *Base) appByDisplayedName(ctx context.Context, acting, name string) (*appv1alpha1.App, error) {
	if acting == "" || name == "" {
		return nil, nil
	}
	var list appv1alpha1.AppList
	_, named := WorkspaceFrom(ctx)
	identity, identified := IdentityFrom(ctx)
	global := !named && identified && b.Workspace != nil
	var opts []client.ListOption
	if !global {
		opts = []client.ListOption{client.InNamespace(b.AppNamespace(acting)), client.MatchingLabels{LabelTenant: acting}}
	} else if b.MemberWorkspaceIDs != nil {
		memberIDs, err := b.MemberWorkspaceIDs(ctx, identity)
		if err != nil {
			return nil, ErrAuthzUnavailable
		}
		if len(memberIDs) == 0 {
			return nil, nil
		}
		members, err := labels.NewRequirement(LabelTenant, selection.In, memberIDs)
		if err != nil {
			return nil, err
		}
		opts = []client.ListOption{client.MatchingLabelsSelector{Selector: labels.NewSelector().Add(*members)}}
	}
	if err := b.Client.List(ctx, &list, opts...); err != nil {
		return nil, err
	}
	list.Items = serviceAppsFor(ctx, list.Items)
	candidates := list.Items[:0]
	for _, a := range list.Items {
		if DisplayedAppName(&a) == name {
			candidates = append(candidates, a)
		}
	}
	candidates = preferLive(candidates)
	preferOwnWorkspaceNamespace(candidates)
	var matches []*appv1alpha1.App
	visible := map[string]bool{}
	seen := map[string]bool{}
	for i := range candidates {
		a := &candidates[i]
		tenant := a.Labels[LabelTenant]
		if global && tenant != acting {
			if tenant == "" {
				continue
			}
			allowed, checked := visible[tenant]
			if !checked {
				err := b.checkWorkspaceAccess(ctx, RelCanView, tenant)
				if err != nil && !errors.Is(err, ErrForbidden) {
					return nil, err
				}
				allowed = err == nil
				visible[tenant] = allowed
			}
			if !allowed {
				continue
			}
		}
		// A namespace migration may temporarily leave two CRs for one public id.
		key := tenant + "/" + AppPublicID(a)
		if !seen[key] {
			matches = append(matches, a)
			seen[key] = true
		}
	}
	switch len(matches) {
	case 0:
		return nil, nil
	case 1:
		return matches[0], nil
	}
	ids := make([]string, len(matches))
	for i, m := range matches {
		ids[i] = AppPublicID(m)
	}
	return nil, NewConflictError("SERVICE_NAME_AMBIGUOUS",
		fmt.Sprintf("several visible services are named %q (%s); select a workspace or address it by id", name, strings.Join(ids, ", ")),
		map[string]any{"name": name, "serviceIds": ids})
}

// DisplayedAppName is the name a service is shown as, Render's service name:
// spec.displayName when set, else its creation name (AppPublicName).
func DisplayedAppName(a *appv1alpha1.App) string {
	if a.Spec.DisplayName != "" {
		return a.Spec.DisplayName
	}
	return AppPublicName(a)
}

// refuseAmbiguousName is the by-NAME guard for a caller who named no workspace
// (w8/m45). Names are a bex extension on these paths — Render accepts only srv-
// ids — and they are unique only within a workspace, while the pinned CLI sends
// no workspace on by-path verbs. The resolver above prefers the caller's
// DEFAULT workspace, then any workspace, so with a same-named service in two of
// the caller's workspaces a restart typed while another workspace was selected
// hit the default workspace's service. When another workspace the caller can
// view runs a service by this name, the name is refused with every candidate's
// id instead of silently picking one. Candidates the caller cannot view stay
// invisible, like the all-denied sweep's ErrNotFound; a membership or authz
// outage fails closed rather than resolving.
func (b *Base) refuseAmbiguousName(ctx context.Context, name string, chosen *appv1alpha1.App) error {
	if _, named := WorkspaceFrom(ctx); named || b.Workspace == nil {
		return nil
	}
	if _, ok := IdentityFrom(ctx); !ok || !validLabelLookupValue(name) {
		return nil
	}
	var list appv1alpha1.AppList
	if err := b.Client.List(ctx, &list, client.MatchingLabels{LabelServiceName: name}); err != nil {
		return err
	}
	list.Items = serviceAppsFor(ctx, list.Items)
	ids := []string{AppPublicID(chosen)}
	for i := range list.Items {
		other := &list.Items[i]
		tenant := other.Labels[LabelTenant]
		if (other.Namespace == chosen.Namespace && other.Name == chosen.Name) || tenant == "" || tenant == chosen.Labels[LabelTenant] {
			continue
		}
		if err := b.checkWorkspaceAccess(ctx, RelCanView, tenant); err != nil {
			if errors.Is(err, ErrForbidden) {
				continue
			}
			return err
		}
		ids = append(ids, AppPublicID(other))
	}
	if len(ids) == 1 {
		return nil
	}
	return NewConflictError("SERVICE_NAME_AMBIGUOUS",
		fmt.Sprintf("service name %q exists in several of your workspaces (%s); address it by id", name, strings.Join(ids, ", ")),
		map[string]any{"name": name, "serviceIds": ids})
}

// AppPublicID is an App's srv- id, falling back to the CR name for a legacy
// App that predates the id label.
func AppPublicID(a *appv1alpha1.App) string {
	if id := a.Labels[LabelAppID]; id != "" {
		return id
	}
	return a.Name
}

// AppPublicName is an App's workspace-scoped name — LabelServiceName when the
// create path stamped one (w4/m19), else the CR's own object name (a
// hand-applied or pre-migration App, whose object name still IS its public
// name).
func AppPublicName(a *appv1alpha1.App) string {
	if n := a.Labels[LabelServiceName]; n != "" {
		return n
	}
	return a.Name
}

// missingPostgres and missingKeyValue are what a datastore lookup answers when
// it finds none (AuthorizeDatabase, AuthorizeKeyValue).
var (
	missingPostgres = missingKind("Postgres")
	missingKeyValue = missingKind("Key Value")
)

// NotFoundIfDeleting implements the m81/m35 read contract for any CR whose
// deletion Kubernetes has accepted (a stamped DeletionTimestamp): every by-id
// tenant read reports it as absent — the not-found its own lookup answers,
// indistinguishable from a resource that never existed — so detail surfaces
// agree with List and with Render's GET 404. Applied to Apps (w3/m81) and
// Database/KeyValue (w8/m35). AuthorizeApp applies it to every App verb
// (w8/366). A Database or KeyValue verb calls it after Authorize*, reads and
// tenant writes alike; only the project and environment placement fan-outs,
// which must still clear a departing datastore's labels, skip it.
func NotFoundIfDeleting(obj client.Object) error {
	if obj == nil {
		return nil
	}
	ts := obj.GetDeletionTimestamp()
	if ts == nil || ts.IsZero() {
		return nil
	}
	switch o := obj.(type) {
	case *appv1alpha1.App:
		if IsBuildSource(o) {
			return missingBuildSource.absent
		}
		return ErrServiceNotFound
	case *appv1alpha1.Database:
		return missingPostgres.absent
	case *appv1alpha1.KeyValue:
		return missingKeyValue.absent
	}
	return ErrNotFound
}

// RereadApp refreshes a from the API server. An App at a's name with another
// UID, a's namesake after a delete and recreate, answers ErrServiceReplaced and
// leaves a as it was: a write aimed at a never lands on it (w5/157).
func RereadApp(ctx context.Context, cl client.Client, a *appv1alpha1.App) error {
	live := &appv1alpha1.App{}
	if err := cl.Get(ctx, client.ObjectKeyFromObject(a), live); err != nil {
		return err
	}
	if live.UID != a.UID {
		return ErrServiceReplaced
	}
	*a = *live
	return nil
}

// canonicalAppTarget binds managed audit writes to the fetched service even if
// its name is reused before the audit insert completes. Hand-applied CRs have
// no control-plane id and retain the namespace-unique name fallback.
func canonicalAppTarget(a *appv1alpha1.App) string {
	return ServiceTarget(AppPublicID(a))
}

// AuthorizeDatabase is AuthorizeApp for a managed Postgres Database — same
// single seam, same 403-before-404 fallback, same resource-workspace gate. See
// AuthorizeApp's doc for the design; the two are siblings because Database (and
// KeyValue, below) carry the same core.LabelTenant contract as an App.
func (b *Base) AuthorizeDatabase(ctx context.Context, relation, name string) (*appv1alpha1.Database, error) {
	return authorizeDatastore(b, ctx, missingPostgres, relation, DatabaseTarget(name), callerVerb(ctx, verbFrameSkip),
		func(ctx context.Context) (*appv1alpha1.Database, error) { return b.findDatabase(ctx, name) })
}

// AuthorizeDatabaseAs is AuthorizeDatabase with the verb named by the caller;
// see AuthorizeAppAs.
func (b *Base) AuthorizeDatabaseAs(ctx context.Context, verb, relation, name string) (*appv1alpha1.Database, error) {
	return authorizeDatastore(b, ctx, missingPostgres, relation, DatabaseTarget(name), verb,
		func(ctx context.Context) (*appv1alpha1.Database, error) { return b.findDatabase(ctx, name) })
}

// AuthorizeKeyValue is AuthorizeApp for a managed KeyValue — see AuthorizeApp
// and AuthorizeDatabase.
func (b *Base) AuthorizeKeyValue(ctx context.Context, relation, name string) (*appv1alpha1.KeyValue, error) {
	return authorizeDatastore(b, ctx, missingKeyValue, relation, KeyValueTarget(name), callerVerb(ctx, verbFrameSkip),
		func(ctx context.Context) (*appv1alpha1.KeyValue, error) { return b.findKeyValue(ctx, name) })
}

// AuthorizeKeyValueAs is AuthorizeKeyValue with the verb named by the caller;
// see AuthorizeAppAs.
func (b *Base) AuthorizeKeyValueAs(ctx context.Context, verb, relation, name string) (*appv1alpha1.KeyValue, error) {
	return authorizeDatastore(b, ctx, missingKeyValue, relation, KeyValueTarget(name), verb,
		func(ctx context.Context) (*appv1alpha1.KeyValue, error) { return b.findKeyValue(ctx, name) })
}

// authorizeDatastore is the authorization POLICY the two datastore seams share,
// held in one place so it cannot drift between them: authorize a miss against
// the CALLER's workspace and only then report absence (403-before-404), and
// authorize a hit against the RESOURCE's own workspace (the w6/m17 fix — see
// AuthorizeApp). Both arms record exactly one audit event against target.
//
// It is one function rather than two copies because every line of it is a
// security decision: a copy that authorized the not-found arm against the
// resource's workspace would leak existence, and one that authorized the found
// arm against the caller's would reintroduce the two-workspace intersection
// bug. Neither mistake fails to compile, and neither is visible in a diff of
// the sibling alone. find, target, none, and the returned type are the only
// things that legitimately differ, so they are the only things passed in.
//
// find must return a non-nil object whenever it returns a nil error (both
// finders do): the hit arm reads the object's labels to decide WHICH workspace
// authorizes, so a (nil, nil) result would be an unauthorized read, not a
// missing one. It panics rather than silently falling back — the same property
// the inlined `d.Labels` had before the fold.
//
// verb is a parameter, not derived here: see verbFrameSkip.
func authorizeDatastore[PT client.Object](b *Base, ctx context.Context, none missing, relation, target, verb string,
	find func(context.Context) (PT, error)) (PT, error) {
	var zero PT
	// Resolve the acting workspace ONCE for the whole seam. find resolves it to
	// pick namespace candidates and the arms below resolve it again to decide
	// which workspace authorizes; same ctx, same answer, but the tenant resolver
	// deliberately does not cache NEGATIVES, so an unbound machine caller
	// otherwise pays two identical TenantForIdentity queries on every managed
	// Postgres/KeyValue request. Memoizing (rather than threading the value)
	// keeps callerWorkspace/resourceWorkspace on their normal paths — the
	// GetApp precedent, w4/027.
	ctx, _, _ = b.resolveWorkspaceMemo(ctx)
	obj, getErr := find(ctx)
	if apierrors.IsNotFound(getErr) {
		object, resolveErr := b.callerWorkspace(ctx)
		if err := b.authorizeAndAudit(ctx, relation, object, target, verb, resolveErr); err != nil {
			return zero, err
		}
		return zero, none.absent
	}
	if getErr != nil {
		return zero, getErr
	}
	object, resolveErr := b.resourceWorkspace(ctx, obj.GetLabels())
	if err := b.authorizeAndAudit(ctx, relation, object, target, verb, resolveErr); err != nil {
		return zero, b.hideUnseen(ctx, verb, relation, target, none.name(err), none.absent, func() error {
			return b.AuthorizeLabeled(ctx, RelCanView, obj.GetLabels())
		})
	}
	return obj, nil
}

// findDatabase locates a Database CR by its (globally unique) name without
// assuming which namespace it lives in — the acting workspace's own namespace
// first, then the shared apps namespace, then a cluster-wide sweep for the
// cross-workspace case a multi-workspace member can legitimately reach.
//
// The sweep is last, not first: it is the only unindexed read here, and the two
// direct candidates answer every request except an explicit cross-workspace
// one. This is the same shape AuthorizeApp uses (direct candidates, then a
// cluster-wide fallback), for the same reason.
//
// Returns a NotFound error when no CR matches, so callers keep their existing
// 403-before-404 handling unchanged.
func (b *Base) findDatabase(ctx context.Context, name string) (*appv1alpha1.Database, error) {
	// A read replica's id names no Database (SplitReadReplicaID): answer it
	// without the cluster-wide list, which every verb a replica id cannot
	// address would otherwise pay before its 404 (w5/m1055).
	if _, _, replica := SplitReadReplicaID(name); replica || !validCRLookupName(name) {
		return nil, notFoundFor("databases", name)
	}
	var d appv1alpha1.Database
	found, err := b.getInDatastoreNamespaces(ctx, name, &d)
	if err != nil {
		return nil, err
	}
	if found {
		return &d, nil
	}
	var list appv1alpha1.DatabaseList
	if err := b.Client.List(ctx, &list); err != nil {
		return nil, err
	}
	for i := range list.Items {
		if list.Items[i].Name == name {
			return &list.Items[i], nil
		}
	}
	return nil, notFoundFor("databases", name)
}

// findKeyValue is findDatabase for a managed KeyValue — see its doc.
func (b *Base) findKeyValue(ctx context.Context, name string) (*appv1alpha1.KeyValue, error) {
	if !validCRLookupName(name) {
		return nil, notFoundFor("keyvalues", name)
	}
	var kv appv1alpha1.KeyValue
	found, err := b.getInDatastoreNamespaces(ctx, name, &kv)
	if err != nil {
		return nil, err
	}
	if found {
		return &kv, nil
	}
	var list appv1alpha1.KeyValueList
	if err := b.Client.List(ctx, &list); err != nil {
		return nil, err
	}
	for i := range list.Items {
		if list.Items[i].Name == name {
			return &list.Items[i], nil
		}
	}
	return nil, notFoundFor("keyvalues", name)
}

// getInDatastoreNamespaces is the direct-candidate half of findDatabase and
// findKeyValue: try name in each namespace a datastore may live in (the acting
// workspace's own, then the shared apps namespace), reporting found=false only
// once every candidate came back NotFound. A non-NotFound error stops the
// sweep — an unreachable API server is not an absent resource.
//
// The cluster-wide sweep stays in each caller: it needs the typed List, and
// keeping it there is what makes the "indexed reads first, unindexed sweep
// last" ordering visible at the call site where the cost lives.
func (b *Base) getInDatastoreNamespaces(ctx context.Context, name string, out client.Object) (bool, error) {
	if !validCRLookupName(name) {
		return false, nil // not a name any object can carry (w4/482, w34-routine/021): absent, as AuthorizeApp treats it
	}
	acting, _ := b.resolveWorkspace(ctx)
	for _, ns := range b.DatastoreNamespaces(acting) {
		err := b.Client.Get(ctx, client.ObjectKey{Namespace: ns, Name: name}, out)
		if err == nil {
			return true, nil
		}
		if !apierrors.IsNotFound(err) {
			return false, err
		}
	}
	return false, nil
}

// notFoundFor builds the apierrors NotFound the direct Get would have returned,
// so a caller's apierrors.IsNotFound check behaves identically whether the miss
// came from a Get or from the cluster-wide sweep.
func notFoundFor(resource, name string) error {
	return apierrors.NewNotFound(appv1alpha1.SchemeGroupVersion.WithResource(resource).GroupResource(), name)
}

// resourceWorkspace is the (object, err) pair AuthorizeApp/AuthorizeDatabase/
// AuthorizeKeyValue authorize a FOUND resource against — the resource-side
// counterpart of callerWorkspace, called only once the fetch succeeds (a
// missing resource has no labels to read, so those call sites use
// callerWorkspace directly instead — its own fallback for "no workspace
// resolves" is exactly the object a missing resource should be checked
// against too, so there is nothing left for this function to add there).
//
//   - The caller named a workspace it is not a member of => the refusal from
//     resolveWorkspace, against the workspace it ASKED for (matches
//     callerWorkspace's own error branch).
//   - The caller named a workspace it belongs to, and the resource lives in
//     another => ErrNotInNamedWorkspace (a 404), recorded as a denial against
//     the named workspace without a relation check there: naming W scopes the
//     request, so "not in W" is the answer every by-id family gives (ADR072's
//     by-id matrix, w5/086).
//   - No workspace resolves (store off, or an unbound/identity-less caller)
//     => the DEFAULT workspace fallback — the same single check a standalone
//     Authorize call would have made; there is nothing resource-specific to
//     gate on in this mode.
//   - The resource carries no owner label at all, but the request resolved to
//     a real workspace => ErrForbidden: it belongs to no one, so it is
//     nobody's cross-workspace read either.
//   - The resource's owner IS the acting workspace => allowed, checked
//     directly (no more "trust the verb already checked" shortcut — this seam
//     IS the verb's only check now).
//   - The resource's owner is ANOTHER of the caller's workspaces => allowed
//     only if the caller is first a MEMBER there (requireMember) and `relation`
//     also holds there — an admin of A who is merely a viewer of B still
//     cannot operate B's resource by naming it.
func (b *Base) resourceWorkspace(ctx context.Context, labels map[string]string) (string, error) {
	acting, err := b.resolveWorkspace(ctx)
	return b.resourceWorkspaceFor(ctx, acting, err, labels)
}

// resourceWorkspaceFor is resourceWorkspace's body, taking the acting
// workspace (and its resolution error) as already-computed inputs rather than
// calling resolveWorkspace itself. resolveWorkspace is ctx-dependent only —
// same ctx, same result — so a caller resolving it once (e.g. AuthorizeApp's
// three candidate-collision loops, each evaluating a distinct App against the
// SAME acting workspace) and passing it into every iteration avoids N
// identical Workspace.Tenant store queries for N candidates (w4/m30).
// resourceWorkspace above remains the single-shot entry point for call sites
// with nothing to hoist; the datastore seams reach it through resourceWorkspace
// but pay only one resolution, because authorizeDatastore memoizes the acting
// workspace into the ctx first.
func (b *Base) resourceWorkspaceFor(ctx context.Context, acting string, actingErr error, labels map[string]string) (string, error) {
	if actingErr != nil {
		named, _ := WorkspaceFrom(ctx)
		return WorkspaceObject(named), actingErr
	}
	if acting == "" {
		return DefaultWorkspace, nil
	}
	owner := labels[LabelTenant]
	if named, explicit := WorkspaceFrom(ctx); explicit && owner != "" && owner != named {
		return WorkspaceObject(named), ErrNotInNamedWorkspace
	}
	switch {
	case owner == "":
		return WorkspaceObject(acting), ErrForbidden
	case owner == acting:
		return WorkspaceObject(acting), nil
	default:
		id, _ := IdentityFrom(ctx) // present: only a resolved workspace reaches here
		if merr := b.requireMember(ctx, id, owner); merr != nil {
			return WorkspaceObject(owner), merr
		}
		return WorkspaceObject(owner), nil
	}
}

// CRName is the collision-free App CR object name for a store-managed app:
// "<tenant>-<name>" (w4/m19). All tenants' Apps share one namespace
// (BEX_API_NAMESPACE), so two tenants both naming a service "web" need
// distinct k8s object names — this is that scheme, computed the same way by
// both the apps feature's create path and store's projector (reconciler.go's
// own CRName delegates here) so a row is never independently re-created under
// a different name by whichever side reconciles it first.
func CRName(tenant, name string) string { return tenant + "-" + name }

// validCRLookupName reports whether name can be passed to client-go's Get
// without failing client-side path validation. IsValidPathSegmentName allows
// "", which client-go rejects with "resource name may not be empty".
func validCRLookupName(name string) bool {
	return name != "" && len(pathvalidation.IsValidPathSegmentName(name)) == 0
}

// validLabelLookupValue reports whether name is a non-empty valid Kubernetes
// label value suitable for MatchingLabels lookups (IsValidLabelValue allows
// "", which would match empty-valued labels instead of skipping).
func validLabelLookupValue(name string) bool {
	return name != "" && len(validation.IsValidLabelValue(name)) == 0
}

// appCandidateNames lists the direct object names an App might be stored
// under (w4/m19), tried in order: CRName(acting, name) — a store-managed App
// created after this scheme shipped — then the bare name — a hand-applied CR
// or one projected before the scheme existed (never renamed in place). acting
// == "" (store off, no identity) skips the prefixed candidate entirely, byte-
// identical to before this milestone. Shared by GetApp and AuthorizeApp so
// the two can't drift on how a name resolves to an object.
func appCandidateNames(acting, name string) []string {
	if name == "" {
		return nil
	}
	if acting == "" {
		return []string{name}
	}
	return []string{CRName(acting, name), name}
}

// preferLive drops Apps being deleted when a live App is among items: a
// service re-created under a just-deleted one's name runs beside the old App
// until that teardown ends, and only the live one answers to the name
// (w2/m365). With no live App, items are returned as they are.
func preferLive(items []appv1alpha1.App) []appv1alpha1.App {
	var live []appv1alpha1.App
	for _, a := range items {
		if a.DeletionTimestamp.IsZero() {
			live = append(live, a)
		}
	}
	if len(live) == 0 {
		return items
	}
	return live
}

// LiveSuccessor returns the live App a re-created service runs as when a,
// found under the name's CRName, is the deleted predecessor still tearing
// down (w2/m365); otherwise a itself.
func (b *Base) LiveSuccessor(ctx context.Context, acting, name string, a *appv1alpha1.App) (*appv1alpha1.App, error) {
	if a.DeletionTimestamp.IsZero() || !validLabelLookupValue(name) {
		return a, nil
	}
	labels := client.MatchingLabels{LabelServiceName: name}
	if acting != "" {
		labels[LabelTenant] = acting
	}
	var list appv1alpha1.AppList
	if err := b.Client.List(ctx, &list, client.InNamespace(b.AppNamespace(acting)), labels); err != nil {
		return nil, err
	}
	for _, other := range serviceAppsFor(ctx, list.Items) {
		// Unbound, only another unbound App succeeds it.
		if other.DeletionTimestamp.IsZero() && other.Labels[LabelTenant] == acting {
			return &other, nil
		}
	}
	return a, nil
}

// GetApp fetches one App by typed service id or name, mapping absence to
// ErrServiceNotFound, and gates it on `relation` — the SAME relation the
// calling verb just authorized. Shared by the apps/logs/metrics/secrets/deploys/events/
// envgroups services — each needs "does this App exist / read its status"
// without reimplementing the not-found mapping, and each inherits the
// cross-workspace gate from this one fetch (a caller who knows an App name must
// not read its logs, metrics, or secrets just because apps.Service alone learned
// to check).
//
// An exact LabelAppID match is tried first. Otherwise name is resolved against
// TWO candidate object names (w4/m19): CRName(acting workspace, name) first,
// then the bare name. A store-managed App created
// after this scheme shipped is object-named the first way, so its own
// workspace's caller finds it on the first try — including at create time,
// which is what lets two workspaces both claim "web" without one shadowing
// the other. The bare-name fallback covers hand-applied CRs and any
// store-managed App projected before this scheme (never renamed in place —
// k8s objects can't be renamed; new creates alone adopt CRName). A caller with
// no resolvable acting workspace (store off, no identity) tries only the bare
// name — byte-identical to before this milestone.
//
// The gate authorizes against the App's OWN workspace, not the caller's default
// one (w6/m14) — Render's model, where a resource's permissions come from the
// owner it belongs to. That matters because a caller belongs to MANY workspaces
// and may hold a different role in each:
//
//   - The App is in the workspace the request acts in (named, or the caller's
//     default) => allowed; the verb's own Authorize already checked `relation`
//     there. This is the ordinary path.
//   - The App is in ANOTHER of the caller's workspaces => allowed only if
//     `relation` also holds THERE. Before w6/m14 this was a flat ErrForbidden,
//     which 403'd an owner reading their own App whenever the implicit
//     resolution happened to pick their other workspace (w6/m11, live). Checking
//     the relation — rather than mere membership — is what makes lifting that
//     403 safe: an admin of A who is only a viewer of B still cannot delete B's
//     App by naming it, because can_create does not hold for them in B.
//   - The App is in a workspace the caller has no relation on => ErrForbidden,
//     not ErrNotFound — "not yours," not "doesn't exist." The typed-id tier
//     answers so although an id is no secret (ADR020): the 403 says that the
//     id exists and nothing else, and it tells a member of two workspaces that
//     their access was the problem. The direct candidates are read in the
//     acting workspace's own namespace, so theirs says nothing about another's.
//     The by-NAME label sweep instead collapses an all-denied probe to
//     ErrNotFound (codex round-7 F8): a name like "web" says what a foreign
//     workspace runs, and that oracle is worth closing.
//
// A no-identity caller (the git webhook's HMAC-authenticated redeploy, which
// carries no core.Identity) and the store-off mode skip the gate — neither has a
// workspace to check against, byte-identical to before.
//
// Neither direct candidate is guaranteed to find an App in ANOTHER of the
// caller's workspaces (w4/m19): since two workspaces may now legitimately
// share a name, that App's object name is prefixed with ITS OWN tenant, not
// the acting one. So a third, final step lists every App carrying `name` as
// its LabelServiceName and authorizes each in turn, returning the first the
// caller may access — this is what still lets an owner reach her OTHER
// workspace's App by bare name with no explicit selection (w6/m11's
// guarantee), without that search ever widening what a CREATE considers a
// duplicate (Service.create scopes its own probe to the target workspace
// directly, never through GetApp, for exactly that reason).
func (b *Base) GetApp(ctx context.Context, relation, name string) (*appv1alpha1.App, error) {
	a, err := b.getApp(ctx, relation, name)
	if err != nil {
		return nil, missingApp(ctx, name).name(err)
	}
	return a, nil
}

func (b *Base) getApp(ctx context.Context, relation, name string) (*appv1alpha1.App, error) {
	ctx, acting, err := b.resolveWorkspaceMemo(ctx)
	if err != nil {
		return nil, err
	}
	// Prefer an exact public id match. Name lookup remains below for backwards
	// compatibility with bex-native callers and hand-applied legacy CRs.
	validLabel := validLabelLookupValue(name)
	var byID appv1alpha1.AppList
	if validLabel {
		if err := b.listAppsByID(ctx, name, &byID); err != nil {
			return nil, err
		}
		byID.Items = serviceAppsFor(ctx, byID.Items)
	}
	preferOwnWorkspaceNamespace(byID.Items)
	if len(byID.Items) > 0 {
		lastErr := error(ErrNotFound)
		for i := range byID.Items {
			if err := b.AuthorizeLabeled(ctx, relation, byID.Items[i].Labels); err == nil {
				return &byID.Items[i], nil
			} else {
				lastErr = err
			}
		}
		return nil, lastErr
	}
	if shown, err := b.appByDisplayedName(ctx, acting, name); err != nil {
		return nil, err
	} else if shown != nil {
		if err := b.AuthorizeLabeled(ctx, relation, shown.Labels); err != nil {
			if _, named := WorkspaceFrom(ctx); !named && shown.Labels[LabelTenant] != acting && errors.Is(err, ErrForbidden) {
				return nil, ErrNotFound
			}
			return nil, err
		}
		return shown, nil
	}
	var a appv1alpha1.App
	for _, candidate := range appCandidateNames(acting, name) {
		if !validCRLookupName(candidate) {
			continue
		}
		err := notServiceAppFor(ctx, b.Client.Get(ctx, client.ObjectKey{Namespace: b.AppNamespace(acting), Name: candidate}, &a), &a)
		if err == nil {
			found, err := b.LiveSuccessor(ctx, acting, name, &a)
			if err != nil {
				return nil, err
			}
			if err := b.AuthorizeLabeled(ctx, relation, found.Labels); err != nil {
				return nil, err
			}
			if err := b.refuseAmbiguousName(ctx, name, found); err != nil {
				return nil, err
			}
			return found, nil
		}
		if !apierrors.IsNotFound(err) {
			return nil, err
		}
	}
	if acting == "" || !validLabel {
		return nil, ErrNotFound
	}
	var list appv1alpha1.AppList
	opts := []client.ListOption{client.MatchingLabels{LabelServiceName: name}}
	if _, named := WorkspaceFrom(ctx); named {
		opts = append(opts, client.InNamespace(b.AppNamespace(acting)), client.MatchingLabels{LabelTenant: acting})
	}
	if err := b.Client.List(ctx, &list, opts...); err != nil {
		return nil, err
	}
	list.Items = preferLive(serviceAppsFor(ctx, list.Items))
	lastErr := error(ErrNotFound)
	for i := range list.Items {
		if err := b.AuthorizeLabeled(ctx, relation, list.Items[i].Labels); err == nil {
			if err := b.refuseAmbiguousName(ctx, name, &list.Items[i]); err != nil {
				return nil, err
			}
			return &list.Items[i], nil
		} else {
			lastErr = err
		}
	}
	// codex round-7 F8: an all-denied by-NAME sweep collapses to ErrNotFound —
	// a name says what a workspace runs, and that is not an answer a
	// cross-tenant probe deserves (AuthorizeApp's fallback does the same).
	// Anything that is not a plain denial (an authz outage) stays a
	// distinct error so the caller fails closed.
	if errors.Is(lastErr, ErrForbidden) {
		return nil, ErrNotFound
	}
	return nil, lastErr
}

// AuthorizeLabeled is the cross-workspace gate for any tenant-labeled resource
// the caller reached BY NAME — an App (GetApp, above), a Database, a KeyValue.
// It is the one rule, in one place, so a feature cannot fetch its own CRs
// through a bare client.Get and quietly skip the workspace check that the App's
// shared fetch has always applied (postgres/keyvalue did exactly that until
// w6/m14: `GET /v1/postgres/{name}` authorized can_view against the CALLER's
// workspace and then returned whatever Database bore that name — another
// workspace's connection string included).
//
// The rule, given the resource's labels and the relation the calling verb just
// authorized:
//
//   - No workspace resolves (store off, the HMAC webhook's identity-less
//     redeploy, an unbound machine key, the bootstrap) => no gate, as before.
//   - The resource is in the workspace the request acts in => allowed; the verb's
//     own Authorize already checked `relation` there.
//   - The resource is in ANOTHER of the caller's workspaces => allowed only if
//     `relation` also holds THERE (checkWorkspaceAccess). This is what lets an
//     owner reach their second workspace's resources without a 403 (w6/m11) while
//     an admin of A who is merely a viewer of B still cannot delete B's.
//   - The resource carries no workspace at all (a hand-applied CR) => ErrForbidden
//     for any store-resolved caller: it belongs to no one, so it is nobody's.
func (b *Base) AuthorizeLabeled(ctx context.Context, relation string, labels map[string]string) error {
	acting, err := b.resolveWorkspace(ctx)
	if err != nil {
		return err
	}
	if acting == "" {
		return nil
	}
	owner := labels[LabelTenant]
	if named, explicit := WorkspaceFrom(ctx); explicit && owner != "" && owner != named {
		return ErrNotInNamedWorkspace
	}
	if owner == acting {
		return nil
	}
	if owner == "" {
		return ErrForbidden
	}
	return b.checkWorkspaceAccess(ctx, relation, owner)
}

// checkWorkspaceAccess is the two-gate test for acting in a workspace that is
// not the one the request resolved to: the caller must BE a member of it (the
// store, the source of truth) and must hold `relation` there (OpenFGA, the role
// model). Both, not either: with authorization off (nil Authz) the membership
// row is the only isolation left, and with the store's answer alone an admin of
// one workspace would inherit admin's verbs in every workspace they were merely
// invited to.
func (b *Base) checkWorkspaceAccess(ctx context.Context, relation, tenantID string) error {
	id, _ := IdentityFrom(ctx) // present: only a resolved workspace reaches here
	if err := b.requireMember(ctx, id, tenantID); err != nil {
		return err
	}
	object := WorkspaceObject(tenantID)
	if err := b.checkAuthzFor(ctx, relation, object); err != nil {
		return err
	}
	// Reaching another workspace is acting in it: its 2FA setting applies.
	return b.requireTwoFactor(ctx, object)
}

// requireMember is the membership gate, and the ONE place its fail-closed
// contract lives: a non-member is ErrForbidden; an unreachable membership store
// is ErrAuthzUnavailable, never "not a member" and never a fall-back to the
// caller's own workspace (an outage must not silently re-route a write).
func (b *Base) requireMember(ctx context.Context, id Identity, tenantID string) error {
	member, err := b.Workspace.IsMember(ctx, id, tenantID)
	if err != nil {
		if sqlDataException(err) {
			return ErrForbidden // the store refused the value itself: no such workspace to be a member of
		}
		return checkUnavailable(ctx, "workspace membership", err)
	}
	if !member {
		return ErrForbidden
	}
	return nil
}

// AppPods lists an App's replica pods (the controller's app.bex.co/app label) —
// the selection the logs and metrics features share. An App's replica pods
// live in its per-tenant namespace (their Deployment is created there), and
// bex-api's role does NOT grant cluster-wide pod list — only per-namespace —
// so this resolves the App's namespace first via the cluster-wide App list the
// role does grant. app is the App CR's metadata.name, which is exactly the
// value the controller stamps as PodLabelApp, so the by-name resolve and the
// pod filter agree.
func (b *Base) AppPods(ctx context.Context, app string) ([]corev1.Pod, error) {
	ns, err := b.appNamespaceByName(ctx, app)
	if err != nil {
		return nil, err
	}
	if ns == "" {
		// No such App => no pods.
		return nil, nil
	}
	return b.AppPodsIn(ctx, ns, app)
}

// AppPodsIn is AppPods for a caller that already holds the App CR, skipping the
// by-name namespace resolve. That resolve is an UNSELECTED cluster-wide App
// list against an uncached client, so it ships every App CR on the platform
// over the wire to learn one namespace; a verb that reached this point through
// AuthorizeApp already has app.Namespace in hand and must not pay for it.
func (b *Base) AppPodsIn(ctx context.Context, namespace, app string) ([]corev1.Pod, error) {
	var pods corev1.PodList
	if err := b.Client.List(ctx, &pods,
		client.InNamespace(namespace),
		client.MatchingLabels{PodLabelApp: app}); err != nil {
		return nil, err
	}
	return pods.Items, nil
}

// OwnAppPods is app's instance pods. It drops those of an earlier App of the
// same name: a service recreated under a deleted one's name shares its pod
// label, and the predecessor's pods can still be terminating (w8/m124). It
// also drops the pods of app's execution steps, which share the label too: the
// pre-deploy Job's pod is no instance, though it runs while the command does
// (w4/663).
func (b *Base) OwnAppPods(ctx context.Context, app *appv1alpha1.App) ([]corev1.Pod, error) {
	pods, err := b.AppPodsIn(ctx, app.Namespace, app.Name)
	pods = slices.DeleteFunc(pods, func(p corev1.Pod) bool { return p.Labels[PodLabelComponent] != "" })
	return DropOtherIncarnations(pods, AppIncarnationID(app), CreatedAt(app)), err
}

// AppIncarnationID is the id app's pods carry in LabelAppID: the operator
// stamps the App's own LabelAppID, or its name for an App without one.
func AppIncarnationID(app *appv1alpha1.App) string {
	return cmp.Or(app.Labels[LabelAppID], app.Name)
}

// CreatedAt is when a service, Postgres or Key Value was created, and so the
// earliest instant anything of it can exist: the earlier of its CR's creation
// and the second its public id (LabelAppID, else the CR name) was minted.
// Render's createdAt never moves, but a CR can be re-created under the same
// id with a fresh creationTimestamp: the store projector re-creates an App
// from its row (w8/m124), and an etcd restore re-applies every CR without one
// (scripts/ops/restore-etcd.sh, w8-routine/467). The id keeps the moment it
// was made.
//
// The mint time only relaxes the creation time, never sets one: a Derive'd
// id's "time" is meaningless, and an object with no creationTimestamp (one
// not yet written) reads zero.
func CreatedAt(obj metav1.Object) time.Time {
	created := obj.GetCreationTimestamp().Time
	publicID := cmp.Or(obj.GetLabels()[LabelAppID], obj.GetName())
	if _, registered := ids.KindOf(publicID); registered && !created.IsZero() {
		if minted, ok := ids.MintedAt(publicID); ok && minted.Before(created) {
			return minted
		}
	}
	return created
}

// DropOtherIncarnations removes the pods of an earlier App of the same name:
// those labelled with an id other than id, and unlabeled ones (Job pods carry
// no id) created before notBefore; an unknown creation time keeps the pod.
func DropOtherIncarnations(pods []corev1.Pod, id string, notBefore time.Time) []corev1.Pod {
	return slices.DeleteFunc(pods, func(p corev1.Pod) bool {
		if other := p.Labels[LabelAppID]; other != "" {
			return other != id
		}
		return !p.CreationTimestamp.IsZero() && p.CreationTimestamp.Time.Before(notBefore)
	})
}

// AppInOwnWorkspaceNamespace reports whether a labeled App CR lives in its own
// workspace's namespace — the canonical placement under ADR043, where a
// projected CR's namespace IS its workspace id (store.WorkspaceNamespace, an
// identity mapping this predicate assumes). A CR that carries a workspace
// label but sits elsewhere is a stray: the ADR043 migration left such
// duplicates behind in the old shared namespace, and one of them shadowing the
// live CR in a first-match lookup sent metrics queries to the wrong namespace.
// An unlabeled CR (hand-applied, store-off) has no canonical namespace and is
// never demoted. Exported for store's projector — the same rule must decide
// "which twin is live" on both the read and write paths.
func AppInOwnWorkspaceNamespace(a *appv1alpha1.App) bool {
	ws := a.Labels[LabelTenant]
	return ws == "" || a.Namespace == ws
}

// preferOwnWorkspaceNamespace stably reorders same-id App candidates so CRs in
// their canonical ADR043 namespace come first — making every first-authorized-
// wins loop over a LabelAppID list deterministic even when a stray duplicate
// (same id, wrong namespace) exists. Stable: ties keep the server's order.
func preferOwnWorkspaceNamespace(items []appv1alpha1.App) {
	if len(items) < 2 {
		return
	}
	slices.SortStableFunc(items, func(a, b appv1alpha1.App) int {
		ca, cb := AppInOwnWorkspaceNamespace(&a), AppInOwnWorkspaceNamespace(&b)
		switch {
		case ca && !cb:
			return -1
		case cb && !ca:
			return 1
		}
		return 0
	})
}

// AppNamespaceByName resolves the namespace an App's pods and Prometheus
// series live in from its metadata.name — for callers (e.g. the metrics
// resource-series funnel) that hold only the name, not the App CR. It is the
// App's per-tenant `<ws>` namespace (ADR043). A missing App or lookup error
// falls back to b.Namespace, where a query simply returns empty series — never
// an error to the caller. Callers that already hold the App CR should use
// app.Namespace directly instead.
func (b *Base) AppNamespaceByName(ctx context.Context, app string) string {
	ns, err := b.appNamespaceByName(ctx, app)
	if err != nil || ns == "" {
		return b.Namespace
	}
	return ns
}

// appNamespaceByName resolves the namespace of the App CR whose metadata.name is
// app — AppPods/AppNamespaceByName cannot list pods cluster-wide and so must
// first learn which workspace namespace the App (and therefore its pods)
// lives in. Returns "" when no such App exists. A name matched by two CRs
// (a stray wrong-namespace duplicate alongside the live one — see
// AppInOwnWorkspaceNamespace) resolves to the canonical-namespace CR, never
// first-in-list order.
func (b *Base) appNamespaceByName(ctx context.Context, app string) (string, error) {
	var list appv1alpha1.AppList
	if err := b.Client.List(ctx, &list); err != nil {
		return "", err
	}
	list.Items = serviceAppsFor(ctx, list.Items)
	found := ""
	for i := range list.Items {
		if list.Items[i].Name != app {
			continue
		}
		if AppInOwnWorkspaceNamespace(&list.Items[i]) {
			return list.Items[i].Namespace, nil
		}
		if found == "" {
			found = list.Items[i].Namespace
		}
	}
	return found, nil
}

// PreDeployPods lists an App's pre-deploy Job pods (the app.bex.co/predeploy
// label, w1/m33) in namespace — the logs feature reads a migration's output from
// these. namespace is the App's own (per-workspace) namespace: the pre-deploy
// Job is co-located with the App (ADR043 D8), not in the build namespace.
// Empty falls back to the API's own namespace.
func (b *Base) PreDeployPods(ctx context.Context, app, namespace string) ([]corev1.Pod, error) {
	if namespace == "" {
		namespace = b.Namespace
	}
	var pods corev1.PodList
	if err := b.Client.List(ctx, &pods,
		client.InNamespace(namespace),
		client.MatchingLabels{PodLabelPreDeploy: app}); err != nil {
		return nil, err
	}
	return pods.Items, nil
}

// BuildNamespaces lists where the operator keeps an App's build objects:
// BEX_BUILD_NAMESPACE, or jobsDefault where an install configures none, and
// after it BEX_KPACK_BUILD_NAMESPACE, where kpack builds. configured holds the
// two in that order, each "" when unset.
func BuildNamespaces(jobsDefault string, configured ...string) []string {
	namespaces := []string{jobsDefault}
	for i, namespace := range configured {
		switch {
		case namespace == "":
		case i == 0:
			namespaces[0] = namespace
		case !slices.Contains(namespaces, namespace):
			namespaces = append(namespaces, namespace)
		}
	}
	return namespaces
}

// BuildPods lists an App's build pods in the operator's build namespaces
// (w7/m28), named as BuildNamespaces takes them.
// Both the ephemeral BuildKit Job and kpack stamp appv1alpha1.LabelBuild=<app>,
// so the logs feature can follow either implementation without importing the
// operator. Their containers are discovered from the Pod status rather than
// named here: BuildKit, signed BuildKit, and kpack name them differently.
func (b *Base) BuildPods(ctx context.Context, app string, namespaces ...string) ([]corev1.Pod, error) {
	var found []corev1.Pod
	for _, namespace := range BuildNamespaces(b.Namespace, namespaces...) {
		var pods corev1.PodList
		if err := b.Client.List(ctx, &pods,
			client.InNamespace(namespace),
			client.MatchingLabels{appv1alpha1.LabelBuild: app}); err != nil {
			return nil, err
		}
		found = append(found, pods.Items...)
	}
	return found, nil
}

// DatabasePods lists the CNPG pods of a managed Postgres — selected by the
// cnpg.io/cluster label CNPG stamps on every pod it owns: its primary
// Cluster's, named after the Database CR, and each read replica's own
// (appv1alpha1.ReadReplicaClusterName, w6/m467). Used by the postgres logs
// feature (w3/m28).
//
// The pods are listed in the Database CR's own namespace (ADR043 D8) — callers
// hold the CR from AuthorizeDatabase. Empty falls back to the shared apps
// namespace, matching the pre-D8 placement. Hardcoding b.Namespace here is
// what made datastore logs silently empty for a migrated workspace: a pod
// list in the wrong namespace returns no error, just nothing.
func (b *Base) DatabasePods(ctx context.Context, d *appv1alpha1.Database) ([]corev1.Pod, error) {
	namespace := cmp.Or(d.Namespace, b.Namespace)
	clusters := []string{d.Name}
	for _, replica := range d.Spec.ReadReplicas {
		clusters = append(clusters, appv1alpha1.ReadReplicaClusterName(d.Name, replica.IDKey()))
	}
	selector, err := labels.NewRequirement(PodLabelCNPGCluster, selection.In, clusters)
	if err != nil {
		return nil, err
	}
	var pods corev1.PodList
	if err := b.Client.List(ctx, &pods,
		client.InNamespace(namespace),
		client.MatchingLabelsSelector{Selector: labels.NewSelector().Add(*selector)}); err != nil {
		return nil, err
	}
	return pods.Items, nil
}

// KeyValuePods lists the Valkey pods for a managed Key Value store — selected
// by the app.bex.co/keyvalue=<name> label the KeyValue reconciler stamps on
// every StatefulSet pod template. Used by the keyvalue logs feature (w3/m30);
// name is the KeyValue CR's metadata.name (the immutable red- id). namespace
// follows the CR, exactly as DatabasePods above.
func (b *Base) KeyValuePods(ctx context.Context, namespace, name string) ([]corev1.Pod, error) {
	if namespace == "" {
		namespace = b.Namespace
	}
	var pods corev1.PodList
	if err := b.Client.List(ctx, &pods,
		client.InNamespace(namespace),
		client.MatchingLabels{PodLabelKeyValue: name}); err != nil {
		return nil, err
	}
	return pods.Items, nil
}

// validWorkspaceName reports whether a caller-named workspace id is a string
// the membership store can bind: PostgreSQL text holds neither NUL nor invalid
// UTF-8, and refusing it there surfaced as a 503 (w4/481). It looks only at
// the string, never at membership, so it is no existence oracle.
func validWorkspaceName(name string) bool {
	return ValidText(name)
}

// ValidText reports whether s is text every store can hold: valid UTF-8 with
// no NUL. PostgreSQL refuses anything else at bind time (SQLSTATE 22021),
// which surfaced as a server fault on route after route (w4/481-492, w4/518).
func ValidText(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsRune(s, 0)
}

// BoundText is s as a text column can store it (ValidText): NUL and invalid
// bytes dropped, then cut to at most maxBytes bytes without splitting a
// character. Bound a diagnostic or a caller's string with it before a write
// instead of slicing s[:n], which can leave half a character at the end and
// lose the whole row (w34-routine/250).
func BoundText(s string, maxBytes int) string {
	s = strings.ToValidUTF8(strings.ReplaceAll(s, "\x00", ""), "")
	if len(s) <= maxBytes {
		return s
	}
	cut := max(maxBytes, 0)
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}

// InvalidTextCode marks a caller string refused at the API boundary because it
// is not valid UTF-8 or contains NUL (w4/519).
const InvalidTextCode = "INVALID_TEXT"

// NewInvalidTextError is the boundary's 400 for a request string that is not
// ValidText. kind is "query parameter" (REST), "request body field" or
// "argument" (GraphQL, MCP). The answer names the kind and never the caller's
// key, parameter or variable name: that name is itself caller text, and echoing
// it handed a probe back its own bytes (w2/112). A Blueprint's kind names the
// field and line instead, as every other error about the file does
// (blueprintInvalidTextProblem). It depends only on the string, never on
// membership or existence, so it is no existence oracle.
func NewInvalidTextError(kind string) *CodedError {
	return NewBadRequestError(InvalidTextCode,
		fmt.Sprintf("invalid %s: text must be valid UTF-8 and must not contain NUL", kind), nil)
}

// validFGAObject reports whether object ("type:id") is one OpenFGA accepts:
// at most 256 bytes, valid UTF-8, a non-empty type and id separated by ':',
// and no whitespace, control characters, '#' or ':' in either part. A
// caller-supplied id outside that can never be granted anything, so the answer
// is a denial, not "authorization unavailable".
func validFGAObject(object string) bool {
	if len(object) > 256 || !utf8.ValidString(object) {
		return false
	}
	typ, id, found := strings.Cut(object, ":")
	if !found || typ == "" || id == "" {
		return false
	}
	for _, r := range typ {
		if r == '#' || unicode.IsSpace(r) || unicode.IsControl(r) {
			return false
		}
	}
	for _, r := range id {
		if r == '#' || r == ':' || unicode.IsSpace(r) || unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// sqlDataException reports a PostgreSQL SQLSTATE class 22 error (data
// exception, e.g. 22021 invalid byte sequence): the server rejected the value,
// not the connection.
func sqlDataException(err error) bool {
	var coded interface{ SQLState() string }
	return errors.As(err, &coded) && strings.HasPrefix(coded.SQLState(), "22")
}
