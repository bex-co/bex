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
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// queryReader reads one list of the census server with raw queries, the
// list's fixed parameters ahead of each.
type queryReader struct {
	t     *testing.T
	env   *censusEnv
	path  string
	fixed string
}

func newQueryReader(t *testing.T, env *censusEnv, op string) queryReader {
	env.t = t
	tw := env.twin(op)
	return queryReader{t: t, env: env, path: tw.rest, fixed: restQuery(tw).Encode()}
}

func (q queryReader) read(query string) restReply {
	q.t.Helper()
	if q.fixed != "" {
		query = q.fixed + "&" + query
	}
	return q.env.restRaw(q.path, query)
}

func (q queryReader) refuses(query, want string) {
	q.t.Helper()
	if got := q.read(query); got.status != http.StatusBadRequest || got.message != want {
		q.t.Errorf("GET /v1/%s?%s = %d %s, want 400 %q", q.path, query, got.status, got.body, want)
	}
}

// reads fails unless the two queries read alike.
func (q queryReader) reads(query, as string) {
	q.t.Helper()
	if got, want := q.read(query), q.read(as); got.status != want.status || got.body != want.body {
		q.t.Errorf("GET /v1/%s?%s = %d %s, want what %q answers: %d %s", q.path, query, got.status, got.body, as, want.status, want.body)
	}
}

// rows is the ids a query lists.
func (q queryReader) rows(query string) []string {
	q.t.Helper()
	got := q.read(query)
	var doc any
	if err := json.Unmarshal([]byte(got.body), &doc); err != nil || got.status != http.StatusOK {
		q.t.Fatalf("GET /v1/%s?%s = %d %s, want 200", q.path, query, got.status, got.body)
	}
	return rowIDs(q.t, doc)
}

// w6/430: a list Render reads with its filter parser, one that answers an
// undeclared parameter `foo is not a valid field`, reads its query through the
// composed server as Render's live lists do (read 2026-12-27 on the reference
// account, read-only). `;` separates pairs beside `&`; a value is unescaped
// once with the query and once more piece by piece between its commas; an
// escape that does not unescape answers before everything else. limit and
// cursor are read once, and not from a pair a `;` cuts, but on a service's
// events, which reads the first piece of each as it reads a filter. A time
// takes the zone Z alone. bex leaves out of each sentence a value not made of
// an id's characters (ADR006).
func TestRenderListsReadTheirQueryWithRendersFilterParser(t *testing.T) {
	const (
		badEscape = "invalid query string: invalid URL escape"
		badField  = "invalid filter parameter: foo is not a valid field"
		badText   = "invalid query parameter: text must be valid UTF-8 and must not contain NUL"
	)
	site := tenantWebApp("tea-a", "srv-dddddddddddddddddddd", "site")
	site.Spec.Type, site.Spec.Image, site.Spec.Repo, site.Spec.PublishPath = appv1alpha1.TypeStaticSite, "", "https://github.com/acme/site", "dist"
	site.Spec.Headers = []appv1alpha1.StaticHeader{
		{Path: "/*", Name: "Cache-Control", Value: "no-cache, no-store"}, {Path: "/a b", Name: "X-A", Value: "no-cache"}}
	env := newCensusEnv(t, site)

	for _, op := range slices.Sorted(maps.Keys(renderUndeclaredQueryAnswers)) {
		if renderUndeclaredQueryAnswers[op] != undeclaredQueryFilterField {
			continue
		}
		if _, ok := listTwins[op]; !ok {
			t.Errorf("%s is not in listTwins, so nothing pins how it reads its query", op)
			continue
		}
		t.Run(op, func(t *testing.T) {
			q := newQueryReader(t, env, op)
			for _, query := range []string{
				"foo=%zz", "foo=%25zz", "%zz=1", "foo=%", "limit=%zz", "foo=1&bar=a,%25",
				"foo=1;bar=%zz", "type=bogus&foo=%zz", "createdBefore=bogus&startTime=bogus&foo=%25zz",
			} {
				q.refuses(query, badEscape)
			}
			// Before the limit and the cursor, but on the lists that read both
			// before they look their parent up.
			beforePage := map[string]string{"limit=%25zz": badEscape, "cursor=%25zz": badEscape, "limit=abc&foo=%zz": badEscape}
			if renderParentFirstLists[op] != "" {
				beforePage = map[string]string{"limit=%25zz": "invalid limit", "cursor=%25zz": "invalid cursor", "limit=abc&foo=%zz": `invalid limit: "abc"`}
			}
			for query, want := range beforePage {
				q.refuses(query, want)
			}
			for _, query := range []string{"limit=1;foo=1", "foo=1;limit=1", "foo;limit=1", ";foo=1", "limit=1&;foo"} {
				q.refuses(query, badField)
			}
			q.refuses("limi%2574=1", "invalid filter parameter: limi%74 is not a valid field")
			q.refuses("foo%00=1;", badText)
			q.refuses("limit=1;foo=%2500", badText)
			for _, query := range []string{";", ";;", "&;&"} {
				q.reads(query, "")
			}

			if op == "list-events" {
				if rows := q.rows("limit=1;limit=abc"); len(rows) != 1 {
					t.Errorf("limit=1;limit=abc lists %d rows, want 1", len(rows))
				}
				q.reads("limit=%2531", "limit=1")
				q.reads("limit=%252B1", "limit=1")
				q.reads("limit=1,abc", "limit=1")
				q.reads("limit=,1", "")
				q.reads("limit=;limit=1", "")
				q.refuses("limit=%2B1", "invalid limit")
				q.refuses("limit=1%252C2", "invalid limit")
				q.refuses("limit=abc,1", `invalid limit: "abc"`)
				q.refuses("limit=2;cursor=zzz", `invalid cursor: "zzz"`)
				q.refuses("cursor=%256eope", `invalid cursor: "nope"`)
				q.refuses("cursor=zzz,", `invalid cursor: "zzz"`)
				q.reads("cursor=,zzz", "")
			} else {
				for _, query := range []string{"limit=1;", ";limit=1", "limit=1;limit=abc", "limit=abc;", "cursor=zzz;", "limit=1;cursor=zzz"} {
					q.reads(query, "")
				}
				q.reads("limit=1;&limit=2", "limit=2")
				q.reads("limit=%2B1", "limit=1")
				q.refuses("limit=%2531", "invalid limit")
				q.refuses("limit=1,2", "invalid limit")
				q.refuses("cursor=%256eope", "invalid cursor")
			}

			for param := range restFilterParams(t, op) {
				if param == "limit" || param == "cursor" {
					continue
				}
				// A comma escaped twice stays in its piece, which reaches the
				// handler and no store refuses.
				if got := q.read(param + "=a%252Cb"); got.status >= http.StatusInternalServerError {
					t.Errorf("GET /v1/%s?%s=a%%252Cb = %d %s", q.path, param, got.status, got.body)
				}
				if !strings.HasSuffix(param, "Before") && !strings.HasSuffix(param, "After") && !strings.HasSuffix(param, "Time") {
					continue
				}
				unparsed := "invalid filter parameter: could not parse input for field " + param
				for _, value := range []string{"2026-07-09T00:00:00-01:00", "2026-07-09T00:00:00%2B01:00", "2026-07-09T00:00:00%252B01:00", "2026-07-09T00:00:00%252B00:00"} {
					q.refuses(param+"="+value, unparsed)
					q.refuses("limit=1;"+param+"="+value, unparsed)
				}
				q.refuses(param+"=%2562ogus", "invalid filter parameter: could not parse input bogus for field "+param)
				q.reads(param+"=2026-07-09T00%253A00%253A00.5Z", param+"=2026-07-09T00:00:00.5Z")
			}
		})
	}

	// What a filter keeps, once unescaped twice and split at its commas.
	services := newQueryReader(t, env, "list-services")
	api, worker := services.rows("name=api"), services.rows("name=worker")
	if len(api) != 1 || len(worker) != 1 {
		t.Fatalf("name=api lists %v and name=worker %v, want one service each", api, worker)
	}
	for _, query := range []string{"name=%2561pi", "name=api;limit=abc", "limit=100&type=web_service;name=api", "name=api;suspended=not_suspended"} {
		services.reads(query, "name=api")
	}
	services.reads("name=api;name=worker", "name=api,worker")
	services.reads("name=api%2Cworker", "name=api,worker")
	services.refuses("type=web_service;suspended=bogus", "invalid suspended value: bogus. valid values are [suspended, not_suspended]")
	for _, query := range []string{"name=api%252Cworker", "name=api%25252Cworker", "name=%252561pi", "name=api%3Bworker"} {
		if rows := services.rows(query); len(rows) != 0 {
			t.Errorf("GET /v1/services?%s lists %v, want none", query, rows)
		}
	}
	headers := queryReader{t: t, env: env, path: "services/srv-dddddddddddddddddddd/headers"}
	for query, want := range map[string]int{
		"value=no-cache%252C%20no-store": 1, "value=no-cache%252C%252520no-store": 0, "value=no-cache,%20no-store": 1,
		"value=no-cache%252C%20no-store,no-cache": 2, "path=%252Fa%2520b": 1, "path=/a%2Bb": 1, "path=/a%252Bb": 0,
	} {
		if rows := headers.rows(query); len(rows) != want {
			t.Errorf("GET /v1/%s?%s lists %v, want %d headers", headers.path, query, rows, want)
		}
	}
}

// w6/430: every other Render read parses its query as Go's url.ParseQuery
// does, as Render's live reads do (read 2026-12-27 on the reference account,
// read-only): a pair holding a `;` or an escape that does not unescape is
// dropped without a word, the pairs beside it are still judged, a value is
// unescaped once, and a time takes any offset.
func TestRenderReadsOutsideTheFilterParserDropAMalformedPair(t *testing.T) {
	env := newCensusEnv(t)
	for _, op := range slices.Sorted(maps.Keys(listTwins)) {
		answer, answered := renderUndeclaredQueryAnswers[op]
		if op == "list-redis" {
			answer, answered = undeclaredQuerySchemaPath, true
		}
		if answer == undeclaredQueryFilterField {
			continue
		}
		if !answered {
			t.Errorf("%s has no answer to an undeclared parameter", op)
			continue
		}
		t.Run(op, func(t *testing.T) {
			q := newQueryReader(t, env, op)
			for _, query := range []string{
				"foo=1;bar=2", "foo=%zz", "%zz=1", ";", "%", "limit=1;foo=1", "limit=abc;", "cursor=zzz;foo", "limit=%zz",
				"createdBefore=bogus;foo=1", "startTime=bogus;", "startTime=%zz", "endTime=bogus;foo",
			} {
				q.reads(query, "")
			}
			q.reads("limit=1;foo&limit=%2531", "limit=%2531")
			if answer == undeclaredQuerySchemaPath {
				q.refuses("limit=1;foo&bar=1", `could not parse filter parameters: schema: invalid path "bar"`)
				if got := q.read("limit=%2531"); !strings.HasPrefix(got.message, "invalid limit") {
					t.Errorf("GET /v1/%s?limit=%%2531 = %d %s, want the limit refused", q.path, got.status, got.body)
				}
			}
			if op == "list-postgres" || op == "list-key-value" {
				q.reads("createdBefore=2026-07-05T01:00:00%2B01:00", "createdBefore=2026-07-05T00:00:00Z")
			}
		})
	}

	// A required parameter in a dropped pair is missing.
	env.t = t
	for target, want := range map[string]string{
		"logs?ownerId=tea-a;resource=web":                      "ownerId is required",
		"logs?ownerId=tea-a&resource=web;foo=1":                "must specify at least one resource in filters",
		"environments?projectId=" + env.fixture["prj-1"] + ";": "at least one projectID is required",
		"sandboxes?ownerId=tea-a;limit=1":                      "ownerId is required",
	} {
		path, query, _ := strings.Cut(target, "?")
		if got := env.restRaw(path, query); got.status != http.StatusBadRequest || got.message != want {
			t.Errorf("GET /v1/%s = %d %s, want 400 %q", target, got.status, got.body, want)
		}
	}
	// A read that declares no query parameter ignores all of it.
	for _, path := range []string{"services/web", "projects/" + env.fixture["prj-1"], "postgres/" + env.fixture["pg-1"], "owners/tea-a"} {
		want := env.restRaw(path, "")
		for _, query := range []string{"foo=1;bar=2", "foo=%zz", "%zz=1", ";", "%"} {
			if got := env.restRaw(path, query); got.status != http.StatusOK || got.body != want.body {
				t.Errorf("GET /v1/%s?%s = %d %s, want what it answers with no query", path, query, got.status, got.body)
			}
		}
	}
}

// w6/457: a blueprint's syncs and a build source's builds answer through the
// composed server in Render's order (read live 2026-12-28 on ids of nothing,
// read-only): the cursor, the limit, the parent's 404, and only then what the
// filter parser refuses. With a refused query a parent of another workspace
// answers as one that exists nowhere does, and with none it keeps its 403
// (ADR072).
func TestParentFirstListsFindTheirParentBeforeTheyRefuseTheQuery(t *testing.T) {
	const (
		badEscape = "invalid query string: invalid URL escape"
		badField  = "invalid filter parameter: foo is not a valid field"
	)
	env := newCensusEnv(t, tenantBuildSource("tea-b", "bds-dddddddddddddddddddd", "other"))
	parents := map[string]struct {
		path, held, foreign string
		nowhere             []string
		missing             string // the 404, <id> the id
	}{
		"list-blueprint-syncs": {path: "blueprints/<id>/syncs", held: env.fixture["blp-1"], foreign: env.fixture["blp-foreign"],
			nowhere: []string{"exs-c0000000000000000000", "nonexistent"}, missing: "not found: <id>"},
		"list-builds-in-build-source": {path: "build-sources/<id>/builds", held: env.fixture["bds-1"], foreign: "bds-dddddddddddddddddddd",
			nowhere: []string{"bds-c0000000000000000000", "nonexistent"}, missing: "not found"},
	}
	for _, op := range slices.Sorted(maps.Keys(renderParentFirstLists)) {
		list, ok := parents[op]
		if !ok {
			t.Errorf("%s has no parent here, so nothing pins its order", op)
			continue
		}
		t.Run(op, func(t *testing.T) {
			env.t = t
			of := func(id string) queryReader {
				return queryReader{t: t, env: env, path: strings.ReplaceAll(list.path, "<id>", id)}
			}
			notFound := func(id, query string) {
				t.Helper()
				want := strings.ReplaceAll(list.missing, "<id>", id)
				if got := of(id).read(query); got.status != http.StatusNotFound || got.message != want || got.code != "" {
					t.Errorf("GET /v1/%s?%s = %d %s, want 404 %q without a code", of(id).path, query, got.status, got.body, want)
				}
			}

			// The cursor and then the limit, whatever the parent and the rest.
			for _, id := range append([]string{list.held, list.foreign}, list.nowhere...) {
				for _, query := range []string{"cursor=zzz", "cursor=zzz&foo=bar", "foo=%zz&cursor=zzz", "limit=abc&cursor=zzz"} {
					of(id).refuses(query, `invalid cursor: "zzz"`)
				}
				for _, query := range []string{"limit=abc", "limit=abc&foo=bar", "foo=bar&limit=abc", "foo=%zz&limit=abc", "createdBefore=bogus&limit=abc"} {
					of(id).refuses(query, `invalid limit: "abc"`)
				}
				of(id).refuses("limit=101&foo=bar", "invalid limit: too large")
			}

			// Then the parent, and then the query.
			otherLists := core.IssueListCursor(renderCursors["list-owners"].family, "tea-a")
			for query, want := range map[string]string{
				"foo=bar": badField, "limit=0&foo=bar": badField, "limit=1;foo=1": badField, "limit=abc;foo=1": badField,
				"foo=1&cursor=" + otherLists: badField, "createdBefore=bogus": "invalid filter parameter: createdBefore is not a valid field",
				"foo=%zz": badEscape, "foo=%25zz&bar=1": badEscape, "%zz=1": badEscape, "limit=%zz": badEscape, "cursor=%zz": badEscape,
			} {
				of(list.held).refuses(query, want)
				for _, id := range append([]string{list.foreign}, list.nowhere...) {
					notFound(id, query)
				}
			}
			for _, query := range []string{"", "limit=0", "cursor=" + otherLists} {
				for _, id := range list.nowhere {
					notFound(id, query)
				}
				if got := of(list.foreign).read(query); got.status != http.StatusForbidden {
					t.Errorf("GET /v1/%s?%s = %d %s, want 403", of(list.foreign).path, query, got.status, got.body)
				}
			}
		})
	}
}
