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

package settingsguard

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func askSignUpHook(t *testing.T, rule, body string) (int, []kratosFieldMessages) {
	t.Helper()
	mux := http.NewServeMux()
	RegisterSignUp(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, SignUpPath+"?rule="+rule, strings.NewReader(body)))
	var out kratosMessages
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out.Messages
}

// An account starts from a verified email: a password never creates one, an
// emailed code never signs anyone in, and a provider creates one only for the
// address it says it verified.
func TestAnAccountStartsFromAVerifiedEmail(t *testing.T) {
	for name, tc := range map[string]struct {
		rule, body string
		refusal    int // 0: let through
	}{
		"a password sign-up":                     {"password-sign-up", `{}`, MessagePasswordSignUpRefused},
		"a password sign-up with a body":         {"password-sign-up", `{"email":"a@acme.example","verified":["a@acme.example"]}`, MessagePasswordSignUpRefused},
		"a sign-in by emailed code":              {"code-sign-in", `{}`, MessageCodeSignInRefused},
		"a provider that verified the email":     {"provider-sign-up", `{"email":"a@acme.example","verified":["a@acme.example"]}`, 0},
		"a provider spelling it another way":     {"provider-sign-up", `{"email":"A@Acme.example","verified":["a@acme.example"]}`, 0},
		"a provider that verified nothing":       {"provider-sign-up", `{"email":"a@acme.example","verified":[]}`, MessageProviderUnverified},
		"a provider silent about it":             {"provider-sign-up", `{"email":"a@acme.example"}`, MessageProviderUnverified},
		"a provider that verified another email": {"provider-sign-up", `{"email":"a@acme.example","verified":["b@acme.example"]}`, MessageProviderUnverified},
	} {
		t.Run(name, func(t *testing.T) {
			status, messages := askSignUpHook(t, tc.rule, tc.body)
			if tc.refusal == 0 {
				if status != http.StatusOK || len(messages) != 0 {
					t.Fatalf("hook = %d %+v, want 200", status, messages)
				}
				return
			}
			if status != http.StatusForbidden || len(messages) != 1 || messages[0].InstancePtr != "#/" || len(messages[0].Messages) != 1 {
				t.Fatalf("hook = %d %+v, want 403 with one form message", status, messages)
			}
			if got := messages[0].Messages[0]; got.ID != tc.refusal || got.Type != "error" || got.Text == "" {
				t.Fatalf("message = %+v, want error %d", got, tc.refusal)
			}
		})
	}
}

// Kratos fails the flow on any answer but a 200, so a hook this route cannot
// read never lets a sign-up or a sign-in through.
func TestAnUnreadableSignUpHookIsNotLetThrough(t *testing.T) {
	for name, tc := range map[string][2]string{
		"no rule":            {"", `{"email":"a@acme.example","verified":["a@acme.example"]}`},
		"an unknown rule":    {"anything", `{"email":"a@acme.example","verified":["a@acme.example"]}`},
		"no email":           {"provider-sign-up", `{"verified":[""]}`},
		"a body that is not": {"provider-sign-up", `verified`},
		"an oversized body":  {"provider-sign-up", `{"email":"a@acme.example","verified":["a@acme.example"],"x":"` + strings.Repeat("x", maxBody) + `"}`},
	} {
		if status, _ := askSignUpHook(t, tc[0], tc[1]); status != http.StatusBadRequest {
			t.Errorf("%s: hook = %d, want 400", name, status)
		}
	}
}
