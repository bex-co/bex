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
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/envgroups"
	"github.com/bex-co/bex/lego/backend/internal/envgroups/envgroupstest"
	"github.com/bex-co/bex/lego/backend/internal/secrets"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w8/300: a sync's plan of an existing service probed only the file's literal
// env vars. References resolve at apply (resolveServiceRefs), so a sync that
// added a fromDatabase, Key Value or fromService host variable, or pointed one
// at another target, planned no envVars change and the approval applied it
// unlisted. render-examples/flue's sessionStore branch is the live case.

// refsManifest is a stack whose web service holds a literal plus refs, beside
// the databases db and db2, the service api, and any extra resources.
func refsManifest(refs, extraServices, extraDatabases string) string {
	return `
services:
  - name: web
    type: web
    runtime: image
    image: {url: nginx:1.27}
    envVars:
      - {key: APP_ENV, value: prod}` + refs + `
  - {name: api, type: web, runtime: image, image: {url: nginx:1.27}}` + extraServices + `
databases:
  - name: db
  - name: db2` + extraDatabases + "\n"
}

func dbRef(name string) string {
	return "\n      - {key: DATABASE_URL, fromDatabase: {name: " + name + ", property: connectionString}}"
}

func keyValueRef(name string) string {
	return "\n      - {key: CACHE_URL, fromService: {name: " + name + ", type: keyvalue, property: connectionString}}"
}

func hostRefTo(name string) string {
	return "\n      - {key: API_HOST, fromService: {name: " + name + ", type: web, property: host}}"
}

const (
	api2Service   = "\n  - {name: api2, type: web, runtime: image, image: {url: nginx:1.27}}"
	freshDatabase = "\n  - name: fresh"
)

// newRefsPlanService has applied deployed, beside two Key Values the file
// does not declare.
func newRefsPlanService(t *testing.T, deployed string) (*Service, context.Context) {
	t.Helper()
	svc, cl := newService(nil)
	ctx := context.Background()
	for _, name := range []string{"cache", "cache2"} {
		keyValue := &appv1alpha1.KeyValue{
			ObjectMeta: metav1.ObjectMeta{Name: "red-" + name, Namespace: "default"},
			Spec:       appv1alpha1.KeyValueSpec{Name: name},
		}
		if err := cl.Create(ctx, keyValue); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: deployed}); err != nil {
		t.Fatalf("DeployStack: %v", err)
	}
	return svc, ctx
}

func TestBlueprintPlanListsAReferenceItWillAddOrRetarget(t *testing.T) {
	cases := []struct {
		name, deployed, planned string
		created                 string // a resource the planned sync creates
	}{
		{name: "adds fromDatabase", deployed: refsManifest("", "", ""), planned: refsManifest(dbRef("db"), "", "")},
		{name: "adds a Key Value reference", deployed: refsManifest("", "", ""), planned: refsManifest(keyValueRef("cache"), "", "")},
		{name: "adds a host reference", deployed: refsManifest("", "", ""), planned: refsManifest(hostRefTo("api"), "", "")},
		// The slug is minted at create, so the apply's second pass writes it.
		{name: "adds a host reference to a service the sync creates", deployed: refsManifest("", "", ""), planned: refsManifest(hostRefTo("api2"), api2Service, ""), created: "api2"},
		{name: "points fromDatabase at another database", deployed: refsManifest(dbRef("db"), "", ""), planned: refsManifest(dbRef("db2"), "", "")},
		// flue's shape: the database's Secret is named only once the apply
		// mints its id.
		{name: "points fromDatabase at a database the sync creates", deployed: refsManifest(dbRef("db"), "", ""), planned: refsManifest(dbRef("fresh"), "", freshDatabase), created: "fresh"},
		{name: "points a Key Value reference at another Key Value", deployed: refsManifest(keyValueRef("cache"), "", ""), planned: refsManifest(keyValueRef("cache2"), "", "")},
		{name: "points a host reference at another service", deployed: refsManifest(hostRefTo("api"), api2Service, ""), planned: refsManifest(hostRefTo("api2"), api2Service, "")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, ctx := newRefsPlanService(t, tc.deployed)
			actions := planActionsForTest(ctx, t, svc, tc.planned)
			web := planAction(t, actions, "web")
			if web.Operation != BlueprintPlanUpdate || len(web.ChangedFields) != 1 || web.ChangedFields[0].Path != "envVars" {
				t.Fatalf("web plan = %+v, want an update of envVars alone", web)
			}
			if tc.created != "" {
				if created := planAction(t, actions, tc.created); created.Operation != BlueprintPlanCreate {
					t.Fatalf("%s plan = %+v, want a create", tc.created, created)
				}
			}
		})
	}
}

func TestBlueprintPlanOfAppliedReferencesIsNoChange(t *testing.T) {
	manifest := refsManifest(dbRef("db")+keyValueRef("cache")+hostRefTo("api"), "", "")
	svc, ctx := newRefsPlanService(t, manifest)
	if web := planAction(t, planActionsForTest(ctx, t, svc, manifest), "web"); web.Operation != BlueprintPlanNoop || len(web.ChangedFields) != 0 {
		t.Fatalf("re-plan of the applied file = %+v, want no change", web)
	}
}

// A reference to a database neither declared nor in the workspace is the
// apply's refusal; the plan says so rather than planning an envVars update.
func TestBlueprintPlanRefusesAReferenceToNothing(t *testing.T) {
	svc, ctx := newRefsPlanService(t, refsManifest("", "", ""))
	st, _, err := compileStack(DeployRequest{Manifest: refsManifest(dbRef("nowhere"), "", "")})
	if err != nil {
		t.Fatal(err)
	}
	resolver, err := newBlueprintActionResolver(ctx, svc, st, svc.newWorkspaceSnapshot(ctx))
	if err != nil {
		t.Fatal(err)
	}
	web, ok := parsedBlueprintService(resolver.parsed, "web")
	if !ok {
		t.Fatal("web not parsed")
	}
	if _, _, err := resolver.withPlannedRefs(web); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("withPlannedRefs = %v, want the apply's ErrBadRequest", err)
	}
}

// w36/m952 t001 (w34-routine/307): the apply writes an existing service's
// fromGroup links and its generateValue and sync: false keys beside its spec
// (LinkEnvGroup, SeedEnvVars), and the plan probed the spec alone. A file
// whose only change was one of them planned no change, so a sync waiting for
// approval settled no_changes and never applied it. Render's plan names each:
// "Add environment group <eg> to ..." and "Create environment variable with
// key <key> for ...".

// envWritesBase declares the group shared and the service web, which links
// nothing and holds only APP_ENV; envWritesWith adds entries to web.
const envWritesBase = `envVarGroups:
  - name: shared
    envVars: [{key: GROUP_VALUE, value: group}]
services:
  - name: web
    type: web
    runtime: image
    image: {url: nginx:1.27}
    envVars:
      - {key: APP_ENV, value: prod}`

func envWritesWith(entries ...string) string {
	out := envWritesBase
	for _, e := range entries {
		out += "\n      - " + e
	}
	return out + "\n"
}

// seedValue is a sync: false entry's value, which no plan may carry.
const seedValue = "seed-value-7f3a"

// newEnvWritesPlanService has applied envWritesBase through the real env-group
// and secrets services, which serve the apply's seams in production.
func newEnvWritesPlanService(t *testing.T) (*Service, *secrets.Service, context.Context) {
	t.Helper()
	base := &core.Base{Client: fakeClient(), Namespace: "default", Workspace: coretest.Workspaces{core.DefaultTenant}}
	kv := newMemKV()
	groups := &envgroups.Service{Base: base, Store: kv, Groups: envgroupstest.New()}
	sec := &secrets.Service{Base: base, Store: kv}
	svc := &Service{Base: base, EnvGroups: groups, EnvGroupWritesOwed: envgroups.GroupWritesOwed(groups), EnvSeeder: sec, EnvNames: sec}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "owner", Method: "session"})
	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: envWritesWith()}); err != nil {
		t.Fatalf("first apply: %v", err)
	}
	return svc, sec, ctx
}

// webPlan validates manifest and returns web's action and the whole answer.
func webPlan(ctx context.Context, t *testing.T, svc *Service, manifest string) (BlueprintPlanAction, string) {
	t.Helper()
	v, err := svc.ValidateBlueprint(ctx, "", manifest, "")
	if err != nil || !v.Valid || v.Plan == nil {
		t.Fatalf("validation = %+v, %v; want valid", v, err)
	}
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return planAction(t, v.Plan.Actions, "web"), string(raw)
}

func TestBlueprintPlanListsTheEnvWritesBesideTheSpec(t *testing.T) {
	const (
		link     = "{fromGroup: shared}"
		generate = "{key: SESSION_SECRET, generateValue: true}"
		seed     = "{key: SEEDED, value: " + seedValue + ", sync: false}"
	)
	freshGroup := strings.Replace(envWritesBase, "services:", "  - name: fresh\n    envVars: [{key: OTHER, value: x}]\nservices:", 1)
	cases := []struct {
		name, planned, message string
	}{
		{"links an existing group", envWritesWith(link), "adds environment group shared"},
		{"links a group the sync creates", freshGroup + "\n      - {fromGroup: fresh}\n", "adds environment group fresh"},
		{"mints a generateValue key", envWritesWith(generate), "creates environment variable SESSION_SECRET"},
		{"seeds a sync: false value", envWritesWith(seed), "creates environment variable SEEDED"},
		{"all three", envWritesWith(link, generate, seed), "adds environment group shared; creates environment variables SEEDED, SESSION_SECRET"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, sec, ctx := newEnvWritesPlanService(t)
			web, raw := webPlan(ctx, t, svc, tc.planned)
			if web.Operation != BlueprintPlanUpdate || len(web.ChangedFields) != 1 || web.ChangedFields[0].Path != "envVars" || web.Message != tc.message {
				t.Fatalf("web plan = %+v, want an update of envVars saying %q", web, tc.message)
			}
			if strings.Contains(raw, seedValue) {
				t.Fatalf("the plan carries a variable's value: %s", raw)
			}
			// The sync the plan promised writes the change, and then the
			// same file changes nothing.
			if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: tc.planned}); err != nil {
				t.Fatalf("apply: %v", err)
			}
			if web, _ := webPlan(ctx, t, svc, tc.planned); web.Operation != BlueprintPlanNoop || len(web.ChangedFields) != 0 || web.Message != "" {
				t.Fatalf("re-plan of the applied file = %+v, want no change", web)
			}
			names, err := sec.ListEnvVarNames(ctx, "web")
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(tc.planned, "SESSION_SECRET") && !slices.Contains(names, "SESSION_SECRET") {
				t.Errorf("web holds %v, want SESSION_SECRET minted", names)
			}
		})
	}
}

// A key the service already holds is not created again (seed-once), whatever
// the file says about its value, so it plans no change.
func TestBlueprintPlanOfAKeyTheServiceHoldsIsNoChange(t *testing.T) {
	svc, sec, ctx := newEnvWritesPlanService(t)
	if _, err := sec.SetEnvVar(ctx, "web", "SESSION_SECRET", secrets.EnvVarWrite{Value: "dashboard", ValueSet: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := sec.SetEnvVar(ctx, "web", "SEEDED", secrets.EnvVarWrite{Value: "dashboard", ValueSet: true}); err != nil {
		t.Fatal(err)
	}
	manifest := envWritesWith("{key: SESSION_SECRET, generateValue: true}", "{key: SEEDED, value: "+seedValue+", sync: false}")
	if web, _ := webPlan(ctx, t, svc, manifest); web.Operation != BlueprintPlanNoop || len(web.ChangedFields) != 0 {
		t.Fatalf("web plan = %+v, want no change for keys it holds", web)
	}
}

// A caller refused the service's variable names (w36/m921) learns nothing
// from the plan: every declared key is listed as a possible creation, and the
// answer is the same whether the service holds the key or not. Nor do they
// learn its values: the file's literal APP_ENV is a possible change too
// (w34-routine/219).
func TestBlueprintPlanOfUnreadableNamesTellsNothing(t *testing.T) {
	svc, sec, owner := newEnvWritesPlanService(t)
	manifest := envWritesWith("{key: SESSION_SECRET, generateValue: true}")
	svc.Authz = denyRelationChecker{deny: core.RelCanViewSensitive}
	web, unset := webPlan(owner, t, svc, manifest)
	const want = "may change environment variable APP_ENV (this plan cannot read its value); creates whichever of SESSION_SECRET it does not hold (this plan cannot read its variable names)"
	if web.Operation != BlueprintPlanUpdate || len(web.ChangedFields) != 1 || web.ChangedFields[0].Path != "envVars" || web.Message != want {
		t.Fatalf("a viewer's plan = %+v, want an update of envVars saying %q", web, want)
	}
	svc.Authz = nil
	if _, err := sec.SetEnvVar(owner, "web", "SESSION_SECRET", secrets.EnvVarWrite{Value: "held", ValueSet: true}); err != nil {
		t.Fatal(err)
	}
	svc.Authz = denyRelationChecker{deny: core.RelCanViewSensitive}
	if _, set := webPlan(owner, t, svc, manifest); set != unset {
		t.Fatalf("the plan tells whether web holds SESSION_SECRET:\nunset %s\nset   %s", unset, set)
	}
}

// The plan a person approves is the change the sync makes: a Blueprint whose
// file gains only a group link and a seeded key plans a sync that waits for
// approval, the approval writes both, and the next plan has nothing to do.
func TestBlueprintSyncOfEnvWritesWaitsForApprovalAndAppliesThem(t *testing.T) {
	svc, _, ctx := newOnboardingService(t, envWritesWith())
	groups, seeds := newFakeEnvGroups(), svc.EnvSeeder.(*fakeSeeder)
	svc.EnvGroups, svc.EnvGroupWritesOwed, svc.EnvNames = groups, groups.writesOwed, seeds
	created, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{Name: "stack", OwnerID: "tea-a", Source: RenderBlueprintSource{Repo: "https://github.com/a/app"}})
	if err != nil {
		t.Fatal(err)
	}
	bpID := created.Blueprint.ID
	if _, err := svc.ApproveBlueprint(ctx, bpID, "tea-a", "", nil); err != nil {
		t.Fatalf("approve the create: %v", err)
	}
	svc.GitFetcher = fakeBlueprintFetcher{contents: envWritesWith("{fromGroup: shared}", "{key: SESSION_SECRET, generateValue: true}")}
	planned, err := svc.PlanBlueprint(ctx, bpID, "tea-a")
	if err != nil || planned.PlanningOutcome != PlanningPlanned || planned.Sync == nil {
		t.Fatalf("plan = %+v, %v; want a planned sync waiting for approval", planned, err)
	}
	if web := planAction(t, planned.Sync.Actions, "web"); web.Operation != BlueprintPlanUpdate {
		t.Fatalf("planned web = %+v, want an update", web)
	}
	links, seeded := len(groups.links), len(seeds.seeds)
	if _, err := svc.ApproveBlueprint(ctx, bpID, "tea-a", "", nil); err != nil {
		t.Fatalf("approve: %v", err)
	}
	if len(groups.links) == links || !strings.HasPrefix(groups.links[len(groups.links)-1], "shared->") {
		t.Errorf("links = %v, want the approval to link shared", groups.links)
	}
	if len(seeds.seeds) == seeded || !slices.Equal(seeds.seeds[len(seeds.seeds)-1].generates, []string{"SESSION_SECRET"}) {
		t.Errorf("seeds = %+v, want the approval to mint SESSION_SECRET", seeds.seeds)
	}
	again, err := svc.PlanBlueprint(ctx, bpID, "tea-a")
	if err != nil || again.PlanningOutcome != PlanningNoChanges {
		t.Fatalf("re-plan = %+v, %v; want no_changes", again, err)
	}
}

// rotateDefaultCredentialForTest makes user the default credential of the
// workspace's database named name, as bex-api's create-credential and the
// operator's cutover leave it: a spec.users entry with its own credential
// Secret, and status.secretName on that credential's own connection Secret.
func rotateDefaultCredentialForTest(ctx context.Context, t *testing.T, svc *Service, name, user string) string {
	t.Helper()
	var list appv1alpha1.DatabaseList
	if err := svc.Client.List(ctx, &list); err != nil {
		t.Fatal(err)
	}
	for i := range list.Items {
		db := &list.Items[i]
		if db.Spec.Name != name {
			continue
		}
		userSecret := db.Name + "-user-" + user
		db.Spec.Users = append(db.Spec.Users, appv1alpha1.DatabaseUser{Name: user, SecretName: userSecret, OwnerPrivileges: true})
		db.Spec.DefaultUser = user
		db.Status.SecretName = appv1alpha1.CredentialConnectionSecretName(db.Name, userSecret)
		if err := svc.Client.Update(ctx, db); err != nil {
			t.Fatal(err)
		}
		return db.Status.SecretName
	}
	t.Fatalf("no database %q", name)
	return ""
}

// w8-routine/440: from a database's second credential rotation on, a sync
// planned no_changes, because the operator rewrote one "<id>-default-app"
// Secret in place and the plan compares the Secret a reference names. Every
// credential now has its own Secret, so each rotation's sync plans an envVars
// update, its apply re-points DATABASE_URL, and the next plan is no change. A
// host reference reads CNPG's Secret, which no rotation changes.
func TestBlueprintPlanFollowsEveryCredentialRotation(t *testing.T) {
	manifest := refsManifest(dbRef("db")+"\n      - {key: DATABASE_HOST, fromDatabase: {name: db, property: host}}", "", "")
	svc, ctx := newRefsPlanService(t, manifest)
	refs := func() (url, host string) {
		t.Helper()
		for _, e := range getApp(t, svc.Client, "web").Spec.Env {
			if e.ValueFrom == nil || e.ValueFrom.SecretKeyRef == nil {
				continue
			}
			switch e.Name {
			case "DATABASE_URL":
				url = e.ValueFrom.SecretKeyRef.Name
			case "DATABASE_HOST":
				host = e.ValueFrom.SecretKeyRef.Name
			}
		}
		return url, host
	}
	_, ownerHost := refs()
	for _, user := range []string{"rot1", "rot2", "rot3"} {
		current := rotateDefaultCredentialForTest(ctx, t, svc, "db", user)
		web := planAction(t, planActionsForTest(ctx, t, svc, manifest), "web")
		if web.Operation != BlueprintPlanUpdate || len(web.ChangedFields) != 1 || web.ChangedFields[0].Path != "envVars" {
			t.Fatalf("after rotating to %s, web plan = %+v, want an update of envVars alone", user, web)
		}
		if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: manifest}); err != nil {
			t.Fatalf("sync after rotating to %s: %v", user, err)
		}
		if url, host := refs(); url != current || host != ownerHost {
			t.Fatalf("after the sync DATABASE_URL reads %s and DATABASE_HOST %s, want %s and %s", url, host, current, ownerHost)
		}
		if web := planAction(t, planActionsForTest(ctx, t, svc, manifest), "web"); web.Operation != BlueprintPlanNoop {
			t.Fatalf("re-plan after rotating to %s = %+v, want no change", user, web)
		}
	}
}
