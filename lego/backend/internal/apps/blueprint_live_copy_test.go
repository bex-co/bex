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
	"strconv"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/secrets"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// These tests pin w4/m742. Render's Blueprint spec: "You can reference a
// service that is not defined in your Blueprint file, but that service must
// exist in your workspace." bex let only property: host reach one, and an
// envVarKey copy took only a value the file itself gave the sibling.

// sharedSourceManifest is another file's service, which the consumer's file
// does not declare.
const sharedSourceManifest = `
services:
  - name: shared-api
    type: pserv
    runtime: image
    image: {url: nginx:1}
    envVars:
      - {key: LITERAL, value: from-the-file}
      - {key: TOKEN, generateValue: true}
`

// outOfFileConsumer references shared-api with every fromService form.
const outOfFileConsumer = `
services:
  - name: consumer
    type: web
    runtime: image
    image: {url: nginx:1}
    envVars:
      - key: API_HOST
        fromService: {type: pserv, name: shared-api, property: host}
      - key: API_PORT
        fromService: {type: pserv, name: shared-api, property: port}
      - key: API_HOSTPORT
        fromService: {type: pserv, name: shared-api, property: hostport}
      - key: COPY_LITERAL
        fromService: {type: pserv, name: shared-api, envVarKey: LITERAL}
      - key: COPY_TOKEN
        fromService: {type: pserv, name: shared-api, envVarKey: TOKEN}
      - key: COPY_OUTSIDE
        fromService: {type: pserv, name: shared-api, envVarKey: OUTSIDE}
`

func specEnv(app *appv1alpha1.App) map[string]string {
	env := map[string]string{}
	for _, e := range app.Spec.Env {
		env[e.Name] = e.Value
	}
	return env
}

func storeValue(t *testing.T, sec *secrets.Service, service, key string) string {
	t.Helper()
	v, err := sec.GetEnvVar(context.Background(), service, key)
	if err != nil {
		t.Fatalf("%s %s: %v", service, key, err)
	}
	return v.Value
}

// TestBlueprintReferencesAServiceOutsideTheFile: host, port and hostport take
// the live service's address, and each envVarKey copy its live value — one
// the file gave it, one it generated, one set outside any file — into the
// consumer's store, never its spec, and again on every sync.
func TestBlueprintReferencesAServiceOutsideTheFile(t *testing.T) {
	svc, sec := newCopyEnvService()
	ctx := context.Background()
	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: sharedSourceManifest}); err != nil {
		t.Fatalf("source: %v", err)
	}
	if _, err := sec.SetEnvVar(ctx, "shared-api", "OUTSIDE", secrets.EnvVarWrite{Value: "set-outside"}); err != nil {
		t.Fatal(err)
	}

	v, err := svc.ValidateBlueprint(ctx, "", outOfFileConsumer, "")
	if err != nil || !v.Valid || v.Plan == nil {
		t.Fatalf("validation = %+v, %v; want valid", v, err)
	}
	const wantMessage = "copies at apply: COPY_LITERAL from shared-api's LITERAL, COPY_TOKEN from shared-api's TOKEN, COPY_OUTSIDE from shared-api's OUTSIDE"
	if action := planAction(t, v.Plan.Actions, "consumer"); action.Operation != BlueprintPlanCreate || action.Message != wantMessage {
		t.Fatalf("plan = %+v, want a create naming the copies", action)
	}

	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: outOfFileConsumer}); err != nil {
		t.Fatalf("consumer: %v", err)
	}
	source := getApp(t, svc.Client, "shared-api")
	slug, port := source.Spec.PlatformSubdomain(source.Name), strconv.Itoa(int(source.ServicePort()))
	env := specEnv(getApp(t, svc.Client, "consumer"))
	if env["API_HOST"] != slug || env["API_PORT"] != port || env["API_HOSTPORT"] != slug+":"+port {
		t.Fatalf("consumer address env = %v, want host %s and port %s", env, slug, port)
	}
	for _, key := range []string{"COPY_LITERAL", "COPY_TOKEN", "COPY_OUTSIDE"} {
		if _, onSpec := env[key]; onSpec {
			t.Fatalf("%s is on the consumer's spec.Env: a copied value never rides the App spec", key)
		}
	}
	token := storeValue(t, sec, "shared-api", "TOKEN")
	for key, want := range map[string]string{"COPY_LITERAL": "from-the-file", "COPY_TOKEN": token, "COPY_OUTSIDE": "set-outside"} {
		if got := storeValue(t, sec, "consumer", key); got != want {
			t.Fatalf("consumer %s = %q, want %q", key, got, want)
		}
	}

	// Render's references "update to match the current value of the
	// referenced property on each Blueprint sync".
	if _, err := sec.SetEnvVar(ctx, "shared-api", "OUTSIDE", secrets.EnvVarWrite{Value: "rotated"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: outOfFileConsumer}); err != nil {
		t.Fatalf("re-sync: %v", err)
	}
	if got := storeValue(t, sec, "consumer", "COPY_OUTSIDE"); got != "rotated" {
		t.Fatalf("consumer COPY_OUTSIDE after the source changed = %q, want rotated", got)
	}
}

// A declared sibling's variable that was set outside the file is the value
// the sibling runs with, so a copy takes it from the live service.
func TestBlueprintCopiesASiblingsValueSetOutsideTheFile(t *testing.T) {
	svc, sec := newCopyEnvService()
	ctx := context.Background()
	both := sharedSourceManifest + `  - name: consumer
    type: web
    runtime: image
    image: {url: nginx:1}
    envVars:
      - key: COPY_OUTSIDE
        fromService: {type: pserv, name: shared-api, envVarKey: OUTSIDE}
`
	// Before it is set anywhere, the copy is refused before any write.
	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: both}); !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), `env "OUTSIDE" on service "shared-api", which has no such variable`) {
		t.Fatalf("copy of a variable set nowhere = %v, want the located refusal", err)
	}
	assertNoApps(t, svc.Client)

	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: sharedSourceManifest}); err != nil {
		t.Fatal(err)
	}
	if _, err := sec.SetEnvVar(ctx, "shared-api", "OUTSIDE", secrets.EnvVarWrite{Value: "set-outside"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: both}); err != nil {
		t.Fatalf("DeployStack: %v", err)
	}
	if got := storeValue(t, sec, "consumer", "COPY_OUTSIDE"); got != "set-outside" {
		t.Fatalf("consumer COPY_OUTSIDE = %q, want the sibling's set-outside", got)
	}
}

// TestBlueprintRefusesABadOutOfFileCopyBeforeAnyWrite: an unknown service, a
// type the service is not, and a variable it does not have are each refused
// at their own entry, by validation and by the apply before any write.
func TestBlueprintRefusesABadOutOfFileCopyBeforeAnyWrite(t *testing.T) {
	copyOf := func(refType, target, key string) string {
		return `
services:
  - name: consumer
    type: web
    runtime: image
    image: {url: nginx:1}
    envVars:
      - key: COPY
        fromService: {type: ` + refType + `, name: ` + target + `, envVarKey: ` + key + `}
`
	}
	for _, tc := range []struct{ name, manifest, want, path string }{
		{"unknown service", copyOf("web", "nowhere", "LITERAL"), `fromService references unknown service "nowhere"`, "services[0].envVars[0]"},
		{"wrong type", copyOf("web", "shared-api", "LITERAL"), `fromService.type "web" does not match "shared-api" (want type pserv)`, "services[0].envVars[0].fromService.type"},
		{"missing variable", copyOf("pserv", "shared-api", "NOPE"), `env "NOPE" on service "shared-api", which has no such variable`, "services[0].envVars[0]"},
		{"excluded platform variable", copyOf("pserv", "shared-api", "RENDER_INSTANCE_ID"), "Render's Blueprint spec excludes from references", "services[0].envVars[0]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newCopyEnvService()
			ctx := context.Background()
			if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: sharedSourceManifest}); err != nil {
				t.Fatal(err)
			}
			v, err := svc.ValidateBlueprint(ctx, "", tc.manifest, "")
			if err != nil || v.Valid || len(v.Errors) != 1 || ptrValue(v.Errors[0].Path) != tc.path || !strings.Contains(v.Errors[0].Error, tc.want) {
				t.Fatalf("validation = %+v, %v; want one refusal at %s containing %q", v, err, tc.path, tc.want)
			}
			if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: tc.manifest}); !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("DeployStack = %v, want a 400 containing %q", err, tc.want)
			}
			var apps appv1alpha1.AppList
			if err := svc.Client.List(ctx, &apps); err != nil || len(apps.Items) != 1 {
				t.Fatalf("apps after the refusal = %d (%v), want only the source", len(apps.Items), err)
			}
		})
	}
}

// An excluded platform variable an existing service sets itself is that
// service's own setting, so an out-of-file copy takes it like any live
// value; excluded only while no source sets it (the refusal above). Adding
// the source to the file must not be what makes the copy work.
func TestBlueprintCopiesAnExcludedPlatformVariableSetOutsideTheFile(t *testing.T) {
	const consumer = `
services:
  - name: consumer
    type: web
    runtime: image
    image: {url: nginx:1}
    envVars:
      - key: COPIED_CPU
        fromService: {type: pserv, name: shared-api, envVarKey: RENDER_CPU_COUNT}
`
	declared := sharedSourceManifest + `  - name: consumer
    type: web
    runtime: image
    image: {url: nginx:1}
    envVars:
      - key: COPIED_CPU
        fromService: {type: pserv, name: shared-api, envVarKey: RENDER_CPU_COUNT}
`
	for _, tc := range []struct{ name, manifest string }{
		{"existing service", consumer},
		{"declared sibling", declared},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, sec := newCopyEnvService()
			ctx := context.Background()
			if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: sharedSourceManifest}); err != nil {
				t.Fatalf("source: %v", err)
			}
			if _, err := sec.SetEnvVar(ctx, "shared-api", "RENDER_CPU_COUNT", secrets.EnvVarWrite{Value: "2"}); err != nil {
				t.Fatal(err)
			}
			if v, err := svc.ValidateBlueprint(ctx, "", tc.manifest, ""); err != nil || !v.Valid {
				t.Fatalf("validation = %+v, %v; want valid", v, err)
			}
			if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: tc.manifest}); err != nil {
				t.Fatalf("consumer: %v", err)
			}
			if got := storeValue(t, sec, "consumer", "COPIED_CPU"); got != "2" {
				t.Fatalf("consumer COPIED_CPU = %q, want the source's own 2", got)
			}
		})
	}
}

type keyGrantsFunc func(ctx context.Context, clientID string) (core.KeyGrant, error)

func (f keyGrantsFunc) APIKeyGrant(ctx context.Context, clientID string) (core.KeyGrant, error) {
	return f(ctx, clientID)
}

// TestBlueprintCopyIsReadAsTheCaller: copying a live value reveals it, so a
// scoped API key without services.env.view, a caller without
// can_view_sensitive and a caller who may not read the group are refused
// before any write (w31/346's checks, on this path).
func TestBlueprintCopyIsReadAsTheCaller(t *testing.T) {
	const copyOutside = `
services:
  - name: consumer
    type: web
    runtime: image
    image: {url: nginx:1}
    envVars:
      - key: COPY
        fromService: {type: pserv, name: shared-api, envVarKey: LITERAL}
`
	t.Run("API key without the env read grant", func(t *testing.T) {
		svc, _ := newCopyEnvService()
		if _, err := svc.DeployStack(context.Background(), DeployRequest{Manifest: sharedSourceManifest}); err != nil {
			t.Fatal(err)
		}
		svc.KeyGrants = keyGrantsFunc(func(context.Context, string) (core.KeyGrant, error) {
			return core.KeyGrantFromEntries([]string{"services:read_write", "blueprints:read_write", "services_env:write"}), nil
		})
		key := core.WithIdentity(context.Background(), core.Identity{Subject: "key-1", ClientID: "key-1", Method: core.MethodOAuth2})
		_, err := svc.DeployStack(key, DeployRequest{Manifest: copyOutside})
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != core.KeyPermissionDeniedCode {
			t.Fatalf("DeployStack = %v, want api_key_permission_denied", err)
		}
		if _, err := svc.Get(context.Background(), "consumer"); !errors.Is(err, core.ErrNotFound) {
			t.Fatalf("the refused apply created the consumer: %v", err)
		}
	})
	t.Run("write-only token", func(t *testing.T) {
		svc, _ := newCopyEnvService()
		if _, err := svc.DeployStack(context.Background(), DeployRequest{Manifest: sharedSourceManifest}); err != nil {
			t.Fatal(err)
		}
		writeOnly := core.WithIdentity(context.Background(), core.Identity{
			Subject: "writer", Method: "oauth2", Human: true,
			CanonicalScopes: core.ScopeRead + " " + core.ScopeWrite,
		})
		if _, err := svc.DeployStack(writeOnly, DeployRequest{Manifest: copyOutside}); !errors.Is(err, core.ErrForbidden) {
			t.Fatalf("DeployStack = %v, want ErrForbidden", err)
		}
		if _, err := svc.Get(context.Background(), "consumer"); !errors.Is(err, core.ErrNotFound) {
			t.Fatalf("the refused apply created the consumer: %v", err)
		}
	})
	t.Run("caller who may not read the group", func(t *testing.T) {
		groups := newFakeEnvGroups("a-shared")
		groups.stored = map[string]map[string]string{"a-shared": {"VALUE": "shared"}}
		groups.refuseValues = map[string]error{"a-shared": core.ErrForbidden}
		svc, cl := newBlueprintEnvService(groups, nil)
		svc.EnvCopier = loggingCopier{log: &copyLog{}}
		_, err := svc.DeployStack(context.Background(), DeployRequest{Manifest: siblingCopyManifest("", `{"fromGroup":"a-shared"}`)})
		if !errors.Is(err, core.ErrForbidden) {
			t.Fatalf("DeployStack = %v, want ErrForbidden", err)
		}
		assertNoApps(t, cl)
	})
}

// siblingCopyManifest is a consumer copying source's VALUE, with groups and
// source's own entries.
func siblingCopyManifest(groups, sourceEnv string) string {
	const image = `"runtime":"image","image":{"url":"nginx:1"}`
	return `{"envVarGroups":[` + groups + `],"services":[
  {"name":"consumer","type":"web",` + image + `,"envVars":[{"key":"COPY","fromService":{"type":"web","name":"source","envVarKey":"VALUE"}}]},
  {"name":"source","type":"web",` + image + `,"envVars":[` + sourceEnv + `]}]}`
}

// TestBlueprintCopiesASiblingsGroupValue: a sibling's variable that comes
// from a group the file cannot value (a generated value, a group it does not
// declare) is the value of the most recently created group that sets it, the
// group that wins at runtime (ADR013 § Precedence), whatever the link order.
func TestBlueprintCopiesASiblingsGroupValue(t *testing.T) {
	group := func(name, env string) string { return `{"name":"` + name + `","envVars":[` + env + `]}` }
	link := func(name string) string { return `{"fromGroup":"` + name + `"}` }
	for _, tc := range []struct{ name, groups, sourceEnv, want string }{
		{"a group's generated value", group("a", `{"key":"VALUE","value":"first"}`) + "," + group("b", `{"key":"VALUE","generateValue":true}`), link("a") + "," + link("b"), "minted"},
		{"the later created of two groups", group("a", `{"key":"VALUE","value":"first"}`) + "," + group("b", `{"key":"VALUE","value":"second"}`), link("a") + "," + link("b"), "second"},
		{"the later created of two groups, linked first", group("a", `{"key":"VALUE","value":"first"}`) + "," + group("b", `{"key":"VALUE","value":"second"}`), link("b") + "," + link("a"), "second"},
		{"the earlier created group's value, linked last", group("a", `{"key":"VALUE","generateValue":true}`) + "," + group("b", `{"key":"VALUE","value":"second"}`), link("b") + "," + link("a"), "second"},
		{"a group the file does not declare", "", link("a-shared"), "shared"},
		{"a group this apply creates is newer than an existing one", group("z-local", `{"key":"VALUE","value":"new"}`), link("z-local") + "," + link("a-shared"), "new"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			groups := newFakeEnvGroups("a-shared")
			groups.stored = map[string]map[string]string{"a-shared": {"VALUE": "shared"}}
			svc, _ := newBlueprintEnvService(groups, nil)
			log := &copyLog{}
			svc.EnvCopier = loggingCopier{log: log}
			manifest := siblingCopyManifest(tc.groups, tc.sourceEnv)
			if v, err := svc.ValidateBlueprint(context.Background(), "", manifest, ""); err != nil || !v.Valid {
				t.Fatalf("validation = %+v, %v; want valid", v, err)
			}
			if _, err := svc.DeployStack(context.Background(), DeployRequest{Manifest: manifest}); err != nil {
				t.Fatalf("DeployStack: %v", err)
			}
			if want := "write consumer.COPY=" + tc.want; !slices.Contains(log.calls, want) {
				t.Fatalf("calls = %q, want %q", log.calls, want)
			}
		})
	}
}

// A group a newer group shadows is never read, so a caller who may not read it
// still copies the newer group's value: the copy reveals only what wins.
func TestBlueprintCopyNeverReadsAShadowedGroup(t *testing.T) {
	groups := newFakeEnvGroups("a-shared")
	groups.stored = map[string]map[string]string{"a-shared": {"VALUE": "shared"}}
	groups.refuseValues = map[string]error{"a-shared": core.ErrForbidden}
	svc, _ := newBlueprintEnvService(groups, nil)
	log := &copyLog{}
	svc.EnvCopier = loggingCopier{log: log}
	manifest := siblingCopyManifest(`{"name":"z-local","envVars":[{"key":"VALUE","value":"new"}]}`, `{"fromGroup":"a-shared"},{"fromGroup":"z-local"}`)
	if _, err := svc.DeployStack(context.Background(), DeployRequest{Manifest: manifest}); err != nil {
		t.Fatalf("DeployStack: %v", err)
	}
	if !slices.Contains(log.calls, "write consumer.COPY=new") {
		t.Fatalf("calls = %q, want the newer group's value", log.calls)
	}
}

// A copy of a variable the sibling has nowhere is refused at its entry, by
// validation and by the apply before any write.
func TestBlueprintRefusesACopyOfAVariableTheSiblingLacks(t *testing.T) {
	for name, manifest := range map[string]string{
		"missing key":               siblingCopyManifest(`{"name":"g","envVars":[{"key":"OTHER","value":"x"}]}`, `{"fromGroup":"g"}`),
		"unlinked group":            siblingCopyManifest(`{"name":"g","envVars":[{"key":"VALUE","value":"x"}]}`, ""),
		"existing group without it": siblingCopyManifest("", `{"fromGroup":"a-shared"}`),
	} {
		t.Run(name, func(t *testing.T) {
			groups := newFakeEnvGroups("a-shared")
			groups.stored = map[string]map[string]string{"a-shared": {"OTHER": "x"}}
			svc, cl := newBlueprintEnvService(groups, nil)
			svc.EnvCopier = loggingCopier{log: &copyLog{}}
			const want = `env "VALUE" on service "source", which has no such variable`
			v, err := svc.ValidateBlueprint(context.Background(), "", manifest, "")
			if err != nil || v.Valid || len(v.Errors) != 1 || ptrValue(v.Errors[0].Path) != "services[0].envVars[0]" || !strings.Contains(v.Errors[0].Error, want) {
				t.Fatalf("validation = %+v, %v; want one refusal at the consumer's entry", v, err)
			}
			if _, err := svc.DeployStack(context.Background(), DeployRequest{Manifest: manifest}); !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), want) {
				t.Fatalf("DeployStack = %v, want the located refusal", err)
			}
			assertNoApps(t, cl)
		})
	}
}

// TestBlueprintCopyOfASiblingsReferenceTakesTheReference: a sibling's
// variable that is a fromDatabase or fromService reference copies as that
// same reference, so it resolves to what the sibling runs with; a cycle of
// such copies is refused.
func TestBlueprintCopyOfASiblingsReferenceTakesTheReference(t *testing.T) {
	const manifest = `
databases:
  - {name: db, plan: free}
services:
  - name: consumer
    type: web
    runtime: image
    image: {url: nginx:1}
    envVars:
      - key: COPY_DB
        fromService: {type: web, name: source, envVarKey: DATABASE_URL}
      - key: COPY_API
        fromService: {type: web, name: source, envVarKey: API_HOST}
  - name: source
    type: web
    runtime: image
    image: {url: nginx:1}
    envVars:
      - key: DATABASE_URL
        fromDatabase: {name: db, property: connectionString}
      - key: API_HOST
        fromService: {type: pserv, name: api, property: hostport}
  - name: api
    type: pserv
    runtime: image
    image: {url: nginx:1}
`
	consumer := parsedStackService(t, manifest, "consumer")
	if len(consumer.databaseRefs) != 1 || consumer.databaseRefs[0].Key != "COPY_DB" || consumer.databaseRefs[0].FromDatabase.Name != "db" || consumer.databaseRefs[0].FromDatabase.Property != "connectionString" {
		t.Fatalf("consumer database refs = %+v, want COPY_DB as db's connectionString", consumer.databaseRefs)
	}
	if want := []hostRef{{key: "COPY_API", target: "api", property: serviceRefPropertyHostPort, refType: "pserv", index: 1}}; !slices.Equal(consumer.hostRefs, want) {
		t.Fatalf("consumer host refs = %+v, want %+v", consumer.hostRefs, want)
	}
	if !slices.Equal(consumer.serviceDeps, []string{"api"}) {
		t.Fatalf("consumer deps = %v, want the reference's own target", consumer.serviceDeps)
	}

	// The last of two references for one key is what the sibling runs with,
	// and a chain of copies is followed to its end.
	const chain = `
services:
  - name: consumer
    type: web
    runtime: image
    image: {url: nginx:1}
    envVars:
      - key: COPY
        fromService: {type: web, name: middle, envVarKey: VALUE}
  - name: middle
    type: web
    runtime: image
    image: {url: nginx:1}
    envVars:
      - key: VALUE
        fromService: {type: web, name: first, envVarKey: ORIGIN}
      - key: VALUE
        fromService: {type: web, name: last, envVarKey: HOP}
  - name: last
    type: web
    runtime: image
    image: {url: nginx:1}
    envVars:
      - key: HOP
        fromService: {type: web, name: first, envVarKey: FINAL}
  - name: first
    type: web
    runtime: image
    image: {url: nginx:1}
    envVars:
      - {key: ORIGIN, value: shadowed}
      - {key: FINAL, value: what-middle-runs-with}
`
	if got := specEnv(&appv1alpha1.App{Spec: appv1alpha1.AppSpec{Env: parsedStackService(t, chain, "consumer").req.Env}})["COPY"]; got != "what-middle-runs-with" {
		t.Fatalf("COPY = %q, want the last reference's value at the end of its chain", got)
	}

	const cycle = `
services:
  - name: a
    type: web
    runtime: image
    image: {url: nginx:1}
    envVars:
      - key: X
        fromService: {type: web, name: b, envVarKey: "Y"}
  - name: b
    type: web
    runtime: image
    image: {url: nginx:1}
    envVars:
      - key: "Y"
        fromService: {type: web, name: a, envVarKey: X}
`
	if err := parseError(t, cycle); err == nil || !strings.Contains(err.Error(), "copy each other in a cycle") {
		t.Fatalf("parse of a copy cycle = %v, want the cycle refusal", err)
	}
}

func TestBlueprintManualEnvCopiesUseOnlyLiveValuesOnUpdate(t *testing.T) {
	svc, _, ctx, id := approvedBlueprint(t, recreateManifest)
	sec := &secrets.Service{Base: svc.Base, Store: newMemKV()}
	svc.EnvSeeder, svc.EnvNames, svc.EnvCopier = sec, sec, secrets.NewEnvCopier(sec)
	const update = recreateManifest + `    envVars:
      - {key: TOKEN, value: ignored, sync: false}
  - name: consumer
    type: web
    runtime: image
    image: {url: nginx:1}
    envVars:
      - key: COPIED
        fromService: {type: web, name: api, envVarKey: TOKEN}
`
	if _, err := svc.SyncBlueprint(ctx, id, "tea-a", update, "", nil); err == nil || !strings.Contains(err.Error(), "has no such variable") {
		t.Fatalf("copy missing TOKEN: %v", err)
	}
	if _, err := sec.SetEnvVar(ctx, "api", "TOKEN", secrets.EnvVarWrite{Value: "edited", ValueSet: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SyncBlueprint(ctx, id, "tea-a", update, "", nil); err != nil {
		t.Fatal(err)
	}
	for service, key := range map[string]string{"api": "TOKEN", "consumer": "COPIED"} {
		got, err := sec.GetEnvVar(ctx, service, key)
		if err != nil || got.Value != "edited" {
			t.Fatalf("%s %s: %v, %v", service, key, got, err)
		}
	}
}

// The same live source remains available when a Blueprint starts managing
// the service without repeating its settings. Exercise the real readers and
// group links, including a service override of the group.
func TestBlueprintLiveWebConcurrency(t *testing.T) {
	for _, tc := range []struct {
		name, own, want string
		linked          bool
	}{
		{"unset", "", "", false},
		{"unset with linked groups", "", "", true},
		{"service", "4", "4", false},
		{"linked groups", "", "3", true},
		{"service overrides groups", "4", "4", true},
	} {
		for _, declared := range []bool{false, true} {
			t.Run(tc.name+"/declared="+strconv.FormatBool(declared), func(t *testing.T) {
				ctx := ownershipCtx()
				svc, sec := disconnectEnvService(t)
				svc.EnvSeeder, svc.EnvNames, svc.EnvCopier = sec, sec, secrets.NewEnvCopier(sec)
				wireTestEnvGroups(svc)
				seed := recreateManifest
				if tc.linked {
					seed += `    envVars:
      - fromGroup: first
      - fromGroup: second
envVarGroups:
  - name: first
    envVars: [{key: WEB_CONCURRENCY, value: "2"}]
  - name: second
    envVars: [{key: WEB_CONCURRENCY, value: "3"}]
`
					if tc.want == "" {
						seed = strings.ReplaceAll(seed, "WEB_CONCURRENCY", "OTHER")
					}
				}
				if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: connOwner, Manifest: seed}); err != nil {
					t.Fatal(err)
				}
				if tc.own != "" {
					if _, err := sec.SetEnvVar(ctx, "api", "WEB_CONCURRENCY", secrets.EnvVarWrite{Value: tc.own, ValueSet: true}); err != nil {
						t.Fatal(err)
					}
				}
				manifest := excludedRefManifest("api", "WEB_CONCURRENCY", "")
				if !declared {
					manifest, _, _ = strings.Cut(manifest, "  - {name: api,")
				}
				direct, surfaces := validationSurfaces(t, svc)(t, manifest)
				surfaces["direct"] = direct
				for name, v := range surfaces {
					if tc.want != "" {
						if !v.Valid || len(v.Errors) > 0 {
							t.Errorf("%s refused configured value: %+v", name, v)
						}
					} else if v.Valid || len(v.Errors) != 1 || v.Errors[0].Line != 8 || v.Errors[0].Path != "services[0].envVars[1]" || !strings.Contains(v.Errors[0].Error, "WEB_CONCURRENCY") {
						t.Errorf("%s: expected refusal at the copy: %+v", name, v)
					}
				}
				svc.GitFetcher = fakeBlueprintFetcher{contents: manifest}
				plan, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{Name: "live", OwnerID: connOwner, Source: RenderBlueprintSource{Repo: "https://github.com/acme/live"}})
				if err != nil {
					t.Fatal(err)
				}
				if tc.want == "" {
					if plan.PlanningOutcome != PlanningFailed || len(plan.Notices) != 1 || ptrValue(plan.Notices[0].Path) != "services[0].envVars[1]" {
						t.Fatalf("expected a located refusal, got %s: %+v", plan.PlanningOutcome, plan.Notices)
					}
					if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: connOwner, Manifest: manifest}); !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "WEB_CONCURRENCY") {
						t.Fatalf("default copied: %v", err)
					}
					if _, err := svc.Get(ctx, "caller"); !errors.Is(err, core.ErrNotFound) {
						t.Fatalf("consumer exists after refusal: %v", err)
					}
					return
				}
				if plan.PlanningOutcome != PlanningPlanned || plan.Sync == nil {
					t.Fatalf("want a plan: %+v", plan.Notices)
				}
				if _, err := svc.ApproveBlueprint(ctx, plan.Blueprint.ID, connOwner, plan.Sync.ID, nil); err != nil {
					t.Fatal(err)
				}
				if copied, err := sec.GetEnvVar(ctx, "caller", "COPIED"); err != nil || copied.Value != tc.want {
					t.Fatalf("COPIED = %q, %v, want %q", copied.Value, err, tc.want)
				}
			})
		}
	}
}
