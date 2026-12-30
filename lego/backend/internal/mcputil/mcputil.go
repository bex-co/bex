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

// Package mcputil is the shared MCP tool-registration seam, the MCP counterpart
// to gqlutil: every feature registers its tools through AddTool so a single
// place decides what a tool's error looks like on the wire.
package mcputil

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
	"sync"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/panics"
)

// AddTool registers an MCP tool, mapping the handler's error through
// core.MCPError so a *core.CodedError's stable code survives into the tool
// result, and isolating a handler panic to the one call rather than the process.
//
// The wrap must happen here, at registration, because the code cannot be
// recovered any later: the SDK's AddTool converts a handler error into a
// CallToolResult{IsError:true} carrying only err.Error() before any receiving
// middleware runs, so the handler's own return is the last place the typed
// error is readable. The signature mirrors mcp.AddTool, which every feature
// calls instead of the SDK directly.
//
// A call whose context carries a refusal (WithRefusal) never reaches h: it
// answers the first error of beforeWorkspace, the tool's own checks of the
// arguments Render's handler reads before the workspace, and otherwise the
// refusal itself. A call whose arguments were no object (WithUnreadArguments)
// reaches h only for a read-only tool or one Render serves.
func AddTool[In, Out any](s *mcp.Server, t *mcp.Tool, h mcp.ToolHandlerFor[In, Out], beforeWorkspace ...func(In) error) {
	annotate(t)
	built := t.InputSchema != nil
	prepareInputSchema[In](t)
	if built {
		t.InputSchema = sharedInput(t.Name, t.InputSchema)
	}
	if rt := reflect.TypeFor[Out](); t.OutputSchema == nil && rt.Kind() != reflect.Pointer && rt != reflect.TypeFor[any]() {
		t.OutputSchema = outputSchema(t.Name, rt)
	}
	_, renderServes := renderOpenTops()[t.Name] // an entry for each tool the Render pin lists
	runsUnread := t.Annotations.ReadOnlyHint || renderServes
	mcp.AddTool(s, t, func( //nolint:forbidigo // the seam itself: it wraps the handler, then delegates
		ctx context.Context, req *mcp.CallToolRequest, in In) (res *mcp.CallToolResult, out Out, err error) {
		// Transport-boundary panic isolation. REST (api.OriginMetrics' middleware)
		// and GraphQL (gqlutil.NilOnError) already turn a handler panic into a
		// single-request 500 / field error; the MCP SDK invokes each tool
		// handler in a goroutine with no recover of its own, so without a recover
		// of bex's a lone handler panic crashes the whole bex-api process — a crash
		// loop any authenticated MCP client could trigger (api.mcpRecoverPanics
		// covers what runs around the handler). Convert it into the same
		// generic, text-redacted "internal error" core.MCPError returns for any
		// unclassified failure (parity with WriteErr); the raw panic value and
		// stack are logged for diagnosis and never reach the client.
		defer func() {
			if p := recover(); p != nil {
				panics.Record(core.TransportMCP, t.Name, p)
				res, err = nil, errors.New("internal error")
			}
		}()
		if refusal := Refusal(ctx); refusal != nil {
			for _, check := range beforeWorkspace {
				if err := check(in); err != nil {
					return nil, out, core.MCPError(err)
				}
			}
			return nil, out, refusal
		}
		if !runsUnread && unreadArguments(ctx) {
			// The words the go-sdk's refusal of such arguments was redacted to.
			return nil, out, core.MCPError(core.BadRequestSentence("invalid arguments"))
		}
		ctx, cancel := context.WithTimeout(ctx, core.MCPCallBudget)
		defer cancel()
		res, out, err = h(ctx, req, in)
		return res, out, core.MCPError(err)
	})
}

type refusalKey struct{}

// WithRefusal is ctx for a tool call that must not run: the MCP workspace
// gate's answer for a call that names no workspace when the caller has
// several, made after the arguments Render's handler reads first have been
// checked (w37/m971). refusal is the answer as the tool words it, and
// reaches the caller as it is.
func WithRefusal(ctx context.Context, refusal error) context.Context {
	return context.WithValue(ctx, refusalKey{}, refusal)
}

// Refusal is the refusal WithRefusal put on ctx, or nil.
func Refusal(ctx context.Context) error {
	refusal, _ := ctx.Value(refusalKey{}).(error)
	return refusal
}

type unreadArgumentsKey struct{}

// WithUnreadArguments marks ctx as a tool call whose arguments were a JSON
// value but no object, which the tool is handed as {}: Render's tools read such
// a value as no arguments (w37/083). Each check before the handler meets the
// call as it meets {}. A write tool Render does not serve, whose schema let {}
// through, still does not run (AddTool): the client sent something, and
// whatever it named, a workspace among them, the call cannot read it.
func WithUnreadArguments(ctx context.Context) context.Context {
	return context.WithValue(ctx, unreadArgumentsKey{}, true)
}

func unreadArguments(ctx context.Context) bool {
	unread, _ := ctx.Value(unreadArgumentsKey{}).(bool)
	return unread
}

type namedWorkspaceKey struct{}

// WithNamedWorkspace marks ctx as an MCP tool call that explicitly named a
// workspaceId argument before the workspace gate stripped it (w37/025).
// Selection-scoped and workspace-free calls do not carry the marker.
func WithNamedWorkspace(ctx context.Context) context.Context {
	return context.WithValue(ctx, namedWorkspaceKey{}, true)
}

// NamedWorkspace reports whether WithNamedWorkspace marked ctx.
func NamedWorkspace(ctx context.Context) bool {
	named, _ := ctx.Value(namedWorkspaceKey{}).(bool)
	return named
}

// ResourceNotFound is Render's validateMetricsResourceWorkspace answer word
// for word (render-mcp-server pkg/workspace/tools.go at 11c519d), naming the
// resourceId as the call gave it (w37/008, w37/025).
func ResourceNotFound(resourceID string) error {
	return core.NotFoundSentence(fmt.Sprintf("resource %s was not found", resourceID))
}

// RelayedRefusal is a refusal of the REST call Render's MCP handler forwards a
// call to, as the handler relays it: client.ErrorFromResponse's `received
// response code <status>: <message>`, 404 for one the read cannot find and 400
// for any other (render-mcp-server pkg/client/client.go at the pin; read live
// 2026-12-24 and 2026-12-25, w6/368, w6/381, w6/397, w6/415).
func RelayedRefusal(err error) error {
	if errors.Is(err, core.ErrNotFound) {
		return core.NotFoundSentence("received response code 404: " + err.Error())
	}
	return core.BadRequestSentence("received response code 400: " + err.Error())
}

// RelayedMissing is err, from finding the one resource a call names, as a tool
// whose Render handler reads it by id answers it: a 404 is that read's own,
// relayed, in the words of missing. Any other error stands. The hosted server
// answers so whether a workspace is named, selected or neither (read live
// 2026-12-30, w6/500).
func RelayedMissing(err error, missing string) error {
	if !errors.Is(err, core.ErrNotFound) {
		return err
	}
	return RelayedRefusal(core.NotFoundSentence(missing))
}

// RelayedMissingKind is RelayedMissing for a tool that finds the resource of
// one kind it names (core.NotFoundResource) and then acts on it: only that
// resource's own 404 is relayed, so one of a cron run or a build the call names
// too keeps its words.
func RelayedMissingKind(err error, kind, missing string) error {
	if core.NotFoundResource(err) != kind {
		return err
	}
	return RelayedMissing(err, missing)
}

// RelayedMissingService is RelayedMissingKind for the service id names.
func RelayedMissingService(err error, id string) error {
	return RelayedMissingKind(err, "service", MissingService(id))
}

// MissingService is Render's REST read of one service's 404 for id, which is
// repeated when it is made of an id's characters (core.RepeatedID), as in the
// three below.
func MissingService(id string) string { return "not found: service" + core.RepeatedID(": ", id) }

// MissingVariablesService is Render's REST read of one service's environment
// variables' or secret files' 404 for id: MissingService for an id it reads as
// a service's, one starting srv or crn, and "resource not found" for any other
// (read live 2026-12-25 and 2026-12-30, w6/409, w6/526).
func MissingVariablesService(id string) string {
	if strings.HasPrefix(id, "srv") || strings.HasPrefix(id, "crn") {
		return MissingService(id)
	}
	return "not found: resource not found" + core.RepeatedID(": ", id)
}

// MissingKeyValue is Render's REST read of one Key Value's 404 for id.
func MissingKeyValue(id string) string { return "not found: redisDB" + core.RepeatedID(": ", id) }

// MissingByID is Render's REST read of one Postgres's or Blueprint's 404 for
// id, which names no kind.
func MissingByID(id string) string { return "not found" + core.RepeatedID(": ", id) }

// ServiceListRefusal is what a tool whose Render handler forwards a call to one
// service's REST list answers before it lists, given found, from finding and
// authorizing the service (core.AuthorizeAppAs), and arguments, from
// judging what that list judges before it looks the service up, each nil when
// it passed. A refusal of the arguments is the same for every service, so it
// takes the place of a service the caller cannot find or may not read and tells
// them nothing about it. A missing service answers the list's 404, relayed:
// `not found: service`, sep and the id sent, when it is made of an id's
// characters (core.RepeatedID). Any other error of found stands (read live
// 2026-12-28, w6/477).
func ServiceListRefusal(found, arguments error, sep, id string) error {
	switch {
	case found != nil && !core.CannotFind(found):
		return found
	case arguments != nil:
		return arguments
	case errors.Is(found, core.ErrNotFound):
		return RelayedRefusal(core.NotFoundSentence("not found: service" + core.RepeatedID(sep, id)))
	}
	return found
}

// RelayedPageLimit is zero's PageLimitOrDefault on a tool whose Render handler
// forwards `limit` to a REST list: one outside 0-100 answers that list's
// refusal, relayed, `received response code 400: invalid limit: negative` or
// `… too large` (read live 2026-12-28, w6/453, w6/476). An omitted one is not
// forwarded, so the REST list's 20 stands whatever default the tool's schema
// declares: `list_deploys` declares 10 and lists 20 (read live 2026-12-28 and
// 2026-12-30, w6/499).
func RelayedPageLimit(zero core.ZeroLimit, limit *int) (int, error) {
	n, err := zero.PageLimitOrDefault(limit)
	if err != nil {
		return 0, RelayedRefusal(core.BadRequestSentence(core.LimitRangeSentence(int64(*limit), core.MaxPageLimit, core.ZeroLimitSentence)))
	}
	return n, nil
}

// TruncatedNumber is a JSON number as the Render handlers that read one with
// Go's `int(v)` take it: its fraction dropped, so 2.7 is 2 and -0.5 is 0. One
// past 64 bits, either way, is the least integer, as that conversion answers
// on Render's hosts (`limit: 1e30` is `invalid limit: negative`, read live
// 2026-12-28, w6/476) and not on every platform bex runs on.
func TruncatedNumber(n *float64) *int {
	if n == nil {
		return nil
	}
	if *n >= math.MaxInt64 || *n < math.MinInt64 {
		return new(math.MinInt)
	}
	return new(int(*n))
}

// NonFiniteStandIn is the number /mcp/cloud-agents hands a tool in place of
// a NaN, an Infinity or a -Infinity in its arguments, which Devin's server
// reads and JSON cannot hold (w37/092). It is a fraction below zero, so an
// input of any type but a number refuses it by its type, and each numeric
// input with its own validation, as it refuses a value that is not finite.
const NonFiniteStandIn = "-0.5"

var metricsResourceKinds = [...]ids.Kind{ids.Service, ids.CronJob, ids.Postgres, ids.KeyValue}

// MetricsResourcePrefixKind reports the typed resource kind Render's
// validateMetricsResourceWorkspace recognizes by prefix (srv-, crn-, dpg-,
// red-). Shared by the MCP workspace gate and get_metrics so both draw the
// exact same line between typed IDs and plain service names (w37/008, w37/025).
func MetricsResourcePrefixKind(id string) (ids.Kind, bool) {
	for _, k := range metricsResourceKinds {
		if p := k.Prefix(); len(id) > len(p) && id[len(p)] == '-' && strings.HasPrefix(id, p) {
			return k, true
		}
	}
	return ids.Kind{}, false
}

// builtInputs holds, per tool whose feature builds its input schema
// (InputSchema), the first one it was registered with.
var builtInputs sync.Map // tool name → *jsonschema.Schema

// sharedInput is the first schema tool was registered with, when schema equals
// it. A feature builds its schema anew for each server, and the SDK's
// SchemaCache keys it by pointer: without this, every server a process builds
// resolved it again and kept another copy for good (w34-routine/641).
func sharedInput(tool string, schema any) any {
	if first, _ := builtInputs.LoadOrStore(tool, schema); reflect.DeepEqual(first, schema) {
		return first
	}
	return schema
}

// outputSchemas memoizes outputSchema per type, so every server built in one
// process shares one schema per output type, as the SDK's own inference does.
var outputSchemas sync.Map // reflect.Type → *jsonschema.Schema

// outputSchema is the output schema the SDK would infer for rt, except that a
// json.RawMessage is any JSON value. Inferred as the []byte it is, it was an
// array of 0-255 integers, so the SDK's output validation refused every result
// that carried JSON there: get_agent_session_transcript failed for any
// transcript with a part (w6/m398). A pointer type is left to the SDK, which
// substitutes the element's zero value for a nil result only when it infers.
func outputSchema(tool string, rt reflect.Type) *jsonschema.Schema {
	if cached, ok := outputSchemas.Load(rt); ok {
		return cached.(*jsonschema.Schema)
	}
	schema, err := jsonschema.ForType(rt, &jsonschema.ForOptions{TypeSchemas: map[reflect.Type]*jsonschema.Schema{
		// Every JSON type, spelled out: an empty schema would marshal as `true`,
		// and a *json.RawMessage would narrow it to null alone.
		reflect.TypeFor[json.RawMessage](): {Types: []string{"null", "boolean", "object", "array", "number", "string"}},
	}})
	if err != nil {
		panic(fmt.Errorf("AddTool %q: output schema: %w", tool, err)) // as mcp.AddTool fails a schema it cannot infer
	}
	cached, _ := outputSchemas.LoadOrStore(rt, schema)
	return cached.(*jsonschema.Schema)
}

// OutputSchema is the schema AddTool infers for Out, for a tool whose answer
// always holds required and may leave out any other member.
func OutputSchema[Out any](tool string, required ...string) *jsonschema.Schema {
	schema := *outputSchema(tool, reflect.TypeFor[Out]())
	schema.Required = required
	return &schema
}

// RenderText is the result of a tool whose answer must be the text Render's
// MCP server sends (w4/m378): json.Marshal of the value as the one text
// content, then any extra text items (a truncation notice), and no
// structuredContent, which Render's server never sends. Handlers registered
// with Out = any return it directly, so the SDK adds neither an output schema
// nor a second copy of the JSON. A list is a bare JSON array, never an
// object wrapping one: an agent or skill written against Render reads it
// unchanged. encoding/json writes the value once, so a number float64 cannot
// hold keeps every digit, where the SDK's typed output path re-encodes
// through float64 (w4/m158).
func RenderText(v any, extra ...string) (*mcp.CallToolResult, any, error) {
	body, err := json.Marshal(v)
	if err != nil {
		return nil, nil, err // unclassified: AddTool redacts it to "internal error"
	}
	content := []mcp.Content{&mcp.TextContent{Text: string(body)}}
	for _, text := range extra {
		content = append(content, &mcp.TextContent{Text: text})
	}
	return &mcp.CallToolResult{Content: content}, nil, nil
}

// RenderPlainText is a result whose one text content is text the caller has
// already worded as Render's server does: its sentence for an empty
// list_postgres_instances or list_key_value, or list_projects' array followed
// by the sentence that names the next cursor.
func RenderPlainText(text string) (*mcp.CallToolResult, any, error) {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil, nil
}

// RenderListWithCursor is Render's paged list text (list_deploys,
// list_events): the bare JSON array, then "\n\n cursor: " and the last
// item's cursor, or a quoted empty string ("") when the page is empty.
// items must be non-nil so an empty page reads [] rather than null.
func RenderListWithCursor[T any](items []T, cursor string) (*mcp.CallToolResult, any, error) {
	body, err := json.Marshal(items)
	if err != nil {
		return nil, nil, err
	}
	if cursor == "" {
		cursor = `""`
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{
		Text: string(body) + "\n\n cursor: " + cursor,
	}}}, nil, nil
}

// WithWarning is the CallToolResult a typed handler returns when a successful
// result carries a human warning: the JSON text block the SDK would have
// generated for out, then warning as its own text block, so an agent reading
// only the text still sees it. An empty warning returns nil — the SDK's
// default rendering, byte-identical to a handler that never called this. The
// SDK fills StructuredContent from out either way.
func WithWarning(out any, warning string) *mcp.CallToolResult {
	if warning == "" {
		return nil
	}
	body, err := json.Marshal(out)
	if err != nil {
		return nil
	}
	return &mcp.CallToolResult{Content: []mcp.Content{
		&mcp.TextContent{Text: string(body)},
		&mcp.TextContent{Text: warning},
	}}
}

// BoolOrEnum reads an argument Render's MCP server types as a boolean while
// bex's REST contract spells it as a two-value string enum (w5/m145): true and
// false map onto ifTrue and ifFalse, the enum strings pass through, and
// anything else is a named bad request that repeats no value. Absent is "". An explicit empty
// string is not absent: REST's enum refuses it, and Render's boolean is no
// string at all, so it is refused like any other string outside the enum
// rather than read as omitted (w37/m978).
func BoolOrEnum(param string, v any, ifTrue, ifFalse string) (string, error) {
	switch x := v.(type) {
	case nil:
		return "", nil
	case bool:
		if x {
			return ifTrue, nil
		}
		return ifFalse, nil
	case string:
		if x != ifTrue && x != ifFalse {
			return "", boolOrEnumRefusal(param, ifTrue, ifFalse)
		}
		return x, nil
	default:
		return "", boolOrEnumRefusal(param, ifTrue, ifFalse)
	}
}

// boolOrEnumRefusal names what param accepts as core.ParseEnum words it,
// never the value the caller sent (ADR006, w22/m1215).
func boolOrEnumRefusal(param, ifTrue, ifFalse string) error {
	return fmt.Errorf("%w: %s must be one of %s|%s or a boolean", core.ErrBadRequest, param, ifTrue, ifFalse)
}

// maxSafeJSONInt is IEEE-754's largest consecutive exact integer (2^53 - 1).
// JSON numbers decode to float64; values outside [-maxSafeJSONInt, maxSafeJSONInt]
// either lose integer precision or overflow int64 on conversion.
const maxSafeJSONInt = 1<<53 - 1

// NumberOrString reads an argument Render's MCP server types as a number
// while bex's REST contract takes a string (a Postgres major version, say):
// a whole number within the exact IEEE-754 safe integer range becomes its
// decimal text, a string passes through, and anything else is a named bad
// request. Absent is "".
func NumberOrString(param string, v any) (string, error) {
	switch x := v.(type) {
	case nil:
		return "", nil
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) || x != math.Trunc(x) {
			return "", fmt.Errorf("%w: %s must be a whole number", core.ErrBadRequest, param)
		}
		if x < -maxSafeJSONInt || x > maxSafeJSONInt {
			return "", fmt.Errorf("%w: %s is out of range", core.ErrBadRequest, param)
		}
		return strconv.FormatInt(int64(x), 10), nil
	case string:
		if x == "" {
			return "", fmt.Errorf("%w: %s cannot be empty", core.ErrBadRequest, param)
		}
		return x, nil
	default:
		return "", fmt.Errorf("%w: %s must be a number", core.ErrBadRequest, param)
	}
}

// ServiceID is a Render service tool's serviceId, trimmed, refusing a blank
// one before any lookup with Render's sentence alone, no "bad request: " lead
// (render-mcp-server pkg/service/tools.go; w5/204).
func ServiceID(raw string) (string, error) {
	id := strings.TrimSpace(raw)
	if id == "" {
		return "", core.BadRequestSentence("serviceId is empty. Pass the ID of the service; list_services returns it")
	}
	return id, nil
}

// annotate gives every tool the behavior hints an MCP client acts on
// (w5/m145). Without them the spec's defaults apply: every tool may be
// destructive and none is read-only, so a client prompts before each list or
// get. A tool that sets its own Annotations keeps them; otherwise the verb in
// its name decides, matching the values Render's MCP server sets on the tools
// bex shares with it (TestMCPAnnotationsMatchUpstream).
//
// The Title a tool sets beside its Name is served as annotations.title
// (w4/796), where Render's server sends its titles and where Anthropic's
// connector directory reads one for every tool, and not a second time at the
// top level. The annotations are copied first, so tools that share one
// annotations value keep their own titles.
func annotate(t *mcp.Tool) {
	if t.Annotations == nil {
		t.Annotations = DefaultAnnotations(t.Name)
	} else {
		own := *t.Annotations
		t.Annotations = &own
	}
	if t.Title != "" {
		t.Annotations.Title, t.Title = t.Title, ""
	}
}

// ReadOnlyAnnotations marks a pure read tool: no state changes, idempotent,
// non-destructive, closed-world.
func ReadOnlyAnnotations() *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{
		ReadOnlyHint:    true,
		IdempotentHint:  true,
		DestructiveHint: new(false),
		OpenWorldHint:   new(false),
	}
}

// NonDestructiveAnnotations marks a tool that does not destroy or overwrite
// existing state (additive creates, idempotent state toggles/resumes,
// verification triggers, credential/ticket mints).
func NonDestructiveAnnotations(idempotent, openWorld bool) *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{
		IdempotentHint:  idempotent,
		DestructiveHint: new(false),
		OpenWorldHint:   new(openWorld),
	}
}

// DestructiveAnnotations marks a tool that may destroy, overwrite, or disrupt
// existing state or running workloads.
func DestructiveAnnotations(idempotent bool) *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{
		IdempotentHint:  idempotent,
		DestructiveHint: new(true),
		OpenWorldHint:   new(true),
	}
}

// DefaultAnnotations is the behavior hint set for a tool named by verb:
// reads are read-only, idempotent and closed-world; creates/adds/clones/
// imports/invites/spawns are additive; resumes are non-destructive and
// idempotent; every other write may be destructive.
func DefaultAnnotations(name string) *mcp.ToolAnnotations {
	verb, _, _ := strings.Cut(name, "_")
	switch verb {
	case "get", "list", "query", "describe", "search", "preview", "estimate", "validate":
		return ReadOnlyAnnotations()
	case "create", "add", "generate", "clone", "import", "invite", "spawn":
		return NonDestructiveAnnotations(false, true)
	case "resume":
		return NonDestructiveAnnotations(true, true)
	default:
		return DestructiveAnnotations(false)
	}
}

// Scoped is gqlutil.ScopeArg for an MCP tool: h runs in scope(ctx, idOf(in)),
// the context a feature resolves that id in (a build source's id scoped to
// its carrier, ADR097), and a scope refusal is the tool's error.
func Scoped[In, Out any](scope func(context.Context, string) (context.Context, error), idOf func(In) string, h mcp.ToolHandlerFor[In, Out]) mcp.ToolHandlerFor[In, Out] {
	return func(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, Out, error) {
		ctx, err := scope(ctx, idOf(in))
		if err != nil {
			var zero Out
			return nil, zero, err
		}
		return h(ctx, req, in)
	}
}
