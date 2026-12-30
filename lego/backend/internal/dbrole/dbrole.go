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

// Package dbrole is the least-privilege logins of the programs that read the
// control plane's database beside bex-api: the SSH gateway, the S3 gateway and
// the log forwarder. Each role's grants are one .sql file here, which bex-api
// (GrantMissing), scripts/ops/control-plane-db-role.sh and the tests all apply,
// so the tested boundary and the shipped one cannot drift.
package dbrole

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"log"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// Role is one program's login.
type Role struct {
	// Name is the Postgres role, as scripts/ops/control-plane-db-role.sh creates it.
	// A test sets its own: roles belong to the whole server, which tests share.
	Name string
	// Program is the script's argument and the program's name in the log.
	Program string
	// grants is the DDL, with __ROLE__ for Name.
	grants string
}

//go:embed ssh-gateway.sql
var sshGatewayGrants string

//go:embed s3gw.sql
var s3GatewayGrants string

//go:embed log-forwarder.sql
var logForwarderGrants string

// The three logins.
var (
	SSHGateway   = Role{Name: "bex_ssh_gateway", Program: "ssh-gateway", grants: sshGatewayGrants}
	S3Gateway    = Role{Name: "bex_s3gw", Program: "s3gw", grants: s3GatewayGrants}
	LogForwarder = Role{Name: "bex_log_forwarder", Program: "log-forwarder", grants: logForwarderGrants}
)

// Roles is every login bex-api grants to.
func Roles() []Role { return []Role{SSHGateway, S3Gateway, LogForwarder} }

// grantDDL is the statements that give r its privileges.
func (r Role) grantDDL() string {
	return strings.ReplaceAll(r.grants, "__ROLE__", pgx.Identifier{r.Name}.Sanitize())
}

// requiredPrivilege is one privilege on a schema, a table or one column of it.
type requiredPrivilege struct {
	relation  string
	column    string
	privilege string
	schema    bool
}

func (p requiredPrivilege) String() string {
	if p.column != "" {
		return p.relation + "." + p.column + ":" + p.privilege
	}
	return p.relation + ":" + p.privilege
}

var (
	grantPattern     = regexp.MustCompile(`^GRANT (.+) ON (?:(SCHEMA) )?([a-z_]+) TO __ROLE__;$`)
	privilegePattern = regexp.MustCompile(`^([A-Z]+)(?: \(([a-z_]+(?:, [a-z_]+)*)\))?(?:, |$)`)
)

// errBadGrants is a grants file requiredPrivileges cannot read.
var errBadGrants = errors.New("the role's grant DDL is not one GRANT … TO __ROLE__; a line")

// requiredPrivileges derives r's privileges from its DDL, which stays the single
// source: adding or removing a grant changes provisioning, the deploy's
// reconciliation, the tests and the programs' own checks together.
func (r Role) requiredPrivileges() ([]requiredPrivilege, error) {
	var out []requiredPrivilege
	for _, line := range strings.Split(r.grants, "\n") {
		if line == "" || strings.HasPrefix(line, "--") {
			continue
		}
		match := grantPattern.FindStringSubmatch(line)
		if match == nil {
			return nil, fmt.Errorf("%w: %s", errBadGrants, line)
		}
		on := requiredPrivilege{relation: match[3], schema: match[2] == "SCHEMA"}
		if !on.schema {
			on.relation = "public." + on.relation
		}
		for rest := match[1]; rest != ""; {
			privilege := privilegePattern.FindStringSubmatch(rest)
			if privilege == nil {
				return nil, fmt.Errorf("%w: %s", errBadGrants, line)
			}
			rest = rest[len(privilege[0]):]
			on.privilege = privilege[1]
			for _, column := range strings.Split(privilege[2], ", ") { // one empty name for the whole table
				on.column = column
				out = append(out, on)
			}
		}
	}
	if len(out) == 0 {
		return nil, errBadGrants
	}
	return out, nil
}

// missingError names the privileges of this release a role does not have. A
// table or column the release's migrations have not made yet counts as missing
// too.
type missingError struct{ Privileges []string }

func (e *missingError) Error() string {
	return "required database privileges missing: " + strings.Join(e.Privileges, ", ")
}

// check returns a missingError while the login pool connects as lacks a
// privilege r's program needs. It checks the login in use, not the DDL in
// source, so a grant that was never applied shows before a request reaches a
// latent SQLSTATE 42501. bex-api's own role, which owns every table, passes.
// Error text holds relation and privilege names only.
func (r Role) check(ctx context.Context, pool *pgxpool.Pool) error {
	required, err := r.requiredPrivileges()
	if err != nil {
		return err
	}
	return checkPrivileges(ctx, pool, "", required)
}

// ReleasePoll is how often a waiting program looks again. Its readiness probe
// adds its own period.
const ReleasePoll = 2 * time.Second

// WaitForRelease returns once the database has this release's migrations and
// pool's login has r's privileges. Both are bex-api's to make, and a release
// rolls r's program beside it (w33/m1199). It logs each new thing it waits for,
// and returns what waiting cannot fix, such as a refused password, or ctx's
// error.
func (r Role) WaitForRelease(ctx context.Context, pool *pgxpool.Pool, poll time.Duration) error {
	return r.wait(ctx, func(ctx context.Context) error {
		if err := r.check(ctx, pool); err != nil {
			return err
		}
		return store.CheckMigrated(ctx, pool)
	}, poll)
}

func (r Role) wait(ctx context.Context, check func(context.Context) error, poll time.Duration) error {
	logged := ""
	for {
		err := check(ctx)
		if err == nil || !waitCanFix(err) {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err.Error() != logged {
			logged = err.Error()
			log.Printf("%s: not Ready until its database has this release's migrations and grants: %v", r.Program, err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(poll):
		}
	}
}

// waitCanFix reports whether an error of a check can end without a new process:
// bex-api has yet to migrate or grant, or the server is away (restarting,
// failing over, out of connections). A refused credential or any other answer of
// the server's cannot.
func waitCanFix(err error) bool {
	if errors.Is(err, errBadGrants) {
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

// ErrNoRole is GrantMissing's answer while the role does not exist:
// scripts/ops/control-plane-db-role.sh creates it, because bex-api's own role
// may not.
var ErrNoRole = errors.New("the database role does not exist")

// GrantMissing gives r the privileges of this release it does not have yet, and
// returns their names. bex-api calls it right after its migrations, so a program
// of the same release never waits for the deploy's own grants step.
//
// It only grants. A bex-api pod of the older release that restarts during a
// roll runs it too, and must not take back what the newer one granted. Taking
// back a privilege a release dropped is control-plane-db-role.sh's alone.
func (r Role) GrantMissing(ctx context.Context, pool *pgxpool.Pool) ([]string, error) {
	required, err := r.requiredPrivileges()
	if err != nil {
		return nil, err
	}
	var granted []string
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		// Two pods granting on one table at once fail with "tuple concurrently
		// updated"; the second waits here and then finds nothing missing. One lock
		// for every role, because their grants share tables.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('bex ssh gateway grants'))`); err != nil {
			return err
		}
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT FROM pg_roles WHERE rolname = $1)`, r.Name).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrNoRole
		}
		err := checkPrivileges(ctx, tx, r.Name, required)
		missing := (*missingError)(nil)
		if !errors.As(err, &missing) {
			return err
		}
		granted = missing.Privileges
		_, err = tx.Exec(ctx, r.grantDDL())
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("grant the %s's database role its privileges: %w", r.Program, err)
	}
	return granted, nil
}

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// checkPrivileges returns a missingError with every privilege of required that
// role, or the current user when it is empty, does not have. Without USAGE on
// the schema, which each .sql grants first, a role has no use of its tables and
// may not even look them up, so they all count as missing.
func checkPrivileges(ctx context.Context, db querier, role string, required []requiredPrivilege) error {
	var missing []string
	noSchema := false
	for _, privilege := range required {
		if noSchema {
			missing = append(missing, privilege.String())
			continue
		}
		// to_regclass is null for a table that does not exist, where
		// has_table_privilege fails and would abort a caller's transaction, and a
		// column that does not exist has no row in pg_attribute.
		query := `SELECT CASE WHEN to_regclass($2) IS NULL THEN false
			ELSE has_table_privilege(COALESCE(NULLIF($1, ''), current_user)::name, to_regclass($2), $3) END`
		args := []any{role, privilege.relation, privilege.privilege}
		switch {
		case privilege.schema:
			query = `SELECT has_schema_privilege(COALESCE(NULLIF($1, ''), current_user)::name, $2, $3)`
		case privilege.column != "":
			query = `SELECT EXISTS (SELECT FROM pg_attribute WHERE attrelid = to_regclass($2) AND attname = $4 AND NOT attisdropped
				AND has_column_privilege(COALESCE(NULLIF($1, ''), current_user)::name, attrelid, attnum, $3))`
			args = append(args, privilege.column)
		}
		var allowed bool
		if err := db.QueryRow(ctx, query, args...).Scan(&allowed); err != nil {
			return fmt.Errorf("check required database privilege %s: %w", privilege, err)
		}
		if !allowed {
			missing = append(missing, privilege.String())
			noSchema = privilege.schema
		}
	}
	if len(missing) > 0 {
		return &missingError{Privileges: missing}
	}
	return nil
}
