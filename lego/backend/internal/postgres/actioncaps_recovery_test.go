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
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// recoveryFailedDatabase is a recovery that never served and whose restore
// failed (ADR009): dbStatus reads recovery_failed, so RefuseRecoveryFailed
// refuses every lifecycle and config mutation with 409
// POSTGRES_RECOVERY_FAILED, while inspection and deletion stay open.
func recoveryFailedDatabase(name string, suspended bool) *appv1alpha1.Database {
	return &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: "default",
			Labels:    core.TenantLabels("tea-a"),
		},
		Spec: appv1alpha1.DatabaseSpec{
			Name:      name,
			Plan:      "basic-256mb",
			Version:   "18",
			Suspended: suspended,
			Recovery: &appv1alpha1.DatabaseRecovery{
				SourceDatabase: "dpg-src",
			},
		},
		Status: appv1alpha1.DatabaseStatus{
			Phase:       appv1alpha1.DBPhaseFailed,
			Provisioned: false,
			Conditions: []metav1.Condition{{
				Type:   appv1alpha1.ConditionReady,
				Status: metav1.ConditionFalse,
				Reason: appv1alpha1.ReasonRecoveryFailed,
			}},
		},
	}
}

// TestActionCapabilities_RecoveryFailedNamesTheVerbRefusal pins the
// preview-vs-execute agreement for a failed recovery (ADR009): the verbs
// refuse Suspend, Resume, Restart, the IP-allow-list write and every
// credential mutation with POSTGRES_RECOVERY_FAILED before any state or
// billing check, so the projection must name that refusal instead of
// offering the actions as ready. The connection-info read and Delete stay
// open: the verb reads them, and a failed recovery is deleted, not mutated.
func TestActionCapabilities_RecoveryFailedNamesTheVerbRefusal(t *testing.T) {
	for _, suspended := range []bool{false, true} {
		db := recoveryFailedDatabase("dpg-dead-rec", suspended)
		svc, _ := newService(db)
		svc.Workspace = fakeWorkspace{"user-a": "tea-a"}
		svc.Payment = &switchablePaymentGate{bound: true}
		ctx := ctxAs("user-a")

		// The real verbs first: every mutation below refuses the same way.
		if _, err := svc.Suspend(ctx, db.Name); err == nil {
			t.Errorf("suspended=%t: Suspend of a failed recovery succeeded, want the recovery refusal", suspended)
		} else {
			assertRecoveryFailedConflict(t, "Suspend", err)
		}
		if _, err := svc.Resume(ctx, db.Name); err == nil {
			t.Errorf("suspended=%t: Resume of a failed recovery succeeded, want the recovery refusal", suspended)
		} else {
			assertRecoveryFailedConflict(t, "Resume", err)
		}
		if _, err := svc.Restart(ctx, db.Name); err == nil {
			t.Errorf("suspended=%t: Restart of a failed recovery succeeded, want the recovery refusal", suspended)
		} else {
			assertRecoveryFailedConflict(t, "Restart", err)
		}
		if _, err := svc.SetIPAllowList(ctx, db.Name, []core.IPAllowListEntry{{CIDRBlock: "203.0.113.0/24"}}); err == nil {
			t.Errorf("suspended=%t: SetIPAllowList of a failed recovery succeeded, want the recovery refusal", suspended)
		} else {
			assertRecoveryFailedConflict(t, "SetIPAllowList", err)
		}
		if _, err := svc.CreateCredential(ctx, db.Name, "qa_cred"); err == nil {
			t.Errorf("suspended=%t: CreateCredential of a failed recovery succeeded, want the recovery refusal", suspended)
		} else {
			assertRecoveryFailedConflict(t, "CreateCredential", err)
		}
		if _, err := svc.DeleteCredential(ctx, db.Name, "qa_cred"); err == nil {
			t.Errorf("suspended=%t: DeleteCredential of a failed recovery succeeded, want the recovery refusal", suspended)
		} else {
			assertRecoveryFailedConflict(t, "DeleteCredential", err)
		}
		if err := svc.DeleteUser(ctx, db.Name, "qa_role"); err == nil {
			t.Errorf("suspended=%t: DeleteUser of a failed recovery succeeded, want the recovery refusal", suspended)
		} else {
			assertRecoveryFailedConflict(t, "DeleteUser", err)
		}

		acts, err := svc.ActionCapabilities(ctx, db.Name)
		if err != nil {
			t.Fatalf("suspended=%t: ActionCapabilities: %v", suspended, err)
		}
		for _, action := range []string{
			core.ActionRestart,
			core.ActionSuspend,
			core.ActionResume,
			core.ActionUpdateIPAllowList,
			core.ActionManageCredentials,
		} {
			r := actionByID(t, acts, action)
			if r.Outcome != core.DecisionAllowed {
				t.Errorf("suspended=%t: %s = %+v, want allowed (the verb answers 409, not 403)", suspended, action, r)
			}
			if r.Precondition != core.PrecondRecoveryFailed {
				t.Errorf("suspended=%t: %s precondition = %q, want %s: the projection offers a mutation the verb refuses",
					suspended, action, r.Precondition, core.PrecondRecoveryFailed)
			}
		}
		for _, action := range []string{core.ActionViewConnectionInfo, core.ActionDelete} {
			r := actionByID(t, acts, action)
			if r.Precondition != "" {
				t.Errorf("suspended=%t: %s precondition = %q, want ready: inspection and deletion stay open on a failed recovery",
					suspended, action, r.Precondition)
			}
		}
	}
}
