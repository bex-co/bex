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
	"os"
	"slices"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// A sync that adds an environment and protects an existing one needs one
// connection of its pool at a time, and saves both.
func TestPGBlueprintGroupingsNeedOneConnection(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	if err := store.Migrate(uri); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := store.NewControlPlanePool(ctx, uri, 1)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	st := store.NewPGStore(pool)
	owner := "bp-groupings-" + id.New(id.Owner)
	ws, err := st.CreateWorkspace(ctx, owner, store.PlanPro, owner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM audit_events WHERE workspace_id = $1`, ws.ID)
		_ = st.DeleteTenant(context.Background(), ws.ID)
	})
	project, err := st.CreateProject(ctx, ws.ID, "platform")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateEnvironment(ctx, project.ID, ws.ID, "production"); err != nil {
		t.Fatal(err)
	}
	svc := &Service{
		Base:  &core.Base{Client: fakeClient(), Namespace: "default", Workspace: fakeWorkspace{owner: ws.ID}, Audit: st, Plans: st},
		Store: st, Blueprints: st, BlueprintGroups: st, BlueprintGroupsTx: st, MaxGroupings: 1000,
	}
	ctx = core.WithIdentity(ctx, core.Identity{Subject: owner, Method: "session"})
	if _, _, err := svc.applyBlueprintGroupings(ctx, []parsedGrouping{
		{projectName: "platform", environmentName: "staging"},
		{projectName: "platform", environmentName: "production", protectedStatus: core.ProtectedStatusProtected, protectionSpecified: true},
	}); err != nil {
		t.Fatalf("applying the groupings on a pool of one connection: %v", err)
	}
	rows, err := st.ListEnvironments(ctx, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range rows {
		got = append(got, e.Name+" "+e.ProtectedStatus)
	}
	slices.Sort(got)
	if want := []string{"production protected", "staging unprotected"}; !slices.Equal(got, want) {
		t.Errorf("environments = %v, want %v", got, want)
	}
}
