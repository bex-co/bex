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
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/envgroups"
	"github.com/bex-co/bex/lego/backend/internal/envgroups/envgroupstest"
	"github.com/bex-co/bex/lego/backend/internal/secrets"
)

// planRecordingBlueprints is the fake Blueprint store keeping the plan each
// admitted sync records, as the real store's plan_actions does (w3/m678).
type planRecordingBlueprints struct {
	*fakeBlueprintStore
	recorded [][]BlueprintPlanAction
}

func (p *planRecordingBlueprints) RecordBlueprintSyncPlan(_ context.Context, _ string, raw json.RawMessage) error {
	var actions []BlueprintPlanAction
	if err := json.Unmarshal(raw, &actions); err != nil {
		return err
	}
	p.recorded = append(p.recorded, actions)
	return nil
}

// w8/m64: the envVarKey copy index assumed a first create. An existing
// source keeps its current group links and appends newly declared ones, and
// keeps an edited seed, so its effective value can differ from the declared
// guess. Through the real env-group and secrets services, a copy now equals
// the source's effective value. One the file does not give is read at apply
// from what the source runs with: a value two groups set (w4/m742), a seed,
// a retained group's value and an own override (w4/774).
func TestBlueprintCopiesFollowTheSourcesEffectiveConfiguration(t *testing.T) {
	const image = `"runtime":"image","image":{"url":"nginx:1"}`
	groups := `"envVarGroups":[{"name":"a","envVars":[{"key":"VALUE","value":"group a"}]},{"name":"b","envVars":[{"key":"VALUE","value":"group b"}]}]`
	doc := func(sourceEnv string) string {
		return `{` + groups + `,"services":[
  {"name":"consumer","type":"web",` + image + `,"envVars":[{"key":"COPY","fromService":{"type":"web","name":"source","envVarKey":"VALUE"}}]},
  {"name":"source","type":"web",` + image + `,"envVars":[` + sourceEnv + `]}]}`
	}
	link := func(names ...string) string {
		var out []string
		for _, n := range names {
			out = append(out, `{"fromGroup":"`+n+`"}`)
		}
		return strings.Join(out, ",")
	}
	newServices := func() (*Service, *envgroups.Service) {
		base := &core.Base{Client: fakeClient(), Namespace: "default", Clock: func() time.Time { return time.Unix(1_000_000, 0).UTC() },
			Workspace: coretest.Workspaces{core.DefaultTenant}}
		kv := newMemKV()
		eg := &envgroups.Service{Base: base, Store: kv, Groups: envgroupstest.New()}
		sec := &secrets.Service{Base: base, Store: kv}
		return &Service{Base: base, EnvGroups: eg, EnvSeeder: sec, EnvNames: sec, EnvCopier: secrets.NewEnvCopier(sec)}, eg
	}
	// copyOf is the consumer's COPY: a literal on its spec, or the value the
	// apply copied into its store from what the source runs with (w4/m742).
	copyOf := func(t *testing.T, svc *Service) string {
		t.Helper()
		for _, e := range getApp(t, svc.Client, core.CRName(core.DefaultTenant, "consumer")).Spec.Env {
			if e.Name == "COPY" {
				return e.Value
			}
		}
		ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "owner", Method: "session"})
		stored, err := svc.EnvSeeder.(*secrets.Service).GetEnvVar(ctx, "consumer", "COPY")
		if err != nil {
			t.Fatalf("consumer has no COPY: %v", err)
		}
		return stored.Value
	}
	for _, tc := range []struct {
		name          string
		first, second string // the second apply runs against the first's state
		want          string
	}{
		{"fresh duplicate links", doc(link("a", "b", "a")), "", "group b"},
		{"reapply in reverse order keeps current links", doc(link("a", "b")), doc(link("b", "a")), "group b"},
		// Two groups setting VALUE: the most recently created wins, whatever
		// the link order (ADR013 § Precedence, w4/m355), so b, created after
		// a, wins even once a is linked after it.
		{"new link joins the current one", doc(link("b")), doc(link("a", "b")), "group b"},
		{"omitted link stays linked", doc(link("a", "b")), doc(link("a")), "group b"},
		{"unchanged links", doc(link("a", "b")), doc(link("a", "b")), "group b"},
		{"own literal overrides groups", doc(link("a", "b") + `,{"key":"VALUE","value":"own"}`), doc(link("b", "a") + `,{"key":"VALUE","value":"own"}`), "own"},
		{"own empty overrides groups", doc(link("a") + `,{"key":"VALUE","value":""}`), doc(link("a") + `,{"key":"VALUE","value":""}`), ""},
		{"first-create seed copies", doc(`{"key":"VALUE","value":"seed","sync":false}`), "", "seed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newServices()
			ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "owner", Method: "session"})
			if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: tc.first}); err != nil {
				t.Fatalf("first apply: %v", err)
			}
			if tc.second != "" {
				if v, err := svc.ValidateBlueprint(ctx, "", tc.second, ""); err != nil || !v.Valid {
					t.Fatalf("validation against current state = %+v, %v; want valid", v, err)
				}
				if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: tc.second}); err != nil {
					t.Fatalf("second apply: %v", err)
				}
			}
			if got := copyOf(t, svc); got != tc.want {
				t.Fatalf("COPY = %q, want the source's effective %q", got, tc.want)
			}
		})
	}

	// w4/774: an existing source's value the file does not give is read at
	// apply from what the source runs with, as Render's references "update to
	// match the current value of the referenced property on each Blueprint
	// sync": validation is valid, the plan names the copy, and the sync
	// writes the live value into the consumer's store, never its spec.
	//
	// w4/778: the plan a Blueprint's create and its sync record, and the one
	// an approval reviews, name the copy as validate's plan does.
	liveCopied := func(t *testing.T, svc *Service, ctx context.Context, manifest, want string) {
		t.Helper()
		const copies = "copies at apply: COPY from source's VALUE"
		v, err := svc.ValidateBlueprint(ctx, "", manifest, "")
		if err != nil || !v.Valid || v.Plan == nil {
			t.Fatalf("validation = %+v, %v; want valid", v, err)
		}
		if action := planAction(t, v.Plan.Actions, "consumer"); action.Message != copies {
			t.Fatalf("plan = %+v, want the consumer's action to name the copy", action)
		}
		applied := func(step string) {
			t.Helper()
			if hasEnv(getApp(t, svc.Client, core.CRName(core.DefaultTenant, "consumer")).Spec.Env, "COPY") {
				t.Fatalf("%s: COPY is on the consumer's spec.Env: a live copy rides its store", step)
			}
			if got := copyOf(t, svc); got != want {
				t.Fatalf("%s: COPY = %q, want the value the source runs with, %q", step, got, want)
			}
		}
		blueprints := &planRecordingBlueprints{fakeBlueprintStore: newFakeBlueprintStore()}
		svc.Blueprints, svc.GitFetcher = blueprints, fakeBlueprintFetcher{contents: manifest}
		recorded := func(step string) {
			t.Helper()
			if len(blueprints.recorded) == 0 {
				t.Fatalf("%s recorded no plan", step)
			}
			if action := planAction(t, blueprints.recorded[len(blueprints.recorded)-1], "consumer"); action.Message != copies {
				t.Fatalf("%s recorded %+v, want the consumer's action to name the copy as validate's plan does", step, action)
			}
		}
		// A Blueprint created over the existing services adopts them.
		created, err := svc.CreateBlueprint(ctx, "", CreateBlueprintRequest{Repo: "https://github.com/bex-co/copies", Branch: "main"})
		if err != nil {
			t.Fatalf("create the Blueprint: %v", err)
		}
		recorded("the create")
		applied("the create")
		planned, err := svc.PlanBlueprint(ctx, created.ID, "")
		if err != nil || planned.Sync == nil {
			t.Fatalf("plan = %+v, %v; want a planned sync", planned, err)
		}
		if action := planAction(t, planned.Sync.Actions, "consumer"); action.Message != copies {
			t.Fatalf("the plan an approval reviews = %+v, want the consumer's action to name the copy", action)
		}
		if _, err := svc.SyncBlueprint(ctx, created.ID, "", "", "", nil); err != nil {
			t.Fatalf("sync: %v", err)
		}
		recorded("the sync")
		applied("the sync")
	}
	setOwn := func(t *testing.T, svc *Service, ctx context.Context, key, value string) {
		t.Helper()
		if _, err := svc.EnvSeeder.(*secrets.Service).SetEnvVar(ctx, "source", key, secrets.EnvVarWrite{Value: value, ValueSet: true}); err != nil {
			t.Fatalf("set the source's %s: %v", key, err)
		}
	}
	onlyA := strings.Replace(doc(link("a")), `,{"name":"b","envVars":[{"key":"VALUE","value":"group b"}]}`, "", 1)
	seeded := doc(`{"key":"VALUE","value":"seed","sync":false}`)

	// A link the file no longer declares stays, and its group keeps
	// projecting values: b, created after a, wins with its value now.
	t.Run("retained link to an undeclared group", func(t *testing.T) {
		svc, eg := newServices()
		ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "owner", Method: "session"})
		if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: doc(link("a", "b"))}); err != nil {
			t.Fatalf("first apply: %v", err)
		}
		ids, err := eg.GroupIDsByName(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := eg.SetEnvGroupVar(ctx, ids["b"], "VALUE", "edited b"); err != nil {
			t.Fatalf("edit group b: %v", err)
		}
		liveCopied(t, svc, ctx, onlyA, "edited b")
	})

	// An existing source's seed was seeded once and may since have been
	// edited: the copy is the edited value, whatever the file now seeds.
	t.Run("edited seed", func(t *testing.T) {
		svc, _ := newServices()
		ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "owner", Method: "session"})
		if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: seeded}); err != nil {
			t.Fatalf("first apply: %v", err)
		}
		setOwn(t, svc, ctx, "VALUE", "edited")
		liveCopied(t, svc, ctx, strings.Replace(seeded, `"value":"seed"`, `"value":"changed"`, 1), "edited")
	})
	t.Run("unchanged seed", func(t *testing.T) {
		svc, _ := newServices()
		ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "owner", Method: "session"})
		if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: seeded}); err != nil {
			t.Fatalf("first apply: %v", err)
		}
		liveCopied(t, svc, ctx, seeded, "seed")
	})

	// A seed the file adds to an existing source is written by this apply
	// (seed-once) and wins over its group.
	addsSeed := doc(link("a") + `,{"key":"VALUE","value":"seed","sync":false}`)
	t.Run("seed added to an existing source", func(t *testing.T) {
		svc, _ := newServices()
		ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "owner", Method: "session"})
		if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: doc(link("a"))}); err != nil {
			t.Fatalf("first apply: %v", err)
		}
		liveCopied(t, svc, ctx, addsSeed, "seed")
	})
	// A consumer the apply creates reads its copy before the source's seed is
	// written, so the seed the file gives is the value, not group a's or none.
	for name, sourceEnv := range map[string]string{"over group a": link("a"), "alone": ""} {
		t.Run("seed added to an existing source, consumer created, "+name, func(t *testing.T) {
			svc, _ := newServices()
			svc.CreateSecrets = secrets.NewCreateSecretsSeeder(svc.EnvSeeder.(*secrets.Service))
			ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "owner", Method: "session"})
			sourceOnly := `{` + groups + `,"services":[{"name":"source","type":"web",` + image + `,"envVars":[` + sourceEnv + `]}]}`
			if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: sourceOnly}); err != nil {
				t.Fatalf("first apply: %v", err)
			}
			withSeed := doc(strings.TrimPrefix(sourceEnv+`,{"key":"VALUE","value":"seed","sync":false}`, ","))
			if v, err := svc.ValidateBlueprint(ctx, "", withSeed, ""); err != nil || !v.Valid {
				t.Fatalf("validation = %+v, %v; want valid", v, err)
			}
			if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: withSeed}); err != nil {
				t.Fatalf("second apply: %v", err)
			}
			if got := copyOf(t, svc); got != "seed" {
				t.Fatalf("COPY = %q, want the seed the apply wrote", got)
			}
		})
	}

	// t007: the source's own store projects after its groups, so a same-key
	// variable there, even empty, wins, and the copy takes it. An unrelated
	// own key keeps the copy the file gives. (A write to a manifest literal
	// moves it into the store, so no literal shadows a stored value.)
	for _, tc := range []struct {
		name, ownKey, ownValue, want string
		live                         bool
	}{
		{"edited own override", "VALUE", "edited", "edited", true},
		{"empty own override", "VALUE", "", "", true},
		{"unrelated own key", "OTHER", "x", "group a", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newServices()
			ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "owner", Method: "session"})
			manifest := doc(link("a"))
			if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: manifest}); err != nil {
				t.Fatalf("first apply: %v", err)
			}
			setOwn(t, svc, ctx, tc.ownKey, tc.ownValue)
			if tc.live {
				liveCopied(t, svc, ctx, manifest, tc.want)
				return
			}
			if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: manifest}); err != nil {
				t.Fatalf("reapply: %v", err)
			}
			if got := copyOf(t, svc); got != tc.want {
				t.Fatalf("COPY = %q, want %q", got, tc.want)
			}
		})
	}

	// Each such copy reveals the source's value, so a caller who may not read
	// it is refused before any write, as every live copy is (w4/m742).
	for _, tc := range []struct {
		name, first, second string
		edit                func(t *testing.T, svc *Service, eg *envgroups.Service, ctx context.Context)
	}{
		{"retained group", doc(link("a", "b")), onlyA, nil},
		{"seed", seeded, seeded, nil},
		{"own override", doc(link("a")), doc(link("a")), func(t *testing.T, svc *Service, _ *envgroups.Service, ctx context.Context) {
			setOwn(t, svc, ctx, "VALUE", "edited")
		}},
	} {
		t.Run(tc.name+" without the env read grant", func(t *testing.T) {
			svc, eg := newServices()
			ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "owner", Method: "session"})
			if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: tc.first}); err != nil {
				t.Fatalf("first apply: %v", err)
			}
			if tc.edit != nil {
				tc.edit(t, svc, eg, ctx)
			}
			svc.KeyGrants = keyGrantsFunc(func(context.Context, string) (core.KeyGrant, error) {
				return core.KeyGrantFromEntries([]string{"services:read_write", "blueprints:read_write", "services_env:write", "env_groups:read_write", "env_group_values:read_write"}), nil
			})
			before := getApp(t, svc.Client, core.CRName(core.DefaultTenant, "consumer")).ResourceVersion
			key := core.WithIdentity(context.Background(), core.Identity{Subject: "key-1", ClientID: "key-1", Method: core.MethodOAuth2})
			_, err := svc.DeployStack(key, DeployRequest{Manifest: tc.second})
			var coded *core.CodedError
			if !errors.As(err, &coded) || coded.Code != core.KeyPermissionDeniedCode || !strings.Contains(err.Error(), "View environment variables") {
				t.Fatalf("reapply = %v, want api_key_permission_denied for %s", err, core.KeyServicesEnv)
			}
			if after := getApp(t, svc.Client, core.CRName(core.DefaultTenant, "consumer")).ResourceVersion; after != before {
				t.Fatalf("a refused reapply wrote the consumer (%s -> %s)", before, after)
			}
		})
	}

	// w36/m921: whether the source's own store sets the copied key is a
	// variable name, Render's "View environment variables and secret files".
	// A caller refused the names learns nothing from validation: it answers
	// the same whether the store sets the key or not, the copy is left to the
	// apply to read live, and the apply refuses a key without the read before
	// any write, whichever the store holds.
	t.Run("own store unread without the env read grant", func(t *testing.T) {
		svc, _ := newServices()
		owner := core.WithIdentity(context.Background(), core.Identity{Subject: "owner", Method: "session"})
		manifest := doc(link("a"))
		if _, err := svc.DeployStack(owner, DeployRequest{Manifest: manifest}); err != nil {
			t.Fatalf("first apply: %v", err)
		}
		svc.KeyGrants = keyGrantsFunc(func(context.Context, string) (core.KeyGrant, error) {
			return core.KeyGrantFromEntries([]string{"services:read_write", "blueprints:read_write", "services_env:write", "env_groups:read_write", "env_group_values:read_write"}), nil
		})
		key := core.WithIdentity(context.Background(), core.Identity{Subject: "key-1", ClientID: "key-1", Method: core.MethodOAuth2})
		validated := func(step string) string {
			t.Helper()
			v, err := svc.ValidateBlueprint(key, "", manifest, "")
			if err != nil || !v.Valid {
				t.Fatalf("%s: validation = %+v, %v; want valid", step, v, err)
			}
			out, err := json.Marshal(v)
			if err != nil {
				t.Fatal(err)
			}
			return string(out)
		}
		refusedApply := func(step string) {
			t.Helper()
			before := getApp(t, svc.Client, core.CRName(core.DefaultTenant, "consumer")).ResourceVersion
			_, err := svc.DeployStack(key, DeployRequest{Manifest: manifest})
			var coded *core.CodedError
			if !errors.As(err, &coded) || coded.Code != core.KeyPermissionDeniedCode || !strings.Contains(err.Error(), "View environment variables") {
				t.Fatalf("%s: reapply = %v, want api_key_permission_denied for %s", step, err, core.KeyServicesEnv)
			}
			if after := getApp(t, svc.Client, core.CRName(core.DefaultTenant, "consumer")).ResourceVersion; after != before {
				t.Fatalf("%s: a refused reapply wrote the consumer (%s -> %s)", step, before, after)
			}
		}
		setOwn(t, svc, owner, "OTHER", "x")
		unset := validated("the key unset")
		refusedApply("the key unset")
		setOwn(t, svc, owner, "VALUE", "edited")
		if set := validated("the key set"); set != unset {
			t.Fatalf("validation tells whether the source's own store sets VALUE:\nunset %s\nset   %s", unset, set)
		}
		refusedApply("the key set")
	})

	// A Viewer may not read the source's names either, and validates rather
	// than being refused the whole validation.
	t.Run("viewer validates over an existing source", func(t *testing.T) {
		svc, _ := newServices()
		owner := core.WithIdentity(context.Background(), core.Identity{Subject: "owner", Method: "session"})
		manifest := doc(link("a"))
		if _, err := svc.DeployStack(owner, DeployRequest{Manifest: manifest}); err != nil {
			t.Fatalf("first apply: %v", err)
		}
		setOwn(t, svc, owner, "VALUE", "edited")
		svc.Authz = denyRelationChecker{deny: core.RelCanViewSensitive}
		if v, err := svc.ValidateBlueprint(owner, "", manifest, ""); err != nil || !v.Valid {
			t.Fatalf("a viewer's validation = %+v, %v; want valid", v, err)
		}
	})

	// A second declaration of the consumer's key would shadow the copy's
	// store value, so a copy that turns live is refused at its own entry.
	t.Run("live copy shadowed by the consumer's own literal", func(t *testing.T) {
		svc, _ := newServices()
		ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "owner", Method: "session"})
		if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: seeded}); err != nil {
			t.Fatalf("first apply: %v", err)
		}
		shadowed := strings.Replace(seeded, `"envVars":[{"key":"COPY"`, `"envVars":[{"key":"COPY","value":"own"},{"key":"COPY"`, 1)
		v, err := svc.ValidateBlueprint(ctx, "", shadowed, "")
		if err != nil || v.Valid || len(v.Errors) != 1 || v.Errors[0].Path == nil || *v.Errors[0].Path != "services[0].envVars[1]" ||
			!strings.Contains(v.Errors[0].Error, "must be the only declaration of COPY") {
			t.Fatalf("validation = %+v, %v; want one refusal at the consumer's copy entry", v, err)
		}
	})

	// t008: a manifest literal is container env and wins over a same-key
	// sync:false seed in either entry order, so the copy is the literal on
	// first apply and stays eligible on reapply.
	for _, tc := range []struct{ name, sourceEnv, want string }{
		{"literal then seed", `{"key":"VALUE","value":"literal"},{"key":"VALUE","value":"seed","sync":false}`, "literal"},
		{"seed then literal", `{"key":"VALUE","value":"seed","sync":false},{"key":"VALUE","value":"literal"}`, "literal"},
		{"empty literal then seed", `{"key":"VALUE","value":""},{"key":"VALUE","value":"seed","sync":false}`, ""},
		{"seed then empty literal", `{"key":"VALUE","value":"seed","sync":false},{"key":"VALUE","value":""}`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newServices()
			ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "owner", Method: "session"})
			manifest := doc(tc.sourceEnv)
			for i := 0; i < 2; i++ {
				if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: manifest}); err != nil {
					t.Fatalf("apply %d: %v", i+1, err)
				}
				if got := copyOf(t, svc); got != tc.want {
					t.Fatalf("apply %d COPY = %q, want the literal %q", i+1, got, tc.want)
				}
			}
		})
	}
}
