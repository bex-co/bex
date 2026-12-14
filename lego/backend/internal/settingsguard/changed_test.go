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
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// w7/105: Kratos's after-save profile hook names the identity whose profile
// it saved; the verb hands it to AccountEmailChanged, on the guard's bearer.
func TestTheAfterSaveHookFollowsTheIdentity(t *testing.T) {
	var called []string
	var fail error
	mux := http.NewServeMux()
	RegisterChanged(mux, &Changed{Token: token, AccountEmailChanged: func(_ context.Context, subject string) error {
		called = append(called, subject)
		return fail
	}})
	post := func(bearer, body string) int {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, ChangedPath, strings.NewReader(body))
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec.Code
	}
	sent := `{"identity_id":"` + enforcedMember + `"}`

	for name, tc := range map[string]struct {
		bearer, body string
		want         int
	}{
		"no bearer":         {"", sent, http.StatusUnauthorized},
		"a wrong bearer":    {"not-" + token, sent, http.StatusUnauthorized},
		"no identity":       {token, `{}`, http.StatusBadRequest},
		"not JSON":          {token, `identity`, http.StatusBadRequest},
		"an oversized body": {token, `{"identity_id":"` + strings.Repeat("a", maxBody) + `"}`, http.StatusBadRequest},
	} {
		if got := post(tc.bearer, tc.body); got != tc.want {
			t.Errorf("%s: status %d, want %d", name, got, tc.want)
		}
	}
	if len(called) != 0 {
		t.Fatalf("a refused hook reached AccountEmailChanged: %v", called)
	}

	if got := post(token, sent); got != http.StatusOK || !slices.Equal(called, []string{enforcedMember}) {
		t.Fatalf("the hook = %d, called %v; want 200 and the identity", got, called)
	}
	// Kratos ignores the answer, but a store failure is still not a 200.
	fail = errors.New("store down")
	if got := post(token, sent); got != http.StatusServiceUnavailable {
		t.Fatalf("with the store down = %d, want 503", got)
	}
}

// Without a bearer or a callee the verb is not mounted.
func TestTheAfterSaveHookIsUnmountedWithoutItsParts(t *testing.T) {
	noop := func(context.Context, string) error { return nil }
	for name, h := range map[string]*Changed{
		"nil":       nil,
		"no bearer": {AccountEmailChanged: noop},
		"no callee": {Token: token},
	} {
		mux := http.NewServeMux()
		RegisterChanged(mux, h)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, ChangedPath, strings.NewReader(`{}`)))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s: status %d, want 404 (unmounted)", name, rec.Code)
		}
	}
}
