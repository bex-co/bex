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
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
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

// recoveryFailedDatabase is a recovery that never served and whose restore
// failed (ADR009): dbStatus reads recovery_failed, so RefuseRecoveryFailed
// refuses every lifecycle and config mutation with 409
// POSTGRES_RECOVERY_FAILED, while inspection and deletion stay open.
func recoveryFailedDatabase(name string) *appv1alpha1.Database {
	return &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: "default",
			Labels:    core.TenantLabels("tea-a"),
		},
		Spec: appv1alpha1.DatabaseSpec{
			Name:    name,
			Plan:    "basic-256mb",
			Version: "18",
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
				{"DeleteUser", func() error { return svc.DeleteUser(ctx, db.Name, "qa_role") }},
				{"DeleteCredential", func() error { _, err := svc.DeleteCredential(ctx, db.Name, "qa_cred"); return err }},
				{"Recover", func() error {
					_, err := svc.Recover(ctx, db.Name, RecoverRequest{Name: "from-dead-rec"})
					return err
				}},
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

// TestRecoverRefusesRecoveryFailedSourceAcrossSurfaces (w5/m1057 t004):
// attempting to recover from a recovery_failed Postgres source returns 409
// POSTGRES_RECOVERY_FAILED across REST, GraphQL, and MCP without creating a new
// Database CR.
func TestRecoverRefusesRecoveryFailedSourceAcrossSurfaces(t *testing.T) {
	ctx := ctxAs("user-a")
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-dead-src", Namespace: "default"},
		Spec: appv1alpha1.DatabaseSpec{
			Name:     "dead-src",
			Plan:     "basic-256mb",
			Recovery: &appv1alpha1.DatabaseRecovery{SourceDatabase: "dpg-orig"},
		},
		Status: appv1alpha1.DatabaseStatus{
			Phase:          appv1alpha1.DBPhaseFailed,
			Provisioned:    false,
			BackupsEnabled: true,
			Conditions: []metav1.Condition{{
				Type:   appv1alpha1.ConditionReady,
				Status: metav1.ConditionFalse,
				Reason: appv1alpha1.ReasonRecoveryFailed,
			}},
		},
	}
	svc, cl := newService(db)

	// REST POST /v1/postgres/{id}/recovery
	rec := serveREST(svc, http.MethodPost, "/v1/postgres/dpg-dead-src/recovery", `{"restoreName":"copy-rest"}`)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), PostgresRecoveryFailedCode) {
		t.Fatalf("REST recover => %d %s, want 409 %s", rec.Code, rec.Body.String(), PostgresRecoveryFailedCode)
	}

	// GraphQL recoverDatabase
	schema := newPostgresMutationSchema(t, svc)
	gqlRes := graphql.Do(graphql.Params{
		Schema:        schema,
		Context:       ctx,
		RequestString: `mutation { recoverDatabase(id: "dpg-dead-src", name: "copy-gql") { id } }`,
	})
	if len(gqlRes.Errors) != 1 || gqlRes.Errors[0].Extensions["code"] != PostgresRecoveryFailedCode {
		t.Fatalf("GraphQL recoverDatabase errors = %+v, want single %s", gqlRes.Errors, PostgresRecoveryFailedCode)
	}

	// MCP recover_postgres
	cs := newPostgresMCPClient(t, svc)
	mcpRes, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "recover_postgres",
		Arguments: map[string]any{"postgresId": "dpg-dead-src", "name": "copy-mcp"},
	})
	if err != nil || mcpRes == nil || !mcpRes.IsError || len(mcpRes.Content) == 0 {
		t.Fatalf("MCP recover_postgres = %+v err=%v, want error", mcpRes, err)
	}
	if text, ok := mcpRes.Content[0].(*mcp.TextContent); !ok || !strings.Contains(text.Text, PostgresRecoveryFailedCode) {
		t.Fatalf("MCP recover_postgres error = %+v, want %s", mcpRes.Content, PostgresRecoveryFailedCode)
	}

	// Zero new Database CRs created.
	var list appv1alpha1.DatabaseList
	if err := cl.List(ctx, &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 1 || list.Items[0].Name != "dpg-dead-src" {
		t.Fatalf("unexpected Database CRs after refused recover: %d", len(list.Items))
	}

	// Permission-first KeyProjectsMove guard (recovery.go:470-477) remains ahead
	// of source-state checks when an explicit environmentId is supplied.
	svc.KeyGrants = coretest.KeyGrants{
		"key-pg-only": core.KeyGrantFromEntries([]string{"postgres:read_write"}),
	}
	keyCtx := core.WithIdentity(context.Background(), core.Identity{
		Subject: "key-pg-only", ClientID: "key-pg-only", Method: core.MethodOAuth2,
	})
	_, err = svc.Recover(keyCtx, "dpg-dead-src", RecoverRequest{Name: "copy-move", EnvironmentID: "evm-other"})
	var coded *core.CodedError
	if !errors.Is(err, core.ErrForbidden) || !errors.As(err, &coded) || coded.Code != core.KeyPermissionDeniedCode {
		t.Fatalf("Recover with explicit environmentId without projects.move = %v, want 403 %s", err, core.KeyPermissionDeniedCode)
	}
}
