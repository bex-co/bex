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
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

type fakeWorkspaceRules struct {
	rows  map[string][]IPAllowListEntry
	reads int
}

func (f *fakeWorkspaceRules) WorkspaceIPAllowList(_ context.Context, id string) ([]IPAllowListEntry, bool, error) {
	f.reads++
	if id == "tea-broken" {
		return nil, false, errors.New("db down")
	}
	entries, ok := f.rows[id]
	return entries, ok, nil
}

// w9/m388: no row is no layer; a saved list projects its CIDRs; a saved empty
// list projects the deny-all placeholder.
func TestWorkspaceIPLayer(t *testing.T) {
	rules := &fakeWorkspaceRules{rows: map[string][]IPAllowListEntry{
		"tea-office": {{CIDRBlock: "203.0.113.0/24", Description: "office"}},
		"tea-deny":   {},
	}}
	b := &Base{WorkspaceIPRules: rules}
	ctx := context.Background()
	for _, tc := range []struct {
		ws   string
		want []string
	}{
		{"tea-unset", nil},
		{"tea-office", []string{"203.0.113.0/24"}},
		{"tea-deny", []string{DenyAllCIDR}},
		{"", nil},
		{DefaultTenant, nil},
	} {
		got, err := b.WorkspaceIPLayer(ctx, tc.ws)
		if err != nil || !slices.Equal(got, tc.want) || (tc.want == nil) != (got == nil) {
			t.Errorf("WorkspaceIPLayer(%q) = %#v, %v; want %#v", tc.ws, got, err, tc.want)
		}
	}
	if _, err := b.WorkspaceIPLayer(ctx, "tea-broken"); err == nil {
		t.Error("a failed read must fail the create, not create it outside its rules")
	}
	if got, err := (&Base{}).WorkspaceIPLayer(ctx, "tea-office"); got != nil || err != nil {
		t.Errorf("store off = %v, %v; want no layer", got, err)
	}
	// A Blueprint stack reads its workspace's layer once: the memo answers
	// every create in that workspace, and only that workspace.
	memo, err := b.WithWorkspaceIPLayer(ctx, "tea-office")
	if err != nil {
		t.Fatal(err)
	}
	reads := rules.reads
	for range 3 {
		if got, err := b.WorkspaceIPLayer(memo, "tea-office"); err != nil || !slices.Equal(got, []string{"203.0.113.0/24"}) {
			t.Fatalf("memoized layer = %v, %v", got, err)
		}
	}
	if rules.reads != reads {
		t.Fatalf("the memo re-read the rules %d times", rules.reads-reads)
	}
	if got, _ := b.WorkspaceIPLayer(memo, "tea-deny"); !slices.Equal(got, []string{DenyAllCIDR}) || rules.reads != reads+1 {
		t.Fatalf("another workspace answered from the memo: %v", got)
	}
	if _, err := b.WithWorkspaceIPLayer(ctx, "tea-broken"); err == nil {
		t.Fatal("a failed read must fail the stack")
	}
}

// The plan gate: Scale and Enterprise may restrict; below Scale a new
// restriction is the coded refusal, while allow-all and the stored list pass.
func TestRequireWorkspaceInboundIPRules(t *testing.T) {
	plans := map[string]string{"tea-hobby": "hobby", "tea-pro": "pro", "tea-scale": "scale", "tea-ent": "enterprise"}
	b := &Base{Plans: WorkspacePlanFunc(func(_ context.Context, id string) (string, error) { return plans[id], nil })}
	ctx := context.Background()
	office := []IPAllowListEntry{{CIDRBlock: "203.0.113.0/24"}}
	stored := []IPAllowListEntry{{CIDRBlock: "198.51.100.0/24"}}
	for ws := range plans {
		allowed := ws == "tea-scale" || ws == "tea-ent"
		for _, next := range [][]IPAllowListEntry{office, {}} {
			err := b.RequireWorkspaceInboundIPRules(ctx, ws, next, stored)
			var coded *CodedError
			if allowed && err != nil {
				t.Errorf("%s restricting: %v", ws, err)
			}
			if !allowed && (!errors.As(err, &coded) || coded.Code != PlanFeatureRequiredCode || coded.Params["feature"] != "inboundIPRules" || coded.Params["field"] != "ipAllowList") {
				t.Errorf("%s restricting: want the coded plan refusal, got %v", ws, err)
			}
		}
		if err := b.RequireWorkspaceInboundIPRules(ctx, ws, DefaultEnvironmentAllowList(), stored); err != nil {
			t.Errorf("%s allow-all: %v", ws, err)
		}
		if err := b.RequireWorkspaceInboundIPRules(ctx, ws, stored, stored); err != nil {
			t.Errorf("%s re-sending the stored list: %v", ws, err)
		}
	}
}

// w34-routine/637: a resource stamped with rules read before enforces the ones
// saved by the time the call returns, also when they change again while it is
// written, or another call writes it.
func TestSettleWorkspaceIPLayer(t *testing.T) {
	office, vpn := []IPAllowListEntry{{CIDRBlock: "203.0.113.0/24"}}, []IPAllowListEntry{{CIDRBlock: "198.51.100.0/24"}}
	// Another call writes the App just before this one does.
	other := func(change func(a *appv1alpha1.App)) func(*testing.T, client.Client, client.ObjectKey, *fakeWorkspaceRules) {
		return func(t *testing.T, cl client.Client, key client.ObjectKey, _ *fakeWorkspaceRules) {
			var a appv1alpha1.App
			if err := cl.Get(t.Context(), key, &a); err != nil {
				t.Fatal(err)
			}
			change(&a)
			if err := cl.Update(t.Context(), &a); err != nil {
				t.Fatal(err)
			}
		}
	}
	for name, tc := range map[string]struct {
		app            appv1alpha1.AppSpec
		rules          []IPAllowListEntry
		onPatch        func(*testing.T, client.Client, client.ObjectKey, *fakeWorkspaceRules)
		want           []string
		changed        bool
		reads, patches int
	}{
		"with the saved rules": {
			app: appv1alpha1.AppSpec{WorkspaceIPAllowList: []string{"203.0.113.0/24"}}, rules: office,
			want: []string{"203.0.113.0/24"}, reads: 1,
		},
		"with none where everyone is admitted": {rules: DefaultEnvironmentAllowList(), reads: 1},
		"with older ones": {
			app: appv1alpha1.AppSpec{WorkspaceIPAllowList: []string{"203.0.113.0/24"}}, rules: vpn,
			want: []string{"198.51.100.0/24"}, changed: true, reads: 2, patches: 1,
		},
		"with none": {rules: vpn, want: []string{"198.51.100.0/24"}, changed: true, reads: 2, patches: 1},
		"saved again while it is written": {
			rules: vpn,
			onPatch: func(_ *testing.T, _ client.Client, _ client.ObjectKey, rules *fakeWorkspaceRules) {
				rules.rows["tea-a"] = office
			},
			want: []string{"203.0.113.0/24"}, changed: true, reads: 3, patches: 3,
		},
		"scaled by another call": {
			rules: vpn, onPatch: other(func(a *appv1alpha1.App) { a.Spec.Replicas = 3 }),
			want: []string{"198.51.100.0/24"}, changed: true, reads: 2, patches: 2,
		},
		"given them by another call": {
			rules: vpn, onPatch: other(func(a *appv1alpha1.App) { a.Spec.WorkspaceIPAllowList = []string{"198.51.100.0/24"} }),
			want: []string{"198.51.100.0/24"}, reads: 2, patches: 1,
		},
		"of a private service": {app: appv1alpha1.AppSpec{Type: appv1alpha1.TypePrivateService}, rules: vpn},
	} {
		t.Run(name, func(t *testing.T) {
			rules := &fakeWorkspaceRules{rows: map[string][]IPAllowListEntry{"tea-a": tc.rules}}
			a := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "tea-a", Labels: TenantLabels("tea-a")}, Spec: tc.app}
			key := client.ObjectKeyFromObject(a)
			plain := fakeAppClient(a)
			cl := &countingClient{Client: plain, beforeFirstPatch: map[string]func(){"web": func() {
				if tc.onPatch != nil {
					tc.onPatch(t, plain, key, rules)
				}
			}}}
			if err := plain.Get(t.Context(), key, a); err != nil {
				t.Fatal(err)
			}
			before := a.DeepCopy()
			changed, err := SettleWorkspaceIPLayer(t.Context(), cl, rules, a)
			if err != nil || changed != tc.changed {
				t.Errorf("changed = %v, %v; want %v", changed, err, tc.changed)
			}
			if !reflect.DeepEqual(a, before) {
				t.Errorf("the caller's App became %+v", a)
			}
			var got appv1alpha1.App
			if err := plain.Get(t.Context(), key, &got); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got.Spec.WorkspaceIPAllowList, tc.want) {
				t.Errorf("enforces %v, want %v", got.Spec.WorkspaceIPAllowList, tc.want)
			}
			if patches := int(cl.patches.Load()); rules.reads != tc.reads || patches != tc.patches {
				t.Errorf("read the rules %d times and patched %d times, want %d and %d", rules.reads, patches, tc.reads, tc.patches)
			}
		})
	}
}

// One deleted meanwhile has nothing to enforce, and rules that cannot be read
// are the caller's to answer for.
func TestSettleWorkspaceIPLayerOfAResourceThatIsGone(t *testing.T) {
	rules := &fakeWorkspaceRules{rows: map[string][]IPAllowListEntry{"tea-a": {}}}
	gone := &appv1alpha1.KeyValue{ObjectMeta: metav1.ObjectMeta{Name: "red-gone", Namespace: "tea-a", Labels: TenantLabels("tea-a"), ResourceVersion: "1"}}
	if _, err := SettleWorkspaceIPLayer(t.Context(), fakeAppClient(), rules, gone); err != nil {
		t.Error(err)
	}
	gone.Labels = TenantLabels("tea-broken")
	if _, err := SettleWorkspaceIPLayer(t.Context(), fakeAppClient(), rules, gone); err == nil {
		t.Error("a failed read was not answered")
	}
}
