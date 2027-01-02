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
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/bex-co/bex/lego/types/tiers"
)

// haFailoverDelaySeconds is CNPG's spec.failoverDelay on a Cluster with a
// standby: how long CNPG waits, from the moment it finds the primary
// unhealthy, before it promotes the standby. Render fails over "whenever your
// primary instance becomes unavailable for 30 seconds", so a primary that
// comes back sooner keeps its role and its last asynchronous writes
// (w6/m1094). CNPG's default, 0, promoted within seconds of a primary that
// crashed twice in a row. A planned switchover
// (spec.failoverAt) names its target itself and does not wait. Measured on
// dev-6: ADR009 § Failover.
const haFailoverDelaySeconds int64 = 25

// smartShutdownTimeoutSeconds is CNPG's spec.smartShutdownTimeout on every
// Cluster: how long an instance whose Pod is deleted (an eviction, a resize, a
// restart) lets its open sessions finish before a fast shutdown ends them.
// CNPG's 180 s default held a deleted HA primary for three minutes whenever a
// client pool or PgBouncer kept a session open, and the standby could not take
// the primary lease until it stopped, so the failover took about 190 s
// instead of Render's 30 (w6/288). Ten seconds lets a running transaction
// commit and leaves the old primary stopped well inside
// haFailoverDelaySeconds. The instance manager reads it from the Cluster at
// shutdown, so changing it rolls no Pod. Measured on dev-6: ADR009 § Failover.
const smartShutdownTimeoutSeconds int64 = 10

// instanceStopDelaySeconds is CNPG's spec.stopDelay on every Cluster: each
// instance Pod's termination grace period, and the time the instance
// manager's fast shutdown may take after the smart one. CNPG creates a
// deleted instance's replacement only once the old Pod is gone, so the delay
// is also how long a restart can keep a database down when the old Pod
// outlives its PostgreSQL. With CNPG's 1800 s default, a database whose
// PostgreSQL had stopped in 12 s stayed down 30½ minutes, because its
// instance manager never exited (ADR009 § Failover). A clean stop on
// production took at most 26 s in the month to 2027-01-02: the smart
// shutdown's 10 s, a CHECKPOINT of at most the largest plan's 1 GB of
// shared_buffers (production's immediate checkpoints wrote 92 to 494 MB/s),
// the fast shutdown and the last WAL's archive (up to 11 s). Two minutes
// leaves over four times that. A Pod's grace period cannot change, so an
// existing Cluster takes the delay only when its Pods roll anyway
// (holdStopDelay).
const instanceStopDelaySeconds int64 = 120

// holdStopDelay keeps a live Cluster's stopDelay in a desired spec whose Pods
// are not otherwise rolling: CNPG recreates every instance Pod to change its
// grace period.
func holdStopDelay(live *unstructured.Unstructured, desired map[string]any) {
	if delay, found, _ := unstructured.NestedFieldNoCopy(live.Object, "spec", "stopDelay"); found {
		desired["stopDelay"] = delay
		return
	}
	delete(desired, "stopDelay")
}

// standbyPrimaryLease is CNPG's spec.primaryLease on a Cluster with a standby.
// A standby named the new primary promotes itself once the old one has released
// the Cluster's Lease, or once it has watched that Lease go unrenewed for
// leaseDurationSeconds: the primary renews it every 2 s and keeps doing so
// until PostgreSQL has stopped. Only a failover away from a primary nobody can
// reach waits that out, and one starts only after 15 s of silence
// (nodeFailoverSilence) or 25 s (haFailoverDelaySeconds), so CNPG's 15 s more
// ran past Render's 30 (w6/m1094). The renew deadline must stay below the
// duration. The instance managers read both from the Cluster, so changing them
// rolls no Pod. Measured on dev-6: ADR009 § Failover.
func standbyPrimaryLease() map[string]any {
	return map[string]any{"leaseDurationSeconds": int64(10), "renewDeadlineSeconds": int64(8)}
}

// databaseInstanceCount is the primary Cluster's instances: the plan's, and a
// standby with HA. Read replicas are clusters of their own
// (database_replicas.go), so the HA standby is the only standby CNPG can
// promote and no replica URL ever reads it (w6/m467).
func databaseInstanceCount(plan tiers.PostgresTier, highAvailability bool) int64 {
	base := max(int64(1), int64(plan.Instances))
	if highAvailability {
		base = max(base, 2)
	}
	return base
}

func cnpgObservedInstanceCount(cluster *unstructured.Unstructured) int64 {
	observed, _, _ := unstructured.NestedInt64(cluster.Object, "status", "instances")
	ready, _, _ := unstructured.NestedInt64(cluster.Object, "status", "readyInstances")
	return max(observed, ready)
}
