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

package apps

import (
	"context"
	"errors"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// refusingInbox fails its first enqueue, as an inbox write does while the
// database is away.
type refusingInbox struct {
	GitWebhookInbox
	refuse atomic.Int32
}

func (r *refusingInbox) EnqueueGitWebhookDelivery(ctx context.Context, d store.GitWebhookDelivery) error {
	if r.refuse.Add(-1) >= 0 {
		return errors.New("connection refused")
	}
	return r.GitWebhookInbox.EnqueueGitWebhookDelivery(ctx, d)
}

// Against real PostgreSQL (w37/m1141): a push
// bex refused 503 because its inbox write failed is listed as failed,
// redelivered once by two replicas passing at the same time, stored once and
// deployed once; the next pass redelivers nothing.
func TestPGRedeliveryDeploysAPushRefusedBeforeItWasStored(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	if err := store.Migrate(uri); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	st := store.NewPGStore(pool)
	const secret = "redelivery-app-key"
	if _, err := st.MaintainGitWebhookReplayEpochs(ctx, store.GitWebhookReplayEpochs("", secret), time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM git_webhook_deliveries; DELETE FROM git_webhook_redeliveries; DELETE FROM git_webhook_redelivery_cursor`); err != nil {
		t.Fatal(err)
	}

	repo := id.New(id.Owner)
	cl := fakeClient(autoDeployApp("api", "https://github.com/acme/"+repo))
	svc := &Service{Base: &core.Base{Client: cl, Namespace: "default"}, DomainTraffic: allowDomainTraffic{}}
	h := &GitWebhook{Svc: svc, GitHubSecret: secret, Replays: st}
	inbox := &refusingInbox{GitWebhookInbox: st}
	inbox.refuse.Store(1)
	h.UseInbox(inbox)
	gh := newFakeHookGitHub(t, h)
	gh.heads["acme/"+repo+"@main"] = sha('d')
	stored := func() int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM git_webhook_deliveries`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	if code := gh.deliver("g-pg", "push", appPushBodyFor(t, repo, sha('d'))); code != http.StatusServiceUnavailable {
		t.Fatalf("first attempt => %d, want 503", code)
	}
	if n := stored(); n != 0 {
		t.Fatalf("stored deliveries = %d after the refused write", n)
	}

	replicas := []*Redeliverer{{GitHub: gh, Store: st, Now: gh.now, wait: noWait}, {GitHub: gh, Store: st, Now: gh.now, wait: noWait}}
	var wg sync.WaitGroup
	for range 2 {
		for _, r := range replicas {
			wg.Go(func() {
				if err := r.exclusivePass(ctx); err != nil {
					t.Error(err)
				}
			})
		}
	}
	wg.Wait()
	if got := gh.redeliveries(); len(got) != 1 || got[0] != "g-pg" {
		t.Fatalf("redelivered %v, want g-pg once", got)
	}
	if n := stored(); n != 1 {
		t.Fatalf("stored deliveries = %d, want the redelivery stored once", n)
	}
	if err := h.drainInbox(ctx); err != nil {
		t.Fatal(err)
	}
	app := getApp(t, cl, "api")
	if app.Spec.RestartedAt == "" || app.Spec.BuildCommit != sha('d') {
		t.Fatalf("the redelivered push did not deploy: %+v", app.Spec)
	}

	for _, r := range replicas {
		if err := r.exclusivePass(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.drainInbox(ctx); err != nil {
		t.Fatal(err)
	}
	if got := gh.redeliveries(); len(got) != 1 {
		t.Fatalf("redelivered %v after the push deployed, want g-pg once", got)
	}
	if got := getApp(t, cl, "api"); got.ResourceVersion != app.ResourceVersion {
		t.Fatal("a later pass deployed the push again")
	}
	_, rows, err := st.LoadGitWebhookRedeliveries(ctx)
	if err != nil || len(rows) != 1 || rows[0].State != store.GitWebhookRedeliveryAnswered || rows[0].Requests != 1 {
		t.Fatalf("state = %+v, %v; want g-pg answered after one request", rows, err)
	}
}
