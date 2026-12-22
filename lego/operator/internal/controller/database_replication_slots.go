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

package controller

import "strconv"

const (
	// paramMaxReplicationSlots is PostgreSQL's max_replication_slots. It
	// takes a restart.
	paramMaxReplicationSlots = "max_replication_slots"
	// renderReplicationSlots is the max_replication_slots Render's reference
	// database runs, PostgreSQL's default (w6/315;
	// docs/render-artifacts/postgres-wal-settings.md, read 2026-12-01 and
	// 2026-12-21).
	renderReplicationSlots = 10
	// cnpgReplicationSlots is the max_replication_slots CloudNativePG 1.30.1's
	// CnpgConfigurationSettings runs (pkg/postgres/configuration.go). Its
	// defaulting webhook writes it into every Cluster's spec.
	cnpgReplicationSlots = 32
	// activeReplicationOriginsMajor is the first major whose subscriptions'
	// replication origins have a setting of their own,
	// max_active_replication_origins, rather than max_replication_slots.
	activeReplicationOriginsMajor = 18
)

// replicationSlotsParameter is the max_replication_slots the database of p
// runs: Render's 10, which holds every slot bex's own replication takes. An
// HA standby holds one on its primary, a read replica none, and a replica's
// copy one more while it lasts (pg_basebackup's temporary slot): on dev-6 an
// HA database held 4 at most while it created five read replicas at once.
//
// A database that publishes keeps CloudNativePG's 32. Its slots are its
// subscribers': one for each subscription, whether or not it is connected,
// one for each table its initial copy is syncing, and any the publisher role
// creates for itself. So their number is the tenant's, and a slot outlives
// the connection that max_wal_senders limits. A subscriber on a major below
// 18 keeps 32 too, as max_replication_slots also counts the replication
// origins its subscriptions track there. PostgreSQL refuses to start with
// more slots or tracked origins than the setting, so neither is lowered under
// a count the tenant controls.
//
// It takes a restart, so a running Cluster keeps its own figure until a
// restart it takes anyway (holdRestartParameter), and a read replica copies
// its primary's (readReplicaClusterSpec): no hot standby needs its primary's
// figure.
func replicationSlotsParameter(p clusterParams) string {
	lr := p.logicalReplication
	if lr.Publishes() || (lr.Subscribes() && runningMajor(p) < activeReplicationOriginsMajor) {
		return strconv.Itoa(cnpgReplicationSlots)
	}
	return strconv.Itoa(renderReplicationSlots)
}
