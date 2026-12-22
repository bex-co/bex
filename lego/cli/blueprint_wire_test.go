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

package main_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// Render CLI v2.45.0's regenerated client gave the Blueprint create and the
// sync plan an `includePlan` query parameter and the sync a structured `plan`,
// which Render answers null unless includePlan=true (w6/m1159). The CLI passes
// no parameters, so both requests carry no query, and bex-api, which answers
// no `plan`, is read as Render's null: the sync's id, state and rawPlan still
// reach the output. A pin that starts asking for the plan fails here before it
// meets a bex-api that ignores the question.
func TestBlueprintCreateAndPlanAskForNoPlan(t *testing.T) {
	const id, syncID = "exs-d0k8jv3e4t2s73a1b2c0", "exe-d0k8jv3e4t2s73a1b2c0"
	// bex-api's sync: no `plan` key (lego/backend/internal/apps/blueprint_onboarding.go).
	bexSync := `{"id":"` + syncID + `","state":"created","commit":{"id":"abc123"},"dashboardUrl":"https://dashboard.bex.co/blueprints/` + id + `","rawPlan":{"actions":["create service"]},"requiredManualEnvVars":[]}`
	var queries []string
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/blueprints":
			queries = append(queries, "create?"+r.URL.RawQuery)
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"blueprint":{"id":"` + id + `","name":"app","repo":"https://github.com/acme/app","branch":"main","path":"render.yaml","ownerId":"tea-bex","status":"created","autoSync":true},"planningOutcome":"planned","sync":` + bexSync + `,"notices":[]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/v1/blueprints/"+id+"/syncs":
			queries = append(queries, "plan?"+r.URL.RawQuery)
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"planningOutcome":"planned","sync":` + bexSync + `,"notices":[]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(api.Close)

	for _, args := range [][]string{
		{"blueprints", "create", "--repo", "https://github.com/acme/app", "--branch", "main", "-o", "json"},
		{"blueprints", "plan", id, "-o", "json"},
	} {
		stdout, stderr := runAgainst(t, api.URL, args...)
		var out struct {
			Data struct {
				Sync map[string]json.RawMessage `json:"sync"`
			} `json:"data"`
		}
		if err := json.Unmarshal([]byte(stdout), &out); err != nil {
			t.Fatalf("bex %s printed %q (%v)\nstderr: %s", strings.Join(args, " "), stdout, err, stderr)
		}
		sync := out.Data.Sync
		if string(sync["id"]) != `"`+syncID+`"` || string(sync["state"]) != `"created"` || !strings.Contains(string(sync["rawPlan"]), "create service") {
			t.Errorf("bex %s: sync = %s, want bex-api's id, state and rawPlan", strings.Join(args, " "), stdout)
		}
		if plan, ok := sync["plan"]; !ok || string(plan) != "null" {
			t.Errorf("bex %s: sync plan = %s (present %v), want null, as Render answers without includePlan", strings.Join(args, " "), plan, ok)
		}
	}
	if want := []string{"create?", "plan?"}; !slices.Equal(queries, want) {
		t.Errorf("requests = %q, want %q: the CLI must not ask for includePlan", queries, want)
	}
}
