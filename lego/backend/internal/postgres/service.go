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

// Package postgres is the managed-Postgres feature over the Database CR,
// mirroring Render's /v1/postgres API. One Service the REST + GraphQL adapters
// share; the connection-info verb is the one place the DB password is surfaced
// (to an authenticated caller), read from CNPG's generated Secret at request time.
package postgres

import (
	"cmp"
	"context"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"log"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apiequality "k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/types/datacenters"
	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// supportedPostgresVersions are the majors a new database may run, Render's
// "Major versions 13 through 19 are available for all new instances"
// (render.com/docs/postgresql-creating-connecting, read 2026-12-03). A create
// that names none gets appv1alpha1.DefaultPostgresVersion, which is 18 and
// not the newest, as on Render (w3/m748).
var supportedPostgresVersions = []string{"13", "14", "15", "16", "17", "18", "19"}

// minPostgresUpgradeTarget is CNPG 1.30's floor for an in-place major upgrade:
// its admission webhook rejects a higher major below 16 (collation handling for
// older targets is unimplemented), so an accepted 13→14/15 intent would leave
// the Database Failed while the old major keeps running (w4/308). Creation is
// not an upgrade and still offers 13–19.
const minPostgresUpgradeTarget = 16

// maxPostgresUpgradeTarget is the newest major an in-place upgrade reaches:
// the default major, as on Render, whose in-place upgrade "always upgrades to
// Render's default major version (currently 18)" while PostgreSQL 19 is for
// new databases only ("Until Render supports in-place upgrades to PostgreSQL
// 19, you can move an existing database to version 19 by migrating to a new
// instance", render.com/docs/postgresql-upgrading, read 2026-12-03). It moves
// with the default (w3/m748).
func maxPostgresUpgradeTarget() int {
	major, _ := strconv.Atoi(appv1alpha1.DefaultPostgresVersion)
	return major
}

// postgresPlanKnown reports whether plan names a Postgres tier, in its id or
// a Render alias for it.
func postgresPlanKnown(plan string) bool {
	_, ok := tiers.Postgres.ByID(tiers.Postgres.CanonicalID(plan))
	return ok
}

func postgresVersionKnown(version string) bool {
	for _, supported := range supportedPostgresVersions {
		if version == supported {
			return true
		}
	}
	return false
}

func supportedPostgresVersionText() string {
	return strings.Join(supportedPostgresVersions, "|")
}

// renderVersionRefusal is Render's REST create's refusal of the version a
// body sent, nil for one it takes: `version is required` for none, a null or
// blank one included, and `invalid Postgres major version: <v>` for one it
// does not take (read live 2026-12-26, w6/424).
func renderVersionRefusal(version *string) error {
	switch {
	case version == nil || *version == "":
		return resourcemeta.PostgresVersionRequired()
	case !postgresVersionKnown(*version):
		return resourcemeta.PostgresVersionError(*version)
	}
	return nil
}

// renderRefusal is a refusal of Render's REST create, in its words, from
// CreatePostgres, which create_postgres relays as Render's MCP server does
// (relayedRefusal): the version's (renderVersionRefusal, w6/424) and a name
// left out or empty (checkCreateName, w6/426).
type renderRefusal struct{ error }

func (e *renderRefusal) Unwrap() error { return e.error }

// checkCreateName refuses a name CheckDatastoreName refuses. A REST or MCP
// create (renderCreate) answers a name left out or empty as Render's REST
// create does, `name is required` (read live through Render's MCP
// create_postgres 2026-12-26, w6/426); GraphQL keeps bex's sentence.
func checkCreateName(name string, renderCreate bool) error {
	if renderCreate && name == "" {
		return &renderRefusal{resourcemeta.DatastoreNameRequired()}
	}
	return core.CheckDatastoreName(name)
}

// checkCreateVersion refuses a version bex cannot provision. A REST or MCP
// create (renderCreate) is judged as Render's REST create judges it, none
// refused; a GraphQL create may name none, and gets
// appv1alpha1.DefaultPostgresVersion.
func checkCreateVersion(version *string, renderCreate bool) error {
	if renderCreate {
		if err := renderVersionRefusal(version); err != nil {
			return &renderRefusal{err}
		}
		return nil
	}
	if version != nil && !postgresVersionKnown(*version) {
		return UnknownVersionError()
	}
	return nil
}

// Service exposes managed Postgres as Render's "postgres" shape.
type Service struct {
	*core.Base
	Protection core.EnvironmentProtectionStore
	Owners     resourcemeta.OwnerResolver
	Metadata   resourcemeta.Config
	// Environments is the shared create-time assignment resolver used by all
	// three resource kinds.
	Environments core.EnvironmentResolver
	// EnvironmentWorkspace resolves an environment id to its workspace under
	// can_view, so the list's environmentId filter without ownerId searches the
	// environment's own workspace (w4/500). nil keeps the default-workspace list.
	EnvironmentWorkspace func(ctx context.Context, environmentID string) (string, error)
	// ExportSigner mints short-lived object-store download URLs after the
	// ListExports verb has passed can_view_sensitive. Production wires the
	// Kubernetes Secret-backed S3 signer; tests can replace it.
	ExportSigner ExportURLSigner
	// DatabaseLogs is the production query seam for canonical dpg- resources. The
	// API composition root wires it to the generic durable logs service so the
	// dedicated compatibility endpoints and Render's /logs surface share one
	// authorization/filtering engine. nil enables the direct-pod test seam.
	DatabaseLogs DatabaseLogQuerySource
	// PodLogs backs the direct-pod path used by isolated tests. nil with no
	// DatabaseLogs source => ErrLogsUnavailable.
	PodLogs core.PodLogSource
	// queryExecutor is the SQL transport seam used by Query and ExecuteQuery.
	// Production leaves it nil and uses pgx; tests replace it so the REST and
	// GraphQL adapters can exercise authz + secret resolution without a live DB.
	queryExecutor queryExecutor
	// Retirements records a deleted database for usage metering, which lists
	// only live CRs (w4/m173). nil records nothing.
	Retirements store.UsageRetirementRecorder
	// StorageUsed reads a database's current used bytes for GraphQL's
	// storageUsed and storageUsedPercent (w3/m656). nil reads them as null.
	StorageUsed StorageUsedSource
	// MCPEgressIPs is BEX_MCP_EGRESS_IPS: the addresses query_render_postgres
	// names when a database's allowlist misses one (w37/m944). nil means
	// unknown, as Render's MCP_EGRESS_IPS unset.
	MCPEgressIPs []netip.Addr
	// LogStreamOverrides removes the log stream overrides of a deleted
	// Postgres and its read replicas, and of a replica an update removed
	// (w22/m1041). nil removes none.
	LogStreamOverrides core.LogStreamOverrideRemover
}

// removeLogStreamOverrides drops the log stream overrides of d's resources
// named by ids (d's own id or its replicas'), which are gone. A failure is
// logged, not returned: the delete or update it follows has happened.
func (s *Service) removeLogStreamOverrides(ctx context.Context, d *appv1alpha1.Database, ids ...string) {
	if s.LogStreamOverrides == nil || len(ids) == 0 {
		return
	}
	if err := s.LogStreamOverrides.RemoveOverrides(ctx, d.Labels[core.LabelTenant], ids...); err != nil {
		log.Printf("postgres %s: remove log stream overrides: %v", d.Name, err)
	}
}

// removedReplicaIDs is the ids of the read replicas in before that d no
// longer has.
func removedReplicaIDs(d *appv1alpha1.Database, before []appv1alpha1.DatabaseReadReplica) []string {
	var out []string
	for _, r := range before {
		if !core.HasReadReplica(d, r.IDKey()) {
			out = append(out, core.ReadReplicaID(d.Name, r.IDKey()))
		}
	}
	return out
}

// PostgresView is the Render-shaped "postgres" object.
type PostgresView struct {
	ID           string `json:"id"` // immutable dpg-... id
	Name         string `json:"name"`
	Plan         string `json:"plan"`
	Version      string `json:"version,omitempty"`
	MinorVersion string `json:"minorVersion,omitempty"`
	Status       string `json:"status"` // Render databaseStatus enum
	// StatusReason says why an unavailable database is unavailable (bex extra,
	// w4/m170): a fixed sentence per operator failure, never raw error text.
	// A free database the expiry suspended says so too (w8/m126). Omitted for
	// every other status.
	StatusReason string `json:"statusReason,omitempty"`
	// StatusReasonCode is the Ready-condition reason behind StatusReason (one
	// of lego/types' Reason* constants, or one a client may not know yet), so
	// a client can show the reason in its own language (w5/079). Omitted with
	// StatusReason, and when no failed Ready condition names one.
	StatusReasonCode string `json:"statusReasonCode,omitempty"`
	DatabaseName     string `json:"databaseName"` // the actual (normalized) db
	DatabaseUser     string `json:"databaseUser"`
	// DefaultUser is the login every connection string and psql command uses
	// now (spec.defaultUser after a credential rotation, else the create-time
	// owner; w4/610). A GraphQL-only bex extension: REST and MCP keep Render's
	// create-time databaseUser.
	DefaultUser string `json:"-"`
	DiskSizeGB  int32  `json:"diskSizeGB,omitempty"`
	// DiskAutoscalingEnabled is Render's read-side field. Writes use the
	// intentionally asymmetric enableDiskAutoscaling input name.
	DiskAutoscalingEnabled bool `json:"diskAutoscalingEnabled"`

	// HighAvailabilityEnabled is the configured value (spec.highAvailability),
	// as on Render: its create response already says true while the database
	// is still `creating` (checked live 2026-11-01, w2/059), so a request is
	// never reported as ignored while the standby comes up.
	HighAvailabilityEnabled bool `json:"highAvailabilityEnabled"`
	// HighAvailabilityRequested mirrors HighAvailabilityEnabled. GraphQL only,
	// kept for clients written when the enabled field reported observed state
	// (w2/m171).
	HighAvailabilityRequested bool `json:"-"`
	// HighAvailabilityReady is the operator's observed state: HA on and two
	// instances ready. GraphQL only (bex extension); the dashboard shows a
	// standby still being added from it. Render's object has no such field.
	HighAvailabilityReady bool `json:"-"`
	// ReadReplicas is the named replica array — each with its host info.
	// Password is not included here; use PostgresConnectionInfo for credentials.
	// Render's readReplicas: [{name, connectionInfo}]. Required in Render's
	// postgres schema — always serialized, as [] when there are none (w6/m109).
	ReadReplicas []ReadReplicaView `json:"readReplicas"`

	Suspended string `json:"suspended"` // string enum, like services
	// Suspenders and Role are required in Render's postgres and postgresDetail
	// schemas (w8/129). Primary rows carry Role="primary" and empty
	// PrimaryPostgresID; synthesized read replica rows carry Role="replica",
	// PrimaryPostgresID="<primary>", ReadReplicas=[] and
	// HighAvailabilityEnabled=false (w5/m1055).
	Suspenders        []string `json:"suspenders"`
	Role              string   `json:"role"`
	PrimaryPostgresID string   `json:"primaryPostgresID,omitempty"`
	CreatedAt         string   `json:"createdAt,omitempty"`
	UpdatedAt         string   `json:"updatedAt,omitempty"`
	// ExpiresAt is Render's free-database expiry (ADR009 §Free-plan expiry,
	// w8/m126). Omitted for a paid plan.
	ExpiresAt string `json:"expiresAt,omitempty"`

	// Region / DashboardURL mirror the Render fields on services; populated by
	// the Service.view wrapper (not pgView) so they flow through GraphQL/MCP.
	Region       string `json:"region,omitempty"`
	DashboardURL string `json:"dashboardUrl,omitempty"`
	// DataCenter is where the database runs, served on GraphQL only
	// (resourcemeta.ResourceDataCenter, ADR128).
	DataCenter datacenters.DataCenter `json:"-"`

	// bex-native extras (Render clients ignore unknown keys).
	// UpgradeNotice answers only the update that started a major-version
	// upgrade, when the upgrade will drop something the caller relies on: a
	// logical-replication publisher's slots on a source before PostgreSQL 17
	// (w34/m543). Omitted otherwise, and on every read.
	UpgradeNotice string `json:"upgradeNotice,omitempty"`
	ExternalHost  string `json:"externalHost,omitempty"`
	Public        bool   `json:"public"`
	// The hosts the connection strings name, without their credentials, so
	// the dashboard can offer a pasted External URL's internal form without
	// a secret view (w1/m699). GraphQL only. ExternalURLHost is the host the
	// External Database URL names, whether or not external access is on
	// (connection info answers it for a private database too, w9/140); the
	// pooler's hosts are empty without pooling, its external one also while
	// private. A replica's are on its ConnectionInfo.
	InternalHost     string `json:"-"`
	InternalPoolHost string `json:"-"`
	ExternalPoolHost string `json:"-"`
	ExternalURLHost  string `json:"-"`
	// ExternalCertificate is the certificate the external endpoint presents:
	// publiclyTrusted, pending or failed (core.ExternalCertificate*, w4/m357).
	// Omitted without an external endpoint or a managed public certificate.
	// ExternalCertificateReason says why it failed.
	ExternalCertificate       string `json:"externalCertificate,omitempty"`
	ExternalCertificateReason string `json:"externalCertificateReason,omitempty"`

	// IPAllowList is the external endpoint's effective rules, [] when external
	// access is off (core.EffectiveAllowList, w4/m315).
	// Required in Render's postgres schema — always serialized, as [] when
	// empty (w6/m109).
	IPAllowList []core.IPAllowListEntry `json:"ipAllowList"`
	// PoolerEnabled reports whether a PgBouncer pooler is provisioned (its pooled
	// connection strings appear in connection-info).
	PoolerEnabled bool `json:"poolerEnabled"`
	// ConnectionPool is Render's read-side enum form of PoolerEnabled
	// ("pgbouncer" when pooled, "none" otherwise) — Render's postgres and
	// postgresDetail schemas require it (w2/024).
	ConnectionPool string `json:"connectionPool"`
	// PasswordEncryption is Render's read-only passwordEncryption, the
	// default for future password changes: scram-sha-256 or md5
	// (passwordEncryptionOf, w2/106).
	PasswordEncryption string `json:"passwordEncryption,omitempty"`
	// BackupsEnabled reports whether continuous backups (and so recovery/PITR)
	// are active for this instance — surfaced by the controller once projected.
	BackupsEnabled bool `json:"backupsEnabled"`

	// OwnerID is Render's workspace-scoping field (w6/m2/t004), read from the
	// Database CR's core.LabelTenant label (the same one apps.AppView.OwnerID
	// and the App CR projector use). Populated for any Database created via
	// CreatePostgres with the store on (w6/m4/t001); a hand-applied CR without
	// the label still reads as unowned.
	OwnerID string `json:"ownerId,omitempty"`

	// ProjectID is the owning Project's id (w1/m31 extension), read from the
	// Database CR's core.LabelProject label. Empty means unassigned. Set via
	// SetProjectID; the projects feature is the only writer.
	ProjectID string `json:"projectId,omitempty"`

	// EnvironmentID is the owning Environment's id (w6/m20 extension), read
	// from the Database CR's core.LabelEnvironment label. Empty means
	// unassigned. Set via SetEnvironmentID; the environments feature is the
	// only writer.
	EnvironmentID string `json:"environmentId,omitempty"`

	// BlueprintID names the Git-connected Blueprint that manages this database,
	// or is absent when nothing does (w4/m125). Projected from the CR label,
	// the claim table's mirror — see apps.AppView.BlueprintID for why that
	// makes it affordable on lists as well as single reads.
	BlueprintID string `json:"blueprintId,omitempty"`

	// LastUpgradeRun is the database's last major-version upgrade, Render's
	// lastUpgradeRun (w3/m676); nil before bex-api accepted one. GraphQL only:
	// Render's public REST and MCP have no upgrade verb to record.
	LastUpgradeRun *UpgradeRunView `json:"-"`
	// VersionUpgradeAvailable is the major an in-place upgrade targets in the
	// dashboard: the default major, not the newest a new database may run
	// (Render's versionUpgradeAvailable).
	VersionUpgradeAvailable string `json:"-"`
	// HasDatadogAPIKey is whether Datadog monitoring is on (w6/m1097).
	// GraphQL only, as on Render: no REST or MCP read carries it, and nothing
	// reads the key back.
	HasDatadogAPIKey bool `json:"-"`
	// DatadogSite is the site its metrics go to, "" when it has none
	// (GraphQL only, a bex extension the dashboard reads).
	DatadogSite string `json:"-"`
	// NextStorageIncreaseAt is when storage may next grow (RFC 3339), empty
	// when an increase is allowed now. GraphQL only: the dashboard's storage
	// control renders the server's cooldown from it instead of letting an
	// edit walk into POSTGRES_STORAGE_INCREASE_TOO_SOON.
	NextStorageIncreaseAt string `json:"-"`
	// storage reads the database's current usage for GraphQL's storage
	// fields (w3/m656), only when a query selects one; nil without a source.
	storage *storageUsage
}

// ReadReplicaView is one named read replica as returned in the Render-shaped
// postgres object. Render's readReplica schema requires id + name; connectionInfo
// is a bex extension (hosts without passwords — use PostgresConnectionInfo for
// credentials). Id is core.ReadReplicaID, `<primary>-ro-<key>` (w5/066, w6/m1160), not a
// separately minted dpg- resource.
type ReadReplicaView struct {
	ID             string                     `json:"id"`
	Name           string                     `json:"name"`
	ConnectionInfo *ReadReplicaConnectionInfo `json:"connectionInfo,omitempty"`
}

// ReadReplicaConnectionInfo holds the internal (and optionally external)
// read-only connection string hosts for a named read replica, and the hosts of
// its PgBouncer when the database is pooled (w6/m458). The full strings (with
// password) are only available through PostgresConnectionInfo.
type ReadReplicaConnectionInfo struct {
	InternalHost     string `json:"internalHost,omitempty"`
	ExternalHost     string `json:"externalHost,omitempty"`
	InternalPoolHost string `json:"internalPoolHost,omitempty"`
	ExternalPoolHost string `json:"externalPoolHost,omitempty"`
}

// ReadReplicaInput is one item in CreatePostgresRequest.ReadReplicas.
type ReadReplicaInput struct {
	Name string `json:"name" jsonschema:"the replica's name, unique in the list. A new one is 1 to 35 lowercase letters, digits or hyphens, starting and ending with a letter or digit, and becomes part of its hostname. In an update, a name the database already has keeps that replica"`
}

// PostgresConnectionInfo mirrors Render's postgresConnectionInfo schema.
type PostgresConnectionInfo struct {
	Password                 string `json:"password"`
	InternalConnectionString string `json:"internalConnectionString"`
	ExternalConnectionString string `json:"externalConnectionString"`
	// Pooler variants are populated when a PgBouncer Pooler is provisioned
	// (spec.pooler); empty otherwise. The external variant additionally needs Public.
	InternalConnectionPoolString string `json:"internalConnectionPoolString,omitempty"`
	ExternalConnectionPoolString string `json:"externalConnectionPoolString,omitempty"`
	PSQLCommand                  string `json:"psqlCommand"`
	// ServerCACertificate is the PEM CERTIFICATE bundle of the CNPG cluster's
	// generated server CA — the trust root a verify-full external client must
	// install (bex extension, w4/m95). Populated only for a public database
	// whose endpoints still present CNPG's generated certificate: every public
	// endpoint (primary, pooler, replicas) serves SANs on the same server
	// certificate chain. Omitted once the endpoints present a publicly trusted
	// certificate (status.externalCertificate PubliclyTrusted, w2/m245): system
	// roots then verify it, exactly as on Render, whose connection info has no
	// such field. Strictly certificate material — never a private key.
	ServerCACertificate string `json:"serverCaCertificate,omitempty"`
	// ExternalCertificate / ExternalCertificateReason repeat the read's state
	// (bex extension, w4/m357), so a client revealing these strings can say
	// why they carry sslmode=verify-full and a CA: the publicly trusted
	// certificate is still pending, or its issuance failed.
	ExternalCertificate       string `json:"externalCertificate,omitempty"`
	ExternalCertificateReason string `json:"externalCertificateReason,omitempty"`
	// ReadReplicaConnectionStrings has one entry per spec.readReplicas, keyed by
	// replica name. Each is the full internal (and optionally external) connection
	// string including the password, for callers that need to query standbys.
	ReadReplicaConnectionStrings []ReplicaConnectionStrings `json:"readReplicaConnectionStrings,omitempty"`
}

// ReplicaConnectionStrings is the full internal + optional external read-only
// connection string for one named replica (including password). A pooled
// database's replicas are pooled too, as on Render ("Render automatically
// enables it for all of that database's read replicas", w6/m458), so the
// pooled variants appear beside them, named as on PostgresConnectionInfo.
type ReplicaConnectionStrings struct {
	Name                         string `json:"name"`
	InternalConnectionString     string `json:"internalConnectionString,omitempty"`
	ExternalConnectionString     string `json:"externalConnectionString,omitempty"`
	InternalConnectionPoolString string `json:"internalConnectionPoolString,omitempty"`
	ExternalConnectionPoolString string `json:"externalConnectionPoolString,omitempty"`
}

// CreatePostgresRequest is the POST /v1/postgres body (bex subset of Render's).
type CreatePostgresRequest struct {
	// OwnerID is the workspace to create IN — Render's `ownerId` (w6/m14). Empty
	// means the caller's default workspace; a workspace the caller is not a
	// member of is core.ErrForbidden, never a create in the wrong one. Bound to
	// the context by the verb, before its authorization check.
	OwnerID       string `json:"ownerId,omitempty"`
	EnvironmentID string `json:"environmentId,omitempty"`
	Name          string `json:"name"`
	// DatabaseName and DatabaseUser are optional create-time physical PostgreSQL
	// identifiers. Empty preserves the stable resource-id-derived defaults.
	DatabaseName string  `json:"databaseName,omitempty"`
	DatabaseUser string  `json:"databaseUser,omitempty"`
	Plan         string  `json:"plan,omitempty"`
	Version      *string `json:"version,omitempty"`
	// Region is accepted from Render clients. A Render region is recorded with
	// the data center it maps to (resourcemeta.StampRegion) and read back, as
	// on Render; an omitted one is recorded as frankfurt (ADR128, w10/m1020);
	// any other value is refused (resourcemeta.CheckRequestedRegion, w8/152,
	// w9/105, w8/415).
	Region     string `json:"region,omitempty"`
	DiskSizeGB int32  `json:"diskSizeGB,omitempty"`
	// DatadogAPIKey and DatadogSite are Render's Postgres monitoring
	// (datadog.go): a key runs a Datadog agent beside the database, reporting
	// to the site (US1 when omitted). The key is written into a Secret and
	// never read back.
	DatadogAPIKey *string `json:"datadogAPIKey,omitempty"`
	DatadogSite   *string `json:"datadogSite,omitempty"`
	// EnableDiskAutoscaling is Render's create/update input field.
	EnableDiskAutoscaling bool `json:"enableDiskAutoscaling,omitempty"`
	Public                bool `json:"public,omitempty"`
	// IPAllowList optionally seeds the external-endpoint allowlist at create.
	// Render's wire shape ({cidrBlock, description} entries) — see
	// core.IPAllowListEntry; both fields persist on the CR (w4/m24).
	IPAllowList []core.IPAllowListEntry `json:"ipAllowList,omitempty"`
	// Pooler optionally provisions a PgBouncer pooler at create. A pointer so an
	// explicit false can be told apart from absent when the connectionPool alias
	// is also sent (a contradiction is a named 400 — see resolvePooler).
	Pooler *bool `json:"pooler,omitempty"`
	// ConnectionPool is Render's enum alias for Pooler (w2/024, changelog
	// 2026-07-01): "pgbouncer" maps to true, "none" to false. Pointer-backed so
	// an explicit empty string "" is rejected as POSTGRES_CONNECTION_POOL_UNKNOWN
	// rather than conflated with omission (w36/m843 t003).
	ConnectionPool *string `json:"connectionPool,omitempty"`
	// EnableHighAvailability provisions a replicated CNPG cluster (primary +
	// standby with pod anti-affinity). Render's enableHighAvailability create field.
	// Independent of ReadReplicas.
	EnableHighAvailability bool `json:"enableHighAvailability,omitempty"`
	// ReadReplicas is the named replica array — each entry gets its own
	// addressable read-only connection URL. Render's readReplicas: [{name}].
	// Independent of EnableHighAvailability.
	ReadReplicas []ReadReplicaInput `json:"readReplicas,omitempty"`
	// ParameterOverrides is decoded only so a request carrying it is refused by
	// name: Render retired the field (OpenAPI pinned 2026-11-02) and so did bex
	// (w2/066, user decision D2=A). Any presence, {} included, is a 400.
	ParameterOverrides map[string]string `json:"parameterOverrides,omitempty"`
	// DryRun, when true, resolves and returns the spec preview without any k8s
	// write — zero side effects (w2/m29). Validation still runs.
	DryRun bool `json:"dryRun,omitempty"`
	// invalid is a blank environmentId from GraphQL or MCP, refused once the
	// caller is authorized (core.BlankEnvironment).
	invalid error
	// regionSent is REST's: the body named a region, so a blank one is
	// refused rather than read as none (resourcemeta.CheckSentRegion).
	regionSent bool
	// renderCreate is REST's and MCP's: the name and the version are judged
	// as Render's REST create judges them, in its words: a name left out or
	// empty (checkCreateName), and a version left out, null or blank
	// (checkCreateVersion), refused. A GraphQL create keeps bex's sentence
	// for the name, and one that names no version gets the default major.
	renderCreate bool
}

// CreateExposure resolves a create's external access as Render does: a new
// database accepts connections with valid credentials from any address until
// restricted (w2/038, w4/553). public is nil when the caller omitted it. An
// omitted flag publishes unless the caller sent an explicitly empty allowlist
// (non-nil, no rules); a public create without a list saves both unrestricted
// rules, because a Render client reads an empty list as externally blocked.
// An explicit public:false stays private. REST, GraphQL and MCP all resolve
// through here, dry runs included.
func CreateExposure(public *bool, list []core.IPAllowListEntry) (bool, []core.IPAllowListEntry) {
	resolved := list == nil || len(list) > 0
	if public != nil {
		resolved = *public
	}
	if resolved && list == nil {
		list = core.UnrestrictedAllowList()
	}
	return resolved, list
}

// parameterOverridesRetiredError refuses the retired parameterOverrides field
// on every create/update surface (w2/066, user decision D2=A — Render's
// 2026-11-02 OpenAPI dropped it). Session defaults remain available through
// standard SQL, which is what the message points at. Overrides a database
// already declares (Database.spec.parameters) keep applying unchanged.
func parameterOverridesRetiredError() error {
	return core.NewBadRequestError(
		"POSTGRES_PARAMETER_OVERRIDES_UNSUPPORTED",
		"parameterOverrides is no longer supported; set session defaults with SQL instead: ALTER DATABASE <name> SET <parameter> = <value> (or ALTER ROLE <role> SET <parameter> = <value>)",
		nil,
	)
}

// reservedIdentifierError refuses a reserved name (w4/m170), saying whom it is
// reserved by or for and naming the field, so every surface can point at it
// without echoing arbitrary caller input.
func reservedIdentifierError(field, reservedBy string) error {
	return core.NewBadRequestError(
		"POSTGRES_IDENTIFIER_RESERVED",
		fmt.Sprintf("%s is reserved %s; choose another name", field, reservedBy),
		map[string]any{"field": field},
	)
}

// ValidateDatabaseIdentifier and ValidateRoleIdentifier refuse a physical
// database or role identifier bex cannot create, coded on every surface: one
// PostgreSQL owns (POSTGRES_IDENTIFIER_RESERVED) or one outside the unquoted
// identifier contract (POSTGRES_IDENTIFIER_INVALID). field names the input as
// the caller sent it. The API's create and add-user and Blueprint parsing
// share them (w5/m118).
func ValidateDatabaseIdentifier(field, name string) error {
	return validatePhysicalIdentifier(field, name, appv1alpha1.ReservedPostgresDatabaseName)
}

// ValidateRoleIdentifier is ValidateDatabaseIdentifier for a role. It also
// refuses datadog, the role Datadog monitoring's agent reads the database as,
// as Render refuses it for a new database's user (w6/m1097).
func ValidateRoleIdentifier(field, name string) error {
	if name == appv1alpha1.DatadogMonitorRole {
		return reservedIdentifierError(field, "for Datadog monitoring")
	}
	return validatePhysicalIdentifier(field, name, appv1alpha1.ReservedPostgresRole)
}

// platformReservedUsernames are the usernames Render's add-user form refuses
// beyond PostgreSQL's and Datadog monitoring's (its plan-picker-utils bundle,
// w6/290). They bind a new credential only: Render's create form refuses just
// postgres for a new database's user, so an owner may take them.
var platformReservedUsernames = []string{"primaryuser", "render"}

// validateCredentialUsername is ValidateRoleIdentifier for a new credential's
// username, which also may not be one of platformReservedUsernames.
func validateCredentialUsername(field, name string) error {
	if slices.Contains(platformReservedUsernames, name) {
		return reservedIdentifierError(field, "by the platform")
	}
	return ValidateRoleIdentifier(field, name)
}

func validatePhysicalIdentifier(field, name string, reserved func(string) bool) error {
	if reserved(name) {
		return reservedIdentifierError(field, "by PostgreSQL")
	}
	if !appv1alpha1.ValidPostgresIdentifier(name) {
		return core.NewBadRequestError(
			"POSTGRES_IDENTIFIER_INVALID",
			fmt.Sprintf("%s must start with a lowercase letter or underscore, contain only lowercase letters, digits, and underscores, and be at most 63 bytes", field),
			map[string]any{"field": field},
		)
	}
	return nil
}

// Render's connectionPool enum — the wire form of the pooler bool on
// create/PATCH /v1/postgres and the postgres read object (w2/024).
const (
	ConnectionPoolPGBouncer = "pgbouncer"
	ConnectionPoolNone      = "none"
)

// connectionPoolEnum renders the pooler bool as Render's connectionPool string.
func connectionPoolEnum(pooler bool) string {
	if pooler {
		return ConnectionPoolPGBouncer
	}
	return ConnectionPoolNone
}

// resolvePooler folds the connectionPool enum alias onto the pooler bool
// (either field optional; a nil connectionPool means absent, while an explicit
// "" or any other unknown string is a named 400). Identical intent passes;
// contradictory values are a named 400 — the codebase's "sets both X and Y"
// rule (secrets' resolveValue). A nil result means neither field was supplied
// (create: no pooler; PATCH: leave unchanged).
func resolvePooler(pooler *bool, connectionPool *string) (*bool, error) {
	if connectionPool == nil {
		return pooler, nil
	}
	var enumPooler bool
	switch *connectionPool {
	case ConnectionPoolPGBouncer:
		enumPooler = true
	case ConnectionPoolNone:
		enumPooler = false
	default:
		return nil, unknownConnectionPoolError()
	}
	if pooler != nil && *pooler != enumPooler {
		return nil, core.NewBadRequestError(
			"POSTGRES_CONNECTION_POOL_CONFLICT",
			"pooler and connectionPool disagree — set only one, or send matching values",
			map[string]any{"pooler": *pooler, "connectionPool": *connectionPool},
		)
	}
	return &enumPooler, nil
}

func unknownConnectionPoolError() error {
	return core.NewBadRequestError(
		"POSTGRES_CONNECTION_POOL_UNKNOWN",
		fmt.Sprintf("connectionPool must be one of %s|%s", ConnectionPoolPGBouncer, ConnectionPoolNone),
		nil,
	)
}

func (req CreatePostgresRequest) validatePhysicalIdentifiers() error {
	// Both are optional: omitted, NameNewDatabase generates them.
	if req.DatabaseName != "" {
		if err := ValidateDatabaseIdentifier("databaseName", req.DatabaseName); err != nil {
			return err
		}
	}
	if req.DatabaseUser != "" {
		return ValidateRoleIdentifier("databaseUser", req.DatabaseUser)
	}
	return nil
}

// NameNewDatabase writes the physical database and owner a create omitted into
// spec, as Render names them after the instance (w8-routine/475): Render's
// Blueprint spec defaults databaseName and user to a "generated value based on
// name", and its Terraform provider expects the name it answers to carry a
// suffix. The database is GeneratedDatabaseName(spec.Name) and the owner
// DefaultDatabaseUser of the database, so a create that names only its
// database gets `<it>_user`. A supplied value is kept as written. Every create
// path calls it once, before the first write: REST, GraphQL, MCP and the
// dashboard through CreatePostgres, and a Blueprint through its stack create.
// A Database created before it keeps its empty fields, so it still reads the
// id-based default (dpg_<id>, dpg_<id>_user) DatabaseSpec.EffectiveDatabaseName
// and EffectiveDatabaseUser fall back to: both are immutable.
func NameNewDatabase(spec *appv1alpha1.DatabaseSpec) {
	if spec.DatabaseName == "" {
		spec.DatabaseName = GeneratedDatabaseName(spec.Name)
	}
	if spec.DatabaseUser == "" {
		spec.DatabaseUser = DefaultDatabaseUser(spec.DatabaseName)
	}
}

const (
	// ownerSuffix turns a database name into its owner, as Render's
	// `<database>_user`.
	ownerSuffix = "_user"
	// postgresIdentifierMaxBytes is PostgreSQL's NAMEDATALEN-1.
	postgresIdentifierMaxBytes = 63
	// identifierPrefix starts a name that could not start as it is: an empty
	// one, one that would begin with a digit, and an owner whose name
	// PostgreSQL or CloudNativePG reserves (pg_…, cnpg_…).
	identifierPrefix = "db_"
)

// GeneratedDatabaseName is the database a create that omits databaseName
// gets: the instance's name lowercased, each run of characters outside
// [a-z0-9] one `_`, then `_` and four random [a-z0-9], the `<word>_<four
// characters>` of Render's public connection strings. The name is cut so its
// DefaultDatabaseUser still fits 63 bytes. It is a valid PostgreSQL database
// identifier whatever the name.
func GeneratedDatabaseName(name string) string {
	return joinIdentifier(identifierStem(name), "_"+store.NewNameSuffix(), postgresIdentifierMaxBytes-len(ownerSuffix), false)
}

// DefaultDatabaseUser is the owner a create that omits databaseUser gets:
// its database's name and `_user`, cut to 63 bytes, and prefixed when that
// role is one PostgreSQL or CloudNativePG reserves, which a pg_… database
// would give.
func DefaultDatabaseUser(databaseName string) string {
	reserved := appv1alpha1.ReservedPostgresRole(databaseName + ownerSuffix)
	return joinIdentifier(databaseName, ownerSuffix, postgresIdentifierMaxBytes, reserved)
}

// identifierStem folds a free-form name into [a-z0-9_]: lowercased, each run
// of other characters one `_`, none at either end.
func identifierStem(name string) string {
	var b strings.Builder
	gap := false
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			if gap && b.Len() > 0 {
				b.WriteByte('_')
			}
			b.WriteRune(r)
			gap = false
			continue
		}
		gap = true
	}
	return b.String()
}

// joinIdentifier is stem then suffix in at most limit bytes, the stem cut to
// fit with no `_` left at its end, and identifierPrefix in front when prefix
// is set, the stem is empty or it starts with a digit. stem and suffix hold
// only [a-z0-9_].
func joinIdentifier(stem, suffix string, limit int, prefix bool) string {
	if prefix || stem == "" || (stem[0] >= '0' && stem[0] <= '9') {
		stem = identifierPrefix + stem
	}
	stem = strings.TrimRight(stem[:min(len(stem), limit-len(suffix))], "_")
	return stem + suffix
}

// annotationRestartFreeGeneration names the generation a restart-free write
// lands at, mirroring the Key Value annotation of the same name (w4/m233):
// an external-access or display-name change restarts nothing — CNPG re-signs
// the server certificate and reloads, and the SNI proxy re-reads its routes —
// so the status must not read config_restart while the operator catches up
// to that generation (w4/364). It aliases the canonical key in core, shared
// with the keyvalue service.
const annotationRestartFreeGeneration = core.AnnotationRestartFreeGeneration

// restartFreePending reports a Ready database whose only unobserved
// generations are ones bex-api wrote as restart-free.
func restartFreePending(d *appv1alpha1.Database) bool {
	return d.Status.Phase == appv1alpha1.DBPhaseReady && core.RestartFreePending(d, d.Status.Conditions)
}

// MarkRestartFree records, on the write itself, whether the generation it
// lands at restarts nothing: only the display name, the three allow-list
// layers (own, environment, workspace) or external access change. Anything
// else — plan, version, storage, parameters, HA, pooler, users, suspend, a
// restart stamp — keeps config_restart until served (w4/m137). A write that
// leaves the spec alone bumps no generation, so it marks nothing.
func MarkRestartFree(before, after *appv1alpha1.Database) {
	if apiequality.Semantic.DeepEqual(after.Spec, before.Spec) {
		return
	}
	spec, prior := after.Spec, before.Spec
	spec.Name, prior.Name = "", ""
	spec.IPAllowList, prior.IPAllowList = nil, nil
	spec.EnvironmentIPAllowList, prior.EnvironmentIPAllowList = nil, nil
	spec.WorkspaceIPAllowList, prior.WorkspaceIPAllowList = nil, nil
	spec.Public, prior.Public = false, false
	spec.ReadReplicas = readReplicaIdentities(spec.ReadReplicas)
	prior.ReadReplicas = readReplicaIdentities(prior.ReadReplicas)
	if !apiequality.Semantic.DeepEqual(spec, prior) {
		delete(after.Annotations, annotationRestartFreeGeneration)
		return
	}
	core.MarkRestartFree(after)
}

// storageFullRecorded reports a database the operator has a full-storage
// record for while it runs: a run of full samples, a resume's grace window, or
// a suspension marker a resume has not yet turned into a window. The operator
// ends the record once the database has room.
func storageFullRecorded(d *appv1alpha1.Database) bool {
	for _, k := range []string{
		appv1alpha1.AnnotationStorageFullSince,
		appv1alpha1.AnnotationStorageFullResumed,
		appv1alpha1.AnnotationStorageFullSuspended,
	} {
		if d.Annotations[k] != "" {
			return true
		}
	}
	return false
}

// storageFullDownStatus is ServedStatus's unhealthy-full predicate, shared with
// requireQueryable so the SQL refusal names exactly the served state: a
// running database the operator found full that is down serves unavailable
// with the storage-full reason (w6/m730 t005), whether its raw status is a
// restart loop or a failure.
func storageFullDownStatus(d *appv1alpha1.Database, status string) bool {
	return !d.Spec.Suspended && storageFullRecorded(d) &&
		(status == core.DatastoreConfigRestart || status == "unavailable")
}

// dbStatus maps bex's Database phase onto Render's databaseStatus enum. A
// restart of a database that has served reads `config_restart`, never
// `creating` (w4/m137). A recovery that has never served reads
// `recovery_in_progress` while its backup is restored, then `creating`, and
// `recovery_failed` if the restore fails (w6/m731).
func dbStatus(d *appv1alpha1.Database) string {
	switch d.Status.Phase {
	case appv1alpha1.DBPhaseReady:
		status := core.DatastoreReadyStatus(d.Status.Conditions, d.Generation)
		// A database resumed before it ever served is still being created,
		// not restarting (w4/m223).
		if status == core.DatastoreConfigRestart && !d.Status.Provisioned {
			return core.DatastoreCreating
		}
		if status == core.DatastoreConfigRestart && restartFreePending(d) {
			return core.DatastoreAvailable
		}
		return status
	case appv1alpha1.DBPhaseUpgrading:
		return "upgrading"
	case appv1alpha1.DBPhaseFailed:
		if recoveryReason(d, appv1alpha1.ReasonRecoveryFailed, appv1alpha1.ReasonRecoveryUnavailable) {
			return core.DatastoreRecoveryFailed
		}
		return "unavailable"
	default:
		if recoveryReason(d, "", appv1alpha1.ReasonRecovering) {
			return core.DatastoreRecoveryInProgress
		}
		return core.DatastoreNotReadyStatus(d.Status.Provisioned)
	}
}

// ServedStatus is the databaseStatus every read of d answers: dbStatus under
// what outranks it. A Blueprint apply answers it too, so a caller can compare
// its answer with get_postgres's (w34-routine/608).
func ServedStatus(d *appv1alpha1.Database) string {
	if !d.DeletionTimestamp.IsZero() {
		return "deleting"
	}
	status := dbStatus(d)
	// Suspension outranks readiness so status matches Render's databaseStatus
	// enum (the pinned CLI prints Status and omits Suspended in text mode —
	// w5/061). A terminal recovery failure still wins.
	if d.Spec.Suspended && status != core.DatastoreRecoveryFailed {
		return "suspended"
	}
	// A running database the operator found full that is down is unhealthy,
	// not restarting (w6/m730 t005): CloudNativePG restarts a PostgreSQL that
	// has no WAL space in a loop.
	if storageFullDownStatus(d, status) {
		return "unavailable"
	}
	return status
}

// recoveryReason reports a recovery that has never served whose Ready
// condition's reason is one of reasons, where "" stands for no Ready
// condition yet: a recovery the operator has not reported on is restoring,
// so Recover's own response already reads recovery_in_progress, as Render's
// does.
func recoveryReason(d *appv1alpha1.Database, reasons ...string) bool {
	if d.Spec.Recovery == nil || d.Status.Provisioned {
		return false
	}
	reason := ""
	if ready := meta.FindStatusCondition(d.Status.Conditions, appv1alpha1.ConditionReady); ready != nil {
		reason = ready.Reason
	}
	return slices.Contains(reasons, reason)
}

// unavailableReasons maps the operator's Ready-condition reason for a failed
// reconcile to a sentence safe for any reader. The condition's own message is
// raw API-server or CNPG text (it can name Secrets), so it is not published;
// StorageShrinkRejected's message is operator-authored and is.
var unavailableReasons = map[string]string{
	appv1alpha1.ReasonClusterFailed:                "The database cluster rejected its configuration, so the latest change could not be applied.",
	appv1alpha1.ReasonClusterReadFailed:            "The database cluster's state could not be read.",
	appv1alpha1.ReasonNetworkPolicyFailed:          "The database's network policy could not be applied.",
	appv1alpha1.ReasonDiskAutoscalingFailed:        "Disk autoscaling could not be applied.",
	appv1alpha1.ReasonExportFailed:                 "A database export could not be started.",
	appv1alpha1.ReasonPoolerFailed:                 "The connection pooler could not be provisioned.",
	appv1alpha1.ReasonPostUpgradeBackupFailed:      "The backup after the version upgrade could not be taken.",
	appv1alpha1.ReasonMajorVersionUpgradeFailed:    "The major version upgrade failed; the database stays on its current version.",
	appv1alpha1.ReasonRecoveryUnavailable:          "The database can't be restored: no backup store is configured.",
	appv1alpha1.ReasonRecoveryFailed:               "Restoring the source database's backup failed, so this database never became available. Delete it and start a new recovery.",
	appv1alpha1.ReasonBackupStoreUnavailable:       "The database's backup storage could not be set up.",
	appv1alpha1.ReasonScheduledBackupFailed:        "The daily backup could not be scheduled.",
	appv1alpha1.ReasonScheduledBackupCleanupFailed: "The daily backup schedule could not be removed.",
	appv1alpha1.ReasonExtensionsFailed:             "The database's managed extensions could not be installed, so it is not available yet.",
}

// observedMinorVersion is Render's minorVersion: the full PostgreSQL version
// the database runs, "17.12" for a Postgres 17 (Render CLI prints
// `MinorVersion: 17.12`), joined from the observed major and the minor
// component the operator read from the running image. It is empty until the
// operator observes one and, as on Render, for a suspended database (w6/323).
func observedMinorVersion(d *appv1alpha1.Database, status string) string {
	if status == "suspended" || d.Status.CurrentVersion == "" || d.Status.CurrentMinorVersion == "" {
		return ""
	}
	return d.Status.CurrentVersion + "." + d.Status.CurrentMinorVersion
}

func pgView(d *appv1alpha1.Database) PostgresView {
	created := rfc3339(core.CreatedAt(d))
	dbn := d.Spec.EffectiveDatabaseName(d.Name)
	dbUser := d.Spec.EffectiveDatabaseUser(d.Name)
	replicas := readReplicaViews(d)
	version := d.Status.CurrentVersion
	if version == "" {
		version = d.Spec.Version
	}
	status := ServedStatus(d)
	var reason, reasonCode string
	if storageFullDownStatus(d, status) {
		reason, reasonCode = storageFullUnavailableReason, reasonCodeStorageFullUnavailable
	} else if status == "unavailable" || status == core.DatastoreRecoveryFailed {
		reason, reasonCode = core.DatastoreStatusReason(d.Status.Conditions, "database", unavailableReasons)
	}
	// Who suspended it: its owner, the operator because its storage was full
	// (admin, w6/m730), or billing enforcement or the free-plan expiry.
	suspenders := core.DatabaseSuspenders(d)
	if status == "suspended" && d.Annotations[appv1alpha1.AnnotationStorageFullSuspended] != "" {
		reason, reasonCode = storageFullReason, reasonCodeStorageFull
	}
	expiresAt, free := FreeExpiresAt(d)
	expires := ""
	if free {
		expires = expiresAt.Format(time.RFC3339)
	}
	if free && status == "suspended" && recordedFreeExpiryStage(d, expiresAt) >= stageExpired {
		reason, reasonCode = freeExpiredReason(expiresAt), reasonCodeFreeExpired
	}
	certificate, certificateReason := externalCertificateState(d)
	// The storage cooldown the dashboard renders (empty when an increase is
	// allowed now): the same NextStorageIncrease CheckStorageIncreaseWait
	// enforces, so the client never reimplements the wait.
	nextIncrease := ""
	if next := d.NextStorageIncrease(time.Now()); !next.IsZero() {
		nextIncrease = next.UTC().Format(time.RFC3339)
	}
	// ipAllowList is required in Render's schema, and reads as the database's
	// effective external access (core.EffectiveAllowList, w4/m315).
	return PostgresView{
		ID:                        d.Name,
		Name:                      d.Spec.Name,
		Plan:                      d.Spec.Plan,
		Version:                   version,
		MinorVersion:              observedMinorVersion(d, status),
		Status:                    status,
		StatusReason:              reason,
		StatusReasonCode:          reasonCode,
		DatabaseName:              dbn,
		DatabaseUser:              dbUser,
		DefaultUser:               d.Spec.DefaultCredential(d.Name),
		DiskSizeGB:                DatabaseStorageHighWater(d),
		DiskAutoscalingEnabled:    d.Spec.DiskAutoscaling,
		HighAvailabilityEnabled:   d.Spec.HighAvailability,
		HighAvailabilityRequested: d.Spec.HighAvailability,
		HighAvailabilityReady:     d.Status.HighAvailabilityEnabled,
		ReadReplicas:              replicas,
		Suspended:                 core.SuspendedEnum(d.Spec.Suspended),
		Suspenders:                suspenders,
		Role:                      RolePrimary,
		CreatedAt:                 created,
		ExpiresAt:                 expires,
		UpdatedAt:                 resourcemeta.UpdatedAt(d),
		ExternalHost:              publicExternalHost(d),
		Public:                    d.Spec.Public,
		InternalHost:              d.Status.Host,
		InternalPoolHost:          poolerInternalHost(d),
		ExternalPoolHost:          publicPoolerExternalHost(d),
		ExternalURLHost:           cmp.Or(publicExternalHost(d), d.Status.ReservedExternalHost),
		ExternalCertificate:       certificate,
		ExternalCertificateReason: certificateReason,
		IPAllowList:               core.EffectiveAllowList(d.Spec.Public, d.Spec.IPAllowList),
		PoolerEnabled:             d.Spec.Pooler,
		ConnectionPool:            connectionPoolEnum(d.Spec.Pooler),
		PasswordEncryption:        passwordEncryptionOf(d),
		BackupsEnabled:            d.Status.BackupsEnabled,
		OwnerID:                   d.Labels[core.LabelTenant],
		ProjectID:                 d.Labels[core.LabelProject],
		EnvironmentID:             id.EnvironmentPublicID(d.Labels[core.LabelEnvironment]),
		BlueprintID:               id.BlueprintPublicID(d.Labels[core.LabelBlueprint]),
		LastUpgradeRun:            upgradeRunOf(d),
		VersionUpgradeAvailable:   InPlaceUpgradeTarget(),
		HasDatadogAPIKey:          d.Spec.Datadog != nil,
		DatadogSite:               datadogSiteOf(d),
		NextStorageIncreaseAt:     nextIncrease,
	}
}

// view wraps pgView and stamps the database's region and dashboard URL onto the
// result, matching the apps.Service.view pattern so all external-facing verbs
// return the enriched shape through GraphQL and MCP as well as REST.
func (s *Service) view(d *appv1alpha1.Database) PostgresView {
	v := pgView(d)
	v.Region = resourcemeta.ResourceRegion(d)
	v.DataCenter = resourcemeta.ResourceDataCenter(d)
	v.DashboardURL = s.Metadata.DashboardURL(resourcemeta.PostgresDashboardRoute, v.ID)
	v.storage = s.storageUsage(d.Namespace, d.Labels[core.LabelTenant], d.Name)
	return v
}

// fetchDatabase resolves a Database by name through the shared core.Base seam
// (w6/m17's core.Base.AuthorizeDatabase: authorize + fetch in one call, against
// the Database's OWN workspace — the same rule apps.AuthorizeApp applies; also
// shared by internal/metrics' w3/m10 datastore-scoped metrics). Kept as a thin
// wrapper so this package's many call sites don't all need to spell
// core.Base.AuthorizeDatabase.
func (s *Service) fetchDatabase(ctx context.Context, relation, name string) (*appv1alpha1.Database, error) {
	return s.AuthorizeDatabase(ctx, relation, name)
}

// The audit verbs of the conditional placement clears, named rather than
// derived: core.RetryPlacementClear runs the authorizing fetch from a closure,
// whose name ("postgres.ClearProjectID.func1") a derived verb would record.
// They are spelled as the methods' own, which core.callerVerb derives for every
// other verb (w21/093).
const (
	AuditVerbClearProjectID     = "postgres.ClearProjectID"
	AuditVerbClearEnvironmentID = "postgres.ClearEnvironmentID"
	AuditVerbUngroup            = core.AuditVerbPostgresUngroup
)

// fetchDatabaseAs is fetchDatabase with the audit verb named by the caller, for
// a fetch that runs inside a closure.
func (s *Service) fetchDatabaseAs(ctx context.Context, verb, relation, name string) (*appv1alpha1.Database, error) {
	return s.AuthorizeDatabaseAs(ctx, verb, relation, name)
}

// fetchLiveDatabase is the by-id gate of every tenant verb: authorize +
// fetch, then treat a DeletionTimestamp as not-found so get/connection-info/
// sibling reads agree with List and with Render's GET 404 (w8/m35 /
// core.NotFoundIfDeleting). Writes use it too, a plan or settings change
// (fetchToChange, w5/m116), the lifecycle and access verbs, the writable
// console and a repeated delete (w8/366), as a service's verbs do through
// AuthorizeApp. Only the project and environment placement fan-outs keep
// fetchDatabase, so a departing database's labels can still be cleared.
func (s *Service) fetchLiveDatabase(ctx context.Context, relation, name string) (*appv1alpha1.Database, error) {
	d, err := s.fetchDatabase(ctx, relation, name)
	if err != nil {
		return nil, err
	}
	if err := core.NotFoundIfDeleting(d); err != nil {
		return nil, err
	}
	return d, nil
}

// ListPostgres returns every managed Postgres in the namespace, optionally
// narrowed to a single owning workspace — Render's `ownerId` list-filter
// contract (w6/m2/t004, labeling fixed by w6/m4/t001), mirroring
// apps.Service.List. ownerID == "" resolves to the caller's default workspace
// when the control-plane workspace resolver is enabled. A non-empty ownerID names
// the workspace to list (core.WithWorkspace), authorized+membership-checked by
// the same resolveWorkspace mechanism every other verb uses (w6/m17 —
// previously an OpenFGA-only check with no IsMember) and then filters by
// core.LabelTenant; never silently returns unscoped data for a scoped request.
func (s *Service) ListPostgres(ctx context.Context, ownerID string) ([]PostgresView, error) {
	return s.listPostgres(ctx, ownerID, false)
}

// listPostgres is ListPostgres that also lists each read replica as a row of
// its own when includeReplicas is set (w5/m1055). REST, GraphQL and MCP call it
// directly, so it names ListPostgres's verb for the audit record instead of
// reading the caller's frame.
func (s *Service) listPostgres(ctx context.Context, ownerID string, includeReplicas bool) ([]PostgresView, error) {
	ctx = core.WithWorkspace(ctx, ownerID)
	if err := s.AuthorizeAs(ctx, "postgres.ListPostgres", core.RelCanView); err != nil {
		return nil, err
	}
	tenantID := ownerID
	if tenantID == "" && s.Workspace != nil {
		var ok bool
		tenantID, ok = s.Tenant(ctx)
		if !ok {
			return []PostgresView{}, nil
		}
	}
	// Scoping is pushed into the list call itself (server-side label selector)
	// rather than fetching a namespace and filtering in memory. Under ADR043 D8
	// the selector also has to be what carries the tenant boundary: a workspace's
	// datastores live in its own namespace, so no single namespace holds them all.
	opts := s.DatastoreListOptions(tenantID)
	var list appv1alpha1.DatabaseList
	if err := s.Client.List(ctx, &list, opts...); err != nil {
		return nil, err
	}
	// The cluster-wide label list returns BOTH copies of a mid-cutover datastore
	// (the live `<ws>` one and its stale shared-namespace twin); collapse them so
	// the id appears once, from the live copy.
	items := core.DedupDatabaseTwins(list.Items)
	out := make([]PostgresView, 0, len(items))
	for i := range items {
		// Match apps.List / w3/m81: a deleting Database is absent from the list
		// the moment its deletion is accepted. By-id reads use the same
		// NotFoundIfDeleting gate (w8/m35); quota still accounts for it under
		// workspaceLimits.terminating (w6/m129).
		if !items[i].DeletionTimestamp.IsZero() {
			continue
		}
		primary := s.view(&items[i])
		out = append(out, primary)
		if includeReplicas {
			for _, r := range items[i].Spec.ReadReplicas {
				out = append(out, s.replicaView(&items[i], primary, r))
			}
		}
	}
	// Id order is this list's contract on every surface: REST pages in it
	// (StablePage), so the unpaged GraphQL and MCP lists must answer in it
	// too. The cluster-wide label list orders by namespace then name, which
	// disagrees with id order whenever a workspace's databases span the
	// shared namespace and its own (mid-cutover) — sorting here, in the one
	// verb every surface shares, keeps all of them in agreement (w2/121).
	return core.SortedByCursor(out, func(p PostgresView) string { return p.ID }), nil
}

// GetPostgres returns one managed Postgres (primary or read replica by its
// derived "<primary>-ro-<key>" id), or core.ErrNotFound.
func (s *Service) GetPostgres(ctx context.Context, name string) (PostgresView, error) {
	target, err := s.resolveLiveTarget(ctx, core.RelCanView, name)
	if err != nil {
		return PostgresView{}, err
	}
	if target.isReplica() {
		return s.viewReplica(target.db, *target.replica), nil
	}
	return s.view(target.db), nil
}

// ensureDatabaseNameAvailable enforces Render's workspace-scoped display-name
// uniqueness without coupling identity to that name. excludeID is the stable
// metadata.name of an object being renamed. Unlabelled dev objects form
// their own scope when the control-plane tenant resolver is disabled. A
// database whose deletion was accepted holds no name, as it is absent from
// every list and read (w22/079): Terraform's destroy-then-create under one
// name succeeds at once, as on Render, however long CloudNativePG's teardown
// takes.
func (s *Service) ensureDatabaseNameAvailable(ctx context.Context, tenantID, name, excludeID string) error {
	var list appv1alpha1.DatabaseList
	if err := s.Client.List(ctx, &list, s.DatastoreListOptions(tenantID)...); err != nil {
		return fmt.Errorf("checking database name: %w", err)
	}
	for i := range list.Items {
		d := &list.Items[i]
		if d.Name == excludeID || d.Labels[core.LabelTenant] != tenantID || !d.DeletionTimestamp.IsZero() {
			continue
		}
		if d.Spec.Name == name {
			return core.NewConflictError("CONFLICT",
				fmt.Sprintf("a Postgres database named %q already exists in this workspace", name), nil)
		}
	}
	return nil
}

// CountCap is the plan's cap on Postgres databases per workspace, which
// the workspace ResourceQuota enforces at admission.
var CountCap = core.CountCap{Key: store.DatabasesQuotaCountKey, Noun: "Postgres database"}

// freeDatabaseHolderFor returns the workspace's free Postgres holding the
// one-free slot (w4/m241), mid-deletion included (w6/m129). The rule lives in
// core so the Key Value copy cannot drift from this one.
func freeDatabaseHolderFor(ctx context.Context, b *core.Base, tenantID, excludeID string) (string, bool, error) {
	slots, err := freeDatabaseSlots(ctx, b, tenantID)
	if err != nil {
		return "", false, err
	}
	name, terminating := core.FreeSlotHolder(slots, excludeID)
	return name, terminating, nil
}

// freeDatabaseSlots lists the workspace's databases projected onto the
// one-free-slot rule (list order kept: the holder is the first free match).
func freeDatabaseSlots(ctx context.Context, b *core.Base, tenantID string) ([]core.FreeSlotInstance, error) {
	var list appv1alpha1.DatabaseList
	if err := b.Client.List(ctx, &list, b.DatastoreListOptions(tenantID)...); err != nil {
		return nil, fmt.Errorf("checking free Postgres limit: %w", err)
	}
	return FreeSlots(list.Items, tenantID), nil
}

// FreeSlots projects listed databases onto the one-free-slot rule, skipping
// other tenants' instances. A Blueprint judges its whole sync on this view of
// the workspace snapshot it already listed, deleting databases included.
func FreeSlots(items []appv1alpha1.Database, tenantID string) []core.FreeSlotInstance {
	return core.CollectFreeSlots(items, func(d appv1alpha1.Database) (core.FreeSlotInstance, bool) {
		if d.Labels[core.LabelTenant] != tenantID {
			return core.FreeSlotInstance{}, false
		}
		return core.FreeSlotInstance{
			Name:        d.Name,
			DisplayName: cmp.Or(d.Spec.Name, d.Name),
			Plan:        d.Spec.Plan,
			CreatedAt:   core.CreatedAt(&d),
			Terminating: !d.DeletionTimestamp.IsZero(),
		}, true
	})
}

// CheckFreeLimit refuses a free Postgres create/plan when the workspace's
// free slot is taken (w4/m241) — the shared admission every writer runs.
func CheckFreeLimit(ctx context.Context, b *core.Base, tenantID, excludeID, plan string) error {
	if plan != core.FreePlanID {
		return nil
	}
	slots, err := freeDatabaseSlots(ctx, b, tenantID)
	if err != nil {
		return err
	}
	return core.RefuseSecondFree(slots, excludeID, "Postgres database")
}

func (s *Service) refuseSecondFreeDatabase(ctx context.Context, tenantID, excludeID string) error {
	slots, err := freeDatabaseSlots(ctx, s.Base, tenantID)
	if err != nil {
		return err
	}
	return core.RefuseSecondFree(slots, excludeID, "Postgres database")
}

// rollbackSecondFreeDatabaseFor is the fallback for two free creates that both
// passed the pre-check, which only a resolver without the tenant lock allows
// (core.WithFreeSlotLock): after the CR lands, a database that another free
// one was created at or before deletes itself and reports the limit
// (core.ResolveFreeSlotRace).
func rollbackSecondFreeDatabaseFor(ctx context.Context, b *core.Base, tenantID string, mine *appv1alpha1.Database) error {
	var list appv1alpha1.DatabaseList
	if err := b.Client.List(ctx, &list, b.DatastoreListOptions(tenantID)...); err != nil {
		return nil // the create landed; a list failure must not delete it
	}
	slots := FreeSlots(list.Items, tenantID)
	keeper, mineKeeps := core.ResolveFreeSlotRace(slots, mine.Name)
	if mineKeeps {
		return nil
	}
	_ = b.Client.Delete(ctx, mine)
	return core.FreeInstanceLimitError("Postgres database", keeper.DisplayName, keeper.Terminating)
}

// CreatePostgres provisions a managed Postgres (a Database CR the operator
// projects to a CNPG Cluster).
// authorizeCreatePostgres is CreatePostgres's authorize head: the export
// class for a request that sets a Datadog key, the scoped-key grant an
// environment placement composes, then the workspace can_create check, under
// deferred allowed-write audit so a denial records at once under the create
// verb and an allowed head stays silent for the verb's own row.
// Adapters that judge arguments before calling the verb (MCP's diskSizeGb
// checks) run it first, so unauthorized callers read the authz refusal
// instead of the argument's 400.
func (s *Service) authorizeCreatePostgres(ctx context.Context, req CreatePostgresRequest) (context.Context, error) {
	if err := s.authorizeDatadogAPIKey(ctx, req.DatadogAPIKey); err != nil {
		return ctx, err
	}
	ctx = core.WithWorkspace(ctx, req.OwnerID)
	ctx = core.WithAuditVerb(core.WithDeferredAllowedWriteAudit(ctx), "postgres.CreatePostgres")
	if strings.TrimSpace(req.EnvironmentID) != "" {
		// Placing a new database into an environment composes projects.move on
		// top of postgres.manage (w34-routine/061).
		if err := s.RequireKeyGrant(ctx, core.KeyProjectsMove); err != nil {
			return ctx, err
		}
	}
	if err := s.Authorize(ctx, core.RelCanCreate); err != nil {
		return ctx, err
	}
	return ctx, nil
}

func (s *Service) CreatePostgres(ctx context.Context, req CreatePostgresRequest) (PostgresView, error) {
	ctx, err := s.authorizeCreatePostgres(ctx, req)
	if err != nil {
		return PostgresView{}, err
	}
	if req.invalid != nil {
		return PostgresView{}, req.invalid
	}
	// Render's create judges the name, the version, the plan, the allow
	// list, then the region (read live 2026-12-25 and 2026-12-26, w6/400,
	// w6/m1169, w6/424; through its MCP create_postgres, w6/415, w6/426).
	if err := checkCreateName(req.Name, req.renderCreate); err != nil {
		return PostgresView{}, err
	}
	if err := checkCreateVersion(req.Version, req.renderCreate); err != nil {
		return PostgresView{}, err
	}
	if req.Plan != "" && !postgresPlanKnown(req.Plan) {
		return PostgresView{}, UnsupportedPlanError()
	}
	if err := core.ValidateAllowList(req.IPAllowList); err != nil {
		return PostgresView{}, err
	}
	if err := resourcemeta.CheckSentRegion(req.Region, req.regionSent); err != nil {
		return PostgresView{}, err
	}
	req.Plan = tiers.Postgres.CanonicalID(req.Plan)
	if req.Plan == "" {
		// An omitted plan is the catalog default (free): spell it out before
		// every gate below, so the one-free pre-check, the tenant lock, the
		// in-create holder check and the stored spec all see the free plan
		// the operator, billing and the CRD default already resolve it to.
		// Without this a plan-less create slipped past the one-free rule
		// while running (and reading back) as free.
		req.Plan = tiers.Postgres.Default().ID
	}
	// The environment, after the region and before databaseName (read live
	// 2026-12-26, w6/425).
	tenantID, tenantOK := s.Tenant(ctx)
	environment, err := core.ResolveEnvironmentForCreate(ctx, s.Environments, req.EnvironmentID, tenantID)
	if err != nil {
		return PostgresView{}, err
	}
	if err := req.validatePhysicalIdentifiers(); err != nil {
		return PostgresView{}, err
	}
	if req.ParameterOverrides != nil {
		return PostgresView{}, parameterOverridesRetiredError()
	}
	pooler, err := resolvePooler(req.Pooler, req.ConnectionPool)
	if err != nil {
		return PostgresView{}, err
	}
	if err := s.ensureDatabaseNameAvailable(ctx, tenantID, req.Name, ""); err != nil {
		return PostgresView{}, err
	}
	if req.EnableHighAvailability {
		if err := CheckHighAvailabilityPlan(req.Plan); err != nil {
			return PostgresView{}, err
		}
	}
	// Render's postgres object requires version, so a GraphQL create that
	// names none stores (and answers) the major the operator will run.
	version := cmp.Or(ptr.Deref(req.Version, ""), appv1alpha1.DefaultPostgresVersion)
	d := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: id.New(id.Postgres), Namespace: s.TenantNamespace(tenantID)},
		Spec: appv1alpha1.DatabaseSpec{
			Name:             req.Name,
			DatabaseName:     req.DatabaseName,
			DatabaseUser:     req.DatabaseUser,
			Plan:             req.Plan,
			Version:          version,
			StorageGB:        req.DiskSizeGB,
			DiskAutoscaling:  req.EnableDiskAutoscaling,
			Public:           req.Public,
			IPAllowList:      core.AllowListToSpec(req.IPAllowList),
			Pooler:           pooler != nil && *pooler,
			HighAvailability: req.EnableHighAvailability,
			ReadReplicas:     readReplicaSpecs(nil, req.ReadReplicas),
		},
	}
	// A dry run answers a generated name too, which the real create draws
	// again, as it draws the id again.
	NameNewDatabase(&d.Spec)
	if err := CheckNewDatabase(d.Spec); err != nil {
		return PostgresView{}, err
	}
	datadog, err := resolveDatadog(d.Name, nil, datadogKeyField, req.DatadogAPIKey, req.DatadogSite)
	if err != nil {
		return PostgresView{}, err
	}
	if err := refuseDatadogRoleConflict(d, datadogKeyField, datadog); err != nil {
		return PostgresView{}, err
	}
	datadog.apply(d)
	// Stamp both the tenant label (ownerId scoping — pgView/ListPostgres read
	// this) and the workspace label (so the database controller can propagate
	// it to CNPG pod metadata for same-workspace NetworkPolicy selectors,
	// docs/ADR022-tenant-isolation.md), mirroring the App CR dual-stamp
	// (store/reconciler.go's stampLabels). Skip when the store is off (no resolver).
	if tenantOK {
		d.Labels = core.TenantLabels(tenantID)
	}
	// Newborn members inherit the environment's inbound-IP layer (w4/m28).
	d.Spec.EnvironmentIPAllowList = core.ApplyGrouping(d, environment)
	// The billing gate is read-only, so it runs before the dry-run return: a
	// preview refuses (402) exactly what the real create would (w8/045).
	if err := s.RequirePlanBilling(ctx, tenantID, req.Plan); err != nil {
		return PostgresView{}, err
	}
	if req.Plan == core.FreePlanID {
		if err := s.refuseSecondFreeDatabase(ctx, tenantID, ""); err != nil {
			return PostgresView{}, err
		}
	}
	// Every newborn inherits its workspace's inbound-IP layer (w9/m388).
	if d.Spec.WorkspaceIPAllowList, err = s.WorkspaceIPLayer(ctx, tenantID); err != nil {
		return PostgresView{}, err
	}
	now := s.Now()
	resourcemeta.StampRegion(d, req.Region)
	resourcemeta.Touch(d, now)
	// Dry-run: the exact object the real create writes, through admission
	// without persisting it (w5/m116), so the plan's count cap and the CRD's
	// rules refuse a preview exactly as they refuse the real create.
	if req.DryRun {
		if err := s.DryRunCreate(ctx, d); err != nil {
			return PostgresView{}, CountCap.CreateError(err)
		}
		d.CreationTimestamp = metav1.NewTime(now.UTC())
		return s.view(d), nil
	}
	create := func(ctx context.Context) error {
		if req.Plan == core.FreePlanID {
			if err := s.refuseSecondFreeDatabase(ctx, tenantID, ""); err != nil {
				return err
			}
		}
		return CreateResource(ctx, s.Base, tenantID, d)
	}
	if err := core.WithFreeSlotLock(ctx, s.Workspace, tenantID, req.Plan == core.FreePlanID, create); err != nil {
		return PostgresView{}, err
	}
	if err := s.SettleNewMember(ctx, s.Environments, d, d.Spec.EnvironmentIPAllowList); err != nil {
		return PostgresView{}, err
	}
	// The key's Secret is owned by the database, so it is written once the
	// database exists. Without its key the agent cannot start, so a database
	// whose key could not be stored is not left behind.
	if err := s.writeDatadogAPIKey(ctx, d, datadog); err != nil {
		return PostgresView{}, s.RollbackCreate(ctx, d, err)
	}
	s.RecordDatabaseEffect(ctx, d, core.DatabaseCreated)
	return s.view(d), nil
}

// CreateResource writes d, the create every Postgres takes — interactive or
// from a Blueprint (w5/m126). A freshly minted workspace's tea-* namespace may
// not exist yet (the NamespaceReconciler only converges it on its resync
// tick), so it is ensured before the CR lands there (w2/026). A free create's
// caller holds the tenant lock around it (core.WithFreeSlotLock), which makes
// the one-free check here sound; it takes no lock itself, since the lock is
// not re-entrant.
func CreateResource(ctx context.Context, b *core.Base, tenantID string, d *appv1alpha1.Database) error {
	if err := b.EnsureWorkspaceNamespace(ctx, tenantID); err != nil {
		return err
	}
	if d.Spec.Plan == "" {
		d.Spec.Plan = tiers.Postgres.Default().ID
	}
	// The one-free rule lives here as well as in CreatePostgres' pre-check so
	// a Blueprint apply cannot bypass it (w4/m241).
	if d.Spec.Plan == core.FreePlanID {
		if name, terminating, err := freeDatabaseHolderFor(ctx, b, tenantID, d.Name); err != nil {
			return err
		} else if name != "" {
			return core.FreeInstanceLimitError("Postgres database", name, terminating)
		}
	}
	if err := b.Client.Create(ctx, d); err != nil {
		if apierrors.IsAlreadyExists(err) {
			return fmt.Errorf("%w: generated Postgres id collision; retry the request", core.ErrConflict)
		}
		// The per-namespace ResourceQuota is what enforces the plan's Postgres
		// cap now that the CR lands in `<ws>` (ADR043 D8, closing w3/010), and
		// the CRD's own rules refuse an invalid field. Both come back in the
		// API's terms, or the caller sees a raw admission message about a
		// Kubernetes object they have no concept of.
		return CountCap.CreateError(err)
	}
	if d.Spec.Plan == core.FreePlanID {
		return rollbackSecondFreeDatabaseFor(ctx, b, tenantID, d)
	}
	return nil
}

// recordDatabaseAllowedWrite records one deferred allowed-write audit row for
// a Database verb once its guards and write have succeeded. Respects callers
// that already deferred allowed-write auditing on ctx.
func (s *Service) recordDatabaseAllowedWrite(ctx context.Context, verb, relation string, d *appv1alpha1.Database) {
	if core.DefersAllowedWriteAudit(ctx) {
		return
	}
	s.RecordAllowedWrite(ctx, verb, relation,
		cmp.Or(d.Labels[core.LabelTenant], core.DefaultTenant), core.DatabaseTarget(d.Name), d.Spec.Name)
}

// DeletePostgres removes a managed Postgres (cascades the CNPG Cluster, PVC,
// Secret and any external route via owner refs).
func (s *Service) DeletePostgres(ctx context.Context, name string) error {
	d, err := s.fetchPrimaryOnlyDatabase(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, name)
	if err != nil {
		return err
	}
	if err := s.requireUnprotected(ctx, d, "delete"); err != nil {
		return err
	}
	// codex round-9 #7: deletion is irreversible — reassert can_create uncached
	// immediately before the CR delete, so a revocation inside PositiveTTL
	// cannot ride a cached positive to destroy the database.
	if err := s.AuthorizeDatabaseFresh(ctx, core.RelCanCreate, d); err != nil {
		return err
	}
	if err := s.deleteDatabase(ctx, d); err != nil {
		return err
	}
	s.recordDatabaseAllowedWrite(ctx, "postgres.DeletePostgres", core.RelCanCreate, d)
	return nil
}

// deleteDatabase is every Postgres delete after its authorization: the user's
// DeletePostgres and the free-expiry sweeper's (w8/m126).
func (s *Service) deleteDatabase(ctx context.Context, d *appv1alpha1.Database, opts ...client.DeleteOption) error {
	// Recorded first, and required: once the CR is gone the meters cannot
	// find the hours it still ran (w4/m173). A record for a delete that then
	// fails only re-meters hours the live pass also writes, idempotently.
	if r, ok := store.RetiredDatastoreFor(d); ok && s.Retirements != nil {
		if err := s.Retirements.RecordRetiredUsageResource(ctx, r); err != nil {
			return core.HideCause(fmt.Errorf("%w: could not retain %s's usage before deleting it; retry", core.ErrUnavailable, d.Name), err)
		}
	}
	if err := s.Client.Delete(ctx, d, opts...); err != nil {
		return err
	}
	gone := []string{d.Name}
	for _, r := range d.Spec.ReadReplicas {
		gone = append(gone, core.ReadReplicaID(d.Name, r.IDKey()))
	}
	s.removeLogStreamOverrides(ctx, d, gone...)
	return nil
}

// InternalConnection is a database's default credential on its private
// network address: what databaseConnectionInfo's internal string carries and
// what the admin apps a database deploys connect with (ADR009 § Admin apps).
type InternalConnection struct {
	// Host is the operator's canonical in-cluster host (Status.Host), ""
	// until the Database has reconciled.
	Host     string
	User     string
	Password string
	Database string
}

// Port is the port every database serves on its private address.
const Port = 5432

// InternalConnectionOf reads d's internal connection from its connection
// Secret (ConnectionSecret).
func InternalConnectionOf(d *appv1alpha1.Database, sec *corev1.Secret) InternalConnection {
	return InternalConnection{
		Host:     d.Status.Host,
		User:     string(sec.Data["username"]),
		Password: string(sec.Data["password"]),
		Database: string(sec.Data["dbname"]),
	}
}

// URL is the connection as a postgresql:// URI, Render's internal
// connection string.
func (c InternalConnection) URL() string {
	return fmt.Sprintf("postgresql://%s:%s@%s:%d/%s", c.User, c.Password, c.Host, Port, c.Database)
}

// PostgresConnectionInfo assembles the internal + external connection strings
// from CNPG's generated "<id>-app" Secret (the only place the password is
// surfaced, to an authenticated caller).
func (s *Service) PostgresConnectionInfo(ctx context.Context, name string) (PostgresConnectionInfo, error) {
	target, err := s.resolveLiveTarget(ctx, core.RelCanViewSensitive, name)
	if err != nil {
		return PostgresConnectionInfo{}, err
	}
	d := target.db
	sec, err := s.databaseSecret(ctx, d)
	if err != nil {
		return PostgresConnectionInfo{}, err
	}
	// codex round-8 #8: the connection strings ARE the password — re-assert
	// can_view_sensitive uncached before assembling them, so a revocation inside
	// PositiveTTL cannot surface one last credential.
	if err := s.AuthorizeDatabaseFresh(ctx, core.RelCanViewSensitive, d); err != nil {
		return PostgresConnectionInfo{}, err
	}
	// In a protected environment only an Admin views the password and the
	// connection URLs (render.com/docs/projects; w4/m594).
	if err := s.requireUnprotected(ctx, d, core.VerbViewCredentials); err != nil {
		return PostgresConnectionInfo{}, err
	}
	if target.isReplica() {
		return s.replicaConnectionInfo(ctx, d, sec, *target.replica)
	}
	externalHost := publicExternalHost(d)
	if d.Spec.Public && externalHost == "" {
		return PostgresConnectionInfo{}, fmt.Errorf(
			"%w: Postgres %q has public access enabled, but this installation has no external endpoint for Postgres",
			core.ErrUnavailable, d.Name)
	}
	// While the endpoints present CNPG's generated certificate, a public
	// database's external strings pin sslmode=verify-full, which no client can
	// satisfy without the cluster's private server CA — so the CA is part of
	// the external edge being ready, exactly like ExternalHost above. Fail
	// actionably rather than hand out an external URL that cannot connect
	// (w4/m95); never downgrade the TLS mode instead. A publicly trusted
	// certificate needs no CA from us (externalURLQuery).
	tlsQuery := externalURLQuery(d)
	serverCA := ""
	if d.Spec.Public && tlsQuery != "" {
		serverCA, err = s.serverCACertificate(ctx, d)
		if err != nil {
			return PostgresConnectionInfo{}, err
		}
	}
	conn := InternalConnectionOf(d, sec)
	user, pass, dbn := conn.User, conn.Password, conn.Database
	// Build the internal URI from the operator's canonical host (w6/m93), as
	// Key Value derives its connection string from Status.Host: the bare
	// "<id>-a", Render's `dpg-<id>-a`, once CNPG serves it (w22/072), and the
	// -rw Service's ".svc" host before. An unreconciled Database with no
	// Status.Host yet keeps the Secret's value, so a pre-reconcile read never
	// answers a hostless URI.
	internal := string(sec.Data["uri"])
	if conn.Host != "" {
		internal = conn.URL()
	}

	// The command names the same canonical private host as the internal
	// string (w6/m93): the bare "<id>-a" once CNPG serves it (w22/072), else
	// the -rw Service's namespaced host. The bare host resolves wherever the
	// internal string does — inside the workspace's namespace, where this
	// command runs — and the external forms above cover anywhere else.
	psqlHost := cmp.Or(conn.Host, fmt.Sprintf("%s-rw.%s.svc", d.Name, d.Namespace))
	info := PostgresConnectionInfo{
		Password:                 pass,
		InternalConnectionString: internal,
		PSQLCommand: fmt.Sprintf("PGPASSWORD=%s psql -h %s -U %s %s",
			pass, psqlHost, user, dbn),
	}
	switch {
	case externalHost != "":
		applyExternalConnectionInfo(d, &info, conn, externalHost, tlsQuery, serverCA)
	case !d.Spec.Public && d.Status.ReservedExternalHost != "":
		// Render answers the external string and a psql command over it for
		// every database, one whose allow list admits nothing included
		// (w9/140). The reserved host is the name the database is served on
		// once public, and pg-sni-proxy routes no private database, so the
		// edge refuses it from every source until a rule makes it public. No
		// endpoint presents a certificate meanwhile, so the strings take
		// Render's exact shape: the one production answers once the public
		// certificate is issued.
		info.ExternalConnectionString = fmt.Sprintf(
			"postgresql://%s:%s@%s:5432/%s", user, pass, d.Status.ReservedExternalHost, dbn)
		info.PSQLCommand = renderPSQLCommand(user, pass, d.Status.ReservedExternalHost, dbn)
	}
	// Pooled strings: same credentials, routed through the PgBouncer pooler.
	// The hosts come straight from status (the operator's contract) — the backend
	// doesn't recompute CNPG's Service naming. Each is omitted until reconciled
	// and cleared immediately when spec.pooler turns false (w36/m842 t002).
	if poolHost := poolerInternalHost(d); poolHost != "" {
		info.InternalConnectionPoolString = fmt.Sprintf(
			"postgresql://%s:%s@%s:%d/%s", user, pass, poolHost, appv1alpha1.PoolerPort, dbn)
	}
	// The external pooled string stays on 5432, the port the edge serves: the
	// pooler is reached by its -pool host (a signed-off difference, ADR018).
	// Like every routed host it is answered only while public and pooled, so a
	// database turned private or unpooled stops naming it before the operator's
	// next pass clears it (w9/140, w36/m842 t002).
	if poolHost := publicPoolerExternalHost(d); poolHost != "" {
		info.ExternalConnectionPoolString = fmt.Sprintf(
			"postgresql://%s:%s@%s:5432/%s%s",
			user, pass, poolHost, dbn, tlsQuery)
	}
	// Per-replica read-only connection strings: each replica's own instance
	// and PgBouncer (w6/m467), inside or through the external SNI. Iterated
	// from spec.readReplicas so deleted replicas disappear immediately before
	// operator status catches up (w36/m842 t002).
	if len(d.Spec.ReadReplicas) > 0 && len(d.Status.ReadReplicaStatuses) > 0 {
		rcs := make([]ReplicaConnectionStrings, 0, len(d.Spec.ReadReplicas))
		for _, r := range d.Spec.ReadReplicas {
			if rs := core.ReadReplicaStatus(d, r.IDKey()); rs != nil {
				rcs = append(rcs, replicaConnectionStrings(d, r.Name, *rs, conn, tlsQuery))
			}
		}
		if len(rcs) > 0 {
			info.ReadReplicaConnectionStrings = rcs
		}
	}
	s.RecordSecretsViewed(ctx, core.AuditVerbViewConnectionInfo, d.Labels[core.LabelTenant], core.DatabaseTarget(d.Name), d.Spec.Name)
	return info, nil
}

// applyExternalConnectionInfo populates the external URL, psql command,
// private CA bundle, and certificate state shared by primary and replica
// connection-info reads.
func applyExternalConnectionInfo(d *appv1alpha1.Database, info *PostgresConnectionInfo, conn InternalConnection, externalHost, tlsQuery, serverCA string) {
	info.ExternalConnectionString = fmt.Sprintf(
		"postgresql://%s:%s@%s:5432/%s%s",
		conn.User, conn.Password, externalHost, conn.Database, tlsQuery)
	if tlsQuery == "" {
		info.PSQLCommand = renderPSQLCommand(conn.User, conn.Password, externalHost, conn.Database)
	} else {
		info.PSQLCommand = fmt.Sprintf("PGPASSWORD=%s psql 'host=%s port=5432 dbname=%s user=%s sslmode=verify-full'",
			conn.Password, externalHost, conn.Database, conn.User)
	}
	info.ServerCACertificate = serverCA
	info.ExternalCertificate, info.ExternalCertificateReason = externalCertificateState(d)
}

// renderPSQLCommand is Render's psqlCommand over an external host, as its
// recorded connection-info reads spell it, port included (Terraform provider
// cassettes at 06af456).
func renderPSQLCommand(user, pass, host, dbn string) string {
	return fmt.Sprintf("PGPASSWORD=%s psql -h %s -p 5432 -U %s %s", pass, host, user, dbn)
}

// externalURLQuery is the query every external connection string of d ends
// with: empty or "?sslmode=verify-full". It follows the certificate the public
// endpoints actually present (status.externalCertificate, written by the
// operator only once CNPG serves it).
//
// Publicly trusted (w2/m245): Render's exact external URL, which carries no
// sslmode. libpq's default (prefer) negotiates TLS, and the SNI proxy accepts
// nothing else, so the session is always encrypted. The alternatives were
// weighed and rejected: sslmode=verify-full alone makes libpq demand
// ~/.postgresql/root.crt even for a public chain (the 2026-10-24 production
// failure); adding sslrootcert=system works only on libpq >= 16 — older psql
// reads "system" as a file name and fails, and node-postgres, pgjdbc and
// Prisma either read it as a path or reject verify-full outright. A copied URL
// that fails on the tools teams bring from Render is the divergence this
// milestone removes, so Render's shape wins (AGENTS.md Render parity). A
// client that wants hostname verification adds its own verify-full against
// its system roots, and the certificate now satisfies it.
//
// CNPG's generated certificate (feature off, or still issuing): keep
// sslmode=verify-full, verified against the serverCaCertificate this read
// serves (w4/m95). Its private CA authenticates nothing a stock client trusts,
// so dropping verification there would only hide an interception.
func externalURLQuery(d *appv1alpha1.Database) string {
	if d.Status.ExternalCertificate == appv1alpha1.DBExternalCertificatePubliclyTrusted {
		return ""
	}
	return "?sslmode=verify-full"
}

// publicExternalHost is the host a public d is routed on: the one the operator
// recorded, and until its next pass records it, the reserved host that pass
// copies. Render answers connection info for every database at any time, so
// turning access on never refuses it in between (w32/126). Empty for a private
// database, and where the platform has no database domain.
func publicExternalHost(d *appv1alpha1.Database) string {
	if !d.Spec.Public {
		return ""
	}
	return cmp.Or(d.Status.ExternalHost, d.Status.ReservedExternalHost)
}

// poolerInternalHost is the in-cluster host PgBouncer answers on while d has
// pooling enabled: the private host once the operator serves PgBouncer there,
// so the pooled URL is the direct one on 6432 as on Render (w6/m1095). It is
// empty once spec.pooler turns false (even before the operator clears
// status.poolerHost, w36/m842 t002).
func poolerInternalHost(d *appv1alpha1.Database) string {
	if !d.Spec.Pooler {
		return ""
	}
	return d.Status.PoolerHost
}

// publicPoolerExternalHost is the pooler's routed host while d is public and
// pooled, and empty while it is private or unpooled, as connection info
// answers it.
func publicPoolerExternalHost(d *appv1alpha1.Database) string {
	if !d.Spec.Public || !d.Spec.Pooler {
		return ""
	}
	return d.Status.PoolerExternalHost
}

// externalCertificateState is d's externalCertificate and its reason: absent
// for a private database, one with no external host, and where no public
// issuer manages a certificate (status.externalCertificate empty).
func externalCertificateState(d *appv1alpha1.Database) (state, reason string) {
	if publicExternalHost(d) == "" || d.Status.ExternalCertificate == "" {
		return "", ""
	}
	return core.PublicCertificateState(d.Status.Conditions,
		d.Status.ExternalCertificate == appv1alpha1.DBExternalCertificatePubliclyTrusted)
}

// serverCACertificate reads the CNPG cluster's generated server CA for this
// Database — the "<cluster>-ca" Secret CNPG maintains beside the cluster in the
// Database's own namespace (the operator leaves CNPG's default CA in place and
// only adds public SNI SANs, so this name is the deployed topology's single
// trust root for the primary, pooler, and replica endpoints alike). Returns
// strictly re-encoded PEM CERTIFICATE blocks: a missing Secret is an actionable
// retry, and malformed material or anything that is not a certificate — a
// private key above all — is refused rather than served.
func (s *Service) serverCACertificate(ctx context.Context, d *appv1alpha1.Database) (string, error) {
	var sec corev1.Secret
	if err := s.Client.Get(ctx, client.ObjectKey{Namespace: d.Namespace, Name: d.Name + "-ca"}, &sec); err != nil {
		if apierrors.IsNotFound(err) {
			return "", fmt.Errorf(
				"%w: Postgres %q server CA is not provisioned yet; retry shortly",
				core.ErrUnavailable, d.Name)
		}
		return "", fmt.Errorf("reading Postgres %q server CA: %w", d.Name, err)
	}
	bundle, err := certificateOnlyPEM(sec.Data["ca.crt"])
	if err != nil {
		return "", core.HideCause(fmt.Errorf("%w: Postgres %q server CA is malformed", core.ErrUnavailable, d.Name), err)
	}
	return bundle, nil
}

// certificateOnlyPEM validates raw as one or more PEM CERTIFICATE blocks and
// re-encodes exactly those blocks, so the returned bundle cannot carry a key,
// headers, or trailing bytes regardless of what the source Secret held.
func certificateOnlyPEM(raw []byte) (string, error) {
	var out strings.Builder
	rest := raw
	blocks := 0
	for {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		if block == nil {
			break
		}
		if block.Type != "CERTIFICATE" {
			// Deliberately does not echo the block type: naming what sits in
			// the Secret would describe non-certificate material to the caller.
			return "", fmt.Errorf("unexpected non-certificate block")
		}
		if _, err := x509.ParseCertificate(block.Bytes); err != nil {
			return "", fmt.Errorf("invalid certificate: %w", err)
		}
		blocks++
		if err := pem.Encode(&out, &pem.Block{Type: "CERTIFICATE", Bytes: block.Bytes}); err != nil {
			return "", err
		}
	}
	if blocks == 0 {
		return "", fmt.Errorf("no certificate material")
	}
	return out.String(), nil
}

// SetPlan changes the managed Postgres database's instance type (spec.plan).
// Unknown plans are rejected before any write (the caller maps core.ErrBadRequest
// to 400/a GraphQL error, listing the valid plans). A plan change resizes the
// CNPG Cluster's pod resources on the next operator reconcile — same cost as any
// rolling update.
func (s *Service) SetPlan(ctx context.Context, name, plan string) (PostgresView, error) {
	return s.setPlan(ctx, name, plan, false)
}

// SetPlanDryRun is SetPlan stopped before its first write (w5/m116): the same
// checks, ending in a server-side dry-run of the patch, and the view that patch
// would produce. It needs only can_view (fetchToChange).
func (s *Service) SetPlanDryRun(ctx context.Context, name, plan string) (PostgresView, error) {
	return s.setPlan(ctx, name, plan, true)
}

func (s *Service) setPlan(ctx context.Context, name, plan string, dryRun bool) (PostgresView, error) {
	ctx, d, err := s.fetchToChange(ctx, name, dryRun)
	if err != nil {
		return PostgresView{}, err
	}
	if err := RefuseRecoveryFailed(d); err != nil {
		return PostgresView{}, err
	}
	plan = tiers.Postgres.CanonicalID(plan)
	if _, ok := tiers.Postgres.ByID(plan); !ok {
		return PostgresView{}, UnknownPlanError()
	}
	if err := checkPostgresPatchAdmission(d, PostgresPatch{Plan: &plan}); err != nil {
		return PostgresView{}, err
	}
	if err := s.requirePlanChangeBilling(ctx, d, plan, false); err != nil {
		return PostgresView{}, err
	}
	from := d.Spec.Plan
	view, err := s.patchDatabaseToPlan(ctx, d, plan, func(d *appv1alpha1.Database) {
		d.Spec.Plan = plan
	}, dryRun)
	if err != nil || dryRun {
		return view, err
	}
	// Recorded even when from == plan, matching apps' SetPlan precedent: the
	// verb names the call the caller made and the equal pair shows nothing
	// changed — never the Update* verb of a call they didn't make (w10/m5).
	s.RecordDatabasePlanChanged(ctx, d, from, plan)
	return view, nil
}

// fetchToChange fetches name for a verb that changes its settings. The real
// call authorizes can_create, as every datastore setting needs (w9/m619),
// deferring its allowed audit row to the write. Its dry-run authorizes
// can_view, so a viewer can still preview, and shows billing refusals only to
// a caller who holds can_create (core.PreviewOf). A database being deleted is
// not found either way.
func (s *Service) fetchToChange(ctx context.Context, name string, dryRun bool) (context.Context, *appv1alpha1.Database, error) {
	ctx, target, err := s.fetchTargetToChange(ctx, name, dryRun)
	if err != nil {
		return ctx, nil, err
	}
	if target.isReplica() {
		return ctx, nil, ReplicaPrimaryOnlyError(target.db.Name, name)
	}
	return ctx, target.db, nil
}

// fetchTargetToChange is fetchToChange for a Postgres or one of its read
// replicas, which a rename changes (renameReadReplica).
func (s *Service) fetchTargetToChange(ctx context.Context, name string, dryRun bool) (context.Context, resolvedTarget, error) {
	if !dryRun {
		ctx = core.WithDeferredAllowedWriteAudit(ctx)
		target, err := s.resolveLiveTarget(ctx, core.RelCanCreate, name)
		return ctx, target, err
	}
	target, err := s.resolveLiveTarget(ctx, core.RelCanView, name)
	if err != nil {
		return ctx, target, err
	}
	return s.PreviewOf(ctx, target.db.Labels, core.RelCanCreate), target, nil
}

// PostgresPatch is the mutable-field set for PATCH /v1/postgres/{id} — Render's
// "only the fields you pass are changed" semantics (nil = leave unchanged,
// mirroring the pointer fields on the CLI's generated PostgresPATCHInput).
type PostgresPatch struct {
	Name *string
	// DatadogAPIKey and DatadogSite set, move or remove the database's
	// Datadog monitoring (resolveDatadog): an empty key removes it, and any
	// change restarts the database, as Render's PATCH does.
	DatadogAPIKey          *string
	DatadogSite            *string
	Plan                   *string
	Version                *string
	DiskSizeGB             *int32
	EnableDiskAutoscaling  *bool
	EnableHighAvailability *bool
	// Pooler toggles the PgBouncer pooler (the CNPG Pooler mechanism reconciles
	// both directions). ConnectionPool is Render's enum alias ("pgbouncer" |
	// "none"), resolved against Pooler inside updatePostgres after authorization
	// so unauthorized callers get 403/404 before validation and explicit "" is
	// rejected (w2/024, w36/m843 t003/t005).
	Pooler         *bool
	ConnectionPool *string
	// IPAllowList controls external access: nil preserves intent, a nonempty
	// list publishes for those sources, and an empty list withdraws the public
	// endpoint (Render's --clear-ip-allow-list). Internal access is unaffected.
	// IPAllowListCidrs is MCP's plain-CIDR alias, resolved after authorization.
	IPAllowList      *[]core.IPAllowListEntry
	IPAllowListCidrs *[]string
	// ParameterOverrides is carried only so validate() can refuse it by name
	// (w2/066): any non-nil value, an empty map included, is a 400.
	ParameterOverrides *map[string]string
	// Public is a Bex override and wins over IPAllowList when both are present.
	// Explicit true with an empty list preserves unrestricted external access;
	// false withdraws the endpoint while retaining any rules. Nil alone leaves
	// existing intent untouched, including legacy public/empty resources.
	Public *bool
	// ReadReplicas replaces the named replica set (Render's
	// postgresPATCHInput.readReplicas): nil leaves it unchanged, an empty
	// slice removes every replica. CheckDatabaseAdmission judges the patched
	// set, names included, exactly as it judges a create.
	ReadReplicas *[]ReadReplicaInput
	// PasswordEncryption is Render's postgresPATCHInput.passwordEncryption
	// (w2/106): SCRAM switches the default for future password changes to
	// scram-sha-256 (switchToSCRAM), and any other value is refused by name.
	PasswordEncryption *string

	// datadog is DatadogAPIKey and DatadogSite resolved against the database
	// (updatePostgres), which apply sets.
	datadog *datadogChange
}

// validate checks every field present in the patch (plan enum, CIDR syntax)
// before any write, for an update and its dry-run alike (checkUpdate).
func (patch PostgresPatch) validate() error {
	if patch.Name != nil {
		if err := core.CheckDatastoreName(*patch.Name); err != nil {
			return err
		}
	}
	if patch.Plan != nil {
		if _, ok := tiers.Postgres.ByID(tiers.Postgres.CanonicalID(*patch.Plan)); !ok {
			return UnknownPlanError()
		}
	}
	if patch.Version != nil && !postgresVersionKnown(*patch.Version) {
		return UnknownVersionError()
	}
	if patch.DiskSizeGB != nil && *patch.DiskSizeGB <= 0 {
		return fmt.Errorf("%w: diskSizeGB must be greater than zero", core.ErrBadRequest)
	}
	if patch.IPAllowList != nil {
		if err := core.ValidateAllowList(*patch.IPAllowList); err != nil {
			return err
		}
	}
	// Retired field (w2/066): refused by name on every update surface — REST
	// PATCH and MCP update_postgres both reach UpdatePostgres, which calls this
	// before applying anything. No caller writes d.Spec.Parameters any more:
	// only the switch to SCRAM declares password_encryption (switchToSCRAM),
	// and a recovery still carries the source's set (tenantParameters).
	if patch.ParameterOverrides != nil {
		return parameterOverridesRetiredError()
	}
	if patch.PasswordEncryption != nil && !requestsSCRAM(*patch.PasswordEncryption) {
		return passwordEncryptionUnsupportedError()
	}
	return nil
}

// DatabaseStorageHighWater is the floor a storage resize may not go below: the
// largest of the plan's included storage, the requested size, and the size
// already allocated. Exported because the Blueprint apply path in internal/apps
// enforces the same grow-only rule and must not drift from it — and the
// user-facing disk_capacity metric (metrics.DatastoreMetrics) reports the same
// value, so both route through tiers.Postgres.EffectiveStorageGB, the single
// source of truth for a datastore's logical/billed disk size.
func DatabaseStorageHighWater(d *appv1alpha1.Database) int32 {
	return tiers.Postgres.EffectiveStorageGB(d.Spec.Plan, d.Spec.StorageGB, d.Status.AllocatedStorageGB)
}

// Render's storage contract (w2/m317, render.com/docs/postgresql-creating-connecting):
// a new database takes "1 GB or any multiple of 5 GB", an increase is "any
// multiple of 5 GB greater than the current storage capacity", and "after you
// increase a database's storage, you can't increase it again for 6 hours"
// (appv1alpha1.StorageIncreaseWait, which disk autoscaling waits too).
const storageStepGB = 5

func storageStepError(message string, requested int32) error {
	return core.NewBadRequestError("POSTGRES_STORAGE_STEP_INVALID", message,
		map[string]any{"field": "diskSizeGB", "diskSizeGB": requested, "stepGB": storageStepGB})
}

// CheckNewDatabase is CheckDatabaseAdmission for a database a caller asks to
// create (the create API and Blueprint): an explicit diskSizeGB must be 1 GB
// or a multiple of 5 GB. A restore keeps its source's size, so recovery runs
// CheckDatabaseAdmission alone.
func CheckNewDatabase(spec appv1alpha1.DatabaseSpec) error {
	// High availability needs a plan that can run a second instance (w8/m43),
	// the same refusal the create API runs before this admission — so every
	// Blueprint create path sharing this admission refuses a standby on an
	// incapable plan, including the create default an omitted plan carries.
	if spec.HighAvailability {
		if err := CheckHighAvailabilityPlan(spec.Plan); err != nil {
			return err
		}
	}
	if spec.StorageGB > 1 && spec.StorageGB%storageStepGB != 0 {
		return storageStepError(fmt.Sprintf("diskSizeGB must be 1 GB or a multiple of %d GB, got %d", storageStepGB, spec.StorageGB), spec.StorageGB)
	}
	return CheckDatabaseAdmission(nil, spec)
}

// DatabaseStorageBaseline is the size a requested diskSizeGB is judged
// against: the plan floor in effect after the write, the current requested
// size, and the operator-allocated high-water, whichever is largest. A plan
// change that raises the plan's included storage is a plan change, not a
// caller-requested resize (SetPlan neither gates nor stamps it), so the
// grow-only floor, the step rule, the 6-hour wait and the increase stamp all
// measure only what the caller asked beyond the new floor. With the plan
// unchanged it is exactly DatabaseStorageHighWater.
func DatabaseStorageBaseline(d *appv1alpha1.Database, planID string) int32 {
	return tiers.Postgres.EffectiveStorageGB(tiers.Postgres.CanonicalID(planID), d.Spec.StorageGB, d.Status.AllocatedStorageGB)
}

// patchPlanID is the plan a patch leaves the database on: the patch's plan,
// or the stored one when the patch names none.
func patchPlanID(d *appv1alpha1.Database, patch PostgresPatch) string {
	if patch.Plan != nil {
		return *patch.Plan
	}
	return d.Spec.Plan
}

func validateDatabaseStorageResize(d *appv1alpha1.Database, planID string, requested *int32) error {
	if requested == nil {
		return nil
	}
	baseline := DatabaseStorageBaseline(d, planID)
	if *requested < baseline {
		return fmt.Errorf("%w: Postgres storage is grow-only: requested %d GB is below the allocated %d GB", core.ErrBadRequest, *requested, baseline)
	}
	// Only an increase takes the step: an unchanged legacy size still syncs.
	if *requested > baseline && *requested%storageStepGB != 0 {
		return storageStepError(fmt.Sprintf("diskSizeGB must be a multiple of %d GB greater than the current %d GB, got %d", storageStepGB, baseline, *requested), *requested)
	}
	return nil
}

// CheckStorageIncreaseWait refuses an increase within StorageIncreaseWait of
// the database's last storage increase, manual or autoscaled, naming when the
// next one is allowed. Anything but an increase passes. planID is the plan in
// effect after the write, so a combined plan-and-disk update judges only what
// the caller asked beyond the new floor — exactly what a plan change followed
// by a resize would judge.
func CheckStorageIncreaseWait(d *appv1alpha1.Database, planID string, requested int32, now time.Time) error {
	if requested <= DatabaseStorageBaseline(d, planID) {
		return nil
	}
	next := d.NextStorageIncrease(now)
	if next.IsZero() {
		return nil
	}
	last := d.LastStorageIncrease()
	return core.NewConflictError("POSTGRES_STORAGE_INCREASE_TOO_SOON",
		fmt.Sprintf("Postgres storage was last increased at %s; it can be increased again from %s", last.UTC().Format(time.RFC3339), next.UTC().Format(time.RFC3339)),
		map[string]any{"field": "diskSizeGB", "lastIncreaseAt": last.UTC().Format(time.RFC3339), "nextIncreaseAt": next.UTC().Format(time.RFC3339)})
}

// StampStorageIncrease records an applied manual increase for the next
// CheckStorageIncreaseWait.
func StampStorageIncrease(d *appv1alpha1.Database, now time.Time) {
	if d.Annotations == nil {
		d.Annotations = map[string]string{}
	}
	d.Annotations[appv1alpha1.AnnotationStorageIncreasedAt] = now.UTC().Format(time.RFC3339)
}

func (patch PostgresPatch) apply(d *appv1alpha1.Database) {
	if patch.Name != nil {
		d.Spec.Name = *patch.Name
	}
	if patch.Plan != nil {
		d.Spec.Plan = tiers.Postgres.CanonicalID(*patch.Plan)
	}
	if patch.Version != nil {
		d.Spec.Version = *patch.Version
	}
	if patch.DiskSizeGB != nil && *patch.DiskSizeGB > DatabaseStorageBaseline(d, d.Spec.Plan) {
		d.Spec.StorageGB = *patch.DiskSizeGB
	}
	if patch.EnableDiskAutoscaling != nil {
		d.Spec.DiskAutoscaling = *patch.EnableDiskAutoscaling
	}
	if patch.EnableHighAvailability != nil {
		d.Spec.HighAvailability = *patch.EnableHighAvailability
	}
	if patch.Pooler != nil {
		d.Spec.Pooler = *patch.Pooler
	}
	if patch.IPAllowList != nil {
		if len(*patch.IPAllowList) > 0 || len(d.Spec.IPAllowList) > 0 {
			d.Spec.IPAllowList = core.AllowListToSpec(*patch.IPAllowList)
		}
		d.Spec.Public = len(*patch.IPAllowList) > 0
	}
	if patch.Public != nil {
		d.Spec.Public = *patch.Public
	}
	if patch.PasswordEncryption != nil {
		switchToSCRAM(d)
	}
	// Render matches a replica by its name: a reordered set is the same
	// replicas, no change.
	if patch.ReadReplicas != nil && !sameReplicaNames(d, *patch.ReadReplicas) {
		d.Spec.ReadReplicas = readReplicaSpecs(d.Spec.ReadReplicas, *patch.ReadReplicas)
	}
	patch.datadog.apply(d)
}

// readReplicaIdentities is in reduced to each replica's key, the one part of
// a replica whose change adds or removes an instance. A per-replica restart
// stamp restarts that replica alone and never the primary, and a rename
// changes only a display name (w6/m1160).
func readReplicaIdentities(in []appv1alpha1.DatabaseReadReplica) []appv1alpha1.DatabaseReadReplica {
	out := make([]appv1alpha1.DatabaseReadReplica, len(in))
	for i, r := range in {
		out[i] = appv1alpha1.DatabaseReadReplica{Key: r.IDKey()}
	}
	return out
}

// sameReplicaNames reports whether requested names exactly the current
// replicas, in any order. A repeated name is never the same set: it is
// written as asked, so admission refuses it (checkReadReplicaNames).
func sameReplicaNames(d *appv1alpha1.Database, requested []ReadReplicaInput) bool {
	return len(d.Spec.ReadReplicas) == len(requested) && !addsReadReplica(d, requested) && uniqueReplicaNames(requested)
}

// addsReadReplica reports whether requested names a replica d does not have,
// which is a new one (ReplaceReadReplicas). Keeping some or none of its
// replicas adds nothing.
func addsReadReplica(d *appv1alpha1.Database, requested []ReadReplicaInput) bool {
	return slices.ContainsFunc(requested, func(r ReadReplicaInput) bool { return !hasReadReplicaNamed(d.Spec.ReadReplicas, r.Name) })
}

func hasReadReplicaNamed(replicas []appv1alpha1.DatabaseReadReplica, name string) bool {
	return slices.ContainsFunc(replicas, func(r appv1alpha1.DatabaseReadReplica) bool { return r.Name == name })
}

func uniqueReplicaNames(requested []ReadReplicaInput) bool {
	seen := make(map[string]bool, len(requested))
	for _, r := range requested {
		if seen[r.Name] {
			return false
		}
		seen[r.Name] = true
	}
	return true
}

// readReplicaSpecs maps the API's replica items onto the Database CR, for a
// create (existing nil) and an update alike (ReplaceReadReplicas).
func readReplicaSpecs(existing []appv1alpha1.DatabaseReadReplica, in []ReadReplicaInput) []appv1alpha1.DatabaseReadReplica {
	wanted := make([]appv1alpha1.DatabaseReadReplica, 0, len(in))
	for _, r := range in {
		wanted = append(wanted, appv1alpha1.DatabaseReadReplica{Name: r.Name})
	}
	return ReplaceReadReplicas(existing, wanted)
}

// ReplaceReadReplicas is the replica set wanted names, in its order, replacing
// current, as Render's readReplicasInput replaces a set by name: REST and MCP
// readReplicas, GraphQL setDatabaseReadReplicas and a Blueprint sync. A
// replica wanted names that current has keeps its key and its restart stamp,
// so its id and objects stay and it does not restart. A new replica takes its
// name as its key, unless that is the key of a replica current declares (a
// renamed one's former name, kept or being removed): then it gets a key of its
// own, so it never takes over another replica's id, history or objects
// (w6/m1160).
func ReplaceReadReplicas(current, wanted []appv1alpha1.DatabaseReadReplica) []appv1alpha1.DatabaseReadReplica {
	byName := make(map[string]appv1alpha1.DatabaseReadReplica, len(current))
	taken := make(map[string]bool, len(current)+len(wanted))
	for _, r := range current {
		byName[r.Name] = r
		taken[r.IDKey()] = true
	}
	out := make([]appv1alpha1.DatabaseReadReplica, len(wanted))
	var keyless []int
	for i, w := range wanted {
		if kept, ok := byName[w.Name]; ok {
			out[i] = kept
			continue
		}
		out[i] = appv1alpha1.DatabaseReadReplica{Name: w.Name}
		if taken[w.Name] {
			keyless = append(keyless, i)
		} else {
			taken[w.Name] = true
		}
	}
	for _, i := range keyless {
		out[i].Key = freshReadReplicaKey(out[i].Name, taken)
		taken[out[i].Key] = true
	}
	return out
}

// freshReadReplicaKey is a key for a new replica named name that taken does
// not hold: "<name>-2", "<name>-3", …, the name cut so the replica's id stays
// within readReplicaNameMaxLength, and so one DNS label.
func freshReadReplicaKey(name string, taken map[string]bool) string {
	for n := 2; ; n++ {
		suffix := "-" + strconv.Itoa(n)
		base := name
		if limit := readReplicaNameMaxLength - len(suffix); len(base) > limit {
			base = strings.TrimRight(base[:limit], "-")
		}
		if key := base + suffix; !taken[key] {
			return key
		}
	}
}

// operatorManagedParameters are postgresql.conf settings the PLATFORM owns.
// A tenant value for any of them either breaks a platform guarantee or is
// rejected by CloudNativePG's own admission webhook, which would leave the
// tenant's Database unreconcilable. The API refused them as overrides until
// parameterOverrides was retired (w6/m133, then w2/066); the table now serves
// recovery (tenantParameters), which strips them from a legacy source's
// spec.parameters so they cannot wedge the restore.
//
// Why a denylist at all: the operator merges spec.parameters straight on top of
// its own CNPG parameter map (database_controller.go's pgParams loop), so a
// tenant key of the same name WINS. Nothing downstream re-asserts the
// platform's value.
//
// The four groups, and what each one costs if a tenant sets it:
//
//   - WAL archival and recovery — archive_command / restore_command are
//     CloudNativePG's own binary invocations, and continuous backup plus PITR
//     run on them (ADR009 § durability). Overwriting one silently ends
//     archiving for that database; the Recovery card would keep reporting a
//     window that is no longer being extended.
//   - TLS material — ssl and the ssl_* paths point at certificates the operator
//     mounts. A tenant path either breaks connections or aims the server at a
//     key the tenant chose.
//   - Replication, HA and pod control — the operator's control of failover,
//     the listening socket, and crash restart.
//   - Not tenant configuration — log shipping (CNPG parses its own JSON log at
//     a fixed destination), and allow_alter_system, which would let a tenant
//     bypass this guard entirely via ALTER SYSTEM.
var operatorManagedParameters = map[string]bool{
	// WAL archival / recovery — backups and PITR run on these.
	"archive_mode":             true,
	"archive_timeout":          true,
	"wal_level":                true,
	"wal_log_hints":            true,
	"wal_keep_size":            true,
	"recovery_min_apply_delay": true,
	// Replication / HA / pod control.
	"hot_standby":               true,
	"max_replication_slots":     true,
	"synchronous_standby_names": true,
	"primary_conninfo":          true,
	"primary_slot_name":         true,
	"promote_trigger_file":      true,
	"restart_after_crash":       true,
	"listen_addresses":          true,
	"port":                      true,
	"cluster_name":              true,
	"unix_socket_directories":   true,
	"unix_socket_group":         true,
	"unix_socket_permissions":   true,
	"data_directory":            true,
	"config_file":               true,
	"hba_file":                  true,
	"ident_file":                true,
	"external_pid_file":         true,
	"data_sync_retry":           true,
	"allow_system_table_mods":   true,
	// Not tenant configuration.
	"allow_alter_system":       true,
	"logging_collector":        true,
	"log_destination":          true,
	"log_rotation_age":         true,
	"log_rotation_size":        true,
	"log_truncate_on_rotation": true,
	// The insights surface's own switch: every reconcile projects
	// pg_stat_statements.track=top, Render's (ADR009 § legacy query-insights
	// convergence), and the merge above lets a tenant value overwrite it —
	// which would blank the top-queries panel with no other sign.
	"pg_stat_statements.track": true,
	// The managed extension allowlist (ADR092 D3): pgextwlist loads per
	// session, and a tenant library list would replace it or load another.
	"local_preload_libraries":   true,
	"session_preload_libraries": true,
	// The plan's connection limit, Render's figure (w6/134). The operator
	// sets it from the plan and ignores a declared value, so a recovery does
	// not carry one in as a declaration that never applies.
	"max_connections": true,
	// The WAL a database keeps, sized to its storage (w6/m735, beside
	// wal_keep_size above): the operator sets them from the disk, and a
	// carried value would fill a small database with WAL.
	"max_wal_size": true,
	"min_wal_size": true,
	// A logical-replication publisher's retained-WAL bound (w34/m541): the
	// operator sets it from the disk while the database publishes, and a
	// carried value would lift it.
	"max_slot_wal_keep_size": true,
	// An HA publisher's logical slot synchronization on 17+ (w34/m543): the
	// operator turns both on beside CNPG's synchronizeLogicalDecoding, whose
	// admission refuses the Cluster without them.
	"hot_standby_feedback":   true,
	"sync_replication_slots": true,
	// A recovered copy runs no logical replication worker until it is
	// enabled as a subscriber (w34/m543), so its source's restored
	// subscriptions do not start; a carried value would lift that.
	"max_logical_replication_workers": true,
}

// operatorManagedParameterPrefixes match whole families, so a knob the exact
// map has not heard of cannot slip under the guard.
var operatorManagedParameterPrefixes = []string{
	"archive_",        // archive_command, archive_cleanup_command, …
	"restore_command", // and any suffixed variant
	"ssl",             // ssl, ssl_key_file, ssl_ca_file, ssl_ciphers, …
	"recovery_target", // recovery_target_timeline/_time/_lsn/_name/_xid/_action
	"unix_socket_",
	"syslog_",
	// ADR092 D3: the allowlist's own list, owner rule and custom scripts, and
	// the extension settings Render fixes (TimescaleDB's Apache license and
	// telemetry; pg_duckdb's access and memory, w8/m109).
	"extwlist.",
	"timescaledb.",
	"duckdb.",
	// w8-routine/m781 (failoverSlotsParameter): CNPG preloads pg_failover_slots
	// when any key in this namespace is set and rejects Clusters without a
	// standby and hot_standby_feedback, so the operator owns the whole family.
	"pg_failover_slots.",
}

// operatorManagedParameter reports whether the postgresql.conf setting name,
// in any spelling, is the platform's.
func operatorManagedParameter(name string) bool {
	canonical := strings.ToLower(strings.TrimSpace(name))
	return operatorManagedParameters[canonical] || slices.ContainsFunc(operatorManagedParameterPrefixes, func(prefix string) bool {
		return strings.HasPrefix(canonical, prefix)
	})
}

// UpdatePostgres applies a partial update (Render's PATCH /postgres/{id}
// semantics — only fields set in patch change; everything else is left alone).
// SetPlan remains the plan-only entry point GraphQL's updateDatabasePlan
// mutation uses (the MCP half folded into update_postgres at w1/m74); this is
// the general handler REST's PATCH route needs (rename, disk, HA,
// ip-allow-list — not just plan).
func (s *Service) UpdatePostgres(ctx context.Context, name string, patch PostgresPatch) (PostgresView, error) {
	return s.updatePostgres(ctx, name, patch, false)
}

// UpdatePostgresDryRun is UpdatePostgres stopped before its first write
// (w5/m116): every check, protection included, ending in a server-side dry-run
// of the patch. It needs only can_view (fetchToChange).
func (s *Service) UpdatePostgresDryRun(ctx context.Context, name string, patch PostgresPatch) (PostgresView, error) {
	return s.updatePostgres(ctx, name, patch, true)
}

func (s *Service) updatePostgres(ctx context.Context, name string, patch PostgresPatch, dryRun bool) (PostgresView, error) {
	// A read replica's name is the one field of it a PATCH changes, as
	// Render's replica General edits it (w6/m1160); any other field is the
	// primary's (fetchToChange).
	if _, _, replica := core.SplitReadReplicaID(name); replica && patch.Name != nil && patch == (PostgresPatch{Name: patch.Name}) {
		return s.renameReadReplica(ctx, name, *patch.Name, dryRun)
	}
	if err := s.authorizeDatadogAPIKey(ctx, patch.DatadogAPIKey); err != nil {
		return PostgresView{}, err
	}
	ctx, d, err := s.fetchToChange(ctx, name, dryRun)
	if err != nil {
		return PostgresView{}, err
	}
	if patch.IPAllowListCidrs != nil {
		allowList, err := core.ResolveAllowListPatch(patch.IPAllowList, patch.IPAllowListCidrs)
		if err != nil {
			return PostgresView{}, err
		}
		patch.IPAllowList = allowList
		patch.IPAllowListCidrs = nil
	}
	if patch.ConnectionPool != nil {
		pooler, err := resolvePooler(patch.Pooler, patch.ConnectionPool)
		if err != nil {
			return PostgresView{}, err
		}
		patch.Pooler = pooler
		patch.ConnectionPool = nil
	}
	notice, err := s.checkUpdate(ctx, d, patch)
	if err != nil {
		return PostgresView{}, err
	}
	if patch.datadog, err = resolveDatadog(d.Name, d.Spec.Datadog, datadogKeyField, patch.DatadogAPIKey, patch.DatadogSite); err != nil {
		return PostgresView{}, err
	}
	if err := refuseDatadogRoleConflict(d, datadogKeyField, patch.datadog); err != nil {
		return PostgresView{}, err
	}
	if patch.datadog != nil {
		patch.datadog.restartAt = s.Now()
	}
	candidate := d.DeepCopy()
	patch.apply(candidate)
	var view PostgresView
	if apiequality.Semantic.DeepEqual(d.Spec, candidate.Spec) {
		view = s.view(d)
	} else {
		before := d.Spec
		plan := candidate.Spec.Plan
		// The stamp measures only what the caller asked beyond the plan floor in
		// effect after the write, like the wait check below.
		baseline := DatabaseStorageBaseline(d, plan)
		// A new key's Secret is there before the database names it, so the
		// instances the change restarts find it.
		if !dryRun {
			if err := s.writeDatadogAPIKey(ctx, d, patch.datadog); err != nil {
				return PostgresView{}, err
			}
		}
		view, err = s.patchDatabaseToPlan(ctx, d, plan, func(d *appv1alpha1.Database) {
			patch.apply(d)
			if !dryRun && patch.DiskSizeGB != nil && *patch.DiskSizeGB > baseline {
				StampStorageIncrease(d, s.Now())
			}
		}, dryRun)
		if !dryRun && patch.datadog != nil {
			// Whichever key the database names now stays: the new one, or the
			// old one when the write failed.
			kept := d.Spec.Datadog
			if err != nil {
				kept = before.Datadog
			}
			s.pruneDatadogAPIKeys(ctx, d, kept)
		}
		if err != nil {
			return PostgresView{}, err
		}
		if !dryRun {
			s.recordUpdateEffects(ctx, d, before)
			s.removeLogStreamOverrides(ctx, d, removedReplicaIDs(d, before.ReadReplicas)...)
		}
	}
	// A dry run returns the view of the unchanged CR, so echo the requested
	// values that pgView otherwise reads from live status (w5/065, w36/m842 t004).
	if patch.EnableHighAvailability != nil {
		view.HighAvailabilityEnabled = *patch.EnableHighAvailability
		view.HighAvailabilityRequested = *patch.EnableHighAvailability
	}
	if dryRun && patch.Version != nil && view.Version != *patch.Version {
		view.Version = *patch.Version
		view.MinorVersion = ""
	}
	if dryRun && patch.PasswordEncryption != nil {
		view.PasswordEncryption = PasswordEncryptionSCRAM
	}
	view.UpgradeNotice = notice
	return view, nil
}

// readReplicaViews lists the database's configured replicas (spec), each with
// the hosts the operator reports for it once it has (status). Listing the
// spec rather than the status keeps a read and the update that just changed
// the set in agreement, so a client building the next set from either never
// drops a replica the operator has not reported yet (w5/m138). Routed
// external hosts are gated on the spec like the primary host (pgView) and
// connection info are: the public→private flip writes the spec at once while
// the operator clears status on its next pass, so an ungated read would name
// stale routed hosts for a private database (w32/126).
func readReplicaViews(d *appv1alpha1.Database) []ReadReplicaView {
	out := make([]ReadReplicaView, 0, len(d.Spec.ReadReplicas))
	for _, r := range d.Spec.ReadReplicas {
		rv := ReadReplicaView{ID: core.ReadReplicaID(d.Name, r.IDKey()), Name: r.Name}
		if rs := core.ReadReplicaStatus(d, r.IDKey()); rs != nil {
			if h := replicaHosts(d, *rs); h != (ReadReplicaConnectionInfo{}) {
				rv.ConnectionInfo = &h
			}
		}
		out = append(out, rv)
	}
	return out
}

// checkUpdate is every read-only check a Postgres update runs before its
// write: the patch itself, protection, billing, admission rules this service
// enforces ahead of the API server, name uniqueness and the version upgrade.
// It returns the version upgrade's notice, for the view the update answers
// with (PostgresView.UpgradeNotice).
func (s *Service) checkUpdate(ctx context.Context, d *appv1alpha1.Database, patch PostgresPatch) (string, error) {
	if err := s.checkUpdateFields(ctx, d, patch); err != nil {
		return "", err
	}
	if patch.Version != nil {
		return s.validateVersionUpgrade(ctx, d, *patch.Version, patch.Plan)
	}
	return "", nil
}

func (s *Service) checkUpdateFields(ctx context.Context, d *appv1alpha1.Database, patch PostgresPatch) error {
	if err := RefuseRecoveryFailed(d); err != nil {
		return err
	}
	if err := patch.validate(); err != nil {
		return err
	}
	// Protection reaches identity and availability, not only lifecycle (w4/m127).
	if verb := protectedDatabasePatchVerb(patch); verb != "" {
		if err := s.requireUnprotected(ctx, d, verb); err != nil {
			return err
		}
	}
	// And the inbound IP rules, asked on their own so a patch that also
	// upgrades or renames cannot carry them past it (w4/m594).
	if core.AllowListPatchChanges(d.Spec.Public, d.Spec.IPAllowList, patch.IPAllowList, patch.Public) {
		if err := s.requireUnprotected(ctx, d, core.VerbChangeAccessControl); err != nil {
			return err
		}
	}
	// A plan change is paid intent (ADR046): the gate SetPlan runs, so a
	// free-plan change meets the all-plans payment rule here too. The other
	// billed dimensions are mutations of a plan already chosen, which the
	// dunning gate alone holds. Each gate fires on the transition that adds
	// to the bill, judged exactly as apply judges it (canonical plan,
	// storage above the post-patch baseline, replica names): a PATCH naming
	// the values already in effect changes nothing, and one that turns high
	// availability, disk autoscaling or the pooler off, or removes read
	// replicas, sheds what the workspace pays for, so a workspace under
	// enforcement can still make either (w5/m1058).
	next := d.DeepCopy()
	patch.apply(next)
	planChanged := next.Spec.Plan != d.Spec.Plan
	billedChange := addsBilledSetting(d, next.Spec)
	// Admission first: the storage step and wait and the plan-capacity
	// rules are pure functions of the stored database and the patch, so an
	// invalid billed PATCH is refused on its own merits under enforcement
	// rather than masked by the billing refusal a valid one meets below —
	// as UpdateDisk's validation answers before its gates in apps. The
	// lookups after the gates (the one-free rule, name availability) stay
	// behind them.
	if err := checkPostgresPatchAdmission(d, patch); err != nil {
		return err
	}
	if patch.DiskSizeGB != nil {
		if err := CheckStorageIncreaseWait(d, patchPlanID(d, patch), *patch.DiskSizeGB, s.Now()); err != nil {
			return err
		}
	}
	// The version target's I/O-free prefix is admission too: a downgrade, a
	// suspended or already-upgrading database, an unobserved current
	// version, or a target outside the in-place floor/ceiling is refused on
	// its own merits under enforcement, never masked by the billing refusal
	// a valid upgrade meets below. checkUpdate re-runs the prefix inside
	// validateVersionUpgrade, whose remaining checks (the upgrade-backup
	// requirement, extensions, logical slots) need lookups and stay behind
	// the gates, as the one-free rule and name availability do.
	if patch.Version != nil {
		if err := checkVersionUpgradeTarget(d, *patch.Version); err != nil {
			return err
		}
	}
	switch {
	case planChanged:
		if err := s.requirePlanChangeBilling(ctx, d, next.Spec.Plan, billedChange); err != nil {
			return err
		}
	case billedChange:
		if err := s.RequireBillingMutation(ctx, d.Labels[core.LabelTenant]); err != nil {
			return err
		}
	}
	if patch.Name != nil {
		if err := s.ensureDatabaseNameAvailable(ctx, d.Labels[core.LabelTenant], *patch.Name, d.Name); err != nil {
			return err
		}
	}
	return nil
}

// requirePlanChangeBilling is the billing gate a move onto plan meets. Any
// plan but free meets the plan gate, dunning included. A move onto free sheds
// a paid plan, so it meets only the all-plans payment rule
// (core.RequireFreePlanBilling) unless the same change adds something billed;
// the one-free-instance rule holds either way.
func (s *Service) requirePlanChangeBilling(ctx context.Context, d *appv1alpha1.Database, plan string, billedChange bool) error {
	tenant := d.Labels[core.LabelTenant]
	var err error
	switch {
	case plan != core.FreePlanID:
		return s.RequirePlanBilling(ctx, tenant, plan)
	case billedChange:
		err = s.RequirePlanBilling(ctx, tenant, plan)
	default:
		err = s.RequireFreePlanBilling(ctx, tenant)
	}
	if err != nil {
		return err
	}
	return s.refuseSecondFreeDatabase(ctx, tenant, d.Name)
}

// DunningHolds reports whether moving d onto next makes a change dunning
// enforcement holds: a move to any plan but its own or free, or a setting
// that adds to the bill (addsBilledSetting). Turning a paid add-on off,
// removing read replicas, a move onto free and a re-sent value shed or keep
// what the workspace pays for, so they pass under enforcement (w5/m1058).
// checkUpdateFields gates a PATCH with the same rule, and a Blueprint sync
// gates each database it changes with this one (w5/229).
func DunningHolds(d *appv1alpha1.Database, next appv1alpha1.DatabaseSpec) bool {
	plan := tiers.Postgres.CanonicalID(next.Plan)
	return (plan != d.Spec.Plan && plan != core.FreePlanID) || addsBilledSetting(d, next)
}

// addsBilledSetting reports whether next adds a billed setting to d: a version
// change, storage above the baseline the move leaves, turning high
// availability, disk autoscaling or the pooler on, or a read replica d does
// not have: a key it does not declare, so a new replica and not a renamed one.
func addsBilledSetting(d *appv1alpha1.Database, next appv1alpha1.DatabaseSpec) bool {
	return next.Version != d.Spec.Version ||
		next.StorageGB > DatabaseStorageBaseline(d, next.Plan) ||
		(next.DiskAutoscaling && !d.Spec.DiskAutoscaling) ||
		(next.HighAvailability && !d.Spec.HighAvailability) ||
		(next.Pooler && !d.Spec.Pooler) ||
		slices.ContainsFunc(next.ReadReplicas, func(r appv1alpha1.DatabaseReadReplica) bool { return !core.HasReadReplica(d, r.IDKey()) })
}

// recordUpdateEffects records what a successful PATCH actually changed, one
// fixed verb per field whose change Render's datastore event vocabulary names
// (plan, high availability, the connection pooler, disk size, read replicas,
// disk autoscaling, the version an upgrade starts toward, the inbound IP
// rules in effect, w8-routine/433) — the maintenance-mode shape, where one
// atomic write emits a row per field effect rather than a single
// undifferentiated Update. Fields Render has no name for (rename, parameter
// overrides) keep the generic DatabaseUpdated row: the caller made a call,
// and the audit trail says so without claiming a configuration change that
// did not happen. An idempotent PATCH records nothing (updatePostgres).
func (s *Service) recordUpdateEffects(ctx context.Context, d *appv1alpha1.Database, before appv1alpha1.DatabaseSpec) {
	recorded := false
	if before.Plan != d.Spec.Plan {
		s.RecordDatabaseEffect(ctx, d, core.DatabasePlanChanged)
		recorded = true
	}
	if before.HighAvailability != d.Spec.HighAvailability {
		s.RecordDatabaseHighAvailabilityChanged(ctx, d, d.Spec.HighAvailability)
		recorded = true
	}
	if before.Pooler != d.Spec.Pooler {
		s.RecordDatabaseConnectionPoolChanged(ctx, d, d.Spec.Pooler)
		recorded = true
	}
	// Keyed on the declared size (what the caller asked to change) but recorded
	// as the high-water size, which is what every other surface reports as the
	// disk size. A plan change that raises the plan's included storage is a
	// plan_changed event, not a resize the caller requested.
	if before.StorageGB != d.Spec.StorageGB {
		fromGB := tiers.Postgres.EffectiveStorageGB(before.Plan, before.StorageGB, d.Status.AllocatedStorageGB)
		if toGB := DatabaseStorageHighWater(d); toGB > fromGB {
			s.RecordDatabaseDiskSizeChanged(ctx, d, fromGB, toGB)
			recorded = true
		}
	}
	if !slices.Equal(before.ReadReplicas, d.Spec.ReadReplicas) {
		s.RecordDatabaseReadReplicasChanged(ctx, d, int32(len(before.ReadReplicas)), int32(len(d.Spec.ReadReplicas)))
		recorded = true
	}
	if before.DiskAutoscaling != d.Spec.DiskAutoscaling {
		s.RecordDatabaseDiskAutoscalingChanged(ctx, d, d.Spec.DiskAutoscaling)
		recorded = true
	}
	if before.Version != d.Spec.Version {
		s.RecordDatabaseEffect(ctx, d, core.DatabaseVersionChanged)
		recorded = true
	}
	if core.AllowListChanged(before.Public, before.IPAllowList, d.Spec.Public, d.Spec.IPAllowList) {
		s.RecordDatabaseEffect(ctx, d, core.DatabaseIPAllowListChanged)
		recorded = true
	}
	if !recorded {
		s.RecordDatabaseEffect(ctx, d, core.DatabaseUpdated)
	}
}

// UnsupportedVersionMessage is the one wording for a PostgreSQL version bex
// cannot provision — the create/update API's POSTGRES_VERSION_UNKNOWN and the
// Blueprint postgresMajorVersion refusal (w8/054) share it, list included,
// without echoing arbitrary untrusted caller input (w36/m843 t004).
func UnsupportedVersionMessage(_ string) string {
	return fmt.Sprintf("PostgreSQL version is not supported; choose one of %s", supportedPostgresVersionText())
}

// UnknownVersionError refuses a PostgreSQL version bex cannot provision,
// naming the ones it can. REST's request gate answers it too, in place of its
// own schema message, so the three surfaces refuse in the same words.
func UnknownVersionError() error {
	return core.NewBadRequestError(
		"POSTGRES_VERSION_UNKNOWN",
		UnsupportedVersionMessage(""),
		map[string]any{"supportedVersions": supportedPostgresVersions},
	)
}

func currentPostgresVersion(d *appv1alpha1.Database) string {
	if d.Status.CurrentVersion != "" {
		return d.Status.CurrentVersion
	}
	return d.Spec.Version
}

func planRequiresUpgradeBackup(plan string) bool {
	tier, ok := tiers.Postgres.ByID(tiers.Postgres.CanonicalID(plan))
	return ok && tier.Backup
}

// hasCompletedBackupFor reports whether the named archive generation of
// clusterName holds a completed base backup: a completed Backup of that
// generation (inBackupGeneration), or the window the Barman Cloud plugin
// recorded for it in the ObjectStore. Either is enough: the plugin can drop
// its window write (w34/009), and the window still vouches for a backup whose
// object lacks the fields that place it. A new generation after an upgrade has
// neither until its own first backup completes.
func (s *Service) hasCompletedBackupFor(ctx context.Context, namespace, clusterName, generation, major string) bool {
	if window, err := s.generationBackupWindowFor(ctx, namespace, clusterName, generation, major); err == nil && window.established() {
		return true
	}
	window, err := s.objectStoreWindowFor(ctx, namespace, clusterName, generation)
	return err == nil && window.established()
}

// hasUpgradeBackup reports whether a durable database has a completed physical
// backup covering its current archive generation: either its own backup, or —
// for a fresh recovery still in its initial archive generation — its live
// source's backup in the archive generation it was restored from (w3/150). That
// lets an upgrade clone start its test upgrade as soon as it is available, as
// on Render, without waiting for the clone's own first backup to finish.
func (s *Service) hasUpgradeBackup(ctx context.Context, d *appv1alpha1.Database) bool {
	if s.hasCompletedBackupFor(ctx, d.Namespace, d.Name, effectiveBackupServerName(d), currentPostgresVersion(d)) {
		return true
	}
	return s.hasRecoveredSourceBackup(ctx, d)
}

func (s *Service) hasRecoveredSourceBackup(ctx context.Context, d *appv1alpha1.Database) bool {
	if !inInitialRecoveredGeneration(d) {
		return false
	}
	rec := d.Spec.Recovery
	var src appv1alpha1.Database
	if err := s.Client.Get(ctx, client.ObjectKey{Namespace: d.Namespace, Name: rec.SourceDatabase}, &src); err != nil {
		return false
	}
	if !src.DeletionTimestamp.IsZero() {
		return false
	}
	if tenant := d.Labels[core.LabelTenant]; tenant != "" && src.Labels[core.LabelTenant] != tenant {
		return false
	}
	sourceServerName := rec.SourceBackupServerName
	if sourceServerName == "" {
		sourceServerName = defaultArchiveBase(d.Namespace, rec.SourceDatabase)
	}
	return s.hasCompletedBackupFor(ctx, d.Namespace, rec.SourceDatabase, sourceServerName, currentPostgresVersion(d))
}

// inInitialRecoveredGeneration reports whether d was restored from a source
// database's backups and is still in its initial archive generation (before
// any major upgrade of d itself). Once d upgrades, the operator moves
// status.backupServerName to <base>-pg<major>, so a later upgrade must wait
// for a backup of d's own new generation.
func inInitialRecoveredGeneration(d *appv1alpha1.Database) bool {
	if d.Spec.Recovery == nil || d.Spec.Recovery.SourceDatabase == "" {
		return false
	}
	if d.Status.BackupServerName == "" {
		return true
	}
	return d.Status.BackupServerName == d.Name || d.Status.BackupServerName == defaultArchiveBase(d.Namespace, d.Name)
}

func defaultArchiveBase(namespace, name string) string {
	if namespace == "" || namespace == "default" {
		return name
	}
	return namespace + "-" + name
}

// validateVersionUpgrade is the shared safety gate for the dedicated GraphQL/
// MCP verb and REST's partial PATCH. Major versions are upward-only. A plan
// whose durability contract includes backups must have a completed physical
// backup before the offline pg_upgrade begins; checking BackupsEnabled alone is
// insufficient because the first ScheduledBackup may still be pending.
//
// A logical-replication publisher's slots are checked last, since that reads
// the database: an upgrade pg_upgrade would refuse for them is refused here,
// by name, and one that drops them returns the notice saying so (w34/m543).
func (s *Service) validateVersionUpgrade(ctx context.Context, d *appv1alpha1.Database, target string, patchedPlan *string) (string, error) {
	if err := s.checkVersionUpgrade(ctx, d, target, patchedPlan); err != nil {
		return "", err
	}
	if err := s.checkUpgradeExtensions(ctx, d, target); err != nil {
		return "", err
	}
	currentMajor, _ := strconv.Atoi(d.Status.CurrentVersion)
	return s.upgradeLogicalSlotsNotice(ctx, d, currentMajor, target)
}

// checkVersionUpgradeTarget is the I/O-free prefix of the version-upgrade
// gate (checkVersionUpgrade): unknown majors, suspended databases, a retarget
// while an upgrade is already running or pending operator observation, an
// unobserved current version, a target no newer than the current major, and a
// target below the in-place floor or above the ceiling.
func checkVersionUpgradeTarget(db *appv1alpha1.Database, target string) error {
	if !postgresVersionKnown(target) {
		return UnknownVersionError()
	}
	if db.Spec.Suspended {
		return core.NewConflictError(
			"POSTGRES_SUSPENDED",
			"database is suspended; resume it before upgrading",
			map[string]any{"postgresId": db.Name, "targetVersion": target},
		)
	}
	if db.IsUpgrading() {
		return core.NewConflictError(
			PostgresUpgradeInProgressCode,
			"a PostgreSQL major-version upgrade is already in progress",
			map[string]any{"targetVersion": db.Spec.Version},
		)
	}
	current := db.Status.CurrentVersion
	currentMajor, currentErr := strconv.Atoi(current)
	targetMajor, targetErr := strconv.Atoi(target)
	if currentErr != nil || current == "" {
		return core.NewConflictError(
			"POSTGRES_VERSION_NOT_OBSERVED",
			"the running PostgreSQL version has not been observed yet; wait for the database to become available",
			map[string]any{"targetVersion": target},
		)
	}
	if targetErr != nil || targetMajor <= currentMajor {
		return core.NewBadRequestError(
			"POSTGRES_VERSION_NOT_NEWER",
			fmt.Sprintf("PostgreSQL version upgrades are upward-only: target %s must be newer than current version %s", target, current),
			map[string]any{"currentVersion": current, "targetVersion": target},
		)
	}
	if targetMajor < minPostgresUpgradeTarget {
		return core.NewBadRequestError(
			PostgresUpgradeTargetUnsupportedCode,
			fmt.Sprintf("upgrading PostgreSQL %s to %s is not supported: major-version upgrades must target version %d or newer", current, target, minPostgresUpgradeTarget),
			map[string]any{"currentVersion": current, "targetVersion": target, "minimumTargetVersion": strconv.Itoa(minPostgresUpgradeTarget)},
		)
	}
	if targetMajor > maxPostgresUpgradeTarget() {
		return core.NewBadRequestError(
			PostgresUpgradeTargetUnsupportedCode,
			UpgradeBeyondInPlaceMessage(current, target),
			map[string]any{"currentVersion": current, "targetVersion": target, "maximumTargetVersion": InPlaceUpgradeTarget()},
		)
	}
	return nil
}

// PostgresUpgradeTargetUnsupportedCode refuses a known, newer major that an
// in-place upgrade cannot reach: one below CNPG's floor, or one above the
// default major. Its details name the bound that refused it
// (minimumTargetVersion or maximumTargetVersion).
// PostgresUpgradeInProgressCode refuses operations blocked while a major
// version upgrade is active or pending operator observation.
const (
	PostgresUpgradeTargetUnsupportedCode = "POSTGRES_UPGRADE_TARGET_UNSUPPORTED"
	PostgresUpgradeInProgressCode        = "POSTGRES_UPGRADE_IN_PROGRESS"
)

// UpgradeBeyondInPlaceMessage is the one sentence for an in-place upgrade to a
// major that only new databases get (PostgreSQL 19): REST, GraphQL, MCP and
// the dashboard all answer it. It names the way there Render names, migrating
// to a new instance.
func UpgradeBeyondInPlaceMessage(current, target string) string {
	return fmt.Sprintf("PostgreSQL %s cannot be upgraded in place to %s yet: in-place upgrades go up to PostgreSQL %s. Move this database to PostgreSQL %s by migrating to a new instance.",
		current, target, InPlaceUpgradeTarget(), target)
}

func (s *Service) checkVersionUpgrade(ctx context.Context, d *appv1alpha1.Database, target string, patchedPlan *string) error {
	if err := checkVersionUpgradeTarget(d, target); err != nil {
		return err
	}
	plan := tiers.Postgres.CanonicalID(d.Spec.Plan)
	requiresBackup := planRequiresUpgradeBackup(plan)
	if patchedPlan != nil {
		canonical := tiers.Postgres.CanonicalID(*patchedPlan)
		if planRequiresUpgradeBackup(canonical) {
			requiresBackup = true
			plan = canonical
		}
	}
	if requiresBackup && (!d.Status.BackupsEnabled || !s.hasUpgradeBackup(ctx, d)) {
		return core.NewConflictError(
			"POSTGRES_UPGRADE_BACKUP_REQUIRED",
			"a completed physical backup is required before upgrading this durable Postgres instance",
			map[string]any{"currentVersion": d.Status.CurrentVersion, "targetVersion": target, "plan": plan},
		)
	}
	return nil
}

// SetVersion requests an offline CNPG major-version upgrade. The operator
// observes the spec change, updates Cluster.spec.imageName, and reports the
// pg_upgrade lifecycle through Database.status.
//
// It runs UpdatePostgres's checks for a version-only patch, so the protected
// environment's "upgrade" confirmation and the billing gate apply here too
// (w5/m116), while the audit trail keeps naming the verb the caller used. The
// row is recorded only once the write succeeds: postgres_upgrade_started names
// its caller as the user (w4/654).
func (s *Service) SetVersion(ctx context.Context, name, target string) (PostgresView, error) {
	ctx, d, err := s.fetchToChange(ctx, name, false)
	if err != nil {
		return PostgresView{}, err
	}
	patch := PostgresPatch{Version: &target}
	notice, err := s.checkUpdate(ctx, d, patch)
	if err != nil {
		return PostgresView{}, err
	}
	view, err := s.patchDatabaseObj(ctx, d, patch.apply, false)
	if err != nil {
		return PostgresView{}, err
	}
	s.RecordDatabaseEffect(ctx, d, core.DatabaseVersionChanged)
	view.UpgradeNotice = notice
	return view, nil
}

// patchDatabaseObj applies mutate to an already-fetched Database and writes it
// back as a merge patch — conflict-free against the operator's concurrent status
// writes (no full-object optimistic lock), the same discipline apps.patchFetched
// follows. Callers that already hold the object use this to avoid a re-fetch.
// A dry-run sends the same patch for admission alone (core.Base.PatchObject).
func (s *Service) patchDatabaseObj(ctx context.Context, d *appv1alpha1.Database, mutate func(d *appv1alpha1.Database), dryRun bool) (PostgresView, error) {
	before := d.DeepCopy()
	patch := client.MergeFrom(d.DeepCopy())
	mutate(d)
	SyncFreeClock(before.Spec.Plan, d, s.Now())
	if !dryRun {
		// A write that moves spec.version starts a major-version upgrade: record
		// its attempt (w3/m676), whichever surface accepted it.
		stampUpgradeRun(before, d, s.Now())
		// The mark names the generation this write lands at (before+1). This is
		// a plain merge patch, not KV's optimistic-locked one: a write that
		// raced in between makes the mark name a stale generation, which
		// restartFreePending then simply does not match — the safe direction.
		MarkRestartFree(before, d)
		resourcemeta.Touch(d, s.Now())
	}
	if err := s.PatchObject(ctx, d, patch, dryRun); err != nil {
		return PostgresView{}, err
	}
	return s.view(d), nil
}

// patchDatabaseToPlan is patchDatabaseObj for a write that leaves d on plan. A
// move onto the free plan runs the one-free check again under the tenant lock
// (core.WithFreeSlotLock), which every free-slot writer holds across its check
// and write: two plan changes, or a plan change and a free create, cannot both
// pass the caller's pre-check and then both write (w4/m241). A dry run writes
// nothing, so the caller's pre-check is its whole answer.
func (s *Service) patchDatabaseToPlan(ctx context.Context, d *appv1alpha1.Database, plan string, mutate func(d *appv1alpha1.Database), dryRun bool) (PostgresView, error) {
	tenantID := d.Labels[core.LabelTenant]
	claimsFree := !dryRun && plan == core.FreePlanID && d.Spec.Plan != core.FreePlanID
	var view PostgresView
	err := core.WithFreeSlotLock(ctx, s.Workspace, tenantID, claimsFree, func(ctx context.Context) error {
		if claimsFree {
			if err := s.refuseSecondFreeDatabase(ctx, tenantID, d.Name); err != nil {
				return err
			}
		}
		var err error
		view, err = s.patchDatabaseObj(ctx, d, mutate, dryRun)
		return err
	})
	return view, err
}

const optimisticPatchAttempts = 3

// retryDatabaseOptimisticPatch runs an optimistic-lock merge patch on d,
// retrying up to optimisticPatchAttempts times on Kubernetes 409 Conflict by
// re-fetching the latest Database CR and re-running mutate (which re-checks
// invariants against the fresh object). Exhausted conflicts map to
// core.ErrConflict (409) so raw Kubernetes StatusErrors never leak as 500
// internal error (w36/m842 t005).
func (s *Service) retryDatabaseOptimisticPatch(
	ctx context.Context,
	d *appv1alpha1.Database,
	touch bool,
	mutate func(cur *appv1alpha1.Database) (changed bool, err error),
) error {
	key := client.ObjectKeyFromObject(d)
	origUID := d.UID
	cur := d
	for attempt := 1; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		before := cur.DeepCopy()
		changed, err := mutate(cur)
		if err != nil {
			return err
		}
		if !changed {
			*d = *cur
			return nil
		}
		MarkRestartFree(before, cur)
		if touch {
			resourcemeta.Touch(cur, s.Now())
		}
		patch := client.MergeFromWithOptions(before, client.MergeFromWithOptimisticLock{})
		err = s.Client.Patch(ctx, cur, patch)
		if err == nil {
			*d = *cur
			return nil
		}
		if !apierrors.IsConflict(err) {
			return err
		}
		if attempt == optimisticPatchAttempts {
			return fmt.Errorf("%w: too many concurrent updates to Postgres %q; retry", core.ErrConflict, d.Name)
		}
		fresh := &appv1alpha1.Database{}
		if err := s.Client.Get(ctx, key, fresh); err != nil {
			if apierrors.IsNotFound(err) {
				return core.NotFound("Postgres")
			}
			return err
		}
		if origUID != "" && fresh.UID != origUID {
			return fmt.Errorf("%w: Postgres %q was replaced during update; retry", core.ErrConflict, d.Name)
		}
		cur = fresh
	}
}

// SetProjectID assigns the project and atomically drops the former
// environment and its inherited rules when the project changes.
// expectedEnvironmentID is the environment the caller observed and authorized
// leaving (w4/m232); one the resource has since moved to is refused.
func (s *Service) SetProjectID(ctx context.Context, name, expectedEnvironmentID, projectID string) error {
	d, err := s.fetchDatabase(ctx, core.RelCanCreate, name)
	if err != nil {
		return err
	}
	return s.retryDatabaseOptimisticPatch(ctx, d, true, func(cur *appv1alpha1.Database) (bool, error) {
		if err := core.PlacementChanged(cur.Labels[core.LabelEnvironment], expectedEnvironmentID); err != nil {
			return false, err
		}
		return applyProjectID(cur, projectID), nil
	})
}

// RepairProjectID stamps core.LabelProject on a Database already in
// expectedEnvironmentID (one of projectID's own environments) without stripping
// LabelEnvironment, LabelNetworkIsolation, or Spec.EnvironmentIPAllowList
// (w31/481). A concurrent move out of expectedEnvironmentID is refused with
// RESOURCE_PLACEMENT_CHANGED.
func (s *Service) RepairProjectID(ctx context.Context, name, expectedEnvironmentID, projectID string) error {
	d, err := s.fetchDatabase(ctx, core.RelCanCreate, name)
	if err != nil {
		return err
	}
	if expectedEnvironmentID == "" || projectID == "" {
		return fmt.Errorf("%w: project and environment are required", core.ErrBadRequest)
	}
	return s.retryDatabaseOptimisticPatch(ctx, d, true, func(cur *appv1alpha1.Database) (bool, error) {
		if err := core.PlacementChanged(cur.Labels[core.LabelEnvironment], expectedEnvironmentID); err != nil {
			return false, err
		}
		if cur.Labels[core.LabelProject] == projectID {
			return false, nil
		}
		if cur.Labels == nil {
			cur.Labels = map[string]string{}
		}
		cur.Labels[core.LabelProject] = projectID
		return true, nil
	})
}

// ClearProjectID removes only the placement observed by the caller. A
// reassignment since the caller listed the resource is left intact.
func (s *Service) ClearProjectID(ctx context.Context, name, expectedProjectID string) error {
	return core.RetryPlacementClear(ctx,
		func() (*appv1alpha1.Database, error) {
			return s.fetchDatabaseAs(ctx, AuditVerbClearProjectID, core.RelCanCreate, name)
		},
		func(d *appv1alpha1.Database) error {
			if d.Labels[core.LabelProject] != expectedProjectID {
				return nil
			}
			return s.setProjectID(ctx, d, "")
		})
}

func applyProjectID(d *appv1alpha1.Database, projectID string) bool {
	if d.Labels[core.LabelProject] == projectID && (projectID != "" || (d.Labels[core.LabelEnvironment] == "" && len(d.Spec.EnvironmentIPAllowList) == 0 && !core.HasNetworkIsolation(d.Labels))) {
		return false
	}
	delete(d.Labels, core.LabelEnvironment)
	delete(d.Labels, core.LabelNetworkIsolation)
	d.Spec.EnvironmentIPAllowList = nil
	if projectID == "" {
		delete(d.Labels, core.LabelProject)
	} else {
		if d.Labels == nil {
			d.Labels = map[string]string{}
		}
		d.Labels[core.LabelProject] = projectID
	}
	return true
}

func (s *Service) setProjectID(ctx context.Context, d *appv1alpha1.Database, projectID string) error {
	before := d.DeepCopy()
	if !applyProjectID(d, projectID) {
		return nil
	}
	MarkRestartFree(before, d)
	resourcemeta.Touch(d, s.Now())
	// A concurrent assignment must conflict, never lose its environment or rules.
	return s.Client.Patch(ctx, d, client.MergeFromWithOptions(before, client.MergeFromWithOptimisticLock{}))
}

// SetEnvironmentIPAllowList projects (or, with nil, clears) the environment
// inbound-IP layer onto this Database (w4/m28) — the internal/environments
// fan-out's write path. The Database's OWN IPAllowList is never touched: the
// operator chains one middleware per layer, so a source must pass both.
// A departed member must not inherit rules from a delayed fan-out.
func (s *Service) SetEnvironmentIPAllowList(ctx context.Context, name, expectedEnvironmentID string, cidrs []string) error {
	d, err := s.AuthorizeDatabase(ctx, core.RelCanCreate, name)
	if err != nil {
		return err
	}
	return s.retryDatabaseOptimisticPatch(ctx, d, true, func(cur *appv1alpha1.Database) (bool, error) {
		if cur.Labels[core.LabelEnvironment] != expectedEnvironmentID || slices.Equal(cur.Spec.EnvironmentIPAllowList, cidrs) {
			return false, nil
		}
		cur.Spec.EnvironmentIPAllowList = slices.Clone(cidrs)
		return true, nil
	})
}

// SetWorkspaceIPAllowList projects (or, with nil, clears) the workspace
// inbound-IP layer onto every Database in workspaceID (w9/m388) — the
// internal/workspaces fan-out's write path, authorized once for the workspace
// with the rules' own relation (can_manage). Each database's own IPAllowList
// and environment layer are never touched: the SNI proxy enforces each layer,
// so a source must pass all three. Mid-cutover twins are both written, since
// the proxy routes whichever it saw last. A database already carrying cidrs
// is not written, and the change restarts nothing.
func (s *Service) SetWorkspaceIPAllowList(ctx context.Context, workspaceID string, cidrs []string) error {
	workspaceID, err := s.AuthorizeWorkspace(ctx, core.RelCanManage, workspaceID)
	if err != nil {
		return err
	}
	var list appv1alpha1.DatabaseList
	if err := s.ListByTenant(ctx, &list, workspaceID); err != nil {
		return fmt.Errorf("listing Postgres for the workspace inbound IP rules: %w", err)
	}
	err = core.PatchEach(ctx, s.Client, core.Pointers(list.Items), func(d *appv1alpha1.Database) bool {
		if !core.StampWorkspaceIPLayer(d, cidrs) {
			return false
		}
		resourcemeta.Touch(d, s.Now())
		return true
	})
	if err != nil {
		return fmt.Errorf("applying the workspace inbound IP rules to its Postgres: %w", err)
	}
	return nil
}

// SetEnvironmentIsolation stamps (or, with isolated=false, clears)
// core.LabelNetworkIsolation on this Database (w8/m136): the operator keeps an
// isolated environment's Postgres out of the same-namespace allow and admits
// only that environment's members. Like SetEnvironmentIPAllowList, a departed
// member never inherits state from a delayed fan-out.
func (s *Service) SetEnvironmentIsolation(ctx context.Context, name, expectedEnvironmentID string, isolated bool) error {
	d, err := s.AuthorizeDatabase(ctx, core.RelCanCreate, name)
	if err != nil {
		return err
	}
	want := core.WithNetworkIsolation(expectedEnvironmentID, isolated)
	return s.retryDatabaseOptimisticPatch(ctx, d, true, func(cur *appv1alpha1.Database) (bool, error) {
		if cur.Labels[core.LabelEnvironment] != expectedEnvironmentID || cur.Labels[core.LabelNetworkIsolation] == want {
			return false, nil
		}
		if want == "" {
			delete(cur.Labels, core.LabelNetworkIsolation)
		} else {
			if cur.Labels == nil {
				cur.Labels = map[string]string{}
			}
			cur.Labels[core.LabelNetworkIsolation] = want
		}
		return true, nil
	})
}

// SetEnvironmentID changes the environment without retaining rules inherited
// from its predecessor. The parent project and resource-owned rules stay intact.
// expectedEnvironmentID is the environment the caller observed and authorized
// leaving (w4/m232); one the resource has since moved to is refused. No
// environment also passes: the caller's own SetProjectID just dropped it.
func (s *Service) SetEnvironmentID(ctx context.Context, name, expectedEnvironmentID, environmentID string) error {
	d, err := s.fetchDatabase(ctx, core.RelCanCreate, name)
	if err != nil {
		return err
	}
	return s.retryDatabaseOptimisticPatch(ctx, d, true, func(cur *appv1alpha1.Database) (bool, error) {
		if current := cur.Labels[core.LabelEnvironment]; current != "" {
			if err := core.PlacementChanged(current, expectedEnvironmentID); err != nil {
				return false, err
			}
		}
		return applyEnvironmentID(cur, environmentID), nil
	})
}

// ClearEnvironmentID removes only the environment observed by the caller.
func (s *Service) ClearEnvironmentID(ctx context.Context, name, expectedEnvironmentID string) error {
	return core.RetryPlacementClear(ctx,
		func() (*appv1alpha1.Database, error) {
			return s.fetchDatabaseAs(ctx, AuditVerbClearEnvironmentID, core.RelCanCreate, name)
		},
		func(d *appv1alpha1.Database) error {
			if d.Labels[core.LabelEnvironment] != expectedEnvironmentID {
				return nil
			}
			return s.setEnvironmentID(ctx, d, "")
		})
}

// Ungroup takes the resource out of the environment the caller observed and
// out of that environment's project, with the environment's inherited rules,
// in one write: Render's remove-from-environment, after which the resource is
// ungrouped, since a Render resource belongs to a project only through one of
// its environments (w4/714). A resource that has moved since is left where it
// is.
func (s *Service) Ungroup(ctx context.Context, name, expectedEnvironmentID string) error {
	return core.RetryPlacementClear(ctx,
		func() (*appv1alpha1.Database, error) {
			return s.fetchDatabaseAs(ctx, AuditVerbUngroup, core.RelCanCreate, name)
		},
		func(d *appv1alpha1.Database) error {
			if d.Labels[core.LabelEnvironment] != expectedEnvironmentID {
				return nil
			}
			return s.setProjectID(ctx, d, "")
		})
}

func applyEnvironmentID(d *appv1alpha1.Database, environmentID string) bool {
	if d.Labels[core.LabelEnvironment] == environmentID && (environmentID != "" || (len(d.Spec.EnvironmentIPAllowList) == 0 && !core.HasNetworkIsolation(d.Labels))) {
		return false
	}
	if environmentID == "" {
		delete(d.Labels, core.LabelEnvironment)
	} else {
		if d.Labels == nil {
			d.Labels = map[string]string{}
		}
		d.Labels[core.LabelEnvironment] = environmentID
	}
	delete(d.Labels, core.LabelNetworkIsolation)
	d.Spec.EnvironmentIPAllowList = nil
	return true
}

func (s *Service) setEnvironmentID(ctx context.Context, d *appv1alpha1.Database, environmentID string) error {
	before := d.DeepCopy()
	if !applyEnvironmentID(d, environmentID) {
		return nil
	}
	MarkRestartFree(before, d)
	resourcemeta.Touch(d, s.Now())
	return s.Client.Patch(ctx, d, client.MergeFromWithOptions(before, client.MergeFromWithOptimisticLock{}))
}
