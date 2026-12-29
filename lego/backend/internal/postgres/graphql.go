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
	"encoding"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/types/datacenters"
)

// Render's dashboard GraphQL calls a managed Postgres a "database" (query
// database(id), databaseStatusQuery, ...) — captured live — even though its REST
// noun is "postgres". bex mirrors that split: REST /v1/postgres, GraphQL
// database* (which also matches bex's own Database CRD).
var postgresGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "Database",
	Fields: graphql.Fields{
		"id":           gqlutil.StrField(func(v PostgresView) any { return v.ID }),
		"name":         gqlutil.StrField(func(v PostgresView) any { return v.Name }),
		"plan":         gqlutil.StrField(func(v PostgresView) any { return v.Plan }),
		"version":      gqlutil.StrField(func(v PostgresView) any { return v.Version }),
		"minorVersion": gqlutil.OptionalStrField(func(v PostgresView) any { return v.MinorVersion }),
		"status":       gqlutil.StrField(func(v PostgresView) any { return v.Status }),
		// Null when omitted, as REST and MCP omit them (gqlutil.OptionalStrField).
		"statusReason":            gqlutil.OptionalStrField(func(v PostgresView) any { return v.StatusReason }),
		"statusReasonCode":        gqlutil.OptionalStrField(func(v PostgresView) any { return v.StatusReasonCode }),
		"databaseName":            gqlutil.StrField(func(v PostgresView) any { return v.DatabaseName }),
		"databaseUser":            gqlutil.StrField(func(v PostgresView) any { return v.DatabaseUser }),
		"defaultUser":             gqlutil.StrField(func(v PostgresView) any { return v.DefaultUser }), // the current default login (w4/610)
		"diskSizeGB":              gqlutil.IntField(func(v PostgresView) any { return v.DiskSizeGB }),
		"diskAutoscalingEnabled":  gqlutil.BoolField(func(v PostgresView) any { return v.DiskAutoscalingEnabled }),
		"highAvailabilityEnabled": gqlutil.BoolField(func(v PostgresView) any { return v.HighAvailabilityEnabled }),
		// highAvailabilityRequested (bex extension, w2/m171) now equals
		// highAvailabilityEnabled; kept for older dashboard builds.
		"highAvailabilityRequested": gqlutil.BoolField(func(v PostgresView) any { return v.HighAvailabilityRequested }),
		// highAvailabilityReady (bex extension, w2/059) is the observed standby:
		// HA on and two instances ready.
		"highAvailabilityReady": gqlutil.BoolField(func(v PostgresView) any { return v.HighAvailabilityReady }),
		"readReplicas":          gqlutil.Typed(graphql.NewList(readReplicaViewGQLType), func(v PostgresView) any { return v.ReadReplicas }),
		"suspended":             gqlutil.StrField(func(v PostgresView) any { return v.Suspended }),
		"suspenders":            gqlutil.StrsField(func(v PostgresView) any { return v.Suspenders }),
		"role":                  gqlutil.StrField(func(v PostgresView) any { return v.Role }),
		"primaryPostgresID":     gqlutil.OptionalStrField(func(v PostgresView) any { return v.PrimaryPostgresID }),
		"createdAt":             gqlutil.StrField(func(v PostgresView) any { return v.CreatedAt }),
		"updatedAt":             gqlutil.StrField(func(v PostgresView) any { return v.UpdatedAt }),
		// expiresAt: Render's free-database expiry, null for a paid plan (w8/m126).
		"expiresAt":    gqlutil.OptionalStrField(func(v PostgresView) any { return v.ExpiresAt }),
		"region":       gqlutil.StrField(func(v PostgresView) any { return v.Region }),
		"dataCenter":   gqlutil.DataCenterField(func(v PostgresView) datacenters.DataCenter { return v.DataCenter }),
		"dashboardUrl": gqlutil.StrField(func(v PostgresView) any { return v.DashboardURL }),
		"externalHost": gqlutil.StrField(func(v PostgresView) any { return v.ExternalHost }),
		"public":       gqlutil.BoolField(func(v PostgresView) any { return v.Public }),
		// The hosts the connection strings name, without credentials: the
		// Environment editor's Use Internal URL builds a pasted External URL's
		// internal form from them with no secret view (w1/m699, bex
		// extension). Null when the database has none.
		"internalHost":     gqlutil.OptionalStrField(func(v PostgresView) any { return v.InternalHost }),
		"internalPoolHost": gqlutil.OptionalStrField(func(v PostgresView) any { return v.InternalPoolHost }),
		"externalPoolHost": gqlutil.OptionalStrField(func(v PostgresView) any { return v.ExternalPoolHost }),
		"externalUrlHost":  gqlutil.OptionalStrField(func(v PostgresView) any { return v.ExternalURLHost }),
		// upgradeNotice: what the major-version upgrade this mutation started
		// drops (a publisher's logical slots before PostgreSQL 17, w34/m543);
		// null on every other answer (bex extension).
		"upgradeNotice": gqlutil.OptionalStrField(func(v PostgresView) any { return v.UpgradeNotice }),
		// externalCertificate: publiclyTrusted, pending or failed, null without
		// an external endpoint (w4/m357, bex extension).
		"externalCertificate":       gqlutil.OptionalStrField(func(v PostgresView) any { return v.ExternalCertificate }),
		"externalCertificateReason": gqlutil.OptionalStrField(func(v PostgresView) any { return v.ExternalCertificateReason }),
		"ipAllowList":               gqlutil.StrsField(func(v PostgresView) any { return core.AllowListCIDRs(v.IPAllowList) }),
		"ipAllowListEntries":        gqlutil.Typed(graphql.NewList(gqlutil.IPAllowEntryType), func(v PostgresView) any { return v.IPAllowList }),
		// datadogSite is the Datadog site the database's metrics go to ("US1"),
		// null when it is not monitored (w2/130, bex extension). The API key is
		// never readable.
		"datadogSite":    gqlutil.OptionalStrField(func(v PostgresView) any { return v.DatadogSite }),
		"poolerEnabled":  gqlutil.BoolField(func(v PostgresView) any { return v.PoolerEnabled }),
		"connectionPool": gqlutil.StrField(func(v PostgresView) any { return v.ConnectionPool }),
		"backupsEnabled": gqlutil.BoolField(func(v PostgresView) any { return v.BackupsEnabled }),
		"ownerId":        gqlutil.StrField(func(v PostgresView) any { return v.OwnerID }),
		"projectId":      gqlutil.OptionalStrField(func(v PostgresView) any { return v.ProjectID }),
		"environmentId":  gqlutil.OptionalStrField(func(v PostgresView) any { return v.EnvironmentID }),
		// passwordEncryption: Render's default for future password changes,
		// scram-sha-256 or md5 (w2/106).
		"passwordEncryption": gqlutil.StrField(func(v PostgresView) any { return v.PasswordEncryption }),
		// blueprintId: the Blueprint managing this database, null when nothing
		// does (w4/m125, bex extension).
		"blueprintId": gqlutil.OptionalStrField(func(v PostgresView) any { return v.BlueprintID }),
		// Render's almost-full warning reads these three (w3/m656,
		// storage_usage.go).
		// The guided version-upgrade page reads these two (w3/m676,
		// upgrade_run.go): the last upgrade's attempt record, null before
		// bex-api accepted one, and the one major the page offers.
		"lastUpgradeRun": gqlutil.Typed(databaseUpgradeRunGQLType, func(v PostgresView) any {
			if v.LastUpgradeRun == nil {
				return nil
			}
			return *v.LastUpgradeRun
		}),
		"versionUpgradeAvailable": gqlutil.OptionalStrField(func(v PostgresView) any { return v.VersionUpgradeAvailable }),
		// When storage may next grow (RFC 3339), null when an increase is
		// allowed now. bex extension: the dashboard's storage control reads
		// the server's cooldown from it (w2/m317's 6-hour rule) instead of
		// walking an edit into POSTGRES_STORAGE_INCREASE_TOO_SOON.
		"nextStorageIncreaseAt": gqlutil.OptionalStrField(func(v PostgresView) any { return v.NextStorageIncreaseAt }),
		// hasDatadogAPIKey: whether Datadog monitoring is on, Render's
		// DatabaseFields read; the key itself is never read back (w6/m1097).
		"hasDatadogAPIKey":   gqlutil.BoolField(func(v PostgresView) any { return v.HasDatadogAPIKey }),
		"storageTotal":       {Type: graphql.String, Resolve: resolveStorageTotal},
		"storageUsed":        {Type: graphql.String, Resolve: resolveStorageUsed},
		"storageUsedPercent": {Type: graphql.Float, Resolve: resolveStorageUsedPercent},
	},
})

// databaseUpgradeRunGQLType is Render's lastUpgradeRun: one major-version
// upgrade's attempt (w3/m676). state is Render's enum, IN_PROGRESS, SUCCEEDED
// or FAILED; acknowledged is whether a member dismissed its result.
// fromVersion is a bex extension.
var databaseUpgradeRunGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "DatabaseUpgradeRun",
	Fields: graphql.Fields{
		"runId":        gqlutil.ReqStrField(func(v UpgradeRunView) any { return v.RunID }),
		"startedAt":    gqlutil.ReqStrField(func(v UpgradeRunView) any { return v.StartedAt }),
		"state":        gqlutil.ReqStrField(func(v UpgradeRunView) any { return v.State }),
		"toVersion":    gqlutil.ReqStrField(func(v UpgradeRunView) any { return v.ToVersion }),
		"fromVersion":  gqlutil.OptionalStrField(func(v UpgradeRunView) any { return v.FromVersion }),
		"acknowledged": gqlutil.ReqBoolField(func(v UpgradeRunView) any { return v.Acknowledged }),
	},
})

// databaseExtensionGQLType is Render's databaseExtensions entry (w3/m676): an
// installed extension and whether it blocks an upgrade to the default major,
// the one an in-place upgrade targets.
var databaseExtensionGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "DatabaseExtension",
	Fields: graphql.Fields{
		"name":                  gqlutil.ReqStrField(func(v DatabaseExtensionView) any { return v.Name }),
		"blocksUpgradeDatabase": gqlutil.ReqBoolField(func(v DatabaseExtensionView) any { return v.BlocksUpgradeDatabase }),
	},
})

// readReplicaConnectionInfoGQLType is the host-only connection info for one
// named read replica as surfaced in the postgres view. Passwords are omitted;
// use databaseConnectionInfo for credentials.
var readReplicaConnectionInfoGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "ReadReplicaConnectionInfo",
	Fields: graphql.Fields{
		"internalHost":     gqlutil.StrField(func(v ReadReplicaConnectionInfo) any { return v.InternalHost }),
		"externalHost":     gqlutil.StrField(func(v ReadReplicaConnectionInfo) any { return v.ExternalHost }),
		"internalPoolHost": gqlutil.StrField(func(v ReadReplicaConnectionInfo) any { return v.InternalPoolHost }),
		"externalPoolHost": gqlutil.StrField(func(v ReadReplicaConnectionInfo) any { return v.ExternalPoolHost }),
	},
})

// readReplicaViewGQLType is one named read replica entry in a postgres object.
// Render requires id + name; connectionInfo is a bex host-only extension (w5/066).
var readReplicaViewGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "ReadReplicaView",
	Fields: graphql.Fields{
		"id":   gqlutil.StrField(func(v ReadReplicaView) any { return v.ID }),
		"name": gqlutil.StrField(func(v ReadReplicaView) any { return v.Name }),
		// Dereferenced: gqlutil.Field asserts the value type, so a
		// *ReadReplicaConnectionInfo would resolve every host to null.
		"connectionInfo": gqlutil.Typed(readReplicaConnectionInfoGQLType, func(v ReadReplicaView) any {
			if v.ConnectionInfo == nil {
				return nil
			}
			return *v.ConnectionInfo
		}),
	},
})

// replicaConnectionStringsGQLType is one entry in databaseConnectionInfo's
// readReplicaConnectionStrings — the full connection strings (with password)
// for a named read replica.
var replicaConnectionStringsGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "ReplicaConnectionStrings",
	Fields: graphql.Fields{
		"name":                         gqlutil.StrField(func(v ReplicaConnectionStrings) any { return v.Name }),
		"internalConnectionString":     gqlutil.StrField(func(v ReplicaConnectionStrings) any { return v.InternalConnectionString }),
		"externalConnectionString":     gqlutil.StrField(func(v ReplicaConnectionStrings) any { return v.ExternalConnectionString }),
		"internalConnectionPoolString": gqlutil.StrField(func(v ReplicaConnectionStrings) any { return v.InternalConnectionPoolString }),
		"externalConnectionPoolString": gqlutil.StrField(func(v ReplicaConnectionStrings) any { return v.ExternalConnectionPoolString }),
	},
})

// databaseBackupGQLType is one physical base backup in object storage.
var databaseBackupGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "DatabaseBackup",
	Fields: graphql.Fields{
		"id":        gqlutil.StrField(func(v BackupView) any { return v.ID }),
		"status":    gqlutil.StrField(func(v BackupView) any { return v.Status }),
		"createdAt": gqlutil.StrField(func(v BackupView) any { return v.CreatedAt }),
	},
})

// databaseExportGQLType is one Render-shaped logical export. url is freshly
// presigned on every list read that selects it, after can_view_sensitive
// authorization, and each such read records one download (w21/105); a read that
// does not select url mints no URL, and urlExpiresAt is then empty.
var databaseExportGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "DatabaseExport",
	Fields: graphql.Fields{
		"id":            gqlutil.StrField(func(v ExportView) any { return v.ID }),
		"createdAt":     gqlutil.StrField(func(v ExportView) any { return v.CreatedAt }),
		"status":        gqlutil.StrField(func(v ExportView) any { return v.Status }),
		"url":           gqlutil.StrField(func(v ExportView) any { return v.URL }),
		"urlExpiresAt":  gqlutil.StrField(func(v ExportView) any { return v.URLExpiresAt }),
		"expiresAt":     gqlutil.StrField(func(v ExportView) any { return v.ExpiresAt }),
		"filename":      gqlutil.StrField(func(v ExportView) any { return v.Filename }),
		"failureReason": gqlutil.StrField(func(v ExportView) any { return v.FailureReason }),
	},
})

// databaseRecoveryRetentionGQLType is the workspace plan's point-in-time
// recovery window (w7/m453, a Bex extension the dashboard's recovery picker
// names), in logRetention's shape: core.PITRRetention, at which every REST,
// GraphQL and MCP recovery is floored.
var databaseRecoveryRetentionGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "DatabaseRecoveryRetention",
	Fields: graphql.Fields{
		// plan is the database's workspace plan; days how far back it restores.
		"plan": gqlutil.ReqStrField(func(r *RecoveryRetention) any { return r.Plan }),
		"days": gqlutil.Typed(graphql.NewNonNull(graphql.Int), func(r *RecoveryRetention) any { return r.Days }),
		// upgradePlan/upgradeDays name the cheapest plan that restores further
		// back; null on the longest window.
		"upgradePlan": gqlutil.OptionalStrField(func(r *RecoveryRetention) any { return r.UpgradePlan }),
		"upgradeDays": gqlutil.IntField(func(r *RecoveryRetention) any {
			if r.UpgradeDays == 0 {
				return nil
			}
			return r.UpgradeDays
		}),
	},
})

// databaseRecoveryInfoGQLType mirrors Render's postgres recovery info.
var databaseRecoveryInfoGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "DatabaseRecoveryInfo",
	Fields: graphql.Fields{
		"enabled":              gqlutil.BoolField(func(v RecoveryInfoView) any { return v.Enabled }),
		"earliestRecoveryTime": gqlutil.StrField(func(v RecoveryInfoView) any { return v.EarliestRecoveryTime }),
		"latestRecoveryTime": &graphql.Field{
			Type:        graphql.String,
			Description: "The end of the last completed base backup, not the last restorable time: a recovery can also reach later changes.",
			Resolve:     gqlutil.Field(func(v RecoveryInfoView) any { return v.LatestRecoveryTime }),
		},
		"backups": gqlutil.Typed(graphql.NewList(databaseBackupGQLType), func(v RecoveryInfoView) any { return v.Backups }),
		// retention is null where no plan applies and without backups.
		"retention": gqlutil.Typed(databaseRecoveryRetentionGQLType, func(v RecoveryInfoView) any { return v.Retention }),
		// recoveryPlans is null without backups: the plans a recovery may
		// choose, the source's and every higher tier (w6/m732).
		"recoveryPlans": gqlutil.Typed(graphql.NewList(graphql.NewNonNull(graphql.String)), func(v RecoveryInfoView) any { return v.RecoveryPlans }),
	},
})

// databaseUserGQLType is one additional managed login role (no password).
var databaseUserGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "DatabaseUser",
	Fields: graphql.Fields{
		"name": gqlutil.StrField(func(v PostgresUserView) any { return v.Name }),
	},
})

// databaseCredentialGQLType is Render's postgresUser: a login, whether it is
// the database's default credential (w5/m265), when it was issued and its open
// connections (w8-routine/441). openConnections is null when the database
// cannot be queried, and on a mutation's answer.
var databaseCredentialGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "DatabaseCredential",
	Fields: graphql.Fields{
		"username":  gqlutil.StrField(func(v PostgresCredentialView) any { return v.Username }),
		"default":   gqlutil.ReqBoolField(func(v PostgresCredentialView) any { return v.Default }),
		"createdAt": gqlutil.OptionalStrField(func(v PostgresCredentialView) any { return v.CreatedAt }),
		"openConnections": gqlutil.IntField(func(v PostgresCredentialView) any {
			if v.OpenConnections == nil {
				return nil
			}
			return *v.OpenConnections
		}),
	},
})

// credentialMutation is a credential write that answers the resulting list.
func credentialMutation(op func(context.Context, string, string) ([]PostgresCredentialView, error), description string) *graphql.Field {
	return &graphql.Field{
		Type:        graphql.NewList(databaseCredentialGQLType),
		Description: description,
		Args: graphql.FieldConfigArgument{
			"id":       gqlutil.ReqArg(graphql.String),
			"username": gqlutil.ReqArg(graphql.String),
		},
		Resolve: func(p graphql.ResolveParams) (any, error) {
			return op(p.Context, p.Args["id"].(string), p.Args["username"].(string))
		},
	}
}

// databaseUserWithPasswordGQLType is createDatabaseUser's one-time result, the
// only place a role's generated password is surfaced.
var databaseUserWithPasswordGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "DatabaseUserWithPassword",
	Fields: graphql.Fields{
		"name":     gqlutil.StrField(func(v CreateUserResult) any { return v.Name }),
		"password": gqlutil.StrField(func(v CreateUserResult) any { return v.Password }),
	},
})

// databaseInstanceTypeGQLType renders DatabaseInstanceType — the create
// dialog's plan-picker source, the managed-Postgres sibling of apps'
// instanceTypes. A bex extension (see DatabaseInstanceType's doc comment):
// Render's dashboard has no public query to mirror, so this is REST/MCP-free
// by design, recorded in w5/m8's README rather than left silently asymmetric.
var databaseInstanceTypeGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "DatabaseInstanceType",
	Fields: graphql.Fields{
		"id":                        gqlutil.StrField(func(t DatabaseInstanceType) any { return t.ID }),
		"name":                      gqlutil.StrField(func(t DatabaseInstanceType) any { return t.Name }),
		"cpu":                       gqlutil.StrField(func(t DatabaseInstanceType) any { return t.CPU }),
		"memory":                    gqlutil.StrField(func(t DatabaseInstanceType) any { return t.Memory }),
		"storageGB":                 gqlutil.IntField(func(t DatabaseInstanceType) any { return t.StorageGB }),
		"maxStorageGB":              gqlutil.IntField(func(t DatabaseInstanceType) any { return t.MaxStorageGB }),
		"supportsDiskAutoscaling":   gqlutil.BoolField(func(t DatabaseInstanceType) any { return t.SupportsDiskAutoscaling }),
		"supportsConnectionPooling": gqlutil.BoolField(func(t DatabaseInstanceType) any { return t.SupportsConnectionPooling }),
		"maxReadReplicas":           gqlutil.IntField(func(t DatabaseInstanceType) any { return t.MaxReadReplicas }),
		"readReplicaMinStorageGB":   gqlutil.IntField(func(t DatabaseInstanceType) any { return t.ReadReplicaMinStorageGB }),
		// The plan offers high availability (w8/m43) — the same predicate the
		// write paths enforce, so the dashboard never re-derives it from cpu.
		"supportsHighAvailability": gqlutil.BoolField(func(t DatabaseInstanceType) any { return t.SupportsHighAvailability }),
		"monthlyUsd":               gqlutil.StrField(func(t DatabaseInstanceType) any { return t.MonthlyUSD }),
		// One GB of one instance's storage a month on this plan, which the
		// plan review's Storage line multiplies by size and instances (w3/m674).
		"storageMonthlyUsdPerGB": gqlutil.StrField(func(t DatabaseInstanceType) any { return t.StorageMonthlyUSDPerGB }),
		// The plan's connection limit, which Render's Active Connections chart
		// reads beside its title, as the Key Value one does (w6/138).
		"maxConnections": gqlutil.Typed(graphql.NewNonNull(graphql.Int), func(t DatabaseInstanceType) any { return t.MaxConnections }),
	},
})

var connectionInfoGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "PostgresConnectionInfo",
	Fields: graphql.Fields{
		"password":                     gqlutil.StrField(func(v PostgresConnectionInfo) any { return v.Password }),
		"internalConnectionString":     gqlutil.StrField(func(v PostgresConnectionInfo) any { return v.InternalConnectionString }),
		"externalConnectionString":     gqlutil.StrField(func(v PostgresConnectionInfo) any { return v.ExternalConnectionString }),
		"internalConnectionPoolString": gqlutil.StrField(func(v PostgresConnectionInfo) any { return v.InternalConnectionPoolString }),
		"externalConnectionPoolString": gqlutil.StrField(func(v PostgresConnectionInfo) any { return v.ExternalConnectionPoolString }),
		"psqlCommand":                  gqlutil.StrField(func(v PostgresConnectionInfo) any { return v.PSQLCommand }),
		"serverCaCertificate":          gqlutil.StrField(func(v PostgresConnectionInfo) any { return v.ServerCACertificate }),
		"externalCertificate":          gqlutil.OptionalStrField(func(v PostgresConnectionInfo) any { return v.ExternalCertificate }),
		"externalCertificateReason":    gqlutil.OptionalStrField(func(v PostgresConnectionInfo) any { return v.ExternalCertificateReason }),
		"readReplicaConnectionStrings": gqlutil.Typed(graphql.NewList(replicaConnectionStringsGQLType), func(v PostgresConnectionInfo) any { return v.ReadReplicaConnectionStrings }),
	},
})

var readReplicaInputGQLType = graphql.NewInputObject(graphql.InputObjectConfig{
	Name: "DatabaseReadReplicaInput",
	Fields: graphql.InputObjectConfigFieldMap{
		"name": &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String)},
	},
})

// readReplicaArgs reads the readReplicas argument, shared by createDatabase
// and setDatabaseReadReplicas; an absent argument reads as no replicas.
func readReplicaArgs(args map[string]any) []ReadReplicaInput {
	items, _ := args["readReplicas"].([]any)
	replicas := make([]ReadReplicaInput, 0, len(items))
	for _, item := range items {
		replicas = append(replicas, ReadReplicaInput{Name: item.(map[string]any)["name"].(string)})
	}
	return replicas
}

// databaseLogGQLType is one CNPG log line — timestamp, message, and labels
// (service/instance/type) — the same Render shape as app log entries.
var databaseLogGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "DatabaseLogEntry",
	Fields: graphql.Fields{
		"timestamp": gqlutil.StrField(func(e DatabaseLogEntry) any { return e.Timestamp }),
		"message":   gqlutil.StrField(func(e DatabaseLogEntry) any { return e.Message }),
		"instance":  gqlutil.StrField(func(e DatabaseLogEntry) any { return e.Labels["instance"] }),
		"type":      gqlutil.StrField(func(e DatabaseLogEntry) any { return e.Labels["type"] }),
	},
})

// --- insights GQL types ---

var processViewGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "DatabaseProcess",
	Fields: graphql.Fields{
		"pid":             gqlutil.IntField(func(v ProcessView) any { return v.PID }),
		"userName":        gqlutil.StrField(func(v ProcessView) any { return v.UserName }),
		"applicationName": gqlutil.StrField(func(v ProcessView) any { return v.ApplicationName }),
		"state":           gqlutil.StrField(func(v ProcessView) any { return v.State }),
		"query":           gqlutil.StrField(func(v ProcessView) any { return v.Query }),
		"masked":          gqlutil.BoolField(func(v ProcessView) any { return v.Masked }),
		"waitEventType":   gqlutil.StrField(func(v ProcessView) any { return v.WaitEventType }),
		"waitEvent":       gqlutil.StrField(func(v ProcessView) any { return v.WaitEvent }),
		"durationSeconds": gqlutil.IntField(func(v ProcessView) any { return v.DurationSeconds }),
	},
})

var topQueryViewGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "DatabaseTopQuery",
	Fields: graphql.Fields{
		"query":          gqlutil.StrField(func(v TopQueryView) any { return v.Query }),
		"masked":         gqlutil.BoolField(func(v TopQueryView) any { return v.Masked }),
		"calls":          gqlutil.IntField(func(v TopQueryView) any { return v.Calls }),
		"totalTimeMs":    gqlutil.FloatField(func(v TopQueryView) any { return v.TotalTimeMs }),
		"meanTimeMs":     gqlutil.FloatField(func(v TopQueryView) any { return v.MeanTimeMs }),
		"rows":           gqlutil.IntField(func(v TopQueryView) any { return v.Rows }),
		"sharedHitBlks":  gqlutil.IntField(func(v TopQueryView) any { return v.SharedHitBlks }),
		"sharedReadBlks": gqlutil.IntField(func(v TopQueryView) any { return v.SharedReadBlks }),
	},
})

var databaseSizeViewGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "DatabaseSizeInfo",
	Fields: graphql.Fields{
		"name":       gqlutil.StrField(func(v DatabaseSizeView) any { return v.Name }),
		"sizeBytes":  gqlutil.IntField(func(v DatabaseSizeView) any { return v.SizeBytes }),
		"sizePretty": gqlutil.StrField(func(v DatabaseSizeView) any { return v.SizePretty }),
	},
})

var tableSizeViewGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "TableSizeInfo",
	Fields: graphql.Fields{
		"schema":     gqlutil.StrField(func(v TableSizeView) any { return v.Schema }),
		"name":       gqlutil.StrField(func(v TableSizeView) any { return v.Name }),
		"sizeBytes":  gqlutil.IntField(func(v TableSizeView) any { return v.SizeBytes }),
		"sizePretty": gqlutil.StrField(func(v TableSizeView) any { return v.SizePretty }),
	},
})

var indexSizeViewGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "IndexSizeInfo",
	Fields: graphql.Fields{
		"schema":     gqlutil.StrField(func(v IndexSizeView) any { return v.Schema }),
		"table":      gqlutil.StrField(func(v IndexSizeView) any { return v.Table }),
		"name":       gqlutil.StrField(func(v IndexSizeView) any { return v.Name }),
		"sizeBytes":  gqlutil.IntField(func(v IndexSizeView) any { return v.SizeBytes }),
		"sizePretty": gqlutil.StrField(func(v IndexSizeView) any { return v.SizePretty }),
	},
})

var sizesViewGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "DatabaseSizes",
	Fields: graphql.Fields{
		"database": gqlutil.Typed(databaseSizeViewGQLType, func(v SizesView) any { return v.Database }),
		"tables":   gqlutil.Typed(graphql.NewList(tableSizeViewGQLType), func(v SizesView) any { return v.Tables }),
		"indexes":  gqlutil.Typed(graphql.NewList(indexSizeViewGQLType), func(v SizesView) any { return v.Indexes }),
	},
})

var tableScanViewGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "DatabaseTableScan",
	Fields: graphql.Fields{
		"schema":        gqlutil.StrField(func(v TableScanView) any { return v.Schema }),
		"name":          gqlutil.StrField(func(v TableScanView) any { return v.Name }),
		"seqScans":      gqlutil.IntField(func(v TableScanView) any { return v.SeqScans }),
		"seqScanRows":   gqlutil.IntField(func(v TableScanView) any { return v.SeqScanRows }),
		"indexScans":    gqlutil.IntField(func(v TableScanView) any { return v.IndexScans }),
		"indexScanRows": gqlutil.IntField(func(v TableScanView) any { return v.IndexScanRows }),
		"liveRows":      gqlutil.IntField(func(v TableScanView) any { return v.LiveRows }),
		"deadRows":      gqlutil.IntField(func(v TableScanView) any { return v.DeadRows }),
	},
})

var parameterOverrideViewGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "DatabaseParameterOverride",
	Fields: graphql.Fields{
		"name":        gqlutil.StrField(func(v ParameterOverrideView) any { return v.Name }),
		"setting":     gqlutil.StrField(func(v ParameterOverrideView) any { return v.Setting }),
		"unit":        gqlutil.StrField(func(v ParameterOverrideView) any { return v.Unit }),
		"source":      gqlutil.StrField(func(v ParameterOverrideView) any { return v.Source }),
		"description": gqlutil.StrField(func(v ParameterOverrideView) any { return v.Description }),
	},
})

// parameterSpecViewGQLType is the tenant's DECLARED overrides
// (Database.spec.parameters) — read-only since parameterOverrides was retired
// (w2/066); a database that declares any keeps applying them. Distinct from
// DatabaseParameterOverride above, which is the observed pg_settings config and
// is mostly the operator's (w6/m133).
var parameterSpecViewGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "DatabaseParameterSpec",
	Fields: graphql.Fields{
		"name":              gqlutil.StrField(func(v ParameterSpecView) any { return v.Name }),
		"value":             gqlutil.StrField(func(v ParameterSpecView) any { return v.Value }),
		"observationStatus": gqlutil.ReqStrField(func(v ParameterSpecView) any { return v.ObservationStatus }),
		"observedSetting":   gqlutil.StrField(func(v ParameterSpecView) any { return v.ObservedSetting }),
		"observedUnit":      gqlutil.StrField(func(v ParameterSpecView) any { return v.ObservedUnit }),
	},
})

type databaseQueryRow struct {
	Values []any
}

type databaseQueryResult struct {
	Columns   []string
	Rows      []databaseQueryRow
	RowCount  int
	Truncated bool
}

var databaseQueryRowGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "DatabaseQueryRow",
	Fields: graphql.Fields{
		"values": gqlutil.StrsField(func(v databaseQueryRow) any { return v.Values }),
	},
})

var databaseQueryResultGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "DatabaseQueryResult",
	Fields: graphql.Fields{
		"columns":   gqlutil.StrsField(func(v databaseQueryResult) any { return v.Columns }),
		"rows":      gqlutil.Typed(graphql.NewList(databaseQueryRowGQLType), func(v databaseQueryResult) any { return v.Rows }),
		"rowCount":  gqlutil.IntField(func(v databaseQueryResult) any { return v.RowCount }),
		"truncated": gqlutil.BoolField(func(v databaseQueryResult) any { return v.Truncated }),
	},
})

func queryResultForGraphQL(result QueryResult) databaseQueryResult {
	rows := make([]databaseQueryRow, len(result.Rows))
	for i, row := range result.Rows {
		values := make([]any, len(row))
		for j, value := range row {
			values[j] = queryCellString(value)
		}
		rows[i] = databaseQueryRow{Values: values}
	}
	return databaseQueryResult{
		Columns:   result.Columns,
		Rows:      rows,
		RowCount:  result.RowCount,
		Truncated: result.Truncated,
	}
}

// queryCellString preserves NULL while rendering pgx values deterministically
// for GraphQL's tabular string cells. REST and MCP retain the native JSON values.
func queryCellString(value any) any {
	if value == nil {
		return nil
	}
	switch v := value.(type) {
	case string:
		return v
	case []byte:
		return base64.StdEncoding.EncodeToString(v)
	case time.Time:
		return v.Format(time.RFC3339Nano)
	case encoding.TextMarshaler:
		if text, err := v.MarshalText(); err == nil {
			return string(text)
		}
	}
	// Arrays and json/jsonb text become compact JSON, unescaped because the
	// cell is displayed rather than embedded in HTML. A JSON null is therefore
	// the string "null", distinct from SQL NULL's nil.
	var encoded strings.Builder
	enc := json.NewEncoder(&encoded)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(value); err == nil {
		return strings.TrimSuffix(encoded.String(), "\n")
	}
	return fmt.Sprint(value)
}

// postgresSuspendedFilter reads databases' suspended argument as REST's GET
// /v1/postgres reads its filter: exactly one value (w6/401).
func postgresSuspendedFilter(values []string) ([]string, error) {
	value, err := resourcemeta.PostgresListSuspended(values)
	if value == "" {
		return nil, err
	}
	return []string{value}, nil
}

// GraphQLQuery returns the database read fields (Render dashboard nouns).
func (s *Service) GraphQLQuery() graphql.Fields {
	return graphql.Fields{
		"databases": &graphql.Field{ // list; Render lists via env, bex offers a top-level list
			Type: graphql.NewList(postgresGQLType),
			Args: gqlutil.DatastoreFilterArgs(gqlutil.PageArgs(graphql.FieldConfigArgument{
				// ownerId mirrors Render's REST/MCP databases list filter (w6/m2/t004).
				"ownerId": gqlutil.Arg(graphql.String),
				// includeReplicas optionally includes synthesized role="replica"
				// rows beside primaries; defaults to false so existing Dashboard
				// primary tables do not duplicate replica rows (w5/m1055).
				"includeReplicas": gqlutil.Arg(graphql.Boolean),
				// cursor/limit are bex's paged twin of this top-level dashboard list.
				// The result remains [Database], so existing dashboard selections stay valid.
			})),
			Resolve: func(p graphql.ResolveParams) (any, error) {
				ownerID := gqlutil.Str(p.Args, "ownerId")
				out, err := s.listPostgres(p.Context, ownerID, gqlutil.Bool(p.Args, "includeReplicas"))
				if err != nil {
					return nil, err
				}
				keep, err := gqlutil.DatastoreFilterOf(p.Args, postgresSuspendedFilter)
				if err != nil {
					return nil, err
				}
				// An environment the caller cannot find, as REST answers it
				// (w6/421).
				if err := core.FirstEnvironmentNotFound(p.Context, gqlutil.StringList(p.Args["environmentId"]), s.EnvironmentWorkspace); err != nil {
					return nil, err
				}
				out = core.Filter(out, func(pg PostgresView) bool {
					return keep(gqlutil.DatastoreRow{ID: pg.ID, Name: pg.Name, EnvironmentID: pg.EnvironmentID, Region: pg.Region,
						Suspended: pg.Suspended, CreatedAt: pg.CreatedAt, UpdatedAt: pg.UpdatedAt})
				})
				// PageByID: REST answers id order, so an unpaged list sorts
				// by id too (w2/121) — the cluster-wide store list orders by
				// namespace then name and disagrees mid-cutover.
				return gqlutil.PageByID(p, core.ZeroEveryRow, out, func(pg PostgresView) string { return pg.ID }, ids.Postgres)
			},
		},
		"database": gqlutil.IDVerb(postgresGQLType, s.GetPostgres), // Render's dashboard query name
		// databaseActions projects the lifecycle verbs' per-database decisions
		// (ADR087, w6/m136) — permission tri-state + blocking precondition from
		// the same predicates setSuspended enforces. A bex extension.
		"databaseActions":        gqlutil.OwnedIDVerb(gqlutil.ActionDecisionsOut, s.ActionCapabilities),
		"databaseConnectionInfo": gqlutil.IDVerb(connectionInfoGQLType, s.PostgresConnectionInfo),
		"databaseInstanceTypes": &graphql.Field{ // bex extension backing the create dialog's plan picker
			Type:    graphql.NewList(databaseInstanceTypeGQLType),
			Resolve: func(p graphql.ResolveParams) (any, error) { return s.InstanceTypes(p.Context) },
		},
		"databaseRecoveryInfo": gqlutil.IDVerb(databaseRecoveryInfoGQLType, s.RecoveryInfo), // PITR window + backup list
		// The installed extensions and which block an upgrade (w3/m676).
		"databaseExtensions": gqlutil.IDVerb(graphql.NewList(graphql.NewNonNull(databaseExtensionGQLType)), s.DatabaseExtensions),
		// logical pg_dump exports. The status poll selects no url and so mints none and
		// records no download; a query that selects url is the download (w21/105).
		"databaseExports": &graphql.Field{
			Type: graphql.NewList(databaseExportGQLType),
			Args: gqlutil.IDArg(),
			Resolve: func(p graphql.ResolveParams) (any, error) {
				ctx := p.Context
				if !gqlutil.Selects(p, "url") {
					ctx = withoutExportURLs(ctx)
				}
				return s.ListExports(ctx, p.Args["id"].(string))
			},
		},
		"databaseUsers": gqlutil.IDVerb(graphql.NewList(databaseUserGQLType), s.ListUsers), // additional managed login roles
		// Render credentials, default marked (w5/m265). Only a query that selects
		// openConnections dials the database for it (w8-routine/441).
		"databaseCredentials": &graphql.Field{
			Type: graphql.NewList(databaseCredentialGQLType),
			Args: gqlutil.IDArg(),
			Resolve: func(p graphql.ResolveParams) (any, error) {
				ctx := p.Context
				if !gqlutil.Selects(p, "openConnections") {
					ctx = withoutOpenConnections(ctx)
				}
				return s.ListCredentials(ctx, p.Args["id"].(string))
			},
		},
		"databaseIpAllowList": &graphql.Field{ // external-endpoint CIDR allowlist (strings; the Database type's ipAllowListEntries carries descriptions)
			Type: graphql.NewList(graphql.String),
			Args: gqlutil.IDArg(),
			Resolve: func(p graphql.ResolveParams) (any, error) {
				list, err := s.GetIPAllowList(p.Context, p.Args["id"].(string))
				if err != nil {
					return nil, err
				}
				return core.AllowListCIDRs(list), nil
			},
		},
		// --- insights (m25) ---
		"databaseProcesses":          gqlutil.IDVerb(graphql.NewList(processViewGQLType), s.Processes),
		"databaseTopQueries":         gqlutil.IDVerb(graphql.NewList(topQueryViewGQLType), s.TopQueries),
		"databaseSizes":              gqlutil.IDVerb(sizesViewGQLType, s.Sizes),
		"databaseTableScans":         gqlutil.IDVerb(graphql.NewList(tableScanViewGQLType), s.TableScans),
		"databaseParameterOverrides": gqlutil.IDVerb(graphql.NewList(parameterOverrideViewGQLType), s.ParameterOverrides),
		"databaseParameterSpec":      gqlutil.IDVerb(graphql.NewList(parameterSpecViewGQLType), s.ParameterSpec),
		// --- logs (w3/m28) ---
		"databaseLogs": &graphql.Field{
			Type: graphql.NewList(databaseLogGQLType),
			Args: gqlutil.PageArgs(graphql.FieldConfigArgument{
				"id":        gqlutil.ReqArg(graphql.String),
				"text":      gqlutil.Arg(graphql.String),
				"startTime": gqlutil.Arg(graphql.String),
				"endTime":   gqlutil.Arg(graphql.String),
				"direction": gqlutil.Arg(graphql.String),
				"instance":  gqlutil.Arg(graphql.NewList(graphql.String)),
			}),
			Resolve: func(p graphql.ResolveParams) (any, error) {
				var limitPtr *int
				if v, ok := p.Args["limit"].(int); ok {
					limitPtr = &v
				}
				return s.QueryDatabaseLogs(p.Context, p.Args["id"].(string), DatabaseLogQuery{
					Search:       gqlutil.Str(p.Args, "text"),
					StartTimeRaw: gqlutil.StrPtr(p.Args, "startTime"),
					EndTimeRaw:   gqlutil.StrPtr(p.Args, "endTime"),
					LimitPtr:     limitPtr,
					Direction:    gqlutil.Str(p.Args, "direction"),
					Instance:     gqlutil.StringList(p.Args["instance"]),
				})
			},
		},
	}
}

// GraphQLMutation returns the createDatabase / deleteDatabase mutations.
func (s *Service) GraphQLMutation() graphql.Fields {
	return graphql.Fields{
		"createDatabase": &graphql.Field{
			Type: postgresGQLType,
			Args: graphql.FieldConfigArgument{
				"name":         gqlutil.ReqArg(graphql.String),
				"databaseName": gqlutil.Arg(graphql.String),
				"databaseUser": gqlutil.Arg(graphql.String),
				// ownerId is the workspace to create IN (w6/m14) — the write-side
				// twin of the databases list filter; optional, defaulting to the
				// caller's default workspace, forbidden for a non-member.
				"ownerId":               gqlutil.Arg(graphql.String),
				"environmentId":         gqlutil.Arg(graphql.String),
				"plan":                  gqlutil.Arg(graphql.String),
				"region":                gqlutil.Arg(graphql.String),
				"version":               gqlutil.Arg(graphql.String),
				"diskSizeGB":            gqlutil.Arg(graphql.Int),
				"enableDiskAutoscaling": gqlutil.Arg(graphql.Boolean),
				"public":                gqlutil.Arg(graphql.Boolean),
				"ipAllowList":           gqlutil.Arg(graphql.NewList(graphql.String)),
				// ipAllowListEntries is the description-carrying form (w4/m24);
				// when present it wins over ipAllowList.
				"ipAllowListEntries":     gqlutil.Arg(graphql.NewList(graphql.NewNonNull(gqlutil.IPAllowEntryInputType))),
				"enableHighAvailability": gqlutil.Arg(graphql.Boolean),
				"readReplicas":           gqlutil.Arg(graphql.NewList(graphql.NewNonNull(readReplicaInputGQLType))),
				"connectionPool":         gqlutil.Arg(graphql.String),
				// Render's Datadog monitoring (w6/m1097): the key is never read back.
				"datadogAPIKey": gqlutil.Arg(graphql.String),
				"datadogSite":   gqlutil.Arg(graphql.String),
				// dryRun, when true, returns the resolved spec without any writes (w2/m29).
				"dryRun": gqlutil.Arg(graphql.Boolean),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				replicas := readReplicaArgs(p.Args)
				entries := gqlutil.AllowList(p.Args["ipAllowListEntries"])
				public, allowList := CreateExposure(gqlutil.BoolPtr(p.Args, "public"), core.ProvidedAllowListOrCIDRs(
					entries, gqlutil.StringList(p.Args["ipAllowList"])))
				pg, err := s.CreatePostgres(p.Context, CreatePostgresRequest{
					Name:                   p.Args["name"].(string),
					OwnerID:                gqlutil.Str(p.Args, "ownerId"),
					EnvironmentID:          gqlutil.Str(p.Args, "environmentId"),
					invalid:                core.BlankEnvironment(gqlutil.StrPtr(p.Args, "environmentId"), core.CreateInNoEnvironment),
					DatabaseName:           gqlutil.Str(p.Args, "databaseName"),
					DatabaseUser:           gqlutil.Str(p.Args, "databaseUser"),
					Plan:                   gqlutil.Str(p.Args, "plan"),
					planSent:               gqlutil.StrPtr(p.Args, "plan") != nil,
					Region:                 gqlutil.Str(p.Args, "region"),
					regionSent:             gqlutil.StrPtr(p.Args, "region") != nil,
					Version:                gqlutil.StrPtr(p.Args, "version"),
					DiskSizeGB:             int32(gqlutil.Int(p.Args, "diskSizeGB")),
					EnableDiskAutoscaling:  gqlutil.Bool(p.Args, "enableDiskAutoscaling"),
					Public:                 public,
					IPAllowList:            allowList,
					EnableHighAvailability: gqlutil.Bool(p.Args, "enableHighAvailability"),
					ReadReplicas:           replicas,
					ConnectionPool:         gqlutil.StrPtr(p.Args, "connectionPool"),
					DatadogAPIKey:          gqlutil.StrPtr(p.Args, "datadogAPIKey"),
					DatadogSite:            gqlutil.StrPtr(p.Args, "datadogSite"),
					DryRun:                 gqlutil.Bool(p.Args, "dryRun"),
				})
				return pg, core.FieldAllowListArgs.Refusal(err, entries)
			},
		},
		"deleteDatabase": &graphql.Field{
			Type: graphql.Boolean,
			Args: graphql.FieldConfigArgument{
				"id":      gqlutil.ReqArg(graphql.String),
				"confirm": gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				err := s.DeletePostgres(core.WithConfirm(p.Context, gqlutil.Str(p.Args, "confirm")), p.Args["id"].(string))
				return err == nil, err
			},
		},
		"updateDatabasePlan":    gqlutil.PlanMutation(postgresGQLType, s.SetPlan, s.SetPlanDryRun),
		"updateDatabaseVersion": gqlutil.ArgMutation(postgresGQLType, "version", s.SetVersion),
		// upgradeDatabase is Render's dashboard name for the same verb
		// (upgradeDatabase(id, newVersion), w3/m676).
		"upgradeDatabase": gqlutil.ArgMutation(postgresGQLType, "newVersion", s.SetVersion),
		// acknowledgeDatabaseUpgrade dismisses a finished upgrade's result
		// (Render's operation, w3/m676): the members who may upgrade only.
		"acknowledgeDatabaseUpgrade": &graphql.Field{
			Type: postgresGQLType,
			Args: graphql.FieldConfigArgument{
				"id":    gqlutil.ReqArg(graphql.String),
				"runId": gqlutil.ReqArg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.AcknowledgeUpgrade(p.Context, p.Args["id"].(string), p.Args["runId"].(string))
			},
		},
		"updateDatabaseDiskAutoscaling": &graphql.Field{
			Type: postgresGQLType,
			Args: graphql.FieldConfigArgument{
				"id":      gqlutil.ReqArg(graphql.String),
				"enabled": gqlutil.ReqArg(graphql.Boolean),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				enabled := p.Args["enabled"].(bool)
				return s.UpdatePostgres(p.Context, p.Args["id"].(string), PostgresPatch{EnableDiskAutoscaling: &enabled})
			},
		},
		// updateDatabaseConnectionPool and updateDatabaseDiskSize are REST's
		// PATCH connectionPool and diskSizeGB (w2/m307), which Render's
		// dashboard sets from the database's Info and Plan pages. The same
		// admission applies: free plans cannot pool and storage only grows.
		"updateDatabaseConnectionPool": gqlutil.PatchMutation(postgresGQLType, "connectionPool",
			func(v string) PostgresPatch { return PostgresPatch{ConnectionPool: &v} },
			s.UpdatePostgres, s.UpdatePostgresDryRun),
		"updateDatabaseDiskSize": gqlutil.PatchMutation(postgresGQLType, "diskSizeGB",
			func(gb int) PostgresPatch { size := int32(gb); return PostgresPatch{DiskSizeGB: &size} },
			s.UpdatePostgres, s.UpdatePostgresDryRun),
		// updateDatabaseHighAvailability is REST's PATCH enableHighAvailability
		// (w2/m171): the same admission — enabling needs a plan with at least
		// 1 CPU (POSTGRES_HA_PLAN_UNSUPPORTED), disabling is always allowed —
		// and the same postgres_ha_status_changed event.
		"updateDatabaseHighAvailability": gqlutil.PatchMutation(postgresGQLType, "enabled",
			func(enabled bool) PostgresPatch { return PostgresPatch{EnableHighAvailability: &enabled} },
			s.UpdatePostgres, s.UpdatePostgresDryRun),
		// updateDatabaseDatadogAPIKey is Render's dashboard mutation for a
		// database's Datadog monitoring (REST's PATCH datadogAPIKey and
		// datadogSite, w2/130, w6/m1097): an empty datadogAPIKey removes it,
		// a datadogSite alone moves a monitored database to another site, and
		// any change restarts the database.
		"updateDatabaseDatadogAPIKey": &graphql.Field{
			Type: postgresGQLType,
			Args: graphql.FieldConfigArgument{
				"id":            gqlutil.ReqArg(graphql.String),
				"datadogAPIKey": gqlutil.Arg(graphql.String),
				"datadogSite":   gqlutil.Arg(graphql.String),
				"dryRun":        gqlutil.Arg(graphql.Boolean),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				patch := PostgresPatch{DatadogAPIKey: gqlutil.StrPtr(p.Args, "datadogAPIKey"), DatadogSite: gqlutil.StrPtr(p.Args, "datadogSite")}
				if gqlutil.Bool(p.Args, "dryRun") {
					return s.UpdatePostgresDryRun(p.Context, p.Args["id"].(string), patch)
				}
				return s.UpdatePostgres(p.Context, p.Args["id"].(string), patch)
			},
		},
		// updateDatabasePasswordEncryption is REST's PATCH passwordEncryption
		// (w2/106): scram-sha-256 switches the default for future password
		// changes to SCRAM, a no-op on a database already there; any other
		// value is POSTGRES_PASSWORD_ENCRYPTION_UNSUPPORTED.
		"updateDatabasePasswordEncryption": gqlutil.PatchMutation(postgresGQLType, "passwordEncryption",
			func(v string) PostgresPatch { return PostgresPatch{PasswordEncryption: &v} },
			s.UpdatePostgres, s.UpdatePostgresDryRun),
		// setDatabaseReadReplicas replaces the named replica set (w5/m138), the
		// GraphQL form of REST's PATCH readReplicas; [] removes every replica.
		"setDatabaseReadReplicas": &graphql.Field{
			Type: postgresGQLType,
			Args: graphql.FieldConfigArgument{
				"id":           gqlutil.ReqArg(graphql.String),
				"readReplicas": gqlutil.ReqArg(graphql.NewList(graphql.NewNonNull(readReplicaInputGQLType))),
				"dryRun":       gqlutil.Arg(graphql.Boolean),
				// As gqlutil.PatchMutation threads it: unguarded today, so a
				// future protected-environment guard has a way to confirm.
				"confirm": gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				replicas := readReplicaArgs(p.Args)
				patch := PostgresPatch{ReadReplicas: &replicas}
				ctx := core.WithConfirm(p.Context, gqlutil.Str(p.Args, "confirm"))
				if gqlutil.Bool(p.Args, "dryRun") {
					return s.UpdatePostgresDryRun(ctx, p.Args["id"].(string), patch)
				}
				return s.UpdatePostgres(ctx, p.Args["id"].(string), patch)
			},
		},
		"renameDatabase": gqlutil.PatchMutation(postgresGQLType, "name",
			func(name string) PostgresPatch { return PostgresPatch{Name: &name} },
			s.UpdatePostgres, s.UpdatePostgresDryRun),
		// setDatabasePublic is the explicit external-endpoint control (w4/m116),
		// the mirror of setKeyValuePublic. A Postgres allowlist write never
		// publishes on its own — private is an explicit choice here, unlike the
		// key-value default.
		"setDatabasePublic": &graphql.Field{
			Type: postgresGQLType,
			Args: graphql.FieldConfigArgument{
				"id":     gqlutil.ReqArg(graphql.String),
				"public": gqlutil.ReqArg(graphql.Boolean),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				public := p.Args["public"].(bool)
				return s.UpdatePostgres(p.Context, p.Args["id"].(string), PostgresPatch{Public: &public})
			},
		},

		// --- failover (HA only) — Render's POST /postgres/{id}/failover → 202 ---
		"failoverDatabase": &graphql.Field{
			Type: graphql.Boolean,
			Args: graphql.FieldConfigArgument{
				"id": gqlutil.ReqArg(graphql.String),
				// The protected-environment phrase (w4/m127): a failover drops
				// the current primary's connections.
				"confirm": gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				ctx := core.WithConfirm(p.Context, gqlutil.Str(p.Args, "confirm"))
				err := s.Failover(ctx, p.Args["id"].(string))
				return err == nil, err
			},
		},

		// --- lifecycle ---
		"suspendDatabase": &graphql.Field{
			Type: postgresGQLType,
			Args: graphql.FieldConfigArgument{
				"id":      gqlutil.ReqArg(graphql.String),
				"confirm": gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.Suspend(core.WithConfirm(p.Context, gqlutil.Str(p.Args, "confirm")), p.Args["id"].(string))
			},
		},
		"resumeDatabase":  gqlutil.IDVerb(postgresGQLType, s.Resume),
		"restartDatabase": gqlutil.IDVerb(postgresGQLType, s.Restart),

		// --- recovery / exports ---
		"recoverDatabase": &graphql.Field{ // restore to a NEW instance (PITR)
			Type: postgresGQLType,
			Args: graphql.FieldConfigArgument{
				"id":            gqlutil.ReqArg(graphql.String), // source
				"name":          gqlutil.ReqArg(graphql.String), // new instance
				"targetTime":    gqlutil.Arg(graphql.String),
				"plan":          gqlutil.Arg(graphql.String),
				"version":       gqlutil.Arg(graphql.String),
				"environmentId": gqlutil.Arg(graphql.String),
				// Each defaults to the source's; an empty key copies none
				// (w6/m1097). Render's dashboard spells it datadogAPIKey here
				// and REST datadogApiKey; both are taken, datadogAPIKey first.
				"datadogAPIKey": gqlutil.Arg(graphql.String),
				"datadogApiKey": gqlutil.Arg(graphql.String),
				"datadogSite":   gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				key, keyField := gqlutil.StrPtr(p.Args, datadogKeyField), datadogKeyField
				if key == nil {
					key, keyField = gqlutil.StrPtr(p.Args, datadogKeyFieldRecovery), datadogKeyFieldRecovery
				}
				return s.Recover(p.Context, p.Args["id"].(string), RecoverRequest{
					Name:          p.Args["name"].(string),
					TargetTime:    gqlutil.StrPtr(p.Args, "targetTime"),
					Plan:          gqlutil.Str(p.Args, "plan"),
					Version:       gqlutil.Str(p.Args, "version"),
					EnvironmentID: gqlutil.Str(p.Args, "environmentId"),
					invalid:       blankRecoveryEnvironment(gqlutil.StrPtr(p.Args, "environmentId")),
					DatadogAPIKey: key,
					DatadogSite:   gqlutil.StrPtr(p.Args, "datadogSite"),

					datadogKeyField: keyField,
				})
			},
		},
		"createDatabaseExport": gqlutil.IDVerb(databaseExportGQLType, s.CreateExport),

		// --- access: IP allowlist + users ---
		"setDatabaseIpAllowList": &graphql.Field{
			Type: postgresGQLType,
			Args: graphql.FieldConfigArgument{
				"id":    gqlutil.ReqArg(graphql.String),
				"cidrs": gqlutil.Arg(graphql.NewList(graphql.String)),
				// entries is the description-carrying form; precedence over cidrs
				// lives in core.AllowListOrCIDRs.
				"entries": gqlutil.Arg(graphql.NewList(graphql.NewNonNull(gqlutil.IPAllowEntryInputType))),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				entries := gqlutil.AllowList(p.Args["entries"])
				allowList, err := core.RequiredAllowListOrCIDRs(entries, gqlutil.StringList(p.Args["cidrs"]))
				if err != nil {
					return nil, s.refuseIPAllowList(p.Context, p.Args["id"].(string), err)
				}
				pg, err := s.SetIPAllowList(p.Context, p.Args["id"].(string), allowList)
				return pg, core.SetAllowListArgs.Refusal(err, entries)
			},
		},
		"createDatabaseUser": gqlutil.ArgMutation(databaseUserWithPasswordGQLType, "name", s.CreateUser),
		"deleteDatabaseUser": &graphql.Field{
			Type: graphql.Boolean,
			Description: "Request revocation of an additional login role. true means the request was accepted; the role is retired " +
				"(NOLOGIN, NULL password) shortly afterwards, keeping its grants and owned objects.",
			Args: graphql.FieldConfigArgument{
				"id":   gqlutil.ReqArg(graphql.String),
				"name": gqlutil.ReqArg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				err := s.DeleteUser(p.Context, p.Args["id"].(string), p.Args["name"].(string))
				return err == nil, err
			},
		},

		"createDatabaseCredential": credentialMutation(s.CreateCredential,
			"Add a login that becomes the database's default credential; read its password from databaseConnectionInfo. A suspended database answers not found: resume it first."),
		"deleteDatabaseCredential": credentialMutation(s.DeleteCredential,
			"Delete a credential other than the default. The original owner is never dropped: its login is revoked and it keeps owning the database's objects. A suspended database answers not found: resume it first."),
		"executeDatabaseQuery": &graphql.Field{
			Type: databaseQueryResultGQLType,
			Args: graphql.FieldConfigArgument{
				"id":          gqlutil.ReqArg(graphql.String),
				"sql":         gqlutil.ReqArg(graphql.String),
				"allowWrites": gqlutil.Arg(graphql.Boolean),
				// The protected-environment phrase a WRITABLE query needs
				// (w4/m127); a read-only query never asks for one.
				"confirm": gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				allowWrites := gqlutil.Bool(p.Args, "allowWrites")
				ctx := core.WithConfirm(p.Context, gqlutil.Str(p.Args, "confirm"))
				result, err := s.ExecuteQuery(ctx, p.Args["id"].(string), p.Args["sql"].(string), allowWrites)
				if err != nil {
					return nil, err
				}
				return queryResultForGraphQL(result), nil
			},
		},
	}
}
