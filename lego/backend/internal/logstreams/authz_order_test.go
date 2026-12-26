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

package logstreams

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// authz_order_test.go pins the authorize-before-validate half of the
// authorize-before-judge contract the sibling resources carry (webhooks'
// create_update_authz_order_test.go): the REST and GraphQL log stream writes
// authorize before judging the surface-required fields (preview/setting
// presence), and the REST resource list authorizes before judging the setting
// filter. An unauthorized caller with a bad body or filter reads the authz
// refusal, never the field's 400 — while an authorized caller still reads
// each field's 400, so the reorder changes nothing past authorization.

// denyAllAuthz refuses every relation: the unauthorized caller for these
// cells. Reads and writes are both refused, so the list head is covered too.
type denyAllAuthz struct{}

func (denyAllAuthz) Check(context.Context, string, string, string) (bool, error) {
	return false, nil
}

type auditCounter struct {
	mu   sync.Mutex
	rows []core.AuditEvent
}

func (a *auditCounter) Record(_ context.Context, ev core.AuditEvent) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.rows = append(a.rows, ev)
	return nil
}

func (a *auditCounter) count() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.rows)
}

func (a *auditCounter) last() core.AuditEvent {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.rows[len(a.rows)-1]
}

// deniedService returns a Service that refuses every relation, with a
// counting audit sink.
func deniedService(t *testing.T) (*Service, *auditCounter) {
	t.Helper()
	svc, _, _ := newTest("scale")
	svc.Base.Authz = denyAllAuthz{}
	sink := &auditCounter{}
	svc.Base.Audit = sink
	return svc, sink
}

func restDo(svc *Service, ctx context.Context, method, path, body string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	req := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	return w
}

func gqlDo(t *testing.T, svc *Service, ctx context.Context, q string) *graphql.Result {
	t.Helper()
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	return graphql.Do(graphql.Params{Schema: schema, RequestString: q, Context: ctx})
}

func TestLogStreamWritesAuthorizeBeforeJudgingRequiredFields(t *testing.T) {
	svc, _ := deniedService(t)
	member := as("member")

	// Every body below is one the adapter refuses with a 400 today; a caller
	// the service would refuse must read that refusal instead.
	for _, tc := range []struct {
		name, method, target, body string
	}{
		{"owner missing preview", http.MethodPut, "/v1/logs/streams/owner/" + testWS, `{}`},
		{"resource missing setting", http.MethodPut, "/v1/logs/streams/resource/" + testSrv, `{}`},
	} {
		if rec := restDo(svc, member, tc.method, tc.target, tc.body); rec.Code == http.StatusBadRequest {
			t.Errorf("denied %s = 400 %s, want the authz refusal, not the field's", tc.name, rec.Body.String())
		}
	}
	// Render's list judges its setting filter before its owners (read live
	// 2026-12-25, w6/422): the answer is the same whichever workspace is
	// named, so it tells the caller nothing of one.
	if rec := restDo(svc, member, http.MethodGet, "/v1/logs/streams/resource?ownerId="+testWS+"&setting=nope", ""); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"invalid setting nope"`) {
		t.Errorf("denied bogus setting filter = %d %s, want Render's 400 invalid setting nope", rec.Code, rec.Body.String())
	}

	// Control: the same caller with a valid body is still refused.
	if rec := restDo(svc, member, http.MethodPut, "/v1/logs/streams/owner/"+testWS, `{"endpoint":"logs.example.com:6514","preview":"send"}`); rec.Code < 400 {
		t.Errorf("denied valid REST owner write = %d, want a refusal", rec.Code)
	}
	if rec := restDo(svc, member, http.MethodPut, "/v1/logs/streams/resource/"+testSrv, `{"setting":"drop"}`); rec.Code < 400 {
		t.Errorf("denied valid REST resource write = %d, want a refusal", rec.Code)
	}
	if rec := restDo(svc, member, http.MethodGet, "/v1/logs/streams/resource?ownerId="+testWS, ""); rec.Code < 400 {
		t.Errorf("denied valid REST list = %d, want a refusal", rec.Code)
	}

	// Control: an authorized caller still reads each field's 400 — the
	// reorder changes nothing past authorization.
	admin, _, _ := newTest("scale")
	actx := as("admin")
	if rec := restDo(admin, actx, http.MethodPut, "/v1/logs/streams/owner/"+testWS, `{}`); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "preview is required") {
		t.Errorf("authorized owner write with no preview = %d %s, want 400 preview is required", rec.Code, rec.Body.String())
	}
	if rec := restDo(admin, actx, http.MethodPut, "/v1/logs/streams/resource/"+testSrv, `{}`); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "setting is required") {
		t.Errorf("authorized resource write with no setting = %d %s, want 400 setting is required", rec.Code, rec.Body.String())
	}
	if rec := restDo(admin, actx, http.MethodGet, "/v1/logs/streams/resource?setting=nope", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("authorized bogus setting filter = %d, want 400", rec.Code)
	}

	// Control: the authorized happy paths still land.
	if rec := restDo(admin, actx, http.MethodPut, "/v1/logs/streams/owner/"+testWS, `{"endpoint":"logs.example.com:6514","preview":"send"}`); rec.Code != http.StatusOK {
		t.Errorf("authorized owner write = %d %s, want 200", rec.Code, rec.Body.String())
	}
	if rec := restDo(admin, actx, http.MethodPut, "/v1/logs/streams/resource/"+testSrv, `{"setting":"drop"}`); rec.Code != http.StatusOK {
		t.Errorf("authorized resource write = %d %s, want 200", rec.Code, rec.Body.String())
	}
}

func TestLogStreamGraphQLMutationAuthorizesBeforeJudgingPreview(t *testing.T) {
	svc, _ := deniedService(t)
	member := as("member")

	res := gqlDo(t, svc, member, `mutation{updateLogStream(ownerId:"`+testWS+`",endpoint:"logs.example.com:6514"){ownerId}}`)
	if len(res.Errors) == 0 {
		t.Fatal("denied owner write with no preview succeeded, want a refusal")
	}
	for _, e := range res.Errors {
		if strings.Contains(e.Message, "preview is required") {
			t.Errorf("denied owner write reads %q, want the authz refusal, not the field's", e.Message)
		}
	}

	// Control: the same caller with a preview is still refused.
	res = gqlDo(t, svc, member, `mutation{updateLogStream(ownerId:"`+testWS+`",endpoint:"logs.example.com:6514",preview:"send"){ownerId}}`)
	if len(res.Errors) == 0 {
		t.Error("denied valid owner write succeeded, want a refusal")
	}

	// Control: an authorized caller still reads the preview 400, and the
	// happy path still lands.
	admin, _, _ := newTest("scale")
	if res := gqlDo(t, admin, as("admin"), `mutation{updateLogStream(ownerId:"`+testWS+`",endpoint:"logs.example.com:6514"){ownerId}}`); len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, "preview is required") {
		t.Errorf("authorized owner write with no preview errors = %+v, want preview is required", res.Errors)
	}
	if res := gqlDo(t, admin, as("admin"), `mutation{updateLogStream(ownerId:"`+testWS+`",endpoint:"logs.example.com:6514",preview:"send"){ownerId}}`); len(res.Errors) != 0 {
		t.Errorf("authorized owner write errors = %+v", res.Errors)
	}
}

func TestLogStreamAuthzHeadsAuditExactlyOnce(t *testing.T) {
	svc, sink := deniedService(t)
	member := as("member")

	// A denied write records its one denial row under the verb, even though
	// the adapter judged nothing.
	if rec := restDo(svc, member, http.MethodPut, "/v1/logs/streams/owner/"+testWS, `{}`); rec.Code == http.StatusBadRequest {
		t.Fatalf("denied owner write = 400, want the authz refusal")
	}
	if n := sink.count(); n != 1 {
		t.Fatalf("denied owner write recorded %d rows, want exactly the denial", n)
	}
	if ev := sink.last(); ev.Verb != AuditVerbPutOwner {
		t.Errorf("denial verb = %q, want %q", ev.Verb, AuditVerbPutOwner)
	}

	// An allowed write records its one row once the write lands: the silent
	// head plus the recording tail audit exactly once.
	admin, _, _ := newTest("scale")
	asink := &auditCounter{}
	admin.Base.Audit = asink
	if rec := restDo(admin, as("admin"), http.MethodPut, "/v1/logs/streams/owner/"+testWS, `{"endpoint":"logs.example.com:6514","preview":"send"}`); rec.Code != http.StatusOK {
		t.Fatalf("authorized owner write = %d, want 200", rec.Code)
	}
	if n := asink.count(); n != 1 {
		t.Fatalf("authorized owner write recorded %d rows, want exactly one", n)
	}
	if ev := asink.last(); ev.Verb != AuditVerbPutOwner {
		t.Errorf("allowed verb = %q, want %q", ev.Verb, AuditVerbPutOwner)
	}
}
