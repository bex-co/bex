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

package store

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// w9/m1191: production held 1,311 open rejects while the list stopped at the
// oldest 100, so no operator tool could reach the rest. The control-plane API
// pages through every one, in the order they were first seen, 1..500 a page.
func TestBillingExportIssuesPageThroughTheWholeQueue(t *testing.T) {
	s, ctx := newBillingTestStore(t)
	tenant, err := s.CreateTenant(ctx, "reject-queue", "hobby")
	if err != nil {
		t.Fatal(err)
	}
	seen := time.Now().UTC().Truncate(time.Hour).Add(-24 * time.Hour)
	var want []string
	for i := range 250 {
		id := fmt.Sprintf("tx-%03d", i)
		// Pairs share a first-seen time, so the transaction id orders them.
		first := seen.Add(time.Duration(i/2) * time.Minute)
		resolved := (*time.Time)(nil)
		if i%50 == 7 {
			resolved = &first
		} else {
			want = append(want, id)
		}
		if _, err := s.Pool.Exec(ctx, `INSERT INTO billing_export_issues
			(transaction_id, workspace_id, resource_kind, service_id, kind, tier, window_start,
			 event_name, issue_kind, error_code, error_message, first_seen_at, last_seen_at, resolved_at)
			VALUES ($1,$2,'sandbox','sbx-q','sandbox_cpu_seconds','',$3,'sandbox_compute_seconds',
			        'permanent_reject','invalid_request_error','at most 15 digits',$4,$4,$5)`,
			id, tenant.ID, first.Add(-48*time.Hour), first, resolved); err != nil {
			t.Fatal(err)
		}
	}
	api := &API{Store: newMemStore(), Token: "cp-secret", BillingOperations: s}
	h := api.Handler()
	list := func(query url.Values) (int, []BillingExportIssue, string) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/v1/billing/export-issues?"+query.Encode(), nil)
		req.Header.Set("Authorization", "Bearer cp-secret")
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		var body struct {
			Issues []BillingExportIssue `json:"issues"`
		}
		_ = json.Unmarshal(rr.Body.Bytes(), &body)
		return rr.Code, body.Issues, rr.Body.String()
	}

	var got []string
	after, pages := "", 0
	for {
		code, page, raw := list(url.Values{"limit": {"100"}, "after": {after}})
		if code != http.StatusOK {
			t.Fatalf("page after %q = %d %s", after, code, raw)
		}
		for _, issue := range page {
			got = append(got, issue.TransactionID)
		}
		pages++
		if len(page) < 100 {
			break
		}
		if pages == 5 {
			t.Fatalf("still paging after %d pages: the cursor does not advance", pages)
		}
		after = page[len(page)-1].TransactionID
	}
	if strings.Join(got, ",") != strings.Join(want, ",") || pages != 3 {
		t.Fatalf("paged %d open issues in %d pages, want the %d open ones in order in 3:\n%v", len(got), pages, len(want), got)
	}
	if code, page, _ := list(url.Values{}); code != http.StatusOK || len(page) != 100 || page[0].TransactionID != "tx-000" {
		t.Fatalf("default page = %d with %d issues, want the oldest 100", code, len(page))
	}
	if _, page, _ := list(url.Values{"status": {"all"}, "limit": {"500"}}); len(page) != 250 {
		t.Fatalf("status=all lists %d, want every issue, resolved ones too", len(page))
	}
	for name, query := range map[string]url.Values{
		"limit 0":       {"limit": {"0"}},
		"limit 501":     {"limit": {"501"}},
		"limit word":    {"limit": {"all"}},
		"unknown after": {"after": {"tx-missing"}},
	} {
		if code, _, raw := list(query); code != http.StatusBadRequest {
			t.Errorf("%s = %d %s, want 400", name, code, raw)
		}
	}
}
