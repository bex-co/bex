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

package agentsessions

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

const providerSentence = "The model provider was unavailable (503) after 10 attempts; retry the session."

// failTurn settles a turn whose driver reported code and cause, after the
// model proxy saw the provider answer the statuses in seen.
func failTurn(t *testing.T, code, cause string, seen map[int][]int) (*Service, store.AgentSession) {
	t.Helper()
	svc, st, _, lc := fixture()
	created, err := svc.Create(caller("alice"), createInput())
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(statusReport{State: driverStateFailed, Error: providerSentence, Code: code, Cause: cause})
	lc.status = string(raw)
	st.modelFailures = map[string]map[int][]int{created.ID: seen}
	(&Completer{Store: st, Sandbox: lc}).Reconcile(context.Background())
	row := st.rows[created.ID]
	if row.Phase != PhaseFailed || row.FailureReason != providerSentence {
		t.Fatalf("row = %s %q, want failed with the driver's sentence", row.Phase, row.FailureReason)
	}
	return svc, row
}

// The sandbox writes the status file, so a model-provider code is recorded
// only when the model proxy saw the provider answer that way in the same turn.
// Otherwise the sentence stands alone.
func TestCompleterBelievesAProviderFailureOnlyWhenTheProxySawIt(t *testing.T) {
	const unavailable, limited = FailureCodeModelProviderUnavailable, FailureCodeModelRateLimited
	for name, tc := range map[string]struct {
		code, cause         string
		seen                map[int][]int
		wantCode, wantCause string
	}{
		"corroborated 503":                  {unavailable, "http_503", map[int][]int{1: {503}}, unavailable, "http_503"},
		"corroborated among others":         {unavailable, "http_503", map[int][]int{1: {503, 429, 502}}, unavailable, "http_503"},
		"corroborated 429":                  {limited, "rate_limited", map[int][]int{1: {503, 429}}, limited, "rate_limited"},
		"no status named":                   {unavailable, "", map[int][]int{1: {502, 503, 429}}, unavailable, "http_503"},
		"the proxy saw nothing":             {unavailable, "http_503", nil, "", ""},
		"the proxy saw it in another turn":  {unavailable, "http_503", map[int][]int{0: {503}, 2: {503}}, "", ""},
		"the proxy saw another 5xx":         {unavailable, "http_503", map[int][]int{1: {500}}, "", ""},
		"a 429 is not an outage":            {unavailable, "http_429", map[int][]int{1: {429}}, "", ""},
		"an outage is not a 429":            {limited, "rate_limited", map[int][]int{1: {503}}, "", ""},
		"a code only bex-api sets":          {"AGENT_MODEL_SPEND_CAP_REACHED", "http_503", map[int][]int{1: {503}}, "", ""},
		"setup needs no proxy and no cause": {FailureCodeSetupFailed, "http_503", nil, FailureCodeSetupFailed, ""},
		"a limit needs no proxy":            {FailureCodeTurnLimitReached, "turn_timeout", nil, FailureCodeTurnLimitReached, "turn_timeout"},
		"a limit bex-api does not know":     {FailureCodeTurnLimitReached, "<b>free text</b>", nil, FailureCodeTurnLimitReached, ""},
	} {
		t.Run(name, func(t *testing.T) {
			_, row := failTurn(t, tc.code, tc.cause, tc.seen)
			if row.FailureReasonCode != tc.wantCode || row.FailureCause != tc.wantCause {
				t.Fatalf("code=%q cause=%q, want %q %q", row.FailureReasonCode, row.FailureCause, tc.wantCode, tc.wantCause)
			}
		})
	}
}

// REST, GraphQL and MCP serve the same sentence, code and cause.
func TestEverySurfaceServesAProviderFailure(t *testing.T) {
	testEverySurfaceServesAFailure(t, FailureCodeModelProviderUnavailable, "http_503", map[int][]int{1: {503}})
}

// A turn that ended on a limit is told apart from any other failure, limit by
// limit (w36/040).
func TestEverySurfaceServesATurnLimit(t *testing.T) {
	for _, limit := range turnLimitCauses {
		t.Run(limit, func(t *testing.T) { testEverySurfaceServesAFailure(t, FailureCodeTurnLimitReached, limit, nil) })
	}
}

// The driver names a limit in its own list. One bex-api does not know would
// lose its cause.
func TestTurnLimitCausesMatchTheDrivers(t *testing.T) {
	source, err := os.ReadFile("../../../agent-image/driver/src/errors.ts")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(source), `TURN_LIMIT_REACHED_CODE = "`+FailureCodeTurnLimitReached+`"`) {
		t.Errorf("errors.ts does not send %s", FailureCodeTurnLimitReached)
	}
	union := regexp.MustCompile(`export type TurnLimit =([^;]+);`).FindSubmatch(source)
	if union == nil {
		t.Fatal("errors.ts has no TurnLimit type")
	}
	var driver []string
	for _, name := range regexp.MustCompile(`"(\w+)"`).FindAllSubmatch(union[1], -1) {
		driver = append(driver, string(name[1]))
	}
	if !slices.Equal(driver, turnLimitCauses) {
		t.Errorf("driver limits = %v, bex-api knows %v", driver, turnLimitCauses)
	}
}

func testEverySurfaceServesAFailure(t *testing.T, code, cause string, seen map[int][]int) {
	t.Helper()
	svc, row := failTurn(t, code, cause, seen)
	id := row.ID
	ctx := caller("alice")
	check := func(surface string, raw []byte) {
		t.Helper()
		var view struct{ FailureReason, FailureReasonCode, FailureCause string }
		if err := json.Unmarshal(raw, &view); err != nil {
			t.Fatal(err)
		}
		if view.FailureReason != providerSentence || view.FailureReasonCode != code || view.FailureCause != cause {
			t.Errorf("%s = %+v", surface, view)
		}
	}

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/agent-sessions/"+id, nil).WithContext(ctx))
	check("REST", rec.Body.Bytes())

	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()})})
	if err != nil {
		t.Fatal(err)
	}
	result := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: `{ agentSession(id: "` + id + `") { failureReason failureReasonCode failureCause } }`})
	if len(result.Errors) != 0 {
		t.Fatal(result.Errors)
	}
	raw, _ := json.Marshal(result.Data.(map[string]any)["agentSession"])
	check("GraphQL", raw)

	res, err := newMCPClient(t, ctx, svc).CallTool(ctx, &mcp.CallToolParams{Name: "get_agent_session", Arguments: map[string]any{"id": id}})
	if err != nil || res.IsError {
		t.Fatalf("MCP = %+v err=%v", res, err)
	}
	raw, _ = json.Marshal(res.StructuredContent)
	check("MCP", raw)
}
