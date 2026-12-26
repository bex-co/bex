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

package agentsession

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/github"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

const reviewedCommit = "0123456789abcdef0123456789abcdef01234567"

// reviewSession is prSession started by `/bex review` on pull request #8.
func reviewSession() store.AgentSession {
	session := prSession()
	session.ReviewPR, session.ReviewCheckoutRef, session.Turns = 8, "feature/fix-login", 1
	return session
}

// reviewForge has that pull request open, on a person's branch.
func reviewForge() *fakeForge {
	return &fakeForge{existing: github.PullRequestDetail{
		PullRequest: github.PullRequest{Number: 8, HTMLURL: "https://github.com/octo/repo/pull/8", State: "open"},
		HeadRef:     "feature/fix-login", HeadSHA: reviewedCommit, HeadRepo: "octo/repo", BaseRepo: "octo/repo", BaseRef: "main",
	}}
}

func reviewRequest(comments ...PullRequestReviewComment) PullRequestReviewRequest {
	return PullRequestReviewRequest{MintRequest: validMintRequest(),
		PullRequestReviewContent: PullRequestReviewContent{CommitSHA: reviewedCommit, Body: "One bug.", Comments: comments}}
}

func wantReviewCode(t *testing.T, err error, code string, status int) {
	t.Helper()
	var typed *PullRequestError
	if !errors.As(err, &typed) || typed.Code != code || typed.Status != status || typed.Hint == "" {
		t.Fatalf("error = %#v, want %s (%d) with a hint", err, code, status)
	}
}

func TestReviewPostsOneReviewATurnOnTheReviewedPullRequest(t *testing.T) {
	forge, sessions, audit := reviewForge(), &prSessions{session: reviewSession()}, &auditRecorder{}
	p := newPullRequester(forge, sessions, audit)
	got, err := p.Review(context.Background(), reviewRequest(
		PullRequestReviewComment{Path: "auth/login.go", Line: 42, Body: "nil user panics"},
		PullRequestReviewComment{Path: "auth/token.go", StartLine: 3, Line: 7, Side: "LEFT", Body: "this check was load-bearing"},
		PullRequestReviewComment{Path: "auth/token.go", StartLine: 9, Line: 9, Body: "one line"},
	))
	if err != nil || got.Number != 8 || got.URL != "https://github.com/octo/repo/pull/8#pullrequestreview-901" {
		t.Fatalf("review = %+v %v", got, err)
	}
	if len(forge.reviews) != 1 {
		t.Fatalf("reviews = %+v", forge.reviews)
	}
	posted := forge.reviews[0]
	if posted.installation != 42 || posted.owner != "octo" || posted.repo != "repo" || posted.number != 8 || posted.draft.CommitSHA != reviewedCommit {
		t.Fatalf("GitHub target = %+v, want the reviewed pull request", posted)
	}
	want := "One bug.\n\n" + PullRequestFooterMarker + "\n---\n🤖 Written by a bex agent session (claude) · [view session](https://dashboard.bex.co/agents/ags-one)"
	if posted.draft.Body != want {
		t.Fatalf("body = %q, want %q", posted.draft.Body, want)
	}
	comments := posted.draft.Comments
	if len(comments) != 3 ||
		comments[0] != (github.ReviewDraftComment{Path: "auth/login.go", Line: 42, Side: "RIGHT", Body: "nil user panics"}) ||
		comments[1] != (github.ReviewDraftComment{Path: "auth/token.go", StartLine: 3, StartSide: "LEFT", Line: 7, Side: "LEFT", Body: "this check was load-bearing"}) ||
		comments[2] != (github.ReviewDraftComment{Path: "auth/token.go", Line: 9, Side: "RIGHT", Body: "one line"}) {
		t.Fatalf("inline comments = %+v", comments)
	}
	// Nothing else on GitHub or in the row changed: the session owns no pull request.
	if forge.calls != 1 || sessions.recorded != 0 || len(sessions.states) != 0 || len(sessions.repoStates) != 0 {
		t.Fatalf("GitHub writes = %d, row writes = %d %v %v", forge.calls, sessions.recorded, sessions.states, sessions.repoStates)
	}
	if len(audit.events) != 1 || audit.events[0].Verb != AuditVerbPullRequestReview || audit.events[0].Outcome != core.AuditAllowed ||
		audit.events[0].TargetName != "octo/repo#8" || audit.events[0].Target != "agent-session:ags-one" {
		t.Fatalf("audit = %+v", audit.events)
	}

	// A second one in the turn is refused; the next turn may post another.
	_, err = p.Review(context.Background(), reviewRequest())
	wantReviewCode(t, err, PullRequestAlreadyReviewed, http.StatusConflict)
	sessions.session.Turns = 2
	if _, err := p.Review(context.Background(), reviewRequest()); err != nil || len(forge.reviews) != 2 {
		t.Fatalf("the next turn's review = %v, %d posted", err, len(forge.reviews))
	}
}

// A fork's review is of the commit GitHub reported when the session started:
// the sandbox, which read a stranger's code, cannot name another.
func TestReviewOfAForkIsOfTheCommitItsRowNames(t *testing.T) {
	const checked = "89abcdef0123456789abcdef0123456789abcdef"
	session := reviewSession()
	session.ReviewCheckoutRef, session.ReviewForkSHA = "main", checked
	forge := reviewForge()
	forge.existing.HeadRepo = "mallory/repo"
	if _, err := newPullRequester(forge, &prSessions{session: session}, nil).Review(context.Background(), reviewRequest()); err != nil {
		t.Fatal(err)
	}
	if len(forge.reviews) != 1 || forge.reviews[0].draft.CommitSHA != checked || forge.reviews[0].repo != "repo" || forge.reviews[0].number != 8 {
		t.Fatalf("reviews = %+v, want one of commit %s", forge.reviews, checked)
	}
}

// A review GitHub refused can be posted again in the turn. One it may have
// taken without saying so cannot: a retry could post a second review.
func TestReviewIsPostedAgainOnlyWhenGitHubRefusedIt(t *testing.T) {
	for name, tc := range map[string]struct {
		err    error
		code   string
		status int
		says   string
		again  bool
	}{
		"a line outside the diff":   {&github.APIError{Status: http.StatusUnprocessableEntity, Body: `{"message":"Unprocessable Entity","errors":["Line could not be resolved"]}`}, PullRequestInvalidRequest, http.StatusUnprocessableEntity, "Line could not be resolved", true},
		"the rate limit":            {&github.APIError{Status: http.StatusForbidden, RateLimited: true}, PullRequestRateLimited, http.StatusTooManyRequests, "rate limit", true},
		"a permission not granted":  {github.ErrPermissionNotGranted, PullRequestNotPermitted, http.StatusForbidden, "Pull requests write", true},
		"the App refused":           {&github.APIError{Status: http.StatusForbidden, Body: `{"message":"Resource not accessible by integration"}`}, PullRequestNotPermitted, http.StatusForbidden, "not accessible", true},
		"a cut connection":          {errors.New("read tcp 10.0.0.1: connection reset"), PullRequestUpstreamError, http.StatusBadGateway, "did not say", false},
		"a gateway error of GitHub": {&github.APIError{Status: http.StatusBadGateway}, PullRequestUpstreamError, http.StatusBadGateway, "did not say", false},
	} {
		t.Run(name, func(t *testing.T) {
			forge, sessions := reviewForge(), &prSessions{session: reviewSession()}
			p := newPullRequester(forge, sessions, nil)
			forge.err = tc.err
			// The read of the pull request must pass for the post to be reached.
			p.GitHub = readableForge{forge}
			_, err := p.Review(context.Background(), reviewRequest())
			wantReviewCode(t, err, tc.code, tc.status)
			if !strings.Contains(err.Error(), tc.says) || strings.Contains(err.Error(), "10.0.0.1") {
				t.Fatalf("refusal = %v, want it to say %q and no transport detail", err, tc.says)
			}
			var typed *PullRequestError
			if errors.As(err, &typed); !tc.again && !strings.Contains(typed.Hint, "Do not call this tool again") {
				t.Fatalf("hint = %q, want it to stop a second review", typed.Hint)
			}
			forge.err = nil
			if _, err = p.Review(context.Background(), reviewRequest()); (err == nil) != tc.again || (len(forge.reviews) == 1) != tc.again {
				t.Fatalf("the second call = %v with %d posted, want it taken: %v", err, len(forge.reviews), tc.again)
			}
		})
	}
}

// readableForge reads pull requests while its writes fail.
type readableForge struct{ *fakeForge }

func (f readableForge) GetPullRequest(context.Context, int64, string, string, int) (github.PullRequestDetail, error) {
	return f.existing, nil
}

func TestReviewTypedRefusals(t *testing.T) {
	type mutation = func(*fakeForge, *prSessions, *PullRequestReviewRequest)
	inline := func(c PullRequestReviewComment) mutation {
		return func(_ *fakeForge, _ *prSessions, r *PullRequestReviewRequest) {
			r.Comments = []PullRequestReviewComment{c}
		}
	}
	for name, tc := range map[string]struct {
		mutate mutation
		code   string
		status int
	}{
		"a session that reviews nothing": {func(_ *fakeForge, s *prSessions, _ *PullRequestReviewRequest) { s.session = commentSession() }, PullRequestForbidden, http.StatusForbidden},
		"a stale pod":                    {func(_ *fakeForge, _ *prSessions, r *PullRequestReviewRequest) { r.PodName = "sbx-0-0" }, PullRequestForbidden, http.StatusForbidden},
		"a finished session":             {func(_ *fakeForge, s *prSessions, _ *PullRequestReviewRequest) { s.session.Phase = "completed" }, PullRequestForbidden, http.StatusForbidden},
		"another repository":             {func(_ *fakeForge, _ *prSessions, r *PullRequestReviewRequest) { r.Repository = "octo/other" }, PullRequestForbidden, http.StatusForbidden},
		"an incomplete identity":         {func(_ *fakeForge, _ *prSessions, r *PullRequestReviewRequest) { r.PodUID = "" }, PullRequestForbidden, http.StatusForbidden},
		"a closed pull request":          {func(f *fakeForge, _ *prSessions, _ *PullRequestReviewRequest) { f.existing.State = "closed" }, PullRequestClosed, http.StatusConflict},
		"a claim that fails":             {func(_ *fakeForge, s *prSessions, _ *PullRequestReviewRequest) { s.claimErr = errors.New("db down") }, PullRequestUnavailable, http.StatusServiceUnavailable},
		"no commit":                      {func(_ *fakeForge, _ *prSessions, r *PullRequestReviewRequest) { r.CommitSHA = "" }, PullRequestInvalidRequest, http.StatusUnprocessableEntity},
		"no summary":                     {func(_ *fakeForge, _ *prSessions, r *PullRequestReviewRequest) { r.Body = " \n" }, PullRequestInvalidRequest, http.StatusUnprocessableEntity},
		"a summary over the cap": {func(_ *fakeForge, _ *prSessions, r *PullRequestReviewRequest) {
			r.Body = strings.Repeat("x", MaxPullRequestCommentBytes+1)
		}, PullRequestTooLarge, http.StatusRequestEntityTooLarge},
		"too many inline comments": {func(_ *fakeForge, _ *prSessions, r *PullRequestReviewRequest) {
			r.Comments = make([]PullRequestReviewComment, MaxPullRequestReviewComments+1)
		}, PullRequestTooLarge, http.StatusRequestEntityTooLarge},
		"an inline comment with no text":  {inline(PullRequestReviewComment{Path: "a.go", Line: 1}), PullRequestInvalidRequest, http.StatusUnprocessableEntity},
		"an inline comment with no line":  {inline(PullRequestReviewComment{Path: "a.go", Body: "b"}), PullRequestInvalidRequest, http.StatusUnprocessableEntity},
		"a range that ends before itself": {inline(PullRequestReviewComment{Path: "a.go", StartLine: 4, Line: 3, Body: "b"}), PullRequestInvalidRequest, http.StatusUnprocessableEntity},
		"an unknown side":                 {inline(PullRequestReviewComment{Path: "a.go", Line: 1, Side: "BOTH", Body: "b"}), PullRequestInvalidRequest, http.StatusUnprocessableEntity},
		"an absolute path":                {inline(PullRequestReviewComment{Path: "/workspace/a.go", Line: 1, Body: "b"}), PullRequestInvalidRequest, http.StatusUnprocessableEntity},
		"a path out of the repository":    {inline(PullRequestReviewComment{Path: "../a.go", Line: 1, Body: "b"}), PullRequestInvalidRequest, http.StatusUnprocessableEntity},
	} {
		t.Run(name, func(t *testing.T) {
			forge, sessions, audit := reviewForge(), &prSessions{session: reviewSession()}, &auditRecorder{}
			req := reviewRequest()
			tc.mutate(forge, sessions, &req)
			_, err := newPullRequester(forge, sessions, audit).Review(context.Background(), req)
			wantReviewCode(t, err, tc.code, tc.status)
			if len(forge.reviews) != 0 || sessions.reviewedTurn != 0 {
				t.Fatalf("a refused review posted %+v, claimed turn %d", forge.reviews, sessions.reviewedTurn)
			}
			if len(audit.events) != 1 || audit.events[0].Verb != AuditVerbPullRequestReview || audit.events[0].Outcome != core.AuditDenied {
				t.Fatalf("audit = %+v", audit.events)
			}
		})
	}
}

// What keeps a review from moving the pull request's branch is the platform:
// whatever its agent asks, no other pull-request verb serves it, on the pull
// request it reviews or another it names, and none of its credentials writes.
func TestAReviewSessionCanChangeNothingElse(t *testing.T) {
	ctx := context.Background()
	forge := reviewForge()
	forge.sessionHead = reviewedCommit
	// The row carries a pull request too: the refusal must not hang on it.
	session := reviewSession()
	session.PRNumber, session.PRURL = 8, "https://github.com/octo/repo/pull/8"
	p := newPullRequester(forge, &prSessions{session: session}, nil)
	comment := commentRequest("hello")
	ready := PullRequestReadyRequest{MintRequest: validMintRequest()}
	merge := PullRequestMergeRequest{MintRequest: validMintRequest()}
	for name, call := range map[string]func() error{
		"open or update": func() error { _, err := p.Sync(ctx, prRequest("t", "b")); return err },
		"comment":        func() error { _, err := p.Comment(ctx, comment); return err },
		"mark ready":     func() error { _, err := p.MarkReady(ctx, ready); return err },
		"merge":          func() error { _, err := p.Merge(ctx, merge); return err },
	} {
		var typed *PullRequestError
		if err := call(); !errors.As(err, &typed) || typed.Code != PullRequestForbidden || !strings.Contains(typed.Message, "only reviews") {
			t.Errorf("%s = %v, want forbidden", name, err)
		}
	}
	if forge.calls != 0 || forge.mergeCalls != 0 || len(forge.moved) != 0 || len(forge.readied) != 0 {
		t.Fatalf("a refused verb reached GitHub: %+v", forge)
	}

	gh, audit := &fakeSessionGitHub{}, &auditRecorder{}
	active := reviewSession()
	m := &Minter{GitHub: gh, Connections: fakeConnections{row: store.GitConnection{WorkspaceID: "tea-a", InstallationID: 42, AccountLogin: "octo"}},
		Sessions: fakeSessions{session: active}, Environments: noEnvironment, Audit: audit}
	if got, err := m.Mint(ctx, validMintRequest()); err != nil || got.Token != "ghs_read" || gh.calls != 0 || gh.readCalls != 1 {
		t.Fatalf("the Git credential = %+v %v, minted %+v; want the read-only one", got, err, gh)
	}
	if got, err := m.MintGitHubRead(ctx, validMintRequest()); err != nil || got.Token != "ghs_api_read" {
		t.Fatalf("a gh read = %+v %v", got, err)
	}
	if got, err := m.MintGitHubWrite(ctx, validMintRequest()); !errors.Is(err, ErrForbidden) || got.Token != "" || gh.apiWriteCalls != 0 {
		t.Fatalf("a gh write = %+v %v, minted %+v; want it refused", got, err, gh)
	}
	if last := audit.events[len(audit.events)-1]; last.Verb != AuditVerbMintGitHubWriteCredential || last.Outcome != core.AuditDenied {
		t.Fatalf("audit = %+v", last)
	}
}

// The signed hop end to end: typed refusals cross it, another verb's
// signature does not open this one, and a captured request does not replay.
func TestReviewHandlerAndClientRoundTrip(t *testing.T) {
	secret := []byte("secret")
	forge, sessions := reviewForge(), &prSessions{session: reviewSession()}
	api := httptest.NewServer(&PullRequestReviewHandler{Secret: secret, PullRequests: newPullRequester(forge, sessions, nil), Nonce: &fakeNonceClaimer{}})
	defer api.Close()
	client := &PullRequestReviewClient{URL: api.URL, Secret: secret, HTTP: api.Client()}
	if got, err := client.Review(context.Background(), reviewRequest(PullRequestReviewComment{Path: "a.go", Line: 1, Body: "b"})); err != nil || got.Number != 8 ||
		len(forge.reviews) != 1 || len(forge.reviews[0].draft.Comments) != 1 {
		t.Fatalf("review = %+v %v", got, err)
	}
	_, err := client.Review(context.Background(), reviewRequest())
	wantReviewCode(t, err, PullRequestAlreadyReviewed, http.StatusConflict)
	_, err = (&PullRequestReviewClient{URL: api.URL, Secret: []byte("wrong"), HTTP: api.Client()}).Review(context.Background(), reviewRequest())
	wantReviewCode(t, err, PullRequestForbidden, http.StatusForbidden)

	sessions.session.Turns = 2
	req := reviewRequest()
	req.Kind, req.Nonce = PullRequestReviewKind, newNonce()
	raw, _ := json.Marshal(req)
	if r := postSigned(t, api.URL, secret, raw, raw); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("bare-body MAC status = %d, want 401", r.StatusCode)
	}
	if r := postSigned(t, api.URL, secret, raw, kindMACInput(PullRequestCommentKind, raw)); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("another verb's MAC status = %d, want 401", r.StatusCode)
	}
	if r := postSigned(t, api.URL, secret, raw, kindMACInput(PullRequestReviewKind, raw)); r.StatusCode != http.StatusOK {
		t.Fatalf("signed envelope status = %d", r.StatusCode)
	}
	sessions.session.Turns = 3
	if r := postSigned(t, api.URL, secret, raw, kindMACInput(PullRequestReviewKind, raw)); r.StatusCode != http.StatusUnauthorized || len(forge.reviews) != 2 {
		t.Fatalf("replay status = %d with %d reviews, want 401 and 2", r.StatusCode, len(forge.reviews))
	}
}
