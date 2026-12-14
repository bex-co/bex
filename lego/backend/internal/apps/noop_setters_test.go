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
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"k8s.io/utils/ptr"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w34-routine/134: SetMaxShutdownDelay and its nine sibling CR-only setters in
// apps/service.go must skip CR patches, updatedAt bumps, rollouts, and audit
// rows when a validated input leaves the effective service configuration
// unchanged, while still persisting and auditing real changes across MCP,
// REST, and GraphQL.

type noopTestFixture struct {
	svc           *Service
	st            *recordingStore
	sink          *captureAuditSink
	fetch         func() *appv1alpha1.App
	mux           http.Handler
	schema        graphql.Schema
	now           time.Time
	initialAt     string
	beforeRV      string
	beforePending string
}

func newNoOpSetterFixture(t *testing.T, app *appv1alpha1.App) *noopTestFixture {
	t.Helper()
	initialUpdatedAt := time.Date(2026, 11, 27, 2, 21, 10, 0, time.UTC)
	if app.Labels == nil {
		app.Labels = map[string]string{}
	}
	if app.Labels[store.LabelManagedBy] == "" {
		app.Labels[store.LabelManagedBy] = store.ManagedByValue
	}
	if app.Labels[store.LabelAppID] == "" {
		app.Labels[store.LabelAppID] = "srv-" + app.Name
	}
	if app.Generation == 0 {
		app.Generation = 4
	}
	resourcemeta.Touch(app, initialUpdatedAt)

	st := &recordingStore{}
	sink := &captureAuditSink{}
	svc, cl := newService(st, app)
	svc.Audit = sink

	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	name := app.Name
	before := getApp(t, cl, name)
	f := &noopTestFixture{
		svc:           svc,
		st:            st,
		sink:          sink,
		fetch:         func() *appv1alpha1.App { return getApp(t, cl, name) },
		mux:           validated(t, mux),
		schema:        mustSchema(t, svc),
		now:           initialUpdatedAt.Add(5 * time.Minute),
		initialAt:     initialUpdatedAt.Format(time.RFC3339Nano),
		beforeRV:      before.ResourceVersion,
		beforePending: before.Annotations[appv1alpha1.AnnotationPendingSourceGeneration],
	}
	svc.Clock = func() time.Time { return f.now }
	return f
}

func (f *noopTestFixture) snapshot() {
	cur := f.fetch()
	f.beforeRV = cur.ResourceVersion
	f.initialAt = resourcemeta.UpdatedAt(cur)
	f.beforePending = cur.Annotations[appv1alpha1.AnnotationPendingSourceGeneration]
	f.now = f.now.Add(5 * time.Minute)
	f.sink.events = nil
	f.st.deployCalls = nil
}

func (f *noopTestFixture) restPatch(t *testing.T, path, body string) {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPatch, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	f.mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("REST PATCH %s %s => %d %s", path, body, rec.Code, rec.Body.String())
	}
}

func (f *noopTestFixture) gql(t *testing.T, query string) map[string]any {
	t.Helper()
	res := graphql.Do(graphql.Params{
		Schema:        f.schema,
		Context:       context.Background(),
		RequestString: query,
	})
	if len(res.Errors) > 0 {
		t.Fatalf("GraphQL %s errors: %v", query, res.Errors)
	}
	raw, _ := json.Marshal(res.Data)
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode GraphQL response: %v", err)
	}
	return out
}

func (f *noopTestFixture) mcpCall(t *testing.T, tool string, args map[string]any) map[string]any {
	t.Helper()
	call, cleanup := appsMCPClient(t, f.svc)
	defer cleanup()
	return call(tool, args)
}

func (f *noopTestFixture) assertNoOp(t *testing.T, label string) {
	t.Helper()
	after := f.fetch()
	if after.ResourceVersion != f.beforeRV {
		t.Errorf("%s patched CR: rv %q -> %q", label, f.beforeRV, after.ResourceVersion)
	}
	if got := resourcemeta.UpdatedAt(after); got != f.initialAt {
		t.Errorf("%s bumped updatedAt: %q -> %q", label, f.initialAt, got)
	}
	if after.Annotations[appv1alpha1.AnnotationPendingSourceGeneration] != f.beforePending {
		t.Errorf("%s changed pending source generation: %q -> %q", label, f.beforePending, after.Annotations[appv1alpha1.AnnotationPendingSourceGeneration])
	}
	if len(f.st.deployCalls) != 0 {
		t.Errorf("%s opened deploys %+v, want none", label, f.st.deployCalls)
	}
	if len(f.sink.events) != 0 {
		t.Errorf("%s recorded audit events %+v, want none", label, f.sink.events)
	}
}

func (f *noopTestFixture) assertChanged(t *testing.T, label, verb string) {
	t.Helper()
	after := f.fetch()
	if after.ResourceVersion == f.beforeRV {
		t.Errorf("%s did not patch CR (rv stayed %q)", label, f.beforeRV)
	}
	if got := resourcemeta.UpdatedAt(after); got == f.initialAt {
		t.Errorf("%s did not advance updatedAt (stayed %q)", label, f.initialAt)
	}
	if n := f.sink.countVerb(verb); n != 1 {
		t.Errorf("%s recorded %d %s audit events, want 1 (all: %+v)", label, n, verb, f.sink.events)
	}
}

func TestSetMaxShutdownDelayNoOpAcrossSurfaces(t *testing.T) {
	t.Run("diskless default nil echoing 30 stays nil, clean in generate_blueprint, no rollout or audit", func(t *testing.T) {
		f := newNoOpSetterFixture(t, sampleApp("web"))
		if f.fetch().Spec.MaxShutdownDelaySeconds != nil {
			t.Fatal("precondition: default diskless app must start with nil MaxShutdownDelaySeconds")
		}

		// MCP update_service + generate_blueprint
		mcpOut := f.mcpCall(t, "update_service", map[string]any{"serviceId": "web", "maxShutdownDelaySeconds": 30})
		if details, _ := mcpOut["serviceDetails"].(map[string]any); details["maxShutdownDelaySeconds"] != float64(30) {
			t.Fatalf("MCP update_service response = %+v, want maxShutdownDelaySeconds 30", mcpOut)
		}
		if _, hasUndeployed := mcpOut["undeployedChanges"]; hasUndeployed {
			t.Errorf("MCP update_service flipped undeployedChanges: %+v", mcpOut)
		}
		f.assertNoOp(t, "MCP maxShutdownDelaySeconds=30")
		if got := f.fetch().Spec.MaxShutdownDelaySeconds; got != nil {
			t.Fatalf("MCP no-op mutated Spec.MaxShutdownDelaySeconds to %d, want nil", *got)
		}
		bp := f.mcpCall(t, "generate_blueprint", map[string]any{"serviceIds": []string{"srv-web"}})
		if manifest, _ := bp["manifest"].(string); strings.Contains(manifest, "maxShutdownDelaySeconds") {
			t.Errorf("generate_blueprint polluted with default maxShutdownDelaySeconds:\n%s", manifest)
		}

		// REST PATCH /v1/services/{id}
		f.restPatch(t, "/v1/services/web", `{"serviceDetails":{"maxShutdownDelaySeconds":30}}`)
		f.assertNoOp(t, "REST maxShutdownDelaySeconds=30")
		if got := f.fetch().Spec.MaxShutdownDelaySeconds; got != nil {
			t.Fatalf("REST no-op mutated Spec.MaxShutdownDelaySeconds to %d, want nil", *got)
		}

		// GraphQL setMaxShutdownDelay
		gqlOut := f.gql(t, `mutation { setMaxShutdownDelay(id: "web", seconds: 30) { id updatedAt maxShutdownDelaySeconds } }`)
		setRes := gqlOut["setMaxShutdownDelay"].(map[string]any)
		if setRes["updatedAt"] != f.initialAt || setRes["maxShutdownDelaySeconds"] != float64(30) {
			t.Errorf("GraphQL setMaxShutdownDelay = %+v, want updatedAt=%q seconds=30", setRes, f.initialAt)
		}
		f.assertNoOp(t, "GraphQL setMaxShutdownDelay(30)")
		if got := f.fetch().Spec.MaxShutdownDelaySeconds; got != nil {
			t.Fatalf("GraphQL no-op mutated Spec.MaxShutdownDelaySeconds to %d, want nil", *got)
		}

		// A real change still persists, advances updatedAt, marks pending release (MCP) or deploys (GraphQL), and audits once.
		f.restPatch(t, "/v1/services/web", `{"serviceDetails":{"maxShutdownDelaySeconds":90}}`)
		f.assertChanged(t, "REST maxShutdownDelaySeconds=90", core.AuditVerbSetMaxShutdownDelay)
		after := f.fetch()
		if after.Spec.MaxShutdownDelaySeconds == nil || *after.Spec.MaxShutdownDelaySeconds != 90 {
			t.Fatalf("changed Spec.MaxShutdownDelaySeconds = %v, want 90", after.Spec.MaxShutdownDelaySeconds)
		}
		if after.Annotations[appv1alpha1.AnnotationPendingSourceGeneration] == "" {
			t.Errorf("changed save-only REST maxShutdownDelaySeconds=90 did not mark pending generation")
		}
		bpAfter := f.mcpCall(t, "generate_blueprint", map[string]any{"serviceIds": []string{"srv-web"}})
		if manifest, _ := bpAfter["manifest"].(string); !strings.Contains(manifest, "maxShutdownDelaySeconds: 90") {
			t.Errorf("generate_blueprint missing non-default maxShutdownDelaySeconds: 90:\n%s", manifest)
		}
	})

	t.Run("diskless explicit custom delay echoing same value is no-op across surfaces", func(t *testing.T) {
		app := sampleApp("web")
		app.Spec.MaxShutdownDelaySeconds = ptr.To(int32(60))
		f := newNoOpSetterFixture(t, app)

		f.mcpCall(t, "update_service", map[string]any{"serviceId": "web", "maxShutdownDelaySeconds": 60})
		f.assertNoOp(t, "MCP maxShutdownDelaySeconds=60")
		f.restPatch(t, "/v1/services/web", `{"serviceDetails":{"maxShutdownDelaySeconds":60}}`)
		f.assertNoOp(t, "REST maxShutdownDelaySeconds=60")
		f.gql(t, `mutation { setMaxShutdownDelay(id: "web", seconds: 60) { id } }`)
		f.assertNoOp(t, "GraphQL setMaxShutdownDelay(60)")

		// Changing 60 back to 30 is a real change and opens a settings_change deploy on GraphQL.
		f.gql(t, `mutation { setMaxShutdownDelay(id: "web", seconds: 30) { id maxShutdownDelaySeconds } }`)
		f.assertChanged(t, "GraphQL setMaxShutdownDelay(60->30)", core.AuditVerbSetMaxShutdownDelay)
		if len(f.st.deployCalls) != 1 || f.st.deployCalls[0].Trigger != store.TriggerSettingsChange {
			t.Errorf("GraphQL setMaxShutdownDelay(60->30) deploys = %+v, want 1 settings_change", f.st.deployCalls)
		}
	})
}

func TestSiblingCRSettersNoOpSkipPatchAndAuditAcrossSurfaces(t *testing.T) {
	t.Run("SetSubdomainPolicy unset/enabled and disabled no-op, plus real change", func(t *testing.T) {
		app := sampleApp("web")
		app.Spec.Host = "app.example.com" // allows toggling to disabled later
		f := newNoOpSetterFixture(t, app)

		f.mcpCall(t, "update_service", map[string]any{"serviceId": "web", "renderSubdomainPolicy": "enabled"})
		f.assertNoOp(t, "MCP renderSubdomainPolicy=enabled on unset")
		f.restPatch(t, "/v1/services/web", `{"renderSubdomainPolicy":"enabled"}`)
		f.assertNoOp(t, "REST renderSubdomainPolicy=enabled on unset")
		f.gql(t, `mutation { setSubdomainPolicy(id: "web", policy: "enabled") { id renderSubdomainPolicy } }`)
		f.assertNoOp(t, "GraphQL setSubdomainPolicy(enabled) on unset")
		if got := f.fetch().Spec.SubdomainPolicy; got != "" {
			t.Errorf("no-op rewrote Spec.SubdomainPolicy to %q, want empty", got)
		}

		// Real change to disabled persists and audits once.
		f.gql(t, `mutation { setSubdomainPolicy(id: "web", policy: "disabled") { id renderSubdomainPolicy } }`)
		f.assertChanged(t, "GraphQL setSubdomainPolicy(disabled)", core.AuditVerbSetSubdomainPolicy)
		if got := f.fetch().Spec.SubdomainPolicy; got != appv1alpha1.SubdomainPolicyDisabled {
			t.Fatalf("Spec.SubdomainPolicy = %q, want disabled", got)
		}

		// Echoing disabled is now a no-op across all surfaces.
		f.snapshot()
		f.mcpCall(t, "update_service", map[string]any{"serviceId": "web", "renderSubdomainPolicy": "disabled"})
		f.assertNoOp(t, "MCP renderSubdomainPolicy=disabled")
		f.restPatch(t, "/v1/services/web", `{"renderSubdomainPolicy":"disabled"}`)
		f.assertNoOp(t, "REST renderSubdomainPolicy=disabled")
		f.gql(t, `mutation { setSubdomainPolicy(id: "web", policy: "disabled") { id } }`)
		f.assertNoOp(t, "GraphQL setSubdomainPolicy(disabled)")
	})

	t.Run("SetCommands imageBuildCommandEcho and unchanged native commands are no-ops", func(t *testing.T) {
		// Prebuilt image with retained BuildCommand from prior Git switch.
		imgApp := sampleApp("web")
		imgApp.Spec.BuildCommand = "npm run build"
		imgApp.Spec.StartCommand = ""
		f := newNoOpSetterFixture(t, imgApp)

		f.mcpCall(t, "update_service", map[string]any{"serviceId": "web", "buildCommand": ""})
		f.assertNoOp(t, "MCP imageBuildCommandEcho buildCommand=''")
		f.restPatch(t, "/v1/services/web", `{"serviceDetails":{"envSpecificDetails":{"buildCommand":""}}}`)
		f.assertNoOp(t, "REST imageBuildCommandEcho buildCommand=''")
		f.gql(t, `mutation { setBuildCommand(id: "web", command: "") { id } }`)
		f.assertNoOp(t, "GraphQL imageBuildCommandEcho setBuildCommand('')")
		if got := f.fetch().Spec.BuildCommand; got != "npm run build" {
			t.Errorf("imageBuildCommandEcho cleared retained BuildCommand: got %q", got)
		}

		f.mcpCall(t, "update_service", map[string]any{"serviceId": "web", "startCommand": "   "})
		f.assertNoOp(t, "MCP unchanged empty startCommand")
		f.restPatch(t, "/v1/services/web", `{"serviceDetails":{"envSpecificDetails":{"dockerCommand":""}}}`)
		f.assertNoOp(t, "REST unchanged empty dockerCommand")
		f.gql(t, `mutation { setStartCommand(id: "web", command: "") { id } }`)
		f.assertNoOp(t, "GraphQL unchanged empty setStartCommand")

		// Real startCommand change still persists and audits once.
		f.mcpCall(t, "update_service", map[string]any{"serviceId": "web", "startCommand": "/bin/server"})
		f.assertChanged(t, "MCP changed startCommand", core.AuditVerbSetCommands)
		if got := f.fetch().Spec.StartCommand; got != "/bin/server" {
			t.Fatalf("Spec.StartCommand = %q, want /bin/server", got)
		}

		// Native repo-backed service echoing its own build and start commands.
		nativeApp := managedRepoApp("api")
		nativeApp.Spec.Runtime = "node"
		nativeApp.Spec.Builder = buildNative
		nativeApp.Spec.BuildCommand = "npm ci"
		nativeApp.Spec.StartCommand = "npm start"
		nf := newNoOpSetterFixture(t, nativeApp)

		nf.mcpCall(t, "update_service", map[string]any{"serviceId": "api", "buildCommand": "npm ci", "startCommand": "npm start"})
		nf.assertNoOp(t, "MCP unchanged native commands")
		nf.restPatch(t, "/v1/services/api", `{"serviceDetails":{"envSpecificDetails":{"buildCommand":"npm ci","startCommand":"npm start"}}}`)
		nf.assertNoOp(t, "REST unchanged native commands")
		nf.gql(t, `mutation { setBuildCommand(id: "api", command: "npm ci") { id } }`)
		nf.assertNoOp(t, "GraphQL unchanged setBuildCommand")
		nf.gql(t, `mutation { setStartCommand(id: "api", command: "npm start") { id } }`)
		nf.assertNoOp(t, "GraphQL unchanged setStartCommand")

		nf.gql(t, `mutation { setBuildCommand(id: "api", command: "npm run build") { id } }`)
		nf.assertChanged(t, "GraphQL changed setBuildCommand", core.AuditVerbSetCommands)
		if got := nf.fetch().Spec.BuildCommand; got != "npm run build" {
			t.Fatalf("Spec.BuildCommand = %q, want npm run build", got)
		}
	})

	t.Run("SetPreDeployCommand empty and matching non-empty are no-ops", func(t *testing.T) {
		app := sampleApp("web")
		app.Spec.Tier = "starter"
		f := newNoOpSetterFixture(t, app)

		f.mcpCall(t, "update_service", map[string]any{"serviceId": "web", "preDeployCommand": ""})
		f.assertNoOp(t, "MCP preDeployCommand='' on empty")
		f.restPatch(t, "/v1/services/web", `{"serviceDetails":{"preDeployCommand":"   "}}`)
		f.assertNoOp(t, "REST preDeployCommand='   ' on empty")
		f.gql(t, `mutation { setPreDeployCommand(id: "web", command: "") { id } }`)
		f.assertNoOp(t, "GraphQL setPreDeployCommand('') on empty")

		f.mcpCall(t, "update_service", map[string]any{"serviceId": "web", "preDeployCommand": "./migrate"})
		f.assertChanged(t, "MCP preDeployCommand='./migrate'", core.AuditVerbSetPreDeployCommand)
		if got := f.fetch().Spec.PreDeployCommand; got != "./migrate" {
			t.Fatalf("Spec.PreDeployCommand = %q, want ./migrate", got)
		}

		f.snapshot()
		f.mcpCall(t, "update_service", map[string]any{"serviceId": "web", "preDeployCommand": "./migrate"})
		f.assertNoOp(t, "MCP unchanged preDeployCommand='./migrate'")
	})

	t.Run("SetHealthCheckPath empty and trimmed matching path are no-ops", func(t *testing.T) {
		f := newNoOpSetterFixture(t, sampleApp("web"))

		f.mcpCall(t, "update_service", map[string]any{"serviceId": "web", "healthCheckPath": ""})
		f.assertNoOp(t, "MCP healthCheckPath='' on empty")
		f.restPatch(t, "/v1/services/web", `{"serviceDetails":{"healthCheckPath":"   "}}`)
		f.assertNoOp(t, "REST healthCheckPath='   ' on empty")
		f.gql(t, `mutation { setHealthCheckPath(id: "web", path: "") { id } }`)
		f.assertNoOp(t, "GraphQL setHealthCheckPath('') on empty")

		f.gql(t, `mutation { setHealthCheckPath(id: "web", path: "/healthz") { id healthCheckPath } }`)
		f.assertChanged(t, "GraphQL setHealthCheckPath('/healthz')", core.AuditVerbSetHealthCheckPath)
		if got := f.fetch().Spec.HealthCheckPath; got != "/healthz" {
			t.Fatalf("Spec.HealthCheckPath = %q, want /healthz", got)
		}

		f.snapshot()
		f.mcpCall(t, "update_service", map[string]any{"serviceId": "web", "healthCheckPath": " /healthz "})
		f.assertNoOp(t, "MCP unchanged healthCheckPath=' /healthz '")
		f.restPatch(t, "/v1/services/web", `{"serviceDetails":{"healthCheckPath":"/healthz"}}`)
		f.assertNoOp(t, "REST unchanged healthCheckPath='/healthz'")
		f.gql(t, `mutation { setHealthCheckPath(id: "web", path: "/healthz") { id } }`)
		f.assertNoOp(t, "GraphQL unchanged setHealthCheckPath('/healthz')")
	})

	t.Run("SetCronJob unchanged schedule/command and legacy StartCommand echo are no-ops", func(t *testing.T) {
		f := newNoOpSetterFixture(t, cronApp("nightly")) // schedule "*/5 * * * *", command "npm run report"

		f.mcpCall(t, "update_service", map[string]any{"serviceId": "nightly", "schedule": " */5 * * * * ", "command": "npm run report"})
		f.assertNoOp(t, "MCP unchanged cron schedule+command")
		f.restPatch(t, "/v1/services/nightly", `{"schedule":"*/5 * * * *","command":"npm run report"}`)
		f.assertNoOp(t, "REST unchanged cron schedule+command")
		f.gql(t, `mutation { updateCronJob(id: "nightly", schedule: " */5 * * * * ", command: "npm run report") { id } }`)
		f.assertNoOp(t, "GraphQL unchanged updateCronJob")

		// Real schedule change persists and emits apps.SetCronJob.
		f.gql(t, `mutation { updateCronJob(id: "nightly", schedule: "0 6 * * *") { id schedule } }`)
		f.assertChanged(t, "GraphQL changed updateCronJob schedule", core.AuditVerbSetCronJob)
		if got := f.fetch().Spec.Schedule; got != "0 6 * * *" {
			t.Fatalf("Spec.Schedule = %q, want 0 6 * * *", got)
		}

		// Legacy Docker/image cron with Command="" and StartCommand="./run":
		// echoing "./run" is a no-op; clearing "" clears StartCommand and audits once.
		legacy := cronApp("legacy")
		legacy.Spec.Image = "busybox:1.36"
		legacy.Spec.Repo = ""
		legacy.Spec.Command = ""
		legacy.Spec.StartCommand = "./run"
		lf := newNoOpSetterFixture(t, legacy)

		if _, err := lf.svc.SetCronJob(context.Background(), "legacy", sp("*/5 * * * *"), sp("./run")); err != nil {
			t.Fatalf("SetCronJob echo legacy StartCommand: %v", err)
		}
		lf.assertNoOp(t, "SetCronJob legacy StartCommand echo")
		if _, err := lf.svc.SetCommands(context.Background(), "legacy", nil, sp("./run")); err != nil {
			t.Fatalf("SetCommands echo legacy StartCommand: %v", err)
		}
		lf.assertNoOp(t, "SetCommands legacy StartCommand echo")

		if _, err := lf.svc.SetCronJob(context.Background(), "legacy", nil, sp("")); err != nil {
			t.Fatalf("SetCronJob clear legacy StartCommand: %v", err)
		}
		lf.assertChanged(t, "SetCronJob clear legacy StartCommand", core.AuditVerbSetCronJob)
		if got := lf.fetch().Spec; got.Command != "" || got.StartCommand != "" {
			t.Fatalf("cleared legacy cron spec = (%q, %q), want both empty", got.Command, got.StartCommand)
		}
	})

	t.Run("SetNotifyOnFail, SetNotificationsToSend, SetPreviewNotificationsEnabled no-ops and real changes", func(t *testing.T) {
		f := newNoOpSetterFixture(t, sampleApp("web"))

		// Unset service effectively defaults to notifyOnFail="default", notificationsToSend="default", previewNotificationsEnabled="default".
		f.mcpCall(t, "update_service", map[string]any{"serviceId": "web", "notifyOnFail": "default"})
		f.assertNoOp(t, "MCP notifyOnFail=default on unset")
		f.restPatch(t, "/v1/services/web", `{"notifyOnFail":"default"}`)
		f.assertNoOp(t, "REST notifyOnFail=default on unset")
		f.gql(t, `mutation { setNotifyOnFail(id: "web", value: "default") { id } }`)
		f.assertNoOp(t, "GraphQL setNotifyOnFail(default) on unset")

		f.mcpCall(t, "update_service", map[string]any{"serviceId": "web", "notificationsToSend": "default"})
		f.assertNoOp(t, "MCP notificationsToSend=default on unset")
		f.restPatch(t, "/v1/notification-settings/overrides/services/web", `{"notificationsToSend":"default"}`)
		f.assertNoOp(t, "REST override notificationsToSend=default on unset")
		f.gql(t, `mutation { setNotificationsToSend(id: "web", value: "default") { id } }`)
		f.assertNoOp(t, "GraphQL setNotificationsToSend(default) on unset")

		f.mcpCall(t, "update_service", map[string]any{"serviceId": "web", "previewNotificationsEnabled": "default"})
		f.assertNoOp(t, "MCP previewNotificationsEnabled=default on unset")
		f.restPatch(t, "/v1/notification-settings/overrides/services/web", `{"previewNotificationsEnabled":"default"}`)
		f.assertNoOp(t, "REST override previewNotificationsEnabled=default on unset")
		f.gql(t, `mutation { setPreviewNotificationsEnabled(id: "web", value: "default") { id } }`)
		f.assertNoOp(t, "GraphQL setPreviewNotificationsEnabled(default) on unset")

		// Real change via SetNotificationsToSend -> "all" persists and emits apps.SetNotificationsToSend.
		f.restPatch(t, "/v1/notification-settings/overrides/services/web", `{"notificationsToSend":"all"}`)
		f.assertChanged(t, "REST notificationsToSend=all", core.AuditVerbSetNotificationsToSend)
		if got := f.fetch().Spec; got.NotificationsToSend != "all" || got.NotifyOnFail != "notify" {
			t.Fatalf("after notificationsToSend=all, spec = (%q, %q)", got.NotificationsToSend, got.NotifyOnFail)
		}

		// Calling SetNotifyOnFail("notify") when NotificationsToSend is "all" downgrades effective policy "all" -> "failure",
		// so it MUST NOT be treated as a no-op.
		f.snapshot()
		f.gql(t, `mutation { setNotifyOnFail(id: "web", value: "notify") { id notificationsToSend notifyOnFail } }`)
		f.assertChanged(t, "GraphQL setNotifyOnFail(notify) downgrading all->failure", core.AuditVerbSetNotifyOnFail)
		if got := f.fetch().Spec; got.EffectiveNotificationsToSend() != "failure" || got.NotificationsToSend != "" {
			t.Fatalf("after setNotifyOnFail(notify), spec = (%q, %q)", got.NotificationsToSend, got.NotifyOnFail)
		}

		// Now echoing notificationsToSend="failure" or notifyOnFail="notify" is a no-op.
		f.snapshot()
		f.mcpCall(t, "update_service", map[string]any{"serviceId": "web", "notificationsToSend": "failure"})
		f.assertNoOp(t, "MCP notificationsToSend=failure matching legacy notifyOnFail=notify")
		f.mcpCall(t, "update_service", map[string]any{"serviceId": "web", "notifyOnFail": "notify"})
		f.assertNoOp(t, "MCP notifyOnFail=notify unchanged")

		// Real change via SetPreviewNotificationsEnabled -> "false" persists and emits apps.SetPreviewNotificationsEnabled.
		f.gql(t, `mutation { setPreviewNotificationsEnabled(id: "web", value: "false") { id previewNotificationsEnabled } }`)
		f.assertChanged(t, "GraphQL setPreviewNotificationsEnabled(false)", core.AuditVerbSetPreviewNotificationsEnabled)
		if got := f.fetch().Spec.PreviewNotificationsEnabled; got != "false" {
			t.Fatalf("Spec.PreviewNotificationsEnabled = %q, want false", got)
		}
		f.snapshot()
		f.mcpCall(t, "update_service", map[string]any{"serviceId": "web", "previewNotificationsEnabled": "false"})
		f.assertNoOp(t, "MCP previewNotificationsEnabled=false unchanged")
	})

	t.Run("SetIPAllowList unchanged open/restricted/blocked are no-ops and preserve proxied domains", func(t *testing.T) {
		// Open service echoing Render default rule, unrestricted rule, or flat ["0.0.0.0/0"].
		f := newNoOpSetterFixture(t, sampleApp("web"))
		f.mcpCall(t, "update_service", map[string]any{
			"serviceId":   "web",
			"ipAllowList": []map[string]any{{"cidrBlock": "0.0.0.0/0", "description": "everywhere"}},
		})
		f.assertNoOp(t, "MCP default allow-all")
		f.mcpCall(t, "update_service", map[string]any{
			"serviceId":        "web",
			"ipAllowListCidrs": []string{"0.0.0.0/0"},
		})
		f.assertNoOp(t, "MCP flat default allow-all")
		f.restPatch(t, "/v1/services/web", `{"serviceDetails":{"ipAllowList":[{"cidrBlock":"0.0.0.0/0","description":"everywhere"}]}}`)
		f.assertNoOp(t, "REST default allow-all")
		f.gql(t, `mutation { setServiceIpAllowList(id: "web", entries: [{cidrBlock: "0.0.0.0/0", description: "everywhere"}]) { id } }`)
		f.assertNoOp(t, "GraphQL default allow-all")
		if _, err := f.svc.SetIPAllowList(context.Background(), "web", core.UnrestrictedAllowList()); err != nil {
			t.Fatalf("SetIPAllowList(UnrestrictedAllowList): %v", err)
		}
		f.assertNoOp(t, "Service UnrestrictedAllowList on open app")

		// Restricted service with Cloudflare-proxied custom domain: no-op skips patch & audit
		// while still populating IPAllowListProxiedDomains.
		restricted := sampleApp("shop")
		restricted.Spec.Expose = true
		restricted.Spec.Hosts = []string{"shop.example.com", "grey.example.com"}
		restricted.Spec.SetIPAllowListEntries([]appv1alpha1.IPAllowEntry{
			{CIDR: "203.0.113.0/24", Description: "office"},
		})
		rf := newNoOpSetterFixture(t, restricted)
		rf.svc.ProxiedHosts = &core.ProxiedHostDetector{Resolver: mapResolver{
			"shop.example.com": {"104.21.32.1"},
			"grey.example.com": {"49.12.20.236"},
		}}
		sameEntries := []core.IPAllowListEntry{{CIDRBlock: "203.0.113.0/24", Description: "office"}}
		v, err := rf.svc.SetIPAllowList(context.Background(), "shop", sameEntries)
		if err != nil {
			t.Fatalf("SetIPAllowList unchanged restricted: %v", err)
		}
		if !slices.Equal(v.IPAllowListProxiedDomains, []string{"shop.example.com"}) {
			t.Errorf("no-op SetIPAllowList IPAllowListProxiedDomains = %v, want [shop.example.com]", v.IPAllowListProxiedDomains)
		}
		rf.assertNoOp(t, "Service unchanged restricted ipAllowList")

		rf.mcpCall(t, "update_service", map[string]any{
			"serviceId":   "shop",
			"ipAllowList": []map[string]any{{"cidrBlock": "203.0.113.0/24", "description": "office"}},
		})
		rf.assertNoOp(t, "MCP unchanged restricted ipAllowList")
		rf.restPatch(t, "/v1/services/shop", `{"serviceDetails":{"ipAllowList":[{"cidrBlock":"203.0.113.0/24","description":"office"}]}}`)
		rf.assertNoOp(t, "REST unchanged restricted ipAllowList")
		rf.gql(t, `mutation { setServiceIpAllowList(id: "shop", entries: [{cidrBlock: "203.0.113.0/24", description: "office"}]) { id ipAllowListProxiedDomains } }`)
		rf.assertNoOp(t, "GraphQL unchanged restricted ipAllowList")

		// Description-only edit IS a real change.
		rf.gql(t, `mutation { setServiceIpAllowList(id: "shop", entries: [{cidrBlock: "203.0.113.0/24", description: "hq"}]) { id } }`)
		rf.assertChanged(t, "GraphQL description-only ipAllowList edit", core.AuditVerbSetIPAllowList)

		// Blocked list [] echoed is a no-op.
		if _, err := rf.svc.SetIPAllowList(context.Background(), "shop", []core.IPAllowListEntry{}); err != nil {
			t.Fatalf("SetIPAllowList([]): %v", err)
		}
		rf.snapshot()
		if _, err := rf.svc.SetIPAllowList(context.Background(), "shop", []core.IPAllowListEntry{}); err != nil {
			t.Fatalf("SetIPAllowList([]) repeat: %v", err)
		}
		rf.assertNoOp(t, "Service repeated empty blocked ipAllowList")

		// Non-routable service clearing empty list is a no-op; clearing a legacy list patches and audits once.
		priv := sampleApp("priv")
		priv.Spec.Type = appv1alpha1.TypePrivateService
		pf := newNoOpSetterFixture(t, priv)
		if _, err := pf.svc.SetIPAllowList(context.Background(), "priv", nil); err != nil {
			t.Fatalf("SetIPAllowList(nil) on private_service: %v", err)
		}
		pf.assertNoOp(t, "private_service empty clear on unset")

		privLegacy := sampleApp("priv-legacy")
		privLegacy.Spec.Type = appv1alpha1.TypePrivateService
		privLegacy.Spec.IPAllowList = []string{"10.0.0.0/8"}
		plf := newNoOpSetterFixture(t, privLegacy)
		if _, err := plf.svc.SetIPAllowList(context.Background(), "priv-legacy", nil); err != nil {
			t.Fatalf("SetIPAllowList(nil) clearing legacy private_service list: %v", err)
		}
		plf.assertChanged(t, "private_service clearing legacy allowlist", core.AuditVerbSetIPAllowList)
	})
}

func TestDeferredAuditSettersRefusedAndDeniedEmitNoAllowedRow(t *testing.T) {
	ctx := ctxAs("user-x")
	cases := []struct {
		name  string
		verb  string
		setup func() *appv1alpha1.App
		call  func(*Service, context.Context) error
	}{
		{
			name:  "SetCronJob invalid schedule",
			verb:  core.AuditVerbSetCronJob,
			setup: func() *appv1alpha1.App { return cronApp("nightly") },
			call: func(s *Service, ctx context.Context) error {
				_, err := s.SetCronJob(ctx, "nightly", sp("not a cron"), nil)
				return err
			},
		},
		{
			name:  "SetHealthCheckPath bad path",
			verb:  core.AuditVerbSetHealthCheckPath,
			setup: func() *appv1alpha1.App { return sampleApp("web") },
			call: func(s *Service, ctx context.Context) error {
				_, err := s.SetHealthCheckPath(ctx, "web", "no-leading-slash")
				return err
			},
		},
		{
			name:  "SetNotifyOnFail unknown enum",
			verb:  core.AuditVerbSetNotifyOnFail,
			setup: func() *appv1alpha1.App { return sampleApp("web") },
			call: func(s *Service, ctx context.Context) error {
				_, err := s.SetNotifyOnFail(ctx, "web", "sometimes")
				return err
			},
		},
		{
			name:  "SetNotificationsToSend unknown enum",
			verb:  core.AuditVerbSetNotificationsToSend,
			setup: func() *appv1alpha1.App { return sampleApp("web") },
			call: func(s *Service, ctx context.Context) error {
				_, err := s.SetNotificationsToSend(ctx, "web", "sometimes")
				return err
			},
		},
		{
			name:  "SetPreviewNotificationsEnabled true refused",
			verb:  core.AuditVerbSetPreviewNotificationsEnabled,
			setup: func() *appv1alpha1.App { return sampleApp("web") },
			call: func(s *Service, ctx context.Context) error {
				_, err := s.SetPreviewNotificationsEnabled(ctx, "web", "true")
				return err
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name+"/refused", func(t *testing.T) {
			sink := &captureAuditSink{}
			svc, _ := newService(nil, tc.setup())
			svc.Audit = sink
			if err := tc.call(svc, ctx); !errors.Is(err, core.ErrBadRequest) {
				t.Fatalf("call => %v, want ErrBadRequest", err)
			}
			if len(sink.events) != 0 {
				t.Errorf("refused %s recorded audit events %+v, want 0", tc.verb, sink.events)
			}
		})
		t.Run(tc.name+"/denied", func(t *testing.T) {
			sink := &captureAuditSink{}
			svc, _ := newService(nil, tc.setup())
			svc.Authz = &fakeChecker{allow: false}
			svc.Audit = sink
			if err := tc.call(svc, ctx); !errors.Is(err, core.ErrForbidden) {
				t.Fatalf("denied call => %v, want ErrForbidden", err)
			}
			if len(sink.events) != 1 || sink.events[0].Verb != tc.verb || sink.events[0].Outcome != core.AuditDenied {
				t.Errorf("denied %s audit = %+v, want one denied %s event", tc.verb, sink.events, tc.verb)
			}
		})
	}
}
