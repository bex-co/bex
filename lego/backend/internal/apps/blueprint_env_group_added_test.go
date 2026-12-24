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
	"github.com/bex-co/bex/lego/backend/internal/envgroups"
	"github.com/bex-co/bex/lego/backend/internal/envgroups/envgroupstest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/rollout"
	"github.com/bex-co/bex/lego/backend/internal/secrets"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// addedGroupStack is a stack service over the real env-groups service, which
// opens deploys in the same store and reads a service's environment from its
// row, as production wires both.
type addedGroupStack struct {
	svc    *Service
	groups *envgroups.Service
	base   client.Client
	st     *blueprintGroupingTestStore
	env    *secrets.Service
	ctx    context.Context
	shared string // the id of the env group "shared"
}

// distinctIDStore mints each service an id of its own, as store.CreateApp does.
type distinctIDStore struct{ *blueprintGroupingTestStore }

func (s distinctIDStore) CreateApp(ctx context.Context, a store.App) (store.App, error) {
	row, err := s.blueprintGroupingTestStore.CreateApp(ctx, a)
	if err != nil {
		return row, err
	}
	row.ID = ids.New(store.ServiceIDKind(a.Type))
	s.appCreates[len(s.appCreates)-1].ID = row.ID
	return row, nil
}

func newAddedGroupStack(t *testing.T) addedGroupStack {
	t.Helper()
	svc, base, _, ctx, st := groupingStackService(t)
	svc.Store = distinctIDStore{st}
	kv := newMemKV()
	groups := &envgroups.Service{
		Base: svc.Base, Store: kv, Groups: envgroupstest.New(), Environments: st, Rollout: &rollout.Tracker{Store: st},
		ServiceEnvironment: func(_ context.Context, appID string) (string, error) {
			if placed, ok := st.placements[appID]; ok {
				return placed[1], nil
			}
			for _, row := range st.appCreates {
				if row.ID == appID {
					return row.EnvironmentID, nil
				}
			}
			return "", core.ErrNotFound
		},
	}
	svc.EnvGroups = groups
	svc.EnvGroupWritesOwed = envgroups.GroupWritesOwed(groups)
	svc.EnvGroupPlacements = envgroups.GroupPlacements(groups)
	sec := &secrets.Service{Base: svc.Base, Store: kv, Rollout: groups.Rollout}
	svc.EnvSeeder, svc.EnvNames, svc.EnvCopier = sec, sec, secrets.NewEnvCopier(sec)
	svc.CreateSecrets = secrets.NewCreateSecretsSeeder(sec)
	g, err := groups.CreateEnvGroup(ctx, envgroups.CreateEnvGroupRequest{Name: "shared", OwnerID: "tea-a"})
	if err != nil {
		t.Fatal(err)
	}
	return addedGroupStack{svc: svc, groups: groups, base: base, st: st, env: sec, ctx: ctx, shared: g.ID}
}

func (s addedGroupStack) sync(t *testing.T, manifest string) {
	t.Helper()
	if _, err := s.svc.DeployStack(s.ctx, DeployRequest{OwnerID: "tea-a", Manifest: manifest}); err != nil {
		t.Fatal(err)
	}
}

func (s addedGroupStack) web(t *testing.T) *appv1alpha1.App {
	t.Helper()
	return getTenantApp(t, s.base, "tea-a", "web")
}

// observed runs one sync of manifest and returns the trigger of each deploy it
// opened on web and the env groups of each release it stamped there.
func (s addedGroupStack) observed(t *testing.T, manifest string) (triggers []string, releases [][]string) {
	t.Helper()
	s.st.deployCalls = nil
	running := ""
	var apps appv1alpha1.AppList
	if err := s.base.List(s.ctx, &apps); err != nil {
		t.Fatal(err)
	}
	for _, a := range apps.Items {
		if a.Labels[core.LabelServiceName] == "web" {
			running = a.Spec.RestartedAt
		}
	}
	writes := observeAppWrites(s.svc, s.base)
	s.sync(t, manifest)
	web := s.web(t)
	for _, d := range s.st.deployCalls {
		if d.AppID == managedAppID(web) {
			triggers = append(triggers, d.Trigger)
		}
	}
	for _, a := range writes.stored {
		if a.Name == web.Name && a.Spec.RestartedAt != running {
			running = a.Spec.RestartedAt
			releases = append(releases, a.Spec.EnvFromSecrets)
		}
	}
	return triggers, releases
}

// requireLinked checks that web runs group "shared", that nothing waits for its
// next deploy, and that the group lists it.
func (s addedGroupStack) requireLinked(t *testing.T) {
	t.Helper()
	web := s.web(t)
	if want := s.shared; !slices.Equal(web.Spec.EnvFromSecrets, []string{want + "-env"}) || !slices.Equal(web.Spec.FilesFromSecrets, []string{want + "-files"}) {
		t.Errorf("groups = %v %v, want those of %s", web.Spec.EnvFromSecrets, web.Spec.FilesFromSecrets, want)
	}
	if got := web.Annotations[appv1alpha1.AnnotationPendingGroupLinks]; got != "" {
		t.Errorf("still waiting for the next deploy: %s", got)
	}
	g, err := s.groups.GetEnvGroup(s.ctx, s.shared)
	if err != nil || len(g.ServiceLinks) != 1 {
		t.Errorf("the group's services = %+v, %v; want web", g.ServiceLinks, err)
	}
}

const (
	addedGroupRepo = `services:
  - name: web
    type: web
    runtime: node
    repo: https://github.com/acme/web
    branch: main
    autoDeploy: true
    plan: starter
    buildCommand: npm ci
    startCommand: node old.js
`
	addedGroupImage = `services:
  - name: web
    type: web
    runtime: image
    image: {url: nginx:1}
    plan: starter
    healthCheckPath: /old.js
`
	addsShared    = "    envVars: [{fromGroup: shared}]\n"
	declareShared = "envVarGroups:\n  - name: shared\n    envVars: [{key: LOG_LEVEL, value: info}]\n"
)

// w36/035: a Blueprint sync that changes a service and adds an env group to it
// opens one deploy, the sync's own, whose release has the group. The sync used
// to deploy the service first and link the group after: with Auto-Deploy off
// that release ran without the group, and otherwise the link opened a second
// deploy that replaced the first.
func TestABlueprintSyncThatChangesAServiceDeploysItOnceWithTheGroupItAdds(t *testing.T) {
	changed := func(manifest string) string { return strings.Replace(manifest, "old.js", "new.js", 1) + addsShared }
	gated := strings.Replace(addedGroupRepo, "autoDeploy: true", "autoDeploy: false", 1)
	for name, tc := range map[string]struct {
		before, after string
		setup         func(t *testing.T, s addedGroupStack)
	}{
		"Auto-Deploy on":                   {before: addedGroupRepo, after: changed(addedGroupRepo)},
		"Auto-Deploy off":                  {before: gated, after: changed(gated)},
		"an image service":                 {before: addedGroupImage, after: changed(addedGroupImage)},
		"a sync that turns Auto-Deploy on": {before: gated, after: changed(addedGroupRepo)},
		"a group whose unlink waits": {before: addedGroupRepo, after: changed(addedGroupRepo), setup: func(t *testing.T, s addedGroupStack) {
			web := s.web(t)
			if _, err := s.groups.LinkService(s.ctx, s.shared, stackServiceRef(web), envgroups.DeployModeDeployOnly); err != nil {
				t.Fatal(err)
			}
			if _, err := s.groups.UnlinkService(s.ctx, s.shared, stackServiceRef(web), envgroups.DeployModeNoDeploy); err != nil {
				t.Fatal(err)
			}
		}},
		"a group in the service's environment": {
			before: groupedResources(declareShared+addedGroupImage, "shop", "production"),
			after:  groupedResources(declareShared+changed(addedGroupImage), "shop", "production"),
		},
		"a group the sync places in the service's environment": {
			before: groupedResources(addedGroupImage, "shop", "production"),
			after:  groupedResources(declareShared+changed(addedGroupImage), "shop", "production"),
		},
		"a service and a group the sync moves in together": {
			before: groupedResources(addedGroupImage, "shop", "staging"),
			after:  groupedResources(declareShared+changed(addedGroupImage), "shop", "production"),
		},
		"a service the sync moves to the group's environment": {
			before: groupedResources(addedGroupImage, "shop", "staging") + declareShared,
			setup: func(t *testing.T, s addedGroupStack) {
				if err := s.groups.SetGroupEnvironment(s.ctx, "shared", storageEnvID(t, s.st, "shop", "production")); err != nil {
					t.Fatal(err)
				}
			},
			after: groupedResources(changed(addedGroupImage), "shop", "production"),
		},
		"a group and a service that stay out of every environment": {
			before: groupedResources(declareShared+addedGroupImage, "", ""),
			after:  groupedResources(declareShared+changed(addedGroupImage), "", ""),
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := newAddedGroupStack(t)
			s.sync(t, tc.before)
			if tc.setup != nil {
				tc.setup(t, s)
			}
			triggers, releases := s.observed(t, tc.after)
			if !slices.Equal(triggers, []string{store.TriggerBlueprintSync}) {
				t.Errorf("deploys = %v, want the sync's one", triggers)
			}
			if len(releases) != 1 || !slices.Equal(releases[0], []string{s.shared + "-env"}) {
				t.Errorf("releases ran groups %v, want one release with %s", releases, s.shared)
			}
			s.requireLinked(t)
			if triggers, releases := s.observed(t, tc.after); len(triggers)+len(releases) != 0 {
				t.Errorf("the same sync again opened %v (releases %v), want none", triggers, releases)
			}
		})
	}
}

// A sync that adds an env group and changes nothing else on the service still
// deploys it by the Auto-Deploy rule, and one that deploys nothing leaves the
// link waiting.
func TestABlueprintSyncThatOnlyAddsAGroupKeepsTheAutoDeployRule(t *testing.T) {
	gated := strings.Replace(addedGroupRepo, "autoDeploy: true", "autoDeploy: false", 1)
	changed := strings.Replace(addedGroupImage, "old.js", "new.js", 1)
	for name, tc := range map[string]struct {
		before, after string
		suspended     bool
		triggers      []string
		staged        bool
	}{
		"Auto-Deploy on":                {before: addedGroupRepo, after: addedGroupRepo + addsShared, triggers: []string{store.TriggerBlueprintSync}},
		"Auto-Deploy off":               {before: gated, after: gated + addsShared, staged: true},
		"a changed service, suspended":  {before: addedGroupImage, after: changed + addsShared, suspended: true},
		"a changed service, waits also": {before: gated, after: strings.Replace(gated, "old.js", "new.js", 1) + addsShared, suspended: true, staged: true},
	} {
		t.Run(name, func(t *testing.T) {
			s := newAddedGroupStack(t)
			s.sync(t, tc.before)
			if tc.suspended {
				web := s.web(t)
				web.Spec.Suspended = true
				if err := s.base.Update(s.ctx, web); err != nil {
					t.Fatal(err)
				}
			}
			if triggers, _ := s.observed(t, tc.after); !slices.Equal(triggers, tc.triggers) {
				t.Errorf("deploys = %v, want %v", triggers, tc.triggers)
			}
			web := s.web(t)
			if got := web.Annotations[appv1alpha1.AnnotationPendingGroupLinks]; (got != "") != tc.staged {
				t.Errorf("waiting links = %q, want waiting %v", got, tc.staged)
			}
			if env, _ := rollout.EffectiveGroupSecrets(web); !slices.Equal(env, []string{s.shared + "-env"}) {
				t.Errorf("the service will run groups %v, want %s", env, s.shared)
			}
		})
	}
}

// w34-routine/577: the deploy a sync's link opens is the sync's own and names
// it, whether the link goes with the service's write or waits for the group to
// leave another environment. It used to read as an owner's settings edit. An
// owner's own link still does.
func TestADeployABlueprintSyncsLinkOpensNamesTheSync(t *testing.T) {
	gated := strings.Replace(addedGroupRepo, "autoDeploy: true", "autoDeploy: false", 1)
	for _, surface := range []string{"REST", "GraphQL", "MCP"} {
		for name, tc := range map[string]struct {
			before, after string
			groupIn       string // the "shop" environment "shared" starts in
			waits         bool
		}{
			"Auto-Deploy on":  {before: addedGroupRepo, after: addedGroupRepo + addsShared},
			"Auto-Deploy off": {before: gated, after: gated + addsShared, waits: true},
			"a group that moves in with the service": {
				before:  groupedResources(addedGroupImage, "shop", "staging"),
				after:   groupedResources(declareShared+addedGroupImage+addsShared, "shop", "staging"),
				groupIn: "production",
			},
		} {
			t.Run(surface+"/"+name, func(t *testing.T) {
				s := newAddedGroupStack(t)
				s.svc.Blueprints = newFakeBlueprintStore()
				s.svc.GitFetcher = multiPathFetcher{byPath: map[string]string{pathSite: tc.before}}
				bp := connectA(t, s.svc)
				if tc.groupIn != "" {
					if err := s.groups.SetGroupEnvironment(s.ctx, "shared", storageEnvID(t, s.st, "shop", tc.groupIn)); err != nil {
						t.Fatal(err)
					}
				}

				s.st.deployCalls = nil
				syncBlueprintOnSurface(t, s.svc, surface, bp.ID, tc.after)
				web := s.web(t)
				if tc.waits {
					if len(s.st.deployCalls) != 0 || web.Annotations[appv1alpha1.AnnotationPendingGroupLinks] == "" {
						t.Fatalf("deploys = %+v, annotations %v; want the link waiting", s.st.deployCalls, web.Annotations)
					}
					return
				}
				if len(s.st.deployCalls) != 1 {
					t.Fatalf("deploys = %+v, want one", s.st.deployCalls)
				}
				if d := s.st.deployCalls[0]; d.AppID != managedAppID(web) || d.Trigger != store.TriggerBlueprintSync || d.BlueprintID != bp.ID || d.BlueprintSyncID == "" {
					t.Errorf("deploy = %+v, want web's, naming the sync", d)
				}
				s.requireLinked(t)

				if _, err := s.groups.UnlinkService(s.ctx, s.shared, stackServiceRef(web), envgroups.DeployModeNoDeploy); err != nil {
					t.Fatal(err)
				}
				s.st.deployCalls = nil
				if _, err := s.groups.LinkService(s.ctx, s.shared, stackServiceRef(web), envgroups.DeployModeDeployOnly); err != nil {
					t.Fatal(err)
				}
				if len(s.st.deployCalls) != 1 || s.st.deployCalls[0].Trigger != store.TriggerConfigChange {
					t.Errorf("an owner's link opened %+v, want one config_change", s.st.deployCalls)
				}
			})
		}
	}
}

// A service the sync creates in an environment has the group the file declares
// beside it from its first deploy, its only one.
func TestABlueprintCreatesAServiceWithItsEnvironmentsGroupInOneDeploy(t *testing.T) {
	s := newAddedGroupStack(t)
	triggers, releases := s.observed(t, groupedResources(declareShared+addedGroupImage+addsShared, "shop", "production"))
	if len(triggers) != 0 || len(releases) != 0 {
		t.Errorf("after the first deploy the sync opened %v (releases %v), want none", triggers, releases)
	}
	s.requireLinked(t)
}

// A service that copies a sibling's generated value is updated after its
// siblings, with its copies. The group it adds goes with that update, or with
// the copies' own deploy when only they changed.
func TestABlueprintSyncThatCopiesAValueDeploysOnceWithTheGroupItAdds(t *testing.T) {
	const manifest = `services:
  - name: web
    type: web
    runtime: image
    image: {url: nginx:1}
    plan: starter
    healthCheckPath: /old.js
    envVars:
      - key: DB_PASSWORD
        fromService: {type: pserv, name: database, envVarKey: PASSWORD}
  - name: database
    type: pserv
    runtime: image
    image: {url: mysql:8}
    plan: starter
    envVars:
      - {key: PASSWORD, generateValue: true}
`
	adds := strings.Replace(manifest, "    envVars:\n      - key: DB_PASSWORD", "    envVars:\n      - fromGroup: shared\n      - key: DB_PASSWORD", 1)
	for name, tc := range map[string]struct {
		after    string
		rotated  bool
		triggers []string
	}{
		"a changed setting":          {after: strings.Replace(adds, "old.js", "new.js", 1), triggers: []string{store.TriggerBlueprintSync}},
		"a changed setting and copy": {after: strings.Replace(adds, "old.js", "new.js", 1), rotated: true, triggers: []string{store.TriggerBlueprintSync}},
		"a changed copy":             {after: adds, rotated: true, triggers: []string{store.TriggerBlueprintSync}},
		"only the group":             {after: adds, triggers: []string{store.TriggerBlueprintSync}},
	} {
		t.Run(name, func(t *testing.T) {
			s := newAddedGroupStack(t)
			s.sync(t, manifest)
			if tc.rotated {
				database := getTenantApp(t, s.base, "tea-a", "database")
				if _, err := s.env.SetEnvVar(s.ctx, stackServiceRef(database), "PASSWORD", secrets.EnvVarWrite{Value: "rotated"}); err != nil {
					t.Fatal(err)
				}
			}
			triggers, releases := s.observed(t, tc.after)
			if !slices.Equal(triggers, tc.triggers) {
				t.Errorf("deploys = %v, want %v", triggers, tc.triggers)
			}
			if len(releases) != 1 || !slices.Equal(releases[0], []string{s.shared + "-env"}) {
				t.Errorf("releases ran groups %v, want one release with %s", releases, s.shared)
			}
			s.requireLinked(t)
		})
	}
}

// refusingLinks refuses every link a sync makes, as the link's own checks do.
type refusingLinks struct{ EnvGroupApplier }

func (refusingLinks) LinkEnvGroup(context.Context, string, string) error { return core.ErrForbidden }

// The link authorizes the read of the group's values, so a refused one stops the
// sync before its release: the service runs neither the group nor the change.
// The next sync makes both.
func TestABlueprintSyncDeploysNothingWhenTheGroupItAddsIsRefused(t *testing.T) {
	s := newAddedGroupStack(t)
	s.sync(t, addedGroupImage)
	before := s.web(t)
	s.st.deployCalls = nil
	manifest := strings.Replace(addedGroupImage, "old.js", "new.js", 1) + addsShared
	allowed := s.svc.EnvGroups
	s.svc.EnvGroups = refusingLinks{allowed}
	if _, err := s.svc.DeployStack(s.ctx, DeployRequest{OwnerID: "tea-a", Manifest: manifest}); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("sync = %v, want the link's refusal", err)
	}
	if web := s.web(t); web.Spec.RestartedAt != before.Spec.RestartedAt || web.Spec.HealthCheckPath != "/old.js" || len(s.st.deployCalls) != 0 {
		t.Errorf("the refused sync deployed: %+v, spec %+v", s.st.deployCalls, web.Spec)
	}
	s.svc.EnvGroups = allowed
	if triggers, _ := s.observed(t, manifest); !slices.Equal(triggers, []string{store.TriggerBlueprintSync}) {
		t.Errorf("the next sync opened %v, want its one deploy", triggers)
	}
	s.requireLinked(t)
}

// A write that lands between the link and the sync's release keeps its effect:
// the group ships with the release, or waits with it on a service suspended
// meanwhile.
func TestAGroupABlueprintSyncAddsFollowsTheReleaseItWaitsFor(t *testing.T) {
	for name, tc := range map[string]struct {
		race     func(spec *appv1alpha1.AppSpec)
		triggers []string
	}{
		"a setting saved": {race: func(spec *appv1alpha1.AppSpec) { spec.IPAllowList = []string{"203.0.113.0/24"} }, triggers: []string{store.TriggerBlueprintSync}},
		"suspended":       {race: func(spec *appv1alpha1.AppSpec) { spec.Suspended = true }},
	} {
		t.Run(name, func(t *testing.T) {
			s := newAddedGroupStack(t)
			s.sync(t, addedGroupImage)
			s.st.deployCalls = nil
			key := client.ObjectKeyFromObject(s.web(t))
			var landed appv1alpha1.App
			writes := observeAppWrites(s.svc, s.base)
			writes.beforePatch = func(ctx context.Context, inner client.WithWatch) error {
				if landed.Name != "" || len(writes.states()) != 1 { // the link is the first write
					return nil
				}
				if err := inner.Get(ctx, key, &landed); err != nil {
					return err
				}
				tc.race(&landed.Spec)
				return inner.Update(ctx, &landed)
			}
			s.sync(t, strings.Replace(addedGroupImage, "old.js", "new.js", 1)+addsShared)
			web, want := s.web(t), landed.Spec.DeepCopy()
			if landed.Annotations[appv1alpha1.AnnotationPendingGroupLinks] == "" {
				t.Fatal("setup: want the link waiting for the release when the race lands")
			}
			if web.Spec.Suspended != want.Suspended || !slices.Equal(web.Spec.IPAllowList, want.IPAllowList) || web.Spec.HealthCheckPath != "/new.js" {
				t.Errorf("spec = %+v, want the sync's change on %+v", web.Spec, want)
			}
			var triggers []string
			for _, d := range s.st.deployCalls {
				triggers = append(triggers, d.Trigger)
			}
			if !slices.Equal(triggers, tc.triggers) {
				t.Errorf("deploys = %v, want %v", triggers, tc.triggers)
			}
			if waits := web.Annotations[appv1alpha1.AnnotationPendingGroupLinks] != ""; waits != want.Suspended {
				t.Errorf("the link waits = %v, want %v", waits, want.Suspended)
			}
			if env, _ := rollout.EffectiveGroupSecrets(web); !slices.Equal(env, []string{s.shared + "-env"}) {
				t.Errorf("the service will run groups %v, want %s", env, s.shared)
			}
		})
	}
}

// A service with no row moves when the sync's own write lands, so the guard
// passes the link to a group in its new environment only after that write.
func TestABlueprintSyncLinksAServiceWithNoRowAfterItMoves(t *testing.T) {
	s := newAddedGroupStack(t)
	s.sync(t, groupedResources(addedGroupImage, "shop", "staging"))
	if err := s.groups.SetGroupEnvironment(s.ctx, "shared", storageEnvID(t, s.st, "shop", "production")); err != nil {
		t.Fatal(err)
	}
	web := s.web(t)
	delete(web.Labels, core.LabelAppID)
	if err := s.base.Update(s.ctx, web); err != nil {
		t.Fatal(err)
	}
	s.sync(t, groupedResources(strings.Replace(addedGroupImage, "old.js", "new.js", 1)+addsShared, "shop", "production"))
	s.requireLinked(t)
	if got, want := labelsAt(s.web(t)), groupingAt(t, s.st, "shop", "production"); got != want {
		t.Errorf("web is in %q, want %q", got, want)
	}
}
