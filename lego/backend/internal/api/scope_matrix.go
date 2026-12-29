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

	"github.com/graphql-go/graphql"
	"github.com/graphql-go/graphql/language/ast"

	"github.com/bex-co/bex/lego/backend/internal/agentsessions"
	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// The gates the three surfaces hold a caller to before a handler runs. What each
// operation requires is apiActions (api_actions.go), read through actionOf.

const (
	maxScopeAuditOpLen = 256
	scopeAuditUnscoped = "workspace:unscoped"
)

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
	action, _ := actionOf(op)
	class := action.class
	err := id.RequireOpClass(class)
	if err == nil && action.writeScope {
		class = core.OpClassWrite
		err = id.RequireOpClass(class)
	}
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

// keyGrantCheck is one operation's grant check, on what it requires of the
// call's target.
type keyGrantCheck struct {
	op     string
	action apiAction
}

// allows reports whether grant holds every action of key, or every action of
// one of the alternatives.
func (c keyGrantCheck) allows(grant core.KeyGrant) bool {
	return grant.Allows(c.action.key...) ||
		slices.ContainsFunc(c.action.orKey, func(set []core.KeyAction) bool { return grant.Allows(set...) })
}

// required is what a refusal names: key, then every alternative's actions.
func (c keyGrantCheck) required() []core.KeyAction {
	out := slices.Clone(c.action.key)
	for _, set := range c.action.orKey {
		for _, a := range set {
			if !slices.Contains(out, a) {
				out = append(out, a)
			}
		}
	}
	return out
}

// newKeyGrantCheck is op's check. serviceID is the call's serviceId argument as
// sent, "" when it has none: GraphQL and MCP name a build source by one too, and
// ids.IsBuildSourceID is how their resolvers tell (core.Base.ScopeBuildSourceID).
func newKeyGrantCheck(op, serviceID string) keyGrantCheck {
	action, _ := actionOf(op)
	action.key = action.keyFor(ids.IsBuildSourceID(serviceID))
	return keyGrantCheck{op: op, action: action}
}

// The checks a scoped key's GraphQL document can need beyond its root fields,
// which are not live operations: a nested secret of a service or of a build
// source (graphQLSensitiveNestedFields), and a nested repository read
// (graphQLGitNestedFields).
var (
	serviceSecretCheck     = keyGrantCheck{op: graphQLSensitiveNestedOp, action: apiAction{key: []core.KeyAction{core.KeyServicesEnv}}}
	buildSourceSecretCheck = keyGrantCheck{op: graphQLBuildSourceSensitiveNestedOp, action: apiAction{key: []core.KeyAction{core.KeyBuildSourcesEnv}}}
	repositoryReadCheck    = keyGrantCheck{op: graphQLGitNestedOp, action: apiAction{key: []core.KeyAction{core.KeyGitView}}}
)

// requireKeyGrant holds an API key to its grant (w9/m496, I6, I7): every op
// must be covered, an op no row of apiActions lists is refused, and a
// grant that cannot be read refuses the request (503) rather than falling
// back to the creator's role. A key whose grant is All passes untouched; its
// own tuples and its creator ceiling (core keyCeiling) decide the rest, as
// for every key. The grant is read once per call, uncached (I8).
func (s *Server) requireKeyGrant(ctx context.Context, ops ...string) error {
	checks := make([]keyGrantCheck, len(ops))
	for i, op := range ops {
		checks[i] = newKeyGrantCheck(op, "")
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
		if grant.Organization != "" && c.action.organizationKey {
			continue
		}
		if !c.allows(grant) {
			s.recordScopeClassDenial(ctx, c.op, keyGrantDenialClass)
			if grant.Organization != "" {
				return organizationKeyRefusal(c.required())
			}
			if c.action.refusesEveryKey() {
				return core.ErrAPIKeyRefused
			}
			return core.NewKeyPermissionDeniedError(c.required())
		}
	}
	return nil
}

// refusesEveryKey reports whether no API key may use a, one with All included.
func (a apiAction) refusesEveryKey() bool {
	return slices.Contains(a.key, core.KeyNoGrant) && !a.keyWithAll
}

// organizationKeyRefusalMessage is what an organization's audit-log key is
// told on any operation without apiAction.organizationKey (w1/169): what the
// key can do, in Render's words for it (render.com/docs/api-keys), instead of a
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
// of an operation id.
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
		if _, known := actionOf(field); known {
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
// selection escalates the document. It is not a live operation —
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
		checks := graphqlKeyGrantChecksFrom(&s.schema, fragments, ops, operationName, variables)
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
		rootFields := graphQLRootFields(&s.schema, op)
		if rootFields == nil || op.SelectionSet == nil {
			continue
		}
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

// graphQLRootFields are the fields op's root type declares, nil when the
// schema lacks that type.
func graphQLRootFields(schema *graphql.Schema, op *ast.OperationDefinition) graphql.FieldDefinitionMap {
	root := schema.QueryType()
	if op.Operation == gqlTypeMutation {
		root = schema.MutationType()
	}
	if root == nil {
		return nil
	}
	return root.Fields()
}

// graphQLReturnsBuildSource reports whether a root field answers with a build
// source or a list of them. The secrets nested under such a field are the build
// source's, and a service's under any other.
func graphQLReturnsBuildSource(field *graphql.FieldDefinition) bool {
	return field != nil && graphql.GetNamed(field.Type).String() == "BuildSource"
}

func graphqlKeyGrantChecksFrom(schema *graphql.Schema, fragments map[string]*ast.FragmentDefinition, ops []*ast.OperationDefinition, operationName string, variables map[string]any) []keyGrantCheck {
	var checks []keyGrantCheck
	var needsServiceNested, needsBuildSourceNested, needsGitNested bool
	for _, op := range selectedGraphQLOperations(ops, operationName) {
		defaults := graphqlVarDefaultStrings(op)
		kind := graphQLOperationKind(op)
		rootFields := graphQLRootFields(schema, op)
		var fields []*ast.Field
		collectGraphQLTopLevelFields(op.SelectionSet, fragments, map[string]bool{}, &fields)
		for _, f := range fields {
			opName := "GQL " + kind + "." + f.Name.Value
			checks = append(checks, newKeyGrantCheck(opName, graphqlFieldStringArg(f, "serviceId", variables, defaults)))
			// envVars/secretFiles return {envVar}/{secretFile} envelope wrappers
			// whose root op already enforces the target-kind env-view grant;
			// skip nested escalation so a bds- target is not also charged services.env.view.
			if f.Name.Value != "envVars" && f.Name.Value != "secretFiles" && walkGraphQLNested(f.SelectionSet, graphQLSensitiveNestedFields, fragments, map[string]bool{}, 0) {
				if graphQLReturnsBuildSource(rootFields[f.Name.Value]) {
					needsBuildSourceNested = true
				} else {
					needsServiceNested = true
				}
			}
			needsGitNested = needsGitNested || walkGraphQLNested(f.SelectionSet, graphQLGitNestedFields, fragments, map[string]bool{}, 0)
		}
	}
	if needsServiceNested {
		checks = append(checks, serviceSecretCheck)
	}
	if needsBuildSourceNested {
		checks = append(checks, buildSourceSecretCheck)
	}
	if needsGitNested {
		checks = append(checks, repositoryReadCheck)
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

func graphqlFieldStringArg(f *ast.Field, argName string, variables map[string]any, defaults map[string]string) string {
	for _, arg := range f.Arguments {
		if arg == nil || arg.Name == nil || arg.Name.Value != argName {
			continue
		}
		switch v := arg.Value.(type) {
		case *ast.StringValue:
			return v.Value
		case *ast.Variable:
			if v.Name == nil {
				return ""
			}
			if raw, ok := variables[v.Name.Value]; ok {
				s, _ := raw.(string)
				return s
			}
			return defaults[v.Name.Value]
		}
	}
	return ""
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
		serviceID := ""
		if action, _ := actionOf(op); action.buildSourceKey != nil { // args can be megabytes
			serviceID = mcpServiceIDArg(args)
		}
		return s.requireKeyGrantChecks(ctx, []keyGrantCheck{newKeyGrantCheck(op, serviceID)})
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
	if action, _ := actionOf(op); action.class != core.OpClassRead && action.class != core.OpClassWrite {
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
