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
	"slices"
	"strings"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// A Blueprint plan refuses a group move its apply would refuse: moving an
// env group into an environment while a linked service would still sit
// outside it is a located refusal, not an "environment" update the sync then
// fails. The apply moves services before groups (applyStackEnvGroupMoves runs
// after the service writes), so a service the file moves along reads in its
// target environment by the time the group moves: only a service still
// sitting elsewhere strands the move. The apply side is pinned by
// TestGroupMoveFollowsTheStoredServiceEnvironment (envgroups).

const linkedWebService = `services:
  - name: web
    type: web
    runtime: image
    image: {url: nginx:1}
    plan: starter
    envVars:
      - {fromGroup: cfg}
`

const movedGroup = `envVarGroups:
  - name: cfg
    envVars:
      - {key: LOG_LEVEL, value: info}
`

// splitPlacement nests services under one shop environment and the group
// under another, so the plan judges a move of exactly one of them.
func splitPlacement(svcEnv, groupEnv string) string {
	indent := func(s, prefix string) string {
		lines := strings.SplitAfter(s, "\n")
		for i, line := range lines {
			if line != "" {
				lines[i] = prefix + line
			}
		}
		return strings.Join(lines, "")
	}
	var b strings.Builder
	b.WriteString("projects:\n  - name: shop\n    environments:\n")
	envs := []string{"staging", "production"}
	if svcEnv != "" && svcEnv != "staging" && svcEnv != "production" {
		envs = append(envs, svcEnv)
	}
	if groupEnv != "staging" && groupEnv != "production" && groupEnv != svcEnv {
		envs = append(envs, groupEnv)
	}
	for _, env := range envs {
		b.WriteString("      - name: " + env + "\n")
		if svcEnv != "" && env == svcEnv {
			b.WriteString(indent(linkedWebService, "        "))
		}
		if env == groupEnv {
			b.WriteString(indent(movedGroup, "        "))
		}
	}
	return b.String()
}

// linkedStack is web in shop/staging, linked to cfg in shop/staging.
type linkedStack struct {
	svc    *Service
	ctx    context.Context
	base   client.Client
	groups *fakeEnvGroups
	store  *blueprintGroupingTestStore
}

func newLinkedStack(t *testing.T) linkedStack {
	t.Helper()
	svc, base, _, ctx, st := groupingStackService(t)
	groups := newFakeEnvGroups()
	svc.EnvGroups = groups
	svc.EnvGroupPlacements = func(context.Context) (map[string]string, error) { return groups.environments, nil }
	svc.EnvGroupWritesOwed = groups.writesOwed
	if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: splitPlacement("staging", "staging")}); err != nil {
		t.Fatalf("deploy linked stack: %v", err)
	}
	// The real service commits the link's secret ref onto the App; the fake
	// only logs it, so store what a linked service reads back as.
	app := getTenantApp(t, base, "tea-a", "web")
	app.Spec.EnvFromSecrets = []string{"evg-cfg-env"}
	if err := base.Update(ctx, app); err != nil {
		t.Fatalf("stage the stored link: %v", err)
	}
	return linkedStack{svc: svc, ctx: ctx, base: base, groups: groups, store: st}
}

func strandTestStack(t *testing.T) (*Service, context.Context) {
	t.Helper()
	f := newLinkedStack(t)
	return f.svc, f.ctx
}

// environmentID is the id of the fixture's environment named name.
func (f linkedStack) environmentID(t *testing.T, name string) string {
	t.Helper()
	for _, e := range f.store.environments {
		if e.Name == name {
			return e.ID
		}
	}
	t.Fatalf("fixture has no environment %q", name)
	return ""
}

// applyOnly runs a sync's apply without the plan that precedes it, so a test
// reaches the apply's own guard.
func (f linkedStack) applyOnly(t *testing.T, manifest string) error {
	t.Helper()
	req := DeployRequest{OwnerID: "tea-a", Manifest: manifest}
	st, _, err := compileStack(req)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	ctx := core.WithWorkspace(f.ctx, "tea-a")
	_, err = f.svc.deployParsedStack(ctx, req, st, f.svc.newWorkspaceSnapshot(ctx))
	return err
}

// webMovedAway places web in shop/production or, with ungrouped, in no
// environment, linked to cfg unless unlinked, and declares cfg as groups
// says: nested under staging, where it is, at the top level, or not at all.
func webMovedAway(ungrouped bool, groups string, unlinked ...bool) string {
	web := `
  - name: web
    type: web
    runtime: image
    image: {url: nginx:1}
    plan: starter`
	if len(unlinked) == 0 || !unlinked[0] {
		web += `
    envVars:
      - {fromGroup: cfg}`
	}
	nest := func(s string) string { return strings.ReplaceAll(s, "\n", "\n        ") }
	var staging, production, top, rest string
	switch groups {
	case "staging":
		staging = "\n        envVarGroups:" + nest(`
  - name: cfg
    envVars:
      - {key: LOG_LEVEL, value: info}`)
	case "top":
		top = movedGroup
	}
	if ungrouped {
		rest = "ungrouped:\n  services:" + strings.ReplaceAll(web, "\n", "\n  ") + "\n"
	} else {
		production = "\n        services:" + nest(web)
	}
	return top + "projects:\n  - name: shop\n    environments:\n      - name: staging" + staging +
		"\n      - name: production" + production + "\n" + rest
}

// A sync that moves a service out of its environment while an env group
// there links it, and leaves the group there, is refused as Render's server
// refuses every move of such a service (w1/191), a refusal Render's dashboard
// lists among a Blueprint sync action's errors (w1/248). The plan refuses it,
// located on the service, with the apply's code; so does the apply.
func TestValidateBlueprintRefusesServiceMoveLeavingItsLinkedGroup(t *testing.T) {
	for _, tc := range []struct {
		name      string
		ungrouped bool
		groups    string
	}{
		{"the group declared where it is", false, "staging"},
		{"the group declared at the top level", false, "top"},
		{"the group not in the file", false, ""},
		{"the service ungrouped", true, "staging"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newLinkedStack(t)
			manifest := webMovedAway(tc.ungrouped, tc.groups)
			v, err := f.svc.ValidateBlueprint(f.ctx, "tea-a", manifest, "")
			if err != nil {
				t.Fatalf("validate: %v", err)
			}
			if v.Valid || len(v.Errors) != 1 {
				t.Fatalf("validate = valid=%v errors=%+v, want one refusal", v.Valid, v.Errors)
			}
			got := v.Errors[0]
			if got.Code != core.CodeServiceMoveLinkedEnvGroups || !strings.Contains(derefPath(got.Path), "services[0]") {
				t.Fatalf("refusal = %+v at %v, want %s located on the service", got, derefPath(got.Path), core.CodeServiceMoveLinkedEnvGroups)
			}
			if !strings.HasPrefix(got.Error, `service "web": cannot move service out of environment with linked env groups`) ||
				!strings.Contains(got.Error, `"cfg"`) || !strings.Contains(got.Error, "shop / staging") {
				t.Fatalf("refusal says %q, want Render's words naming the group and where it stays", got.Error)
			}

			staging := f.environmentID(t, "staging")
			err = f.applyOnly(t, manifest)
			var coded *core.CodedError
			if !errors.As(err, &coded) || coded.Code != core.CodeServiceMoveLinkedEnvGroups {
				t.Fatalf("apply = %v, want %s", err, core.CodeServiceMoveLinkedEnvGroups)
			}
			if ids, _ := coded.Params["envGroupIds"].([]string); !slices.Equal(ids, []string{"evg-cfg"}) {
				t.Fatalf("apply refused with groups %v, want [evg-cfg]", coded.Params["envGroupIds"])
			}
			if app := getTenantApp(t, f.base, "tea-a", "web"); app.Labels[core.LabelEnvironment] != staging {
				t.Fatalf("after the refusal web is in %q, want it still in staging (%s)", app.Labels[core.LabelEnvironment], staging)
			}
			for row, placement := range f.store.placements {
				if placement[1] != staging {
					t.Fatalf("after the refusal row %s is in %q, want nothing moved out of staging", row, placement[1])
				}
			}
			if env := f.groups.environments["cfg"]; env != staging {
				t.Fatalf("after the refusal cfg is in %q, want staging", env)
			}
		})
	}
}

// What does not hold the service: a group the file moves along (a co-move,
// which lands both), a group with no environment (it links any service), and
// no link at all. Each plans the move and applies it.
func TestServiceMoveWithoutAHoldingGroupIsPlannedAndApplied(t *testing.T) {
	for _, tc := range []struct {
		name     string
		manifest string
		stage    func(t *testing.T, f linkedStack)
	}{
		{"the group moves along", splitPlacement("production", "production"), nil},
		{"a workspace group", webMovedAway(false, ""), func(t *testing.T, f linkedStack) { f.groups.environments["cfg"] = "" }},
		{"no link", webMovedAway(false, "staging", true), func(t *testing.T, f linkedStack) {
			app := getTenantApp(t, f.base, "tea-a", "web")
			app.Spec.EnvFromSecrets = nil
			if err := f.base.Update(f.ctx, app); err != nil {
				t.Fatalf("drop the stored link: %v", err)
			}
			f.groups.links = nil
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newLinkedStack(t)
			if tc.stage != nil {
				tc.stage(t, f)
			}
			v, err := f.svc.ValidateBlueprint(f.ctx, "tea-a", tc.manifest, "")
			if err != nil || !v.Valid {
				t.Fatalf("validate = %+v err=%v, want the move planned", v.Errors, err)
			}
			if err := f.applyOnly(t, tc.manifest); err != nil {
				t.Fatalf("apply: %v", err)
			}
			production := f.environmentID(t, "production")
			if app := getTenantApp(t, f.base, "tea-a", "web"); app.Labels[core.LabelEnvironment] != production {
				t.Fatalf("after the sync web is in %q, want production (%s)", app.Labels[core.LabelEnvironment], production)
			}
		})
	}
}

// strandRefusal validates manifest and returns its one refusal's message,
// failing unless the refusal carries code: the apply's
// ENV_GROUP_MOVE_LINKED_SERVICES while a linked service stays in the group's
// environment (w1/191), its ENV_GROUP_MOVE_INCOMPATIBLE_SERVICES while one
// lands anywhere else but the group's target.
func strandRefusal(t *testing.T, svc *Service, ctx context.Context, manifest, code string) string {
	t.Helper()
	v, err := svc.ValidateBlueprint(ctx, "tea-a", manifest, "")
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	if v.Valid || len(v.Errors) != 1 {
		t.Fatalf("validate = valid=%v errors=%+v, want one refusal", v.Valid, v.Errors)
	}
	// The plan carries the apply's code, so callers match one refusal on
	// both sides (the apply side is pinned by
	// TestGroupMoveFollowsTheStoredServiceEnvironment).
	if v.Errors[0].Code != code {
		t.Fatalf("refusal code = %q, want the apply's %s", v.Errors[0].Code, code)
	}
	return v.Errors[0].Error
}

func TestValidateBlueprintRefusesStrandedEnvGroupMove(t *testing.T) {
	svc, ctx := strandTestStack(t)

	// The repro: only the group moves, its linked service stays behind.
	// First with the service re-declared where it is, then with the service
	// out of the file entirely: both strand the same link.
	msg := strandRefusal(t, svc, ctx, splitPlacement("staging", "production"), core.CodeEnvGroupMoveLinkedServices)
	if !strings.Contains(msg, "web") || !strings.Contains(msg, "shop / staging") {
		t.Fatalf("stranded move refused with %q, want it to name the service and where it stays", msg)
	}
	msg = strandRefusal(t, svc, ctx, splitPlacement("", "production"), core.CodeEnvGroupMoveLinkedServices)
	if !strings.Contains(msg, "web") {
		t.Fatalf("stranded move refused with %q, want it to name the stranded service", msg)
	}

	// A service the file moves into the same environment moves along: the
	// apply lands both together, so the plan still names the move.
	v, err := svc.ValidateBlueprint(ctx, "tea-a", splitPlacement("production", "production"), "")
	if err != nil {
		t.Fatalf("validate co-move: %v", err)
	}
	if !v.Valid {
		t.Fatalf("co-move refused with %+v, want the move planned", v.Errors)
	}
	if got := plannedUpdates(v.Plan.Actions); got != "update env_var_group cfg: environment; update service web: environment" &&
		got != "update service web: environment; update env_var_group cfg: environment" {
		t.Fatalf("co-move planned %q, want both moves", got)
	}
}

func TestValidateBlueprintRefusesEnvGroupMovePastItsService(t *testing.T) {
	svc, ctx := strandTestStack(t)

	// The service moves to another environment while the group moves to
	// production: they still land apart.
	msg := strandRefusal(t, svc, ctx, `projects:
  - name: shop
    environments:
      - name: staging
      - name: production
        envVarGroups:
          - name: cfg
            envVars:
              - {key: LOG_LEVEL, value: info}
  - name: blog
    environments:
      - name: production
        services:
          - name: web
            type: web
            runtime: image
            image: {url: nginx:1}
            plan: starter
            envVars:
              - {fromGroup: cfg}
`, "ENV_GROUP_MOVE_INCOMPATIBLE_SERVICES")
	if !strings.Contains(msg, "web") {
		t.Fatalf("divergent move refused with %q, want it to name the stranded service", msg)
	}
}

func TestValidateBlueprintRefusesGroupMoveIntoNewEnvironment(t *testing.T) {
	svc, ctx := strandTestStack(t)

	// The target environment does not exist yet: the apply creates it and
	// then refuses the group onto it while the service stays. The plan must
	// refuse, not list a create plus a move the sync cannot finish.
	msg := strandRefusal(t, svc, ctx, splitPlacement("staging", "qa"), core.CodeEnvGroupMoveLinkedServices)
	if !strings.Contains(msg, "web") {
		t.Fatalf("move into a new environment refused with %q, want it to name the stranded service", msg)
	}
}

func TestValidateBlueprintGroupMoveWithoutLinksStillPlans(t *testing.T) {
	svc, _, _, ctx, _ := groupingStackService(t)
	groups := newFakeEnvGroups()
	svc.EnvGroups = groups
	svc.EnvGroupPlacements = func(context.Context) (map[string]string, error) { return groups.environments, nil }
	svc.EnvGroupWritesOwed = groups.writesOwed
	deploy := func(manifest string) {
		t.Helper()
		if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: manifest}); err != nil {
			t.Fatalf("deploy: %v", err)
		}
	}
	// No service links the group: the move plans as before, and the guard
	// adds no refusal.
	deploy(groupedResources(movedGroup, "shop", "staging"))
	v, err := svc.ValidateBlueprint(ctx, "tea-a", groupedResources(movedGroup, "shop", "production"), "")
	if err != nil || !v.Valid || v.Plan == nil {
		t.Fatalf("unlinked move = %+v err=%v, want a valid plan", v, err)
	}
	if got := plannedUpdates(v.Plan.Actions); got != "update env_var_group cfg: environment" {
		t.Fatalf("unlinked move planned %q, want the environment move", got)
	}
	// A brand-new link the file adds from a service staying behind strands
	// the move the same way a stored link does.
	deploy(groupedResources(`services:
  - name: web
    type: web
    runtime: image
    image: {url: nginx:1}
    plan: starter
`, "shop", "staging"))
	msg := strandRefusal(t, svc, ctx, splitPlacement("staging", "production"), core.CodeEnvGroupMoveLinkedServices)
	if !strings.Contains(msg, "web") {
		t.Fatalf("newly linked move refused with %q, want it to name the stranded service", msg)
	}
}

func derefPath(p *string) string {
	if p == nil {
		return "<nil>"
	}
	return *p
}
