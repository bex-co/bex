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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// timedServer's schema has three queries named after real classified
// operations, so each gets its own label, and each takes the time given.
func timedServer(t *testing.T, took map[string]time.Duration) (*Server, *prometheus.Registry) {
	t.Helper()
	fields := graphql.Fields{}
	for name, d := range took {
		fields[name] = &graphql.Field{Type: graphql.String, Resolve: func(graphql.ResolveParams) (any, error) {
			time.Sleep(d)
			return name, nil
		}}
	}
	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: fields})})
	if err != nil {
		t.Fatal(err)
	}
	reg := prometheus.NewRegistry()
	return &Server{schema: schema, OriginMetrics: NewOriginMetrics(reg)}, reg
}

// graphqlSeries is one series of the operation histogram.
type graphqlSeries struct {
	count uint64
	sum   time.Duration
}

// observedGraphQL reads the operation histogram, keyed operation/type/outcome.
func observedGraphQL(t *testing.T, reg *prometheus.Registry) map[string]graphqlSeries {
	t.Helper()
	families, err := reg.Gather()
	if err != nil {
		t.Fatalf("gather: %v", err)
	}
	out := map[string]graphqlSeries{}
	for _, family := range families {
		if family.GetName() != "bex_api_graphql_operation_duration_seconds" {
			continue
		}
		for _, metric := range family.GetMetric() {
			labels := map[string]string{}
			for _, pair := range metric.GetLabel() {
				labels[pair.GetName()] = pair.GetValue()
			}
			h := metric.GetHistogram()
			out[labels["operation"]+"/"+labels["type"]+"/"+labels["outcome"]] = graphqlSeries{
				count: h.GetSampleCount(),
				sum:   time.Duration(h.GetSampleSum() * float64(time.Second)),
			}
		}
	}
	return out
}

func postGraphQL(h http.Handler, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/graphql", strings.NewReader(body)))
	return rec
}

// The members of a batch run one after another. Timed whole under its first
// member, a batch led by a 1 ms `user` credited `user` with its 0.3 s
// neighbours, which is how the 7-day table ranked `user` first (w22/m1090).
// Each member is now its own observation, under its own operation, of its own
// time. The clock is synctest's: on a loaded machine the 100 ms member took
// 247 ms and 962 ms of real time, which reads as a neighbour's.
func TestGraphQLBatchMembersAreTimedUnderTheirOwnOperations(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		srv, reg := timedServer(t, map[string]time.Duration{
			"user":                      0,
			"workspaces":                100 * time.Millisecond,
			"workspaceBillingReadiness": 200 * time.Millisecond,
		})
		rec := postGraphQL(srv.graphqlHandler(), graphqlBatch(`{ user }`, `{ workspaces }`, `{ workspaceBillingReadiness }`))
		if rec.Code != http.StatusOK {
			t.Fatalf("batch = %d %s", rec.Code, rec.Body)
		}
		got := observedGraphQL(t, reg)
		if len(got) != 3 {
			t.Fatalf("series = %v, want one per member", got)
		}
		for _, tc := range []struct {
			operation string
			min, max  time.Duration
		}{
			{"user", 0, 100 * time.Millisecond},
			{"workspaces", 100 * time.Millisecond, 200 * time.Millisecond},
			{"workspaceBillingReadiness", 200 * time.Millisecond, 300 * time.Millisecond},
		} {
			s, ok := got[tc.operation+"/"+gqlTypeQuery+"/"+gqlOutcomeOK]
			if !ok || s.count != 1 {
				t.Errorf("%s: series %+v (all: %v), want one ok observation", tc.operation, s, got)
				continue
			}
			if s.sum < tc.min || s.sum >= tc.max {
				t.Errorf("%s took %v, want its own time in [%v, %v)", tc.operation, s.sum, tc.min, tc.max)
			}
		}
	})
}

// A single operation is one observation, timed from the start of the request,
// as it always was.
func TestGraphQLSingleOperationIsObservedAsBefore(t *testing.T) {
	srv, reg := timedServer(t, map[string]time.Duration{"workspaceBillingReadiness": 50 * time.Millisecond})
	if rec := postGraphQL(srv.graphqlHandler(), `{"query":"{ workspaceBillingReadiness }"}`); rec.Code != http.StatusOK {
		t.Fatalf("single = %d %s", rec.Code, rec.Body)
	}
	got := observedGraphQL(t, reg)
	s := got["workspaceBillingReadiness/"+gqlTypeQuery+"/"+gqlOutcomeOK]
	if len(got) != 1 || s.count != 1 || s.sum < 50*time.Millisecond {
		t.Errorf("series = %v, want one ok observation of at least 50ms", got)
	}
}

// A member that fails validation is observed under its own operation with its
// own outcome, and neither changes its neighbours' outcomes; one the schema
// does not have folds to "other".
func TestGraphQLBatchMemberOutcomesAreTheirOwn(t *testing.T) {
	srv, reg := timedServer(t, map[string]time.Duration{"user": 0, "workspaces": 0})
	rec := postGraphQL(srv.graphqlHandler(), graphqlBatch(`{ user }`, `{ workspaces { id } }`, `{ notAField }`, `{ user }`))
	if rec.Code != http.StatusOK {
		t.Fatalf("batch = %d %s", rec.Code, rec.Body)
	}
	want := map[string]uint64{
		"user/" + gqlTypeQuery + "/" + gqlOutcomeOK:                      2,
		"workspaces/" + gqlTypeQuery + "/" + gqlOutcomeInvalid:           1,
		gqlOperationOther + "/" + gqlTypeQuery + "/" + gqlOutcomeInvalid: 1,
	}
	got := observedGraphQL(t, reg)
	if len(got) != len(want) {
		t.Errorf("series = %v, want %v", got, want)
	}
	for key, count := range want {
		if got[key].count != count {
			t.Errorf("%s: %d observations, want %d (all: %v)", key, got[key].count, count, got)
		}
	}
}

// A batch the rate limiter refuses runs no member, so no member is observed:
// the refusal is one "other" observation, as any request refused before a
// document runs.
func TestGraphQLRateLimitedBatchIsOneRefusal(t *testing.T) {
	srv, reg := timedServer(t, map[string]time.Duration{"user": 0, "workspaces": 0})
	srv.RateLimiter = NewRateLimiter(1, 2) // one a minute: nothing refills mid-test
	h := srv.RateLimiter.Middleware(srv.graphqlHandler())
	id := core.Identity{Subject: "batcher", Method: "oauth2"}
	r := httptest.NewRequest(http.MethodPost, "/graphql", strings.NewReader(graphqlBatch(`{ user }`, `{ workspaces }`, `{ user }`)))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r.WithContext(core.WithIdentity(r.Context(), id)))
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("batch = %d %s, want 429", rec.Code, rec.Body)
	}
	got := observedGraphQL(t, reg)
	if s := got[gqlOperationOther+"/"+gqlTypeQuery+"/"+gqlOutcomeRejected]; len(got) != 1 || s.count != 1 {
		t.Errorf("series = %v, want one %s observation", got, gqlOutcomeRejected)
	}
}
