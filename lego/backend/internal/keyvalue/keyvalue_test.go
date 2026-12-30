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
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	corev1 "k8s.io/api/core/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/pricing"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func newService(objs ...client.Object) (*Service, client.Client) {
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(objs...).Build()
	return &Service{Base: &core.Base{Client: cl, Namespace: "default"}}, cl
}

// mintedKVID reports whether id is a freshly minted opaque key-value id
// (id.New(id.KeyValue) => "red-<20-char xid>"), the metadata.name a create now
// mints in place of the user-chosen display name (the postgres dpg- split).
func mintedKVID(id string) bool {
	return strings.HasPrefix(id, "red-") && len(id) == len("red-")+20
}

func TestKeyValueViewReportsDeletingWhileFinalizerHoldsResource(t *testing.T) {
	now := metav1.Now()
	kv := &appv1alpha1.KeyValue{
		ObjectMeta: metav1.ObjectMeta{Name: "red-delete", DeletionTimestamp: &now},
		Status:     appv1alpha1.KeyValueStatus{Phase: appv1alpha1.KVPhaseReady},
	}
	if got := kvView(kv).Status; got != "deleting" {
		t.Fatalf("deleting KeyValue status = %q, want deleting", got)
	}
}

func TestKeyValueViewReportsEffectiveDefaultVersion(t *testing.T) {
	defaultVersion := kvView(&appv1alpha1.KeyValue{
		Spec: appv1alpha1.KeyValueSpec{Version: ""},
	}).Version
	if defaultVersion != appv1alpha1.DefaultKeyValueVersion {
		t.Fatalf("empty KeyValue version = %q, want %q", defaultVersion, appv1alpha1.DefaultKeyValueVersion)
	}

	explicitVersion := kvView(&appv1alpha1.KeyValue{
		Spec: appv1alpha1.KeyValueSpec{Version: "7"},
	}).Version
	if explicitVersion != "7" {
		t.Fatalf("explicit KeyValue version = %q, want 7", explicitVersion)
	}
}

func serveREST(svc *Service, method, path, body string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, path, nil)
	} else {
		r = httptest.NewRequest(method, path, strings.NewReader(body))
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, r.WithContext(ctxAs("user-a")))
	return rec
}

// seedKeyValue adds a Ready public KeyValue + its operator-style credentials
// Secret (the keys the reconciler writes: username/password/host/port/uri, plus
// externalUri when public).
func seedKeyValue(t *testing.T, cl client.Client, name string) {
	t.Helper()
	kv := &appv1alpha1.KeyValue{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
		Spec:       appv1alpha1.KeyValueSpec{Plan: "free", Public: true},
		// A Free store with a volume, as every one created before w4/m726
		// has (its persistence is its own); an in-memory one is seeded by
		// free_in_memory_test.go.
		Status: appv1alpha1.KeyValueStatus{
			Phase: appv1alpha1.KVPhaseReady, Host: name + ".default.svc", Port: 6379,
			SecretName: name, ExternalHost: name + ".kv.bex.co", TLSListener: true,
			AllocatedStorageGB: 1,
		},
	}
	sec := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
		Data: map[string][]byte{
			"username":    []byte("default"),
			"password":    []byte("s3cret"),
			"host":        []byte(name + ".default.svc"),
			"port":        []byte("6379"),
			"uri":         []byte("redis://default:s3cret@" + name + ".default.svc:6379"),
			"externalUri": []byte("rediss://default:s3cret@" + name + ".kv.bex.co:6379"),
		},
	}
	if err := cl.Create(context.Background(), kv); err != nil {
		t.Fatalf("seed kv: %v", err)
	}
	if err := cl.Create(context.Background(), sec); err != nil {
		t.Fatalf("seed secret: %v", err)
	}
}

func TestRESTKeyValueCRUD(t *testing.T) {
	svc, cl := newService()
	svc.Workspace = fakeWorkspace{"user-a": "tea-a"}
	svc.Environments = &fixedCreateEnvironment{assignment: core.EnvironmentAssignment{ID: "env-staging", ProjectID: "prj-platform", WorkspaceID: "tea-a"}}

	// create — Render: 201.
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/key-value", strings.NewReader(`{"ownerId":"tea-a","name":"cache-1","plan":"starter","public":true,"environmentId":"env-staging"}`))
	mux.ServeHTTP(w, req.WithContext(ctxAs("user-a")))
	if w.Code != 201 {
		t.Fatalf("create => 201, got %d: %s", w.Code, w.Body.String())
	}
	var kv KeyValueView
	_ = json.Unmarshal(w.Body.Bytes(), &kv)
	// Identity split (w9/m6): metadata.name is now a minted red- id; the
	// user-chosen name is the display name.
	if !mintedKVID(kv.ID) || kv.Name != "cache-1" || kv.Plan != "starter" || !kv.Public || kv.ProjectID != "prj-platform" || kv.EnvironmentID != "env-staging" {
		t.Fatalf("view wrong: %+v", kv)
	}
	if kv.Suspended != core.RenderNotSuspended {
		t.Errorf("fresh store should be not_suspended, got %q", kv.Suspended)
	}
	var got appv1alpha1.KeyValue
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "tea-a", Name: kv.ID}, &got); err != nil {
		t.Fatalf("kv CR not created: %v", err)
	}
	if got.Spec.Name != "cache-1" {
		t.Fatalf("spec.name = %q, want cache-1", got.Spec.Name)
	}
	if got.Labels[core.LabelProject] != "prj-platform" || got.Labels[core.LabelEnvironment] != "env-staging" {
		t.Fatalf("kv environment labels = %v", got.Labels)
	}

	var list []KeyValueView
	_ = json.Unmarshal(serveREST(svc, "GET", "/v1/key-value", "").Body.Bytes(), &list)
	if len(list) != 1 {
		t.Fatalf("list => 1, got %d", len(list))
	}
	if serveREST(svc, "GET", "/v1/key-value/"+kv.ID, "").Code != 200 {
		t.Fatal("get failed")
	}
	if serveREST(svc, "GET", "/v1/key-value/nope", "").Code != 404 {
		t.Error("unknown => 404")
	}
	if serveREST(svc, "DELETE", "/v1/key-value/"+kv.ID, "").Code != 204 {
		t.Error("delete => 204")
	}
	if serveREST(svc, "GET", "/v1/key-value/"+kv.ID, "").Code != 404 {
		t.Error("deleted store should be gone")
	}
}

func TestRESTKeyValuePublicIntentFollowsExternalAllowList(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		wantPublic bool
	}{
		{"omitted allowlist stays private", `{"ownerId":"tea-test","name":"kv-private"}`, false},
		{"CLI allowlist enables public", `{"ownerId":"tea-test","name":"kv-cli","ipAllowList":[{"cidrBlock":"203.0.113.7/32"}]}`, true},
		{"empty allowlist stays private", `{"ownerId":"tea-test","name":"kv-empty","ipAllowList":[]}`, false},
		{"explicit private wins", `{"ownerId":"tea-test","name":"kv-explicit-private","public":false,"ipAllowList":[{"cidrBlock":"203.0.113.7/32"}]}`, false},
		{"explicit public remains available", `{"ownerId":"tea-test","name":"kv-explicit-public","public":true}`, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, _ := newService()
			w := serveREST(svc, http.MethodPost, "/v1/key-value", tt.body)
			if w.Code != http.StatusCreated {
				t.Fatalf("create = %d: %s", w.Code, w.Body.String())
			}
			var kv KeyValueView
			if err := json.Unmarshal(w.Body.Bytes(), &kv); err != nil {
				t.Fatal(err)
			}
			if kv.Public != tt.wantPublic {
				t.Fatalf("public = %v, want %v", kv.Public, tt.wantPublic)
			}
		})
	}

	// Shared bex-native verbs used by GraphQL/MCP/Blueprint adapters remain
	// private by omission.
	svc, _ := newService()
	kv, err := svc.CreateKeyValue(context.Background(), CreateKeyValueRequest{Name: "shared-default"})
	if err != nil {
		t.Fatal(err)
	}
	if kv.Public {
		t.Fatal("shared CreateKeyValue omission became public")
	}
}

func TestKeyValueListPaginationAcrossRESTAndGraphQL(t *testing.T) {
	svc, cl := newService()
	for i := 22; i >= 0; i-- { // deliberately seed opposite cursor order
		seedKeyValue(t, cl, fmt.Sprintf("kv-%02d", i))
	}

	ctx := context.Background()
	all, err := svc.ListKeyValues(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	// Render pages by default: omitted params are the first page of 20 in the
	// stable id order every page continues (w8/191), not the whole list.
	slices.SortFunc(all, func(a, b KeyValueView) int { return strings.Compare(a.ID, b.ID) })
	wantBody, _ := json.Marshal(svc.toKeyValueList(ctx, keyValueDialect, all[:core.DefaultPageLimit]))
	wantBody = append(wantBody, '\n')
	omitted := serveREST(svc, http.MethodGet, "/v1/key-value", "")
	if !bytes.Equal(omitted.Body.Bytes(), wantBody) {
		t.Fatalf("omitted params are not the first default page\ngot:  %.400s\nwant: %.400s", omitted.Body.Bytes(), wantBody)
	}

	var walked []string
	cursor := ""
	var firstREST []string
	for {
		path := "/v1/key-value?limit=7"
		if cursor != "" {
			path += "&cursor=" + cursor
		}
		var page []keyValueWithCursor
		if err := json.Unmarshal(serveREST(svc, http.MethodGet, path, "").Body.Bytes(), &page); err != nil {
			t.Fatalf("decode %s: %v", path, err)
		}
		if len(page) == 0 {
			break
		}
		ids := make([]string, 0, len(page))
		for _, item := range page {
			if item.Cursor != item.KeyValue.ID {
				t.Fatalf("cursor %q != key-value id %q", item.Cursor, item.KeyValue.ID)
			}
			ids = append(ids, item.KeyValue.ID)
		}
		if firstREST == nil {
			firstREST = slices.Clone(ids)
		}
		walked = append(walked, ids...)
		cursor = page[len(page)-1].Cursor
	}
	wantIDs := make([]string, 23)
	for i := range wantIDs {
		wantIDs[i] = fmt.Sprintf("kv-%02d", i)
	}
	if !slices.Equal(walked, wantIDs) {
		t.Fatalf("REST page walk = %v, want every id once in %v", walked, wantIDs)
	}
	var pastEnd []keyValueWithCursor
	_ = json.Unmarshal(serveREST(svc, http.MethodGet, "/v1/key-value?limit=7&cursor=does-not-exist", "").Body.Bytes(), &pastEnd)
	if len(pastEnd) != 0 {
		t.Fatalf("unknown REST cursor = %v, want empty page", pastEnd)
	}

	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	gqlIDs := func(query string) []string {
		t.Helper()
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: query})
		if len(res.Errors) > 0 {
			t.Fatalf("GraphQL %s: %v", query, res.Errors)
		}
		raw := res.Data.(map[string]any)["keyValues"].([]any)
		ids := make([]string, 0, len(raw))
		for _, item := range raw {
			ids = append(ids, item.(map[string]any)["id"].(string))
		}
		return ids
	}
	if got := gqlIDs(`{ keyValues { id } }`); len(got) != len(wantIDs) {
		t.Fatalf("omitted GraphQL args returned %d items, want full %d", len(got), len(wantIDs))
	}
	firstGQL := gqlIDs(`{ keyValues(limit: 7) { id } }`)
	if !slices.Equal(firstGQL, firstREST) {
		t.Fatalf("first REST/GQL pages drift: REST=%v GQL=%v", firstREST, firstGQL)
	}
	if got := gqlIDs(`{ keyValues(cursor: "kv-06", limit: 7) { id } }`); !slices.Equal(got, wantIDs[7:14]) {
		t.Fatalf("second GraphQL page = %v, want %v", got, wantIDs[7:14])
	}
	// A deleted instance's id pages as the empty tail; a cursor that names
	// no instance and is no id of one the list could not have issued (w6/392).
	if got := gqlIDs(`{ keyValues(cursor: "red-d0000000000000000000", limit: 7) { id } }`); len(got) != 0 {
		t.Fatalf("a deleted instance's GraphQL cursor = %v, want empty page", got)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: `{ keyValues(cursor: "does-not-exist", limit: 7) { id } }`})
	if len(res.Errors) != 1 || res.Errors[0].Message != `invalid cursor: "does-not-exist"` {
		t.Fatalf("unknown GraphQL cursor = %v, want invalid cursor", res.Errors)
	}
}

func TestRESTKeyValueCreateValidation(t *testing.T) {
	svc, _ := newService()
	// unknown plan => 400 (not silently accepted).
	if w := serveREST(svc, "POST", "/v1/key-value", `{"ownerId":"tea-test","name":"x","plan":"basic-1gb"}`); w.Code != 400 {
		t.Errorf("unknown plan => 400, got %d: %s", w.Code, w.Body.String())
	}
	// empty name => 400.
	if w := serveREST(svc, "POST", "/v1/key-value", `{"plan":"free"}`); w.Code != 400 {
		t.Errorf("empty name => 400, got %d", w.Code)
	}
	// a valid plan still creates.
	if w := serveREST(svc, "POST", "/v1/key-value", `{"ownerId":"tea-test","name":"ok","plan":"standard"}`); w.Code != 201 {
		t.Errorf("valid plan => 201, got %d: %s", w.Code, w.Body.String())
	}
}

// TestKeyValueMaxmemoryPersistence pins that create carries the maxmemoryPolicy
// / persistenceMode settings (w5/011) onto spec, the view reads them back, and
// bad values are refused (400) rather than silently dropped — across REST +
// GraphQL.
func TestKeyValueMaxmemoryPersistence(t *testing.T) {
	svc, cl := newService()

	// REST create with both settings => spec seeded + view echoes them.
	w := serveREST(svc, "POST", "/v1/key-value",
		`{"ownerId":"tea-test","name":"cache-mm","plan":"starter","maxmemoryPolicy":"volatile-ttl","persistenceMode":"off"}`)
	if w.Code != 201 {
		t.Fatalf("create => 201, got %d: %s", w.Code, w.Body.String())
	}
	var view renderKeyValue
	_ = json.Unmarshal(w.Body.Bytes(), &view)
	// The view echoes Render's underscore-separated wire format regardless of
	// which separator the create request used (renderToCRD/crdToRender), nested
	// under "options" (Render's real KeyValueDetail shape, not top-level).
	if view.Options.MaxmemoryPolicy != "volatile_ttl" || view.Options.PersistenceMode != "off" {
		t.Fatalf("view settings = %q/%q", view.Options.MaxmemoryPolicy, view.Options.PersistenceMode)
	}
	var made appv1alpha1.KeyValue
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: view.ID}, &made); err != nil {
		t.Fatalf("get CR: %v", err)
	}
	if made.Spec.Name != "cache-mm" {
		t.Fatalf("spec.name = %q, want cache-mm", made.Spec.Name)
	}
	if made.Spec.MaxmemoryPolicy != "volatile-ttl" || made.Spec.PersistenceMode != "off" {
		t.Fatalf("spec settings = %q/%q", made.Spec.MaxmemoryPolicy, made.Spec.PersistenceMode)
	}

	// Bad values => 400 (named), not a create.
	if w := serveREST(svc, "POST", "/v1/key-value", `{"ownerId":"tea-test","name":"bad-mm","maxmemoryPolicy":"evict-everything"}`); w.Code != 400 {
		t.Errorf("bad maxmemoryPolicy => 400, got %d: %s", w.Code, w.Body.String())
	}
	if w := serveREST(svc, "POST", "/v1/key-value", `{"ownerId":"tea-test","name":"bad-pm","persistenceMode":"maybe"}`); w.Code != 400 {
		t.Errorf("bad persistenceMode => 400, got %d: %s", w.Code, w.Body.String())
	}

	// GraphQL create carries the same settings onto spec.
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	res := graphql.Do(graphql.Params{
		Schema:        schema,
		Context:       context.Background(),
		RequestString: `mutation { createKeyValue(name:"cache-gql-mm", plan:"starter", maxmemoryPolicy:"allkeys-lfu", persistenceMode:"snapshot") { id name maxmemoryPolicy persistenceMode } }`,
	})
	if len(res.Errors) > 0 {
		t.Fatalf("gql create: %v", res.Errors)
	}
	obj := res.Data.(map[string]any)["createKeyValue"].(map[string]any)
	if !mintedKVID(obj["id"].(string)) || obj["name"] != "cache-gql-mm" || obj["maxmemoryPolicy"] != "allkeys_lfu" || obj["persistenceMode"] != "snapshot" {
		t.Fatalf("gql view = %v", obj)
	}
	var gqlMade appv1alpha1.KeyValue
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: obj["id"].(string)}, &gqlMade); err != nil {
		t.Fatalf("get gql CR: %v", err)
	}
	if gqlMade.Spec.Name != "cache-gql-mm" || gqlMade.Spec.MaxmemoryPolicy != "allkeys-lfu" || gqlMade.Spec.PersistenceMode != "snapshot" {
		t.Fatalf("gql spec = %q/%q/%q", gqlMade.Spec.Name, gqlMade.Spec.MaxmemoryPolicy, gqlMade.Spec.PersistenceMode)
	}
}

// TestKeyValueUpdateMemoryPolicyAndAllowList pins the w7/m45 fix: the official
// CLI's `keyvalues update --memory-policy` / `--ip-allow-list` /
// `--clear-ip-allow-list` (all of which ride the PATCH /v1/key-value/{id} route)
// actually MUTATE the store. Before the fix handleUpdateKeyValue decoded only
// name/plan, so bex returned 200 with an empty diff and left the field
// unchanged — a silent no-op the CLI reported as success. Every leg asserts a
// real read-back change on both the view and the CR spec, so the no-op cannot
// return; run against the pre-fix code, the very first memory-policy assertion
// fails.
func TestKeyValueUpdateMemoryPolicyAndAllowList(t *testing.T) {
	svc, cl := newService()

	w := serveREST(svc, "POST", "/v1/key-value", `{"ownerId":"tea-test","name":"mut-kv","plan":"starter"}`)
	if w.Code != 201 {
		t.Fatalf("create => 201, got %d: %s", w.Code, w.Body.String())
	}
	var created renderKeyValue
	_ = json.Unmarshal(w.Body.Bytes(), &created)
	id := created.ID

	patch := func(body string) *httptest.ResponseRecorder {
		return serveREST(svc, "PATCH", "/v1/key-value/"+id, body)
	}
	spec := func() appv1alpha1.KeyValueSpec {
		var kv appv1alpha1.KeyValue
		if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: id}, &kv); err != nil {
			t.Fatalf("get CR: %v", err)
		}
		return kv.Spec
	}

	// --- memory-policy: the underscore wire form the CLI sends mutates view + spec.
	w = patch(`{"maxmemoryPolicy":"noeviction"}`)
	if w.Code != 200 {
		t.Fatalf("update memory-policy => 200, got %d: %s", w.Code, w.Body.String())
	}
	var v renderKeyValue
	_ = json.Unmarshal(w.Body.Bytes(), &v)
	if v.Options.MaxmemoryPolicy != "noeviction" {
		t.Fatalf("view maxmemoryPolicy = %q, want noeviction (silent no-op regression)", v.Options.MaxmemoryPolicy)
	}
	if got := spec().MaxmemoryPolicy; got != "noeviction" {
		t.Fatalf("spec maxmemoryPolicy = %q, want noeviction", got)
	}
	// Render's underscore form normalizes to the hyphenated CRD value on spec.
	if w := patch(`{"maxmemoryPolicy":"allkeys_lfu"}`); w.Code != 200 {
		t.Fatalf("update underscore memory-policy => 200, got %d: %s", w.Code, w.Body.String())
	}
	if got := spec().MaxmemoryPolicy; got != "allkeys-lfu" {
		t.Fatalf("spec maxmemoryPolicy = %q, want allkeys-lfu", got)
	}
	// unknown policy => named 400, no write.
	if w := patch(`{"maxmemoryPolicy":"evict-everything"}`); w.Code != 400 {
		t.Fatalf("bad memory-policy => 400, got %d: %s", w.Code, w.Body.String())
	}
	if got := spec().MaxmemoryPolicy; got != "allkeys-lfu" {
		t.Fatalf("rejected memory-policy must not write, spec = %q", got)
	}

	// --- ip-allow-list replace: CIDR AND description round-trip on the view + spec.
	w = patch(`{"ipAllowList":[{"cidrBlock":"203.0.113.0/24","description":"hq"}]}`)
	if w.Code != 200 {
		t.Fatalf("update ip-allow-list => 200, got %d: %s", w.Code, w.Body.String())
	}
	_ = json.Unmarshal(w.Body.Bytes(), &v)
	if len(v.IPAllowList) != 1 || v.IPAllowList[0].CIDRBlock != "203.0.113.0/24" || v.IPAllowList[0].Description != "hq" {
		t.Fatalf("view ipAllowList = %v, want [{203.0.113.0/24 hq}]", v.IPAllowList)
	}
	if got := core.AllowListFromSpec(spec().IPAllowList); len(got) != 1 || got[0].CIDRBlock != "203.0.113.0/24" || got[0].Description != "hq" {
		t.Fatalf("spec ipAllowList = %v", got)
	}
	// The PATCH route and the dedicated GET/PUT .../ip-allow-list converge on the
	// same spec field: the CIDR just written via PATCH is visible through GET.
	gw := serveREST(svc, "GET", "/v1/key-value/"+id+"/ip-allow-list", "")
	if gw.Code != 200 || !strings.Contains(gw.Body.String(), "203.0.113.0/24") {
		t.Fatalf("GET ip-allow-list after PATCH = %d %s", gw.Code, gw.Body.String())
	}
	// invalid CIDR => 400, unchanged.
	if w := patch(`{"ipAllowList":[{"cidrBlock":"nonsense"}]}`); w.Code != 400 {
		t.Fatalf("bad CIDR => 400, got %d: %s", w.Code, w.Body.String())
	}
	if got := core.AllowListFromSpec(spec().IPAllowList); len(got) != 1 {
		t.Fatalf("rejected allowlist must not write, spec = %v", got)
	}

	// --- clear: the explicit empty array `--clear-ip-allow-list` sends empties it.
	if w := patch(`{"ipAllowList":[]}`); w.Code != 200 {
		t.Fatalf("clear ip-allow-list => 200, got %d: %s", w.Code, w.Body.String())
	}
	if got := spec().IPAllowList; len(got) != 0 {
		t.Fatalf("cleared allowlist should be empty, spec = %v", got)
	}

	// --- nil = unchanged: a rename must NOT clear the memory policy set earlier.
	if w := patch(`{"maxmemoryPolicy":"volatile-ttl"}`); w.Code != 200 {
		t.Fatalf("set policy => 200, got %d", w.Code)
	}
	if w := patch(`{"name":"mut-kv-renamed"}`); w.Code != 200 {
		t.Fatalf("rename => 200, got %d: %s", w.Code, w.Body.String())
	}
	if got := spec().MaxmemoryPolicy; got != "volatile-ttl" {
		t.Fatalf("rename cleared memory-policy (nil-pointer regression), spec = %q", got)
	}
}

// TestKeyValueUpdatePersistenceMode is w6/m127: persistenceMode joins the
// updatable PATCH set, so a store the dashboard once forced onto `off` (a pure
// in-memory cache whose data does not survive a restart) can reach durable
// journal_snapshot WITHOUT being recreated. It mirrors the maxmemoryPolicy leg's
// guards — underscore normalization, unknown-value 400 with no write, and nil =
// unchanged — the DoD bullet "an existing free store on off can reach
// journal_snapshot". Run against the pre-fix code, the first PATCH is a silent
// no-op and the view assertion fails.
func TestKeyValueUpdatePersistenceMode(t *testing.T) {
	svc, cl := newService()

	// Seed exactly the state the old free-plan form produced: a free store on off.
	// A paid store with persistence off; a Free one has no disk to persist
	// to (w4/m726, free_in_memory_test.go).
	w := serveREST(svc, "POST", "/v1/key-value", `{"ownerId":"tea-test","name":"persist-kv","plan":"starter","persistenceMode":"off"}`)
	if w.Code != 201 {
		t.Fatalf("create => 201, got %d: %s", w.Code, w.Body.String())
	}
	var created renderKeyValue
	_ = json.Unmarshal(w.Body.Bytes(), &created)
	id := created.ID
	if created.Options.PersistenceMode != "off" {
		t.Fatalf("seeded store persistenceMode = %q, want off", created.Options.PersistenceMode)
	}

	patch := func(body string) *httptest.ResponseRecorder {
		return serveREST(svc, "PATCH", "/v1/key-value/"+id, body)
	}
	spec := func() appv1alpha1.KeyValueSpec {
		var kv appv1alpha1.KeyValue
		if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: id}, &kv); err != nil {
			t.Fatalf("get CR: %v", err)
		}
		return kv.Spec
	}

	// The rescue: Render's underscore wire form normalizes to the hyphenated CRD
	// value and lands on both the view and the spec — durable, in place.
	w = patch(`{"persistenceMode":"journal_snapshot"}`)
	if w.Code != 200 {
		t.Fatalf("update persistenceMode => 200, got %d: %s", w.Code, w.Body.String())
	}
	var v renderKeyValue
	_ = json.Unmarshal(w.Body.Bytes(), &v)
	if v.Options.PersistenceMode != "journal_snapshot" {
		t.Fatalf("view persistenceMode = %q, want journal_snapshot (silent no-op regression)", v.Options.PersistenceMode)
	}
	if got := spec().PersistenceMode; got != "journal-snapshot" {
		t.Fatalf("spec persistenceMode = %q, want journal-snapshot", got)
	}
	// The middle option (RDB only) still works.
	if w := patch(`{"persistenceMode":"snapshot"}`); w.Code != 200 {
		t.Fatalf("update snapshot => 200, got %d: %s", w.Code, w.Body.String())
	}
	if got := spec().PersistenceMode; got != "snapshot" {
		t.Fatalf("spec persistenceMode = %q, want snapshot", got)
	}
	// Unknown mode => named 400, no write.
	if w := patch(`{"persistenceMode":"eventually-maybe"}`); w.Code != 400 {
		t.Fatalf("bad persistenceMode => 400, got %d: %s", w.Code, w.Body.String())
	}
	if got := spec().PersistenceMode; got != "snapshot" {
		t.Fatalf("rejected persistenceMode must not write, spec = %q", got)
	}
	// nil = unchanged: a rename must NOT clear the persistence set above (the
	// w7/m45 maxmemoryPolicy guarantee, held for its sibling field).
	if w := patch(`{"name":"persist-kv-renamed"}`); w.Code != 200 {
		t.Fatalf("rename => 200, got %d: %s", w.Code, w.Body.String())
	}
	if got := spec().PersistenceMode; got != "snapshot" {
		t.Fatalf("rename cleared persistenceMode (nil-pointer regression), spec = %q", got)
	}
}

// TestGraphQLSetKeyValueMaxmemoryPolicy pins the GraphQL mirror of the w7/m45
// PATCH field: setKeyValueMaxmemoryPolicy mutates the policy through the same
// UpdateKeyValue core, and an unknown value is a named error, not a silent no-op.
func TestGraphQLSetKeyValueMaxmemoryPolicy(t *testing.T) {
	svc, cl := newService()
	seedKeyValue(t, cl, "gql-mm")

	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `mutation { setKeyValueMaxmemoryPolicy(id:"gql-mm", maxmemoryPolicy:"noeviction") { id maxmemoryPolicy } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("setKeyValueMaxmemoryPolicy: %v", res.Errors)
	}
	obj := res.Data.(map[string]any)["setKeyValueMaxmemoryPolicy"].(map[string]any)
	if obj["id"] != "gql-mm" || obj["maxmemoryPolicy"] != "noeviction" {
		t.Fatalf("gql view = %v", obj)
	}
	var got appv1alpha1.KeyValue
	_ = cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "gql-mm"}, &got)
	if got.Spec.MaxmemoryPolicy != "noeviction" {
		t.Fatalf("spec maxmemoryPolicy = %q, want noeviction", got.Spec.MaxmemoryPolicy)
	}
	bad := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `mutation { setKeyValueMaxmemoryPolicy(id:"gql-mm", maxmemoryPolicy:"evict-everything") { id } }`})
	if len(bad.Errors) == 0 {
		t.Fatal("unknown maxmemoryPolicy should error, not silently succeed")
	}
}

// TestGraphQLSetKeyValuePersistenceMode pins the GraphQL mirror of the w6/m127
// PATCH field: setKeyValuePersistenceMode mutates persistence through the same
// UpdateKeyValue core, and an unknown value is a named error, not a silent no-op.
func TestGraphQLSetKeyValuePersistenceMode(t *testing.T) {
	svc, cl := newService()
	seedKeyValue(t, cl, "gql-pm")

	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `mutation { setKeyValuePersistenceMode(id:"gql-pm", persistenceMode:"snapshot") { id persistenceMode } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("setKeyValuePersistenceMode: %v", res.Errors)
	}
	obj := res.Data.(map[string]any)["setKeyValuePersistenceMode"].(map[string]any)
	if obj["id"] != "gql-pm" || obj["persistenceMode"] != "snapshot" {
		t.Fatalf("gql view = %v", obj)
	}
	var got appv1alpha1.KeyValue
	_ = cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "gql-pm"}, &got)
	if got.Spec.PersistenceMode != "snapshot" {
		t.Fatalf("spec persistenceMode = %q, want snapshot", got.Spec.PersistenceMode)
	}
	bad := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `mutation { setKeyValuePersistenceMode(id:"gql-pm", persistenceMode:"eventually-maybe") { id } }`})
	if len(bad.Errors) == 0 {
		t.Fatal("unknown persistenceMode should error, not silently succeed")
	}
}

// TestMCPKeyValueUpdateVerbs pins the MCP write surface w7/m45 added so it
// reaches parity with REST/GraphQL: the eviction policy and the external-endpoint
// allowlist both mutate the CR spec through the shared verbs. w1/m71 folded the
// two set_* tools into update_key_value, so the same reach is asserted through
// the patch tool — including the fold's own property, that an omitted argument
// leaves its field alone.
func TestMCPKeyValueUpdateVerbs(t *testing.T) {
	svc, cl := newService()
	seedKeyValue(t, cl, "mcp-upd")

	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	ctx := context.Background()
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatalf("server connect: %v", err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	defer cs.Close()

	call := func(name string, args map[string]any) {
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil || res.IsError {
			t.Fatalf("%s: err=%v isErr=%v", name, err, res.IsError)
		}
	}
	spec := func() appv1alpha1.KeyValueSpec {
		var kv appv1alpha1.KeyValue
		_ = cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "mcp-upd"}, &kv)
		return kv.Spec
	}

	call("update_key_value", map[string]any{"keyValueId": "mcp-upd", "maxmemoryPolicy": "noeviction"})
	if got := spec().MaxmemoryPolicy; got != "noeviction" {
		t.Fatalf("MCP maxmemory spec = %q, want noeviction", got)
	}
	call("update_key_value", map[string]any{
		"keyValueId":  "mcp-upd",
		"ipAllowList": []map[string]any{{"cidrBlock": "10.0.0.0/8", "description": "net"}},
	})
	if got := core.AllowListFromSpec(spec().IPAllowList); len(got) != 1 || got[0].CIDRBlock != "10.0.0.0/8" || got[0].Description != "net" {
		t.Fatalf("MCP ip-allow-list spec = %v", got)
	}
	// The allowlist call carried no maxmemoryPolicy, so the policy set above
	// must still stand — an omitted argument is not a write.
	if got := spec().MaxmemoryPolicy; got != "noeviction" {
		t.Fatalf("omitted maxmemoryPolicy was overwritten: %q", got)
	}
	// An empty list clears it.
	call("update_key_value", map[string]any{"keyValueId": "mcp-upd", "ipAllowListCidrs": []string{}})
	if got := spec().IPAllowList; len(got) != 0 {
		t.Fatalf("MCP clear ip-allow-list spec = %v, want empty", got)
	}
	// Both fields in one call apply both.
	call("update_key_value", map[string]any{
		"keyValueId":       "mcp-upd",
		"maxmemoryPolicy":  "allkeys-lru",
		"ipAllowListCidrs": []string{"203.0.113.0/24"},
	})
	if got := spec(); got.MaxmemoryPolicy != "allkeys-lru" || len(got.IPAllowList) != 1 {
		t.Fatalf("combined update_key_value spec = %+v", got)
	}
	// dryRun validates without writing.
	call("update_key_value", map[string]any{"keyValueId": "mcp-upd", "maxmemoryPolicy": "noeviction", "dryRun": true})
	if got := spec().MaxmemoryPolicy; got != "allkeys-lru" {
		t.Fatalf("dryRun update_key_value wrote maxmemoryPolicy = %q", got)
	}
	// persistenceMode (w6/m127) mutates through the same tool, and an omitted
	// argument still leaves the policy set above alone.
	call("update_key_value", map[string]any{"keyValueId": "mcp-upd", "persistenceMode": "off"})
	if got := spec(); got.PersistenceMode != "off" || got.MaxmemoryPolicy != "allkeys-lru" {
		t.Fatalf("MCP persistenceMode spec = %+v, want persistence off + policy unchanged", got)
	}
	// Its underscore wire form normalizes like create/REST.
	call("update_key_value", map[string]any{"keyValueId": "mcp-upd", "persistenceMode": "journal_snapshot"})
	if got := spec().PersistenceMode; got != "journal-snapshot" {
		t.Fatalf("MCP persistenceMode spec = %q, want journal-snapshot", got)
	}
}

func TestUpdateKeyValueRejectsConflictingAllowListForms(t *testing.T) {
	svc, cl := newService()
	seedKeyValue(t, cl, "mcp-conflict")

	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	ctx := context.Background()
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatalf("server connect: %v", err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })

	res, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "update_key_value",
		Arguments: map[string]any{
			"keyValueId":       "mcp-conflict",
			"ipAllowList":      []map[string]any{{"cidrBlock": "10.0.0.0/8", "description": "net"}},
			"ipAllowListCidrs": []string{"192.0.2.0/24"},
		},
	})
	if err != nil {
		t.Fatalf("transport error: %v", err)
	}
	if !res.IsError {
		t.Fatalf("conflicting allowlist forms should be a tool error: %+v", res)
	}
	if got := rendertest.MCPText(t, res); !strings.Contains(got, "ipAllowList and ipAllowListCidrs are set to conflicting values") ||
		strings.Contains(got, "ipAllowListEntries") {
		t.Fatalf("conflict refusal = %q, want ipAllowList and ipAllowListCidrs (not ipAllowListEntries)", got)
	}
}

func TestRESTKeyValueConnectionInfo(t *testing.T) {
	svc, cl := newService()
	seedKeyValue(t, cl, "conn-kv")

	body := serveREST(svc, "GET", "/v1/key-value/conn-kv/connection-info", "").Body.Bytes()
	var ci KeyValueConnectionInfo
	_ = json.Unmarshal(body, &ci)
	if ci.InternalConnectionString != "redis://default:s3cret@conn-kv.default.svc:6379" {
		t.Errorf("internal = %q", ci.InternalConnectionString)
	}
	if ci.ExternalConnectionString != "rediss://default:s3cret@conn-kv.kv.bex.co:6379" {
		t.Errorf("external = %q", ci.ExternalConnectionString)
	}
	// cliCommand connects over the external (TLS) endpoint when public, in
	// Render's shape plus the --sni bex's edge routes by (w9/m521).
	if ci.CLICommand != " REDISCLI_AUTH=s3cret valkey-cli --user default -h conn-kv.kv.bex.co --sni conn-kv.kv.bex.co -p 6379 --tls" {
		t.Errorf("cliCommand = %q", ci.CLICommand)
	}
	// Render's keyValueConnectionInfo has no standalone password field — the
	// password lives inside the strings only.
	if strings.Contains(string(body), `"password"`) {
		t.Errorf("connection-info must not expose a standalone password field: %s", body)
	}
}

func TestConnectionInfoGatesImmutableCredentialRevision(t *testing.T) {
	svc, cl := newService()
	password := []byte("controller-owned-secret")
	kv := &appv1alpha1.KeyValue{
		ObjectMeta: metav1.ObjectMeta{Name: "revision-kv", Namespace: "default"},
		Status: appv1alpha1.KeyValueStatus{
			Phase: appv1alpha1.KVPhaseReady, Host: "revision-kv.default.svc", Port: 6379,
			CredentialSecretName: "revision-kv-auth",
			CredentialRevision:   appv1alpha1.KeyValueCredentialRevision(password),
			ExternalHost:         "revision-kv.kv.bex.co",
		},
	}
	immutable := true
	auth := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "revision-kv-auth", Namespace: "default"},
		Immutable: &immutable, Data: map[string][]byte{"username": []byte("default"), "password": password}}
	if err := cl.Create(context.Background(), kv); err != nil {
		t.Fatal(err)
	}
	if err := cl.Create(context.Background(), auth); err != nil {
		t.Fatal(err)
	}

	info, err := svc.KeyValueConnectionInfo(context.Background(), kv.Name)
	if err != nil || !strings.Contains(info.InternalConnectionString, "controller-owned-secret") {
		t.Fatalf("converged connection info = %+v, %v", info, err)
	}
	// Access is off but the operator has not cleared externalHost yet (it stays
	// Ready through that pass), and has recorded no reserved host (an operator
	// from before w9/134): a private store's external string names only the
	// reserved host, so none is handed out.
	if info.ExternalConnectionString != "" || strings.Contains(info.CLICommand, "--sni") {
		t.Fatalf("a private store got an external endpoint: external %v, cli via SNI %v",
			info.ExternalConnectionString != "", strings.Contains(info.CLICommand, "--sni"))
	}
	// w8/305: a restart (persistence change, resume) moves the phase off Ready
	// but keeps the recorded revision, so the unchanged credentials stay
	// readable.
	kv.Status.Phase = appv1alpha1.KVPhaseProvisioning
	if err := cl.Update(context.Background(), kv); err != nil {
		t.Fatal(err)
	}
	if info, err := svc.KeyValueConnectionInfo(context.Background(), kv.Name); err != nil || !strings.Contains(info.InternalConnectionString, "controller-owned-secret") {
		t.Fatalf("restarting store's connection info = %+v, %v; want it served", info, err)
	}
	kv.Status.CredentialRevision = appv1alpha1.KeyValueCredentialRevision([]byte("different"))
	if err := cl.Update(context.Background(), kv); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.KeyValueConnectionInfo(context.Background(), kv.Name); !errors.Is(err, core.ErrConflict) || strings.Contains(err.Error(), string(password)) {
		t.Fatalf("split revision = %v, want non-leaking ErrConflict", err)
	}
	rec := serveREST(svc, http.MethodGet, "/v1/key-value/revision-kv/connection-info", "")
	if rec.Code != http.StatusConflict || strings.Contains(rec.Body.String(), string(password)) {
		t.Fatalf("REST split revision = %d %s", rec.Code, rec.Body.String())
	}
}

func TestKeyValueConnectionInfoRejectsInvalidPublicHostWithoutLeakingSecret(t *testing.T) {
	svc, cl := newService()
	seedKeyValue(t, cl, "bad-host-kv")

	var kv appv1alpha1.KeyValue
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "bad-host-kv"}, &kv); err != nil {
		t.Fatalf("get KeyValue: %v", err)
	}
	kv.Status.ExternalHost = ""
	if err := cl.Update(context.Background(), &kv); err != nil {
		t.Fatalf("clear external host: %v", err)
	}

	_, err := svc.KeyValueConnectionInfo(context.Background(), "bad-host-kv")
	if err == nil {
		t.Fatal("expected invalid public host error")
	}
	for _, forbidden := range []string{"s3cret", "rediss://", "bad-host-kv.kv.bex.co"} {
		if strings.Contains(err.Error(), forbidden) {
			t.Fatalf("error leaked %q: %v", forbidden, err)
		}
	}
}

func TestRESTKeyValueConnectionInfoInternalOnly(t *testing.T) {
	svc, cl := newService()
	// a private store: no externalUri key, so no external string and the CLI uses internal.
	kv := &appv1alpha1.KeyValue{
		ObjectMeta: metav1.ObjectMeta{Name: "priv", Namespace: "default"},
		Spec:       appv1alpha1.KeyValueSpec{Plan: "free"},
		Status:     appv1alpha1.KeyValueStatus{Phase: appv1alpha1.KVPhaseReady, SecretName: "priv"},
	}
	sec := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "priv", Namespace: "default"},
		Data:       map[string][]byte{"uri": []byte("redis://default:pw@priv.default.svc:6379")},
	}
	_ = cl.Create(context.Background(), kv)
	_ = cl.Create(context.Background(), sec)

	var ci KeyValueConnectionInfo
	_ = json.Unmarshal(serveREST(svc, "GET", "/v1/key-value/priv/connection-info", "").Body.Bytes(), &ci)
	if ci.ExternalConnectionString != "" {
		t.Errorf("private store must have no external string, got %q", ci.ExternalConnectionString)
	}
	if ci.CLICommand != " REDISCLI_AUTH=pw valkey-cli --user default -h priv.default.svc -p 6379" {
		t.Errorf("cliCommand should use internal for a private store, got %q", ci.CLICommand)
	}
}

func TestRESTKeyValueConnectionInfoRejectsMissingPublicEdge(t *testing.T) {
	svc, cl := newService()
	kv := &appv1alpha1.KeyValue{
		ObjectMeta: metav1.ObjectMeta{Name: "edge-pending", Namespace: "default"},
		Spec:       appv1alpha1.KeyValueSpec{Plan: "free", Public: true},
		Status:     appv1alpha1.KeyValueStatus{Phase: appv1alpha1.KVPhaseReady, SecretName: "edge-pending"},
	}
	sec := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "edge-pending", Namespace: "default"},
		Data:       map[string][]byte{"uri": []byte("redis://default:must-not-leak@internal:6379")},
	}
	if err := cl.Create(context.Background(), kv); err != nil {
		t.Fatal(err)
	}
	if err := cl.Create(context.Background(), sec); err != nil {
		t.Fatal(err)
	}

	// The message names no operator setting the customer cannot change (w32/126).
	w := serveREST(svc, http.MethodGet, "/v1/key-value/edge-pending/connection-info", "")
	if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "this installation has no external endpoint for Key Value") ||
		strings.Contains(w.Body.String(), "BEX_KV_DOMAIN") {
		t.Fatalf("missing public edge = %d %s, want a 503 that names no operator variable", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "must-not-leak") {
		t.Fatalf("missing-edge response leaked credentials: %s", w.Body.String())
	}
}

// TestRESTKeyValueSuspendResume: both verbs, on /v1/key-value and its /v1/redis
// alias, answer Render's empty 202, and the read that follows shows the state.
func TestRESTKeyValueSuspendResume(t *testing.T) {
	for _, base := range []string{"/v1/key-value", "/v1/redis"} {
		t.Run(base, func(t *testing.T) {
			svc, cl := newService()
			seedKeyValue(t, cl, "life")

			verb := func(name string) KeyValueView {
				t.Helper()
				w := serveREST(svc, "POST", base+"/life/"+name, "")
				if w.Code != http.StatusAccepted || w.Body.Len() != 0 || w.Header().Get("Content-Type") != "" {
					t.Fatalf("%s = %d %q (Content-Type %q), want an empty 202", name, w.Code, w.Body.String(), w.Header().Get("Content-Type"))
				}
				// The CLI reads Status here.
				get := serveREST(svc, "GET", base+"/life", "")
				if get.Code != http.StatusOK {
					t.Fatalf("GET after %s = %d, want 200", name, get.Code)
				}
				var v KeyValueView
				if err := json.Unmarshal(get.Body.Bytes(), &v); err != nil {
					t.Fatalf("GET after %s: %v", name, err)
				}
				return v
			}

			if v := verb("suspend"); v.Status != "suspended" || v.Suspended != core.RenderSuspended {
				t.Errorf("GET after suspend: status=%q suspended=%q", v.Status, v.Suspended)
			}
			var got appv1alpha1.KeyValue
			if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "life"}, &got); err != nil {
				t.Fatal(err)
			}
			if !got.Spec.Suspended {
				t.Error("suspend must set spec.suspended on the CR")
			}
			if v := verb("resume"); v.Status == "suspended" || v.Suspended != core.RenderNotSuspended {
				t.Errorf("GET after resume: status=%q suspended=%q", v.Status, v.Suspended)
			}

			// An unknown store keeps the JSON 404.
			for _, name := range []string{"suspend", "resume"} {
				w := serveREST(svc, "POST", base+"/nope/"+name, "")
				var body struct {
					Message string `json:"message"`
				}
				if err := json.Unmarshal(w.Body.Bytes(), &body); w.Code != http.StatusNotFound || err != nil || body.Message == "" {
					t.Errorf("%s unknown = %d %q, want a JSON 404", name, w.Code, w.Body.String())
				}
			}
		})
	}
}

func TestGraphQLKeyValue(t *testing.T) {
	svc, cl := newService()
	seedKeyValue(t, cl, "gql-kv")
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	run := func(q string) map[string]any {
		res := graphql.Do(graphql.Params{Schema: schema, RequestString: q, Context: ctxAs("user-a")})
		if len(res.Errors) > 0 {
			t.Fatalf("gql %q: %v", q, res.Errors)
		}
		return res.Data.(map[string]any)
	}

	if len(run(`{ keyValues { id status } }`)["keyValues"].([]any)) != 1 {
		t.Fatal("keyValues want 1")
	}
	ci := run(`{ keyValueConnectionInfo(id:"gql-kv") { internalConnectionString externalConnectionString cliCommand } }`)["keyValueConnectionInfo"].(map[string]any)
	if ci["internalConnectionString"] == "" || ci["cliCommand"] == "" {
		t.Fatalf("connection info: %+v", ci)
	}
	svc.Workspace = fakeWorkspace{"user-a": "tea-a"}
	svc.Environments = &fixedCreateEnvironment{assignment: core.EnvironmentAssignment{ID: "env-staging", ProjectID: "prj-platform", WorkspaceID: "tea-a"}}
	created := run(`mutation { createKeyValue(name:"gql-new", plan:"standard", environmentId:"env-staging") { id name projectId environmentId } }`)["createKeyValue"].(map[string]any)
	if !mintedKVID(created["id"].(string)) || created["name"] != "gql-new" || created["projectId"] != "prj-platform" || created["environmentId"] != "env-staging" {
		t.Fatalf("createKeyValue association = %+v", created)
	}
	var made appv1alpha1.KeyValue
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "tea-a", Name: created["id"].(string)}, &made); err != nil || made.Spec.Plan != "standard" || made.Spec.Name != "gql-new" {
		t.Fatalf("createKeyValue did not create the CR with plan: %v %+v", err, made.Spec)
	}
	svc.Workspace = nil
	// suspend/resume mutations flip spec.suspended and surface status=suspended
	// so the CLI (which drops the suspended field) still sees the hibernation.
	susp := run(`mutation { suspendKeyValue(id:"gql-kv") { status suspended } }`)["suspendKeyValue"].(map[string]any)
	if susp["status"] != "suspended" || susp["suspended"] != core.RenderSuspended {
		t.Fatalf("suspendKeyValue = %+v, want status=suspended", susp)
	}
	_ = cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "gql-kv"}, &made)
	if !made.Spec.Suspended {
		t.Error("suspendKeyValue must set spec.suspended")
	}
	if got := run(`{ keyValue(id:"gql-kv") { status suspended } }`)["keyValue"].(map[string]any); got["status"] != "suspended" {
		t.Fatalf("keyValue after suspend = %+v", got)
	}
	run(`mutation { resumeKeyValue(id:"gql-kv") { suspended } }`)
	_ = cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "gql-kv"}, &made)
	if made.Spec.Suspended {
		t.Error("resumeKeyValue must clear spec.suspended")
	}

	tt := run(`{ keyValueInstanceTypes { id name cpu memory storageGB connectionLimit } }`)["keyValueInstanceTypes"].([]any)
	if len(tt) != len(tiers.Valkey.IDs()) {
		t.Fatalf("keyValueInstanceTypes = %d tiers, want every Valkey tier (%d)", len(tt), len(tiers.Valkey.IDs()))
	}
	first := tt[0].(map[string]any)
	if first["id"] != "free" || first["name"] != "Free" {
		t.Fatalf("first tier = %+v, want free/Free", first)
	}
	// w6/m459: every plan carries the connection limit its server enforces
	// (tiers.Valkey, Render's figure since w6/m456), which the plan cards show.
	for _, raw := range tt {
		it := raw.(map[string]any)
		id, _ := it["id"].(string)
		tier, ok := tiers.Valkey.ByID(id)
		if !ok {
			t.Fatalf("catalog tier %q is not a Valkey tier", id)
		}
		if got, _ := it["connectionLimit"].(int); got != int(tier.ConnectionLimit) || got <= 0 {
			t.Errorf("%s connectionLimit = %v, want tiers' %d", id, it["connectionLimit"], tier.ConnectionLimit)
		}
	}
	if got := first["connectionLimit"]; got != 50 {
		t.Errorf("free connectionLimit = %v, want Render's 50", got)
	}
}

func TestMCPKeyValue(t *testing.T) {
	svc, cl := newService()
	seedKeyValue(t, cl, "mcp-kv")

	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	ctx := ctxAs("user-a")
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatalf("server connect: %v", err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	defer cs.Close()
	tools, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	foundCanonical := false
	for _, tool := range tools.Tools {
		if tool.Name == "list_key_value_instances" {
			t.Fatal("deprecated list_key_value_instances tool is still registered")
		}
		if tool.Name != "list_key_value" {
			continue
		}
		foundCanonical = true
		b, _ := json.Marshal(tool.InputSchema)
		var schema struct {
			Properties map[string]any `json:"properties"`
		}
		_ = json.Unmarshal(b, &schema)
		if len(schema.Properties) != 0 {
			t.Fatalf("%s args = %v, Render accepts none", tool.Name, schema.Properties)
		}
	}
	if !foundCanonical {
		t.Fatal("missing key-value list tool list_key_value")
	}

	call := func(name string, args map[string]any) map[string]any {
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil || res.IsError {
			t.Fatalf("%s: err=%v isErr=%v", name, err, res.IsError)
		}
		out := map[string]any{}
		if res.StructuredContent != nil {
			b, _ := json.Marshal(res.StructuredContent)
			_ = json.Unmarshal(b, &out)
		}
		return out
	}

	// Render's tool names + arg (keyValueId), delegating to the same Core verbs.
	// list_key_value is Render's text: a bare array (w4/m378).
	listed, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_key_value"})
	if err != nil || listed.IsError {
		t.Fatalf("list_key_value: err=%v result=%+v", err, listed)
	}
	var list []renderKeyValue
	if rendertest.DecodeMCPText(t, listed, &list); len(list) != 1 || list[0].ID != "mcp-kv" {
		t.Fatalf("list_key_value want [mcp-kv], got %s", rendertest.MCPText(t, listed))
	}
	if got := call("get_key_value", map[string]any{"keyValueId": "mcp-kv"}); got["id"] != "mcp-kv" {
		t.Fatalf("get_key_value id = %v", got["id"])
	}
	if got := call("suspend_keyvalue", map[string]any{"keyValueId": "mcp-kv"}); got["status"] != "suspended" {
		t.Fatalf("suspend_keyvalue status = %v, want suspended", got["status"])
	}
	if got := call("get_key_value", map[string]any{"keyValueId": "mcp-kv"}); got["status"] != "suspended" {
		t.Fatalf("get_key_value after suspend status = %v, want suspended", got["status"])
	}
	if got := call("resume_keyvalue", map[string]any{"keyValueId": "mcp-kv"}); got["status"] == "suspended" {
		t.Fatalf("resume_keyvalue status = %v, want not suspended", got["status"])
	}
	svc.Workspace = fakeWorkspace{"user-a": "tea-a"}
	svc.Environments = &fixedCreateEnvironment{assignment: core.EnvironmentAssignment{ID: "env-staging", ProjectID: "prj-platform", WorkspaceID: "tea-a"}}
	created := call("create_key_value", map[string]any{"name": "mcp-new", "plan": "standard", "environmentId": "env-staging"})
	createdID, _ := created["id"].(string)
	if !mintedKVID(createdID) || created["name"] != "mcp-new" || created["projectId"] != "prj-platform" || created["environmentId"] != "env-staging" {
		t.Fatalf("create_key_value = %+v", created)
	}
	var made appv1alpha1.KeyValue
	if err := cl.Get(ctx, client.ObjectKey{Namespace: "tea-a", Name: createdID}, &made); err != nil || made.Spec.Plan != "standard" || made.Spec.Name != "mcp-new" {
		t.Fatalf("create_key_value did not create the CR: %v %+v", err, made.Spec)
	}
}

// TestIPAllowList pins the service-level allowlist contract, mirroring the
// postgres sibling (advanced_test.go): a bad CIDR is rejected before any write,
// a valid list round-trips, and an empty list clears the spec field.
func TestIPAllowList(t *testing.T) {
	svc, cl := newService()
	seedKeyValue(t, cl, "acl-kv")
	ctx := context.Background()

	// invalid CIDR rejected before any write
	if _, err := svc.SetIPAllowList(ctx, "acl-kv", []core.IPAllowListEntry{{CIDRBlock: "nonsense"}}); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("bad CIDR should be ErrBadRequest, got %v", err)
	}
	var kv appv1alpha1.KeyValue
	_ = cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "acl-kv"}, &kv)
	if len(kv.Spec.IPAllowList) != 0 {
		t.Fatal("a rejected allowlist must not be written")
	}

	if _, err := svc.SetIPAllowList(ctx, "acl-kv", []core.IPAllowListEntry{{CIDRBlock: "203.0.113.0/24", Description: "office"}, {CIDRBlock: "10.0.0.0/8"}}); err != nil {
		t.Fatalf("SetIPAllowList => %v", err)
	}
	got, err := svc.GetIPAllowList(ctx, "acl-kv")
	if err != nil || len(got) != 2 || got[0].CIDRBlock != "203.0.113.0/24" || got[0].Description != "office" {
		t.Fatalf("GetIPAllowList = %v (err %v)", got, err)
	}
	// empty clears it
	if _, err := svc.SetIPAllowList(ctx, "acl-kv", nil); err != nil {
		t.Fatalf("clear allowlist => %v", err)
	}
	if got, _ := svc.GetIPAllowList(ctx, "acl-kv"); len(got) != 0 {
		t.Fatalf("cleared allowlist should be empty, got %v", got)
	}
}

// TestRESTIPAllowList pins the REST wire shape: create seeds spec.ipAllowList,
// PUT/GET /ip-allow-list use the {"cidrs": [...]} envelope (byte-compatible with
// the postgres endpoints), and the view carries ipAllowList back.
func TestRESTIPAllowList(t *testing.T) {
	svc, cl := newService()

	// create with an allowlist seed — Render's real wire shape is
	// {cidrBlock,description} objects, not bare CIDR strings.
	w := serveREST(svc, "POST", "/v1/key-value", `{"ownerId":"tea-test","name":"acl-rest","region":"oregon","public":true,"ipAllowList":[{"cidrBlock":"203.0.113.0/24","description":"office"}]}`)
	if w.Code != 201 {
		t.Fatalf("create => 201, got %d: %s", w.Code, w.Body.String())
	}
	var createdView renderKeyValue
	_ = json.Unmarshal(w.Body.Bytes(), &createdView)
	if !mintedKVID(createdView.ID) || createdView.Name != "acl-rest" {
		t.Fatalf("create view identity wrong: %+v", createdView)
	}
	id := createdView.ID
	var made appv1alpha1.KeyValue
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: id}, &made); err != nil || len(made.Spec.IPAllowList) != 1 || made.Spec.Name != "acl-rest" {
		t.Fatalf("create must seed spec.ipAllowList: %v %+v", err, made.Spec)
	}

	// PUT replaces; the response is the updated view carrying ipAllowList,
	// wrapped as Render's {cidrBlock,description} entries (not bare strings).
	w = serveREST(svc, "PUT", "/v1/key-value/"+id+"/ip-allow-list", `{"cidrs":["10.0.0.0/8","192.0.2.0/24"]}`)
	if w.Code != 200 {
		t.Fatalf("put => 200, got %d: %s", w.Code, w.Body.String())
	}
	var view renderKeyValue
	_ = json.Unmarshal(w.Body.Bytes(), &view)
	if len(view.IPAllowList) != 2 || view.IPAllowList[0].CIDRBlock != "10.0.0.0/8" {
		t.Fatalf("put view ipAllowList = %+v", view.IPAllowList)
	}

	// GET returns the {"cidrs": ...} envelope
	w = serveREST(svc, "GET", "/v1/key-value/"+id+"/ip-allow-list", "")
	if w.Code != 200 {
		t.Fatalf("get => 200, got %d: %s", w.Code, w.Body.String())
	}
	var env struct {
		CIDRs []string `json:"cidrs"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &env)
	if len(env.CIDRs) != 2 || env.CIDRs[1] != "192.0.2.0/24" {
		t.Fatalf("get cidrs = %v", env.CIDRs)
	}

	// a bad CIDR is a 400
	w = serveREST(svc, "PUT", "/v1/key-value/"+id+"/ip-allow-list", `{"cidrs":["not-a-cidr"]}`)
	if w.Code != 400 {
		t.Fatalf("bad CIDR => 400, got %d: %s", w.Code, w.Body.String())
	}

	// create validates the seed too — same gate, no CR written
	w = serveREST(svc, "POST", "/v1/key-value", `{"ownerId":"tea-test","name":"acl-bad","ipAllowList":[{"cidrBlock":"not-a-cidr"}]}`)
	if w.Code != 400 {
		t.Fatalf("create with bad CIDR => 400, got %d: %s", w.Code, w.Body.String())
	}
	var rejected appv1alpha1.KeyValue
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "acl-bad"}, &rejected); err == nil {
		t.Fatal("a rejected create must not write the CR")
	}
}

// TestGraphQLIPAllowList pins the GraphQL surface: the keyValueIpAllowList
// query, the setKeyValueIpAllowList mutation, the ipAllowList view field, and
// the createKeyValue seed argument.
func TestGraphQLIPAllowList(t *testing.T) {
	svc, cl := newService()
	seedKeyValue(t, cl, "acl-gql")
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	run := func(q string) map[string]any {
		res := graphql.Do(graphql.Params{Schema: schema, RequestString: q, Context: context.Background()})
		if len(res.Errors) > 0 {
			t.Fatalf("gql %q: %v", q, res.Errors)
		}
		return res.Data.(map[string]any)
	}

	// set, and read the field off the returned object
	set := run(`mutation { setKeyValueIpAllowList(id:"acl-gql", cidrs:["203.0.113.0/24"]) { ipAllowList } }`)["setKeyValueIpAllowList"].(map[string]any)
	if l := set["ipAllowList"].([]any); len(l) != 1 || l[0] != "203.0.113.0/24" {
		t.Fatalf("setKeyValueIpAllowList => %v", set)
	}
	// dedicated read query
	if l := run(`{ keyValueIpAllowList(id:"acl-gql") }`)["keyValueIpAllowList"].([]any); len(l) != 1 || l[0] != "203.0.113.0/24" {
		t.Fatalf("keyValueIpAllowList => %v", l)
	}
	// create with a seed (a paid plan: this workspace already holds the free
	// store the test seeded above)
	created := run(`mutation { createKeyValue(name:"acl-gql-new", plan:"starter", ipAllowList:["10.0.0.0/8"]) { id name } }`)["createKeyValue"].(map[string]any)
	if !mintedKVID(created["id"].(string)) || created["name"] != "acl-gql-new" {
		t.Fatalf("createKeyValue identity wrong: %+v", created)
	}
	var made appv1alpha1.KeyValue
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: created["id"].(string)}, &made); err != nil || made.Spec.Name != "acl-gql-new" || len(made.Spec.IPAllowList) != 1 || made.Spec.IPAllowList[0].CIDR != "10.0.0.0/8" {
		t.Fatalf("createKeyValue must seed spec.ipAllowList: %v %+v", err, made.Spec)
	}

	// The description-carrying extension (w4/m24): the entries argument wins,
	// the description persists on the CR, and ipAllowListEntries returns it.
	set = run(`mutation { setKeyValueIpAllowList(id:"acl-gql", entries:[{cidrBlock:"192.0.2.0/24", description:"office"}]) { ipAllowListEntries { cidrBlock description } } }`)["setKeyValueIpAllowList"].(map[string]any)
	if l := set["ipAllowListEntries"].([]any); len(l) != 1 {
		t.Fatalf("setKeyValueIpAllowList entries => %v", set)
	} else if e := l[0].(map[string]any); e["cidrBlock"] != "192.0.2.0/24" || e["description"] != "office" {
		t.Fatalf("entries round-trip => %v", e)
	}
	var relabeled appv1alpha1.KeyValue
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "acl-gql"}, &relabeled); err != nil ||
		len(relabeled.Spec.IPAllowList) != 1 || relabeled.Spec.IPAllowList[0] != (appv1alpha1.IPAllowEntry{CIDR: "192.0.2.0/24", Description: "office"}) {
		t.Fatalf("entries must persist on the CR spec: %v %+v", err, relabeled.Spec.IPAllowList)
	}
}

// TestMCPCreateIPAllowList pins that create_key_value (MCP's only KV write,
// Render's 3-tool set) carries the ipAllowList seed and the view returns it.
func TestMCPCreateIPAllowList(t *testing.T) {
	svc, cl := newService()

	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	ctx := context.Background()
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatalf("server connect: %v", err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	defer cs.Close()

	res, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "create_key_value",
		Arguments: map[string]any{
			"name": "acl-mcp", "public": true,
			"ipAllowList": []string{"203.0.113.0/24"},
		},
	})
	if err != nil || res.IsError {
		t.Fatalf("create_key_value: err=%v isErr=%v", err, res.IsError)
	}
	out := map[string]any{}
	b, _ := json.Marshal(res.StructuredContent)
	_ = json.Unmarshal(b, &out)
	// The MCP view carries {cidrBlock, description} entries since w4/m24
	// (bare-string ipAllowList input still accepted, lifted with an empty
	// description).
	if l, ok := out["ipAllowList"].([]any); !ok || len(l) != 1 {
		t.Fatalf("create_key_value view ipAllowList = %v", out["ipAllowList"])
	} else if e, ok := l[0].(map[string]any); !ok || e["cidrBlock"] != "203.0.113.0/24" || e["description"] != "" {
		t.Fatalf("create_key_value view ipAllowList entry = %v", l[0])
	}
	createdID, _ := out["id"].(string)
	if !mintedKVID(createdID) || out["name"] != "acl-mcp" {
		t.Fatalf("create_key_value view identity = id:%v name:%v", out["id"], out["name"])
	}
	var made appv1alpha1.KeyValue
	if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: createdID}, &made); err != nil || made.Spec.Name != "acl-mcp" || len(made.Spec.IPAllowList) != 1 {
		t.Fatalf("create_key_value must seed spec.ipAllowList: %v %+v", err, made.Spec)
	}
}

// TestMCPCreateDuplicateNameErrors is w6/m49/t007's MCP-parity leg: a
// duplicate-name create_key_value must fail as a tool error carrying the
// stable CONFLICT code (core.MCPError has no structured extensions like
// GraphQL, so the code travels as a text prefix) and name the attempted
// value, mirroring create_web_service's sibling contract.
func TestMCPCreateDuplicateNameErrors(t *testing.T) {
	svc, _ := newService()

	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	ctx := context.Background()
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatalf("server connect: %v", err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	defer cs.Close()

	if res, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "create_key_value", Arguments: map[string]any{"name": "mcp-dup"},
	}); err != nil || res.IsError {
		t.Fatalf("first create: err=%v isErr=%v", err, res.IsError)
	}

	res, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "create_key_value", Arguments: map[string]any{"name": "mcp-dup"},
	})
	if err != nil {
		t.Fatalf("create_key_value duplicate: transport error %v", err)
	}
	if !res.IsError {
		t.Fatal("create_key_value duplicate: want a tool error, got a normal result")
	}
	var msg string
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			msg += tc.Text
		}
	}
	if !strings.HasPrefix(msg, "CONFLICT: ") {
		t.Errorf("tool error = %q, want the CONFLICT: code prefix (core.MCPError)", msg)
	}
	if !strings.Contains(msg, `"mcp-dup"`) {
		t.Errorf("tool error = %q, want it to name the attempted name", msg)
	}
}

func TestKVInstanceTypesCatalog(t *testing.T) {
	svc, _ := newService()
	tt, err := svc.InstanceTypes(context.Background())
	if err != nil {
		t.Fatalf("InstanceTypes: %v", err)
	}
	// Sourced from lego/types/tiers.Valkey (free, starter, standard) — the id is
	// the spec.plan spelling createKeyValue accepts, so it must round-trip verbatim.
	byID := map[string]KeyValueInstanceType{}
	for _, it := range tt {
		byID[it.ID] = it
	}
	for _, want := range []string{"free", "starter", "standard"} {
		it, ok := byID[want]
		if !ok {
			t.Fatalf("%q missing from catalog: %+v", want, tt)
		}
		// Free is Render's in-memory 25 MB, with no disk (w4/m726).
		if it.CPU == "" || it.Memory == "" || (it.StorageGB <= 0) != (want == "free") {
			t.Fatalf("%q projection incomplete: %+v", want, it)
		}
	}
	if free := byID["free"]; free.Memory != "25Mi" || free.StorageGB != 0 {
		t.Fatalf("free = %+v, want Render's 25 MB and no disk", free)
	}
}

// w4/156: every Key Value tier carries its pricing.yaml price.
func TestKVInstanceTypesArePricedFromTheSheet(t *testing.T) {
	svc, _ := newService()
	tt, err := svc.InstanceTypes(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]string{}
	for _, it := range tt {
		want, _ := pricing.Default.InstanceMonthlyUSD(it.ID, store.ResourceKindKeyValue)
		if it.MonthlyUSD != want {
			t.Errorf("%s monthlyUsd = %q, want the sheet's %q", it.ID, it.MonthlyUSD, want)
		}
		byID[it.ID] = it.MonthlyUSD
	}
	if byID["free"] != "0.00" || byID["starter"] != "7.00" || byID["standard"] != "14.00" || byID["pro"] != "70.00" {
		t.Errorf("free/starter/standard/pro = %q/%q/%q/%q, want 0.00/7.00/14.00/70.00 (bex.co/pricing)", byID["free"], byID["starter"], byID["standard"], byID["pro"])
	}
}

func TestKVTierDisplayName(t *testing.T) {
	for _, c := range []struct{ id, want string }{
		{"free", "Free"},
		{"starter", "Starter"},
		{"standard", "Standard"},
		// Render's size and underscore spellings, which the compute
		// title-caser cannot produce: a Blueprint estimate must name a Key
		// Value plan exactly as the plan picker does.
		{"3g", "3 GB"},
		{"50g", "50 GB"},
		{"pro_plus", "Pro Plus"},
		{"pro_max", "Pro Max"},
		{"", ""},
	} {
		if got := TierDisplayName(c.id); got != c.want {
			t.Errorf("TierDisplayName(%q) = %q, want %q", c.id, got, c.want)
		}
	}
}

func TestRESTSetKeyValuePlan(t *testing.T) {
	svc, cl := newService()
	seedKeyValue(t, cl, "plan-kv")

	// valid plan upgrade.
	w := serveREST(svc, "PATCH", "/v1/key-value/plan-kv", `{"plan":"standard"}`)
	if w.Code != 200 {
		t.Fatalf("PATCH plan => 200, got %d: %s", w.Code, w.Body.String())
	}
	var kv KeyValueView
	_ = json.Unmarshal(w.Body.Bytes(), &kv)
	if kv.Plan != "standard" {
		t.Errorf("plan in view = %q, want standard", kv.Plan)
	}
	var got appv1alpha1.KeyValue
	_ = cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "plan-kv"}, &got)
	if got.Spec.Plan != "standard" {
		t.Errorf("spec.plan on CR = %q, want standard", got.Spec.Plan)
	}

	// unknown plan => 400.
	if w := serveREST(svc, "PATCH", "/v1/key-value/plan-kv", `{"plan":"basic-1gb"}`); w.Code != 400 {
		t.Errorf("unknown plan => 400, got %d: %s", w.Code, w.Body.String())
	}
	// unknown instance => 404.
	if w := serveREST(svc, "PATCH", "/v1/key-value/missing", `{"plan":"free"}`); w.Code != 404 {
		t.Errorf("missing kv => 404, got %d", w.Code)
	}
}

func TestGraphQLSetKeyValuePlan(t *testing.T) {
	svc, cl := newService()
	seedKeyValue(t, cl, "gql-plan-kv")
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}

	// valid plan change.
	res := graphql.Do(graphql.Params{
		Schema:        schema,
		RequestString: `mutation { updateKeyValuePlan(id:"gql-plan-kv", plan:"standard") { id plan } }`,
		Context:       context.Background(),
	})
	if len(res.Errors) > 0 {
		t.Fatalf("updateKeyValuePlan: %v", res.Errors)
	}
	var got appv1alpha1.KeyValue
	_ = cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "gql-plan-kv"}, &got)
	if got.Spec.Plan != "standard" {
		t.Errorf("spec.plan after updateKeyValuePlan = %q, want standard", got.Spec.Plan)
	}

	// invalid plan => graphql error.
	res = graphql.Do(graphql.Params{
		Schema:        schema,
		RequestString: `mutation { updateKeyValuePlan(id:"gql-plan-kv", plan:"invalid") { id } }`,
		Context:       context.Background(),
	})
	if len(res.Errors) == 0 {
		t.Error("invalid plan must yield a GraphQL error")
	}
}

func TestMCPSetKeyValuePlan(t *testing.T) {
	svc, cl := newService()
	seedKeyValue(t, cl, "mcp-plan-kv")

	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	ctx := context.Background()
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatalf("server connect: %v", err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	defer cs.Close()

	res, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "update_key_value",
		Arguments: map[string]any{"keyValueId": "mcp-plan-kv", "plan": "standard"},
	})
	if err != nil || res.IsError {
		t.Fatalf("update_key_value(plan): err=%v isErr=%v", err, res.IsError)
	}
	var got appv1alpha1.KeyValue
	if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "mcp-plan-kv"}, &got); err != nil || got.Spec.Plan != "standard" {
		t.Fatalf("update_key_value(plan) did not update spec.plan: %v %+v", err, got.Spec)
	}

	// invalid plan => tool error.
	bad, _ := cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "update_key_value",
		Arguments: map[string]any{"keyValueId": "mcp-plan-kv", "plan": "invalid"},
	})
	if !bad.IsError {
		t.Error("invalid plan must yield tool error")
	}
}

// --- w9/m6/t009: rename (identity split — display name mutable, red- id stable) ---

// createKVForRename creates a store through REST and returns its minted id.
func createKVForRename(t *testing.T, svc *Service, name string) string {
	t.Helper()
	w := serveREST(svc, "POST", "/v1/key-value", `{"ownerId":"tea-test","name":"`+name+`","plan":"starter"}`)
	if w.Code != 201 {
		t.Fatalf("create %q => 201, got %d: %s", name, w.Code, w.Body.String())
	}
	var view renderKeyValue
	_ = json.Unmarshal(w.Body.Bytes(), &view)
	if !mintedKVID(view.ID) || view.Name != name {
		t.Fatalf("create view identity wrong: %+v", view)
	}
	return view.ID
}

// TestRESTRenameKeyValue pins the PATCH-rename happy path: the display name
// changes, the opaque red- id and metadata.name do not, and the CLI's
// name→id resolution (GET ?name=) follows the new display name off the old.
func TestRESTRenameKeyValue(t *testing.T) {
	svc, cl := newService()
	id := createKVForRename(t, svc, "cache-orig")

	w := serveREST(svc, "PATCH", "/v1/key-value/"+id, `{"name":"renamed"}`)
	if w.Code != 200 {
		t.Fatalf("rename => 200, got %d: %s", w.Code, w.Body.String())
	}
	var view renderKeyValue
	_ = json.Unmarshal(w.Body.Bytes(), &view)
	if view.ID != id || view.Name != "renamed" {
		t.Fatalf("rename changed id or missed display name: id=%q (want %q) name=%q", view.ID, id, view.Name)
	}

	// The rename patched only spec.name; metadata.name (the id) is untouched.
	var got appv1alpha1.KeyValue
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: id}, &got); err != nil {
		t.Fatalf("get CR: %v", err)
	}
	if got.Name != id || got.Spec.Name != "renamed" {
		t.Fatalf("rename should patch only spec.name, got metadata.name=%q spec.name=%q", got.Name, got.Spec.Name)
	}

	// The official CLI resolves a name through GET ?name=...: the new display
	// name resolves to this id, the old one no longer does.
	var filtered []keyValueWithCursor
	_ = json.Unmarshal(serveREST(svc, "GET", "/v1/key-value?name=renamed", "").Body.Bytes(), &filtered)
	if len(filtered) != 1 || filtered[0].KeyValue.ID != id {
		t.Fatalf("new name filter did not resolve the id: %+v", filtered)
	}
	_ = json.Unmarshal(serveREST(svc, "GET", "/v1/key-value?name=cache-orig", "").Body.Bytes(), &filtered)
	if len(filtered) != 0 {
		t.Fatalf("old display name should no longer resolve, got %+v", filtered)
	}
}

// TestRenameKeyValueDuplicateRejected pins the workspace-scoped display-name
// uniqueness on rename: renaming one store to a sibling's name in the same
// workspace is a 409/ErrConflict and leaves spec.name untouched. Two stores in
// a different workspace may reuse a name — proven by the cross-workspace helper
// below.
func TestRenameKeyValueDuplicateRejected(t *testing.T) {
	svc, cl := newService()
	ctx := context.Background()
	firstID := createKVForRename(t, svc, "kv-one")
	secondID := createKVForRename(t, svc, "kv-two")

	// Renaming kv-two to kv-one's name collides in the shared (unlabelled) scope.
	name := "kv-one"
	if _, err := svc.UpdateKeyValue(ctx, secondID, KeyValuePatch{Name: &name}); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("duplicate rename: got %v, want ErrConflict", err)
	}

	// REST surfaces the same collision as a 409.
	if w := serveREST(svc, "PATCH", "/v1/key-value/"+secondID, `{"name":"kv-one"}`); w.Code != 409 {
		t.Fatalf("duplicate rename over REST => 409, got %d: %s", w.Code, w.Body.String())
	}

	// spec.name on kv-two is unchanged, and kv-one is still itself.
	var got appv1alpha1.KeyValue
	_ = cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: secondID}, &got)
	if got.Spec.Name != "kv-two" {
		t.Fatalf("rejected rename must not change spec.name, got %q", got.Spec.Name)
	}
	_ = cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: firstID}, &got)
	if got.Spec.Name != "kv-one" {
		t.Fatalf("untouched store spec.name = %q, want kv-one", got.Spec.Name)
	}
}

// TestRenameKeyValueDuplicateAcrossWorkspacesAllowed proves the uniqueness is
// per-workspace: two stores owned by different tenants may carry the same
// display name, so renaming into a name held only in another workspace succeeds.
func TestRenameKeyValueDuplicateAcrossWorkspacesAllowed(t *testing.T) {
	a := sampleKeyValue("red-aaaaaaaaaaaaaaaaaaaa")
	a.Labels = map[string]string{core.LabelTenant: "tea-a"}
	a.Spec.Name = "shared"
	b := sampleKeyValue("red-bbbbbbbbbbbbbbbbbbbb")
	b.Labels = map[string]string{core.LabelTenant: "tea-b"}
	b.Spec.Name = "b-name"
	svc, cl := newService(a, b)
	ctx := context.Background()

	// tea-b's store renames to "shared" — a name only tea-a holds — and it works.
	name := "shared"
	if _, err := svc.UpdateKeyValue(ctx, "red-bbbbbbbbbbbbbbbbbbbb", KeyValuePatch{Name: &name}); err != nil {
		t.Fatalf("cross-workspace name reuse should be allowed, got %v", err)
	}
	var got appv1alpha1.KeyValue
	_ = cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "red-bbbbbbbbbbbbbbbbbbbb"}, &got)
	if got.Spec.Name != "shared" {
		t.Fatalf("cross-workspace rename spec.name = %q, want shared", got.Spec.Name)
	}
}

// TestRenameKeyValueDryRun pins that a dry-run rename previews the new name on
// the same id without persisting spec.name.
func TestRenameKeyValueDryRun(t *testing.T) {
	svc, cl := newService()
	id := createKVForRename(t, svc, "dry-orig")

	w := serveREST(svc, "PATCH", "/v1/key-value/"+id, `{"name":"dry-renamed","dryRun":true}`)
	if w.Code != 200 {
		t.Fatalf("dry-run rename => 200, got %d: %s", w.Code, w.Body.String())
	}
	var view renderKeyValue
	_ = json.Unmarshal(w.Body.Bytes(), &view)
	if view.ID != id || view.Name != "dry-renamed" {
		t.Fatalf("dry-run preview = id:%q name:%q, want id:%q name:dry-renamed", view.ID, view.Name, id)
	}

	// Nothing persisted: spec.name still the original.
	var got appv1alpha1.KeyValue
	_ = cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: id}, &got)
	if got.Spec.Name != "dry-orig" {
		t.Fatalf("dry-run must not persist spec.name, got %q", got.Spec.Name)
	}
}

// TestGraphQLRenameKeyValue proves GraphQL's renameKeyValue reaches the same
// core UpdateKeyValue verb: the display name changes, the id stays put.
func TestGraphQLRenameKeyValue(t *testing.T) {
	svc, cl := newService()
	seedKeyValue(t, cl, "gql-rn") // compact fixture id; spec.name is still explicit
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	res := graphql.Do(graphql.Params{
		Schema:        schema,
		RequestString: `mutation { renameKeyValue(id:"gql-rn", name:"gql-renamed") { id name } }`,
		Context:       context.Background(),
	})
	if len(res.Errors) > 0 {
		t.Fatalf("renameKeyValue: %v", res.Errors)
	}
	obj := res.Data.(map[string]any)["renameKeyValue"].(map[string]any)
	if obj["id"] != "gql-rn" || obj["name"] != "gql-renamed" {
		t.Fatalf("renameKeyValue changed identity/missed name: %+v", obj)
	}
	var got appv1alpha1.KeyValue
	_ = cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "gql-rn"}, &got)
	if got.Name != "gql-rn" || got.Spec.Name != "gql-renamed" {
		t.Fatalf("renameKeyValue should patch only spec.name, got metadata.name=%q spec.name=%q", got.Name, got.Spec.Name)
	}
}

// TestMCPRenameKeyValue proves MCP's rename path (update_key_value's name
// field since w1/m74) reaches the same core
// UpdateKeyValue verb.
func TestMCPRenameKeyValue(t *testing.T) {
	svc, cl := newService()
	seedKeyValue(t, cl, "mcp-rn")

	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	ctx := context.Background()
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatalf("server connect: %v", err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	defer cs.Close()

	res, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "update_key_value",
		Arguments: map[string]any{"keyValueId": "mcp-rn", "name": "mcp-renamed"},
	})
	if err != nil || res.IsError {
		t.Fatalf("update_key_value(name): err=%v isErr=%v", err, res.IsError)
	}
	out := map[string]any{}
	b, _ := json.Marshal(res.StructuredContent)
	_ = json.Unmarshal(b, &out)
	if out["id"] != "mcp-rn" || out["name"] != "mcp-renamed" {
		t.Fatalf("update_key_value(name) changed identity/missed name: %+v", out)
	}
	var got appv1alpha1.KeyValue
	_ = cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "mcp-rn"}, &got)
	if got.Name != "mcp-rn" || got.Spec.Name != "mcp-renamed" {
		t.Fatalf("update_key_value(name) should patch only spec.name, got metadata.name=%q spec.name=%q", got.Name, got.Spec.Name)
	}
}

// seedPrivateKeyValue is seedKeyValue's private twin: a store born with the
// product's default (public:false, no allowlist) and no external host yet —
// exactly the shape the 2026-09-17 CLI sweep could never publish.
func seedPrivateKeyValue(t *testing.T, cl client.Client, name string) {
	t.Helper()
	kv := &appv1alpha1.KeyValue{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
		Spec:       appv1alpha1.KeyValueSpec{Plan: "free", Public: false},
		Status: appv1alpha1.KeyValueStatus{
			Phase: appv1alpha1.KVPhaseReady, Host: name + ".default.svc", Port: 6379,
			SecretName: name,
		},
	}
	sec := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
		Data: map[string][]byte{
			"username": []byte("default"),
			"password": []byte("s3cret"),
			"host":     []byte(name + ".default.svc"),
			"port":     []byte("6379"),
			"uri":      []byte("redis://default:s3cret@" + name + ".default.svc:6379"),
		},
	}
	if err := cl.Create(context.Background(), kv); err != nil {
		t.Fatalf("seed private kv: %v", err)
	}
	if err := cl.Create(context.Background(), sec); err != nil {
		t.Fatalf("seed private kv secret: %v", err)
	}
}

func kvSpec(t *testing.T, cl client.Client, name string) appv1alpha1.KeyValueSpec {
	t.Helper()
	var kv appv1alpha1.KeyValue
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: name}, &kv); err != nil {
		t.Fatalf("get %s: %v", name, err)
	}
	return kv.Spec
}

// TestAllowListWritePublishesAPrivateStore pins w4/m116/t002. A Key Value born
// private (the product default) could never become public: every allowlist
// entry point wrote Spec.IPAllowList and left Spec.Public false, so
// connection-info kept returning only the in-cluster `.svc` host and
// `bex kv-cli` dialed an unroutable name from outside the cluster. Render
// treats adding an inbound rule as the event that enables external access, and
// bex honored that at create only.
//
// Every entry point must converge: the core verb, REST PATCH, the dedicated PUT
// route, GraphQL setKeyValueIpAllowList, and MCP update_key_value.
func TestAllowListWritePublishesAPrivateStore(t *testing.T) {
	entries := []core.IPAllowListEntry{{CIDRBlock: "203.0.113.7/32", Description: "qa-cli-probe"}}

	t.Run("SetIPAllowList", func(t *testing.T) {
		svc, cl := newService()
		seedPrivateKeyValue(t, cl, "pub-core")
		if _, err := svc.SetIPAllowList(context.Background(), "pub-core", entries); err != nil {
			t.Fatalf("SetIPAllowList => %v", err)
		}
		if spec := kvSpec(t, cl, "pub-core"); !spec.Public || len(spec.IPAllowList) != 1 {
			t.Fatalf("allowlist write did not publish: %+v", spec)
		}
	})

	t.Run("UpdateKeyValue", func(t *testing.T) {
		svc, cl := newService()
		seedPrivateKeyValue(t, cl, "pub-patch")
		if _, err := svc.UpdateKeyValue(context.Background(), "pub-patch", KeyValuePatch{IPAllowList: &entries}); err != nil {
			t.Fatalf("UpdateKeyValue => %v", err)
		}
		if spec := kvSpec(t, cl, "pub-patch"); !spec.Public {
			t.Fatalf("PATCH allowlist did not publish: %+v", spec)
		}
	})

	t.Run("REST PATCH", func(t *testing.T) {
		svc, cl := newService()
		seedPrivateKeyValue(t, cl, "pub-rest")
		w := serveREST(svc, "PATCH", "/v1/key-value/pub-rest",
			`{"ipAllowList":[{"cidrBlock":"203.0.113.7/32","description":"qa-cli-probe"}]}`)
		if w.Code != 200 {
			t.Fatalf("PATCH => %d: %s", w.Code, w.Body.String())
		}
		if spec := kvSpec(t, cl, "pub-rest"); !spec.Public {
			t.Fatalf("REST PATCH allowlist did not publish: %+v", spec)
		}
	})

	t.Run("REST PUT ip-allow-list", func(t *testing.T) {
		svc, cl := newService()
		seedPrivateKeyValue(t, cl, "pub-put")
		w := serveREST(svc, "PUT", "/v1/key-value/pub-put/ip-allow-list", `{"cidrs":["203.0.113.7/32"]}`)
		if w.Code != 200 {
			t.Fatalf("PUT => %d: %s", w.Code, w.Body.String())
		}
		if spec := kvSpec(t, cl, "pub-put"); !spec.Public {
			t.Fatalf("PUT allowlist did not publish: %+v", spec)
		}
	})

}

// TestAllowListClearWithdrawsExternalAccess pins Render's explicit clear intent.
// An explicit Bex public override remains available for legacy open endpoints.
func TestAllowListClearWithdrawsExternalAccess(t *testing.T) {
	svc, cl := newService()
	seedPrivateKeyValue(t, cl, "sticky")
	ctx := context.Background()
	entries := []core.IPAllowListEntry{{CIDRBlock: "203.0.113.7/32"}}
	if _, err := svc.UpdateKeyValue(ctx, "sticky", KeyValuePatch{IPAllowList: &entries}); err != nil {
		t.Fatalf("publish => %v", err)
	}

	// Clearing blocks new external connections by withdrawing the route.
	empty := []core.IPAllowListEntry{}
	if _, err := svc.UpdateKeyValue(ctx, "sticky", KeyValuePatch{IPAllowList: &empty}); err != nil {
		t.Fatalf("clear => %v", err)
	}
	if spec := kvSpec(t, cl, "sticky"); spec.Public || len(spec.IPAllowList) != 0 {
		t.Fatalf("clearing the allowlist must withdraw external access: %+v", spec)
	}

	// Explicit public:false retains saved rules.
	if _, err := svc.UpdateKeyValue(ctx, "sticky", KeyValuePatch{IPAllowList: &entries}); err != nil {
		t.Fatalf("re-publish => %v", err)
	}
	off := false
	if _, err := svc.UpdateKeyValue(ctx, "sticky", KeyValuePatch{Public: &off}); err != nil {
		t.Fatalf("withdraw => %v", err)
	}
	if spec := kvSpec(t, cl, "sticky"); spec.Public || len(spec.IPAllowList) != 1 {
		t.Fatalf("explicit withdraw should take the endpoint down and keep the list: %+v", spec)
	}

	// An explicit public:true wins even with no allowlist at all.
	on := true
	if _, err := svc.UpdateKeyValue(ctx, "sticky", KeyValuePatch{Public: &on, IPAllowList: &empty}); err != nil {
		t.Fatalf("explicit publish => %v", err)
	}
	if spec := kvSpec(t, cl, "sticky"); !spec.Public || len(spec.IPAllowList) != 0 {
		t.Fatalf("explicit public must win over the implicit rule: %+v", spec)
	}
}

// TestPublishedStoreGetsAnExternalConnectionString closes the loop the sweep
// actually hit: publishing must change what `bex kv-cli` runs. The CLI executes
// connectionInfo.cliCommand verbatim, and while the store was private that
// command targeted the in-cluster `.svc` host, which does not resolve outside
// the cluster.
func TestPublishedStoreGetsAnExternalConnectionString(t *testing.T) {
	svc, cl := newService()
	seedPrivateKeyValue(t, cl, "connkv")
	ctx := context.Background()

	info, err := svc.KeyValueConnectionInfo(ctx, "connkv")
	if err != nil {
		t.Fatalf("private connection-info => %v", err)
	}
	if info.ExternalConnectionString != "" {
		t.Fatalf("a private store must have no external string: %q", info.ExternalConnectionString)
	}
	if !strings.Contains(info.CLICommand, ".svc") {
		t.Fatalf("private cliCommand should target the internal host: %q", info.CLICommand)
	}

	entries := []core.IPAllowListEntry{{CIDRBlock: "203.0.113.7/32"}}
	if _, err := svc.UpdateKeyValue(ctx, "connkv", KeyValuePatch{IPAllowList: &entries}); err != nil {
		t.Fatalf("publish => %v", err)
	}
	// The operator reports the external host once the spec asks for it; the
	// connection-info read is what must then hand it to the CLI.
	var kv appv1alpha1.KeyValue
	if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "connkv"}, &kv); err != nil {
		t.Fatalf("get: %v", err)
	}
	kv.Status.ExternalHost, kv.Status.TLSListener = "connkv.kv.bex.co", true
	if err := cl.Update(ctx, &kv); err != nil {
		t.Fatalf("status update: %v", err)
	}
	sec := &corev1.Secret{}
	if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "connkv"}, sec); err != nil {
		t.Fatalf("get secret: %v", err)
	}
	sec.Data["externalUri"] = []byte("rediss://default:s3cret@connkv.kv.bex.co:6379")
	if err := cl.Update(ctx, sec); err != nil {
		t.Fatalf("update secret: %v", err)
	}

	info, err = svc.KeyValueConnectionInfo(ctx, "connkv")
	if err != nil {
		t.Fatalf("published connection-info => %v", err)
	}
	if !strings.HasPrefix(info.ExternalConnectionString, "rediss://") {
		t.Fatalf("published store needs an external rediss:// string, got %q", info.ExternalConnectionString)
	}
	if !strings.Contains(info.CLICommand, "connkv.kv.bex.co") {
		t.Fatalf("cliCommand must target the external host once published: %q", info.CLICommand)
	}
}

// w9/m521 (replacing w8/237's withholding): Render answers a public store's
// external URL from the create, before its endpoint accepts connections.
// connection-info does too, with Render's CLI command over it, and
// externalCertificate (w4/m357) says whether the TLS listener is open yet.
func TestConnectionInfoAnswersTheExternalURLBeforeTheTLSListener(t *testing.T) {
	svc, cl := newService()
	seedKeyValue(t, cl, "opening-kv")
	var kv appv1alpha1.KeyValue
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "opening-kv"}, &kv); err != nil {
		t.Fatal(err)
	}
	kv.Status.TLSListener = false
	if err := cl.Update(context.Background(), &kv); err != nil {
		t.Fatal(err)
	}
	read := func() KeyValueConnectionInfo {
		t.Helper()
		var ci KeyValueConnectionInfo
		if err := json.Unmarshal(serveREST(svc, "GET", "/v1/key-value/opening-kv/connection-info", "").Body.Bytes(), &ci); err != nil {
			t.Fatal(err)
		}
		return ci
	}
	readView := func() KeyValueView {
		t.Helper()
		var v KeyValueView
		if err := json.Unmarshal(serveREST(svc, "GET", "/v1/key-value/opening-kv", "").Body.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	const external = "rediss://default:s3cret@opening-kv.kv.bex.co:6379"
	const cli = " REDISCLI_AUTH=s3cret valkey-cli --user default -h opening-kv.kv.bex.co --sni opening-kv.kv.bex.co -p 6379 --tls"
	// w4/m357: the pending endpoint is named on the read and the connection
	// info, so a public store without a listener never reads as reachable.
	if ci := read(); ci.ExternalConnectionString != external || ci.CLICommand != cli || ci.InternalConnectionString == "" ||
		ci.ExternalCertificate != core.ExternalCertificatePending {
		t.Fatalf("listener not open yet: connection-info = %+v, want the external URL, its CLI command and a pending certificate", ci)
	}
	if v := readView(); v.ExternalCertificate != core.ExternalCertificatePending {
		t.Fatalf("listener not open yet: read externalCertificate = %q, want pending", v.ExternalCertificate)
	}
	// Round 254/304: Let's Encrypt refused the order for hours.
	apimeta.SetStatusCondition(&kv.Status.Conditions, metav1.Condition{
		Type: appv1alpha1.ConditionPublicCertificateReady, Status: metav1.ConditionFalse,
		Reason: appv1alpha1.ReasonPublicCertificateRateLimited, Message: "429 urn:ietf:params:acme:error:rateLimited",
	})
	if err := cl.Update(context.Background(), &kv); err != nil {
		t.Fatal(err)
	}
	if ci, v := read(), readView(); ci.ExternalCertificate != core.ExternalCertificateFailed || v.ExternalCertificate != core.ExternalCertificateFailed ||
		!strings.Contains(v.ExternalCertificateReason, "rate limit") || ci.ExternalCertificateReason != v.ExternalCertificateReason ||
		ci.ExternalConnectionString != external || ci.CLICommand != cli {
		t.Fatalf("rate-limited: connection-info = %+v, read = %q / %q", ci, v.ExternalCertificate, v.ExternalCertificateReason)
	}
	kv.Status.TLSListener = true
	// The operator's pass that opens the listener writes the Issued condition
	// with it (setKeyValuePublicCertificate); a listener left serving an
	// expired certificate keeps a False condition instead.
	apimeta.SetStatusCondition(&kv.Status.Conditions, metav1.Condition{
		Type: appv1alpha1.ConditionPublicCertificateReady, Status: metav1.ConditionTrue,
		Reason: appv1alpha1.ReasonPublicCertificateIssued,
	})
	if err := cl.Update(context.Background(), &kv); err != nil {
		t.Fatal(err)
	}
	if ci := read(); ci.ExternalConnectionString != external || ci.CLICommand != cli ||
		ci.ExternalCertificate != core.ExternalCertificatePubliclyTrusted || ci.ExternalCertificateReason != "" {
		t.Fatalf("listener open: connection-info = %+v, want the external URL, --sni command and a trusted certificate", ci)
	}
}
