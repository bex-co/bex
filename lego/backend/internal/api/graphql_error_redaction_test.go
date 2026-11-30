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
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/graphql-go/graphql/gqlerrors"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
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

	out := sanitizeGraphQLErrors([]gqlerrors.FormattedError{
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
	out := sanitizeGraphQLErrors([]gqlerrors.FormattedError{
		gqlerrors.FormatError(gqlerrors.NewError(wrapped.Error(), nil, "", nil, nil, wrapped)),
	}, false)
	if out[0].Extensions["code"] != "CUSTOM_DOMAIN_IN_USE" || out[0].Message != wrapped.Error() {
		t.Fatalf("wrapped coded error = %q %v, want its message and code", out[0].Message, out[0].Extensions)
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
	out := sanitizeGraphQLErrors([]gqlerrors.FormattedError{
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
	write := sanitizeGraphQLErrors(timedOut(), true)
	if write[0].Message != writeOutcomeUnknownMessage || write[0].Extensions["code"] != core.CodeWriteOutcomeUnknown {
		t.Fatalf("mutation timeout = %q %v, want the unknown-outcome code and message", write[0].Message, write[0].Extensions)
	}
	if strings.Contains(write[0].Message, "narrow") {
		t.Fatalf("mutation timeout carries the query advice: %q", write[0].Message)
	}
	read := sanitizeGraphQLErrors(timedOut(), false)
	if read[0].Extensions["code"] != core.CodeQueryTimeout {
		t.Fatalf("query timeout = %v, want it unchanged", read[0].Extensions)
	}
	// A coded refusal inside a mutation keeps its own code.
	coded := sanitizeGraphQLErrors([]gqlerrors.FormattedError{
		gqlerrors.FormatError(gqlerrors.NewError("x", nil, "", nil, nil, core.NewConflictError("ENV_GROUP_NAME_EXISTS", "exists", nil))),
	}, true)
	if coded[0].Extensions["code"] != "ENV_GROUP_NAME_EXISTS" {
		t.Fatalf("coded refusal in a mutation = %v, want its own code", coded[0].Extensions)
	}
	// w3/158: a wrapped join-hinted FORBIDDEN refusal keeps both its code and
	// extensions.joinHint.workspaceId even when a resolver wraps it with fmt.Errorf.
	hinted := fmt.Errorf("read service: %w", core.WithJoinHint(core.ErrForbidden, "tea-org-pub"))
	hintOut := sanitizeGraphQLErrors([]gqlerrors.FormattedError{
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
		return sanitizeGraphQLErrors(r.Errors, false)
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
	srv := NewServer(&core.Base{Client: fakeClient(), Namespace: "default"}, Deps{})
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
}
