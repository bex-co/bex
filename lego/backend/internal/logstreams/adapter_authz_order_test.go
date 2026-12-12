/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
limitations under the License.
*/

package logstreams

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// denyOther refuses every relation on objects outside the test workspace, so a
// list naming an unreadable owner exercises the authz path. The shared roles
// fake lets every member read, which cannot discriminate authz from validation
// on a list.
type denyOther struct{}

func (denyOther) Check(ctx context.Context, subject, relation, object string) (bool, error) {
	if strings.HasSuffix(object, "tea-other") {
		return false, nil
	}
	return roles{}.Check(ctx, subject, relation, object)
}

// Authorization runs before input validation on every log stream surface: a
// caller who may not act gets 401/403/404 even when the request body or query
// is also invalid. The service methods already order this way; these tests pin
// the REST and GraphQL adapters to the same order.

func serveREST(svc *Service, method, target, body string, ctxOf string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, target, nil)
	} else {
		r = httptest.NewRequest(method, target, strings.NewReader(body))
	}
	if ctxOf != "" {
		r = r.WithContext(as(ctxOf))
	} else {
		r = r.WithContext(as("member"))
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	return w
}

func TestAdaptersAuthorizeWritesBeforeRequiringFields(t *testing.T) {
	svc, _, _ := newTest("scale")

	if w := serveREST(svc, http.MethodPut, "/v1/logs/streams/owner/"+testWS, `{}`, "member"); w.Code != http.StatusForbidden {
		t.Errorf("member PUT owner with no preview = %d, want 403", w.Code)
	}
	if w := serveREST(svc, http.MethodPut, "/v1/logs/streams/resource/"+testSrv, `{}`, "member"); w.Code != http.StatusForbidden {
		t.Errorf("member PUT resource with no setting = %d, want 403", w.Code)
	}

	mutation := svc.GraphQLMutation()["updateLogStream"]
	out, err := mutation.Resolve(graphql.ResolveParams{
		Args:    map[string]any{"ownerId": testWS},
		Context: as("member"),
	})
	if out != nil || !errors.Is(err, core.ErrForbidden) {
		t.Errorf("member updateLogStream with no preview = %v, %v; want forbidden", out, err)
	}
}

func TestAdaptersAuthorizeListsBeforeValidatingFilters(t *testing.T) {
	svc, _, _ := newTest("scale")
	svc.Base.Authz = denyOther{}

	w := serveREST(svc, http.MethodGet, "/v1/logs/streams/resource?ownerId=tea-other&setting=bogus", "", "admin")
	if w.Code == http.StatusBadRequest {
		t.Errorf("unreadable owner with a bad setting filter = 400, want the authz refusal")
	}
}

func TestAdaptersStillRefuseBadInputForAuthorizedCallers(t *testing.T) {
	svc, _, _ := newTest("scale")

	if w := serveREST(svc, http.MethodPut, "/v1/logs/streams/owner/"+testWS, `{}`, "admin"); w.Code != http.StatusBadRequest {
		t.Errorf("admin PUT owner with no preview = %d, want 400", w.Code)
	}
	if w := serveREST(svc, http.MethodPut, "/v1/logs/streams/resource/"+testSrv, `{}`, "admin"); w.Code != http.StatusBadRequest {
		t.Errorf("admin PUT resource with no setting = %d, want 400", w.Code)
	}
	if w := serveREST(svc, http.MethodGet, "/v1/logs/streams/resource?ownerId="+testWS+"&setting=bogus", "", "admin"); w.Code != http.StatusBadRequest {
		t.Errorf("admin list with a bad setting filter = %d, want 400", w.Code)
	}

	mutation := svc.GraphQLMutation()["updateLogStream"]
	if _, err := mutation.Resolve(graphql.ResolveParams{
		Args:    map[string]any{"ownerId": testWS},
		Context: as("admin"),
	}); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("admin updateLogStream with no preview = %v, want a bad request", err)
	}
}
