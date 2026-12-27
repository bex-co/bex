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
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/graphql-go/graphql/language/ast"

	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
)

// signed_out_invites.go is w10/m1207: a signed-out invitee's sign-up page
// names the workspace (organization) they were invited to, as Render's
// sign-up page reads teamInvite(code) (orgInvite(code)) without a session.
// The emailed token is the only credential such a request carries, so the
// invite previews answer it outside the auth gate, in their signed-out form
// (members.SignedOutInvitePreview), and nothing else does:
//
//   - REST POST /v1/invites/preview with no credential;
//   - POST /graphql with no credential, when the document is one query whose
//     root selects only the two previews, run against a schema that holds
//     nothing else.
//
// A request that presents a credential, good or bad, goes through the gate as
// before, and reads the signed-in preview. Both signed-out paths sit behind
// the shared limiter, which keys a request with no identity on its client
// address, and the GraphQL one reads at most signedOutGraphQLBodyLimit bytes
// before deciding.

// signedOutGraphQLBodyLimit bounds what a credential-less GraphQL request may
// make the server read before the gate refuses it. The dashboard's preview
// document with its variables is a few hundred bytes.
const signedOutGraphQLBodyLimit = 4 << 10

// signedOutGraphQLPreviews is the most preview fields one signed-out document
// may select: one of each kind. Aliases would otherwise let one request look
// up dozens of tokens.
const signedOutGraphQLPreviews = 2

// signedOutGraphQLValueBytes is the most argument and default values one
// signed-out document may write out: a token for each preview, with room. The
// dashboard passes its token as a variable.
const signedOutGraphQLValueBytes = 256

// signedOutGraphQLRootFields are the root fields a signed-out document may
// select.
var signedOutGraphQLRootFields = map[string]bool{
	"workspaceInvitePreview":    true,
	"organizationInvitePreview": true,
	"__typename":                true,
}

// withSignedOut sends a request that presents no credential to signedOut and
// every other request to gated. presentedCredential is the gate's own reading
// of a request, so the two cannot disagree on which requests carry one.
func withSignedOut(gated, signedOut http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if presentedCredential(r).kind != "" {
			gated.ServeHTTP(w, r)
			return
		}
		signedOut.ServeHTTP(w, r)
	})
}

// newSignedOutSchema is the schema a signed-out GraphQL document runs
// against: the members feature's two previews and nothing else.
func (s *Server) newSignedOutSchema() (graphql.Schema, error) {
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: s.Members.SignedOutGraphQLQuery()}),
	})
	if err != nil {
		return schema, err
	}
	gqlutil.NilOnError(&schema)
	return schema, nil
}

// signedOutGraphQLHandler answers a credential-less POST /graphql whose
// document only previews invites, from schema; any other credential-less
// request goes on to gated with its body intact, where the auth gate answers
// it 401 as before.
func (s *Server) signedOutGraphQLHandler(schema graphql.Schema, gated http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		raw, err := io.ReadAll(io.LimitReader(r.Body, signedOutGraphQLBodyLimit+1))
		r.Body = io.NopCloser(io.MultiReader(bytes.NewReader(raw), r.Body))
		var body graphqlRequestBody
		if err != nil || len(raw) > signedOutGraphQLBodyLimit || json.Unmarshal(raw, &body) != nil {
			gated.ServeHTTP(w, r)
			return
		}
		doc, ok := signedOutInvitePreviewDocument(body)
		if !ok {
			gated.ServeHTTP(w, r)
			return
		}
		result := s.runGraphQLOn(r.Context(), schema, body, doc, nil)
		result.Errors = sanitizeGraphQLErrors(r.Context(), result.Errors, false)
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(result)
		operation, opType := graphqlOperationDimsFrom(nil, operationDefinitions(doc), body.OperationName)
		s.OriginMetrics.observeGraphQL(operation, opType, graphqlResultOutcome(r.Context(), result.Errors), time.Since(start))
	})
}

// signedOutInvitePreviewDocument parses body's document and admits it only
// when it is one query operation, with no fragments, whose root selects
// nothing but the invite previews (at most signedOutGraphQLPreviews of them)
// and __typename, and which keeps to the query budgets of graphql_cost.go
// (signedOutGraphQLValueBytes of its values).
func signedOutInvitePreviewDocument(body graphqlRequestBody) (*ast.Document, bool) {
	if checkGraphQLText(body.Query) != nil {
		return nil, false
	}
	doc, err := parseGraphQL(body.Query)
	if err != nil || len(doc.Definitions) != 1 {
		return nil, false
	}
	op, ok := doc.Definitions[0].(*ast.OperationDefinition)
	if !ok || op.Operation != ast.OperationTypeQuery || op.SelectionSet == nil {
		return nil, false
	}
	previews := 0
	for _, selection := range op.SelectionSet.Selections {
		field, ok := selection.(*ast.Field)
		if !ok || field.Name == nil || !signedOutGraphQLRootFields[field.Name.Value] {
			return nil, false
		}
		if field.Name.Value != "__typename" {
			previews++
		}
	}
	if previews == 0 || previews > signedOutGraphQLPreviews {
		return nil, false
	}
	budget := &gqlBudget{valueBytes: gqlMaxRequestValueBytes - signedOutGraphQLValueBytes}
	if validateGraphQLComplexityParsed(nil, []*ast.OperationDefinition{op}, budget) != nil {
		return nil, false
	}
	return doc, true
}
