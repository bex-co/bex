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

package mcputil_test

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/mcputil"
)

type args struct{}

// seam is mcputil.AddTool, with no checks, in mcp.AddTool's shape.
func seam(s *mcp.Server, t *mcp.Tool, h mcp.ToolHandlerFor[args, any]) { mcputil.AddTool(s, t, h) }

// callTool registers one tool whose handler returns handlerErr, drives a real
// in-memory client/server pair through tools/call, and returns the text the
// agent sees. Going through the SDK (rather than calling the handler directly)
// is the point: the SDK converts a handler error into a result BEFORE any
// middleware runs, which is why the wrap has to happen at registration.
func callTool(t *testing.T, register func(*mcp.Server, *mcp.Tool, mcp.ToolHandlerFor[args, any]), handlerErr error) string {
	t.Helper()
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0.0.1"}, nil)
	register(srv, &mcp.Tool{Name: "failing_tool", Description: "always fails"}, func(context.Context, *mcp.CallToolRequest, args) (*mcp.CallToolResult, any, error) {
		return nil, nil, handlerErr
	})

	ct, st := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(t.Context(), st, nil); err != nil {
		t.Fatalf("server connect: %v", err)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "0.0.1"}, nil)
	session, err := client.Connect(t.Context(), ct, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	defer func() { _ = session.Close() }()

	res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "failing_tool"})
	if err != nil {
		t.Fatalf("call tool: %v", err)
	}
	if !res.IsError {
		t.Fatal("expected an error result")
	}
	var sb strings.Builder
	for _, c := range res.Content {
		if text, ok := c.(*mcp.TextContent); ok {
			sb.WriteString(text.Text)
		}
	}
	return sb.String()
}

// TestAddToolCarriesTheCodeAgentsParse is the regression for the gap this
// milestone closed: 130 of 175 tools returned a bare message, so an agent could
// not tell a payment failure from any other refusal even though REST returns
// the code in `params` and GraphQL in `extensions`.
func TestAddToolCarriesTheCodeAgentsParse(t *testing.T) {
	coded := core.NewBadRequestError("PAYMENT_REQUIRED", "a payment method is required", map[string]any{"plan": "starter"})

	got := callTool(t, seam, coded)
	if !strings.Contains(got, "PAYMENT_REQUIRED") {
		t.Fatalf("tool error %q dropped the machine-readable code", got)
	}

	// Pinning the raw SDK registration documents exactly what the seam adds. If
	// this ever fails, the SDK started carrying the code itself and the seam can
	// be retired.
	raw := callTool(t, mcp.AddTool[args, any], coded) //nolint:forbidigo // the premise under test
	if strings.Contains(raw, "PAYMENT_REQUIRED") {
		t.Fatal("raw mcp.AddTool now carries the code by itself; the seam can be retired")
	}
}

// TestAddToolRedactsUnclassifiedErrors verifies the wrap does not decorate an
// unclassified error with a bogus code AND, per the security-audit run-1 parity
// fix, redacts its raw text (which could carry pgx/Kubernetes internals) to a
// generic message — matching WriteErr (REST) and the GraphQL sanitizer.
func TestAddToolRedactsUnclassifiedErrors(t *testing.T) {
	got := callTool(t, seam, errors.New(`pq: constraint "x" host=10.0.0.5`))
	if got != "internal error" {
		t.Fatalf("unclassified error surfaced as %q, want %q", got, "internal error")
	}
}

// TestAddToolRecoversHandlerPanic pins the transport-boundary panic isolation
// the seam adds. The MCP SDK runs a tool handler with no recover of its own, so
// a handler panic would otherwise crash the whole bex-api process — a crash loop
// any authenticated MCP client could trigger — rather than fail the single call
// the way REST (net/http) and GraphQL (graphql-go) already do. A panicking
// handler must surface as the redacted generic "internal error" (its raw text
// never leaking), and the process must stay up to serve the next call.
func TestAddToolRecoversHandlerPanic(t *testing.T) {
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0.0.1"}, nil)
	mcputil.AddTool(srv, &mcp.Tool{Name: "panicking_tool", Description: "always panics"},
		func(context.Context, *mcp.CallToolRequest, args) (*mcp.CallToolResult, any, error) {
			panic(`boom: pq: constraint "x" host=10.0.0.5`)
		})

	ct, st := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(t.Context(), st, nil); err != nil {
		t.Fatalf("server connect: %v", err)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "0.0.1"}, nil)
	session, err := client.Connect(t.Context(), ct, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	defer func() { _ = session.Close() }()

	res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "panicking_tool"})
	if err != nil {
		t.Fatalf("call tool: %v", err)
	}
	if !res.IsError {
		t.Fatal("expected an error result from a panicking handler")
	}
	var sb strings.Builder
	for _, c := range res.Content {
		if text, ok := c.(*mcp.TextContent); ok {
			sb.WriteString(text.Text)
		}
	}
	if got := sb.String(); got != "internal error" {
		t.Fatalf("panic surfaced as %q, want redacted %q", got, "internal error")
	}
}

// TestAddToolDoesNotDoubleWrap protects the six adapters that already called
// core.MCPError themselves: their output must stay byte-identical rather than
// becoming "CODE: CODE: msg".
func TestAddToolDoesNotDoubleWrap(t *testing.T) {
	coded := core.NewBadRequestError("PLAN_LIMIT", "at the plan's limit", nil)

	viaSeam := callTool(t, seam, coded)
	alreadyWrapped := callTool(t, seam, core.MCPError(coded))
	if viaSeam != alreadyWrapped {
		t.Fatalf("handler-wrapped error differs from seam-wrapped: %q vs %q", alreadyWrapped, viaSeam)
	}
	if strings.Count(alreadyWrapped, "PLAN_LIMIT") != 1 {
		t.Fatalf("code appears more than once: %q", alreadyWrapped)
	}
}

// w5/m286: every tool call runs under core.MCPCallBudget, over stdio too, and a
// call that runs out of it answers REQUEST_TIMEOUT.
func TestAddToolBoundsTheCallWithTheMCPCallBudget(t *testing.T) {
	var left time.Duration
	got := callTool(t, func(s *mcp.Server, tool *mcp.Tool, _ mcp.ToolHandlerFor[args, any]) {
		mcputil.AddTool(s, tool, func(ctx context.Context, _ *mcp.CallToolRequest, _ args) (*mcp.CallToolResult, any, error) {
			ends, _ := ctx.Deadline()
			left = time.Until(ends)
			return nil, nil, context.DeadlineExceeded
		})
	}, nil)
	if left <= core.MCPCallBudget-5*time.Second || left > core.MCPCallBudget {
		t.Errorf("the tool handler has %s, want core.MCPCallBudget %s", left, core.MCPCallBudget)
	}
	if !strings.HasPrefix(got, core.RequestTimeoutCode+": ") {
		t.Fatalf("timed-out tool answered %q, want REQUEST_TIMEOUT", got)
	}
}

func TestDefaultAnnotations(t *testing.T) {
	cases := []struct {
		name        string
		readOnly    bool
		destructive bool
		idempotent  bool
		openWorld   bool
	}{
		{"get_service", true, false, true, false},
		{"list_services", true, false, true, false},
		{"query_render_postgres", true, false, true, false},
		{"describe_plan", true, false, true, false},
		{"search_logs", true, false, true, false},
		{"preview_blueprint", true, false, true, false},
		{"estimate_cost", true, false, true, false},
		{"validate_bex_yml", true, false, true, false},
		{"create_web_service", false, false, false, true},
		{"add_custom_domain", false, false, false, true},
		{"generate_token", false, false, false, true},
		{"clone_env_group", false, false, false, true},
		{"import_sandbox_image", false, false, false, true},
		{"invite_workspace_member", false, false, false, true},
		{"spawn_sandbox", false, false, false, true},
		{"resume_service", false, false, true, true},
		{"delete_service", false, true, false, true},
		{"update_service", false, true, false, true},
		{"trigger_deploy", false, true, false, true},
		{"suspend_service", false, true, false, true},
	}

	for _, tc := range cases {
		ann := mcputil.DefaultAnnotations(tc.name)
		if ann == nil {
			t.Fatalf("DefaultAnnotations(%q) = nil", tc.name)
		}
		if ann.DestructiveHint == nil || ann.OpenWorldHint == nil {
			t.Fatalf("DefaultAnnotations(%q) returned nil pointer hints: %+v", tc.name, ann)
		}
		if ann.ReadOnlyHint != tc.readOnly || *ann.DestructiveHint != tc.destructive ||
			ann.IdempotentHint != tc.idempotent || *ann.OpenWorldHint != tc.openWorld {
			t.Errorf("DefaultAnnotations(%q) = {readOnly:%v destructive:%v idempotent:%v openWorld:%v}, want {readOnly:%v destructive:%v idempotent:%v openWorld:%v}",
				tc.name, ann.ReadOnlyHint, *ann.DestructiveHint, ann.IdempotentHint, *ann.OpenWorldHint,
				tc.readOnly, tc.destructive, tc.idempotent, tc.openWorld)
		}
	}
}

func TestAnnotationConstructors(t *testing.T) {
	ro := mcputil.ReadOnlyAnnotations()
	if !ro.ReadOnlyHint || !ro.IdempotentHint || ro.DestructiveHint == nil || *ro.DestructiveHint || ro.OpenWorldHint == nil || *ro.OpenWorldHint {
		t.Errorf("ReadOnlyAnnotations() = %+v", ro)
	}
	nd := mcputil.NonDestructiveAnnotations(true, false)
	if nd.ReadOnlyHint || !nd.IdempotentHint || nd.DestructiveHint == nil || *nd.DestructiveHint || nd.OpenWorldHint == nil || *nd.OpenWorldHint {
		t.Errorf("NonDestructiveAnnotations(true, false) = %+v", nd)
	}
	d := mcputil.DestructiveAnnotations(true)
	if d.ReadOnlyHint || !d.IdempotentHint || d.DestructiveHint == nil || !*d.DestructiveHint || d.OpenWorldHint == nil || !*d.OpenWorldHint {
		t.Errorf("DestructiveAnnotations(true) = %+v", d)
	}
}

func TestNumberOrString(t *testing.T) {
	const maxSafeJSONInt = float64(1<<53 - 1)

	validCases := []struct {
		name string
		in   any
		want string
	}{
		{name: "nil", in: nil, want: ""},
		{name: "zero", in: float64(0), want: "0"},
		{name: "negative zero", in: math.Copysign(0, -1), want: "0"},
		{name: "positive integer", in: float64(16), want: "16"},
		{name: "negative integer", in: float64(-1), want: "-1"},
		{name: "max safe json int", in: maxSafeJSONInt, want: "9007199254740991"},
		{name: "min safe json int", in: -maxSafeJSONInt, want: "-9007199254740991"},
		{name: "string", in: "16", want: "16"},
	}
	for _, tc := range validCases {
		t.Run("valid/"+tc.name, func(t *testing.T) {
			got, err := mcputil.NumberOrString("version", tc.in)
			if err != nil || got != tc.want {
				t.Fatalf("NumberOrString(%v) => (%q, %v), want (%q, nil)", tc.in, got, err, tc.want)
			}
		})
	}

	invalidCases := []struct {
		name     string
		in       any
		wantText string
	}{
		{name: "empty string", in: "", wantText: "version cannot be empty"},
		{name: "fractional positive", in: 16.5, wantText: "version must be a whole number"},
		{name: "fractional negative", in: -0.5, wantText: "version must be a whole number"},
		{name: "NaN", in: math.NaN(), wantText: "version must be a whole number"},
		{name: "+Inf", in: math.Inf(1), wantText: "version must be a whole number"},
		{name: "-Inf", in: math.Inf(-1), wantText: "version must be a whole number"},
		{name: "1e30", in: 1e30, wantText: "version is out of range"},
		{name: "-1e30", in: -1e30, wantText: "version is out of range"},
		{name: "1e20", in: 1e20, wantText: "version is out of range"},
		{name: "float64(MaxInt64)", in: float64(math.MaxInt64), wantText: "version is out of range"},
		{name: "float64(MinInt64)", in: float64(math.MinInt64), wantText: "version is out of range"},
		{name: "above max safe json int", in: float64(1 << 53), wantText: "version is out of range"},
		{name: "below min safe json int", in: -float64(1 << 53), wantText: "version is out of range"},
		{name: "bool", in: true, wantText: "version must be a number"},
	}
	for _, tc := range invalidCases {
		t.Run("invalid/"+tc.name, func(t *testing.T) {
			got, err := mcputil.NumberOrString("version", tc.in)
			if !errors.Is(err, core.ErrBadRequest) {
				t.Fatalf("NumberOrString(%v) => (%q, %v), want core.ErrBadRequest", tc.in, got, err)
			}
			if !strings.Contains(err.Error(), tc.wantText) {
				t.Fatalf("NumberOrString(%v) error = %q, want substring %q", tc.in, err.Error(), tc.wantText)
			}
		})
	}
}

// BoolOrEnum takes Render's boolean or the REST enum's two strings, and
// refuses every other string by name, an explicit "" included: only an absent
// argument reads as omitted (w37/m978). The refusal names what the argument
// accepts and never repeats the value (w22/m1215).
func TestBoolOrEnum(t *testing.T) {
	for _, tc := range []struct {
		in   any
		want string
	}{
		{nil, ""},
		{true, "clear"},
		{false, "do_not_clear"},
		{"clear", "clear"},
		{"do_not_clear", "do_not_clear"},
	} {
		if got, err := mcputil.BoolOrEnum("clearCache", tc.in, "clear", "do_not_clear"); err != nil || got != tc.want {
			t.Errorf("BoolOrEnum(%#v) = (%q, %v), want (%q, nil)", tc.in, got, err, tc.want)
		}
	}
	for _, tc := range []struct {
		in   any
		want string
	}{
		{"", "bad request: clearCache must be one of clear|do_not_clear or a boolean"},
		{"   ", "bad request: clearCache must be one of clear|do_not_clear or a boolean"},
		{"true", "bad request: clearCache must be one of clear|do_not_clear or a boolean"},
		{"sk-live-M1214MARKER", "bad request: clearCache must be one of clear|do_not_clear or a boolean"},
		{float64(1), "bad request: clearCache must be one of clear|do_not_clear or a boolean"},
	} {
		got, err := mcputil.BoolOrEnum("clearCache", tc.in, "clear", "do_not_clear")
		if !errors.Is(err, core.ErrBadRequest) || err.Error() != tc.want || got != "" {
			t.Errorf("BoolOrEnum(%#v) = (%q, %v), want %q", tc.in, got, err, tc.want)
		}
	}
}

// A call whose context carries a refusal never runs the handler: it answers
// the first failing check, otherwise the refusal word for word, which no
// redaction of unclassified errors touches (w37/m971).
func TestAddToolAnswersARefusalInPlaceOfTheHandler(t *testing.T) {
	type in struct {
		Name string `json:"name"`
	}
	refusal := errors.New("no workspace selected")
	var ran bool
	var checks []string
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0.0.1"}, nil)
	mcputil.AddTool(srv, &mcp.Tool{Name: "create_thing"}, func(context.Context, *mcp.CallToolRequest, in) (*mcp.CallToolResult, any, error) {
		ran = true
		return mcputil.RenderPlainText("created")
	}, func(v in) error {
		checks = append(checks, "first:"+v.Name)
		if v.Name == "" {
			return core.BadRequestSentence("name is required")
		}
		return nil
	}, func(v in) error {
		checks = append(checks, "second:"+v.Name)
		return nil
	})
	refuse := true
	srv.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			if refuse {
				ctx = mcputil.WithRefusal(ctx, refusal)
			}
			return next(ctx, method, req)
		}
	})
	ct, st := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(t.Context(), st, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "c", Version: "0"}, nil).Connect(t.Context(), ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = session.Close() }()
	call := func(name string) (bool, string) {
		res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "create_thing", Arguments: map[string]any{"name": name}})
		if err != nil {
			t.Fatal(err)
		}
		return res.IsError, res.Content[0].(*mcp.TextContent).Text
	}

	if isErr, text := call(""); !isErr || text != "name is required" {
		t.Fatalf("a failing check = %t %q, want its refusal", isErr, text)
	}
	if isErr, text := call("thing"); !isErr || text != refusal.Error() {
		t.Fatalf("passing checks = %t %q, want the refusal as it is", isErr, text)
	}
	if ran || strings.Join(checks, ",") != "first:,first:thing,second:thing" {
		t.Fatalf("ran=%t checks=%v, want the checks in order and no handler", ran, checks)
	}
	refuse = false
	if isErr, text := call(""); isErr || text != "created" || !ran {
		t.Fatalf("with no refusal = %t %q ran=%t, want the handler's answer and no check", isErr, text, ran)
	}
	if len(checks) != 3 {
		t.Fatalf("checks ran without a refusal: %v", checks)
	}
}

// A call whose arguments were no object (WithUnreadArguments) reaches the
// handler of a read-only tool and of one Render serves, as Render's tools run
// it with no arguments, and never a write's that only bex serves: that one
// answers "invalid arguments" (w37/083). A refusal on the context still
// answers first, as for any call.
func TestAddToolRunsOnlyAReadOrRendersToolOnUnreadArguments(t *testing.T) {
	ran := map[string]int{}
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0.0.1"}, nil)
	for _, name := range []string{"leave_thing", "list_things", "suspend_service"} {
		mcputil.AddTool(srv, &mcp.Tool{Name: name}, func(context.Context, *mcp.CallToolRequest, args) (*mcp.CallToolResult, any, error) {
			ran[name]++
			return mcputil.RenderPlainText("ran")
		})
	}
	var unread, refuse bool
	srv.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			if unread {
				ctx = mcputil.WithUnreadArguments(ctx)
			}
			if refuse {
				ctx = mcputil.WithRefusal(ctx, errors.New("no workspace selected"))
			}
			return next(ctx, method, req)
		}
	})
	ct, st := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(t.Context(), st, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "c", Version: "0"}, nil).Connect(t.Context(), ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = session.Close() }()
	call := func(name string) string {
		res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: map[string]any{}})
		if err != nil {
			t.Fatal(err)
		}
		return res.Content[0].(*mcp.TextContent).Text
	}
	for _, tc := range []struct {
		unread, refuse bool
		want           map[string]string
	}{
		{false, false, map[string]string{"leave_thing": "ran", "list_things": "ran", "suspend_service": "ran"}},
		{true, false, map[string]string{"leave_thing": "invalid arguments", "list_things": "ran", "suspend_service": "ran"}},
		{true, true, map[string]string{"leave_thing": "no workspace selected", "list_things": "no workspace selected", "suspend_service": "no workspace selected"}},
	} {
		unread, refuse = tc.unread, tc.refuse
		clear(ran)
		for name, want := range tc.want {
			if got := call(name); got != want {
				t.Errorf("unread=%t refused=%t %s = %q, want %q", unread, refuse, name, got, want)
			}
			if handled := want == "ran"; (ran[name] == 1) != handled {
				t.Errorf("unread=%t refused=%t %s ran %d times, want the handler run %t", unread, refuse, name, ran[name], handled)
			}
		}
	}
}
