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

package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"

	"github.com/bex-co/bex/lego/backend/internal/api"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/secrets"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

type allowAll struct{}

func (allowAll) Check(context.Context, string, string, string) (bool, error) { return true, nil }

// appCluster is a fake cluster that raises an App's generation when its spec
// changes, as the API server does: a deploy is told from the next by it.
func appCluster(t *testing.T) client.WithWatch {
	t.Helper()
	scheme := runtime.NewScheme()
	for _, add := range []func(*runtime.Scheme) error{clientgoscheme.AddToScheme, appv1alpha1.AddToScheme} {
		if err := add(scheme); err != nil {
			t.Fatal(err)
		}
	}
	stored := func(ctx context.Context, c client.Client, obj client.Object) (*appv1alpha1.App, *appv1alpha1.App) {
		app, ok := obj.(*appv1alpha1.App)
		before := &appv1alpha1.App{}
		if !ok || c.Get(ctx, client.ObjectKeyFromObject(app), before) != nil {
			return nil, nil
		}
		return app, before
	}
	return fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(&appv1alpha1.App{}).WithInterceptorFuncs(interceptor.Funcs{
		Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
			obj.SetGeneration(1)
			return c.Create(ctx, obj, opts...)
		},
		Update: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
			if app, before := stored(ctx, c, obj); app != nil {
				app.Generation = before.Generation
				if !reflect.DeepEqual(app.Spec, before.Spec) {
					app.Generation++
				}
			}
			return c.Update(ctx, obj, opts...)
		},
		Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
			_, before := stored(ctx, c, obj)
			if err := c.Patch(ctx, obj, patch, opts...); err != nil || before == nil {
				return err
			}
			var o client.PatchOptions
			if o.ApplyOptions(opts); len(o.DryRun) > 0 || reflect.DeepEqual(obj.(*appv1alpha1.App).Spec, before.Spec) {
				return nil
			}
			obj.SetGeneration(before.Generation + 1)
			return c.Update(ctx, obj)
		},
	}).Build()
}

// A service's whole history is one feed: every deploy, every accepted verb,
// every fact the control plane saw and every push it ignored is listed exactly
// once, newest first, the same on REST and GraphQL, on one page or many, and
// never with a value the caller saved. The control plane is wired as bex-api
// wires it, on a real Postgres and OpenBao; only the operator, whose status
// writes the test makes, and Hydra are stand-ins.
func TestAServicesHistoryIsListedOnce(t *testing.T) {
	uri, baoURL, baoToken := os.Getenv("BEX_TEST_DB_URI"), os.Getenv("BEX_TEST_OPENBAO_KV_URL"), os.Getenv("BEX_TEST_OPENBAO_KV_TOKEN")
	if uri == "" || baoURL == "" || baoToken == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI, BEX_TEST_OPENBAO_KV_URL and BEX_TEST_OPENBAO_KV_TOKEN not all set")
	}
	ctx := t.Context() // canceled before the cleanups, so the workers stop first
	pool := openControlPlaneDB(ctx, uri)
	t.Cleanup(pool.Close)
	st := store.NewPGStore(pool)
	run := fmt.Sprint(time.Now().UnixNano() % 1e12)
	caller, planted, pushKey := "history-"+run, "planted-value-"+run, "push-key-"+run
	ws, err := st.CreateWorkspace(ctx, "history-"+run, store.PlanPro, caller)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), ws.ID) })
	values, unmount, err := secrets.NewOpenBaoTestStore(ctx, baoURL, baoToken)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(unmount)

	cfg, _, err := loadFor(t, cpEnv(map[string]string{"BEX_WEBHOOK_SECRET": pushKey}))
	if err != nil {
		t.Fatal(err)
	}
	cl := appCluster(t)
	base, deps, rec := &core.Base{Client: cl, Namespace: "default", Authz: allowAll{}}, api.Deps{Secrets: values}, store.NewReconciler(cl, st)
	// The passes below run back to back, so an outage they see twice is
	// confirmed at once; the store's tests pin the time the debounce needs
	// between its sightings (w22/140).
	rec.UnhealthyConfirmGap = 0
	wireControlPlaneFeatures(cfg, &deps, base, st, rec, base.Authz)
	srv := api.NewServer(base, deps)
	wireStoreServer(ctx, cfg, srv, st, nil)
	srv.WebhookSecret = cfg.WebhookSecret
	hydra := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"active": true, "sub": caller, "client_id": caller})
	}))
	t.Cleanup(hydra.Close)
	srv.HydraAdminURL = hydra.URL
	handler, err := srv.Handler()
	if err != nil {
		t.Fatal(err)
	}
	go srv.GitWebhook().RunInbox(ctx)

	// Postgres dates a deploy's events and bex-api the rest, and the feed is
	// ordered by those dates. A Docker VM's clock can be further off the host's
	// than a step takes, so gap waits out the difference: whichever clock dates
	// them, the next step's events are newer than the last one's (w27/010).
	gap := func() {
		t.Helper()
		var db time.Time
		asked := time.Now()
		if err := pool.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&db); err != nil {
			t.Fatal(err)
		}
		time.Sleep(max(db.Sub(asked), time.Since(db)) + time.Millisecond)
	}
	call := func(method, path, body string, want int, into any) string {
		t.Helper()
		if method != http.MethodGet {
			gap()
		}
		req := httptest.NewRequestWithContext(ctx, method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer token")
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s %s = %d %s, want %d", method, path, rec.Code, rec.Body, want)
		}
		if into != nil {
			if err := json.Unmarshal(rec.Body.Bytes(), into); err != nil {
				t.Fatalf("%s %s: %v in %s", method, path, err, rec.Body)
			}
		}
		return rec.Body.String()
	}
	pass := func() {
		t.Helper()
		if err := rec.ReconcileOnce(ctx); err != nil {
			t.Fatal(err)
		}
	}

	var created struct{ Service struct{ ID string } }
	call(http.MethodPost, "/v1/services", `{"type":"web_service","name":"history-`+run+`","ownerId":"`+ws.ID+`",
		"image":{"ownerId":"`+ws.ID+`","imagePath":"docker.io/traefik/whoami:v1"},"serviceDetails":{"plan":"starter"}}`, http.StatusCreated, &created)
	service := "/v1/services/" + created.Service.ID

	// operator writes the status the operator would, between a pass that
	// projects what the last call saved and two that read the status: the
	// second has nothing left to record.
	operator := func(status func(*appv1alpha1.App)) {
		t.Helper()
		pass()
		var apps appv1alpha1.AppList
		if err := cl.List(ctx, &apps, client.MatchingLabels{store.LabelAppID: created.Service.ID}); err != nil || len(apps.Items) != 1 {
			t.Fatalf("%d Apps, %v", len(apps.Items), err)
		}
		gap()
		status(&apps.Items[0])
		if err := cl.Status().Update(ctx, &apps.Items[0]); err != nil {
			t.Fatal(err)
		}
		pass()
		pass()
	}
	condition := func(a *appv1alpha1.App, kind string, status metav1.ConditionStatus, reason string) {
		meta.SetStatusCondition(&a.Status.Conditions, metav1.Condition{Type: kind, Status: status, Reason: reason, Message: reason, ObservedGeneration: a.Generation})
	}
	serving := func(a *appv1alpha1.App) {
		release, _ := appv1alpha1.GenerationAnnotation(a, appv1alpha1.AnnotationReleaseGeneration)
		a.Status.Phase, a.Status.ReleaseGeneration, a.Status.ActiveRevision = appv1alpha1.PhaseRunning, release, "rev-"+strconv.FormatInt(release, 10)
		a.Status.Image, a.Status.ImageDigest = a.Spec.Image, &appv1alpha1.ImageDigestStatus{Generation: release, Digest: "sha256:" + strings.Repeat("a", 64)}
		meta.RemoveStatusCondition(&a.Status.Conditions, appv1alpha1.ConditionRollout)
		condition(a, appv1alpha1.ConditionReady, metav1.ConditionTrue, "Deployed")
	}
	operator(serving)

	call(http.MethodPost, service+"/suspend", "", http.StatusAccepted, nil)
	operator(func(a *appv1alpha1.App) {
		a.Status.Phase = appv1alpha1.PhaseHibernated
		condition(a, appv1alpha1.ConditionReady, metav1.ConditionFalse, "Suspended")
	})
	call(http.MethodPost, service+"/resume", "", http.StatusAccepted, nil)
	operator(serving)

	call(http.MethodPost, service+"/scale", `{"numInstances":2}`, http.StatusAccepted, nil)
	call(http.MethodPut, service+"/env-vars", `[{"key":"DB_PASSWORD","value":"`+planted+`"}]`, http.StatusOK, nil)

	deploy := func(image string, status func(*appv1alpha1.App)) {
		t.Helper()
		call(http.MethodPatch, service, `{"image":{"ownerId":"`+ws.ID+`","imagePath":"`+image+`"}}`, http.StatusOK, nil)
		call(http.MethodPost, service+"/deploys", "{}", http.StatusCreated, nil)
		operator(status)
	}
	deploy("registry.invalid/bex/missing:never", func(a *appv1alpha1.App) {
		release, _ := appv1alpha1.GenerationAnnotation(a, appv1alpha1.AnnotationReleaseGeneration)
		a.Status.ReleaseGeneration = release
		condition(a, appv1alpha1.ConditionReady, metav1.ConditionTrue, appv1alpha1.ReasonPriorReleaseServing)
		meta.SetStatusCondition(&a.Status.Conditions, metav1.Condition{Type: appv1alpha1.ConditionRollout, Status: metav1.ConditionFalse,
			Reason: "ImagePullBackOff", Message: "image pull is failing", ObservedGeneration: release})
	})
	deploy("docker.io/traefik/whoami:v2", serving)

	// The serving release goes down and comes back.
	operator(func(a *appv1alpha1.App) {
		a.Status.Phase = appv1alpha1.PhaseDeploying
		condition(a, appv1alpha1.ConditionReady, metav1.ConditionFalse, "CrashLoopBackOff")
	})
	operator(serving)

	// It ends in the instant it started, so only the event's key orders the two.
	instant := time.Now().UTC().Format(time.RFC3339Nano)
	scaling := appv1alpha1.AutoscalingStatus{TransitionID: "scale-" + run, FromReplicas: 2, ToReplicas: 3,
		State: appv1alpha1.AutoscalingTransitionStarted, StartedAt: instant}
	operator(func(a *appv1alpha1.App) { a.Status.Autoscaling = &scaling })
	scaling.State, scaling.FinishedAt = appv1alpha1.AutoscalingTransitionEnded, instant
	operator(func(a *appv1alpha1.App) { a.Status.Autoscaling = &scaling })

	// A push the service ignores, delivered twice.
	call(http.MethodPatch, service, `{"repo":"https://github.com/acme/history-fixture","branch":"main","autoDeploy":"yes"}`, http.StatusOK, nil)
	call(http.MethodPatch, service, `{"branch":"live"}`, http.StatusOK, nil)
	commit := strings.Repeat("ab", 20)
	push := `{"ref":"refs/heads/live","after":"` + commit + `","repository":{"clone_url":"https://github.com/acme/history-fixture.git","html_url":"https://github.com/acme/history-fixture"},` +
		`"head_commit":{"id":"` + commit + `","url":"https://github.com/acme/history-fixture/commit/` + commit + `","message":"docs [skip render]"},"commits":[]}`
	mac := hmac.New(sha256.New, []byte(pushKey))
	mac.Write([]byte(push))
	gap()
	for range 2 {
		req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/v1/webhooks/git", strings.NewReader(push))
		req.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
		req.Header.Set("X-GitHub-Delivery", "delivery-"+run)
		rec := httptest.NewRecorder()
		if handler.ServeHTTP(rec, req); rec.Code != http.StatusAccepted {
			t.Fatalf("push = %d %s, want 202", rec.Code, rec.Body)
		}
	}
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		var queued int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM git_webhook_deliveries WHERE delivery_key = $1`, "delivery-"+run).Scan(&queued); err != nil {
			t.Fatal(err)
		}
		if queued == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d pushes still wait to be processed", queued)
		}
	}

	type listed struct {
		Event struct {
			ID, Type, Timestamp string
			Details             map[string]any
		}
		Cursor string
	}
	var feed []listed
	since := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	raw := call(http.MethodGet, service+"/events?includeBexEvents=true&limit=100&startTime="+since, "", http.StatusOK, &feed)

	// Oldest first, the events each step left. The order inside a step is not
	// the caller's to see.
	want := [][]string{
		{"deploy_started"}, {"deploy_ended succeeded"},
		{"suspender_added user"}, {"service_suspended"},
		{"deploy_started", "suspender_removed user"}, {"deploy_ended succeeded"},
		{"instance_count_changed 1 2"}, {"env_vars_changed"},
		{"source_changed"}, {"deploy_started"}, {"deploy_ended failed", "image_pull_failed registry.invalid/bex/missing:never"},
		{"source_changed"}, {"deploy_started"}, {"deploy_ended succeeded"},
		{"autoscaling_ended 2 3", "autoscaling_started 2 3"},
		{"auto_deploy_enabled", "source_changed"}, {"branch_changed main live", "source_changed"},
		{"commit_ignored skip_phrase " + commit},
	}
	// An edge is dated by the Ready condition's transition, which Kubernetes
	// keeps to the second, so its neighbors can change with the clock.
	edges := map[string]int{"service_resumed": 1, "server_failed": 1, "server_available": 1}
	got, seen := []string{}, map[string]int{}
	for _, row := range slices.Backward(feed) {
		if edges[row.Event.Type] > 0 {
			seen[row.Event.Type]++
			continue
		}
		line := row.Event.Type
		for _, key := range []string{"deployStatus", "actor", "from", "to", "fromInstances", "toInstances", "reasonCode", "imageURL", "id"} {
			if v, ok := row.Event.Details[key]; ok {
				line += fmt.Sprint(" ", v)
			}
		}
		got = append(got, line)
	}
	for i, at := 0, 0; i < len(want) && at+len(want[i]) <= len(got); at, i = at+len(want[i]), i+1 {
		slices.Sort(got[at : at+len(want[i])])
	}
	if flat := slices.Concat(want...); !slices.Equal(got, flat) {
		t.Errorf("history, oldest first:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(flat, "\n"))
	}
	if !maps.Equal(seen, edges) {
		t.Errorf("observed edges = %v, want %v", seen, edges)
	}
	// Timestamps carry a trimmed fraction (…:38.165915Z, …:38Z), so they
	// order as times, not as strings.
	timeOf := func(e listed) time.Time {
		parsed, err := time.Parse(time.RFC3339Nano, e.Event.Timestamp)
		if err != nil {
			t.Fatalf("timestamp %q: %v", e.Event.Timestamp, err)
		}
		return parsed
	}
	if !slices.IsSortedFunc(feed, func(a, b listed) int { return timeOf(b).Compare(timeOf(a)) }) {
		t.Errorf("not newest first: %s", raw)
	}

	var paged []listed
	for cursor := ""; len(paged) <= len(feed); {
		var page []listed
		call(http.MethodGet, service+"/events?includeBexEvents=true&limit=1&startTime="+since+"&cursor="+cursor, "", http.StatusOK, &page)
		if len(page) == 0 {
			break
		}
		paged, cursor = append(paged, page...), page[len(page)-1].Cursor
	}
	if !reflect.DeepEqual(paged, feed) {
		t.Errorf("pages of one list %d events, want the %d of one page in its order", len(paged), len(feed))
	}

	var graph struct {
		Data struct {
			ServiceEvents []struct{ ID, Type, Timestamp string }
		}
	}
	query, _ := json.Marshal(map[string]string{"query": fmt.Sprintf(`{ serviceEvents(serviceId: %q, startTime: %q, limit: 100) {
		id type timestamp details { actor reasonCode failureReason branchFrom branchTo commitId commitUrl } } }`, created.Service.ID, since)})
	raw += call(http.MethodPost, "/graphql", string(query), http.StatusOK, &graph)
	if len(graph.Data.ServiceEvents) != len(feed) {
		t.Fatalf("GraphQL lists %d events, REST %d: %s", len(graph.Data.ServiceEvents), len(feed), raw)
	}
	for i, e := range graph.Data.ServiceEvents {
		if r := feed[i].Event; e.ID != r.ID || e.Type != r.Type || e.Timestamp != r.Timestamp {
			t.Errorf("event %d is %+v on GraphQL, %+v on REST", i, e, r)
		}
	}

	if strings.Contains(raw, planted) {
		t.Errorf("an event carries the saved value: %s", raw)
	}
	if saved := call(http.MethodGet, service+"/env-vars", "", http.StatusOK, nil); !strings.Contains(saved, planted) {
		t.Errorf("env vars = %s, want the saved value: without it nothing could have leaked", saved)
	}
}
