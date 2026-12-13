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

package environments

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"slices"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/keyvalue"
	"github.com/bex-co/bex/lego/backend/internal/postgres"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w22/083: Render's Terraform provider moves a service, Postgres, Key Value or
// env group to another environment with DELETE /v1/environments/{the
// resource's own id}/resources?resourceIds={the same id}, then POST
// /v1/environments/{new}/resources (UpdateEnvironmentID at provider v1.9.2).
// Render's recordings answer 204, then 201; bex answered the removal 404.

// removalFixture is prj-1 in tea-a with two bare environments, staging and
// production, and a service, a Postgres and a Key Value in staging. Its REST
// mux serves user-a, a member of tea-a alone.
type removalFixture struct {
	st                  *fakeStore
	svc                 *Service
	mux                 *http.ServeMux
	dbs                 *fakeDatabaseIndex
	kvs                 *fakeKeyValueIndex
	staging, production EnvironmentView
	web, cron, db, kv   string
}

func newRemovalFixture(t *testing.T) removalFixture {
	t.Helper()
	ctx := ctxAs("user-a")
	f := removalFixture{
		st:   newFakeStore(),
		web:  ids.New(ids.Service),
		cron: "crn-d0ibji4funbc73fd4h30", // Render's Terraform cron cassette id (w35/m936)
		db:   ids.New(ids.Postgres),
		kv:   ids.New(ids.KeyValue),
	}
	f.st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "stack"})
	f.dbs, f.kvs = newDatabaseIndex(), newKeyValueIndex()
	f.dbs.add(postgres.PostgresView{ID: f.db, OwnerID: "tea-a"})
	f.kvs.add(keyvalue.KeyValueView{ID: f.kv, OwnerID: "tea-a"})
	app := sampleApp(f.web)
	app.Labels = map[string]string{core.LabelAppID: f.web, core.LabelTenant: "tea-a"}
	cronApp := sampleApp(f.cron)
	cronApp.Spec.Type = appv1alpha1.TypeCronJob
	cronApp.Labels = map[string]string{core.LabelAppID: f.cron, core.LabelTenant: "tea-a"}
	f.svc, _ = newServiceWithClient(f.st, app, cronApp)
	f.svc.Workspace = coretest.Workspaces{"tea-a"}
	f.svc.Databases, f.svc.KeyValues = f.dbs, f.kvs
	f.mux = http.NewServeMux()
	f.svc.RegisterREST(f.mux)
	var err error
	if f.staging, err = f.svc.Create(ctx, "prj-1", "staging"); err != nil {
		t.Fatal(err)
	}
	if f.production, err = f.svc.Create(ctx, "prj-1", "production"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.ChangeResources(ctx, f.staging.ID, []string{f.web, f.cron, f.db, f.kv}, true); err != nil {
		t.Fatal(err)
	}
	return f
}

// as is the fixture's service for a caller whose roles checker decides.
func (f removalFixture) as(checker core.Checker) *Service {
	return &Service{
		Base:  &core.Base{Authz: checker, Client: f.svc.Client, Namespace: "default", Workspace: coretest.Workspaces{"tea-a"}},
		Store: f.st, Databases: f.dbs, KeyValues: f.kvs,
	}
}

// in names the fixture environment resource rid is in, "" for none.
func (f removalFixture) in(t *testing.T, rid string) string {
	t.Helper()
	for _, e := range []EnvironmentView{f.staging, f.production} {
		got, err := f.svc.Get(ctxAs("user-a"), e.ID)
		if err != nil {
			t.Fatal(err)
		}
		if slices.Contains(got.ServiceIDs, rid) || slices.Contains(got.DatabaseIDs, rid) || slices.Contains(got.KeyValueIDs, rid) {
			return e.Name
		}
	}
	return ""
}

func removalPath(id string, resourceIDs ...string) string {
	path := "/v1/environments/" + id + "/resources"
	for i, rid := range resourceIDs {
		sep := "&"
		if i == 0 {
			sep = "?"
		}
		path += sep + "resourceIds=" + rid
	}
	return path
}

func TestRemovalNamedByTheResourceMovesItAsTerraformDoes(t *testing.T) {
	f := newRemovalFixture(t)
	for _, rid := range []string{f.web, f.cron, f.db, f.kv} {
		if rec := doREST(t, f.mux, http.MethodDelete, removalPath(rid, rid), ""); rec.Code != http.StatusNoContent {
			t.Fatalf("DELETE naming %s itself = %d %s, want 204", rid, rec.Code, rec.Body)
		}
		if got := f.in(t, rid); got != "" {
			t.Fatalf("%s is still in %s after its removal", rid, got)
		}
		if rec := doREST(t, f.mux, http.MethodPost, "/v1/environments/"+f.production.ID+"/resources", `{"resourceIds":["`+rid+`"]}`); rec.Code != http.StatusCreated {
			t.Fatalf("POST %s to production = %d %s, want 201", rid, rec.Code, rec.Body)
		}
		if got := f.in(t, rid); got != "production" {
			t.Fatalf("%s is in %q after the move, want production", rid, got)
		}
	}
}

// The removal ungroups as one naming the environment does (w4/714): a
// datastore leaves the project with the environment and its rules.
func TestRemovalNamedByTheResourceUngroupsIt(t *testing.T) {
	f := newRemovalFixture(t)
	if rec := doREST(t, f.mux, http.MethodDelete, removalPath(f.db, f.db), ""); rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE = %d %s, want 204", rec.Code, rec.Body)
	}
	if d := f.dbs.dbs[f.db]; d.EnvironmentID != "" || d.ProjectID != "" {
		t.Fatalf("removed %s: environment %q, project %q; want ungrouped", f.db, d.EnvironmentID, d.ProjectID)
	}
	if f.in(t, f.web) != "staging" || f.in(t, f.kv) != "staging" {
		t.Fatalf("a removal naming only %s took others out of staging", f.db)
	}
}

// Each listed resource leaves the environment it is in, and the request is
// all-or-nothing across them: a refusal in one environment changes nothing in
// the other.
func TestRemovalNamedByAResourceTakesEachFromItsOwnEnvironment(t *testing.T) {
	f := newRemovalFixture(t)
	ctx := ctxAs("user-a")
	if _, err := f.svc.ChangeResources(ctx, f.production.ID, []string{f.db}, true); err != nil {
		t.Fatal(err)
	}
	if err := f.st.SetEnvironmentACL(context.Background(), ids.EnvironmentStorageID(f.production.ID), ProtectedStatusProtected, false, nil); err != nil {
		t.Fatal(err)
	}

	// A developer may not take anything out of protected production.
	if err := f.as(developerChecker{}).removeResources(ctx, f.web, []string{f.web, f.db}); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("developer removal across a protected environment = %v, want forbidden", err)
	}
	if f.in(t, f.web) != "staging" || f.in(t, f.db) != "production" {
		t.Fatalf("the refused removal moved something: %s in %q, %s in %q", f.web, f.in(t, f.web), f.db, f.in(t, f.db))
	}

	if err := f.svc.removeResources(ctx, f.web, []string{f.web, f.db}); err != nil {
		t.Fatalf("admin removal = %v", err)
	}
	if f.in(t, f.web) != "" || f.in(t, f.db) != "" {
		t.Fatalf("after the removal %s is in %q and %s in %q, want neither in any", f.web, f.in(t, f.web), f.db, f.in(t, f.db))
	}
}

// An id that is neither an environment nor a listed resource in one stays the
// 404 it was, and changes nothing.
func TestRemovalNamedByAResourceRefusesWhatItCannotPlace(t *testing.T) {
	f := newRemovalFixture(t)
	ctx := context.Background()

	// tea-b's Postgres, in tea-b's environment: user-a belongs only to tea-a.
	f.st.addProject(store.Project{ID: "prj-b", TenantID: "tea-b", Name: "theirs"})
	theirs, err := f.st.CreateEnvironment(ctx, "prj-b", "tea-b", "qa")
	if err != nil {
		t.Fatal(err)
	}
	foreign := ids.New(ids.Postgres)
	f.dbs.add(postgres.PostgresView{ID: foreign, OwnerID: "tea-b", ProjectID: "prj-b", EnvironmentID: theirs.ID})

	// A Key Value in no environment.
	loose := ids.New(ids.KeyValue)
	f.kvs.add(keyvalue.KeyValueView{ID: loose, OwnerID: "tea-a"})

	for name, path := range map[string]string{
		"an id not listed":                      removalPath(f.db, f.kv),
		"a listed id nothing has":               removalPath(ids.New(ids.Service), ids.New(ids.Service)),
		"another workspace's resource":          removalPath(foreign, foreign),
		"a resource in no environment":          removalPath(loose, loose, f.kv),
		"a listed id of no kind an environment": removalPath(f.db, f.db, ids.New(ids.Environment)),
	} {
		rec := doREST(t, f.mux, http.MethodDelete, path, "")
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s: DELETE %s = %d %s, want 404", name, path, rec.Code, rec.Body)
		}
	}
	for _, rid := range []string{f.web, f.db, f.kv} {
		if got := f.in(t, rid); got != "staging" {
			t.Errorf("%s is in %q after the refusals, want staging", rid, got)
		}
	}
	if d := f.dbs.dbs[foreign]; d.EnvironmentID != theirs.ID {
		t.Errorf("tea-b's %s left its environment: %q", foreign, d.EnvironmentID)
	}
}

// The removal is authorized, guarded and recorded exactly as one naming the
// environment: the same answer for a Viewer and for a Developer on a
// protected environment, and, when allowed, the same audit rows and
// service_moved events.
func TestRemovalNamedByAResourceAnswersAndRecordsAsOneNamingItsEnvironment(t *testing.T) {
	ctx := ctxAs("user-a")
	for name, checker := range map[string]core.Checker{
		"viewer":    roleChecker{allow: map[string]bool{core.RelCanView: true}},
		"developer": developerChecker{},
	} {
		t.Run(name, func(t *testing.T) {
			f := newRemovalFixture(t)
			if err := f.st.SetEnvironmentACL(context.Background(), ids.EnvironmentStorageID(f.staging.ID), ProtectedStatusProtected, false, nil); err != nil {
				t.Fatal(err)
			}
			svc := f.as(checker)
			byEnvironment := svc.removeResources(ctx, f.staging.ID, []string{f.db})
			byResource := svc.removeResources(ctx, f.db, []string{f.db})
			if !errors.Is(byResource, core.ErrForbidden) || byResource.Error() != byEnvironment.Error() {
				t.Fatalf("naming the resource = %v, naming its environment = %v; want the same refusal", byResource, byEnvironment)
			}
			if got := f.in(t, f.db); got != "staging" {
				t.Fatalf("the refused removal left %s in %q", f.db, got)
			}
		})
	}

	f := newRemovalFixture(t)
	sink := &recordingSink{}
	f.svc.Audit = sink
	removal := func(id string) []core.AuditEvent {
		t.Helper()
		sink.events = nil
		if rec := doREST(t, f.mux, http.MethodDelete, removalPath(id, f.web, f.db), ""); rec.Code != http.StatusNoContent {
			t.Fatalf("DELETE naming %s = %d %s, want 204", id, rec.Code, rec.Body)
		}
		events := slices.Clone(sink.events)
		for i := range events {
			events[i].At = time.Time{}
		}
		if _, err := f.svc.ChangeResources(ctx, f.staging.ID, []string{f.web, f.db}, true); err != nil {
			t.Fatal(err)
		}
		return events
	}
	byEnvironment, byResource := removal(f.staging.ID), removal(f.web)
	if !slices.ContainsFunc(byResource, func(ev core.AuditEvent) bool { return ev.Verb == core.AuditVerbEnvironmentServiceMoved }) ||
		!slices.ContainsFunc(byResource, func(ev core.AuditEvent) bool { return ev.Verb == "environments.ChangeResources" }) {
		t.Fatalf("naming the resource recorded %+v, want a service_moved event and the route's own row", byResource)
	}
	if !reflect.DeepEqual(byResource, byEnvironment) {
		t.Fatalf("naming the resource recorded\n%+v\nnaming its environment recorded\n%+v", byResource, byEnvironment)
	}
}

// A resource is found in its own workspace when it is not the caller's
// default, as a by-id route finds it (w4/m172).
func TestRemovalNamedByAResourceFindsItInItsOwnWorkspace(t *testing.T) {
	f := newRemovalFixture(t)
	ctx := context.Background()
	f.st.addProject(store.Project{ID: "prj-b", TenantID: "tea-b", Name: "second"})
	qa, err := f.st.CreateEnvironment(ctx, "prj-b", "tea-b", "qa")
	if err != nil {
		t.Fatal(err)
	}
	db := ids.New(ids.Postgres)
	f.dbs.add(postgres.PostgresView{ID: db, OwnerID: "tea-b", ProjectID: "prj-b", EnvironmentID: qa.ID})
	if err := f.svc.Client.Create(ctx, &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{
		Name: db, Namespace: "default", Labels: map[string]string{core.LabelTenant: "tea-b"},
	}}); err != nil {
		t.Fatal(err)
	}
	member := f.as(allowChecker{})
	member.Workspace = coretest.Workspaces{"tea-a", "tea-b"} // tea-a is user-a's default

	if err := member.removeResources(ctxAs("user-a"), db, []string{db}); err != nil {
		t.Fatalf("removal of tea-b's Postgres by a member of both = %v", err)
	}
	if d := f.dbs.dbs[db]; d.EnvironmentID != "" {
		t.Fatalf("%s is still in %q", db, d.EnvironmentID)
	}
}
