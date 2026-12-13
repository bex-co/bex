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
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

type relationAllowChecker struct {
	allowed []string
}

func (c relationAllowChecker) Check(_ context.Context, _, relation, _ string) (bool, error) {
	return slices.Contains(c.allowed, relation), nil
}

type countingJobStore struct {
	readOnlyJobs
	job       store.Job
	listCalls int
	getCalls  int
}

func (s *countingJobStore) ListJobs(_ context.Context, _, _ string, _ store.JobListFilter) ([]store.Job, error) {
	s.listCalls++
	return []store.Job{s.job}, nil
}

func (s *countingJobStore) GetJob(_ context.Context, _, _, _ string) (store.Job, error) {
	s.getCalls++
	return s.job, nil
}

func (s *countingJobStore) RequestJobCancel(context.Context, string, *time.Time, time.Time) (store.Job, error) {
	return store.Job{}, store.ErrNotFound
}

func (s *countingJobStore) FinishMissingJob(context.Context, string) (store.Job, error) {
	return store.Job{}, nil
}

func mcpSessionWithCtx(t *testing.T, s *Service, ctx context.Context) *mcp.ClientSession {
	t.Helper()
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	s.RegisterMCP(srv)
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatalf("server connect: %v", err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

// TestJobsListAndGetRequireViewActivity proves one-off job reads (List, Get,
// and every REST, GraphQL, and MCP adapter) gate on core.RelCanViewActivity
// (w33/m1049): Billing (RelCanView only) receives 403 FORBIDDEN with zero store
// lookups, while Viewer+ (RelCanView + RelCanViewActivity) reads job history.
func TestJobsListAndGetRequireViewActivity(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "web",
			Namespace: "default",
			Labels:    map[string]string{core.LabelAppID: "srv-web", core.LabelTenant: "tea-1"},
		},
		Spec: appv1alpha1.AppSpec{Image: "web:v1"},
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(client.Object(app)).Build()
	finished := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	sample := store.Job{
		ID:           "job-activity-1",
		ServiceName:  "srv-web",
		TenantID:     "tea-1",
		StartCommand: "echo hi",
		PlanID:       "plan-srv-006",
		Status:       store.JobSucceeded,
		CreatedAt:    finished.Add(-time.Minute),
		FinishedAt:   &finished,
	}

	cases := []struct {
		name      string
		relations []string
		wantAllow bool
	}{
		{"billing lacks activity", []string{core.RelCanView}, false},
		{"viewer holds activity", []string{core.RelCanView, core.RelCanViewActivity}, true},
		{"developer holds activity", []string{core.RelCanView, core.RelCanViewActivity, core.RelCanOperate, core.RelCanCreate}, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := &countingJobStore{job: sample}
			svc := &Service{
				Base:  &core.Base{Authz: relationAllowChecker{allowed: tc.relations}, Client: cl, Namespace: "default"},
				Store: st,
			}
			ctx := identityCtx()

			// Direct Service.List / Service.Get
			if jobs, err := svc.List(ctx, "web", ListFilter{}); tc.wantAllow {
				if err != nil || len(jobs) != 1 || jobs[0].ID != sample.ID {
					t.Fatalf("Service.List = %+v (%v), want 1 job", jobs, err)
				}
			} else if !errors.Is(err, core.ErrForbidden) {
				t.Fatalf("Service.List err = %v, want ErrForbidden", err)
			}
			if job, err := svc.Get(ctx, "web", sample.ID); tc.wantAllow {
				if err != nil || job.ID != sample.ID {
					t.Fatalf("Service.Get = %+v (%v), want %s", job, err, sample.ID)
				}
			} else if !errors.Is(err, core.ErrForbidden) {
				t.Fatalf("Service.Get err = %v, want ErrForbidden", err)
			}

			// REST adapter (including bad filter arg ordering for Billing)
			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			for _, path := range []string{"/v1/services/web/jobs", "/v1/services/web/jobs/" + sample.ID} {
				rec := httptest.NewRecorder()
				req := httptest.NewRequest(http.MethodGet, path, nil).WithContext(ctx)
				mux.ServeHTTP(rec, req)
				if tc.wantAllow {
					if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), sample.ID) {
						t.Errorf("REST GET %s = %d %s, want 200 with %s", path, rec.Code, rec.Body, sample.ID)
					}
				} else if rec.Code != http.StatusForbidden {
					t.Errorf("REST GET %s = %d %s, want 403", path, rec.Code, rec.Body)
				}
			}
			if !tc.wantAllow {
				rec := httptest.NewRecorder()
				req := httptest.NewRequest(http.MethodGet, "/v1/services/web/jobs?limit=-1", nil).WithContext(ctx)
				mux.ServeHTTP(rec, req)
				if rec.Code != http.StatusForbidden {
					t.Errorf("REST GET bad limit as Billing = %d %s, want 403 before filter check", rec.Code, rec.Body)
				}
			}

			// GraphQL adapter
			schema := gqlSchema(t, svc)
			for name, query := range map[string]string{
				"jobs": `{ jobs(serviceId: "web") { id } }`,
				"job":  `{ job(serviceId: "web", jobId: "` + sample.ID + `") { id } }`,
			} {
				res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: query})
				if tc.wantAllow {
					if len(res.Errors) > 0 {
						t.Errorf("GraphQL %s errors = %v, want none", name, res.Errors)
					}
					raw, _ := json.Marshal(res.Data)
					if !strings.Contains(string(raw), sample.ID) {
						t.Errorf("GraphQL %s data = %s, want %s", name, raw, sample.ID)
					}
				} else if len(res.Errors) == 0 || !strings.Contains(strings.ToLower(res.Errors[0].Message), "forbidden") {
					t.Errorf("GraphQL %s = %+v, want forbidden error", name, res.Errors)
				}
			}
			if !tc.wantAllow {
				res := graphql.Do(graphql.Params{
					Schema:        schema,
					Context:       ctx,
					RequestString: `{ jobs(serviceId: "web", limit: -1) { id } }`,
				})
				if len(res.Errors) == 0 || !strings.Contains(strings.ToLower(res.Errors[0].Message), "forbidden") {
					t.Errorf("GraphQL jobs(limit:-1) as Billing = %+v, want forbidden before filter check", res.Errors)
				}
			}

			// MCP adapter
			cs := mcpSessionWithCtx(t, svc, ctx)
			for tool, args := range map[string]map[string]any{
				"list_jobs": {"serviceId": "web"},
				"get_job":   {"serviceId": "web", "jobId": sample.ID},
			} {
				res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
				msg := mcpCallText(res, err)
				if tc.wantAllow {
					if err != nil || res.IsError || !strings.Contains(msg, sample.ID) {
						t.Errorf("MCP %s = %q (err=%v), want %s", tool, msg, err, sample.ID)
					}
				} else if !strings.Contains(strings.ToLower(msg), "forbidden") {
					t.Errorf("MCP %s = %q, want forbidden", tool, msg)
				}
			}
			if !tc.wantAllow {
				res, err := cs.CallTool(ctx, &mcp.CallToolParams{
					Name:      "list_jobs",
					Arguments: map[string]any{"serviceId": "web", "limit": -1},
				})
				if msg := mcpCallText(res, err); !strings.Contains(strings.ToLower(msg), "forbidden") {
					t.Errorf("MCP list_jobs(limit:-1) as Billing = %q, want forbidden before filter check", msg)
				}
			}

			if !tc.wantAllow && (st.listCalls != 0 || st.getCalls != 0) {
				t.Errorf("denied caller reached job store: listCalls=%d getCalls=%d, want 0", st.listCalls, st.getCalls)
			}
		})
	}
}
