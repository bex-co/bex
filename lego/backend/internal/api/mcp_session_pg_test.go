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
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// Two bex-api replicas over one control-plane Postgres (w37/m946): a session
// initialized through either keeps the workspace it selected on both, until
// the selection expires, after which a caller with two workspaces is asked to
// choose again.
func TestMCPSelectionSurvivesReplicasPG(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	if err := store.Migrate(uri); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	clear := func() {
		if _, err := pool.Exec(context.Background(), `DELETE FROM mcp_session_workspaces WHERE subject = $1`, person.Subject); err != nil {
			t.Fatal(err)
		}
	}
	clear()
	t.Cleanup(clear)

	_, second, requireExpired := runSelectionAcrossReplicas(t, store.NewPGStore(pool))
	var rows int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM mcp_session_workspaces WHERE subject = $1 AND workspace_id = $2`, person.Subject, second.ID).Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("selection rows = %d, %v; want the one both replicas read", rows, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE mcp_session_workspaces SET expires_at = now() - interval '1 second' WHERE subject = $1`, person.Subject); err != nil {
		t.Fatal(err)
	}
	requireExpired()
}
