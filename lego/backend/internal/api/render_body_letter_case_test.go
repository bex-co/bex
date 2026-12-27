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
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// letterCaseHandler is a Render route's handler decoding its body as bex's
// handlers do (core.DecodeJSON), counting the bodies it was handed.
func letterCaseHandler[T any](reached *int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body T
		if err := core.DecodeJSON(r, &body); err != nil {
			core.WriteErrStatus(w, http.StatusBadRequest, err.Error())
			return
		}
		*reached++
		w.WriteHeader(http.StatusNoContent)
	}
}

// A Render body field reaches its handler only as the contract spells it: a
// key that writes a declared property in another letter case is refused
// before the handler runs, at any depth, so the value a handler decodes is
// always one the contract checked. Nothing else about a body changes.
func TestRenderBodyFieldsReachTheHandlerOnlyAsTheContractSpellsThem(t *testing.T) {
	reached := 0
	mux := http.NewServeMux()
	mux.HandleFunc("PATCH /v1/owners/{ownerId}/members/{userId}", letterCaseHandler[struct {
		Role string `json:"role"`
	}](&reached))
	mux.HandleFunc("POST /v1/services", letterCaseHandler[struct {
		Name              string `json:"name"`
		OwnerID           string `json:"ownerId"`
		Type              string `json:"type"`
		AutoDeployTrigger string `json:"autoDeployTrigger"`
		ServiceDetails    *struct {
			Plan string `json:"plan"`
		} `json:"serviceDetails"`
	}](&reached))
	h, err := newRenderRequestValidator(mux)
	if err != nil {
		t.Fatal(err)
	}
	const member = "/v1/owners/tea-00000000000000000000/members/usr-00000000000000000000"
	const service = `"name":"web","ownerId":"tea-00000000000000000000","type":"web_service"`

	for _, tc := range []struct {
		name, method, target, body, want string
	}{
		{"a member's role twice", http.MethodPatch, member, `{"role":"ADMIN","ROLE":"secret-role-marker"}`,
			`request body field "ROLE" must be spelled "role"`},
		{"a member's role twice, the other way round", http.MethodPatch, member, `{"Role":"secret-role-marker","role":"ADMIN"}`,
			`request body field "Role" must be spelled "role"`},
		{"a member's valid role twice", http.MethodPatch, member, `{"role":"ADMIN","Role":"ADMIN"}`,
			`request body field "Role" must be spelled "role"`},
		{"a service's top-level field", http.MethodPost, "/v1/services", `{` + service + `,"autoDeployTrigger":"commit","AutoDeployTrigger":"secret-enum-marker"}`,
			`request body field "AutoDeployTrigger" must be spelled "autoDeployTrigger"`},
		{"a service's nested field", http.MethodPost, "/v1/services", `{` + service + `,"serviceDetails":{"plan":"starter","PLAN":"secret-plan-marker"}}`,
			`request body field "PLAN" must be spelled "plan"`},
		// encoding/json folds U+017F (ſ) to s, as strings.EqualFold does.
		{"a key folded beyond ASCII", http.MethodPost, "/v1/services", `{` + service + `,"ſerviceDetails":{"plan":"secret-plan-marker"}}`,
			`a request body field must be spelled "serviceDetails"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reached = 0
			w := requestOpenAPITest(t, h, tc.method, tc.target, "application/json", tc.body)
			var refusal struct {
				Message string `json:"message"`
			}
			_ = json.Unmarshal(w.Body.Bytes(), &refusal)
			if w.Code != http.StatusBadRequest || refusal.Message != tc.want || reached != 0 {
				t.Fatalf("= %d %s, handler reached %d times; want 400 %q and no handler", w.Code, w.Body, reached, tc.want)
			}
			if strings.Contains(w.Body.String(), "secret-") {
				t.Fatalf("the refusal repeats a value sent: %s", w.Body)
			}
		})
	}

	for _, tc := range []struct{ name, method, target, body string }{
		{"a member's role", http.MethodPatch, member, `{"role":"ADMIN"}`},
		{"a service with nested details", http.MethodPost, "/v1/services", `{` + service + `,"autoDeployTrigger":"commit","serviceDetails":{"plan":"starter"}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reached = 0
			if w := requestOpenAPITest(t, h, tc.method, tc.target, "application/json", tc.body); w.Code != http.StatusNoContent || reached != 1 {
				t.Fatalf("= %d %s, handler reached %d times; want it once", w.Code, w.Body, reached)
			}
		})
	}
}
