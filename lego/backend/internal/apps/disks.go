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

package apps

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"k8s.io/utils/ptr"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/mcputil"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Persistent service disks (docs/ADR082-persistent-disks.md D6).
//
// The control-plane row is the source of truth: it is what the projector turns
// into spec.disk and what the provisioned-capacity meter bills from. Every
// refusal here mirrors a CRD-level CEL rule, so the API's 400 and the API
// server's rejection say the same thing — a Blueprint apply that bypasses
// bex-api cannot land a disk this layer would have refused. The size cap is
// the one rule stricter than the CRD: the CRD admits Hetzner's 10 000 GB, the
// ceiling support may raise a disk to, while bex-api stops at Render's 1 TB.

// diskDefaultSizeGB and diskRESTCreateDefaultSizeGB are the sizes a request
// that names none gets; diskMinSizeGB and diskMaxSizeGB bound the sizes a user
// may ask for. Each surface applies its default where it decodes the request,
// so a 0 that was sent is refused, not read as a size left out: a disk only
// grows, and a size nobody asked for could be undone only by deleting the disk
// (w34-routine/620).
const (
	// diskDefaultSizeGB is Render's Blueprint default and what both of its
	// dashboard's disk forms start at. GraphQL and MCP take it too.
	diskDefaultSizeGB = 10
	// diskRESTCreateDefaultSizeGB is the default Render's API documents for
	// serviceDetails.disk on POST /v1/services (`serviceDisk`: "Defaults to 1").
	diskRESTCreateDefaultSizeGB = 1
	// diskMinSizeGB is Render's smallest disk, 1 GB (w8/215). Hetzner's
	// smallest Cloud Volume is 10 GB, so a 1-9 GB disk sits on a 10 GB volume
	// (the CSI driver rounds the claim up). bex absorbs the difference: every
	// surface reports, and the disk meter bills, the size the user asked for,
	// as Render does (ADR082 D6/D8, ADR018). w1/078 had raised this to 10 and
	// refused smaller disks, which broke every Render template declaring
	// `sizeGB: 1`. The CRD's own Minimum is 1 too (lego/types app_types.go).
	diskMinSizeGB = 1
	// diskMaxSizeGB is Render's self-serve cap, 1 TB (w4/732). Render's
	// dashboard stops both disk forms at 1000 GB ("For sizes larger than 1 TB,
	// please contact support"), maps its server's "disk size cannot exceed
	// 1TB" refusal, and its Terraform provider refuses size_gb above 1000. A
	// larger disk is a support request, and a disk already above 1 TB keeps
	// its size (validateDiskSize).
	diskMaxSizeGB = 1000
)

// diskReservedMountPaths are the exact paths a volume must not be mounted over,
// because the platform populates them: mounting there shadows the build output,
// the projected credentials, or the whole root filesystem. Render's own list,
// plus bex's secret mount and its health-probe mount (the operator's
// healthProbeMountPath): a disk there duplicates that volume mount, and the API
// server refuses the Deployment as Invalid, which the customer would read only
// as a platform error (w9/090). Subdirectories of each remain legal.
var diskReservedMountPaths = []string{
	"/etc", "/etc/secrets",
	"/home", "/home/render",
	"/opt", "/opt/render", "/opt/render/project", "/opt/render/project/src",
	"/bex-health",
}

// DiskView is the disk as every surface presents it, in Render's field shape.
type DiskView struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	MountPath string    `json:"mountPath"`
	SizeGB    int32     `json:"sizeGB"`
	ServiceID string    `json:"serviceId"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
	// tenantID is the disk's workspace: the list's ownerId filter reads it.
	tenantID string
	// latestDeployID is the deploy the write that answers this disk opened, ""
	// when it opened none and on every read. GraphQL alone answers it, as
	// Disk.latestDeployId: Render's REST disk has no such field.
	latestDeployID string
	// latestDeployWaits is that this deploy waits for the one in progress.
	latestDeployWaits bool
}

// savedDiskView is d as the write that saved service answers it.
func savedDiskView(d store.Disk, saved AppView) DiskView {
	v := diskView(d)
	v.latestDeployID, v.latestDeployWaits = saved.LatestDeployID, saved.latestDeployWaits
	return v
}

func diskView(d store.Disk) DiskView {
	return DiskView{
		ID: d.ID, Name: d.Name, MountPath: d.MountPath, SizeGB: d.SizeGB,
		ServiceID: d.AppID, CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt,
		tenantID: d.TenantID,
	}
}

// AddDisk attaches a disk to a service and redeploys it. Render's
// POST /v1/disks: "The service must be redeployed for the disk to be attached",
// which here is the spec change itself — the new volume rewrites the pod
// template, so the operator rolls it (with a brief interruption, since a
// disk-bearing service deploys stop-then-start).
func (s *Service) AddDisk(ctx context.Context, serviceID, name, mountPath string, sizeGB int32) (DiskView, error) {
	a, err := s.AuthorizeApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, serviceID)
	if err != nil {
		return DiskView{}, err
	}
	if s.Store == nil {
		return DiskView{}, errDisksUnavailable()
	}
	if err := s.requireUnprotected(ctx, a, "create"); err != nil {
		return DiskView{}, err
	}
	tenantID := a.Labels[core.LabelTenant]
	// Validation first (authorization already ran above): an ineligible
	// service, an invalid name, mount path or size, an unmanaged service, and
	// the already-has-a-disk conflict are pure functions of the fetched
	// service and the request, so they refuse on their own merits before the
	// billing gate, as UpdateDisk's validation does.
	name, mountPath, sizeGB, err = validateDisk(a, name, mountPath, sizeGB, 0)
	if err != nil {
		return DiskView{}, err
	}
	if _, err := diskSlotRefusal(a); err != nil {
		return DiskView{}, err
	}
	// A disk is a paid resource that starts billing the moment it exists, so it
	// goes through the same payment gate a plan change does rather than the
	// weaker mutation gate.
	if err := s.RequirePlanBilling(ctx, tenantID, a.Spec.Tier); err != nil {
		return DiskView{}, err
	}
	disk, err := s.Store.CreateDisk(ctx, tenantID, managedAppID(a), name, mountPath, sizeGB)
	if err != nil {
		return DiskView{}, store.MapError(err)
	}
	// A service with a disk keeps the default shutdown delay, as on Render, so
	// a custom one returns to 30 s in the same write that attaches the disk.
	// Render documents the rule, not what attaching does to a delay already
	// set: the reset is bex's choice (w6/m548 t001).
	delayReset := ptr.Deref(a.Spec.MaxShutdownDelaySeconds, defaultMaxShutdownDelaySeconds) != defaultMaxShutdownDelaySeconds
	saved, err := s.patchFetched(ctx, a, func(a *appv1alpha1.App) {
		a.Spec.Disk = &appv1alpha1.DiskSpec{Name: name, MountPath: mountPath, SizeGB: sizeGB}
		a.Spec.MaxShutdownDelaySeconds = nil
	})
	if err != nil {
		// The row is the source of truth and the projector converges the CR on
		// its next pass, so a failed patch is not a lost disk — but the caller
		// still needs to know the rollout has not happened yet.
		return DiskView{}, fmt.Errorf("attach disk: %w", err)
	}
	s.RecordDiskChanged(ctx, a, core.AuditVerbAddDisk, disk.ID, nil, &disk.SizeGB)
	if delayReset {
		s.RecordAppConfigChanged(ctx, a, core.AuditVerbSetMaxShutdownDelay)
	}
	return savedDiskView(disk, saved), nil
}

// ListDisks returns the workspace's disks, or one service's when serviceID is
// set (Render's serviceIds filter, narrowed to the single-disk reality).
func (s *Service) ListDisks(ctx context.Context, serviceID string) ([]DiskView, error) {
	if serviceID != "" {
		a, err := s.AuthorizeApp(ctx, core.RelCanView, serviceID)
		if err != nil {
			return nil, err
		}
		if s.Store == nil {
			return nil, errDisksUnavailable()
		}
		disks, err := s.Store.ListDisks(ctx, a.Labels[core.LabelTenant], managedAppID(a))
		if err != nil {
			return nil, err
		}
		return diskViews(disks), nil
	}
	if err := s.Authorize(ctx, core.RelCanView); err != nil {
		return nil, err
	}
	if s.Store == nil {
		return nil, errDisksUnavailable()
	}
	disks, err := s.Store.ListDisks(ctx, s.WorkspaceOrDefault(ctx), "")
	if err != nil {
		return nil, err
	}
	return diskViews(disks), nil
}

// filterDisks is ListDisks as the serviceId filter of REST's and GraphQL's
// lists reads it: a service the caller cannot find has no disk to list, as on
// Render (read live 2026-12-27, w6/m1173). One that exists nowhere and one in
// a workspace the caller is not in answer alike, and a refusal with a cause of
// its own stands (core.CannotFind). MCP list_disks, a tool Render's server does
// not have, names the service it did not find, as every tool given an id does.
func (s *Service) filterDisks(ctx context.Context, serviceID string) ([]DiskView, error) {
	disks, err := s.ListDisks(ctx, serviceID)
	if serviceID != "" && core.CannotFind(err) {
		return []DiskView{}, nil
	}
	return disks, err
}

// workspaceDisks is one workspace's disks: the named one, or the caller's
// own when ownerID is empty.
func (s *Service) workspaceDisks(ctx context.Context, ownerID string) ([]DiskView, error) {
	return s.ListDisks(core.WithWorkspace(ctx, ownerID), "")
}

func diskViews(disks []store.Disk) []DiskView {
	out := make([]DiskView, 0, len(disks))
	for _, d := range disks {
		out = append(out, diskView(d))
	}
	return out
}

// GetDisk reads one disk. Like every disk verb it authorizes against the
// OWNING SERVICE's workspace, never the caller's default one, so a disk id
// from another workspace is refused rather than read.
func (s *Service) GetDisk(ctx context.Context, diskID string) (DiskView, error) {
	disk, _, err := s.authorizeDisk(ctx, core.RelCanView, diskID)
	if err != nil {
		return DiskView{}, err
	}
	return diskView(disk), nil
}

// UpdateDisk applies Render's mutable fields: name, mountPath, and a GROW of
// sizeGB. A shrink is refused here, in the store, and by the CRD — three layers
// for one rule, because shrinking a filesystem under a running service destroys
// data.
func (s *Service) UpdateDisk(ctx context.Context, diskID string, name, mountPath *string, sizeGB *int32) (DiskView, error) {
	disk, a, err := s.authorizeDisk(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, diskID)
	if err != nil {
		return DiskView{}, err
	}
	tenantID := a.Labels[core.LabelTenant]
	// Validation first (authorization already ran in authorizeDisk): an
	// invalid name, mount path, size, or shrink is a 400 on its own merits,
	// never masked by a billing refusal.
	if name, err = trimAndValidate(name, validateDiskName); err != nil {
		return DiskView{}, err
	}
	if mountPath, err = trimAndValidate(mountPath, validateDiskMountPath); err != nil {
		return DiskView{}, err
	}
	if sizeGB != nil {
		if err := validateDiskSize(*sizeGB, disk.SizeGB); err != nil {
			return DiskView{}, err
		}
		if *sizeGB < disk.SizeGB {
			return DiskView{}, fmt.Errorf("%w: sizeGB can only grow (current %dGB, requested %dGB)",
				core.ErrBadRequest, disk.SizeGB, *sizeGB)
		}
	}
	// A PATCH naming the values already in effect changes nothing — the
	// unchanged branch below writes nothing and records nothing — so it
	// answers the current view before either billing gate, as the datastore
	// no-op PATCH (#482) and the autoscaling unchanged sync do. The gates
	// fire on the transition they hold: growing a disk increases billed
	// provisioned storage, so it goes through the same payment-method gate
	// as AddDisk (RequireBillingFor with paidIntent=true); a non-billable
	// rename or remount stays on RequireBillingMutation (dunning only).
	unchanged := (name == nil || *name == disk.Name) &&
		(mountPath == nil || *mountPath == disk.MountPath) &&
		(sizeGB == nil || *sizeGB == disk.SizeGB)
	if unchanged {
		return diskView(disk), nil
	}
	if sizeGB != nil && *sizeGB > disk.SizeGB {
		if err := s.RequireBillingFor(ctx, tenantID, true); err != nil {
			return DiskView{}, err
		}
	} else if err := s.RequireBillingMutation(ctx, tenantID); err != nil {
		return DiskView{}, err
	}
	updated, err := s.Store.UpdateDisk(ctx, diskID, name, mountPath, sizeGB)
	if err != nil {
		return DiskView{}, store.MapError(err)
	}
	saved, err := s.patchFetched(ctx, a, func(a *appv1alpha1.App) {
		var restoreSnapshot string
		if a.Spec.Disk != nil {
			restoreSnapshot = a.Spec.Disk.RestoreSnapshot
		}
		a.Spec.Disk = &appv1alpha1.DiskSpec{
			Name: updated.Name, MountPath: updated.MountPath, SizeGB: updated.SizeGB,
			RestoreSnapshot: restoreSnapshot,
		}
	})
	if err != nil {
		return DiskView{}, fmt.Errorf("update disk: %w", err)
	}
	s.RecordDiskChanged(ctx, a, core.AuditVerbUpdateDisk, updated.ID, &disk.SizeGB, &updated.SizeGB)
	return savedDiskView(updated, saved), nil
}

// diskDetachRolls reports whether detaching a's disk rolls a release the
// rollout patch would gate: the spec carries a disk, the service is managed
// and running, and no empty-repo hold saves the change for the next deploy.
// It mirrors rollout.enforceBilling's exemptions, so the action projection
// and DeleteDisk's pre-check ask exactly when the patch would.
func diskDetachRolls(a *appv1alpha1.App) bool {
	if a.Spec.Disk == nil || a.Spec.Suspended || managedAppID(a) == "" {
		return false
	}
	_, waiting := a.Annotations[appv1alpha1.AnnotationRepoEmpty]
	return !waiting || a.Spec.Image != "" || a.Spec.BuildSource != nil
}

// DeleteDisk detaches and destroys the volume. Render is blunt about this and
// so is bex: "All data on the disk will be lost. The disk's associated service
// will immediately lose access to it." It answers the disk it destroyed, with
// the deploy the detach opened (w7/m1098).
func (s *Service) DeleteDisk(ctx context.Context, diskID string) (DiskView, error) {
	disk, a, err := s.authorizeDisk(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, diskID)
	if err != nil {
		return DiskView{}, err
	}
	if err := s.requireUnprotected(ctx, a, "delete"); err != nil {
		return DiskView{}, err
	}
	// The detach patch rolls a release, so the rollout gate refuses it under
	// enforcement — after the row delete below would have landed, leaving
	// the row gone and the spec stale behind the refusal. Ask first, as
	// UpdateDisk's gates ask before its store write, so a refused detach
	// writes nothing. The patch's own gate stays as the backstop.
	if diskDetachRolls(a) {
		if err := s.RequireBillingMutation(ctx, a.Labels[core.LabelTenant]); err != nil {
			return DiskView{}, err
		}
	}
	if err := s.Store.DeleteDisk(ctx, diskID); err != nil {
		return DiskView{}, store.MapError(err)
	}
	saved, err := s.patchFetched(ctx, a, func(a *appv1alpha1.App) {
		a.Spec.Disk = nil
	})
	if err != nil {
		return DiskView{}, fmt.Errorf("detach disk: %w", err)
	}
	s.RecordDiskChanged(ctx, a, core.AuditVerbDeleteDisk, disk.ID, nil, nil)
	return savedDiskView(disk, saved), nil
}

// authorizeDisk resolves a disk id to its row and its owning App, authorizing
// against that App. The row lookup happens first because the disk id alone
// carries no workspace — on a miss we still authorize against the acting
// workspace before returning ErrNotFound so an unauthorized caller receives
// 403 + a denied audit row instead of a 404 existence oracle.
func (s *Service) authorizeDisk(ctx context.Context, relation, diskID string) (store.Disk, *appv1alpha1.App, error) {
	if s.Store == nil {
		// Without a store no disk can exist, but an unauthorized caller must
		// still be refused — and audited — rather than told which subsystems
		// this deployment runs. This coarse gate exists only for that case; the
		// authoritative one below runs whenever a disk can actually be resolved,
		// so production never double-gates.
		if err := s.Authorize(ctx, relation); err != nil {
			return store.Disk{}, nil, err
		}
		return store.Disk{}, nil, errDisksUnavailable()
	}
	disk, err := s.Store.GetDisk(ctx, diskID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			if authErr := s.Authorize(core.WithDeferredAllowedWriteAudit(ctx), relation); authErr != nil {
				return store.Disk{}, nil, authErr
			}
		}
		return store.Disk{}, nil, store.MapError(err)
	}
	a, err := s.AuthorizeApp(ctx, relation, disk.AppID)
	if err != nil {
		return store.Disk{}, nil, err
	}
	return disk, a, nil
}

// trimAndValidate normalizes an optional PATCH field in place. nil stays nil:
// an omitted field must be left alone, not validated into an empty one.
func trimAndValidate(value *string, validate func(string) error) (*string, error) {
	if value == nil {
		return nil, nil
	}
	trimmed := strings.TrimSpace(*value)
	if err := validate(trimmed); err != nil {
		return nil, err
	}
	return &trimmed, nil
}

func errDisksUnavailable() error {
	return fmt.Errorf("%w: disks require the control-plane store", core.ErrUnavailable)
}

// The disk rules every surface states in the same words.
const (
	diskPaidPlanRefusal        = "disks require a paid compute plan"
	diskWithAutoscalingRefusal = "a service with a disk cannot use autoscaling"
	// diskShutdownDelayRefusal is Render's Blueprint validator's own sentence
	// (w6/m548 t001): "You can't change the shutdown delay for a service with
	// a persistent disk" (render.com/docs/disks).
	diskShutdownDelayRefusal = "max shutdown delay is not supported for services with a disk"
)

func diskInstancesRefusal(replicas int32) string {
	return fmt.Sprintf("a service with a disk cannot run more than one instance (currently %d)", replicas)
}

// diskShapeRefusal is one reason a service cannot keep the disk it has, by
// the Blueprint field on that side of the rule.
type diskShapeRefusal struct{ field, message string }

// diskShapeRefusals is every rule spec breaks by keeping its disk: the plan,
// the instance count and autoscaling, in that order. Empty for a service with
// no disk or an allowed shape.
func diskShapeRefusals(spec appv1alpha1.AppSpec) []diskShapeRefusal {
	if spec.Disk == nil {
		return nil
	}
	var refusals []diskShapeRefusal
	if !core.PaidPlan(spec.Tier) {
		refusals = append(refusals, diskShapeRefusal{"plan", diskPaidPlanRefusal})
	}
	if spec.Replicas > 1 {
		refusals = append(refusals, diskShapeRefusal{"numInstances", diskInstancesRefusal(spec.Replicas)})
	}
	if spec.Autoscaling != nil && spec.Autoscaling.Enabled {
		refusals = append(refusals, diskShapeRefusal{"scaling", diskWithAutoscalingRefusal})
	}
	return refusals
}

// diskServiceRefusal is why a's type, plan, instance count or autoscaling
// keeps a disk off it: the refusal every surface words alike, and the
// precondition the add_disk row gives for it. "" and nil when a may have one.
func diskServiceRefusal(a *appv1alpha1.App) (precondition string, err error) {
	serviceType := a.Spec.Type
	if serviceType == "" {
		serviceType = appv1alpha1.TypeWebService
	}
	switch serviceType {
	case appv1alpha1.TypeWebService, appv1alpha1.TypePrivateService, appv1alpha1.TypeBackgroundWorker:
	default:
		return core.PrecondUnavailable, fmt.Errorf("%w: a %s cannot have a disk; disks are supported on web services, private services and background workers",
			core.ErrBadRequest, serviceType)
	}
	if !core.PaidPlan(a.Spec.Tier) {
		return core.PrecondPaidPlanRequired, fmt.Errorf("%w: %s", core.ErrBadRequest, diskPaidPlanRefusal)
	}
	if running := a.RunningTier(); running != a.Spec.Tier && !core.PaidPlan(running) {
		return core.PrecondPaidPlanRequired, fmt.Errorf("%w: %s; deploy the saved %s plan first",
			core.ErrBadRequest, diskPaidPlanRefusal, planLabel(a.Spec.Tier))
	}
	if a.Spec.Replicas > 1 {
		return core.PrecondMultipleInstances, fmt.Errorf("%w: %s", core.ErrBadRequest, diskInstancesRefusal(a.Spec.Replicas))
	}
	if a.Spec.Autoscaling != nil && a.Spec.Autoscaling.Enabled {
		return core.PrecondAutoscalingEnabled, fmt.Errorf("%w: %s; turn autoscaling off first", core.ErrBadRequest, diskWithAutoscalingRefusal)
	}
	return "", nil
}

// diskSlotRefusal is why a has no room for a new disk, as diskServiceRefusal
// answers: no control-plane row to hang it on, or the one disk it may have.
func diskSlotRefusal(a *appv1alpha1.App) (precondition string, err error) {
	switch {
	case managedAppID(a) == "":
		return core.PrecondUnavailable, fmt.Errorf("%w: this service is not managed by the control plane", core.ErrBadRequest)
	case a.Spec.Disk != nil:
		return core.PrecondDiskAttached, core.NewConflictError("DISK_LIMIT",
			"this service already has a disk; a service can have at most one", nil)
	}
	return "", nil
}

// addDiskPrecondition is what AddDisk refuses a for before it reads the
// request's own values, in AddDisk's order.
func (s *Service) addDiskPrecondition(ctx context.Context, a *appv1alpha1.App) string {
	if precondition, err := diskServiceRefusal(a); err != nil {
		return precondition
	}
	if precondition, err := diskSlotRefusal(a); err != nil {
		return precondition
	}
	return core.BillingPrecondition(s.RequirePlanBilling(ctx, a.Labels[core.LabelTenant], a.Spec.Tier))
}

// validateDisk applies the eligibility rules the CRD enforces in CEL, so every
// surface refuses the same disk for the same stated reason instead of leaving
// it to the API server's less legible message. sizeGB is the size asked for or
// the surface's default, never 0 for "none named". currentGB is the size of the
// disk the request re-declares, 0 for a new one (validateDiskSize).
func validateDisk(a *appv1alpha1.App, name, mountPath string, sizeGB, currentGB int32) (string, string, int32, error) {
	name, mountPath = strings.TrimSpace(name), strings.TrimSpace(mountPath)
	if _, err := diskServiceRefusal(a); err != nil {
		return "", "", 0, err
	}
	if err := validateDiskName(name); err != nil {
		return "", "", 0, err
	}
	if err := validateDiskMountPath(mountPath); err != nil {
		return "", "", 0, err
	}
	if err := validateDiskSize(sizeGB, currentGB); err != nil {
		return "", "", 0, err
	}
	return name, mountPath, sizeGB, nil
}

func hasControlChar(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return r < 0x20 || r == 0x7f }) >= 0
}

func validateDiskName(name string) error {
	if name == "" || len(name) > 63 {
		return fmt.Errorf("%w: disk name must be 1-63 characters", core.ErrBadRequest)
	}
	if hasControlChar(name) {
		return fmt.Errorf("%w: disk name must not contain control characters", core.ErrBadRequest)
	}
	return nil
}

// The refusals of a disk that Render's service create has words of its own for
// (createServiceRequest.diskRefusal).
var (
	errDiskMountPathRelative = fmt.Errorf("%w: mountPath must be an absolute path", core.ErrBadRequest)
	errDiskTooSmall          = fmt.Errorf("%w: sizeGB must be at least %d", core.ErrBadRequest, diskMinSizeGB)
)

func validateDiskMountPath(p string) error {
	switch {
	case p == "":
		return fmt.Errorf("%w: mountPath is required", core.ErrBadRequest)
	case !strings.HasPrefix(p, "/"):
		return errDiskMountPathRelative
	case len(p) > 255:
		return fmt.Errorf("%w: mountPath must be at most 255 characters", core.ErrBadRequest)
	case strings.HasSuffix(p, "/"):
		return fmt.Errorf("%w: mountPath must not be the root directory or end with a slash", core.ErrBadRequest)
	case hasControlChar(p) || strings.Contains(p, ":"):
		return fmt.Errorf("%w: mountPath must not contain ':' or control characters", core.ErrBadRequest)
	}
	cleaned := path.Clean(p)
	switch {
	case cleaned == "/":
		return fmt.Errorf("%w: mountPath must not be the root directory or end with a slash", core.ErrBadRequest)
	case slices.Contains(diskReservedMountPaths, cleaned):
		return fmt.Errorf("%w: mountPath %q is reserved by the platform; mount a subdirectory of it instead",
			core.ErrBadRequest, cleaned)
	case cleaned != p:
		return fmt.Errorf("%w: mountPath must be a canonical path without '//', '.', or '..' segments", core.ErrBadRequest)
	}
	return nil
}

// validateDiskSize bounds a requested size. currentGB is the size the disk
// already has (0 for a new one): a disk support raised above the 1 TB cap
// keeps its size when a request repeats it, and only growing past the cap is
// refused, in the words of Render's own refusal.
func validateDiskSize(sizeGB, currentGB int32) error {
	if sizeGB < diskMinSizeGB {
		return errDiskTooSmall
	}
	if sizeGB > diskMaxSizeGB && sizeGB > currentGB {
		return fmt.Errorf("%w: disk size cannot exceed 1TB (%dGB)", core.ErrBadRequest, diskMaxSizeGB)
	}
	return nil
}

// --- REST (Render's /v1/disks shapes) ---

// registerDiskRoutes mounts Render's disk surface. The path parameter is
// {diskId}, matching the pinned Render OpenAPI contract, so a Render client's
// generated code routes here unchanged.
func (s *Service) registerDiskRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/disks", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		q := r.URL.Query()
		// Render documents serviceId as an ARRAY, plus diskId, name, and two
		// time windows. Every one of them passes the OpenAPI gate because the
		// pinned spec declares it — so a filter this handler does not implement
		// is not refused, it is silently ignored, and the caller gets an
		// unfiltered list back believing it was filtered. A wrong answer
		// delivered confidently is worse than a refusal, which is why these are
		// implemented rather than rejected (w1/m88/t003).
		//
		// Same filter family, same helpers, same order as the Key Value list
		// (internal/keyvalue/rest.go) — one pattern for the estate, not two.
		serviceIDs := core.QueryList(q, "serviceId")
		diskIDs := core.QueryList(q, "diskId")
		names := core.QueryList(q, "name")

		// serviceId stays in the verb rather than becoming a post-hoc predicate:
		// it is an authorization boundary — ListDisks resolves the App and
		// checks the caller may view it. Render types it as an array, so
		// several are unioned by asking the verb once per service and merging.
		// Each element is therefore authorized on its own, and naming more
		// services can only ever narrow to what the caller may already read —
		// never widen it, which is what a fall-back to a workspace-wide list
		// would risk.
		//
		// Without a serviceId the list spans the named workspaces, each
		// authorized by its own list, or every workspace the caller belongs
		// to, as Render's lists do (w8/m149 — it used to ignore ownerId and
		// answer from the default workspace). With one, ownerId narrows the
		// services' disks to the named workspaces below. Either way the time
		// windows are judged first, and then the owners it cannot find, a
		// workspace the caller is not in and one that exists nowhere alike,
		// are 404 `not found: owners <ids>`, before a service is read (read
		// live 2026-12-25, w6/421).
		created, err := core.QueryOrderedTimeWindow(q, "createdBefore", "createdAfter")
		if err != nil {
			return nil, err
		}
		updated, err := core.QueryOrderedTimeWindow(q, "updatedBefore", "updatedAfter")
		if err != nil {
			return nil, err
		}
		owners := core.QueryList(q, "ownerId")
		var disks []DiskView
		if len(serviceIDs) == 0 {
			if disks, err = core.ListForCaller(r.Context(), s.Base, core.OwnersNotFound, core.ListedValues(q, "ownerId"), s.workspaceDisks); err != nil {
				return nil, err
			}
		} else {
			if _, _, err := core.FindOwners(r.Context(), core.OwnersNotFound, core.ListedValues(q, "ownerId"), func(ctx context.Context, owner string) error {
				_, err := s.workspaceDisks(ctx, owner)
				return err
			}); err != nil {
				return nil, err
			}
			seen := make(map[string]struct{}, len(serviceIDs))
			for _, id := range serviceIDs {
				found, err := s.filterDisks(r.Context(), id)
				if err != nil {
					return nil, err
				}
				for _, d := range found {
					// A repeated serviceId must not duplicate rows.
					if _, dup := seen[d.ID]; dup {
						continue
					}
					seen[d.ID] = struct{}{}
					disks = append(disks, d)
				}
			}
		}
		disks = core.Filter(disks, func(d DiskView) bool {
			return (len(owners) == 0 || slices.Contains(owners, d.tenantID)) &&
				(len(diskIDs) == 0 || slices.Contains(diskIDs, d.ID)) &&
				(len(names) == 0 || slices.Contains(names, d.Name)) &&
				created.ContainsTime(d.CreatedAt) && updated.ContainsTime(d.UpdatedAt)
		})

		after, limit := core.ZeroEveryRow.PageParams(q)
		disks = core.StablePage(disks, after, limit, true,
			func(d DiskView) string { return d.ID })
		return toDiskList(disks), nil
	}))
	mux.HandleFunc("POST /v1/disks", core.HandleJSON(http.StatusCreated, func(r *http.Request) (any, error) {
		req, err := core.DecodeBody[addDiskRequest](r)
		if err != nil {
			return nil, err
		}
		return s.AddDisk(r.Context(), req.ServiceID, req.Name, req.MountPath, req.SizeGB)
	}))
	mux.HandleFunc("GET /v1/disks/{diskId}", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		return s.GetDisk(r.Context(), r.PathValue("diskId"))
	}))
	mux.HandleFunc("PATCH /v1/disks/{diskId}", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		req, err := core.DecodeBody[updateDiskRequest](r)
		if err != nil {
			return nil, err
		}
		return s.UpdateDisk(r.Context(), r.PathValue("diskId"), req.Name, req.MountPath, req.SizeGB)
	}))
	mux.HandleFunc("DELETE /v1/disks/{diskId}", core.HandleNoBody(http.StatusNoContent, func(r *http.Request) error {
		_, err := s.DeleteDisk(r.Context(), r.PathValue("diskId"))
		return err
	}))
}

// addDiskRequest is Render's add-disk body, which requires sizeGB: a size left
// out has no default here and is refused like a 0.
type addDiskRequest struct {
	ServiceID string `json:"serviceId"`
	Name      string `json:"name"`
	MountPath string `json:"mountPath"`
	SizeGB    int32  `json:"sizeGB"`
}

// updateDiskRequest uses pointers so an omitted field is distinguishable from
// an explicit zero — PATCH must leave what it does not name alone.
type updateDiskRequest struct {
	Name      *string `json:"name"`
	MountPath *string `json:"mountPath"`
	SizeGB    *int32  `json:"sizeGB"`
}

// toDiskList wraps disks in Render's cursor-paginated list envelope.
func toDiskList(disks []DiskView) []map[string]any {
	out := make([]map[string]any, 0, len(disks))
	for _, d := range disks {
		out = append(out, map[string]any{"disk": d, "cursor": d.ID})
	}
	return out
}

// ServiceDiskView is the disk as it appears ON A SERVICE. It carries no id:
// the service view is projected from the App CR, which knows the disk's shape
// but not the control-plane row's identity — /v1/disks is where ids live.
type ServiceDiskView struct {
	Name      string `json:"name"`
	MountPath string `json:"mountPath"`
	SizeGB    int32  `json:"sizeGB"`
}

func serviceDiskView(d *appv1alpha1.DiskSpec) *ServiceDiskView {
	if d == nil {
		return nil
	}
	return &ServiceDiskView{Name: d.Name, MountPath: d.MountPath, SizeGB: d.SizeGB}
}

// --- GraphQL ---

// diskGQLType is the /v1/disks object (with its own id); serviceDiskGQLType is
// the shape hanging off a service, which has none. Two types rather than one
// optional-id type, so a client cannot ask for an id the service view can
// never supply.
var diskGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "Disk",
	Fields: graphql.Fields{
		"id":        gqlutil.StrField(func(d DiskView) any { return d.ID }),
		"name":      gqlutil.StrField(func(d DiskView) any { return d.Name }),
		"mountPath": gqlutil.StrField(func(d DiskView) any { return d.MountPath }),
		"sizeGB":    gqlutil.IntField(func(d DiskView) any { return d.SizeGB }),
		"serviceId": gqlutil.StrField(func(d DiskView) any { return d.ServiceID }),
		"createdAt": gqlutil.TimeField(func(d DiskView) any { return d.CreatedAt }),
		"updatedAt": gqlutil.TimeField(func(d DiskView) any { return d.UpdatedAt }),
		// The deploy the mutation opened, as on Service: null on a read, and
		// for a write that deployed nothing.
		"latestDeployId": gqlutil.OptionalStrField(func(d DiskView) any { return d.latestDeployID }),
		// Whether that deploy waits for the one in progress, as on Service.
		"latestDeployWaits": gqlutil.BoolField(func(d DiskView) any { return d.latestDeployWaits }),
	},
})

var serviceDiskGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "ServiceDisk",
	Fields: graphql.Fields{
		"name":      gqlutil.StrField(func(d ServiceDiskView) any { return d.Name }),
		"mountPath": gqlutil.StrField(func(d ServiceDiskView) any { return d.MountPath }),
		"sizeGB":    gqlutil.IntField(func(d ServiceDiskView) any { return d.SizeGB }),
	},
})

// serviceDiskInputType is createService's disk: Render's create-time
// serviceDisk, where name and mountPath are required and sizeGB defaults
// (w4/m652), to the 10 GB Render's create form starts at.
var serviceDiskInputType = graphql.NewInputObject(graphql.InputObjectConfig{
	Name: "ServiceDiskInput",
	Fields: graphql.InputObjectConfigFieldMap{
		"name":      &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String)},
		"mountPath": &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String)},
		"sizeGB":    &graphql.InputObjectFieldConfig{Type: graphql.Int},
	},
})

// gqlServiceDiskInput reads createService's disk argument; nil when it is
// absent, so the create declares no disk.
func gqlServiceDiskInput(args map[string]any, key string) *ServiceDiskView {
	d, ok := args[key].(map[string]any)
	if !ok {
		return nil
	}
	return &ServiceDiskView{Name: gqlutil.Str(d, "name"), MountPath: gqlutil.Str(d, "mountPath"), SizeGB: gqlDiskSizeGB(d)}
}

// gqlDiskSizeGB reads a new disk's optional sizeGB argument.
func gqlDiskSizeGB(args map[string]any) int32 {
	return int32(ptr.Deref(gqlutil.IntPtr(args, "sizeGB"), diskDefaultSizeGB))
}

// diskGQLFields are merged into the root query/mutation by graphql.go.
func (s *Service) diskGQLQueryFields() graphql.Fields {
	return graphql.Fields{
		"disks": &graphql.Field{
			Type: graphql.NewList(diskGQLType),
			Args: gqlutil.ListFilterArgs(gqlutil.PageArgs(graphql.FieldConfigArgument{
				"serviceId": &graphql.ArgumentConfig{Type: graphql.String},
				"diskId":    gqlutil.Arg(graphql.NewList(graphql.NewNonNull(graphql.String))),
			})),
			Resolve: func(p graphql.ResolveParams) (any, error) {
				serviceID, _ := p.Args["serviceId"].(string)
				disks, err := s.filterDisks(p.Context, serviceID)
				if err != nil {
					return nil, err
				}
				// REST's list-disks filters (diskId, name, created*, updated*)
				// and page, on the rows the caller may read (w2/117).
				f, err := gqlutil.OrderedListFilterOf(p.Args, core.SchemaDecodedTimes)
				if err != nil {
					return nil, err
				}
				diskIDs := gqlutil.StringList(p.Args["diskId"])
				disks = core.Filter(disks, func(d DiskView) bool {
					return (len(diskIDs) == 0 || slices.Contains(diskIDs, d.ID)) && f.Keep(d.Name, d.CreatedAt, d.UpdatedAt)
				})
				return gqlutil.PageByID(p, core.ZeroEveryRow, disks, func(d DiskView) string { return d.ID }, ids.Disk)
			},
		},
		"disk": &graphql.Field{
			Type: diskGQLType,
			Args: graphql.FieldConfigArgument{"id": gqlutil.ReqArg(graphql.String)},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.GetDisk(p.Context, p.Args["id"].(string))
			},
		},
	}
}

func (s *Service) diskGQLMutationFields() graphql.Fields {
	return graphql.Fields{
		"addDisk": &graphql.Field{
			Type: diskGQLType,
			Args: graphql.FieldConfigArgument{
				"serviceId": gqlutil.ReqArg(graphql.String),
				"name":      gqlutil.ReqArg(graphql.String),
				"mountPath": gqlutil.ReqArg(graphql.String),
				"sizeGB":    &graphql.ArgumentConfig{Type: graphql.Int},
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.AddDisk(p.Context, p.Args["serviceId"].(string),
					p.Args["name"].(string), p.Args["mountPath"].(string), gqlDiskSizeGB(p.Args))
			},
		},
		"updateDisk": &graphql.Field{
			Type: diskGQLType,
			Args: graphql.FieldConfigArgument{
				"id":        gqlutil.ReqArg(graphql.String),
				"name":      &graphql.ArgumentConfig{Type: graphql.String},
				"mountPath": &graphql.ArgumentConfig{Type: graphql.String},
				"sizeGB":    &graphql.ArgumentConfig{Type: graphql.Int},
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				var name, mountPath *string
				var sizeGB *int32
				if v, ok := p.Args["name"].(string); ok {
					name = &v
				}
				if v, ok := p.Args["mountPath"].(string); ok {
					mountPath = &v
				}
				if v, ok := p.Args["sizeGB"].(int); ok {
					size := int32(v)
					sizeGB = &size
				}
				return s.UpdateDisk(p.Context, p.Args["id"].(string), name, mountPath, sizeGB)
			},
		},
		"removeDisk": gqlutil.IDVerb(diskGQLType, s.DeleteDisk),
		// removeDisk with a Boolean answer, which cannot name the deploy. Kept
		// for the dashboards and clients that already call it.
		"deleteDisk": &graphql.Field{
			Type:              graphql.Boolean,
			DeprecationReason: "Use removeDisk, which answers the disk and the deploy its removal opened.",
			Args:              graphql.FieldConfigArgument{"id": gqlutil.ReqArg(graphql.String)},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				if _, err := s.DeleteDisk(p.Context, p.Args["id"].(string)); err != nil {
					return nil, err
				}
				return true, nil
			},
		},
	}
}

// --- MCP ---

// The MCP SDK requires an object output schema, so list and delete results are
// wrapped rather than returning a bare array or string.
type listDisksResult struct {
	Disks []DiskView `json:"disks"`
}

type deleteDiskResult struct {
	Deleted bool `json:"deleted"`
}

type listDisksArgs struct {
	ServiceID string `json:"serviceId,omitempty" jsonschema:"filter to one service's disk"`
}

type diskIDArgs struct {
	DiskID string `json:"diskId" jsonschema:"the disk id (dsk-...)"`
}

type addDiskArgs struct {
	ServiceID string `json:"serviceId" jsonschema:"the service to attach the disk to"`
	Name      string `json:"name" jsonschema:"a label for the disk"`
	MountPath string `json:"mountPath" jsonschema:"absolute path the disk is mounted at"`
	SizeGB    *int32 `json:"sizeGB,omitempty" jsonschema:"size in GB, at least 1 (default 10, grow-only afterwards)"`
}

type updateDiskArgs struct {
	DiskID    string  `json:"diskId" jsonschema:"the disk id (dsk-...)"`
	Name      *string `json:"name,omitempty" jsonschema:"new label"`
	MountPath *string `json:"mountPath,omitempty" jsonschema:"new absolute mount path"`
	SizeGB    *int32  `json:"sizeGB,omitempty" jsonschema:"new size in GB; must be larger than the current size"`
}

func (s *Service) registerDiskTools(srv *mcp.Server) {
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "list_disks",
		Title:       "List disks",
		Description: "List persistent disks in the workspace, optionally filtered to one service. Returns each disk's id, name, serviceId, mountPath and sizeGB.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listDisksArgs) (*mcp.CallToolResult, listDisksResult, error) {
		disks, err := s.ListDisks(ctx, in.ServiceID)
		if err != nil {
			return nil, listDisksResult{}, err
		}
		return nil, listDisksResult{Disks: disks}, nil
	})
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "get_disk",
		Title:       "Get disk",
		Description: "Get one persistent disk by id.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in diskIDArgs) (*mcp.CallToolResult, DiskView, error) {
		return diskResult(s.GetDisk(ctx, in.DiskID))
	})
	mcputil.AddTool(srv, &mcp.Tool{
		Name:  "add_disk",
		Title: "Add disk",
		Description: "Attach a persistent disk to a paid web service, private service, or background worker. " +
			"The service is redeployed, loses zero-downtime deploys, and can no longer run more than one instance. " +
			"A custom maxShutdownDelaySeconds returns to the default 30, which a service with a disk keeps, as on Render.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in addDiskArgs) (*mcp.CallToolResult, DiskView, error) {
		return diskResult(s.AddDisk(ctx, in.ServiceID, in.Name, in.MountPath, ptr.Deref(in.SizeGB, diskDefaultSizeGB)))
	})
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "update_disk",
		Title:       "Update disk",
		Description: "Rename a disk, change its mount path, or GROW it. A disk can never be shrunk.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in updateDiskArgs) (*mcp.CallToolResult, DiskView, error) {
		return diskResult(s.UpdateDisk(ctx, in.DiskID, in.Name, in.MountPath, in.SizeGB))
	})
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "delete_disk",
		Title:       "Delete disk",
		Description: "Detach and permanently destroy a persistent disk. All data on it is lost immediately.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in diskIDArgs) (*mcp.CallToolResult, deleteDiskResult, error) {
		if _, err := s.DeleteDisk(ctx, in.DiskID); err != nil {
			return nil, deleteDiskResult{}, err
		}
		return nil, deleteDiskResult{Deleted: true}, nil
	})
}

// diskResult is renderServiceResult's twin for the disk verbs.
func diskResult(d DiskView, err error) (*mcp.CallToolResult, DiskView, error) {
	if err != nil {
		return nil, DiskView{}, err
	}
	return nil, d, nil
}

// blueprintDisk converts render.yaml's `disk` block into the neutral view the
// create path takes, applying Render's documented default of 10 GB. An existing
// disk does not take that default (blueprintOmitsDiskSize).
func blueprintDisk(d *bexDisk) *ServiceDiskView {
	if d == nil {
		return nil
	}
	return &ServiceDiskView{
		Name:      strings.TrimSpace(d.Name),
		MountPath: strings.TrimSpace(d.MountPath),
		SizeGB:    ptr.Deref(d.SizeGB, diskDefaultSizeGB),
	}
}

// validateCreateDisk applies the same eligibility rules AddDisk does, at create
// time. It exists because a Blueprint declares a disk inline with its service:
// there is no moment when the service exists without one, so the rules have to
// be enforced on the way in rather than on a later attach.
//
// The messages deliberately match AddDisk's, so a `render.yaml` refused here
// reads the same as the equivalent API call refused there.
//
// autoscaling says the same request also declares a scaling block. AddDisk's
// sentence for that tells the caller to turn autoscaling off first, which fits
// a service that already scales; here the two arrive together, so the sentence
// stops at the rule. Without this check the App's admission rule answered, in
// the cluster's words (w8/279).
//
// currentGB is the size of the disk the service already has when a Blueprint
// sync re-declares it (0 for a new service), so a disk already above the 1 TB
// cap stays accepted at its own size.
func validateCreateDisk(svcType, tier string, replicas int32, autoscaling bool, disk *ServiceDiskView, currentGB int32) (*appv1alpha1.DiskSpec, error) {
	if disk == nil {
		return nil, nil
	}
	probe := &appv1alpha1.App{Spec: appv1alpha1.AppSpec{Type: svcType, Tier: tier, Replicas: replicas}}
	name, mountPath, sizeGB, err := validateDisk(probe, disk.Name, disk.MountPath, disk.SizeGB, currentGB)
	if err != nil {
		return nil, err
	}
	if autoscaling {
		return nil, fmt.Errorf("%w: %s", core.ErrBadRequest, diskWithAutoscalingRefusal)
	}
	return &appv1alpha1.DiskSpec{Name: name, MountPath: mountPath, SizeGB: sizeGB}, nil
}

// blueprintDiskSizeGB is the provisioned size a declared disk contributes to a
// Blueprint's estimated monthly cost; 0 when the service declares none.
func blueprintDiskSizeGB(disk *ServiceDiskView) int32 {
	if disk == nil {
		return 0
	}
	return disk.SizeGB
}
