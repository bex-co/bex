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

package store

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
)

// addSiblingEnvironment gives env's project another environment, so a test may
// delete env: a project's only environment cannot be deleted (w1/181).
func addSiblingEnvironment(t *testing.T, st *PGStore, env Environment) {
	t.Helper()
	if _, err := st.CreateEnvironment(context.Background(), env.ProjectID, env.TenantID, "sibling"); err != nil {
		t.Fatal(err)
	}
}

// w1/181: a project keeps at least one environment, as on Render. The store
// refuses deleting the only one, and two concurrent deletes of a project's
// last two environments take turns on the project's lock, so exactly one wins
// whichever of them commits first.
func TestPGDeleteEnvironmentKeepsAProjectsLastEnvironment(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	tenant := lifecycleTenant(t, st, "last-environment")
	project, err := st.CreateProject(ctx, tenant.ID, "last-environment")
	if err != nil {
		t.Fatal(err)
	}
	only, err := st.CreateEnvironment(ctx, project.ID, tenant.ID, "production")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteEnvironment(ctx, only.ID); !errors.Is(err, ErrLastEnvironment) || !errors.Is(err, ErrConflict) {
		t.Fatalf("delete of the only environment = %v, want ErrLastEnvironment", err)
	}
	if _, err := st.GetEnvironment(ctx, only.ID); err != nil {
		t.Fatalf("the refused environment is gone: %v", err)
	}

	for round := range 5 {
		other, err := st.CreateEnvironment(ctx, project.ID, tenant.ID, fmt.Sprintf("staging-%d", round))
		if err != nil {
			t.Fatal(err)
		}
		pair := []string{only.ID, other.ID}
		errs := make([]error, len(pair))
		var start, done sync.WaitGroup
		start.Add(1)
		for i, id := range pair {
			done.Add(1)
			go func() {
				defer done.Done()
				start.Wait()
				errs[i] = st.DeleteEnvironment(ctx, id)
			}()
		}
		start.Done()
		done.Wait()
		var refused int
		for i, err := range errs {
			switch {
			case err == nil:
			case errors.Is(err, ErrLastEnvironment):
				refused++
				only.ID = pair[i]
			default:
				t.Fatalf("round %d: delete of %s = %v", round, pair[i], err)
			}
		}
		left, err := st.ListEnvironments(ctx, project.ID)
		if err != nil {
			t.Fatal(err)
		}
		if refused != 1 || len(left) != 1 || left[0].ID != only.ID {
			t.Fatalf("round %d: %d refused, %d left (%+v); want one of each", round, refused, len(left), left)
		}
	}
}
