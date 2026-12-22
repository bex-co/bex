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
	"fmt"

	corev1 "k8s.io/api/core/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Role values matching Render's databaseRole enum.
const (
	RolePrimary = "primary"
	RoleReplica = "replica"
)

const (
	reasonCodeReadReplicaStale = "ReadReplicaStale"
	readReplicaStaleReason     = "The read replica is not syncing with its primary."
)

// PostgresReplicaPrimaryOnlyCode is the 400 error code returned when a
// primary-only mutation is addressed to a valid, authorized read replica ID
// (w5/m1055).
const PostgresReplicaPrimaryOnlyCode = "POSTGRES_REPLICA_PRIMARY_ONLY"

// resolvedTarget is a live Database CR and, when the caller addressed a read
// replica by its derived ID ("<primary>-ro-<name>"), the name of the replica
// d.Spec.ReadReplicas declares.
type resolvedTarget struct {
	db          *appv1alpha1.Database
	replicaName string
}

func (t resolvedTarget) isReplica() bool { return t.replicaName != "" }

// resolveLiveTarget resolves either a primary Database ID or a derived read
// replica ID ("<primary>-ro-<name>") under the primary's workspace
// authorization. Nonexistent primaries, cross-workspace primaries, deleting
// primaries, and nonexistent replica names all return 404 without leaking
// cross-workspace existence; unauthorized members in the owning workspace
// receive 403 before replica existence is checked.
func (s *Service) resolveLiveTarget(ctx context.Context, relation, name string) (resolvedTarget, error) {
	if primaryID, replicaName, ok := core.SplitReadReplicaID(name); ok {
		d, err := s.fetchLiveDatabase(ctx, relation, primaryID)
		if err != nil {
			return resolvedTarget{}, err
		}
		if !core.HasReadReplica(d, replicaName) {
			return resolvedTarget{}, core.NotFound("Postgres")
		}
		return resolvedTarget{db: d, replicaName: replicaName}, nil
	}
	d, err := s.fetchLiveDatabase(ctx, relation, name)
	if err != nil {
		return resolvedTarget{}, err
	}
	return resolvedTarget{db: d}, nil
}

// fetchPrimaryOnlyDatabase authorizes name for a primary-only write verb:
// unauthorized callers get 403 and missing/cross-workspace targets get 404
// first, while a valid, authorized read replica ID returns a named 400
// pointing to primaryPostgresID.
func (s *Service) fetchPrimaryOnlyDatabase(ctx context.Context, relation, name string) (*appv1alpha1.Database, error) {
	target, err := s.resolveLiveTarget(ctx, relation, name)
	if err != nil {
		return nil, err
	}
	if target.isReplica() {
		return nil, replicaPrimaryOnlyError(target.db.Name, name)
	}
	return target.db, nil
}

func replicaPrimaryOnlyError(primaryID, replicaID string) error {
	return core.NewBadRequestError(
		PostgresReplicaPrimaryOnlyCode,
		fmt.Sprintf("this operation applies to the primary Postgres instance %q, not read replica %q; address primaryPostgresID %q instead", primaryID, replicaID, primaryID),
		map[string]any{
			"primaryPostgresID": primaryID,
			"postgresId":        replicaID,
		},
	)
}

func findReplicaStatus(d *appv1alpha1.Database, replicaName string) *appv1alpha1.DatabaseReadReplicaStatus {
	for i := range d.Status.ReadReplicaStatuses {
		if d.Status.ReadReplicaStatuses[i].Name == replicaName {
			return &d.Status.ReadReplicaStatuses[i]
		}
	}
	return nil
}

// replicaStatus derives a read replica's databaseStatus from the primary's
// lifecycle (deleting, suspended, failed, upgrading, restarting) and the
// replica's own provisioning and WAL-sync state.
func replicaStatus(primary PostgresView, rs *appv1alpha1.DatabaseReadReplicaStatus) (status, reason, reasonCode string) {
	switch primary.Status {
	case "deleting":
		return "deleting", "", ""
	case "suspended", core.DatastoreRecoveryFailed, "unavailable":
		return primary.Status, primary.StatusReason, primary.StatusReasonCode
	}
	if rs == nil || rs.InternalHost == "" {
		return core.DatastoreCreating, "", ""
	}
	if rs.Syncing != nil && !*rs.Syncing {
		return "unavailable", readReplicaStaleReason, reasonCodeReadReplicaStale
	}
	switch primary.Status {
	case "upgrading":
		return "updating_instance", "", ""
	case core.DatastoreCreating, core.DatastoreRecoveryInProgress:
		return core.DatastoreCreating, "", ""
	case core.DatastoreConfigRestart:
		return core.DatastoreConfigRestart, "", ""
	default:
		return core.DatastoreAvailable, "", ""
	}
}

// replicaViewFrom synthesizes a Render-shaped PostgresView with role="replica"
// and primaryPostgresID from an already-projected primary view of d.
func replicaViewFrom(d *appv1alpha1.Database, primary PostgresView, replicaName string) PostgresView {
	rs := findReplicaStatus(d, replicaName)
	status, reason, reasonCode := replicaStatus(primary, rs)

	var hosts ReadReplicaConnectionInfo
	if rs != nil {
		hosts = replicaHosts(d, *rs)
	}
	var cert, certReason string
	if hosts.ExternalHost != "" {
		cert, certReason = externalCertificateState(d)
	}

	return PostgresView{
		ID:                        core.ReadReplicaID(d.Name, replicaName),
		Name:                      replicaName,
		Plan:                      primary.Plan,
		Version:                   primary.Version,
		MinorVersion:              primary.MinorVersion,
		Status:                    status,
		StatusReason:              reason,
		StatusReasonCode:          reasonCode,
		DatabaseName:              primary.DatabaseName,
		DatabaseUser:              primary.DatabaseUser,
		DefaultUser:               primary.DefaultUser,
		DiskSizeGB:                primary.DiskSizeGB,
		DiskAutoscalingEnabled:    primary.DiskAutoscalingEnabled,
		ReadReplicas:              []ReadReplicaView{},
		PrimaryPostgresID:         d.Name,
		Suspended:                 primary.Suspended,
		Suspenders:                primary.Suspenders,
		Role:                      RoleReplica,
		CreatedAt:                 primary.CreatedAt,
		UpdatedAt:                 primary.UpdatedAt,
		ExternalHost:              hosts.ExternalHost,
		Public:                    d.Spec.Public,
		InternalHost:              hosts.InternalHost,
		InternalPoolHost:          hosts.InternalPoolHost,
		ExternalPoolHost:          hosts.ExternalPoolHost,
		ExternalURLHost:           hosts.ExternalHost,
		ExternalCertificate:       cert,
		ExternalCertificateReason: certReason,
		IPAllowList:               primary.IPAllowList,
		PoolerEnabled:             primary.PoolerEnabled,
		ConnectionPool:            primary.ConnectionPool,
		PasswordEncryption:        primary.PasswordEncryption,
		OwnerID:                   primary.OwnerID,
		ProjectID:                 primary.ProjectID,
		EnvironmentID:             primary.EnvironmentID,
		BlueprintID:               primary.BlueprintID,
		Region:                    primary.Region,
		DataCenter:                primary.DataCenter,
	}
}

// viewReplica builds a single synthesized read-replica view (w5/m1055).
func (s *Service) viewReplica(d *appv1alpha1.Database, replicaName string) PostgresView {
	return s.replicaView(d, s.view(d), replicaName)
}

// replicaView is replicaViewFrom with the replica's own dashboard page,
// "<dashboard>/d/<replica id>", as Render opens a replica at /d/<its id> and a
// primary's dashboardUrl is /d/<its id> (w6/m1158).
func (s *Service) replicaView(d *appv1alpha1.Database, primary PostgresView, replicaName string) PostgresView {
	v := replicaViewFrom(d, primary, replicaName)
	v.DashboardURL = s.Metadata.DashboardURL(resourcemeta.PostgresDashboardRoute, v.ID)
	return v
}

// replicaHosts is the hosts a read replica answers on, from its status: the
// external ones only while d is public, the pooled ones only while it pools.
func replicaHosts(d *appv1alpha1.Database, rs appv1alpha1.DatabaseReadReplicaStatus) ReadReplicaConnectionInfo {
	hosts := ReadReplicaConnectionInfo{InternalHost: rs.InternalHost}
	if d.Spec.Public {
		hosts.ExternalHost = rs.ExternalHost
	}
	if d.Spec.Pooler {
		hosts.InternalPoolHost = rs.PoolerHost
		if d.Spec.Public {
			hosts.ExternalPoolHost = rs.PoolerExternalHost
		}
	}
	return hosts
}

// replicaConnectionStrings is a read replica's URLs with the primary's
// credentials. A replica's pooled strings take the primary's ports: 6432
// inside, 5432 at the edge, where its -rp-<name> host selects its own
// PgBouncer.
func replicaConnectionStrings(d *appv1alpha1.Database, rs appv1alpha1.DatabaseReadReplicaStatus, conn InternalConnection, tlsQuery string) ReplicaConnectionStrings {
	hosts := replicaHosts(d, rs)
	rc := ReplicaConnectionStrings{Name: rs.Name}
	if hosts.InternalHost != "" {
		conn.Host = hosts.InternalHost
		rc.InternalConnectionString = conn.URL()
	}
	if hosts.ExternalHost != "" {
		rc.ExternalConnectionString = fmt.Sprintf(
			"postgresql://%s:%s@%s:5432/%s%s", conn.User, conn.Password, hosts.ExternalHost, conn.Database, tlsQuery)
	}
	if hosts.InternalPoolHost != "" {
		rc.InternalConnectionPoolString = fmt.Sprintf(
			"postgresql://%s:%s@%s:%d/%s", conn.User, conn.Password, hosts.InternalPoolHost, appv1alpha1.PoolerPort, conn.Database)
	}
	if hosts.ExternalPoolHost != "" {
		rc.ExternalConnectionPoolString = fmt.Sprintf(
			"postgresql://%s:%s@%s:5432/%s%s", conn.User, conn.Password, hosts.ExternalPoolHost, conn.Database, tlsQuery)
	}
	return rc
}

// replicaConnectionInfo assembles Render's postgresConnectionInfo for a single
// named read replica of d using the primary's credentials Secret and the
// replica's own direct and pooled hostnames (w5/m1055).
func (s *Service) replicaConnectionInfo(ctx context.Context, d *appv1alpha1.Database, sec *corev1.Secret, replicaName string) (PostgresConnectionInfo, error) {
	rs := findReplicaStatus(d, replicaName)
	if rs == nil || rs.InternalHost == "" {
		return PostgresConnectionInfo{}, fmt.Errorf(
			"%w: read replica %q of Postgres %q is not provisioned yet; retry shortly",
			core.ErrUnavailable, replicaName, d.Name)
	}
	if d.Spec.Public && rs.ExternalHost == "" {
		return PostgresConnectionInfo{}, fmt.Errorf(
			"%w: read replica %q of Postgres %q has public access enabled, but has no external endpoint yet",
			core.ErrUnavailable, replicaName, d.Name)
	}
	tlsQuery := externalURLQuery(d)
	serverCA := ""
	if d.Spec.Public && tlsQuery != "" {
		var err error
		serverCA, err = s.serverCACertificate(ctx, d)
		if err != nil {
			return PostgresConnectionInfo{}, err
		}
	}
	conn := InternalConnectionOf(d, sec)
	rc := replicaConnectionStrings(d, *rs, conn, tlsQuery)
	info := PostgresConnectionInfo{
		Password:                     conn.Password,
		InternalConnectionString:     rc.InternalConnectionString,
		PSQLCommand:                  fmt.Sprintf("PGPASSWORD=%s psql -h %s -U %s %s", conn.Password, rs.InternalHost, conn.User, conn.Database),
		InternalConnectionPoolString: rc.InternalConnectionPoolString,
		ExternalConnectionPoolString: rc.ExternalConnectionPoolString,
	}
	if d.Spec.Public {
		applyExternalConnectionInfo(d, &info, conn, rs.ExternalHost, tlsQuery, serverCA)
	}
	s.RecordSecretsViewed(ctx, core.AuditVerbViewConnectionInfo, d.Labels[core.LabelTenant], core.DatabaseTarget(d.Name), d.Spec.Name)
	return info, nil
}
