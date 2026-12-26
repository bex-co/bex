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
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// createService is an environments service on a query pool of maxConns
// connections, and a project in a Hobby workspace that has no environment yet.
func createService(t *testing.T, maxConns int32) (svc *Service, pg *store.PGStore, project store.Project) {
	t.Helper()
	ctx := context.Background()
	seed, workspaceID, stamp := resourcesWorkspace(t)
	project, err := seed.CreateProject(ctx, workspaceID, "stack-"+stamp)
	if err != nil {
		t.Fatal(err)
	}
	pool, err := store.NewControlPlanePool(ctx, os.Getenv("BEX_TEST_DB_URI"), maxConns)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	pg = store.NewPGStore(pool)
	svc = newService(pg)
	svc.Plans = pg
	svc.MaxGroupings = 1000
	return svc, pg, project
}

// A create needs one connection of its pool at a time.
func TestCreateNeedsOneConnectionPG(t *testing.T) {
	svc, _, project := createService(t, 1)
	ctx, cancel := context.WithTimeout(ctxAs("user-a"), 20*time.Second)
	defer cancel()
	if _, err := svc.Create(ctx, project.ID, "staging"); err != nil {
		t.Fatalf("create on a pool of one connection: %v", err)
	}
}

// A project holds no more environments than its plan includes, however many
// creates decide at once.
func TestCreateHoldsThePlanLimitPG(t *testing.T) {
	svc, pg, project := createService(t, store.APIPoolConns)
	ctx, cancel := context.WithTimeout(ctxAs("user-a"), 60*time.Second)
	defer cancel()
	limit := core.MaxEnvironmentsPerProject(store.PlanHobby)
	errs := make([]error, 2*store.APIPoolConns)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Go(func() { _, errs[i] = svc.Create(ctx, project.ID, fmt.Sprintf("env-%d", i)) })
	}
	wg.Wait()
	created := 0
	for _, err := range errs {
		var refused *core.CodedError
		switch {
		case err == nil:
			created++
		case !errors.As(err, &refused) || refused.Code != core.PlanLimitCode:
			t.Errorf("create = %v, want an environment or %s", err, core.PlanLimitCode)
		}
	}
	rows, err := pg.ListEnvironments(ctx, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if created != limit || len(rows) != limit {
		t.Errorf("%d creates succeeded and the project has %d environments, want %d", created, len(rows), limit)
	}
}
