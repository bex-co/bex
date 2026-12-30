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
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	batchv1 "k8s.io/api/batch/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// create_test.go pins w6/m998 t003: POST /v1/services/{id}/jobs records the
// job and writes the AppJob the operator runs, on REST, GraphQL and MCP alike;
// every refusal comes after authorization and before anything is written;
// status, start and end are read back from the AppJob; and a cancel deletes
// it. bex-api never creates a Kubernetes Job.

const (
	jobsWorkspace = "tea-00000000000000000001"
	jobsServiceID = "srv-00000000000000000001"
	jobsPath      = "/v1/services/" + jobsServiceID + "/jobs"
)

// memJobStore is an in-memory JobStore with the real store's transitions.
type memJobStore struct {
	mu    sync.Mutex
	jobs  map[string]store.Job
	order []string
	// sessions are the SSH connections to ephemeral shells, by the username
	// that selected them.
	sessions map[string]memSession
}

type memSession struct {
	started time.Time
	ended   *time.Time
}

func (s *memJobStore) SSHSessionByInstance(_ context.Context, _, instanceID string) (time.Time, *time.Time, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.sessions[instanceID]
	return sess.started, sess.ended, ok, nil
}

func newMemJobStore(seed ...store.Job) *memJobStore {
	s := &memJobStore{jobs: map[string]store.Job{}}
	for _, j := range seed {
		s.jobs[j.ID] = j
		s.order = append(s.order, j.ID)
	}
	return s
}

func (s *memJobStore) ListJobs(_ context.Context, serviceName, tenantID string, filter store.JobListFilter) ([]store.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []store.Job
	for _, id := range slices.Backward(s.order) {
		if j := s.jobs[id]; j.ServiceName == serviceName && j.TenantID == tenantID && j.Kind != store.JobKindShell {
			out = append(out, j)
		}
	}
	return core.Page(out, filter.Cursor, filter.PageSize(), func(j store.Job) string { return j.ID }), nil
}

func (s *memJobStore) GetJob(_ context.Context, serviceName, tenantID, jobID string) (store.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobs[jobID]
	if !ok || j.ServiceName != serviceName || j.TenantID != tenantID || j.Kind == store.JobKindShell {
		return store.Job{}, store.ErrNotFound
	}
	return j, nil
}

func (s *memJobStore) RequestJobCancel(_ context.Context, jobID string, started *time.Time, at time.Time) (store.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobs[jobID]
	if !ok || !unfinished(j) {
		return store.Job{}, store.ErrNotFound
	}
	if j.CancelRequestedAt == nil {
		j.CancelRequestedAt = &at
	}
	if j.StartedAt == nil && started != nil {
		j.StartedAt = started
		j.Status = store.JobRunning
	}
	s.jobs[jobID] = j
	return j, nil
}

func (s *memJobStore) FinishMissingJob(ctx context.Context, jobID string) (store.Job, error) {
	j, err := s.JobByID(ctx, jobID)
	if err != nil {
		return store.Job{}, err
	}
	if j.CancelRequestedAt != nil {
		return s.ObserveJob(ctx, jobID, store.JobCanceled, nil, j.CancelRequestedAt, "")
	}
	return s.ObserveJob(ctx, jobID, store.JobFailed, nil, new(time.Now().UTC()), store.JobLostReason)
}

func (s *memJobStore) CreateJob(_ context.Context, j store.Job) (store.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j.CreatedAt = time.Now().UTC()
	s.jobs[j.ID] = j
	s.order = append(s.order, j.ID)
	return j, nil
}

func (s *memJobStore) ObserveJob(_ context.Context, jobID, status string, startedAt, finishedAt *time.Time, reason string) (store.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobs[jobID]
	if !ok || !unfinished(j) {
		return store.Job{}, store.ErrNotFound
	}
	j.Status = status
	j.Reason = ""
	if status == store.JobFailed {
		j.Reason = reason
	}
	if j.StartedAt == nil {
		j.StartedAt = startedAt
	}
	if !unfinished(j) {
		if status == store.JobCanceled && j.CancelRequestedAt != nil {
			finishedAt = j.CancelRequestedAt
		}
		j.FinishedAt = finishedAt
		if j.FinishedAt == nil {
			now := time.Now().UTC()
			j.FinishedAt = &now
		}
	}
	s.jobs[jobID] = j
	return j, nil
}

func (s *memJobStore) JobByID(_ context.Context, jobID string) (store.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j, ok := s.jobs[jobID]; ok {
		return j, nil
	}
	return store.Job{}, store.ErrNotFound
}

func (s *memJobStore) ListUnfinishedJobs(_ context.Context, cursor store.JobSyncCursor, limit int) ([]store.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	compare := func(a, b store.Job) int {
		return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), cmp.Compare(a.ID, b.ID))
	}
	after := store.Job{CreatedAt: cursor.AfterCreatedAt, ID: cursor.AfterID}
	var out []store.Job
	for _, j := range s.jobs {
		if unfinished(j) && !j.CreatedAt.After(cursor.Through) && compare(j, after) > 0 {
			out = append(out, j)
		}
	}
	slices.SortFunc(out, compare)
	return out[:min(len(out), limit)], nil
}

type jobsHarness struct {
	store     *memJobStore
	facts     *recordingFactWriter
	svc       *Service
	mux       *http.ServeMux
	cl        client.Client
	batchJobs int
	namespace string
	// onDelete runs after the client deletes an object, as a concurrent
	// reader would act between a cancel's delete and its write.
	onDelete func()
}

// newJobsHarness mounts the jobs surfaces over one App "web": a Starter web
// service in its workspace's namespace whose release 3 serves, as change
// adjusts it. The client counts batch Job creates, which must stay zero.
func newJobsHarness(t *testing.T, authz core.Checker, change func(*appv1alpha1.App), seed ...store.Job) *jobsHarness {
	t.Helper()
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name: "web", Namespace: jobsWorkspace, UID: "web-uid",
			Labels: map[string]string{
				core.LabelAppID: jobsServiceID, core.LabelTenant: jobsWorkspace, core.LabelWorkspace: jobsWorkspace,
				store.LabelManagedBy: store.ManagedByValue,
			},
		},
		Spec:   appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Image: "web:v1", Tier: "starter"},
		Status: appv1alpha1.AppStatus{ActiveRevision: "rev-3", Image: "registry.test/web@sha256:3"},
	}
	if change != nil {
		change(app)
	}
	h := &jobsHarness{store: newMemJobStore(seed...), facts: &recordingFactWriter{}, namespace: jobsWorkspace}
	h.cl = fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).
		WithStatusSubresource(&appv1alpha1.AppJob{}).
		WithInterceptorFuncs(interceptor.Funcs{
			Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
				if job, ok := obj.(*appv1alpha1.AppJob); ok {
					job.UID = types.UID("uid-" + job.Name)
				}
				if _, isJob := obj.(*batchv1.Job); isJob {
					h.batchJobs++
				}
				return c.Create(ctx, obj, opts...)
			},
			Delete: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.DeleteOption) error {
				err := c.Delete(ctx, obj, opts...)
				if h.onDelete != nil {
					h.onDelete()
				}
				return err
			},
		}).Build()
	h.svc = &Service{Base: &core.Base{
		Authz: authz, Client: h.cl, Namespace: jobsWorkspace,
		// "cli" is a client bex provisioned, "key-1" a key user-a made and
		// "key-old" one with no recorded creator.
		PlatformClients: coretest.PlatformClients{"cli": true},
		KeyCreators:     coretest.KeyCreators{"key-1": "user-a", "key-old": ""},
	}, Store: h.store, EventFacts: h.facts}
	h.mux = http.NewServeMux()
	h.svc.RegisterREST(h.mux)
	return h
}

func (h *jobsHarness) do(t *testing.T, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "session"})
	h.mux.ServeHTTP(rec, req.WithContext(ctx))
	return rec
}

func (h *jobsHarness) appJobs(t *testing.T) []appv1alpha1.AppJob {
	t.Helper()
	var list appv1alpha1.AppJobList
	if err := h.cl.List(context.Background(), &list); err != nil {
		t.Fatal(err)
	}
	return list.Items
}

// setPhase writes the AppJob's status as the operator would.
func (h *jobsHarness) setPhase(t *testing.T, id string, phase appv1alpha1.AppJobPhase, started, finished *time.Time) {
	t.Helper()
	job := &appv1alpha1.AppJob{}
	if err := h.cl.Get(context.Background(), client.ObjectKey{Namespace: h.namespace, Name: id}, job); err != nil {
		t.Fatal(err)
	}
	job.Status.Phase = phase
	if started != nil {
		job.Status.StartedAt = new(metav1.NewTime(*started))
	}
	if finished != nil {
		job.Status.FinishedAt = new(metav1.NewTime(*finished))
	}
	if err := h.cl.Status().Update(context.Background(), job); err != nil {
		t.Fatal(err)
	}
}

// setReason is the operator's word for why the AppJob failed.
func (h *jobsHarness) setReason(t *testing.T, id, reason, message string) {
	t.Helper()
	job := &appv1alpha1.AppJob{}
	if err := h.cl.Get(context.Background(), client.ObjectKey{Namespace: h.namespace, Name: id}, job); err != nil {
		t.Fatal(err)
	}
	job.Status.Reason, job.Status.Message = reason, message
	if err := h.cl.Status().Update(context.Background(), job); err != nil {
		t.Fatal(err)
	}
}

type wireJob struct {
	ID           string     `json:"id"`
	ServiceID    string     `json:"serviceId"`
	StartCommand string     `json:"startCommand"`
	PlanID       string     `json:"planId"`
	Status       string     `json:"status"`
	CreatedAt    time.Time  `json:"createdAt"`
	StartedAt    *time.Time `json:"startedAt"`
	FinishedAt   *time.Time `json:"finishedAt"`
}

func decodeJob(t *testing.T, rec *httptest.ResponseRecorder) wireJob {
	t.Helper()
	var j wireJob
	if err := json.Unmarshal(rec.Body.Bytes(), &j); err != nil {
		t.Fatalf("decode job: %v (%s)", err, rec.Body.String())
	}
	return j
}

func TestCreateRecordsTheJobAndItsAppJob(t *testing.T) {
	h := newJobsHarness(t, allowAllChecker{}, nil)
	rec := h.do(t, http.MethodPost, "/v1/services/"+jobsServiceID+"/jobs", `{"startCommand":"echo hi"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (body: %s)", rec.Code, rec.Body.String())
	}
	got := decodeJob(t, rec)
	if !strings.HasPrefix(got.ID, "job-") || got.ServiceID != jobsServiceID || got.StartCommand != "echo hi" ||
		got.PlanID != "plan-srv-006" || got.Status != store.JobPending || got.CreatedAt.IsZero() {
		t.Fatalf("created job = %+v, want Render's shape on the service's Starter plan", got)
	}
	jobs := h.appJobs(t)
	if len(jobs) != 1 {
		t.Fatalf("AppJobs = %d, want 1", len(jobs))
	}
	job := jobs[0]
	if job.Name != got.ID || job.Namespace != h.namespace || job.Labels[core.LabelWorkspace] != jobsWorkspace {
		t.Fatalf("AppJob identity = %s/%s %v", job.Namespace, job.Name, job.Labels)
	}
	want := appv1alpha1.AppJobSpec{
		AppName: "web", Kind: appv1alpha1.AppJobKindCommand, Command: "echo hi", Tier: "starter", PlanID: "plan-srv-006", ConfigSnapshot: true,
		Release: appv1alpha1.AppJobRelease{Generation: 3, Image: "registry.test/web@sha256:3"},
	}
	if job.Spec != want {
		t.Fatalf("AppJob spec = %+v, want %+v", job.Spec, want)
	}
	if len(job.OwnerReferences) != 1 || job.OwnerReferences[0].Kind != "App" || job.OwnerReferences[0].UID != "web-uid" {
		t.Fatalf("AppJob owners = %+v, want its App", job.OwnerReferences)
	}
	if row, err := h.store.GetJob(context.Background(), jobsServiceID, jobsWorkspace, got.ID); err != nil || row.Status != store.JobPending {
		t.Fatalf("stored row = %+v, %v", row, err)
	}
	if h.batchJobs != 0 {
		t.Fatalf("bex-api created %d Kubernetes Jobs; the operator creates them", h.batchJobs)
	}
}

func TestCreateOnAnotherPlanRunsOnIt(t *testing.T) {
	h := newJobsHarness(t, allowAllChecker{}, nil)
	rec := h.do(t, http.MethodPost, "/v1/services/"+jobsServiceID+"/jobs", `{"startCommand":"rake","planId":"plan-srv-010"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d (body: %s)", rec.Code, rec.Body.String())
	}
	if got := decodeJob(t, rec); got.PlanID != "plan-srv-010" {
		t.Fatalf("planId = %q", got.PlanID)
	}
	if tier := h.appJobs(t)[0].Spec.Tier; tier != "pro" {
		t.Fatalf("tier = %q, want pro", tier)
	}

	cron := newJobsHarness(t, allowAllChecker{}, func(a *appv1alpha1.App) { a.Spec.Type = appv1alpha1.TypeCronJob })
	rec = cron.do(t, http.MethodPost, "/v1/services/"+jobsServiceID+"/jobs", `{"startCommand":"rake"}`)
	if got := decodeJob(t, rec); rec.Code != http.StatusCreated || got.PlanID != "plan-crn-003" {
		t.Fatalf("a cron job's job = %d %+v, want its own plan as plan-crn-003", rec.Code, got)
	}
}

// TestCreateRefusalsWriteNothing: each refusal comes after authorization and
// before a record or an AppJob exists.
func TestCreateRefusalsWriteNothing(t *testing.T) {
	cases := []struct {
		name   string
		change func(*appv1alpha1.App)
		body   string
		status int
		text   string
	}{
		{"a Free service", func(a *appv1alpha1.App) { a.Spec.Tier = "free" }, `{"startCommand":"echo hi"}`, http.StatusBadRequest, "Free plan"},
		{"a service still running Free with a paid plan saved", func(a *appv1alpha1.App) { a.Status.ServedTier = "free" }, `{"startCommand":"echo hi"}`, http.StatusBadRequest, "Free plan"},
		{"an empty startCommand", nil, `{"startCommand":"  "}`, http.StatusBadRequest, "startCommand is required"},
		{"a missing startCommand", nil, `{}`, http.StatusBadRequest, "startCommand is required"},
		{"an unknown planId", nil, `{"startCommand":"x","planId":"plan-srv-999"}`, http.StatusBadRequest, "unknown planId"},
		{"a cron plan on a web service", nil, `{"startCommand":"x","planId":"plan-crn-003"}`, http.StatusBadRequest, "is not a web service, private service or background worker plan"},
		{"a web plan on a cron job", func(a *appv1alpha1.App) { a.Spec.Type = appv1alpha1.TypeCronJob }, `{"startCommand":"x","planId":"plan-srv-006"}`, http.StatusBadRequest, "is not a cron job plan"},
		{"a plan bex has no nodes for", nil, `{"startCommand":"x","planId":"plan-srv-014"}`, http.StatusBadRequest, "temporarily unavailable"},
		{"no successful deploy", func(a *appv1alpha1.App) { a.Status.ActiveRevision = "" }, `{"startCommand":"x"}`, http.StatusConflict, "no successful deploy"},
		{"a static site", func(a *appv1alpha1.App) { a.Spec.Type = appv1alpha1.TypeStaticSite }, `{"startCommand":"x"}`, http.StatusBadRequest, "static site"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := newJobsHarness(t, allowAllChecker{}, c.change)
			rec := h.do(t, http.MethodPost, "/v1/services/"+jobsServiceID+"/jobs", c.body)
			if rec.Code != c.status || !strings.Contains(rec.Body.String(), c.text) {
				t.Fatalf("status = %d %s, want %d naming %q", rec.Code, rec.Body.String(), c.status, c.text)
			}
			if len(h.store.jobs) != 0 || len(h.appJobs(t)) != 0 {
				t.Fatalf("a refused create wrote %d records and %d AppJobs", len(h.store.jobs), len(h.appJobs(t)))
			}
		})
	}
}

// TestCreateRefusalComesAfterAuthorization keeps every refusal from becoming
// an existence oracle or bypassing can_create: a caller who cannot act on the
// service still gets the ordinary authz answer, even for a Free service.
func TestCreateRefusalComesAfterAuthorization(t *testing.T) {
	denied := newJobsHarness(t, denyAllChecker{}, func(a *appv1alpha1.App) { a.Spec.Tier = "free" })
	if rec := denied.do(t, http.MethodPost, "/v1/services/"+jobsServiceID+"/jobs", `{}`); rec.Code != http.StatusForbidden && rec.Code != http.StatusNotFound {
		t.Errorf("unauthorized create = %d, want an authz refusal (body: %s)", rec.Code, rec.Body.String())
	}
	if len(denied.store.jobs) != 0 || len(denied.appJobs(t)) != 0 {
		t.Error("an unauthorized create wrote something")
	}
	h := newJobsHarness(t, allowAllChecker{}, nil)
	if rec := h.do(t, http.MethodPost, "/v1/services/nope/jobs", `{"startCommand":"true"}`); rec.Code != http.StatusNotFound {
		t.Errorf("create on a missing service = %d, want 404 (body: %s)", rec.Code, rec.Body.String())
	}
}

// TestCreateAsksForBothItsRelations: a job runs a command with the service's
// variables and secret files, so Create itself asks for can_create and
// can_view_sensitive, uncached, whatever surface or caller reaches it. A caller
// missing either starts nothing and records no job as started.
func TestCreateAsksForBothItsRelations(t *testing.T) {
	session := core.Identity{Subject: "user-a", Method: "session", Human: true}
	token := func(scopes string) core.Identity {
		return core.Identity{Subject: "user-a", Method: core.MethodOAuth2, ClientID: "app", Human: true, CanonicalScopes: scopes}
	}
	// The cache still allows both relations; OpenFGA itself holds these.
	holds := func(relations ...string) core.Checker {
		c := &relationFreshChecker{cached: map[string]bool{core.RelCanCreate: true, core.RelCanViewSensitive: true}, fresh: map[string]bool{}}
		for _, relation := range relations {
			c.fresh[relation] = true
		}
		return c
	}
	missing := func(scope string) func(error) bool {
		return func(err error) bool {
			var coded *core.CodedError
			return errors.As(err, &coded) && coded.Code == core.InsufficientScopeCode && coded.Params["required"] == scope
		}
	}
	forbidden := func(err error) bool { return errors.Is(err, core.ErrForbidden) }
	allowed := func(err error) bool { return err == nil }
	for _, tc := range []struct {
		name  string
		authz core.Checker
		id    core.Identity
		want  func(error) bool
		jobs  int
	}{
		{"can_create revoked", holds(core.RelCanViewSensitive), session, forbidden, 0},
		{"can_view_sensitive revoked", holds(core.RelCanCreate), session, forbidden, 0},
		{"only bex.write", allowAllChecker{}, token(core.ScopeWrite), missing(core.ScopeSensitive), 0},
		{"only bex.sensitive", allowAllChecker{}, token(core.ScopeSensitive), missing(core.ScopeWrite), 0},
		{"both relations", holds(core.RelCanCreate, core.RelCanViewSensitive), session, allowed, 1},
		{"both scopes", allowAllChecker{}, token(core.ScopeSensitive + " " + core.ScopeWrite), allowed, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newJobsHarness(t, tc.authz, nil)
			rows := &shellAuditRows{}
			h.svc.Audit = rows
			_, err := h.svc.Create(core.WithIdentity(t.Context(), tc.id), jobsServiceID, "echo hi", "")
			if !tc.want(err) {
				t.Errorf("Create = %v", err)
			}
			if len(h.store.jobs) != tc.jobs || len(h.appJobs(t)) != tc.jobs || len(rows.allowed()) != tc.jobs {
				t.Errorf("jobs = %d, AppJobs = %d, started = %d, want %d of each", len(h.store.jobs), len(h.appJobs(t)), len(rows.allowed()), tc.jobs)
			}
		})
	}
}

// TestCreateIsIdenticalOnGraphQLAndMCP drives create and cancel through the
// GraphQL mutation and the MCP tool: the same fields, and the same code for a
// refusal.
func TestCreateIsIdenticalOnGraphQLAndMCP(t *testing.T) {
	// Authz nil, as in list_limit_surface_test.go: the in-memory MCP transport
	// gives the handler its own identity-less context.
	h := newJobsHarness(t, nil, nil)
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: h.svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: h.svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	res := graphql.Do(graphql.Params{
		Schema:        schema,
		RequestString: `mutation { createJob(serviceId: "` + jobsServiceID + `", startCommand: "echo hi", planId: "plan-srv-008") { id serviceId startCommand planId status createdAt startedAt finishedAt } }`,
		Context:       context.Background(),
	})
	if len(res.Errors) != 0 {
		t.Fatalf("GraphQL createJob errors = %v", res.Errors)
	}
	gql := res.Data.(map[string]any)["createJob"].(map[string]any)
	if gql["serviceId"] != jobsServiceID || gql["planId"] != "plan-srv-008" || gql["status"] != store.JobPending ||
		gql["startedAt"] != nil || gql["finishedAt"] != nil {
		t.Fatalf("GraphQL job = %v", gql)
	}
	wireGQL, err := json.Marshal(gql)
	if err != nil {
		t.Fatalf("marshal GraphQL job: %v", err)
	}
	if !strings.Contains(string(wireGQL), `"startedAt":null`) || !strings.Contains(string(wireGQL), `"finishedAt":null`) {
		t.Fatalf("GraphQL pending job JSON = %s, want null startedAt/finishedAt", wireGQL)
	}
	session := mcpSession(t, h.svc)
	out, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "create_job",
		Arguments: map[string]any{"serviceId": jobsServiceID, "startCommand": "echo hi", "planId": "plan-srv-008"},
	})
	if err != nil || out.IsError {
		t.Fatalf("MCP create_job = %v, %v", out, err)
	}
	var mcpJob wireJob
	raw, _ := json.Marshal(out.StructuredContent)
	if err := json.Unmarshal(raw, &mcpJob); err != nil || mcpJob.ServiceID != jobsServiceID || mcpJob.PlanID != "plan-srv-008" || mcpJob.Status != store.JobPending {
		t.Fatalf("MCP job = %+v (%v)", mcpJob, err)
	}
	jobs := h.appJobs(t)
	if len(jobs) != 2 {
		t.Fatalf("AppJobs = %d, want one per surface", len(jobs))
	}
	for _, job := range jobs {
		if !job.Spec.ConfigSnapshot {
			t.Fatalf("job %q did not require the creation snapshot", job.Name)
		}
		if _, err := h.svc.readConfigSecret(t.Context(), &job, job.ConfigSecretName()); err != nil {
			t.Fatalf("job %q acknowledged before committing its configuration: %v", job.Name, err)
		}
	}

	// Both adapters use the public terminal shape for cancellations.
	res = graphql.Do(graphql.Params{Schema: schema, Context: t.Context(),
		RequestString: `mutation { cancelJob(serviceId: "` + jobsServiceID + `", jobId: "` + mcpJob.ID + `") { status startedAt finishedAt } }`})
	if len(res.Errors) != 0 {
		t.Fatal(res.Errors)
	}
	gqlCancel := res.Data.(map[string]any)["cancelJob"].(map[string]any)
	finishedAt, ok := gqlCancel["finishedAt"].(string)
	if gqlCancel["status"] != store.JobCanceled || gqlCancel["startedAt"] != nil || !ok || finishedAt == "" {
		t.Fatalf("GraphQL canceled job = %v", gqlCancel)
	}
	for tool, id := range map[string]string{"get_job": mcpJob.ID, "cancel_job": gql["id"].(string)} {
		result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: tool, Arguments: map[string]any{"serviceId": jobsServiceID, "jobId": id}})
		if err != nil || result.IsError {
			t.Fatalf("MCP %s = %v (%v)", tool, result, err)
		}
		var got wireJob
		data, _ := json.Marshal(result.StructuredContent)
		if err := json.Unmarshal(data, &got); err != nil || got.ID != id || got.Status != store.JobCanceled || got.StartedAt != nil || got.FinishedAt == nil {
			t.Fatalf("MCP %s = %s (%v)", tool, data, err)
		}
	}

	free := newJobsHarness(t, nil, func(a *appv1alpha1.App) { a.Spec.Tier = "free" })
	schema, _ = graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: free.svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: free.svc.GraphQLMutation()}),
	})
	res = graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `mutation { createJob(serviceId: "` + jobsServiceID + `", startCommand: "echo hi") { id } }`})
	if len(res.Errors) != 1 || res.Errors[0].Extensions["code"] != CodeOneOffJobsFreePlan {
		t.Fatalf("GraphQL Free refusal = %v", res.Errors)
	}
	out, err = mcpSession(t, free.svc).CallTool(context.Background(), &mcp.CallToolParams{
		Name: "create_job", Arguments: map[string]any{"serviceId": jobsServiceID, "startCommand": "echo hi"},
	})
	if err != nil || !out.IsError || !strings.HasPrefix(mcpText(out), CodeOneOffJobsFreePlan+": ") {
		t.Fatalf("MCP Free refusal = %q, %v", mcpText(out), err)
	}
}

func mcpText(out *mcp.CallToolResult) string {
	var text string
	for _, c := range out.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			text += tc.Text
		}
	}
	return text
}

func TestJobsListFollowsRunsOnGraphQLAndMCP(t *testing.T) {
	h := newJobsHarness(t, nil, nil)
	newJob := func() string {
		return decodeJob(t, h.do(t, http.MethodPost, jobsPath, `{"startCommand":"sleep 60"}`)).ID
	}
	older, newer := newJob(), newJob()
	start := time.Now().UTC().Truncate(time.Second)
	end := start.Add(time.Minute)
	h.setPhase(t, newer, appv1alpha1.AppJobRunning, &start, nil)
	res := graphql.Do(graphql.Params{Schema: gqlSchema(t, h.svc), Context: t.Context(),
		RequestString: `{ jobs(serviceId: "` + jobsServiceID + `", limit: 1) { id status startedAt finishedAt } }`})
	if len(res.Errors) != 0 {
		t.Fatal(res.Errors)
	}
	rows := res.Data.(map[string]any)["jobs"].([]any)
	if len(rows) != 1 {
		t.Fatalf("GraphQL jobs = %v", rows)
	}
	row := rows[0].(map[string]any)
	if row["id"] != newer || row["status"] != store.JobRunning ||
		row["startedAt"] != start.Format(time.RFC3339) || row["finishedAt"] != nil {
		t.Fatalf("GraphQL running job = %v", row)
	}

	h.setPhase(t, older, appv1alpha1.AppJobSucceeded, &start, &end)
	res = graphql.Do(graphql.Params{Schema: gqlSchema(t, h.svc), Context: t.Context(),
		RequestString: `{ job(serviceId: "` + jobsServiceID + `", jobId: "` + older + `") { id status createdAt startedAt finishedAt } }`})
	if len(res.Errors) != 0 {
		t.Fatal(res.Errors)
	}
	done := res.Data.(map[string]any)["job"].(map[string]any)
	if done["id"] != older || done["status"] != store.JobSucceeded ||
		done["startedAt"] != start.Format(time.RFC3339) || done["finishedAt"] != end.Format(time.RFC3339) {
		t.Fatalf("GraphQL succeeded job = %v", done)
	}
	if _, err := time.Parse(time.RFC3339, done["createdAt"].(string)); err != nil {
		t.Fatalf("GraphQL createdAt = %v: %v", done["createdAt"], err)
	}
	result, err := mcpSession(t, h.svc).CallTool(t.Context(), &mcp.CallToolParams{
		Name: "list_jobs", Arguments: map[string]any{"serviceId": jobsServiceID, "cursor": newer, "limit": 1},
	})
	if err != nil || result.IsError {
		t.Fatalf("MCP list_jobs = %v, %v", result, err)
	}
	data, _ := json.Marshal(result.StructuredContent)
	var page listJobsResult
	if err := json.Unmarshal(data, &page); err != nil || len(page.Jobs) != 1 || page.Cursor != older ||
		page.Jobs[0].ID != older || page.Jobs[0].Status == nil || *page.Jobs[0].Status != store.JobSucceeded {
		t.Fatalf("MCP list_jobs = %s (%v)", data, err)
	}
}

// TestStatusFollowsTheRun: a read reports the AppJob's phase with the run's
// own start and end, and records them, with the completion fact.
func TestStatusFollowsTheRun(t *testing.T) {
	h := newJobsHarness(t, allowAllChecker{}, nil)
	created := decodeJob(t, h.do(t, http.MethodPost, "/v1/services/"+jobsServiceID+"/jobs", `{"startCommand":"sleep 90"}`))
	started := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	h.setPhase(t, created.ID, appv1alpha1.AppJobRunning, &started, nil)
	got := decodeJob(t, h.do(t, http.MethodGet, "/v1/services/"+jobsServiceID+"/jobs/"+created.ID, ""))
	if got.Status != store.JobRunning || got.StartedAt == nil || !got.StartedAt.Equal(started) || got.FinishedAt != nil {
		t.Fatalf("running job = %+v", got)
	}

	finished := started.Add(90 * time.Second)
	h.setPhase(t, created.ID, appv1alpha1.AppJobSucceeded, nil, &finished)
	rec := h.do(t, http.MethodGet, "/v1/services/"+jobsServiceID+"/jobs", "")
	var list []struct {
		Job wireJob `json:"job"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list) != 1 {
		t.Fatalf("list = %s (%v)", rec.Body.String(), err)
	}
	if got := list[0].Job; got.Status != store.JobSucceeded || !got.StartedAt.Equal(started) || !got.FinishedAt.Equal(finished) {
		t.Fatalf("finished job = %+v", got)
	}
	row := h.store.jobs[created.ID]
	if !row.StartedAt.Equal(started) || !row.FinishedAt.Equal(finished) {
		t.Fatalf("stored run = %v → %v, want the run's own times", row.StartedAt, row.FinishedAt)
	}
	if len(h.facts.facts) != 1 || h.facts.facts[0].Status != store.EventStatusSucceeded || !h.facts.facts[0].At.Equal(finished) {
		t.Fatalf("facts = %+v, want one job_run_ended at the run's end", h.facts.facts)
	}
}

func TestCancelWhileSubmitting(t *testing.T) {
	now := time.Now().UTC()
	row := store.Job{ID: "job-submitting", ServiceName: jobsServiceID, TenantID: jobsWorkspace, Status: store.JobPending, CreatedAt: now}
	h := newJobsHarness(t, allowAllChecker{}, nil, row)
	rec := h.do(t, http.MethodPost, jobsPath+"/"+row.ID+"/cancel", "")
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "retry cancel") || h.store.jobs[row.ID].CancelRequestedAt != nil {
		t.Fatalf("cancel during submission = %d %s", rec.Code, rec.Body.String())
	}
}

// TestCancelDeletesTheAppJob: a cancel deletes the AppJob, whose finalizer
// stops the run; a job that already ended is a 409.
func TestCancelDeletesTheAppJob(t *testing.T) {
	h := newJobsHarness(t, allowAllChecker{}, nil)
	created := decodeJob(t, h.do(t, http.MethodPost, "/v1/services/"+jobsServiceID+"/jobs", `{"startCommand":"sleep 3600"}`))
	started := time.Now().Add(-time.Minute).UTC().Truncate(time.Second)
	h.setPhase(t, created.ID, appv1alpha1.AppJobRunning, &started, nil)
	rec := h.do(t, http.MethodPost, "/v1/services/"+jobsServiceID+"/jobs/"+created.ID+"/cancel", "")
	got := decodeJob(t, rec)
	if rec.Code != http.StatusOK || got.Status != store.JobCanceled || got.FinishedAt == nil {
		t.Fatalf("cancel = %d %+v", rec.Code, got)
	}
	if got.StartedAt == nil || !got.StartedAt.Equal(started) {
		t.Fatalf("a canceled job keeps its start for its bill: %+v", got)
	}
	var deleting appv1alpha1.AppJob
	err := h.cl.Get(context.Background(), client.ObjectKey{Namespace: h.namespace, Name: created.ID}, &deleting)
	if err != nil || deleting.DeletionTimestamp.IsZero() {
		t.Fatalf("AppJob after cancel: %v, want deletion pending its operator finalizer", err)
	}
	if rec := h.do(t, http.MethodPost, "/v1/services/"+jobsServiceID+"/jobs/"+created.ID+"/cancel", ""); rec.Code != http.StatusConflict {
		t.Fatalf("second cancel = %d, want 409", rec.Code)
	}

	done := decodeJob(t, h.do(t, http.MethodPost, "/v1/services/"+jobsServiceID+"/jobs", `{"startCommand":"true"}`))
	end := time.Now().UTC()
	h.setPhase(t, done.ID, appv1alpha1.AppJobSucceeded, &started, &end)
	if rec := h.do(t, http.MethodPost, "/v1/services/"+jobsServiceID+"/jobs/"+done.ID+"/cancel", ""); rec.Code != http.StatusConflict {
		t.Fatalf("cancel of a job that ended = %d %s, want 409", rec.Code, rec.Body.String())
	}
}

// TestCancelRacingARead: a read that records the cancel from the AppJob's
// finalizer before the cancel writes it leaves the cancel a success.
func TestCancelRacingARead(t *testing.T) {
	h := newJobsHarness(t, allowAllChecker{}, nil)
	created := decodeJob(t, h.do(t, http.MethodPost, "/v1/services/"+jobsServiceID+"/jobs", `{"startCommand":"sleep 3600"}`))
	h.onDelete = func() {
		if _, err := h.store.ObserveJob(context.Background(), created.ID, store.JobCanceled, nil, nil, ""); err != nil {
			t.Error(err)
		}
	}
	rec := h.do(t, http.MethodPost, "/v1/services/"+jobsServiceID+"/jobs/"+created.ID+"/cancel", "")
	if got := decodeJob(t, rec); rec.Code != http.StatusOK || got.Status != store.JobCanceled {
		t.Fatalf("cancel = %d %s, want 200 canceled", rec.Code, rec.Body.String())
	}
}

// TestPreGateHistoryStillReads: a record from before w6/m998, filed under the
// name the caller used and run by no AppJob, still lists and reads.
func TestPreGateHistoryStillReads(t *testing.T) {
	old := time.Date(2026, 9, 17, 12, 0, 0, 0, time.UTC)
	pregate := store.Job{ID: "job-pregate", ServiceName: "web", TenantID: core.DefaultTenant, StartCommand: "echo old",
		Status: store.JobFailed, CreatedAt: old, FinishedAt: &old}
	h := newJobsHarness(t, allowAllChecker{}, func(a *appv1alpha1.App) {
		a.Namespace, a.Labels = "default", nil
	}, pregate)
	h.namespace = "default"
	h.svc.Namespace = "default"
	if rec := h.do(t, http.MethodGet, "/v1/services/web/jobs", ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "job-pregate") {
		t.Fatalf("list = %d %s", rec.Code, rec.Body.String())
	}
	if got := decodeJob(t, h.do(t, http.MethodGet, "/v1/services/web/jobs/job-pregate", "")); got.Status != store.JobFailed {
		t.Fatalf("get = %+v", got)
	}
}

// TestSyncOnceRecordsRunsNobodyReads: Run's pass records a run from its
// AppJob, leaves a record whose AppJob may not be written yet, fails one whose
// AppJob is gone, and never takes another workspace's AppJob for a job.
func TestSyncOnceRecordsRunsNobodyReads(t *testing.T) {
	h := newJobsHarness(t, allowAllChecker{}, nil)
	read := decodeJob(t, h.do(t, http.MethodPost, "/v1/services/"+jobsServiceID+"/jobs", `{"startCommand":"a"}`))
	started := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	h.setPhase(t, read.ID, appv1alpha1.AppJobRunning, &started, nil)

	fresh := store.Job{ID: "job-fresh", ServiceName: jobsServiceID, TenantID: jobsWorkspace, Status: store.JobPending}
	if _, err := h.store.CreateJob(context.Background(), fresh); err != nil {
		t.Fatal(err)
	}
	lost := store.Job{ID: "job-lost", ServiceName: jobsServiceID, TenantID: jobsWorkspace, Status: store.JobRunning}
	h.store.jobs[lost.ID] = store.Job{ID: lost.ID, ServiceName: lost.ServiceName, TenantID: lost.TenantID, Status: lost.Status, CreatedAt: time.Now().Add(-time.Hour)}
	h.store.order = append(h.store.order, lost.ID)
	foreign := &appv1alpha1.AppJob{
		ObjectMeta: metav1.ObjectMeta{Name: lost.ID, Namespace: "tea-00000000000000000002", Labels: map[string]string{core.LabelWorkspace: "tea-00000000000000000002"}},
		Spec:       appv1alpha1.AppJobSpec{AppName: "other", Command: "x", Tier: "starter", Release: appv1alpha1.AppJobRelease{Generation: 1}},
		Status:     appv1alpha1.AppJobStatus{Phase: appv1alpha1.AppJobSucceeded},
	}
	if err := h.cl.Create(context.Background(), foreign); err != nil {
		t.Fatal(err)
	}

	if err := h.svc.syncOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if row := h.store.jobs[read.ID]; row.Status != store.JobRunning || !row.StartedAt.Equal(started) {
		t.Fatalf("synced run = %+v", row)
	}
	if row := h.store.jobs[fresh.ID]; row.Status != store.JobPending {
		t.Fatalf("a record whose AppJob may still be on its way = %+v", row)
	}
	if row := h.store.jobs[lost.ID]; row.Status != store.JobFailed || row.StartedAt != nil {
		t.Fatalf("a record whose AppJob is gone = %+v, want failed with no run (another workspace's AppJob is not its)", row)
	}
}

type denyAllChecker struct{}

func (denyAllChecker) Check(context.Context, string, string, string) (bool, error) {
	return false, nil
}

// TestCreateBillingAndPaymentGatesAcrossSurfaces (w38/m1051): jobs.Create
// refuses billing-enforced (409 BILLING_ENFORCED) and card-less (402
// PAYMENT_REQUIRED) workspaces across REST, GraphQL, and MCP with zero
// store.Job or AppJob writes, while invalid/Free inputs still fail 400 first.
func TestCreateBillingAndPaymentGatesAcrossSurfaces(t *testing.T) {
	for _, tc := range []struct {
		name       string
		wire       func(*Service)
		restStatus int
		wantCode   string
	}{
		{
			name:       "billing enforced",
			wire:       func(s *Service) { s.Billing = &recordingBillingGate{err: core.ErrBillingEnforced} },
			restStatus: http.StatusConflict,
			wantCode:   core.BillingErrorEnforced,
		},
		{
			name:       "payment required",
			wire:       func(s *Service) { s.Payment = &recordingPaymentGate{err: core.NewPaymentRequiredError()} },
			restStatus: http.StatusPaymentRequired,
			wantCode:   core.PaymentRequiredCode,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newJobsHarness(t, nil, nil)
			tc.wire(h.svc)

			// REST
			rec := h.do(t, http.MethodPost, jobsPath, `{"startCommand":"echo hi"}`)
			if rec.Code != tc.restStatus || !strings.Contains(rec.Body.String(), tc.wantCode) {
				t.Fatalf("REST = %d %s, want %d with %s", rec.Code, rec.Body.String(), tc.restStatus, tc.wantCode)
			}

			// GraphQL
			schema, err := graphql.NewSchema(graphql.SchemaConfig{
				Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: h.svc.GraphQLQuery()}),
				Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: h.svc.GraphQLMutation()}),
			})
			if err != nil {
				t.Fatalf("schema: %v", err)
			}
			res := graphql.Do(graphql.Params{
				Schema:        schema,
				RequestString: `mutation { createJob(serviceId: "` + jobsServiceID + `", startCommand: "echo hi") { id } }`,
				Context:       context.Background(),
			})
			if len(res.Errors) != 1 || res.Errors[0].Extensions["code"] != tc.wantCode {
				t.Fatalf("GraphQL = %v, want extensions.code %s", res.Errors, tc.wantCode)
			}

			// MCP
			out, err := mcpSession(t, h.svc).CallTool(context.Background(), &mcp.CallToolParams{
				Name:      "create_job",
				Arguments: map[string]any{"serviceId": jobsServiceID, "startCommand": "echo hi"},
			})
			if err != nil || !out.IsError || !strings.HasPrefix(mcpText(out), tc.wantCode+": ") {
				t.Fatalf("MCP = %q (%v), want prefix %s: ", mcpText(out), err, tc.wantCode)
			}

			if len(h.store.jobs) != 0 || len(h.appJobs(t)) != 0 || h.batchJobs != 0 {
				t.Fatalf("refused create wrote jobs=%d appJobs=%d batchJobs=%d", len(h.store.jobs), len(h.appJobs(t)), h.batchJobs)
			}
		})
	}

	t.Run("invalid and free inputs refuse 400 before billing checks", func(t *testing.T) {
		for name, tc := range map[string]struct {
			change func(*appv1alpha1.App)
			body   string
		}{
			"empty command": {body: `{"startCommand":"  "}`},
			"free service":  {change: func(a *appv1alpha1.App) { a.Spec.Tier = "free" }, body: `{"startCommand":"echo hi"}`},
			"unknown plan":  {body: `{"startCommand":"echo hi","planId":"plan-srv-999"}`},
		} {
			t.Run(name, func(t *testing.T) {
				h := newJobsHarness(t, allowAllChecker{}, tc.change)
				bill := &recordingBillingGate{err: core.ErrBillingEnforced}
				pay := &recordingPaymentGate{err: core.NewPaymentRequiredError()}
				h.svc.Billing = bill
				h.svc.Payment = pay

				rec := h.do(t, http.MethodPost, jobsPath, tc.body)
				if rec.Code != http.StatusBadRequest {
					t.Fatalf("status = %d body = %s, want 400", rec.Code, rec.Body.String())
				}
				if len(bill.calls) != 0 || len(pay.calls) != 0 {
					t.Fatalf("billing/payment ran before validation: bill=%v pay=%v", bill.calls, pay.calls)
				}
			})
		}
	})
}

// A service with no successful deploy yet is a 409 on its own merits, never
// masked by the billing refusal a deployable service meets: the generation
// check is a pure read of the fetched App, in the same pre-write ladder as
// the empty-command and plan refusals above, so it runs before
// RequirePlanBilling and neither billing gate is consulted.
func TestCreateWithoutSuccessfulDeployMeetsNoBillingGate(t *testing.T) {
	h := newJobsHarness(t, allowAllChecker{}, func(a *appv1alpha1.App) { a.Status.ActiveRevision = "" })
	bill := &recordingBillingGate{err: core.ErrBillingEnforced}
	pay := &recordingPaymentGate{err: core.NewPaymentRequiredError()}
	h.svc.Billing = bill
	h.svc.Payment = pay

	rec := h.do(t, http.MethodPost, jobsPath, `{"startCommand":"echo hi"}`)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "no successful deploy") {
		t.Fatalf("REST = %d %s, want 409 naming the missing deploy", rec.Code, rec.Body.String())
	}
	if len(bill.calls) != 0 || len(pay.calls) != 0 {
		t.Fatalf("undeployed create consulted a billing gate: bill=%v pay=%v", bill.calls, pay.calls)
	}
	if len(h.store.jobs) != 0 || len(h.appJobs(t)) != 0 {
		t.Fatalf("refused create wrote jobs=%d appJobs=%d", len(h.store.jobs), len(h.appJobs(t)))
	}
}

// TestReconcileRecordsJobRunEndedFailureDetails pins w38/m1052 end-to-end
// through jobs.Service.reconcile: observing a failed AppJob threads its
// Reason, ExitCode, MemoryLimit, and sanitized EvictionReason into the
// job_run_ended ServiceEventFact, while succeeded and canceled jobs emit none.
func TestReconcileRecordsJobRunEndedFailureDetails(t *testing.T) {
	started := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	finished := started.Add(30 * time.Second)
	for _, tc := range []struct {
		name           string
		phase          appv1alpha1.AppJobPhase
		status         appv1alpha1.AppJobStatus
		wantReasonCode string
		wantExitCode   *int32
		wantMemory     string
		wantMessage    string
	}{
		{
			name:  "non-zero exit",
			phase: appv1alpha1.AppJobFailed,
			status: appv1alpha1.AppJobStatus{
				Reason:   appv1alpha1.CronRunReasonNonZeroExit,
				ExitCode: new(int32(2)),
				Message:  "The command exited with status 2.",
			},
			wantReasonCode: store.EventReasonNonZeroExit,
			wantExitCode:   new(int32(2)),
		},
		{
			name:  "oom killed",
			phase: appv1alpha1.AppJobFailed,
			status: appv1alpha1.AppJobStatus{
				Reason:      appv1alpha1.CronRunReasonOOMKilled,
				ExitCode:    new(int32(137)),
				MemoryLimit: "512Mi",
				Message:     "The job ran out of memory.",
			},
			wantReasonCode: store.EventReasonOOMKilled,
			wantExitCode:   new(int32(137)),
			wantMemory:     "512Mi",
		},
		{
			name:  "evicted",
			phase: appv1alpha1.AppJobFailed,
			status: appv1alpha1.AppJobStatus{
				Reason:         appv1alpha1.CronRunReasonEvicted,
				EvictionReason: "Pod ephemeral local storage usage exceeds the total limit of containers 1Gi.",
				Message:        "The job's instance was evicted.",
			},
			wantReasonCode: store.EventReasonEvicted,
			wantMessage:    "Size of ephemeral filesystem exceeded the limit of 1GB.",
		},
		{
			name:  "30-day deadline",
			phase: appv1alpha1.AppJobFailed,
			status: appv1alpha1.AppJobStatus{
				Reason:  appv1alpha1.CronRunReasonDeadlineExceeded,
				Message: "The job ran for 30 days and was stopped, as a one-off job is.",
			},
			wantReasonCode: store.EventReasonTimedOut,
		},
		{
			name:  "image pull failed",
			phase: appv1alpha1.AppJobFailed,
			status: appv1alpha1.AppJobStatus{
				Reason:  appv1alpha1.AppJobReasonImagePullFailed,
				Message: "The job's image could not be pulled: The image registry.example.com/app:1 was not found in its registry",
			},
			wantReasonCode: store.EventReasonImagePullBackoff,
		},
		{
			name:  "succeeded emits no failure reason",
			phase: appv1alpha1.AppJobSucceeded,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newJobsHarness(t, allowAllChecker{}, nil)
			created := decodeJob(t, h.do(t, http.MethodPost, jobsPath, `{"startCommand":"rake db:migrate"}`))
			var appJob appv1alpha1.AppJob
			if err := h.cl.Get(context.Background(), client.ObjectKey{Namespace: h.namespace, Name: created.ID}, &appJob); err != nil {
				t.Fatal(err)
			}
			appJob.Status = tc.status
			appJob.Status.Phase = tc.phase
			appJob.Status.StartedAt = new(metav1.NewTime(started))
			appJob.Status.FinishedAt = new(metav1.NewTime(finished))
			if err := h.cl.Status().Update(context.Background(), &appJob); err != nil {
				t.Fatal(err)
			}

			rec := h.do(t, http.MethodGet, jobsPath+"/"+created.ID, "")
			if rec.Code != http.StatusOK {
				t.Fatalf("GET job = %d %s", rec.Code, rec.Body.String())
			}
			if len(h.facts.facts) != 1 {
				t.Fatalf("facts = %+v, want 1", h.facts.facts)
			}
			f := h.facts.facts[0]
			if f.Type != store.EventFactJobRunEnded || f.ReasonCode != tc.wantReasonCode ||
				f.MemoryLimit != tc.wantMemory || f.Message != tc.wantMessage {
				t.Fatalf("fact = %+v, want reason=%q mem=%q msg=%q", f, tc.wantReasonCode, tc.wantMemory, tc.wantMessage)
			}
			if (f.ExitCode == nil) != (tc.wantExitCode == nil) || (tc.wantExitCode != nil && *f.ExitCode != *tc.wantExitCode) {
				t.Fatalf("exitCode = %v, want %v", f.ExitCode, tc.wantExitCode)
			}
		})
	}
}
