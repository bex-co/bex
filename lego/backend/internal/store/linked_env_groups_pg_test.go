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
	"slices"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// w1/191: as on Render, a service does not leave an environment while an env
// group scoped to that environment links it, whichever placement write moves
// it: an environment's add, removal or full list, or a project's list. The
// write refuses with Render's words and changes nothing, the other services
// it names included. A workspace group holds no service, and a link that names
// the service by its old name holds it as its srv- id does.
func TestPGServiceLinkedToItsEnvironmentsGroupStays(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	tenant := lifecycleTenant(t, st, "linked-groups")
	project, err := st.CreateProject(ctx, tenant.ID, "shop")
	if err != nil {
		t.Fatal(err)
	}
	staging, err := st.CreateEnvironment(ctx, project.ID, tenant.ID, "staging")
	if err != nil {
		t.Fatal(err)
	}
	production, err := st.CreateEnvironment(ctx, project.ID, tenant.ID, "production")
	if err != nil {
		t.Fatal(err)
	}
	app := func(name string) App {
		t.Helper()
		a, err := st.CreateApp(ctx, App{TenantID: tenant.ID, Name: name, Image: "nginx:1", Type: "web_service", Branch: "main", Port: 80, Replicas: 1, Tier: "starter"})
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	web, worker := app("web"), app("worker")
	if _, err := st.ChangeEnvironmentServices(ctx, staging.ID, project.ID, tenant.ID, []string{web.ID, worker.ID}, true, nil); err != nil {
		t.Fatal(err)
	}
	group := func(name, environmentID string, links ...string) EnvGroup {
		t.Helper()
		now := time.Now().UTC()
		g, err := st.InsertEnvGroup(ctx, EnvGroup{ID: ids.New(ids.EnvGroup), TenantID: tenant.ID, Name: name,
			EnvironmentID: environmentID, ServiceLinks: links, CreatedAt: now, UpdatedAt: now})
		if err != nil {
			t.Fatal(err)
		}
		return g
	}
	cfg := group("cfg", staging.ID, web.ID)
	group("shared", "", web.ID, worker.ID)
	group("unrelated", production.ID)

	environmentOf := func(a App) string {
		t.Helper()
		got, err := st.GetApp(ctx, a.ID)
		if err != nil {
			t.Fatal(err)
		}
		return got.EnvironmentID
	}
	refused := func(step string, err error, want ...string) {
		t.Helper()
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != core.CodeServiceMoveLinkedEnvGroups || !errors.Is(err, core.ErrBadRequest) {
			t.Fatalf("%s = %v, want %s", step, err, core.CodeServiceMoveLinkedEnvGroups)
		}
		if coded.Error() != "cannot move service out of environment with linked env groups" {
			t.Fatalf("%s message = %q, want Render's", step, coded.Error())
		}
		if got := coded.Params["serviceIds"]; !slices.Equal(got.([]string), want) {
			t.Fatalf("%s names services %v, want %v", step, got, want)
		}
		if web, worker := environmentOf(web), environmentOf(worker); web != staging.ID || worker != staging.ID {
			t.Fatalf("after the refused %s, web is in %q and worker in %q, want both left in staging", step, web, worker)
		}
	}

	_, err = st.ChangeEnvironmentServices(ctx, production.ID, project.ID, tenant.ID, []string{web.ID, worker.ID}, true, nil)
	refused("an add to another environment", err, web.ID)
	var coded *core.CodedError
	if errors.As(err, &coded) && !slices.Equal(coded.Params["envGroupIds"].([]string), []string{cfg.ID}) {
		t.Fatalf("the refusal names groups %v, want [%s]", coded.Params["envGroupIds"], cfg.ID)
	}
	_, err = st.SetEnvironmentServices(ctx, production.ID, project.ID, tenant.ID, []string{web.ID}, nil)
	refused("another environment's full list", err, web.ID)
	_, err = st.ChangeEnvironmentServices(ctx, staging.ID, project.ID, tenant.ID, []string{web.ID}, false, nil)
	refused("a removal", err, web.ID)
	_, err = st.SetEnvironmentServices(ctx, staging.ID, project.ID, tenant.ID, []string{worker.ID}, nil)
	refused("a full list that drops it", err, web.ID)
	_, err = st.SetProjectServices(ctx, project.ID, tenant.ID, []string{worker.ID}, nil)
	refused("a project's list that drops it", err, web.ID)

	// worker's only group is the workspace's: it moves.
	if _, err := st.ChangeEnvironmentServices(ctx, production.ID, project.ID, tenant.ID, []string{worker.ID}, true, nil); err != nil {
		t.Fatalf("moving a service only a workspace group links = %v", err)
	}
	// A link that names worker by name holds it in production.
	group("legacy", production.ID, worker.Name)
	_, err = st.ChangeEnvironmentServices(ctx, staging.ID, project.ID, tenant.ID, []string{worker.ID}, true, nil)
	var legacy *core.CodedError
	if !errors.As(err, &legacy) || legacy.Code != core.CodeServiceMoveLinkedEnvGroups {
		t.Fatalf("moving a service a group links by name = %v, want %s", err, core.CodeServiceMoveLinkedEnvGroups)
	}

	// Unlinked, web moves.
	cfg.ServiceLinks = nil
	if _, err := st.UpdateEnvGroupMeta(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	if _, err := st.ChangeEnvironmentServices(ctx, production.ID, project.ID, tenant.ID, []string{web.ID}, true, nil); err != nil {
		t.Fatalf("moving web once unlinked = %v", err)
	}
	if got := environmentOf(web); got != production.ID {
		t.Fatalf("web is in %q, want production", got)
	}
}
