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
	"net/http"
	"slices"
	"strings"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// SignUpPath is the route of Kratos's sign-up and sign-in web hooks
// (docs/ADR012-auth.md §9e): an account exists only once its email is
// verified. A sign-up proves the email with a code that Kratos sends, or
// through a provider that says it verified it, and the password comes after.
// Kratos has no per-flow switch for a method, so its documented
// flow-interrupting web_hook (response.parse: true) states each rule, and it
// runs before Kratos creates the identity or the session. The hook's config
// names the rule in the query: ?rule=password-sign-up.
const SignUpPath = "/internal/kratos/sign-up-guard"

// The rules, one per Kratos hook.
const (
	// rulePasswordSignUp (registration.after.password): an account does not
	// start from a password.
	rulePasswordSignUp = "password-sign-up"
	// ruleCodeSignIn (login.after.code): Kratos's code method, which the
	// emailed sign-up code needs, also adds sign-in by code. bex has none.
	ruleCodeSignIn = "code-sign-in"
	// ruleProviderSignUp (registration.after.oidc): the provider says it
	// verified the account's email.
	ruleProviderSignUp = "provider-sign-up"
)

// The message ids of the refusals. The dashboard words the provider's in its own
// language (dashboard/src/common/lib/ory/ory-message-text.ts); its pages never
// send the other two, so whoever does reads the text here.
const (
	MessagePasswordSignUpRefused = 4100005
	MessageCodeSignInRefused     = 4100006
	MessageProviderUnverified    = 4100007
)

// RegisterSignUp mounts the hooks' route on the internal mux, beside the
// settings guard's. Unlike that one it needs no bearer: it reads nothing but the
// request and its answer grants nothing, so the two hooks that carry no secret
// can stay in the git-tracked Kratos values.
func RegisterSignUp(mux *http.ServeMux) {
	mux.HandleFunc("POST "+SignUpPath, signUpHook)
}

func signUpHook(w http.ResponseWriter, r *http.Request) {
	var refusal *kratosMessages
	switch r.URL.Query().Get("rule") {
	case rulePasswordSignUp:
		refusal = refuse("#/", MessagePasswordSignUpRefused,
			"Reload this page to sign up: enter your email address, then the code we send you, then choose a password.", nil)
	case ruleCodeSignIn:
		refusal = refuse("#/", MessageCodeSignInRefused,
			"You can't sign in with an emailed code. Use your password, or reset it if you don't have one.", nil)
	case ruleProviderSignUp:
		var req struct {
			// Email is the new account's email, Verified the addresses its
			// provider's mapper marked verified.
			Email    string   `json:"email"`
			Verified []string `json:"verified"`
		}
		if core.DecodeLimitedJSON(r.Body, maxBody, &req) != nil || req.Email == "" {
			core.WriteErrStatus(w, http.StatusBadRequest, "invalid sign-up hook request")
			return
		}
		if !slices.ContainsFunc(req.Verified, func(a string) bool { return strings.EqualFold(a, req.Email) }) {
			refusal = refuse("#/", MessageProviderUnverified,
				"That account's email address isn't verified. Verify it with the provider and try again, or sign up with your email address.", nil)
		}
	default:
		// Not a rule: Kratos fails the flow on any answer but a 200.
		core.WriteErrStatus(w, http.StatusBadRequest, "unknown sign-up rule")
		return
	}
	if refusal != nil {
		core.WriteJSON(w, http.StatusForbidden, refusal)
		return
	}
	core.WriteJSON(w, http.StatusOK, struct{}{})
}
