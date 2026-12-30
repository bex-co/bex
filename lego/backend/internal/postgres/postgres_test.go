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
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"maps"
	"math/big"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	corev1 "k8s.io/api/core/v1"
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

func TestPostgresViewReportsDeletingWhileFinalizerHoldsResource(t *testing.T) {
	now := metav1.Now()
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-delete", DeletionTimestamp: &now},
		Status:     appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseReady},
	}
	if got := pgView(db).Status; got != "deleting" {
		t.Fatalf("deleting Postgres status = %q, want deleting", got)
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

// seedDatabaseCA writes the CNPG-style "<name>-ca" Secret with a freshly
// generated self-signed CA — both ca.crt and ca.key, like the real Secret —
// and returns the certificate PEM so tests can assert exact (and key-free)
// delivery.
func seedDatabaseCA(t *testing.T, cl client.Client, name string) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: name},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		IsCA:                  true,
		KeyUsage:              x509.KeyUsageCertSign,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	sec := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: name + "-ca", Namespace: "default"},
		Data: map[string][]byte{
			"ca.crt": certPEM,
			"ca.key": pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}),
		},
	}
	if err := cl.Create(context.Background(), sec); err != nil {
		t.Fatalf("seed ca secret: %v", err)
	}
	return string(certPEM)
}

// seedDatabase adds a Ready public Database + its CNPG-style "<name>-app" Secret.
func seedDatabase(t *testing.T, cl client.Client, name string) {
	t.Helper()
	seedDatabaseCA(t, cl, name)
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
		Spec:       appv1alpha1.DatabaseSpec{Plan: "free", Public: true},
		Status: appv1alpha1.DatabaseStatus{
			Phase: appv1alpha1.DBPhaseReady, Host: name + "-rw.default.svc", Port: 5432,
			SecretName: name + "-app", ExternalHost: name + ".db.bex.co",
		},
	}
	dbn := appv1alpha1.DefaultPostgresDatabaseName(name)
	sec := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: name + "-app", Namespace: "default"},
		Data: map[string][]byte{
			"username": []byte(dbn + "_user"),
			"password": []byte("s3cret"),
			"dbname":   []byte(dbn),
			"uri":      []byte("postgresql://" + dbn + "_user:s3cret@" + name + "-rw.default:5432/" + dbn),
		},
	}
	if err := cl.Create(context.Background(), db); err != nil {
		t.Fatalf("seed db: %v", err)
	}
	if err := cl.Create(context.Background(), sec); err != nil {
		t.Fatalf("seed secret: %v", err)
	}
}

func TestRESTPostgresCRUD(t *testing.T) {
	svc, cl := newService()
	svc.Workspace = fakeWorkspace{"user-a": "tea-a"}
	svc.Environments = &fixedCreateEnvironment{assignment: core.EnvironmentAssignment{ID: "env-staging", ProjectID: "prj-platform", WorkspaceID: "tea-a"}}

	// create — Render: 201; hyphenated name normalizes.
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/postgres", strings.NewReader(`{"name":"pg-test","version":"16","plan":"free","public":true,"environmentId":"env-staging"}`))
	mux.ServeHTTP(w, req.WithContext(ctxAs("user-a")))
	if w.Code != 201 {
		t.Fatalf("create => 201, got %d: %s", w.Code, w.Body.String())
	}
	var pg PostgresView
	_ = json.Unmarshal(w.Body.Bytes(), &pg)
	// The database is named after the instance, as on Render (w8-routine/475);
	// its owner pg_test_user would be a reserved pg_ role, so it is prefixed.
	if !strings.HasPrefix(pg.ID, "dpg-") || pg.Name != "pg-test" || pg.DatabaseName != "pg_test" || pg.DatabaseUser != "db_"+pg.DatabaseName+"_user" || pg.Plan != "free" || !pg.Public || pg.ProjectID != "prj-platform" || pg.EnvironmentID != "env-staging" {
		t.Fatalf("normalized names/spec wrong: %+v", pg)
	}
	var got appv1alpha1.Database
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "tea-a", Name: pg.ID}, &got); err != nil {
		t.Fatalf("db CR not created: %v", err)
	}
	if got.Spec.Name != "pg-test" {
		t.Fatalf("spec.name = %q, want pg-test", got.Spec.Name)
	}
	if got.Labels[core.LabelProject] != "prj-platform" || got.Labels[core.LabelEnvironment] != "env-staging" {
		t.Fatalf("db environment labels = %v", got.Labels)
	}

	// list — Render's cursor envelope ({postgres, cursor} per item, RC3):
	// decode into the wrapper shape and check the nested record's real
	// fields, not just the array length (a bare-array/wrong-shape regression
	// would still produce a length-1 slice of zero-value structs and pass a
	// length-only check).
	var list []postgresWithCursor
	_ = json.Unmarshal(serveREST(svc, "GET", "/v1/postgres", "").Body.Bytes(), &list)
	if len(list) != 1 || list[0].Postgres.ID != pg.ID || list[0].Cursor != pg.ID {
		t.Fatalf("list => one {postgres,cursor} entry for pg-test, got %+v", list)
	}
	if serveREST(svc, "GET", "/v1/postgres/"+pg.ID, "").Code != 200 {
		t.Fatal("get failed")
	}
	if serveREST(svc, "GET", "/v1/postgres/nope", "").Code != 404 {
		t.Error("unknown => 404")
	}
	if serveREST(svc, "DELETE", "/v1/postgres/"+pg.ID, "").Code != 204 {
		t.Error("delete => 204")
	}
	if serveREST(svc, "GET", "/v1/postgres/"+pg.ID, "").Code != 404 {
		t.Error("deleted db should be gone")
	}
}

func TestPostgresListPaginationAcrossRESTAndGraphQL(t *testing.T) {
	svc, cl := newService()
	for i := 22; i >= 0; i-- { // deliberately seed opposite cursor order
		seedDatabase(t, cl, fmt.Sprintf("pg-%02d", i))
	}

	ctx := context.Background()
	all, err := svc.ListPostgres(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	// Render pages by default: omitted params are the first page of 20 in the
	// stable id order every page continues (w8/191), not the whole list.
	slices.SortFunc(all, func(a, b PostgresView) int { return strings.Compare(a.ID, b.ID) })
	wantBody, _ := json.Marshal(svc.toPostgresList(ctx, all[:core.DefaultPageLimit]))
	wantBody = append(wantBody, '\n')
	omitted := serveREST(svc, http.MethodGet, "/v1/postgres", "")
	if !bytes.Equal(omitted.Body.Bytes(), wantBody) {
		t.Fatalf("omitted params are not the first default page\ngot:  %.400s\nwant: %.400s", omitted.Body.Bytes(), wantBody)
	}
	var walked []string
	cursor := ""
	var firstREST []string
	for {
		path := "/v1/postgres?limit=7"
		if cursor != "" {
			path += "&cursor=" + cursor
		}
		var page []postgresWithCursor
		if err := json.Unmarshal(serveREST(svc, http.MethodGet, path, "").Body.Bytes(), &page); err != nil {
			t.Fatalf("decode %s: %v", path, err)
		}
		if len(page) == 0 {
			break
		}
		ids := make([]string, 0, len(page))
		for _, item := range page {
			if item.Cursor != item.Postgres.ID {
				t.Fatalf("cursor %q != postgres id %q", item.Cursor, item.Postgres.ID)
			}
			ids = append(ids, item.Postgres.ID)
		}
		if firstREST == nil {
			firstREST = slices.Clone(ids)
		}
		walked = append(walked, ids...)
		cursor = page[len(page)-1].Cursor
	}
	wantIDs := make([]string, 23)
	for i := range wantIDs {
		wantIDs[i] = fmt.Sprintf("pg-%02d", i)
	}
	if !slices.Equal(walked, wantIDs) {
		t.Fatalf("REST page walk = %v, want every id once in %v", walked, wantIDs)
	}
	var pastEnd []postgresWithCursor
	_ = json.Unmarshal(serveREST(svc, http.MethodGet, "/v1/postgres?limit=7&cursor=does-not-exist", "").Body.Bytes(), &pastEnd)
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
		raw := res.Data.(map[string]any)["databases"].([]any)
		ids := make([]string, 0, len(raw))
		for _, item := range raw {
			ids = append(ids, item.(map[string]any)["id"].(string))
		}
		return ids
	}
	if got := gqlIDs(`{ databases { id } }`); len(got) != len(wantIDs) {
		t.Fatalf("omitted GraphQL args returned %d items, want full %d", len(got), len(wantIDs))
	}
	firstGQL := gqlIDs(`{ databases(limit: 7) { id } }`)
	if !slices.Equal(firstGQL, firstREST) {
		t.Fatalf("first REST/GQL pages drift: REST=%v GQL=%v", firstREST, firstGQL)
	}
	if got := gqlIDs(`{ databases(cursor: "pg-06", limit: 7) { id } }`); !slices.Equal(got, wantIDs[7:14]) {
		t.Fatalf("second GraphQL page = %v, want %v", got, wantIDs[7:14])
	}
	// A deleted instance's id pages as the empty tail; a cursor that names
	// no instance and is no id of one the list could not have issued (w6/392).
	if got := gqlIDs(`{ databases(cursor: "dpg-d0000000000000000000", limit: 7) { id } }`); len(got) != 0 {
		t.Fatalf("a deleted instance's GraphQL cursor = %v, want empty page", got)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: `{ databases(cursor: "does-not-exist", limit: 7) { id } }`})
	if len(res.Errors) != 1 || res.Errors[0].Message != `invalid cursor: "does-not-exist"` {
		t.Fatalf("unknown GraphQL cursor = %v, want invalid cursor", res.Errors)
	}
}

// TestRESTCreatePostgresIPAllowListWireShape covers the other bug found live
// against the real render-oss/cli: `postgres create --ip-allow-list ...`
// sends Render's {cidrBlock,description} object array
// (cli/pkg/client/types_gen.go's CidrBlockAndDescription), but a prior
// version of CreatePostgresRequest.IPAllowList was a bare []string — decoding
// an object array into []string failed the whole request body decode
// ("bad request body"), so the flag was unusable end to end.
func TestRESTCreatePostgresIPAllowListWireShape(t *testing.T) {
	svc, _ := newService()
	w := serveREST(svc, "POST", "/v1/postgres",
		`{"name":"pg-ipal","version":"16","plan":"free","region":"oregon","ipAllowList":[{"cidrBlock":"10.0.0.0/8","description":"internal"}]}`)
	if w.Code != 201 {
		t.Fatalf("create with object-array ipAllowList => 201, got %d: %s", w.Code, w.Body.String())
	}
	var pg PostgresView
	_ = json.Unmarshal(w.Body.Bytes(), &pg)
	// Both fields round-trip: the description persists on the CR (w4/m24), no
	// longer accepted-but-dropped.
	if len(pg.IPAllowList) != 1 || pg.IPAllowList[0].CIDRBlock != "10.0.0.0/8" || pg.IPAllowList[0].Description != "internal" {
		t.Errorf("ipAllowList in create response = %+v, want one {10.0.0.0/8, internal} entry", pg.IPAllowList)
	}

	// a bad CIDR inside a well-formed entry is still rejected.
	w = serveREST(svc, "POST", "/v1/postgres",
		`{"name":"pg-ipal-bad","version":"16","plan":"free","ipAllowList":[{"cidrBlock":"nonsense"}]}`)
	if w.Code != 400 {
		t.Errorf("create with a bad CIDR => 400, got %d: %s", w.Code, w.Body.String())
	}
}

func TestRESTPostgresPublicDefaultIsAdapterSpecific(t *testing.T) {
	// This fragment-level matrix also pins the decoder's null-as-omission
	// behavior. The composed Render API rejects null allowlists at its schema
	// boundary before invoking this adapter.
	// wantCIDRs is what the database reads back (its effective external
	// access, w4/m315); storedCIDRs is what it saves.
	all := []string{"0.0.0.0/0", "::/0"}
	tests := []struct {
		name, fields           string
		wantPublic             bool
		wantCIDRs, storedCIDRs []string
	}{
		{"omitted", "", true, all, all},
		{"null", `,"ipAllowList":null`, true, all, all},
		{"empty", `,"ipAllowList":[]`, false, nil, nil},
		{"restricted", `,"ipAllowList":[{"cidrBlock":"192.0.2.0/24"}]`, true, []string{"192.0.2.0/24"}, []string{"192.0.2.0/24"}},
		{"private", `,"public":false`, false, nil, nil},
		{"public", `,"public":true`, true, all, all},
		{"public-empty-override", `,"public":true,"ipAllowList":[]`, true, all, nil},
		{"private-rules-override", `,"public":false,"ipAllowList":[{"cidrBlock":"192.0.2.0/24"}]`, false, nil, []string{"192.0.2.0/24"}},
		{"private-null", `,"public":false,"ipAllowList":null`, false, nil, nil},
		{"public-null", `,"public":true,"ipAllowList":null`, true, all, all},
		{"private-empty", `,"public":false,"ipAllowList":[]`, false, nil, nil},
		{"public-rules", `,"public":true,"ipAllowList":[{"cidrBlock":"192.0.2.0/24"}]`, true, []string{"192.0.2.0/24"}, []string{"192.0.2.0/24"}},
	}
	for _, tt := range tests {
		for _, preview := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/preview=%v", tt.name, preview), func(t *testing.T) {
				svc, k8s := newService()
				path := "/v1/postgres"
				wantStatus := http.StatusCreated
				if preview {
					path += "?dryRun=true"
					wantStatus = http.StatusOK
				}
				w := serveREST(svc, http.MethodPost, path, `{"name":"pg-default","version":"16"`+tt.fields+`}`)
				if w.Code != wantStatus {
					t.Fatalf("create = %d: %s", w.Code, w.Body.String())
				}
				var pg PostgresView
				if err := json.Unmarshal(w.Body.Bytes(), &pg); err != nil {
					t.Fatal(err)
				}
				gotCIDRs := core.AllowListCIDRs(pg.IPAllowList)
				if pg.Public != tt.wantPublic || !slices.Equal(gotCIDRs, tt.wantCIDRs) {
					t.Fatalf("public=%v rules=%v, want public=%v rules=%v", pg.Public, gotCIDRs, tt.wantPublic, tt.wantCIDRs)
				}
				if _, ok := decodeMap(t, w.Body.Bytes())["ipAllowList"].([]any); !ok {
					t.Fatal("create ipAllowList must be an array, including when empty")
				}
				var databases appv1alpha1.DatabaseList
				if err := k8s.List(context.Background(), &databases); err != nil {
					t.Fatal(err)
				}
				if preview {
					if len(databases.Items) != 0 {
						t.Fatal("preview persisted database")
					}
					return
				}
				if len(databases.Items) != 1 {
					t.Fatalf("persisted %d databases", len(databases.Items))
				}
				db := databases.Items[0]
				if stored := core.AllowListCIDRs(core.AllowListFromSpec(db.Spec.IPAllowList)); db.Spec.Public != pg.Public || !slices.Equal(stored, tt.storedCIDRs) {
					t.Fatalf("persisted public=%v rules=%v, want public=%v rules=%v", db.Spec.Public, stored, pg.Public, tt.storedCIDRs)
				}
				readback := serveREST(svc, http.MethodGet, "/v1/postgres/"+pg.ID, "")
				if readback.Code != http.StatusOK {
					t.Fatalf("get = %d: %s", readback.Code, readback.Body.String())
				}
				var got PostgresView
				if err := json.Unmarshal(readback.Body.Bytes(), &got); err != nil {
					t.Fatal(err)
				}
				if got.Public != pg.Public || !reflect.DeepEqual(got.IPAllowList, pg.IPAllowList) {
					t.Fatal("GET access intent disagrees with create response")
				}
				if _, ok := decodeMap(t, readback.Body.Bytes())["ipAllowList"].([]any); !ok {
					t.Fatal("GET ipAllowList must be an array, including when empty")
				}
			})
		}
	}

	// The Core verb itself takes what its adapter resolved: a zero request is
	// private. Every adapter resolves omission first (CreateExposure, w4/553).
	svc, _ := newService()
	pg, err := svc.CreatePostgres(context.Background(), CreatePostgresRequest{Name: "shared-default"})
	if err != nil {
		t.Fatal(err)
	}
	if pg.Public || len(pg.IPAllowList) != 0 {
		t.Fatal("native create defaults changed")
	}
}

func TestCreatePostgresPhysicalIdentifierAdapterParity(t *testing.T) {
	const databaseName = "orders_data"
	const databaseUser = "orders_owner"

	restService, restClient := newService()
	rest := serveREST(restService, http.MethodPost, "/v1/postgres",
		`{"name":"orders-rest","version":"16","databaseName":"orders_data","databaseUser":"orders_owner"}`)
	if rest.Code != http.StatusCreated {
		t.Fatalf("REST create = %d: %s", rest.Code, rest.Body.String())
	}
	var restView PostgresView
	if err := json.Unmarshal(rest.Body.Bytes(), &restView); err != nil {
		t.Fatal(err)
	}
	var restDB appv1alpha1.Database
	if err := restClient.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: restView.ID}, &restDB); err != nil {
		t.Fatal(err)
	}

	gqlService, gqlClient := newService()
	gqlSchema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: gqlService.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: gqlService.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	gqlResult := graphql.Do(graphql.Params{Schema: gqlSchema, Context: context.Background(), RequestString: `
		mutation { createDatabase(name:"orders-gql", databaseName:"orders_data", databaseUser:"orders_owner") {
			id databaseName databaseUser
		} }`})
	if len(gqlResult.Errors) != 0 {
		t.Fatalf("GraphQL create: %v", gqlResult.Errors)
	}
	gqlView := gqlResult.Data.(map[string]any)["createDatabase"].(map[string]any)
	var gqlDB appv1alpha1.Database
	if err := gqlClient.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: gqlView["id"].(string)}, &gqlDB); err != nil {
		t.Fatal(err)
	}

	mcpService, mcpKubeClient := newService()
	mcpCall, cleanup := pgMCPClient(t, mcpService)
	defer cleanup()
	mcpView := mcpCall("create_postgres", map[string]any{
		"version": 16,
		"name":    "orders-mcp", "databaseName": databaseName, "databaseUser": databaseUser,
	})
	var mcpDB appv1alpha1.Database
	if err := mcpKubeClient.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: mcpView["id"].(string)}, &mcpDB); err != nil {
		t.Fatal(err)
	}

	if restView.DatabaseName != databaseName || restView.DatabaseUser != databaseUser ||
		gqlView["databaseName"] != databaseName || gqlView["databaseUser"] != databaseUser ||
		mcpView["databaseName"] != databaseName || mcpView["databaseUser"] != databaseUser {
		t.Fatalf("adapter readback drift: REST=%+v GraphQL=%v MCP=%v", restView, gqlView, mcpView)
	}
	for surface, db := range map[string]appv1alpha1.Database{"REST": restDB, "GraphQL": gqlDB, "MCP": mcpDB} {
		if db.Spec.DatabaseName != databaseName || db.Spec.DatabaseUser != databaseUser {
			t.Errorf("%s CR physical identifiers = %q/%q", surface, db.Spec.DatabaseName, db.Spec.DatabaseUser)
		}
	}
}

// w8-routine/475: an omitted databaseName and user are named after the
// instance, as Render generates them "based on name", and persisted in the
// spec; a supplied databaseName alone is kept and owns `<it>_user`; a supplied
// user alone is kept beside a generated database.
func TestCreatePostgresPhysicalIdentifierDefaults(t *testing.T) {
	svc, cl := newService()
	persisted := func(id string) appv1alpha1.DatabaseSpec {
		t.Helper()
		var d appv1alpha1.Database
		if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: id}, &d); err != nil {
			t.Fatal(err)
		}
		return d.Spec
	}
	neither, err := svc.CreatePostgres(context.Background(), CreatePostgresRequest{Name: "qa-20261221-pg", Plan: "basic-256mb"})
	if err != nil {
		t.Fatal(err)
	}
	if neither.DatabaseName != "qa_20261221_pg" || neither.DatabaseUser != neither.DatabaseName+"_user" {
		t.Fatalf("omitted name and user = %q/%q; want qa_20261221_pg and <it>_user", neither.DatabaseName, neither.DatabaseUser)
	}
	if spec := persisted(neither.ID); spec.DatabaseName != neither.DatabaseName || spec.DatabaseUser != neither.DatabaseUser {
		t.Fatalf("persisted %q/%q, answered %q/%q", spec.DatabaseName, spec.DatabaseUser, neither.DatabaseName, neither.DatabaseUser)
	}

	onlyDB, err := svc.CreatePostgres(context.Background(), CreatePostgresRequest{Name: "only-db", Plan: "basic-256mb", DatabaseName: "orders"})
	if err != nil {
		t.Fatal(err)
	}
	if onlyDB.DatabaseName != "orders" || onlyDB.DatabaseUser != "orders_user" {
		t.Fatalf("database-only defaults = %q/%q; want orders/orders_user", onlyDB.DatabaseName, onlyDB.DatabaseUser)
	}
	if spec := persisted(onlyDB.ID); spec.DatabaseName != "orders" || spec.DatabaseUser != "orders_user" {
		t.Fatalf("database-only persisted %q/%q", spec.DatabaseName, spec.DatabaseUser)
	}

	onlyUser, err := svc.CreatePostgres(context.Background(), CreatePostgresRequest{Name: "only-user", Plan: "basic-256mb", DatabaseUser: "reporter"})
	if err != nil {
		t.Fatal(err)
	}
	if onlyUser.DatabaseName != "only_user" || onlyUser.DatabaseUser != "reporter" {
		t.Fatalf("user-only defaults = %q/%q", onlyUser.DatabaseName, onlyUser.DatabaseUser)
	}

	// A Database created before w8-routine/475 has neither field and keeps
	// reading the id-based pair it was created with.
	if err := cl.Create(context.Background(), &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-legacy", Namespace: "default"},
		Spec:       appv1alpha1.DatabaseSpec{Name: "legacy", Plan: "basic-256mb"},
	}); err != nil {
		t.Fatal(err)
	}
	legacy, err := svc.GetPostgres(context.Background(), "dpg-legacy")
	if err != nil {
		t.Fatal(err)
	}
	if legacy.DatabaseName != "dpg_legacy" || legacy.DatabaseUser != "dpg_legacy_user" {
		t.Fatalf("legacy database reads %q/%q; want dpg_legacy/dpg_legacy_user", legacy.DatabaseName, legacy.DatabaseUser)
	}

	bad := serveREST(svc, http.MethodPost, "/v1/postgres", `{"name":"bad-ident","version":"16","databaseName":"Bad-Name"}`)
	if bad.Code != http.StatusBadRequest || !strings.Contains(bad.Body.String(), "POSTGRES_IDENTIFIER_INVALID") {
		t.Fatalf("invalid physical identifier = %d: %s", bad.Code, bad.Body.String())
	}
}

func TestCreatePostgresIPAllowListAdapterParity(t *testing.T) {
	want := core.IPAllowListEntry{CIDRBlock: "203.0.113.0/24", Description: "office"}

	restService, restClient := newService()
	rest := serveREST(restService, "POST", "/v1/postgres",
		`{"name":"acl-rest","version":"16","ipAllowList":[{"cidrBlock":"203.0.113.0/24","description":"office"}]}`)
	if rest.Code != http.StatusCreated {
		t.Fatalf("REST create = %d: %s", rest.Code, rest.Body.String())
	}
	var restView PostgresView
	if err := json.Unmarshal(rest.Body.Bytes(), &restView); err != nil {
		t.Fatal(err)
	}

	gqlService, gqlClient := newService()
	gqlSchema, err := pgGQLSchema(gqlService)
	if err != nil {
		t.Fatal(err)
	}
	gqlResult := graphql.Do(graphql.Params{Schema: gqlSchema, Context: context.Background(), RequestString: `
		mutation { createDatabase(name:"acl-gql", ipAllowListEntries:[{cidrBlock:"203.0.113.0/24", description:"office"}]) {
			id public
			ipAllowListEntries { cidrBlock description }
		} }`})
	if len(gqlResult.Errors) != 0 {
		t.Fatalf("GraphQL create: %v", gqlResult.Errors)
	}
	gqlView := gqlResult.Data.(map[string]any)["createDatabase"].(map[string]any)
	gqlEntries := gqlView["ipAllowListEntries"].([]any)

	mcpService, mcpClient := newService()
	mcpCall, cleanup := pgMCPClient(t, mcpService)
	defer cleanup()
	mcpView := mcpCall("create_postgres", map[string]any{
		"version":            16,
		"name":               "acl-mcp",
		"ipAllowListEntries": []any{map[string]any{"cidrBlock": "203.0.113.0/24", "description": "office"}},
	})
	mcpEntries := mcpView["ipAllowList"].([]any)

	// Every adapter publishes a create that omits `public`, as Render does
	// (w2/038, w4/553), so each reads its saved rule back, description included.
	wantEntry := map[string]any{"cidrBlock": want.CIDRBlock, "description": want.Description}
	if len(restView.IPAllowList) != 1 || restView.IPAllowList[0] != want ||
		len(gqlEntries) != 1 || !maps.Equal(gqlEntries[0].(map[string]any), wantEntry) ||
		len(mcpEntries) != 1 || !maps.Equal(mcpEntries[0].(map[string]any), wantEntry) {
		t.Fatalf("create allowlist readback: REST=%+v GraphQL=%v MCP=%v", restView.IPAllowList, gqlEntries, mcpEntries)
	}

	if !restView.Public || gqlView["public"] != true || mcpView["public"] != true {
		t.Fatalf("create publication defaults drifted: REST=%v GraphQL=%v MCP=%v", restView.Public, gqlView["public"], mcpView["public"])
	}
	for _, created := range []struct {
		name       string
		client     client.Client
		id         string
		wantPublic bool
	}{
		{"REST", restClient, restView.ID, true},
		{"GraphQL", gqlClient, gqlView["id"].(string), true},
		{"MCP", mcpClient, mcpView["id"].(string), true},
	} {
		stored := getDatabase(t, created.client, created.id)
		if stored.Spec.Public != created.wantPublic || !slices.Equal(core.AllowListFromSpec(stored.Spec.IPAllowList), []core.IPAllowListEntry{want}) {
			t.Fatalf("%s persisted public=%v rules=%v", created.name, stored.Spec.Public, stored.Spec.IPAllowList)
		}
	}

	// Omission resolves as REST's does: public, with both unrestricted rules
	// saved; an explicitly empty list or public:false keeps it private.
	on, off := true, false
	for _, tc := range []struct {
		name       string
		public     *bool
		withRules  bool
		emptyArg   string // an explicitly empty list in this argument
		wantPublic bool
		wantRules  int
	}{
		{"omitted", nil, false, "", true, 2},
		{"omitted-empty-list", nil, false, "ipAllowList", false, 0},
		{"omitted-empty-entries", nil, false, "ipAllowListEntries", false, 0},
		{"omitted-rules", nil, true, "", true, 1},
		{"private-empty", &off, false, "", false, 0},
		{"public-empty", &on, false, "", true, 2},
		{"private-rules", &off, true, "", false, 1},
		{"public-rules", &on, true, "", true, 1},
	} {
		t.Run("native/"+tc.name, func(t *testing.T) {
			name := "native-" + tc.name
			// A paid plan: these subtests share the surfaces' workspaces,
			// which already hold the free database the first half created.
			args := map[string]any{"name": name, "plan": "basic-256mb", "version": 16}
			gqlArgs := fmt.Sprintf("name:%q", name) + `, plan:"basic-256mb"`
			if tc.public != nil {
				args["public"] = *tc.public
				gqlArgs += fmt.Sprintf(", public:%v", *tc.public)
			}
			if tc.withRules {
				args["ipAllowListEntries"] = []core.IPAllowListEntry{want}
				gqlArgs += `, ipAllowListEntries:[{cidrBlock:"203.0.113.0/24", description:"office"}]`
			}
			if tc.emptyArg != "" {
				args[tc.emptyArg] = []any{}
				gqlArgs += ", " + tc.emptyArg + ":[]"
			}
			wantPublic, wantRules := tc.wantPublic, tc.wantRules
			result := graphql.Do(graphql.Params{Schema: gqlSchema, Context: context.Background(),
				RequestString: `mutation { createDatabase(` + gqlArgs + `) { id public } }`})
			if len(result.Errors) != 0 {
				t.Fatalf("GraphQL create: %v", result.Errors)
			}
			gql := result.Data.(map[string]any)["createDatabase"].(map[string]any)
			mcp := mcpCall("create_postgres", args)
			for _, created := range []struct {
				name   string
				client client.Client
				view   map[string]any
			}{
				{"GraphQL", gqlClient, gql},
				{"MCP", mcpClient, mcp},
			} {
				stored := getDatabase(t, created.client, created.view["id"].(string))
				if created.view["public"] != wantPublic || stored.Spec.Public != wantPublic || len(stored.Spec.IPAllowList) != wantRules {
					t.Fatalf("%s create: public=%v stored public=%v rules=%v, want public=%v rule count=%d", created.name, created.view["public"], stored.Spec.Public, stored.Spec.IPAllowList, wantPublic, wantRules)
				}
				if wantRules == 2 && !slices.Equal(core.AllowListFromSpec(stored.Spec.IPAllowList), core.UnrestrictedAllowList()) {
					t.Fatalf("%s create saved %v, want 0.0.0.0/0 and ::/0", created.name, stored.Spec.IPAllowList)
				}
			}
		})
	}

	badClient, cleanupBad := pgMCPSession(t, mcpService)
	defer cleanupBad()
	for _, public := range []string{"omitted", "false", "true"} {
		t.Run("invalid/"+public, func(t *testing.T) {
			before := []int{countDatabases(t, restClient), countDatabases(t, gqlClient), countDatabases(t, mcpClient)}
			restPublic, gqlPublic := "", ""
			args := map[string]any{"name": "bad-mcp-" + public, "version": 16, "ipAllowList": []string{"not-a-cidr"}}
			if public != "omitted" {
				restPublic = `,"public":` + public
				gqlPublic = ",public:" + public
				args["public"] = public == "true"
			}
			badREST := serveREST(restService, "POST", "/v1/postgres", `{"name":"bad-rest-`+public+`","version":"16","ipAllowList":[{"cidrBlock":"not-a-cidr"}]`+restPublic+`}`)
			badGQL := graphql.Do(graphql.Params{Schema: gqlSchema, Context: context.Background(),
				RequestString: `mutation { createDatabase(name:"bad-gql-` + public + `", ipAllowList:["not-a-cidr"]` + gqlPublic + `) { id } }`})
			badMCP, err := badClient.CallTool(context.Background(), &mcp.CallToolParams{Name: "create_postgres", Arguments: args})
			if err != nil {
				t.Fatal(err)
			}
			mcpErrorText := ""
			if len(badMCP.Content) > 0 {
				if text, ok := badMCP.Content[0].(*mcp.TextContent); ok {
					mcpErrorText = text.Text
				}
			}
			if badREST.Code != http.StatusBadRequest || len(badGQL.Errors) != 1 || !badMCP.IsError ||
				!strings.Contains(badREST.Body.String(), "CIDR") ||
				!strings.Contains(badGQL.Errors[0].Message, "CIDR") || !strings.Contains(mcpErrorText, "CIDR") {
				t.Fatalf("invalid CIDR mismatch: REST=%d %s GraphQL=%v MCP=%+v", badREST.Code, badREST.Body.String(), badGQL.Errors, badMCP)
			}
			after := []int{countDatabases(t, restClient), countDatabases(t, gqlClient), countDatabases(t, mcpClient)}
			if !slices.Equal(before, after) {
				t.Fatalf("invalid CIDR created databases: REST/GraphQL/MCP before=%v after=%v", before, after)
			}
		})
	}
}

func TestRESTPostgresConnectionInfo(t *testing.T) {
	svc, cl := newService()
	seedDatabase(t, cl, "conn-db")

	var ci PostgresConnectionInfo
	_ = json.Unmarshal(serveREST(svc, "GET", "/v1/postgres/conn-db/connection-info", "").Body.Bytes(), &ci)
	if ci.Password != "s3cret" {
		t.Errorf("password = %q", ci.Password)
	}
	// w6/m93: the internal string's host must be the operator's canonical
	// ".svc"-qualified Status.Host — the same host PSQLCommand prints — not
	// CNPG's 2-label "uri" spelling. The seeded fixture deliberately carries
	// both forms so this asserts the divergence is gone.
	if ci.InternalConnectionString != "postgresql://conn_db_user:s3cret@conn-db-rw.default.svc:5432/conn_db" {
		t.Errorf("internal = %q", ci.InternalConnectionString)
	}

	want := "postgresql://conn_db_user:s3cret@conn-db.db.bex.co:5432/conn_db?sslmode=verify-full"
	if ci.ExternalConnectionString != want {
		t.Errorf("external = %q", ci.ExternalConnectionString)
	}
	if ci.PSQLCommand == "" {
		t.Error("psqlCommand empty")
	}
}

func TestRESTPostgresConnectionInfoRejectsMissingPublicEdge(t *testing.T) {
	svc, cl := newService()
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "edge-pending", Namespace: "default"},
		Spec:       appv1alpha1.DatabaseSpec{Plan: "free", Public: true},
		Status: appv1alpha1.DatabaseStatus{
			Phase: appv1alpha1.DBPhaseReady, SecretName: "edge-pending-app",
		},
	}
	sec := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "edge-pending-app", Namespace: "default"},
		Data: map[string][]byte{
			"username": []byte("user"), "password": []byte("must-not-leak"),
			"dbname": []byte("db"), "uri": []byte("postgresql://must-not-leak@internal/db"),
		},
	}
	if err := cl.Create(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	if err := cl.Create(context.Background(), sec); err != nil {
		t.Fatal(err)
	}

	// The message names no operator setting the customer cannot change (w32/126).
	w := serveREST(svc, http.MethodGet, "/v1/postgres/edge-pending/connection-info", "")
	if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "this installation has no external endpoint for Postgres") ||
		strings.Contains(w.Body.String(), "BEX_DB_DOMAIN") {
		t.Fatalf("missing public edge = %d %s, want a 503 that names no operator variable", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "must-not-leak") {
		t.Fatalf("missing-edge response leaked credentials: %s", w.Body.String())
	}
}

func TestGraphQLPostgres(t *testing.T) {
	svc, cl := newService()
	seedDatabase(t, cl, "gql-db")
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

	if len(run(`{ databases { id databaseName status } }`)["databases"].([]any)) != 1 {
		t.Fatal("databases want 1")
	}
	ci := run(`{ databaseConnectionInfo(id:"gql-db") { externalConnectionString password } }`)["databaseConnectionInfo"].(map[string]any)
	if ci["password"] != "s3cret" || ci["externalConnectionString"] == "" {
		t.Fatalf("connection info: %+v", ci)
	}
	renamed := run(`mutation { renameDatabase(id:"gql-db", name:"gql-renamed") { id name databaseName } }`)["renameDatabase"].(map[string]any)
	if renamed["id"] != "gql-db" || renamed["name"] != "gql-renamed" || renamed["databaseName"] != "gql_db" {
		t.Fatalf("renameDatabase changed identity/physical name: %+v", renamed)
	}
	svc.Workspace = fakeWorkspace{"user-a": "tea-a"}
	svc.Environments = &fixedCreateEnvironment{assignment: core.EnvironmentAssignment{ID: "env-staging", ProjectID: "prj-platform", WorkspaceID: "tea-a"}}
	created := run(`mutation { createDatabase(name:"gql-new", plan:"basic-1gb", environmentId:"env-staging") { id name databaseName projectId environmentId } }`)["createDatabase"].(map[string]any)
	if !strings.HasPrefix(created["id"].(string), "dpg-") || created["name"] != "gql-new" || created["projectId"] != "prj-platform" || created["environmentId"] != "env-staging" {
		t.Fatalf("createDatabase association = %+v", created)
	}
	var made appv1alpha1.Database
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "tea-a", Name: created["id"].(string)}, &made); err != nil || made.Spec.Plan != "basic-1gb" || made.Spec.Name != "gql-new" {
		t.Fatalf("createDatabase did not create the CR with plan: %v %+v", err, made.Spec)
	}

	// databaseInstanceTypes surfaces the shared Postgres catalog (w5/m8) — the
	// create dialog's plan picker source, never a hardcoded ladder.
	tt := run(`{ databaseInstanceTypes { id name cpu memory storageGB maxConnections } }`)["databaseInstanceTypes"].([]any)
	if len(tt) == 0 {
		t.Fatal("databaseInstanceTypes want >=1")
	}
	first := tt[0].(map[string]any)
	if first["id"] != "free" || first["name"] != "Free" {
		t.Fatalf("first tier = %+v, want free/Free", first)
	}
	// w6/138: every plan carries the connection limit its server enforces
	// (tiers.Postgres), the "Limit" beside Render's Active Connections chart.
	for _, raw := range tt {
		it := raw.(map[string]any)
		id, _ := it["id"].(string)
		tier, ok := tiers.Postgres.ByID(id)
		if !ok {
			t.Fatalf("databaseInstanceTypes lists %q, which tiers.Postgres does not", id)
		}
		if got, _ := it["maxConnections"].(int); got != int(tier.MaxConnections) || got <= 0 {
			t.Errorf("%s maxConnections = %v, want tiers' %d", id, it["maxConnections"], tier.MaxConnections)
		}
		// Render's figure for every plan under 8 GB of RAM.
		if id == "basic-1gb" && it["maxConnections"] != 100 {
			t.Errorf("basic-1gb maxConnections = %v, want Render's 100", it["maxConnections"])
		}
	}
}

func TestMCPPostgres(t *testing.T) {
	svc, cl := newService()
	seedDatabase(t, cl, "mcp-db")

	// Register the postgres tools into an MCP server, connect an in-memory client.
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
	for _, tool := range tools.Tools {
		b, _ := json.Marshal(tool.InputSchema)
		var schema struct {
			Properties map[string]struct {
				Description string `json:"description"`
			} `json:"properties"`
		}
		_ = json.Unmarshal(b, &schema)
		switch tool.Name {
		case "list_postgres_instances":
			if len(schema.Properties) != 0 {
				t.Fatalf("list_postgres_instances args = %v, Render accepts none", schema.Properties)
			}
		case "create_postgres", "update_postgres":
			// Where the standby runs differs from Render's (w6/285), so it is said
			// before the caller pays for one (w6/512).
			if says := schema.Properties["enableHighAvailability"].Description; !strings.Contains(says, "data center") || !strings.Contains(says, "another node") {
				t.Errorf("%s enableHighAvailability = %q, want where the standby runs", tool.Name, says)
			}
		}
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

	// Render's tool names + arg (postgresId), delegating to the same Core verbs.
	// list_postgres_instances is Render's text: a bare array (w4/m378).
	listed, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_postgres_instances"})
	if err != nil || listed.IsError {
		t.Fatalf("list_postgres_instances: err=%v result=%+v", err, listed)
	}
	var list []renderPostgres
	if rendertest.DecodeMCPText(t, listed, &list); len(list) != 1 || list[0].ID != "mcp-db" {
		t.Fatalf("list_postgres_instances want [mcp-db], got %s", rendertest.MCPText(t, listed))
	}
	if got := call("get_postgres", map[string]any{"postgresId": "mcp-db"}); got["id"] != "mcp-db" {
		t.Fatalf("get_postgres id = %v", got["id"])
	}
	if got := call("update_postgres", map[string]any{"postgresId": "mcp-db", "name": "mcp-renamed"}); got["id"] != "mcp-db" || got["name"] != "mcp-renamed" || got["databaseName"] != "mcp_db" {
		t.Fatalf("update_postgres(name) changed identity/physical name: %+v", got)
	}
	// create_postgres delegates to CreatePostgres — verify the CR lands.
	svc.Workspace = fakeWorkspace{"user-a": "tea-a"}
	svc.Environments = &fixedCreateEnvironment{assignment: core.EnvironmentAssignment{ID: "env-staging", ProjectID: "prj-platform", WorkspaceID: "tea-a"}}
	created := call("create_postgres", map[string]any{"version": 16, "name": "mcp-new", "plan": "basic-1gb", "environmentId": "env-staging"})
	createdID, _ := created["id"].(string)
	if !strings.HasPrefix(createdID, "dpg-") || created["name"] != "mcp-new" || created["projectId"] != "prj-platform" || created["environmentId"] != "env-staging" {
		t.Fatalf("create_postgres = %+v", created)
	}
	var made appv1alpha1.Database
	if err := cl.Get(ctx, client.ObjectKey{Namespace: "tea-a", Name: createdID}, &made); err != nil || made.Spec.Plan != "basic-1gb" || made.Spec.Name != "mcp-new" {
		t.Fatalf("create_postgres did not create the CR: %v %+v", err, made.Spec)
	}
}

func TestInstanceTypesCatalog(t *testing.T) {
	svc, _ := newService()
	tt, err := svc.InstanceTypes(context.Background())
	if err != nil {
		t.Fatalf("InstanceTypes: %v", err)
	}
	// Sourced from lego/types/tiers.Postgres (basic-256mb, basic-1gb, …) — the
	// id is the spec.plan spelling createDatabase accepts, so it must round-trip
	// verbatim, and each tier carries its resource specs for the picker card.
	byID := map[string]DatabaseInstanceType{}
	for _, it := range tt {
		byID[it.ID] = it
	}
	b, ok := byID["basic-1gb"]
	if !ok {
		t.Fatalf("basic-1gb missing from catalog: %+v", tt)
	}
	if b.Name != "Basic 1GB" || b.CPU == "" || b.Memory == "" || b.StorageGB <= 0 {
		t.Fatalf("basic-1gb projection wrong: %+v", b)
	}
	// The dashboard reads HA availability from here, not from cpu (w8/m43).
	if b.SupportsHighAvailability {
		t.Errorf("basic-1gb (500m) must not advertise high availability")
	}
	for _, id := range []string{"1c-2g", "pro-4gb", "basic-4gb"} {
		if it, ok := byID[id]; !ok || !it.SupportsHighAvailability {
			t.Errorf("%s must be listed and advertise high availability (w2/m171): %+v", id, it)
		}
	}
}

// w4/156: every tier carries the price the one price sheet lists for it, so
// the plan picker can say what a paid datastore costs.
func TestInstanceTypesArePricedFromTheSheet(t *testing.T) {
	svc, _ := newService()
	tt, err := svc.InstanceTypes(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range tt {
		want, _ := pricing.Default.InstanceMonthlyUSD(it.ID, store.ResourceKindPostgres)
		if it.MonthlyUSD != want {
			t.Errorf("%s monthlyUsd = %q, want the sheet's %q", it.ID, it.MonthlyUSD, want)
		}
		// The plan review's Storage line rate (w3/m674): the sheet's, with
		// Free's included storage at $0.
		wantStorage := "0.21"
		if it.ID == "free" {
			wantStorage = "0.00"
		}
		if it.StorageMonthlyUSDPerGB != wantStorage || it.StorageMonthlyUSDPerGB != pricing.Default.StorageMonthlyUSDPerGB(it.ID, store.ResourceKindPostgres) {
			t.Errorf("%s storageMonthlyUsdPerGB = %q, want the sheet's %q", it.ID, it.StorageMonthlyUSDPerGB, wantStorage)
		}
	}
	byID := map[string]string{}
	for _, it := range tt {
		byID[it.ID] = it.MonthlyUSD
	}
	if byID["free"] != "0.00" || byID["basic-1gb"] != "13.30" || byID["1c-2g"] != "28.00" {
		t.Errorf("free/basic-1gb/1c-2g = %q/%q/%q, want 0.00/13.30/28.00 (bex.co/pricing)", byID["free"], byID["basic-1gb"], byID["1c-2g"])
	}
}

func TestPGTierDisplayName(t *testing.T) {
	for _, c := range []struct{ id, want string }{
		{"free", "Free"},
		{"basic-256mb", "Basic 256MB"},
		{"basic-1gb", "Basic 1GB"},
		{"pro-4gb", "Pro 4GB"},
		{"basic-4gb", "Basic 4GB"},
		{"1c-2g", "1c-2g"}, // a flexible id with no family name reads as itself
	} {
		if got := TierDisplayName(c.id); got != c.want {
			t.Errorf("TierDisplayName(%q) = %q, want %q", c.id, got, c.want)
		}
	}
}

func newTenantService(ws core.WorkspaceResolver, dbs ...*appv1alpha1.Database) (*Service, client.Client) {
	objs := make([]client.Object, len(dbs))
	for i, d := range dbs {
		objs[i] = d
	}
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(objs...).Build()
	return &Service{Base: &core.Base{Client: cl, Namespace: "default", Workspace: ws}}, cl
}

func TestRESTSetPostgresPlan(t *testing.T) {
	svc, cl := newService()
	seedDatabase(t, cl, "plan-db")

	// valid plan upgrade.
	w := serveREST(svc, "PATCH", "/v1/postgres/plan-db", `{"plan":"basic-1gb"}`)
	if w.Code != 200 {
		t.Fatalf("PATCH plan => 200, got %d: %s", w.Code, w.Body.String())
	}
	var pg PostgresView
	_ = json.Unmarshal(w.Body.Bytes(), &pg)
	if pg.Plan != "basic_1gb" { // Render's REST enum spelling (w8/057)
		t.Errorf("plan in view = %q, want basic_1gb", pg.Plan)
	}
	var got appv1alpha1.Database
	_ = cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "plan-db"}, &got)
	if got.Spec.Plan != "basic-1gb" {
		t.Errorf("spec.plan on CR = %q, want basic-1gb", got.Spec.Plan)
	}

	// unknown plan => 400.
	if w := serveREST(svc, "PATCH", "/v1/postgres/plan-db", `{"plan":"nope"}`); w.Code != 400 {
		t.Errorf("unknown plan => 400, got %d: %s", w.Code, w.Body.String())
	}
	// unknown instance => 404.
	if w := serveREST(svc, "PATCH", "/v1/postgres/missing", `{"plan":"free"}`); w.Code != 404 {
		t.Errorf("missing db => 404, got %d", w.Code)
	}
}

// TestRESTUpdatePostgresPartial covers the bug found live against the real
// render-oss/cli: a prior version of the PATCH handler decoded plan as a
// plain (non-pointer) string and called SetPlan unconditionally, so ANY
// update that didn't include plan — a disk resize, an HA toggle, an
// ip-allow-list replace — 400'd with "plan must be one of ...". Render's
// PostgresPATCHInput (cli/pkg/client/types_gen.go) makes every field
// optional; omitting one must leave it untouched, not fail the whole request.
func TestRESTUpdatePostgresPartial(t *testing.T) {
	svc, cl := newService()
	// Render's 6-hour wait between storage increases (w2/m317): the clock moves
	// past it before this test's second increase.
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	svc.Clock = func() time.Time { return now }
	seedDatabase(t, cl, "upd-db")
	ctx := context.Background()
	var got appv1alpha1.Database
	if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "upd-db"}, &got); err != nil {
		t.Fatal(err)
	}
	got.Labels = map[string]string{
		core.LabelProject:     "prj-platform",
		core.LabelEnvironment: "env-production",
	}
	got.Spec.Plan = "1c-2g" // a plan that offers HA, for the HA-only toggle below
	if err := cl.Update(ctx, &got); err != nil {
		t.Fatal(err)
	}

	// disk resize alone, no plan — must succeed (previously 400'd).
	w := serveREST(svc, "PATCH", "/v1/postgres/upd-db", `{"diskSizeGB":20}`)
	if w.Code != 200 {
		t.Fatalf("disk-only PATCH => 200, got %d: %s", w.Code, w.Body.String())
	}
	if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "upd-db"}, &got); err != nil {
		t.Fatal(err)
	}
	if got.Spec.StorageGB != 20 {
		t.Errorf("spec.storageGB = %d, want 20", got.Spec.StorageGB)
	}
	if got.Spec.Plan != "1c-2g" {
		t.Errorf("plan should be untouched by a disk-only update, got %q", got.Spec.Plan)
	}

	// HA toggle alone, no plan — must succeed (on a plan that offers HA).
	w = serveREST(svc, "PATCH", "/v1/postgres/upd-db", `{"enableHighAvailability":true}`)
	if w.Code != 200 {
		t.Fatalf("HA-only PATCH => 200, got %d: %s", w.Code, w.Body.String())
	}
	var patched PostgresView
	if err := json.Unmarshal(w.Body.Bytes(), &patched); err != nil {
		t.Fatal(err)
	}
	if !patched.HighAvailabilityEnabled {
		t.Error("PATCH response must echo requested highAvailabilityEnabled=true (w5/065)")
	}
	_ = cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "upd-db"}, &got)
	if !got.Spec.HighAvailability {
		t.Error("spec.highAvailability should be true after an HA-only update")
	}

	// parameterOverrides is retired (w2/066): PATCH refuses it by name and
	// leaves the declared set alone.
	before := got.Spec.Parameters
	w = serveREST(svc, "PATCH", "/v1/postgres/upd-db", `{"parameterOverrides":{"work_mem":"16MB"}}`)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "parameterOverrides") {
		t.Fatalf("inline parameterOverrides PATCH => named 400, got %d: %s", w.Code, w.Body.String())
	}
	_ = cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "upd-db"}, &got)
	if !reflect.DeepEqual(got.Spec.Parameters, before) {
		t.Fatalf("refused parameterOverrides PATCH changed spec.parameters: %v -> %v", before, got.Spec.Parameters)
	}
	// Render's step (w2/m317): an increase is a multiple of 5 GB.
	now = now.Add(6 * time.Hour)
	w = serveREST(svc, "PATCH", "/v1/postgres/upd-db", `{"diskSizeGB":25}`)
	if w.Code != http.StatusOK {
		t.Fatalf("disk grow PATCH => 200, got %d: %s", w.Code, w.Body.String())
	}

	// Storage is grow-only across every REST/CLI call: a smaller explicit disk
	// request is a named 400 and leaves the accepted intent untouched.
	w = serveREST(svc, "PATCH", "/v1/postgres/upd-db", `{"diskSizeGB":20}`)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "storage is grow-only") {
		t.Fatalf("disk shrink => named 400, got %d: %s", w.Code, w.Body.String())
	}
	_ = cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "upd-db"}, &got)
	if got.Spec.StorageGB != 25 {
		t.Fatalf("rejected shrink changed spec.storageGB to %d", got.Spec.StorageGB)
	}

	// ip-allow-list alone, Render's {cidrBlock,description} wire shape, no
	// plan — must succeed and round-trip through the same shape on read.
	w = serveREST(svc, "PATCH", "/v1/postgres/upd-db",
		`{"ipAllowList":[{"cidrBlock":"10.0.0.0/8","description":"internal"}]}`)
	if w.Code != 200 {
		t.Fatalf("ip-allow-list-only PATCH => 200, got %d: %s", w.Code, w.Body.String())
	}
	var pg PostgresView
	_ = json.Unmarshal(w.Body.Bytes(), &pg)
	if len(pg.IPAllowList) != 1 || pg.IPAllowList[0].CIDRBlock != "10.0.0.0/8" || pg.IPAllowList[0].Description != "internal" {
		t.Errorf("ipAllowList in response = %+v, want one {10.0.0.0/8, internal} entry", pg.IPAllowList)
	}
	if w2 := serveREST(svc, "GET", "/v1/postgres/upd-db", ""); w2.Code == 200 {
		var reGet PostgresView
		_ = json.Unmarshal(w2.Body.Bytes(), &reGet)
		// The description persists on the CR (w4/m24) — a re-read returns it,
		// never an empty stand-in.
		if len(reGet.IPAllowList) != 1 || reGet.IPAllowList[0].CIDRBlock != "10.0.0.0/8" || reGet.IPAllowList[0].Description != "internal" {
			t.Errorf("GET after PATCH ipAllowList = %+v, want the full entry to persist", reGet.IPAllowList)
		}
	}

	// clearing the allow-list with an explicit empty array — must clear, not
	// be treated as "field omitted".
	w = serveREST(svc, "PATCH", "/v1/postgres/upd-db", `{"ipAllowList":[]}`)
	if w.Code != 200 {
		t.Fatalf("ip-allow-list clear PATCH => 200, got %d: %s", w.Code, w.Body.String())
	}
	_ = cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "upd-db"}, &got)
	if len(got.Spec.IPAllowList) != 0 {
		t.Errorf("spec.ipAllowList should be cleared, got %v", got.Spec.IPAllowList)
	}

	// Rename changes only spec.name: the API id and every physical identity
	// derived from metadata.name remain stable.
	beforeID, beforeDatabaseName, beforeUser, beforeHost := pg.ID, pg.DatabaseName, pg.DatabaseUser, pg.ExternalHost
	w = serveREST(svc, "PATCH", "/v1/postgres/upd-db", `{"name":"renamed-db"}`)
	if w.Code != 200 {
		t.Fatalf("rename => 200, got %d: %s", w.Code, w.Body.String())
	}
	_ = json.Unmarshal(w.Body.Bytes(), &pg)
	if pg.ID != beforeID || pg.Name != "renamed-db" || pg.DatabaseName != beforeDatabaseName || pg.DatabaseUser != beforeUser || pg.ExternalHost != beforeHost {
		t.Errorf("rename changed stable identity/connection fields: before=%q/%q/%q/%q after=%+v", beforeID, beforeDatabaseName, beforeUser, beforeHost, pg)
	}
	_ = cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "upd-db"}, &got)
	if got.Spec.Name != "renamed-db" || got.Name != "upd-db" {
		t.Fatalf("rename should patch only spec.name, got metadata.name=%q spec.name=%q", got.Name, got.Spec.Name)
	}
	if got.Labels[core.LabelProject] != "prj-platform" || got.Labels[core.LabelEnvironment] != "env-production" {
		t.Fatalf("rename changed project/environment membership labels: %+v", got.Labels)
	}
	if pg.ProjectID != "prj-platform" || pg.EnvironmentID != "env-production" {
		t.Fatalf("rename response changed project/environment membership: project=%q environment=%q", pg.ProjectID, pg.EnvironmentID)
	}

	// The official CLI resolves a name through GET /postgres?name=...; the new
	// display name resolves. The compact test id intentionally resembles the old
	// display name, but remains the immutable id after rename.
	var filtered []postgresWithCursor
	_ = json.Unmarshal(serveREST(svc, "GET", "/v1/postgres?name=renamed-db", "").Body.Bytes(), &filtered)
	if len(filtered) != 1 || filtered[0].Postgres.ID != "upd-db" {
		t.Fatalf("new name filter did not resolve stable id: %+v", filtered)
	}
	_ = json.Unmarshal(serveREST(svc, "GET", "/v1/postgres?name=upd-db", "").Body.Bytes(), &filtered)
	if len(filtered) != 1 || filtered[0].Postgres.ID != "upd-db" {
		t.Fatalf("stable id must remain resolvable through the name/id filter: %+v", filtered)
	}

	// A same-display-name rename is an idempotent success.
	w = serveREST(svc, "PATCH", "/v1/postgres/upd-db", `{"name":"renamed-db","diskSizeGB":25}`)
	if w.Code != 200 {
		t.Errorf("same-name PATCH => 200, got %d: %s", w.Code, w.Body.String())
	}

	// An empty name and one in use fail specifically and leave the object alone.
	if w = serveREST(svc, "PATCH", "/v1/postgres/upd-db", `{"name":""}`); w.Code != 400 || !strings.Contains(w.Body.String(), "name must not be empty") {
		t.Errorf("empty rename => descriptive 400, got %d: %s", w.Code, w.Body.String())
	}
	other := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "other-db", Namespace: "default"}, Spec: appv1alpha1.DatabaseSpec{Name: "taken", Plan: "free"}}
	if err := cl.Create(ctx, other); err != nil {
		t.Fatal(err)
	}
	if w = serveREST(svc, "PATCH", "/v1/postgres/upd-db", `{"name":"taken"}`); w.Code != 409 || !strings.Contains(w.Body.String(), "name: (taken) already in use") {
		t.Errorf("colliding rename => descriptive 409, got %d: %s", w.Code, w.Body.String())
	}

	// Rename dry-run previews the new name without persisting it.
	w = serveREST(svc, "PATCH", "/v1/postgres/upd-db?dryRun=true", `{"name":"preview-name"}`)
	if w.Code != 200 {
		t.Fatalf("rename dry-run => 200, got %d: %s", w.Code, w.Body.String())
	}
	_ = json.Unmarshal(w.Body.Bytes(), &pg)
	if pg.Name != "preview-name" || pg.ID != "upd-db" {
		t.Errorf("rename dry-run preview = %+v", pg)
	}
	_ = cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "upd-db"}, &got)
	if got.Spec.Name != "renamed-db" {
		t.Errorf("rename dry-run wrote spec.name = %q", got.Spec.Name)
	}

	// dry-run: previews the disk change without writing it.
	now = now.Add(6 * time.Hour)
	w = serveREST(svc, "PATCH", "/v1/postgres/upd-db?dryRun=true", `{"diskSizeGB":100}`)
	if w.Code != 200 {
		t.Fatalf("dry-run PATCH => 200, got %d: %s", w.Code, w.Body.String())
	}
	_ = json.Unmarshal(w.Body.Bytes(), &pg)
	if pg.DiskSizeGB != 100 {
		t.Errorf("dry-run response diskSizeGB = %d, want 100 (preview)", pg.DiskSizeGB)
	}
	_ = cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "upd-db"}, &got)
	if got.Spec.StorageGB == 100 {
		t.Error("dry-run must not write to the CR")
	}
}

func TestRESTRenameOpaqueIDStopsResolvingOldDisplayName(t *testing.T) {
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-stable", Namespace: "default"},
		Spec:       appv1alpha1.DatabaseSpec{Name: "old-name", Plan: "free"},
	}
	svc, _ := newService(db)

	w := serveREST(svc, "PATCH", "/v1/postgres/dpg-stable", `{"name":"new-name"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("rename => 200, got %d: %s", w.Code, w.Body.String())
	}

	assertIDs := func(filter string, want ...string) {
		t.Helper()
		var got []postgresWithCursor
		w := serveREST(svc, "GET", "/v1/postgres?name="+filter, "")
		if w.Code != http.StatusOK {
			t.Fatalf("filter %q => 200, got %d: %s", filter, w.Code, w.Body.String())
		}
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode filter %q: %v", filter, err)
		}
		ids := make([]string, 0, len(got))
		for _, item := range got {
			ids = append(ids, item.Postgres.ID)
		}
		if !slices.Equal(ids, want) {
			t.Fatalf("filter %q ids = %v, want %v", filter, ids, want)
		}
	}

	assertIDs("new-name", "dpg-stable")
	assertIDs("dpg-stable", "dpg-stable")
	assertIDs("old-name")
}

func TestGraphQLSetPostgresPlan(t *testing.T) {
	svc, cl := newService()
	seedDatabase(t, cl, "gql-plan-db")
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
		RequestString: `mutation { updateDatabasePlan(id:"gql-plan-db", plan:"basic-1gb") { id plan } }`,
		Context:       context.Background(),
	})
	if len(res.Errors) > 0 {
		t.Fatalf("updateDatabasePlan: %v", res.Errors)
	}
	var got appv1alpha1.Database
	_ = cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "gql-plan-db"}, &got)
	if got.Spec.Plan != "basic-1gb" {
		t.Errorf("spec.plan after updateDatabasePlan = %q, want basic-1gb", got.Spec.Plan)
	}

	// invalid plan => graphql error.
	res = graphql.Do(graphql.Params{
		Schema:        schema,
		RequestString: `mutation { updateDatabasePlan(id:"gql-plan-db", plan:"invalid") { id } }`,
		Context:       context.Background(),
	})
	if len(res.Errors) == 0 {
		t.Error("invalid plan must yield a GraphQL error")
	}
}

func TestMCPSetPostgresPlan(t *testing.T) {
	svc, cl := newService()
	seedDatabase(t, cl, "mcp-plan-db")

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
		Name:      "update_postgres",
		Arguments: map[string]any{"postgresId": "mcp-plan-db", "plan": "basic-1gb"},
	})
	if err != nil || res.IsError {
		t.Fatalf("update_postgres(plan): err=%v isErr=%v", err, res.IsError)
	}
	var got appv1alpha1.Database
	if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "mcp-plan-db"}, &got); err != nil || got.Spec.Plan != "basic-1gb" {
		t.Fatalf("update_postgres(plan) did not update spec.plan: %v %+v", err, got.Spec)
	}

	// invalid plan => tool error.
	bad, _ := cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "update_postgres",
		Arguments: map[string]any{"postgresId": "mcp-plan-db", "plan": "invalid"},
	})
	if !bad.IsError {
		t.Error("invalid plan must yield tool error")
	}
}

// seedPrivateDatabase seeds a Ready private Database and its CNPG-style
// "<name>-app" Secret, whose "uri" is CNPG's own 2-label spelling, with the
// given status hosts.
func seedPrivateDatabase(name string, status appv1alpha1.DatabaseStatus) (*appv1alpha1.Database, *corev1.Secret) {
	dbn := appv1alpha1.DefaultPostgresDatabaseName(name)
	status.Phase, status.Host, status.Port, status.SecretName = appv1alpha1.DBPhaseReady, name+"-rw.default.svc", 5432, name+"-app"
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
		Spec:       appv1alpha1.DatabaseSpec{Plan: "free", Pooler: true, ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "reader"}}},
		Status:     status,
	}
	sec := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: name + "-app", Namespace: "default"},
		Data: map[string][]byte{
			"username": []byte(dbn + "_user"),
			"password": []byte("s3cret"),
			"dbname":   []byte(dbn),
			"uri":      []byte("postgresql://" + dbn + "_user:s3cret@" + name + "-rw.default:5432/" + dbn),
		},
	}
	return db, sec
}

// TestPrivatePostgresAnswersRendersExternalStrings is w9/140's regression.
// Render answers externalConnectionString and a psql command over its
// external host for every database, including one created or patched with
// ipAllowList: [] (the Terraform provider's cassettes at 06af456). A private
// database whose operator reserved its host answers Render's exact shapes
// over that host, on REST and GraphQL alike, and nothing of the public
// edge's TLS state: no CA, no externalCertificate, no pooled or replica
// external string. A database turned private before the operator's next pass
// still carries its routed host and certificate state; it names the reserved
// host and drops the rest.
func TestPrivatePostgresAnswersRendersExternalStrings(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status appv1alpha1.DatabaseStatus
	}{
		{"private", appv1alpha1.DatabaseStatus{ReservedExternalHost: "priv-db.db.bex.co"}},
		{"turned private", appv1alpha1.DatabaseStatus{
			ReservedExternalHost: "priv-db.db.bex.co", ExternalHost: "priv-db.db.bex.co", PoolerExternalHost: "priv-db-pool.db.bex.co",
			ExternalCertificate: appv1alpha1.DBExternalCertificatePubliclyTrusted,
			ReadReplicaStatuses: []appv1alpha1.DatabaseReadReplicaStatus{{Name: "reader", ExternalHost: "priv-db-ro-reader.db.bex.co"}},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newService(seedPrivateDatabase("priv-db", tc.status))
			rec := serveREST(svc, http.MethodGet, "/v1/postgres/priv-db/connection-info", "")
			if rec.Code != http.StatusOK {
				t.Fatalf("connection-info => %d: %s", rec.Code, rec.Body.String())
			}
			for _, field := range []string{"serverCaCertificate", "externalCertificate", "externalConnectionPoolString"} {
				if strings.Contains(rec.Body.String(), `"`+field+`"`) {
					t.Errorf("a private database answers %s: %s", field, rec.Body.String())
				}
			}
			var ci PostgresConnectionInfo
			if err := json.Unmarshal(rec.Body.Bytes(), &ci); err != nil {
				t.Fatal(err)
			}
			const user, dbn = "priv_db_user", "priv_db"
			if want := "postgresql://" + user + ":s3cret@priv-db.db.bex.co:5432/" + dbn; ci.ExternalConnectionString != want {
				t.Errorf("external = %q, want %q", ci.ExternalConnectionString, want)
			}
			if want := "PGPASSWORD=s3cret psql -h priv-db.db.bex.co -p 5432 -U " + user + " " + dbn; ci.PSQLCommand != want {
				t.Errorf("psql = %q, want %q", ci.PSQLCommand, want)
			}
			if want := "postgresql://" + user + ":s3cret@priv-db-rw.default.svc:5432/" + dbn; ci.InternalConnectionString != want {
				t.Errorf("internal = %q, want %q", ci.InternalConnectionString, want)
			}
			for _, rc := range ci.ReadReplicaConnectionStrings {
				if rc.ExternalConnectionString != "" || rc.ExternalConnectionPoolString != "" {
					t.Errorf("a private database answers replica %s external strings: %+v", rc.Name, rc)
				}
			}
			gql := connectionInfoGraphQL(t, svc, "priv-db")
			pool, _ := gql["externalConnectionPoolString"].(string)
			ca, _ := gql["serverCaCertificate"].(string)
			if gql["externalConnectionString"] != ci.ExternalConnectionString || gql["psqlCommand"] != ci.PSQLCommand || pool != "" || ca != "" {
				t.Fatalf("GraphQL diverges from REST: %v", gql)
			}
		})
	}
}

// TestPrivatePostgresWithNoReservedHostKeepsInternalPSQL covers a platform
// with no database domain, where the operator reserves no host: there is no
// external string, and the psql command names the same canonical internal
// host as the internal string (w6/m93: CNPG's 2-label "uri" spelling
// "<cluster>-rw.<ns>" and the operator's ".svc"-qualified Status.Host used to
// disagree on one panel).
func TestPrivatePostgresWithNoReservedHostKeepsInternalPSQL(t *testing.T) {
	svc, _ := newService(seedPrivateDatabase("priv-db", appv1alpha1.DatabaseStatus{}))

	var ci PostgresConnectionInfo
	_ = json.Unmarshal(serveREST(svc, "GET", "/v1/postgres/priv-db/connection-info", "").Body.Bytes(), &ci)

	const host = "priv-db-rw.default.svc"
	if !strings.Contains(ci.InternalConnectionString, "@"+host+":5432/") {
		t.Errorf("internal string does not use the canonical host %q: %q", host, ci.InternalConnectionString)
	}
	if !strings.Contains(ci.PSQLCommand, "-h "+host+" ") {
		t.Errorf("psql command does not use the canonical host %q: %q", host, ci.PSQLCommand)
	}
	if ci.ExternalConnectionString != "" {
		t.Errorf("no host is reserved, so there must be no external string: %q", ci.ExternalConnectionString)
	}
}

// w22/072: once CNPG serves the bare "<id>-a" Service, Status.Host is that
// bare host and the whole panel must follow it — the internal string and the
// psql command name one canonical host (w6/m93), not the -rw Service the
// pre-bare world hardcoded.
func TestPrivatePostgresBareHostKeepsInternalPSQL(t *testing.T) {
	db, sec := seedPrivateDatabase("bare-db", appv1alpha1.DatabaseStatus{})
	db.Status.Host = "bare-db-a"
	svc, _ := newService(db, sec)

	var ci PostgresConnectionInfo
	_ = json.Unmarshal(serveREST(svc, "GET", "/v1/postgres/bare-db/connection-info", "").Body.Bytes(), &ci)

	const host = "bare-db-a"
	if !strings.Contains(ci.InternalConnectionString, "@"+host+":5432/") {
		t.Errorf("internal string does not use the bare host %q: %q", host, ci.InternalConnectionString)
	}
	if !strings.Contains(ci.PSQLCommand, "-h "+host+" ") {
		t.Errorf("psql command does not use the bare host %q: %q", host, ci.PSQLCommand)
	}
	if ci.ExternalConnectionString != "" {
		t.Errorf("no host is reserved, so there must be no external string: %q", ci.ExternalConnectionString)
	}
}
