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
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/postgres"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestComposedMCPQueryHonorsAllowlist runs query_render_postgres through the
// composed /mcp handler with Deps.MCPEgressIPs set, as bex-api wires
// BEX_MCP_EGRESS_IPS (w37/m944): an allowlist that misses one address is
// Render's failed connection naming its block, and runs no SQL; a private
// database is Render's refusal; an allowlist that covers both answers rows.
func TestComposedMCPQueryHonorsAllowlist(t *testing.T) {
	workspaceStore := newFakeWSStore()
	ws := mustCreate(t, workspaceStore, "acl", "hobby", "client-1")
	var objs []*appv1alpha1.Database
	for name, cidrs := range map[string][]string{
		"office-db":  {"203.0.113.0/24"},
		"private-db": nil,
		"covered-db": {"203.0.113.0/24", "2001:db8::/32"},
	} {
		db := ownedDB(name, ws.ID)
		db.Spec.Plan = "free"
		db.Spec.Public = len(cidrs) > 0
		for _, cidr := range cidrs {
			db.Spec.IPAllowList = append(db.Spec.IPAllowList, appv1alpha1.IPAllowEntry{CIDR: cidr})
		}
		db.Status = appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseReady, SecretName: name + "-app"}
		objs = append(objs, db)
	}
	cl := fakeClient(objs[0], objs[1], objs[2],
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "office-db-app", Namespace: "default"}, Data: map[string][]byte{"uri": []byte("postgres://office")}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "private-db-app", Namespace: "default"}, Data: map[string][]byte{"uri": []byte("postgres://private")}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "covered-db-app", Namespace: "default"}, Data: map[string][]byte{"uri": []byte("postgres://covered")}},
	)
	base := &core.Base{Client: cl, Namespace: "default", Workspace: &apiFakeResolver{store: workspaceStore}}
	srv := NewServer(base, Deps{
		WorkspaceStore: workspaceStore,
		MCPEgressIPs:   []netip.Addr{netip.MustParseAddr("203.0.113.7"), netip.MustParseAddr("2001:db8::7")},
	})
	var ran []string
	srv.Postgres.SetQueryExecutorForTest(func(_ context.Context, uri, _ string, _ bool) (postgres.QueryResult, error) {
		ran = append(ran, uri)
		return postgres.QueryResult{Columns: []string{"one"}, Rows: [][]any{{int64(1)}}, RowCount: 1}, nil
	})
	handler := srv.mcpHTTPHandler()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := core.WithIdentity(r.Context(), core.Identity{Subject: "client-1", Method: "session"})
		handler.ServeHTTP(w, r.WithContext(ctx))
	}))
	defer ts.Close()

	call := func(postgresID string) (text string, isError bool) {
		t.Helper()
		args, _ := json.Marshal(map[string]string{"workspaceId": ws.ID, "postgresId": postgresID, "sql": "SELECT 1 AS one"})
		body := `{"jsonrpc":"2.0","id":41,"method":"tools/call","params":{"name":"query_render_postgres","arguments":` + string(args) + `}}`
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, ts.URL, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set(mcpSessionHeader, newMCPSessionID())
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		raw, _ := io.ReadAll(resp.Body)
		var env struct {
			Result struct {
				Content []struct{ Text string } `json:"content"`
				IsError bool                    `json:"isError"`
			} `json:"result"`
		}
		if err := json.Unmarshal(raw, &env); err != nil || len(env.Result.Content) != 1 {
			t.Fatalf("tools/call => %d %s (%v)", resp.StatusCode, raw, err)
		}
		return env.Result.Content[0].Text, env.Result.IsError
	}

	advice := "To query it, add the following to the allowlist in the Access control section of the database's page in the bex Dashboard: "
	if text, isError := call("office-db"); !isError || text != "Error connecting to database: refused by the database's IP allowlist\n\n"+
		"This database only accepts external connections from IP addresses on its allowlist, which may not include the address this MCP server connects from. "+
		advice+"2001:db8::7/128." {
		t.Fatalf("office-db => isError=%v %q", isError, text)
	}
	if text, isError := call("private-db"); !isError || text != "This database blocks all external connections because its IP allowlist is empty, so this tool can't reach it. "+
		advice+"203.0.113.7/32, 2001:db8::7/128. The MCP server can connect from any address listed, so add all of them." {
		t.Fatalf("private-db => isError=%v %q", isError, text)
	}
	if text, isError := call("covered-db"); isError || text != `[{"one":1}]` {
		t.Fatalf("covered-db => isError=%v %q, want rows", isError, text)
	}
	if len(ran) != 1 || ran[0] != "postgres://covered" {
		t.Fatalf("executor ran for %v, want only covered-db", ran)
	}
}
