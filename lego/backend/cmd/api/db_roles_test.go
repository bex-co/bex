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

	"github.com/bex-co/bex/lego/backend/internal/dbrole"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// bex-api brings its database up to its release and then grants the logins of
// the programs beside it what the release added (w33/m1199). On a first install
// no role exists yet, and an install that runs the S3 gateway and the log
// forwarder on bex-api's own login never has theirs: bex-api starts all the same,
// and grants the roles there are.
func TestOpenControlPlaneDBGrantsTheRolesThereAre(t *testing.T) {
	ctx := context.Background()
	released := dbrole.Roles()
	dbRoles = nil
	for _, role := range released {
		role.Name += "_api_test"
		testenv.FreshRole(t, role.Name)
		dbRoles = append(dbRoles, role)
	}
	t.Cleanup(func() { dbRoles = released })
	uri := testenv.EmptyDatabase(t)

	openControlPlaneDB(ctx, uri).Close() // log.Fatal, and with it the test binary, on a failure

	db, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for i := len(dbRoles) - 1; i >= 0; i-- { // the last alone first, with the others missing
		if _, err := db.Exec(ctx, "CREATE ROLE "+dbRoles[i].Name+" NOLOGIN"); err != nil {
			t.Fatal(err)
		}
		openControlPlaneDB(ctx, uri).Close()
		if granted, err := dbRoles[i].GrantMissing(ctx, db); err != nil || granted != nil {
			t.Errorf("after bex-api started, %s still lacked %v (%v)", dbRoles[i].Name, granted, err)
		}
	}
}
