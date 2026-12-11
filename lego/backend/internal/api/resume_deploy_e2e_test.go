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
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/apikeys"
	"github.com/bex-co/bex/lego/backend/internal/authz"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/tenancy"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestAResumeOpensAServiceResumedDeployE2E is w3/m643 and w5/m773 against
// REAL Postgres and REAL OpenFGA through the composed REST, GraphQL and MCP
// surfaces. Render's resume brings a service back through a new deploy
// (render-oss/render-mcp-server@e293e857, resume_service), recorded with
// service_resumed, and the service is "not serving again until that deploy is
// live". So a resume on every surface opens exactly one deploy, of the saved
// image reference for an image-backed service, which REST and MCP report as
// service_resumed and GraphQL resumeService answers as latestDeployId; the
// service reads suspended until that deploy is live; a Free web service
// resumes at once without one; a resume a Viewer is refused opens none; and a
// resume past another deploy in flight, after a Suspend during a deploy or
// one that ended an earlier resume, opens its own (w37/m977).
//
//	BEX_TEST_DB_URI=postgres://…/postgres?sslmode=disable \
//	BEX_TEST_OPENFGA_URL=http://127.0.0.1:58085 \
//	  go test ./internal/api -run TestAResumeOpensAServiceResumedDeployE2E -v
func TestAResumeOpensAServiceResumedDeployE2E(t *testing.T) {
	dbURI := os.Getenv("BEX_TEST_DB_URI")
	fgaURL := os.Getenv("BEX_TEST_OPENFGA_URL")
	if dbURI == "" || fgaURL == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI and BEX_TEST_OPENFGA_URL not both set")
	}
	ctx := context.Background()
	if err := store.Migrate(dbURI); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(ctx, dbURI)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	st := store.NewPGStore(pool)

	run := uniqueRunSuffix()
	checker := authz.NewOpenFGAChecker(fgaURL, os.Getenv("BEX_TEST_OPENFGA_TOKEN"))
	roles := checker.(store.MembershipGranter)
	admin, viewer := "admin-"+run, "viewer-"+run
	ws, err := st.CreateWorkspace(ctx, "resumedeploy-"+run, store.PlanScale, admin)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), ws.ID) })
	if err := roles.GrantWorkspaceRole(ctx, ws.ID, "user:"+admin, "admin"); err != nil {
		t.Fatal(err)
	}
	if err := st.AddMember(ctx, viewer, ws.ID, "viewer"); err != nil {
		t.Fatal(err)
	}
	if err := roles.GrantWorkspaceRole(ctx, ws.ID, "user:"+viewer, "viewer"); err != nil {
		t.Fatal(err)
	}

	keys := &creatorKeys{run: run, keys: map[string]apikeys.APIKey{}}
	resolver := tenancy.NewTenantService(st, roles)
	base := &core.Base{
		Client: fakeClient(), Namespace: "default",
		Authz: checker, Workspace: resolver, KeyCreators: keys, KeyGrants: resolver,
	}
	srv := NewServer(base, Deps{
		Store: st, WorkspaceStore: st, MembersStore: st,
		MembersGranter: roles, MembersRevoker: roles,
		APIKeys: keys, KeyBinder: resolver,
		ProjectsStore: st, EnvironmentsStore: st, DeployStore: st, EventStore: st,
	})
	mux := srv.restHandler()
	gated := srv.withScopeClassREST(mux, mux)
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	srv.schema = schema

	asAdmin := core.Identity{Subject: admin, Method: "session"}
	asViewer := core.Identity{Subject: viewer, Method: "session"}
	rest := func(id core.Identity, method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		gated.ServeHTTP(rec, req.WithContext(core.WithIdentity(ctx, id)))
		return rec
	}
	settle := func(deployID, image string) {
		t.Helper()
		if ok, err := st.CloseDeploy(ctx, deployID, store.DeployLive, image); err != nil || !ok {
			t.Fatalf("settle %s live: %v %v", deployID, ok, err)
		}
	}
	create := func(body, image string) string {
		t.Helper()
		rec := rest(asAdmin, http.MethodPost, "/v1/services", body)
		var created struct {
			Service  struct{ ID string }
			DeployID string
		}
		if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &created) != nil || created.Service.ID == "" || created.DeployID == "" {
			t.Fatalf("create a service: %d %s", rec.Code, rec.Body)
		}
		settle(created.DeployID, image)
		return created.Service.ID
	}
	deploys := func(service string) []store.Deploy {
		t.Helper()
		rows, err := st.ListDeploys(ctx, service, store.DeployFilter{Limit: 100})
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	suspend := func(service string) {
		t.Helper()
		if rec := rest(asAdmin, http.MethodPost, "/v1/services/"+service+"/suspend", ""); rec.Code != http.StatusAccepted {
			t.Fatalf("suspend %s: %d %s", service, rec.Code, rec.Body)
		}
	}
	// opened is the one deploy a resume opened since before, of the saved
	// image reference, with Render's trigger.
	opened := func(service string, before int, image string) store.Deploy {
		t.Helper()
		rows := deploys(service)
		if len(rows) != before+1 {
			t.Fatalf("%s has %d deploys after the resume, want %d (one opened)", service, len(rows), before+1)
		}
		d := rows[0]
		if d.Trigger != store.TriggerServiceResumed || d.Image != image || d.TriggeredBy != admin {
			t.Fatalf("the resume's deploy = trigger %q image %q by %q, want service_resumed of %q by the Admin", d.Trigger, d.Image, d.TriggeredBy, image)
		}
		return d
	}

	// What served before the suspension: the digests the saved tags resolved
	// to. A resume deploys the saved reference again, as Render's new deploy
	// does, so a moved tag resolves anew.
	webServed := "docker.io/library/nginx@sha256:" + strings.Repeat("a", 64)
	cronServed := "docker.io/library/busybox@sha256:" + strings.Repeat("b", 64)
	webImage, cronImage := "docker.io/library/nginx:1.27", "docker.io/library/busybox:1.36"
	suspended := func(service string) string {
		t.Helper()
		rec := rest(asAdmin, http.MethodGet, "/v1/services/"+service, "")
		var got struct{ Suspended string }
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &got) != nil {
			t.Fatalf("GET %s: %d %s", service, rec.Code, rec.Body)
		}
		return got.Suspended
	}
	web := create(`{"type":"web_service","name":"web-`+run+`","image":{"imagePath":"`+webImage+`"},"ownerId":"`+ws.ID+`","serviceDetails":{"plan":"starter"}}`, webServed)
	cron := create(`{"type":"cron_job","name":"cron-`+run+`","image":{"imagePath":"`+cronImage+`"},"ownerId":"`+ws.ID+`","serviceDetails":{"plan":"starter","schedule":"0 9 * * 1-5"}}`, cronServed)

	// REST: one deploy each, a cron job's too, read back as Render's trigger.
	for service, image := range map[string]string{web: webImage, cron: cronImage} {
		suspend(service)
		before := len(deploys(service))
		if rec := rest(asAdmin, http.MethodPost, "/v1/services/"+service+"/resume", ""); rec.Code != http.StatusAccepted {
			t.Fatalf("REST resume %s: %d %s", service, rec.Code, rec.Body)
		}
		d := opened(service, before, image)
		if got := suspended(service); got != "suspended" {
			t.Errorf("%s reads %q while its resume deploy is in flight, want suspended until it is live", service, got)
		}
		rec := rest(asAdmin, http.MethodGet, "/v1/services/"+service+"/deploys?limit=1", "")
		var listed []struct {
			Deploy struct{ ID, Trigger string }
		}
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &listed) != nil || len(listed) != 1 ||
			listed[0].Deploy.ID != d.ID || listed[0].Deploy.Trigger != "service_resumed" {
			t.Errorf("REST list deploys of %s = %d %s, want %s with trigger service_resumed", service, rec.Code, rec.Body, d.ID)
		}
		res := mcpCall(t, srv, asAdmin, "list_deploys", map[string]any{"serviceId": service, "limit": 1})
		if res.IsError || !strings.Contains(mcpText(res), d.ID) || !strings.Contains(mcpText(res), `"trigger":"service_resumed"`) {
			t.Errorf("MCP list_deploys of %s = %s, want %s with trigger service_resumed", service, mcpText(res), d.ID)
		}
		settle(d.ID, image)
	}

	// The control plane lifts the suspension once the deploy is live; until
	// its pass, the row reads suspended. Lift both by hand for the next legs.
	lift := func(service string) {
		t.Helper()
		if err := st.SetAppSuspended(ctx, service, false); err != nil {
			t.Fatal(err)
		}
		var apps appv1alpha1.AppList
		if err := base.Client.List(ctx, &apps, client.MatchingLabels{store.LabelAppID: service}); err != nil || len(apps.Items) != 1 {
			t.Fatalf("the App of %s: %d found, %v", service, len(apps.Items), err)
		}
		a := &apps.Items[0]
		if !a.ResumeRolling() {
			t.Fatalf("%s is not rolling its resume: suspended %v, annotations %v", service, a.Spec.Suspended, a.Annotations)
		}
		a.Spec.Suspended = false
		delete(a.Annotations, appv1alpha1.AnnotationResumeReleaseGeneration)
		if err := base.Client.Update(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	lift(web)

	// GraphQL resumeService answers the deploy it opened, which deploys() reads.
	suspend(web)
	before := len(deploys(web))
	out := graphqlDo(t, srv, asAdmin, fmt.Sprintf(`mutation { resumeService(id: %q) { suspended latestDeployId } }`, web))
	if out["errors"] != nil {
		t.Fatalf("GraphQL resumeService: %v", out)
	}
	answered, _ := out["data"].(map[string]any)["resumeService"].(map[string]any)
	d := opened(web, before, webImage)
	if answered["latestDeployId"] != d.ID || answered["suspended"] != "suspended" {
		t.Errorf("resumeService = %v, want latestDeployId %s, still suspended", answered, d.ID)
	}
	out = graphqlDo(t, srv, asAdmin, fmt.Sprintf(`{ deploys(serviceId: %q, limit: 1) { id trigger } }`, web))
	if rows, _ := out["data"].(map[string]any)["deploys"].([]any); len(rows) != 1 ||
		rows[0].(map[string]any)["id"] != d.ID || rows[0].(map[string]any)["trigger"] != "service_resumed" {
		t.Errorf("GraphQL deploys = %v, want %s with trigger service_resumed", out, d.ID)
	}
	settle(d.ID, webServed)
	lift(web)

	// MCP resume_service opens one too.
	suspend(web)
	before = len(deploys(web))
	if res := mcpCall(t, srv, asAdmin, "resume_service", map[string]any{"serviceId": web}); res.IsError {
		t.Fatalf("MCP resume_service: %s", mcpText(res))
	}
	settle(opened(web, before, webImage).ID, webServed)
	lift(web)

	// A Free web service resumes without a new deploy, as Render's does.
	free := create(`{"type":"web_service","name":"free-`+run+`","image":{"imagePath":"`+webImage+`"},"ownerId":"`+ws.ID+`","serviceDetails":{"plan":"free"}}`, webServed)
	suspend(free)
	before = len(deploys(free))
	if rec := rest(asAdmin, http.MethodPost, "/v1/services/"+free+"/resume", ""); rec.Code != http.StatusAccepted {
		t.Fatalf("REST resume of the Free service: %d %s", rec.Code, rec.Body)
	}
	if n := len(deploys(free)); n != before {
		t.Errorf("the Free web service's resume opened %d deploys, want none", n-before)
	}
	if got := suspended(free); got != "not_suspended" {
		t.Errorf("the Free web service reads %q after its resume, want not_suspended at once", got)
	}

	// A Viewer's resume is refused and opens nothing.
	suspend(web)
	before = len(deploys(web))
	if rec := rest(asViewer, http.MethodPost, "/v1/services/"+web+"/resume", ""); rec.Code != http.StatusForbidden {
		t.Errorf("the Viewer's resume = %d %s, want 403", rec.Code, rec.Body)
	}
	if n := len(deploys(web)); n != before {
		t.Errorf("a refused resume opened %d deploys", n-before)
	}

	// The Admin brings it back.
	before = len(deploys(web))
	if rec := rest(asAdmin, http.MethodPost, "/v1/services/"+web+"/resume", ""); rec.Code != http.StatusAccepted {
		t.Fatalf("REST resume: %d %s", rec.Code, rec.Body)
	}
	settle(opened(web, before, webImage).ID, webServed)
	lift(web)

	// w37/m977: a deploy in flight does not bring a suspended service back,
	// however suspend and resume interleave, on any surface. The service
	// stays suspended until a resume deploy of its own is live.
	resumers := map[string]func(){
		"REST": func() {
			t.Helper()
			if rec := rest(asAdmin, http.MethodPost, "/v1/services/"+web+"/resume", ""); rec.Code != http.StatusAccepted || rec.Body.Len() != 0 {
				t.Fatalf("REST resume = %d %q, want 202 with an empty body", rec.Code, rec.Body)
			}
		},
		"GraphQL": func() {
			t.Helper()
			if out := graphqlDo(t, srv, asAdmin, fmt.Sprintf(`mutation { resumeService(id: %q) { suspended } }`, web)); out["errors"] != nil {
				t.Fatalf("GraphQL resumeService: %v", out)
			}
		},
		"MCP": func() {
			t.Helper()
			if res := mcpCall(t, srv, asAdmin, "resume_service", map[string]any{"serviceId": web}); res.IsError || !strings.Contains(mcpText(res), `"resume_started"`) {
				t.Fatalf("MCP resume_service = %s, want resume_started", mcpText(res))
			}
		},
	}
	// advance moves web's App to the release its last deploy wrote, as the
	// API server bumps metadata.generation on that spec write and the fake
	// client does not, so the next release is a newer one, as in production.
	advance := func() {
		t.Helper()
		var apps appv1alpha1.AppList
		if err := base.Client.List(ctx, &apps, client.MatchingLabels{store.LabelAppID: web}); err != nil || len(apps.Items) != 1 {
			t.Fatalf("the App of %s: %d found, %v", web, len(apps.Items), err)
		}
		a := &apps.Items[0]
		release, _ := appv1alpha1.GenerationAnnotation(a, appv1alpha1.AnnotationReleaseGeneration)
		a.Generation = release
		if err := base.Client.Update(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	// resumesThroughItsOwnDeploy resumes web on surface past the deploy
	// other, still open, and checks that the resume opened a deploy of its
	// own and left the service suspended, then brings it back.
	resumesThroughItsOwnDeploy := func(surface, other string) {
		t.Helper()
		before := len(deploys(web))
		resumers[surface]()
		advance()
		d := opened(web, before, webImage)
		if d.ID == other {
			t.Fatalf("%s: the resume answered %s, the deploy in flight", surface, other)
		}
		if got := suspended(web); got != "suspended" {
			t.Fatalf("%s: the service reads %q while its resume deploy is in flight, want suspended until it is live", surface, got)
		}
		row, err := st.GetApp(ctx, web)
		if err != nil || !row.Suspended {
			t.Fatalf("%s: the row reads suspended %v, %v; want nothing lifted before the deploy is live", surface, row.Suspended, err)
		}
		settle(d.ID, webServed)
		lift(web)
		// The control plane's pass cancels the deploy the suspension ended.
		if _, err := st.CloseDeploy(ctx, other, store.DeployCanceled, ""); err != nil {
			t.Fatal(err)
		}
	}
	for _, surface := range []string{"REST", "GraphQL", "MCP"} {
		// Suspended while a deploy is in flight, then resumed.
		rec := rest(asAdmin, http.MethodPost, "/v1/services/"+web+"/deploys", `{}`)
		var inFlight struct{ ID string }
		if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &inFlight) != nil || inFlight.ID == "" {
			t.Fatalf("%s: deploy = %d %s", surface, rec.Code, rec.Body)
		}
		advance()
		suspend(web)
		resumesThroughItsOwnDeploy(surface, inFlight.ID)

		// Resumed, suspended and resumed again, the first resume's deploy
		// still open: the Suspend ended it, so it brings nothing back.
		suspend(web)
		before := len(deploys(web))
		resumers[surface]()
		advance()
		first := opened(web, before, webImage)
		suspend(web)
		resumesThroughItsOwnDeploy(surface, first.ID)
	}
}
