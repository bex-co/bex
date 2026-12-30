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

package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// shell_test.go pins w6/m1000 t002 and t004: POST /v1/services/{id}/ephemeral-shell
// starts a `shell` AppJob of the service's latest build, waits for it to run
// and answers its id; every refusal follows authorization and writes nothing;
// and the shell's record is billed for its SSH connection (the pod's lifetime
// when nobody connected).

const shellPath = "/v1/services/" + jobsServiceID + "/ephemeral-shell"

// runShells plays the operator: every shell AppJob that appears starts running
// on a pod of its own, as the cluster would.
func (h *jobsHarness) runShells(t *testing.T) {
	t.Helper()
	h.svc.shellPoll = 5 * time.Millisecond
	h.svc.ShellReadyTimeout = 5 * time.Second
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go func() {
		for ctx.Err() == nil {
			var list appv1alpha1.AppJobList
			if h.cl.List(ctx, &list) == nil {
				for i := range list.Items {
					job := &list.Items[i]
					if job.Spec.Kind == appv1alpha1.AppJobKindShell && job.Status.Phase != appv1alpha1.AppJobRunning {
						job.Status.Phase = appv1alpha1.AppJobRunning
						job.Status.PodName = job.Name + "-pod"
						job.Status.StartedAt = new(metav1.NewTime(time.Now()))
						_ = h.cl.Status().Update(ctx, job)
					}
				}
			}
			time.Sleep(2 * time.Millisecond)
		}
	}()
}

func TestEphemeralShellStartsAnInstanceAndAnswersItsId(t *testing.T) {
	h := newJobsHarness(t, allowAllChecker{}, nil)
	h.runShells(t)
	rec := h.do(t, http.MethodPost, shellPath, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (body: %s)", rec.Code, rec.Body.String())
	}
	var body struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || !strings.HasPrefix(body.ID, "shl-") {
		t.Fatalf("body = %s (%v), want {id: shl-…}", rec.Body.String(), err)
	}
	jobs := h.appJobs(t)
	if len(jobs) != 1 {
		t.Fatalf("AppJobs = %d, want 1", len(jobs))
	}
	want := appv1alpha1.AppJobSpec{
		AppName: "web", Kind: appv1alpha1.AppJobKindShell, Tier: "starter", PlanID: "plan-srv-006",
		Release: appv1alpha1.AppJobRelease{Generation: 3, Image: "registry.test/web@sha256:3"},
	}
	if jobs[0].Name != body.ID || jobs[0].Spec != want {
		t.Fatalf("AppJob = %s %+v, want %s %+v", jobs[0].Name, jobs[0].Spec, body.ID, want)
	}
	row := h.store.jobs[body.ID]
	if row.Kind != store.JobKindShell || row.Status != store.JobPending || row.StartedAt != nil || row.PlanID != "plan-srv-006" {
		t.Fatalf("record = %+v, want a pending shell on the service's plan, not yet billed", row)
	}
	if h.batchJobs != 0 {
		t.Fatalf("bex-api created %d Kubernetes Jobs; the operator creates them", h.batchJobs)
	}
	// It is not a one-off job: the jobs API never lists or reads it.
	if list := h.do(t, http.MethodGet, "/v1/services/"+jobsServiceID+"/jobs", ""); strings.Contains(list.Body.String(), body.ID) {
		t.Errorf("the jobs list shows the shell: %s", list.Body.String())
	}
	if get := h.do(t, http.MethodGet, "/v1/services/"+jobsServiceID+"/jobs/"+body.ID, ""); get.Code != http.StatusNotFound {
		t.Errorf("GET shell as a job = %d, want 404", get.Code)
	}
}

func TestEphemeralShellRunsOnTheGivenPlan(t *testing.T) {
	h := newJobsHarness(t, allowAllChecker{}, nil)
	h.runShells(t)
	rec := h.do(t, http.MethodPost, shellPath, `{"plan":"standard"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d (body: %s)", rec.Code, rec.Body.String())
	}
	job := h.appJobs(t)[0]
	if job.Spec.Tier != "standard" || job.Spec.PlanID != "plan-srv-008" {
		t.Fatalf("AppJob tier/plan = %q/%q, want standard/plan-srv-008", job.Spec.Tier, job.Spec.PlanID)
	}
}

func TestEphemeralShellRefusals(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(*appv1alpha1.App)
		body   string
		status int
		want   string
	}{
		"free":            {change: func(a *appv1alpha1.App) { a.Spec.Tier = "free" }, status: http.StatusBadRequest, want: CodeEphemeralShellsFreePlan},
		"free plan given": {body: `{"plan":"free"}`, status: http.StatusBadRequest, want: CodeEphemeralShellsFreePlan},
		"cron job":        {change: func(a *appv1alpha1.App) { a.Spec.Type = appv1alpha1.TypeCronJob }, status: http.StatusBadRequest, want: "web services, private services and background workers"},
		"static site":     {change: func(a *appv1alpha1.App) { a.Spec.Type = appv1alpha1.TypeStaticSite }, status: http.StatusBadRequest, want: "web services, private services and background workers"},
		"no deploy":       {change: func(a *appv1alpha1.App) { a.Status.ActiveRevision = "" }, status: http.StatusConflict, want: "no successful deploy"},
		"suspended":       {change: func(a *appv1alpha1.App) { a.Spec.Suspended = true }, status: http.StatusConflict, want: "suspended"},
		"unknown plan":    {body: `{"plan":"nonsense"}`, status: http.StatusBadRequest, want: "plan must be one of"},
	} {
		t.Run(name, func(t *testing.T) {
			h := newJobsHarness(t, allowAllChecker{}, tc.change)
			rec := h.do(t, http.MethodPost, shellPath, tc.body)
			if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.want) {
				t.Fatalf("status = %d body = %s, want %d naming %q", rec.Code, rec.Body.String(), tc.status, tc.want)
			}
			if len(h.store.jobs) != 0 || len(h.appJobs(t)) != 0 || h.batchJobs != 0 {
				t.Error("a refused ephemeral shell wrote something")
			}
		})
	}
}

// Authorization runs before any validation: a caller who may not create reads
// the authz refusal even for a Free service, and an unknown service is 404.
func TestEphemeralShellAuthorizationComesFirst(t *testing.T) {
	denied := newJobsHarness(t, denyAllChecker{}, func(a *appv1alpha1.App) { a.Spec.Tier = "free" })
	if rec := denied.do(t, http.MethodPost, shellPath, `{"plan":"nonsense"}`); rec.Code < 400 || rec.Code == http.StatusBadRequest || strings.Contains(rec.Body.String(), CodeEphemeralShellsFreePlan) {
		t.Errorf("unauthorized ephemeral shell = %d %s, want an authz refusal before any validation", rec.Code, rec.Body.String())
	}
	h := newJobsHarness(t, allowAllChecker{}, nil)
	if rec := h.do(t, http.MethodPost, "/v1/services/nope/ephemeral-shell", ""); rec.Code != http.StatusNotFound {
		t.Errorf("ephemeral shell on a missing service = %d, want 404 (body: %s)", rec.Code, rec.Body.String())
	}
}

type shellAuditRows struct{ events []core.AuditEvent }

func (r *shellAuditRows) Record(_ context.Context, ev core.AuditEvent) error {
	r.events = append(r.events, ev)
	return nil
}

func (r *shellAuditRows) allowed() []core.AuditEvent {
	var out []core.AuditEvent
	for _, ev := range r.events {
		if ev.Outcome == core.AuditAllowed {
			out = append(out, ev)
		}
	}
	return out
}

// An ephemeral shell records Render's CreateEphemeralShellEvent once its
// instance runs (w2/138): one allowed row in the service's workspace, naming
// the service and, as its instance, the `<shellId>.<serviceId>` the
// connection's StartShellEvent names. A refused create records none, and a
// refused caller's denial carries the same verb.
func TestEphemeralShellRecordsCreateEphemeralShellEvent(t *testing.T) {
	h := newJobsHarness(t, allowAllChecker{}, nil)
	rows := &shellAuditRows{}
	h.svc.Audit = rows
	h.runShells(t)
	rec := h.do(t, http.MethodPost, shellPath, "")
	var body struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); rec.Code != http.StatusCreated || err != nil {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
	got := rows.allowed()
	if len(got) != 1 {
		t.Fatalf("an ephemeral shell recorded %+v, want one allowed row", got)
	}
	ev := got[0]
	if ev.Verb != core.AuditVerbCreateEphemeralShell || ev.Resource != core.WorkspaceObject(jobsWorkspace) ||
		ev.Target != core.ServiceTarget(jobsServiceID) || ev.InstanceID != apps.EphemeralShellUsername(body.ID, jobsServiceID) || ev.Caller != "user-a" {
		t.Fatalf("the create's row = %+v, want %s in %s naming %s and instance %s.%s",
			ev, core.AuditVerbCreateEphemeralShell, jobsWorkspace, jobsServiceID, body.ID, jobsServiceID)
	}

	free := newJobsHarness(t, allowAllChecker{}, func(a *appv1alpha1.App) { a.Spec.Tier = "free" })
	freeRows := &shellAuditRows{}
	free.svc.Audit = freeRows
	if rec := free.do(t, http.MethodPost, shellPath, ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("a Free service's shell = %d %s, want 400", rec.Code, rec.Body.String())
	}
	if got := freeRows.allowed(); len(got) != 0 {
		t.Errorf("a refused ephemeral shell recorded %+v", got)
	}

	denied := newJobsHarness(t, denyAllChecker{}, nil)
	deniedRows := &shellAuditRows{}
	denied.svc.Audit = deniedRows
	denied.do(t, http.MethodPost, shellPath, "")
	if len(deniedRows.events) == 0 || deniedRows.events[0].Verb != core.AuditVerbCreateEphemeralShell || deniedRows.events[0].Outcome != core.AuditDenied {
		t.Errorf("a refused caller recorded %+v, want a denied %s", deniedRows.events, core.AuditVerbCreateEphemeralShell)
	}
}

// A scoped API key holds an ephemeral shell only when its grant covers the
// shell's whole action pair (w33/m974): native SSH admits a key's owner only
// under the same pair, so a key it would refuse must not leave a billed
// instance behind. The create refuses before anything is written.
func TestEphemeralShellCreateRefusesAKeyWithoutEnvView(t *testing.T) {
	key := core.WithIdentity(context.Background(), core.Identity{Subject: "key-1", ClientID: "key-1", Method: core.MethodOAuth2})
	grant := func(entries ...string) core.KeyGrantResolver {
		g := core.KeyGrantFromEntries(entries)
		return keyGrantsFunc(func(context.Context, string) (core.KeyGrant, error) { return g, nil })
	}

	h := newJobsHarness(t, allowAllChecker{}, nil)
	h.svc.KeyGrants = grant("services:read_write")
	if _, err := h.svc.CreateEphemeralShell(key, jobsServiceID, ""); !isKeyPermissionDenied(err) {
		t.Fatalf("CreateEphemeralShell = %v, want api_key_permission_denied", err)
	}
	if len(h.store.jobs) != 0 || len(h.appJobs(t)) != 0 || h.batchJobs != 0 {
		t.Error("a refused ephemeral shell wrote something")
	}

	full := newJobsHarness(t, allowAllChecker{}, nil)
	full.svc.KeyGrants = grant("services:read_write", "services_env:read")
	full.runShells(t)
	if _, err := full.svc.CreateEphemeralShell(key, jobsServiceID, ""); err != nil {
		t.Fatalf("a key covering the pair = %v, want an instance", err)
	}
	if len(full.appJobs(t)) != 1 {
		t.Fatalf("AppJobs = %d, want the key's instance", len(full.appJobs(t)))
	}
}

// An ephemeral shell takes the export class (ADR012 §7), over REST, the route
// `bex ssh --ephemeral` calls, and in the verb alike: an app a person connected
// over OAuth starts no instance, as on Render, whatever its scopes, and a
// refused create writes no job row and no AppJob. The person's session, their
// API key and the bex CLI start one as before.
func TestAnEphemeralShellTakesTheExportClass(t *testing.T) {
	token := func(client string, scopes ...string) core.Identity {
		return core.Identity{Subject: "user-a", ClientID: client, Method: core.MethodOAuth2, Human: true, CanonicalScopes: strings.Join(scopes, " ")}
	}
	key := func(id string) core.Identity {
		return core.Identity{Subject: id, ClientID: id, Method: core.MethodOAuth2}
	}
	for name, tc := range map[string]struct {
		id   core.Identity
		says string // "" starts the instance
	}{
		"a connected app with every scope":   {token("claude", core.ScopeRead, core.ScopeWrite, core.ScopeSensitive, core.ScopeCloudAgents), "apps connected with OAuth cannot do this"},
		"a connected app with bex.sensitive": {token("claude", core.ScopeSensitive), "apps connected with OAuth cannot do this"},
		"a key with no recorded creator":     {key("key-old"), "no recorded creator"},
		"the person's session":               {core.Identity{Subject: "user-a", Method: core.MethodSession}, ""},
		"the person's API key":               {key("key-1"), ""},
		"the bex CLI":                        {token("cli", core.ScopeRead, core.ScopeWrite, core.ScopeSensitive), ""},
	} {
		t.Run(name, func(t *testing.T) {
			h := newJobsHarness(t, allowAllChecker{}, nil)
			h.runShells(t)
			ctx := core.WithIdentity(context.Background(), tc.id)
			rec := httptest.NewRecorder()
			h.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, shellPath, nil).WithContext(ctx))
			_, err := h.svc.CreateEphemeralShell(ctx, jobsServiceID, "")
			if tc.says == "" {
				if rec.Code != http.StatusCreated || err != nil || len(h.store.jobs) != 2 || len(h.appJobs(t)) != 2 {
					t.Fatalf("REST = %d %s, verb = %v, %d jobs; want an instance from each", rec.Code, rec.Body, err, len(h.store.jobs))
				}
				return
			}
			if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), tc.says) || !errors.Is(err, core.ErrForbidden) || !strings.Contains(err.Error(), tc.says) {
				t.Errorf("REST = %d %s, verb = %v; want both refused saying %q", rec.Code, rec.Body, err, tc.says)
			}
			if len(h.store.jobs) != 0 || len(h.appJobs(t)) != 0 {
				t.Errorf("a refused shell left %d job rows and %d AppJobs", len(h.store.jobs), len(h.appJobs(t)))
			}
		})
	}
}

type keyGrantsFunc func(ctx context.Context, clientID string) (core.KeyGrant, error)

func (f keyGrantsFunc) APIKeyGrant(ctx context.Context, clientID string) (core.KeyGrant, error) {
	return f(ctx, clientID)
}

func isKeyPermissionDenied(err error) bool {
	var coded *core.CodedError
	return errors.As(err, &coded) && coded.Code == core.KeyPermissionDeniedCode
}

func TestEphemeralShellThatNeverRunsIsRemoved(t *testing.T) {
	h := newJobsHarness(t, allowAllChecker{}, nil)
	h.svc.shellPoll = 5 * time.Millisecond
	h.svc.ShellReadyTimeout = 60 * time.Millisecond
	rec := h.do(t, http.MethodPost, shellPath, "")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503 (body: %s)", rec.Code, rec.Body.String())
	}
	if len(h.appJobs(t)) != 0 {
		t.Error("the instance that never ran is still there")
	}
	for id, row := range h.store.jobs {
		if row.Status != store.JobCanceled || row.StartedAt != nil {
			t.Errorf("record %s = %+v, want canceled and never started, so never billed", id, row)
		}
	}
}

func TestEphemeralShellThatFailsToStartIsRefusedWithItsReason(t *testing.T) {
	h := newJobsHarness(t, allowAllChecker{}, nil)
	h.svc.shellPoll = 5 * time.Millisecond
	h.svc.ShellReadyTimeout = 5 * time.Second
	go func() {
		for i := 0; i < 1000; i++ {
			for _, job := range h.appJobsQuiet() {
				job.Status.Phase = appv1alpha1.AppJobFailed
				job.Status.Message = "The job's image could not be pulled"
				_ = h.cl.Status().Update(context.Background(), &job)
				return
			}
			time.Sleep(2 * time.Millisecond)
		}
	}()
	rec := h.do(t, http.MethodPost, shellPath, "")
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "image could not be pulled") {
		t.Fatalf("status = %d body = %s, want 409 with the instance's reason", rec.Code, rec.Body.String())
	}
}

func (h *jobsHarness) appJobsQuiet() []appv1alpha1.AppJob {
	var list appv1alpha1.AppJobList
	if err := h.cl.List(context.Background(), &list); err != nil {
		return nil
	}
	return list.Items
}

// shellRecord seeds a shell's record and its AppJob, as the create left them.
func (h *jobsHarness) shellRecord(t *testing.T, id string, created time.Time, phase appv1alpha1.AppJobPhase, started, finished *time.Time) store.Job {
	t.Helper()
	row := store.Job{ID: id, ServiceName: jobsServiceID, TenantID: jobsWorkspace, PlanID: "plan-srv-006", Status: store.JobPending, Kind: store.JobKindShell, CreatedAt: created}
	h.store.jobs[id] = row
	h.store.order = append(h.store.order, id)
	if phase == "" {
		return row
	}
	job := appShellFor(h.app(t), row, jobPlan{id: "plan-srv-006", tier: "starter"}, 3)
	if err := h.cl.Create(context.Background(), job); err != nil {
		t.Fatal(err)
	}
	h.setPhase(t, id, phase, started, finished)
	return row
}

func (h *jobsHarness) app(t *testing.T) *appv1alpha1.App {
	t.Helper()
	app := &appv1alpha1.App{}
	if err := h.cl.Get(context.Background(), client.ObjectKey{Namespace: jobsWorkspace, Name: "web"}, app); err != nil {
		t.Fatal(err)
	}
	return app
}

func TestShellIsBilledForItsConnection(t *testing.T) {
	at := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	h := newJobsHarness(t, allowAllChecker{}, nil)
	h.svc.Base.Clock = func() time.Time { return at.Add(time.Hour) }
	id := "shl-connected0000000001"
	h.shellRecord(t, id, at, appv1alpha1.AppJobRunning, new(at), nil)

	// Connected and still open: billed from the connection's start (not the
	// pod's), to the window's end while it runs.
	connect := at.Add(20 * time.Second)
	h.store.sessions = map[string]memSession{apps.EphemeralShellUsername(id, jobsServiceID): {started: connect}}
	if err := h.svc.syncOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if row := h.store.jobs[id]; row.Status != store.JobRunning || row.StartedAt == nil || !row.StartedAt.Equal(connect) || row.FinishedAt != nil {
		t.Fatalf("open connection = %+v, want running from the connection's start", row)
	}

	// The connection ends 10 minutes later: 600 seconds, whatever the pod's
	// own times say. The leftover instance goes.
	end := connect.Add(10 * time.Minute)
	h.store.sessions[apps.EphemeralShellUsername(id, jobsServiceID)] = memSession{started: connect, ended: &end}
	if err := h.svc.syncOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	row := h.store.jobs[id]
	if row.Status != store.JobSucceeded || !row.StartedAt.Equal(connect) || !row.FinishedAt.Equal(end) {
		t.Fatalf("closed connection = %+v, want %s to %s", row, connect, end)
	}
	if got := row.FinishedAt.Sub(*row.StartedAt); got != 600*time.Second {
		t.Fatalf("billed %s, want 600s", got)
	}
	if len(h.appJobs(t)) != 0 {
		t.Error("the instance outlived its connection")
	}
}

func TestShellNobodyConnectedToIsBilledForItsLifetime(t *testing.T) {
	at := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)

	// Past the connect grace: the instance is ended and deleted, and billed
	// from its pod's start to now.
	h := newJobsHarness(t, allowAllChecker{}, nil)
	now := at.Add(shellConnectGrace + time.Minute)
	h.svc.Base.Clock = func() time.Time { return now }
	id := "shl-idle00000000000001"
	h.shellRecord(t, id, at, appv1alpha1.AppJobRunning, new(at.Add(5*time.Second)), nil)
	if err := h.svc.syncOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	row := h.store.jobs[id]
	if row.Status != store.JobCanceled || row.StartedAt == nil || !row.StartedAt.Equal(at.Add(5*time.Second)) || !row.FinishedAt.Equal(now) {
		t.Fatalf("idle shell = %+v, want canceled, billed from its pod's start to now", row)
	}
	if len(h.appJobs(t)) != 0 {
		t.Error("an idle shell is left running")
	}

	// A shell inside the grace is left alone.
	h2 := newJobsHarness(t, allowAllChecker{}, nil)
	h2.svc.Base.Clock = func() time.Time { return at.Add(time.Minute) }
	h2.shellRecord(t, id, at, appv1alpha1.AppJobRunning, new(at), nil)
	if err := h2.svc.syncOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if row := h2.store.jobs[id]; row.Status != store.JobPending || len(h2.appJobs(t)) != 1 {
		t.Fatalf("a shell about to be connected = %+v", row)
	}

	// The 24-hour deadline ends an instance nobody connected to: its
	// lifetime is billed.
	h3 := newJobsHarness(t, allowAllChecker{}, nil)
	h3.svc.Base.Clock = func() time.Time { return at.Add(25 * time.Hour) }
	deadline := at.Add(24 * time.Hour)
	h3.shellRecord(t, id, at, appv1alpha1.AppJobFailed, new(at), &deadline)
	if err := h3.svc.syncOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	row = h3.store.jobs[id]
	if row.Status != store.JobFailed || !row.StartedAt.Equal(at) || !row.FinishedAt.Equal(deadline) {
		t.Fatalf("expired shell = %+v, want its 24 hours billed", row)
	}
}

func TestShellOpenPastItsDeadlineEndsWithItsInstance(t *testing.T) {
	at := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	h := newJobsHarness(t, allowAllChecker{}, nil)
	h.svc.Base.Clock = func() time.Time { return at.Add(25 * time.Hour) }
	id := "shl-expired0000000000001"
	deadline := at.Add(24 * time.Hour)
	h.shellRecord(t, id, at, appv1alpha1.AppJobFailed, new(at), &deadline)
	connect := at.Add(time.Minute)
	h.store.sessions = map[string]memSession{apps.EphemeralShellUsername(id, jobsServiceID): {started: connect}}
	if err := h.svc.syncOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if row := h.store.jobs[id]; row.Status != store.JobSucceeded || !row.StartedAt.Equal(connect) || !row.FinishedAt.Equal(deadline) {
		t.Fatalf("a connection the 24-hour deadline ended = %+v, want it billed to the deadline", row)
	}
}

// w6/m1001: a cron job's Shell page starts a temporary instance of the cron
// job. It answers at once (the gateway waits for the instance), runs the
// cron job's release at its cron plan, and is billed as any shell is.
func TestCronJobShellStartsATemporaryInstanceOfItsLatestBuild(t *testing.T) {
	h := newJobsHarness(t, allowAllChecker{}, func(a *appv1alpha1.App) { a.Spec.Type = appv1alpha1.TypeCronJob })
	a := &appv1alpha1.App{}
	if err := h.cl.Get(context.Background(), client.ObjectKey{Namespace: jobsWorkspace, Name: "web"}, a); err != nil {
		t.Fatal(err)
	}
	id, err := h.svc.startCronShell(context.Background(), a)
	if err != nil || !strings.HasPrefix(id, "shl-") {
		t.Fatalf("startCronShell = %q, %v", id, err)
	}
	jobs := h.appJobs(t)
	if len(jobs) != 1 || jobs[0].Name != id || jobs[0].Spec.Kind != appv1alpha1.AppJobKindShell || jobs[0].Spec.Command != "" ||
		jobs[0].Spec.Release.Generation != 3 || jobs[0].Spec.Release.Image != "registry.test/web@sha256:3" || jobs[0].Spec.Tier != "starter" {
		t.Fatalf("AppJobs = %+v, want one shell on the cron job's release, with no command", jobs)
	}
	if row := h.store.jobs[id]; row.Kind != store.JobKindShell || row.Status != store.JobPending || row.StartedAt != nil {
		t.Fatalf("record = %+v, want a pending shell, billed from its connection", row)
	}
}

func TestCronJobShellRefusalsStartNothing(t *testing.T) {
	for name, change := range map[string]func(*appv1alpha1.App){
		"free":      func(a *appv1alpha1.App) { a.Spec.Tier = "free" },
		"suspended": func(a *appv1alpha1.App) { a.Spec.Suspended = true },
		"no deploy": func(a *appv1alpha1.App) { a.Status.ActiveRevision = "" },
	} {
		t.Run(name, func(t *testing.T) {
			h := newJobsHarness(t, allowAllChecker{}, func(a *appv1alpha1.App) { a.Spec.Type = appv1alpha1.TypeCronJob; change(a) })
			a := &appv1alpha1.App{}
			if err := h.cl.Get(context.Background(), client.ObjectKey{Namespace: jobsWorkspace, Name: "web"}, a); err != nil {
				t.Fatal(err)
			}
			if _, err := h.svc.startCronShell(context.Background(), a); err == nil {
				t.Fatal("started")
			}
			if len(h.store.jobs) != 0 || len(h.appJobs(t)) != 0 {
				t.Error("a refused shell wrote something")
			}
		})
	}
}

type stubAppProtection struct {
	protected bool
	err       error
}

func (p stubAppProtection) AppProtected(context.Context, *appv1alpha1.App) (bool, error) {
	return p.protected, p.err
}

type relationFreshChecker struct {
	cached         map[string]bool
	fresh          map[string]bool
	freshRelations []string
}

func (c *relationFreshChecker) Check(_ context.Context, _, relation, _ string) (bool, error) {
	return c.cached[relation], nil
}

func (c *relationFreshChecker) CheckFresh(_ context.Context, _, relation, _ string) (bool, error) {
	c.freshRelations = append(c.freshRelations, relation)
	if c.fresh != nil {
		return c.fresh[relation], nil
	}
	return c.cached[relation], nil
}

type recordingBillingGate struct {
	err   error
	calls []string
}

func (g *recordingBillingGate) CheckBillingMutationAllowed(_ context.Context, workspaceID string) error {
	g.calls = append(g.calls, workspaceID)
	return g.err
}

type recordingPaymentGate struct {
	err   error
	calls []string
}

func (g *recordingPaymentGate) RequirePaymentMethod(_ context.Context, workspaceID string) error {
	g.calls = append(g.calls, workspaceID)
	return g.err
}

// TestEphemeralShellProtectedEnvironmentRequiresAdmin (w38/m1051): a Developer
// in a Protected Environment receives 403 PROTECTED_ENVIRONMENT_ADMIN_REQUIRED
// with zero jobs or AppJobs created; an Admin succeeds; a protection read
// failure fails closed.
func TestEphemeralShellProtectedEnvironmentRequiresAdmin(t *testing.T) {
	withProtectedEnv := func(a *appv1alpha1.App) {
		a.Labels[core.LabelEnvironment] = "env-prod00000000000000"
	}
	devChecker := &relationFreshChecker{
		cached: map[string]bool{core.RelCanViewSensitive: true},
		fresh:  map[string]bool{core.RelCanViewSensitive: true, core.RelCanManage: false},
	}
	adminChecker := &relationFreshChecker{
		cached: map[string]bool{core.RelCanViewSensitive: true, core.RelCanManage: true},
		fresh:  map[string]bool{core.RelCanViewSensitive: true, core.RelCanManage: true},
	}

	t.Run("developer refused with zero writes", func(t *testing.T) {
		h := newJobsHarness(t, devChecker, withProtectedEnv)
		h.svc.Protection = stubAppProtection{protected: true}
		h.runShells(t)
		rec := h.do(t, http.MethodPost, shellPath, "")
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d body = %s, want 403", rec.Code, rec.Body.String())
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if body["code"] != core.ProtectedPlacementCode {
			t.Fatalf("code = %v, want %s (body: %s)", body["code"], core.ProtectedPlacementCode, rec.Body.String())
		}
		if len(h.store.jobs) != 0 || len(h.appJobs(t)) != 0 || h.batchJobs != 0 {
			t.Fatalf("protected refusal wrote jobs=%d appJobs=%d batchJobs=%d", len(h.store.jobs), len(h.appJobs(t)), h.batchJobs)
		}
	})

	t.Run("admin succeeds in protected environment", func(t *testing.T) {
		h := newJobsHarness(t, adminChecker, withProtectedEnv)
		h.svc.Protection = stubAppProtection{protected: true}
		h.runShells(t)
		rec := h.do(t, http.MethodPost, shellPath, "")
		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d body = %s, want 201", rec.Code, rec.Body.String())
		}
		if len(h.store.jobs) != 1 || len(h.appJobs(t)) != 1 {
			t.Fatalf("admin create wrote jobs=%d appJobs=%d, want 1/1", len(h.store.jobs), len(h.appJobs(t)))
		}
	})

	t.Run("developer succeeds in unprotected environment", func(t *testing.T) {
		h := newJobsHarness(t, devChecker, withProtectedEnv)
		h.svc.Protection = stubAppProtection{protected: false}
		h.runShells(t)
		rec := h.do(t, http.MethodPost, shellPath, "")
		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d body = %s, want 201", rec.Code, rec.Body.String())
		}
	})

	t.Run("protection lookup failure fails closed", func(t *testing.T) {
		h := newJobsHarness(t, adminChecker, withProtectedEnv)
		h.svc.Protection = stubAppProtection{err: errors.New("db down")}
		h.runShells(t)
		rec := h.do(t, http.MethodPost, shellPath, "")
		if rec.Code < 500 {
			t.Fatalf("status = %d body = %s, want 5xx", rec.Code, rec.Body.String())
		}
		if len(h.store.jobs) != 0 || len(h.appJobs(t)) != 0 {
			t.Fatal("failed protection read wrote something")
		}
	})
}

// TestEphemeralShellRefusesDemotedCallerUncached (w38/m1051): a cached positive
// for can_view_sensitive must not allow opening an ephemeral shell once the
// uncached check denies.
func TestEphemeralShellRefusesDemotedCallerUncached(t *testing.T) {
	// Warm cache holds Developer relations (can_create + can_view_sensitive);
	// the uncached check reflects demotion and denies every relation.
	stale := &relationFreshChecker{
		cached: map[string]bool{core.RelCanCreate: true, core.RelCanViewSensitive: true},
		fresh:  map[string]bool{},
	}
	h := newJobsHarness(t, stale, nil)
	h.runShells(t)

	rec := h.do(t, http.MethodPost, shellPath, "")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("REST status = %d body = %s, want 403", rec.Code, rec.Body.String())
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "session"})
	if _, err := h.svc.CreateEphemeralShell(ctx, jobsServiceID, ""); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("CreateEphemeralShell = %v, want ErrForbidden", err)
	}
	if len(stale.freshRelations) != 2 || stale.freshRelations[0] != core.RelCanViewSensitive || stale.freshRelations[1] != core.RelCanViewSensitive {
		t.Fatalf("CheckFresh relations = %v, want [%s %s]", stale.freshRelations, core.RelCanViewSensitive, core.RelCanViewSensitive)
	}
	if len(h.store.jobs) != 0 || len(h.appJobs(t)) != 0 {
		t.Fatal("demoted caller created an ephemeral shell off cached positive")
	}
}

// TestEphemeralShellFramingAndAuthzBeforeDecode (w38/m1051): chunked/HTTP2
// empty bodies (ContentLength == -1) succeed with 201; malformed or unknown
// JSON fields return 400 for authorized callers; unauthorized, demoted, or
// missing-service requests with malformed JSON return 403/404 before decode.
func TestEphemeralShellFramingAndAuthzBeforeDecode(t *testing.T) {
	doChunked := func(t *testing.T, h *jobsHarness, path string, body io.ReadCloser) *httptest.ResponseRecorder {
		t.Helper()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, path, nil)
		req.Body = body
		req.ContentLength = -1
		ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "session"})
		h.mux.ServeHTTP(rec, req.WithContext(ctx))
		return rec
	}

	t.Run("chunked empty body ContentLength -1 returns 201", func(t *testing.T) {
		h := newJobsHarness(t, allowAllChecker{}, nil)
		h.runShells(t)
		rec := doChunked(t, h, shellPath, io.NopCloser(strings.NewReader("")))
		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d body = %s, want 201", rec.Code, rec.Body.String())
		}
		if len(h.appJobs(t)) != 1 || h.appJobs(t)[0].Spec.Tier != "starter" {
			t.Fatalf("AppJobs = %+v, want one starter shell", h.appJobs(t))
		}
	})

	t.Run("nil body with ContentLength -1 returns 201", func(t *testing.T) {
		h := newJobsHarness(t, allowAllChecker{}, nil)
		h.runShells(t)
		rec := doChunked(t, h, shellPath, nil)
		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d body = %s, want 201", rec.Code, rec.Body.String())
		}
	})

	t.Run("authorized malformed and unknown-field JSON return 400", func(t *testing.T) {
		for name, raw := range map[string]string{
			"malformed":     `{not json`,
			"unknown field": `{"plan":"standard","extra":"nope"}`,
			"trailing json": `{"plan":"standard"} {}`,
		} {
			t.Run(name, func(t *testing.T) {
				h := newJobsHarness(t, allowAllChecker{}, nil)
				h.runShells(t)
				rec := h.do(t, http.MethodPost, shellPath, raw)
				if rec.Code != http.StatusBadRequest {
					t.Fatalf("status = %d body = %s, want 400", rec.Code, rec.Body.String())
				}
				if len(h.store.jobs) != 0 || len(h.appJobs(t)) != 0 {
					t.Fatal("bad JSON wrote something")
				}
			})
		}
	})

	t.Run("unauthorized with malformed JSON returns 403 before decode", func(t *testing.T) {
		denied := newJobsHarness(t, denyAllChecker{}, nil)
		rec := denied.do(t, http.MethodPost, shellPath, `{not json`)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d body = %s, want 403", rec.Code, rec.Body.String())
		}
	})

	t.Run("demoted with malformed JSON returns 403 before decode", func(t *testing.T) {
		stale := &relationFreshChecker{
			cached: map[string]bool{core.RelCanCreate: true, core.RelCanViewSensitive: true},
			fresh:  map[string]bool{},
		}
		h := newJobsHarness(t, stale, nil)
		rec := h.do(t, http.MethodPost, shellPath, `{not json`)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d body = %s, want 403", rec.Code, rec.Body.String())
		}
	})

	t.Run("missing service with malformed JSON returns 404 before decode", func(t *testing.T) {
		h := newJobsHarness(t, allowAllChecker{}, nil)
		rec := h.do(t, http.MethodPost, "/v1/services/nope/ephemeral-shell", `{not json`)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d body = %s, want 404", rec.Code, rec.Body.String())
		}
	})
}

// TestEphemeralAndCronShellBillingGates (w38/m1051): billing enforcement (409
// BILLING_ENFORCED) and missing payment method (402 PAYMENT_REQUIRED) refuse
// before writing any store.Job or AppJob, while Free/suspended/bad-plan inputs
// still return their 400/409 refusals before billing checks run.
func TestEphemeralAndCronShellBillingGates(t *testing.T) {
	t.Run("ephemeral shell billing enforced", func(t *testing.T) {
		h := newJobsHarness(t, allowAllChecker{}, nil)
		bill := &recordingBillingGate{err: core.ErrBillingEnforced}
		h.svc.Billing = bill
		h.runShells(t)

		rec := h.do(t, http.MethodPost, shellPath, "")
		if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), core.BillingErrorEnforced) {
			t.Fatalf("status = %d body = %s, want 409 %s", rec.Code, rec.Body.String(), core.BillingErrorEnforced)
		}
		if len(bill.calls) != 1 || bill.calls[0] != jobsWorkspace {
			t.Fatalf("billing calls = %v, want [%s]", bill.calls, jobsWorkspace)
		}
		if len(h.store.jobs) != 0 || len(h.appJobs(t)) != 0 {
			t.Fatal("billing-enforced ephemeral shell wrote something")
		}
	})

	t.Run("ephemeral shell payment required", func(t *testing.T) {
		h := newJobsHarness(t, allowAllChecker{}, nil)
		pay := &recordingPaymentGate{err: core.NewPaymentRequiredError()}
		h.svc.Payment = pay
		h.runShells(t)

		rec := h.do(t, http.MethodPost, shellPath, `{"plan":"standard"}`)
		if rec.Code != http.StatusPaymentRequired || !strings.Contains(rec.Body.String(), core.PaymentRequiredCode) {
			t.Fatalf("status = %d body = %s, want 402 %s", rec.Code, rec.Body.String(), core.PaymentRequiredCode)
		}
		if len(pay.calls) != 1 || pay.calls[0] != jobsWorkspace {
			t.Fatalf("payment calls = %v, want [%s]", pay.calls, jobsWorkspace)
		}
		if len(h.store.jobs) != 0 || len(h.appJobs(t)) != 0 {
			t.Fatal("payment-refused ephemeral shell wrote something")
		}
	})

	t.Run("ephemeral shell validation precedes billing checks", func(t *testing.T) {
		for name, tc := range map[string]struct {
			change func(*appv1alpha1.App)
			body   string
			status int
		}{
			"free":         {change: func(a *appv1alpha1.App) { a.Spec.Tier = "free" }, status: http.StatusBadRequest},
			"suspended":    {change: func(a *appv1alpha1.App) { a.Spec.Suspended = true }, status: http.StatusConflict},
			"unknown plan": {body: `{"plan":"nonsense"}`, status: http.StatusBadRequest},
		} {
			t.Run(name, func(t *testing.T) {
				h := newJobsHarness(t, allowAllChecker{}, tc.change)
				bill := &recordingBillingGate{err: core.ErrBillingEnforced}
				pay := &recordingPaymentGate{err: core.NewPaymentRequiredError()}
				h.svc.Billing = bill
				h.svc.Payment = pay

				rec := h.do(t, http.MethodPost, shellPath, tc.body)
				if rec.Code != tc.status {
					t.Fatalf("status = %d body = %s, want %d", rec.Code, rec.Body.String(), tc.status)
				}
				if len(bill.calls) != 0 || len(pay.calls) != 0 {
					t.Fatalf("billing/payment ran before validation: bill=%v pay=%v", bill.calls, pay.calls)
				}
			})
		}
	})

	t.Run("cron shell billing enforced", func(t *testing.T) {
		h := newJobsHarness(t, allowAllChecker{}, func(a *appv1alpha1.App) { a.Spec.Type = appv1alpha1.TypeCronJob })
		bill := &recordingBillingGate{err: core.ErrBillingEnforced}
		h.svc.Billing = bill

		_, err := h.svc.startCronShell(context.Background(), h.app(t))
		var coded *core.CodedError
		if !errors.Is(err, core.ErrBillingEnforced) || !errors.As(err, &coded) || coded.Code != core.BillingErrorEnforced {
			t.Fatalf("startCronShell = %v, want %s", err, core.BillingErrorEnforced)
		}
		if len(bill.calls) != 1 || bill.calls[0] != jobsWorkspace {
			t.Fatalf("billing calls = %v, want [%s]", bill.calls, jobsWorkspace)
		}
		if len(h.store.jobs) != 0 || len(h.appJobs(t)) != 0 {
			t.Fatal("billing-enforced cron shell wrote something")
		}
	})

	t.Run("cron shell payment required", func(t *testing.T) {
		h := newJobsHarness(t, allowAllChecker{}, func(a *appv1alpha1.App) { a.Spec.Type = appv1alpha1.TypeCronJob })
		pay := &recordingPaymentGate{err: core.NewPaymentRequiredError()}
		h.svc.Payment = pay

		_, err := h.svc.startCronShell(context.Background(), h.app(t))
		var coded *core.CodedError
		if !errors.Is(err, core.ErrPaymentRequired) || !errors.As(err, &coded) || coded.Code != core.PaymentRequiredCode {
			t.Fatalf("startCronShell = %v, want %s", err, core.PaymentRequiredCode)
		}
		if len(pay.calls) != 1 || pay.calls[0] != jobsWorkspace {
			t.Fatalf("payment calls = %v, want [%s]", pay.calls, jobsWorkspace)
		}
		if len(h.store.jobs) != 0 || len(h.appJobs(t)) != 0 {
			t.Fatal("payment-refused cron shell wrote something")
		}
	})
}
