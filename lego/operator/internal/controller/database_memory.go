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
