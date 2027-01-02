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

package keyvalue

import (
	"context"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// keyValueCase is one store, red-cache, and its caller.
type keyValueCase struct {
	svc *Service
	ctx context.Context
}

// keyValueVerbs is the real verb behind each action, called as its control
// calls it.
var keyValueVerbs = map[string]func(keyValueCase) error{
	core.ActionSuspend: func(c keyValueCase) error { _, err := c.svc.Suspend(c.ctx, "red-cache"); return err },
	core.ActionResume:  func(c keyValueCase) error { _, err := c.svc.Resume(c.ctx, "red-cache"); return err },
	core.ActionViewConnectionInfo: func(c keyValueCase) error {
		_, err := c.svc.KeyValueConnectionInfo(c.ctx, "red-cache")
		return err
	},
	core.ActionUpdateIPAllowList: func(c keyValueCase) error {
		_, err := c.svc.SetIPAllowList(c.ctx, "red-cache", []core.IPAllowListEntry{{CIDRBlock: "198.51.100.0/24", Description: "vpn"}})
		return err
	},
	core.ActionEnableInternalAuth: func(c keyValueCase) error {
		_, err := c.svc.EnableInternalAuth(c.ctx, "red-cache")
		return err
	},
	core.ActionDelete: func(c keyValueCase) error { return c.svc.DeleteKeyValue(c.ctx, "red-cache") },
}

// keyValueState is a state worth telling apart. A state starts from a ready,
// private, paid store in a workspace that pays its bills, whose caller is an
// Admin.
type keyValueState struct {
	name     string
	kv       func(*appv1alpha1.KeyValue)
	svc      func(*Service)
	ctx      context.Context
	noSecret bool // the operator has not written its credentials
}

func newKeyValueCase(t *testing.T, st keyValueState) keyValueCase {
	t.Helper()
	kv := billedKeyValue(healthyWorkspace)
	kv.Status.SecretName, kv.Status.Host, kv.Status.ExternalHost = "red-cache", "red-cache.default.svc", "red-cache.kv.bex.co"
	if st.kv != nil {
		st.kv(kv)
	}
	objs := []client.Object{kv}
	if !st.noSecret {
		_, seed := newService()
		seedKeyValue(t, seed, "red-cache")
		var secret corev1.Secret
		if err := seed.Get(context.Background(), client.ObjectKeyFromObject(kv), &secret); err != nil {
			t.Fatal(err)
		}
		if !kv.Spec.Public {
			delete(secret.Data, "externalUri")
		}
		secret.ResourceVersion = ""
		objs = append(objs, &secret)
	}
	svc, _, _ := protectedKeyValueService(objs...)
	svc.Workspace = fakeWorkspace{"user-a": healthyWorkspace}
	svc.Authz = allowAllRelations{}
	if st.svc != nil {
		st.svc(svc)
	}
	c := keyValueCase{svc: svc, ctx: ctxAsCaller()}
	if st.ctx != nil {
		c.ctx = st.ctx
	}
	return c
}

func keyValueStates() []keyValueState {
	as := func(authz core.Checker) func(*Service) { return func(svc *Service) { svc.Authz = authz } }
	protected := func(kv *appv1alpha1.KeyValue) { kv.Labels[core.LabelEnvironment] = "env-production" }
	suspended := func(kv *appv1alpha1.KeyValue) { kv.Spec.Suspended = true }
	authOn := func(kv *appv1alpha1.KeyValue) { kv.Spec.InternalAuth = true }
	free := func(kv *appv1alpha1.KeyValue) { kv.Spec.Plan = "free" }
	all := coretest.Each[*appv1alpha1.KeyValue]
	enforced := func(svc *Service) { svc.Billing = enforcedBilling{healthyWorkspace: true} }
	noCard := func(svc *Service) { svc.Payment = &rejectingPaymentGate{} }
	unreadable := func(svc *Service) { svc.Protection = failingProtection{} }

	return []keyValueState{
		{name: "ready"},
		{name: "public", kv: publicWithRules},
		{name: "Free", kv: free},
		{name: "internal authentication on", kv: authOn},
		{name: "suspended", kv: suspended},
		{name: "suspended, for a Contributor", kv: suspended, svc: as(contributorChecker{})},
		{name: "for a Developer", svc: as(denyWorkspaceManage{})},
		{name: "for a Contributor", svc: as(contributorChecker{})},
		{name: "for a Viewer", svc: as(viewerOnly{})},
		{name: "for a connected app", svc: func(svc *Service) { svc.PlatformClients = coretest.PlatformClients{} },
			ctx: coretest.ConnectedApp("connected-app")},

		{name: "protected", kv: protected},
		{name: "protected and suspended", kv: all(protected, suspended)},
		{name: "protected, for a Developer", kv: protected, svc: as(denyWorkspaceManage{})},
		{name: "protected and suspended, for a Developer", kv: all(protected, suspended), svc: as(denyWorkspaceManage{})},
		{name: "protected, internal authentication on, for a Developer", kv: all(protected, authOn), svc: as(denyWorkspaceManage{})},
		{name: "protection unreadable", kv: protected, svc: unreadable},

		{name: "billing enforced", svc: enforced},
		{name: "public, billing enforced", kv: publicWithRules, svc: enforced},
		{name: "internal authentication on, billing enforced", kv: authOn, svc: enforced},
		{name: "suspended, billing enforced", kv: suspended, svc: enforced},
		{name: "suspended, no payment method", kv: suspended, svc: noCard},
		{name: "Free, suspended, no payment method", kv: all(free, suspended), svc: noCard},

		{name: "being created", noSecret: true, kv: func(kv *appv1alpha1.KeyValue) { kv.Status = appv1alpha1.KeyValueStatus{Phase: "Creating"} }},
		{name: "an older store with persistence off", kv: func(kv *appv1alpha1.KeyValue) {
			kv.Spec.PersistenceMode, kv.Status.TLSListener = "off", false
		}},
	}
}

// Each action's row says what its verb answers, as the service rows do
// (apps action_rows_test.go, w27/m1143).
func TestKeyValueActionRowsSayWhatTheVerbsDo(t *testing.T) {
	defer func(d time.Duration) { firstReconcileWait = d }(firstReconcileWait)
	firstReconcileWait = 20 * time.Millisecond
	table := coretest.ActionTable[keyValueCase]{
		Rows: func(c keyValueCase) ([]core.ActionDecision, error) {
			return c.svc.ActionCapabilities(c.ctx, "red-cache")
		},
		Verbs: keyValueVerbs,
		Intended: []coretest.IntendedDifference{
			{Action: core.ActionResume, Precondition: core.PrecondNotSuspended,
				Why: "a Resume of a running store succeeds and changes nothing; a control has nothing to offer there"},
			{Action: core.ActionSuspend, Precondition: core.PrecondSuspended,
				Why: "a repeated Suspend succeeds and changes nothing; a control has nothing to offer there"},
			{Action: core.ActionUpdateIPAllowList, Refusal: "billing enforcement is active", States: []string{"public, billing enforced"},
				Why: "emptying a public store's list, which withdraws access, stays open under enforcement (#655), so the row cannot hold the editor for the saves that keep it reachable"},
			{Action: core.ActionViewConnectionInfo, Refusal: "not found", States: []string{"being created"},
				Why: "the credentials arrive within seconds of the create and the verb waits for them (firstReconcileWait), while a row read once would stay blocked after they came"},
			{Action: core.ActionUpdateIPAllowList, Refusal: "deletes every key", States: []string{"an older store with persistence off"},
				Why: "the verb asks for its phrase only when the save restarts the store and clears its keys, which the editor shows and sends; the action itself is open"},
			{Action: core.ActionUpdateIPAllowList, Refusal: "apps connected with OAuth cannot do this", States: []string{"for a connected app"},
				Why: "the app may still narrow the rules, so the row cannot hold the action for the saves that let in more addresses"},
		},
	}
	for _, st := range keyValueStates() {
		table.States = append(table.States, coretest.ActionState[keyValueCase]{
			Name: st.name, New: func(t *testing.T) keyValueCase { return newKeyValueCase(t, st) },
		})
	}
	table.Run(t)
}
