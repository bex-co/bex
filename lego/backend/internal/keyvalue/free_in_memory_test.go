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

package keyvalue

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w4/m726: Render's Free Key Value is in memory, 25 MB with no disk
// (render.com/docs/free). A new Free store reads persistenceMode off and
// refuses a durable mode or a disk; its upgrade takes the paid default
// persistence; a Free store created before w4/m726, which has a volume,
// keeps its own.

// inMemoryFreeStore is a Free store as the operator leaves one created since
// w4/m726: no allocation recorded, persistence off.
func inMemoryFreeStore(name string) *appv1alpha1.KeyValue {
	return &appv1alpha1.KeyValue{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
		Spec:       appv1alpha1.KeyValueSpec{Name: name, Plan: "free", PersistenceMode: appv1alpha1.KeyValuePersistenceOff},
		Status:     appv1alpha1.KeyValueStatus{Phase: appv1alpha1.KVPhaseReady, TLSRuntimeSwitch: true},
	}
}

// olderFreeStore is a Free store created before w4/m726: it has a volume,
// which its status allocation records, and journal + snapshot persistence.
func olderFreeStore(name string) *appv1alpha1.KeyValue {
	kv := inMemoryFreeStore(name)
	kv.Spec.PersistenceMode = "journal-snapshot"
	kv.Status.AllocatedStorageGB = 1
	return kv
}

func requireFreeInMemoryRefusal(t *testing.T, err error, field string) {
	t.Helper()
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != freeInMemoryCode || coded.Params["field"] != field {
		t.Fatalf("err = %v, want %s naming %s", err, freeInMemoryCode, field)
	}
	if !strings.Contains(err.Error(), "paid plan") {
		t.Fatalf("err = %v, want the paid-plan remedy", err)
	}
}

func TestSettleFreeSpec(t *testing.T) {
	older := olderFreeStore("red-older")
	memory := inMemoryFreeStore("red-memory")
	for _, tc := range []struct {
		name      string
		live      *appv1alpha1.KeyValue
		next      appv1alpha1.KeyValueSpec
		declared  bool
		wantMode  string
		wantField string
	}{
		{"a new Free store with no mode is off", nil, appv1alpha1.KeyValueSpec{Plan: "free"}, false, "off", ""},
		{"a new store on the default plan is off", nil, appv1alpha1.KeyValueSpec{}, false, "off", ""},
		{"a new Free store may say off", nil, appv1alpha1.KeyValueSpec{Plan: "free", PersistenceMode: "off"}, true, "off", ""},
		{"a new Free store refuses journal + snapshot", nil, appv1alpha1.KeyValueSpec{Plan: "free", PersistenceMode: "journal-snapshot"}, true, "", "persistenceMode"},
		{"a new Free store refuses snapshot", nil, appv1alpha1.KeyValueSpec{PersistenceMode: "snapshot"}, true, "", "persistenceMode"},
		{"a new Free store refuses a disk", nil, appv1alpha1.KeyValueSpec{Plan: "free", StorageGB: 5}, false, "", "storageGB"},
		{"a new paid store keeps its default", nil, appv1alpha1.KeyValueSpec{Plan: "starter"}, false, "", ""},
		{"a new paid store keeps its mode", nil, appv1alpha1.KeyValueSpec{Plan: "starter", PersistenceMode: "snapshot", StorageGB: 5}, true, "snapshot", ""},
		{"an in-memory store refuses a durable mode", memory, appv1alpha1.KeyValueSpec{Plan: "free", PersistenceMode: "snapshot"}, true, "", "persistenceMode"},
		{"an in-memory store's rename leaves it alone", memory, appv1alpha1.KeyValueSpec{Name: "x", Plan: "free", PersistenceMode: "off"}, false, "off", ""},
		{"an in-memory store's upgrade takes journal + snapshot", memory, appv1alpha1.KeyValueSpec{Plan: "starter", PersistenceMode: "off"}, false, "journal-snapshot", ""},
		{"an in-memory store's upgrade keeps a mode it names", memory, appv1alpha1.KeyValueSpec{Plan: "standard", PersistenceMode: "off"}, true, "off", ""},
		{"an older Free store keeps a durable mode", older, appv1alpha1.KeyValueSpec{Plan: "free", PersistenceMode: "snapshot"}, true, "snapshot", ""},
		{"an older Free store's upgrade keeps its mode", older, appv1alpha1.KeyValueSpec{Plan: "starter", PersistenceMode: "journal-snapshot"}, false, "journal-snapshot", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			next := tc.next
			err := SettleFreeSpec(tc.live, &next, tc.declared)
			if tc.wantField != "" {
				requireFreeInMemoryRefusal(t, err, tc.wantField)
				return
			}
			if err != nil || next.PersistenceMode != tc.wantMode {
				t.Fatalf("mode = %q, err = %v; want %q", next.PersistenceMode, err, tc.wantMode)
			}
		})
	}
}

// A new Free store reads off on REST, and a durable mode is refused before
// anything is written, the dry run included.
func TestRESTFreeKeyValueCreateIsInMemory(t *testing.T) {
	svc, cl := newService()
	w := serveREST(svc, http.MethodPost, "/v1/key-value", `{"ownerId":"tea-test","name":"free-cache","plan":"free"}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("create => %d: %s", w.Code, w.Body.String())
	}
	var created renderKeyValue
	_ = json.Unmarshal(w.Body.Bytes(), &created)
	if created.Options.PersistenceMode != "off" || !created.InMemory {
		t.Fatalf("view = %+v, want persistenceMode off and inMemory", created)
	}
	if got := kvSpec(t, cl, created.ID).PersistenceMode; got != "off" {
		t.Fatalf("spec persistenceMode = %q, want off", got)
	}
	for _, body := range []string{
		`{"ownerId":"tea-test","name":"durable","plan":"free","persistenceMode":"journal_snapshot"}`,
		`{"ownerId":"tea-test","name":"durable","persistenceMode":"snapshot"}`,
	} {
		for _, path := range []string{"/v1/key-value", "/v1/key-value?dryRun=true"} {
			w := serveREST(svc, http.MethodPost, path, body)
			if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), freeInMemoryCode) || !strings.Contains(w.Body.String(), `"field":"persistenceMode"`) {
				t.Fatalf("POST %s %s => %d %s, want 400 %s on persistenceMode", path, body, w.Code, w.Body.String(), freeInMemoryCode)
			}
		}
	}
	if got := countKeyValues(t, cl); got != 1 {
		t.Fatalf("stores = %d, want only the in-memory one", got)
	}
	// A paid store keeps Render's paid default.
	if w := serveREST(svc, http.MethodPost, "/v1/key-value", `{"ownerId":"tea-test","name":"paid","plan":"starter","persistenceMode":"snapshot"}`); w.Code != http.StatusCreated {
		t.Fatalf("paid create => %d: %s", w.Code, w.Body.String())
	}
}

// The eviction policy stays the store's own on Free: Render's create form
// disables only Persistence Mode, and its Info page edits the policy of a
// store with no disk (w4/765, its dashboard bundle read 2026-12-01). An
// in-memory Free store takes any policy at create and update.
func TestInMemoryFreeKeyValueTakesAnyMaxmemoryPolicy(t *testing.T) {
	svc, cl := newService()
	w := serveREST(svc, http.MethodPost, "/v1/key-value", `{"ownerId":"tea-test","name":"free-queue","plan":"free","maxmemoryPolicy":"noeviction"}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("create => %d: %s", w.Code, w.Body.String())
	}
	var created renderKeyValue
	_ = json.Unmarshal(w.Body.Bytes(), &created)
	if created.Options.MaxmemoryPolicy != "noeviction" || !created.InMemory {
		t.Fatalf("view = %+v, want noeviction on an in-memory store", created)
	}
	if got := kvSpec(t, cl, created.ID).MaxmemoryPolicy; got != "noeviction" {
		t.Fatalf("spec maxmemoryPolicy = %q, want noeviction", got)
	}

	svc, cl = newService(inMemoryFreeStore("red-mem-policy"))
	w = serveREST(svc, http.MethodPatch, "/v1/key-value/red-mem-policy", `{"maxmemoryPolicy":"volatile_ttl"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("PATCH => %d: %s", w.Code, w.Body.String())
	}
	if spec := kvSpec(t, cl, "red-mem-policy"); spec.MaxmemoryPolicy != "volatile-ttl" || spec.Plan != "free" || spec.PersistenceMode != "off" {
		t.Fatalf("spec = %+v, want a Free store with volatile-ttl and persistence off", spec)
	}
}

// A Free store whose server persists nothing reads off whatever a
// hand-written spec says: the CRD defaults persistenceMode to
// journal-snapshot, and the operator runs an in-memory store without it.
func TestInMemoryFreeKeyValueReadsOffWhateverItsSpecSays(t *testing.T) {
	kv := inMemoryFreeStore("red-kubectl")
	kv.Spec.PersistenceMode = "journal-snapshot"
	svc, _ := newService(kv)
	w := serveREST(svc, http.MethodGet, "/v1/key-value/red-kubectl", "")
	var view renderKeyValue
	_ = json.Unmarshal(w.Body.Bytes(), &view)
	if w.Code != http.StatusOK || view.Options.PersistenceMode != "off" || !view.InMemory {
		t.Fatalf("GET => %d %+v, want persistenceMode off and inMemory", w.Code, view)
	}
	older := olderFreeStore("red-older-view")
	if got := kvView(older); got.PersistenceMode != "journal_snapshot" || got.InMemory {
		t.Fatalf("older Free store view = %q, inMemory %v; want its own journal_snapshot", got.PersistenceMode, got.InMemory)
	}
}

// GraphQL and MCP create refuse the same, and a disk size on Free too.
func TestGraphQLAndMCPFreeKeyValueCreateRefuseDurability(t *testing.T) {
	svc, _ := newService()
	schema, err := kvGQLSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	gql := func(q string) *graphql.Result {
		return graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: q})
	}
	if res := gql(`mutation { createKeyValue(name:"g-free", plan:"free") { id persistenceMode inMemory } }`); len(res.Errors) > 0 {
		t.Fatalf("free create: %v", res.Errors)
	} else if obj := res.Data.(map[string]any)["createKeyValue"].(map[string]any); obj["persistenceMode"] != "off" || obj["inMemory"] != true {
		t.Fatalf("free view = %v, want off and inMemory", obj)
	}
	for _, q := range []string{
		`mutation { createKeyValue(name:"g-durable", plan:"free", persistenceMode:"journal_snapshot") { id } }`,
		`mutation { createKeyValue(name:"g-disk", plan:"free", storageGB:5) { id } }`,
	} {
		if res := gql(q); len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, "Free Key Value instances have no") {
			t.Fatalf("%s => %v, want the in-memory refusal", q, res.Errors)
		}
	}

	// A workspace holds one Free store, so MCP's run on a workspace of its own.
	mcpSvc, _ := newService()
	ctx := context.Background()
	cs := kvMCPSession(t, mcpSvc)
	defer func() { _ = cs.Close() }()
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "create_key_value", Arguments: map[string]any{"name": "m-durable", "plan": "free", "persistenceMode": "snapshot"}})
	if err != nil || !res.IsError {
		t.Fatalf("MCP durable free create: err=%v isError=%v, want a refusal", err, res != nil && res.IsError)
	}
	res, err = cs.CallTool(ctx, &mcp.CallToolParams{Name: "create_key_value", Arguments: map[string]any{"name": "m-free", "plan": "free"}})
	if err != nil || res.IsError {
		t.Fatalf("MCP free create: err=%v isError=%v", err, res != nil && res.IsError)
	}
	raw, _ := json.Marshal(res.StructuredContent)
	if !strings.Contains(string(raw), `"persistenceMode":"off"`) || !strings.Contains(string(raw), `"inMemory":true`) {
		t.Fatalf("MCP free view = %s, want persistenceMode off and inMemory", raw)
	}
}

// PATCH on an in-memory store refuses a durable mode; its upgrade carries the
// paid default unless the patch names a mode, and the GraphQL plan mutation
// does the same. An older Free store keeps its own persistence throughout.
func TestFreeKeyValueUpdateIsInMemoryUntilItUpgrades(t *testing.T) {
	svc, cl := newService(inMemoryFreeStore("red-mem"), inMemoryFreeStore("red-mem-off"), inMemoryFreeStore("red-mem-gql"), olderFreeStore("red-old"))
	ctx := context.Background()
	durable := "journal_snapshot"
	if _, err := svc.UpdateKeyValue(ctx, "red-mem", KeyValuePatch{PersistenceMode: &durable}); err == nil {
		t.Fatal("a durable mode on an in-memory store was accepted")
	} else {
		requireFreeInMemoryRefusal(t, err, "persistenceMode")
	}
	if _, err := svc.UpdateKeyValueDryRun(ctx, "red-mem", KeyValuePatch{PersistenceMode: &durable}); err == nil {
		t.Fatal("the dry run accepted a durable mode on an in-memory store")
	}
	if w := serveREST(svc, http.MethodPatch, "/v1/key-value/red-mem", `{"persistenceMode":"snapshot"}`); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), freeInMemoryCode) {
		t.Fatalf("REST durable PATCH => %d %s, want 400 %s", w.Code, w.Body.String(), freeInMemoryCode)
	}

	starter := "starter"
	view, err := svc.UpdateKeyValue(ctx, "red-mem", KeyValuePatch{Plan: &starter})
	if err != nil {
		t.Fatalf("upgrade: %v", err)
	}
	if spec := kvSpec(t, cl, "red-mem"); spec.Plan != "starter" || spec.PersistenceMode != "journal-snapshot" || view.PersistenceMode != "journal_snapshot" {
		t.Fatalf("upgraded spec = %+v, view %q; want starter with journal + snapshot", spec, view.PersistenceMode)
	}
	off := "off"
	if _, err := svc.UpdateKeyValue(ctx, "red-mem-off", KeyValuePatch{Plan: &starter, PersistenceMode: &off}); err != nil {
		t.Fatalf("upgrade naming off: %v", err)
	}
	if spec := kvSpec(t, cl, "red-mem-off"); spec.Plan != "starter" || spec.PersistenceMode != "off" {
		t.Fatalf("upgrade naming off = %+v, want starter with off", spec)
	}
	if _, err := svc.SetPlan(ctx, "red-mem-gql", "256mb"); err != nil {
		t.Fatalf("SetPlan: %v", err)
	}
	if spec := kvSpec(t, cl, "red-mem-gql"); spec.Plan != "starter" || spec.PersistenceMode != "journal-snapshot" {
		t.Fatalf("SetPlan upgrade = %+v, want starter with journal + snapshot", spec)
	}

	snapshot := "snapshot"
	if _, err := svc.UpdateKeyValue(ctx, "red-old", KeyValuePatch{PersistenceMode: &snapshot}); err != nil {
		t.Fatalf("an older Free store refused a durable mode: %v", err)
	}
	if _, err := svc.SetPlan(ctx, "red-old", "starter"); err != nil {
		t.Fatalf("older SetPlan: %v", err)
	}
	if spec := kvSpec(t, cl, "red-old"); spec.Plan != "starter" || spec.PersistenceMode != "snapshot" {
		t.Fatalf("older store = %+v, want starter keeping snapshot", spec)
	}
}
