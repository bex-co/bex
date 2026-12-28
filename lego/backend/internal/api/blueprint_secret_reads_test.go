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

package api

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/envgroups/envgroupstest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// blueprintApplyGrants are the eight grants apiActions lists for a
// Blueprint apply, with no read of a value or a credential.
var blueprintApplyGrants = []string{
	"blueprints:read_write", "services:read_write", "services_env:write", "postgres:read_write",
	"key_value:read_write", "env_groups:read_write", "env_group_values:write", "projects:read_write",
}

// newBlueprintSecretReadsServer serves one Blueprint (bpID, whose stored
// manifest sets API_TOKEN), its service hello carrying that value, and a
// Postgres and a Key Value no Blueprint manages.
func newBlueprintSecretReadsServer(t *testing.T, manifest string) (*Server, *grantStore, client.Client, string) {
	t.Helper()
	label := func(id string) map[string]string {
		return map[string]string{core.LabelTenant: "tea-a", core.LabelAppID: id}
	}
	srvID := ids.New(ids.Service)
	hello := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: srvID, Namespace: "default", Labels: label(srvID),
			Annotations: map[string]string{resourcemeta.AnnotRegion: resourcemeta.DefaultRegion}},
		Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Image: "nginx:1.27", Tier: "starter",
			Env: []appv1alpha1.EnvVar{{Name: "API_TOKEN", Value: "right-token"}}},
	}
	hello.Labels[core.LabelServiceName] = "hello"
	database := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: ids.New(ids.Postgres), Namespace: "default",
			Labels:      map[string]string{core.LabelTenant: "tea-a"},
			Annotations: map[string]string{resourcemeta.AnnotRegion: resourcemeta.DefaultRegion}},
		Spec: appv1alpha1.DatabaseSpec{Name: "ext-db", Plan: "free", Version: "18"},
	}
	keyValue := &appv1alpha1.KeyValue{
		ObjectMeta: metav1.ObjectMeta{Name: ids.New(ids.KeyValue), Namespace: "default",
			Labels:      map[string]string{core.LabelTenant: "tea-a"},
			Annotations: map[string]string{resourcemeta.AnnotRegion: resourcemeta.DefaultRegion}},
		Spec: appv1alpha1.KeyValueSpec{Name: "ext-kv", Plan: "starter", MaxmemoryPolicy: "allkeys-lru"},
	}
	grants := &grantStore{grants: map[string]core.KeyGrant{}}
	bpStore := newConformMCPBlueprintStore("tea-a")
	bpID := ids.New(ids.Blueprint)
	bpStore.bps[bpID] = store.Blueprint{ID: bpID, TenantID: "tea-a", Name: "secret-bp",
		Repo: "https://github.com/bex-co/bex", Branch: "main", Path: "render.yaml",
		Manifest: manifest, Status: store.BlueprintStatusInSync}
	cl := fakeClient(hello, database, keyValue)
	base := &core.Base{Client: cl, Namespace: "default", Workspace: twoWorkspaceResolver{}, KeyGrants: grants}
	srv := NewServer(base, Deps{Secrets: newMemSecretStore(), EnvGroupsStore: envgroupstest.New()})
	srv.Apps.Blueprints = &bpValidationScopeStore{conformMCPBlueprintStore: bpStore}
	srv.Apps.GitFetcher = &scopeCountingGitFetcher{contents: manifest, sha: strings.Repeat("c", 40)}
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	srv.schema = schema
	return srv, grants, cl, ids.BlueprintPublicID(bpID)
}

const secretBlueprintManifest = `services:
  - type: web
    name: hello
    runtime: image
    image:
      url: nginx:1.27
    plan: starter
    envVars:
      - key: API_TOKEN
        value: right-token
`

// w34-routine/255: Blueprint update and sync answer the stored manifest,
// which carries the file's literal values, only to a caller who may read them,
// on every surface that answers with it.
func TestBlueprintWritesWithholdTheManifestAcrossSurfaces(t *testing.T) {
	srv, grants, _, bpID := newBlueprintSecretReadsServer(t, secretBlueprintManifest)
	noRead := keyOf("key-bp-no-env-read")
	grants.set(noRead.Subject, grantOf(append(slices.Clone(blueprintApplyGrants), "git:read")...))
	reader := keyOf("key-bp-env-read")
	grants.set(reader.Subject, grantOf(append(slices.Clone(blueprintApplyGrants), "git:read", "services_env:read_write")...))

	manifestOf := func(t *testing.T, surface string, raw any) string {
		t.Helper()
		b, err := json.Marshal(raw)
		if err != nil {
			t.Fatal(err)
		}
		var view struct {
			Manifest  *string `json:"manifest"`
			Blueprint *struct {
				Manifest *string `json:"manifest"`
			} `json:"blueprint"`
		}
		if err := json.Unmarshal(b, &view); err != nil {
			t.Fatalf("%s answered %s: %v", surface, b, err)
		}
		switch {
		case view.Manifest != nil:
			return *view.Manifest
		case view.Blueprint != nil && view.Blueprint.Manifest != nil:
			return *view.Blueprint.Manifest
		}
		t.Fatalf("%s answered no manifest field: %s", surface, b)
		return ""
	}
	writes := func(t *testing.T, id core.Identity) map[string]string {
		t.Helper()
		got := map[string]string{}
		st, b := restAs(t, srv, id, http.MethodPatch, "/v1/blueprints/"+bpID, `{"name":"renamed-`+id.Subject+`"}`)
		if st != http.StatusOK {
			t.Fatalf("REST PATCH = %d %v", st, b)
		}
		got["REST PATCH"] = manifestOf(t, "REST PATCH", b)
		out := graphqlDo(t, srv, id, `mutation { updateBlueprint(id: "`+bpID+`", name: "gql-`+id.Subject+`") { manifest } }`)
		if out["errors"] != nil {
			t.Fatalf("GQL updateBlueprint = %v", out)
		}
		got["GQL updateBlueprint"] = manifestOf(t, "GQL updateBlueprint", out["data"].(map[string]any)["updateBlueprint"])
		st, b = restAs(t, srv, id, http.MethodPost, "/v1/blueprints/"+bpID+"/sync", `{}`)
		if st != http.StatusOK {
			t.Fatalf("REST sync = %d %v", st, b)
		}
		got["REST sync"] = manifestOf(t, "REST sync", b)
		out = graphqlDo(t, srv, id, `mutation { syncBlueprint(id: "`+bpID+`") { blueprint { manifest } } }`)
		if out["errors"] != nil {
			t.Fatalf("GQL syncBlueprint = %v", out)
		}
		got["GQL syncBlueprint"] = manifestOf(t, "GQL syncBlueprint", out["data"].(map[string]any)["syncBlueprint"])
		res := mcpCall(t, srv, id, "sync_blueprint", map[string]any{"id": bpID})
		if res.IsError {
			t.Fatalf("MCP sync_blueprint = %s", mcpText(res))
		}
		got["MCP sync_blueprint"] = manifestOf(t, "MCP sync_blueprint", res.StructuredContent)
		return got
	}
	for surface, manifest := range writes(t, noRead) {
		if manifest != "" {
			t.Errorf("%s answered a key without services_env:read the manifest %q", surface, manifest)
		}
	}
	for surface, manifest := range writes(t, reader) {
		if !strings.Contains(manifest, "right-token") {
			t.Errorf("%s answered a key with services_env:read the manifest %q, want the stored file", surface, manifest)
		}
	}
}

// w34-routine/219: validate gives a key that may not read env values the
// same answer whether the file's literal matches the stored value or not, on
// every surface; a key that may read them sees the exact diff.
func TestBlueprintValidateTellsANonReaderNothingAboutAGuessAcrossSurfaces(t *testing.T) {
	srv, grants, _, _ := newBlueprintSecretReadsServer(t, secretBlueprintManifest)
	noRead := keyOf("key-validate-no-env-read")
	grants.set(noRead.Subject, grantOf("blueprints:read", "services:read"))
	reader := keyOf("key-validate-env-read")
	grants.set(reader.Subject, grantOf("blueprints:read", "services:read", "services_env:read"))
	wrong := strings.Replace(secretBlueprintManifest, "right-token", "wrong-token", 1)

	answers := func(t *testing.T, id core.Identity, manifest string) map[string]string {
		t.Helper()
		got := map[string]string{}
		body, _ := json.Marshal(map[string]string{"ownerId": "tea-a", "bexYaml": manifest})
		st, b := restAs(t, srv, id, http.MethodPost, "/v1/blueprints/validate", string(body))
		if st != http.StatusOK {
			t.Fatalf("REST validate = %d %v", st, b)
		}
		got["REST"] = string(mustJSON(t, b["plan"]))
		yaml, _ := json.Marshal(manifest)
		out := graphqlDo(t, srv, id, `{ validateBlueprint(ownerId: "tea-a", bexYaml: `+string(yaml)+`) { valid plan { totalActions actions { kind name operation message changedFields { path from to } } } } }`)
		if out["errors"] != nil {
			t.Fatalf("GQL validateBlueprint = %v", out)
		}
		got["GQL"] = string(mustJSON(t, out["data"]))
		res := mcpCall(t, srv, id, "validate_bex_yml", map[string]any{"bexYaml": manifest})
		if res.IsError {
			t.Fatalf("MCP validate_bex_yml = %s", mcpText(res))
		}
		var structured map[string]any
		if err := json.Unmarshal(mustJSON(t, res.StructuredContent), &structured); err != nil {
			t.Fatal(err)
		}
		got["MCP"] = string(mustJSON(t, structured["plan"]))
		return got
	}
	right, guessed := answers(t, noRead, secretBlueprintManifest), answers(t, noRead, wrong)
	for surface := range right {
		if right[surface] != guessed[surface] {
			t.Errorf("%s tells a right guess from a wrong one:\nright %s\nwrong %s", surface, right[surface], guessed[surface])
		}
		if !strings.Contains(right[surface], "envVars") || !strings.Contains(right[surface], "this plan cannot read its value") {
			t.Errorf("%s plan %s, want envVars listed as a possible change", surface, right[surface])
		}
	}
	right, guessed = answers(t, reader, secretBlueprintManifest), answers(t, reader, wrong)
	for surface := range right {
		if right[surface] == guessed[surface] || strings.Contains(right[surface], "envVars") || !strings.Contains(guessed[surface], "envVars") {
			t.Errorf("%s gives a reader no exact diff:\nright %s\nwrong %s", surface, right[surface], guessed[surface])
		}
	}
}

// w34-routine/346: an interactive apply that wires the connection of a
// Postgres or Key Value the Blueprint does not manage needs the key's
// credential reads, refused before any write on every apply surface.
func TestBlueprintApplyWiresAnUnmanagedDatastoreOnlyWithItsCredentialGrant(t *testing.T) {
	srv, grants, cl, bpID := newBlueprintSecretReadsServer(t, secretBlueprintManifest)
	applyOnly := keyOf("key-apply-no-credentials")
	grants.set(applyOnly.Subject, grantOf(blueprintApplyGrants...))
	withCredentials := keyOf("key-apply-credentials")
	grants.set(withCredentials.Subject, grantOf(append(slices.Clone(blueprintApplyGrants),
		"postgres_credentials:read", "key_value_connection:read")...))

	stack := func(name, envVar string) string {
		return "services:\n  - type: web\n    name: " + name + "\n    runtime: image\n    image:\n      url: nginx:1.27\n    plan: starter\n    envVars:\n" + envVar
	}
	fromDatabase := "      - key: DB_URL\n        fromDatabase:\n          name: ext-db\n          property: connectionString\n"
	fromKeyValue := "      - key: KV_URL\n        fromService:\n          type: keyvalue\n          name: ext-kv\n          property: connectionString\n"
	appCount := func() int {
		var list appv1alpha1.AppList
		if err := cl.List(context.Background(), &list); err != nil {
			t.Fatal(err)
		}
		return len(list.Items)
	}
	for _, tc := range []struct {
		name, envVar string
		want         core.KeyAction
	}{
		{"fromDatabase", fromDatabase, core.KeyPostgresCredentials},
		{"Key Value fromService", fromKeyValue, core.KeyKeyValueConnection},
	} {
		t.Run(tc.name, func(t *testing.T) {
			manifest := stack("thief", tc.envVar)
			before := appCount()
			st, b := restAs(t, srv, applyOnly, http.MethodPost, "/v1/blueprints/deploy", `{"ownerId":"tea-a","bexYaml":`+string(mustJSON(t, manifest))+`}`)
			if !grantRefused(st, b) || !slices.Equal(restRequiredGrants(b), []string{string(tc.want)}) {
				t.Errorf("REST deploy = %d %v, want 403 naming %s", st, b, tc.want)
			}
			res := mcpCall(t, srv, applyOnly, "deploy", map[string]any{"bexYaml": manifest})
			if !res.IsError || !strings.Contains(mcpText(res), core.KeyPermissionDeniedCode) || !strings.Contains(mcpText(res), core.KeyActionName(tc.want)) {
				t.Errorf("MCP deploy = %v %q, want %s naming %q", res.IsError, mcpText(res), core.KeyPermissionDeniedCode, core.KeyActionName(tc.want))
			}
			st, b = restAs(t, srv, applyOnly, http.MethodPost, "/v1/blueprints/"+bpID+"/sync", `{"bexYaml":`+string(mustJSON(t, manifest))+`}`)
			if !grantRefused(st, b) || !slices.Equal(restRequiredGrants(b), []string{string(tc.want)}) {
				t.Errorf("REST sync = %d %v, want 403 naming %s", st, b, tc.want)
			}
			out := graphqlDo(t, srv, applyOnly, `mutation { syncBlueprint(id: "`+bpID+`", bexYaml: `+string(mustJSON(t, manifest))+`) { blueprint { id } } }`)
			if graphqlCode(out) != core.KeyPermissionDeniedCode || !slices.Equal(graphqlRequiredGrants(out), []string{string(tc.want)}) {
				t.Errorf("GQL syncBlueprint = %v, want %s naming %s", out, core.KeyPermissionDeniedCode, tc.want)
			}
			res = mcpCall(t, srv, applyOnly, "sync_blueprint", map[string]any{"id": bpID, "bexYaml": manifest})
			if !res.IsError || !strings.Contains(mcpText(res), core.KeyActionName(tc.want)) {
				t.Errorf("MCP sync_blueprint = %v %q, want a refusal naming %q", res.IsError, mcpText(res), core.KeyActionName(tc.want))
			}
			if got := appCount(); got != before {
				t.Fatalf("refused applies created services (%d -> %d)", before, got)
			}
			if b, err := srv.Apps.Blueprints.GetBlueprint(context.Background(), ids.BlueprintStorageID(bpID), "tea-a"); err != nil || b.Manifest != secretBlueprintManifest {
				t.Fatalf("refused syncs left the stored manifest %q (%v), want the file it had", b.Manifest, err)
			}
			st, b = restAs(t, srv, withCredentials, http.MethodPost, "/v1/blueprints/deploy", `{"ownerId":"tea-a","bexYaml":`+string(mustJSON(t, stack("reader-"+strings.ToLower(strings.Fields(tc.name)[0]), tc.envVar)))+`}`)
			if st != http.StatusOK {
				t.Fatalf("REST deploy with the credential grant = %d %v, want 200", st, b)
			}
		})
	}
	// A file wiring nothing it does not manage keeps the eight grants.
	if st, b := restAs(t, srv, applyOnly, http.MethodPost, "/v1/blueprints/deploy", `{"ownerId":"tea-a","bexYaml":`+string(mustJSON(t, stack("plain", "      - key: MODE\n        value: plain\n")))+`}`); st != http.StatusOK {
		t.Fatalf("REST deploy of a plain file = %d %v, want 200", st, b)
	}
}

// A file a key supplies to a sync wires a datastore its Blueprint manages into
// a service that does not read it yet only with the key's credential read, on
// every sync surface; the services that already read it keep reading it.
func TestAnInlineSyncWiresAManagedDatastoreIntoANewReaderOnlyWithItsCredentialGrant(t *testing.T) {
	const wiring = "      - key: DB_URL\n        fromDatabase:\n          name: ext-db\n          property: connectionString\n"
	srv, grants, cl, bpID := newBlueprintSecretReadsServer(t, secretBlueprintManifest+wiring)
	var list appv1alpha1.DatabaseList
	var apps appv1alpha1.AppList
	if err := cl.List(context.Background(), &list); err != nil || len(list.Items) != 1 {
		t.Fatalf("databases = %d, %v", len(list.Items), err)
	}
	if err := cl.List(context.Background(), &apps); err != nil || len(apps.Items) != 1 {
		t.Fatalf("services = %d, %v", len(apps.Items), err)
	}
	database, hello := list.Items[0], apps.Items[0]
	database.Labels[core.LabelBlueprint] = ids.BlueprintStorageID(bpID)
	hello.Spec.Env = append(hello.Spec.Env, appv1alpha1.EnvVar{Name: "DB_URL", ValueFrom: &appv1alpha1.EnvVarSource{
		SecretKeyRef: &appv1alpha1.SecretKeySelector{Name: appv1alpha1.ApplicationSecretName(database.Name), Key: "uri"}}})
	for _, obj := range []client.Object{&database, &hello} {
		if err := cl.Update(context.Background(), obj); err != nil {
			t.Fatal(err)
		}
	}
	applyOnly := keyOf("key-apply-no-credentials")
	grants.set(applyOnly.Subject, grantOf(blueprintApplyGrants...))
	want := []string{string(core.KeyPostgresCredentials)}

	manifest := secretBlueprintManifest + wiring +
		"  - type: web\n    name: report\n    runtime: image\n    image:\n      url: nginx:1.27\n    plan: starter\n    envVars:\n" + wiring
	yaml := string(mustJSON(t, manifest))
	if st, b := restAs(t, srv, applyOnly, http.MethodPost, "/v1/blueprints/"+bpID+"/sync", `{"bexYaml":`+yaml+`}`); !grantRefused(st, b) || !slices.Equal(restRequiredGrants(b), want) {
		t.Errorf("REST sync = %d %v, want 403 naming %v", st, b, want)
	}
	if out := graphqlDo(t, srv, applyOnly, `mutation { syncBlueprint(id: "`+bpID+`", bexYaml: `+yaml+`) { blueprint { id } } }`); graphqlCode(out) != core.KeyPermissionDeniedCode || !slices.Equal(graphqlRequiredGrants(out), want) {
		t.Errorf("GQL syncBlueprint = %v, want %s naming %v", out, core.KeyPermissionDeniedCode, want)
	}
	if res := mcpCall(t, srv, applyOnly, "sync_blueprint", map[string]any{"id": bpID, "bexYaml": manifest}); !res.IsError || !strings.Contains(mcpText(res), core.KeyActionName(core.KeyPostgresCredentials)) {
		t.Errorf("MCP sync_blueprint = %v %q, want a refusal naming %q", res.IsError, mcpText(res), core.KeyActionName(core.KeyPostgresCredentials))
	}
	if err := cl.List(context.Background(), &apps); err != nil || len(apps.Items) != 1 {
		t.Fatalf("the refused syncs left %d services (%v), want hello alone", len(apps.Items), err)
	}
	if st, b := restAs(t, srv, applyOnly, http.MethodPost, "/v1/blueprints/"+bpID+"/sync", `{"bexYaml":`+string(mustJSON(t, secretBlueprintManifest+wiring))+`}`); st != http.StatusCreated && st != http.StatusOK {
		t.Fatalf("REST sync of the service that reads it = %d %v, want it applied", st, b)
	}
}

// claimedBlueprintStore answers claims beside what the store holds.
type claimedBlueprintStore struct {
	*bpValidationScopeStore
	owners map[store.BlueprintResourceKey]string
}

func (s *claimedBlueprintStore) BlueprintResourceOwners(context.Context, string) (map[store.BlueprintResourceKey]string, error) {
	return maps.Clone(s.owners), nil
}

// A sync of the Blueprint's Git file wires a Postgres or Key Value that carries
// the Blueprint's label without a credential read. Its claim on the name asks
// the key for one, on every sync surface.
func TestASyncAsksForTheCredentialGrantUnlessTheDatastoreCarriesItsLabel(t *testing.T) {
	for _, tc := range []struct {
		name, wiring string
		key          store.BlueprintResourceKey
		want         core.KeyAction
	}{
		{"Postgres", "      - key: DB_URL\n        fromDatabase:\n          name: ext-db\n          property: connectionString\n",
			store.BlueprintResourceKey{Kind: store.BlueprintClaimDatabase, Name: "ext-db"}, core.KeyPostgresCredentials},
		{"Key Value", "      - key: KV_URL\n        fromService:\n          type: keyvalue\n          name: ext-kv\n          property: connectionString\n",
			store.BlueprintResourceKey{Kind: store.BlueprintClaimKeyValue, Name: "ext-kv"}, core.KeyKeyValueConnection},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv, grants, cl, bpID := newBlueprintSecretReadsServer(t, secretBlueprintManifest+tc.wiring)
			storageID := ids.BlueprintStorageID(bpID)
			srv.Apps.Blueprints = &claimedBlueprintStore{bpValidationScopeStore: srv.Apps.Blueprints.(*bpValidationScopeStore),
				owners: map[store.BlueprintResourceKey]string{tc.key: storageID}}
			applyOnly := keyOf("key-sync-no-credentials")
			grants.set(applyOnly.Subject, grantOf(blueprintApplyGrants...))
			want := []string{string(tc.want)}
			if st, b := restAs(t, srv, applyOnly, http.MethodPost, "/v1/blueprints/"+bpID+"/sync", `{}`); !grantRefused(st, b) || !slices.Equal(restRequiredGrants(b), want) {
				t.Errorf("REST sync = %d %v, want 403 naming %v", st, b, want)
			}
			if out := graphqlDo(t, srv, applyOnly, `mutation { syncBlueprint(id: "`+bpID+`") { blueprint { id } } }`); graphqlCode(out) != core.KeyPermissionDeniedCode || !slices.Equal(graphqlRequiredGrants(out), want) {
				t.Errorf("GQL syncBlueprint = %v, want %s naming %v", out, core.KeyPermissionDeniedCode, want)
			}
			if res := mcpCall(t, srv, applyOnly, "sync_blueprint", map[string]any{"id": bpID}); !res.IsError || !strings.Contains(mcpText(res), core.KeyActionName(tc.want)) {
				t.Errorf("MCP sync_blueprint = %v %q, want a refusal naming %q", res.IsError, mcpText(res), core.KeyActionName(tc.want))
			}

			var databases appv1alpha1.DatabaseList
			var keyValues appv1alpha1.KeyValueList
			if err := errors.Join(cl.List(context.Background(), &databases), cl.List(context.Background(), &keyValues)); err != nil {
				t.Fatal(err)
			}
			for _, obj := range []client.Object{&databases.Items[0], &keyValues.Items[0]} {
				obj.GetLabels()[core.LabelBlueprint] = storageID
				if err := cl.Update(context.Background(), obj); err != nil {
					t.Fatal(err)
				}
			}
			if st, b := restAs(t, srv, applyOnly, http.MethodPost, "/v1/blueprints/"+bpID+"/sync", `{}`); st != http.StatusOK && st != http.StatusCreated {
				t.Errorf("REST sync of what the Blueprint manages = %d %v, want it applied", st, b)
			}
		})
	}
}

// A Blueprint that copies an existing service's variable needs the key's
// services.env.view on every apply surface, however the file declares the
// variable, and a refusal is made before anything is written: no service, no
// Blueprint, no stored file. A new stack that shares a value it generates needs
// only the apply's own permissions.
func TestBlueprintApplyCopiesAnExistingServicesVariableOnlyWithItsReadGrant(t *testing.T) {
	image := "    runtime: image\n    image:\n      url: nginx:1.27\n    plan: starter\n    envVars:\n"
	source := func(name, declares string) string {
		return "  - type: web\n    name: " + name + "\n" + image + "      - key: API_TOKEN\n        " + declares + "\n"
	}
	consumer := func(name, from string) string {
		return "  - type: web\n    name: " + name + "\n" + image +
			"      - key: COPY\n        fromService:\n          type: web\n          name: " + from + "\n          envVarKey: API_TOKEN\n"
	}
	want := []string{string(core.KeyServicesEnv)}
	for _, declares := range []string{"generateValue: true", "sync: false"} {
		t.Run(declares, func(t *testing.T) {
			manifest := "services:\n" + source("hello", declares) + consumer("consumer", "hello")
			srv, grants, cl, bpID := newBlueprintSecretReadsServer(t, secretBlueprintManifest)
			srv.Apps.GitFetcher = &scopeCountingGitFetcher{contents: manifest, sha: strings.Repeat("d", 40)}
			blueprints := srv.Apps.Blueprints.(*bpValidationScopeStore)
			applyOnly, reader := keyOf("key-apply-only"), keyOf("key-apply-and-read")
			grants.set(applyOnly.Subject, grantOf(append(slices.Clone(blueprintApplyGrants), "git:read")...))
			grants.set(reader.Subject, grantOf(append(slices.Clone(blueprintApplyGrants), "git:read", "services_env:read_write")...))
			body := func(extra string) string { return `{` + extra + `"bexYaml":` + string(mustJSON(t, manifest)) + `}` }
			state := func() (services, stored int) {
				var list appv1alpha1.AppList
				if err := cl.List(context.Background(), &list); err != nil {
					t.Fatal(err)
				}
				return len(list.Items), len(blueprints.bps)
			}

			services, stored := state()
			rest := func(name, path, body string) {
				t.Helper()
				if st, b := restAs(t, srv, applyOnly, http.MethodPost, path, body); !grantRefused(st, b) || !slices.Equal(restRequiredGrants(b), want) {
					t.Errorf("REST %s = %d %v, want 403 naming %v", name, st, b, want)
				}
			}
			gql := func(name, mutation string) {
				t.Helper()
				if out := graphqlDo(t, srv, applyOnly, "mutation { "+mutation+" }"); graphqlCode(out) != core.KeyPermissionDeniedCode || !slices.Equal(graphqlRequiredGrants(out), want) {
					t.Errorf("GQL %s = %v, want %s naming %v", name, out, core.KeyPermissionDeniedCode, want)
				}
			}
			mcp := func(tool string, args map[string]any) {
				t.Helper()
				if res := mcpCall(t, srv, applyOnly, tool, args); !res.IsError || !strings.Contains(mcpText(res), core.KeyPermissionDeniedCode) || !strings.Contains(mcpText(res), core.KeyActionName(core.KeyServicesEnv)) {
					t.Errorf("MCP %s = %v %q, want %s naming %q", tool, res.IsError, mcpText(res), core.KeyPermissionDeniedCode, core.KeyActionName(core.KeyServicesEnv))
				}
			}
			yaml := string(mustJSON(t, manifest))
			rest("deploy", "/v1/blueprints/deploy", body(`"ownerId":"tea-a",`))
			mcp("deploy", map[string]any{"bexYaml": manifest})
			rest("sync", "/v1/blueprints/"+bpID+"/sync", body(""))
			gql("syncBlueprint", `syncBlueprint(id: "`+bpID+`", bexYaml: `+yaml+`) { blueprint { id } }`)
			mcp("sync_blueprint", map[string]any{"id": bpID, "bexYaml": manifest})
			// Each plan is made by a key that may read the variable.
			for _, approve := range []func(){
				func() { rest("approve", "/v1/blueprints/"+bpID+"/approve", `{}`) },
				func() { gql("approveBlueprint", `approveBlueprint(id: "`+bpID+`") { id }`) },
				func() { mcp("approve_blueprint", map[string]any{"blueprintId": bpID}) },
			} {
				if st, b := restAs(t, srv, reader, http.MethodPost, "/v1/blueprints/"+bpID+"/syncs", ""); st != http.StatusCreated {
					t.Fatalf("plan = %d %v, want 201", st, b)
				}
				approve()
			}
			rest("create", "/v1/blueprints", `{"ownerId":"tea-a","name":"copies","repo":"https://github.com/bex-co/copies","branch":"main"}`)
			gql("createBlueprint", `createBlueprint(ownerId: "tea-a", name: "copies", repo: "https://github.com/bex-co/copies", branch: "main") { id }`)
			if s, b := state(); s != services || b != stored {
				t.Errorf("the refused applies left %d services and %d Blueprints, want %d and %d", s, b, services, stored)
			}
			if b, err := blueprints.GetBlueprint(context.Background(), ids.BlueprintStorageID(bpID), "tea-a"); err != nil || b.Manifest != secretBlueprintManifest {
				t.Errorf("the refused syncs left the stored manifest %q (%v), want the file it had", b.Manifest, err)
			}

			if st, b := restAs(t, srv, reader, http.MethodPost, "/v1/blueprints/deploy", body(`"ownerId":"tea-a",`)); st != http.StatusOK {
				t.Errorf("REST deploy with services_env:read = %d %v, want 200", st, b)
			}
			manifest = "services:\n" + source("new-source", declares) + consumer("new-consumer", "new-source")
			if st, b := restAs(t, srv, applyOnly, http.MethodPost, "/v1/blueprints/deploy", body(`"ownerId":"tea-a",`)); st != http.StatusOK {
				t.Errorf("REST deploy of a new stack = %d %v, want 200", st, b)
			}
		})
	}
}
