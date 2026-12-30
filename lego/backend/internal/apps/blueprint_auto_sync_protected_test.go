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
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/envgroups"
	"github.com/bex-co/bex/lego/backend/internal/envgroups/envgroupstest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/rollout"
	"github.com/bex-co/bex/lego/backend/internal/secrets"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// These tests push a file the way production does: a queued delivery the
// auto-sync worker claims, a permission checker that knows an Admin from a
// Developer and nobody without an identity, and the real env-group and
// env-var services behind their seams.

const pushTestBlueprint = "blp-push"

// roleChecker is the workspace's roles: everyone in it is a Developer, and
// only the subject admin is an Admin. core refuses a caller with no identity
// before it asks.
type roleChecker struct{}

func (roleChecker) Check(_ context.Context, user, relation, _ string) (bool, error) {
	return relation != core.RelCanManage || user == "user:admin", nil
}
func (c roleChecker) CheckFresh(ctx context.Context, user, relation, object string) (bool, error) {
	return c.Check(ctx, user, relation, object)
}

// pushTestStore is the grouping store with an id per service, and the
// protection of the environment each service's row is in.
type pushTestStore struct{ *blueprintGroupingTestStore }

func (s pushTestStore) CreateApp(ctx context.Context, a store.App) (store.App, error) {
	a, err := s.blueprintGroupingTestStore.CreateApp(ctx, a)
	if err != nil {
		return a, err
	}
	a.ID = ids.New(store.ServiceIDKind(a.Type))
	s.appCreates[len(s.appCreates)-1].ID = a.ID
	return a, nil
}

func (s pushTestStore) GetAppProtectedStatus(ctx context.Context, id string) (string, error) {
	placed, err := s.rowEnvironment(ctx, id)
	if err != nil || placed == "" {
		return core.ProtectedStatusUnprotected, nil
	}
	return groupingProtection{s.blueprintGroupingTestStore}.GetEnvironmentProtectedStatus(ctx, placed)
}

// rowEnvironment is the environment service id's row is in.
func (s pushTestStore) rowEnvironment(_ context.Context, id string) (string, error) {
	if placed, moved := s.placements[id]; moved {
		return placed[1], nil
	}
	for _, row := range s.appCreates {
		if row.ID == id {
			return row.EnvironmentID, nil
		}
	}
	return "", core.ErrNotFound
}

type pushWorkspace struct {
	svc        *Service
	st         pushTestStore
	blueprints *fakeBlueprintStore
	groups     *envgroupstest.Groups
	kv         *memKV
	env        *secrets.Service
}

func newPushWorkspace(t *testing.T) *pushWorkspace {
	t.Helper()
	st := pushTestStore{&blueprintGroupingTestStore{recordingStore: &recordingStore{}}}
	svc, _ := newTenantStoreService(fakeWorkspace{"admin": "tea-a", "dev": "tea-a", "other": "tea-b"}, st)
	svc.Authz = roleChecker{}
	svc.BlueprintGroups, svc.Environments = st, st
	svc.EnvironmentProtection = groupingProtection{st.blueprintGroupingTestStore}
	svc.ExitGuards = refusedApplyExitGuards(svc, st.blueprintGroupingTestStore)
	kv, rows := newMemKV(), envgroupstest.New()
	env := &secrets.Service{Base: svc.Base, Store: kv, Protection: svc.ProtectionGuard()}
	groups := &envgroups.Service{Base: svc.Base, Store: kv, Groups: rows, Protection: svc.EnvironmentProtection, Environments: st, ExitGuards: svc.ExitGuards,
		ServiceEnvironment: st.rowEnvironment}
	svc.EnvGroups, svc.EnvSeeder, svc.EnvNames, svc.EnvCopier = groups, env, env, secrets.NewEnvCopier(env)
	svc.CreateSecrets = secrets.NewCreateSecretsSeeder(env)
	svc.EnvStoreHeld, svc.EnvSeedsFit = secrets.BlueprintEnvHeld(env), secrets.BlueprintSeedsFit(env)
	svc.EnvGroupPlacements, svc.EnvGroupWritesOwed, svc.EnvGroupRename = envgroups.GroupPlacements(groups), envgroups.GroupWritesOwed(groups), envgroups.GroupRename(groups)
	svc.EnvGroupProtectedLink = envgroups.GroupProtectedLink(groups)
	blueprints := newFakeBlueprintStore(store.Blueprint{ID: pushTestBlueprint, TenantID: "tea-a", Repo: "https://github.com/a/app", Branch: "main",
		Path: CanonicalBlueprintFilename, Status: "active", Name: "app", AutoSync: true, Manifest: storedFile})
	svc.Blueprints = blueprints
	w := &pushWorkspace{svc: svc, st: st, blueprints: blueprints, groups: rows, kv: kv, env: env}
	// What the workspace holds before the Blueprint reaches any of it.
	if _, err := svc.DeployStack(asMember("admin"), DeployRequest{OwnerID: "tea-a", Manifest: pushFixture}); err != nil {
		t.Fatalf("deploy the fixture: %v", err)
	}
	for _, service := range []string{"legacy", "helper"} {
		if _, err := env.SetEnvVar(asMember("admin"), service, "TOKEN", secrets.EnvVarWrite{Value: service + "-token", ValueSet: true}); err != nil {
			t.Fatal(err)
		}
	}
	return w
}

func asMember(subject string) context.Context {
	return core.WithIdentity(context.Background(), core.Identity{Subject: subject, Method: "session"})
}

// push delivers file and runs the worker once: what the sync recorded.
func (w *pushWorkspace) push(t *testing.T, file string) (state, message string) {
	t.Helper()
	w.svc.GitFetcher = fakeBlueprintFetcher{contents: file}
	if _, err := w.blueprints.EnqueueBlueprintAutoSyncIntent(context.Background(), store.BlueprintAutoSyncIntent{
		BlueprintID: pushTestBlueprint, TenantID: "tea-a", DeliveryDigest: fmt.Sprintf("d%d", time.Now().UnixNano()),
		CommitSHA: testCommitSHA, Path: CanonicalBlueprintFilename,
	}); err != nil {
		t.Fatal(err)
	}
	w.blueprints.lastSyncUpdate = store.BlueprintSync{}
	if err := (&BlueprintAutoSyncWorker{Svc: w.svc}).tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if e := w.blueprints.lastSyncUpdate.ErrorMessage; e != nil {
		message = *e
	}
	return w.blueprints.lastSyncUpdate.State, message
}

func (w *pushWorkspace) mustPush(t *testing.T, file string) {
	t.Helper()
	if state, message := w.push(t, file); state != store.BlueprintSyncStateSuccess {
		t.Fatalf("push = %s (%s), want applied", state, message)
	}
}

// pushError is the same push's refusal, with the code the sync history does
// not carry.
func (w *pushWorkspace) pushError(file string) error {
	w.svc.GitFetcher = fakeBlueprintFetcher{contents: file}
	b := w.blueprints.blueprints[pushTestBlueprint]
	ctx := core.WithActingTenant(core.WithWorkspace(context.Background(), "tea-a"), "tea-a") // as the worker's
	_, err := w.svc.runSync(core.WithBlueprintSync(ctx), b, "", "", nil, nil)
	return err
}

func (w *pushWorkspace) manualSync(subject, file string) error {
	w.svc.GitFetcher = fakeBlueprintFetcher{contents: file}
	_, err := w.svc.SyncBlueprint(asMember(subject), pushTestBlueprint, "tea-a", "", "", nil)
	return err
}

func (w *pushWorkspace) mustSyncAsAdmin(t *testing.T, file string) {
	t.Helper()
	if err := w.manualSync("admin", file); err != nil {
		t.Fatalf("an Admin's Manual sync = %v, want applied", err)
	}
}

// refused asserts that file is refused for whoever apply applies it as, for
// want of an Admin, and that nothing at all was written.
func (w *pushWorkspace) refused(t *testing.T, who string, apply func() error) {
	t.Helper()
	before := w.state(t)
	err := apply()
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != core.ProtectedPlacementCode || !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("%s = %v, want %s", who, err, core.ProtectedPlacementCode)
	}
	if after := w.state(t); after != before {
		t.Fatalf("%s was refused and wrote:\n--- before\n%s\n--- after\n%s", who, before, after)
	}
}

// pushRefused is refused for a push, which also leaves the stored file.
func (w *pushWorkspace) pushRefused(t *testing.T, file string) {
	t.Helper()
	stored := w.file()
	w.refused(t, "the push", func() error { return w.pushError(file) })
	if got := w.file(); got != stored {
		t.Fatalf("the refused push stored %q, want %q", got, stored)
	}
}

// file is the Blueprint's stored file.
func (w *pushWorkspace) file() string { return w.blueprints.blueprints[pushTestBlueprint].Manifest }

// state is everything an apply writes: every object with its resource
// version, the groupings, the env groups, the secrets and the claims.
func (w *pushWorkspace) state(t *testing.T) string {
	t.Helper()
	ctx := context.Background()
	var apps appv1alpha1.AppList
	var databases appv1alpha1.DatabaseList
	var keyValues appv1alpha1.KeyValueList
	if err := errors.Join(w.svc.Client.List(ctx, &apps), w.svc.Client.List(ctx, &databases), w.svc.Client.List(ctx, &keyValues)); err != nil {
		t.Fatal(err)
	}
	groups, err := w.groups.ListEnvGroups(ctx, "tea-a")
	if err != nil {
		t.Fatal(err)
	}
	claims := map[string]string{}
	for k, owner := range w.blueprints.claims {
		claims[fmt.Sprintf("%v", k)] = owner + " " + w.blueprints.claimIDs[k]
	}
	out, err := json.MarshalIndent([]any{apps.Items, databases.Items, keyValues.Items, w.st.projects, w.st.environments, w.st.placements,
		len(w.st.appCreates), groups, w.kv.m, claims, w.blueprints.envGroupClaims}, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func (w *pushWorkspace) app(t *testing.T, name string) *appv1alpha1.App {
	t.Helper()
	return getTenantApp(t, w.svc.Client, "tea-a", name)
}

// database is the Postgres displayed as name.
func (w *pushWorkspace) database(t *testing.T, name string) appv1alpha1.Database {
	t.Helper()
	var list appv1alpha1.DatabaseList
	if err := w.svc.Client.List(context.Background(), &list); err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(list.Items, func(d appv1alpha1.Database) bool { return d.Spec.Name == name })
	if i < 0 {
		t.Fatalf("no Postgres %q", name)
	}
	return list.Items[i]
}

// stored is service's variables in the env store.
func (w *pushWorkspace) stored(t *testing.T, service string) map[string]string {
	t.Helper()
	vars, err := w.env.ListEnvVars(asMember("admin"), service)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, v := range vars {
		out[v.Key] = v.Value
	}
	return out
}

const storedFile = "services: []\n"

const pushFixture = `projects:
  - name: shop
    environments:
      - name: production
        permissions: {protection: enabled}
        databases:
          - {name: orders, plan: basic-256mb, ipAllowList: []}
        envVarGroups:
          - name: prod-secrets
            envVars:
              - {key: API_KEY, value: live}
        services:
          - {name: legacy, type: web, runtime: image, image: {url: "nginx:1"}, plan: starter, envVars: [{fromGroup: common}]}
          - {name: sessions, type: keyvalue, plan: starter, ipAllowList: []}
databases:
  - {name: plain, plan: basic-256mb, ipAllowList: []}
envVarGroups:
  - name: shared
    envVars:
      - {key: A, value: b}
  - name: common
    envVars:
      - {key: LEVEL, value: live}
services:
  - {name: cache, type: keyvalue, plan: starter, ipAllowList: []}
  - {name: helper, type: web, runtime: image, image: {url: "nginx:1"}, plan: starter}
`

// webFile declares one image-backed web service at the top level.
func webFile(name, image string, env ...string) string {
	return "services:\n" + webEntry("  ", name, image, env...)
}

// productionFile declares one web service in the protected environment.
func productionFile(name, image string, env ...string) string {
	return "projects:\n  - name: shop\n    environments:\n      - name: production\n        services:\n" + webEntry("          ", name, image, env...)
}

func webEntry(indent, name, image string, env ...string) string {
	entry := indent + "- {name: " + name + ", type: web, runtime: image, image: {url: \"" + image + "\"}, plan: starter"
	if len(env) > 0 {
		entry += ", envVars: [" + strings.Join(env, ", ") + "]"
	}
	return entry + "}\n"
}

const (
	ordersURL   = `{key: DATABASE_URL, fromDatabase: {name: orders, property: connectionString}}`
	sessionsURL = `{key: CACHE_URL, fromService: {type: keyvalue, name: sessions, property: connectionString}}`
	legacyToken = `{key: COPIED, fromService: {type: web, name: legacy, envVarKey: TOKEN}}`
)

const (
	helperLevel = `{key: COPIED, fromService: {type: web, name: helper, envVarKey: LEVEL}}`
	commonGroup = "envVarGroups:\n  - {name: common, envVars: [{key: LEVEL, value: live}]}\n"

	productionDatastores = `projects:
  - name: shop
    environments:
      - name: production
        databases:
          - {name: orders, plan: basic-256mb, ipAllowList: []}
        services:
          - {name: sessions, type: keyvalue, plan: starter, ipAllowList: []}
`
)

// helperLinks has an Admin link groups to helper, which is in no environment
// and under no Blueprint.
func helperLinks(groups ...string) func(*testing.T, *pushWorkspace) {
	return func(t *testing.T, w *pushWorkspace) {
		t.Helper()
		for _, group := range groups {
			if err := w.svc.EnvGroups.LinkEnvGroup(asMember("admin"), group, w.app(t, "helper").Name); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// helperRuns has an Admin deploy helper with env.
func helperRuns(env ...string) func(*testing.T, *pushWorkspace) {
	return adminDeploys(webFile("helper", "nginx:1", env...))
}

func adminDeploys(file string) func(*testing.T, *pushWorkspace) {
	return func(t *testing.T, w *pushWorkspace) {
		t.Helper()
		if _, err := w.svc.DeployStack(asMember("admin"), DeployRequest{OwnerID: "tea-a", Manifest: file}); err != nil {
			t.Fatal(err)
		}
	}
}

// monoFile declares one build source, with env.
func monoFile(command string, env ...string) string {
	return "buildSources:\n  - name: mono\n    git:\n      repo: https://github.com/a/app\n      branch: main\n      runtime: node\n      buildCommand: " + command + "\n" +
		"      envVars: [" + strings.Join(env, ", ") + "]\n"
}

// copied checks what web copied.
func copied(want string) func(*testing.T, *pushWorkspace) {
	return func(t *testing.T, w *pushWorkspace) {
		t.Helper()
		if got := w.stored(t, "web")["COPIED"]; got != want {
			t.Errorf("COPIED = %q, want %q", got, want)
		}
	}
}

// managesInProduction has an Admin put the Blueprint's first resources in the
// protected environment.
func managesInProduction(t *testing.T, w *pushWorkspace) {
	t.Helper()
	w.mustSyncAsAdmin(t, productionDatastores)
}

// A push applies what no Admin has to decide: everything outside a protected
// environment, a protected datastore's address, and creating in or moving into
// a protected environment where its Blueprint already manages something.
func TestAPushAppliesWhatNeedsNoAdmin(t *testing.T) {
	for name, tc := range map[string]struct {
		setup func(t *testing.T, w *pushWorkspace)
		file  string
		check func(t *testing.T, w *pushWorkspace)
	}{
		"a Postgres outside a protected environment": {
			file: webFile("web", "a:1", `{key: DATABASE_URL, fromDatabase: {name: plain, property: connectionString}}`),
		},
		"a Key Value outside a protected environment": {
			file: webFile("web", "a:1", `{key: CACHE_URL, fromService: {type: keyvalue, name: cache, property: connectionString}}`),
		},
		"a protected datastore's address": {
			file: webFile("web", "a:1", `{key: DB_HOST, fromDatabase: {name: orders, property: host}}`, `{key: DB_USER, fromDatabase: {name: orders, property: user}}`,
				`{key: CACHE_HOST, fromService: {type: keyvalue, name: sessions, property: host}}`),
		},
		"adopting resources outside a protected environment": {
			file: "databases:\n  - {name: plain, plan: basic-256mb, ipAllowList: [{source: 203.0.113.7/32}]}\n" +
				"envVarGroups:\n  - {name: shared, envVars: [{key: A, value: c}]}\n" + webFile("helper", "a:1", `{key: X, value: y}`),
			check: func(t *testing.T, w *pushWorkspace) {
				if app := w.app(t, "helper"); app.Spec.Image != "a:1" || app.Labels[core.LabelBlueprint] != pushTestBlueprint {
					t.Errorf("helper = %s managed by %q", app.Spec.Image, app.Labels[core.LabelBlueprint])
				}
			},
		},
		"a group the workspace has": {
			file: webFile("web", "a:1", `{fromGroup: shared}`),
			check: func(t *testing.T, w *pushWorkspace) {
				if linked := len(w.app(t, "web").Spec.EnvFromSecrets); linked == 0 {
					t.Error("web links no group")
				}
			},
		},
		"a group linked to a service the workspace has": {
			file: webFile("helper", "a:1", `{fromGroup: shared}`),
			check: func(t *testing.T, w *pushWorkspace) {
				if linked := len(w.app(t, "helper").Spec.EnvFromSecrets); linked == 0 {
					t.Error("helper links no group")
				}
			},
		},
		"a group the file declares": {
			file: "envVarGroups:\n  - {name: mine, envVars: [{key: A, value: b}, {key: MINTED, generateValue: true}]}\n" + webFile("web", "a:1", `{fromGroup: mine}`),
			check: func(t *testing.T, w *pushWorkspace) {
				if linked := len(w.app(t, "web").Spec.EnvFromSecrets); linked == 0 {
					t.Error("web links no group")
				}
			},
		},
		"a copy of a generated value": {
			file: webFile("web", "a:1", `{key: SECRET, generateValue: true}`) + webEntry("  ", "worker", "a:1", `{key: COPIED, fromService: {type: web, name: web, envVarKey: SECRET}}`),
			check: func(t *testing.T, w *pushWorkspace) {
				if minted := w.stored(t, "web")["SECRET"]; minted == "" || w.stored(t, "worker")["COPIED"] != minted {
					t.Errorf("web holds %q, worker %q; want one minted value", minted, w.stored(t, "worker")["COPIED"])
				}
			},
		},
		"a copy from a service outside a protected environment": {
			file:  webFile("web", "a:1", `{key: COPIED, fromService: {type: web, name: helper, envVarKey: TOKEN}}`),
			check: copied("helper-token"),
		},
		"a service's own variable, beside a group a protected service links": {
			setup: helperLinks("common"),
			file:  webFile("web", "a:1", `{key: COPIED, fromService: {type: web, name: helper, envVarKey: TOKEN}}`),
			check: copied("helper-token"),
		},
		"a service's own variable, over a group's that a protected service links": {
			setup: func(t *testing.T, w *pushWorkspace) {
				helperLinks("common")(t, w)
				if _, err := w.env.SetEnvVar(asMember("admin"), "helper", "LEVEL", secrets.EnvVarWrite{Value: "own", ValueSet: true}); err != nil {
					t.Fatal(err)
				}
			},
			file:  webFile("web", "a:1", helperLevel),
			check: copied("own"),
		},
		"a copy of another group's variable": {
			setup: helperLinks("shared", "common"),
			file:  webFile("web", "a:1", `{key: COPIED, fromService: {type: web, name: helper, envVarKey: A}}`),
			check: copied("b"),
		},
		"a copy of a variable from a group the Blueprint uses": {
			setup: func(t *testing.T, w *pushWorkspace) {
				helperLinks("common")(t, w)
				w.mustSyncAsAdmin(t, webFile("web", "a:0", `{fromGroup: common}`))
			},
			file:  webFile("web", "a:1", `{fromGroup: common}`, helperLevel),
			check: copied("live"),
		},
		"a copy of a variable from a group the Blueprint manages": {
			setup: func(t *testing.T, w *pushWorkspace) {
				helperLinks("common")(t, w)
				w.mustSyncAsAdmin(t, commonGroup)
			},
			file:  commonGroup + webFile("web", "a:1", helperLevel),
			check: copied("live"),
		},
		"a copy of a protected datastore's address": {
			setup: helperRuns(`{key: DB_HOST, fromDatabase: {name: orders, property: host}}`),
			file:  webFile("web", "a:1", `{key: COPIED, fromService: {type: web, name: helper, envVarKey: DB_HOST}}`),
		},
		"adopting a service that runs with nothing protected": {
			setup: helperRuns(`{fromGroup: shared}`, `{key: DATABASE_URL, fromDatabase: {name: plain, property: connectionString}}`,
				`{key: DB_HOST, fromDatabase: {name: orders, property: host}}`),
			file: webFile("helper", "a:1"),
		},
		"adopting a service whose group the Blueprint uses": {
			setup: func(t *testing.T, w *pushWorkspace) {
				helperLinks("common")(t, w)
				w.mustSyncAsAdmin(t, webFile("web", "a:0", `{fromGroup: common}`))
			},
			file: webFile("web", "a:1", `{fromGroup: common}`) + webEntry("  ", "helper", "a:1"),
		},
		"adopting a service that reads a Postgres and a Key Value the Blueprint manages": {
			setup: func(t *testing.T, w *pushWorkspace) {
				helperRuns(ordersURL, sessionsURL)(t, w)
				w.mustSyncAsAdmin(t, productionDatastores)
			},
			file: productionDatastores + webFile("helper", "a:1"),
		},
		"a service the Blueprint manages, linked to such a group since": {
			setup: func(t *testing.T, w *pushWorkspace) {
				w.mustPush(t, webFile("helper", "a:0"))
				helperLinks("common")(t, w)
			},
			file:  webFile("helper", "a:1") + webEntry("  ", "web", "a:1", helperLevel),
			check: copied("live"),
		},
		"a generated value on a service the workspace has": {
			file: webFile("helper", "a:1", `{key: MINTED, generateValue: true}`),
			check: func(t *testing.T, w *pushWorkspace) {
				if got := w.stored(t, "helper"); got["MINTED"] == "" || got["TOKEN"] != "helper-token" {
					t.Errorf("helper's variables = %v", slices.Collect(maps.Keys(got)))
				}
			},
		},
		"creating in a protected environment": {
			setup: managesInProduction,
			file:  productionFile("web", "a:1", `{key: MINTED, generateValue: true}`),
			check: func(t *testing.T, w *pushWorkspace) {
				if w.app(t, "web").Labels[core.LabelEnvironment] == "" {
					t.Error("web is in no environment")
				}
			},
		},
		"moving into a protected environment": {
			setup: managesInProduction,
			file:  productionFile("helper", "a:1"),
			check: func(t *testing.T, w *pushWorkspace) {
				if w.app(t, "helper").Labels[core.LabelEnvironment] == "" {
					t.Error("helper did not move")
				}
			},
		},
		"moving into a protected environment from one that is not": {
			setup: func(t *testing.T, w *pushWorkspace) {
				adminDeploys(strings.ReplaceAll(productionFile("helper", "nginx:1"), "production", "staging"))(t, w)
				managesInProduction(t, w)
			},
			file:  productionFile("helper", "a:1"),
			check: func(t *testing.T, w *pushWorkspace) { w.isIn(t, BlueprintResourceService, "helper", "production") },
		},
		"moving out of an environment that is not protected": {
			setup: adminDeploys(strings.ReplaceAll(productionFile("helper", "nginx:1"), "production", "staging")),
			file:  "ungrouped:\n  " + strings.ReplaceAll(webFile("helper", "a:1"), "\n ", "\n   "),
			check: func(t *testing.T, w *pushWorkspace) { w.isIn(t, BlueprintResourceService, "helper", "") },
		},
		"no longer declaring what is in a protected environment": {
			setup: managesInProduction,
			file:  webFile("web", "a:1"),
			check: func(t *testing.T, w *pushWorkspace) {
				w.isIn(t, BlueprintResourcePostgres, "orders", "production")
				w.isIn(t, BlueprintResourceKeyValue, "sessions", "production")
			},
		},
		"declaring what is in a protected environment at the top level": {
			setup: managesInProduction,
			file: "databases:\n  - {name: orders, plan: basic-256mb, ipAllowList: []}\n" + webFile("web", "a:1") +
				"  - {name: sessions, type: keyvalue, plan: starter, ipAllowList: []}\n",
			check: func(t *testing.T, w *pushWorkspace) {
				w.isIn(t, BlueprintResourcePostgres, "orders", "production")
				w.isIn(t, BlueprintResourceKeyValue, "sessions", "production")
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newPushWorkspace(t)
			if tc.setup != nil {
				tc.setup(t, w)
			}
			w.mustPush(t, tc.file)
			if tc.check != nil {
				tc.check(t, w)
			}
			// The next one, which finds all of it applied, applies too.
			w.mustPush(t, strings.ReplaceAll(tc.file, "a:1", "a:2"))
		})
	}
}

// What a file would newly read or manage in a protected environment waits for
// an Admin: a push is refused with nothing written, whatever kind of resource
// it names, and so is a Developer's Manual sync. One by an Admin settles it,
// and later pushes apply.
func TestNewReachIntoAProtectedEnvironmentTakesAnAdminOnce(t *testing.T) {
	for name, tc := range map[string]struct {
		file string
		// names is the resource the refusal names.
		names string
	}{
		"reading a Postgres's connection string": {webFile("web", "a:1", ordersURL), `database "orders"`},
		"reading a Postgres's password": {
			webFile("web", "a:1", `{key: PGPASSWORD, fromDatabase: {name: orders, property: password}}`), `database "orders"`,
		},
		"reading a Key Value's connection string": {webFile("web", "a:1", sessionsURL), `key value "sessions"`},
		"reading a Postgres from a build source": {
			"buildSources:\n  - name: mono\n    git:\n      repo: https://github.com/a/app\n      branch: main\n      runtime: node\n      buildCommand: make\n" +
				"      envVars: [" + ordersURL + "]\n" + webFile("web", "a:1"), `database "orders"`,
		},
		"reading an env group": {productionFile("web", "a:1", `{fromGroup: prod-secrets}`), `env group "prod-secrets"`},
		"reading an env group a service there links": {
			webFile("web", "a:1", `{fromGroup: common}`), `env group "common" linked to a service`,
		},
		"reading an env group a service there links from a build source": {
			"buildSources:\n  - name: mono\n    git:\n      repo: https://github.com/a/app\n      branch: main\n      runtime: node\n      buildCommand: make\n" +
				"      envVars: [{fromGroup: common}]\n" + webFile("web", "a:1"), `env group "common" linked to a service`,
		},
		"copying a service's variable":         {webFile("web", "a:1", legacyToken), `service "legacy"`},
		"managing a service, unchanged":        {productionFile("legacy", "nginx:1"), `service "legacy"`},
		"managing a service, with a new image": {productionFile("legacy", "a:1"), `service "legacy"`},
		"managing a service from the top level": {
			webFile("legacy", "a:1", `{key: X, value: y}`), `service "legacy"`,
		},
		"managing a Postgres": {
			"databases:\n  - {name: orders, plan: basic-256mb, ipAllowList: [{source: 0.0.0.0/0}]}\n" + webFile("web", "a:1"), `database "orders"`,
		},
		"managing a Postgres, unchanged": {
			"databases:\n  - {name: orders, plan: basic-256mb, ipAllowList: []}\n" + webFile("web", "a:1"), `database "orders"`,
		},
		"managing a Key Value": {
			"services:\n  - {name: sessions, type: keyvalue, plan: starter, ipAllowList: [{source: 0.0.0.0/0}]}\n" + webEntry("  ", "web", "a:1"), `key value "sessions"`,
		},
		"managing an env group": {
			"envVarGroups:\n  - {name: prod-secrets, envVars: [{key: API_KEY, value: other}]}\n" + webFile("web", "a:1"), `env group "prod-secrets"`,
		},
		"managing an env group, unchanged": {
			"envVarGroups:\n  - {name: prod-secrets, envVars: []}\n" + webFile("web", "a:1"), `env group "prod-secrets"`,
		},
		"managing an env group a service there links": {
			"envVarGroups:\n  - {name: common, envVars: [{key: LEVEL, value: other}]}\n" + webFile("web", "a:1"), `env group "common" linked to a service`,
		},
		"managing an env group a service there links, unchanged": {
			"envVarGroups:\n  - {name: common, envVars: []}\n" + webFile("web", "a:1"), `env group "common" linked to a service`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newPushWorkspace(t)
			w.pushWaitsForAnAdmin(t, tc.file, tc.names)
			w.refused(t, "a Developer's Manual sync", func() error { return w.manualSync("dev", tc.file) })
			w.mustSyncAsAdmin(t, tc.file)
			w.mustPush(t, strings.ReplaceAll(tc.file, "a:1", "a:2"))
		})
	}
}

// isIn checks the environment of the project shop that a resource is in, ""
// for none; a service's row and App agree on it.
func (w *pushWorkspace) isIn(t *testing.T, kind BlueprintResourceKind, name, environment string) {
	t.Helper()
	ctx, want := context.Background(), ""
	if environment != "" {
		want = storageEnvID(t, w.st.blueprintGroupingTestStore, "shop", environment)
	}
	var got string
	switch kind {
	case BlueprintResourceService:
		app := w.app(t, name)
		got = app.Labels[core.LabelEnvironment]
		if row, err := w.st.rowEnvironment(ctx, managedAppID(app)); err != nil || row != got {
			t.Errorf("%s's row is in %q (%v), its App in %q", name, row, err, got)
		}
	case BlueprintResourcePostgres:
		got = w.database(t, name).Labels[core.LabelEnvironment]
	case BlueprintResourceKeyValue:
		var list appv1alpha1.KeyValueList
		if err := w.svc.Client.List(ctx, &list); err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(list.Items, func(kv appv1alpha1.KeyValue) bool { return kv.Spec.Name == name })
		if i < 0 {
			t.Fatalf("no Key Value %q", name)
		}
		got = list.Items[i].Labels[core.LabelEnvironment]
	case BlueprintResourceEnvVarGroup:
		groups, err := w.groups.ListEnvGroups(ctx, "tea-a")
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(groups, func(g store.EnvGroup) bool { return g.Name == name })
		if i < 0 {
			t.Fatalf("no env group %q", name)
		}
		got = groups[i].EnvironmentID
	default:
		t.Fatalf("no placement for %s", kind)
	}
	if got != want {
		t.Errorf("%s %q is in environment %q, want %q (%s)", kind, name, got, want, environment)
	}
}

// movable is one resource of each kind that can be in an environment, as a
// file declares it.
type movable struct {
	kind                 BlueprintResourceKind
	name, section, entry string
}

var movables = []movable{
	{BlueprintResourceService, "web", "services", `{name: web, type: web, runtime: image, image: {url: "nginx:1"}, plan: starter}`},
	{BlueprintResourcePostgres, "orders", "databases", "{name: orders, plan: basic-256mb, ipAllowList: []}"},
	{BlueprintResourceKeyValue, "sessions", "services", "{name: sessions, type: keyvalue, plan: starter, ipAllowList: []}"},
	{BlueprintResourceEnvVarGroup, "prod-secrets", "envVarGroups", "{name: prod-secrets, envVars: [{key: API_KEY, value: live}]}"},
}

// in declares m in environment of the project shop, "" for ungrouped, beside a
// service at the top level that runs image.
func (m movable) in(environment, image string) string {
	file := "ungrouped:\n  " + m.section + ":\n    - " + m.entry + "\n"
	if environment != "" {
		file = "projects:\n  - name: shop\n    environments:\n      - name: " + environment + "\n        " + m.section + ":\n          - " + m.entry + "\n"
	}
	return file + webFile("beside", image)
}

// environmentSettings has an Admin create staging, which is not protected, and
// vault, which is, with a service each, and gives production, protected
// already, these settings too.
func (w *pushWorkspace) environmentSettings(t *testing.T, isolated bool, rules ...core.IPAllowListEntry) {
	t.Helper()
	adminDeploys("projects:\n  - name: shop\n    environments:\n      - name: staging\n        services:\n"+webEntry("          ", "stays", "nginx:1")+
		"      - name: vault\n        permissions: {protection: enabled}\n        services:\n"+webEntry("          ", "locked", "nginx:1"))(t, w)
	w.setACL(t, "production", core.ProtectedStatusProtected, isolated, rules...)
}

// setACL gives environment of the project shop these access settings.
func (w *pushWorkspace) setACL(t *testing.T, environment, status string, isolated bool, rules ...core.IPAllowListEntry) {
	t.Helper()
	if err := w.st.SetEnvironmentACL(context.Background(), storageEnvID(t, w.st.blueprintGroupingTestStore, "shop", environment), status, isolated, rules); err != nil {
		t.Fatal(err)
	}
}

// A resource leaves a protected environment only as an Admin has it, whatever
// kind it is, wherever it goes and whatever else the environment sets: a push
// waits, and so does everything else in its file. One Manual sync by an Admin
// makes the move, and later pushes of the file apply.
func TestAMoveOutOfAProtectedEnvironmentTakesAnAdminOnce(t *testing.T) {
	waits := func(t *testing.T, w *pushWorkspace, m movable, to string) {
		t.Helper()
		w.mustSyncAsAdmin(t, m.in("production", "a:0"))
		w.isIn(t, m.kind, m.name, "production")
		file := m.in(to, "a:1")
		w.pushWaitsForAnAdmin(t, file, "a push cannot move "+namedResource(m.kind, m.name)+" out of the protected environment", "later pushes then apply")
		w.refused(t, "a Developer's Manual sync", func() error { return w.manualSync("dev", file) })
		w.mustSyncAsAdmin(t, file)
		w.isIn(t, m.kind, m.name, to)
		w.mustPush(t, m.in(to, "a:2"))
		w.isIn(t, m.kind, m.name, to)
		if image := w.app(t, "beside").Spec.Image; image != "a:2" {
			t.Errorf("beside runs %s, want what the last push declares", image)
		}
	}
	for _, m := range movables {
		for to, name := range map[string]string{"": "none", "staging": "another", "fresh": "a new one", "vault": "another protected one"} {
			t.Run(string(m.kind)+" to "+name, func(t *testing.T) {
				w := newPushWorkspace(t)
				w.environmentSettings(t, false)
				waits(t, w, m, to)
			})
		}
		t.Run(string(m.kind)+" from an isolated one", func(t *testing.T) {
			w := newPushWorkspace(t)
			w.environmentSettings(t, true)
			waits(t, w, m, "")
		})
		t.Run(string(m.kind)+" from one with inbound IP rules", func(t *testing.T) {
			w := newPushWorkspace(t)
			w.environmentSettings(t, false, core.IPAllowListEntry{CIDRBlock: "203.0.113.7/32"})
			waits(t, w, m, "")
		})
	}
	t.Run("an approved plan", func(t *testing.T) {
		w, m := newPushWorkspace(t), movables[1]
		w.mustSyncAsAdmin(t, m.in("production", "a:0"))
		w.pushWaitsForAnAdmin(t, m.in("", "a:1"))
		w.adminApproves(t)
		w.isIn(t, m.kind, m.name, "")
		w.mustPush(t, m.in("", "a:2"))
	})
}

// adminApproves plans the file pushed last and approves the plan, as the
// dashboard's Manual sync does: a Developer's approval is refused, and an
// Admin's applies it.
func (w *pushWorkspace) adminApproves(t *testing.T) {
	t.Helper()
	plan := func() {
		t.Helper()
		planned, err := w.svc.PlanBlueprint(asMember("admin"), pushTestBlueprint, "tea-a")
		if err != nil || planned.PlanningOutcome != PlanningPlanned {
			t.Fatalf("plan = %+v, %v; want planned", planned, err)
		}
	}
	approve := func(subject string) error {
		_, err := w.svc.ApproveBlueprint(asMember(subject), pushTestBlueprint, "tea-a", "", nil)
		return err
	}
	plan()
	w.refused(t, "a Developer's approval", func() error { return approve("dev") })
	plan()
	if err := approve("admin"); err != nil {
		t.Fatalf("an Admin's approval = %v", err)
	}
}

// entrants is one resource of each kind that can be in an environment, none of
// which the workspace has.
var entrants = []movable{
	movables[0],
	{BlueprintResourcePostgres, "reports", "databases", "{name: reports, plan: basic-256mb, ipAllowList: []}"},
	{BlueprintResourceKeyValue, "queue", "services", "{name: queue, type: keyvalue, plan: starter, ipAllowList: []}"},
	{BlueprintResourceEnvVarGroup, "settings", "envVarGroups", "{name: settings, envVars: [{key: MODE, value: live}]}"},
}

// placed declares each of resources in environment of the project shop, whose
// settings the file states as controls.
func placed(environment, controls string, resources ...movable) string {
	file := "projects:\n  - name: shop\n    environments:\n      - name: " + environment + "\n" + controls
	for _, section := range []string{"services", "databases", "envVarGroups"} {
		entries := ""
		for _, m := range resources {
			if m.section == section {
				entries += "          - " + m.entry + "\n"
			}
		}
		if entries != "" {
			file += "        " + section + ":\n" + entries
		}
	}
	return file
}

// areIn checks that each of resources is in environment.
func (w *pushWorkspace) areIn(t *testing.T, environment string, resources ...movable) {
	t.Helper()
	for _, m := range resources {
		w.isIn(t, m.kind, m.name, environment)
	}
}

// An Admin decides that a Blueprint places resources in a protected
// environment, whatever kind they are and whether the file creates them there
// or moves them in: a push waits, and so does everything else in its file. One
// Manual sync by an Admin places the first, and later pushes add to that
// environment, and to no other protected one.
func TestAFirstPlacementInAProtectedEnvironmentTakesAnAdminOnce(t *testing.T) {
	for _, m := range entrants {
		for name, before := range map[string]string{
			"created": "", "moved in from none": m.in("", "a:0"), "moved in from another": m.in("staging", "a:0"),
		} {
			t.Run(string(m.kind)+" "+name, func(t *testing.T) {
				w := newPushWorkspace(t)
				w.environmentSettings(t, false)
				if before != "" {
					w.mustPush(t, before)
				}
				refusal := "a push cannot place " + namedResource(m.kind, m.name) + " in the protected environment"
				file := m.in("production", "a:1")
				w.pushWaitsForAnAdmin(t, file, refusal, "manages nothing yet", "later pushes then apply")
				w.refusedUnrecorded(t, "a Developer's Manual sync", func() error { return w.manualSync("dev", file) })
				w.mustSyncAsAdmin(t, file)
				w.areIn(t, "production", m)
				w.mustPush(t, m.in("production", "a:2"))
				if image := w.app(t, "beside").Spec.Image; image != "a:2" {
					t.Errorf("beside runs %s, want what the last push declares", image)
				}
				w.pushWaitsFor(t, "vault", placed("vault", "", movable{BlueprintResourceService, "second", "services",
					`{name: second, type: web, runtime: image, image: {url: "nginx:1"}, plan: starter}`}), `a push cannot place service "second" in`)
				w.mustPush(t, placed("production", "", entrants...))
				w.areIn(t, "production", entrants...)
			})
		}
	}
	t.Run("an approved plan", func(t *testing.T) {
		w := newPushWorkspace(t)
		w.pushWaitsForAnAdmin(t, placed("production", "", entrants[0]))
		w.adminApproves(t)
		w.mustPush(t, placed("production", "", entrants...))
		w.areIn(t, "production", entrants...)
	})
	t.Run("again once the file declares nothing there", func(t *testing.T) {
		w := newPushWorkspace(t)
		w.mustSyncAsAdmin(t, placed("production", "", entrants...))
		w.mustPush(t, webFile("beside", "a:1"))
		w.pushWaitsForAnAdmin(t, productionFile("second", "a:1"), `a push cannot place service "second" in`)
	})
	// Linking a group to a service there puts nothing of the Blueprint there.
	t.Run("a Blueprint whose group a service there links", func(t *testing.T) {
		w := newPushWorkspace(t)
		w.mustPush(t, "envVarGroups:\n  - {name: shared, envVars: [{key: A, value: b}]}\n")
		if err := w.svc.EnvGroups.LinkEnvGroup(asMember("admin"), "shared", w.app(t, "legacy").Name); err != nil {
			t.Fatal(err)
		}
		w.pushWaitsForAnAdmin(t, placed("production", "", entrants[0]), `a push cannot place service "web" in`)
	})
}

// A push places a Blueprint's first resources in an environment that is not
// protected, in one its own file creates, and in one that holds what the
// Blueprint manages, however that came to be protected or to be there.
func TestAPushPlacesWhereNoAdminHasToDecide(t *testing.T) {
	const protection = "        permissions: {protection: enabled}\n"
	for name, tc := range map[string]struct {
		environment, controls string
		setup                 func(t *testing.T, w *pushWorkspace)
	}{
		"an isolated environment with inbound IP rules": {environment: "staging", setup: func(t *testing.T, w *pushWorkspace) {
			w.setACL(t, "staging", core.ProtectedStatusUnprotected, true, core.IPAllowListEntry{CIDRBlock: "203.0.113.7/32"})
		}},
		"a protected environment the file creates": {environment: "fresh", controls: protection},
		"an environment protected since": {environment: "staging", setup: func(t *testing.T, w *pushWorkspace) {
			w.mustPush(t, placed("staging", "", entrants[1]))
			w.setACL(t, "staging", core.ProtectedStatusProtected, false)
		}},
		"a protected environment whose service has a row there that its App has yet to follow": {environment: "production", setup: func(t *testing.T, w *pushWorkspace) {
			w.mustSyncAsAdmin(t, placed("production", "", entrants[0]))
			app := w.app(t, "web")
			core.MarkServiceMove(app, "", app.Labels[core.LabelEnvironment])
			delete(app.Labels, core.LabelProject)
			delete(app.Labels, core.LabelEnvironment)
			if err := w.svc.Client.Update(context.Background(), app); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			w := newPushWorkspace(t)
			w.environmentSettings(t, false)
			if tc.setup != nil {
				tc.setup(t, w)
			}
			w.mustPush(t, placed(tc.environment, tc.controls, entrants[:2]...))
			w.mustPush(t, placed(tc.environment, tc.controls, entrants...))
			w.areIn(t, tc.environment, entrants...)
		})
	}
}

// A resource renamed outside the file, and a service whose move an earlier sync
// left halfway, are where they are, not where their name or their App says.
func TestAPushFindsWhatItMovesWhereItIs(t *testing.T) {
	const leaves = "out of the protected environment"
	t.Run("a renamed env group", func(t *testing.T) {
		w, group := newPushWorkspace(t), movables[3]
		w.mustSyncAsAdmin(t, group.in("production", "a:0"))
		byName, err := w.svc.EnvGroups.GroupIDsByName(asMember("admin"))
		if err != nil {
			t.Fatal(err)
		}
		if err := w.svc.EnvGroupRename(asMember("admin"), byName["prod-secrets"], "renamed"); err != nil {
			t.Fatal(err)
		}
		w.pushWaitsForAnAdmin(t, group.in("", "a:1"), `env group "prod-secrets" `+leaves)
	})
	t.Run("a renamed Postgres", func(t *testing.T) {
		w, postgres := newPushWorkspace(t), movables[1]
		w.mustSyncAsAdmin(t, postgres.in("production", "a:0"))
		renamed := w.database(t, "orders")
		renamed.Spec.Name = "renamed"
		if err := w.svc.Client.Update(context.Background(), &renamed); err != nil {
			t.Fatal(err)
		}
		w.pushWaitsForAnAdmin(t, postgres.in("", "a:1"), `database "orders" `+leaves)
	})
	t.Run("a service whose row did not follow its App", func(t *testing.T) {
		w, service := newPushWorkspace(t), movables[0]
		w.mustSyncAsAdmin(t, service.in("production", "a:0"))
		app := w.app(t, "web")
		core.MarkServiceMove(app, app.Labels[core.LabelEnvironment], "")
		delete(app.Labels, core.LabelProject)
		delete(app.Labels, core.LabelEnvironment)
		if err := w.svc.Client.Update(context.Background(), app); err != nil {
			t.Fatal(err)
		}
		w.pushWaitsForAnAdmin(t, service.in("", "a:1"), `service "web" `+leaves)
		w.mustSyncAsAdmin(t, service.in("", "a:1"))
		w.isIn(t, service.kind, service.name, "")
		w.mustPush(t, service.in("", "a:2"))
	})
}

// An environment protected after the push was judged keeps what is in it: the
// write asks again.
func TestAPushMovesNothingOutOfAnEnvironmentProtectedMeanwhile(t *testing.T) {
	for _, m := range movables {
		t.Run(string(m.kind), func(t *testing.T) {
			w := newPushWorkspace(t)
			w.environmentSettings(t, false)
			w.mustSyncAsAdmin(t, m.in("staging", "a:0"))
			staging := storageEnvID(t, w.st.blueprintGroupingTestStore, "shop", "staging")
			w.svc.BlueprintGroupsTx = changeOnGroupingTx{passThroughGroupingTx{groups: w.st}, func() {
				if err := w.st.SetEnvironmentACL(context.Background(), staging, core.ProtectedStatusProtected, false, nil); err != nil {
					t.Fatal(err)
				}
			}, new(bool)}
			err := w.pushError(m.in("fresh", "a:1"))
			if code := blueprintRefusalCode(err); code != core.ProtectedPlacementCode {
				t.Fatalf("push = %v, want %s", err, core.ProtectedPlacementCode)
			}
			w.isIn(t, m.kind, m.name, "staging")
		})
	}
}

// pushWaitsForAnAdmin is pushWaitsFor the environment production.
func (w *pushWorkspace) pushWaitsForAnAdmin(t *testing.T, file string, names ...string) {
	t.Helper()
	w.pushWaitsFor(t, "production", file, names...)
}

// pushWaitsFor asserts that a push of file is refused with nothing written or
// stored, in words that say each of names, the environment and what to do.
func (w *pushWorkspace) pushWaitsFor(t *testing.T, environment, file string, names ...string) {
	t.Helper()
	before, stored := w.state(t), w.file()
	state, message := w.push(t, file)
	if state != store.BlueprintSyncStateError {
		t.Fatalf("push = %s, want refused", state)
	}
	for _, want := range append(names, `"shop / `+environment+`"`, "Admin must run Manual sync") {
		if !strings.Contains(message, want) {
			t.Errorf("the sync's error %q does not say %q", message, want)
		}
	}
	if after := w.state(t); after != before || w.file() != stored {
		t.Fatalf("the refused push stored %q and wrote:\n--- before\n%s\n--- after\n%s", w.file(), before, after)
	}
	w.pushRefused(t, file)
}

// developerWaitsForAnAdmin asserts that a Developer's Manual sync of file and
// their create of a Blueprint from it are refused, and leave neither a stored
// file nor a Blueprint.
func (w *pushWorkspace) developerWaitsForAnAdmin(t *testing.T, file string) {
	t.Helper()
	w.refusedUnrecorded(t, "a Developer's Manual sync", func() error { return w.manualSync("dev", file) })
	w.refusedUnrecorded(t, "a Developer's create", func() error { return w.create("dev", file) })
}

const otherRepo = "https://github.com/a/other"

// create is subject's create of a Blueprint from otherRepo, which holds file.
func (w *pushWorkspace) create(subject, file string) error {
	w.svc.GitFetcher = fakeBlueprintFetcher{contents: file}
	_, err := w.svc.CreateBlueprint(asMember(subject), "tea-a", CreateBlueprintRequest{Repo: otherRepo, Branch: "main"})
	return err
}

// refusedUnrecorded is refused for an apply that also leaves the Blueprints,
// with their stored files and statuses, as they were.
func (w *pushWorkspace) refusedUnrecorded(t *testing.T, who string, apply func() error) {
	t.Helper()
	before := w.blueprints.recorded()
	w.refused(t, who, apply)
	if after := w.blueprints.recorded(); !reflect.DeepEqual(after, before) {
		t.Errorf("%s was refused and left the Blueprints %+v, want %+v", who, after, before)
	}
}

// A service or build source outside a protected environment may run with
// secrets of one: a group a service there links, a datastore's credential. A
// file that copies such a variable, or puts what runs with it under the
// Blueprint, reads the secret, so it waits for an Admin as a file that names
// the group or the datastore does.
func TestASecretAServiceRunsWithTakesAnAdminOnce(t *testing.T) {
	const (
		group     = `env group "common" linked to a service`
		postgres  = `database "orders"`
		keyValue  = `key value "sessions"`
		copies    = `copying from service "helper"`
		adopts    = `put service "helper", which runs with`
		takesMono = `put build source "mono", which runs with`
	)
	copyOf := func(key string) string {
		return webFile("web", "a:1", `{key: COPIED, fromService: {type: web, name: helper, envVarKey: `+key+`}}`)
	}
	for name, tc := range map[string]struct {
		setup func(t *testing.T, w *pushWorkspace)
		file  string
		names []string
	}{
		"copying a group's variable": {setup: helperLinks("common"), file: copyOf("LEVEL"), names: []string{copies, group}},
		"copying a group's variable, linked for the next deploy": {
			setup: func(t *testing.T, w *pushWorkspace) {
				if err := w.svc.EnvGroups.LinkEnvGroup(rollout.WithSaveOnly(asMember("admin")), "common", w.app(t, "helper").Name); err != nil {
					t.Fatal(err)
				}
			},
			file: copyOf("LEVEL"), names: []string{copies, group},
		},
		"copying a group's variable from a service another Blueprint manages": {
			setup: func(t *testing.T, w *pushWorkspace) {
				w.blueprints.blueprints["blp-other"] = store.Blueprint{ID: "blp-other", TenantID: "tea-a", Repo: "https://github.com/a/helper", Branch: "main",
					Path: CanonicalBlueprintFilename, Status: "active", Name: "helper", AutoSync: true}
				w.svc.GitFetcher = fakeBlueprintFetcher{contents: webFile("helper", "nginx:1", `{fromGroup: common}`)}
				if _, err := w.svc.SyncBlueprint(asMember("admin"), "blp-other", "tea-a", "", "", nil); err != nil {
					t.Fatal(err)
				}
			},
			file: copyOf("LEVEL"), names: []string{copies, group},
		},
		"copying a Postgres's connection string":  {setup: helperRuns(ordersURL), file: copyOf("DATABASE_URL"), names: []string{copies, postgres}},
		"copying a Key Value's connection string": {setup: helperRuns(sessionsURL), file: copyOf("CACHE_URL"), names: []string{copies, keyValue}},
		"managing a service that links a group":   {setup: helperLinks("common"), file: webFile("helper", "a:1"), names: []string{adopts, group}},
		"managing a service that links a group, unchanged": {
			setup: helperLinks("common"), file: webFile("helper", "nginx:1"), names: []string{adopts, group},
		},
		"managing a service that links a group, into a protected environment": {
			setup: helperLinks("common"), file: productionFile("helper", "a:1"), names: []string{adopts, group},
		},
		"managing a service that reads a Postgres":  {setup: helperRuns(ordersURL), file: webFile("helper", "a:1"), names: []string{adopts, postgres}},
		"managing a service that reads a Key Value": {setup: helperRuns(sessionsURL), file: webFile("helper", "a:1"), names: []string{adopts, keyValue}},
		"managing a build source that links a group": {
			setup: adminDeploys(monoFile("make", `{fromGroup: common}`)), file: monoFile("make all") + webFile("web", "a:1"), names: []string{takesMono, group},
		},
		"managing a build source that reads a Postgres": {
			setup: adminDeploys(monoFile("make", ordersURL)), file: monoFile("make all") + webFile("web", "a:1"), names: []string{takesMono, postgres},
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newPushWorkspace(t)
			tc.setup(t, w)
			w.pushWaitsForAnAdmin(t, tc.file, tc.names...)
			w.developerWaitsForAnAdmin(t, tc.file)
			w.mustSyncAsAdmin(t, tc.file)
			w.mustPush(t, strings.ReplaceAll(tc.file, "a:1", "a:2"))
		})
	}
}

// Each way a member applies a file under a Blueprint takes an Admin for a copy
// of a variable that holds a protected datastore's credential. Once one has
// made the copy, a Developer's own applies keep it.
func TestACopiedCredentialTakesAnAdminOnce(t *testing.T) {
	url := copyOf("COPIED", "helper", "DATABASE_URL")
	file := webFile("web", "a:1", url)
	setup := func(t *testing.T) *pushWorkspace {
		t.Helper()
		w := newPushWorkspace(t)
		helperRuns(ordersURL)(t, w)
		return w
	}
	t.Run("a Manual sync", func(t *testing.T) {
		w := setup(t)
		w.refusedUnrecorded(t, "a Developer's Manual sync", func() error { return w.manualSync("dev", file) })
		w.mustSyncAsAdmin(t, file)
		for who, again := range map[string]string{
			"unchanged":              file,
			"with a new image":       webFile("web", "a:2", url),
			"into a second service":  webFile("web", "a:2", url) + webEntry("  ", "worker", "a:2", url),
			"beside another service": webFile("web", "a:3", url) + webEntry("  ", "other", "a:3"),
		} {
			if err := w.manualSync("dev", again); err != nil {
				t.Errorf("a Developer's Manual sync of the copy, %s = %v, want applied", who, err)
			}
		}
		w.mustPush(t, webFile("web", "a:4", url))
	})
	t.Run("a file the member supplies", func(t *testing.T) {
		w := setup(t)
		supply := func(subject string) error {
			_, err := w.svc.SyncBlueprint(asMember(subject), pushTestBlueprint, "tea-a", file, "", nil)
			return err
		}
		w.refusedUnrecorded(t, "a Developer's own file", func() error { return supply("dev") })
		for _, subject := range []string{"admin", "dev"} {
			if err := supply(subject); err != nil {
				t.Fatalf("the own file of %s = %v, want applied", subject, err)
			}
		}
	})
	t.Run("a create", func(t *testing.T) {
		w := setup(t)
		w.refusedUnrecorded(t, "a Developer's create", func() error { return w.create("dev", file) })
		if err := w.create("admin", file); err != nil {
			t.Fatalf("an Admin's create = %v, want applied", err)
		}
	})
	t.Run("an approval", func(t *testing.T) {
		w := setup(t)
		w.svc.GitFetcher = fakeBlueprintFetcher{contents: file}
		w.adminApproves(t)
		if err := w.manualSync("dev", file); err != nil {
			t.Fatalf("a Developer's Manual sync after it = %v, want applied", err)
		}
	})
	t.Run("a deploy", func(t *testing.T) {
		w := setup(t)
		deploy := func(subject, repo string) error {
			_, err := w.svc.DeployStack(asMember(subject), DeployRequest{OwnerID: "tea-a", Repo: repo, Branch: "main", Manifest: file})
			return err
		}
		w.refusedUnrecorded(t, "a Developer's deploy that registers a Blueprint", func() error { return deploy("dev", otherRepo) })
		if err := deploy("admin", otherRepo); err != nil {
			t.Fatalf("an Admin's deploy = %v, want applied", err)
		}
		if err := deploy("dev", otherRepo); err != nil {
			t.Fatalf("a Developer's deploy after it = %v, want applied", err)
		}
		w = setup(t)
		if err := deploy("dev", ""); err != nil {
			t.Fatalf("a Developer's deploy under no Blueprint = %v, want applied", err)
		}
	})
}

// A Developer's Manual sync copies what is no Admin's to decide, whatever else
// the service it copies from runs with.
func TestADeveloperCopiesWhatNeedsNoAdmin(t *testing.T) {
	for name, tc := range map[string]struct {
		setup func(t *testing.T, w *pushWorkspace)
		file  string
	}{
		"a service's own variable": {setup: helperRuns(ordersURL, sessionsURL), file: webFile("web", "a:1", copyOf("COPIED", "helper", "TOKEN"))},
		"a protected datastore's address": {
			setup: helperRuns(ordersURL, `{key: DB_HOST, fromDatabase: {name: orders, property: host}}`), file: webFile("web", "a:1", copyOf("COPIED", "helper", "DB_HOST")),
		},
		"the credential of a datastore that is not protected": {
			setup: helperRuns(ordersURL, `{key: PLAIN_URL, fromDatabase: {name: plain, property: connectionString}}`), file: webFile("web", "a:1", copyOf("COPIED", "helper", "PLAIN_URL")),
		},
		"the credential of a datastore the Blueprint manages": {
			setup: func(t *testing.T, w *pushWorkspace) {
				helperRuns(ordersURL)(t, w)
				managesInProduction(t, w)
			},
			file: productionDatastores + webFile("web", "a:1", copyOf("COPIED", "helper", "DATABASE_URL")),
		},
		"the credential of a datastore a service of the Blueprint reads": {
			setup: func(t *testing.T, w *pushWorkspace) {
				helperRuns(ordersURL)(t, w)
				w.mustSyncAsAdmin(t, webFile("reader", "a:1", ordersURL))
			},
			file: webFile("web", "a:1", copyOf("COPIED", "helper", "DATABASE_URL")),
		},
		"a variable of a service the Blueprint manages": {
			setup: func(t *testing.T, w *pushWorkspace) {
				helperRuns(ordersURL)(t, w)
				w.mustSyncAsAdmin(t, webFile("helper", "a:1", ordersURL))
			},
			file: webFile("web", "a:1", copyOf("COPIED", "helper", "DATABASE_URL")),
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newPushWorkspace(t)
			tc.setup(t, w)
			if err := w.manualSync("dev", tc.file); err != nil {
				t.Fatalf("a Developer's Manual sync = %v, want applied", err)
			}
			if _, copied := w.stored(t, "web")["COPIED"]; !copied {
				t.Error("web runs without the copy")
			}
		})
	}
}

// A Developer reads the refusal in the same words on every surface, for a
// Manual sync and for an approval: what they may not do, why, and who can.
func TestTheRefusalOfASecretAServiceRunsWithReadsTheSameOnEverySurface(t *testing.T) {
	for name, tc := range map[string]struct {
		setup      func(t *testing.T, w *pushWorkspace)
		file, want string
	}{
		"adopting a service": {
			setup: helperLinks("common"),
			file:  webFile("helper", "a:1"),
			want:  `only workspace Admins can put service "helper", which runs with the secrets of env group "common" linked to a service in the protected environment "shop / production", under this Blueprint: one must sync it once`,
		},
		"copying a variable": {
			setup: helperRuns(ordersURL),
			file:  webFile("web", "a:1", copyOf("COPIED", "helper", "DATABASE_URL")),
			want:  `only workspace Admins can let this Blueprint copy from service "helper" the secrets of database "orders" in the protected environment "shop / production": one must sync it once`,
		},
	} {
		for _, surface := range blueprintSurfaceNames {
			t.Run(name+" on "+surface, func(t *testing.T) {
				w := newPushWorkspace(t)
				tc.setup(t, w)
				w.svc.GitFetcher = fakeBlueprintFetcher{contents: tc.file}
				for verb, surfaces := range map[string]blueprintSurfaces{"sync": syncSurfaces, "approve": approveSurfaces} {
					if verb == "approve" {
						if _, err := w.svc.PlanBlueprint(asMember("dev"), pushTestBlueprint, "tea-a"); err != nil {
							t.Fatal(err)
						}
					}
					got := surfaces.call(t, w.svc, asMember("dev"), surface, pushTestBlueprint, nil)
					if !strings.Contains(strings.ReplaceAll(got, `\"`, `"`), tc.want) {
						t.Errorf("%s = %q, want %q", verb, got, tc.want)
					}
				}
			})
		}
	}
}

// What a Blueprint manages in a protected environment stays a push's to
// change, in every way the file can.
func TestAPushChangesWhatItsBlueprintManagesInAProtectedEnvironment(t *testing.T) {
	const file = `projects:
  - name: shop
    environments:
      - name: production
        databases:
          - {name: orders, plan: basic-256mb, ipAllowList: []}
        envVarGroups:
          - name: prod-secrets
            envVars:
              - {key: API_KEY, value: live}
        services:
          - name: legacy
            type: web
            runtime: image
            image: {url: "nginx:1"}
            plan: starter
            envVars:
              - {key: MODE, value: one}
          - {name: sessions, type: keyvalue, plan: starter, ipAllowList: []}
`
	w := newPushWorkspace(t)
	w.mustSyncAsAdmin(t, file)
	pushed := strings.NewReplacer(
		"nginx:1", "nginx:2",
		"value: one}\n", "value: two}\n              - {fromGroup: prod-secrets}\n              - "+ordersURL+"\n              - "+sessionsURL+
			"\n              - {key: MINTED, generateValue: true}\n            maintenanceMode: {enabled: true}\n            ipAllowList: [{source: 203.0.113.7/32}]\n",
		"value: live", "value: rotated",
		"ipAllowList: []", "ipAllowList: [{source: 203.0.113.7/32}]",
	).Replace(file)
	w.mustPush(t, pushed)

	legacy := w.app(t, "legacy")
	if legacy.Spec.Image != "nginx:2" || legacy.Spec.MaintenanceMode == nil || !legacy.Spec.MaintenanceMode.Enabled ||
		len(legacy.Spec.EffectiveIPAllowListEntries()) != 1 || len(legacy.Spec.EnvFromSecrets) == 0 {
		t.Errorf("legacy = %+v", legacy.Spec)
	}
	env := map[string]appv1alpha1.EnvVar{}
	for _, e := range legacy.Spec.Env {
		env[e.Name] = e
	}
	if env["MODE"].Value != "two" || env["DATABASE_URL"].ValueFrom == nil || env["CACHE_URL"].ValueFrom == nil || w.stored(t, "legacy")["MINTED"] == "" {
		t.Errorf("legacy's variables = %+v", env)
	}
	if rules := w.database(t, "orders").Spec.IPAllowList; len(rules) != 1 {
		t.Errorf("orders admits %v", rules)
	}
	if value, _, err := w.svc.EnvGroups.GroupEnvValue(asMember("admin"), "prod-secrets", "API_KEY"); err != nil || value != "rotated" {
		t.Errorf("the group holds %q (%v)", value, err)
	}
}

// A member's deploy under no Blueprint takes over nothing, and still writes and
// links a group a protected service links only as an Admin. A Developer
// deploys a service that links it already.
func TestADeployLeavesAGroupAProtectedServiceLinksToAdmins(t *testing.T) {
	deploy := func(w *pushWorkspace, subject, file string) error {
		_, err := w.svc.DeployStack(asMember(subject), DeployRequest{OwnerID: "tea-a", Manifest: file})
		return err
	}
	link := webFile("helper", "a:1", `{fromGroup: common}`)
	for name, file := range map[string]string{
		"a link":               "envVarGroups:\n  - {name: fresh, envVars: [{key: A, value: b}]}\n" + link,
		"a new service's link": webFile("helper", "a:1") + webEntry("  ", "web", "a:1", `{fromGroup: common}`),
		"a changed variable":   "envVarGroups:\n  - {name: common, envVars: [{key: LEVEL, value: other}]}\n" + webFile("helper", "a:1"),
		"a copied variable":    webFile("web", "a:1", `{key: COPIED, fromService: {type: web, name: legacy, envVarKey: LEVEL}}`),
	} {
		t.Run(name, func(t *testing.T) {
			w := newPushWorkspace(t)
			w.refused(t, "a Developer's deploy", func() error { return deploy(w, "dev", file) })
			if err := deploy(w, "admin", file); err != nil {
				t.Fatalf("an Admin's deploy = %v", err)
			}
		})
	}
	t.Run("a standing link", func(t *testing.T) {
		w := newPushWorkspace(t)
		if err := deploy(w, "admin", link); err != nil {
			t.Fatal(err)
		}
		if err := deploy(w, "dev", strings.ReplaceAll(link, "a:1", "a:2")); err != nil {
			t.Fatalf("a Developer's deploy = %v", err)
		}
		if err := deploy(w, "dev", webFile("helper", "a:3")); err != nil {
			t.Fatalf("a Developer's deploy of a file that leaves the link out = %v", err)
		}
		if app := w.app(t, "helper"); app.Spec.Image != "a:3" || len(app.Spec.EnvFromSecrets) != 1 {
			t.Errorf("helper runs %s with groups %v", app.Spec.Image, app.Spec.EnvFromSecrets)
		}
	})
}

// A service's existing connection stays its Blueprint's to deploy with after
// the Postgres's credential moved to another Secret, and serves its other
// services too.
func TestAPushKeepsAProtectedConnectionItsBlueprintUses(t *testing.T) {
	w := newPushWorkspace(t)
	w.mustSyncAsAdmin(t, webFile("web", "a:1", ordersURL))
	web := w.app(t, "web")
	web.Spec.Env[0].ValueFrom.SecretKeyRef.Name = appv1alpha1.DefaultConnectionSecretName(w.database(t, "orders").Name)
	if err := w.svc.Client.Update(context.Background(), web); err != nil {
		t.Fatal(err)
	}
	w.mustPush(t, webFile("web", "a:2", ordersURL)+webEntry("  ", "worker", "a:1", ordersURL))

	// The address is no credential, so it does not stand in for one.
	w = newPushWorkspace(t)
	w.mustSyncAsAdmin(t, webFile("web", "a:1", `{key: DB_HOST, fromDatabase: {name: orders, property: host}}`))
	w.pushRefused(t, webFile("web", "a:1", ordersURL))
}

// What a Blueprint uses is what its live services read: once the service is
// gone, or no longer copies the variable, a push starts over.
func TestAPushDoesNotResumeAProtectedConnectionItsBlueprintGaveUp(t *testing.T) {
	t.Run("the service was deleted", func(t *testing.T) {
		w := newPushWorkspace(t)
		w.mustSyncAsAdmin(t, webFile("web", "a:1", ordersURL))
		if err := w.svc.Client.Delete(context.Background(), w.app(t, "web")); err != nil {
			t.Fatal(err)
		}
		w.pushRefused(t, webFile("web", "a:1", ordersURL))
		w.mustSyncAsAdmin(t, webFile("web", "a:1", ordersURL))
		w.mustPush(t, webFile("web", "a:2", ordersURL))
	})
	t.Run("the copy was dropped", func(t *testing.T) {
		w := newPushWorkspace(t)
		w.mustSyncAsAdmin(t, webFile("web", "a:1", legacyToken))
		w.mustPush(t, webFile("web", "a:2"))
		w.pushRefused(t, webFile("web", "a:1", legacyToken))
	})
	t.Run("another variable of the same service", func(t *testing.T) {
		w := newPushWorkspace(t)
		w.mustSyncAsAdmin(t, webFile("web", "a:1", legacyToken))
		other := strings.ReplaceAll(legacyToken, "envVarKey: TOKEN", "envVarKey: OTHER")
		w.pushRefused(t, webFile("web", "a:1", other))
	})
	t.Run("the service left the file", func(t *testing.T) {
		w := newPushWorkspace(t)
		w.mustSyncAsAdmin(t, webFile("web", "a:1", legacyToken)+webEntry("  ", "worker", "a:1"))
		w.mustPush(t, webFile("worker", "a:2"))
		if copies := blueprintEnvCopies(w.app(t, "web")); len(copies) != 0 {
			t.Errorf("web, no longer managed, still records %v", copies)
		}
	})
}

// failingClaims is a Blueprint store whose claim reads fail: every read of the
// resource owners, or one read of the env group claims.
type failingClaims struct {
	*fakeBlueprintStore
	owners bool
	// failGroupRead is the env group claims read that fails, counted from 1;
	// 0 is none.
	failGroupRead, groupReads int
}

var errClaims = errors.New("claims unavailable")

func (f *failingClaims) BlueprintResourceOwners(ctx context.Context, tenantID string) (map[store.BlueprintResourceKey]string, error) {
	if f.owners {
		return nil, errClaims
	}
	return f.fakeBlueprintStore.BlueprintResourceOwners(ctx, tenantID)
}

func (f *failingClaims) BlueprintEnvGroupClaims(ctx context.Context, tenantID, blueprintID string) (map[string]string, error) {
	if f.groupReads++; f.groupReads == f.failGroupRead {
		return nil, errClaims
	}
	return f.fakeBlueprintStore.BlueprintEnvGroupClaims(ctx, tenantID, blueprintID)
}

// Claims that cannot be read fail the sync as the outage they are: neither
// "nobody manages it", which would send the user to an Admin, nor a pass.
func TestUnreadableClaimsFailAPush(t *testing.T) {
	// push pushes file on a workspace whose claims fail as told, and reports
	// whether they did.
	push := func(t *testing.T, file string, claims *failingClaims) bool {
		t.Helper()
		w := newPushWorkspace(t)
		helperLinks("common")(t, w)
		claims.fakeBlueprintStore = w.blueprints
		w.svc.Blueprints = claims
		before := w.state(t)
		err := w.pushError(file)
		if after := w.state(t); after != before {
			t.Fatalf("the failed push wrote:\n--- before\n%s\n--- after\n%s", before, after)
		}
		failed := claims.owners || claims.groupReads >= claims.failGroupRead
		if failed && !errors.Is(err, errClaims) {
			t.Fatalf("push = %v, want the failed read", err)
		}
		return failed
	}
	t.Run("resource claims", func(t *testing.T) {
		push(t, productionFile("legacy", "a:1"), &failingClaims{owners: true})
	})
	t.Run("a reference", func(t *testing.T) {
		push(t, webFile("web", "a:1", ordersURL), &failingClaims{owners: true})
	})
	// The plan and the reach rule each read the group claims: whichever read
	// fails, the push does.
	for name, file := range map[string]string{
		"env group claims":                  productionFile("web", "a:1", `{fromGroup: prod-secrets}`),
		"env group claims, for an adoption": webFile("helper", "a:1"),
	} {
		t.Run(name, func(t *testing.T) {
			read := 1
			for push(t, file, &failingClaims{failGroupRead: read}) {
				read++
			}
			if read == 1 {
				t.Fatal("the push read no env group claims")
			}
		})
	}
}

// A push acts in its own workspace, and an environment's protection is an
// Admin's to change.
func TestAPushStaysInItsWorkspaceAndLeavesProtectionAlone(t *testing.T) {
	w := newPushWorkspace(t)
	if _, err := w.svc.DeployStack(asMember("other"), DeployRequest{OwnerID: "tea-b", Manifest: "envVarGroups:\n  - {name: theirs, envVars: [{key: A, value: b}]}\n" + webFile("theirs", "a:1")}); err != nil {
		t.Fatal(err)
	}
	unprotect := "projects:\n  - name: shop\n    environments:\n      - name: production\n        permissions: {protection: disabled}\n        services:\n" + webEntry("          ", "web", "a:1")
	for name, tc := range map[string]struct {
		file string
		want error
	}{
		"another workspace's group":           {webFile("web", "a:1", `{fromGroup: theirs}`), core.ErrBadRequest},
		"another workspace's service":         {webFile("web", "a:1", `{key: X, fromService: {type: web, name: theirs, envVarKey: A}}`), core.ErrBadRequest},
		"turning an environment's protection": {unprotect, core.ErrForbidden},
	} {
		t.Run(name, func(t *testing.T) {
			before := w.state(t)
			if err := w.pushError(tc.file); !errors.Is(err, tc.want) {
				t.Fatalf("push = %v, want %v", err, tc.want)
			}
			if after := w.state(t); after != before {
				t.Fatalf("the refused push wrote:\n--- before\n%s\n--- after\n%s", before, after)
			}
		})
	}
}

// A Blueprint is made to manage a protected resource by an Admin, whichever
// way it comes to: a Developer's create leaves no Blueprint behind, and
// neither does a takeover from another Blueprint move the resource.
func TestOnlyAnAdminPutsAProtectedResourceUnderABlueprint(t *testing.T) {
	unchanged := "databases:\n  - {name: orders, plan: basic-256mb, ipAllowList: []}\n"
	t.Run("a create", func(t *testing.T) {
		w := newPushWorkspace(t)
		w.refusedUnrecorded(t, "a Developer's create", func() error { return w.create("dev", unchanged) })
		if err := w.create("admin", unchanged); err != nil {
			t.Fatalf("an Admin's create = %v", err)
		}
	})
	t.Run("an approved plan", func(t *testing.T) {
		w := newPushWorkspace(t)
		w.svc.GitFetcher = fakeBlueprintFetcher{contents: unchanged}
		planned, err := w.svc.PlanBlueprint(asMember("dev"), pushTestBlueprint, "tea-a")
		if err != nil {
			t.Fatal(err)
		}
		approve := func(subject string) error {
			_, err := w.svc.ApproveBlueprint(asMember(subject), pushTestBlueprint, "tea-a", "", nil)
			return err
		}
		w.refused(t, fmt.Sprintf("a Developer's approval of %+v", planned.PlanningOutcome), func() error { return approve("dev") })
		if planned, err = w.svc.PlanBlueprint(asMember("admin"), pushTestBlueprint, "tea-a"); err != nil {
			t.Fatal(err)
		}
		if err := approve("admin"); err != nil {
			t.Fatalf("an Admin's approval of %+v = %v", planned.PlanningOutcome, err)
		}
		w.mustPush(t, unchanged+webFile("web", "a:1", ordersURL))
	})
	t.Run("a deploy that registers a Blueprint", func(t *testing.T) {
		w := newPushWorkspace(t)
		deploy := func(subject, repo string) error {
			_, err := w.svc.DeployStack(asMember(subject), DeployRequest{OwnerID: "tea-a", Repo: repo, Branch: "main", Manifest: unchanged})
			return err
		}
		w.refused(t, "a Developer's deploy", func() error { return deploy("dev", "https://github.com/a/other") })
		if err := deploy("dev", ""); err != nil {
			t.Fatalf("a Developer's deploy under no Blueprint = %v", err)
		}
	})
	t.Run("a takeover", func(t *testing.T) {
		w := newPushWorkspace(t)
		w.mustSyncAsAdmin(t, unchanged)
		w.blueprints.blueprints["blp-other"] = store.Blueprint{ID: "blp-other", TenantID: "tea-a", Repo: "https://github.com/a/other", Branch: "main",
			Path: CanonicalBlueprintFilename, Status: "active", Name: "other", AutoSync: true}
		takeOver := func(subject string) error {
			w.svc.GitFetcher = fakeBlueprintFetcher{contents: unchanged}
			_, err := w.svc.SyncBlueprint(asMember(subject), "blp-other", "tea-a", "", BlueprintTakeoverConfirmation(pushTestBlueprint), nil)
			return err
		}
		w.refused(t, "a Developer's takeover", func() error { return takeOver("dev") })
		if err := takeOver("admin"); err != nil {
			t.Fatalf("an Admin's takeover = %v", err)
		}
	})
}

// Whether a member may place a file's resources is asked before their apply
// records anything: a refused create leaves no Blueprint behind, a refused
// Manual sync or repeat of a failed create leaves the one there is as it was,
// and a refused approval leaves the Blueprint waiting for one.
func TestARefusedPlacementLeavesTheBlueprintsAsTheyWere(t *testing.T) {
	inProduction := func(kind, entry string) string {
		return "projects:\n  - name: shop\n    environments:\n      - name: production\n        " + kind + ":\n          - " + entry + "\n"
	}
	for name, file := range map[string]string{
		"a service":                     productionFile("web", "a:1"),
		"a Postgres":                    inProduction("databases", "{name: ledger, plan: basic-256mb, ipAllowList: []}"),
		"a Key Value":                   inProduction("services", "{name: queue, type: keyvalue, plan: starter, ipAllowList: []}"),
		"an env group":                  inProduction("envVarGroups", "{name: tokens, envVars: [{key: A, value: b}]}"),
		"an existing service":           productionFile("helper", "nginx:1"),
		"a new environment it protects": strings.Replace(productionFile("web", "a:1"), "name: production\n", "name: vault\n        permissions: {protection: enabled}\n", 1),
		"one of several resources":      webFile("web", "a:1") + inProduction("services", "{name: queue, type: keyvalue, plan: starter, ipAllowList: []}"),
	} {
		t.Run(name, func(t *testing.T) {
			w := newPushWorkspace(t)
			w.developerWaitsForAnAdmin(t, file)
			if err := w.create("admin", file); err != nil {
				t.Fatalf("an Admin's create = %v, want applied", err)
			}
			if n := len(w.blueprints.blueprints); n != 2 {
				t.Fatalf("the Admin's create left %d Blueprints, want 2", n)
			}
		})
	}
	t.Run("the repeat of a failed create", func(t *testing.T) {
		w := newPushWorkspace(t)
		w.blueprints.blueprints["blp-failed"] = store.Blueprint{ID: "blp-failed", TenantID: "tea-a", Repo: otherRepo, Branch: "main",
			Path: CanonicalBlueprintFilename, Status: store.BlueprintStatusError, Name: "other", AutoSync: true, Manifest: storedFile}
		file := productionFile("web", "a:1")
		w.refusedUnrecorded(t, "a Developer's repeat", func() error { return w.create("dev", file) })
		if err := w.create("admin", file); err != nil {
			t.Fatalf("an Admin's repeat = %v, want applied", err)
		}
		if b := w.blueprints.blueprints["blp-failed"]; b.Status != store.BlueprintStatusInSync || b.Manifest != file || len(w.blueprints.blueprints) != 2 {
			t.Fatalf("the Admin's repeat left %+v of %d Blueprints, want that one in sync", b, len(w.blueprints.blueprints))
		}
	})
	t.Run("an approval", func(t *testing.T) {
		w := newPushWorkspace(t)
		w.svc.GitFetcher = fakeBlueprintFetcher{contents: productionFile("web", "a:1")}
		planned, err := w.svc.CreatePlannedBlueprint(asMember("admin"), RenderCreateBlueprintRequest{Name: "other", OwnerID: "tea-a", Source: RenderBlueprintSource{Repo: otherRepo}})
		if err != nil || planned.PlanningOutcome != PlanningPlanned {
			t.Fatalf("an Admin's plan = %+v, %v; want planned", planned, err)
		}
		approve := func(subject string) error {
			_, err := w.svc.ApproveBlueprint(asMember(subject), planned.Blueprint.ID, "tea-a", "", nil)
			return err
		}
		w.refusedUnrecorded(t, "a Developer's approval", func() error { return approve("dev") })
		if _, err := w.svc.PlanBlueprint(asMember("admin"), planned.Blueprint.ID, "tea-a"); err != nil {
			t.Fatal(err)
		}
		if err := approve("admin"); err != nil {
			t.Fatalf("an Admin's approval = %v, want applied", err)
		}
	})
}

func (w *pushWorkspace) update(subject string, req UpdateBlueprintRequest) error {
	_, err := w.svc.UpdateBlueprint(asMember(subject), pushTestBlueprint, "tea-a", req)
	return err
}

// tracks reports whether a push to branch applies to the Blueprint: the
// webhook's selection of the Blueprints it syncs.
func (w *pushWorkspace) tracks(t *testing.T, branch string) bool {
	t.Helper()
	listed, err := w.blueprints.ListAutoSyncBlueprints(context.Background(), branch, "tea-a")
	if err != nil {
		t.Fatal(err)
	}
	return slices.ContainsFunc(listed, func(b store.Blueprint) bool { return b.ID == pushTestBlueprint })
}

// sourceRefused asserts that subject's update is refused for want of an Admin,
// naming what the Blueprint manages, and changes neither the Blueprint nor
// anything it manages.
func (w *pushWorkspace) sourceRefused(t *testing.T, subject string, req UpdateBlueprintRequest, manages string) {
	t.Helper()
	before := w.blueprints.blueprints[pushTestBlueprint]
	var err error
	w.refused(t, fmt.Sprintf("%s's update %+v", subject, req), func() error { err = w.update(subject, req); return err })
	if !strings.Contains(err.Error(), "while it manages "+manages) {
		t.Errorf("the refusal %q does not name %s", err, manages)
	}
	if after := w.blueprints.blueprints[pushTestBlueprint]; after.Branch != before.Branch || after.Path != before.Path || after.AutoSync != before.AutoSync {
		t.Errorf("the refused update left branch %q path %q autoSync %v, want %q %q %v", after.Branch, after.Path, after.AutoSync, before.Branch, before.Path, before.AutoSync)
	}
}

// Which pushes apply to a Blueprint that manages a resource in a protected
// environment, from which branch and file and whether at all, is an Admin's
// to change: a push changes what the Blueprint manages there whoever pushed.
// Its name and turning Auto Sync off stay anyone's who may edit it.
func TestOnlyAnAdminChangesWhichPushesApplyToAProtectedBlueprint(t *testing.T) {
	const production = `in the protected environment "shop / production"`
	for name, tc := range map[string]struct{ file, manages string }{
		"a service":  {productionFile("web", "a:1"), `service "web" ` + production},
		"a Postgres": {productionDatastores, `database "orders" ` + production},
		"a Key Value": {"projects:\n  - name: shop\n    environments:\n      - name: production\n        services:\n" +
			"          - {name: sessions, type: keyvalue, plan: starter, ipAllowList: []}\n", `key value "sessions" ` + production},
		"an env group":                           {"envVarGroups:\n  - {name: prod-secrets, envVars: [{key: API_KEY, value: live}]}\n", `env group "prod-secrets" ` + production},
		"an env group a protected service links": {commonGroup, `env group "common" linked to a service ` + production},
	} {
		t.Run(name, func(t *testing.T) {
			w := newPushWorkspace(t)
			w.mustSyncAsAdmin(t, tc.file)
			w.sourceRefused(t, "dev", UpdateBlueprintRequest{Branch: new("feature")}, tc.manages)
			if w.tracks(t, "feature") {
				t.Fatal("a push to the branch the refused update named applies")
			}
			w.sourceRefused(t, "dev", UpdateBlueprintRequest{Path: new("infra/render.yaml")}, tc.manages)

			if err := w.update("dev", UpdateBlueprintRequest{Name: new("renamed"), AutoSync: new(false)}); err != nil {
				t.Fatalf("a Developer's rename and Auto Sync off = %v", err)
			}
			if w.tracks(t, "main") {
				t.Fatal("Auto Sync is still on")
			}
			w.sourceRefused(t, "dev", UpdateBlueprintRequest{AutoSync: new(true)}, tc.manages)
			if w.tracks(t, "main") {
				t.Fatal("the refused update turned Auto Sync on")
			}

			if err := w.update("admin", UpdateBlueprintRequest{Branch: new("feature"), AutoSync: new(true)}); err != nil {
				t.Fatalf("an Admin's branch change and Auto Sync on = %v", err)
			}
			if !w.tracks(t, "feature") {
				t.Fatal("a push to the branch an Admin chose does not apply")
			}
			w.svc.GitFetcher = fakeBlueprintFetcher{contents: tc.file, path: "infra/render.yaml"}
			if err := w.update("admin", UpdateBlueprintRequest{Path: new("infra/render.yaml")}); err != nil {
				t.Fatalf("an Admin's path change = %v", err)
			}
		})
	}
}

// A Blueprint that manages nothing in a protected environment, or only an
// address of one, keeps its branch, path and Auto Sync anyone's who may edit
// it, as on Render.
func TestABlueprintWithNothingProtectedKeepsItsSourceOpen(t *testing.T) {
	for name, file := range map[string]string{
		"nothing":                         "",
		"a service elsewhere":             webFile("web", "a:1"),
		"a protected datastore's address": webFile("web", "a:1", `{key: DB_HOST, fromDatabase: {name: orders, property: host}}`),
	} {
		t.Run(name, func(t *testing.T) {
			w := newPushWorkspace(t)
			if file == "" {
				file = webFile("web", "a:1")
				w.svc.GitFetcher = fakeBlueprintFetcher{contents: file}
			} else {
				w.mustSyncAsAdmin(t, file)
			}
			if err := w.update("dev", UpdateBlueprintRequest{AutoSync: new(false)}); err != nil {
				t.Fatal(err)
			}
			if err := w.update("dev", UpdateBlueprintRequest{Branch: new("feature"), AutoSync: new(true)}); err != nil {
				t.Fatalf("a Developer's branch change and Auto Sync on = %v", err)
			}
			w.svc.GitFetcher = fakeBlueprintFetcher{contents: file, path: "infra/render.yaml"}
			if err := w.update("dev", UpdateBlueprintRequest{Path: new("infra/render.yaml")}); err != nil {
				t.Fatalf("a Developer's path change = %v", err)
			}
			if !w.tracks(t, "feature") {
				t.Fatal("a push to the branch the Developer chose does not apply")
			}
		})
	}
}

// An Admin repoints a protected Blueprint with the credential that may change
// a protected environment's settings: an app the Admin connected with OAuth
// reads the credential class's own refusal, which says what to use instead.
func TestAnAdminRepointsAProtectedBlueprintOnlyWithAPlatformCredential(t *testing.T) {
	w := newPushWorkspace(t)
	w.mustSyncAsAdmin(t, productionFile("web", "a:1"))
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "admin", Method: core.MethodOAuth2, Human: true, ClientID: cliClient,
		CanonicalScopes: strings.Join([]string{core.ScopeRead, core.ScopeWrite, core.ScopeSensitive}, " ")})
	update := func() error {
		_, err := w.svc.UpdateBlueprint(ctx, pushTestBlueprint, "tea-a", UpdateBlueprintRequest{Branch: new("feature")})
		return err
	}
	asConnectedApp(w.svc)
	var coded *core.CodedError
	if err := update(); !errors.Is(err, core.ErrForbidden) || !strings.Contains(err.Error(), connectedAppRefusal) || errors.As(err, &coded) && coded.Code == core.ProtectedPlacementCode {
		t.Fatalf("a connected app's update = %v, want the credential class's refusal", err)
	}
	asTheCLI(w.svc)
	if err := update(); err != nil {
		t.Fatalf("the bex CLI's update = %v", err)
	}
}

// The refusal reads the same on REST, GraphQL and MCP, with its code.
func TestTheRefusalToRepointAProtectedBlueprintReadsTheSameOnEverySurface(t *testing.T) {
	const want = `only workspace Admins can change this Blueprint's branch or path, or turn on its Auto Sync, while it manages service "web" in the protected environment "shop / production"`
	w := newPushWorkspace(t)
	w.mustSyncAsAdmin(t, productionFile("web", "a:1"))
	ctx := asMember("dev")
	rest := func() string {
		mux := http.NewServeMux()
		w.svc.RegisterREST(mux)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPatch, "/v1/blueprints/"+pushTestBlueprint, strings.NewReader(`{"branch":"feature"}`)).WithContext(ctx))
		return fmt.Sprintf("%d %s", rec.Code, rec.Body)
	}
	graphQL := func() string {
		out := graphql.Do(graphql.Params{Schema: blueprintSchema(t, w.svc), Context: ctx, VariableValues: map[string]any{"id": pushTestBlueprint},
			RequestString: `mutation($id:String!) { updateBlueprint(id:$id, branch:"feature") { branch } }`})
		if len(out.Errors) == 0 {
			return "applied"
		}
		code, _ := out.Errors[0].Extensions["code"].(string)
		return code + " " + out.Errors[0].Message
	}
	mcpTool := func() string {
		res, err := blueprintMCPSession(t, w.svc, ctx).CallTool(ctx, &mcp.CallToolParams{Name: "update_blueprint",
			Arguments: map[string]any{"blueprintId": pushTestBlueprint, "branch": "feature"}})
		if err != nil {
			t.Fatal(err)
		}
		return res.Content[0].(*mcp.TextContent).Text
	}
	for surface, call := range map[string]func() string{"REST": rest, "GraphQL": graphQL, "MCP": mcpTool} {
		got := strings.ReplaceAll(call(), `\"`, `"`)
		if !strings.Contains(got, want) || !strings.Contains(got, core.ProtectedPlacementCode) {
			t.Errorf("%s = %q, want %s: %q", surface, got, core.ProtectedPlacementCode, want)
		}
	}
	if b := w.blueprints.blueprints[pushTestBlueprint]; b.Branch != "main" {
		t.Errorf("the refused updates left branch %q", b.Branch)
	}
}
