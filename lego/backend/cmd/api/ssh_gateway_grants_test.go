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

package main

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bex-co/bex/lego/backend/internal/sshgateway/dbrole"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// bex-api brings its database up to its release and then grants the SSH
// gateway's role what the release added (w33/m1199). On a first install the
// role does not exist yet, and bex-api starts all the same.
func TestOpenControlPlaneDBGrantsTheSSHGateway(t *testing.T) {
	ctx := context.Background()
	uri := testenv.EmptyDatabase(t)
	db, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var exists bool
	if err := db.QueryRow(ctx, "SELECT EXISTS (SELECT FROM pg_roles WHERE rolname = $1)", dbrole.Role).Scan(&exists); err != nil {
		t.Fatal(err)
	}
	if exists {
		t.Fatalf("role %s exists on the test Postgres: this test needs a server without it", dbrole.Role)
	}

	openControlPlaneDB(ctx, uri).Close() // log.Fatal, and with it the test binary, on a failure

	if _, err := db.Exec(ctx, "CREATE ROLE "+dbrole.Role+" NOLOGIN"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		admin, err := pgxpool.New(context.Background(), uri)
		if err == nil {
			_, err = admin.Exec(context.Background(), "DROP OWNED BY "+dbrole.Role+"; DROP ROLE "+dbrole.Role)
			admin.Close()
		}
		if err != nil {
			t.Errorf("drop role %s: %v", dbrole.Role, err)
		}
	})
	openControlPlaneDB(ctx, uri).Close()
	var granted bool
	if err := db.QueryRow(ctx, "SELECT has_table_privilege($1::name, 'agent_session_turns', 'SELECT')", dbrole.Role).Scan(&granted); err != nil || !granted {
		t.Errorf("after bex-api started, the gateway's role reads agent_session_turns: %v, %v", granted, err)
	}
}
