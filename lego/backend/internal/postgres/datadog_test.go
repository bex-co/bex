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
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/metricsstream"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w2/130: Render's datadogAPIKey and datadogSite are stored, the key never
// read back, and removed with the database.

type memDatadogStore struct {
	rows map[string]store.PostgresDatadog
}

func (m *memDatadogStore) PutPostgresDatadog(_ context.Context, in store.PostgresDatadog) error {
	m.rows[in.PostgresID] = in
	return nil
}
func (m *memDatadogStore) GetPostgresDatadog(_ context.Context, id string) (store.PostgresDatadog, bool, error) {
	r, ok := m.rows[id]
	return r, ok, nil
}
func (m *memDatadogStore) ListPostgresDatadog(context.Context, string) ([]store.PostgresDatadog, error) {
	return nil, nil
}
func (m *memDatadogStore) DeletePostgresDatadog(_ context.Context, ids ...string) error {
	for _, id := range ids {
		delete(m.rows, id)
	}
	return nil
}

type memDatadogKV map[string]map[string]string

func (k memDatadogKV) Get(_ context.Context, p string) (map[string]string, error) {
	if v, ok := k[p]; ok {
		return v, nil
	}
	return nil, core.ErrNotFound
}
func (k memDatadogKV) Put(_ context.Context, p string, d map[string]string) error {
	k[p] = d
	return nil
}
func (k memDatadogKV) Delete(_ context.Context, p string) error       { delete(k, p); return nil }
func (k memDatadogKV) List(context.Context, string) ([]string, error) { return nil, nil }

func withDatadog(svc *Service) (*memDatadogStore, memDatadogKV) {
	st := &memDatadogStore{rows: map[string]store.PostgresDatadog{}}
	kv := memDatadogKV{}
	svc.Datadog = &metricsstream.Monitors{Store: st, Secret: kv}
	return st, kv
}

const datadogTestKey = "super-secret-datadog-key"

func createdID(t *testing.T, body string) string {
	t.Helper()
	var v struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal([]byte(body), &v); err != nil || v.ID == "" {
		t.Fatalf("no id in %s: %v", body, err)
	}
	return v.ID
}

func TestPostgresDatadogRefusesWith503WhenTheStoreIsNotConfigured(t *testing.T) {
	svc, cl := newService()
	w := serveREST(svc, http.MethodPost, "/v1/postgres", `{"name":"dd","datadogAPIKey":"`+datadogTestKey+`"}`)
	if w.Code != http.StatusServiceUnavailable || strings.Contains(w.Body.String(), datadogTestKey) {
		t.Fatalf("create = %d %s", w.Code, w.Body.String())
	}
	var list appv1alpha1.DatabaseList
	if err := cl.List(context.Background(), &list); err != nil || len(list.Items) != 0 {
		t.Fatalf("a refused create left databases: %v %d", err, len(list.Items))
	}
}

func TestPostgresDatadogCreateStoresTheKeyAndNeverEchoesIt(t *testing.T) {
	svc, _ := newService()
	st, kv := withDatadog(svc)

	w := serveREST(svc, http.MethodPost, "/v1/postgres",
		`{"name":"dd","datadogAPIKey":"`+datadogTestKey+`","datadogSite":"eu1"}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", w.Code, w.Body.String())
	}
	id := createdID(t, w.Body.String())
	if strings.Contains(strings.ToLower(w.Body.String()), "datadog") || strings.Contains(w.Body.String(), datadogTestKey) {
		t.Fatalf("create answer carries the monitoring: %s", w.Body.String())
	}
	if row := st.rows[id]; row.Site != "EU1" {
		t.Fatalf("stored site = %+v", row)
	}
	if kv[metricsstream.PostgresSecretPath("", id)][metricsstream.SecretKey] != datadogTestKey {
		t.Fatalf("the key is not in the secret store: %v", kv)
	}
	if got := serveREST(svc, http.MethodGet, "/v1/postgres/"+id, ""); strings.Contains(got.Body.String(), datadogTestKey) || strings.Contains(strings.ToLower(got.Body.String()), "datadog") {
		t.Fatalf("a read echoes the monitoring: %s", got.Body.String())
	}

	// Deleting the database removes its key and site.
	if d := serveREST(svc, http.MethodDelete, "/v1/postgres/"+id, ""); d.Code/100 != 2 {
		t.Fatalf("delete = %d %s", d.Code, d.Body.String())
	}
	if len(st.rows) != 0 || len(kv) != 0 {
		t.Fatalf("delete left rows %v, secrets %v", st.rows, kv)
	}
}

func TestPostgresDatadogCreateRefusals(t *testing.T) {
	svc, cl := newService()
	withDatadog(svc)
	for body, want := range map[string]string{
		`{"name":"a","datadogSite":"US1"}`:                      "POSTGRES_DATADOG_KEY_REQUIRED",
		`{"name":"b","datadogAPIKey":"k","datadogSite":"moon"}`: "POSTGRES_DATADOG_SITE_UNKNOWN",
	} {
		w := serveREST(svc, http.MethodPost, "/v1/postgres", body)
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), want) {
			t.Errorf("%s = %d %s, want 400 %s", body, w.Code, w.Body.String(), want)
		}
	}
	var list appv1alpha1.DatabaseList
	if err := cl.List(context.Background(), &list); err != nil || len(list.Items) != 0 {
		t.Fatalf("a refused create left databases: %v %d", err, len(list.Items))
	}
}

func TestPostgresDatadogPatchSetsMovesAndRemoves(t *testing.T) {
	svc, cl := newService()
	st, kv := withDatadog(svc)
	seedDatabase(t, cl, "dpg-dd")
	path := metricsstream.PostgresSecretPath("", "dpg-dd")

	// A site alone on an unmonitored database has no key to move.
	if w := serveREST(svc, http.MethodPatch, "/v1/postgres/dpg-dd", `{"datadogSite":"US3"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("site alone = %d %s", w.Code, w.Body.String())
	}
	before := getDatabase(t, cl, "dpg-dd")
	w := serveREST(svc, http.MethodPatch, "/v1/postgres/dpg-dd", `{"datadogAPIKey":"`+datadogTestKey+`"}`)
	if w.Code != http.StatusOK || strings.Contains(w.Body.String(), datadogTestKey) {
		t.Fatalf("set = %d %s", w.Code, w.Body.String())
	}
	if st.rows["dpg-dd"].Site != "US1" || kv[path][metricsstream.SecretKey] != datadogTestKey {
		t.Fatalf("after set: %+v %v", st.rows, kv)
	}
	if after := getDatabase(t, cl, "dpg-dd"); after.ResourceVersion != before.ResourceVersion {
		t.Fatal("a monitoring change rewrote the Database CR")
	}
	if w := serveREST(svc, http.MethodPatch, "/v1/postgres/dpg-dd", `{"datadogSite":"US5"}`); w.Code != http.StatusOK {
		t.Fatalf("site move = %d %s", w.Code, w.Body.String())
	}
	if st.rows["dpg-dd"].Site != "US5" || kv[path][metricsstream.SecretKey] != datadogTestKey {
		t.Fatalf("after move: %+v %v", st.rows, kv)
	}
	// A dry run changes nothing.
	if w := serveREST(svc, http.MethodPatch, "/v1/postgres/dpg-dd", `{"datadogAPIKey":"","dryRun":true}`); w.Code != http.StatusOK || len(st.rows) != 1 {
		t.Fatalf("dry run = %d %s rows=%v", w.Code, w.Body.String(), st.rows)
	}
	// Render: "Pass empty string to remove".
	if w := serveREST(svc, http.MethodPatch, "/v1/postgres/dpg-dd", `{"datadogAPIKey":""}`); w.Code != http.StatusOK {
		t.Fatalf("remove = %d %s", w.Code, w.Body.String())
	}
	if len(st.rows) != 0 || len(kv) != 0 {
		t.Fatalf("after remove: %v %v", st.rows, kv)
	}
}

func TestPostgresDatadogGraphQLSetsAndReadsTheSiteNeverTheKey(t *testing.T) {
	svc, cl := newService()
	withDatadog(svc)
	seedDatabase(t, cl, "dpg-dd")
	schema, err := pgGQLSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	do := func(q string) *graphql.Result {
		return graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: q})
	}
	if r := do(`mutation { updateDatabaseDatadogAPIKey(id:"dpg-dd", datadogAPIKey:"` + datadogTestKey + `", datadogSite:"EU1") { id datadogSite } }`); len(r.Errors) != 0 {
		t.Fatalf("update: %v", r.Errors)
	}
	r := do(`{ database(id:"dpg-dd") { datadogSite } }`)
	if len(r.Errors) != 0 {
		t.Fatalf("read: %v", r.Errors)
	}
	out, _ := json.Marshal(r.Data)
	if !strings.Contains(string(out), `"datadogSite":"EU1"`) || strings.Contains(string(out), datadogTestKey) {
		t.Fatalf("read = %s", out)
	}
	if r := do(`mutation { updateDatabaseDatadogAPIKey(id:"dpg-dd", datadogAPIKey:"") { datadogSite } }`); len(r.Errors) != 0 {
		t.Fatalf("remove: %v", r.Errors)
	}
	out, _ = json.Marshal(do(`{ database(id:"dpg-dd") { datadogSite } }`).Data)
	if !strings.Contains(string(out), `"datadogSite":null`) {
		t.Fatalf("after remove = %s", out)
	}
	if r := do(`mutation { createDatabase(name:"gq", plan:"basic-256mb", datadogAPIKey:"k", datadogSite:"US3") { id datadogSite } }`); len(r.Errors) != 0 {
		t.Fatalf("create: %v", r.Errors)
	}
}

func TestPostgresDatadogRecoveryCopiesTheSourceUnlessToldNotTo(t *testing.T) {
	for _, c := range []struct {
		name, body string
		wantKey    string
		wantSite   string // "" means no monitoring on the recovery
	}{
		{"copied", `{"restoreName":"r1"}`, datadogTestKey, "US3"},
		{"own key, source site", `{"restoreName":"r2","datadogApiKey":"other"}`, "other", "US3"},
		{"own key and site", `{"restoreName":"r3","datadogApiKey":"other","datadogSite":"EU1"}`, "other", "EU1"},
		{"copy stopped", `{"restoreName":"r4","datadogApiKey":""}`, "", ""},
		{"site only, key copied", `{"restoreName":"r5","datadogSite":"US5"}`, datadogTestKey, "US5"},
	} {
		t.Run(c.name, func(t *testing.T) {
			svc, _ := backedUpSource(t, "basic-256mb")
			st, kv := withDatadog(svc)
			if err := svc.Datadog.Set(context.Background(), "tea-a", "dpg-src", ptr(datadogTestKey), ptr("US3")); err != nil {
				t.Fatal(err)
			}
			w := serveREST(svc, http.MethodPost, "/v1/postgres/dpg-src/recovery", c.body)
			if w.Code != http.StatusOK {
				t.Fatalf("recovery = %d %s", w.Code, w.Body.String())
			}
			id := createdID(t, w.Body.String())
			if strings.Contains(w.Body.String(), datadogTestKey) {
				t.Fatalf("recovery echoes the key: %s", w.Body.String())
			}
			row, monitored := st.rows[id]
			if c.wantSite == "" {
				if monitored || kv[metricsstream.PostgresSecretPath("tea-a", id)] != nil {
					t.Fatalf("recovery was monitored: %+v", row)
				}
				return
			}
			if row.Site != c.wantSite || kv[metricsstream.PostgresSecretPath("tea-a", id)][metricsstream.SecretKey] != c.wantKey {
				t.Fatalf("recovery monitoring = %+v key %q", row, kv[metricsstream.PostgresSecretPath("tea-a", id)][metricsstream.SecretKey])
			}
		})
	}
}

func ptr[T any](v T) *T { return &v }
