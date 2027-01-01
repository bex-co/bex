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
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"

	"github.com/bex-co/bex/lego/types/tiers"
)

// TestResourcesForTierReadsTheSharedCatalog pins resourcesForTier's contract
// with lego/types/tiers now that it no longer carries its own ladder: a known
// tier yields requests == limits (Guaranteed QoS) from the catalog, empty or
// unknown tiers stay best-effort (no resource constraints at all — not
// zeroed requests, which would make the pod BestEffort-evictable the same way
// but for the wrong reason).
func TestResourcesForTierReadsTheSharedCatalog(t *testing.T) {
	got := resourcesForTier("standard")
	want := corev1.ResourceRequirements{
		Requests: corev1.ResourceList{
			corev1.ResourceCPU:              resource.MustParse("1"),
			corev1.ResourceMemory:           resource.MustParse("2Gi"),
			corev1.ResourceEphemeralStorage: resource.MustParse("4Gi"),
		},
		Limits: corev1.ResourceList{
			corev1.ResourceCPU:              resource.MustParse("1"),
			corev1.ResourceMemory:           resource.MustParse("2Gi"),
			corev1.ResourceEphemeralStorage: resource.MustParse("4Gi"),
		},
	}
	if !got.Requests.Cpu().Equal(*want.Requests.Cpu()) || !got.Requests.Memory().Equal(*want.Requests.Memory()) {
		t.Errorf("standard requests = %+v, want %+v", got.Requests, want.Requests)
	}
	if !got.Limits.Cpu().Equal(*want.Limits.Cpu()) || !got.Limits.Memory().Equal(*want.Limits.Memory()) {
		t.Errorf("standard limits = %+v, want %+v", got.Limits, want.Limits)
	}
	if got.Requests.Cpu().Cmp(*got.Limits.Cpu()) != 0 || got.Requests.Memory().Cmp(*got.Limits.Memory()) != 0 {
		t.Error("requests must equal limits (Guaranteed QoS)")
	}
}

// Every plan's request is the plan's CPU, what the scheduler, the node's
// kernel and every surface count it by. Its limit is the same for every plan
// but Free, whose instance may use more while its node has CPU to spare
// (w8-routine/m1009), and still less than Starter's half a CPU.
func TestOnlyFreeMayUseMoreThanItsPlansCPU(t *testing.T) {
	starter, _ := tiers.Compute.ByID("starter")
	for _, id := range tiers.Compute.IDs() {
		tier, _ := tiers.Compute.ByID(id)
		got := resourcesForTier(id)
		request, limit := got.Requests[corev1.ResourceCPU], got.Limits[corev1.ResourceCPU]
		if want := resource.MustParse(tier.CPU); request.Cmp(want) != 0 {
			t.Errorf("%s requests %s, want the plan's %s", id, request.String(), want.String())
		}
		if id != tierFree {
			if limit.Cmp(request) != 0 {
				t.Errorf("%s is limited to %s, want its request %s", id, limit.String(), request.String())
			}
			continue
		}
		if want := resource.MustParse("400m"); limit.Cmp(want) != 0 || limit.Cmp(resource.MustParse(starter.CPU)) >= 0 {
			t.Errorf("free is limited to %s, want %s, below Starter's %s", limit.String(), want.String(), starter.CPU)
		}
		if memory := got.Limits[corev1.ResourceMemory]; memory.Cmp(got.Requests[corev1.ResourceMemory]) != 0 {
			t.Errorf("free's memory limit %s is not its request", memory.String())
		}
	}
}

// TestResourcesForTierBindsEphemeralStorage (round-14 #2): the tier
// allocation must carry an equal nonzero ephemeral-storage request and limit
// for EVERY tier in the catalog — tenant code controls its container's
// writable layer and logs, and this is the ceiling that keeps a runaway
// writer inside its own container (kubelet evicts at the limit) instead of on
// the shared node (DiskPressure hits co-tenants). One loop over the catalog
// so a future tier cannot ship unbounded.
func TestResourcesForTierBindsEphemeralStorage(t *testing.T) {
	for _, id := range tiers.Compute.IDs() {
		got := resourcesForTier(id)
		req, ok := got.Requests[corev1.ResourceEphemeralStorage]
		if !ok {
			t.Errorf("resourcesForTier(%q): no ephemeral-storage request", id)
			continue
		}
		lim, ok := got.Limits[corev1.ResourceEphemeralStorage]
		if !ok {
			t.Errorf("resourcesForTier(%q): no ephemeral-storage limit", id)
			continue
		}
		if req.Value() <= 0 {
			t.Errorf("resourcesForTier(%q): ephemeral-storage request = %s, want a positive bound", id, req.String())
		}
		if req.Cmp(lim) != 0 {
			t.Errorf("resourcesForTier(%q): ephemeral-storage request %s != limit %s", id, req.String(), lim.String())
		}
	}
}

func TestResourcesForTierEmptyOrUnknownIsBestEffort(t *testing.T) {
	for _, tier := range []string{"", "gold-plated"} {
		got := resourcesForTier(tier)
		if got.Requests != nil || got.Limits != nil {
			t.Errorf("resourcesForTier(%q) = %+v, want a zero-value ResourceRequirements (best-effort)", tier, got)
		}
	}
}
