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

package store

import (
	"context"
	"testing"
	"time"
)

// w37/m1141: the redelivery pass's state against real Postgres.
func TestPGGitWebhookRedeliveriesRoundTrip(t *testing.T) {
	st := newReplayTestStore(t)
	ctx := context.Background()
	if _, err := st.Pool.Exec(ctx, `DELETE FROM git_webhook_redeliveries; DELETE FROM git_webhook_redelivery_cursor`); err != nil {
		t.Fatal(err)
	}
	listedTo, rows, err := st.LoadGitWebhookRedeliveries(ctx)
	if err != nil || !listedTo.IsZero() || len(rows) != 0 {
		t.Fatalf("empty state = %s, %v, %v; want zero, none", listedTo, rows, err)
	}

	at := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	push := GitWebhookRedelivery{GUID: "g-push", Event: "push", AttemptID: 9, AttemptAt: at.Add(time.Minute), StatusCode: 503,
		FailedAt: at, State: GitWebhookRedeliveryFailed}
	ping := GitWebhookRedelivery{GUID: "g-ping", Event: "ping", AttemptID: 3, AttemptAt: at, FailedAt: at.Add(-100 * time.Hour),
		State: GitWebhookRedeliveryExhausted, Requests: 3, RequestedAttemptAt: at}
	if err := st.SaveGitWebhookRedeliveries(ctx, []GitWebhookRedelivery{push, ping}, at.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	// A second save rewrites the row whole and moves the cursor; a zero
	// cursor leaves it.
	push.Requests, push.RequestedAttemptAt = 1, push.AttemptAt
	push.Ref, push.After, push.Owner, push.Repo, push.InstallationID = "refs/heads/main", "abc", "acme", "app", 77
	push.PayloadFailures = 2
	// w2/m1207: a delivery bex answered 4xx is kept as rejected.
	refused := GitWebhookRedelivery{GUID: "g-401", Event: "push", AttemptID: 11, AttemptAt: at, StatusCode: 401,
		FailedAt: at, State: GitWebhookRedeliveryRejected}
	if err := st.SaveGitWebhookRedeliveries(ctx, []GitWebhookRedelivery{push, refused}, at.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveGitWebhookRedeliveries(ctx, nil, time.Time{}); err != nil {
		t.Fatal(err)
	}
	listedTo, rows, err = st.LoadGitWebhookRedeliveries(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !listedTo.Equal(at.Add(2 * time.Minute)) {
		t.Fatalf("listed to %s, want %s", listedTo, at.Add(2*time.Minute))
	}
	got := map[string]GitWebhookRedelivery{}
	for _, r := range rows {
		got[r.GUID] = r
	}
	if p := got["g-push"]; p.Requests != 1 || !p.RequestedAttemptAt.Equal(push.AttemptAt) || p.Ref != "refs/heads/main" ||
		p.After != "abc" || p.Owner != "acme" || p.Repo != "app" || p.InstallationID != 77 || p.StatusCode != 503 ||
		p.AttemptID != 9 || !p.FailedAt.Equal(at) || p.State != GitWebhookRedeliveryFailed || p.PayloadFailures != 2 {
		t.Fatalf("g-push = %+v", p)
	}
	if p := got["g-401"]; p.State != GitWebhookRedeliveryRejected || p.StatusCode != 401 {
		t.Fatalf("g-401 = %+v", p)
	}
	if p := got["g-ping"]; p.State != GitWebhookRedeliveryExhausted || p.Requests != 3 {
		t.Fatalf("g-ping = %+v", p)
	}

	n, err := st.PruneGitWebhookRedeliveries(ctx, at.Add(-96*time.Hour))
	if err != nil || n != 1 {
		t.Fatalf("prune = %d, %v; want the one failing since before", n, err)
	}
	if _, rows, _ = st.LoadGitWebhookRedeliveries(ctx); len(rows) != 2 {
		t.Fatalf("after the prune: %+v", rows)
	}

	bad := push
	bad.State = "lost"
	if err := st.SaveGitWebhookRedeliveries(ctx, []GitWebhookRedelivery{bad}, at.Add(time.Hour)); err == nil {
		t.Fatal("an unknown state was stored")
	}
	if listedTo, _, _ = st.LoadGitWebhookRedeliveries(ctx); !listedTo.Equal(at.Add(2 * time.Minute)) {
		t.Fatalf("a refused save moved the cursor to %s", listedTo)
	}
}
