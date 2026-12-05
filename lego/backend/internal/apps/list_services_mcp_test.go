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

package apps

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestListServicesAcceptsIncludePreviews is w4/660: Render's list_services
// takes includePreviews. bex has no preview services, so the flag is accepted
// either way and the list is the same as with no arguments.
func TestListServicesAcceptsIncludePreviews(t *testing.T) {
	svc, _ := newService(nil, sampleApp("web"), sampleApp("api"))
	session := displayNameMCPSession(t, svc)
	text := func(args map[string]any) string {
		t.Helper()
		res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_services", Arguments: args})
		if err != nil || res.IsError || len(res.Content) != 1 {
			t.Fatalf("list_services %v: err=%v result=%+v", args, err, res)
		}
		return res.Content[0].(*mcp.TextContent).Text
	}
	want := text(nil)
	for _, args := range []map[string]any{{"includePreviews": true}, {"includePreviews": false}} {
		if got := text(args); got != want {
			t.Errorf("list_services %v = %s, want the list with no arguments: %s", args, got, want)
		}
	}
}

// TestListServicesTypeAndCompactMode is w5/205: Render's list_services takes
// type, one of its five service types, and mode (render-mcp-server #297).
// type lists the services REST's ?type= lists; mode=compact answers each
// one's id, name and type, the same three the full answer carries, and
// mode=full, the default, the whole service. An unknown value is refused.
func TestListServicesTypeAndCompactMode(t *testing.T) {
	web := sampleApp("web")
	web.Spec.DisplayName = "Storefront"
	worker := sampleApp("worker")
	worker.Spec.Type = appv1alpha1.TypeBackgroundWorker
	cron := sampleApp("cron")
	cron.Spec.Type = appv1alpha1.TypeCronJob
	cron.Spec.Schedule = "0 * * * *"
	svc, _ := newService(nil, web, worker, cron)
	session := displayNameMCPSession(t, svc)
	call := func(args map[string]any) *mcp.CallToolResult {
		t.Helper()
		res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_services", Arguments: args})
		if err != nil {
			t.Fatalf("list_services %v: %v", args, err)
		}
		return res
	}
	text := func(args map[string]any) string {
		t.Helper()
		res := call(args)
		if res.IsError {
			t.Fatalf("list_services %v: %s", args, mcpResultText(res))
		}
		// The full answer's Service shape is TestMCPResultConformance's, on a
		// server with a dashboard URL; this fixture has none.
		if args["mode"] == "compact" {
			rendertest.AssertRenderMCPModeResult(t, "list_services", "compact", res)
		}
		return mcpResultText(res)
	}
	type idNameType struct{ ID, Name, Type string }
	decode := func(raw string) []idNameType {
		t.Helper()
		var items []idNameType
		if err := json.Unmarshal([]byte(raw), &items); err != nil {
			t.Fatalf("decode %s: %v", raw, err)
		}
		slices.SortFunc(items, func(a, b idNameType) int { return cmp.Compare(a.Name, b.Name) })
		return items
	}

	full := text(nil)
	if got := text(map[string]any{"mode": "full"}); got != full {
		t.Errorf("mode=full = %s, want the default answer %s", got, full)
	}
	compactText := text(map[string]any{"mode": "compact"})
	var compactKeys []map[string]any
	if err := json.Unmarshal([]byte(compactText), &compactKeys); err != nil || len(compactKeys) != 3 {
		t.Fatalf("mode=compact = %s, want three services", compactText)
	}
	for _, item := range compactKeys {
		if len(item) != 3 {
			t.Errorf("mode=compact item %v, want only id, name and type", item)
		}
	}
	if compact := decode(compactText); !slices.Equal(compact, decode(full)) {
		t.Errorf("mode=compact = %v, want the full answer's id, name and type %v", compact, decode(full))
	}
	if got := decode(compactText); !slices.ContainsFunc(got, func(s idNameType) bool { return s.Name == "Storefront" }) {
		t.Errorf("mode=compact names %v, want Render's name, the display name", got)
	}

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	for _, typ := range mcpListServicesTypes {
		rec := httptest.NewRecorder()
		validated(t, mux).ServeHTTP(rec, httptest.NewRequest("GET", "/v1/services?type="+typ, nil))
		var page []serviceWithCursor
		if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
			t.Fatalf("REST ?type=%s: %d %s", typ, rec.Code, rec.Body.String())
		}
		var rest []idNameType
		for _, row := range page {
			rest = append(rest, idNameType{row.Service.ID, row.Service.Name, row.Service.Type})
		}
		slices.SortFunc(rest, func(a, b idNameType) int { return cmp.Compare(a.Name, b.Name) })
		for _, mode := range []string{"full", "compact"} {
			got := decode(text(map[string]any{"type": typ, "mode": mode}))
			if len(got) == 0 && len(rest) == 0 {
				continue
			}
			if !slices.Equal(got, rest) {
				t.Errorf("type=%s mode=%s = %v, want REST ?type=%s's %v", typ, mode, got, typ, rest)
			}
		}
	}

	for _, args := range []map[string]any{{"type": "worker"}, {"mode": "summary"}} {
		if res := call(args); !res.IsError {
			t.Errorf("list_services %v = %s, want a refusal", args, mcpResultText(res))
		}
	}
}
