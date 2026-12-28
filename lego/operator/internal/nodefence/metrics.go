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

package nodefence

import (
	"github.com/prometheus/client_golang/prometheus"
	ctrlmetrics "sigs.k8s.io/controller-runtime/pkg/metrics"
)

// The fence's metrics, one per step (docs/runbooks/node-fence.md). The leader
// reports them; a standby reports none.
var (
	watchedNodes = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "bex_node_fence_watched_nodes",
		Help: "Nodes the fence covers, by their Machine's nodepool.",
	}, []string{"pool"})
	unreachableNodes = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "bex_node_fence_unreachable_nodes",
		Help: "Covered nodes the node lifecycle controller marks unreachable now.",
	})
	awaitingPowerOff = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "bex_node_fence_awaiting_power_off_nodes",
		Help: "Unreachable nodes whose power-off the provider has not confirmed yet. Their stateful services stay down until it does.",
	})
	powerOffs = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "bex_node_fence_power_offs_total",
		Help: "Power-off requests sent to the provider, by result (requested, failed).",
	}, []string{"result"})
	powerOffCheckFailures = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "bex_node_fence_power_off_check_failures_total",
		Help: "Reads of a server's power state that failed.",
	})
	fenced = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "bex_node_fence_fenced_total",
		Help: "Nodes marked out of service after the provider confirmed their server off.",
	})
	lifted = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "bex_node_fence_lifted_total",
		Help: "Fences lifted from nodes that were Ready again.",
	})
	refusals = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "bex_node_fence_refusals_total",
		Help: "Checks of an unreachable node the fence declined to act on, by reason " +
			"(too_many_unreachable, provider_id_mismatch, unknown_provider, no_lease).",
	}, []string{"reason"})
	providerReachable = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "bex_node_fence_provider_reachable",
		Help: "1 when the provider took the fence's credential at the last check (every 10 minutes), 0 when it did not.",
	})
	machinesJoined = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "bex_node_fence_machines_joined_total",
		Help: "Machines stamped " + JoinedLabel + " once their node was Ready.",
	})
	edgeLabels = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "bex_node_fence_edge_labels_total",
		Help: "Writes of " + EdgeLabel + "=true to the edge pool's servers, by result (labelled, failed).",
	}, []string{"result"})
	edgeUnlabelled = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "bex_node_fence_edge_unlabelled_servers",
		Help: "Servers of the edge pool's Machines that the fence failed to label " + EdgeLabel + "=true at its last try.",
	})
)

func init() {
	ctrlmetrics.Registry.MustRegister(watchedNodes, unreachableNodes, awaitingPowerOff, powerOffs, powerOffCheckFailures,
		fenced, lifted, refusals, providerReachable, machinesJoined, edgeLabels, edgeUnlabelled)
}
