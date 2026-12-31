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
	"runtime/debug"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/prometheus/client_golang/prometheus"
	"golang.org/x/sync/semaphore"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// lockSubjectMembership serializes every path that can add a human subject's
// tenant_members row with account-deletion preflight. The prefix keeps this
// lock domain separate from workspace-id admission locks.
func lockSubjectMembership(ctx context.Context, tx pgx.Tx, subject string) error {
	_, err := tx.Exec(ctx,
		`SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "account-subject:"+subject)
	return err
}

// WorkspaceBusyCode is the retryable 503 of a write that waited
// admissionLockWait for a change to the workspace to finish.
const WorkspaceBusyCode = "WORKSPACE_BUSY"

var admissionLockWait = 5 * time.Second

func errWorkspaceBusy() error {
	return core.NewUnavailableError(WorkspaceBusyCode, "this workspace is being changed; try again in a moment", nil)
}

// lockTenant takes the workspace's admission lock, the one
// WithTenantAdvisoryLock holds, for the rest of the transaction. Under that
// lock already, by ctx, it takes none: the holder has it for as long as the
// transaction runs, and would wait for itself.
//
// The wait is bounded, and so is every later lock wait of the transaction: a
// waiter holds one of the pool's connections, and whoever holds the lock
// (WithTenantAdvisoryLock) needs the pool for its work.
func (s *PGStore) lockTenant(ctx context.Context, tx pgx.Tx, tenantID string) error {
	if _, err := tx.Exec(ctx, fmt.Sprintf(`SET LOCAL lock_timeout = %d`, admissionLockWait.Milliseconds())); err != nil {
		return err
	}
	if s.holdsRequestLock(ctx, s.requestLocks.workspace, tenantID) {
		return nil
	}
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, tenantID)
	if sqlState(err) == "55P03" { // lock_not_available
		return errWorkspaceBusy()
	}
	return err
}

// lockAgentRepoEnvironments serializes a workspace's repository environment
// writes, so the repository cap is checked against a count no concurrent
// write moves.
func lockAgentRepoEnvironments(ctx context.Context, tx pgx.Tx, workspaceID string) error {
	_, err := tx.Exec(ctx,
		`SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "agent-repo-environments:"+workspaceID)
	return err
}

// lockSandboxStorage serializes the writes that add retained image bytes to a
// workspace (imports, repository environment build images), so each is
// checked against its storage cap with a total no concurrent one moves.
func lockSandboxStorage(ctx context.Context, tx pgx.Tx, workspaceID string) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "sandbox-storage:"+workspaceID)
	return err
}

// lockAgentSkills serializes a workspace's skill writes, so the count and
// enabled-bytes caps are checked against a total no concurrent write moves.
func lockAgentSkills(ctx context.Context, tx pgx.Tx, workspaceID string) error {
	_, err := tx.Exec(ctx,
		`SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "agent-skills:"+workspaceID)
	return err
}

// lockDomainOverlap serializes, across bex-api replicas, the promotions of
// custom domains that can overlap through a wildcard: each takes the lock of
// host's overlap domain (domainOverlapDomain), which a wildcard shares with
// every name under it.
func lockOrganizationAPIKeys(ctx context.Context, tx pgx.Tx, orgID string) error {
	_, err := tx.Exec(ctx,
		`SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "organization-api-keys:"+orgID)
	return err
}

func lockDomainOverlap(ctx context.Context, tx pgx.Tx, host string) error {
	_, err := tx.Exec(ctx,
		`SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "domain-overlap:"+domainOverlapDomain(host))
	return err
}

func refuseDeletingSubject(ctx context.Context, tx pgx.Tx, subject string) error {
	var pending bool
	if err := tx.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM account_deletions WHERE subject = $1)`, subject,
	).Scan(&pending); err != nil {
		return err
	}
	if pending {
		return ErrAccountDeletionPending
	}
	return nil
}

// A lock held while its caller works sits on a connection outside the query
// pool: the work asks the pool for connections of its own, so MaxConns holders
// on the pool's would wait on each other for good, and everyone else with them
// (w36/015). requestLocks bounds how many a process opens for request-path
// locks, so a burst queues here instead of filling bex-db. A caller may hold
// one lock while it takes one of a later rank, never of an earlier or the same:
// two callers that hold what the other waits for would never finish.
// withRequestLockConn checks it.
type requestLocks struct {
	workspace, servingDomain requestLock
	// The innermost ones share a limit, because bex-db has no connections left
	// for another: a service's deploy trigger, an environment group's content
	// (w36/027), an environment's access settings (w34-routine/632) and a
	// workspace's network isolation (w34-routine/633).
	deployTrigger, envGroupContent, environmentAccess, networkIsolation requestLock

	// refuseWrongOrder is set in tests, where a lock taken out of order fails.
	// bex-api logs and counts it, and takes the lock: most such calls finish, and
	// one that no test met must not become a customer's error.
	refuseWrongOrder bool
}

// requestLock is one kind of request-path lock.
type requestLock struct {
	name  string
	rank  int
	conns *semaphore.Weighted
}

// newRequestLocks allows 6 connections in all, which the count at APIPoolConns
// includes.
func newRequestLocks() requestLocks {
	innermost := semaphore.NewWeighted(3)
	return requestLocks{
		workspace:         requestLock{"workspace", 1, semaphore.NewWeighted(2)},
		servingDomain:     requestLock{"serving domain", 2, semaphore.NewWeighted(1)},
		deployTrigger:     requestLock{"deploy trigger", 3, innermost},
		envGroupContent:   requestLock{"environment group content", 3, innermost},
		environmentAccess: requestLock{"environment access", 3, innermost},
		networkIsolation:  requestLock{"network isolation", 3, innermost},
		refuseWrongOrder:  testing.Testing(),
	}
}

// heldRequestLock is what the context of a lock's callback carries, by store:
// the lock and what it is for, and the one its caller held already.
type heldRequestLock struct {
	requestLock
	key      string
	outer    *heldRequestLock
	released atomic.Bool // a context can outlive the callback it was given to
}

type heldRequestLockKey struct{ store *PGStore }

// errRequestLockOrder is a request-path lock taken while its caller held one of
// the same or a later rank.
var errRequestLockOrder = errors.New("request-path lock taken out of order")

// requestLockOrderViolations has no labels, so that it starts at 0 in every
// replica and increase() sees the first; the log line names the locks.
var requestLockOrderViolations = prometheus.NewCounter(prometheus.CounterOpts{
	Namespace: "bex", Subsystem: "api", Name: "lock_order_violations_total",
	Help: "Request-path advisory locks taken while the caller held one of the same or a later rank, which can leave callers waiting on each other for good. Zero in steady state.",
})

// RegisterLockMetrics registers bex_api_lock_order_violations_total.
func RegisterLockMetrics(registerer prometheus.Registerer) {
	registerer.MustRegister(requestLockOrderViolations)
}

// checkOrder reports wanted taken while held, or a lock around it, does not
// come before it.
func (l *requestLocks) checkOrder(held *heldRequestLock, wanted requestLock) error {
	for ; held != nil; held = held.outer {
		if held.rank < wanted.rank || held.released.Load() {
			continue
		}
		err := fmt.Errorf("%w: %s while holding %s", errRequestLockOrder, wanted.name, held.name)
		if l.refuseWrongOrder {
			return err
		}
		requestLockOrderViolations.Inc()
		log.Printf("WARNING: store: %v\n%s", err, debug.Stack())
		return nil
	}
	return nil
}

// holdsRequestLock reports whether ctx is that of a callback that runs holding
// lock for key.
func (s *PGStore) holdsRequestLock(ctx context.Context, lock requestLock, key string) bool {
	held, _ := ctx.Value(heldRequestLockKey{s}).(*heldRequestLock)
	for ; held != nil; held = held.outer {
		if held.name == lock.name && held.key == key && !held.released.Load() {
			return true
		}
	}
	return false
}

// connectOutsidePool opens a connection the query pool does not count, for a
// caller that holds it while other work needs the pool. The caller closes it.
func (s *PGStore) connectOutsidePool(ctx context.Context) (*pgx.Conn, error) {
	return pgx.ConnectConfig(ctx, s.Pool.Config().ConnConfig)
}

// closeLockConn releases conn's locks and closes it, also once the caller's
// context has ended. Closing alone releases them too, but only when the server
// notices, after the next caller may have tried.
func closeLockConn(conn *pgx.Conn) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, _ = conn.Exec(ctx, `SELECT pg_advisory_unlock_all()`)
	_ = conn.Close(ctx)
}

// withRequestLockConn runs fn with one of the connections lock allows, and
// releases the locks fn took on it. The context fn gets says that lock is held
// for key.
func (s *PGStore) withRequestLockConn(ctx context.Context, lock requestLock, key string, fn func(context.Context, *pgx.Conn) error) error {
	outer, _ := ctx.Value(heldRequestLockKey{s}).(*heldRequestLock)
	if err := s.requestLocks.checkOrder(outer, lock); err != nil {
		return err
	}
	if err := lock.conns.Acquire(ctx, 1); err != nil {
		return err
	}
	defer lock.conns.Release(1)
	conn, err := s.connectOutsidePool(ctx)
	if err != nil {
		return err
	}
	defer closeLockConn(conn)
	held := &heldRequestLock{requestLock: lock, key: key, outer: outer}
	defer held.released.Store(true)
	return fn(context.WithValue(ctx, heldRequestLockKey{s}, held), conn)
}

// withRequestLock runs fn holding the advisory lock lockSQL takes for key, on
// one of the connections lock allows.
func (s *PGStore) withRequestLock(ctx context.Context, lock requestLock, lockSQL, key string, fn func(context.Context) error) error {
	return s.withRequestLockConn(ctx, lock, key, func(ctx context.Context, conn *pgx.Conn) error {
		if _, err := conn.Exec(ctx, lockSQL, key); err != nil {
			return err
		}
		return fn(ctx)
	})
}

// WithTenantAdvisoryLock runs fn while holding a Postgres advisory lock for
// tenantID. It coordinates count-then-write admission paths across bex-api
// replicas even when the write itself reaches an external provider before
// persisting its tenant binding.
func (s *PGStore) WithTenantAdvisoryLock(ctx context.Context, tenantID string, fn func(context.Context) error) error {
	return s.withRequestLock(ctx, s.requestLocks.workspace, `SELECT pg_advisory_lock(hashtext($1))`, tenantID, fn)
}

// WithMembershipLock is WithTenantAdvisoryLock for a change to who is in the
// workspace and as what. It waits only as long as the membership writes
// themselves do (lockTenant), then answers their retryable 503 before fn runs.
func (s *PGStore) WithMembershipLock(ctx context.Context, tenantID string, fn func(context.Context) error) error {
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	busy := errWorkspaceBusy()
	wait := time.AfterFunc(admissionLockWait, func() { stop(busy) })
	defer wait.Stop()
	err := s.WithTenantAdvisoryLock(ctx, tenantID, func(ctx context.Context) error {
		if !wait.Stop() {
			return busy
		}
		return fn(ctx)
	})
	if err != nil && context.Cause(ctx) == busy {
		return busy
	}
	return err
}

// appLockSQL takes a per-app lock. Its keys are prefixed, which keeps them
// apart from the workspace and subject locks above.
const appLockSQL = `SELECT pg_advisory_lock(hashtextextended($1, 0))`

// AppLocker is the optional store capability that serializes an app's deploy
// triggers across replicas; *PGStore provides it. A release and its deploy row
// are written under it, so two triggers never interleave.
type AppLocker interface {
	WithAppAdvisoryLock(ctx context.Context, appID string, fn func(context.Context) error) error
}

var _ AppLocker = (*PGStore)(nil)

// WithAppAdvisoryLock runs fn while holding a Postgres advisory lock for one
// app's deploy triggers (w8/m46), so two bex-api replicas cannot interleave a
// trigger's row image, CR patch and deploy-row open.
func (s *PGStore) WithAppAdvisoryLock(ctx context.Context, appID string, fn func(context.Context) error) error {
	return s.withRequestLock(ctx, s.requestLocks.deployTrigger, appLockSQL, "deploy-trigger:"+appID, fn)
}

// WithServingDomainLock runs fn while holding a Postgres advisory lock for the
// hostnames one app serves, so two replicas cannot each remove what the other
// left as its last.
func (s *PGStore) WithServingDomainLock(ctx context.Context, appID string, fn func(context.Context) error) error {
	// Its key keeps the name it had as a WithAppAdvisoryLock, which a replica
	// of the release before still takes during a rollout.
	return s.withRequestLock(ctx, s.requestLocks.servingDomain, appLockSQL, "deploy-trigger:serving-domain:"+appID, fn)
}

// ErrEnvironmentLocked is an environment lock another call holds. Nothing ran.
var ErrEnvironmentLocked = errors.New("environment is locked by another call")

// ErrIsolationLocked is a workspace's network isolation lock another call
// holds. Nothing ran.
var ErrIsolationLocked = errors.New("network isolation is locked by another call")

// WithEnvironmentLock runs fn while holding a Postgres advisory lock for
// applying one environment's access settings to its members. A lock another call
// holds answers ErrEnvironmentLocked at once, before fn runs: waiting here would
// keep one of the few connections request locks may open.
func (s *PGStore) WithEnvironmentLock(ctx context.Context, id string, fn func(context.Context) error) error {
	return s.tryRequestLock(ctx, s.requestLocks.environmentAccess, "environment-acl:"+id, ErrEnvironmentLocked, fn)
}

// WithIsolationLock runs fn while holding a Postgres advisory lock for writing
// one workspace's network isolation policies. A lock another call holds answers
// ErrIsolationLocked at once, as WithEnvironmentLock answers.
func (s *PGStore) WithIsolationLock(ctx context.Context, workspaceID string, fn func(context.Context) error) error {
	return s.tryRequestLock(ctx, s.requestLocks.networkIsolation, "workspace-isolation:"+workspaceID, ErrIsolationLocked, fn)
}

// tryRequestLock runs fn holding key's advisory lock, or answers held when
// another call holds it.
func (s *PGStore) tryRequestLock(ctx context.Context, lock requestLock, key string, held error, fn func(context.Context) error) error {
	return s.withRequestLockConn(ctx, lock, key, func(ctx context.Context, conn *pgx.Conn) error {
		ran, err := tryLocked(ctx, conn, key, fn)
		if err == nil && !ran {
			return held
		}
		return err
	})
}

// tryLocked runs fn holding key's advisory lock on conn, unless another session
// holds it.
func tryLocked(ctx context.Context, conn *pgx.Conn, key string, fn func(context.Context) error) (ran bool, err error) {
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock(hashtextextended($1, 0))`, key).Scan(&ran); err != nil || !ran {
		return false, err
	}
	return true, fn(ctx)
}

// RunExclusive runs fn only if no other session holds the named advisory lock,
// for a periodic pass that every bex-api replica schedules but only one should
// run (its external calls would otherwise be duplicated). The lock is
// session-scoped on a connection of the pass's own, so no transaction stays
// open for the pass and the pool stays free for its queries (w36/015). ran is
// false when another replica holds it.
func (s *PGStore) RunExclusive(ctx context.Context, name string, fn func(context.Context) error) (ran bool, err error) {
	conn, err := s.connectOutsidePool(ctx)
	if err != nil {
		return false, err
	}
	defer closeLockConn(conn)
	return tryLocked(ctx, conn, name, fn)
}
