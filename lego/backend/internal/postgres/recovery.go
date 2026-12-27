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

// recovery.go is the managed-Postgres data-protection surface: recovery info
// (the PITR window + backup list), recover-to-a-new-instance (Render's recover —
// always a NEW Database, never in place), and on-demand exports. Backups are the
// operator's doing (the Barman Cloud WAL-archiver plugin plus plugin-method
// ScheduledBackups write to object storage); this surface reads their status and
// drives recovery/exports, all keyed off the Database's Status.BackupsEnabled
// signal so a no-backup plan degrades gracefully rather than erroring.
package postgres

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/pricing"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/types/credpw"
	"github.com/bex-co/bex/lego/types/pgparams"
	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// CNPG/Barman types the recovery surface reads via unstructured (bex-api, like
// the operator, does not vendor either project's Go API).
var (
	cnpgBackupGVK             = schema.GroupVersionKind{Group: "postgresql.cnpg.io", Version: "v1", Kind: "Backup"}
	barmanCloudObjectStoreGVK = schema.GroupVersionKind{Group: "barmancloud.cnpg.io", Version: "v1", Kind: "ObjectStore"}
)

const (
	// PostgresRecoveryVersionMismatchCode is returned when Recover is given a
	// PostgreSQL major version that differs from the source database's version
	// (w36/m840): physical PITR can only restore onto the source's major.
	PostgresRecoveryVersionMismatchCode = "POSTGRES_RECOVERY_VERSION_MISMATCH"
	// labelCNPGCluster is CNPG's intrinsic label on every Backup it manages
	// (scheduled and on-demand) — the reliable Backup→Database link, so
	// recovery info can list the automatic base backups too, not just exports.
	labelCNPGCluster = "cnpg.io/cluster"
	// tenantBackupObjectStoreName is the shared namespaced ObjectStore projected
	// by the operator into every tenant namespace.
	tenantBackupObjectStoreName = "bex-tenant-postgres"
	// ExportURLTTL is the maximum life of a freshly minted download URL. It is
	// deliberately much shorter than the seven-day artifact-retention window.
	ExportURLTTL = 15 * time.Minute
	// recoveryMinimumAge is how far before now a recovery target must lie
	// (w7/m453). Render: "You can't restore to a time that's within ten minutes
	// of the current time" (render.com/docs/postgresql-backups, read
	// 2026-11-16).
	recoveryMinimumAge = 10 * time.Minute
)

// RecoveryInfoView mirrors Render's postgres recovery info: whether recovery is
// available and the point-in-time window, plus the visible backup list.
type RecoveryInfoView struct {
	// Enabled is false for a no-backup plan (Free) — recovery isn't an error
	// there, just unavailable, so a client can render a disabled state.
	Enabled bool `json:"enabled"`
	// EarliestRecoveryTime is the first restorable moment and LatestRecoveryTime
	// the end of the last completed base backup (RFC3339), as reported by the
	// Barman Cloud ObjectStore for this database's exact backup server name.
	// The latter is not the last restorable moment: a restore replays the WAL
	// archived after it, up to recoveryMinimumAge ago (w3-routine/263). Both are
	// set only once the window is established. Where the workspace plan's
	// recovery floor (w7/m453, core.PITRFloor) cuts the window, the earliest
	// bound is the newest base backup completed at or before it, as on Render
	// (w7/075).
	EarliestRecoveryTime string `json:"earliestRecoveryTime,omitempty"`
	LatestRecoveryTime   string `json:"latestRecoveryTime,omitempty"`
	// Backups is the visible backup history (base backups in object storage).
	Backups []BackupView `json:"backups"`
	// Retention is the workspace plan's recovery window, a Bex extension the
	// dashboard's recovery picker names (w7/m453). Absent where no plan applies
	// and for a database without backups. Render's REST route does not carry it.
	Retention *RecoveryRetention `json:"retention,omitempty"`
	// RecoveryPlans are the plans a recovery may choose, in catalog order: the
	// source's and every higher tier (Render's recover-postgres floor,
	// w6/m732). A Bex extension the restore dialog's Customize Recovery lists;
	// absent for a database without backups. Render's REST route does not
	// carry it.
	RecoveryPlans []string `json:"recoveryPlans,omitempty"`
}

// RecoveryRetention is how far back a workspace's plan may restore a Postgres
// (core.PITRRetention), in the shape the log viewer's retention reads: the
// plan, its days, and the cheapest plan that restores further back with its
// days (empty and 0 on the longest window).
type RecoveryRetention struct {
	Plan        string `json:"plan"`
	Days        int    `json:"days"`
	UpgradePlan string `json:"upgradePlan,omitempty"`
	UpgradeDays int    `json:"upgradeDays,omitempty"`
}

// BackupView is one physical base backup in object storage.
type BackupView struct {
	ID        string `json:"id"`
	Status    string `json:"status"` // pending|running|completed|failed
	CreatedAt string `json:"createdAt,omitempty"`
}

// ExportView is Render's logical-export object plus honest lifecycle fields.
// Render requires id/createdAt and returns url when the artifact is available;
// the additional fields are a safe superset shared by GraphQL and MCP.
type ExportView struct {
	ID            string `json:"id"`
	CreatedAt     string `json:"createdAt"`
	Status        string `json:"status"`
	URL           string `json:"url,omitempty"`
	URLExpiresAt  string `json:"urlExpiresAt,omitempty"`
	ExpiresAt     string `json:"expiresAt,omitempty"`
	Filename      string `json:"filename,omitempty"`
	FailureReason string `json:"failureReason,omitempty"`
}

// ExportURLSigner creates a short-lived URL for one available export. The
// service invokes it only after can_view_sensitive authorization succeeds.
type ExportURLSigner interface {
	Presign(context.Context, *appv1alpha1.Database, appv1alpha1.DatabaseExportStatus, time.Duration) (string, error)
}

// RecoverRequest is the recover body: the new instance's name (required) and the
// point in time to restore to (nil => the latest available point). A blank
// TargetTime is refused like any other that is no time (w34-routine/619).
type RecoverRequest struct {
	Name          string  `json:"name"`
	TargetTime    *string `json:"targetTime,omitempty"`
	Plan          string  `json:"plan,omitempty"`
	Version       string  `json:"version,omitempty"`
	EnvironmentID string  `json:"environmentId,omitempty"`
	// DatadogAPIKey and DatadogSite are Render's recovery fields, spelled as
	// its POST /recovery route spells them: each defaults to the source's, and
	// an empty key copies none (recoveryDatadog). Judged after the source's
	// authorization (w36/m843 t005).
	DatadogAPIKey *string `json:"datadogApiKey,omitempty"`
	DatadogSite   *string `json:"datadogSite,omitempty"`
	// datadogKeyField is the name DatadogAPIKey was sent under where that is not
	// Render's datadogApiKey (keyField).
	datadogKeyField string
	// invalid is a blank environmentId, refused once the caller may read the
	// source (blankRecoveryEnvironment). Render's POST /recovery sets none.
	invalid error
}

// keyField is the name req's Datadog key was sent under.
func (req RecoverRequest) keyField() string {
	return cmp.Or(req.datadogKeyField, datadogKeyFieldRecovery)
}

// blankRecoveryEnvironment refuses a blank environmentId on a recovery.
func blankRecoveryEnvironment(environmentID *string) error {
	return core.BlankEnvironment(environmentID, "recover into the source's")
}

type recoveryWindowBounds struct {
	earliest string
	latest   string
}

func (w recoveryWindowBounds) established() bool {
	return w.earliest != "" && w.latest != ""
}

// cutBy reports whether floor, the workspace plan's recovery floor (w7/m453),
// starts w later than the ObjectStore does; a zero floor never does.
func (w recoveryWindowBounds) cutBy(floor time.Time) bool {
	if floor.IsZero() || !w.established() {
		return false
	}
	earliest, err := time.Parse(time.RFC3339, w.earliest)
	return err != nil || earliest.Before(floor)
}

// flooredAt starts w where Render starts a plan's window (w7/075, captured
// 2026-11-17, docs/render-artifacts/postgres-recovery-window.md): at the newest
// base backup completed at or before the floor, the first of the backups every
// point since the floor restores from. So the start can lie up to one backup
// interval before the floor, and a database whose base backups stopped before
// the floor keeps a window from its last one (Render answers AVAILABLE there,
// not BACKUP_NOT_READY). completed are the database's base backup completion
// instants; the ObjectStore's last backup counts as one, and one before its
// first point does not. With none at or before the floor, the window starts at
// the floor. A window the floor does not cut (cutBy) is w itself.
func (w recoveryWindowBounds) flooredAt(floor time.Time, completed []time.Time) recoveryWindowBounds {
	if !w.cutBy(floor) {
		return w
	}
	earliest, _ := time.Parse(time.RFC3339, w.earliest)
	var start time.Time
	keep := func(at time.Time) {
		if !at.After(floor) && !at.Before(earliest) && at.After(start) {
			start = at
		}
	}
	for _, at := range completed {
		keep(at)
	}
	if latest, err := time.Parse(time.RFC3339, w.latest); err == nil {
		keep(latest)
	}
	if start.IsZero() {
		start = floor
	}
	return recoveryWindowBounds{earliest: start.UTC().Format(time.RFC3339), latest: w.latest}
}

// pitrWindow is the workspace plan's recovery window for one database
// (w7/m453): its floor at now, rounded up to the second the API reports, and
// the hint the dashboard names. Both are zero where no plan applies (no
// store, the default tenant), and the ObjectStore's window alone stands.
type pitrWindow struct {
	floor     time.Time
	retention *RecoveryRetention
}

// pitrWindowOf reads d's workspace plan and the recovery floor its last plan
// change kept, in one tenant read (core.WorkspacePITRPlanOf).
func (s *Service) pitrWindowOf(ctx context.Context, d *appv1alpha1.Database) (pitrWindow, error) {
	plan, visibleFrom, ok, err := s.WorkspacePITRPlanOf(ctx, d.Labels[core.LabelTenant])
	if err != nil || !ok {
		return pitrWindow{}, err
	}
	floor := core.PITRFloor(plan, visibleFrom, s.Now())
	if second := floor.Truncate(time.Second); second.Before(floor) {
		floor = second.Add(time.Second)
	}
	const day = 24 * time.Hour
	retention := &RecoveryRetention{Plan: plan, Days: int(core.PITRRetention(plan) / day)}
	if next, longer, ok := core.PITRRetentionUpgrade(plan); ok {
		retention.UpgradePlan, retention.UpgradeDays = next, int(longer/day)
	}
	return pitrWindow{floor: floor, retention: retention}, nil
}

func effectiveBackupServerName(d *appv1alpha1.Database) string {
	if d.Status.BackupServerName != "" {
		return d.Status.BackupServerName
	}
	return d.Name
}

// RecoveryInfo returns the recovery window + backup list for a managed Postgres.
// A no-backup plan returns {enabled:false} rather than an error. The recovery
// state is the primary's, shared by its replicas: a replica id resolves to
// its primary, as ListExports and the other replica-addressed reads do.
func (s *Service) RecoveryInfo(ctx context.Context, name string) (RecoveryInfoView, error) {
	target, err := s.resolveLiveTarget(ctx, core.RelCanView, name)
	if err != nil {
		return RecoveryInfoView{}, err
	}
	d := target.db
	info := RecoveryInfoView{Enabled: d.Status.BackupsEnabled, Backups: []BackupView{}}
	if !info.Enabled {
		return info, nil
	}
	var window recoveryWindowBounds
	var backups []BackupView
	var completed []time.Time
	var pitr pitrWindow
	group, readCtx := errgroup.WithContext(ctx)
	group.Go(func() error {
		var windowErr error
		window, windowErr = s.recoveryWindow(readCtx, d)
		return windowErr
	})
	group.Go(func() error {
		var backupErr error
		backups, completed, backupErr = s.listBackups(readCtx, d)
		return backupErr
	})
	group.Go(func() error {
		var planErr error
		pitr, planErr = s.pitrWindowOf(readCtx, d)
		return planErr
	})
	if err := group.Wait(); err != nil {
		return RecoveryInfoView{}, err
	}
	window = window.flooredAt(pitr.floor, completed)
	info.EarliestRecoveryTime = window.earliest
	info.LatestRecoveryTime = window.latest
	info.Backups = backups
	info.Retention = pitr.retention
	info.RecoveryPlans = recoveryPlans(d.Spec.Plan)
	return info, nil
}

// recoveryWindow reads both authoritative bounds for the database's exact
// Barman server identity. Empty or partial status is not an established window;
// a failed source read remains an error rather than masquerading as empty.
//
// The plugin writes a server's window when its backup completes, but it drops
// that write when another database's write to the namespace's shared
// ObjectStore lands first: an optimistic-concurrency conflict it logs and skips
// (plugin v0.13.0, still so in v0.16.0). Only its next retention pass, every 30
// minutes, writes the window. Until then the window is the one the
// generation's completed Backups span (w34/009).
func (s *Service) recoveryWindow(ctx context.Context, d *appv1alpha1.Database) (recoveryWindowBounds, error) {
	window, err := s.objectStoreWindow(ctx, d)
	if err != nil || window.established() {
		return window, err
	}
	return s.generationBackupWindow(ctx, d)
}

// objectStoreWindow is the plugin's recovery window for d's generation.
func (s *Service) objectStoreWindow(ctx context.Context, d *appv1alpha1.Database) (recoveryWindowBounds, error) {
	return s.objectStoreWindowFor(ctx, d.Namespace, d.Name, effectiveBackupServerName(d))
}

func (s *Service) objectStoreWindowFor(ctx context.Context, namespace, clusterName, serverName string) (recoveryWindowBounds, error) {
	objectStore := &unstructured.Unstructured{}
	objectStore.SetGroupVersionKind(barmanCloudObjectStoreGVK)
	if err := s.Client.Get(ctx, client.ObjectKey{Namespace: namespace, Name: tenantBackupObjectStoreName}, objectStore); err != nil {
		return recoveryWindowBounds{}, fmt.Errorf("read recovery window for %q: %w", clusterName, err)
	}
	start, _, _ := unstructured.NestedString(objectStore.Object, "status", "serverRecoveryWindow", serverName, "firstRecoverabilityPoint")
	end, _, _ := unstructured.NestedString(objectStore.Object, "status", "serverRecoveryWindow", serverName, "lastSuccessfulBackupTime")
	window := recoveryWindowBounds{earliest: start, latest: end}
	if !window.established() {
		return recoveryWindowBounds{}, nil
	}
	return window, nil
}

// generationBackupWindow is the window the completed base backups of d's
// current archive generation span, from the end of the first to the end of the
// last. The plugin computes its window the same way from the generation's
// catalog (barman-cloud's GetFirstRecoverabilityPoint and
// GetLastSuccessfulBackupTime read each backup's end, CNPG's status.stoppedAt).
// No completed backup is no window.
func (s *Service) generationBackupWindow(ctx context.Context, d *appv1alpha1.Database) (recoveryWindowBounds, error) {
	return s.generationBackupWindowFor(ctx, d.Namespace, d.Name, effectiveBackupServerName(d), currentPostgresVersion(d))
}

func (s *Service) generationBackupWindowFor(ctx context.Context, namespace, clusterName, generation, major string) (recoveryWindowBounds, error) {
	list, err := s.clusterBackups(ctx, namespace, clusterName)
	if err != nil {
		return recoveryWindowBounds{}, err
	}
	var first, last time.Time
	for i := range list.Items {
		backup := list.Items[i].Object
		phase, _, _ := unstructured.NestedString(backup, "status", "phase")
		stoppedAt, _, _ := unstructured.NestedString(backup, "status", "stoppedAt")
		at, err := time.Parse(time.RFC3339, stoppedAt)
		if phase != "completed" || err != nil || !inBackupGeneration(backup, clusterName, generation, major) {
			continue
		}
		if first.IsZero() || at.Before(first) {
			first = at
		}
		if at.After(last) {
			last = at
		}
	}
	if first.IsZero() {
		return recoveryWindowBounds{}, nil
	}
	return recoveryWindowBounds{earliest: first.UTC().Format(time.RFC3339), latest: last.UTC().Format(time.RFC3339)}, nil
}

// matchBackupGeneration checks a CNPG Backup's explicit archive identity:
// status.serverName when present, otherwise status.majorVersion (CNPG 1.26+,
// since each major upgrade advances backupServerName to <base>-pg<major>).
// known is false when the Backup carries neither field.
func matchBackupGeneration(backup map[string]any, generation, major string) (matched, known bool) {
	if serverName, _, _ := unstructured.NestedString(backup, "status", "serverName"); serverName != "" {
		return serverName == generation, true
	}
	if backupMajor, _, _ := unstructured.NestedInt64(backup, "status", "majorVersion"); backupMajor != 0 {
		return strconv.FormatInt(backupMajor, 10) == major, true
	}
	return false, false
}

// inBackupGeneration reports whether a CNPG Backup belongs to the named
// archive generation of clusterName. A Backup carrying neither serverName nor
// majorVersion predates both, and only a database's first generation under its
// bare name, in the legacy apps namespace, can hold one.
func inBackupGeneration(backup map[string]any, clusterName, generation, major string) bool {
	if matched, known := matchBackupGeneration(backup, generation, major); known {
		return matched
	}
	return generation == clusterName
}

// clusterBackups lists the CNPG Backups of the named cluster.
func (s *Service) clusterBackups(ctx context.Context, namespace, name string) (*unstructured.UnstructuredList, error) {
	list := &unstructured.UnstructuredList{}
	list.SetGroupVersionKind(cnpgBackupGVK)
	if err := s.Client.List(ctx, list, client.InNamespace(namespace), client.MatchingLabels{labelCNPGCluster: name}); err != nil {
		return nil, fmt.Errorf("list backups for %q: %w", name, err)
	}
	return list, nil
}

// backupInListedGeneration reports whether a CNPG Backup belongs to d's active
// archive generation for RecoveryInfo's backup list (w36/m840). Any Backup
// naming a retired serverName or majorVersion is excluded; an untyped Backup
// carrying neither field is still shown while pending/running (before CNPG
// stamps majorVersion) and on a database's first archive generation, but
// excluded once the database has upgraded to a -pg<major> generation.
func backupInListedGeneration(backup map[string]any, clusterName, generation, major, status string) bool {
	if matched, known := matchBackupGeneration(backup, generation, major); known {
		return matched
	}
	if generation == clusterName || status == "pending" || status == "running" {
		return true
	}
	return major == "" || !strings.HasSuffix(generation, "-pg"+major)
}

// listBackups lists the CNPG Backup objects belonging to d's active archive
// generation, mapping each to a BackupView, plus the completion instants
// (status.stoppedAt) of the completed ones, which start a plan's window
// (flooredAt). A failed List is returned as an ERROR, never a silent empty
// list: an empty result must mean "this database has no backups", not "I could
// not read them" (w6/m117). With CNPG installed and the read RBAC granted, a
// database that genuinely has none simply lists zero items.
func (s *Service) listBackups(ctx context.Context, d *appv1alpha1.Database) ([]BackupView, []time.Time, error) {
	list, err := s.clusterBackups(ctx, d.Namespace, d.Name)
	if err != nil {
		return nil, nil, err
	}
	generation := effectiveBackupServerName(d)
	major := currentPostgresVersion(d)
	out := make([]BackupView, 0, len(list.Items))
	var completed []time.Time
	for i := range list.Items {
		b := &list.Items[i]
		phase, _, _ := unstructured.NestedString(b.Object, "status", "phase")
		status := backupStatus(phase)
		if !backupInListedGeneration(b.Object, d.Name, generation, major, status) {
			continue
		}
		out = append(out, BackupView{
			ID:        b.GetName(),
			Status:    status,
			CreatedAt: b.GetCreationTimestamp().UTC().Format(time.RFC3339),
		})
		if status != "completed" {
			continue
		}
		stoppedAt, _, _ := unstructured.NestedString(b.Object, "status", "stoppedAt")
		if at, err := time.Parse(time.RFC3339, stoppedAt); err == nil {
			completed = append(completed, at)
		}
	}
	return out, completed, nil
}

// backupStatus collapses CNPG's Backup phase onto a small stable enum.
func backupStatus(phase string) string {
	switch phase {
	case "completed":
		return "completed"
	case "failed":
		return "failed"
	case "running", "started":
		return "running"
	default:
		return "pending"
	}
}

// Recover provisions a NEW managed Postgres by restoring the named instance's
// object-store backups to a point in time (Render's recover) — the source is
// never touched. The new Database defaults to the source's plan/version.
func (s *Service) Recover(ctx context.Context, name string, req RecoverRequest) (PostgresView, error) {
	if err := s.authorizeDatadogAPIKey(ctx, req.DatadogAPIKey); err != nil {
		return PostgresView{}, err
	}
	if strings.TrimSpace(req.EnvironmentID) != "" {
		// Placing a recovered database into an explicit environment composes
		// projects.move on top of postgres.manage; omitted environmentId
		// inherits the source's environment and needs no move grant (w34-routine/061).
		if err := s.RequireKeyGrant(ctx, core.KeyProjectsMove); err != nil {
			return PostgresView{}, err
		}
	}
	src, err := s.fetchPrimaryOnlyDatabase(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, name)
	if err != nil {
		return PostgresView{}, err
	}
	if req.invalid != nil {
		return PostgresView{}, req.invalid
	}
	if err := RefuseRecoveryFailed(src); err != nil {
		return PostgresView{}, err
	}
	newID := id.New(id.Postgres)
	datadog, err := s.recoveryDatadog(ctx, src, newID, req)
	if err != nil {
		return PostgresView{}, err
	}
	if req.Name == "" {
		return PostgresView{}, fmt.Errorf("%w: name (the new instance) is required", core.ErrBadRequest)
	}
	if err := core.CheckDatastoreName(req.Name); err != nil {
		return PostgresView{}, err
	}
	if req.Name == src.Spec.Name {
		return PostgresView{}, fmt.Errorf("%w: recover creates a NEW instance; name must differ from the source", core.ErrBadRequest)
	}
	tenantID := src.Labels[core.LabelTenant]
	if err := s.ensureDatabaseNameAvailable(ctx, tenantID, req.Name, ""); err != nil {
		return PostgresView{}, err
	}
	// Resolved before the billing gates, as a create resolves its environment.
	environment, err := s.recoveryEnvironment(ctx, src, req.EnvironmentID, tenantID)
	if err != nil {
		return PostgresView{}, err
	}
	if err := s.recoverTargetWindow(ctx, src, name, req); err != nil {
		return PostgresView{}, err
	}
	plan, version, err := recoverPlanVersion(src, req)
	if err != nil {
		return PostgresView{}, err
	}
	owner := src.Spec.EffectiveDatabaseUser(src.Name)
	recoveredDefault := src.Spec.DefaultUser
	if recoveredDefault == owner {
		recoveredDefault = ""
	}
	sourceBackupServerName := effectiveBackupServerName(src)
	newDB := &appv1alpha1.Database{
		// A recovered database belongs to the same workspace as its source, so it
		// lands in the same namespace (ADR043 D8).
		ObjectMeta: metav1.ObjectMeta{Name: newID, Namespace: src.Namespace},
		Spec: appv1alpha1.DatabaseSpec{
			Name:         req.Name,
			DatabaseName: src.Spec.EffectiveDatabaseName(src.Name),
			DatabaseUser: owner,
			Plan:         plan,
			Version:      version,
			// The restore must fit: the archive holds as much data as the
			// source's disk grew to, and a setting its data needs to load
			// travels with it (w4/360).
			StorageGB:    DatabaseStorageHighWater(src),
			Parameters:   tenantParameters(src.Spec.Parameters),
			DeletedUsers: recoveredRetirements(src),
			Recovery: &appv1alpha1.DatabaseRecovery{
				SourceDatabase:         src.Name,
				SourceBackupServerName: sourceBackupServerName,
				TargetTime:             ptr.Deref(req.TargetTime, ""),
			},
		},
	}
	// When the source underwent credential rotation (spec.defaultUser != ""),
	// carry that default role onto the recovered copy with a freshly minted
	// password Secret (never reusing the source's Secret or password) while
	// keeping spec.databaseUser as the create-time owner for CNPG
	// bootstrap.recovery (w5/m1056). The operator projects defaultUser above
	// [owner, retired...] so tables created by the owner and any rotated
	// credential stay reachable with an acyclic membership graph at any
	// targetTime, while retiring owner and every other non-default login.
	// The Secret is written only once every gate below has passed.
	var recoveredSecret *corev1.Secret
	if recoveredDefault != "" {
		pw, err := credpw.Generate()
		if err != nil {
			return PostgresView{}, err
		}
		secretName := postgresUserSecretName(newDB.Name, pw)
		newDB.Spec.DefaultUser = recoveredDefault
		newDB.Spec.Users = []appv1alpha1.DatabaseUser{{
			Name:            recoveredDefault,
			SecretName:      secretName,
			OwnerPrivileges: true,
		}}
		recoveredSecret = newPostgresUserSecret(newDB.Namespace, secretName, recoveredDefault, pw)
	}
	if err := refuseDatadogRoleConflict(newDB, req.keyField(), datadog); err != nil {
		return PostgresView{}, err
	}
	datadog.apply(newDB)
	if tenantID != "" {
		newDB.Labels = core.TenantLabels(tenantID)
	}
	inheritBoundary(src, newDB, environment)
	// The recovery is a new resource in the source's workspace, born inside
	// its inbound-IP rules as every create is (w9/m388).
	workspaceLayer, err := s.WorkspaceIPLayer(ctx, tenantID)
	if err != nil {
		return PostgresView{}, err
	}
	newDB.Spec.WorkspaceIPAllowList = workspaceLayer
	// It reads back its source's region, as it lives in the same placement
	// (w9/105): the one the source reads back, so a source that records none
	// passes on oregon, not the default for a new create (w10/m1020).
	resourcemeta.StampRegion(newDB, resourcemeta.ResourceRegion(src))
	// The shared create invariants, before the billing gate as on create, so a
	// plan too small for the source's data is refused here instead of failing
	// mid-restore (w4/360). An inherited plan since retired from the catalog
	// is not re-validated (see above): its storage already fit it.
	if _, known := tiers.Postgres.ByID(plan); known {
		if err := CheckDatabaseAdmission(nil, newDB.Spec); err != nil {
			return PostgresView{}, err
		}
	}
	if err := s.RequirePlanBilling(ctx, tenantID, plan); err != nil {
		return PostgresView{}, err
	}
	now := s.Now()
	resourcemeta.Touch(newDB, now)
	if recoveredSecret != nil {
		createdAt := metav1.NewTime(now)
		newDB.Spec.Users[0].CreatedAt = &createdAt
		if err := s.Client.Create(ctx, recoveredSecret); err != nil {
			return PostgresView{}, err
		}
	}
	// A recovery onto the free plan is a free create, held to the one-free
	// rule (w4/m241) as CreatePostgres is: checked under the tenant lock with
	// the write, and rolled back if a create that held no lock landed beside
	// it.
	free := plan == core.FreePlanID
	if err := core.WithFreeSlotLock(ctx, s.Workspace, tenantID, free, func(ctx context.Context) error {
		return CreateResource(ctx, s.Base, tenantID, newDB)
	}); err != nil {
		if recoveredSecret != nil {
			cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), secretCleanupTimeout)
			defer cancel()
			if cleanupErr := client.IgnoreNotFound(s.Client.Delete(cleanupCtx, recoveredSecret)); cleanupErr != nil {
				return PostgresView{}, errors.Join(err, fmt.Errorf("clean up unreferenced recovery credential Secret: %w", cleanupErr))
			}
		}
		return PostgresView{}, err
	}
	if recoveredSecret != nil {
		patchCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), secretCleanupTimeout)
		defer cancel()
		orig := recoveredSecret.DeepCopy()
		if err := controllerutil.SetOwnerReference(newDB, recoveredSecret, s.Client.Scheme()); err != nil {
			slog.WarnContext(ctx, "set ownerReference on recovered postgres credential Secret", "database", newDB.Name, "secret", recoveredSecret.Name, "err", err)
		} else if err := s.Client.Patch(patchCtx, recoveredSecret, client.MergeFrom(orig)); err != nil {
			slog.WarnContext(ctx, "patch ownerReference on recovered postgres credential Secret", "database", newDB.Name, "secret", recoveredSecret.Name, "err", err)
		}
	}
	if err := s.SettleNewMember(ctx, s.Environments, newDB, newDB.Spec.EnvironmentIPAllowList); err != nil {
		return PostgresView{}, err
	}
	// As on create: the key's Secret is owned by the new database.
	if err := s.writeDatadogAPIKey(ctx, newDB, datadog); err != nil {
		return PostgresView{}, s.RollbackCreate(ctx, newDB, err)
	}
	s.RecordDatabaseEffect(ctx, newDB, core.DatabaseCreated)
	return s.view(newDB), nil
}

// recoverTargetWindow refuses a recovery whose source has no restorable
// window yet, or whose targetTime falls outside that window.
func (s *Service) recoverTargetWindow(ctx context.Context, src *appv1alpha1.Database, name string, req RecoverRequest) error {
	target, err := core.ParseTimeArg("targetTime", req.TargetTime)
	if err != nil {
		return err
	}
	if !src.Status.BackupsEnabled {
		return fmt.Errorf("%w: %q has no backups to recover from", core.ErrBadRequest, name)
	}
	// BackupsEnabled proves configuration, not a restorable point. Refuse an
	// unestablished window before billing or Create so a dead recovery cannot
	// provision paid capacity; source-read failures remain explicit errors.
	window, err := s.recoveryWindow(ctx, src)
	if err != nil {
		return err
	}
	// The workspace plan's floor bounds the window as recovery info reports it
	// (w7/m453, w7/075), so a target the picker never offered is refused here
	// too. The base backups are read only when the floor cuts the window.
	pitr, err := s.pitrWindowOf(ctx, src)
	if err != nil {
		return err
	}
	if window.cutBy(pitr.floor) {
		_, completed, err := s.listBackups(ctx, src)
		if err != nil {
			return err
		}
		window = window.flooredAt(pitr.floor, completed)
	}
	if !window.established() {
		return fmt.Errorf("%w: %q has no restore point yet; recovery becomes available once its first backup completes", core.ErrBadRequest, name)
	}
	// A point-in-time target outside [earliest restore point, now - ten
	// minutes] is refused: before it, it can never bootstrap or lies outside
	// the plan's window; after it, Render refuses it too. The restore database
	// it provisions is paid capacity (ADR009; w21/029). The upper bound is now,
	// not the last base backup: PITR replays archived WAL past it.
	if !target.IsZero() {
		earliest, parseErr := time.Parse(time.RFC3339, window.earliest)
		if parseErr == nil && target.Before(earliest) {
			return core.NewBadRequestError("RECOVERY_TARGET_BEFORE_WINDOW",
				"targetTime is before the earliest restore point ("+window.earliest+")",
				map[string]any{"earliestRecoveryTime": window.earliest})
		}
		now := s.Now()
		if target.After(now) {
			return core.NewBadRequestError("RECOVERY_TARGET_IN_FUTURE",
				"targetTime is in the future", nil)
		}
		if latest := now.Add(-recoveryMinimumAge); target.After(latest) {
			latestText := latest.UTC().Truncate(time.Second).Format(time.RFC3339)
			return core.NewBadRequestError("RECOVERY_TARGET_TOO_RECENT",
				"targetTime is within ten minutes of now; choose a time no later than "+latestText,
				map[string]any{"latestTargetTime": latestText})
		}
	}
	return nil
}

// recoverPlanVersion validates a caller-supplied plan and version against the
// source, and resolves the plan and version the recovered database runs.
func recoverPlanVersion(src *appv1alpha1.Database, req RecoverRequest) (string, string, error) {
	// Recovery was written as its own create path and inherited none of the
	// shared create invariants (codex round-5 F5). A caller-supplied plan and
	// version reached the CR unvalidated, and neither billing gate ran, so a
	// recovery could provision paid capacity that CreatePostgres and SetPlan
	// would both have refused for the identical cost.
	//
	// Only CALLER-SUPPLIED values are validated, exactly as CreatePostgres
	// treats req.Version: an inherited plan/version comes from a Database that
	// already exists, and re-validating it would refuse to recover an instance
	// on a plan since retired from the catalog — or one whose version is empty
	// because it takes the operator's default. The billing gates use the
	// RESOLVED plan either way, because that is what the recovery actually costs.
	//
	// The plan resolves only after it is canonicalized: Render's API spells it
	// basic_256mb or 1c-4g, and the CR accepts the catalog id alone (w34/006).
	// A known plan below the source's tier is refused as Render refuses it
	// (w6/m732).
	if req.Plan != "" {
		req.Plan = tiers.Postgres.CanonicalID(req.Plan)
		if _, ok := tiers.Postgres.ByID(req.Plan); !ok {
			return "", "", UnknownPlanError()
		}
		if allowed := recoveryPlans(src.Spec.Plan); !slices.Contains(allowed, req.Plan) {
			return "", "", recoveryPlanBelowSourceError(req.Plan, src.Spec.Plan, allowed)
		}
	}
	srcVersion := currentPostgresVersion(src)
	if req.Version != "" {
		if !postgresVersionKnown(req.Version) {
			return "", "", fmt.Errorf("%w: version must be one of %s", core.ErrBadRequest, supportedPostgresVersionText())
		}
		if srcVersion != "" && req.Version != srcVersion {
			return "", "", core.NewBadRequestError(
				PostgresRecoveryVersionMismatchCode,
				fmt.Sprintf("recovery must use the source database's PostgreSQL version (%s); recover at version %s first and then upgrade the recovered database", srcVersion, srcVersion),
				map[string]any{"version": req.Version, "sourceVersion": srcVersion},
			)
		}
	}
	plan := req.Plan
	if plan == "" {
		plan = src.Spec.Plan
	}
	version := req.Version
	if version == "" {
		version = srcVersion
	}
	return plan, version, nil
}

// recoveryDatadog is a recovery's Datadog monitoring, by Render's rule: the
// key "Defaults to the API key of the original database. Use an empty string
// to prevent copying", and the site defaults to the original's too (pinned
// OpenAPI, recover-postgres). A copied key is read from the source's Secret
// and written into the copy's own.
func (s *Service) recoveryDatadog(ctx context.Context, src *appv1alpha1.Database, newID string, req RecoverRequest) (*datadogChange, error) {
	key, site := req.DatadogAPIKey, req.DatadogSite
	if key == nil {
		copied, err := s.datadogAPIKeyOf(ctx, src)
		if err != nil {
			return nil, err
		}
		key = &copied
	}
	if site == nil && src.Spec.Datadog != nil {
		site = &src.Spec.Datadog.Site
	}
	return resolveDatadog(newID, nil, req.keyField(), key, site)
}

// recoveryPlans are the catalog plans a recovery of a database on sourcePlan
// may choose, in catalog order: every plan no lower a tier than the source's.
// Render's recover-postgres plan "Cannot be a lower tier plan than the
// original database", and bex orders tiers by monthly price
// (pricing.PostgresTierAtLeast, ADR009 § Restore choices). A source plan the
// price sheet does not list (one since retired) has no tier, so every plan
// stays open to its recovery.
func recoveryPlans(sourcePlan string) []string {
	var allowed []string
	for _, plan := range tiers.Postgres.IDs() {
		if atLeast, listed := pricing.Default.PostgresTierAtLeast(plan, sourcePlan); atLeast || !listed {
			allowed = append(allowed, plan)
		}
	}
	return allowed
}

// recoveryPlanBelowSourceError refuses a recovery plan below the source's
// tier, naming the lowest plan the recovery may choose: the first of allowed,
// since the catalog's ladder rises in price.
func recoveryPlanBelowSourceError(plan, sourcePlan string, allowed []string) error {
	lowest := sourcePlan
	if len(allowed) > 0 {
		lowest = allowed[0]
	}
	return core.NewBadRequestError("RECOVERY_PLAN_BELOW_SOURCE",
		fmt.Sprintf("plan %s is a lower tier than the source database's plan %s; choose %s or a higher plan", plan, sourcePlan, lowest),
		map[string]any{"field": "plan", "plan": plan, "sourcePlan": sourcePlan, "minimumPlan": lowest})
}

// recoveredRetirements are the logins a recovered copy retires (w5/m384,
// w34/m543, w5/m1056). A login retired after the restore target — or any
// non-default user still in src.Spec.Users — comes back from the backup with
// its old password as an active LOGIN role unless the copy retires it in
// spec.deletedUsers (which CNPG applies as NOLOGIN + NULL password once the
// restored primary starts). Logical-replication roles are retired the same way
// so REPLICATION and pg_create_subscription never survive on the copy.
//
// When src rotated off its create-time owner (src.Spec.DefaultUser != ""), the
// recovered copy provisions that default credential as its sole active login
// and retires the create-time owner alongside every other non-default login so
// zero unexposed or ghost logins survive. Otherwise the create-time owner
// remains the copy's default credential (and CNPG strips any
// logical-replication privileges from it because the copy enables none).
func recoveredRetirements(src *appv1alpha1.Database) []string {
	owner := src.Spec.EffectiveDatabaseUser(src.Name)
	keep := src.Spec.DefaultCredential(src.Name)
	seen := make(map[string]struct{}, len(src.Spec.DeletedUsers)+len(src.Spec.Users)+3)
	var out []string
	add := func(u string) {
		if u == "" || u == keep {
			return
		}
		if _, dup := seen[u]; dup {
			return
		}
		seen[u] = struct{}{}
		out = append(out, u)
	}
	for _, u := range src.Spec.DeletedUsers {
		add(u)
	}
	add(owner)
	for _, u := range src.Spec.Users {
		add(u.Name)
	}
	if lr := src.Spec.LogicalReplication; lr != nil {
		add(lr.PublisherRole)
		add(lr.SubscriberRole)
	}
	return out
}

// tenantParameters is the source's parameter overrides a recovery carries,
// each under its canonical name: every one but the platform-managed names,
// which the platform sets for the restore itself (recovery_target*, WAL
// archival, …) and admission refuses, so a legacy source holding one cannot
// wedge the restore (w4/360). A name is dropped in any spelling, so
// `Archive_Mode` goes too, and two spellings of one name resolve as the
// operator resolves them: the keys sort, and the later one wins.
func tenantParameters(params map[string]string) map[string]string {
	out := make(map[string]string, len(params))
	for _, name := range slices.Sorted(maps.Keys(params)) {
		if canonical := pgparams.Canonical(name); !operatorManagedParameter(canonical) {
			out[canonical] = params[name]
		}
	}
	return out
}

// operatorManagedParameter reports whether the postgresql.conf setting name,
// in any spelling, is one a recovery leaves to the platform: every name the
// platform owns (pgparams, the table the operator drops by), and the settings
// the operator sets for a copy where it needs them, which a carried value
// would lift.
func operatorManagedParameter(name string) bool {
	return pgparams.PlatformOwned(name) || recoverySetParameters[pgparams.Canonical(name)]
}

// recoverySetParameters are the settings the operator owns only where the
// database needs them, so it keeps a legacy declared value elsewhere, and a
// recovery never carries one.
var recoverySetParameters = map[string]bool{
	// The insights surface's own switch: every reconcile projects
	// pg_stat_statements.track=top, Render's (ADR009 § legacy query-insights
	// convergence), and a declared value would overwrite it, blanking the
	// top-queries panel with no other sign.
	"pg_stat_statements.track": true,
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

// recoveryEnvironment resolves the environment a recovery joins: the caller's
// explicit environmentId when supplied, or the source's environment when
// omitted — through the same resolver a create uses, so workspace ownership
// and the protected-environment Admin gate apply identically to CreatePostgres
// (w3/m281, w5/m582). When the source belongs to a protected or network-isolated
// environment and the caller targets a different explicit environmentId, leaving
// that source boundary also requires a workspace Admin (w4/356, w34-routine/084).
// An unassigned source with no requested environment yields none; an
// unresolvable environment refuses the recovery (w4/356).
func (s *Service) recoveryEnvironment(ctx context.Context, src *appv1alpha1.Database, requestedID, tenantID string) (core.EnvironmentAssignment, error) {
	srcEnv := src.Labels[core.LabelEnvironment]
	if requestedID == "" {
		if srcEnv == "" {
			return core.EnvironmentAssignment{}, nil
		}
		return core.ResolveEnvironmentForCreate(ctx, s.Environments, id.EnvironmentPublicID(srcEnv), tenantID)
	}
	if srcEnv != "" && id.EnvironmentPublicID(requestedID) != id.EnvironmentPublicID(srcEnv) {
		srcAssignment, err := core.ResolveEnvironmentMembership(ctx, s.Environments, id.EnvironmentPublicID(srcEnv), tenantID)
		if err != nil {
			return core.EnvironmentAssignment{}, err
		}
		if srcAssignment.Protected || srcAssignment.NetworkIsolationEnabled {
			check := srcAssignment
			check.Protected = true
			if guard, ok := s.Environments.(core.EnvironmentPlacementGuard); ok {
				if err := guard.RequirePlacement(ctx, check); err != nil {
					return core.EnvironmentAssignment{}, err
				}
			} else if err := core.PlacementRefusal(srcAssignment.ID, s.AuthorizeDatabaseFresh(ctx, core.RelCanManage, src)); err != nil {
				return core.EnvironmentAssignment{}, err
			}
		}
	}
	return core.ResolveEnvironmentForCreate(ctx, s.Environments, requestedID, tenantID)
}

// inheritBoundary keeps a recovery inside its authorized environment boundary
// and copies the source's own external access and IP allow-list (w4/356,
// w5/m582). Leaving a protected or isolated source environment via an explicit
// environmentId requires an Admin in recoveryEnvironment above. Render does the
// same for IP allow-lists: "the recovery instance always copies the IP address
// allow list from the original instance" (render.com/docs/postgresql-backups,
// 2026-10-19). An unassigned recovery gets no project either: a resource is in
// a project only through one of its environments (w1/m764).
func inheritBoundary(src, dst *appv1alpha1.Database, environment core.EnvironmentAssignment) {
	dst.Spec.Public = src.Spec.Public
	dst.Spec.IPAllowList = slices.Clone(src.Spec.IPAllowList)
	if environment.ID != "" {
		dst.Spec.EnvironmentIPAllowList = core.ApplyGrouping(dst, environment)
	}
}

// ListExports lists logical pg_dump exports newest first. A dump is the entire
// database, so even listing it (Render's list response contains the download
// URL) is gated by can_view_sensitive rather than ordinary can_view.
//
// A request that returned at least one download URL is a download of a logical
// backup, Render's DownloadDatabaseBackupEvent, and records one row once every
// URL was minted (w21/105): the URL points at the object store, so this list is
// the one moment bex-api sees the download. A list that minted none (no export
// is available yet, or each has expired) records none, and a refused one is the
// denial its authorization already recorded.
func (s *Service) ListExports(ctx context.Context, name string) ([]ExportView, error) {
	// The exports are the primary's spec/status state, shared by its
	// replicas: a replica id lists them (authorization first), while the
	// create verb refuses the replica id with the primary-only 400.
	target, err := s.resolveLiveTarget(ctx, core.RelCanViewSensitive, name)
	if err != nil {
		return nil, err
	}
	d := target.db
	withURLs := !exportURLsWithheld(ctx)
	if withURLs {
		// codex round-9 #7: every available row below is presigned into a fresh
		// 15-minute bearer download URL — a bearer-capability mint. Reassert
		// can_view_sensitive uncached so a revocation inside PositiveTTL cannot
		// ride a cached positive to one last full-dump URL.
		if err := s.AuthorizeDatabaseFresh(ctx, core.RelCanViewSensitive, d); err != nil {
			return nil, err
		}
		if err := s.requireUnprotected(ctx, d, core.VerbViewCredentials); err != nil {
			return nil, err
		}
	}
	statusByID := make(map[string]appv1alpha1.DatabaseExportStatus, len(d.Status.Exports))
	for _, status := range d.Status.Exports {
		statusByID[status.ID] = status
	}
	now := s.Now().UTC()
	out := make([]ExportView, 0, len(d.Spec.Exports))
	minted := false
	for i := len(d.Spec.Exports) - 1; i >= 0; i-- {
		request := d.Spec.Exports[i]
		status, ok := statusByID[request.ID]
		if !ok {
			status = appv1alpha1.DatabaseExportStatus{
				ID:        request.ID,
				Phase:     appv1alpha1.DatabaseExportCreated,
				CreatedAt: request.RequestedAt,
			}
		}
		view := ExportView{
			ID:            request.ID,
			CreatedAt:     status.CreatedAt,
			Status:        string(status.Phase),
			ExpiresAt:     status.ExpiresAt,
			Filename:      status.Filename,
			FailureReason: status.FailureReason,
		}
		if view.CreatedAt == "" {
			view.CreatedAt = request.RequestedAt
		}
		if status.Phase == appv1alpha1.DatabaseExportAvailable {
			if expiresAt, parseErr := time.Parse(time.RFC3339, status.ExpiresAt); parseErr == nil && !now.Before(expiresAt) {
				view.Status = string(appv1alpha1.DatabaseExportExpired)
			} else if withURLs {
				ttl := ExportURLTTL
				if !expiresAt.IsZero() && expiresAt.Sub(now) < ttl {
					ttl = expiresAt.Sub(now)
				}
				if s.ExportSigner == nil {
					return nil, fmt.Errorf("presign export %s: download signer is not configured", status.ID)
				}
				view.URL, err = s.ExportSigner.Presign(ctx, d, status, ttl)
				if err != nil {
					return nil, fmt.Errorf("presign export %s: %w", status.ID, err)
				}
				view.URLExpiresAt = now.Add(ttl).Format(time.RFC3339)
				minted = true
			}
		}
		out = append(out, view)
	}
	if minted {
		s.RecordSecretsViewed(ctx, core.AuditVerbDownloadDatabaseBackup, d.Labels[core.LabelTenant], core.DatabaseTarget(d.Name), d.Spec.Name)
	}
	return out, nil
}

// exportURLsKey marks a context whose ListExports must mint no download URL.
type exportURLsKey struct{}

// withoutExportURLs asks ListExports for the exports' status alone: no URL is
// minted, so no download is recorded. GraphQL's databaseExports uses it for a
// query that does not select url, the dashboard's 25-second status poll, which
// would otherwise write a DownloadDatabaseBackupEvent for every poll of an open
// Recovery tab (the env var list's Selects(p, "value") is the precedent, w4/m321).
func withoutExportURLs(ctx context.Context) context.Context {
	return context.WithValue(ctx, exportURLsKey{}, true)
}

func exportURLsWithheld(ctx context.Context) bool {
	withheld, _ := ctx.Value(exportURLsKey{}).(bool)
	return withheld
}

// maxTerminalExportHistory bounds how many TERMINAL exports (failed/expired)
// stay in spec.exports once newer ones exist (round-11 #9): every non-terminal
// phase is always kept. Without the bound, spec.exports grows append-only, so
// repeated create-export requests bloat the Database CR (etcd object size) and
// make every reconcile and list traversal cost O(all history).
const maxTerminalExportHistory = 10

// pruneTerminalExports keeps every non-terminal request plus the most recent
// maxTerminalExportHistory terminal ones. Requests append in order, so the
// newest terminals are the last in the list; an entry whose status has not
// caught up yet is non-terminal by definition and always kept. Artifacts of
// pruned entries are unaffected: expiry is driven by the operator from the
// entries it already observed.
func pruneTerminalExports(spec []appv1alpha1.DatabaseExportRequest, statusByID map[string]appv1alpha1.DatabaseExportPhase) []appv1alpha1.DatabaseExportRequest {
	terminal := func(id string) bool {
		phase, observed := statusByID[id]
		return observed && (phase == appv1alpha1.DatabaseExportFailed || phase == appv1alpha1.DatabaseExportExpired)
	}
	var terminalIdx []int
	for i, request := range spec {
		if terminal(request.ID) {
			terminalIdx = append(terminalIdx, i)
		}
	}
	if len(terminalIdx) <= maxTerminalExportHistory {
		return spec
	}
	drop := make(map[int]bool, len(terminalIdx)-maxTerminalExportHistory)
	for _, i := range terminalIdx[:len(terminalIdx)-maxTerminalExportHistory] {
		drop[i] = true
	}
	kept := make([]appv1alpha1.DatabaseExportRequest, 0, len(spec)-len(drop))
	for i, request := range spec {
		if !drop[i] {
			kept = append(kept, request)
		}
	}
	return kept
}

func checkExportPreconditions(d *appv1alpha1.Database, name string) (map[string]appv1alpha1.DatabaseExportPhase, error) {
	if err := core.NotFoundIfDeleting(d); err != nil {
		return nil, err
	}
	if err := RefuseRecoveryFailed(d); err != nil {
		return nil, err
	}
	if !d.Status.BackupsEnabled {
		// A Free database has no backups by plan (Render: "Free Render
		// Postgres databases don't support any form of backups"), which is the
		// user's to act on and reads like the other Free limits. A paid one
		// without a store is the platform's fault and keeps saying so (w8/277).
		if !core.PaidPlan(d.Spec.Plan) {
			return nil, core.NewBadRequestError("POSTGRES_EXPORT_PLAN_UNSUPPORTED",
				"logical exports require a paid Postgres plan; Free databases have no backups",
				map[string]any{"plan": "free"})
		}
		return nil, fmt.Errorf("%w: %q has no backup store; exports are unavailable", core.ErrBadRequest, name)
	}
	if d.Spec.Suspended {
		return nil, fmt.Errorf("%w: %q is suspended; resume it before creating an export", core.ErrConflict, name)
	}
	statusByID := make(map[string]appv1alpha1.DatabaseExportPhase, len(d.Status.Exports))
	for _, status := range d.Status.Exports {
		statusByID[status.ID] = status.Phase
	}
	for _, request := range d.Spec.Exports {
		phase, observed := statusByID[request.ID]
		if !observed || phase == appv1alpha1.DatabaseExportCreated || phase == appv1alpha1.DatabaseExportRunning {
			return nil, fmt.Errorf("%w: an export is already in progress for %q", core.ErrConflict, name)
		}
	}
	return statusByID, nil
}

// CreateExport appends logical-export intent to the Database CR. The operator
// owns the pg_dump/upload Job and writes the lifecycle back to status; bex-api
// never handles dump bytes. Render permits only one in-progress export per DB.
func (s *Service) CreateExport(ctx context.Context, name string) (ExportView, error) {
	ctx = core.WithDeferredAllowedWriteAudit(ctx)
	d, err := s.fetchPrimaryOnlyDatabase(ctx, core.RelCanOperate, name)
	if err != nil {
		return ExportView{}, err
	}
	if _, err := checkExportPreconditions(d, name); err != nil {
		return ExportView{}, err
	}
	if err := s.RequireBillingMutation(ctx, d.Labels[core.LabelTenant]); err != nil {
		return ExportView{}, err
	}

	exportID := id.New(id.Export)
	requestedAt := s.Now().UTC().Format(time.RFC3339)
	err = s.retryDatabaseOptimisticPatch(ctx, d, true, func(cur *appv1alpha1.Database) (bool, error) {
		statusByID, err := checkExportPreconditions(cur, name)
		if err != nil {
			return false, err
		}
		pruned := pruneTerminalExports(cur.Spec.Exports, statusByID)
		cur.Spec.Exports = append(pruned, appv1alpha1.DatabaseExportRequest{ID: exportID, RequestedAt: requestedAt})
		return true, nil
	})
	if err != nil {
		return ExportView{}, err
	}
	s.RecordDatabaseBackupStarted(ctx, d, exportID)
	return ExportView{ID: exportID, CreatedAt: requestedAt, Status: string(appv1alpha1.DatabaseExportCreated)}, nil
}
