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

// access.go is the managed-Postgres access & connection surface: the external
// endpoint's IP allowlist (Render's ipAllowList) and additional Postgres login
// roles (Render's /postgres/{id}/users). Both write intent to the Database CR
// (spec.ipAllowList / spec.users) the operator projects onto the Traefik SNI
// route and CNPG's managed roles; a user's generated password lands in a
// per-user Secret and is revealed once, never logged.
package postgres

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/validation"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/types/credpw"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// --- IP allowlist ---

// GetIPAllowList returns the external endpoint's effective rules: [] when
// external access is off, the unrestricted pair for a public database with no
// saved rules (core.EffectiveAllowList, w4/m315). The internal -rw path is
// never gated.
func (s *Service) GetIPAllowList(ctx context.Context, name string) ([]core.IPAllowListEntry, error) {
	// A replica shares its primary's allowlist (the replica view embeds it):
	// resolve the replica id to the primary, authorization first, while the
	// write (SetIPAllowList) refuses the replica id with the primary-only 400.
	target, err := s.resolveLiveTarget(ctx, core.RelCanView, name)
	if err != nil {
		return nil, err
	}
	d := target.db
	return core.EffectiveAllowList(d.Spec.Public, d.Spec.IPAllowList), nil
}

// SetIPAllowList replaces the external-endpoint allowlist — full replace, so
// entries written without descriptions clear any stored ones. Every entry's
// CIDR must be valid (a bad one is a 400 before any write). A nonempty list
// enables external access for its sources; an empty list disables external
// access. The internal path is unaffected. It calls the unexported helper, not
// UpdatePostgres, so a refusal's audit row names this verb (core.callerVerb
// stops at the first exported method).
func (s *Service) SetIPAllowList(ctx context.Context, name string, entries []core.IPAllowListEntry) (PostgresView, error) {
	return s.updatePostgres(ctx, name, PostgresPatch{IPAllowList: &entries}, false)
}

// refuseIPAllowList answers refusal, a setDatabaseIpAllowList that names
// neither entries nor cidrs, once the caller is authorized to set the list
// and the database is found, as SetIPAllowList authorizes it: a caller with
// no access reads that refusal and its denied audit row (w22/m1212).
func (s *Service) refuseIPAllowList(ctx context.Context, name string, refusal error) error {
	if _, _, err := s.fetchToChange(core.WithAuditVerb(ctx, "postgres.SetIPAllowList"), name, false); err != nil {
		return err
	}
	return refusal
}

// --- Postgres users ---

// PostgresUserView is one additional managed login role. The password is never
// included here — it is returned once from CreateUser, then only via the role's
// Secret.
type PostgresUserView struct {
	Name string `json:"name"`
}

// CreateUserResult is CreateUser's one-time response: the role plus its freshly
// generated password (revealed once, to the authenticated creator).
type CreateUserResult struct {
	Name     string `json:"name"`
	Password string `json:"password"`
}

// ListUsers returns the database's additional managed login roles (not the
// owner role, which is CNPG-managed). Passwords are never surfaced.
func (s *Service) ListUsers(ctx context.Context, name string) ([]PostgresUserView, error) {
	// A replica replicates the primary's login catalog, so a replica id
	// lists the primary's roles; the writes refuse it with the primary-only 400.
	target, err := s.resolveLiveTarget(ctx, core.RelCanView, name)
	if err != nil {
		return nil, err
	}
	d := target.db
	if err != nil {
		return nil, err
	}
	out := make([]PostgresUserView, 0, len(d.Spec.Users))
	for _, u := range d.Spec.Users {
		out = append(out, PostgresUserView{Name: u.Name})
	}
	return out, nil
}

// PostgresCredentialView is Render's postgresUser (list-postgres-users): a
// login, whether it is the default, when it was issued (RFC 3339) and how many
// sessions use it now. Render's rotation guide checks that count before the
// old user is deleted (w8-routine/441).
type PostgresCredentialView struct {
	Username  string `json:"username"`
	Default   bool   `json:"default"`
	CreatedAt string `json:"createdAt,omitempty"`
	// OpenConnections is left out, never 0, when the database cannot be
	// queried (creating, unreachable), and on a write's answer.
	OpenConnections *int `json:"openConnections,omitempty"`
}

// refuseSuspendedCredentials is Render's answer to creating, listing and
// deleting a credential while the database is suspended (w6/472, read live
// 2026-12-28): its bare 404 `not found`. Callers authorize first, so whoever
// may not see the database or manage its credentials reads the same refusal as
// while it runs. The native users verbs keep answering, so an owner can still
// end an added login before the resume (DeleteUser).
func refuseSuspendedCredentials(d *appv1alpha1.Database) error {
	if d.Spec.Suspended {
		return core.ErrNotFound
	}
	return nil
}

// ListCredentials includes the CNPG owner (unless its login was retired) and
// the additional managed roles, marking whichever one is the default, with
// each one's open connections. The native ListUsers contract intentionally
// keeps only additional roles for its existing editing clients.
func (s *Service) ListCredentials(ctx context.Context, name string) ([]PostgresCredentialView, error) {
	// A replica shares the primary's credentials, so a replica id lists
	// them; the writes refuse it with the primary-only 400. Session counts
	// are per-node and counting dials the primary, so a replica answer
	// withholds openConnections rather than presenting the primary's
	// counts as the replica's.
	target, err := s.resolveLiveTarget(ctx, core.RelCanView, name)
	if err != nil {
		return nil, err
	}
	d := target.db
	if err := refuseSuspendedCredentials(d); err != nil {
		return nil, err
	}
	views := s.credentialViews(ctx, d)
	if target.isReplica() || openConnectionsWithheld(ctx) {
		return views, nil
	}
	// Counting dials the database with its connection Secret: re-check
	// uncached first, as every insight does (insightDatabase).
	if err := s.AuthorizeDatabaseFresh(ctx, core.RelCanView, d); err != nil {
		return nil, err
	}
	if counts, ok := s.credentialConnections(ctx, d); ok {
		for i := range views {
			n := counts[views[i].Username]
			views[i].OpenConnections = &n
		}
	}
	return views, nil
}

// openConnectionsKey marks a context whose ListCredentials must not dial the
// database for openConnections.
type openConnectionsKey struct{}

// withoutOpenConnections asks ListCredentials for the list alone. GraphQL's
// databaseCredentials uses it for a query that does not select
// openConnections, the dashboard's 25-second poll, which would otherwise open
// a connection to the tenant database on every poll (withoutExportURLs is the
// precedent).
func withoutOpenConnections(ctx context.Context) context.Context {
	return context.WithValue(ctx, openConnectionsKey{}, true)
}

func openConnectionsWithheld(ctx context.Context) bool {
	withheld, _ := ctx.Value(openConnectionsKey{}).(bool)
	return withheld
}

// credentialConnectionsTimeout bounds the count, so a database that does not
// answer delays the list by at most this long before it leaves the counts out.
const credentialConnectionsTimeout = 5 * time.Second

// sqlCredentialConnections counts every login's sessions the way Render's
// rotation guide checks one (SELECT COUNT(*) FROM pg_stat_activity WHERE
// usename = '<user>'), without bex's own reads: this one, and any other
// insight running as the default credential at the same moment.
const sqlCredentialConnections = `
SELECT usename::text AS username, count(*)::int AS sessions
FROM pg_stat_activity
WHERE usename IS NOT NULL
  AND pid <> pg_backend_pid()
  AND COALESCE(query, '') NOT LIKE '%` + insightsTag + `%'
GROUP BY usename`

// credentialConnections reads d's sessions per login. ok is false when the
// database cannot be queried, and the list then leaves openConnections out
// rather than answer 0 for a login that may be in use.
func (s *Service) credentialConnections(ctx context.Context, d *appv1alpha1.Database) (map[string]int, bool) {
	ctx, cancel := context.WithTimeout(ctx, credentialConnectionsTimeout)
	defer cancel()
	res, err := s.runAuthorizedInsight(ctx, d, nil, sqlCredentialConnections, false)
	if err != nil {
		return nil, false
	}
	counts := make(map[string]int, len(res.Rows))
	for _, row := range res.Rows {
		if len(row) >= 2 {
			counts[strVal(row[0])] = int(intVal(row[1]))
		}
	}
	return counts, true
}

// credentialViews lists d's credentials without their open connections. The
// original owner was created with the database; an added credential carries
// the time bex-api issued it.
func (s *Service) credentialViews(ctx context.Context, d *appv1alpha1.Database) []PostgresCredentialView {
	def := d.Spec.DefaultCredential(d.Name)
	out := make([]PostgresCredentialView, 0, len(d.Spec.Users)+1)
	// A retired original owner no longer logs in, so it is not a credential.
	if owner := d.Spec.EffectiveDatabaseUser(d.Name); !slices.Contains(d.Spec.DeletedUsers, owner) {
		out = append(out, PostgresCredentialView{Username: owner, Default: owner == def, CreatedAt: rfc3339(core.CreatedAt(d))})
	}
	for _, user := range d.Spec.Users {
		out = append(out, PostgresCredentialView{Username: user.Name, Default: user.Name == def, CreatedAt: s.credentialCreatedAt(ctx, d, user)})
	}
	return out
}

// credentialCreatedAt is when user was issued. A credential issued before
// DatabaseUser.createdAt was recorded reads its password Secret's creation,
// which bex-api made in the same call; "" when neither is known.
func (s *Service) credentialCreatedAt(ctx context.Context, d *appv1alpha1.Database, user appv1alpha1.DatabaseUser) string {
	if user.CreatedAt != nil {
		return rfc3339(user.CreatedAt.Time)
	}
	if user.SecretName == "" {
		return ""
	}
	sec := &metav1.PartialObjectMetadata{}
	sec.SetGroupVersionKind(corev1.SchemeGroupVersion.WithKind("Secret"))
	if err := s.Client.Get(ctx, client.ObjectKey{Namespace: d.Namespace, Name: user.SecretName}, sec); err != nil {
		return ""
	}
	return rfc3339(sec.CreationTimestamp.Time)
}

// rfc3339 formats t as every other bex timestamp, "" for the zero time.
func rfc3339(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// CreateUser adds a managed login role: it generates a password into a
// generation-specific per-user basic-auth Secret and records the role on the
// Database (spec.users), which the operator projects to CNPG's managed roles.
// The password is returned once and never logged.
func (s *Service) CreateUser(ctx context.Context, name, role string) (CreateUserResult, error) {
	// The password is returned here, so minting it is credential issuance: a
	// person, a platform client, or a bex API key with a recorded creator,
	// which Render's key with "Create and delete database credentials" is
	// (w9/117). A delegated third-party token and any other machine client
	// stay refused. The key acts as its creator: createUser's uncached
	// can_create re-check is capped by the creator's own (core.keyCeiling).
	if err := s.AuthorizeExportClass(ctx); err != nil {
		return CreateUserResult{}, err
	}
	res, _, err := s.createUser(ctx, name, "name", role, false)
	return res, err
}

// CreateCredential is Render's create-postgres-user (w5/m265): the new login
// becomes the database's default credential, so connection info, Blueprint
// fromDatabase references (on their next sync), the pooler and exports move
// to it while earlier credentials keep working until they are deleted. It is
// a member of the owner role, so it can use everything the owner created.
// Minting a durable owner-privileged credential is export-class issuance
// (w34-routine/271): humans, platform clients, and attributed workspace API
// keys pass, while delegated third-party OAuth tokens stay refused.
func (s *Service) CreateCredential(ctx context.Context, name, username string) ([]PostgresCredentialView, error) {
	if err := s.AuthorizeExportClass(ctx); err != nil {
		return nil, err
	}
	_, d, err := s.createUser(ctx, name, "username", username, true)
	if err != nil {
		return nil, err
	}
	return s.credentialViews(ctx, d), nil
}

func (s *Service) createUser(ctx context.Context, name, field, role string, asDefault bool) (CreateUserResult, *appv1alpha1.Database, error) {
	ctx = core.WithDeferredAllowedWriteAudit(ctx)
	d, err := s.fetchPrimaryOnlyDatabase(ctx, core.RelCanCreate, name)
	if err != nil {
		return CreateUserResult{}, nil, err
	}
	// codex round-8 #8: minting a login (and returning its one-time password)
	// is durable-credential issuance — re-assert can_create uncached so a member
	// revoked within the last PositiveTTL cannot mint one last role.
	if err := s.AuthorizeDatabaseFresh(ctx, core.RelCanCreate, d); err != nil {
		return CreateUserResult{}, nil, err
	}
	if !asDefault {
		// CreateUser echoes the newly generated login password in plaintext, so
		// it requires sensitive-read capability alongside create (w34-routine/107).
		if err := s.AuthorizeDatabaseFresh(ctx, core.RelCanViewSensitive, d); err != nil {
			return CreateUserResult{}, nil, err
		}
	}
	// Both CreateUser (returns a plaintext password) and CreateCredential
	// (mints an owner-privileged login and replaces spec.defaultUser) require
	// an Admin in a protected environment (w4/m594, w34-routine/347).
	verb := core.VerbViewCredentials
	if asDefault {
		verb = core.VerbManageCredentials
	}
	if err := s.requireUnprotected(ctx, d, verb); err != nil {
		return CreateUserResult{}, nil, err
	}
	if err := RefuseRecoveryFailed(d); err != nil {
		return CreateUserResult{}, nil, err
	}
	if asDefault {
		if err := refuseSuspendedCredentials(d); err != nil {
			return CreateUserResult{}, nil, err
		}
	}
	if err := validateCredentialUsername(field, role); err != nil {
		return CreateUserResult{}, nil, err
	}
	if err := checkPostgresUserAvailable(d, role); err != nil {
		return CreateUserResult{}, nil, err
	}
	pw, err := credpw.Generate()
	if err != nil {
		return CreateUserResult{}, nil, err
	}

	// Earlier releases used a deterministic <db>-user-<role> name and silently
	// adopted it when a failed delete left the Secret behind. Remove that legacy
	// credential before recreating the role. Roles containing underscores could
	// never have produced a valid legacy Kubernetes Secret name, so there is
	// nothing to clean up for those names.
	legacySecretName := fmt.Sprintf("%s-user-%s", name, role)
	if len(validation.IsDNS1123Subdomain(legacySecretName)) == 0 {
		legacy := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: legacySecretName, Namespace: d.Namespace}}
		if err := s.Client.Delete(ctx, legacy); err != nil && !apierrors.IsNotFound(err) {
			return CreateUserResult{}, nil, err
		}
	}

	// A distinct Secret per issuance keeps concurrent creators and abandoned
	// attempts from overwriting the credential referenced by the successful CR
	// patch. The digest exposes no useful password material: pw has about 190
	// random bits and only a 128-bit prefix is used as a Kubernetes-safe
	// generation id.
	secretName := postgresUserSecretName(name, pw)
	createdAt := metav1.NewTime(s.Now())
	sec := newPostgresUserSecret(d.Namespace, secretName, role, pw)
	// Collected with the Database, as Render leaves no credential of a deleted
	// database behind (w34/004); this also reaches a Secret whose CR patch
	// below lost and whose cleanup failed.
	if err := controllerutil.SetOwnerReference(d, sec, s.Client.Scheme()); err != nil {
		return CreateUserResult{}, nil, err
	}
	if err := s.Client.Create(ctx, sec); err != nil {
		return CreateUserResult{}, nil, err
	}
	// Retry boundedly on resource-version conflict (reusing sec across
	// attempts and re-checking duplicate role on fresh reads); a loser removes
	// only its generation-specific Secret below (w36/m842 t005).
	_, err = s.writer().Patch(ctx, d, false, func(cur *appv1alpha1.Database) (bool, error) {
		if err := core.NotFoundIfDeleting(cur); err != nil {
			return false, err
		}
		if err := RefuseRecoveryFailed(cur); err != nil {
			return false, err
		}
		if asDefault {
			// A suspend that won the write: no new default waits for a resume.
			if err := refuseSuspendedCredentials(cur); err != nil {
				return false, err
			}
		}
		if err := checkPostgresUserAvailable(cur, role); err != nil {
			return false, err
		}
		cur.Spec.Users = append(cur.Spec.Users, appv1alpha1.DatabaseUser{Name: role, SecretName: secretName, OwnerPrivileges: asDefault, CreatedAt: &createdAt})
		if asDefault {
			cur.Spec.DefaultUser = role
		}
		cur.Spec.DeletedUsers = removePostgresUserTombstone(cur.Spec.DeletedUsers, role)
		return true, nil
	})
	if err != nil {
		if cleanupErr := s.Client.Delete(ctx, sec); cleanupErr != nil && !apierrors.IsNotFound(cleanupErr) {
			return CreateUserResult{}, nil, errors.Join(err, fmt.Errorf("clean up unreferenced postgres user Secret: %w", cleanupErr))
		}
		return CreateUserResult{}, nil, err
	}
	s.RecordDatabaseEffect(ctx, d, core.DatabaseCredentialsCreated)
	return CreateUserResult{Name: role, Password: pw}, d, nil
}

func checkPostgresUserAvailable(d *appv1alpha1.Database, role string) error {
	if role == d.Spec.EffectiveDatabaseUser(d.Name) {
		return fmt.Errorf("%w: user %q already exists", core.ErrBadRequest, role)
	}
	for _, u := range d.Spec.Users {
		if u.Name == role {
			return fmt.Errorf("%w: user %q already exists", core.ErrBadRequest, role)
		}
	}
	return nil
}

// DeleteUser removes a managed login role from the Database's spec.users and
// records it in spec.deletedUsers so the operator retires the PostgreSQL role
// (NOLOGIN, NULL password) rather than dropping it (codex #8, w4/m179). It also
// deletes the password Secret, and ends the login's open sessions once the
// operator has retired it, waiting a bounded while (endRetiredSessions).
// Without the tombstone the operator would simply stop listing the role,
// leaving it valid in Postgres after the API reports deletion.
// authorizeCredentialDelete runs the shared export-class, deferred-audit,
// uncached create, and protected-environment Admin guards for DeleteUser and
// DeleteCredential so the two revocation paths cannot drift (w36/m839).
func (s *Service) authorizeCredentialDelete(ctx context.Context, name string) (context.Context, *appv1alpha1.Database, error) {
	if err := s.AuthorizeExportClass(ctx); err != nil {
		return ctx, nil, err
	}
	ctx = core.WithDeferredAllowedWriteAudit(ctx)
	d, err := s.fetchPrimaryOnlyDatabase(ctx, core.RelCanCreate, name)
	if err != nil {
		return ctx, nil, err
	}
	if err := s.AuthorizeDatabaseFresh(ctx, core.RelCanCreate, d); err != nil {
		return ctx, nil, err
	}
	if err := s.requireUnprotected(ctx, d, core.VerbManageCredentials); err != nil {
		return ctx, nil, err
	}
	if err := RefuseRecoveryFailed(d); err != nil {
		return ctx, nil, err
	}
	return ctx, d, nil
}

func (s *Service) DeleteUser(ctx context.Context, name, role string) error {
	ctx, d, err := s.authorizeCredentialDelete(ctx, name)
	if err != nil {
		return err
	}
	return s.deleteUser(ctx, d, role)
}

// PostgresCredentialInUseCode is the 409 conflict code returned when a caller
// attempts to delete a credential that is still referenced by active logical
// replication (w5/m1056).
const PostgresCredentialInUseCode = "POSTGRES_CREDENTIAL_IN_USE"

// secretCleanupTimeout bounds best-effort Secret rollback/cleanup/ownerRef
// calls that must survive a canceled request context after a CR write commits.
const secretCleanupTimeout = 5 * time.Second

func (s *Service) deleteUser(ctx context.Context, d *appv1alpha1.Database, role string) error {
	var secretName string
	_, err := s.writer().Patch(ctx, d, false, func(cur *appv1alpha1.Database) (bool, error) {
		if err := core.NotFoundIfDeleting(cur); err != nil {
			return false, err
		}
		idx := slices.IndexFunc(cur.Spec.Users, func(u appv1alpha1.DatabaseUser) bool { return u.Name == role })
		if idx < 0 {
			// Name the missing child like the service children (w4/154); a missing
			// or unauthorized parent database keeps the neutral answer above, so
			// this is never an existence oracle (w4/371).
			return false, core.NotFound("user")
		}
		if role == cur.Spec.DefaultUser {
			return false, errDefaultCredential(role)
		}
		if err := checkCredentialNotInUseByLogicalReplication(cur, role); err != nil {
			return false, err
		}
		// Consumers still read the previous default credential until the
		// operator has written the new default's connection Secret onto
		// status.secretName; retiring an owner-privileged or currently-served
		// login now would strand them (w5/m1056).
		if credentialBlockedByInFlightRotation(cur, cur.Spec.Users[idx]) {
			return false, errRotationInProgress(cur)
		}
		secretName = cur.Spec.Users[idx].SecretName
		cur.Spec.Users = append(cur.Spec.Users[:idx], cur.Spec.Users[idx+1:]...)
		cur.Spec.DeletedUsers = core.AddString(cur.Spec.DeletedUsers, role)
		return true, nil
	})
	if err != nil {
		return err
	}
	// Delete the user's password Secret only AFTER the CR tombstone commits so
	// a conflict/retry failure never leaves spec.users pointing at a deleted
	// Secret (w5/m1056). Best-effort under WithoutCancel: the tombstone already
	// instructs CNPG to retire the login (NOLOGIN, NULL password), and the
	// Secret's ownerRef guarantees cleanup on Database deletion.
	if secretName != "" {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), secretCleanupTimeout)
		defer cancel()
		sec := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: secretName, Namespace: d.Namespace}}
		if delErr := client.IgnoreNotFound(s.Client.Delete(cleanupCtx, sec)); delErr != nil {
			slog.WarnContext(ctx, "delete retired postgres user Secret after tombstone commit", "database", d.Name, "secret", secretName, "err", delErr)
		}
	}
	s.RecordDatabaseEffect(ctx, d, core.DatabaseCredentialsDeleted)
	s.endRetiredSessions(ctx, d, role)
	return nil
}

// DeleteCredential is Render's delete-postgres-user (w5/m265). The current
// default cannot be deleted (add a new credential first, as on Render). The
// create-time owner is never dropped: its login is revoked and it keeps owning
// the database's objects, which is what Render does to the original user.
// Any other credential is retired exactly like DeleteUser.
func (s *Service) DeleteCredential(ctx context.Context, name, username string) ([]PostgresCredentialView, error) {
	ctx, d, err := s.authorizeCredentialDelete(ctx, name)
	if err != nil {
		return nil, err
	}
	if err := refuseSuspendedCredentials(d); err != nil {
		return nil, err
	}
	if owner := d.Spec.EffectiveDatabaseUser(d.Name); username == owner {
		err = s.retireOwner(ctx, d, owner)
	} else {
		err = s.deleteUser(ctx, d, username)
	}
	if err != nil {
		return nil, err
	}
	return s.credentialViews(ctx, d), nil
}

func (s *Service) retireOwner(ctx context.Context, d *appv1alpha1.Database, owner string) error {
	_, err := s.writer().Patch(ctx, d, false, func(cur *appv1alpha1.Database) (bool, error) {
		if err := core.NotFoundIfDeleting(cur); err != nil {
			return false, err
		}
		if slices.Contains(cur.Spec.DeletedUsers, owner) {
			return false, core.NotFound("user")
		}
		if owner == cur.Spec.DefaultCredential(cur.Name) {
			return false, errDefaultCredential(owner)
		}
		if err := checkCredentialNotInUseByLogicalReplication(cur, owner); err != nil {
			return false, err
		}
		// Consumers still read the owner until the operator has written the new
		// default's connection Secret; retiring it now would strand them.
		if cur.CurrentConnectionSecretName() != cur.ConnectionSecretName() {
			return false, errRotationInProgress(cur)
		}
		cur.Spec.DeletedUsers = append(cur.Spec.DeletedUsers, owner)
		return true, nil
	})
	if err != nil {
		return err
	}
	s.RecordDatabaseEffect(ctx, d, core.DatabaseCredentialsDeleted)
	s.endRetiredSessions(ctx, d, owner)
	return nil
}

func errDefaultCredential(role string) error {
	return fmt.Errorf("%w: user %q is the database's default credential; add a new credential before deleting it", core.ErrBadRequest, role)
}

// errRotationInProgress refuses a delete while consumers still read d's
// previous default credential. The operator moves them to the new one once CNPG
// has its login in PostgreSQL: seconds on a running database, never on one that
// is not running, so there the refusal names the way out instead of a retry
// (w34-routine/598). A Ready database that reads config_restart is running: it
// has a write the operator has not observed. On a suspended one only DeleteUser
// gets here (refuseSuspendedCredentials), behind a rotation the suspend
// overtook, which the operator applies at the resume.
func errRotationInProgress(d *appv1alpha1.Database) error {
	status := dbStatus(d)
	state := map[string]string{
		core.DatastoreCreating:           "still being created",
		core.DatastoreRecoveryInProgress: "still being recovered",
		core.DatastoreConfigRestart:      "restarting",
		"upgrading":                      "upgrading",
		"unavailable":                    "unavailable",
	}[status]
	switch {
	case d.Spec.Suspended:
		return fmt.Errorf("%w: Postgres %q is suspended; resume it so its new default credential applies, then delete this one", core.ErrConflict, d.Name)
	case state == "" || status == core.DatastoreConfigRestart && d.Status.Phase == appv1alpha1.DBPhaseReady:
		return fmt.Errorf("%w: the new default credential is still being applied; retry in a few seconds", core.ErrConflict)
	case storageFullDownStatus(d, status):
		return fmt.Errorf("%w: Postgres %q ran out of storage and cannot start; increase its storage so its new default credential applies, then delete this one", core.ErrConflict, d.Name)
	}
	return fmt.Errorf("%w: Postgres %q is %s; delete this credential once it is available", core.ErrConflict, d.Name, state)
}

func credentialBlockedByInFlightRotation(cur *appv1alpha1.Database, u appv1alpha1.DatabaseUser) bool {
	current := cur.CurrentConnectionSecretName()
	if current == cur.ConnectionSecretName() {
		return false
	}
	if u.OwnerPrivileges {
		return true
	}
	return u.SecretName != "" && appv1alpha1.CredentialConnectionSecretName(cur.Name, u.SecretName) == current
}

func checkCredentialNotInUseByLogicalReplication(cur *appv1alpha1.Database, role string) error {
	lr := cur.Spec.LogicalReplication
	if lr == nil {
		return nil
	}
	var usages []string
	if lr.PublisherRole == role {
		usages = append(usages, "publisher")
	}
	if lr.SubscriberRole == role {
		usages = append(usages, "subscriber")
	}
	if len(usages) == 0 {
		return nil
	}
	return core.NewConflictError(
		PostgresCredentialInUseCode,
		fmt.Sprintf("user %q is currently configured as the logical replication %s role; disable or switch logical replication before deleting it", role, strings.Join(usages, " and ")),
		map[string]any{"role": role, "usages": usages},
	)
}

func postgresUserSecretName(databaseName, password string) string {
	digest := sha256.Sum256([]byte(password))
	return fmt.Sprintf("%s-user-%x", databaseName, digest[:16])
}

// newPostgresUserSecret is a login's password Secret, which no service mounts:
// a service reads the login's connection Secret. Its label goes on at
// creation, because any later change to the Secret makes CNPG set the role's
// password again.
func newPostgresUserSecret(namespace, secretName, role, password string) *corev1.Secret {
	return &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name: secretName, Namespace: namespace,
			Labels: map[string]string{appv1alpha1.LabelProtectedFromTenantMount: appv1alpha1.ProtectedFromTenantMount},
		},
		Type: corev1.SecretTypeBasicAuth, // CNPG passwordSecret expects username/password
		Data: map[string][]byte{
			"username": []byte(role),
			"password": []byte(password),
		},
	}
}

func removePostgresUserTombstone(tombstones []string, role string) []string {
	kept := tombstones[:0]
	for _, tombstone := range tombstones {
		if tombstone != role {
			kept = append(kept, tombstone)
		}
	}
	return kept
}
