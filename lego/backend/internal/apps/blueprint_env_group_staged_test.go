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
	"slices"
	"strings"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/envgroups"
	"github.com/bex-co/bex/lego/backend/internal/envgroups/envgroupstest"
	"github.com/bex-co/bex/lego/backend/internal/rollout"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// stagedGroupsWeb is a service with Auto-Deploy off: a group link or unlink on
// it waits for its next deploy.
const stagedGroupsWeb = `services:
  - name: web
    type: web
    runtime: node
    repo: https://github.com/acme/web
    branch: main
    autoDeploy: false
    plan: starter
    buildCommand: npm ci
    startCommand: node old.js
`

// stagedGroupsStack is stagedGroupsWeb over the real env-groups service, grouped
// as grouping wraps it, running group "running" with that group's unlink and
// group "waiting"'s link staged, and no deploy recorded yet.
type stagedGroupsStack struct {
	svc              *Service
	base             client.Client
	st               *blueprintGroupingTestStore
	ctx              context.Context
	running, waiting string
}

func newStagedGroupsStack(t *testing.T, manifest string) stagedGroupsStack {
	t.Helper()
	svc, base, _, ctx, st := groupingStackService(t)
	svc.Store = distinctIDStore{st}
	groups := &envgroups.Service{Base: svc.Base, Store: newMemKV(), Groups: envgroupstest.New(), Environments: st, ServiceEnvironment: st.serviceEnvironment}
	svc.EnvGroups = groups
	svc.EnvGroupWritesOwed = envgroups.GroupWritesOwed(groups)
	svc.EnvGroupPlacements = envgroups.GroupPlacements(groups)
	s := stagedGroupsStack{svc: svc, base: base, st: st, ctx: ctx}
	group := func(name string) string {
		g, err := groups.CreateEnvGroup(ctx, envgroups.CreateEnvGroupRequest{Name: name, OwnerID: "tea-a"})
		if err != nil {
			t.Fatal(err)
		}
		return g.ID
	}
	s.running, s.waiting = group("running"), group("waiting")
	if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: manifest}); err != nil {
		t.Fatal(err)
	}
	web := s.web(t)
	link := func(gid string) {
		if _, err := groups.LinkService(ctx, gid, stackServiceRef(web), envgroups.DeployModeNoDeploy); err != nil {
			t.Fatal(err)
		}
	}
	link(s.running)
	web = s.web(t)
	rollout.PrepareGroupRefsForRelease(web) // as the owner's deploy of the link
	if err := base.Update(ctx, web); err != nil {
		t.Fatal(err)
	}
	if _, err := groups.UnlinkService(ctx, s.running, stackServiceRef(web), envgroups.DeployModeNoDeploy); err != nil {
		t.Fatal(err)
	}
	link(s.waiting)
	st.deployCalls = nil
	return s
}

func (s stagedGroupsStack) web(t *testing.T) *appv1alpha1.App {
	t.Helper()
	web := &appv1alpha1.App{}
	if err := s.base.Get(s.ctx, appKey(t, s.svc, "web"), web); err != nil {
		t.Fatal(err)
	}
	return web
}

// w36/034: a Blueprint sync that deploys a service is one of its deploys, so it
// releases the env-group links and unlinks that waited for one, as a manual
// deploy, a git push and a deploying setting save do. A sync that starts no
// deploy leaves them waiting. A group whose unlink waits and that the file
// declares stays: the sync links it again, and never ships a release without it.
func TestABlueprintSyncThatDeploysShipsTheGroupLinksThatWaited(t *testing.T) {
	changed := strings.Replace(stagedGroupsWeb, "node old.js", "node new.js", 1)
	oldSet := func(s stagedGroupsStack) []string { return []string{s.running} }
	newSet := func(s stagedGroupsStack) []string { return []string{s.waiting} }
	for name, tc := range map[string]struct {
		manifest  string
		suspended bool
		deploys   int
		runs      func(s stagedGroupsStack) []string
		staged    bool
	}{
		"a changed service":                     {manifest: changed, deploys: 1, runs: newSet},
		"the file declares the link that waits": {manifest: changed + "    envVars: [{fromGroup: waiting}]\n", deploys: 1, runs: newSet},
		"the file declares the group whose unlink waits": {
			manifest: changed + "    envVars: [{fromGroup: running}]\n", deploys: 1,
			runs: func(s stagedGroupsStack) []string { return []string{s.running, s.waiting} },
		},
		"a suspended service": {manifest: changed, suspended: true, runs: oldSet, staged: true},
		"nothing changed":     {manifest: stagedGroupsWeb, runs: oldSet, staged: true},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStagedGroupsStack(t, stagedGroupsWeb)
			if tc.suspended {
				web := s.web(t)
				web.Spec.Suspended = true
				if err := s.base.Update(s.ctx, web); err != nil {
					t.Fatal(err)
				}
			}
			var released []string
			writes := observeAppWrites(s.svc, s.base)
			if _, err := s.svc.DeployStack(s.ctx, DeployRequest{OwnerID: "tea-a", Manifest: tc.manifest}); err != nil {
				t.Fatal(err)
			}
			// The release is the first write that starts the new command.
			for _, a := range writes.stored {
				if a.Spec.StartCommand == "node new.js" {
					released = a.Spec.EnvFromSecrets
					break
				}
			}
			web, want := s.web(t), tc.runs(s)
			if tc.deploys == 1 && !slices.Equal(released, suffixed(want, "-env")) {
				t.Errorf("the sync's release runs %v, want %v", released, suffixed(want, "-env"))
			}
			if !slices.Equal(web.Spec.EnvFromSecrets, suffixed(want, "-env")) || !slices.Equal(web.Spec.FilesFromSecrets, suffixed(want, "-files")) {
				t.Errorf("groups = %v %v, want those of %v", web.Spec.EnvFromSecrets, web.Spec.FilesFromSecrets, want)
			}
			if got := web.Annotations[appv1alpha1.AnnotationPendingGroupLinks]; (got != "") != tc.staged {
				t.Errorf("still staged: %q, want staged %v", got, tc.staged)
			}
			if len(s.st.deployCalls) != tc.deploys {
				t.Errorf("deploys = %+v, want %d", s.st.deployCalls, tc.deploys)
			}
		})
	}
}

// A group the sync moves is linked once it has moved, and its waiting unlink
// holds until then: for the release, or after it when a service the sync writes
// later still holds the group.
func TestABlueprintSyncKeepsAMovingGroupWhoseUnlinkWaits(t *testing.T) {
	t.Run("the group moves first", func(t *testing.T) { syncMovingGroupWhoseUnlinkWaits(t, "") })
	t.Run("another service holds the group", func(t *testing.T) {
		syncMovingGroupWhoseUnlinkWaits(t, "    domains: [www.example.com]\n"+strings.ReplaceAll(addedGroupHolder, "shared", "running"))
	})
}

// syncMovingGroupWhoseUnlinkWaits runs the sync with rest after web's own fields.
func syncMovingGroupWhoseUnlinkWaits(t *testing.T, rest string) {
	t.Helper()
	grouped := func(environment, command string) string {
		resources := "envVarGroups:\n  - name: running\n    envVars: [{key: LOG_LEVEL, value: info}]\n" +
			strings.Replace(stagedGroupsWeb, "node old.js", command, 1) + "    envVars: [{fromGroup: running}]\n" + rest
		return groupedResources(resources, "shop", environment)
	}
	s := newStagedGroupsStack(t, grouped("staging", "node old.js"))
	writes := observeAppWrites(s.svc, s.base)
	if _, err := s.svc.DeployStack(s.ctx, DeployRequest{OwnerID: "tea-a", Manifest: grouped("production", "node new.js")}); err != nil {
		t.Fatal(err)
	}
	want := suffixed([]string{s.running, s.waiting}, "-env")
	for _, a := range writes.stored {
		if a.Spec.StartCommand == "node new.js" && !slices.Equal(a.Spec.EnvFromSecrets, want) {
			t.Errorf("the sync's release runs %v, want %v throughout", a.Spec.EnvFromSecrets, want)
		}
	}
	web := s.web(t)
	if got := web.Annotations[appv1alpha1.AnnotationPendingGroupLinks]; got != "" || !slices.Equal(web.Spec.EnvFromSecrets, want) {
		t.Errorf("after the sync groups = %v, staged %q; want %v and nothing staged", web.Spec.EnvFromSecrets, got, want)
	}
	if got, want := labelsAt(web), groupingAt(t, s.st, "shop", "production"); got != want {
		t.Errorf("web is in %q, want the sync's move into %q", got, want)
	}
}

// A sync that changes a build source and links it to a group links first, and
// a link to a build source always waits for its next build: the one this sync
// starts. A group in an environment, which links no build source, leaves it
// first (w36/036).
func TestABlueprintSyncBuildsASourceWithTheGroupItAdds(t *testing.T) {
	t.Run("a group in no environment", func(t *testing.T) { syncBuildSourceAddingGroup(t, "") })
	t.Run("a group the sync takes out of its environment", func(t *testing.T) { syncBuildSourceAddingGroup(t, "env-staging") })
}

func syncBuildSourceAddingGroup(t *testing.T, environment string) {
	t.Helper()
	svc, st, ctx := newBuildSourceService(t)
	groups := &envgroups.Service{
		Base: svc.Base, Store: newMemKV(), Groups: envgroupstest.New(),
		EnvironmentWorkspace: func(context.Context, string) (string, error) { return "tea-a", nil },
	}
	svc.EnvGroups = groups
	svc.EnvGroupPlacements = envgroups.GroupPlacements(groups)
	group, err := groups.CreateEnvGroup(ctx, envgroups.CreateEnvGroupRequest{Name: "shared", OwnerID: "tea-a"})
	if err != nil {
		t.Fatal(err)
	}
	apply := func(manifest string) *appv1alpha1.App {
		t.Helper()
		res, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: manifest})
		if err != nil || len(res.BuildSources) != 1 {
			t.Fatalf("build sources = %+v, %v", res.BuildSources, err)
		}
		return getTenantApp(t, svc.Client, "tea-a", res.BuildSources[0].ID)
	}
	apply(buildSourceBlueprint)
	st.deployCalls = nil
	ungrouped := ""
	if environment != "" {
		if err := groups.SetGroupEnvironment(ctx, "shared", environment); err != nil {
			t.Fatal(err)
		}
		ungrouped = "ungrouped:\n  envVarGroups:\n    - name: shared\n      envVars: [{key: LOG_LEVEL, value: info}]\n"
	}
	mono := apply(strings.Replace(strings.Replace(buildSourceBlueprint, "npm ci && npm run build", "npm ci && npm run dist", 1),
		"      envVars:\n", "      envVars:\n        - fromGroup: shared\n", 1) + ungrouped)
	if got := mono.Annotations[appv1alpha1.AnnotationPendingGroupLinks]; got != "" || !slices.Equal(mono.Spec.EnvFromSecrets, []string{group.ID + "-env"}) {
		t.Errorf("the build runs with groups %v, staged %q; want %s and nothing staged", mono.Spec.EnvFromSecrets, got, group.ID)
	}
	if len(st.deployCalls) != 1 {
		t.Errorf("builds = %+v, want one", st.deployCalls)
	}
}

func suffixed(ids []string, suffix string) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = id + suffix
	}
	return out
}
