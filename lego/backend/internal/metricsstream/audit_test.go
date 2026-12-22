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

package metricsstream

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// audit_test.go: each metrics-stream write records Render's audit event once
// it lands (w6/309). The audit package's inventory maps these verbs onto
// CreateOtelIntegrationEvent, UpdateOtelIntegrationEvent and
// DeleteOtelIntegrationEvent (TestRenderWorkspaceEventsAreRecorded).

type auditSink struct{ rows []core.AuditEvent }

func (s *auditSink) Record(_ context.Context, ev core.AuditEvent) error {
	s.rows = append(s.rows, ev)
	return nil
}

// take returns the rows recorded since the last take as "<outcome> <verb>".
func (s *auditSink) take() []string {
	var out []string
	for _, ev := range s.rows {
		out = append(out, string(ev.Outcome)+" "+ev.Verb)
	}
	s.rows = nil
	return out
}

func auditedTest(plan string) (*Service, *auditSink) {
	svc, _, _ := newTest(plan)
	sink := &auditSink{}
	svc.Base.Audit = sink
	return svc, sink
}

func allowed(verb string) []string { return []string{string(core.AuditAllowed) + " " + verb} }
func denied(verb string) []string  { return []string{string(core.AuditDenied) + " " + verb} }

func expectRows(t *testing.T, step string, sink *auditSink, want []string) {
	t.Helper()
	if got := sink.take(); !slices.Equal(got, want) {
		t.Errorf("%s recorded %q, want %q", step, got, want)
	}
}

// TestRESTWritesRecordRendersEvents walks Render's /metrics-stream/{ownerId}:
// the first PUT creates the stream, the next changes it, DELETE removes it,
// each recording one row, and a DELETE that found none records nothing.
func TestRESTWritesRecordRendersEvents(t *testing.T) {
	svc, sink := auditedTest("pro")
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	call := func(method, body string) int {
		t.Helper()
		req := httptest.NewRequest(method, "/v1/metrics-stream/"+testWS, strings.NewReader(body)).WithContext(as("admin"))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec.Code
	}
	if code := call(http.MethodPut, `{"provider":"CUSTOM","url":"https://otel.example.com","token":"t"}`); code != http.StatusOK {
		t.Fatalf("first PUT = %d", code)
	}
	expectRows(t, "the first PUT", sink, allowed(core.AuditVerbCreateMetricsStream))
	if code := call(http.MethodPut, `{"url":"https://other.example.com"}`); code != http.StatusOK {
		t.Fatalf("second PUT = %d", code)
	}
	expectRows(t, "a PUT of a set stream", sink, allowed(core.AuditVerbUpdateMetricsStream))
	if code := call(http.MethodDelete, ""); code != http.StatusNoContent {
		t.Fatalf("DELETE = %d", code)
	}
	expectRows(t, "DELETE", sink, allowed(AuditVerbDelete))
	if code := call(http.MethodDelete, ""); code != http.StatusNotFound {
		t.Fatalf("a second DELETE = %d, want 404", code)
	}
	expectRows(t, "a DELETE that found no stream", sink, nil)
	if code := call(http.MethodPut, `{"provider":"CUSTOM","url":"https://otel.example.com"}`); code != http.StatusOK {
		t.Fatalf("PUT after DELETE = %d", code)
	}
	expectRows(t, "a PUT after the DELETE", sink, allowed(core.AuditVerbCreateMetricsStream))
}

// TestGraphQLWritesRecordOneRowEach: createOtelIntegration authorizes twice
// (its own head, then Put's) and still records one row.
func TestGraphQLWritesRecordOneRowEach(t *testing.T) {
	svc, sink := auditedTest("pro")
	mutations := svc.GraphQLMutation()
	call := func(name string, args map[string]any) {
		t.Helper()
		if _, err := mutations[name].Resolve(graphql.ResolveParams{Args: args, Context: as("admin")}); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	call("createOtelIntegration", map[string]any{"ownerId": testWS, "provider": ProviderCustom, "url": "https://otel.example.com"})
	expectRows(t, "createOtelIntegration", sink, allowed(core.AuditVerbCreateMetricsStream))
	call("updateOtelIntegration", map[string]any{"ownerId": testWS, "token": "rotated"})
	expectRows(t, "updateOtelIntegration", sink, allowed(core.AuditVerbUpdateMetricsStream))
	call("deleteOtelIntegration", map[string]any{"ownerId": testWS})
	expectRows(t, "deleteOtelIntegration", sink, allowed(AuditVerbDelete))
}

// TestRefusedWritesRecordNoEvent: a write refused after authorization (a bad
// URL, the plan, a missing token) records nothing, and a caller who may not
// manage the stream leaves only the denial.
func TestRefusedWritesRecordNoEvent(t *testing.T) {
	in := Input{Provider: str(ProviderCustom), URL: str("https://otel.example.com")}
	svc, sink := auditedTest("pro")
	ctx := as("admin")
	for name, bad := range map[string]Input{
		"an http url":        {Provider: str(ProviderCustom), URL: str("http://otel.example.com")},
		"a private host":     {Provider: str(ProviderCustom), URL: str("https://private.example.com")},
		"Datadog's no token": {Provider: str(ProviderDatadog), URL: str("https://api.datadoghq.com")},
	} {
		if _, err := svc.Put(ctx, testWS, bad); err == nil {
			t.Fatalf("%s: Put succeeded", name)
		}
		expectRows(t, "a PUT with "+name, sink, nil)
	}

	hobby, hobbySink := auditedTest("hobby")
	if _, err := hobby.Put(ctx, testWS, in); err == nil {
		t.Fatal("a Hobby PUT succeeded")
	}
	expectRows(t, "a Hobby PUT", hobbySink, nil)

	if _, err := svc.Put(as("member"), testWS, in); err == nil {
		t.Fatal("a non-Admin's PUT succeeded")
	}
	expectRows(t, "a non-Admin's PUT", sink, denied(AuditVerbPut))
	if _, err := svc.Put(ctx, testWS, in); err != nil {
		t.Fatal(err)
	}
	sink.take()
	if err := svc.Delete(as("member"), testWS); err == nil {
		t.Fatal("a non-Admin's DELETE succeeded")
	}
	expectRows(t, "a non-Admin's DELETE", sink, denied(AuditVerbDelete))
}
