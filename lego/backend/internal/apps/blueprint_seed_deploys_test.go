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
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rollout"
	"github.com/bex-co/bex/lego/backend/internal/secrets"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// seedStack is a stack service over the real env store, which opens deploys in
// the same store as the sync, as production wires both.
type seedStack struct {
	svc      *Service
	base     client.Client
	st       *recordingStore
	kv       *memKV
	env      *secrets.Service
	created  []seedRelease // each service an App create wrote, with its first environment
	releases []seedRelease
	written  []seedRelease // each service an App patch wrote, released or not, as it left it
}

// seedRelease is one release an App write stamped: the service, and the
// variables its instances start with.
type seedRelease struct {
	name string
	env  map[string]string
}

func newSeedStack(t *testing.T, svc *Service, st *recordingStore, deploys rollout.DeployStore) *seedStack {
	t.Helper()
	s := &seedStack{svc: svc, base: svc.Client, st: st, kv: newMemKV()}
	restarts := map[string]string{}
	released := func(ctx context.Context, cl client.Client, a *appv1alpha1.App) seedRelease {
		return seedRelease{name: cmp.Or(a.Spec.DisplayName, core.AppPublicName(a)), env: effectiveEnv(ctx, t, cl, a)}
	}
	svc.Client = interceptor.NewClient(s.base.(client.WithWatch), interceptor.Funcs{
		Create: func(ctx context.Context, cl client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
			if err := cl.Create(ctx, obj, opts...); err != nil {
				return err
			}
			dryRun := len((&client.CreateOptions{}).ApplyOptions(opts).DryRun) != 0
			if a, ok := obj.(*appv1alpha1.App); ok && !dryRun {
				s.created = append(s.created, released(ctx, cl, a))
			}
			return nil
		},
		Patch: func(ctx context.Context, cl client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
			if err := cl.Patch(ctx, obj, patch, opts...); err != nil {
				return err
			}
			a, ok := obj.(*appv1alpha1.App)
			if !ok {
				return nil
			}
			s.written = append(s.written, released(ctx, cl, a))
			if a.Spec.RestartedAt != restarts[a.Name] {
				restarts[a.Name] = a.Spec.RestartedAt
				s.releases = append(s.releases, s.written[len(s.written)-1])
			}
			return nil
		},
	})
	s.env = &secrets.Service{Base: svc.Base, Store: s.kv, Rollout: &rollout.Tracker{Store: deploys}}
	svc.EnvSeeder, svc.EnvNames, svc.EnvCopier = s.env, s.env, secrets.NewEnvCopier(s.env)
	svc.CreateSecrets = secrets.NewCreateSecretsSeeder(s.env)
	return s
}

// effectiveEnv is the variables a's instances read: its projected store, then
// its spec's literals over it.
func effectiveEnv(ctx context.Context, t *testing.T, cl client.Client, a *appv1alpha1.App) map[string]string {
	t.Helper()
	env := map[string]string{}
	if a.Spec.EnvFromSecret != "" {
		var sec corev1.Secret
		if err := cl.Get(ctx, client.ObjectKey{Namespace: a.Namespace, Name: a.Spec.EnvFromSecret}, &sec); err != nil {
			t.Fatalf("the release's env Secret: %v", err)
		}
		for key, value := range sec.Data {
			env[key] = string(value)
		}
	}
	for _, item := range a.Spec.Env {
		env[item.Name] = item.Value
	}
	return env
}

// reset forgets what the last sync did.
func (s *seedStack) reset() {
	s.st.deployCalls, s.created, s.releases, s.written = nil, nil, nil, nil
}

// triggers are the triggers of the deploys opened since reset.
func (s *seedStack) triggers() []string {
	out := []string{}
	for _, d := range s.st.deployCalls {
		out = append(out, d.Trigger)
	}
	return out
}

func (s *seedStack) deploy(manifest string) error {
	_, err := s.svc.DeployStack(ownershipCtx(), DeployRequest{OwnerID: connOwner, Manifest: manifest})
	return err
}

func (s *seedStack) sync(t *testing.T, manifest string) {
	t.Helper()
	s.reset()
	if err := s.deploy(manifest); err != nil {
		t.Fatal(err)
	}
}

func (s *seedStack) app(t *testing.T, name string) *appv1alpha1.App {
	t.Helper()
	return getTenantApp(t, s.base, connOwner, name)
}

// storeWrites is how many times the named service's env map was written.
func (s *seedStack) storeWrites(name string) uint64 {
	return s.kv.versions["services/"+name+"/env"]
}

func newServiceSeedStack(t *testing.T) *seedStack {
	t.Helper()
	svc, _ := connectionService(t)
	st := &recordingStore{}
	svc.Store = distinctIDStore{&blueprintGroupingTestStore{recordingStore: st}}
	return newSeedStack(t, svc, st, st)
}

// markedWeb declares web with MARK=mark and each entry after it.
func markedWeb(mark string, entries ...string) string {
	return fmt.Sprintf(`services:
  - name: web
    type: web
    runtime: image
    image: {url: nginx:1}
    plan: starter
    envVars:
      - {key: MARK, value: %q}
`, mark) + envEntries(entries...)
}

func envEntries(entries ...string) string {
	var out strings.Builder
	for _, entry := range entries {
		out.WriteString("      - " + entry + "\n")
	}
	return out.String()
}

const (
	generatesToken = "{key: TOKEN, generateValue: true}"
	promptsSeeded  = "{key: SEEDED, sync: false, value: once}"
)

// copyOf is an envVars entry that copies fromKey of the web service from.
func copyOf(key, from, fromKey string) string {
	return fmt.Sprintf("{key: %s, fromService: {type: web, name: %s, envVarKey: %s}}", key, from, fromKey)
}

// namedWeb is markedWeb's service under another name, to follow it in a file.
func namedWeb(name, mark string, entries ...string) string {
	return strings.TrimPrefix(strings.Replace(markedWeb(mark, entries...), "name: web", "name: "+name, 1), "services:\n")
}

// w34-routine/571: a sync that changes a service and gives it a new
// generateValue variable deployed the change first, without the variable, and
// then deployed again to add it, as if someone had edited the environment. It
// opens one deploy, the sync's own, whose release has both.
func TestABlueprintSyncDeploysAServiceOnceWithTheVariableItGenerates(t *testing.T) {
	for _, surface := range []string{"REST", "GraphQL", "MCP"} {
		t.Run(surface, func(t *testing.T) {
			svc, _ := connectionService(t)
			st := &recordingStore{}
			svc.Store = st
			s := newSeedStack(t, svc, st, st)
			svc.GitFetcher = multiPathFetcher{byPath: map[string]string{pathSite: markedWeb("1")}}
			bp := connectA(t, svc)

			for _, step := range []struct {
				name, manifest string
				releases       []string // the variables of each release
			}{
				{name: "a changed literal and a new generated value", manifest: markedWeb("2", generatesToken), releases: []string{"MARK TOKEN"}},
				{name: "the same file again", manifest: markedWeb("2", generatesToken)},
				{name: "only a new generated value", manifest: markedWeb("2", generatesToken, "{key: OTHER, generateValue: true}"), releases: []string{"MARK OTHER TOKEN"}},
				{name: "only a changed literal", manifest: markedWeb("3", generatesToken, "{key: OTHER, generateValue: true}"), releases: []string{"MARK OTHER TOKEN"}},
			} {
				s.reset()
				syncBlueprintOnSurface(t, svc, surface, bp.ID, step.manifest)
				var releases []string
				for _, r := range s.releases {
					releases = append(releases, strings.Join(core.SortedKeys(r.env), " "))
				}
				if !slices.Equal(releases, step.releases) {
					t.Errorf("%s: releases ran with %q, want %q", step.name, releases, step.releases)
				}
				if len(st.deployCalls) != len(step.releases) {
					t.Errorf("%s: opened %v, want %d deploys", step.name, s.triggers(), len(step.releases))
				}
				for _, d := range st.deployCalls {
					if d.Trigger != store.TriggerBlueprintSync || d.BlueprintID != bp.ID || d.BlueprintSyncID == "" {
						t.Errorf("%s: deploy = %+v, want the Blueprint's sync", step.name, d)
					}
				}
			}
			if last := s.app(t, "web"); effectiveEnv(context.Background(), t, s.base, last)["MARK"] != "3" {
				t.Errorf("web env = %+v, want the last sync's literal", last.Spec.Env)
			}
		})
	}
}

// The generated value and the change stand or fall together: a value the
// service's variable limit refuses leaves the change unwritten, and a change
// the service refuses leaves the value unwritten.
func TestARefusedHalfOfASeedingSyncWritesNeither(t *testing.T) {
	refuse := errors.New("the API server refused the patch")
	for name, tc := range map[string]struct {
		setup func(t *testing.T, s *seedStack)
		want  string
		wrong string
	}{
		"the variable limit": {
			setup: func(t *testing.T, s *seedStack) { fillEnv(t, s, "web") },
			want:  `seeding env for "web": environment variable limit of 500 exceeded`,
		},
		"the change itself": {
			setup: func(_ *testing.T, s *seedStack) { s.svc.Client = refusingAppPatches(s.base) },
			want:  refuse.Error(), wrong: "seeding env",
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := newServiceSeedStack(t)
			s.sync(t, markedWeb("1"))
			tc.setup(t, s)
			s.reset()
			before := s.app(t, "web")
			err := s.deploy(markedWeb("2", generatesToken))
			if err == nil || !strings.Contains(err.Error(), tc.want) || (tc.wrong != "" && strings.Contains(err.Error(), tc.wrong)) {
				t.Fatalf("sync = %v, want %q", err, tc.want)
			}
			after := s.app(t, "web")
			if after.Spec.RestartedAt != before.Spec.RestartedAt || !slices.Equal(after.Spec.Env, before.Spec.Env) || len(s.st.deployCalls) != 0 {
				t.Errorf("the refused sync changed web: %+v, deploys %v", after.Spec, s.triggers())
			}
			if _, stored := s.kv.get("services/web/env")["TOKEN"]; stored {
				t.Error("the refused sync stored the generated value")
			}
		})
	}
}

// A suspended service deploys nothing: the change and the generated value wait
// for its next deploy together.
func TestASeedingSyncOfASuspendedServiceDeploysNothing(t *testing.T) {
	s := newServiceSeedStack(t)
	s.sync(t, markedWeb("1"))
	web := s.app(t, "web")
	web.Spec.Suspended = true
	if err := s.base.Update(context.Background(), web); err != nil {
		t.Fatal(err)
	}
	s.sync(t, markedWeb("2", generatesToken))
	if len(s.st.deployCalls)+len(s.releases) != 0 {
		t.Errorf("a suspended service opened %v (releases %v)", s.triggers(), s.releases)
	}
	if env := effectiveEnv(context.Background(), t, s.base, s.app(t, "web")); env["MARK"] != "2" || env["TOKEN"] == "" {
		t.Errorf("web will run with %v, want both changes", env)
	}
}

// The sync's release takes the variables and files saved without a deploy, as
// any deploy does. The seeds' own deploy used to, after the sync's had not.
func TestABlueprintSyncsReleaseTakesWhatWasSavedWithoutADeploy(t *testing.T) {
	for name, entries := range map[string][]string{"a changed setting": nil, "a new generated value too": {generatesToken}} {
		t.Run(name, func(t *testing.T) {
			s := newServiceSeedStack(t)
			s.sync(t, markedWeb("1"))
			staged, ref := secrets.WithStagedWrite(ownershipCtx()), stackServiceRef(s.app(t, "web"))
			if _, err := s.env.SetEnvVar(staged, ref, "SAVED", secrets.EnvVarWrite{Value: "yes"}); err != nil {
				t.Fatal(err)
			}
			if _, err := s.env.SetSecretFiles(staged, ref, []secrets.SecretFileView{{Name: "saved.txt", Content: "yes"}}); err != nil {
				t.Fatal(err)
			}
			if web := s.app(t, "web"); web.Annotations[appv1alpha1.PendingEnvSecretAnnotation] == "" || web.Annotations[appv1alpha1.PendingFilesSecretAnnotation] == "" {
				t.Fatalf("setup: want both saves waiting for a deploy, annotations %v", web.Annotations)
			}
			s.sync(t, markedWeb("2", entries...))
			if len(s.releases) != 1 || s.releases[0].env["SAVED"] != "yes" || s.releases[0].env["MARK"] != "2" {
				t.Errorf("releases = %+v, want one with the change and the saved variable", s.releases)
			}
			web := s.app(t, "web")
			if len(web.Spec.FilesFromSecrets) != 1 {
				t.Errorf("the release mounts files %v, want the saved one", web.Spec.FilesFromSecrets)
			}
			if web.Annotations[appv1alpha1.PendingEnvSecretAnnotation] != "" || web.Annotations[appv1alpha1.PendingFilesSecretAnnotation] != "" {
				t.Errorf("still waiting for the next deploy: %v", web.Annotations)
			}
		})
	}
}

// A service that is seeded and copies a sibling's value takes both, and its
// settings, in one store write and one deploy. Two that copy each other's new
// generated values each hold the value the other runs with.
func TestABlueprintSyncDeploysOnceAServiceThatIsSeededAndCopies(t *testing.T) {
	const before = "1"
	for name, tc := range map[string]struct {
		mark           string
		a, b, c        []string
		wantA, wantB   map[string]string // a copy's key by the sibling variable it holds
		seedsA, seedsB []string
	}{
		"a changed service that copies a new value": {
			mark: "2", a: []string{promptsSeeded, generatesToken, copyOf("B_TOKEN", "b", "TOKEN")}, b: []string{generatesToken},
			wantA: map[string]string{"B_TOKEN": "b.TOKEN"}, seedsA: []string{"SEEDED", "TOKEN"}, seedsB: []string{"TOKEN"},
		},
		"services that copy each other": {
			mark: "2", a: []string{generatesToken, copyOf("B_TOKEN", "b", "TOKEN")}, b: []string{generatesToken, copyOf("A_TOKEN", "a", "TOKEN")},
			wantA: map[string]string{"B_TOKEN": "b.TOKEN"}, wantB: map[string]string{"A_TOKEN": "a.TOKEN"}, seedsA: []string{"TOKEN"}, seedsB: []string{"TOKEN"},
		},
		"services that copy each other, their settings unchanged": {
			mark: before, a: []string{generatesToken, copyOf("B_TOKEN", "b", "TOKEN")}, b: []string{generatesToken, copyOf("A_TOKEN", "a", "TOKEN")},
			wantA: map[string]string{"B_TOKEN": "b.TOKEN"}, wantB: map[string]string{"A_TOKEN": "a.TOKEN"}, seedsA: []string{"TOKEN"}, seedsB: []string{"TOKEN"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := newServiceSeedStack(t)
			s.sync(t, "services:\n"+namedWeb("a", before)+namedWeb("b", before))
			writes := map[string]uint64{"a": s.storeWrites("a"), "b": s.storeWrites("b")}
			manifest := "services:\n" + namedWeb("a", tc.mark, tc.a...) + namedWeb("b", tc.mark, tc.b...)
			s.sync(t, manifest)

			if got := s.triggers(); !slices.Equal(got, []string{store.TriggerBlueprintSync, store.TriggerBlueprintSync}) {
				t.Errorf("deploys = %v, want the sync's one for each service", got)
			}
			releases := map[string]map[string]string{}
			for _, r := range s.releases {
				releases[r.name] = r.env
			}
			if len(s.releases) != 2 || len(releases) != 2 {
				t.Fatalf("releases = %+v, want one for each service", s.releases)
			}
			for name, want := range map[string]struct {
				copies map[string]string
				seeds  []string
			}{"a": {tc.wantA, tc.seedsA}, "b": {tc.wantB, tc.seedsB}} {
				if got := s.storeWrites(name) - writes[name]; got != 1 {
					t.Errorf("%s took %d store writes, want 1", name, got)
				}
				env := releases[name]
				if env["MARK"] != tc.mark {
					t.Errorf("%s's release has MARK %q, want %q", name, env["MARK"], tc.mark)
				}
				for _, key := range want.seeds {
					if env[key] == "" {
						t.Errorf("%s's release lacks %s", name, key)
					}
				}
				for key, source := range want.copies {
					from, sourceKey, _ := strings.Cut(source, ".")
					if got := releases[from][sourceKey]; got == "" || env[key] != got {
						t.Errorf("%s's %s = %q, want %s's %s %q", name, key, env[key], from, sourceKey, got)
					}
				}
			}

			s.sync(t, manifest)
			if len(s.st.deployCalls)+len(s.releases) != 0 {
				t.Errorf("the same file again opened %v", s.triggers())
			}
		})
	}
}

// Seeding asks a scoped API key for no permission it did not need before the
// seeds joined the service's update: writing a copy needs deploys.run, and a
// service whose copies are all unanswered writes none.
func TestASeedingSyncNeedsNoDeployPermission(t *testing.T) {
	s := newServiceSeedStack(t)
	const source = `  - name: db
    type: pserv
    runtime: image
    image: {url: mysql:8}
    plan: starter
    envVars:
      - {key: PROMPT, sync: false}
`
	s.sync(t, markedWeb("1")+source)
	s.svc.KeyGrants = staticKeyGrants{grant: core.KeyGrantFromEntries([]string{"blueprints:read_write", "services:read_write", "services_env:read_write", "projects:read_write"})}
	key := core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", ClientID: "key-seeds", Method: core.MethodOAuth2})
	for mark, entries := range map[string][]string{
		"2": {generatesToken},
		"3": {generatesToken, "{key: OTHER, generateValue: true}", "{key: COPY, fromService: {type: pserv, name: db, envVarKey: PROMPT}}"},
	} {
		if _, err := s.svc.DeployStack(key, DeployRequest{OwnerID: connOwner, Manifest: markedWeb(mark, entries...) + source}); err != nil {
			t.Errorf("a key without deploys.run, web with %q: %v", entries, err)
		}
	}
}

// A sync that changes an env group and seeds a service linked to it deploys the
// service once: the seeds' own deploy already reads the group's new values.
func TestABlueprintSyncThatSeedsAServiceAndChangesItsGroupDeploysItOnce(t *testing.T) {
	group := func(level string) string {
		return "envVarGroups:\n  - name: shared\n    envVars: [{key: LOG_LEVEL, value: " + level + "}]\n"
	}
	linked := addedGroupImage + "    envVars:\n      - {fromGroup: shared}\n"
	for name, tc := range map[string]struct{ before, after string }{
		"a changed group":        {before: group("info") + linked, after: group("debug") + linked + envEntries(generatesToken)},
		"a changed group, twice": {before: group("info") + linked + envEntries(generatesToken), after: group("debug") + linked + envEntries(generatesToken)},
		"a group the sync links": {before: addedGroupImage, after: linked + envEntries(generatesToken)},
		"a changed setting too":  {before: group("info") + linked, after: strings.Replace(group("debug")+linked, "old.js", "new.js", 1) + envEntries(generatesToken)},
	} {
		t.Run(name, func(t *testing.T) {
			s := newAddedGroupStack(t)
			s.sync(t, tc.before)
			triggers, releases := s.observed(t, tc.after)
			if !slices.Equal(triggers, []string{store.TriggerBlueprintSync}) {
				t.Errorf("deploys = %v, want the sync's one", triggers)
			}
			if len(releases) != 1 || !slices.Equal(releases[0], []string{s.shared + "-env"}) {
				t.Errorf("releases ran groups %v, want one release with %s", releases, s.shared)
			}
			if got, err := s.env.GetEnvVar(s.ctx, stackServiceRef(s.web(t)), "TOKEN"); err != nil || got.Value == "" {
				t.Errorf("TOKEN = %+v, %v; want it generated", got, err)
			}
		})
	}
}

// A build source's build-time variables are seeded as a service's are, so it
// had the same second build: a changed one builds once, with the value it
// generates, and a new one's first build has it.
func TestABlueprintSyncBuildsABuildSourceOnceWithTheVariableItGenerates(t *testing.T) {
	buildSource := func(name, mark string, entries ...string) string {
		out := fmt.Sprintf(`  - name: %s
    git:
      repo: https://github.com/acme/%s
      runtime: docker
      envVars:
        - {key: MARK, value: %q}
`, name, name, mark)
		for _, entry := range entries {
			out += "        - " + entry + "\n"
		}
		return out
	}
	svc, st, _ := newBuildSourceService(t)
	svc.Workspace = fakeWorkspace{"id-a": connOwner}
	s := newSeedStack(t, svc, st.recordingStore, st)
	carrier := func(name string) *appv1alpha1.App {
		t.Helper()
		var apps appv1alpha1.AppList
		if err := s.base.List(context.Background(), &apps); err != nil {
			t.Fatal(err)
		}
		for i := range apps.Items {
			if apps.Items[i].Spec.DisplayName == name {
				return &apps.Items[i]
			}
		}
		t.Fatalf("no build source %q", name)
		return nil
	}

	s.sync(t, "buildSources:\n"+buildSource("mono", "1"))
	changed := "buildSources:\n" + buildSource("mono", "2", generatesToken)
	s.sync(t, changed)
	if got := s.triggers(); !slices.Equal(got, []string{store.TriggerBlueprintSync}) || len(s.releases) != 1 {
		t.Fatalf("a changed build source opened %v (%d builds), want one", got, len(s.releases))
	}
	if env := s.releases[0].env; env["MARK"] != "2" || env["TOKEN"] == "" {
		t.Errorf("its build ran with %v, want both", env)
	}
	token := effectiveEnv(context.Background(), t, s.base, carrier("mono"))["TOKEN"]

	s.sync(t, changed)
	if len(s.st.deployCalls)+len(s.releases) != 0 {
		t.Errorf("the same file again opened %v", s.triggers())
	}

	s.sync(t, changed+buildSource("fresh", "1", generatesToken, promptsSeeded))
	if len(s.st.deployCalls)+len(s.releases) != 0 {
		t.Errorf("a new build source opened %v after its first build", s.triggers())
	}
	if env := effectiveEnv(context.Background(), t, s.base, carrier("fresh")); env["MARK"] != "1" || env["TOKEN"] == "" || env["TOKEN"] == token || env["SEEDED"] != "once" {
		t.Errorf("the new build source's first build has %v, want its own variables", env)
	}
}

// w34-routine/580: a service the sync creates that copies a value the same sync
// generates on an existing service was created without it, and a second deploy
// added it. Its first release has it, wherever the file declares it, beside
// copies of a value held before and of one a service created with it holds.
func TestABlueprintSyncCreatesAServiceWithTheValueItGeneratesOnAnExistingOne(t *testing.T) {
	const other = "{key: OTHER, generateValue: true}"
	for _, surface := range []string{"REST", "GraphQL", "MCP"} {
		t.Run(surface, func(t *testing.T) {
			s := newServiceSeedStack(t)
			s.svc.GitFetcher = multiPathFetcher{byPath: map[string]string{pathSite: markedWeb("1", generatesToken)}}
			bp := connectA(t, s.svc)
			s.reset()
			syncBlueprintOnSurface(t, s.svc, surface, bp.ID, markedWeb("1", generatesToken))
			token := effectiveEnv(context.Background(), t, s.base, s.app(t, "web"))["TOKEN"]

			copies := []string{copyOf("HELD", "web", "TOKEN"), copyOf("PEER", "web", "OTHER"), copyOf("FRESH", "fresh", "TOKEN")}
			manifest := "services:\n" + namedWeb("above", "1", copies...) +
				namedWeb("web", "1", generatesToken, other) +
				namedWeb("fresh", "1", generatesToken) + namedWeb("below", "1", copies...)
			s.reset()
			syncBlueprintOnSurface(t, s.svc, surface, bp.ID, manifest)

			if len(s.releases) != 1 || s.releases[0].name != "web" {
				t.Fatalf("redeployed %+v, want web once", s.releases)
			}
			if got := s.triggers(); !slices.Equal(got, []string{store.TriggerBlueprintSync}) {
				t.Errorf("deploys = %v, want the sync's one of web", got)
			}
			first := map[string]map[string]string{}
			for _, c := range s.created {
				first[c.name] = c.env
			}
			if len(s.created) != 3 || len(first) != 3 {
				t.Fatalf("created %+v, want above, fresh and below", s.created)
			}
			web := s.releases[0].env
			if web["OTHER"] == "" || web["TOKEN"] != token {
				t.Errorf("web runs with %v, want a new OTHER and the TOKEN it held", web)
			}
			want := map[string]string{"MARK": "1", "HELD": token, "PEER": web["OTHER"], "FRESH": first["fresh"]["TOKEN"]}
			for _, name := range []string{"above", "below"} {
				if !maps.Equal(first[name], want) {
					t.Errorf("%s's first release has %v, want %v", name, first[name], want)
				}
			}

			s.reset()
			syncBlueprintOnSurface(t, s.svc, surface, bp.ID, manifest)
			if len(s.st.deployCalls)+len(s.releases)+len(s.created) != 0 {
				t.Errorf("the same file again opened %v", s.triggers())
			}
		})
	}
}

// The new service and the existing one each deploy once whichever is written
// first: one the existing service references, or gives a value of its own to, is
// created before it, with the value it is about to be given.
func TestABlueprintSyncDeploysOnceEachSideOfACopyIntoANewService(t *testing.T) {
	existing := namedWeb("first", "1") + namedWeb("web", "1")
	newcomer := namedWeb("new", "1", generatesToken, copyOf("PEER", "web", "TOKEN"))
	for name, tc := range map[string]struct {
		first, web []string
		releases   []string // the existing services the sync deploys
		copies     map[string]string
	}{
		"nothing references it": {web: []string{generatesToken}, releases: []string{"web"}},
		"its source references it": {
			web:      []string{generatesToken, "{key: NEW_HOST, fromService: {type: web, name: new, property: host}}"},
			releases: []string{"web"},
		},
		"its source needs its id": {
			web:      []string{generatesToken, "{key: NEW_ID, fromService: {type: web, name: new, envVarKey: RENDER_SERVICE_ID}}"},
			releases: []string{"web"},
		},
		"its source copies its value": {
			web: []string{generatesToken, copyOf("NEW_TOKEN", "new", "TOKEN")}, releases: []string{"web"},
			copies: map[string]string{"NEW_TOKEN": "new"},
		},
		"its source copies another new value": {
			first: []string{generatesToken}, web: []string{generatesToken, copyOf("FIRST_TOKEN", "first", "TOKEN")}, releases: []string{"first", "web"},
			copies: map[string]string{"FIRST_TOKEN": "first"},
		},
		"another service references it": {
			first: []string{"{key: NEW_HOST, fromService: {type: web, name: new, property: host}}"}, web: []string{generatesToken},
			releases: []string{"first", "web"},
		},
	} {
		for order, file := range map[string]func(existing string) string{
			"above": func(existing string) string { return "services:\n" + newcomer + existing },
			"below": func(existing string) string { return "services:\n" + existing + newcomer },
		} {
			t.Run(name+", declared "+order, func(t *testing.T) {
				s := newServiceSeedStack(t)
				s.sync(t, "services:\n"+existing)
				manifest := file(namedWeb("first", "1", tc.first...) + namedWeb("web", "1", tc.web...))
				s.sync(t, manifest)

				envs := map[string]map[string]string{}
				var released []string
				for _, r := range s.releases {
					envs[r.name] = r.env
					released = append(released, r.name)
				}
				slices.Sort(released)
				if !slices.Equal(released, tc.releases) || len(s.st.deployCalls) != len(tc.releases) {
					t.Errorf("redeployed %v (%v), want %v once each", released, s.triggers(), tc.releases)
				}
				if len(s.created) != 1 {
					t.Fatalf("created %+v, want new once", s.created)
				}
				envs["new"] = s.created[0].env
				if got := envs["new"]["PEER"]; got == "" || got != envs["web"]["TOKEN"] {
					t.Errorf("new's first release has PEER %q, want web's TOKEN %q", got, envs["web"]["TOKEN"])
				}
				for key, source := range tc.copies {
					if got := envs["web"][key]; got == "" || got != envs[source]["TOKEN"] {
						t.Errorf("web's %s = %q, want %s's TOKEN %q", key, got, source, envs[source]["TOKEN"])
					}
				}

				s.sync(t, manifest)
				if len(s.st.deployCalls)+len(s.releases)+len(s.created) != 0 {
					t.Errorf("the same file again opened %v", s.triggers())
				}
			})
		}
	}
}

// A value its existing source refuses creates no service that holds it.
func TestARefusedSeedCreatesNoServiceThatCopiesIt(t *testing.T) {
	newcomer := namedWeb("new", "1", copyOf("PEER", "web", "TOKEN"))
	web := namedWeb("web", "1", generatesToken)
	for order, manifest := range map[string]string{"above": newcomer + web, "below": web + newcomer} {
		t.Run(order, func(t *testing.T) {
			s := newServiceSeedStack(t)
			s.sync(t, markedWeb("1"))
			fillEnv(t, s, "web")
			s.reset()
			const want = `seeding env for "web": environment variable limit of 500 exceeded`
			if err := s.deploy("services:\n" + manifest); err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("sync = %v, want %q", err, want)
			}
			if len(s.created)+len(s.st.deployCalls) != 0 {
				t.Errorf("the refused sync created %+v and opened %v", s.created, s.triggers())
			}
		})
	}
}

// fillEnv gives the named service as many variables as it may hold.
func fillEnv(t *testing.T, s *seedStack, name string) {
	t.Helper()
	full := make([]secrets.EnvVarView, 500)
	for i := range full {
		full[i] = secrets.EnvVarView{Key: fmt.Sprintf("KEY_%d", i), Value: "v", ValueSet: true}
	}
	if _, err := s.env.SetEnvVars(ownershipCtx(), stackServiceRef(s.app(t, name)), full); err != nil {
		t.Fatal(err)
	}
}
