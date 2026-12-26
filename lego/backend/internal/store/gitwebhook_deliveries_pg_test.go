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
	"errors"
	"testing"
	"time"
)

// w3/m248: the git webhook's delivery queue against real Postgres — the claim
// query keeps each repository's deliveries in order, leases fence a crashed
// worker, and a failed delivery stops holding anything back.

func newDeliveryQueueStore(t *testing.T) *PGStore {
	t.Helper()
	st := newReplayTestStore(t)
	if _, err := st.Pool.Exec(context.Background(), `DELETE FROM git_webhook_deliveries`); err != nil {
		t.Fatal(err)
	}
	return st
}

func queueDelivery(t *testing.T, st *PGStore, repo, body string) {
	t.Helper()
	err := st.EnqueueGitWebhookDelivery(context.Background(), GitWebhookDelivery{
		KeyClass: GitWebhookReplayKeyGitHub, Event: "push", DeliveryKey: "d-" + body, OrderingKey: repo, Body: []byte(body),
	})
	if err != nil {
		t.Fatalf("enqueue %s: %v", body, err)
	}
}

func claimBodies(t *testing.T, st *PGStore, lease time.Duration) map[string]GitWebhookDelivery {
	t.Helper()
	claimed, err := st.ClaimGitWebhookDeliveries(context.Background(), 10, lease, 1<<20)
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	out := map[string]GitWebhookDelivery{}
	for _, d := range claimed {
		out[string(d.Body)] = d
	}
	return out
}

func TestPGGitWebhookDeliveriesRunEachRepositoryInOrder(t *testing.T) {
	st := newDeliveryQueueStore(t)
	ctx := context.Background()
	queueDelivery(t, st, "repo:1", "first")
	queueDelivery(t, st, "repo:1", "second")
	queueDelivery(t, st, "repo:2", "other")

	got := claimBodies(t, st, time.Minute)
	if len(got) != 2 || got["first"].ID == "" || got["other"].ID == "" {
		t.Fatalf("claimed %v, want the oldest of each repository: first and other", keys(got))
	}
	if d := got["first"]; d.Attempts != 1 || d.ClaimGeneration != 1 || d.DeliveryKey != "d-first" || d.Event != "push" || d.KeyClass != GitWebhookReplayKeyGitHub {
		t.Fatalf("claimed delivery = %+v", d)
	}
	if again := claimBodies(t, st, time.Minute); len(again) != 0 {
		t.Fatalf("claimed %v while every eligible delivery was leased", keys(again))
	}

	// The first push is retried later: the second still waits behind it.
	first := got["first"]
	if err := st.RetryGitWebhookDelivery(ctx, first.ID, first.ClaimGeneration, time.Now().Add(time.Hour), "500 internal error"); err != nil {
		t.Fatal(err)
	}
	if err := st.CompleteGitWebhookDelivery(ctx, got["other"].ID, got["other"].ClaimGeneration); err != nil {
		t.Fatal(err)
	}
	if again := claimBodies(t, st, time.Minute); len(again) != 0 {
		t.Fatalf("claimed %v while the repository's oldest delivery waits for its retry", keys(again))
	}

	// Due again, the first runs before the second.
	if _, err := st.Pool.Exec(ctx, `UPDATE git_webhook_deliveries SET next_attempt_at = clock_timestamp() WHERE id = $1`, first.ID); err != nil {
		t.Fatal(err)
	}
	got = claimBodies(t, st, time.Minute)
	if len(got) != 1 || got["first"].Attempts != 2 || got["first"].ClaimGeneration != 2 {
		t.Fatalf("claimed %v, want first again on its second attempt", got)
	}

	// Giving up on the first frees the second.
	if err := st.FailGitWebhookDelivery(ctx, first.ID, got["first"].ClaimGeneration, "500 internal error"); err != nil {
		t.Fatal(err)
	}
	if got = claimBodies(t, st, time.Minute); len(got) != 1 || got["second"].ID == "" {
		t.Fatalf("claimed %v, want second once first failed", keys(got))
	}
}

func TestPGGitWebhookDeliveryLeaseFencesACrashedWorker(t *testing.T) {
	st := newDeliveryQueueStore(t)
	ctx := context.Background()
	queueDelivery(t, st, "repo:1", "only")

	first := claimBodies(t, st, time.Hour)["only"]
	if first.ID == "" {
		t.Fatal("not claimed")
	}
	if again := claimBodies(t, st, time.Hour); len(again) != 0 {
		t.Fatal("reclaimed inside its lease")
	}
	time.Sleep(20 * time.Millisecond)
	second := claimBodies(t, st, 10*time.Millisecond)["only"]
	if second.ID != first.ID || second.ClaimGeneration != 2 || second.Attempts != 2 {
		t.Fatalf("reclaim after the lease = %+v, want the same delivery on generation 2", second)
	}
	for name, settle := range map[string]func() error{
		"complete": func() error { return st.CompleteGitWebhookDelivery(ctx, first.ID, first.ClaimGeneration) },
		"retry":    func() error { return st.RetryGitWebhookDelivery(ctx, first.ID, first.ClaimGeneration, time.Now(), "x") },
		"fail":     func() error { return st.FailGitWebhookDelivery(ctx, first.ID, first.ClaimGeneration, "x") },
	} {
		if err := settle(); !errors.Is(err, ErrGitWebhookDeliveryLost) {
			t.Errorf("the crashed worker's %s => %v, want ErrGitWebhookDeliveryLost", name, err)
		}
	}
	if err := st.CompleteGitWebhookDelivery(ctx, second.ID, second.ClaimGeneration); err != nil {
		t.Fatalf("current claim's complete: %v", err)
	}
	var n int
	if err := st.Pool.QueryRow(ctx, `SELECT count(*) FROM git_webhook_deliveries`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("rows after complete = %d (%v), want 0", n, err)
	}
}

func TestPGGitWebhookDeliveryDedupeAndPrune(t *testing.T) {
	st := newDeliveryQueueStore(t)
	ctx := context.Background()
	queueDelivery(t, st, "repo:1", "same")
	queueDelivery(t, st, "repo:1", "same") // a redelivery while it waits
	var n int
	if err := st.Pool.QueryRow(ctx, `SELECT count(*) FROM git_webhook_deliveries`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("rows after a redelivery = %d (%v), want 1", n, err)
	}

	d := claimBodies(t, st, time.Minute)["same"]
	if err := st.FailGitWebhookDelivery(ctx, d.ID, d.ClaimGeneration, "gave up"); err != nil {
		t.Fatal(err)
	}
	queueDelivery(t, st, "repo:1", "same") // GitHub's manual redeliver after the failure
	if err := st.Pool.QueryRow(ctx, `SELECT count(*) FROM git_webhook_deliveries WHERE state = 'pending'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("waiting rows after redelivering a failed delivery = %d (%v), want 1", n, err)
	}

	if pruned, err := st.PruneGitWebhookDeliveries(ctx, time.Now().Add(-time.Hour)); err != nil || pruned != 0 {
		t.Fatalf("prune before an hour ago = %d (%v), want 0", pruned, err)
	}
	if pruned, err := st.PruneGitWebhookDeliveries(ctx, time.Now().Add(time.Hour)); err != nil || pruned != 1 {
		t.Fatalf("prune = %d (%v), want the one failed row", pruned, err)
	}
	if err := st.Pool.QueryRow(ctx, `SELECT count(*) FROM git_webhook_deliveries`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("rows after prune = %d (%v), want the waiting one kept", n, err)
	}
}

// w2/m1207: a body over the claim's inline size stays in the store until the
// worker has room for it, and only the current claim reads it.
func TestPGGitWebhookDeliveryLeavesALargeBodyInTheStore(t *testing.T) {
	st := newDeliveryQueueStore(t)
	ctx := context.Background()
	queueDelivery(t, st, "repo:1", "small")
	queueDelivery(t, st, "repo:2", "a larger body")

	claimed, err := st.ClaimGitWebhookDeliveries(ctx, 10, time.Minute, int64(len("small")))
	if err != nil || len(claimed) != 2 {
		t.Fatalf("claim => %+v, %v", claimed, err)
	}
	byRepo := map[string]GitWebhookDelivery{}
	for _, d := range claimed {
		byRepo[d.OrderingKey] = d
	}
	if small := byRepo["repo:1"]; string(small.Body) != "small" || small.BodyBytes != 5 {
		t.Fatalf("small delivery = body %q, %d bytes; want its body with its claim", small.Body, small.BodyBytes)
	}
	large := byRepo["repo:2"]
	if large.Body != nil || large.BodyBytes != int64(len("a larger body")) {
		t.Fatalf("large delivery = body %q, %d bytes; want no body and its length", large.Body, large.BodyBytes)
	}
	body, err := st.GitWebhookDeliveryBody(ctx, large.ID, large.ClaimGeneration)
	if err != nil || string(body) != "a larger body" {
		t.Fatalf("body read => %q, %v", body, err)
	}
	if _, err := st.GitWebhookDeliveryBody(ctx, large.ID, large.ClaimGeneration+1); !errors.Is(err, ErrGitWebhookDeliveryLost) {
		t.Fatalf("body read under another claim => %v, want ErrGitWebhookDeliveryLost", err)
	}
}

// The event and delivery headers are unsigned: whatever bytes they carry, the
// delivery is stored rather than refused.
func TestPGGitWebhookDeliveryStoresAnyHeaderBytes(t *testing.T) {
	st := newDeliveryQueueStore(t)
	ctx := context.Background()
	err := st.EnqueueGitWebhookDelivery(ctx, GitWebhookDelivery{
		KeyClass: GitWebhookReplayKeyManual, Event: "push", DeliveryKey: "bad\x00\xff" + string(make([]byte, 400)), Body: []byte("{}"),
	})
	if err != nil {
		t.Fatalf("enqueue with a hostile delivery header: %v", err)
	}
	if err := st.EnqueueGitWebhookDelivery(ctx, GitWebhookDelivery{KeyClass: "other", Body: []byte("{}")}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("unknown key class => %v, want ErrInvalid", err)
	}
	d := claimBodies(t, st, time.Minute)["{}"]
	if d.DeliveryKey != "bad" {
		t.Fatalf("stored delivery key %q, want the header with NUL and invalid UTF-8 removed", d.DeliveryKey)
	}
}

func keys(m map[string]GitWebhookDelivery) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
