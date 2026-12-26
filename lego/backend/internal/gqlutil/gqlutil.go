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

// Package gqlutil holds the presentation helpers the feature GraphQL fragments
// share: a typed resolver adapter and the common id argument. It imports only
// graphql-go and core's wire types — a shared presentation utility, not domain
// logic.
package gqlutil

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/graphql-go/graphql/language/ast"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/panics"
)

// Selects reports whether the query selects a field called name anywhere
// beneath the field being resolved, through inline fragments and fragment
// spreads. A resolver uses it to tell a request for values from one for keys
// (w4/m321: only a read that returns env var values is audited).
func Selects(p graphql.ResolveParams, name string) bool {
	seen := map[string]bool{}
	var walk func(set *ast.SelectionSet) bool
	walk = func(set *ast.SelectionSet) bool {
		if set == nil {
			return false
		}
		for _, sel := range set.Selections {
			switch s := sel.(type) {
			case *ast.Field:
				if s.Name != nil && s.Name.Value == name || walk(s.SelectionSet) {
					return true
				}
			case *ast.InlineFragment:
				if walk(s.SelectionSet) {
					return true
				}
			case *ast.FragmentSpread:
				if s.Name == nil || seen[s.Name.Value] {
					continue
				}
				seen[s.Name.Value] = true
				if def, ok := p.Info.Fragments[s.Name.Value].(*ast.FragmentDefinition); ok && walk(def.SelectionSet) {
					return true
				}
			}
		}
		return false
	}
	for _, field := range p.Info.FieldASTs {
		if walk(field.SelectionSet) {
			return true
		}
	}
	return false
}

// Field adapts a typed projection into a GraphQL resolver: it type-asserts the
// source and applies f, resolving nil for a foreign source. One helper for every
// object type (AppView, PostgresView, connection info, logs, API keys).
func Field[T any](f func(T) any) graphql.FieldResolveFn {
	return func(p graphql.ResolveParams) (any, error) {
		v, ok := p.Source.(T)
		if !ok {
			return nil, nil
		}
		return f(v), nil
	}
}

// Typed is a whole view field: the GraphQL output type paired with the Field
// resolver that projects one member off the typed source. Every object field in
// every feature fragment is this one shape — 663 of them carried the
// `&graphql.Field{Type: X, Resolve: gqlutil.Field(...)}` literal by hand, and
// not one carried any other key (no Description, Args, or DeprecationReason),
// so the literal was pure ceremony around the Type↔resolver pairing.
//
// StrField and its siblings below are the spellings for the scalar types; Typed
// takes the output type directly for object, list, and enum fields.
func Typed[T any](out graphql.Output, f func(T) any) *graphql.Field {
	return &graphql.Field{Type: out, Resolve: Field(f)}
}

// StrField, IntField, BoolField, and FloatField are Typed for the four scalar
// output types, which together cover the overwhelming majority of view fields.
func StrField[T any](f func(T) any) *graphql.Field   { return Typed(graphql.String, f) }
func IntField[T any](f func(T) any) *graphql.Field   { return Typed(graphql.Int, f) }
func BoolField[T any](f func(T) any) *graphql.Field  { return Typed(graphql.Boolean, f) }
func FloatField[T any](f func(T) any) *graphql.Field { return Typed(graphql.Float, f) }

// TimeField is StrField for a `time.Time` view member, rendered as RFC3339
// with its fraction of a second (RFC3339Nano) — the same shape encoding/json
// gives REST and MCP for the identical field, so a client joining or ordering
// the three on a timestamp sees one string (w6/308). Handing a time.Time to
// StrField instead lets graphql-go coerce it with Go's default String() layout
// ("2026-07-18 04:56:00.96433 +0000 UTC"), which no strict parser accepts, so
// one instant reads two ways depending on which adapter asked (w7/052 —
// ADR006 projects all three from one core).
//
// A zero time means "never" and resolves to nil rather than leaking
// 0001-01-01T00:00:00Z as though it were data, matching how OptionalStrField
// treats the empty string. Use this for every time.Time reaching GraphQL; a
// field already holding a pre-formatted string stays on StrField.
func TimeField[T any](f func(T) any) *graphql.Field {
	return Typed(graphql.String, func(v T) any {
		switch t := f(v).(type) {
		case time.Time:
			if t.IsZero() {
				return nil
			}
			return t.UTC().Format(time.RFC3339Nano)
		case *time.Time:
			if t == nil || t.IsZero() {
				return nil
			}
			return t.UTC().Format(time.RFC3339Nano)
		default:
			// Not a time at all: resolve null rather than fall back to the
			// Go-format coercion this helper exists to prevent.
			return nil
		}
	})
}

// OptionalStrField is StrField for a string whose Go zero value ("") means
// "no relationship" (an optional foreign key: ProjectID, EnvironmentID, …) —
// it resolves "" to nil instead of the empty string, so GraphQL agrees with
// REST's `omitempty` omission of the same field instead of leaking the raw Go
// zero value as if it were real data (w6/m48).
func OptionalStrField[T any](f func(T) any) *graphql.Field {
	return Typed(graphql.String, func(v T) any {
		s, _ := f(v).(string)
		if s == "" {
			return nil
		}
		return s
	})
}

// ReqStrField and ReqBoolField are the non-null spellings, StrsField the
// `[String]` one — the three composed types common enough to name.
func ReqStrField[T any](f func(T) any) *graphql.Field {
	return Typed(graphql.NewNonNull(graphql.String), f)
}
func ReqBoolField[T any](f func(T) any) *graphql.Field {
	return Typed(graphql.NewNonNull(graphql.Boolean), f)
}
func StrsField[T any](f func(T) any) *graphql.Field {
	return Typed(graphql.NewList(graphql.String), f)
}

// IDArg is the `(id: String!)` argument shared by the single-resource queries and
// mutations (server(id), database(id), suspendService(id), ...). A fresh map per
// call so graphql-go never shares argument state across fields.
func IDArg() graphql.FieldConfigArgument { return KeyArg("id") }

// Arg and ReqArg are the optional and non-null spellings of a single argument
// declaration — the `&graphql.ArgumentConfig{Type: ...}` literal that every
// argument map repeats. A fresh pointer per call, for the same reason IDArg
// returns a fresh map.
func Arg(t graphql.Input) *graphql.ArgumentConfig { return &graphql.ArgumentConfig{Type: t} }
func ReqArg(t graphql.Input) *graphql.ArgumentConfig {
	return &graphql.ArgumentConfig{Type: graphql.NewNonNull(t)}
}

// KeyArg is IDArg for a single required string key under another name
// (serviceId, workspaceId, name, ...).
func KeyArg(name string) graphql.FieldConfigArgument {
	return graphql.FieldConfigArgument{name: ReqArg(graphql.String)}
}

// PageArgs adds the shared `cursor`/`limit` pagination pair to a list query's
// arguments, whether the window is then applied in-process by Page or pushed
// down to the store. It is the declaring half of the contract Page consumes:
// before this, every list declared the two arguments by hand and separately
// read them, so a list that declared neither (or only one) silently never
// paginated and nothing failed.
func PageArgs(args graphql.FieldConfigArgument) graphql.FieldConfigArgument {
	if args == nil {
		args = graphql.FieldConfigArgument{}
	}
	args["cursor"] = Arg(graphql.String)
	args["limit"] = Arg(graphql.Int)
	return args
}

// NilOnError makes every field of a built schema resolve to null when its
// resolver returns an error — the guarantee graphql-go's executor drops.
//
// graphql-go assigns the resolver's value to resolveField's NAMED result before
// it panics on the resolver's error; the deferred recover then returns that same
// named result, so the raw, un-completed Go value lands straight in the response
// map (graphql-go v0.8.1 executor.go:649-666). A resolver returning a pointer or
// a slice leaks a nil there and the field reads null by luck. A resolver
// returning a VALUE struct — every `func(ctx, id) (SomeView, error)` read verb
// in this codebase — leaks the ZERO struct, JSON-encoded whole (every Go field,
// not just the selected ones). So `server(id: "<dead>")` answered
// {"id":"","name":"","phase":"", ...} instead of null: no client could tell a
// deleted resource from an empty one, and the dashboard rendered a fully-chromed
// detail page — enabled Manual Deploy and all — for a service that does not
// exist, walking straight past the `!resource` predicate w9/m55's dead-id
// redirect is built on (w6/m44).
//
// Applied once to the composed schema instead of verb by verb: the defect is
// graphql-go's, not any one feature's, so every current AND future resolver
// inherits the fix rather than the bug — including the hand-written
// `&graphql.Field{Resolve: ...}` literals that never go through KeyVerb. The
// error itself is passed through untouched, so the response still carries why
// (`not found`) and REST/MCP, which never see the executor, are unaffected.
//
// A resolver that panics is recovered here rather than by graphql-go, which
// turns the panic into the field's error and forgets its stack: it is logged
// and counted (panics.Record), and the field fails with errPanicked (w36/016).
//
// Features declare their types once per process, so every schema built from
// them holds the same fields. A field an earlier schema wrapped is left as it
// is: wrapping it again added a call to each of its resolves, and wrote a field
// the earlier schema may be serving (w34-routine/641).
func NilOnError(schema *graphql.Schema) {
	for name, t := range schema.TypeMap() {
		obj, ok := t.(*graphql.Object)
		if !ok || strings.HasPrefix(name, "__") {
			continue // introspection types resolve out of graphql-go's own machinery
		}
		for _, f := range obj.Fields() {
			if f.Resolve == nil {
				continue // DefaultResolveFn: a struct/map read that returns no error
			}
			if reflect.ValueOf(f.Resolve).Pointer() == nilOnErrorCode {
				continue
			}
			f.Resolve = nilOnError(name+"."+f.Name, f.Resolve)
		}
	}
}

// nilOnErrorCode is the code every function nilOnError returns runs.
var nilOnErrorCode = reflect.ValueOf(nilOnError("", nil)).Pointer()

// nilOnError is field's resolver with NilOnError's guarantee. Inlined, each
// call site would compile its own copy of the function nilOnErrorCode names.
//
//go:noinline
func nilOnError(field string, resolve graphql.FieldResolveFn) graphql.FieldResolveFn {
	return func(p graphql.ResolveParams) (out any, err error) {
		defer recoverPanic(field, &out, &err)
		out, err = resolve(p)
		if err != nil {
			return nil, err
		}
		if thunk, ok := out.(func() (any, error)); ok {
			return func() (out any, err error) { // graphql-go runs it after this resolver has returned
				defer recoverPanic(field, &out, &err)
				return thunk()
			}, nil
		}
		return out, nil
	}
}

// errPanicked is what a panicking resolver's field fails with. It is not a
// public error, so the client reads "internal error".
var errPanicked = errors.New("the resolver panicked")

// recoverPanic is deferred around one resolver call and settles its results
// when it panics.
func recoverPanic(field string, out *any, err *error) {
	if p := recover(); p != nil {
		panics.Record(core.TransportGraphQL, field, p)
		*out, *err = nil, errPanicked
	}
}

// KeyVerb is a whole `(<key>: String!) -> fn(ctx, key)` field: the shape every
// single-resource query and every argument-less lifecycle mutation takes.
// IDVerb is its "id" spelling, which is nearly all of them.
func KeyVerb[T any](out graphql.Output, key string, fn func(context.Context, string) (T, error)) *graphql.Field {
	return &graphql.Field{
		Type: out,
		Args: KeyArg(key),
		Resolve: func(p graphql.ResolveParams) (any, error) {
			return fn(p.Context, p.Args[key].(string))
		},
	}
}

func IDVerb[T any](out graphql.Output, fn func(context.Context, string) (T, error)) *graphql.Field {
	return KeyVerb(out, "id", fn)
}

// OwnedIDVerb is IDVerb plus Render's optional `ownerId`, bound as the request's
// acting workspace before fn runs — the shape of a per-resource projection that
// answers "this resource in this workspace" (ADR087, w4/m172). Without ownerId
// fn decides: the service, Postgres and Key Value projections follow the
// resource's own workspace (core.Base.ScopeActionTarget, w42-routine/m1), and a
// verb that routes nothing stays on the caller's default.
func OwnedIDVerb[T any](out graphql.Output, fn func(context.Context, string) (T, error)) *graphql.Field {
	args := IDArg()
	args["ownerId"] = Arg(graphql.String)
	return &graphql.Field{
		Type: out,
		Args: args,
		Resolve: func(p graphql.ResolveParams) (any, error) {
			return fn(core.WithWorkspace(p.Context, Str(p.Args, "ownerId")), p.Args["id"].(string))
		},
	}
}

// ArgMutation is PatchMutation without the preview branch: the `(id, <arg>)`
// setter shape taken by every verb that writes one string field and has no
// dryRun counterpart (setRootDir, setPublishPath, renameProject, ...).
func ArgMutation[T any](out graphql.Output, argName string,
	set func(ctx context.Context, id, value string) (T, error)) *graphql.Field {
	args := IDArg()
	args[argName] = ReqArg(graphql.String)
	args["confirm"] = Arg(graphql.String)
	return &graphql.Field{
		Type: out,
		Args: args,
		Resolve: func(p graphql.ResolveParams) (any, error) {
			ctx := core.WithConfirm(p.Context, Str(p.Args, "confirm"))
			return set(ctx, p.Args["id"].(string), p.Args[argName].(string))
		},
	}
}

// PatchMutation is the one shape a "change this one field of a resource"
// mutation takes: `(id, <field>, dryRun)`, where dryRun routes to the verb's
// dry-run — the same call stopped before its first write (w2/m29, w5/m116).
//
// Shared because the dryRun branch is a rule, not boilerplate. Every mutation
// that carries it (updateServicePlan, updateDatabasePlan, updateKeyValuePlan,
// renameDatabase, renameKeyValue, setKeyValueMaxmemoryPolicy,
// updateDatabaseHighAvailability, ...) goes through here, because one that
// reimplemented the field and dropped the branch would silently APPLY a change
// the caller asked only to preview — the response looks the same either way,
// so nothing would surface it.
//
// `patch` lifts the single required argument — a String, a Boolean for an
// on/off setting, or an Int for a size — into the feature's patch struct; apply
// and preview are that feature's verb and its dry-run, which share a signature
// and are therefore swappable at the call site. Each feature's
// TestGraphQLDryRun* pins its own wiring in both directions.
func PatchMutation[V string | bool | int, P, T any](out graphql.Output, argName string, patch func(V) P,
	apply, preview func(ctx context.Context, id string, patch P) (T, error)) *graphql.Field {
	return PatchMutationE(out, argName, func(v V) (P, error) { return patch(v), nil }, apply, preview)
}

// PatchMutationE is PatchMutation for an argument whose lift can refuse it
// (an enum folded by the feature's own resolver), so the refusal carries the
// feature's coded error rather than a schema-level enum error.
func PatchMutationE[V string | bool | int, P, T any](out graphql.Output, argName string, patch func(V) (P, error),
	apply, preview func(ctx context.Context, id string, patch P) (T, error)) *graphql.Field {
	args := IDArg()
	var argType graphql.Input = graphql.String
	switch any(*new(V)).(type) {
	case bool:
		argType = graphql.Boolean
	case int:
		argType = graphql.Int
	}
	args[argName] = ReqArg(argType)
	args["dryRun"] = Arg(graphql.Boolean)
	// Optional everywhere, load-bearing only where the verb guards a member of
	// a protected environment (w4/m127 — rename, version upgrade, durability,
	// eviction). An unguarded verb ignores it; no verb gains a REQUIRED
	// argument. Threaded here rather than per-mutation so a newly-guarded
	// single-field setter cannot ship without a way to confirm it.
	args["confirm"] = Arg(graphql.String)
	return &graphql.Field{
		Type: out,
		Args: args,
		Resolve: func(p graphql.ResolveParams) (any, error) {
			id, value := p.Args["id"].(string), p.Args[argName].(V)
			lifted, err := patch(value)
			if err != nil {
				return nil, err
			}
			ctx := core.WithConfirm(p.Context, Str(p.Args, "confirm"))
			if dryRun, _ := p.Args["dryRun"].(bool); dryRun {
				return preview(ctx, id, lifted)
			}
			return apply(ctx, id, lifted)
		},
	}
}

// PlanMutation is PatchMutation for the plan-bearing resources, whose plan
// verbs and their dry-runs take the plan string directly rather than a patch
// struct.
func PlanMutation[T any](out graphql.Output, set, preview func(ctx context.Context, id, plan string) (T, error)) *graphql.Field {
	return PatchMutation(out, "plan", func(plan string) string { return plan }, set, preview)
}

// EnvVarInputType is the shared `{key, value|generateValue}` input object used by both
// the secrets feature's setEnvVars mutation and the apps feature's createService
// mutation (w5/m19). Defined once here so the composed schema never has duplicate
// type names — graphql-go rejects duplicates at schema-build time.
var EnvVarInputType = graphql.NewInputObject(graphql.InputObjectConfig{
	Name: "EnvVarInput",
	Fields: graphql.InputObjectConfigFieldMap{
		"key":           &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String)},
		"value":         &graphql.InputObjectFieldConfig{Type: graphql.String},
		"generateValue": &graphql.InputObjectFieldConfig{Type: graphql.Boolean},
	},
})

// IPAllowEntryType / IPAllowEntryInputType are the shared {cidrBlock,
// description} allow-list entry shape (Render's cidrBlockAndDescription,
// core.IPAllowListEntry) used by the ipAllowListEntries fields/arguments the
// postgres, keyvalue, and environments fragments expose (w4/m24). Defined once
// here so the composed schema never has duplicate type names. The legacy
// string-list ipAllowList fields/arguments stay — these extend them with the
// description-carrying form.
var IPAllowEntryType = graphql.NewObject(graphql.ObjectConfig{
	Name: "IPAllowListEntry",
	Fields: graphql.Fields{
		"cidrBlock":   ReqStrField(func(e core.IPAllowListEntry) any { return e.CIDRBlock }),
		"description": StrField(func(e core.IPAllowListEntry) any { return e.Description }),
	},
})

var IPAllowEntryInputType = graphql.NewInputObject(graphql.InputObjectConfig{
	Name: "IPAllowListEntryInput",
	Fields: graphql.InputObjectConfigFieldMap{
		"cidrBlock":   &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String)},
		"description": &graphql.InputObjectFieldConfig{Type: graphql.String},
	},
})

// ActionDecisionType is the shared wire shape of one projected resource-verb
// decision (core.ActionDecision — ADR087, w6/m136), exposed by the
// serverActions / deployActions / databaseActions / keyValueActions queries.
// Defined once here so the composed schema never has duplicate type names
// (the IPAllowEntryType precedent). outcome/reason are core's bounded
// tri-state vocabulary; precondition is the bounded blocking condition for an
// otherwise-permitted action; "" projects as null. Clients fail closed on
// anything unrecognized.
var ActionDecisionType = graphql.NewObject(graphql.ObjectConfig{
	Name: "ActionDecision",
	Fields: graphql.Fields{
		"action":       ReqStrField(func(d core.ActionDecision) any { return d.Action }),
		"outcome":      ReqStrField(func(d core.ActionDecision) any { return d.Outcome }),
		"reason":       OptionalStrField(func(d core.ActionDecision) any { return d.Reason }),
		"precondition": OptionalStrField(func(d core.ActionDecision) any { return d.Precondition }),
	},
})

// ActionDecisionsOut is the `[ActionDecision!]!` output the four action
// projections share.
var ActionDecisionsOut = graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(ActionDecisionType)))

// AllowList coerces an `[IPAllowListEntryInput!]` argument value ([]any of
// maps from graphql-go) into core entries. Nil or absent => nil, so callers
// can distinguish "argument omitted" from an explicit empty list.
func AllowList(arg any) []core.IPAllowListEntry {
	raw, ok := arg.([]any)
	if !ok {
		return nil
	}
	out := make([]core.IPAllowListEntry, 0, len(raw))
	for _, v := range raw {
		m, ok := v.(map[string]any)
		if !ok {
			continue
		}
		e := core.IPAllowListEntry{}
		e.CIDRBlock, _ = m["cidrBlock"].(string)
		e.Description, _ = m["description"].(string)
		out = append(out, e)
	}
	return out
}

// Str reads an optional string argument, "" when absent — graphql-go omits an
// unset optional arg from the args map entirely, so a plain map index can't
// distinguish "absent" from an explicit empty string; this can. The one
// resolver-arg helper every feature's GraphQL fragment shared as a verbatim
// copy before graduating here (w10/m2).
func Str(args map[string]any, key string) string {
	if v, ok := args[key].(string); ok {
		return v
	}
	return ""
}

// StrPtr reads an optional string argument as a nil-able pointer — nil when
// absent, distinct from an explicit empty string. The pointer-returning sibling
// of Str, for verbs (like a rename or a PATCH-shaped update) that must tell
// "omitted" apart from "clear it". Graduated alongside Str (w10/m2): both
// apps/graphql.go and registrycreds/graphql.go carried an identical copy.
func StrPtr(args map[string]any, key string) *string {
	v, ok := args[key].(string)
	if !ok {
		return nil
	}
	return &v
}

// BoolPtr reads an optional Boolean argument as a tri-state *bool — nil when
// absent, so the caller can leave a field unchanged rather than forcing it
// false. StrPtr's Boolean-typed sibling; graduated here (w4/m30) after
// apps/graphql.go and environments/graphql.go each carried an identical
// `gqlBoolPtr` copy, the same duplication threshold StrPtr itself graduated
// on (w10/m2).
func BoolPtr(args map[string]any, key string) *bool {
	if v, ok := args[key].(bool); ok {
		return &v
	}
	return nil
}

// IntPtr reads an optional Int argument as a nil-able pointer — nil when
// absent, so an explicit 0 stays distinct from an omitted value. Int's
// pointer-returning sibling, like StrPtr and BoolPtr.
func IntPtr(args map[string]any, key string) *int {
	if v, ok := args[key].(int); ok {
		return &v
	}
	return nil
}

// Page applies Render's cursor-pagination contract to a list resolver's result:
// it reads the shared `cursor`/`limit` arguments, defaults an absent limit to
// core.DefaultPageLimit, refuses a supplied one outside [1, core.MaxPageLimit]
// as REST's limit gate does (w2/m1012), and hands the window to
// core.StablePage. cursorOf yields each item's opaque cursor, and zero is the
// page an explicit zero limit reads (core.ZeroLimit). A cursor the list could
// not have issued, one that names no item and is not an id of one of kinds,
// is refused in REST's sentence (core.CheckBareCursor).
//
// The `requested` flag StablePage takes is deliberately `cursorSet || limitSet`
// rather than a constant: a caller that named NEITHER argument gets the whole
// list back unpaged (the pre-pagination behavior every list query shipped
// with), while naming either one opts into the windowed contract.
//
// Graduated here (w10/m2's threshold, the same one Str and StrPtr graduated on)
// after six verbatim copies of this eight-line block accumulated across the
// apps (services, customDomains), environments, projects, postgres, and
// keyvalue fragments — enough that the defaulting rule could drift per feature
// without anything failing.
func Page[T any](p graphql.ResolveParams, zero core.ZeroLimit, items []T, cursorOf func(T) string, kinds ...ids.Kind) ([]T, error) {
	cursor, cursorSet := p.Args["cursor"].(string)
	if err := core.CheckBareCursor(cursor, core.NamesRow(items, cursorOf), kinds...); err != nil {
		return nil, err
	}
	limit, limitSet, err := PageLimitRange(p.Args, zero)
	if err != nil {
		return nil, err
	}
	if !limitSet {
		limit = core.DefaultPageLimit
	}
	return core.StablePage(items, cursor, limit, cursorSet || limitSet, cursorOf), nil
}

// PageByID is Page for a list REST always answers in id order: an unpaged
// list is every item sorted by id (Page leaves it in store order, so one
// workspace read two orders, w2/121), a requested page is Page's.
func PageByID[T any](p graphql.ResolveParams, zero core.ZeroLimit, items []T, cursorOf func(T) string, kinds ...ids.Kind) ([]T, error) {
	if _, cursorSet := p.Args["cursor"].(string); !cursorSet && IntPtr(p.Args, "limit") == nil {
		return core.SortedByCursor(items, cursorOf), nil
	}
	return Page(p, zero, items, cursorOf, kinds...)
}

// PageInOrder is Page for a list whose own order is the contract, one REST
// pages as it stands (the sandboxes list, newest first): a requested page is a
// slice of the items in that order, not of their id order. Unpaged, it returns
// every item.
func PageInOrder[T any](p graphql.ResolveParams, zero core.ZeroLimit, items []T, cursorOf func(T) string, kinds ...ids.Kind) ([]T, error) {
	cursor, cursorSet := p.Args["cursor"].(string)
	if err := core.CheckBareCursor(cursor, core.NamesRow(items, cursorOf), kinds...); err != nil {
		return nil, err
	}
	limit, limitSet, err := PageLimitRange(p.Args, zero)
	if err != nil {
		return nil, err
	}
	if !limitSet {
		limit = core.DefaultPageLimit
	}
	if !cursorSet && !limitSet {
		return items, nil
	}
	return core.Page(items, cursor, limit, cursorOf), nil
}

// OwnerScoped selects the requested workspace from a resolver's optional
// `ownerId` argument, preserving the caller's default context when it is
// omitted. Every by-id verb binds it: a resource created under `ownerId: B`
// must be readable, updatable and deletable under `ownerId: B`, or it consumes
// B's quota with no product path to free it (w4/122, w4/128).
func OwnerScoped(p graphql.ResolveParams) context.Context {
	return core.WithWorkspace(p.Context, Str(p.Args, "ownerId"))
}

// StringList coerces a `[String]` argument value ([]any from graphql-go) into
// []string. Nil or absent => nil. Every item is a string: graphql-go refuses
// any other value, and the API refuses a null item before a resolver runs
// (nullListItemErrors in internal/api), so a replaced list never loses one.
func StringList(arg any) []string {
	raw, ok := arg.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(raw))
	for _, v := range raw {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// Int reads an optional Int argument, 0 when absent — Str's integer-typed
// sibling, graduated on the same duplication threshold after the apps, sandbox,
// and webhooks fragments each carried a verbatim `gqlInt` copy.
func Int(args map[string]any, key string) int {
	if v, ok := args[key].(int); ok {
		return v
	}
	return 0
}

// Bool reads an optional Boolean argument, false when absent — Str's
// boolean-typed sibling, for the create verbs that want a plain flag rather
// than BoolPtr's tri-state.
func Bool(args map[string]any, key string) bool {
	v, _ := args[key].(bool)
	return v
}

// PositiveLimit reads a `limit` GraphQL argument for a REJECT-policy list — one
// whose store reads limit <= 0 as "absent" and substitutes its own cap, so a
// bad value must 400 rather than come back as a full page (see
// core.ErrLimitNotPositive for the full rule).
//
// The presence check is the whole point, and Int cannot express it: an omitted
// argument and an explicit 0 are the same int once read, but only one of them
// is legal. graphql-go omits an unset optional arg from the map entirely, which
// is what makes the distinction recoverable here and nowhere downstream.
//
// Absent ⇒ (0, nil), meaning "no caller-supplied cap".
func PositiveLimit(args map[string]any) (int, error) {
	v, ok := args["limit"].(int)
	if !ok {
		return 0, nil
	}
	if v < 1 {
		return 0, core.ErrLimitNotPositive
	}
	return v, nil
}

// PageLimitRange reads an optional `limit` GraphQL argument and validates it
// against [1, core.MaxPageLimit] when explicitly supplied, an explicit zero
// reading as zero's page on a list that takes one (core.ZeroLimit). Absent
// returns (0, false, nil) so resolvers that preserve an unpaged default keep
// it.
func PageLimitRange(args map[string]any, zero core.ZeroLimit) (int, bool, error) {
	return zero.OptionalPageLimit(IntPtr(args, "limit"))
}

// PageLimitOrDefault is PageLimitRange with an absent limit read as
// core.DefaultPageLimit.
func PageLimitOrDefault(args map[string]any, zero core.ZeroLimit) (int, error) {
	return zero.PageLimitOrDefault(IntPtr(args, "limit"))
}

// ClampedLimit reads a `limit` GraphQL argument for a CLAMP-policy list — one
// whose adapter substitutes a real default, so an explicit zero must page like
// REST's `?limit=0` (the one-item PageLimit floor) rather than read as
// omitted. Absent (or a foreign-typed value, which graphql-go never produces
// for an Int argument) ⇒ core.DefaultPageLimit, the same default Page applies;
// present ⇒ core.PageLimit, flooring zero and negatives at one and capping an
// oversized value at core.MaxPageLimit.
//
// It is the clamp counterpart to PositiveLimit: reach for PositiveLimit when
// the verb reads zero as "absent" and would answer the whole list (the
// REJECT-policy lists), and for ClampedLimit when the adapter owns the default
// and the verb always pages (the CLAMP-policy lists). Mixing them up is a
// cross-surface disagreement: the presence-blind
// core.PageLimitOrDefault(gqlutil.Int(...)) reading answers the default page
// for an explicit zero while REST answers one item.
func ClampedLimit(args map[string]any) int {
	v, ok := args["limit"].(int)
	if !ok {
		return core.DefaultPageLimit
	}
	return core.PageLimit(v)
}

// ScopeArg returns fields with every field that takes arg resolving in
// scope(ctx, arg's value) — the context a feature resolves that id in (a
// build source's id scoped to its carrier, ADR097). Fields are copied, never
// changed in place, and a field without arg is returned as is.
func ScopeArg(fields graphql.Fields, arg string, scope func(context.Context, string) (context.Context, error)) graphql.Fields {
	out := make(graphql.Fields, len(fields))
	for name, f := range fields {
		if _, ok := f.Args[arg]; !ok || f.Resolve == nil {
			out[name] = f
			continue
		}
		scoped, resolve := *f, f.Resolve
		scoped.Resolve = func(p graphql.ResolveParams) (any, error) {
			if id, ok := p.Args[arg].(string); ok {
				ctx, err := scope(p.Context, id)
				if err != nil {
					return nil, err
				}
				p.Context = ctx
			}
			return resolve(p)
		}
		out[name] = &scoped
	}
	return out
}

// PresignedDownload is Render's avatar image URL object, `avatarDownload {
// url }` (w1/m648). It is null when the owner has no uploaded avatar: the
// client then draws the default (a Gravatar, else a monogram).
type PresignedDownload struct {
	URL string
}

// PresignedDownloadType is Render's PresignedDownload, shared by every type
// that carries an avatarDownload.
var PresignedDownloadType = graphql.NewObject(graphql.ObjectConfig{
	Name: "PresignedDownload",
	Fields: graphql.Fields{
		"url": ReqStrField(func(d PresignedDownload) any { return d.URL }),
	},
})

// UserRefType is Render's {id, email} user object (w4/391) with the person's
// avatarDownload (w1/m648): who triggered, suspended or resumed something on
// the events feed, and who triggered a deploy (w1/m756). It keeps the name
// the events feed gave it.
var UserRefType = graphql.NewObject(graphql.ObjectConfig{
	Name: "EventUser",
	Fields: graphql.Fields{
		"id":             StrField(func(u core.UserRef) any { return u.ID }),
		"email":          StrField(func(u core.UserRef) any { return u.Email }),
		"avatarDownload": AvatarDownloadField(func(u core.UserRef) core.AvatarOwner { return core.AccountAvatar(u.ID) }),
	},
})

// UserRefField is a user object field of T, null when T names nobody.
func UserRefField[T any](user func(T) *core.UserRef) *graphql.Field {
	return &graphql.Field{Type: UserRefType, Resolve: Field(func(v T) any {
		if u := user(v); u != nil {
			return *u
		}
		return nil
	})}
}

// AvatarDownloadField is the `avatarDownload` field of a type whose source T
// names an avatar owner. Every such field in one document is read in a single
// store query: the resolver names its owner to the document's batch and
// returns a thunk, and graphql-go runs the thunks only after every field of
// the document has resolved. A source that names no owner, or a document with
// no batch wired, reads null.
func AvatarDownloadField[T any](owner func(T) core.AvatarOwner) *graphql.Field {
	return &graphql.Field{
		Type:        PresignedDownloadType,
		Description: "The uploaded avatar image, or null when there is none (the client then shows the default).",
		Resolve: func(p graphql.ResolveParams) (any, error) {
			v, ok := p.Source.(T)
			if !ok {
				return nil, nil
			}
			o := owner(v)
			batch := core.AvatarBatchFrom(p.Context)
			if o.ID == "" || batch == nil {
				return nil, nil
			}
			batch.Add(o)
			return func() (any, error) {
				if url := batch.URL(p.Context, o); url != "" {
					return PresignedDownload{URL: url}, nil
				}
				return nil, nil
			}, nil
		},
	}
}
