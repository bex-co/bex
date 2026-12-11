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

import (
	"context"
	"reflect"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestGenerateBlueprintEveryServiceShapeRoundTrips is the export's contract
// (w5/m931): for every service shape, generate_blueprint writes a file that
// validate_bex_yml accepts and that plans no change against the service it
// came from. A Free web service holding a custom maintenance page URL saved
// before the move to Free refused one exports without maintenanceMode, which
// a re-apply reads as keeping the live setting, and its read still reports
// the URL. maintenanceMode carries only the keys that are set, as Render's
// generator writes it (w5/216): `uri` alone for a page saved with
// maintenance off, and no block for one cleared to {enabled: false, uri: ""},
// which exports as a never-set service does.
func TestGenerateBlueprintEveryServiceShapeRoundTrips(t *testing.T) {
	cpu := int32(70)
	page := &appv1alpha1.MaintenanceModeSpec{URI: maintenancePage}
	for _, tc := range []struct {
		name string
		spec appv1alpha1.AppSpec
		// maintenance is the file's maintenanceMode block; nil when the file
		// carries none.
		maintenance map[string]any
	}{
		{name: "free web", spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Image: "nginx:1", Tier: "free"}},
		{name: "free web holding a page URL", spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Image: "nginx:1", Tier: "free", MaintenanceMode: page}},
		{name: "free web with maintenance cleared", spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Image: "nginx:1", Tier: "free",
			MaintenanceMode: &appv1alpha1.MaintenanceModeSpec{}}},
		{name: "starter web with maintenance cleared", spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Image: "nginx:1", Tier: "starter",
			MaintenanceMode: &appv1alpha1.MaintenanceModeSpec{}}},
		{name: "starter web in maintenance", maintenance: map[string]any{"enabled": true, "uri": maintenancePage}, spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Image: "nginx:1", Tier: "starter",
			MaintenanceMode: &appv1alpha1.MaintenanceModeSpec{Enabled: true, URI: maintenancePage}}},
		{name: "starter web in maintenance on the default page", maintenance: map[string]any{"enabled": true}, spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Image: "nginx:1", Tier: "starter",
			MaintenanceMode: &appv1alpha1.MaintenanceModeSpec{Enabled: true}}},
		{name: "starter web with a page URL", maintenance: map[string]any{"uri": maintenancePage}, spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Image: "nginx:1", Tier: "starter", MaintenanceMode: page}},
		{name: "starter web with a pre-deploy command", spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Image: "nginx:1", Tier: "starter", PreDeployCommand: "./migrate", Replicas: 2}},
		{name: "pro web autoscaling", spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Image: "nginx:1", Tier: "pro",
			Autoscaling: &appv1alpha1.AutoscalingSpec{Enabled: true, MinReplicas: 1, MaxReplicas: 3, TargetCPUPercent: &cpu}}},
		{name: "standard web with a disk", spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Image: "nginx:1", Tier: "standard",
			Disk: &appv1alpha1.DiskSpec{Name: "data", MountPath: "/var/data", SizeGB: 10}}},
		{name: "docker web from a repo", spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Repo: "https://github.com/acme/web", Branch: "main",
			Runtime: "docker", DockerfilePath: "Dockerfile", Tier: "starter", HealthCheckPath: "/healthz"}},
		{name: "private service", spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypePrivateService, Image: "api:1", Tier: "starter"}},
		{name: "background worker", spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeBackgroundWorker, Image: "worker:1", Tier: "starter", PreDeployCommand: "./migrate"}},
		{name: "cron job", spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeCronJob, Image: "job:1", Tier: "starter", Schedule: "0 0 * * *", Command: "bin/report"}},
		{name: "static site", spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeStaticSite, Repo: "https://github.com/acme/static", Branch: "main",
			Builder: buildNative, BuildCommand: "make build", PublishPath: "dist", Tier: "free"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "shape", Namespace: "default"}, Spec: tc.spec}
			svc := &Service{Base: &core.Base{Client: fakeClient(app), Namespace: "default"}}
			out, err := svc.GenerateBlueprint(ctx, GenerateBlueprintRequest{ServiceIDs: []string{"shape"}})
			if err != nil {
				t.Fatalf("GenerateBlueprint: %v", err)
			}
			byName, _ := generatedServicesByName(t, out.Manifest)
			if got, _ := byName["shape"]["maintenanceMode"].(map[string]any); !reflect.DeepEqual(got, tc.maintenance) {
				t.Fatalf("maintenanceMode = %#v, want %#v:\n%s", got, tc.maintenance, out.Manifest)
			}
			v, err := svc.ValidateBlueprint(ctx, "", out.Manifest, "")
			if err != nil || !v.Valid {
				t.Fatalf("validate_bex_yml refuses the export: %+v, %v\n%s", v.Errors, err, out.Manifest)
			}
			if v.Plan == nil || len(v.Plan.Actions) != 1 || v.Plan.Actions[0].Operation != BlueprintPlanNoop {
				t.Fatalf("the export re-plans as %+v, want one noop:\n%s", v.Plan, out.Manifest)
			}
			read, err := svc.Get(ctx, "shape")
			if err != nil {
				t.Fatal(err)
			}
			if read.MaintenanceMode != maintenanceModeView(tc.spec.MaintenanceMode) {
				t.Fatalf("service read reports maintenance %+v, want the stored %+v", read.MaintenanceMode, tc.spec.MaintenanceMode)
			}
		})
	}
}
