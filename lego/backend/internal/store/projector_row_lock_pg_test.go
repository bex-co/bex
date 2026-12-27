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
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// waitsForRowLock runs record while another transaction holds the row lock
// lockSQL takes, and reports whether record waited for that lock: it had not
// returned a second after it started, and returned once the lock was
// released.
func waitsForRowLock(t *testing.T, pool *pgxpool.Pool, lockSQL string, arg any, record func(context.Context) error) bool {
	t.Helper()
	ctx := context.Background()
	holder, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Rollback(ctx) }()
	tag, err := holder.Exec(ctx, lockSQL, arg)
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("lock the row: %d rows, %v", tag.RowsAffected(), err)
	}
	done := make(chan error, 1)
	go func() { done <- record(ctx) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
		return false
	case <-time.After(time.Second):
	}
	if err := holder.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("still waiting 10 s after the lock was released")
	}
	return true
}

// A projector pass that finds nothing new takes no row lock, and one that
// records something still does (w22/140). Every pass observes every service
// and datastore and samples every service's hosting, and a lock on a row the
// pass then leaves as it was cost a WAL flush at commit: up to 94% of the
// clients' flushes on production. The unlocked check must skip only what the
// locked write would skip, so each case that records something is checked to
// record it once the lock is free.
func TestPGProjectorTakesNoRowLockWhenNothingChanged(t *testing.T) {
	t.Run("services", func(t *testing.T) {
		st, pool, tenant := openDatastoreTestStore(t)
		ctx := context.Background()
		app, err := st.CreateApp(ctx, App{TenantID: tenant.ID, Name: "lock-" + tenant.ID, Image: "traefik/whoami", Port: 80, Replicas: 1, Tier: "starter"})
		if err != nil {
			t.Fatal(err)
		}
		t0 := time.Now().UTC().Truncate(time.Second)
		healthy := func(at time.Duration) ObservedServiceState {
			return ObservedServiceState{AppID: app.ID, At: t0.Add(at), StatusReadAt: t0.Add(at),
				ServicePhase: "Running", Availability: "healthy", AvailabilityObserved: true}
		}
		crashed := func(at time.Duration) ObservedServiceState {
			return ObservedServiceState{AppID: app.ID, At: t0.Add(at), StatusReadAt: t0.Add(at),
				ServicePhase: "Deploying", Availability: "unhealthy", AvailabilityObserved: true, ReasonCode: EventReasonReadinessFailed}
		}
		const lock = `SELECT 1 FROM service_event_checkpoints WHERE app_id = $1 FOR UPDATE`
		record := func(obs ObservedServiceState, want ...ServiceEventFactType) func(context.Context) error {
			return func(ctx context.Context) error {
				facts, err := st.RecordObservedServiceState(ctx, obs)
				if err != nil {
					return err
				}
				var got []ServiceEventFactType
				for _, fact := range facts {
					got = append(got, fact.Type)
				}
				if fmt.Sprint(got) != fmt.Sprint(want) {
					return fmt.Errorf("recorded %v, want %v", got, want)
				}
				return nil
			}
		}
		if err := record(healthy(0))(ctx); err != nil { // the baseline
			t.Fatal(err)
		}

		if waitsForRowLock(t, pool, lock, app.ID, record(healthy(time.Second))) {
			t.Error("an unchanged observation waited for the checkpoint's lock")
		}
		if !waitsForRowLock(t, pool, lock, app.ID, record(crashed(2*time.Second), EventFactServerFailed)) {
			t.Error("an observation that records an outage took no lock")
		}
		if waitsForRowLock(t, pool, lock, app.ID, record(crashed(3*time.Second))) {
			t.Error("the outage observed again waited for the checkpoint's lock")
		}
		// A status read before the checkpoint last changed records nothing,
		// however different it is (staleStatus).
		stale := healthy(time.Second)
		stale.At = t0.Add(4 * time.Second)
		if waitsForRowLock(t, pool, lock, app.ID, record(stale)) {
			t.Error("a stale observation waited for the checkpoint's lock")
		}
		// A logged Suspend awaits replay, which only the locked path does.
		if err := st.RecordServiceSuspensionChange(ctx, app.ID, true, t0.Add(4*time.Second)); err != nil {
			t.Fatal(err)
		}
		if !waitsForRowLock(t, pool, lock, app.ID, record(crashed(5*time.Second))) {
			t.Error("an observation with a logged Suspend to replay took no lock")
		}
		var pending int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM service_suspension_changes WHERE app_id = $1`, app.ID).Scan(&pending); err != nil || pending != 0 {
			t.Fatalf("logged changes left after the replay: %d, %v", pending, err)
		}
	})

	t.Run("datastores", func(t *testing.T) {
		st, pool, tenant := openDatastoreTestStore(t)
		ctx := context.Background()
		id := ids.New(ids.Postgres)
		t0 := time.Now().UTC().Truncate(time.Second)
		observe := func(at time.Duration, availability string) ObservedDatastoreState {
			obs := ObservedDatastoreState{DatastoreID: id, WorkspaceID: tenant.ID, Kind: DatastoreKindPostgres, At: t0.Add(at),
				Phase: "Ready", Availability: availability, AvailabilityObserved: true}
			if availability == "unhealthy" {
				obs.ReasonCode = EventReasonReadinessFailed
			}
			return obs
		}
		const lock = `SELECT 1 FROM datastore_observed_checkpoints WHERE datastore_id = $1 FOR UPDATE`
		record := func(obs ObservedDatastoreState, want ...DatastoreEventFactType) func(context.Context) error {
			return func(ctx context.Context) error {
				facts, err := st.RecordObservedDatastoreState(ctx, obs)
				if err != nil {
					return err
				}
				var got []DatastoreEventFactType
				for _, fact := range facts {
					got = append(got, fact.Type)
				}
				if fmt.Sprint(got) != fmt.Sprint(want) {
					return fmt.Errorf("recorded %v, want %v", got, want)
				}
				return nil
			}
		}
		if err := record(observe(0, "healthy"))(ctx); err != nil { // the baseline
			t.Fatal(err)
		}

		if waitsForRowLock(t, pool, lock, id, record(observe(time.Second, "healthy"))) {
			t.Error("an unchanged observation waited for the checkpoint's lock")
		}
		// An export that finished since the checkpoint's floor is a new fact;
		// once recorded, it is derived again on every pass and inserts nothing.
		exported := observe(2*time.Second, "healthy")
		exported.Exports = []ObservedDatastoreExport{{ID: ids.New(ids.Export), StartedAt: t0, CompletedAt: t0.Add(2 * time.Second)}}
		if !waitsForRowLock(t, pool, lock, id, record(exported, DatastoreFactPostgresBackupCompleted)) {
			t.Error("an observation that records an export took no lock")
		}
		exported.At = t0.Add(3 * time.Second)
		if waitsForRowLock(t, pool, lock, id, record(exported)) {
			t.Error("an export already recorded waited for the checkpoint's lock")
		}
		down := observe(4*time.Second, "unhealthy")
		down.Exports = exported.Exports
		if !waitsForRowLock(t, pool, lock, id, record(down, DatastoreFactPostgresUnavailable)) {
			t.Error("an observation that records an outage took no lock")
		}
		down.At = t0.Add(5 * time.Second)
		if waitsForRowLock(t, pool, lock, id, record(down)) {
			t.Error("the outage observed again waited for the checkpoint's lock")
		}
		// A checkpoint column alone is a change: the first primary reported
		// records no fact, but the checkpoint latches it.
		promoted := down
		promoted.At, promoted.CurrentPrimary, promoted.CurrentPrimarySince = t0.Add(6*time.Second), id+"-2", t0.Add(6*time.Second)
		if !waitsForRowLock(t, pool, lock, id, record(promoted)) {
			t.Error("an observation that latches a primary took no lock")
		}
		var primary string
		if err := pool.QueryRow(ctx, `SELECT current_primary FROM datastore_observed_checkpoints WHERE datastore_id = $1`, id).Scan(&primary); err != nil || primary != id+"-2" {
			t.Fatalf("current_primary = %q, %v", primary, err)
		}
	})

	t.Run("hosting samples", func(t *testing.T) {
		st, pool, tenant := openDatastoreTestStore(t)
		ctx := context.Background()
		resource := ids.New(ids.Service)
		// Away from UTC midnight, where a sample starts the next day's row.
		at := time.Now().UTC().Truncate(24 * time.Hour).Add(12 * time.Hour)
		const lock = `SELECT 1 FROM product_hosting_daily WHERE resource_id = $1 FOR UPDATE`
		sample := func(live bool, after time.Duration, want bool) func(context.Context) error {
			return func(ctx context.Context) error {
				sampled, err := st.RecordProductHosting(ctx, tenant.ID, resource, "web_service", live, at.Add(after))
				if err == nil && sampled != want {
					err = fmt.Errorf("live=%v %v on: sampled %v, want %v", live, after, sampled, want)
				}
				return err
			}
		}
		if err := sample(true, 0, true)(ctx); err != nil { // the day's first sample
			t.Fatal(err)
		}

		if waitsForRowLock(t, pool, lock, resource, sample(true, time.Minute, false)) {
			t.Error("an unchanged sample within five minutes waited for the row's lock")
		}
		if waitsForRowLock(t, pool, lock, resource, sample(false, -time.Minute, false)) {
			t.Error("a sample older than the stored one waited for the row's lock")
		}
		if !waitsForRowLock(t, pool, lock, resource, sample(false, 2*time.Minute, true)) {
			t.Error("a sample whose live changed took no lock")
		}
		if !waitsForRowLock(t, pool, lock, resource, sample(false, 8*time.Minute, true)) {
			t.Error("an unchanged sample five minutes on took no lock")
		}
		var live, wasLive bool
		if err := pool.QueryRow(ctx, `SELECT live, was_live FROM product_hosting_daily WHERE resource_id = $1`, resource).Scan(&live, &wasLive); err != nil || live || !wasLive {
			t.Fatalf("live=%v was_live=%v, %v", live, wasLive, err)
		}
	})
}
