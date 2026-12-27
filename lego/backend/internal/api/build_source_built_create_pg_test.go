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
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// buildSourcePG is a workspace on real PostgreSQL behind the composed REST,
// GraphQL and MCP surfaces, with the operator's part played by serve.
type buildSourcePG struct {
	ctx     context.Context
	owner   string
	st      *store.PGStore
	cl      client.Client
	srv     *Server
	h       http.Handler
	session *mcp.ClientSession
	rec     *store.Reconciler
	// writes records the client's writes while it is armed
	// (blueprint_sync_agreement_pg_test.go).
	writes *syncRecorder
}

func newBuildSourcePG(t *testing.T, with ...func(*Deps)) *buildSourcePG {
	t.Helper()
	ctx, pool, st := ownerGuardPG(t)
	owner, err := st.CreateWorkspace(ctx, "bds-"+ids.New(ids.Workspace), store.PlanHobby, "client-1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM audit_events WHERE workspace_id = $1`, owner.ID)
		_ = st.DeleteTenant(context.Background(), owner.ID)
	})
	writes := &syncRecorder{}
	cl := interceptor.NewClient(generationFakeClient().(client.WithWatch), writes.funcs())
	base := serverBase(t, st)
	base.Client, base.Workspace = cl, coretest.Workspaces{owner.ID}
	base.Authz = &fakeMembershipChecker{memberOf: map[string]string{owner.ID: "user:client-1"}}
	own := ownRows{PGStore: st, owner: owner.ID}
	deps := Deps{WorkspaceStore: own, Store: st, DeployStore: own, EventFacts: st, EventStore: st}
	for _, add := range with {
		add(&deps)
	}
	srv := NewServer(base, deps)
	srv.HydraAdminURL = fakeHydraURL(t)
	return &buildSourcePG{ctx: ctx, owner: owner.ID, st: st, cl: cl, srv: srv, h: buildHandler(t, srv), session: mcpSessionAs(t, srv, "client-1"), writes: writes,
		rec: &store.Reconciler{Client: cl, BuildFanout: srv.Deploys, DeployGateTimeout: time.Hour, BuildGateTimeout: time.Hour, PreDeployGateTimeout: time.Hour}}
}

func (f *buildSourcePG) app(t *testing.T, id string) *appv1alpha1.App {
	t.Helper()
	var list appv1alpha1.AppList
	if err := f.cl.List(f.ctx, &list, client.MatchingLabels{core.LabelAppID: id}); err != nil || len(list.Items) != 1 {
		t.Fatalf("CRs of %s = %d, %v; want 1", id, len(list.Items), err)
	}
	return &list.Items[0]
}

// adopt is the operator taking id's requested release live on image.
func (f *buildSourcePG) adopt(t *testing.T, id, image string) {
	t.Helper()
	a := f.app(t, id)
	a.Status.Image, a.Status.Phase = image, appv1alpha1.PhaseRunning
	a.Status.ActiveRevision = fmt.Sprintf("rev-%d", a.Generation)
	a.Status.ReleaseGeneration, a.Status.ObservedGeneration = a.Generation, a.Generation
	meta.SetStatusCondition(&a.Status.Conditions, metav1.Condition{
		Type: appv1alpha1.ConditionReady, Status: metav1.ConditionTrue, Reason: "Ready", ObservedGeneration: a.Generation,
	})
	if err := f.cl.Update(f.ctx, a); err != nil {
		t.Fatal(err)
	}
	leaveReleaseRecord(t, f.cl, a, a.Generation)
}

// leaveReleaseRecord is the operator recording what a's release at generation
// runs: its commands, health check path and copies of its variables and files,
// which a rollback to it restores. It keeps a record that exists.
func leaveReleaseRecord(t *testing.T, cl client.Client, a *appv1alpha1.App, generation int64) {
	t.Helper()
	ctx := context.Background()
	create := func(name, of string, data map[string][]byte) {
		t.Helper()
		s := &corev1.Secret{Data: data, ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: a.Namespace, Labels: map[string]string{
			appv1alpha1.ReleaseSnapshotOfLabel: of, appv1alpha1.ReleaseSnapshotGenerationLabel: fmt.Sprint(generation)}}}
		if err := cl.Create(ctx, s); err != nil && !apierrors.IsAlreadyExists(err) {
			t.Fatal(err)
		}
	}
	for _, source := range append([]string{a.Spec.EnvFromSecret}, a.Spec.FilesFromSecrets...) {
		if source == "" {
			continue
		}
		saved := &corev1.Secret{}
		if err := cl.Get(ctx, client.ObjectKey{Namespace: a.Namespace, Name: source}, saved); err != nil {
			t.Fatal(err)
		}
		create(appv1alpha1.AppReleaseSnapshotName(a.Name, source, generation), source, saved.Data)
	}
	spec, err := json.Marshal(appv1alpha1.ReleaseRecordSpec{Version: 1, StartCommand: a.Spec.StartCommand, Command: &a.Spec.Command, HealthCheckPath: &a.Spec.HealthCheckPath,
		Env: a.Spec.Env, EnvFromSecret: a.Spec.EnvFromSecret, FilesFromSecrets: a.Spec.FilesFromSecrets, Runtime: a.Spec.RuntimeSettings(), Registry: a.Spec.RegistryBinding(),
		SettingsFingerprint: appv1alpha1.ReleaseSettingsFingerprint(a.Spec)})
	if err != nil {
		t.Fatal(err)
	}
	create(appv1alpha1.ReleaseRecordName(a.Name, generation), appv1alpha1.ReleaseRecordOf(a.Name), map[string][]byte{appv1alpha1.ReleaseRecordSpecKey: spec})
}

// serve is adopt and the control plane closing the release's row.
func (f *buildSourcePG) serve(t *testing.T, id, image string) {
	t.Helper()
	f.adopt(t, id, image)
	f.project(t, "")
}

// project runs one projector pass over service, or over the whole workspace
// for "".
func (f *buildSourcePG) project(t *testing.T, service string) {
	t.Helper()
	f.rec.Store = ownRows{f.st, f.owner, service}
	if err := f.rec.ReconcileOnce(f.ctx); err != nil {
		t.Fatal(err)
	}
}

func (f *buildSourcePG) rest(t *testing.T, method, path, body string, status int, out any) {
	t.Helper()
	got := do(t, f.h, method, path, testToken, body)
	if got.Code != status {
		t.Fatalf("%s %s = %d %s", method, path, got.Code, got.Body.String())
	}
	if err := json.Unmarshal(got.Body.Bytes(), out); err != nil {
		t.Fatal(err)
	}
}

// shippedDeploy is what a deploy says of what it shipped.
type shippedDeploy struct{ BuildID, Commit, Image string }

// shippedDeploys is what each of service's deploys says it shipped, by the
// surface that says it and the deploy's id.
func (f *buildSourcePG) shippedDeploys(t *testing.T, service string) map[string]map[string]shippedDeploy {
	t.Helper()
	type wire struct {
		ID      string `json:"id"`
		BuildID string `json:"buildId"`
		Commit  struct {
			ID string `json:"id"`
		} `json:"commit"`
		Image struct {
			Ref string `json:"ref"`
		} `json:"image"`
	}
	out := map[string]map[string]shippedDeploy{"REST": {}, "MCP": {}, "GraphQL": {}, "events": {}}
	var page []struct {
		Deploy wire `json:"deploy"`
	}
	f.rest(t, http.MethodGet, "/v1/services/"+service+"/deploys?limit=100", "", http.StatusOK, &page)
	for _, d := range page {
		out["REST"][d.Deploy.ID] = shippedDeploy{d.Deploy.BuildID, d.Deploy.Commit.ID, d.Deploy.Image.Ref}
	}
	listed, err := f.session.CallTool(f.ctx, &mcp.CallToolParams{Name: "list_deploys", Arguments: map[string]any{"serviceId": service, "limit": 100}})
	if err != nil || listed.IsError {
		t.Fatalf("list_deploys = %+v, %v", listed, err)
	}
	rows, _, _ := strings.Cut(mcpText(listed), "\n") // the cursor follows
	var deploys []wire
	if err := json.Unmarshal([]byte(rows), &deploys); err != nil {
		t.Fatal(err)
	}
	for _, d := range deploys {
		out["MCP"][d.ID] = shippedDeploy{d.BuildID, d.Commit.ID, d.Image.Ref}
	}
	for _, d := range gql(t, f.h, fmt.Sprintf(`{ deploys(serviceId:%q) { id buildId commitId image } }`, service))["deploys"].([]any) {
		d := d.(map[string]any)
		text := func(k string) string { v, _ := d[k].(string); return v }
		out["GraphQL"][text("id")] = shippedDeploy{text("buildId"), text("commitId"), text("image")}
	}
	var events []struct {
		Event struct {
			Type    string `json:"type"`
			Details struct {
				DeployID string `json:"deployId"`
				BuildID  string `json:"buildId"`
				CommitID string `json:"commitId"`
				Image    string `json:"image"`
			} `json:"details"`
		} `json:"event"`
	}
	f.rest(t, http.MethodGet, "/v1/services/"+service+"/events?limit=100", "", http.StatusOK, &events)
	for _, e := range events {
		if d := e.Event.Details; e.Event.Type == "deploy_started" || e.Event.Type == "deploy_ended" {
			got := shippedDeploy{d.BuildID, d.CommitID, d.Image}
			if other, seen := out["events"][d.DeployID]; seen && other != got {
				t.Errorf("deploy_started and deploy_ended of %s say %+v and %+v", d.DeployID, other, got)
			}
			out["events"][d.DeployID] = got
		}
	}
	return out
}

// w34-routine/639: a service created on a build source that has built names
// the build it ships, and a Git build's commit, on its first deploy, whichever
// surface creates it. So do a Restart of that deploy and a rollback to it, and
// the build lists all three. None of them shows a Git build's place in bex's
// own registry as the image the customer deployed.
func TestPGCreateServiceOnABuiltSourceNamesItsBuild(t *testing.T) {
	f := newBuildSourcePG(t)
	const commit = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	f.srv.Apps.Commits = fixedCommitResolver{commit: store.CommitInfo{Hash: commit, Message: "ship"}}
	digest := "@sha256:" + strings.Repeat("1", 64)
	platformImage := func(name string) string { return "zot.bex-registry.svc:5000/" + f.owner + "/" + name + digest }

	type createdService struct {
		Service struct {
			ID string `json:"id"`
		} `json:"service"`
	}
	surfaces := map[string]func(t *testing.T, name, source, sourceName string) string{
		"rest": func(t *testing.T, name, source, _ string) string {
			var out createdService
			f.rest(t, http.MethodPost, "/v1/services", fmt.Sprintf(`{"ownerId":%q,"name":%q,"type":"web_service","serviceDetails":{"plan":"free","buildSourceId":%q}}`,
				f.owner, name, source), http.StatusCreated, &out)
			return out.Service.ID
		},
		"graphql": func(t *testing.T, name, source, _ string) string {
			return gql(t, f.h, fmt.Sprintf(`mutation { createService(ownerId:%q, name:%q, type:"web_service", plan:"free", buildSourceId:%q) { id } }`,
				f.owner, name, source))["createService"].(map[string]any)["id"].(string)
		},
		"mcp": func(t *testing.T, name, source, _ string) string {
			return callTool[createdService](t, f.session, "create_web_service", map[string]any{"name": name, "plan": "free", "buildSourceId": source}).Service.ID
		},
		"blueprint": func(t *testing.T, name, _, sourceName string) string {
			body, _ := json.Marshal(map[string]string{"ownerId": f.owner,
				"bexYaml": fmt.Sprintf("services:\n- type: web\n  name: %s\n  plan: free\n  buildSource: %s\n", name, sourceName)})
			var applied any
			f.rest(t, http.MethodPost, "/v1/blueprints/deploy", string(body), http.StatusOK, &applied)
			var page []createdService
			f.rest(t, http.MethodGet, "/v1/services?name="+name, "", http.StatusOK, &page)
			if len(page) != 1 {
				t.Fatalf("services named %s = %+v, want the Blueprint's", name, page)
			}
			return page[0].Service.ID
		},
	}

	for _, source := range []struct {
		name, body, commit string
		// built is the image the source's build made, by the source's id, and
		// ran the one a linked service runs of it, by the service's name: its
		// own copy of a Git build.
		built, ran func(name string) string
	}{
		{
			name: "git", commit: commit,
			body:  `"git":{"repoUrl":"https://github.com/acme/mono","branch":"main","runtime":"docker"}`,
			built: platformImage, ran: platformImage,
		},
		{
			name:  "image",
			body:  fmt.Sprintf(`"image":{"ownerId":%q,"imageUrl":"docker.io/acme/web:v1"}`, f.owner),
			built: func(string) string { return "docker.io/acme/web:v1" },
			ran:   func(string) string { return "docker.io/acme/web" + digest },
		},
	} {
		sourceName := "src-" + source.name
		var created struct {
			ID string `json:"id"`
		}
		f.rest(t, http.MethodPost, "/v1/build-sources", fmt.Sprintf(`{"ownerId":%q,"name":%q,%s}`, f.owner, sourceName, source.body), http.StatusCreated, &created)
		f.serve(t, created.ID, source.built(created.ID))
		builds, err := f.st.ListDeploys(f.ctx, created.ID, store.DeployFilter{})
		if err != nil || len(builds) != 1 || builds[0].Status != store.DeployLive {
			t.Fatalf("builds of the %s source = %+v, %v; want one, live", source.name, builds, err)
		}
		buildID := store.DeployBuildID(builds[0].ID)

		for surface, create := range surfaces {
			t.Run(source.name+"/"+surface, func(t *testing.T) {
				name := "web-" + source.name + "-" + surface
				service := create(t, name, created.ID, sourceName)
				deploys := map[string]string{}
				step := func(what string) {
					t.Helper()
					f.serve(t, service, source.ran(name))
					rows, err := f.st.ListDeploys(f.ctx, service, store.DeployFilter{})
					if err != nil || len(rows) != len(deploys)+1 || rows[0].Status != store.DeployLive {
						t.Fatalf("deploys after the %s = %+v, %v; want one more, live", what, rows, err)
					}
					deploys[what] = rows[0].ID
				}
				step("create")
				if got := do(t, f.h, http.MethodPost, "/v1/services/"+service+"/restart", testToken, ""); got.Code != http.StatusOK {
					t.Fatalf("restart = %d %s", got.Code, got.Body.String())
				}
				step("restart")
				var rollback any
				f.rest(t, http.MethodPost, "/v1/services/"+service+"/rollback", fmt.Sprintf(`{"deployId":%q}`, deploys["create"]), http.StatusCreated, &rollback)
				step("rollback")

				shipped := f.shippedDeploys(t, service)
				for what, id := range deploys {
					for on, byID := range shipped {
						got := byID[id]
						if got.BuildID != buildID || got.Commit != source.commit || (source.name == "git" && got.Image != "") {
							t.Errorf("the %s's deploy on %s ships %+v, want build %s at commit %q", what, on, got, buildID, source.commit)
						}
					}
				}
				listed := map[any]bool{}
				build := gql(t, f.h, fmt.Sprintf(`{ build(buildSourceId:%q, id:%q) { deploys { deployId } } }`, created.ID, buildID))["build"].(map[string]any)
				for _, d := range build["deploys"].([]any) {
					listed[d.(map[string]any)["deployId"]] = true
				}
				for what, id := range deploys {
					if !listed[id] {
						t.Errorf("the build does not list the %s's deploy", what)
					}
				}
			})
		}
	}
}

// w34-routine/639: a service created while its source's build serves but is
// not recorded live yet names that build too, as a deploy triggered then does.
func TestPGCreateServiceNamesABuildNotYetRecordedLive(t *testing.T) {
	f := newBuildSourcePG(t)
	f.srv.Apps.Commits = fixedCommitResolver{commit: store.CommitInfo{Hash: "abc1234", Message: "ship"}}
	var source, created struct {
		ID      string `json:"id"`
		Service struct {
			ID string `json:"id"`
		} `json:"service"`
	}
	f.rest(t, http.MethodPost, "/v1/build-sources", fmt.Sprintf(
		`{"ownerId":%q,"name":"src","git":{"repoUrl":"https://github.com/acme/mono","branch":"main","runtime":"docker"}}`, f.owner), http.StatusCreated, &source)
	f.adopt(t, source.ID, "zot.bex-registry.svc:5000/src@sha256:"+strings.Repeat("1", 64))
	f.rest(t, http.MethodPost, "/v1/services", fmt.Sprintf(
		`{"ownerId":%q,"name":"web","type":"web_service","serviceDetails":{"plan":"free","buildSourceId":%q}}`, f.owner, source.ID), http.StatusCreated, &created)
	builds, err := f.st.ListDeploys(f.ctx, source.ID, store.DeployFilter{})
	if err != nil || len(builds) != 1 || builds[0].Status == store.DeployLive {
		t.Fatalf("builds = %+v, %v; want one, not recorded live", builds, err)
	}
	first, err := f.st.ListDeploys(f.ctx, created.Service.ID, store.DeployFilter{})
	if err != nil || len(first) != 1 || first[0].AwaitingBuild || first[0].BuildID != store.DeployBuildID(builds[0].ID) || first[0].Commit != "abc1234" {
		t.Fatalf("the service's deploys = %+v, %v; want one of build %s at abc1234", first, err, builds[0].ID)
	}
}
