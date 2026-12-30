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

package api

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rollout"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// syncWrite is one write a Blueprint sync made: to an App, a Postgres, a Key
// Value or a Secret through the cluster client, or to the variable store. Its
// fields are what it changed: the spec's keys, "label:<key>" and
// "annotation:<key>" of an object, a Secret's or a store path's keys.
type syncWrite struct {
	kind, name, verb string
	fields           []string
}

func (w syncWrite) String() string {
	return fmt.Sprintf("%s %s %s %s", w.verb, w.kind, w.name, strings.Join(w.fields, ","))
}

// Write kinds.
const (
	writeApp      = "App"
	writePostgres = "Postgres"
	writeKeyValue = "KeyValue"
	writeSecret   = "Secret"
	writeStore    = "store"
)

// syncRecorder records the writes made while it is armed. tamper, when set,
// changes each App write before it lands: an unplanned write the test seeds
// into the sync, or a planned one it takes out.
type syncRecorder struct {
	mu     sync.Mutex
	armed  bool
	writes []syncWrite
	tamper func(before, next *appv1alpha1.App)
}

func (r *syncRecorder) arm() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.armed, r.writes = true, nil
}

// disarm stops recording and answers what was recorded.
func (r *syncRecorder) disarm() []syncWrite {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.armed = false
	return r.writes
}

func (r *syncRecorder) on() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.armed
}

func (r *syncRecorder) add(w syncWrite) {
	if len(w.fields) == 0 && w.verb == "update" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.writes = append(r.writes, w)
}

// recordedKind is the kind and resource name of obj, "" for an object the
// recorder leaves out.
func recordedKind(obj client.Object) (kind, name string) {
	switch o := obj.(type) {
	case *appv1alpha1.App:
		return writeApp, cmp.Or(o.Labels[core.LabelServiceName], o.Name)
	case *appv1alpha1.Database:
		return writePostgres, o.Spec.Name
	case *appv1alpha1.KeyValue:
		return writeKeyValue, o.Spec.Name
	case *corev1.Secret:
		return writeSecret, o.Name
	}
	return "", ""
}

// changedFields lists what differs between before and after, two objects of
// one kind, nil before for a create.
func changedFields(before, after client.Object) []string {
	content := func(obj client.Object) map[string]any {
		if obj == nil {
			return nil
		}
		raw, _ := json.Marshal(obj)
		var parsed struct{ Spec, Data map[string]any }
		_ = json.Unmarshal(raw, &parsed)
		if parsed.Spec == nil {
			return parsed.Data // a Secret's
		}
		return parsed.Spec
	}
	meta := func(obj client.Object) (labels, annotations map[string]string) {
		if obj == nil {
			return nil, nil
		}
		return obj.GetLabels(), obj.GetAnnotations()
	}
	bs, as := content(before), content(after)
	bl, ba := meta(before)
	al, aa := meta(after)
	var fields []string
	for _, k := range unionKeys(bs, as) {
		if !reflect.DeepEqual(bs[k], as[k]) {
			fields = append(fields, k)
		}
	}
	for _, k := range unionKeys(bl, al) {
		if bl[k] != al[k] {
			fields = append(fields, "label:"+k)
		}
	}
	for _, k := range unionKeys(ba, aa) {
		if ba[k] != aa[k] {
			fields = append(fields, "annotation:"+k)
		}
	}
	return fields
}

func unionKeys[V any](a, b map[string]V) []string {
	keys := slices.Collect(maps.Keys(a))
	for k := range b {
		if _, ok := a[k]; !ok {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	return keys
}

// funcs are the interceptors that record the client's writes.
func (r *syncRecorder) funcs() interceptor.Funcs {
	fresh := func(ctx context.Context, c client.WithWatch, obj client.Object) client.Object {
		before := obj.DeepCopyObject().(client.Object)
		if err := c.Get(ctx, client.ObjectKeyFromObject(obj), before); err != nil {
			return nil
		}
		return before
	}
	tampered := func(before, obj client.Object) {
		if a, ok := obj.(*appv1alpha1.App); ok && r.tamper != nil && before != nil {
			r.tamper(before.(*appv1alpha1.App), a)
		}
	}
	return interceptor.Funcs{
		Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
			kind, name := recordedKind(obj)
			if err := c.Create(ctx, obj, opts...); err != nil || kind == "" || !r.on() || isDryRun(opts) {
				return err
			}
			r.add(syncWrite{kind: kind, name: name, verb: "create", fields: changedFields(nil, obj)})
			return nil
		},
		Update: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
			kind, name := recordedKind(obj)
			if kind == "" || !r.on() {
				return c.Update(ctx, obj, opts...)
			}
			before := fresh(ctx, c, obj)
			tampered(before, obj)
			if err := c.Update(ctx, obj, opts...); err != nil {
				return err
			}
			r.add(syncWrite{kind: kind, name: name, verb: "update", fields: changedFields(before, obj)})
			return nil
		},
		Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
			kind, name := recordedKind(obj)
			if kind == "" || !r.on() {
				return c.Patch(ctx, obj, patch, opts...)
			}
			before := fresh(ctx, c, obj)
			tampered(before, obj)
			if err := c.Patch(ctx, obj, patch, opts...); err != nil {
				return err
			}
			r.add(syncWrite{kind: kind, name: name, verb: "update", fields: changedFields(before, obj)})
			return nil
		},
		Delete: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.DeleteOption) error {
			kind, name := recordedKind(obj)
			if err := c.Delete(ctx, obj, opts...); err != nil || kind == "" || !r.on() {
				return err
			}
			r.add(syncWrite{kind: kind, name: name, verb: "delete"})
			return nil
		},
	}
}

func isDryRun(opts []client.CreateOption) bool {
	var how client.CreateOptions
	how.ApplyOptions(opts)
	return len(how.DryRun) > 0
}

// recordingValues is the variable store with its writes recorded.
type recordingValues struct {
	*memSecretStore
	r *syncRecorder
}

func (v *recordingValues) record(ctx context.Context, path string, next map[string]string, deleted bool) {
	if !v.r.on() {
		return
	}
	before, _ := v.memSecretStore.Get(ctx, path)
	var keys []string
	for _, k := range unionKeys(before, next) {
		if before[k] != next[k] || deleted {
			keys = append(keys, k)
		}
	}
	verb := "update"
	if deleted {
		verb = "delete"
	}
	v.r.add(syncWrite{kind: writeStore, name: path, verb: verb, fields: keys})
}

func (v *recordingValues) Put(ctx context.Context, path string, data map[string]string) error {
	v.record(ctx, path, data, false)
	return v.memSecretStore.Put(ctx, path, data)
}

func (v *recordingValues) PutCAS(ctx context.Context, path string, data map[string]string, expectedVersion uint64) (uint64, error) {
	v.record(ctx, path, data, false)
	return v.memSecretStore.PutCAS(ctx, path, data, expectedVersion)
}

func (v *recordingValues) Delete(ctx context.Context, path string) error {
	v.record(ctx, path, nil, true)
	return v.memSecretStore.Delete(ctx, path)
}

// agreementPG is a workspace on the composed PostgreSQL server with a
// Blueprint whose syncs wait for approval, served from file, and the recorder
// of what an approved sync writes.
type agreementPG struct {
	*buildSourcePG
	file   string
	name   string // the Blueprint's, "agreement" when unset
	bpID   string
	values *recordingValues
}

func newAgreementPG(t *testing.T) *agreementPG {
	t.Helper()
	a := &agreementPG{}
	a.buildSourcePG = newBuildSourcePG(t, func(d *Deps) {
		a.values = &recordingValues{memSecretStore: newMemSecretStore()}
		st := d.Store.(*store.PGStore)
		d.EnvGroupsStore, d.Secrets, d.BlueprintsStore = st, a.values, st
		d.ProjectsStore, d.EnvironmentsStore, d.AppPlacements = st, st, st
	})
	a.values.r = a.writes
	a.srv.Apps.GitFetcher = movingBlueprintFile{contents: &a.file}
	return a
}

// syncState is what a sync changes besides its writes: each service's
// deploys, newest first, and its linked groups, by service name.
type syncState struct {
	deploys map[string][]store.Deploy
	groups  map[string][]string
	// owners is the plan key of the resource each Secret and variable store
	// path holds the variables of.
	owners map[string]string
}

func (a *agreementPG) state(t *testing.T) syncState {
	t.Helper()
	s := syncState{deploys: map[string][]store.Deploy{}, groups: map[string][]string{}, owners: map[string]string{}}
	var list appv1alpha1.AppList
	if err := a.cl.List(a.ctx, &list, client.MatchingLabels{core.LabelTenant: a.owner}); err != nil {
		t.Fatal(err)
	}
	groups, err := a.st.ListEnvGroups(a.ctx, a.owner)
	if err != nil {
		t.Fatal(err)
	}
	bySecret := map[string]string{}
	for _, g := range groups {
		bySecret[g.ID+"-env"] = g.Name
		key := planKey(apps.BlueprintResourceEnvVarGroup, g.Name)
		for _, owned := range []string{g.ID + "-env", g.ID + "-files", "env-groups/" + g.ID + "/env", "env-groups/" + g.ID + "/files", "env-groups/" + g.ID + "/op/"} {
			s.owners[owned] = key
		}
	}
	for i := range list.Items {
		app := &list.Items[i]
		name := app.Labels[core.LabelServiceName]
		rows, err := a.st.ListDeploys(a.ctx, app.Labels[core.LabelAppID], store.DeployFilter{})
		if err != nil {
			t.Fatal(err)
		}
		s.deploys[name] = rows
		key := planKey(apps.BlueprintResourceService, name)
		s.owners["services/"+name+"/env"] = key
		if app.Spec.EnvFromSecret != "" {
			s.owners[app.Spec.EnvFromSecret] = key
		}
		refs, _ := rollout.EffectiveGroupSecrets(app)
		for _, ref := range refs {
			s.groups[name] = append(s.groups[name], cmp.Or(bySecret[ref], ref))
		}
	}
	return s
}

// approvedSync is one sync approved from its plan: the plan, the writes and
// what the services ran and linked before and after it.
type approvedSync struct {
	plan          apps.BlueprintPlan
	writes        []syncWrite
	before, after syncState
}

// planThenApprove plans the Blueprint's file, creating the Blueprint the first
// time, and approves the plan with nothing changing in between. It answers
// false when the plan found no changes.
func (a *agreementPG) planThenApprove(t *testing.T) (approvedSync, bool) {
	t.Helper()
	var planned struct {
		Blueprint struct {
			ID string `json:"id"`
		} `json:"blueprint"`
		PlanningOutcome string                 `json:"planningOutcome"`
		Notices         []apps.BlueprintNotice `json:"notices"`
		Sync            *struct {
			ID      string          `json:"id"`
			RawPlan json.RawMessage `json:"rawPlan"`
		} `json:"sync"`
	}
	created := a.bpID == ""
	if created {
		a.rest(t, http.MethodPost, "/v1/blueprints", fmt.Sprintf(`{"name":%q,"ownerId":%q,"source":{"repo":"https://github.com/acme/infra","branch":"main","path":"render.yaml"}}`,
			cmp.Or(a.name, "agreement"), a.owner), http.StatusCreated, &planned)
		a.bpID = planned.Blueprint.ID
	} else {
		rec := do(t, a.h, http.MethodPost, "/v1/blueprints/"+a.bpID+"/syncs", testToken, "")
		if rec.Code != http.StatusOK && rec.Code != http.StatusCreated {
			t.Fatalf("plan = %d %s", rec.Code, rec.Body.String())
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &planned); err != nil {
			t.Fatal(err)
		}
	}
	if planned.PlanningOutcome == apps.PlanningNoChanges {
		return approvedSync{}, false
	}
	if planned.PlanningOutcome != apps.PlanningPlanned || planned.Sync == nil {
		t.Fatalf("plan = %s %+v, want planned", planned.PlanningOutcome, planned.Notices)
	}
	var out approvedSync
	if err := json.Unmarshal(planned.Sync.RawPlan, &out.plan); err != nil {
		t.Fatal(err)
	}
	syncID := planned.Sync.ID
	if !created {
		syncID = a.samePlanOnEverySurface(t, out.plan)
	}
	out.before = a.state(t)
	a.writes.arm()
	var approved any
	a.rest(t, http.MethodPost, "/v1/blueprints/"+a.bpID+"/approve", fmt.Sprintf(`{"syncId":%q}`, syncID), http.StatusOK, &approved)
	out.writes = a.writes.disarm()
	out.after = a.state(t)
	return out, true
}

// planEntries are the entries of plan a reviewer reads, one line each.
func planEntries(actions []apps.BlueprintPlanAction) []string {
	var out []string
	for _, action := range actions {
		line := fmt.Sprintf("%s %s %s %s %q associate=%v", action.Operation, action.Kind, action.Name, action.ResourceID, action.Message, action.Associate)
		for _, change := range action.ChangedFields {
			line += fmt.Sprintf(" [%s %q %q", change.Path, change.From, change.To)
			if env := change.EnvChanges; env != nil {
				line += fmt.Sprintf(" env %v %v %v %v %v", env.AddedGroups, env.Created, env.Updated, env.Released, env.Partial)
			}
			line += "]"
		}
		out = append(out, line)
	}
	sort.Strings(out)
	return out
}

// planActionFields are the fields of a plan entry that planEntries reads, as
// GraphQL selects them.
const planActionFields = `actions { operation kind name resourceId message associate
	changedFields { path from to envChanges { addedGroups created updated released partial } } }`

// samePlanOnEverySurface previews the file on MCP and GraphQL, plans it again
// on MCP and on GraphQL, as the dashboard does, and reads that plan as the
// dashboard's sync review reads it: each lists the entries of rest, the REST
// plan. It answers the newest plan's sync id.
func (a *agreementPG) samePlanOnEverySurface(t *testing.T, rest apps.BlueprintPlan) string {
	t.Helper()
	want := planEntries(rest.Actions)
	var onMCP apps.BlueprintPlanResult
	raw, _ := json.Marshal(callTool[map[string]any](t, a.session, "plan_blueprint", map[string]any{"blueprintId": a.bpID}))
	if err := json.Unmarshal(raw, &onMCP); err != nil || onMCP.Sync == nil {
		t.Fatalf("MCP plan_blueprint = %s, %v", raw, err)
	}
	var mcpPlan apps.BlueprintPlan
	rawPlan, _ := json.Marshal(onMCP.Sync.RawPlan)
	if err := json.Unmarshal(rawPlan, &mcpPlan); err != nil {
		t.Fatal(err)
	}
	if got := planEntries(mcpPlan.Actions); !slices.Equal(got, want) {
		t.Errorf("MCP plans %q, REST %q", got, want)
	}
	var preview apps.BlueprintPreview
	raw, _ = json.Marshal(callTool[map[string]any](t, a.session, "preview_blueprint", map[string]any{
		"repo": "https://github.com/acme/infra", "path": "render.yaml", "blueprintId": a.bpID}))
	if err := json.Unmarshal(raw, &preview); err != nil || preview.Validation == nil || preview.Validation.Plan == nil {
		t.Fatalf("MCP preview_blueprint = %s, %v", raw, err)
	}
	if got := planEntries(preview.Validation.Plan.Actions); !slices.Equal(got, want) {
		t.Errorf("MCP preview_blueprint plans %q, REST %q", got, want)
	}
	previewed := gql(t, a.h, fmt.Sprintf(`{ blueprintPreview(repo:"https://github.com/acme/infra", path:"render.yaml", blueprintId:%q) {
		validation { plan { %s } } } }`, a.bpID, planActionFields))
	raw, _ = json.Marshal(previewed["blueprintPreview"].(map[string]any)["validation"].(map[string]any)["plan"].(map[string]any)["actions"])
	var onPreview []apps.BlueprintPlanAction
	if err := json.Unmarshal(raw, &onPreview); err != nil {
		t.Fatal(err)
	}
	if got := planEntries(onPreview); !slices.Equal(got, want) {
		t.Errorf("GraphQL blueprintPreview plans %q, REST %q", got, want)
	}
	planned := gql(t, a.h, fmt.Sprintf(`mutation { planBlueprintSync(id:%q) { planningOutcome sync { id } } }`, a.bpID))["planBlueprintSync"].(map[string]any)
	syncID, _ := planned["sync"].(map[string]any)["id"].(string)
	read := gql(t, a.h, fmt.Sprintf(`{ blueprintSync(id:%q, syncId:%q) { %s } }`, a.bpID, syncID, planActionFields))
	raw, _ = json.Marshal(read["blueprintSync"].(map[string]any)["actions"])
	var onGraphQL []apps.BlueprintPlanAction
	if err := json.Unmarshal(raw, &onGraphQL); err != nil {
		t.Fatal(err)
	}
	if got := planEntries(onGraphQL); !slices.Equal(got, want) {
		t.Errorf("GraphQL and the dashboard's sync review plan %q, REST %q", got, want)
	}
	return syncID
}

// serviceID is the id of the service named name.
func (a *agreementPG) serviceID(t *testing.T, name string) string {
	t.Helper()
	var list appv1alpha1.AppList
	if err := a.cl.List(a.ctx, &list, client.MatchingLabels{core.LabelTenant: a.owner, core.LabelServiceName: name}); err != nil || len(list.Items) != 1 {
		t.Fatalf("services named %s = %d, %v", name, len(list.Items), err)
	}
	return list.Items[0].Labels[core.LabelAppID]
}

// serviceSpecPaths names, for each key of an App's spec, the plan paths whose
// entry says that a sync changes it.
var serviceSpecPaths = map[string][]string{
	"type": {"type"}, "schedule": {"schedule"}, "repo": {"repo"}, "image": {"image", "runtime"}, "branch": {"branch"},
	"rootDir": {"rootDir"}, "buildCommand": {"buildCommand"}, "startCommand": {"startCommand", "dockerCommand"},
	"command": {"startCommand", "dockerCommand"}, "dockerfilePath": {"dockerfilePath"}, "dockerContext": {"dockerContext"},
	"registryCredentialId": {"registryCredential"}, "tier": {"plan"}, "healthCheckPath": {"healthCheckPath"}, "disk": {"disk"},
	"maxShutdownDelaySeconds": {"maxShutdownDelaySeconds"}, "autoDeploy": {"autoDeploy", "autoDeployTrigger"},
	"autoDeployTrigger": {"autoDeploy", "autoDeployTrigger"}, "ipAllowList": {"ipAllowList"}, "ipAllowListEntries": {"ipAllowList"},
	"host": {"domains", "domain"}, "hosts": {"domains", "domain"}, "hostRedirects": {"domains", "domain"},
	"publishPath": {"staticPublishPath"}, "routes": {"routes"}, "headers": {"headers"}, "subdomainPolicy": {"renderSubdomainPolicy"},
	"maintenanceMode": {"maintenanceMode"}, "preDeployCommand": {"preDeployCommand"}, "initialDeployHook": {"initialDeployHook"},
	"env": {"envVars"}, "envFromSecret": {"envVars"}, "envFromSecrets": {"envVars"}, "filesFromSecrets": {"secretFiles", "envVars"},
	// A move is the service's labels, and the marker of the move under way
	// (stackServiceMove).
	"label:" + core.LabelEnvironment: {"environment"}, "label:" + core.LabelProject: {"environment", "project"},
	"annotation:" + core.AnnotServiceMove: {"environment", "project"},
	// The groups the sync links, recorded until its release has them
	// (linkGroupsForRelease): the entry's addedGroups.
	"annotation:" + appv1alpha1.AnnotationPendingGroupLinks: {"envVars"},
	// The variables the file declares, whose record a file that stops
	// declaring one changes (blueprintEnvRecordChange, w33/m960).
	"annotation:" + core.AnnotationBlueprintEnv: {"envVars"},
	"replicas": {"numInstances", "scaling"}, "autoscaling": {"scaling"}, "buildSource": {"buildSource"}, "runtime": {"runtime"},
	"buildFilter": {"buildFilter"},
}

// datastoreSpecPaths is serviceSpecPaths for a Postgres or a Key Value.
var datastoreSpecPaths = map[string][]string{
	"plan": {"plan"}, "diskSizeGB": {"diskSizeGB"}, "ipAllowList": {"ipAllowList"}, "ipAllowListEntries": {"ipAllowList"},
	"public": {"ipAllowList"}, "highAvailability": {"highAvailability"}, "readReplicas": {"readReplicas"},
	"maxmemoryPolicy": {"maxmemoryPolicy"}, "persistenceMode": {"persistenceMode"}, "name": {"name"},
	"postgresMajorVersion": {"postgresMajorVersion"}, "databaseName": {"databaseName"}, "user": {"user"},
}

// deployWrites are the keys a sync writes on a service it deploys that no
// plan path names, each with the reason a reviewer needs no entry for it.
var deployWrites = map[string]string{
	"restartedAt": "the stamp of the release the update's deploy opens (patchStackSpec)",
	"releaseConfig": "the release a rollback, Restart or image deploy selected, which a standard deploy clears; " +
		"what the deploy then runs is held to the plan through its row",
	"buildCommit":                "the commit a build checks out, which the deploy resolves; its row's commit is held to the plan",
	"cloneSecret":                "the credential the deploy's build clones with (stackReleaseInputs.resolve, apply-only)",
	"externalRegistryPullSecret": "the credential the deploy pulls its image with (stackReleaseInputs.resolve, apply-only)",
	"annotation:app.bex.co/release-generation": "the release the deploy opened",
	"annotation:" + appv1alpha1.AnnotationPendingSourceGeneration: "the mark of settings saved for the next deploy, which the deploy " +
		"consumes; the service's own undeployed-changes notice names them, not the plan (w34-routine/651)",
}

// syncOwnedWrites are the keys a sync writes on a resource its plan creates or
// updates that no plan path names, each with its reason.
var syncOwnedWrites = map[string]string{
	"annotation:app.bex.co/updated-at": "when the resource was last changed (resourcemeta.Touch)",
	"annotation:" + core.AnnotationRestartFreeGeneration: "the generation a datastore write that restarts nothing lands at, " +
		"so its status does not read config_restart (core.MarkRestartFree)",
}

// managementMarks are what a resource carries while a Blueprint manages it: the
// Blueprint, and on a service the name the file declares it as (w6/518). The
// entry that brings the resource under it or lets it go says so.
var managementMarks = []string{"annotation:app.bex.co/blueprint-service-name", "label:" + core.LabelBlueprint}

// planKey is the key of a plan entry: its kind and name.
func planKey(kind apps.BlueprintResourceKind, name string) string { return string(kind) + " " + name }

// writeKey is the plan key of the resource w writes, "" for a write that
// belongs to none.
func writeKey(w syncWrite) string {
	switch w.kind {
	case writeApp:
		return planKey(apps.BlueprintResourceService, w.name)
	case writePostgres:
		return planKey(apps.BlueprintResourcePostgres, w.name)
	case writeKeyValue:
		return planKey(apps.BlueprintResourceKeyValue, w.name)
	}
	return ""
}

// owner is the plan key of the resource whose variables a Secret or store
// write w changes, and whether w is a group save's journal, which holds a
// copy of the values before and after it (env-groups/<id>/op/).
func (s approvedSync) owner(w syncWrite) (key string, journal bool) {
	for _, st := range []syncState{s.after, s.before} {
		if key, ok := st.owners[w.name]; ok {
			return key, false
		}
		if i := strings.Index(w.name, "/op/"); i >= 0 {
			if key, ok := st.owners[w.name[:i+len("/op/")]]; ok {
				return key, true
			}
		}
	}
	return "", false
}

// serving is the newest of rows that went live, the release a sync replaces.
func serving(rows []store.Deploy) (store.Deploy, bool) {
	for _, d := range rows {
		if d.Status == store.DeployLive {
			return d, true
		}
	}
	return store.Deploy{}, false
}

// opened are the deploys after has that before does not.
func opened(before, after []store.Deploy) []store.Deploy {
	var out []store.Deploy
	for _, d := range after {
		if !slices.ContainsFunc(before, func(b store.Deploy) bool { return b.ID == d.ID }) {
			out = append(out, d)
		}
	}
	return out
}

// releases is what the test's Git host and played operator know of the
// releases a sync can run: the commit the branch resolves to ("" when the
// test does not say), and the tag each digest a prebuilt image ran was pulled
// from.
type releases struct {
	head  string
	pulls map[string]string
}

// sameImage reports whether images a and b, each a tag or a digest, are one
// release: one ref, or a digest and the tag it is the last pull of.
func (r releases) sameImage(a, b string) bool {
	return store.SameImageRef(a, b) || (r.pulls[a] != "" && store.SameImageRef(r.pulls[a], b)) || (r.pulls[b] != "" && store.SameImageRef(a, r.pulls[b]))
}

// disagreements lists each way the sync differs from the plan it was approved
// from: a write or a deploy no entry names, and an entry it did not do.
func (s approvedSync) disagreements(known releases) []string {
	var out []string
	disagree := func(format string, args ...any) { out = append(out, fmt.Sprintf(format, args...)) }
	entries := map[string]apps.BlueprintPlanAction{}
	paths := map[string]map[string]bool{} // each update's changed paths, by plan key
	for _, action := range s.plan.Actions {
		key := planKey(action.Kind, action.Name)
		entries[key] = action
		paths[key] = map[string]bool{}
		for _, change := range action.ChangedFields {
			paths[key][change.Path] = true
		}
	}
	changes := func(key string) bool {
		op := entries[key].Operation
		return op == apps.BlueprintPlanCreate || op == apps.BlueprintPlanUpdate
	}
	deploys := map[string][]store.Deploy{}
	for name, after := range s.after.deploys {
		if d := opened(s.before.deploys[name], after); len(d) > 0 {
			deploys[planKey(apps.BlueprintResourceService, name)] = d
		}
	}

	// Each write is an entry's.
	written := map[string]map[string]bool{} // the keys written, by plan key
	stored := map[string]map[string]bool{}  // the variables written to the store, by plan key
	for _, w := range s.writes {
		key := writeKey(w)
		if key == "" {
			s.variablesWrite(w, entries, stored, disagree)
			continue
		}
		if written[key] == nil {
			written[key] = map[string]bool{}
		}
		for _, f := range w.fields {
			written[key][f] = true
		}
		if w.verb == "create" {
			if entries[key].Operation != apps.BlueprintPlanCreate {
				disagree("the sync creates %s, which the plan does not create", key)
			}
			continue
		}
		if entries[key].Operation == apps.BlueprintPlanDetach && !slices.ContainsFunc(w.fields, func(f string) bool { return !slices.Contains(managementMarks, f) }) {
			continue // the Blueprint lets go of it
		}
		if !changes(key) {
			disagree("the sync writes %s (%s), which the plan leaves as it is", key, strings.Join(w.fields, ", "))
			continue
		}
		specPaths := serviceSpecPaths
		if w.kind != writeApp {
			specPaths = datastoreSpecPaths
		}
		for _, f := range w.fields {
			if _, ok := syncOwnedWrites[f]; ok {
				continue
			}
			if _, ok := deployWrites[f]; ok && w.kind == writeApp {
				if len(deploys[key]) == 0 {
					disagree("the sync writes %s's %s, which only a deploy writes, and opens none", key, f)
				}
				continue
			}
			if entries[key].Operation == apps.BlueprintPlanCreate || (slices.Contains(managementMarks, f) && entries[key].Associate) {
				continue
			}
			if !slices.ContainsFunc(specPaths[f], func(p string) bool { return paths[key][p] }) {
				disagree("the sync writes %s's %s, which the plan does not list", key, f)
			}
		}
	}

	// Each deploy is an update's, and runs what the plan says it runs.
	for key, opened := range deploys {
		action := entries[key]
		if !changes(key) {
			disagree("the sync deploys %s, which the plan leaves as it is", key)
			continue
		}
		if action.Operation == apps.BlueprintPlanCreate {
			continue
		}
		ran, ok := serving(s.before.deploys[action.Name])
		if !ok {
			continue
		}
		for _, d := range opened {
			disagreeRelease(disagree, key, action, paths[key], ran, d, known)
		}
	}

	// Each entry is done.
	for key, action := range entries {
		switch action.Operation {
		case apps.BlueprintPlanCreate:
			if action.Kind == apps.BlueprintResourceService && written[key] == nil {
				disagree("the plan creates %s, and the sync does not", key)
			}
		case apps.BlueprintPlanUpdate:
			switch action.Kind {
			case apps.BlueprintResourceService, apps.BlueprintResourcePostgres, apps.BlueprintResourceKeyValue, apps.BlueprintResourceEnvVarGroup:
			default:
				continue
			}
			// A service update that changes no field is the redeploy a group's
			// changed variables open (w7/115).
			if action.Kind == apps.BlueprintResourceService && len(action.ChangedFields) == 0 && len(deploys[key]) == 0 {
				disagree("the plan redeploys %s, and the sync opens no deploy", key)
			}
			specPaths := serviceSpecPaths
			if action.Kind != apps.BlueprintResourceService {
				specPaths = datastoreSpecPaths
			}
			for _, change := range action.ChangedFields {
				switch change.Path {
				case "image", "build", "commit":
					if replaced(change) {
						if len(deploys[key]) == 0 {
							disagree("the plan says %s replaces %s %s, and the sync opens no deploy", key, change.Path, change.From)
						}
						continue
					}
				}
				done := false
				for f := range written[key] {
					done = done || slices.Contains(specPaths[f], change.Path)
				}
				if change.Path == "envVars" {
					done = s.envDone(key, action.Name, change, stored[key], written[key], disagree) || done
				}
				if !done {
					disagree("the plan changes %s's %s, and the sync does not", key, change.Path)
				}
			}
		}
	}
	sort.Strings(out)
	return out
}

// variablesWrite holds w, a write to a Secret or the variable store, to the
// plan: it belongs to an entry that changes the resource's variables, and a
// service's store write writes only the variables that entry names.
func (s approvedSync) variablesWrite(w syncWrite, entries map[string]apps.BlueprintPlanAction, stored map[string]map[string]bool, disagree func(string, ...any)) {
	key, journal := s.owner(w)
	action, ok := entries[key]
	switch {
	case key == "":
		disagree("the sync writes %s, which belongs to no resource of the plan", w)
		return
	case !ok || (action.Operation != apps.BlueprintPlanCreate && action.Operation != apps.BlueprintPlanUpdate):
		disagree("the sync writes %s's variables (%s), and the plan leaves %s as it is", key, w, key)
		return
	case action.Operation == apps.BlueprintPlanCreate || journal || w.kind == writeSecret:
		return
	}
	if stored[key] == nil {
		stored[key] = map[string]bool{}
	}
	var env *apps.BlueprintEnvChanges
	for _, change := range action.ChangedFields {
		if change.Path == "envVars" {
			env = change.EnvChanges
		}
	}
	for _, k := range w.fields {
		stored[key][k] = true
		if action.Kind == apps.BlueprintResourceService && (env == nil || (!env.Partial && !slices.Contains(env.Created, k) && !slices.Contains(env.Updated, k))) {
			disagree("the sync writes %s's variable %s, which the plan does not name", key, k)
		}
	}
}

// envDone reports whether the sync made a service's or a group's envVars
// entry: it wrote each variable the entry creates or updates and linked each
// group it adds, or, for an entry that names none, wrote some variable.
func (s approvedSync) envDone(key, name string, change apps.BlueprintFieldChange, stored, written map[string]bool, disagree func(string, ...any)) bool {
	env := change.EnvChanges
	if env == nil || len(env.Created)+len(env.Updated)+len(env.AddedGroups) == 0 {
		return len(stored) > 0 || written["env"] || written["annotation:"+core.AnnotationBlueprintEnv]
	}
	done := true
	for _, k := range slices.Concat(env.Created, env.Updated) {
		if !stored[k] && !written["env"] {
			disagree("the plan writes %s's variable %s, and the sync does not", key, k)
			done = false
		}
	}
	for _, g := range env.AddedGroups {
		if slices.Contains(s.before.groups[name], g) || !slices.Contains(s.after.groups[name], g) {
			disagree("the plan links %s to group %s, and the sync does not", key, g)
			done = false
		}
	}
	return done
}

// replaced reports whether change is a plan entry of what a deploy replaces
// (planReplacedRelease): one whose message names a running or rolling-out
// release.
func replaced(change apps.BlueprintFieldChange) bool {
	switch change.Path {
	case "build", "commit":
		return true
	case "image":
		return change.From != ""
	}
	return false
}

// disagreeRelease holds deploy d of service key, which the sync opened over
// ran, to the plan's update: it runs the release the plan names, or the one
// that ran, or a source the file changes.
func disagreeRelease(disagree func(string, ...any), key string, action apps.BlueprintPlanAction, paths map[string]bool, ran, d store.Deploy, known releases) {
	named := map[string]apps.BlueprintFieldChange{}
	for _, change := range action.ChangedFields {
		named[change.Path] = change
	}
	ranCommit, ranBuild, ranImage := ran.Commit, ran.BuildID, ran.Image
	commit, build, image := d.Commit, d.BuildID, d.Image
	switch {
	case paths["image"] || paths["repo"] || paths["branch"] || paths["buildSource"] || paths["runtime"]:
		// A source the file changes is its own entry.
	case build != "" || ranBuild != "":
		if change, ok := named["build"]; ok {
			if change.From != ranBuild || change.To != build {
				disagree("%s's deploy replaces build %s with %s, and the plan says %s with %s", key, ranBuild, build, change.From, change.To)
			}
		} else if build != ranBuild {
			disagree("%s's deploy replaces build %s with %s, which the plan does not say", key, ranBuild, build)
		}
	case commit != "" || ranCommit != "":
		change, ok := named["commit"]
		switch {
		case ok && (change.From != ranCommit || (known.head != "" && commit != known.head)):
			disagree("%s's deploy replaces commit %s with %s, and the plan says %s with the latest on %s (%s)", key, ranCommit, commit, change.From, change.To, known.head)
		case !ok && commit != ranCommit && (ran.Trigger == store.TriggerRollback || ran.CommitChosen):
			disagree("%s's deploy replaces commit %s, which someone chose, with %s, which the plan does not say", key, ranCommit, commit)
		}
	case image != "" || ranImage != "":
		if change, ok := named["image"]; ok {
			if !known.sameImage(change.From, ranImage) || !known.sameImage(change.To, image) {
				disagree("%s's deploy replaces image %s with %s, and the plan says %s with %s", key, ranImage, image, change.From, change.To)
			}
		} else if !known.sameImage(image, ranImage) {
			disagree("%s's deploy replaces image %s with %s, which the plan does not say", key, ranImage, image)
		}
	}
}

// live is the operator taking the newest deploy of service name live on image.
func (a *agreementPG) live(t *testing.T, name, image string) string {
	t.Helper()
	id := a.serviceID(t, name)
	a.serve(t, id, image)
	return id
}

// agrees plans the file, approves the plan and checks that the sync did what
// the plan says, and nothing else. It answers the sync.
func (a *agreementPG) agrees(t *testing.T, known releases) approvedSync {
	t.Helper()
	s, ok := a.planThenApprove(t)
	if !ok {
		t.Fatalf("the plan of %q found no changes", a.file)
	}
	for _, d := range s.disagreements(known) {
		t.Errorf("%s", d)
	}
	if t.Failed() {
		t.Logf("plan: %s", planText(s.plan))
		for _, w := range s.writes {
			t.Logf("write: %s", w)
		}
	}
	return s
}

// entry is the plan's entry of kind and name.
func (s approvedSync) entry(kind apps.BlueprintResourceKind, name string) apps.BlueprintPlanAction {
	for _, action := range s.plan.Actions {
		if action.Kind == kind && action.Name == name {
			return action
		}
	}
	return apps.BlueprintPlanAction{}
}

// replacement is the path of the plan's entry of what service name's deploy
// replaces (image, build or commit), "" for none.
func (s approvedSync) replacement(name string) string {
	for _, action := range s.plan.Actions {
		for _, change := range action.ChangedFields {
			if action.Name == name && replaced(change) {
				return change.Path
			}
		}
	}
	return ""
}

// restart is a Restart of service name, which the operator takes live on
// image.
func (a *agreementPG) restart(t *testing.T, name, image string) {
	t.Helper()
	callTool[any](t, a.session, "restart_service", map[string]any{"serviceId": a.serviceID(t, name)})
	a.live(t, name, image)
}

func planText(plan apps.BlueprintPlan) string {
	raw, _ := json.Marshal(plan)
	return string(raw)
}

// w7/m1093: an approved sync makes the changes of the plan it was approved
// from, and no others: each write and deploy is an entry of the plan, and
// each entry is done. The cases are the sources a service runs (a prebuilt
// image, a build source's build, its own repository and a commit someone
// chose), with and without a release someone picked, a Postgres, a Key Value,
// an environment group and an environment move.
func TestPGABlueprintSyncDoesWhatItsPlanSays(t *testing.T) {
	t.Run("prebuilt image", func(t *testing.T) {
		a := newAgreementPG(t)
		digest := func(n int) string { return fmt.Sprintf("docker.io/library/nginx@sha256:%064x", n) }
		known := releases{pulls: map[string]string{digest(1): "docker.io/library/nginx:1.27", digest(2): "docker.io/library/nginx:2.5"}}
		a.file = "services:\n- type: web\n  name: web\n  runtime: image\n  plan: free\n  image: {url: docker.io/library/nginx:1.27}\n"
		a.agrees(t, known)
		a.live(t, "web", digest(1))
		a.file += "  maxShutdownDelaySeconds: 77\n"
		a.agrees(t, known)
		a.live(t, "web", digest(1))
		callTool[any](t, a.session, "trigger_deploy", map[string]any{"serviceId": a.serviceID(t, "web"), "imageUrl": "docker.io/library/nginx:2.5"})
		a.live(t, "web", digest(2))
		a.file += "  healthCheckPath: /up\n"
		if s := a.agrees(t, known); s.replacement("web") != "image" {
			t.Errorf("the plan after an imageUrl deploy = %s, want it to name the image it replaces", planText(s.plan))
		}
		a.live(t, "web", digest(1))
		a.restart(t, "web", digest(1))
		a.file += "  dockerCommand: ./serve\n"
		if s := a.agrees(t, known); s.replacement("web") != "" {
			t.Errorf("the plan after a Restart of the last pull = %s, want it to name nothing it replaces", planText(s.plan))
		}
	})

	t.Run("build source", func(t *testing.T) {
		a := newAgreementPG(t)
		var known releases
		a.srv.Apps.Commits = fixedCommitResolver{commit: store.CommitInfo{Hash: strings.Repeat("a", 40), Message: "ship"}}
		built := func(name string, n int) string {
			return fmt.Sprintf("zot.bex-registry.svc:5000/%s/%s@sha256:%064x", a.owner, name, n)
		}
		var source struct {
			ID string `json:"id"`
		}
		a.rest(t, http.MethodPost, "/v1/build-sources", fmt.Sprintf(`{"ownerId":%q,"name":"src","git":{"repoUrl":"https://github.com/acme/mono","branch":"main","runtime":"docker"}}`, a.owner), http.StatusCreated, &source)
		a.serve(t, source.ID, built(source.ID, 1))
		a.file = "services:\n- type: web\n  name: web\n  plan: free\n  buildSource: src\n"
		a.agrees(t, known)
		id := a.live(t, "web", built("web", 1))
		first := groupDeployPG{a.buildSourcePG, id}.deploys(t)[0]
		a.file += "  maxShutdownDelaySeconds: 77\n"
		a.agrees(t, known)
		a.live(t, "web", built("web", 1))

		a.srv.Apps.Commits = fixedCommitResolver{commit: store.CommitInfo{Hash: strings.Repeat("b", 40), Message: "ship"}}
		var answer any
		a.rest(t, http.MethodPost, "/v1/build-sources/"+source.ID+"/builds", `{"deploy":{"serviceScope":"none"}}`, http.StatusCreated, &answer)
		a.serve(t, source.ID, built(source.ID, 2))
		a.rest(t, http.MethodPost, "/v1/services/"+id+"/deploys", `{}`, http.StatusCreated, &answer)
		a.live(t, "web", built("web", 2))
		callTool[any](t, a.session, "rollback_deploy", map[string]any{"serviceId": id, "deployId": first.ID})
		a.live(t, "web", built("web", 1))
		a.file += "  healthCheckPath: /up\n"
		if s := a.agrees(t, known); s.replacement("web") != "build" {
			t.Errorf("the plan after a rollback = %s, want it to name the build it replaces", planText(s.plan))
		}
		a.live(t, "web", built("web", 2))
		a.restart(t, "web", built("web", 2))
		a.file += "  dockerCommand: ./serve\n"
		if s := a.agrees(t, known); s.replacement("web") != "" {
			t.Errorf("the plan after a Restart of the current build = %s, want it to name nothing it replaces", planText(s.plan))
		}
	})

	t.Run("own repository and a chosen commit", func(t *testing.T) {
		a := newAgreementPG(t)
		branch := &movingBranch{}
		a.srv.Apps.Commits, a.srv.Deploys.Commits = branch, branch
		commit := func(n int) string { return fmt.Sprintf("%040x", n) }
		built := func(n int) string {
			return fmt.Sprintf("zot.bex-registry.svc:5000/%s/web:gen-%d@sha256:%064x", a.owner, n, n)
		}
		branch.head = commit(1)
		a.file = "services:\n- type: web\n  name: web\n  plan: free\n  runtime: docker\n  repo: https://github.com/acme/web\n  branch: main\n  autoDeployTrigger: \"off\"\n"
		a.agrees(t, releases{head: branch.head})
		id := a.live(t, "web", built(1))
		first := groupDeployPG{a.buildSourcePG, id}.deploys(t)[0]
		branch.head = commit(2)
		callTool[any](t, a.session, "trigger_deploy", map[string]any{"serviceId": id})
		a.live(t, "web", built(2))
		callTool[any](t, a.session, "rollback_deploy", map[string]any{"serviceId": id, "deployId": first.ID})
		a.live(t, "web", built(1))
		a.file += "  maxShutdownDelaySeconds: 77\n"
		if s := a.agrees(t, releases{head: branch.head}); s.replacement("web") != "commit" {
			t.Errorf("the plan after a rollback = %s, want it to name the commit it replaces", planText(s.plan))
		}
		a.live(t, "web", built(2))
		callTool[any](t, a.session, "trigger_deploy", map[string]any{"serviceId": id, "commitId": commit(1)})
		a.live(t, "web", built(1))
		a.file += "  healthCheckPath: /up\n"
		if s := a.agrees(t, releases{head: branch.head}); s.replacement("web") != "commit" {
			t.Errorf("the plan after a chosen commit = %s, want it to name the commit it replaces", planText(s.plan))
		}
		a.live(t, "web", built(2))
		a.restart(t, "web", built(2))
		a.file += "  dockerCommand: ./serve\n"
		if s := a.agrees(t, releases{head: branch.head}); s.replacement("web") != "" {
			t.Errorf("the plan after a Restart of the latest commit = %s, want it to name nothing it replaces", planText(s.plan))
		}
	})

	t.Run("Postgres and Key Value", func(t *testing.T) {
		a := newAgreementPG(t)
		var known releases
		const file = "databases:\n- name: db\n  plan: free\n  ipAllowList: %s\nservices:\n- type: keyvalue\n  name: cache\n  plan: free\n  ipAllowList: []\n  maxmemoryPolicy: %s\n"
		a.file = fmt.Sprintf(file, "[]", "allkeys-lru")
		a.agrees(t, known)
		a.file = fmt.Sprintf(file, "[{source: 10.0.0.0/8, description: office}]", "noeviction")
		a.agrees(t, known)
	})

	t.Run("environment group", func(t *testing.T) {
		a := newAgreementPG(t)
		// The redeploy a group's variables open reruns the release web serves,
		// the last pull of its tag.
		known := releases{pulls: map[string]string{fmt.Sprintf("docker.io/library/nginx@sha256:%064x", 1): "docker.io/library/nginx:1.27"}}
		const web = "services:\n- type: web\n  name: web\n  runtime: image\n  plan: free\n  image: {url: docker.io/library/nginx:1.27}\n  envVars:\n  - fromGroup: shared\n"
		a.file = web + "envVarGroups:\n- name: shared\n  envVars:\n  - key: A\n    value: \"1\"\n- name: other\n  envVars:\n  - key: B\n    value: \"1\"\n"
		a.agrees(t, known)
		a.live(t, "web", fmt.Sprintf("docker.io/library/nginx@sha256:%064x", 1))
		a.file = web + "  - fromGroup: other\n  - key: SECRET\n    generateValue: true\n" +
			"envVarGroups:\n- name: shared\n  envVars:\n  - key: A\n    value: \"2\"\n- name: other\n  envVars:\n  - key: B\n    value: \"1\"\n"
		a.agrees(t, known)
		a.live(t, "web", fmt.Sprintf("docker.io/library/nginx@sha256:%064x", 1))
		// A group's variable alone redeploys web, a linked service, and the
		// plan names that redeploy on web's entry (w7/115, found by this test).
		a.file = strings.Replace(a.file, "value: \"2\"", "value: \"3\"", 1)
		if s := a.agrees(t, known); !strings.Contains(s.entry(apps.BlueprintResourceService, "web").Message, "environment group shared") {
			t.Errorf("web's entry = %+v, want it to name the redeploy group shared's variables open", s.entry(apps.BlueprintResourceService, "web"))
		}
	})

	t.Run("environment move", func(t *testing.T) {
		a := newAgreementPG(t)
		var known releases
		a.file = regroupManifest("shop", "staging")
		a.agrees(t, known)
		a.live(t, "web", fmt.Sprintf("docker.io/library/nginx@sha256:%064x", 1))
		a.file = regroupManifest("shop", "production")
		a.agrees(t, known)
	})
}

// w7/m1093: the agreement is no tautology. A sync that makes one write its
// plan does not list, or leaves out one change its plan lists, disagrees.
func TestPGABlueprintSyncAgreementCatchesADifference(t *testing.T) {
	for _, c := range []struct {
		name   string
		tamper func(before, next *appv1alpha1.App)
		want   string
	}{
		{"an unplanned write", func(_, next *appv1alpha1.App) { next.Spec.HealthCheckPath = "/seeded" },
			"the sync writes service web's healthCheckPath, which the plan does not list"},
		{"a skipped entry", func(before, next *appv1alpha1.App) {
			next.Spec.MaxShutdownDelaySeconds = before.Spec.MaxShutdownDelaySeconds
		}, "the plan changes service web's maxShutdownDelaySeconds, and the sync does not"},
	} {
		t.Run(c.name, func(t *testing.T) {
			a := newAgreementPG(t)
			a.file = "services:\n- type: web\n  name: web\n  runtime: image\n  plan: free\n  image: {url: docker.io/library/nginx:1.27}\n"
			a.agrees(t, releases{})
			a.live(t, "web", fmt.Sprintf("docker.io/library/nginx@sha256:%064x", 1))
			a.file += "  maxShutdownDelaySeconds: 77\n"
			a.writes.tamper = func(before, next *appv1alpha1.App) {
				if !reflect.DeepEqual(before.Spec, next.Spec) {
					c.tamper(before, next)
				}
			}
			s, _ := a.planThenApprove(t)
			if got := s.disagreements(releases{}); !slices.Contains(got, c.want) {
				t.Errorf("disagreements = %q, want %q among them", got, c.want)
			}
		})
	}
}
