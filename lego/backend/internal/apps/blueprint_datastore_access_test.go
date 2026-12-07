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
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const blueprintDatastoreRules = `[{source: "203.0.113.7/32", description: office}, {source: "2001:db8::7/128", description: office-v6}]`

const blueprintBareRules = `[{source: 203.0.113.7, description: office}, {source: "2001:db8::7", description: office-v6}]`

func blueprintDatastoreManifest(databaseList, keyValueList string) string {
	return fmt.Sprintf(`databases:
  - name: access-db
    plan: free
%s
services:
  - type: keyvalue
    name: access-cache
    plan: starter
    ipAllowList: %s
`, databaseList, keyValueList)
}

func TestBlueprintDatastoreCreateAccess(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name         string
		databaseList string
		keyValueList string
		wantPublic   bool
	}{
		{"explicit empty creates private datastores", "    ipAllowList: []", "[]", false},
		{"explicit rules publish datastores", "    ipAllowList: " + blueprintDatastoreRules, blueprintDatastoreRules, true},
		// Render's Blueprint source is "the IP address or CIDR block" (w8/142).
		{"bare addresses are single-host rules", "    ipAllowList: " + blueprintBareRules, blueprintBareRules, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newService(nil)
			manifest := blueprintDatastoreManifest(tc.databaseList, tc.keyValueList)
			result, err := svc.DeployStack(context.Background(), DeployRequest{Manifest: manifest})
			if err != nil {
				t.Fatal(err)
			}
			var wantRules []appv1alpha1.IPAllowEntry
			if tc.wantPublic {
				wantRules = []appv1alpha1.IPAllowEntry{
					{CIDR: "203.0.113.7/32", Description: "office"},
					{CIDR: "2001:db8::7/128", Description: "office-v6"},
				}
			}
			assertBlueprintDatastoreAccess(t, svc, result, tc.wantPublic, wantRules)
			assertBlueprintDatastorePlan(t, svc, manifest, BlueprintPlanNoop)
		})
	}
}

// Render: an omitted Postgres ipAllowList "allows all IPs for a new database"
// (credentials still required); Key Value requires the field, so its [] stays
// private. A re-sync of the same manifest is a no-op (w8/157).
func TestBlueprintOmittedPostgresAllowListCreatesPublic(t *testing.T) {
	t.Parallel()
	svc, _ := newService(nil)
	manifest := blueprintDatastoreManifest("", "[]")
	result, err := svc.DeployStack(context.Background(), DeployRequest{Manifest: manifest})
	if err != nil {
		t.Fatal(err)
	}
	db := &appv1alpha1.Database{}
	if err := svc.Client.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: result.Databases[0].ID}, db); err != nil {
		t.Fatal(err)
	}
	want := []appv1alpha1.IPAllowEntry{{CIDR: "0.0.0.0/0"}, {CIDR: "::/0"}}
	if !db.Spec.Public || !slices.Equal(db.Spec.IPAllowList, want) {
		t.Errorf("Postgres access = public %v rules %+v, want public %+v", db.Spec.Public, db.Spec.IPAllowList, want)
	}
	assertBlueprintDatastorePlan(t, svc, manifest, BlueprintPlanNoop)
}

func TestBlueprintDatastoreAccessPlanAndApply(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, cl := newService(nil)
	publicManifest := blueprintDatastoreManifest("    ipAllowList: "+blueprintDatastoreRules, blueprintDatastoreRules)
	result, err := svc.DeployStack(ctx, DeployRequest{Manifest: publicManifest})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name       string
		manifest   string
		wantPublic bool
		wantRules  []appv1alpha1.IPAllowEntry
	}{
		{"clear", blueprintDatastoreManifest("    ipAllowList: []", "[]"), false, nil},
		{"restore", publicManifest, true, []appv1alpha1.IPAllowEntry{
			{CIDR: "203.0.113.7/32", Description: "office"}, {CIDR: "2001:db8::7/128", Description: "office-v6"},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertBlueprintDatastorePlan(t, svc, tc.manifest, BlueprintPlanUpdate)
			applied, err := svc.DeployStack(ctx, DeployRequest{Manifest: tc.manifest})
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(applied, result) {
				t.Fatalf("update replaced datastore identity: got %+v, want %+v", applied, result)
			}
			assertBlueprintDatastoreAccess(t, svc, result, tc.wantPublic, tc.wantRules)
			assertBlueprintDatastorePlan(t, svc, tc.manifest, BlueprintPlanNoop)
		})
	}

	// The compiler must preserve field absence through the real sync path.
	const omitted = "databases:\n  - name: access-db\n"
	before := &appv1alpha1.Database{}
	key := client.ObjectKey{Namespace: "default", Name: result.Databases[0].ID}
	if err := cl.Get(ctx, key, before); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: omitted}); err != nil {
		t.Fatal(err)
	}
	after := &appv1alpha1.Database{}
	if err := cl.Get(ctx, key, after); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before.Spec, after.Spec) {
		t.Fatalf("omitted ipAllowList changed live policy: before=%+v after=%+v", before.Spec, after.Spec)
	}
}

func assertBlueprintDatastoreAccess(t *testing.T, svc *Service, result StackResult, public bool, rules []appv1alpha1.IPAllowEntry) {
	t.Helper()
	if len(result.Databases) != 1 || len(result.KeyValues) != 1 {
		t.Fatalf("expected one database and Key Value, got %+v", result)
	}
	ctx := context.Background()
	db := &appv1alpha1.Database{}
	if err := svc.Client.Get(ctx, client.ObjectKey{Namespace: "default", Name: result.Databases[0].ID}, db); err != nil {
		t.Fatal(err)
	}
	kv := &appv1alpha1.KeyValue{}
	if err := svc.Client.Get(ctx, client.ObjectKey{Namespace: "default", Name: result.KeyValues[0].ID}, kv); err != nil {
		t.Fatal(err)
	}
	if db.Spec.Public != public || !slices.Equal(db.Spec.IPAllowList, rules) {
		t.Errorf("Postgres access = public %v rules %+v, want %v %+v", db.Spec.Public, db.Spec.IPAllowList, public, rules)
	}
	if kv.Spec.Public != public || !slices.Equal(kv.Spec.IPAllowList, rules) {
		t.Errorf("Key Value access = public %v rules %+v, want %v %+v", kv.Spec.Public, kv.Spec.IPAllowList, public, rules)
	}
}

func assertBlueprintDatastorePlan(t *testing.T, svc *Service, manifest string, operation BlueprintPlanOperation) {
	t.Helper()
	validation, err := svc.ValidateBlueprint(context.Background(), "", manifest, "")
	if err != nil || !validation.Valid || validation.Plan == nil {
		t.Fatalf("ValidateBlueprint: %+v, err %v", validation, err)
	}
	if len(validation.Plan.Actions) != 2 {
		t.Fatalf("expected two datastore actions, got %+v", validation.Plan.Actions)
	}
	for _, action := range validation.Plan.Actions {
		if action.Operation != operation {
			t.Errorf("%s operation = %s, want %s", action.Kind, action.Operation, operation)
		}
		if operation == BlueprintPlanUpdate && !slices.Equal(fieldPaths(action.ChangedFields), []string{"ipAllowList"}) {
			t.Errorf("%s changed fields = %v, want [ipAllowList]", action.Kind, action.ChangedFields)
		}
	}
}

// TestBlueprintKeyValueNameIsValidated (w5/m118): a Key Value name the CRD
// refuses is a validation error, as a Postgres one always was. Render puts no
// rule on a Blueprint name, so a free-form one maps onto a resource name first
// (w5/m150).
func TestBlueprintKeyValueNameIsValidated(t *testing.T) {
	t.Parallel()
	svc, _ := newService(nil)
	for _, name := range []string{"Cache_1", "cache-cache-cache-cache-cache-31", "Plan_Cache"} {
		manifest := fmt.Sprintf("services:\n  - type: keyvalue\n    name: %s\n    plan: free\n    ipAllowList: []\n", name)
		if v, err := svc.ValidateBlueprint(context.Background(), "", manifest, ""); err != nil || !v.Valid {
			t.Errorf("%s: validation = %+v, %v; want the free-form name accepted", name, v, err)
		}
	}
}

// A Render Postgres plan bex does not sell is a bex limit, not a Render syntax
// error; a name Render itself lacks fails the schema instead (w8/160).
func TestBlueprintUnsoldPostgresPlanNamesBexLimit(t *testing.T) {
	t.Parallel()
	svc, _ := newService(nil)
	for _, tc := range []struct {
		plan, want string
	}{
		{"pro-8gb", `plan "pro-8gb" is not available on bex; choose one of free|basic-256mb|basic-1gb|1c-2g|pro-4gb|basic-4gb`},
		{"4c-16g", "plan names a Render compute plan size that bex does not offer"},
		{"accelerated-16gb", `plan "accelerated-16gb" is not available on bex`},
		{"pro-5gb", "value must be one of"},
	} {
		v, err := svc.ValidateBlueprint(context.Background(), "", "databases:\n  - name: d\n    plan: "+tc.plan+"\n", "")
		if err != nil || v.Valid || len(v.Errors) != 1 || !strings.Contains(v.Errors[0].Error, tc.want) {
			t.Errorf("plan %s: %+v, err %v; want %q", tc.plan, v.Errors, err, tc.want)
		}
	}
}

type fakeEnvProtection map[string]string

func (p fakeEnvProtection) GetEnvironmentProtectedStatus(_ context.Context, environmentID string) (string, error) {
	if s := p[environmentID]; s != "" {
		return s, nil
	}
	return core.ProtectedStatusUnprotected, nil
}

// w31/220: Render's protected-environment Blueprint exception applies only to
// automated push/auto-sync workers marked with core.WithBlueprintSync (no
// member identity); member-authenticated ad-hoc DeployStack refuses a non-Admin
// Developer changing ipAllowList/public on protected Postgres or Key Value with
// PROTECTED_ENVIRONMENT_ADMIN_REQUIRED and zero mutations, while an automated
// sync and an Admin succeed.
func TestBlueprintSyncChangesAProtectedDatastoresRulesForADeveloper(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, cl := newService(nil)
	publicManifest := blueprintDatastoreManifest("    ipAllowList: "+blueprintDatastoreRules, blueprintDatastoreRules)
	result, err := svc.DeployStack(ctx, DeployRequest{Manifest: publicManifest})
	if err != nil {
		t.Fatal(err)
	}
	for _, obj := range []client.Object{&appv1alpha1.Database{}, &appv1alpha1.KeyValue{}} {
		name := result.Databases[0].ID
		if _, ok := obj.(*appv1alpha1.KeyValue); ok {
			name = result.KeyValues[0].ID
		}
		if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: name}, obj); err != nil {
			t.Fatal(err)
		}
		labels := obj.GetLabels()
		if labels == nil {
			labels = map[string]string{}
		}
		labels[core.LabelEnvironment] = "env-production"
		obj.SetLabels(labels)
		if err := cl.Update(ctx, obj); err != nil {
			t.Fatal(err)
		}
	}
	svc.EnvironmentProtection = fakeEnvProtection{"env-production": core.ProtectedStatusProtected}
	svc.Authz = denyWorkspaceManage{}
	developer := core.WithIdentity(ctx, core.Identity{Subject: "dana", Method: "session"})
	_, err = svc.DeployStack(developer, DeployRequest{Manifest: blueprintDatastoreManifest("    ipAllowList: []", "[]")})
	if !adminOnlyRefusal(err) {
		t.Fatalf("Developer's ad-hoc DeployStack changing protected datastore rules = %v, want PROTECTED_ENVIRONMENT_ADMIN_REQUIRED", err)
	}
	// Zero mutations on refusal.
	assertBlueprintDatastoreAccess(t, svc, result, true, []appv1alpha1.IPAllowEntry{
		{CIDR: "203.0.113.7/32", Description: "office"},
		{CIDR: "2001:db8::7/128", Description: "office-v6"},
	})

	// Automated push auto-sync (core.WithBlueprintSync, no member identity) succeeds.
	svc.Authz = nil
	syncCtx := core.WithBlueprintSync(core.WithActingTenant(ctx, core.DefaultTenant))
	if _, err := svc.DeployStack(syncCtx, DeployRequest{Manifest: blueprintDatastoreManifest("    ipAllowList: []", "[]")}); err != nil {
		t.Fatalf("automated Blueprint sync of a protected datastore's rules: %v", err)
	}
	assertBlueprintDatastoreAccess(t, svc, result, false, nil)
}

// w31/220: member-authenticated DeployStack changing envVars or toggling
// maintenanceMode on an existing protected service refuses a non-Admin
// Developer with 403 PROTECTED_ENVIRONMENT_ADMIN_REQUIRED BEFORE any CR patch,
// store intent write, or deploy row is written.
func TestDeployStackProtectedServiceEnvVarsAndMaintenanceModeAtomicRefusal(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("envVars refused with zero writes", func(t *testing.T) {
		rec := &recordingStore{protectedStatus: map[string]string{"srv-1": core.ProtectedStatusProtected}}
		existing := inProtectedEnvironment(managedApp("web", "srv-1"))
		existing.Spec.Image = "nginx:1"
		existing.Spec.HealthCheckPath = "/healthz"
		svc, cl := newService(rec, existing)
		asNonAdmin(svc)

		_, err := svc.DeployStack(ctxAs("user-dev"), DeployRequest{Manifest: `services:
  - name: web
    type: web
    runtime: image
    image:
      url: nginx:1
    healthCheckPath: /v2
    envVars:
      - key: INJECTED
        value: bad
`})
		if !adminOnlyRefusal(err) {
			t.Fatalf("DeployStack changing protected envVars = %v, want PROTECTED_ENVIRONMENT_ADMIN_REQUIRED", err)
		}
		got := getApp(t, cl, "web")
		if len(got.Spec.Env) != 0 || got.Spec.HealthCheckPath != "/healthz" || got.Spec.RestartedAt != "" || got.Annotations[appv1alpha1.AnnotationReleaseGeneration] != "" {
			t.Fatalf("refused envVars DeployStack mutated app: env=%+v health=%q restarted=%q relGen=%q", got.Spec.Env, got.Spec.HealthCheckPath, got.Spec.RestartedAt, got.Annotations[appv1alpha1.AnnotationReleaseGeneration])
		}
		if len(rec.tierCalls) != 0 {
			t.Fatalf("refused envVars DeployStack persisted intent: tierCalls=%+v", rec.tierCalls)
		}
	})

	t.Run("mixed healthCheckPath and maintenanceMode refused with zero partial writes", func(t *testing.T) {
		rec := &recordingStore{protectedStatus: map[string]string{"srv-1": core.ProtectedStatusProtected}}
		existing := inProtectedEnvironment(managedApp("web", "srv-1"))
		existing.Spec.Image = "nginx:1"
		existing.Spec.Tier = "starter"
		existing.Spec.HealthCheckPath = "/healthz"
		svc, cl := newService(rec, existing)
		asNonAdmin(svc)

		_, err := svc.DeployStack(ctxAs("user-dev"), DeployRequest{Manifest: `services:
  - name: web
    type: web
    runtime: image
    plan: standard
    image:
      url: nginx:1
    healthCheckPath: /changed
    maintenanceMode:
      enabled: true
`})
		if !adminOnlyRefusal(err) {
			t.Fatalf("DeployStack toggling protected maintenanceMode = %v, want PROTECTED_ENVIRONMENT_ADMIN_REQUIRED", err)
		}
		got := getApp(t, cl, "web")
		if got.Spec.HealthCheckPath != "/healthz" || got.Spec.Tier != "starter" || got.Spec.MaintenanceMode != nil || got.Spec.RestartedAt != "" || got.Annotations[appv1alpha1.AnnotationReleaseGeneration] != "" {
			t.Fatalf("refused maintenanceMode DeployStack committed partial write: health=%q tier=%q maint=%+v restarted=%q relGen=%q", got.Spec.HealthCheckPath, got.Spec.Tier, got.Spec.MaintenanceMode, got.Spec.RestartedAt, got.Annotations[appv1alpha1.AnnotationReleaseGeneration])
		}
		if len(rec.tierCalls) != 0 {
			t.Fatalf("refused maintenanceMode DeployStack persisted intent: tierCalls=%+v", rec.tierCalls)
		}

		// Automated push auto-sync (no member identity, core.WithBlueprintSync) still succeeds on the exact same manifest.
		svc.Authz = nil
		syncCtx := core.WithBlueprintSync(core.WithActingTenant(ctx, core.DefaultTenant))
		if _, err := svc.DeployStack(syncCtx, DeployRequest{Manifest: `services:
  - name: web
    type: web
    runtime: image
    plan: standard
    image:
      url: nginx:1
    healthCheckPath: /changed
    maintenanceMode:
      enabled: true
`}); err != nil {
			t.Fatalf("automated Blueprint sync toggling maintenanceMode: %v", err)
		}
		got = getApp(t, cl, "web")
		if got.Spec.HealthCheckPath != "/changed" || got.Spec.Tier != "standard" || got.Spec.MaintenanceMode == nil || !got.Spec.MaintenanceMode.Enabled {
			t.Fatalf("auto-sync did not apply changes: health=%q tier=%q maint=%+v", got.Spec.HealthCheckPath, got.Spec.Tier, got.Spec.MaintenanceMode)
		}

		// Workspace Admin member-authenticated DeployStack also succeeds.
		asAdmin(svc)
		if _, err := svc.DeployStack(ctxAs("user-admin"), DeployRequest{Manifest: `services:
  - name: web
    type: web
    runtime: image
    plan: standard
    image:
      url: nginx:1
    healthCheckPath: /changed
    maintenanceMode:
      enabled: false
`}); err != nil {
			t.Fatalf("Admin DeployStack toggling maintenanceMode: %v", err)
		}
		got = getApp(t, cl, "web")
		if got.Spec.MaintenanceMode != nil && got.Spec.MaintenanceMode.Enabled {
			t.Fatalf("Admin DeployStack did not disable maintenanceMode: %+v", got.Spec.MaintenanceMode)
		}
	})
}
