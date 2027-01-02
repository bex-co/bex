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

package store

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"math/rand/v2"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/validation"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/types/deploybudgets"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Labels stamped on every projected App CR. LabelAppID ties the CR back to
// its apps row (the reconciler's join key); LabelTenant carries the owning
// tenant's id (tea-<id>) — core.Base.GetApp's single source of truth for
// gating a fetched App against the caller's tenant, so every feature that
// fetches by name (apps/logs/metrics/secrets) inherits the same check; the
// managed-by label scopes list/delete so hand-applied Apps are never touched.
//
// ManagedByValue is PERSISTED DATA — it lives on every projected App CR in
// live clusters. The service was renamed bex-backend, but changing this value
// would blind the projection to existing CRs (List filters on it) and make it
// re-Create them into name conflicts. Flip it only with a relabel migration.
// LabelTenant is re-stamped on every resync (stampLabels), so a value change
// (it once carried the tenant name) migrates existing CRs without a relabel.
const (
	LabelManagedBy = appv1alpha1.ManagedAppLabel
	ManagedByValue = appv1alpha1.ManagedAppLabelValue
	// ControlPlaneLabel refines LabelManagedBy from "a bex control plane owns
	// this" to "WHICH one owns it" (w6/m39). Both projectors here prune by
	// ABSENCE from their own database using a CLUSTER-scoped List, so without an
	// instance identity every bex-api holding a BEX_CP_DB_URI deletes every
	// managed object it cannot account for — including another control plane's.
	// That is not hypothetical: two `dev-N` harnesses sharing the CAPD mock
	// cluster deleted each other's tenant namespaces within one resync, observed
	// live in both directions (.pm/w3/017.md). Read it through ownedBy, never
	// directly, so the deliberate unlabeled-legacy asymmetry stays in one place.
	ControlPlaneLabel = "app.bex.co/control-plane"
	// DefaultControlPlaneIdentity is the identity an unconfigured control plane
	// runs under, so production behaves exactly as it did before w6/m39 and only
	// a deliberately-configured harness narrows its own prune scope.
	DefaultControlPlaneIdentity = "production"
	LabelAppID                  = core.LabelAppID
	// LabelTenant aliases core.LabelTenant — one label, one constant, so the
	// stamp (here) and the gate (core.Base.GetApp) can never drift apart.
	LabelTenant = core.LabelTenant
	// LabelWorkspace aliases core.LabelWorkspace so the stamp (here) and the
	// operator's propagation to pod templates share one canonical value.
	LabelWorkspace      = core.LabelWorkspace
	defaultResyncPeriod = 30 * time.Second
	// Phase-specific gate timeouts bound how long a deploy may sit open before
	// recordDeploy gives up on it and calls it failed. Build Jobs carry
	// deploybudgets.BuildBudget (Render's 120-minute build timeout) and
	// pre-deploy Jobs deploybudgets.PreDeployBudget (Render's 30-minute
	// pre-deploy limit), so their control-plane budgets must be longer than
	// the mechanism they observe. Each budget starts from the deploy row's
	// last phase transition.
	// The shorter rollout budget is needed because a bad image
	// (ImagePullBackOff) historically left the App CR polling PhaseDeploying
	// forever (operator reportRolloutProgress before w4/m103). w4/m103 settles
	// PhaseFailed once the Deployment reports ProgressDeadlineExceeded with no
	// prior ActiveRevision, so the row can close from the phase; the gate remains
	// the backstop when the CR has not yet observed that verdict.
	defaultBuildGateTimeout     = deploybudgets.BuildGateTimeout
	defaultPreDeployGateTimeout = deploybudgets.PreDeployGateTimeout
	// defaultDeployGateTimeout observes the rollout the same way the two gates
	// above observe their Jobs, so it follows the same rule: a control-plane
	// budget must be strictly LONGER than the mechanism it watches, or the
	// generic "did not become healthy within the health-gate window" races the
	// mechanism's own specific verdict and can win — re-creating the vague
	// message w7/m79 worked to eliminate.
	//
	// The mechanism here is deploybudgets.RolloutBudget (the rollout budget in
	// deployment_projection.go), which is Render's window: "If this
	// condition is not met within 15 minutes, Render cancels the deploy and
	// continues routing traffic to your service's existing instances." Both
	// the startupProbe budget and Deployment.spec.progressDeadlineSeconds are
	// derived from it, so the Deployment reports ProgressDeadlineExceeded at
	// 15m and this gate closes the row at 18m. The margin matches the existing
	// pattern (build 120m→125m, pre-deploy 30m→35m).
	//
	// The canonical values live together in deploybudgets with the test that
	// pins gate > mechanism; before, each side held the other's number as a
	// copied literal and either could move alone.
	//
	// Before m80 this was 3 minutes against the operator's inherited 600s
	// default, so the real budget was 3 minutes for reasons nobody chose: an
	// image pull alone has been measured at 52s on a 498 MB image, before the
	// container even starts.
	defaultDeployGateTimeout = deploybudgets.DeployGateTimeout
)

// ownedBy reports whether an object carrying these labels belongs to the
// control plane running under identity, and is the ONLY reader of
// ControlPlaneLabel — both cluster-scoped prunes go through it.
//
// The rule is deliberately asymmetric about the unlabeled case. An object with
// no identity label is ours only under the default identity: objects projected
// before w6/m39 carry no label, and production must still reclaim those
// orphans, while a `dev-N` harness must never delete something it cannot prove
// it created. Both halves fail in the safe direction — a harness leaks rather
// than deletes, and production keeps its pre-m39 reclamation.
//
// This cannot move into the server-side MatchingLabels selector: a `key=value`
// requirement only matches objects where the key is PRESENT, so selecting on it
// would silently drop the legacy-reclaim half. Kubernetes selectors are a pure
// conjunction with no OR, so expressing "mine or unlabeled" needs two Lists.
// Full rationale: docs/ADR043-tenant-namespace-isolation.md D9.
func ownedBy(labels map[string]string, identity string) bool {
	owner, labeled := labels[ControlPlaneLabel]
	if !labeled {
		return identity == DefaultControlPlaneIdentity
	}
	return owner == identity
}

// CloneSecreter is called by the Reconciler when projecting a new App CR for
// a repo-backed row: it mints a GitHub installation token, writes the
// <app>-clone Secret, and returns the Secret name for spec.cloneSecret —
// so private-repo builds from the first projected deploy authenticate without
// a separate API call. apps.Service satisfies this; cmd/api injects it when
// both the GitHub App and the control-plane store are wired. nil => public-clone
// only (no authentication, unchanged behaviour).
type CloneSecreter interface {
	// repoID is the GitHub id the service recorded for repo (w10/m490), 0
	// for none. When no installation in workspaceID grants repo and either the
	// workspace holds a GitHub connection for a github.com repo (w6/224) or
	// repoID > 0 (a lost grant, w6/m771), the Secret clones anonymously and
	// carries CloneAccessLost so the deploy writes Render's notice.
	EnsureCloneSecret(ctx context.Context, namespace, appName, workspaceID, repo string, repoID int64) (string, error)
}

// CloneTokenMintedAtAnnotation marks when the current clone credential was minted.
const CloneTokenMintedAtAnnotation = "app.bex.co/clone-token-minted-at"

// ClonePublicRepoAnnotation marks an authenticated clone of a public repository.
const ClonePublicRepoAnnotation = "app.bex.co/clone-public-repo"

const cloneTokenRefreshAge = 45 * time.Minute

type cloneSecretRefresher interface {
	RefreshCloneSecret(ctx context.Context, secret *corev1.Secret, workspaceID, repo string) error
}

// DeployNotification is what DeployNotifier fans out — the closed deploy's
// identity and outcome, plus the App's per-service notification override
// (NotifyOnFail: w4/m21, docs/render-artifacts/notify-on-fail.md —
// "default"/"notify"/"ignore", or "" for an App created before the field
// existed, equivalent to "default"). A struct, not positional args, matching
// this codebase's convention for a cross-package "fan out an event" boundary
// (core.AuditEvent, webhooks' payload/DueWebhookDelivery) — so the next
// Render field lands as one more struct field, not a sixth positional arg.
type DeployNotification struct {
	TenantID string
	AppName  string
	Status   string
	// DeployID and CommitMessage enrich the notification email (w7/m44): the
	// deploy id builds the "View Logs" deep link, the commit message names what
	// was deploying. Both empty-friendly — an image-backed deploy has no commit.
	DeployID      string
	CommitMessage string
	// CommitSHA and RepoURL build the deploy email's "View commit" link (the
	// repo's web commit URL). Both empty-friendly — an image-backed deploy has
	// no repo, and a repo build without a resolved SHA has no target.
	CommitSHA string
	RepoURL   string
	// FailureReason is the operator's actionable diagnosis for a failed deploy
	// (w7/m79) — the same string the deploy row and every API surface carry.
	// The failure email is the first thing most people read when a deploy
	// breaks, and it named the commit and linked the logs without ever saying
	// what went wrong. Empty for a succeeded deploy and for a failure the
	// operator could not diagnose.
	FailureReason string
	// NotifyOnFail is the legacy failure-only override. NotificationsToSend is
	// the authoritative Render policy when non-empty.
	NotifyOnFail        string
	NotificationsToSend string
}

// DeployNotifier is called by the Reconciler when recordDeploy closes a
// deploy as succeeded or failed (w3/m9) — it fans the outcome out to the
// workspace's members by email, per each member's notification preferences.
// *notifications.Service satisfies it structurally (this package cannot
// import notifications: notifications imports store for NotificationsStore,
// so the dependency must run the other way, same shape as CloneSecreter).
// nil => no notifications (store-off / feature-off mode, byte-identical to
// before this milestone). Best-effort: implementations must not return an
// error — a flaky relay must never block reconciliation.
type DeployNotifier interface {
	NotifyDeploy(ctx context.Context, n DeployNotification)
}

// BuildFanout is called by the Reconciler when a build source carrier's
// deploy goes live (ADR097 §5): it deploys the new build to the linked
// services with auto-deploy on. *deploys.Service satisfies it (deploys
// imports store, so the dependency runs this way). It returns an error when
// any service could not be considered, so a durable fan-out stays open and the
// resync retries it (BuildFanoutLedger); a re-run skips services already on
// the build.
type BuildFanout interface {
	BuildSucceeded(ctx context.Context, b BuiltSource) error
}

// BuiltSource is the carrier build BuildFanout deploys.
type BuiltSource struct {
	TenantID         string
	CarrierID        string // the carrier's apps row (its bds- id)
	DeployID         string // the carrier deploy row that went live: the build
	BuildDeployScope string // "" for legacy builds, else autodeploy_only | none | custom
	Namespace        string
	Carrier          string // the carrier's CR name
	Image            string // the build that went live
	Commit           CommitInfo
}

// Reconciler projects the source of truth into the cluster: each apps row
// (+ its domains) becomes an App CR; rows deleted from Postgres get their CR
// deleted; the CR's observed status (phase, url) is written back to the row.
// It is level-triggered — a full resync every Resync plus a Kick after API
// writes — so etcd stays a rebuildable projection of Postgres.
type Reconciler struct {
	// ProductObserver samples hosting/TLS without changing reconciliation intent.
	ProductObserver          func(context.Context, DesiredApp, *appv1alpha1.App)
	productObservationCursor int
	Client                   client.Client
	Store                    Store
	Resync                   time.Duration // full-resync interval
	// Identity names this control-plane instance (BEX_CP_IDENTITY). It is
	// stamped on every App CR this projector owns and scopes its delete-by-
	// absence pass. Empty is read as DefaultControlPlaneIdentity.
	Identity string
	// Prune guards that delete-by-absence pass: it deletes only Apps whose
	// deletion the database recorded, holds a bulk delete, and pauses on
	// BEX_CP_PRUNE_PAUSED (w10/m778).
	Prune PruneGuard
	// BuildNamespace is BEX_BUILD_NAMESPACE: where a release a suspend ended
	// has its build artifacts deleted (CancelRelease). Empty means the App's
	// own namespace.
	BuildNamespace string
	// KpackNamespace is BEX_KPACK_BUILD_NAMESPACE, where kpack builds; "" is in
	// BuildNamespace.
	KpackNamespace string
	// DeployGateTimeout bounds how long a deploy may stay open before
	// recordDeploy closes it as failed even though the CR's phase never
	// reached Failed on its own (see defaultDeployGateTimeout).
	DeployGateTimeout    time.Duration
	BuildGateTimeout     time.Duration
	PreDeployGateTimeout time.Duration
	// CloneSecrets, when non-nil, is called for each new projected App CR
	// whose row has a non-empty Repo, to mint and write the per-app
	// clone-credential Secret. Useful for rows created via the internal CP
	// API (store/api.go) where the public-surface create path hasn't already
	// done so. Soft failure: a minting error is logged but the CR is still
	// created (public repos don't need a secret).
	CloneSecrets CloneSecreter
	// ManagedOIDC reports that this bex-api runs the Managed OIDC issuer
	// (BEX_OIDC_ISSUER_URL), so Apps of a Pro-or-higher workspace carry
	// LabelManagedOIDC (stampLabels). Off, no App asks for a token nobody
	// would mint.
	ManagedOIDC bool

	// DeployNotifier, when non-nil, is called every time recordDeploy closes a
	// deploy as succeeded or failed — see DeployNotifier. nil => no emails
	// (notifications feature off / store off).
	DeployNotifier DeployNotifier
	// BuildFanout, when non-nil, deploys a carrier's live build to its linked
	// services — see BuildFanout.
	BuildFanout BuildFanout
	// FanoutLease bounds how long one fan-out run holds a build before the
	// resync may take it over (BuildFanoutLedger). Zero means 10 minutes.
	FanoutLease time.Duration
	// fanouts counts the fan-out runs startFanout has in flight.
	fanouts sync.WaitGroup

	// Metrics, when non-nil, counts the conclusions rejectStaleUnhealthy
	// refuses (w6/m41). nil => rejections are logged but not metered.
	Metrics *ReconcilerMetrics

	// UnhealthyConfirmGap is the least time from the first of a service's or
	// datastore's consecutive unhealthy sightings to the one that confirms the
	// outage (debounceUnhealthy). NewReconciler sets
	// defaultUnhealthyConfirmGap; zero confirms on the second pass however soon
	// it comes.
	UnhealthyConfirmGap time.Duration

	// unhealthySince remembers, per app, when the run of unhealthy passes the
	// w3/m78 debounce has not yet recorded began (see debounceUnhealthy).
	// Per-process memory is deliberate: a restart just costs one extra
	// confirming tick.
	unhealthySince map[string]time.Time
	// datastoreUnhealthySince is unhealthySince for the managed-datastore
	// observation pass (w3/m82). A separate map, not a shared one, so the pass
	// can prune entries for datastores that have gone away without having to
	// tell a dpg-/red- key apart from a service id.
	datastoreUnhealthySince map[string]time.Time
	// Resume after a bounded repair pass so a large inventory cannot starve
	// later datastores of placement cleanup.
	datastorePlacementCursor int

	kick chan struct{}
	// watchKicks spaces the passes the App status watch asks for.
	watchKicks watchKickSpacing
	// confirmPending coalesces confirmUnhealthySoon's scheduled pass.
	confirmPending atomic.Bool
	// recheckUntil is the end of the hold recheckAt's earliest scheduled pass
	// runs for (zero: none), guarded by recheckMu.
	recheckMu    sync.Mutex
	recheckUntil time.Time
}

// namespaceFor returns the namespace an App row projects into: its
// workspace's per-tenant hosting namespace (ADR043).
func namespaceFor(d DesiredApp) string {
	return WorkspaceNamespace(d.TenantID)
}

// guardServiceObservation runs an observation through the availability
// guards: stale rejection first (see rejectStaleUnhealthy for why the order
// matters), then the debounce, then the unreachable-node hold. The hold comes
// last so the passes it holds keep the debounce satisfied: the pass that ends
// it records at once, and the first email stays within the hold.
func (r *Reconciler) guardServiceObservation(ctx context.Context, obs ObservedServiceState) ObservedServiceState {
	if r.unhealthySince == nil {
		r.unhealthySince = make(map[string]time.Time)
	}
	fresh := r.rejectStaleUnhealthy(ctx, obs)
	debounced := debounceUnhealthy(fresh, r.unhealthySince, r.UnhealthyConfirmGap)
	now := obs.At
	if now.IsZero() {
		now = time.Now()
	}
	guarded, until := holdUnreachableNode(debounced, now)
	switch {
	case !until.IsZero():
		r.recheckAt(until, now)
	case fresh.AvailabilityObserved && !guarded.AvailabilityObserved:
		r.confirmUnhealthySoon()
	}
	return guarded
}

// nodeUnreachableHold is how long an instance whose node stopped reporting,
// its pod untouched, is held before its outage is recorded (w9/m1192). It is
// the API server's default-unreachable-toleration-seconds
// (infra/clusterapi/overlays/hetzner-caph/cluster.yaml): past it Kubernetes
// evicts the pod and the operator reports NodeLost anyway. A node that comes
// back within it, with the same pod, records nothing. On 2026-12-11 a
// control-plane roll cut every worker kubelet off the API: nodes went Unknown
// for up to about 35 s, every instance kept running, and 36
// server_hardware_failure facts and their emails reported hardware that never
// failed.
var nodeUnreachableHold = 45 * time.Second

// holdUnreachableNode suppresses an unhealthy NodeUnreachable conclusion until
// nodeUnreachableHold has passed since its Ready transition, and returns when
// the hold ends (zero when it does not hold). Once it ends, the edge it
// records is dated at that transition (availabilityEdgeAt), because a
// suppressed pass never moves the checkpoint. A conclusion with no transition
// time cannot be timed and is not held, failing toward recording, as
// rejectStaleUnhealthy does.
func holdUnreachableNode(obs ObservedServiceState, now time.Time) (ObservedServiceState, time.Time) {
	if !obs.AvailabilityObserved || obs.Availability != "unhealthy" || !obs.NodeUnreachable || obs.ReadyTransitionAt.IsZero() {
		return obs, time.Time{}
	}
	until := obs.ReadyTransitionAt.Add(nodeUnreachableHold)
	if !now.Before(until) {
		return obs, time.Time{}
	}
	return suppressAvailability(obs), until
}

// recheckAt schedules one reconcile pass for when a hold ends (until, seen at
// now), so the held conclusion is recorded then rather than a resync later. A
// pass already scheduled for a hold that ends no later covers it: that pass
// holds this one again and asks anew.
func (r *Reconciler) recheckAt(until, now time.Time) {
	r.recheckMu.Lock()
	defer r.recheckMu.Unlock()
	if !r.recheckUntil.IsZero() && !r.recheckUntil.After(until) {
		return
	}
	r.recheckUntil = until
	time.AfterFunc(until.Sub(now), func() {
		r.recheckMu.Lock()
		if r.recheckUntil.Equal(until) {
			r.recheckUntil = time.Time{}
		}
		r.recheckMu.Unlock()
		r.kickFrom(kickSourceConfirm)
	})
}

// unhealthyConfirmAfter is how soon a debounced first unhealthy sighting is
// re-checked. Waiting for the next resync (30s) let an outage of up to two
// resyncs fall between passes: a ~50s outage right after a first deploy was
// seen by one pass, debounced, then seen healthy, and emitted no
// server_failed/server_available at all (w4/207, 1 of 3 live runs). The
// phantom the debounce filters is a stale status read that clears within
// seconds, so a short confirm keeps it filtered while any outage longer than
// this is recorded.
var unhealthyConfirmAfter = 10 * time.Second

// confirmUnhealthySoon schedules one coalesced reconcile pass after
// unhealthyConfirmAfter.
func (r *Reconciler) confirmUnhealthySoon() {
	if !r.confirmPending.CompareAndSwap(false, true) {
		return
	}
	time.AfterFunc(unhealthyConfirmAfter, func() {
		r.confirmPending.Store(false)
		r.kickFrom(kickSourceConfirm)
	})
}

// suppressAvailability marks an observation as availability-unseen: the
// checkpoint keeps its previous availability and edge floor, and no edge can
// fire. Shared by debounceUnhealthy and rejectStaleUnhealthy — two distinct
// guards that must blank exactly the same conclusion fields (the fourth,
// ReadyTransitionAt, was added by w6/m41; a single clearing site keeps the
// guards from drifting).
func suppressAvailability(obs ObservedServiceState) ObservedServiceState {
	obs = clearAvailability(obs)
	obs.AvailabilitySuppressed = true
	return obs
}

// clearAvailability blanks every availability-conclusion field, so the guards
// and heldAvailability cannot drift apart as conclusion fields are added.
func clearAvailability(obs ObservedServiceState) ObservedServiceState {
	obs.AvailabilityObserved = false
	obs.Availability = ""
	obs.ReasonCode = ""
	obs.HealthCheckResult = ""
	obs.ExitCode = nil
	obs.MemoryLimit = ""
	obs.ConcreteFailure = false
	obs.ReadyUnconfirmed = false
	obs.NodeLost = false
	obs.NodeUnreachable = false
	obs.ReadyTransitionAt = time.Time{}
	return obs
}

// debounceUnhealthy suppresses a single-tick unhealthy observation: the first
// pass that sees unhealthy is remembered but recorded as availability-unseen
// (the checkpoint keeps its previous value); only a consecutive unhealthy pass
// at least gap after it records it and can emit server_failed. Found live in
// the w3/m78 crash leg: during old-ReplicaSet reaping after a successful
// rollout, a reconcile can land on a stale Deployment status
// (kube-controller-manager catch-up) and report Ready=False for one pass,
// which — with the deploy already closed — paged a phantom Critical
// server_failed + server_available pair. A real outage persists across
// resyncs and is merely delayed one tick; recovery stays immediate (a delayed
// all-clear helps nobody).
func debounceUnhealthy(obs ObservedServiceState, unhealthySince map[string]time.Time, gap time.Duration) ObservedServiceState {
	if !obs.AvailabilityObserved || obs.Availability != "unhealthy" {
		delete(unhealthySince, obs.AppID)
		return obs
	}
	if !confirmsUnhealthy(unhealthySince, obs.AppID, obs.At, gap) {
		return suppressAvailability(obs)
	}
	return obs
}

// defaultUnhealthyConfirmGap is UnhealthyConfirmGap's default. The debounce
// counted passes, and watch-asked passes come max(minWatchPassGap, 3 × the
// last pass) apart: about 2 s while a pass took 0.67 s on production
// (2026-12-26), 1 s once a pass locks no row it leaves alone (w22/140). The
// gap keeps the filter where it was against a stale status read that clears
// within seconds. A sighting the gap holds back still asks for a confirming
// pass (confirmUnhealthySoon), and the outage it records is dated at its
// Ready transition, since a suppressed pass never moves the checkpoint.
const defaultUnhealthyConfirmGap = 2 * time.Second

// confirmsUnhealthy notes an unhealthy sighting of id at at and reports
// whether it confirms an outage: the run of unhealthy sightings it continues
// began at least gap before it. A sighting with no time cannot be timed, so it
// confirms on the second pass, failing toward recording as the stale guard
// does.
func confirmsUnhealthy(unhealthySince map[string]time.Time, id string, at time.Time, gap time.Duration) bool {
	first, seen := unhealthySince[id]
	if !seen {
		unhealthySince[id] = at
		return false
	}
	return first.IsZero() || at.IsZero() || !at.Before(first.Add(gap))
}

// rejectReasonStaleTransition is the closed rejection-reason vocabulary for
// ReconcilerMetrics.Rejection: the conclusion's condition transition predates
// the last recorded healthy checkpoint, i.e. a time-traveled re-read.
const rejectReasonStaleTransition = "stale_transition"

// The closed subject vocabulary for ReconcilerMetrics.Rejection's second
// label: which observation path refused the conclusion. Both ride the same
// guard, but a suppressed service outage and a suppressed datastore outage are
// different incidents and must be readable apart.
const (
	rejectSubjectApp       = "app"
	rejectSubjectDatastore = "datastore"
)

// rejectStaleUnhealthy refuses a time-traveled unhealthy conclusion (w6/m41,
// source .pm/w3/016.md — found by w3/m78's live crash leg). The operator
// concludes App Ready from controller-runtime CACHED clients; when a
// control-plane incident stalls the informer's watch stream for minutes, a
// pass can re-conclude a crash-era Ready=False long after recovery — twice in
// a row, which is exactly what the two-tick debounceUnhealthy then passes
// through. The condition's LastTransitionTime orders the conclusion against
// the last recorded healthy checkpoint: a transition OLDER than that
// checkpoint is a stale re-read, not a new outage, so it records nothing and
// never arms the debounce. Both timestamps come from the operator's own
// condition clock, so the comparison carries no cross-process skew.
//
// Every unknown fails OPEN toward recording real outages, never toward
// silence: no checkpoint row, a checkpoint that is not currently healthy or
// predates the healthy_transition_at column, a condition without a timestamp,
// and a lookup error all record normally. Runs before debounceUnhealthy so a
// rejected phantom cannot consume the debounce's one free tick for the real
// outage that may follow.
func (r *Reconciler) rejectStaleUnhealthy(ctx context.Context, obs ObservedServiceState) ObservedServiceState {
	if !obs.AvailabilityObserved || obs.Availability != "unhealthy" || obs.ReadyTransitionAt.IsZero() {
		return obs
	}
	healthyAt, err := r.Store.LastHealthyTransitionAt(ctx, obs.AppID)
	if err != nil {
		log.Printf("controlplane: healthy checkpoint lookup for %s failed (%v); recording observation anyway", obs.AppID, err)
		return obs
	}
	if healthyAt.IsZero() || !obs.ReadyTransitionAt.Before(healthyAt) {
		return obs
	}
	r.Metrics.Rejection(rejectReasonStaleTransition, rejectSubjectApp)
	log.Printf("controlplane: refusing time-traveled unhealthy conclusion for %s: ready transition %s predates the recorded healthy checkpoint %s",
		obs.AppID, obs.ReadyTransitionAt, healthyAt)
	return suppressAvailability(obs)
}

// controlPlaneIdentity normalizes the control-plane identity a reconciler
// stamps and prunes under. Exported Identity may be set after construction, so
// both projectors normalize through here — the one defaulting site.
func controlPlaneIdentity(identity string) string {
	if identity == "" {
		return DefaultControlPlaneIdentity
	}
	return identity
}

// identity is the control-plane identity this projector stamps and prunes under.
func (r *Reconciler) identity() string { return controlPlaneIdentity(r.Identity) }

func NewReconciler(cl client.Client, store Store) *Reconciler {
	return &Reconciler{
		Client:               cl,
		Store:                store,
		Resync:               defaultResyncPeriod,
		DeployGateTimeout:    defaultDeployGateTimeout,
		BuildGateTimeout:     defaultBuildGateTimeout,
		PreDeployGateTimeout: defaultPreDeployGateTimeout,
		UnhealthyConfirmGap:  defaultUnhealthyConfirmGap,
		kick:                 make(chan struct{}, 1),
	}
}

// Kick schedules an immediate reconcile (non-blocking, coalescing). The API
// calls it after every successful write so a POST is projected within
// milliseconds instead of a resync period.
func (r *Reconciler) Kick() {
	r.kickFrom(kickSourceAPI)
}

// KickFromWatch is Kick for the App status watch (w5/m369): the operator wrote
// a status this projector reads, so record it soon instead of on the resync.
//
// Watch kicks are spaced, API kicks are not. Every replica sees every status
// change, and a fleet's statuses change often (cron runs, exits, wakes), so
// unspaced they would run full passes back to back. A watch-asked pass waits
// until max(minWatchPassGap, 3 × the last pass) after the last pass ended,
// plus up to watchKickJitter so the replicas do not start in lockstep, and
// every change seen meanwhile shares it.
func (r *Reconciler) KickFromWatch() {
	if delay, ok := r.watchKicks.schedule(time.Now()); ok {
		time.AfterFunc(delay, func() {
			r.watchKicks.fired()
			r.kickFrom(kickSourceWatch)
		})
	}
}

// KickSettledFromWatch is KickFromWatch for a status change that settles a
// release: the App left Building or Deploying (AppStatusWatch). Its pass
// closes the deploy row, so it runs at once rather than spaced. A static
// site's first publish writes its handover and its Running a second apart,
// and on production, where a pass took 0.82 s on average (2026-12-23), the
// second write's pass waited 2.5 s for the first's spacing: the deploy row
// read live 3 s after the operator's Running (w37/045). Settled changes come
// one per release, but a fleet's releases can settle together, so one runs at
// once per spacing window, and any other within it is spaced like every
// watch kick.
func (r *Reconciler) KickSettledFromWatch() {
	if r.watchKicks.settleNow(time.Now()) {
		r.kickFrom(kickSourceWatch)
		return
	}
	r.KickFromWatch()
}

const (
	minWatchPassGap = time.Second
	watchKickJitter = 250 * time.Millisecond
)

// watchKickSpacing holds at most one pending watch kick and the timing of the
// last pass, which spaces it, and when a settled change last kicked at once.
type watchKickSpacing struct {
	mu          sync.Mutex
	pending     bool
	lastEnd     time.Time
	lastPass    time.Duration
	lastSettled time.Time
}

// settleNow reports whether a settled change may kick at once: none has
// within max(minWatchPassGap, 3 × the last pass).
func (s *watchKickSpacing) settleNow(now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.lastSettled.IsZero() && now.Sub(s.lastSettled) < max(minWatchPassGap, 3*s.lastPass) {
		return false
	}
	s.lastSettled = now
	return true
}

// schedule returns how long to wait before the watch kick, and false when one
// is already pending.
func (s *watchKickSpacing) schedule(now time.Time) (time.Duration, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pending {
		return 0, false
	}
	s.pending = true
	delay := s.lastEnd.Add(max(minWatchPassGap, 3*s.lastPass)).Sub(now)
	return max(delay, 0) + rand.N(watchKickJitter), true
}

func (s *watchKickSpacing) fired() {
	s.mu.Lock()
	s.pending = false
	s.mu.Unlock()
}

func (s *watchKickSpacing) passEnded(end time.Time, took time.Duration) {
	s.mu.Lock()
	s.lastEnd, s.lastPass = end, took
	s.mu.Unlock()
}

func (r *Reconciler) kickFrom(source kickSource) {
	r.Metrics.kick(source)
	select {
	case r.kick <- struct{}{}:
	default:
	}
}

// Run reconciles until ctx is done.
func (r *Reconciler) Run(ctx context.Context) {
	core.PollWake(ctx, "controlplane: reconcile", r.Resync, r.kick, r.timedReconcileOnce)
}

// timedReconcileOnce is ReconcileOnce with its duration recorded, so the cost
// of a pass is visible before and after the status watch makes passes more
// frequent (w5/m369).
func (r *Reconciler) timedReconcileOnce(ctx context.Context) error {
	start := time.Now()
	defer func() {
		end := time.Now()
		r.Metrics.Pass(end.Sub(start))
		r.watchKicks.passEnded(end, end.Sub(start))
	}()
	return r.ReconcileOnce(ctx)
}

// indexManagedApps keys the managed CRs by their app-id label so create /
// update / delete matching is namespace-agnostic (the CRs are spread across
// every `<ws>` namespace, ADR043).
//
// Two managed CRs sharing one id means a stray duplicate exists (see
// core.AppInOwnWorkspaceNamespace). Index the canonical CR so spec updates and
// status write-back target the live projection, never last-in-list order; log
// the loser every pass (the nag is the point) — it is invisible to the caller's
// update/delete matching and needs a manual finalizer-aware removal (its
// name-keyed finalizer teardown would otherwise purge the LIVE twin's registry
// repo + credentials).
func indexManagedApps(items []appv1alpha1.App) map[string]*appv1alpha1.App {
	byID := make(map[string]*appv1alpha1.App, len(items))
	for i := range items {
		id := items[i].Labels[LabelAppID]
		if id == "" {
			continue
		}
		cur, ok := byID[id]
		if !ok {
			byID[id] = &items[i]
			continue
		}
		keep, drop := &items[i], cur
		if core.AppInOwnWorkspaceNamespace(cur) {
			keep, drop = cur, &items[i]
		}
		log.Printf("controlplane: duplicate App CRs for %s: keeping %s/%s, ignoring stray %s/%s",
			id, keep.Namespace, keep.Name, drop.Namespace, drop.Name)
		byID[id] = keep
	}
	return byID
}

// refreshOpenDeployCloneSecret refreshes only a credential already serving
// this App's current repository. An old deploy of a different source cannot
// repoint the shared per-App Secret.
func (r *Reconciler) refreshOpenDeployCloneSecret(ctx context.Context, d DesiredApp, app *appv1alpha1.App, open []Deploy, now time.Time) {
	refresher, ok := r.CloneSecrets.(cloneSecretRefresher)
	if !ok || d.Repo == "" || d.Repo != app.Spec.Repo || d.TenantID != app.Labels[LabelTenant] || app.Spec.BuildSource != nil ||
		app.Spec.CloneSecret != appv1alpha1.CloneSecretName(app.Name) {
		return
	}
	var oldest time.Time
	for _, deploy := range open {
		if deploy.Deferred || deploy.AwaitingBuild || deploy.Repo != d.Repo {
			continue
		}
		switch deploy.Status {
		case DeployCreated, DeployQueued, DeployBuildInProgress:
			if oldest.IsZero() || deploy.CreatedAt.Before(oldest) {
				oldest = deploy.CreatedAt
			}
		}
	}
	if oldest.IsZero() {
		return
	}
	var secret corev1.Secret
	if err := r.Client.Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: app.Spec.CloneSecret}, &secret); err != nil {
		if !apierrors.IsNotFound(err) {
			log.Printf("controlplane: read clone credential for App %s: %v", app.Name, err)
		}
		return
	}
	if len(secret.Data["token"]) == 0 || secret.Annotations[ClonePublicRepoAnnotation] == "true" ||
		secret.Labels[appv1alpha1.LabelApp] != app.Name ||
		secret.Labels["app.kubernetes.io/managed-by"] != "bex-api" ||
		secret.Labels[appv1alpha1.LabelProtectedFromTenantMount] != appv1alpha1.ProtectedFromTenantMount {
		return
	}
	minted, err := time.Parse(time.RFC3339, secret.Annotations[CloneTokenMintedAtAnnotation])
	if err != nil {
		minted = oldest
	}
	if now.Sub(minted) < cloneTokenRefreshAge {
		return
	}
	if err := refresher.RefreshCloneSecret(ctx, &secret, d.TenantID, d.Repo); err != nil && !apierrors.IsConflict(err) && !apierrors.IsNotFound(err) {
		log.Printf("controlplane: refresh clone credential for App %s: %v", app.Name, err)
	}
}

// recordObservations writes back what this pass observed about one app: its
// open deploy's completion, its debounced service state, and its autoscaling
// facts.
//
// Deploy write-back (w2/m5): cur.Status still holds what this pass's List
// observed — the caller's Update only patches spec (status is a separate
// subresource) — so it's the right snapshot to decide the app's open deploy, if
// any, is done.
func (r *Reconciler) recordObservations(ctx context.Context, d DesiredApp, cur *appv1alpha1.App, open []Deploy) {
	for _, deploy := range open {
		r.recordDeploy(ctx, d, deploy, cur)
	}
	r.endCanceledInFlight(ctx, d.ID, cur, open)
	if len(open) == 0 {
		if fact, ok := r.servedReleasePullFailureFor(ctx, d.ID, cur); ok {
			if _, err := r.Store.InsertServiceEventFact(ctx, fact); err != nil {
				log.Printf("controlplane: record image-pull failure of the served release %s: %v", d.ID, err)
			}
		}
	}
	if fact, ok := imageUnavailableFact(d.ID, cur); ok {
		if _, err := r.Store.InsertServiceEventFact(ctx, fact); err != nil {
			log.Printf("controlplane: record the unavailable image of %s: %v", d.ID, err)
		}
	}
	r.settleResume(ctx, d.ID, cur)
	r.recordCanceledPreDeploy(ctx, d.ID, cur)
	// Before the sampled availability below, which leaves the failure to these
	// when a process exit explains it.
	if err := r.Store.InsertServiceEventFacts(ctx, instanceExitFacts(d.ID, cur)); err != nil {
		log.Printf("controlplane: record instance exits for %s: %v", d.ID, err)
	}
	obs := observedServiceStateFor(d.ID, cur, len(open) > 0)
	obs.SpecReadAt, obs.StatusReadAt = d.ReadAt, d.StatusReadAt
	obs = r.guardServiceObservation(ctx, obs)
	if _, err := r.Store.RecordObservedServiceState(ctx, obs); err != nil {
		log.Printf("controlplane: record observed service state %s: %v", d.ID, err)
	}
	r.recordAutoscalingObservations(ctx, d.ID, cur)
	r.recordPlatformRedeployFacts(ctx, d.ID, cur.Status.PlatformRedeploy)
	r.recordCronRunFactsWithImage(ctx, d.ID, cur.Status.Runs, cmp.Or(cur.Status.Image, cur.Spec.Image))
	r.recordInitialDeployHookFacts(ctx, d.ID, cur.Status.InitialDeployHook)
}

// settleResume finishes a Resume once its deploy has closed (w5/m773). Live,
// the suspension lifts, as Render's resumed service is back once that deploy
// is live: the row first, as every suspension write goes, logged for the event
// feed, which reports service_resumed now, then the App, which hands its host
// from the suspended answer to the release that went live; the platform's
// holds the resume lifts (a crash loop's, a billing cause's) go with the
// owner's, each logged as the platform's suspender_removed (w37/m977), but
// for the crash loop's that the Resume's audit row logged for a user who held
// none (w37/028). Any other close (a failed build, pre-deploy step or
// rollout, a cancel, a timeout) drops the marks and the service stays
// suspended, as its holds left it, so Resume retries; the feed logs back the
// suspender the Resume's audit row logged once the mark is gone (w5/203), and
// the platform's other holds, never lifted, log nothing. A mark
// that no longer names the App's rolling release is dropped too. The row is
// read again rather than taken from this pass's open list, so a close
// recordDeploy made on this pass, or deploys.Cancel made, settles now, and a
// release whose row is not written yet waits for it; a write that fails is
// retried on the next pass while the mark stands.
func (r *Reconciler) settleResume(ctx context.Context, appID string, app *appv1alpha1.App) {
	mark, marked := app.Annotations[appv1alpha1.AnnotationResumeReleaseGeneration]
	if !marked {
		return
	}
	lift := false
	// Dated after the deploy's close, so the feed reads the deploy's end
	// before the hold it leaves.
	settled := time.Now()
	if pending, ok := app.ResumeRollingRelease(); ok {
		id, err := r.Store.DeployIDByGeneration(ctx, appID, pending)
		if err != nil {
			log.Printf("controlplane: resume deploy of %s: %v", appID, err)
			return
		}
		// The release write lands before its deploy row: wait for the row.
		if id == "" {
			return
		}
		d, err := r.Store.GetDeploy(ctx, appID, id)
		if err != nil {
			log.Printf("controlplane: resume deploy %s: %v", id, err)
			return
		}
		if IsOpenDeployStatus(d.Status) {
			return
		}
		lift = d.Status == DeployLive
		if d.FinishedAt != nil && d.FinishedAt.After(settled) {
			settled = *d.FinishedAt
		}
	}
	// Live, the resume lifts its owner's hold and the platform's it recorded
	// (w37/m977), and the service comes back unless another hold still keeps
	// it down (w5/m776).
	lifts := append([]string{appv1alpha1.AnnotationUserSuspended}, app.ResumeLifts()...)
	resumed := lift && !app.SuspensionHeldWithout(lifts...)
	if resumed {
		if err := r.Store.SetAppSuspended(ctx, appID, false); err != nil {
			log.Printf("controlplane: lift the suspension of %s after its resume deploy: %v", appID, err)
			return
		}
		if logger, ok := r.Store.(SuspensionLogger); ok {
			if err := logger.RecordServiceSuspensionChange(ctx, appID, false, time.Now().UTC()); err != nil {
				log.Printf("controlplane: log the resume of %s: %v", appID, err)
			}
		}
	}
	before := app.DeepCopy()
	app.EndResume()
	if lift {
		app.LiftSuspension(lifts...)
	}
	if err := r.Client.Patch(ctx, app, client.MergeFromWithOptions(before, client.MergeFromWithOptimisticLock{})); err != nil {
		log.Printf("controlplane: settle the resume of %s: %v", appID, err)
		*app = *before
		return
	}
	// The platform's holds the resume lifted are the platform's facts, as a
	// sweeper's lift is: actor stuck_crashlooping or billing (w37/m977), but
	// for the crash loop's the Resume's own audit row logged for a user who
	// held none (w37/028).
	if lift {
		RecordPlatformSuspenders(ctx, r.Store, appID, ResumePlatformSuspenders(before), core.AppSuspenders(app), settled)
	}
	// The Resume logged suspender_removed when its deploy opened, and the
	// hold it logged, the user's or that crash loop's, stays: log it back
	// (w5/203). After the patch, so a Suspend that ended this resume first,
	// and logged its own suspender_added, is not logged twice.
	if !lift {
		RecordResumeKeptHold(ctx, r.Store, appID, mark, app, settled)
	}
}

// endCanceledInFlight ends the release still in flight past a newer one's cancel
// when its own deploy reads canceled: that cancel never reached the App. bex-api
// before w8-routine/640 could not say it, and a cancel of the newer deploy made
// at the same moment can still name as its survivor a release whose own cancel it
// did not see. Without this the operator runs the release on and may put it live.
// While the release's deploy is open, which is the usual case, nothing is read.
func (r *Reconciler) endCanceledInFlight(ctx context.Context, appID string, app *appv1alpha1.App, open []Deploy) {
	running, phase := app.Status.ReleaseGeneration, app.Status.Phase
	if (phase != appv1alpha1.PhaseBuilding && phase != appv1alpha1.PhaseDeploying) ||
		app.ReleaseCanceled(running) || servesGeneration(app, running) || !wentOnPastCancel(app, running) ||
		slices.ContainsFunc(open, func(d Deploy) bool { return d.Generation == running }) {
		return
	}
	id, err := r.Store.DeployIDByGeneration(ctx, appID, running)
	if err == nil && id != "" {
		var d Deploy
		if d, err = r.Store.GetDeploy(ctx, appID, id); err == nil && d.Status == DeployCanceled {
			err = CancelUnservedRelease(ctx, r.Client, app, running, nil, r.BuildNamespace, r.KpackNamespace)
		}
	}
	if err != nil && !errors.Is(err, ErrReleaseServes) {
		log.Printf("controlplane: end canceled release %s generation %d: %v", appID, running, err)
	}
}

// recordCanceledPreDeploy gives a canceled release's deploy the verdict of the
// pre-deploy step the cancel left running (w5/085). Its close settled the step
// "canceled", which is true only of a step that stopped; this one ran on, and
// the operator records how it ended under the release's generation. Only the
// release the cancel stamp names qualifies: a newer release's step stops an
// older one, and that row keeps "canceled". Repeats are no-ops in the store.
func (r *Reconciler) recordCanceledPreDeploy(ctx context.Context, appID string, app *appv1alpha1.App) {
	generation, ok := canceledReleaseGeneration(app)
	if !ok {
		return
	}
	status := preDeployStatusAt(app, generation)
	if _, ended := preDeployEndedStatus(status); !ended {
		return
	}
	_, finished := preDeployTimes(app)
	if _, err := r.Store.SettleCanceledPreDeploy(ctx, appID, generation, status, finished); err != nil {
		log.Printf("controlplane: settle canceled pre-deploy %s generation %d: %v", appID, generation, err)
	}
}

// recordCronRunFactsWithImage projects the operator's level-triggered run
// history into append-only facts. Both scheduled CronJob Jobs and manual RunAt
// Jobs appear in status.runs, so this path does not special-case how a run was
// requested. Stable source keys make every resync and process restart an
// idempotent replay. defaultImage is the image a failed pull names when its run
// records none.
func (r *Reconciler) recordCronRunFactsWithImage(ctx context.Context, appID string, runs []appv1alpha1.CronRun, defaultImage string) {
	var facts []ServiceEventFact
	for _, run := range cronRunsInOrder(runs) {
		facts = append(facts, cronRunFactsWithImage(appID, run, defaultImage)...)
	}
	if err := r.Store.InsertServiceEventFacts(ctx, facts); err != nil {
		log.Printf("controlplane: record cron-run facts for %s: %v", appID, err)
	}
}

// cronRunFactStep is how far a run's fact is held after the one it follows in
// the same second: the least the events feed tells apart.
const cronRunFactStep = time.Microsecond

// cronRunsInOrder is runs oldest first, with the moments that share a second in
// the order they happened (w3-routine/336). Kubernetes stamps a Job's start in
// whole seconds, so a run that waited for another starts at that run's ending,
// or before it when a cancel stamped the ending to the nanosecond, and the feed
// read such a pair in the order of the two Jobs' names. So a start is held just
// after the ending it shares a second with, and an ending just after its own
// run's start. A fact is recorded once: the feed's order, its cursors and the
// facts already stored stay as they are.
func cronRunsInOrder(runs []appv1alpha1.CronRun) []appv1alpha1.CronRun {
	out := CronRunsOldestFirst(runs)
	// hold puts *stamp, the moment at, just after last when they share a second
	// and at is not already the later.
	hold := func(stamp *string, at, last time.Time) time.Time {
		if at.IsZero() || at.After(last) || !at.Truncate(time.Second).Equal(last.Truncate(time.Second)) {
			return at
		}
		at = last.Truncate(cronRunFactStep).Add(cronRunFactStep)
		*stamp = at.Format(time.RFC3339Nano)
		return at
	}
	var ended time.Time // the last ending so far
	for i := range out {
		started, finished := cronRunMoments(out[i])
		started = hold(&out[i].StartedAt, started, ended)
		finished = hold(&out[i].FinishedAt, finished, started)
		if finished.After(ended) {
			ended = finished
		}
	}
	return out
}

// recordedCronRunStart and recordedCronRunEnd read a run's moments back from its
// facts as status.runs gave them, without what cronRunsInOrder held them by: a
// Job's start is always in whole seconds, and so is an ending within a few
// steps of one.
func recordedCronRunStart(at time.Time) time.Time { return at.UTC().Truncate(time.Second) }

func recordedCronRunEnd(at time.Time) time.Time {
	at = at.UTC()
	if whole := at.Truncate(time.Second); at.Sub(whole) < 10*cronRunFactStep {
		return whole
	}
	return at
}

// cronRunFactsWithImage projects one observed cron run into append-only facts:
// cron_job_run_started, cron_job_run_ended, and — when the run failed its image
// pull (w35/m932) — one image_pull_failed fact carrying the pulled image and
// w4/m669 cause/remedy sentence. Stable per-run source keys make re-reconciles
// and restarts idempotent. It returns only transitions the status proves
// happened: a start is emitted only with an observed StartedAt; terminal intent
// alone is insufficient and an ended fact waits for the operator's FinishedAt +
// terminal status.
func cronRunFactsWithImage(appID string, run appv1alpha1.CronRun, defaultImage string) []ServiceEventFact {
	if appID == "" || run.Name == "" {
		return nil
	}
	runID := ids.Derive(ids.CronRun, run.Name)
	var facts []ServiceEventFact
	if started, ok := parseObservedTime(run.StartedAt); ok {
		facts = append(facts, ServiceEventFact{
			SourceKey: cronRunSourceKey(appID, run.Name, cronRunStarted),
			AppID:     appID,
			Type:      EventFactCronRunStarted,
			At:        started,
			// The run's public id exists from the moment it starts (w4/259).
			RunID: runID,
		})
	}
	finished, ok := parseObservedTime(run.FinishedAt)
	if !ok {
		return facts
	}
	status := cronRunFactStatus(run.Status)
	if status == "" {
		return facts
	}
	ended := ServiceEventFact{
		SourceKey:             cronRunSourceKey(appID, run.Name, cronRunEnded),
		AppID:                 appID,
		Type:                  EventFactCronRunEnded,
		At:                    finished,
		Status:                status,
		RunID:                 runID,
		ContainerStartTracked: run.TracksContainerStart(),
	}
	if containerStarted, ok := parseObservedTime(run.ContainerStartedAt); ok {
		ended.ContainerStartedAt = &containerStarted
	}
	if status == EventStatusFailed {
		ended.ReasonCode, ended.ExitCode = RunFailureReasonCode(run.FailureReason), run.ExitCode
		if run.FailureReason == appv1alpha1.CronRunReasonOOMKilled {
			ended.MemoryLimit = run.MemoryLimit
		}
	}
	facts = append(facts, ended)
	if status == EventStatusFailed && run.FailureReason == appv1alpha1.CronRunReasonImagePullFailed {
		facts = append(facts, ServiceEventFact{
			SourceKey:  cronRunSourceKey(appID, run.Name, cronRunImagePullFailed),
			AppID:      appID,
			Type:       EventFactImagePullFailed,
			At:         finished,
			Image:      cmp.Or(run.Image, defaultImage),
			RunID:      runID,
			Message:    imagePullFailedCause(run.FailureMessage),
			ReasonCode: EventReasonImagePullBackoff,
		})
	}
	return facts
}

const (
	cronRunStarted         = "started"
	cronRunEnded           = "ended"
	cronRunImagePullFailed = "image_pull_failed"
)

// cronRunSourceKey is a cron run transition's fact source key. Its feed row's
// Key is "fact:" + this (ListServiceEvents), which CronRunNameFromStartedKey
// reads back.
func cronRunSourceKey(appID, runName, phase string) string {
	return "cron:" + appID + ":" + runName + ":" + phase
}

// JobRunEndedKey is the source key of a one-off job's job_run_ended fact.
func JobRunEndedKey(jobID string) string { return "job:" + jobID + ":run_ended" }

// JobIDFromRunEndedKey reads the job id back from a JobRunEndedKey; ok is
// false for any other key.
func JobIDFromRunEndedKey(key string) (string, bool) {
	id, ok := strings.CutPrefix(key, "job:")
	if !ok {
		return "", false
	}
	id, ok = strings.CutSuffix(id, ":run_ended")
	return id, ok && id != ""
}

// CronRunNameFromStartedKey recovers the run (Job) name from a cron-start feed
// row's Key. Starts recorded before w4/259 stored no run id, and the source key
// is insert-once, so the feed derives their id from the key instead. Anything
// not exactly "fact:cron:<appID>:<job name>:started" yields no name: a
// malformed key never manufactures an association.
func CronRunNameFromStartedKey(key string) (string, bool) {
	rest, ok := strings.CutPrefix(key, "fact:cron:")
	if !ok {
		return "", false
	}
	if rest, ok = strings.CutSuffix(rest, ":"+cronRunStarted); !ok {
		return "", false
	}
	// i <= 0: no separator, or an empty app id.
	i := strings.LastIndexByte(rest, ':')
	if i <= 0 || len(validation.IsDNS1123Subdomain(rest[i+1:])) > 0 {
		return "", false
	}
	return rest[i+1:], true
}

// RunFailureReasonCode maps an operator run failure reason (CronRunReason*)
// onto the closed service_event_facts reason_code vocabulary, or "" when none
// applies. Shared by cron_job_run_ended (w4/m114) and job_run_ended
// (w38/m1052).
func RunFailureReasonCode(reason string) string {
	switch reason {
	case appv1alpha1.CronRunReasonNonZeroExit:
		return EventReasonNonZeroExit
	case appv1alpha1.CronRunReasonOOMKilled:
		return EventReasonOOMKilled
	case appv1alpha1.CronRunReasonEvicted:
		return EventReasonEvicted
	case appv1alpha1.CronRunReasonDeadlineExceeded:
		return EventReasonTimedOut
	case appv1alpha1.CronRunReasonImagePullFailed:
		return EventReasonImagePullBackoff
	default:
		return ""
	}
}

func parseObservedTime(value string) (time.Time, bool) {
	if value == "" {
		return time.Time{}, false
	}
	at, err := time.Parse(time.RFC3339Nano, value)
	return at.UTC(), err == nil
}

// placeDesired gives d the project and environment that cur, its App, is to have,
// and reports whether they are cur's own rather than the row's. The row was read
// before the App, so a move in between shows on the App alone. Its label is the
// network identity of the service's pods, and is not taken back to where the
// service was. Nor is it taken to where a sync has yet to write the App with its
// settings, or back from there while the row is behind.
func (r *Reconciler) placeDesired(ctx context.Context, d *DesiredApp, cur *appv1alpha1.App) (left bool, err error) {
	if cur.Labels[core.LabelEnvironment] == d.EnvironmentID {
		return false, nil
	}
	row, err := r.Store.GetApp(ctx, d.ID)
	if err != nil || core.ServiceMoveOpen(cur, row.EnvironmentID) {
		d.ProjectID, d.EnvironmentID = cur.Labels[core.LabelProject], cur.Labels[core.LabelEnvironment]
		if err != nil && !errors.Is(err, ErrNotFound) {
			return true, fmt.Errorf("read the environment of App %s: %w", cur.Name, err)
		}
		return true, nil
	}
	d.ProjectID, d.EnvironmentID = row.ProjectID, row.EnvironmentID
	return false, nil
}

// ReconcileOnce drives one full pass: desired rows vs. existing managed CRs →
// create / update / delete, then copies each CR's status back to its row.
// Per-app failures are collected, not fatal — one bad row can't block the rest.
func (r *Reconciler) ReconcileOnce(ctx context.Context) error {
	// Taken before the desired rows are read: every observation this pass
	// records carries it, so a suspension flag written after the read wins
	// over the pass's older view (deferStaleSuspension).
	specReadAt := time.Now().UTC()
	desired, err := r.Store.ListDesiredApps(ctx)
	if err != nil {
		return fmt.Errorf("list desired apps: %w", err)
	}
	// The managed CRs are spread across every `<ws>` namespace (ADR043), so the
	// list must be cluster-wide (still filtered to our managed-by label). The
	// byID index keys on the unique app-id label, so create/update/delete
	// matching is namespace-agnostic.
	//
	// statusReadAt is taken before the List, so every status it returns is at
	// least that new. Every observation this pass records carries it, and one
	// whose status is older than what the event checkpoint already holds
	// records nothing (staleStatus, w3-routine/250).
	statusReadAt := time.Now().UTC()
	var existing appv1alpha1.AppList
	if err := r.Client.List(ctx, &existing, client.MatchingLabels{LabelManagedBy: ManagedByValue}); err != nil {
		return fmt.Errorf("list App CRs: %w", err)
	}
	byID := indexManagedApps(existing.Items)
	// One query for every app's open deploy (not one per app in the loop
	// below). Overlap handling intentionally permits one executing row plus one
	// latest-pending row for an App, so retain the full per-App slice.
	openDeploys, err := r.Store.ListOpenDeploys(ctx)
	if err != nil {
		return fmt.Errorf("list open deploys: %w", err)
	}
	openByApp := make(map[string][]Deploy, len(openDeploys))
	for _, d := range openDeploys {
		// A deferred deploy or build-pending deploy has no release to observe
		// until it runs; its own worker or build fan-out promotes or cancels it.
		if d.Deferred || d.AwaitingBuild {
			continue
		}
		openByApp[d.AppID] = append(openByApp[d.AppID], d)
	}

	if reaper, ok := r.Store.(interface {
		ReapTerminalBuildAwaitingDeploys(context.Context) (int64, error)
	}); ok {
		if _, err := reaper.ReapTerminalBuildAwaitingDeploys(ctx); err != nil {
			log.Printf("controlplane: reap terminal build awaiting deploys: %v", err)
		}
	}

	r.resyncBuildFanouts(ctx, desired, byID)

	var errs []error
	seen := make(map[string]bool, len(desired))
	rules := r.readWorkspaceRules(ctx)
	if rules.err != nil {
		errs = append(errs, rules.err)
	}
	strays := strayMembers{}
	for _, d := range desired {
		d.ReadAt, d.StatusReadAt = specReadAt, statusReadAt
		seen[d.ID] = true
		if d.CreationPending {
			r.settleAbandonedDeploys(ctx, d, openByApp[d.ID], byID[d.ID])
			continue
		}
		open := openByApp[d.ID]
		cur, ok := byID[d.ID]
		if !ok {
			errs = append(errs, r.reconcileOnceCreateApp(ctx, d, open, rules, strays)...)
			continue
		}
		errs = append(errs, r.reconcileOnceUpdateApp(ctx, d, cur, open, rules, strays, specReadAt)...)
	}
	// Rows deleted from Postgres → delete their projected CR. The List above is
	// CLUSTER-scoped and app ids are per-database xids, so another control
	// plane's Apps are never in `seen` — without the ownership filter two
	// `dev-N` harnesses delete and recreate each other's App CRs on every
	// resync, flapping the tenant Deployments behind them (w6/m39, the App-side
	// half of the namespace bug in .pm/w3/017.md).
	//
	// Ownership is not enough (w10/m778): an empty, restored or foreign
	// database under this identity has no row for the cluster's Apps either.
	// Only an App whose deletion the database recorded is deleted, and only
	// when the pass's deletions pass the guard (ADR003 § Deleting only what the
	// database deleted).
	errs = append(errs, r.reconcileOncePruneApps(ctx, byID, seen)...)
	// Datastores have no desired row here. Their sibling pass records observed
	// state and repairs only provably stale project/environment references.
	if err := r.reconcileDatastores(ctx, strays, rules); err != nil {
		errs = append(errs, err)
	}
	if err := r.repairWorkspaceRules(ctx, rules.strays); err != nil {
		errs = append(errs, err)
	}
	if err := r.repairRules(ctx, strays); err != nil {
		errs = append(errs, err)
	}
	// Product sampling gets one shared pass budget AFTER deployment/lifecycle
	// write-back, not a fresh timeout per App ahead of critical reconciliation.
	if r.ProductObserver != nil {
		r.reconcileOnceObserveProducts(ctx, desired, byID, seen)
	}
	return errors.Join(errs...)
}

// reconcileOnceCreateApp creates the App CR missing for row d and settles its
// abandoned deploys. It returns the error the pass collects, if any.
func (r *Reconciler) reconcileOnceCreateApp(ctx context.Context, d DesiredApp, open []Deploy, rules *workspaceRules, strays strayMembers) []error {
	var errs []error
	app, err := r.createApp(ctx, d, rules)
	if err != nil {
		errs = append(errs, fmt.Errorf("create App %s/%s: %w", d.TenantName, d.Name, err))
	} else {
		// Its rules are from the start of the pass, and a change since
		// found no App to give the new ones.
		strays.add(d.EnvironmentID, app)
		rules.strays = append(rules.strays, app)
	}
	// The CR is missing from this pass's List: no rollout record to honor.
	r.settleAbandonedDeploys(ctx, d, open, nil)
	return errs
}

// reconcileOnceUpdateApp converges row d's existing App CR cur: its spec and
// labels re-projected, its strays noted and its observations recorded. It
// returns the errors the pass collects, in the order they arose.
func (r *Reconciler) reconcileOnceUpdateApp(ctx context.Context, d DesiredApp, cur *appv1alpha1.App, open []Deploy, rules *workspaceRules, strays strayMembers, specReadAt time.Time) []error {
	var errs []error
	// Never converge another control plane's App (w6/m39): re-stamping it to
	// our identity would let the delete pass below legitimately reap it
	// later, bypassing the ownership guard in one hop. Deliberately not
	// ownedBy — an UNLABELED App must stay adoptable (that is how a pre-m39
	// CR gains its label), while only the default identity may prune one.
	if owner := cur.Labels[ControlPlaneLabel]; owner != "" && owner != r.identity() {
		errs = append(errs, fmt.Errorf("App %s belongs to control plane %q, not %q", cur.Name, owner, r.identity()))
		// Another plane rolls this release; its recorded start is the
		// honest clock for our row, delaying the backstop but never
		// advancing the row.
		r.settleAbandonedDeploys(ctx, d, open, cur)
		return errs
	}
	// A row created before the type column existed (migration 0095) learns
	// its type from its own live CR, which has carried spec.type all along —
	// so the projector's create path can rebuild it correctly if the CR ever
	// goes missing. One write per row, ever: the healed row comes back typed
	// on the next pass. Failures are logged, not fatal.
	if d.Type == "" && cur.Spec.Type != "" {
		if _, err := r.Store.BackfillAppType(ctx, d.ID, cur.Spec.Type); err != nil {
			log.Printf("controlplane: backfill type for %s: %v", cur.Name, err)
		}
	}
	openMove, err := r.placeDesired(ctx, &d, cur)
	if err != nil {
		errs = append(errs, err)
	}
	// Project desired spec only; observed status (phase/url) is read from
	// the CR by bex-api, never copied back into Postgres. Labels are
	// re-stamped so a LabelTenant value change migrates without a relabel.
	want := projectSpec(d)
	checkedImageVersion, versionErr := strconv.ParseInt(cur.Annotations[resourcemeta.AnnotCheckedImageVersion], 10, 64)
	if cur.Annotations[resourcemeta.AnnotCheckedDeployReceipt] != "" ||
		(versionErr == nil && checkedImageVersion >= 0 && d.SourceRevision <= checkedImageVersion) {
		// Receipt cleanup can finish between the row and CR snapshots. Keep
		// ignoring the consumed image until the row snapshot is newer, while
		// continuing to project all other owned intent.
		want.Image = cur.Spec.Image
	}
	if id := want.RegistryCredentialID; id != nil && *id != "" && equalStringPtrs(cur.Spec.RegistryCredentialID, id) &&
		cur.Spec.ExternalRegistryPullSecret == appv1alpha1.LegacyExternalRegistryPullSecretName(cur.Name) {
		// A service that went live before per-credential Secrets keeps the
		// legacy one while its credential stands: renaming it would roll
		// every credentialed service onto a Secret only its next deploy
		// materializes (w8/m529).
		want.ExternalRegistryPullSecret = cur.Spec.ExternalRegistryPullSecret
	}
	before := cur.Spec
	specChanged := applyOwnedSpec(&cur.Spec, want)
	labelsChanged := stampLabels(cur, d, r.identity(), r.ManagedOIDC)
	if !openMove && core.ServiceMoveOver(cur, d.EnvironmentID) {
		labelsChanged = core.EndServiceMove(cur)
	}
	if specChanged || labelsChanged {
		err := holdCopiedSource(cur, before)
		if err == nil {
			err = r.Client.Update(ctx, cur)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("update App %s: %w", cur.Name, err))
			// The CR was read but not converged: its rollout record still
			// times the row, so a transient update failure cannot close a
			// live rollout's deploy before the operator's window ends.
			r.settleAbandonedDeploys(ctx, d, open, cur)
			return errs
		}
	}
	// d has the rules of the row's environment, not of one the App is left in.
	if openMove || !d.EnvironmentRules.enforcedBy(cur, d.EnvironmentID) {
		strays.add(d.EnvironmentID, cur)
	}
	if !rules.enforcedBy(cur) {
		rules.strays = append(rules.strays, cur)
	}
	r.refreshOpenDeployCloneSecret(ctx, d, cur, open, specReadAt)
	r.recordObservations(ctx, d, cur, open)
	return errs
}

// reconcileOncePruneApps deletes the owned App CRs whose rows the database
// recorded deleted, as far as the prune guard admits. It returns the errors
// the pass collects, in the order they arose.
func (r *Reconciler) reconcileOncePruneApps(ctx context.Context, byID map[string]*appv1alpha1.App, seen map[string]bool) []error {
	var errs []error
	var orphans []pruneOrphan
	ownedWorkspaces := map[string]bool{}
	for id, cur := range byID {
		if !ownedBy(cur.Labels, r.identity()) {
			continue
		}
		ownedWorkspaces[cur.Namespace] = true
		if seen[id] {
			continue
		}
		// `desired` was read BEFORE the CR list, so a service created between
		// the two reads has a complete App but no row in this pass. Deleting on
		// that stale absence let the next pass recreate it from the row alone,
		// dropping its predeploy/health/env-secret settings. Only a
		// fresh, definitive not-found makes the App an orphan; any other read
		// error keeps it for a later pass.
		if _, err := r.Store.GetApp(ctx, id); !errors.Is(err, ErrNotFound) {
			if err != nil {
				errs = append(errs, fmt.Errorf("confirm App %s is orphaned: %w", cur.Name, err))
			}
			continue
		}
		recorded, err := r.Store.AppDeletionRecorded(ctx, id)
		if err != nil {
			errs = append(errs, fmt.Errorf("confirm App %s was deleted: %w", cur.Name, err))
			continue
		}
		if !recorded {
			r.Prune.refuse(pruneKindApp, pruneRefusedNoTombstone, cur)
			continue
		}
		orphans = append(orphans, pruneOrphan{obj: cur, workspace: cur.Namespace})
	}
	for _, o := range r.Prune.admit(pruneKindApp, orphans, len(ownedWorkspaces)) {
		// Bound to the UID this pass observed: an App recreated under the same
		// name since the list is not this orphan, and answers Conflict.
		uid := o.obj.GetUID()
		err := r.Client.Delete(ctx, o.obj, client.Preconditions{UID: &uid})
		switch {
		case err == nil || apierrors.IsNotFound(err):
			delete(r.unhealthySince, o.obj.GetLabels()[LabelAppID])
		case !apierrors.IsConflict(err):
			errs = append(errs, fmt.Errorf("delete App %s: %w", o.obj.GetName(), err))
		}
	}
	return errs
}

// reconcileOnceObserveProducts samples the pass's owned Apps for product
// analytics under one shared budget, starting where the last pass stopped.
func (r *Reconciler) reconcileOnceObserveProducts(ctx context.Context, desired []DesiredApp, byID map[string]*appv1alpha1.App, seen map[string]bool) {
	analyticsCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	start := 0
	if len(desired) > 0 {
		start = r.productObservationCursor % len(desired)
	}
	for offset := 0; offset < len(desired); offset++ {
		if analyticsCtx.Err() != nil {
			break
		}
		index := (start + offset) % len(desired)
		d := desired[index]
		r.productObservationCursor = (index + 1) % len(desired)
		if cur := byID[d.ID]; !d.CreationPending && cur != nil && seen[d.ID] && ownedBy(cur.Labels, r.identity()) {
			r.ProductObserver(analyticsCtx, d, cur)
		}
	}
	cancel()
}

// settleAbandonedDeploys closes an app's open deploy rows that are past their
// gate timeout when this pass could not converge the App CR (w6/m95). cur is
// the CR read this pass, or nil when the pass never read one: an
// update_in_progress row is timed from its release's recorded rollout start
// whenever that record is available (w5/m817), so a pass that read the CR but
// failed to update it must not close a live rollout's deploy before the
// operator's whole-release window ends.
//
// Every OTHER path to a terminal state runs inside recordDeploy, which
// ReconcileOnce reaches only after the CR is found, owned, and converged. Four
// `continue`s skip it: the create has not completed, the CR is missing
// from the List, it belongs to another control plane, or the spec Update failed.
// Each is normally transient and the next pass observes the row — but none of them is GUARANTEED to clear, and
// while one persists the deploy row is not merely un-advanced, it is
// unevaluated: the gate timeout that is supposed to be the last backstop never
// runs. That is how a build_in_progress row becomes permanent rather than
// 35-minutes-wrong, which is the difference this milestone exists to close.
//
// Deliberately only the timeout close, never a phase advance: with no CR read
// this pass there is no live evidence to project, and the deploy's own last
// observed phase is the only thing to be honest about. Sub-timeout rows are
// left exactly as they were, so a brief transient costs nothing.
func (r *Reconciler) settleAbandonedDeploys(ctx context.Context, d DesiredApp, open []Deploy, cur *appv1alpha1.App) {
	for _, deploy := range open {
		if !r.deployTimedOut(d, deploy, cur) {
			continue
		}
		status := timedOutDeployStatus(deploy)
		reason := abandonedDeployReason(status)
		if d.CreationPending {
			reason = "the initial service configuration was not committed within the deployment window"
		}
		ok, err := r.Store.TransitionDeploy(ctx, deploy.ID, status, RanImage{}, reason, "", "", nil)
		if err != nil {
			log.Printf("controlplane: settle abandoned deploy %s to %s: %v", deploy.ID, status, err)
			continue
		}
		// A failure the tenant is never told about is barely better than a row
		// that never closes, so this close notifies on the same terms as
		// recordDeploy's, the per-service override the App CR carries
		// included. Only a pass that read no CR leaves the policy fields
		// empty, which the notifier reads as "default".
		if ok && r.DeployNotifier != nil {
			n := DeployNotification{
				TenantID:      d.TenantID,
				AppName:       d.Name,
				Status:        status,
				DeployID:      deploy.ID,
				CommitMessage: deploy.CommitMessage,
				CommitSHA:     deploy.Commit,
				RepoURL:       d.Repo,
				FailureReason: reason,
			}
			if cur != nil {
				n.NotifyOnFail = cur.Spec.NotifyOnFail
				n.NotificationsToSend = cur.Spec.NotificationsToSend
			}
			go r.DeployNotifier.NotifyDeploy(context.WithoutCancel(ctx), n)
		}
	}
}

// recordDeploy projects the current generation's observable App/Job facts onto
// one legal deploy transition. Sampling can skip a fast phase, but it can never
// invent one: the transition model accepts forward skips and rejects regressions.
// A rollout that stays open past DeployGateTimeout settles to the failure for
// its last observed phase (the health-gate timeout remains the mechanism for an
// ImagePullBackOff that otherwise stays Deploying forever). Store errors are
// logged, not fatal: deploy bookkeeping must never block App CR reconciliation.
func (r *Reconciler) recordDeploy(ctx context.Context, d DesiredApp, open Deploy, cur *appv1alpha1.App) {
	timedOut := r.deployTimedOut(d, open, cur)
	status := observedDeployStatus(open, cur, timedOut)
	// The gate closing a rollout the operator has not settled ends its release
	// first (w5/m817), as a suspend's close does: otherwise the operator rolls
	// on and a release whose deploy reads update_failed goes live. On Render a
	// failed deploy is final and the previous release keeps serving. Stamped
	// before the close for the same reason: a stamp that fails leaves the pass
	// nothing to undo, and the row closes on a later pass. A release that
	// serves by the time the stamp is decided is not failed at all. A
	// reconciler built without a cluster client (store-only fixtures) has no
	// App to stamp.
	if r.Client != nil && gateAbandonsRollout(open, cur, status, timedOut) {
		if err := CancelUnservedRelease(ctx, r.Client, cur, open.Generation, nil, r.BuildNamespace, r.KpackNamespace); err != nil {
			if !errors.Is(err, ErrReleaseServes) {
				log.Printf("controlplane: end timed-out release %s: %v", open.ID, err)
			}
			return
		}
	}
	// A suspend ends the release, not just its row (w5/m114): without the
	// stamp, Resume rolls it with no open row and its pre-deploy runs. Stamped
	// before anything records this close — the build_ended fact included — so
	// a stamp that fails leaves the pass nothing to undo; it tries again next
	// pass while the suspension lasts.
	suspendEnded := status == DeployCanceled && cur.Status.ReleaseGeneration <= open.Generation && suspendEndsRollout(open, cur)
	if suspendEnded {
		// The row is the suspension's truth, read again: a pass that read it
		// before a resume puts the suspension back on the App, and would end the
		// deploy that followed the resume.
		if row, err := r.Store.GetApp(ctx, open.AppID); err != nil || !row.Suspended {
			if err != nil {
				log.Printf("controlplane: confirm the suspension that ends %s: %v", open.ID, err)
			}
			return
		}
		if err := CancelRelease(ctx, r.Client, cur, open.Generation, nil, r.BuildNamespace, r.KpackNamespace); err != nil {
			log.Printf("controlplane: cancel suspended release %s: %v", open.ID, err)
			return
		}
	}
	observedGeneration := appReleaseGeneration(cur)
	matchesObservedRelease := observedGeneration == 0 || open.Generation == 0 || observedGeneration == open.Generation
	// w4/089: a reconciler cancel is a supersede-class close (user cancel goes
	// through deploys.Cancel / CloseDeploy, reaching here only to heal a close
	// that failed after its stamp), or the end of a rollout a user suspend
	// interrupted (w4/m171). Resolve the neutral cancel_reason before recording
	// build_ended facts so only genuine supersessions carry EventReasonSuperseded
	// (w37/024).
	cancelReason := r.deployCancelReason(ctx, open, cur, status, suspendEnded)
	r.recordReleaseFacts(ctx, d, open, cur, status, cancelReason, matchesObservedRelease)
	r.stampReleaseRecords(ctx, open, cur, matchesObservedRelease)
	if status == "" {
		return
	}
	// ran backfills Deploy.ResolvedImage (Rollback's restore target, w2/m10)
	// only on a genuine live convergence — cur.Status.Image is the image the
	// operator actually ran, whether resolved from a build or taken straight
	// from spec.image — and Deploy.ImageSHA with the digest the operator
	// recorded for this row's own release (w8/m122). Left empty on a
	// failed/timed-out close: a deploy that never went live is correctly never
	// a valid rollback target, and ran no digest.
	ran := r.ranImage(ctx, open, cur, status, matchesObservedRelease)
	// w9/011: a failing close carries its actionable cause rather than an opaque
	// terminal state; deployCloseFailureReason owns the sourcing order.
	failureReason, failureCode := deployCloseFailureReason(cur, open, status, matchesObservedRelease)
	// A row first seen past its start stamps started_at from the operator's
	// generation-attributed record of it, never from this transition's clock:
	// the build window (w6/m123, w4/m156; w8/287's deploy that waited behind a
	// failed one read queued through a 50 s build), else a failed pre-deploy
	// step's start (w4/316), else the dispatch of a release with no build (a
	// prebuilt image, a restart, a rollback, a config change reusing the
	// artifact: w4/449 for a live close, w4/609 for one still rolling, which
	// otherwise started 7–10 s after its instance was running, w5/m369).
	// Without that evidence the start stays unknown. The records have second
	// precision, so a start is held at the row's creation: "==> Deploy queued"
	// always comes first.
	startedAt := deployStartedAt(cur, open, status)
	// w9/m345: a build refused for exhausted pipeline minutes is Render's
	// pipeline_minutes_exhausted, beside the deploy_ended this close records.
	// Written before the close, so a failed write leaves the row open and the
	// next pass retries both, instead of closing a refusal no event names.
	if fact, ok := pipelineMinutesExhaustedFact(open, cur, status); ok {
		if _, err := r.Store.InsertServiceEventFact(ctx, fact); err != nil {
			log.Printf("controlplane: record pipeline minutes exhausted %s: %v", open.ID, err)
			return
		}
	}
	ok, err := r.Store.TransitionDeploy(ctx, open.ID, status, ran, failureReason, failureCode, cancelReason, startedAt, deployCloseEnd(cur, open, status))
	if err != nil {
		log.Printf("controlplane: transition deploy %s to %s: %v", open.ID, status, err)
		return
	}
	// The pass that closed the row starts the fan-out at once; the resync
	// (resyncBuildFanouts) finishes one a restart interrupted. Backgrounded: it
	// does API and store I/O per service.
	if ok && status == DeployLive && d.Type == TypeBuildSource && r.BuildFanout != nil {
		r.startFanout(ctx, BuiltSource{
			TenantID: d.TenantID, CarrierID: d.ID, DeployID: open.ID, BuildDeployScope: open.BuildDeployScope, Commit: open.CommitInfo(), Namespace: cur.Namespace, Carrier: cur.Name, Image: cur.Status.Image,
		})
	}
	// Notify only the pass that actually closed the row (ok) — a race with a
	// concurrent Cancel must fire at most one notification for this deploy,
	// matching CloseDeploy's own idempotency guard. Backgrounded: NotifyDeploy
	// does per-recipient network I/O (an identity lookup + an SMTP send each),
	// which must not block ReconcileOnce's loop over every OTHER app in this
	// pass. context.WithoutCancel detaches from ctx's deadline — ctx is
	// ReconcileOnce's per-pass context and may already be gone by the time a
	// slow relay would otherwise get to send.
	if ok && r.DeployNotifier != nil && IsTerminalDeployStatus(status) && status != DeployCanceled {
		go r.DeployNotifier.NotifyDeploy(context.WithoutCancel(ctx), DeployNotification{
			TenantID:            d.TenantID,
			AppName:             d.Name,
			Status:              status,
			DeployID:            open.ID,
			CommitMessage:       open.CommitMessage,
			CommitSHA:           open.Commit,
			RepoURL:             cur.Spec.Repo,
			FailureReason:       failureReason,
			NotifyOnFail:        cur.Spec.NotifyOnFail,
			NotificationsToSend: cur.Spec.NotificationsToSend,
		})
	}
}

// deployCancelReason is the neutral cancel_reason a canceled close records,
// empty for any other close and for a user cancel.
func (r *Reconciler) deployCancelReason(ctx context.Context, open Deploy, cur *appv1alpha1.App, status string, suspendEnded bool) string {
	cancelReason := ""
	if status == DeployCanceled {
		switch {
		case suspendEnded, endedBySuspend(open, cur):
			cancelReason = suspendCancelReason
		case releaseCanceledFor(open, cur):
			// A cancel whose stamp landed but whose row did not close (deploys.Cancel
			// failing after CancelRelease): a user cancel carries no reason.
		case endedWithNewerCancel(open, cur):
			cancelReason = r.canceledAlongReason(ctx, open, cur)
		default:
			cancelReason = r.supersededCancelReason(ctx, open, cur)
		}
	}
	return cancelReason
}

// recordReleaseFacts records what the pass observed of the row's release: its
// pre-deploy status, stall, image-pull failure and lifecycle facts when the
// row is the observed release, else the build facts that close an older row.
func (r *Reconciler) recordReleaseFacts(ctx context.Context, d DesiredApp, open Deploy, cur *appv1alpha1.App, status, cancelReason string, matchesObservedRelease bool) {
	if matchesObservedRelease {
		// Project the pre-deploy step's outcome (w1/m33) onto the matching row
		// first, so a migration failure is recorded even on the same pass that
		// closes the deploy update_failed. A future queued row must never inherit
		// the executing release's pre-deploy evidence.
		if pds := preDeployStatusFor(cur); pds != "" {
			if _, err := r.Store.SetDeployPreDeployStatus(ctx, open.ID, pds); err != nil {
				log.Printf("controlplane: set pre-deploy status %s: %v", open.ID, err)
			}
		}
		// w4/m112: project the operator's own stall diagnosis onto the OPEN
		// row, so the deploy page can say "the health check is failing on
		// GET /qa-bogus-health" instead of a bare "In Progress" for the whole
		// 900s budget. Deliberately NOT a service event fact: the w3/m78
		// exclusion exists so an in-progress window mints no outage, and a
		// stall must not page anyone, fire a server_failed webhook, or push a
		// notification. It is an observation on the row, cleared by
		// TransitionDeploy the moment the row goes terminal.
		// An auto-hibernate park says nothing about the rollout, so it keeps the
		// last diagnosis rather than clearing it: that diagnosis is what the row
		// closes with when no verdict follows (w6/m147). A user suspend ends the
		// rollout instead (suspendEndsRollout).
		if stall, ok := deployStallObservation(cur); ok {
			if err := r.Store.SetDeployStallReason(ctx, open.ID, stall, d.StatusReadAt); err != nil {
				log.Printf("controlplane: set stall reason %s: %v", open.ID, err)
			}
		}
		if fact, ok := observedImagePullFailure(open, cur); ok {
			if _, err := r.Store.InsertServiceEventFact(ctx, fact); err != nil {
				log.Printf("controlplane: record image-pull failure %s: %v", open.ID, err)
			}
		}

		// Build and pre-deploy beats surface as distinct timeline events (w7/m66),
		// derived from the same observed state — emitted before the no-transition
		// early return so a still-building or still-pre-deploying deploy is recorded.
		r.recordLifecycleFacts(ctx, d, open, cur, status)
	} else if status != "" && d.Repo != "" && !StaticRestoreRelease(cur, open.Generation) {
		// A lower-generation row can be settled canceled after the reconciler
		// missed its final observation. Its own stored phase is enough to close
		// the build lifecycle, but the current release's pre-deploy/image evidence
		// must not be copied onto it.
		for _, fact := range buildLifecycleFacts(open, status, recordedBuildWindow(cur, open), nil) {
			// w4/089, w37/024: mark a canceled build_ended fact as superseded only
			// when a newer deploy actually superseded it (never on a user cancel,
			// suspend, canceled-along-with, or restart cancel).
			if status == DeployCanceled && fact.Type == EventFactBuildEnded && fact.Status == EventStatusCanceled && isSupersededCancelReason(cancelReason) {
				fact.ReasonCode = EventReasonSuperseded
			}
			if _, err := r.Store.InsertServiceEventFact(ctx, fact); err != nil {
				log.Printf("controlplane: record lifecycle fact %s: %v", fact.SourceKey, err)
			}
		}
	}
}

// stampReleaseRecords copies onto the row the operator's records of its own
// release that its deploy log narrates: the clone, the rollout, the
// pre-deploy run, the rollback runtime and a queued dependency wait. Each is
// stamped before the transition can start or close the row.
func (r *Reconciler) stampReleaseRecords(ctx context.Context, open Deploy, cur *appv1alpha1.App, matchesObservedRelease bool) {
	// w6/m771, w6/223, w6/225: how the operator cloned this row's own release,
	// and for a direct static publish when its clone started and checked out.
	// Stamped before the transition below can record the row's start or close,
	// so the log of a row whose clone writes Render's clone lines never shows
	// `==> Building from` beside them, and a direct publish carries its clone
	// moments as soon as they are observed. A direct publish that handed its
	// release to the build restamps the row build (w6/m786).
	if rec := cloneLinesFor(cur, open.Generation); cloneLinesNeedsUpdate(open, rec) {
		if err := r.Store.SetDeployCloneLines(ctx, open.ID, rec); err != nil {
			log.Printf("controlplane: set deploy clone lines %s: %v", open.ID, err)
		}
	}
	// w32/m560: the operator's record of this row's own release rollout, which
	// its deploy log narrates. Stamped before the transition below can close
	// the row, so a rollout that went live between two passes keeps its lines,
	// and from the record's generation alone: a superseded row's rollout is
	// still its own.
	if rollout, ok := releaseRolloutFor(cur, open.AppID, open.Generation); ok && !open.Rollout.holds(rollout) {
		if err := r.Store.SetDeployRollout(ctx, open.ID, rollout); err != nil {
			log.Printf("controlplane: set deploy rollout %s: %v", open.ID, err)
		}
	}
	// w32/m572: the operator's record of this row's own pre-deploy step, for
	// the same log and on the same terms: before the close a failed step
	// brings, and from the record's generation alone.
	if run, ok := preDeployRunFor(cur, open.Generation); ok && !open.PreDeployRun.holds(run) {
		if err := r.Store.SetDeployPreDeployRun(ctx, open.ID, run); err != nil {
			log.Printf("controlplane: set deploy pre-deploy run %s: %v", open.ID, err)
		}
	}
	// w35/m1080: the operator's native runtime base decision for a rollback
	// release, stamped before close so the deploy log names which runtime base
	// ran or why the target's original image was kept.
	if note := rollbackRuntimeFor(cur, open.Generation); note != "" && open.RollbackRuntimeNote == "" {
		if err := r.Store.SetDeployRollbackRuntime(ctx, open.ID, note); err != nil {
			log.Printf("controlplane: set deploy rollback runtime %s: %v", open.ID, err)
		}
	}
	// w8-routine/m988: what this row's own static publish left out because
	// the store cannot name it, stamped before the transition below closes
	// the row live, so its log names each file before `==> Your site is
	// live 🎉`.
	if rec, ok := unpublishedFor(cur, open.Generation); ok && open.Unpublished == nil {
		if err := r.Store.SetDeployUnpublished(ctx, open.ID, rec); err != nil {
			log.Printf("controlplane: set deploy unpublished files %s: %v", open.ID, err)
		}
	}
	// w22/073: a linked datastore or service the row's own release waits
	// for while the row is queued, kept on the row so its log keeps the wait
	// line once the deploy starts. Stamped before the transition below takes
	// the row out of the queue.
	if wait, ok := queuedDependencyWait(open, cur); ok && matchesObservedRelease {
		if err := r.Store.AddDeployQueuedWait(ctx, open.ID, wait); err != nil {
			log.Printf("controlplane: add deploy queued wait %s: %v", open.ID, err)
		}
	}
}

// ranImage is what a live close records the row ran; empty for any other
// close.
func (r *Reconciler) ranImage(ctx context.Context, open Deploy, cur *appv1alpha1.App, status string, matchesObservedRelease bool) RanImage {
	var ran RanImage
	if status == DeployLive {
		switch {
		case matchesObservedRelease:
			ran.Ref = cur.Status.Image
		case servesGeneration(cur, open.Generation):
			ran.Ref = r.servedReleaseImage(ctx, cur, open.Generation)
		}
		ran.SHA = releaseImageDigest(cur, open.Generation)
		ran.DetectedHTTPPort = releaseHTTPPort(cur, open.Generation, ran.Ref)
		ran.Commit = builtCommit(cur, ran.Ref)
		ran.URLs = liveURLs(cur)
	}
	return ran
}

// deployStartedAt is the start a transition to status stamps from the
// operator's records, nil when they hold none.
func deployStartedAt(cur *appv1alpha1.App, open Deploy, status string) *time.Time {
	var startedAt *time.Time
	switch status {
	case DeployBuildFailed:
		startedAt = buildRunStart(cur, open)
	case DeployPreDeployInProgress, DeployUpdateInProgress, DeployLive:
		if startedAt = buildRunStart(cur, open); startedAt == nil {
			startedAt = releaseDispatchStart(cur, open)
		}
	case DeployPreDeployFailed:
		if startedAt = buildRunStart(cur, open); startedAt == nil {
			startedAt = failedPreDeployStart(cur, open)
		}
	}
	if startedAt != nil && startedAt.Before(open.CreatedAt) {
		startedAt = &open.CreatedAt
	}
	return startedAt
}

// deployCloseFailureReason picks the failure_reason (+ optional event code)
// stamped on a failing close. For build_failed the durable Build condition is
// read first (w6/m100): it names this row's own error via its release-generation
// attribution, and since w6/m124 it is the only place that error lives when a
// prior release keeps the service's phase Running — the Ready condition then
// describes the release that kept serving, not the failed build. The current
// generation's Ready condition stays the fallback for an App that failed under
// a pre-m100 operator, then the build-window line. pre_deploy_failed reads the
// operator's durable status.preDeploy verdict first, for the same two reasons
// (w1/m149); rollout failures keep reading the matching generation's Ready
// condition.
// deployCloseFailureReason is deployCloseFailureReasonFrom made storable:
// the reason is written to the deploys.failure_reason text column, which
// Postgres refuses to hold NUL or invalid UTF-8 (SQLSTATE 22021) — and a
// condition message quoting a container's output can carry either, which
// would fail the transition every pass and leave the row open forever.
func deployCloseFailureReason(cur *appv1alpha1.App, open Deploy, status string, matchesObservedRelease bool) (string, string) {
	msg, code := deployCloseFailureReasonFrom(cur, open, status, matchesObservedRelease)
	return storable(msg), code
}

func deployCloseFailureReasonFrom(cur *appv1alpha1.App, open Deploy, status string, matchesObservedRelease bool) (string, string) {
	switch {
	case status == DeployBuildFailed:
		if msg, _ := recordedBuildFailure(cur, open.Generation); msg != "" {
			return msg, ""
		}
		if matchesObservedRelease {
			return failureReasonFor(cur, status)
		}
		return timedOutDeployReason(status), ""
	case status == DeployPreDeployFailed:
		if msg := recordedPreDeployFailure(cur, open.Generation); msg != "" {
			return msg, ""
		}
		if matchesObservedRelease {
			return failureReasonFor(cur, status)
		}
	case status == DeployUpdateFailed:
		if msg, reason, ok := recordedRolloutFailure(cur, open.Generation); ok {
			if imagePullFailure(reason) {
				return msg, EventReasonImagePullBackoff
			}
			return msg, ""
		}
		// The gate closes a rollout the operator never settled, so Ready still
		// carries the in-flight stall text; it is restated as the failure it now
		// is, as the operator's own verdict would read (w8/352).
		if matchesObservedRelease {
			if msg, code, ok := currentFailureReason(cur); ok {
				return appv1alpha1.TerminalStallText(msg), code
			}
		}
		// A park reads Ready=AutoHibernated, which names nothing; the row's last
		// stall diagnosis still does (w6/m147), restated the same way (w8/219).
		if open.StallReason != "" {
			return appv1alpha1.TerminalStallText(open.StallReason), ""
		}
		if matchesObservedRelease {
			return timedOutDeployReason(status), ""
		}
	}
	return "", ""
}

// cloneLinesFor is how the operator cloned one deploy row's release
// (status.cloneLines, w6/m771, w6/223, w6/225): appv1alpha1.CloneLinesBuild or
// CloneLinesNarration, whether the clone Secret carried CloneAccessLost, and
// for a direct static publish when the clone started (kept by the build it
// handed its release to, w3-routine/259) and checked out, or the zero value
// when the record is another release's or there is none.
func cloneLinesFor(app *appv1alpha1.App, generation int64) DeployCloneLines {
	rec := app.Status.CloneLines
	if rec == nil || generation <= 0 || rec.Generation != generation {
		return DeployCloneLines{}
	}
	moment := func(t *metav1.Time) *time.Time {
		if t == nil || t.IsZero() {
			return nil
		}
		v := t.Time
		return &v
	}
	return DeployCloneLines{
		Writer:         rec.Writer,
		AccessLost:     rec.AccessLost,
		StartedAt:      moment(rec.StartedAt),
		CheckedOutAt:   moment(rec.CheckedOutAt),
		CheckoutOutput: rec.CheckoutOutput,
	}
}

// rollbackRuntimeFor is the operator's native-base decision for one rollback
// deploy row's release generation (status.rollbackRuntime, w35/m1080). Empty
// when the record belongs to another generation or is absent.
func rollbackRuntimeFor(app *appv1alpha1.App, generation int64) string {
	rec := app.Status.RollbackRuntime
	if rec == nil || generation <= 0 || rec.Generation != generation {
		return ""
	}
	return rec.Message
}

// unpublishedFor is what one static deploy row's release generation's
// publish left out because the store cannot name it
// (status.unpublishedFiles, w8-routine/m988). ok is false when the record is
// another release's, or there is none.
func unpublishedFor(app *appv1alpha1.App, generation int64) (DeployUnpublished, bool) {
	rec := app.Status.UnpublishedFiles
	if rec == nil || generation <= 0 || rec.Generation != generation {
		return DeployUnpublished{}, false
	}
	out := DeployUnpublished{More: int(rec.More), Files: make([]DeployUnpublishedFile, len(rec.Files))}
	for i, f := range rec.Files {
		out.Files[i] = DeployUnpublishedFile(f)
	}
	return out, !out.empty()
}

// releaseRolloutFor is the operator's record of one deploy row's release
// rollout (status.releaseRollout, w32/m560). ok is false when the record is
// another release's, or there is none. Each restart names its pod by the
// public instance id of service appID, the one `bex services instances`, logs
// and metrics use (w6/m772).
func releaseRolloutFor(app *appv1alpha1.App, appID string, generation int64) (DeployRollout, bool) {
	rec := app.Status.ReleaseRollout
	if generation == 0 || rec == nil || rec.Generation != generation || rec.StartedAt.IsZero() {
		return DeployRollout{}, false
	}
	started := rec.StartedAt.Time
	out := DeployRollout{StartedAt: &started, Command: rec.Command, InstanceAnnounces: rec.InstanceAnnounces, WebConcurrency: rec.WebConcurrency}
	for _, t := range rec.AppStarts {
		out.AppStarts = append(out.AppStarts, t.Time)
	}
	for _, r := range rec.AppRestarts {
		var observed time.Time
		if r.ObservedAt != nil && !r.ObservedAt.IsZero() {
			observed = r.ObservedAt.Time
		}
		out.AppRestarts = append(out.AppRestarts, AppRestart{At: r.StartedAt.Time, ObservedAt: observed, Instance: ids.ServiceInstanceID(appID, r.Instance)})
	}
	if rec.FirstExit != nil && !rec.FirstExit.FinishedAt.IsZero() {
		finished := rec.FirstExit.FinishedAt.Time
		code := rec.FirstExit.ExitCode
		out.FirstExitAt, out.FirstExitCode = &finished, &code
	}
	return out, true
}

// holds reports that a row's rollout already carries everything rec would
// add (SetDeployRollout): its start, its first non-OOM exit (unless rec
// carries an even earlier one), each of rec's app starts unless the row's are
// at their bound, and each of rec's restarts unless the row's are.
func (r DeployRollout) holds(rec DeployRollout) bool {
	if r.StartedAt == nil {
		return false
	}
	if rec.FirstExitAt != nil && rec.FirstExitCode != nil &&
		(r.FirstExitAt == nil || rec.FirstExitAt.Before(*r.FirstExitAt)) {
		return false
	}
	if len(r.AppStarts) < appv1alpha1.MaxReleaseRolloutAppStarts {
		for _, t := range rec.AppStarts {
			if !slices.ContainsFunc(r.AppStarts, t.Equal) {
				return false
			}
		}
	}
	for _, x := range rec.AppRestarts {
		idx := slices.IndexFunc(r.AppRestarts, func(k AppRestart) bool {
			return k.Instance == x.Instance && k.At.Equal(x.At)
		})
		if idx >= 0 {
			if !r.AppRestarts[idx].holds(x) {
				return false
			}
			continue
		}
		if len(r.AppRestarts) < appv1alpha1.MaxReleaseRolloutAppStarts {
			return false
		}
	}
	return true
}

func (x AppRestart) holds(y AppRestart) bool {
	if x.Instance != y.Instance || !x.At.Equal(y.At) {
		return false
	}
	if y.ObservedAt.IsZero() {
		return true
	}
	return !x.ObservedAt.IsZero() && !y.ObservedAt.Before(x.ObservedAt)
}

// preDeployRunFor is the operator's record of one deploy row's pre-deploy
// step (status.preDeploy, w32/m572). ok is false when the record is another
// release's, or holds none of the moments the row keeps.
func preDeployRunFor(app *appv1alpha1.App, generation int64) (DeployPreDeployRun, bool) {
	pd := app.Status.PreDeploy
	if generation == 0 || pd == nil || pd.Generation != generation {
		return DeployPreDeployRun{}, false
	}
	moment := func(t *metav1.Time) *time.Time {
		if t == nil || t.IsZero() {
			return nil
		}
		return &t.Time
	}
	micro := func(t *metav1.MicroTime) *time.Time {
		if t == nil || t.IsZero() {
			return nil
		}
		return &t.Time
	}
	out := DeployPreDeployRun{
		StartedAt: micro(pd.LaunchedAt), ContainerStartedAt: moment(pd.ContainerStartedAt), FinishedAt: micro(pd.SettledAt),
		Command: pd.Command, Native: pd.Native, ExitCode: pd.ExitCode, OOMKilled: pd.OOMKilled,
	}
	return out, out.StartedAt != nil || out.ContainerStartedAt != nil || out.FinishedAt != nil
}

// holds reports that a row's pre-deploy run already carries every part rec
// would add (SetDeployPreDeployRun).
func (r DeployPreDeployRun) holds(rec DeployPreDeployRun) bool {
	return (rec.StartedAt == nil || r.StartedAt != nil) &&
		(rec.ContainerStartedAt == nil || r.ContainerStartedAt != nil) &&
		(rec.FinishedAt == nil || r.FinishedAt != nil)
}

// deployCloseEnd is the structured cause an update_failed close records
// (w8/m146): the operator's status.rolloutFailure for this row's own release
// generation, never another release's.
func deployCloseEnd(app *appv1alpha1.App, open Deploy, status string) DeployEnd {
	f := app.Status.RolloutFailure
	if status != DeployUpdateFailed || f == nil || open.Generation == 0 || f.Generation != open.Generation {
		return DeployEnd{}
	}
	end := DeployEnd{ExitCode: f.ExitCode, OOMKilled: f.OOMKilled, TimedOutSeconds: f.TimedOutSeconds}
	if f.Evicted {
		end.EvictionReason = EvictionReason(f.EvictionMessage)
	}
	return end
}

// recordedRolloutFailure reads the operator's durable verdict on a failed
// rollout (status.conditions[Rollout], w8/m44) for one deploy row's release
// generation: the diagnosis message and its reason. Ready cannot carry it over
// a prior release — Ready then describes the release that keeps serving. A
// first release that never served records the same verdict (w1/m179), so its
// row closes from the release-scoped record as well.
func recordedRolloutFailure(app *appv1alpha1.App, generation int64) (string, string, bool) {
	cond := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionRollout)
	if generation == 0 || cond == nil || cond.ObservedGeneration != generation ||
		cond.Status != metav1.ConditionFalse || cond.Message == "" {
		return "", "", false
	}
	return cond.Message, cond.Reason, true
}

// recordedPreDeployFailure is the operator's durable pre-deploy verdict
// (status.preDeploy) for one deploy row's release generation. Like the Build
// condition it is attributed to the release rather than to metadata.generation,
// so it survives what the Ready condition does not: a metadata generation that
// moved past the condition's observedGeneration, which sent an immediate exit
// to the pre-deploy timeout line (w1/m149), and a phase held Running over the
// prior release, where Ready describes the serving release.
func recordedPreDeployFailure(app *appv1alpha1.App, generation int64) string {
	pd := app.Status.PreDeploy
	if generation == 0 || pd == nil || pd.Status != appv1alpha1.PreDeployFailed || pd.Generation != generation {
		return ""
	}
	return pd.Message
}

// recordLifecycleFacts emits the build and pre-deploy beats Render shows as
// distinct timeline entries (w7/m66), derived from the same observed App/deploy
// state recordDeploy already reads: build_started/build_ended for a repo-backed
// deploy, pre_deploy_started/pre_deploy_ended for a deploy whose current release
// runs a pre-deploy step. Every fact is idempotent by source_key, so re-observing
// the same phase across resyncs is a no-op; an image-backed deploy (no build
// phase) and a deploy with no pre-deploy step each emit neither. newStatus is the
// deploy status observedDeployStatus resolved this pass ("" when nothing moved).
func (r *Reconciler) recordLifecycleFacts(ctx context.Context, d DesiredApp, open Deploy, cur *appv1alpha1.App, newStatus string) {
	// A status the row cannot move to is not where the deploy has reached: the
	// TransitionDeploy that follows refuses it, so a terminal build_ended keyed
	// on it would close a build the row still shows open (w4/515).
	if newStatus != "" && !CanTransitionDeploy(open.Status, newStatus) {
		newStatus = ""
	}
	var facts []ServiceEventFact
	if d.Repo != "" && !StaticRestoreRelease(cur, open.Generation) {
		build := buildLifecycleFacts(open, newStatus, recordedBuildWindow(cur, open), releaseDispatchStart(cur, open))
		build = withBuildFailure(build, cur, open.Generation)
		facts = append(facts, withholdBuildEndedWhilePublishing(build, d.Type == appv1alpha1.TypeStaticSite, open, newStatus)...)
	}
	facts = append(facts, preDeployLifecycleFacts(open, cur)...)
	for _, fact := range facts {
		if _, err := r.Store.InsertServiceEventFact(ctx, fact); err != nil {
			log.Printf("controlplane: record lifecycle fact %s: %v", fact.SourceKey, err)
		}
	}
}

// buildLifecycleFacts derives a repo-backed deploy's build_started and (once the
// build is over) build_ended facts from the deploy row's phase. build_started
// rides the deploy's real BuildKit dispatch (see buildStartedAt) and is withheld
// entirely while the deploy is still queued behind another build — there is no
// build to report yet, so neither fact is emitted. build_ended's outcome is read
// from where the deploy has reached — a build phase means still building (no
// ended fact yet), any later phase means the build succeeded, build_failed means
// it failed, and a cancel while still building means it was canceled.
//
// releaseStart is the operator's dispatch of the row's own release
// (releaseDispatchStart): the start TransitionDeploy stamps on a row that left
// created or queued straight past its build with no recorded build window.
func buildLifecycleFacts(open Deploy, newStatus string, observed *buildWindow, releaseStart *time.Time) []ServiceEventFact {
	// A row born with a resolved image runs no BuildKit Job, so it emits neither
	// fact (w6/061): the call sites' d.Repo guard discriminates per SERVICE, but
	// a rollback on a repo-backed service is an image-backed DEPLOY —
	// CreateRollbackDeploy stamps the restored image at open, and the image
	// column is never written again (TransitionDeploy backfills only
	// resolved_image), so a non-empty Image is exactly "this deploy skipped the
	// build". It gets the same silence an image-backed service's deploys do.
	if open.Image != "" {
		return nil
	}
	at, dispatched := buildStartedAt(open, newStatus, observed.startOrNil(), releaseStart)
	if !dispatched {
		return nil
	}
	// The build's own end when the operator recorded it, not the pass that
	// noticed: a row first seen past its build would otherwise date the
	// build a zero-length run after it finished (w8/287).
	ended := time.Now().UTC()
	if observed != nil {
		ended = observed.finish.UTC()
	}
	facts := []ServiceEventFact{{
		SourceKey: "deploy:" + open.ID + buildStartedKeySuffix,
		AppID:     open.AppID,
		Type:      EventFactBuildStarted,
		At:        at,
		DeployID:  open.ID,
		Image:     open.Image,
	}}
	if outcome := buildEndedStatus(open.Status, newStatus); outcome != "" {
		facts = append(facts, ServiceEventFact{
			SourceKey: "deploy:" + open.ID + ":build_ended",
			AppID:     open.AppID,
			Type:      EventFactBuildEnded,
			At:        ended,
			DeployID:  open.ID,
			Image:     open.Image,
			Status:    outcome,
		})
	}
	return facts
}

// withBuildFailure marks a failed build_ended fact with the operator's record
// of how the row's own release's build ended (status.buildRun): its exit
// status (w6/396), which the events feed reports as Render's
// reason.failure.nonZeroExit, and that it ran out of its build memory
// (w33/m590), reason code oom_killed with the limit it ran out of as the
// fact's message, reported as reason.failure.oomKilled.memoryLimit. Another
// release's record marks nothing.
func withBuildFailure(facts []ServiceEventFact, app *appv1alpha1.App, generation int64) []ServiceEventFact {
	run := app.Status.BuildRun
	if run == nil || generation == 0 || run.Generation != generation {
		return facts
	}
	for i := range facts {
		if facts[i].Type != EventFactBuildEnded || facts[i].Status != EventStatusFailed {
			continue
		}
		facts[i].ExitCode = run.ExitCode
		if run.OOMKilled {
			facts[i].ReasonCode, facts[i].Message = EventReasonOOMKilled, run.MemoryLimit
		}
	}
	return facts
}

// withholdBuildEndedWhilePublishing keeps a static site's build_ended back while
// its deploy is in update_in_progress. A static site's publish step (staging the
// publish directory and uploading it) runs in that window and is part of the
// build as Render counts it: a missing publish directory fails the build
// (w4/493). build_ended's source key is fixed, so emitting it `succeeded` on
// entering the window could never be corrected to `failed`; it is emitted once
// the publish outcome is known (live, update_failed, build_failed, canceled)
// (w4/505).
func withholdBuildEndedWhilePublishing(facts []ServiceEventFact, staticSite bool, open Deploy, newStatus string) []ServiceEventFact {
	eff := newStatus
	if eff == "" {
		eff = open.Status
	}
	if !staticSite || eff != DeployUpdateInProgress {
		return facts
	}
	kept := make([]ServiceEventFact, 0, len(facts))
	for _, fact := range facts {
		if fact.Type != EventFactBuildEnded {
			kept = append(kept, fact)
		}
	}
	return kept
}

// CanceledBuildLifecycleFacts derives the build_started/build_ended pair (if
// any) for a deploy the Cancel verb closes directly (w6/m128) — the one
// lifecycle transition that bypasses the reconciler entirely, so recordDeploy
// never runs for it and buildLifecycleFacts is otherwise unreachable. It
// reuses that same rule rather than re-deriving it: canceled while queued
// still emits neither fact, canceled mid-build emits build_ended(canceled),
// and canceled after the build finished emits build_ended(succeeded). open
// must be the deploy row exactly as it stood before the cancel closed it.
func CanceledBuildLifecycleFacts(open Deploy) []ServiceEventFact {
	return buildLifecycleFacts(open, DeployCanceled, nil, nil)
}

// buildStartedAt is when the deploy's BuildKit Job actually got dispatched, and
// whether it has been dispatched at all.
//
// The row's creation time is NOT that moment (w6/035): a deploy triggered while
// another one is mid-build opens immediately but sits in DeployQueued —
// observedDeployStatus maps that straight from the operator's own BuildQueued
// reason — until the earlier build clears, which live measured at 2m17s. Dating
// build_started from open.CreatedAt reported the build as having begun for that
// entire wait, on the Events timeline, the build_started webhook payload, and
// the metrics build marker alike.
//
// started_at is stamped by TransitionDeploy on the first dispatch-observing
// phase, which IS the dispatch point, so it wins whenever the row already
// carries one. A created row has not dispatched either — rows open created and
// queue before dispatch (w4/535) — so it is treated like a queued one. A
// created or queued row observed straight at a terminal failure (w6/m123), and
// any row first observed already
// live (w4/m156), reports the operator's recorded build window when there is
// one — observedStart — and otherwise reports no build start at all, matching
// the row's own null started_at.
func buildStartedAt(open Deploy, newStatus string, observedStart, releaseStart *time.Time) (time.Time, bool) {
	if open.StartedAt != nil {
		return *open.StartedAt, true
	}
	eff := newStatus
	if eff == "" {
		eff = open.Status
	}
	// Neither created nor queued has dispatched (w4/535: rows open created,
	// sit there, then queue before dispatch; only queued was handled, so a
	// pass that saw a created row dated build_started at row creation).
	if open.Status == DeployQueued || open.Status == DeployCreated {
		// Never dispatched yet, so whether there is a build to report is
		// exactly whether this status means execution began.
		if !DeployStatusStartsExecution(eff) {
			return time.Time{}, false
		}
		// Leaving the queue on THIS pass into an in-progress status.
		// recordLifecycleFacts runs before the TransitionDeploy that stamps
		// started_at from clock_timestamp(), so now is that same instant —
		// CreatedAt is the stale queued-at time. A row first seen past its
		// build takes the operator's recorded start, as TransitionDeploy then
		// does (w8/287): the build window, else the release's own dispatch (a
		// release reusing its artifact runs no build; live, a settings save's
		// build_started read 2 s after the started_at the dispatch stamped,
		// w4/535), held at the row's creation as TransitionDeploy holds it.
		if DeployStatusStampsDispatch(eff) {
			if eff != DeployBuildInProgress {
				if observedStart != nil {
					return observedStart.UTC(), true
				}
				if releaseStart != nil {
					return laterOf(*releaseStart, open.CreatedAt).UTC(), true
				}
			}
			return time.Now().UTC(), true
		}
		// A terminal close reached straight from queued: the dispatch was
		// never observed, so the only honest start is the operator's recorded
		// build window.
		return evidencedStart(observedStart)
	}
	if eff == DeployQueued || eff == DeployCreated {
		return time.Time{}, false
	}
	// Live without a stamped start was never seen executing; the row's
	// creation is no more evidence of its build start than the live
	// observation is (w4/m156).
	if eff == DeployLive {
		return evidencedStart(observedStart)
	}
	return open.CreatedAt, true
}

// evidencedStart is buildStartedAt's answer when only the operator's recorded
// build window can date the build: that start, or no build start at all.
func evidencedStart(observedStart *time.Time) (time.Time, bool) {
	if observedStart == nil {
		return time.Time{}, false
	}
	return observedStart.UTC(), true
}

// buildEndedStatus reports the outcome to stamp on a repo-backed deploy's
// build_ended fact, or "" while the build is still running. eff is where the
// deploy has reached this pass: the just-observed status, or the row's stored
// status when nothing transitioned.
func buildEndedStatus(current, newStatus string) string {
	eff := newStatus
	if eff == "" {
		eff = current
	}
	switch eff {
	case DeployBuildFailed:
		return EventStatusFailed
	case DeployCanceled:
		if isBuildPhase(current) {
			return EventStatusCanceled
		}
		return EventStatusSucceeded // build had finished before the cancel landed
	case DeployPreDeployInProgress, DeployPreDeployFailed,
		DeployUpdateInProgress, DeployUpdateFailed, DeployLive, DeployDeactivated:
		return EventStatusSucceeded
	default: // DeployCreated, DeployQueued, DeployBuildInProgress — still building
		return ""
	}
}

func isBuildPhase(status string) bool {
	return status == DeployCreated || status == DeployQueued || status == DeployBuildInProgress
}

// preDeployLifecycleFacts derives pre_deploy_started and pre_deploy_ended for a
// deploy whose current release runs a pre-deploy step. It reads the same
// status.preDeploy the reconciler projects onto the deploy row (preDeployStatusFor)
// plus its RFC3339 start/finish stamps, so the events line up with the deploy
// record. A deploy with no pre-deploy step (preDeployStatusFor == "") emits
// neither. The started fact is emitted alongside a terminal outcome so the pair
// still appears when a fast resync only ever samples the finished state.
func preDeployLifecycleFacts(open Deploy, cur *appv1alpha1.App) []ServiceEventFact {
	pds := preDeployStatusFor(cur)
	if pds == "" {
		return nil
	}
	return stepLifecycleFacts(open.AppID, open.ID, cur.Status.PreDeploy, pds, EventFactPreDeployStarted, EventFactPreDeployEnded)
}

// recordInitialDeployHookFacts projects status.initialDeployHook (w33/m435,
// w33/m750) into idempotent initial_deploy_hook_started and
// initial_deploy_hook_ended service_event_facts rows. The hook runs after the
// release is already live, so this runs from recordObservations and resolves
// the deploy row matching (appID, hook.Generation). A missing or unresolvable
// generation writes nothing; observing a terminal state directly still emits
// the started fact so a fast hook produces both events.
func (r *Reconciler) recordInitialDeployHookFacts(ctx context.Context, appID string, hook *appv1alpha1.PreDeployStatus) {
	if hook == nil || hook.Generation <= 0 {
		return
	}
	step := PreDeployRowStatus(hook.Status)
	if step == "" {
		return
	}
	deployID, err := r.Store.DeployIDByGeneration(ctx, appID, hook.Generation)
	if err != nil {
		log.Printf("controlplane: resolve deploy for initial deploy hook %s generation %d: %v", appID, hook.Generation, err)
		return
	}
	if deployID == "" {
		return
	}
	facts := stepLifecycleFacts(appID, deployID, hook, step, EventFactInitialDeployHookStarted, EventFactInitialDeployHookEnded)
	if err := r.Store.InsertServiceEventFacts(ctx, facts); err != nil {
		log.Printf("controlplane: record initial deploy hook facts %s: %v", appID, err)
	}
}

// stepLifecycleFacts builds the started (and, when terminal, ended) lifecycle
// facts shared by pre-deploy steps and initial deploy hooks. Both use
// appv1alpha1.PreDeployStatus and key facts by deploy:<deployID>:<fact_type>.
func stepLifecycleFacts(appID, deployID string, pd *appv1alpha1.PreDeployStatus, step string, startedType, endedType ServiceEventFactType) []ServiceEventFact {
	started, finished := stepTimes(pd)
	facts := []ServiceEventFact{{
		SourceKey: "deploy:" + deployID + ":" + string(startedType),
		AppID:     appID,
		Type:      startedType,
		At:        started,
		DeployID:  deployID,
	}}
	if ended, ok := preDeployEndedStatus(step); ok {
		facts = append(facts, ServiceEventFact{
			SourceKey: "deploy:" + deployID + ":" + string(endedType),
			AppID:     appID,
			Type:      endedType,
			At:        finished,
			DeployID:  deployID,
			Status:    ended,
		})
	}
	return facts
}

// preDeployEndedStatus is the pre_deploy_ended outcome for a step's
// pre_deploy_status; ok is false for a step that has not ended.
func preDeployEndedStatus(step string) (string, bool) {
	switch step {
	case PreDeploySucceeded:
		return EventStatusSucceeded, true
	case PreDeployFailed:
		return EventStatusFailed, true
	}
	return "", false
}

// preDeployTimes lifts the CR's status.preDeploy RFC3339 start/finish stamps for
// the pre-deploy facts, falling back to now for an absent/unparseable value so a
// fact always carries a sortable timestamp.
func preDeployTimes(app *appv1alpha1.App) (started, finished time.Time) {
	return stepTimes(app.Status.PreDeploy)
}

// stepTimes lifts a PreDeployStatus's RFC3339 start/finish stamps, to the
// microsecond the operator records them at since w37/069 (a whole second
// before), falling back to now for an absent/unparseable value so a fact
// always carries a sortable timestamp.
func stepTimes(pd *appv1alpha1.PreDeployStatus) (started, finished time.Time) {
	now := time.Now().UTC()
	started, finished = now, now
	if pd == nil {
		return started, finished
	}
	if t, err := time.Parse(time.RFC3339Nano, pd.StartedAt); err == nil {
		started = t.UTC()
	}
	if t, err := time.Parse(time.RFC3339Nano, pd.FinishedAt); err == nil {
		finished = t.UTC()
	}
	return started, finished
}

// observedImagePullFailure turns the operator's current-generation diagnosis
// into an event immediately. The deploy itself keeps its existing retry and
// health-gate timeout policy; making the event wait for that timeout would hide
// a known pull failure for minutes. The source key is shared with the terminal
// transition path, so a later close remains idempotent.
//
// The fact is dated by the pass that first sees the failure, as Render dates
// the event when the pull fails (w32/036). Ready's LastTransitionTime is when
// Ready went False, and the operator keeps it False through a deploy's waits
// before the verdict: a registry wait of up to 15 minutes, a rollout's own
// progress. The pass is woken by the operator's status write (KickFromWatch),
// so its clock is the failure's to within seconds. Keyed by the deploy, the
// first pass's date is the one that stays.
func observedImagePullFailure(open Deploy, app *appv1alpha1.App) (ServiceEventFact, bool) {
	if generation := appReleaseGeneration(app); generation != 0 && open.Generation != 0 && generation != open.Generation {
		return ServiceEventFact{}, false
	}
	for i := range app.Status.Conditions {
		condition := &app.Status.Conditions[i]
		if condition.Type != appv1alpha1.ConditionReady || condition.ObservedGeneration != app.Generation || !imagePullFailure(condition.Reason) {
			continue
		}
		if open.BuildID != "" {
			return ServiceEventFact{
				SourceKey:  "deploy:" + open.ID + ":artifact_fetch_failed",
				AppID:      open.AppID,
				Type:       EventFactArtifactFetchFailed,
				At:         time.Now().UTC(),
				DeployID:   open.ID,
				BuildID:    open.BuildID,
				Message:    artifactFetchFailedMessage(condition.Message),
				ReasonCode: EventReasonImagePullBackoff,
			}, true
		}
		image := open.Image
		if image == "" {
			image = app.Spec.Image
		}
		return ServiceEventFact{
			SourceKey:  "deploy:" + open.ID + ":image_pull_failed",
			AppID:      open.AppID,
			Type:       EventFactImagePullFailed,
			At:         time.Now().UTC(),
			DeployID:   open.ID,
			Image:      image,
			Message:    imagePullFailedCause(condition.Message),
			ReasonCode: EventReasonImagePullBackoff,
		}, true
	}
	return ServiceEventFact{}, false
}

// imagePullFailedCause is an image_pull_failed fact's message: the cause the
// operator named, one of Render's four (image not found, authentication
// error, registry unavailable, rate limited; w4/m669) or the platform's own
// failure, restated as the outcome it is, as the deploy's failure reason is. "" when the condition
// named none; the events surfaces answer their generic sentence for it.
func imagePullFailedCause(msg string) string {
	// The fact's message is a text column: bound the copied condition (or
	// cron run) message as deployCloseFailureReason does, or a NUL or
	// invalid byte in it fails the fact's insert every pass (SQLSTATE 22021).
	return storable(strings.TrimSpace(appv1alpha1.TerminalStallText(msg)))
}

func artifactFetchFailedMessage(msg string) string {
	return cmp.Or(imagePullFailedCause(msg), DefaultArtifactFetchFailedMessage)
}

// instanceExitFacts turns the exits the operator recorded for the serving
// release's instances (status.instanceExits) into server_failed facts, one per
// exit, with what Render's "Server Failed" event carries: the instance and
// why it failed (w8/m158). The key is the instance and its restart count, so
// every resync replays the same facts without adding any. The status holds
// only exits of a release that is serving; a rollout that fails reports
// through its deploy, and through the outage's server_failed when it took the
// service down (withOutageCause).
//
// An exit of an instance that had already stopped being ready is not an
// event: it did not take the service down. That is every exit of a crash loop
// after its first. The platform restarting an instance that had been serving
// because its health check kept failing is one (w5/m816): Render restarts the
// instance "and notifies you according to your settings", whether or not its
// other instances kept serving. Its server_failed names the instance and
// reads Render's reason.unhealthy; while the whole service is down, the
// outage already has its event and the restart adds none
// (InsertServiceEventFacts).
func instanceExitFacts(appID string, app *appv1alpha1.App) []ServiceEventFact {
	// A cron job's runs end through cron_job_run_ended, never as an instance
	// failure (w10/m420).
	if app.Spec.Type == appv1alpha1.TypeCronJob {
		return nil
	}
	facts := make([]ServiceEventFact, 0, len(app.Status.InstanceExits))
	for _, e := range app.Status.InstanceExits {
		if e.AfterUnready && !e.Unhealthy {
			continue
		}
		// The event names the instance by its public id, the one `bex
		// services instances`, logs and metrics use, never the pod name
		// (w5/m87). The key keeps the pod name, so an exit already recorded
		// is not recorded again.
		fact := ServiceEventFact{
			SourceKey:  fmt.Sprintf("exit:%s:%s:%d", appID, e.Instance, e.RestartCount),
			AppID:      appID,
			Type:       EventFactServerFailed,
			At:         e.FinishedAt.Time,
			InstanceID: ids.ServiceInstanceID(appID, e.Instance),
		}
		switch {
		case e.Evicted:
			// Render's evicted with its evictionReason (w10/m780), under a key
			// of its own that the alert email and the push read it by.
			fact.SourceKey = fmt.Sprintf("%s%s:%s:%d", evictionKeyPrefix, appID, e.Instance, e.RestartCount)
			fact.ReasonCode, fact.Message = EventReasonEvicted, EvictionReason(e.EvictionMessage)
		case e.Unhealthy:
			// Render's unhealthy with what the check got back, and the
			// process's answer to the restart (w5/m816), under a key of its
			// own that the alert email and the push read it by.
			fact.SourceKey = fmt.Sprintf("%s%s:%s:%d", healthCheckRestartKeyPrefix, appID, e.Instance, e.RestartCount)
			fact.ReasonCode, fact.Message = EventReasonHealthCheckRestart, e.HealthCheckResult
			if e.ExitCode != 0 {
				code := e.ExitCode
				fact.ExitCode = &code
			}
		default:
			fact.ReasonCode, fact.ExitCode, fact.MemoryLimit = exitCause(app, e)
		}
		facts = append(facts, fact)
	}
	return facts
}

// exitCause is how a server_failed names an exit of app's process: its reason
// code, with the status of a crash or the limit a memory kill ran out of. That
// limit is the plan's, the one the instances run (App.RunningTier), recorded
// now so no later plan change rewrites the event (w5/m930).
func exitCause(app *appv1alpha1.App, e appv1alpha1.InstanceExit) (reason string, exitCode *int32, memoryLimit string) {
	switch {
	case e.OOMKilled:
		return EventReasonOOMKilled, nil, PlanMemoryLimit(app.RunningTier())
	case e.ExitCode != 0:
		return EventReasonNonZeroExit, &e.ExitCode, ""
	}
	return EventReasonEarlyExit, nil, ""
}

// evictionKeyPrefix starts the source key of an evicted instance's
// server_failed (w10/m780), so a reader of the feed alone can tell it apart.
const evictionKeyPrefix = "evict:"

// IsEvictionFact reports whether the feed row keyed feedKey is an evicted
// instance's server_failed.
func IsEvictionFact(feedKey string) bool {
	return strings.HasPrefix(factSourceKey(feedKey), evictionKeyPrefix)
}

// healthCheckRestartKeyPrefix starts the source key of a health-check
// restart's server_failed (w5/m816).
const healthCheckRestartKeyPrefix = "unhealthy:"

// IsHealthCheckRestartFact reports whether the feed row keyed feedKey is the
// server_failed of an instance restarted for its failing health check.
func IsHealthCheckRestartFact(feedKey string) bool {
	return strings.HasPrefix(factSourceKey(feedKey), healthCheckRestartKeyPrefix)
}

// EvictionReason is Render's evictionReason for an eviction the kubelet
// explained as msg (w10/m780). Render words an instance that outgrew its
// temporary storage "Size of temporary storage volume /tmp exceeded the limit
// of 2GB."; bex's plan limit covers the instance's whole ephemeral
// filesystem, so the sentence names that, with the limit the kubelet read.
// An eviction for its machine's memory or disk pressure names the resource
// and leaves out the machine's own figures, which are about other tenants'
// use too. Anything else is the plain fact.
func EvictionReason(msg string) string {
	if m := ephemeralLimitExceeded.FindStringSubmatch(msg); m != nil {
		return "Size of ephemeral filesystem exceeded the limit of " + storageQuantityLabel(m[1]) + "."
	}
	if m := machineLowOn.FindStringSubmatch(msg); m != nil {
		return "The machine running the instance ran low on " + lowResourceWords(m[1]) + "."
	}
	return "The instance was evicted from the machine it ran on."
}

// The kubelet's messages for a pod over its ephemeral-storage limit ("Pod
// ephemeral local storage usage exceeds the total limit of containers 1Gi.")
// or a container over its own ("Container app exceeded its local ephemeral
// storage limit "1Gi"."), and for node pressure ("The node was low on
// resource: memory. Threshold quantity: …").
var (
	ephemeralLimitExceeded = regexp.MustCompile(`(?:ephemeral local storage usage exceeds the total limit of containers |exceeded its local ephemeral storage limit ")(\d+(?:\.\d+)?[KMGT]?i?)`)
	machineLowOn           = regexp.MustCompile(`The node was low on resource: ([a-z-]+)`)
)

// storageQuantityLabel is a Kubernetes quantity as Render writes a limit:
// "1Gi" reads "1GB", "512Mi" "512MB".
func storageQuantityLabel(q string) string {
	if n, ok := strings.CutSuffix(q, "i"); ok {
		return n + "B"
	}
	return q
}

// lowResourceWords names a resource the kubelet reclaims under node
// pressure.
func lowResourceWords(resource string) string {
	switch resource {
	case "ephemeral-storage":
		return "disk space"
	case "pids":
		return "process IDs"
	}
	return resource
}

// servedReleasePullCondition is the served release's False Rollout condition
// for a failed pull, with the generation whose image is recorded as serving
// (servedReleasePullFailureFor).
func servedReleasePullCondition(app *appv1alpha1.App) (int64, *metav1.Condition, bool) {
	serving := app.Status.ImageDigest
	c := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionRollout)
	if serving == nil || serving.Generation <= 0 || c == nil || c.Status != metav1.ConditionFalse ||
		!imagePullFailure(c.Reason) || c.ObservedGeneration != serving.Generation || c.LastTransitionTime.IsZero() {
		return 0, nil, false
	}
	return serving.Generation, c, true
}

// servedReleasePullFailureFor is the image_pull_failed fact for a release that
// served and can no longer pull its image, with no deploy open (w8/m156 t005).
// A wake, a restart or a reschedule of the live release opens no deploy row,
// so observedImagePullFailure, which reads through one, never saw it: the
// timeline showed nothing and no alert went out while the service could not
// start.
//
// The operator records the verdict as the Rollout condition of the release
// that failed. It is the served release's own when that generation is the one
// whose image is recorded as serving; a newer release that failed over it
// carries a later generation, and its deploy row has already recorded its own
// fact. The key holds the condition's transition time: one event per time the
// release stops being able to pull, however many passes see it. The operator
// drops the release's own verdict once its instances are ready again
// (clearRecoveredRolloutVerdict, w32/042), so a later failure of the same
// release is written afresh with a transition time, and so a key, of its own.
//
// The fact is dated by the pass that first sees it, as observedImagePullFailure
// is (w32/036): a False Rollout condition already on the App keeps its
// transition time when the operator rewrites it False, so the first failure
// can carry the time of an earlier release's failed rollout, weeks before.
//
// A build-source service's release is the build its live deploy ran: its fact
// is artifact_fetch_failed, naming that build (LiveDeployBuildID).
func (r *Reconciler) servedReleasePullFailureFor(ctx context.Context, appID string, app *appv1alpha1.App) (ServiceEventFact, bool) {
	gen, c, ok := servedReleasePullCondition(app)
	if !ok {
		return ServiceEventFact{}, false
	}
	buildID := ""
	if app.Spec.BuildSource != nil {
		if lookup, ok := r.Store.(interface {
			LiveDeployBuildID(ctx context.Context, appID string, generation int64) (string, error)
		}); ok {
			if id, err := lookup.LiveDeployBuildID(ctx, appID, gen); err == nil {
				buildID = id
			} else {
				log.Printf("controlplane: resolve live build id for %s: %v", appID, err)
			}
		}
	}
	return buildServedReleasePullFact(appID, app.Status.Image, gen, c, buildID), true
}

func buildServedReleasePullFact(appID, image string, gen int64, c *metav1.Condition, buildID string) ServiceEventFact {
	at := c.LastTransitionTime.Time
	if buildID != "" {
		return ServiceEventFact{
			SourceKey:  fmt.Sprintf("release:%s:%d:artifact_fetch_failed:%d", appID, gen, at.Unix()),
			AppID:      appID,
			Type:       EventFactArtifactFetchFailed,
			At:         time.Now().UTC(),
			BuildID:    buildID,
			Message:    artifactFetchFailedMessage(c.Message),
			ReasonCode: EventReasonImagePullBackoff,
		}
	}
	return ServiceEventFact{
		SourceKey:  fmt.Sprintf("release:%s:%d:image_pull_failed:%d", appID, gen, at.Unix()),
		AppID:      appID,
		Type:       EventFactImagePullFailed,
		At:         time.Now().UTC(),
		Image:      image,
		Message:    imagePullFailedCause(c.Message),
		ReasonCode: EventReasonImagePullBackoff,
	}
}

// imageUnavailableFact is the image_pull_failed fact, with no deploy, for a
// running service whose image its registry no longer serves: the operator's
// ImageAvailable condition turned False (w4/m671; Render's Image Pull Failed
// event needs only a message and an imageURL). The key holds the condition's
// transition time, so one outage is one event however many passes see it, and
// the operator's next False after a recovery is an event of its own. It is
// dated by that transition, when the check found the outage, and names the
// image the check read (status.imageCheck), which a deploy in flight may
// already have replaced in status.image. The message is the operator's cause
// followed by what it means for a running service (image_unavailable_serving).
func imageUnavailableFact(appID string, app *appv1alpha1.App) (ServiceEventFact, bool) {
	c := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionImageAvailable)
	check := app.Status.ImageCheck
	if c == nil || check == nil || c.Status != metav1.ConditionFalse || c.LastTransitionTime.IsZero() {
		return ServiceEventFact{}, false
	}
	cause := strings.TrimSpace(c.Message)
	if cause == "" {
		return ServiceEventFact{}, false
	}
	at := c.LastTransitionTime.UTC()
	// The composed message carries the condition's cause into a text column:
	// bound it as imagePullFailedCause bounds its copy.
	message := appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonImageUnavailableServing, appv1alpha1.DeployReasonParam{Name: "cause", Value: cause})
	return ServiceEventFact{
		SourceKey:  ImageAvailabilitySourceKey(appID, at),
		AppID:      appID,
		Type:       EventFactImagePullFailed,
		At:         at,
		Image:      check.Image,
		Message:    storable(message),
		ReasonCode: EventReasonImagePullBackoff,
	}, true
}

// imageAvailabilityKeyPrefix starts the source key of an image_pull_failed
// fact the image availability check recorded (imageUnavailableFact).
const imageAvailabilityKeyPrefix = "availability:"

// ImageAvailabilitySourceKey is the source key of the image_pull_failed fact
// for appID's outage found at at.
func ImageAvailabilitySourceKey(appID string, at time.Time) string {
	return fmt.Sprintf("%s%s:%d", imageAvailabilityKeyPrefix, appID, at.Unix())
}

// IsImageAvailabilityFact reports a feed row's key (fact:<source key>) that
// names an image_pull_failed fact of the image availability check: the
// running service's image is gone, not a deploy's pull.
func IsImageAvailabilityFact(feedKey string) bool {
	return strings.HasPrefix(factSourceKey(feedKey), imageAvailabilityKeyPrefix)
}

// imagePullFailure reports a Ready or Rollout reason that Render reports as
// Image Pull Failed: the kubelet's ImagePullBackOff or InvalidImageName, or the
// operator's registry refusal of a missing tag or a refused credential before
// any pod was dispatched (appv1alpha1.ReasonImagePullFailed, w2/072). Any of
// them closes its deploy with an image_pull_failed fact, and so the Image Pull
// Failed email.
func imagePullFailure(reason string) bool {
	return reason == appv1alpha1.ReasonImagePullBackOff || reason == appv1alpha1.ReasonInvalidImageName ||
		reason == appv1alpha1.ReasonImagePullFailed
}

// deployTimedOut applies the budget for the deploy row's last observed phase.
// Using UpdatedAt resets the clock on each legal transition: a six-minute build
// that has just entered rollout receives the full rollout health-gate window
// instead of inheriting six minutes of elapsed build time.
//
// A rollout row is timed from its release's rollout start when the operator
// recorded one later than the row's move to update_in_progress (w5/m817): the
// operator's 15-minute whole-release window counts from that start, so the
// gate always lands after the operator's own verdict, which restores the
// served release. Counted from the row's move alone, a release that waited
// for its registry or ports before rolling met the gate first. cur is nil when
// the pass could not read the App.
func (r *Reconciler) deployTimedOut(d DesiredApp, open Deploy, cur *appv1alpha1.App) bool {
	timeout := r.DeployGateTimeout
	switch open.Status {
	case DeployCreated:
		if d.Repo != "" {
			timeout = r.BuildGateTimeout
		}
	case DeployQueued, DeployBuildInProgress:
		timeout = r.BuildGateTimeout
	case DeployPreDeployInProgress:
		timeout = r.PreDeployGateTimeout
	}

	phaseStarted := open.UpdatedAt
	if phaseStarted.IsZero() {
		phaseStarted = open.CreatedAt
	}
	if open.Status == DeployUpdateInProgress && cur != nil {
		if rec := cur.Status.ReleaseRollout; rec != nil && rec.Generation == open.Generation && rec.StartedAt.After(phaseStarted) {
			phaseStarted = rec.StartedAt.Time
		}
	}
	return time.Since(phaseStarted) > timeout
}

// gateAbandonsRollout reports a close only the gate decided: the row's release
// is the App's current one and still rolling, and without the timeout it would
// stay open. The operator's own verdicts (a recorded rollout failure, Failed)
// close the row update_failed with or without the gate and need no stamp.
func gateAbandonsRollout(open Deploy, cur *appv1alpha1.App, status string, timedOut bool) bool {
	return timedOut && status == DeployUpdateFailed && open.Generation > 0 &&
		cur.Status.ReleaseGeneration == open.Generation &&
		observedDeployStatus(open, cur, false) != DeployUpdateFailed
}

// observedDeployStatus maps only evidence for the open row's release generation
// to a Render lifecycle state. Kubernetes metadata generation can advance for
// an operational update (for example manual scale) while the same release is
// building or rolling; status.releaseGeneration keeps that harmless churn from
// orphaning the deploy row. Legacy operators fall back to metadata generation.
func observedDeployStatus(open Deploy, app *appv1alpha1.App, timedOut bool) string {
	// The App's cancel stamp naming this row's release is the row's verdict
	// (w5/m114). Once the operator settles from it the release generation
	// rewinds, and nothing below would ever close the row again.
	if releaseCanceledFor(open, app) {
		return DeployCanceled
	}
	// A suspend ends a release the operator has not adopted too. It adopts
	// nothing while a saved source holds the App or a cancel is settling, and
	// both waits below would keep the row, and every deploy behind it, until
	// the gate timeout (w34-routine/591).
	if requestedUnadopted(open, app) && suspendEndsRollout(open, app) {
		return DeployCanceled
	}
	// The release a cancel left running is this row's until the operator rolls
	// it again: a saved-image survivor was replaced by the canceled request, so
	// the reported release is briefly the canceled one (w8/m117). Its evidence
	// is not this row's; wait, within the gate timeout.
	if awaitingSurvivor(open, app) && !timedOut {
		return ""
	}
	if status, settled := supersededDeployStatus(open, app, timedOut); settled {
		return status
	}
	suspendEnded := suspendEndsRollout(open, app)
	switch preDeployStatusFor(app) {
	case PreDeployRunning:
		if suspendEnded {
			return DeployCanceled
		}
		if timedOut {
			return DeployPreDeployFailed
		}
		return DeployPreDeployInProgress
	case PreDeployFailed:
		return DeployPreDeployFailed
	}
	// A rollout the operator settled as failed over the prior release closes
	// now, with its diagnosis, not at the health-gate timeout (w8/m44).
	if _, _, ok := recordedRolloutFailure(app, open.Generation); ok {
		return DeployUpdateFailed
	}
	// A static site publishes its build in update_in_progress, and a user-source
	// failure there (a publish directory missing from the repository or from the
	// built image) is recorded as the Build verdict (w4/493). Over a release that
	// already served the operator keeps the phase Running, which would read as
	// "not live yet" below and leave the row to the health gate, 18 minutes of
	// "In Progress" that closes update_failed with a sentence about service logs
	// (w21/049). Like a build-phase row's verdict in supersededDeployStatus, this
	// one is the row's own: recordedBuildFailure attributes it to the row's
	// release generation, and only a static site reports a build failure for a
	// release whose rollout has begun.
	if open.Status == DeployUpdateInProgress && app.Spec.Type == appv1alpha1.TypeStaticSite {
		if _, ok := recordedBuildFailure(app, open.Generation); ok {
			return DeployBuildFailed
		}
	}
	if suspendEnded {
		return DeployCanceled
	}

	reason, conditionCurrent := readyReasonForGeneration(app)
	switch app.Status.Phase {
	case appv1alpha1.PhaseBuilding:
		if conditionCurrent {
			switch {
			case timedOut:
				return DeployBuildFailed
			// build_in_progress is a claim about infrastructure — it puts a live
			// build behind the row, and the log stream promises to follow it. So
			// it is granted only on the operator's positive proof that a build
			// pod is running, and every other PhaseBuilding reason reports the
			// honest queued (w6/m95: RegistryCredsPending parks an App in
			// PhaseBuilding BEFORE its build Job is created at all, and the old
			// default-to-building reading turned that into a deploy that claimed
			// to be building with no Job, no pod, and a build-log subscribe that
			// answered "no running build is available to follow").
			case appv1alpha1.BuildIsRunningReason(reason):
				return DeployBuildInProgress
			default:
				return DeployQueued
			}
		}
	case appv1alpha1.PhaseDeploying:
		if conditionCurrent {
			if reason == appv1alpha1.ReasonDatastorePending || reason == appv1alpha1.ReasonServicePending {
				if timedOut {
					return DeployUpdateFailed
				}
				if open.Status == DeployCreated || open.Status == DeployQueued {
					return DeployQueued
				}
				return DeployUpdateInProgress
			}
			// The operator stamps Deploying when it dispatches a first release,
			// a pass before it creates the pre-deploy Job and records the step
			// Running. Until the step has passed, the release is in its
			// pre-deploy window, and the lifecycle refuses the move back from
			// update_in_progress (w4/670).
			if awaitingPreDeploy(open, app) {
				if timedOut {
					return DeployPreDeployFailed
				}
				return DeployPreDeployInProgress
			}
			// Render's deploy goes live when traffic moves to it. A settling
			// rollout whose release the operator recorded active already
			// holds the traffic: every pod of it is Ready, and only the
			// Deployment's bookkeeping (the old pods' reap) lags (w4/m320).
			if reason == appv1alpha1.ReasonRolloutSettling && releaseIsActive(open, app) {
				return DeployLive
			}
			if timedOut {
				return DeployUpdateFailed
			}
			return DeployUpdateInProgress
		}
	case appv1alpha1.PhaseRunning:
		if releaseIsActive(open, app) {
			return DeployLive
		}
	case appv1alpha1.PhaseHibernated:
		// Auto-hibernation can park a release that already served before this
		// loop saw Running; the operator keeps the served revision, so the row
		// is Live (w8/106). Only the modern generation-matched proof counts —
		// the legacy observedGeneration fallback would also match a park that
		// never served — and a user suspend is settled above, not here.
		//
		// A static site or cron job a Resume brings back serves its release
		// while it still reads Hibernated: its suspension lifts once that
		// deploy is live (w5/m773).
		if (!app.Spec.Suspended || IsResumeDeploy(open, app)) && app.Status.ReleaseGeneration > 0 && releaseIsActive(open, app) {
			return DeployLive
		}
	case appv1alpha1.PhaseFailed:
		if conditionCurrent {
			switch {
			case appv1alpha1.IsBuildFailureReason(reason):
				return DeployBuildFailed
			case reason == appv1alpha1.ReasonPreDeployFailed:
				return DeployPreDeployFailed
			default:
				return DeployUpdateFailed
			}
		}
	}

	if !timedOut {
		return ""
	}
	return timedOutDeployStatus(open)
}

// suspendCancelReason is the cancel_reason of a rollout a user suspend ended.
// The events feed gives it no reason code: it was not superseded (w5/m114).
// It is the canceled_suspended template's sentence (w4/591), Render's since
// w1/232.
const suspendCancelReason = "Canceled when the service was suspended"

const (
	// supersededByNewerCancelReason is DeployReasonSupersededByNewer's sentence
	// (lego/types/v1alpha1/deploy_reasons.go), pinned by tests.
	supersededByNewerCancelReason = "Superseded by a newer release"
	// supersededByPrefix is DeployReasonSupersededBy's fixed prefix before the
	// superseding dep-… id.
	supersededByPrefix = "Superseded by "
)

// supersededCancelSQL is the events feed's allow-list test for a deploy row d
// whose cancel names a supersede (w37/024): DeployReasonSupersededByNewer
// ("Superseded by a newer release") or DeployReasonSupersededBy
// ("Superseded by dep-…"). Every other cancel reason — user cancel, suspend
// (current or pre-w1/232 legacy), restart cancel, canceled-along, wait
// timeout, deleted service, deferred-deploy and build-fanout refusals — carries
// no superseded reason code. Parenthesized so callers can AND it safely.
const supersededCancelSQL = `(d.status = '` + DeployCanceled + `' AND (d.cancel_reason = '` + supersededByNewerCancelReason + `' OR d.cancel_reason ~ '^` + supersededByPrefix + `dep-[^[:space:],]+$'))`

// isSupersededCancelReason is the Go twin of supersededCancelSQL (w37/024).
func isSupersededCancelReason(cancelReason string) bool {
	if cancelReason == supersededByNewerCancelReason {
		return true
	}
	rest, ok := strings.CutPrefix(cancelReason, supersededByPrefix)
	return ok && strings.HasPrefix(rest, "dep-") && len(rest) > len("dep-") && !strings.ContainsAny(rest, " \t\r\n,")
}

// suspendEndsRollout reports that a user suspend ended this open row's
// rollout: the App is suspended (only the Suspend verb writes spec.suspended —
// an auto-hibernate park never does) and the row's release is not the one
// serving. The operator parks the App and keeps the served template, so no
// verdict would ever arrive and the row would sit "in progress" until the
// health-gate timeout failed it, blaming code that never ran (w4/m171). The
// release ends with its row (CancelRelease, w5/m114).
// Auto-hibernate keeps w6/m147's rule: the park defers, the verdict follows.
//
// The deploy a Resume opened is the exception: it rolls out while the App
// still reads suspended, and its going live lifts the suspension (w5/m773).
func suspendEndsRollout(open Deploy, app *appv1alpha1.App) bool {
	return app.Spec.Suspended && IsOpenDeployStatus(open.Status) && !releaseIsActive(open, app) && !IsResumeDeploy(open, app)
}

// requestedUnadopted reports that app carries the request for this open row's
// release, or a newer one, and the operator has not adopted the row's. The
// write that requests a release stamps it (AnnotationReleaseGeneration), lifts
// or marks a suspension with it, and lands before the row: a row newer than the
// stamp is newer than the App this pass read, whose suspension may be over.
func requestedUnadopted(open Deploy, app *appv1alpha1.App) bool {
	requested, _ := appv1alpha1.GenerationAnnotation(app, appv1alpha1.AnnotationReleaseGeneration)
	return open.Generation > app.Status.ReleaseGeneration && open.Generation <= requested
}

// IsResumeDeploy reports that open is the deploy app's Resume opened and is
// still rolling out (appv1alpha1.App.ResumeRollingRelease, w5/m773).
func IsResumeDeploy(open Deploy, app *appv1alpha1.App) bool {
	release, ok := app.ResumeRollingRelease()
	return ok && open.Generation == release
}

// supersededCancelReason is the neutral cause stamped on a reconciler cancel
// (w4/089). Prefer naming the deploy that owns the CR's current release
// generation when that generation is ahead of this row; otherwise fall back to
// a generation-agnostic line (orphaned/timed-out rows whose release gen is
// behind, or the superseding row not yet projected).
func (r *Reconciler) supersededCancelReason(ctx context.Context, open Deploy, app *appv1alpha1.App) string {
	fallback := appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonSupersededByNewer)
	if app == nil || app.Status.ReleaseGeneration <= open.Generation {
		return fallback
	}
	id, err := r.Store.DeployIDByGeneration(ctx, open.AppID, app.Status.ReleaseGeneration)
	if err != nil || id == "" {
		return fallback
	}
	if restartRelease(app) {
		return restartCanceledReason(id)
	}
	return supersededByReason(id)
}

// restartRelease reports that the App's current release is a Restart's: the
// running configuration re-released with its exact group values
// (ReleaseConfigReference.PreserveGroupValues, which only Restart sets).
func restartRelease(app *appv1alpha1.App) bool {
	ref := app.Spec.ReleaseConfig
	return ref != nil && ref.PreserveGroupValues && ref.Generation == app.Status.ReleaseGeneration
}

// endedWithNewerCancel reports that a cancel of a newer release settled below
// this open row's own, which the operator never reached: a cancel that left no
// older deploy running (CancelRelease's survivor), such as one of a
// configuration change. The deploy a cancel leaves running stays the reported
// release until it settles, so it never reads as ended here.
func endedWithNewerCancel(open Deploy, app *appv1alpha1.App) bool {
	canceled, ok := canceledReleaseGeneration(app)
	return ok && open.Generation != 0 && canceled > open.Generation && app.Status.ReleaseGeneration < open.Generation
}

// awaitingSurvivor reports that the latest request's cancel named this row's
// release as the one it leaves running (AnnotationSurvivingReleaseGeneration)
// and the operator has not made it the reported release yet. A deploy requested
// since replaces both, and the row closes as superseded as before.
func awaitingSurvivor(open Deploy, app *appv1alpha1.App) bool {
	survivor, ok := appv1alpha1.GenerationAnnotation(app, appv1alpha1.AnnotationSurvivingReleaseGeneration)
	if !ok || open.Generation != survivor || app.Status.ReleaseGeneration == survivor {
		return false
	}
	canceled, stamped := canceledReleaseGeneration(app)
	requested, _ := appv1alpha1.GenerationAnnotation(app, appv1alpha1.AnnotationReleaseGeneration)
	return stamped && canceled > survivor && requested == canceled
}

// canceledAlongReason names the deploy whose cancel ended this row's release
// with it (endedWithNewerCancel).
func (r *Reconciler) canceledAlongReason(ctx context.Context, open Deploy, app *appv1alpha1.App) string {
	canceled, _ := canceledReleaseGeneration(app)
	if id, err := r.Store.DeployIDByGeneration(ctx, open.AppID, canceled); err == nil && id != "" {
		return appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonCanceledAlongWith, deployParam(id))
	}
	return appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonCanceledAlongNewer)
}

// servedReleaseImage is the image a release that served ran, read after a newer
// release was adopted, when status.image may already be the newer release's
// (w8/m119). The operator records each release's applied pod template under its
// generation; a release with none (a static site, a cron job) is read from
// status.image only while the newer release still builds, before it can take
// status.image over. "" when neither is evidence.
func (r *Reconciler) servedReleaseImage(ctx context.Context, app *appv1alpha1.App, generation int64) string {
	rec := &corev1.Secret{}
	key := client.ObjectKey{Namespace: app.Namespace, Name: appv1alpha1.ReleaseRecordName(app.Name, generation)}
	if err := r.Client.Get(ctx, key, rec); err == nil {
		var tmpl corev1.PodTemplateSpec
		if json.Unmarshal(rec.Data[appv1alpha1.ReleaseRecordPodTemplateKey], &tmpl) == nil {
			for _, c := range tmpl.Spec.Containers {
				if c.Name == appv1alpha1.ReleaseRecordAppContainer {
					return c.Image
				}
			}
		}
	} else if !apierrors.IsNotFound(err) {
		log.Printf("controlplane: read release record %s/%s: %v", key.Namespace, key.Name, err)
	}
	if app.Status.Phase == appv1alpha1.PhaseBuilding {
		return app.Status.Image
	}
	return ""
}

// releaseHTTPPort snapshots the port of the web release that went live. A
// configured service reads its serving settings only for the active revision.
// Image networks are matched by both image and release so an older row cannot
// pick up a newer candidate's port.
func releaseHTTPPort(app *appv1alpha1.App, generation int64, image string) int32 {
	if generation <= 0 || image == "" || app.Spec.Type != appv1alpha1.TypeWebService {
		return 0
	}
	if !app.RuntimeSpec().UsesWebImagePorts() {
		if servesGeneration(app, generation) && (app.Status.ReleaseGeneration == 0 || app.Status.ReleaseGeneration == generation) {
			port := app.ServingPort()
			if port > 0 && port <= 65535 && !appv1alpha1.IsReservedImagePort(port) {
				return port
			}
		}
		return 0
	}
	for _, network := range []*appv1alpha1.ImageNetworkStatus{app.Status.ServingNetwork, app.Status.ImageNetwork} {
		if network == nil || network.HTTPSelection == "" || network.Image != image || network.PrimaryPort < 1 ||
			network.PrimaryPort > 65535 || appv1alpha1.IsReservedImagePort(network.PrimaryPort) {
			continue
		}
		if observed, ok := appv1alpha1.RevisionGeneration(network.Revision); ok && observed == generation {
			return network.PrimaryPort
		}
	}
	return 0
}

// releaseImageDigest is the digest the operator recorded for generation's
// release (status.imageDigest, w8/m122), or "" when the record is another
// release's — never a previous release's digest on a newer row.
func releaseImageDigest(app *appv1alpha1.App, generation int64) string {
	d := app.Status.ImageDigest
	if d == nil || generation == 0 || d.Generation != generation {
		return ""
	}
	return d.Digest
}

// liveURLs are the URLs a web service answers at as its deploy goes live, for
// the primary URL block Render's deploy log writes after its live line
// (w32/m567): status.urls, the hosts the operator serves without wildcards,
// with the primary first. Render's primary is a custom domain once the service
// has one, so it is the first custom host served (spec.host, then spec.hosts
// in the order they were added) that is not the redirecting side of a
// www<->apex pair, else the first URL served (status.url). Every other type
// records none: a static site's log ends at its live line, and a private
// service, a worker and a cron job have no public URL.
func liveURLs(app *appv1alpha1.App) []string {
	served := app.Status.URLs
	if (app.Spec.Type != "" && app.Spec.Type != appv1alpha1.TypeWebService) || len(served) == 0 {
		return nil
	}
	primary := served[0]
	for _, host := range append([]string{app.Spec.Host}, app.Spec.Hosts...) {
		_, redirects := app.Spec.HostRedirects[host]
		if url := "https://" + host; host != "" && !redirects && slices.Contains(served, url) {
			primary = url
			break
		}
	}
	out := []string{primary}
	for _, url := range served {
		if url != primary {
			out = append(out, url)
		}
	}
	return out
}

// builtCommit is the commit a source build of ref checked out, which the
// operator reads from the image's revision label. It backfills a deploy whose
// trigger-time lookup failed (w4/458). Empty for an image-backed service, an
// unread label, or a label cached for another image.
func builtCommit(app *appv1alpha1.App, ref string) string {
	rev := app.Status.ImageRevision
	if app.Spec.Repo == "" || ref == "" || rev == nil || rev.Image != ref {
		return ""
	}
	return rev.Commit
}

// servesGeneration reports that status.activeRevision names generation: the
// operator records a release there only once it serves.
func servesGeneration(app *appv1alpha1.App, generation int64) bool {
	served, ok := appv1alpha1.RevisionGeneration(app.Status.ActiveRevision)
	return ok && generation != 0 && served == generation
}

// supersededDeployStatus decides the open row's fate when the CR's release
// generation no longer matches it. settled=false means the generations agree and
// the caller should read live phase evidence instead.
func supersededDeployStatus(open Deploy, app *appv1alpha1.App, timedOut bool) (string, bool) {
	// A build failure the operator durably recorded against THIS row's release
	// generation is the row's own verdict, and it outranks every generation
	// comparison below (w6/m100). Without this the failure is invisible within
	// one resync: the operator advances status.releaseGeneration to the deploy
	// that was queued behind this one milliseconds after recording the failure,
	// so by the time this pass reads the CR the row looks merely superseded and
	// would close canceled — losing both the build_failed terminal and the
	// build error the tenant needs. status.conditions[Build] survives that
	// advance precisely so this stays readable.
	if isBuildPhase(open.Status) {
		if _, ok := recordedBuildFailure(app, open.Generation); ok {
			return DeployBuildFailed, true
		}
	}
	// Nothing will adopt this row's release once a newer cancel settled below
	// it, and only the gate timeout below would close the row (w8/m117).
	if endedWithNewerCancel(open, app) {
		return DeployCanceled, true
	}
	// A reported release generation PAST the open row's means the row's release
	// can never advance again: generations are monotonic. The operator holds a
	// newer release until the one in flight settles (releaseInFlight, w8/m119),
	// so the row's own settled verdict outlives the adoption and decides first:
	// a release that served (status.activeRevision still names it until the
	// newer one serves) is live, and a failed rollout or pre-deploy step keeps
	// its failure. Only a release that never settled closes canceled: one a
	// Restart, Rollback or user Cancel ended, or one the operator abandoned
	// unpinned (a prebuilt image superseded mid-rollout). Only
	// status.releaseGeneration is trusted here: the legacy metadata-generation
	// fallback below also moves for operational churn (manual scale), which must
	// keep waiting, not cancel a live rollout's row.
	if app.Status.ReleaseGeneration > 0 && open.Generation != 0 && app.Status.ReleaseGeneration > open.Generation {
		switch {
		case servesGeneration(app, open.Generation):
			return DeployLive, true
		case preDeployStatusAt(app, open.Generation) == PreDeployFailed:
			return DeployPreDeployFailed, true
		}
		if _, _, ok := recordedRolloutFailure(app, open.Generation); ok {
			return DeployUpdateFailed, true
		}
		return DeployCanceled, true
	}
	generation := appReleaseGeneration(app)
	if generation == 0 || open.Generation == 0 || generation == open.Generation {
		return "", false
	}
	// A queued row ahead of the operator's reported release is the intentional
	// latest-pending slot. It may wait through the active release's entire build
	// and rollout budget, so elapsed time is not evidence that it is orphaned.
	// A newer trigger replaces it transactionally; the operator eventually
	// adopts its generation after the active release settles.
	if open.OverlapPending && open.Status == DeployQueued && generation < open.Generation {
		return "", true
	}
	// The CR's release generation no longer matches this open row. Usually a
	// brief transient while the operator catches up to a just-patched spec, so
	// keep waiting. But once the row has sat past its gate timeout the match
	// will never arrive: if the App CR was deleted and recreated — e.g. the
	// ADR043 per-tenant-namespace migration re-applying every CR — its
	// status.releaseGeneration restarts BELOW this row's stored generation, so
	// the release can never be adopted and the row would otherwise report
	// "in progress" forever (a healthy PhaseRunning App never trips the
	// phase-switch timeout below). Close it canceled — the terminal the
	// superseded case above already uses — but only for a release-generation-
	// aware operator (status.releaseGeneration > 0); a legacy operator's
	// metadata generation also moves for operational churn (manual scale), so
	// canceled is the wrong verdict to reach on its evidence.
	if !timedOut {
		return "", true
	}
	if app.Status.ReleaseGeneration > 0 {
		return DeployCanceled, true
	}
	// Legacy operator, past the gate timeout. The guard above is about which
	// TERMINAL to pick, not about whether to pick one (w6/m95 t003): metadata
	// generation is untrustworthy evidence that this row was SUPERSEDED, so it
	// must not be reported canceled — but it is not evidence of anything else
	// either, and returning settled-with-no-status here left the row open
	// forever, the very stranding this whole branch exists to prevent. Fail it
	// out in its last observed phase instead, exactly as an unmatched row with
	// no generation mismatch at all already does.
	return timedOutDeployStatus(open), true
}

// timedOutDeployStatus fails an open row out in the phase it was last known to
// be in, once no live evidence has moved it before the gate timeout.
func timedOutDeployStatus(open Deploy) string {
	switch open.Status {
	case DeployQueued:
		if open.Image != "" {
			return DeployUpdateFailed
		}
		return DeployBuildFailed
	case DeployBuildInProgress:
		return DeployBuildFailed
	case DeployPreDeployInProgress:
		return DeployPreDeployFailed
	default:
		return DeployUpdateFailed
	}
}

// recordedBuildFailure reads the operator's durable build verdict for one
// deploy row's release generation, returning the build error message it
// carries. See supersededDeployStatus for why that verdict outranks the
// generation comparison there.
func recordedBuildFailure(app *appv1alpha1.App, generation int64) (string, bool) {
	if v := releaseBuildVerdict(app, generation); v != nil {
		return v.Message, true
	}
	return "", false
}

// releaseBuildVerdict is the operator's durable build failure verdict
// (status.conditions[Build], w6/m100) attributed to one deploy row's release
// generation, or nil when that release has none.
func releaseBuildVerdict(app *appv1alpha1.App, generation int64) *metav1.Condition {
	cond := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionBuild)
	if generation == 0 || cond == nil || cond.ObservedGeneration != generation ||
		!appv1alpha1.IsBuildFailureReason(cond.Reason) {
		return nil
	}
	return cond
}

// pipelineMinutesExhaustedFact is the pipeline_minutes_exhausted fact of a
// deploy closing build_failed because the operator refused its build: the
// workspace had used its plan's pipeline minutes and could buy no more
// (ReasonBuildMinutesExhausted on the Build verdict of the row's own release).
// At is left to the insert's now: the operator keeps the Build condition False
// across failures, so its LastTransitionTime is the App's first build failure,
// not this refusal. The first pass that sees the refusal dates it, before the
// close that follows. Keyed by the deploy, so one refused deploy is one event.
func pipelineMinutesExhaustedFact(open Deploy, app *appv1alpha1.App, status string) (ServiceEventFact, bool) {
	if status != DeployBuildFailed || !CanTransitionDeploy(open.Status, status) {
		return ServiceEventFact{}, false
	}
	if v := releaseBuildVerdict(app, open.Generation); v == nil || v.Reason != appv1alpha1.ReasonBuildMinutesExhausted {
		return ServiceEventFact{}, false
	}
	return ServiceEventFact{
		SourceKey: "deploy:" + open.ID + ":" + string(EventFactPipelineMinutesExhausted),
		AppID:     open.AppID,
		Type:      EventFactPipelineMinutesExhausted,
		DeployID:  open.ID,
		Image:     open.Image,
	}, true
}

// recordedBuildRun reads the operator's recorded build execution window
// (status.buildRun, w6/m123) for one deploy row's release generation, to the
// microsecond the operator recorded it at (w37/069). Like
// recordedBuildFailure, the Generation attribution is what lets a row trust
// the window even after status.releaseGeneration has moved past it.
func recordedBuildRun(app *appv1alpha1.App, generation int64) (start, finish time.Time, ok bool) {
	br := app.Status.BuildRun
	if br == nil || generation == 0 || br.Generation != generation {
		return time.Time{}, time.Time{}, false
	}
	start, serr := time.Parse(time.RFC3339Nano, br.StartedAt)
	finish, ferr := time.Parse(time.RFC3339Nano, br.FinishedAt)
	if serr != nil || ferr != nil {
		return time.Time{}, time.Time{}, false
	}
	return start, finish, true
}

// buildWindow is the operator's recorded build execution window for one
// deploy row's release (recordedBuildRun).
type buildWindow struct{ start, finish time.Time }

// recordedBuildWindow is recordedBuildRun as buildLifecycleFacts takes it;
// nil when no window matches the row's generation.
func recordedBuildWindow(app *appv1alpha1.App, open Deploy) *buildWindow {
	if start, finish, ok := recordedBuildRun(app, open.Generation); ok {
		return &buildWindow{start: start, finish: finish}
	}
	return nil
}

func (w *buildWindow) startOrNil() *time.Time {
	if w == nil {
		return nil
	}
	return &w.start
}

// buildRunStart is recordedBuildRun's start as the nullable evidence value
// TransitionDeploy takes; nil when no window matches the row's generation.
func buildRunStart(app *appv1alpha1.App, open Deploy) *time.Time {
	if start, _, ok := recordedBuildRun(app, open.Generation); ok {
		return &start
	}
	return nil
}

// failedPreDeployStart is the recorded start of the failed pre-deploy step
// attributed to the row's own release generation (w4/316): a step that failed
// between two observations was never seen executing, but the operator's Job
// start says when it began. nil when the record is absent, another
// generation's, not a failure, or carries no parseable start — never
// preDeployTimes's fallback clock.
func failedPreDeployStart(app *appv1alpha1.App, open Deploy) *time.Time {
	if open.Generation <= 0 || preDeployStatusAt(app, open.Generation) != PreDeployFailed {
		return nil
	}
	if start, ok := parseObservedTime(app.Status.PreDeploy.StartedAt); ok && !start.IsZero() {
		return &start
	}
	return nil
}

// releaseDispatchStart is when the operator dispatched the row's own release
// generation (status.releaseStart, w4/449): a prebuilt-image release that rolled
// out between two observations was never seen in progress, but the operator
// saw it begin. nil when the record is absent, another generation's, or
// carries no parseable start — never the close's observation clock.
func releaseDispatchStart(app *appv1alpha1.App, open Deploy) *time.Time {
	rs := app.Status.ReleaseStart
	if open.Generation <= 0 || rs == nil || rs.Generation != open.Generation {
		return nil
	}
	if start, ok := parseObservedTime(rs.StartedAt); ok && !start.IsZero() {
		return &start
	}
	return nil
}

func appReleaseGeneration(app *appv1alpha1.App) int64 {
	if app.Status.ReleaseGeneration > 0 {
		return app.Status.ReleaseGeneration
	}
	return app.Generation
}

func releaseIsActive(open Deploy, app *appv1alpha1.App) bool {
	if app.Status.ReleaseGeneration > 0 {
		return app.Status.ReleaseGeneration == open.Generation && servesGeneration(app, open.Generation)
	}
	return app.Status.ObservedGeneration == app.Generation
}

// failureReasonFor picks what to stamp as a failing deploy's failure_reason
// (w9/011): the current generation's Ready-condition message when the operator
// diagnosed a concrete defect (crash loop, image pull, unresolvable container
// config, a container the runtime cannot create, a quota-blocked rollout,
// build or pre-deploy failure — their messages
// are written to be user-actionable), the raw condition message for any other
// PhaseFailed, and a synthesized timeout line when the condition proves nothing
// (a pure health-gate-timeout close).
//
// CreateContainerConfigError was the gap w7/m79 closed. A pod whose Secret or
// ConfigMap reference cannot be resolved never starts, so its App stays in
// PhaseDeploying with a Ready=False condition the switch below did not
// recognise — and the deploy therefore closed with the generic
// "did not become healthy within the health-gate window" line while the
// operator already knew the exact missing object. That is the 2026-08-08
// incident's first failure leg: the cause existed, in the right place, and was
// thrown away one step before the user could see it.
//
// RolloutBlockedByQuota is the no-pods-at-all sibling of the same gap: the
// workspace ResourceQuota rejects the surge pod, so no pod object ever exists
// and every pod-state diagnosis stays blind — but the ReplicaSet's FailedCreate
// verdict already names the quota, and the operator stamps it on the App
// condition (lego/operator reportRolloutProgress). ServedReleaseCannotStart is
// the same verdict one step earlier, while a wake or resume starts the release
// that served before the newer one rolls (w5/m123).
//
// RegistryCredsPending and BuildQueued are the third instance of the same gap
// (w6/m95). Both park an App in PhaseBuilding with a message that already names
// what the build is waiting on — a registry credential the running zot has not
// re-read, a concurrency cap, a node the scheduler cannot find, a Job whose pod
// was never created. A row that times out in one of those waits used to close
// with the health-gate line, which is wrong twice over: no health gate ran, and
// it points at service logs that do not exist because the service never built.
func failureReasonFor(app *appv1alpha1.App, status string) (string, string) {
	if msg, code, ok := currentFailureReason(app); ok {
		return msg, code
	}
	return timedOutDeployReason(status), ""
}

// currentFailureReason is failureReasonFor without the generic fallback: the
// current generation's Ready diagnosis, if it names one.
func currentFailureReason(app *appv1alpha1.App) (string, string, bool) {
	for i := range app.Status.Conditions {
		c := &app.Status.Conditions[i]
		if c.Type != appv1alpha1.ConditionReady || c.ObservedGeneration != app.Generation {
			continue
		}
		switch {
		case imagePullFailure(c.Reason):
			return c.Message, EventReasonImagePullBackoff, true
		case stallDiagnosis(c.Reason) || c.Reason == appv1alpha1.ReasonPreDeployFailed:
			return c.Message, "", true
		case c.Reason == appv1alpha1.ReasonBuildQueued || c.Reason == appv1alpha1.ReasonRegistryCredsPending:
			if c.Message != "" {
				return appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonBuildNeverStarted,
					appv1alpha1.DeployReasonParam{Name: "cause", Value: c.Message}), "", true
			}
		case appv1alpha1.IsBuildFailureReason(c.Reason):
			return c.Message, "", true
		}
		if app.Status.Phase == appv1alpha1.PhaseFailed && c.Message != "" {
			return c.Message, "", true
		}
	}
	return "", "", false
}

// deployStallReason is the in-flight half of failureReasonFor: what the
// operator's current Ready condition says is holding this rollout up, or "" if
// nothing is (the rollout is progressing, or the condition predates this
// generation and says nothing about it).
//
// Only diagnoses that name a concrete, user-actionable defect qualify.
// "RolloutProgressing" and "RolloutSettling" are ordinary progress and must
// stay silent — reporting them would turn every healthy deploy into a stall.
func deployStallReason(app *appv1alpha1.App) string {
	if app == nil {
		return ""
	}
	for i := range app.Status.Conditions {
		c := &app.Status.Conditions[i]
		if c.Type != appv1alpha1.ConditionReady || c.ObservedGeneration != app.Generation {
			continue
		}
		if c.Status != metav1.ConditionFalse || !stallDiagnosis(c.Reason) {
			return ""
		}
		return c.Message
	}
	return ""
}

// deployStallObservation is deployStallReason for the open row's write: ok=false
// while Ready says nothing of the rollout as it is now, and must not clear a
// diagnosis or end its port scan. It parks the App, which describes the
// service, or it predates a setting saved while the release rolls out (a
// scale, a domain), which the operator has yet to observe (w3-routine/371).
func deployStallObservation(app *appv1alpha1.App) (string, bool) {
	if c := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionReady); c != nil &&
		(c.ObservedGeneration != app.Generation || parkReason(c.Reason)) {
		return "", false
	}
	return deployStallReason(app), true
}

// queuedDependencyWait is the dependency wait the App's current Ready
// condition holds a created or queued row's release in, a linked datastore
// being created (w6/184) or a linked service's first deploy (w6/189), when the
// row does not hold it yet (w22/073).
func queuedDependencyWait(open Deploy, app *appv1alpha1.App) (DeployQueuedWait, bool) {
	if open.Status != DeployCreated && open.Status != DeployQueued {
		return DeployQueuedWait{}, false
	}
	c := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionReady)
	if c == nil || c.ObservedGeneration != app.Generation || c.Status != metav1.ConditionFalse ||
		(c.Reason != appv1alpha1.ReasonDatastorePending && c.Reason != appv1alpha1.ReasonServicePending) {
		return DeployQueuedWait{}, false
	}
	wait := DeployQueuedWait{Reason: c.Reason, Message: c.Message}
	return wait, !slices.Contains(open.QueuedWaits, wait)
}

// parkReason reports a Ready reason for an App parked at zero on purpose.
func parkReason(reason string) bool {
	return reason == appv1alpha1.ReasonSuspended || reason == appv1alpha1.ReasonAutoHibernated
}

// stallDiagnosis lists the Ready=False reasons that explain a rollout rather
// than merely describing it. Each is written by the operator's own pod/
// ReplicaSet inspection and names something the user can act on.
func stallDiagnosis(reason string) bool {
	switch reason {
	case appv1alpha1.ReasonHealthCheckFailing, appv1alpha1.ReasonHTTPPortDiscovery, appv1alpha1.ReasonCrashLoopBackOff,
		appv1alpha1.ReasonImagePullBackOff, appv1alpha1.ReasonInvalidImageName, appv1alpha1.ReasonCreateContainerConfigError,
		appv1alpha1.ReasonCreateContainerError,
		appv1alpha1.ReasonRolloutBlockedByQuota, appv1alpha1.ReasonUnschedulable,
		appv1alpha1.ReasonContainerCreating, appv1alpha1.ReasonServedReleaseCannotStart,
		appv1alpha1.ReasonImageRegistryRateLimited, appv1alpha1.ReasonImageRegistryUnavailable,
		appv1alpha1.ReasonDatastorePending, appv1alpha1.ReasonServicePending, appv1alpha1.ReasonPublishBlocked:
		return true
	}
	return false
}

// timedOutDeployReason names the budget that actually expired when nothing else
// diagnosed the failure. One line per gate, because "did not become healthy
// within the health-gate window; check the service logs" is only true of the
// rollout gate — told to someone whose build never produced an image it sends
// them to logs that were never written.
func timedOutDeployReason(status string) string {
	switch status {
	case DeployBuildFailed:
		return appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonBuildTimedOut)
	case DeployPreDeployFailed:
		return appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonPreDeployTimedOut)
	default:
		return appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonHealthTimedOut)
	}
}

// abandonedDeployReason is timedOutDeployReason's sibling for the rows
// settleAbandonedDeploys closes: same expired budget, but the control plane
// could not read the App CR at all this pass, so it says so rather than
// implying it observed a build or a rollout that failed.
func abandonedDeployReason(status string) string {
	if status == DeployBuildFailed {
		return appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonBuildAbandoned)
	}
	return appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonDeployAbandoned)
}

// concreteContainerFailure reports whether a Ready=False reason names a defect
// in the current revision's containers, as opposed to a rollout still making
// ordinary progress. Only these count as a truthful failed-instance observation
// while a deploy is still open and retrying.
//
// CreateContainerConfigError belongs here for the same reason the others do:
// a pod that cannot resolve its Secret/ConfigMap reference will never start, so
// treating it as ordinary progress means the instance is silently unobserved
// for the whole health-gate window — as does an image reference the kubelet
// cannot even parse (InvalidImageName), which no retry will fix. Transience is
// handled one layer up by debounceUnhealthy, which requires two consecutive
// passes — so a Secret that simply has not been materialised yet costs one
// tick, not a false alarm.
//
// CreateContainerError can pass too, on a new node that does not have its
// seccomp profile yet, and that outlasts the debounce. The operator writes it
// only for a container that still cannot be created minutes after its pod was
// placed (stuckPodMessage).
func concreteContainerFailure(reason string) bool {
	switch reason {
	case appv1alpha1.ReasonImagePullBackOff, appv1alpha1.ReasonInvalidImageName,
		appv1alpha1.ReasonCrashLoopBackOff, appv1alpha1.ReasonCreateContainerConfigError,
		appv1alpha1.ReasonCreateContainerError:
		return true
	}
	return false
}

// preRuntimeFailure reports Ready=False reasons written before dispatchRuntime
// has inspected or changed an instance. They are release/configuration
// refusals, not evidence that a running instance stopped passing readiness.
// Leaving availability unobserved prevents the Events feed and Critical push
// policy from inventing a server_failed/readiness_failed outage for them; the
// corresponding deploy row carries the actionable failure reason.
func preRuntimeFailure(reason string) bool {
	switch reason {
	case "ProtectedSecretReference", "PerAppRegistryCredsFailed", "RegistryPullSecretFailed",
		appv1alpha1.ReasonDatastorePending, appv1alpha1.ReasonServicePending:
		return true
	}
	return false
}

// servingRevisionDown reports the operator's current-generation verdict that
// the App's active revision has no ready pod (ConditionServing False) while a
// new release builds. Only then is the active revision the Deployment's only
// revision: during a rollout its pods are replaced by the new revision's before
// ActiveRevision moves, so Serving=False there does not mean nothing serves.
func servingRevisionDown(app *appv1alpha1.App, serving *metav1.Condition) bool {
	return serving != nil && app.Status.Phase == appv1alpha1.PhaseBuilding &&
		app.Status.ActiveRevision != "" && app.Spec.Disk == nil &&
		serving.ObservedGeneration == app.Generation && serving.Status == metav1.ConditionFalse &&
		serving.Reason == appv1alpha1.ReasonServingRevisionUnavailable
}

// servingRevisionUp reports the operator's current-generation verdict that the
// App's active revision has a ready pod while a release builds, rolls out or
// runs.
func servingRevisionUp(app *appv1alpha1.App, serving *metav1.Condition) bool {
	switch app.Status.Phase {
	case appv1alpha1.PhaseBuilding, appv1alpha1.PhaseDeploying, appv1alpha1.PhaseRunning:
		return serving != nil && serving.ObservedGeneration == app.Generation && serving.Status == metav1.ConditionTrue
	}
	return false
}

func readyReasonForGeneration(app *appv1alpha1.App) (string, bool) {
	for i := range app.Status.Conditions {
		ready := &app.Status.Conditions[i]
		if ready.Type == appv1alpha1.ConditionReady && ready.ObservedGeneration == app.Generation {
			return ready.Reason, true
		}
	}
	return "", false
}

func observedServiceStateFor(appID string, app *appv1alpha1.App, hasOpenDeploy bool) ObservedServiceState {
	obs := ObservedServiceState{
		AppID:        appID,
		At:           time.Now().UTC(),
		ServicePhase: string(app.Status.Phase),
		// The operator never writes spec.suspended — only the user-driven
		// Suspend verb does — so this cleanly separates a real suspension from
		// free-tier idle auto-hibernation, which scales to 0 without it.
		Suspended: app.Spec.Suspended,
	}
	// A service a Resume brings back still answers as suspended while its
	// deploy rolls out, and is back only once that deploy is live, when the
	// suspension lifts (w5/m773): until then it reads parked, so the feed
	// reports no availability edge of a release nobody can reach, and its
	// service_resumed comes with the lift.
	if app.ResumeRolling() {
		obs.ServicePhase = string(appv1alpha1.PhaseHibernated)
		obs.AvailabilityObserved = app.Spec.Type != appv1alpha1.TypeCronJob
		return obs
	}
	// A cron job has no instance and no health check, so no availability:
	// Render reports only its failed runs. Its phase still records, for the
	// suspend and resume events (w10/m420).
	if app.Spec.Type == appv1alpha1.TypeCronJob {
		return obs
	}
	if app.Status.Phase == appv1alpha1.PhaseHibernated {
		obs.AvailabilityObserved = true
		reason, current := readyReasonForGeneration(app)
		obs.Asleep = current && reason == appv1alpha1.ReasonAutoHibernated
		return obs
	}
	// A failed disk restore leaves the service stopped on a disk that may be
	// half written, until the owner restores again. That is an outage whatever
	// else is open: no deploy can end it.
	if failed, at := diskRestoreFailure(app); failed {
		if app.Status.ActiveRevision != "" && !app.Spec.Suspended {
			obs.Availability = "unhealthy"
			obs.AvailabilityObserved = true
			obs.ReasonCode = EventReasonDiskRestoreFailed
			obs.ReadyTransitionAt = at
		}
		return obs
	}
	for i := range app.Status.Conditions {
		condition := &app.Status.Conditions[i]
		if condition.Type != appv1alpha1.ConditionReady {
			continue
		}
		switch condition.Status {
		case metav1.ConditionTrue:
			if app.Status.Phase == appv1alpha1.PhaseRunning {
				obs.Availability = "healthy"
				obs.AvailabilityObserved = true
				obs.ReadyUnconfirmed = condition.ObservedGeneration != app.Generation
				obs.ReadyTransitionAt = condition.LastTransitionTime.Time
			}
		case metav1.ConditionFalse:
			// A new revision's container failure is a deploy diagnosis, not an
			// outage, when the operator has observed the active pods ready. So
			// is one unready instance of a live release while others serve: a
			// served release's lost readiness keeps phase Running (w4/m327). So
			// is a build over a release that still serves: the open-deploy
			// guard below cannot cover it, because a cancel closes the row a
			// pass before the operator leaves Building (w8/297).
			serving := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionServing)
			if servingRevisionUp(app, serving) {
				obs.Availability = "healthy"
				obs.AvailabilityObserved = true
				obs.ReadyUnconfirmed = true
				obs.ReadyTransitionAt = serving.LastTransitionTime.Time
				break
			}
			// A gate that failed before runtime dispatch says nothing about the
			// serving instance's availability. In particular, do not collapse it
			// into readiness_failed merely because the deploy row has since closed.
			if preRuntimeFailure(condition.Reason) {
				break
			}
			// The operator observed that no pod of the active revision is ready
			// while a new release builds: the service is down to every caller
			// (w1/m185: beancount-cms-v2's live pod was evicted and its
			// replacement never pulled while builds retried for hours, and no
			// server_failed fired). A disk-backed service is left to its deploy:
			// Recreate's documented downtime is the deploy's to report.
			if servingRevisionDown(app, serving) {
				obs.Availability = "unhealthy"
				obs.AvailabilityObserved = true
				obs = withOutageCause(obs, app, condition, hasOpenDeploy)
				obs.ReadyTransitionAt = serving.LastTransitionTime.Time
				break
			}
			// Ordinary rollout progress is not a service failure. A concrete
			// current-revision container failure is still a truthful failed
			// instance observation even while its deploy remains open/retrying.
			if hasOpenDeploy && !concreteContainerFailure(condition.Reason) {
				break
			}
			// Nor is the downtime of a disk restore the owner asked for.
			restore := diskRestoreDowntimeOf(app, condition)
			if restore.explains(condition.Reason, obs.At) {
				break
			}
			// RolloutSettling = the operator's live pod scan says the full
			// current-revision complement is ready and only the Deployment's
			// status bookkeeping lags (old-pod reap, KCM catch-up) — the
			// service is serving, so it is excluded from availability like
			// Suspended/AutoHibernated (w3/m78 live-leg finding).
			if app.Status.ActiveRevision != "" && !parkReason(condition.Reason) &&
				condition.Reason != appv1alpha1.ReasonRolloutSettling {
				obs.Availability = "unhealthy"
				obs.AvailabilityObserved = true
				obs.ConcreteFailure = concreteContainerFailure(condition.Reason)
				obs.NodeUnreachable = condition.Reason == appv1alpha1.ReasonNodeUnreachable
				obs.NodeLost = condition.Reason == appv1alpha1.ReasonNodeLost || obs.NodeUnreachable
				// A node loss is not a readiness failure of the service's own
				// container; server_hardware_failure carries no reason code.
				if !obs.NodeLost {
					obs = withOutageCause(obs, app, condition, hasOpenDeploy)
				}
				obs.ReadyTransitionAt = restore.outageAt(condition)
				if hasOpenDeploy {
					// Ready went False when the rollout began, which dates a crash
					// later in a RollingUpdate too early; the serving revision
					// stopped when Serving went False. Never earlier than the
					// rollout: a Serving stop carried over from before it says
					// nothing about this one, and with no stop recorded Ready's
					// time keeps the stale guard a real clock (w5/083).
					if stopped := servingStoppedAt(serving, app.Generation); stopped.After(obs.ReadyTransitionAt) {
						obs.ReadyTransitionAt = stopped
					}
				}
			}
		}
		break
	}
	return obs
}

// withOutageCause is obs naming why the outage ready, app's Ready condition,
// describes happened (w3-routine/289): the exit a crash loop repeats, an image
// that cannot be pulled, or otherwise the failed health check, with what the
// check last got back. A crash loop whose exit no record holds, a container
// whose configuration does not resolve, and a container the runtime cannot
// create name no reason rather than a health
// check that never ran. A loop of restarts for failed health checks names the
// check.
func withOutageCause(obs ObservedServiceState, app *appv1alpha1.App, ready *metav1.Condition, hasOpenDeploy bool) ObservedServiceState {
	switch {
	case ready.Reason == appv1alpha1.ReasonCrashLoopBackOff:
		switch exit, ok := crashLoopExit(app, ready, hasOpenDeploy); {
		case ok && exit.Unhealthy:
			obs.ReasonCode, obs.HealthCheckResult = EventReasonReadinessFailed, exit.HealthCheckResult
		case ok:
			obs.ReasonCode, obs.ExitCode, obs.MemoryLimit = exitCause(app, exit)
		}
	case imagePullFailure(ready.Reason):
		obs.ReasonCode = EventReasonImagePullBackoff
	case ready.Reason == appv1alpha1.ReasonCreateContainerConfigError,
		ready.Reason == appv1alpha1.ReasonCreateContainerError:
	default:
		obs.ReasonCode = EventReasonReadinessFailed
		obs.HealthCheckResult = healthCheckResult(app, ready)
	}
	return obs
}

// crashLoopExit is how the crash loop ready names last ended. A release still
// rolling out under its open deploy reports through status.rolloutFailure. The
// served release, crash-looping on its own or as a wake starts it, reports
// through status.instanceExits, newest first, of which only those since Ready
// went False belong to this outage. A record left by an earlier failed deploy
// is neither.
func crashLoopExit(app *appv1alpha1.App, ready *metav1.Condition, hasOpenDeploy bool) (appv1alpha1.InstanceExit, bool) {
	if f := app.Status.RolloutFailure; hasOpenDeploy && f != nil && f.ExitCode != nil &&
		f.Generation == appReleaseGeneration(app) && !servesGeneration(app, f.Generation) {
		return appv1alpha1.InstanceExit{ExitCode: *f.ExitCode, OOMKilled: f.OOMKilled}, true
	}
	since := ready.LastTransitionTime.Add(-instanceExitOutageLead)
	for _, e := range app.Status.InstanceExits {
		if e.FinishedAt.Time.Before(since) {
			break
		}
		if !e.Evicted {
			return e, true
		}
	}
	return appv1alpha1.InstanceExit{}, false
}

// healthCheckResult is what the failing health check last got back, as the
// operator recorded it (status.healthCheckFailure, w6/m634), while ready, the
// App's Ready condition, names that failing check; "" otherwise, when the
// surfaces keep their generic sentence. Bounded like the status field, in
// case a status ever carries more.
func healthCheckResult(app *appv1alpha1.App, ready *metav1.Condition) string {
	failure := app.Status.HealthCheckFailure
	if failure == nil || ready.Status != metav1.ConditionFalse || ready.Reason != appv1alpha1.ReasonHealthCheckFailing {
		return ""
	}
	return appv1alpha1.BoundHealthCheckFailure(failure.Message)
}

// servingStoppedAt is when the serving revision stopped serving: the
// transition of a Serving=False condition the operator wrote for generation,
// or zero when there is none to trust.
func servingStoppedAt(serving *metav1.Condition, generation int64) time.Time {
	if serving == nil || serving.Status != metav1.ConditionFalse || serving.ObservedGeneration != generation {
		return time.Time{}
	}
	return serving.LastTransitionTime.Time
}

func (r *Reconciler) recordAutoscalingObservations(ctx context.Context, appID string, app *appv1alpha1.App) {
	pending := app.PendingAutoscalingSupersessions()
	facts := make([]ServiceEventFact, 0, 2*(len(pending)+1))
	for i := range pending {
		facts = appendAutoscalingFacts(facts, appID, &pending[i])
	}
	facts = appendAutoscalingFacts(facts, appID, app.Status.Autoscaling)
	if len(facts) > 0 {
		if err := r.Store.InsertServiceEventFacts(ctx, facts); err != nil {
			log.Printf("controlplane: record autoscaling facts for %s: %v", appID, err)
			return
		}
	}
	if len(pending) == 0 {
		return
	}

	// A conflict leaves the transitions in status. On the next resync the
	// same source keys make recording them again harmless.
	observed := app.DeepCopy()
	metav1.SetMetaDataAnnotation(&observed.ObjectMeta, appv1alpha1.AnnotationAutoscalingObserved, pending[len(pending)-1].TransitionID)
	patch := client.MergeFromWithOptions(app, client.MergeFromWithOptimisticLock{})
	if err := r.Client.Patch(ctx, observed, patch); err != nil && !apierrors.IsConflict(err) && !apierrors.IsNotFound(err) {
		log.Printf("controlplane: acknowledge autoscaling facts for %s: %v", appID, err)
	}
}

func appendAutoscalingFacts(facts []ServiceEventFact, appID string, transition *appv1alpha1.AutoscalingStatus) []ServiceEventFact {
	if transition == nil || transition.TransitionID == "" {
		return facts
	}
	startedAt, err := time.Parse(time.RFC3339Nano, transition.StartedAt)
	if err != nil {
		return facts
	}
	from, to := transition.FromReplicas, transition.ToReplicas
	facts = append(facts, ServiceEventFact{
		SourceKey:     fmt.Sprintf("autoscaling:%s:%s:started", appID, transition.TransitionID),
		AppID:         appID,
		Type:          EventFactAutoscalingStarted,
		At:            startedAt,
		FromCount:     &from,
		ToCount:       &to,
		CurrentCPU:    transition.CurrentCPU,
		TargetCPU:     transition.TargetCPU,
		CurrentMemory: transition.CurrentMemory,
		TargetMemory:  transition.TargetMemory,
	})
	if transition.State == appv1alpha1.AutoscalingTransitionEnded {
		if finishedAt, parseErr := time.Parse(time.RFC3339Nano, transition.FinishedAt); parseErr == nil {
			facts = append(facts, ServiceEventFact{
				SourceKey:     fmt.Sprintf("autoscaling:%s:%s:ended", appID, transition.TransitionID),
				AppID:         appID,
				Type:          EventFactAutoscalingEnded,
				At:            finishedAt,
				FromCount:     &from,
				ToCount:       &to,
				CurrentCPU:    transition.CurrentCPU,
				TargetCPU:     transition.TargetCPU,
				CurrentMemory: transition.CurrentMemory,
				TargetMemory:  transition.TargetMemory,
			})
		}
	}
	return facts
}

func (r *Reconciler) recordPlatformRedeployFacts(ctx context.Context, appID string, transition *appv1alpha1.PlatformRedeployStatus) {
	if transition == nil || transition.TransitionID == "" {
		return
	}
	startedAt, err := time.Parse(time.RFC3339Nano, transition.StartedAt)
	if err != nil {
		return
	}
	trigger := transition.Trigger
	if trigger != EventReasonNodeReplacement && trigger != EventReasonNodeConsolidation {
		trigger = EventReasonNodeReplacement
	}
	facts := []ServiceEventFact{{
		SourceKey:  fmt.Sprintf("zdr:%s:%s:started", appID, transition.TransitionID),
		AppID:      appID,
		Type:       EventFactZeroDowntimeRedeployStarted,
		At:         startedAt,
		ReasonCode: trigger,
	}}
	if transition.State == appv1alpha1.PlatformRedeployStateEnded {
		if finishedAt, parseErr := time.Parse(time.RFC3339Nano, transition.FinishedAt); parseErr == nil {
			facts = append(facts, ServiceEventFact{
				SourceKey: fmt.Sprintf("zdr:%s:%s:ended", appID, transition.TransitionID),
				AppID:     appID,
				Type:      EventFactZeroDowntimeRedeployEnded,
				At:        finishedAt,
			})
		}
	}
	for _, fact := range facts {
		if _, err := r.Store.InsertServiceEventFact(ctx, fact); err != nil {
			log.Printf("controlplane: record platform redeploy fact %s: %v", fact.SourceKey, err)
		}
	}
}

// preDeployStatusFor is the current release generation's pre-deploy step
// status — a status left over from a superseded release must not be projected
// onto the open deploy. Empty means no pre-deploy step applies to this rollout.
func preDeployStatusFor(app *appv1alpha1.App) string {
	return preDeployStatusAt(app, appReleaseGeneration(app))
}

// awaitingPreDeploy reports an open row, not yet rolling out, whose release has
// a pre-deploy step that has not passed: the operator runs that step (status
// .preDeploy, read by preDeployStatusFor) before it rolls the release, so the
// row's next phase is pre_deploy_in_progress, never update_in_progress
// (w4/670). The step is the release's preDeployCommand alone: an owed
// initialDeployHook runs after the release is live and holds no deploy open
// (w33/m435).
func awaitingPreDeploy(open Deploy, app *appv1alpha1.App) bool {
	switch open.Status {
	case DeployCreated, DeployQueued, DeployBuildInProgress, DeployPreDeployInProgress:
	default:
		return false
	}
	return strings.TrimSpace(app.PreDeployStepCommand()) != "" && open.Generation == appReleaseGeneration(app) &&
		preDeployStatusFor(app) != PreDeploySucceeded
}

// preDeployStatusAt maps the App CR's pre-deploy step status (status.preDeploy,
// set by the operator) to the deploy row's lowercase pre_deploy_status
// vocabulary when it records generation's step, else "".
func preDeployStatusAt(app *appv1alpha1.App, generation int64) string {
	pd := app.Status.PreDeploy
	if pd == nil || pd.Generation != generation {
		return ""
	}
	return PreDeployRowStatus(pd.Status)
}

// PreDeployRowStatus spells a pre-deploy plane status as the operator records
// it (status.preDeploy, status.initialDeployHook) in the deploy record's
// lowercase vocabulary; "" for a status it does not know.
func PreDeployRowStatus(status string) string {
	switch status {
	case appv1alpha1.PreDeployRunning:
		return PreDeployRunning
	case appv1alpha1.PreDeploySucceeded:
		return PreDeploySucceeded
	case appv1alpha1.PreDeployFailed:
		return PreDeployFailed
	default:
		return ""
	}
}

// CRName is the projected CR's name, "<tenant-id>-<app>". Both parts are
// API-validated DNS labels of ≤30 chars, so the result always fits the
// 63-char object-name limit. Delegates to core.CRName — the apps feature's
// create path (w4/m19) computes the identical name for the same row, so
// whichever side (bex-api's direct Create or this reconciler's own
// fallback-create) gets there first, the other recognizes the CR by its
// LabelAppID rather than re-creating it under a different name.
func CRName(tenant, app string) string { return core.CRName(tenant, app) }

// ManagedAppID returns the control-plane app id a projected App CR's labels
// carry, or "" when the labels don't prove bex-controlplane ownership (a
// hand-applied CR with no Postgres source row to key a fact/row on). One helper
// so every feature that reads the app id off a CR does it the same way.
func ManagedAppID(labels map[string]string) string {
	if labels[LabelManagedBy] != ManagedByValue {
		return ""
	}
	return labels[LabelAppID]
}

// stampLabels ensures cur carries the projection's labels (managed-by, app-id,
// tenant-id, public name), its GitHub repository id annotation and an update
// time, returning whether any changed. Called on both
// Create and Update so a LabelTenant value change (name → id) converges on the
// next resync — and, for any App still on its pre-w4/m19 bare object name,
// this is what backfills LabelServiceName without ever renaming the object
// (core.GetApp's cross-workspace fallback needs the label to find it).
func stampLabels(cur *appv1alpha1.App, d DesiredApp, identity string, managedOIDC bool) bool {
	if cur.Labels == nil {
		cur.Labels = map[string]string{}
	}
	changed := false
	set := func(k, v string) {
		if cur.Labels[k] != v {
			cur.Labels[k] = v
			changed = true
		}
	}
	set(LabelManagedBy, ManagedByValue)
	set(ControlPlaneLabel, identity)
	set(LabelAppID, d.ID)
	set(LabelTenant, d.TenantID)       // the tenant id (tea-<id>), what List/Get filter on
	set(LabelWorkspace, d.TenantID)    // workspace identity for NetworkPolicy selectors (t002)
	set(core.LabelServiceName, d.Name) // the public name — see core.GetApp's cross-workspace fallback
	setOptional := func(k, v string) {
		if v == "" {
			if _, ok := cur.Labels[k]; ok {
				delete(cur.Labels, k)
				changed = true
			}
			return
		}
		set(k, v)
	}
	setOptional(core.LabelProject, d.ProjectID)
	setOptional(core.LabelEnvironment, d.EnvironmentID)
	// The workspace's Overlapping Deploy Policy (w4/653): only Override is
	// labeled; the operator holds a release in flight for every other App.
	override := ""
	if d.OverlappingDeployPolicy == OverlapOverride {
		override = appv1alpha1.OverlappingDeployPolicyOverride
	}
	setOptional(appv1alpha1.LabelOverlappingDeployPolicy, override)
	// The builds the workspace plan keeps for rollback (w7/m429,
	// core.KeptBuilds). The operator's registry retention follows it; an
	// unknown plan leaves the label off and the registry on its default.
	kept := ""
	if n, ok := core.KeptBuilds(d.TenantPlan); ok {
		kept = strconv.Itoa(n)
	}
	setOptional(appv1alpha1.LabelKeptBuilds, kept)
	oidcLabel := ""
	if d.Type != TypeBuildSource {
		oidcLabel = ManagedOIDCLabel(managedOIDC, d.TenantPlan)
	}
	setOptional(appv1alpha1.LabelManagedOIDC, oidcLabel)
	// The repository's GitHub id the push webhook matches by (w10/m490). An
	// annotation, so stamping it bumps no generation.
	if core.SetGitHubRepoID(cur, d.GitHubRepoID) {
		changed = true
	}
	// An App created from its row (a rebuilt cluster) has lost the update time
	// bex-api stamped on the old one, so it takes the row's. One that has a
	// time keeps it: bex-api moves it on every write (w34-routine/584).
	if cur.Annotations[resourcemeta.UpdatedAtAnnotation] == "" && !d.ChangedAt.IsZero() {
		resourcemeta.Touch(cur, d.ChangedAt)
		changed = true
	}
	return changed
}

// ManagedOIDCLabel is appv1alpha1.LabelManagedOIDC's value for an App of a
// workspace on plan (docs/ADR116-managed-oidc.md D9): enabled when this
// bex-api runs an issuer and the plan includes Managed OIDC, else "" (no
// label). The operator reads it once per release, so a plan change reaches a
// service at its next deploy. An unknown plan gets none.
func ManagedOIDCLabel(issuer bool, plan string) string {
	if !issuer || !core.PlanIncludes(plan, core.FeatureManagedOIDC) {
		return ""
	}
	return appv1alpha1.ManagedOIDCEnabled
}

// projectApp builds the App CR for a desired row. When r.CloneSecrets is set
// and the row has a Repo, it mints the clone Secret so the first build from a
// private repo authenticates without a separate API trigger. Minting errors are
// soft (logged, CR still created) so a GitHub outage never blocks projection.
// createApp creates the CR of a row that has none, and returns it. A web
// service or static site is born with its workspace's inbound-IP layer
// (w9/m388). When the pass could not read the rules it creates none, rather
// than an App outside them.
func (r *Reconciler) createApp(ctx context.Context, d DesiredApp, rules *workspaceRules) (*appv1alpha1.App, error) {
	app := r.projectApp(ctx, d)
	if app.Spec.PubliclyRoutable() {
		if rules.err != nil {
			return nil, errors.New("its workspace's inbound IP rules are unknown")
		}
		core.StampWorkspaceIPLayer(app, rules.layers[d.TenantID])
	}
	return app, r.Client.Create(ctx, app)
}

func (r *Reconciler) projectApp(ctx context.Context, d DesiredApp) *appv1alpha1.App {
	ns := namespaceFor(d)
	a := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name:      d.AppObjectName(),
			Namespace: ns,
		},
		Spec: projectSpec(d),
	}
	stampLabels(a, d, r.identity(), r.ManagedOIDC)
	// Born with its environment's rules, so a member created again never
	// rejoins without enforcement (w4/m28).
	d.EnvironmentRules.Stamp(a, d.EnvironmentID)
	// The row holds no region, so the CR records the one it would read back.
	resourcemeta.StampRegion(a, resourcemeta.LegacyRegion)
	if r.CloneSecrets != nil && d.Repo != "" {
		if secretName, err := r.CloneSecrets.EnsureCloneSecret(ctx, ns, a.Name, d.TenantID, d.Repo, d.GitHubRepoID); err != nil {
			log.Printf("controlplane: clone secret for %s: %v (proceeding without)", a.Name, err)
		} else {
			a.Spec.CloneSecret = secretName
		}
	}
	return a
}

// projectSpec maps a row to the App.spec fields the control plane owns.
//
// Expose is derived from the row's service type, never assumed (w6/m46 t001).
// It used to be a bare `Expose: true` — correct for the web services the
// projector was written for, and wrong for every other type, because the apps
// row carried no type at all. On each resync applyOwnedSpec re-stamped that
// true onto the App CR, overwriting the type-aware false bex-api's create path
// had computed (apps.specFromCreate), which published private services at their
// platform subdomain. The type column (migration 0095) is what lets the
// projector answer this question instead of guessing it.
func projectSpec(d DesiredApp) appv1alpha1.AppSpec {
	s := appv1alpha1.AppSpec{
		Type:                 d.Type,
		ContainerPolicy:      d.ContainerPolicy,
		PortMode:             d.PortMode,
		Repo:                 d.Repo,
		Image:                d.Image,
		RegistryCredentialID: copyStringPtr(d.RegistryCredentialID),
		Branch:               d.Branch,
		Replicas:             d.Replicas,
		Port:                 d.Port,
		Tier:                 d.Tier,
		IdleTTLSeconds:       d.IdleTTLSeconds,
		Suspended:            d.Suspended,
		Subdomain:            d.Slug,
	}
	// Serve the app at the platform hostname (<slug>.<BEX_BASE_DOMAIN>) before
	// any custom domain exists — but only for a type that is served publicly at
	// all. The same contract helper apps.specFromCreate uses, so the create path
	// and the projector cannot disagree about a service's exposure.
	s.Expose = s.PubliclyRoutable()
	s.BuildSource = projectBuildSource(d)
	s.Disk = projectDisk(d.Disk)
	s.Host = d.PrimaryHost
	s.Hosts = slices.Clone(d.Hosts)
	s.HostRedirects = maps.Clone(d.HostRedirects)
	if d.RegistryCredentialID != nil && *d.RegistryCredentialID != "" {
		// Explicit credentials materialize to a deterministic Secret name, one
		// per credential (w8/m529). Keep this in the desired spec (not only
		// projectApp) so every later resync preserves the reference instead of
		// treating it as stale owned state.
		s.ExternalRegistryPullSecret = appv1alpha1.ExternalRegistryPullSecretName(d.AppObjectName(), *d.RegistryCredentialID)
	}
	return s
}

// applyOwnedSpec copies the control-plane-owned fields of want onto dst and
// reports whether anything changed. Fields it doesn't own (Builder,
// HealthCheckPath, AutoDeploy, RestartedAt, Disk.RestoreSnapshot, …) are left untouched so
// bex-api's lifecycle verbs and server-side defaulting survive a resync.
//
// Expose and Type are deliberately NOT in the owned set (w6/m46 t001), even
// though projectSpec computes both for the CREATE path. Both are settled once,
// at create, by bex-api; no row column and no lifecycle verb ever changes
// either afterwards, so there is nothing here for a resync to converge — only
// a live CR to get wrong. Two things follow. A pre-0095 row, whose type is
// still empty, can never downgrade a running web service's exposure while it
// waits for its backfill. And a resync of an unchanged app writes nothing,
// which matters beyond exposure: every Update bumps metadata.generation, and a
// bump between a deploy row opening and the operator first stamping
// status.releaseGeneration reads as a supersede, closing that deploy canceled
// (w6/m46 t004 — the same overwrite caused both bugs).
// projectBuildSource is a linked service's spec.buildSource: its carrier's CR
// (named by the carrier's bds- id, ADR097) and the build it deploys.
func projectBuildSource(d DesiredApp) *appv1alpha1.BuildSourceLink {
	if d.BuildSourceID == "" {
		return nil
	}
	return &appv1alpha1.BuildSourceLink{Name: CRName(d.TenantID, d.BuildSourceID), Image: d.BuildSourceImage}
}

func applyOwnedSpec(dst *appv1alpha1.AppSpec, want appv1alpha1.AppSpec) bool {
	changed := false
	set := func(cur *string, want string) {
		if *cur != want {
			*cur = want
			changed = true
		}
	}
	set(&dst.ContainerPolicy, want.ContainerPolicy)
	set(&dst.PortMode, want.PortMode)
	set(&dst.Repo, want.Repo)
	set(&dst.Image, want.Image)
	if !equalStringPtrs(dst.RegistryCredentialID, want.RegistryCredentialID) {
		dst.RegistryCredentialID = copyStringPtr(want.RegistryCredentialID)
		changed = true
	}
	// A non-nil binding is explicit, so the projector owns the corresponding
	// deterministic Secret reference (including explicit-empty => clear). nil
	// selected none, and a reference it still carries is API-managed.
	if want.RegistryCredentialID != nil && dst.ExternalRegistryPullSecret != want.ExternalRegistryPullSecret {
		dst.ExternalRegistryPullSecret = want.ExternalRegistryPullSecret
		changed = true
	}
	// A service with no repository has no branch: its row holds "", and its App
	// the CRD's default or its last repository's. Copying the row's would read
	// as a change on every pass, and as a source saved ahead of its App
	// (holdCopiedSource, w34-routine/591).
	if want.Repo != "" {
		set(&dst.Branch, want.Branch)
	}
	if !equalPtr(dst.BuildSource, want.BuildSource) {
		dst.BuildSource, changed = want.BuildSource.DeepCopy(), true
	}
	set(&dst.Tier, want.Tier)
	set(&dst.Host, want.Host)
	set(&dst.Subdomain, want.Subdomain)
	if dst.Replicas != want.Replicas {
		dst.Replicas, changed = want.Replicas, true
	}
	if dst.Port != want.Port {
		dst.Port, changed = want.Port, true
	}
	if dst.IdleTTLSeconds != want.IdleTTLSeconds {
		dst.IdleTTLSeconds, changed = want.IdleTTLSeconds, true
	}
	if dst.Suspended != want.Suspended {
		dst.Suspended, changed = want.Suspended, true
	}
	if !slices.Equal(dst.Hosts, want.Hosts) {
		dst.Hosts, changed = slices.Clone(want.Hosts), true
	}
	if !maps.Equal(dst.HostRedirects, want.HostRedirects) {
		dst.HostRedirects, changed = maps.Clone(want.HostRedirects), true
	}
	// The disk is projector-owned in both directions: attaching one has to
	// reach an existing CR, and detaching one has to clear it, or the operator
	// would keep a volume the control plane no longer knows about.
	//
	// Its restoreSnapshot is not: it is a lifecycle verb (RestoreDiskSnapshot)
	// with no row column, like RestartedAt. Erasing it on resync told the
	// operator no restore was pending two seconds into one, so it scaled the
	// service back up over the volume the restore Job was rewriting, and the
	// failed restore was then reported as a healthy disk (w6/089).
	wantDisk := want.Disk.DeepCopy()
	if wantDisk != nil && dst.Disk != nil {
		wantDisk.RestoreSnapshot = dst.Disk.RestoreSnapshot
	}
	if !equalPtr(dst.Disk, wantDisk) {
		dst.Disk, changed = wantDisk, true
	}
	return changed
}

// holdCopiedSource holds a source applyOwnedSpec copied from the row onto a for
// a's next deploy; before is a's spec before the copy. A source save marks the
// App, writes the row and then the App (apps.SetSourceAndRegistryCredential),
// so a row whose source is ahead of its App is a save whose App write has not
// landed, and only a deploy may run it. Its marker holds the copy, unless a
// deploy requested since has taken the generation the marker names: the
// operator would then run the copied source for that deploy, or start another
// release on it once the deploy settled (w36/018).
//
// A deploy verb also writes the row ahead of the App: it clears a rollback's
// image and selects a linked service's build. Those are the deploy's own, and
// the App write that follows releases them.
func holdCopiedSource(a *appv1alpha1.App, before appv1alpha1.AppSpec) error {
	tenant := a.Labels[LabelTenant]
	saved := a.Spec.Repo != before.Repo || a.Spec.Branch != before.Branch ||
		(a.Spec.Image != before.Image && a.Spec.Image != "") ||
		core.BuildSourceIDOfLink(tenant, a.Spec.BuildSource) != core.BuildSourceIDOfLink(tenant, before.BuildSource) ||
		!equalStringPtrs(a.Spec.RegistryCredentialID, before.RegistryCredentialID)
	pending, _ := appv1alpha1.GenerationAnnotation(a, appv1alpha1.AnnotationPendingSourceGeneration)
	released, _ := appv1alpha1.GenerationAnnotation(a, appv1alpha1.AnnotationReleaseGeneration)
	if !saved || pending > released {
		return nil
	}
	return core.HoldForNextDeploy(a, before)
}

func projectDisk(d *Disk) *appv1alpha1.DiskSpec {
	if d == nil {
		return nil
	}
	return &appv1alpha1.DiskSpec{Name: d.Name, MountPath: d.MountPath, SizeGB: d.SizeGB}
}

// equalPtr reports whether two optional comparable values are equal.
func equalPtr[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func copyStringPtr(value *string) *string {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

func equalStringPtrs(left, right *string) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}
