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
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// fakeClient stamps creationTimestamp like a real API server
// (rendertest.Stamped), so the REST responses validated by validated() carry
// the createdAt Render requires.
func fakeClient(objs ...client.Object) client.Client {
	return fakeClientBuilder(objs...).WithInterceptorFuncs(rendertest.StampOnCreate).Build()
}

// fakeClientBuilder is fakeClient before its interceptors.
func fakeClientBuilder(objs ...client.Object) *fake.ClientBuilder {
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	return fake.NewClientBuilder().WithScheme(scheme).
		WithObjects(rendertest.Stamped(objs...)...).WithReturnManagedFields()
}

func sampleApp(name string) *appv1alpha1.App {
	return &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
		Spec:       appv1alpha1.AppSpec{Image: name + ":v1", Replicas: 2},
		Status:     appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseRunning, URL: "https://" + name + ".onbex.co"},
	}
}

func newService(st IntentStore, apps ...*appv1alpha1.App) (*Service, client.Client) {
	objs := make([]client.Object, len(apps))
	for i, a := range apps {
		objs[i] = a
	}
	cl := fakeClient(objs...)
	return &Service{
		Base: &core.Base{Client: cl, Namespace: "default"}, Store: st,
		DomainTraffic: allowDomainTraffic{},
	}, cl
}

type allowDomainTraffic struct{}

func (allowDomainTraffic) PointsAtService(context.Context, string, string) bool { return true }

func (allowDomainTraffic) CNAMEsToService(context.Context, string, string) bool { return true }

func (allowDomainTraffic) DelegatesChallenge(context.Context, string, string) bool { return true }

func getApp(t *testing.T, cl client.Client, name string) *appv1alpha1.App {
	t.Helper()
	var a appv1alpha1.App
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: name}, &a); err != nil {
		t.Fatalf("get %s: %v", name, err)
	}
	return &a
}

// getTenantApp fetches an App CR created for tenantID by its public name:
// core.CRName(tenantID, name) is the collision-free object name a
// tenant-scoped create stamps (w4/m19), landed in the workspace's own `<ws>`
// namespace (== tenantID, ADR043) — plain getApp only still works for a
// tenant-less (store-off) create, which stays in "default".
func getTenantApp(t *testing.T, cl client.Client, tenantID, name string) *appv1alpha1.App {
	t.Helper()
	var a appv1alpha1.App
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: tenantID, Name: core.CRName(tenantID, name)}, &a); err != nil {
		t.Fatalf("get %s/%s: %v", tenantID, name, err)
	}
	return &a
}

// --- Read + write verbs ---

func TestServiceListGetVerbs(t *testing.T) {
	svc, cl := newService(nil, sampleApp("web"), sampleApp("api"))

	list, err := svc.List(context.Background(), "")
	if err != nil || len(list) != 2 {
		t.Fatalf("List: %v len=%d", err, len(list))
	}

	v, err := svc.Get(context.Background(), "web")
	if err != nil || v.Name != "web" || v.Replicas != 2 {
		t.Fatalf("Get: %v %+v", err, v)
	}
	if _, err := svc.Get(context.Background(), "nope"); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("unknown => ErrNotFound, got %v", err)
	}

	// Suspend keeps replicas; Resume clears.
	if _, err := svc.Suspend(context.Background(), "web"); err != nil {
		t.Fatalf("Suspend: %v", err)
	}
	if a := getApp(t, cl, "web"); !a.Spec.Suspended || a.Spec.Replicas != 2 {
		t.Errorf("suspend must set suspended and keep replicas: %+v", a.Spec)
	}
	if _, err := svc.Resume(context.Background(), "web"); err != nil || getApp(t, cl, "web").Spec.Suspended {
		t.Errorf("resume should clear suspended: %v", err)
	}
}

// TestInternalAddressOnAllThreeSurfaces is w9/m58's adapter-parity check
// (docs/ADR041-service-addresses.md D4): the Render-shaped private-network
// address "<slug>:<port>" reads back identically over REST, GraphQL and MCP
// for the addressable types, is absent for a worker, and — the one structural
// REST fix the capture forced — a private service's serviceDetails carries NO
// url (Render omits the field; bex used to leak the cluster-internal URL).
func TestInternalAddressOnAllThreeSurfaces(t *testing.T) {
	for _, tc := range []struct {
		name        string
		svcType     string
		wantAddr    string // "" = internalAddress absent everywhere
		wantRESTURL string // "" = serviceDetails.url absent
	}{
		{name: "web-service", svcType: appv1alpha1.TypeWebService, wantAddr: "web-a1b2:8080", wantRESTURL: "https://web.onbex.co"},
		// Render's private service url is its internal <slug>:<port>.
		{name: "private-service", svcType: appv1alpha1.TypePrivateService, wantAddr: "web-a1b2:8080", wantRESTURL: "web-a1b2:8080"},
		{name: "background-worker", svcType: appv1alpha1.TypeBackgroundWorker, wantAddr: "", wantRESTURL: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := sampleApp("web")
			app.Spec.Type = tc.svcType
			app.Spec.Subdomain = "web-a1b2"
			app.Spec.Port = 8080
			if tc.svcType == appv1alpha1.TypeBackgroundWorker {
				app.Status.URL = "" // a worker has no URL at all
			}
			svc, _ := newService(nil, app)
			ctx := context.Background()

			// REST
			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			rec := httptest.NewRecorder()
			validated(t, mux).ServeHTTP(rec, httptest.NewRequest("GET", "/v1/services/web", nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("REST GET: %d %s", rec.Code, rec.Body)
			}
			var restBody struct {
				ServiceDetails map[string]any `json:"serviceDetails"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &restBody); err != nil {
				t.Fatalf("decode REST body: %v", err)
			}
			gotAddr, addrPresent := restBody.ServiceDetails["internalAddress"]
			if tc.wantAddr == "" && addrPresent {
				t.Errorf("REST internalAddress present for %s, want absent", tc.svcType)
			}
			if tc.wantAddr != "" && gotAddr != tc.wantAddr {
				t.Errorf("REST internalAddress = %v, want %q", gotAddr, tc.wantAddr)
			}
			gotURL, urlPresent := restBody.ServiceDetails["url"]
			if tc.wantRESTURL == "" && urlPresent {
				t.Errorf("REST serviceDetails.url = %v, want absent (Render has none for a worker)", gotURL)
			}
			if tc.wantRESTURL != "" && gotURL != tc.wantRESTURL {
				t.Errorf("REST serviceDetails.url = %v, want %q", gotURL, tc.wantRESTURL)
			}

			// GraphQL
			schema, err := graphql.NewSchema(graphql.SchemaConfig{
				Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
			})
			if err != nil {
				t.Fatalf("schema: %v", err)
			}
			res := graphql.Do(graphql.Params{Schema: schema, Context: ctx,
				RequestString: `{ service(id: "web") { internalAddress } }`})
			if len(res.Errors) > 0 {
				t.Fatalf("gql: %v", res.Errors)
			}
			gqlAddr := res.Data.(map[string]any)["service"].(map[string]any)["internalAddress"]
			if tc.wantAddr == "" && gqlAddr != "" {
				t.Errorf("GraphQL internalAddress = %v, want empty", gqlAddr)
			}
			if tc.wantAddr != "" && gqlAddr != tc.wantAddr {
				t.Errorf("GraphQL internalAddress = %v, want %q", gqlAddr, tc.wantAddr)
			}

			// MCP (get_service's handler, the same toRenderService REST's GET uses)
			handler := svc.serviceTool(svc.Get)
			_, mcpService, err := handler(ctx, nil, serviceArgs{ServiceID: "web"})
			if err != nil {
				t.Fatalf("MCP get_service: %v", err)
			}
			mcpAddr, mcpPresent := mcpService.ServiceDetails["internalAddress"]
			if tc.wantAddr == "" && mcpPresent {
				t.Errorf("MCP internalAddress present, want absent")
			}
			if tc.wantAddr != "" && mcpAddr != tc.wantAddr {
				t.Errorf("MCP internalAddress = %v, want %q", mcpAddr, tc.wantAddr)
			}
		})
	}
}

// TestSlugPresentOnAllThreeSurfaces is w4/m20/t002's adapter-parity check:
// the globally-unique platform-host slug (spec.subdomain, minted w4/m19,
// falling back to the CR name when unset) reads back identically over
// REST, GraphQL and MCP — including the suffixed case a cross-tenant name
// collision produces. REST's GET and MCP's get_service both delegate to the
// same toRenderService(AppView) the assertions below share, so this also
// proves MCP without standing up a full mcp.Server transport.
func TestSlugPresentOnAllThreeSurfaces(t *testing.T) {
	for _, tc := range []struct {
		name      string
		subdomain string
		want      string
	}{
		{name: "bare-name-free-platform-wide", subdomain: "", want: "web"},
		{name: "suffixed-on-cross-tenant-collision", subdomain: "web-a1b2", want: "web-a1b2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := sampleApp("web")
			app.Spec.Subdomain = tc.subdomain
			svc, _ := newService(nil, app)
			ctx := context.Background()

			// REST
			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			rec := httptest.NewRecorder()
			validated(t, mux).ServeHTTP(rec, httptest.NewRequest("GET", "/v1/services/web", nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("REST GET: %d %s", rec.Code, rec.Body)
			}
			var restBody map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &restBody); err != nil {
				t.Fatalf("decode REST body: %v", err)
			}
			if got := restBody["slug"]; got != tc.want {
				t.Errorf("REST slug = %v, want %q", got, tc.want)
			}

			// GraphQL
			schema, err := graphql.NewSchema(graphql.SchemaConfig{
				Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
			})
			if err != nil {
				t.Fatalf("schema: %v", err)
			}
			res := graphql.Do(graphql.Params{Schema: schema, Context: ctx,
				RequestString: `{ service(id: "web") { slug } }`})
			if len(res.Errors) > 0 {
				t.Fatalf("gql: %v", res.Errors)
			}
			if got := res.Data.(map[string]any)["service"].(map[string]any)["slug"]; got != tc.want {
				t.Errorf("GraphQL slug = %v, want %q", got, tc.want)
			}

			// MCP (get_service's handler, the same toRenderService REST's GET uses)
			handler := svc.serviceTool(svc.Get)
			_, mcpService, err := handler(ctx, nil, serviceArgs{ServiceID: "web"})
			if err != nil {
				t.Fatalf("MCP get_service: %v", err)
			}
			if mcpService.Slug != tc.want {
				t.Errorf("MCP slug = %q, want %q", mcpService.Slug, tc.want)
			}
		})
	}
}

// TestSuspendersPresentOnAllThreeSurfaces is w4/014's adapter-parity check:
// Render's suspenders array lists every holder of an App's suspension
// (w5/m776), in Render's enum order, and [] otherwise — always an array,
// never null, and never a faked value bex has no source for (admin, …). A
// suspension written before the owner's mark existed reads ["user"]. Same
// three-surface shape as the slug test above.
func TestSuspendersPresentOnAllThreeSurfaces(t *testing.T) {
	for _, tc := range []struct {
		name        string
		suspended   bool
		annotations map[string]string
		want        []string
	}{
		{name: "running-app-empty-array", suspended: false, want: []string{}},
		{name: "user-suspended-app", suspended: true, want: []string{"user"}},
		{name: "running-app-stale-marks", suspended: false,
			annotations: map[string]string{core.AnnotUserSuspended: "x", core.AnnotFreeHoursSuspended: "2020-01"}, want: []string{}},
		{name: "user-and-billing", suspended: true,
			annotations: map[string]string{core.AnnotUserSuspended: "x", core.AnnotFreeHoursSuspended: "2026-12"}, want: []string{"billing", "user"}},
		// w5/m777: a Free web service's high egress is a billing holder.
		{name: "user-and-high-egress", suspended: true,
			annotations: map[string]string{core.AnnotUserSuspended: "x", core.AnnotHighEgressSuspended: "2026-12-05T00:00:00Z"}, want: []string{"billing", "user"}},
		{name: "user-and-crash-loop", suspended: true,
			annotations: map[string]string{core.AnnotUserSuspended: "x", core.AnnotCrashLoopSuspended: "2026-12-04T00:00:00Z"}, want: []string{"user", "stuck_crashlooping"}},
		{name: "every-holder", suspended: true,
			annotations: map[string]string{core.AnnotUserSuspended: "x", core.AnnotBillingEnforcement: "enf-1", core.AnnotCrashLoopSuspended: "2026-12-04T00:00:00Z"},
			want:        []string{"billing", "user", "stuck_crashlooping"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := sampleApp("web")
			app.Spec.Suspended = tc.suspended
			app.Annotations = tc.annotations
			svc, _ := newService(nil, app)
			ctx := context.Background()

			// REST
			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			rec := httptest.NewRecorder()
			validated(t, mux).ServeHTTP(rec, httptest.NewRequest("GET", "/v1/services/web", nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("REST GET: %d %s", rec.Code, rec.Body)
			}
			var restBody map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &restBody); err != nil {
				t.Fatalf("decode REST body: %v", err)
			}
			got, ok := restBody["suspenders"].([]any)
			if !ok {
				t.Fatalf("REST suspenders = %v (%T), want a JSON array (never null)", restBody["suspenders"], restBody["suspenders"])
			}
			if fmt.Sprint(got) != fmt.Sprint(tc.want) {
				t.Errorf("REST suspenders = %v, want %v", got, tc.want)
			}

			// GraphQL
			schema, err := graphql.NewSchema(graphql.SchemaConfig{
				Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
			})
			if err != nil {
				t.Fatalf("schema: %v", err)
			}
			res := graphql.Do(graphql.Params{Schema: schema, Context: ctx,
				RequestString: `{ service(id: "web") { suspenders } }`})
			if len(res.Errors) > 0 {
				t.Fatalf("gql: %v", res.Errors)
			}
			gqlGot, ok := res.Data.(map[string]any)["service"].(map[string]any)["suspenders"].([]any)
			if !ok {
				t.Fatalf("GraphQL suspenders not a list")
			}
			if fmt.Sprint(gqlGot) != fmt.Sprint(tc.want) {
				t.Errorf("GraphQL suspenders = %v, want %v", gqlGot, tc.want)
			}

			// MCP (get_service's handler, the same toRenderService REST's GET uses)
			handler := svc.serviceTool(svc.Get)
			_, mcpService, err := handler(ctx, nil, serviceArgs{ServiceID: "web"})
			if err != nil {
				t.Fatalf("MCP get_service: %v", err)
			}
			if mcpService.Suspenders == nil {
				t.Fatalf("MCP suspenders = nil, want an array (never null)")
			}
			if !slices.Equal(mcpService.Suspenders, tc.want) {
				t.Errorf("MCP suspenders = %v, want %v", mcpService.Suspenders, tc.want)
			}
		})
	}
}

// w3/125: GraphQL's billingSuspension says which allowance a "billing"
// suspension is for, in Render's dashboard words, so the dashboard can show
// Render's banner for each; REST and MCP keep Render's suspenders enum, where
// both causes read "billing".
func TestBillingSuspensionNamesTheAllowance(t *testing.T) {
	for _, tc := range []struct {
		name        string
		suspended   bool
		annotations map[string]string
		suspenders  string
		want        any
	}{
		{name: "free-hours", suspended: true, annotations: map[string]string{core.AnnotFreeHoursSuspended: "2026-11"},
			suspenders: "billing", want: BillingSuspensionFreeHours},
		{name: "bandwidth", suspended: true, annotations: map[string]string{core.AnnotBandwidthSuspended: "2026-11"},
			suspenders: "billing", want: BillingSuspensionBandwidth},
		// Render's banner checks Monthly Quota Exceeded first.
		{name: "both", suspended: true, annotations: map[string]string{core.AnnotFreeHoursSuspended: "2026-11", core.AnnotBandwidthSuspended: "2026-11"},
			suspenders: "billing", want: BillingSuspensionBandwidth},
		// w5/m777: Free Tier High Egress, checked after Free Tier Usage
		// Exceeded.
		{name: "high-egress", suspended: true, annotations: map[string]string{core.AnnotHighEgressSuspended: "2026-12-05T00:00:00Z"},
			suspenders: "billing", want: BillingSuspensionHighEgress},
		{name: "free-hours-and-high-egress", suspended: true,
			annotations: map[string]string{core.AnnotFreeHoursSuspended: "2026-12", core.AnnotHighEgressSuspended: "2026-12-05T00:00:00Z"},
			suspenders:  "billing", want: BillingSuspensionFreeHours},
		{name: "crash-loop", suspended: true, annotations: map[string]string{core.AnnotCrashLoopSuspended: "2026-11-03T12:00:00Z"},
			suspenders: "stuck_crashlooping", want: nil},
		// Overdue-invoice enforcement is a platform suspension (edge serves
		// the platform page, PlatformSuspended), so it reports "billing"
		// with no named allowance — the dashboard's byPlatform fallback.
		{name: "billing-enforcement", suspended: true, annotations: map[string]string{core.AnnotBillingEnforcement: "marker-1"},
			suspenders: "billing", want: nil},
		{name: "user", suspended: true, suspenders: "user", want: nil},
		{name: "running", suspended: false, annotations: map[string]string{core.AnnotFreeHoursSuspended: "2026-11"},
			suspenders: "", want: nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := sampleApp("web")
			app.Spec.Suspended = tc.suspended
			app.Annotations = tc.annotations
			svc, _ := newService(nil, app)
			ctx := context.Background()

			schema, err := graphql.NewSchema(graphql.SchemaConfig{
				Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
			})
			if err != nil {
				t.Fatalf("schema: %v", err)
			}
			res := graphql.Do(graphql.Params{Schema: schema, Context: ctx,
				RequestString: `{ service(id: "web") { suspenders billingSuspension } }`})
			if len(res.Errors) > 0 {
				t.Fatalf("gql: %v", res.Errors)
			}
			got := res.Data.(map[string]any)["service"].(map[string]any)
			if got["billingSuspension"] != tc.want {
				t.Errorf("GraphQL billingSuspension = %v, want %v", got["billingSuspension"], tc.want)
			}
			var gqlSuspenders []string
			for _, s := range got["suspenders"].([]any) {
				gqlSuspenders = append(gqlSuspenders, s.(string))
			}
			if strings.Join(gqlSuspenders, ",") != tc.suspenders {
				t.Errorf("GraphQL suspenders = %v, want %q", gqlSuspenders, tc.suspenders)
			}

			// REST and MCP project the same view: Render's enum only.
			v, err := svc.Get(ctx, "web")
			if err != nil {
				t.Fatal(err)
			}
			if rest := strings.Join(toRenderService(v).Suspenders, ","); rest != tc.suspenders {
				t.Errorf("REST/MCP suspenders = %q, want %q", rest, tc.suspenders)
			}
		})
	}
}

// --- Workspace-scoped List/Get/Create (w1/m9) ---

// fakeWorkspace is a map-backed core.WorkspaceResolver: identities not in the
// map resolve ok=false — an unbound caller, or the store-on legacy path.
type fakeWorkspace map[string]string

func (f fakeWorkspace) Tenant(_ context.Context, id core.Identity) (string, bool) {
	tid, ok := f[id.Subject]
	return tid, ok
}

// IsMember: a map-backed caller belongs to exactly the one workspace it
// resolves to — the single-membership case every pre-w6/m14 test is written
// against. Multi-membership callers use a richer fake (see the m14 tests).
func (f fakeWorkspace) IsMember(_ context.Context, id core.Identity, tenantID string) (bool, error) {
	tid, ok := f[id.Subject]
	return ok && tid == tenantID, nil
}

// tenantApp mirrors what a store-managed create actually produces under
// per-tenant namespaces (ADR043): the App lives in its own workspace's `<ws>`
// namespace (== tenantID, store.WorkspaceNamespace) and carries LabelServiceName
// alongside LabelTenant (service.go's planStackApp) — both are load-bearing:
// List scopes InNamespace(tenantID), while GetApp's cluster-wide by-name
// fallback keys on LabelServiceName regardless of namespace.
func tenantApp(name, tenantID string) *appv1alpha1.App {
	a := sampleApp(name)
	a.Namespace = tenantID
	a.Labels = map[string]string{core.LabelTenant: tenantID, core.LabelServiceName: name}
	return a
}

func newTenantService(ws core.WorkspaceResolver, apps ...*appv1alpha1.App) (*Service, client.Client) {
	objs := make([]client.Object, len(apps))
	for i, a := range apps {
		objs[i] = a
	}
	cl := fakeClient(objs...)
	return &Service{
		Base:          &core.Base{Client: cl, Namespace: "default", Workspace: ws},
		DomainTraffic: allowDomainTraffic{},
	}, cl
}

func TestListScopedToCallerTenant(t *testing.T) {
	svc, _ := newTenantService(fakeWorkspace{"identity-a": "tea-a"},
		tenantApp("web", "tea-a"), tenantApp("db", "tea-a"), tenantApp("other", "tea-b"))
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "identity-a", Method: "session"})

	list, err := svc.List(ctx, "")
	if err != nil || len(list) != 2 {
		t.Fatalf("List: %v len=%d, want 2 (tea-a's apps only)", err, len(list))
	}
	for _, a := range list {
		if a.Name != "web" && a.Name != "db" {
			t.Errorf("List leaked a cross-tenant App: %+v", a)
		}
	}
}

func TestListUnresolvedCallerSeesNothing(t *testing.T) {
	// Store on but the caller resolves to no tenant — must not silently fall
	// back to an unfiltered (every-tenant) list.
	svc, _ := newTenantService(fakeWorkspace{}, tenantApp("web", "tea-a"))
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "unbound", Method: "oauth2"})

	list, err := svc.List(ctx, "")
	if err != nil || len(list) != 0 {
		t.Fatalf("List for unresolved caller: %v len=%d, want 0", err, len(list))
	}
}

func TestListOmitsDeletingApp(t *testing.T) {
	// w3/m46: a resource whose deletion is in flight (a finalizer holds the CR
	// through teardown — a static site's S3-prefix cleanup Job can run for tens
	// of seconds) must leave the list at once, matching Render and the by-id Get
	// (which 404s once the store row is gone). Before this it lingered rendered
	// as "Deleting", which the dashboard shows as the meaningless "Unknown".
	deleting := tenantApp("gone", "tea-a")
	now := metav1.Now()
	deleting.DeletionTimestamp = &now
	// The fake client only retains an object marked for deletion while a
	// finalizer holds it — which is exactly the real teardown state.
	deleting.Finalizers = []string{"app.bex.co/finalizer"}

	svc, _ := newTenantService(fakeWorkspace{"identity-a": "tea-a"},
		tenantApp("web", "tea-a"), deleting)
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "identity-a", Method: "session"})

	list, err := svc.List(ctx, "")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 1 || list[0].Name != "web" {
		t.Fatalf("List returned %d apps, want just [web] (the deleting App must be hidden)", len(list))
	}
}

func TestGetCrossTenantByNameIsNotFound(t *testing.T) {
	// Round-7 F8: a by-NAME lookup whose every candidate denied reports absence
	// — the closed oracle is the point (a name probe must not distinguish a
	// foreign App from a missing one). The denial itself still ran; only the
	// observable collapsed. Typed srv-… ids keep their distinct 403.
	svc, _ := newTenantService(fakeWorkspace{"identity-a": "tea-a"}, tenantApp("other", "tea-b"))
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "identity-a", Method: "session"})

	if _, err := svc.Get(ctx, "other"); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("cross-tenant Get by name: got %v, want ErrNotFound (indistinguishable from absent)", err)
	}
}

func TestGetSameTenantSucceeds(t *testing.T) {
	svc, _ := newTenantService(fakeWorkspace{"identity-a": "tea-a"}, tenantApp("web", "tea-a"))
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "identity-a", Method: "session"})

	if _, err := svc.Get(ctx, "web"); err != nil {
		t.Errorf("same-tenant Get: %v", err)
	}
}

func TestCreateStampsCallerTenantLabel(t *testing.T) {
	svc, cl := newTenantService(fakeWorkspace{"identity-a": "tea-a"})
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "identity-a", Method: "session"})

	if _, err := svc.create(ctx, CreateRequest{Name: "fresh", Image: "img:1"}); err != nil {
		t.Fatalf("create: %v", err)
	}
	a := getTenantApp(t, cl, "tea-a", "fresh")
	if a.Labels[core.LabelTenant] != "tea-a" {
		t.Fatalf("created App tenant label = %q, want tea-a", a.Labels[core.LabelTenant])
	}
	// The caller must be able to see/manage what it just created — the whole
	// point of stamping the label on create.
	if _, err := svc.Get(ctx, "fresh"); err != nil {
		t.Errorf("Get on just-created App: %v (label must make it visible to its own owner)", err)
	}
}

// A repo-backed create is accepted and validated (spec.repo set, branch
// defaulted), but must not pretend to be live — its URL/phase come from
// observed status, empty until w1/m5's builds converge it. The truthful
// superset rule: accept the intent, never fake the outcome.
func TestCreateRepoBackedIsAcceptedNotLive(t *testing.T) {
	svc, cl := newService(nil)
	v, err := svc.create(context.Background(), CreateRequest{Name: "from-git", Repo: "https://github.com/bex/hello"})
	if err != nil {
		t.Fatalf("repo-backed create: %v", err)
	}
	if v.URL != "" || v.Phase != "" {
		t.Errorf("a just-created repo App must not report a live URL/phase, got url=%q phase=%q", v.URL, v.Phase)
	}
	a := getApp(t, cl, "from-git")
	if a.Spec.Repo != "https://github.com/bex/hello" || a.Spec.Branch != "main" {
		t.Errorf("repo/branch not persisted: repo=%q branch=%q", a.Spec.Repo, a.Spec.Branch)
	}
	if a.Spec.Image != "" {
		t.Errorf("a repo-backed App must carry no image (build produces it), got %q", a.Spec.Image)
	}
}

func TestStoreOffListAndGetIgnoreTenantLabelsUnchanged(t *testing.T) {
	// Workspace nil (store off): byte-identical to before tenant onboarding —
	// every App in the namespace is visible regardless of label. Store-off
	// deployments have no NamespaceReconciler/per-tenant namespaces at all, so
	// (unlike tenantApp) these fixtures stay in the shared "default" namespace
	// a store-off apps.Service actually creates into.
	web := sampleApp("web")
	web.Labels = map[string]string{core.LabelTenant: "tea-a"}
	other := sampleApp("other")
	other.Labels = map[string]string{core.LabelTenant: "tea-b"}
	svc, _ := newService(nil, web, other)
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "identity-a", Method: "session"})

	list, err := svc.List(ctx, "")
	if err != nil || len(list) != 2 {
		t.Fatalf("store-off List: %v len=%d, want 2 (unfiltered)", err, len(list))
	}
	if _, err := svc.Get(ctx, "other"); err != nil {
		t.Errorf("store-off Get across tenants: %v, want success", err)
	}
}

// --- Unified create path (w2/m11) ---

// newTenantStoreService builds a Service with both a workspace resolver and a
// recording store — the unified create path (store on + tenant resolved).
func newTenantStoreService(ws core.WorkspaceResolver, st IntentStore, apps ...*appv1alpha1.App) (*Service, client.Client) {
	objs := make([]client.Object, len(apps))
	for i, a := range apps {
		objs[i] = a
	}
	cl := fakeClient(objs...)
	return &Service{Base: &core.Base{Client: cl, Namespace: "default", Workspace: ws}, Store: st}, cl
}

func TestCreateWritesStoreRowWhenStoreAndTenantResolved(t *testing.T) {
	rec := &recordingStore{}
	svc, cl := newTenantStoreService(fakeWorkspace{"id-a": "tea-a"}, rec)
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", Method: "session"})

	if _, err := svc.create(ctx, CreateRequest{Name: "web", Image: "nginx:1"}); err != nil {
		t.Fatalf("create: %v", err)
	}
	// A store row must have been written.
	if len(rec.appCreates) != 1 {
		t.Fatalf("want 1 store row, got %d", len(rec.appCreates))
	}
	got := rec.appCreates[0]
	if got.TenantID != "tea-a" || got.Name != "web" || got.Image != "nginx:1" {
		t.Errorf("store row = %+v", got)
	}
	// CR must carry the three store labels (managed-by, app-id, tenant).
	a := getTenantApp(t, cl, "tea-a", "web")
	if a.Labels[store.LabelManagedBy] != store.ManagedByValue {
		t.Errorf("CR missing managed-by label: %v", a.Labels)
	}
	if a.Labels[store.LabelAppID] != "srv-test" {
		t.Errorf("CR LabelAppID = %q, want srv-test", a.Labels[store.LabelAppID])
	}
	if a.Labels[core.LabelTenant] != "tea-a" {
		t.Errorf("CR LabelTenant = %q, want tea-a", a.Labels[core.LabelTenant])
	}
}

// createErrorClient fails the real App create after a create's plan has
// passed — a race, or a transient API failure. The plan's own dry-run create
// persists nothing and goes through, as admission would have accepted it.
type createErrorClient struct {
	client.Client
	err error
}

func (c createErrorClient) Create(ctx context.Context, obj client.Object, opts ...client.CreateOption) error {
	var options client.CreateOptions
	options.ApplyOptions(opts)
	if slices.Contains(options.DryRun, metav1.DryRunAll) {
		return c.Client.Create(ctx, obj, opts...)
	}
	return c.err
}

func TestCreateRollsBackStoreRowWhenCRCreateFails(t *testing.T) {
	rec := &recordingStore{}
	wantErr := errors.New("CRD rejected App")
	svc := &Service{
		Base: &core.Base{
			Client:    createErrorClient{Client: fakeClient(), err: wantErr},
			Namespace: "default",
			Workspace: fakeWorkspace{"id-a": "tea-a"},
		},
		Store: rec,
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", Method: "session"})

	if _, err := svc.create(ctx, CreateRequest{Name: "web", Image: "nginx:1"}); !errors.Is(err, wantErr) {
		t.Fatalf("create error = %v, want wrapped CR create error", err)
	}
	if len(rec.appCreates) != 1 {
		t.Fatalf("store creates = %d, want 1", len(rec.appCreates))
	}
	if len(rec.deleteCalls) != 1 || rec.deleteCalls[0] != "srv-test" {
		t.Fatalf("store rollback deletes = %v, want [srv-test]", rec.deleteCalls)
	}
}

func TestCreateSkipsStoreRowWhenNoTenant(t *testing.T) {
	// Store wired but caller not bound to a tenant — must fall back to direct CR.
	rec := &recordingStore{}
	svc, cl := newTenantStoreService(fakeWorkspace{}, rec) // empty map = no tenant
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "unbound", Method: "oauth2"})

	if _, err := svc.create(ctx, CreateRequest{Name: "bare", Image: "nginx:1"}); err != nil {
		t.Fatalf("create: %v", err)
	}
	if len(rec.appCreates) != 0 {
		t.Errorf("unbound caller must not write a store row, got %d", len(rec.appCreates))
	}
	// CR must still be created without store labels.
	a := getApp(t, cl, "bare")
	if a.Labels[store.LabelManagedBy] != "" {
		t.Errorf("unbound create must not stamp managed-by: %v", a.Labels)
	}
}

// TestCreateConflictsOnExistingStoreManagedAppWritesNoDeployRow is the w4/m19
// replacement for the old "create redeploys a store-managed app" contract:
// Create now rejects the existing name outright, and — unlike a real redeploy
// (Deploy/Restart) — must never open a deploy row for a create it refused.
func TestCreateConflictsOnExistingStoreManagedAppWritesNoDeployRow(t *testing.T) {
	rec := &recordingStore{}
	svc, _ := newService(rec, managedApp("web", "srv-1"))

	if _, err := svc.create(context.Background(), CreateRequest{Name: "web", Image: "nginx:2"}); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("create on existing name: got %v, want ErrConflict", err)
	}
	if len(rec.deployCalls) != 0 {
		t.Errorf("a rejected create must not open a deploy row, got %d", len(rec.deployCalls))
	}
}

func TestCreateConflictsOnExistingUnmanagedApp(t *testing.T) {
	rec := &recordingStore{}
	svc, _ := newService(rec, sampleApp("hand"))

	if _, err := svc.create(context.Background(), CreateRequest{Name: "hand", Image: "nginx:2"}); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("create on existing name: got %v, want ErrConflict", err)
	}
	if len(rec.deployCalls) != 0 {
		t.Errorf("a rejected create must not open a deploy row, got %d", len(rec.deployCalls))
	}
}

// --- Single writer of intent (store-managed vs hand-applied) ---

type recordingStore struct {
	disks           map[string]store.Disk
	diskUpdateCalls int
	policyCalls     []string
	portCalls       []struct {
		id   string
		port int32
		mode string
	}
	calls []struct {
		id        string
		suspended bool
	}
	tierCalls []struct {
		id   string
		tier string
	}
	replicasCalls []struct {
		id       string
		replicas int32
	}
	idleTTLCalls []struct {
		id      string
		seconds int32
	}
	displayNameCalls []struct {
		id          string
		displayName string
	}
	domainAdds     []struct{ id, host, redirectForName string }
	domainRems     []struct{ id, host string }
	domainReplaces []struct {
		id      string
		primary string
		hosts   []string
	}
	deleteCalls []string
	appCreates  []store.App
	deployCalls []store.Deploy
	// adopted is each CreateDeploy's store.AdoptedRelease (w8/396), and
	// credentials its store.ReleaseCredential (w27/007).
	adopted     []int64
	credentials []string
	// priorCommit is what LatestDeployCommit returns — set in tests that assert
	// config_change rows inherit the running release's provenance (w4/m100).
	priorCommit  store.CommitInfo
	imageCalls   []struct{ id, image string }
	sourceCalls  int
	sourceWrites []struct{ id, repo, image, branch string }
	// notFoundOnDelete makes DeleteApp report the row is already gone, so a test
	// can assert the verb still deletes the CR (idempotent end state).
	notFoundOnDelete bool
	err              error
	// protectedStatus, keyed by app id, backs GetAppProtectedStatus (w6/m19) —
	// an id absent from the map reports "unprotected", matching the store's
	// own default for an App outside any environment.
	protectedStatus map[string]string
	// takenDisplayNames are names SetAppDisplayName refuses as already in use,
	// and a create's plan finds taken (ServiceNameTaken). takenMeanwhile are
	// labels taken only once the plan has passed: CreateApp refuses them.
	takenDisplayNames, takenMeanwhile map[string]bool
	// claimedHosts are hosts another service already claims, verified or
	// pending: DomainHostsClaimed reports them, and ReplaceDomains refuses
	// them as the unique domains.host constraint does.
	claimedHosts map[string]bool
	// protectedCalls counts GetAppProtectedStatus round trips, so a test can
	// assert the per-request memo (requestmemo.go) actually collapses them.
	protectedCalls int
	// protectedErr is the protection lookup's own failure, deliberately separate
	// from err: err stands for "a row write failed", and several verbs are
	// specified to survive that (the spec patch already landed). A protection
	// lookup that fails is the opposite — it must fail the verb closed — so a
	// test asking for one has to ask for it explicitly (w4/m126).
	protectedErr error
	environments map[string]store.Environment
	// releaseDeploys names the deploy row of an App's release generation,
	// DeployIDByGeneration's answer (w1/m661); a release absent from it has
	// none.
	releaseDeploys       map[releaseKey]string
	releaseDeployLookups int
	// liveDeploys seeds ListDeploys' answer, filtered by the requested
	// statuses as the store filters; listErr fails the list. Empty (the
	// default) means no deploy rows at all — the state the restart row
	// must project as no_running_instance.
	liveDeploys []store.Deploy
	listErr     error
}

// releaseKey is one App's release generation.
type releaseKey struct {
	appID      string
	generation int64
}

func (r *recordingStore) GetEnvironment(_ context.Context, id string) (store.Environment, error) {
	if r.err != nil {
		return store.Environment{}, r.err
	}
	if environment, ok := r.environments[id]; ok {
		return environment, nil
	}
	return store.Environment{}, fmt.Errorf("environment: %w", store.ErrNotFound)
}

func (r *recordingStore) GetAppProtectedStatus(_ context.Context, id string) (string, error) {
	r.protectedCalls++
	if r.protectedErr != nil {
		return "", r.protectedErr
	}
	if status, ok := r.protectedStatus[id]; ok {
		return status, nil
	}
	return "unprotected", nil
}

func (r *recordingStore) CreateApp(_ context.Context, a store.App) (store.App, error) {
	if r.err != nil {
		return store.App{}, r.err
	}
	if r.takenMeanwhile[a.DisplayName] {
		return store.App{}, store.ErrServiceLabelTaken
	}
	a.ID = store.ServiceIDKind(a.Type).Prefix() + "-test"
	a.FirstDeployID = "dep-test"
	if a.Slug == "" {
		a.Slug = a.Name // store.CreateApp's first choice
	}
	if disk := a.InitialDisk; disk != nil {
		if _, err := r.CreateDisk(context.Background(), a.TenantID, a.ID, disk.Name, disk.MountPath, disk.SizeGB); err != nil {
			return store.App{}, err
		}
	}
	r.appCreates = append(r.appCreates, a)
	return a, nil
}

// ServiceNameTaken and DomainHostsClaimed are reads: err stands for a failed
// row write, so they do not consult it.
func (r *recordingStore) ServiceNameTaken(_ context.Context, _, _, name string) (bool, error) {
	return r.takenDisplayNames[name], nil
}

func (r *recordingStore) DomainHostsClaimed(_ context.Context, hosts []string) ([]string, error) {
	return r.DomainHostsClaimedExcept(context.Background(), hosts, "")
}

func (r *recordingStore) DomainHostsClaimedExcept(_ context.Context, hosts []string, _ string) ([]string, error) {
	var claimed []string
	for _, host := range hosts {
		if r.claimedHosts[host] {
			claimed = append(claimed, host)
		}
	}
	return claimed, nil
}

func (r *recordingStore) CreateDeploy(ctx context.Context, appID, trigger, image string, generation int64, commit store.CommitInfo, triggeredBy string, clearCache ...bool) (store.Deploy, error) {
	r.adopted = append(r.adopted, store.AdoptedRelease(ctx))
	if r.err != nil {
		return store.Deploy{}, r.err
	}
	d := store.Deploy{ID: "dep-test", AppID: appID, Trigger: trigger, Image: image, Generation: generation, Commit: commit.Hash, CommitMessage: commit.Message, TriggeredBy: triggeredBy, Status: store.DeployUpdateInProgress}
	d.BlueprintID, d.BlueprintSyncID = store.BlueprintSyncOf(ctx)
	d.FreePlanTransition, d.Plan = store.FreePlanTransition(ctx), store.ReleasePlan(ctx)
	r.credentials = append(r.credentials, store.ReleaseCredential(ctx))
	r.deployCalls = append(r.deployCalls, d)
	return d, nil
}

func (r *recordingStore) EnsureCheckedDeploy(ctx context.Context, appID string, generation int64, commit store.CommitInfo) (store.Deploy, error) {
	for _, d := range r.deployCalls {
		if d.AppID == appID && d.Generation == generation {
			if d.Trigger != store.TriggerNewCommit || d.Commit != commit.Hash {
				return store.Deploy{}, store.ErrConflict
			}
			return d, nil
		}
	}
	return r.CreateDeploy(ctx, appID, store.TriggerNewCommit, "", generation, commit, "")
}

func (r *recordingStore) CheckedDeploySourceVersion(context.Context, string, string, string, string) (int64, bool, error) {
	return 0, true, r.err
}

func (r *recordingStore) ClearCheckedDeployImage(ctx context.Context, appID, _, _, _ string, _ int64) (bool, error) {
	if err := r.SetAppImage(ctx, appID, ""); err != nil {
		return false, err
	}
	return true, nil
}

func (r *recordingStore) LatestDeployCommit(_ context.Context, _ string) (store.CommitInfo, error) {
	if r.err != nil {
		return store.CommitInfo{}, r.err
	}
	return r.priorCommit, nil
}

func (r *recordingStore) HasDeployFromRepo(_ context.Context, appID, repo string) (bool, error) {
	if r.err != nil {
		return false, r.err
	}
	return slices.ContainsFunc(r.deployCalls, func(d store.Deploy) bool {
		return d.AppID == appID && d.Repo == repo && d.Commit != ""
	}), nil
}

func (r *recordingStore) DeployIDByGeneration(_ context.Context, appID string, generation int64) (string, error) {
	r.releaseDeployLookups++
	if r.err != nil {
		return "", r.err
	}
	return r.releaseDeploys[releaseKey{appID, generation}], nil
}

// ListDeploys answers from liveDeploys, honoring the status filter as the
// store does; listErr fails the list independently of err (a read failure,
// not a refused write).
func (r *recordingStore) ListDeploys(_ context.Context, _ string, filter store.DeployFilter) ([]store.Deploy, error) {
	if r.listErr != nil {
		return nil, r.listErr
	}
	if len(filter.Statuses) == 0 {
		return r.liveDeploys, nil
	}
	var out []store.Deploy
	for _, d := range r.liveDeploys {
		if slices.Contains(filter.Statuses, d.Status) {
			out = append(out, d)
		}
	}
	return out, nil
}

func (r *recordingStore) DeleteApp(_ context.Context, id string) error {
	if r.err != nil {
		return r.err
	}
	if r.notFoundOnDelete {
		return store.ErrNotFound
	}
	r.deleteCalls = append(r.deleteCalls, id)
	return nil
}

func (r *recordingStore) SetAppSuspended(_ context.Context, id string, suspended bool) error {
	if r.err != nil {
		return r.err
	}
	r.calls = append(r.calls, struct {
		id        string
		suspended bool
	}{id, suspended})
	return nil
}

// createdRow is the row CreateApp wrote for id, if it did.
func (r *recordingStore) createdRow(id string) (store.App, bool) {
	for i := len(r.appCreates) - 1; i >= 0; i-- {
		if r.appCreates[i].ID == id {
			return r.appCreates[i], true
		}
	}
	return store.App{}, false
}

// SetAppTier reports a change, as PGStore does, unless the row is known to
// hold tier already: from its last tier write, else its create.
func (r *recordingStore) SetAppTier(_ context.Context, id string, tier string) (bool, error) {
	if r.err != nil {
		return false, r.err
	}
	changed := true
	if row, ok := r.createdRow(id); ok {
		changed = row.Tier != tier
	}
	for _, call := range r.tierCalls {
		if call.id == id {
			changed = call.tier != tier
		}
	}
	r.tierCalls = append(r.tierCalls, struct {
		id   string
		tier string
	}{id, tier})
	return changed, nil
}

func (r *recordingStore) SetAppPort(_ context.Context, id string, port int32, mode string) error {
	if r.err != nil {
		return r.err
	}
	r.portCalls = append(r.portCalls, struct {
		id   string
		port int32
		mode string
	}{id, port, mode})
	return nil
}

func (r *recordingStore) SetAppContainerPolicy(_ context.Context, id, policy string) error {
	if r.err != nil {
		return r.err
	}
	r.policyCalls = append(r.policyCalls, id+"="+policy)
	return nil
}

// SetAppReplicas reports a change unless the row is known to hold replicas
// already, as SetAppTier does.
func (r *recordingStore) SetAppReplicas(_ context.Context, id string, replicas int32) (bool, error) {
	if r.err != nil {
		return false, r.err
	}
	changed := true
	if row, ok := r.createdRow(id); ok {
		changed = row.Replicas != replicas
	}
	for _, call := range r.replicasCalls {
		if call.id == id {
			changed = call.replicas != replicas
		}
	}
	r.replicasCalls = append(r.replicasCalls, struct {
		id       string
		replicas int32
	}{id, replicas})
	return changed, nil
}

func (r *recordingStore) SetAppIdleTTL(_ context.Context, id string, seconds int32) error {
	if r.err != nil {
		return r.err
	}
	r.idleTTLCalls = append(r.idleTTLCalls, struct {
		id      string
		seconds int32
	}{id, seconds})
	return nil
}

func (r *recordingStore) SetAppDisplayName(_ context.Context, id string, displayName string) error {
	if r.err != nil {
		return r.err
	}
	// takenDisplayNames reproduces w8/m47's uniqueness refusal, which the store
	// (not the verb) raises during the write — never for a clear (w4/359).
	if displayName != "" && r.takenDisplayNames[displayName] {
		return store.ErrConflict
	}
	r.displayNameCalls = append(r.displayNameCalls, struct {
		id          string
		displayName string
	}{id, displayName})
	return nil
}

// SetAppSource reports a change unless the row is known to hold the source
// already, as SetAppTier does (sourceWrites keeps no registry credential, so
// after a first write a credential-only change reads as none).
func (r *recordingStore) SetAppSource(_ context.Context, id, repo, image, branch string, registryCredentialID *string) (bool, error) {
	r.sourceCalls++
	if r.err != nil {
		return false, r.err
	}
	next := struct{ id, repo, image, branch string }{id, repo, image, branch}
	changed := true
	if row, ok := r.createdRow(id); ok {
		changed = row.Repo != repo || row.Image != image || row.Branch != branch || !sameStringPtr(row.RegistryCredentialID, registryCredentialID)
	}
	for _, write := range r.sourceWrites {
		if write.id == id {
			changed = write != next
		}
	}
	r.sourceWrites = append(r.sourceWrites, next)
	return changed, nil
}

func (r *recordingStore) SetAppImage(_ context.Context, id string, image string) error {
	if r.err != nil {
		return r.err
	}
	r.imageCalls = append(r.imageCalls, struct{ id, image string }{id, image})
	return nil
}

func (r *recordingStore) AddDomain(_ context.Context, id, host, redirectForName string) error {
	if r.err != nil {
		return r.err
	}
	r.domainAdds = append(r.domainAdds, struct{ id, host, redirectForName string }{id, host, redirectForName})
	return nil
}

func (r *recordingStore) ReplaceDomains(_ context.Context, id, primary string, hosts []string) error {
	if r.err != nil {
		return r.err
	}
	for _, host := range hosts {
		if r.claimedHosts[host] {
			return store.ErrConflict
		}
	}
	r.domainReplaces = append(r.domainReplaces, struct {
		id      string
		primary string
		hosts   []string
	}{id: id, primary: primary, hosts: append([]string(nil), hosts...)})
	return nil
}

func (r *recordingStore) RemoveDomain(_ context.Context, id, host string) error {
	if r.err != nil {
		return r.err
	}
	r.domainRems = append(r.domainRems, struct{ id, host string }{id, host})
	return nil
}

func managedApp(name, appID string) *appv1alpha1.App { return manage(sampleApp(name), appID) }

// manage marks an already-built App as store-managed, for the tests whose
// fixture is not sampleApp.
func manage(a *appv1alpha1.App, appID string) *appv1alpha1.App {
	a.Labels = map[string]string{store.LabelManagedBy: store.ManagedByValue, store.LabelAppID: appID}
	return a
}

// newBaseDomainService builds a store-less Service with BaseDomain/DashboardHost
// set, for the w7/m6 reserved-host guard tests.
func newBaseDomainService(baseDomain, dashboardHost string, apps ...*appv1alpha1.App) (*Service, client.Client) {
	svc, cl := newService(nil, apps...)
	svc.BaseDomain = baseDomain
	svc.DashboardHost = dashboardHost
	return svc, cl
}

func TestSuspendManagedAppWritesRowThenCR(t *testing.T) {
	rec := &recordingStore{}
	svc, cl := newService(rec, managedApp("web", "srv-1"))

	if _, err := svc.Suspend(context.Background(), "web"); err != nil {
		t.Fatalf("Suspend: %v", err)
	}
	if _, err := svc.Resume(context.Background(), "web"); err != nil {
		t.Fatalf("Resume: %v", err)
	}
	if len(rec.calls) != 2 || rec.calls[0].id != "srv-1" || !rec.calls[0].suspended ||
		rec.calls[1].id != "srv-1" || rec.calls[1].suspended {
		t.Fatalf("want row writes [srv-1 true, srv-1 false], got %v", rec.calls)
	}
	if getApp(t, cl, "web").Spec.Suspended {
		t.Fatal("CR should be resumed after the fast-path patch")
	}
}

func TestSuspendUnmanagedAppSkipsStore(t *testing.T) {
	rec := &recordingStore{}
	a := sampleApp("hand")
	a.Labels = map[string]string{core.LabelAppID: "srv-direct"}
	svc, cl := newService(rec, a)

	if _, err := svc.Suspend(context.Background(), "hand"); err != nil {
		t.Fatalf("Suspend: %v", err)
	}
	if len(rec.calls) != 0 {
		t.Fatalf("unmanaged app must not touch the store, got %v", rec.calls)
	}
	if !getApp(t, cl, "hand").Spec.Suspended {
		t.Fatal("CR should be suspended")
	}
}

func TestSetSourceUnmanagedAppWithPublicIDSkipsStore(t *testing.T) {
	rec := &recordingStore{err: errors.New("unexpected store write")}
	a := sampleApp("hand")
	a.Labels = map[string]string{core.LabelAppID: "srv-direct"}
	a.Spec.Image = "old:1"
	svc, cl := newService(rec, a)

	image := "new:1"
	if _, err := svc.SetSourceAndRegistryCredential(context.Background(), "hand", sourcePatch{Image: &image}); err != nil {
		t.Fatalf("SetSourceAndRegistryCredential: %v", err)
	}
	if got := getApp(t, cl, "hand").Spec.Image; got != image {
		t.Fatalf("CR spec.image = %q, want %q", got, image)
	}
}

func TestSuspendRowWriteFailureLeavesCRUntouched(t *testing.T) {
	rec := &recordingStore{err: errors.New("db down")}
	svc, cl := newService(rec, managedApp("web", "srv-1"))

	if _, err := svc.Suspend(context.Background(), "web"); err == nil {
		t.Fatal("want error when the row write fails")
	}
	if getApp(t, cl, "web").Spec.Suspended {
		t.Fatal("CR must not be patched when the row write failed")
	}
}

func TestSuspendWithoutStorePatchesCR(t *testing.T) {
	svc, cl := newService(nil, managedApp("web", "srv-1"))
	if _, err := svc.Suspend(context.Background(), "web"); err != nil {
		t.Fatalf("Suspend: %v", err)
	}
	if !getApp(t, cl, "web").Spec.Suspended {
		t.Fatal("CR should be suspended")
	}
}

// --- SetPlan (instance-tier changes) ---

func TestSetPlanValidatesAndMapsRenderSpelling(t *testing.T) {
	svc, cl := newService(nil, sampleApp("web"))

	v, err := svc.SetPlan(context.Background(), "web", "pro_plus")
	if err != nil {
		t.Fatalf("SetPlan: %v", err)
	}
	if v.Plan != "pro_plus" {
		t.Errorf("view Plan = %q, want %q", v.Plan, "pro_plus")
	}
	if got := getApp(t, cl, "web").Spec.Tier; got != "pro-plus" {
		t.Errorf("spec.tier = %q, want %q (hyphenated id, not the Render spelling)", got, "pro-plus")
	}
}

func TestSetPlanUnknownPlanIsBadRequestAndNoOp(t *testing.T) {
	svc, cl := newService(nil, sampleApp("web"))
	before := getApp(t, cl, "web").Spec.Tier

	if _, err := svc.SetPlan(context.Background(), "web", "gold"); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("unknown plan should be core.ErrBadRequest, got %v", err)
	}
	if got := getApp(t, cl, "web").Spec.Tier; got != before {
		t.Errorf("a rejected plan must not touch spec.tier: got %q, want %q", got, before)
	}
}

func TestSetPlanManagedAppWritesRowThenCR(t *testing.T) {
	rec := &recordingStore{}
	svc, cl := newService(rec, managedApp("web", "srv-1"))

	if _, err := svc.SetPlan(context.Background(), "web", "standard"); err != nil {
		t.Fatalf("SetPlan: %v", err)
	}
	if len(rec.tierCalls) != 1 || rec.tierCalls[0].id != "srv-1" || rec.tierCalls[0].tier != "standard" {
		t.Fatalf("want row write [srv-1 standard], got %v", rec.tierCalls)
	}
	if got := getApp(t, cl, "web").Spec.Tier; got != "standard" {
		t.Errorf("CR spec.tier = %q, want %q", got, "standard")
	}
}

func TestSetPlanUnmanagedAppSkipsStore(t *testing.T) {
	rec := &recordingStore{}
	a := sampleApp("hand")
	a.Labels = map[string]string{core.LabelAppID: "srv-direct"}
	svc, cl := newService(rec, a)

	if _, err := svc.SetPlan(context.Background(), "hand", "standard"); err != nil {
		t.Fatalf("SetPlan: %v", err)
	}
	if len(rec.tierCalls) != 0 {
		t.Fatalf("unmanaged app must not touch the store, got %v", rec.tierCalls)
	}
	if got := getApp(t, cl, "hand").Spec.Tier; got != "standard" {
		t.Errorf("CR spec.tier = %q, want %q", got, "standard")
	}
}

func TestSetPlanRowWriteFailureLeavesCRUntouched(t *testing.T) {
	rec := &recordingStore{err: errors.New("db down")}
	svc, cl := newService(rec, managedApp("web", "srv-1"))
	before := getApp(t, cl, "web").Spec.Tier

	if _, err := svc.SetPlan(context.Background(), "web", "standard"); err == nil {
		t.Fatal("want error when the row write fails")
	}
	if got := getApp(t, cl, "web").Spec.Tier; got != before {
		t.Errorf("spec.tier must be untouched when the row write failed: got %q, want %q", got, before)
	}
}

// --- Scale (manual instance-count changes) ---

func TestScaleSetsReplicas(t *testing.T) {
	svc, cl := newService(nil, sampleApp("web")) // sampleApp starts at 2

	v, err := svc.Scale(context.Background(), "web", 3)
	if err != nil {
		t.Fatalf("Scale: %v", err)
	}
	if v.Replicas != 3 {
		t.Errorf("view Replicas = %d, want 3", v.Replicas)
	}
	if got := getApp(t, cl, "web").Spec.Replicas; got != 3 {
		t.Errorf("spec.replicas = %d, want 3", got)
	}

	// 3 -> 1 converges back down (the DoD's 1->3->1 round trip).
	if _, err := svc.Scale(context.Background(), "web", 1); err != nil {
		t.Fatalf("Scale down: %v", err)
	}
	if got := getApp(t, cl, "web").Spec.Replicas; got != 1 {
		t.Errorf("spec.replicas = %d, want 1 after scale-down", got)
	}
}

// captureAuditSink records emitted audit events for assertions. Audit recording
// is synchronous on the verb's own goroutine (core.RecordAuditEvent), so a plain
// slice with no lock is safe for these single-goroutine tests.
type captureAuditSink struct{ events []core.AuditEvent }

func (c *captureAuditSink) Record(_ context.Context, ev core.AuditEvent) error {
	c.events = append(c.events, ev)
	return nil
}

func (c *captureAuditSink) countVerb(verb string) int {
	n := 0
	for _, e := range c.events {
		if e.Verb == verb {
			n++
		}
	}
	return n
}

// TestScaleNoOpEmitsNoEvent pins scan finding #3's cheapest amplifier closed: a
// scale to the CURRENT replica count records no scale audit event (and therefore
// no webhook delivery), while a real change still records exactly one.
func TestScaleNoOpEmitsNoEvent(t *testing.T) {
	sink := &captureAuditSink{}
	cl := fakeClient(sampleApp("web")) // sampleApp starts at 2
	svc := &Service{Base: &core.Base{Client: cl, Namespace: "default", Audit: sink}}

	if _, err := svc.Scale(context.Background(), "web", 3); err != nil {
		t.Fatalf("Scale 2->3: %v", err)
	}
	if n := sink.countVerb(core.AuditVerbScale); n != 1 {
		t.Fatalf("a real scale recorded %d scale events, want 1", n)
	}
	if _, err := svc.Scale(context.Background(), "web", 3); err != nil {
		t.Fatalf("no-op Scale 3->3: %v", err)
	}
	if n := sink.countVerb(core.AuditVerbScale); n != 1 {
		t.Fatalf("a no-op scale recorded another event (total %d scale events), want still 1", n)
	}
}

// SetPlan compares tiers, as a Blueprint's plan change does (w9/091): another
// spelling of the current plan (Render's exact-size id for starter) records no
// plan_changed, and a real change names each side's Render plan, never the
// spelling the caller sent.
func TestSetPlanToAnotherSpellingOfThePlanRecordsNothing(t *testing.T) {
	app := sampleApp("web")
	app.Spec.Tier = "starter"
	sink := &captureAuditSink{}
	svc := &Service{Base: &core.Base{Client: fakeClient(app), Namespace: "default", Audit: sink}}
	ctx := context.Background()
	if _, err := svc.SetPlan(ctx, "web", "0.5c-512mb"); err != nil {
		t.Fatalf("SetPlan(0.5c-512mb): %v", err)
	}
	if n := sink.countVerb(core.AuditVerbSetPlan); n != 0 {
		t.Fatalf("a plan change to starter's own exact-size id recorded %d plan_changed rows, want 0", n)
	}
	for _, plan := range []string{"standard", "0.5c-512mb"} {
		if _, err := svc.SetPlan(ctx, "web", plan); err != nil {
			t.Fatalf("SetPlan(%s): %v", plan, err)
		}
	}
	var got []string
	for _, ev := range sink.events {
		if ev.Verb == core.AuditVerbSetPlan {
			got = append(got, *ev.PlanFrom+"->"+*ev.PlanTo)
		}
	}
	if want := []string{"starter->standard", "standard->starter"}; !slices.Equal(got, want) {
		t.Fatalf("plan_changed rows = %v, want %v", got, want)
	}
}

func TestScaleOutOfRangeIsBadRequestAndNoOp(t *testing.T) {
	svc, cl := newService(nil, sampleApp("web"))

	for _, n := range []int32{0, -1, 101} {
		if _, err := svc.Scale(context.Background(), "web", n); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("Scale(%d) should be core.ErrBadRequest, got %v", n, err)
		}
	}
	// sampleApp's original count must be untouched by any rejected call.
	if got := getApp(t, cl, "web").Spec.Replicas; got != 2 {
		t.Errorf("a rejected scale must not touch spec.replicas, got %d", got)
	}
}

func TestScaleManagedAppWritesRowThenCR(t *testing.T) {
	rec := &recordingStore{}
	app := managedApp("web", "srv-1")
	app.Spec.Image = ""
	app.Spec.Repo = "https://github.com/bex-co/private.git"
	app.Spec.CloneSecret = "deliberately-unusable-clone-secret"
	svc, cl := newService(rec, app)

	if _, err := svc.Scale(context.Background(), "web", 4); err != nil {
		t.Fatalf("Scale: %v", err)
	}
	if len(rec.replicasCalls) != 1 || rec.replicasCalls[0].id != "srv-1" || rec.replicasCalls[0].replicas != 4 {
		t.Fatalf("want row write [srv-1 4], got %v", rec.replicasCalls)
	}
	if got := getApp(t, cl, "web").Spec.Replicas; got != 4 {
		t.Errorf("CR spec.replicas = %d, want 4", got)
	}
	if len(rec.deployCalls) != 0 {
		t.Fatalf("manual scale must not open a deploy row, got %v", rec.deployCalls)
	}
	if got := getApp(t, cl, "web").Spec.CloneSecret; got != "deliberately-unusable-clone-secret" {
		t.Errorf("manual scale touched clone credential reference: %q", got)
	}
}

func TestScaleUnmanagedAppSkipsStore(t *testing.T) {
	rec := &recordingStore{}
	svc, cl := newService(rec, sampleApp("hand"))

	if _, err := svc.Scale(context.Background(), "hand", 5); err != nil {
		t.Fatalf("Scale: %v", err)
	}
	if len(rec.replicasCalls) != 0 {
		t.Fatalf("unmanaged app must not touch the store, got %v", rec.replicasCalls)
	}
	if got := getApp(t, cl, "hand").Spec.Replicas; got != 5 {
		t.Errorf("CR spec.replicas = %d, want 5", got)
	}
}

func TestScaleRowWriteFailureLeavesCRUntouched(t *testing.T) {
	rec := &recordingStore{err: errors.New("db down")}
	svc, cl := newService(rec, managedApp("web", "srv-1")) // starts at 2

	if _, err := svc.Scale(context.Background(), "web", 7); err == nil {
		t.Fatal("want error when the row write fails")
	}
	if got := getApp(t, cl, "web").Spec.Replicas; got != 2 {
		t.Errorf("spec.replicas must be untouched when the row write failed, got %d", got)
	}
}

// --- SetIdleTTL (only 0, Render's fixed 15-minute spin-down; w1/m1124) ---

func TestSetIdleTTLClearsAStoredWindowToZero(t *testing.T) {
	app := sampleApp("web")
	app.Spec.Tier = "free"
	app.Spec.IdleTTLSeconds = 900 // a window an older bex accepted
	svc, cl := newService(nil, app)

	// The literal 0 round-trips UNREWRITTEN: the operator resolves it to the
	// platform window (w6/m116).
	v, err := svc.SetIdleTTL(context.Background(), "web", 0)
	if err != nil {
		t.Fatalf("SetIdleTTL(0): %v", err)
	}
	if v.IdleTTLSeconds != 0 {
		t.Errorf("view IdleTTLSeconds = %d, want 0", v.IdleTTLSeconds)
	}
	if got := getApp(t, cl, "web").Spec.IdleTTLSeconds; got != 0 {
		t.Errorf("spec.idleTTLSeconds = %d, want 0 stored unrewritten (operator resolves it to the default)", got)
	}
}

func TestSetIdleTTLRefusesEveryWindowButZeroAndChangesNothing(t *testing.T) {
	app := sampleApp("web")
	app.Spec.Tier = "free"
	svc, cl := newService(nil, app) // sampleApp starts with idleTTL unset (0)

	for _, n := range []int32{-1, 1, 900, 3600, 7 * 24 * 60 * 60} {
		_, err := svc.SetIdleTTL(context.Background(), "web", n)
		if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), IdleTTLFixedMessage) {
			t.Errorf("SetIdleTTL(%d) = %v, want core.ErrBadRequest with the fixed-window message", n, err)
		}
	}
	if got := getApp(t, cl, "web").Spec.IdleTTLSeconds; got != 0 {
		t.Errorf("a rejected idle-TTL must not touch spec.idleTTLSeconds, got %d", got)
	}
}

func TestSetIdleTTLManagedAppWritesRowThenCR(t *testing.T) {
	rec := &recordingStore{}
	app := managedApp("web", "srv-1")
	app.Spec.Tier = "free"
	app.Spec.IdleTTLSeconds = 600
	svc, cl := newService(rec, app)

	if _, err := svc.SetIdleTTL(context.Background(), "web", 0); err != nil {
		t.Fatalf("SetIdleTTL: %v", err)
	}
	if len(rec.idleTTLCalls) != 1 || rec.idleTTLCalls[0].id != "srv-1" || rec.idleTTLCalls[0].seconds != 0 {
		t.Fatalf("want row write [srv-1 0], got %v", rec.idleTTLCalls)
	}
	if got := getApp(t, cl, "web").Spec.IdleTTLSeconds; got != 0 {
		t.Errorf("CR spec.idleTTLSeconds = %d, want 0", got)
	}
}

func TestSetIdleTTLUnmanagedAppSkipsStore(t *testing.T) {
	rec := &recordingStore{}
	app := sampleApp("hand")
	app.Spec.Tier = "free"
	app.Spec.IdleTTLSeconds = 300
	svc, cl := newService(rec, app)

	if _, err := svc.SetIdleTTL(context.Background(), "hand", 0); err != nil {
		t.Fatalf("SetIdleTTL: %v", err)
	}
	if len(rec.idleTTLCalls) != 0 {
		t.Fatalf("unmanaged app must not touch the store, got %v", rec.idleTTLCalls)
	}
	if got := getApp(t, cl, "hand").Spec.IdleTTLSeconds; got != 0 {
		t.Errorf("CR spec.idleTTLSeconds = %d, want 0", got)
	}
}

func TestViewOmitsPlanForEmptyOrUnknownTier(t *testing.T) {
	if v := view(sampleApp("untiered")); v.Plan != "" {
		t.Errorf("an untiered App's view should omit Plan, got %q", v.Plan)
	}
}

func TestViewReportsDeletingWhileFinalizerHoldsApp(t *testing.T) {
	app := sampleApp("deleting-app")
	now := metav1.Now()
	app.DeletionTimestamp = &now
	if got := view(app).Phase; got != "Deleting" {
		t.Fatalf("deleting App phase = %q, want Deleting", got)
	}
}

// --- Delete (store-managed row-first vs hand-applied CR delete) ---

// gone asserts the App CR named name no longer exists.
func gone(t *testing.T, cl client.Client, name string) {
	t.Helper()
	var a appv1alpha1.App
	err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: name}, &a)
	if !apierrors.IsNotFound(err) {
		t.Fatalf("App %s still exists (err=%v)", name, err)
	}
}

func TestDeleteStoreLessRemovesCR(t *testing.T) {
	svc, cl := newService(nil, sampleApp("web"))
	if err := svc.Delete(context.Background(), "web"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	gone(t, cl, "web")
}

func TestDeleteManagedAppDeletesRowThenCR(t *testing.T) {
	rec := &recordingStore{}
	svc, cl := newService(rec, managedApp("web", "srv-1"))
	if err := svc.Delete(context.Background(), "web"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	// The row is the single writer of intent — it must be deleted (so a resync
	// can't resurrect the CR) — and the CR is removed directly for immediacy.
	if len(rec.deleteCalls) != 1 || rec.deleteCalls[0] != "srv-1" {
		t.Fatalf("want row delete [srv-1], got %v", rec.deleteCalls)
	}
	gone(t, cl, "web")
}

// egressRecordingStore is a recordingStore that also keeps usage egress
// identities, as store.PGStore does.
type egressRecordingStore struct {
	recordingStore
	identities map[string]store.EgressIdentity
}

func (s *egressRecordingStore) RecordAppEgressIdentity(_ context.Context, appID string, identity store.EgressIdentity) error {
	if s.identities == nil {
		s.identities = map[string]store.EgressIdentity{}
	}
	s.identities[appID] = identity
	return nil
}

// w6/121: a service deleted before any hourly rollup resolved its routers still
// has its last hour of egress metered, because the delete records the routers
// while its Ingress still exists.
func TestDeleteRecordsTheEgressIdentityWhileItsIngressExists(t *testing.T) {
	ctx := context.Background()
	app := managedApp("web", "srv-1")
	app.Spec.Host = "web.onbex.co"
	rec := &egressRecordingStore{}
	svc, cl := newService(rec, app)
	serveHosts(t, cl, "web", "web.onbex.co")

	if err := svc.Delete(ctx, "web"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	got, ok := rec.identities["srv-1"]
	want := []string{"default-web-web-onbex-co@kubernetes", "web-default-web-web-onbex-co@kubernetes"}
	if !ok || !got.Direct || !slices.Equal(got.Routers, want) {
		t.Fatalf("recorded egress identity = %+v (recorded %v), want routers %v with direct egress", got, ok, want)
	}
	if len(rec.deleteCalls) != 1 || rec.deleteCalls[0] != "srv-1" {
		t.Fatalf("want row delete [srv-1], got %v", rec.deleteCalls)
	}
	gone(t, cl, "web")
}

// cronRunRecordingStore is a recordingStore that also keeps a deleted cron
// job's runs, as store.PGStore does.
type cronRunRecordingStore struct {
	recordingStore
	recordErr error
	runs      map[string][]appv1alpha1.CronRun
}

func (s *cronRunRecordingStore) RecordRetiredCronRuns(_ context.Context, appID string, runs []appv1alpha1.CronRun) error {
	if len(s.deleteCalls) == 0 && !s.notFoundOnDelete {
		return errors.New("recorded before the row was deleted")
	}
	if s.runs == nil {
		s.runs = map[string][]appv1alpha1.CronRun{}
	}
	s.runs[appID] = runs
	return s.recordErr
}

// w4/870: deleting a cron job hands its usage meter the runs its status shows
// at that moment, not those it showed when the delete began. A retry that finds
// the row gone hands them over too, and a failure never fails the delete.
func TestDeleteRecordsACronJobsRuns(t *testing.T) {
	for name, rec := range map[string]*cronRunRecordingStore{
		"first delete":     {},
		"row already gone": {recordingStore: recordingStore{notFoundOnDelete: true}},
		"record fails":     {recordErr: errors.New("injected store failure")},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			app := managedApp("nightly", "crn-1")
			app.Spec.Type = appv1alpha1.TypeCronJob
			app.Status.Runs = []appv1alpha1.CronRun{{Name: "nightly-1", StartedAt: "2026-12-24T04:33:00Z", Status: appv1alpha1.CronRunRunning}}
			svc, cl := newService(rec, app)
			svc.SecretsEraser = purgeFunc(func() {
				ended := getApp(t, cl, "nightly")
				ended.Status.Runs[0].FinishedAt = "2026-12-24T04:34:00Z"
				if err := cl.Update(ctx, ended); err != nil {
					t.Fatal(err)
				}
			})
			if err := svc.Delete(ctx, "nightly"); err != nil {
				t.Fatalf("Delete: %v", err)
			}
			if got := rec.runs["crn-1"]; len(got) != 1 || got[0].FinishedAt != "2026-12-24T04:34:00Z" {
				t.Fatalf("recorded runs = %+v, want the one that ended during the delete", got)
			}
			gone(t, cl, "nightly")
		})
	}
}

// purgeFunc is a secrets eraser that runs a step of the test instead.
type purgeFunc func()

func (f purgeFunc) PurgeApp(context.Context, *appv1alpha1.App) error {
	f()
	return nil
}

type appDeletePurger struct {
	err   error
	calls int
}

func (p *appDeletePurger) PurgeApp(context.Context, *appv1alpha1.App) error {
	p.calls++
	return p.err
}

// A failed external purge must leave the durable App row in place. Besides
// making the same delete retryable, the row's (tenant_id,name) uniqueness keeps
// a replacement from inheriting the old name-keyed OpenBao paths.
func TestDeleteManagedAppKeepsRowUntilSecretPurgeSucceeds(t *testing.T) {
	rec := &recordingStore{}
	purger := &appDeletePurger{err: errors.New("injected OpenBao failure")}
	svc, cl := newService(rec, managedApp("web", "srv-1"))
	svc.SecretsEraser = purger

	if err := svc.Delete(context.Background(), "web"); err == nil {
		t.Fatal("Delete unexpectedly succeeded while secret purge failed")
	}
	if len(rec.deleteCalls) != 0 {
		t.Fatalf("row deleted before secret cleanup: %v", rec.deleteCalls)
	}
	getApp(t, cl, "web")

	purger.err = nil
	if err := svc.Delete(context.Background(), "web"); err != nil {
		t.Fatalf("retry Delete: %v", err)
	}
	if purger.calls != 2 || len(rec.deleteCalls) != 1 || rec.deleteCalls[0] != "srv-1" {
		t.Fatalf("retry did not purge then delete row: purges=%d deletes=%v", purger.calls, rec.deleteCalls)
	}
	gone(t, cl, "web")
}

type appGroupUnlinker struct {
	err      error
	unlinked []string
}

func (u *appGroupUnlinker) UnlinkApp(_ context.Context, a *appv1alpha1.App) error {
	u.unlinked = append(u.unlinked, a.Labels[core.LabelAppID])
	return u.err
}

// w5/m120: a deleted service leaves the env groups that link it, or the next
// service to take its name inherited the link. The unlink runs while the
// service still exists, so a failure fails the delete, keeping the row and
// the CR, and the retry completes it.
func TestDeleteUnlinksEnvGroupsBeforeRemovingTheService(t *testing.T) {
	rec := &recordingStore{}
	unlinker := &appGroupUnlinker{err: errors.New("injected OpenBao failure")}
	svc, cl := newService(rec, managedApp("web", "srv-1"))
	svc.EnvGroupLinks = unlinker

	if err := svc.Delete(context.Background(), "web"); err == nil {
		t.Fatal("Delete unexpectedly succeeded while the env-group unlink failed")
	}
	if len(rec.deleteCalls) != 0 {
		t.Fatalf("row deleted before the env-group unlink: %v", rec.deleteCalls)
	}
	getApp(t, cl, "web")

	unlinker.err = nil
	if err := svc.Delete(context.Background(), "web"); err != nil {
		t.Fatalf("retry Delete: %v", err)
	}
	if !slices.Equal(unlinker.unlinked, []string{"srv-1", "srv-1"}) || len(rec.deleteCalls) != 1 {
		t.Fatalf("retry did not unlink then delete: unlinked=%v deletes=%v", unlinker.unlinked, rec.deleteCalls)
	}
	gone(t, cl, "web")
}

type logStreamOverrideRemover struct {
	err   error
	calls [][]string
}

func (r *logStreamOverrideRemover) RemoveOverrides(_ context.Context, ws string, ids ...string) error {
	r.calls = append(r.calls, append([]string{ws}, ids...))
	return r.err
}

// w22/081: a deleted service's log stream override goes with it, as on
// Render, keyed by the service's public id. A failed removal does not fail the
// delete that already happened, and a delete that fails first removes nothing.
func TestDeleteRemovesTheServicesLogStreamOverride(t *testing.T) {
	fixture := func() *appv1alpha1.App {
		a := managedApp("web", "srv-1")
		a.Labels[core.LabelTenant] = "tea-logs"
		return a
	}
	for _, removeErr := range []error{nil, errors.New("injected store failure")} {
		svc, cl := newService(&recordingStore{}, fixture())
		remover := &logStreamOverrideRemover{err: removeErr}
		svc.LogStreamOverrides = remover
		if err := svc.Delete(context.Background(), "web"); err != nil {
			t.Fatalf("Delete with removal error %v: %v", removeErr, err)
		}
		if want := []string{"tea-logs", "srv-1"}; len(remover.calls) != 1 || !slices.Equal(remover.calls[0], want) {
			t.Fatalf("removed = %v, want %v", remover.calls, want)
		}
		gone(t, cl, "web")
	}

	svc, cl := newService(&recordingStore{}, fixture())
	remover := &logStreamOverrideRemover{}
	svc.LogStreamOverrides = remover
	svc.SecretsEraser = &appDeletePurger{err: errors.New("injected OpenBao failure")}
	if err := svc.Delete(context.Background(), "web"); err == nil {
		t.Fatal("Delete unexpectedly succeeded while secret purge failed")
	}
	if len(remover.calls) != 0 {
		t.Fatalf("a failed delete removed overrides: %v", remover.calls)
	}
	getApp(t, cl, "web")
}

func TestDeleteUnmanagedAppSkipsStore(t *testing.T) {
	rec := &recordingStore{}
	a := sampleApp("hand")
	a.Labels = map[string]string{core.LabelAppID: "srv-direct"}
	svc, cl := newService(rec, a)
	if err := svc.Delete(context.Background(), "hand"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if len(rec.deleteCalls) != 0 {
		t.Fatalf("hand-applied App must not touch the store, got %v", rec.deleteCalls)
	}
	gone(t, cl, "hand")
}

func TestDeleteUnknownIsNotFound(t *testing.T) {
	rec := &recordingStore{}
	svc, _ := newService(rec, managedApp("web", "srv-1"))
	err := svc.Delete(context.Background(), "nope")
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("Delete unknown => ErrNotFound, got %v", err)
	}
	if len(rec.deleteCalls) != 0 {
		t.Fatalf("an unknown id must not reach the store, got %v", rec.deleteCalls)
	}
}

// A row already deleted (a resync raced us) is the intended end state, not an
// error: Delete swallows store.ErrNotFound and still removes the orphaned CR.
func TestDeleteManagedRowAlreadyGoneStillDeletesCR(t *testing.T) {
	rec := &recordingStore{notFoundOnDelete: true}
	svc, cl := newService(rec, managedApp("web", "srv-1"))
	if err := svc.Delete(context.Background(), "web"); err != nil {
		t.Fatalf("Delete with an already-gone row => nil, got %v", err)
	}
	gone(t, cl, "web")
}

// --- REST + GraphQL fragments (Render shape), without the auth gate ---

func TestRESTFragmentRenderShape(t *testing.T) {
	svc, _ := newService(nil, sampleApp("web"))
	svc.RestartDeploy = func(context.Context, string) error { return nil }
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	// list is the {service, cursor} envelope.
	var list []serviceWithCursor
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("GET", "/v1/services", nil))
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list) != 1 {
		t.Fatalf("list: %v %+v", err, list)
	}
	if list[0].Service.Type != renderWebService || list[0].Service.Suspended != core.RenderNotSuspended {
		t.Errorf("render service shape wrong: %+v", list[0].Service)
	}
	// suspend => 202, restart => 200 (Render status codes).
	rec = httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("POST", "/v1/services/web/suspend", nil))
	if rec.Code != http.StatusAccepted {
		t.Errorf("suspend => 202, got %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("POST", "/v1/services/web/restart", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("restart => 200, got %d", rec.Code)
	}
	// unknown => 404.
	rec = httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("GET", "/v1/services/nope", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("unknown => 404, got %d", rec.Code)
	}
}

func TestRESTUsesTypedServiceIDForResponseAndLifecycle(t *testing.T) {
	app := managedApp(core.CRName("tea-a", "web"), "srv-c185th5c2rvvnhbfiltg")
	app.Labels[core.LabelServiceName] = "web"
	svc, _ := newService(nil, app)
	var restarted []string
	svc.RestartDeploy = func(_ context.Context, name string) error {
		restarted = append(restarted, name)
		return nil
	}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("GET", "/v1/services", nil))
	var list []serviceWithCursor
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list) != 1 {
		t.Fatalf("list: %v %+v", err, list)
	}
	if list[0].Service.ID != "srv-c185th5c2rvvnhbfiltg" || list[0].Service.Name != "web" {
		t.Fatalf("service identity = id %q name %q", list[0].Service.ID, list[0].Service.Name)
	}

	rec = httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("POST", "/v1/services/srv-c185th5c2rvvnhbfiltg/restart", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("restart by typed id => %d: %s", rec.Code, rec.Body.String())
	}
	// The deploy verb resolves the typed id as every verb does.
	if len(restarted) != 1 || restarted[0] != "srv-c185th5c2rvvnhbfiltg" {
		t.Fatalf("restart by typed id ran the deploy verb for %v, want [srv-c185th5c2rvvnhbfiltg]", restarted)
	}
}

func TestRESTListTypeFilter(t *testing.T) {
	// GET /v1/services?type= filters by Render serviceType (w2/m52).
	web := sampleApp("web")
	worker := sampleApp("worker")
	worker.Spec.Type = appv1alpha1.TypeBackgroundWorker
	cron := sampleApp("cron")
	cron.Spec.Type = appv1alpha1.TypeCronJob
	cron.Spec.Schedule = "0 * * * *"

	svc, _ := newService(nil, web, worker, cron)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	listNames := func(query string) []string {
		rec := httptest.NewRecorder()
		validated(t, mux).ServeHTTP(rec, httptest.NewRequest("GET", "/v1/services"+query, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d: %s", query, rec.Code, rec.Body.String())
		}
		var page []serviceWithCursor
		if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
			t.Fatalf("decode: %v", err)
		}
		names := make([]string, 0, len(page))
		for _, s := range page {
			names = append(names, s.Service.Name)
		}
		slices.Sort(names)
		return names
	}

	if got := listNames("?type=background_worker"); !slices.Equal(got, []string{"worker"}) {
		t.Errorf("type=background_worker = %v, want [worker]", got)
	}
	if got := listNames("?type=web_service"); !slices.Equal(got, []string{"web"}) {
		t.Errorf("type=web_service = %v, want [web]", got)
	}
	if got := listNames("?type=web_service,background_worker"); !slices.Equal(got, []string{"web", "worker"}) {
		t.Errorf("type=web_service,background_worker = %v, want [web, worker]", got)
	}
	if got := listNames("?type=cron_job&type=web_service"); !slices.Equal(got, []string{"cron", "web"}) {
		t.Errorf("repeated type= = %v, want [cron, web]", got)
	}
}

func TestRESTListSuspendedFilter(t *testing.T) {
	// GET /v1/services?suspended=suspended|not_suspended filters by suspension state (w2/m52).
	web := sampleApp("web")
	susp := sampleApp("susp")
	susp.Spec.Suspended = true

	svc, _ := newService(nil, web, susp)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("GET", "/v1/services?suspended=suspended", nil))
	var page []serviceWithCursor
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(page) != 1 || page[0].Service.Name != "susp" {
		t.Errorf("suspended=suspended = %v, want [susp]", page)
	}

	rec = httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("GET", "/v1/services?suspended=not_suspended", nil))
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(page) != 1 || page[0].Service.Name != "web" {
		t.Errorf("suspended=not_suspended = %v, want [web]", page)
	}

	rec = httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("GET", "/v1/services?suspended=maybe", nil))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("suspended=maybe => 400, got %d", rec.Code)
	}
}

func TestRESTListTimeFilters(t *testing.T) {
	// GET /v1/services?createdBefore/After/updatedBefore/After (w2/m52).
	svc, _ := newService(nil)
	// Both Apps lack a creationTimestamp, so their views have an empty
	// CreatedAt and PASS any time filter (legacy-group rule: empty timestamp →
	// include). A real API server always stamps one, so this defensive branch
	// is built on an unstamped client and served past the response validator:
	// a service without createdAt is not a response Render clients receive.
	svc.Client = fake.NewClientBuilder().WithScheme(svc.Client.Scheme()).WithObjects(sampleApp("early"), sampleApp("late")).Build()
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	// Malformed timestamp → 400.
	for _, param := range []string{"createdBefore", "createdAfter", "updatedBefore", "updatedAfter"} {
		rec := httptest.NewRecorder()
		validated(t, mux).ServeHTTP(rec, httptest.NewRequest("GET", "/v1/services?"+param+"=yesterday", nil))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s=yesterday => 400, got %d", param, rec.Code)
		}
	}

	// Empty CreatedAt on apps (no creation timestamp) → passes any time window
	// (same rule as matchesTimeWindow in envgroups).
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/v1/services?createdBefore=2020-01-01T00:00:00Z", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("createdBefore with empty timestamps => 200, got %d", rec.Code)
	}
	var page []serviceWithCursor
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(page) != 2 {
		t.Errorf("empty createdAt passes time filter: got %d results, want 2", len(page))
	}
}

// appUpdatedAt returns an App whose UpdatedAt resolves to the given timestamp,
// so a time-window filter has something real to place.
func appUpdatedAt(name, updatedAt string) *appv1alpha1.App {
	a := sampleApp(name)
	a.Annotations = map[string]string{resourcemeta.UpdatedAtAnnotation: updatedAt}
	return a
}

func TestRESTListTimeWindowExcludes(t *testing.T) {
	// TestRESTListTimeFilters only proves the 400s and the legacy passthrough;
	// neither shows the window narrowing anything. Stamped services must
	// actually fall in or out of it.
	svc, _ := newService(nil,
		appUpdatedAt("old", "2026-01-01T00:00:00Z"),
		appUpdatedAt("new", "2026-12-01T00:00:00Z"),
		sampleApp("unstamped"),
	)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	listNames := func(query string) []string {
		t.Helper()
		rec := httptest.NewRecorder()
		validated(t, mux).ServeHTTP(rec, httptest.NewRequest("GET", "/v1/services"+query, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /v1/services%s = %d: %s", query, rec.Code, rec.Body.String())
		}
		var page []serviceWithCursor
		if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
			t.Fatalf("decode: %v", err)
		}
		names := make([]string, 0, len(page))
		for _, s := range page {
			names = append(names, s.Service.Name)
		}
		slices.Sort(names)
		return names
	}

	cases := []struct {
		query string
		want  []string
	}{
		// "unstamped" has no updated-at annotation, so its updatedAt is its
		// creation time, here the fake server's creation epoch (2023-11-14,
		// rendertest.Stamped); it is placed by that.
		// The no-source passthrough is TestRESTListTimeFilters' unstamped client.
		{"?updatedBefore=2026-06-01T00:00:00Z", []string{"old", "unstamped"}},
		{"?updatedAfter=2026-06-01T00:00:00Z", []string{"new"}},
		{"?updatedAfter=2026-06-01T00:00:00Z&updatedBefore=2027-01-01T00:00:00Z", []string{"new"}},
		{"?updatedAfter=2027-01-01T00:00:00Z", []string{}},
	}
	for _, c := range cases {
		want := slices.Clone(c.want)
		slices.Sort(want)
		if got := listNames(c.query); !slices.Equal(got, want) {
			t.Errorf("GET /v1/services%s = %v, want %v", c.query, got, want)
		}
	}
}

// A REST plan change answers the saved plan (w6/m609: held for the next
// deploy, TestSurfaceSaveSemantics).
func TestRESTPatchServicePlan(t *testing.T) {
	svc, cl := newService(nil, sampleApp("web"))
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	body := strings.NewReader(`{"serviceDetails":{"plan":"pro_plus"}}`)
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("PATCH", "/v1/services/web", body))
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH plan => 200, got %d: %s", rec.Code, rec.Body)
	}
	var out renderService
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if out.ServiceDetails["plan"] != "pro_plus" {
		t.Errorf("serviceDetails.plan = %v, want %q", out.ServiceDetails["plan"], "pro_plus")
	}
	if a := getApp(t, cl, "web"); a.Spec.Tier != "pro-plus" {
		t.Errorf("spec.tier = %q, want the saved pro-plus", a.Spec.Tier)
	}

	// Unknown plan => 400, and it must not have changed anything.
	rec = httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("PATCH", "/v1/services/web", strings.NewReader(`{"serviceDetails":{"plan":"gold"}}`)))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("unknown plan => 400, got %d", rec.Code)
	}

	// A PATCH with no serviceDetails.plan is a no-op read, not an error.
	rec = httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("PATCH", "/v1/services/web", strings.NewReader(`{}`)))
	if rec.Code != http.StatusOK {
		t.Errorf("PATCH with no plan field => 200 (no-op), got %d", rec.Code)
	}
}

func TestRESTScaleService(t *testing.T) {
	app := sampleApp("web")
	app.Spec.Image = ""
	app.Spec.Repo = "https://github.com/bex-co/private.git"
	app.Spec.CloneSecret = "deliberately-unusable-clone-secret"
	svc, cl := newService(nil, app)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	// Render's pinned spec answers the scale "202 Service scaled successfully"
	// with no content (w4/738); revisit this test if it ever declares a body.
	if accepted := rendertest.Load(t).Operation("scale-service").Operation.Responses.Status(http.StatusAccepted); accepted == nil || len(accepted.Value.Content) != 0 {
		t.Fatal("the pinned spec no longer answers scale-service with a bodiless 202; revisit w4/738")
	}

	// scale => 202 with an empty body, and numInstances honored.
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("POST", "/v1/services/web/scale", strings.NewReader(`{"numInstances":3}`)))
	if rec.Code != http.StatusAccepted || rec.Body.Len() != 0 || rec.Header().Get("Content-Type") != "" {
		t.Fatalf("scale => %d %q (Content-Type %q), want 202 with an empty body", rec.Code, rec.Body, rec.Header().Get("Content-Type"))
	}
	if got := getApp(t, cl, "web").Spec.Replicas; got != 3 {
		t.Errorf("spec.replicas = %d, want 3", got)
	}

	// Out-of-range numInstances => 400 with its JSON error body (only success
	// lost its body), and it must not change anything.
	rec = httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("POST", "/v1/services/web/scale", strings.NewReader(`{"numInstances":0}`)))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("numInstances 0 => 400, got %d", rec.Code)
	}
	var refusal struct{ ID, Message string }
	if err := json.Unmarshal(rec.Body.Bytes(), &refusal); err != nil || refusal.ID == "" || !strings.Contains(refusal.Message, "numInstances") {
		t.Errorf("a refused scale answered %q (%v), want Render's {id, message} naming numInstances", rec.Body, err)
	}
	if got := getApp(t, cl, "web").Spec.Replicas; got != 3 {
		t.Errorf("a rejected scale must leave spec.replicas at 3, got %d", got)
	}

	// An unknown service keeps its 404 error body.
	rec = httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("POST", "/v1/services/nope/scale", strings.NewReader(`{"numInstances":2}`)))
	if rec.Code != http.StatusNotFound || !json.Valid(rec.Body.Bytes()) {
		t.Errorf("scale of an unknown service => %d %q, want 404 with its JSON error body", rec.Code, rec.Body)
	}
}

// w4/756: Render's pinned spec answers suspend (202), resume (202) and restart
// (200) with no response content, so REST success carries an empty body and no
// Content-Type while errors keep their JSON {id, message} bodies and GraphQL
// and MCP keep returning the service.
func TestRESTLifecycleVerbsAnswerBodiless(t *testing.T) {
	spec := rendertest.Load(t)
	for _, tc := range []struct {
		op     string
		status int
	}{
		{"suspend-service", http.StatusAccepted},
		{"resume-service", http.StatusAccepted},
		{"restart-service", http.StatusOK},
	} {
		resp := spec.Operation(tc.op).Operation.Responses.Status(tc.status)
		if resp == nil || len(resp.Value.Content) != 0 {
			t.Fatalf("the pinned spec no longer answers %s with a bodiless %d; revisit w4/756", tc.op, tc.status)
		}
	}

	cron := sampleApp("cron")
	cron.Spec.Type = appv1alpha1.TypeCronJob
	cron.Spec.Schedule = "0 * * * *"
	svc, cl := newService(nil, sampleApp("web"), cron)
	// The deploy verb Restart runs (deploys.Restart) resolves the service and
	// refuses a cron job as this stand-in does.
	var restarted []string
	svc.RestartDeploy = func(ctx context.Context, name string) error {
		a, err := svc.AuthorizeApp(ctx, core.RelCanOperate, name)
		if err != nil {
			return err
		}
		if a.Spec.Type == appv1alpha1.TypeCronJob {
			return fmt.Errorf("%w: restart is not supported for cron jobs; trigger a run instead", core.ErrBadRequest)
		}
		restarted = append(restarted, name)
		return nil
	}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	for _, tc := range []struct {
		verb   string
		status int
		check  func(t *testing.T)
	}{
		{
			verb:   "suspend",
			status: http.StatusAccepted,
			check: func(t *testing.T) {
				t.Helper()
				if !getApp(t, cl, "web").Spec.Suspended {
					t.Errorf("suspend did not set spec.suspended")
				}
			},
		},
		{
			verb:   "resume",
			status: http.StatusAccepted,
			check: func(t *testing.T) {
				t.Helper()
				if getApp(t, cl, "web").Spec.Suspended {
					t.Errorf("resume did not clear spec.suspended")
				}
			},
		},
		{
			verb:   "restart",
			status: http.StatusOK,
			check: func(t *testing.T) {
				t.Helper()
				if len(restarted) != 1 || restarted[0] != "web" {
					t.Errorf("restart ran the deploy verb for %v, want [web]", restarted)
				}
			},
		},
	} {
		rec := httptest.NewRecorder()
		validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/services/web/"+tc.verb, nil))
		if rec.Code != tc.status || rec.Body.Len() != 0 || rec.Header().Get("Content-Type") != "" {
			t.Fatalf("%s => %d %q (Content-Type %q), want %d with an empty body", tc.verb, rec.Code, rec.Body, rec.Header().Get("Content-Type"), tc.status)
		}
		tc.check(t)

		// Unknown service keeps its 404 JSON {id, message} error body.
		missing := httptest.NewRecorder()
		validated(t, mux).ServeHTTP(missing, httptest.NewRequest(http.MethodPost, "/v1/services/nope/"+tc.verb, nil))
		var notFound struct{ ID, Message string }
		if missing.Code != http.StatusNotFound || json.Unmarshal(missing.Body.Bytes(), &notFound) != nil || notFound.ID == "" || notFound.Message == "" {
			t.Errorf("%s of an unknown service => %d %q, want 404 with Render's {id, message} body", tc.verb, missing.Code, missing.Body)
		}
	}

	// Refused restart on a cron job keeps its 400 JSON {id, message} error body.
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/services/cron/restart", nil))
	var refusal struct{ ID, Message string }
	if rec.Code != http.StatusBadRequest || json.Unmarshal(rec.Body.Bytes(), &refusal) != nil || refusal.ID == "" || !strings.Contains(refusal.Message, "cron") {
		t.Errorf("cron restart => %d %q, want 400 with Render's {id, message} naming cron jobs", rec.Code, rec.Body)
	}

	// GET /v1/services/{id} still returns the service JSON body.
	getRec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(getRec, httptest.NewRequest(http.MethodGet, "/v1/services/web", nil))
	var got renderService
	if getRec.Code != http.StatusOK || json.Unmarshal(getRec.Body.Bytes(), &got) != nil || got.Name != "web" {
		t.Errorf("GET /v1/services/web => %d %q, want 200 with service JSON", getRec.Code, getRec.Body)
	}

	// MCP lifecycle tools are unchanged and still return the service object.
	for _, tool := range []string{"suspend_service", "resume_service", "restart_service"} {
		res := callMCPTool(t, svc, tool, map[string]any{"serviceId": "web"})
		if res.IsError || !strings.Contains(mcpResultText(res), `"name":"web"`) {
			t.Errorf("MCP %s = %s (isError=%v), want service JSON", tool, mcpResultText(res), res.IsError)
		}
	}
}

func TestRESTDeleteService(t *testing.T) {
	svc, cl := newService(nil, sampleApp("web"))
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	// delete => 204 empty body (Render's delete semantics), CR gone.
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("DELETE", "/v1/services/web", nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete => 204, got %d: %s", rec.Code, rec.Body)
	}
	if rec.Body.Len() != 0 {
		t.Errorf("delete body must be empty, got %q", rec.Body)
	}
	gone(t, cl, "web")

	// A second delete of the now-unknown id => 404.
	rec = httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("DELETE", "/v1/services/web", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("delete unknown => 404, got %d", rec.Code)
	}

	// The canonical /v1/services route serves delete.
	svc2, cl2 := newService(nil, sampleApp("api"))
	mux2 := http.NewServeMux()
	svc2.RegisterREST(mux2)
	rec = httptest.NewRecorder()
	validated(t, mux2).ServeHTTP(rec, httptest.NewRequest("DELETE", "/v1/services/api", nil))
	if rec.Code != http.StatusNoContent {
		t.Errorf("delete via /v1/services => 204, got %d", rec.Code)
	}
	gone(t, cl2, "api")
}

func TestGraphQLDeleteService(t *testing.T) {
	svc, cl := newService(nil, sampleApp("web"))
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `mutation { deleteService(id: "web") }`})
	if len(res.Errors) > 0 {
		t.Fatalf("gql: %v", res.Errors)
	}
	if ok, _ := res.Data.(map[string]any)["deleteService"].(bool); !ok {
		t.Errorf("deleteService => true, got %v", res.Data)
	}
	gone(t, cl, "web")
}

func TestGraphQLScaleService(t *testing.T) {
	app := sampleApp("web")
	app.Spec.Image = ""
	app.Spec.Repo = "https://github.com/bex-co/private.git"
	app.Spec.CloneSecret = "deliberately-unusable-clone-secret"
	svc, cl := newService(nil, app)
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}

	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `mutation { scaleService(id: "web", numInstances: 3) { replicas } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("gql: %v", res.Errors)
	}
	got := res.Data.(map[string]any)["scaleService"].(map[string]any)["replicas"]
	if got != 3 {
		t.Errorf("replicas = %v, want 3", got)
	}
	if r := getApp(t, cl, "web").Spec.Replicas; r != 3 {
		t.Errorf("spec.replicas = %d, want 3", r)
	}

	// Out-of-range surfaces as a GraphQL error, not a silent no-op.
	res = graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `mutation { scaleService(id: "web", numInstances: 0) { replicas } }`})
	if len(res.Errors) == 0 {
		t.Error("out-of-range numInstances should produce a GraphQL error")
	}
}

func TestGraphQLUpdateServicePlan(t *testing.T) {
	svc, _ := newService(nil, sampleApp("web"))
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}

	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `mutation { updateServicePlan(id: "web", plan: "standard") { plan } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("gql: %v", res.Errors)
	}
	got := res.Data.(map[string]any)["updateServicePlan"].(map[string]any)["plan"]
	if got != "standard" {
		t.Errorf("plan = %v, want %q", got, "standard")
	}

	// Unknown plan surfaces as a GraphQL error, not a silent no-op.
	res = graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `mutation { updateServicePlan(id: "web", plan: "gold") { plan } }`})
	if len(res.Errors) == 0 {
		t.Error("unknown plan should produce a GraphQL error")
	}
}

// --- InstanceTypes (the plan picker's data source) ---

func TestInstanceTypesListsTheSharedCatalogInLadderOrder(t *testing.T) {
	svc, _ := newService(nil, sampleApp("web"))

	types, err := svc.InstanceTypes(context.Background())
	if err != nil {
		t.Fatalf("InstanceTypes: %v", err)
	}
	if len(types) != len(tiers.Compute.IDs()) {
		t.Fatalf("want %d tiers, got %d", len(tiers.Compute.IDs()), len(types))
	}
	// Spot-check the entry whose display name and Render id both diverge from
	// its internal spec.tier spelling — the case tierDisplayName exists for.
	var proPlus *InstanceType
	for i := range types {
		if types[i].ID == "pro_plus" {
			proPlus = &types[i]
		}
	}
	if proPlus == nil {
		t.Fatal("pro_plus not found in InstanceTypes()")
	}
	if proPlus.Name != "Pro Plus" || proPlus.CPU != "4" || proPlus.Memory != "8Gi" || proPlus.MonthlyUSD != "122.50" {
		t.Errorf("pro_plus = %+v, want Name=Pro Plus CPU=4 Memory=8Gi MonthlyUSD=122.50", *proPlus)
	}
}

func TestTierDisplayName(t *testing.T) {
	cases := map[string]string{
		"free": "Free", "starter": "Starter", "standard": "Standard",
		"pro": "Pro", "pro-plus": "Pro Plus", "pro-max": "Pro Max", "pro-ultra": "Pro Ultra",
	}
	for id, want := range cases {
		if got := tierDisplayName(id); got != want {
			t.Errorf("tierDisplayName(%q) = %q, want %q", id, got, want)
		}
	}
}

func TestGraphQLInstanceTypes(t *testing.T) {
	svc, _ := newService(nil, sampleApp("web"))
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
	})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}

	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `{ instanceTypes { id planId name cpu memory monthlyUsd usdPerMinute } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("gql: %v", res.Errors)
	}
	list := res.Data.(map[string]any)["instanceTypes"].([]any)
	if len(list) != len(tiers.Compute.IDs()) {
		t.Fatalf("want %d instance types, got %d", len(tiers.Compute.IDs()), len(list))
	}
	first := list[0].(map[string]any)
	if first["id"] != "free" || first["planId"] != "free" || first["name"] != "Free" || first["monthlyUsd"] != "0.00" || first["usdPerMinute"] != "0" {
		t.Errorf("first entry = %+v, want id=free planId=free name=Free monthlyUsd=0.00 usdPerMinute=0 (ladder order)", first)
	}
	// w6/m483: each paid rung carries the Render plan ID the alias table
	// resolves back to it, so the dashboard shows Render's mapping.
	for _, entry := range list[1:] {
		e := entry.(map[string]any)
		tier, ok := tiers.Compute.ByRenderPlan(e["planId"].(string))
		if !ok || tier.RenderPlan != e["id"] || e["planId"] == e["id"] {
			t.Errorf("entry %+v: planId must be the Render plan ID that resolves to %v", e, e["id"])
		}
	}
	if starter := list[1].(map[string]any); starter["id"] != "starter" || starter["planId"] != "0.5c-512mb" || starter["usdPerMinute"] != "0.00011" {
		t.Errorf("second entry = %+v, want starter with planId 0.5c-512mb usdPerMinute 0.00011", starter)
	}
	if standard := list[2].(map[string]any); standard["id"] != "standard" || standard["usdPerMinute"] != "0.00041" {
		t.Errorf("third entry = %+v, want standard with usdPerMinute 0.00041", standard)
	}
}

// TestGraphQLCreateServiceEnvVars: createService(envVars:) lands on spec.Env
// identically to what REST produces from the same {key,value} pairs (w5/m20).
// Note: create-time envVars land on spec.Env, NOT on the OpenBao-backed secret
// store that the Environment tab reads — this is intentional and consistent
// across REST/GraphQL/MCP. Users who need env vars to appear in the Environment
// tab should add them there post-create (ADR006 §env-vars).
func TestGraphQLCreateServiceEnvVars(t *testing.T) {
	svc, cl := newService(nil)
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}

	res := graphql.Do(graphql.Params{
		Schema:  schema,
		Context: context.Background(),
		RequestString: `mutation {
			createService(
				name: "svc-with-env"
				image: "ghcr.io/org/app:latest"
				envVars: [
					{key: "APP_PORT", value: "8080"}
					{key: "LOG_LEVEL", value: "debug"}
					{key: "SESSION_SECRET", generateValue: true}
				]
			) { id }
		}`,
	})
	if len(res.Errors) > 0 {
		t.Fatalf("gql createService: %v", res.Errors)
	}

	a := getApp(t, cl, "svc-with-env")
	// Two ordinary literals; PORT would also be accepted (w5/m149).
	want := []appv1alpha1.EnvVar{{Name: "APP_PORT", Value: "8080"}, {Name: "LOG_LEVEL", Value: "debug"}}
	if len(a.Spec.Env) != len(want)+1 {
		t.Fatalf("spec.Env len = %d, want %d", len(a.Spec.Env), len(want)+1)
	}
	for i, w := range want {
		if a.Spec.Env[i] != w {
			t.Errorf("spec.Env[%d] = %+v, want %+v", i, a.Spec.Env[i], w)
		}
	}
	generated := a.Spec.Env[len(want)]
	if generated.Name != "SESSION_SECRET" || len(generated.Value) != 44 {
		t.Fatalf("generated env = %+v, want SESSION_SECRET with a 44-char value", generated)
	}
}

// Persistent service disks (ADR082). recordingStore keeps them in a map so a
// verb test can assert the row write the API made, and so the one-disk-per-
// service and grow-only rules hold here exactly as they do in Postgres.
func (r *recordingStore) CreateDisk(_ context.Context, tenantID, appID, name, mountPath string, sizeGB int32) (store.Disk, error) {
	if r.err != nil {
		return store.Disk{}, r.err
	}
	if r.disks == nil {
		r.disks = map[string]store.Disk{}
	}
	for _, d := range r.disks {
		if d.AppID == appID && d.DeletedAt == nil {
			return store.Disk{}, store.ErrConflict
		}
	}
	now := time.Now().UTC()
	d := store.Disk{
		ID: ids.New(ids.Disk), TenantID: tenantID, AppID: appID, Name: name,
		MountPath: mountPath, SizeGB: sizeGB, CreatedAt: now, UpdatedAt: now,
	}
	r.disks[d.ID] = d
	return d, nil
}

func (r *recordingStore) GetDisk(_ context.Context, id string) (store.Disk, error) {
	if d, ok := r.disks[id]; ok && d.DeletedAt == nil {
		return d, nil
	}
	return store.Disk{}, store.ErrNotFound
}

func (r *recordingStore) ListDisks(_ context.Context, tenantID, appID string) ([]store.Disk, error) {
	out := []store.Disk{}
	for _, d := range r.disks {
		if d.DeletedAt != nil || d.TenantID != tenantID {
			continue
		}
		if appID != "" && d.AppID != appID {
			continue
		}
		out = append(out, d)
	}
	return out, nil
}

func (r *recordingStore) UpdateDisk(_ context.Context, id string, name, mountPath *string, sizeGB *int32) (store.Disk, error) {
	r.diskUpdateCalls++
	d, ok := r.disks[id]
	if !ok || d.DeletedAt != nil {
		return store.Disk{}, store.ErrNotFound
	}
	if sizeGB != nil && *sizeGB < d.SizeGB {
		return store.Disk{}, store.ErrInvalid
	}
	if name != nil {
		d.Name = *name
	}
	if mountPath != nil {
		d.MountPath = *mountPath
	}
	if sizeGB != nil {
		d.SizeGB = *sizeGB
	}
	d.UpdatedAt = time.Now().UTC()
	r.disks[id] = d
	return d, nil
}

func (r *recordingStore) DeleteDisk(_ context.Context, id string) error {
	d, ok := r.disks[id]
	if !ok || d.DeletedAt != nil {
		return store.ErrNotFound
	}
	now := time.Now().UTC()
	d.DeletedAt = &now
	r.disks[id] = d
	return nil
}

// A rollback runs the saved instance count (w41/005), so a scale while one
// serves is the same scale as at any other time: to the saved count it writes
// nothing, and to another count it changes only the count, keeping the
// rollback's selection and the saved start command and opening no deploy.
func TestScaleWhileARollbackServesChangesOnlyTheCount(t *testing.T) {
	a := sampleApp("web")
	a.Generation = 3
	a.Annotations = map[string]string{appv1alpha1.AnnotationReleaseGeneration: "3"}
	a.Spec.StartCommand = "saved-B"
	a.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: 3, SourceGeneration: 1, Image: "web:A"}
	svc, cl := newService(nil, a)
	before := getApp(t, cl, "web")
	if _, err := svc.Scale(context.Background(), "web", before.Spec.Replicas); err != nil {
		t.Fatal(err)
	}
	if got := getApp(t, cl, "web"); got.ResourceVersion != before.ResourceVersion {
		t.Fatal("a scale to the saved count wrote the App")
	}
	if _, err := svc.Scale(context.Background(), "web", 1); err != nil {
		t.Fatal(err)
	}
	got := getApp(t, cl, "web")
	if got.Spec.Replicas != 1 {
		t.Fatalf("replicas = %d, want 1", got.Spec.Replicas)
	}
	if got.Spec.ReleaseConfig == nil || got.Spec.ReleaseConfig.SourceGeneration != 1 || got.Annotations[appv1alpha1.AnnotationReleaseGeneration] != "3" || got.Spec.RestartedAt != "" || got.Spec.StartCommand != "saved-B" {
		t.Fatal("scaling replaced the rollback's runtime selection or deployed saved config")
	}
}

func (r *recordingStore) CompleteAppCreation(context.Context, string) error { return r.err }

// commitsAt resolves every ref to the one commit it names, or to nothing when
// it names none.
type commitsAt string

func (c commitsAt) ResolveCommit(context.Context, string, string, string) (store.CommitInfo, bool, error) {
	return store.CommitInfo{Hash: string(c)}, c != "", nil
}

// TestCreatePinsTheFirstBuildToTheCommitItsDeployRecords (w5/138): create
// resolved the branch tip for its first deploy row but never pinned it, so the
// build cloned whatever the branch held when it started, and a push in between
// left the row naming a commit that was never built. Every later trigger pins
// its commit; a tip create cannot resolve still builds the branch.
func TestCreatePinsTheFirstBuildToTheCommitItsDeployRecords(t *testing.T) {
	const sha = "0123456789abcdef0123456789abcdef01234567"
	for name, resolved := range map[string]commitsAt{"resolved": sha, "unresolved": ""} {
		t.Run(name, func(t *testing.T) {
			rec := &recordingStore{}
			svc, cl := newTenantStoreService(fakeWorkspace{"id-a": "tea-a"}, rec)
			svc.Commits = resolved
			ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", Method: "session"})
			if _, err := svc.create(ctx, CreateRequest{Name: "web", Repo: "https://github.com/acme/web", Runtime: "docker"}); err != nil {
				t.Fatalf("create: %v", err)
			}
			if got := rec.appCreates[0].FirstDeployCommit.Hash; got != string(resolved) {
				t.Fatalf("first deploy row commit = %q, want %q", got, resolved)
			}
			if got := getTenantApp(t, cl, "tea-a", "web").Spec.BuildCommit; got != string(resolved) {
				t.Errorf("spec.buildCommit = %q, want %q: the first build checks out the commit its deploy row records", got, resolved)
			}
		})
	}
}

// loggingStore is a recordingStore that also takes the suspension log, as
// *store.PGStore does (store.SuspensionLogger).
type loggingStore struct {
	*recordingStore
	changes []suspensionChange
}

type suspensionChange struct {
	appID     string
	suspended bool
}

func (m *loggingStore) RecordServiceSuspensionChange(_ context.Context, appID string, suspended bool, _ time.Time) error {
	m.changes = append(m.changes, suspensionChange{appID, suspended})
	return nil
}

// TestSuspendAndResumeLogEachActionAndKickTheProjector (w21/065, from w5/m369
// and w4/604): every Suspend and every Resume is logged for the event
// projector, so two actions closer together than a reconcile pass still report
// two events each, and both verbs kick the projector instead of waiting for its
// resync.
func TestSuspendAndResumeLogEachActionAndKickTheProjector(t *testing.T) {
	st := &loggingStore{recordingStore: &recordingStore{}}
	svc, _ := newService(st, managedApp("web", "srv-1"))
	kicks := 0
	svc.Kick = func() { kicks++ }

	if _, err := svc.Suspend(context.Background(), "web"); err != nil {
		t.Fatalf("Suspend: %v", err)
	}
	if want := []suspensionChange{{"srv-1", true}}; !slices.Equal(st.changes, want) || kicks != 1 {
		t.Fatalf("after Suspend: log %v, kicks %d; want %v and 1", st.changes, kicks, want)
	}
	if _, err := svc.Resume(context.Background(), "web"); err != nil {
		t.Fatalf("Resume: %v", err)
	}
	if want := []suspensionChange{{"srv-1", true}, {"srv-1", false}}; !slices.Equal(st.changes, want) || kicks != 2 {
		t.Fatalf("after Resume: log %v, kicks %d; want %v and 2", st.changes, kicks, want)
	}
}

// view is viewAt at the wall clock; Service passes its own (s.Now).
func view(a *appv1alpha1.App) AppView {
	return viewAt(a, time.Now())
}
