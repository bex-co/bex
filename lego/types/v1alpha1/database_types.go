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

package v1alpha1

import (
	"slices"
	"strconv"
	"strings"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

const postgresIdentifierMaxBytes = 63

// ValidPostgresIdentifier reports whether name is a safe, unquoted PostgreSQL
// identifier. bex deliberately keeps the create-time database/owner contract
// to lowercase ASCII + underscores: it avoids quoting ambiguities in psql,
// connection URLs, CNPG bootstrap, and Blueprint fromDatabase projections.
func ValidPostgresIdentifier(name string) bool {
	if len(name) == 0 || len(name) > postgresIdentifierMaxBytes {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if (c >= 'a' && c <= 'z') || c == '_' || (i > 0 && c >= '0' && c <= '9') {
			continue
		}
		return false
	}
	return true
}

// ReservedPostgresDatabaseName reports a database name PostgreSQL itself owns.
// Accepted, it either collides with the system catalog database or hands the
// tenant a template it holds no CREATE privilege on (w4/m170).
func ReservedPostgresDatabaseName(name string) bool {
	return name == "postgres" || name == "template0" || name == "template1"
}

// ReservedPostgresRole reports a role bex must never manage: the names CNPG's
// IsRoleReserved refuses (postgres, streaming_replica and the cnpg_ and pg_
// prefixes), whose projection fails the whole Cluster update on add and again
// as a deletion tombstone, wedging the database (w4/m170), and the names
// PostgreSQL refuses to create (public, none), which leave a role that
// silently never exists.
func ReservedPostgresRole(name string) bool {
	if slices.Contains(ReservedPostgresRoleNames, name) {
		return true
	}
	for _, prefix := range ReservedPostgresRolePrefixes {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

// ReservedPostgresRoleNames and ReservedPostgresRolePrefixes are
// ReservedPostgresRole's rule, for a caller that applies it in SQL: Postgres
// Insights leaves every such role's activity out, CNPG's metrics exporter
// (cnpg_metrics_exporter) included (w4/557).
var (
	ReservedPostgresRoleNames    = []string{"postgres", "streaming_replica", "public", "none"}
	ReservedPostgresRolePrefixes = []string{"pg_", "cnpg_"}
)

// DefaultPostgresDatabaseName is the stable legacy/default physical database
// identity derived from the immutable Database metadata.name.
func DefaultPostgresDatabaseName(resourceID string) string {
	return strings.ToLower(strings.ReplaceAll(resourceID, "-", "_"))
}

// EffectiveDatabaseName returns the requested create-time physical database,
// falling back to the stable legacy/default identity when omitted.
func (s DatabaseSpec) EffectiveDatabaseName(resourceID string) string {
	if s.DatabaseName != "" {
		return s.DatabaseName
	}
	return DefaultPostgresDatabaseName(resourceID)
}

// EffectiveDatabaseUser returns the requested create-time owner role,
// independently falling back to the legacy/default role when omitted.
func (s DatabaseSpec) EffectiveDatabaseUser(resourceID string) string {
	if s.DatabaseUser != "" {
		return s.DatabaseUser
	}
	return DefaultPostgresDatabaseName(resourceID) + "_user"
}

// DefaultPostgresVersion is the major an unversioned Database runs: the
// default operand of the CloudNativePG release bex pins (1.30: 18). bex-api
// writes it into spec.version when a create names no version, so the create
// answers the major it will run, as Render's does (w4/m378 t013); the operator
// uses it for an unversioned Database it creates. Bump it with the CNPG chart
// when the default major moves.
//
// It is not the newest major: PostgreSQL 19 is offered for new databases while
// 18 stays the default and the one target of an in-place upgrade, as on Render
// ("PostgreSQL 18 currently remains Render's default version for new databases
// and in-place upgrades", changelog 2026-12-02; w3/m748).
const DefaultPostgresVersion = "18"

// DatabaseSpec is the desired state of a managed PostgreSQL — the Render-style
// "add a Postgres" unit. The operator projects it to a CloudNativePG Cluster in
// the same namespace; the plan sets resources/storage. See
// docs/ADR009-postgresql-management.md.
// +kubebuilder:validation:XValidation:rule="!has(oldSelf.databaseName) ? !has(self.databaseName) : has(self.databaseName) && self.databaseName == oldSelf.databaseName",message="databaseName is immutable"
// +kubebuilder:validation:XValidation:rule="!has(oldSelf.databaseUser) ? !has(self.databaseUser) : has(self.databaseUser) && self.databaseUser == oldSelf.databaseUser",message="databaseUser is immutable"
// +kubebuilder:validation:XValidation:rule="!has(self.defaultUser) || (has(self.users) && self.users.exists(u, u.name == self.defaultUser))",message="defaultUser must name one of users"
type DatabaseSpec struct {
	// Name is the required mutable, user-facing database name. metadata.name is
	// the immutable dpg-... resource id and the data-plane identity used for
	// every CNPG/PVC/Secret/route name.
	// +required
	// Free-form text kept as typed, as on Render (w5/m153, w6/465): blank,
	// padded, of any length and with control characters, so nothing may build
	// an object name, a label or a line of a protocol from it unescaped.
	// metadata.name is the identity.
	// +kubebuilder:validation:MinLength=1
	Name string `json:"name"`

	// DatabaseName is the optional create-time physical PostgreSQL database.
	// Empty preserves the stable legacy/default derived from metadata.name.
	// Once present it is immutable: changing it after CNPG initdb would only
	// change control-plane intent, not the already-created SQL database.
	// +optional
	// +kubebuilder:validation:MaxLength=63
	// +kubebuilder:validation:Pattern=`^[a-z_][a-z0-9_]{0,62}$`
	DatabaseName string `json:"databaseName,omitempty"`

	// DatabaseUser is the optional create-time physical PostgreSQL owner role.
	// Empty independently preserves the stable legacy/default role derived from
	// metadata.name. Once present it is immutable for the same reason as
	// DatabaseName.
	// +optional
	// +kubebuilder:validation:MaxLength=63
	// +kubebuilder:validation:Pattern=`^[a-z_][a-z0-9_]{0,62}$`
	DatabaseUser string `json:"databaseUser,omitempty"`

	// Plan selects the resource allocation (compute + storage + availability):
	// one lego/types/tiers Postgres id. Plans are single-instance; the ≥1-CPU
	// plans (1c-2g, pro-4gb, basic-4gb) can add an HA standby.
	// +optional
	// +kubebuilder:validation:Enum=free;basic-256mb;basic-1gb;"1c-2g";pro-4gb;basic-4gb
	// +kubebuilder:default=free
	Plan string `json:"plan,omitempty"`

	// Version is the major PostgreSQL version (e.g. "16"). Empty => operator default.
	// +optional
	// +kubebuilder:validation:Enum="13";"14";"15";"16";"17";"18";"19"
	Version string `json:"version,omitempty"`

	// StorageGB is the requested volume size (GB). Storage can only grow, never
	// shrink, and a plan change leaves it alone. 0 => the size already
	// allocated (status.allocatedStorageGB), or the plan's default for a new
	// database.
	// +optional
	StorageGB int32 `json:"storageGB,omitempty"`

	// DiskAutoscaling enables automatic grow-only storage increases when the
	// fullest CNPG instance PVC reaches the platform threshold. The operator
	// records every resize in status.diskResizeHistory. It never shrinks a PVC.
	// Render's enableDiskAutoscaling write field / diskAutoscalingEnabled read
	// field map to this intent.
	// +optional
	DiskAutoscaling bool `json:"diskAutoscaling,omitempty"`

	// Public, when true and the controller's BEX_DB_DOMAIN is set, exposes the
	// database at "<name>.<BEX_DB_DOMAIN>" through the shared Postgres-aware SNI
	// proxy (TLS passthrough — Postgres terminates its own TLS). Default: in-cluster only.
	// With the controller's BEX_DB_CLUSTER_ISSUER set, the endpoints serve a
	// publicly trusted certificate (status.externalCertificate); otherwise
	// external connections use sslmode=verify-full against CNPG's own CA.
	// See docs/ADR009-postgresql-management.md.
	// +optional
	Public bool `json:"public,omitempty"`

	// Suspended hibernates the CNPG cluster (cnpg.io/hibernation=on): compute is
	// stopped but the PVC is kept (data survives) — Render's Postgres suspend, the
	// sibling of App/KeyValue suspend. Default: running. See
	// docs/ADR007-restart-suspend-and-resume.md.
	// +optional
	Suspended bool `json:"suspended,omitempty"`

	// RestartedAt, when bumped to a fresh timestamp, triggers a CNPG rolling
	// restart of the primary (the operator stamps the cluster's
	// kubectl.kubernetes.io/restartedAt annotation). Verb-as-timestamp, mirroring
	// App.spec.restartedAt.
	// +optional
	RestartedAt string `json:"restartedAt,omitempty"`

	// IPAllowList restricts the EXTERNAL (public) endpoint to these CIDRs in the
	// shared SNI proxy. Empty => the external endpoint is open to all source IPs.
	// The internal "-rw" path is never affected.
	// Render's ipAllowList; only meaningful when Public. Each entry carries the
	// CIDR enforcement reads plus an optional description that rides along
	// untouched (see IPAllowEntry; the schema is structural — a malformed
	// entry is rejected at admission).
	// +optional
	IPAllowList []IPAllowEntry `json:"ipAllowList,omitempty"`

	// EnvironmentIPAllowList is the environment-layer inbound-IP rule set
	// (w4/m28) — written only by the environment fan-out, rendered as a
	// SECOND MiddlewareTCP chained with IPAllowList's on the external SNI
	// route, so a source must pass both layers (Render's intersection
	// semantics; pre-m28 the fan-out full-replaced IPAllowList itself,
	// clobbering the resource's own rules). CIDRs only — descriptions live on
	// the environment row. Empty means no environment layer; an explicitly
	// empty environment rule list projects the deny-all placeholder instead.
	// +optional
	EnvironmentIPAllowList []string `json:"environmentIPAllowList,omitempty"`

	// WorkspaceIPAllowList is the workspace-layer inbound-IP rule set
	// (w9/m388) — written only by the workspace fan-out and stamped at create,
	// enforced as a THIRD layer on the external SNI route beside IPAllowList
	// and EnvironmentIPAllowList, so a source must pass every layer. CIDRs
	// only — descriptions live on the workspace's row. Empty means no
	// workspace layer; an explicitly empty workspace rule list projects the
	// deny-all placeholder instead.
	// +optional
	WorkspaceIPAllowList []string `json:"workspaceIPAllowList,omitempty"`

	// Pooler, when true, provisions a PgBouncer connection pooler (a CNPG Pooler
	// in transaction mode) for this database; the connection info then surfaces
	// pooled connection strings. Render's connection pooling.
	// +optional
	Pooler bool `json:"pooler,omitempty"`

	// Users are additional managed PostgreSQL login roles, projected to the CNPG
	// cluster's spec.managed.roles. The effective create-time owner role is
	// provisioned by CNPG's bootstrap and is not listed here. Each user's
	// password lives in the referenced Secret's "password" key (created by
	// bex-api, never in status).
	// +optional
	// +listType=map
	// +listMapKey=name
	Users []DatabaseUser `json:"users,omitempty"`

	// DeletedUsers are login-role names removed via the API whose credentials
	// must stop authenticating. The operator retires each one as a NOLOGIN role
	// with a NULL password rather than dropping it, so grants and owned objects
	// survive and a dependency cannot block revocation (w4/m179). Without this
	// tombstone the operator would simply stop listing the role, leaving it
	// valid in Postgres after the API reports successful deletion (codex #8).
	// Durable: re-adding the same name removes it.
	// +optional
	DeletedUsers []string `json:"deletedUsers,omitempty"`

	// DefaultUser names the member of Users that is the database's "default"
	// credential, Render's model: every credential added through
	// POST /postgres/{id}/credentials becomes the new default (w5/m265). Empty
	// keeps the create-time owner as the default. The operator projects the
	// default's credentials into that credential's own Secret
	// (CredentialConnectionSecretName), which status.secretName then names, so
	// connection info, Blueprint fromDatabase references, the pooler and
	// exports all follow it. Listing the owner in
	// DeletedUsers retires its login (Render "deletes" the original user that
	// way) while it keeps owning the database's objects.
	// +optional
	// +kubebuilder:validation:MaxLength=63
	DefaultUser string `json:"defaultUser,omitempty"`

	// Recovery, when set, provisions this Database by restoring another Database's
	// object-store backups to a point in time (PITR) into a NEW instance, instead
	// of initializing an empty database (CNPG bootstrap.recovery). Immutable after
	// first provision. Recovery requires the controller's backup store to be
	// configured. See docs/ADR009-postgresql-management.md.
	// +optional
	Recovery *DatabaseRecovery `json:"recovery,omitempty"`

	// HighAvailability, when true, provisions a replicated CNPG cluster (primary +
	// standby with pod anti-affinity) for this database. Render's
	// enableHighAvailability. Independent of ReadReplicas — a DB can have read
	// replicas without HA. See docs/render-artifacts/postgres-ha.md.
	// +optional
	HighAvailability bool `json:"highAvailability,omitempty"`

	// ReadReplicas declares named read replicas. Each is its own one-instance
	// CNPG replica cluster streaming from the primary (ReadReplicaClusterName),
	// with its own internal host, its own PgBouncer when Pooler is set, and,
	// when Public is true and BEX_DB_DOMAIN is set, its own external SNI
	// hostnames (w6/m467). Independent of the HA toggle, whose standby serves
	// no replica — Render's readReplicas: [{name}] field.
	// See docs/render-artifacts/postgres-ha.md.
	// +optional
	// +listType=map
	// +listMapKey=name
	ReadReplicas []DatabaseReadReplica `json:"readReplicas,omitempty"`

	// FailoverAt, when bumped to a fresh RFC3339 timestamp, requests a CNPG
	// switchover (promote a standby to primary). Only meaningful when
	// HighAvailability is true. Verb-as-timestamp pattern, like RestartedAt.
	// Maps to Render's POST /v1/postgres/{id}/failover.
	// +optional
	FailoverAt string `json:"failoverAt,omitempty"`

	// Exports is the append-only logical-export intent log. bex-api mints an
	// export id and appends a request; the operator projects each request to a
	// pg_dump Job and reports its lifecycle in status.exports. Keeping mechanism
	// out of bex-api preserves the operator -> types <- backend boundary.
	// +optional
	// +listType=map
	// +listMapKey=id
	Exports []DatabaseExportRequest `json:"exports,omitempty"`

	// Parameters are non-default PostgreSQL configuration parameters projected
	// to the CNPG Cluster's spec.postgresql.parameters (postgresql.conf).
	// Key is the parameter name (e.g. "log_min_duration_statement"), value is
	// the string setting. Changes take effect on the next CNPG reconcile;
	// parameters requiring a restart trigger a rolling restart.
	// shared_preload_libraries is always overridden to include pg_stat_statements,
	// and max_connections is always the plan's connection limit.
	// +optional
	Parameters map[string]string `json:"parameters,omitempty"`

	// LogicalReplication, when set, enables the database for logical
	// replication as a publisher, a subscriber or both, as Render's support
	// team enables one (render.com/docs/postgresql-logical-replication;
	// w34/m541, w34/m542). Only bex's operators write it, through bex-api's
	// cluster-internal verb: Render has no API field for it. As a publisher
	// the operator gives PublisherRole the REPLICATION attribute, bounds the
	// WAL a replication slot may retain (max_slot_wal_keep_size), and with
	// AllTables declares the LogicalReplicationAllTablesPublication. As a
	// subscriber it lets SubscriberRole create subscriptions, or creates
	// Subscriptions itself on PostgreSQL 13-15. Absent: none of that, as
	// before.
	// +optional
	LogicalReplication *DatabaseLogicalReplication `json:"logicalReplication,omitempty"`

	// Datadog, when set, runs a Datadog agent beside every instance that
	// reports the database's metrics to the customer's Datadog site, Render's
	// Postgres monitoring (DatabaseDatadog, w6/m1097). Absent: no agent, and
	// the Cluster is what it was before the field existed.
	// +optional
	Datadog *DatabaseDatadog `json:"datadog,omitempty"`
}

// LogicalReplicationAllTablesPublication is the `FOR ALL TABLES` publication
// the operator declares for DatabaseLogicalReplication.AllTables. Creating
// one needs a superuser, which the database's users are not, so CNPG creates
// it; subscribers name it in CREATE SUBSCRIPTION.
const LogicalReplicationAllTablesPublication = "bex_all_tables"

// ConditionLogicalReplication reports a logical-replication database's state
// on the Database: True once the all-tables publication and every
// Subscription (when requested) are applied, False with CNPG's message when
// one failed. Absent while LogicalReplication is not set. It never affects
// Ready.
const ConditionLogicalReplication = "LogicalReplication"

// LogicalSubscriptionsMax caps DatabaseLogicalReplication.Subscriptions:
// PostgreSQL's default max_logical_replication_workers, which every apply
// worker and initial table copy shares. The CRD's MaxItems says the same.
const LogicalSubscriptionsMax = 4

// PgCreateSubscriptionMajor is the first PostgreSQL major with the
// predefined role pg_create_subscription, so the first on which a
// non-superuser can create a subscription: SubscriberRole's majors.
// Subscriptions serve the majors before it.
const PgCreateSubscriptionMajor = 16

// SyncReplicationSlotsMajor is the first PostgreSQL major whose standby
// synchronizes logical replication slots itself (sync_replication_slots), for
// the slots created with failover = true. A publisher with a standby on an
// earlier major keeps every logical slot through a failover with the
// pg_failover_slots module instead (w8/m781).
const SyncReplicationSlotsMajor = 17

// PgUpgradeLogicalSlotsMajor is the first PostgreSQL major from which
// pg_upgrade migrates logical replication slots: an upgrade from an earlier
// major loses every one.
const PgUpgradeLogicalSlotsMajor = 17

// LogicalSubscriptionSSLModes are the sslmode values a Subscription may
// name, as the CRD's enum does; LogicalSubscriptionDefaultSSLMode is the one
// it gets when it names none. verify-ca and verify-full need a root
// certificate the instance does not carry for an arbitrary publisher.
var LogicalSubscriptionSSLModes = []string{"disable", "allow", "prefer", "require"}

const LogicalSubscriptionDefaultSSLMode = "require"

// DatabaseLogicalReplication is a database's logical-replication settings:
// Render's request inputs, minus the database id. A database may be a
// publisher (PublisherRole), a subscriber (SubscriberRole or Subscriptions)
// or both, as Render's request covers "both publishers and subscribers".
// +kubebuilder:validation:XValidation:rule="has(self.publisherRole) || has(self.subscriberRole) || (has(self.subscriptions) && size(self.subscriptions) > 0)",message="logicalReplication names a publisherRole, a subscriberRole or a subscription"
// +kubebuilder:validation:XValidation:rule="has(self.publisherRole) || (!has(self.schemas) && !(has(self.allTables) && self.allTables))",message="schemas and allTables belong to a publisherRole"
type DatabaseLogicalReplication struct {
	// PublisherRole is the credential subscribers connect as: the database's
	// owner or one of Users. It alone gets the REPLICATION attribute.
	// Empty: the database does not publish.
	// +optional
	// +kubebuilder:validation:MaxLength=63
	// +kubebuilder:validation:Pattern=`^[a-z_][a-z0-9_]{0,62}$`
	PublisherRole string `json:"publisherRole,omitempty"`

	// Schemas are the schemas subscribers read. bex-api granted PublisherRole
	// USAGE and SELECT on them when it enabled the publisher; the operator
	// does not read them.
	// +optional
	// +listType=set
	// +kubebuilder:validation:items:MinLength=1
	// +kubebuilder:validation:items:MaxLength=63
	Schemas []string `json:"schemas,omitempty"`

	// AllTables declares LogicalReplicationAllTablesPublication in the
	// database's primary database.
	// +optional
	AllTables bool `json:"allTables,omitempty"`

	// SubscriberRole is the credential that creates subscriptions itself
	// (PostgreSQL 16 and later): the database's owner or one of Users. It
	// alone is made a member of pg_create_subscription, once the cluster
	// runs 16 or later. Empty: no role may create a subscription.
	// +optional
	// +kubebuilder:validation:MaxLength=63
	// +kubebuilder:validation:Pattern=`^[a-z_][a-z0-9_]{0,62}$`
	SubscriberRole string `json:"subscriberRole,omitempty"`

	// Subscriptions are subscriptions the operator creates for the database,
	// as the superuser, on PostgreSQL 13-15, where CREATE SUBSCRIPTION needs
	// a superuser and no bex role is one. Each is a CloudNativePG
	// Subscription in the primary database (LogicalSubscriptionObjectName),
	// connecting to an externalClusters entry for its publisher.
	// +optional
	// +listType=map
	// +listMapKey=name
	// +kubebuilder:validation:MaxItems=4
	Subscriptions []DatabaseLogicalSubscription `json:"subscriptions,omitempty"`
}

// Publishes reports whether lr makes the database a publisher.
func (lr *DatabaseLogicalReplication) Publishes() bool {
	return lr != nil && lr.PublisherRole != ""
}

// Subscribes reports whether lr makes the database a subscriber: a
// subscriber role, or subscriptions bex creates.
func (lr *DatabaseLogicalReplication) Subscribes() bool {
	return lr != nil && (lr.SubscriberRole != "" || len(lr.Subscriptions) > 0)
}

// DatabaseLogicalSubscription is one subscription the operator creates: the
// publisher's connection and the publication it follows.
type DatabaseLogicalSubscription struct {
	// Name is the subscription's name in PostgreSQL.
	// +required
	// +kubebuilder:validation:MaxLength=63
	// +kubebuilder:validation:Pattern=`^[a-z_][a-z0-9_]{0,62}$`
	Name string `json:"name"`

	// Publication is the publication's name in the publisher's database.
	// +required
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=63
	Publication string `json:"publication"`

	// Host, Port, DBName, User and SSLMode are the publisher's connection
	// parameters, as libpq reads them.
	// +required
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=253
	Host string `json:"host"`
	// +optional
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=65535
	Port int32 `json:"port,omitempty"`
	// +required
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=63
	DBName string `json:"dbname"`
	// +required
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=63
	User string `json:"user"`
	// +optional
	// +kubebuilder:validation:Enum=disable;allow;prefer;require
	SSLMode string `json:"sslmode,omitempty"`

	// PasswordSecret is the Secret in the Database's namespace whose
	// "password" key authenticates User. bex-api writes it.
	// +required
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=253
	PasswordSecret string `json:"passwordSecret"`
}

// LogicalSubscriptionObjectName names what one of db's Subscriptions is
// made of: the CloudNativePG Subscription and the password Secret,
// "<db>-sub-<the first 10 hex of sha256(name)>". A subscription name has
// underscores, which a Kubernetes name may not.
func LogicalSubscriptionObjectName(db, name string) string {
	return db + "-sub-" + nameDigest(name)
}

// DatabaseReadReplica declares one named read replica of a Database: its own
// reader instance, addressable by its own SNI hostname when the Database is
// Public. Render's readReplicas item shape.
type DatabaseReadReplica struct {
	// Name is the replica's display name, Render's readReplica name: what
	// the dashboard shows, and what a replica set replaced by name (REST and
	// MCP readReplicas, GraphQL setDatabaseReadReplicas, a Blueprint) matches
	// a kept replica by. Unique among the Database's replicas.
	// +required
	Name string `json:"name"`
	// Key is the replica's identity when it differs from Name: its id
	// ("<db>-ro-<key>", ReadReplicaID), its CNPG cluster, Services, Pooler,
	// certificate names, metering and Datadog ids, and its
	// readReplicaStatuses entry all derive from IDKey, never from Name, so a
	// rename moves none of them (w6/m1160). Empty means Name, which every
	// replica declared before keys existed keeps. bex-api sets it once, never
	// changes it, and carries it over when the set is replaced by name: a
	// rename stores the replica's former name, and a new replica whose name
	// is the key of a replica the Database already declares gets one of its
	// own. A key is a DNS label that fits "<db>-ro-<key>" in 63 characters.
	// +optional
	Key string `json:"key,omitempty"`
	// RestartedAt is an RFC3339 timestamp stamped by
	// POST /v1/postgres/{replicaId}/restart to trigger a rolling restart of
	// only this replica's CNPG Cluster without restarting the primary or
	// sibling replicas (w5/m1055). The operator applies the newer of
	// Database.spec.restartedAt and this timestamp onto the replica Cluster.
	// +optional
	RestartedAt string `json:"restartedAt,omitempty"`
}

// IDKey is the replica's identity: its Key, or its Name when it has none.
// Every name derived from a replica (ReadReplicaID, ReadReplicaClusterName,
// ReadReplicaServiceName, ReadReplicaPoolerName) takes it.
func (r DatabaseReadReplica) IDKey() string {
	if r.Key != "" {
		return r.Key
	}
	return r.Name
}

// DatabaseUser is an additional managed PostgreSQL login role on a Database.
type DatabaseUser struct {
	// Name is the role name (a valid unquoted PostgreSQL identifier).
	// +required
	Name string `json:"name"`

	// SecretName references a Secret in the Database's namespace whose "password"
	// key holds the role's password (a CNPG basic-auth Secret referenced by
	// spec.managed.roles[].passwordSecret). bex-api creates a distinct Secret for
	// every credential issuance so a stale or concurrent Secret cannot be adopted.
	// +optional
	SecretName string `json:"secretName,omitempty"`

	// OwnerPrivileges makes the role a member of the database owner role, so it
	// can use every object the owner has created, and lets it create databases
	// as the owner can. Render credentials are interchangeable defaults; the
	// native auxiliary users (POST …/users) keep this false and are granted
	// nothing.
	// +optional
	OwnerPrivileges bool `json:"ownerPrivileges,omitempty"`

	// CreatedAt is when bex-api issued the credential: Render's credential
	// list answers it as createdAt. A credential issued before bex-api recorded
	// it reads its password Secret's creation time instead.
	// +optional
	CreatedAt *metav1.Time `json:"createdAt,omitempty"`
}

// ApplicationSecretName is the "<id>-app" Secret: the create-time owner's
// credentials (username/password/dbname/host/port/uri), in CNPG's key set.
// The operator writes it for a database created since w22/078, with Render's
// 32-character password; CNPG generated it for one created before.
func ApplicationSecretName(resourceID string) string { return resourceID + "-app" }

// DatabasePrivateHost is a Database's private host, "<id>-a": a bare name
// with no dot, as Render's `dpg-<id>-a` (w22/072). The operator has CNPG
// keep a read-write Service of that name on the primary, which resolves
// inside the workspace's namespace through a pod's DNS search path.
func DatabasePrivateHost(resourceID string) string { return resourceID + "-a" }

// PoolerSecretName is the operator-owned Secret whose "uri" targets the
// Database's PgBouncer Service with the create-time owner's credential (and,
// before w8-routine/440, with whichever credential was the default).
// PoolerConnectionSecretName names the one for another default credential.
func PoolerSecretName(resourceID string) string { return resourceID + "-pooler-app" }

// Storage-increase stamps on a Database (RFC 3339, UTC). Render allows one
// storage increase every 6 hours (w2/m317, w6/202), so bex-api's manual-resize
// paths and the operator's disk autoscaler both wait StorageIncreaseWait after
// the later of the two (LastStorageIncrease).
const (
	// AnnotationDiskAutoscaleAt is written by the operator when disk
	// autoscaling grows the volume.
	AnnotationDiskAutoscaleAt = "app.bex.co/disk-autoscale-at"
	// AnnotationStorageIncreasedAt is written by bex-api when it applies a
	// manual storage increase (REST/GraphQL/MCP update or Blueprint sync).
	AnnotationStorageIncreasedAt = "app.bex.co/storage-increased-at"
)

// StorageIncreaseWait is how long after a storage increase, manual or
// autoscaled, the next one waits. Render: "After you increase a database's
// storage, you can't increase it again for 6 hours"
// (render.com/docs/postgresql-creating-connecting, read 2026-12-01).
const StorageIncreaseWait = 6 * time.Hour

// NextStorageIncrease is when storage may next grow: the last increase plus
// StorageIncreaseWait, zero when an increase is allowed now. bex-api's
// CheckStorageIncreaseWait and the Database view's nextStorageIncreaseAt
// share it so the dashboard's storage control renders the same cooldown the
// server enforces instead of reimplementing the wait.
func (d *Database) NextStorageIncrease(now time.Time) time.Time {
	last := d.LastStorageIncrease()
	if last.IsZero() {
		return time.Time{}
	}
	if next := last.Add(StorageIncreaseWait); now.Before(next) {
		return next
	}
	return time.Time{}
}

// MajorUpgradePending reports a known desired major ahead of the known
// observed one: an accepted major-version upgrade whose target is not yet
// running. An empty desired version (the operator default) or an unobserved
// cluster is never pending, so first provisioning and unchanged databases keep
// their meaning.
func MajorUpgradePending(desired, observed string) bool {
	want, wantErr := strconv.Atoi(desired)
	have, haveErr := strconv.Atoi(observed)
	return wantErr == nil && haveErr == nil && have > 0 && want > have
}

// IsUpgrading reports whether d is undergoing or waiting to start a PostgreSQL
// major-version upgrade (observed in DBPhaseUpgrading or accepted in
// spec.version ahead of status.currentVersion).
func (d *Database) IsUpgrading() bool {
	return d != nil && (d.Status.Phase == DBPhaseUpgrading || MajorUpgradePending(d.Spec.Version, d.Status.CurrentVersion))
}

// LastStorageIncrease is the later of the operator's autoscale stamp and
// bex-api's manual-increase stamp, zero when neither is set or parses.
func (d *Database) LastStorageIncrease() time.Time {
	var last time.Time
	for _, key := range []string{AnnotationDiskAutoscaleAt, AnnotationStorageIncreasedAt} {
		if at, err := time.Parse(time.RFC3339, d.Annotations[key]); err == nil && at.After(last) {
			last = at
		}
	}
	return last
}

// A full database's record on a Database (w6/m730): Render suspends a
// database that exceeds its storage limit, and suspends it again if its owner
// resumes it and waits too long to add storage. The operator writes all four.
const (
	// AnnotationStorageFullSuspended marks a suspension the operator made
	// because the database's storage was full (RFC 3339, UTC). bex-api reads
	// it for the "admin" suspender and the POSTGRES_STORAGE_FULL reason; the
	// operator turns it into AnnotationStorageFullResumed once the database
	// runs again.
	AnnotationStorageFullSuspended = "app.bex.co/storage-full-suspended"
	// AnnotationStorageFullResumed is when the database ran again after that
	// suspension (RFC 3339, UTC): the grace window before a database still
	// full is suspended again starts here.
	AnnotationStorageFullResumed = "app.bex.co/storage-full-resumed"
	// AnnotationStorageFullGB is the storage size, in GB, the database was
	// full at. A larger size starts a new window: the owner added storage.
	AnnotationStorageFullGB = "app.bex.co/storage-full-gb"
	// AnnotationStorageFullSince is the first sample of the current run of
	// full samples (RFC 3339, UTC); a sample with room clears it, while one
	// still waiting for requested growth to reach the volume holds it.
	AnnotationStorageFullSince = "app.bex.co/storage-full-since"
)

// StorageFullResumeGrace is how long a database suspended because its
// storage was full may stay full after its owner resumes it, or adds storage,
// before it is suspended again (w6/m730): Render's "If you wait too long
// after resuming, Render will suspend your database again", with a window
// Render does not publish. bex-api names it in the suspension's reason.
const StorageFullResumeGrace = 30 * time.Minute

// PoolerPort is the port in-cluster pooled connection strings name: PgBouncer's
// 6432, as Render's pooled URLs use (w2/m316), on the database's own private
// host (w6/m1095). The pooler Service also keeps serving 5432 and 6432, so
// pooled URIs handed out before keep working. External pooled strings stay on
// 5432, reached by the -pool host (a signed-off difference).
const PoolerPort = 6432

// DefaultConnectionSecretName is the one Secret that held a rotated
// default credential before w8-routine/440. It was rewritten in place at
// every rotation, so a fromDatabase reference to it never changed name and a
// Blueprint sync planned nothing from the second rotation on. The operator
// no longer writes it; one that exists is an earlier credential's Secret,
// which services and release records may still reference.
func DefaultConnectionSecretName(resourceID string) string { return resourceID + "-default-app" }

const (
	defaultConnectionInfix = "-default-"
	poolerConnectionInfix  = "-pooler-"
	connectionSecretSuffix = "-app"
	userSecretInfix        = "-user-"
)

// CredentialConnectionSecretName is the Secret holding the connection details
// of a default credential other than the owner: CNPG's "-app" key set with
// that credential's login, named after the credential Secret bex-api issued
// it with ("<id>-user-<generation>" → "<id>-default-<generation>-app"). Each
// issuance has its own, so a rotation changes the Secret a fromDatabase
// reference names and the next Blueprint sync re-points it (w8-routine/440),
// while a service not synced yet keeps reading the credential it was synced
// with, as Render's literal value does.
func CredentialConnectionSecretName(resourceID, userSecretName string) string {
	generation := strings.TrimPrefix(userSecretName, resourceID+userSecretInfix)
	return resourceID + defaultConnectionInfix + generation + connectionSecretSuffix
}

// PoolerConnectionSecretName is the pooled counterpart of the connection
// Secret connectionSecret: "<id>-pooler-<generation>-app" for a credential's
// own Secret, else PoolerSecretName (CNPG's owner Secret, and the legacy
// DefaultConnectionSecretName).
func PoolerConnectionSecretName(resourceID, connectionSecret string) string {
	rest, ok := strings.CutPrefix(connectionSecret, resourceID+defaultConnectionInfix)
	if generation, own := strings.CutSuffix(rest, connectionSecretSuffix); ok && own && generation != "" {
		return resourceID + poolerConnectionInfix + generation + connectionSecretSuffix
	}
	return PoolerSecretName(resourceID)
}

// DatabaseIDFromSecretName inverts the connection Secret names a fromDatabase
// reference can carry: "<id>-app", "<id>-default-app", "<id>-pooler-app",
// "<id>-default-<generation>-app" and "<id>-pooler-<generation>-app". A
// generation never contains "-" (it is hex, or a legacy role name), and a
// minted Database id never contains either infix.
func DatabaseIDFromSecretName(secretName string) (string, bool) {
	for _, suffix := range []string{PoolerSecretName(""), DefaultConnectionSecretName("")} {
		if id, ok := strings.CutSuffix(secretName, suffix); ok && id != "" {
			return id, true
		}
	}
	rest, ok := strings.CutSuffix(secretName, connectionSecretSuffix)
	if !ok || rest == "" {
		return "", false
	}
	for _, infix := range []string{poolerConnectionInfix, defaultConnectionInfix} {
		if i := strings.LastIndex(rest, infix); i > 0 && !strings.Contains(rest[i+len(infix):], "-") {
			return rest[:i], true
		}
	}
	return rest, true
}

// ConnectionSecretName is the Secret the Database's default credential should
// be read from: the default credential's own Secret when one is set, else
// CNPG's.
func (d *Database) ConnectionSecretName() string {
	if d.Spec.DefaultUser == "" {
		return ApplicationSecretName(d.Name)
	}
	for _, u := range d.Spec.Users {
		if u.Name == d.Spec.DefaultUser && u.SecretName != "" {
			return CredentialConnectionSecretName(d.Name, u.SecretName)
		}
	}
	return DefaultConnectionSecretName(d.Name)
}

// CurrentConnectionSecretName is the Secret consumers read now:
// status.secretName, which the operator moves only once the Secret is
// current, else CNPG's before the first reconcile.
func (d *Database) CurrentConnectionSecretName() string {
	if d.Status.SecretName != "" {
		return d.Status.SecretName
	}
	return ApplicationSecretName(d.Name)
}

// CurrentPoolerSecretName is the pooled Secret consumers read now, the
// pooled counterpart of CurrentConnectionSecretName.
func (d *Database) CurrentPoolerSecretName() string {
	return PoolerConnectionSecretName(d.Name, d.CurrentConnectionSecretName())
}

// DefaultCredential names the login that is the database's default.
func (s DatabaseSpec) DefaultCredential(resourceID string) string {
	if s.DefaultUser != "" {
		return s.DefaultUser
	}
	return s.EffectiveDatabaseUser(resourceID)
}

// DatabaseRecovery restores a new Database from a source Database's backups.
type DatabaseRecovery struct {
	// SourceDatabase is the name of the Database whose object-store backups to
	// restore from (its CNPG serverName in the shared destination path).
	// +required
	SourceDatabase string `json:"sourceDatabase"`

	// SourceBackupServerName is the exact CNPG archive generation to restore.
	// Major upgrades move WAL/base backups to a new per-major serverName; keeping
	// the resolved value in recovery intent avoids guessing whether a source is
	// still on its legacy unsuffixed archive.
	// +optional
	SourceBackupServerName string `json:"sourceBackupServerName,omitempty"`

	// TargetTime is the RFC3339 point in time to recover to (PITR). Empty =>
	// recover to the latest available point (the end of the WAL stream).
	// +optional
	TargetTime string `json:"targetTime,omitempty"`
}

// DatabaseExportRequest is one logical pg_dump requested through bex-api.
// The id is minted by lego/backend/internal/id and is safe as a Kubernetes
// label/name component. RequestedAt is RFC3339 and anchors artifact retention.
type DatabaseExportRequest struct {
	// ID is the opaque exp-... export id.
	// +required
	ID string `json:"id"`

	// RequestedAt is when bex-api accepted the request (RFC3339).
	// +required
	RequestedAt string `json:"requestedAt"`
}

// DatabaseExportPhase is the honest lifecycle of a logical export.
// +kubebuilder:validation:Enum=created;running;available;failed;expiring;expired
type DatabaseExportPhase string

const (
	DatabaseExportCreated   DatabaseExportPhase = "created"
	DatabaseExportRunning   DatabaseExportPhase = "running"
	DatabaseExportAvailable DatabaseExportPhase = "available"
	DatabaseExportFailed    DatabaseExportPhase = "failed"
	DatabaseExportExpiring  DatabaseExportPhase = "expiring"
	DatabaseExportExpired   DatabaseExportPhase = "expired"
)

// DatabaseExportFailureCode is the closed structured cause of a failed logical
// export Job, projected from Kubernetes's JobFailed condition reason
// (w37/m1114). Empty when the Job failed without one of these causes (for
// example, a single-attempt failure with BackoffLimit=0).
// +kubebuilder:validation:Enum=timed_out;retries_exhausted
type DatabaseExportFailureCode string

const (
	DatabaseExportFailureTimedOut         DatabaseExportFailureCode = "timed_out"
	DatabaseExportFailureRetriesExhausted DatabaseExportFailureCode = "retries_exhausted"
)

// DatabaseExportStatus is the operator-observed state for one request. The
// artifact key and object-store coordinates are control-plane data only; API
// adapters expose a freshly presigned URL, never the credential Secret.
type DatabaseExportStatus struct {
	// ID matches DatabaseExportRequest.ID.
	// +required
	ID string `json:"id"`

	// Phase is created, running, available, failed, expiring, or expired.
	// +required
	Phase DatabaseExportPhase `json:"phase"`

	// CreatedAt is the accepted request time (RFC3339).
	// +optional
	CreatedAt string `json:"createdAt,omitempty"`

	// StartedAt is when Kubernetes first reported the export Job active.
	// +optional
	StartedAt string `json:"startedAt,omitempty"`

	// CompletedAt is when the artifact became available or the Job failed.
	// +optional
	CompletedAt string `json:"completedAt,omitempty"`

	// ExpiresAt is the seven-day artifact-retention deadline (RFC3339).
	// +optional
	ExpiresAt string `json:"expiresAt,omitempty"`

	// ObjectKey is the full s3:// bucket/key written by the export Job.
	// +optional
	ObjectKey string `json:"objectKey,omitempty"`

	// Filename is the browser download name (Render-compatible .dir.tar.gz).
	// +optional
	Filename string `json:"filename,omitempty"`

	// FailureReason is populated for failed export or expiry Jobs.
	// +optional
	FailureReason string `json:"failureReason,omitempty"`

	// FailureCode is the closed structured failure cause for a failed export
	// Job (timed_out or retries_exhausted). Empty when unobserved or when a
	// zero-retry export failed on its single attempt.
	// +optional
	FailureCode DatabaseExportFailureCode `json:"failureCode,omitempty"`
}

// DatabasePhase mirrors the provisioning and major-upgrade lifecycle.
// +kubebuilder:validation:Enum=Pending;Provisioning;Upgrading;Ready;Failed
type DatabasePhase string

const (
	DBPhasePending      DatabasePhase = "Pending"
	DBPhaseProvisioning DatabasePhase = "Provisioning"
	DBPhaseUpgrading    DatabasePhase = "Upgrading"
	DBPhaseReady        DatabasePhase = "Ready"
	DBPhaseFailed       DatabasePhase = "Failed"
)

// DatabaseExternalCertificate names which server certificate a public
// Database's external endpoints present (status.externalCertificate).
// +kubebuilder:validation:Enum=Pending;PubliclyTrusted
type DatabaseExternalCertificate string

const (
	// DBExternalCertificatePending: the operator manages a publicly trusted
	// certificate for this Database, but CNPG does not serve it (yet, or any
	// more): it is still being issued, or is being withdrawn after external
	// access was turned off. The endpoints present CNPG's generated
	// certificate, which only the cluster's own CA verifies.
	DBExternalCertificatePending DatabaseExternalCertificate = "Pending"
	// DBExternalCertificatePubliclyTrusted: CNPG serves the operator-managed
	// publicly trusted (Let's Encrypt) certificate on every external endpoint,
	// so clients verify against their system trust store and need no
	// downloaded CA (w2/m245, Render parity).
	DBExternalCertificatePubliclyTrusted DatabaseExternalCertificate = "PubliclyTrusted"
)

// ConditionPublicCertificateReady reports the publicly trusted certificate of
// a public Database or Key Value (w2/m245, w4/m357). It never affects Ready:
// a Database serves CNPG's own certificate meanwhile, and a Key Value serves
// internally while its external TLS listener waits for the certificate.
const ConditionPublicCertificateReady = "PublicCertificateReady"

// PublicCertificateReady reasons. Issued is the True reason. bex-api reads a
// reason in PublicCertificateFailedReasons as failed (issuance stopped until
// cert-manager's next retry, or the issued Secret cannot be served) and any
// other False reason as pending.
const (
	ReasonPublicCertificateIssued  = "Issued"
	ReasonPublicCertificateIssuing = "Issuing"
	// ReasonPublicCertificateRateLimited: the CA refused the order with its
	// rate limit (Let's Encrypt's new-certificates-per-registered-domain
	// budget for bex.co, w4/m357). cert-manager retries with backoff.
	ReasonPublicCertificateRateLimited = "RateLimited"
	// ReasonPublicCertificateIssuanceFailed: cert-manager's last issuance
	// attempt failed for any other reason. It retries with backoff.
	ReasonPublicCertificateIssuanceFailed = "IssuanceFailed"
)

// PublicCertificateFailedReasons is every PublicCertificateReady reason that
// means issuance failed rather than is still in progress: the two cert-manager
// failures above plus the Database reconciler's own (Certificate write, issued
// Secret unreadable or untrusted, CA bundle write).
var PublicCertificateFailedReasons = []string{
	ReasonPublicCertificateRateLimited, ReasonPublicCertificateIssuanceFailed,
	"CertificateFailed", "CertificateSecretUnavailable", "CertificateUntrusted", "CASecretFailed",
}

// Ready-condition reasons the operator sets on a Database. A failed one is
// what bex-api publishes as an unavailable database's statusReasonCode, which
// clients translate (w5/079), so renaming one is an API change. A Key Value
// shares Provisioned, NetworkPolicyFailed and StorageShrinkRejected.
const (
	ReasonProvisioned         = "Provisioned"
	ReasonMajorVersionUpgrade = "MajorVersionUpgrade"
	// ReasonRecovering: a recovery's restore (CloudNativePG's full-recovery
	// Job: the base backup, then WAL replay to the target time) has not
	// finished. bex-api reads it as Render's recovery_in_progress (w6/m731).
	ReasonRecovering = "Recovering"

	// ReasonRecoveryFailed: a recovery's restore failed, or made no progress
	// within the operator's bound, before the database ever served. It stays
	// failed until deleted; bex-api reads it as Render's recovery_failed
	// (w6/m731).
	ReasonRecoveryFailed               = "RecoveryFailed"
	ReasonClusterFailed                = "ClusterFailed"
	ReasonClusterReadFailed            = "ClusterReadFailed"
	ReasonNetworkPolicyFailed          = "NetworkPolicyFailed"
	ReasonDiskAutoscalingFailed        = "DiskAutoscalingFailed"
	ReasonExportFailed                 = "ExportFailed"
	ReasonPoolerFailed                 = "PoolerFailed"
	ReasonPostUpgradeBackupFailed      = "PostUpgradeBackupFailed"
	ReasonMajorVersionUpgradeFailed    = "MajorVersionUpgradeFailed"
	ReasonStorageShrinkRejected        = "StorageShrinkRejected"
	ReasonRecoveryUnavailable          = "RecoveryUnavailable"
	ReasonBackupStoreUnavailable       = "BackupStoreUnavailable"
	ReasonScheduledBackupFailed        = "ScheduledBackupFailed"
	ReasonScheduledBackupCleanupFailed = "ScheduledBackupCleanupFailed"
	// ReasonExtensionsFailed: a new database's managed extensions (vector)
	// could not be installed, so it is not reported available (w4/m223).
	ReasonExtensionsFailed = "ExtensionsFailed"
)

// DatabaseStatus is the observed state of a Database.
type DatabaseStatus struct {
	// Phase is the high-level lifecycle state.
	// +optional
	Phase DatabasePhase `json:"phase,omitempty"`

	// AllocatedStorageGB is the grow-only storage high-water mark accepted by
	// the operator. It is intentionally status-only: API adapters use it to
	// reject an explicit shrink before persisting intent, while the operator
	// still verifies the live CNPG Cluster before every projection.
	// +optional
	AllocatedStorageGB int32 `json:"allocatedStorageGB,omitempty"`

	// ObservedStorageGB is the spec.storageGB value associated with the accepted
	// high-water mark. It lets the controller distinguish a new explicit shrink
	// request from an unchanged below-plan legacy value during plan changes.
	// +optional
	ObservedStorageGB int32 `json:"observedStorageGB,omitempty"`

	// CurrentVersion is the PostgreSQL major version reported by CNPG for the
	// active PGDATA image. During a major upgrade this remains the source version
	// until the upgraded cluster is healthy, while spec.version already holds
	// the target.
	// +optional
	CurrentVersion string `json:"currentVersion,omitempty"`

	// CurrentMinorVersion is the numeric minor component of the observed
	// PGDATA image for CurrentVersion. Empty until the image identifies it.
	// +optional
	CurrentMinorVersion string `json:"currentMinorVersion,omitempty"`

	// DiskResizeHistory is a bounded, newest-last audit trail of automatic
	// storage growth. The operator is the sole writer; credentials and other
	// sensitive values never enter it.
	// +optional
	DiskResizeHistory []DatabaseDiskResizeStatus `json:"diskResizeHistory,omitempty"`

	// Host is the in-cluster read-write hostname (CNPG "<cluster>-rw" Service).
	// +optional
	Host string `json:"host,omitempty"`

	// Port the database listens on.
	// +optional
	Port int32 `json:"port,omitempty"`

	// SecretName is the CNPG-generated Secret holding the app credentials and the
	// ready-made connection URI (keys: username, password, dbname, host, port, uri).
	// The internal Database URL is that Secret's "uri" — the operator never copies
	// the password into status.
	// +optional
	SecretName string `json:"secretName,omitempty"`

	// ExternalHost is the public SNI hostname when Public is set (empty otherwise).
	// The external URL is postgresql://<user>:<pass>@<ExternalHost>:5432/<db>
	// (credentials from SecretName); bex-api adds ?sslmode=verify-full only while
	// the endpoint presents CNPG's private CA (see ExternalCertificate). DNS for
	// the host must point at the edge.
	// +optional
	ExternalHost string `json:"externalHost,omitempty"`

	// ReservedExternalHost is the SNI hostname kept for this database's
	// external endpoint whether or not it is public, wherever the platform has
	// a database domain (w9/140). Render answers the external connection
	// string for every database, including one whose IP allow list admits
	// nothing, so a private database's connection info names this host.
	// Nothing routes it: pg-sni-proxy routes only a Public database, and a
	// private one requests no publicly trusted certificate.
	// +optional
	ReservedExternalHost string `json:"reservedExternalHost,omitempty"`

	// ExternalCertificate reports which certificate the external endpoints
	// present. Empty: CNPG's generated certificate (or no external endpoint);
	// clients verify it only against the cluster's own CA. PubliclyTrusted: a
	// publicly trusted certificate that verifies against system roots. Pending:
	// a publicly trusted certificate is managed but not served (issuing, or
	// being withdrawn).
	// +optional
	ExternalCertificate DatabaseExternalCertificate `json:"externalCertificate,omitempty"`

	// PoolerHost is the in-cluster host PgBouncer answers on at PoolerPort
	// when Pooler is enabled (empty otherwise): the private host, "<name>-a",
	// once it serves PgBouncer's port, as Render's pooled URL is its direct
	// one on 6432 (w6/m1095), and the Pooler's own Service,
	// "<name>-pooler.<ns>.svc", until then. The pooled internal URL routes
	// through it: postgresql://<user>:<pass>@<PoolerHost>:<PoolerPort>/<db>.
	// +optional
	PoolerHost string `json:"poolerHost,omitempty"`

	// PoolerExternalHost is the public SNI hostname for the pooled endpoint when
	// both Pooler and Public are set (empty otherwise).
	// +optional
	PoolerExternalHost string `json:"poolerExternalHost,omitempty"`

	// BackupsEnabled is true when the controller projected the Barman Cloud WAL
	// archiver plugin plus a plugin-method ScheduledBackup for this database (the
	// plan opts in and the backup store is configured) — the signal that
	// recovery/PITR is available.
	// +optional
	BackupsEnabled bool `json:"backupsEnabled,omitempty"`

	// BackupServerName is the Barman archive generation currently receiving WAL
	// and base backups. The first major uses the Database name; each
	// successful major upgrade moves to <name>-pg<major> to avoid timeline/system
	// ID collisions across pg_upgrade boundaries.
	// +optional
	BackupServerName string `json:"backupServerName,omitempty"`

	// BackupEndpointURL and BackupS3SecretName are the non-secret coordinates
	// bex-api needs to presign an available logical export. Credentials remain in
	// the named Secret and are read only after can_view_sensitive authorization.
	// +optional
	BackupEndpointURL string `json:"backupEndpointURL,omitempty"`

	// +optional
	BackupS3SecretName string `json:"backupS3SecretName,omitempty"`

	// Exports reports the lifecycle and artifact identity for requested logical
	// pg_dump exports. The operator is the sole writer.
	// +optional
	// +listType=map
	// +listMapKey=id
	Exports []DatabaseExportStatus `json:"exports,omitempty"`

	// HighAvailabilityEnabled reports whether a replicated CNPG cluster (≥2 ready
	// instances) is active. Render's highAvailabilityEnabled read field; reflects
	// the cluster's real state, not just spec.highAvailability.
	// +optional
	HighAvailabilityEnabled bool `json:"highAvailabilityEnabled,omitempty"`

	// ReadReplicaStatuses has one entry per spec.readReplicas entry with the
	// resolved internal + external connection hosts for that named replica.
	// +optional
	// +listType=map
	// +listMapKey=name
	ReadReplicaStatuses []DatabaseReadReplicaStatus `json:"readReplicaStatuses,omitempty"`

	// CurrentPrimary is the CNPG pod name currently serving as primary, surfaced
	// as an observability aid after a failover. Empty until HA is active.
	// bex extension (Render reports HA state but not the pod name).
	// +optional
	CurrentPrimary string `json:"currentPrimary,omitempty"`

	// CurrentPrimaryTimestamp is CNPG's status.currentPrimaryTimestamp: when
	// CurrentPrimary was promoted (RFC3339). The control plane orders primary
	// changes by it, so postgres_cluster_leader_changed records once per
	// promotion even when two observers read the CR at different moments.
	// +optional
	CurrentPrimaryTimestamp string `json:"currentPrimaryTimestamp,omitempty"`

	// LastFailoverAt records the spec.failoverAt value the controller last acted
	// on, so the controller only triggers a switchover once per request.
	// +optional
	LastFailoverAt string `json:"lastFailoverAt,omitempty"`

	// ObservedGeneration is the .metadata.generation the controller last reconciled.
	// +optional
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`

	// Provisioned is set the first time the controller reports the Database
	// Ready and never cleared; suspending a database that has not yet served
	// leaves it false (w4/m223). bex-api reads it to tell a restart of an
	// established database (Render's `config_restart`) from its first
	// provision (`creating`), since the controller reuses the Provisioning
	// phase for both (w4/m137).
	// +optional
	Provisioned bool `json:"provisioned,omitempty"`

	// LastBackup is the most recent terminal base backup CNPG reported for this
	// database, projected so the control plane can turn "a backup finished" into
	// a durable event without ever reading CNPG resources itself. Nil until the
	// first backup reaches a terminal phase.
	// +optional
	LastBackup *DatabaseLastBackupStatus `json:"lastBackup,omitempty"`

	// ActiveBackup is the CNPG base backup running right now, if any — the
	// start edge of Render's postgres_pitr_checkpoint_started. Nil when no
	// backup is in flight.
	// +optional
	ActiveBackup *DatabaseActiveBackupStatus `json:"activeBackup,omitempty"`

	// LastOOMKilledAt is the RFC3339 completion time of the most recent
	// out-of-memory kill observed on a postgres container of this database's
	// CNPG instances (w37/m1014). Monotonic: kept across pod restarts or
	// recreations so a two-pass control-plane outage debounce still sees the
	// kill that caused the outage. Empty until an OOM kill is observed.
	// +optional
	LastOOMKilledAt string `json:"lastOOMKilledAt,omitempty"`

	// WALArchiveCoverageEnd is the RFC3339 time of the last successful WAL
	// archival observed when WALArchiving became False (w37/m1014) — Render's
	// postgres_wal_archive_failed coverageEnd. Kept while the failure lasts
	// and cleared when archiving recovers or backups turn off. Empty when the
	// last archival could not be observed.
	// +optional
	WALArchiveCoverageEnd string `json:"walArchiveCoverageEnd,omitempty"`

	// Conditions represent the current state (Ready).
	// +listType=map
	// +listMapKey=type
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// DatabaseLastBackupStatus is the non-secret summary of one completed or failed
// CNPG base backup. It deliberately carries no object-store coordinates and no
// credentials: it exists so a level-triggered observer can detect the edge and
// name the backup, not so a client can fetch the artifact.
type DatabaseLastBackupStatus struct {
	// Name is the CNPG Backup object's name — the stable identity a control
	// plane keys its "already reported this one" checkpoint on.
	// +required
	Name string `json:"name"`

	// Phase is CNPG's terminal backup phase, lowercased: completed or failed.
	// +required
	Phase string `json:"phase"`

	// StartedAt / CompletedAt are RFC3339, copied from CNPG's own timestamps.
	// +optional
	StartedAt string `json:"startedAt,omitempty"`

	// +optional
	CompletedAt string `json:"completedAt,omitempty"`

	// Error is CNPG's failure message for a failed backup, empty otherwise.
	// +optional
	Error string `json:"error,omitempty"`

	// Scheduled distinguishes a nightly ScheduledBackup run from an on-demand
	// one (an API-triggered backup, or the post-major-upgrade base backup).
	// +optional
	Scheduled bool `json:"scheduled,omitempty"`
}

// DatabaseActiveBackupStatus names one in-flight CNPG base backup.
type DatabaseActiveBackupStatus struct {
	// Name is the CNPG Backup object's name, the same identity
	// DatabaseLastBackupStatus.Name carries once it finishes.
	// +required
	Name string `json:"name"`

	// StartedAt is RFC3339, copied from CNPG.
	// +optional
	StartedAt string `json:"startedAt,omitempty"`
}

// DatabaseDiskResizeStatus records one operator-triggered, grow-only storage
// resize. UsedBytes and CapacityBytes are the kubelet volume-stat sample that
// crossed the threshold; FromGB/ToGB are the persisted Database intent.
type DatabaseDiskResizeStatus struct {
	// At is the RFC3339 time the operator accepted the resize.
	// +required
	At string `json:"at"`

	// +required
	FromGB int32 `json:"fromGB"`

	// +required
	ToGB int32 `json:"toGB"`

	// +optional
	UsedBytes int64 `json:"usedBytes,omitempty"`

	// +optional
	CapacityBytes int64 `json:"capacityBytes,omitempty"`
}

// DatabaseReadReplicaStatus reports the resolved connection URLs for one named
// read replica declared in spec.readReplicas.
type DatabaseReadReplicaStatus struct {
	// Name is the spec.readReplicas entry's IDKey: its key, or its name when
	// it has none, so a renamed replica keeps its entry (w6/m1160).
	// +required
	Name string `json:"name"`
	// InternalHost is the in-cluster hostname of this replica's own instance
	// ("<db>-ro-<key>.<ns>.svc", ReadReplicaServiceName), never the primary
	// or the HA standby (w6/m467). Empty while the replica cannot be
	// provisioned (a plan or storage outside replica eligibility).
	// +optional
	InternalHost string `json:"internalHost,omitempty"`
	// ExternalHost is the per-replica public SNI hostname
	// ("<db>-ro-<key>.<BEX_DB_DOMAIN>") when the Database is Public.
	// +optional
	ExternalHost string `json:"externalHost,omitempty"`
	// PoolerHost is the in-cluster host of this replica's own PgBouncer, on
	// PoolerPort, when Pooler is set: Render gives each replica of a pooled
	// database its own pool (w6/m458, w6/m467). It is the replica's
	// InternalHost once that Service serves PgBouncer's port (w6/m1095), and
	// its Pooler's Service, "<db>-rp-<key>.<ns>.svc" (ReadReplicaPoolerName),
	// until then.
	// +optional
	PoolerHost string `json:"poolerHost,omitempty"`
	// PoolerExternalHost is the public SNI hostname of this replica's
	// PgBouncer ("<db>-rp-<key>.<BEX_DB_DOMAIN>") when the Database is
	// Public and pooled.
	// +optional
	PoolerExternalHost string `json:"poolerExternalHost,omitempty"`
	// Syncing reports whether this read replica is actively streaming and
	// replaying WAL from its primary (w4/m511, ADR009 § Stale read-replica
	// detection). True while streaming (and during the hysteresis window before
	// a break counts as stale); false once non-syncing has persisted for at
	// least the stale threshold (2 minutes). Nil while the replica is not yet
	// ready/observed or while the database is suspended.
	// +optional
	Syncing *bool `json:"syncing,omitempty"`
	// SyncStoppedAt is the RFC3339 timestamp when the current non-syncing
	// streak began, cleared when syncing resumes. While now - SyncStoppedAt is
	// below the stale threshold Syncing remains true (hysteresis); once it
	// crosses the threshold Syncing becomes false and SyncStoppedAt stays
	// pinned for the episode so the control plane keys one
	// postgres_read_replica_stale event per episode.
	// +optional
	SyncStoppedAt string `json:"syncStoppedAt,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
// +kubebuilder:printcolumn:name="Plan",type=string,JSONPath=`.spec.plan`
// +kubebuilder:printcolumn:name="Host",type=string,JSONPath=`.status.host`,priority=1

// Database is a managed PostgreSQL instance (projected to a CloudNativePG Cluster).
type Database struct {
	metav1.TypeMeta `json:",inline"`
	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// +required
	Spec DatabaseSpec `json:"spec"`
	// +optional
	Status DatabaseStatus `json:"status,omitzero"`
}

// +kubebuilder:object:root=true

// DatabaseList contains a list of Database.
type DatabaseList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []Database `json:"items"`
}

func init() {
	SchemeBuilder.Register(&Database{}, &DatabaseList{})
}
