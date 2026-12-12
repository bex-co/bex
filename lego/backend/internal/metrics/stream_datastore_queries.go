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

import "fmt"

// Attribute keys of Render's datastore series (metrics-streams-reference).
const (
	StreamAttrDatabaseName    = "database_name"
	StreamAttrReplicationHost = "replication_host"
	StreamAttrSlotName        = "slot_name"
)

// PostgresStream describes one CNPG cluster a metrics stream reads: a
// Postgres's own (its primary and HA standby) or one read replica's.
type PostgresStream struct {
	Namespace, Cluster string
	// Replica marks a read replica's own cluster. Its series exclude the
	// primary-only ones, and it alone reports recovery conflicts.
	Replica bool
	// ReplicaClusters are the CNPG clusters of the Postgres's read replicas
	// (a primary only), whose lag the primary's resource reports.
	ReplicaClusters []string
	// ConnectionLimit is the plan's connection limit and DiskBytes its
	// provisioned storage, both answered from the spec.
	ConnectionLimit, DiskBytes float64
	// Pooler is the cluster's CNPG Pooler (PgBouncer), empty when it has none,
	// and PoolSize the server connections it opens to the database.
	Pooler   string
	PoolSize float64
}

// StreamPostgresQueries are the reads for one Postgres cluster: Render's
// render.postgres.* series with a source in bex, and its disk series. Series
// Render has and bex does not (the slow locks') are
// absent, never sent under a made-up value (ADR129 D13).
func StreamPostgresQueries(t PostgresStream) []StreamQuery {
	cluster := fmt.Sprintf(`namespace=%q,cnpg_io_cluster=%q`, t.Namespace, t.Cluster)
	// A primary and its HA standby share a cluster; only the primary serves
	// clients and reports database counters (as the Postgres gauges read).
	primary := ""
	if !t.Replica {
		primary = fmt.Sprintf(` and on (namespace,pod) (cnpg_pg_replication_in_recovery{%s} == 0)`, cluster)
	}
	db := cluster + `,datname!="",datname!~"postgres|template0|template1"`
	dbAttr := map[string]string{"datname": StreamAttrDatabaseName}
	perDB := func(name, unit, metric string, cumulative bool) StreamQuery {
		return StreamQuery{Name: name, Unit: unit, Cumulative: cumulative, Attrs: dbAttr,
			Query: fmt.Sprintf(`max by (pod, datname) (%s{%s}%s)`, metric, db, primary)}
	}
	perPod := func(name, unit, expr string, cumulative bool) StreamQuery {
		return StreamQuery{Name: name, Unit: unit, Cumulative: cumulative,
			Query: fmt.Sprintf(`max by (pod) (%s)`, expr)}
	}
	q := []StreamQuery{
		perPod("render.postgres.checkpoints.timed", "{checkpoint}", checkpointCounter("timed", cluster, primary), true),
		perPod("render.postgres.checkpoints.requested", "{checkpoint}", checkpointCounter("req", cluster, primary), true),
		perPod("render.postgres.checkpoint.age", "s", fmt.Sprintf(`cnpg_bex_checkpoint_age_seconds{%s}%s`, cluster, primary), false),
		{Name: "render.postgres.connections", Unit: "{connection}", Attrs: dbAttr,
			Query: fmt.Sprintf(`sum by (pod, datname) (cnpg_backends_total{%s}%s)`, db, primary)},
		{Name: "render.postgres.connection.limit", Unit: "{connection}", Constant: t.ConnectionLimit},
		perDB("render.postgres.blocks.hit", "{block}", "cnpg_pg_stat_database_blks_hit", true),
		perDB("render.postgres.blocks.read", "{block}", "cnpg_pg_stat_database_blks_read", true),
		perDB("render.postgres.index.blocks.hit", "{block}", "cnpg_bex_database_activity_index_blks_hit", true),
		perDB("render.postgres.index.blocks.read", "{block}", "cnpg_bex_database_activity_index_blks_read", true),
		perDB("render.postgres.table.scans", "{scan}", "cnpg_bex_database_activity_table_seq_scans", true),
		perDB("render.postgres.tuples.inserted", "{tuple}", "cnpg_pg_stat_database_tup_inserted", true),
		perDB("render.postgres.tuples.updated", "{tuple}", "cnpg_pg_stat_database_tup_updated", true),
		perDB("render.postgres.tuples.deleted", "{tuple}", "cnpg_pg_stat_database_tup_deleted", true),
		perDB("render.postgres.tuples.fetched", "{tuple}", "cnpg_pg_stat_database_tup_fetched", true),
		perDB("render.postgres.database.size", "By", "cnpg_pg_database_size_bytes", false),
		perDB("render.postgres.indexes.size", "By", "cnpg_bex_database_indexes_size_bytes", false),
		perDB("render.postgres.deadlocks", "{deadlock}", "cnpg_pg_stat_database_deadlocks", true),
		perDB("render.postgres.temp.bytes", "By", "cnpg_pg_stat_database_temp_bytes", true),
		perDB("render.postgres.temp.files", "{file}", "cnpg_pg_stat_database_temp_files", true),
		perDB("render.postgres.transactions.committed", "{transaction}", "cnpg_pg_stat_database_xact_commit", true),
		perDB("render.postgres.transactions.rolled.back", "{transaction}", "cnpg_pg_stat_database_xact_rollback", true),
		{Name: "render.postgres.transaction.volume", Unit: "{transaction}", Cumulative: true,
			Query: fmt.Sprintf(`sum by (pod) (cnpg_pg_stat_database_xact_commit{%[1]s}%[2]s) + sum by (pod) (cnpg_pg_stat_database_xact_rollback{%[1]s}%[2]s)`, db, primary)},
		perPod("render.postgres.transaction.exhaustion", "%",
			fmt.Sprintf(`floor(max by (pod) (cnpg_pg_database_xid_age{%s}%s) * 100 / %d)`, cluster, primary, postgresXIDScale), false),
	}
	if t.Replica {
		q = append(q, perDB("render.postgres.recovery.conflicts", "{conflict}", "cnpg_pg_stat_database_conflicts", true))
	} else {
		q = append(q, perPod("render.postgres.archiver.failures", "{failure}",
			fmt.Sprintf(`cnpg_pg_stat_archiver_failed_count{%s}%s`, cluster, primary), true))
		q = append(q, streamSlotQueries(cluster, primary)...)
	}
	if len(t.ReplicaClusters) > 0 {
		q = append(q, streamReplicationQueries(t.Namespace, t.Cluster, t.ReplicaClusters)...)
	}
	if t.Pooler != "" {
		q = append(q, streamPoolerQueries(t.Namespace, t.Pooler, t.PoolSize)...)
	}
	return append(q, streamDiskQueries(t.Namespace, instancePods(t.Cluster), pvcPattern(DatastoreDatabase, t.Cluster), t.DiskBytes)...)
}

// streamPoolerQueries are Render's eight render.postgres.connection.pool.*
// series of a pooled database, read from PgBouncer's own pools and stats
// (CNPG's cnpg_pgbouncer_* exporter, scraped for tenant poolers only). Each is
// summed over the pooler's databases, excluding PgBouncer's admin database;
// server.limit is the pool size the plan configures (default_pool_size).
func streamPoolerQueries(namespace, pooler string, poolSize float64) []StreamQuery {
	sel := fmt.Sprintf(`namespace=%q,pooler=%q,database!="pgbouncer"`, namespace, pooler)
	pool := func(column string) string { return fmt.Sprintf(`cnpg_pgbouncer_pools_%s{%s}`, column, sel) }
	gauge := func(name, unit, expr string) StreamQuery {
		return StreamQuery{Name: "render.postgres.connection.pool." + name, Unit: unit, Query: expr}
	}
	return []StreamQuery{
		gauge("client.active", "{connection}", fmt.Sprintf(`sum by (pod) (%s)`, pool("cl_active"))),
		gauge("client.max_wait", "s", fmt.Sprintf(`max by (pod) (%s)`, pool("maxwait"))),
		gauge("client.waiting", "{connection}", fmt.Sprintf(`sum by (pod) (%s)`, pool("cl_waiting"))),
		gauge("server.active", "{connection}", fmt.Sprintf(`sum by (pod) (%s)`, pool("sv_active"))),
		gauge("server.idle", "{connection}", fmt.Sprintf(`sum by (pod) (%s)`, pool("sv_idle"))),
		{Name: "render.postgres.connection.pool.server.limit", Unit: "{connection}", Constant: poolSize},
		gauge("server.total", "{connection}", fmt.Sprintf(`sum by (pod) (%s + %s + %s)`, pool("sv_active"), pool("sv_idle"), pool("sv_used"))),
		{Name: "render.postgres.connection.pool.wait_time", Unit: "s", Cumulative: true,
			Query: fmt.Sprintf(`sum by (pod) (cnpg_pgbouncer_stats_total_wait_time{%s}) / 1e6`, sel)},
	}
}

// checkpointCounter reads a checkpoint counter under both names CloudNativePG
// gives it: pg_stat_bgwriter before PostgreSQL 17, pg_stat_checkpointer after.
func checkpointCounter(kind, cluster, primary string) string {
	return fmt.Sprintf(`(cnpg_pg_stat_bgwriter_checkpoints_%[1]s{%[2]s}%[3]s) or (cnpg_pg_stat_checkpointer_checkpoints_%[1]s{%[2]s}%[3]s)`, kind, cluster, primary)
}

func streamSlotQueries(cluster, primary string) []StreamQuery {
	attrs := map[string]string{"slot_name": StreamAttrSlotName, "database": StreamAttrDatabaseName}
	// The custom CNPG query answers -1 for an unavailable value; filtering it
	// leaves a gap, as an invalidated slot's retained WAL does on Render.
	slot := func(name, unit, gauge string) StreamQuery {
		return StreamQuery{Name: name, Unit: unit, Attrs: attrs,
			Query: fmt.Sprintf(`max by (pod, slot_name, database) ((cnpg_bex_replication_slots_%s{%s,slot_name!=""} >= 0)%s)`, gauge, cluster, primary)}
	}
	throughput := StreamQuery{Name: "render.postgres.replication.slot.throughput", Unit: "By/s", Attrs: attrs,
		Query: fmt.Sprintf(`max by (pod, slot_name, database) (clamp_min(rate(cnpg_bex_replication_slots_confirmed_flush_bytes{%s,slot_name!=""}[2m]), 0)%s)`, cluster, primary)}
	return []StreamQuery{
		slot("render.postgres.replication.slot.active", "1", "active"),
		slot("render.postgres.replication.slot.lag.bytes", "By", "lag_bytes"),
		slot("render.postgres.replication.slot.retained.bytes", "By", "retained_wal_bytes"),
		slot("render.postgres.replication.slot.safe_wal.bytes", "By", "safe_wal_bytes"),
		throughput,
	}
}

// streamReplicationQueries are the primary's two lag series, one point per
// read replica. Both are in milliseconds and carry the replica's CNPG cluster
// as replication_host, which the exporter rewrites to the replica's id.
func streamReplicationQueries(namespace, primary string, replicas []string) []StreamQuery {
	host := map[string]string{"cnpg_io_cluster": StreamAttrReplicationHost}
	return []StreamQuery{
		{Name: "render.postgres.replication.lag", Unit: "ms", Attrs: host,
			Query: fmt.Sprintf(`%s * 1000`, promReplicationLagBy("cnpg_io_cluster", namespace, replicas))},
		{Name: "render.postgres.replication.apply.lag", Unit: "ms", Attrs: host,
			Query: fmt.Sprintf(`label_replace(%s, "cnpg_io_cluster", "$1", "application_name", "(.+)") * 1000`, promReplicationApplyLagQuery(namespace, primary, replicas))},
	}
}

// KeyValueStream describes one Key Value.
type KeyValueStream struct {
	Namespace, Name string
	// ConnectionLimit is the plan's client limit. DiskBytes is its provisioned
	// storage, zero for an in-memory instance, which has no disk.
	ConnectionLimit, DiskBytes float64
}

// StreamKeyValueQueries are the reads for one Key Value: Render's two
// render.keyvalue.* series and its disk series.
func StreamKeyValueQueries(k KeyValueStream) []StreamQuery {
	q := []StreamQuery{
		{Name: "render.keyvalue.connections", Unit: "{connection}",
			Query: fmt.Sprintf(`sum by (pod) (redis_connected_clients{namespace=%q,pod=~%q})`, k.Namespace, instancePods(k.Name))},
		{Name: "render.keyvalue.connection.limit", Unit: "{connection}", Constant: k.ConnectionLimit},
	}
	return append(q, streamDiskQueries(k.Namespace, instancePods(k.Name), pvcPattern(DatastoreKeyValue, k.Name), k.DiskBytes)...)
}

// streamDiskQueries are a datastore's disk series: capacity and usage (the
// service's, not an instance's) when it has a volume, and the cumulative I/O
// of its instances' containers on it, as the Disk Activity graphs read it.
func streamDiskQueries(namespace, pods, pvc string, diskBytes float64) []StreamQuery {
	var q []StreamQuery
	if diskBytes > 0 {
		q = append(q,
			StreamQuery{Name: "render.service.disk.capacity", Unit: "By", Disk: true, Constant: diskBytes},
			StreamQuery{Name: "render.service.disk.usage", Unit: "By", Disk: true,
				Query: fmt.Sprintf(`max(kubelet_volume_stats_used_bytes{namespace=%q,persistentvolumeclaim=~%q})`, namespace, pvc)})
	}
	m := fmt.Sprintf(`namespace=%q,pod=~%q,container!="",device!=%q`, namespace, pods, nodeRootDisk)
	// Per container the maximum over devices (a LUKS volume's I/O is charged
	// to its mapping and to the device under it), then every container of a
	// pod adds up.
	io := func(name, unit, counter string) StreamQuery {
		return StreamQuery{Name: name, Unit: unit, Cumulative: true,
			Query: fmt.Sprintf(`sum by (pod) (max by (pod, container) (%s{%s}))`, counter, m)}
	}
	return append(q,
		io("render.service.disk.read.bytes", "By", "container_fs_reads_bytes_total"),
		io("render.service.disk.read.count", "{operation}", "container_fs_reads_total"),
		io("render.service.disk.write.bytes", "By", "container_fs_writes_bytes_total"),
		io("render.service.disk.write.count", "{operation}", "container_fs_writes_total"))
}
