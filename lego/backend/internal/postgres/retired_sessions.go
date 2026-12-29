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

package postgres

import (
	"context"
	"errors"
	"log/slog"
	"time"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A deleted credential's open sessions end with it (w5/m384 t003). Retiring a
// login (NOLOGIN, NULL password) refuses its next connection, but the sessions
// it already holds would keep reading and writing until their client
// disconnects. Render removes "the user and its credentials ... immediately"
// (render.com/docs/postgresql-credentials).
//
// This takes no new privilege. PostgreSQL lets a role terminate the backends
// of any role whose privileges it has (pg_terminate_backend, the same rule on
// 13-19), and the operator's managedRoles makes the default credential a
// member of every retired login, and of the create-time owner once that is
// retired, so the default keeps reaching their tables (w5/m1056). bex-api
// already dials as the default credential. So once an instance reports the
// retirement, the login refused and the default holding its privileges, the
// same statement ends the login's sessions there. Ending them earlier would
// let a pooled client reconnect at once with the password CNPG has not yet
// cleared.
//
// The delete waits for that, bounded by retiredSessionsTimeout, on the primary
// and then on each read replica, which replays the retirement from the
// primary's WAL (no URL reaches an HA standby). The wait never fails the
// delete: the retirement has committed, a database that holds no session
// (suspended, never provisioned) has none to end, and an instance it cannot
// reach is logged.
var (
	retiredSessionsTimeout      = 15 * time.Second
	retiredSessionsPollInterval = time.Second
)

// The states sqlEndRetiredSessions reports for the role.
const (
	loginAbsent  = "absent"  // no such role: nothing to end
	loginPending = "pending" // still a login, or not yet the default's
	loginRetired = "retired" // retired: its sessions were just ended
)

// sqlEndRetiredSessions reports role's state on the instance and, once it is
// retired, terminates its sessions in the same statement. OFFSET 0 keeps the
// terminating filter from reaching any backend but role's. role is a valid
// PostgreSQL identifier (endRetiredSessions checks), so it needs no quoting.
func sqlEndRetiredSessions(role string) string {
	return `
SELECT CASE WHEN t.oid IS NULL THEN '` + loginAbsent + `'
            WHEN t.retired THEN '` + loginRetired + `'
            ELSE '` + loginPending + `' END AS state,
       (SELECT count(*) FROM (
          SELECT a.pid FROM pg_catalog.pg_stat_activity a
          WHERE t.retired AND a.usesysid = t.oid AND a.pid <> pg_catalog.pg_backend_pid()
          OFFSET 0) AS s
        WHERE pg_catalog.pg_terminate_backend(s.pid))::int AS ended
FROM (SELECT 1) AS one
LEFT JOIN (
  SELECT r.oid, NOT r.rolcanlogin AND pg_catalog.pg_has_role(current_user, r.oid, 'USAGE') AS retired
  FROM pg_catalog.pg_roles r
  WHERE r.rolname = '` + role + `'
) AS t ON true`
}

// endRetiredSessions ends role's open sessions on d's primary and its read
// replicas once each has applied the retirement, logging what it could not
// end. It runs after the retirement commits and outlives the request.
func (s *Service) endRetiredSessions(ctx context.Context, d *appv1alpha1.Database, role string) {
	if !appv1alpha1.ValidPostgresIdentifier(role) || appv1alpha1.ReservedPostgresRole(role) {
		return
	}
	log := slog.With("database", d.Name, "role", role)
	if reason := sessionlessReason(d); reason != "" {
		log.InfoContext(ctx, "retired postgres login: not ending its sessions", "reason", reason)
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), retiredSessionsTimeout)
	defer cancel()
	uri, err := s.databaseURI(ctx, d)
	if err != nil {
		log.WarnContext(ctx, "retired postgres login: no connection Secret to end its sessions with", "err", err)
		return
	}
	type instance struct{ name, uri string }
	instances := []instance{{"primary", uri}}
	for _, replica := range d.Status.ReadReplicaStatuses {
		if replica.InternalHost != "" {
			instances = append(instances, instance{"replica " + replica.Name, withHost(uri, replica.InternalHost)})
		}
	}
	sql := sqlEndRetiredSessions(role)
	for _, instance := range instances {
		ended, err := s.endSessionsAt(ctx, d, instance.uri, sql)
		switch {
		case err != nil:
			log.WarnContext(ctx, "retired postgres login: its sessions may remain until they disconnect", "instance", instance.name, "err", err)
		case ended > 0:
			log.InfoContext(ctx, "retired postgres login: ended its sessions", "instance", instance.name, "sessions", ended)
		}
	}
}

// sessionlessReason names why d holds no session to end, or is "" when it
// may hold some. It is not requireQueryable: d is the delete's own write, a
// generation ahead of its Ready condition until the operator observes it, and
// requireQueryable reads that as a restart (w8-routine/476). An instance the
// poll cannot reach is logged there.
func sessionlessReason(d *appv1alpha1.Database) string {
	switch {
	case d.Spec.Suspended:
		return "suspended"
	case !d.Status.Provisioned:
		return "never provisioned"
	}
	return ""
}

// endSessionsAt polls d's instance at uri until sqlEndRetiredSessions reports
// the role absent or retired, returning the sessions it ended.
func (s *Service) endSessionsAt(ctx context.Context, d *appv1alpha1.Database, uri, sql string) (int, error) {
	for {
		res, err := s.runInsightAt(ctx, d, uri, sql, false)
		switch {
		case err != nil && ctx.Err() != nil:
			return 0, errRetirementLate
		case err != nil:
			return 0, err
		case len(res.Rows) != 1 || len(res.Rows[0]) != 2:
			return 0, errors.New("unexpected answer to the retired-sessions statement")
		case strVal(res.Rows[0][0]) != loginPending:
			return int(intVal(res.Rows[0][1])), nil
		}
		select {
		case <-ctx.Done():
			return 0, errRetirementLate
		case <-time.After(retiredSessionsPollInterval):
		}
	}
}

var errRetirementLate = errors.New("the retirement did not reach the instance in time")
