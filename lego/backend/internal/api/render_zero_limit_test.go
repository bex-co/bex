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
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// TestEveryPinnedListAnswersAZeroLimit holds renderZeroLimits to the pinned
// contract: every operation that declares `limit` has Render's answer to a
// zero, a re-pin that adds one fails here until it is classified, and a row
// names a list that still takes a limit. A refused zero carries its
// sentence; a taken one carries none.
func TestEveryPinnedListAnswersAZeroLimit(t *testing.T) {
	contract, err := renderContractOnce()
	if err != nil {
		t.Fatal(err)
	}
	pinned := map[string]bool{}
	for op, query := range contract.allowedQuery {
		if _, ok := query["limit"]; ok && op.OperationID != "" {
			pinned[op.OperationID] = true
		}
	}
	for op := range pinned {
		if _, ok := renderZeroLimits[op]; !ok {
			t.Errorf("%s takes a limit and renderZeroLimits does not say what it answers a zero", op)
		}
	}
	for op, zero := range renderZeroLimits {
		if !pinned[op] {
			t.Errorf("renderZeroLimits[%q] names a list that takes no limit in the pinned contract; drop it", op)
		}
		if zero.read == "" {
			t.Errorf("renderZeroLimits[%q] records no read", op)
		}
		if zero.taken() == (zero.refusal != "") {
			t.Errorf("renderZeroLimits[%q]: a refused zero names its sentence and a taken one none", op)
		}
	}
}

// TestRenderZeroLimitsLowerTheMinimumOnlyWhereAListTakesOne is the widening
// rule TestRenderQueryMaximumsOnlyWiden holds for maxima: the loaded contract
// admits a zero `limit` on exactly the lists renderZeroLimits says take one,
// and every other list keeps Render's pinned minimum of 1.
func TestRenderZeroLimitsLowerTheMinimumOnlyWhereAListTakesOne(t *testing.T) {
	pristine, err := openapi3.NewLoader().LoadFromData(renderOpenAPISource)
	if err != nil {
		t.Fatal(err)
	}
	contract, err := renderContractOnce()
	if err != nil {
		t.Fatal(err)
	}
	for _, op := range slices.Sorted(maps.Keys(renderZeroLimits)) {
		item, operation := findRenderOperation(t, pristine, op)
		loadedItem, loadedOperation := findRenderOperation(t, contract.document, op)
		original, loaded := queryParameterSchema(item, operation, "limit"), queryParameterSchema(loadedItem, loadedOperation, "limit")
		if original == nil || original.Min == nil || *original.Min != 1 || loaded == nil || loaded.Min == nil {
			t.Errorf("%s: limit's minimum is not Render's 1 upstream, or the loaded contract dropped it", op)
			continue
		}
		want := 1.0
		if renderZeroLimits[op].taken() {
			want = 0
		}
		if *loaded.Min != want {
			t.Errorf("%s: the loaded limit's minimum is %g, want %g", op, *loaded.Min, want)
		}
		if (loaded.Max == nil) != (original.Max == nil) || (renderQueryMaximumCompatibility[op] == nil && *loaded.Max != *original.Max) {
			t.Errorf("%s: lowering limit's minimum moved its maximum", op)
		}
	}
}

// restRows is one REST list read: its status, the ids and cursors of its
// rows, and the body.
type restRows struct {
	status  int
	ids     []string
	cursors []string
	body    string
}

func (e *censusEnv) restRows(path string, q url.Values) restRows {
	e.t.Helper()
	target := "/v1/" + path
	if len(q) > 0 {
		target += "?" + q.Encode()
	}
	rec := do(e.t, e.handlerFor(path), http.MethodGet, target, testToken, "")
	out := restRows{status: rec.Code, body: rec.Body.String()}
	if rec.Code != http.StatusOK {
		return out
	}
	var doc any
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		e.t.Fatalf("GET %s: %v", target, err)
	}
	out.ids = rowIDs(e.t, doc)
	rows, _ := doc.([]any)
	for _, row := range rows {
		m, _ := row.(map[string]any)
		cursor, _ := m["cursor"].(string)
		out.cursors = append(out.cursors, cursor)
	}
	return out
}

// zeroLimitUnreached is the served lists that take a zero whose REST read the
// census server cannot answer, each with where its zero is pinned instead.
var zeroLimitUnreached = map[string]string{
	"list-owner-audit-logs":        "the census server wires no audit store: audit TestAuditLogsAnswerAZeroLimitWithNoRow",
	"list-organization-audit-logs": "the census server wires no audit store: audit TestAuditLogsAnswerAZeroLimitWithNoRow",
	"list-resource-log-streams":    "the census server configures no log streams: logstreams TestResourceLogStreamsAnswerAZeroLimitWithEveryRow",
}

// TestRESTListsAnswerAZeroLimitAsRendersDo is w6/m1164's pin through the
// composed server: every served list that takes a zero (renderZeroLimits)
// answers `limit=0`, and `-0`, `00` and `+0` as Render's parser reads them,
// with 200 and Render's answer for that list. Services answer no row; every
// other list answers each row a page of 100 holds (the fixtures hold fewer,
// and fewer than the 1000 a history reads), in the paged order, and a cursor
// beside the zero reads on from that row. A malformed cursor is judged as it
// is beside any other limit. Twenty-five more Key Value stores, databases and
// build sources than the default page of 20 show a zero is not read as an
// absent limit.
func TestRESTListsAnswerAZeroLimitAsRendersDo(t *testing.T) {
	const extra = 25
	var objects []client.Object
	created := time.Date(2026, 7, 9, 0, 0, 0, 0, time.UTC)
	for i := range extra {
		name := fmt.Sprintf("bulk-%02d", i)
		kv, db := censusDatastore("tea-a", name, created)
		objects = append(objects, kv, db, tenantBuildSource("tea-a", ids.New(ids.BuildSource), name))
	}
	env := newCensusEnv(t, objects...)
	bulk := map[string]bool{"list-key-value": true, "list-postgres": true, "list-build-sources": true}

	for _, op := range slices.Sorted(maps.Keys(listTwins)) {
		zero := renderZeroLimits[op]
		if !zero.taken() {
			continue
		}
		t.Run(op, func(t *testing.T) {
			env.t = t
			tw := env.twin(op)
			query := func(pairs ...string) url.Values {
				q := url.Values{}
				for k, v := range tw.restFixed {
					q.Set(k, v)
				}
				for i := 0; i < len(pairs); i += 2 {
					q.Set(pairs[i], pairs[i+1])
				}
				return q
			}
			all := env.restRows(tw.rest, query("limit", "100"))
			if reason := zeroLimitUnreached[op]; reason != "" {
				if all.status == http.StatusOK {
					t.Fatalf("the census server answers it now (%s): remove it from zeroLimitUnreached", reason)
				}
				return
			}
			if all.status != http.StatusOK {
				t.Fatalf("GET limit=100 = %d %s", all.status, all.body)
			}
			want := all.ids
			if zero.rows == core.ZeroEmpty {
				if len(all.ids) == 0 {
					t.Fatal("the fixture holds no row, so an empty answer proves nothing")
				}
				want = []string{}
			}
			for _, spelling := range []string{"0", "-0", "00", "+0"} {
				if op == "list-events" {
					// Its limit is unescaped twice, so a `+` is escaped twice (w6/430).
					spelling = url.QueryEscape(spelling)
				}
				got := env.restRows(tw.rest, query("limit", spelling))
				if got.status != http.StatusOK || !slices.Equal(got.ids, want) {
					t.Errorf("GET limit=%s = %d %v (%s), want 200 %v", spelling, got.status, got.ids, got.body, want)
				}
			}
			if bulk[op] {
				if len(want) <= core.DefaultPageLimit {
					t.Errorf("a zero read %d rows, want every one of more than the default page of %d", len(want), core.DefaultPageLimit)
				}
				if unpaged := env.restRows(tw.rest, query()); len(unpaged.ids) != core.DefaultPageLimit {
					t.Errorf("an absent limit read %d rows, want the default page of %d", len(unpaged.ids), core.DefaultPageLimit)
				}
			}
			if len(all.cursors) >= 2 && all.cursors[0] != "" {
				rest := env.restRows(tw.rest, query("limit", "100", "cursor", all.cursors[0]))
				after := env.restRows(tw.rest, query("limit", "0", "cursor", all.cursors[0]))
				wantAfter := rest.ids
				if zero.rows == core.ZeroEmpty {
					wantAfter = []string{}
				}
				if after.status != http.StatusOK || !slices.Equal(after.ids, wantAfter) {
					t.Errorf("GET limit=0&cursor=%s = %d %v, want 200 %v", all.cursors[0], after.status, after.ids, wantAfter)
				}
			}
			malformed, paged := env.restRows(tw.rest, query("limit", "0", "cursor", "!!not-a-cursor")),
				env.restRows(tw.rest, query("limit", "5", "cursor", "!!not-a-cursor"))
			if malformed.status != paged.status || (paged.status != http.StatusOK && malformed.body != paged.body) {
				t.Errorf("a malformed cursor beside a zero = %d %s, beside limit=5 = %d %s; want the same judgment",
					malformed.status, malformed.body, paged.status, paged.body)
			}
		})
	}

	// The Workflows stub answers its [] to a zero, as Render's /workflows does.
	env.t = t
	if got := env.restRows("workflows", url.Values{"limit": {"0"}}); got.status != http.StatusOK || len(got.ids) != 0 {
		t.Errorf("GET /v1/workflows?limit=0 = %d %s, want 200 []", got.status, got.body)
	}
}
