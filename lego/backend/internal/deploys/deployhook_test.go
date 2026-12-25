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

package deploys

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"k8s.io/apimachinery/pkg/api/equality"
	"k8s.io/apimachinery/pkg/util/validation"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

type staleDeployHookChecker struct {
	freshCalls int
}

func deployHookTokenFromURL(t *testing.T, raw string) string {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u.Query().Get("key")
}

func (*staleDeployHookChecker) Check(context.Context, string, string, string) (bool, error) {
	return true, nil
}

func (c *staleDeployHookChecker) CheckFresh(context.Context, string, string, string) (bool, error) {
	c.freshCalls++
	return false, nil
}

func TestDeployHookRevealAndRotationFailClosedOnFreshRevocation(t *testing.T) {
	for _, tc := range []struct {
		name string
		call func(*Service, context.Context) error
	}{
		{name: "reveal", call: func(s *Service, ctx context.Context) error { _, err := s.GetDeployHook(ctx, "web"); return err }},
		{name: "rotate", call: func(s *Service, ctx context.Context) error { _, err := s.RegenerateDeployHook(ctx, "web"); return err }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, cl := newService(newFakeStore(), sampleApp("web", "srv-1"))
			checker := &staleDeployHookChecker{}
			svc.Authz = checker
			// Method "session" so the round-7 F3 credential-class gate (which now
			// fronts both verbs) passes and this test still exercises what it is
			// about: the FRESH relation re-check. TestDeployHookVerbsRequireMintCredentialClass
			// covers the class seam itself.
			ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "revoked", Method: "session"})
			if err := tc.call(svc, ctx); !errors.Is(err, core.ErrForbidden) {
				t.Fatalf("call error = %v, want ErrForbidden", err)
			}
			if checker.freshCalls != 1 {
				t.Fatalf("fresh checks = %d, want 1", checker.freshCalls)
			}
			var app appv1alpha1.App
			if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "web"}, &app); err != nil {
				t.Fatal(err)
			}
			if app.Annotations[DeployHookTokenAnnotation] != "" {
				t.Fatal("freshly revoked caller wrote a deploy-hook token")
			}
		})
	}
}

func TestDeployHookTokenIsStableOpaqueAndRotatable(t *testing.T) {
	svc, cl := newService(newFakeStore(), sampleApp("web", "srv-1"))
	svc.DeployHookBaseURL = "https://api.bex.co/"

	first, err := svc.GetDeployHook(context.Background(), "web")
	if err != nil {
		t.Fatalf("GetDeployHook: %v", err)
	}
	second, err := svc.GetDeployHook(context.Background(), "web")
	if err != nil {
		t.Fatalf("GetDeployHook again: %v", err)
	}
	if first.URL != second.URL {
		t.Fatalf("lazy read changed stable URL: %q != %q", first.URL, second.URL)
	}
	token := deployHookTokenFromURL(t, first.URL)
	if !validDeployHookToken(token) {
		t.Fatalf("token is not a 256-bit deploy-hook credential: %q", token)
	}
	var app appv1alpha1.App
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "web"}, &app); err != nil {
		t.Fatal(err)
	}
	if app.Annotations[DeployHookTokenAnnotation] != token {
		t.Fatalf("App annotation token = %q, want URL token", app.Annotations[DeployHookTokenAnnotation])
	}
	if got, want := app.Labels[DeployHookTokenDigestLabel], deployHookTokenDigest(token); got != want {
		t.Fatalf("App token digest label = %q, want %q", got, want)
	}

	rotated, err := svc.RegenerateDeployHook(context.Background(), "web")
	if err != nil {
		t.Fatalf("RegenerateDeployHook: %v", err)
	}
	if rotated.URL == first.URL {
		t.Fatal("rotation returned the old URL")
	}
	if _, err := svc.appForDeployHookToken(context.Background(), token); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("old token after rotation = %v, want ErrNotFound", err)
	}
	newToken := deployHookTokenFromURL(t, rotated.URL)
	if _, err := svc.appForDeployHookToken(context.Background(), newToken); err != nil {
		t.Fatalf("new token after rotation: %v", err)
	}
}

// The hook's route finds a token by its digest label alone, so a token whose
// label is missing resolves to nothing until its service's hook is read, which
// writes the label and nothing else: the operator pins that this write rolls
// no running service (lego/operator's inPlaceWrites, w10/m1180).
func TestReadingADeployHookIndexesATokenWithNoDigest(t *testing.T) {
	token, err := newDeployHookToken()
	if err != nil {
		t.Fatal(err)
	}
	a := sampleApp("web", "srv-1")
	a.Annotations = map[string]string{DeployHookTokenAnnotation: token}
	was := a.DeepCopy()
	svc, cl := newService(newFakeStore(), a)

	if _, err := svc.appForDeployHookToken(context.Background(), token); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("lookup of a token with no digest = %v, want ErrNotFound", err)
	}
	hook, err := svc.GetDeployHook(context.Background(), "web")
	if err != nil || deployHookTokenFromURL(t, hook.URL) != token {
		t.Fatalf("GetDeployHook = %q, %v, want the stored token's URL", hook.URL, err)
	}
	if _, err := svc.appForDeployHookToken(context.Background(), token); err != nil {
		t.Fatalf("lookup after the hook was read: %v", err)
	}

	var got appv1alpha1.App
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "web"}, &got); err != nil {
		t.Fatal(err)
	}
	labels := maps.Clone(got.Labels)
	delete(labels, DeployHookTokenDigestLabel)
	if !maps.Equal(labels, was.Labels) || !maps.Equal(got.Annotations, was.Annotations) || !equality.Semantic.DeepEqual(got.Spec, was.Spec) {
		t.Errorf("reading the hook wrote more than the digest label: %+v -> %+v", was.ObjectMeta, got.ObjectMeta)
	}
}

func TestDeployHookTokenDigestIsKubernetesLabelSafe(t *testing.T) {
	token := deployHookTokenPrefix + strings.Repeat("A", 43)
	digest := deployHookTokenDigest(token)
	if len(digest) != 52 {
		t.Fatalf("digest length = %d, want full SHA-256 base32 length 52", len(digest))
	}
	if problems := validation.IsValidLabelValue(digest); len(problems) != 0 {
		t.Fatalf("digest %q is not a Kubernetes label value: %v", digest, problems)
	}
}

func TestDeployHookHandlerTriggersGETAndPOSTWithoutAuth(t *testing.T) {
	ds := newFakeStore()
	svc, cl := newService(ds, repoApp("web", "srv-1", "main"))
	svc.DeployHookLimiter = NewDeployHookRateLimiter(6000, 10)
	hook, err := svc.GetDeployHook(context.Background(), "web")
	if err != nil {
		t.Fatal(err)
	}
	token := deployHookTokenFromURL(t, hook.URL)
	h := svc.DeployHookHandler()

	for _, method := range []string{http.MethodGet, http.MethodPost} {
		r := httptest.NewRequest(method, "/v1/deploy-hooks?key="+url.QueryEscape(token)+"&ref=deadbeef", nil)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusOK {
			t.Fatalf("%s trigger: code=%d body=%s", method, w.Code, w.Body.String())
		}
		if got := w.Header().Get("Cache-Control"); got != "no-store" {
			t.Errorf("%s trigger Cache-Control = %q, want no-store", method, got)
		}
		var body struct {
			Deploy struct {
				ID string `json:"id"`
			} `json:"deploy"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body.Deploy.ID == "" {
			t.Fatalf("%s response = %s (err %v)", method, w.Body.String(), err)
		}
		// Settle it, so the next call starts a deploy rather than waiting.
		if _, err := ds.CloseDeploy(context.Background(), body.Deploy.ID, store.DeployLive, ""); err != nil {
			t.Fatal(err)
		}
	}
	app := getApp(t, cl, "web")
	if app.Spec.RestartedAt == "" || app.Spec.BuildCommit != "deadbeef" {
		t.Fatalf("hook did not reuse trigger path: %+v", app.Spec)
	}
	list, err := ds.ListDeploys(context.Background(), "srv-1", store.DeployFilter{})
	if err != nil || len(list) != 2 {
		t.Fatalf("hook deploy rows = %+v (err %v)", list, err)
	}
	for _, d := range list {
		if d.Trigger != store.TriggerDeployHook {
			t.Errorf("deploy trigger = %q, want %q", d.Trigger, store.TriggerDeployHook)
		}
	}
}

// Render's deploy hook under the Wait overlap policy (render.com/docs/deploy-hooks):
// 200 with the new deploy's id when "The deploy has started", 202 with no
// deploy id when "A different deploy is already in progress for this service.
// Render will start a new deploy after the current one completes" (w4/635).
// Later calls coalesce into the one pending deploy.
func TestDeployHookAnswers202WithNoIDWhenItsDeployWaits(t *testing.T) {
	ds := newFakeStore()
	svc := &Service{Base: &core.Base{Client: generationBumpingClient(sampleApp("web", "srv-1")), Namespace: "default", Clock: time.Now}, Store: ds}
	svc.DeployHookLimiter = NewDeployHookRateLimiter(6000, 10)
	hook, err := svc.GetDeployHook(context.Background(), "web")
	if err != nil {
		t.Fatal(err)
	}
	h := svc.DeployHookHandler()
	call := func() *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/v1/deploy-hooks?key="+url.QueryEscape(deployHookTokenFromURL(t, hook.URL)), nil))
		return w
	}

	first := call()
	var started struct {
		Deploy struct {
			ID string `json:"id"`
		} `json:"deploy"`
	}
	if first.Code != http.StatusOK || json.Unmarshal(first.Body.Bytes(), &started) != nil || started.Deploy.ID == "" {
		t.Fatalf("first call: code=%d body=%s, want 200 with the started deploy's id", first.Code, first.Body.String())
	}
	for i := range 2 {
		w := call()
		if w.Code != http.StatusAccepted {
			t.Fatalf("call %d behind a deploy in progress: code=%d body=%s, want 202", i+2, w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), "dep-") {
			t.Fatalf("call %d: 202 body %q carries a deploy id", i+2, w.Body.String())
		}
	}

	list, err := ds.ListDeploys(context.Background(), "srv-1", store.DeployFilter{})
	if err != nil {
		t.Fatal(err)
	}
	statuses := map[string]int{}
	for _, d := range list {
		statuses[d.Status]++
		if d.ID == started.Deploy.ID && d.Status == store.DeployCanceled {
			t.Fatalf("the deploy in progress was canceled: %+v", d)
		}
	}
	if statuses[store.DeployQueued] != 1 || statuses[store.DeployCanceled] != 1 || len(list) != 3 {
		t.Fatalf("deploy rows = %+v, want the one in progress, one queued and one replaced", list)
	}
}

// Render: `key` is "Required. If it's missing, the response is 401. If it's
// invalid, the response is 404" (render.com/docs/deploy-hooks, w4/689). A
// rotated key is an invalid one, and a path other than the hook's is a 404
// whatever its key.
func TestDeployHookKeyStatusesMatchRender(t *testing.T) {
	svc, _ := newService(newFakeStore(), sampleApp("web", "srv-1"))
	svc.DeployHookLimiter = NewDeployHookRateLimiter(6000, 100)
	old, err := svc.GetDeployHook(context.Background(), "web")
	if err != nil {
		t.Fatal(err)
	}
	hook, err := svc.RegenerateDeployHook(context.Background(), "web")
	if err != nil {
		t.Fatal(err)
	}
	h := svc.DeployHookHandler()
	for _, tc := range []struct {
		name, target string
		want         int
		wantID       string
	}{
		{"missing", "/v1/deploy-hooks", http.StatusUnauthorized, "unauthorized"},
		{"empty", "/v1/deploy-hooks?key=", http.StatusUnauthorized, "unauthorized"},
		{"missing with ref", "/v1/deploy-hooks?ref=deadbeef", http.StatusUnauthorized, "unauthorized"},
		{"malformed", "/v1/deploy-hooks?key=not-a-token", http.StatusNotFound, "not_found"},
		{"unknown", "/v1/deploy-hooks?key=dhk-" + strings.Repeat("a", 43), http.StatusNotFound, "not_found"},
		{"rotated", old.URL, http.StatusNotFound, "not_found"},
		{"other path", "/v1/deploy-hooks/not-even-close", http.StatusNotFound, "not_found"},
		{"valid", hook.URL, http.StatusOK, ""},
	} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest(method, tc.target, nil))
			if w.Code != tc.want {
				t.Errorf("%s %s: code=%d body=%s, want %d", method, tc.name, w.Code, w.Body.String(), tc.want)
				continue
			}
			if got := w.Header().Get("Cache-Control"); got != "no-store" {
				t.Errorf("%s %s: Cache-Control = %q, want no-store", method, tc.name, got)
			}
			if got := w.Header().Get("Referrer-Policy"); got != "no-referrer" {
				t.Errorf("%s %s: Referrer-Policy = %q, want no-referrer", method, tc.name, got)
			}
			if tc.wantID == "" {
				continue
			}
			var body map[string]any
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatalf("%s %s: body not JSON: %v (%s)", method, tc.name, err, w.Body.String())
			}
			if body["id"] != tc.wantID || body["message"] == "" || body["message"] == nil {
				t.Errorf("%s %s: body = %v, want id %q and a message", method, tc.name, body, tc.wantID)
			}
		}
	}
}

// A keyless call is refused before the limiter, so callers with no key never
// share one bucket and see 429 where Render answers 401.
func TestDeployHookMissingKeyIsNotRateLimited(t *testing.T) {
	svc, _ := newService(newFakeStore(), sampleApp("web", "srv-1"))
	svc.DeployHookLimiter = NewDeployHookRateLimiter(0.01, 1)
	h := svc.DeployHookHandler()
	for i := range 3 {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/v1/deploy-hooks", nil))
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("call %d: code=%d body=%s, want 401", i, w.Code, w.Body.String())
		}
	}
}

func TestDeployHookCredentialNeverOccupiesRequestPath(t *testing.T) {
	svc, _ := newService(newFakeStore(), sampleApp("web", "srv-1"))
	hook, err := svc.GetDeployHook(context.Background(), "web")
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(hook.URL)
	if err != nil {
		t.Fatal(err)
	}
	token := u.Query().Get("key")
	if token == "" || strings.Contains(u.Path, token) || u.Path != "/deploy/srv-1" {
		t.Fatalf("deploy hook URL retains credential in request path: %q", hook.URL)
	}
}

// TestDeployHookHandlerMethodNotAllowedSpeaksTheOneErrorDialect pins w9/m38:
// the 405 rejection is JSON with Content-Type application/json and Render's
// `message` key, not a text/plain bare-`{"error"}` body.
func TestDeployHookHandlerMethodNotAllowedSpeaksTheOneErrorDialect(t *testing.T) {
	svc, _ := newService(newFakeStore(), sampleApp("web", "srv-1"))
	h := svc.DeployHookHandler()

	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/v1/deploy-hooks?key=whatever", nil))
	if w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("code = %d, want 405; body=%s", w.Code, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	if allow := w.Header().Get("Allow"); allow != "GET, POST" {
		t.Errorf("Allow = %q, want %q", allow, "GET, POST")
	}
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("body not JSON: %v (%s)", err, w.Body.String())
	}
	if body["message"] != "method not allowed" {
		t.Errorf("message = %v, want %q", body["message"], "method not allowed")
	}
}

func TestDeployHookHandlerHasIndependentPerTokenRateLimit(t *testing.T) {
	svc, _ := newService(newFakeStore(), sampleApp("web", "srv-1"))
	svc.DeployHookLimiter = NewDeployHookRateLimiter(0.01, 1)
	hook, err := svc.GetDeployHook(context.Background(), "web")
	if err != nil {
		t.Fatal(err)
	}
	h := svc.DeployHookHandler()

	first := httptest.NewRecorder()
	h.ServeHTTP(first, httptest.NewRequest(http.MethodPost, hook.URL, nil))
	if first.Code != http.StatusOK {
		t.Fatalf("first trigger = %d, want 200", first.Code)
	}
	second := httptest.NewRecorder()
	h.ServeHTTP(second, httptest.NewRequest(http.MethodPost, hook.URL, nil))
	if second.Code != http.StatusTooManyRequests || second.Header().Get("Retry-After") == "" {
		t.Fatalf("second trigger = %d Retry-After=%q body=%s, want 429", second.Code, second.Header().Get("Retry-After"), second.Body.String())
	}
}

// TestDeployHookRateLimiterLocalModeIsPerInstance verifies the DB-free
// in-process mode (when no shared RateLimitStore is wired): each limiter
// instance keeps its own per-token map. Cross-replica sharing via
// control-plane Postgres is covered in api/shared_ratelimit_pg_test.go (w8/m579).
func TestDeployHookRateLimiterLocalModeIsPerInstance(t *testing.T) {
	const token = "dhk-sametoken0000000"
	replicaA := NewDeployHookRateLimiter(0.01, 1) // burst 1, effectively no refill
	replicaB := NewDeployHookRateLimiter(0.01, 1)

	// Within one instance the per-token guarantee holds: first allowed, second denied.
	if _, ok, _ := replicaA.reserve(context.Background(), http.Header{}, token); !ok {
		t.Fatal("replica A must allow the token's first request")
	}
	if _, ok, _ := replicaA.reserve(context.Background(), http.Header{}, token); ok {
		t.Fatal("replica A must deny the token's second request (burst exhausted)")
	}
	// Without a shared store wired, the second instance keeps an independent bucket.
	if _, ok, _ := replicaB.reserve(context.Background(), http.Header{}, token); !ok {
		t.Fatal("replica B must independently allow the same token when no shared store is wired")
	}
}

func TestDeployHookManagementSurfaceParity(t *testing.T) {
	svc, _ := newService(newFakeStore(), sampleApp("web", "srv-1"))
	svc.DeployHookBaseURL = "https://api.bex.co"

	// REST read establishes the stable URL.
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v1/services/web/deploy-hook", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("REST deploy hook = %d %s", w.Code, w.Body.String())
	}
	var rest DeployHookView
	if err := json.Unmarshal(w.Body.Bytes(), &rest); err != nil {
		t.Fatal(err)
	}

	// GraphQL returns the exact same {url} view.
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	result := graphql.Do(graphql.Params{Context: context.Background(), Schema: schema, RequestString: `{ deployHook(serviceId:"web") { url } }`})
	if len(result.Errors) > 0 {
		t.Fatalf("GraphQL deployHook: %v", result.Errors)
	}
	gqlURL := result.Data.(map[string]any)["deployHook"].(map[string]any)["url"].(string)
	if gqlURL != rest.URL {
		t.Fatalf("GraphQL URL = %q, REST = %q", gqlURL, rest.URL)
	}

	// MCP returns the same initial view.
	cs := newMCPSession(t, svc)
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "get_deploy_hook", Arguments: map[string]any{"serviceId": "web"},
	})
	if err != nil || res.IsError {
		t.Fatalf("get_deploy_hook: err=%v result=%+v", err, res)
	}
	var mcpHook DeployHookView
	if err := decodeStructured(res.StructuredContent, &mcpHook); err != nil || mcpHook.URL != rest.URL {
		t.Fatalf("MCP hook = %+v err=%v, REST=%+v", mcpHook, err, rest)
	}

	// Each adapter exposes rotation, and every subsequent adapter observes the
	// same one credential rather than maintaining adapter-local state.
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/v1/services/web/deploy-hook/regenerate", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("REST rotate = %d %s", w.Code, w.Body.String())
	}
	var restRotated DeployHookView
	if err := json.Unmarshal(w.Body.Bytes(), &restRotated); err != nil || restRotated.URL == rest.URL {
		t.Fatalf("REST rotated hook = %+v err=%v, old=%+v", restRotated, err, rest)
	}

	result = graphql.Do(graphql.Params{Context: context.Background(), Schema: schema, RequestString: `mutation { regenerateDeployHook(serviceId:"web") { url } }`})
	if len(result.Errors) > 0 {
		t.Fatalf("GraphQL rotate: %v", result.Errors)
	}
	gqlRotatedURL := result.Data.(map[string]any)["regenerateDeployHook"].(map[string]any)["url"].(string)
	if gqlRotatedURL == restRotated.URL {
		t.Fatal("GraphQL rotation returned the prior REST credential")
	}

	res, err = cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "get_deploy_hook", Arguments: map[string]any{"serviceId": "web"},
	})
	if err != nil || res.IsError {
		t.Fatalf("get_deploy_hook after GraphQL rotation: err=%v result=%+v", err, res)
	}
	if err := decodeStructured(res.StructuredContent, &mcpHook); err != nil || mcpHook.URL != gqlRotatedURL {
		t.Fatalf("MCP hook after GraphQL rotation = %+v err=%v, GraphQL=%q", mcpHook, err, gqlRotatedURL)
	}

	res, err = cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "regenerate_deploy_hook", Arguments: map[string]any{"serviceId": "web"},
	})
	if err != nil || res.IsError {
		t.Fatalf("regenerate_deploy_hook: err=%v result=%+v", err, res)
	}
	var rotated DeployHookView
	if err := decodeStructured(res.StructuredContent, &rotated); err != nil || rotated.URL == gqlRotatedURL {
		t.Fatalf("rotated MCP hook = %+v err=%v, prior GraphQL URL=%q", rotated, err, gqlRotatedURL)
	}
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v1/services/web/deploy-hook", nil))
	if err := json.Unmarshal(w.Body.Bytes(), &rest); w.Code != http.StatusOK || err != nil || rest.URL != rotated.URL {
		t.Fatalf("REST after MCP rotation = code %d hook %+v err=%v, MCP=%+v", w.Code, rest, err, rotated)
	}
}

// TestARotationLeavesARecreatedNamesakesDeployHookAlone (w5/157): a rotation
// whose service was deleted and recreated under its name before its patch
// landed lost the patch's lock, re-read the namesake by name and rotated its
// deploy hook, breaking the namesake's CI URL and handing its new token to the
// deleted service's caller. It refuses as the service having changed.
func TestARotationLeavesARecreatedNamesakesDeployHookAlone(t *testing.T) {
	svc, cl := newService(newFakeStore(), sampleApp("web", "srv-1"))
	ctx := context.Background()
	kept, err := newDeployHookToken()
	if err != nil {
		t.Fatal(err)
	}
	recreated := false
	svc.Base.Client = interceptor.NewClient(cl.(client.WithWatch), interceptor.Funcs{
		Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
			if _, ok := obj.(*appv1alpha1.App); ok && !recreated {
				recreated = true
				if err := c.Delete(ctx, sampleApp("web", "srv-1")); err != nil {
					return err
				}
				namesake := sampleApp("web", "srv-2")
				namesake.UID = "uid-namesake"
				namesake.Annotations = map[string]string{DeployHookTokenAnnotation: kept}
				namesake.Labels[DeployHookTokenDigestLabel] = deployHookTokenDigest(kept)
				if err := c.Create(ctx, namesake); err != nil {
					return err
				}
			}
			return c.Patch(ctx, obj, patch, opts...)
		},
	})

	if _, err := svc.RegenerateDeployHook(ctx, "web"); !errors.Is(err, core.ErrServiceReplaced) {
		t.Fatalf("the deleted service's rotation = %v, want the conflict that the service changed", err)
	}
	var namesake appv1alpha1.App
	if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "web"}, &namesake); err != nil {
		t.Fatal(err)
	}
	if namesake.UID != "uid-namesake" || namesake.Annotations[DeployHookTokenAnnotation] != kept {
		t.Fatalf("the namesake %s holds token %q, want its own kept", namesake.UID, namesake.Annotations[DeployHookTokenAnnotation])
	}
}

// TestDeployHookRefRefusalsNameTheHookParameter (w8/141): a hook caller sent
// `ref`, so a refused ref names `ref`, not the REST body's commitId.
func TestDeployHookRefRefusalsNameTheHookParameter(t *testing.T) {
	for name, ref := range map[string]string{
		"cron job":     "abc123",
		"option-shape": "--upload-pack=/bin/sh",
	} {
		t.Run(name, func(t *testing.T) {
			app := repoApp("cron", "srv-2", "main")
			if name == "cron job" {
				app.Spec.Type = appv1alpha1.TypeCronJob
			}
			svc, _ := newService(newFakeStore(), app)
			hook, err := svc.GetDeployHook(context.Background(), "cron")
			if err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			svc.DeployHookHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, hook.URL+"&ref="+url.QueryEscape(ref), nil))
			body := rec.Body.String()
			if rec.Code != http.StatusBadRequest || !strings.Contains(body, "ref ") || strings.Contains(body, "commitId") {
				t.Fatalf("hook refusal = %d %s, want 400 naming ref, never commitId", rec.Code, body)
			}
		})
	}
}

// Render's hook is https://api.render.com/deploy/srv-…?key=… (w4/m991): every
// surface hands that shape out, it deploys like the old path, another
// service's key is as unknown as a mistyped one, and a hook already pasted at
// /v1/deploy-hooks still works.
func TestDeployHookServesRendersURLShape(t *testing.T) {
	ds := newFakeStore()
	svc, _ := newService(ds, repoApp("web", "srv-1", "main"), repoApp("api", "srv-2", "main"))
	svc.DeployHookLimiter = NewDeployHookRateLimiter(6000, 100)
	svc.DeployHookBaseURL = "https://api.example.test/"
	web, err := svc.GetDeployHook(context.Background(), "web")
	if err != nil {
		t.Fatal(err)
	}
	other, err := svc.GetDeployHook(context.Background(), "api")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(web.URL, "https://api.example.test/deploy/srv-1?key=dhk-") {
		t.Fatalf("hook URL = %q, want Render's /deploy/srv-1?key= shape", web.URL)
	}
	webKey, otherKey := deployHookTokenFromURL(t, web.URL), deployHookTokenFromURL(t, other.URL)
	h := svc.DeployHookHandler()
	call := func(method, target string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, target, nil))
		return w
	}
	for _, tc := range []struct {
		name, method, target string
		want                 int
	}{
		{"another service's key", http.MethodGet, "/deploy/srv-1?key=" + url.QueryEscape(otherKey), http.StatusNotFound},
		{"unknown service", http.MethodGet, "/deploy/srv-nope?key=" + url.QueryEscape(webKey), http.StatusNotFound},
		{"no key", http.MethodGet, "/deploy/srv-1", http.StatusUnauthorized},
		{"extra segment", http.MethodGet, "/deploy/srv-1/x?key=" + url.QueryEscape(webKey), http.StatusNotFound},
		{"no service", http.MethodGet, "/deploy/?key=" + url.QueryEscape(webKey), http.StatusNotFound},
	} {
		if w := call(tc.method, tc.target); w.Code != tc.want {
			t.Errorf("%s: code=%d body=%s, want %d", tc.name, w.Code, w.Body.String(), tc.want)
		}
	}
	if list, _ := ds.ListDeploys(context.Background(), "srv-1", store.DeployFilter{}); len(list) != 0 {
		t.Fatalf("a refused call opened deploys: %+v", list)
	}
	for _, target := range []string{
		"/deploy/srv-1?key=" + url.QueryEscape(webKey),
		"/v1/deploy-hooks?key=" + url.QueryEscape(webKey),
	} {
		w := call(http.MethodGet, target)
		if w.Code != http.StatusOK {
			t.Fatalf("GET %s: code=%d body=%s", target, w.Code, w.Body.String())
		}
		var body struct {
			Deploy struct {
				ID string `json:"id"`
			} `json:"deploy"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body.Deploy.ID == "" {
			t.Fatalf("GET %s response = %s (err %v)", target, w.Body.String(), err)
		}
		if _, err := ds.CloseDeploy(context.Background(), body.Deploy.ID, store.DeployLive, ""); err != nil {
			t.Fatal(err)
		}
	}
}
