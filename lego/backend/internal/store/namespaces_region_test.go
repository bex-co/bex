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
	"fmt"
	"slices"
	"strings"
	"testing"

	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w10/m1020: a region partitions nothing. Every resource runs in bex's one
// data center (fsn1, Falkenstein), so a workspace has one private network per
// environment scope whatever Render region its resources name: the pods
// outside every isolated environment share allow-same-namespace, and each
// isolated environment's pods share its isolate-<env>. From w4/m712 until then
// each network was split by region (allow-same-region-<region> and
// isolate-<env>-<region>, with pods that carry no app.bex.co/region label in
// the default region's); a converge replaces that split without dropping a
// path.

// regionPod is one pod of the matrix: its kind (an App's instance, a Key
// Value's or a Postgres's), its region label ("" for a resource created
// without one) and its environment ("" for none).
type regionPod struct {
	kind, region, env string
}

func (p regionPod) labels() map[string]string {
	labels := map[string]string{core.LabelWorkspace: "tea-acme"}
	switch p.kind {
	case "app":
		labels["bex.co/app"] = "srv-a"
	case "keyvalue":
		labels[appv1alpha1.LabelKeyValue] = "red-a"
	case "postgres":
		labels[core.PodLabelCNPGCluster] = "dpg-a"
	}
	if p.region != "" {
		labels[appv1alpha1.LabelRegion] = p.region
	}
	if p.env != "" {
		labels[core.LabelEnvironment] = p.env
	}
	return labels
}

func (p regionPod) String() string {
	region := p.region
	if region == "" {
		region = "unstamped"
	}
	env := p.env
	if env == "" {
		env = "no environment"
	}
	return fmt.Sprintf("%s (%s, %s)", p.kind, region, env)
}

// matrixRegions are the regions a matrix pod names: none, oregon (what an
// unstamped resource reads back), frankfurt (what a new one that names none
// reads back since w10/m1020) and one other.
var matrixRegions = []string{"", "oregon", "frankfurt", "singapore"}

// regionMatrix is every pod kind in each of matrixRegions, in no environment,
// an open one and two isolated ones.
func regionMatrix() []regionPod {
	var pods []regionPod
	for _, kind := range []string{"app", "keyvalue", "postgres"} {
		for _, region := range matrixRegions {
			for _, env := range []string{"", "evm-open", "evm-iso", "evm-iso2"} {
				pods = append(pods, regionPod{kind, region, env})
			}
		}
	}
	return pods
}

// regionPairs is every pair of the matrix a service starts: a datastore only
// answers.
func regionPairs() [][2]regionPod {
	var pairs [][2]regionPod
	for _, from := range regionMatrix() {
		if from.kind != "app" {
			continue
		}
		for _, to := range regionMatrix() {
			pairs = append(pairs, [2]regionPod{from, to})
		}
	}
	return pairs
}

// sameNetwork is the rule: two pods reach each other privately exactly when
// they are in the same environment scope (the same isolated environment, or
// both outside every isolated one), whatever their regions.
func sameNetwork(from, to regionPod, isolated map[string]bool) bool {
	scope := func(p regionPod) string {
		if isolated[p.env] {
			return p.env
		}
		return ""
	}
	return scope(from) == scope(to)
}

// splitNetwork is the rule from w4/m712 until w10/m1020: also the same region,
// with unstamped pods in defaultRegion's.
func splitNetwork(from, to regionPod, defaultRegion string, isolated map[string]bool) bool {
	region := func(p regionPod) string {
		if p.region == "" {
			return defaultRegion
		}
		return p.region
	}
	return region(from) == region(to) && sameNetwork(from, to, isolated)
}

// TestPrivateNetworkIsOnePerEnvironmentWhateverTheRegion checks every pair of
// the matrix against the rule.
func TestPrivateNetworkIsOnePerEnvironmentWhateverTheRegion(t *testing.T) {
	bothConverges(t, testPrivateNetworkIsOnePerEnvironmentWhateverTheRegion)
}

func testPrivateNetworkIsOnePerEnvironmentWhateverTheRegion(t *testing.T, h *isolationHarness) {
	h.setIsolation("evm-open", false)
	h.setIsolation("evm-iso", true)
	h.setIsolation("evm-iso2", true)
	h.ensure(t)
	isolated := map[string]bool{"evm-iso": true, "evm-iso2": true}
	for _, pair := range regionPairs() {
		from, to := pair[0], pair[1]
		want := sameNetwork(from, to, isolated)
		if got := h.reachable(t, from.labels(), to.labels()); got != want {
			t.Errorf("%v -> %v reachable = %v, want %v", from, to, got, want)
		}
	}
}

// The milestone's own pairs, by name, on the policies a converge writes: one
// allow-same-namespace selects an oregon and a frankfurt pod of an open
// environment alike, so it admits them to each other, and two isolated
// environments' pods are each only in their own isolate-<env>.
func TestAnOregonServiceReachesAFrankfurtKeyValue(t *testing.T) {
	h := newIsolationHarness(t)
	h.setIsolation("evm-open", false)
	h.setIsolation("evm-iso", true)
	h.setIsolation("evm-iso2", true)
	h.ensure(t)
	oregonApp, frankfurtKV := regionPod{"app", "oregon", "evm-open"}, regionPod{"keyvalue", "frankfurt", "evm-open"}
	isoOregon, isoFrankfurt := regionPod{"app", "oregon", "evm-iso"}, regionPod{"postgres", "frankfurt", "evm-iso"}
	iso2Oregon, iso2Frankfurt := regionPod{"app", "oregon", "evm-iso2"}, regionPod{"keyvalue", "frankfurt", "evm-iso2"}

	allow := h.policy(t, "allow-same-namespace")
	for _, pair := range [][2]regionPod{{oregonApp, frankfurtKV}, {frankfurtKV, oregonApp}} {
		if !admits(t, allow, pair[0].labels(), pair[1].labels()) {
			t.Errorf("allow-same-namespace must admit %v to %v: %+v", pair[0], pair[1], allow.Spec)
		}
	}
	for _, pod := range []regionPod{isoOregon, isoFrankfurt, iso2Oregon, iso2Frankfurt} {
		if selects(t, allow.Spec.PodSelector, pod.labels()) {
			t.Errorf("allow-same-namespace must not select the isolated %v", pod)
		}
	}
	for env, own := range map[string][2]regionPod{"evm-iso": {isoOregon, isoFrankfurt}, "evm-iso2": {iso2Oregon, iso2Frankfurt}} {
		boundary := h.policy(t, "isolate-"+env)
		if !admits(t, boundary, own[0].labels(), own[1].labels()) || !admits(t, boundary, own[1].labels(), own[0].labels()) {
			t.Errorf("isolate-%s must admit its own oregon and frankfurt pods to each other: %+v", env, boundary.Spec)
		}
	}
	for _, pair := range []struct {
		what     string
		from, to regionPod
		want     bool
	}{
		{"an oregon service to a frankfurt Key Value", oregonApp, frankfurtKV, true},
		{"an unstamped service to a frankfurt Postgres", regionPod{"app", "", ""}, regionPod{"postgres", "frankfurt", ""}, true},
		{"a frankfurt service to an unstamped Key Value", regionPod{"app", "frankfurt", ""}, regionPod{"keyvalue", "", ""}, true},
		{"a singapore service to an oregon Postgres", regionPod{"app", "singapore", "evm-open"}, regionPod{"postgres", "oregon", ""}, true},
		{"an isolated environment's oregon service to its frankfurt Postgres", isoOregon, isoFrankfurt, true},
		{"an isolated oregon service to another isolated environment's oregon Key Value", isoOregon, regionPod{"keyvalue", "oregon", "evm-iso2"}, false},
		{"an isolated service to another isolated environment's frankfurt Key Value", isoOregon, iso2Frankfurt, false},
		{"an isolated service to an open environment's Key Value", isoOregon, frankfurtKV, false},
		{"an open service to an isolated environment's Postgres", oregonApp, isoFrankfurt, false},
	} {
		if got := h.reachable(t, pair.from.labels(), pair.to.labels()); got != pair.want {
			t.Errorf("%s: reachable = %v, want %v", pair.what, got, pair.want)
		}
	}
}

// No private-network policy selects a pod by its region, so it is metadata
// only, and a converge writes no per-region policy.
func TestNoPolicySelectsTheRegion(t *testing.T) {
	h := newIsolationHarness(t)
	h.setIsolation("evm-iso", true)
	h.ensure(t)
	var list networkingv1.NetworkPolicyList
	if err := h.cl.List(context.Background(), &list); err != nil {
		t.Fatal(err)
	}
	for i := range list.Items {
		np := &list.Items[i]
		if isRegionAllow(np) || strings.HasPrefix(np.Name, "isolate-evm-iso-") {
			t.Errorf("a converge must write no per-region policy, wrote %s", np.Name)
		}
		selectors := []metav1.LabelSelector{np.Spec.PodSelector}
		for _, rule := range np.Spec.Ingress {
			for _, peer := range rule.From {
				if peer.PodSelector != nil {
					selectors = append(selectors, *peer.PodSelector)
				}
			}
		}
		for _, rule := range np.Spec.Egress {
			for _, peer := range rule.To {
				if peer.PodSelector != nil {
					selectors = append(selectors, *peer.PodSelector)
				}
			}
		}
		for _, sel := range selectors {
			_, labelled := sel.MatchLabels[appv1alpha1.LabelRegion]
			if labelled || slices.ContainsFunc(sel.MatchExpressions, func(req metav1.LabelSelectorRequirement) bool {
				return req.Key == appv1alpha1.LabelRegion
			}) {
				t.Errorf("%s selects pods by %s: %+v", np.Name, appv1alpha1.LabelRegion, sel)
			}
		}
	}
}

// perRegionPolicies is the private network as bex-api wrote it from w4/m712
// until w10/m1020, with unstamped pods in defaultRegion's network (frankfurt
// until w8/m784, oregon since): each other region's allow-same-region-<region>
// and isolate-<env>-<region>, then allow-same-namespace and isolate-<env> for
// defaultRegion and the unstamped pods.
func perRegionPolicies(namespace string, isolated []string, defaultRegion string) []*networkingv1.NetworkPolicy {
	var others []string
	var policies []*networkingv1.NetworkPolicy
	scope := func(allow, suffix string, member metav1.LabelSelectorRequirement) {
		var outside []metav1.LabelSelectorRequirement
		if len(isolated) > 0 {
			outside = []metav1.LabelSelectorRequirement{{Key: core.LabelEnvironment, Operator: metav1.LabelSelectorOpNotIn, Values: isolated}}
		}
		policies = append(policies, privateNetworkPolicy(npMeta(namespace, allow), metav1.LabelSelector{
			MatchExpressions: append(outside, member),
		}))
		for _, env := range isolated {
			meta := npMeta(namespace, "isolate-"+env+suffix)
			meta.Labels[isolatedEnvironmentLabel] = env
			policies = append(policies, privateNetworkPolicy(meta, metav1.LabelSelector{
				MatchLabels:      map[string]string{core.LabelEnvironment: env},
				MatchExpressions: []metav1.LabelSelectorRequirement{member},
			}))
		}
	}
	for _, r := range []string{"frankfurt", "ohio", "oregon", "singapore", "virginia"} {
		if r == defaultRegion {
			continue
		}
		others = append(others, r)
		scope(regionAllowPrefix+r, "-"+r, metav1.LabelSelectorRequirement{Key: appv1alpha1.LabelRegion, Operator: metav1.LabelSelectorOpIn, Values: []string{r}})
	}
	scope("allow-same-namespace", "", metav1.LabelSelectorRequirement{Key: appv1alpha1.LabelRegion, Operator: metav1.LabelSelectorOpNotIn, Values: others})
	return policies
}

// replacePrivateNetwork swaps the harness namespace's private-network policies
// for policies, leaving the rest of what the converge wrote.
func (h *isolationHarness) replacePrivateNetwork(t *testing.T, policies []*networkingv1.NetworkPolicy) {
	t.Helper()
	var current networkingv1.NetworkPolicyList
	if err := h.cl.List(context.Background(), &current); err != nil {
		t.Fatal(err)
	}
	for i := range current.Items {
		np := &current.Items[i]
		if isBoundary(np) || np.Name == "allow-same-namespace" || isRegionAllow(np) {
			if err := h.cl.Delete(context.Background(), np); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, np := range policies {
		if err := h.cl.Create(context.Background(), np); err != nil {
			t.Fatal(err)
		}
	}
}

// remainingSplit names the per-region policies left in the harness namespace.
func (h *isolationHarness) remainingSplit(t *testing.T) []string {
	t.Helper()
	var list networkingv1.NetworkPolicyList
	if err := h.cl.List(context.Background(), &list, client.MatchingLabels{LabelManagedBy: ManagedByValue}); err != nil {
		t.Fatal(err)
	}
	var names []string
	for i := range list.Items {
		np := &list.Items[i]
		if isRegionAllow(np) || strings.HasPrefix(np.Name, "isolate-") && np.Name != "isolate-"+np.Labels[isolatedEnvironmentLabel] {
			names = append(names, np.Name)
		}
	}
	return names
}

// Converging from the per-region network production ran (oregon's default,
// w8/m784, or frankfurt's, w4/m712, for a namespace no converge reached
// since) to one network per environment never drops a path, between any two
// writes, on either converge: allow-same-namespace and isolate-<env> are
// rewritten to admit every region's pods before any per-region policy is
// deleted. Afterwards no per-region policy remains, and a tenant's own policy
// of the same name prefix is untouched.
func TestConvergingFromThePerRegionNetworkDropsNoPath(t *testing.T) {
	for _, defaultRegion := range []string{"oregon", "frankfurt"} {
		t.Run(defaultRegion, func(t *testing.T) {
			bothConverges(t, func(t *testing.T, h *isolationHarness) {
				testConvergingFromThePerRegionNetworkDropsNoPath(t, h, defaultRegion)
			})
		})
	}
}

func testConvergingFromThePerRegionNetworkDropsNoPath(t *testing.T, h *isolationHarness, defaultRegion string) {
	h.setIsolation("evm-open", false)
	h.setIsolation("evm-iso", true)
	h.setIsolation("evm-iso2", true)
	isolated := map[string]bool{"evm-iso": true, "evm-iso2": true}
	h.ensure(t)
	ns := WorkspaceNamespace(h.tenant.ID)
	h.replacePrivateNetwork(t, perRegionPolicies(ns, []string{"evm-iso", "evm-iso2"}, defaultRegion))
	tenants := &networkingv1.NetworkPolicy{ObjectMeta: metav1.ObjectMeta{Name: regionAllowPrefix + "tenant", Namespace: ns}}
	if err := h.cl.Create(context.Background(), tenants); err != nil {
		t.Fatal(err)
	}
	var kept [][2]regionPod
	for _, pair := range regionPairs() {
		before := splitNetwork(pair[0], pair[1], defaultRegion, isolated)
		if got := h.reachable(t, pair[0].labels(), pair[1].labels()); got != before {
			t.Fatalf("the per-region fixture: %v -> %v reachable = %v, want %v", pair[0], pair[1], got, before)
		}
		if before {
			kept = append(kept, pair)
		}
	}
	h.afterWrite = func() {
		for _, pair := range kept {
			if !h.reachable(t, pair[0].labels(), pair[1].labels()) {
				t.Errorf("after %s: %v lost its path to %v", h.writes[len(h.writes)-1], pair[0], pair[1])
			}
		}
	}
	h.ensure(t)
	h.afterWrite = nil
	for _, pair := range regionPairs() {
		want := sameNetwork(pair[0], pair[1], isolated)
		if got := h.reachable(t, pair[0].labels(), pair[1].labels()); got != want {
			t.Errorf("after the converge: %v -> %v reachable = %v, want %v", pair[0], pair[1], got, want)
		}
	}
	if left := h.remainingSplit(t); len(left) != 0 {
		t.Errorf("the converge must delete every per-region policy, left %v (writes %v)", left, h.writes)
	}
	if h.policy(t, tenants.Name) == nil {
		t.Errorf("a tenant's own %s must not be pruned", tenants.Name)
	}
	// The order the no-drop guarantee rests on: the merged allow and each
	// isolated environment's merged boundary are written before the first
	// per-region policy is deleted, and the policies kept are rewritten.
	firstDelete := slices.IndexFunc(h.writes, func(w string) bool {
		return strings.HasPrefix(w, "delete "+regionAllowPrefix) || strings.HasPrefix(w, "delete isolate-")
	})
	if firstDelete < 0 {
		t.Fatalf("the converge deleted no per-region policy, writes %v", h.writes)
	}
	for _, merged := range []string{"update allow-same-namespace", "update isolate-evm-iso", "update isolate-evm-iso2"} {
		if i := slices.Index(h.writes, merged); i < 0 || i > firstDelete {
			t.Errorf("%q must come before the first per-region delete, writes %v", merged, h.writes)
		}
	}
	for _, w := range h.writes {
		if w == "delete allow-same-namespace" || w == "delete isolate-evm-iso" || w == "delete isolate-evm-iso2" {
			t.Errorf("the converge must rewrite the policies it keeps, not delete them: %v", h.writes)
		}
	}
}

// A per-region allow written while an environment was open still admits that
// environment's pods of its region to the rest. When the environment is
// isolated, the converge — the toggle's own included — deletes it, or the
// isolation would not hold for those pods until the next full resync.
func TestAStaleRegionAllowDoesNotOutliveANewIsolation(t *testing.T) {
	bothConverges(t, testAStaleRegionAllowDoesNotOutliveANewIsolation)
}

func testAStaleRegionAllowDoesNotOutliveANewIsolation(t *testing.T, h *isolationHarness) {
	h.setIsolation("evm-open", false)
	h.setIsolation("evm-iso", false)
	h.ensure(t)
	h.replacePrivateNetwork(t, perRegionPolicies(WorkspaceNamespace(h.tenant.ID), nil, "oregon"))
	open, iso := regionPod{"app", "frankfurt", "evm-open"}, regionPod{"keyvalue", "frankfurt", "evm-iso"}
	if !h.reachable(t, open.labels(), iso.labels()) {
		t.Fatalf("the fixture: %v must reach %v before the isolation", open, iso)
	}
	h.setIsolation("evm-iso", true)
	h.ensure(t)
	if h.reachable(t, open.labels(), iso.labels()) || h.reachable(t, iso.labels(), open.labels()) {
		t.Errorf("an isolated environment's frankfurt pod must be refused to an open one, writes %v", h.writes)
	}
	if !h.reachable(t, iso.labels(), regionPod{"app", "oregon", "evm-iso"}.labels()) {
		t.Error("the isolated environment's own pods must reach each other whatever their region")
	}
	if left := h.remainingSplit(t); len(left) != 0 {
		t.Errorf("the converge must delete every per-region policy, left %v", left)
	}
}
