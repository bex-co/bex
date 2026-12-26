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
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// w3/m248 against real PostgreSQL: the signed intake answers 202 from the
// stored delivery, the worker redeploys, and a worker killed after the work
// leaves a reclaim that meets the replay ledger instead of deploying again.
func TestPGQueuedPushRedeploysOnceAcrossARestart(t *testing.T) {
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
	const secret = "queued-push-key"
	if _, err := st.MaintainGitWebhookReplayEpochs(ctx, store.GitWebhookReplayEpochs(secret, ""), time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM git_webhook_deliveries`); err != nil {
		t.Fatal(err)
	}

	repo := "https://github.com/acme/" + id.New(id.Owner)
	cl := fakeClient(autoDeployApp("api", repo))
	svc := &Service{Base: &core.Base{Client: cl, Namespace: "default"}, DomainTraffic: allowDomainTraffic{}}
	h := &GitWebhook{Svc: svc, Secret: secret, Replays: st}
	h.UseInbox(st)

	push := func(after string) {
		t.Helper()
		body := strings.Replace(string(pushBody(t, repo, "refs/heads/main")), strings.Repeat("a", 40), after, 1)
		if rec := postPushDelivery(t, h, secret, "push", "d-"+after[:4], []byte(body)); rec.Code != http.StatusAccepted {
			t.Fatalf("signed intake => %d: %s", rec.Code, rec.Body)
		}
	}
	queued := func() int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM git_webhook_deliveries`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	push(strings.Repeat("b", 40))
	if n := queued(); n != 1 {
		t.Fatalf("stored deliveries = %d, want 1", n)
	}
	if getApp(t, cl, "api").Spec.RestartedAt != "" {
		t.Fatal("the intake redeployed inside the request")
	}

	// Replica 1 claims the delivery, does the work, and is killed before it
	// settles. Its lease runs out and replica 2 reclaims it.
	claimed, err := st.ClaimGitWebhookDeliveries(ctx, 1, inboxLease, smallWebhookBody)
	if err != nil || len(claimed) != 1 {
		t.Fatalf("claim => %+v, %v", claimed, err)
	}
	h.runQueued(ctx, &deliveryRecorder{}, claimed[0])
	first := getApp(t, cl, "api")
	if first.Spec.RestartedAt == "" || first.Spec.BuildCommit != strings.Repeat("b", 40) {
		t.Fatalf("replica 1 did not deploy the pushed commit: %+v", first.Spec)
	}
	if _, err := pool.Exec(ctx, `UPDATE git_webhook_deliveries SET claimed_at = claimed_at - interval '1 hour'`); err != nil {
		t.Fatal(err)
	}
	if err := h.drainInbox(ctx); err != nil {
		t.Fatal(err)
	}
	// Every App write moves resourceVersion; restartedAt has only second
	// granularity, so it cannot tell two deploys in one second apart.
	if got := getApp(t, cl, "api"); got.ResourceVersion != first.ResourceVersion {
		t.Fatalf("the reclaimed delivery wrote the App again (resourceVersion %s -> %s)", first.ResourceVersion, got.ResourceVersion)
	}
	if n := queued(); n != 0 {
		t.Fatalf("stored deliveries after replica 2 = %d, want 0", n)
	}

	// The next push deploys its own commit.
	push(strings.Repeat("c", 40))
	if err := h.drainInbox(ctx); err != nil {
		t.Fatal(err)
	}
	if got := getApp(t, cl, "api"); got.Spec.BuildCommit != strings.Repeat("c", 40) || got.ResourceVersion == first.ResourceVersion {
		t.Fatalf("the next push did not deploy: %+v", got.Spec)
	}
}
