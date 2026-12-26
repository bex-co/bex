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
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

func TestWithTenantAdvisoryLockSerializesSameWorkspace(t *testing.T) {
	st := newReplayTestStore(t)
	ctx := context.Background()
	firstEntered := make(chan struct{})
	releaseFirst := make(chan struct{})
	firstDone := make(chan error, 1)
	go func() {
		firstDone <- st.WithTenantAdvisoryLock(ctx, "tea-api-key-quota", func() error {
			close(firstEntered)
			<-releaseFirst
			return nil
		})
	}()
	<-firstEntered

	secondEntered := make(chan struct{})
	secondDone := make(chan error, 1)
	go func() {
		secondDone <- st.WithTenantAdvisoryLock(ctx, "tea-api-key-quota", func() error {
			close(secondEntered)
			return nil
		})
	}()
	select {
	case <-secondEntered:
		t.Fatal("second callback entered before first transaction released its lock")
	case <-time.After(100 * time.Millisecond):
	}
	close(releaseFirst)
	if err := <-firstDone; err != nil {
		t.Fatalf("first lock: %v", err)
	}
	select {
	case <-secondEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("second callback did not enter after first lock released")
	}
	if err := <-secondDone; err != nil {
		t.Fatalf("second lock: %v", err)
	}
}

// w8/m46: one app's deploy triggers serialize across bex-api replicas, and a
// different app's trigger never waits on them.
func TestWithAppAdvisoryLockSerializesOneApp(t *testing.T) {
	st := newReplayTestStore(t)
	ctx := context.Background()
	firstEntered, releaseFirst := make(chan struct{}), make(chan struct{})
	firstDone := make(chan error, 1)
	go func() {
		firstDone <- st.WithAppAdvisoryLock(ctx, "srv-race", func() error {
			close(firstEntered)
			<-releaseFirst
			return nil
		})
	}()
	<-firstEntered

	if err := st.WithAppAdvisoryLock(ctx, "srv-other", func() error { return nil }); err != nil {
		t.Fatalf("another app's trigger: %v", err)
	}
	secondEntered := make(chan struct{})
	secondDone := make(chan error, 1)
	go func() {
		secondDone <- st.WithAppAdvisoryLock(ctx, "srv-race", func() error {
			close(secondEntered)
			return nil
		})
	}()
	select {
	case <-secondEntered:
		t.Fatal("second trigger entered while the first held the app's lock")
	case <-time.After(100 * time.Millisecond):
	}
	close(releaseFirst)
	if err := <-firstDone; err != nil {
		t.Fatalf("first lock: %v", err)
	}
	select {
	case <-secondEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("second trigger did not enter after the first released")
	}
	if err := <-secondDone; err != nil {
		t.Fatalf("second lock: %v", err)
	}
}

// newPoolTestStore is a store whose query pool holds maxConns connections, and
// a context that ends the test's wait when the pool starves.
func newPoolTestStore(t *testing.T, maxConns int32) (*PGStore, context.Context) {
	t.Helper()
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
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
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	return NewPGStore(pool), ctx
}

// queryPool asks the store's query pool for a connection, as a pass's own
// reads and writes do.
func queryPool(ctx context.Context, st *PGStore) error {
	var one int
	return st.Pool.QueryRow(ctx, `SELECT 1`).Scan(&one)
}

// w36/015: a pass asks the query pool for connections while it holds its lock,
// so more passes at once than the pool has connections must still finish, and
// must leave the pool to everyone else meanwhile. bex-api starts seven passes
// at boot.
func TestRunExclusiveLeavesTheQueryPoolFree(t *testing.T) {
	const passes = 8
	st, ctx := newPoolTestStore(t, 4)
	entered := make(chan struct{}, passes)
	proceed := make(chan struct{})
	errs := make(chan error, passes)
	for i := range passes {
		go func() {
			ran, err := st.RunExclusive(ctx, fmt.Sprintf("w36-015-pass-%d", i), func(ctx context.Context) error {
				entered <- struct{}{}
				select {
				case <-proceed:
				case <-ctx.Done():
					return ctx.Err()
				}
				return queryPool(ctx, st)
			})
			if err == nil && !ran {
				err = errors.New("the pass did not run, and no other holds its name")
			}
			errs <- err
		}()
	}
	for i := range passes {
		select {
		case <-entered:
		case <-ctx.Done():
			t.Fatalf("only %d of %d passes got their lock", i, passes)
		}
	}
	if err := queryPool(ctx, st); err != nil {
		t.Fatalf("an unrelated query while %d passes run: %v", passes, err)
	}
	close(proceed)
	for range passes {
		if err := <-errs; err != nil {
			t.Errorf("pass: %v", err)
		}
	}
}

// One name runs once at a time, in this process as across replicas, and is
// free again as soon as the pass returns.
func TestRunExclusiveRunsOneNameAtATime(t *testing.T) {
	st, ctx := newPoolTestStore(t, 1)
	const name = "w36-015-one-name"
	boom := errors.New("boom")
	ran, err := st.RunExclusive(ctx, name, func(ctx context.Context) error {
		again, err := st.RunExclusive(ctx, name, func(context.Context) error { return nil })
		if again || err != nil {
			t.Errorf("a second pass while the first runs: ran %v, %v; want neither", again, err)
		}
		return boom
	})
	if !ran || !errors.Is(err, boom) {
		t.Fatalf("first pass: ran %v, %v; want its own error", ran, err)
	}
	if ran, err := st.RunExclusive(ctx, name, func(context.Context) error { return nil }); !ran || err != nil {
		t.Fatalf("a pass after the first returned: ran %v, %v", ran, err)
	}
}

// w36/015: a request holds its lock while its reads and writes ask the query
// pool for connections. Callers past the pool's size must finish, one lock
// held inside another included (a Blueprint apply holds the workspace's, then
// the service's domain lock, then its deploy trigger's), and leave the pool to
// everyone else meanwhile. An environment group's content lock is one of them
// (w36/027): a second lock under it stays on its connection, so callers that
// each take one cannot run out of connections and wait on each other.
func TestRequestLocksLeaveTheQueryPoolFree(t *testing.T) {
	const callers = 8
	type lock func(st *PGStore, ctx context.Context, id string, fn func() error) error
	nested := func(st *PGStore, ctx context.Context, id string, fn func() error) error {
		return st.WithTenantAdvisoryLock(ctx, id, func() error {
			return st.WithServingDomainLock(ctx, id, func() error {
				return st.WithAppAdvisoryLock(ctx, id, fn)
			})
		})
	}
	group := func(take func(*PGStore, context.Context, string, func(context.Context) error) error) lock {
		return func(st *PGStore, ctx context.Context, id string, fn func() error) error {
			return take(st, ctx, id, func(ctx context.Context) error {
				return take(st, ctx, id+"-second", func(context.Context) error { return fn() })
			})
		}
	}
	for name, take := range map[string]lock{
		"workspace":                 (*PGStore).WithTenantAdvisoryLock,
		"serving domain":            (*PGStore).WithServingDomainLock,
		"trigger":                   (*PGStore).WithAppAdvisoryLock,
		"environment":               (*PGStore).WithEnvironmentLock,
		"network isolation":         (*PGStore).WithIsolationLock,
		"nested":                    nested,
		"environment group":         group((*PGStore).WithEnvGroupContentLock),
		"environment group, shared": group((*PGStore).WithEnvGroupContentReadLock),
	} {
		for _, key := range []string{"one key", "a key each"} {
			t.Run(name+", "+key, func(t *testing.T) {
				st, ctx := newPoolTestStore(t, 4)
				// A second holder of these is refused at once instead of waiting.
				refused := map[string]error{"environment group": ErrEnvGroupLocked, "environment": ErrEnvironmentLocked, "network isolation": ErrIsolationLocked}[name]
				if key != "one key" {
					refused = nil
				}
				var wg sync.WaitGroup
				for i := range callers {
					id := "w36-015-shared"
					if key == "a key each" {
						id = fmt.Sprintf("w36-015-%d", i)
					}
					wg.Go(func() {
						if err := take(st, ctx, id, func() error {
							// Time for the other callers to reach their locks.
							time.Sleep(50 * time.Millisecond)
							return queryPool(ctx, st)
						}); err != nil && !(refused != nil && errors.Is(err, refused)) {
							t.Errorf("caller %d: %v", i, err)
						}
					})
				}
				time.Sleep(25 * time.Millisecond)
				if err := queryPool(ctx, st); err != nil {
					t.Errorf("an unrelated query meanwhile: %v", err)
				}
				wg.Wait()
			})
		}
	}
}

// Every write that waits for a workspace's admission lock on a connection of
// the query pool waits only so long, answers the retryable 503, writes nothing,
// and leaves the pool to whoever holds the lock.
func TestWorkspaceLockWaitsAreBounded(t *testing.T) {
	wait := admissionLockWait
	admissionLockWait = 50 * time.Millisecond
	t.Cleanup(func() { admissionLockWait = wait })
	st, ctx := newPoolTestStore(t, 1)
	stamp := uniqueMachineRun()
	admin, member := "lock-admin-"+stamp, "lock-member-"+stamp
	ws, err := st.CreateWorkspace(ctx, "lock-wait-"+stamp, PlanPro, admin)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), ws.ID) })
	if _, err := st.Pool.Exec(ctx, `INSERT INTO tenant_members (tenant_id, subject, role) VALUES ($1, $2, 'admin')`, ws.ID, member); err != nil {
		t.Fatal(err)
	}
	for name, write := range map[string]func() error{
		"a role change":            func() error { return st.UpdateMemberRole(ctx, ws.ID, member, "developer") },
		"a removal":                func() error { return st.RemoveMember(ctx, ws.ID, member) },
		"an account's own removal": func() error { return st.RemoveAccountMember(ctx, ws.ID, member) },
		"an account deletion": func() error {
			_, err := st.BeginAccountDeletion(ctx, member, "lock@example.com", nil)
			return err
		},
		"a new webhook": func() error {
			_, err := st.CreateWebhookEndpoint(ctx, ws.ID, "hook", "https://example.com/hook", "secret", nil, true, admin, 1)
			return err
		},
	} {
		if err := st.WithTenantAdvisoryLock(ctx, ws.ID, func() error {
			err := write()
			var coded *core.CodedError
			if !errors.As(err, &coded) || coded.Code != WorkspaceBusyCode || !errors.Is(err, core.ErrUnavailable) {
				t.Errorf("%s while the workspace is locked = %v, want a 503 %s", name, err, WorkspaceBusyCode)
			}
			return queryPool(ctx, st)
		}); err != nil {
			t.Fatalf("the lock's holder after %s: %v", name, err)
		}
	}
	members, err := st.ListTenantMembers(ctx, ws.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range members {
		if m.Role != "admin" {
			t.Errorf("%s is %s, want the role it had", m.Subject, m.Role)
		}
	}
	if len(members) != 2 {
		t.Errorf("the workspace has %d members, want both", len(members))
	}
	if err := st.UpdateMemberRole(ctx, ws.ID, member, "developer"); err != nil {
		t.Errorf("a role change once the workspace is free: %v", err)
	}
}
