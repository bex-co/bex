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

package postgres

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/graphql-go/graphql"
	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Render answers minorVersion as the full PostgreSQL version, "17.12" for a
// Postgres 17, and omits it for a suspended database; its CLI prints
// `MinorVersion: 17.12` (w6/323). The operator records the minor component
// alone, so a Postgres 19.0 reads "19.0" on REST, GraphQL and MCP.
func TestMinorVersionReadsTheObservedEngine(t *testing.T) {
	svc, cl := newService()
	db := seedDatabaseSpec(t, cl, "dpg-minor", appv1alpha1.DatabaseSpec{Plan: "basic-256mb", Version: "19"}, false)
	db.Status.CurrentVersion = "19"
	db.Status.CurrentMinorVersion = "0"
	if err := cl.Update(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	list := serveREST(svc, http.MethodGet, "/v1/postgres", "")
	var items []struct {
		Postgres map[string]any `json:"postgres"`
	}
	if err := json.Unmarshal(list.Body.Bytes(), &items); err != nil {
		t.Fatal(err)
	}
	if list.Code != http.StatusOK || len(items) != 1 || items[0].Postgres["minorVersion"] != "19.0" {
		t.Fatalf("list: %d %s", list.Code, list.Body)
	}
	for method, body := range map[string]string{http.MethodGet: "", http.MethodPatch: `{"name":"renamed"}`} {
		w := serveREST(svc, method, "/v1/postgres/dpg-minor", body)
		got := decodeMap(t, w.Body.Bytes())
		if w.Code != http.StatusOK || got["version"] != "19" || got["minorVersion"] != "19.0" {
			t.Fatalf("%s: %d %s", method, w.Code, w.Body)
		}
	}
	schema, err := pgGQLSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	gqlMinor := func() any {
		t.Helper()
		res := graphql.Do(graphql.Params{Schema: schema, Context: t.Context(),
			RequestString: `{database(id:"dpg-minor"){minorVersion}}`})
		if len(res.Errors) > 0 {
			t.Fatalf("GraphQL: %+v", res)
		}
		return res.Data.(map[string]any)["database"].(map[string]any)["minorVersion"]
	}
	if got := gqlMinor(); got != "19.0" {
		t.Fatalf("GraphQL: %v", got)
	}
	call, cleanup := pgMCPClient(t, svc)
	defer cleanup()
	if got := call("get_postgres", map[string]any{"postgresId": "dpg-minor"})["minorVersion"]; got != "19.0" {
		t.Fatalf("MCP: %v", got)
	}

	if err := cl.Get(t.Context(), client.ObjectKeyFromObject(db), db); err != nil {
		t.Fatal(err)
	}
	db.Spec.Suspended = true
	if err := cl.Update(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	w := serveREST(svc, http.MethodGet, "/v1/postgres/dpg-minor", "")
	got := decodeMap(t, w.Body.Bytes())
	if _, ok := got["minorVersion"]; w.Code != http.StatusOK || got["status"] != "suspended" || ok {
		t.Fatalf("suspended GET: %d %s", w.Code, w.Body)
	}
	if got := gqlMinor(); got != nil {
		t.Fatalf("suspended GraphQL: %v", got)
	}
	if got, ok := call("get_postgres", map[string]any{"postgresId": "dpg-minor"})["minorVersion"]; ok {
		t.Fatalf("suspended MCP: %v", got)
	}
}

func TestMinorVersionOmittedUntilObserved(t *testing.T) {
	svc, _ := newService()
	created := serveREST(svc, http.MethodPost, "/v1/postgres", `{"name":"fresh","plan":"free","version":"17"}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("create: %s", created.Body)
	}
	if _, ok := decodeMap(t, created.Body.Bytes())["minorVersion"]; ok {
		t.Fatal("create guessed a minor")
	}
	svc, source := backedUpSource(t, "basic-256mb")
	svc.Payment = &switchablePaymentGate{bound: true}
	source.Status.CurrentVersion = "17"
	source.Status.CurrentMinorVersion = "12"
	if err := svc.Client.Update(t.Context(), source); err != nil {
		t.Fatal(err)
	}
	restored := serveREST(svc, http.MethodPost, "/v1/postgres/dpg-src/recovery", `{"restoreName":"restored"}`)
	if restored.Code != http.StatusOK {
		t.Fatalf("restore: %s", restored.Body)
	}
	if _, ok := decodeMap(t, restored.Body.Bytes())["minorVersion"]; ok {
		t.Fatal("restore inherited the source's minor")
	}
}
