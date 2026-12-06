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
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// suspensionCall calls an MCP suspension tool and decodes Render's result.
func suspensionCall(t *testing.T, svc *Service, tool, serviceID string) suspensionResult {
	t.Helper()
	res := callMCPTool(t, svc, tool, map[string]any{"serviceId": serviceID})
	if res.IsError {
		t.Fatalf("%s(%q): %s", tool, serviceID, mcpResultText(res))
	}
	var out suspensionResult
	if err := json.Unmarshal([]byte(mcpResultText(res)), &out); err != nil {
		t.Fatalf("%s(%q) = %s: %v", tool, serviceID, mcpResultText(res), err)
	}
	return out
}

// suspensionRefusal calls an MCP suspension tool that must refuse, and returns
// the refusal's text.
func suspensionRefusal(t *testing.T, svc *Service, tool, serviceID string) string {
	t.Helper()
	res := callMCPTool(t, svc, tool, map[string]any{"serviceId": serviceID})
	if !res.IsError {
		t.Fatalf("%s(%q) = %s, want a refusal", tool, serviceID, mcpResultText(res))
	}
	return mcpResultText(res)
}

// TestMCPSuspensionAnswersRendersFourStatuses (w5/m774): suspend_service and
// resume_service return Render's {serviceId, name, type, status,
// suspenders?, message} (render-mcp-server #291), with suspenders only on
// already_suspended, and the two no-op answers write nothing, log no
// suspension event and kick nothing.
func TestMCPSuspensionAnswersRendersFourStatuses(t *testing.T) {
	st := &loggingStore{recordingStore: &recordingStore{}}
	svc, cl := newService(st, managedApp("web", "srv-1"))
	kicks := 0
	svc.Kick = func() { kicks++ }
	writes := func() int { return len(st.calls) + len(st.changes) + kicks }

	got := suspensionCall(t, svc, "suspend_service", " srv-1 ") // trimmed, as Render's tool does
	if want := (suspensionResult{ServiceID: "srv-1", Name: "web", Type: "web_service", Status: "suspended"}); got.ServiceID != want.ServiceID ||
		got.Name != want.Name || got.Type != want.Type || got.Status != want.Status || got.Suspenders != nil ||
		!strings.Contains(got.Message, "Call resume_service to bring it back") {
		t.Fatalf("suspend_service = %+v, want %+v with Render's message", got, want)
	}
	if !getApp(t, cl, "web").Spec.Suspended {
		t.Fatal("suspend_service left the service running")
	}

	before := writes()
	got = suspensionCall(t, svc, "suspend_service", "srv-1")
	if got.Status != "already_suspended" || !slices.Equal(got.Suspenders, []string{"user"}) ||
		!strings.Contains(got.Message, "already suspended, so nothing was changed") ||
		!strings.Contains(got.Message, "user: a user suspended it.") ||
		!strings.HasSuffix(got.Message, "Call resume_service to bring it back.") {
		t.Fatalf("suspend_service again = %+v, want already_suspended with suspenders [user]", got)
	}
	if writes() != before {
		t.Fatalf("already_suspended wrote: store %v, log %v, kicks %d", st.calls, st.changes, kicks)
	}

	got = suspensionCall(t, svc, "resume_service", "srv-1")
	if got.Status != "resume_started" || got.Suspenders != nil || !strings.Contains(got.Message, "list_deploys") {
		t.Fatalf("resume_service = %+v, want resume_started naming list_deploys", got)
	}
	if getApp(t, cl, "web").Spec.Suspended {
		t.Fatal("resume_service left the service suspended")
	}

	before = writes()
	got = suspensionCall(t, svc, "resume_service", "srv-1")
	if got.Status != "not_suspended" || got.Suspenders != nil || !strings.Contains(got.Message, "nothing was changed") {
		t.Fatalf("resume_service again = %+v, want not_suspended", got)
	}
	if writes() != before {
		t.Fatalf("not_suspended wrote: store %v, log %v, kicks %d", st.calls, st.changes, kicks)
	}
}

// TestMCPSuspensionRefusesWhatRendersRefuses (w5/m774): a blank serviceId and
// a Postgres or Key Value id are refused before the lookup, and a resume no
// user suspended is refused with what lifts each hold, all without a write.
// Each refusal is the sentence alone, as Render's tool error is, with no
// "bad request: " or "conflict: " in front (w5/204).
func TestMCPSuspensionRefusesWhatRendersRefuses(t *testing.T) {
	notAService := func(id, kind string) string {
		return id + " is " + kind + ", not a service. suspend_service and resume_service work on web services, " +
			"private services, background workers, static sites, and cron jobs. Suspend or resume a datastore " +
			"with suspend_postgres, resume_postgres, suspend_keyvalue or resume_keyvalue"
	}
	postgres, keyValue := ids.New(ids.Postgres), ids.New(ids.KeyValue)
	for _, tc := range []struct{ name, id, want string }{
		{"blank", "  ", "serviceId is empty. Pass the ID of the service; list_services returns it"},
		{"postgres", postgres, notAService(postgres, "a Postgres database")},
		{"key value", keyValue, notAService(keyValue, "a Key Value instance")},
		// Render-format datastore IDs with w-z characters or short suffixes (w9/m801, w31/510).
		{"render postgres", "dpg-c185th5c2rvvnhbfilwz", notAService("dpg-c185th5c2rvvnhbfilwz", "a Postgres database")},
		{"render key value", "red-c185th5c2rvvnhbfilwz", notAService("red-c185th5c2rvvnhbfilwz", "a Key Value instance")},
		{"short postgres", "dpg-short", notAService("dpg-short", "a Postgres database")},
		{"short key value", "red-short", notAService("red-short", "a Key Value instance")},
	} {
		for _, tool := range []string{"suspend_service", "resume_service"} {
			t.Run(tc.name+"/"+tool, func(t *testing.T) {
				if got := suspensionRefusal(t, oneWebService(t), tool, tc.id); got != tc.want {
					t.Errorf("%s(%q) = %q, want %q", tool, tc.id, got, tc.want)
				}
			})
		}
		// Still a 400 to the status mapping and IsPublicError.
		if _, err := suspensionServiceID(tc.id); !errors.Is(err, core.ErrBadRequest) || !core.IsPublicError(err) {
			t.Errorf("suspensionServiceID(%q) = %v, want a public ErrBadRequest", tc.id, err)
		}
	}

	held := func(annotation, value string) *appv1alpha1.App {
		a := managedApp("web", "srv-1")
		a.Spec.Suspended = true
		a.Annotations = map[string]string{annotation: value}
		return a
	}
	for _, tc := range []struct {
		name       string
		app        *appv1alpha1.App
		suspender  string
		explaining string
	}{
		{"free hours", held(core.AnnotFreeHoursSuspended, "2026-12"), "billing", "bex suspended it because the " +
			"workspace has used its monthly Free instance hours. Free web services resume at the start of next " +
			"month, or the user can move it to a paid plan in the bex Dashboard to run it now."},
		{"bandwidth", held(core.AnnotBandwidthSuspended, "2026-12"), "billing", "bex suspended it because the " +
			"workspace has used the outbound bandwidth its plan includes this month. Its services resume at the " +
			"start of next month, or the user can add a payment method in the bex Dashboard to run them now."},
		{"unpaid invoice", held(core.AnnotBillingEnforcement, "enf-1"), "billing", "bex suspended it for a " +
			"billing reason, such as an unpaid invoice. The user has to fix the workspace's billing in the bex Dashboard."},
		{"crash loop", held(core.AnnotCrashLoopSuspended, "2026-12-01T00:00:00Z"), "stuck_crashlooping", "bex " +
			"suspended it because it kept crashing. Find the crash with list_logs, then the user can resume it " +
			"from the bex Dashboard."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := &loggingStore{recordingStore: &recordingStore{}}
			svc, cl := newService(st, tc.app)

			refusal := suspensionRefusal(t, svc, "resume_service", "srv-1")
			if want := "service srv-1 is suspended, but not by a user. resume_service only resumes a service " +
				"that a user suspended, so nothing was changed. Suspended by " + tc.suspender + ": " + tc.explaining; refusal != want {
				t.Errorf("resume_service = %q, want %q", refusal, want)
			}
			// suspend_service reports who holds it, and does not offer resume_service.
			got := suspensionCall(t, svc, "suspend_service", "srv-1")
			if got.Status != "already_suspended" || !slices.Equal(got.Suspenders, []string{tc.suspender}) ||
				!strings.HasSuffix(got.Message, "resume_service cannot bring it back as things stand.") {
				t.Errorf("suspend_service = %+v, want already_suspended by %s without offering resume_service", got, tc.suspender)
			}
			if len(st.calls)+len(st.changes) != 0 || !getApp(t, cl, "web").Spec.Suspended {
				t.Errorf("a refused resume wrote: store %v, log %v", st.calls, st.changes)
			}
		})
	}
}

// oneWebService is a store-less Service holding one running web service.
func oneWebService(t *testing.T) *Service {
	t.Helper()
	svc, _ := newService(nil, managedApp("web", "srv-1"))
	return svc
}

// TestResumeBlockedNamesTheHoldBesideTheUser (w5/m774): a user's suspension
// beside a hold a resume does not lift (billing, or a suspender bex does not
// know) is refused with that hold's explanation, as Render's resumeBlocked
// refuses one; a crash loop beside the user's is lifted with it.
// The refusal is the sentence alone, with no "conflict: " in front, and still a
// 409 (w5/204).
func TestResumeBlockedNamesTheHoldBesideTheUser(t *testing.T) {
	v := AppView{ID: "srv-1", Name: "web", Suspended: true}
	const (
		notByAUser = "service srv-1 is suspended, but not by a user. resume_service only resumes a service that " +
			"a user suspended, so nothing was changed. "
		besideBex = "service srv-1 was suspended by a user and also by bex. resume_service would not bring it " +
			"back while bex's suspension is in place, so nothing was changed. "
		again = " Once that is resolved, call resume_service again."
	)
	for _, tc := range []struct {
		suspenders []string
		want       string
	}{
		{[]string{"user"}, ""},
		{[]string{"user", "stuck_crashlooping"}, ""},
		{[]string{"user", "billing"}, besideBex + "Suspended by billing: bex suspended it for a billing reason, such " +
			"as an unpaid invoice. The user has to fix the workspace's billing in the bex Dashboard." + again},
		{[]string{"user", "admin"}, besideBex + "Suspended by admin: this server does not know this kind of " +
			"suspension. Check the service in the bex Dashboard." + again},
		{[]string{"admin"}, notByAUser + "Suspended by admin: this server does not know this kind of suspension. " +
			"Check the service in the bex Dashboard."},
		{nil, notByAUser + "bex does not report who suspended it. Check the service in the bex Dashboard."},
	} {
		err := resumeBlocked(v, tc.suspenders)
		switch {
		case tc.want == "" && err != nil:
			t.Errorf("resumeBlocked(%v) = %v, want nil", tc.suspenders, err)
		case tc.want != "" && (err == nil || err.Error() != tc.want):
			t.Errorf("resumeBlocked(%v) = %v, want %q", tc.suspenders, err, tc.want)
		case tc.want != "" && (!errors.Is(err, core.ErrConflict) || !core.IsPublicError(err)):
			t.Errorf("resumeBlocked(%v) = %v, want a public ErrConflict", tc.suspenders, err)
		}
	}
}

// TestMCPSuspendEndsAResumeInFlight (w5/m774): a service whose Resume deploy
// is rolling reads suspended, but it is coming back, so suspend_service
// suspends it (ending that resume, as Suspend does on every surface) rather
// than answer already_suspended.
func TestMCPSuspendEndsAResumeInFlight(t *testing.T) {
	a := managedApp("web", "srv-1")
	a.Spec.Suspended = true
	a.Annotations = map[string]string{
		appv1alpha1.AnnotationReleaseGeneration:       "3",
		appv1alpha1.AnnotationResumeReleaseGeneration: "3",
	}
	if !a.ResumeRolling() {
		t.Fatal("fixture is not ResumeRolling")
	}
	svc, cl := newService(&recordingStore{}, a)

	if got := suspensionCall(t, svc, "suspend_service", "srv-1"); got.Status != "suspended" {
		t.Fatalf("suspend_service during a resume = %+v, want suspended", got)
	}
	if after := getApp(t, cl, "web"); after.ResumeRolling() || !after.Spec.Suspended {
		t.Errorf("suspend_service left the resume rolling: %v", after.Annotations)
	}
}

// TestMCPRunCronJobOnASuspendedCronJobNamesResumeService (w5/m774): Render's
// run_cron_job refusal of a suspended cron job names resume_service since #291;
// REST keeps the shared code and text, which name no MCP tool.
func TestMCPRunCronJobOnASuspendedCronJobNamesResumeService(t *testing.T) {
	app := cronWithRuns("nightly")
	app.Spec.Suspended = true
	svc, _ := newService(nil, app)

	got := callAppsMCPError(t, svc, "run_cron_job", map[string]any{"serviceId": "nightly"})
	want := "cron job nightly is suspended and cannot run. Resume it first: with resume_service if " +
		"this server offers that tool, otherwise in the bex Dashboard"
	if got != want {
		t.Errorf("run_cron_job = %q, want %q", got, want)
	}
	if _, _, err := svc.TriggerCronRun(t.Context(), "nightly", false); err == nil || strings.Contains(err.Error(), "resume_service") {
		t.Errorf("TriggerCronRun = %v, want the shared refusal without resume_service", err)
	}
}

// TestMCPSuspensionAuthorizesOperateFirstAndSkipsGitHub pins w9/m801 (w31/485):
// suspend_service and resume_service enforce RelCanOperate before inspecting
// suspension state or returning bad-ID refusals, record a denied audit row for
// Viewers in every state, and never trigger GitHub pushDeliveryMethod lookups.
func TestMCPSuspensionAuthorizesOperateFirstAndSkipsGitHub(t *testing.T) {
	newRepoApp := func(name, id string, suspended bool, ann map[string]string) *appv1alpha1.App {
		a := managedApp(name, id)
		a.Spec.Repo = "https://github.com/acme/web"
		a.Spec.Suspended = suspended
		a.Annotations = ann
		return a
	}

	callAs := func(t *testing.T, svc *Service, ctx context.Context, tool, id string) *mcp.CallToolResult {
		t.Helper()
		server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
		svc.RegisterMCP(server)
		a, b := mcp.NewInMemoryTransports()
		if _, err := server.Connect(ctx, a, nil); err != nil {
			t.Fatal(err)
		}
		session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, b, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = session.Close() })
		res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: map[string]any{"serviceId": id}})
		if err != nil {
			t.Fatalf("%s(%q): %v", tool, id, err)
		}
		return res
	}

	t.Run("viewer receives 403 with denied audit row in every state", func(t *testing.T) {
		gh := &fakeCloneTokens{ok: true}
		sink := &captureAuditSink{}
		running := newRepoApp("run", "srv-run", false, nil)
		userSusp := newRepoApp("user", "srv-user", true, map[string]string{core.AnnotUserSuspended: "2026-12-05T00:00:00Z"})
		billSusp := newRepoApp("bill", "srv-bill", true, map[string]string{core.AnnotFreeHoursSuspended: "2026-12"})
		svc, _ := newService(&recordingStore{}, running, userSusp, billSusp)
		svc.Authz = &relationChecker{allow: map[string]bool{core.RelCanView: true}}
		svc.Audit = sink
		svc.GitHub = gh
		ctx := core.WithWorkspace(core.WithIdentity(context.Background(), core.Identity{Subject: "viewer-1", Method: "session"}), "tea-a")

		for _, tc := range []struct {
			tool, id, wantVerb string
		}{
			{"suspend_service", "srv-run", core.AuditVerbSuspend},
			{"suspend_service", "srv-user", core.AuditVerbSuspend},
			{"suspend_service", "srv-bill", core.AuditVerbSuspend},
			{"suspend_service", "", core.AuditVerbSuspend},
			{"suspend_service", "dpg-c185th5c2rvvnhbfilwz", core.AuditVerbSuspend},
			{"resume_service", "srv-run", core.AuditVerbResume},
			{"resume_service", "srv-user", core.AuditVerbResume},
			{"resume_service", "srv-bill", core.AuditVerbResume},
			{"resume_service", "  ", core.AuditVerbResume},
			{"resume_service", "red-short", core.AuditVerbResume},
		} {
			before := len(sink.events)
			res := callAs(t, svc, ctx, tc.tool, tc.id)
			text := mcpResultText(res)
			if !res.IsError || !strings.Contains(text, "FORBIDDEN") {
				t.Errorf("%s(%q) = isError=%v %q, want FORBIDDEN", tc.tool, tc.id, res.IsError, text)
			}
			if len(sink.events) <= before {
				t.Errorf("%s(%q) emitted no denied audit row", tc.tool, tc.id)
				continue
			}
			last := sink.events[len(sink.events)-1]
			if last.Outcome != core.AuditDenied || last.Verb != tc.wantVerb {
				t.Errorf("%s(%q) audit = {outcome:%q verb:%q}, want denied %q", tc.tool, tc.id, last.Outcome, last.Verb, tc.wantVerb)
			}
		}
		if gh.calls+gh.grantCalls+gh.validateCalls != 0 {
			t.Errorf("GitHub calls = %d/%d/%d, want 0", gh.calls, gh.grantCalls, gh.validateCalls)
		}
	})

	t.Run("authorized suspend and resume skip GitHub pushDeliveryMethod", func(t *testing.T) {
		gh := &fakeCloneTokens{ok: true}
		svc, _ := newService(&recordingStore{}, newRepoApp("web", "srv-web", false, nil))
		svc.Authz = &relationChecker{allow: map[string]bool{core.RelCanOperate: true}}
		svc.GitHub = gh
		ctx := core.WithWorkspace(core.WithIdentity(context.Background(), core.Identity{Subject: "op-1", Method: "session"}), "tea-a")

		for _, call := range []struct{ tool, wantStatus string }{
			{"suspend_service", suspensionSuspended},
			{"suspend_service", suspensionAlreadySuspended},
			{"resume_service", suspensionResumeStarted},
			{"resume_service", suspensionNotSuspended},
		} {
			res := callAs(t, svc, ctx, call.tool, "srv-web")
			if res.IsError {
				t.Fatalf("%s: unexpected error %q", call.tool, mcpResultText(res))
			}
			var got suspensionResult
			if err := json.Unmarshal([]byte(mcpResultText(res)), &got); err != nil || got.Status != call.wantStatus {
				t.Fatalf("%s = %s (%v), want status %q", call.tool, mcpResultText(res), err, call.wantStatus)
			}
		}
		if gh.calls+gh.grantCalls+gh.validateCalls != 0 {
			t.Errorf("GitHub calls = %d/%d/%d, want 0", gh.calls, gh.grantCalls, gh.validateCalls)
		}
	})
}
