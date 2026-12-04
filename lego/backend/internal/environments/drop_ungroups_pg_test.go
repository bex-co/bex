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
	"slices"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w1/m764 t001 against the real store: a service an environment's full list
// drops reads back with neither environment nor project, and the project no
// longer lists it, on REST, GraphQL and MCP alike.
func TestEnvironmentListDropUngroupsAServiceOnEverySurfacePG(t *testing.T) {
	for surface, write := range environmentListSurfaces {
		t.Run(surface, func(t *testing.T) {
			pg, workspaceID, stamp := resourcesWorkspace(t)
			ctx := context.Background()
			project, err := pg.CreateProject(ctx, workspaceID, "stack-"+stamp)
			if err != nil {
				t.Fatal(err)
			}
			staging, err := pg.CreateEnvironment(ctx, project.ID, workspaceID, "staging")
			if err != nil {
				t.Fatal(err)
			}
			web := createPlacementApp(t, pg, workspaceID, "web-"+stamp)
			worker := createPlacementApp(t, pg, workspaceID, "worker-"+stamp)
			svc, _ := newServiceWithClient(pg, sampleApp(web.ID), sampleApp(worker.ID))
			stagingID := ids.EnvironmentPublicID(staging.ID)

			write(t, svc, stagingID, "serviceIds", []string{web.ID, worker.ID})
			write(t, svc, stagingID, "serviceIds", []string{worker.ID})

			if row, err := pg.GetApp(ctx, web.ID); err != nil || row.EnvironmentID != "" || row.ProjectID != "" {
				t.Errorf("dropped service: environment %q project %q (%v), want ungrouped", row.EnvironmentID, row.ProjectID, err)
			}
			if row, err := pg.GetApp(ctx, worker.ID); err != nil || row.EnvironmentID != staging.ID || row.ProjectID != project.ID {
				t.Errorf("kept service: environment %q project %q (%v), want %s in %s", row.EnvironmentID, row.ProjectID, err, staging.ID, project.ID)
			}
			members, err := pg.ListServicesForProjects(ctx, []string{project.ID})
			if err != nil || !slices.Equal(members[project.ID], []string{worker.ID}) {
				t.Errorf("project services = %v (%v), want only %s", members[project.ID], err, worker.ID)
			}
		})
	}
}

// An environment's delete leaves none of its services in the project with no
// environment, also when no service deleter is wired (w1/m764 t001).
func TestEnvironmentDeleteWithoutAServiceDeleterUngroupsItsServicesPG(t *testing.T) {
	pg, workspaceID, stamp := resourcesWorkspace(t)
	ctx := context.Background()
	project, err := pg.CreateProject(ctx, workspaceID, "stack-"+stamp)
	if err != nil {
		t.Fatal(err)
	}
	staging, err := pg.CreateEnvironment(ctx, project.ID, workspaceID, "staging")
	if err != nil {
		t.Fatal(err)
	}
	// The sibling lets staging go: a project's only environment cannot be
	// deleted (w1/181).
	if _, err := pg.CreateEnvironment(ctx, project.ID, workspaceID, "production"); err != nil {
		t.Fatal(err)
	}
	web := createPlacementApp(t, pg, workspaceID, "web-"+stamp)
	svc, cl := newServiceWithClient(pg, sampleApp(web.ID))
	stagingID := ids.EnvironmentPublicID(staging.ID)
	if _, err := svc.SetServices(ctxAs("user-a"), stagingID, []string{web.ID}); err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(ctxAs("user-a"), stagingID); err != nil {
		t.Fatal(err)
	}
	if row, err := pg.GetApp(ctx, web.ID); err != nil || row.EnvironmentID != "" || row.ProjectID != "" {
		t.Errorf("service after its environment's delete: environment %q project %q (%v), want ungrouped", row.EnvironmentID, row.ProjectID, err)
	}
	if cr := getApp(t, cl, web.ID); cr.Labels[core.LabelEnvironment] != "" {
		t.Errorf("service kept the deleted environment's label: %v", cr.Labels)
	}
}

func createPlacementApp(t *testing.T, pg *store.PGStore, workspaceID, name string) store.App {
	t.Helper()
	app, err := pg.CreateApp(context.Background(), store.App{TenantID: workspaceID, Name: name, Image: "traefik/whoami", Branch: "main", Port: 80, Replicas: 1, Tier: "starter"})
	if err != nil {
		t.Fatal(err)
	}
	return app
}
