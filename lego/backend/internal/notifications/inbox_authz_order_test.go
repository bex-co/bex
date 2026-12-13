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

package notifications

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// inbox_authz_order_test.go pins the inbox authz invariant: GET
// /v1/notifications authorizes can_view before judging its limit argument,
// the way the deploy, jobs, metrics, events, audit, env-groups and webhook
// lists do. An unauthorized caller naming a bad limit reads the authz
// refusal, never the argument's 400 — otherwise the 400/403 split tells an
// unauthorized caller which argument was wrong. An authorized caller still
// reads the limit's 400. GraphQL's notificationInbox already authorizes
// first inside ListNotificationInbox; the pin below keeps the sibling
// projections in agreement.

// denyAllInboxService is the notifications Service behind an authz checker
// that refuses every relation: the unauthorized caller for these cells.
func denyAllInboxService() *Service {
	return &Service{
		Base:  &core.Base{Workspace: fakeWorkspace{"alice": "tea-a"}, Authz: denyAllRelations{}},
		Store: newFakeStore(),
	}
}

type denyAllRelations struct{}

func (denyAllRelations) Check(context.Context, string, string, string) (bool, error) {
	return false, nil
}

func inboxTestCtx() context.Context {
	return core.WithIdentity(context.Background(), core.Identity{Subject: "alice", Method: core.MethodSession, Human: true})
}

func serveInboxREST(svc *Service, ctx context.Context, target string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil).WithContext(ctx))
	return rec
}

// TestRESTInboxAuthorizesBeforeJudgingLimit is the invariant through the real
// REST verb: denied + bad limit => 403, never 400.
func TestRESTInboxAuthorizesBeforeJudgingLimit(t *testing.T) {
	svc := denyAllInboxService()
	ctx := inboxTestCtx()

	badTargets := []string{
		"/v1/notifications?limit=0",
		"/v1/notifications?limit=abc",
		"/v1/notifications?limit=101",
	}
	ran := 0
	for _, target := range badTargets {
		ran++
		rec := serveInboxREST(svc, ctx, target)
		if rec.Code == http.StatusBadRequest {
			t.Errorf("denied GET %s = 400 (%s), want the authz refusal, never 400", target, rec.Body.String())
		}
		if rec.Code != http.StatusForbidden {
			t.Errorf("denied GET %s = %d (%s), want 403", target, rec.Code, rec.Body.String())
		}
	}
	if ran != len(badTargets) {
		t.Fatalf("ran %d denied bad-limit cells, want %d", ran, len(badTargets))
	}

	// Control: the same caller with a valid limit is still refused.
	if rec := serveInboxREST(svc, ctx, "/v1/notifications?limit=1"); rec.Code != http.StatusForbidden {
		t.Errorf("denied valid inbox list = %d (%s), want 403", rec.Code, rec.Body.String())
	}

	// Control: an authorized caller still reads each limit's 400 — the
	// reorder changes nothing past authorization.
	allowed, _, allowedCtx, _, _ := inboxFixture(t)
	ran = 0
	for _, target := range badTargets {
		ran++
		if rec := serveInboxREST(allowed, allowedCtx, target); rec.Code != http.StatusBadRequest {
			t.Errorf("authorized GET %s = %d %s, want 400", target, rec.Code, rec.Body.String())
		}
	}
	if ran != len(badTargets) {
		t.Fatalf("ran %d authorized bad-limit cells, want %d", ran, len(badTargets))
	}
	if rec := serveInboxREST(allowed, allowedCtx, "/v1/notifications?limit=1"); rec.Code != http.StatusOK {
		t.Errorf("authorized valid inbox list = %d %s, want 200", rec.Code, rec.Body.String())
	}
}

// TestGraphQLInboxAuthorizesBeforeJudgingLimit pins the already-correct
// sibling: notificationInbox authorizes inside ListNotificationInbox before
// the limit is judged, so a denied caller naming a bad limit reads the
// authz refusal on GraphQL too.
func TestGraphQLInboxAuthorizesBeforeJudgingLimit(t *testing.T) {
	svc := denyAllInboxService()
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
	})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	res := graphql.Do(graphql.Params{
		Schema: schema, Context: inboxTestCtx(),
		RequestString: `{ notificationInbox(limit: -1) { id } }`,
	})
	if len(res.Errors) == 0 {
		t.Fatal("denied notificationInbox(limit: -1): want an error, got none")
	}
	if msg := res.Errors[0].Message; !strings.Contains(msg, "forbidden") {
		t.Errorf("denied notificationInbox(limit: -1) error = %q, want it to name forbidden, not the argument", msg)
	}
}
