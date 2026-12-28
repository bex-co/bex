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

package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/graphql-go/graphql/gqlerrors"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
)

// TestSanitizeGraphQLErrors proves the GraphQL surface shares core.WriteErr's
// redaction policy: an unclassified resolver error (raw pgx/k8s) is replaced
// with a generic message; classified/coded resolver errors and pure
// parse/validation errors keep their client-needed message. graphql-go wraps
// resolver errors in *gqlerrors.Error (no Unwrap), so the sanitizer must peel it.
func TestSanitizeGraphQLErrors(t *testing.T) {
	// graphql-go wraps a resolver error in *gqlerrors.Error, copying the
	// resolver's message into Message and keeping the error in OriginalError.
	wrap := func(resolverErr error) gqlerrors.FormattedError {
		return gqlerrors.FormatError(gqlerrors.NewError(resolverErr.Error(), nil, "", nil, nil, resolverErr))
	}

	leaky := errors.New(`pq: duplicate key violates constraint "x" host=10.0.0.5`)
	classified := fmt.Errorf("service %q: %w", "web", core.ErrNotFound)
	coded := core.NewPaymentRequiredError()
	// A pure parse/validation error wraps no resolver error (OriginalError nil).
	parseErr := gqlerrors.FormatError(gqlerrors.NewError("Syntax Error: unexpected }", nil, "", nil, nil, nil))

	out := sanitizeGraphQLErrors(context.Background(), []gqlerrors.FormattedError{
		wrap(leaky), wrap(classified), wrap(coded), parseErr,
	}, false)

	if out[0].Message != "internal error" || out[0].Extensions["code"] != core.CodeInternal {
		t.Errorf("unclassified resolver error = %q %v, want redacted with code %s", out[0].Message, out[0].Extensions, core.CodeInternal)
	}
	// A parse error is the caller's to fix, not an internal fault.
	if _, has := out[3].Extensions["code"]; has {
		t.Errorf("parse error gained a code: %v", out[3].Extensions)
	}
	if out[1].Message == "internal error" {
		t.Errorf("classified (not found) resolver error wrongly redacted: %q", out[1].Message)
	}
	if out[2].Message == "internal error" || out[2].Message != core.PaymentRequiredMessage {
		t.Errorf("coded resolver error message wrong: %q", out[2].Message)
	}
	if out[3].Message != "Syntax Error: unexpected }" {
		t.Errorf("parse/validation error wrongly redacted: %q", out[3].Message)
	}
}

// A CodedError a resolver wrapped keeps its code on GraphQL as it does on REST
// and MCP (w5/m118): graphql-go reads extensions off the returned error only.
func TestSanitizeGraphQLErrorsKeepsAWrappedCode(t *testing.T) {
	coded := core.NewConflictError("CUSTOM_DOMAIN_IN_USE", "this domain already exists on another site", nil)
	wrapped := fmt.Errorf("%w: %q", coded, "shop.example.com")
	out := sanitizeGraphQLErrors(context.Background(), []gqlerrors.FormattedError{
		gqlerrors.FormatError(gqlerrors.NewError(wrapped.Error(), nil, "", nil, nil, wrapped)),
	}, false)
	if out[0].Extensions["code"] != "CUSTOM_DOMAIN_IN_USE" || out[0].Message != wrapped.Error() {
		t.Fatalf("wrapped coded error = %q %v, want its message and code", out[0].Message, out[0].Extensions)
	}
}

// Every coded GraphQL error names its code under errorCode as well as code
// (w2/087): Render's dashboard reads a refusal's code only from
// extensions.errorCode, and bex's dashboard reads code. That holds for a
// resolver's coded refusal (wrapped or not), the errors bex-api writes for an
// internal failure, a timed-out read or write and an operation that never
// started, and the 429s its middlewares write, where Render's spelling of
// the rate-limit code is rate_limited.
func TestEveryCodedGraphQLErrorNamesItsErrorCode(t *testing.T) {
	wrap := func(resolverErr error) gqlerrors.FormattedError {
		return gqlerrors.FormatError(gqlerrors.NewError(resolverErr.Error(), nil, "", nil, nil, resolverErr))
	}
	coded := core.NewBadRequestError("too_many_resources", "too many resources", nil)
	sanitized := func(mutation bool, errs ...gqlerrors.FormattedError) []gqlerrors.FormattedError {
		return sanitizeGraphQLErrors(context.Background(), errs, mutation)
	}
	read := sanitized(false,
		wrap(coded),
		wrap(fmt.Errorf("read: %w", coded)),
		wrap(errors.New("pq: connection refused")),
		wrap(fmt.Errorf("query logs: %w", context.DeadlineExceeded)),
	)
	write := sanitized(true, wrap(fmt.Errorf("set members: %w", context.DeadlineExceeded)))
	notStarted := graphqlErrorResult(errOperationNotStarted).Errors
	for _, c := range []struct {
		name string
		ext  map[string]any
		want string
	}{
		{"a coded refusal", read[0].Extensions, "too_many_resources"},
		{"a wrapped coded refusal", read[1].Extensions, "too_many_resources"},
		{"an internal failure", read[2].Extensions, core.CodeInternal},
		{"a timed-out read", read[3].Extensions, core.CodeQueryTimeout},
		{"a timed-out write", write[0].Extensions, core.CodeWriteOutcomeUnknown},
		{"an operation that never started", notStarted[0].Extensions, core.CodeOperationNotStarted},
	} {
		if c.ext["code"] != c.want || c.ext["errorCode"] != c.want {
			t.Errorf("%s: extensions = %v, want code and errorCode %s", c.name, c.ext, c.want)
		}
	}

	gql := httptest.NewRequest(http.MethodPost, "/graphql", nil)
	for _, c := range []struct {
		name            string
		write           func(http.ResponseWriter, *http.Request)
		code, errorCode string
	}{
		{"the rate limiter's 429", func(w http.ResponseWriter, r *http.Request) { writeTooManyRequests(w, r, 2) }, "RATE_LIMITED", "rate_limited"},
		{"authentication admission's 429", writeAuthOverloaded, "AUTH_OVERLOADED", "AUTH_OVERLOADED"},
	} {
		rec := httptest.NewRecorder()
		c.write(rec, gql)
		var body struct {
			Errors []struct {
				Extensions map[string]any `json:"extensions"`
			} `json:"errors"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || len(body.Errors) != 1 {
			t.Fatalf("%s = %s (%v)", c.name, rec.Body, err)
		}
		if ext := body.Errors[0].Extensions; ext["code"] != c.code || ext["errorCode"] != c.errorCode {
			t.Errorf("%s: extensions = %v, want code %s and errorCode %s", c.name, ext, c.code, c.errorCode)
		}
	}
}

// TestGraphQLExecutionBudgetFitsInsideTheWriteDeadline pins w4/m140's fix: with
// the two equal, a resolver that ran to the deadline lost its connection before
// the error could be written, and the edge answered with a CORS-less 502.
func TestGraphQLExecutionBudgetFitsInsideTheWriteDeadline(t *testing.T) {
	if margin := HTTPWriteTimeout - gqlExecTimeout; margin < 3*time.Second {
		t.Fatalf("gqlExecTimeout %v leaves only %v under WriteTimeout %v", gqlExecTimeout, margin, HTTPWriteTimeout)
	}
}

// A resolver whose upstream call hit the execution deadline (here as the
// *url.Error net/http returns) reads as a named, retry-free QUERY_TIMEOUT, not
// a redacted "internal error" (w4/m140).
func TestSanitizeGraphQLErrorsNamesAQueryTimeout(t *testing.T) {
	upstream := &url.Error{Op: "Get", URL: "http://loki/loki/api/v1/query_range", Err: context.DeadlineExceeded}
	out := sanitizeGraphQLErrors(context.Background(), []gqlerrors.FormattedError{
		gqlerrors.FormatError(gqlerrors.NewError(upstream.Error(), nil, "", nil, nil, fmt.Errorf("query logs: %w", upstream))),
	}, false)
	if out[0].Message != queryTimeoutMessage {
		t.Fatalf("message = %q, want the timeout guidance", out[0].Message)
	}
	if out[0].Extensions["code"] != core.CodeQueryTimeout {
		t.Fatalf("extensions = %v, want code %s", out[0].Extensions, core.CodeQueryTimeout)
	}
}

// w4/m206: a mutation that hits the same deadline is not a query to narrow. It
// is not rolled back and may still be finishing, so it reads as an unknown
// write outcome with advice to look before writing again.
func TestSanitizeGraphQLErrorsNamesATimedOutWriteAsOutcomeUnknown(t *testing.T) {
	timedOut := func() []gqlerrors.FormattedError {
		return []gqlerrors.FormattedError{
			gqlerrors.FormatError(gqlerrors.NewError("deadline", nil, "", nil, nil, fmt.Errorf("set members: %w", context.DeadlineExceeded))),
		}
	}
	write := sanitizeGraphQLErrors(context.Background(), timedOut(), true)
	if write[0].Message != writeOutcomeUnknownMessage || write[0].Extensions["code"] != core.CodeWriteOutcomeUnknown {
		t.Fatalf("mutation timeout = %q %v, want the unknown-outcome code and message", write[0].Message, write[0].Extensions)
	}
	if strings.Contains(write[0].Message, "narrow") {
		t.Fatalf("mutation timeout carries the query advice: %q", write[0].Message)
	}
	read := sanitizeGraphQLErrors(context.Background(), timedOut(), false)
	if read[0].Extensions["code"] != core.CodeQueryTimeout {
		t.Fatalf("query timeout = %v, want it unchanged", read[0].Extensions)
	}
	// A coded refusal inside a mutation keeps its own code.
	coded := sanitizeGraphQLErrors(context.Background(), []gqlerrors.FormattedError{
		gqlerrors.FormatError(gqlerrors.NewError("x", nil, "", nil, nil, core.NewConflictError("ENV_GROUP_NAME_EXISTS", "exists", nil))),
	}, true)
	if coded[0].Extensions["code"] != "ENV_GROUP_NAME_EXISTS" {
		t.Fatalf("coded refusal in a mutation = %v, want its own code", coded[0].Extensions)
	}
	// w3/158: a wrapped join-hinted FORBIDDEN refusal keeps both its code and
	// extensions.joinHint.workspaceId even when a resolver wraps it with fmt.Errorf.
	hinted := fmt.Errorf("read service: %w", core.WithJoinHint(core.ErrForbidden, "tea-org-pub"))
	hintOut := sanitizeGraphQLErrors(context.Background(), []gqlerrors.FormattedError{
		gqlerrors.FormatError(gqlerrors.NewError(hinted.Error(), nil, "", nil, nil, hinted)),
	}, false)
	hint, _ := hintOut[0].Extensions["joinHint"].(map[string]any)
	if hintOut[0].Extensions["code"] != "FORBIDDEN" || hint["workspaceId"] != "tea-org-pub" {
		t.Fatalf("wrapped joinHint extensions = %#v, want code=FORBIDDEN + joinHint.workspaceId=tea-org-pub", hintOut[0].Extensions)
	}
}

// TestOperationSelectionErrorsAreRequestErrors is w4/484, against the real
// executor: an operationName that selects no single operation keeps graphql-go's
// message instead of being redacted to INTERNAL, while a resolver failure is
// still redacted.
func TestOperationSelectionErrorsAreRequestErrors(t *testing.T) {
	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{
		Name: "Query",
		Fields: graphql.Fields{
			"ok":   &graphql.Field{Type: graphql.String, Resolve: func(graphql.ResolveParams) (any, error) { return "x", nil }},
			"boom": &graphql.Field{Type: graphql.String, Resolve: func(graphql.ResolveParams) (any, error) { return nil, errors.New("pq: secret") }},
		},
	})})
	if err != nil {
		t.Fatal(err)
	}
	run := func(query, op string) []gqlerrors.FormattedError {
		r := graphql.Do(graphql.Params{Schema: schema, RequestString: query, OperationName: op})
		return sanitizeGraphQLErrors(context.Background(), r.Errors, false)
	}
	two := `query A { ok } query B { ok }`
	for _, tc := range []struct{ query, op, want string }{
		{two, "", "Must provide operation name"},
		{two, "Nope", "Unknown operation named"},
		{`query A { ok }`, "Nope", "Unknown operation named"},
	} {
		errs := run(tc.query, tc.op)
		if len(errs) != 1 || !strings.Contains(errs[0].Message, tc.want) || errs[0].Extensions["code"] == core.CodeInternal {
			t.Errorf("op %q = %+v, want message containing %q", tc.op, errs, tc.want)
		}
	}
	if errs := run(two, "A"); len(errs) != 0 {
		t.Errorf("named operation in a multi-operation document: %+v", errs)
	}
	if errs := run(`{ boom }`, ""); len(errs) != 1 || errs[0].Message != "internal error" {
		t.Errorf("resolver failure = %+v, want redacted", errs)
	}
}

// w37/055: a request whose caller hung up mid-resolve was logged as
// "bex-api graphql: internal error: context canceled", 35 times in 40 hours on
// production. It is answered as a timeout is, unlogged, and counted under the
// canceled outcome. A real failure is still logged after the caller is gone,
// and so is a cancellation a resolver made itself while its caller waits.
func TestGraphQLLogsNoErrorForARequestItsCallerAbandoned(t *testing.T) {
	var hangUp context.CancelFunc
	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{
		Name: "Query",
		Fields: graphql.Fields{
			"slow": &graphql.Field{Type: graphql.String, Resolve: func(p graphql.ResolveParams) (any, error) {
				hangUp()
				<-p.Context.Done()
				return nil, fmt.Errorf("read: %w", p.Context.Err())
			}},
		},
	})})
	if err != nil {
		t.Fatal(err)
	}
	logged := captureLog(t)
	for _, mutation := range []bool{false, true} {
		ctx, cancel := context.WithCancel(context.Background())
		hangUp = cancel
		// graphql-go answers ctx.Err() itself when the context ends first, and
		// the resolver's wrapped error otherwise: either is the caller's.
		r := graphql.Do(graphql.Params{Schema: schema, RequestString: `{ slow }`, Context: ctx})
		errs := sanitizeGraphQLErrors(ctx, r.Errors, mutation)
		want, code := queryTimeoutMessage, core.CodeQueryTimeout
		if mutation {
			want, code = writeOutcomeUnknownMessage, core.CodeWriteOutcomeUnknown
		}
		if len(errs) != 1 || errs[0].Message != want || errs[0].Extensions["code"] != code {
			t.Errorf("abandoned (mutation %v) = %+v, want %q with code %s", mutation, errs, want, code)
		}
		if got := graphqlResultOutcome(ctx, errs); got != gqlOutcomeCanceled {
			t.Errorf("abandoned (mutation %v) outcome = %q, want %q", mutation, got, gqlOutcomeCanceled)
		}
	}
	if logged.Len() != 0 {
		t.Errorf("an abandoned request logged:\n%s", logged)
	}

	wrap := func(resolverErr error) []gqlerrors.FormattedError {
		return []gqlerrors.FormattedError{gqlerrors.FormatError(gqlerrors.NewError(resolverErr.Error(), nil, "", nil, nil, resolverErr))}
	}
	gone, cancel := context.WithCancel(context.Background())
	cancel()
	for _, c := range []struct {
		name, line string
		ctx        context.Context
		err        error
	}{
		{"a real failure after the caller hung up", "pq: connection refused", gone, errors.New("pq: connection refused")},
		{"a resolver's own cancellation", "read: context canceled", context.Background(), fmt.Errorf("read: %w", context.Canceled)},
	} {
		logged.Reset()
		errs := sanitizeGraphQLErrors(c.ctx, wrap(c.err), false)
		if errs[0].Extensions["code"] != core.CodeInternal || !strings.Contains(logged.String(), "bex-api graphql: internal error: "+c.line) {
			t.Errorf("%s = %+v, logged %q; want an internal error, logged", c.name, errs, logged)
		}
		if got := graphqlResultOutcome(c.ctx, errs); got != gqlOutcomeInternal {
			t.Errorf("%s outcome = %q, want %q", c.name, got, gqlOutcomeInternal)
		}
	}
}

// An invalid AgentEnvironmentInput never echoes the write-only model key:
// graphql-go's variable coercion and argument literal errors print the
// offending value, so the sanitizer keeps only the name and the reasons.
func TestGraphQLValueErrorsNeverEchoTheModelKey(t *testing.T) {
	const secret = "sk-ant-api03-NEVER-ECHOED"
	srv := NewServer(&core.Base{Client: fakeClient(), Namespace: "default"}, Deps{})
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	srv.schema = schema
	mutation := `mutation($input: AgentEnvironmentInput!) { updateAgentEnvironment(ownerId: "tea-a", input: $input) { modelKeySet } }`
	for name, tc := range map[string]struct {
		query  string
		input  any
		reason string
	}{
		"unknown field":      {mutation, map[string]any{"modelApiKey": secret, "bogus": 1}, `In field "bogus": Unknown field.`},
		"key in wrong field": {mutation, map[string]any{"agentModelMonthlySpendCapUsd": secret}, `In field "agentModelMonthlySpendCapUsd": Expected type "Float".`},
		"multi-line value":   {mutation, map[string]any{"agentModelMonthlySpendCapUsd": secret + "\nIn field \"x\": " + secret}, `Expected type "Float".`},
		"not an object":      {mutation, secret, `Expected "AgentEnvironmentInput", found not an object.`},
		"inline literal": {`mutation { updateAgentEnvironment(ownerId: "tea-a", input: {modelApiKey: "` + secret + `", clearModelApiKey: "` + secret + `"}) { modelKeySet } }`,
			nil, `In field "clearModelApiKey": Expected type "Boolean".`},
	} {
		body := graphqlRequestBody{Query: tc.query}
		if tc.input != nil {
			body.Variables = map[string]any{"input": tc.input}
		}
		_, _, _, result := srv.executeGraphQL(context.Background(), body, &gqlBudget{})
		if len(result.Errors) == 0 {
			t.Errorf("%s: no error", name)
			continue
		}
		msg := result.Errors[0].Message
		if strings.Contains(fmt.Sprint(result.Errors), "NEVER-ECHOED") {
			t.Errorf("%s: the error echoes the key: %q", name, msg)
		}
		if !strings.Contains(msg, "input") || !strings.Contains(msg, tc.reason) {
			t.Errorf("%s: message %q lost the name or the reason %q", name, msg, tc.reason)
		}
	}
}

// MCP's input schema check echoes a mistyped argument's value; the server
// keeps the path and the expectation but never the value (a model key put in
// the wrong field), while the redaction leaves other tool errors alone.
func TestMCPArgumentErrorsNeverEchoTheValue(t *testing.T) {
	const secret = "sk-ant-api03-NEVER-ECHOED"
	srv := NewServer(&core.Base{Client: fakeClient(), Namespace: "default"}, Deps{SandboxClient: &sandbox.Client{}})
	cs := mcpSessionAs(t, srv, "alice")
	for name, args := range map[string]map[string]any{
		"wrong type":  {"agentModelMonthlySpendCapUsd": secret},
		"key as bool": {"clearModelApiKey": secret + "\nhas type \"x\", want y"},
		"non-string":  {"modelApiKey": []any{secret}},
	} {
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "update_agent_environment", Arguments: args})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		out, _ := json.Marshal(res.Content)
		if !res.IsError || strings.Contains(string(out), "NEVER-ECHOED") || !strings.Contains(string(out), "has type") {
			t.Errorf("%s: result = %s", name, out)
		}
	}
	if got := redactArgumentValue("AGENT_ENVIRONMENT_TIER_INVALID: networkTier must be registries"); got != "AGENT_ENVIRONMENT_TIER_INVALID: networkTier must be registries" {
		t.Errorf("a non-validation error was rewritten: %q", got)
	}
	if got := redactArgumentValue(`validating "arguments": validating root: validating /properties/x: pattern: "` + secret + `" does not match regular expression "^a$"`); strings.Contains(got, "NEVER") || !strings.Contains(got, "/properties/x: pattern:") {
		t.Errorf("pattern refusal = %q", got)
	}

	// Post-schema json.Unmarshal errors (e.g. *time.Time fields and integer
	// overflow) must also redact caller values, adjacent JSON payload bytes,
	// and internal Go package/struct/type names (w34-routine/053).
	const siblingSecret = "SIBLING-SECRET-XYZ"
	for _, tc := range []struct {
		name      string
		tool      string
		args      map[string]any
		wantField string
		forbid    []string
	}{
		{
			name: "create_sandbox_snapshot secret in expiresAt",
			tool: "create_sandbox_snapshot",
			args: map[string]any{
				"sandboxId": "sbx-00000000000000000000",
				"kind":      "filesystem",
				"expiresAt": secret,
			},
			wantField: "expiresAt",
			forbid:    []string{"NEVER-ECHOED", "Go struct field", "createSnapshotArgs", "time.Time"},
		},
		{
			name: "create_sandbox_snapshot short bad expiresAt with sibling secret",
			tool: "create_sandbox_snapshot",
			args: map[string]any{
				"sandboxId": "sbx-00000000000000000000",
				"name":      siblingSecret,
				"expiresAt": "bad",
			},
			wantField: "expiresAt",
			forbid:    []string{siblingSecret, `"name"`, "Go struct field", "createSnapshotArgs"},
		},
		{
			name: "create_agent_automation secret in runAt",
			tool: "create_agent_automation",
			args: map[string]any{
				"name": "qa-test",
				"triggers": []any{map[string]any{
					"type": "schedule",
					"schedule": map[string]any{
						"frequency": "once",
						"timezone":  "UTC",
						"runAt":     secret,
					},
				}},
				"template": map[string]any{
					"task":        "hi",
					"agentConfig": map[string]any{"agent": "codex"},
				},
			},
			wantField: "runAt",
			forbid:    []string{"NEVER-ECHOED", "Go struct field", "AutomationSchedule", "createAutomationArgs"},
		},
		{
			name: "create_agent_automation secret in endsAt",
			tool: "create_agent_automation",
			args: map[string]any{
				"name": "qa-test",
				"triggers": []any{map[string]any{
					"type": "schedule",
					"schedule": map[string]any{
						"frequency": "day",
						"at":        "09:00",
						"timezone":  "UTC",
						"endsAt":    secret,
					},
				}},
				"template": map[string]any{
					"task":        "hi",
					"agentConfig": map[string]any{"agent": "codex"},
				},
			},
			wantField: "endsAt",
			forbid:    []string{"NEVER-ECHOED", "Go struct field", "AutomationSchedule", "createAutomationArgs"},
		},
		{
			name: "update_agent_automation secret in runAt",
			tool: "update_agent_automation",
			args: map[string]any{
				"automation": "aut-00000000000000000000",
				"triggers": []any{map[string]any{
					"type": "schedule",
					"schedule": map[string]any{
						"frequency": "once",
						"timezone":  "UTC",
						"runAt":     secret,
					},
				}},
			},
			wantField: "runAt",
			forbid:    []string{"NEVER-ECHOED", "Go struct field", "updateAutomationArgs"},
		},
		{
			name: "list_build_source_builds integer overflow with sibling secret",
			tool: "list_build_source_builds",
			args: map[string]any{
				"buildSourceId": "bds-" + siblingSecret,
				"limit":         json.Number("99999999999999999999"),
			},
			wantField: "limit",
			forbid:    []string{siblingSecret, "buildSourceId", "99999999999999999999", "100000000000000000000", "Go struct field", "listBuildsArgs"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tc.tool, Arguments: tc.args})
			if err != nil {
				t.Fatalf("CallTool(%s): %v", tc.tool, err)
			}
			out, _ := json.Marshal(res.Content)
			text := string(out)
			if !res.IsError {
				t.Fatalf("expected IsError=true, got %s", text)
			}
			wantMsg := fmt.Sprintf(`invalid argument %q: invalid value`, tc.wantField)
			if !strings.Contains(mcpText(res), wantMsg) {
				t.Errorf("error text = %q, want %q", mcpText(res), wantMsg)
			}
			for _, bad := range tc.forbid {
				if strings.Contains(text, bad) {
					t.Errorf("error leaked %q: %s", bad, text)
				}
			}
		})
	}
}

func TestRedactArgumentValueJSONUnmarshal(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   string
		want string
	}{
		{
			name: "segmentio struct time field",
			in:   `json: cannot unmarshal "\"sk_live_SECRET..." into Go struct field sandbox.createSnapshotArgs.expiresAt of type time.Time`,
			want: `invalid argument "expiresAt": invalid value`,
		},
		{
			name: "segmentio nested slice and struct",
			in:   `json: cannot unmarshal "\"sk_live_SECRET..." into Go struct field agentsessions.createAutomationArgs[]agentsessions.AutomationTriggeragentsessions.AutomationTriggeragentsessions.AutomationSchedule.triggers.0.schedule.runAt of type time.Time`,
			want: `invalid argument "runAt": invalid value`,
		},
		{
			name: "segmentio integer overflow with adjacent bytes",
			in:   `json: cannot unmarshal number 100000000000000000000,"serviceId... overflows into Go struct field deploys.listDeploysArgs.limit of type int`,
			want: `invalid argument "limit": invalid value`,
		},
		{
			name: "segmentio primitive slice element strips trailing index",
			in:   `json: cannot unmarshal number 100000000000000000000... overflows into Go struct field apps.updateArgs[]int.ports.0 of type int`,
			want: `invalid argument "ports": invalid value`,
		},
		{
			name: "stdlib struct field without package",
			in:   `json: cannot unmarshal number into Go struct field wire.agentModelMonthlySpendCapUsd of type float64`,
			want: `invalid argument "agentModelMonthlySpendCapUsd": invalid value`,
		},
		{
			name: "map key path never echoes caller key",
			in:   `json: cannot unmarshal number 100000000000000000000 overflows into Go struct field pkg.argsmap[string]int{}.env.sk_live_SECRET of type int`,
			want: `invalid arguments`,
		},
		{
			name: "spoofed Go struct field inside caller value",
			in:   `json: cannot unmarshal " into Go struct field fake.sk_live_SECRET of type x" into Go value of type map[string]interface {}`,
			want: `invalid arguments`,
		},
		{
			name: "empty struct field never leaks struct name",
			in:   `json: cannot unmarshal "bad" into Go struct field pkg.MyStruct. of type int`,
			want: `invalid arguments`,
		},
		{
			name: "pre-schema unmarshaling arguments error",
			in:   `validating "arguments": unmarshaling arguments: json: cannot unmarshal "[\"sk_live_SECRET\"]" into Go value of type map[string]interface {}`,
			want: `invalid arguments`,
		},
		{
			name: "unmarshaling quoted arguments prefix",
			in:   `unmarshaling "arguments": json: invalid character 's' looking for beginning of value: sk_live_SECRET`,
			want: `invalid arguments`,
		},
		{
			name: "syntax error with raw prefix",
			in:   `json: invalid character 's' looking for beginning of value: sk_live_SECRET`,
			want: `invalid arguments`,
		},
		{
			name: "unknown field with caller key",
			in:   `json: unknown field "sk_live_SECRET" in agentConfig`,
			want: `invalid arguments`,
		},
		{
			name: "nesting depth exceeded",
			in:   `json: exceeded maximum nesting depth of 1000`,
			want: `invalid arguments`,
		},
		{
			name: "domain error untouched",
			in:   `SANDBOX_SNAPSHOT_INVALID: expiresAt must be an RFC 3339 time`,
			want: `SANDBOX_SNAPSHOT_INVALID: expiresAt must be an RFC 3339 time`,
		},
		{
			name: "domain error containing json substring untouched",
			in:   `bad request: invalid json: expected object`,
			want: `bad request: invalid json: expected object`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := redactArgumentValue(tc.in); got != tc.want {
				t.Errorf("redactArgumentValue(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
