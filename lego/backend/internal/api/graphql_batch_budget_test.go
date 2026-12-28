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
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/graphql-go/graphql/language/visitor"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// budgetServer's schema has one mutation, step(name, ms), that records its start and
// then works for ms milliseconds without watching ctx — the shape of a write
// that cannot be interrupted once dispatched — and one query, ping.
type budgetProbe struct {
	mu      sync.Mutex
	started []string
}

func (p *budgetProbe) record(name string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.started = append(p.started, name)
}

func (p *budgetProbe) names() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.started...)
}

func budgetServer(t *testing.T, budget time.Duration) (*Server, *budgetProbe) {
	t.Helper()
	probe := &budgetProbe{}
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: graphql.Fields{
			"ping": {Type: graphql.String, Resolve: func(graphql.ResolveParams) (any, error) { return "pong", nil }},
		}}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: graphql.Fields{
			"step": {
				Type: graphql.String,
				Args: graphql.FieldConfigArgument{
					"name": {Type: graphql.NewNonNull(graphql.String)},
					"ms":   {Type: graphql.NewNonNull(graphql.Int)},
				},
				Resolve: func(p graphql.ResolveParams) (any, error) {
					name := p.Args["name"].(string)
					probe.record(name)
					time.Sleep(time.Duration(p.Args["ms"].(int)) * time.Millisecond)
					return name, nil
				},
			},
		}}),
	})
	if err != nil {
		t.Fatal(err)
	}
	return &Server{schema: schema, gqlBudget: budget}, probe
}

func stepOp(name string, ms int) string {
	return `{"query":"mutation { step(name: \"` + name + `\", ms: ` + strconv.Itoa(ms) + `) }"}`
}

type wireResult struct {
	Data   map[string]any `json:"data"`
	Errors []struct {
		Message    string         `json:"message"`
		Extensions map[string]any `json:"extensions"`
	} `json:"errors"`
}

func errCode(r wireResult) string {
	if len(r.Errors) == 0 {
		return ""
	}
	code, _ := r.Errors[0].Extensions["code"].(string)
	return code
}

// The a570 failure, at test scale: three mutations sent as one Apollo batch to
// a server whose write deadline sits just above the per-document budget.
// Per-member budgets summed past the write deadline and the client read
// nothing. With one shared deadline the client reads an ordered result per
// member: the completed one keeps its data, the one running at the deadline is
// WRITE_OUTCOME_UNKNOWN, and the one never dispatched is OPERATION_NOT_STARTED
// and never ran (w4/m211).
//
// Each member's slot follows from the sleeps alone, whatever the load: the
// first leaves most of the budget unspent, and the second, which cannot start
// before the first ends, runs far past the deadline. Per-member budgets would
// answer no sooner than the first plus two full budgets, after the write
// deadline at two budgets. The budget is a full second so that a busy host's
// scheduling and the server's own setup fit inside it with room to spare: at
// 300ms the test failed a ship gate under load on code it does not cover.
func TestGraphQLBatchSharesOneBudgetInsideTheWriteDeadline(t *testing.T) {
	const budget = time.Second
	srv, probe := budgetServer(t, budget)
	ts := httptest.NewUnstartedServer(srv.graphqlHandler())
	ts.Config.WriteTimeout = 2 * budget
	ts.Start()
	defer ts.Close()

	body := "[" + stepOp("first", 10) + "," + stepOp("second", 5000) + "," + stepOp("third", 5000) + "]"
	start := time.Now()
	resp, err := ts.Client().Post(ts.URL, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("batch lost its response: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("batch response cut off after %v: %v", time.Since(start), err)
	}
	var results []wireResult
	if err := json.Unmarshal(raw, &results); err != nil || len(results) != 3 {
		t.Fatalf("results = %s (%v), want three ordered slots", raw, err)
	}
	if results[0].Data["step"] != "first" || len(results[0].Errors) != 0 {
		t.Errorf("completed member = %+v, want its data", results[0])
	}
	if got := errCode(results[1]); got != core.CodeWriteOutcomeUnknown {
		t.Errorf("interrupted member code = %q (%+v), want %s", got, results[1], core.CodeWriteOutcomeUnknown)
	}
	if got := errCode(results[2]); got != core.CodeOperationNotStarted || !strings.Contains(results[2].Errors[0].Message, "did not start") {
		t.Errorf("unstarted member = %+v, want %s saying it did not start", results[2], core.CodeOperationNotStarted)
	}
	// The second resolver is still running after its slot was answered; the
	// third must never have been entered.
	time.Sleep(250 * time.Millisecond)
	if got := probe.names(); strings.Join(got, ",") != "first,second" {
		t.Errorf("resolvers started = %v, want first,second only", got)
	}
}

// Members that finish inside the shared budget keep their normal results, in
// order, and an already-expired request dispatches nothing.
func TestGraphQLBatchControls(t *testing.T) {
	t.Run("fast mixed batch", func(t *testing.T) {
		srv, probe := budgetServer(t, time.Second)
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/graphql", strings.NewReader(
			"["+stepOp("a", 1)+`,{"query":"{ ping }"},`+stepOp("b", 1)+"]"))
		srv.graphqlHandler().ServeHTTP(rec, req)
		var results []wireResult
		if err := json.Unmarshal(rec.Body.Bytes(), &results); err != nil || len(results) != 3 {
			t.Fatalf("results = %s (%v)", rec.Body, err)
		}
		if results[0].Data["step"] != "a" || results[1].Data["ping"] != "pong" || results[2].Data["step"] != "b" {
			t.Errorf("results = %+v, want a, pong, b", results)
		}
		if got := probe.names(); strings.Join(got, ",") != "a,b" {
			t.Errorf("started = %v", got)
		}
	})

	t.Run("expired before dispatch", func(t *testing.T) {
		srv, probe := budgetServer(t, time.Second)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/graphql", strings.NewReader("["+stepOp("a", 1)+"]")).WithContext(ctx)
		observations := srv.serveGraphQL(rec, req)
		var results []wireResult
		if err := json.Unmarshal(rec.Body.Bytes(), &results); err != nil || len(results) != 1 {
			t.Fatalf("results = %s (%v)", rec.Body, err)
		}
		if errCode(results[0]) != core.CodeOperationNotStarted || len(observations) != 1 || observations[0].outcome != gqlOutcomeUnavailable {
			t.Errorf("result = %+v observations %+v, want %s / %s", results[0], observations, core.CodeOperationNotStarted, gqlOutcomeUnavailable)
		}
		if got := probe.names(); len(got) != 0 {
			t.Errorf("started = %v, want none", got)
		}
	})

	// On a fake clock: after a stall past 200 ms, the budget and the mutation
	// had both ended, and either could answer (w6/442).
	t.Run("single mutation keeps its own budget and outcome", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			srv, _ := budgetServer(t, 50*time.Millisecond)
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/graphql", strings.NewReader(stepOp("solo", 200)))
			srv.graphqlHandler().ServeHTTP(rec, req)
			var result wireResult
			if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
				t.Fatalf("result = %s (%v)", rec.Body, err)
			}
			if errCode(result) != core.CodeWriteOutcomeUnknown {
				t.Errorf("single timed-out mutation = %+v, want %s", result, core.CodeWriteOutcomeUnknown)
			}
			time.Sleep(200 * time.Millisecond) // the mutation runs to its end, unheard
		})
	})
}

// graphqlBatch is a JSON array of one GraphQL request body per document.
func graphqlBatch(docs ...string) string {
	parts := make([]string, len(docs))
	for i, doc := range docs {
		b, _ := json.Marshal(graphqlRequestBody{Query: doc})
		parts[i] = string(b)
	}
	return "[" + strings.Join(parts, ",") + "]"
}

// A batch costs one rate-limit token per member, as its members would sent
// one by one: one 32-member POST bought 32 documents' work for one token.
func TestGraphQLBatchCostsATokenPerMember(t *testing.T) {
	srv, _ := budgetServer(t, time.Second)
	srv.RateLimiter = NewRateLimiter(1, 40) // one a minute: nothing refills mid-test
	h := srv.RateLimiter.Middleware(srv.graphqlHandler())
	id := core.Identity{Subject: "batcher", Method: "oauth2"}
	post := func(body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/graphql", strings.NewReader(body))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r.WithContext(core.WithIdentity(r.Context(), id)))
		return rec
	}
	ping := `{"query":"{ ping }"}`
	batch := "[" + strings.TrimSuffix(strings.Repeat(ping+",", 32), ",") + "]"

	rec := post(batch)
	var results []wireResult
	if err := json.Unmarshal(rec.Body.Bytes(), &results); rec.Code != http.StatusOK || err != nil || len(results) != 32 || results[31].Data["ping"] != "pong" {
		t.Fatalf("first batch = %d %.200s, want 32 answers", rec.Code, rec.Body)
	}
	if got := rec.Header().Get("RateLimit-Remaining"); got != "8" {
		t.Errorf("RateLimit-Remaining after a 32-member batch = %q, want 8 of 40", got)
	}
	// 8 tokens left: the next 32-member batch is refused whole, before any
	// member runs. It keeps only the token every request is charged.
	rec = post(batch)
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" || !strings.Contains(rec.Body.String(), "RATE_LIMITED") {
		t.Fatalf("second batch = %d %v %s, want 429 RATE_LIMITED with Retry-After", rec.Code, rec.Header(), rec.Body)
	}
	// A single document and a one-member batch still cost one token each.
	for _, body := range []string{ping, "[" + ping + "]"} {
		if rec = post(body); rec.Code != http.StatusOK {
			t.Fatalf("%s = %d %s", body, rec.Code, rec.Body)
		}
	}
	if got := rec.Header().Get("RateLimit-Remaining"); got != "5" {
		t.Errorf("RateLimit-Remaining = %q, want 5: the refused batch took one token", got)
	}
}

type batchValidationCase struct {
	name    string
	docs    []string
	refused int
	want    string
}

func batchValidationCases() []batchValidationCase {
	// An invalid argument value nested 9 deep, of about n bytes: graphql-go
	// prints it twice to name it, at about 16 µs a byte.
	invalidValue := func(n int) string {
		obj := strings.Repeat("{a:", 9) + "1" + strings.Repeat("}", 9) + ","
		return "{ __type(name: [" + strings.Repeat(obj, n/len(obj)) + "]) { name } }"
	}
	repeat := func(n int, doc string) []string {
		docs := make([]string, n)
		for i := range docs {
			docs[i] = doc
		}
		return docs
	}
	// 30 KB and 10,000 errors.
	manyErrors := "{ __typename\n" + strings.Repeat("@a\n", 10000) + "}"
	// A response name repeated 10 times at each of three levels, the leaves
	// with a variable argument: 2.8 s alone.
	overlap := "query($v: Int) { " + strings.Repeat("__schema { "+strings.Repeat("types { "+strings.Repeat("name(a: $v) ", 10)+"} ", 10)+"} ", 10) + "}"
	return []batchValidationCase{{
		name:    "32 invalid 4 KB values",
		docs:    repeat(32, invalidValue(4000)),
		refused: 30,
		want:    "query rejected: the request's argument and default values are larger than 8192 bytes together; pass large inputs as variables",
	}, {
		name:    "an 8 KB invalid value and 30 KB documents of errors",
		docs:    append([]string{invalidValue(8000)}, repeat(5, manyErrors)...),
		refused: 1,
		want:    "query rejected: the request's documents are larger than 131072 bytes together",
	}, {
		name:    "overlapping documents",
		docs:    repeat(9, overlap),
		refused: 9,
		want:    "query rejected: the request's fields that share a response name compare more than 1024 bytes of argument values",
	}}
}

// Each batch draws on one validation budget. Count the documents that actually
// reach graphql-go and verify that every refusal keeps its own result slot.
func TestGraphQLBatchValidationIsBounded(t *testing.T) {
	for _, tc := range batchValidationCases() {
		t.Run(tc.name, func(t *testing.T) {
			srv, _ := scopedKeyServer(t)
			validated := 0
			srv.gqlValidationRules = append(slices.Clone(graphqlValidationRules), func(*graphql.ValidationContext) *graphql.ValidationRuleInstance {
				validated++
				return &graphql.ValidationRuleInstance{VisitorOpts: &visitor.VisitorOptions{}}
			})
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/graphql", strings.NewReader(graphqlBatch(tc.docs...)))
			srv.serveGraphQL(rec, req)
			if want := len(tc.docs) - tc.refused; validated != want {
				t.Errorf("schema validated %d members, want %d", validated, want)
			}
			var results []wireResult
			if err := json.Unmarshal(rec.Body.Bytes(), &results); err != nil || len(results) != len(tc.docs) {
				t.Fatalf("%d results (%v), want one per member", len(results), err)
			}
			for i, r := range results {
				refused := len(r.Errors) > 0 && r.Errors[0].Message == tc.want
				if want := i >= len(results)-tc.refused; refused != want {
					t.Errorf("member %d refused by the expected budget: %t, want %t", i, refused, want)
				}
			}
		})
	}
}

func BenchmarkGraphQLBatchValidation(b *testing.B) {
	for _, tc := range batchValidationCases() {
		b.Run(tc.name, func(b *testing.B) {
			srv, _ := scopedKeyServer(b)
			body := graphqlBatch(tc.docs...)
			for b.Loop() {
				srv.serveGraphQL(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/graphql", strings.NewReader(body)))
			}
		})
	}
}
