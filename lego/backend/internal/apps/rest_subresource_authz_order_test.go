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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// TestRESTSubresourceWritesAuthorizeBeforeJudgingBody pins the guard order
// for the three REST sub-resource writes whose adapters judged a body
// argument before the verb authorized the named service: add-domain judged
// a blank name, autoscaling PUT judged an enabled config with no criterion
// enabled, and patch-route judged a missing priority — each before
// AddDomain/StaticSiteEdit/SetAutoscaling ran its can_create check. An
// unauthorized caller naming the bad argument read that argument's 400
// instead of the authz refusal. The verbs already authorize first (addOne's
// authz-before-validation contract is documented in domains.go); the
// adapters now run the same head before judging, and an authorized caller
// still reads each 400 byte-identical. GraphQL/MCP twins delegate straight
// to the verbs and need no head.
func TestRESTSubresourceWritesAuthorizeBeforeJudgingBody(t *testing.T) {
	ctx := listAuthzIdentityCtx()

	newSvc := func(authz core.Checker) (*Service, *captureAuditSink) {
		svc, _ := newService(nil, sampleStaticApp("site"))
		sink := &captureAuditSink{}
		svc.Audit = sink
		if authz != nil {
			svc.Authz = authz
		}
		return svc, sink
	}
	deniedSvc, sink := newSvc(denyAllAppsLists{})
	allowedSvc, _ := newSvc(nil)

	cells := []struct {
		name   string
		method string
		path   string
		body   string
		want   string // the authorized call's argument refusal
	}{
		{"add-domain blank name", http.MethodPost, "/v1/services/site/custom-domains", `{"name":""}`, "name: must not be blank"},
		{"autoscaling no criterion enabled", http.MethodPut, "/v1/services/site/autoscaling", `{"enabled":true,"min":1,"max":2,"criteria":{"cpu":{"enabled":false,"percentage":80},"memory":{"enabled":false,"percentage":80}}}`, "at least one of criteria.cpu or criteria.memory must have enabled:true"},
		{"patch-route missing priority", http.MethodPatch, "/v1/services/site/routes/rte-any", `{}`, "priority is required"},
	}

	serve := func(t *testing.T, svc *Service, method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
		req.Header.Set("Content-Type", "application/json")
		validated(t, mux).ServeHTTP(rec, req)
		return rec
	}

	for _, tc := range cells {
		sink.events = nil
		rec := serve(t, deniedSvc, tc.method, tc.path, tc.body)
		if rec.Code == http.StatusBadRequest || !strings.Contains(rec.Body.String(), "FORBIDDEN") || strings.Contains(rec.Body.String(), tc.want) {
			t.Errorf("unauthorized %s => %d %s, want FORBIDDEN (not %q)", tc.name, rec.Code, rec.Body.String(), tc.want)
		}
		denied := false
		for _, ev := range sink.events {
			if ev.Outcome == core.AuditDenied {
				denied = true
			}
		}
		if !denied {
			t.Errorf("unauthorized %s: expected a denied audit row, got %+v", tc.name, sink.events)
		}

		rec = serve(t, allowedSvc, tc.method, tc.path, tc.body)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), tc.want) {
			t.Errorf("authorized %s => %d %s, want 400 %q", tc.name, rec.Code, rec.Body.String(), tc.want)
		}
	}
}
