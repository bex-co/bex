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
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// TestPGListDatabaseEvents is w37/m969's store half: a Postgres's audit
// effects and observed facts list together, newest first (or oldest first),
// in a window, filtered and limited in SQL, and each listed row is the row
// GetServiceEvent answers for its evt- id. Another database's rows, another
// workspace's, a refused write and a verb that is no event stay out.
func TestPGListDatabaseEvents(t *testing.T) {
	st, pool, tenant := openDatastoreTestStore(t)
	ctx := context.Background()
	stamp := time.Now().UnixNano()
	name, other := fmt.Sprintf("dpg-list%d", stamp), fmt.Sprintf("dpg-other%d", stamp)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM audit_events WHERE workspace_id = $1`, tenant.ID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM datastore_event_facts WHERE datastore_id = ANY($1)`, []string{name, other})
	})
	base := time.Now().Add(-time.Hour).UTC().Truncate(time.Microsecond)
	at := func(minute int) time.Time { return base.Add(time.Duration(minute) * time.Minute) }
	enabled := true
	audit := func(minute int, verb, target string, outcome core.AuditOutcome) {
		t.Helper()
		ev := core.AuditEvent{Verb: verb, Caller: "fixture-owner", Resource: core.WorkspaceObject(tenant.ID),
			Target: target, TargetName: "orders", Outcome: outcome, At: at(minute)}
		if verb == core.AuditVerbPostgresPoolerChanged {
			ev.ConnectionPoolEnabled = &enabled
		}
		if err := st.Record(ctx, ev); err != nil {
			t.Fatal(err)
		}
	}
	fact := func(minute int, datastore, factType string) {
		t.Helper()
		if _, err := pool.Exec(ctx, `INSERT INTO datastore_event_facts (source_key, workspace_id, datastore_id, kind, fact_type, at)
			VALUES ($1, $2, $3, 'postgres', $4, $5)`,
			fmt.Sprintf("list-%d-%s-%d", stamp, datastore, minute), tenant.ID, datastore, factType, at(minute)); err != nil {
			t.Fatal(err)
		}
	}
	audit(1, core.AuditVerbPostgresCreated, core.DatabaseTarget(name), core.AuditAllowed)
	fact(2, name, string(DatastoreFactPostgresAvailable))
	audit(3, core.AuditVerbPostgresPoolerChanged, core.DatabaseTarget(name), core.AuditAllowed)
	audit(4, core.AuditVerbPostgresVersionChanged, core.DatabaseTarget(name), core.AuditAllowed) // no event of its own
	audit(5, core.AuditVerbPostgresRestarted, core.DatabaseTarget(name), core.AuditDenied)       // refused
	fact(6, name, string(DatastoreFactPostgresBackupCompleted))
	audit(7, core.AuditVerbPostgresRestarted, core.DatabaseTarget(other), core.AuditAllowed) // another database
	fact(8, other, string(DatastoreFactPostgresUnavailable))
	audit(9, core.AuditVerbPostgresRestarted, core.DatabaseTarget(name), core.AuditAllowed)

	verbs := []string{core.AuditVerbPostgresCreated, core.AuditVerbPostgresPoolerChanged, core.AuditVerbPostgresRestarted}
	list := func(f DatabaseEventFilter) []ServiceEventLookup {
		t.Helper()
		if f.Verbs == nil {
			f.Verbs = verbs
		}
		if f.Since.IsZero() {
			f.Since = base
		}
		if f.Limit == 0 {
			f.Limit = 100
		}
		got, err := st.ListDatabaseEvents(ctx, tenant.ID, name, f)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	minutes := func(rows []ServiceEventLookup) []int {
		var out []int
		for _, r := range rows {
			out = append(out, int(r.Event.At.Sub(base)/time.Minute))
		}
		return out
	}

	all := list(DatabaseEventFilter{})
	if got, want := minutes(all), []int{9, 6, 3, 2, 1}; !slices.Equal(got, want) {
		t.Fatalf("newest first = minutes %v, want %v", got, want)
	}
	for _, r := range all {
		if r.ServiceID != name {
			t.Errorf("%s names %q, want the database %q", r.Event.Key, r.ServiceID, name)
		}
		got, err := st.GetServiceEvent(ctx, tenant.ID, ids.Derive(ids.Event, r.Event.Key))
		if err != nil {
			t.Fatalf("by id %s: %v", r.Event.Key, err)
		}
		if !reflect.DeepEqual(got, r) {
			t.Errorf("listed %+v\nby id   %+v\nwant the same row", r, got)
		}
	}
	if pool := all[2].Event; pool.ConnectionPoolEnabled == nil || !*pool.ConnectionPoolEnabled {
		t.Errorf("the pool toggle lost its value: %+v", pool)
	}

	if got, want := minutes(list(DatabaseEventFilter{Ascending: true, Limit: 2})), []int{1, 2}; !slices.Equal(got, want) {
		t.Errorf("oldest first, limit 2 = %v, want %v", got, want)
	}
	if got, want := minutes(list(DatabaseEventFilter{Since: at(2), Until: at(6), Limit: 2})), []int{6, 3}; !slices.Equal(got, want) {
		t.Errorf("window 2..6, limit 2 = %v, want %v (both bounds inclusive)", got, want)
	}
	if got, want := minutes(list(DatabaseEventFilter{Verbs: []string{core.AuditVerbPostgresRestarted}, FactTypes: []string{string(DatastoreFactPostgresBackupCompleted)}})), []int{9, 6}; !slices.Equal(got, want) {
		t.Errorf("restart and backup only = %v, want %v", got, want)
	}
	if got := list(DatabaseEventFilter{Verbs: []string{}, FactTypes: []string{}}); len(got) != 0 {
		t.Errorf("no verb and no fact type = %v, want nothing", minutes(got))
	}
	if got, err := st.ListDatabaseEvents(ctx, "tea-not-the-owner", name, DatabaseEventFilter{Verbs: verbs, Since: base, Limit: 100}); err != nil || len(got) != 0 {
		t.Errorf("another workspace = %v, %v; want nothing", minutes(got), err)
	}
}

// TestPGListDatabaseSuspendAndResume is w37/m1013's store half: a Postgres's
// owner's suspend and resume (audit rows naming their caller) and the
// platform's suspender facts (naming their suspender) list together, as
// GetServiceEvent answers each, and a Key Value's suspend stays out.
func TestPGListDatabaseSuspendAndResume(t *testing.T) {
	st, pool, tenant := openDatastoreTestStore(t)
	ctx := context.Background()
	stamp := time.Now().UnixNano()
	name := fmt.Sprintf("dpg-susplist%d", stamp)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM audit_events WHERE workspace_id = $1`, tenant.ID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM datastore_event_facts WHERE datastore_id = $1`, name)
	})
	base := time.Now().Add(-time.Hour).UTC().Truncate(time.Microsecond)
	at := func(minute int) time.Time { return base.Add(time.Duration(minute) * time.Minute) }
	audit := func(minute int, verb, target, caller string) {
		t.Helper()
		if err := st.Record(ctx, core.AuditEvent{Verb: verb, Caller: caller, Resource: core.WorkspaceObject(tenant.ID),
			Target: target, TargetName: "orders", Outcome: core.AuditAllowed, At: at(minute)}); err != nil {
			t.Fatal(err)
		}
	}
	audit(1, core.AuditVerbPostgresSuspended, core.DatabaseTarget(name), "fixture-owner")
	audit(2, core.AuditVerbPostgresResumed, core.DatabaseTarget(name), "fixture-teammate")
	audit(3, "keyvalue.Suspend", "keyvalue:red-"+name, "fixture-owner")
	if _, err := pool.Exec(ctx, `INSERT INTO datastore_event_facts (source_key, workspace_id, datastore_id, kind, fact_type, at, reason_code)
		VALUES ($1, $2, $3, 'postgres', $4, $5, 'billing')`,
		fmt.Sprintf("susplist-%d", stamp), tenant.ID, name, string(DatastoreFactSuspenderAdded), at(4)); err != nil {
		t.Fatal(err)
	}

	got, err := st.ListDatabaseEvents(ctx, tenant.ID, name, DatabaseEventFilter{
		Verbs:     []string{core.AuditVerbPostgresSuspended, core.AuditVerbPostgresResumed, "keyvalue.Suspend"},
		FactTypes: []string{string(DatastoreFactSuspenderAdded), string(DatastoreFactSuspenderRemoved)},
		Since:     base, Limit: 10, Ascending: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	var read []string
	for _, r := range got {
		read = append(read, r.Event.Verb+r.Event.FactType+"/"+r.Event.Caller+r.Event.ReasonCode)
		byID, err := st.GetServiceEvent(ctx, tenant.ID, ids.Derive(ids.Event, r.Event.Key))
		if err != nil || !reflect.DeepEqual(byID, r) {
			t.Errorf("listed %+v\nby id   %+v (%v)\nwant the same row", r, byID, err)
		}
	}
	want := []string{"postgres.Suspend/fixture-owner", "postgres.Resume/fixture-teammate", "suspender_added/billing"}
	if !slices.Equal(read, want) {
		t.Fatalf("listed %v, want %v", read, want)
	}
}
