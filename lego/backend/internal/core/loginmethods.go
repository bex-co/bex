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

package core

import (
	"fmt"
	"slices"
	"strings"
)

// LoginMethods is an org's allowed login methods (w1/m792, docs/ADR012-auth.md
// §9c): Render's Organization.allowedLoginMethods over "pwd" and "google"
// ("saml-sso" is a non-goal, .pm/DO_NOT_DO.md). The zero value allows any
// enabled login method. While it is not empty, the org's workspaces and its
// own objects admit a person only through a sign-in in the set. A bit set, so
// LoginRequirements stays comparable.
type LoginMethods uint8

const (
	// LoginMethodPassword is Render's "pwd": an email and password sign-in.
	LoginMethodPassword LoginMethods = 1 << iota
	// LoginMethodGoogle is Render's "google": a Google sign-in, with the
	// Google account of the person's own email.
	LoginMethodGoogle
)

// The wire names of the methods, as Render's updateOrgAllowedLoginMethods
// takes them and Organization.allowedLoginMethods answers them.
const (
	LoginMethodNamePassword = "pwd"
	LoginMethodNameGoogle   = "google"
	LoginMethodNameSAMLSSO  = "saml-sso"
)

// CodeInvalidLoginMethod refuses a login method bex does not offer: an
// unknown name, or Render's saml-sso.
const CodeInvalidLoginMethod = "INVALID_LOGIN_METHOD"

// ParseLoginMethods reads a set from its wire names, in any order and with
// repeats. "saml-sso" is a 400 naming it; an unknown name is a 400 naming its
// index in loginMethods, never the name, which may be anything pasted into the
// list (w22/m1214).
func ParseLoginMethods(names []string) (LoginMethods, error) {
	var m LoginMethods
	for i, name := range names {
		switch name {
		case LoginMethodNamePassword:
			m |= LoginMethodPassword
		case LoginMethodNameGoogle:
			m |= LoginMethodGoogle
		case LoginMethodNameSAMLSSO:
			return 0, NewBadRequestError(CodeInvalidLoginMethod,
				"saml-sso is not offered: SAML single sign-on is not available on bex", map[string]any{"loginMethod": name})
		default:
			return 0, NewBadRequestError(CodeInvalidLoginMethod,
				fmt.Sprintf("loginMethods[%d] must be %s or %s", i, LoginMethodNamePassword, LoginMethodNameGoogle), nil)
		}
	}
	return m, nil
}

// Strings is the set's wire names, sorted ("google" before "pwd"), as the
// database stores them; never nil, so an empty set encodes as [].
func (m LoginMethods) Strings() []string {
	out := []string{}
	if m&LoginMethodGoogle != 0 {
		out = append(out, LoginMethodNameGoogle)
	}
	if m&LoginMethodPassword != 0 {
		out = append(out, LoginMethodNamePassword)
	}
	return out
}

// Has reports whether every method of x is in m.
func (m LoginMethods) Has(x LoginMethods) bool { return m&x == x }

// GoogleOnly reports whether the set is exactly Google: the org Google login
// requirement, which keeps the Google refusal's code and words.
func (m LoginMethods) GoogleOnly() bool { return m == LoginMethodGoogle }

// Label names the set in a refusal: "email and password", "Google", or
// "email and password or Google".
func (m LoginMethods) Label() string {
	var parts []string
	if m&LoginMethodPassword != 0 {
		parts = append(parts, "email and password")
	}
	if m&LoginMethodGoogle != 0 {
		parts = append(parts, "Google")
	}
	return strings.Join(parts, " or ")
}

// Admits reports whether a sign-in is one of the set's methods, before any
// account check: a password sign-in for "pwd", a Google one for "google"
// (whose account must still match the person's email, which the gate
// checks).
func (m LoginMethods) Admits(signIn SignIn) bool {
	switch signIn {
	case SignInPassword:
		return m.Has(LoginMethodPassword)
	case SignInGoogle:
		return m.Has(LoginMethodGoogle)
	}
	return false
}

// LoginMethodsFromStrings reads a set the database holds, whose CHECK admits
// only the four sorted subsets of {google, pwd}; a name it does not know is
// left out, so a stored set can never widen into a method bex does not
// enforce.
func LoginMethodsFromStrings(names []string) LoginMethods {
	var m LoginMethods
	if slices.Contains(names, LoginMethodNamePassword) {
		m |= LoginMethodPassword
	}
	if slices.Contains(names, LoginMethodNameGoogle) {
		m |= LoginMethodGoogle
	}
	return m
}
