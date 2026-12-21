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
