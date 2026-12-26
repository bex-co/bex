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
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/events"
)

// TestRenderListFiltersRefuseInRendersWordsAndPlace is Render's live read of
// the deploy, job, event, environment, log stream and disk lists' filter
// refusals (2026-12-25, w6/422) through the composed server. Each list
// refuses the first value it does not know in its own sentence, a blank or
// padded piece and one in another case included, and repeats the value only
// when it is made of an id's characters (ADR006) where Render repeats any:
//   - a deploy status, after the service, an undeclared parameter, a cursor,
//     a time filter and a limit, and before a zero limit's rows: `invalid
//     deploy status: <v>. valid statuses are [...]`;
//   - a job status, in the same place: `invalid job status: <v>`;
//   - an event type, first of all: `event type is invalid: <v>`;
//   - an environment list's projectId, after the owners: `at least one
//     projectID is required` for none, a blank piece dropped, and `no projects
//     found with the provided projectIDs` when it finds none it names;
//   - a log stream setting, after an undeclared parameter, a cursor and a
//     limit and before the owners: `invalid setting <v>`, a blank piece
//     dropped;
//   - a disk id, which Render does not judge: it lists no disk for one it does
//     not hold.
func TestRenderListFiltersRefuseInRendersWordsAndPlace(t *testing.T) {
	env := newCensusEnv(t)
	env.t = t
	prj := env.fixture["prj-1"]
	refuses := func(path, query string, status int, refusal string) {
		t.Helper()
		if got := env.restRaw(path, query); got.status != status || (refusal != "" && got.message != refusal) {
			t.Errorf("GET /v1/%s?%s = %d %q, want %d %q", path, query, got.status, got.message, status, refusal)
		}
	}
	lists := func(path, query string) {
		t.Helper()
		if got := env.restRaw(path, query); got.status != http.StatusOK {
			t.Errorf("GET /v1/%s?%s = %d %q, want 200", path, query, got.status, got.message)
		}
	}
	// before are the refusals Render answers ahead of a deploy or job status
	// and a log stream setting, each a 400 of its own.
	before := []string{"bogus=1", "cursor=zzz", "limit=abc", "limit=101"}
	// nowhere is a service that exists nowhere.
	const nowhere = "srv-dddddddddddddddddddd"

	const deploys = ". valid statuses are [created build_in_progress update_in_progress live deactivated build_failed update_failed canceled pre_deploy_in_progress pre_deploy_failed queued]"
	for query, refusal := range map[string]string{
		"status=bogus":                     "invalid deploy status: bogus" + deploys,
		"status=live,bogus,bad2":           "invalid deploy status: bogus" + deploys,
		"status=bad1&status=bad2":          "invalid deploy status: bad1" + deploys,
		"status=live%2Cbogus":              "invalid deploy status: bogus" + deploys,
		"status=":                          "invalid deploy status: " + deploys,
		"status=live,":                     "invalid deploy status: " + deploys,
		"status=%20live":                   "invalid deploy status" + deploys,
		"status=LIVE":                      "invalid deploy status" + deploys,
		"status=a%3Cb%3E":                  "invalid deploy status" + deploys,
		"status=bogus&limit=0":             "invalid deploy status: bogus" + deploys,
		"status=bogus&createdBefore=bogus": "invalid filter parameter: could not parse input bogus for field createdBefore",
	} {
		refuses("services/web/deploys", query, http.StatusBadRequest, refusal)
	}
	lists("services/web/deploys", "status=live,canceled")

	for query, refusal := range map[string]string{
		"status=bogus":                     "invalid job status: bogus",
		"status=pending,bogus,bad2":        "invalid job status: bogus",
		"status=bad1&status=bad2":          "invalid job status: bad1",
		"status=":                          "invalid job status: ",
		"status=pending,":                  "invalid job status: ",
		"status=%20pending":                "invalid job status",
		"status=Running":                   "invalid job status",
		"status=bogus&limit=0":             "invalid job status: bogus",
		"status=bogus&createdBefore=bogus": "invalid filter parameter: could not parse input bogus for field createdBefore",
	} {
		refuses("services/web/jobs", query, http.StatusBadRequest, refusal)
	}
	lists("services/web/jobs", "status=running,pending")

	for _, path := range []string{"services/web/deploys", "services/web/jobs"} {
		for _, first := range before {
			if got := env.restRaw(path, "status=bogus&"+first); got.status != http.StatusBadRequest || got.message == env.restRaw(path, "status=bogus").message {
				t.Errorf("GET /v1/%s?status=bogus&%s = %d %q, want %s's own refusal first", path, first, got.status, got.message, first)
			}
		}
	}
	// The service is read first: one it cannot find answers its 404.
	for _, path := range []string{"services/" + nowhere + "/deploys", "services/" + nowhere + "/jobs"} {
		if got := env.restRaw(path, "status=bogus"); got.status != http.StatusNotFound {
			t.Errorf("GET /v1/%s?status=bogus = %d %q, want the service's 404", path, got.status, got.message)
		}
	}

	// The event type comes first of all: before an undeclared parameter, a
	// service it cannot find, a cursor, a time filter and a limit.
	for query, refusal := range map[string]string{
		"type=bogus":                   "event type is invalid: bogus",
		"type=deploy_ended,bogus,bad2": "event type is invalid: bogus",
		"type=bad1&type=bad2":          "event type is invalid: bad1",
		"type=":                        "event type is invalid: ",
		"type=deploy_ended,":           "event type is invalid: ",
		"type=%20deploy_ended":         "event type is invalid",
		"type=DEPLOY_ENDED":            "event type is invalid",
		"type=bogus&bogus=1":           "event type is invalid: bogus",
		"bogus=1&type=bogus":           "event type is invalid: bogus",
		"type=bogus&cursor=zzz":        "event type is invalid: bogus",
		"type=bogus&startTime=bogus":   "event type is invalid: bogus",
		"type=bogus&limit=abc":         "event type is invalid: bogus",
		"type=bogus&limit=0":           "event type is invalid: bogus",
		// A bex type is the feed's own, so it is repeated, underscores and
		// all, and includeBexEvents=true admits it.
		"type=" + events.TypeEnvVarsChanged:                                  "event type is invalid: " + events.TypeEnvVarsChanged,
		"includeBexEvents=true&type=" + events.TypeEnvVarsChanged + ",bogus": "event type is invalid: bogus",
		"includeBexEvents=yes&type=" + events.TypeEnvVarsChanged:             "event type is invalid: " + events.TypeEnvVarsChanged,
	} {
		refuses("services/web/events", query, http.StatusBadRequest, refusal)
	}
	refuses("services/"+nowhere+"/events", "type=bogus", http.StatusBadRequest, "event type is invalid: bogus")
	lists("services/web/events", "type=deploy_ended,build_ended")
	lists("services/web/events", "includeBexEvents=true&type="+events.TypeEnvVarsChanged)

	// The environment list asks for a project after the owners, and refuses
	// one that names no project it finds; a project it cannot find beside
	// one it finds is passed over.
	for query, refusal := range map[string]string{
		"":                                "at least one projectID is required",
		"projectId=":                      "at least one projectID is required",
		"projectId=,":                     "at least one projectID is required",
		"limit=0":                         "at least one projectID is required",
		"projectId=prj-nowhere":           "no projects found with the provided projectIDs",
		"projectId=prj-nowhere,prj-other": "no projects found with the provided projectIDs",
		"projectId=%20" + prj:             "no projects found with the provided projectIDs",
		"projectId=a%3Cb%3E":              "no projects found with the provided projectIDs",
		"projectId=prj-nowhere&limit=0":   "no projects found with the provided projectIDs",
	} {
		refuses("environments", query, http.StatusBadRequest, refusal)
	}
	for _, query := range []string{"projectId=" + prj, "projectId=prj-nowhere," + prj, "projectId=," + prj, "projectId=" + prj + "&projectId=prj-nowhere"} {
		lists("environments", query)
	}
	for _, query := range []string{"ownerId=tea-nowhere", "ownerId=tea-nowhere&projectId=prj-nowhere"} {
		refuses("environments", query, http.StatusNotFound, "not found: owners tea-nowhere")
	}
	for _, first := range append(before, "createdBefore=bogus", "createdBefore=2026-01-01T00:00:00Z&createdAfter=2027-01-01T00:00:00Z") {
		if got := env.restRaw("environments", first); got.status != http.StatusBadRequest || got.message == "at least one projectID is required" {
			t.Errorf("GET /v1/environments?%s = %d %q, want %s's own refusal first", first, got.status, got.message, first)
		}
	}

	// The log stream list refuses a setting before its owners. The census
	// holds no log stream store, so a request past the setting and the owners
	// answers its 503.
	for query, refusal := range map[string]string{
		"setting=bogus":                     "invalid setting bogus",
		"setting=send,bogus,bad2":           "invalid setting bogus",
		"setting=bad1&setting=bad2":         "invalid setting bad1",
		"setting=%20send":                   "invalid setting",
		"setting=SEND":                      "invalid setting",
		"setting=bogus&limit=0":             "invalid setting bogus",
		"setting=bogus&ownerId=tea-nowhere": "invalid setting bogus",
	} {
		refuses("logs/streams/resource", query, http.StatusBadRequest, refusal)
	}
	for _, query := range []string{"setting=", "setting=send,", "setting=send,drop"} {
		refuses("logs/streams/resource", query, http.StatusServiceUnavailable, "")
	}
	for _, first := range before {
		if got := env.restRaw("logs/streams/resource", "setting=bogus&"+first); got.status != http.StatusBadRequest || got.message == "invalid setting bogus" {
			t.Errorf("GET /v1/logs/streams/resource?setting=bogus&%s = %d %q, want %s's own refusal first", first, got.status, got.message, first)
		}
	}

	// Render takes any disk id, and lists no disk for one it does not hold.
	for _, query := range []string{"diskId=bogus", "diskId=dsk-nowhere", "diskId=a%3Cb%3E", "diskId=bogus,dsk-nowhere"} {
		if got := env.restRaw("disks", query); got.status != http.StatusOK || got.body != "[]\n" && got.body != "[]" {
			t.Errorf("GET /v1/disks?%s = %d %q, want 200 []", query, got.status, got.body)
		}
	}
}
