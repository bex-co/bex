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

package drainguard

import (
	"github.com/prometheus/client_golang/prometheus"
	ctrlmetrics "sigs.k8s.io/controller-runtime/pkg/metrics"
)

// Why a hold ended: the reason label of releasesTotal.
const (
	// releaseReady: nothing left on the node a hold protects.
	releaseReady = "ready"
	// releaseTimeout: the hold reached its bound with a service, a cron run or
	// a sandbox still on the node.
	releaseTimeout = "timeout"
	// releaseNodeNotReady: nothing on the node was serving.
	releaseNodeNotReady = "node_not_ready"
	// releaseNoNode: the Machine never had a node, or its node is gone.
	releaseNoNode = "no_node"
)

// What a release leaves for the drain to take down: the kind label of
// leftToDrainTotal.
const (
	leftDiskService = "disk_service"
	leftDatastore   = "datastore"
	leftSandbox     = "sandbox"
)

// drain-guard's metrics (docs/runbooks/drain-guard.md). A hold in progress when
// drain-guard restarts is counted again by the new process.
var (
	holdsTotal = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "bex_drain_guard_holds_total",
		Help: "Deleting Machines whose drain drain-guard held.",
	})
	releasesTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "bex_drain_guard_releases_total",
		Help: "Holds released, by reason (ready, timeout, node_not_ready, no_node).",
	}, []string{"reason"})
	holdSeconds = prometheus.NewHistogram(prometheus.HistogramOpts{
		Name:    "bex_drain_guard_hold_duration_seconds",
		Help:    "Time from a Machine's deletion to the release of its drain.",
		Buckets: []float64{5, 15, 30, 60, 120, 300, 600, 900, 3600, 7200, 14400, 21600, 28800}, // hours: the sandbox pool
	})
	leftToDrainTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "bex_drain_guard_left_to_drain_total",
		Help: "Instances a release left for the drain to take down, by kind: disk_service (cannot overlap two instances), datastore (Postgres and Key Value pods) and sandbox (still running when the hold reached its bound).",
	}, []string{"kind"})
	steeringRelaxedTotal = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "bex_drain_guard_steering_relaxed_total",
		Help: "Drains during which a pod fit on no surviving node, so the leaving nodes took pods again.",
	})
)

func init() {
	ctrlmetrics.Registry.MustRegister(holdsTotal, releasesTotal, holdSeconds, leftToDrainTotal, steeringRelaxedTotal)
	// A counter first seen at 1 has no increase: every series starts at 0.
	for _, reason := range []string{releaseReady, releaseTimeout, releaseNodeNotReady, releaseNoNode} {
		releasesTotal.WithLabelValues(reason)
	}
	for _, kind := range []string{leftDiskService, leftDatastore, leftSandbox} {
		leftToDrainTotal.WithLabelValues(kind)
	}
}
