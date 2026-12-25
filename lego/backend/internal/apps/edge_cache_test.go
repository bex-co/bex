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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
	"github.com/graphql-go/graphql"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func cacheApp(name, tier, typ string) *appv1alpha1.App {
	a := sampleApp(name)
	a.Spec.Tier, a.Spec.Type = tier, typ
	switch typ {
	case appv1alpha1.TypeStaticSite:
		a.Spec.Image = ""
		a.Spec.Repo = "https://github.com/bex-co/example"
		a.Spec.PublishPath = "dist"
	case appv1alpha1.TypeCronJob:
		a.Spec.Schedule = "*/5 * * * *"
		a.Spec.Command = "echo ok"
	}
	return a
}

func restDo(t *testing.T, mux *http.ServeMux, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	return rec
}

// Render's serviceDetails.cache.profile reads back on a web service and
// PATCHes as Render's API does (w5/m151).
func TestRESTCacheProfileRoundTripsOnAPaidWebService(t *testing.T) {
	svc, cl := newService(nil, cacheApp("web", "standard", ""))
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	rec := restDo(t, mux, http.MethodGet, "/v1/services/web", "")
	var read struct {
		ServiceDetails struct {
			Cache struct{ Profile string } `json:"cache"`
		} `json:"serviceDetails"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &read); err != nil || read.ServiceDetails.Cache.Profile != "no-cache" {
		t.Fatalf("GET cache = %+v (%v), want Render's default no-cache", read.ServiceDetails.Cache, err)
	}
	rec = restDo(t, mux, http.MethodPatch, "/v1/services/web", `{"serviceDetails":{"cache":{"profile":"origin-controlled-all"}}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH cache => %d: %s", rec.Code, rec.Body)
	}
	if got := getApp(t, cl, "web").Spec.CacheProfile; got != appv1alpha1.CacheProfileAll {
		t.Fatalf("spec.cacheProfile = %q, want origin-controlled-all", got)
	}
}

func TestRESTCacheProfileRefusesWhatRenderRefuses(t *testing.T) {
	initialUpdatedAt := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name, tier, typ, profile, want string
		mcpSchemaEnumRefusal           bool
	}{
		{"a free web service", "free", "", appv1alpha1.CacheProfileStatic, "must be no-cache: edge caching is not available for free web services", false},
		{"a background worker (origin-controlled)", "standard", appv1alpha1.TypeBackgroundWorker, appv1alpha1.CacheProfileStatic, "only for web services", false},
		{"a static site (no-cache)", "free", appv1alpha1.TypeStaticSite, appv1alpha1.CacheProfileNone, "only for web services", false},
		{"a private service (no-cache)", "standard", appv1alpha1.TypePrivateService, appv1alpha1.CacheProfileNone, "only for web services", false},
		{"a background worker (no-cache)", "standard", appv1alpha1.TypeBackgroundWorker, appv1alpha1.CacheProfileNone, "only for web services", false},
		{"a cron job (no-cache)", "standard", appv1alpha1.TypeCronJob, appv1alpha1.CacheProfileNone, "only for web services", false},
		{"an unknown profile", "standard", "", "aggressive", "must be one of", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := cacheApp("web", tc.tier, tc.typ)
			resourcemeta.Touch(app, initialUpdatedAt)
			svc, cl := newService(nil, app)
			sink := &captureAuditSink{}
			svc.Audit = sink
			before := getApp(t, cl, "web")
			beforeUpdatedAt := resourcemeta.UpdatedAt(before)
			beforeRV := before.ResourceVersion

			assertUntouched := func(surface string) {
				t.Helper()
				got := getApp(t, cl, "web")
				if got.Spec.CacheProfile != "" {
					t.Fatalf("%s: a refused write changed spec.cacheProfile to %q", surface, got.Spec.CacheProfile)
				}
				if resourcemeta.UpdatedAt(got) != beforeUpdatedAt || got.ResourceVersion != beforeRV {
					t.Fatalf("%s: a refused write mutated updatedAt (%q -> %q) or rv (%q -> %q)",
						surface, beforeUpdatedAt, resourcemeta.UpdatedAt(got), beforeRV, got.ResourceVersion)
				}
				if n := sink.countVerb(core.AuditVerbSetCacheProfile); n != 0 {
					t.Fatalf("%s: a refused write recorded %d %s audit rows, want 0", surface, n, core.AuditVerbSetCacheProfile)
				}
			}

			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			body := `{"serviceDetails":{"cache":{"profile":"` + tc.profile + `"}}}`
			for _, path := range []string{"/v1/services/web", "/v1/services/web?dryRun=true"} {
				rec := restDo(t, mux, http.MethodPatch, path, body)
				if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), tc.want) {
					t.Fatalf("PATCH %s => %d %s, want a 400 saying %q", path, rec.Code, rec.Body, tc.want)
				}
				assertUntouched("REST " + path)
			}

			if _, err := svc.SetCacheProfile(context.Background(), "web", tc.profile); !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("SetCacheProfile => %v, want 400 saying %q", err, tc.want)
			}
			assertUntouched("SetCacheProfile")

			res := graphql.Do(graphql.Params{
				Schema:  mustSchema(t, svc),
				Context: context.Background(),
				RequestString: `mutation($profile: String!) {
					setCacheProfile(id: "web", profile: $profile) { id updatedAt }
				}`,
				VariableValues: map[string]any{"profile": tc.profile},
			})
			if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, tc.want) {
				t.Fatalf("GraphQL setCacheProfile => %+v, want error saying %q", res.Errors, tc.want)
			}
			assertUntouched("GraphQL setCacheProfile")

			for _, dryRun := range []bool{false, true} {
				msg, _ := updateServiceAnswer(t, svc, map[string]any{
					"serviceId":    "web",
					"cacheProfile": tc.profile,
					"dryRun":       dryRun,
				})
				if msg == "" {
					t.Fatalf("MCP update_service(dryRun=%v) accepted refused cacheProfile %q", dryRun, tc.profile)
				}
				if !tc.mcpSchemaEnumRefusal && !strings.Contains(msg, tc.want) {
					t.Fatalf("MCP update_service(dryRun=%v) => %q, want %q", dryRun, msg, tc.want)
				}
				assertUntouched("MCP update_service")
			}
		})
	}
}

func TestRESTPurgeCacheStampsACachingServiceAndRefusesOneThatDoesNotCache(t *testing.T) {
	caching := cacheApp("web", "standard", "")
	caching.Spec.CacheProfile = appv1alpha1.CacheProfileStatic
	svc, cl := newService(nil, caching, cacheApp("plain", "standard", ""))
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	rec := restDo(t, mux, http.MethodPost, "/v1/services/web/cache/purge", "")
	if rec.Code != http.StatusOK || rec.Body.Len() != 0 {
		t.Fatalf("purge => %d %q, want Render's 200 with no body", rec.Code, rec.Body)
	}
	if getApp(t, cl, "web").Annotations[appv1alpha1.CachePurgedAtAnnotation] == "" {
		t.Fatal("purge must stamp the App so the operator restarts the cache")
	}
	if rec := restDo(t, mux, http.MethodPost, "/v1/services/plain/cache/purge", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("purge of a service that does not cache => %d, want 400", rec.Code)
	}
}

// cacheToggle names a recorded edge_cache_enabled_to: kept (no toggle), on or off.
func cacheToggle(to *bool) string {
	switch {
	case to == nil:
		return "kept"
	case *to:
		return "on"
	default:
		return "off"
	}
}

// saveCacheProfile saves profile on web and returns the one SetCacheProfile
// row's toggle.
func saveCacheProfile(t *testing.T, svc *Service, sink *captureAuditSink, profile string) string {
	t.Helper()
	sink.events = nil
	if _, err := svc.SetCacheProfile(context.Background(), "web", profile); err != nil {
		t.Fatalf("SetCacheProfile(%s): %v", profile, err)
	}
	if n := sink.countVerb(core.AuditVerbSetCacheProfile); n != 1 {
		t.Fatalf("SetCacheProfile(%s) recorded %d rows, want 1", profile, n)
	}
	return cacheToggle(sink.events[0].EdgeCacheEnabledTo)
}

// w9/m345: each profile change records which way it turned the edge cache, the
// fact Render's edge_cache_enabled / edge_cache_disabled name. A change that
// keeps caching on (static <-> all) records no toggle (Render has no event for
// it), an unchanged no-op writes no CR patch or audit row (w34-routine/123),
// and a purge records its own verb.
func TestCacheProfileSavesRecordWhetherCachingTurnedOnOrOff(t *testing.T) {
	svc, _ := newService(nil, cacheApp("web", "standard", ""))
	sink := &captureAuditSink{}
	svc.Audit = sink

	// No-op save (already off -> no-cache) records zero rows.
	if _, err := svc.SetCacheProfile(context.Background(), "web", appv1alpha1.CacheProfileNone); err != nil {
		t.Fatalf("no-op SetCacheProfile(no-cache): %v", err)
	}
	if n := sink.countVerb(core.AuditVerbSetCacheProfile); n != 0 {
		t.Fatalf("no-op SetCacheProfile(no-cache) recorded %d rows, want 0", n)
	}

	for _, step := range []struct{ profile, want string }{
		{appv1alpha1.CacheProfileStatic, "on"}, // off -> on
		{appv1alpha1.CacheProfileAll, "kept"},  // on -> on
		{appv1alpha1.CacheProfileNone, "off"},  // on -> off
		{appv1alpha1.CacheProfileAll, "on"},    // off -> on
	} {
		if got := saveCacheProfile(t, svc, sink, step.profile); got != step.want {
			t.Fatalf("save of %s recorded caching %s, want %s", step.profile, got, step.want)
		}
	}

	sink.events = nil
	if _, err := svc.PurgeCache(context.Background(), "web"); err != nil {
		t.Fatal(err)
	}
	if n := sink.countVerb(core.AuditVerbPurgeCache); n != 1 {
		t.Fatalf("purge recorded %d rows, want 1", n)
	}
}

// w34-routine/123: saving an unchanged cache profile on a web service (whether
// echoing the default "no-cache" on a free or paid web service, or echoing an
// active caching profile) is a true no-op across REST, GraphQL, and MCP: it
// must not patch the CR, bump updatedAt, or emit an apps.SetCacheProfile audit
// row. Clearing a retained paid profile on a free web service still patches
// once and then becomes a no-op.
func TestCacheProfileNoOpDoesNotMutateUpdatedAtOrAudit(t *testing.T) {
	initialUpdatedAt := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name        string
		tier        string
		specProfile string
		sendProfile string
		wantRead    string
	}{
		{"free web service already at no-cache", "free", "", appv1alpha1.CacheProfileNone, appv1alpha1.CacheProfileNone},
		{"paid web service already at no-cache", "standard", "", appv1alpha1.CacheProfileNone, appv1alpha1.CacheProfileNone},
		{"paid web service already at origin-controlled", "standard", appv1alpha1.CacheProfileStatic, appv1alpha1.CacheProfileStatic, appv1alpha1.CacheProfileStatic},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := cacheApp("web", tc.tier, appv1alpha1.TypeWebService)
			app.Spec.CacheProfile = tc.specProfile
			resourcemeta.Touch(app, initialUpdatedAt)
			svc, cl := newService(nil, app)
			sink := &captureAuditSink{}
			svc.Audit = sink
			before := getApp(t, cl, "web")
			beforeUpdatedAt := resourcemeta.UpdatedAt(before)
			beforeRV := before.ResourceVersion

			assertNoOp := func(surface, gotUpdatedAt string) {
				t.Helper()
				got := getApp(t, cl, "web")
				if got.Spec.CacheProfile != tc.specProfile {
					t.Fatalf("%s: spec.cacheProfile = %q, want %q", surface, got.Spec.CacheProfile, tc.specProfile)
				}
				if resourcemeta.UpdatedAt(got) != beforeUpdatedAt || got.ResourceVersion != beforeRV {
					t.Fatalf("%s: no-op mutated updatedAt (%q -> %q) or rv (%q -> %q)",
						surface, beforeUpdatedAt, resourcemeta.UpdatedAt(got), beforeRV, got.ResourceVersion)
				}
				if gotUpdatedAt != "" && gotUpdatedAt != beforeUpdatedAt {
					t.Fatalf("%s: response updatedAt = %q, want %q", surface, gotUpdatedAt, beforeUpdatedAt)
				}
				if n := sink.countVerb(core.AuditVerbSetCacheProfile); n != 0 {
					t.Fatalf("%s: no-op recorded %d %s audit rows, want 0", surface, n, core.AuditVerbSetCacheProfile)
				}
			}

			// REST PATCH
			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			rec := restDo(t, mux, http.MethodPatch, "/v1/services/web",
				`{"serviceDetails":{"cache":{"profile":"`+tc.sendProfile+`"}}}`)
			if rec.Code != http.StatusOK {
				t.Fatalf("REST PATCH => %d %s, want 200", rec.Code, rec.Body)
			}
			var restResp struct {
				UpdatedAt      string `json:"updatedAt"`
				ServiceDetails struct {
					Cache struct{ Profile string } `json:"cache"`
				} `json:"serviceDetails"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &restResp); err != nil {
				t.Fatal(err)
			}
			if restResp.ServiceDetails.Cache.Profile != tc.wantRead {
				t.Fatalf("REST cache.profile = %q, want %q", restResp.ServiceDetails.Cache.Profile, tc.wantRead)
			}
			assertNoOp("REST PATCH", restResp.UpdatedAt)

			// GraphQL setCacheProfile
			res := graphql.Do(graphql.Params{
				Schema:  mustSchema(t, svc),
				Context: context.Background(),
				RequestString: `mutation($profile: String!) {
					setCacheProfile(id: "web", profile: $profile) { cacheProfile updatedAt }
				}`,
				VariableValues: map[string]any{"profile": tc.sendProfile},
			})
			if len(res.Errors) > 0 {
				t.Fatalf("GraphQL setCacheProfile errors: %v", res.Errors)
			}
			raw, err := json.Marshal(res.Data)
			if err != nil {
				t.Fatal(err)
			}
			var gqlResp struct {
				SetCacheProfile struct {
					CacheProfile string `json:"cacheProfile"`
					UpdatedAt    string `json:"updatedAt"`
				} `json:"setCacheProfile"`
			}
			if err := json.Unmarshal(raw, &gqlResp); err != nil {
				t.Fatal(err)
			}
			if gqlResp.SetCacheProfile.CacheProfile != tc.wantRead {
				t.Fatalf("GraphQL cacheProfile = %q, want %q", gqlResp.SetCacheProfile.CacheProfile, tc.wantRead)
			}
			assertNoOp("GraphQL setCacheProfile", gqlResp.SetCacheProfile.UpdatedAt)

			// MCP update_service
			msg, _ := updateServiceAnswer(t, svc, map[string]any{
				"serviceId":    "web",
				"cacheProfile": tc.sendProfile,
			})
			if msg != "" {
				t.Fatalf("MCP update_service refused valid no-op %q: %s", tc.sendProfile, msg)
			}
			assertNoOp("MCP update_service", "")
		})
	}

	// Clearing a retained paid profile on a Free web service is a real spec
	// change once, and a no-op thereafter.
	t.Run("free web service clearing retained spec profile", func(t *testing.T) {
		app := cacheApp("web", "free", appv1alpha1.TypeWebService)
		app.Spec.CacheProfile = appv1alpha1.CacheProfileStatic
		resourcemeta.Touch(app, initialUpdatedAt)
		svc, cl := newService(nil, app)
		sink := &captureAuditSink{}
		svc.Audit = sink

		if got := saveCacheProfile(t, svc, sink, appv1alpha1.CacheProfileNone); got != "kept" {
			t.Fatalf("clearing retained profile on free web service recorded caching %s, want kept", got)
		}
		cleared := getApp(t, cl, "web")
		if cleared.Spec.CacheProfile != "" {
			t.Fatalf("spec.cacheProfile = %q, want cleared", cleared.Spec.CacheProfile)
		}
		clearedUpdatedAt := resourcemeta.UpdatedAt(cleared)
		clearedRV := cleared.ResourceVersion
		if clearedUpdatedAt == initialUpdatedAt.Format(time.RFC3339Nano) {
			t.Fatal("clearing retained profile should advance updatedAt")
		}

		sink.events = nil
		if _, err := svc.SetCacheProfile(context.Background(), "web", appv1alpha1.CacheProfileNone); err != nil {
			t.Fatalf("second no-cache save: %v", err)
		}
		again := getApp(t, cl, "web")
		if resourcemeta.UpdatedAt(again) != clearedUpdatedAt || again.ResourceVersion != clearedRV {
			t.Fatalf("second no-cache save mutated updatedAt (%q -> %q) or rv (%q -> %q)",
				clearedUpdatedAt, resourcemeta.UpdatedAt(again), clearedRV, again.ResourceVersion)
		}
		if n := sink.countVerb(core.AuditVerbSetCacheProfile); n != 0 {
			t.Fatalf("second no-cache save recorded %d audit rows, want 0", n)
		}
	})
}

// A web service on its image's port gets the operator's edge-cache sidecar
// like a configured-port one (AppSpec.ServesEdgeCache), so a profile save on
// it is Render's edge_cache_enabled / _disabled and its cache can be purged.
func TestImagePortsServiceTogglesAndPurgesItsCache(t *testing.T) {
	for _, mode := range []string{appv1alpha1.PortModeWebImageV1, appv1alpha1.PortModeWebImageConfiguredV1} {
		t.Run(mode, func(t *testing.T) {
			app := cacheApp("web", "standard", appv1alpha1.TypeWebService)
			app.Spec.PortMode = mode
			svc, cl := newService(nil, app)
			sink := &captureAuditSink{}
			svc.Audit = sink
			if got := saveCacheProfile(t, svc, sink, appv1alpha1.CacheProfileStatic); got != "on" {
				t.Fatalf("turning caching on for an image-ports service recorded caching %s, want on", got)
			}

			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			sink.events = nil
			if rec := restDo(t, mux, http.MethodPost, "/v1/services/web/cache/purge", ""); rec.Code != http.StatusOK {
				t.Fatalf("purge => %d %s, want Render's 200", rec.Code, rec.Body)
			}
			if getApp(t, cl, "web").Annotations[appv1alpha1.CachePurgedAtAnnotation] == "" {
				t.Fatal("purge must stamp the App so the operator restarts the cache")
			}
			if n := sink.countVerb(core.AuditVerbPurgeCache); n != 1 {
				t.Fatalf("purge recorded %d rows, want 1", n)
			}

			if got := saveCacheProfile(t, svc, sink, appv1alpha1.CacheProfileNone); got != "off" {
				t.Fatalf("turning caching off for an image-ports service recorded caching %s, want off", got)
			}
		})
	}
}

// w9/088: edge caching needs a paid plan, so a plan change across the Free
// line stops or restarts a saved profile's cache. That records Render's
// edge_cache_disabled / _enabled as its own apps.SetPlanEdgeCache row beside
// plan_changed, naming the member who changed the plan, and keeps the saved
// profile. A plan change that leaves the cache as it was records no toggle.
func TestPlanChangeAcrossFreeRecordsTheEdgeCacheToggle(t *testing.T) {
	for _, tc := range []struct {
		name, profile, fromTier, toPlan, want string
	}{
		{"a cached service moved to Free", appv1alpha1.CacheProfileStatic, "standard", "free", "off"},
		{"a cached service moved back to a paid plan", appv1alpha1.CacheProfileAll, "free", "starter", "on"},
		{"a cached service moved between paid plans", appv1alpha1.CacheProfileStatic, "standard", "pro", ""},
		{"an uncached service moved to Free", "", "standard", "free", ""},
		{"an uncached service moved to a paid plan", "", "free", "standard", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := cacheApp("web", tc.fromTier, appv1alpha1.TypeWebService)
			app.Spec.Replicas, app.Spec.CacheProfile = 1, tc.profile
			svc, cl := newService(nil, app)
			sink := &captureAuditSink{}
			svc.Audit = sink
			ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "member-1", Method: "session"})
			if _, err := svc.SetPlan(ctx, "web", tc.toPlan); err != nil {
				t.Fatalf("SetPlan(%s): %v", tc.toPlan, err)
			}
			if n := sink.countVerb(core.AuditVerbSetPlan); n != 1 {
				t.Fatalf("plan change recorded %d plan_changed rows, want 1", n)
			}
			if got := getApp(t, cl, "web").Spec.CacheProfile; got != tc.profile {
				t.Fatalf("saved profile = %q, want %q kept across the plan change", got, tc.profile)
			}
			var toggles []core.AuditEvent
			for _, ev := range sink.events {
				if ev.Verb == core.AuditVerbSetPlanEdgeCache || ev.Verb == core.AuditVerbSetCacheProfile {
					toggles = append(toggles, ev)
				}
			}
			if tc.want == "" {
				if len(toggles) != 0 {
					t.Fatalf("a plan change that left the cache as it was recorded %+v", toggles)
				}
				return
			}
			if len(toggles) != 1 || toggles[0].Verb != core.AuditVerbSetPlanEdgeCache {
				t.Fatalf("toggle rows = %+v, want one %s", toggles, core.AuditVerbSetPlanEdgeCache)
			}
			ev := toggles[0]
			if got := cacheToggle(ev.EdgeCacheEnabledTo); got != tc.want || ev.Caller != "member-1" || ev.Outcome != core.AuditAllowed {
				t.Fatalf("toggle = caching %s by %q (%s), want caching %s by member-1", got, ev.Caller, ev.Outcome, tc.want)
			}
		})
	}
}

// w6/m609: a plan saved through Render's Update Service waits for a deploy,
// and the edge cache runs on the plan the instances run (App.RunsEdgeCache).
// The save records its plan_changed, and no edge-cache toggle, which would
// name a cache change that has not happened. The cache keeps running, and
// purging it keeps working, on the paid plan the service still runs.
func TestASavedPlanAcrossFreeMovesNoEdgeCacheYet(t *testing.T) {
	app := cacheApp("web", "standard", appv1alpha1.TypeWebService)
	app.Spec.Replicas, app.Spec.CacheProfile = 1, appv1alpha1.CacheProfileStatic
	app.Status.ServedTier = "standard"
	svc, cl := newService(nil, app)
	sink := &captureAuditSink{}
	svc.Audit = sink
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "member-1", Method: "session"})
	plan := "free"
	if _, err := svc.ApplyServicePatch(ctx, "web", ServicePatch{Plan: &plan}); err != nil {
		t.Fatalf("saved downgrade: %v", err)
	}
	if n := sink.countVerb(core.AuditVerbSetPlan); n != 1 {
		t.Fatalf("saved plan recorded %d plan_changed rows, want 1", n)
	}
	if n := sink.countVerb(core.AuditVerbSetPlanEdgeCache); n != 0 {
		t.Fatalf("saved plan recorded %d edge-cache toggles, want none before the deploy", n)
	}
	saved := getApp(t, cl, "web")
	if saved.Spec.Tier != "free" || !saved.RunsEdgeCache() {
		t.Fatalf("tier %q, cache runs %v; want Free saved and the cache still on Standard", saved.Spec.Tier, saved.RunsEdgeCache())
	}
	if _, err := svc.PurgeCache(ctx, "web"); err != nil {
		t.Fatalf("purge of the cache still running: %v", err)
	}

	// A Free service with Standard saved runs no cache to purge yet.
	free := cacheApp("free-web", "standard", appv1alpha1.TypeWebService)
	free.Spec.CacheProfile = appv1alpha1.CacheProfileStatic
	free.Status.ServedTier = "free"
	svc, _ = newService(nil, free)
	if _, err := svc.PurgeCache(ctx, "free-web"); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("purge on a service still running Free: want 400, got %v", err)
	}
}

// w6/m609 follow-up: the service view reads the cache profile back on the
// plan the instances run (App.RunningTier), like purge and the operator —
// not on the plan saved for the next deploy. A running-Free service with a
// paid plan saved reads no-cache while purge still refuses; a running-paid
// service with a Free plan saved keeps reading its caching profile while
// purge still works. (The save gate stays on the saved plan so one PATCH can
// hold a plan together with its profile for a single deploy.)
func TestSavedPlanLeavesTheCacheProfileViewOnTheRunningPlan(t *testing.T) {
	freeRunning := cacheApp("free-running", "standard", "")
	freeRunning.Spec.CacheProfile = appv1alpha1.CacheProfileStatic
	freeRunning.Status.ServedTier = "free"
	paidRunning := cacheApp("paid-running", "free", "")
	paidRunning.Spec.CacheProfile = appv1alpha1.CacheProfileStatic
	paidRunning.Status.ServedTier = "standard"
	svc, _ := newService(nil, freeRunning, paidRunning)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	readProfile := func(name string) string {
		t.Helper()
		rec := restDo(t, mux, http.MethodGet, "/v1/services/"+name, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s => %d: %s", name, rec.Code, rec.Body)
		}
		var read struct {
			ServiceDetails struct {
				Cache struct{ Profile string } `json:"cache"`
			} `json:"serviceDetails"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &read); err != nil {
			t.Fatalf("GET %s: %v", name, err)
		}
		return read.ServiceDetails.Cache.Profile
	}
	if got := readProfile("free-running"); got != appv1alpha1.CacheProfileNone {
		t.Fatalf("running-Free view = %q, want no-cache until the saved paid plan deploys", got)
	}
	if got := readProfile("paid-running"); got != appv1alpha1.CacheProfileStatic {
		t.Fatalf("running-paid view = %q, want the caching profile until the saved Free plan deploys", got)
	}

	ctx := context.Background()
	if _, err := svc.PurgeCache(ctx, "free-running"); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("purge on a service still running Free: want 400, got %v", err)
	}
	if _, err := svc.PurgeCache(ctx, "paid-running"); err != nil {
		t.Fatalf("purge of the cache still running on the paid plan: %v", err)
	}
}

// A refused save records nothing for the feed: the verb authorizes under
// deferred audit, so only a save that landed is an event.
func TestRefusedCacheProfileSaveRecordsNoEvent(t *testing.T) {
	svc, _ := newService(nil, cacheApp("web", "free", ""))
	sink := &captureAuditSink{}
	svc.Audit = sink
	if _, err := svc.SetCacheProfile(context.Background(), "web", appv1alpha1.CacheProfileStatic); err == nil {
		t.Fatal("caching on a free web service must be refused")
	}
	for _, ev := range sink.events {
		if ev.Verb == core.AuditVerbSetCacheProfile && ev.Outcome == core.AuditAllowed {
			t.Fatalf("a refused save recorded an allowed row: %+v", ev)
		}
	}
}

// w2/m770: GraphQL Service exposes runningPlan (from App.RunningTier) and
// savedCacheProfile (normalized against spec.tier) across all four
// (runningTier, savedTier) states so the dashboard can keep Purge enabled on
// a paid-running service with a saved Free downgrade and keep a saved profile
// visible on a Free-running service awaiting a paid-plan deploy — without
// altering REST's running-plan serviceDetails.cache.profile.
func TestGraphQLRunningPlanAndSavedCacheProfileAcrossPlanTransitions(t *testing.T) {
	for _, tc := range []struct {
		name             string
		svcType          string
		runningTier      string
		savedTier        string
		specProfile      string
		wantPlan         string
		wantRunningPlan  string
		wantCacheProfile string
		wantSavedProfile string
		wantRESTCache    string
		wantRESTPlan     string
	}{
		{
			name:             "free/free unset",
			runningTier:      "free",
			savedTier:        "free",
			wantPlan:         "free",
			wantRunningPlan:  "free",
			wantCacheProfile: appv1alpha1.CacheProfileNone,
			wantSavedProfile: appv1alpha1.CacheProfileNone,
			wantRESTCache:    appv1alpha1.CacheProfileNone,
			wantRESTPlan:     "free",
		},
		{
			name:             "free/free retains prior spec profile as no-cache",
			runningTier:      "free",
			savedTier:        "free",
			specProfile:      appv1alpha1.CacheProfileStatic,
			wantPlan:         "free",
			wantRunningPlan:  "free",
			wantCacheProfile: appv1alpha1.CacheProfileNone,
			wantSavedProfile: appv1alpha1.CacheProfileNone,
			wantRESTCache:    appv1alpha1.CacheProfileNone,
			wantRESTPlan:     "free",
		},
		{
			name:             "free/paid saved upgrade with saved profile",
			runningTier:      "free",
			savedTier:        "standard",
			specProfile:      appv1alpha1.CacheProfileAll,
			wantPlan:         "standard",
			wantRunningPlan:  "free",
			wantCacheProfile: appv1alpha1.CacheProfileNone,
			wantSavedProfile: appv1alpha1.CacheProfileAll,
			wantRESTCache:    appv1alpha1.CacheProfileNone,
			wantRESTPlan:     "standard",
		},
		{
			name:             "paid/free saved downgrade with active profile",
			runningTier:      "pro-plus",
			savedTier:        "free",
			specProfile:      appv1alpha1.CacheProfileStatic,
			wantPlan:         "free",
			wantRunningPlan:  "pro_plus",
			wantCacheProfile: appv1alpha1.CacheProfileStatic,
			wantSavedProfile: appv1alpha1.CacheProfileNone,
			wantRESTCache:    appv1alpha1.CacheProfileStatic,
			wantRESTPlan:     "free",
		},
		{
			name:             "paid/paid active caching",
			runningTier:      "starter",
			savedTier:        "starter",
			specProfile:      appv1alpha1.CacheProfileStatic,
			wantPlan:         "starter",
			wantRunningPlan:  "starter",
			wantCacheProfile: appv1alpha1.CacheProfileStatic,
			wantSavedProfile: appv1alpha1.CacheProfileStatic,
			wantRESTCache:    appv1alpha1.CacheProfileStatic,
			wantRESTPlan:     "starter",
		},
		{
			name:             "paid/paid unset ServedTier falls back to spec.tier",
			runningTier:      "",
			savedTier:        "standard",
			specProfile:      appv1alpha1.CacheProfileAll,
			wantPlan:         "standard",
			wantRunningPlan:  "standard",
			wantCacheProfile: appv1alpha1.CacheProfileAll,
			wantSavedProfile: appv1alpha1.CacheProfileAll,
			wantRESTCache:    appv1alpha1.CacheProfileAll,
			wantRESTPlan:     "standard",
		},
		{
			name:             "non-web service has empty cache profiles",
			svcType:          appv1alpha1.TypeBackgroundWorker,
			runningTier:      "standard",
			savedTier:        "standard",
			wantPlan:         "standard",
			wantRunningPlan:  "standard",
			wantCacheProfile: "",
			wantSavedProfile: "",
			wantRESTCache:    "",
			wantRESTPlan:     "standard",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := cacheApp("web", tc.savedTier, tc.svcType)
			app.Status.ServedTier = tc.runningTier
			app.Spec.CacheProfile = tc.specProfile
			svc, _ := newService(nil, app)

			res := graphql.Do(graphql.Params{
				Schema:  mustSchema(t, svc),
				Context: context.Background(),
				RequestString: `query {
					server(id: "web") {
						plan
						runningPlan
						cacheProfile
						savedCacheProfile
					}
				}`,
			})
			if len(res.Errors) > 0 {
				t.Fatalf("GraphQL errors: %v", res.Errors)
			}
			raw, err := json.Marshal(res.Data)
			if err != nil {
				t.Fatal(err)
			}
			var got struct {
				Server struct {
					Plan              string `json:"plan"`
					RunningPlan       string `json:"runningPlan"`
					CacheProfile      string `json:"cacheProfile"`
					SavedCacheProfile string `json:"savedCacheProfile"`
				} `json:"server"`
			}
			if err := json.Unmarshal(raw, &got); err != nil {
				t.Fatal(err)
			}
			if got.Server.Plan != tc.wantPlan ||
				got.Server.RunningPlan != tc.wantRunningPlan ||
				got.Server.CacheProfile != tc.wantCacheProfile ||
				got.Server.SavedCacheProfile != tc.wantSavedProfile {
				t.Fatalf("GraphQL server = %+v, want plan=%q runningPlan=%q cacheProfile=%q savedCacheProfile=%q",
					got.Server, tc.wantPlan, tc.wantRunningPlan, tc.wantCacheProfile, tc.wantSavedProfile)
			}

			// Verify REST contract is unchanged and OpenAPI-conformant.
			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			rec := restDo(t, mux, http.MethodGet, "/v1/services/web", "")
			if rec.Code != http.StatusOK {
				t.Fatalf("REST GET => %d: %s", rec.Code, rec.Body)
			}
			var restBody map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &restBody); err != nil {
				t.Fatal(err)
			}
			details, _ := restBody["serviceDetails"].(map[string]any)
			if details["plan"] != tc.wantRESTPlan {
				t.Fatalf("REST serviceDetails.plan = %v, want %q", details["plan"], tc.wantRESTPlan)
			}
			if _, leaked := details["runningPlan"]; leaked {
				t.Fatal("REST serviceDetails must not expose GraphQL-only runningPlan")
			}
			if _, leaked := details["savedCacheProfile"]; leaked {
				t.Fatal("REST serviceDetails must not expose GraphQL-only savedCacheProfile")
			}
			if tc.wantRESTCache != "" {
				cacheObj, _ := details["cache"].(map[string]any)
				if cacheObj["profile"] != tc.wantRESTCache {
					t.Fatalf("REST serviceDetails.cache.profile = %v, want %q", cacheObj["profile"], tc.wantRESTCache)
				}
			} else if _, hasCache := details["cache"]; hasCache {
				t.Fatalf("non-web REST serviceDetails must not carry cache, got %v", details["cache"])
			}
		})
	}
}

// Saving a cache profile on a Free-running service with a saved paid plan
// returns the saved profile on GraphQL savedCacheProfile while keeping
// cacheProfile "no-cache" until the deploy applies the paid plan.
func TestGraphQLSetCacheProfileOnFreeRunningSavedPaidService(t *testing.T) {
	app := cacheApp("web", "standard", appv1alpha1.TypeWebService)
	app.Status.ServedTier = "free"
	svc, _ := newService(nil, app)

	res := graphql.Do(graphql.Params{
		Schema:  mustSchema(t, svc),
		Context: context.Background(),
		RequestString: `mutation {
			setCacheProfile(id: "web", profile: "origin-controlled") {
				plan
				runningPlan
				cacheProfile
				savedCacheProfile
			}
		}`,
	})
	if len(res.Errors) > 0 {
		t.Fatalf("GraphQL errors: %v", res.Errors)
	}
	raw, _ := json.Marshal(res.Data)
	var got struct {
		SetCacheProfile struct {
			Plan              string `json:"plan"`
			RunningPlan       string `json:"runningPlan"`
			CacheProfile      string `json:"cacheProfile"`
			SavedCacheProfile string `json:"savedCacheProfile"`
		} `json:"setCacheProfile"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.SetCacheProfile.Plan != "standard" ||
		got.SetCacheProfile.RunningPlan != "free" ||
		got.SetCacheProfile.CacheProfile != appv1alpha1.CacheProfileNone ||
		got.SetCacheProfile.SavedCacheProfile != appv1alpha1.CacheProfileStatic {
		t.Fatalf("setCacheProfile returned %+v, want plan=standard runningPlan=free cacheProfile=no-cache savedCacheProfile=origin-controlled", got.SetCacheProfile)
	}
}

// w22/m1211 (w34-routine/364): under billing enforcement, turning edge caching
// on, or changing what it caches, is refused (409) once the request is judged
// (an invalid profile answers 400 first), and changes nothing; turning it off
// and an unchanged value still succeed without asking the gate.
func TestEdgeCachingWaitsOutBillingEnforcement(t *testing.T) {
	app := tenantApp("web", "tea-a")
	app.Spec.Tier, app.Spec.CacheProfile = "standard", appv1alpha1.CacheProfileStatic
	svc, cl := newTenantService(fakeWorkspace{"identity-a": "tea-a"}, app)
	gate := &enforcingBillingGate{enforced: "tea-a"}
	svc.Billing = gate
	ctx := paidGateContext()
	profile := func() string {
		t.Helper()
		var live appv1alpha1.App
		if err := cl.Get(ctx, client.ObjectKeyFromObject(app), &live); err != nil {
			t.Fatal(err)
		}
		return live.Spec.CacheProfile
	}

	if _, err := svc.SetCacheProfile(ctx, "web", "aggressive"); !errors.Is(err, core.ErrBadRequest) || len(gate.calls) != 0 {
		t.Fatalf("an invalid profile under enforcement = %v (gate asked %v), want 400 before the gate", err, gate.calls)
	}
	if _, err := svc.SetCacheProfile(ctx, "web", appv1alpha1.CacheProfileStatic); err != nil || len(gate.calls) != 0 {
		t.Fatalf("an unchanged profile = %v (gate asked %v), want a no-op", err, gate.calls)
	}
	if _, err := svc.SetCacheProfile(ctx, "web", appv1alpha1.CacheProfileAll); !errors.Is(err, core.ErrBillingEnforced) {
		t.Fatalf("static -> all under enforcement = %v, want BILLING_ENFORCED", err)
	}
	if got := profile(); got != appv1alpha1.CacheProfileStatic {
		t.Fatalf("a refused change left the profile %q", got)
	}
	// Update Service judges the cache row with the rest: a refusal saves no
	// other field.
	name, all := "renamed", appv1alpha1.CacheProfileAll
	if _, err := svc.ApplyServicePatch(ctx, "web", ServicePatch{DisplayName: &name, CacheProfile: &all}); !errors.Is(err, core.ErrBillingEnforced) {
		t.Fatalf("Update Service turning caching to all under enforcement = %v, want BILLING_ENFORCED", err)
	}
	var live appv1alpha1.App
	if err := cl.Get(ctx, client.ObjectKeyFromObject(app), &live); err != nil || live.Spec.DisplayName != "" {
		t.Fatalf("a refused Update Service saved displayName %q (%v)", live.Spec.DisplayName, err)
	}
	asked := len(gate.calls)
	if _, err := svc.SetCacheProfile(ctx, "web", appv1alpha1.CacheProfileNone); err != nil || len(gate.calls) != asked {
		t.Fatalf("turning caching off = %v (gate asked %v), want it to stand without the gate", err, gate.calls)
	}
	if _, err := svc.SetCacheProfile(ctx, "web", appv1alpha1.CacheProfileStatic); !errors.Is(err, core.ErrBillingEnforced) {
		t.Fatalf("turning caching on under enforcement = %v, want BILLING_ENFORCED", err)
	}
	if got := profile(); got != "" {
		t.Fatalf("a refused enable left the profile %q", got)
	}
}
