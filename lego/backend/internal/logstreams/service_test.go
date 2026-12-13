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

package logstreams

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/graphql-go/graphql"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

type memStore struct {
	mu   sync.Mutex
	rows map[string]store.LogStreamSetting
}

func (m *memStore) PutLogStreamSetting(_ context.Context, in store.LogStreamSetting) (store.LogStreamSetting, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rows[in.WorkspaceID+"/"+in.ResourceID] = in
	return in, nil
}

func (m *memStore) GetLogStreamSetting(_ context.Context, ws, id string) (store.LogStreamSetting, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rows[ws+"/"+id]
	return r, ok, nil
}

func (m *memStore) ListLogStreamSettings(_ context.Context, ws string) ([]store.LogStreamSetting, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []store.LogStreamSetting
	for _, r := range m.rows {
		if r.WorkspaceID == ws {
			out = append(out, r)
		}
	}
	return out, nil
}

func (m *memStore) DeleteLogStreamSetting(_ context.Context, ws, id string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.rows[ws+"/"+id]
	delete(m.rows, ws+"/"+id)
	return ok, nil
}

type memKV struct{ m map[string]map[string]string }

func (k *memKV) Get(_ context.Context, p string) (map[string]string, error) {
	if v, ok := k.m[p]; ok {
		return v, nil
	}
	return nil, core.ErrNotFound
}
func (k *memKV) Put(_ context.Context, p string, d map[string]string) error { k.m[p] = d; return nil }
func (k *memKV) Delete(_ context.Context, p string) error                   { delete(k.m, p); return nil }
func (k *memKV) List(context.Context, string) ([]string, error)             { return nil, nil }

// roles lets every member read and only "admin" manage.
type roles struct{}

func (roles) Check(_ context.Context, subject, relation, _ string) (bool, error) {
	return relation == core.RelCanView || subject == "user:admin", nil
}

type members struct{}

func (members) Tenant(context.Context, core.Identity) (string, bool) { return "tea-a", true }
func (members) IsMember(_ context.Context, _ core.Identity, ws string) (bool, error) {
	return ws == "tea-a", nil
}

const (
	testWS  = "tea-a"
	testSrv = "srv-aaaaaaaaaaaaaaaaaaaa"
	// testDB has one read replica, testReplica; otherDB is another
	// workspace's Postgres with a replica of the same name.
	testDB      = "dpg-aaaaaaaaaaaaaaaaaaaa"
	testReplica = testDB + "-ro-read-replica"
	otherDB     = "dpg-bbbbbbbbbbbbbbbbbbbb"
)

func database(ws, name string, replicas ...string) *appv1alpha1.Database {
	d := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ws, Labels: map[string]string{core.LabelTenant: ws, core.LabelServiceName: "main-db"}},
		Spec:       appv1alpha1.DatabaseSpec{Name: "main-db"},
	}
	for _, r := range replicas {
		d.Spec.ReadReplicas = append(d.Spec.ReadReplicas, appv1alpha1.DatabaseReadReplica{Name: r})
	}
	return d
}

func k8s(objs ...client.Object) client.Client {
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	return fake.NewClientBuilder().WithScheme(scheme).WithObjects(objs...).Build()
}

// newTest builds a Service on plan whose resolver answers public addresses
// except for names containing "private".
func newTest(plan string) (*Service, *memStore, *memKV) {
	st := &memStore{rows: map[string]store.LogStreamSetting{}}
	kv := &memKV{m: map[string]map[string]string{}}
	app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{
		Name: "web", Namespace: testWS,
		Labels: map[string]string{core.LabelTenant: testWS, core.LabelAppID: testSrv, core.LabelServiceName: "web"},
	}}
	svc := &Service{
		Base: &core.Base{
			Namespace: "default", Client: k8s(app, database(testWS, testDB, "read-replica"), database("tea-b", otherDB, "read-replica")),
			Workspace: members{}, Authz: roles{},
			Plans: core.WorkspacePlanFunc(func(context.Context, string) (string, error) { return plan, nil }),
		},
		Store: st, Secret: kv,
		Resolve: func(_ context.Context, host string) ([]net.IP, error) {
			if strings.Contains(host, "private") {
				return []net.IP{net.ParseIP("10.1.2.3")}, nil
			}
			if strings.Contains(host, "gone") {
				return nil, errors.New("no such host")
			}
			return []net.IP{net.ParseIP("8.8.8.8")}, nil
		},
	}
	return svc, st, kv
}

func as(subject string) context.Context {
	return core.WithIdentity(context.Background(), core.Identity{Subject: subject, Method: "session"})
}

func str(s string) *string { return &s }

func TestOwnerStreamRoundTripKeepsTheTokenWriteOnly(t *testing.T) {
	svc, st, kv := newTest("hobby")
	ctx := as("admin")

	empty, err := svc.GetOwner(ctx, testWS)
	if err != nil || empty.Endpoint != "" || empty.Preview != SettingSend || empty.OwnerID != testWS {
		t.Fatalf("an unset stream = %+v, %v; want an empty endpoint and preview send", empty, err)
	}
	got, err := svc.PutOwner(ctx, testWS, OwnerInput{Endpoint: str("logs.example.com:6514"), Token: str("s3cret"), Preview: SettingDrop})
	if err != nil || got.Endpoint != "logs.example.com:6514" || got.Preview != SettingDrop {
		t.Fatalf("PutOwner = %+v, %v", got, err)
	}
	if kv.m[SecretPath(testWS, OwnerResource)][SecretKey] != "s3cret" {
		t.Fatalf("token not in OpenBao: %v", kv.m)
	}
	if !st.rows[testWS+"/"].HasToken {
		t.Fatal("the row does not record the token")
	}
	read, _ := svc.GetOwner(ctx, testWS)
	if read != got {
		t.Fatalf("GetOwner = %+v, want %+v", read, got)
	}
	// A later write without a token and with the same endpoint keeps it.
	if _, err := svc.PutOwner(ctx, testWS, OwnerInput{Preview: SettingSend}); err != nil {
		t.Fatal(err)
	}
	if _, ok := kv.m[SecretPath(testWS, OwnerResource)]; !ok {
		t.Fatal("a write that named no endpoint and no token dropped the token")
	}
	// A new endpoint without a token must not carry the old provider's token to it.
	if _, err := svc.PutOwner(ctx, testWS, OwnerInput{Endpoint: str("other.example.com:6514"), Preview: SettingSend}); err != nil {
		t.Fatal(err)
	}
	if _, ok := kv.m[SecretPath(testWS, OwnerResource)]; ok || st.rows[testWS+"/"].HasToken {
		t.Fatal("the old token followed a new endpoint")
	}
	if err := svc.DeleteOwner(ctx, testWS); err != nil {
		t.Fatal(err)
	}
	if v, _ := svc.GetOwner(ctx, testWS); v.Endpoint != "" {
		t.Fatalf("DELETE did not reset the default: %+v", v)
	}
	if err := svc.DeleteOwner(ctx, testWS); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("a second DELETE = %v, want not found", err)
	}
}

func TestEndpointsThatAreNotPublicAreRefused(t *testing.T) {
	svc, _, _ := newTest("hobby")
	for _, endpoint := range []string{
		"localhost:6514", "127.0.0.1:6514", "10.0.0.5:6514", "172.16.0.1:6514", "192.168.1.1:6514", "169.254.169.254:80",
		"[::1]:6514", "[fd00::1]:6514", "100.64.0.1:6514", "bex-api.bex-system.svc:6514", "intranet.private.example.com:6514",
		"https://10.0.0.5/logs", "https://localhost/logs",
	} {
		if _, err := svc.PutOwner(as("admin"), testWS, OwnerInput{Endpoint: str(endpoint), Preview: SettingSend}); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("endpoint %q = %v, want a bad request", endpoint, err)
		}
	}
	for _, endpoint := range []string{"logs.example.com", "logs.example.com:0", "logs.example.com:99999", "http://logs.example.com/x", "https://u:p@logs.example.com/x", "gone.example.com:6514"} {
		if _, err := svc.PutOwner(as("admin"), testWS, OwnerInput{Endpoint: str(endpoint), Preview: SettingSend}); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("endpoint %q = %v, want a bad request", endpoint, err)
		}
	}
	if _, err := svc.PutOwner(as("admin"), testWS, OwnerInput{Endpoint: str("https://http-intake.logs.datadoghq.com/api/v2/logs"), Preview: SettingSend}); err != nil {
		t.Errorf("an https provider URL was refused: %v", err)
	}
}

// TestOwnerPutNeedsOnlyPreview: Render's schema requires only `preview`, and
// Render's Terraform provider sends `render_log_stream { preview = "drop" }`
// as {"endpoint":"","preview":"drop","token":""}, which Render answers 200
// (log_streams_resource_cassette.yaml, provider v1.9.2). A default with no
// endpoint streams nothing (the forwarder's Deliverable).
func TestOwnerPutNeedsOnlyPreview(t *testing.T) {
	ctx := as("admin")
	svc, st, kv := newTest("hobby")
	if _, err := svc.PutOwner(ctx, testWS, OwnerInput{Endpoint: str("logs.example.com:6514"), Preview: "maybe"}); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("a bad preview = %v", err)
	}
	for name, in := range map[string]OwnerInput{
		"the provider's body": {Endpoint: str(""), Token: str(""), Preview: SettingDrop},
		"no endpoint at all":  {Preview: SettingDrop},
	} {
		st.rows, kv.m = map[string]store.LogStreamSetting{}, map[string]map[string]string{}
		got, err := svc.PutOwner(ctx, testWS, in)
		want := OwnerView{OwnerID: testWS, Preview: SettingDrop}
		if err != nil || got != want {
			t.Errorf("%s on an unset stream = %+v, %v; want %+v", name, got, err, want)
		}
		if read, err := svc.GetOwner(ctx, testWS); err != nil || read != want {
			t.Errorf("%s then GET = %+v, %v; want %+v", name, read, err, want)
		}
		if row := st.rows[testWS+"/"]; row.Endpoint != "" || row.HasToken || len(kv.m) != 0 {
			t.Errorf("%s stored %+v and tokens %v, want no endpoint and no token", name, row, kv.m)
		}
	}
}

// TestOwnerEmptyEndpointClearsTheStoredOne: an omitted endpoint keeps the
// stored one, while "" stores none, with its token. Render's provider sends ""
// for an endpoint the configuration no longer sets, and reads the answer back
// into its state, so keeping the stored endpoint would fail its apply as an
// inconsistent result.
func TestOwnerEmptyEndpointClearsTheStoredOne(t *testing.T) {
	ctx := as("admin")
	svc, st, kv := newTest("hobby")
	if _, err := svc.PutOwner(ctx, testWS, OwnerInput{Endpoint: str("logs.example.com:6514"), Token: str("s3cret"), Preview: SettingSend}); err != nil {
		t.Fatal(err)
	}
	if got, err := svc.PutOwner(ctx, testWS, OwnerInput{Preview: SettingDrop}); err != nil || got.Endpoint != "logs.example.com:6514" || !got.HasToken {
		t.Fatalf("an omitted endpoint = %+v, %v; want the stored endpoint and token kept", got, err)
	}
	got, err := svc.PutOwner(ctx, testWS, OwnerInput{Endpoint: str(""), Token: str(""), Preview: SettingDrop})
	if err != nil || got.Endpoint != "" || got.HasToken {
		t.Fatalf("an empty endpoint = %+v, %v; want no endpoint and no token", got, err)
	}
	if _, ok := kv.m[SecretPath(testWS, OwnerResource)]; ok || st.rows[testWS+"/"].HasToken {
		t.Fatal("the token outlived the endpoint it was for")
	}
}

func TestOnlyAnAdminChangesAStream(t *testing.T) {
	svc, _, _ := newTest("scale")
	member := as("member")
	if _, err := svc.GetOwner(member, testWS); err != nil {
		t.Fatalf("a member's read = %v", err)
	}
	if _, err := svc.PutOwner(member, testWS, OwnerInput{Endpoint: str("logs.example.com:6514"), Preview: SettingSend}); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("a member's PutOwner = %v, want forbidden", err)
	}
	if _, err := svc.PutResource(member, testSrv, ResourceInput{Setting: SettingDrop}); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("a member's PutResource = %v, want forbidden", err)
	}
	if err := svc.DeleteResource(member, testSrv); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("a member's DeleteResource = %v, want forbidden", err)
	}
	if err := svc.DeleteOwner(member, testWS); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("a member's DeleteOwner = %v, want forbidden", err)
	}
}

func TestResourceOverridesFollowThePlan(t *testing.T) {
	for _, tc := range []struct {
		plan             string
		canDrop, canSend bool
	}{{"hobby", false, false}, {"pro", true, false}, {"scale", true, true}, {"enterprise", true, true}} {
		svc, _, _ := newTest(tc.plan)
		ctx := as("admin")
		_, dropErr := svc.PutResource(ctx, testSrv, ResourceInput{Setting: SettingDrop})
		_, sendErr := svc.PutResource(ctx, testSrv, ResourceInput{Setting: SettingSend, Endpoint: str("other.example.com:6514")})
		for _, c := range []struct {
			what string
			err  error
			want bool
		}{{"drop", dropErr, tc.canDrop}, {"send", sendErr, tc.canSend}} {
			var coded *core.CodedError
			switch {
			case c.want && c.err != nil:
				t.Errorf("%s %s = %v, want it allowed", tc.plan, c.what, c.err)
			case !c.want && (!errors.As(c.err, &coded) || coded.Code != core.PlanFeatureRequiredCode):
				t.Errorf("%s %s = %v, want %s", tc.plan, c.what, c.err, core.PlanFeatureRequiredCode)
			}
		}
		el, err := svc.Eligibility(ctx, testWS)
		if err != nil || el.CanDrop != tc.canDrop || el.CanRedirect != tc.canSend || el.Plan != tc.plan {
			t.Errorf("%s eligibility = %+v, %v", tc.plan, el, err)
		}
	}
}

func TestResourceOverrideBodyRules(t *testing.T) {
	svc, _, kv := newTest("scale")
	ctx := as("admin")
	if _, err := svc.PutResource(ctx, testSrv, ResourceInput{Setting: SettingDrop, Endpoint: str("logs.example.com:6514")}); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("drop with an endpoint = %v", err)
	}
	if _, err := svc.PutResource(ctx, testSrv, ResourceInput{Setting: SettingSend}); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("send without an endpoint = %v", err)
	}
	if _, err := svc.PutResource(ctx, testSrv, ResourceInput{Setting: "later"}); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("an unknown setting = %v", err)
	}
	if _, err := svc.GetResource(ctx, testSrv); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("an unset override = %v, want not found", err)
	}
	sent, err := svc.PutResource(ctx, testSrv, ResourceInput{Setting: SettingSend, Endpoint: str("other.example.com:6514"), Token: str("t2")})
	if err != nil || sent.ResourceID != testSrv || sent.Setting != SettingSend || sent.OwnerID != testWS {
		t.Fatalf("send = %+v, %v", sent, err)
	}
	if kv.m[SecretPath(testWS, testSrv)][SecretKey] != "t2" {
		t.Fatalf("override token not stored: %v", kv.m)
	}
	// Switching to drop removes the redirect's endpoint and token.
	dropped, err := svc.PutResource(ctx, testSrv, ResourceInput{Setting: SettingDrop})
	if err != nil || dropped.Endpoint != "" {
		t.Fatalf("drop = %+v, %v", dropped, err)
	}
	if _, ok := kv.m[SecretPath(testWS, testSrv)]; ok {
		t.Fatal("a drop override kept the redirect's token")
	}
	list, err := svc.ListResources(ctx, testWS)
	if err != nil || len(list) != 1 || list[0].Setting != SettingDrop {
		t.Fatalf("list = %+v, %v", list, err)
	}
	if err := svc.DeleteResource(ctx, testSrv); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetResource(ctx, testSrv); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("a deleted override = %v, want not found", err)
	}
	if _, err := svc.PutResource(ctx, "srv-bbbbbbbbbbbbbbbbbbbb", ResourceInput{Setting: SettingDrop}); !errors.Is(err, core.ErrNotFound) && !errors.Is(err, core.ErrForbidden) {
		t.Errorf("an unknown resource = %v, want not found or forbidden", err)
	}
}

func TestPurgerRemovesTheTokens(t *testing.T) {
	svc, _, kv := newTest("scale")
	ctx := as("admin")
	if _, err := svc.PutOwner(ctx, testWS, OwnerInput{Endpoint: str("logs.example.com:6514"), Token: str("a"), Preview: SettingSend}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PutResource(ctx, testSrv, ResourceInput{Setting: SettingSend, Endpoint: str("o.example.com:6514"), Token: str("b")}); err != nil {
		t.Fatal(err)
	}
	if err := (&WorkspacePurger{Service: svc}).PurgeWorkspace(context.Background(), testWS); err != nil {
		t.Fatal(err)
	}
	if len(kv.m) != 0 {
		t.Fatalf("tokens left in OpenBao: %v", kv.m)
	}
}

func TestRESTAndGraphQLNeverReturnATokenField(t *testing.T) {
	svc, _, _ := newTest("scale")
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	do := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(as("admin"))
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		return w
	}
	put := do(http.MethodPut, "/v1/logs/streams/owner/"+testWS, `{"endpoint":"logs.example.com:6514","token":"hunter2","preview":"send"}`)
	if put.Code != http.StatusOK || strings.Contains(put.Body.String(), "hunter2") || strings.Contains(strings.ToLower(put.Body.String()), "token") {
		t.Fatalf("PUT = %d %s", put.Code, put.Body.String())
	}
	if w := do(http.MethodPut, "/v1/logs/streams/owner/"+testWS, `{"endpoint":"logs.example.com:6514"}`); w.Code != http.StatusBadRequest {
		t.Errorf("a PUT with no preview = %d, want 400", w.Code)
	}
	if w := do(http.MethodPut, "/v1/logs/streams/resource/"+testSrv, `{"endpoint":"x.example.com:1"}`); w.Code != http.StatusBadRequest {
		t.Errorf("a resource PUT with no setting = %d, want 400", w.Code)
	}
	if w := do(http.MethodGet, "/v1/logs/streams/resource?setting=nope", ""); w.Code != http.StatusBadRequest {
		t.Errorf("an unknown setting filter = %d, want 400", w.Code)
	}

	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	run := func(q string) *graphql.Result {
		return graphql.Do(graphql.Params{Schema: schema, RequestString: q, Context: as("admin")})
	}
	res := run(`mutation{updateLogStream(ownerId:"` + testWS + `",resourceId:"` + testSrv + `",setting:"drop"){ownerId endpoint preview overrides{resourceId setting endpoint}}}`)
	if len(res.Errors) != 0 {
		t.Fatalf("updateLogStream: %v", res.Errors)
	}
	if res := run(`{logStreamSettings(ownerId:"` + testWS + `"){endpoint overrides{resourceId setting}} ownerLogStreamEligability(ownerId:"` + testWS + `"){canDrop canRedirect}}`); len(res.Errors) != 0 {
		t.Fatalf("queries: %v", res.Errors)
	}
	owner := run(`mutation{updateLogStream(ownerId:"` + testWS + `",endpoint:"logs.example.com:6514",token:"hunter2",preview:"send"){hasToken}}`)
	if len(owner.Errors) != 0 || fmt.Sprint(owner.Data) != "map[updateLogStream:map[hasToken:true]]" || strings.Contains(fmt.Sprint(owner.Data), "hunter2") {
		t.Fatalf("hasToken after setting a token = %v %v", owner.Data, owner.Errors)
	}
	if res := run(`{logStreamSettings(ownerId:"` + testWS + `"){token}}`); len(res.Errors) == 0 {
		t.Error("GraphQL exposes a token field")
	}
	if res := run(`mutation{deleteLogStreamSetting(ownerId:"` + testWS + `",resourceId:"` + testSrv + `")}`); len(res.Errors) != 0 {
		t.Fatalf("deleteLogStreamSetting: %v", res.Errors)
	}
}
