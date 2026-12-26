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
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/github"
)

// The pull-request review verb (ADR047 D11) is how a session a `/bex review`
// comment started hands its work back: one review a turn, with inline
// findings, on the one pull request the session record names. It is the only
// change such a session can make on GitHub. Its Git credential reads, it gets
// no `gh` write credential (mint.go), and every other pull-request verb and
// the child-session verb refuse it, so nothing in the pull request's text can
// make it push, comment elsewhere or merge. The sandbox sends the summary, the
// inline comments and the commit they were written against; the repository
// and pull request come from the durable session record.

const (
	// PullRequestReviewProxySegment is the path tail that turns a Git proxy
	// URL (ProxyRepositoryURL) into the gateway review verb:
	// POST /git/<ns>/<sid>/<repo>/<branch>/pull-request/review.
	PullRequestReviewProxySegment = PullRequestProxySegment + "/review"
	// InternalPullRequestReviewPath lives only on bex-api's cluster-internal
	// :8091 listener, beside InternalPullRequestPath.
	InternalPullRequestReviewPath = "/v1/agent-session-pull-request-reviews"

	// PullRequestReviewKind tags the envelope, and its MAC domain, as this
	// verb's.
	PullRequestReviewKind = "pull-request-review"

	// AuditVerbPullRequestReview records every review decision, on both hops.
	AuditVerbPullRequestReview = "agentsessions.PullRequestReview"

	// PullRequestAlreadyReviewed refuses a second review in one turn.
	PullRequestAlreadyReviewed = "already_reviewed"

	// MaxPullRequestReviewComments bounds one review's inline comments.
	MaxPullRequestReviewComments = 50

	reviewSideNew = "RIGHT"
	reviewSideOld = "LEFT"
)

// NewPullRequestReviewError builds a typed refusal of the review verb with the
// code's standard status and hint. It shares the PR verb's codes, shape and
// writer (WritePullRequestError).
func NewPullRequestReviewError(code, message string) *PullRequestError {
	status, hint := http.StatusBadGateway, "Retry once later; if it keeps failing, put the whole review in your final reply."
	switch code {
	case PullRequestAlreadyReviewed:
		status, hint = http.StatusConflict, "Do not call this tool again in this turn; put anything you missed in your final reply."
	case PullRequestInvalidRequest:
		status, hint = http.StatusUnprocessableEntity, "An inline comment's line must be part of the pull request's diff. Fix the comment the message names, or move its text into \"body\", and call this tool again."
	case PullRequestTooLarge:
		status, hint = http.StatusRequestEntityTooLarge, fmt.Sprintf("Keep the most important findings: at most %d inline comments, and the whole review under %d KiB.", MaxPullRequestReviewComments, MaxPullRequestRequestBytes>>10)
	case PullRequestForbidden:
		status, hint = http.StatusForbidden, "Only a session started by `/bex review` can post a review here, on its own pull request, while it is running."
	case PullRequestClosed:
		status, hint = http.StatusConflict, "The pull request was closed or merged, so nothing was posted. Put the review in your final reply."
	case PullRequestNotPermitted:
		status, hint = http.StatusForbidden, "GitHub does not let the bex GitHub App review pull requests in this repository. Do not retry; tell the user, and put the whole review in your final reply."
	case PullRequestRateLimited:
		status, hint = http.StatusTooManyRequests, "Wait and call this tool again later; do not call it in a loop."
	case PullRequestUnavailable:
		status, hint = http.StatusServiceUnavailable, "The review service is unavailable; put the whole review in your final reply."
	}
	return &PullRequestError{Status: status, Code: code, Message: message, Hint: hint}
}

// PullRequestReviewComment is one inline finding: on Line of Path, or on
// StartLine to Line. Side LEFT names a line of the old file; the default,
// RIGHT, one of the new file.
type PullRequestReviewComment struct {
	Path      string `json:"path"`
	Line      int    `json:"line"`
	StartLine int    `json:"startLine,omitempty"`
	Side      string `json:"side,omitempty"`
	Body      string `json:"body"`
}

// PullRequestReviewContent is the sandbox's whole say in a review.
type PullRequestReviewContent struct {
	// CommitSHA is the pull request commit the review was written against.
	CommitSHA string                     `json:"commitSha"`
	Body      string                     `json:"body"`
	Comments  []PullRequestReviewComment `json:"comments,omitempty"`
}

// Validate enforces the content caps on both hops.
func (c PullRequestReviewContent) Validate() *PullRequestError {
	if !core.ValidCommitSHA(c.CommitSHA) {
		return NewPullRequestReviewError(PullRequestInvalidRequest, "commitSha must be the full commit the review was written against")
	}
	if !core.ValidText(c.Body) || strings.TrimSpace(c.Body) == "" {
		return NewPullRequestReviewError(PullRequestInvalidRequest, "body is required and must be valid UTF-8 text")
	}
	if len(c.Body) > MaxPullRequestCommentBytes {
		return NewPullRequestReviewError(PullRequestTooLarge, fmt.Sprintf("body exceeds %d bytes", MaxPullRequestCommentBytes))
	}
	if len(c.Comments) > MaxPullRequestReviewComments {
		return NewPullRequestReviewError(PullRequestTooLarge, fmt.Sprintf("%d inline comments exceed the limit of %d", len(c.Comments), MaxPullRequestReviewComments))
	}
	for i, comment := range c.Comments {
		if message := comment.invalid(); message != "" {
			return NewPullRequestReviewError(PullRequestInvalidRequest, fmt.Sprintf("comments[%d]: %s", i, message))
		}
	}
	return nil
}

func (c PullRequestReviewComment) invalid() string {
	switch {
	case !core.ValidText(c.Path) || !fs.ValidPath(c.Path) || c.Path == ".":
		return "path must be a file's path from the repository root"
	case c.Line <= 0:
		return "line must be a positive line number"
	case c.StartLine < 0 || c.StartLine > c.Line:
		return "startLine must be a line at or before line"
	case c.Side != "" && c.Side != reviewSideNew && c.Side != reviewSideOld:
		return "side must be RIGHT (the new file) or LEFT (the old file)"
	case !core.ValidText(c.Body) || strings.TrimSpace(c.Body) == "":
		return "body is required and must be valid UTF-8 text"
	}
	return ""
}

// draft is the review as GitHub takes it, with body in place of the agent's.
func (c PullRequestReviewContent) draft(body string) github.ReviewDraft {
	out := github.ReviewDraft{CommitSHA: c.CommitSHA, Body: body, Comments: make([]github.ReviewDraftComment, 0, len(c.Comments))}
	for _, comment := range c.Comments {
		inline := github.ReviewDraftComment{Path: comment.Path, Line: comment.Line, Side: comment.Side, Body: comment.Body}
		if inline.Side == "" {
			inline.Side = reviewSideNew
		}
		if comment.StartLine > 0 && comment.StartLine < comment.Line {
			inline.StartLine, inline.StartSide = comment.StartLine, inline.Side
		}
		out.Comments = append(out.Comments, inline)
	}
	return out
}

// PullRequestReviewRequest is the signed, kind-tagged gateway→bex-api
// request: the Pod-verified session identity plus the sandbox's review.
type PullRequestReviewRequest struct {
	Kind string `json:"kind"`
	MintRequest
	PullRequestReviewContent
}

// PullRequestReviewResponse is what the sandbox receives. It never carries a
// token.
type PullRequestReviewResponse struct {
	URL    string `json:"url"`
	Number int    `json:"number"`
}

func (r PullRequestReviewRequest) verbKind() string { return r.Kind }

// Review posts the session's one review of this turn on the pull request it
// was started to review, as a comment review: it never approves or requests
// changes. Every refusal is a *PullRequestError.
func (p *PullRequester) Review(ctx context.Context, req PullRequestReviewRequest) (response PullRequestReviewResponse, err error) {
	auditRepository := ""
	defer func() { p.audit(ctx, AuditVerbPullRequestReview, req.MintRequest, auditRepository, err) }()
	if p.GitHub == nil || p.Connections == nil || p.Sessions == nil {
		return PullRequestReviewResponse{}, NewPullRequestReviewError(PullRequestUnavailable, "pull request reviews are not configured")
	}
	if req.Workspace == "" || req.SessionID == "" || req.PodName == "" || req.PodUID == "" {
		return PullRequestReviewResponse{}, NewPullRequestReviewError(PullRequestForbidden, "incomplete verified identity")
	}
	if invalid := req.PullRequestReviewContent.Validate(); invalid != nil {
		return PullRequestReviewResponse{}, invalid
	}
	target, refusal := p.liveTarget(ctx, req.MintRequest, NewPullRequestReviewError)
	auditRepository = target.repository
	if refusal != nil {
		return PullRequestReviewResponse{}, refusal
	}
	session := target.session
	if !session.IsReview() {
		return PullRequestReviewResponse{}, NewPullRequestReviewError(PullRequestForbidden, "this session was not started to review a pull request")
	}
	number := session.ReviewPR
	auditRepository = PullRequestAuditName(target.repository, number)
	if session.IsForkReview() {
		// The commit checked when the session started, whatever the sandbox says.
		req.CommitSHA = session.ReviewForkSHA
	}
	pr, err := p.GitHub.GetPullRequest(ctx, target.installationID, target.owner, target.name, number)
	if err != nil {
		return PullRequestReviewResponse{}, NewPullRequestReviewError(PullRequestUpstreamError, fmt.Sprintf("GitHub could not read pull request #%d", number))
	}
	if pr.Number != number || !strings.EqualFold(pr.BaseRepo, target.repository) {
		return PullRequestReviewResponse{}, NewPullRequestReviewError(PullRequestUpstreamError, "GitHub returned a different pull request than the one this session reviews")
	}
	if pr.State != "open" {
		return PullRequestReviewResponse{}, NewPullRequestReviewError(PullRequestClosed, fmt.Sprintf("pull request #%d is no longer open", number))
	}
	// Taken before the call, so two calls at once post one review, and given
	// back only when GitHub said it took none.
	turn, claimed, err := p.Sessions.ClaimAgentSessionReview(ctx, session.ID)
	if err != nil {
		return PullRequestReviewResponse{}, NewPullRequestReviewError(PullRequestUnavailable, "the review could not be recorded")
	}
	if !claimed {
		return PullRequestReviewResponse{}, NewPullRequestReviewError(PullRequestAlreadyReviewed, fmt.Sprintf("this turn already sent its review of pull request #%d", number))
	}
	body := withAgentFooter(req.Body, commentFooterAttribution, sessionProfile(session), sessionDashboardURL(p.DashboardURL, session.ID), session.ID)
	url, err := p.GitHub.CreateCommentReview(ctx, target.installationID, target.owner, target.name, number, req.draft(body))
	if err != nil {
		refused, posted := reviewRefusal(err)
		if !posted {
			if releaseErr := p.Sessions.ReleaseAgentSessionReview(context.WithoutCancel(ctx), session.ID, turn); releaseErr != nil {
				log.Printf("agent-session pull request review: release failed (session=%s): %v", session.ID, releaseErr)
			}
		}
		return PullRequestReviewResponse{}, refused
	}
	if url == "" {
		url = pr.HTMLURL
	}
	return PullRequestReviewResponse{URL: url, Number: number}, nil
}

// reviewRefusal maps a review GitHub did not confirm, and reports whether
// GitHub may have posted it all the same: a timeout, a cut connection or a 5xx
// does not say, and a retry of one it took would post a second review. 422 is
// a comment outside the diff or a commit the pull request does not have, which
// the agent can fix.
func reviewRefusal(err error) (refused *PullRequestError, maybePosted bool) {
	var apiErr *github.APIError
	switch {
	case errors.Is(err, github.ErrPermissionNotGranted):
		return NewPullRequestReviewError(PullRequestNotPermitted, "the bex GitHub App's installation has not granted Pull requests write for this repository"), false
	case !errors.As(err, &apiErr) || apiErr.Status >= http.StatusInternalServerError:
		refused = NewPullRequestReviewError(PullRequestUpstreamError, "GitHub did not say whether it took the review")
		refused.Hint = "Do not call this tool again in this turn: the review may be on the pull request. Put the whole review in your final reply."
		return refused, true
	case apiErr.RateLimited:
		return NewPullRequestReviewError(PullRequestRateLimited, "GitHub's rate limit for the bex GitHub App is exhausted"), false
	case apiErr.Status == http.StatusUnprocessableEntity:
		return NewPullRequestReviewError(PullRequestInvalidRequest, githubSaid(github.APIErrorMessage(err), "the review was refused as invalid")), false
	case apiErr.Status == http.StatusForbidden:
		return NewPullRequestReviewError(PullRequestNotPermitted, githubSaid(github.APIErrorMessage(err), "GitHub refused the bex GitHub App")), false
	}
	return NewPullRequestReviewError(PullRequestUpstreamError, "GitHub refused the review"), false
}

// PullRequestReviewHandler authenticates the gateway→bex-api review request.
// It is mounted only on :8091 and never under the public bex-api router.
type PullRequestReviewHandler struct {
	Secret       []byte
	PullRequests *PullRequester
	// Nonce is not optional: a replay inside the clock skew is refused before
	// it could spend the turn's one review.
	Nonce NonceClaimer
	Now   func() time.Time
}

func (h *PullRequestReviewHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var run func(context.Context, PullRequestReviewRequest) (PullRequestReviewResponse, error)
	if h.PullRequests != nil {
		run = h.PullRequests.Review
	}
	serveKindedVerb(w, r, h.Secret, h.Nonce, h.Now, PullRequestReviewKind, NewPullRequestReviewError, run)
}

// PullRequestReviewClient is the gateway's HMAC-authenticated caller for the
// internal review verb.
type PullRequestReviewClient struct {
	URL    string
	Secret []byte
	HTTP   *http.Client
	Now    func() time.Time
}

// Review forwards a Pod-verified review. Every failure is a *PullRequestError
// safe to relay to the sandbox.
func (c *PullRequestReviewClient) Review(ctx context.Context, req PullRequestReviewRequest) (PullRequestReviewResponse, error) {
	req.Kind, req.Nonce = PullRequestReviewKind, newNonce()
	var out PullRequestReviewResponse
	if refusal := postKindedVerb(ctx, c.URL, c.Secret, c.Now, c.HTTP, PullRequestReviewKind, req, NewPullRequestReviewError, &out,
		func() bool { return out.URL != "" && out.Number > 0 }); refusal != nil {
		return PullRequestReviewResponse{}, refusal
	}
	return out, nil
}
