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

package apps

// w34-routine/339: a sync keeps every billed setting its entry omits, not only
// the plan, so the estimate prices an existing resource with the disk,
// scaling, storage, standby and replicas the sync leaves it.

import (
	"context"
	"reflect"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/pricing"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// estimateOf validates manifest and returns its estimate.
func estimateOf(t *testing.T, svc *Service, manifest string) pricing.MonthlyEstimate {
	t.Helper()
	v, err := svc.ValidateBlueprint(paidGateContext(), "", manifest, "")
	if err != nil || !v.Valid || v.EstimatedPricing == nil {
		t.Fatalf("ValidateBlueprint = %+v, %v", v, err)
	}
	return *v.EstimatedPricing
}

func TestAnExistingServiceIsPricedWithTheSettingsItsEntryOmits(t *testing.T) {
	cpu := int32(70)
	autoscaling := func(enabled bool) *appv1alpha1.AutoscalingSpec {
		return &appv1alpha1.AutoscalingSpec{Enabled: enabled, MinReplicas: 1, MaxReplicas: 3, TargetCPUPercent: &cpu}
	}
	const scalingBlock = "    scaling: {minInstances: 1, maxInstances: 3, targetCPUPercent: 70}\n"
	for _, tc := range []struct {
		name     string
		live     func(*appv1alpha1.AppSpec)
		declared string
		total    string
		storage  int32
		variable string
	}{
		{name: "disk", live: func(s *appv1alpha1.AppSpec) {
			s.Disk = &appv1alpha1.DiskSpec{Name: "data", MountPath: "/data", SizeGB: 10}
		}, total: "6.65", storage: 10},
		{name: "declared larger disk", live: func(s *appv1alpha1.AppSpec) {
			s.Disk = &appv1alpha1.DiskSpec{Name: "data", MountPath: "/data", SizeGB: 10}
		}, declared: "    disk: {name: data, mountPath: /data, sizeGB: 20}\n", total: "8.40", storage: 20},
		{name: "declared disk without a size", live: func(s *appv1alpha1.AppSpec) {
			s.Disk = &appv1alpha1.DiskSpec{Name: "data", MountPath: "/data", SizeGB: 5}
		}, declared: "    disk: {name: data, mountPath: /data}\n", total: "5.78", storage: 5},
		{name: "declared new disk without a size", live: func(*appv1alpha1.AppSpec) {},
			declared: "    disk: {name: data, mountPath: /data}\n", total: "6.65", storage: 10},
		{name: "instances", live: func(s *appv1alpha1.AppSpec) { s.Replicas = 3 }, total: "4.90", variable: pricing.VariableMultiInstance},
		{name: "declared one instance", live: func(s *appv1alpha1.AppSpec) { s.Replicas = 3 },
			declared: "    numInstances: 1\n", total: "4.90"},
		{name: "autoscaling", live: func(s *appv1alpha1.AppSpec) { s.Autoscaling = autoscaling(true) },
			total: "4.90", variable: pricing.VariableAutoscaling},
		{name: "autoscaling beside a declared count", live: func(s *appv1alpha1.AppSpec) { s.Autoscaling = autoscaling(true) },
			declared: "    numInstances: 2\n", total: "4.90", variable: pricing.VariableAutoscaling},
		{name: "turned-off autoscaling", live: func(s *appv1alpha1.AppSpec) { s.Autoscaling = autoscaling(false) }, total: "4.90"},
		{name: "declared autoscaling", live: func(s *appv1alpha1.AppSpec) { s.Replicas = 3 },
			declared: scalingBlock, total: "4.90", variable: pricing.VariableAutoscaling},
	} {
		for _, plan := range []string{"", "starter"} {
			t.Run(tc.name+" plan="+plan, func(t *testing.T) {
				live := tenantApp("kept", "tea-a")
				live.Spec = appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Image: "nginx:alpine", Runtime: "image", Tier: "starter", Replicas: 1}
				tc.live(&live.Spec)
				svc, _ := newTenantService(fakeWorkspace{"identity-a": "tea-a"}, live)
				est := estimateOf(t, svc, "services:\n"+keptPlanKinds[0].entry("kept", plan)+tc.declared)
				if est.TotalUSD != tc.total || len(est.Lines) != 1 || est.Lines[0].StorageGB != tc.storage {
					t.Errorf("estimate = %+v, want one line of %s with %d GB", est, tc.total, tc.storage)
				}
				want := []pricing.VariableCost{}
				if tc.variable != "" {
					want = append(want, pricing.VariableCost{Name: "kept", Reason: tc.variable})
				}
				if !reflect.DeepEqual(est.Variable, want) {
					t.Errorf("variable = %+v, want %+v", est.Variable, want)
				}
			})
		}
	}
}

func TestAnExistingPostgresIsPricedWithTheSettingsItsEntryOmits(t *testing.T) {
	live := func() *appv1alpha1.Database {
		return &appv1alpha1.Database{
			ObjectMeta: metav1.ObjectMeta{Name: "dpg-kept", Namespace: "tea-a", Labels: map[string]string{core.LabelTenant: "tea-a"}},
			Spec: appv1alpha1.DatabaseSpec{
				Name: "kept", Plan: "1c-2g", StorageGB: 50, HighAvailability: true,
				ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "kept-r1"}},
			},
		}
	}
	// 1c-2g is $28.00 an instance and storage is $0.21/GB: $38.50 at 50 GB.
	for _, tc := range []struct {
		name, plan, declared string
		allocated            int32
		total                string
		lines                int
		storage              int32
	}{
		{name: "nothing declared", total: "115.50", lines: 3, storage: 50},
		{name: "plan declared", plan: "1c-2g", total: "115.50", lines: 3, storage: 50},
		{name: "all declared", plan: "1c-2g", declared: "    diskSizeGB: 50\n    highAvailability: {enabled: true}\n    readReplicas: [{name: kept-r1}]\n",
			total: "115.50", lines: 3, storage: 50},
		{name: "autoscaled storage", allocated: 60, total: "121.80", lines: 3, storage: 60},
		{name: "standby turned off", declared: "    highAvailability: {enabled: false}\n", total: "77.00", lines: 2, storage: 50},
		{name: "replicas removed", declared: "    readReplicas: []\n", total: "77.00", lines: 2, storage: 50},
		{name: "storage grown", declared: "    diskSizeGB: 100\n", total: "147.00", lines: 3, storage: 100},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := live()
			db.Status.AllocatedStorageGB = tc.allocated
			svc := &Service{Base: &core.Base{Client: fakeClient(db), Namespace: "default", Workspace: fakeWorkspace{"identity-a": "tea-a"}}}
			est := estimateOf(t, svc, "databases:\n"+keptPlanKinds[1].entry("kept", tc.plan)+tc.declared)
			if est.TotalUSD != tc.total || len(est.Lines) != tc.lines {
				t.Fatalf("estimate = %+v, want %d lines totalling %s", est, tc.lines, tc.total)
			}
			for _, line := range est.Lines {
				if line.StorageGB != tc.storage {
					t.Errorf("line %+v, want %d GB", line, tc.storage)
				}
			}
			if err := svc.Client.Get(context.Background(), client.ObjectKeyFromObject(db), db); err != nil {
				t.Fatal(err)
			}
			if want := live().Spec; !reflect.DeepEqual(db.Spec, want) {
				t.Errorf("validation changed the live database: %+v, want %+v", db.Spec, want)
			}
		})
	}
}
