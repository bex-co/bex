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
	"fmt"
	"net/http"
	"testing"

	"github.com/graphql-go/graphql"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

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
