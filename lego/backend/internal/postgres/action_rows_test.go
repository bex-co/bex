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

package postgres

import (
	"context"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/id"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// databaseCase is one database, or a read replica of it, and its caller.
type databaseCase struct {
	svc  *Service
	ctx  context.Context
	name string
}

// databaseVerbs is the real verb behind each action, called as its control
// calls it.
var databaseVerbs = map[string]func(databaseCase) error{
	core.ActionRestart: func(c databaseCase) error { _, err := c.svc.Restart(c.ctx, c.name); return err },
	core.ActionSuspend: func(c databaseCase) error { _, err := c.svc.Suspend(c.ctx, c.name); return err },
	core.ActionResume:  func(c databaseCase) error { _, err := c.svc.Resume(c.ctx, c.name); return err },
	core.ActionViewConnectionInfo: func(c databaseCase) error {
		_, err := c.svc.PostgresConnectionInfo(c.ctx, c.name)
		return err
	},
	core.ActionManageCredentials: func(c databaseCase) error {
		_, err := c.svc.CreateCredential(c.ctx, c.name, "reporting")
		return err
	},
	core.ActionUpdateIPAllowList: func(c databaseCase) error {
		_, err := c.svc.SetIPAllowList(c.ctx, c.name, []core.IPAllowListEntry{{CIDRBlock: "198.51.100.0/24", Description: "vpn"}})
		return err
	},
	core.ActionDelete: func(c databaseCase) error { return c.svc.DeletePostgres(c.ctx, c.name) },
}

const billedWorkspace = "tea-a"

// databaseState is a state worth telling apart. A state starts from a ready,
// private, paid database in a workspace that pays its bills, whose caller is
// an Admin.
type databaseState struct {
	name     string
	db       func(*appv1alpha1.Database)
	svc      func(*Service)
	ctx      context.Context
	noSecret bool // it has never served, so it has no credentials
	replica  bool // the caller names its read replica
}

func newDatabaseCase(t *testing.T, st databaseState) databaseCase {
	t.Helper()
	name := id.New(id.Postgres)
	db := databaseForProtection(name, "orders", false)
	db.Labels[core.LabelTenant] = billedWorkspace
	db.Spec.Plan, db.Spec.Version = "basic-256mb", "18"
	db.Spec.ReadReplicas = []appv1alpha1.DatabaseReadReplica{{Name: "east"}}
	db.Status = appv1alpha1.DatabaseStatus{
		Phase: appv1alpha1.DBPhaseReady, Host: name + "-rw.default.svc", Port: 5432, SecretName: name + "-app", CurrentVersion: "18",
		ReadReplicaStatuses: []appv1alpha1.DatabaseReadReplicaStatus{{Name: "east", InternalHost: name + "-ro-east.default.svc"}},
	}
	if st.db != nil {
		st.db(db)
	}
	svc, _, _ := protectedPostgresService(db)
	if !st.noSecret {
		seedReplicaSecrets(t, svc, name)
	}
	svc.Workspace = fakeWorkspace{"user-a": billedWorkspace}
	svc.Authz = allowAllRelations{}
	if st.svc != nil {
		st.svc(svc)
	}
	c := databaseCase{svc: svc, ctx: ctxAsCaller(), name: name}
	if st.ctx != nil {
		c.ctx = st.ctx
	}
	if st.replica {
		c.name = core.ReadReplicaID(name, "east")
	}
	return c
}

func databaseStates() []databaseState {
	as := func(authz core.Checker) func(*Service) { return func(svc *Service) { svc.Authz = authz } }
	all := coretest.Each[*appv1alpha1.Database]
	protected := func(db *appv1alpha1.Database) { db.Labels[core.LabelEnvironment] = "env-production" }
	suspended := func(db *appv1alpha1.Database) { db.Spec.Suspended = true }
	free := func(db *appv1alpha1.Database) { db.Spec.Plan = "free" }
	expired := func(db *appv1alpha1.Database) {
		free(db)
		suspended(db)
		db.CreationTimestamp = metav1.NewTime(FreeExpiryRollout)
		db.Annotations = map[string]string{annotationFreeExpiry: "expired@" + FreeExpiryRollout.Add(FreeLifetime).Format(time.RFC3339)}
	}
	recoveryFailed := func(db *appv1alpha1.Database) {
		failed := recoveryFailedDatabase(db.Name)
		db.Spec.Recovery, db.Status = failed.Spec.Recovery, failed.Status
	}
	enforced := func(svc *Service) { svc.Billing = &stubBillingGate{enforced: map[string]bool{billedWorkspace: true}} }
	noCard := func(svc *Service) { svc.Payment = &switchablePaymentGate{} }
	unreadable := func(svc *Service) { svc.Protection = failingProtection{} }
	bearer := coretest.ConnectedApp
	clients := func(svc *Service) { svc.PlatformClients = coretest.PlatformClients{"bex-mobile": true} }

	return []databaseState{
		{name: "ready"},
		{name: "Free", db: free},
		{name: "suspended", db: suspended},
		{name: "for a Developer", svc: as(denyWorkspaceManage{})},
		{name: "for a Contributor", svc: as(&roleChecker{grants: contributorGrants})},
		{name: "for a Viewer", svc: as(viewerOnly{})},
		{name: "for a person in bex's own app", ctx: bearer("bex-mobile"), svc: clients},
		{name: "for a connected app", ctx: bearer("connected-app"), svc: clients},
		{name: "protected, for a connected app", db: protected, ctx: bearer("connected-app"), svc: clients},

		{name: "suspended, for a Developer", db: suspended, svc: as(denyWorkspaceManage{})},
		{name: "protected", db: protected},
		{name: "protected and suspended", db: all(protected, suspended)},
		{name: "protected, for a Developer", db: protected, svc: as(denyWorkspaceManage{})},
		{name: "protected and suspended, for a Developer", db: all(protected, suspended), svc: as(denyWorkspaceManage{})},
		{name: "protection unreadable", db: protected, svc: unreadable},

		{name: "billing enforced", svc: enforced},
		{name: "suspended, billing enforced", db: suspended, svc: enforced},
		{name: "suspended, no payment method", db: suspended, svc: noCard},
		{name: "Free, suspended, no payment method", db: all(free, suspended), svc: noCard},
		{name: "Free and expired", db: expired},
		{name: "Free and expired, billing enforced", db: expired, svc: enforced},

		{name: "being created", noSecret: true, db: func(db *appv1alpha1.Database) { db.Status = appv1alpha1.DatabaseStatus{Phase: "Creating"} }},
		{name: "upgrading", db: func(db *appv1alpha1.Database) {
			db.Status.Phase, db.Status.CurrentVersion = appv1alpha1.DBPhaseUpgrading, "17"
		}},
		{name: "recovering", noSecret: true, db: func(db *appv1alpha1.Database) {
			db.Spec.Recovery = &appv1alpha1.DatabaseRecovery{SourceDatabase: "dpg-src"}
			db.Status = appv1alpha1.DatabaseStatus{Phase: "Creating"}
		}},
		{name: "recovery failed", noSecret: true, db: recoveryFailed},
		{name: "recovery failed, suspended, billing enforced", noSecret: true, db: all(recoveryFailed, suspended), svc: enforced},
		{name: "failed", db: func(db *appv1alpha1.Database) { db.Status.Phase = appv1alpha1.DBPhaseFailed }},

		{name: "a read replica", replica: true},
		{name: "a read replica of a suspended database", replica: true, db: suspended},
		{name: "a read replica, for a Viewer", replica: true, svc: as(viewerOnly{})},
	}
}

// Each action's row says what its verb answers, as the service rows do
// (apps action_rows_test.go, w27/m1143).
func TestDatabaseActionRowsSayWhatTheVerbsDo(t *testing.T) {
	table := coretest.ActionTable[databaseCase]{
		Rows:  func(c databaseCase) ([]core.ActionDecision, error) { return c.svc.ActionCapabilities(c.ctx, c.name) },
		Verbs: databaseVerbs,
		Intended: []coretest.IntendedDifference{
			{Action: core.ActionResume, Precondition: core.PrecondNotSuspended,
				Why: "a Resume of a running database succeeds and changes nothing; a control has nothing to offer there"},
			{Action: core.ActionSuspend, Precondition: core.PrecondSuspended,
				Why: "a repeated Suspend succeeds and changes nothing; a control has nothing to offer there"},
			{Action: core.ActionViewConnectionInfo, Refusal: "not found",
				States: []string{"being created", "recovering", "recovery failed", "recovery failed, suspended, billing enforced"},
				Why:    "the row speaks for the caller's permission; the credentials are not written yet, or never will be after a failed recovery, and the verb answers not found, which the dashboard's Reveal explains"},
			{Action: core.ActionManageCredentials, Precondition: core.PrecondSuspended, Refusal: "not found",
				Why: "the verbs answer a suspended database with Render's bare not found (w6/472), which names no reason; the row says why"},
			{Action: core.ActionUpdateIPAllowList, Refusal: "apps connected with OAuth cannot do this",
				States: []string{"for a connected app", "protected, for a connected app"},
				Why:    "the app may still narrow the rules, so the row cannot hold the action for the saves that let in more addresses"},
		},
	}
	for _, st := range databaseStates() {
		table.States = append(table.States, coretest.ActionState[databaseCase]{
			Name: st.name, New: func(t *testing.T) databaseCase { return newDatabaseCase(t, st) },
		})
	}
	table.Run(t)
}
