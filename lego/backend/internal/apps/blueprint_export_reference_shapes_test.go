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
	"testing"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestGenerateBlueprintRoundTripsReferenceShapedEnv: Generate Blueprint names
// every variable sync:false with no value (w4/m741), including ones the sync
// materialized or wired — a fromService host slug kept as a spec literal, a
// fromDatabase reference kept as a SecretKeyRef. Re-validating the export
// against its source plans no change, and syncing it keeps the served entries:
// an unanswered sync:false prompt writes nothing on a service that exists,
// and mergeBlueprintEnv keeps served entries the file does not name.
func TestGenerateBlueprintRoundTripsReferenceShapedEnv(t *testing.T) {
	for _, tc := range []struct {
		name string
		// setup leaves the service's spec holding the shape; it returns the
		// service to export and the spec entries the round trip must keep.
		setup func(t *testing.T, svc *Service) (service string, keep func(appv1alpha1.AppSpec) bool)
	}{
		{
			name: "materialized host reference and literal",
			setup: func(t *testing.T, svc *Service) (string, func(appv1alpha1.AppSpec) bool) {
				t.Helper()
				const manifest = `
services:
  - name: api
    type: pserv
    runtime: image
    image: {url: nginx:1}
  - name: consumer
    type: web
    runtime: image
    image: {url: nginx:1}
    envVars:
      - key: UPSTREAM
        fromService: {type: pserv, name: api, property: host}
      - key: PLAIN
        value: hello
`
				if _, err := svc.DeployStack(context.Background(), DeployRequest{Manifest: manifest}); err != nil {
					t.Fatalf("deploy: %v", err)
				}
				stored := getApp(t, svc.Client, "consumer").Spec
				if stored.Env == nil {
					t.Fatal("setup: consumer has no spec env")
				}
				wantUpstream, wantPlain := "", ""
				for _, e := range stored.Env {
					switch e.Name {
					case "UPSTREAM":
						wantUpstream = e.Value
					case "PLAIN":
						wantPlain = e.Value
					}
				}
				if wantUpstream == "" || wantPlain != "hello" {
					t.Fatalf("setup spec env = %v, want the host slug and PLAIN hello", stored.Env)
				}
				return "consumer", func(got appv1alpha1.AppSpec) bool {
					upstream, plain := "", ""
					for _, e := range got.Env {
						switch e.Name {
						case "UPSTREAM":
							upstream = e.Value
						case "PLAIN":
							plain = e.Value
						}
					}
					return upstream == wantUpstream && plain == wantPlain
				}
			},
		},
		{
			name: "secret wiring",
			setup: func(t *testing.T, svc *Service) (string, func(appv1alpha1.AppSpec) bool) {
				t.Helper()
				ctx := context.Background()
				const manifest = `
services:
  - name: api
    type: pserv
    runtime: image
    image: {url: nginx:1}
`
				if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: manifest}); err != nil {
					t.Fatalf("deploy: %v", err)
				}
				// The shape a fromDatabase reference leaves on spec.Env: a
				// SecretKeyRef wiring (a live database is CI-only, and the
				// export and merge switch on this shape, not the target).
				api := getApp(t, svc.Client, "api")
				api.Spec.Env = append(api.Spec.Env, appv1alpha1.EnvVar{
					Name:      "DATABASE_URL",
					ValueFrom: &appv1alpha1.EnvVarSource{SecretKeyRef: &appv1alpha1.SecretKeySelector{Name: "dpg-probe", Key: "uri"}},
				})
				if err := svc.Client.Update(ctx, api); err != nil {
					t.Fatalf("wire the secret: %v", err)
				}
				return "api", func(got appv1alpha1.AppSpec) bool {
					for _, e := range got.Env {
						if e.Name == "DATABASE_URL" && e.ValueFrom != nil && e.ValueFrom.SecretKeyRef != nil &&
							e.ValueFrom.SecretKeyRef.Name == "dpg-probe" && e.ValueFrom.SecretKeyRef.Key == "uri" {
							return true
						}
					}
					return false
				}
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newCopyEnvService()
			ctx := context.Background()
			service, keep := tc.setup(t, svc)

			out, err := svc.GenerateBlueprint(ctx, GenerateBlueprintRequest{ServiceIDs: []string{service}})
			if err != nil {
				t.Fatalf("GenerateBlueprint: %v", err)
			}
			stack := parseBlueprintStackForTest(t, out.Manifest)
			if len(stack.services) != 1 {
				t.Fatalf("export declares %d services, want only %s\n%s", len(stack.services), service, out.Manifest)
			}
			for _, e := range stack.services[0].env.promptKeys {
				t.Logf("export prompts for %q", e)
			}
			if len(stack.services[0].req.Env) != 0 {
				t.Fatalf("export carries spec literals %v, want sync:false prompts only\n%s", stack.services[0].req.Env, out.Manifest)
			}

			v, err := svc.ValidateBlueprint(ctx, "", out.Manifest, "")
			if err != nil || !v.Valid {
				t.Fatalf("re-validate = %+v, %v; want valid\n%s", v, err, out.Manifest)
			}
			for _, a := range v.Plan.Actions {
				if a.Name == service && a.Operation != BlueprintPlanNoop {
					t.Errorf("re-plan is %q (changed %v), want noop\n%s", a.Operation, a.ChangedFields, out.Manifest)
				}
			}

			if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: out.Manifest}); err != nil {
				t.Fatalf("sync the export: %v", err)
			}
			if got := getApp(t, svc.Client, service).Spec; !keep(got) {
				t.Errorf("spec env after syncing the export = %v, want the served entries kept", got.Env)
			}
		})
	}
}
