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

package deploys

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w2/m862: Render's Build a specific commit builds a chosen commit of a git
// Build Source once and deploys it to the linked services the dialog picks.
// w41/m2: Render's trigger-build-source-build commitId (its 2026-12-21
// OpenAPI) does the same on REST and MCP. It "Requires deploy.serviceScope to
// be none or custom", and "If commitId is not the current HEAD of the build
// source's branch, autodeploy is turned off for each service that receives a
// deploy from this build."

const (
	olderCommit = "5cbf2d39423f0a1b2c3d4e5f60718293a4b5c6d7"
	headCommit  = "ffffffffffffffffffffffffffffffffffffffff"
)

func carrierSpec(t *testing.T, svc *Service, id string) appv1alpha1.App {
	t.Helper()
	var a appv1alpha1.App
	if err := svc.Client.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: id}, &a); err != nil {
		t.Fatal(err)
	}
	return a
}

// refResolver resolves each ref it knows to its commit and records every ref
// asked, as GitHub answers a branch name, a short SHA or a full one.
type refResolver struct {
	mu      sync.Mutex
	commits map[string]store.CommitInfo
	refs    []string
}

func (r *refResolver) ResolveCommit(_ context.Context, _, _, ref string) (store.CommitInfo, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.refs = append(r.refs, ref)
	c, ok := r.commits[ref]
	if !ok {
		return store.CommitInfo{}, false, store.ErrCommitNotFound
	}
	return c, true, nil
}

// sourceHistory knows the fixture source's branch head (main) and an older
// commit behind it, by short and full SHA.
func sourceHistory() *refResolver {
	older := store.CommitInfo{Hash: olderCommit, Message: "fix: an older commit"}
	head := store.CommitInfo{Hash: headCommit, Message: "feat: the branch head"}
	return &refResolver{commits: map[string]store.CommitInfo{
		appv1alpha1.DefaultBranch: head,
		"5cbf2d3":                 older,
		olderCommit:               older,
		"fffffff":                 head,
		headCommit:                head,
	}}
}

var buildSurfaces = []string{"REST", "GraphQL", "MCP"}

// triggerBuildOn sends Render's trigger-build-source-build body (clearCache,
// commitId, deploy) for bdsID through surface, and answers the build it
// started, or the refusal's message.
func triggerBuildOn(t *testing.T, svc *Service, surface, bdsID string, body map[string]any) (TriggerBuildResult, string) {
	t.Helper()
	var raw []byte
	switch surface {
	case "REST":
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		payload, _ := json.Marshal(body)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/build-sources/"+bdsID+"/builds", bytes.NewReader(payload)))
		if rec.Code != http.StatusCreated {
			return TriggerBuildResult{}, rec.Body.String()
		}
		raw = rec.Body.Bytes()
	case "GraphQL":
		schema, err := graphql.NewSchema(graphql.SchemaConfig{
			Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
			Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
		})
		if err != nil {
			t.Fatal(err)
		}
		vars := map[string]any{"id": bdsID}
		for k, v := range body {
			vars[k] = v
		}
		res := graphql.Do(graphql.Params{
			Schema:  schema,
			Context: context.Background(),
			RequestString: `mutation($id: String!, $commitId: String, $deploy: BuildDeployScopeInput) {
				triggerBuild(buildSourceId: $id, commitId: $commitId, deploy: $deploy) {
					id buildRun { id commitId } deploys { serviceId deployId } skippedServices { serviceId reason } queuedServices { serviceId }
				}
			}`,
			VariableValues: vars,
		})
		if len(res.Errors) > 0 {
			return TriggerBuildResult{}, res.Errors[0].Message
		}
		raw, _ = json.Marshal(res.Data.(map[string]any)["triggerBuild"])
	case "MCP":
		srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
		svc.RegisterMCP(srv)
		c1, c2 := mcp.NewInMemoryTransports()
		if _, err := srv.Connect(context.Background(), c1, nil); err != nil {
			t.Fatal(err)
		}
		cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(context.Background(), c2, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer cs.Close()
		args := map[string]any{"buildSourceId": bdsID}
		for k, v := range body {
			args[k] = v
		}
		out, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "trigger_build_source_build", Arguments: args})
		if err != nil {
			t.Fatalf("MCP trigger_build_source_build: %v", err)
		}
		var text string
		for _, c := range out.Content {
			if tc, ok := c.(*mcp.TextContent); ok {
				text += tc.Text
			}
		}
		if out.IsError {
			return TriggerBuildResult{}, text
		}
		raw = []byte(text)
	default:
		t.Fatalf("unknown surface %q", surface)
	}
	var res TriggerBuildResult
	if err := json.Unmarshal(raw, &res); err != nil {
		t.Fatalf("%s trigger answer %s: %v", surface, raw, err)
	}
	return res, ""
}

func custom(ids ...string) map[string]any {
	return map[string]any{"serviceScope": BuildDeployScopeCustom, "serviceIds": ids}
}

func deployedServices(res TriggerBuildResult) []string {
	var out []string
	for _, d := range res.Deploys {
		out = append(out, d.ServiceID)
	}
	return out
}

func TestTriggerBuildBuildsTheChosenCommitForTheChosenServices(t *testing.T) {
	svc, ds, bdsID, autoID, manualID, _, _ := buildSourceScopeFixture(t)
	resolver := sourceHistory()
	svc.Commits = resolver
	autoBuildBefore := carrierSpec(t, svc, bdsID).Spec.AutoDeploy

	ids := []string{manualID}
	res, err := svc.TriggerBuild(context.Background(), bdsID, BuildRequest{
		CommitID: new(" 5cbf2d3 "),
		Deploy:   &BuildDeployScope{ServiceScope: BuildDeployScopeCustom, ServiceIDs: &ids},
	})
	if err != nil {
		t.Fatalf("TriggerBuild: %v", err)
	}
	if !slices.Contains(resolver.refs, "5cbf2d3") {
		t.Errorf("resolved refs = %q, want the trimmed commit the caller chose", resolver.refs)
	}
	carrier := carrierSpec(t, svc, bdsID)
	if carrier.Spec.BuildCommit != olderCommit {
		t.Errorf("carrier spec.buildCommit = %q, want the chosen commit's full SHA %s", carrier.Spec.BuildCommit, olderCommit)
	}
	if carrier.Spec.AutoDeploy != autoBuildBefore {
		t.Errorf("a commit build changed the source's auto-build to %v", carrier.Spec.AutoDeploy)
	}
	if res.BuildRun == nil || res.BuildRun.CommitID != olderCommit {
		t.Fatalf("build run = %+v, want commit %s", res.BuildRun, olderCommit)
	}
	if !strings.HasSuffix(res.BuildRun.CommitURL, "/commit/"+olderCommit) {
		t.Errorf("build commit URL = %q", res.BuildRun.CommitURL)
	}
	if len(res.Deploys) != 1 || res.Deploys[0].ServiceID != manualID {
		t.Fatalf("deploys = %+v, want only %s", res.Deploys, manualID)
	}
	planned, err := ds.GetDeploy(context.Background(), manualID, res.Deploys[0].DeployID)
	if err != nil || planned.Commit != olderCommit || planned.CommitMessage != "fix: an older commit" {
		t.Fatalf("planned deploy = %+v, %v; want it to carry %s", planned, err, olderCommit)
	}
	if n := len(ds.byApp[autoID]); n != 0 {
		t.Errorf("the service the dialog left out got %d deploys, want 0", n)
	}

	// The next build without a commit builds the branch head again.
	resolver.refs = nil
	if _, err := svc.TriggerBuild(context.Background(), bdsID, BuildRequest{Deploy: &BuildDeployScope{ServiceScope: BuildDeployScopeNone}}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(resolver.refs, []string{appv1alpha1.DefaultBranch}) {
		t.Errorf("a build without a commit resolved %q, want only the branch", resolver.refs)
	}
	if got := carrierSpec(t, svc, bdsID).Spec.BuildCommit; got != headCommit {
		t.Errorf("carrier spec.buildCommit = %q, want the head %s", got, headCommit)
	}
}

func TestTriggerBuildRefusesAnUnknownCommitBeforeAnyWrite(t *testing.T) {
	svc, ds, bdsID, _, manualID, _, _ := buildSourceScopeFixture(t)
	svc.Commits = &fakeResolver{err: store.ErrCommitNotFound}

	ids := []string{manualID}
	_, err := svc.TriggerBuild(context.Background(), bdsID, BuildRequest{
		CommitID: new("deadbee"),
		Deploy:   &BuildDeployScope{ServiceScope: BuildDeployScopeCustom, ServiceIDs: &ids},
	})
	var coded *core.CodedError
	if !errors.Is(err, core.ErrNotFound) || !errors.As(err, &coded) || coded.Code != commitNotFoundCode {
		t.Fatalf("TriggerBuild = %v, want a coded 404 %s", err, commitNotFoundCode)
	}
	if want := "commitId names no commit in the build source's repository"; err.Error() != want {
		t.Errorf("refusal = %q, want %q", err, want)
	}
	if n := len(ds.byApp[bdsID]) + len(ds.byApp[manualID]); n != 0 {
		t.Errorf("a refused commit build wrote %d deploy rows", n)
	}
	if got := carrierSpec(t, svc, bdsID).Spec.BuildCommit; got != "" {
		t.Errorf("a refused commit build wrote spec.buildCommit %q", got)
	}
}

func TestTriggerBuildRefusesACommitItCannotBuild(t *testing.T) {
	ds := newFakeStore()
	ds.mintIDs = true
	svc, _ := newService(ds, sampleBuildSource("bds-git", "https://github.com/acme/web"), sampleBuildSource("bds-img", ""))
	svc.Commits = &fakeResolver{commit: store.CommitInfo{Hash: olderCommit}, ok: true}
	ctx := context.Background()
	none := &BuildDeployScope{ServiceScope: BuildDeployScopeNone}

	_, err := svc.TriggerBuild(ctx, "bds-img", BuildRequest{CommitID: new("5cbf2d3"), Deploy: none})
	if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "image-backed") {
		t.Errorf("commit build of an image source = %v, want its image-backed refusal", err)
	}
	if _, err := svc.TriggerBuild(ctx, "bds-git", BuildRequest{CommitID: new("--upload-pack=touch /tmp/x"), Deploy: none}); !errors.Is(err, core.ErrBadRequest) || strings.Contains(err.Error(), "serviceScope") {
		t.Errorf("commit build of an option-shaped ref = %v, want its own ErrBadRequest", err)
	}
	if n := len(ds.byApp["bds-git"]) + len(ds.byApp["bds-img"]); n != 0 {
		t.Errorf("refused commit builds wrote %d deploy rows", n)
	}
}

// REST, GraphQL and MCP all take Render's commitId with a none or custom
// scope: the build and each deploy carry the commit's full SHA, and only the
// listed services deploy.
func TestTriggerBuildTakesACommitOnEverySurface(t *testing.T) {
	for _, surface := range buildSurfaces {
		t.Run(surface, func(t *testing.T) {
			svc, ds, bdsID, autoID, manualID, _, _ := buildSourceScopeFixture(t)
			svc.Commits = sourceHistory()

			res, msg := triggerBuildOn(t, svc, surface, bdsID, map[string]any{"commitId": "5cbf2d3", "deploy": custom(manualID)})
			if msg != "" {
				t.Fatalf("custom commit build refused: %s", msg)
			}
			if res.BuildRun == nil || res.BuildRun.CommitID != olderCommit {
				t.Fatalf("build run = %+v, want commit %s", res.BuildRun, olderCommit)
			}
			if got := deployedServices(res); !slices.Equal(got, []string{manualID}) {
				t.Fatalf("deploys = %v, want only %s", got, manualID)
			}
			planned, err := ds.GetDeploy(context.Background(), manualID, res.Deploys[0].DeployID)
			if err != nil || planned.Commit != olderCommit {
				t.Fatalf("planned deploy = %+v, %v; want commit %s", planned, err, olderCommit)
			}
			if n := len(ds.byApp[autoID]); n != 0 {
				t.Errorf("a service left out of custom got %d deploys", n)
			}

			res, msg = triggerBuildOn(t, svc, surface, bdsID, map[string]any{"commitId": olderCommit, "deploy": map[string]any{"serviceScope": BuildDeployScopeNone}})
			if msg != "" {
				t.Fatalf("none commit build refused: %s", msg)
			}
			if res.BuildRun == nil || res.BuildRun.CommitID != olderCommit || len(res.Deploys) != 0 {
				t.Fatalf("none build = %+v, %+v; want commit %s and no deploys", res.BuildRun, res.Deploys, olderCommit)
			}
			if got := carrierSpec(t, svc, bdsID).Spec.BuildCommit; got != olderCommit {
				t.Errorf("carrier spec.buildCommit = %q, want %s", got, olderCommit)
			}
		})
	}
}

// With the scope omitted (autodeploy_only) or autodeploy_only, every surface
// refuses a commitId with 400 before the build or any deploy is written.
func TestTriggerBuildRefusesACommitWithoutNoneOrCustomOnEverySurface(t *testing.T) {
	const want = "commitId requires deploy.serviceScope to be none or custom"
	for _, surface := range buildSurfaces {
		for name, body := range map[string]map[string]any{
			"omitted":         {"commitId": "5cbf2d3"},
			"autodeploy_only": {"commitId": "5cbf2d3", "deploy": map[string]any{"serviceScope": BuildDeployScopeAutoDeployOnly}},
		} {
			t.Run(surface+"/"+name, func(t *testing.T) {
				svc, ds, bdsID, autoID, _, _, _ := buildSourceScopeFixture(t)
				resolver := sourceHistory()
				svc.Commits = resolver
				sink := &deployHookAuditSink{}
				svc.Audit = sink

				_, msg := triggerBuildOn(t, svc, surface, bdsID, body)
				if !strings.Contains(msg, want) {
					t.Fatalf("refusal = %q, want it to contain %q", msg, want)
				}
				if n := len(ds.byApp[bdsID]) + len(ds.byApp[autoID]); n != 0 {
					t.Errorf("a refused commit build wrote %d deploy rows", n)
				}
				if got := carrierSpec(t, svc, bdsID).Spec.BuildCommit; got != "" {
					t.Errorf("a refused commit build wrote spec.buildCommit %q", got)
				}
				if len(resolver.refs) != 0 {
					t.Errorf("a refused commit build resolved %q", resolver.refs)
				}
				if evs := autoDeployEvents(sink); len(evs) != 0 {
					t.Errorf("a refused commit build recorded auto-deploy events %+v", evs)
				}
			})
		}
	}
}

func TestTriggerBuildRESTRefusesACommitScopeWith400(t *testing.T) {
	svc, _, bdsID, _, _, _, _ := buildSourceScopeFixture(t)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/build-sources/"+bdsID+"/builds", strings.NewReader(`{"commitId":"5cbf2d3"}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("REST commit build with the scope omitted = %d %s, want 400", rec.Code, rec.Body.String())
	}
}

// A build of a commit behind the branch head turns auto-deploy off on each
// service it deploys, with one auto_deploy_disabled {reason: manual_deploy}
// each, on every surface; a service already off records nothing, and a
// service in scope that receives no deploy (suspended) and the source's own
// auto-build are left alone.
func TestTriggerBuildOfACommitBehindTheHeadTurnsAutoDeployOff(t *testing.T) {
	for _, surface := range buildSurfaces {
		t.Run(surface, func(t *testing.T) {
			svc, _, bdsID, autoID, manualID, suspID, _ := buildSourceScopeFixture(t)
			svc.Commits = sourceHistory()
			sink := &deployHookAuditSink{}
			svc.Audit = sink
			autoBuildBefore := carrierSpec(t, svc, bdsID).Spec.AutoDeploy

			res, msg := triggerBuildOn(t, svc, surface, bdsID, map[string]any{"commitId": "5cbf2d3", "deploy": custom(autoID, manualID, suspID)})
			if msg != "" {
				t.Fatalf("commit build refused: %s", msg)
			}
			if got := deployedServices(res); !slices.Equal(got, []string{autoID, manualID}) {
				t.Fatalf("deploys = %v, want %s and %s", got, autoID, manualID)
			}
			auto := serviceApp(t, svc, autoID)
			if auto.Spec.AutoDeploy || core.AutoDeployDisabledReason(&auto) != core.AutoDeployReasonManualDeploy {
				t.Fatalf("receiving service: autoDeploy %v reason %q, want off with manual_deploy", auto.Spec.AutoDeploy, core.AutoDeployDisabledReason(&auto))
			}
			assertManualDeployDisable(t, sink, core.AutoDeployTriggerCommit)
			if target := autoDeployEvents(sink)[0].Target; target != "service:"+autoID {
				t.Errorf("auto-deploy event target = %q, want the receiving service", target)
			}
			if susp := serviceApp(t, svc, suspID); !susp.Spec.AutoDeploy {
				t.Error("a suspended service the build skipped had its auto-deploy turned off")
			}
			if got := carrierSpec(t, svc, bdsID).Spec.AutoDeploy; got != autoBuildBefore {
				t.Errorf("the source's auto-build changed to %v", got)
			}
		})
	}
}

// A build of the branch head, named by short SHA, full SHA or the branch,
// changes no service's auto-deploy, and neither does a commit build with
// scope none, which deploys nothing.
func TestTriggerBuildOfTheHeadOrForNoServiceLeavesAutoDeployAlone(t *testing.T) {
	for name, body := range map[string]func(autoID string) map[string]any{
		"head by short SHA": func(autoID string) map[string]any {
			return map[string]any{"commitId": "fffffff", "deploy": custom(autoID)}
		},
		"head by full SHA": func(autoID string) map[string]any {
			return map[string]any{"commitId": headCommit, "deploy": custom(autoID)}
		},
		"head by branch": func(autoID string) map[string]any {
			return map[string]any{"commitId": "main", "deploy": custom(autoID)}
		},
		"older with none": func(string) map[string]any {
			return map[string]any{"commitId": "5cbf2d3", "deploy": map[string]any{"serviceScope": BuildDeployScopeNone}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			svc, _, bdsID, autoID, _, _, _ := buildSourceScopeFixture(t)
			svc.Commits = sourceHistory()
			sink := &deployHookAuditSink{}
			svc.Audit = sink
			if _, msg := triggerBuildOn(t, svc, "REST", bdsID, body(autoID)); msg != "" {
				t.Fatalf("build refused: %s", msg)
			}
			if !serviceApp(t, svc, autoID).Spec.AutoDeploy {
				t.Fatal("auto-deploy turned off")
			}
			if evs := autoDeployEvents(sink); len(evs) != 0 {
				t.Fatalf("auto-deploy events = %+v, want none", evs)
			}
		})
	}
}

// A service whose deploy waits behind one in progress (queuedServices) still
// receives the build, so its auto-deploy is turned off too.
func TestTriggerBuildOfACommitBehindTheHeadTurnsAutoDeployOffOnAQueuedService(t *testing.T) {
	svc, ds, bdsID, autoID, _, _, _ := buildSourceScopeFixture(t)
	svc.Commits = sourceHistory()
	sink := &deployHookAuditSink{}
	svc.Audit = sink
	ds.mu.Lock()
	ds.byApp[autoID] = append(ds.byApp[autoID], store.Deploy{ID: "dep-ahead", AppID: autoID, Status: store.DeployBuildInProgress})
	ds.mu.Unlock()

	res, msg := triggerBuildOn(t, svc, "REST", bdsID, map[string]any{"commitId": "5cbf2d3", "deploy": custom(autoID)})
	if msg != "" {
		t.Fatalf("commit build refused: %s", msg)
	}
	if len(res.QueuedServices) != 1 || res.QueuedServices[0].ServiceID != autoID {
		t.Fatalf("queuedServices = %+v, want [%s]", res.QueuedServices, autoID)
	}
	if serviceApp(t, svc, autoID).Spec.AutoDeploy {
		t.Fatal("a queued service of a commit build kept auto-deploy on")
	}
	assertManualDeployDisable(t, sink, core.AutoDeployTriggerCommit)
}

// A switch-off that cannot be written fails the trigger, and the build and
// the deploys it planned are canceled, so nothing deploys over a service
// whose auto-deploy is still on.
func TestTriggerBuildCancelsTheBuildWhenAutoDeployCannotBeTurnedOff(t *testing.T) {
	svc, ds, bdsID, autoID, _, _, _ := buildSourceScopeFixture(t)
	svc.Commits = sourceHistory()
	errPatch := errors.New("test: patch refused")
	svc.Client = interceptor.NewClient(svc.Client.(client.WithWatch), interceptor.Funcs{
		Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
			if a, ok := obj.(*appv1alpha1.App); ok && a.Spec.BuildSource != nil {
				return errPatch
			}
			return c.Patch(ctx, obj, patch, opts...)
		},
	})

	if _, msg := triggerBuildOn(t, svc, "REST", bdsID, map[string]any{"commitId": "5cbf2d3", "deploy": custom(autoID)}); msg == "" {
		t.Fatal("the trigger succeeded though auto-deploy could not be turned off")
	}
	if open := openAwaitingRows(ds); len(open) != 0 {
		t.Fatalf("awaiting deploys still open: %+v", open)
	}
	for _, d := range ds.byApp[bdsID] {
		if store.IsOpenDeployStatus(d.Status) {
			t.Fatalf("carrier build %s still %s", d.ID, d.Status)
		}
	}
}

func TestBuildsBranchHead(t *testing.T) {
	carrier := sampleBuildSource("bds-git", "https://github.com/acme/web")
	for _, tc := range []struct {
		name           string
		resolver       CommitResolver
		ref, commit    string
		wantBranchHead bool
	}{
		{"resolved head", sourceHistory(), "fffffff", headCommit, true},
		{"resolved older", sourceHistory(), "5cbf2d3", olderCommit, false},
		{"waiting build resolves its ref", sourceHistory(), "fffffff", "", true},
		{"waiting build of an older ref", sourceHistory(), "5cbf2d3", "", false},
		{"no resolver, the branch", nil, "main", "", true},
		{"no resolver, a SHA", nil, "fffffff", "", false},
		{"head unknown, the branch", &fakeResolver{}, "main", olderCommit, true},
		{"head unknown, a SHA", &fakeResolver{}, "5cbf2d3", olderCommit, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newService(newFakeStore(), carrier)
			svc.Commits = tc.resolver
			if got := svc.buildsBranchHead(context.Background(), carrier, tc.ref, tc.commit); got != tc.wantBranchHead {
				t.Fatalf("buildsBranchHead(%q, %q) = %v, want %v", tc.ref, tc.commit, got, tc.wantBranchHead)
			}
		})
	}
}

// serviceApp reads a linked service of the scope fixture by its srv- id.
func serviceApp(t *testing.T, svc *Service, serviceID string) appv1alpha1.App {
	t.Helper()
	var list appv1alpha1.AppList
	if err := svc.Client.List(context.Background(), &list, client.MatchingLabels{core.LabelAppID: serviceID}); err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 1 {
		t.Fatalf("service %s: %d Apps", serviceID, len(list.Items))
	}
	return list.Items[0]
}
