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

package audit

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// TestAuditLogsAnswerAZeroLimitWithNoRow: Render's owner audit logs answer an
// explicit zero limit with [] (81 rows, read live 2026-12-24, w6/m1164), as
// its services list does, and the organization list shares their read. REST
// and GraphQL answer no row for `0`, `-0` and `00` without reading the log,
// while an absent limit still reads it.
func TestAuditLogsAnswerAZeroLimitWithNoRow(t *testing.T) {
	fs, mux, schema := filterHarness(t)
	fs.listRows = []store.AuditRow{{ID: "aud-1", WorkspaceID: "tea-owner", Caller: "admin-1", Verb: "apps.Scale",
		Resource: "workspace:tea-owner", Target: "service:srv-1", Outcome: "allowed", At: time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)}}
	rows := func(query string) (int, int) {
		t.Helper()
		rec := getAuditREST(t, mux, query)
		var out []any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil && rec.Code == http.StatusOK {
			t.Fatalf("GET ?%s: %v", query, err)
		}
		return rec.Code, len(out)
	}
	if code, n := rows("includeBexEvents=true"); code != http.StatusOK || n != 1 {
		t.Fatalf("an absent limit = %d with %d rows, want 200 and the fixture's row", code, n)
	}
	for _, zero := range []string{"0", "-0", "00"} {
		fs.gotWorkspace = ""
		if code, n := rows("includeBexEvents=true&limit=" + zero); code != http.StatusOK || n != 0 {
			t.Errorf("limit=%s = %d with %d rows, want 200 []", zero, code, n)
		}
		assertStoreNotQueried(t, fs)
	}

	count := func(args string) int {
		t.Helper()
		res := graphql.Do(graphql.Params{Schema: schema, RequestString: `{ auditLogs(ownerId:"tea-owner"` + args + `) { id } }`, Context: auditCtx()})
		if len(res.Errors) > 0 {
			t.Fatalf("auditLogs(%s): %v", args, res.Errors)
		}
		list, _ := res.Data.(map[string]any)["auditLogs"].([]any)
		return len(list)
	}
	if n := count(""); n != 1 {
		t.Errorf("GraphQL auditLogs with no limit listed %d rows, want the fixture's row", n)
	}
	if n := count(", limit: 0"); n != 0 {
		t.Errorf("GraphQL auditLogs(limit: 0) listed %d rows, want none, as REST", n)
	}
}
