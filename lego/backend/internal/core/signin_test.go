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
	"context"
	"encoding/json"
	"os"
	"testing"
)

// w7/m465 (docs/ADR012-auth.md §9b): the sign-in vocabulary is closed, so a
// stored or transported value can never read as Google unless it is exactly
// Google.
func TestParseSignInIsClosed(t *testing.T) {
	for in, want := range map[string]SignIn{
		"":             SignInUnrecorded,
		"oidc:google":  SignInGoogle,
		"oidc:github":  SignInGitHub,
		"password":     SignInPassword,
		"other":        SignInOther,
		"OIDC:GOOGLE":  SignInOther,
		"oidc:google ": SignInOther,
		"google":       SignInOther,
		"oidc:gitlab":  SignInOther,
		// w7/m468: GitLab and Bitbucket are sign-ins, but never Google's.
		"oidc:bitbucket": SignInOther,
	} {
		if got := ParseSignIn(in); got != want {
			t.Errorf("ParseSignIn(%q) = %q, want %q", in, got, want)
		}
	}
}

// signInVectorsPath is the one table of what a session's authentication methods
// say about its sign-in. The dashboard's consent acceptor reads a session too,
// for the access token's stamp and for the ops-role verb, and is tested against
// the same file (dashboard/src/common/server-fn/__tests__/
// hydra-consent.test.ts), so the two cannot disagree about one session.
const signInVectorsPath = "testdata/sign-in-vectors.json"

func TestSignInFromKratosPrefersGoogleAndNeverLeavesASessionUnrecorded(t *testing.T) {
	raw, err := os.ReadFile(signInVectorsPath)
	if err != nil {
		t.Fatal(err)
	}
	var vectors []struct {
		Name    string             `json:"name"`
		Methods []KratosAuthMethod `json:"methods"`
		SignIn  SignIn             `json:"signIn"`
	}
	if err := json.Unmarshal(raw, &vectors); err != nil {
		t.Fatalf("parse %s: %v", signInVectorsPath, err)
	}
	seen := map[SignIn]bool{}
	for _, v := range vectors {
		seen[v.SignIn] = true
		if got := SignInFromKratos(v.Methods); got != v.SignIn {
			t.Errorf("%s: SignInFromKratos = %q, want %q", v.Name, got, v.SignIn)
		}
	}
	for _, want := range []SignIn{SignInGoogle, SignInGitHub, SignInPassword, SignInOther} {
		if !seen[want] {
			t.Errorf("%s has no session that reads as %q", signInVectorsPath, want)
		}
	}
}

// A key created now is stamped with how its creator signed in; a creator with
// no recorded sign-in stamps "other", because only a key that predates the
// stamp may read as unrecorded (which the Google-login requirement exempts).
func TestKeySignInStampIsNeverUnrecorded(t *testing.T) {
	for in, want := range map[SignIn]SignIn{
		SignInGoogle:     SignInGoogle,
		SignInPassword:   SignInPassword,
		SignInUnrecorded: SignInOther,
	} {
		ctx := WithIdentity(context.Background(), Identity{Subject: "member", Method: MethodOAuth2, Human: true, SignIn: in})
		if got := KeySignInStamp(ctx); got != want {
			t.Errorf("KeySignInStamp(%q) = %q, want %q", in, got, want)
		}
	}
	if got := KeySignInStamp(context.Background()); got != SignInOther {
		t.Errorf("KeySignInStamp with no caller = %q, want %q", got, SignInOther)
	}
}
