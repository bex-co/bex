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

import (
	"strconv"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

const (
	// paramMaxWorkerProcesses is PostgreSQL's max_worker_processes, the pool
	// every background worker and parallel worker is taken from.
	paramMaxWorkerProcesses = "max_worker_processes"
	// cnpgWorkerProcesses is the max_worker_processes CloudNativePG 1.30.1's
	// CnpgConfigurationSettings runs a Cluster whose spec names none at
	// (pkg/postgres/configuration.go).
	cnpgWorkerProcesses = 32
)

// workerParameters are the worker counts Render's configuration file runs on
// a basic_256mb (w6/311; docs/render-artifacts/postgres-wal-settings.md, read
// 2026-12-21): max_worker_processes 8, and one parallel worker in
// all, for a query and for maintenance, where CloudNativePG runs 32 and 32
// and PostgreSQL 2 and 2. Every plan runs them: bex's largest plan has 2
// CPUs, which a query's leader and its one worker fill.
//
// 8 holds every background worker a bex database can run at once with one
// parallel worker: the logical replication launcher, the 4 apply, table sync
// and parallel apply workers of max_logical_replication_workers, TimescaleDB's
// launcher on 13-18, and the slot sync worker of an HA publisher's standby on
// 17 or later or pg_failover_slots' worker on 13-16. That is 8 on a 13-16 HA
// database that both publishes and subscribes, and 7 at most otherwise.
// TimescaleDB starts a scheduler and job workers only in a database that has
// the extension, which no tenant can create (ADR092 D3), and pg_duckdb starts
// none without MotherDuck. Autovacuum has slots of its own.
//
// The three parallel settings reload. max_worker_processes takes a restart,
// so a running Cluster keeps its own until a restart it takes anyway
// (holdRestartParameter), and a read replica follows its primary down only
// once its primary has restarted (replicaWorkerProcesses).
func workerParameters() map[string]any {
	return map[string]any{
		paramMaxWorkerProcesses:            "8",
		"max_parallel_workers":             "1",
		"max_parallel_workers_per_gather":  "1",
		"max_parallel_maintenance_workers": "1",
	}
}

// clusterWorkerProcesses is the max_worker_processes a Cluster's spec runs,
// and 0 for a Cluster not yet created. CloudNativePG's defaulting webhook
// writes its 32 into the spec of every Cluster it admits, so a live one names
// a figure.
func clusterWorkerProcesses(cluster *unstructured.Unstructured) int {
	if cluster.GetResourceVersion() == "" {
		return 0
	}
	spec, _ := cluster.Object["spec"].(map[string]any)
	return specWorkerProcesses(spec)
}

// specWorkerProcesses is the max_worker_processes a Cluster spec runs:
// CloudNativePG's 32 where it names none.
func specWorkerProcesses(spec map[string]any) int {
	figure, found, _ := unstructured.NestedFieldNoCopy(spec, "postgresql", "parameters", paramMaxWorkerProcesses)
	if !found {
		return cnpgWorkerProcesses
	}
	return settingFigure(figure)
}

// replicaWorkerProcesses sets a read replica's max_worker_processes, which
// its spec copies from its primary's (readReplicaClusterSpec). A hot standby
// that runs fewer than its primary stops replaying: it pauses, and a restart
// on the lower figure refuses to start. CloudNativePG orders this within one
// Cluster: a decrease restarts the primary in place first, and a standby
// starts on the larger of its spec and the figure its pg_control last
// replayed. A read replica is a Cluster of its own, so it never goes below
// primaryBefore, the figure its primary's spec ran before this pass: the
// primary restarts onto a lower figure with the pass that writes it, so a
// replica that rolls in the same pass keeps the higher one and takes the lower
// figure at its next restart. One that does not restart keeps its own figure,
// never below its primary's.
func replicaWorkerProcesses(live *unstructured.Unstructured, desired map[string]any, primaryBefore int, restarts bool) {
	primary := specWorkerProcesses(desired)
	floor := max(primary, primaryBefore)
	if !restarts {
		holdRestartParameter(live, desired, paramMaxWorkerProcesses, cnpgWorkerProcesses, floor)
		return
	}
	if floor > primary {
		_ = unstructured.SetNestedField(desired, strconv.Itoa(floor), "postgresql", "parameters", paramMaxWorkerProcesses)
	}
}
