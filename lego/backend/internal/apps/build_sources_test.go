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
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// buildSourceStore keeps the rows a build source create writes, under the
// bds- id the create minted, and reports their links and count.
type buildSourceStore struct {
	*recordingStore
	rows     map[string]store.App
	links    map[string][]store.App
	linked   []string
	carriers int
	// failLinkCall fails the nth SetAppBuildSource call (1-based; 0 never),
	// as a transient store error would.
	failLinkCall       int
	linkCalls          int
	projectReads       int
	latestDeploys      map[string]store.Deploy
	latestDeploysCalls int
}

func newBuildSourceStore() *buildSourceStore {
	return &buildSourceStore{
		recordingStore: &recordingStore{},
		rows:           map[string]store.App{},
		links:          map[string][]store.App{},
		latestDeploys:  map[string]store.Deploy{},
	}
}

func (b *buildSourceStore) LatestDeploysByApp(_ context.Context, appIDs []string) (map[string]store.Deploy, error) {
	b.latestDeploysCalls++
	out := make(map[string]store.Deploy, len(appIDs))
	for _, id := range appIDs {
		if d, ok := b.latestDeploys[id]; ok {
			out[id] = d
		}
	}
	return out, nil
}

// CreateApp follows PGStore: a carrier keeps its minted id, any other row
// gets a fresh one.
func (b *buildSourceStore) CreateApp(ctx context.Context, a store.App) (store.App, error) {
	id := a.ID
	if a.Type == store.TypeBuildSource {
		// PGStore refuses a taken build source name under its lock.
		for _, row := range b.rows {
			if row.Type == store.TypeBuildSource && row.TenantID == a.TenantID && row.DisplayName == a.DisplayName {
				return store.App{}, store.ErrBuildSourceNameTaken
			}
		}
	}
	row, err := b.recordingStore.CreateApp(ctx, a)
	if err != nil {
		return row, err
	}
	if a.Type == store.TypeBuildSource {
		row.ID = id
	}
	b.rows[row.ID] = row
	return row, nil
}

func (b *buildSourceStore) GetApp(_ context.Context, id string) (store.App, error) {
	if row, ok := b.rows[id]; ok {
		return row, nil
	}
	return store.App{}, store.ErrNotFound
}

func (b *buildSourceStore) SetAppDisplayName(_ context.Context, id, name string) error {
	row := b.rows[id]
	row.DisplayName = name
	b.rows[id] = row
	return nil
}

func (b *buildSourceStore) ListBuildSourceLinks(_ context.Context, id string) ([]store.App, error) {
	return b.links[id], nil
}

func (b *buildSourceStore) CountBuildSourcesForTenant(context.Context, string) (int, error) {
	return b.carriers, nil
}

func (b *buildSourceStore) GetTenant(_ context.Context, id string) (store.Tenant, error) {
	return store.Tenant{ID: id, Plan: store.PlanHobby}, nil
}

func newBuildSourceService(t *testing.T, apps ...*appv1alpha1.App) (*Service, *buildSourceStore, context.Context) {
	t.Helper()
	st := newBuildSourceStore()
	svc, _ := newService(st, apps...)
	svc.Base.Workspace = fakeWorkspace{"user-a": "tea-a"}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"})
	return svc, st, ctx
}

func strPtr(s string) *string { return &s }

var monorepoSource = CreateBuildSourceRequest{OwnerID: "tea-a", Name: "Mono", Git: &BuildSourceGit{
	RepoURL: "https://github.com/acme/mono", Branch: "main", Runtime: "node", BuildCommand: "npm ci && npm run build",
}}

// w2/m254 t003: Render's create, get, list, patch and delete on a carrier
// that is never a service.
func TestBuildSourceLifecycle(t *testing.T) {
	svc, st, ctx := newBuildSourceService(t)
	created, err := svc.CreateBuildSource(ctx, monorepoSource)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(created.ID, "bds-") || created.Name != "Mono" || created.OwnerID != "tea-a" ||
		created.Git == nil || created.Git.RepoURL != monorepoSource.Git.RepoURL || created.Git.Runtime != "node" ||
		created.Image != nil || created.ServiceLinks == nil {
		t.Fatalf("created = %+v (git %+v)", created, created.Git)
	}
	row := st.rows[created.ID]
	if row.Type != store.TypeBuildSource || row.Name != created.ID {
		t.Fatalf("carrier row = %+v, want a build_source row named by its id", row)
	}
	var crs appv1alpha1.AppList
	if err := svc.Client.List(ctx, &crs); err != nil || len(crs.Items) != 1 || !core.IsBuildSource(&crs.Items[0]) || crs.Items[0].Spec.Expose {
		t.Fatalf("carrier CRs = %+v (err %v), want one unexposed build_source", crs.Items, err)
	}

	got, err := svc.GetBuildSource(ctx, created.ID)
	if err != nil || got.ID != created.ID {
		t.Fatalf("get = %+v err=%v", got, err)
	}
	services, err := svc.List(ctx, "tea-a")
	if err != nil || len(services) != 0 {
		t.Fatalf("services = %+v err=%v, want the carrier excluded", services, err)
	}
	listed, err := svc.ListBuildSources(ctx, "tea-a", BuildSourceFilter{})
	if err != nil || len(listed) != 1 || listed[0].ID != created.ID {
		t.Fatalf("list = %+v err=%v", listed, err)
	}
	if none, err := svc.ListBuildSources(ctx, "tea-a", BuildSourceFilter{Names: []string{"other"}}); err != nil || len(none) != 0 {
		t.Fatalf("name filter = %+v err=%v", none, err)
	}

	before := crs.Items[0]
	renamed, branch := "Monorepo", "release"
	updated, err := svc.UpdateBuildSource(ctx, created.ID, UpdateBuildSourceRequest{Name: &renamed,
		Git: &BuildSourceGitPatch{Branch: &branch, BuildCommand: strPtr("make")}})
	if err != nil || updated.Name != renamed || updated.Git.Branch != branch || updated.Git.BuildCommand != "make" {
		t.Fatalf("update = %+v (git %+v) err=%v", updated, updated.Git, err)
	}
	// Render saves a build source edit without building: one untracked patch,
	// no restartedAt bump, the source marked pending until a build is
	// triggered.
	var after appv1alpha1.App
	if err := svc.Client.Get(ctx, client.ObjectKeyFromObject(&before), &after); err != nil {
		t.Fatal(err)
	}
	if after.Spec.RestartedAt != before.Spec.RestartedAt || after.Annotations[appv1alpha1.AnnotationPendingSourceGeneration] == "" {
		t.Fatalf("edit rolled out: restartedAt %q→%q, pending source %q", before.Spec.RestartedAt, after.Spec.RestartedAt,
			after.Annotations[appv1alpha1.AnnotationPendingSourceGeneration])
	}
	if _, err := svc.UpdateBuildSource(ctx, created.ID, UpdateBuildSourceRequest{Git: &BuildSourceGitPatch{Runtime: strPtr("static")}}); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("bad runtime patch: err = %v, want bad request", err)
	}
	if again, _ := svc.GetBuildSource(ctx, created.ID); again.Git.Runtime != "node" {
		t.Fatalf("a refused patch changed the runtime to %q", again.Git.Runtime)
	}

	st.links[created.ID] = []store.App{{ID: "srv-web", Name: "web"}}
	if linked, _ := svc.GetBuildSource(ctx, created.ID); len(linked.ServiceLinks) != 1 || linked.ServiceLinks[0].ID != "srv-web" {
		t.Fatalf("serviceLinks = %+v", linked.ServiceLinks)
	}
	if err := svc.DeleteBuildSource(ctx, created.ID); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("delete with a linked service = %v, want a conflict", err)
	}
	delete(st.links, created.ID)
	if err := svc.DeleteBuildSource(ctx, created.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := svc.GetBuildSource(ctx, created.ID); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("get after delete = %v, want not found", err)
	}
}

// The build-source surface never reaches a service, and an image-backed
// source reads back as image-backed.
func TestBuildSourceSurfaceRefusesServicesAndBadInput(t *testing.T) {
	web := &appv1alpha1.App{}
	web.Name, web.Namespace = core.CRName("tea-a", "web"), "default"
	web.Labels = map[string]string{core.LabelTenant: "tea-a", core.LabelServiceName: "web", core.LabelAppID: "srv-web"}
	web.Spec = appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Image: "nginx:1"}
	svc, st, ctx := newBuildSourceService(t, web)
	for _, id := range []string{"srv-web", "web"} {
		if _, err := svc.GetBuildSource(ctx, id); !errors.Is(err, core.ErrNotFound) {
			t.Errorf("GetBuildSource(%s) = %v, want not found", id, err)
		}
		if err := svc.DeleteBuildSource(ctx, id); !errors.Is(err, core.ErrNotFound) {
			t.Errorf("DeleteBuildSource(%s) = %v, want not found", id, err)
		}
	}

	image, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{OwnerID: "tea-a", Name: "Base image",
		Image: &BuildSourceImage{ImageURL: "docker.io/library/nginx:1.27"}})
	if err != nil || image.Image == nil || image.Image.ImageURL != "docker.io/library/nginx:1.27" || image.Git != nil {
		t.Fatalf("image-backed = %+v err=%v", image, err)
	}

	both := monorepoSource
	both.Image = &BuildSourceImage{ImageURL: "nginx"}
	badRuntime := monorepoSource
	badRuntime.Git = &BuildSourceGit{RepoURL: "https://github.com/acme/mono", Runtime: "static"}
	// Render: the build-time environment is only valid for git sources.
	imageWithEnv := CreateBuildSourceRequest{OwnerID: "tea-a", Name: "img", Image: &BuildSourceImage{ImageURL: "nginx"},
		EnvGroupIDs: []string{"evg-1"}}
	unknownService := monorepoSource
	unknownService.Name, unknownService.ServiceIDs = "Mono2", []string{"srv-missing"}
	before := len(st.rows)
	for name, req := range map[string]CreateBuildSourceRequest{
		"no name":            {OwnerID: "tea-a", Git: monorepoSource.Git},
		"both":               both,
		"neither":            {OwnerID: "tea-a", Name: "x"},
		"bad runtime":        badRuntime,
		"image with env":     imageWithEnv,
		"unknown service id": unknownService,
	} {
		if _, err := svc.CreateBuildSource(ctx, req); err == nil {
			t.Errorf("%s: created, want a refusal", name)
		}
	}
	if len(st.rows) != before {
		t.Fatalf("a refused create wrote a carrier: %d rows, had %d", len(st.rows), before)
	}
	var coded *core.CodedError
	st.carriers = int(store.QuotaCapsForPlan(store.PlanHobby).BuildSources)
	if _, err := svc.CreateBuildSource(ctx, monorepoSource); !errors.As(err, &coded) || coded.Code != BuildSourceLimitCode {
		t.Errorf("past the ceiling: err = %v, want %s", err, BuildSourceLimitCode)
	}
}

func (b *buildSourceStore) GetProject(_ context.Context, id string) (store.Project, error) {
	b.projectReads++
	if id == "prj-a" {
		return store.Project{ID: id, TenantID: "tea-a", Name: "p"}, nil
	}
	return store.Project{ID: id, TenantID: "tea-other"}, nil
}

// A build source may be scoped to a project in its own workspace only.
func TestBuildSourceProjectScope(t *testing.T) {
	svc, st, ctx := newBuildSourceService(t)
	scoped := monorepoSource
	scoped.ProjectID = "prj-a"
	created, err := svc.CreateBuildSource(ctx, scoped)
	if err != nil {
		t.Fatal(err)
	}
	if st.rows[created.ID].ScopeProjectID != "prj-a" || created.ProjectID != "prj-a" {
		t.Fatalf("scope = row %q view %q, want prj-a", st.rows[created.ID].ScopeProjectID, created.ProjectID)
	}
	scoped.ProjectID = "prj-foreign"
	if _, err := svc.CreateBuildSource(ctx, scoped); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("foreign project: err = %v, want bad request", err)
	}
}

// t004: a create's envVars seed the build-time environment like a service's.
func TestBuildSourceCreateSeedsBuildTimeEnv(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)
	req := monorepoSource
	req.EnvVars = []envVarInput{{Key: "NODE_ENV", Value: "production", ValueSet: true}}
	created, err := svc.CreateBuildSource(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	var crs appv1alpha1.AppList
	if err := svc.Client.List(ctx, &crs); err != nil || len(crs.Items) != 1 {
		t.Fatalf("carriers = %d (err %v)", len(crs.Items), err)
	}
	found := false
	for _, e := range crs.Items[0].Spec.Env {
		found = found || (e.Name == "NODE_ENV" && e.Value == "production")
	}
	if !found {
		t.Fatalf("carrier %s env = %+v, want NODE_ENV=production", created.ID, crs.Items[0].Spec.Env)
	}
}

// t005: a service created with buildSourceId takes all source and build
// configuration from the build source; Render's refusals hold.
func TestServiceCreateLinksABuildSource(t *testing.T) {
	svc, st, ctx := newBuildSourceService(t)
	source, err := svc.CreateBuildSource(ctx, monorepoSource) // node: a native runtime
	if err != nil {
		t.Fatal(err)
	}
	image, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{OwnerID: "tea-a", Name: "Img", Image: &BuildSourceImage{ImageURL: "nginx:1"}})
	if err != nil {
		t.Fatal(err)
	}

	web, err := svc.Create(ctx, CreateRequest{OwnerID: "tea-a", Name: "web", Type: appv1alpha1.TypeWebService,
		BuildSourceID: source.ID, StartCommand: "node server.js"})
	if err != nil {
		t.Fatal(err)
	}
	if web.BuildSourceID != source.ID {
		t.Fatalf("view buildSourceId = %q, want %s", web.BuildSourceID, source.ID)
	}
	var crs appv1alpha1.AppList
	if err := svc.Client.List(ctx, &crs); err != nil {
		t.Fatal(err)
	}
	var linked *appv1alpha1.App
	for i := range crs.Items {
		if crs.Items[i].Spec.BuildSource != nil {
			linked = &crs.Items[i]
		}
	}
	if linked == nil || linked.Spec.Repo != "" || linked.Spec.Image != "" || linked.Spec.BuildSource.Name != core.CRName("tea-a", source.ID) ||
		linked.Spec.BuildSource.Image != "" {
		t.Fatalf("linked service spec = %+v, want no source of its own and a link with no build yet", linked)
	}
	var row store.App
	for _, r := range st.appCreates {
		if r.BuildSourceID == source.ID {
			row = r
		}
	}
	if row.BuildSourceID != source.ID {
		t.Fatalf("no service row records the link: %+v", st.appCreates)
	}

	for name, req := range map[string]CreateRequest{
		"repo alongside":            {Name: "a", Type: appv1alpha1.TypeWebService, BuildSourceID: source.ID, StartCommand: "x", Repo: "https://github.com/acme/web"},
		"runtime alongside":         {Name: "b", Type: appv1alpha1.TypeWebService, BuildSourceID: source.ID, StartCommand: "x", Runtime: "node"},
		"native without start":      {Name: "c", Type: appv1alpha1.TypeWebService, BuildSourceID: source.ID},
		"image source with start":   {Name: "d", Type: appv1alpha1.TypeWebService, BuildSourceID: image.ID, StartCommand: "x"},
		"unknown build source":      {Name: "e", Type: appv1alpha1.TypeWebService, BuildSourceID: "bds-missing", StartCommand: "x"},
		"a service as build source": {Name: "f", Type: appv1alpha1.TypeWebService, BuildSourceID: web.ID, StartCommand: "x"},
	} {
		req.OwnerID = "tea-a"
		if _, err := svc.Create(ctx, req); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("%s: err = %v, want bad request", name, err)
		}
	}
	if _, err := svc.Create(ctx, CreateRequest{OwnerID: "tea-a", Name: "g", Type: appv1alpha1.TypeBackgroundWorker, BuildSourceID: image.ID}); err != nil {
		t.Errorf("image source, no start command: %v", err)
	}
}

// SetAppBuildSource reports a change unless id's last link was carrierID.
func (b *buildSourceStore) SetAppBuildSource(_ context.Context, id, carrierID, image string) (bool, error) {
	b.linkCalls++
	if b.linkCalls == b.failLinkCall {
		return false, errors.New("connection reset")
	}
	changed := true
	for _, link := range b.linked {
		if from, to, _ := strings.Cut(link, "→"); from == id {
			changed = to != carrierID
		}
	}
	b.linked = append(b.linked, id+"→"+carrierID)
	return changed, nil
}

// DeleteApp forgets the row, so its name is free again, as in PGStore.
func (b *buildSourceStore) DeleteApp(ctx context.Context, id string) error {
	delete(b.rows, id)
	return b.recordingStore.DeleteApp(ctx, id)
}

// t005: PATCH buildSourceId links an existing service — only startCommand may
// ride along — and, like Render, is saved without deploying.
func TestServicePatchLinksABuildSource(t *testing.T) {
	svc, st, ctx := newBuildSourceService(t)
	sink := &captureAuditSink{}
	svc.Audit = sink
	source, err := svc.CreateBuildSource(ctx, monorepoSource)
	if err != nil {
		t.Fatal(err)
	}
	web, err := svc.Create(ctx, CreateRequest{OwnerID: "tea-a", Name: "web", Type: appv1alpha1.TypeWebService, Image: "nginx:1"})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	patch := func(body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPatch, "/v1/services/"+web.ID, strings.NewReader(body)).WithContext(ctx)
		req.ContentLength = int64(len(body))
		validated(t, mux).ServeHTTP(rec, req)
		return rec
	}
	for name, body := range map[string]string{
		"with name":            `{"buildSourceId":"` + source.ID + `","name":"renamed"}`,
		"with plan":            `{"buildSourceId":"` + source.ID + `","serviceDetails":{"plan":"standard"}}`,
		"native without start": `{"buildSourceId":"` + source.ID + `"}`,
	} {
		if rec := patch(body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s, want 400", name, rec.Code, rec.Body.String())
		}
	}
	before := getTenantApp(t, svc.Client, "tea-a", "web")
	rec := patch(`{"buildSourceId":"` + source.ID + `","serviceDetails":{"envSpecificDetails":{"startCommand":"node server.js"}}}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"buildSourceId":"`+source.ID+`"`) {
		t.Fatalf("link = %d %s", rec.Code, rec.Body.String())
	}
	after := getTenantApp(t, svc.Client, "tea-a", "web")
	if after.Spec.Image != "" || after.Spec.BuildSource == nil || after.Spec.StartCommand != "node server.js" ||
		after.Spec.RestartedAt != before.Spec.RestartedAt || after.Annotations[appv1alpha1.AnnotationPendingSourceGeneration] == "" {
		t.Fatalf("linked spec = %+v (annotations %v), want the link saved without deploying", after.Spec, after.Annotations)
	}
	if len(st.linked) != 1 {
		t.Fatalf("store links = %v, want one", st.linked)
	}
	// The link is one apps.LinkBuildSource row carrying the new build source id
	// (no fromBuildSourceId on initial attach): UpdateServiceBuildSourceEvent
	// in the workspace audit log (w9/m449) and Render's artifact_source_changed
	// in the service feed and webhooks (w4/m510), with no source_changed row.
	linked, feed := allowedRows(sink, core.AuditVerbLinkBuildSource), allowedRows(sink, core.AuditVerbSetSourceAndRegistryCredential)
	if len(linked) != 1 || linked[0].FeedOnly || linked[0].Target != core.ServiceTarget(web.ID) ||
		linked[0].BuildSourceFrom != "" || linked[0].BuildSourceTo != source.ID {
		t.Errorf("link rows = %+v, want one row naming the service with to=%s", linked, source.ID)
	}
	if len(feed) != 0 {
		t.Errorf("source-change rows = %+v, want none for a build-source link", feed)
	}
}

// Review fixes for t005: a static site cannot link; a dry run writes nothing;
// linking to an image source drops the service's old start command; giving a
// linked service its own image unlinks it.
func TestBuildSourceLinkEdges(t *testing.T) {
	svc, st, ctx := newBuildSourceService(t)
	image, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{OwnerID: "tea-a", Name: "Img", Image: &BuildSourceImage{ImageURL: "nginx:1"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, CreateRequest{OwnerID: "tea-a", Name: "site", Type: appv1alpha1.TypeStaticSite, BuildSourceID: image.ID}); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("static site create with buildSourceId: err = %v, want bad request", err)
	}
	web, err := svc.Create(ctx, CreateRequest{OwnerID: "tea-a", Name: "web", Type: appv1alpha1.TypeWebService,
		Repo: "https://github.com/acme/web", Runtime: "node", BuildCommand: "npm ci", StartCommand: "node old.js"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.LinkBuildSource(ctx, web.ID, image.ID, nil, true); err != nil {
		t.Fatalf("dry run: %v", err)
	}
	if got := getTenantApp(t, svc.Client, "tea-a", "web"); got.Spec.BuildSource != nil || len(st.linked) != 0 {
		t.Fatalf("a dry run linked the service: %+v / %v", got.Spec.BuildSource, st.linked)
	}
	linked, err := svc.LinkBuildSource(ctx, web.ID, image.ID, nil, false)
	if err != nil {
		t.Fatalf("link to an image source without naming startCommand: %v", err)
	}
	got := getTenantApp(t, svc.Client, "tea-a", "web")
	if linked.BuildSourceID != image.ID || got.Spec.StartCommand != "" || got.Spec.Repo != "" {
		t.Fatalf("linked spec = %+v, want the image source and no start command of its own", got.Spec)
	}
	ownImage := "nginx:2"
	if _, err := svc.SetSourceAndRegistryCredential(ctx, web.ID, sourcePatch{Image: &ownImage}); err != nil {
		t.Fatalf("own image on a linked service: %v", err)
	}
	if got := getTenantApp(t, svc.Client, "tea-a", "web"); got.Spec.BuildSource != nil || got.Spec.Image != ownImage {
		t.Fatalf("after its own image: %+v, want unlinked", got.Spec)
	}
}

// w6/m782: a native git source may have no build command, as a native
// service may on Render: its build then runs none (w2/m254 t016 refused it
// while the operator's native build required one).
func TestNativeBuildSourceMayHaveNoBuildCommand(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)
	req := monorepoSource
	git := *req.Git
	git.BuildCommand = ""
	req.Git = &git
	created, err := svc.CreateBuildSource(ctx, req)
	if err != nil {
		t.Fatalf("native source without buildCommand = %v, want created", err)
	}
	if created.Git == nil || created.Git.Runtime != "node" || created.Git.BuildCommand != "" {
		t.Fatalf("created = %+v, want a node source with no build command", created.Git)
	}
	req.Name = "Docker"
	git.Runtime, git.DockerfilePath = "docker", "Dockerfile"
	if _, err := svc.CreateBuildSource(ctx, req); err != nil {
		t.Fatalf("a Docker source needs no buildCommand: %v", err)
	}
}

// w4/473: a build source whose delete is accepted reads as gone while its
// finalizer still runs, in Get and List alike, as a deleting service does.
func TestDeletingBuildSourceReadsAsGone(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)
	created, err := svc.CreateBuildSource(ctx, monorepoSource)
	if err != nil {
		t.Fatal(err)
	}
	var crs appv1alpha1.AppList
	if err := svc.Client.List(ctx, &crs); err != nil || len(crs.Items) != 1 {
		t.Fatalf("carrier CRs = %+v (err %v)", crs.Items, err)
	}
	carrier := crs.Items[0]
	carrier.Finalizers = []string{"test/hold"}
	if err := svc.Client.Update(ctx, &carrier); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteBuildSource(ctx, created.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	var held appv1alpha1.App
	if err := svc.Client.Get(ctx, client.ObjectKeyFromObject(&carrier), &held); err != nil || held.DeletionTimestamp == nil {
		t.Fatalf("carrier = %+v (err %v), want it held by its finalizer", held.ObjectMeta, err)
	}
	if _, err := svc.GetBuildSource(ctx, created.ID); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("get while deleting = %v, want not found", err)
	}
	if listed, err := svc.ListBuildSources(ctx, "tea-a", BuildSourceFilter{}); err != nil || len(listed) != 0 {
		t.Fatalf("list while deleting = %+v err=%v, want none", listed, err)
	}
}

// w8/294: a build source's update judges its Root Directory, Dockerfile path
// and Docker context as create does, stores the context relative to the Root
// Directory, and rebases it when only the Root Directory moves.
func TestBuildSourceUpdateJudgesAndStoresDockerPaths(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)
	created, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{OwnerID: "tea-a", Name: "Docker", Git: &BuildSourceGit{
		RepoURL: "https://github.com/acme/mono", Branch: "main", Runtime: "docker", RootDir: "backend", DockerfilePath: "Dockerfile",
	}})
	if err != nil {
		t.Fatal(err)
	}
	for field, git := range map[string]BuildSourceGitPatch{
		"git.dockerContext":  {DockerContext: strPtr("../x")},
		"git.dockerfilePath": {DockerfilePath: strPtr("../Dockerfile")},
		"git.rootDir":        {RootDir: strPtr("../x")},
	} {
		if _, err := svc.UpdateBuildSource(ctx, created.ID, UpdateBuildSourceRequest{Git: &git}); !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), field) {
			t.Errorf("%s outside the repository: err = %v, want a bad request naming it", field, err)
		}
	}
	spec := func() appv1alpha1.AppSpec {
		t.Helper()
		var apps appv1alpha1.AppList
		if err := svc.Client.List(ctx, &apps); err != nil || len(apps.Items) != 1 {
			t.Fatalf("carriers = %v, %v", apps.Items, err)
		}
		return apps.Items[0].Spec
	}
	for _, step := range []struct {
		git                    BuildSourceGitPatch
		rootDir, dockerContext string
	}{
		{BuildSourceGitPatch{DockerContext: strPtr("./")}, "backend", ""},
		{BuildSourceGitPatch{DockerContext: strPtr("ctx/")}, "backend", "backend/ctx"},
		{BuildSourceGitPatch{RootDir: strPtr("api")}, "api", "api/ctx"},
		{BuildSourceGitPatch{RootDir: strPtr("web"), DockerContext: strPtr("docker")}, "web", "web/docker"},
	} {
		if _, err := svc.UpdateBuildSource(ctx, created.ID, UpdateBuildSourceRequest{Git: &step.git}); err != nil {
			t.Fatalf("%+v: %v", step.git, err)
		}
		if got := spec(); got.RootDir != step.rootDir || got.DockerContext != step.dockerContext {
			t.Errorf("after %+v: rootDir %q, dockerContext %q; want %q and %q", step.git, got.RootDir, got.DockerContext, step.rootDir, step.dockerContext)
		}
	}
}

// w3/069: REST create's envSpecificDetails.dockerCommand beside buildSourceId
// follows the Blueprint's rule. A Docker or image source runs it as the
// service's container command; a native source refuses it, wanting
// startCommand, and still takes a startCommand.
func TestServiceCreateLinkedDockerCommand(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)
	native, err := svc.CreateBuildSource(ctx, monorepoSource)
	if err != nil {
		t.Fatal(err)
	}
	image, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{OwnerID: "tea-a", Name: "Img", Image: &BuildSourceImage{ImageURL: "busybox:1.36.1"}})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	create := func(name, typ, source, details string) *httptest.ResponseRecorder {
		body := `{"ownerId":"tea-a","name":"` + name + `","type":"` + typ + `","serviceDetails":{"buildSourceId":"` + source + `",` + details + `}}`
		rec := httptest.NewRecorder()
		validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/services", strings.NewReader(body)).WithContext(ctx))
		return rec
	}
	for _, tc := range []struct{ name, typ, details string }{
		{"web", "web_service", `"envSpecificDetails":{"dockerCommand":"httpd -f -p 10000"}`},
		{"job", "cron_job", `"schedule":"0 3 * * *","envSpecificDetails":{"dockerCommand":"httpd -f -p 10000"}`},
	} {
		if rec := create(tc.name, tc.typ, image.ID, tc.details); rec.Code != http.StatusCreated {
			t.Fatalf("%s dockerCommand on an image source = %d %s", tc.typ, rec.Code, rec.Body.String())
		}
		app := getTenantApp(t, svc.Client, "tea-a", tc.name)
		command := app.Spec.StartCommand
		if app.Spec.Type == appv1alpha1.TypeCronJob {
			command = cronCommand(app.Spec)
		}
		if app.Spec.BuildSource == nil || command != "httpd -f -p 10000" {
			t.Fatalf("%s spec = %+v, want linked and running the dockerCommand", tc.typ, app.Spec)
		}
	}
	rec := create("api", "web_service", native.ID, `"envSpecificDetails":{"dockerCommand":"node api.js"}`)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "takes startCommand, not dockerCommand") {
		t.Fatalf("dockerCommand on a native source = %d %s, want 400", rec.Code, rec.Body.String())
	}
	if rec := create("api", "web_service", native.ID, `"envSpecificDetails":{"startCommand":"node api.js"}`); rec.Code != http.StatusCreated {
		t.Fatalf("startCommand on a native source = %d %s", rec.Code, rec.Body.String())
	}
}

// w3/070: a service linked to a build source reads the source's runtime as
// Render's required serviceDetails.runtime and env, on create, get and list
// alike, and its envSpecificDetails takes that runtime's shape: the source's
// build settings around the service's own command, in the field the link rule
// takes it (startCommand for a native source, dockerCommand for a Docker or
// image one, and a cron's startCommand, the field the pinned client reads a
// cron's command from). A list reads each build source once.
func TestLinkedServiceReadsItsBuildSourceRuntime(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)
	native, err := svc.CreateBuildSource(ctx, monorepoSource)
	if err != nil {
		t.Fatal(err)
	}
	docker, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{OwnerID: "tea-a", Name: "Docker", Git: &BuildSourceGit{
		RepoURL: "https://github.com/acme/mono", Branch: "main", Runtime: "docker", RootDir: "backend", DockerfilePath: "api.Dockerfile",
	}})
	if err != nil {
		t.Fatal(err)
	}
	image, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{OwnerID: "tea-a", Name: "Img", Image: &BuildSourceImage{ImageURL: "busybox:1.36.1"}})
	if err != nil {
		t.Fatal(err)
	}
	reads := map[string]int{}
	svc.Client = interceptor.NewClient(svc.Client.(client.WithWatch), interceptor.Funcs{
		List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
			var o client.ListOptions
			o.ApplyOptions(opts)
			if o.LabelSelector != nil {
				if id, ok := o.LabelSelector.RequiresExactMatch(core.LabelAppID); ok && strings.HasPrefix(id, "bds-") {
					reads[id]++
				}
			}
			return c.List(ctx, list, opts...)
		},
	})
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	serve := func(method, path, body string) []byte {
		t.Helper()
		rec := httptest.NewRecorder()
		validated(t, mux).ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx))
		if rec.Code != http.StatusOK && rec.Code != http.StatusCreated {
			t.Fatalf("%s %s = %d %s", method, path, rec.Code, rec.Body.String())
		}
		return rec.Body.Bytes()
	}
	// The bare mux's services share one fake id, so each is read by name.
	type service struct {
		Name           string         `json:"name"`
		ServiceDetails map[string]any `json:"serviceDetails"`
	}
	dockerGit := docker.Git
	for _, tc := range []struct {
		name, typ, source, details string
		runtime                    string
		env                        map[string]any
	}{
		{"api", "web_service", native.ID, `"envSpecificDetails":{"startCommand":"node api.js"}`, "node",
			map[string]any{"buildCommand": "npm ci && npm run build", "startCommand": "node api.js", "preDeployCommand": ""}},
		{"job", "cron_job", native.ID, `"schedule":"0 3 * * *","envSpecificDetails":{"startCommand":"node job.js"}`, "node",
			map[string]any{"buildCommand": "npm ci && npm run build", "startCommand": "node job.js", "preDeployCommand": ""}},
		{"dweb", "web_service", docker.ID, `"envSpecificDetails":{"dockerCommand":"./serve"}`, "docker",
			map[string]any{"dockerCommand": "./serve", "dockerContext": dockerGit.DockerContext, "dockerfilePath": dockerGit.DockerfilePath}},
		{"iweb", "web_service", image.ID, `"envSpecificDetails":{"dockerCommand":"httpd -f -p 10000"}`, "image",
			map[string]any{"dockerCommand": "httpd -f -p 10000", "dockerContext": "", "dockerfilePath": ""}},
		{"ijob", "cron_job", image.ID, `"schedule":"0 3 * * *","envSpecificDetails":{"dockerCommand":"date"}`, "image",
			map[string]any{"dockerCommand": "date", "dockerContext": "", "dockerfilePath": "", "startCommand": "date"}},
	} {
		var created struct {
			Service service `json:"service"`
		}
		body := `{"ownerId":"tea-a","name":"` + tc.name + `","type":"` + tc.typ + `","serviceDetails":{"buildSourceId":"` + tc.source + `",` + tc.details + `}}`
		if err := json.Unmarshal(serve(http.MethodPost, "/v1/services", body), &created); err != nil {
			t.Fatal(err)
		}
		var got service
		if err := json.Unmarshal(serve(http.MethodGet, "/v1/services/"+tc.name, ""), &got); err != nil {
			t.Fatal(err)
		}
		for surface, details := range map[string]map[string]any{"create": created.Service.ServiceDetails, "get": got.ServiceDetails} {
			if details["runtime"] != tc.runtime || details["env"] != tc.runtime || !reflect.DeepEqual(details["envSpecificDetails"], tc.env) {
				t.Errorf("%s %s: runtime %v, env %v, envSpecificDetails %v; want %s and %v",
					surface, tc.name, details["runtime"], details["env"], details["envSpecificDetails"], tc.runtime, tc.env)
			}
		}
	}
	if dockerGit.DockerfilePath != "api.Dockerfile" || dockerGit.DockerContext == "" {
		t.Fatalf("docker build source git = %+v, want its own paths for the linked service to read", dockerGit)
	}

	clear(reads)
	var page []struct {
		Service service `json:"service"`
	}
	if err := json.Unmarshal(serve(http.MethodGet, "/v1/services", ""), &page); err != nil {
		t.Fatal(err)
	}
	if len(page) != 5 {
		t.Fatalf("list = %d services, want 5", len(page))
	}
	for _, item := range page {
		var got service
		if err := json.Unmarshal(serve(http.MethodGet, "/v1/services/"+item.Service.Name, ""), &got); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(item.Service.ServiceDetails, got.ServiceDetails) {
			t.Errorf("list %s serviceDetails = %v, want get's %v", item.Service.Name, item.Service.ServiceDetails, got.ServiceDetails)
		}
	}
	if want := map[string]int{native.ID: 1 + 2, docker.ID: 1 + 1, image.ID: 1 + 2}; !reflect.DeepEqual(reads, want) {
		t.Errorf("build source reads = %v, want one per source for the list, then one per get: %v", reads, want)
	}
}

// linkedMCPBlueprint links services to a native, a Docker and an image build
// source, as the MCP deploy tool creates them (w3/071).
const linkedMCPBlueprint = `
buildSources:
  - name: mono
    git:
      repo: https://github.com/acme/mono
      branch: main
      runtime: node
      buildCommand: npm ci && npm run build
  - name: dock
    git:
      repo: https://github.com/acme/mono
      branch: main
      runtime: docker
      rootDir: backend
      dockerfilePath: api.Dockerfile
  - name: img
    image:
      url: docker.io/library/busybox:1.36.1
services:
  - type: web
    name: api
    buildSource: mono
    startCommand: node api.js
  - type: cron
    name: job
    buildSource: mono
    schedule: "0 3 * * *"
    startCommand: node job.js
  - type: web
    name: dweb
    buildSource: dock
    dockerCommand: ./serve
  - type: web
    name: iweb
    buildSource: img
    dockerCommand: httpd -f -p 10000
  - type: cron
    name: ijob
    buildSource: img
    schedule: "0 3 * * *"
    dockerCommand: date
`

// w3/071: MCP's service results state a linked service's build source runtime
// as REST does. The deploy tool that creates linked services, get_service,
// list_services and link_service_to_build_source answer the same
// serviceDetails runtime, env and envSpecificDetails as REST's GET, for a
// native, a Docker and an image build source. A list reads each source once.
func TestLinkedServiceMCPReadsMatchREST(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)
	svc.Metadata = resourcemeta.Config{DashboardBaseURL: "https://dashboard.bex.co"}
	reads := map[string]int{}
	svc.Client = interceptor.NewClient(svc.Client.(client.WithWatch), interceptor.Funcs{
		List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
			var o client.ListOptions
			o.ApplyOptions(opts)
			if o.LabelSelector != nil {
				if id, ok := o.LabelSelector.RequiresExactMatch(core.LabelAppID); ok && strings.HasPrefix(id, "bds-") {
					reads[id]++
				}
			}
			return c.List(ctx, list, opts...)
		},
	})
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	restDetails := func(name string) map[string]any {
		t.Helper()
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/services/"+name, nil).WithContext(ctx))
		var got struct {
			ServiceDetails map[string]any `json:"serviceDetails"`
		}
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &got) != nil {
			t.Fatalf("REST GET %s = %d %s", name, rec.Code, rec.Body.String())
		}
		return got.ServiceDetails
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "w3-071", Version: "0"}, nil)
	svc.RegisterMCP(server)
	a, b := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, a, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "w3-071", Version: "0"}, nil).Connect(context.Background(), b, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	call := func(tool string, args map[string]any, out any) {
		t.Helper()
		res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil || res.IsError || len(res.Content) == 0 {
			t.Fatalf("%s = %+v, %v", tool, res, err)
		}
		if err := json.Unmarshal([]byte(res.Content[0].(*mcp.TextContent).Text), out); err != nil {
			t.Fatalf("%s text: %v", tool, err)
		}
		if tool == "get_service" || tool == "list_services" {
			rendertest.AssertRenderMCPResult(t, tool, res)
		}
	}
	type service struct {
		Name           string         `json:"name"`
		ServiceDetails map[string]any `json:"serviceDetails"`
	}
	runtimes := map[string]string{"api": "node", "job": "node", "dweb": "docker", "iweb": "image", "ijob": "image"}
	same := func(surface string, got service) {
		t.Helper()
		want := restDetails(got.Name)
		if want["runtime"] != runtimes[got.Name] {
			t.Fatalf("REST %s runtime = %v, want %s", got.Name, want["runtime"], runtimes[got.Name])
		}
		for _, field := range []string{"runtime", "env", "envSpecificDetails"} {
			if !reflect.DeepEqual(got.ServiceDetails[field], want[field]) {
				t.Errorf("MCP %s %s serviceDetails.%s = %v, want REST's %v", surface, got.Name, field, got.ServiceDetails[field], want[field])
			}
		}
	}

	var stack struct {
		Services     []service              `json:"services"`
		BuildSources []StackBuildSourceView `json:"buildSources"`
	}
	call("deploy", map[string]any{"bexYaml": linkedMCPBlueprint}, &stack)
	if len(stack.Services) != len(runtimes) {
		t.Fatalf("deploy services = %d, want %d", len(stack.Services), len(runtimes))
	}
	for _, s := range stack.Services {
		same("deploy", s)
	}
	for name := range runtimes {
		var got service
		call("get_service", map[string]any{"serviceId": name}, &got)
		same("get_service", got)
	}

	clear(reads)
	var page []service
	call("list_services", map[string]any{}, &page)
	if len(page) != len(runtimes) {
		t.Fatalf("list_services = %d services, want %d", len(page), len(runtimes))
	}
	if len(reads) != 3 {
		t.Errorf("list_services read build sources %v, want each of the three", reads)
	}
	for id, n := range reads {
		if n != 1 {
			t.Errorf("list_services read build source %s %d times, want once", id, n)
		}
	}
	for _, s := range page {
		same("list_services", s)
	}

	// Linking an existing service answers with the source's runtime too.
	if _, err := svc.Create(ctx, CreateRequest{OwnerID: "tea-a", Name: "solo", Repo: "https://github.com/acme/solo", Runtime: "python",
		BuildCommand: "pip install -r requirements.txt", StartCommand: "python app.py"}); err != nil {
		t.Fatal(err)
	}
	var mono string
	for _, source := range stack.BuildSources {
		if source.Name == "mono" {
			mono = source.ID
		}
	}
	runtimes["solo"] = "node"
	var linked service
	call("link_service_to_build_source", map[string]any{"serviceId": "solo", "buildSourceId": mono, "startCommand": "node solo.js"}, &linked)
	same("link_service_to_build_source", linked)
}

// w2/m480 t005 (ADR116 D12): a Build Source carrier has a bds- id, not a
// service subject, so even in a Pro workspace with ManagedOIDC enabled it must
// not be stamped with LabelManagedOIDC.
func TestCreateBuildSourceDoesNotStampManagedOIDC(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)
	svc.ManagedOIDC = true
	svc.Plans = core.WorkspacePlanFunc(func(context.Context, string) (string, error) { return store.PlanPro, nil })
	if _, err := svc.CreateBuildSource(ctx, monorepoSource); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, CreateRequest{
		OwnerID: "tea-a", Name: "web", Repo: "https://github.com/acme/web",
		Runtime: "go", BuildCommand: "go build .", StartCommand: "./web",
	}); err != nil {
		t.Fatal(err)
	}
	var crs appv1alpha1.AppList
	if err := svc.Client.List(ctx, &crs); err != nil || len(crs.Items) != 2 {
		t.Fatalf("CRs = %d (err %v), want 2", len(crs.Items), err)
	}
	for i := range crs.Items {
		a := &crs.Items[i]
		got := a.Labels[appv1alpha1.LabelManagedOIDC]
		if core.IsBuildSource(a) {
			if got != "" {
				t.Fatalf("build source carrier got %s=%q; want unset", appv1alpha1.LabelManagedOIDC, got)
			}
		} else if got != appv1alpha1.ManagedOIDCEnabled {
			t.Fatalf("service %s got %s=%q; want %q", a.Name, appv1alpha1.LabelManagedOIDC, got, appv1alpha1.ManagedOIDCEnabled)
		}
	}
}

// w5/m580 t001: GET /v1/build-sources parses name with core.QueryList, which
// reads explode=false comma lists, repeated keys and an encoded `%2C` as
// Render's lists do: split at every comma once decoded, each piece untrimmed
// (w6/414, superseding w8/m55's literal comma).
func TestBuildSourceListNameFilterParsing(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)
	for _, name := range []string{"alpha", "beta", "gamma,delta"} {
		req := monorepoSource
		req.Name = name
		if _, err := svc.CreateBuildSource(ctx, req); err != nil {
			t.Fatalf("create %q: %v", name, err)
		}
	}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	listNames := func(rawQuery string) []string {
		t.Helper()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/v1/build-sources?"+rawQuery, nil).WithContext(ctx)
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /v1/build-sources?%s = %d %s", rawQuery, rec.Code, rec.Body)
		}
		var rows []struct {
			BuildSource struct {
				Name string `json:"name"`
			} `json:"buildSource"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil {
			t.Fatal(err)
		}
		out := make([]string, 0, len(rows))
		for _, r := range rows {
			out = append(out, r.BuildSource.Name)
		}
		return out
	}

	for _, tc := range []struct {
		query string
		want  []string
	}{
		{"name=alpha,beta", []string{"alpha", "beta"}},
		{"name=alpha,beta,", []string{"alpha", "beta"}},
		{"name=alpha,+beta", []string{"alpha"}},
		{"name=alpha&name=beta", []string{"alpha", "beta"}},
		{"name=gamma%2Cdelta", []string{}},
		{"name=alpha,gamma%2Cdelta", []string{"alpha"}},
		{"name=alpha%2Cbeta", []string{"alpha", "beta"}},
	} {
		got := listNames(tc.query)
		slices.Sort(got)
		if !slices.Equal(got, tc.want) {
			t.Errorf("query %q = %v, want %v", tc.query, got, tc.want)
		}
	}
}

// w5/m581 t001: DELETE /v1/build-sources/{buildSourceId} answers HTTP 204 with
// an empty body and no Content-Type header (never core.HandleJSON's `null\n`).
func TestDeleteBuildSourceRESTNoContent(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)
	created, err := svc.CreateBuildSource(ctx, monorepoSource)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodDelete, "/v1/build-sources/"+created.ID, nil).WithContext(ctx)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE /v1/build-sources/%s = %d %q, want 204", created.ID, rec.Code, rec.Body.String())
	}
	if rec.Body.Len() != 0 {
		t.Errorf("204 body = %q, want empty", rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "" {
		t.Errorf("204 Content-Type = %q, want empty", ct)
	}
}

// w5/m581 t002: POST /v1/build-sources and PATCH /v1/build-sources/{id} decode
// through core.DecodeBody so malformed JSON or unknown fields return HTTP 400
// rather than an unwrapped 500 internal_error.
func TestBuildSourceRESTRejectsBadJSONWith400(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)
	created, err := svc.CreateBuildSource(ctx, monorepoSource)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	strictCtx := core.WithStrictJSONDecoding(ctx)
	for _, tc := range []struct {
		method, path, body string
	}{
		{http.MethodPost, "/v1/build-sources", `{"ownerId":"tea-a","name":"x","unknownField":1}`},
		{http.MethodPost, "/v1/build-sources", `{not json`},
		{http.MethodPatch, "/v1/build-sources/" + created.ID, `{"unknownField":1}`},
		{http.MethodPatch, "/v1/build-sources/" + created.ID, `{not json`},
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body)).WithContext(strictCtx)
		req.Header.Set("Content-Type", "application/json")
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s %s (%s) = %d %s, want 400", tc.method, tc.path, tc.body, rec.Code, rec.Body.String())
		}
	}
}

// w5/m583 t002, w10/m1020: a service links a git-backed build source whatever
// region each names, on service create, LinkBuildSource, and
// CreateBuildSource(serviceIds), where Render answers 400
// build_source_region_mismatch: builds and services run in one data center
// (ADR128). Each keeps the region it reads back.
func TestBuildSourceLinksWhateverRegionEachNames(t *testing.T) {
	svc, st, ctx := newBuildSourceService(t)

	frankfurtGit, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		OwnerID: "tea-a", Name: "FrankfurtGit",
		Git: &BuildSourceGit{RepoURL: "https://github.com/acme/mono", Branch: "main", Runtime: "node", BuildCommand: "npm ci", Region: "frankfurt"},
	})
	if err != nil {
		t.Fatal(err)
	}
	defaultGit, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		OwnerID: "tea-a", Name: "OregonDefaultGit",
		Git: &BuildSourceGit{RepoURL: "https://github.com/acme/mono", Branch: "main", Runtime: "node", BuildCommand: "npm ci"},
	})
	if err != nil {
		t.Fatal(err)
	}
	imgSrc, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		OwnerID: "tea-a", Name: "ImageSrc",
		Image: &BuildSourceImage{ImageURL: "nginx:1"},
	})
	if err != nil {
		t.Fatal(err)
	}

	// linked reports that service name builds from build source source and
	// reads back region.
	linked := func(t *testing.T, label, name string, source BuildSourceView, region string) {
		t.Helper()
		app := getTenantApp(t, svc.Client, "tea-a", name)
		if app.Spec.BuildSource == nil || app.Spec.BuildSource.Name != getTenantApp(t, svc.Client, "tea-a", source.ID).Name {
			t.Fatalf("%s: build source = %+v, want %s", label, app.Spec.BuildSource, source.ID)
		}
		if got := resourcemeta.ResourceRegion(app); got != region {
			t.Fatalf("%s: region = %q, want %q", label, got, region)
		}
	}

	// 1. Service create: a region other than the git source's, named or by
	// default, links.
	for _, tc := range []struct {
		name, region, wantRegion string
		source                   BuildSourceView
	}{
		{"svc-ore", "oregon", "oregon", frankfurtGit},
		{"svc-default", "", resourcemeta.DefaultRegion, frankfurtGit},
		{"svc-ohio", "ohio", "ohio", defaultGit},
	} {
		created, err := svc.Create(ctx, CreateRequest{
			OwnerID: "tea-a", Name: tc.name, Type: appv1alpha1.TypeWebService,
			Region: tc.region, BuildSourceID: tc.source.ID, StartCommand: "node server.js",
		})
		if err != nil {
			t.Fatalf("create %s in %q with %s: %v", tc.name, tc.region, tc.source.Name, err)
		}
		linked(t, "create "+tc.name, tc.name, tc.source, tc.wantRegion)
		if created.BuildSourceID != tc.source.ID {
			t.Fatalf("create %s = %+v, want buildSourceId %s", tc.name, created, tc.source.ID)
		}
	}

	// 2. Service create: matching region (explicit or default) and image-backed succeed.
	if _, err := svc.Create(ctx, CreateRequest{
		OwnerID: "tea-a", Name: "svc-frankfurt-ok", Type: appv1alpha1.TypeWebService,
		Region: "frankfurt", BuildSourceID: frankfurtGit.ID, StartCommand: "node server.js",
	}); err != nil {
		t.Fatalf("create frankfurt with frankfurt git source: %v", err)
	}
	if _, err := svc.Create(ctx, CreateRequest{
		OwnerID: "tea-a", Name: "svc-ore-default-ok", Type: appv1alpha1.TypeWebService,
		Region: "oregon", BuildSourceID: defaultGit.ID, StartCommand: "node server.js",
	}); err != nil {
		t.Fatalf("create oregon with default git source: %v", err)
	}
	if _, err := svc.Create(ctx, CreateRequest{
		OwnerID: "tea-a", Name: "svc-singapore-img", Type: appv1alpha1.TypeWebService,
		Region: "singapore", BuildSourceID: imgSrc.ID,
	}); err != nil {
		t.Fatalf("create singapore with image build source: %v", err)
	}

	// 3. LinkBuildSource (PATCH buildSourceId / GraphQL / MCP).
	if _, err := svc.Create(ctx, CreateRequest{
		OwnerID: "tea-a", Name: "existing-ore", Type: appv1alpha1.TypeWebService,
		Region: "oregon", Repo: "https://github.com/acme/web", Runtime: "node", BuildCommand: "npm ci", StartCommand: "node server.js",
	}); err != nil {
		t.Fatal(err)
	}
	start := "node server.js"
	if _, err := svc.LinkBuildSource(ctx, "existing-ore", frankfurtGit.ID, &start, false); err != nil {
		t.Fatalf("link oregon service to frankfurt git source: %v", err)
	}
	linked(t, "link existing-ore", "existing-ore", frankfurtGit, "oregon")

	if _, err := svc.LinkBuildSource(ctx, "existing-ore", defaultGit.ID, &start, false); err != nil {
		t.Fatalf("link oregon service to oregon git source: %v", err)
	}
	if _, err := svc.LinkBuildSource(ctx, "existing-ore", imgSrc.ID, nil, false); err != nil {
		t.Fatalf("link oregon service to image build source: %v", err)
	}

	// 4. CreateBuildSource in ohio links an oregon service named in serviceIds
	//    (a Docker source, as the service now runs the image source's image
	//    with no start command).
	beforeRows := len(st.rows)
	ohioGit, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		OwnerID: "tea-a", Name: "OhioGitWithOreSvc",
		Git:        &BuildSourceGit{RepoURL: "https://github.com/acme/mono", Branch: "main", Runtime: "docker", Region: "ohio"},
		ServiceIDs: []string{"existing-ore"},
	})
	if err != nil {
		t.Fatalf("CreateBuildSource ohio linking oregon service: %v", err)
	}
	if len(st.rows) != beforeRows+1 || ohioGit.Git == nil || ohioGit.Git.Region != "ohio" {
		t.Fatalf("CreateBuildSource ohio = %+v, %d new row(s); want one ohio git source", ohioGit, len(st.rows)-beforeRows)
	}
	linked(t, "CreateBuildSource serviceIds", "existing-ore", ohioGit, "oregon")

	// 5. Once the frankfurt source has a build, linking an oregon service to it
	//    with deploy: true deploys the service from that build.
	carrier := svc.linkedBuildSource(ctx, frankfurtGit.OwnerID, frankfurtGit.ID)
	carrier.Status.ActiveRevision = "rev-1"
	carrier.Status.Image = "registry.local/acme/mono@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	if err := svc.Client.Update(ctx, carrier); err != nil {
		t.Fatal(err)
	}
	deployed := 0
	svc.TriggerSourceDeploy = func(context.Context, string) (string, bool, error) {
		deployed++
		return "dep-cross-region", false, nil
	}
	res := graphql.Do(graphql.Params{Schema: sourceSwapSchema(t, svc), Context: ctx, RequestString: `mutation {
		linkBuildSource(serviceId: "existing-ore", buildSourceId: "` + frankfurtGit.ID + `", startCommand: "node server.js", deploy: true) {
			buildSourceId region latestDeployId
		}
	}`})
	if len(res.Errors) > 0 {
		t.Fatalf("linkBuildSource(deploy) of an oregon service to a built frankfurt source: %v", res.Errors)
	}
	got := res.Data.(map[string]any)["linkBuildSource"].(map[string]any)
	if got["buildSourceId"] != frankfurtGit.ID || got["region"] != "oregon" || got["latestDeployId"] != "dep-cross-region" || deployed != 1 {
		t.Fatalf("linkBuildSource(deploy) = %v deployed=%d, want the oregon service deployed from %s", got, deployed, frankfurtGit.ID)
	}
}

// w34-routine/017: Kubernetes CRD defaulting (+kubebuilder:default=main on
// spec.branch and +kubebuilder:default=auto on spec.builder) re-populates those
// fields on build-source-linked Apps after linkBuildSourceSpec clears them.
// Every read surface (apps.Service, REST, MCP, GraphQL) must omit/blank branch
// (and builder/dockerContext from the linked App's own spec) so reads never
// publish "branch": "main" that write verbs reject, while repo-backed services
// and git build source carriers still report their branch.
func TestBuildSourceLinkedServiceOmitsBranchAcrossSurfaces(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)
	svc.Metadata = resourcemeta.Config{DashboardBaseURL: "https://dashboard.bex.co"}

	applyCRDDefaults := func(obj client.Object) {
		app, ok := obj.(*appv1alpha1.App)
		if !ok {
			return
		}
		if app.Spec.Branch == "" {
			app.Spec.Branch = appv1alpha1.DefaultBranch
		}
		if app.Spec.Builder == "" {
			app.Spec.Builder = "auto"
		}
	}
	baseClient := svc.Client.(client.WithWatch)
	svc.Client = interceptor.NewClient(baseClient, interceptor.Funcs{
		Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
			applyCRDDefaults(obj)
			return c.Create(ctx, obj, opts...)
		},
		Update: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
			applyCRDDefaults(obj)
			return c.Update(ctx, obj, opts...)
		},
		Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
			if err := c.Patch(ctx, obj, patch, opts...); err != nil {
				return err
			}
			app, ok := obj.(*appv1alpha1.App)
			if !ok || (app.Spec.Branch != "" && app.Spec.Builder != "") {
				return nil
			}
			applyCRDDefaults(app)
			return c.Update(ctx, app)
		},
	})

	imgSrc, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		OwnerID: "tea-a", Name: "ImgSrc",
		Image: &BuildSourceImage{ImageURL: "docker.io/traefik/whoami:v1.10"},
	})
	if err != nil {
		t.Fatal(err)
	}
	gitSrc, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		OwnerID: "tea-a", Name: "GitSrc",
		Git: &BuildSourceGit{RepoURL: "https://github.com/acme/mono", Branch: "main", Runtime: "node", BuildCommand: "npm ci"},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Create a prebuilt-image web service (matching the QA repro), a service
	// created directly against the git build source, and a repo-backed control.
	if _, err := svc.Create(ctx, CreateRequest{
		OwnerID: "tea-a", Name: "img-linked", Type: appv1alpha1.TypeWebService,
		Runtime: "image", Image: "traefik/whoami:v1.10",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, CreateRequest{
		OwnerID: "tea-a", Name: "git-linked", Type: appv1alpha1.TypeWebService,
		BuildSourceID: gitSrc.ID, StartCommand: "node server.js",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, CreateRequest{
		OwnerID: "tea-a", Name: "repo-control", Type: appv1alpha1.TypeWebService,
		Repo: "https://github.com/acme/web", Branch: "main",
		Runtime: "node", BuildCommand: "npm ci", StartCommand: "node server.js",
	}); err != nil {
		t.Fatal(err)
	}

	// Wire MCP and link img-linked via link_service_to_build_source.
	server := mcp.NewServer(&mcp.Implementation{Name: "w34-017", Version: "0"}, nil)
	svc.RegisterMCP(server)
	t1, t2 := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, t1, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "w34-017", Version: "0"}, nil).Connect(context.Background(), t2, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	callMCP := func(tool string, args map[string]any, out any) {
		t.Helper()
		res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil || res.IsError || len(res.Content) == 0 {
			t.Fatalf("%s(%v) = %+v, err=%v", tool, args, res, err)
		}
		if err := json.Unmarshal([]byte(res.Content[0].(*mcp.TextContent).Text), out); err != nil {
			t.Fatalf("%s decode: %v", tool, err)
		}
	}

	var linkedMCP map[string]any
	callMCP("link_service_to_build_source", map[string]any{
		"serviceId": "img-linked", "buildSourceId": imgSrc.ID,
	}, &linkedMCP)
	if v, has := linkedMCP["branch"]; has {
		t.Errorf("MCP link_service_to_build_source returned branch=%v, want omitted", v)
	}

	// Confirm the stored App CRs actually hold the CRD defaults spec.branch="main"
	// and spec.builder="auto" so the test proves the read-side suppression.
	for _, name := range []string{"img-linked", "git-linked"} {
		a, err := svc.GetApp(ctx, core.RelCanView, name)
		if err != nil {
			t.Fatalf("GetApp(%s): %v", name, err)
		}
		if a.Spec.BuildSource == nil || a.Spec.Repo != "" || a.Spec.Image != "" {
			t.Fatalf("%s stored spec = %+v, want build-source link with empty repo/image", name, a.Spec)
		}
		if a.Spec.Branch != appv1alpha1.DefaultBranch || a.Spec.Builder != "auto" {
			t.Fatalf("%s stored CRD defaults = branch %q builder %q, want %q / auto", name, a.Spec.Branch, a.Spec.Builder, appv1alpha1.DefaultBranch)
		}
	}

	// 1. apps.Service Get and List.
	listed, err := svc.List(ctx, "tea-a")
	if err != nil {
		t.Fatal(err)
	}
	listedByName := map[string]AppView{}
	for _, v := range listed {
		listedByName[v.Name] = v
	}
	for _, name := range []string{"img-linked", "git-linked"} {
		got, err := svc.Get(ctx, name)
		if err != nil {
			t.Fatal(err)
		}
		for label, v := range map[string]AppView{"Get": got, "List": listedByName[name]} {
			if v.Branch != "" {
				t.Errorf("%s(%s).Branch = %q, want empty", label, name, v.Branch)
			}
			if v.Builder != "" || v.DockerContext != "" || v.RootDir != "" || v.DockerfilePath != "" {
				t.Errorf("%s(%s) build fields = builder %q ctx %q root %q df %q, want all empty",
					label, name, v.Builder, v.DockerContext, v.RootDir, v.DockerfilePath)
			}
		}
	}
	ctrlGet, err := svc.Get(ctx, "repo-control")
	if err != nil {
		t.Fatal(err)
	}
	if ctrlGet.Branch != "main" || listedByName["repo-control"].Branch != "main" {
		t.Errorf("repo-control Branch: Get=%q List=%q, want main", ctrlGet.Branch, listedByName["repo-control"].Branch)
	}
	// Git build source carrier itself keeps its branch.
	if gotGitSrc, err := svc.GetBuildSource(ctx, gitSrc.ID); err != nil || gotGitSrc.Git == nil || gotGitSrc.Git.Branch != "main" {
		t.Fatalf("GetBuildSource(%s) = %+v, err=%v; want git.branch=main", gitSrc.ID, gotGitSrc, err)
	}

	// 2. REST GET /v1/services/{id} and GET /v1/services.
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	restGet := func(path string) []byte {
		t.Helper()
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil).WithContext(ctx))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d %s", path, rec.Code, rec.Body.String())
		}
		return rec.Body.Bytes()
	}
	for _, name := range []string{"img-linked", "git-linked"} {
		var raw map[string]any
		if err := json.Unmarshal(restGet("/v1/services/"+name), &raw); err != nil {
			t.Fatal(err)
		}
		if v, has := raw["branch"]; has {
			t.Errorf("REST GET /v1/services/%s returned branch=%v, want omitted", name, v)
		}
	}
	var ctrlREST map[string]any
	if err := json.Unmarshal(restGet("/v1/services/repo-control"), &ctrlREST); err != nil {
		t.Fatal(err)
	}
	if ctrlREST["branch"] != "main" {
		t.Errorf("REST GET /v1/services/repo-control branch = %v, want main", ctrlREST["branch"])
	}
	var restList []struct {
		Service map[string]any `json:"service"`
	}
	if err := json.Unmarshal(restGet("/v1/services"), &restList); err != nil {
		t.Fatal(err)
	}
	for _, item := range restList {
		name, _ := item.Service["name"].(string)
		switch name {
		case "img-linked", "git-linked":
			if v, has := item.Service["branch"]; has {
				t.Errorf("REST list %s returned branch=%v, want omitted", name, v)
			}
		case "repo-control":
			if item.Service["branch"] != "main" {
				t.Errorf("REST list repo-control branch = %v, want main", item.Service["branch"])
			}
		}
	}

	// 3. MCP get_service and list_services.
	for _, name := range []string{"img-linked", "git-linked"} {
		var raw map[string]any
		callMCP("get_service", map[string]any{"serviceId": name}, &raw)
		if v, has := raw["branch"]; has {
			t.Errorf("MCP get_service(%s) returned branch=%v, want omitted", name, v)
		}
	}
	var ctrlMCP map[string]any
	callMCP("get_service", map[string]any{"serviceId": "repo-control"}, &ctrlMCP)
	if ctrlMCP["branch"] != "main" {
		t.Errorf("MCP get_service(repo-control) branch = %v, want main", ctrlMCP["branch"])
	}
	var mcpList []map[string]any
	callMCP("list_services", map[string]any{}, &mcpList)
	for _, item := range mcpList {
		name, _ := item["name"].(string)
		switch name {
		case "img-linked", "git-linked":
			if v, has := item["branch"]; has {
				t.Errorf("MCP list_services %s returned branch=%v, want omitted", name, v)
			}
		case "repo-control":
			if item["branch"] != "main" {
				t.Errorf("MCP list_services repo-control branch = %v, want main", item["branch"])
			}
		}
	}

	// 4. GraphQL service / server / services.
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	gqlDo := func(q string) map[string]any {
		t.Helper()
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: q})
		if res.HasErrors() {
			t.Fatalf("%s: %v", q, res.Errors)
		}
		return res.Data.(map[string]any)
	}
	for _, name := range []string{"img-linked", "git-linked"} {
		for _, field := range []string{"service", "server"} {
			got := gqlDo(`{ ` + field + `(id:"` + name + `") { id branch builder buildSourceId } }`)[field].(map[string]any)
			if got["branch"] != "" || got["builder"] != "" {
				t.Errorf("GraphQL %s(%s) = branch %q builder %q, want empty", field, name, got["branch"], got["builder"])
			}
		}
	}
	ctrlGQL := gqlDo(`{ service(id:"repo-control") { id branch } }`)["service"].(map[string]any)
	if ctrlGQL["branch"] != "main" {
		t.Errorf("GraphQL service(repo-control) branch = %v, want main", ctrlGQL["branch"])
	}
	gqlList := gqlDo(`{ services(ownerId:"tea-a") { name branch builder } }`)["services"].([]any)
	for _, raw := range gqlList {
		item := raw.(map[string]any)
		switch item["name"] {
		case "img-linked", "git-linked":
			if item["branch"] != "" || item["builder"] != "" {
				t.Errorf("GraphQL services %s = branch %q builder %q, want empty", item["name"], item["branch"], item["builder"])
			}
		case "repo-control":
			if item["branch"] != "main" {
				t.Errorf("GraphQL services repo-control branch = %v, want main", item["branch"])
			}
		}
	}

	// 5. Write-side consistency: PATCH /v1/services/{id} with branch:"main"
	// and Create with buildSourceId + branch:"main" remain refused with 400.
	for _, name := range []string{"img-linked", "git-linked"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPatch, "/v1/services/"+name, strings.NewReader(`{"branch":"main"}`)).WithContext(ctx))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("PATCH /v1/services/%s branch:main = %d %s, want 400", name, rec.Code, rec.Body.String())
		}
	}
	if _, err := svc.Create(ctx, CreateRequest{
		OwnerID: "tea-a", Name: "bds-with-branch", Type: appv1alpha1.TypeWebService,
		BuildSourceID: imgSrc.ID, Branch: "main", DryRun: true,
	}); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("Create(buildSourceId + branch:main) err = %v, want ErrBadRequest", err)
	}
}

// w34-routine/018: CreateBuildSource validates image.ownerId against the
// resolved acting workspace even when workspaceId/ownerId is omitted (default
// workspace on MCP/REST/GraphQL), and UpdateBuildSource validates image.ownerId
// against the build source's owner across MCP, REST, and GraphQL (both
// image→image updates and git→image switches).
func TestBuildSourceImageOwnerValidationAcrossSurfaces(t *testing.T) {
	const (
		wantErr   = "image.ownerId must be the build source's ownerId"
		wrongTeam = "tea-00000000000000000000"
	)

	svc, st, ctx := newBuildSourceService(t)

	// Wire REST, GraphQL, and two MCP sessions: default workspace (omitted
	// workspaceId, core.NamedWorkspace(ctx) == "") and explicit workspaceId.
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}

	connectMCP := func(serverCtx context.Context, name string) *mcp.ClientSession {
		t.Helper()
		server := mcp.NewServer(&mcp.Implementation{Name: name, Version: "0"}, nil)
		svc.RegisterMCP(server)
		t1, t2 := mcp.NewInMemoryTransports()
		if _, err := server.Connect(serverCtx, t1, nil); err != nil {
			t.Fatal(err)
		}
		session, err := mcp.NewClient(&mcp.Implementation{Name: name, Version: "0"}, nil).Connect(context.Background(), t2, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = session.Close() })
		return session
	}
	mcpDefault := connectMCP(ctx, "w34-018-default")
	mcpExplicit := connectMCP(core.WithWorkspace(ctx, "tea-a"), "w34-018-explicit")

	mcpText := func(res *mcp.CallToolResult) string {
		if res == nil || len(res.Content) == 0 {
			return ""
		}
		tc, ok := res.Content[0].(*mcp.TextContent)
		if !ok {
			return ""
		}
		return tc.Text
	}
	expectMCPErr := func(label string, sess *mcp.ClientSession, tool string, args map[string]any) {
		t.Helper()
		res, err := sess.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Fatalf("%s: unexpected transport error: %v", label, err)
		}
		text := mcpText(res)
		if !res.IsError || !strings.Contains(text, wantErr) {
			t.Errorf("%s: got isError=%v text=%q, want isError=true containing %q", label, res.IsError, text, wantErr)
		}
	}
	expectMCPOK := func(label string, sess *mcp.ClientSession, tool string, args map[string]any) BuildSourceView {
		t.Helper()
		res, err := sess.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil || res.IsError {
			t.Fatalf("%s: got isError=%v text=%q err=%v, want ok", label, res != nil && res.IsError, mcpText(res), err)
		}
		var out BuildSourceView
		if err := json.Unmarshal([]byte(mcpText(res)), &out); err != nil {
			t.Fatalf("%s decode: %v", label, err)
		}
		return out
	}

	// 1. Create with mismatched image.ownerId must fail everywhere and create nothing.
	beforeCreate := len(st.rows)
	expectMCPErr("MCP create omitted workspaceId", mcpDefault, "create_build_source", map[string]any{
		"name":  "bad-mcp-default",
		"image": map[string]any{"imageUrl": "docker.io/traefik/whoami:v1.10", "ownerId": wrongTeam},
	})
	expectMCPErr("MCP create explicit workspaceId", mcpExplicit, "create_build_source", map[string]any{
		"name":  "bad-mcp-explicit",
		"image": map[string]any{"imageUrl": "docker.io/traefik/whoami:v1.10", "ownerId": wrongTeam},
	})
	{
		rec := httptest.NewRecorder()
		body := `{"name":"bad-rest-no-owner","image":{"imageUrl":"docker.io/traefik/whoami:v1.10","ownerId":"` + wrongTeam + `"}}`
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/build-sources", strings.NewReader(body)).WithContext(ctx))
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), wantErr) {
			t.Errorf("REST POST omitted ownerId = %d %s, want 400 containing %q", rec.Code, rec.Body.String(), wantErr)
		}
	}
	{
		res := graphql.Do(graphql.Params{
			Schema: schema, Context: ctx,
			RequestString: `mutation($img:BuildSourceImageInput){ createBuildSource(ownerId:"",name:"bad-gql-empty-owner",image:$img){ id } }`,
			VariableValues: map[string]any{
				"img": map[string]any{"imageUrl": "docker.io/traefik/whoami:v1.10", "ownerId": wrongTeam},
			},
		})
		if !res.HasErrors() || !strings.Contains(res.Errors[0].Message, wantErr) {
			t.Errorf("GraphQL createBuildSource empty ownerId = errors %v data %v, want error containing %q", res.Errors, res.Data, wantErr)
		}
	}
	if len(st.rows) != beforeCreate {
		t.Fatalf("refused creates wrote %d carrier row(s), want 0", len(st.rows)-beforeCreate)
	}

	// Positive create controls: matching or omitted image.ownerId succeeds when workspaceId is omitted.
	imgSrc := expectMCPOK("MCP create matching image.ownerId", mcpDefault, "create_build_source", map[string]any{
		"name":  "ok-mcp-matching",
		"image": map[string]any{"imageUrl": "docker.io/traefik/whoami:v1.10", "ownerId": "tea-a"},
	})
	if imgSrc.OwnerID != "tea-a" || imgSrc.Image == nil || imgSrc.Image.ImageURL != "docker.io/traefik/whoami:v1.10" {
		t.Fatalf("matching create = %+v", imgSrc)
	}
	omittedSrc := expectMCPOK("MCP create omitted image.ownerId", mcpDefault, "create_build_source", map[string]any{
		"name":  "ok-mcp-omitted",
		"image": map[string]any{"imageUrl": "docker.io/traefik/whoami:v1.10"},
	})
	if omittedSrc.OwnerID != "tea-a" || omittedSrc.Image == nil {
		t.Fatalf("omitted image.ownerId create = %+v", omittedSrc)
	}

	// Seed a git-backed build source for git→image switch tests.
	gitSrc, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		OwnerID: "tea-a", Name: "git-src",
		Git: &BuildSourceGit{RepoURL: "https://github.com/acme/mono", Branch: "main", Runtime: "node", BuildCommand: "npm ci"},
	})
	if err != nil {
		t.Fatal(err)
	}

	// 2. Update with mismatched image.ownerId must fail across MCP, REST, and GraphQL
	//    for both image→image updates (including same-URL / owner-only patches) and git→image switches.
	for _, tc := range []struct {
		label string
		id    string
		img   map[string]any
	}{
		{"image->image new URL", imgSrc.ID, map[string]any{"imageUrl": "docker.io/traefik/whoami:v1.11", "ownerId": wrongTeam}},
		{"image->image same URL", imgSrc.ID, map[string]any{"imageUrl": "docker.io/traefik/whoami:v1.10", "ownerId": wrongTeam}},
		{"image->image ownerId only", imgSrc.ID, map[string]any{"ownerId": wrongTeam}},
		{"git->image switch", gitSrc.ID, map[string]any{"imageUrl": "docker.io/traefik/whoami:v1.11", "ownerId": wrongTeam}},
	} {
		// MCP
		expectMCPErr("MCP update "+tc.label, mcpExplicit, "update_build_source", map[string]any{
			"buildSourceId": tc.id,
			"image":         tc.img,
		})
		// REST
		payload, err := json.Marshal(map[string]any{"image": tc.img})
		if err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPatch, "/v1/build-sources/"+tc.id, strings.NewReader(string(payload))).WithContext(ctx))
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), wantErr) {
			t.Errorf("REST PATCH %s = %d %s, want 400 containing %q", tc.label, rec.Code, rec.Body.String(), wantErr)
		}
		// GraphQL
		res := graphql.Do(graphql.Params{
			Schema: schema, Context: ctx,
			RequestString: `mutation($id:String!,$img:BuildSourceImageInput){ updateBuildSource(id:$id,image:$img){ id image { ownerId imageUrl } } }`,
			VariableValues: map[string]any{
				"id":  tc.id,
				"img": tc.img,
			},
		})
		if !res.HasErrors() || !strings.Contains(res.Errors[0].Message, wantErr) {
			t.Errorf("GraphQL updateBuildSource %s = errors %v data %v, want error containing %q", tc.label, res.Errors, res.Data, wantErr)
		}
	}

	// Confirm nothing was mutated by any rejected update.
	if got, err := svc.GetBuildSource(ctx, imgSrc.ID); err != nil || got.Image == nil || got.Image.ImageURL != "docker.io/traefik/whoami:v1.10" {
		t.Fatalf("imgSrc after refused updates = %+v, err=%v", got, err)
	}
	if got, err := svc.GetBuildSource(ctx, gitSrc.ID); err != nil || got.Git == nil || got.Image != nil {
		t.Fatalf("gitSrc after refused updates = %+v, err=%v", got, err)
	}

	// 3. Positive update controls: matching or omitted image.ownerId still succeeds
	//    across MCP, REST, and GraphQL (including git→image switch).
	updatedMCP := expectMCPOK("MCP update matching ownerId", mcpExplicit, "update_build_source", map[string]any{
		"buildSourceId": imgSrc.ID,
		"image":         map[string]any{"imageUrl": "docker.io/traefik/whoami:v1.11", "ownerId": "tea-a"},
	})
	if updatedMCP.Image == nil || updatedMCP.Image.ImageURL != "docker.io/traefik/whoami:v1.11" {
		t.Fatalf("MCP matching update = %+v", updatedMCP)
	}
	{
		rec := httptest.NewRecorder()
		body := `{"image":{"imageUrl":"docker.io/traefik/whoami:v1.12"}}`
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPatch, "/v1/build-sources/"+imgSrc.ID, strings.NewReader(body)).WithContext(ctx))
		if rec.Code != http.StatusOK {
			t.Fatalf("REST PATCH omitted ownerId = %d %s, want 200", rec.Code, rec.Body.String())
		}
	}
	{
		res := graphql.Do(graphql.Params{
			Schema: schema, Context: ctx,
			RequestString: `mutation($id:String!,$img:BuildSourceImageInput){ updateBuildSource(id:$id,image:$img){ id image { ownerId imageUrl } git { repoUrl } } }`,
			VariableValues: map[string]any{
				"id":  gitSrc.ID,
				"img": map[string]any{"imageUrl": "docker.io/traefik/whoami:v1.12", "ownerId": "tea-a"},
			},
		})
		if res.HasErrors() {
			t.Fatalf("GraphQL git->image matching ownerId errors = %v", res.Errors)
		}
		got := res.Data.(map[string]any)["updateBuildSource"].(map[string]any)
		img := got["image"].(map[string]any)
		if img["imageUrl"] != "docker.io/traefik/whoami:v1.12" || img["ownerId"] != "tea-a" || got["git"] != nil {
			t.Fatalf("GraphQL git->image = %+v", got)
		}
	}
}

// w36/m834 t004: buildSourceLatestBuild classifies the latest build from row
// provenance rather than current Spec, so switching git -> image never masks a
// failed/canceled Git build as succeeded, and switching image -> git keeps a
// historical image build succeeded.
func TestBuildSourceLatestBuildUsesRowProvenance(t *testing.T) {
	depID := ids.New(ids.Deploy)
	imgCarrier := &appv1alpha1.App{Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeBuildSource, Image: "nginx:1.27"}}
	gitCarrier := &appv1alpha1.App{Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeBuildSource, Repo: "https://github.com/acme/web", Runtime: "node"}}

	for _, tc := range []struct {
		name    string
		carrier *appv1alpha1.App
		row     store.Deploy
		want    string
	}{
		{
			name:    "failed git build after git->image switch stays failed",
			carrier: imgCarrier,
			row:     store.Deploy{ID: depID, Repo: "https://github.com/acme/web", Runtime: "node", Status: store.DeployBuildFailed},
			want:    store.BuildRunFailed,
		},
		{
			name:    "canceled git build after git->image switch stays canceled",
			carrier: imgCarrier,
			row:     store.Deploy{ID: depID, Commit: "deadbeef", Status: store.DeployCanceled},
			want:    store.BuildRunCanceled,
		},
		{
			name:    "historical image build after image->git switch stays succeeded",
			carrier: gitCarrier,
			row:     store.Deploy{ID: depID, Image: "docker.io/traefik/whoami:v1.10", Status: store.DeployCreated},
			want:    store.BuildRunSucceeded,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := buildSourceLatestBuild(tc.carrier, tc.row)
			if got == nil || got.Status != tc.want {
				t.Fatalf("buildSourceLatestBuild = %+v, want status %q", got, tc.want)
			}
		})
	}
}

// w36/m834 t005: LinkBuildSource clears stale AnnotationGitHubRepoID and
// <app>-clone Secrets and reconciles spec.PortMode + Store.SetAppPort for
// native, Docker, and image build sources.
func TestLinkBuildSourceClearsGitHubRepoIDCloneSecretAndReconcilesPortMode(t *testing.T) {
	svc, rec, ctx := newBuildSourceService(t)

	imgSrc, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		Name: "img-src", Image: &BuildSourceImage{ImageURL: "docker.io/traefik/whoami:v1.10"},
	})
	if err != nil {
		t.Fatal(err)
	}
	dockerSrc, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		Name: "docker-src", Git: &BuildSourceGit{RepoURL: "https://github.com/acme/docker", Branch: "main", Runtime: "docker"},
	})
	if err != nil {
		t.Fatal(err)
	}
	nativeSrc, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		Name: "native-src", Git: &BuildSourceGit{RepoURL: "https://github.com/acme/node", Branch: "main", Runtime: "node", BuildCommand: "yarn"},
	})
	if err != nil {
		t.Fatal(err)
	}

	// 1. Native repo-backed web service with GitHub repo ID + clone Secret -> linked to image build source.
	created, err := svc.Create(ctx, CreateRequest{
		OwnerID: "tea-a", Name: "web-native", Repo: "https://github.com/acme/private",
		Runtime: "node", BuildCommand: "npm ci", StartCommand: "node server.js",
	})
	if err != nil {
		t.Fatal(err)
	}
	web, err := svc.GetApp(ctx, core.RelCanView, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	core.SetGitHubRepoID(web, 12345)
	web.Spec.CloneSecret = web.Name + "-clone"
	if err := svc.Client.Update(ctx, web); err != nil {
		t.Fatal(err)
	}
	cloneSec := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: web.Namespace, Name: web.Name + "-clone"}, Data: map[string][]byte{"token": []byte("tok")}}
	if err := svc.Client.Create(ctx, cloneSec); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.LinkBuildSource(ctx, created.ID, imgSrc.ID, nil, false); err != nil {
		t.Fatalf("LinkBuildSource(native -> image): %v", err)
	}
	if err := svc.Client.Get(ctx, client.ObjectKey{Namespace: web.Namespace, Name: web.Name}, web); err != nil {
		t.Fatal(err)
	}
	if got := core.GitHubRepoID(web); got != 0 {
		t.Fatalf("GitHubRepoID after link = %d, want 0", got)
	}
	if web.Spec.CloneSecret != "" {
		t.Fatalf("Spec.CloneSecret after link = %q, want empty", web.Spec.CloneSecret)
	}
	if err := svc.Client.Get(ctx, client.ObjectKey{Namespace: web.Namespace, Name: web.Name + "-clone"}, &corev1.Secret{}); !apierrors.IsNotFound(err) {
		t.Fatalf("stale clone Secret still exists after link: err=%v", err)
	}
	if web.Spec.PortMode != appv1alpha1.PortModeWebImageV1 {
		t.Fatalf("PortMode after native -> image build source = %q, want %q", web.Spec.PortMode, appv1alpha1.PortModeWebImageV1)
	}
	if len(rec.portCalls) == 0 || rec.portCalls[len(rec.portCalls)-1].mode != appv1alpha1.PortModeWebImageV1 {
		t.Fatalf("SetAppPort calls = %+v, want last mode %q", rec.portCalls, appv1alpha1.PortModeWebImageV1)
	}

	// 2. Link the now image-mode web service (simulating discovered port 80) to a native build source.
	web.Spec.Port = 80
	if err := svc.Client.Update(ctx, web); err != nil {
		t.Fatal(err)
	}
	startCmd := "node app.js"
	if _, err := svc.LinkBuildSource(ctx, created.ID, nativeSrc.ID, &startCmd, false); err != nil {
		t.Fatalf("LinkBuildSource(image -> native): %v", err)
	}
	if err := svc.Client.Get(ctx, client.ObjectKey{Namespace: web.Namespace, Name: web.Name}, web); err != nil {
		t.Fatal(err)
	}
	if web.Spec.PortMode != "" || web.Spec.Port != appv1alpha1.DefaultPort {
		t.Fatalf("after image -> native build source: port=%d mode=%q, want %d and empty", web.Spec.Port, web.Spec.PortMode, appv1alpha1.DefaultPort)
	}
	lastPort := rec.portCalls[len(rec.portCalls)-1]
	if lastPort.port != appv1alpha1.DefaultPort || lastPort.mode != "" {
		t.Fatalf("SetAppPort(image -> native) = %+v, want port=%d mode=\"\"", lastPort, appv1alpha1.DefaultPort)
	}

	// 3. Native web service with explicit custom port 8080 linked to Docker build source -> configured image port mode.
	customWeb, err := svc.Create(ctx, CreateRequest{
		OwnerID: "tea-a", Name: "web-custom", Repo: "https://github.com/acme/custom",
		Runtime: "node", BuildCommand: "npm ci", StartCommand: "node server.js", Port: 8080,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.LinkBuildSource(ctx, customWeb.ID, dockerSrc.ID, nil, false); err != nil {
		t.Fatalf("LinkBuildSource(custom port -> docker): %v", err)
	}
	customCR, err := svc.GetApp(ctx, core.RelCanView, customWeb.ID)
	if err != nil {
		t.Fatal(err)
	}
	if customCR.Spec.Port != 8080 || customCR.Spec.PortMode != appv1alpha1.PortModeWebImageConfiguredV1 {
		t.Fatalf("custom port -> docker: port=%d mode=%q, want 8080/%q", customCR.Spec.Port, customCR.Spec.PortMode, appv1alpha1.PortModeWebImageConfiguredV1)
	}

	// 4. Native private service linked to image build source -> PortModeImageV1.
	priv, err := svc.Create(ctx, CreateRequest{
		OwnerID: "tea-a", Name: "priv-native", Type: appv1alpha1.TypePrivateService, Repo: "https://github.com/acme/priv",
		Runtime: "node", BuildCommand: "npm ci", StartCommand: "node priv.js", Plan: "starter",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.LinkBuildSource(ctx, priv.ID, imgSrc.ID, nil, false); err != nil {
		t.Fatalf("LinkBuildSource(private native -> image): %v", err)
	}
	privCR, err := svc.GetApp(ctx, core.RelCanView, priv.ID)
	if err != nil {
		t.Fatal(err)
	}
	if privCR.Spec.PortMode != appv1alpha1.PortModeImageV1 {
		t.Fatalf("private native -> image: mode=%q, want %q", privCR.Spec.PortMode, appv1alpha1.PortModeImageV1)
	}
}

// w36/m834 t005: Blueprint build-source link transitions clear stale
// AnnotationGitHubRepoID and <app>-clone Secrets and reconcile spec.PortMode.
func TestBlueprintBuildSourceLinkClearsGitHubRepoIDCloneSecretAndReconcilesPortMode(t *testing.T) {
	svc, rec, ctx := newBuildSourceService(t)

	imgSrc, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		Name: "bp-img-src", Image: &BuildSourceImage{ImageURL: "docker.io/traefik/whoami:v1.10"},
	})
	if err != nil {
		t.Fatal(err)
	}
	created, err := svc.Create(ctx, CreateRequest{
		OwnerID: "tea-a", Name: "bp-web", Repo: "https://github.com/acme/private",
		Runtime: "node", BuildCommand: "npm ci", StartCommand: "node server.js",
	})
	if err != nil {
		t.Fatal(err)
	}
	existing, err := svc.GetApp(ctx, core.RelCanView, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	core.SetGitHubRepoID(existing, 54321)
	existing.Spec.CloneSecret = existing.Name + "-clone"
	if err := svc.Client.Update(ctx, existing); err != nil {
		t.Fatal(err)
	}
	cloneSec := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: existing.Namespace, Name: existing.Name + "-clone"}, Data: map[string][]byte{"token": []byte("tok")}}
	if err := svc.Client.Create(ctx, cloneSec); err != nil {
		t.Fatal(err)
	}

	// Build final spec matching Blueprint linking existing to imgSrc.
	_, carrier, err := svc.buildSourceApp(ctx, core.RelCanView, imgSrc.ID)
	if err != nil {
		t.Fatal(err)
	}
	final := existing.DeepCopy()
	linkBuildSourceSpec(&final.Spec, appv1alpha1.BuildSourceLink{
		Name:  carrier.Name,
		Image: "docker.io/traefik/whoami:v1.10",
	})
	final.Spec.StartCommand = ""

	if _, err := svc.patchChangedStackService(ctx, CreateRequest{Name: created.Name}, existing, final, stackChanges{}); err != nil {
		t.Fatalf("patchChangedStackService(repo -> buildSource): %v", err)
	}
	var after appv1alpha1.App
	if err := svc.Client.Get(ctx, client.ObjectKey{Namespace: existing.Namespace, Name: existing.Name}, &after); err != nil {
		t.Fatal(err)
	}
	if got := core.GitHubRepoID(&after); got != 0 {
		t.Fatalf("Blueprint link GitHubRepoID = %d, want 0", got)
	}
	if after.Spec.CloneSecret != "" {
		t.Fatalf("Blueprint link Spec.CloneSecret = %q, want empty", after.Spec.CloneSecret)
	}
	if err := svc.Client.Get(ctx, client.ObjectKey{Namespace: existing.Namespace, Name: existing.Name + "-clone"}, &corev1.Secret{}); !apierrors.IsNotFound(err) {
		t.Fatalf("Blueprint link left stale clone Secret: err=%v", err)
	}
	if after.Spec.PortMode != appv1alpha1.PortModeWebImageV1 {
		t.Fatalf("Blueprint link PortMode = %q, want %q", after.Spec.PortMode, appv1alpha1.PortModeWebImageV1)
	}
	if len(rec.portCalls) == 0 || rec.portCalls[len(rec.portCalls)-1].mode != appv1alpha1.PortModeWebImageV1 {
		t.Fatalf("Blueprint link SetAppPort calls = %+v, want last mode %q", rec.portCalls, appv1alpha1.PortModeWebImageV1)
	}
}

// w2/m914: Render's link-services-to-build-source refuses the whole batch
// when the build source would pass 150 linked services. Each distinct
// requested id not already linked counts; one already linked does not.
func TestCheckBuildSourceLinksCountsTheBatch(t *testing.T) {
	svc, st, ctx := newBuildSourceService(t)
	source, err := svc.CreateBuildSource(ctx, monorepoSource)
	if err != nil {
		t.Fatal(err)
	}
	_, carrier, err := svc.buildSourceApp(ctx, core.RelCanView, source.ID)
	if err != nil {
		t.Fatal(err)
	}
	seed := func(n int) {
		links := make([]store.App, n)
		for i := range links {
			links[i] = store.App{ID: fmt.Sprintf("srv-linked-%03d", i)}
		}
		st.links[source.ID] = links
	}
	check := svc.BuildSourceLinksCheck()
	for _, tc := range []struct {
		name    string
		linked  int
		ids     []string
		refused bool
	}{
		{"148 and two new", 148, []string{"srv-new-1", "srv-new-2"}, false},
		{"149 and two new", 149, []string{"srv-new-1", "srv-new-2"}, true},
		{"149, one new and one already linked", 149, []string{"srv-new-1", "srv-linked-000"}, false},
		{"150 and only already linked", 150, []string{"srv-linked-000", "srv-linked-149"}, false},
	} {
		seed(tc.linked)
		linked, err := check(ctx, carrier, tc.ids)
		if tc.refused {
			var ce *core.CodedError
			if !errors.As(err, &ce) || ce.Code != BuildSourceLinkedServicesLimitCode || linked != nil {
				t.Errorf("%s: %v, %v; want %s", tc.name, linked, err, BuildSourceLinkedServicesLimitCode)
			}
			continue
		}
		if err != nil || len(linked) != tc.linked || !linked["srv-linked-000"] {
			t.Errorf("%s: %d linked, %v; want the %d already linked", tc.name, len(linked), err, tc.linked)
		}
	}
}

// w36/m838 t001: Render caps a Build Source at 150 linked services across
// LinkBuildSource (REST/GraphQL/MCP), CreateBuildSource, Service.Create, and
// Blueprint validation/sync; re-linking an already-linked service stays allowed.
func TestBuildSourceLinkedServicesLimit(t *testing.T) {
	makeSvcApp := func(id, name, start string) *appv1alpha1.App {
		return &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{
				Namespace: "default",
				Name:      "tea-a-" + name,
				Labels: map[string]string{
					core.LabelTenant:      "tea-a",
					core.LabelAppID:       id,
					core.LabelServiceName: name,
				},
			},
			Spec: appv1alpha1.AppSpec{
				Type:         appv1alpha1.TypeWebService,
				Repo:         "https://github.com/acme/mono",
				Branch:       "main",
				Runtime:      "node",
				BuildCommand: "npm ci",
				StartCommand: start,
				Expose:       true,
				Port:         10000,
			},
		}
	}
	svc, st, ctx := newBuildSourceService(t,
		makeSvcApp("srv-150", "svc-150", "node a.js"),
		makeSvcApp("srv-151", "svc-151", "node b.js"),
	)

	source, err := svc.CreateBuildSource(ctx, monorepoSource)
	if err != nil {
		t.Fatal(err)
	}
	svc150 := AppView{ID: "srv-150", Name: "svc-150"}
	svc151 := AppView{ID: "srv-151", Name: "svc-151"}

	// Seed 149 already-linked services on the source.
	existingLinks := make([]store.App, MaxBuildSourceLinkedServices-1)
	for i := range existingLinks {
		existingLinks[i] = store.App{ID: fmt.Sprintf("srv-existing-%03d", i), Name: fmt.Sprintf("existing-%03d", i)}
	}
	st.links[source.ID] = existingLinks

	// Linking the 150th service succeeds.
	if _, err := svc.LinkBuildSource(ctx, svc150.ID, source.ID, strPtr("node a.js"), false); err != nil {
		t.Fatalf("linking 150th service: %v", err)
	}
	st.links[source.ID] = append(st.links[source.ID], store.App{ID: svc150.ID, Name: svc150.Name})

	// Re-linking an already-linked service (e.g. startCommand edit) stays allowed at 150.
	if _, err := svc.LinkBuildSource(ctx, svc150.ID, source.ID, strPtr("node a-updated.js"), false); err != nil {
		t.Fatalf("re-linking already-linked service at 150: %v", err)
	}

	assertLimitErr := func(t *testing.T, label string, err error) {
		t.Helper()
		if !errors.Is(err, core.ErrBadRequest) {
			t.Fatalf("%s: err = %v, want core.ErrBadRequest", label, err)
		}
		var ce *core.CodedError
		if !errors.As(err, &ce) || ce.Code != BuildSourceLinkedServicesLimitCode {
			t.Fatalf("%s: coded err = %v, want %s", label, err, BuildSourceLinkedServicesLimitCode)
		}
		if !strings.Contains(err.Error(), "A Build Source can have at most 150 linked services.") {
			t.Fatalf("%s: message = %q, want Render 150-service cap message", label, err.Error())
		}
	}

	// Linking a 151st distinct service is refused with 400.
	_, err = svc.LinkBuildSource(ctx, svc151.ID, source.ID, strPtr("node b.js"), false)
	assertLimitErr(t, "LinkBuildSource 151st", err)

	// Creating a new service linked to the 150-service Build Source is refused with 400.
	_, err = svc.Create(ctx, CreateRequest{
		OwnerID: "tea-a", Name: "svc-create-151", BuildSourceID: source.ID, StartCommand: "node c.js",
	})
	assertLimitErr(t, "Create with BuildSourceID 151st", err)

	// REST PATCH /v1/services/{id} returns 400 with the cap message.
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPatch, "/v1/services/"+svc151.ID,
		strings.NewReader(`{"buildSourceId":"`+source.ID+`","serviceDetails":{"envSpecificDetails":{"startCommand":"node b.js"}}}`)).WithContext(ctx)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "A Build Source can have at most 150 linked services.") {
		t.Fatalf("REST PATCH 151st = %d %s, want 400 with 150-service cap message", rec.Code, rec.Body.String())
	}

	// GraphQL linkBuildSource returns the 150-service cap error.
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{
		Schema:        schema,
		Context:       ctx,
		RequestString: `mutation { linkBuildSource(serviceId: "` + svc151.ID + `", buildSourceId: "` + source.ID + `", startCommand: "node b.js") { id } }`,
	})
	if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, "A Build Source can have at most 150 linked services.") {
		t.Fatalf("GraphQL linkBuildSource 151st errors = %v, want 150-service cap error", res.Errors)
	}

	// MCP link_service_to_build_source returns the 150-service cap error.
	mcpSrv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(mcpSrv)
	t1, t2 := mcp.NewInMemoryTransports()
	if _, err := mcpSrv.Connect(ctx, t1, nil); err != nil {
		t.Fatal(err)
	}
	mcpClient := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "0"}, nil)
	mcpSession, err := mcpClient.Connect(context.Background(), t2, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = mcpSession.Close() }()
	toolRes, err := mcpSession.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "link_service_to_build_source",
		Arguments: map[string]any{
			"serviceId":     svc151.ID,
			"buildSourceId": source.ID,
			"startCommand":  "node b.js",
		},
	})
	if err != nil {
		t.Fatalf("MCP CallTool transport error: %v", err)
	}
	if !toolRes.IsError || len(toolRes.Content) == 0 || !strings.Contains(toolRes.Content[0].(*mcp.TextContent).Text, "A Build Source can have at most 150 linked services.") {
		t.Fatalf("MCP link_service_to_build_source 151st = isError:%v content:%+v, want 150-service cap error", toolRes.IsError, toolRes.Content)
	}

	// CreateBuildSource with 151 serviceIds is refused with 400 before creating a carrier.
	tooManyIDs := make([]string, MaxBuildSourceLinkedServices+1)
	for i := range tooManyIDs {
		tooManyIDs[i] = fmt.Sprintf("srv-many-%03d", i)
	}
	req151 := monorepoSource
	req151.Name = "TooMany"
	req151.ServiceIDs = tooManyIDs
	_, err = svc.CreateBuildSource(ctx, req151)
	assertLimitErr(t, "CreateBuildSource 151 serviceIds", err)

	// Blueprint validation refuses adding a 151st service to an existing Build Source
	// and refuses declaring 151 services for a new Build Source.
	manifest151Existing := "services:\n  - type: web\n    name: bp-extra\n    buildSource: Mono\n    startCommand: node extra.js\n"
	vExisting, err := svc.ValidateBlueprint(ctx, "tea-a", manifest151Existing, "")
	if err != nil {
		t.Fatalf("ValidateBlueprint(existing at 150): %v", err)
	}
	if vExisting.Valid || len(vExisting.Errors) == 0 || vExisting.Errors[0].Code != BuildSourceLinkedServicesLimitCode {
		t.Fatalf("Blueprint ValidateBlueprint 151st on existing source = %+v, want invalid with %s", vExisting, BuildSourceLinkedServicesLimitCode)
	}
	var b strings.Builder
	b.WriteString("buildSources:\n  - name: huge-source\n    git:\n      repo: https://github.com/acme/mono\n      runtime: node\nservices:\n")
	for i := range MaxBuildSourceLinkedServices + 1 {
		fmt.Fprintf(&b, "  - type: web\n    name: huge-svc-%03d\n    buildSource: huge-source\n    startCommand: node index.js\n", i)
	}
	vNew, err := svc.ValidateBlueprint(ctx, "tea-a", b.String(), "")
	if err != nil {
		t.Fatalf("ValidateBlueprint(new 151): %v", err)
	}
	if vNew.Valid || len(vNew.Errors) == 0 || vNew.Errors[0].Code != BuildSourceLinkedServicesLimitCode {
		t.Fatalf("Blueprint ValidateBlueprint 151 on new source = %+v, want invalid with %s", vNew, BuildSourceLinkedServicesLimitCode)
	}

	// Blueprint re-syncing an already-linked service at 150 stays valid, and
	// swapping out an already-linked service while linking a new one keeps the net count at 150.
	manifestResyncAtCap := "services:\n  - type: web\n    name: svc-150\n    buildSource: Mono\n    startCommand: node a.js\n"
	vResync, err := svc.ValidateBlueprint(ctx, "tea-a", manifestResyncAtCap, "")
	if err != nil || !vResync.Valid {
		t.Fatalf("Blueprint ValidateBlueprint resync already-linked at 150 = %+v, err=%v; want valid", vResync, err)
	}
	manifestSwapAtCap := "services:\n  - type: web\n    name: svc-150\n    runtime: node\n    repo: https://github.com/acme/mono\n    buildCommand: npm ci\n    startCommand: node a.js\n  - type: web\n    name: bp-replacement\n    buildSource: Mono\n    startCommand: node replacement.js\n"
	vSwap, err := svc.ValidateBlueprint(ctx, "tea-a", manifestSwapAtCap, "")
	if err != nil || !vSwap.Valid {
		t.Fatalf("Blueprint ValidateBlueprint swap 1-out 1-in at 150 = %+v, err=%v; want valid", vSwap, err)
	}
}

// w36/m838: the 150-service ceiling counts one linked set however the caller
// spells the build source id. The carrier's object name resolves to the same
// carrier as its public id, so a link through it must land in the same
// canonical row spelling the dashboard listing, the delete guard and the
// Blueprint validator read — and must meet the same ceiling.
func TestBuildSourceLinkedServicesLimitCanonicalSpelling(t *testing.T) {
	makeSvcApp := func(id, name string) *appv1alpha1.App {
		return &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{
				Namespace: "default",
				Name:      "tea-a-" + name,
				Labels: map[string]string{
					core.LabelTenant:      "tea-a",
					core.LabelAppID:       id,
					core.LabelServiceName: name,
				},
			},
			Spec: appv1alpha1.AppSpec{
				Type:         appv1alpha1.TypeWebService,
				Repo:         "https://github.com/acme/mono",
				Branch:       "main",
				Runtime:      "node",
				BuildCommand: "npm ci",
				StartCommand: "node index.js",
				Expose:       true,
				Port:         10000,
			},
		}
	}
	svc, st, ctx := newBuildSourceService(t,
		makeSvcApp("srv-spelled-150", "svc-spelled-150"),
		makeSvcApp("srv-spelled-151", "svc-spelled-151"),
	)

	source, err := svc.CreateBuildSource(ctx, monorepoSource)
	if err != nil {
		t.Fatal(err)
	}
	_, carrier, err := svc.buildSourceApp(ctx, core.RelCanView, source.ID)
	if err != nil {
		t.Fatal(err)
	}
	objectName := carrier.Name
	if objectName == "" || objectName == source.ID {
		t.Fatalf("carrier object name = %q, want a distinct spelling of %q", objectName, source.ID)
	}

	// Linking through the object-name spelling succeeds under the cap.
	if _, err := svc.LinkBuildSource(ctx, "srv-spelled-150", objectName, strPtr("node index.js"), false); err != nil {
		t.Fatalf("linking through the object-name spelling: %v", err)
	}

	// A managed create linked through the object-name spelling must record
	// the canonical id, so every reader counts the same linked set.
	managed, err := svc.Create(ctx, CreateRequest{
		OwnerID: "tea-a", Name: "svc-spelled-managed", Repo: "https://github.com/acme/mono",
		Runtime: "node", BuildCommand: "npm ci", StartCommand: "node index.js",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.LinkBuildSource(ctx, managed.ID, objectName, strPtr("node index.js"), false); err != nil {
		t.Fatalf("linking a managed service through the object-name spelling: %v", err)
	}
	if len(st.linked) == 0 {
		t.Fatalf("linking through the object-name spelling wrote no row link")
	}
	if got, want := st.linked[len(st.linked)-1], managed.ID+"→"+source.ID; got != want {
		t.Fatalf("row link = %q, want %q: the write must use the canonical build source id", got, want)
	}

	// Fill the carrier to its ceiling as canonical readers see it: the
	// spelled link above plus 149 seeded rows.
	st.links[source.ID] = []store.App{{ID: "srv-spelled-150", Name: "svc-spelled-150"}}
	for i := 0; i < MaxBuildSourceLinkedServices-1; i++ {
		st.links[source.ID] = append(st.links[source.ID], store.App{ID: fmt.Sprintf("srv-seed-%03d", i), Name: fmt.Sprintf("seed-%03d", i)})
	}

	// A 151st link through the object-name spelling meets the same ceiling.
	_, err = svc.LinkBuildSource(ctx, "srv-spelled-151", objectName, strPtr("node index.js"), false)
	if !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("LinkBuildSource 151st through object-name spelling err = %v, want core.ErrBadRequest", err)
	}
	var ce *core.CodedError
	if !errors.As(err, &ce) || ce.Code != BuildSourceLinkedServicesLimitCode {
		t.Fatalf("LinkBuildSource 151st through object-name spelling coded err = %v, want %s", err, BuildSourceLinkedServicesLimitCode)
	}

	// The delete guard sees the same linked set through either spelling.
	err = svc.DeleteBuildSource(ctx, objectName)
	if !errors.Is(err, core.ErrConflict) {
		t.Fatalf("DeleteBuildSource through object-name spelling err = %v, want core.ErrConflict", err)
	}
	var de *core.CodedError
	if !errors.As(err, &de) || de.Code != "BUILD_SOURCE_LINKED" {
		t.Fatalf("DeleteBuildSource through object-name spelling coded err = %v, want BUILD_SOURCE_LINKED", err)
	}
}

// w33/m973 t002: a Docker build source with a build context switches to a
// native runtime on every surface without resending dockerContext: "", and
// keeps no Docker settings. Render: dockerContext is "Only valid for the
// docker runtime" and dockerfilePath "Only applicable when runtime is
// 'docker'", so one the caller sends beside a native runtime is refused
// (w34-routine/568).
func TestABuildSourceSwitchedOffDockerDropsItsDockerSettings(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	schema := gqlSchema(t, svc)
	cli := m836MCPClient(t, ctx, svc)
	seed := func(name string) BuildSourceView {
		t.Helper()
		v, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{OwnerID: "tea-a", Name: name, Git: &BuildSourceGit{
			RepoURL: "https://github.com/acme/mono", Branch: "main", Runtime: "docker",
			DockerfilePath: "examples/hello/Dockerfile", DockerContext: "examples/hello",
		}})
		if err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
		return v
	}

	surfaces := []struct {
		name string
		// update sends git and reports the refusal, or "" when accepted.
		update func(id string, git map[string]any) string
	}{
		{"REST PATCH", func(id string, git map[string]any) string {
			body, _ := json.Marshal(map[string]any{"git": git})
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPatch, "/v1/build-sources/"+id, strings.NewReader(string(body))).WithContext(ctx))
			if rec.Code != http.StatusOK {
				return rec.Body.String()
			}
			return ""
		}},
		{"GraphQL updateBuildSource", func(id string, git map[string]any) string {
			res := graphql.Do(graphql.Params{Schema: schema, Context: ctx,
				RequestString:  `mutation($id: String!, $git: BuildSourceGitInput) { updateBuildSource(id: $id, git: $git) { id } }`,
				VariableValues: map[string]any{"id": id, "git": git}})
			if res.HasErrors() {
				return res.Errors[0].Message
			}
			return ""
		}},
		{"MCP update_build_source", func(id string, git map[string]any) string {
			res, err := cli.CallTool(context.Background(), &mcp.CallToolParams{Name: "update_build_source",
				Arguments: map[string]any{"buildSourceId": id, "git": git}})
			if err != nil {
				t.Fatalf("update_build_source: %v", err)
			}
			if res.IsError {
				return res.Content[0].(*mcp.TextContent).Text
			}
			return ""
		}},
	}
	for i, surface := range surfaces {
		t.Run(surface.name, func(t *testing.T) {
			src := seed(fmt.Sprintf("Switch%d", i))
			if msg := surface.update(src.ID, map[string]any{"runtime": "go", "buildCommand": "go build ."}); msg != "" {
				t.Fatalf("docker to go without a clear => %s", msg)
			}
			got, err := svc.GetBuildSource(ctx, src.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got.Git.Runtime != "go" || got.Git.DockerfilePath != "" || got.Git.DockerContext != "" {
				t.Fatalf("after the switch: %+v, want go with no Docker settings", got.Git)
			}
			if carrier := getTenantApp(t, svc.Client, "tea-a", src.ID); carrier.Spec.DockerfilePath != "" || carrier.Spec.DockerContext != "" {
				t.Fatalf("carrier kept dockerfilePath %q, dockerContext %q", carrier.Spec.DockerfilePath, carrier.Spec.DockerContext)
			}

			// A context or Dockerfile path sent beside a native runtime is
			// refused, on a switch and on a native source alike, and writes
			// nothing.
			refused := seed(fmt.Sprintf("Refused%d", i))
			for _, tc := range []struct {
				id    string
				git   map[string]any
				field string
			}{
				{refused.ID, map[string]any{"runtime": "go", "buildCommand": "go build .", "dockerContext": "examples"}, "dockerContext"},
				{src.ID, map[string]any{"dockerContext": "examples"}, "dockerContext"},
				{refused.ID, map[string]any{"runtime": "go", "buildCommand": "go build .", "dockerfilePath": "web/Dockerfile"}, "dockerfilePath"},
				{src.ID, map[string]any{"branch": "release", "dockerfilePath": "web/Dockerfile"}, "dockerfilePath"},
			} {
				before := getTenantApp(t, svc.Client, "tea-a", tc.id)
				if msg := surface.update(tc.id, tc.git); !strings.Contains(msg, "git."+tc.field+" is only valid for the docker runtime") {
					t.Fatalf("%v => %q, want the %s refusal", tc.git, msg, tc.field)
				}
				if after := getTenantApp(t, svc.Client, "tea-a", tc.id); !reflect.DeepEqual(before, after) {
					t.Fatalf("%v was refused and wrote %+v, had %+v", tc.git, after.Spec, before.Spec)
				}
			}

			// An empty path is the default's spelling on every runtime, and a
			// docker source takes one of its own.
			for _, tc := range []struct {
				id   string
				git  map[string]any
				want string
			}{
				{src.ID, map[string]any{"dockerfilePath": ""}, ""},
				{refused.ID, map[string]any{"dockerfilePath": "web/Dockerfile"}, "web/Dockerfile"},
				{refused.ID, map[string]any{"runtime": "go", "buildCommand": "go build .", "dockerfilePath": ""}, ""},
			} {
				if msg := surface.update(tc.id, tc.git); msg != "" {
					t.Fatalf("%v => %s", tc.git, msg)
				}
				if carrier := getTenantApp(t, svc.Client, "tea-a", tc.id); carrier.Spec.DockerfilePath != tc.want {
					t.Fatalf("%v stored dockerfilePath %q, want %q", tc.git, carrier.Spec.DockerfilePath, tc.want)
				}
			}

			// Back to docker, the build reads Render's defaults.
			if msg := surface.update(src.ID, map[string]any{"runtime": "docker"}); msg != "" {
				t.Fatalf("go to docker => %s", msg)
			}
			if back, err := svc.GetBuildSource(ctx, src.ID); err != nil || back.Git.DockerfilePath != "./Dockerfile" || back.Git.DockerContext != "." {
				t.Fatalf("switch back = %+v (%v), want the default Dockerfile and context", back.Git, err)
			}
		})
	}
}

// Create refuses a Docker setting on a native runtime in the update's words
// (w34-routine/568).
func TestBuildSourceCreateRefusesDockerSettingsOnANativeRuntime(t *testing.T) {
	svc, st, ctx := newBuildSourceService(t)
	for field, git := range map[string]BuildSourceGit{
		"dockerContext":  {DockerContext: "web"},
		"dockerfilePath": {DockerfilePath: "web/Dockerfile"},
	} {
		git.RepoURL, git.Runtime = "https://github.com/acme/mono", "node"
		_, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{OwnerID: "tea-a", Name: "Native", Git: &git})
		if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "git."+field+" is only valid for the docker runtime") {
			t.Errorf("create with %s: err = %v, want its docker-only refusal", field, err)
		}
	}
	if len(st.rows) != 0 {
		t.Fatalf("a refused create wrote %d carriers", len(st.rows))
	}
}

// The update judges the Dockerfile path a call sends, not the one stored: a
// native source that saved one before the refusal still takes its other
// settings, and drops the path when asked (w34-routine/568).
func TestANativeBuildSourceHoldingADockerfilePathStaysEditable(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)
	src, err := svc.CreateBuildSource(ctx, monorepoSource)
	if err != nil {
		t.Fatal(err)
	}
	carrier := getTenantApp(t, svc.Client, "tea-a", src.ID)
	carrier.Spec.DockerfilePath = "web/Dockerfile"
	if err := svc.Client.Update(ctx, carrier); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		git  BuildSourceGitPatch
		want string
	}{
		{BuildSourceGitPatch{Branch: strPtr("release")}, "web/Dockerfile"},
		{BuildSourceGitPatch{BuildCommand: strPtr("make")}, "web/Dockerfile"},
		{BuildSourceGitPatch{DockerfilePath: strPtr("")}, ""},
	} {
		got, err := svc.UpdateBuildSource(ctx, src.ID, UpdateBuildSourceRequest{Git: &step.git})
		if err != nil {
			t.Fatalf("%+v: %v", step.git, err)
		}
		if got.Git.DockerfilePath != step.want {
			t.Fatalf("after %+v: dockerfilePath %q, want %q", step.git, got.Git.DockerfilePath, step.want)
		}
	}
}

// An image source moved to git without a runtime builds its Dockerfile and
// reads as docker, so it takes both Docker settings (w34-routine/568).
func TestAnImageBuildSourceMovedToGitTakesDockerSettings(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)
	src, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{OwnerID: "tea-a", Name: "Img", Image: &BuildSourceImage{ImageURL: "nginx:1"}})
	if err != nil {
		t.Fatal(err)
	}
	got, err := svc.UpdateBuildSource(ctx, src.ID, UpdateBuildSourceRequest{Git: &BuildSourceGitPatch{
		RepoURL: strPtr("https://github.com/acme/mono"), DockerfilePath: strPtr("web/Dockerfile"), DockerContext: strPtr("web"),
	}})
	if err != nil {
		t.Fatalf("switch to git: %v", err)
	}
	if got.Git == nil || got.Git.Runtime != "docker" || got.Git.DockerfilePath != "web/Dockerfile" || got.Git.DockerContext != "web" {
		t.Fatalf("on git = %+v, want docker with the settings sent", got.Git)
	}
}

// A Docker build source that detours through an image switches back to git
// on a native runtime without a clear, and keeps no Docker settings
// (w34-routine/289).
func TestABuildSourceReturnsFromAnImageOnANativeRuntime(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)
	src, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{OwnerID: "tea-a", Name: "Detour", Git: &BuildSourceGit{
		RepoURL: "https://github.com/acme/mono", Branch: "main", Runtime: "docker", DockerContext: "examples/hello",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateBuildSource(ctx, src.ID, UpdateBuildSourceRequest{Image: &BuildSourceImage{ImageURL: "nginx:1"}}); err != nil {
		t.Fatalf("switch to an image: %v", err)
	}
	repo, runtime, build := "https://github.com/acme/mono", "go", "go build ."
	got, err := svc.UpdateBuildSource(ctx, src.ID, UpdateBuildSourceRequest{Git: &BuildSourceGitPatch{
		RepoURL: &repo, Runtime: &runtime, BuildCommand: &build,
	}})
	if err != nil {
		t.Fatalf("back to git on go: %v", err)
	}
	if got.Git == nil || got.Git.Runtime != "go" || got.Git.DockerContext != "" || got.Git.DockerfilePath != "" {
		t.Fatalf("back on git = %+v, want go with no Docker settings", got.Git)
	}
}

// The Build Source tools state the runtimes and the build filter's bound in
// text, which is all an agent reads before it sends one (w34-routine/567).
func TestBuildSourceArgumentsStateWhatTheyAccept(t *testing.T) {
	states := func(typ reflect.Type, name string, stated ...string) {
		t.Helper()
		field, _ := typ.FieldByName(name)
		described := field.Tag.Get("jsonschema")
		for _, want := range stated {
			if !strings.Contains(described, want) {
				t.Errorf("%s.%s = %q, want it to state %q", typ.Name(), name, described, want)
			}
		}
	}
	states(reflect.TypeFor[BuildSourceGit](), "Runtime", buildSourceRuntimes...)
	states(reflect.TypeFor[BuildSourceGitPatch](), "Runtime", buildSourceRuntimes...)
	globs := fmt.Sprintf("at most %d", maxBuildFilterGlobs)
	states(reflect.TypeFor[BuildFilterView](), "Paths", globs)
	states(reflect.TypeFor[BuildFilterView](), "IgnoredPaths", globs)
}
