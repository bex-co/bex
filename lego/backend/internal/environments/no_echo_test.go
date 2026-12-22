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

package environments

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// noEchoMarker stands for a secret pasted into resourceIds.
const noEchoMarker = "SECRET-MARKER-7f3a"

// A resourceIds entry that is no member kind's id is refused by its index,
// never by its value, on the verb, REST and GraphQL (w34-routine/443).
func TestChangeResourcesNamesTheEntryNotItsValue(t *testing.T) {
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "stack"})
	svc := newService(st)
	e, err := svc.Create(ctxAs("user-a"), "prj-1", "staging")
	if err != nil {
		t.Fatal(err)
	}
	refs := []string{ids.New(ids.Postgres), noEchoMarker}
	for _, add := range []bool{true, false} {
		_, err := svc.ChangeResources(ctxAs("user-a"), e.ID, refs, add)
		if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "resourceIds[1]") || strings.Contains(err.Error(), noEchoMarker) {
			t.Errorf("ChangeResources(add=%v) = %v, want a 400 naming resourceIds[1] without the value", add, err)
		}
	}

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	// POST reads resourceIds from the body, DELETE from the query.
	for method, rec := range map[string]*httptest.ResponseRecorder{
		http.MethodPost:   doREST(t, mux, http.MethodPost, "/v1/environments/"+e.ID+"/resources", `{"resourceIds":["`+noEchoMarker+`"]}`),
		http.MethodDelete: doREST(t, mux, http.MethodDelete, "/v1/environments/"+e.ID+"/resources?resourceIds="+noEchoMarker, ""),
	} {
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "resourceIds[0]") || strings.Contains(rec.Body.String(), noEchoMarker) {
			t.Errorf("REST %s resources = %d %s, want a 400 naming resourceIds[0] without the value", method, rec.Code, rec.Body)
		}
	}

	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: ctxAs("user-a"),
		RequestString:  `mutation($e: String!, $r: String!) { moveEnvironmentResources(environmentId: $e, resourceIds: [$r]) { id } }`,
		VariableValues: map[string]any{"e": e.ID, "r": noEchoMarker}})
	raw, _ := json.Marshal(res.Errors)
	if len(res.Errors) == 0 || strings.Contains(string(raw), noEchoMarker) {
		t.Errorf("GraphQL moveEnvironmentResources errors = %s, want one without the value", raw)
	}
}
