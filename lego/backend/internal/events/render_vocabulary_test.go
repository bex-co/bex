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

package events

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w22/m984: Render's SDKs parse a listed event's type as a closed enum
// (render-sdk 1.14.0's ServiceEventType raises ValueError on env_vars_changed
// and fails the whole page), so REST's list answers only Render's vocabulary
// unless includeBexEvents=true asks for bex's types as well. GraphQL and MCP
// list every type, as before.

// TestRenderTypesPushDownSelectsExactlyRendersRows holds the default list to
// Render's vocabulary in the store query: every source whose type is Render's
// is asked for, and no source of a bex type is. A page therefore holds its
// limit while more Render events exist, and never a bex one.
func TestRenderTypesPushDownSelectsExactlyRendersRows(t *testing.T) {
	f := pushDown(renderTypesIn(nil))
	for verb, eventType := range eventTypes {
		// apps.SetAutoDeploy maps to the legacy auto_deploy_changed, and view
		// reads Render's auto_deploy_enabled/disabled from the row's value.
		want := slices.Contains(renderListEventTypes(), eventType) || verb == core.AuditVerbSetAutoDeploy
		if got := slices.Contains(f.Verbs, verb); got != want {
			t.Errorf("verb %s (%s) selected = %v, want %v", verb, eventType, got, want)
		}
	}
	if f.AutoDeploy != store.AutoDeployFilterEnabled|store.AutoDeployFilterDisabled {
		t.Errorf("AutoDeploy = %v, want enabled|disabled: a legacy row is bex's auto_deploy_changed", f.AutoDeploy)
	}
	for _, factType := range allFactTypes {
		if got, want := slices.Contains(f.FactTypes, factType), slices.Contains(renderListEventTypes(), factType); got != want {
			t.Errorf("fact %s selected = %v, want %v", factType, got, want)
		}
	}
	if !slices.Equal(slices.Sorted(slices.Values(f.Phases)), slices.Sorted(slices.Values(allPhases))) {
		t.Errorf("phases = %v, want both deploy phases %v", f.Phases, allPhases)
	}
	// The three bex facts the milestone named are hidden.
	for _, hidden := range []string{TypeServiceHibernated, TypeServiceWoken, TypeBranchChanged} {
		if slices.Contains(f.FactTypes, hidden) {
			t.Errorf("default list asks for %s", hidden)
		}
	}
}

func TestRenderTypesIn(t *testing.T) {
	for _, tc := range []struct {
		in, want []string
	}{
		{nil, renderListEventTypes()},
		{[]string{TypeDeployEnded, TypeEnvVarsChanged, TypeSuspenderAdded}, []string{TypeDeployEnded, TypeSuspenderAdded}},
		// Only bex types narrows to none, which List answers as an empty feed.
		{[]string{TypeEnvVarsChanged, TypeServiceWoken}, nil},
	} {
		if got := renderTypesIn(tc.in); !slices.Equal(got, tc.want) {
			t.Errorf("renderTypesIn(%v) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestKnownEventType(t *testing.T) {
	for eventType, want := range map[string]bool{
		TypeDeployEnded:         true, // Render's, listed
		"maintenance_started":   true, // Render's, never emitted by bex
		TypeEnvVarsChanged:      true, // bex's audit type
		TypeServiceWoken:        true, // bex's fact
		TypeEdgeCacheDisabled:   true, // derived from a verb's value
		TypeAutoDeployChanged:   true, // a legacy auto-deploy row
		TypePostgresCreated:     false,
		TypePostgresUnavailable: false,
		"disk_restored":         false, // a retired bex spelling
		"deploy_endd":           false,
	} {
		if got := KnownEventType(eventType); got != want {
			t.Errorf("KnownEventType(%q) = %v, want %v", eventType, got, want)
		}
	}
}

func TestRESTListsRenderTypesUnlessAsked(t *testing.T) {
	st := &fakeStore{rows: []store.ServiceEventRow{
		{Key: "dep-a:ended", At: now, Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded, DeployID: "dep-a", Status: store.DeployLive},
	}}
	mux := http.NewServeMux()
	newService(st, sampleApp("web", "srv-1", "tea-a")).RegisterREST(mux)
	get := func(query string) *httptest.ResponseRecorder {
		t.Helper()
		st.got = store.ServiceEventFilter{}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/services/web/events?"+query, nil).WithContext(limitCtx()))
		return rec
	}
	same := func(a, b store.ServiceEventFilter) bool {
		return slices.Equal(a.Verbs, b.Verbs) && slices.Equal(a.Phases, b.Phases) && slices.Equal(a.FactTypes, b.FactTypes) &&
			a.AutoDeploy == b.AutoDeploy && a.EdgeCache == b.EdgeCache
	}
	for _, tc := range []struct {
		query string
		want  store.ServiceEventFilter
	}{
		{"", pushDown(renderListEventTypes())},
		{"includeBexEvents=false", pushDown(renderListEventTypes())},
		{"includeBexEvents=true", pushDown(nil)},
		{"type=deploy_ended,suspender_added", pushDown([]string{TypeDeployEnded, TypeSuspenderAdded})},
		{"includeBexEvents=true&type=env_vars_changed,service_woken", pushDown([]string{TypeEnvVarsChanged, TypeServiceWoken})},
	} {
		if rec := get(tc.query); rec.Code != http.StatusOK || !same(st.got, tc.want) {
			t.Errorf("GET ?%s = %d, pushed %+v, want %+v", tc.query, rec.Code, st.got, tc.want)
		}
	}
	// A bex type without the flag, which Render's request gate refuses before
	// this handler, narrows to no type: an empty page, never every type.
	if rec := get("type=env_vars_changed"); rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" || st.got.Verbs != nil {
		t.Errorf("GET ?type=env_vars_changed = %d %s, asked the store %+v; want an empty page and no query", rec.Code, rec.Body.String(), st.got)
	}
	for _, bad := range []string{"yes", "1", "TRUE"} {
		if rec := get("includeBexEvents=" + bad); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "includeBexEvents must be true or false") {
			t.Errorf("GET ?includeBexEvents=%s = %d %s, want a 400 naming the parameter", bad, rec.Code, rec.Body.String())
		}
	}
}
