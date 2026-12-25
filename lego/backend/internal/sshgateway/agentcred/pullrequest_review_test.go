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

package agentcred

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/github"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// reviewSessions is credentialSessions with ags-one started by `/bex review`
// on pull request #8.
type reviewSessions struct{ credentialSessions }

func (s reviewSessions) GetAgentSession(ctx context.Context, id string) (store.AgentSession, error) {
	session, err := s.credentialSessions.GetAgentSession(ctx, id)
	session.ReviewPR, session.ReviewHeadRef, session.Turns = 8, "feature/x", 1
	return session, err
}

const okReview = `{"commitSha":"0123456789abcdef0123456789abcdef01234567","body":"One bug.","comments":[{"path":"a.go","line":3,"body":"nil"}]}`

// The gateway's review tail reaches bex-api's review verb for the source
// Pod's own session, and refuses what the sandbox may not say.
func TestPullRequestReviewRoute(t *testing.T) {
	secret := []byte("review-secret")
	forge := &prForge{pr: github.PullRequestDetail{PullRequest: github.PullRequest{Number: 8, State: "open"}, HeadRepo: "octo/repo", BaseRepo: "octo/repo"}}
	pullRequests := &agentsession.PullRequester{GitHub: forge, Connections: credentialConnections{}, Sessions: reviewSessions{}}
	mux := http.NewServeMux()
	mux.Handle(agentsession.InternalPullRequestPath, &agentsession.PullRequestHandler{Secret: secret, PullRequests: pullRequests})
	mux.Handle(agentsession.InternalPullRequestReviewPath, &agentsession.PullRequestReviewHandler{
		Secret: secret, PullRequests: pullRequests, Nonce: &onceNonces{seen: map[string]bool{}},
	})
	api := httptest.NewServer(mux)
	t.Cleanup(api.Close)
	broker, _, audit := prHarness(t)
	broker.PullRequests = &agentsession.PullRequestClient{URL: api.URL + agentsession.InternalPullRequestPath, Secret: secret, HTTP: api.Client()}
	broker.PullRequestReviews = &agentsession.PullRequestReviewClient{URL: api.URL + agentsession.InternalPullRequestReviewPath, Secret: secret, HTTP: api.Client()}

	pullRequest := prURL(t, "tea-a-sandbox", "ags-one", "bex-agent/task-1")
	review := pullRequest + "/review"
	reply := postPR(t, broker, review, "10.0.0.1", "application/json", okReview)
	var got agentsession.PullRequestReviewResponse
	if err := json.Unmarshal([]byte(reply.raw), &got); reply.code != http.StatusOK || err != nil || got.Number != 8 || got.URL != "https://github.com/octo/repo/pull/8#pullrequestreview-1" {
		t.Fatalf("status=%d body=%s err=%v", reply.code, reply.raw, err)
	}
	if len(forge.reviews) != 1 || len(forge.reviews[0].Comments) != 1 || forge.reviews[0].Comments[0].Line != 3 {
		t.Fatalf("posted = %+v", forge.reviews)
	}
	if len(audit.events) != 1 || audit.events[0].Verb != agentsession.AuditVerbPullRequestReview || audit.events[0].Target != "agent-session:ags-one" {
		t.Fatalf("gateway audit = %+v", audit.events)
	}

	for name, tc := range map[string]struct {
		url, ip, body string
		status        int
		code          string
	}{
		"another session's pod":    {review, "10.0.0.2", okReview, http.StatusForbidden, agentsession.PullRequestForbidden},
		"another workspace's pod":  {review, "10.0.0.4", okReview, http.StatusForbidden, agentsession.PullRequestForbidden},
		"another pull request":     {review, "10.0.0.1", `{"commitSha":"0123456789abcdef0123456789abcdef01234567","body":"b","number":9}`, http.StatusUnprocessableEntity, agentsession.PullRequestInvalidRequest},
		"an approval":              {review, "10.0.0.1", `{"commitSha":"0123456789abcdef0123456789abcdef01234567","body":"b","event":"APPROVE"}`, http.StatusUnprocessableEntity, agentsession.PullRequestInvalidRequest},
		"no commit":                {review, "10.0.0.1", `{"body":"b"}`, http.StatusUnprocessableEntity, agentsession.PullRequestInvalidRequest},
		"opening its pull request": {pullRequest, "10.0.0.1", okBody, http.StatusForbidden, agentsession.PullRequestForbidden},
	} {
		if reply := postPR(t, broker, tc.url, tc.ip, "application/json", tc.body); reply.code != tc.status || reply.error.Code != tc.code {
			t.Errorf("%s: status=%d body=%s, want %d %s", name, reply.code, reply.raw, tc.status, tc.code)
		}
	}
	if len(forge.reviews) != 1 || len(forge.heads) != 0 {
		t.Fatalf("a refused request reached GitHub: reviews %d, heads %v", len(forge.reviews), forge.heads)
	}

	broker.PullRequestReviews = nil
	if reply := postPR(t, broker, review, "10.0.0.1", "application/json", okReview); reply.code != http.StatusServiceUnavailable || reply.error.Code != agentsession.PullRequestUnavailable {
		t.Fatalf("without the verb: status=%d body=%s", reply.code, reply.raw)
	}
}
