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
	"net/http"
	"slices"
	"strings"
	"testing"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestRenderServiceAndPostgresListsJudgeTheirFiltersAsRendersDo is Render's
// live read of GET /services' env, suspended and type and GET /postgres'
// suspended and includeReplicas (2026-12-25, w6/401) through the composed
// server.
//
// /services refuses an env or suspended value outside Render's, a blank,
// padded or capitalised one included, with 400 `invalid runtime: <v>. valid
// runtimes are [...]` and `invalid suspended value: <v>. valid values are
// [...]`, after an undeclared parameter and a time filter that does not
// parse, beside a region in the order the query names them, and before a
// limit, a cursor and the other filters. It drops a type it does not know and,
// with none left, lists every service but the cron jobs.
//
// /postgres takes exactly one suspended value, blanks dropped, and refuses
// anything else with `invalid value for suspended: [<pieces>]` after the
// cursor and the limit and before the workspace and the other filters. It
// reads the last comma-separated piece of includeReplicas, a blank one as
// none sent, and refuses one strconv.ParseBool does not take with its schema
// decoder's sentence, beside an undeclared parameter and a time filter that
// does not parse, whose refusals it counts.
//
// Every answer repeats a value only when it is made of an id's characters or
// is one of the filter's own (ADR006).
func TestRenderServiceAndPostgresListsJudgeTheirFiltersAsRendersDo(t *testing.T) {
	cron := tenantWebApp("tea-a", "crn-aaaaaaaaaaaaaaaaaaaa", "nightly")
	cron.Spec.Type, cron.Spec.Schedule, cron.Spec.Command = appv1alpha1.TypeCronJob, "0 * * * *", "echo ok"
	site := tenantWebApp("tea-a", "srv-dddddddddddddddddddd", "site")
	site.Spec.Type, site.Spec.Repo, site.Spec.Image, site.Spec.PublishPath = appv1alpha1.TypeStaticSite, "https://github.com/bex-co/example", "", "dist"
	env := newCensusEnv(t, cron, site)
	env.t = t
	answers := func(path, query string, status int, message string) {
		t.Helper()
		if got := env.restRaw(path, query); got.status != status || got.message != message {
			t.Errorf("GET /v1/%s?%s = %d %s, want %d %q", path, query, got.status, got.body, status, message)
		}
	}
	// answersFirst: the refusal query answers alone answers beside filter too.
	answersFirst := func(path, query, filter string) {
		t.Helper()
		want := env.restRaw(path, query)
		if want.status < 400 {
			t.Fatalf("GET /v1/%s?%s = %d %s, want a refusal", path, query, want.status, want.body)
		}
		for _, sent := range []string{query + "&" + filter, filter + "&" + query} {
			if got := env.restRaw(path, sent); got.status != want.status || got.message != want.message {
				t.Errorf("GET /v1/%s?%s = %d %s, want %d %s", path, sent, got.status, got.body, want.status, want.body)
			}
		}
	}
	ok := func(path, query string) {
		t.Helper()
		if got := env.restRaw(path, query); got.status != http.StatusOK {
			t.Errorf("GET /v1/%s?%s = %d %s, want 200", path, query, got.status, got.body)
		}
	}

	// GET /services: env and suspended.
	const runtimes, suspendedValues = ". valid runtimes are [docker, python, ruby, node, elixir, go, rust, image]",
		". valid values are [suspended, not_suspended]"
	for filter, cases := range map[string]map[string]string{
		"env": {
			"env=bogus": "invalid runtime: bogus", "env=static": "invalid runtime: static",
			"env=Docker": "invalid runtime", "env=%20docker": "invalid runtime", "env=docker%20": "invalid runtime",
			"env=a%20b": "invalid runtime", "env=%3Cx%3E": "invalid runtime", "env=sk-live-M1214MARKER": "invalid runtime",
			"env=": "invalid runtime: ", "env": "invalid runtime: ", "env=docker,": "invalid runtime: ",
			"env=,": "invalid runtime: ", "env=docker&env=": "invalid runtime: ",
			"env=docker,bogus": "invalid runtime: bogus", "env=bogus,venus": "invalid runtime: bogus",
			"env=docker&env=bogus": "invalid runtime: bogus", "env=bogus&env=docker": "invalid runtime: bogus",
		},
		"suspended": {
			"suspended=bogus": "invalid suspended value: bogus", "suspended=true": "invalid suspended value: true",
			"suspended=Suspended": "invalid suspended value", "suspended=%20suspended": "invalid suspended value",
			"suspended=a%20b": "invalid suspended value", "suspended=%3Cx%3E": "invalid suspended value",
			"suspended=sk-live-M1214MARKER": "invalid suspended value",
			"suspended=":                    "invalid suspended value: ", "suspended": "invalid suspended value: ",
			"suspended=suspended,": "invalid suspended value: ", "suspended=,": "invalid suspended value: ",
			"suspended=suspended&suspended=":      "invalid suspended value: ",
			"suspended=suspended,bogus":           "invalid suspended value: bogus",
			"suspended=bogus,venus":               "invalid suspended value: bogus",
			"suspended=suspended&suspended=bogus": "invalid suspended value: bogus",
		},
	} {
		valid, sentence := runtimes, "invalid runtime"
		if filter == "suspended" {
			valid, sentence = suspendedValues, "invalid suspended value"
		}
		for query, refusal := range cases {
			answers("services", query, http.StatusBadRequest, refusal+valid)
		}
		refusal := filter + "=bogus"
		want := sentence + ": bogus" + valid
		for _, other := range []string{
			"limit=0", "limit=abc", "limit=101", "limit=-1", "cursor=zzz", "ownerId=tea-bogus",
			"environmentId=bogus", "type=bogus", "name=x", "includePreviews=false",
		} {
			answers("services", refusal+"&"+other, http.StatusBadRequest, want)
			answers("services", other+"&"+refusal, http.StatusBadRequest, want)
		}
		for _, first := range []string{"bogus=1", "createdBefore=yesterday", "createdAfter=x", "updatedBefore=x", "updatedAfter=x"} {
			answersFirst("services", first, refusal)
		}
	}
	// Beside each other and a region, the first the query names answers.
	const region = "invalid region: mars. valid regions are [frankfurt, ohio, oregon, singapore, virginia]"
	for query, message := range map[string]string{
		"env=bogus&suspended=bogus":              "invalid runtime: bogus" + runtimes,
		"suspended=bogus&env=bogus":              "invalid suspended value: bogus" + suspendedValues,
		"env=bogus&region=mars":                  "invalid runtime: bogus" + runtimes,
		"region=mars&env=bogus":                  region,
		"suspended=bogus&region=mars":            "invalid suspended value: bogus" + suspendedValues,
		"region=mars&suspended=bogus":            region,
		"env=docker&suspended=bogus&env=bogus":   "invalid runtime: bogus" + runtimes,
		"region=oregon&env=bogus&region=mars":    region,
		"suspended=suspended&env=bogus,docker":   "invalid runtime: bogus" + runtimes,
		"env=node&suspended=bogus&region=mars":   "invalid suspended value: bogus" + suspendedValues,
		"name=x&suspended=bogus&env=bogus&limit": "invalid suspended value: bogus" + suspendedValues,
	} {
		answers("services", query, http.StatusBadRequest, message)
	}
	for _, query := range []string{
		"env=docker", "env=docker,node", "env=docker&env=node", "env=image", "suspended=suspended",
		"suspended=not_suspended", "suspended=suspended,not_suspended", "suspended=suspended&suspended=not_suspended",
	} {
		ok("services", query)
	}

	// GET /services: a type Render does not know is dropped, and none left
	// lists every service but the cron jobs.
	rows := func(query string) []string {
		t.Helper()
		got := env.restRaw("services", query)
		if got.status != http.StatusOK {
			t.Fatalf("GET /v1/services?%s = %d %s, want 200", query, got.status, got.body)
		}
		var doc any
		if err := json.Unmarshal([]byte(got.body), &doc); err != nil {
			t.Fatal(err)
		}
		return slices.Sorted(slices.Values(rowIDs(t, doc)))
	}
	every := rows("limit=100")
	if !slices.Contains(every, "crn-aaaaaaaaaaaaaaaaaaaa") || !slices.Contains(every, "srv-dddddddddddddddddddd") {
		t.Fatalf("GET /v1/services?limit=100 = %v, want the cron job and the static site among them", every)
	}
	notCron := slices.DeleteFunc(slices.Clone(every), func(id string) bool { return id == "crn-aaaaaaaaaaaaaaaaaaaa" })
	webOnly := slices.DeleteFunc(slices.Clone(notCron), func(id string) bool { return id == "srv-dddddddddddddddddddd" })
	for query, want := range map[string][]string{
		"type=bogus": notCron, "type=": notCron, "type": notCron, "type=,": notCron, "type=Web_service": notCron,
		"type=%20web_service": notCron, "type=web_service%20": notCron, "type=WEB_SERVICE": notCron,
		"type=web_service,bogus": webOnly, "type=web_service&type=bogus": webOnly, "type=web_service,": webOnly,
		"type=bogus,cron_job": {"crn-aaaaaaaaaaaaaaaaaaaa"}, "type=static_site,bogus": {"srv-dddddddddddddddddddd"},
		"type=cron_job": {"crn-aaaaaaaaaaaaaaaaaaaa"},
	} {
		if got := rows(query + "&limit=100"); !slices.Equal(got, want) {
			t.Errorf("GET /v1/services?%s = %v, want %v", query, got, want)
		}
	}
	// GraphQL services reads the same rows and answers the same refusals.
	tw := env.twin("list-services")
	for _, types := range [][]string{{"bogus"}, {"web_service", "bogus"}, {""}} {
		rest := rows("type=" + types[0] + "&limit=100")
		if len(types) > 1 {
			rest = webOnly
		}
		got, refused := env.rowsOf(tw, validCase{params: map[string][]string{"type": types, "limit": {"100"}}}, "GraphQL services")
		if slices.Sort(got); refused != "" || !slices.Equal(got, rest) {
			t.Errorf("GraphQL services(type: %q) = %v %s, want %v", types, got, refused, rest)
		}
	}
	for _, c := range []struct{ arg, valid, message string }{
		{"env", "docker", "invalid runtime: bogus" + runtimes},
		{"suspended", "suspended", "invalid suspended value: bogus" + suspendedValues},
		{"suspended", "", "invalid suspended value: " + suspendedValues},
	} {
		values := []string{c.valid, "bogus"}
		if got := env.graphql("services", map[string]any{c.arg: values}); got.message != c.message {
			t.Errorf("GraphQL services(%s: %q) = %+v, want %q", c.arg, values, got, c.message)
		}
	}

	// GET /postgres: suspended.
	for query, listed := range map[string]string{
		"suspended=bogus": "[bogus]", "suspended=true": "[true]", "suspended=Suspended": "-",
		"suspended=%20suspended": "-", "suspended=%20": "-", "suspended=a%20b": "-", "suspended=%3Cx%3E": "-",
		"suspended=sk-live-M1214MARKER": "-",
		"suspended=":                    "[]", "suspended": "[]", "suspended=,": "[]", "suspended=,,": "[]", "suspended=&suspended=": "[]",
		"suspended=suspended,bogus": "[suspended bogus]", "suspended=bogus,venus": "[bogus venus]",
		"suspended=suspended&suspended=bogus":             "[suspended bogus]",
		"suspended=suspended,not_suspended":               "[suspended not_suspended]",
		"suspended=not_suspended&suspended=not_suspended": "[not_suspended not_suspended]",
		"suspended=suspended,Bogus":                       "-",
	} {
		message := "invalid value for suspended"
		if listed != "-" {
			message += ": " + listed
		}
		answers("postgres", query, http.StatusBadRequest, message)
	}
	for _, other := range []string{"limit=0", "ownerId=tea-bogus", "environmentId=bogus", "name=x", "region=mars"} {
		answers("postgres", "suspended=bogus&"+other, http.StatusBadRequest, "invalid value for suspended: [bogus]")
		answers("postgres", other+"&suspended=bogus", http.StatusBadRequest, "invalid value for suspended: [bogus]")
	}
	for _, first := range []string{"bogus=1", "limit=abc", "limit=101", "limit=-1", "cursor=zzz", "createdBefore=yesterday", "updatedAfter=x"} {
		answersFirst("postgres", first, "suspended=bogus")
	}
	all := env.restRaw("postgres", "")
	for query, want := range map[string]int{
		"suspended=not_suspended": 2, "suspended=not_suspended,": 2, "suspended=,not_suspended,": 2,
		"suspended=not_suspended&suspended=": 2, "suspended=suspended": 0,
	} {
		var doc []json.RawMessage
		if got := env.restRaw("postgres", query); got.status != http.StatusOK || json.Unmarshal([]byte(got.body), &doc) != nil || len(doc) != want {
			t.Errorf("GET /v1/postgres?%s = %d %s, want 200 with %d rows of %s", query, got.status, got.body, want, all.body)
		}
	}
	for args, message := range map[string]string{
		"bogus":                   "invalid value for suspended: [bogus]",
		"suspended,not_suspended": "invalid value for suspended: [suspended not_suspended]",
	} {
		values := []string{args}
		if args == "suspended,not_suspended" {
			values = []string{"suspended", "not_suspended"}
		}
		if got := env.graphql("databases", map[string]any{"suspended": values}); got.message != message {
			t.Errorf("GraphQL databases(suspended: %q) = %+v, want %q", values, got, message)
		}
	}

	// GET /postgres: includeReplicas.
	const replicas = `could not parse filter parameters: schema: error converting value for "includeReplicas"`
	for _, query := range []string{
		"maybe", "yes", "%20true", "true%20", "a%20b", "%3Cx%3E", "sk-live-M1214MARKER", "true,maybe", ",maybe",
		"true&includeReplicas=maybe", "&includeReplicas=maybe",
	} {
		answers("postgres", "includeReplicas="+query, http.StatusBadRequest, replicas)
	}
	for _, query := range []string{
		"", "TRUE", "True", "1", "t", "F", "0", "false", "true,false", "maybe,true", "true,", "maybe,",
		"maybe&includeReplicas=true", "true&includeReplicas=false", "true&includeReplicas=",
	} {
		ok("postgres", "includeReplicas="+query)
	}
	ok("postgres", "includeReplicas")
	for _, other := range []string{
		"limit=0", "limit=abc", "limit=101", "limit=-1", "cursor=zzz", "ownerId=tea-bogus", "environmentId=bogus",
		"name=x", "region=mars", "suspended=bogus",
	} {
		answers("postgres", "includeReplicas=maybe&"+other, http.StatusBadRequest, replicas)
		answers("postgres", other+"&includeReplicas=maybe", http.StatusBadRequest, replicas)
	}
	// Render's schema decoder names one refusal and counts the others: an
	// undeclared parameter, a time filter that does not parse and
	// includeReplicas, on every datastore list.
	for query, message := range map[string]string{
		"includeReplicas=maybe&createdBefore=yesterday":                 replicas + " (and 1 other error)",
		"createdBefore=yesterday&updatedAfter=x&includeReplicas=maybe":  replicas + " (and 2 other errors)",
		"includeReplicas=maybe&bogus=1":                                 `could not parse filter parameters: schema: invalid path "bogus" (and 1 other error)`,
		"bogus2=1&bogus=1&includeReplicas=maybe":                        `could not parse filter parameters: schema: invalid path "bogus" (and 2 other errors)`,
		"bogus=1&createdBefore=yesterday":                               `could not parse filter parameters: schema: invalid path "bogus" (and 1 other error)`,
		"bogus=1&createdBefore=yesterday&includeReplicas=x&cursor=zzz":  `could not parse filter parameters: schema: invalid path "bogus" (and 2 other errors)`,
		"bogus=1&createdBefore=2026-07-01T00:00:00Z&includeReplicas=no": `could not parse filter parameters: schema: invalid path "bogus" (and 1 other error)`,
	} {
		answers("postgres", query, http.StatusBadRequest, message)
	}
	for _, list := range []string{"key-value", "redis"} {
		answers(list, "bogus=1&createdBefore=yesterday", http.StatusBadRequest, `could not parse filter parameters: schema: invalid path "bogus" (and 1 other error)`)
		answers(list, "bogus=1&includeReplicas=maybe", http.StatusBadRequest, `could not parse filter parameters: schema: invalid path "bogus" (and 1 other error)`)
	}
}

// TestRenderListsRefuseATimeFilterInRendersWords is Render's live answer to a
// list's time filter that does not parse, read with the reference account's
// Render CLI login (2026-12-25, w6/417). Each list's handler decodes its
// query with the decoder its answer to an undeclared parameter names
// (core.ListTimes):
//   - Render's filter parser takes one value of each, refusing a repeated or
//     comma-joined one, valid ones too, with `field <f> only accepts one
//     value`, and one that does not parse, a blank one included, with
//     `invalid filter parameter: could not parse input <v> for field <f>`,
//     judged in the order the query names them;
//   - Render's schema decoder reads the last comma piece of the last value,
//     refuses one that does not parse with `could not parse filter
//     parameters: schema: error converting value for "<f>". Details: <Go's
//     parse error>` and counts the other refusals of its pass.
//
// Both answer before the limit, the cursor and every other filter, and each
// repeats the value only when it is made of an id's characters (ADR006).
func TestRenderListsRefuseATimeFilterInRendersWords(t *testing.T) {
	env := newCensusEnv(t)
	env.t = t
	// Each list's first time filter and another it declares.
	filterParser := map[string][2]string{
		"list-services": {"createdBefore", "updatedAfter"}, "list-deploys": {"createdBefore", "finishedAfter"},
		"list-job": {"createdBefore", "startedAfter"}, "list-custom-domains": {"createdBefore", "createdAfter"},
		"list-events": {"startTime", "endTime"}, "list-env-groups": {"createdBefore", "updatedAfter"},
		"list-projects": {"createdBefore", "updatedAfter"}, "list-registry-credentials": {"createdBefore", "updatedAfter"},
		"list-build-sources": {"createdBefore", "updatedAfter"},
	}
	schemaDecoder := map[string][2]string{
		"list-postgres": {"createdBefore", "updatedAfter"}, "list-key-value": {"createdBefore", "updatedAfter"},
		"list-redis": {"createdBefore", "updatedAfter"}, "list-disks": {"createdBefore", "updatedAfter"},
		"list-environments": {"createdBefore", "updatedAfter"}, "list-webhook-events": {"sentBefore", "sentAfter"},
		"list-owner-audit-logs": {"startTime", "endTime"}, "list-organization-audit-logs": {"startTime", "endTime"},
	}
	// Both before the server's clock: an audit log refuses a startTime after
	// it (w6/451).
	const valid, other = "2026-07-05T00:00:00Z", "2026-07-10T00:00:00Z"
	check := func(tw listTwin, query string, status int, message string) {
		t.Helper()
		query += fixedQuery(tw)
		got := env.restRaw(tw.rest, query)
		if got.status != status || (message != "" && got.message != message) {
			t.Errorf("GET /v1/%s?%s = %d %s, want %d %q", tw.rest, query, got.status, got.body, status, message)
		}
	}
	unparsed := func(field, value string) string {
		return "invalid filter parameter: could not parse input " + value + " for field " + field
	}
	unechoed := func(field string) string {
		return "invalid filter parameter: could not parse input for field " + field
	}
	for op, fields := range filterParser {
		tw, f, g := env.twin(op), fields[0], fields[1]
		oneValue := "field " + f + " only accepts one value"
		for query, message := range map[string]string{
			f + "=yesterday": unparsed(f, "yesterday"), f + "=": unparsed(f, ""), f + "=2026-07-01": unparsed(f, "2026-07-01"),
			f + "=YESTERDAY": unechoed(f), f + "=a%20b": unechoed(f), f + "=2026-02-30T00:00:00Z": unechoed(f),
			f + "=sk-live-M1214MARKER": unechoed(f), f + "=2026-07-01T00:00:00+01:00": unechoed(f),
			f + "=" + valid + "," + other: oneValue, f + "=" + valid + "&" + f + "=" + valid: oneValue,
			f + "=" + valid + ",": oneValue, f + "=,": oneValue, f + "=yesterday&" + f + "=" + valid: oneValue,
			f + "=bad&" + g + "=worse": unparsed(f, "bad"), g + "=worse&" + f + "=bad": unparsed(g, "worse"),
			f + "=yesterday&" + g + "=a,b": unparsed(f, "yesterday"), g + "=a,b&" + f + "=yesterday": "field " + g + " only accepts one value",
			"bogus=1&" + f + "=yesterday": "invalid filter parameter: bogus is not a valid field",
			f + "=yesterday&bogus=1":      "invalid filter parameter: bogus is not a valid field",
		} {
			check(tw, query, http.StatusBadRequest, message)
		}
		for _, beside := range declaredOf(t, op, "limit=abc", "limit=-1", "cursor=zzz", "name=x", "status=bogus", "type=bogus", "ownerId=tea-bogus") {
			want := unparsed(f, "yesterday")
			if op == "list-events" && beside == "type=bogus" {
				// Render's event list refuses a type first of all (w6/422).
				want = "event type is invalid: bogus"
			}
			check(tw, f+"=yesterday&"+beside, http.StatusBadRequest, want)
			check(tw, beside+"&"+f+"=yesterday", http.StatusBadRequest, want)
		}
		check(tw, f+"=2026-07-05T00:00:00.123Z", http.StatusOK, "")
	}
	schema := func(field, details string) string {
		sentence := `could not parse filter parameters: schema: error converting value for "` + field + `"`
		if details != "" {
			sentence += `. Details: parsing time "` + details + `" as "2006-01-02T15:04:05Z07:00": cannot parse "` + details + `" as "2006"`
		}
		return sentence
	}
	for op, fields := range schemaDecoder {
		tw, f, g := env.twin(op), fields[0], fields[1]
		for query, message := range map[string]string{
			f + "=yesterday": schema(f, "yesterday"), f + "=" + valid + ",yesterday": schema(f, "yesterday"),
			f + "=" + valid + "&" + f + "=yesterday": schema(f, "yesterday"),
			f + "=":                                  `could not parse filter parameters: schema: error converting value for "` + f + `". Details: parsing time "" as "2006-01-02T15:04:05Z07:00": cannot parse "" as "2006"`,
			f + "=" + valid + ",":                    `could not parse filter parameters: schema: error converting value for "` + f + `". Details: parsing time "" as "2006-01-02T15:04:05Z07:00": cannot parse "" as "2006"`,
			f + "=" + valid + "&" + f + "=":          `could not parse filter parameters: schema: error converting value for "` + f + `". Details: parsing time "" as "2006-01-02T15:04:05Z07:00": cannot parse "" as "2006"`,
			f + "=2026-07-01":                        `could not parse filter parameters: schema: error converting value for "` + f + `". Details: parsing time "2026-07-01" as "2006-01-02T15:04:05Z07:00": cannot parse "" as "T"`,
			f + "=YESTERDAY":                         schema(f, ""), f + "=a%20b": schema(f, ""), f + "=2026-02-30T00:00:00Z": schema(f, ""),
			f + "=sk-live-M1214MARKER":           schema(f, ""),
			f + "=bad&" + g + "=worse":           schema(f, "bad") + " (and 1 other error)",
			g + "=worse&" + f + "=bad":           schema(g, "worse") + " (and 1 other error)",
			"bogus=1&" + f + "=yesterday":        `could not parse filter parameters: schema: invalid path "bogus" (and 1 other error)`,
			f + "=yesterday&bogus=1&" + g + "=x": `could not parse filter parameters: schema: invalid path "bogus" (and 2 other errors)`,
		} {
			check(tw, query, http.StatusBadRequest, message)
		}
		for _, beside := range declaredOf(t, op, "limit=abc", "limit=-1", "cursor=zzz", "name=x", "region=mars", "suspended=bogus", "status=bogus") {
			check(tw, f+"=yesterday&"+beside, http.StatusBadRequest, schema(f, "yesterday"))
			check(tw, beside+"&"+f+"=yesterday", http.StatusBadRequest, schema(f, "yesterday"))
		}
		// Read past the gate as the last piece alone is: the audit logs have
		// no store in this server, so their handler answers 503.
		taken := env.restRaw(tw.rest, f+"="+valid+fixedQuery(tw)).status
		if taken == http.StatusBadRequest {
			t.Fatalf("GET /v1/%s?%s=%s = 400, want it taken", tw.rest, f, valid)
		}
		for _, query := range []string{f + "=yesterday," + valid, f + "=yesterday&" + f + "=" + valid, f + "=" + valid + "," + other} {
			check(tw, query, taken, "")
		}
	}
	// The schema decoder's handler reads the last piece: of the two
	// databases, created on 1 and 8 July, the one before the 5th.
	rows := func(query string) int {
		t.Helper()
		got := env.restRaw("postgres", query)
		if got.status != http.StatusOK {
			t.Fatalf("GET /v1/postgres?%s = %d %s, want 200", query, got.status, got.body)
		}
		var doc any
		if err := json.Unmarshal([]byte(got.body), &doc); err != nil {
			t.Fatal(err)
		}
		return len(rowIDs(t, doc))
	}
	for query, want := range map[string]int{
		"createdBefore=" + other:                                       2,
		"createdBefore=yesterday," + valid:                             1,
		"createdBefore=" + other + "&createdBefore=yesterday," + valid: 1,
		"createdBefore=" + valid + "," + other:                         2,
		"createdBefore=" + valid + "&createdBefore=" + other:           2,
	} {
		if got := rows(query); got != want {
			t.Errorf("GET /v1/postgres?%s = %d rows, want %d", query, got, want)
		}
	}
}

// declaredOf is each name=value pair whose name op's pinned operation
// declares.
func declaredOf(t *testing.T, op string, pairs ...string) []string {
	t.Helper()
	declared := restFilterParams(t, op)
	return slices.DeleteFunc(pairs, func(pair string) bool {
		name, _, _ := strings.Cut(pair, "=")
		_, ok := declared[name]
		return !ok
	})
}

// fixedQuery is the twin's fixed query parameters, each after an `&`.
func fixedQuery(tw listTwin) string {
	var out string
	for k, v := range tw.restFixed {
		out += "&" + k + "=" + v
	}
	return out
}
