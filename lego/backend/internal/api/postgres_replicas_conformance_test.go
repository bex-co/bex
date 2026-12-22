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
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/postgres"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func conformReplicaPrimary(id, displayName, owner string, public bool, replicas ...string) *appv1alpha1.Database {
	db := conformDatabase(id)
	db.Labels = map[string]string{
		core.LabelTenant:    owner,
		core.LabelWorkspace: owner,
	}
	db.Spec = appv1alpha1.DatabaseSpec{
		Name:             displayName,
		Plan:             "pro-4gb",
		Version:          "16",
		StorageGB:        20,
		HighAvailability: true,
		Pooler:           true,
		Public:           public,
		DatabaseName:     "app",
		DatabaseUser:     "app_user",
	}
	db.Status = appv1alpha1.DatabaseStatus{
		Phase:          appv1alpha1.DBPhaseReady,
		CurrentVersion: "16",
		Host:           id + "-rw.default.svc.cluster.local",
		PoolerHost:     id + "-pool-rw.default.svc.cluster.local",
	}
	if public {
		db.Status.ExternalHost = id + ".db.bex.co"
		db.Status.PoolerExternalHost = id + "-pool.db.bex.co"
	}
	for _, rep := range replicas {
		db.Spec.ReadReplicas = append(db.Spec.ReadReplicas, appv1alpha1.DatabaseReadReplica{Name: rep})
		rs := appv1alpha1.DatabaseReadReplicaStatus{
			Name:         rep,
			InternalHost: id + "-ro-" + rep + "-ro.default.svc.cluster.local",
			PoolerHost:   id + "-rp-" + rep + ".default.svc.cluster.local",
			Syncing:      ptr.To(true),
		}
		if public {
			rs.ExternalHost = id + "-ro-" + rep + ".db.bex.co"
			rs.PoolerExternalHost = id + "-rp-" + rep + ".db.bex.co"
		}
		db.Status.ReadReplicaStatuses = append(db.Status.ReadReplicaStatuses, rs)
	}
	return db
}

// TestRenderConformancePostgresReadReplicas validates addressable read replicas
// through the composed REST (with rendertest OpenAPI validation), GraphQL, and
// MCP surfaces (w5/m1055).
func TestRenderConformancePostgresReadReplicas(t *testing.T) {
	const (
		pubID  = "dpg-d0000000000000001055"
		privID = "dpg-d0000000000000001056"
	)
	wsStore := newFakeWSStore()
	ws := mustCreate(t, wsStore, "Acme", store.PlanPro, "client-1")
	pubDB := conformReplicaPrimary(pubID, "orders", ws.ID, true, "analytics", "reporting")
	pubDB.Status.ExternalCertificate = appv1alpha1.DBExternalCertificatePubliclyTrusted
	privDB := conformReplicaPrimary(privID, "ledger", ws.ID, false, "privrep")

	cl := fakeClient(
		pubDB,
		privDB,
		conformDatastoreSecret(pubID+"-app", map[string]string{
			"username": "app_user", "password": "secret-orders", "dbname": "app",
			"uri": "postgresql://app_user:secret-orders@" + pubID + "-rw.default.svc.cluster.local:5432/app",
		}),
		conformDatastoreSecret(privID+"-app", map[string]string{
			"username": "app_user", "password": "secret-ledger", "dbname": "app",
			"uri": "postgresql://app_user:secret-ledger@" + privID + "-rw.default.svc.cluster.local:5432/app",
		}),
	)

	srv := NewServer(
		&core.Base{
			Client:    cl,
			Namespace: "default",
			Clock:     func() time.Time { return conformEpoch },
			Plans:     proPlan(),
		},
		Deps{
			WorkspaceStore: wsStore,
			Identities:     metadataIdentities{},
			Region:         "fsn1",
			DashboardURL:   "https://dashboard.bex.co",
		},
	)
	srv.HydraAdminURL = fakeHydraURL(t)
	srv.KratosURL = fakeConformKratos(t, "client-1", "alice@example.com")
	h := buildHandler(t, srv)

	type listItem struct {
		Cursor   string                `json:"cursor"`
		Postgres postgres.PostgresView `json:"postgres"`
	}
	decodeList := func(rec *httptest.ResponseRecorder) []listItem {
		t.Helper()
		var rows []listItem
		if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil {
			t.Fatalf("decode list: %v (%s)", err, rec.Body.String())
		}
		return rows
	}

	analyticsID := pubID + "-ro-analytics"
	reportingID := pubID + "-ro-reporting"
	privRepID := privID + "-ro-privrep"

	// 1. Default GET /v1/postgres and ?includeReplicas=true return primaries + replicas.
	defaultRows := decodeList(conformDo(t, h, http.MethodGet, "/v1/postgres", "", http.StatusOK))
	explicitTrue := decodeList(conformDo(t, h, http.MethodGet, "/v1/postgres?includeReplicas=true", "", http.StatusOK))
	if len(defaultRows) != 5 || len(explicitTrue) != 5 {
		t.Fatalf("includeReplicas default=%d true=%d, want 5 (2 primaries + 3 replicas)", len(defaultRows), len(explicitTrue))
	}
	byID := map[string]postgres.PostgresView{}
	for _, r := range defaultRows {
		byID[r.Postgres.ID] = r.Postgres
	}
	primaryRow := byID[pubID]
	if primaryRow.Role != postgres.RolePrimary || primaryRow.PrimaryPostgresID != "" || !primaryRow.HighAvailabilityEnabled || len(primaryRow.ReadReplicas) != 2 {
		t.Fatalf("primary row = %+v, want role=primary, empty primaryPostgresID, HA=true, 2 replicas", primaryRow)
	}
	repRow := byID[analyticsID]
	if repRow.Role != postgres.RoleReplica || repRow.PrimaryPostgresID != pubID || repRow.HighAvailabilityEnabled || len(repRow.ReadReplicas) != 0 {
		t.Fatalf("replica row = %+v, want role=replica, primaryPostgresID=%s, HA=false, empty readReplicas", repRow, pubID)
	}

	// 2. ?includeReplicas=false returns primaries only.
	primariesOnly := decodeList(conformDo(t, h, http.MethodGet, "/v1/postgres?includeReplicas=false", "", http.StatusOK))
	if len(primariesOnly) != 2 {
		t.Fatalf("includeReplicas=false returned %d rows, want 2 primaries", len(primariesOnly))
	}
	for _, r := range primariesOnly {
		if r.Postgres.Role != postgres.RolePrimary {
			t.Errorf("includeReplicas=false leaked non-primary row %+v", r.Postgres)
		}
	}

	// 3. Invalid includeReplicas value returns 400.
	conformDo(t, h, http.MethodGet, "/v1/postgres?includeReplicas=bogus", "", http.StatusBadRequest)

	// 4. Cursor pagination across mixed primary+replica rows has no gaps or duplicates.
	var paginatedIDs []string
	cursor := ""
	for page := 0; page < 5; page++ {
		path := "/v1/postgres?limit=2"
		if cursor != "" {
			path += "&cursor=" + url.QueryEscape(cursor)
		}
		rows := decodeList(conformDo(t, h, http.MethodGet, path, "", http.StatusOK))
		if len(rows) == 0 {
			break
		}
		for _, r := range rows {
			paginatedIDs = append(paginatedIDs, r.Postgres.ID)
		}
		cursor = rows[len(rows)-1].Cursor
		if len(rows) < 2 {
			break
		}
	}
	wantAllIDs := []string{pubID, analyticsID, reportingID, privID, privRepID}
	slices.Sort(wantAllIDs)
	sortedPaginated := slices.Clone(paginatedIDs)
	slices.Sort(sortedPaginated)
	if !slices.Equal(sortedPaginated, wantAllIDs) {
		t.Fatalf("REST paginated mixed primary+replica IDs = %v, want %v", paginatedIDs, wantAllIDs)
	}

	// 5. GET /v1/postgres/{replicaId} conforms to retrieve-postgres.
	getRec := conformDo(t, h, http.MethodGet, "/v1/postgres/"+analyticsID, "", http.StatusOK)
	var gotRep postgres.PostgresView
	if err := json.Unmarshal(getRec.Body.Bytes(), &gotRep); err != nil {
		t.Fatal(err)
	}
	if gotRep.ID != analyticsID || gotRep.Role != postgres.RoleReplica || gotRep.PrimaryPostgresID != pubID {
		t.Fatalf("GET replica = %+v", gotRep)
	}
	conformDo(t, h, http.MethodGet, "/v1/postgres/"+pubID+"-ro-missing", "", http.StatusNotFound)

	// 6. GET /v1/postgres/{replicaId}/connection-info (public + private) conforms to schema.
	pubCIRec := conformDo(t, h, http.MethodGet, "/v1/postgres/"+analyticsID+"/connection-info", "", http.StatusOK)
	var pubCI postgres.PostgresConnectionInfo
	if err := json.Unmarshal(pubCIRec.Body.Bytes(), &pubCI); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(pubCI.InternalConnectionString, analyticsID+"-ro.") ||
		!strings.Contains(pubCI.ExternalConnectionString, analyticsID+".db.bex.co") ||
		!strings.Contains(pubCI.InternalConnectionPoolString, pubID+"-rp-analytics.") ||
		!strings.Contains(pubCI.InternalConnectionPoolString, ":6432/") ||
		!strings.Contains(pubCI.ExternalConnectionPoolString, pubID+"-rp-analytics.db.bex.co:5432/") ||
		!strings.Contains(pubCI.PSQLCommand, analyticsID+".db.bex.co") ||
		len(pubCI.ReadReplicaConnectionStrings) != 0 {
		t.Fatalf("public replica connection-info = %+v", pubCI)
	}

	privCIRec := conformDo(t, h, http.MethodGet, "/v1/postgres/"+privRepID+"/connection-info", "", http.StatusOK)
	var privCI postgres.PostgresConnectionInfo
	if err := json.Unmarshal(privCIRec.Body.Bytes(), &privCI); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(privCI.InternalConnectionString, privRepID+"-ro.") || privCI.ExternalConnectionString != "" || privCI.ExternalConnectionPoolString != "" {
		t.Fatalf("private replica connection-info = %+v", privCI)
	}

	// 7. POST /v1/postgres/{replicaId}/restart returns 202 and stamps only that replica.
	restartRec := conformDo(t, h, http.MethodPost, "/v1/postgres/"+analyticsID+"/restart", "", http.StatusAccepted)
	if restartRec.Body.Len() != 0 {
		t.Fatalf("restart replica body = %q, want empty 202", restartRec.Body.String())
	}
	var updated appv1alpha1.Database
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: pubID}, &updated); err != nil {
		t.Fatal(err)
	}
	if updated.Spec.RestartedAt != "" || updated.Spec.ReadReplicas[0].RestartedAt == "" || updated.Spec.ReadReplicas[1].RestartedAt != "" {
		t.Fatalf("replica restart stamps: primary=%q analytics=%q reporting=%q",
			updated.Spec.RestartedAt, updated.Spec.ReadReplicas[0].RestartedAt, updated.Spec.ReadReplicas[1].RestartedAt)
	}

	// 8. A replica's name is the one field a PATCH changes on it, as Render's
	// replica General edits it (w6/m1160): the id stays and answers the new
	// name.
	renameRec := conformDo(t, h, http.MethodPatch, "/v1/postgres/"+analyticsID, `{"name":"renamed"}`, http.StatusOK)
	var renamed map[string]any
	if err := json.Unmarshal(renameRec.Body.Bytes(), &renamed); err != nil || renamed["id"] != analyticsID || renamed["name"] != "renamed" {
		t.Fatalf("PATCH {name} on a replica = %s, want %s named renamed", renameRec.Body, analyticsID)
	}
	// 9. Primary-only mutations addressed to a replica ID return 400 naming primaryPostgresID.
	for _, tc := range []struct {
		method, path, body string
	}{
		{http.MethodPatch, "/v1/postgres/" + analyticsID, `{"name":"renamed","diskSizeGB":30}`},
		{http.MethodDelete, "/v1/postgres/" + analyticsID, ""},
		{http.MethodPost, "/v1/postgres/" + analyticsID + "/suspend", ""},
		{http.MethodPost, "/v1/postgres/" + analyticsID + "/resume", ""},
		{http.MethodPost, "/v1/postgres/" + analyticsID + "/failover", ""},
		{http.MethodPost, "/v1/postgres/" + analyticsID + "/recovery", `{"restoreName":"copy","restoreTime":"2026-01-01T00:00:00Z"}`},
		{http.MethodPost, "/v1/postgres/" + analyticsID + "/export", ""},
	} {
		rec := conformDo(t, h, tc.method, tc.path, tc.body, http.StatusBadRequest)
		if !strings.Contains(rec.Body.String(), pubID) {
			t.Errorf("%s %s body = %s, want mention of primaryPostgresID %s", tc.method, tc.path, rec.Body.String(), pubID)
		}
	}
	// POST /v1/postgres/{replicaId}/credentials enforces OpClassMint first (403 on Bearer token),
	// and returns the primary-only 400 for an authorized session caller.
	conformDo(t, h, http.MethodPost, "/v1/postgres/"+analyticsID+"/credentials", `{"username":"rot1"}`, http.StatusForbidden)
	credRec := conformDoSession(t, h, http.MethodPost, "/v1/postgres/"+analyticsID+"/credentials", `{"username":"rot1"}`, http.StatusBadRequest)
	if !strings.Contains(credRec.Body.String(), pubID) {
		t.Errorf("session POST credentials on replica = %s, want mention of primaryPostgresID %s", credRec.Body.String(), pubID)
	}

	// 9. GraphQL databases(includeReplicas: true, limit: 2) cursor pagination covers all 5 rows.
	var gqlIDs []string
	gqlCursor := ""
	for page := 0; page < 5; page++ {
		vars := map[string]any{"limit": 2, "includeReplicas": true}
		if gqlCursor != "" {
			vars["cursor"] = gqlCursor
		}
		payload, _ := json.Marshal(map[string]any{
			"query": `query($limit: Int, $cursor: String, $includeReplicas: Boolean) {
				databases(limit: $limit, cursor: $cursor, includeReplicas: $includeReplicas) {
					id
					role
					primaryPostgresID
				}
			}`,
			"variables": vars,
		})
		rec := do(t, h, http.MethodPost, "/graphql", testToken, string(payload))
		if rec.Code != http.StatusOK {
			t.Fatalf("GraphQL databases => %d: %s", rec.Code, rec.Body.String())
		}
		var resp struct {
			Data struct {
				Databases []struct {
					ID                string `json:"id"`
					Role              string `json:"role"`
					PrimaryPostgresID string `json:"primaryPostgresID"`
				} `json:"databases"`
			} `json:"data"`
			Errors []any `json:"errors"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || len(resp.Errors) > 0 {
			t.Fatalf("GraphQL decode err=%v errors=%v body=%s", err, resp.Errors, rec.Body.String())
		}
		if len(resp.Data.Databases) == 0 {
			break
		}
		for _, item := range resp.Data.Databases {
			gqlIDs = append(gqlIDs, item.ID)
		}
		gqlCursor = resp.Data.Databases[len(resp.Data.Databases)-1].ID
		if len(resp.Data.Databases) < 2 {
			break
		}
	}
	sortedGQL := slices.Clone(gqlIDs)
	slices.Sort(sortedGQL)
	if !slices.Equal(sortedGQL, wantAllIDs) {
		t.Fatalf("GraphQL paginated mixed primary+replica IDs = %v, want %v", gqlIDs, wantAllIDs)
	}

	// 10. MCP list_postgres_instances and get_postgres conform to render-mcp-results.json.
	// Clear externalCertificate on the fixture (not in MCPResultExtensions["Postgres"]) for the MCP check.
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: pubID}, &updated); err != nil {
		t.Fatal(err)
	}
	updated.Status.ExternalCertificate = ""
	if err := cl.Update(context.Background(), &updated); err != nil {
		t.Fatal(err)
	}
	sess := mcpSessionAs(t, srv, "client-1")
	listRes, err := sess.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_postgres_instances"})
	if err != nil || listRes.IsError {
		t.Fatalf("MCP list_postgres_instances: err=%v res=%+v", err, listRes)
	}
	rendertest.AssertRenderMCPResult(t, "list_postgres_instances", listRes)
	if !strings.Contains(rendertest.MCPText(t, listRes), analyticsID) {
		t.Fatalf("MCP list_postgres_instances missing replica: %s", rendertest.MCPText(t, listRes))
	}
	getMCPRes, err := sess.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "get_postgres",
		Arguments: map[string]any{"postgresId": analyticsID},
	})
	if err != nil || getMCPRes.IsError {
		t.Fatalf("MCP get_postgres(replica): err=%v res=%+v", err, getMCPRes)
	}
	rendertest.AssertRenderMCPResult(t, "get_postgres", getMCPRes)
	if !strings.Contains(rendertest.MCPText(t, getMCPRes), `"primaryPostgresID":"`+pubID+`"`) {
		t.Fatalf("MCP get_postgres(replica) missing primaryPostgresID: %s", rendertest.MCPText(t, getMCPRes))
	}
	restartMCPRes, err := sess.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "restart_postgres",
		Arguments: map[string]any{"postgresId": reportingID},
	})
	if err != nil || restartMCPRes.IsError {
		t.Fatalf("MCP restart_postgres(replica): err=%v res=%+v", err, restartMCPRes)
	}
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: pubID}, &updated); err != nil {
		t.Fatal(err)
	}
	if updated.Spec.RestartedAt != "" || updated.Spec.ReadReplicas[1].RestartedAt == "" {
		t.Fatalf("MCP replica restart stamps: primary=%q reporting=%q", updated.Spec.RestartedAt, updated.Spec.ReadReplicas[1].RestartedAt)
	}
}

// TestScopedAPIKeyPostgresReplicaAccess proves that scoped API keys enforce
// postgres.view, postgres.credentials.view, and postgres.manage on replica IDs
// identically to primaries (including rejecting unauthorized writes BEFORE the
// primary-only 400 error), and that workspace-bound access isolates foreign
// replicas with 404.
func TestScopedAPIKeyPostgresReplicaAccess(t *testing.T) {
	const scopedID = "dpg-d0000000000000001057"
	db := conformReplicaPrimary(scopedID, "scoped", "tea-owner", true, "analytics")
	db.Status.ExternalCertificate = appv1alpha1.DBExternalCertificatePubliclyTrusted
	secret := conformDatastoreSecret(scopedID+"-app", map[string]string{
		"username": "app_user", "password": "secret-scoped", "dbname": "app",
		"uri": "postgresql://app_user:secret-scoped@" + scopedID + "-rw.default.svc.cluster.local:5432/app",
	})
	grants := &grantStore{grants: map[string]core.KeyGrant{
		"key-svc":    grantOf("services:read"),
		"key-view":   grantOf("postgres:read"),
		"key-creds":  grantOf("postgres:read", "postgres_credentials:read"),
		"key-manage": grantOf("postgres:read_write"),
	}}
	srv := NewServer(
		&core.Base{
			Client:    fakeClient(db, secret),
			Namespace: "default",
			Authz:     allowAllReplicaChecker{},
			Workspace: staticReplicaWorkspaceResolver{members: map[string]bool{"tea-owner": true, "tea-other": true}},
			KeyGrants: grants,
			Plans:     proPlan(),
		},
		Deps{},
	)
	keyID := func(clientID string) core.Identity {
		return core.Identity{Subject: clientID, ClientID: clientID, Method: core.MethodOAuth2}
	}
	restInWS := func(id core.Identity, ws, method, path, body string) (int, map[string]any) {
		t.Helper()
		ctx := core.WithIdentity(context.Background(), id)
		if ws != "" {
			ctx = core.WithWorkspace(ctx, ws)
		}
		req := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		mux := srv.restHandler()
		srv.withScopeClassREST(mux, mux).ServeHTTP(rec, req)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}

	const repID = scopedID + "-ro-analytics"

	// services:read key is refused 403 on every replica endpoint (existing and nonexistent).
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodGet, "/v1/postgres/" + repID, ""},
		{http.MethodGet, "/v1/postgres/" + scopedID + "-ro-ghost", ""},
		{http.MethodGet, "/v1/postgres/" + repID + "/connection-info", ""},
		{http.MethodPost, "/v1/postgres/" + repID + "/restart", ""},
		{http.MethodPatch, "/v1/postgres/" + repID, `{"name":"x"}`},
	} {
		if code, _ := restInWS(keyID("key-svc"), "tea-owner", tc.method, tc.path, tc.body); code != http.StatusForbidden {
			t.Errorf("key-svc %s %s = %d, want 403", tc.method, tc.path, code)
		}
	}

	// postgres.view key reads the replica and list, but is refused 403 on connection-info, restart, and PATCH/DELETE.
	if code, _ := restInWS(keyID("key-view"), "tea-owner", http.MethodGet, "/v1/postgres/"+repID, ""); code != http.StatusOK {
		t.Errorf("key-view GET replica = %d, want 200", code)
	}
	if code, _ := restInWS(keyID("key-view"), "tea-owner", http.MethodGet, "/v1/postgres/"+repID+"/connection-info", ""); code != http.StatusForbidden {
		t.Errorf("key-view GET connection-info = %d, want 403", code)
	}
	if code, _ := restInWS(keyID("key-view"), "tea-owner", http.MethodPost, "/v1/postgres/"+repID+"/restart", ""); code != http.StatusForbidden {
		t.Errorf("key-view POST restart = %d, want 403", code)
	}
	if code, _ := restInWS(keyID("key-view"), "tea-owner", http.MethodPatch, "/v1/postgres/"+repID, `{"name":"x"}`); code != http.StatusForbidden {
		t.Errorf("key-view PATCH replica = %d, want 403 (scope denied before primary-only 400)", code)
	}
	if code, _ := restInWS(keyID("key-view"), "tea-owner", http.MethodDelete, "/v1/postgres/"+repID, ""); code != http.StatusForbidden {
		t.Errorf("key-view DELETE replica = %d, want 403", code)
	}

	// postgres.credentials.view key reads replica connection-info, still cannot restart.
	if code, _ := restInWS(keyID("key-creds"), "tea-owner", http.MethodGet, "/v1/postgres/"+repID+"/connection-info", ""); code != http.StatusOK {
		t.Errorf("key-creds GET connection-info = %d, want 200", code)
	}
	if code, _ := restInWS(keyID("key-creds"), "tea-owner", http.MethodPost, "/v1/postgres/"+repID+"/restart", ""); code != http.StatusForbidden {
		t.Errorf("key-creds POST restart = %d, want 403", code)
	}

	// postgres.manage key restarts the replica (202), renames it (200), gets
	// primary-only 400 on any other PATCH field, DELETE and suspend, and is
	// still refused 403 on connection-info (requires postgres.credentials.view).
	if code, _ := restInWS(keyID("key-manage"), "tea-owner", http.MethodPost, "/v1/postgres/"+repID+"/restart", ""); code != http.StatusAccepted {
		t.Errorf("key-manage POST restart = %d, want 202", code)
	}
	if code, _ := restInWS(keyID("key-manage"), "tea-owner", http.MethodGet, "/v1/postgres/"+repID+"/connection-info", ""); code != http.StatusForbidden {
		t.Errorf("key-manage GET connection-info = %d, want 403", code)
	}
	if code, body := restInWS(keyID("key-manage"), "tea-owner", http.MethodPatch, "/v1/postgres/"+repID, `{"name":"x"}`); code != http.StatusOK {
		t.Errorf("key-manage PATCH {name} on a replica = %d (%v), want 200", code, body)
	}
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodPatch, "/v1/postgres/" + repID, `{"diskSizeGB":30}`},
		{http.MethodDelete, "/v1/postgres/" + repID, ""},
		{http.MethodPost, "/v1/postgres/" + repID + "/suspend", ""},
	} {
		code, body := restInWS(keyID("key-manage"), "tea-owner", tc.method, tc.path, tc.body)
		if code != http.StatusBadRequest {
			t.Errorf("key-manage %s %s = %d (%v), want 400", tc.method, tc.path, code, body)
		}
	}

	// Cross-workspace bound key gets 404 on every replica endpoint (never 400 or 200).
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodGet, "/v1/postgres/" + repID, ""},
		{http.MethodGet, "/v1/postgres/" + repID + "/connection-info", ""},
		{http.MethodPost, "/v1/postgres/" + repID + "/restart", ""},
		{http.MethodPatch, "/v1/postgres/" + repID, `{"name":"x"}`},
	} {
		if code, _ := restInWS(keyID("key-manage"), "tea-other", tc.method, tc.path, tc.body); code != http.StatusNotFound {
			if tc.path == "/v1/postgres/"+repID+"/connection-info" {
				// key-manage lacks postgres.credentials.view so scope rejects before workspace lookup.
				if code != http.StatusForbidden {
					t.Errorf("cross-workspace %s %s = %d, want 403 or 404", tc.method, tc.path, code)
				}
				continue
			}
			t.Errorf("cross-workspace %s %s = %d, want 404", tc.method, tc.path, code)
		}
	}
	if code, _ := restInWS(keyID("key-creds"), "tea-other", http.MethodGet, "/v1/postgres/"+repID+"/connection-info", ""); code != http.StatusNotFound {
		t.Errorf("cross-workspace key-creds GET connection-info = %d, want 404", code)
	}
}

type allowAllReplicaChecker struct{}

func (allowAllReplicaChecker) Check(context.Context, string, string, string) (bool, error) {
	return true, nil
}

type staticReplicaWorkspaceResolver struct {
	members map[string]bool
}

func (r staticReplicaWorkspaceResolver) Tenant(context.Context, core.Identity) (string, bool) {
	return "tea-owner", true
}

func (r staticReplicaWorkspaceResolver) IsMember(_ context.Context, _ core.Identity, tenantID string) (bool, error) {
	return r.members[tenantID], nil
}
