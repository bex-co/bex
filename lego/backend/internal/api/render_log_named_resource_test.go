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
	"time"
)

// w6/382: Render's /v1/logs, /logs/values and /logs/subscribe answer a
// resource named with no project that they cannot find by the value's first
// letters, in the order the resources are named (read live 2026-12-24 with
// the reference account's Render CLI login):
//
//   - `srv…` or `crn…` is looked up as a service: 404 `not found: service:
//     <value>`, `srvx` and `srv-short` too;
//   - `dpg…`, `red…`, `job…`, `sbg…` or `wfl…` is 404 `not found`;
//   - anything else, a name or an id of another kind, is 400 `unknown
//     resource type for logs: <value>`;
//   - each answers after a parameter that does not parse and `region` without
//     a project, and before the window, a zero limit and every filter.
//
// bex also reads a service by its name and a build source by its bds- id;
// one it cannot find answers what Render answers for its first letters. A
// resource of another workspace answers as one that exists nowhere, and a
// value is repeated only when it is made of an id's characters (ADR006).
func TestRenderLogReadsAnswerANamedResourceTheyCannotFindInRendersWords(t *testing.T) {
	const (
		foreignSrv = "srv-cccccccccccccccccccc"
		foreignCrn = "crn-cccccccccccccccccccc"
		nowhere    = "c185th5c2rvvnhbfiltj"
		own        = "srv-aaaaaaaaaaaaaaaaaaaa"
	)
	env := newCensusEnv(t, tenantWebApp("tea-b", foreignSrv, "foreign"), tenantWebApp("tea-b", foreignCrn, "foreign-cron"))
	now := currentHour()
	inverted := "&startTime=" + now.Format(time.RFC3339) + "&endTime=" + now.Add(-time.Hour).Format(time.RFC3339)
	read := func(path string) (int, string, string) {
		t.Helper()
		rec := do(t, env.h, http.MethodGet, path, testToken, "")
		var body struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		return rec.Code, body.Message, strings.TrimSpace(rec.Body.String())
	}
	service := func(id string) string { return "not found: service: " + id }
	unknown := func(value string) string { return "unknown resource type for logs: " + value }
	type answer struct {
		status  int
		message string
	}
	notFound := answer{http.StatusNotFound, "not found"}
	for _, path := range []string{"/v1/logs?", "/v1/logs/values?label=instance&", "/v1/logs/subscribe?"} {
		path += "ownerId=tea-a&resource="
		for resources, want := range map[string]answer{
			// A service or a cron job, of nothing or of another workspace.
			"srv-" + nowhere: {http.StatusNotFound, service("srv-" + nowhere)},
			"crn-" + nowhere: {http.StatusNotFound, service("crn-" + nowhere)},
			foreignSrv:       {http.StatusNotFound, service(foreignSrv)},
			foreignCrn:       {http.StatusNotFound, service(foreignCrn)},
			"srv-short":      {http.StatusNotFound, service("srv-short")},
			"srvx":           {http.StatusNotFound, service("srvx")},
			// The other kinds Render's log reads look up.
			"dpg-" + nowhere:        notFound,
			"red-" + nowhere:        notFound,
			"job-" + nowhere:        notFound,
			"sbg-" + nowhere:        notFound,
			"wfl-" + nowhere:        notFound,
			env.foreign["pg"]:       notFound,
			env.foreign["kv"]:       notFound,
			env.foreign["sbg"]:      notFound,
			"dpg-" + nowhere + "-a": notFound,
			// A group id whose xid does not decode, which the group routes
			// refuse, is one these reads cannot find (read live, w6/395).
			"sbg-aaaaaaaaaaaaaaaaaaaa": notFound,
			"sbg-aaaaaaaaaaaaaaaaaaag": notFound,
			// Any other value: a name, of nothing or of another workspace, and
			// an id of a kind Render's log reads do not read, bex's bds- included.
			"my-service":     {http.StatusBadRequest, unknown("my-service")},
			"foreign":        {http.StatusBadRequest, unknown("foreign")},
			"evm-" + nowhere: {http.StatusBadRequest, unknown("evm-" + nowhere)},
			"bds-" + nowhere: {http.StatusBadRequest, unknown("bds-" + nowhere)},
			"SRV-UPPER":      {http.StatusBadRequest, "unknown resource type for logs"},
			"a%20b":          {http.StatusBadRequest, "unknown resource type for logs"},
			// Several: the first it cannot find, in the order named.
			own + "&resource=srv-" + nowhere:                {http.StatusNotFound, service("srv-" + nowhere)},
			"my-service&resource=srv-" + nowhere:            {http.StatusBadRequest, unknown("my-service")},
			"srv-" + nowhere + "&resource=my-service":       {http.StatusNotFound, service("srv-" + nowhere)},
			"dpg-" + nowhere + "&resource=srv-" + nowhere:   notFound,
			"sbg-" + nowhere + "&resource=srv-" + nowhere:   notFound,
			"srv-" + nowhere + "&resource=sbg-" + nowhere:   {http.StatusNotFound, service("srv-" + nowhere)},
			"srv-" + nowhere + "&resource=srv-" + nowhere:   {http.StatusNotFound, service("srv-" + nowhere)},
			"api&resource=" + foreignSrv + "&resource=nope": {http.StatusNotFound, service(foreignSrv)},
			// Before the window, a zero limit and every filter.
			"srv-" + nowhere + inverted:                  {http.StatusNotFound, service("srv-" + nowhere)},
			"srv-" + nowhere + "&limit=0":                {http.StatusNotFound, service("srv-" + nowhere)},
			"srv-" + nowhere + "&instance=bogus":         {http.StatusNotFound, service("srv-" + nowhere)},
			"srv-" + nowhere + "&type=bogus":             {http.StatusNotFound, service("srv-" + nowhere)},
			"srv-" + nowhere + "&level=bogus":            {http.StatusNotFound, service("srv-" + nowhere)},
			"srv-" + nowhere + "&direction=bogus":        {http.StatusNotFound, service("srv-" + nowhere)},
			"srv-" + nowhere + "&statusCode=abc":         {http.StatusNotFound, service("srv-" + nowhere)},
			"my-service" + inverted:                      {http.StatusBadRequest, unknown("my-service")},
			"my-service&limit=0":                         {http.StatusBadRequest, unknown("my-service")},
			"my-service&instance=bogus":                  {http.StatusBadRequest, unknown("my-service")},
			"sbg-" + nowhere + "&instance=bogus":         notFound,
			"sbg-" + nowhere + "&type=app":               notFound,
			"sbg-" + nowhere + "&limit=0":                notFound,
			"sbg-" + nowhere + "&sandbox=sbx-" + nowhere: notFound,
			"job-" + nowhere + "&instance=bogus":         notFound,
			"dpg-" + nowhere + "&type=request":           notFound,
			// After a parameter that does not parse and a region alone.
			"srv-" + nowhere + "&startTime=garbage": {http.StatusBadRequest, ""},
			"my-service&startTime=garbage":          {http.StatusBadRequest, ""},
			"srv-" + nowhere + "&region=oregon":     {http.StatusBadRequest, "region requires project"},
			"my-service&region=oregon":              {http.StatusBadRequest, "region requires project"},
		} {
			status, msg, body := read(path + resources)
			if want.message == "" {
				if status != want.status || !strings.Contains(msg, "startTime") {
					t.Errorf("GET %s%s = %d %s, want startTime's 400", path, resources, status, body)
				}
				continue
			}
			if status != want.status || msg != want.message {
				t.Errorf("GET %s%s = %d %s, want %d %q", path, resources, status, body, want.status, want.message)
			}
		}
	}
	// A service named by its name still reads, bex's extension.
	if status, _, body := read("/v1/logs?ownerId=tea-a&resource=api"); status != http.StatusOK {
		t.Errorf("GET /v1/logs?resource=api = %d %s, want the service's page", status, body)
	}
}
