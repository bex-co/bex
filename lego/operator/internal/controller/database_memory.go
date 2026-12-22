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

	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/bex-co/bex/lego/types/tiers"
)

// planMemoryMB is the plan's RAM in MiB, which PostgreSQL's memory settings
// are shares of: never the larger container a 256 MB plan runs in
// (w6/m1156). 0 for a plan that names no memory.
func planMemoryMB(plan tiers.PostgresTier) int64 {
	memory, err := resource.ParseQuantity(plan.Memory)
	if err != nil {
		return 0
	}
	return memory.Value() / (1024 * 1024)
}

// renderWorkMemKB is the work_mem Render's configuration file runs on a
// basic_256mb, in kB (docs/render-artifacts/postgres-wal-settings.md, read
// 2026-12-21). It is no simple share of the 256 MB, and no other plan of
// Render's has been read, so bex scales it with the plan's RAM.
const renderWorkMemKB = 1654

// plannerParameters are the planner and memory settings Render's
// configuration file sets (w6/310): on a basic_256mb, effective_cache_size
// 192MB, maintenance_work_mem 16MB, work_mem 1654kB, random_page_cost 1.1
// and effective_io_concurrency 200, where PostgreSQL's defaults plan as if
// the server had 4 GB of cache and spinning disks. The memory settings are
// shares of the plan's RAM: three quarters, a sixteenth, and Render's 1654
// kB per 256 MB. Every plan runs 103 connections, so work_mem keeps one
// share of the RAM per connection on each. The other two are the same on
// every plan. All five reload, so a running database takes them with no
// restart.
func plannerParameters(plan tiers.PostgresTier) map[string]any {
	parameters := map[string]any{
		"random_page_cost":         "1.1",
		"effective_io_concurrency": "200",
	}
	if memoryMB := planMemoryMB(plan); memoryMB > 0 {
		parameters["effective_cache_size"] = strconv.FormatInt(memoryMB*3/4, 10) + "MB"
		parameters["maintenance_work_mem"] = strconv.FormatInt(memoryMB/16, 10) + "MB"
		parameters["work_mem"] = strconv.FormatInt(memoryMB*renderWorkMemKB/256, 10) + "kB"
	}
	return parameters
}

// postgresResources is a CNPG Cluster's resources stanza: requests equal to
// limits, so every instance Pod is Guaranteed.
func postgresResources(cpu, memory string) map[string]any {
	return map[string]any{
		"requests": map[string]any{"cpu": cpu, "memory": memory},
		"limits":   map[string]any{"cpu": cpu, "memory": memory},
	}
}

// holdContainerMemory keeps a running Cluster on its plan's RAM where the plan
// now runs a larger container (tiers.PostgresTier.ContainerMemory, w6/m1156).
// CNPG rolls every instance for a resources change, so writing the container
// memory into each running free and basic-256mb Cluster would restart them
// all at the operator rollout. It holds only a Cluster that runs exactly the
// plan's CPU and RAM, and reports the projected resources so the caller puts
// them back when the Pods roll anyway (clusterPodsRoll): a new operand image,
// an added instance, the restart verb, hibernation or a resume. A plan change
// from another size runs other resources, so it is a resize and takes the
// container memory with it.
func holdContainerMemory(live *unstructured.Unstructured, desired map[string]any, plan tiers.PostgresTier) (projected any, held bool) {
	if live.GetResourceVersion() == "" || plan.ServerMemory() == plan.Memory {
		return nil, false
	}
	running, _, _ := unstructured.NestedMap(live.Object, "spec", "resources")
	if !sameResourceQuantities(running, postgresResources(plan.CPU, plan.Memory)) {
		return nil, false
	}
	projected = desired["resources"]
	desired["resources"] = running
	return projected, true
}
