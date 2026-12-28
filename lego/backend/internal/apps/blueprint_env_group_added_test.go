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
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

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

// serviceEnvironment is the environment appID's row is in, which production
// reads with store.GetApp.
func (st *blueprintGroupingTestStore) serviceEnvironment(_ context.Context, appID string) (string, error) {
	if placed, ok := st.placements[appID]; ok {
		return placed[1], nil
	}
	for _, row := range st.appCreates {
		if row.ID == appID {
			return row.EnvironmentID, nil
		}
	}
	return "", core.ErrNotFound
}

func newAddedGroupStack(t *testing.T) addedGroupStack {
	t.Helper()
	svc, base, _, ctx, st := groupingStackService(t)
	svc.Store = distinctIDStore{st}
	kv := newMemKV()
	groups := &envgroups.Service{
		Base: svc.Base, Store: kv, Groups: envgroupstest.New(), Environments: st, Rollout: &rollout.Tracker{Store: st},
		ServiceEnvironment: st.serviceEnvironment, Protection: groupingProtection{st},
	}
	svc.EnvironmentProtection = groups.Protection
	svc.EnvGroups = groups
	svc.EnvGroupWritesOwed = envgroups.GroupWritesOwed(groups)
	svc.EnvGroupRollTargets = envgroups.GroupRollTargets(groups)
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
	writes := observeAppWrites(s.svc, s.scoped(t))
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

// scoped is s.base with each write of web checked: one that gives it "shared"
// finds the group in web's environment or in none, by the label its pods run
// under. While the group waits for a deploy, web may still be on its way there.
func (s addedGroupStack) scoped(t *testing.T) client.Client {
	return interceptor.NewClient(s.base.(client.WithWatch), interceptor.Funcs{
		Patch: func(ctx context.Context, cl client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
			if err := cl.Patch(ctx, obj, patch, opts...); err != nil {
				return err
			}
			a, ok := obj.(*appv1alpha1.App)
			if !ok || a.Labels[core.LabelServiceName] != "web" {
				return nil
			}
			if refs, _ := rollout.EffectiveGroupSecrets(a); !slices.Contains(refs, s.shared+"-env") {
				return nil
			}
			g, err := s.groups.GetEnvGroup(s.ctx, s.shared)
			if err != nil {
				return err
			}
			in, env := ids.EnvironmentStorageID(g.EnvironmentID), a.Labels[core.LabelEnvironment]
			if in == "" || in == env {
				return nil
			}
			if moving, judged := core.ServicePlacement(ctx, managedAppID(a)); !slices.Contains(a.Spec.EnvFromSecrets, s.shared+"-env") && judged && moving == in {
				return nil
			}
			t.Errorf("web, in %q, was given a group in %q", env, in)
			return nil
		},
	})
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
	if err != nil || !slices.Contains(g.ServiceLinks, stackServiceRef(web)) {
		t.Errorf("the group's services = %+v, %v; want web", g.ServiceLinks, err)
	}
}

// sharedInStaging puts "shared" in the staging environment the sync takes it
// out of.
func sharedInStaging(t *testing.T, s addedGroupStack) {
	t.Helper()
	if err := s.groups.SetGroupEnvironment(s.ctx, "shared", storageEnvID(t, s.st, "shop", "staging")); err != nil {
		t.Fatal(err)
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
	protects      = "permissions: {protection: enabled}\n"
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
		"a group the sync moves in from another environment": {
			before: groupedResources(addedGroupImage, "shop", "production"),
			setup:  sharedInStaging,
			after:  groupedResources(declareShared+changed(addedGroupImage), "shop", "production"),
		},
		"a service and a group the sync moves from one environment to another": {
			before: groupedResources(declareShared+addedGroupImage, "shop", "staging"),
			after:  groupedResources(declareShared+changed(addedGroupImage), "shop", "production"),
		},
		"a group the sync moves in, Auto-Deploy off": {
			before: groupedResources(gated, "shop", "production"),
			setup:  sharedInStaging,
			after:  groupedResources(declareShared+changed(gated), "shop", "production"),
		},
		"a group the sync moves out of every environment": {
			before: groupedResources(addedGroupImage, "", ""),
			setup:  sharedInStaging,
			after:  groupedResources(declareShared+changed(addedGroupImage), "", ""),
		},
		"a changed group in none and a service in a protected environment": {
			before: groupedResources(protects+addedGroupImage, "shop", "production"),
			after:  groupedResources(protects+changed(addedGroupImage), "shop", "production") + declareShared,
		},
		"the same, Auto-Deploy off": {
			before: groupedResources(protects+gated, "shop", "production"),
			after:  groupedResources(protects+changed(gated), "shop", "production") + declareShared,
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

// noEnvGroups is the env-groups service of an install without them.
type noEnvGroups struct{ *fakeEnvGroups }

func (noEnvGroups) ReleaseEnvGroups(context.Context, string, []string, []string, bool) error {
	return core.ErrSecretsUnavailable
}

// A sync of a file with no env group succeeds on an install that has none.
func TestABlueprintSyncNeedsNoEnvGroups(t *testing.T) {
	s := newAddedGroupStack(t)
	s.svc.EnvGroups = noEnvGroups{newFakeEnvGroups()}
	s.sync(t, addedGroupImage)
	s.sync(t, strings.Replace(addedGroupImage, "old.js", "new.js", 1))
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
	for name, setup := range map[string]func(t *testing.T, s addedGroupStack){
		"a group in no environment": nil,
		"a group the sync moves in from another environment": func(t *testing.T, s addedGroupStack) {
			s.sync(t, groupedResources(declareShared, "shop", "staging"))
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := newAddedGroupStack(t)
			if setup != nil {
				setup(t, s)
			}
			triggers, releases := s.observed(t, groupedResources(declareShared+addedGroupImage+addsShared, "shop", "production"))
			if len(triggers) != 0 || len(releases) != 0 {
				t.Errorf("after the first deploy the sync opened %v (releases %v), want none", triggers, releases)
			}
			s.requireLinked(t)
		})
	}
}

// addedGroupHolder is a second service in the list, which has "shared".
const addedGroupHolder = `  - name: api
    type: web
    runtime: image
    image: {url: nginx:1}
    plan: starter
    envVars: [{fromGroup: shared}]
`

// shopFile is the project shop with what each of its environments holds.
func shopFile(staging, production string) string {
	indented := func(environment string) string {
		return strings.TrimSuffix(strings.ReplaceAll("        "+environment, "\n", "\n        "), "        ")
	}
	return "projects:\n  - name: shop\n    environments:\n      - name: staging\n" + indented(staging) + "      - name: production\n" + indented(production)
}

// w36/036: a group cannot leave its environment while a service it links sits
// there. A sync that moves both writes that service before the one it adds the
// group to, whatever the file's order, so the group is there for the release.
// A service whose domains the file declares keeps its place, and has the group
// in a second deploy.
func TestABlueprintSyncThatMovesAGroupWithItsServiceDeploysTheOneItAddsOnce(t *testing.T) {
	before := func(web string) string { return shopFile(declareShared+"services:\n"+addedGroupHolder, web) }
	after := func(web string) string {
		return shopFile("", declareShared+strings.Replace(web, "old.js", "new.js", 1)+addsShared+addedGroupHolder)
	}
	gated := strings.Replace(addedGroupRepo, "autoDeploy: true", "autoDeploy: false", 1)
	withDomain := addedGroupImage + "    domains: [www.example.com]\n"
	for name, tc := range map[string]struct {
		before, after string
		triggers      []string
		groups        int // the groups web's first release has
	}{
		"an image service":       {before: before(addedGroupImage), after: after(addedGroupImage), triggers: []string{store.TriggerBlueprintSync}, groups: 1},
		"Auto-Deploy off":        {before: before(gated), after: after(gated), triggers: []string{store.TriggerBlueprintSync}, groups: 1},
		"a service with domains": {before: before(withDomain), after: after(withDomain), triggers: []string{store.TriggerBlueprintSync, store.TriggerBlueprintSync}},
		"a new service":          {before: before(""), after: after(addedGroupImage)},
	} {
		t.Run(name, func(t *testing.T) {
			s := newAddedGroupStack(t)
			s.sync(t, tc.before)
			triggers, releases := s.observed(t, tc.after)
			if !slices.Equal(triggers, tc.triggers) || len(releases) != len(tc.triggers) {
				t.Errorf("deploys = %v (releases %v), want %v", triggers, releases, tc.triggers)
			}
			if len(releases) > 0 && len(releases[0]) != tc.groups {
				t.Errorf("releases ran groups %v, want %d in the first", releases, tc.groups)
			}
			s.requireLinked(t)
			g, err := s.groups.GetEnvGroup(s.ctx, s.shared)
			if want := storageEnvID(t, s.st, "shop", "production"); err != nil || ids.EnvironmentStorageID(g.EnvironmentID) != want || len(g.ServiceLinks) != 2 {
				t.Errorf("the group = %+v, %v; want it in %s with web and api", g, err, want)
			}
		})
	}
}

// A service reaches its new environment in the one write that gives it the file's
// settings for it. It is never there with the settings it had before, between two
// writes or once a sibling's write is refused, though placing it earlier would
// free its group for a sibling written first (w36/059).
func TestABlueprintSyncPlacesAServiceWithItsSettings(t *testing.T) {
	const (
		protected = "permissions: {protection: enabled}\n"
		isolated  = "networking: {isolation: enabled}\n"
	)
	web := addedGroupImage + "    domains: [www.example.com]\n"
	api := func(value string) string {
		return strings.Replace(addedGroupHolder, "[{fromGroup: shared}]", "[{fromGroup: shared}, {key: DB_URL, value: "+value+"}]", 1)
	}
	for name, tc := range map[string]struct{ from, to string }{
		"out of a protected environment": {from: protected},
		"into an isolated environment":   {to: isolated},
	} {
		t.Run(name, func(t *testing.T) {
			before := shopFile(tc.from+declareShared+web+api("before"), tc.to)
			after := shopFile(tc.from, tc.to+declareShared+strings.Replace(web, "old.js", "new.js", 1)+addsShared+api("after"))
			// refused is which of web's writes the API server refuses, 0 for none.
			for refused, writes := 0, 0; refused <= writes; refused++ {
				s := newAddedGroupStack(t)
				s.sync(t, before)
				production := storageEnvID(t, s.st, "shop", "production")
				check := func() {
					a := getTenantApp(t, s.base, "tea-a", "api")
					row, err := s.st.serviceEnvironment(s.ctx, managedAppID(a))
					if err != nil {
						t.Fatal(err)
					}
					want := "before"
					if row == production || a.Labels[core.LabelEnvironment] == production {
						want = "after"
					}
					if got := a.Spec.Env[0].Value; got != want {
						t.Errorf("refusing write %d of web (0: none): api's row is in %q and its App in %q with DB_URL %q, want %q", refused, row, a.Labels[core.LabelEnvironment], got, want)
					}
				}
				webWrites := 0
				s.svc.Client = interceptor.NewClient(s.base.(client.WithWatch), interceptor.Funcs{
					Patch: func(ctx context.Context, cl client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
						if a, ok := obj.(*appv1alpha1.App); ok && a.Labels[core.LabelServiceName] == "web" {
							if webWrites++; webWrites == refused {
								return errors.New("the API server refused the patch")
							}
						}
						defer check()
						return cl.Patch(ctx, obj, patch, opts...)
					},
				})
				_, err := s.svc.DeployStack(s.ctx, DeployRequest{OwnerID: "tea-a", Manifest: after})
				if (err != nil) != (refused > 0) {
					t.Fatalf("refusing write %d of web (0: none): sync = %v", refused, err)
				}
				check()
				if refused == 0 {
					if writes = webWrites; writes == 0 {
						t.Fatal("the sync never wrote web")
					}
				}
			}
		})
	}
}

// The sync's page tells a group its release moved from one it could not, when the
// sync stops there.
func TestABlueprintSyncReportsTheMoveItsReleaseMade(t *testing.T) {
	for name, tc := range map[string]struct {
		refuse func(s addedGroupStack)
		want   string // the state of the group's action
	}{
		"the move is refused": {want: store.BlueprintSyncStateError, refuse: func(s addedGroupStack) {
			s.groups.ExitGuards = func(context.Context, string) (core.EnvironmentExitGuard, error) {
				return func(...string) error { return core.ErrForbidden }, nil
			}
		}},
		"the link after it is refused": {want: store.BlueprintSyncStateSuccess, refuse: func(s addedGroupStack) {
			s.svc.EnvGroups = refusingLinks{s.svc.EnvGroups}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			s := newAddedGroupStack(t)
			s.sync(t, groupedResources(addedGroupImage, "shop", "production"))
			sharedInStaging(t, s)
			tc.refuse(s)
			rec := &actionStateRecorder{}
			tracker := (&Service{Blueprints: struct {
				BlueprintStore
				blueprintSyncActionStateRecorder
			}{nil, rec}}).newBlueprintSyncActionTracker("bsr-1", []BlueprintPlanAction{
				{Operation: BlueprintPlanUpdate, Kind: BlueprintResourceEnvVarGroup, Name: "shared", ChangedFields: []BlueprintFieldChange{{Path: "environment"}}},
				{Operation: BlueprintPlanUpdate, Kind: BlueprintResourceService, Name: "web"},
			})
			_, err := s.svc.DeployStack(withBlueprintSyncActionTracker(s.ctx, tracker), DeployRequest{
				OwnerID: "tea-a", Manifest: groupedResources(declareShared+strings.Replace(addedGroupImage, "old.js", "new.js", 1)+addsShared, "shop", "production"),
			})
			if !errors.Is(err, core.ErrForbidden) {
				t.Fatalf("sync = %v, want the refusal", err)
			}
			if len(rec.states) != 2 || rec.states[0].State != tc.want || rec.states[1].State != store.BlueprintSyncStateError {
				t.Errorf("states = %+v, want the group's %s and web's error", rec.states, tc.want)
			}
		})
	}
}

// A service that has the group runs with it wherever the group is, so its release
// moves the service first: the group never leaves while a pod under the old
// environment's label has it.
func TestABlueprintSyncMovesAGroupAfterTheServiceThatHasIt(t *testing.T) {
	s := newAddedGroupStack(t)
	s.sync(t, groupedResources(declareShared+addedGroupImage+addsShared, "shop", "staging"))
	staging, production := storageEnvID(t, s.st, "shop", "staging"), storageEnvID(t, s.st, "shop", "production")
	moved := false
	s.groups.ExitGuards = func(context.Context, string) (core.EnvironmentExitGuard, error) {
		return func(left ...string) error {
			if web := s.web(t); slices.Contains(left, staging) {
				moved = true
				if got := web.Labels[core.LabelEnvironment]; got != production {
					t.Errorf("the group left while web is labelled %q, want %q", got, production)
				}
			}
			return nil
		}, nil
	}
	s.sync(t, groupedResources(declareShared+strings.Replace(addedGroupImage, "old.js", "new.js", 1)+addsShared, "shop", "production"))
	if !moved {
		t.Error("the group never left staging")
	}
	s.requireLinked(t)
}

// The services a sync writes last, for the groups they join to have moved, are
// those whose place decides nothing else.
func TestOnlyServicesWhosePlaceDecidesNothingElseWaitForAMovingGroup(t *testing.T) {
	existing := func(linked string, page *appv1alpha1.MaintenanceModeSpec) *appv1alpha1.App {
		a := &appv1alpha1.App{}
		a.Spec.MaintenanceMode = page
		if linked != "" {
			a.Spec.EnvFromSecrets = []string{linked + "-env"}
		}
		return a
	}
	service := func(name, group string, fields ...string) parsedService {
		svc := parsedService{req: CreateRequest{Name: name}, fields: map[string]BlueprintField{}, groupLinks: []string{group}}
		for _, f := range fields {
			svc.fields[f] = BlueprintField{}
		}
		return svc
	}
	s := newAddedGroupStack(t)
	consumer := service("consumer", "stays")
	consumer.serviceDeps = []string{"referred"}
	order := []parsedService{
		service("joins", "shared"),
		service("new", "shared"),
		service("referred", "shared"),
		service("domains", "shared", "domains"),
		service("page", "shared", "maintenanceMode"),
		service("kept-page", "shared"),
		service("holds", "shared"),
		consumer,
	}
	got, err := s.svc.groupLinkersLast(s.ctx, order, map[string]*appv1alpha1.App{
		"joins": existing("", nil), "domains": existing("", nil), "page": existing("", nil),
		"kept-page": existing("", &appv1alpha1.MaintenanceModeSpec{}), "holds": existing(s.shared, nil),
	}, map[string]bool{"shared": true})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, svc := range got {
		names = append(names, svc.req.Name)
	}
	if want := []string{"referred", "domains", "page", "kept-page", "holds", "consumer", "joins", "new"}; !slices.Equal(names, want) {
		t.Errorf("order = %v, want %v", names, want)
	}
}

// A group's early move is its own move, with its own checks. One refused leaves
// the group where it was, linked to nothing new: a refusal that stands stops the
// sync before the release, and one for a service that still holds the group,
// which the sync may yet place, comes after it. The next sync makes the change,
// the move and the link.
func TestABlueprintSyncLinksNoGroupItsMoveIsRefusedFor(t *testing.T) {
	held := core.NewEnvGroupMoveLinkedServicesError("env-1", []string{"srv-1"})
	for name, tc := range map[string]struct {
		refusal   error
		web       string // before the sync, "" for one it creates
		releases  int
		unchanged bool
	}{
		"an environment the caller may not take it from": {refusal: core.ErrForbidden, web: addedGroupImage, unchanged: true},
		"a new service, the same":                        {refusal: core.ErrForbidden, unchanged: true},
		"a service that holds it":                        {refusal: held, web: addedGroupImage, releases: 1},
	} {
		t.Run(name, func(t *testing.T) {
			s := newAddedGroupStack(t)
			s.sync(t, groupedResources(declareShared, "shop", "staging"))
			if tc.web != "" {
				s.sync(t, groupedResources(tc.web, "shop", "production"))
			}
			staging := storageEnvID(t, s.st, "shop", "staging")
			s.st.deployCalls = nil
			s.groups.ExitGuards = func(context.Context, string) (core.EnvironmentExitGuard, error) {
				return func(left ...string) error {
					if slices.Contains(left, staging) {
						return tc.refusal
					}
					return nil
				}, nil
			}
			writes := observeAppWrites(s.svc, s.scoped(t))
			manifest := groupedResources(declareShared+strings.Replace(addedGroupImage, "old.js", "new.js", 1)+addsShared, "shop", "production")
			if _, err := s.svc.DeployStack(s.ctx, DeployRequest{OwnerID: "tea-a", Manifest: manifest}); !errors.Is(err, tc.refusal) {
				t.Fatalf("sync = %v, want the move's refusal", err)
			}
			if len(s.st.deployCalls) != tc.releases || (len(writes.states()) == 0) != tc.unchanged {
				t.Errorf("the refused sync opened %+v and wrote web %d times, want %d deploys", s.st.deployCalls, len(writes.states()), tc.releases)
			}
			for _, a := range writes.states() {
				if refs, _ := rollout.EffectiveGroupSecrets(&a); len(refs) != 0 {
					t.Errorf("web was given %v", refs)
				}
			}
			if g, err := s.groups.GetEnvGroup(s.ctx, s.shared); err != nil || ids.EnvironmentStorageID(g.EnvironmentID) != staging || len(g.ServiceLinks) != 0 {
				t.Errorf("the group = %+v, %v; want it in staging with no service", g, err)
			}
			s.groups.ExitGuards = nil
			s.sync(t, manifest)
			s.requireLinked(t)
		})
	}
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

// A service that joins a moving group is written last (groupLinkersLast), so one
// the sync creates to copy its new value comes first. Each deploys once, with the
// same value (w34-routine/580).
func TestANewServiceTakesTheValueOfOneThatWaitsForAMovingGroup(t *testing.T) {
	const worker = `  - name: worker
    type: worker
    runtime: image
    image: {url: nginx:1}
    plan: starter
    envVars:
      - {key: PEER, fromService: {type: web, name: web, envVarKey: TOKEN}}
`
	s := newAddedGroupStack(t)
	s.sync(t, groupedResources(addedGroupImage, "shop", "production"))
	sharedInStaging(t, s)
	joins := addedGroupImage + "    envVars:\n      - {fromGroup: shared}\n" + envEntries(generatesToken)
	triggers, releases := s.observed(t, groupedResources(declareShared+joins+worker, "shop", "production"))
	if !slices.Equal(triggers, []string{store.TriggerBlueprintSync}) || len(s.st.deployCalls) != 1 {
		t.Errorf("deploys = %+v, want web's one", s.st.deployCalls)
	}
	if len(releases) != 1 || !slices.Equal(releases[0], []string{s.shared + "-env"}) {
		t.Errorf("web's releases ran groups %v, want one release with %s", releases, s.shared)
	}
	token := effectiveEnv(s.ctx, t, s.base, s.web(t))["TOKEN"]
	if got := effectiveEnv(s.ctx, t, s.base, getTenantApp(t, s.base, "tea-a", "worker"))["PEER"]; got == "" || got != token {
		t.Errorf("worker's PEER = %q, want web's TOKEN %q", got, token)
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
