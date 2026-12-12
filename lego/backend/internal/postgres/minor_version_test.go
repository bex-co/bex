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

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func TestMinorVersionReadsTheObservedEngine(t *testing.T) {
	svc, cl := newService()
	db := seedDatabaseSpec(t, cl, "dpg-minor", appv1alpha1.DatabaseSpec{Plan: "basic-256mb", Version: "17"}, false)
	db.Status.CurrentVersion = "17"
	db.Status.CurrentMinorVersion = "12"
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
	if list.Code != http.StatusOK || len(items) != 1 || items[0].Postgres["minorVersion"] != "12" {
		t.Fatalf("list: %d %s", list.Code, list.Body)
	}
	for method, body := range map[string]string{http.MethodGet: "", http.MethodPatch: `{"name":"renamed"}`} {
		w := serveREST(svc, method, "/v1/postgres/dpg-minor", body)
		got := decodeMap(t, w.Body.Bytes())
		if w.Code != http.StatusOK || got["version"] != "17" || got["minorVersion"] != "12" {
			t.Fatalf("%s: %d %s", method, w.Code, w.Body)
		}
	}
	schema, err := pgGQLSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: t.Context(),
		RequestString: `{database(id:"dpg-minor"){minorVersion}}`})
	if len(res.Errors) > 0 || res.Data.(map[string]any)["database"].(map[string]any)["minorVersion"] != "12" {
		t.Fatalf("GraphQL: %+v", res)
	}
	call, cleanup := pgMCPClient(t, svc)
	defer cleanup()
	if got := call("get_postgres", map[string]any{"postgresId": "dpg-minor"})["minorVersion"]; got != "12" {
		t.Fatalf("MCP: %v", got)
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
