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

package registrycreds

import (
	"context"
	"errors"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// credentialInPG is a service over the real store, on a pool of maxConns
// connections, and a credential of a workspace of its own.
func credentialInPG(t *testing.T, maxConns int32) (svc *Service, pg *store.PGStore, kv *fakeSecretKV, ctx context.Context, id string) {
	t.Helper()
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	if err := store.Migrate(uri); err != nil {
		t.Fatal(err)
	}
	cfg, err := pgxpool.ParseConfig(uri)
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns = maxConns
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	pg = store.NewPGStore(pool)
	workspace, err := pg.CreateWorkspace(context.Background(), "creds-"+ids.New(ids.Workspace), store.PlanHobby, "user-a")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pg.DeleteTenant(context.Background(), workspace.ID) })
	svc, _, kv = newTestService()
	svc.Store = pg
	svc.Workspace = coretest.Workspaces{workspace.ID}
	ctx = core.WithIdentity(t.Context(), core.Identity{Subject: "user-a", Method: "session"})
	created, err := svc.Create(ctx, CreateRequest{Host: "ghcr.io", Name: "pulls", Username: "old", Secret: "old-token"})
	if err != nil {
		t.Fatal(err)
	}
	return svc, pg, kv, ctx, created.ID
}

// readTogether makes the first two updates read the credential before either
// writes it.
type readTogether struct {
	*store.PGStore
	arrived atomic.Int32
	both    chan struct{}
}

func (r *readTogether) GetRegistryCredential(ctx context.Context, workspaceID, id string) (store.RegistryCredential, error) {
	c, err := r.PGStore.GetRegistryCredential(ctx, workspaceID, id)
	if n := r.arrived.Add(1); n == 2 {
		close(r.both)
	}
	select {
	case <-r.both:
	case <-time.After(20 * time.Second): // an update that never reads must not hang the suite
	}
	return c, err
}

// w34-routine/632: two updates that each change another field of one
// credential, from the same read, are both saved, and the later answers both. A
// new username stays with the token it came with.
func TestUpdatesAtOnceOfOneCredentialKeepEachOthersFieldsPG(t *testing.T) {
	svc, pg, kv, ctx, _ := credentialInPG(t, 8)
	name, username, token, expiry := "renamed", "new", "new-token", "2030-06-15T12:00:00Z"
	fields := map[string]UpdateRequest{
		"name":               {Name: &name},
		"username and token": {Username: &username, Secret: &token},
		"expiry":             {ExpiresAtRaw: &expiry},
	}
	for first, one := range fields {
		for second, two := range fields {
			if first >= second {
				continue
			}
			t.Run(first+" with "+second, func(t *testing.T) {
				svc.Store = pg
				created, err := svc.Create(ctx, CreateRequest{Host: "ghcr.io", Name: "pulls", Username: "old", Secret: "old-token"})
				if err != nil {
					t.Fatal(err)
				}
				svc.Store = &readTogether{PGStore: pg, both: make(chan struct{})}
				var answers [2]CredentialView
				var errs [2]error
				var wg sync.WaitGroup
				for i, req := range []UpdateRequest{one, two} {
					wg.Go(func() { answers[i], errs[i] = svc.Update(ctx, created.ID, req) })
				}
				wg.Wait()
				if err := errors.Join(errs[:]...); err != nil {
					t.Fatal(err)
				}
				want := created
				wantToken := "old-token"
				for _, req := range []UpdateRequest{one, two} {
					if req.Name != nil {
						want.Name = name
					}
					if req.Username != nil {
						want.Username, wantToken = username, token
					}
					if req.ExpiresAtRaw != nil {
						want.ExpiresAt = expiry
					}
				}
				same := func(got CredentialView) bool {
					return got.Name == want.Name && got.Username == want.Username && got.ExpiresAt == want.ExpiresAt
				}
				if row, err := svc.Get(ctx, created.ID); err != nil || !same(row) {
					t.Errorf("the credential = %+v, %v; want %+v", row, err, want)
				}
				if !same(answers[0]) && !same(answers[1]) {
					t.Errorf("the answers = %+v and %+v; want the later to have both changes, %+v", answers[0], answers[1], want)
				}
				if got := kv.m[secretPath(created.OwnerID, created.ID)]["password"]; got != wantToken {
					t.Errorf("the token = %q, want %q", got, wantToken)
				}
			})
		}
	}
}

// slowSecretKV stores a token only once release is closed.
type slowSecretKV struct {
	*fakeSecretKV
	storing, release chan struct{}
}

func (s *slowSecretKV) Put(ctx context.Context, path string, data map[string]string) error {
	close(s.storing)
	<-s.release
	return s.fakeSecretKV.Put(ctx, path, data)
}

// Updates that wait for one that is storing a token hold no connection of the
// pool meanwhile.
func TestUpdatesThatWaitForATokenLeaveThePoolFreePG(t *testing.T) {
	svc, pg, kv, ctx, id := credentialInPG(t, 2)
	slow := &slowSecretKV{fakeSecretKV: kv, storing: make(chan struct{}), release: make(chan struct{})}
	svc.Secret = slow
	token, name := "new-token", "renamed"
	var wg sync.WaitGroup
	update := func(req UpdateRequest) {
		wg.Go(func() {
			if _, err := svc.Update(ctx, id, req); err != nil {
				t.Error(err)
			}
		})
	}
	update(UpdateRequest{Secret: &token})
	<-slow.storing
	for range 3 {
		update(UpdateRequest{Name: &name})
	}
	time.Sleep(200 * time.Millisecond) // for the three to reach their wait
	soon, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pg.Ping(soon); err != nil {
		t.Errorf("an unrelated query while three updates wait: %v", err)
	}
	close(slow.release)
	wg.Wait()
}
