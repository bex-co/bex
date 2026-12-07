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
	"reflect"
	"slices"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// roundTripFixture is one resource of every exportable kind, each carrying the
// fields that make the export non-trivial — a custom domain on the web service
// (the w4/m124 finding), an allow-list on the Key Value, a disk and HA on the
// Postgres.
func roundTripFixture() (*Service, GenerateBlueprintRequest) {
	svcSpec := func(t string) appv1alpha1.AppSpec {
		return appv1alpha1.AppSpec{
			Type: t, Repo: "https://github.com/acme/app", Branch: "main",
			Runtime: "docker", Tier: "starter", Replicas: 1,
		}
	}
	web := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"},
		Spec:       svcSpec(appv1alpha1.TypeWebService),
	}
	// The primary custom domain lives in Spec.Host with its Render-paired www
	// redirect sibling in Spec.Hosts/Spec.HostRedirects (w4/m124, w22/m830):
	// export emits only `blockeden.xyz` and re-planning expands the pair back
	// to match as noop.
	web.Spec.Host = "blockeden.xyz"
	web.Spec.Hosts = []string{"www.blockeden.xyz"}
	web.Spec.HostRedirects = map[string]string{"www.blockeden.xyz": "blockeden.xyz"}
	web.Spec.HealthCheckPath = "/healthz"

	// The MIRROR shape, and the ordinary one: AddDomain appends to Spec.Hosts
	// and never sets Spec.Host, so a service that gained its domains through the
	// API has Host empty and Hosts populated. Flattened it is [a, b]; written
	// back canonically it would become Host=a, Hosts=[b] — a different split of
	// the same set, and therefore a spurious `update` unless the applier
	// compares the SETS. Without this fixture the set-comparison is untested.
	private := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "private", Namespace: "default"},
		Spec:       svcSpec(appv1alpha1.TypePrivateService),
	}
	worker := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "worker", Namespace: "default"},
		Spec:       svcSpec(appv1alpha1.TypeBackgroundWorker),
	}
	cron := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "cron", Namespace: "default"},
		Spec:       svcSpec(appv1alpha1.TypeCronJob),
	}
	cron.Spec.Schedule = "0 * * * *"
	cron.Spec.Command = "./run"

	static := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "site", Namespace: "default"},
		Spec:       svcSpec(appv1alpha1.TypeStaticSite),
	}
	// The MIRROR host shape, and the ordinary one: AddDomain appends to
	// Spec.Hosts and never sets Spec.Host, so a service that gained its domains
	// through the API has Host empty and Hosts populated. Flattened it is
	// [a, b]; written back canonically it would become Host=a, Hosts=[b] — a
	// different split of the same set, and therefore a spurious `update` unless
	// the applier compares the SETS. Without this the set-comparison is
	// untested. (It goes on the static site because a private service has no
	// ingress and is refused domains outright.)
	static.Spec.Hosts = []string{"a.example.com", "b.example.com"}
	static.Spec.PublishPath = "dist"
	static.Spec.BuildCommand = "npm run build"
	static.Spec.Runtime = ""

	// An App that predates spec.type: the CRD treats an empty type as a web
	// service, so its export must re-plan as noop too (w21/030).
	legacy := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "legacy", Namespace: "default"},
		Spec:       svcSpec(""),
	}

	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-rt", Namespace: "default"},
		Spec: appv1alpha1.DatabaseSpec{
			Name: "rt-db", Plan: "1c-2g", StorageGB: 10, Version: "16", HighAvailability: true,
		},
	}
	kv := &appv1alpha1.KeyValue{
		ObjectMeta: metav1.ObjectMeta{Name: "red-rt", Namespace: "default"},
		Spec: appv1alpha1.KeyValueSpec{
			Name: "rt-cache", Plan: "standard", MaxmemoryPolicy: "allkeys-lru",
		},
	}
	cl := fakeClient(web, private, worker, cron, static, legacy, db, kv)
	svc := &Service{Base: &core.Base{Client: cl, Namespace: "default"}, EnvNames: fakeEnvNames{}}
	return svc, GenerateBlueprintRequest{
		ServiceIDs:  []string{"web", "private", "worker", "cron", "site", "legacy"},
		PostgresIDs: []string{"dpg-rt"},
		KeyValueIDs: []string{"red-rt"},
	}
}

// TestGeneratedBlueprintRePlansAsNoop is w4/m124's definition of done, and the
// guard the milestone asks for: export → validate is a CLOSED loop.
//
// A user's first move with Blueprints is to export the stack they already run,
// commit it, and connect it. Live on 2026-09-21 that manifest re-planned as
// `update` for the web service and the Key Value — the plan proposed to modify
// the very resources it had just described. A plan nobody believes is a plan
// nobody reads, which is worse than no plan at the moment one of the actions is
// real.
//
// Two distinct causes sat behind it, both of the same shape — the exporter and
// the planner disagreeing about how a value is represented:
//   - `domains:` is one flat list, but the spec keeps the primary host in
//     Spec.Host and the rest in Spec.Hosts. The create path has no Host field,
//     so the whole list arrived in Hosts and the planner moved the domain out
//     of Host every time.
//   - a declared `ipAllowList: []` cloned to an empty NON-nil slice, while the
//     live CR reads back nil (Kubernetes drops empty slices), and
//     reflect.DeepEqual(nil, []T{}) is false.
func TestGeneratedBlueprintRePlansAsNoop(t *testing.T) {
	svc, req := roundTripFixture()
	ctx := context.Background()

	out, err := svc.GenerateBlueprint(ctx, req)
	if err != nil {
		t.Fatalf("GenerateBlueprint: %v", err)
	}
	// The finding's own trigger must actually be in the exported file, or this
	// test would pass for the wrong reason.
	for _, host := range []string{"blockeden.xyz", "a.example.com", "b.example.com"} {
		if !strings.Contains(out.Manifest, host) {
			t.Fatalf("fixture did not export %s, so the regression is not exercised:\n%s", host, out.Manifest)
		}
	}

	v, err := svc.ValidateBlueprint(ctx, "", out.Manifest, "")
	if err != nil || !v.Valid {
		t.Fatalf("bex's own export must validate: %+v err=%v", v, err)
	}
	if v.Plan == nil {
		t.Fatal("validation returned no plan")
	}
	plan := *v.Plan
	if len(plan.Actions) == 0 {
		t.Fatal("plan produced no actions at all — the resources were not matched")
	}
	for _, action := range plan.Actions {
		if action.Operation != BlueprintPlanNoop {
			t.Errorf("%s %q re-plans as %q with changedFields %v — bex's own export does not describe its own source",
				action.Kind, action.Name, action.Operation, fieldPaths(action.ChangedFields))
		}
	}
}

func TestGeneratedBlueprintPreservesDatastoreExternalAccess(t *testing.T) {
	t.Parallel()
	rules := []appv1alpha1.IPAllowEntry{
		{CIDR: "203.0.113.7/32", Description: "office"},
		{CIDR: "2001:db8::7/128", Description: "office-v6"},
	}
	for _, tc := range []struct {
		name      string
		public    bool
		stored    []appv1alpha1.IPAllowEntry
		exported  []appv1alpha1.IPAllowEntry
		firstPlan BlueprintPlanOperation
	}{
		{"private", false, nil, nil, BlueprintPlanNoop},
		{"private with inactive rules", false, rules, nil, BlueprintPlanUpdate},
		{"public with rules", true, rules, rules, BlueprintPlanNoop},
		{"legacy unrestricted public", true, nil, []appv1alpha1.IPAllowEntry{{CIDR: "0.0.0.0/0"}, {CIDR: "::/0"}}, BlueprintPlanUpdate},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			db := &appv1alpha1.Database{
				ObjectMeta: metav1.ObjectMeta{Name: "dpg-access", Namespace: "default"},
				Spec: appv1alpha1.DatabaseSpec{
					Name: "access-db", Plan: "free", Public: tc.public, IPAllowList: slices.Clone(tc.stored),
					EnvironmentIPAllowList: []string{"10.0.0.0/8"},
				},
			}
			kv := &appv1alpha1.KeyValue{
				ObjectMeta: metav1.ObjectMeta{Name: "red-access", Namespace: "default"},
				Spec: appv1alpha1.KeyValueSpec{
					Name: "access-cache", Plan: "free", Public: tc.public, IPAllowList: slices.Clone(tc.stored),
					EnvironmentIPAllowList: []string{"10.0.0.0/8"},
				},
			}
			svc, _ := newService(nil)
			svc.Client = fakeClient(db, kv)
			exported, err := svc.GenerateBlueprint(ctx, GenerateBlueprintRequest{
				PostgresIDs: []string{db.Name}, KeyValueIDs: []string{kv.Name},
			})
			if err != nil {
				t.Fatal(err)
			}
			parsed := parseBlueprintStackForTest(t, exported.Manifest)
			if len(parsed.databases) != 1 || len(parsed.keyValues) != 1 {
				t.Fatalf("export omitted datastores: %s", exported.Manifest)
			}
			if _, present := parsed.databases[0].fields["ipAllowList"]; !present {
				t.Fatal("exported Postgres policy must be explicit, including private access")
			}
			if !slices.Equal(parsed.databases[0].spec.IPAllowList, tc.exported) || !slices.Equal(parsed.keyValues[0].spec.IPAllowList, tc.exported) {
				t.Fatalf("export changed effective datastore rules: %s", exported.Manifest)
			}
			assertBlueprintDatastorePlan(t, svc, exported.Manifest, tc.firstPlan)
			if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: exported.Manifest}); err != nil {
				t.Fatal(err)
			}
			gotDB := &appv1alpha1.Database{}
			if err := svc.Client.Get(ctx, client.ObjectKeyFromObject(db), gotDB); err != nil {
				t.Fatal(err)
			}
			gotKV := &appv1alpha1.KeyValue{}
			if err := svc.Client.Get(ctx, client.ObjectKeyFromObject(kv), gotKV); err != nil {
				t.Fatal(err)
			}
			db.Spec.IPAllowList = tc.exported
			kv.Spec.IPAllowList = tc.exported
			if !reflect.DeepEqual(db.Spec, gotDB.Spec) || !reflect.DeepEqual(kv.Spec, gotKV.Spec) {
				t.Fatalf("adoption changed access or unrelated state: Postgres=%+v Key Value=%+v", gotDB.Spec, gotKV.Spec)
			}
			assertBlueprintDatastorePlan(t, svc, exported.Manifest, BlueprintPlanNoop)

			fresh, _ := newService(nil)
			created, err := fresh.DeployStack(ctx, DeployRequest{Manifest: exported.Manifest})
			if err != nil {
				t.Fatal(err)
			}
			assertBlueprintDatastoreAccess(t, fresh, created, tc.public, tc.exported)
		})
	}
}

// TestPlanNamesOnlyTheFieldThatChanged is the other half: the loop being closed
// must not come from a planner that stopped noticing things. Until w4/m124
// changedFields listed every field the MANIFEST DECLARED, so two key-value
// manifests differing in maxmemoryPolicy produced byte-identical plans — a
// field list that does not depend on the diff is not a diff.
func TestPlanNamesOnlyTheFieldThatChanged(t *testing.T) {
	svc, req := roundTripFixture()
	ctx := context.Background()
	out, err := svc.GenerateBlueprint(ctx, req)
	if err != nil {
		t.Fatalf("GenerateBlueprint: %v", err)
	}

	for _, tc := range []struct {
		name      string
		from, to  string
		wantKind  BlueprintResourceKind
		wantField string
	}{
		{"key value eviction policy", "maxmemoryPolicy: allkeys-lru", "maxmemoryPolicy: noeviction", BlueprintResourceKeyValue, "maxmemoryPolicy"},
		{"postgres plan", "plan: 1c-2g", "plan: basic-4gb", BlueprintResourcePostgres, "plan"},
		{"service health check", "healthCheckPath: /healthz", "healthCheckPath: /live", BlueprintResourceService, "healthCheckPath"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if !strings.Contains(out.Manifest, tc.from) {
				// The fixture is controlled; a missing field means the exporter
				// dropped it, which is the regression this test exists to catch.
				t.Fatalf("exported manifest does not contain %q — the field was dropped:\n%s", tc.from, out.Manifest)
			}
			changed := strings.Replace(out.Manifest, tc.from, tc.to, 1)
			v, err := svc.ValidateBlueprint(ctx, "", changed, "")
			if err != nil || v.Plan == nil {
				t.Fatalf("ValidateBlueprint: %+v err=%v", v, err)
			}
			plan := *v.Plan
			var updates int
			for _, action := range plan.Actions {
				if action.Operation == BlueprintPlanNoop {
					continue
				}
				updates++
				// The change belongs to the perturbed resource, not one that
				// happens to declare a field of the same name.
				if action.Kind != tc.wantKind {
					t.Errorf("%s %q is planned as %s, want only the %s to change", action.Kind, action.Name, action.Operation, tc.wantKind)
				}
				paths := fieldPaths(action.ChangedFields)
				// Exactly the perturbed field — not the declared set, and
				// never the match key, which cannot have changed.
				if len(paths) != 1 || paths[0] != tc.wantField {
					t.Errorf("%s %q changedFields = %v, want exactly [%s]", action.Kind, action.Name, paths, tc.wantField)
				}
			}
			if updates == 0 {
				t.Error("a real change was not detected at all — the planner has gone blind")
			}
		})
	}
}

func fieldPaths(changes []BlueprintFieldChange) []string {
	out := make([]string, 0, len(changes))
	for _, c := range changes {
		out = append(out, c.Path)
	}
	return out
}

// TestBlueprintStillDetectsARealTypeChange guards the w21/030 normalization: an
// empty spec.type is a web service, but a real type change still plans an
// update that names `type`.
func TestBlueprintStillDetectsARealTypeChange(t *testing.T) {
	svc, req := roundTripFixture()
	ctx := context.Background()
	out, err := svc.GenerateBlueprint(ctx, req)
	if err != nil {
		t.Fatalf("GenerateBlueprint: %v", err)
	}
	// The legacy web App is exported as `type: web`; declare it private instead.
	head, tail, found := strings.Cut(out.Manifest, "name: legacy")
	if !found {
		t.Fatalf("exported manifest has no legacy entry:\n%s", out.Manifest)
	}
	manifest := head + "name: legacy" + strings.Replace(tail, "type: web", "type: pserv", 1)
	if manifest == out.Manifest {
		t.Fatalf("legacy entry has no `type: web` to change:\n%s", out.Manifest)
	}
	v, err := svc.ValidateBlueprint(ctx, "", manifest, "")
	if err != nil || v.Plan == nil {
		t.Fatalf("validate: %+v err=%v", v, err)
	}
	for _, action := range v.Plan.Actions {
		if action.Name == "legacy" {
			if action.Operation != BlueprintPlanUpdate || !slices.Contains(fieldPaths(action.ChangedFields), "type") {
				t.Fatalf("a real type change re-plans as %q %v, want update naming type", action.Operation, fieldPaths(action.ChangedFields))
			}
			return
		}
	}
	t.Fatal("no plan action for the legacy service")
}
