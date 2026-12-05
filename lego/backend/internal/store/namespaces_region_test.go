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
	"strings"
	"testing"

	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w4/m712: a workspace's private network is split by region, as Render's is
// (render.com/docs/regions: "services in different regions can't communicate
// directly over a private network"). A pod's region is its
// app.bex.co/region label, or, when it carries none, the region a resource
// created without one is in: Render's default, oregon (w8/m784).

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

// effectivePodRegion is the network a pod is in when the unstamped ones are
// in defaultRegion's.
func effectivePodRegion(p regionPod, defaultRegion string) string {
	if p.region == "" {
		return defaultRegion
	}
	return p.region
}

// regionMatrix is every pod kind in no region, the default region, a region
// that was the default before w8/m784 (frankfurt) and one other, in no
// environment, an open one and two isolated ones.
func regionMatrix() []regionPod {
	var pods []regionPod
	for _, kind := range []string{"app", "keyvalue", "postgres"} {
		for _, region := range []string{"", resourcemeta.DefaultRegion, "frankfurt", "singapore"} {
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
// they are in the same region and in the same environment scope (the same
// isolated environment, or both outside every isolated one).
func sameNetwork(from, to regionPod, defaultRegion string, isolated map[string]bool) bool {
	scope := func(p regionPod) string {
		if isolated[p.env] {
			return p.env
		}
		return ""
	}
	return effectivePodRegion(from, defaultRegion) == effectivePodRegion(to, defaultRegion) && scope(from) == scope(to)
}

// TestPrivateNetworkIsSplitByRegionAndEnvironment checks every pair of the
// matrix against the rule, with unstamped pods in oregon's network.
func TestPrivateNetworkIsSplitByRegionAndEnvironment(t *testing.T) {
	bothConverges(t, testPrivateNetworkIsSplitByRegionAndEnvironment)
}

func testPrivateNetworkIsSplitByRegionAndEnvironment(t *testing.T, h *isolationHarness) {
	h.setIsolation("evm-open", false)
	h.setIsolation("evm-iso", true)
	h.setIsolation("evm-iso2", true)
	h.ensure(t)
	isolated := map[string]bool{"evm-iso": true, "evm-iso2": true}
	for _, pair := range regionPairs() {
		from, to := pair[0], pair[1]
		want := sameNetwork(from, to, "oregon", isolated)
		if got := h.reachable(t, from.labels(), to.labels()); got != want {
			t.Errorf("%v -> %v reachable = %v, want %v", from, to, got, want)
		}
	}
}

// The definition of done's own pairs, by name (w4/m712, w8/m784).
func TestUnstampedResourcesShareOregonsPrivateNetwork(t *testing.T) {
	h := newIsolationHarness(t)
	h.ensure(t)
	for _, pair := range []struct {
		what     string
		from, to regionPod
		want     bool
	}{
		{"an unstamped service to the CLI's default (oregon) Key Value", regionPod{"app", "", ""}, regionPod{"keyvalue", "oregon", ""}, true},
		{"an oregon service to an unstamped Key Value", regionPod{"app", "oregon", ""}, regionPod{"keyvalue", "", ""}, true},
		{"an unstamped service to an unstamped Postgres", regionPod{"app", "", ""}, regionPod{"postgres", "", ""}, true},
		{"an unstamped service to a frankfurt Key Value", regionPod{"app", "", ""}, regionPod{"keyvalue", "frankfurt", ""}, false},
		{"a frankfurt service to an unstamped Postgres", regionPod{"app", "frankfurt", ""}, regionPod{"postgres", "", ""}, false},
		{"a frankfurt service to a frankfurt Key Value", regionPod{"app", "frankfurt", ""}, regionPod{"keyvalue", "frankfurt", ""}, true},
		{"two frankfurt services", regionPod{"app", "frankfurt", ""}, regionPod{"app", "frankfurt", ""}, true},
		{"an oregon service to a frankfurt service", regionPod{"app", "oregon", ""}, regionPod{"app", "frankfurt", ""}, false},
		{"an oregon service to a frankfurt Postgres", regionPod{"app", "oregon", ""}, regionPod{"postgres", "frankfurt", ""}, false},
		{"two oregon services", regionPod{"app", "oregon", ""}, regionPod{"app", "oregon", ""}, true},
	} {
		if got := h.reachable(t, pair.from.labels(), pair.to.labels()); got != pair.want {
			t.Errorf("%s: reachable = %v, want %v", pair.what, got, pair.want)
		}
	}
	if np := h.policy(t, regionAllowName("frankfurt")); np == nil {
		t.Errorf("frankfurt must have its own %s", regionAllowName("frankfurt"))
	}
	if np := h.policy(t, regionAllowName(resourcemeta.DefaultRegion)); np != nil {
		t.Errorf("the default region shares allow-same-namespace, but %s exists", np.Name)
	}
}

// Every Render region has its network from the start, whatever the
// workspace's resources: a service's first pod in a new region must not wait
// for a resync to reach its own region's datastore.
func TestEveryRenderRegionHasItsPrivateNetwork(t *testing.T) {
	h := newIsolationHarness(t)
	h.setIsolation("evm-iso", true)
	h.ensure(t)
	for _, region := range resourcemeta.RenderRegions {
		for _, env := range []string{"", "evm-iso"} {
			pod := regionPod{"app", region, env}
			if !h.reachable(t, pod.labels(), regionPod{"keyvalue", region, env}.labels()) {
				t.Errorf("%v cannot reach its own region's Key Value", pod)
			}
		}
	}
}

// preRegionPolicies is the private network as bex-api wrote it before the
// split (w4/m342): one allow-same-namespace outside the isolated
// environments, and one isolate-<env> per isolated environment, neither
// naming a region.
func preRegionPolicies(namespace string, isolated []string) []*networkingv1.NetworkPolicy {
	ordinary := metav1.LabelSelector{MatchExpressions: []metav1.LabelSelectorRequirement{{
		Key: core.LabelEnvironment, Operator: metav1.LabelSelectorOpNotIn, Values: isolated,
	}}}
	policies := []*networkingv1.NetworkPolicy{privateNetworkPolicy(npMeta(namespace, "allow-same-namespace"), ordinary)}
	for _, env := range isolated {
		meta := npMeta(namespace, "isolate-"+env)
		meta.Labels[isolatedEnvironmentLabel] = env
		policies = append(policies, privateNetworkPolicy(meta, metav1.LabelSelector{MatchLabels: map[string]string{core.LabelEnvironment: env}}))
	}
	return policies
}

// frankfurtDefaultPolicies is the private network as w4/m712 wrote it on
// production, where unstamped pods were in BEX_REGION's alias, frankfurt:
// each other region's allow-same-region-<region> and isolate-<env>-<region>,
// then allow-same-namespace and isolate-<env> for frankfurt and the
// unstamped pods.
func frankfurtDefaultPolicies(namespace string, isolated []string) []*networkingv1.NetworkPolicy {
	var others []string
	var policies []*networkingv1.NetworkPolicy
	scope := func(name string, member metav1.LabelSelectorRequirement) {
		var outside []metav1.LabelSelectorRequirement
		if len(isolated) > 0 {
			outside = []metav1.LabelSelectorRequirement{{Key: core.LabelEnvironment, Operator: metav1.LabelSelectorOpNotIn, Values: isolated}}
		}
		policies = append(policies, privateNetworkPolicy(npMeta(namespace, "allow-same-"+name), metav1.LabelSelector{
			MatchExpressions: append(outside, member),
		}))
		suffix := strings.TrimPrefix(strings.TrimPrefix(name, "namespace"), "region")
		for _, env := range isolated {
			meta := npMeta(namespace, "isolate-"+env+suffix)
			meta.Labels[isolatedEnvironmentLabel] = env
			policies = append(policies, privateNetworkPolicy(meta, metav1.LabelSelector{
				MatchLabels:      map[string]string{core.LabelEnvironment: env},
				MatchExpressions: []metav1.LabelSelectorRequirement{member},
			}))
		}
	}
	for _, r := range resourcemeta.RenderRegions {
		if r == "frankfurt" {
			continue
		}
		others = append(others, r)
		scope("region-"+r, metav1.LabelSelectorRequirement{Key: appv1alpha1.LabelRegion, Operator: metav1.LabelSelectorOpIn, Values: []string{r}})
	}
	scope("namespace", metav1.LabelSelectorRequirement{Key: appv1alpha1.LabelRegion, Operator: metav1.LabelSelectorOpNotIn, Values: others})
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
		if _, boundary := np.Labels[isolatedEnvironmentLabel]; boundary || np.Name == "allow-same-namespace" || strings.HasPrefix(np.Name, "allow-same-region-") {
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

// Converging from the policies production ran before the split never drops
// a same-region path, between any two writes: the region unstamped resources
// are in keeps its policies' names, so allow-same-namespace and
// isolate-<env> only narrow away from pods of other regions, and each other
// region's policy is written before they do. Pods the operator already
// labelled (it ships in the same image) keep their path too.
func TestConvergingFromThePreRegionPoliciesDropsNoSameRegionPath(t *testing.T) {
	h := newIsolationHarness(t)
	h.setIsolation("evm-iso", true)
	h.ensure(t)
	h.replacePrivateNetwork(t, preRegionPolicies(WorkspaceNamespace(h.tenant.ID), []string{"evm-iso"}))
	samePairs := [][2]regionPod{
		{{"app", "", ""}, {"postgres", "", ""}},
		{{"app", "", "evm-open"}, {"keyvalue", "", ""}},
		{{"app", "", "evm-iso"}, {"keyvalue", "", "evm-iso"}},
		{{"app", "oregon", ""}, {"keyvalue", "", ""}},
		{{"app", "frankfurt", ""}, {"keyvalue", "frankfurt", ""}},
		{{"app", "frankfurt", "evm-iso"}, {"postgres", "frankfurt", "evm-iso"}},
	}
	check := func(when string) {
		for _, pair := range samePairs {
			if !h.reachable(t, pair[0].labels(), pair[1].labels()) {
				t.Errorf("%s: %v lost its path to %v", when, pair[0], pair[1])
			}
		}
	}
	check("before the converge")
	h.afterWrite = func() { check("after " + h.writes[len(h.writes)-1]) }
	h.ensure(t)
	h.afterWrite = nil
	if h.reachable(t, regionPod{"app", "frankfurt", ""}.labels(), regionPod{"keyvalue", "", ""}.labels()) {
		t.Error("after the converge a frankfurt pod must not reach an unstamped (oregon) one")
	}
	for _, w := range h.writes {
		if w == "delete allow-same-namespace" || w == "delete isolate-evm-iso" {
			t.Errorf("the converge must keep the existing policies, not replace them: %v", h.writes)
		}
	}
}

// w8/m784: converging from the policies production ran while unstamped pods
// were frankfurt's (w4/m712 with BEX_REGION's alias) to oregon's. Every pair
// that is in one network before and after keeps a path between any two
// writes, on either converge: frankfurt's own allow and boundaries are
// written before allow-same-namespace and isolate-<env> narrow away from
// frankfurt's pods, and oregon's old ones go only after those widened to
// oregon's. Afterwards the unstamped pods are oregon's, and frankfurt's their
// own.
func TestConvergingFromTheFrankfurtDefaultDropsNoSharedPath(t *testing.T) {
	bothConverges(t, testConvergingFromTheFrankfurtDefaultDropsNoSharedPath)
}

func testConvergingFromTheFrankfurtDefaultDropsNoSharedPath(t *testing.T, h *isolationHarness) {
	h.setIsolation("evm-open", false)
	h.setIsolation("evm-iso", true)
	h.setIsolation("evm-iso2", true)
	isolated := map[string]bool{"evm-iso": true, "evm-iso2": true}
	h.ensure(t)
	h.replacePrivateNetwork(t, frankfurtDefaultPolicies(WorkspaceNamespace(h.tenant.ID), []string{"evm-iso", "evm-iso2"}))
	var kept [][2]regionPod
	for _, pair := range regionPairs() {
		before := sameNetwork(pair[0], pair[1], "frankfurt", isolated)
		if got := h.reachable(t, pair[0].labels(), pair[1].labels()); got != before {
			t.Fatalf("the frankfurt-default fixture: %v -> %v reachable = %v, want %v", pair[0], pair[1], got, before)
		}
		if before && sameNetwork(pair[0], pair[1], "oregon", isolated) {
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
		want := sameNetwork(pair[0], pair[1], "oregon", isolated)
		if got := h.reachable(t, pair[0].labels(), pair[1].labels()); got != want {
			t.Errorf("after the converge: %v -> %v reachable = %v, want %v", pair[0], pair[1], got, want)
		}
	}
	// The policy-only converge leaves oregon's old allow to the next full one;
	// meanwhile it admits nothing allow-same-namespace does not.
	if strings.HasSuffix(t.Name(), "/EnsureWorkspace") {
		if np := h.policy(t, regionAllowName("oregon")); np != nil {
			t.Errorf("the full converge must prune %s once allow-same-namespace admits oregon's pods", np.Name)
		}
	}
	for _, w := range h.writes {
		if w == "delete allow-same-namespace" || strings.HasPrefix(w, "delete isolate-evm-iso") && !strings.HasSuffix(w, "-oregon") {
			t.Errorf("the converge must rewrite the policies it keeps, not delete them: %v", h.writes)
		}
	}
}
