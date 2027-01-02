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
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Per-tenant namespace isolation (ADR043). A workspace maps unconditionally to
// a hosting namespace `<ws>` and a `<ws>-sandbox` namespace (pillar 5, m32).
// The NamespaceReconciler is the lifecycle mechanism: it is level-triggered
// exactly like the App Reconciler — a full resync plus a Kick after workspace
// writes — so the set of tenant namespaces is a rebuildable projection of the
// `tenants` table, never imperative drift. Every namespace gets its identity
// labels, a plan-scaled ResourceQuota/LimitRange, and a default-deny
// NetworkPolicy; App workloads land in `<ws>`, per-`<ws>` RBAC binds there,
// and same-workspace/platform NetworkPolicy allows apply on top. The
// transitional BEX_TENANT_NAMESPACES/BEX_TENANT_SANDBOX_NAMESPACES rollout
// gates that used to make this opt-in were retired in w3/m34 once the fleet
// was fully migrated.
const (
	// RegimeLabel distinguishes a workspace's hosting namespace from its sandbox
	// namespace (ADR043 D2 — both untrusted, opposite default network postures).
	// RegimeLabel also rides OpenSandbox create metadata, selecting the resulting
	// BatchSandbox and Pod for sandbox-only network policy. All three alias the
	// canonical keys in lego/types (v1alpha1), which the operator also reads.
	RegimeLabel   = appv1alpha1.LabelRegime
	RegimeHosting = appv1alpha1.RegimeHosting
	RegimeSandbox = appv1alpha1.RegimeSandbox

	// sandboxSuffix names the sandbox regime namespace for a workspace.
	sandboxSuffix = "-sandbox"

	defaultNamespaceResync = 60 * time.Second

	// The Pod Security levels a tenant namespace enforces (SandboxPodSecurity).
	PodSecurityBaseline   = "baseline"
	PodSecurityPrivileged = "privileged"

	// AppsQuotaCountKey is the per-namespace ResourceQuota count key that
	// enforces the per-workspace service cap (ADR043 D3), replacing the
	// retired BEX_MAX_SERVICES app-code check. Exported so the create path
	// (internal/apps) can map a quota-exceeded admission error back onto the
	// Render-shaped cap message (core.QuotaCapError).
	AppsQuotaCountKey = "count/apps.app.bex.co"
	// DatabasesQuotaCountKey / KeyValuesQuotaCountKey are the datastore siblings.
	// Live only since ADR043 D8 put the CRs in the namespace being charged
	// (w7/m77); before that these dimensions existed but counted nothing. The
	// postgres/keyvalue services map a rejection on these keys back to the same
	// Render-shaped message the service cap uses.
	DatabasesQuotaCountKey = "count/databases.app.bex.co"
	KeyValuesQuotaCountKey = "count/keyvalues.app.bex.co"
)

// WorkspaceNamespace is the hosting namespace name for a workspace id. The
// workspace id (tea-<xid>) is already a DNS-safe label ≤63 chars (ADR020), so
// it is used verbatim as the namespace name — the k8s object IS the tenant.
// core.AppInOwnWorkspaceNamespace assumes this identity mapping (core cannot
// import store); a non-identity mapping here must change that predicate too.
func WorkspaceNamespace(workspaceID string) string { return workspaceID }

// SandboxNamespace is the sandbox-regime namespace name for a workspace id.
func SandboxNamespace(workspaceID string) string { return workspaceID + sandboxSuffix }

// NamespaceReconciler ensures every workspace has its per-tenant namespace(s)
// with base isolation objects, and prunes namespaces for deleted workspaces.
type NamespaceReconciler struct {
	Client client.Client
	Store  Store
	Resync time.Duration
	// Identity names this control-plane instance (BEX_CP_IDENTITY). It is
	// stamped on every namespace this reconciler provisions and is the scope
	// pruneOrphans deletes within. Empty is read as DefaultControlPlaneIdentity.
	Identity string
	// Prune guards pruneOrphans: it deletes only namespaces whose workspace's
	// deletion the database recorded, holds a bulk delete, and pauses on
	// BEX_CP_PRUNE_PAUSED (w10/m778).
	Prune PruneGuard
	// SandboxPodSecurity is the Pod Security level every `<ws>-sandbox`
	// namespace enforces (BEX_SANDBOX_POD_SECURITY): PodSecurityBaseline, also
	// for "", or PodSecurityPrivileged. Under privileged, the bex-sandbox-pods
	// admission policy is the namespace's floor: it re-asserts baseline and
	// admits Docker's SYS_ADMIN and NET_ADMIN only on the Docker sandbox
	// RuntimeClass (w9/m1116, ADR104 D6). Hosting namespaces always enforce
	// baseline.
	SandboxPodSecurity string

	kick chan struct{}
	// isolationTurns orders this process's calls of EnsureEnvironmentIsolation
	// for one workspace.
	isolationTurns core.Turns
}

// NewNamespaceReconciler builds a reconciler with the default resync period.
// Identity is left zero, which identity() reads as the default.
func NewNamespaceReconciler(cl client.Client, store Store) *NamespaceReconciler {
	return &NamespaceReconciler{
		Client: cl,
		Store:  store,
		Resync: defaultNamespaceResync,
		kick:   make(chan struct{}, 1),
	}
}

// identity is the control-plane identity this reconciler stamps and prunes under.
func (r *NamespaceReconciler) identity() string { return controlPlaneIdentity(r.Identity) }

// Kick schedules an immediate reconcile (non-blocking, coalescing) — called
// after a workspace create/delete so provisioning is not a full resync away.
func (r *NamespaceReconciler) Kick() {
	select {
	case r.kick <- struct{}{}:
	default:
	}
}

// Run reconciles until ctx is done.
func (r *NamespaceReconciler) Run(ctx context.Context) {
	core.PollWake(ctx, "controlplane: namespace reconcile", r.Resync, r.kick, r.ReconcileOnce)
}

// ReconcileOnce ensures a namespace (and its base isolation objects) for every
// workspace, then deletes managed namespaces whose workspace no longer exists.
// Per-workspace failures are collected, not fatal — one bad workspace can't
// block the rest, mirroring the App Reconciler's error discipline.
//
// The pass reads the cluster once, with one label-selected LIST per managed
// kind, and writes only what that read shows missing or different (w22/m1129).
// Creating every object and reading it back on AlreadyExists had made both
// replicas' passes most of the API servers' and etcd's requests.
func (r *NamespaceReconciler) ReconcileOnce(ctx context.Context) error {
	tenants, err := r.Store.ListTenants(ctx)
	if err != nil {
		return fmt.Errorf("list workspaces: %w", err)
	}
	// Read after the workspaces, as pruneOrphans requires.
	snap := newManagedSnapshot()
	if err := r.readManaged(ctx, snap, slices.Concat([]client.ObjectList{&corev1.NamespaceList{}}, namespacedLists())); err != nil {
		return err
	}
	desired := make(map[string]bool, len(tenants)*2)
	var errs []error
	for _, t := range tenants {
		desired[WorkspaceNamespace(t.ID)] = true
		desired[SandboxNamespace(t.ID)] = true
		if err := r.ensureNamespace(ctx, snap, t, RegimeHosting); err != nil {
			errs = append(errs, fmt.Errorf("workspace %s hosting namespace: %w", t.ID, err))
		}
		if err := r.ensureNamespace(ctx, snap, t, RegimeSandbox); err != nil {
			errs = append(errs, fmt.Errorf("workspace %s sandbox namespace: %w", t.ID, err))
		}
	}
	if err := r.pruneOrphans(ctx, snap, desired); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// EnsureWorkspace synchronously converges one workspace's hosting and sandbox
// namespaces — the on-demand twin of the level-triggered ReconcileOnce. The
// create path calls it when a freshly minted workspace's tea-* namespace does
// not exist yet: nothing kicks this reconciler on workspace mint, so without
// it a first create within one resync period of onboarding fails with a
// namespace NotFound (w2/026). Failures here are NOT collected per-object the
// way ReconcileOnce collects per-workspace — the caller is a request waiting
// on this one workspace, so the first error returns immediately, except a
// conflict with another writer, after which it starts over. It reads only the
// workspace's own two namespaces.
func (r *NamespaceReconciler) EnsureWorkspace(ctx context.Context, workspaceID string) error {
	return startOverOnConflict(ctx, func() error { return r.convergeWorkspace(ctx, workspaceID) })
}

// startOverOnConflict runs converge until no other writer changes what it read
// before it writes. Each try reads everything again, the database's settings
// too: writing the same policy again would undo what the other writer had
// added to it (w34-routine/633). A converge that keeps losing ends when
// core.Contention does, with its last conflict.
func startOverOnConflict(ctx context.Context, converge func() error) error {
	var tries core.Contention
	for {
		err := converge()
		if !lostToAnotherWriter(err) {
			return err
		}
		if err := tries.Wait(ctx, err); err != nil {
			return err
		}
	}
}

// lostToAnotherWriter reports whether apply failed because another writer
// updated or created the object after the converge read the cluster.
func lostToAnotherWriter(err error) bool {
	return apierrors.IsConflict(err) || apierrors.IsAlreadyExists(err)
}

// convergeWorkspace is one try of EnsureWorkspace.
func (r *NamespaceReconciler) convergeWorkspace(ctx context.Context, workspaceID string) error {
	t, err := r.Store.GetTenant(ctx, workspaceID)
	if err != nil {
		return fmt.Errorf("get workspace %s: %w", workspaceID, err)
	}
	snap := newManagedSnapshot()
	for _, regime := range []string{RegimeHosting, RegimeSandbox} {
		err := r.readNamespace(ctx, snap, namespaceName(t.ID, regime))
		if err == nil {
			err = r.ensureNamespace(ctx, snap, t, regime)
		}
		if err != nil {
			return fmt.Errorf("workspace %s %s namespace: %w", workspaceID, regime, err)
		}
	}
	return nil
}

// roomForBuildSources widens the App count quota by the workspace's build
// source carriers (w2/m254): a carrier is an App object but not a service, so
// the API server keeps capping services at exactly the plan's ceiling. The
// count comes from the carrier rows, which a carrier create inserts (and then
// re-converges this) before its App is written.
func (r *NamespaceReconciler) roomForBuildSources(ctx context.Context, workspaceID string, quotas []*corev1.ResourceQuota) error {
	counter, ok := r.Store.(interface {
		CountBuildSourcesForTenant(context.Context, string) (int, error)
	})
	if !ok {
		return nil
	}
	carriers, err := counter.CountBuildSourcesForTenant(ctx, workspaceID)
	if err != nil {
		return fmt.Errorf("count build sources: %w", err)
	}
	for _, quota := range quotas {
		if apps, ok := quota.Spec.Hard[AppsQuotaCountKey]; ok {
			apps.Add(*resource.NewQuantity(int64(carriers), resource.DecimalSI))
			quota.Spec.Hard[AppsQuotaCountKey] = apps
		}
	}
	return nil
}

// namespaceName returns the namespace name for a workspace under a regime.
func namespaceName(workspaceID, regime string) string {
	if regime == RegimeSandbox {
		return SandboxNamespace(workspaceID)
	}
	return WorkspaceNamespace(workspaceID)
}

// ensureNamespace creates or converges one workspace namespace and its base
// isolation objects (ResourceQuota, LimitRange, default-deny NetworkPolicy)
// from snap. A namespace it may not converge (another control plane's, or one
// bex does not manage) stops it before any object inside is written or pruned.
func (r *NamespaceReconciler) ensureNamespace(ctx context.Context, snap *managedSnapshot, t Tenant, regime string) error {
	name := namespaceName(t.ID, regime)
	if err := r.apply(ctx, snap, r.workspaceNamespaceObject(name, t, regime)); err != nil {
		return fmt.Errorf("namespace: %w", err)
	}
	quotas := r.baseResourceQuotas(name, t, regime)
	if regime == RegimeHosting {
		if err := r.roomForBuildSources(ctx, t.ID, quotas); err != nil {
			return err
		}
	}
	for _, quota := range quotas {
		if err := r.apply(ctx, snap, quota); err != nil {
			return fmt.Errorf("resourcequota %s: %w", quota.Name, err)
		}
	}
	if err := r.apply(ctx, snap, limitRangeFor(name, regime)); err != nil {
		return fmt.Errorf("limitrange: %w", err)
	}
	if err := r.apply(ctx, snap, defaultDenyNetworkPolicy(name)); err != nil {
		return fmt.Errorf("networkpolicy: %w", err)
	}
	var isolated []string
	if regime == RegimeHosting {
		var err error
		if isolated, err = r.isolatedEnvironments(ctx, t.ID); err != nil {
			return err
		}
	}
	allows := allowNetworkPolicies(name, regime, isolated)
	standby := standbyPath(name, regime, isolated)
	boundaries := environmentIsolationPolicies(name, isolated)
	desiredPolicies := map[string]bool{defaultDenyNetworkPolicyName: true}
	for _, np := range slices.Concat(standby, allows, boundaries) {
		desiredPolicies[np.Name] = true
	}
	// Reconciliation must remove policies that belonged to an older regime
	// shape. In particular, merely ceasing to generate allow-same-namespace and
	// allow-dns-egress would leave those broad allows active forever in existing
	// sandbox namespaces. Prune before adding allows so a partial reconcile fails
	// closed behind default-deny. Environment boundaries are pruned last: each
	// admits only its own environment's pods to each other. So are the
	// per-region allows w4/m712 wrote (isRegionAllow): until
	// allow-same-namespace widens to every region's pods (w10/m1020) they are
	// those pods' only private network, so applyIsolationOrdered deletes them
	// after it.
	if err := r.pruneManagedNetworkPolicies(ctx, snap, name, func(np *networkingv1.NetworkPolicy) bool {
		return !isBoundary(np) && !desiredPolicies[np.Name] && !isRegionAllow(np)
	}); err != nil {
		return fmt.Errorf("networkpolicy prune: %w", err)
	}
	if err := r.applyIsolationOrdered(ctx, snap, name, standby, boundaries, allows); err != nil {
		return err
	}
	if err := r.pruneManagedNetworkPolicies(ctx, snap, name, func(np *networkingv1.NetworkPolicy) bool {
		return !isBoundary(np) && !desiredPolicies[np.Name]
	}); err != nil {
		return fmt.Errorf("networkpolicy prune: %w", err)
	}
	desiredBindings := tenantRoleBindings(name, regime)
	if err := r.pruneManagedRoleBindings(ctx, snap, name, desiredBindings); err != nil {
		return fmt.Errorf("rolebinding prune: %w", err)
	}
	for _, rb := range desiredBindings {
		if err := r.apply(ctx, snap, rb); err != nil {
			return fmt.Errorf("rolebinding %s: %w", rb.Name, err)
		}
	}
	return nil
}

// EnsureEnvironmentIsolation synchronously converges only the policies an
// environment's network isolation consists of — allow-same-namespace
// (sameNamespaceNetworkPolicy) and the isolate-<env> boundaries in the
// workspace's hosting namespace, and the HA standbys' own path (standbyPath),
// which has the same scopes and which they must not get ahead of. An isolation
// toggle (and an isolated environment's create or delete) changes nothing
// else, so it no longer pays for EnsureWorkspace's quotas, LimitRange, other
// allows and RoleBindings inside the request (w4/648); the periodic resync
// still converges the rest. A workspace whose namespace does not exist yet
// gets the full EnsureWorkspace instead, which provisions the same policies.
//
// All of a workspace's environments share allow-same-namespace, so the calls
// for one workspace take turns, across replicas too, and each applies the
// settings it finds in its turn: what is saved when it is called is enforced
// when it returns (w34-routine/633). It takes one of PGStore's innermost request
// locks, so the caller must hold none. The resync takes no turn: once a toggle
// has written first, the resync's write is refused, and the next one reads
// again.
func (r *NamespaceReconciler) EnsureEnvironmentIsolation(ctx context.Context, workspaceID string) error {
	outlasted := fmt.Errorf("%w: the change was saved, but the workspace's network isolation does not follow it yet, because other changes to it were being applied at the same time; it will within about a minute", core.ErrConflict)
	err := r.isolationTurns.Take(ctx, workspaceID, time.Now().Add(IsolationTurnWait), ErrIsolationLocked, outlasted, func() error {
		return r.withIsolationLock(ctx, workspaceID, func(ctx context.Context) error {
			return startOverOnConflict(ctx, func() error { return r.convergeIsolation(ctx, workspaceID) })
		})
	})
	if lostToAnotherWriter(err) {
		return outlasted
	}
	return err
}

// IsolationTurnWait is how long EnsureEnvironmentIsolation waits for the
// workspace's other calls of it. 20 at once are done in about four seconds when
// each takes 200 ms.
const IsolationTurnWait = 10 * time.Second

type isolationLocker interface {
	WithIsolationLock(context.Context, string, func(context.Context) error) error
}

// The production store must lock, or two replicas would apply a workspace's
// isolation at once.
var _ isolationLocker = (*PGStore)(nil)

// withIsolationLock runs fn under the workspace's isolation lock. A store
// without one (test fakes) has no other replica.
func (r *NamespaceReconciler) withIsolationLock(ctx context.Context, workspaceID string, fn func(context.Context) error) error {
	if locker, ok := r.Store.(isolationLocker); ok {
		return locker.WithIsolationLock(ctx, workspaceID, fn)
	}
	return fn(ctx)
}

// convergeIsolation is one try of EnsureEnvironmentIsolation. It reads the
// policies before the settings, as ensureNamespace does: a policy another writer
// replaced since is then refused with a conflict, never overwritten with the
// settings from before.
func (r *NamespaceReconciler) convergeIsolation(ctx context.Context, workspaceID string) error {
	name := WorkspaceNamespace(workspaceID)
	if err := r.Client.Get(ctx, client.ObjectKey{Name: name}, &corev1.Namespace{}); err != nil {
		if apierrors.IsNotFound(err) {
			return r.convergeWorkspace(ctx, workspaceID)
		}
		return fmt.Errorf("workspace %s hosting namespace: %w", workspaceID, err)
	}
	snap := newManagedSnapshot()
	if err := r.readManaged(ctx, snap, []client.ObjectList{&networkingv1.NetworkPolicyList{}}, client.InNamespace(name)); err != nil {
		return fmt.Errorf("workspace %s: %w", workspaceID, err)
	}
	isolated, err := r.isolatedEnvironments(ctx, workspaceID)
	if err != nil {
		return fmt.Errorf("workspace %s: %w", workspaceID, err)
	}
	allows := []*networkingv1.NetworkPolicy{sameNamespaceNetworkPolicy(name, isolated)}
	if err := r.applyIsolationOrdered(ctx, snap, name, standbyPath(name, RegimeHosting, isolated), environmentIsolationPolicies(name, isolated), allows); err != nil {
		return fmt.Errorf("workspace %s: %w", workspaceID, err)
	}
	return nil
}

// applyIsolationOrdered applies the HA standbys' own path, then the
// environment boundaries, then the allows, then prunes the boundaries no
// longer desired. Every private network leaves the standby out (w6/287), so
// its path to its primary lands before any of them does: an upgraded
// namespace's standby keeps replicating. An isolated environment's boundary
// lands before allow-same-namespace narrows to exclude it, and a lifted
// boundary goes only after allow-same-namespace widened to readmit its
// pods, so the environment's own pods keep a path to each other through
// either toggle (w4/m342). Its replication allow, a boundary too, comes
// before the shared one narrows (standbyPath) and goes after it widened, so
// its standbys keep replicating the same way. A per-region boundary w4/m712
// wrote (isolate-<env>-<region>) goes only after isolate-<env> admits its
// pods, and a per-region allow (isRegionAllow) only after
// allow-same-namespace admits every pair it did: it still excludes only the
// environments isolated when it was written, so on an isolation toggle it
// would keep admitting a newly isolated environment's pods of its region
// (w10/m1020).
func (r *NamespaceReconciler) applyIsolationOrdered(ctx context.Context, snap *managedSnapshot, namespace string, standby, boundaries, allows []*networkingv1.NetworkPolicy) error {
	desired := make(map[string]bool, len(standby)+len(boundaries))
	for _, np := range slices.Concat(standby, boundaries) {
		desired[np.Name] = true
	}
	for _, np := range slices.Concat(standby, boundaries, allows) {
		if err := r.apply(ctx, snap, np); err != nil {
			return fmt.Errorf("networkpolicy %s: %w", np.Name, err)
		}
	}
	if err := r.pruneManagedNetworkPolicies(ctx, snap, namespace, func(np *networkingv1.NetworkPolicy) bool {
		return isBoundary(np) && !desired[np.Name] || isRegionAllow(np)
	}); err != nil {
		return fmt.Errorf("networkpolicy prune: %w", err)
	}
	return nil
}

// pruneManagedRoleBindings removes obsolete control-plane projections without
// touching tenant-authored RoleBindings. Removing a binding from the desired
// regime must revoke it from already-provisioned namespaces on the next pass.
func (r *NamespaceReconciler) pruneManagedRoleBindings(ctx context.Context, snap *managedSnapshot, namespace string, desired []*rbacv1.RoleBinding) error {
	wanted := make(map[string]bool, len(desired))
	for _, binding := range desired {
		wanted[binding.Name] = true
	}
	var errs []error
	for _, binding := range managedIn[*rbacv1.RoleBinding](snap, namespace) {
		if !wanted[binding.Name] {
			errs = append(errs, r.deleteManaged(ctx, snap, binding))
		}
	}
	return errors.Join(errs...)
}

// pruneManagedNetworkPolicies deletes the obsolete projections of one tenant
// namespace: the bex-managed policies obsolete picks. The managed-by selector
// is the ownership boundary: a tenant's hand-written policy is never touched,
// whatever its name. It reads snap, so only the namespace it names, which the
// caller converged as this control plane's, is ever pruned.
func (r *NamespaceReconciler) pruneManagedNetworkPolicies(ctx context.Context, snap *managedSnapshot, namespace string, obsolete func(*networkingv1.NetworkPolicy) bool) error {
	var errs []error
	for _, policy := range managedIn[*networkingv1.NetworkPolicy](snap, namespace) {
		if !obsolete(policy) {
			continue
		}
		if err := r.deleteManaged(ctx, snap, policy); err != nil {
			errs = append(errs, fmt.Errorf("delete obsolete policy %s: %w", policy.Name, err))
		}
	}
	return errors.Join(errs...)
}

// deleteManaged deletes obj and drops it from snap, so a later prune in the
// same converge does not delete it again. Already gone is success.
func (r *NamespaceReconciler) deleteManaged(ctx context.Context, snap *managedSnapshot, obj client.Object) error {
	if err := r.Client.Delete(ctx, obj); err != nil && !apierrors.IsNotFound(err) {
		return err
	}
	snap.forget(obj)
	return nil
}

// managedSnapshot is one converge's read of the objects it manages: the
// bex-managed Namespaces, ResourceQuotas, LimitRanges, NetworkPolicies and
// RoleBindings, by namespace (Namespaces under ""). apply writes only what it
// shows missing or different, and every write updates it, so a prune later in
// the same converge sees the objects the converge created or deleted.
type managedSnapshot struct {
	byNamespace map[string]map[snapshotKey]client.Object
}

// snapshotKey names an object within its namespace, where two kinds may
// share a name.
type snapshotKey struct {
	kind reflect.Type
	name string
}

func newManagedSnapshot() *managedSnapshot {
	return &managedSnapshot{byNamespace: map[string]map[snapshotKey]client.Object{}}
}

func keyOf(obj client.Object) snapshotKey {
	return snapshotKey{kind: reflect.TypeOf(obj), name: obj.GetName()}
}

// get returns what the snapshot holds of obj's kind and name, or nil.
func (s *managedSnapshot) get(obj client.Object) client.Object {
	return s.byNamespace[obj.GetNamespace()][keyOf(obj)]
}

// put records obj as the cluster now holds it.
func (s *managedSnapshot) put(obj client.Object) {
	objs := s.byNamespace[obj.GetNamespace()]
	if objs == nil {
		objs = map[snapshotKey]client.Object{}
		s.byNamespace[obj.GetNamespace()] = objs
	}
	objs[keyOf(obj)] = obj
}

// forget records that obj is gone.
func (s *managedSnapshot) forget(obj client.Object) {
	delete(s.byNamespace[obj.GetNamespace()], keyOf(obj))
}

// managedIn returns the snapshot's objects of type T in namespace, by name.
func managedIn[T client.Object](s *managedSnapshot, namespace string) []T {
	var out []T
	for _, obj := range s.byNamespace[namespace] {
		if typed, ok := obj.(T); ok {
			out = append(out, typed)
		}
	}
	slices.SortFunc(out, func(a, b T) int { return strings.Compare(a.GetName(), b.GetName()) })
	return out
}

// namespacedLists are empty lists of every kind a namespace converge writes
// inside the namespace.
func namespacedLists() []client.ObjectList {
	return []client.ObjectList{
		&corev1.ResourceQuotaList{},
		&corev1.LimitRangeList{},
		&networkingv1.NetworkPolicyList{},
		&rbacv1.RoleBindingList{},
	}
}

// readManaged adds to snap every bex-managed object of lists' kinds, one LIST
// per kind: cluster-wide for a pass, or narrowed by opts (client.InNamespace).
func (r *NamespaceReconciler) readManaged(ctx context.Context, snap *managedSnapshot, lists []client.ObjectList, opts ...client.ListOption) error {
	opts = append(opts, client.MatchingLabels{LabelManagedBy: ManagedByValue})
	for _, list := range lists {
		if err := r.Client.List(ctx, list, opts...); err != nil {
			return fmt.Errorf("list managed %T: %w", list, err)
		}
		if err := meta.EachListItem(list, func(obj runtime.Object) error {
			snap.put(obj.(client.Object))
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}

// readNamespace adds one namespace and its managed objects to snap, for a
// converge of a single workspace. A missing namespace holds nothing to list.
// The Namespace is read whatever its labels, so apply refuses an unmanaged
// one without a failed create first.
func (r *NamespaceReconciler) readNamespace(ctx context.Context, snap *managedSnapshot, name string) error {
	ns := &corev1.Namespace{}
	if err := r.Client.Get(ctx, client.ObjectKey{Name: name}, ns); err != nil {
		return client.IgnoreNotFound(err)
	}
	snap.put(ns)
	return r.readManaged(ctx, snap, namespacedLists(), client.InNamespace(name))
}

// apply converges obj on the cluster from what snap holds of it: an object
// the snapshot lacks is created, one that differs is updated, and one already
// in its desired shape costs no request (w22/m1129; w4/648 stopped the
// no-op updates). An object that exists without the managed label is not in a
// pass's snapshot, so its create fails AlreadyExists and the read that follows
// refuses it: only bex-managed objects are touched, and a pre-existing object
// we don't manage surfaces as an error the caller collects rather than being
// silently overwritten. An update carries the resource version the snapshot
// read, so it never overwrites a write made since; it fails with a conflict,
// and the next converge reads again. A managed object created since fails
// AlreadyExists the same way, unless it is as desired.
func (r *NamespaceReconciler) apply(ctx context.Context, snap *managedSnapshot, obj client.Object) error {
	existing := snap.get(obj)
	var createdSince error
	if existing == nil {
		err := r.Client.Create(ctx, obj)
		if err == nil {
			snap.put(obj)
			return nil
		}
		if !apierrors.IsAlreadyExists(err) {
			return err
		}
		createdSince = err
		existing = obj.DeepCopyObject().(client.Object)
		if err := r.Client.Get(ctx, client.ObjectKeyFromObject(obj), existing); err != nil {
			return err
		}
	}
	if !isManaged(existing) {
		return fmt.Errorf("object %s exists and is not bex-managed", client.ObjectKeyFromObject(obj))
	}
	// Refuse to converge another control plane's object (w6/m39). Without this
	// the prune guard is bypassable in one hop: a harness that inherits another
	// control plane's tenant rows (a bex-db dump — the .pm harness workflow this
	// feature serves) would re-stamp those namespaces to its own identity, and
	// could then legitimately prune them once the rows left its database.
	//
	// Deliberately NOT ownedBy: adoption and pruning need opposite answers for
	// the unlabeled case. An unlabeled namespace must be ADOPTABLE by any
	// identity (that is how a pre-m39 namespace gains its label at all), while
	// it is only PRUNABLE by the default identity.
	if owner := existing.GetLabels()[ControlPlaneLabel]; owner != "" && owner != r.identity() {
		return fmt.Errorf("object %s belongs to control plane %q, not %q",
			client.ObjectKeyFromObject(obj), owner, r.identity())
	}
	if unchanged(existing, obj) {
		return nil
	}
	if createdSince != nil {
		return createdSince
	}
	obj.SetResourceVersion(existing.GetResourceVersion())
	if err := r.Client.Update(ctx, obj); err != nil {
		return err
	}
	snap.put(obj)
	return nil
}

// unchanged reports whether updating existing to desired would write nothing,
// so apply skips the Update and a resync stops rewriting every object
// every period (w4/648). Labels and annotations must match exactly, except the
// name label the API server stamps on every Namespace; the payload compares
// semantically (a Quantity's "1Gi" equals its canonical form). A kind not
// listed here is always updated.
func unchanged(existing, desired client.Object) bool {
	if !sameMetadataMap(existing.GetLabels(), desired.GetLabels()) ||
		!sameMetadataMap(existing.GetAnnotations(), desired.GetAnnotations()) {
		return false
	}
	switch want := desired.(type) {
	case *corev1.Namespace:
		// Desired sets no spec, and an update cannot change spec.finalizers.
		return true
	case *corev1.ResourceQuota:
		return equality.Semantic.DeepEqual(existing.(*corev1.ResourceQuota).Spec, want.Spec)
	case *corev1.LimitRange:
		return equality.Semantic.DeepEqual(existing.(*corev1.LimitRange).Spec, want.Spec)
	case *networkingv1.NetworkPolicy:
		return equality.Semantic.DeepEqual(existing.(*networkingv1.NetworkPolicy).Spec, want.Spec)
	case *rbacv1.RoleBinding:
		have := existing.(*rbacv1.RoleBinding)
		return equality.Semantic.DeepEqual(have.RoleRef, want.RoleRef) &&
			equality.Semantic.DeepEqual(have.Subjects, want.Subjects)
	}
	return false
}

// sameMetadataMap reports whether an update writing want over have leaves
// have as it is: every wanted key holds its value, and have's only extra key
// is the Namespace name label the API server re-stamps.
func sameMetadataMap(have, want map[string]string) bool {
	for k, v := range want {
		if got, ok := have[k]; !ok || got != v {
			return false
		}
	}
	for k := range have {
		if _, ok := want[k]; !ok && k != corev1.LabelMetadataName {
			return false
		}
	}
	return true
}

// pruneOrphans deletes managed tenant namespaces whose workspace was deleted.
// Only namespaces carrying the managed-by label and a workspace label are
// considered — platform namespaces (bex-system, bex-build, …) never match —
// and only those this control plane owns (ownedBy, ADR043 D9) whose
// workspace's deletion the database recorded (w10/m778, ADR003 § Deleting
// only what the database deleted). The managed namespaces are the pass's
// snapshot, read after desired's workspace list.
func (r *NamespaceReconciler) pruneOrphans(ctx context.Context, snap *managedSnapshot, desired map[string]bool) error {
	var errs []error
	var orphans []pruneOrphan
	ownedWorkspaces := map[string]bool{}
	for _, ns := range managedIn[*corev1.Namespace](snap, "") {
		workspace := ns.Labels[LabelWorkspace]
		if workspace == "" || !ownedBy(ns.Labels, r.identity()) {
			continue
		}
		ownedWorkspaces[workspace] = true
		if desired[ns.Name] || ns.DeletionTimestamp != nil {
			continue
		}
		// `desired` came from a workspace list read before this namespace list,
		// and bex-api ensures a new workspace's namespace synchronously, so a
		// workspace created in between looks orphaned here. Deleting it would
		// take every App, Secret and datastore inside with it; only a fresh,
		// definitive not-found proves the workspace is gone.
		if _, err := r.Store.GetTenant(ctx, workspace); !errors.Is(err, ErrNotFound) {
			if err != nil {
				errs = append(errs, fmt.Errorf("confirm namespace %s is orphaned: %w", ns.Name, err))
			}
			continue
		}
		// Gone is not deleted: an empty, restored or foreign database has no
		// row for this workspace either, and no tombstone.
		recorded, err := r.Store.TenantDeletionRecorded(ctx, workspace)
		if err != nil {
			errs = append(errs, fmt.Errorf("confirm namespace %s's workspace was deleted: %w", ns.Name, err))
			continue
		}
		if !recorded {
			r.Prune.refuse(pruneKindNamespace, pruneRefusedNoTombstone, ns)
			continue
		}
		orphans = append(orphans, pruneOrphan{obj: ns, workspace: workspace})
	}
	for _, o := range r.Prune.admit(pruneKindNamespace, orphans, len(ownedWorkspaces)) {
		// Conflict means the UID changed: the namespace was recreated since the
		// list and is not this orphan.
		uid := o.obj.GetUID()
		if err := r.Client.Delete(ctx, o.obj, client.Preconditions{UID: &uid}); err != nil && !apierrors.IsNotFound(err) && !apierrors.IsConflict(err) {
			errs = append(errs, fmt.Errorf("delete orphan namespace %s: %w", o.obj.GetName(), err))
		}
	}
	return errors.Join(errs...)
}

// isManaged reports whether an object carries bex's managed-by label — the
// guard that keeps the reconciler from ever clobbering a hand-created object.
func isManaged(obj client.Object) bool {
	return obj.GetLabels()[LabelManagedBy] == ManagedByValue
}

// managedLabels is the full identity set for the two CLUSTER-scoped-pruned
// objects — the Namespace itself and its ResourceQuota. The namespaced objects
// (LimitRange, NetworkPolicy, RoleBinding) stamp LabelManagedBy alone, which is
// sufficient: their prunes read only the namespace being converged, after its
// Namespace passed apply's owner check, so they can only ever see one control
// plane's own namespaces and gain nothing from the identity.
func (r *NamespaceReconciler) managedLabels(workspaceID string) map[string]string {
	return map[string]string{
		LabelManagedBy:              ManagedByValue,
		core.LabelWorkspace:         workspaceID,
		ControlPlaneLabel:           r.identity(),
		"app.kubernetes.io/part-of": "bex",
	}
}

// workspaceNamespaceObject builds the Namespace for a workspace regime, with the
// identity labels plus the Pod Security Admission baseline the shared tenant
// namespace already enforces (deploy/gitops/base/tenant-namespace.yaml), or in
// the sandbox regime the level SandboxPodSecurity names.
func (r *NamespaceReconciler) workspaceNamespaceObject(name string, t Tenant, regime string) *corev1.Namespace {
	labels := r.managedLabels(t.ID)
	labels[RegimeLabel] = regime
	// PSS baseline enforced; restricted warned/audited (matches the shared
	// tenant namespace — tenant images may legitimately run as root).
	enforce := PodSecurityBaseline
	if regime == RegimeSandbox && r.SandboxPodSecurity == PodSecurityPrivileged {
		enforce = PodSecurityPrivileged
	}
	labels["pod-security.kubernetes.io/enforce"] = enforce
	labels["pod-security.kubernetes.io/enforce-version"] = "latest"
	labels["pod-security.kubernetes.io/warn"] = "restricted"
	labels["pod-security.kubernetes.io/warn-version"] = "latest"
	labels["pod-security.kubernetes.io/audit"] = "restricted"
	labels["pod-security.kubernetes.io/audit-version"] = "latest"
	return &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{Name: name, Labels: labels},
	}
}

// baseResourceQuotas are the per-namespace aggregate ceilings, split in two
// because a scoped quota may only carry Pod resources (w2/m247):
//
//   - tenant-compute-quota: requests/limits CPU and memory and the pod count,
//     scoped to Pods whose PriorityClass is NOT
//     appv1alpha1.DatastorePriorityClassName. A Pod with no class has
//     PriorityClassName "", which `NotIn` matches, so every service, job and
//     build stays charged while Postgres/Key Value Pods are exempt (verified
//     on a v1.36 API server for CPU and for `pods`: a classless Pod past the
//     cap is refused, bex-datastore Pods past it are admitted). The pod count
//     moved here in w2/056 so datastore Pods stop using up the services' pod
//     budget.
//   - tenant-quota: everything else, unscoped — object counts, storage, PVCs,
//     LoadBalancers and ephemeral storage still cover datastores too, because
//     the API server refuses a PriorityClass scope on them ("unsupported scope
//     applied to resource"; a scoped count/jobs.batch is accepted but never
//     matches a Job, so it would charge nothing). quotaForPlan sizes these with
//     room for every datastore instead. It keeps the historical name because
//     callers read its count caps (core.TenantQuotaName).
//
// Compute comes first so a namespace being migrated from an older shape is
// never without a CPU or pod cap: the scoped quota exists before the update
// that drops those keys from tenant-quota.
func (r *NamespaceReconciler) baseResourceQuotas(namespace string, t Tenant, regime string) []*corev1.ResourceQuota {
	compute, rest := splitComputeQuota(quotaForRegime(t.Plan, regime))
	return []*corev1.ResourceQuota{{
		ObjectMeta: metav1.ObjectMeta{
			Name:      core.TenantComputeQuotaName,
			Namespace: namespace,
			Labels:    r.managedLabels(t.ID),
		},
		Spec: corev1.ResourceQuotaSpec{
			Hard: compute,
			ScopeSelector: &corev1.ScopeSelector{MatchExpressions: []corev1.ScopedResourceSelectorRequirement{{
				ScopeName: corev1.ResourceQuotaScopePriorityClass,
				Operator:  corev1.ScopeSelectorOpNotIn,
				Values:    []string{appv1alpha1.DatastorePriorityClassName},
			}}},
		},
	}, {
		ObjectMeta: metav1.ObjectMeta{
			Name:      core.TenantQuotaName,
			Namespace: namespace,
			Labels:    r.managedLabels(t.ID),
		},
		Spec: corev1.ResourceQuotaSpec{Hard: rest},
	}}
}

// computeQuotaKeys are the dimensions datastores are exempt from: CPU,
// memory and the pod count, the only ones a PriorityClass scope accepts.
// Ephemeral storage stays in the unscoped quota because Kubernetes refuses it
// under that scope.
var computeQuotaKeys = []corev1.ResourceName{
	corev1.ResourceRequestsCPU, corev1.ResourceRequestsMemory,
	corev1.ResourceLimitsCPU, corev1.ResourceLimitsMemory,
	corev1.ResourcePods,
}

// splitComputeQuota separates the CPU/memory/pod dimensions of a plan's caps
// from the rest.
func splitComputeQuota(caps corev1.ResourceList) (compute, rest corev1.ResourceList) {
	compute, rest = corev1.ResourceList{}, caps.DeepCopy()
	for _, key := range computeQuotaKeys {
		if q, ok := rest[key]; ok {
			compute[key] = q
			delete(rest, key)
		}
	}
	return compute, rest
}

// SandboxComputeLimits is the aggregate CPU and memory limit a workspace's
// `<ws>-sandbox` namespace allows under plan: the limits side of its compute
// quota (quotaForRegime). A sandbox create that times out can only be the
// quota's doing when the workspace's sandboxes already fill it.
func SandboxComputeLimits(plan string) (cpu, memory resource.Quantity) {
	quota := quotaForRegime(plan, RegimeSandbox)
	return quota[corev1.ResourceLimitsCPU], quota[corev1.ResourceLimitsMemory]
}

// quotaForRegime is a namespace's quota: the plan's (quotaForPlan), and on top
// of it in the sandbox regime sandboxQuotaRoom, so the quota never refuses a
// sandbox the plan's concurrent-sandbox cap admits (w7/076), and in the
// hosting regime cpuLimitQuotaRoom.
func quotaForRegime(plan, regime string) corev1.ResourceList {
	quota := quotaForPlan(plan)
	if regime == RegimeSandbox {
		addQuota(quota, sandboxQuotaRoom(plan))
	} else {
		addQuota(quota, cpuLimitQuotaRoom(plan))
	}
	return quota
}

// cpuLimitQuotaRoom is the limits.cpu a hosting namespace gets for services
// whose CPU limit is above their plan's CPU, which is Free's (w8-routine/m1009,
// ADR053 § What a plan's CPU is worth): the difference, for as many services
// as the plan allows, each with the second instance a rollout starts. With it
// requests.cpu, the plan's own figures, still binds before limits.cpu does.
// Such a tier runs one instance (the catalog refuses any other).
func cpuLimitQuotaRoom(plan string) corev1.ResourceList {
	var most resource.Quantity
	for _, id := range tiers.Compute.IDs() {
		tier, _ := tiers.Compute.ByID(id)
		above := resource.MustParse(tier.CPULimit)
		above.Sub(resource.MustParse(tier.CPU))
		if above.Cmp(most) > 0 {
			most = above
		}
	}
	most.Mul(2 * QuotaCapsForPlan(plan).Services)
	return corev1.ResourceList{corev1.ResourceLimitsCPU: most}
}

// SandboxPodQuotaMax is the most one Render sandbox's pod charges its
// namespace's quota: the largest sandbox plan, `8c-16g`, with its requests at
// a quarter of its limits and Render's 40 GB writable layer (the sandbox
// package's requestFor and ephemeralRequestFor). The pod's init container,
// which takes the sandbox LimitRange's defaults, charges less on every key,
// and every plan fits inside it (both pinned by tests).
func SandboxPodQuotaMax() corev1.ResourceList {
	return corev1.ResourceList{
		corev1.ResourceLimitsCPU:                resource.MustParse("8"),
		corev1.ResourceLimitsMemory:             resource.MustParse("16Gi"),
		corev1.ResourceRequestsCPU:              resource.MustParse("2"),
		corev1.ResourceRequestsMemory:           resource.MustParse("4Gi"),
		corev1.ResourceLimitsEphemeralStorage:   resource.MustParse(SandboxEphemeralMax),
		corev1.ResourceRequestsEphemeralStorage: resource.MustParse("2Gi"),
		corev1.ResourcePods:                     resource.MustParse("1"),
	}
}

// sandboxQuotaRoom is the room a workspace's sandbox namespace gets on top of
// its plan's quota: as many sandboxes as its groups may hold at once, Render's
// 10 groups (core.SandboxGroupsPerWorkspace) at its plan's per-group number
// (core.ConcurrentSandboxes: 100 on Hobby, 5,000 on Pro, 10,000 on Scale and
// Enterprise; w22/039, w41/002), at SandboxPodQuotaMax each. Render caps
// sandboxes by count alone, and bex-api's admission enforces that count with a
// coded 429, so the quota must not refuse a pod first: it did at 66 `1c-2g`
// sandboxes on every plan, whose pods charge 4Gi of memory limits through the
// init container's default, and the create then failed after the pod-ready
// wait (w7/076). The plan's own budget stays under the room and holds the
// agent-session sandboxes, which the count does not include. A
// BEX_SANDBOX_MAX_GROUPS_PER_WORKSPACE above Render's 10 can let the quota bind
// first.
//
// This is a ceiling, not capacity: the sandbox node pool bounds what runs,
// and its size is a separate decision (ADR104 § Numbers are targets, not
// capacity; ADR105).
func sandboxQuotaRoom(plan string) corev1.ResourceList {
	n := int64(core.SandboxGroupsPerWorkspace * core.ConcurrentSandboxes(plan))
	room := corev1.ResourceList{}
	for key, each := range SandboxPodQuotaMax() {
		each.Mul(n)
		room[key] = each
	}
	return room
}

// quotaForPlan maps a workspace plan to aggregate resource caps: compute/pod
// ceilings, per-resource object counts, and the storage/PVC/LoadBalancer axis
// (ADR045 Finding 4, w7/m59). The count/<resource> caps (QuotaCapsForPlan) are
// what enforces the per-workspace service limit at the API server, where a
// create past the cap is rejected by admission and cannot be bypassed by an
// application bug (ADR043 D3) — the app-code BEX_MAX_SERVICES/_POSTGRES/
// _KEYVALUES counters this replaced were retired in w3/m34. The free tier
// mirrors Render's Hobby anchors (25 services, 1 Postgres, 1 Key Value); paid
// plans get a generous ceiling. All three kinds land in this namespace, so all
// three caps are enforced by the API server (ADR043 D8 records how the
// datastore caps came to bite).
//
// requests.storage + persistentvolumeclaims bound aggregate tenant disk so an
// autoscaling PVC (the CNPG Postgres disk-autoscaler grows PVCs automatically)
// cannot inflate a namespace's storage — and its per-GB-second bill — without
// limit. Each is the plan's own budget below plus the datastore room
// (datastoreQuotaRoom, w2/056, derived at the end of this comment). The budget
// is what persistent service DISKS (docs/ADR082-persistent-disks.md: one RWO
// PVC per disk-bearing service, sized by the owner) and datastore growth past
// the plan floors draw on: paid 5 TiB / 200 PVCs (100 services at the 10 GB
// default disk is 1 TiB, and the disk's own bill is the real limiter —
// provisioned capacity is charged whether or not it is used), on every plan:
// Hobby's former 120 GiB / 8 PVCs was a plan-based cap Render does not have
// (w2/062). It stays far below "every datastore at the 16 TiB disk-autoscale
// ceiling".
// services.loadbalancers/nodeports are zeroed because bex only ever creates
// ClusterIP Services in a tenant namespace — a defense-in-depth denial of
// billable cloud LBs against an operator bug or a compromised principal.
//
// requests/limits.ephemeral-storage (round-14 #2) bound the aggregate
// writable-layer + log disk — the axis PVC quotas cannot see. Per-container the
// tier ladder already bounds it (resourcesForTier, 1→32Gi) and the LimitRange
// defaults tierless containers to 1Gi/10Gi, so the plan budget is the
// defense-in-depth ceiling sized to hold the services' worst case: ≈ 50
// CPU-requested pro-ultra pods × 32 Gi ≈ 1.6 Ti < 2 Ti, on every plan since
// Hobby shares the paid compute ceiling. The datastore room is added on top.
//
// The compute axes carry +1 surge pod of headroom above the plan's
// steady-state budget: App Deployments use the default RollingUpdate strategy
// (maxSurge 25% → +1 pod at replicas:1, maxUnavailable 25% → 0), so every
// rollout needs one extra full-tier pod with zero giveback, and a quota with
// no slack rejects the surge ReplicaSet ("exceeded quota:
// tenant-compute-quota") and hangs the deploy at the health gate. A held web
// image release surges its whole instance count (maxSurge 100%, w4/571); near
// the ceiling the quota admits part of it, and the operator then promotes at
// the first Ready pod as with a single surge pod, so the headroom stays +1.
// Its rollout reads RolloutBlockedByQuota until the old pods drain and free
// the room the rest of the surge needs.
// Derivation: +1 of the largest tier (tiers.yaml; its requests are its limits,
// so the surge is charged on both): 50 CPU/100 Gi + 1 pro-ultra surge
// (8 CPU/32 Gi) = 58/132 Gi; limits.* stay at 2× requests, and a hosting
// namespace gets cpuLimitQuotaRoom on top. Hobby has the same
// ceiling (w2/061; it was 3 CPU/6 Gi, a plan-based cap Render does not have).
// pods needs no +1: the compute ceiling binds first (58 CPU of pro-ultra pods
// ≈ 7 ≪ 500), and the ephemeral axis likewise has surge slack (7 × 32 Gi ≪
// 2 Ti).
//
// The compute axes are a budget for SERVICES only (w2/m247). Postgres and Key
// Value Pods run under the datastore PriorityClass and the CPU/memory quota is
// scoped to exclude it (baseResourceQuotas), because Render has no
// per-workspace compute quota and gates high availability only on a ≥1-CPU
// plan. Sizing this budget for datastores would have been a plan-based cap
// Render does not have: Hobby's former 3 CPU could never hold a `2c-4g` HA
// pair, while the same plan allows 25 paid Postgres. Datastores are bounded
// by their count caps (QuotaCapsForPlan) and per-instance billing instead.
//
// The count caps must also bind before every dimension datastores still share
// with services (w2/056). Hobby allows 25 Postgres and 25 Key Value, but on a
// v1.36 API server the old `persistentvolumeclaims: 8` refused the fifth HA
// Postgres, and the 10 Gi of ephemeral-storage limits the LimitRange gives
// every datastore container had used up the 200 Gi cap by then, refusing every
// new service Pod too; `pods: 50` came next. Render has no such cap. So:
//
//   - pods moved into the scoped compute quota (baseResourceQuotas) and now
//     counts services, jobs and builds only. A datastore's Pods are bounded by
//     its shape (at most 7 instances and a pooler for each of its 6
//     clusters, w6/m467) times its count cap.
//   - PVCs, storage, ephemeral storage and count/jobs.batch cannot be scoped
//     by PriorityClass, so each gets datastoreQuotaRoom on top of the plan
//     budget: the count caps times the largest shape the operator builds
//     (datastoreFootprint in datastore_quota.go derives each term; the totals
//     are pinned by TestDatastoreQuotaRoomCoversLargestShape).
//
// Services stay bounded: their Pods by the scoped CPU/memory/pod quota, which
// is unchanged; their disks by one disk per service under the services cap
// and the shared storage ceiling; their ephemeral storage by the tier ladder
// under the compute quota. A datastore larger than its floor grows into the
// plan budget, as before.
func quotaForPlan(plan string) corev1.ResourceList {
	// Paid default (mirrors the retired shared tenant-apps-quota, per tenant,
	// plus one pro-ultra surge pod of rollout headroom).
	cpuReq, memReq, cpuLim, memLim, pods, jobs := "58", "132Gi", "116", "264Gi", "500", "250"
	storage, pvcs := "5Ti", "200"
	ephReq, ephLim := "2Ti", "4Ti"
	switch plan {
	case PlanHobby, "", "free":
		// Compute, pods, ephemeral storage and the disk budget stay at the
		// paid ceiling: Render sets no instance-type, total-compute or
		// per-workspace disk cap on Hobby (w2/061, w2/062), so a Hobby service
		// may run any paid instance type with disks, bounded by the services
		// count cap and per-instance / per-GB billing.
		jobs = "25"
	}
	caps := QuotaCapsForPlan(plan)
	quota := corev1.ResourceList{
		corev1.ResourceRequestsCPU:              resource.MustParse(cpuReq),
		corev1.ResourceRequestsMemory:           resource.MustParse(memReq),
		corev1.ResourceLimitsCPU:                resource.MustParse(cpuLim),
		corev1.ResourceLimitsMemory:             resource.MustParse(memLim),
		corev1.ResourceRequestsEphemeralStorage: resource.MustParse(ephReq),
		corev1.ResourceLimitsEphemeralStorage:   resource.MustParse(ephLim),
		corev1.ResourcePods:                     resource.MustParse(pods),
		corev1.ResourceRequestsStorage:          resource.MustParse(storage),
		corev1.ResourcePersistentVolumeClaims:   resource.MustParse(pvcs),
		corev1.ResourceServicesLoadBalancers:    resource.MustParse("0"),
		corev1.ResourceServicesNodePorts:        resource.MustParse("0"),
		"count/jobs.batch":                      resource.MustParse(jobs),
		AppsQuotaCountKey:                       *resource.NewQuantity(caps.Services, resource.DecimalSI),
		DatabasesQuotaCountKey:                  *resource.NewQuantity(caps.Postgres, resource.DecimalSI),
		KeyValuesQuotaCountKey:                  *resource.NewQuantity(caps.KeyValues, resource.DecimalSI),
	}
	addQuota(quota, datastoreQuotaRoom(caps))
	return quota
}

// addQuota adds room to quota, key by key.
func addQuota(quota, room corev1.ResourceList) {
	for key, extra := range room {
		total := quota[key]
		total.Add(extra)
		quota[key] = total
	}
}

// SandboxEphemeralMax is the largest writable layer a sandbox may be given: the
// 40 GB per sandbox of Render's plans (ADR104 D7), above the hosting regime's
// 32Gi ladder. The base sandbox template asks for exactly this (cmd/api).
const SandboxEphemeralMax = "40Gi"

// hostingEphemeralMax matches the compute ladder's largest tier (pro-ultra).
const hostingEphemeralMax = "32Gi"

// SandboxDefaultCPULimit is the CPU limit a container in a sandbox namespace
// gets when it names none: the smallest sandbox plan's CPU (starter, half a
// core). The one such container is the OpenSandbox server's `execd-installer`
// init container. A pod's CPU quota is the larger of its containers' sum and
// its largest init container, and under gVisor the sentry and the workload
// share the pod's cgroup, so with the hosting default of 2 a `starter` or
// `1c-2g` sandbox could use, and from the used-CPU meter be billed for, two
// cores (w22/020). No plan may be smaller than this; the sandbox package's
// plan table is tested against it.
const SandboxDefaultCPULimit = "500m"

// limitRangeFor is the namespace's LimitRange: the base one, with the sandbox
// regime's ephemeral-storage ceiling raised to SandboxEphemeralMax so a sandbox
// can carry the writable filesystem Render sells, and its default CPU limit
// lowered to SandboxDefaultCPULimit so a sandbox pod's CPU quota is its plan's.
// The kubelet enforces the storage ceiling by eviction; measured on production
// under gVisor, its accounting follows what a sandbox writes (w22/008).
func limitRangeFor(namespace, regime string) *corev1.LimitRange {
	if regime != RegimeSandbox {
		return baseLimitRange(namespace, hostingEphemeralMax)
	}
	limits := baseLimitRange(namespace, SandboxEphemeralMax)
	limits.Spec.Limits[0].Default[corev1.ResourceCPU] = resource.MustParse(SandboxDefaultCPULimit)
	return limits
}

// baseLimitRange supplies request/limit defaults for pods that omit them
// (hand-applied or legacy App CRs), mirroring the shared tenant-apps-limits;
// ephemeralMax is the per-container ephemeral-storage ceiling.
func baseLimitRange(namespace, ephemeralMax string) *corev1.LimitRange {
	return &corev1.LimitRange{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "tenant-limits",
			Namespace: namespace,
			Labels:    map[string]string{LabelManagedBy: ManagedByValue},
		},
		Spec: corev1.LimitRangeSpec{
			Limits: []corev1.LimitRangeItem{{
				Type: corev1.LimitTypeContainer,
				DefaultRequest: corev1.ResourceList{
					corev1.ResourceCPU:    resource.MustParse("100m"),
					corev1.ResourceMemory: resource.MustParse("128Mi"),
					// Round-14 #2: even a tierless container gets a writable-layer
					// disk bound instead of an unbounded one.
					corev1.ResourceEphemeralStorage: resource.MustParse("1Gi"),
				},
				Default: corev1.ResourceList{
					corev1.ResourceCPU:              resource.MustParse("2"),
					corev1.ResourceMemory:           resource.MustParse("4Gi"),
					corev1.ResourceEphemeralStorage: resource.MustParse("10Gi"),
				},
				Max: corev1.ResourceList{
					corev1.ResourceCPU:              resource.MustParse("8"),
					corev1.ResourceMemory:           resource.MustParse("32Gi"),
					corev1.ResourceEphemeralStorage: resource.MustParse(ephemeralMax),
				},
			}},
		},
	}
}

// allowNetworkPolicies layers the opt-in allows on top of the default-deny
// (NetworkPolicies are additive), regime-aware per ADR043 D2 (t005). Because a
//   - hosting (`<ws>`): an addressable service — allow intra-namespace, DNS,
//     Traefik ingress (external traffic enters here), and internet egress minus
//     in-cluster private ranges and the link-local cloud-metadata range.
//   - sandbox (`<ws>-sandbox`): every Pod is a separate hostile principal. No
//     native same-namespace, raw-DNS, or label-only lifecycle allow is
//     installed. Cluster-wide Cilium policy owns both exact-ServiceAccount
//     execd ingress and approved DNS/FQDN/SNI egress outside gVisor.
func allowNetworkPolicies(namespace, regime string, isolated []string) []*networkingv1.NetworkPolicy {
	switch regime {
	case RegimeHosting:
		return []*networkingv1.NetworkPolicy{
			sameNamespaceNetworkPolicy(namespace, isolated),
			dnsEgressNetworkPolicy(namespace),
			traefikIngressNetworkPolicy(namespace),
			activatorIngressNetworkPolicy(namespace),
			operatorProbeIngressNetworkPolicy(namespace),
			internetEgressNetworkPolicy(namespace),
			datastoreControlIngressNetworkPolicy(namespace),
		}
	case RegimeSandbox:
		// Sandboxes stay k8s-NetworkPolicy default-deny. The one sanctioned inbound
		// path — the isolated gateway dialing the in-sandbox agent-session driver's
		// stream port (ADR047 D9) — is already granted by the CLUSTER-WIDE Cilium
		// policy `sandbox-agent-driver-ingress` (bex-ssh-gateway -> regime=sandbox
		// :8787, deploy/gitops). bex-api must NOT create a k8s allow here: the
		// tenant-namespace admission control (ADR045) confines it to converging
		// default-deny only, and a duplicate k8s policy would just be rejected.
		return nil
	}
	return nil
}

func npMeta(namespace, name string) metav1.ObjectMeta {
	return metav1.ObjectMeta{
		Name:      name,
		Namespace: namespace,
		Labels:    map[string]string{LabelManagedBy: ManagedByValue},
	}
}

// A workspace has one private network per environment scope: its pods
// outside every isolated environment share allow-same-namespace
// (sameNamespaceNetworkPolicy), and each isolated environment's pods share
// its isolate-<env> (environmentIsolationPolicies). Since w10/m1020 a region
// partitions nothing: every resource runs in bex's one data center (fsn1,
// Falkenstein), so a pod reaches its network's pods privately whatever Render
// region their resources name; a pod's appv1alpha1.LabelRegion is metadata
// that no policy selects (docs/ADR128-regions-and-data-centers.md). From
// w4/m712 until then bex-api split each network by region, as Render's
// per-region private networks are; a converge deletes the policies that split
// wrote once these admit their pods (isRegionAllow, applyIsolationOrdered).

// regionAllowPrefix begins the name of each per-region private-network allow
// bex-api wrote from w4/m712 until w10/m1020 (allow-same-region-<region>).
const regionAllowPrefix = "allow-same-region-"

// isRegionAllow reports whether np is one of those per-region allows. Only
// bex-managed policies are ever pruned (pruneManagedNetworkPolicies).
func isRegionAllow(np *networkingv1.NetworkPolicy) bool {
	return !isBoundary(np) && strings.HasPrefix(np.Name, regionAllowPrefix)
}

// sameNamespaceNetworkPolicy is the hosting namespace's ordinary private
// network, allow-same-namespace: it selects every pod outside the workspace's
// isolated environments (isolated, their ids), whatever its region, and
// admits traffic only among them. A pod belongs to an environment by its
// environment-id label, which App, Postgres and Key Value pods carry whether
// or not the environment is isolated, so an isolation toggle rewrites this
// selector and never a pod (w4/m342); NotIn admits a pod without
// environment-id, and makes a stale network-isolation pod label harmless.
// Each isolated environment's own pods reach each other through
// environmentIsolationPolicies instead.
func sameNamespaceNetworkPolicy(namespace string, isolated []string) *networkingv1.NetworkPolicy {
	return privateNetworkPolicy(npMeta(namespace, "allow-same-namespace"), outsideEnvironments(isolated))
}

// outsideEnvironments selects the pods outside every isolated environment.
// With nothing isolated it has no environment clause, since NotIn with no
// values is invalid.
func outsideEnvironments(isolated []string) metav1.LabelSelector {
	if len(isolated) == 0 {
		return metav1.LabelSelector{}
	}
	return metav1.LabelSelector{MatchExpressions: []metav1.LabelSelectorRequirement{{
		Key: core.LabelEnvironment, Operator: metav1.LabelSelectorOpNotIn, Values: slices.Clone(isolated),
	}}}
}

// insideEnvironment selects env's own pods.
func insideEnvironment(env string) metav1.LabelSelector {
	return metav1.LabelSelector{MatchLabels: map[string]string{core.LabelEnvironment: env}}
}

// privateNetworkPolicy selects members and lets them reach, and be reached
// by, each other only. No private network holds an HA Postgres's standby:
// Render's "you can't connect to a HA database's standby instance"
// (w6/287). CNPG labels it replica and moves the label at each failover, so
// the new primary joins its network and the old one leaves it. A new
// instance carries no role for the seconds until CNPG labels it, and an old
// primary CNPG marks unhealthy mid-failover stays a member until it rejoins
// as the standby. A read replica's one instance is its replica cluster's
// designated primary, labeled primary, so it stays reachable.
// postgresReplicationNetworkPolicy is the standby's one path to its primary.
func privateNetworkPolicy(meta metav1.ObjectMeta, members metav1.LabelSelector) *networkingv1.NetworkPolicy {
	members.MatchExpressions = append(members.MatchExpressions, metav1.LabelSelectorRequirement{
		Key: core.PodLabelCNPGInstanceRole, Operator: metav1.LabelSelectorOpNotIn, Values: []string{core.CNPGReplicaRole},
	})
	peers := []networkingv1.NetworkPolicyPeer{{PodSelector: members.DeepCopy()}}
	return &networkingv1.NetworkPolicy{
		ObjectMeta: meta,
		Spec: networkingv1.NetworkPolicySpec{
			PodSelector: members,
			PolicyTypes: []networkingv1.PolicyType{networkingv1.PolicyTypeIngress, networkingv1.PolicyTypeEgress},
			Ingress:     []networkingv1.NetworkPolicyIngressRule{{From: peers}},
			Egress:      []networkingv1.NetworkPolicyEgressRule{{To: peers}},
		},
	}
}

// replicationAllowName is the replication allow of the databases outside every
// isolated environment; an isolated environment's own adds "-<env>".
const replicationAllowName = "allow-postgres-replication"

// standbyPath is a hosting namespace's postgresReplicationNetworkPolicy, one
// per environment scope, as the private networks are: allow-postgres-replication
// for the databases outside every isolated environment, and
// allow-postgres-replication-<env>, a boundary, for each isolated one's.
// applyIsolationOrdered writes them before any private network, in this
// order: an environment's own before the shared one narrows to exclude it.
func standbyPath(namespace, regime string, isolated []string) []*networkingv1.NetworkPolicy {
	if regime != RegimeHosting {
		return nil
	}
	policies := make([]*networkingv1.NetworkPolicy, 0, len(isolated)+1)
	for _, env := range isolated {
		meta := boundaryMeta(namespace, replicationAllowName+"-"+env, env)
		policies = append(policies, postgresReplicationNetworkPolicy(meta, insideEnvironment(env)))
	}
	return append(policies, postgresReplicationNetworkPolicy(npMeta(namespace, replicationAllowName), outsideEnvironments(isolated)))
}

// postgresReplicationNetworkPolicy is all an HA standby of members, the pods
// of one environment scope, exchanges with its primary, which no private
// network admits it to (privateNetworkPolicy): the standby streams WAL from
// the primary, and rewinds from it after a failover, on PostgreSQL's port,
// and the primary's liveness probe dials each instance's CNPG status port.
// That probe is CNPG's isolation check: a primary that reaches neither the
// API server nor its standby fails the probe and is restarted.
// Platform traffic to the standby (the CNPG operator, metrics, bex-api's
// slot sweep) comes in through allow-datastore-control-ingress, and its WAL
// archive and backups leave through allow-internet-egress.
//
// Kubernetes cannot select "the same cluster as mine", so the peers are any
// instance of the same scope in the other role: replication keeps to an
// isolated environment's boundary as its private network does. Neither
// direction carries a client connection to a standby: a primary reaches a
// standby only on the status port.
func postgresReplicationNetworkPolicy(meta metav1.ObjectMeta, members metav1.LabelSelector) *networkingv1.NetworkPolicy {
	instances := members.DeepCopy()
	instances.MatchExpressions = append(instances.MatchExpressions, metav1.LabelSelectorRequirement{
		Key: core.PodLabelCNPGInstanceRole, Operator: metav1.LabelSelectorOpIn,
		Values: []string{core.CNPGPrimaryRole, core.CNPGReplicaRole},
	})
	peers := func(role string) []networkingv1.NetworkPolicyPeer {
		return []networkingv1.NetworkPolicyPeer{{
			PodSelector: metav1.AddLabelToSelector(members.DeepCopy(), core.PodLabelCNPGInstanceRole, role),
		}}
	}
	const postgresPort, cnpgStatusPort = 5432, 8000
	return &networkingv1.NetworkPolicy{
		ObjectMeta: meta,
		Spec: networkingv1.NetworkPolicySpec{
			PodSelector: *instances,
			PolicyTypes: []networkingv1.PolicyType{networkingv1.PolicyTypeIngress, networkingv1.PolicyTypeEgress},
			Ingress: []networkingv1.NetworkPolicyIngressRule{
				{From: peers(core.CNPGReplicaRole), Ports: tcpPorts(postgresPort)},
				{From: peers(core.CNPGPrimaryRole), Ports: tcpPorts(cnpgStatusPort)},
			},
			Egress: []networkingv1.NetworkPolicyEgressRule{
				{To: peers(core.CNPGPrimaryRole), Ports: tcpPorts(postgresPort)},
				{To: peers(core.CNPGReplicaRole), Ports: tcpPorts(cnpgStatusPort)},
			},
		},
	}
}

// isolatedEnvironmentLabel marks an environment boundary policy with its
// environment id; applyIsolationOrdered prunes those last.
const isolatedEnvironmentLabel = appv1alpha1.LabelIsolatedEnvironment

// boundaryMeta is npMeta for a policy that exists exactly while env is
// isolated.
func boundaryMeta(namespace, name, env string) metav1.ObjectMeta {
	meta := npMeta(namespace, name)
	meta.Labels[isolatedEnvironmentLabel] = env
	return meta
}

// isBoundary reports whether np is an environment boundary, which only
// applyIsolationOrdered prunes.
func isBoundary(np *networkingv1.NetworkPolicy) bool {
	_, boundary := np.Labels[isolatedEnvironmentLabel]
	return boundary
}

// environmentIsolationPolicies is the private network of each isolated
// environment: "isolate-<env>" selects its pods by environment-id, whatever
// their region, and they admit traffic from, and send it to, only that
// environment's pods. The boundary prune deletes the boundaries this no
// longer writes once isolate-<env> holds: the "-legacy" twin w4/m342 kept for
// pods from before environment-id (w4/647), and the per-region
// isolate-<env>-<region> w4/m712 split it into (w10/m1020).
func environmentIsolationPolicies(namespace string, isolated []string) []*networkingv1.NetworkPolicy {
	policies := make([]*networkingv1.NetworkPolicy, 0, len(isolated))
	for _, env := range isolated {
		policies = append(policies, privateNetworkPolicy(boundaryMeta(namespace, "isolate-"+env, env), insideEnvironment(env)))
	}
	return policies
}

type environmentLister interface {
	ListWorkspaceEnvironments(context.Context, string) ([]Environment, error)
}

// The production store must list environments, or every workspace would
// silently lose its isolation boundaries.
var _ environmentLister = (*PGStore)(nil)

// isolatedEnvironments lists the ids of the workspace's environments with
// network isolation on, sorted so the policies above are stable. A store
// without environments (test fakes) isolates none; a failed read fails the
// converge rather than write an allow-same-namespace that forgets a boundary.
func (r *NamespaceReconciler) isolatedEnvironments(ctx context.Context, workspaceID string) ([]string, error) {
	lister, ok := r.Store.(environmentLister)
	if !ok {
		return nil, nil
	}
	environments, err := lister.ListWorkspaceEnvironments(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list environments: %w", err)
	}
	var isolated []string
	for _, e := range environments {
		if e.NetworkIsolationEnabled {
			isolated = append(isolated, e.ID)
		}
	}
	slices.Sort(isolated)
	return isolated, nil
}

// dnsEgressNetworkPolicy allows hosting workloads to query kube-system DNS.
// Sandbox DNS is instead constrained by the cluster-wide Cilium L7 policy.
func dnsEgressNetworkPolicy(namespace string) *networkingv1.NetworkPolicy {
	udp, tcp := corev1.ProtocolUDP, corev1.ProtocolTCP
	dnsPort := intstr.FromInt32(53)
	return &networkingv1.NetworkPolicy{
		ObjectMeta: npMeta(namespace, "allow-dns-egress"),
		Spec: networkingv1.NetworkPolicySpec{
			PodSelector: metav1.LabelSelector{},
			PolicyTypes: []networkingv1.PolicyType{networkingv1.PolicyTypeEgress},
			Egress: []networkingv1.NetworkPolicyEgressRule{{
				Ports: []networkingv1.NetworkPolicyPort{
					{Protocol: &udp, Port: &dnsPort},
					{Protocol: &tcp, Port: &dnsPort},
				},
				To: []networkingv1.NetworkPolicyPeer{{
					NamespaceSelector: &metav1.LabelSelector{
						MatchLabels: map[string]string{"kubernetes.io/metadata.name": "kube-system"},
					},
				}},
			}},
		},
	}
}

// traefikIngressNetworkPolicy allows external traffic to enter a hosting
// namespace's pods through the Traefik ingress controller.
func traefikIngressNetworkPolicy(namespace string) *networkingv1.NetworkPolicy {
	return &networkingv1.NetworkPolicy{
		ObjectMeta: npMeta(namespace, "allow-traefik-ingress"),
		Spec: networkingv1.NetworkPolicySpec{
			PodSelector: metav1.LabelSelector{},
			PolicyTypes: []networkingv1.PolicyType{networkingv1.PolicyTypeIngress},
			Ingress: []networkingv1.NetworkPolicyIngressRule{{
				From: []networkingv1.NetworkPolicyPeer{{
					NamespaceSelector: &metav1.LabelSelector{
						MatchLabels: map[string]string{"kubernetes.io/metadata.name": "traefik"},
					},
				}},
			}},
		},
	}
}

// platformIngress admits the pods of callerNamespace that carry podLabels
// to the given TCP ports, or to every port when none is given. The namespace
// and the labels are one peer, so no other pod of that namespace is admitted,
// and neither is a tenant pod with the same labels. Each label is one the
// caller's workload selects on, which cannot change while the workload exists.
func platformIngress(callerNamespace string, podLabels map[string]string, ports ...int32) networkingv1.NetworkPolicyIngressRule {
	return networkingv1.NetworkPolicyIngressRule{
		From: []networkingv1.NetworkPolicyPeer{{
			NamespaceSelector: &metav1.LabelSelector{
				MatchLabels: map[string]string{"kubernetes.io/metadata.name": callerNamespace},
			},
			PodSelector: &metav1.LabelSelector{MatchLabels: podLabels},
		}},
		Ports: tcpPorts(ports...),
	}
}

// tcpPorts is a rule's ports; none leaves the rule open on every port.
func tcpPorts(ports ...int32) []networkingv1.NetworkPolicyPort {
	tcp := corev1.ProtocolTCP
	var out []networkingv1.NetworkPolicyPort
	for _, port := range ports {
		n := intstr.FromInt32(port)
		out = append(out, networkingv1.NetworkPolicyPort{Protocol: &tcp, Port: &n})
	}
	return out
}

// workloadPods selects a hosting namespace's pods by what they run: an App's
// with Exists, a datastore's with DoesNotExist. Every pod bex runs for an App
// carries the label, and no pod of a Postgres, its pooler or a Key Value does.
func workloadPods(app metav1.LabelSelectorOperator) metav1.LabelSelector {
	return metav1.LabelSelector{MatchExpressions: []metav1.LabelSelectorRequirement{{
		Key: core.PodLabelApp, Operator: app,
	}}}
}

// activatorIngressNetworkPolicy lets the bex activator pods reach a hosting
// namespace's App pods. The activator holds a non-browser request through a
// free service's cold start and then proxies it to the woken service's pod
// (w8/178), so like Traefik it must be able to open connections to tenant
// pods, on whatever port the service listens on. It never serves a datastore,
// so those pods are left out.
func activatorIngressNetworkPolicy(namespace string) *networkingv1.NetworkPolicy {
	return &networkingv1.NetworkPolicy{
		ObjectMeta: npMeta(namespace, "allow-activator-ingress"),
		Spec: networkingv1.NetworkPolicySpec{
			PodSelector: workloadPods(metav1.LabelSelectorOpExists),
			PolicyTypes: []networkingv1.PolicyType{networkingv1.PolicyTypeIngress},
			Ingress: []networkingv1.NetworkPolicyIngressRule{
				platformIngress(platformNamespace, map[string]string{core.PodLabelComponent: "activator"}),
			},
		},
	}
}

// operatorProbeIngressNetworkPolicy lets the operator manager pods reach a
// hosting namespace's pods, so the operator can find the port a web service's
// process listens on when its health check fails on the default port (w8/177):
// it connects to the pod IP, as Render's own port scan does. It also reads a
// Key Value's state and a Postgres instance's status from their pods.
func operatorProbeIngressNetworkPolicy(namespace string) *networkingv1.NetworkPolicy {
	return &networkingv1.NetworkPolicy{
		ObjectMeta: npMeta(namespace, "allow-operator-probe-ingress"),
		Spec: networkingv1.NetworkPolicySpec{
			PodSelector: metav1.LabelSelector{},
			PolicyTypes: []networkingv1.PolicyType{networkingv1.PolicyTypeIngress},
			Ingress: []networkingv1.NetworkPolicyIngressRule{
				platformIngress(platformNamespace, map[string]string{"control-plane": "controller-manager"}),
			},
		},
	}
}

// datastoreControlIngressNetworkPolicy admits the platform control paths a
// managed Postgres/Key Value needs once it lives in the tenant namespace
// (ADR043 D8.3). The other four allows were written for application pods, which
// only ever receive traffic from Traefik; a datastore is also driven and
// observed by the platform. Each rule is one caller, by pod label, and the
// ports it dials on the pod:
//
//   - pg-sni-proxy, which serves public `<name>.<BEX_DB_DOMAIN>` access: a
//     Postgres instance and its PgBouncer, both on 5432.
//   - bex-api: the query path (postgres/query.go) and the standby's slot sweep
//     (postgres/standby_slots.go), on 5432.
//   - kv-sni-proxy, which serves `<BEX_KV_DOMAIN>`: a store's TLS port, 6380,
//     and 6381, which answers a client the allow list refuses.
//   - the CloudNativePG operator: each instance manager's status port, 8000.
//     Omitting it is w7/m33's failure mode (CNPG stalling in bootstrap because
//     a policy blocked its control traffic), in every tenant namespace.
//   - the Prometheus server: the exporters of Postgres (9187), PgBouncer (9127)
//     and Valkey (9121), which the disk autoscaler and the metrics API read.
//
// A port is the pod's own: a Service's port is translated before the policy
// applies. App pods are left out. A missing caller fails silently, as a stalled
// bootstrap or an empty metrics series, so a new one is added here, in
// testdata/hosting_platform_ingress.golden.jsonl and in
// scripts/gitops-checks/hosting-namespaces-admit-platform-callers.sh, which
// compares the rules with the rendered workloads and scrape jobs.
//
// Egress to the kube-apiserver, which CNPG's instance manager also needs, is
// NOT here: it cannot be expressed portably as a k8s NetworkPolicy peer, and
// bex-api may not create CiliumNetworkPolicies in a hosting namespace (ADR043
// D6 admission). It is a cluster-wide Cilium policy in
// deploy/gitops/base/datastore-control-egress.yaml instead — the same split the
// sandbox regime already uses for paths bex-api must not be able to grant.
func datastoreControlIngressNetworkPolicy(namespace string) *networkingv1.NetworkPolicy {
	return &networkingv1.NetworkPolicy{
		ObjectMeta: npMeta(namespace, "allow-datastore-control-ingress"),
		Spec: networkingv1.NetworkPolicySpec{
			PodSelector: workloadPods(metav1.LabelSelectorOpDoesNotExist),
			PolicyTypes: []networkingv1.PolicyType{networkingv1.PolicyTypeIngress},
			Ingress: []networkingv1.NetworkPolicyIngressRule{
				platformIngress(platformNamespace, map[string]string{core.PodLabelComponent: "pg-sni-proxy"}, 5432),
				platformIngress(platformNamespace, map[string]string{"app.kubernetes.io/name": "bex-api"}, 5432),
				platformIngress(platformNamespace, map[string]string{core.PodLabelComponent: "kv-sni-proxy"}, 6380, 6381),
				platformIngress("cnpg-system", map[string]string{"app.kubernetes.io/name": "cloudnative-pg"}, 8000),
				platformIngress("monitoring", map[string]string{
					"app.kubernetes.io/name": "prometheus", "app.kubernetes.io/component": "server",
				}, 9187, 9127, 9121),
			},
		},
	}
}

// internetEgressNetworkPolicy allows a hosting namespace's pods to reach the
// public internet, minus in-cluster private ranges (RFC1918 / CGNAT) and the
// link-local cloud-metadata range — the same "internet yes, cluster no" shape
// the shared per-App policy used (ADR022 §Per-App NetworkPolicy shape).
func internetEgressNetworkPolicy(namespace string) *networkingv1.NetworkPolicy {
	return &networkingv1.NetworkPolicy{
		ObjectMeta: npMeta(namespace, "allow-internet-egress"),
		Spec: networkingv1.NetworkPolicySpec{
			PodSelector: metav1.LabelSelector{},
			PolicyTypes: []networkingv1.PolicyType{networkingv1.PolicyTypeEgress},
			Egress: []networkingv1.NetworkPolicyEgressRule{{
				To: []networkingv1.NetworkPolicyPeer{{
					IPBlock: &networkingv1.IPBlock{
						CIDR: "0.0.0.0/0",
						Except: []string{
							"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16",
							"100.64.0.0/10", "169.254.0.0/16",
						},
					},
				}},
			}},
		},
	}
}

// platform service accounts the tenant-namespace RoleBindings grant access to.
// All live in bex-system (a RoleBinding may reference a SA in another namespace).
const platformNamespace = "bex-system"

// openSandboxNamespace hosts the OpenSandbox lifecycle server (m32 t002); its SA
// is bound per-`<ws>-sandbox` so the server can drive BatchSandboxes there.
const openSandboxNamespace = "opensandbox-system"

var (
	operatorSA   = rbacSubject("bex-controller-manager")
	apiSA        = rbacSubject("bex-api")
	sshGatewaySA = rbacSubject("bex-ssh-gateway")
	// sandboxServerSA is the OpenSandbox server ServiceAccount (opensandbox-system).
	sandboxServerSA = rbacv1.Subject{Kind: "ServiceAccount", Name: "opensandbox-server", Namespace: openSandboxNamespace}
	// sandboxControllerSA is the vendored OpenSandbox controller. Its cluster
	// role is informer-only; reconciliation writes are bound per sandbox ns.
	sandboxControllerSA = rbacv1.Subject{Kind: "ServiceAccount", Name: "opensandbox-controller-manager", Namespace: openSandboxNamespace}
)

func rbacSubject(name string) rbacv1.Subject {
	return rbacv1.Subject{Kind: "ServiceAccount", Name: name, Namespace: platformNamespace}
}

// tenantRoleBindings binds the per-tenant-namespace ClusterRoles
// (deploy/gitops/base/tenant-namespace-clusterroles.yaml) to the platform
// service accounts, scoped to this one namespace (ADR043 D5, t003). A
// RoleBinding→ClusterRole grants the ClusterRole's rules ONLY within the
// binding's namespace, so operator/bex-api Secret access exists only inside
// hosting tenant namespaces — never cluster-wide. Stamped by the reconciler at
// namespace-create so there is no manual per-workspace RoleBinding churn.
//
// A sandbox namespace (`<ws>-sandbox`) is driven by the OpenSandbox lifecycle
// server and controller, not the operator. bex-api gets only a read of the
// pods there (bex-tenant-sandbox-api), never the hosting role's Secrets. The
// hosting namespace binds operator + bex-api + ssh-gateway.
func tenantRoleBindings(namespace, regime string) []*rbacv1.RoleBinding {
	switch regime {
	case RegimeHosting:
		return []*rbacv1.RoleBinding{
			tenantRoleBinding(namespace, "bex-tenant-operator", operatorSA),
			tenantRoleBinding(namespace, "bex-tenant-api", apiSA),
			tenantRoleBinding(namespace, "bex-tenant-ssh-gateway", sshGatewaySA),
		}
	case RegimeSandbox:
		return []*rbacv1.RoleBinding{
			tenantRoleBinding(namespace, "bex-tenant-sandbox-server", sandboxServerSA),
			tenantRoleBinding(namespace, "bex-tenant-sandbox-controller", sandboxControllerSA),
			// `render ea sandbox exec` (w3/m33): the isolated SSH gateway runs the
			// command in the sandbox pod via pods/exec — the same ClusterRole it uses
			// for running-instance SSH, now bound in the sandbox regime too so
			// pods/exec stays confined to the gateway (never bex-api, Option A).
			tenantRoleBinding(namespace, "bex-tenant-ssh-gateway", sshGatewaySA),
			// bex-api reads a sandbox create's pod while the create waits, so a
			// pod-ready timeout names its cause (w10/m497): pods get/list
			// only, never the hosting role's Secrets.
			tenantRoleBinding(namespace, "bex-tenant-sandbox-api", apiSA),
			// Sandbox hibernation resume-pull (w3/m42 t002, ADR042 D5): the
			// operator's SandboxNamespaceRegistryReconciler mints the per-workspace
			// `bex-snapshot-pull` Secret here — get/create/update/patch (label
			// backfill, w2/m82), namespace-scoped through this binding, never
			// cluster-wide.
			tenantRoleBinding(namespace, "bex-operator-snapshot-pull", operatorSA),
		}
	default:
		return nil
	}
}

func tenantRoleBinding(namespace, clusterRole string, subject rbacv1.Subject) *rbacv1.RoleBinding {
	return &rbacv1.RoleBinding{
		ObjectMeta: metav1.ObjectMeta{
			Name:      clusterRole, // one binding per role; name mirrors the role
			Namespace: namespace,
			Labels:    map[string]string{LabelManagedBy: ManagedByValue},
		},
		RoleRef: rbacv1.RoleRef{
			APIGroup: rbacv1.GroupName,
			Kind:     "ClusterRole",
			Name:     clusterRole,
		},
		Subjects: []rbacv1.Subject{subject},
	}
}

// defaultDenyNetworkPolicy denies all ingress and egress in the namespace — the
// structural default ADR043 D3 requires. allowNetworkPolicies layers the
// same-namespace, DNS, and (hosting-only) Traefik-ingress/internet-egress allows
// on top; the cluster-wide node/metadata Cilium egressDeny (retained from
// ADR022) still applies beneath all of these.
// defaultDenyNetworkPolicyName is the structural deny policy's name and the
// single source of truth shared by the constructor and the prune desired-set
// seed, so the two cannot drift and silently prune the namespace's default-deny.
const defaultDenyNetworkPolicyName = "default-deny"

func defaultDenyNetworkPolicy(namespace string) *networkingv1.NetworkPolicy {
	return &networkingv1.NetworkPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name:      defaultDenyNetworkPolicyName,
			Namespace: namespace,
			Labels:    map[string]string{LabelManagedBy: ManagedByValue},
		},
		Spec: networkingv1.NetworkPolicySpec{
			PodSelector: metav1.LabelSelector{}, // all pods
			PolicyTypes: []networkingv1.PolicyType{
				networkingv1.PolicyTypeIngress,
				networkingv1.PolicyTypeEgress,
			},
			// No Ingress/Egress rules => deny all in both directions.
		},
	}
}
