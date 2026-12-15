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
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type envGroupSessionKey struct{}

type envGroupLockMode uint8

const (
	envGroupLockNone envGroupLockMode = iota
	envGroupLockShared
	envGroupLockExclusive
)

type envGroupSession struct {
	store *PGStore
	conn  *pgxpool.Conn
	held  map[string]envGroupLockMode
}

type envGroupQuerier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

func (s *PGStore) envGroupQuery(ctx context.Context) envGroupQuerier {
	if session, ok := ctx.Value(envGroupSessionKey{}).(*envGroupSession); ok && session.store == s {
		return session.conn
	}
	return s.Pool
}

// WithEnvGroupContentLock serializes a group's external value/projection effects
// across API replicas. A lease permits recovery only after the previous live
// writer releases its session (or crashes); it never licenses overwriting a
// stalled writer's later effects. The callback's group queries use this same
// connection, including detached compensation, so a one-connection pool works.
// Statements commit individually: a crash must retain the busy claim and op.
// The callback must not use the supplied context concurrently or retain it.
func (s *PGStore) WithEnvGroupContentLock(ctx context.Context, id string, fn func(context.Context) error) error {
	return s.withEnvGroupContentLock(ctx, id, false, fn)
}

// WithEnvGroupContentReadLock acquires a non-blocking shared session advisory
// lock on the group's content key so concurrent readers and link preflight
// checks overlap while staying mutually exclusive with writers, recoverers, and
// deletes. Re-entering on a context that already holds an exclusive or shared
// lock for the same group passes through; requesting an exclusive lock while
// holding a shared lock fails closed with ErrEnvGroupChanged.
func (s *PGStore) WithEnvGroupContentReadLock(ctx context.Context, id string, fn func(context.Context) error) error {
	return s.withEnvGroupContentLock(ctx, id, true, fn)
}

func (s *PGStore) withEnvGroupContentLock(ctx context.Context, id string, shared bool, fn func(context.Context) error) (err error) {
	session, nested := ctx.Value(envGroupSessionKey{}).(*envGroupSession)
	if !nested || session.store != s {
		conn, acquireErr := s.Pool.Acquire(ctx)
		if acquireErr != nil {
			return acquireErr
		}
		defer conn.Release()
		session = &envGroupSession{store: s, conn: conn, held: map[string]envGroupLockMode{}}
		ctx = context.WithValue(ctx, envGroupSessionKey{}, session)
	}
	switch session.held[id] {
	case envGroupLockExclusive:
		return fn(ctx)
	case envGroupLockShared:
		if shared {
			return fn(ctx)
		}
		return ErrEnvGroupChanged
	}
	lockKey := "env-group-content:" + id
	lockSQL := `SELECT pg_try_advisory_lock(hashtextextended($1, 0))`
	unlockSQL := `SELECT pg_advisory_unlock(hashtextextended($1, 0))`
	mode := envGroupLockExclusive
	if shared {
		lockSQL = `SELECT pg_try_advisory_lock_shared(hashtextextended($1, 0))`
		unlockSQL = `SELECT pg_advisory_unlock_shared(hashtextextended($1, 0))`
		mode = envGroupLockShared
	}
	var locked bool
	if err := session.conn.QueryRow(ctx, lockSQL, lockKey).Scan(&locked); err != nil {
		// The server might have acquired it before the connection failed. Never
		// return a possibly locked session to the pool.
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = session.conn.Conn().Close(cleanupCtx)
		return err
	}
	if !locked {
		return ErrEnvGroupChanged
	}
	session.held[id] = mode
	defer func() {
		delete(session.held, id)
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		var unlocked bool
		unlockErr := session.conn.QueryRow(cleanupCtx, unlockSQL, lockKey).Scan(&unlocked)
		if unlockErr == nil && !unlocked {
			unlockErr = errors.New("environment group content lock was lost")
		}
		if unlockErr != nil {
			_ = session.conn.Conn().Close(cleanupCtx)
			err = errors.Join(err, unlockErr)
		}
	}()
	return fn(ctx)
}
