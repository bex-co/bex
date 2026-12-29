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

package agentsessions

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/github"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w36/066 against the real store, from GitHub's delivery to the next turn's
// environment: a turn that answers feedback on a pull request reopened after
// bex read it as closed is told it is open, and a late delivery of the close
// changes nothing. A merged one cannot reopen, whatever a delivery says.
func TestFeedbackOnAReopenedPullRequestStartsATurnToldItIsOpen(t *testing.T) {
	const closedAt, commentedAt = "2026-12-24T10:00:00Z", "2026-12-29T04:09:47Z"
	when := func(at string) time.Time {
		parsed, err := time.Parse(time.RFC3339, at)
		if err != nil {
			t.Fatal(err)
		}
		return parsed
	}
	review := map[string]any{
		"action": "submitted", "pull_request": map[string]any{"number": 9, "state": "open", "updated_at": commentedAt},
		"review": map[string]any{"id": 55, "body": "please rename it", "state": "commented", "html_url": "https://github.com/r/55",
			"user": map[string]any{"login": "alice-gh", "id": 101, "type": "User"}},
	}
	suite := map[string]any{"action": "completed", "check_suite": map[string]any{
		"id": 77, "head_sha": "0123456789abcdef0123", "conclusion": "failure", "pull_requests": []any{map[string]any{"number": 9}}}}
	reopened := prDetail("open", false)
	reopened.UpdatedAt = when(commentedAt)

	for _, tc := range []struct {
		name, event  string
		delivery     map[string]any
		stored, want string
	}{
		{"a review on a closed one", "pull_request_review", review, store.PRStateClosed, store.PRStateOpen},
		{"a CI failure on a closed one", "check_suite", suite, store.PRStateClosed, store.PRStateOpen},
		{"a review on a merged one", "pull_request_review", review, store.PRStateMerged, store.PRStateMerged},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newQueueEnv(t)
			ctx := context.Background()
			if err := e.pg.AddMember(ctx, "alice", e.ws, "developer"); err != nil {
				t.Fatal(err)
			}
			if err := e.pg.RecordAgentSessionPullRequest(ctx, e.id, "https://github.com/bex-co/example/pull/9", 9, "0123456789abcdef0123"); err != nil {
				t.Fatal(err)
			}
			if _, err := e.pg.RecordPullRequestState(ctx, []string{e.ws}, "bex-co/example", 9, store.PRStateRead{State: tc.stored, UpdatedAt: when(closedAt)}, when(closedAt), nil); err != nil {
				t.Fatal(err)
			}
			e.settle(t, e.id)

			tc.delivery["installation"] = map[string]any{"id": 42}
			tc.delivery["repository"] = map[string]any{"full_name": "Bex-Co/Example"}
			body, err := json.Marshal(tc.delivery)
			if err != nil {
				t.Fatal(err)
			}
			feedback := &PRFeedback{Sessions: e.svc, Store: e.pg, Identities: fakeGitHubIdentities{ids: map[string]string{"alice": "101"}},
				GitHub: &fakeFeedbackGitHub{permissions: map[string]string{"alice-gh": "write"}, pr: reopened, runs: []github.CheckRun{{Name: "lint", Conclusion: "failure"}}}}
			if n, err := feedback.HandlePRFeedback(ctx, tc.event, body, []string{e.ws}); err != nil || n != 1 {
				t.Fatalf("queued %d, %v", n, err)
			}
			// The close arrives now, five days late.
			late := []byte(`{"action":"closed","pull_request":{"number":9,"state":"closed","updated_at":"` + closedAt + `"},"repository":{"full_name":"bex-co/example"}}`)
			if err := (&PRStates{Store: e.pg}).HandlePullRequestEvent(ctx, late, []string{e.ws}); err != nil {
				t.Fatal(err)
			}
			if err := feedback.RunOnce(ctx); err != nil {
				t.Fatal(err)
			}
			if got := e.lc.driverEnv; got["BEX_AGENT_TURN"] != "2" || got["BEX_AGENT_PR_NUMBER"] != "9" || got["BEX_AGENT_PR_STATE"] != tc.want {
				t.Fatalf("turn %s is told pull request #%s is %q, want turn 2 told #9 is %q", got["BEX_AGENT_TURN"], got["BEX_AGENT_PR_NUMBER"], got["BEX_AGENT_PR_STATE"], tc.want)
			}
			if row, err := e.pg.GetAgentSession(ctx, e.id); err != nil || row.PRState != tc.want {
				t.Fatalf("the session reads %q (%v), want %q", row.PRState, err, tc.want)
			}
		})
	}
}
