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

// The schema gate's refusal of a REST body names the field it is about, inside
// a oneOf too, or what the body must be when no one field is at fault,
// and never repeats a value sent (w1/315, ADR006).
func TestRenderBodyRefusalsNameTheFieldOrTheExpectedType(t *testing.T) {
	h, _ := serverWith(t, &core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default"}, Deps{})
	const (
		envVar = "/v1/services/web/env-vars/FOO"
		list   = "/v1/services/web/env-vars"
		oneOf  = "invalid request body: expected exactly one of value or generateValue"
		array  = "invalid request body: expected an array"
		object = "invalid request body: expected an object"
		secret = "sk_live_pasted"
	)
	for _, tc := range []struct{ method, path, body, want string }{
		{http.MethodPut, envVar, `{"value":7}`, "invalid request body at /value"},
		{http.MethodPut, envVar, `{"value":null}`, "invalid request body at /value"},
		{http.MethodPut, envVar, `{"value":{"nested":"` + secret + `"}}`, "invalid request body at /value"},
		{http.MethodPut, envVar, `{"value":["` + secret + `"]}`, "invalid request body at /value"},
		{http.MethodPut, envVar, `{"generateValue":"` + secret + `"}`, "invalid request body at /generateValue"},
		{http.MethodPut, envVar, `{}`, oneOf},
		{http.MethodPut, envVar, `{"` + secret + `":"x"}`, oneOf},
		{http.MethodPut, envVar, `{"value":7,"generateValue":"` + secret + `"}`, oneOf},
		{http.MethodPut, envVar, `{"value":"` + secret + `","generateValue":true}`, oneOf},
		{http.MethodPut, envVar, `["` + secret + `"]`, object},
		{http.MethodPut, envVar, `"` + secret + `"`, object},

		{http.MethodPut, list, `{}`, array},
		{http.MethodPut, list, `{"FOO":"` + secret + `"}`, array},
		{http.MethodPut, "/v1/services/web/headers", `{}`, array},
		{http.MethodPut, "/v1/services/web/routes", `{}`, array},

		{http.MethodPut, list, `[{"key":"A","value":7}]`, "invalid request body at /0/value"},
		{http.MethodPut, list, `[{"key":"A","value":"1"},{"key":"B","value":["` + secret + `"]}]`, "invalid request body at /1/value"},
		{http.MethodPut, list, `[{"value":"` + secret + `"}]`, "invalid request body at /0/key"},
		// Either field would do, so the entry is what is at fault.
		{http.MethodPut, list, `[{"key":"A"}]`, "invalid request body at /0"},
		{http.MethodPut, list, `["` + secret + `"]`, "invalid request body at /0"},

		{http.MethodPatch, "/v1/services/web", `{"serviceDetails":"` + secret + `"}`, "invalid request body at /serviceDetails"},
		{http.MethodPatch, "/v1/services/web", `["` + secret + `"]`, object},
	} {
		w := do(t, h, tc.method, tc.path, testToken, tc.body)
		var refusal struct{ ID, Message string }
		if err := json.Unmarshal(w.Body.Bytes(), &refusal); err != nil || w.Code != http.StatusBadRequest || refusal.ID == "" || refusal.Message != tc.want {
			t.Errorf("%s %s %s = %d %s, want 400 %q", tc.method, tc.path, tc.body, w.Code, w.Body.String(), tc.want)
		}
		if strings.Contains(w.Body.String(), secret) {
			t.Errorf("%s %s repeats what was sent: %s", tc.method, tc.path, w.Body.String())
		}
	}
}
