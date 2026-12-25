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
	"strings"
	"testing"
)

// TestRenderListsAnswerARegionOutsideRendersInRendersWords is Render's live
// read of its region-filtered lists (2026-12-24, w6/385) through the composed
// server. GET /services refuses a region outside Render's, a blank one
// included, with 400 `invalid region: <r>. valid regions are [...]` after an
// undeclared parameter and a time filter that does not parse, and before a
// limit, a cursor, ownerId and the filters other than env and suspended. GET
// /postgres, /key-value and /redis drop a blank region and answer any other
// outside Render's with 404 `not found: region: <r>`, after all of those and
// the workspace. Both
// read repeated and comma-joined values in order, untrimmed, and name the
// first they do not know, repeating it only when it is made of an id's
// characters (ADR006).
func TestRenderListsAnswerARegionOutsideRendersInRendersWords(t *testing.T) {
	env := newCensusEnv(t)
	env.t = t
	const valid = ". valid regions are [frankfurt, ohio, oregon, singapore, virginia]"
	answers := func(path, query string, status int, message string) {
		t.Helper()
		if got := env.restRaw(path, query); got.status != status || got.message != message {
			t.Errorf("GET /v1/%s?%s = %d %s, want %d %q", path, query, got.status, got.body, status, message)
		}
	}
	// answersFirst: the refusal query answers alone answers first beside an
	// unknown region too.
	answersFirst := func(path, query, region string) {
		t.Helper()
		want := env.restRaw(path, query)
		if want.status < 400 {
			t.Fatalf("GET /v1/%s?%s = %d %s, want a refusal", path, query, want.status, want.body)
		}
		if got := env.restRaw(path, query+"&"+region); got.status != want.status || got.message != want.message {
			t.Errorf("GET /v1/%s?%s&%s = %d %s, want %d %s as without the region", path, query, region, got.status, got.body, want.status, want.body)
		}
	}

	// GET /services.
	for query, region := range map[string]string{
		"region=mars":                  "mars",
		"region=Oregon":                "",
		"region=OREGON":                "",
		"region=%20oregon":             "",
		"region=oregon%20":             "",
		"region=a%20b":                 "",
		"region=%3Cx%3E":               "",
		"region=sk-live-M1214MARKER":   "",
		"region=":                      ":",
		"region":                       ":",
		"region=oregon&region=mars":    "mars",
		"region=mars&region=oregon":    "mars",
		"region=oregon,mars":           "mars",
		"region=mars,venus":            "mars",
		"region=oregon,":               ":",
		"region=oregon&region=":        ":",
		"region=frankfurt,ohio,venus,": "venus",
	} {
		message := "invalid region" + valid
		switch region {
		case ":":
			message = "invalid region: " + valid
		case "":
		default:
			message = "invalid region: " + region + valid
		}
		answers("services", query, http.StatusBadRequest, message)
	}
	// An env or suspended value outside Render's answers beside it in the
	// order the query names them (TestRenderServiceAndPostgresListsJudgeTheirFiltersAsRendersDo).
	for _, other := range []string{
		"limit=0", "limit=abc", "limit=101", "limit=-1", "cursor=zzz", "type=bogus",
		"ownerId=tea-bogus", "environmentId=bogus", "includePreviews=maybe", "name=x",
	} {
		answers("services", "region=mars&"+other, http.StatusBadRequest, "invalid region: mars"+valid)
		answers("services", other+"&region=mars", http.StatusBadRequest, "invalid region: mars"+valid)
	}
	for _, first := range []string{"bogus=1", "createdBefore=yesterday", "updatedAfter=x", "createdAfter=x&cursor=zzz"} {
		answersFirst("services", first, "region=mars")
	}
	for _, query := range []string{"region=oregon", "region=frankfurt,oregon", "region=oregon&region=virginia", "region=oregon&limit=1"} {
		if got := env.restRaw("services", query); got.status != http.StatusOK {
			t.Errorf("GET /v1/services?%s = %d %s, want 200", query, got.status, got.body)
		}
	}

	// GET /postgres, /key-value and /redis.
	for _, list := range []string{"postgres", "key-value", "redis"} {
		for query, message := range map[string]string{
			"region=mars":                         "not found: region: mars",
			"region=Oregon":                       "not found: region",
			"region=%20oregon":                    "not found: region",
			"region=oregon%20":                    "not found: region",
			"region=%20":                          "not found: region",
			"region=a%20b":                        "not found: region",
			"region=%3Cx%3E":                      "not found: region",
			"region=sk-live-M1214MARKER":          "not found: region",
			"region=oregon&region=mars":           "not found: region: mars",
			"region=mars&region=oregon":           "not found: region: mars",
			"region=oregon,mars":                  "not found: region: mars",
			"region=mars,venus":                   "not found: region: mars",
			"region=,mars&region=":                "not found: region: mars",
			"region=mars&limit=0":                 "not found: region: mars",
			"region=mars&name=x":                  "not found: region: mars",
			"region=mars&environmentId=evm-bogus": "not found: region: mars",
		} {
			answers(list, query, http.StatusNotFound, message)
		}
		for _, first := range []string{
			"bogus=1", "limit=abc", "limit=101", "cursor=zzz", "createdBefore=yesterday", "ownerId=tea-bogus",
		} {
			answersFirst(list, first, "region=mars")
		}
		// A blank piece is dropped: the list reads as though it were absent.
		// Every fixture is in oregon.
		all := env.restRaw(list, "")
		for _, query := range []string{"region=", "region", "region=,", "region=&region=", "region=oregon,&region="} {
			if got := env.restRaw(list, query); got.status != http.StatusOK || got.body != all.body {
				t.Errorf("GET /v1/%s?%s = %d %s, want 200 %s", list, query, got.status, got.body, all.body)
			}
		}
		if got := env.restRaw(list, "region=frankfurt,"); got.status != http.StatusOK || strings.TrimSpace(got.body) != "[]" {
			t.Errorf("GET /v1/%s?region=frankfurt, = %d %s, want 200 []", list, got.status, got.body)
		}
	}
	for _, first := range []string{"suspended=bogus", "includeReplicas=maybe"} {
		answersFirst("postgres", first, "region=mars")
	}
}
