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

package apps

import (
	"context"
	"errors"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/postgres"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestBlueprintApplyDatabaseRefusesRecoveryFailed (w5/m1057 t004): mutating a
// recovery_failed Postgres database through Blueprint applyDatabase or plan
// returns 409 POSTGRES_RECOVERY_FAILED without mutating the Database CR,
// agreeing with direct Postgres Update.
func TestBlueprintApplyDatabaseRefusesRecoveryFailed(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	seedFailed := func() *appv1alpha1.Database {
		return &appv1alpha1.Database{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "dpg-dead-bp",
				Namespace: "default",
				Labels:    map[string]string{core.LabelTenant: core.DefaultTenant},
			},
			Spec: appv1alpha1.DatabaseSpec{
				Name:     "dead-db",
				Plan:     "basic-256mb",
				Version:  "16",
				Recovery: &appv1alpha1.DatabaseRecovery{SourceDatabase: "dpg-src"},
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
	}

	t.Run("mutating plan refused with 409 POSTGRES_RECOVERY_FAILED on deploy and plan", func(t *testing.T) {
		svc, cl := newService(nil)
		if err := cl.Create(ctx, seedFailed()); err != nil {
			t.Fatal(err)
		}
		manifest := `databases:
  - name: dead-db
    plan: basic-1gb
`
		_, err := svc.DeployStack(ctx, DeployRequest{Manifest: manifest})
		if !errors.Is(err, core.ErrConflict) {
			t.Fatalf("DeployStack err = %v, want core.ErrConflict", err)
		}
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != postgres.PostgresRecoveryFailedCode {
			t.Fatalf("DeployStack coded = %+v (err=%v), want %s", coded, err, postgres.PostgresRecoveryFailedCode)
		}

		// Plan agrees with apply on the refusal.
		plan, planErr := svc.ValidateBlueprint(ctx, "", manifest, "")
		if planErr != nil {
			t.Fatalf("ValidateBlueprint transport err = %v", planErr)
		}
		if plan.Valid || len(plan.Errors) == 0 || !strings.Contains(plan.Errors[0].Error, "recovery failed") {
			t.Fatalf("ValidateBlueprint = valid=%v errors=%+v, want recovery_failed error", plan.Valid, plan.Errors)
		}

		// CR remains untouched.
		var after appv1alpha1.Database
		if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "dpg-dead-bp"}, &after); err != nil {
			t.Fatal(err)
		}
		if after.Spec.Plan != "basic-256mb" {
			t.Fatalf("spec.plan mutated to %q, want basic-256mb", after.Spec.Plan)
		}
	})

	t.Run("mutating immutable databaseName or shrinking disk also reports POSTGRES_RECOVERY_FAILED", func(t *testing.T) {
		svc, cl := newService(nil)
		db := seedFailed()
		db.Spec.StorageGB = 10
		db.Status.AllocatedStorageGB = 10
		if err := cl.Create(ctx, db); err != nil {
			t.Fatal(err)
		}
		for _, manifest := range []string{
			"databases:\n  - name: dead-db\n    plan: basic-256mb\n    databaseName: other_name\n",
			"databases:\n  - name: dead-db\n    plan: basic-256mb\n    diskSizeGB: 5\n",
		} {
			_, err := svc.DeployStack(ctx, DeployRequest{Manifest: manifest})
			var coded *core.CodedError
			if !errors.Is(err, core.ErrConflict) || !errors.As(err, &coded) || coded.Code != postgres.PostgresRecoveryFailedCode {
				t.Fatalf("DeployStack(%q) err = %v, want 409 %s", manifest, err, postgres.PostgresRecoveryFailedCode)
			}
		}
	})

	t.Run("unchanged re-apply is a read-only noop", func(t *testing.T) {
		svc, cl := newService(nil)
		if err := cl.Create(ctx, seedFailed()); err != nil {
			t.Fatal(err)
		}
		manifest := `databases:
  - name: dead-db
    plan: basic-256mb
`
		if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: manifest}); err != nil {
			t.Fatalf("unchanged DeployStack err = %v, want nil noop", err)
		}
		plan, err := svc.ValidateBlueprint(ctx, "", manifest, "")
		if err != nil || !plan.Valid {
			t.Fatalf("unchanged ValidateBlueprint = valid=%v errors=%+v err=%v, want valid noop", plan.Valid, plan.Errors, err)
		}
	})
}
