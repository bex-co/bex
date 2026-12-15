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

// paramMaxConnections is PostgreSQL's max_connections, which the operator
// sets from the plan (cnpgClusterSpec).
const paramMaxConnections = "max_connections"

// holdServerConnections keeps a running Cluster's max_connections in desired
// (w6/m1152). PostgreSQL applies a new value only at a restart, and
// CloudNativePG restarts an instance by itself once pending_restart turns
// true, so writing the plan's server figure into every running Cluster would
// restart them all at once. The caller holds it only for an update that takes
// no restart of its own (clusterPodsRoll); a new operand image, a plan change,
// an added instance, the restart verb and hibernation each carry the figure
// with the restart they take anyway. A Cluster whose spec names no figure runs
// PostgreSQL's default, and keeps it.
//
// floor, when positive, is the lowest figure desired may keep: a read
// replica's primary's, because a hot standby whose max_connections is below
// its primary's pauses replay until it restarts.
func holdServerConnections(live *unstructured.Unstructured, desired map[string]any, floor int) {
	parameters, _, _ := unstructured.NestedFieldNoCopy(desired, "postgresql", "parameters")
	params, ok := parameters.(map[string]any)
	if !ok {
		return
	}
	running, found, _ := unstructured.NestedFieldNoCopy(live.Object, "spec", "postgresql", "parameters", paramMaxConnections)
	switch {
	case floor > 0 && (!found || serverConnections(running) < floor):
		params[paramMaxConnections] = strconv.Itoa(floor)
	case found:
		params[paramMaxConnections] = running
	default:
		delete(params, paramMaxConnections)
	}
}

// replicaServerConnections sets a read replica's max_connections, which its
// spec copies from its primary's (readReplicaClusterSpec). A replica that
// takes a restart anyway, a new one included, takes the plan's server figure
// where its primary still runs less, so it never has to restart again when
// its primary moves up. A running one keeps its own figure, never below its
// primary's (holdServerConnections). CloudNativePG orders the standbys of one
// Cluster by itself; a replica is a Cluster of its own, so this is what keeps
// it from ever running below its primary.
func replicaServerConnections(live *unstructured.Unstructured, desired map[string]any, server int32, restarts bool) {
	primary, _, _ := unstructured.NestedFieldNoCopy(desired, "postgresql", "parameters", paramMaxConnections)
	floor := serverConnections(primary)
	if !restarts {
		holdServerConnections(live, desired, floor)
		return
	}
	if int(server) > floor {
		_ = unstructured.SetNestedField(desired, strconv.Itoa(int(server)), "postgresql", "parameters", paramMaxConnections)
	}
}

// serverConnections reads a projected max_connections value, 0 when it is
// absent or not a number.
func serverConnections(value any) int {
	figure, _ := value.(string)
	n, _ := strconv.Atoi(figure)
	return n
}
