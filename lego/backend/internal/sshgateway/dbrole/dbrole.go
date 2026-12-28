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

// Package dbrole single-sources the SSH gateway's least-privilege Postgres
// role surface: the grant DDL that bex-api (GrantMissing), the production script
// (scripts/ops/ssh-gateway-db-role.sh) and the CI least-privilege proof
// (dbrole_integration_test.go) all consume.
package dbrole

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// roleGrantsSQL is the least-privilege grant surface for the gateway's
// control-plane Postgres role (w7/m56, docs/ADR035-ssh.md §116). It is embedded
// from the same dbrole.sql that scripts/ops/ssh-gateway-db-role.sh applies in
// production, so the tested boundary (dbrole_integration_test.go) and the shipped
// boundary cannot drift.
//
//go:embed dbrole.sql
var roleGrantsSQL string

type requiredPrivilege struct {
	relation  string
	privilege string
	schema    bool
}

func (p requiredPrivilege) String() string { return p.relation + ":" + p.privilege }

var grantPattern = regexp.MustCompile(`(?m)^GRANT ([A-Z]+(?:, [A-Z]+)*) ON (?:(SCHEMA) )?([a-z_]+) TO __ROLE__;$`)

// requiredPrivileges derives the startup checks from the embedded DDL. The DDL
// remains the single source: adding or removing a grant changes provisioning,
// deploy reconciliation, scoped-role integration, and runtime preflight
// together instead of requiring a second hand-maintained table list.
func requiredPrivileges() ([]requiredPrivilege, error) { return parseGrants(roleGrantsSQL) }

var errNoGrants = errors.New("gateway grant DDL contains no recognized grants")

func parseGrants(ddl string) ([]requiredPrivilege, error) {
	matches := grantPattern.FindAllStringSubmatch(ddl, -1)
	if len(matches) == 0 {
		return nil, errNoGrants
	}
	out := make([]requiredPrivilege, 0, len(matches)*2)
	for _, match := range matches {
		for _, privilege := range strings.Split(match[1], ", ") {
			relation := match[3]
			schema := match[2] == "SCHEMA"
			if !schema {
				relation = "public." + relation
			}
			out = append(out, requiredPrivilege{relation: relation, privilege: privilege, schema: schema})
		}
	}
	return out, nil
}

// Role is the gateway's role, as scripts/ops/ssh-gateway-db-role.sh creates it.
const Role = "bex_ssh_gateway"

// MissingError names the privileges of this release the role does not have. A
// table the release's migrations have not made yet counts as missing too.
type MissingError struct{ Privileges []string }

func (e *MissingError) Error() string {
	return "required gateway privileges missing: " + strings.Join(e.Privileges, ", ")
}

// CheckRequiredPrivileges is the gateway's startup preflight. It checks the
// installed role, not merely dbrole.sql in source, so a migration whose grant
// reconciliation was skipped shows before any user's SSH/attach request
// reaches a latent SQLSTATE 42501. Error text contains only relation/privilege
// names; it never includes the connection URI or tenant data.
func CheckRequiredPrivileges(ctx context.Context, pool *pgxpool.Pool) error {
	required, err := requiredPrivileges()
	if err != nil {
		return err
	}
	return checkPrivileges(ctx, pool, "", required)
}

// WaitCanFix reports whether an error of CheckRequiredPrivileges can end
// without a new gateway process: bex-api has yet to migrate or grant, or the
// server is away (restarting, failing over, out of connections). A refused
// credential or any other answer of the server's cannot.
func WaitCanFix(err error) bool {
	if errors.Is(err, errNoGrants) {
		return false
	}
	var answer *pgconn.PgError
	if errors.As(err, &answer) {
		switch answer.Code[:2] {
		case "08", "53", "57": // connection, resources, operator intervention
			return true
		}
		return false
	}
	return true
}

// ErrNoRole is GrantMissing's answer while the role does not exist, as on a
// first install: scripts/ops/ssh-gateway-db-role.sh creates it, because
// bex-api's own role may not.
var ErrNoRole = errors.New("the gateway's role does not exist")

// GrantMissing gives role the privileges of this release it does not have yet,
// and returns their names. bex-api calls it right after its migrations, so a
// gateway of the same release never waits for the deploy's own grants step.
//
// It only grants. A bex-api pod of the older release that restarts during a
// roll runs it too, and must not take back what the newer one granted. Taking
// back a privilege a release dropped is ssh-gateway-db-role.sh's alone.
func GrantMissing(ctx context.Context, pool *pgxpool.Pool, role string) ([]string, error) {
	return grantMissing(ctx, pool, role, roleGrantsSQL)
}

func grantMissing(ctx context.Context, pool *pgxpool.Pool, role, ddl string) ([]string, error) {
	required, err := parseGrants(ddl)
	if err != nil {
		return nil, err
	}
	var granted []string
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		// Two pods granting on one table at once fail with "tuple concurrently
		// updated"; the second waits here and then finds nothing missing.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('bex ssh gateway grants'))`); err != nil {
			return err
		}
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT FROM pg_roles WHERE rolname = $1)`, role).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrNoRole
		}
		err := checkPrivileges(ctx, tx, role, required)
		missing := (*MissingError)(nil)
		if !errors.As(err, &missing) {
			return err
		}
		granted = missing.Privileges
		_, err = tx.Exec(ctx, roleGrants(ddl, role))
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("grant the gateway's role its privileges: %w", err)
	}
	return granted, nil
}

// roleGrants is ddl for one role.
func roleGrants(ddl, role string) string {
	return strings.ReplaceAll(ddl, "__ROLE__", pgx.Identifier{role}.Sanitize())
}

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// checkPrivileges returns a MissingError with every privilege of required that
// role, or the current user when it is empty, does not have. Without USAGE on
// the schema, which dbrole.sql grants first, a role has no use of its tables
// and may not even look them up, so they all count as missing.
func checkPrivileges(ctx context.Context, db querier, role string, required []requiredPrivilege) error {
	var missing []string
	noSchema := false
	for _, privilege := range required {
		if noSchema {
			missing = append(missing, privilege.String())
			continue
		}
		// to_regclass is null for a table that does not exist, where
		// has_table_privilege fails and would abort a caller's transaction.
		query := `SELECT CASE WHEN to_regclass($2) IS NULL THEN false
			ELSE has_table_privilege(COALESCE(NULLIF($1, ''), current_user)::name, to_regclass($2), $3) END`
		if privilege.schema {
			query = `SELECT has_schema_privilege(COALESCE(NULLIF($1, ''), current_user)::name, $2, $3)`
		}
		var allowed bool
		if err := db.QueryRow(ctx, query, role, privilege.relation, privilege.privilege).Scan(&allowed); err != nil {
			return fmt.Errorf("check required gateway privilege %s: %w", privilege, err)
		}
		if !allowed {
			missing = append(missing, privilege.String())
			noSchema = privilege.schema
		}
	}
	if len(missing) > 0 {
		return &MissingError{Privileges: missing}
	}
	return nil
}
