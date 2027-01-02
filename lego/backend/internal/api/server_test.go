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
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/managedfields"
	"k8s.io/client-go/applyconfigurations"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/backend/internal/accounts"
	"github.com/bex-co/bex/lego/backend/internal/agentsessions"
	"github.com/bex-co/bex/lego/backend/internal/apikeys"
	"github.com/bex-co/bex/lego/backend/internal/appearance"
	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/audit"
	"github.com/bex-co/bex/lego/backend/internal/avatars"
	"github.com/bex-co/bex/lego/backend/internal/billing"
	"github.com/bex-co/bex/lego/backend/internal/cliauth"
	"github.com/bex-co/bex/lego/backend/internal/clitelemetry"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/deploys"
	"github.com/bex-co/bex/lego/backend/internal/documents"
	"github.com/bex-co/bex/lego/backend/internal/envgroups"
	"github.com/bex-co/bex/lego/backend/internal/environments"
	"github.com/bex-co/bex/lego/backend/internal/events"
	"github.com/bex-co/bex/lego/backend/internal/github"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/jobs"
	"github.com/bex-co/bex/lego/backend/internal/keyvalue"
	"github.com/bex-co/bex/lego/backend/internal/logs"
	"github.com/bex-co/bex/lego/backend/internal/logstreams"
	"github.com/bex-co/bex/lego/backend/internal/members"
	"github.com/bex-co/bex/lego/backend/internal/metrics"
	"github.com/bex-co/bex/lego/backend/internal/metricsstream"
	"github.com/bex-co/bex/lego/backend/internal/notifications"
	"github.com/bex-co/bex/lego/backend/internal/postgres"
	"github.com/bex-co/bex/lego/backend/internal/projects"
	"github.com/bex-co/bex/lego/backend/internal/registrycreds"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
	"github.com/bex-co/bex/lego/backend/internal/secrets"
	"github.com/bex-co/bex/lego/backend/internal/sshkeys"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/usage"
	"github.com/bex-co/bex/lego/backend/internal/webhooks"
	"github.com/bex-co/bex/lego/backend/internal/workspaces"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const testToken = "secret-token"

// testScheme is one scheme that tests share, because registering client-go's
// types takes longer than most fake clients' work.
var testScheme = sync.OnceValue(newTestScheme)

// newTestScheme is for the fake clients of cases that run side by side: a fake
// client registers each unstructured kind it meets, such as kpack's Image, in
// its scheme, under a lock of its own.
func newTestScheme() *runtime.Scheme {
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	return scheme
}

// testTypeConverters are the type converters a fake client builds for itself
// when it is given none, built once.
var testTypeConverters = sync.OnceValue(func() []managedfields.TypeConverter {
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	return []managedfields.TypeConverter{applyconfigurations.NewTypeConverter(scheme), managedfields.NewDeducedTypeConverter()}
})

// fakeClient stamps creationTimestamp and managedFields like a real API server
// (rendertest.Stamped) and returns managedFields as one does, so served
// responses carry the createdAt and updatedAt Render requires and the response
// validator in buildHandler sees production shapes.
func fakeClient(objs ...client.Object) client.Client {
	return fakeClientOn(testScheme(), objs...)
}

func fakeClientOn(scheme *runtime.Scheme, objs ...client.Object) client.Client {
	return fake.NewClientBuilder().WithScheme(scheme).WithTypeConverters(testTypeConverters()...).
		WithObjects(rendertest.Stamped(objs...)...).
		WithInterceptorFuncs(rendertest.StampOnCreate).WithReturnManagedFields().Build()
}

func sampleApp(name string) *appv1alpha1.App {
	return &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
		Spec:       appv1alpha1.AppSpec{Image: name + ":v1", Replicas: 2},
		Status:     appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseRunning, URL: "https://" + name + ".onbex.co"},
	}
}

func podFor(app, name string) *corev1.Pod {
	return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{
		Name: name, Namespace: "default", Labels: map[string]string{core.PodLabelApp: app},
	}}
}

func staticLogs(lines map[string][]string) logs.PodLogSource {
	return func(_ context.Context, _, pod, _ string, _ int64) (io.ReadCloser, error) {
		return io.NopCloser(strings.NewReader(strings.Join(lines[pod], "\n"))), nil
	}
}

// deployHookStore is the smallest control-plane store needed to prove the
// composed public Deploy Hook route reaches the shared deploy trigger. The
// other methods satisfy deploys.DeployStore but are not part of this test.
type deployHookStore struct{}

func (deployHookStore) CreateDeploy(_ context.Context, appID, trigger, image string, generation int64, _ store.CommitInfo, _ string, _ ...bool) (store.Deploy, error) {
	return store.Deploy{
		ID:         "dep-public-hook",
		AppID:      appID,
		Trigger:    trigger,
		Image:      image,
		Generation: generation,
		Status:     store.DeployCreated,
	}, nil
}

func (deployHookStore) LatestDeployCommit(context.Context, string) (store.CommitInfo, error) {
	return store.CommitInfo{}, nil
}

func (deployHookStore) CreateRestartDeploy(context.Context, string, string, int64, store.CommitInfo, string) (store.Deploy, error) {
	return store.Deploy{}, errors.New("unexpected CreateRestartDeploy")
}

func (deployHookStore) CreateRollbackDeploy(context.Context, string, string, string, string, int64, store.CommitInfo, string) (store.Deploy, error) {
	return store.Deploy{}, errors.New("unexpected CreateRollbackDeploy")
}

func (deployHookStore) ListDeploys(context.Context, string, store.DeployFilter) ([]store.Deploy, error) {
	return nil, errors.New("unexpected ListDeploys")
}

func (deployHookStore) GetDeploy(context.Context, string, string) (store.Deploy, error) {
	return store.Deploy{}, errors.New("unexpected GetDeploy")
}

func (deployHookStore) DeployIDByGeneration(context.Context, string, int64) (string, error) {
	return "", errors.New("unexpected DeployIDByGeneration")
}

func (deployHookStore) CancelDeploy(context.Context, string, store.DeployCanceler) (bool, error) {
	return false, errors.New("unexpected CancelDeploy")
}

func (deployHookStore) SetAppImage(context.Context, string, string) error {
	return errors.New("unexpected SetAppImage")
}

func (deployHookStore) SetAppSuspended(context.Context, string, bool) error {
	return errors.New("unexpected SetAppSuspended")
}

func (deployHookStore) InsertServiceEventFact(context.Context, store.ServiceEventFact) (bool, error) {
	return false, errors.New("unexpected InsertServiceEventFact")
}

// sharedGraphQLTypes are the types of a server with every feature. A feature
// declares its types once per process, and the first schema that reaches one
// fills it in. Once this server is composed, its signed-out schema included,
// composing another only reads them, so parallel tests can do it side by side.
var sharedGraphQLTypes = sync.OnceValues(func() (graphql.TypeMap, error) {
	// As matrixServer: only the sandbox feature waits for a dependency.
	srv := NewServer(&core.Base{Client: fakeClient(), Namespace: "default"}, Deps{SandboxClient: &sandbox.Client{}})
	srv.HydraAdminURL = "http://hydra.invalid"
	_, err := srv.composedMuxes()
	return srv.schema.TypeMap(), err
})

// serverWith builds a fully wired, auth-gated handler over the given base + deps.
func serverWith(t *testing.T, base *core.Base, d Deps) (http.Handler, *Server) {
	t.Helper()
	srv := NewServer(base, d)
	srv.HydraAdminURL = fakeHydraURL(t)
	return buildHandler(t, srv), srv
}

// serverWithKratos is serverWith plus an explicit Kratos URL, for tests that
// also need the session (cookie) auth path alongside the usual bearer one.
// hydraURL is a parameter (not built here) so callers can share one fakeHydra
// across subtests instead of spinning up a new httptest.Server each time.
func serverWithKratos(t *testing.T, base *core.Base, d Deps, hydraURL, kratosURL string) http.Handler {
	t.Helper()
	srv := NewServer(base, d)
	srv.HydraAdminURL = hydraURL
	srv.KratosURL = kratosURL
	return buildHandler(t, srv)
}

// buildHandler is srv.Handler() with every Render-shaped /v1 response
// validated against the pinned schema (validatingRenderResponses): a test that
// drives a route into a wrong-typed field, a missing required key or an
// undocumented status fails, whatever the test itself asserts.
// Parallel tests may call it (sharedGraphQLTypes).
func buildHandler(t *testing.T, srv *Server) http.Handler {
	t.Helper()
	shared, err := sharedGraphQLTypes()
	if err != nil {
		t.Fatalf("a server with every feature: %v", err)
	}
	muxes, err := srv.composedMuxes()
	if err != nil {
		t.Fatalf("Handler: %v", err)
	}
	for name := range srv.schema.TypeMap() {
		if shared[name] == nil {
			t.Fatalf("GraphQL type %s is not in sharedGraphQLTypes: parallel tests that compose this server would race to fill it in", name)
		}
	}
	return validatingRenderResponses(t, muxes.rest, srv.wrapMuxes(muxes), unconfiguredSources(srv)...)
}

// currentHour is the start of the hour this test runs in. A test that sends a
// startTime to the logs reads dates it from here: they judge it by the real
// clock, not Base.Clock, and refuse one more than 30 days back, so a fixed
// date passes only until then.
func currentHour() time.Time { return time.Now().UTC().Truncate(time.Hour) }

// settledHour is the start of an hour at least four hours back, for a test
// whose stub Loki answers /logs/values. Its lines fall before the three hours
// Loki's ingesters answer for (lokiIngesterWindow), so the discovery reads
// them the same way at every hour of the day. Inside those hours a finished
// day's read also checks the values only the ingesters list
// (logs.lokiDayValues), which logs' TestADaysReadListsItsOwnStreamsAtEveryHour
// pins with an injected clock.
func settledHour() time.Time { return time.Now().UTC().Add(-4 * time.Hour).Truncate(time.Hour) }

func do(t *testing.T, h http.Handler, method, path, token, body string) *httptest.ResponseRecorder {
	t.Helper()
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, path, nil)
	} else {
		r = httptest.NewRequest(method, path, strings.NewReader(body))
	}
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func gql(t *testing.T, h http.Handler, query string) map[string]any {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"query": query})
	w := do(t, h, "POST", "/graphql", testToken, string(body))
	if w.Code != 200 {
		t.Fatalf("graphql http %d: %s", w.Code, w.Body.String())
	}
	var out struct {
		Data   map[string]any `json:"data"`
		Errors []any          `json:"errors"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(out.Errors) > 0 {
		t.Fatalf("graphql errors: %v", out.Errors)
	}
	return out.Data
}

// --- Auth gate ---

func TestAuth(t *testing.T) {
	h, _ := serverWith(t, &core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default"}, Deps{})
	if got := do(t, h, "GET", "/healthz", "", "").Code; got != 200 {
		t.Errorf("healthz should be open, got %d", got)
	}
	if got := do(t, h, "GET", "/v1/services", "", "").Code; got != 401 {
		t.Errorf("no token => 401, got %d", got)
	}
	if got := do(t, h, "GET", "/v1/services", "wrong", "").Code; got != 401 {
		t.Errorf("wrong token => 401, got %d", got)
	}
	if got := do(t, h, "GET", "/v1/services", testToken, "").Code; got != 200 {
		t.Errorf("valid token => 200, got %d", got)
	}
}

func TestRenderCLIProtocolRoutesAreTheOnlyPublicV1AuthRoutes(t *testing.T) {
	public := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/oauth2/device/auth" || r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"device_code": "device", "user_code": "ABCDEF",
			"verification_uri":          "https://dashboard.bex.co/auth/device",
			"verification_uri_complete": "https://dashboard.bex.co/auth/device?user_code=ABCDEF",
			"expires_in":                600, "interval": 5,
		})
	}))
	defer public.Close()

	srv := NewServer(&core.Base{Client: fakeClient(), Namespace: "default"}, Deps{})
	srv.HydraAdminURL = fakeHydraURL(t)
	srv.OAuthIssuer = public.URL
	h := buildHandler(t, srv)
	body := `{"client_id":"` + cliauth.RenderCLIClientID + `"}`
	if got := do(t, h, http.MethodPost, "/v1/device-grant", "", body); got.Code != http.StatusOK {
		t.Fatalf("device grant = %d %s", got.Code, got.Body.String())
	}
	for _, path := range []string{"/v1/services", "/v1/oauth/revoke"} {
		if got := do(t, h, http.MethodPost, path, "", ""); got.Code != http.StatusUnauthorized {
			t.Fatalf("%s without auth = %d, want 401", path, got.Code)
		}
	}
}

func TestRenderCLIProtocolRoutesEnforceBodyLimit(t *testing.T) {
	upstreamCalls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		upstreamCalls++
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer upstream.Close()

	srv := NewServer(&core.Base{Client: fakeClient(), Namespace: "default"}, Deps{})
	srv.HydraAdminURL = fakeHydraURL(t)
	srv.OAuthIssuer = upstream.URL
	srv.MaxBodyBytes = 64
	h := buildHandler(t, srv)

	for _, path := range []string{"/v1/device-grant", "/v1/device-token", "/v1/token/refresh/"} {
		t.Run(path, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(strings.Repeat("x", 65)))
			r.ContentLength = -1 // Exercise the chunked/unknown-length path too.
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != http.StatusRequestEntityTooLarge {
				t.Fatalf("oversized request = %d %s, want 413", w.Code, w.Body.String())
			}
		})
	}
	if upstreamCalls != 0 {
		t.Fatalf("oversized requests reached Hydra %d times, want 0", upstreamCalls)
	}
}

func TestRenderCLIDeviceRateLimitPrecedesBodyLimit(t *testing.T) {
	srv := NewServer(&core.Base{Client: fakeClient(), Namespace: "default"}, Deps{})
	srv.HydraAdminURL = fakeHydraURL(t)
	srv.MaxBodyBytes = 1
	srv.DeviceRateLimiter = cliauth.NewDeviceRateLimiter(60, 1)
	h := buildHandler(t, srv)

	request := func() *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/v1/device-grant", strings.NewReader("xx"))
		r.RemoteAddr = "203.0.113.10:54321"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if got := request(); got.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("first admitted oversized request = %d, want 413", got.Code)
	}
	if got := request(); got.Code != http.StatusTooManyRequests {
		t.Fatalf("second oversized request = %d, want 429 before body read", got.Code)
	}
}

func TestLogoutImmediatelyInvalidatesCachedAccessToken(t *testing.T) {
	for _, clientID := range []string{cliauth.RenderCLIClientID, cliauth.DesktopClientID} {
		t.Run(clientID, func(t *testing.T) { testLogoutInvalidates(t, clientID) })
	}
}

func testLogoutInvalidates(t *testing.T, clientID string) {
	// Two devices of one human: grant A holds testToken plus the access token
	// it rotated from ("previous-token"); grant B is another machine. Hydra's
	// RFC 7009 revoke kills a whole grant by request ID, never another one.
	grantOf := map[string]string{testToken: "a", "previous-token": "a", "other-device": "b"}
	revokedGrants := map[string]bool{}
	admin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/admin/oauth2/introspect" {
			t.Fatalf("unexpected admin request %s %s (logout must not delete consent sessions)", r.Method, r.URL.Path)
		}
		_ = r.ParseForm()
		grant, known := grantOf[r.PostForm.Get("token")]
		_ = json.NewEncoder(w).Encode(map[string]any{
			"active": known && !revokedGrants[grant],
			"sub":    "human-a", "client_id": clientID,
			"scope": "openid offline_access bex.read bex.write bex.sensitive",
		})
	}))
	defer admin.Close()
	public := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.Method != http.MethodPost || r.URL.Path != "/oauth2/revoke" || r.PostForm.Get("client_id") != clientID {
			t.Fatalf("unexpected public request %s %s %v", r.Method, r.URL.Path, r.PostForm)
		}
		revokedGrants[grantOf[r.PostForm.Get("token")]] = true
		w.WriteHeader(http.StatusOK)
	}))
	defer public.Close()

	srv := NewServer(&core.Base{Client: fakeClient(), Namespace: "default"}, Deps{})
	srv.HydraAdminURL = admin.URL
	srv.OAuthIssuer = public.URL
	h := buildHandler(t, srv)
	// The CLI refreshes in SetupCommands before executing logout. Seed the
	// immediately previous access token in bex's positive cache; logout must
	// evict it as well as the bearer used for logout.
	for _, token := range []string{"previous-token", "other-device"} {
		if got := do(t, h, http.MethodGet, "/v1/services", token, ""); got.Code != http.StatusOK {
			t.Fatalf("pre-cache %q = %d %s", token, got.Code, got.Body.String())
		}
	}
	if got := do(t, h, http.MethodPost, "/v1/oauth/revoke", testToken, ""); got.Code != http.StatusNoContent {
		t.Fatalf("logout = %d %s", got.Code, got.Body.String())
	}
	for _, token := range []string{testToken, "previous-token"} {
		if got := do(t, h, http.MethodGet, "/v1/services", token, ""); got.Code != http.StatusUnauthorized {
			t.Fatalf("revoked cached token %q = %d, want 401; body=%s", token, got.Code, got.Body.String())
		}
	}
	if got := do(t, h, http.MethodGet, "/v1/services", "other-device", ""); got.Code != http.StatusOK {
		t.Fatalf("other device after logout = %d, want 200 (w8/037); body=%s", got.Code, got.Body.String())
	}
}

func TestMissingHydraURLRefusesToServe(t *testing.T) {
	srv := NewServer(&core.Base{Client: fakeClient(), Namespace: "default"}, Deps{})
	if _, err := srv.Handler(); err == nil || !strings.Contains(err.Error(), "BEX_HYDRA_ADMIN_URL") {
		t.Fatalf("Handler without a Hydra URL must refuse to build, got err=%v", err)
	}
}

// --- REST + GraphQL + MCP surface behavior (one Core, three adapters) ---

// restartAuthorizedOnly stands in for deploys.Restart in the end-to-end
// fixtures that wire no deploy store: it authorizes the caller on the service
// as deploys.Restart does (can_operate, through the same AuthorizeApp) and opens
// no deploy, so those tests keep checking who may restart on each surface.
func restartAuthorizedOnly(srv *Server) {
	srv.Apps.RestartDeploy = func(ctx context.Context, name string) error {
		_, err := srv.Apps.AuthorizeApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanOperate, name)
		return err
	}
}

// TestREST_ServiceRestartOpensADeploy: a restart is a deploy of the live
// release, so with the deploy store wired it answers 200 in Render's shape;
// TestREST_ServiceShapesAndVerbs pins the 503 without one (w22/m1227).
func TestREST_ServiceRestartOpensADeploy(t *testing.T) {
	id := ids.New(ids.Service)
	web := releasedWeb("tea-a", id)
	record := &actionStore{protected: core.ProtectedStatusUnprotected, deploys: []store.Deploy{{
		ID: "dep-live", AppID: id, Status: store.DeployLive, Image: web.Spec.Image, ResolvedImage: web.Status.Image, Generation: 3,
	}}}
	h, _ := serverWith(t, &core.Base{Namespace: "default", Workspace: fixedWorkspaceResolver{tenant: "tea-a"}, Authz: allowAllChecker{}, Client: fakeClient(web)},
		Deps{Store: record, DeployStore: deployStore{record: record}})
	if rec := do(t, h, http.MethodPost, "/v1/services/"+id+"/restart", testToken, ""); rec.Code != http.StatusOK {
		t.Fatalf("restart with the deploy store: %d %s, want 200", rec.Code, rec.Body)
	}
}

func TestREST_ServiceShapesAndVerbs(t *testing.T) {
	h, _ := serverWith(t, &core.Base{Client: fakeClient(sampleApp("web"), sampleApp("api")), Namespace: "default",
		Clock: func() time.Time { return time.Unix(1_000_000, 0).UTC() }}, Deps{})

	// list is the {service, cursor} envelope.
	var list []struct {
		Service struct{ ID, Type, Suspended string } `json:"service"`
		Cursor  string                               `json:"cursor"`
	}
	if err := json.Unmarshal(do(t, h, "GET", "/v1/services", testToken, "").Body.Bytes(), &list); err != nil || len(list) != 2 {
		t.Fatalf("list: %v len=%d", err, len(list))
	}
	if list[0].Service.ID == "" || list[0].Cursor == "" || list[0].Service.Type != "web_service" {
		t.Fatalf("render envelope wrong: %+v", list[0])
	}
	if do(t, h, "GET", "/v1/apps", testToken, "").Code != http.StatusNotFound {
		t.Error("retired public /v1/apps alias should return 404")
	}
	// verbs: suspend/resume 202; restart is a deploy, so a server with no
	// deploy store answers it 503 (w22/m1227); unknown 404.
	if do(t, h, "POST", "/v1/services/web/suspend", testToken, "").Code != 202 {
		t.Error("suspend => 202")
	}
	if do(t, h, "POST", "/v1/services/web/restart", testToken, "").Code != http.StatusServiceUnavailable {
		t.Error("restart without a deploy store => 503")
	}
	if do(t, h, "POST", "/v1/services/nope/restart", testToken, "").Code != 404 {
		t.Error("verb on unknown => 404")
	}
}

func TestRetiredPublicRESTAliasesAreAbsent(t *testing.T) {
	h, _ := serverWith(t, &core.Base{Client: fakeClient(), Namespace: "default"}, Deps{})
	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/v1/apps"},
		{http.MethodGet, "/v1/databases"},
		{http.MethodGet, "/v1/registry-credentials"},
		{http.MethodGet, "/v1/webhooks/endpoints"},
		{http.MethodGet, "/v1/postgres/dpg-old/exports"},
		{http.MethodGet, "/v1/postgres/dpg-old/recovery-info"},
	} {
		if got := do(t, h, tc.method, tc.path, testToken, "").Code; got != http.StatusNotFound {
			t.Errorf("%s %s = %d, want 404", tc.method, tc.path, got)
		}
	}

	legacyPayload := `{"name":"legacy","url":"https://example.com/hook","eventTypes":["deploy_started"]}`
	if got := do(t, h, http.MethodPost, "/v1/webhooks", testToken, legacyPayload).Code; got != http.StatusBadRequest {
		t.Errorf("POST /v1/webhooks with eventTypes = %d, want 400", got)
	}
}

func TestGraphQL_RenderOperations(t *testing.T) {
	cl := fakeClient(sampleApp("web"))
	h, _ := serverWith(t, &core.Base{Client: cl, Namespace: "default"}, Deps{})

	data := gql(t, h, `{ services { id type suspended } }`)
	if len(data["services"].([]any)) != 1 {
		t.Fatal("want 1 service")
	}
	gql(t, h, `{ server(id:"web") { id name } }`)
	gql(t, h, `mutation { suspendService(id:"web") { id suspended } }`)
	var a appv1alpha1.App
	_ = cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "web"}, &a)
	if !a.Spec.Suspended {
		t.Error("graphql suspendService must suspend")
	}
}

func TestGraphQLWebhookUpdateRejectsRetiredEventFilterAlias(t *testing.T) {
	h, _ := serverWith(t, &core.Base{Client: fakeClient(), Namespace: "default"}, Deps{})
	body, _ := json.Marshal(map[string]string{
		"query": `mutation { updateWebhookEndpoint(id:"whk-old", eventFilter:["deploy_started"]) { id } }`,
	})
	w := do(t, h, http.MethodPost, "/graphql", testToken, string(body))
	if w.Code != http.StatusOK {
		t.Fatalf("graphql http %d: %s", w.Code, w.Body.String())
	}
	var out struct {
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode GraphQL response: %v", err)
	}
	if len(out.Errors) != 1 || !strings.Contains(out.Errors[0].Message, `Unknown argument "eventFilter"`) {
		t.Fatalf("GraphQL eventFilter alias was not rejected: %s", w.Body.String())
	}
}

func TestGraphQL_RequiresAuth(t *testing.T) {
	h, _ := serverWith(t, &core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default"}, Deps{})
	body, _ := json.Marshal(map[string]string{"query": `{ services { id } }`})
	if code := do(t, h, "POST", "/graphql", "", string(body)).Code; code != 401 {
		t.Errorf("graphql without token => 401, got %d", code)
	}
}

// TestGitWebhookBypassesAuthGate proves the push webhook is reachable WITHOUT an
// OAuth token (its HMAC signature is its authentication) — an unsigned call is
// rejected by the webhook itself (401), not by the auth gate, and reaches it at
// all only because it's mounted ahead of the /v1/ auth wildcard.
func TestGitWebhookBypassesAuthGate(t *testing.T) {
	srv := NewServer(&core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default"}, Deps{})
	srv.HydraAdminURL = fakeHydraURL(t)
	srv.WebhookSecret = "" // unset => the webhook 503s (reached, not gate-blocked)
	h, err := srv.Handler()
	if err != nil {
		t.Fatalf("Handler: %v", err)
	}
	// No token: the auth gate would answer 401 for a gated /v1/ route, but the
	// webhook is not gated, so it answers its own 503 (secret unset).
	if code := do(t, h, "POST", "/v1/webhooks/git", "", "{}").Code; code != 503 {
		t.Errorf("webhook with no secret => 503 (reached, ungated), got %d", code)
	}
}

// TestStripeWebhookBypassesAuthGate proves the Stripe-Signature-verified route
// is mounted before OAuth. Signature behavior itself is covered in billing;
// this test protects the composition-root trust boundary.
func TestStripeWebhookBypassesAuthGate(t *testing.T) {
	called := false
	srv := NewServer(&core.Base{Client: fakeClient(), Namespace: "default"}, Deps{
		StripeWebhook: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			called = true
			w.WriteHeader(http.StatusNoContent)
		}),
	})
	srv.HydraAdminURL = fakeHydraURL(t)
	h, err := srv.Handler()
	if err != nil {
		t.Fatalf("Handler: %v", err)
	}
	if code := do(t, h, http.MethodPost, "/v1/webhooks/stripe", "", "{}").Code; code != http.StatusNoContent {
		t.Fatalf("Stripe webhook without OAuth = %d, want 204", code)
	}
	if !called {
		t.Fatal("Stripe webhook handler was not reached")
	}
}

// TestDeployHookBypassesAuthGate proves the hook's secret URL is its complete
// credential at the composed server boundary. It must reach the deploy handler
// without OAuth while ordinary /v1 routes remain protected by Hydra.
func TestDeployHookBypassesAuthGate(t *testing.T) {
	a := sampleApp("web")
	a.Labels = map[string]string{store.LabelAppID: "srv-web"}
	srv := NewServer(&core.Base{Client: fakeClient(a), Namespace: "default"}, Deps{
		DeployStore: deployHookStore{},
	})
	// One request exhausts the authenticated caller limiter. Both hook calls
	// below must still pass through their separate two-request hook bucket.
	srv.RateLimiter = NewRateLimiter(0.01, 1)
	// No bearer request in this test needs introspection; a non-empty URL is
	// enough to build the auth gate without opening an unnecessary test socket.
	srv.HydraAdminURL = "http://hydra.invalid"

	hook, err := srv.Deploys.GetDeployHook(context.Background(), "web")
	if err != nil {
		t.Fatalf("GetDeployHook: %v", err)
	}
	h := buildHandler(t, srv)

	for i := range 2 {
		if w := do(t, h, http.MethodPost, hook.URL, "", ""); w.Code != http.StatusOK {
			t.Fatalf("public hook call %d without OAuth = %d %s, want 200", i+1, w.Code, w.Body.String())
		}
	}
	if !strings.HasPrefix(hook.URL, "/deploy/") {
		t.Fatalf("hook URL = %q, want Render's /deploy/{serviceId}?key= shape", hook.URL)
	}
	// Hooks already pasted into CI at the old path keep deploying.
	legacy := "/v1/deploy-hooks?" + hook.URL[strings.Index(hook.URL, "?")+1:]
	if w := do(t, h, http.MethodPost, legacy, "", ""); w.Code != http.StatusOK {
		t.Fatalf("legacy hook call without OAuth = %d %s, want 200", w.Code, w.Body.String())
	}
	for _, path := range []string{
		"/v1/deploy-hooks/not-a-token",
		"/v1/deploy-hooks/not/even/one/segment",
		"/v1/deploy-hooks?key=not-a-token",
		"/deploy/srv-1?key=not-a-token",
		"/deploy/srv-1/extra?key=not-a-token",
	} {
		if w := do(t, h, http.MethodPost, path, "", ""); w.Code != http.StatusNotFound {
			t.Fatalf("invalid hook %q without OAuth = %d %s, want handler 404", path, w.Code, w.Body.String())
		}
	}
	// A keyless call is the handler's own 401 (Render: a missing key is 401,
	// w4/689), not the auth gate's: its message names the hook key.
	if w := do(t, h, http.MethodPost, "/v1/deploy-hooks", "", ""); w.Code != http.StatusUnauthorized || !strings.Contains(w.Body.String(), "deploy hook key is required") {
		t.Fatalf("keyless hook without OAuth = %d %s, want the handler's 401", w.Code, w.Body.String())
	}
	if w := do(t, h, http.MethodGet, "/v1/services", "", ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("ordinary /v1 route without OAuth = %d, want 401", w.Code)
	}
}

func TestDeployHookLookupLimiterShedsRandomTokensBeforeLookup(t *testing.T) {
	srv := NewServer(&core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default"}, Deps{
		DeployStore: deployHookStore{},
	})
	srv.HydraAdminURL = "http://hydra.invalid"
	srv.DeployHookLookupRateLimiter = NewRateLimiter(0.01, 1)
	h := buildHandler(t, srv)

	// Both are well-formed 256-bit credentials and use different per-token
	// buckets. The second 429 can therefore only come from the outer IP budget.
	firstToken := "dhk-" + strings.Repeat("A", 43)
	secondToken := "dhk-" + strings.Repeat("B", 43)
	if w := do(t, h, http.MethodPost, "/v1/deploy-hooks?key="+firstToken, "", ""); w.Code != http.StatusNotFound {
		t.Fatalf("first random token = %d %s, want 404", w.Code, w.Body.String())
	}
	if w := do(t, h, http.MethodPost, "/v1/deploy-hooks?key="+secondToken, "", ""); w.Code != http.StatusTooManyRequests {
		t.Fatalf("second random token = %d %s, want pre-lookup 429", w.Code, w.Body.String())
	}
}

func mcpSession(t *testing.T, srv *Server) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.MCPServer().Connect(ctx, serverT, nil); err != nil {
		t.Fatalf("server connect: %v", err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

// TestHandlerBuildsTheOneMCPServerAtStartup (w5/107): Handler builds the MCP
// server of each mount, so a broken tool schema fails at startup rather than
// on the first request to it, and every later caller shares that instance
// instead of registering every tool again. buildHandler builds neither, so a
// test that sends no MCP request does not pay for them.
func TestHandlerBuildsTheOneMCPServerAtStartup(t *testing.T) {
	srv := NewServer(&core.Base{Client: fakeClient(), Namespace: "default"}, Deps{})
	srv.HydraAdminURL = fakeHydraURL(t)
	if _, err := srv.Handler(); err != nil {
		t.Fatal(err)
	}
	built, toolset := srv.mcpServer, srv.toolsetServers[ToolsetCloudAgents]
	if built == nil || toolset == nil {
		t.Fatalf("Handler built the MCP server of /mcp: %t, of %s: %t; want both", built != nil, cloudAgentsMountPath, toolset != nil)
	}
	if srv.MCPServer() != built || srv.MCPToolsetServer(ToolsetCloudAgents) != toolset {
		t.Fatal("a later caller got another MCP server")
	}
}

func TestMCP_ExposesRenderConsistentAndBexExtensionTools(t *testing.T) {
	srv := NewServer(&core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default"}, Deps{})
	cs := mcpSession(t, srv)

	got := map[string]bool{}
	tools, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	for _, tl := range tools.Tools {
		got[tl.Name] = true
	}
	for _, want := range []string{
		"list_services", "get_service", "create_web_service", "deploy", "list_logs", "get_metrics",
		"restart_service", "suspend_service", "resume_service", "scale_service", "delete_service",
		// w1/m71 folded set_registry_credential (and 17 other service setters)
		// into the patch-shaped update_service.
		"update_service",
		"run_cron_job", "list_cron_job_runs", "get_cron_job_run", "cancel_cron_job_run",
		"create_api_key", "list_api_keys", "revoke_api_key",
		"list_postgres_instances", "get_postgres", "create_postgres",
		"list_key_value", "get_key_value", "create_key_value",
	} {
		if !got[want] {
			t.Errorf("missing Render-consistent tool %q (have %v)", want, got)
		}
	}
	for _, want := range []string{"list_webhook_deliveries", "resend_webhook_delivery", "get_service_outbound_ips"} {
		if !got[want] {
			t.Errorf("missing bex webhook extension tool %q (have %v)", want, got)
		}
	}
}

func TestWebhookResendRESTAndGraphQLRoutesAreComposed(t *testing.T) {
	h, _ := serverWith(t, &core.Base{Client: fakeClient(), Namespace: "default"}, Deps{})

	req := httptest.NewRequest(http.MethodPost, "/v1/webhooks/whk-one/events/whd-one/resend", nil)
	req.Header.Set("Authorization", "Bearer "+testToken)
	req.Header.Set("Idempotency-Key", "server-resend-0001")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "webhook store not configured") {
		t.Fatalf("REST resend route = %d %s", w.Code, w.Body.String())
	}

	body, _ := json.Marshal(map[string]string{
		"query": `mutation { resendWebhookDelivery(endpointId:"whk-one", attemptId:"whd-one", idempotencyKey:"server-resend-0001") { id status } }`,
	})
	w = do(t, h, http.MethodPost, "/graphql", testToken, string(body))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "webhook store not configured") || strings.Contains(w.Body.String(), "Unknown field") {
		t.Fatalf("GraphQL resend route = %d %s", w.Code, w.Body.String())
	}
}

func TestMCP_SuspendDelegatesToCore(t *testing.T) {
	cl := fakeClient(sampleApp("web"), podFor("web", "web-1"))
	srv := NewServer(&core.Base{Client: cl, Namespace: "default"}, Deps{})
	cs := mcpSession(t, srv)

	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "suspend_service", Arguments: map[string]any{"serviceId": "web"},
	})
	if err != nil || res.IsError {
		t.Fatalf("suspend_service: %v isErr=%v", err, res.IsError)
	}
	var a appv1alpha1.App
	_ = cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "web"}, &a)
	if !a.Spec.Suspended || a.Spec.Replicas != 2 {
		t.Errorf("suspend_service must suspend and keep replicas: %+v", a.Spec)
	}
}

func TestMCP_ScaleDelegatesToCore(t *testing.T) {
	app := sampleApp("web") // starts at 2
	app.Spec.Image = ""
	app.Spec.Repo = "https://github.com/bex-co/private.git"
	app.Spec.CloneSecret = "deliberately-unusable-clone-secret"
	cl := fakeClient(app, podFor("web", "web-1"))
	srv := NewServer(&core.Base{Client: cl, Namespace: "default"}, Deps{})
	cs := mcpSession(t, srv)

	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "scale_service", Arguments: map[string]any{"serviceId": "web", "numInstances": 3},
	})
	if err != nil || res.IsError {
		t.Fatalf("scale_service: %v isErr=%v", err, res.IsError)
	}
	var a appv1alpha1.App
	_ = cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "web"}, &a)
	if a.Spec.Replicas != 3 {
		t.Errorf("scale_service must set spec.replicas to 3, got %d", a.Spec.Replicas)
	}
}

// TestMCP_CreateThenDeleteRoundTrip proves the lifecycle loop over MCP: an agent
// creates a service from a prebuilt image and gets it back, then delete_service
// removes it through the same Core.Delete verb REST/GraphQL use (the CR is gone).
func TestMCP_CreateThenDeleteRoundTrip(t *testing.T) {
	cl := fakeClient() // empty cluster — create makes the App
	srv := NewServer(&core.Base{Client: cl, Namespace: "default"}, Deps{})
	cs := mcpSession(t, srv)
	ctx := context.Background()

	res, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "create_web_service",
		Arguments: map[string]any{"name": "web", "image": "nginx:1", "runtime": "image", "buildCommand": "", "startCommand": "", "plan": "starter"},
	})
	if err != nil || res.IsError {
		t.Fatalf("create_web_service: %v isErr=%v %+v", err, res.IsError, res)
	}
	var a appv1alpha1.App
	if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "web"}, &a); err != nil {
		t.Fatalf("create must make the App CR: %v", err)
	}
	if a.Spec.Image != "nginx:1" {
		t.Errorf("spec.image = %q, want nginx:1", a.Spec.Image)
	}

	res, err = cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "delete_service", Arguments: map[string]any{"serviceId": "web"},
	})
	if err != nil || res.IsError {
		t.Fatalf("delete_service: %v isErr=%v %+v", err, res.IsError, res)
	}
	err = cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "web"}, &a)
	if !apierrors.IsNotFound(err) {
		t.Fatalf("delete_service must remove the App CR, got err=%v", err)
	}

	// Deleting the now-unknown service surfaces the error to the agent.
	res, err = cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "delete_service", Arguments: map[string]any{"serviceId": "web"},
	})
	if err == nil && !res.IsError {
		t.Errorf("delete of an unknown service must be an error result")
	}
}

// --- Authorization enforcement (identical across surfaces) ---

type fakeChecker struct {
	mu           sync.Mutex
	allow        bool
	err          error
	lastRelation string
	lastSubject  string
}

func (f *fakeChecker) Check(_ context.Context, subject, relation, _ string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lastSubject = subject
	f.lastRelation = relation
	return f.allow, f.err
}

func TestAuthzEnforcement(t *testing.T) {
	newH := func(chk core.Checker) http.Handler {
		base := &core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default", Authz: chk}
		h, _ := serverWith(t, base, Deps{APIKeys: newFakeKeyStore()})
		return h
	}

	t.Run("deny is 403 REST / errors GraphQL", func(t *testing.T) {
		chk := &fakeChecker{allow: false}
		h := newH(chk)
		if code := do(t, h, "GET", "/v1/services", testToken, "").Code; code != 403 {
			t.Fatalf("REST read: got %d, want 403", code)
		}
		if chk.lastRelation != core.RelCanView {
			t.Errorf("read checked %s, want can_view", chk.lastRelation)
		}
		if do(t, h, "POST", "/v1/services/web/suspend", testToken, "").Code != 403 {
			t.Fatal("REST manage: want 403")
		}
		if chk.lastRelation != core.RelCanOperate {
			t.Errorf("suspend checked %s, want can_operate", chk.lastRelation)
		}
		w := do(t, h, "POST", "/graphql", testToken, `{"query":"{ services { id } }"}`)
		if w.Code != 200 || !strings.Contains(w.Body.String(), "forbidden") {
			t.Fatalf("graphql deny: code %d body %s", w.Code, w.Body.String())
		}
	})
	t.Run("allow passes through", func(t *testing.T) {
		h := newH(&fakeChecker{allow: true})
		if do(t, h, "GET", "/v1/services", testToken, "").Code != 200 {
			t.Fatal("allowed read: want 200")
		}
		// Round-7 F3: the bearer is a machine token, so the mint verb is
		// credential-class-gated to 403 even with an allow-all checker; the
		// read above proves the pass-through.
		if do(t, h, "POST", "/v1/api-keys", testToken, `{"name":"x"}`).Code != 403 {
			t.Fatal("machine bearer mint: want 403")
		}
	})
	t.Run("checker error fails closed 503", func(t *testing.T) {
		if do(t, newH(&fakeChecker{err: errors.New("fga down")}), "GET", "/v1/services", testToken, "").Code != 503 {
			t.Fatal("checker outage: want 503")
		}
	})
}

// gqlSession posts a GraphQL request over a Kratos session cookie (or none, for
// cookie == "") — the dashboard's auth path, as opposed to gql/do's bearer
// token. Decodes `data` like gql does on a 200, but — unlike gql — doesn't
// fatal on a GraphQL error, since TestAPIKeys_SessionCaller asserts both the
// allow and the deny path; the deny case is checked against the raw body
// (matching this file's existing convention, e.g. TestAuthzEnforcement).
func gqlSession(t *testing.T, h http.Handler, cookie, query string) (code int, data map[string]any, body string) {
	t.Helper()
	b, _ := json.Marshal(map[string]string{"query": query})
	r := httptest.NewRequest("POST", "/graphql", strings.NewReader(string(b)))
	if cookie != "" {
		r.Header.Set("Cookie", cookie)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code == http.StatusOK {
		var out struct {
			Data map[string]any `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode: %v", err)
		}
		data = out.Data
	}
	return w.Code, data, w.Body.String()
}

// TestAPIKeys_SessionCaller proves the dashboard's auth path (a Kratos session
// cookie, not a bearer token) reaches the api-key GraphQL verbs through the same
// Authorize gate as any other caller — no bearer-only special-casing — and that
// the resolved session identity is checked as "user:<kratos-id>", the same tuple
// shape a bearer subject gets (docs/ADR012-auth.md's Authorization section).
func TestAPIKeys_SessionCaller(t *testing.T) {
	const sessionCookie = "ory_kratos_session=live" // fakeKratos => identity "identity-1"
	kratos := fakeKratos(t)
	hydraURL := fakeHydraURL(t) // shared across subtests, including the one bearer-path check below
	newH := func(chk core.Checker) http.Handler {
		base := &core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default", Authz: chk}
		return serverWithKratos(t, base, Deps{APIKeys: newFakeKeyStore()}, hydraURL, kratos.URL)
	}

	t.Run("authorized session mints, lists, and revokes", func(t *testing.T) {
		chk := &fakeChecker{allow: true}
		h := newH(chk)

		code, data, body := gqlSession(t, h, sessionCookie, `mutation { createApiKey(name: "agent-key") { id name secret } }`)
		created, _ := data["createApiKey"].(map[string]any)
		if code != 200 || created["secret"] != "s3cret" {
			t.Fatalf("session mint: code %d body %s", code, body)
		}
		if chk.lastSubject != "user:identity-1" || chk.lastRelation != core.RelCanManageSSHKeys {
			t.Errorf("mint checked subject=%q relation=%q, want user:identity-1 / can_manage_ssh_keys (w9/m514: every member mints)", chk.lastSubject, chk.lastRelation)
		}

		code, data, body = gqlSession(t, h, sessionCookie, `{ apiKeys { id name secret } }`)
		if code != 200 || strings.Contains(body, "s3cret") {
			t.Fatalf("session list: code %d body %s (secret must never appear in list)", code, body)
		}
		found := false
		for _, k := range data["apiKeys"].([]any) {
			if key, _ := k.(map[string]any); key["name"] == "agent-key" {
				found = true
			}
		}
		if !found {
			t.Fatalf("session list: agent-key missing, got %v", data)
		}

		code, data, body = gqlSession(t, h, sessionCookie, `mutation { revokeApiKey(id: "key-1") }`)
		if code != 200 || data["revokeApiKey"] != true {
			t.Fatalf("session revoke: code %d body %s", code, body)
		}
	})

	t.Run("machine bearer cannot mint — round-7 F3 credential-class gate", func(t *testing.T) {
		// The bearer here is testToken: sub == client_id, i.e. a
		// client_credentials API key. Before round-7 F3 it could mint another
		// key (self-replication of a compromised credential); the class gate
		// now refuses it before any relation check, while every non-mint verb
		// keeps working for the same bearer.
		h := newH(&fakeChecker{allow: true})
		w := do(t, h, http.MethodPost, "/graphql", testToken,
			`{"query":"mutation { createApiKey(name: \"bearer-key\") { id name secret } }"}`)
		if w.Code != 200 || !strings.Contains(w.Body.String(), core.ErrAPIKeyRefused.Error()) {
			t.Fatalf("machine bearer mint: code %d body %s", w.Code, w.Body.String())
		}
		if resp := do(t, h, http.MethodGet, "/v1/api-keys", testToken, ""); resp.Code != http.StatusOK {
			t.Fatalf("non-mint verb refused for the same bearer: code %d body %s", resp.Code, resp.Body.String())
		}
	})

	t.Run("session without the workspace tuple is forbidden, not silently allowed", func(t *testing.T) {
		h := newH(&fakeChecker{allow: false})
		code, _, body := gqlSession(t, h, sessionCookie, `mutation { createApiKey(name: "agent-key") { id } }`)
		if code != 200 || !strings.Contains(body, "forbidden") {
			t.Fatalf("session deny: code %d body %s", code, body)
		}
	})

	t.Run("no session and no bearer is 401 before reaching the resolver", func(t *testing.T) {
		h := newH(&fakeChecker{allow: true})
		code, _, _ := gqlSession(t, h, "", `{ apiKeys { id } }`)
		if code != 401 {
			t.Fatalf("anonymous graphql: got %d, want 401", code)
		}
	})
}

// TestAuthzGuardsEveryVerb sweeps every feature service's verbs (exported methods
// that take a context and return an error) with a deny-all checker: each must
// return ErrForbidden before doing anything else. A new verb that forgets its
// Authorize guard fails this sweep automatically — the AGENTS.md rule, enforced.
// sweepableServices lists every feature service TestAuthzGuardsEveryVerb (and
// w4/m10's audit-coverage sweep, which reuses it so the two inventories can't
// drift) walks by reflection. One list, shared, so a new feature added here
// automatically joins both sweeps.
type sweepProjectStore struct{}

type sweepProjectResources struct{}

func (sweepProjectResources) ListPostgres(context.Context, string) ([]postgres.PostgresView, error) {
	return nil, nil
}

func (sweepProjectResources) ListKeyValues(context.Context, string) ([]keyvalue.KeyValueView, error) {
	return nil, nil
}

func (sweepProjectResources) SetProjectID(context.Context, string, string, string) error {
	return nil
}

func (sweepProjectResources) RepairProjectID(context.Context, string, string, string) error {
	return nil
}

func (sweepProjectResources) ClearProjectID(context.Context, string, string) error { return nil }

func (sweepProjectStore) CreateProject(_ context.Context, tenantID, name string) (store.Project, error) {
	return store.Project{ID: "prj-sweep", TenantID: tenantID, Name: name}, nil
}

func (sweepProjectStore) GetProject(context.Context, string) (store.Project, error) {
	return store.Project{ID: "prj-sweep", TenantID: "tea-b", Name: "sweep"}, nil
}

func (sweepProjectStore) ListProjects(context.Context, string) ([]store.Project, error) {
	return nil, nil
}

func (sweepProjectStore) RenameProject(context.Context, string, string) error { return nil }
func (sweepProjectStore) DeleteProject(context.Context, string) error         { return nil }
func (sweepProjectStore) TouchProject(context.Context, string) error          { return nil }
func (sweepProjectStore) SetProjectServices(context.Context, string, string, []string, core.EnvironmentExitGuard) ([]core.ServicePlacementChange, error) {
	return nil, nil
}
func (sweepProjectStore) ListServicesForProjects(context.Context, []string) (map[string][]string, error) {
	return nil, nil
}

// The saved-search capability (w3/m505): a view of a tea-b project, so the
// sweep reaches each saved-search verb's authorization.
func (sweepProjectStore) ListSavedSearches(context.Context, string, string) ([]store.SavedSearch, error) {
	return nil, nil
}
func (sweepProjectStore) GetSavedSearch(context.Context, string) (store.SavedSearch, error) {
	return store.SavedSearch{ID: "svs-sweep", ProjectID: "prj-sweep", TenantID: "tea-b", Name: "Application Logs", Type: "APPLICATION_LOGS"}, nil
}
func (sweepProjectStore) ListProjectServices(context.Context, string) ([]store.ProjectService, error) {
	return nil, nil
}
func (sweepProjectStore) CreateSavedSearch(_ context.Context, v store.SavedSearch) (store.SavedSearch, error) {
	v.ID, v.TenantID = "svs-sweep-copy", "tea-b"
	return v, nil
}
func (sweepProjectStore) UpdateSavedSearch(_ context.Context, v store.SavedSearch) (store.SavedSearch, error) {
	v.ProjectID, v.Type = "prj-sweep", "APPLICATION_LOGS"
	return v, nil
}
func (sweepProjectStore) DeleteSavedSearch(context.Context, string) error { return nil }

// missingIDProjectStore is a projects store in which no by-id read finds a row.
// sweepProjectStore answers every id, so it never reaches a not-found.
type missingIDProjectStore struct{ sweepProjectStore }

func (missingIDProjectStore) GetProject(context.Context, string) (store.Project, error) {
	return store.Project{}, fmt.Errorf("project: %w", store.ErrNotFound)
}

func (missingIDProjectStore) GetSavedSearch(context.Context, string) (store.SavedSearch, error) {
	return store.SavedSearch{}, fmt.Errorf("saved search: %w", store.ErrNotFound)
}

func (missingIDProjectStore) GetEnvironment(context.Context, string) (store.Environment, error) {
	return store.Environment{}, fmt.Errorf("environment: %w", store.ErrNotFound)
}

// missingIDDiskStore is an apps store that holds no disk.
type missingIDDiskStore struct{ apps.IntentStore }

func (missingIDDiskStore) GetDisk(context.Context, string) (store.Disk, error) {
	return store.Disk{}, fmt.Errorf("disk: %w", store.ErrNotFound)
}

// missingIDServices are the services whose by-id verbs read their store before
// they can authorize on the row's own workspace, over a store in which every
// such read finds nothing, or over none at all.
func missingIDServices(base *core.Base) []any {
	return []any{
		&projects.Service{Base: base, Store: missingIDProjectStore{}},
		&projects.Service{Base: base},
		&apps.Service{Base: base, Store: missingIDDiskStore{}},
	}
}

func sweepableServices(base *core.Base) []any {
	return []any{
		&apps.Service{Base: base},
		&logs.Service{Base: base},
		&metrics.Service{Base: base},
		&apikeys.Service{Base: base, APIKeys: newFakeKeyStore()},
		&accounts.Service{Base: base},
		&appearance.Service{Base: base},
		&avatars.Service{Base: base},
		&documents.Service{Base: base},
		&sshkeys.Service{Base: base},
		&sandbox.Service{Base: base},
		&agentsessions.Service{Base: base},
		&postgres.Service{Base: base},
		&secrets.Service{Base: base},
		&envgroups.Service{Base: base},
		&workspaces.Service{Base: base},
		&members.Service{Base: base},
		&billing.Service{Base: base},
		&deploys.Service{Base: base},
		&audit.Service{Base: base},
		&github.Service{Base: base},
		&registrycreds.Service{Base: base},
		&logstreams.Service{Base: base},
		&metricsstream.Service{Base: base},
		&environments.Service{Base: base},
		&projects.Service{
			Base:      base,
			Store:     sweepProjectStore{},
			Databases: sweepProjectResources{},
			KeyValues: sweepProjectResources{},
		},
		&jobs.Service{Base: base},
		// w1/m53: these five were wired into features() but omitted from the
		// sweep, so TestAuthzGuardsEveryVerb silently skipped them. Added; the
		// TestSweepCoversEveryWiredService guard below now fails if the list ever
		// diverges from features() again.
		&keyvalue.Service{Base: base},
		&usage.Service{Base: base},
		&events.Service{Base: base},
		&notifications.Service{Base: base},
		&webhooks.Service{Base: base},
		&clitelemetry.Service{Base: base},
	}
}

// TestSweepCoversEveryWiredService is the w1/m53 anti-drift guard: it fails when
// a feature service wired into the live surface (Server.features()) is absent
// from sweepableServices — the hand-maintained inventory the authz/audit/relation
// sweeps walk. Without it, five wired services (keyvalue/usage/events/
// notifications/webhooks) had silently escaped TestAuthzGuardsEveryVerb. It
// discovers the wired set by reflection (every *core.Base-embedding pointer field
// of Server), so no second list can drift.
func TestSweepCoversEveryWiredService(t *testing.T) {
	baseType := reflect.TypeOf(&core.Base{})
	embedsBase := func(structType reflect.Type) bool {
		for i := 0; i < structType.NumField(); i++ {
			f := structType.Field(i)
			if f.Anonymous && f.Type == baseType {
				return true
			}
		}
		return false
	}

	// Populate every feature-service field of Server so features() surfaces all
	// of them; the inner *core.Base staying nil is fine (features() only nil-checks
	// the pointer).
	srv := &Server{}
	v := reflect.ValueOf(srv).Elem()
	for i := 0; i < v.NumField(); i++ {
		f := v.Field(i)
		if f.Kind() != reflect.Pointer || f.Type().Elem().Kind() != reflect.Struct || !f.CanSet() {
			continue
		}
		if embedsBase(f.Type().Elem()) {
			f.Set(reflect.New(f.Type().Elem()))
		}
	}

	wired := srv.features()
	if len(wired) == 0 {
		t.Fatal("no feature services discovered via reflection — the guard would be vacuous")
	}
	covered := map[reflect.Type]bool{}
	for _, s := range sweepableServices(&core.Base{}) {
		covered[reflect.TypeOf(s)] = true
	}
	for _, s := range wired {
		if !covered[reflect.TypeOf(s)] {
			t.Errorf("%T is wired by Server.features() but missing from sweepableServices — "+
				"TestAuthzGuardsEveryVerb will not check its verbs; add it to sweepableServices", s)
		}
	}
}

// backendModulePath is the Go module path of lego/backend — used to map a
// reflect type's PkgPath onto a source directory under this checkout.
const backendModulePath = "github.com/bex-co/bex/lego/backend"

// backendRoot is lego/backend on disk, from the package directory
// (internal/api) go test runs these tests in.
var backendRoot = filepath.Join("..", "..")

// declaredMethodsCache keys "PkgPath.TypeName" → method names declared on that
// named type in non-test source (promoted embedded methods are absent).
var declaredMethodsCache sync.Map

// declaredMethodsOn returns the set of method names declared in source on
// recv's named type (pointer or value). Promoted *core.Base helpers do not
// appear — that is how isVerbMethod skips them by declaring type rather than
// by name (w4/087), so a service that legally shadows a Base name still joins
// the sweeps.
func declaredMethodsOn(recv reflect.Type) map[string]bool {
	if recv.Kind() == reflect.Pointer {
		recv = recv.Elem()
	}
	key := recv.PkgPath() + "." + recv.Name()
	if v, ok := declaredMethodsCache.Load(key); ok {
		return v.(map[string]bool)
	}
	methods := parseDeclaredMethods(recv.PkgPath(), recv.Name())
	actual, _ := declaredMethodsCache.LoadOrStore(key, methods)
	return actual.(map[string]bool)
}

// parseDeclaredMethods walks non-test .go files in pkgPath and returns every
// method name whose receiver is *typeName or typeName.
func parseDeclaredMethods(pkgPath, typeName string) map[string]bool {
	rel := strings.TrimPrefix(pkgPath, backendModulePath+"/")
	if rel == pkgPath {
		return map[string]bool{}
	}
	dir := filepath.Join(backendRoot, rel)
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, dir, func(fi fs.FileInfo) bool {
		return !strings.HasSuffix(fi.Name(), "_test.go")
	}, 0)
	if err != nil {
		panic(fmt.Sprintf("parseDeclaredMethods %s: %v", dir, err))
	}
	out := map[string]bool{}
	for _, p := range pkgs {
		for _, file := range p.Files {
			for _, decl := range file.Decls {
				fd, ok := decl.(*ast.FuncDecl)
				if !ok || fd.Recv == nil || len(fd.Recv.List) != 1 || fd.Name == nil {
					continue
				}
				if receiverTypeName(fd.Recv.List[0].Type) == typeName {
					out[fd.Name.Name] = true
				}
			}
		}
	}
	return out
}

func receiverTypeName(expr ast.Expr) string {
	switch r := expr.(type) {
	case *ast.StarExpr:
		if id, ok := r.X.(*ast.Ident); ok {
			return id.Name
		}
	case *ast.Ident:
		return r.Name
	}
	return ""
}

// isVerbMethod reports whether m on recv is a verb the sweeps below walk:
// declared on recv's named type (not a promoted *core.Base helper), exported,
// (ctx, ...) -> (..., error).
func isVerbMethod(recv reflect.Type, m reflect.Method) bool {
	// These internal create composition callbacks (a Blueprint's groups by
	// name, the create form's by id, w4/731, and that one's plan check) accept
	// an unpublished App, never a transport request. Their non-nil App
	// authorization and compensation contracts are exercised in
	// envgroups/initial_blueprint_links_security_test.go and
	// envgroups/initial_group_ids_test.go; the zero-argument public-verb sweep
	// cannot construct that owned resource.
	if recv == reflect.TypeFor[*envgroups.Service]() && (m.Name == "WithInitialEnvGroups" || m.Name == "WithInitialEnvGroupIDs" || m.Name == "CheckInitialEnvGroupIDs") {
		return false
	}
	// StoredServiceEnvironment is the Blueprint plan's read of the
	// control-plane store (the same read the move/link guards judge by),
	// exposed so the plan refuses exactly what the apply refuses. It takes
	// the App the plan already fetched, never a transport request, so the
	// zero-argument public-verb sweeps cannot construct its owned resource.
	if recv == reflect.TypeFor[*envgroups.Service]() && m.Name == "StoredServiceEnvironment" {
		return false
	}
	// The operator-run container-policy migration (w6/m149 t008), one service
	// or every native one (w32/m462) or every one (w32/040), is reached only through
	// `/api migrate-container-policy` inside the bex-api pod, never a tenant
	// transport, so it has no caller identity to authorize. Its dry-run,
	// refusal and rollback contracts live in
	// apps/container_policy_migration_test.go.
	if recv == reflect.TypeFor[*apps.Service]() && (m.Name == "MigrateContainerPolicy" || m.Name == "MigrateContainerPolicies") {
		return false
	}
	// The store reconciler's build fan-out hook (ADR097 §5): it runs when a
	// build source build goes live, as the platform, never for a transport
	// caller, and returns an error only so an incomplete fan-out is retried
	// (w9/m180 t002). Its contracts live in deploys/build_sources_test.go and
	// store/build_fanout_pg_test.go.
	if recv == reflect.TypeFor[*deploys.Service]() && m.Name == "BuildSucceeded" {
		return false
	}
	// The git push webhook's wait behind a deploy the operator has not
	// adopted (w8/390): the push's HMAC signature is its authorization, and it
	// receives the App the webhook matched, never a transport request. Its
	// contracts live in deploys/push_wait_test.go and apps/push_wait_test.go.
	if recv == reflect.TypeFor[*deploys.Service]() && m.Name == "DeferNewCommit" {
		return false
	}
	// The signed-out invite previews (w10/m1207) serve only a request that
	// presents no credential, outside the gate: the emailed token is their
	// credential, as Render's teamInvite(code) answers a signed-out sign-up
	// page. They answer no caller-specific field. Their contracts live in
	// members/signed_out_preview_test.go and api/signed_out_invites_test.go.
	if recv == reflect.TypeFor[*members.Service]() && (m.Name == "PreviewInviteSignedOut" || m.Name == "PreviewOrganizationInviteSignedOut") {
		return false
	}
	// The deploy a Resume opens (w3/m643, w5/m773): apps.Service.Resume
	// authorizes its caller and runs the resume's guards, then hands it the
	// App it fetched, never a transport request. Its contracts live in
	// deploys/resume_deploy_test.go, apps/resume_deploy_test.go and
	// api/resume_deploy_e2e_test.go.
	if recv == reflect.TypeFor[*deploys.Service]() && m.Name == "ResumeDeploy" {
		return false
	}
	// The build a service create on a build source starts on
	// (w34-routine/639): apps.Service authorizes the create and the caller's
	// view of the source it names (buildSourceLink), then hands it the App it
	// is about to write, never a transport request. Its contracts live in
	// api/build_source_built_create_pg_test.go.
	if recv == reflect.TypeFor[*deploys.Service]() && m.Name == "NewServiceBuild" {
		return false
	}
	// The fleet rebuild (`/api platform-rebuild`) is the platform's own action,
	// served only on the cluster-internal :8091 listener behind the
	// control-plane bearer, so it has no caller identity to authorize either.
	// Its bearer, selection and idempotency contracts live in
	// deploys/platform_rebuild_test.go.
	if recv == reflect.TypeFor[*deploys.Service]() && m.Name == "PlatformRebuild" {
		return false
	}
	// Enabling a Postgres as a logical-replication publisher
	// (`/api postgres-logical-replication`, w34/m541) is Render support's
	// action, served only on the :8091 listener behind the control-plane
	// bearer: no caller identity to authorize. Its bearer, prerequisite and
	// SQL contracts live in postgres/logical_replication_test.go.
	if recv == reflect.TypeFor[*postgres.Service]() && m.Name == "SetLogicalReplication" {
		return false
	}
	// The operators' hold on public sandbox URLs (`/api sandbox-port-hold`,
	// w22/m938) is a kill switch for abuse, served only on the :8091 listener
	// behind the control-plane bearer: no caller identity to authorize, and
	// no tenant verb, as Render has none. Its bearer, validation and audit
	// contracts live in sandbox/port_holds_test.go.
	if recv == reflect.TypeFor[*sandbox.Service]() && m.Name == "SetPortHold" {
		return false
	}
	// The agent's share verb (ADR095 D6) is reached only through the internal
	// :8091 share handler, whose gateway HMAC envelope names a session the
	// gateway verified from the sandbox Pod; it has no caller identity to
	// authorize. Its envelope, replay and Pod-binding contracts live in
	// agentsession/sharefile_test.go and sshgateway/agentcred/sharefile_test.go,
	// its storage contract in agentsessions/sharefile_test.go.
	if recv == reflect.TypeFor[*agentsessions.Service]() && m.Name == "ShareFile" {
		return false
	}
	// The agent's structured-result verb (ADR094 D5) is the same kind of
	// gateway-only entry: the :8091 result handler's signed, kind-tagged envelope
	// names the verified session and Pod. Its envelope, replay and Pod-binding
	// contracts live in agentsession/result_test.go and
	// sshgateway/agentcred/result_test.go, its storage contract in
	// agentsessions/outputschema_test.go.
	if recv == reflect.TypeFor[*agentsessions.Service]() && m.Name == "SubmitResult" {
		return false
	}
	// The in-sandbox spawn verbs (ADR102 D9) are gateway-only entries too: the
	// :8091 spawn handler's signed envelope names the verified parent session
	// and Pod. SpawnSession then creates the child through Service.Create as the
	// member the parent's turn works for, so can_create and can_operate are checked there
	// (agentsessions/spawn_pg_test.go); ReadChildSession is limited to the
	// verified session's descendants. Envelope, replay and Pod-binding contracts
	// live in agentsession/spawn_test.go and sshgateway/agentcred/spawn_test.go.
	// The coordinator verbs (w9/m346) are the same kind: MessageChildSession,
	// CancelChildSession and WaitChildSessions are limited to the verified
	// session's descendants and then call Steer, Cancel and Wait as the
	// member the parent's turn works for, which authorize there.
	coordinator := m.Name == "MessageChildSession" || m.Name == "CancelChildSession" || m.Name == "WaitChildSessions"
	if recv == reflect.TypeFor[*agentsessions.Service]() && (m.Name == "SpawnSession" || m.Name == "ReadChildSession" || coordinator) {
		return false
	}
	if !declaredMethodsOn(recv)[m.Name] {
		return false
	}
	mt := m.Func.Type()
	if mt.NumIn() < 2 || mt.In(1) != reflect.TypeFor[context.Context]() {
		return false
	}
	return mt.NumOut() > 0 && mt.Out(mt.NumOut()-1) == reflect.TypeFor[error]()
}

// callMethod invokes a swept verb with args built one per parameter. A variadic
// verb's last argument is the whole (zero) slice, which reflect.Call rejects, so it
// goes through CallSlice — the zero slice means "no options", i.e. the verb's
// default behaviour.
func callMethod(m reflect.Method, args []reflect.Value) []reflect.Value {
	if m.Func.Type().IsVariadic() {
		return m.Func.CallSlice(args)
	}
	return m.Func.Call(args)
}

// callVerb invokes m on cv with ctx plus zero-valued remaining args (e.g.
// FollowLogs' emit callback becomes a no-op func), returning its error result.
// Verbs that authorize a named non-workspace OpenFGA object ("agent_session:<id>",
// "organization:<id>") receive a placeholder ID ("sweep-id") in their object-ID
// slot so validFGAObject does not short-circuit them before the checker runs
// (w34-routine/022).
func callVerb(cv reflect.Value, m reflect.Method, ctx context.Context) error {
	mt := m.Func.Type()
	args := []reflect.Value{cv, reflect.ValueOf(ctx)}
	namedObjectVerb := cv.Type() == reflect.TypeFor[*agentsessions.Service]() ||
		strings.Contains(m.Name, "Org") || m.Name == "EnforcedLoginCheck"
	idArg := 2
	if cv.Type() == reflect.TypeFor[*members.Service]() && m.Name == "OrgUserAuthStatus" {
		idArg = 3
	}
	for a := 2; a < mt.NumIn(); a++ {
		at := mt.In(a)
		switch {
		case at.Kind() == reflect.Func:
			args = append(args, reflect.MakeFunc(at, func(_ []reflect.Value) []reflect.Value {
				outs := make([]reflect.Value, at.NumOut())
				for o := range outs {
					outs[o] = reflect.Zero(at.Out(o))
				}
				return outs
			}))
		case namedObjectVerb && a == idArg && at == reflect.TypeFor[string]():
			args = append(args, reflect.ValueOf("sweep-id"))
		case namedObjectVerb && a == idArg && at.Kind() == reflect.Struct:
			v := reflect.New(at).Elem()
			if f := v.FieldByName("SessionID"); f.IsValid() && f.CanSet() && f.Type() == reflect.TypeFor[string]() {
				f.SetString("sweep-id")
			}
			args = append(args, v)
		default:
			args = append(args, reflect.Zero(at))
		}
	}
	out := callMethod(m, args)
	err, _ := out[len(out)-1].Interface().(error)
	return err
}

// sweepEveryVerb walks every service's verb methods (isVerbMethod) and calls
// fn once per verb with the zero-valued call's error result.
func sweepEveryVerb(t *testing.T, ctx context.Context, services []any, fn func(serviceName, method string, err error)) int {
	t.Helper()
	swept := 0
	for _, svc := range services {
		cv := reflect.ValueOf(svc)
		ct := cv.Type()
		for i := 0; i < ct.NumMethod(); i++ {
			m := ct.Method(i)
			if !isVerbMethod(ct, m) {
				continue
			}
			swept++
			fn(ct.Elem().Name(), m.Name, callVerb(cv, m, ctx))
		}
	}
	return swept
}

// wantSweptVerbs is the pinned exact verb count every reflection sweep below
// checks its walk against — shared so the sweeps' thresholds can't drift
// apart (w4/087). Bump deliberately in the same commit that adds or removes a
// verb; a loose floor would absorb silent filter regressions.
const wantSweptVerbs = 591 // router Available + Overview + AccessKey + Create + Update + Delete removed with the Router beta; before them 597: documents List + DownloadURL + Download, the documents bex offers (w4/m1211); before them 594: envgroups HoldEnvGroup + ReleaseEnvGroups, a Blueprint sync's hold on a group it links (w36/065); before them 592: envgroups UnlinkEnvGroup, a Blueprint link taken back when the release it was made for is not stamped (w36/062); before it 591: sandbox ResolveSSH + HoldSSH + CreateShellSession, an SSH login's and the drawer Shell's gate, hold and ticket (w8-routine/m991); before them 588: billing RemovePaymentMethod, Render's Remove Card (w10/m1209); before it 587: workspaces WorkspacePlans, GraphQL workspacePlans: the plan pages' catalog read from the enforcing tables (rt-normalize-abstractions); before it 586: workspaces SetEmail, a workspace's own email (w39/m6); before it 585: notifications RevokeDeviceSession, sign-out ends a phone's push in every workspace (w5/m1156); before it 584: router AccessKey, one router key read in full on its own; before it 583: apikeys ListAccountAPIKeys, the account key inventory, exported so its reads are listed as reads (w34-routine/229); before it 582: apps RepoEmpty, GraphQL Service.isGithubRepoEmpty, Render's server.isGithubRepoEmpty (w4/m995); before it 581: sandbox DeleteSharedFilesystem, Render's delete-shared-filesystem (w8-routine/m986); before it 580: members InviteMany + InviteManyToOrganization, several emails in one invite request (w10/m1105); before them 578: members ListReceivedInvites and ListReceivedOrganizationInvites, the caller's own invites (w10/m1104); before it 576: sandbox LogScopes, multi-group sandbox log partition with per-group authorization (w36/m1047); before it 575: sandbox LogGroupWorkspace, sandbox group log workspace authorization without listing members (w36/009); before it 574: sandbox GroupDeletionSummary, Render's SandboxGroupDeletionSummary behind a group's delete confirmation (w6/281); before it 573: notifications StartSlackConnect + DisconnectSlack, Render's Connect Slack (w6/m1034); before them 571: metricsstream Get + Put + Delete, Render's metrics stream (w6/m1003); before them 568: logstreams GetOwner + PutOwner + DeleteOwner + ListResources + GetResource + PutResource + DeleteResource + Eligibility, Render's log stream settings (w6/m1002); before them 560: projects ProjectRegions removed with the observability views' Region picker (w10/m1021); before it 561: apps Owner + CustomDomainCountsByService, Render's owner(ownerId) with its customDomainCreateEligibility and customDomainCountsByService (w4/m967); before them 559: deploys LinkServices, Render's link-services-to-build-source (w2/m914); before it 558: events ListDatabase, GraphQL databaseEvents, Render's read of a Postgres's events for its Metrics charts (w37/m969); before it 557: sandbox ListPorts + GetPort + ExposePort + HidePort, Render's sandbox ports (w22/m939); before them 553: projects Create removed with the empty-project create path (w35/m915); before it 554: sandbox CreateSharedFilesystem + ListSharedFilesystems, Render's shared-filesystem create and list (w6/m888); before them 552: registry credential replacement (w7/m873); before it 549:  github BranchesNamed, Render's branchesNamed: which of the names a form asks about are branches (w2/m863); before it 548: apps RepoCommits + RepoCommit, Render's Deploy a specific commit picker: the branch's latest commits and a lookup (w2/m861); before them 546: postgres + keyvalue RepairProjectID (w31/481) and envgroups PreflightEnvironmentMove (w31/498) (w2/m810); before them 543: workspaces SetOrganizationLoginMethods + EnforcedLoginCheck, GraphQL updateOrgAllowedLoginMethods and enforcedLoginCheck, Render's org allowed login methods and who requiring them would affect (w1/m792); before them 541: projects ProjectRegions, GraphQL projectRegions, the Region picker of a project's observability views (w8/427); before it 540: apps ServiceRegions, the region each service of a project or environment logs and metrics scope reads back (w8/426); before it 539: sandbox LogScope, a sandbox group's log read resolved as its sandboxes' execution history (w1/m757); before it 538: sandbox StopExecution, Render's stop-sandbox-execution: a running command stopped without terminating its sandbox (w3/m749); before it 537: appearance GetSession, GraphQL session, whether the caller signed in with Google before Workspace Settings offers to require it (w1/m755); before it 536: envgroups GroupEnvValue, a Blueprint envVarKey copy of a group value a linked service runs with (w4/m742); before it 535: workspaces PlanChangeEffects, GraphQL workspacePlanChangeEffects, the downgrade confirmation's list of what the plan change does to this workspace (w3/165); before it 534: workspaces FirstServiceCreationCompleted, whether the workspace ever created a resource (w1/m686); before it 533: apps BlueprintNameExists, GraphQL blueprintNameExists, Settings live Blueprint-name uniqueness check (w3/140); before it 532: workspaces PlanChangeBlockers, GraphQL workspacePlanChangeBlockers, the plan page's Plan selection errors (w3/m708); before it 531: apps GetBlueprintSync, a Blueprint sync's own page (w3/m678); before it 530: postgres AcknowledgeUpgrade + DatabaseExtensions, the guided version-upgrade page (w3/m676); before them 528: registrycreds IsDeployableImage, GraphQL isDeployableImage, the image check before create (w1/m673); before it 527: apps ListInstanceDeploys, GraphQL serviceInstances with each instance's deploy and status (w1/m661); before it 526: sandbox ListGroupSandboxes + GroupRunningCount + GroupRuns + GetDetailed + ListEvents + SearchSnapshots + GetSnapshotByID + ListImageSources, a sandbox group's dashboard pages (w1/m658); before them 518: apikeys ProvisionOrganizationAuditLogToken + ListOrganizationAPITokens + RevokeOrganizationAPIToken and members OrgUserAuthStatus, an org's audit-log keys and a member's login status (w1/m657); before them 514: avatars PresignedUpload + DeleteAvatar, an account's or a workspace's avatar (w1/m648); before them 512: workspaces NonCompliantMembers + SendTwoFactorReminders, who does not meet an enforced login requirement and the 2FA reminders (w1/m647); before them 510: deploys RollbackComparison, the live and target releases' configuration behind the Confirm Rollback page (w1/m646); before it 509: billing BillingInfo + SetBillingInfo, the company name, address and tax ID every invoice carries (w6/m628); before them 507: workspaces BillingEmail + SetBillingEmail, a Pro or higher workspace's own billing email (w6/m627); before them 505: agentsessions CreateShellSession, the session page's Terminal ticket, which starts a closed sandbox as the caller (w10/m615); before it 504: sandbox SetGroupEnvironment, a group's GraphQL and MCP move through Render's environment-resources verb (w22/m603); before it 503: agentsessions UpdateSession, a workspace admin's change of a session's gh binding after create (w10/m599); before it 502: projects ProjectScopeResources, Render's project/environment-scoped logs and metrics reads (w4/m596); before it 501: envgroups ActionCapabilities, GraphQL envGroupActions, the group verbs a protected environment keeps to Admins (w4/m594); before it 500: metrics PathFilterSuggestions, Loki-backed path-filter suggestions for REST /v1/metrics/filters/path and GraphQL metricsPathFilterSuggestions (w34/m587); before it 499: postgres + keyvalue Ungroup, the datastore half of Render's remove-from-environment, which ungroups (w4/714); before them 497: apps PostgresAdminApps + DeployPostgresAdminApp, a database's admin apps (w4/m551); before them 495: sandbox ListGroupCredentials + GetGroupCredential + CreateGroupCredential + UpdateGroupCredential + DeleteGroupCredential + ListGroupCredentialVersions + RestoreGroupCredential, Render's sandbox group credentials (w2/m532); before them 488: appearance Get + GetUser + Update + UpdateUser, an account's Dashboard and Log Explorer themes (w3/m531); before them 484: projects CreateSavedSearch + UpdateSavedSearch + DuplicateSavedSearch + DeleteSavedSearch, managing a project's observability views (w3/m507); before them 480: projects SavedSearches + SavedSearch + ProjectLogResources, a project's observability views (w3/m505); before them 477: apikeys UpdateAPIKeyPermissions + PermissionCatalog, Render's scoped keys (w9/m496); before them 475: apps SetPreviewNotificationsEnabled, the rest of Render's service notification override (w9/112); before it 474: workspaces LoginRequirementImpact + OrganizationLoginRequirementImpact, who turning a login requirement on would block (w7/m471); before them 472: members PreviewOrganizationInvite + AcceptOrganizationInvite, an org invite redeemed by its emailed link (w7/083); before them 470: workspaces SetOrganizationRequireTwoFactor + SetOrganizationRequireGoogleLogin (w7/m466); before them 468: workspaces SetRequireGoogleLogin (w7/m465); before it 467: workspaces ListOrganizations + GetOrganization + CreateOrganizationWorkspace + SetWorkspacePrivacy + RenameOrganization, members ListOrganizationMembers + InviteToOrganization + ListOrganizationInvites + RevokeOrganizationInvite + ChangeOrganizationRole + RemoveFromOrganization + JoinWorkspace + JoinWorkspaceAsAdmin, audit ListOrganization, Render's organizations (w7/m464); before them 453: sandbox CreateSnapshot + GetSnapshot + ListSnapshots + DeleteSnapshot, Render's sandbox snapshots (w32/m285); before them 449: metrics MetricsRetention, the window the dashboard bounds its metrics range by (w7/m427); before it 448: agentsessions RepoEnvironmentBuilds + RepoEnvironmentBuild + BuildRepoEnvironment (ADR111, w9/m407); before them 445: agentsessions QueuedMessages + EditQueuedMessage + DeleteQueuedMessage + MoveQueuedMessage + Interrupt (ADR047 D12, w22/m403); before them 440: workspaces SetOverlappingDeployPolicy (w4/653); before it 439: logs LogRetention, the window the dashboard bounds its log range by (w9/m389); before it 438: workspaces SetRequireTwoFactor (w22/m402); before it 437: workspaces SetIPAllowList + postgres and keyvalue SetWorkspaceIPAllowList (w9/m388); before them 434: agentsessions RepoEnvironments + SetRepoEnvironment + DeleteRepoEnvironment (ADR109, w9/m387); before them 431: sandbox DeleteImage, Render's delete-sandbox-build (w3/m367); before it 430: jobs CreateEphemeralShell, a named refusal (w8/304); before it 429: sandbox SetDefaultGroup + DeleteGroup (w2/m359); before them 427: sandbox ImportImage + GetImage + ListImages (w2/m358); before them 424: workspaces PipelineSettings + SetPipelineSpendLimit (w6/m309); before them 422: sandbox CreateGroup + ListGroups + GetGroup + UpdateGroup (w22/m311); before them 418: agentsessions ReplaceTags (w7/m296 t003); before it 417: sandbox ListExecutions + GetExecution (w32/m298); before them 415: agentsessions Tree (ADR102 D8, w21/m279 t005); before it 414: agentsessions AgentSkillVersions + AgentSkillVersion (ADR099, w21/m280 t003); before them 412: agentsessions RunAgentAutomationNow + AgentAutomationRuns (ADR101, w21/m278 t005); before them 410: agentsessions AgentAutomations + AgentAutomation + CreateAgentAutomation + UpdateAgentAutomation + DeleteAgentAutomation + PauseAgentAutomation + ResumeAgentAutomation + TakeOverAgentAutomation (ADR101, w21/m278 t004); before them 402: agentsessions AgentSkills + AgentSkill + CreateAgentSkill + UpdateAgentSkill + DeleteAgentSkill (ADR099, w9/m175); before them 397: agentsessions AgentSecrets + SetAgentSecret + DeleteAgentSecret (ADR098, w9/m174); before them 394: agentsessions ModelCost (ADR091 D6, w10/m14 t013); before it 393: keyvalue EnableInternalAuth (w5/m268); before it 392: workspaces UpdateMember + RemoveMember (w5/m267); before them 390: notifications GetOwnerSettings + UpdateOwnerSettings (w3/m271); before them 388: postgres CreateCredential + DeleteCredential (w5/m265); before them 386: postgres SetParameterOverrides removed with parameterOverrides (w2/066); before that 387: deploys TriggerBuild, ListBuilds, GetBuild (w2/m254 t006); before them 384: apps LinkBuildSource (w2/m254 t005); before it 383: apps CreateBuildSource, GetBuildSource, ListBuildSources, UpdateBuildSource, DeleteBuildSource (w2/m254 t003); before them 378: apps PlannedSync (w2/m256 t012); before it 377: agentsessions AttachmentInline (ADR095 MCP reads, w9/m171); before it 376: apps CreatePlannedBlueprint + PlanBlueprint + ApproveBlueprint (w2/m256); before them 373: agentsessions UploadAttachment, GetAttachment, AttachmentURL, ListAttachments, DeleteAttachment (ADR095, w9/m168); before them 368: agentsessions Wait (w21/m258); before it 367: agentsessions ToolOutput (w10/m18); before it 366: agentsessions Environment + UpdateEnvironment (w10/m17); before them 364: deploys.TriggerManual (w4/413); before that: agentsessions Pin + Unpin removed with agent-session hibernation (w10/m15); before that 365: postgres + keyvalue SetEnvironmentIsolation (w8/m136); before them secrets.ListSecretFilesWithContentPage (w8/182); before it environments.ChangeResources + DeleteIfEmpty and projects.DeleteIfEmpty (w8/188); before them apps.DiskSnapshotHealth: are nightly disk snapshots happening (w6/m152)

func assertSweptVerbCount(t *testing.T, swept int) {
	t.Helper()
	if swept != wantSweptVerbs {
		t.Fatalf("swept %d verbs, want exactly %d — a verb was added or removed; update wantSweptVerbs",
			swept, wantSweptVerbs)
	}
}

// sweepVerbPairs walks two parallel service inventories (same types, same
// method order — sweepableServices called twice, once per core.Base) verb by
// verb, calling each verb on BOTH before moving to the next and handing fn
// both outcomes — the seam TestAuditCoversEveryWriteVerbExactlyOnce uses to
// compare an allow-all run against a deny-all run of the exact same call.
//
// This deliberately does NOT build on sweepEveryVerb by running it twice
// (once per inventory): TestAuditCoversEveryWriteVerbExactlyOnce identifies
// each verb's own event by the *delta* in cumulative sink length since the
// previous verb, which only holds if the allow and deny calls for one verb
// happen back-to-back. Two fully separate passes would front-load the entire
// deny sink's growth onto the first verb of the second pass — a real bug, not
// a style choice, so the interleaving here is load-bearing.
func sweepVerbPairs(t *testing.T, ctx context.Context, allowServices, denyServices []any, fn func(serviceName, method string, allowErr, denyErr error)) int {
	t.Helper()
	swept := 0
	for i := range allowServices {
		av, dv := reflect.ValueOf(allowServices[i]), reflect.ValueOf(denyServices[i])
		ct := av.Type()
		for j := 0; j < ct.NumMethod(); j++ {
			m := ct.Method(j)
			if !isVerbMethod(ct, m) {
				continue
			}
			swept++
			allowErr := callVerb(av, m, ctx)
			denyErr := callVerb(dv, m, ctx)
			fn(ct.Elem().Name(), m.Name, allowErr, denyErr)
		}
	}
	return swept
}

func TestAuthzGuardsEveryVerb(t *testing.T) {
	base := &core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default", Authz: &fakeChecker{allow: false}}
	// A direct session identity (round-7 F3): the durable-credential mint verbs
	// are credential-class-gated before their Authorize, and this sweep exists
	// to prove every verb's relation guard exists — see mint_class_test.go for
	// the class gate's own coverage.
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "client-1", Method: "session"})

	swept := sweepEveryVerb(t, ctx, sweepableServices(base), func(serviceName, method string, err error) {
		if !errors.Is(err, core.ErrForbidden) {
			t.Errorf("%s.%s: unguarded — returned %v, want ErrForbidden", serviceName, method, err)
		}
	})
	assertSweptVerbCount(t, swept)
}

// TestAuthzGuardsEveryVerbOnAMissingID is TestAuthzGuardsEveryVerb where the
// id a verb is given resolves to no row: a caller without access reads the
// same refusal, with one denied audit row.
func TestAuthzGuardsEveryVerbOnAMissingID(t *testing.T) {
	sink := &fakeAuditSink{}
	base := &core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default", Authz: &fakeChecker{allow: false}, Audit: sink}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "client-1", Method: "session"})

	seen := 0
	sweepEveryVerb(t, ctx, missingIDServices(base), func(serviceName, method string, err error) {
		rows := sink.events[seen:]
		seen = len(sink.events)
		if !errors.Is(err, core.ErrForbidden) {
			t.Errorf("%s.%s(missing id) = %v, want ErrForbidden", serviceName, method, err)
		}
		if len(rows) != 1 || rows[0].Outcome != core.AuditDenied {
			t.Errorf("%s.%s(missing id) audit = %+v, want one denied row", serviceName, method, rows)
		}
	})
}

// fakeAuditSink records every event handed to it (w4/m10, t004's acceptance
// bar: "unit-verifiable with a fake sink").
type fakeAuditSink struct {
	events []core.AuditEvent
}

func (f *fakeAuditSink) Record(_ context.Context, ev core.AuditEvent) error {
	f.events = append(f.events, ev)
	return nil
}

// TestAuditCoversEveryWriteVerbExactlyOnce sweeps the SAME service inventory
// TestAuthzGuardsEveryVerb does (sweepableServices — one list, so a verb that
// joins the authz sweep automatically joins this one, per t001/t004's design
// goal) once with an allow-all checker and once with a deny-all checker, each
// wired to its own fake sink, and compares event counts per verb. No
// hand-maintained "these are the write verbs" list: every relation now
// records on denial (w4/m20/t001 — writeRelations ∪ readRelations covers
// every Rel… constant, so TestAuthzGuardsEveryVerb's own ErrForbidden proof
// means the deny run must record exactly once, whichever map the verb's
// relation falls in); a write-relation verb ADDITIONALLY records on success
// (one event each outcome), a read-relation verb does not (zero on success —
// volume) — any other pattern (no denial event, more than one event per
// call, or a success event for a read verb) is the bug this test exists to
// catch.
func TestAuditCoversEveryWriteVerbExactlyOnce(t *testing.T) {
	allowSink := &fakeAuditSink{}
	allowBase := &core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default", Authz: &fakeChecker{allow: true}, Audit: allowSink}
	denySink := &fakeAuditSink{}
	denyBase := &core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default", Authz: &fakeChecker{allow: false}, Audit: denySink}
	// A direct session identity (round-7 F3): the durable-credential mint verbs
	// (apikeys/sshkeys Create) are class-gated BEFORE their Authorize, so a
	// machine-class fixture would refuse there without ever reaching — or
	// recording — the relation decision this sweep exists to count. The class
	// gate itself has dedicated coverage (mint_class_test.go).
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "client-1", Method: "session"})

	var allowSeen, denySeen, writeVerbs, readVerbs int
	swept := sweepVerbPairs(t, ctx, sweepableServices(allowBase), sweepableServices(denyBase),
		func(serviceName, method string, allowErr, denyErr error) {
			allowDelta := len(allowSink.events) - allowSeen
			denyDelta := len(denySink.events) - denySeen
			allowSeen, denySeen = len(allowSink.events), len(denySink.events)

			if denyDelta != 1 {
				t.Errorf("%s.%s: deny run recorded %d event(s), want exactly 1 — every relation records its denial now, write or read",
					serviceName, method, denyDelta)
				return
			}
			if allowDelta > 1 {
				t.Errorf("%s.%s: recorded %d success events for one call, want at most 1", serviceName, method, allowDelta)
				return
			}
			denyEv := denySink.events[len(denySink.events)-1]
			if denyEv.Outcome != core.AuditDenied {
				t.Errorf("%s.%s: deny-run event outcome = %q, want %q", serviceName, method, denyEv.Outcome, core.AuditDenied)
			}
			if !errors.Is(denyErr, core.ErrForbidden) {
				t.Errorf("%s.%s: deny run returned %v, want ErrForbidden alongside the denial event", serviceName, method, denyErr)
			}
			if allowDelta == 0 {
				readVerbs++
				return // a read-relation verb — correctly unaudited on success
			}
			writeVerbs++
			allowEv := allowSink.events[len(allowSink.events)-1]
			if allowEv.Outcome != core.AuditAllowed {
				t.Errorf("%s.%s: allow-run event outcome = %q, want %q", serviceName, method, allowEv.Outcome, core.AuditAllowed)
			}
			if allowEv.Verb == "" || allowEv.Resource == "" {
				t.Errorf("%s.%s: event has an empty Verb/Resource: %+v", serviceName, method, allowEv)
			}
			if allowEv.Caller != "client-1" {
				t.Errorf("%s.%s: event Caller = %q, want the calling identity", serviceName, method, allowEv.Caller)
			}
		})
	assertSweptVerbCount(t, swept)
	if writeVerbs == 0 {
		t.Fatal("no write verbs recorded an audit event — the hook or the sweep is broken")
	}
	if readVerbs == 0 {
		t.Fatal("no read verbs skipped the success event — the hook or the sweep is broken")
	}
	t.Logf("%d/%d swept verbs are audited write verbs, %d are audited-on-denial-only read verbs", writeVerbs, swept, readVerbs)
}

// fakeAuditKV is a minimal in-memory core.SecretKV for TestAuditNeverCarriesSecretValues.
type fakeAuditKV struct{ m map[string]map[string]string }

func (f *fakeAuditKV) Get(_ context.Context, path string) (map[string]string, error) {
	if f.m[path] == nil {
		return map[string]string{}, nil
	}
	out := make(map[string]string, len(f.m[path]))
	for k, v := range f.m[path] {
		out[k] = v
	}
	return out, nil
}
func (f *fakeAuditKV) Put(_ context.Context, path string, data map[string]string) error {
	if f.m == nil {
		f.m = map[string]map[string]string{}
	}
	f.m[path] = data
	return nil
}
func (f *fakeAuditKV) Delete(_ context.Context, path string) error    { delete(f.m, path); return nil }
func (f *fakeAuditKV) List(context.Context, string) ([]string, error) { return nil, nil }

// TestAuditNeverCarriesSecretValues proves the hygiene half of t004's
// acceptance bar directly against the highest-risk write verb: setting an env
// var. The audit hook fires from Base.Authorize, called before SetEnvVar ever
// reads its key/value arguments (internal/secrets/service.go) — a structural
// guarantee, not a scrub step — so no event field can ever contain the value.
// This test pins that guarantee so a future refactor that moved the Authorize
// call after the value was touched would be caught here.
func TestAuditNeverCarriesSecretValues(t *testing.T) {
	sink := &fakeAuditSink{}
	base := &core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default", Authz: &fakeChecker{allow: true}, Audit: sink}
	svc := &secrets.Service{Base: base, Store: &fakeAuditKV{}}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "client-1", Method: "oauth2"})

	const secretValue = "sk_live_do_not_leak_this_9f8e7d6c"
	if _, err := svc.SetEnvVar(ctx, "web", "API_KEY", secrets.EnvVarWrite{Value: secretValue}); err != nil {
		t.Fatalf("SetEnvVar: %v", err)
	}
	// The write's own row and its CreateEnvVarsEvent row, which names the key
	// and never its value (w9/m449).
	if len(sink.events) != 2 {
		t.Fatalf("got %d audit events, want exactly 2: %+v", len(sink.events), sink.events)
	}
	if keys := sink.events[1].EnvVarKeys; !slices.Equal(keys, []string{"API_KEY"}) {
		t.Fatalf("the CreateEnvVarsEvent row names %v, want [API_KEY]", keys)
	}
	for _, ev := range sink.events {
		if dump := fmt.Sprintf("%+v", ev); strings.Contains(dump, secretValue) {
			t.Fatalf("an audit event contains the secret value: %s", dump)
		}
	}
}

// w32/047: an environment or env-group write whose release builds clones with
// a token minted at the write, as a deploy trigger's build does. Both share
// one Tracker, wired to the deploy triggers' mint.
func TestEnvironmentWritesMintTheDeployTriggersCloneCredential(t *testing.T) {
	srv := NewServer(&core.Base{Client: fakeClient(), Namespace: "default"}, Deps{})
	tracker := srv.Secrets.Rollout
	if tracker == nil || tracker.CloneSecrets == nil || srv.EnvGroups.Rollout != tracker {
		t.Fatalf("secrets tracker %+v, env-group tracker %p: want one shared Tracker with the clone credential mint", tracker, srv.EnvGroups.Rollout)
	}
	if !reflect.DeepEqual(tracker.CloneSecrets, srv.Deploys.CloneSecrets) {
		t.Fatalf("tracker mint %#v, deploy triggers' %#v: want the same bridge", tracker.CloneSecrets, srv.Deploys.CloneSecrets)
	}
}

// --- Parity / wiring: every feature registers into the single roots ---

func TestSurfaceParityAndWiring(t *testing.T) {
	base := &core.Base{Client: fakeClient(sampleApp("web"), podFor("web", "web-1")), Namespace: "default",
		Clock: func() time.Time { return time.Unix(1_000_000, 0).UTC() }}
	deps := Deps{
		PodLogs:         staticLogs(map[string][]string{"web-1": {"2026-07-05T00:00:01Z hi"}}),
		ResourceMetrics: func(context.Context, string, string) ([]metrics.PodResourceUsage, error) { return nil, nil },
		APIKeys:         newFakeKeyStore(),
	}
	h, srv := serverWith(t, base, deps)

	// REST: every feature's noun answers (2xx/empty, not 404-route-missing).
	for _, path := range []string{"/v1/services", "/v1/postgres", "/v1/api-keys", "/v1/logs?resource=web", "/v1/metrics/instance-count?resource=web", "/v1/owners", "/v1/env-groups", "/v1/services/web/secret-files", "/v1/services/web/deploys", "/v1/services/web/events", "/v1/events/evt-00000000000000000000"} {
		if code := do(t, h, "GET", path, testToken, "").Code; code == 404 {
			t.Errorf("REST route %q not registered (404)", path)
		}
	}

	// GraphQL: the single schema carries every feature's fields.
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	qFields := schema.QueryType().Fields()
	for _, f := range []string{"services", "cronJobRuns", "cronJobRun", "databases", "apiKeys", "logs", "metrics", "workspaces", "envGroups", "envGroup", "envGroupVar", "envGroupSecretFile", "deploys", "serviceEvents", "serviceEvent", "workspaceMembers", "workspaceInvites"} {
		if qFields[f] == nil {
			t.Errorf("Query.%s not wired into the single schema", f)
		}
	}
	mFields := schema.MutationType().Fields()
	for _, f := range []string{"suspendService", "runCronJob", "cancelCronJobRun", "createDatabase", "createApiKey", "createWorkspace", "renameWorkspace", "changeWorkspacePlan", "deleteWorkspace", "createEnvGroup", "renameEnvGroup", "setEnvGroupVar", "deleteEnvGroupVar", "linkEnvGroup", "setSecretFile", "inviteWorkspaceMember", "changeWorkspaceMemberRole", "removeWorkspaceMember", "revokeWorkspaceInvite"} {
		if mFields[f] == nil {
			t.Errorf("Mutation.%s not wired into the single schema", f)
		}
	}

	// MCP: the single registry carries every feature's tools.
	cs := mcpSession(t, srv)
	tools, _ := cs.ListTools(context.Background(), nil)
	have := map[string]bool{}
	for _, tl := range tools.Tools {
		have[tl.Name] = true
	}
	for _, name := range []string{"list_services", "list_cron_job_runs", "get_cron_job_run", "cancel_cron_job_run", "list_logs", "list_log_label_values", "get_metrics", "create_api_key", "list_workspaces", "list_env_groups", "rename_env_group", "get_env_group_var", "set_env_group_var", "delete_env_group_var", "get_env_group_secret_file", "list_secret_files", "list_deploys", "get_deploy", "list_events", "get_service_event", "list_workspace_members", "invite_workspace_member"} {
		if !have[name] {
			t.Errorf("MCP tool %q not registered into the single registry", name)
		}
	}
}

// fakeKeyStore is the in-memory APIKeyStore for the root integration tests.
type fakeKeyStore struct {
	mu   sync.Mutex
	keys map[string]apikeys.APIKey
	n    int
}

func newFakeKeyStore() *fakeKeyStore { return &fakeKeyStore{keys: map[string]apikeys.APIKey{}} }

func (f *fakeKeyStore) Create(_ context.Context, name, createdBy string, _ core.SignIn) (apikeys.APIKey, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.n++
	k := apikeys.APIKey{ID: fmt.Sprintf("key-%d", f.n), Name: name, Secret: "s3cret", CreatedBy: createdBy}
	f.keys[k.ID] = apikeys.APIKey{ID: k.ID, Name: k.Name, CreatedBy: createdBy}
	return k, nil
}

func (f *fakeKeyStore) List(context.Context) ([]apikeys.APIKey, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]apikeys.APIKey, 0, len(f.keys))
	for _, k := range f.keys {
		out = append(out, k)
	}
	return out, nil
}

func (f *fakeKeyStore) Get(_ context.Context, id string) (apikeys.APIKey, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	key, ok := f.keys[id]
	if !ok {
		return apikeys.APIKey{}, core.ErrNotFound
	}
	return key, nil
}

func (f *fakeKeyStore) Delete(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.keys[id]; !ok {
		return core.ErrNotFound
	}
	delete(f.keys, id)
	return nil
}

func (f *fakeKeyStore) Touch(_ context.Context, id string, at time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if k, ok := f.keys[id]; ok {
		k.LastUsedAt = at.UTC().Format(time.RFC3339)
		f.keys[id] = k
	}
	return nil
}

func (f *fakeKeyStore) KeyOwner(_ context.Context, id string) (string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	k, ok := f.keys[id]
	return k.CreatedBy, ok && k.CreatedBy != ""
}

// missDiskStore returns store.ErrNotFound for every disk lookup so the
// role-ladder / negative-authz regression test exercises authorizeDisk's
// Store != nil miss path (which sweepableServices skips because Store is nil).
type missDiskStore struct{ apps.IntentStore }

func (missDiskStore) GetDisk(context.Context, string) (store.Disk, error) {
	return store.Disk{}, store.ErrNotFound
}

// TestDiskMissingIDRoleLadderAndAuthz (w35/m823): with a real disk store wired,
// denied and under-privileged callers probing nonexistent dsk-... IDs receive
// 403 ErrForbidden before 404 across every authorizeDisk-backed verb.
func TestDiskMissingIDRoleLadderAndAuthz(t *testing.T) {
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-1", Method: "session", Human: true})
	const missingID = "dsk-00000000000000000000"
	name := "renamed"
	verbs := []struct {
		name     string
		relation string
		call     func(*apps.Service) error
	}{
		{"GetDisk", core.RelCanView, func(s *apps.Service) error { _, err := s.GetDisk(ctx, missingID); return err }},
		{"UpdateDisk", core.RelCanCreate, func(s *apps.Service) error { _, err := s.UpdateDisk(ctx, missingID, &name, nil, nil); return err }},
		{"DeleteDisk", core.RelCanCreate, func(s *apps.Service) error { _, err := s.DeleteDisk(ctx, missingID); return err }},
		{"ListDiskSnapshots", core.RelCanView, func(s *apps.Service) error { _, err := s.ListDiskSnapshots(ctx, missingID); return err }},
		{"DiskSnapshotHealth", core.RelCanView, func(s *apps.Service) error { _, err := s.DiskSnapshotHealth(ctx, missingID); return err }},
		{"RestoreDiskSnapshot", core.RelCanCreate, func(s *apps.Service) error { _, err := s.RestoreDiskSnapshot(ctx, missingID, "key", ""); return err }},
	}
	for _, tc := range []struct {
		role   string
		grants map[string]bool
	}{
		{"denied", map[string]bool{}},
		{"viewer", roleGrants["viewer"]},
		{"contributor", roleGrants["contributor"]},
		{"billing", roleGrants["billing"]},
	} {
		t.Run(tc.role, func(t *testing.T) {
			chk := &recordingChecker{decide: func(rel string) bool { return tc.grants[rel] }}
			base := &core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default", Authz: chk}
			svc := &apps.Service{Base: base, Store: missDiskStore{}}
			for _, v := range verbs {
				err := v.call(svc)
				wantDeny := !tc.grants[v.relation]
				if wantDeny && !errors.Is(err, core.ErrForbidden) {
					t.Errorf("%s/%s(missing) = %v, want ErrForbidden", tc.role, v.name, err)
				}
				if !wantDeny && !errors.Is(err, core.ErrNotFound) {
					t.Errorf("%s/%s(missing) = %v, want ErrNotFound", tc.role, v.name, err)
				}
			}
		})
	}
}
