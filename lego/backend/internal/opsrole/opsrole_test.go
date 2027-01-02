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

package opsrole

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/twofactor"
)

const (
	testWorkspace = "tea-ops"
	testToken     = "ops-secret"
)

// fakeChecker answers from a tuples set keyed "subject/relation/object" and
// counts calls, so the tests can assert the bearer gate rejects BEFORE any
// authorization read happens.
type fakeChecker struct {
	tuples map[string]bool
	err    error
	calls  int
}

func (c *fakeChecker) Check(_ context.Context, subject, relation, object string) (bool, error) {
	c.calls++
	if c.err != nil {
		return false, c.err
	}
	return c.tuples[subject+"/"+relation+"/"+object], nil
}

// freshChecker layers CheckFresh over fakeChecker: the cached Check poisons the
// answer so a handler that ever falls back to it fails the test.
type freshChecker struct {
	fakeChecker
	freshCalls int
}

func (c *freshChecker) CheckFresh(ctx context.Context, subject, relation, object string) (bool, error) {
	c.freshCalls++
	return c.fakeChecker.Check(ctx, subject, relation, object)
}

func (c *freshChecker) Check(context.Context, string, string, string) (bool, error) {
	return false, errors.New("cached Check used; the verb must prefer CheckFresh")
}

func tuple(subject, role string) string {
	return "user:" + subject + "/" + role + "/" + core.WorkspaceObject(testWorkspace)
}

func identityFixture(email, name string) IdentityLookup {
	return func(_ context.Context, _ string) (string, string, bool) {
		return email, name, true
	}
}

// nothingQueued is a role queue that OpenFGA owes no role.
func nothingQueued(context.Context, string, string) (string, bool, error) { return "", false, nil }

// handlerWith is a handler whose workspace requires nothing of a sign-in and
// owes OpenFGA no role.
func handlerWith(authz core.Checker, id IdentityLookup) *Handler {
	return &Handler{Workspace: testWorkspace, Token: testToken, Authz: authz, QueuedRole: nothingQueued, TwoFactor: gateOver(&opsWorkspace{}), Identity: id}
}

// opsWorkspace is what the real gate reads: the ops workspace's requirements
// and its one member's account, whose Google account is always linked and
// matching, so only the sign-in can fail a Google requirement.
type opsWorkspace struct {
	required     core.LoginRequirements
	settingsDown bool
	enrolled     bool
	accountsDown bool
}

var errDown = errors.New("dial tcp: refused")

func (w *opsWorkspace) LoginRequirements(_ context.Context, workspaceID string) (core.LoginRequirements, error) {
	if w.settingsDown {
		return core.LoginRequirements{}, errDown
	}
	if workspaceID != testWorkspace {
		return core.LoginRequirements{}, errors.New("asked about another workspace: " + workspaceID)
	}
	return w.required, nil
}

func (w *opsWorkspace) OrganizationLoginRequirements(context.Context, string) (core.LoginRequirements, error) {
	return core.LoginRequirements{}, errors.New("the verb asks about the workspace, never the org's own objects")
}

func (w *opsWorkspace) MFAEnrolled(context.Context, string) (enrolled, human bool, err error) {
	if w.accountsDown {
		return false, false, errDown
	}
	return w.enrolled, true, nil
}

func (w *opsWorkspace) GoogleAccountMatches(context.Context, string) (matches, human bool, err error) {
	if w.accountsDown {
		return false, false, errDown
	}
	return true, true, nil
}

func gateOver(w *opsWorkspace) core.TwoFactorGate {
	return twofactor.New(twofactor.Config{Settings: w, Enrollment: w, Google: w})
}

// memberOf is a handler for an ops-workspace admin under w's requirements.
func memberOf(w *opsWorkspace) *Handler {
	h := handlerWith(&fakeChecker{tuples: map[string]bool{tuple("sub-1", "admin"): true}}, identityFixture("op@example.com", "Op Erator"))
	h.TwoFactor = gateOver(w)
	return h
}

// get performs GET /internal/ops-role through a mux the handler was Registered
// on — the same routing production uses on the internal listener.
func get(t *testing.T, h *Handler, bearer, subject string) *httptest.ResponseRecorder {
	t.Helper()
	query := url.Values{}
	if subject != "" {
		query.Set("subject", subject)
	}
	return getQuery(t, h, bearer, query)
}

func getQuery(t *testing.T, h *Handler, bearer string, query url.Values) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	Register(mux, h)
	req := httptest.NewRequest(http.MethodGet, Path+"?"+query.Encode(), nil)
	if bearer != "" {
		req.Header.Set("Authorization", bearer)
	}
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)
	return rr
}

// TestRegisterAbsentWhenUnconfigured pins the fixed contract's off state: a nil
// or partially configured handler leaves the mux untouched, so the path answers
// the router's normal 404 — no distinguishable "disabled" behavior.
func TestRegisterAbsentWhenUnconfigured(t *testing.T) {
	cases := map[string]*Handler{
		"nil handler":   nil,
		"no token":      {Workspace: testWorkspace},
		"no workspace":  {Token: testToken},
		"neither field": {},
	}
	for name, h := range cases {
		mux := http.NewServeMux()
		Register(mux, h)
		req := httptest.NewRequest(http.MethodGet, Path+"?subject=x", nil)
		req.Header.Set("Authorization", "Bearer "+testToken)
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, req)
		if rr.Code != http.StatusNotFound {
			t.Errorf("%s: GET %s = %d, want the router's normal 404", name, Path, rr.Code)
		}
	}
}

// TestBearerRejectedBeforeAnyBackendWork: wrong or missing token is 401, and
// the checker/identity backends are never consulted — the bearer is the gate,
// not a hint.
func TestBearerRejectedBeforeAnyBackendWork(t *testing.T) {
	for _, bearer := range []string{"", "Bearer wrong", "Bearer " + testToken + "x", "Basic " + testToken, testToken} {
		chk := &fakeChecker{tuples: map[string]bool{tuple("sub-1", "admin"): true}}
		identityCalled := false
		h := handlerWith(chk, func(context.Context, string) (string, string, bool) {
			identityCalled = true
			return "", "", false
		})
		rr := get(t, h, bearer, "sub-1")
		if rr.Code != http.StatusUnauthorized {
			t.Errorf("bearer %q: status = %d, want 401", bearer, rr.Code)
		}
		if chk.calls != 0 || identityCalled {
			t.Errorf("bearer %q reached the backends (checks=%d identity=%t); 401 must come first", bearer, chk.calls, identityCalled)
		}
	}
}

func TestMissingSubjectIs400(t *testing.T) {
	chk := &fakeChecker{}
	h := handlerWith(chk, identityFixture("op@example.com", "Op"))
	if rr := get(t, h, "Bearer "+testToken, ""); rr.Code != http.StatusBadRequest {
		t.Fatalf("missing subject = %d, want 400", rr.Code)
	}
	if chk.calls != 0 {
		t.Fatalf("missing subject still hit OpenFGA (%d checks)", chk.calls)
	}
}

// TestEveryRoleAnswersRaw: each of ADR024's five roles is reported verbatim —
// including contributor and billing, whose deny policy deliberately lives in
// the consent acceptor, not here.
func TestEveryRoleAnswersRaw(t *testing.T) {
	for _, role := range []string{"admin", "developer", "contributor", "billing", "viewer"} {
		chk := &fakeChecker{tuples: map[string]bool{tuple("sub-1", role): true}}
		h := handlerWith(chk, identityFixture("op@example.com", "Op Erator"))
		rr := get(t, h, "Bearer "+testToken, "sub-1")
		if rr.Code != http.StatusOK {
			t.Fatalf("role %s: status = %d, want 200 (body %s)", role, rr.Code, rr.Body)
		}
		var got struct {
			Member bool   `json:"member"`
			Role   string `json:"role"`
			Email  string `json:"email"`
			Name   string `json:"name"`
		}
		if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
			t.Fatalf("role %s: decode: %v", role, err)
		}
		if !got.Member || got.Role != role || got.Email != "op@example.com" || got.Name != "Op Erator" {
			t.Errorf("role %s: answer = %+v", role, got)
		}
	}
}

// TestHighestRoleWins: a subject with several direct role tuples reports the
// highest rung of the ladder.
func TestHighestRoleWins(t *testing.T) {
	chk := &fakeChecker{tuples: map[string]bool{
		tuple("sub-1", "viewer"):    true,
		tuple("sub-1", "developer"): true,
	}}
	h := handlerWith(chk, identityFixture("op@example.com", ""))
	rr := get(t, h, "Bearer "+testToken, "sub-1")
	var got struct {
		Role string `json:"role"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Role != "developer" {
		t.Fatalf("role = %q, want developer (highest held)", got.Role)
	}
	// An identity that never set the display-name trait still answers with the
	// key present and empty (the fixed member shape).
	if !strings.Contains(rr.Body.String(), `"name":""`) {
		t.Fatalf("member body must carry an explicit empty name, got %s", rr.Body)
	}
}

// TestNonMemberAnswerIsExactlyMemberFalse: no role key, no email leak — the
// pinned {"member":false} shape.
func TestNonMemberAnswerIsExactlyMemberFalse(t *testing.T) {
	identityCalled := false
	h := handlerWith(&fakeChecker{}, func(context.Context, string) (string, string, bool) {
		identityCalled = true
		return "x@example.com", "X", true
	})
	rr := get(t, h, "Bearer "+testToken, "sub-outsider")
	if rr.Code != http.StatusOK {
		t.Fatalf("non-member = %d, want 200", rr.Code)
	}
	if body := strings.TrimSpace(rr.Body.String()); body != `{"member":false}` {
		t.Fatalf("non-member body = %s, want exactly {\"member\":false}", body)
	}
	if identityCalled {
		t.Fatal("non-member answer consulted Kratos; it must not")
	}
}

// TestFailClosed503: an unreachable OpenFGA, an unreachable Kratos (member
// path), a nil identity reader, a nil checker, a nil role queue and a nil
// sign-in gate all answer 503 — never a false non-member. The gate's own
// failures are in ops-role-vectors.json, the queue's in
// TestARoleOpenFGAIsStillOwedSignsNobodyIn.
func TestFailClosed503(t *testing.T) {
	noQueue := handlerWith(&fakeChecker{tuples: map[string]bool{tuple("sub-1", "admin"): true}}, identityFixture("a@b", ""))
	noQueue.QueuedRole = nil
	cases := map[string]*Handler{
		"openfga error": handlerWith(&fakeChecker{err: errors.New("dial tcp: refused")}, identityFixture("a@b", "")),
		"kratos miss": handlerWith(&fakeChecker{tuples: map[string]bool{tuple("sub-1", "admin"): true}},
			func(context.Context, string) (string, string, bool) { return "", "", false }),
		"nil identity reader": handlerWith(&fakeChecker{tuples: map[string]bool{tuple("sub-1", "admin"): true}}, nil),
		"nil checker":         handlerWith(nil, identityFixture("a@b", "")),
		"nil role queue":      noQueue,
		"nil sign-in gate": {Workspace: testWorkspace, Token: testToken,
			Authz:      &fakeChecker{tuples: map[string]bool{tuple("sub-1", "admin"): true}},
			QueuedRole: nothingQueued,
			Identity:   identityFixture("a@b", "")},
	}
	for name, h := range cases {
		if rr := get(t, h, "Bearer "+testToken, "sub-1"); rr.Code != http.StatusServiceUnavailable {
			t.Errorf("%s: status = %d, want 503 (body %s)", name, rr.Code, rr.Body)
		}
	}
}

// TestARoleOpenFGAIsStillOwedSignsNobodyIn: the role OpenFGA gives answers only
// when the membership's row has that role too. While another role is queued for
// OpenFGA, in either direction, the verb answers 503, which consent denies; so
// does a queue that cannot be read. A queued role equal to OpenFGA's answers.
func TestARoleOpenFGAIsStillOwedSignsNobodyIn(t *testing.T) {
	for _, tc := range []struct {
		name, held, row string
		queued          bool
		err             error
		status          int
		body            string
	}{
		{"nothing queued", "admin", "", false, nil, http.StatusOK, `"role":"admin"`},
		{"admin to billing", "admin", "billing", true, nil, http.StatusServiceUnavailable, ""},
		{"admin to viewer", "admin", "viewer", true, nil, http.StatusServiceUnavailable, ""},
		{"viewer to contributor", "viewer", "contributor", true, nil, http.StatusServiceUnavailable, ""},
		{"viewer to admin", "viewer", "admin", true, nil, http.StatusServiceUnavailable, ""},
		{"queued and already OpenFGA's", "viewer", "viewer", true, nil, http.StatusOK, `"role":"viewer"`},
		{"queue unreadable", "admin", "", false, errDown, http.StatusServiceUnavailable, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := handlerWith(&fakeChecker{tuples: map[string]bool{tuple("sub-1", tc.held): true}}, identityFixture("a@b", "A"))
			var askedWorkspace, askedSubject string
			h.QueuedRole = func(_ context.Context, workspaceID, subject string) (string, bool, error) {
				askedWorkspace, askedSubject = workspaceID, subject
				return tc.row, tc.queued, tc.err
			}
			rr := get(t, h, "Bearer "+testToken, "sub-1")
			if rr.Code != tc.status || !strings.Contains(rr.Body.String(), tc.body) {
				t.Errorf("%d %s, want %d %s", rr.Code, strings.TrimSpace(rr.Body.String()), tc.status, tc.body)
			}
			if askedWorkspace != testWorkspace || askedSubject != "sub-1" {
				t.Errorf("asked the queue about %q in %q, want sub-1 in %s", askedSubject, askedWorkspace, testWorkspace)
			}
		})
	}
}

// opsRoleVectorsPath is the contract between the verb and its caller: what the
// ops workspace requires, how the member's session signed in, and the answer.
// Here the real gate gives the answer; the consent acceptor is tested against
// the same rows (dashboard/src/common/server-fn/__tests__/
// hydra-consent.test.ts), so it asks this question and acts on this answer.
const opsRoleVectorsPath = "testdata/ops-role-vectors.json"

func TestAMemberIsHeldToTheWorkspacesSignInRequirements(t *testing.T) {
	raw, err := os.ReadFile(opsRoleVectorsPath)
	if err != nil {
		t.Fatal(err)
	}
	var vectors []struct {
		Name     string `json:"name"`
		Requires struct {
			TwoFactor           bool     `json:"twoFactor"`
			GoogleLogin         bool     `json:"googleLogin"`
			AllowedLoginMethods []string `json:"allowedLoginMethods"`
		} `json:"requires"`
		SettingsDown bool                    `json:"settingsDown"`
		AccountsDown bool                    `json:"accountsDown"`
		Enrolled     bool                    `json:"enrolled"`
		Methods      []core.KratosAuthMethod `json:"methods"`
		SignIn       string                  `json:"signIn"`
		Status       int                     `json:"status"`
		Answer       map[string]any          `json:"answer"`
	}
	if err := json.Unmarshal(raw, &vectors); err != nil {
		t.Fatalf("parse %s: %v", opsRoleVectorsPath, err)
	}
	if len(vectors) == 0 {
		t.Fatalf("%s is empty", opsRoleVectorsPath)
	}
	for _, v := range vectors {
		t.Run(v.Name, func(t *testing.T) {
			if got := core.SignInFromKratos(v.Methods); string(got) != v.SignIn {
				t.Fatalf("bex-api reads the session as %q, the row says %q", got, v.SignIn)
			}
			required := core.LoginRequirements{TwoFactor: v.Requires.TwoFactor, GoogleLogin: v.Requires.GoogleLogin}.
				WithOrganization("org-1", "Ops", false, core.LoginMethodsFromStrings(v.Requires.AllowedLoginMethods))
			h := memberOf(&opsWorkspace{required: required, settingsDown: v.SettingsDown, accountsDown: v.AccountsDown, enrolled: v.Enrolled})
			rr := getQuery(t, h, "Bearer "+testToken, url.Values{"subject": {"sub-1"}, "sign_in": {v.SignIn}})
			if rr.Code != v.Status {
				t.Fatalf("status = %d, want %d (body %s)", rr.Code, v.Status, rr.Body)
			}
			if v.Status != http.StatusOK {
				return
			}
			var got map[string]any
			if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if !reflect.DeepEqual(got, v.Answer) {
				t.Fatalf("answer = %v, want %v", got, v.Answer)
			}
		})
	}
}

// TestASignInThatIsNotNamedMeetsNoSignInRequirement: only an exact, known value
// counts. The member's linked Google account matches their email, and that alone
// is no Google sign-in.
func TestASignInThatIsNotNamedMeetsNoSignInRequirement(t *testing.T) {
	for _, query := range []url.Values{
		{"subject": {"sub-1"}},
		{"subject": {"sub-1"}, "sign_in": {""}},
		{"subject": {"sub-1"}, "sign_in": {"google"}},
		{"subject": {"sub-1"}, "sign_in": {"OIDC:GOOGLE"}},
	} {
		rr := getQuery(t, memberOf(&opsWorkspace{required: core.LoginRequirements{GoogleLogin: true}}), "Bearer "+testToken, query)
		if body := strings.TrimSpace(rr.Body.String()); rr.Code != http.StatusOK || body != `{"member":false,"refusal":"WORKSPACE_GOOGLE_LOGIN_REQUIRED"}` {
			t.Errorf("%v with Google required = %d %s, want the Google refusal", query, rr.Code, body)
		}
		// It changes nothing where no sign-in requirement is on.
		rr = getQuery(t, memberOf(&opsWorkspace{}), "Bearer "+testToken, query)
		if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"role":"admin"`) {
			t.Errorf("%v with nothing required = %d %s, want the role", query, rr.Code, rr.Body)
		}
	}
}

// TestPrefersFreshChecker: a checker with CheckFresh must be read fresh — this
// verb admits operators into an admin UI, so a just-revoked membership must
// not ride the positive cache.
func TestPrefersFreshChecker(t *testing.T) {
	chk := &freshChecker{fakeChecker: fakeChecker{tuples: map[string]bool{tuple("sub-1", "viewer"): true}}}
	h := handlerWith(chk, identityFixture("op@example.com", "Op"))
	rr := get(t, h, "Bearer "+testToken, "sub-1")
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", rr.Code, rr.Body)
	}
	if chk.freshCalls == 0 {
		t.Fatal("CheckFresh never called")
	}
}

// TestNonGETMethodNotAllowed: the mount is method-qualified, so a POST answers
// 405 before the handler runs.
func TestNonGETMethodNotAllowed(t *testing.T) {
	mux := http.NewServeMux()
	Register(mux, handlerWith(&fakeChecker{}, identityFixture("a@b", "")))
	req := httptest.NewRequest(http.MethodPost, Path+"?subject=x", nil)
	req.Header.Set("Authorization", "Bearer "+testToken)
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)
	if rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST = %d, want 405", rr.Code)
	}
}
