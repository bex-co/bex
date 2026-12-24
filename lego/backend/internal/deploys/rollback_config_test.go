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

package deploys

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Rollback selects historical runtime inputs while saved settings remain ready
// for the next standard deploy (w5/m107).

// rollbackFixture: D1 (generation 1) live and served, D2 (generation 2) the current
// release. The operator recorded D1's release as the snapshots and record below.
func rollbackFixture(t *testing.T, withRecord bool) (*Service, client.Client, store.Deploy) {
	t.Helper()
	ctx := context.Background()
	ds := newFakeStore()
	d1, _ := ds.CreateDeploy(ctx, "srv-1", "create", "web:v1", 1, store.CommitInfo{}, "")
	if won, err := ds.CloseDeploy(ctx, d1.ID, store.DeployLive, "web:v1"); err != nil || !won {
		t.Fatalf("close d1: %v %v", won, err)
	}
	d2, _ := ds.CreateDeploy(ctx, "srv-1", "config_change", "web:v2", 2, store.CommitInfo{}, "")
	if won, err := ds.CloseDeploy(ctx, d2.ID, store.DeployLive, "web:v2"); err != nil || !won {
		t.Fatalf("close d2: %v %v", won, err)
	}

	app := sampleApp("web", "srv-1")
	app.Generation = 2
	app.Spec.Image = "web:v2"
	app.Spec.EnvFromSecret = "web-env"
	app.Spec.StartCommand = "./server --v2"
	app.Spec.AutoDeploy = true
	app.Spec.Tier = "standard" // plan must NOT roll back
	objs := []client.Object{app,
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "web-env", Namespace: "default"}, Data: map[string][]byte{"KEEP": []byte("saved-new"), "ADDED": []byte("B")}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "web-files", Namespace: "default"}, Data: map[string][]byte{"config.txt": []byte("file-B")}},
		&corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: appv1alpha1.ReleaseSnapshotName("web-env", 1), Namespace: "default"},
			Data:       map[string][]byte{"KEEP": []byte("old")},
		},
	}
	if withRecord {
		spec, _ := json.Marshal(appv1alpha1.ReleaseRecordSpec{StartCommand: "./server --v1"})
		objs = append(objs, &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: appv1alpha1.ReleaseRecordName("web", 1), Namespace: "default"},
			Data:       map[string][]byte{appv1alpha1.ReleaseRecordSpecKey: spec},
		})
	}
	svc, cl := newService(ds, objs...)
	return svc, cl, d1
}

func TestRollbackPreservesSavedSettingsAndSelectsTargetRuntime(t *testing.T) {
	svc, cl, d1 := rollbackFixture(t, true)
	if _, err := svc.Rollback(context.Background(), "web", d1.ID); err != nil {
		t.Fatal(err)
	}
	assertSavedRollbackSettings(t, cl)
	got := getApp(t, cl, "web")
	selected := got.Spec.ReleaseConfig
	if selected == nil || selected.Generation != 3 || selected.SourceGeneration != 1 || selected.Image != "web:v1" || selected.PreserveGroupValues {
		t.Fatalf("runtime selection = %+v, want rollback of generation1 in release3", selected)
	}
	if len(svc.Store.(*fakeStore).setImage) != 0 {
		t.Fatal("rollback changed the saved row image")
	}
}

func assertSavedRollbackSettings(t *testing.T, cl client.Client) {
	t.Helper()
	got := getApp(t, cl, "web")
	if got.Spec.StartCommand != "./server --v2" || got.Spec.Image != "web:v2" || got.Spec.Tier != "standard" {
		t.Fatalf("saved configuration was changed: command %q image %q tier %q", got.Spec.StartCommand, got.Spec.Image, got.Spec.Tier)
	}
	for _, tc := range []struct{ name, key, value string }{{"web-env", "KEEP", "saved-new"}, {"web-env", "ADDED", "B"}, {"web-files", "config.txt", "file-B"}} {
		secret := &corev1.Secret{}
		if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: tc.name}, secret); err != nil {
			t.Fatal(err)
		}
		if string(secret.Data[tc.key]) != tc.value {
			t.Fatalf("saved %s/%s changed", tc.name, tc.key)
		}
	}
}

func TestRollbackRestartAndNextDeployKeepSeparateConfigurations(t *testing.T) {
	ctx := context.Background()
	svc, cl, d1 := rollbackFixture(t, true)
	rolled, err := svc.Rollback(ctx, "web", d1.ID)
	if err != nil {
		t.Fatal(err)
	}
	ds := svc.Store.(*fakeStore)
	if _, err := ds.CloseDeploy(ctx, rolled.ID, store.DeployLive, "web:v1"); err != nil {
		t.Fatal(err)
	}
	app := getApp(t, cl, "web")
	app.Generation = 3
	if err := cl.Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(appv1alpha1.ReleaseRecordSpec{StartCommand: "./server --v1"})
	if err := cl.Create(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "default", Name: appv1alpha1.ReleaseRecordName("web", 3)}, Data: map[string][]byte{appv1alpha1.ReleaseRecordSpecKey: raw}}); err != nil {
		t.Fatal(err)
	}
	restarted, err := svc.Restart(ctx, "web")
	if err != nil {
		t.Fatal(err)
	}
	selected := getApp(t, cl, "web").Spec.ReleaseConfig
	if selected == nil || selected.SourceGeneration != 3 || selected.Generation != 4 || selected.Image != "web:v1" || !selected.PreserveGroupValues || restarted.Image != "web:v1" {
		t.Fatalf("restart did not keep rollback runtime: %+v, %+v", selected, restarted)
	}
	assertSavedRollbackSettings(t, cl)
	next, err := svc.Trigger(ctx, "web", TriggerParams{})
	if err != nil {
		t.Fatal(err)
	}
	if getApp(t, cl, "web").Spec.ReleaseConfig != nil || next.Image != "web:v2" {
		t.Fatalf("normal deploy did not return to saved B: %+v", next)
	}
	assertSavedRollbackSettings(t, cl)
}

func TestRollbackTurnsAutoDeployOff(t *testing.T) {
	svc, cl, d1 := rollbackFixture(t, true)
	sink := &deployHookAuditSink{}
	svc.Audit = sink
	if _, err := svc.Rollback(context.Background(), "web", d1.ID); err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if getApp(t, cl, "web").Spec.AutoDeploy {
		t.Error("a rollback must turn auto-deploy off so the next push does not undo it")
	}
	// Render's Auto Deploy Disabled says why (w3/m317): reason rollback, and the
	// trigger that was on before it.
	var disabled []core.AuditEvent
	for _, ev := range sink.events {
		if ev.Verb == core.AuditVerbSetAutoDeploy {
			disabled = append(disabled, ev)
		}
	}
	if len(disabled) != 1 || disabled[0].AutoDeployEnabled == nil || *disabled[0].AutoDeployEnabled ||
		disabled[0].AutoDeployReason == nil || *disabled[0].AutoDeployReason != core.AutoDeployReasonRollback ||
		disabled[0].AutoDeployTrigger == nil || *disabled[0].AutoDeployTrigger != "commit" {
		t.Fatalf("auto-deploy audit = %+v, want one disable with reason rollback from trigger commit", disabled)
	}
}

// No record: the target predates snapshots or was reclaimed. The rollback still
// restores the image — it must not fail — but it must not invent a configuration.
func TestRollbackWithoutARecordSelectsOnlyTheImage(t *testing.T) {
	svc, cl, d1 := rollbackFixture(t, false)
	if _, err := svc.Rollback(context.Background(), "web", d1.ID); err != nil {
		t.Fatal(err)
	}
	assertSavedRollbackSettings(t, cl)
	selected := getApp(t, cl, "web").Spec.ReleaseConfig
	if selected == nil || selected.SourceGeneration != 0 || selected.Image != "web:v1" {
		t.Fatalf("legacy selection = %+v", selected)
	}
}

// w37/m1145: these lines went through controller-runtime's logger, which
// bex-api never set, so each was dropped after a stack dump. They print
// through bex-api's own log, naming the service, the target and its release.
func TestARollbackSaysWhatItCannotRestoreInBexAPIsLog(t *testing.T) {
	for _, tc := range []struct {
		name       string
		withRecord bool
		want       string
	}{
		{"no record", false, "selects image only: target configuration record is unavailable"},
		{"a record from before runtime settings", true, "runs the saved port, shutdown delay and pre-deploy command: target record predates them"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _, d1 := rollbackFixture(t, tc.withRecord)
			var logged bytes.Buffer
			previous := log.Writer()
			log.SetOutput(&logged)
			_, err := svc.Rollback(context.Background(), "web", d1.ID)
			log.SetOutput(previous)
			if err != nil {
				t.Fatal(err)
			}
			want := fmt.Sprintf("deploys: release of web to %s (generation 1) %s", d1.ID, tc.want)
			if !strings.Contains(logged.String(), want) {
				t.Fatalf("bex-api's log = %q, want a line with %q", logged.String(), want)
			}
		})
	}
}

func TestRollbackRejectsCorruptRecordWithoutChangingSavedState(t *testing.T) {
	ctx := context.Background()
	svc, cl, d1 := rollbackFixture(t, true)
	rec := &corev1.Secret{}
	if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: appv1alpha1.ReleaseRecordName("web", 1)}, rec); err != nil {
		t.Fatal(err)
	}
	rec.Data[appv1alpha1.ReleaseRecordSpecKey] = []byte("invalid json")
	if err := cl.Update(ctx, rec); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Rollback(ctx, "web", d1.ID); err == nil {
		t.Fatal("corrupt configuration record was accepted")
	}
	assertSavedRollbackSettings(t, cl)
	if got := getApp(t, cl, "web"); got.Spec.ReleaseConfig != nil || got.Spec.RestartedAt != "" {
		t.Fatal("failed rollback opened a release")
	}
	if len(svc.Store.(*fakeStore).byApp["srv-1"]) != 2 {
		t.Fatal("failed rollback opened a deploy row")
	}
}

// rollbackSurface rolls web back to deployID through one surface, reporting
// whether it was accepted and what it answered.
type rollbackSurface struct {
	name string
	roll func(t *testing.T, svc *Service, deployID string) (bool, string)
}

func rollbackSurfaces() []rollbackSurface {
	gql := func(arg string) func(*testing.T, *Service, string) (bool, string) {
		return func(t *testing.T, svc *Service, deployID string) (bool, string) {
			res := graphql.Do(graphql.Params{Schema: testSchema(t, svc), Context: context.Background(),
				RequestString: `mutation { rollbackService(serviceId: "web", deployId: "` + deployID + `"` + arg + `) { id } }`})
			if len(res.Errors) > 0 {
				return false, res.Errors[0].Message
			}
			return true, ""
		}
	}
	return []rollbackSurface{
		{"REST", func(t *testing.T, svc *Service, deployID string) (bool, string) {
			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest("POST", "/v1/services/web/rollback", strings.NewReader(`{"deployId":"`+deployID+`"}`)))
			if rec.Code != http.StatusCreated && rec.Code != http.StatusConflict {
				t.Fatalf("REST rollback = %d, want 201 or 409: %s", rec.Code, rec.Body)
			}
			return rec.Code == http.StatusCreated, rec.Body.String()
		}},
		{"GraphQL without disableAutoDeploy", gql("")},
		{"GraphQL with disableAutoDeploy false", gql(", disableAutoDeploy: false")},
		{"GraphQL with disableAutoDeploy true, as the dashboard sends", gql(", disableAutoDeploy: true")},
		{"MCP", func(t *testing.T, svc *Service, deployID string) (bool, string) {
			res, err := newMCPSession(t, svc).CallTool(context.Background(), &mcp.CallToolParams{Name: "rollback_deploy", Arguments: map[string]any{"serviceId": "web", "deployId": deployID}})
			if err != nil {
				t.Fatalf("rollback_deploy: %v", err)
			}
			var text strings.Builder
			for _, c := range res.Content {
				if tc, ok := c.(*mcp.TextContent); ok {
					text.WriteString(tc.Text)
				}
			}
			return !res.IsError, text.String()
		}},
	}
}

// w41/004: "A successfully triggered rollback disables automatic deploys for
// your service, even if the rollback deploy fails" (render.com/docs/rollbacks,
// read 2026-12-21), above both its Dashboard and API tabs. Every surface turns
// auto-deploy off with reason rollback, GraphQL whatever disableAutoDeploy
// says, and the rollback deploy failing leaves it off. A refused rollback
// (409) leaves it on and records nothing.
func TestRollbackTurnsAutoDeployOffOnEverySurface(t *testing.T) {
	for _, surface := range rollbackSurfaces() {
		t.Run(surface.name, func(t *testing.T) {
			svc, cl, d1 := rollbackFixture(t, true)
			sink := &deployHookAuditSink{}
			svc.Audit = sink
			ds := svc.Store.(*fakeStore)

			live := ds.byApp["srv-1"][0]
			if accepted, body := surface.roll(t, svc, live.ID); accepted || !strings.Contains(body, "already live") {
				t.Fatalf("rollback to the live deploy: accepted=%v %q, want refused as already live", accepted, body)
			}
			if got := getApp(t, cl, "web"); !got.Spec.AutoDeploy || core.AutoDeployDisabledReason(got) != "" || len(autoDeployEvents(sink)) != 0 {
				t.Fatalf("after a refused rollback: autoDeploy %v reason %q events %d, want on, none, 0", got.Spec.AutoDeploy, core.AutoDeployDisabledReason(got), len(autoDeployEvents(sink)))
			}

			if accepted, body := surface.roll(t, svc, d1.ID); !accepted {
				t.Fatalf("rollback to %s refused: %s", d1.ID, body)
			}
			got := getApp(t, cl, "web")
			if got.Spec.AutoDeploy || core.AutoDeployDisabledReason(got) != core.AutoDeployReasonRollback {
				t.Fatalf("after the rollback: autoDeploy %v reason %q, want off with reason rollback", got.Spec.AutoDeploy, core.AutoDeployDisabledReason(got))
			}
			if evs := autoDeployEvents(sink); len(evs) != 1 || evs[0].AutoDeployReason == nil || *evs[0].AutoDeployReason != core.AutoDeployReasonRollback {
				t.Fatalf("auto-deploy events = %+v, want one rollback disable", evs)
			}

			rolled := ds.byApp["srv-1"][0]
			if rolled.Trigger != store.TriggerRollback || rolled.RollbackOf != d1.ID {
				t.Fatalf("newest deploy = %+v, want the rollback of %s", rolled, d1.ID)
			}
			if won, err := ds.CloseDeploy(context.Background(), rolled.ID, store.DeployUpdateFailed, ""); err != nil || !won {
				t.Fatalf("fail the rollback deploy: won=%v err=%v", won, err)
			}
			if got := getApp(t, cl, "web"); got.Spec.AutoDeploy {
				t.Fatal("a failed rollback deploy turned auto-deploy back on")
			}
		})
	}
}

// A failed configuration-only release can share the previous live image.
// Recovery remains actionable, while repeating the selected live release does not.
func TestRollbackCapabilitiesFollowSelectedReleaseAndConfigGeneration(t *testing.T) {
	ctx := context.Background()
	svc, cl, d1 := rollbackFixture(t, true)
	app := getApp(t, cl, "web")
	app.Spec.Image = "web:v1"
	app.Annotations = map[string]string{appv1alpha1.AnnotationReleaseGeneration: "2"}
	if err := cl.Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	ds := svc.Store.(*fakeStore)
	rows := ds.byApp["srv-1"]
	for i := range rows {
		if rows[i].ID == d1.ID {
			rows[i].Status = store.DeployLive
		} else {
			rows[i].Status = store.DeployUpdateFailed
		}
	}
	ds.byApp["srv-1"] = rows
	live, _ := ds.GetDeploy(ctx, "srv-1", d1.ID)
	if !RollbackActionable(app, live) {
		t.Fatal("same-image configuration recovery was refused")
	}
	rolled, err := svc.Rollback(ctx, "web", d1.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ds.CloseDeploy(ctx, rolled.ID, store.DeployLive, "web:v1"); err != nil {
		t.Fatal(err)
	}
	app = getApp(t, cl, "web")
	app.Spec.Image = "web:v2"
	if err := cl.Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	current, _ := ds.GetDeploy(ctx, "srv-1", rolled.ID)
	if RollbackActionable(app, current) {
		t.Fatal("already-selected live rollback was offered")
	}
	if _, err := svc.Rollback(ctx, "web", rolled.ID); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("no-op rollback = %v, want conflict", err)
	}
}

// A Restart and a rollback carry their selected release's recorded port,
// shutdown delay and pre-deploy command to the operator; a record written
// before them carries none, and the release runs the saved values (w4/m433).
func TestReleaseSelectionCarriesTheRecordedRuntimeSettings(t *testing.T) {
	ctx := context.Background()
	recorded := &appv1alpha1.ReleaseRuntimeSettings{Port: 3000, MaxShutdownDelaySeconds: new(int32(45)), PreDeployCommand: "./migrate --v1"}
	for _, tc := range []struct {
		name    string
		runtime *appv1alpha1.ReleaseRuntimeSettings
	}{{"recorded", recorded}, {"legacy record", nil}} {
		t.Run(tc.name, func(t *testing.T) {
			svc, cl, d1 := rollbackFixture(t, false)
			spec, _ := json.Marshal(appv1alpha1.ReleaseRecordSpec{StartCommand: "./server --v1", Runtime: tc.runtime})
			if err := cl.Create(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "default", Name: appv1alpha1.ReleaseRecordName("web", 1)},
				Data: map[string][]byte{appv1alpha1.ReleaseRecordSpecKey: spec}}); err != nil {
				t.Fatal(err)
			}
			if _, err := svc.Rollback(ctx, "web", d1.ID); err != nil {
				t.Fatal(err)
			}
			got := getApp(t, cl, "web")
			if selected := got.Spec.ReleaseConfig; selected == nil || selected.SourceGeneration != 1 || !equality.Semantic.DeepEqual(selected.Runtime, tc.runtime) {
				t.Fatalf("selection = %+v, want runtime %+v", selected, tc.runtime)
			}
			if got.Spec.Port == 3000 || got.Spec.PreDeployCommand != "" {
				t.Fatalf("the selection rewrote saved settings: port %d, pre-deploy %q", got.Spec.Port, got.Spec.PreDeployCommand)
			}
		})
	}
}

// w35/m1083: a rollback that turns auto-deploy off records reason "rollback";
// one on a service whose owner already turned auto-deploy off leaves the
// reason empty and emits no disable event.
func TestRollbackAutoDeployDisabledReason(t *testing.T) {
	ctx := context.Background()
	t.Run("turning auto-deploy off stamps rollback", func(t *testing.T) {
		svc, cl, d1 := rollbackFixture(t, true)
		sink := &deployHookAuditSink{}
		svc.Audit = sink
		if _, err := svc.Rollback(ctx, "web", d1.ID); err != nil {
			t.Fatal(err)
		}
		got := getApp(t, cl, "web")
		if got.Spec.AutoDeploy || core.AutoDeployDisabledReason(got) != core.AutoDeployReasonRollback {
			t.Fatalf("after rollback: autoDeploy=%v reason=%q, want false/rollback", got.Spec.AutoDeploy, core.AutoDeployDisabledReason(got))
		}
		evs := autoDeployEvents(sink)
		if len(evs) != 1 || evs[0].AutoDeployReason == nil || *evs[0].AutoDeployReason != core.AutoDeployReasonRollback {
			t.Fatalf("auto-deploy events = %+v, want one rollback disable", evs)
		}
	})

	t.Run("service already off keeps empty reason", func(t *testing.T) {
		svc, cl, d1 := rollbackFixture(t, true)
		app := getApp(t, cl, "web")
		app.Spec.AutoDeploy = false
		if err := cl.Update(ctx, app); err != nil {
			t.Fatal(err)
		}
		sink := &deployHookAuditSink{}
		svc.Audit = sink
		if _, err := svc.Rollback(ctx, "web", d1.ID); err != nil {
			t.Fatal(err)
		}
		got := getApp(t, cl, "web")
		if got.Spec.AutoDeploy || core.AutoDeployDisabledReason(got) != "" {
			t.Fatalf("rollback on owner-off service: autoDeploy=%v reason=%q, want false/empty", got.Spec.AutoDeploy, core.AutoDeployDisabledReason(got))
		}
		if evs := autoDeployEvents(sink); len(evs) != 0 {
			t.Fatalf("auto-deploy events = %+v, want none when already off", evs)
		}
	})
}
