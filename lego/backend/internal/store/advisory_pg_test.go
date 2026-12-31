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
	"log"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"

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
		firstDone <- st.WithTenantAdvisoryLock(ctx, "tea-api-key-quota", func(context.Context) error {
			close(firstEntered)
			<-releaseFirst
			return nil
		})
	}()
	<-firstEntered

	secondEntered := make(chan struct{})
	secondDone := make(chan error, 1)
	go func() {
		secondDone <- st.WithTenantAdvisoryLock(ctx, "tea-api-key-quota", func(context.Context) error {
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
		firstDone <- st.WithAppAdvisoryLock(ctx, "srv-race", func(context.Context) error {
			close(firstEntered)
			<-releaseFirst
			return nil
		})
	}()
	<-firstEntered

	if err := st.WithAppAdvisoryLock(ctx, "srv-other", func(context.Context) error { return nil }); err != nil {
		t.Fatalf("another app's trigger: %v", err)
	}
	secondEntered := make(chan struct{})
	secondDone := make(chan error, 1)
	go func() {
		secondDone <- st.WithAppAdvisoryLock(ctx, "srv-race", func(context.Context) error {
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

// takeRequestLock is a request-path lock's method.
type takeRequestLock func(st *PGStore, ctx context.Context, id string, fn func(context.Context) error) error

// w36/015: a request holds its lock while its reads and writes ask the query
// pool for connections. Callers past the pool's size must finish, one lock
// held inside another included (a Blueprint apply holds the workspace's, then
// the service's domain lock, then its deploy trigger's), and leave the pool to
// everyone else meanwhile. An environment group's content lock is one of them
// (w36/027): a second lock under it stays on its connection, so callers that
// each take one cannot run out of connections and wait on each other.
func TestRequestLocksLeaveTheQueryPoolFree(t *testing.T) {
	const callers = 8
	nested := func(st *PGStore, ctx context.Context, id string, fn func(context.Context) error) error {
		return st.WithTenantAdvisoryLock(ctx, id, func(ctx context.Context) error {
			return st.WithServingDomainLock(ctx, id, func(ctx context.Context) error {
				return st.WithAppAdvisoryLock(ctx, id, fn)
			})
		})
	}
	group := func(take takeRequestLock) takeRequestLock {
		return func(st *PGStore, ctx context.Context, id string, fn func(context.Context) error) error {
			return take(st, ctx, id, func(ctx context.Context) error {
				return take(st, ctx, id+"-second", fn)
			})
		}
	}
	for name, take := range map[string]takeRequestLock{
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
						if err := take(st, ctx, id, func(ctx context.Context) error {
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

// w36/058: under a request-path lock, only one of a later rank may be taken.
// Any other is refused before it waits for anything, naming both. A group's
// content lock under another group's stays on its connection, so it is no
// second one.
func TestRequestLocksAreTakenInOrder(t *testing.T) {
	st, ctx := newPoolTestStore(t, 4)
	locks := []struct {
		name string
		rank int
		take takeRequestLock
	}{
		{"workspace", 1, (*PGStore).WithTenantAdvisoryLock},
		{"serving domain", 2, (*PGStore).WithServingDomainLock},
		{"deploy trigger", 3, (*PGStore).WithAppAdvisoryLock},
		{"environment group content", 3, (*PGStore).WithEnvGroupContentLock},
		{"environment group content", 3, (*PGStore).WithEnvGroupContentReadLock},
		{"environment access", 3, (*PGStore).WithEnvironmentLock},
		{"network isolation", 3, (*PGStore).WithIsolationLock},
	}
	for i, held := range locks {
		for j, wanted := range locks {
			t.Run(fmt.Sprintf("%s (%d) then %s (%d)", held.name, i, wanted.name, j), func(t *testing.T) {
				// A lock that waited would end with this instead of its refusal.
				ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
				defer cancel()
				ran := false
				err := held.take(st, ctx, "w36-058-held", func(ctx context.Context) error {
					return wanted.take(st, ctx, "w36-058-wanted", func(context.Context) error {
						ran = true
						return nil
					})
				})
				if held.rank < wanted.rank || held.name == wanted.name && held.name == "environment group content" {
					if err != nil || !ran {
						t.Fatalf("in order: ran %v, %v", ran, err)
					}
					return
				}
				want := fmt.Sprintf("%v: %s while holding %s", errRequestLockOrder, wanted.name, held.name)
				if ran || !errors.Is(err, errRequestLockOrder) || err.Error() != want {
					t.Fatalf("out of order: ran %v, %v; want %q", ran, err, want)
				}
			})
		}
	}

	// The context of a callback that has returned holds nothing.
	var kept context.Context
	nothing := func(context.Context) error { return nil }
	if err := st.WithAppAdvisoryLock(ctx, "w36-058-kept", func(ctx context.Context) error {
		kept = ctx
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.WithTenantAdvisoryLock(kept, "w36-058-kept", nothing); err != nil {
		t.Errorf("a lock taken after the one before it was released: %v", err)
	}
}

// Outside tests a wrong order is logged and counted, and the lock is taken: the
// call may well finish. Each lock is compared with every one held, not only
// with the last.
func TestAWrongLockOrderInProductionIsCountedAndRuns(t *testing.T) {
	st, ctx := newPoolTestStore(t, 4)
	if !st.requestLocks.refuseWrongOrder {
		t.Fatal("a store in a test refuses no wrong order")
	}
	st.requestLocks.refuseWrongOrder = false
	var logged strings.Builder
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	registry := prometheus.NewRegistry()
	RegisterLockMetrics(registry)
	// The name BexApiLockOrderWrong reads, there before the first wrong order.
	if n, err := testutil.GatherAndCount(registry, "bex_api_lock_order_violations_total"); err != nil || n != 1 {
		t.Fatalf("registered %d series, %v; want 1", n, err)
	}
	before := testutil.ToFloat64(requestLockOrderViolations)
	ran := false
	if err := st.WithAppAdvisoryLock(ctx, "w36-058-production", func(ctx context.Context) error {
		return st.WithTenantAdvisoryLock(ctx, "w36-058-production", func(ctx context.Context) error {
			return st.WithServingDomainLock(ctx, "w36-058-production", func(context.Context) error {
				ran = true
				return nil
			})
		})
	}); err != nil || !ran {
		t.Fatalf("a wrong order in production: ran %v, %v; want it to finish", ran, err)
	}
	if n := testutil.ToFloat64(requestLockOrderViolations) - before; n != 2 {
		t.Errorf("counted %v wrong orders, want 2", n)
	}
	for _, want := range []string{"workspace while holding deploy trigger", "serving domain while holding deploy trigger", "TestAWrongLockOrderInProductionIsCountedAndRuns"} {
		if !strings.Contains(logged.String(), want) {
			t.Errorf("the log does not name %q:\n%s", want, logged.String())
		}
	}
}

// A change to a workspace's members waits for its lock only so long too, and
// then nothing of it has run: while another call holds that lock, and while
// other workspaces hold every connection there is for one.
func TestWithMembershipLockWaitsOnlySoLong(t *testing.T) {
	wait := admissionLockWait
	admissionLockWait = 50 * time.Millisecond
	t.Cleanup(func() { admissionLockWait = wait })
	st, ctx := newPoolTestStore(t, 1)
	run := uniqueMachineRun()
	refused := func(why string) {
		t.Helper()
		err := st.WithMembershipLock(ctx, "lock-a-"+run, func(context.Context) error {
			t.Errorf("%s: ran without the lock", why)
			return nil
		})
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != WorkspaceBusyCode || !errors.Is(err, core.ErrUnavailable) {
			t.Errorf("%s: %v, want a 503 %s", why, err, WorkspaceBusyCode)
		}
	}
	if err := st.WithTenantAdvisoryLock(ctx, "lock-a-"+run, func(context.Context) error {
		refused("the workspace is locked")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	const conns = 2 // newRequestLocks
	var held, done sync.WaitGroup
	release := make(chan struct{})
	for i := range conns {
		held.Add(1)
		done.Go(func() {
			if err := st.WithTenantAdvisoryLock(ctx, fmt.Sprintf("lock-%d-%s", i, run), func(context.Context) error {
				held.Done()
				<-release
				return nil
			}); err != nil {
				t.Error(err)
			}
		})
	}
	held.Wait()
	refused("no connection is free")
	close(release)
	done.Wait()

	// The wait limits nothing once the lock is held, and what fn answers stands.
	// A machine may need longer than the wait to connect, so try again then.
	failed := errors.New("failed")
	var err error
	for range 100 {
		if err = st.WithMembershipLock(ctx, "lock-a-"+run, func(ctx context.Context) error {
			time.Sleep(2 * admissionLockWait)
			if err := ctx.Err(); err != nil {
				t.Errorf("the wait ended the work: %v", err)
			}
			return failed
		}); !errors.Is(err, core.ErrUnavailable) {
			break
		}
	}
	if !errors.Is(err, failed) {
		t.Errorf("the change's own error came back as %v", err)
	}
}

// Whoever holds a workspace's lock writes its memberships at once, where every
// other caller waits: with the context the holder was given, for that workspace
// alone, and only until the lock is released.
func TestAMembershipWriteIsUnderTheLockItsCallerHolds(t *testing.T) {
	wait := admissionLockWait
	admissionLockWait = 50 * time.Millisecond
	t.Cleanup(func() { admissionLockWait = wait })
	st, ctx := newPoolTestStore(t, 2)
	run := uniqueMachineRun()
	admin, member := "held-admin-"+run, "held-member-"+run
	var ws [2]string
	for i := range ws {
		w, err := st.CreateWorkspace(ctx, fmt.Sprintf("held-%d-%s", i, run), PlanPro, admin)
		if err != nil {
			t.Fatal(err)
		}
		ws[i] = w.ID
		t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), w.ID) })
		if err := st.AddMember(ctx, member, w.ID, "admin"); err != nil {
			t.Fatal(err)
		}
	}
	busy := func(err error) bool {
		var coded *core.CodedError
		return errors.As(err, &coded) && coded.Code == WorkspaceBusyCode
	}
	var kept context.Context
	if err := st.WithTenantAdvisoryLock(ctx, ws[0], func(held context.Context) error {
		kept = held
		if err := st.UpdateMemberRole(ctx, ws[0], member, "developer"); !busy(err) {
			t.Errorf("a write that is not the holder's = %v, want it to wait", err)
		}
		if err := st.UpdateMemberRole(held, ws[0], member, "developer"); err != nil {
			t.Errorf("the holder's role change: %v", err)
		}
		if err := st.RemoveMember(held, ws[0], member); err != nil {
			t.Errorf("the holder's removal: %v", err)
		}
		return st.WithTenantAdvisoryLock(ctx, ws[1], func(context.Context) error {
			if err := st.RemoveMember(held, ws[1], member); !busy(err) {
				t.Errorf("a write to another workspace, which someone else holds = %v, want it to wait", err)
			}
			return nil
		})
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.WithTenantAdvisoryLock(ctx, ws[0], func(context.Context) error {
		if err := st.UpdateMemberRole(context.WithoutCancel(kept), ws[0], admin, "admin"); !busy(err) {
			t.Errorf("a write with the context of a lock that was released = %v, want it to wait", err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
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
		"the workspace's delete": func() error { return st.StartTenantDelete(ctx, ws.ID) },
	} {
		if err := st.WithTenantAdvisoryLock(ctx, ws.ID, func(context.Context) error {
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
	if started, err := st.TenantDeleteStarted(ctx, ws.ID); err != nil || started {
		t.Errorf("a delete that never got the lock has started: %v (%v)", started, err)
	}
	if err := st.StartTenantDelete(ctx, ws.ID); err != nil {
		t.Errorf("the delete once the workspace is free: %v", err)
	}
	if started, err := st.TenantDeleteStarted(ctx, ws.ID); err != nil || !started {
		t.Errorf("the delete that got the lock has started: %v (%v)", started, err)
	}
}
