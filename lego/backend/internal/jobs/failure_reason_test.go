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
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A failed job carries the operator's sentence on REST, GraphQL and MCP alike
// (w6/265): Render's One-Off Jobs page draws it in an Error notice. A job that
// did not fail carries none.
func TestFailedJobCarriesItsReasonOnEverySurface(t *testing.T) {
	h := newJobsHarness(t, nil, nil)
	const reason = "The command exited with status 1."
	failed := decodeJob(t, h.do(t, http.MethodPost, "/v1/services/"+jobsServiceID+"/jobs", `{"startCommand":"exit 1"}`))
	ok := decodeJob(t, h.do(t, http.MethodPost, "/v1/services/"+jobsServiceID+"/jobs", `{"startCommand":"true"}`))
	start := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	end := start.Add(time.Second)
	h.setPhase(t, failed.ID, appv1alpha1.AppJobFailed, &start, &end)
	h.setReason(t, failed.ID, "NonZeroExit", reason)
	h.setPhase(t, ok.ID, appv1alpha1.AppJobSucceeded, &start, &end)

	var rest struct {
		Reason string `json:"reason"`
	}
	rec := h.do(t, http.MethodGet, "/v1/services/"+jobsServiceID+"/jobs/"+failed.ID, "")
	if err := json.Unmarshal(rec.Body.Bytes(), &rest); err != nil || rest.Reason != reason {
		t.Fatalf("REST failed job = %s (%v)", rec.Body.String(), err)
	}
	rec = h.do(t, http.MethodGet, "/v1/services/"+jobsServiceID+"/jobs/"+ok.ID, "")
	if strings.Contains(rec.Body.String(), `"reason"`) {
		t.Fatalf("REST succeeded job = %s ", rec.Body.String())
	}

	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: h.svc.GraphQLQuery()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: t.Context(),
		RequestString: `{ job(serviceId: "` + jobsServiceID + `", jobId: "` + failed.ID + `") { reason } ok: job(serviceId: "` + jobsServiceID + `", jobId: "` + ok.ID + `") { reason } }`})
	if len(res.Errors) != 0 {
		t.Fatal(res.Errors)
	}
	data := res.Data.(map[string]any)
	if got := data["job"].(map[string]any)["reason"]; got != reason {
		t.Fatalf("GraphQL failed reason = %v", got)
	}
	if got := data["ok"].(map[string]any)["reason"]; got != "" {
		t.Fatalf("GraphQL succeeded reason = %v", got)
	}

	out, err := mcpSession(t, h.svc).CallTool(context.Background(), &mcp.CallToolParams{
		Name: "get_job", Arguments: map[string]any{"serviceId": jobsServiceID, "jobId": failed.ID},
	})
	if err != nil || out.IsError {
		t.Fatalf("MCP get_job = %v, %v", out, err)
	}
	raw, _ := json.Marshal(out.StructuredContent)
	rest.Reason = ""
	if err := json.Unmarshal(raw, &rest); err != nil || rest.Reason != reason {
		t.Fatalf("MCP failed job = %s (%v)", raw, err)
	}
	if got := h.store.jobs[failed.ID].Reason; got != reason {
		t.Fatalf("stored reason = %q", got)
	}
}

// A job whose AppJob vanished fails with a sentence, not a bare status.
func TestLostJobFailsWithAReason(t *testing.T) {
	h := newJobsHarness(t, nil, nil)
	created := decodeJob(t, h.do(t, http.MethodPost, "/v1/services/"+jobsServiceID+"/jobs", `{"startCommand":"sleep 1"}`))
	got, err := h.store.FinishMissingJob(t.Context(), created.ID)
	if err != nil || got.Status != store.JobFailed || got.Reason != store.JobLostReason {
		t.Fatalf("lost job = %+v (%v)", got, err)
	}
}
