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
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w4/m342: an environment's network isolation is the workspace's
// NetworkPolicies alone, selected by the pods' stable environment-id, so a
// toggle rewrites policies and never a pod.

// environmentsStore adds the workspace environment list the reconciler reads
// isolation from to the in-memory store.
type environmentsStore struct {
	*memStore
	environments []Environment
	err          error
	afterList    func() // runs once a converge has read the environments
}

func (s *environmentsStore) ListWorkspaceEnvironments(_ context.Context, tenantID string) ([]Environment, error) {
	var out []Environment
	for _, e := range s.environments {
		if e.TenantID == tenantID {
			out = append(out, e)
		}
	}
	if s.afterList != nil {
		s.afterList()
	}
	return out, s.err
}

// isolationHarness records every NetworkPolicy write, in order, and every
// other write by kind. converge is the isolation converge under test.
type isolationHarness struct {
	r        *NamespaceReconciler
	st       *environmentsStore
	cl       client.Client
	tenant   Tenant
	writes   []string
	others   []string
	converge func(context.Context, string) error
	// afterWrite, when set, runs after every successful NetworkPolicy write,
	// so a test can check what holds between two writes of one converge.
	afterWrite func()
}

func newIsolationHarness(t *testing.T) *isolationHarness {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	h := &isolationHarness{st: &environmentsStore{memStore: newMemStore()}}
	record := func(verb string, obj client.Object) {
		if _, ok := obj.(*networkingv1.NetworkPolicy); ok {
			h.writes = append(h.writes, verb+" "+obj.GetName())
			if h.afterWrite != nil {
				h.afterWrite()
			}
		} else {
			h.others = append(h.others, fmt.Sprintf("%s %T %s", verb, obj, obj.GetName()))
		}
	}
	h.cl = fake.NewClientBuilder().WithScheme(scheme).WithInterceptorFuncs(interceptor.Funcs{
		Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
			err := c.Create(ctx, obj, opts...)
			if err == nil {
				record("create", obj)
			}
			return err
		},
		Update: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
			err := c.Update(ctx, obj, opts...)
			if err == nil {
				record("update", obj)
			}
			return err
		},
		Delete: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.DeleteOption) error {
			err := c.Delete(ctx, obj, opts...)
			if err == nil {
				record("delete", obj)
			}
			return err
		},
	}).Build()
	h.r = NewNamespaceReconciler(h.cl, h.st)
	h.converge = h.r.EnsureWorkspace
	tenant, err := h.st.CreateTenant(context.Background(), "acme", "pro")
	if err != nil {
		t.Fatal(err)
	}
	h.tenant = tenant
	return h
}

func (h *isolationHarness) setIsolation(id string, isolated bool) {
	for i := range h.st.environments {
		if h.st.environments[i].ID == id {
			h.st.environments[i].NetworkIsolationEnabled = isolated
			return
		}
	}
	h.st.environments = append(h.st.environments, Environment{ID: id, TenantID: h.tenant.ID, NetworkIsolationEnabled: isolated})
}

func (h *isolationHarness) ensure(t *testing.T) {
	t.Helper()
	h.writes, h.others = nil, nil
	if err := h.converge(context.Background(), h.tenant.ID); err != nil {
		t.Fatalf("converge: %v", err)
	}
}

// bothConverges runs an isolation test through the full workspace converge
// and through the policies-only one a toggle uses (w4/648); the latter starts
// from a namespace the full converge already provisioned.
func bothConverges(t *testing.T, test func(t *testing.T, h *isolationHarness)) {
	t.Run("EnsureWorkspace", func(t *testing.T) { test(t, newIsolationHarness(t)) })
	t.Run("EnsureEnvironmentIsolation", func(t *testing.T) {
		h := newIsolationHarness(t)
		h.ensure(t)
		h.converge = h.r.EnsureEnvironmentIsolation
		test(t, h)
	})
}

func (h *isolationHarness) policy(t *testing.T, name string) *networkingv1.NetworkPolicy {
	t.Helper()
	var np networkingv1.NetworkPolicy
	err := h.cl.Get(context.Background(), client.ObjectKey{Namespace: WorkspaceNamespace(h.tenant.ID), Name: name}, &np)
	if apierrors.IsNotFound(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return &np
}

// selects reports whether sel (a valid selector, or the test fails) matches
// a pod carrying podLabels.
func selects(t *testing.T, sel metav1.LabelSelector, podLabels map[string]string) bool {
	t.Helper()
	s, err := metav1.LabelSelectorAsSelector(&sel)
	if err != nil {
		t.Fatalf("invalid selector %+v: %v", sel, err)
	}
	return s.Matches(labels.Set(podLabels))
}

// admits reports whether np selects to and admits ingress from from, by
// its pod selector and its one ingress rule's pod peers.
func admits(t *testing.T, np *networkingv1.NetworkPolicy, from, to map[string]string) bool {
	t.Helper()
	if np == nil || !selects(t, np.Spec.PodSelector, to) {
		return false
	}
	for _, rule := range np.Spec.Ingress {
		if podPeer(t, rule.From, from) {
			return true
		}
	}
	return false
}

// reachable is the effective same-namespace answer for pods from → to on an
// ordinary port, one no policy names.
func (h *isolationHarness) reachable(t *testing.T, from, to map[string]string) bool {
	t.Helper()
	return h.reachableOn(t, from, to, 3000)
}

// reachableOn is the effective same-namespace answer for pods from → to on
// TCP port: some allow must admit the ingress and some the egress, each by a
// pod peer and a rule that names no port or this one.
func (h *isolationHarness) reachableOn(t *testing.T, from, to map[string]string, port int) bool {
	t.Helper()
	var list networkingv1.NetworkPolicyList
	if err := h.cl.List(context.Background(), &list, client.InNamespace(WorkspaceNamespace(h.tenant.ID))); err != nil {
		t.Fatal(err)
	}
	ingress, egress := false, false
	for i := range list.Items {
		np := &list.Items[i]
		if selects(t, np.Spec.PodSelector, to) {
			for _, rule := range np.Spec.Ingress {
				ingress = ingress || onPort(rule.Ports, port) && podPeer(t, rule.From, from)
			}
		}
		if selects(t, np.Spec.PodSelector, from) {
			for _, rule := range np.Spec.Egress {
				egress = egress || onPort(rule.Ports, port) && podPeer(t, rule.To, to)
			}
		}
	}
	return ingress && egress
}

// podPeer reports whether a pod peer of peers selects a pod carrying labels.
func podPeer(t *testing.T, peers []networkingv1.NetworkPolicyPeer, labels map[string]string) bool {
	t.Helper()
	for _, peer := range peers {
		if peer.PodSelector != nil && peer.NamespaceSelector == nil && selects(t, *peer.PodSelector, labels) {
			return true
		}
	}
	return false
}

// onPort reports whether a rule's ports admit TCP port: no ports admit every
// one.
func onPort(ports []networkingv1.NetworkPolicyPort, port int) bool {
	if len(ports) == 0 {
		return true
	}
	for _, p := range ports {
		if p.Port != nil && p.Port.IntValue() == port && (p.Protocol == nil || *p.Protocol == corev1.ProtocolTCP) {
			return true
		}
	}
	return false
}

// environmentClause is the environment requirement of a private network's
// selector, or nil when it has none.
func environmentClause(sel metav1.LabelSelector) *metav1.LabelSelectorRequirement {
	for i, req := range sel.MatchExpressions {
		if req.Key == core.LabelEnvironment {
			return &sel.MatchExpressions[i]
		}
	}
	return nil
}

func TestSameNamespaceAllowWithNothingIsolatedSelectsEveryPod(t *testing.T) {
	np := sameNamespaceNetworkPolicy("tea-x", nil)
	pods := []map[string]string{
		{},
		{core.LabelEnvironment: "evm-a"},
		// A stale label of an environment no longer isolated is harmless.
		{core.LabelNetworkIsolation: "evm-a"},
		// A region is metadata only (w10/m1020).
		{appv1alpha1.LabelRegion: "oregon"},
		{appv1alpha1.LabelRegion: "frankfurt", core.LabelEnvironment: "evm-a"},
	}
	for _, from := range pods {
		for _, to := range pods {
			if !admits(t, np, from, to) {
				t.Errorf("allow-same-namespace with no isolated environment must admit %v to %v", from, to)
			}
		}
	}
	if environmentClause(np.Spec.PodSelector) != nil {
		t.Errorf("an empty isolated list must not emit an environment requirement (NotIn with no values is invalid): %+v", np.Spec.PodSelector)
	}
}

func TestIsolationToggleRewritesPoliciesOnly(t *testing.T) {
	bothConverges(t, testIsolationToggleRewritesPoliciesOnly)
}

func testIsolationToggleRewritesPoliciesOnly(t *testing.T, h *isolationHarness) {
	h.setIsolation("evm-open", false)
	h.ensure(t)
	inA := map[string]string{core.LabelEnvironment: "evm-iso"}
	// The operator still mirrors the isolation label onto running pods; the
	// boundary must not depend on it.
	inA2 := map[string]string{core.LabelEnvironment: "evm-iso", core.LabelNetworkIsolation: "evm-iso"}
	open := map[string]string{core.LabelEnvironment: "evm-open"}
	bare := map[string]string{}

	if !h.reachable(t, open, inA) || !h.reachable(t, inA, open) {
		t.Fatal("an environment never isolated must be reachable from the workspace")
	}

	h.setIsolation("evm-iso", true)
	h.ensure(t)
	if h.policy(t, "isolate-evm-iso") == nil {
		t.Fatal("turning isolation on must create the environment's boundary policy")
	}
	for _, pair := range []struct {
		what     string
		from, to map[string]string
		want     bool
	}{
		{"inside to inside", inA, inA2, true},
		{"mirrored inside to inside", inA2, inA, true},
		{"outside environment to inside", open, inA, false},
		{"inside to outside environment", inA, open, false},
		{"no environment to inside", bare, inA, false},
		{"outside environments still reach each other", open, bare, true},
	} {
		if got := h.reachable(t, pair.from, pair.to); got != pair.want {
			t.Errorf("isolated: %s reachable = %v, want %v", pair.what, got, pair.want)
		}
	}
	createBoundary := slices.Index(h.writes, "create isolate-evm-iso")
	narrow := slices.Index(h.writes, "update allow-same-namespace")
	if createBoundary < 0 || narrow < 0 || createBoundary > narrow {
		t.Errorf("turning on must create the boundary before narrowing allow-same-namespace, writes: %v", h.writes)
	}

	h.setIsolation("evm-iso", false)
	h.ensure(t)
	if h.policy(t, "isolate-evm-iso") != nil {
		t.Fatal("turning isolation off must delete the boundary policy")
	}
	if !h.reachable(t, open, inA) || !h.reachable(t, inA, open) || !h.reachable(t, open, inA2) {
		t.Error("turning isolation off must readmit the environment, stale isolation labels included")
	}
	widen := slices.Index(h.writes, "update allow-same-namespace")
	deleteBoundary := slices.Index(h.writes, "delete isolate-evm-iso")
	if widen < 0 || deleteBoundary < 0 || widen > deleteBoundary {
		t.Errorf("turning off must widen allow-same-namespace before deleting the boundary, writes: %v", h.writes)
	}
	if got := h.policy(t, "allow-same-namespace"); environmentClause(got.Spec.PodSelector) != nil {
		t.Errorf("with nothing isolated allow-same-namespace must select every environment: %+v", got.Spec.PodSelector)
	}
}

// w4/647: the "-legacy" twin w4/m342 kept for pods from before environment-id
// is retired, and a converge deletes one an older bex-api left behind.
func TestLeftoverLegacyBoundaryIsPruned(t *testing.T) {
	bothConverges(t, testLeftoverLegacyBoundaryIsPruned)
}

func testLeftoverLegacyBoundaryIsPruned(t *testing.T, h *isolationHarness) {
	h.setIsolation("evm-iso", true)
	h.ensure(t)
	ns := WorkspaceNamespace(h.tenant.ID)
	meta := npMeta(ns, "isolate-evm-iso-legacy")
	meta.Labels[isolatedEnvironmentLabel] = "evm-iso"
	if err := h.cl.Create(context.Background(), &networkingv1.NetworkPolicy{ObjectMeta: meta}); err != nil {
		t.Fatal(err)
	}
	h.ensure(t)
	if h.policy(t, "isolate-evm-iso-legacy") != nil {
		t.Errorf("a leftover -legacy boundary must be pruned, writes: %v", h.writes)
	}
	if h.policy(t, "isolate-evm-iso") == nil {
		t.Error("the environment's own boundary must stay")
	}
	// Only environment-id decides: the isolation label alone no longer
	// admits a pod to the environment or keeps it out of the workspace.
	isolationOnly := map[string]string{core.LabelNetworkIsolation: "evm-iso"}
	inside := map[string]string{core.LabelEnvironment: "evm-iso"}
	if h.reachable(t, isolationOnly, inside) {
		t.Error("a pod without environment-id must not reach an isolated environment")
	}
}

func TestDeletedIsolatedEnvironmentLeavesTheBoundaryList(t *testing.T) {
	bothConverges(t, testDeletedIsolatedEnvironmentLeavesTheBoundaryList)
}

func testDeletedIsolatedEnvironmentLeavesTheBoundaryList(t *testing.T, h *isolationHarness) {
	h.setIsolation("evm-a", true)
	h.setIsolation("evm-b", true)
	h.ensure(t)
	got := environmentClause(h.policy(t, "allow-same-namespace").Spec.PodSelector)
	if got == nil || !slices.Equal(got.Values, []string{"evm-a", "evm-b"}) || got.Operator != metav1.LabelSelectorOpNotIn {
		t.Fatalf("allow-same-namespace must exclude both isolated environments, got %+v", got)
	}

	h.st.environments = h.st.environments[1:] // evm-a deleted
	h.ensure(t)
	got = environmentClause(h.policy(t, "allow-same-namespace").Spec.PodSelector)
	if got == nil || !slices.Equal(got.Values, []string{"evm-b"}) {
		t.Fatalf("a deleted environment must leave the NotIn list, got %+v", got)
	}
	if h.policy(t, "isolate-evm-a") != nil || h.policy(t, "isolate-evm-b") == nil {
		t.Error("only the deleted environment's boundary must go")
	}
}

func TestBoundaryPolicyIsWorkspaceScoped(t *testing.T) {
	h := newIsolationHarness(t)
	h.st.environments = append(h.st.environments, Environment{ID: "evm-other", TenantID: "tea-someone-else", NetworkIsolationEnabled: true})
	h.ensure(t)
	if h.policy(t, "isolate-evm-other") != nil {
		t.Error("another workspace's isolated environment must not reach this namespace")
	}
}

func TestEnvironmentReadFailureFailsTheConverge(t *testing.T) {
	bothConverges(t, testEnvironmentReadFailureFailsTheConverge)
}

func testEnvironmentReadFailureFailsTheConverge(t *testing.T, h *isolationHarness) {
	h.setIsolation("evm-a", true)
	h.ensure(t)
	h.st.err = errors.New("db down")
	if err := h.converge(context.Background(), h.tenant.ID); err == nil {
		t.Fatal("a failed environment read must fail the converge")
	}
	if environmentClause(h.policy(t, "allow-same-namespace").Spec.PodSelector) == nil {
		t.Error("a failed read must not widen allow-same-namespace over an isolated environment")
	}
}

// w4/648: a toggle converges the isolation policies alone — no namespace,
// quota, LimitRange or RoleBinding write, and no write to another allow.
func TestEnvironmentIsolationWritesOnlyTheIsolationPolicies(t *testing.T) {
	h := newIsolationHarness(t)
	h.ensure(t)
	h.converge = h.r.EnsureEnvironmentIsolation
	for _, on := range []bool{true, false} {
		h.setIsolation("evm-a", on)
		h.ensure(t)
		if len(h.others) != 0 {
			t.Errorf("isolation %v: a toggle must write only NetworkPolicies, got %v", on, h.others)
		}
		for _, w := range h.writes {
			if !strings.HasSuffix(w, " allow-same-namespace") && !strings.Contains(w, " isolate-evm-a") && !strings.Contains(w, " allow-postgres-replication") {
				t.Errorf("isolation %v: a toggle must touch only the isolation policies, wrote %q", on, w)
			}
		}
	}
}

// A workspace whose namespace is missing gets the whole namespace, not
// policies in a namespace that does not exist.
func TestEnvironmentIsolationProvisionsAMissingNamespace(t *testing.T) {
	h := newIsolationHarness(t)
	h.setIsolation("evm-a", true)
	h.converge = h.r.EnsureEnvironmentIsolation
	h.ensure(t)
	if h.policy(t, "isolate-evm-a") == nil || h.policy(t, "allow-dns-egress") == nil {
		t.Errorf("a missing namespace must be provisioned in full, writes: %v", h.writes)
	}
}

// w34-routine/633: another writer isolates a second environment while a
// converge is between its reads and its writes. The converge starts over, so
// both environments end up isolated, whichever read the other writer came
// after, and whether it updated the policies or created them.
func TestAConvergeStartsOverWhenAnotherWriterCameFirst(t *testing.T) {
	ctx := context.Background()
	for _, provisioned := range []bool{true, false} {
		for _, after := range []string{"policies", "environments"} {
			for _, converge := range []string{"EnsureWorkspace", "EnsureEnvironmentIsolation"} {
				t.Run(fmt.Sprintf("%s, provisioned %v, after it read the %s", converge, provisioned, after), func(t *testing.T) {
					h := newIsolationHarness(t)
					if provisioned {
						h.ensure(t)
					}
					if converge == "EnsureEnvironmentIsolation" {
						h.converge = h.r.EnsureEnvironmentIsolation
					}
					other := NewNamespaceReconciler(h.cl, h.st)
					came := false
					comeFirst := func() {
						if came {
							return
						}
						came = true
						h.setIsolation("evm-b", true)
						if err := other.EnsureEnvironmentIsolation(ctx, h.tenant.ID); err != nil {
							t.Errorf("the other writer: %v", err)
						}
					}
					if after == "environments" {
						h.st.afterList = comeFirst
					} else {
						h.r.Client = interceptor.NewClient(h.cl.(client.WithWatch), interceptor.Funcs{
							Get: func(ctx context.Context, cl client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
								err := cl.Get(ctx, key, obj, opts...)
								if !provisioned { // a missing namespace has no policies to list
									comeFirst()
								}
								return err
							},
							List: func(ctx context.Context, cl client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
								err := cl.List(ctx, list, opts...)
								if _, ok := list.(*networkingv1.NetworkPolicyList); ok {
									comeFirst()
								}
								return err
							},
						})
					}

					h.setIsolation("evm-a", true)
					h.ensure(t)
					if !came {
						t.Fatal("the other writer never came")
					}
					clause := environmentClause(h.policy(t, "allow-same-namespace").Spec.PodSelector)
					if clause == nil || !slices.Equal(clause.Values, []string{"evm-a", "evm-b"}) {
						t.Errorf("allow-same-namespace leaves out %+v, want both environments", clause)
					}
					if h.policy(t, "isolate-evm-a") == nil || h.policy(t, "isolate-evm-b") == nil {
						t.Error("each environment must have its boundary")
					}
				})
			}
		}
	}
}

// heldIsolationStore is a store whose isolation locks another replica never
// lets go.
type heldIsolationStore struct{ *environmentsStore }

func (heldIsolationStore) WithIsolationLock(context.Context, string, func(context.Context) error) error {
	return ErrIsolationLocked
}

// A toggle that never gets its turn, or loses to another writer each time, ends
// with a conflict that says the change was saved.
func TestAToggleThatNeverGetsThroughSaysItWasSaved(t *testing.T) {
	const refusal = "conflict: the change was saved, but the workspace's network isolation does not follow it yet, because other changes to it were being applied at the same time; it will within about a minute"
	for name, block := range map[string]func(*isolationHarness){
		"another replica holds the lock": func(h *isolationHarness) { h.r.Store = heldIsolationStore{h.st} },
		"every update conflicts": func(h *isolationHarness) {
			h.r.Client = interceptor.NewClient(h.cl.(client.WithWatch), interceptor.Funcs{
				Update: func(_ context.Context, _ client.WithWatch, obj client.Object, _ ...client.UpdateOption) error {
					return apierrors.NewConflict(networkingv1.Resource("networkpolicies"), obj.GetName(), errors.New("modified"))
				},
			})
		},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := newIsolationHarness(t)
				h.ensure(t)
				h.setIsolation("evm-a", true)
				block(h)
				began := time.Now()
				err := h.r.EnsureEnvironmentIsolation(context.Background(), h.tenant.ID)
				if !errors.Is(err, core.ErrConflict) || err.Error() != refusal {
					t.Errorf("the toggle = %v, want %q", err, refusal)
				}
				if took := time.Since(began); took > IsolationTurnWait {
					t.Errorf("answered after %s, want at most %s", took, IsolationTurnWait)
				}
			})
		})
	}
}

// w4/648: a converge over objects already in their desired shape issues no
// Update, so the periodic resync stops rewriting every object.
func TestUnchangedObjectsGetNoUpdate(t *testing.T) {
	h := newIsolationHarness(t)
	h.setIsolation("evm-a", true)
	h.ensure(t)
	h.ensure(t)
	for _, w := range slices.Concat(h.writes, h.others) {
		if strings.HasPrefix(w, "update ") {
			t.Errorf("an unchanged object must not be updated, got %q", w)
		}
	}
	// A drifted object still converges.
	np := h.policy(t, "allow-same-namespace")
	np.Spec.PodSelector = metav1.LabelSelector{}
	if err := h.cl.Update(context.Background(), np); err != nil {
		t.Fatal(err)
	}
	h.ensure(t)
	if !slices.Contains(h.writes, "update allow-same-namespace") {
		t.Errorf("a drifted policy must be updated, writes: %v", h.writes)
	}
}

func TestUnchangedIgnoresOnlyTheServerStampedNamespaceLabel(t *testing.T) {
	desired := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "tea-x", Labels: map[string]string{"a": "1"}}}
	stamped := desired.DeepCopy()
	stamped.Labels[corev1.LabelMetadataName] = "tea-x"
	stamped.Spec.Finalizers = []corev1.FinalizerName{corev1.FinalizerKubernetes}
	if !unchanged(stamped, desired) {
		t.Error("the API server's name label and finalizer must not count as drift")
	}
	extra := stamped.DeepCopy()
	extra.Labels["stale"] = "x"
	if unchanged(extra, desired) {
		t.Error("a label the desired shape drops is drift")
	}
	changed := stamped.DeepCopy()
	changed.Labels["a"] = "2"
	if unchanged(changed, desired) {
		t.Error("a changed managed label is drift")
	}
}
