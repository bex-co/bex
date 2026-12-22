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
	"errors"
	"slices"
	"testing"
)

// w1/m792: an org's allowed login methods are Render's names over pwd and
// google; saml-sso and anything else is refused, and the set reads back
// sorted and without repeats.
func TestLoginMethodsParseToRendersSortedNames(t *testing.T) {
	for _, tc := range []struct {
		in   []string
		want []string
	}{
		{nil, []string{}},
		{[]string{}, []string{}},
		{[]string{"pwd"}, []string{"pwd"}},
		{[]string{"google"}, []string{"google"}},
		{[]string{"pwd", "google"}, []string{"google", "pwd"}},
		{[]string{"google", "pwd", "google"}, []string{"google", "pwd"}},
	} {
		m, err := ParseLoginMethods(tc.in)
		if err != nil || !slices.Equal(m.Strings(), tc.want) {
			t.Fatalf("ParseLoginMethods(%v) = %v %v, want %v", tc.in, m.Strings(), err, tc.want)
		}
		if back := LoginMethodsFromStrings(m.Strings()); back != m {
			t.Fatalf("LoginMethodsFromStrings(%v) = %v, want %v", m.Strings(), back, m)
		}
	}
	// saml-sso is named; any other name is refused by its index alone
	// (w22/m1214).
	_, err := ParseLoginMethods([]string{"google", "saml-sso"})
	var coded *CodedError
	if !errors.Is(err, ErrBadRequest) || !errors.As(err, &coded) || coded.Code != CodeInvalidLoginMethod || coded.Params["loginMethod"] != "saml-sso" {
		t.Fatalf("ParseLoginMethods(saml-sso) = %v, want 400 %s naming it", err, CodeInvalidLoginMethod)
	}
	for _, bad := range []string{"github", "PWD", ""} {
		_, err := ParseLoginMethods([]string{"google", bad})
		var coded *CodedError
		if !errors.Is(err, ErrBadRequest) || !errors.As(err, &coded) || coded.Code != CodeInvalidLoginMethod ||
			coded.Params != nil || err.Error() != "loginMethods[1] must be pwd or google" {
			t.Fatalf("ParseLoginMethods(%q) = %v %v, want 400 %s naming loginMethods[1]", bad, err, coded.Params, CodeInvalidLoginMethod)
		}
	}
}

// Each set admits exactly its own sign-ins: a password sign-in for pwd, a
// Google one for google, and nothing else (GitHub, other, unrecorded).
func TestLoginMethodsAdmitOnlyTheirOwnSignIns(t *testing.T) {
	either := LoginMethodPassword | LoginMethodGoogle
	for _, tc := range []struct {
		set    LoginMethods
		signIn SignIn
		want   bool
	}{
		{LoginMethodPassword, SignInPassword, true},
		{LoginMethodPassword, SignInGoogle, false},
		{LoginMethodGoogle, SignInGoogle, true},
		{LoginMethodGoogle, SignInPassword, false},
		{either, SignInPassword, true},
		{either, SignInGoogle, true},
		{either, SignInGitHub, false},
		{either, SignInOther, false},
		{either, SignInUnrecorded, false},
		{0, SignInPassword, false},
	} {
		if got := tc.set.Admits(tc.signIn); got != tc.want {
			t.Errorf("%v.Admits(%q) = %v, want %v", tc.set.Strings(), tc.signIn, got, tc.want)
		}
	}
	if !LoginMethodGoogle.GoogleOnly() || either.GoogleOnly() || LoginMethodPassword.GoogleOnly() || LoginMethods(0).GoogleOnly() {
		t.Fatal("GoogleOnly must hold for exactly {google}")
	}
	if got := either.Label(); got != "email and password or Google" {
		t.Fatalf("Label = %q", got)
	}
}
