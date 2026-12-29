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
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

type stubEnvGroups struct {
	EnvGroupApplier
	byName map[string]string
}

func (s stubEnvGroups) GroupIDsByName(context.Context) (map[string]string, error) {
	return s.byName, nil
}

func TestBlueprintPlanActionEnrichedCreateAndUpdateAndNoSecretLeak(t *testing.T) {
	tenantID := "tea-plan-values"
	ctx := core.WithIdentity(core.WithWorkspace(context.Background(), tenantID), core.Identity{Subject: "user-test", Method: "session"})
	ws := fakeWorkspace{"user-test": tenantID}
	allowView := &relationChecker{allow: map[string]bool{core.RelCanView: true}}

	const secretSentinel = "SUPER_SECRET_TOKEN_DO_NOT_LEAK_719"

	// 1) Create actions across all 5 service types, Postgres, Key Value, Build Source, Env Group.
	createManifest := `
buildSources:
  - name: shared-src
    git:
      repo: https://github.com/bex-co/hello
      branch: main
      runtime: go
      buildCommand: go build -o app .
envVarGroups:
  - name: shared-env
    envVars:
      - key: API_SECRET
        value: ` + secretSentinel + `
databases:
  - name: app-db
    plan: basic-256mb
services:
  - type: web
    name: web-app
    plan: starter
    buildSource: shared-src
    startCommand: ./app
    envVars:
      - key: SECRET_KEY
        value: ` + secretSentinel + `
  - type: pserv
    name: priv-app
    runtime: go
    plan: standard
    repo: https://github.com/bex-co/hello
    buildCommand: go build -o app .
    startCommand: ./app
  - type: worker
    name: bg-worker
    runtime: go
    plan: starter
    repo: https://github.com/bex-co/hello
    buildCommand: go build -o app .
    startCommand: ./app
  - type: cron
    name: nightly
    runtime: go
    plan: starter
    schedule: "0 0 * * *"
    repo: https://github.com/bex-co/hello
    buildCommand: go build -o app .
    startCommand: ./app
  - type: web
    name: docs-site
    runtime: static
    repo: https://github.com/bex-co/hello
    buildCommand: npm run build
    staticPublishPath: dist
  - type: keyvalue
    name: cache-kv
    plan: starter
    ipAllowList: []
`
	k8sClient := fakeClient()
	svc := &Service{
		Base:      &core.Base{Client: k8sClient, Namespace: tenantID, Workspace: ws, Authz: allowView},
		EnvGroups: stubEnvGroups{byName: map[string]string{}},
	}
	v, err := svc.ValidateBlueprint(ctx, tenantID, createManifest, "")
	if err != nil {
		t.Fatalf("ValidateBlueprint(create): %v", err)
	}
	if !v.Valid || v.Plan == nil {
		t.Fatalf("create manifest invalid: %+v", v.Errors)
	}
	rawCreate, err := json.Marshal(v.Plan)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rawCreate), secretSentinel) {
		t.Fatalf("create plan leaked secret sentinel: %s", rawCreate)
	}
	byName := map[string]BlueprintPlanAction{}
	for _, a := range v.Plan.Actions {
		byName[a.Name] = a
	}
	for _, want := range []struct {
		name, kind, svcType, plan, bs string
	}{
		{"web-app", "service", appv1alpha1.TypeWebService, "starter", "shared-src"},
		{"priv-app", "service", appv1alpha1.TypePrivateService, "standard", ""},
		{"bg-worker", "service", appv1alpha1.TypeBackgroundWorker, "starter", ""},
		{"nightly", "service", appv1alpha1.TypeCronJob, "starter", ""},
		{"docs-site", "service", appv1alpha1.TypeStaticSite, "", ""},
		{"app-db", "postgres", "", "basic-256mb", ""},
		{"cache-kv", "key_value", "", "starter", ""},
		{"shared-src", "build_source", "", "", ""},
		{"shared-env", "env_var_group", "", "", ""},
	} {
		got, ok := byName[want.name]
		if !ok {
			t.Fatalf("missing action for %q in %+v", want.name, v.Plan.Actions)
		}
		if got.Operation != BlueprintPlanCreate || string(got.Kind) != want.kind {
			t.Errorf("%s: op=%q kind=%q, want create/%s", want.name, got.Operation, got.Kind, want.kind)
		}
		if got.ServiceType != want.svcType {
			t.Errorf("%s: serviceType=%q, want %q", want.name, got.ServiceType, want.svcType)
		}
		if got.Plan != want.plan {
			t.Errorf("%s: plan=%q, want %q", want.name, got.Plan, want.plan)
		}
		if got.BuildSource != want.bs {
			t.Errorf("%s: buildSource=%q, want %q", want.name, got.BuildSource, want.bs)
		}
	}

	// 2) Update actions on existing Service, Postgres, and Key Value with allowlisted
	// From/To values while envVars stays value-free.
	existingApp := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "web-app",
			Namespace: tenantID,
			Labels: map[string]string{
				core.LabelTenant: tenantID,
				"app.bex.co/id":  "srv-web-app",
			},
		},
		Spec: appv1alpha1.AppSpec{
			DisplayName:       "web-app",
			Type:              appv1alpha1.TypeWebService,
			Runtime:           "go",
			Builder:           "native",
			Repo:              "https://github.com/bex-co/hello",
			Branch:            "main",
			BuildCommand:      "go build -o app .",
			StartCommand:      "./app",
			Tier:              "starter",
			Replicas:          1,
			AutoDeploy:        true,
			AutoDeployTrigger: "commit",
			HealthCheckPath:   "/health",
		},
	}
	existingDB := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "dpg-app-db",
			Namespace: tenantID,
			Labels:    map[string]string{core.LabelTenant: tenantID},
		},
		Spec: appv1alpha1.DatabaseSpec{
			Name:             "app-db",
			Plan:             "basic-256mb",
			StorageGB:        5,
			HighAvailability: false,
			DiskAutoscaling:  false,
			Pooler:           false,
		},
	}
	existingKV := &appv1alpha1.KeyValue{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "red-cache-kv",
			Namespace: tenantID,
			Labels:    map[string]string{core.LabelTenant: tenantID},
		},
		Spec: appv1alpha1.KeyValueSpec{
			Name:            "cache-kv",
			Plan:            "starter",
			MaxmemoryPolicy: "allkeys-lru",
			PersistenceMode: "journal-snapshot",
		},
	}
	k8sUpdate := fakeClient(existingApp, existingDB, existingKV)
	svcUpdate := &Service{
		Base: &core.Base{Client: k8sUpdate, Namespace: tenantID, Workspace: ws, Authz: allowView},
		// The update turns checksPass on, which validate gates as the sync does.
		Checks: &fakeChecks{permitted: true},
	}
	updateManifest := `
databases:
  - name: app-db
    plan: basic-1gb
    diskSizeGB: 20
    storageAutoscalingEnabled: true
services:
  - type: web
    name: web-app
    runtime: go
    plan: standard
    repo: https://github.com/bex-co/hello
    branch: release
    buildCommand: go build -o app .
    startCommand: ./app
    numInstances: 3
    healthCheckPath: /readyz
    autoDeployTrigger: checksPass
    envVars:
      - key: SECRET_KEY
        value: ` + secretSentinel + `
  - type: keyvalue
    name: cache-kv
    plan: standard
    maxmemoryPolicy: noeviction
    persistenceMode: off
    ipAllowList: []
`
	vu, err := svcUpdate.ValidateBlueprint(ctx, tenantID, updateManifest, "")
	if err != nil {
		t.Fatalf("ValidateBlueprint(update): %v", err)
	}
	if !vu.Valid || vu.Plan == nil {
		t.Fatalf("update manifest invalid: %+v", vu.Errors)
	}
	rawUpdate, err := json.Marshal(vu.Plan)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rawUpdate), secretSentinel) {
		t.Fatalf("update plan leaked secret sentinel: %s", rawUpdate)
	}
	byName = map[string]BlueprintPlanAction{}
	for _, a := range vu.Plan.Actions {
		byName[a.Name] = a
	}

	changesByPath := func(a BlueprintPlanAction) map[string]BlueprintFieldChange {
		m := map[string]BlueprintFieldChange{}
		for _, c := range a.ChangedFields {
			m[c.Path] = c
		}
		return m
	}

	web := byName["web-app"]
	if web.Operation != BlueprintPlanUpdate {
		t.Fatalf("web-app action = %+v, want update", web)
	}
	if web.ServiceType != appv1alpha1.TypeWebService {
		t.Errorf("web-app serviceType = %q, want web_service", web.ServiceType)
	}
	webChanges := changesByPath(web)
	for path, want := range map[string][2]string{
		"plan":              {"starter", "standard"},
		"branch":            {"main", "release"},
		"numInstances":      {"1", "3"},
		"healthCheckPath":   {"/health", "/readyz"},
		"autoDeployTrigger": {"commit", "checksPass"},
		"envVars":           {"", ""},
	} {
		got, ok := webChanges[path]
		if !ok {
			t.Errorf("web-app missing changedField %q in %+v", path, web.ChangedFields)
			continue
		}
		if got.From != want[0] || got.To != want[1] {
			t.Errorf("web-app[%s] = (%q -> %q), want (%q -> %q)", path, got.From, got.To, want[0], want[1])
		}
	}

	db := byName["app-db"]
	dbChanges := changesByPath(db)
	for path, want := range map[string][2]string{
		"plan":                      {"basic-256mb", "basic-1gb"},
		"diskSizeGB":                {"5", "20"},
		"storageAutoscalingEnabled": {"false", "true"},
	} {
		got, ok := dbChanges[path]
		if !ok {
			t.Errorf("app-db missing changedField %q in %+v", path, db.ChangedFields)
			continue
		}
		if got.From != want[0] || got.To != want[1] {
			t.Errorf("app-db[%s] = (%q -> %q), want (%q -> %q)", path, got.From, got.To, want[0], want[1])
		}
	}

	kv := byName["cache-kv"]
	kvChanges := changesByPath(kv)
	for path, want := range map[string][2]string{
		"plan":            {"starter", "standard"},
		"maxmemoryPolicy": {"allkeys-lru", "noeviction"},
		"persistenceMode": {"journal-snapshot", "off"},
	} {
		got, ok := kvChanges[path]
		if !ok {
			t.Errorf("cache-kv missing changedField %q in %+v", path, kv.ChangedFields)
			continue
		}
		if got.From != want[0] || got.To != want[1] {
			t.Errorf("cache-kv[%s] = (%q -> %q), want (%q -> %q)", path, got.From, got.To, want[0], want[1])
		}
	}

	// 3) Detach action keeps serviceType for services.
	detached := blueprintDetachAction(blueprintDetachment{
		BlueprintResource: BlueprintResource{ID: "srv-old", Name: "old-worker", Type: appv1alpha1.TypeBackgroundWorker},
		kind:              BlueprintResourceService,
	})
	if detached.ServiceType != appv1alpha1.TypeBackgroundWorker {
		t.Errorf("detach serviceType = %q, want background_worker", detached.ServiceType)
	}
}

const initialMaintenancePlan = imageService + "    maintenanceMode: {enabled: false, uri: https://status.example.com/old}\n"

func TestBlueprintMaintenanceModeChangesDefault(t *testing.T) {
	svc, _ := newService(nil)
	if _, err := svc.DeployStack(context.Background(), DeployRequest{Manifest: imageService}); err != nil {
		t.Fatal(err)
	}
	web, _ := webPlan(context.Background(), t, svc, imageService+"    maintenanceMode: {enabled: false}\n")
	if web.Operation != BlueprintPlanNoop || len(web.ChangedFields) != 0 {
		t.Fatalf("unchanged default: %+v", web)
	}
}

func TestBlueprintMaintenanceModeChanges(t *testing.T) {
	svc, _ := newService(nil)
	if _, err := svc.DeployStack(context.Background(), DeployRequest{Manifest: initialMaintenancePlan}); err != nil {
		t.Fatal(err)
	}
	const old = "https://status.example.com/old"
	const next = "https://status.example.com/new"
	for _, surface := range blueprintValidationSurfaces(t, svc) {
		for _, tc := range []struct {
			name, mode, from, to string
			page                 *BlueprintMaintenanceURIChange
		}{
			{"toggle", "enabled: true, uri: " + old, "disabled", "enabled", nil},
			{"page", "enabled: false, uri: " + next, "uri:" + old, "uri:" + next, nil},
			{"both", "enabled: true, uri: " + next, "disabled", "enabled", &BlueprintMaintenanceURIChange{From: old, To: next}},
			{"clear", "enabled: false", "uri:" + old, "uri:", nil},
			{"toggle and clear", "enabled: true", "disabled", "enabled", &BlueprintMaintenanceURIChange{From: old}},
			{"same", "enabled: false, uri: " + old, "", "", nil},
		} {
			t.Run(surface.name+"/"+tc.name, func(t *testing.T) {
				out := surface.validate(t, imageService+"    maintenanceMode: {"+tc.mode+"}\n")
				if out["valid"] != true {
					t.Fatalf("invalid plan: %+v", out)
				}
				actions := decodeRawPlanActions(t, out["plan"])
				if len(actions) != 1 {
					t.Fatalf("want one service action: %+v", actions)
				}
				if tc.to == "" {
					if actions[0].Operation != BlueprintPlanNoop || len(actions[0].ChangedFields) != 0 {
						t.Fatalf("unchanged: %+v", actions)
					}
					return
				}
				checkMaintenanceUpdate(t, actions, BlueprintFieldChange{Path: "maintenanceMode", From: tc.from, To: tc.to, MaintenanceURIChange: tc.page})
			})
		}
	}
}

func checkMaintenanceUpdate(t *testing.T, actions []BlueprintPlanAction, want BlueprintFieldChange) {
	t.Helper()
	if len(actions) != 1 || actions[0].Name != "web" || actions[0].Operation != BlueprintPlanUpdate || !reflect.DeepEqual(actions[0].ChangedFields, []BlueprintFieldChange{want}) {
		t.Fatalf("actions = %+v, want one maintenance update %+v", actions, want)
	}
}

func TestBlueprintMaintenanceModeSurvivesApprovalPG(t *testing.T) {
	svc, _, _, ctx, owner := newRecreatePGService(t)
	svc.GitFetcher = fakeBlueprintFetcher{contents: initialMaintenancePlan}
	bp, err := svc.CreateBlueprint(ctx, owner, CreateBlueprintRequest{Repo: "https://github.com/acme/maintenance-" + owner, Branch: "main"})
	if err != nil {
		t.Fatal(err)
	}
	svc.GitFetcher = fakeBlueprintFetcher{contents: imageService + "    maintenanceMode: {enabled: true}\n"}
	check := func(actions []BlueprintPlanAction) {
		t.Helper()
		checkMaintenanceUpdate(t, actions, BlueprintFieldChange{Path: "maintenanceMode", From: "disabled", To: "enabled", MaintenanceURIChange: &BlueprintMaintenanceURIChange{From: "https://status.example.com/old"}})
	}
	checkSingleBlueprintActionThroughApproval(t, ctx, svc, bp.ID, owner, check)
}

// w34-routine/628: the plan is what is approved, and a disk only grows. from
// and to are its mount path, so each part of the disk that changes reads in
// diskChange, and a mount path that stays shows no pair of equal values.
var diskPlanCases = []struct {
	name, live, declared, from, to string
	change                         *BlueprintDiskChange
}{
	{
		"size", "{name: d, mountPath: /data, sizeGB: 5}", "{name: d, mountPath: /data, sizeGB: 500}", "", "",
		&BlueprintDiskChange{From: &ServiceDiskView{"d", "/data", 5}, To: &ServiceDiskView{"d", "/data", 500}},
	},
	{
		"name", "{name: d, mountPath: /data, sizeGB: 5}", "{name: e, mountPath: /data, sizeGB: 5}", "", "",
		&BlueprintDiskChange{From: &ServiceDiskView{"d", "/data", 5}, To: &ServiceDiskView{"e", "/data", 5}},
	},
	{
		"mount path", "{name: d, mountPath: /data, sizeGB: 5}", "{name: d, mountPath: /srv, sizeGB: 5}", "/data", "/srv",
		&BlueprintDiskChange{From: &ServiceDiskView{"d", "/data", 5}, To: &ServiceDiskView{"d", "/srv", 5}},
	},
	{
		"every part", "{name: d, mountPath: /data, sizeGB: 5}", "{name: e, mountPath: /srv, sizeGB: 6}", "/data", "/srv",
		&BlueprintDiskChange{From: &ServiceDiskView{"d", "/data", 5}, To: &ServiceDiskView{"e", "/srv", 6}},
	},
	{
		"added", "", "{name: d, mountPath: /data, sizeGB: 5}", "", "/data",
		&BlueprintDiskChange{To: &ServiceDiskView{"d", "/data", 5}},
	},
	{"unchanged", "{name: d, mountPath: /data, sizeGB: 5}", "{name: d, mountPath: /data, sizeGB: 5}", "", "", nil},
	{"size left out", "{name: d, mountPath: /data, sizeGB: 5}", "{name: d, mountPath: /data}", "", "", nil},
}

func imageServiceWithDisk(disk string) string {
	if disk == "" {
		return imageService
	}
	return imageService + "    disk: " + disk + "\n"
}

func TestBlueprintPlanStatesEachPartOfADiskThatChanges(t *testing.T) {
	for _, tc := range diskPlanCases {
		svc, _ := newService(nil)
		if _, err := svc.DeployStack(context.Background(), DeployRequest{Manifest: imageServiceWithDisk(tc.live)}); err != nil {
			t.Fatal(err)
		}
		for _, surface := range blueprintValidationSurfaces(t, svc) {
			t.Run(tc.name+"/"+surface.name, func(t *testing.T) {
				web := planAction(t, decodeRawPlanActions(t, surface.validate(t, imageServiceWithDisk(tc.declared))["plan"]), "web")
				if tc.change == nil {
					if web.Operation != BlueprintPlanNoop || len(web.ChangedFields) != 0 {
						t.Fatalf("plan = %+v, want no change", web)
					}
					return
				}
				want := []BlueprintFieldChange{{Path: "disk", From: tc.from, To: tc.to, DiskChange: tc.change}}
				if web.Operation != BlueprintPlanUpdate || !reflect.DeepEqual(web.ChangedFields, want) {
					t.Fatalf("plan = %+v, want an update of %+v", web, want)
				}
			})
		}
	}
}

func TestBlueprintDiskGrowthSurvivesApprovalPG(t *testing.T) {
	svc, _, _, ctx, owner := newRecreatePGService(t)
	svc.GitFetcher = fakeBlueprintFetcher{contents: imageServiceWithDisk("{name: d, mountPath: /data, sizeGB: 5}")}
	bp, err := svc.CreateBlueprint(ctx, owner, CreateBlueprintRequest{Repo: "https://github.com/acme/disk-" + owner, Branch: "main"})
	if err != nil {
		t.Fatal(err)
	}
	svc.GitFetcher = fakeBlueprintFetcher{contents: imageServiceWithDisk("{name: d, mountPath: /data, sizeGB: 6}")}
	want := []BlueprintFieldChange{{Path: "disk", DiskChange: &BlueprintDiskChange{
		From: &ServiceDiskView{"d", "/data", 5}, To: &ServiceDiskView{"d", "/data", 6},
	}}}
	checkSingleBlueprintActionThroughApproval(t, ctx, svc, bp.ID, owner, func(actions []BlueprintPlanAction) {
		t.Helper()
		if len(actions) != 1 || actions[0].Operation != BlueprintPlanUpdate || !reflect.DeepEqual(actions[0].ChangedFields, want) {
			t.Fatalf("actions = %+v, want one disk update %+v", actions, want)
		}
	})
}

// A plan shows a storage increase from the size the database has, the one its
// own read answers, whatever its spec stores: nothing on a database created
// before a create stored a size, and possibly less than what is allocated
// (w3-routine/303).
func TestBlueprintPlanShowsAStorageIncreaseFromTheSizeInEffect(t *testing.T) {
	for _, tc := range []struct {
		name            string
		spec, allocated int32
		declared        string
		from            string
	}{
		{"never stored", 0, 1, "15", "1"},
		{"stored below the one allocated", 1, 15, "20", "15"},
		{"grown by disk autoscaling, not allocated yet", 15, 1, "20", "15"},
		{"stored as allocated", 5, 5, "15", "5"},
	} {
		svc := &Service{Base: &core.Base{Namespace: "default", Client: fakeClient(&appv1alpha1.Database{
			ObjectMeta: metav1.ObjectMeta{Name: "dpg-grown", Namespace: "default"},
			Spec:       appv1alpha1.DatabaseSpec{Name: "db", Plan: "basic-256mb", StorageGB: tc.spec},
			Status:     appv1alpha1.DatabaseStatus{AllocatedStorageGB: tc.allocated},
		})}}
		for _, surface := range blueprintValidationSurfaces(t, svc) {
			t.Run(tc.name+"/"+surface.name, func(t *testing.T) {
				plan := surface.validate(t, "databases:\n  - name: db\n    diskSizeGB: "+tc.declared+"\n")["plan"]
				want := []BlueprintFieldChange{{Path: "diskSizeGB", From: tc.from, To: tc.declared}}
				if db := planAction(t, decodeRawPlanActions(t, plan), "db"); db.Operation != BlueprintPlanUpdate || !reflect.DeepEqual(db.ChangedFields, want) {
					t.Fatalf("plan = %+v, want an update of %+v", db, want)
				}
			})
		}
	}
}

// A field that changes in a part its display values leave out shows neither
// value, as headers and routes do, rather than the same one twice.
func TestBlueprintPlanShowsNoPairOfEqualValues(t *testing.T) {
	const site = `services:
  - name: web
    type: web
    runtime: static
    repo: https://github.com/bex-co/site
    branch: main
    staticPublishPath: ./dist
`
	for _, tc := range []struct {
		name, live, declared string
		want                 []BlueprintFieldChange
	}{
		{"build filter that stays", site + "    buildFilter: {paths: [a/**]}\n", site + "    buildFilter: {paths: [b/**]}\n", []BlueprintFieldChange{{Path: "buildFilter"}}},
		{"build filter added", site, site + "    buildFilter: {paths: [b/**]}\n", []BlueprintFieldChange{{Path: "buildFilter", To: "configured"}}},
		{"build filter removed", site + "    buildFilter: {paths: [a/**]}\n", site, []BlueprintFieldChange{{Path: "buildFilter", From: "configured"}}},
	} {
		svc, _ := newService(nil)
		if _, err := svc.DeployStack(context.Background(), DeployRequest{Manifest: tc.live}); err != nil {
			t.Fatal(err)
		}
		for _, surface := range blueprintValidationSurfaces(t, svc) {
			t.Run(tc.name+"/"+surface.name, func(t *testing.T) {
				web := planAction(t, decodeRawPlanActions(t, surface.validate(t, tc.declared)["plan"]), "web")
				if !reflect.DeepEqual(web.ChangedFields, tc.want) {
					t.Fatalf("changedFields = %+v, want %+v", web.ChangedFields, tc.want)
				}
			})
		}
	}
}

func TestBlueprintSyncDetailBackwardsCompatPreT002PlanActions(t *testing.T) {
	svc := &Service{}
	legacyJSON := json.RawMessage(`[
		{"operation":"create","kind":"service","name":"api","sourcePath":"#/services/0"},
		{"operation":"update","kind":"postgres","name":"db","sourcePath":"#/databases/0","resourceId":"dpg-1","changedFields":[{"path":"plan"},{"path":"readReplicas"}]}
	]`)
	d, err := svc.blueprintSyncDetail(store.Blueprint{ID: "blp-legacy"}, store.PlannedBlueprintSync{
		BlueprintSync: store.BlueprintSync{ID: "bsr-legacy", State: store.BlueprintSyncStateSuccess},
		PlanActions:   legacyJSON,
	})
	if err != nil {
		t.Fatalf("legacy plan_actions decode failed: %v", err)
	}
	if len(d.Actions) != 2 {
		t.Fatalf("actions = %d, want 2", len(d.Actions))
	}
	if d.Actions[0].ServiceType != "" || d.Actions[0].Plan != "" {
		t.Errorf("expected zero new fields on legacy create, got %+v", d.Actions[0])
	}
	if !slices.Equal(d.Actions[1].ChangedFields, []BlueprintFieldChange{{Path: "plan"}, {Path: "readReplicas"}}) {
		t.Errorf("expected only paths on legacy field changes, got %+v", d.Actions[1].ChangedFields)
	}
}

type strictCommitFetcher struct {
	files        map[string]string
	resolveCalls int
	fetchCommits []string
}

func (f *strictCommitFetcher) ResolveBlueprintCommit(context.Context, string, string, string) (string, error) {
	f.resolveCalls++
	return "", errors.New("ResolveBlueprintCommit must not be called when commitId is pinned")
}

func (f *strictCommitFetcher) FetchBlueprintFileAtCommit(_ context.Context, _, _, commitSHA, filePath string) (string, error) {
	f.fetchCommits = append(f.fetchCommits, commitSHA+":"+filePath)
	if body, ok := f.files[commitSHA+":"+filePath]; ok {
		return body, nil
	}
	return "", core.ErrNotFound
}

type denySensitiveAuthz struct{}

func (denySensitiveAuthz) Check(_ context.Context, _, relation, _ string) (bool, error) {
	return relation != core.RelCanViewSensitive, nil
}

func TestBlueprintPreviewCommitPinnedFileAndAuth(t *testing.T) {
	const sha = "1234567890abcdef1234567890abcdef12345678"
	const brokenYAML = "services:\n  - name: broken\n    type: web\n    runtime: invalid-rt\n"
	fetcher := &strictCommitFetcher{
		files: map[string]string{
			sha + ":render.yaml": brokenYAML,
		},
	}
	svc := &Service{
		Base:       &core.Base{Namespace: "tea-a"},
		GitFetcher: fetcher,
	}
	ctx := core.WithWorkspace(context.Background(), "tea-a")

	// 1) Direct commit-pinned read returns manifest even when YAML is invalid,
	// and never calls ResolveBlueprintCommit.
	preview, err := svc.previewBlueprintWith(ctx, "tea-a", "https://github.com/bex-co/app", "", "render.yaml", blueprintPreviewOptions{
		CommitID: sha,
	})
	if err != nil {
		t.Fatalf("previewBlueprintWith(commitId): %v", err)
	}
	if !preview.Found || preview.Manifest != brokenYAML || preview.CommitID != sha {
		t.Fatalf("preview = %+v, want Found=true with brokenYAML at %s", preview, sha)
	}
	if fetcher.resolveCalls != 0 {
		t.Fatalf("resolveCalls = %d, want 0", fetcher.resolveCalls)
	}

	// 2) GraphQL blueprintPreview(commitId: ...) serves the same pinned manifest.
	schema := blueprintSchema(t, svc)
	res := graphql.Do(graphql.Params{
		Schema:  schema,
		Context: ctx,
		RequestString: `{
			blueprintPreview(repo: "https://github.com/bex-co/app", path: "render.yaml", ownerId: "tea-a", commitId: "` + sha + `") {
				found
				commitId
				manifest
			}
		}`,
	})
	if len(res.Errors) > 0 {
		t.Fatalf("graphql errors: %+v", res.Errors)
	}
	data := res.Data.(map[string]any)["blueprintPreview"].(map[string]any)
	if data["found"] != true || data["commitId"] != sha || data["manifest"] != brokenYAML {
		t.Fatalf("graphql blueprintPreview = %+v", data)
	}

	// 3) Malformed commitId is refused with ErrBadRequest before touching GitFetcher.
	if _, err := svc.previewBlueprintWith(ctx, "tea-a", "https://github.com/bex-co/app", "", "render.yaml", blueprintPreviewOptions{
		CommitID: "not-a-sha!",
	}); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("malformed commitId err = %v, want ErrBadRequest", err)
	}

	// 4) Unreachable/missing commit returns Found=false cleanly.
	missing, err := svc.previewBlueprintWith(ctx, "tea-a", "https://github.com/bex-co/app", "", "render.yaml", blueprintPreviewOptions{
		CommitID: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	})
	if err != nil {
		t.Fatalf("missing commit err = %v, want nil with Found=false", err)
	}
	if missing.Found || missing.Manifest != "" {
		t.Fatalf("missing commit preview = %+v, want Found=false", missing)
	}

	// 5) Viewer lacking can_view_sensitive is refused before touching GitFetcher.
	deniedFetcher := &strictCommitFetcher{files: fetcher.files}
	deniedSvc := &Service{
		Base: &core.Base{
			Namespace: "tea-a",
			Authz:     denySensitiveAuthz{},
		},
		GitFetcher: deniedFetcher,
	}
	authCtx := core.WithIdentity(core.WithWorkspace(context.Background(), "tea-a"), core.Identity{Subject: "viewer", Method: "session"})
	if _, err := deniedSvc.previewBlueprintWith(authCtx, "tea-a", "https://github.com/bex-co/app", "", "render.yaml", blueprintPreviewOptions{
		CommitID: sha,
	}); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("denied viewer err = %v, want ErrForbidden", err)
	}
	if len(deniedFetcher.fetchCommits) != 0 {
		t.Fatalf("denied viewer reached GitFetcher: %v", deniedFetcher.fetchCommits)
	}

	// 6) Requesting another workspace's Blueprint by blueprintId is refused before
	// touching GitFetcher.
	otherStore := newFakeBlueprintStore(store.Blueprint{
		ID: "blp-other", TenantID: "tea-other", Repo: "https://github.com/bex-co/app",
		Branch: "main", Path: "render.yaml", Name: "other",
	})
	crossFetcher := &strictCommitFetcher{files: fetcher.files}
	crossSvc := &Service{
		Base: &core.Base{
			Namespace: "tea-a",
			Workspace: fakeWorkspace{"user-a": "tea-a"},
			Authz:     &relationChecker{allow: map[string]bool{core.RelCanViewSensitive: true}},
		},
		Blueprints: otherStore,
		GitFetcher: crossFetcher,
	}
	crossCtx := core.WithIdentity(core.WithWorkspace(context.Background(), "tea-a"), core.Identity{Subject: "user-a", Method: "session"})
	if _, err := crossSvc.previewBlueprintWith(crossCtx, "tea-a", "https://github.com/bex-co/app", "", "render.yaml", blueprintPreviewOptions{
		ForBlueprintID: "blp-other",
		CommitID:       sha,
	}); err == nil {
		t.Fatal("cross-workspace blueprintId succeeded, want refusal")
	}
	if len(crossFetcher.fetchCommits) != 0 {
		t.Fatalf("cross-workspace blueprintId reached GitFetcher: %v", crossFetcher.fetchCommits)
	}
}
