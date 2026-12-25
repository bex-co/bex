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
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// TestRenderServiceCreateAnswersARegionOutsideRendersInRendersWords is
// Render's live read of its service create (2026-12-25, w6/400, on bodies it
// refuses before it writes) through the composed server. POST /services
// refuses a serviceDetails.region it does not know, a blank, padded or
// capitalised one included, with 400 `invalid region: <r>. valid regions are:
// [oregon, frankfurt, ohio, singapore, virginia]`, the five in that order on
// every read, on every service type. It answers after the type, the owner and
// the plan, and before the runtime and a missing repo or image. bex repeats
// the region only when it is made of an id's characters (ADR006). GraphQL
// keeps the pinned Render CLI's sentence.
func TestRenderServiceCreateAnswersARegionOutsideRendersInRendersWords(t *testing.T) {
	const valid = ". valid regions are: [oregon, frankfurt, ohio, singapore, virginia]"
	base := &core.Base{Client: fakeClient(), Namespace: "default", Workspace: fakeWorkspace{"client-1": "tea-cli"}}
	h, _ := serverWith(t, base, Deps{APIKeys: newFakeKeyStore(), Region: "fsn1"})
	create := func(body string) (int, string, string) {
		t.Helper()
		w := do(t, h, http.MethodPost, "/v1/services", testToken, body)
		var refused struct{ Message string }
		_ = json.Unmarshal(w.Body.Bytes(), &refused)
		return w.Code, refused.Message, strings.TrimSpace(w.Body.String())
	}
	service := func(typ, details string) string {
		return `{"type":"` + typ + `","name":"web","ownerId":"tea-cli","serviceDetails":{` + details + `}}`
	}

	for region, want := range map[string]string{
		`"mars"`:    "invalid region: mars" + valid,
		`"Oregon"`:  "invalid region" + valid,
		`"fsn1"`:    "invalid region: fsn1" + valid,
		`" oregon"`: "invalid region" + valid,
		`""`:        "invalid region: " + valid,
		`"<x>"`:     "invalid region" + valid,
		`"a b"`:     "invalid region" + valid,
	} {
		for _, typ := range []string{"web_service", "private_service", "background_worker", "cron_job", "static_site"} {
			if status, msg, body := create(service(typ, `"region":`+region)); status != http.StatusBadRequest || msg != want {
				t.Errorf("%s region %s = %d %s, want 400 %q", typ, region, status, body, want)
			}
		}
	}

	// The region answers before the runtime and a missing repo or image.
	mars := "invalid region: mars" + valid
	for _, details := range []string{
		`"region":"mars"`,
		`"region":"mars","runtime":"bogus"`,
		`"region":"mars","plan":"starter","runtime":"node"`,
	} {
		if status, msg, body := create(service("web_service", details)); status != http.StatusBadRequest || msg != mars {
			t.Errorf("serviceDetails {%s} = %d %s, want 400 %q", details, status, body, mars)
		}
	}
	// Left out, the region is the default, and the missing source answers.
	if status, msg, body := create(service("web_service", ``)); status != http.StatusBadRequest || msg != "bad request: one of repo or image is required" {
		t.Errorf("no region = %d %s, want the missing source's refusal", status, body)
	}

	// The type, the owner and the plan answer first, as with a region Render
	// knows.
	const image = `"image":{"imagePath":"nginx:alpine","ownerId":""}`
	for _, body := range []string{
		`{"type":"bogus","name":"web","ownerId":"tea-cli","serviceDetails":{"region":"oregon"}}`,
		`{"type":"web_service","name":"web","serviceDetails":{"region":"oregon"}}`,
		`{"type":"web_service","name":"web","ownerId":"","serviceDetails":{"region":"oregon"}}`,
		`{"type":"web_service","name":"web","ownerId":"tea-cli",` + image + `,"serviceDetails":{"region":"oregon","runtime":"image","plan":"bogus"}}`,
		`{"type":"private_service","name":"web","ownerId":"tea-cli",` + image + `,"serviceDetails":{"region":"oregon","runtime":"image","plan":"free"}}`,
		`{"type":"web_service","name":"web","ownerId":"tea-cli","plan":"bogus",` + image + `,"serviceDetails":{"region":"oregon","runtime":"image"}}`,
	} {
		wantStatus, want, wantBody := create(body)
		if wantStatus != http.StatusBadRequest || strings.Contains(want, "region") {
			t.Fatalf("POST %s = %d %s, want a refusal of another field", body, wantStatus, wantBody)
		}
		marsBody := strings.Replace(body, `"region":"oregon"`, `"region":"mars"`, 1)
		if status, msg, got := create(marsBody); status != wantStatus || msg != want {
			t.Errorf("POST %s = %d %s, want %d %s as with a region Render knows", marsBody, status, got, wantStatus, wantBody)
		}
	}

	// GraphQL keeps the pinned Render CLI's sentence.
	gql := do(t, h, http.MethodPost, "/graphql", testToken, `{"query":"mutation { createService(name: \"web\", type: \"web_service\", image: \"nginx:alpine\", region: \"mars\") { id } }"}`)
	if !strings.Contains(gql.Body.String(), "region must be one of: frankfurt, ohio, oregon, singapore, virginia") {
		t.Errorf("GraphQL createService region mars = %s, want the pinned CLI's sentence", gql.Body.String())
	}
}

// TestRenderDatastoreCreatesAnswerARegionOutsideRendersInRendersWords is
// Render's live read of its Postgres and Key Value creates (2026-12-25,
// w6/400, on bodies it refuses before it writes) through the composed server,
// /redis included. Both refuse a region they do not know, a blank or
// capitalised one included, with 400 `<r> must be one of [...]`, the five in
// an order that changes from one read to the next, which bex lists in its own
// fixed order. Postgres answers it after the owner, the name, the allow list,
// the plan and the version, and before databaseName; Key Value after the
// allow list, the plan and maxmemoryPolicy, and before environmentId. bex
// repeats the region only when it is made of an id's characters (ADR006),
// otherwise naming the field. Left out, the region keeps its meaning.
// GraphQL keeps the pinned Render CLI's sentence.
func TestRenderDatastoreCreatesAnswerARegionOutsideRendersInRendersWords(t *testing.T) {
	const valid = " must be one of [frankfurt, ohio, oregon, singapore, virginia]"
	base := &core.Base{Client: fakeClient(), Namespace: "default", Workspace: fakeWorkspace{"client-1": "tea-cli"}}
	h, _ := serverWith(t, base, Deps{APIKeys: newFakeKeyStore(), Region: "fsn1"})
	create := func(path, body string) (int, string, string) {
		t.Helper()
		w := do(t, h, http.MethodPost, path, testToken, body)
		var refused struct{ Message string }
		_ = json.Unmarshal(w.Body.Bytes(), &refused)
		return w.Code, refused.Message, strings.TrimSpace(w.Body.String())
	}
	// Each body is one Render refuses for its region alone; {region} is the
	// region's JSON.
	creates := map[string]string{
		"/v1/postgres":  `{"name":"db","ownerId":"tea-cli","plan":"free","version":"16","region":{region}}`,
		"/v1/key-value": `{"name":"kv","ownerId":"tea-cli","plan":"free","region":{region}}`,
		"/v1/redis":     `{"name":"rd","ownerId":"tea-cli","plan":"free","region":{region}}`,
	}
	for path, body := range creates {
		for region, want := range map[string]string{
			`"mars"`:    "mars" + valid,
			`"Oregon"`:  "region" + valid,
			`"fsn1"`:    "fsn1" + valid,
			`""`:        valid,
			`" oregon"`: "region" + valid,
			`"<x>"`:     "region" + valid,
		} {
			sent := strings.Replace(body, "{region}", region, 1)
			if status, msg, got := create(path, sent); status != http.StatusBadRequest || msg != want {
				t.Errorf("POST %s %s = %d %s, want 400 %q", path, sent, status, got, want)
			}
		}
	}

	// What Render judges after the region answers after it.
	for path, body := range map[string]string{
		"/v1/postgres":  `{"name":"db","ownerId":"tea-cli","plan":"free","version":"16","region":"mars","databaseName":"bad name!"}`,
		"/v1/key-value": `{"name":"kv","ownerId":"tea-cli","plan":"free","region":"mars","environmentId":"evm-c0000000000000000000"}`,
	} {
		if status, msg, got := create(path, body); status != http.StatusBadRequest || msg != "mars"+valid {
			t.Errorf("POST %s %s = %d %s, want the region's refusal", path, body, status, got)
		}
	}

	// What Render judges first answers first, as with a region Render knows.
	badIP := `"ipAllowList":[{"cidrBlock":"bogus","description":"x"}]`
	for path, body := range map[string][]string{
		"/v1/postgres": {
			`{"name":"db","plan":"free","version":"16","region":"oregon"}`,
			`{"ownerId":"tea-cli","plan":"free","version":"16","region":"oregon"}`,
			`{"name":"db","ownerId":"tea-cli","plan":"free","version":"16","region":"oregon",` + badIP + `}`,
			`{"name":"db","ownerId":"tea-cli","plan":"bogus","version":"16","region":"oregon"}`,
			`{"name":"db","ownerId":"tea-cli","plan":"free","version":"1","region":"oregon"}`,
		},
		"/v1/key-value": {
			`{"name":"kv","ownerId":"tea-cli","plan":"free","region":"oregon",` + badIP + `}`,
			`{"name":"kv","ownerId":"tea-cli","plan":"bogus","region":"oregon"}`,
			`{"name":"kv","ownerId":"tea-cli","plan":"free","maxmemoryPolicy":"bogus","region":"oregon"}`,
		},
	} {
		for _, known := range body {
			wantStatus, want, wantBody := create(path, known)
			if wantStatus != http.StatusBadRequest || strings.Contains(want, "region") {
				t.Fatalf("POST %s %s = %d %s, want a refusal of another field", path, known, wantStatus, wantBody)
			}
			mars := strings.Replace(known, `"region":"oregon"`, `"region":"mars"`, 1)
			if status, msg, got := create(path, mars); status != wantStatus || msg != want {
				t.Errorf("POST %s %s = %d %s, want %d %s as with a region Render knows", path, mars, status, got, wantStatus, wantBody)
			}
		}
	}

	// Left out, the region is the default (one free Key Value a workspace).
	for _, path := range []string{"/v1/postgres", "/v1/key-value"} {
		left := strings.Replace(creates[path], `,"region":{region}`, "", 1)
		if status, _, got := create(path, left); status != http.StatusCreated {
			t.Errorf("POST %s %s = %d %s, want 201 in the default region", path, left, status, got)
		}
	}

	// GraphQL keeps the pinned Render CLI's sentence.
	for _, mutation := range []string{
		`createDatabase(name: \"g-db\", region: \"mars\") { id }`,
		`createKeyValue(name: \"g-kv\", region: \"mars\") { id }`,
	} {
		gql := do(t, h, http.MethodPost, "/graphql", testToken, `{"query":"mutation { `+mutation+` }"}`)
		if !strings.Contains(gql.Body.String(), "region must be one of: frankfurt, ohio, oregon, singapore, virginia") {
			t.Errorf("GraphQL %s = %s, want the pinned CLI's sentence", mutation, gql.Body.String())
		}
	}
}
