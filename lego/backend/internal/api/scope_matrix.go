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
	"net/http"
	"slices"
	"strings"

	"github.com/graphql-go/graphql/language/ast"

	"github.com/bex-co/bex/lego/backend/internal/agentsessions"
	"github.com/bex-co/bex/lego/backend/internal/core"
)

// Operation ids are stable, checked-in names:
//
//	REST <ServeMux pattern>     e.g. "REST GET /v1/services/{id}"
//	GQL Query.<field> / GQL Mutation.<field>
//	MCP <tool name>
//
// classifiedOps (scope_matrix_ops.go) is the exhaustive table. An unclassified
// live operation fails the guard test; at runtime it fails closed as write.

const (
	maxScopeAuditOpLen = 256
	scopeAuditUnscoped = "workspace:unscoped"
)

// lookupScopeClass returns the classified class for op. ok is false when the
// operation is missing from the table — callers must fail closed.
func lookupScopeClass(op string) (string, bool) {
	class, ok := classifiedOps[op]
	return class, ok
}

// defaultScopeClass is the mechanical default: REST GET/HEAD, GraphQL Query,
// and MCP list_/get_ tools are read; everything else is write. Mint and
// sensitive reveals are listed in scopeClassOverrides.
func defaultScopeClass(op string) string {
	switch {
	case strings.HasPrefix(op, "REST GET "), strings.HasPrefix(op, "REST HEAD "):
		return core.OpClassRead
	case strings.HasPrefix(op, "GQL Query."):
		return core.OpClassRead
	case strings.HasPrefix(op, "MCP "):
		name := strings.TrimPrefix(op, "MCP ")
		if strings.HasPrefix(name, "list_") || strings.HasPrefix(name, "get_") {
			return core.OpClassRead
		}
		return core.OpClassWrite
	default:
		return core.OpClassWrite
	}
}

// gateScopeClass is the class the dispatch gate enforces for op: its
// classified entry, or write when op is missing from the table (fail closed).
func gateScopeClass(op string) string {
	if class, ok := lookupScopeClass(op); ok {
		return class
	}
	return core.OpClassWrite
}

func classifiedClass(op string) string {
	if class, ok := scopeClassOverrides[op]; ok {
		return class
	}
	return defaultScopeClass(op)
}

// requireScopeClass is the one shared checker the three surfaces call. An API
// key is held to its grant (requireKeyGrant); other exempt identities
// (sessions and machine credentials, per CapabilityExempt) pass. A platform
// OAuth client is held to the granular matrix like any other human delegation:
// a platform client without a granular grant is refused, not passed
// (TestScopeClassExemptions pins the 403). Refusals are audited; allows are
// not (volume).
func (s *Server) requireScopeClass(ctx context.Context, op string) error {
	if op == "" {
		return nil
	}
	id, ok := core.IdentityFrom(ctx)
	if !ok {
		return nil
	}
	if id.IsAPIKey() {
		return s.requireKeyGrant(ctx, op)
	}
	if id.CapabilityExempt() {
		return nil
	}
	class := gateScopeClass(op)
	err := id.RequireOpClass(class)
	if err != nil && cloudAgentsScopeCovers(id, op) {
		err = nil
	}
	if err != nil {
		s.recordScopeClassDenial(ctx, op, class)
		return err
	}
	return nil
}

// keyGrantDenialClass is the class an audited grant refusal names.
const keyGrantDenialClass = "api_key_permission"

// keyGrantPseudoOps are the checks a scoped key's GraphQL document can need
// beyond its root fields, which are not live operations: a nested secret
// field (graphQLSensitiveNestedFields, a service's or build source's envVar
// or secretFile), and a nested repository read (graphQLGitNestedFields).
var keyGrantPseudoOps = map[string][]core.KeyAction{
	graphQLSensitiveNestedOp:            {core.KeyServicesEnv},
	graphQLBuildSourceSensitiveNestedOp: {core.KeyBuildSourcesEnv},
	graphQLGitNestedOp:                  {core.KeyGitView},
}

// keyGrantCheck is one operation's grant check: a key passes when it holds
// every action of need, or every action of one of the alternatives.
type keyGrantCheck struct {
	op   string
	need []core.KeyAction
	alt  [][]core.KeyAction
}

// allows reports whether grant satisfies need or any alternative set.
func (c keyGrantCheck) allows(grant core.KeyGrant) bool {
	if grant.Allows(c.need...) {
		return true
	}
	return slices.ContainsFunc(c.alt, func(set []core.KeyAction) bool { return grant.Allows(set...) })
}

// required is what a refusal names: need, then every alternative's actions.
func (c keyGrantCheck) required() []core.KeyAction {
	out := slices.Clone(c.need)
	for _, set := range c.alt {
		for _, a := range set {
			if !slices.Contains(out, a) {
				out = append(out, a)
			}
		}
	}
	return out
}

func newKeyGrantCheck(op string, buildSource bool) keyGrantCheck {
	return keyGrantCheck{op: op, need: keyGrantActionsForOp(op, buildSource), alt: keyPermissionAlternatives[op]}
}

func keyGrantActionsForOp(op string, buildSource bool) []core.KeyAction {
	if buildSource {
		if need, ok := buildSourceKeyPermissionOps[op]; ok {
			return need
		}
	}
	if need, ok := keyPermissionOps[op]; ok {
		return need
	}
	if need, ok := keyGrantPseudoOps[op]; ok {
		return need
	}
	return []core.KeyAction{core.KeyNoGrant}
}

func isBuildSourceTargetID(raw string) bool {
	return strings.HasPrefix(strings.TrimSpace(raw), "bds-")
}

// requireKeyGrant holds an API key to its grant (w9/m496, I6, I7): every op
// must be covered, an op missing from keyPermissionOps is refused, and a
// grant that cannot be read refuses the request (503) rather than falling
// back to the creator's role. A key whose grant is All passes untouched; its
// own tuples and its creator ceiling (core keyCeiling) decide the rest, as
// for every key. The grant is read once per call, uncached (I8).
func (s *Server) requireKeyGrant(ctx context.Context, ops ...string) error {
	checks := make([]keyGrantCheck, len(ops))
	for i, op := range ops {
		checks[i] = newKeyGrantCheck(op, false)
	}
	return s.requireKeyGrantChecks(ctx, checks)
}

func (s *Server) requireKeyGrantChecks(ctx context.Context, checks []keyGrantCheck) error {
	grant, err := s.scopeBase().KeyGrant(ctx)
	if err != nil {
		return err
	}
	if grant.All {
		return nil
	}
	for _, c := range checks {
		if grant.Organization != "" && organizationKeyOps[c.op] {
			continue
		}
		if !c.allows(grant) {
			s.recordScopeClassDenial(ctx, c.op, keyGrantDenialClass)
			if grant.Organization != "" {
				return organizationKeyRefusal(c.required())
			}
			return core.NewKeyPermissionDeniedError(c.required())
		}
	}
	return nil
}

// organizationKeyRefusalMessage is what an organization's audit-log key is
// told on any operation outside organizationKeyOps (w1/169): what the key can
// do, in Render's words for it (render.com/docs/api-keys), instead of a
// catalog permission no org key can hold ("none" where any workspace key
// passes).
const organizationKeyRefusalMessage = "this audit log API key can only read audit logs for its organization and its workspaces: " +
	"GET /v1/organizations/{orgId}/audit-logs and GET /v1/owners/{ownerId}/audit-logs"

// organizationKeyRefusal is a scoped key's refusal (403
// api_key_permission_denied, the same required list) with the org key's message.
func organizationKeyRefusal(need []core.KeyAction) error {
	denied := core.NewKeyPermissionDeniedError(need)
	return core.NewForbiddenError(denied.Code, organizationKeyRefusalMessage, denied.Params)
}

// organizationKeyOps is every operation an organization's audit-log key may
// call (w1/m657, ADR115 D11): Render's two audit-log reads, "read-only access
// to audit logs for your organization and all of its workspaces". It is the
// whole list, not a grant: the key's grant covers no catalog action, so every
// other operation, a new one included, refuses it as an out-of-grant call,
// and the two verbs decide it by its org (core.Base.AuthorizeOrganizationAuditLog,
// AuthorizeWorkspaceAuditLog).
var organizationKeyOps = map[string]bool{
	"REST GET /v1/organizations/{orgId}/audit-logs": true,
	"REST GET /v1/owners/{ownerId}/audit-logs":      true,
}

func (s *Server) recordScopeClassDenial(ctx context.Context, op, class string) {
	base := s.scopeBase()
	if base == nil {
		return
	}
	resource := scopeAuditUnscoped
	if tenantID, ok := base.Tenant(ctx); ok && tenantID != "" {
		resource = core.WorkspaceObject(tenantID)
	}
	ev := core.AuditEvent{
		Verb:     core.AuditVerbScopeClass,
		Resource: resource,
		Target:   boundScopeOp(op + " " + class),
		Outcome:  core.AuditDenied,
		At:       base.Now(),
	}
	if id, ok := core.IdentityFrom(ctx); ok {
		ev.Caller, ev.CallerMethod = id.Subject, id.CallerMethod()
		id.AttachOAuthProvenance(&ev)
	}
	core.RecordAuditEvent(ctx, base.Audit, ev)
}

func (s *Server) scopeBase() *core.Base {
	if s == nil {
		return nil
	}
	if s.Apps != nil {
		return s.Apps.Base
	}
	if s.APIKeys != nil {
		return s.APIKeys.Base
	}
	return nil
}

func boundScopeOp(op string) string {
	return core.BoundText(strings.TrimSpace(op), maxScopeAuditOpLen)
}

func (s *Server) withScopeClassREST(mux *http.ServeMux, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if id, ok := core.IdentityFrom(r.Context()); ok && id.CapabilityExempt() && !id.IsAPIKey() {
			next.ServeHTTP(w, r)
			return
		}
		_, pattern := mux.Handler(r)
		if pattern != "" {
			if err := s.requireScopeClass(r.Context(), "REST "+pattern); err != nil {
				core.WriteErr(w, err)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// graphqlTopLevelOps returns GQL Query.x / GQL Mutation.x for each top-level
// field of the selected operation. Parse failures return nil so graphql.Do
// reports the canonical parse error. Introspection meta-fields (__schema) are
// omitted — they are always read-class and not in the table.
func graphqlTopLevelOps(query, operationName string) []string {
	fragments, ops, ok := parseGraphQLDocument(query)
	if !ok {
		return nil
	}
	return graphqlTopLevelOpsFrom(fragments, ops, operationName)
}

// graphqlTopLevelOpsFrom is the AST form used when the document was already
// parsed for telemetry / cost (one parse per request). With no operationName,
// every operation in the document is walked so a multi-op document cannot
// sneak a write past a read-only scope check.
func graphqlTopLevelOpsFrom(fragments map[string]*ast.FragmentDefinition, ops []*ast.OperationDefinition, operationName string) []string {
	var out []string
	for _, op := range selectedGraphQLOperations(ops, operationName) {
		collectGraphQLTopLevel(op.SelectionSet, fragments, graphQLOperationKind(op), map[string]bool{}, &out)
	}
	return out
}

// selectedGraphQLOperations applies the same named-op / multi-op rules the
// scope gate and nested-sensitive walk share.
func selectedGraphQLOperations(ops []*ast.OperationDefinition, operationName string) []*ast.OperationDefinition {
	if operationName == "" {
		return ops
	}
	if op := selectGraphQLOperation(ops, operationName); op != nil {
		return []*ast.OperationDefinition{op}
	}
	return nil
}

// graphQLOperationKind maps an AST operation to the GQL Query./Mutation. prefix
// used by classifiedOps.
func graphQLOperationKind(op *ast.OperationDefinition) string {
	if op != nil && op.Operation == gqlTypeMutation {
		return "Mutation"
	}
	return "Query"
}

// collectGraphQLTopLevel appends the operation's top-level fields in document
// order. It reads each fragment once, at its first spread: a later spread of
// the same fragment would only repeat fields already collected, and reading
// it again at every spread would grow with the number of spread paths, not
// with the document's size. It runs before the cost gate, so it must not
// depend on it for its own bound.
func collectGraphQLTopLevel(sel *ast.SelectionSet, fragments map[string]*ast.FragmentDefinition, kind string, read map[string]bool, out *[]string) {
	var fields []*ast.Field
	collectGraphQLTopLevelFields(sel, fragments, read, &fields)
	for _, f := range fields {
		*out = append(*out, "GQL "+kind+"."+f.Name.Value)
	}
}

// graphqlOperationDims derives the two BOUNDED telemetry dimensions of a
// GraphQL document (w3/m84): the operation label and its type. Operation names
// are client-chosen, so the label is not the document's name but its first
// top-level field, and only when classifiedOps — the CI-generated table of every
// operation the schema actually has — knows it. An anonymous, unparseable, or
// introspection-only document is "other", which is what keeps a hostile client
// from minting a series per request.
func graphqlOperationDims(query, operationName string) (operation, opType string) {
	fragments, ops, ok := parseGraphQLDocument(query)
	if !ok {
		return gqlOperationOther, gqlTypeQuery
	}
	return graphqlOperationDimsFrom(fragments, ops, operationName)
}

// graphqlOperationDimsFrom is the AST form used when the document was already
// parsed for cost / scope (one parse per request).
func graphqlOperationDimsFrom(fragments map[string]*ast.FragmentDefinition, ops []*ast.OperationDefinition, operationName string) (operation, opType string) {
	operation, opType = gqlOperationOther, gqlTypeQuery
	op := selectGraphQLOperation(ops, operationName)
	if op == nil {
		return operation, opType
	}
	switch op.Operation {
	case gqlTypeMutation, gqlTypeSubscription:
		opType = op.Operation
	}
	var fields []string
	collectGraphQLTopLevel(op.SelectionSet, fragments, graphQLOperationKind(op), map[string]bool{}, &fields)
	for _, field := range fields {
		if _, known := lookupScopeClass(field); known {
			_, name, _ := strings.Cut(field, ".")
			return name, opType
		}
	}
	return operation, opType
}

// selectGraphQLOperation picks the operation graphql.Do will execute: the named
// one when the request names it, otherwise the document's first.
func selectGraphQLOperation(ops []*ast.OperationDefinition, operationName string) *ast.OperationDefinition {
	for _, op := range ops {
		if operationName == "" || (op.Name != nil && op.Name.Value == operationName) {
			return op
		}
	}
	return nil
}

// graphQLSensitiveNestedFields are nested GraphQL field names whose resolvers
// return secret values (apps/graphql.go Service.envVar / Service.secretFile).
// Selecting any of them escalates the document to OpClassSensitive regardless
// of the root's class (w4/m106). Keys-only projections (envVarKeys,
// secretFileNames) are intentionally absent so masked lists stay read-class.
//
// Option (a): walk the selection set and escalate — keeps the root matrix and
// telemetry label cardinality unchanged. Env-group and datastore secret reads
// stay root fields (already OpClassSensitive); they do not nest value reveals
// under a below-sensitive root.
var graphQLSensitiveNestedFields = map[string]struct{}{
	"envVar":     {},
	"secretFile": {},
}

// graphQLGitNestedFields are the nested fields a Service and a BuildSource read
// their repository's commits through. A scoped key needs git.view for them, as
// for the root repository reads (repos, repoBranches). They are not sensitive:
// a Viewer reads them.
var graphQLGitNestedFields = map[string]struct{}{
	"repoCommits": {},
	"repoCommit":  {},
}

// graphQLGitNestedOp is the audit target when a scoped key's document selects
// one of graphQLGitNestedFields without git.view.
const graphQLGitNestedOp = "GQL Nested.gitSelection"

// graphQLSensitiveNestedOp is the audit target when a nested sensitive
// selection escalates the document. It is not a live classifiedOps key —
// RequireOpClass is called directly for OpClassSensitive.
const (
	graphQLSensitiveNestedOp            = "GQL Nested.sensitiveSelection"
	graphQLBuildSourceSensitiveNestedOp = "GQL Nested.buildSourceSensitiveSelection"
)

func (s *Server) requireGraphQLScopeFrom(ctx context.Context, fragments map[string]*ast.FragmentDefinition, ops []*ast.OperationDefinition, operationName string, variables map[string]any) error {
	id, ok := core.IdentityFrom(ctx)
	if !ok {
		return nil
	}
	ops = s.declaredGraphQLOperations(fragments, ops)
	if id.IsAPIKey() {
		// Every top-level field of every selected operation, and a nested
		// secret or commit read anywhere in them, against one read of the
		// grant: a batch cannot slip a refused field past a permitted one.
		// Operations whose serviceId targets a bds-… build source require buildsources.* grants
		// (w36/m835 t003, w34-routine/051).
		checks := graphqlKeyGrantChecksFrom(fragments, ops, operationName, variables)
		return s.requireKeyGrantChecks(ctx, checks)
	}
	if id.CapabilityExempt() {
		return nil
	}
	for _, op := range graphqlTopLevelOpsFrom(fragments, ops, operationName) {
		if err := s.requireScopeClass(ctx, op); err != nil {
			return err
		}
	}
	if !graphQLSelectsSensitiveNested(fragments, ops, operationName) {
		return nil
	}
	if err := id.RequireOpClass(core.OpClassSensitive); err != nil {
		s.recordScopeClassDenial(ctx, graphQLSensitiveNestedOp, core.OpClassSensitive)
		return err
	}
	return nil
}

// declaredGraphQLOperations is ops with each operation's top-level fields
// narrowed to the ones its root type declares (w37/003). A root field the
// schema does not have runs no resolver: graphql.Do refuses the document
// "Cannot query field … on type …" in validation, whoever asks, as Render's
// schema does. Held to the scope gate, it told a scoped key to "create a key
// with All" for a typo, and a bex.read token that a misspelt mutation needs
// bex.write, and audited a denial. Every declared field beside it, and every
// nested selection under one, is still checked, so naming an unknown field
// does not carry a real one past the gate. An operation whose root type the
// schema lacks (a schema not built yet) is kept whole: unsure is closed.
func (s *Server) declaredGraphQLOperations(fragments map[string]*ast.FragmentDefinition, ops []*ast.OperationDefinition) []*ast.OperationDefinition {
	var out []*ast.OperationDefinition
	for i, op := range ops {
		root := s.schema.QueryType()
		if op.Operation == gqlTypeMutation {
			root = s.schema.MutationType()
		}
		if root == nil || op.SelectionSet == nil {
			continue
		}
		rootFields := root.Fields()
		var fields []*ast.Field
		collectGraphQLTopLevelFields(op.SelectionSet, fragments, map[string]bool{}, &fields)
		declared := make([]ast.Selection, 0, len(fields))
		for _, f := range fields {
			if _, ok := rootFields[f.Name.Value]; ok {
				declared = append(declared, f)
			}
		}
		if len(declared) == len(fields) {
			continue
		}
		if out == nil {
			out = slices.Clone(ops)
		}
		narrowed, selections := *op, *op.SelectionSet
		selections.Selections = declared
		narrowed.SelectionSet = &selections
		out[i] = &narrowed
	}
	if out == nil {
		return ops
	}
	return out
}

func graphqlKeyGrantChecksFrom(fragments map[string]*ast.FragmentDefinition, ops []*ast.OperationDefinition, operationName string, variables map[string]any) []keyGrantCheck {
	var checks []keyGrantCheck
	var needsServiceNested, needsBuildSourceNested, needsGitNested bool
	for _, op := range selectedGraphQLOperations(ops, operationName) {
		defaults := graphqlVarDefaultStrings(op)
		kind := graphQLOperationKind(op)
		var fields []*ast.Field
		collectGraphQLTopLevelFields(op.SelectionSet, fragments, map[string]bool{}, &fields)
		for _, f := range fields {
			opName := "GQL " + kind + "." + f.Name.Value
			targetBDS := false
			if _, multiplexed := buildSourceKeyPermissionOps[opName]; multiplexed {
				if sid, ok := graphqlFieldStringArg(f, "serviceId", variables, defaults); ok && isBuildSourceTargetID(sid) {
					targetBDS = true
				}
			}
			checks = append(checks, newKeyGrantCheck(opName, targetBDS))
			// envVars/secretFiles return {envVar}/{secretFile} envelope wrappers
			// whose root op already enforces the target-kind env-view grant;
			// skip nested escalation so a bds- target is not also charged services.env.view.
			if f.Name.Value != "envVars" && f.Name.Value != "secretFiles" && walkGraphQLNested(f.SelectionSet, graphQLSensitiveNestedFields, fragments, map[string]bool{}, 0) {
				if f.Name.Value == "buildSource" || f.Name.Value == "buildSources" {
					needsBuildSourceNested = true
				} else {
					needsServiceNested = true
				}
			}
			needsGitNested = needsGitNested || walkGraphQLNested(f.SelectionSet, graphQLGitNestedFields, fragments, map[string]bool{}, 0)
		}
	}
	if needsServiceNested {
		checks = append(checks, newKeyGrantCheck(graphQLSensitiveNestedOp, false))
	}
	if needsBuildSourceNested {
		checks = append(checks, newKeyGrantCheck(graphQLBuildSourceSensitiveNestedOp, false))
	}
	if needsGitNested {
		checks = append(checks, newKeyGrantCheck(graphQLGitNestedOp, false))
	}
	return checks
}

func collectGraphQLTopLevelFields(sel *ast.SelectionSet, fragments map[string]*ast.FragmentDefinition, read map[string]bool, out *[]*ast.Field) {
	if sel == nil {
		return
	}
	for _, s := range sel.Selections {
		switch n := s.(type) {
		case *ast.Field:
			if n.Name == nil || strings.HasPrefix(n.Name.Value, "__") {
				continue
			}
			*out = append(*out, n)
		case *ast.InlineFragment:
			collectGraphQLTopLevelFields(n.SelectionSet, fragments, read, out)
		case *ast.FragmentSpread:
			if n.Name == nil || read[n.Name.Value] {
				continue
			}
			frag, ok := fragments[n.Name.Value]
			if !ok {
				continue
			}
			read[n.Name.Value] = true
			collectGraphQLTopLevelFields(frag.SelectionSet, fragments, read, out)
		}
	}
}

func graphqlVarDefaultStrings(op *ast.OperationDefinition) map[string]string {
	if op == nil || len(op.VariableDefinitions) == 0 {
		return nil
	}
	out := map[string]string{}
	for _, vd := range op.VariableDefinitions {
		if vd == nil || vd.Variable == nil || vd.Variable.Name == nil {
			continue
		}
		if sv, ok := vd.DefaultValue.(*ast.StringValue); ok {
			out[vd.Variable.Name.Value] = sv.Value
		}
	}
	return out
}

func graphqlFieldStringArg(f *ast.Field, argName string, variables map[string]any, defaults map[string]string) (string, bool) {
	for _, arg := range f.Arguments {
		if arg == nil || arg.Name == nil || arg.Name.Value != argName {
			continue
		}
		switch v := arg.Value.(type) {
		case *ast.StringValue:
			return v.Value, true
		case *ast.Variable:
			if v.Name == nil {
				return "", false
			}
			if raw, ok := variables[v.Name.Value]; ok {
				s, ok := raw.(string)
				return s, ok
			}
			if def, ok := defaults[v.Name.Value]; ok {
				return def, true
			}
		}
	}
	return "", false
}

// graphQLSelectsSensitiveNested reports whether any selected operation's
// selection set (including fragments) names a field in
// graphQLSensitiveNestedFields. Same multi-op / named-op rules as
// graphqlTopLevelOpsFrom so a nested secret cannot hide in an unnamed
// sibling operation.
func graphQLSelectsSensitiveNested(fragments map[string]*ast.FragmentDefinition, ops []*ast.OperationDefinition, operationName string) bool {
	read := map[string]bool{}
	for _, op := range selectedGraphQLOperations(ops, operationName) {
		if walkGraphQLNested(op.SelectionSet, graphQLSensitiveNestedFields, fragments, read, 0) {
			return true
		}
	}
	return false
}

// maxGraphQLSensitiveWalkDepth bounds the walk's nesting. depth counts fields
// and inline fragments only, as graphql_cost.go's walk does: a fragment spread
// adds none in either, so the cost limiter (gqlMaxDepth, 15) bounds this depth
// for every document it admits. A selection the walk stops reading at the cap
// counts as a match: a part it has not read cannot be called clean.
const maxGraphQLSensitiveWalkDepth = 64

// walkGraphQLNested reports whether sel selects a field in names at any depth.
// It reads each fragment once, at its first spread, and records it in read,
// which also stops a spread cycle. A later spread of a fragment already read is skipped: its fields were all read and found
// clean, or the walk would have returned true; one still being read is read
// in full by the spread that started it. Reading the fragment again at every
// spread would grow with the number of spread paths, not with the document's
// size.
func walkGraphQLNested(sel *ast.SelectionSet, names map[string]struct{}, fragments map[string]*ast.FragmentDefinition, read map[string]bool, depth int) bool {
	if sel == nil {
		return false
	}
	if depth > maxGraphQLSensitiveWalkDepth {
		return true
	}
	for _, s := range sel.Selections {
		switch n := s.(type) {
		case *ast.Field:
			if n.Name == nil || strings.HasPrefix(n.Name.Value, "__") {
				continue
			}
			if _, ok := names[n.Name.Value]; ok {
				return true
			}
			if walkGraphQLNested(n.SelectionSet, names, fragments, read, depth+1) {
				return true
			}
		case *ast.InlineFragment:
			if walkGraphQLNested(n.SelectionSet, names, fragments, read, depth+1) {
				return true
			}
		case *ast.FragmentSpread:
			if n.Name == nil {
				continue
			}
			name := n.Name.Value
			if read[name] {
				continue
			}
			frag, ok := fragments[name]
			if !ok {
				continue
			}
			read[name] = true
			if walkGraphQLNested(frag.SelectionSet, names, fragments, read, depth) {
				return true
			}
		}
	}
	return false
}

func (s *Server) requireMCPScope(ctx context.Context, tool string, args json.RawMessage) error {
	if tool == "" {
		return nil
	}
	op := "MCP " + tool
	if id, ok := core.IdentityFrom(ctx); ok && id.IsAPIKey() {
		targetBDS := false
		if _, multiplexed := buildSourceKeyPermissionOps[op]; multiplexed {
			targetBDS = isBuildSourceTargetID(mcpServiceIDArg(args))
		}
		return s.requireKeyGrantChecks(ctx, []keyGrantCheck{{op: op, need: keyGrantActionsForOp(op, targetBDS)}})
	}
	return s.requireScopeClass(ctx, op)
}

func mcpServiceIDArg(args json.RawMessage) string {
	if len(args) == 0 {
		return ""
	}
	var obj struct {
		ServiceID string `json:"serviceId"`
	}
	if err := json.Unmarshal(args, &obj); err != nil {
		return ""
	}
	return obj.ServiceID
}

// cloudAgentsScopeCovers reports whether bex.cloud_agents (ADR094 D9) satisfies
// op: only a read or write operation of the cloud-agents MCP toolset, less its
// workspace-admin tools, which need bex.write. It is a capability narrowing,
// not a grant: OpenFGA still decides every verb, and a sensitive or mint
// operation never rides this scope.
func cloudAgentsScopeCovers(id core.Identity, op string) bool {
	if class := gateScopeClass(op); class != core.OpClassRead && class != core.OpClassWrite {
		return false
	}
	if !core.ContainsScope(id.CanonicalScopes, core.ScopeCloudAgents) {
		return false
	}
	tool, isMCP := strings.CutPrefix(op, "MCP ")
	if !isMCP || slices.Contains(agentsessions.CloudAgentsAdminTools, tool) {
		return false
	}
	_, inToolset := mcpToolsets[ToolsetCloudAgents][tool]
	return inToolset
}
