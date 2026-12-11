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
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// projectorRaceStore runs a control-plane projector pass the moment a create's
// row is written, before the create writes its own App: the window in which
// the w33/m973 production replay's other bex-api pod created the App first.
type projectorRaceStore struct {
	*store.PGStore
	afterRow      func(context.Context, store.App)
	failComplete  error
	completeCalls int
}

func (s *projectorRaceStore) CreateApp(ctx context.Context, desired store.App) (store.App, error) {
	row, err := s.PGStore.CreateApp(ctx, desired)
	if err == nil && s.afterRow != nil {
		s.afterRow(ctx, row)
	}
	return row, err
}

func (s *projectorRaceStore) CompleteAppCreation(ctx context.Context, appID string) error {
	s.completeCalls++
	if err := s.PGStore.CompleteAppCreation(ctx, appID); err != nil {
		return err
	}
	// With failComplete set, the completion commits and its acknowledgement
	// is lost.
	return s.failComplete
}

// TestPGCreateWinsTheProjectorRace is w33/029: one in four build-source creates
// in a production replay answered `name "bds-…" is already in use` for the id
// the API had just minted, and created nothing. A projector pass between the
// row write and the API's own App create made the App from the row's narrower
// projection; the API's create then met AlreadyExists and rolled its row back.
// A create's row is now withheld from the projector until its own App exists.
func TestPGCreateWinsTheProjectorRace(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	if err := store.Migrate(uri); err != nil {
		t.Fatal(err)
	}
	const owner = "projector-race-owner"
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: owner, Method: "session"})
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	pg := store.NewPGStore(pool)
	workspace, err := pg.CreateWorkspace(ctx, "projector-race-"+id.New(id.Owner), store.PlanHobby, owner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pg.DeleteTenant(ctx, workspace.ID) })
	cl := fakeClient()
	projector := &store.Reconciler{Store: pg, Client: cl, DeployGateTimeout: time.Hour, BuildGateTimeout: time.Hour, PreDeployGateTimeout: time.Hour}
	st := &projectorRaceStore{PGStore: pg}
	svc := &Service{Base: &core.Base{Client: cl, Namespace: "default", Workspace: fakeWorkspace{owner: workspace.ID}}, Store: st, DomainTraffic: allowDomainTraffic{}}

	appsLabeled := func(t *testing.T, label, value string) []appv1alpha1.App {
		t.Helper()
		var list appv1alpha1.AppList
		if err := cl.List(ctx, &list, client.MatchingLabels{label: value}); err != nil {
			t.Fatal(err)
		}
		return list.Items
	}
	// Every row, a build source's included.
	rowsNamed := func(t *testing.T, name string) []store.DesiredApp {
		t.Helper()
		all, err := pg.ListDesiredApps(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var rows []store.DesiredApp
		for _, row := range all {
			if row.TenantID == workspace.ID && row.Name == name {
				rows = append(rows, row)
			}
		}
		return rows
	}
	// Every row write is followed by a projector pass, which must not make
	// the create's App itself. It runs inside a subtest, so it reports
	// without FailNow.
	st.afterRow = func(ctx context.Context, row store.App) {
		if err := projector.ReconcileOnce(ctx); err != nil {
			t.Errorf("projector pass after the %s row: %v", row.Name, err)
		}
		var list appv1alpha1.AppList
		if err := cl.List(ctx, &list, client.MatchingLabels{core.LabelAppID: row.ID}); err != nil || len(list.Items) != 0 {
			t.Errorf("the projector created %s's App before the create wrote its own (list err %v)", row.Name, err)
		}
	}
	creates := []struct {
		name   string
		create func() (string, error)
	}{
		{"service", func() (string, error) {
			v, err := svc.Create(ctx, CreateRequest{Name: "race-web", Image: "nginx:1"})
			return v.ID, err
		}},
		{"build source", func() (string, error) {
			v, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{OwnerID: workspace.ID, Name: "race-image",
				Image: &BuildSourceImage{ImageURL: "docker.io/library/nginx:1.27"}})
			return v.ID, err
		}},
	}
	for _, c := range creates {
		t.Run(c.name, func(t *testing.T) {
			appID, err := c.create()
			if err != nil {
				t.Fatalf("create = %v, want it to succeed past the projector pass", err)
			}
			apps := appsLabeled(t, core.LabelAppID, appID)
			if len(apps) != 1 {
				t.Fatalf("%d Apps carry %s, want the create's one", len(apps), appID)
			}
			row, err := pg.GetApp(ctx, appID)
			if err != nil {
				t.Fatalf("row %s: %v", appID, err)
			}
			if row.CreationPending {
				t.Fatal("the created row is still withheld from the projector")
			}
			if got := rowsNamed(t, row.Name); len(got) != 1 {
				t.Fatalf("%d rows named %q, want one", len(got), row.Name)
			}
			// The next pass converges the create's own App, and makes no other.
			if err := projector.ReconcileOnce(ctx); err != nil {
				t.Fatal(err)
			}
			if after := appsLabeled(t, core.LabelAppID, appID); len(after) != 1 || after[0].UID != apps[0].UID {
				t.Fatalf("Apps after the next pass = %d, want the create's own one", len(after))
			}
		})
	}

	// A completion that commits but answers an error removes the row first,
	// then the App, as a group-linked create's does: neither is left behind.
	t.Run("lost completion", func(t *testing.T) {
		st.failComplete = errors.New("completion committed, acknowledgement lost")
		defer func() { st.failComplete = nil }()
		before := st.completeCalls
		if _, err := svc.Create(ctx, CreateRequest{Name: "race-lost", Image: "nginx:1"}); err == nil {
			t.Fatal("a create whose completion failed succeeded")
		}
		if st.completeCalls != before+1 {
			t.Fatalf("completion ran %d times, want once", st.completeCalls-before)
		}
		if rows := rowsNamed(t, "race-lost"); len(rows) != 0 {
			t.Fatalf("the failed create left its row: %+v", rows)
		}
		if apps := appsLabeled(t, core.LabelServiceName, "race-lost"); len(apps) != 0 {
			t.Fatalf("the failed create left %d Apps", len(apps))
		}
		if err := projector.ReconcileOnce(ctx); err != nil {
			t.Fatal(err)
		}
		if apps := appsLabeled(t, core.LabelServiceName, "race-lost"); len(apps) != 0 {
			t.Fatal("the projector recreated the failed create's App")
		}
	})
}
