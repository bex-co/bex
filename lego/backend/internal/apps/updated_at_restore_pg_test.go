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
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w34-routine/584: a rebuilt cluster gets every App again from its row, without
// the update time bex-api had stamped on it, and updatedAt then followed the
// platform's own writes: hello-go read "updated" every 15 minutes. The
// projector gives such an App its row's last change, or its newest deploy when
// that is later, on the App it creates and on one already there without a time.
func TestPGRestoredServiceKeepsItsUpdatedAt(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	if err := store.Migrate(uri); err != nil {
		t.Fatal(err)
	}
	const owner = "updated-at-restore-owner"
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: owner, Method: "session"})
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	pg := store.NewPGStore(pool)
	workspace, err := pg.CreateWorkspace(ctx, "updated-at-restore-"+id.New(id.Owner), store.PlanHobby, owner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pg.DeleteTenant(ctx, workspace.ID) })

	for name, at := range map[string]struct{ row, deploy string }{
		"deployed-last": {"2026-11-20T10:00:00Z", "2026-11-29T15:15:41Z"},
		"scaled-last":   {"2026-12-02T15:00:24Z", "2026-12-01T07:18:51Z"},
	} {
		row, err := pg.CreateApp(ctx, store.App{TenantID: workspace.ID, Name: name, Type: appv1alpha1.TypeWebService, Image: "nginx:1", Tier: "starter", Replicas: 1, Port: 3000})
		if err != nil {
			t.Fatal(err)
		}
		if err := pg.CompleteAppCreation(ctx, row.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `UPDATE apps SET updated_at = $2 WHERE id = $1`, row.ID, at.row); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `UPDATE deploys SET created_at = $2 WHERE app_id = $1`, row.ID, at.deploy); err != nil {
			t.Fatal(err)
		}
	}

	cl := fakeClient()
	projector := &store.Reconciler{Store: pg, Client: cl, DeployGateTimeout: time.Hour, BuildGateTimeout: time.Hour, PreDeployGateTimeout: time.Hour}
	project := func() {
		t.Helper()
		if err := projector.ReconcileOnce(ctx); err != nil {
			t.Fatal(err)
		}
	}
	svc := &Service{Base: &core.Base{Client: cl, Namespace: "default", Workspace: fakeWorkspace{owner: workspace.ID}}, Store: pg}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	list := func(query string) map[string]string {
		t.Helper()
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, "GET", "/v1/services?ownerId="+workspace.ID+query, nil))
		var page []struct {
			Service struct{ Name, UpdatedAt string } `json:"service"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &page); rec.Code != http.StatusOK || err != nil {
			t.Fatalf("list services %s = %d %s (%v)", query, rec.Code, rec.Body.String(), err)
		}
		out := map[string]string{}
		for _, p := range page {
			out[p.Service.Name] = p.Service.UpdatedAt
		}
		return out
	}
	// write updates both Apps directly, as a platform writer does.
	write := func(change func(*appv1alpha1.App)) {
		t.Helper()
		var apps appv1alpha1.AppList
		if err := cl.List(ctx, &apps, client.InNamespace(workspace.ID)); err != nil {
			t.Fatal(err)
		}
		for i := range apps.Items {
			change(&apps.Items[i])
			if err := cl.Update(ctx, &apps.Items[i]); err != nil {
				t.Fatal(err)
			}
		}
	}

	want := map[string]string{"deployed-last": "2026-11-29T15:15:41Z", "scaled-last": "2026-12-02T15:00:24Z"}
	project()
	if got := list(""); !maps.Equal(got, want) {
		t.Fatalf("projected from their rows: updatedAt = %v, want %v", got, want)
	}

	write(func(a *appv1alpha1.App) {
		a.Annotations[appv1alpha1.AnnotationLastActive] = time.Now().UTC().Format(time.RFC3339)
		a.Labels["bex.co/maintenance"] = "patched"
	})
	project()
	if got := list(""); !maps.Equal(got, want) {
		t.Errorf("after last-active and a label: updatedAt = %v, want it unchanged at %v", got, want)
	}
	if got := list("&updatedAfter=2026-12-03T00:00:00Z"); len(got) != 0 {
		t.Errorf("updatedAfter lists %v, which only the platform has written since", got)
	}
	if got := list("&updatedAfter=2026-12-01T00:00:00Z"); !maps.Equal(got, map[string]string{"scaled-last": want["scaled-last"]}) {
		t.Errorf("updatedAfter = %v, want scaled-last alone", got)
	}

	// The Apps the 2026-12-18 rebuild made have no time until a pass gives one.
	write(func(a *appv1alpha1.App) { delete(a.Annotations, resourcemeta.UpdatedAtAnnotation) })
	project()
	if got := list(""); !maps.Equal(got, want) {
		t.Errorf("Apps without a time: updatedAt = %v after a pass, want %v", got, want)
	}

	// A bex-api write's own time stays: the row knows nothing of it.
	write(func(a *appv1alpha1.App) { resourcemeta.Touch(a, time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)) })
	project()
	if got := list(""); got["deployed-last"] != "2026-12-20T09:00:00Z" || got["scaled-last"] != "2026-12-20T09:00:00Z" {
		t.Errorf("after an API write: updatedAt = %v, want its 2026-12-20T09:00:00Z", got)
	}
}
