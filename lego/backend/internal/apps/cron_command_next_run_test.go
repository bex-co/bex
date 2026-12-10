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
	"fmt"
	"net/http"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// managedCron is a store-managed cron job built from its repository by
// runtime, with a deploy history to keep.
func managedCron(runtime string) *appv1alpha1.App {
	a := managedRepoApp("nightly")
	a.Spec.Type, a.Spec.Schedule, a.Spec.Replicas = appv1alpha1.TypeCronJob, "0 3 * * *", 0
	a.Spec.Runtime = runtime
	if runtime == "docker" {
		a.Spec.BuildCommand, a.Spec.StartCommand, a.Spec.Command = "", "", "./report"
	}
	return a
}

// TestNativeCronCommandSaveOpensNoDeploy is w10/m866's API half. Render's
// dashboard saves a native cron's Command with updateCronJobCommand, which
// answers no build, and the next run uses it on the values of the cron's last
// successful deploy. bex's save opened a settings_change deploy whose release
// carried every Save-only value into the runs. Every surface now saves the
// command for the next run: no deploy row, nothing held for a deploy (so
// undeployedChanges stays false), and the release generation unstamped.
func TestNativeCronCommandSaveOpensNoDeploy(t *testing.T) {
	ctx := context.Background()
	const edited = "./report --since=yesterday"
	saves := map[string]func(t *testing.T, svc *Service){
		"GraphQL setStartCommand (the dashboard's Command row)": func(t *testing.T, svc *Service) {
			cronGraphQL(t, svc, fmt.Sprintf(`mutation { setStartCommand(id: "nightly", command: %q) { id } }`, edited))
		},
		"GraphQL updateCronJob": func(t *testing.T, svc *Service) {
			cronGraphQL(t, svc, fmt.Sprintf(`mutation { updateCronJob(id: "nightly", schedule: "0 3 * * *", command: %q) { id } }`, edited))
		},
		"REST PATCH startCommand": func(t *testing.T, svc *Service) {
			body := fmt.Sprintf(`{"serviceDetails":{"envSpecificDetails":{"startCommand":%q}}}`, edited)
			if rec := serveRESTPatch(t, svc, "nightly", body); rec.Code != http.StatusOK {
				t.Fatalf("PATCH: %d %s", rec.Code, rec.Body)
			}
		},
		"MCP update_service startCommand": func(t *testing.T, svc *Service) {
			call, cleanup := appsMCPClient(t, svc)
			defer cleanup()
			call("update_service", map[string]any{"serviceId": "nightly", "startCommand": edited})
		},
		"MCP update_service command": func(t *testing.T, svc *Service) {
			call, cleanup := appsMCPClient(t, svc)
			defer cleanup()
			call("update_service", map[string]any{"serviceId": "nightly", "command": edited})
		},
		"ServicePatch command": func(t *testing.T, svc *Service) {
			command := edited
			if _, err := svc.ApplyServicePatch(ctx, "nightly", ServicePatch{Command: &command}); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, save := range saves {
		t.Run(name, func(t *testing.T) {
			st := &recordingStore{}
			svc, cl := newService(st, managedCron("go"))
			save(t, svc)
			if len(st.deployCalls) != 0 {
				t.Fatalf("deploy rows %+v, want none for a native cron's command", st.deployCalls)
			}
			a := getApp(t, cl, "nightly")
			if a.Spec.Command != edited || a.Spec.StartCommand != "./app" {
				t.Fatalf("command %q beside start %q, want %q beside the build's ./app", a.Spec.Command, a.Spec.StartCommand, edited)
			}
			for _, key := range []string{appv1alpha1.AnnotationPendingSourceGeneration, appv1alpha1.AnnotationReleaseGeneration} {
				if got, ok := a.Annotations[key]; ok {
					t.Fatalf("%s = %q, want none: the command applies at the next run", key, got)
				}
			}
		})
	}

	// A command save with a release change still rolls that release once.
	t.Run("with a build command", func(t *testing.T) {
		st := &recordingStore{}
		svc, cl := newService(st, managedCron("go"))
		build, start := "go build -o app ./cmd", edited
		if _, err := svc.SetCommands(ctx, "nightly", &build, &start); err != nil {
			t.Fatal(err)
		}
		if len(st.deployCalls) != 1 || st.deployCalls[0].Trigger != store.TriggerSettingsChange {
			t.Fatalf("deploy rows %+v, want one settings_change", st.deployCalls)
		}
		if a := getApp(t, cl, "nightly"); a.Spec.Command != edited {
			t.Fatalf("command = %q, want %q", a.Spec.Command, edited)
		}
	})
}

// A Docker cron's Docker Command starts a build and a deploy on Render
// (updateCronJobDockerCommand answers build { id }), so the dashboard's save
// still deploys, and a REST PATCH, which Render documents as deploying
// nothing, still holds it for the next deploy.
func TestDockerCronCommandSaveStillDeploys(t *testing.T) {
	ctx := context.Background()
	const edited = "./report --since=yesterday"
	t.Run("GraphQL updateCronJob", func(t *testing.T) {
		st := &recordingStore{}
		svc, _ := newService(st, managedCron("docker"))
		cronGraphQL(t, svc, fmt.Sprintf(`mutation { updateCronJob(id: "nightly", schedule: "0 3 * * *", command: %q) { id } }`, edited))
		if len(st.deployCalls) != 1 || st.deployCalls[0].Trigger != store.TriggerSettingsChange {
			t.Fatalf("deploy rows %+v, want one settings_change", st.deployCalls)
		}
	})
	t.Run("REST PATCH", func(t *testing.T) {
		st := &recordingStore{}
		svc, cl := newService(st, managedCron("docker"))
		command := edited
		if _, err := svc.ApplyServicePatch(ctx, "nightly", ServicePatch{StartCommand: &command}); err != nil {
			t.Fatal(err)
		}
		if len(st.deployCalls) != 0 {
			t.Fatalf("deploy rows %+v, want none", st.deployCalls)
		}
		a := getApp(t, cl, "nightly")
		if a.Spec.Command != edited {
			t.Fatalf("command = %q, want %q", a.Spec.Command, edited)
		}
		assertHeldForNextDeploy(t, a, "5")
	})
}

// A build-source-linked native cron reads its source's runtime for display,
// but its own spec carries no repo, so its command is release identity
// (CronCommandOperational is false), not operational: a command save through
// the GraphQL verbs rolls a settings_change deploy, exactly as a Docker
// cron's does. The dashboard must offer it the container path (updateCronJob),
// whose toast says a deploy applies it — not the native path, which saves
// silently (w9/149) while the deploy opens and refuses a clear the server
// honors.
func TestLinkedCronCommandEditStillDeploys(t *testing.T) {
	ctx := context.Background()
	const edited = "./report --since=yesterday"
	linked := func() *appv1alpha1.App {
		a := managedCron("go")
		a.Spec.Command = "./report"
		linkBuildSourceSpec(&a.Spec, appv1alpha1.BuildSourceLink{Name: "carrier", Image: "img:1"})
		return a
	}
	if appv1alpha1.CronCommandOperational(linked().Spec) {
		t.Fatal("linked cron reads as command-operational, want release identity")
	}
	saves := map[string]func(t *testing.T, svc *Service){
		"GraphQL setStartCommand (the dashboard's native Command row)": func(t *testing.T, svc *Service) {
			cronGraphQL(t, svc, fmt.Sprintf(`mutation { setStartCommand(id: "nightly", command: %q) { id } }`, edited))
		},
		"GraphQL updateCronJob": func(t *testing.T, svc *Service) {
			cronGraphQL(t, svc, fmt.Sprintf(`mutation { updateCronJob(id: "nightly", schedule: "0 3 * * *", command: %q) { id } }`, edited))
		},
		"ServicePatch command": func(t *testing.T, svc *Service) {
			command := edited
			if _, err := svc.ApplyServicePatch(ctx, "nightly", ServicePatch{Command: &command}); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, save := range saves {
		t.Run(name, func(t *testing.T) {
			st := &recordingStore{}
			svc, cl := newService(st, linked())
			save(t, svc)
			a := getApp(t, cl, "nightly")
			if a.Spec.Command != edited {
				t.Fatalf("command = %q, want %q", a.Spec.Command, edited)
			}
		})
	}
	t.Run("GraphQL verbs open a deploy", func(t *testing.T) {
		st := &recordingStore{}
		svc, _ := newService(st, linked())
		cronGraphQL(t, svc, fmt.Sprintf(`mutation { setStartCommand(id: "nightly", command: %q) { id } }`, edited))
		if len(st.deployCalls) != 1 || st.deployCalls[0].Trigger != store.TriggerSettingsChange {
			t.Fatalf("deploy rows %+v, want one settings_change: the native path's no-deploy toast would lie", st.deployCalls)
		}
		st = &recordingStore{}
		svc, _ = newService(st, linked())
		cronGraphQL(t, svc, fmt.Sprintf(`mutation { updateCronJob(id: "nightly", schedule: "0 3 * * *", command: %q) { id } }`, edited))
		if len(st.deployCalls) != 1 || st.deployCalls[0].Trigger != store.TriggerSettingsChange {
			t.Fatalf("deploy rows %+v, want one settings_change", st.deployCalls)
		}
	})
}
