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
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/graphql-go/graphql"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestARecoveryReadsTheSameStatusOnEverySurface (w6/m731): Render's recovery
// answers recovery_in_progress, and REST, GraphQL and MCP then read the same
// status at each step the operator reports: recovery_in_progress while the
// backup is restored, creating once the instance starts, and recovery_failed
// with one reason and code when the restore fails. A failed recovery can be
// deleted.
func TestARecoveryReadsTheSameStatusOnEverySurface(t *testing.T) {
	svc, _ := backedUpSource(t, "basic-256mb")
	svc.Payment = &switchablePaymentGate{bound: true}
	created := serveREST(svc, http.MethodPost, "/v1/postgres/dpg-src/recovery", `{"restoreName":"restored"}`)
	if created.Code != http.StatusOK {
		t.Fatalf("recovery => %d: %s", created.Code, created.Body.String())
	}
	body := decodeMap(t, created.Body.Bytes())
	if body["status"] != "recovery_in_progress" {
		t.Fatalf("recovery response status = %v, want recovery_in_progress", body["status"])
	}
	id, _ := body["id"].(string)
	schema, err := pgGQLSchema(svc)
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	call, cleanup := pgMCPClient(t, svc)
	defer cleanup()
	surfaces := func() map[string]map[string]any {
		got := serveREST(svc, http.MethodGet, "/v1/postgres/"+id, "")
		if got.Code != http.StatusOK {
			t.Fatalf("GET => %d: %s", got.Code, got.Body.String())
		}
		res := graphql.Do(graphql.Params{
			Schema: schema, Context: ctxAs("user-a"),
			RequestString: fmt.Sprintf(`{ database(id: %q) { status statusReason statusReasonCode } }`, id),
		})
		if len(res.Errors) > 0 {
			t.Fatalf("GraphQL errors: %v", res.Errors)
		}
		gql, _ := res.Data.(map[string]any)["database"].(map[string]any)
		return map[string]map[string]any{
			"REST":    decodeMap(t, got.Body.Bytes()),
			"GraphQL": gql,
			"MCP":     call("get_postgres", map[string]any{"postgresId": id}),
		}
	}
	report := func(phase appv1alpha1.DatabasePhase, reason string) {
		t.Helper()
		var db appv1alpha1.Database
		if err := svc.Client.Get(context.Background(), clientKey(id), &db); err != nil {
			t.Fatal(err)
		}
		db.Status.Phase = phase
		meta.SetStatusCondition(&db.Status.Conditions, metav1.Condition{
			Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse, Reason: reason, Message: "raw operator text",
		})
		if err := svc.Client.Update(context.Background(), &db); err != nil {
			t.Fatal(err)
		}
	}
	noReason := func(surface string, got map[string]any) bool {
		reason, hasReason := got["statusReason"]
		code, hasCode := got["statusReasonCode"]
		if surface == "GraphQL" {
			return reason == nil && code == nil
		}
		return !hasReason && !hasCode
	}

	for _, step := range []struct {
		name   string
		phase  appv1alpha1.DatabasePhase
		reason string
		want   string
	}{
		{"not reported yet", "", "", "recovery_in_progress"},
		{"restoring", appv1alpha1.DBPhaseProvisioning, appv1alpha1.ReasonRecovering, "recovery_in_progress"},
		{"restored, instance starting", appv1alpha1.DBPhaseProvisioning, string(appv1alpha1.DBPhaseProvisioning), "creating"},
	} {
		if step.phase != "" {
			report(step.phase, step.reason)
		}
		for surface, got := range surfaces() {
			if got["status"] != step.want || !noReason(surface, got) {
				t.Errorf("%s: %s = status %v reason %v code %v, want %s and no reason",
					step.name, surface, got["status"], got["statusReason"], got["statusReasonCode"], step.want)
			}
		}
	}

	report(appv1alpha1.DBPhaseFailed, appv1alpha1.ReasonRecoveryFailed)
	sentence := unavailableReasons[appv1alpha1.ReasonRecoveryFailed]
	for surface, got := range surfaces() {
		if got["status"] != "recovery_failed" || got["statusReason"] != sentence || got["statusReasonCode"] != appv1alpha1.ReasonRecoveryFailed {
			t.Errorf("failed: %s = status %v reason %v code %v, want recovery_failed, %q, %s",
				surface, got["status"], got["statusReason"], got["statusReasonCode"], sentence, appv1alpha1.ReasonRecoveryFailed)
		}
	}
	if res := serveREST(svc, http.MethodDelete, "/v1/postgres/"+id, ""); res.Code != http.StatusNoContent {
		t.Fatalf("DELETE a failed recovery => %d: %s", res.Code, res.Body.String())
	}
	if res := serveREST(svc, http.MethodGet, "/v1/postgres/"+id, ""); res.Code != http.StatusNotFound {
		t.Fatalf("GET after delete => %d, want 404", res.Code)
	}
}

func assertRecoveryFailedConflict(t *testing.T, op string, err error) {
	t.Helper()
	if !errors.Is(err, core.ErrConflict) {
		t.Fatalf("%s: err = %v, want core.ErrConflict", op, err)
	}
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != PostgresRecoveryFailedCode {
		t.Fatalf("%s: err = %v, want coded %s", op, err, PostgresRecoveryFailedCode)
	}
}

// TestRecoveryFailedRefusesMutationsAndKeepsStatusWhenSuspended (w36/m840):
// a recovery_failed database is terminal until deleted. Lifecycle, config,
// plan, export, and credential mutations all fail with 409
// POSTGRES_RECOVERY_FAILED with zero CR mutation, pgView never masks
// recovery_failed behind spec.suspended, and GetPostgres/DeletePostgres stay
// allowed.
func TestRecoveryFailedRefusesMutationsAndKeepsStatusWhenSuspended(t *testing.T) {
	for _, reason := range []string{appv1alpha1.ReasonRecoveryFailed, appv1alpha1.ReasonRecoveryUnavailable} {
		t.Run(reason, func(t *testing.T) {
			db := &appv1alpha1.Database{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "dpg-dead-rec",
					Namespace: "default",
					Labels:    core.TenantLabels("tea-a"),
				},
				Spec: appv1alpha1.DatabaseSpec{
					Name:             "dead-rec",
					Plan:             "basic-256mb",
					Version:          "18",
					HighAvailability: true,
					Recovery: &appv1alpha1.DatabaseRecovery{
						SourceDatabase: "dpg-src",
					},
				},
				Status: appv1alpha1.DatabaseStatus{
					Phase:          appv1alpha1.DBPhaseFailed,
					Provisioned:    false,
					BackupsEnabled: true,
					Conditions: []metav1.Condition{{
						Type:   appv1alpha1.ConditionReady,
						Status: metav1.ConditionFalse,
						Reason: reason,
					}},
				},
			}
			svc, _ := newService(db)
			svc.Payment = &switchablePaymentGate{bound: true}
			ctx := ctxAs("user-a")

			wantPlan := "basic-1gb"
			wantPooler := true
			wantName := "renamed"
			wantCIDRs := []core.IPAllowListEntry{{CIDRBlock: "203.0.113.0/24"}}

			for _, tc := range []struct {
				name string
				run  func() error
			}{
				{"Suspend", func() error { _, err := svc.Suspend(ctx, db.Name); return err }},
				{"Resume", func() error { _, err := svc.Resume(ctx, db.Name); return err }},
				{"Restart", func() error { _, err := svc.Restart(ctx, db.Name); return err }},
				{"Failover", func() error { return svc.Failover(ctx, db.Name) }},
				{"UpdatePostgres", func() error {
					_, err := svc.UpdatePostgres(ctx, db.Name, PostgresPatch{Name: &wantName, Plan: &wantPlan, Pooler: &wantPooler})
					return err
				}},
				{"UpdatePostgresDryRun", func() error {
					_, err := svc.UpdatePostgresDryRun(ctx, db.Name, PostgresPatch{Plan: &wantPlan})
					return err
				}},
				{"SetPlan", func() error { _, err := svc.SetPlan(ctx, db.Name, wantPlan); return err }},
				{"SetPlanDryRun", func() error { _, err := svc.SetPlanDryRun(ctx, db.Name, wantPlan); return err }},
				{"SetVersion", func() error { _, err := svc.SetVersion(ctx, db.Name, "19"); return err }},
				{"SetIPAllowList", func() error { _, err := svc.SetIPAllowList(ctx, db.Name, wantCIDRs); return err }},
				{"CreateExport", func() error { _, err := svc.CreateExport(ctx, db.Name); return err }},
				{"CreateUser", func() error { _, err := svc.CreateUser(ctx, db.Name, "qa_role"); return err }},
				{"CreateCredential", func() error { _, err := svc.CreateCredential(ctx, db.Name, "qa_cred"); return err }},
			} {
				assertRecoveryFailedConflict(t, tc.name, tc.run())
			}

			// Verify zero CR mutations and no created user Secrets.
			var after appv1alpha1.Database
			if err := svc.Client.Get(ctx, clientKey(db.Name), &after); err != nil {
				t.Fatal(err)
			}
			if after.Spec.Suspended || after.Spec.Name != "dead-rec" || after.Spec.Plan != "basic-256mb" ||
				after.Spec.Pooler || after.Spec.RestartedAt != "" || after.Spec.FailoverAt != "" ||
				len(after.Spec.Exports) != 0 || len(after.Spec.Users) != 0 {
				t.Fatalf("CR mutated despite POSTGRES_RECOVERY_FAILED: %+v", after.Spec)
			}
			var secrets corev1.SecretList
			if err := svc.Client.List(ctx, &secrets, client.InNamespace(db.Namespace)); err != nil {
				t.Fatal(err)
			}
			if len(secrets.Items) != 0 {
				t.Fatalf("expected 0 created Secrets, got %d", len(secrets.Items))
			}

			// Even if spec.suspended was already set on a legacy failed recovery,
			// pgView/GetPostgres still surfaces recovery_failed with its reason,
			// and both Suspend and Resume still refuse.
			after.Spec.Suspended = true
			if err := svc.Client.Update(ctx, &after); err != nil {
				t.Fatal(err)
			}
			got, err := svc.GetPostgres(ctx, db.Name)
			if err != nil {
				t.Fatalf("GetPostgres on suspended recovery_failed: %v", err)
			}
			if got.Status != core.DatastoreRecoveryFailed || got.StatusReason != unavailableReasons[reason] || got.StatusReasonCode != reason {
				t.Fatalf("GetPostgres = status %q reason %q code %q, want %q / %q / %q",
					got.Status, got.StatusReason, got.StatusReasonCode, core.DatastoreRecoveryFailed, unavailableReasons[reason], reason)
			}
			_, err = svc.Suspend(ctx, db.Name)
			assertRecoveryFailedConflict(t, "Suspend(already suspended)", err)
			_, err = svc.Resume(ctx, db.Name)
			assertRecoveryFailedConflict(t, "Resume(already suspended)", err)

			// DeletePostgres remains allowed.
			if err := svc.DeletePostgres(ctx, db.Name); err != nil {
				t.Fatalf("DeletePostgres on recovery_failed: %v", err)
			}
		})
	}
}
