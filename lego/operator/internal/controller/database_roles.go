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

package controller

import (
	"slices"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// managedRoles projects the database owner plus any additional Database users
// onto CNPG spec.managed.roles.
//
// The owner is always projected, ensure:present, as a member of pg_monitor —
// declarative, so it converges on EXISTING databases at the next reconcile and
// needs no separate backfill. It deliberately carries no passwordSecret: CNPG
// only assigns a NULL password to roles it CREATES without one, and the owner
// always already exists (bootstrap.initdb creates it, or a restored base backup
// carries it), so the tenant's live credentials are left untouched. Naming the
// CNPG-generated `-app` Secret here would instead make the projection depend on
// a Secret the recovery bootstrap path does not always produce.
//
// Additional users are login roles ensured present, each with its password read
// from the referenced Secret (created by bex-api). DeletedUsers are retired, not
// dropped: ensure:present with login:false and a NULL password (codex #8,
// w4/m179). CNPG executes ensure:absent as a bare DROP ROLE, which PostgreSQL
// refuses while any grant or owned object references the role, leaving the
// login valid. ALTER ROLE ... NOLOGIN PASSWORD NULL never depends on the role's
// objects, and keeping the role preserves the tenant's tables and grants.
//
// The owner and every credential with owner privileges (Render's default
// users) may create databases, as Render documents: "Run `CREATE DATABASE
// <name>` … Use your instance's same internal and external URLs to connect,
// except substitute your new database's name as the final component"
// (render.com/docs/postgresql-creating-connecting § Adding multiple databases
// to a single instance, read 2026-11-11; w8/m155). A managed role's omitted
// attribute is false, so without `createdb` each of them was NOCREATEDB, and
// CNPG undid a manual ALTER ROLE. A role attribute is not inherited through
// membership, hence each default credential carries it itself. A retired
// login and an auxiliary user do not: neither is a default user.
//
// Note: CNPG revokes memberships not listed in inRoles, so the owner's role
// memberships are bex-owned from here on (ADR009). Returns nil only when there
// is nothing at all to project.
func managedRoles(owner string, users []appv1alpha1.DatabaseUser, deletedUsers []string) []any {
	// A reserved role (appv1alpha1.ReservedPostgresRole) is never projected,
	// present or absent: CNPG refuses to manage it and the whole
	// reconcile fails, which is how one add-user wedged a database even after
	// the user was deleted (w4/m170). bex-api refuses new ones; this heals the
	// specs that already carry one.
	if appv1alpha1.ReservedPostgresRole(owner) {
		owner = ""
	}
	users = slices.DeleteFunc(slices.Clone(users), func(u appv1alpha1.DatabaseUser) bool {
		return appv1alpha1.ReservedPostgresRole(u.Name)
	})
	deletedUsers = slices.DeleteFunc(slices.Clone(deletedUsers), appv1alpha1.ReservedPostgresRole)
	if owner == "" && len(users) == 0 && len(deletedUsers) == 0 {
		return nil
	}
	// Order matters for CloudNativePG role convergence (w5/m1056):
	//   1. Retired non-owner logins first (login:false, disablePassword:true, no
	//      inRoles) — creates roles absent at an earlier PITR targetTime and
	//      revokes any memberships they held in the backup before another role
	//      joins them, avoiding circular-membership errors.
	//   2. Create-time owner second — inherits pg_monitor plus retired non-owner
	//      logins when owner is the sole active default credential (no active
	//      owner-privileged user), or pg_monitor alone once rotated/retired.
	//   3. Active additional users last — each owner-privileged credential joins
	//      owner, every retired non-owner login, and every earlier owner-privileged
	//      credential, so every dependency already exists and the graph is strictly
	//      acyclic at any PITR targetTime.
	hasOwnerPrivUser := slices.ContainsFunc(users, func(u appv1alpha1.DatabaseUser) bool { return u.OwnerPrivileges })
	retired, ownerRetired := retiredNonOwnerRoles(owner, users, deletedUsers)

	roles := make([]any, 0, len(users)+len(retired)+1)
	for _, name := range retired {
		roles = append(roles, map[string]any{
			"name": name, cnpgEnsure: cnpgPresent, "login": false, "disablePassword": true,
		})
	}
	present := make(map[string]struct{}, len(users)+1)
	if owner != "" {
		present[owner] = struct{}{}
		roles = append(roles, ownerManagedRole(owner, ownerRetired, hasOwnerPrivUser, retired))
	}
	// A credential with owner privileges also joins every earlier one and every
	// retired login: whichever credential ran a migration owns its tables, and
	// the next default must keep reaching them after that one is deleted.
	// Joining only earlier credentials keeps the membership graph acyclic.
	inherited := make([]any, 0, 1+len(retired)+len(users))
	if owner != "" {
		inherited = append(inherited, owner)
	}
	for _, name := range retired {
		inherited = append(inherited, name)
	}
	for _, u := range users {
		if _, dup := present[u.Name]; dup {
			continue
		}
		present[u.Name] = struct{}{}
		role := map[string]any{"name": u.Name, cnpgEnsure: cnpgPresent, "login": true}
		if u.SecretName != "" {
			role["passwordSecret"] = map[string]any{"name": u.SecretName}
		}
		if u.OwnerPrivileges {
			role["createdb"] = true
			if len(inherited) > 0 {
				role["inRoles"] = slices.Clone(inherited)
			}
			inherited = append(inherited, u.Name)
		}
		roles = append(roles, role)
	}
	return roles
}

// retiredNonOwnerRoles is deletedUsers without the owner, blanks and
// duplicates, and whether the owner itself is retired. An active role wins over
// a stale same-name tombstone left by older API versions, avoiding
// contradictory managed-role entries during recreation.
func retiredNonOwnerRoles(owner string, users []appv1alpha1.DatabaseUser, deletedUsers []string) (retired []string, ownerRetired bool) {
	skip := make(map[string]struct{}, len(users)+len(deletedUsers))
	for _, u := range users {
		skip[u.Name] = struct{}{}
	}
	for _, name := range deletedUsers {
		if name == "" {
			continue
		}
		if name == owner {
			ownerRetired = true
			continue
		}
		if _, ok := skip[name]; ok {
			continue
		}
		skip[name] = struct{}{}
		retired = append(retired, name)
	}
	return retired, ownerRetired
}

// ownerManagedRole is the create-time owner's role. While it is still the
// only default credential it joins the retired logins, so it keeps reaching
// the tables they own.
func ownerManagedRole(owner string, ownerRetired, hasOwnerPrivUser bool, retired []string) map[string]any {
	inRoles := []any{insightsMonitorRole}
	if !ownerRetired && !hasOwnerPrivUser {
		for _, name := range retired {
			inRoles = append(inRoles, name)
		}
	}
	role := map[string]any{
		"name":     owner,
		cnpgEnsure: cnpgPresent,
		"login":    true,
		"createdb": true,
		"inRoles":  inRoles,
	}
	// A tombstoned owner is Render's "deleted" original user: retired like
	// any other login, but kept, with everything it owns.
	if ownerRetired {
		role["login"], role["disablePassword"] = false, true
		delete(role, "createdb")
	}
	return role
}
