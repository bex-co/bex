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
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/logs"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/webhooks"
	"github.com/bex-co/bex/lego/backend/internal/workspaces"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// answer is what one surface said to one filter: a refusal with its sentence,
// or the ids it listed.
type answer struct {
	refused bool
	message string
	status  string
	// raw is every part of the refusal the caller reads: REST's whole body,
	// GraphQL's errors with their extensions, MCP's text (w22/m1214).
	raw string
}

func (a answer) String() string {
	if a.refused {
		return fmt.Sprintf("refused(%s) %q", a.status, a.message)
	}
	return "ok"
}

// filterCase is one input sent to every surface of a twin: the REST query
// parameters it sets (a surface applies it when it declares all of them).
type filterCase struct {
	name   string
	params [][2]string
	// refused is whether the contract refuses the input, so a case every
	// surface accepts alike still fails: `limit 101` is a limit the logs
	// list admits (1 to 1000) and a cursor REST cannot judge without a page.
	refused bool
}

// refusalSentence strips the prefix some surfaces lead a refusal with, so the
// same sentence compares equal.
func refusalSentence(message string) string {
	message = strings.TrimPrefix(message, "bad request: ")
	return strings.TrimSpace(message)
}

type censusEnv struct {
	t *testing.T
	h http.Handler
	// excused is h for the REST paths in censusSpecMisdeclared: the same
	// handler, whose response violations land in excusedTB instead of failing the
	// test, so TestCensusSpecExceptionsStayScoped can judge them.
	excused   http.Handler
	excusedTB *recordingTB
	cs        *mcp.ClientSession
	schema    *graphql.Schema
	ctx       context.Context
	mcpArgs   map[string]map[string]bool
	mcpArrays map[string][]string
	pin       *renderMCPContract
	// fixture maps the placeholder ids listTwins names ("blp-1") to the ids of
	// the rows the census seeded.
	fixture map[string]string
	// foreign is the id of a row a second workspace owns, by list.
	foreign map[string]string
}

// censusChecker is the census caller's OpenFGA: every relation, but on no
// workspace other than its own, tea-a, as a member of tea-a alone is
// answered. A list that authorizes a named workspace directly then refuses
// tea-b and one that exists nowhere alike (w6/421).
type censusChecker struct{}

func (censusChecker) Check(_ context.Context, _, _, object string) (bool, error) {
	workspace, ok := strings.CutPrefix(object, core.WorkspaceObjectPrefix)
	return !ok || workspace == "tea-a", nil
}

// censusStagedEnvironment is tea-a's environment a test may label its extra
// rows with (newCensusEnv).
const censusStagedEnvironment = "evm-aaaaaaaaaaaaaaaaaaaa"

// censusDatastore is a ready Key Value store and a ready database of
// tenant's, named name and created at created.
func censusDatastore(tenant, name string, created time.Time) (*appv1alpha1.KeyValue, *appv1alpha1.Database) {
	meta := func(id string) metav1.ObjectMeta {
		return metav1.ObjectMeta{Name: id, Namespace: "default", Labels: map[string]string{core.LabelTenant: tenant},
			CreationTimestamp: metav1.NewTime(created)}
	}
	return &appv1alpha1.KeyValue{ObjectMeta: meta(ids.New(ids.KeyValue)), Spec: appv1alpha1.KeyValueSpec{Name: name, Plan: "starter"},
			Status: appv1alpha1.KeyValueStatus{Phase: appv1alpha1.KVPhaseReady}},
		&appv1alpha1.Database{ObjectMeta: meta(ids.New(ids.Postgres)), Spec: appv1alpha1.DatabaseSpec{Name: name, Plan: "starter"},
			Status: appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseReady}}
}

// newCensusEnv is the composed server with every list wired, over the rows
// below and any extra cluster objects a test adds.
func newCensusEnv(t *testing.T, extra ...client.Object) *censusEnv {
	t.Helper()
	at := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC)
	// Two Key Value stores and two Postgres databases a week apart, and one of
	// each in another workspace, which the tenant label keeps out of every list.
	earlyDS, lateDS := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 7, 8, 0, 0, 0, 0, time.UTC)
	kvEarly, dbEarly := censusDatastore("tea-a", "cache", earlyDS)
	kvLate, dbLate := censusDatastore("tea-a", "queue", lateDS)
	kvForeign, dbForeign := censusDatastore("tea-b", "other", lateDS)
	base := &core.Base{
		Client: fakeClient(append([]client.Object{kvEarly, kvLate, kvForeign, dbEarly, dbLate, dbForeign, eventsApp(),
			tenantBuildSource("tea-a", "bds-aaaaaaaaaaaaaaaaaaaa", "alpha"),
			tenantBuildSource("tea-a", "bds-bbbbbbbbbbbbbbbbbbbb", "beta"),
			tenantBuildSource("tea-a", "bds-cccccccccccccccccccc", "gamma"),
			tenantWebApp("tea-a", "srv-aaaaaaaaaaaaaaaaaaaa", "api"),
			tenantWebApp("tea-a", "srv-bbbbbbbbbbbbbbbbbbbb", "worker")}, extra...)...), Namespace: "default", Authz: censusChecker{},
		Workspace: coretest.Workspaces{"tea-a"},
		Clock:     func() time.Time { return at },
	}
	fixture := map[string]string{
		"blp-1": ids.New(ids.Blueprint), "whk-1": ids.New(ids.Webhook), "bds-1": "bds-aaaaaaaaaaaaaaaaaaaa",
		"kv-1": kvEarly.Name, "pg-1": dbEarly.Name,
	}
	bps, bpID := newConformBlueprintStore("tea-a")
	bps.bps[fixture["blp-1"]], bps.syncs[fixture["blp-1"]] = bps.bps[bpID], bps.syncs[bpID]
	whs := newConformWebhookStore()
	whs.endpoints[fixture["whk-1"]] = store.WebhookEndpoint{ID: fixture["whk-1"], TenantID: "tea-a", Name: "hook",
		URL: "https://example.com/hook", Secret: "whsec_a", Enabled: true, CreatedAt: at, UpdatedAt: at}
	secondHook := ids.New(ids.Webhook)
	whs.endpoints[secondHook] = store.WebhookEndpoint{ID: secondHook, TenantID: "tea-a", Name: "second",
		URL: "https://example.com/second", Secret: "whsec_b", Enabled: true, CreatedAt: at.Add(time.Hour), UpdatedAt: at.Add(time.Hour)}
	// Two deliveries a week apart, one delivered and one failed, so status and
	// the sent window each leave one row; another workspace's endpoint holds a
	// delivery whose id is the foreign cursor (w2/115).
	early, late := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 7, 8, 0, 0, 0, 0, time.UTC)
	attempt := func(endpoint, status string, sent time.Time) store.WebhookAttempt {
		return store.WebhookAttempt{ID: ids.New(ids.WebhookDelivery), EndpointID: endpoint, EventID: ids.New(ids.Event),
			EventType: webhooks.TypeDeployEnded, ServiceID: ids.New(ids.Service), Status: status, AttemptNumber: 1,
			StatusCode: 200, SentAt: &sent, CreatedAt: sent}
	}
	whs.attempts[fixture["whk-1"]] = []store.WebhookAttempt{
		attempt(fixture["whk-1"], store.WebhookAttemptDelivered, late), attempt(fixture["whk-1"], store.WebhookAttemptFailed, early)}
	foreignHook := ids.New(ids.Webhook)
	whs.endpoints[foreignHook] = store.WebhookEndpoint{ID: foreignHook, TenantID: "tea-b", Name: "other",
		URL: "https://example.com/other", Secret: "whsec_c", Enabled: true, CreatedAt: at, UpdatedAt: at}
	foreignDelivery := attempt(foreignHook, store.WebhookAttemptDelivered, late)
	whs.attempts[foreignHook] = []store.WebhookAttempt{foreignDelivery}
	bps.syncs[fixture["blp-1"]] = append(bps.syncs[fixture["blp-1"]], store.BlueprintSync{ID: ids.New(ids.BlueprintSync),
		BlueprintID: fixture["blp-1"], CommitID: "fedcba9876543210fedcba9876543210fedcba98", State: "success", StartedAt: at, CreatedAt: at})
	// A second sync of another workspace's blueprint is the foreign sync cursor.
	foreignBP, foreignBPID := newConformBlueprintStore("tea-b")
	bps.bps[foreignBPID], bps.syncs[foreignBPID] = foreignBP.bps[foreignBPID], foreignBP.syncs[foreignBPID]
	fixture["blp-foreign"] = foreignBPID
	pes := newConformProjectEnvStore()
	prj := ids.New(ids.Project)
	pes.projects[prj] = store.Project{ID: prj, TenantID: "tea-a", Name: "alpha", CreatedAt: at, UpdatedAt: at}
	evm := ids.New(ids.Environment)
	pes.envs[evm] = store.Environment{ID: evm, ProjectID: prj, TenantID: "tea-a", Name: "prod", CreatedAt: at, UpdatedAt: at, ProtectedStatus: "unprotected"}
	fixture["prj-1"], fixture["evm-1"] = prj, evm
	foreignPrj := ids.New(ids.Project)
	pes.projects[foreignPrj] = store.Project{ID: foreignPrj, TenantID: "tea-b", Name: "other", CreatedAt: at, UpdatedAt: at}
	foreignEvm := ids.New(ids.Environment)
	pes.envs[foreignEvm] = store.Environment{ID: foreignEvm, ProjectID: foreignPrj, TenantID: "tea-b", Name: "other", CreatedAt: at, UpdatedAt: at, ProtectedStatus: "unprotected"}
	fixture["evm-foreign"] = foreignEvm
	// The environment a test's extra rows are staged in, a project's that no
	// list holds, so a list that looks its environmentId up finds it (w6/421)
	// and no other list's rows change.
	stagedEvm := ids.EnvironmentStorageID(censusStagedEnvironment)
	pes.envs[stagedEvm] = store.Environment{ID: stagedEvm, ProjectID: ids.New(ids.Project), TenantID: "tea-a", Name: "staged", CreatedAt: at, UpdatedAt: at, ProtectedStatus: "unprotected"}
	// The sandbox lists read the group, image, snapshot and execution stores
	// the conformance suite's fake provides; the sandbox listed by id has ended,
	// so its record answers where the runtime has none.
	sbs := newConformSandboxStore("tea-a")
	var group string
	for id := range sbs.groups {
		group = id
	}
	secondGroup := ids.New(ids.SandboxGroup)
	sbs.groups[secondGroup] = store.SandboxGroup{ID: secondGroup, WorkspaceID: "tea-a", Name: "second", ConcurrencyLimit: 2, CreatedAt: at, UpdatedAt: at}
	// "sbg-first" is whichever of the two groups the PG order lists first (ties on
	// created_at go to the larger id), the id a cursor
	// page starts after.
	fixture["sbg-first"] = max(group, secondGroup)
	foreignGroup := ids.New(ids.SandboxGroup)
	sbs.groups[foreignGroup] = store.SandboxGroup{ID: foreignGroup, WorkspaceID: "tea-b", Name: "other", ConcurrencyLimit: 2, CreatedAt: at, UpdatedAt: at}
	box := ids.New(ids.Sandbox)
	fixture["sbg-1"], fixture["sbx-1"] = group, box
	build := store.SandboxBuild{ID: ids.New(ids.SandboxBuild), WorkspaceID: "tea-a", SandboxGroupID: group, Name: "img",
		Status: store.SandboxBuildSucceeded, CreatedAt: at, UpdatedAt: at}
	sbs.builds[build.ID] = build
	foreignBuild := build
	foreignBuild.ID, foreignBuild.WorkspaceID, foreignBuild.SandboxGroupID = ids.New(ids.SandboxBuild), "tea-b", foreignGroup
	sbs.builds[foreignBuild.ID] = foreignBuild
	failedBuild := build
	failedBuild.ID, failedBuild.Status, failedBuild.Name = ids.New(ids.SandboxBuild), store.SandboxBuildFailed, "img-failed"
	sbs.builds[failedBuild.ID] = failedBuild
	snap := store.SandboxSnapshot{ID: ids.New(ids.SandboxSnapshot), WorkspaceID: "tea-a", SandboxGroupID: group, SourceSandboxID: box,
		Kind: store.SandboxSnapshotFilesystem, Status: store.SandboxSnapshotAvailable, Plan: string(sandbox.DefaultPlan), RequestedAt: at}
	sbs.snapshots[snap.ID] = snap
	creating := snap
	creating.ID, creating.Status = ids.New(ids.SandboxSnapshot), store.SandboxSnapshotCreating
	sbs.snapshots[creating.ID] = creating
	foreignSnap := snap
	foreignSnap.ID, foreignSnap.WorkspaceID, foreignSnap.SandboxGroupID = ids.New(ids.SandboxSnapshot), "tea-b", foreignGroup
	sbs.snapshots[foreignSnap.ID] = foreignSnap
	exe := store.SandboxExecution{ID: ids.New(ids.SandboxExecution), WorkspaceID: "tea-a", SandboxID: box,
		Type: "runs", Operation: "sync", Command: "true", Subject: "user-1", StartedAt: at}
	sbs.execs[exe.ID] = exe
	foreignExe := exe
	foreignExe.ID, foreignExe.WorkspaceID, foreignExe.SandboxID = ids.New(ids.SandboxExecution), "tea-b", ids.New(ids.Sandbox)
	sbs.execs[foreignExe.ID] = foreignExe
	view, _ := json.Marshal(sandbox.Sandbox{ID: box})
	sbs.records[box] = store.SandboxRecord{WorkspaceID: "tea-a", SandboxID: box, Owner: "user-1", View: view, TerminatedAt: &at}
	// Two builds of the first build source, a week apart.
	deployStore := newConformMutableDeployStore()
	for i, status := range []string{store.DeployLive, store.DeployBuildFailed} {
		created := early.Add(time.Duration(i) * 7 * 24 * time.Hour)
		deployStore.byApp[fixture["bds-1"]] = append(deployStore.byApp[fixture["bds-1"]], store.Deploy{ID: ids.New(ids.Deploy),
			AppID: fixture["bds-1"], Trigger: store.TriggerAPI, Image: "img:v1", Status: status, CreatedAt: created, UpdatedAt: created})
	}
	foreignDeploy := store.Deploy{ID: ids.New(ids.Deploy), AppID: "bds-bbbbbbbbbbbbbbbbbbbb", Trigger: store.TriggerAPI, Image: "img:v1",
		Status: store.DeployLive, CreatedAt: at, UpdatedAt: at}
	deployStore.byApp[foreignDeploy.AppID] = []store.Deploy{foreignDeploy}
	// Two disks a week apart, two registry credentials of different registries
	// and two workspaces the caller belongs to; each list also holds a row of
	// another workspace, whose id is the foreign cursor.
	dks := newConformDiskStore()
	for i, name := range []string{"data", "cache"} {
		d, _ := dks.CreateDisk(context.Background(), "tea-a", "", name, "/"+name, 1)
		d.CreatedAt = early.Add(time.Duration(i) * 7 * 24 * time.Hour)
		d.UpdatedAt = d.CreatedAt
		dks.disks[d.ID] = d
		fixture["dsk-"+name] = d.ID
	}
	foreignDisk, _ := dks.CreateDisk(context.Background(), "tea-b", "", "other", "/other", 1)
	rcs := newFakeRCStore()
	for i, c := range []store.RegistryCredential{{Name: "hub", Host: "docker.io", Username: "alice"}, {Name: "gh", Host: "ghcr.io", Username: "bob"}} {
		c.ID, c.WorkspaceID = ids.New(ids.RegistryCredential), "tea-a"
		c.CreatedAt = early.Add(time.Duration(i) * 7 * 24 * time.Hour)
		c.UpdatedAt = c.CreatedAt
		rcs.rows[c.ID] = c
		fixture["rgc-"+c.Name] = c.ID
	}
	foreignCred := store.RegistryCredential{ID: ids.New(ids.RegistryCredential), WorkspaceID: "tea-b", Name: "other", Host: "docker.io", Username: "carol", CreatedAt: at, UpdatedAt: at}
	rcs.rows[foreignCred.ID] = foreignCred
	wss := &censusWorkspaceStore{tenants: []store.Tenant{
		{ID: "tea-a", Name: "alpha", DisplayName: "Alpha Team", Plan: store.PlanPro, CreatedAt: early},
		{ID: "tea-c", Name: "gamma", DisplayName: "Gamma Team", Plan: store.PlanPro, CreatedAt: late}}}
	fixture["dsk-1"], fixture["rgc-1"] = foreignDisk.ID, foreignCred.ID
	// Two env groups a week apart, one in the environment, and another
	// workspace's group whose id is the foreign cursor.
	evgs := newConformEnvGroupStore()
	for i, g := range []store.EnvGroup{{Name: "shared", EnvironmentID: ids.EnvironmentStorageID(evm)}, {Name: "plain"}} {
		g.ID, g.TenantID = ids.New(ids.EnvGroup), "tea-a"
		g.CreatedAt = early.Add(time.Duration(i) * 7 * 24 * time.Hour)
		g.UpdatedAt = g.CreatedAt
		evgs.groups[g.ID] = g
		fixture["evg-"+g.Name] = g.ID
	}
	foreignGroupEnv := store.EnvGroup{ID: ids.New(ids.EnvGroup), TenantID: "tea-b", Name: "other", CreatedAt: at, UpdatedAt: at}
	evgs.groups[foreignGroupEnv.ID] = foreignGroupEnv
	alpha, beta, foreignBox := ids.New(ids.Sandbox), ids.New(ids.Sandbox), ids.New(ids.Sandbox)
	sandboxUpstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// A sandbox looked up by id is not there; the list is empty.
		if strings.HasPrefix(r.URL.Path, "/sandboxes/") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		// Two running and suspended sandboxes of the workspace, and one of
		// another workspace the list must leave out.
		item := func(id, workspace, state string, created time.Time) map[string]any {
			return map[string]any{"id": id, "createdAt": created, "status": map[string]string{"state": state}, "metadata": map[string]string{
				"bex.co/owner": "user-1", "bex.co/workspace": workspace, "app.bex.co/regime": "sandbox", "bex.co/network-policy": "deny-all"}}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"items":      []any{item(alpha, "tea-a", "Running", at), item(beta, "tea-a", "Paused", at.Add(time.Hour)), item(foreignBox, "tea-b", "Running", at)},
			"pagination": map[string]any{"page": 1, "pageSize": 200, "totalItems": 3, "totalPages": 1, "hasNextPage": false}})
	}))
	t.Cleanup(sandboxUpstream.Close)
	// Three variables and two secret files on the service the env lists name.
	secretStore := newMemSecretStore()
	secretStore.m["tea-a/"+envKey("web")] = map[string]string{"ALPHA": "1", "BETA": "2", "GAMMA": "3"}
	secretStore.m["tea-a/services/web/files"] = map[string]string{"a.pem": "one", "b.pem": "two"}
	// The service's events are Render's types only: REST lists bex's own
	// (the fixture's env_vars_changed) only for includeBexEvents=true, which
	// GraphQL and MCP do not take, so such a row is a deliberate difference
	// between the surfaces, not a filter's (w22/m984).
	serviceEvents := eventFixture(at)
	serviceEvents.rows = slices.DeleteFunc(serviceEvents.rows, func(r store.ServiceEventRow) bool { return r.Verb == "secrets.SetEnvVar" })
	h, srv := serverWith(t, base, Deps{EventStore: serviceEvents, JobStore: &listQueryJobStore{},
		Secrets: secretStore, BlueprintsStore: censusBlueprintStore{bps}, WebhookStore: whs, ProjectsStore: pes, EnvironmentsStore: pes, EnvGroupsStore: evgs,
		Store: dks, RegistryCredsStore: rcs, WorkspaceStore: wss,
		SandboxClient: sandbox.NewClient(sandboxUpstream.URL), SandboxGroups: sbs, SandboxImages: &sandbox.Images{Store: sbs},
		SandboxSnapshots: &sandbox.Snapshots{Store: sbs}, SandboxExecutions: sbs, SandboxRecords: sbs, DeployStore: deployStore,
		SandboxTemplates:       map[string]sandbox.Template{"base": {Image: "alpine:3", CPU: "500m", Memory: "512Mi"}},
		SandboxDefaultTemplate: "base",
		SandboxDefaultPlan:     sandbox.PlanStarter, PodLogs: staticLogs(map[string][]string{}),
		LogLabelValues: func(context.Context, string, string, logs.LogQuery) ([]string, error) { return nil, nil }})
	// The workspaces store lists two workspaces for the owners list, but the
	// caller acts in tea-a alone: with membership narrowing on, every other list
	// would also read tea-c and a tool would refuse to pick a workspace.
	base.MemberWorkspaceIDs = nil
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	pin, err := loadRenderMCPContract()
	if err != nil {
		t.Fatal(err)
	}
	excusedTB := &recordingTB{TB: t}
	muxes, err := srv.composedMuxes()
	if err != nil {
		t.Fatal(err)
	}
	env := &censusEnv{t: t, h: h, excused: validatingRenderResponses(excusedTB, muxes.rest, srv.wrapMuxes(muxes), unconfiguredSources(srv)...), excusedTB: excusedTB, cs: mcpSessionAs(t, srv, "user-1"), schema: &schema, pin: pin, fixture: fixture,
		foreign: map[string]string{"prj": foreignPrj, "sbg": foreignGroup, "whd": foreignDelivery.ID, "bsy": foreignBP.syncs[foreignBPID][0].ID,
			"snp": foreignSnap.ID, "exe": foreignExe.ID, "dsk": foreignDisk.ID, "evm": foreignEvm, "sbb": foreignBuild.ID, "bld": foreignDeploy.ID, "sbx": foreignBox, "whk": foreignHook, "kv": kvForeign.Name, "pg": dbForeign.Name, "evg": foreignGroupEnv.ID, "rgc": foreignCred.ID},
		ctx: core.WithIdentity(context.Background(), core.Identity{Subject: "user-1", Method: core.MethodSession})}
	env.mcpArgs = map[string]map[string]bool{}
	env.mcpArrays = map[string][]string{}
	for _, bt := range enumerateBexTools(t) {
		args := map[string]bool{}
		for _, a := range bt.Args {
			args[a] = true
			if slices.Contains(bt.Types[a], "array") {
				env.mcpArrays[bt.Name] = append(env.mcpArrays[bt.Name], a)
			}
		}
		env.mcpArgs[bt.Name] = args
	}
	return env
}

// censusBlueprintStore is the conformance Blueprint store with the planning
// half of the plan store, so GraphQL's sync list can ask whether a plan waits:
// none does, and no other plan method is used.
type censusBlueprintStore struct{ *conformBlueprintStore }

func (censusBlueprintStore) CreatePlannedBlueprint(context.Context, store.Blueprint) (store.Blueprint, error) {
	return store.Blueprint{}, store.ErrNotFound
}
func (censusBlueprintStore) UndoPlannedBlueprintCreate(context.Context, store.Blueprint) error {
	return store.ErrNotFound
}
func (censusBlueprintStore) InsertPlannedBlueprintSync(context.Context, store.PlannedBlueprintSync) (store.PlannedBlueprintSync, error) {
	return store.PlannedBlueprintSync{}, store.ErrNotFound
}
func (censusBlueprintStore) LatestBlueprintPlan(context.Context, string, time.Time) (store.PlannedBlueprintSync, error) {
	return store.PlannedBlueprintSync{}, store.ErrNotFound
}
func (censusBlueprintStore) BlueprintPlannedSync(context.Context, string, string) (store.PlannedBlueprintSync, error) {
	return store.PlannedBlueprintSync{}, store.ErrNotFound
}
func (censusBlueprintStore) SettleNoChangesPlan(context.Context, string, string, string) (store.Blueprint, error) {
	return store.Blueprint{}, store.ErrNotFound
}

// censusWorkspaceStore lists the workspaces the caller belongs to; every other
// WorkspaceStore method is left nil, so a list that needs one fails loudly.
type censusWorkspaceStore struct {
	workspaces.WorkspaceStore
	tenants []store.Tenant
}

func (s *censusWorkspaceStore) ListTenantsForSubject(context.Context, string) ([]store.Tenant, error) {
	return slices.Clone(s.tenants), nil
}

// GetTenant finds one of the listed workspaces, for the dead-id marker census
// that reads a workspace by an id that names none (w22/m1214).
func (s *censusWorkspaceStore) GetTenant(_ context.Context, id string) (store.Tenant, error) {
	for _, t := range s.tenants {
		if t.ID == id {
			return t, nil
		}
	}
	return store.Tenant{}, store.ErrNotFound
}

// twin is listTwins[op] with the placeholder ids replaced by the seeded rows.
func (e *censusEnv) twin(op string) listTwin {
	tw := listTwins[op]
	sub := func(v string) string {
		for k, id := range e.fixture {
			v = strings.ReplaceAll(v, k, id)
		}
		return v
	}
	swap := func(in map[string]any) map[string]any {
		if in == nil {
			return nil
		}
		out := map[string]any{}
		for k, v := range in {
			if str, ok := v.(string); ok {
				v = sub(str)
			}
			out[k] = v
		}
		return out
	}
	tw.rest, tw.op = sub(tw.rest), op
	tw.gqlFixed, tw.mcpFixed = swap(tw.gqlFixed), swap(tw.mcpFixed)
	if tw.restFixed != nil {
		fixed := map[string]string{}
		for k, v := range tw.restFixed {
			fixed[k] = sub(v)
		}
		tw.restFixed = fixed
	}
	return tw
}

// handlerFor is the handler a REST path is sent to: the checked one, except for
// a path whose pinned response schema is wrong (censusSpecMisdeclared).
func (e *censusEnv) handlerFor(path string) http.Handler {
	if base, _, _ := strings.Cut(path, "?"); censusSpecMisdeclared[base] != nil {
		return e.excused
	}
	return e.h
}

func (e *censusEnv) rest(path string, q url.Values) answer {
	e.t.Helper()
	target := "/v1/" + path
	if len(q) > 0 {
		target += "?" + q.Encode()
	}
	rec := do(e.t, e.handlerFor(path), http.MethodGet, target, testToken, "")
	if rec.Code < 400 {
		return answer{}
	}
	var body struct {
		Message string `json:"message"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	return answer{refused: true, status: fmt.Sprint(rec.Code), message: refusalSentence(body.Message), raw: rec.Body.String()}
}

func gqlLiteral(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func (e *censusEnv) graphql(field string, args map[string]any) answer {
	e.t.Helper()
	def := e.schema.QueryType().Fields()[field]
	keys := make([]string, 0, len(args))
	for k := range args {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		parts = append(parts, k+": "+gqlLiteral(args[k]))
	}
	query := "{ " + field
	if len(parts) > 0 {
		query += "(" + strings.Join(parts, ", ") + ")"
	}
	query += gqlSelection(def.Type) + " }"
	res := graphql.Do(graphql.Params{Schema: *e.schema, RequestString: query, Context: e.ctx})
	if len(res.Errors) == 0 {
		return answer{}
	}
	message := refusalSentence(res.Errors[0].Message)
	// raw is what the server sends: its redaction of a parse error's value
	// runs after execution.
	errs, _ := json.Marshal(sanitizeGraphQLErrors(context.Background(), res.Errors, false))
	return answer{refused: true, status: "gql", message: message, raw: string(errs)}
}

func (e *censusEnv) mcp(tool string, args map[string]any) answer {
	e.t.Helper()
	res, err := e.cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		return answer{refused: true, status: "mcp-protocol", message: refusalSentence(err.Error()), raw: err.Error()}
	}
	if !res.IsError {
		return answer{}
	}
	text := rendertest.MCPText(e.t, res)
	return answer{refused: true, status: "mcp", message: refusalSentence(text), raw: text}
}

// restFilterParams is the query parameters the pinned OpenAPI declares for op,
// with whether each is an enum.
func restFilterParams(t *testing.T, opID string) map[string]bool {
	t.Helper()
	contract, err := renderContractOnce()
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, item := range contract.document.Paths.Map() {
		for _, op := range item.Operations() {
			if op.OperationID != opID {
				continue
			}
			for _, p := range op.Parameters {
				if p.Value.In != "query" {
					continue
				}
				enum := false
				if s := p.Value.Schema; s != nil && s.Value != nil {
					enum = len(s.Value.Enum) > 0 || (s.Value.Items != nil && s.Value.Items.Value != nil && len(s.Value.Items.Value.Enum) > 0)
				}
				out[p.Value.Name] = enum
			}
		}
	}
	return out
}

// filterCases is every invalid input the census sends a twin whose REST
// operation declares the parameters involved.
func filterCases(t *testing.T, op string, declared map[string]bool) []filterCase {
	t.Helper()
	var cases []filterCase
	names := make([]string, 0, len(declared))
	for name := range declared {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		switch {
		case strings.HasSuffix(name, "Before"), strings.HasSuffix(name, "After"), strings.HasSuffix(name, "Time"):
			cases = append(cases,
				filterCase{name + " malformed", [][2]string{{name, "yesterday"}}, true},
				filterCase{name + " empty", [][2]string{{name, ""}}, true})
		case name == "cursor":
			// A cursor no list issued: Render refuses it (w6/m1165), and so
			// does every surface, each in REST's sentence: junk, a value of a
			// cursor's characters, and an id of a kind no list pages on
			// (core.CheckBareCursor, w6/392).
			cases = append(cases, filterCase{"cursor malformed", [][2]string{{"cursor", "!!not-a-cursor"}}, true},
				filterCase{"cursor unknown", [][2]string{{"cursor", "zzz"}}, true},
				filterCase{"cursor another kind", [][2]string{{"cursor", ids.New(ids.Invite)}}, true})
		case declared[name]:
			// Render's /services and routes list drop a type they do not know
			// (w6/401, w6/m1173), and its registry credentials list one no
			// credential has (w6/m1173).
			taken := []string{"list-services | type", "list-routes | type", "list-registry-credentials | type"}
			cases = append(cases, filterCase{name + " unknown value", [][2]string{{name, "not_a_value"}}, !slices.Contains(taken, op+" | "+name)})
		}
	}
	if _, ok := declared["limit"]; ok {
		// A zero is refused where Render refuses it, and taken, with the same
		// rows on every surface, where it takes it (renderZeroLimits).
		cases = append(cases,
			filterCase{"limit 0", [][2]string{{"limit", "0"}}, !renderZeroLimits[op].taken()},
			filterCase{"limit 101", [][2]string{{"limit", "101"}}, op != "list-logs" && op != "list-logs-values"})
	}
	for _, pair := range windowPairs(t, op) {
		// The lists split on an inverted window (renderListWindows), and the
		// log reads refuse one.
		refused := renderLogReads[op] || renderListWindows[op].refusal != nil
		cases = append(cases, filterCase{pair[0] + " after " + pair[1], [][2]string{{pair[0], windowLate}, {pair[1], windowEarly}}, refused})
	}
	return cases
}

// issuedMark marks a cursor case value as a list's own cursor: REST is sent
// the cursor its gate issues for it (renderCursors), GraphQL and MCP, which
// page on the bare one, the value itself.
const issuedMark = "issued:"

// restCursorValue is a case value as REST is sent it.
func restCursorValue(tw listTwin, name, value string) string {
	if inner, ok := strings.CutPrefix(value, issuedMark); ok && name == "cursor" {
		return issuedCursor(tw.op, inner)
	}
	return value
}

// bareCursorValue is a case value as GraphQL and MCP are sent it.
func bareCursorValue(name, value string) string {
	if inner, ok := strings.CutPrefix(value, issuedMark); ok && name == "cursor" {
		return inner
	}
	return value
}

// typed is a case value as a GraphQL or MCP argument: limit is a number there.
func typed(name, value string) any {
	if name == "limit" {
		var n int
		fmt.Sscan(value, &n)
		return n
	}
	return value
}

// surfacesOf sends tc to every surface of op's twin that declares the
// parameters involved and returns each answer, keyed by surface.
func (e *censusEnv) surfacesOf(tw listTwin, tc filterCase) map[string]answer {
	e.t.Helper()
	q := url.Values{}
	for k, v := range tw.restFixed {
		q.Set(k, v)
	}
	for _, p := range tc.params {
		q.Set(p[0], restCursorValue(tw, p[0], p[1]))
	}
	answers := map[string]answer{"REST": e.rest(tw.rest, q)}
	if field := e.schema.QueryType().Fields()[tw.graphql]; field != nil {
		have := map[string]bool{}
		for _, a := range field.Args {
			have[a.PrivateName] = true
		}
		args := map[string]any{}
		for k, v := range tw.gqlFixed {
			args[k] = v
		}
		for k, v := range tw.restFixed {
			if have[k] {
				args[k] = v
			}
		}
		ok := true
		for _, p := range tc.params {
			ok = ok && have[p[0]]
			args[p[0]] = typed(p[0], bareCursorValue(p[0], p[1]))
		}
		if ok {
			answers["GraphQL "+tw.graphql] = e.graphql(tw.graphql, args)
		}
	}
	for _, tool := range tw.mcp {
		args := map[string]any{}
		for k, v := range tw.mcpFixed {
			args[k] = v
		}
		if e.mcpArgs[tool] == nil {
			continue
		}
		for k, v := range tw.restFixed {
			if e.mcpArgs[tool][k] {
				args[k] = e.mcpValue(tool, k, v)
			}
		}
		ok := true
		for _, p := range tc.params {
			ok = ok && e.mcpArgs[tool][p[0]]
			args[p[0]] = e.mcpValue(tool, p[0], bareCursorValue(p[0], p[1]))
		}
		if ok {
			answers["MCP "+tool] = e.mcp(tool, args)
		}
	}
	return answers
}

// mcpValue is a case value as the tool declares the argument: a list for an
// array, a number for limit.
func (e *censusEnv) mcpValue(tool, name, value string) any {
	if slices.Contains(e.mcpArrays[tool], name) {
		return []string{value}
	}
	return typed(name, value)
}

// disagreement says how the surfaces differ on one case, or "" when they
// agree: the same class everywhere, and the same sentence on REST and GraphQL
// and on every MCP tool that does not share Render's name (ADR006 § MCP
// argument refusals: a tool that does answers Render's handler sentence).
func (e *censusEnv) disagreement(answers map[string]answer) string {
	rest := answers["REST"]
	var diffs []string
	for _, name := range slices.Sorted(maps.Keys(answers)) {
		got := answers[name]
		switch {
		case got.refused != rest.refused:
			diffs = append(diffs, fmt.Sprintf("%s answers %s where REST answers %s", name, got, rest))
		case !got.refused || strings.HasPrefix(name, "REST"):
		case strings.HasPrefix(name, "MCP "):
			tool := strings.TrimPrefix(name, "MCP ")
			if _, renders := e.pin.Tool(tool); !renders && stripToolCode(got.message) != rest.message {
				diffs = append(diffs, fmt.Sprintf("%s says %q where REST says %q", name, got.message, rest.message))
			}
		case got.message != rest.message:
			diffs = append(diffs, fmt.Sprintf("%s says %q where REST says %q", name, got.message, rest.message))
		}
	}
	return strings.Join(diffs, "; ")
}

// stripToolCode drops the leading code an MCP tool puts before a Core error:
// NOT_FOUND, or a sandbox error's snake_case invalid_cursor.
func stripToolCode(message string) string {
	if code, rest, ok := strings.Cut(message, ": "); ok && !strings.Contains(code, " ") &&
		(code == strings.ToUpper(code) || (code == strings.ToLower(code) && strings.Contains(code, "_"))) {
		return rest
	}
	return message
}

var unreached = regexp.MustCompile(`not configured|not found|NOT_FOUND|unavailable|UNAVAILABLE|required|requires|invalid path|invalid query parameter|not present|missing|not a static_site|BEX_CP_DB_URI|not available on this deployment|not answering|unknown resource type for logs`)

// reaches reports whether a surface's answer came from the list's filter
// handling rather than from a missing store, a missing resource or a missing
// required argument the census did not supply. A REST log read answers a
// name it cannot find with Render's `unknown resource type for logs` (w6/382).
func reaches(a answer) bool { return !a.refused || !unreached.MatchString(a.message) }

// renderHandlerRange is a refusal Render's own MCP handler makes where its REST
// API does not, so a tool that shares Render's name keeps it (ADR006). Render's
// `list_logs` tool refuses a limit above 100 with "invalid limit <n>: must be
// between 1 and 100" (render-oss/render-mcp-server), while REST admits 1000 for
// the pinned CLI's log viewer and GraphQL `logs` follows REST. Its
// `list_blueprints` refuses a zero with "limit must be an integer from 1 to
// 100" (pkg/blueprint/tools.go), which REST and GraphQL take (w6/m1164). Its
// `list_services` refuses a type it does not know with `invalid type "<v>": …`
// (pkg/service/tools.go), which REST's /services drops (w6/401).
var renderHandlerRange = map[string]string{
	"list-logs | limit 101":              "MCP list_logs",
	"list-blueprints | limit 0":          "MCP list_blueprints",
	"list-services | type unknown value": "MCP list_services",
}

// censusDrift is every disagreement the census found that is not fixed, keyed
// "<operation> | <case>", with the inbox note that owns it. A key whose
// disagreement is gone fails the test, so the list only shrinks.
var censusDrift = map[string]string{}

// censusSpecMisdeclared is the REST list paths whose populated response cannot
// pass the Render response check in this server, each for a reason of its own
// below. Only these paths are sent to the
// handler whose violations are recorded instead of failing; every other list
// stays under the full check. violations is every line a response may draw
// (row index as *), and TestCensusSpecExceptionsStayScoped fails when a
// violation falls outside it or the path conforms again.
//
// None is left: GET /v1/env-groups was the one, until Render's 2026-12-14
// document declared its items as the {envGroup, cursor} the live API answers
// (envgroups/rest.go; round 14, w2/m1156).
var censusSpecMisdeclared = map[string][]string{}

// censusUnwired is every twin the in-memory server cannot drive end to end,
// with what is missing and the note that owns wiring it. A twin the census
// does reach fails the test until it is removed.
var censusUnwired = map[string]string{}

// TestListFiltersMeanTheSameOnEverySurface is w2/m1012: each served Render
// list is sent the same invalid filters on REST, its GraphQL field and its MCP
// tools, and the surfaces must answer in one class and one sentence (a tool
// that shares Render's name answers Render's handler sentence instead,
// ADR006). A list the in-memory server cannot reach, and a difference not yet
// fixed, are recorded with an owner above and fail when they stop being true.
func TestListFiltersMeanTheSameOnEverySurface(t *testing.T) {
	env := newCensusEnv(t)
	seenDrift := map[string]bool{}
	reachedBy, askedOf := map[string]map[string]bool{}, map[string]map[string]bool{}
	for _, op := range slices.Sorted(maps.Keys(listTwins)) {
		tw := env.twin(op)
		cases := filterCases(t, op, restFilterParams(t, op))
		if len(cases) == 0 {
			t.Errorf("%s: the pinned operation declares no filter the census can send", op)
		}
		reachedBy[op], askedOf[op] = map[string]bool{}, map[string]bool{}
		for _, tc := range cases {
			answers := env.surfacesOf(tw, tc)
			for name, a := range answers {
				askedOf[op][name] = true
				if reaches(a) {
					reachedBy[op][name] = true
				} else {
					delete(answers, name)
				}
			}
			key := op + " | " + tc.name
			if surface := renderHandlerRange[key]; surface != "" {
				delete(answers, surface)
			}
			if _, ok := answers["REST"]; !ok {
				continue
			}
			if rest := answers["REST"]; tc.refused && !rest.refused && censusUnwired[op] == "" {
				t.Errorf("%s: REST accepts an input the contract refuses", key)
			}
			if d := env.disagreement(answers); d != "" {
				seenDrift[key] = true
				if _, owned := censusDrift[key]; !owned && censusUnwired[op] == "" {
					t.Errorf("%s: %s", key, d)
				}
			}
		}
	}
	for key, owner := range censusDrift {
		if !seenDrift[key] {
			t.Errorf("censusDrift[%q] (%s) no longer disagrees: remove it", key, owner)
		}
	}
	for op := range listTwins {
		// A surface is reached when at least one case got an answer from the
		// filter handling itself; one that took none of the cases is not asked.
		var missing []string
		for _, name := range slices.Sorted(maps.Keys(askedOf[op])) {
			if !reachedBy[op][name] {
				missing = append(missing, name)
			}
		}
		switch {
		case censusUnwired[op] != "" && len(missing) == 0:
			t.Errorf("censusUnwired[%q] is reached now: remove it", op)
		case censusUnwired[op] == "" && len(missing) > 0:
			t.Errorf("%s: %v never reached the filter handling; wire its fixture or record it in censusUnwired with an owner", op, missing)
		}
	}
}

// validCase is a filter every surface that declares it must answer with the
// same rows. values holds a list parameter's members: REST gets them comma
// joined and again repeated, GraphQL and MCP as a list.
type validCase struct {
	name   string
	params map[string][]string
	// want is how many rows the filter leaves, so a surface that ignores
	// it cannot agree with REST by returning everything.
	want int
}

// validCases are the filters the in-memory fixtures can answer: the lists
// that hold rows there. The other lists stay with their per-package tests
// until a case here covers them.
var validCases = map[string][]validCase{
	"list-services": {
		{"first page of two", map[string][]string{"limit": {"2"}}, 2},
		{"one row", map[string][]string{"limit": {"1"}}, 1},
		{"one name", map[string][]string{"name": {"api"}}, 1},
		{"a name no service has", map[string][]string{"name": {"missing"}}, 0},
		// Render takes a piece as sent and reads a blank one as a name no
		// service holds (w6/414).
		{"a padded name", map[string][]string{"name": {" api"}}, 0},
		{"a blank name", map[string][]string{"name": {""}}, 0},
		{"a name beside a blank one", map[string][]string{"name": {"api", ""}}, 1},
		{"a blank environment", map[string][]string{"environmentId": {""}}, 0},
		{"a window that excludes every row", map[string][]string{"createdBefore": {"2000-01-01T00:00:00Z"}}, 0},
		{"a region no service has", map[string][]string{"region": {"singapore"}}, 0},
	},
	"list-build-sources": {
		{"names comma or repeated", map[string][]string{"name": {"alpha", "beta"}}, 2},
		{"one name", map[string][]string{"name": {"gamma"}}, 1},
		{"a padded name", map[string][]string{"name": {" gamma"}}, 0},
		{"a blank name", map[string][]string{"name": {""}}, 3},
		{"a name and a page of one", map[string][]string{"name": {"alpha", "beta"}, "limit": {"1"}}, 1},
		{"a window open at the top", map[string][]string{"createdAfter": {"2000-01-01T00:00:00Z"}}, 3},
		{"a window that excludes every row", map[string][]string{"createdBefore": {"2000-01-01T00:00:00Z"}}, 0},
		{"a two sided window", map[string][]string{"createdAfter": {"2000-01-01T00:00:00Z"}, "createdBefore": {"2999-01-01T00:00:00Z"}}, 3},
	},
	"list-projects": {
		{"one name", map[string][]string{"name": {"alpha"}}, 1},
		{"a name no project has", map[string][]string{"name": {"missing"}}, 0},
		{"a padded name", map[string][]string{"name": {" alpha"}}, 0},
		{"a blank name", map[string][]string{"name": {""}}, 0},
		{"a name beside a blank one", map[string][]string{"name": {"alpha", ""}}, 1},
		{"a window open at the top", map[string][]string{"createdAfter": {"2000-01-01T00:00:00Z"}}, 1},
		{"a window that excludes every row", map[string][]string{"createdBefore": {"2000-01-01T00:00:00Z"}}, 0},
	},
	"list-environments": {
		{"one name", map[string][]string{"name": {"prod"}}, 1},
		{"a name no environment has", map[string][]string{"name": {"missing"}}, 0},
		// Render drops a blank piece here (w6/414).
		{"a padded name", map[string][]string{"name": {" prod"}}, 0},
		{"a blank name", map[string][]string{"name": {""}}, 1},
		{"a blank environment", map[string][]string{"environmentId": {""}}, 1},
		{"a window open at the top", map[string][]string{"createdAfter": {"2000-01-01T00:00:00Z"}}, 1},
		{"a window that excludes every row", map[string][]string{"updatedBefore": {"2000-01-01T00:00:00Z"}}, 0},
	},
	"list-webhook-events": {
		{"delivered only", map[string][]string{"status": {"delivered"}}, 1},
		{"failed only", map[string][]string{"status": {"failed"}}, 1},
		{"sent after the first", map[string][]string{"sentAfter": {"2026-07-02T00:00:00Z"}}, 1},
		{"sent before the second", map[string][]string{"sentBefore": {"2026-07-02T00:00:00Z"}}, 1},
		{"a two sided window", map[string][]string{"sentAfter": {"2026-06-01T00:00:00Z"}, "sentBefore": {"2026-08-01T00:00:00Z"}}, 2},
		{"a status and a window that exclude it", map[string][]string{"status": {"failed"}, "sentAfter": {"2026-07-02T00:00:00Z"}}, 0},
	},
	"list-sandbox-builds": {
		{"succeeded only", map[string][]string{"status": {"succeeded"}}, 1},
		{"failed only", map[string][]string{"status": {"failed"}}, 1},
		{"two statuses", map[string][]string{"status": {"succeeded", "failed"}}, 2},
	},
	"list-sandbox-snapshots": {
		{"available only", map[string][]string{"status": {"available"}}, 1},
		{"creating only", map[string][]string{"status": {"creating"}}, 1},
		{"a page of one", map[string][]string{"limit": {"1"}}, 1},
	},
	"list-sandbox-executions": {
		{"a page of one", map[string][]string{"limit": {"1"}}, 1},
	},
	"list-sandbox-groups": {
		{"a page of one", map[string][]string{"limit": {"1"}}, 1},
		{"everything", map[string][]string{"limit": {"100"}}, 2},
		{"the page after the first", map[string][]string{"cursor": {issuedMark + "sbg-first"}}, 1},
	},
	"list-webhooks": {
		{"a page of one", map[string][]string{"limit": {"1"}}, 1},
		{"everything", map[string][]string{"limit": {"100"}}, 2},
	},
	"list-blueprint-syncs": {
		{"a page of one", map[string][]string{"limit": {"1"}}, 1},
		{"everything", map[string][]string{"limit": {"100"}}, 2},
	},
	"list-disks": {
		{"one name", map[string][]string{"name": {"data"}}, 1},
		{"names comma or repeated", map[string][]string{"name": {"data", "cache"}}, 2},
		{"a name no disk has", map[string][]string{"name": {"missing"}}, 0},
		{"a padded name", map[string][]string{"name": {" data"}}, 0},
		{"a blank name", map[string][]string{"name": {""}}, 2},
		{"a page of one", map[string][]string{"limit": {"1"}}, 1},
		{"a window open at the top", map[string][]string{"createdAfter": {"2000-01-01T00:00:00Z"}}, 2},
		{"created after the first", map[string][]string{"createdAfter": {"2026-07-02T00:00:00Z"}}, 1},
		{"created before the second", map[string][]string{"createdBefore": {"2026-07-02T00:00:00Z"}}, 1},
		{"updated after the first", map[string][]string{"updatedAfter": {"2026-07-02T00:00:00Z"}}, 1},
		{"a window that excludes every row", map[string][]string{"createdBefore": {"2000-01-01T00:00:00Z"}}, 0},
	},
	"list-registry-credentials": {
		{"one name", map[string][]string{"name": {"hub"}}, 1},
		{"a name no credential has", map[string][]string{"name": {"missing"}}, 0},
		{"a padded name", map[string][]string{"name": {" hub"}}, 0},
		{"a blank name", map[string][]string{"name": {""}}, 2},
		{"a padded username", map[string][]string{"username": {"alice", " bob"}}, 1},
		{"one registry", map[string][]string{"type": {"GITHUB"}}, 1},
		{"a registry no credential uses", map[string][]string{"type": {"GITLAB"}}, 0},
		{"one username", map[string][]string{"username": {"alice"}}, 1},
		{"two usernames", map[string][]string{"username": {"alice", "bob"}}, 2},
		{"a username and a registry that exclude it", map[string][]string{"username": {"alice"}, "type": {"GITHUB"}}, 0},
		{"a page of one", map[string][]string{"limit": {"1"}}, 1},
		{"a window open at the top", map[string][]string{"createdAfter": {"2000-01-01T00:00:00Z"}}, 2},
		{"created after the first", map[string][]string{"createdAfter": {"2026-07-02T00:00:00Z"}}, 1},
		{"created before the second", map[string][]string{"createdBefore": {"2026-07-02T00:00:00Z"}}, 1},
		{"updated after the first", map[string][]string{"updatedAfter": {"2026-07-02T00:00:00Z"}}, 1},
		{"a window that excludes every row", map[string][]string{"createdBefore": {"2000-01-01T00:00:00Z"}}, 0},
	},
	"list-env-groups": {
		{"one name", map[string][]string{"name": {"shared"}}, 1},
		{"a name no group has", map[string][]string{"name": {"missing"}}, 0},
		{"a padded name", map[string][]string{"name": {" shared"}}, 0},
		{"a blank name", map[string][]string{"name": {""}}, 2},
		{"a blank environment", map[string][]string{"environmentId": {""}}, 2},
		{"the environment's group", map[string][]string{"environmentId": {"evm-1"}}, 1},
		{"a page of one", map[string][]string{"limit": {"1"}}, 1},
		{"a window open at the top", map[string][]string{"createdAfter": {"2000-01-01T00:00:00Z"}}, 2},
		{"created after the first", map[string][]string{"createdAfter": {"2026-07-02T00:00:00Z"}}, 1},
		{"created before the second", map[string][]string{"createdBefore": {"2026-07-02T00:00:00Z"}}, 1},
		{"updated after the first", map[string][]string{"updatedAfter": {"2026-07-02T00:00:00Z"}}, 1},
		{"a window that excludes every row", map[string][]string{"createdBefore": {"2000-01-01T00:00:00Z"}}, 0},
	},
	"list-key-value": {
		{"one name", map[string][]string{"name": {"cache"}}, 1},
		{"a name no store has", map[string][]string{"name": {"missing"}}, 0},
		// Render drops a blank piece here and takes the others as sent (w6/414).
		{"a padded name", map[string][]string{"name": {" cache"}}, 0},
		{"a blank name", map[string][]string{"name": {""}}, 2},
		{"a name beside a blank one", map[string][]string{"name": {"cache", ""}}, 1},
		{"a blank environment", map[string][]string{"environmentId": {""}}, 2},
		{"a page of one", map[string][]string{"limit": {"1"}}, 1},
		{"a window open at the top", map[string][]string{"createdAfter": {"2000-01-01T00:00:00Z"}}, 2},
		{"created after the first", map[string][]string{"createdAfter": {"2026-07-02T00:00:00Z"}}, 1},
		{"created before the second", map[string][]string{"createdBefore": {"2026-07-02T00:00:00Z"}}, 1},
		{"a window that excludes every row", map[string][]string{"createdBefore": {"2000-01-01T00:00:00Z"}}, 0},
	},
	"list-postgres": {
		{"one name", map[string][]string{"name": {"cache"}}, 1},
		{"a name no database has", map[string][]string{"name": {"missing"}}, 0},
		{"a padded name", map[string][]string{"name": {" cache"}}, 0},
		{"a blank name", map[string][]string{"name": {""}}, 2},
		{"a name beside a blank one", map[string][]string{"name": {"cache", ""}}, 1},
		{"a blank environment", map[string][]string{"environmentId": {""}}, 2},
		{"a page of one", map[string][]string{"limit": {"1"}}, 1},
		{"a window open at the top", map[string][]string{"createdAfter": {"2000-01-01T00:00:00Z"}}, 2},
		{"created after the first", map[string][]string{"createdAfter": {"2026-07-02T00:00:00Z"}}, 1},
		{"created before the second", map[string][]string{"createdBefore": {"2026-07-02T00:00:00Z"}}, 1},
		{"a window that excludes every row", map[string][]string{"createdBefore": {"2000-01-01T00:00:00Z"}}, 0},
	},
	"get-env-vars-for-service": {
		{"a page of one", map[string][]string{"limit": {"1"}}, 1},
		{"a page of two", map[string][]string{"limit": {"2"}}, 2},
		{"everything", map[string][]string{"limit": {"100"}}, 3},
	},
	"list-secret-files-for-service": {
		{"a page of one", map[string][]string{"limit": {"1"}}, 1},
		{"everything", map[string][]string{"limit": {"100"}}, 2},
	},
	"list-builds-in-build-source": {
		{"a page of one", map[string][]string{"limit": {"1"}}, 1},
		{"everything", map[string][]string{"limit": {"100"}}, 2},
	},
	"list-sandboxes": {
		{"running only", map[string][]string{"status": {"running"}}, 1},
		{"suspended only", map[string][]string{"status": {"suspended"}}, 1},
		{"two statuses", map[string][]string{"status": {"running", "suspended"}}, 2},
		{"a status no sandbox has", map[string][]string{"status": {"creating"}}, 0},
		{"a page of one", map[string][]string{"limit": {"1"}}, 1},
		{"everything", map[string][]string{"limit": {"100"}}, 2},
	},
	"list-owners": {
		{"one name", map[string][]string{"name": {"Alpha Team"}}, 1},
		{"a slug", map[string][]string{"name": {"gamma"}}, 1},
		{"a name no workspace has", map[string][]string{"name": {"missing"}}, 0},
		{"a page of one", map[string][]string{"limit": {"1"}}, 1},
		{"an email no workspace has", map[string][]string{"email": {"nobody@example.com"}}, 0},
	},
	"list-events": {
		{"a page of two", map[string][]string{"limit": {"2"}}, 2},
	},
}

// rowIDs is the id of each row of a list response in order: the first "id"
// under each element of the first array in the document.
func rowIDs(t *testing.T, doc any) []string {
	t.Helper()
	var rows []any
	switch v := doc.(type) {
	case []any:
		rows = v
	case map[string]any:
		for _, key := range slices.Sorted(maps.Keys(v)) {
			if list, ok := v[key].([]any); ok {
				rows = list
				break
			}
		}
	}
	// The row's identity is its first "id"; a row without one (an environment
	// variable, a secret file) is named by its "key" or "name".
	var first func(any, string) string
	first = func(node any, field string) string {
		switch v := node.(type) {
		case map[string]any:
			if id, ok := v[field].(string); ok {
				return id
			}
			for _, key := range slices.Sorted(maps.Keys(v)) {
				if id := first(v[key], field); id != "" {
					return id
				}
			}
		case []any:
			for _, item := range v {
				if id := first(item, field); id != "" {
					return id
				}
			}
		}
		return ""
	}
	ids := []string{}
	for _, row := range rows {
		id := first(row, "id")
		for _, field := range []string{"key", "name"} {
			if id == "" {
				id = first(row, field)
			}
		}
		ids = append(ids, id)
	}
	return ids
}

// rows sends one valid case to a surface and returns the ids it listed;
// refused is the refusal's text.
func (e *censusEnv) rowsOf(tw listTwin, vc validCase, surface string) (ids []string, refused string) {
	e.t.Helper()
	params := map[string][]string{}
	for k, vs := range vc.params {
		for _, v := range vs {
			for placeholder, id := range e.fixture {
				v = strings.ReplaceAll(v, placeholder, id)
			}
			if surface == "REST" || surface == "REST repeated" {
				v = restCursorValue(tw, k, v)
			} else {
				v = bareCursorValue(k, v)
			}
			params[k] = append(params[k], v)
		}
	}
	vc.params = params
	switch {
	case surface == "REST", surface == "REST repeated":
		q := url.Values{}
		for k, v := range tw.restFixed {
			q.Set(k, v)
		}
		for k, vs := range vc.params {
			if surface == "REST" {
				q.Set(k, strings.Join(vs, ","))
			} else {
				q[k] = vs
			}
		}
		// A comma that separates members travels as itself: REST keeps a
		// percent-encoded comma in a name literal.
		raw := strings.ReplaceAll(q.Encode(), "%2C", ",")
		rec := do(e.t, e.handlerFor(tw.rest), http.MethodGet, "/v1/"+tw.rest+"?"+raw, testToken, "")
		if rec.Code != http.StatusOK {
			return nil, rec.Body.String()
		}
		var doc any
		if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
			e.t.Fatal(err)
		}
		return rowIDs(e.t, doc), ""
	case strings.HasPrefix(surface, "GraphQL "):
		field := e.schema.QueryType().Fields()[tw.graphql]
		args := map[string]any{}
		for k, v := range tw.gqlFixed {
			args[k] = v
		}
		for _, a := range field.Args {
			if v, ok := tw.restFixed[a.PrivateName]; ok {
				args[a.PrivateName] = v
			}
			vs, ok := vc.params[a.PrivateName]
			if !ok {
				continue
			}
			args[a.PrivateName] = shaped(a.PrivateName, vs, strings.Contains(a.Type.String(), "["))
		}
		// A row is selected by its id; one without an id (an environment variable,
		// a secret file) by every field.
		var res *graphql.Result
		for _, selection := range []string{" { id }", gqlRowSelection(field.Type, 3)} {
			query := "{ " + tw.graphql + "(" + gqlArgs(args) + ")" + selection + " }"
			res = graphql.Do(graphql.Params{Schema: *e.schema, RequestString: query, Context: e.ctx})
			if len(res.Errors) == 0 || !strings.HasPrefix(res.Errors[0].Message, "Cannot query field") {
				break
			}
		}
		if len(res.Errors) > 0 {
			return nil, res.Errors[0].Message
		}
		b, _ := json.Marshal(res.Data)
		var doc any
		_ = json.Unmarshal(b, &doc)
		return rowIDs(e.t, doc), ""
	default:
		tool := strings.TrimPrefix(surface, "MCP ")
		args := map[string]any{}
		for k, v := range tw.mcpFixed {
			args[k] = v
		}
		for k, v := range tw.restFixed {
			if e.mcpArgs[tool][k] {
				args[k] = v
			}
		}
		for k, vs := range vc.params {
			if e.mcpArgs[tool][k] {
				args[k] = shaped(k, vs, slices.Contains(e.mcpArrays[tool], k))
			}
		}
		res, err := e.cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			return nil, err.Error()
		}
		if res.IsError {
			return nil, rendertest.MCPText(e.t, res)
		}
		var doc any
		if res.StructuredContent != nil {
			b, _ := json.Marshal(res.StructuredContent)
			_ = json.Unmarshal(b, &doc)
		} else {
			text := rendertest.MCPText(e.t, res)
			text, _, _ = strings.Cut(text, rendertest.MCPCursorMarker)
			if strings.HasPrefix(text, "No more ") {
				return []string{}, ""
			}
			if err := json.Unmarshal([]byte(text), &doc); err != nil {
				e.t.Fatalf("%s answered %q, not JSON", tool, text)
			}
		}
		return rowIDs(e.t, doc), ""
	}
}

// gqlRowSelection selects the scalar fields of a row's type and of the objects
// inside it, to depth levels, for a row that has no id of its own.
func gqlRowSelection(t graphql.Type, depth int) string {
	switch x := t.(type) {
	case *graphql.NonNull:
		return gqlRowSelection(x.OfType, depth)
	case *graphql.List:
		return gqlRowSelection(x.OfType, depth)
	case *graphql.Object:
		var fields []string
		for _, name := range slices.Sorted(maps.Keys(x.Fields())) {
			def := x.Fields()[name]
			if slices.ContainsFunc(def.Args, func(a *graphql.Argument) bool { return a.Type.String() != strings.TrimSuffix(a.Type.String(), "!") }) {
				continue
			}
			switch graphql.GetNullable(def.Type).(type) {
			case *graphql.Scalar, *graphql.Enum:
				fields = append(fields, name)
			case *graphql.Object, *graphql.List:
				if depth > 1 {
					if sub := gqlRowSelection(def.Type, depth-1); sub != "" {
						fields = append(fields, name+sub)
					}
				}
			}
		}
		if len(fields) > 0 {
			return " { " + strings.Join(fields, " ") + " }"
		}
	}
	return ""
}

// shaped is a case value as one surface takes it: a list for a list
// parameter, a number for limit, a string otherwise.
func shaped(name string, values []string, list bool) any {
	if list {
		return values
	}
	return typed(name, values[0])
}

func gqlArgs(args map[string]any) string {
	var parts []string
	for _, k := range slices.Sorted(maps.Keys(args)) {
		parts = append(parts, k+": "+gqlLiteral(args[k]))
	}
	return strings.Join(parts, ", ")
}

// TestListFiltersReturnTheSameRowsOnEverySurface is w2/m1012 t003: the valid
// filters of validCases leave the same ids in the same order on REST (comma
// and repeated), on the twin's GraphQL field and on its MCP tools, and leave
// the number of rows the case says, so a surface that ignores a filter fails
// even when every surface ignores it alike.
func TestListFiltersReturnTheSameRowsOnEverySurface(t *testing.T) {
	env := newCensusEnv(t)
	for _, op := range slices.Sorted(maps.Keys(validCases)) {
		tw := env.twin(op)
		env.t = t
		for _, vc := range append(validCases[op], env.zeroCase(op)...) {
			t.Run(op+" | "+vc.name, func(t *testing.T) {
				env.t = t
				surfaces := []string{"REST", "REST repeated"}
				if field := env.schema.QueryType().Fields()[tw.graphql]; field != nil {
					declared := true
					for k := range vc.params {
						declared = declared && slices.ContainsFunc(field.Args, func(a *graphql.Argument) bool { return a.PrivateName == k })
					}
					if declared {
						surfaces = append(surfaces, "GraphQL "+tw.graphql)
					}
				}
				for _, tool := range tw.mcp {
					declared := true
					for k := range vc.params {
						declared = declared && env.mcpArgs[tool][k]
					}
					if declared {
						surfaces = append(surfaces, "MCP "+tool)
					}
				}
				want, refused := env.rowsOf(tw, vc, "REST")
				if refused != "" {
					t.Fatalf("REST refused a valid filter: %s", refused)
				}
				if len(want) != vc.want {
					t.Fatalf("REST left %d rows %v, want %d", len(want), want, vc.want)
				}
				for _, surface := range surfaces[1:] {
					got, refused := env.rowsOf(tw, vc, surface)
					switch {
					case refused != "":
						t.Errorf("%s refused a valid filter: %s", surface, refused)
					case !slices.Equal(got, want):
						t.Errorf("%s listed %v, REST listed %v", surface, got, want)
					}
				}
			})
		}
	}
}

// zeroCase is a zero limit on a list that takes one, with the rows Render's
// answer leaves (renderZeroLimits): none on services and the audit logs, and
// every row of the fixture, which holds fewer than 100, on the others.
func (e *censusEnv) zeroCase(op string) []validCase {
	e.t.Helper()
	zero := renderZeroLimits[op]
	if !zero.taken() {
		return nil
	}
	want := 0
	if zero.rows != core.ZeroEmpty {
		all, refused := e.rowsOf(e.twin(op), validCase{params: map[string][]string{"limit": {"100"}}}, "REST")
		if refused != "" {
			e.t.Fatalf("%s: REST refused a page of 100: %s", op, refused)
		}
		want = len(all)
	}
	return []validCase{{"a zero", map[string][]string{"limit": {"0"}}, want}}
}

// TestCensusSpecExceptionsStayScoped holds censusSpecMisdeclared to what it
// says: each path it names still draws a violation from the pinned schema with
// rows in the list, and every violation line is one recorded, so the exception
// cannot shield an unrelated defect and goes when the spec is fixed.
func TestCensusSpecExceptionsStayScoped(t *testing.T) {
	row := regexp.MustCompile(`^/\d+/`)
	for path, allowed := range censusSpecMisdeclared {
		env := newCensusEnv(t)
		do(t, env.excused, http.MethodGet, "/v1/"+path, testToken, "")
		if len(env.excusedTB.errors) == 0 {
			t.Errorf("GET /v1/%s conforms to the pinned schema now: remove it from censusSpecMisdeclared", path)
		}
		for _, violation := range env.excusedTB.errors {
			for _, line := range strings.Split(violation, "\n")[2:] {
				if line = row.ReplaceAllString(strings.TrimSpace(line), "/*/"); !slices.Contains(allowed, line) {
					t.Errorf("GET /v1/%s: a violation outside the recorded exception: %s", path, line)
				}
			}
		}
	}
}

// censusNoForeignCursor is the lists with rows whose cursor names no row
// another workspace could own, each with why.
var censusNoForeignCursor = map[string]string{
	"list-events":                   "the cursor is an event key of one service's own history; no other workspace's row has a key in it",
	"get-env-vars-for-service":      "the cursor is a variable name inside one service's own map",
	"list-secret-files-for-service": "the cursor is a file name inside one service's own map",
}

// TestListCursorFromAnotherWorkspaceMeansTheSameOnEverySurface is w2/m1012's
// cross-workspace cursor: the id of a row another workspace owns is sent to
// each list that holds rows, on REST, GraphQL and MCP, and the surfaces answer
// in one class and one sentence. A surface that took the id as a place in this
// workspace's list would say that other workspace's row exists.
func TestListCursorFromAnotherWorkspaceMeansTheSameOnEverySurface(t *testing.T) {
	env := newCensusEnv(t)
	foreign := map[string]string{
		"list-services":               "srv-ffffffffffffffffffff",
		"list-build-sources":          "bds-ffffffffffffffffffff",
		"list-projects":               env.foreign["prj"],
		"list-sandbox-groups":         env.foreign["sbg"],
		"list-webhook-events":         env.foreign["whd"],
		"list-blueprint-syncs":        env.foreign["bsy"],
		"list-sandbox-snapshots":      env.foreign["snp"],
		"list-sandbox-executions":     env.foreign["exe"],
		"list-disks":                  env.foreign["dsk"],
		"list-registry-credentials":   env.foreign["rgc"],
		"list-env-groups":             env.foreign["evg"],
		"list-key-value":              env.foreign["kv"],
		"list-postgres":               env.foreign["pg"],
		"list-webhooks":               env.foreign["whk"],
		"list-owners":                 "tea-b",
		"list-environments":           env.foreign["evm"],
		"list-sandbox-builds":         env.foreign["sbb"],
		"list-builds-in-build-source": env.foreign["bld"],
		"list-sandboxes":              env.foreign["sbx"],
	}
	for op := range validCases {
		switch reason, exempt := censusNoForeignCursor[op]; {
		case exempt && foreign[op] != "":
			t.Errorf("%s has a foreign cursor now (%s): remove it from censusNoForeignCursor", op, reason)
		case !exempt && foreign[op] == "":
			t.Errorf("%s holds rows and has no foreign cursor: add one, or record why in censusNoForeignCursor", op)
		}
	}
	for _, op := range slices.Sorted(maps.Keys(foreign)) {
		t.Run(op, func(t *testing.T) {
			env.t = t
			answers := env.surfacesOf(env.twin(op), filterCase{"foreign cursor", [][2]string{{"cursor", issuedMark + foreign[op]}}, false})
			if len(answers) < 2 {
				t.Fatalf("only %v answered", slices.Sorted(maps.Keys(answers)))
			}
			if d := env.disagreement(answers); d != "" {
				t.Errorf("%s", d)
			}
			// A surface that accepts it lists the same rows as REST, and never the
			// other workspace's row.
			tw, vc := env.twin(op), validCase{name: "foreign cursor", params: map[string][]string{"cursor": {issuedMark + foreign[op]}}}
			want, refused := env.rowsOf(tw, vc, "REST")
			if answers["REST"].refused != (refused != "") {
				t.Fatalf("REST answered %s but rowsOf refused %q", answers["REST"], refused)
			}
			if slices.Contains(want, foreign[op]) {
				t.Errorf("REST listed the other workspace's row %s", foreign[op])
			}
			for name := range answers {
				if name == "REST" {
					continue
				}
				got, refused := env.rowsOf(tw, vc, name)
				if refused == "" && !slices.Equal(got, want) {
					t.Errorf("%s listed %v, REST listed %v", name, got, want)
				}
			}
		})
	}
}

// censusUndeclared holds the REST filters a surface does not declare, each
// with why (w2/115, w2/117). The census skips a surface that does not declare a
// parameter, so without this list such a gap passes in silence. An MCP tool
// declares what Render's pinned tool declares (openapi/render-mcp-tools.json),
// so a REST filter that tool lacks is REST's alone; a tool Render has no
// counterpart for is bex's own and keeps its small argument set.
var censusUndeclared = censusRecords(
	censusRecord{"list-projects", "MCP list_projects", "Render's list_projects declares cursor and workspaceId only",
		[]string{"createdAfter", "createdBefore", "name", "updatedAfter", "updatedBefore"}},
	censusRecord{"list-owners", "MCP list_workspaces", "Render's list_workspaces declares no argument",
		[]string{"email", "limit", "name"}},
	censusRecord{"list-key-value", "MCP list_key_value", "Render's list_key_value declares workspaceId only",
		[]string{"createdAfter", "createdBefore", "environmentId", "limit", "name", "region", "updatedAfter", "updatedBefore"}},
	censusRecord{"list-redis", "MCP list_key_value", "Render's list_key_value declares workspaceId only",
		[]string{"createdAfter", "createdBefore", "environmentId", "limit", "name", "region", "updatedAfter", "updatedBefore"}},
	censusRecord{"list-postgres", "MCP list_postgres_instances", "Render's list_postgres_instances declares workspaceId only",
		[]string{"createdAfter", "createdBefore", "environmentId", "includeReplicas", "limit", "name", "region", "suspended", "updatedAfter", "updatedBefore"}},
	censusRecord{"list-services", "MCP list_services", "Render's list_services declares includePreviews, mode, type and workspaceId only",
		[]string{"createdAfter", "createdBefore", "env", "environmentId", "limit", "name", "region", "suspended", "updatedAfter", "updatedBefore"}},
	censusRecord{"list-services", "GraphQL services", "bex has no preview services (.pm/DO_NOT_DO.md), so either value lists the same",
		[]string{"includePreviews"}},
	censusRecord{"list-build-sources", "GraphQL buildSources", "bex has no preview services (.pm/DO_NOT_DO.md), so either value lists the same",
		[]string{"includePreviews"}},
	censusRecord{"list-build-sources", "MCP list_build_sources", "Render's pinned MCP has no such tool, and bex has no preview services (.pm/DO_NOT_DO.md)",
		[]string{"includePreviews"}},
	censusRecord{"list-events", "MCP list_events", "Render's list_events filters by eventTypes, which bex's tool takes; REST's type is the same filter, singular",
		[]string{"type"}},
	censusRecord{"list-logs", "GraphQL logs", "Render Workflows task runs are a recorded non-goal (.pm/DO_NOT_DO.md); REST refuses task and taskRun by name",
		[]string{"task", "taskRun"}},
	censusRecord{"list-logs", "MCP list_logs", "Render Workflows task runs are a recorded non-goal (.pm/DO_NOT_DO.md); mcp_parity_ledger_test.go records it",
		[]string{"task", "taskRun"}},
	censusRecord{"list-logs-values", "GraphQL logLabelValues", "Render Workflows task runs are a recorded non-goal (.pm/DO_NOT_DO.md); REST refuses task and taskRun by name",
		[]string{"task", "taskRun"}},
	censusRecord{"list-logs-values", "MCP list_log_label_values", "Render's list_log_label_values declares neither task, taskRun nor limit; task runs are a recorded non-goal",
		[]string{"limit", "task", "taskRun"}},
	censusRecord{"list-disks", "MCP list_disks", "Render's pinned MCP has no such tool, so there is no contract to match",
		[]string{"createdAfter", "createdBefore", "diskId", "limit", "name", "updatedAfter", "updatedBefore"}},
	censusRecord{"list-env-groups", "MCP list_env_groups", "Render's pinned MCP has no such tool, so there is no contract to match",
		[]string{"createdAfter", "createdBefore", "environmentId", "name", "updatedAfter", "updatedBefore"}},
	censusRecord{"list-environments", "MCP list_environments", "Render's pinned MCP has no such tool, so there is no contract to match",
		[]string{"createdAfter", "createdBefore", "environmentId", "name", "updatedAfter", "updatedBefore"}},
	censusRecord{"list-registry-credentials", "MCP list_registry_credentials", "Render's pinned MCP has no such tool, so there is no contract to match",
		[]string{"createdAfter", "createdBefore", "limit", "name", "type", "updatedAfter", "updatedBefore", "username"}},
	censusRecord{"list-sandboxes", "MCP list_sandboxes", "Render's pinned MCP has no such tool, so there is no contract to match",
		[]string{"limit"}},
	censusRecord{"list-webhooks", "MCP list_webhook_endpoints", "Render's pinned MCP has no such tool, so there is no contract to match",
		[]string{"limit"}},
	censusRecord{"list-headers", "MCP list_static_headers", "Render's pinned MCP has no such tool, so there is no contract to match",
		[]string{"limit", "name", "path", "value"}},
	censusRecord{"list-routes", "MCP list_static_routes", "Render's pinned MCP has no such tool, so there is no contract to match",
		[]string{"destination", "limit", "source", "type"}},
)

// censusRecord is one surface's undeclared REST filters and why.
type censusRecord struct {
	op, surface, why string
	filters          []string
}

func censusRecords(records ...censusRecord) map[string]string {
	out := map[string]string{}
	for _, r := range records {
		for _, name := range r.filters {
			out[r.op+" | "+r.surface+" | "+name] = r.why
		}
	}
	return out
}

// censusUndeclaredUnaudited are the lists whose undeclared pairs nobody has
// judged yet: each is skipped until its pairs are declared or recorded above,
// and the entry removed. A list in neither place is judged now.
var censusUndeclaredUnaudited = map[string]string{}

func TestEveryRESTListFilterIsDeclaredOrRecordedOnEverySurface(t *testing.T) {
	env := newCensusEnv(t)
	seen := map[string]bool{}
	for _, op := range slices.Sorted(maps.Keys(listTwins)) {
		tw := env.twin(op)
		declared := restFilterParams(t, op)
		if censusUndeclaredUnaudited[op] != "" {
			continue
		}
		for _, name := range slices.Sorted(maps.Keys(declared)) {
			if name == "ownerId" || name == "cursor" {
				continue
			}
			var gaps []string
			if field := env.schema.QueryType().Fields()[tw.graphql]; field != nil &&
				!slices.ContainsFunc(field.Args, func(a *graphql.Argument) bool { return a.PrivateName == name }) {
				gaps = append(gaps, "GraphQL "+tw.graphql)
			}
			for _, tool := range tw.mcp {
				if env.mcpArgs[tool] != nil && !env.mcpArgs[tool][name] {
					gaps = append(gaps, "MCP "+tool)
				}
			}
			for _, g := range gaps {
				key := op + " | " + g + " | " + name
				seen[key] = true
				if censusUndeclared[key] == "" {
					t.Errorf("%s: REST declares %s and this surface does not; declare it or record it in censusUndeclared with why", key, name)
				}
			}
		}
	}
	for key := range censusUndeclared {
		if !seen[key] {
			t.Errorf("censusUndeclared[%q] is declared now: remove it", key)
		}
	}
}
