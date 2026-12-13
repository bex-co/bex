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

package metrics

import (
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// renderPostgresSeries is metrics-streams-reference's list of
// render.postgres.* series (2026-12-12).
var renderPostgresSeries = []string{
	"checkpoints.timed", "checkpoints.requested", "checkpoint.age",
	"connections", "connection.limit",
	"connection.pool.client.active", "connection.pool.client.max_wait", "connection.pool.client.waiting",
	"connection.pool.server.active", "connection.pool.server.idle", "connection.pool.server.limit",
	"connection.pool.server.total", "connection.pool.wait_time",
	"blocks.hit", "blocks.read", "index.blocks.hit", "index.blocks.read", "table.scans",
	"tuples.inserted", "tuples.updated", "tuples.deleted", "tuples.fetched",
	"database.size", "indexes.size", "deadlocks", "slow.lock.count", "slow.lock.time",
	"replication.slot.active", "replication.slot.lag.bytes", "replication.slot.retained.bytes",
	"replication.slot.safe_wal.bytes", "replication.slot.throughput",
	"replication.lag", "replication.apply.lag", "recovery.conflicts",
	"temp.bytes", "temp.files", "transaction.exhaustion", "transaction.volume",
	"transactions.committed", "transactions.rolled.back", "archiver.failures",
}

// streamUnsourced are the series StreamPostgresQueries does not read: the
// exporter adds them from Loki (metricsstream/lockwaits.go, ADR129 D13).
var streamUnsourced = []string{
	"slow.lock.count", "slow.lock.time",
}

// streamPooled are the eight pool series, sent for a pooled Postgres only.
var streamPooled = []string{
	"connection.pool.client.active", "connection.pool.client.max_wait", "connection.pool.client.waiting",
	"connection.pool.server.active", "connection.pool.server.idle", "connection.pool.server.limit",
	"connection.pool.server.total", "connection.pool.wait_time",
}

func queryNames(qs []StreamQuery) []string {
	var names []string
	for _, q := range qs {
		names = append(names, q.Name)
	}
	slices.Sort(names)
	return names
}

func TestStreamPostgresQueriesCoverRendersListExceptWhatBexCannotSource(t *testing.T) {
	primary := StreamPostgresQueries(PostgresStream{Namespace: "tea-a", Cluster: "dpg-1", ReplicaClusters: []string{"dpg-1-r-0123456789"}, ConnectionLimit: 100, DiskBytes: 1 << 30})
	replica := StreamPostgresQueries(PostgresStream{Namespace: "tea-a", Cluster: "dpg-1-r-0123456789", Replica: true, ConnectionLimit: 100, DiskBytes: 1 << 30})
	got := map[string]bool{}
	for _, name := range append(queryNames(primary), queryNames(replica)...) {
		if rest, ok := strings.CutPrefix(name, "render.postgres."); ok && slices.Contains(streamPooled, rest) {
			t.Errorf("%s is sent for a Postgres with no pooler", name)
		}
	}
	pooled := StreamPostgresQueries(PostgresStream{Namespace: "tea-a", Cluster: "dpg-1", Pooler: "dpg-1-pooler", PoolSize: 90})
	for _, name := range slices.Concat(queryNames(primary), queryNames(replica), queryNames(pooled)) {
		if rest, ok := strings.CutPrefix(name, "render.postgres."); ok {
			got[rest] = true
		}
	}
	for _, name := range renderPostgresSeries {
		if sent, unsourced := got[name], slices.Contains(streamUnsourced, name); sent == unsourced {
			t.Errorf("render.postgres.%s: sent=%v but unsourced=%v", name, sent, unsourced)
		}
	}
	for name := range got {
		if !slices.Contains(renderPostgresSeries, name) {
			t.Errorf("render.postgres.%s is not in Render's reference", name)
		}
	}
	for _, qs := range [][]StreamQuery{primary, replica} {
		names := queryNames(qs)
		if len(slices.Compact(slices.Clone(names))) != len(names) {
			t.Errorf("a series is read twice: %v", names)
		}
	}
}

func TestStreamPostgresRecoveryConflictsAndReplicationLagBelongToTheirResource(t *testing.T) {
	has := func(qs []StreamQuery, name string) bool { return slices.Contains(queryNames(qs), name) }
	primary := StreamPostgresQueries(PostgresStream{Namespace: "tea-a", Cluster: "dpg-1"})
	replica := StreamPostgresQueries(PostgresStream{Namespace: "tea-a", Cluster: "dpg-1-r-0123456789", Replica: true})
	if has(primary, "render.postgres.recovery.conflicts") || !has(replica, "render.postgres.recovery.conflicts") {
		t.Error("recovery.conflicts must come from the read replica only")
	}
	for _, name := range []string{"render.postgres.replication.lag", "render.postgres.replication.apply.lag"} {
		if has(primary, name) || has(replica, name) {
			t.Errorf("%s is sent for a Postgres with no read replica", name)
		}
	}
	withReplica := StreamPostgresQueries(PostgresStream{Namespace: "tea-a", Cluster: "dpg-1", ReplicaClusters: []string{"dpg-1-r-0123456789"}})
	for _, q := range withReplica {
		if strings.HasSuffix(q.Name, "replication.lag") || strings.HasSuffix(q.Name, "replication.apply.lag") {
			if q.Unit != "ms" || q.Attrs["cnpg_io_cluster"] != StreamAttrReplicationHost {
				t.Errorf("%s = %+v, want milliseconds with replication_host", q.Name, q)
			}
		}
	}
	for _, q := range replica {
		if strings.Contains(q.Name, "slot") || strings.Contains(q.Name, "archiver") {
			t.Errorf("a read replica reads primary-only series %s", q.Name)
		}
	}
}

// TestStreamPostgresQueriesStayInsideTheTenantsCluster pins that a read can
// neither select another workspace's cluster nor a maintenance database.
func TestStreamPostgresQueriesStayInsideTheTenantsCluster(t *testing.T) {
	for _, q := range StreamPostgresQueries(PostgresStream{Namespace: "tea-a", Cluster: "dpg-1", ReplicaClusters: []string{"dpg-1-r-0123456789"}, DiskBytes: 1}) {
		if q.Query == "" {
			continue
		}
		if !strings.Contains(q.Query, `namespace="tea-a"`) {
			t.Errorf("%s is not scoped to the workspace: %s", q.Name, q.Query)
		}
		if strings.Contains(q.Name, "render.postgres.") && !strings.Contains(q.Query, "dpg-1") {
			t.Errorf("%s is not scoped to the cluster: %s", q.Name, q.Query)
		}
		if _, perDB := q.Attrs["datname"]; perDB && !strings.Contains(q.Query, `datname!~"postgres|template0|template1"`) {
			t.Errorf("%s reads a maintenance database: %s", q.Name, q.Query)
		}
	}
}

func TestStreamPostgresSeriesCarryRendersAttributes(t *testing.T) {
	want := map[string]map[string]string{
		"render.postgres.database.size":               {"datname": "database_name"},
		"render.postgres.connections":                 {"datname": "database_name"},
		"render.postgres.replication.slot.lag.bytes":  {"slot_name": "slot_name", "database": "database_name"},
		"render.postgres.replication.lag":             {"cnpg_io_cluster": "replication_host"},
		"render.postgres.transaction.exhaustion":      nil,
		"render.postgres.connection.limit":            nil,
		"render.postgres.checkpoints.timed":           nil,
		"render.postgres.transactions.rolled.back":    {"datname": "database_name"},
		"render.postgres.replication.slot.throughput": {"slot_name": "slot_name", "database": "database_name"},
	}
	for _, q := range StreamPostgresQueries(PostgresStream{Namespace: "n", Cluster: "dpg-1", ReplicaClusters: []string{"dpg-1-r-0123456789"}}) {
		if attrs, ok := want[q.Name]; ok && !mapsEqual(q.Attrs, attrs) {
			t.Errorf("%s attrs = %v, want %v", q.Name, q.Attrs, attrs)
		}
	}
}

// TestStreamPostgresSlotSeriesLeaveOutTableSyncSlots evaluates the five slot
// series in Prometheus' engine: a subscription's own slot is reported, and the
// pg_<subid>_sync_<relid>_<sysid> slot it creates to copy a table's first data
// is not, as on Render (metrics-streams-reference § Logical replication
// slots; w22/085).
func TestStreamPostgresSlotSeriesLeaveOutTableSyncSlots(t *testing.T) {
	promtool, err := exec.LookPath("promtool")
	if err != nil {
		testenv.Skip(t, "promtool not on PATH")
	}
	var rules strings.Builder
	rules.WriteString(`rule_files: []
evaluation_interval: 1m
tests:
  - interval: 1m
    input_series:
      - series: 'cnpg_pg_replication_in_recovery{namespace="tea-a",cnpg_io_cluster="dpg-a",pod="dpg-a-1"}'
        values: '0 0 0 0'
`)
	for _, slot := range []string{"cdc", "pg_16401_sync_16384_7448187437716318241"} {
		for gauge, values := range map[string]string{"active": "1 1 1 1", "lag_bytes": "1 1 1 1",
			"retained_wal_bytes": "1 1 1 1", "safe_wal_bytes": "1 1 1 1", "confirmed_flush_bytes": "0 60 120 180"} {
			fmt.Fprintf(&rules, "      - series: 'cnpg_bex_replication_slots_%s{namespace=\"tea-a\",cnpg_io_cluster=\"dpg-a\",pod=\"dpg-a-1\",slot_name=\"%s\",database=\"app\"}'\n        values: '%s'\n", gauge, slot, values)
		}
	}
	rules.WriteString("    promql_expr_test:\n")
	// Every gauge is 1, and the confirmed position moves 60 bytes a minute.
	cdc := []promTestSample{{`{database="app",pod="dpg-a-1",slot_name="cdc"}`, 1}}
	var slotSeries int
	for _, q := range StreamPostgresQueries(PostgresStream{Namespace: "tea-a", Cluster: "dpg-a"}) {
		if strings.HasPrefix(q.Name, "render.postgres.replication.slot.") {
			appendPromTestExpression(&rules, q.Query, "3m", cdc)
			slotSeries++
		}
	}
	if slotSeries != 5 {
		t.Fatalf("evaluated %d slot series, want Render's five", slotSeries)
	}
	runPromtoolTests(t, promtool, rules.String())
}

func mapsEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func TestStreamPostgresCountersAreCumulativeAndGaugesAreNot(t *testing.T) {
	cumulative := map[string]bool{}
	for _, q := range StreamPostgresQueries(PostgresStream{Namespace: "n", Cluster: "dpg-1", ReplicaClusters: []string{"x"}}) {
		cumulative[q.Name] = q.Cumulative
	}
	for name, want := range map[string]bool{
		"render.postgres.transactions.committed": true, "render.postgres.tuples.inserted": true,
		"render.postgres.deadlocks": true, "render.postgres.archiver.failures": true,
		"render.service.disk.read.bytes": true, "render.service.disk.write.count": true,
		"render.postgres.database.size": false, "render.postgres.connections": false,
		"render.postgres.checkpoint.age": false, "render.postgres.replication.slot.throughput": false,
	} {
		if got, ok := cumulative[name]; !ok || got != want {
			t.Errorf("%s cumulative = %v (present %v), want %v", name, got, ok, want)
		}
	}
}

func TestStreamKeyValueQueriesAndDisk(t *testing.T) {
	disk := StreamKeyValueQueries(KeyValueStream{Namespace: "tea-a", Name: "red-1", ConnectionLimit: 50, DiskBytes: 1 << 30})
	inMemory := StreamKeyValueQueries(KeyValueStream{Namespace: "tea-a", Name: "red-1", ConnectionLimit: 50})
	for name, wantDisk := range map[string]bool{"render.service.disk.capacity": true, "render.service.disk.usage": true} {
		if slices.Contains(queryNames(disk), name) != wantDisk || slices.Contains(queryNames(inMemory), name) {
			t.Errorf("%s: a Key Value with a disk sends it, an in-memory one does not", name)
		}
	}
	for _, name := range []string{"render.keyvalue.connections", "render.keyvalue.connection.limit",
		"render.service.disk.read.bytes", "render.service.disk.read.count", "render.service.disk.write.bytes", "render.service.disk.write.count"} {
		if !slices.Contains(queryNames(inMemory), name) {
			t.Errorf("an in-memory Key Value lacks %s", name)
		}
	}
	for _, q := range disk {
		if q.Query != "" && !strings.Contains(q.Query, `namespace="tea-a"`) {
			t.Errorf("%s is not scoped to the workspace: %s", q.Name, q.Query)
		}
		if q.Name == "render.keyvalue.connection.limit" && q.Constant != 50 {
			t.Errorf("connection limit = %v", q.Constant)
		}
	}
}

func TestStreamPostgresPoolSeriesReadTheTenantsPooler(t *testing.T) {
	qs := StreamPostgresQueries(PostgresStream{Namespace: "tea-a", Cluster: "dpg-1", Pooler: "dpg-1-pooler", PoolSize: 90})
	byName := map[string]StreamQuery{}
	for _, q := range qs {
		byName[q.Name] = q
	}
	for _, name := range streamPooled {
		q, ok := byName["render.postgres."+name]
		if !ok {
			t.Fatalf("%s is not read for a pooled Postgres", name)
		}
		if q.Constant == 0 && (!strings.Contains(q.Query, `namespace="tea-a",pooler="dpg-1-pooler",database!="pgbouncer"`)) {
			t.Errorf("%s leaves the tenant's pooler: %s", name, q.Query)
		}
	}
	if q := byName["render.postgres.connection.pool.server.limit"]; q.Constant != 90 {
		t.Errorf("server.limit = %v, want the pool size 90", q.Constant)
	}
	if q := byName["render.postgres.connection.pool.wait_time"]; !q.Cumulative || q.Unit != "s" || !strings.HasSuffix(q.Query, "/ 1e6") {
		t.Errorf("wait_time = %+v, want cumulative seconds from microseconds", q)
	}
	if q := byName["render.postgres.connection.pool.server.total"]; !strings.Contains(q.Query, "sv_used") {
		t.Errorf("server.total omits used servers: %s", q.Query)
	}
}
