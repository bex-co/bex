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
	"time"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// TestRenderListsAnswerAnOwnerTheyCannotFindAsRendersDo is Render's live read
// of its lists' answers to an ownerId and an environmentId they cannot find
// (2026-12-25, w6/421) through the composed server. tea-b holds rows and the
// caller is not in it; tea-nowhere exists nowhere. Each list answers both
// alike, so the answer is no existence oracle:
//   - GET /services, /env-groups, /registrycredentials and /build-sources
//     list no row of it;
//   - GET /postgres, /key-value and /redis answer the first with 404 `not
//     found: owner: <id>`, and then, after a region they do not know, the
//     first environment they cannot find with `not found: environment: <id>`;
//   - GET /disks, /webhooks, /environments, /notification-settings/overrides
//     and /logs/streams/resource answer 404 `not found: owners <ids>`, every
//     one in the order sent, joined by `, `, a blank piece dropped;
//   - GET /projects and /blueprints do so with a blank piece one too.
//
// Each repeats an id only when it is made of an id's characters (ADR006).
// The answer comes after an undeclared parameter, a limit or cursor that does
// not parse and a time filter that does not parse, and before a zero limit,
// a projectId and a disk's service.
func TestRenderListsAnswerAnOwnerTheyCannotFindAsRendersDo(t *testing.T) {
	const evm = censusStagedEnvironment
	staged := tenantWebApp("tea-a", "srv-cccccccccccccccccccc", "staged")
	staged.Labels[core.LabelEnvironment] = ids.EnvironmentStorageID(evm)
	kv, db := censusDatastore("tea-a", "staged", time.Date(2026, 7, 9, 0, 0, 0, 0, time.UTC))
	kv.Labels[core.LabelEnvironment], db.Labels[core.LabelEnvironment] = ids.EnvironmentStorageID(evm), ids.EnvironmentStorageID(evm)
	env := newCensusEnv(t, staged, kv, db)
	env.t = t
	prj := env.fixture["prj-1"]
	// get is a query's status, refusal and row ids, sorted.
	get := func(path, query string) (int, string, []string) {
		t.Helper()
		got := env.restRaw(path, query)
		if got.status != http.StatusOK {
			return got.status, got.message, nil
		}
		var doc any
		if err := json.Unmarshal([]byte(got.body), &doc); err != nil {
			t.Fatal(err)
		}
		return got.status, "", slices.Sorted(slices.Values(rowIDs(t, doc)))
	}
	lists := func(path, query string, want []string) {
		t.Helper()
		if code, refusal, rows := get(path, query); code != http.StatusOK || !slices.Equal(rows, want) {
			t.Errorf("GET /v1/%s?%s = %d %q %v, want 200 %v", path, query, code, refusal, rows, want)
		}
	}
	refuses := func(path, query string, status int, refusal string) {
		t.Helper()
		code, got, rows := get(path, query)
		if code != status || (refusal != "" && got != refusal) {
			t.Errorf("GET /v1/%s?%s = %d %q %v, want %d %q", path, query, code, got, rows, status, refusal)
		}
	}
	// inverted is a creation window that ends before it starts.
	const inverted = "createdBefore=2026-01-01T00:00:00Z&createdAfter=2027-01-01T00:00:00Z"
	// with is a query with the list's fixed parameters before it.
	with := func(fixed, query string) string {
		if fixed == "" {
			return query
		}
		if query == "" {
			return fixed
		}
		return fixed + "&" + query
	}

	// Lists no row of an owner it cannot find.
	for _, path := range []string{"services", "env-groups", "registrycredentials", "build-sources"} {
		_, _, own := get(path, "ownerId=tea-a")
		if len(own) == 0 {
			t.Fatalf("GET /v1/%s?ownerId=tea-a lists no row: the fixture holds none to read", path)
		}
		for _, query := range []string{"ownerId=tea-b", "ownerId=tea-nowhere", "ownerId=tea-b,tea-nowhere", "ownerId=%20tea-a", "ownerId=TEA-A"} {
			lists(path, query, nil)
		}
		for _, query := range []string{"ownerId=tea-a,tea-b", "ownerId=tea-b,tea-a,tea-nowhere", "ownerId=tea-b&ownerId=tea-a"} {
			lists(path, query, own)
		}
	}
	lists("services", "environmentId=evm-nowhere", nil)
	lists("services", "environmentId="+evm+",evm-nowhere", []string{"srv-cccccccccccccccccccc"})

	// 404 `not found: owner: <id>`, then a region, then an environment.
	foreignEvm := ids.EnvironmentPublicID(env.fixture["evm-foreign"])
	for _, path := range []string{"postgres", "key-value", "redis"} {
		_, _, every := get(path, "")
		_, _, staged := get(path, "environmentId="+evm)
		if len(every) == 0 || len(staged) == 0 {
			t.Fatalf("GET /v1/%s lists %v, and %v in %s: the fixture holds none to read", path, every, staged, evm)
		}
		for query, refusal := range map[string]string{
			"ownerId=tea-b":                     "not found: owner: tea-b",
			"ownerId=tea-nowhere":               "not found: owner: tea-nowhere",
			"ownerId=tea-a,tea-b,tea-nowhere":   "not found: owner: tea-b",
			"ownerId=tea-nowhere&ownerId=tea-b": "not found: owner: tea-nowhere",
			"ownerId=,tea-b":                    "not found: owner: tea-b",
			"ownerId=%20tea-a":                  "not found: owner",
			"ownerId=TEA-B":                     "not found: owner",
			"environmentId=evm-nowhere":         "not found: environment: evm-nowhere",
			"environmentId=,evm-nowhere":        "not found: environment: evm-nowhere",
			"environmentId=" + evm + ",bogus":   "not found: environment: bogus",
			"environmentId=%20" + evm:           "not found: environment",
			// The owner, then the region, then the environment.
			"ownerId=tea-b&environmentId=evm-nowhere":               "not found: owner: tea-b",
			"ownerId=tea-b&region=mars":                             "not found: owner: tea-b",
			"region=mars&environmentId=evm-nowhere":                 "not found: region: mars",
			"ownerId=tea-b&limit=0":                                 "not found: owner: tea-b",
			"environmentId=evm-nowhere&limit=0":                     "not found: environment: evm-nowhere",
			"ownerId=tea-a&environmentId=evm-nowhere&region=oregon": "not found: environment: evm-nowhere",
		} {
			refuses(path, query, http.StatusNotFound, refusal)
		}
		// An environment of a workspace the caller is not in is one it
		// cannot find, as one that exists nowhere is.
		refuses(path, "environmentId="+foreignEvm, http.StatusNotFound, "not found: environment: "+foreignEvm)
		for _, query := range []string{"ownerId=", "ownerId=,", "environmentId=", "ownerId=tea-a&environmentId="} {
			lists(path, query, every)
		}
		lists(path, "ownerId=tea-a&environmentId="+evm, staged)
		// Refused before the owner: an undeclared parameter, a limit or a
		// cursor that does not parse, a time that does not parse.
		for _, before := range []string{"bogus=1", "limit=abc", "cursor=zzz", "createdBefore=bogus", inverted} {
			refuses(path, "ownerId=tea-b&"+before, http.StatusBadRequest, "")
			refuses(path, "environmentId=evm-nowhere&"+before, http.StatusBadRequest, "")
		}
	}
	refuses("postgres", "ownerId=tea-b&suspended=bogus", http.StatusBadRequest, "")

	// 404 `not found: owners <ids>`.
	for _, read := range []struct {
		path, fixed string
		blankToo    bool
		// unwired is a list the census holds no store for: one it reads
		// answers past its owners, with the store's 503.
		unwired bool
	}{
		{"disks", "", false, false},
		{"webhooks", "", false, false},
		{"environments", "projectId=" + prj, false, false},
		{"notification-settings/overrides", "", false, false},
		{"workflows", "", false, false},
		{"logs/streams/resource", "", false, true},
		{"projects", "", true, false},
		{"blueprints", "", true, false},
	} {
		_, _, every := get(read.path, read.fixed)
		reads := func(query string) {
			t.Helper()
			if !read.unwired {
				lists(read.path, query, every)
			} else if code, refusal, _ := get(read.path, query); code != http.StatusServiceUnavailable {
				t.Errorf("GET /v1/%s?%s = %d %q, want it past the owners", read.path, query, code, refusal)
			}
		}
		reads(with(read.fixed, "ownerId=tea-a"))
		for query, refusal := range map[string]string{
			"ownerId=tea-b":                             "not found: owners tea-b",
			"ownerId=tea-nowhere":                       "not found: owners tea-nowhere",
			"ownerId=tea-a,tea-b,tea-nowhere,tea-b":     "not found: owners tea-b, tea-nowhere, tea-b",
			"ownerId=tea-b&ownerId=tea-a&ownerId=tea-c": "not found: owners tea-b, tea-c",
			"ownerId=tea-b,%20tea-a":                    "not found: owners",
			"ownerId=tea-b&limit=0":                     "not found: owners tea-b",
		} {
			refuses(read.path, with(read.fixed, query), http.StatusNotFound, refusal)
		}
		for _, before := range []string{"bogus=1", "limit=abc", "cursor=zzz", "createdBefore=bogus", inverted} {
			refuses(read.path, with(read.fixed, "ownerId=tea-b&"+before), http.StatusBadRequest, "")
		}
		if !read.blankToo {
			refuses(read.path, with(read.fixed, "ownerId=,tea-b,,tea-c"), http.StatusNotFound, "not found: owners tea-b, tea-c")
			for _, query := range []string{"ownerId=", "ownerId=,", "ownerId=tea-a,"} {
				reads(with(read.fixed, query))
			}
			continue
		}
		for query, refusal := range map[string]string{
			"ownerId=":       "not found: owners ",
			"ownerId=,":      "not found: owners , ",
			"ownerId=tea-a,": "not found: owners ",
			"ownerId=,tea-b": "not found: owners , tea-b",
		} {
			refuses(read.path, query, http.StatusNotFound, refusal)
		}
	}
	// Before a projectId is read or asked for, and before a disk's service.
	for _, query := range []string{"ownerId=tea-b", "projectId=prj-nowhere&ownerId=tea-b", "projectId=" + prj + "&ownerId=tea-b"} {
		refuses("environments", query, http.StatusNotFound, "not found: owners tea-b")
	}
	refuses("disks", "ownerId=tea-b&serviceId=srv-nowhere", http.StatusNotFound, "not found: owners tea-b")
	refuses("environments", "ownerId=tea-b&"+inverted, http.StatusBadRequest, "")

	// GraphQL's datastore lists answer an environment they cannot find as
	// REST does.
	for _, field := range []string{"databases", "keyValues"} {
		for _, environment := range []string{"evm-nowhere", foreignEvm} {
			if got := env.graphql(field, map[string]any{"environmentId": []string{evm, environment}}); !got.refused || got.message != "not found: environment: "+environment {
				t.Errorf("%s(environmentId: [%s, %s]) = %s, want not found: environment: %s", field, evm, environment, got, environment)
			}
		}
		if got := env.graphql(field, map[string]any{"environmentId": []string{evm}}); got.refused {
			t.Errorf("%s(environmentId: [%s]) = %s, want its rows", field, evm, got)
		}
	}
}

// TestGraphQLListsRefuseAWorkspaceTheCallerIsNotIn pins what every GraphQL
// list that takes an ownerId answers for a workspace that holds rows and the
// caller is not in (tea-b), and for one that exists nowhere: the same error to
// the byte, with no joinHint, so the answer is no existence oracle (w6/454).
// It is `forbidden`, and on the sandbox lists a not-found, as their by-id
// reads answer (ADR072).
func TestGraphQLListsRefuseAWorkspaceTheCallerIsNotIn(t *testing.T) {
	env := newCensusEnv(t)
	var read []string
	for _, op := range slices.Sorted(maps.Keys(listTwins)) {
		tw := env.twin(op)
		def := env.schema.QueryType().Fields()[tw.graphql]
		if def == nil || !slices.ContainsFunc(def.Args, func(a *graphql.Argument) bool { return a.PrivateName == "ownerId" }) {
			continue
		}
		read = append(read, tw.graphql)
		of := func(owner string) answer {
			args := map[string]any{}
			maps.Copy(args, tw.gqlFixed)
			args["ownerId"] = owner
			return env.graphql(tw.graphql, args)
		}
		foreign, nowhere, own := of("tea-b"), of("tea-nowhere"), of("tea-a")
		if foreign.raw != nowhere.raw {
			t.Errorf("%s tells a workspace the caller is not in from one that exists nowhere: %s, want %s", tw.graphql, foreign.raw, nowhere.raw)
		}
		refusal := strings.Contains(foreign.raw, `"code":"FORBIDDEN"`)
		if strings.HasPrefix(tw.graphql, "sandbox") && tw.graphql != "sandboxImages" {
			refusal = strings.Contains(foreign.raw, `NOT_FOUND"`)
		}
		if !refusal || strings.Contains(foreign.raw, "joinHint") {
			t.Errorf("%s(ownerId: tea-b) = %s, want the refusal of a workspace the caller is not in", tw.graphql, foreign.raw)
		}
		if own.raw == foreign.raw {
			t.Errorf("%s refuses the caller's own workspace alike: %s", tw.graphql, own.raw)
		}
	}
	for _, field := range []string{"services", "databases", "keyValues", "projects", "envGroups", "blueprints", "buildSources", "webhookEndpoints", "registryCredentials"} {
		if !slices.Contains(read, field) {
			t.Errorf("%s was not read: it is no list of listTwins that takes an ownerId", field)
		}
	}
}
