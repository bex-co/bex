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
	"cmp"
	"context"
	"log"
	"strings"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rollout"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// ServicePatch is the neutral, presence-aware value behind the two
// patch-shaped service surfaces — REST's PATCH /v1/services/{id}
// (rest.go patchService) and MCP's update_service (mcp.go applyServicePatch).
// Each adapter reduces to a wire→ServicePatch fill; ApplyServicePatch below
// holds the ONE ordered op table both share, so a new PATCH-able setting can
// no longer land on one surface and silently miss the other (w1/m78 — the
// "must stay identical" contract three comments used to assert is now
// structural).
//
// Every field follows the patch-pointer convention: nil (or false, for the
// one flag) means "not supplied — leave unchanged"; a present pointer writes
// exactly its value, including the empty value, which is how a caller clears
// a field.
//
// Two settings are deliberately single-surface — routing that matches Render,
// not accidental drift (w1/073):
//
//   - ImageOwnerID — REST-only because it validates Render's nested image
//     owner object; MCP's request-scoped workspace already supplies the owner.
//   - NotificationsToSend, PreviewNotificationsEnabled, Autoscaling —
//     MCP-only convenience folds; REST keeps Render's dedicated routes
//     (PATCH …/notification-settings/overrides/services/{id}, which applies
//     the two notification fields through this same table, and PUT
//     …/autoscaling).
//
// MaintenanceBeforeFreeDowngrade is armed on BOTH fills: a simultaneous
// disable-maintenance + free downgrade must apply maintenance first, or
// SetPlan refuses the paid-feature validation. The flag is not a surface
// difference; it only exists so the table row has a field to own.
type ServicePatch struct {
	DisplayName *string
	// DisplayNameKey is the name DisplayName was sent under where that is not
	// displayName: Render's REST PATCH calls it name. A refusal repeats it.
	DisplayNameKey string
	// CacheProfile is Render's serviceDetails.cache.profile (w5/m151).
	CacheProfile *string
	// CacheProfileKey is DisplayNameKey for CacheProfile: cache.profile on REST,
	// "" where the write calls it cacheProfile.
	CacheProfileKey string
	// Runtime is Render's serviceDetails.runtime (w5/m152).
	Runtime *string
	// ImageOwnerID is REST-only; Repo/Image/Branch are shared with MCP.
	Repo                 *string
	Image                *string
	ImageOwnerID         *string
	Branch               *string
	RegistryCredentialID *string
	// MaintenanceBeforeFreeDowngrade arms the reorder rule: a simultaneous
	// "disable maintenance + downgrade to free" applies the maintenance
	// write BEFORE the plan write. The rule's CONDITION lives in the op
	// table (maintenanceBeforePlan); both REST and MCP fills set this true
	// (w1/073) so a multi-field update_service cannot hit SetPlan's
	// paid-feature refusal.
	MaintenanceBeforeFreeDowngrade bool
	// PreDeployBeforeFreeDowngrade arms the same reorder for the pre-deploy
	// command (w8/m131): a simultaneous "clear the command + downgrade to
	// free" applies the clear BEFORE the plan write, so the clear is recorded
	// once, by the row that asked for it, and SetPlan finds nothing left to
	// clear (w4/762). Both fills set it true.
	PreDeployBeforeFreeDowngrade bool
	MaintenanceMode              *MaintenanceModeView
	Plan                         *string
	IdleTTLSeconds               *int32
	MaxShutdownDelaySeconds      *int32
	RootDir                      *string
	BuildFilter                  *BuildFilterView
	AutoDeploy                   *bool
	AutoDeployChecksPass         *bool
	Schedule                     *string
	Command                      *string
	HealthCheckPath              *string
	PreDeployCommand             *string
	PublishPath                  *string
	BuildCommand                 *string
	StartCommand                 *string
	// StartCommandKey is the REST envSpecificDetails key StartCommand
	// arrived under, startCommandKeyNative or startCommandKeyDocker; "" on a
	// surface with one flat start command (MCP, GraphQL). The commands row
	// refuses the key the service's build does not read (w33/026).
	StartCommandKey string
	DockerfilePath  *string
	// DockerContext is Render's dockerDetailsPATCH.dockerContext, relative to
	// rootDir (w8/m128).
	DockerContext *string
	// Port accepts only the port the service has, or 0 to clear a stored one;
	// PORT sets it (portChange, w1/m1203).
	Port         *int32
	NotifyOnFail *string
	// NotificationsToSend and PreviewNotificationsEnabled: MCP-only on the
	// service patch (divergence — see type comment).
	NotificationsToSend         *string
	PreviewNotificationsEnabled *string
	RenderSubdomainPolicy       *string
	// IPAllowList: nil = not provided (leave unchanged); non-nil = replace,
	// including the empty list (clear).
	IPAllowList *[]core.IPAllowListEntry
	// Autoscaling: MCP-only today (divergence — see type comment).
	Autoscaling *SetAutoscalingRequest
}

// maintenanceBeforePlan reports whether the maintenance write must run BEFORE
// the plan write: a simultaneous downgrade to free must turn maintenance off
// and clear its custom page URL first (freePlanMaintenanceError); every other
// combination applies the plan first so validation sees the final plan, which
// refuses a write that keeps a URL on Free (w5/m931). Both REST and MCP fills
// arm MaintenanceBeforeFreeDowngrade (w1/073); the flag is how the table row
// is owned, not a per-surface switch.
func (p ServicePatch) maintenanceBeforePlan() bool {
	return p.MaintenanceBeforeFreeDowngrade &&
		p.MaintenanceMode != nil && !p.MaintenanceMode.Enabled && strings.TrimSpace(p.MaintenanceMode.URI) == "" &&
		p.Plan != nil && *p.Plan == "free"
}

// preDeployBeforePlan reports whether the pre-deploy write must run BEFORE
// the plan write: a simultaneous downgrade to free clears the command first,
// so SetPlan's own clear (planClearsPreDeploy) does not record it a second
// time. Every other combination applies the plan first so the command
// validates against the final plan.
func (p ServicePatch) preDeployBeforePlan() bool {
	return p.PreDeployBeforeFreeDowngrade &&
		p.PreDeployCommand != nil && strings.TrimSpace(*p.PreDeployCommand) == "" &&
		p.Plan != nil && *p.Plan == "free"
}

// checkPreDeployRow is shared by the two pre-deploy rows — the armed
// before-plan position and the normal one. Exactly one of them ever queues.
func checkPreDeployRow(ctx context.Context, s *Service, probe *appv1alpha1.App, p ServicePatch) error {
	if err := s.checkPreDeployCommand(ctx, probe, *p.PreDeployCommand); err != nil {
		return err
	}
	probe.Spec.PreDeployCommand = commandText(*p.PreDeployCommand)
	return nil
}

func applyPreDeployRow(ctx context.Context, s *Service, id string, p ServicePatch) (AppView, error) {
	return s.SetPreDeployCommand(ctx, id, *p.PreDeployCommand)
}

// servicePatchOp is one row of the ordered service-patch table: the
// ServicePatch fields the row owns (bookkeeping for the completeness guard —
// every ServicePatch field must be owned by exactly one row, so a field added
// to the type cannot be forgotten in the table), the presence test that
// queues it, the read-only preflight that decides whether its verb would be
// refused, and the Service verb it runs. Every row is a service setting, so
// every verb authorizes can_create (a Developer and up): Render's Contributor
// cannot modify service configuration (render.com/docs/team-members, read
// 2026-11-23; w9/m619), and the preflight asks that once for the whole patch.
type servicePatchOp struct {
	fields  []string
	present func(p ServicePatch) bool
	// check runs the row's post-authorization validation and policy guards
	// against probe — a scratch App carrying the state this row will actually
	// see, i.e. the current App with every EARLIER row's spec change already
	// folded in. It must not write; instead it folds its own spec change into
	// probe, exactly as its verb would make it, so the rows after it validate
	// against the proposed combined state (a free downgrade sees the
	// maintenance flip queued ahead of it; a build setting sees the source this
	// same patch is repointing). The finished probe is the whole proposed spec:
	// admission judges it before anything is written, and a dry-run answers
	// with it (w5/m116).
	check func(ctx context.Context, s *Service, probe *appv1alpha1.App, id string, p ServicePatch) error
	// gate is the row's card and billing gate, nil for a row with none. The
	// preflight judges every row's gate only once every present row's check
	// and the finished spec have passed, so a bad field answers its own
	// refusal, never a card or billing refusal it would meet again once that
	// cleared (w22/160). read is the App as fetched, probe the finished one.
	gate  func(ctx context.Context, s *Service, read, probe *appv1alpha1.App) error
	apply func(ctx context.Context, s *Service, id string, p ServicePatch) (AppView, error)
}

// servicePatchTable is THE ordered op table behind PATCH /v1/services/{id}
// and update_service. The order is REST's application order — the order MCP's
// tool always declared canonical — and is pinned by
// TestServicePatchTableOrderIsRESTApplicationOrder; changing it changes what
// a multi-field patch does on BOTH surfaces at once.
var servicePatchTable = []servicePatchOp{
	{
		fields:  []string{"DisplayName", "DisplayNameKey"},
		present: func(p ServicePatch) bool { return p.DisplayName != nil },
		check: func(ctx context.Context, s *Service, probe *appv1alpha1.App, _ string, p ServicePatch) error {
			label, err := checkDisplayName(probe, cmp.Or(p.DisplayNameKey, displayNameField), *p.DisplayName)
			if err != nil {
				return err
			}
			// The store refuses a name another service in the workspace is
			// shown as (w8/m47, w8/367) only as it writes, so the preflight
			// reads that refusal ahead of it, for the same name: the one the
			// service is shown as afterwards, its creation name when it keeps
			// having no label. Probing "" matched every service with no display
			// name, refusing it as "already in use" (w4/359).
			if id := managedAppID(probe); id != "" && s.Store != nil {
				shown := store.ShownServiceName(label, core.AppPublicName(probe))
				taken, err := s.Store.ServiceNameTaken(ctx, probe.Labels[core.LabelTenant], id, shown)
				if err != nil {
					return err
				}
				if taken {
					return errServiceNameInUse(shown)
				}
			}
			probe.Spec.DisplayName = label
			return nil
		},
		apply: func(ctx context.Context, s *Service, id string, p ServicePatch) (AppView, error) {
			return s.SetDisplayName(ctx, id, *p.DisplayName)
		},
	},
	{
		// One combined source write: the registry credential is validated
		// against the proposed image host before either reaches the App.
		// ImageOwnerID rides along with Image and is never a trigger by
		// itself (REST fills it only when the image object is present).
		fields: []string{"Repo", "Image", "ImageOwnerID", "Branch", "RegistryCredentialID"},
		present: func(p ServicePatch) bool {
			return p.Repo != nil || p.Image != nil || p.Branch != nil || p.RegistryCredentialID != nil
		},
		check: func(ctx context.Context, s *Service, probe *appv1alpha1.App, id string, p ServicePatch) error {
			next, changed, err := s.checkSourcePatch(ctx, probe, servicePatchSource(p))
			if err != nil {
				return err
			}
			if !changed {
				return nil
			}
			// The build settings below (root dir, Dockerfile path, build
			// filter) refuse on a service with no repo, so they must see the
			// source this patch is moving them to, not the one it is leaving.
			next.applySourceChange(probe)
			return nil
		},
		apply: func(ctx context.Context, s *Service, id string, p ServicePatch) (AppView, error) {
			return s.SetSourceAndRegistryCredential(ctx, id, servicePatchSource(p))
		},
	},
	{
		// The maintenance-before-plan reorder as DATA: when armed and the
		// patch is a simultaneous free downgrade, the maintenance write
		// runs here, before the plan write, instead of at its late row
		// below. Exactly one of the two maintenance rows ever queues.
		fields:  []string{"MaintenanceBeforeFreeDowngrade"},
		present: ServicePatch.maintenanceBeforePlan,
		check:   checkMaintenanceRow,
		apply: func(ctx context.Context, s *Service, id string, p ServicePatch) (AppView, error) {
			return s.ConfigureMaintenanceMode(ctx, id, *p.MaintenanceMode)
		},
	},
	{
		// The pre-deploy twin of the maintenance reorder above: when armed
		// and the patch clears the command while downgrading to free, the
		// clear runs here, ahead of the plan write.
		fields:  []string{"PreDeployBeforeFreeDowngrade"},
		present: ServicePatch.preDeployBeforePlan,
		check: func(ctx context.Context, s *Service, probe *appv1alpha1.App, _ string, p ServicePatch) error {
			return checkPreDeployRow(ctx, s, probe, p)
		},
		apply: applyPreDeployRow,
	},
	{
		fields:  []string{"Plan"},
		present: func(p ServicePatch) bool { return p.Plan != nil },
		check: func(_ context.Context, _ *Service, probe *appv1alpha1.App, _ string, p ServicePatch) error {
			tier, err := checkPlanPolicy(probe, *p.Plan)
			if err != nil {
				return err
			}
			// SetPlan clears a paid service's pre-deploy command on a move to
			// Free (w4/762): a dry-run answers with it gone, and a command
			// this same patch sets is judged against Free below.
			if planClearsPreDeploy(probe, tier) {
				probe.Spec.PreDeployCommand = ""
			}
			// Maintenance eligibility and autoscaling targets are both
			// tier-dependent, so a later row must see the plan this patch
			// is moving to.
			probe.Spec.Tier = tier
			return nil
		},
		// No later row changes the tier, so the finished probe holds the
		// one this row resolved.
		gate: func(ctx context.Context, s *Service, read, probe *appv1alpha1.App) error {
			return s.requirePlanGates(ctx, read, probe.Spec.Tier)
		},
		apply: func(ctx context.Context, s *Service, id string, p ServicePatch) (AppView, error) {
			return s.SetPlan(ctx, id, *p.Plan)
		},
	},
	{
		fields:  []string{"IdleTTLSeconds"},
		present: func(p ServicePatch) bool { return p.IdleTTLSeconds != nil },
		check: func(_ context.Context, _ *Service, probe *appv1alpha1.App, _ string, p ServicePatch) error {
			if err := checkIdleTTL(*p.IdleTTLSeconds); err != nil {
				return err
			}
			probe.Spec.IdleTTLSeconds = *p.IdleTTLSeconds
			return nil
		},
		apply: func(ctx context.Context, s *Service, id string, p ServicePatch) (AppView, error) {
			return s.SetIdleTTL(ctx, id, *p.IdleTTLSeconds)
		},
	},
	{
		fields:  []string{"MaxShutdownDelaySeconds"},
		present: func(p ServicePatch) bool { return p.MaxShutdownDelaySeconds != nil },
		check: func(_ context.Context, _ *Service, probe *appv1alpha1.App, _ string, p ServicePatch) error {
			hasDisk := probe.Spec.Disk != nil
			if err := validateMaxShutdownDelaySeconds(probe.Spec.Type, hasDisk, p.MaxShutdownDelaySeconds); err != nil {
				return err
			}
			if !hasDisk && effectiveMaxShutdownDelaySeconds(probe.Spec.Type, probe.Spec.MaxShutdownDelaySeconds) == *p.MaxShutdownDelaySeconds {
				return nil
			}
			probe.Spec.MaxShutdownDelaySeconds = storedMaxShutdownDelaySeconds(hasDisk, p.MaxShutdownDelaySeconds)
			return nil
		},
		apply: func(ctx context.Context, s *Service, id string, p ServicePatch) (AppView, error) {
			return s.SetMaxShutdownDelay(ctx, id, *p.MaxShutdownDelaySeconds)
		},
	},
	{
		fields:  []string{"CacheProfile", "CacheProfileKey"},
		present: func(p ServicePatch) bool { return p.CacheProfile != nil },
		check: func(_ context.Context, _ *Service, probe *appv1alpha1.App, _ string, p ServicePatch) error {
			profile, err := checkCacheProfile(probe, cmp.Or(p.CacheProfileKey, cacheProfileField), *p.CacheProfile)
			if err != nil {
				return err
			}
			probe.Spec.CacheProfile = profile
			return nil
		},
		gate: func(ctx context.Context, s *Service, read, probe *appv1alpha1.App) error {
			return s.requireCacheBilling(ctx, read, probe.Spec.CacheProfile)
		},
		apply: func(ctx context.Context, s *Service, id string, p ServicePatch) (AppView, error) {
			return s.SetCacheProfile(ctx, id, *p.CacheProfile)
		},
	},
	{
		fields:  []string{"RootDir"},
		present: func(p ServicePatch) bool { return p.RootDir != nil },
		check: func(ctx context.Context, s *Service, probe *appv1alpha1.App, id string, p ServicePatch) error {
			rootDir := store.NormalizeRootDir(*p.RootDir)
			if changed, err := s.checkRootDir(ctx, probe, id, rootDir); err != nil || !changed {
				return err
			}
			probe.Spec.DockerContext = rebaseDockerContext(probe.Spec.RootDir, rootDir, probe.Spec.DockerContext)
			probe.Spec.RootDir = rootDir
			return nil
		},
		apply: func(ctx context.Context, s *Service, id string, p ServicePatch) (AppView, error) {
			return s.SetRootDir(ctx, id, *p.RootDir)
		},
	},
	{
		fields:  []string{"BuildFilter"},
		present: func(p ServicePatch) bool { return p.BuildFilter != nil },
		check: func(_ context.Context, _ *Service, probe *appv1alpha1.App, id string, p ServicePatch) error {
			bf, changed, err := checkBuildFilter(probe, id, p.BuildFilter)
			if err != nil || !changed {
				return err
			}
			probe.Spec.BuildFilter = bf
			return nil
		},
		apply: func(ctx context.Context, s *Service, id string, p ServicePatch) (AppView, error) {
			return s.SetBuildFilter(ctx, id, p.BuildFilter)
		},
	},
	{
		fields:  []string{"AutoDeploy", "AutoDeployChecksPass"},
		present: func(p ServicePatch) bool { return p.AutoDeploy != nil },
		check: func(ctx context.Context, s *Service, probe *appv1alpha1.App, _ string, p ServicePatch) error {
			// The source row runs first, so probe already carries a repo this
			// same PATCH switches to.
			if *p.AutoDeploy && prebuiltImageSource(probe.Spec) {
				return errPrebuiltImageField(autoDeployField(p.AutoDeployChecksPass))
			}
			// The apply's checksPass gate runs here, before any row writes
			// (w34-routine/282).
			trigger, err := s.gatedAutoDeployTrigger(ctx, probe, *p.AutoDeploy, p.AutoDeployChecksPass)
			if err != nil {
				return err
			}
			probe.Spec.AutoDeploy, probe.Spec.AutoDeployTrigger = *p.AutoDeploy, trigger
			return nil
		},
		apply: func(ctx context.Context, s *Service, id string, p ServicePatch) (AppView, error) {
			// Named, not derived: this runs as a package-level function literal, whose
			// name a derived verb would record (w21/093). It is SetAutoDeploy's own.
			a, err := s.AuthorizeAppAs(core.WithDeferredAllowedWriteAudit(ctx), core.AuditVerbSetAutoDeploy, core.RelCanCreate, id)
			if err != nil {
				return AppView{}, err
			}
			return s.setAutoDeployFetched(ctx, a, *p.AutoDeploy, p.AutoDeployChecksPass)
		},
	},
	{
		// Cron schedule/command share one verb: sending only one leaves the
		// other unchanged.
		fields:  []string{"Schedule", "Command"},
		present: func(p ServicePatch) bool { return p.Schedule != nil || p.Command != nil },
		check: func(ctx context.Context, s *Service, probe *appv1alpha1.App, id string, p ServicePatch) error {
			if err := s.checkCronJob(ctx, probe, id, p.Schedule, p.Command); err != nil {
				return err
			}
			if p.Schedule != nil {
				probe.Spec.Schedule = strings.TrimSpace(*p.Schedule)
			}
			if p.Command != nil {
				// Both set a cron's one command, so the later row would drop
				// this one's value (w34-routine/603).
				if p.StartCommand != nil {
					return errBothCommands(cmp.Or(p.StartCommandKey, startCommandKeyNative), "command")
				}
				strat := targetBuildStrategy(probe.Spec, patchTargetRuntime(ctx))
				if p.Runtime != nil && nativeBuild(strat) {
					setStartCommandForStrategy(&probe.Spec, *p.Command, strat)
				} else if commandText(*p.Command) != cronCommand(probe.Spec) {
					setCronCommand(&probe.Spec, *p.Command)
				}
			}
			return nil
		},
		apply: func(ctx context.Context, s *Service, id string, p ServicePatch) (AppView, error) {
			if p.Command != nil && p.Runtime != nil && blueprintNativeRuntime(strings.ToLower(strings.TrimSpace(*p.Runtime))) {
				if p.Schedule != nil {
					if _, err := s.SetCronJob(ctx, id, p.Schedule, nil); err != nil {
						return AppView{}, err
					}
				}
				return s.SetCommands(ctx, id, nil, p.Command)
			}
			return s.SetCronJob(ctx, id, p.Schedule, p.Command)
		},
	},
	{
		fields:  []string{"HealthCheckPath"},
		present: func(p ServicePatch) bool { return p.HealthCheckPath != nil },
		check: func(_ context.Context, _ *Service, probe *appv1alpha1.App, _ string, p ServicePatch) error {
			trimmed, err := checkHealthCheckPath(probe, *p.HealthCheckPath)
			if err != nil {
				return err
			}
			probe.Spec.HealthCheckPath = trimmed
			return nil
		},
		apply: func(ctx context.Context, s *Service, id string, p ServicePatch) (AppView, error) {
			return s.SetHealthCheckPath(ctx, id, *p.HealthCheckPath)
		},
	},
	{
		fields:  []string{"PreDeployCommand"},
		present: func(p ServicePatch) bool { return p.PreDeployCommand != nil && !p.preDeployBeforePlan() },
		check: func(ctx context.Context, s *Service, probe *appv1alpha1.App, _ string, p ServicePatch) error {
			return checkPreDeployRow(ctx, s, probe, p)
		},
		apply: applyPreDeployRow,
	},
	{
		fields:  []string{"PublishPath"},
		present: func(p ServicePatch) bool { return p.PublishPath != nil },
		check: func(_ context.Context, _ *Service, probe *appv1alpha1.App, id string, p ServicePatch) error {
			if err := checkPublishPath(probe, id, *p.PublishPath); err != nil {
				return err
			}
			probe.Spec.PublishPath = strings.TrimSpace(*p.PublishPath)
			return nil
		},
		apply: func(ctx context.Context, s *Service, id string, p ServicePatch) (AppView, error) {
			return s.SetPublishPath(ctx, id, *p.PublishPath)
		},
	},
	{
		// One SetCommands call for both: setting only one leaves the other
		// unchanged (nil), which is why the setter pair could fold without
		// either clearing the other.
		fields:  []string{"BuildCommand", "StartCommand", "StartCommandKey"},
		present: func(p ServicePatch) bool { return p.BuildCommand != nil || p.StartCommand != nil },
		check: func(ctx context.Context, s *Service, probe *appv1alpha1.App, _ string, p ServicePatch) error {
			if err := s.checkCommands(ctx, probe, p.BuildCommand, p.StartCommand, p.StartCommandKey); err != nil {
				return err
			}
			strategy := targetBuildStrategy(probe.Spec, patchTargetRuntime(ctx))
			if p.BuildCommand != nil && !imageBuildCommandEcho(probe.Spec, p.BuildCommand) {
				setBuildCommand(&probe.Spec, *p.BuildCommand)
			}
			if p.StartCommand != nil {
				if !(probe.Spec.Type == appv1alpha1.TypeCronJob && !nativeBuild(strategy) && commandText(*p.StartCommand) == cronCommand(probe.Spec)) {
					setStartCommandForStrategy(&probe.Spec, *p.StartCommand, strategy)
				}
			}
			return nil
		},
		apply: func(ctx context.Context, s *Service, id string, p ServicePatch) (AppView, error) {
			return s.SetCommands(ctx, id, p.BuildCommand, p.StartCommand)
		},
	},
	{
		// After the commands, so a PATCH moving docker to a native runtime
		// can carry the build and start commands that runtime needs.
		fields:  []string{"Runtime"},
		present: func(p ServicePatch) bool { return p.Runtime != nil },
		check: func(ctx context.Context, _ *Service, probe *appv1alpha1.App, _ string, p ServicePatch) error {
			runtime, builder, err := checkRuntime(probe, *p.Runtime)
			if err != nil {
				return err
			}
			if isNoopRuntimeChange(probe.Spec, runtime, builder) {
				return nil
			}
			applyRuntimeChange(&probe.Spec, runtime, builder, !patchHasExplicitStart(ctx))
			return nil
		},
		apply: func(ctx context.Context, s *Service, id string, p ServicePatch) (AppView, error) {
			return s.setRuntime(ctx, id, *p.Runtime)
		},
	},
	{
		fields:  []string{"DockerfilePath"},
		present: func(p ServicePatch) bool { return p.DockerfilePath != nil },
		check: func(ctx context.Context, s *Service, probe *appv1alpha1.App, id string, p ServicePatch) error {
			path, changed, err := s.checkDockerfilePath(ctx, probe, id, *p.DockerfilePath)
			if err != nil || !changed {
				return err
			}
			probe.Spec.DockerfilePath = path
			return nil
		},
		apply: func(ctx context.Context, s *Service, id string, p ServicePatch) (AppView, error) {
			return s.SetDockerfilePath(ctx, id, *p.DockerfilePath)
		},
	},
	{
		// After RootDir in this table, so a PATCH naming both resolves the
		// context against the new root directory.
		fields:  []string{"DockerContext"},
		present: func(p ServicePatch) bool { return p.DockerContext != nil },
		check: func(ctx context.Context, s *Service, probe *appv1alpha1.App, id string, p ServicePatch) error {
			context, changed, err := s.checkDockerContext(ctx, probe, id, *p.DockerContext)
			if err != nil || !changed {
				return err
			}
			probe.Spec.DockerContext = storedDockerContext(probe.Spec.RootDir, context)
			return nil
		},
		apply: func(ctx context.Context, s *Service, id string, p ServicePatch) (AppView, error) {
			return s.SetDockerContext(ctx, id, *p.DockerContext)
		},
	},
	{
		fields:  []string{"Port"},
		present: func(p ServicePatch) bool { return p.Port != nil },
		check: func(_ context.Context, _ *Service, probe *appv1alpha1.App, _ string, p ServicePatch) error {
			port, mode, _, err := portChange(probe, *p.Port)
			if err != nil {
				return err
			}
			probe.Spec.Port, probe.Spec.PortMode = port, mode
			return nil
		},
		apply: func(ctx context.Context, s *Service, id string, p ServicePatch) (AppView, error) {
			return s.SetPort(ctx, id, *p.Port)
		},
	},
	{
		fields:  []string{"NotifyOnFail"},
		present: func(p ServicePatch) bool { return p.NotifyOnFail != nil },
		check: func(_ context.Context, _ *Service, probe *appv1alpha1.App, _ string, p ServicePatch) error {
			normalized, err := parseNotifyOnFail(*p.NotifyOnFail)
			if err != nil {
				return err
			}
			if appv1alpha1.EffectiveNotificationsToSendFor("", normalized) == probe.Spec.EffectiveNotificationsToSend() {
				return nil
			}
			probe.Spec.NotifyOnFail, probe.Spec.NotificationsToSend = normalized, ""
			return nil
		},
		apply: func(ctx context.Context, s *Service, id string, p ServicePatch) (AppView, error) {
			return s.SetNotifyOnFail(ctx, id, *p.NotifyOnFail)
		},
	},
	{
		fields:  []string{"NotificationsToSend"},
		present: func(p ServicePatch) bool { return p.NotificationsToSend != nil },
		check: func(_ context.Context, _ *Service, probe *appv1alpha1.App, _ string, p ServicePatch) error {
			normalized, err := parseNotificationsToSend(*p.NotificationsToSend)
			if err != nil {
				return err
			}
			if normalized == probe.Spec.EffectiveNotificationsToSend() {
				return nil
			}
			probe.Spec.NotificationsToSend = normalized
			probe.Spec.NotifyOnFail = appv1alpha1.NotifyOnFailForNotificationsToSend(normalized)
			return nil
		},
		apply: func(ctx context.Context, s *Service, id string, p ServicePatch) (AppView, error) {
			return s.SetNotificationsToSend(ctx, id, *p.NotificationsToSend)
		},
	},
	{
		fields:  []string{"PreviewNotificationsEnabled"},
		present: func(p ServicePatch) bool { return p.PreviewNotificationsEnabled != nil },
		check: func(_ context.Context, _ *Service, probe *appv1alpha1.App, _ string, p ServicePatch) error {
			normalized, err := parsePreviewNotificationsEnabled(*p.PreviewNotificationsEnabled)
			if err != nil {
				return err
			}
			probe.Spec.PreviewNotificationsEnabled = normalized
			return nil
		},
		apply: func(ctx context.Context, s *Service, id string, p ServicePatch) (AppView, error) {
			return s.SetPreviewNotificationsEnabled(ctx, id, *p.PreviewNotificationsEnabled)
		},
	},
	{
		fields:  []string{"RenderSubdomainPolicy"},
		present: func(p ServicePatch) bool { return p.RenderSubdomainPolicy != nil },
		check: func(ctx context.Context, s *Service, probe *appv1alpha1.App, _ string, p ServicePatch) error {
			if err := parseSubdomainPolicy(*p.RenderSubdomainPolicy); err != nil {
				return err
			}
			normalized, err := s.checkSubdomainPolicy(ctx, probe, *p.RenderSubdomainPolicy)
			if err != nil {
				return nameSubdomainPolicy(err)
			}
			if effectiveSubdomainPolicy(probe.Spec.SubdomainPolicy) == normalized {
				return nil
			}
			probe.Spec.SubdomainPolicy = normalized
			return nil
		},
		apply: func(ctx context.Context, s *Service, id string, p ServicePatch) (AppView, error) {
			return s.SetSubdomainPolicy(ctx, id, *p.RenderSubdomainPolicy)
		},
	},
	{
		fields:  []string{"IPAllowList"},
		present: func(p ServicePatch) bool { return p.IPAllowList != nil },
		check: func(ctx context.Context, s *Service, probe *appv1alpha1.App, _ string, p ServicePatch) error {
			saved, err := s.stageIPAllowList(ctx, probe, *p.IPAllowList)
			if err != nil {
				return err
			}
			probe.Spec.SetIPAllowListEntries(saved)
			return nil
		},
		apply: func(ctx context.Context, s *Service, id string, p ServicePatch) (AppView, error) {
			return s.SetIPAllowList(ctx, id, *p.IPAllowList)
		},
	},
	{
		// The late (normal) maintenance position — skipped exactly when the
		// armed reorder row above already queued the write.
		fields: []string{"MaintenanceMode"},
		present: func(p ServicePatch) bool {
			return p.MaintenanceMode != nil && !p.maintenanceBeforePlan()
		},
		check: checkMaintenanceRow,
		apply: func(ctx context.Context, s *Service, id string, p ServicePatch) (AppView, error) {
			return s.ConfigureMaintenanceMode(ctx, id, *p.MaintenanceMode)
		},
	},
	{
		// Autoscaling is a subresource with its own view; the patch answers
		// with the service, so re-read it after the write (get_autoscaling
		// still serves the autoscaling view, and disable_autoscaling still
		// turns it off).
		fields:  []string{"Autoscaling"},
		present: func(p ServicePatch) bool { return p.Autoscaling != nil },
		check: func(ctx context.Context, s *Service, probe *appv1alpha1.App, _ string, p ServicePatch) error {
			as, err := s.checkAutoscaling(ctx, probe, *p.Autoscaling)
			probe.Spec.Autoscaling = &as
			return err
		},
		apply: func(ctx context.Context, s *Service, id string, p ServicePatch) (AppView, error) {
			if _, err := s.SetAutoscaling(ctx, id, *p.Autoscaling); err != nil {
				return AppView{}, err
			}
			return s.writtenView(ctx, core.AuditVerbSetAutoscaling, core.RelCanCreate, id)
		},
	},
}

// servicePatchSource is the source quartet (plus its REST-only owner id) the
// source row hands to both its check and its verb, so the preflight validates
// exactly the request the write will make.
func servicePatchSource(p ServicePatch) sourcePatch {
	return sourcePatch{
		Repo:                 p.Repo,
		Image:                p.Image,
		Branch:               p.Branch,
		RegistryCredentialID: p.RegistryCredentialID,
		ImageOwnerID:         p.ImageOwnerID,
	}
}

// checkMaintenanceRow is shared by the two maintenance rows — the armed
// before-plan position and the normal late one. Exactly one of them ever
// queues, so this runs at most once per patch.
func checkMaintenanceRow(ctx context.Context, s *Service, probe *appv1alpha1.App, _ string, p ServicePatch) error {
	in, err := s.checkMaintenanceMode(ctx, probe, *p.MaintenanceMode)
	if err != nil {
		return err
	}
	// SetPlan refuses a free downgrade while maintenance is enabled, so a
	// patch that disables maintenance in the same request must let the plan
	// row see the disable that is queued ahead of it.
	probe.Spec.MaintenanceMode = maintenanceModeSpec(in)
	return nil
}

// preflightServicePatch answers "would every present row be allowed and
// accepted?" without writing anything (w9/m166).
//
// It exists because the op table below applies each present field through its
// own setter, and each setter authorized and validated only its own field at
// the moment it ran. A patch carrying a valid field ahead of an invalid one
// therefore persisted the valid one — and, for a build-relevant field, rolled
// the service — and then returned the second field's 400. The caller saw a
// failed command and a changed, redeployed service, which makes the PATCH
// unusable for safe automation (RFC 5789 §2 asks for the opposite).
//
// Three passes, in table order:
//
//   - Authorization of can_create, once: every row is a service setting
//     (w9/m619), so a caller refused one field is refused the patch before
//     any field is written. The audit context is the deferred one, so an
//     allowed preflight records nothing and each row's own verb still records
//     its own effect; a DENIED preflight records the denial exactly once and
//     stops here.
//   - Each row's check against a scratch App that accumulates the earlier
//     rows' proposed spec changes, so coupled settings (disable maintenance
//     then downgrade to free; repoint the source then set a build filter)
//     validate against the combined state the request asks for rather than
//     against the state on disk.
//   - Each row's card and billing gate (servicePatchOp.gate), once every
//     check and the finished spec have passed (w22/160). The apply pass's
//     verbs do not judge them again (patchJudged).
//
// This closes the deterministic refusals — validation, service kind, plan
// policy, protected environment, permission. It is NOT a distributed
// transaction: an unexpected store or Kubernetes failure PARTWAY THROUGH the
// apply pass below can still leave a patch half-written, and those errors stay
// truthful errors. Making that boundary atomic too would need a cross-store
// rollback this deliberately does not invent (w4/123, w4/m130 own the
// mid-persistence failure cases).
// It returns the context the apply pass must use — the caller's, carrying the
// source the source row already probed so the apply pass does not repeat those
// outbound calls — the App as it was read, which the apply pass stages its
// writes on, and the probe, which a dry-run answers with. A dry-run authorizes
// through authorizeToChange's preview path instead.
func (s *Service) preflightServicePatch(ctx context.Context, id string, p ServicePatch, dryRun bool) (context.Context, *appv1alpha1.App, *appv1alpha1.App, error) {
	rows := presentServicePatchRows(p)
	if len(rows) == 0 {
		// No present field: ApplyServicePatch is a read-only no-op that
		// authorizes can_view through Get. Nothing to preflight.
		return ctx, nil, nil, nil
	}
	ctx, a, err := s.authorizeToChange(ctx, id, dryRun)
	if err != nil {
		return ctx, nil, nil, err
	}
	// Once authorized, a Render-surface PATCH spends the service's deploy row,
	// whatever its spelling (core.SettleDeployRowSpend), before its rows'
	// checks: a refused field still counts, as on every other row. A dry-run
	// spends it only for a caller who may make the save it previews, so a
	// viewer cannot exhaust the service's deploys. The fieldless no-op above
	// changes nothing and spends only the caller's own budget.
	if err := core.SettleDeployRowSpend(ctx, s.ServiceDeployRate, s.Now(), core.AppPublicID(a)); err != nil {
		return ctx, nil, nil, err
	}
	if p.NotifyOnFail != nil && p.NotificationsToSend != nil {
		return ctx, nil, nil, errNotificationsBoth
	}
	ctx = withPatchTargetRuntime(ctx, p.Runtime)
	ctx = withPatchExplicitStart(ctx, p.StartCommand != nil || p.Command != nil)
	probe := a.DeepCopy()
	for _, row := range rows {
		if err := row.check(ctx, s, probe, id, p); err != nil {
			return ctx, nil, nil, err
		}
	}
	// Judged on the finished probe, not per row: a source switch back to a
	// native repo that kept no commands is buildable only with the ones a
	// later row sends (w32/052). The apply pass's verbs, which each see only
	// the rows before them, skip it (patchJudged).
	if err := checkNativeCommandsKept(a.Spec, probe.Spec); err != nil {
		return ctx, nil, nil, err
	}
	// The probe now holds the whole proposed spec, so the API server judges it
	// — the CRD's schema and CEL rules — before any row writes: an invalid
	// field fails the patch here instead of at its own row's CR write, after
	// the rows ahead of it have landed (w5/m116).
	if err := s.PatchObject(ctx, probe.DeepCopy(), client.MergeFrom(a), true); err != nil {
		return ctx, nil, nil, err
	}
	for _, row := range rows {
		if row.gate == nil {
			continue
		}
		if err := row.gate(ctx, s, a, probe); err != nil {
			return ctx, nil, nil, err
		}
	}
	// The source row's check folded the source it probed onto probe, so the
	// probe now carries exactly what the apply pass will resolve to. Publishing
	// it unconditionally is safe because the reuse is gated on value equality:
	// a patch with no source row has no reader, and one with a source row
	// resolves to precisely this value.
	return withProbedSource(ctx, sourceFields{
		repo:                 probe.Spec.Repo,
		image:                probe.Spec.Image,
		branch:               probe.Spec.Branch,
		registryCredentialID: clonePtr(probe.Spec.RegistryCredentialID),
		githubRepoID:         core.GitHubRepoID(probe),
		resolveDefaultBranch: resolvesRepoDefaultBranch(a.Spec.Repo, probe.Spec.Repo, p.Branch),
	}), a, probe, nil
}

// ApplyServicePatch runs the present fields of p against service id as an
// ordered list of the same Service verbs the two patch adapters always
// called, per servicePatchTable — one table, so REST and MCP cannot drift. A
// patch with no present field is a read-only no-op that reflects current
// state (core.PatchOps.Run's contract), exactly as both surfaces documented;
// the first failing op stops the chain, so a rejected value never reports
// success. Authorization stays where it always was: each queued verb starts
// with its own AuthorizeApp.
//
// The preflight below is what makes a rejected multi-field patch leave the
// service untouched; see preflightServicePatch for the boundary it does and
// does not cover. The stage is what makes an accepted one reach the operator
// as one configuration (w8/m56).
func (s *Service) ApplyServicePatch(ctx context.Context, id string, p ServicePatch) (AppView, error) {
	// Validating twice means asking the same request-invariant questions twice
	// — and, within the preflight alone, asking some of them once per guarded
	// row. Memoize them for this request so the guarantee costs round trips
	// proportional to the patch, not to the number of rows in it.
	ctx = core.WithRequestMemo(ctx)
	ctx, read, _, err := s.preflightServicePatch(ctx, id, p, false)
	if err != nil {
		return AppView{}, err
	}
	if read == nil {
		return s.Get(ctx, id)
	}
	if p.Autoscaling == nil {
		return s.publishServicePatch(ctx, id, p, read)
	}
	var result AppView
	tenantID := read.Labels[core.LabelTenant]
	err = core.WithTenantAdvisoryLock(ctx, s.Workspace, tenantID, func(ctx context.Context) error {
		if err := s.RequirePlanFeature(ctx, tenantID, core.FeatureAutoscaling); err != nil {
			return err
		}
		if err := core.RereadApp(ctx, s.Client, read); err != nil {
			return err
		}
		if read.Labels[core.LabelTenant] != tenantID {
			return core.ErrServiceReplaced
		}
		var err error
		result, err = s.publishServicePatch(ctx, id, p, read)
		return err
	})
	return result, err
}

// refuseServicePatch is the answer to a patch of service id whose adapter
// could not turn the request into a ServicePatch: refusal, once the caller is
// authorized as the patch itself would be. A caller with no access reads the
// authz refusal (with its denied audit row) and a service that does not exist
// is not found, whatever the arguments.
func (s *Service) refuseServicePatch(ctx context.Context, id string, dryRun bool, refusal error) error {
	if _, err := s.authorizeRefusedPatch(ctx, id, dryRun); err != nil {
		return err
	}
	return refusal
}

// authorizeRefusedPatch reads service id for an adapter that refuses a patch
// of it before ApplyServicePatch runs, authorized as the patch would be. Only
// a denial leaves an audit row.
func (s *Service) authorizeRefusedPatch(ctx context.Context, id string, dryRun bool) (*appv1alpha1.App, error) {
	verb, rel := "apps.ApplyServicePatch", core.RelCanCreate
	if dryRun {
		verb, rel = "apps.ApplyServicePatchDryRun", core.RelCanView
	} else {
		ctx = core.WithDeferredAllowedWriteAudit(ctx)
	}
	return s.AuthorizeAppAs(ctx, verb, rel, id)
}

func (s *Service) publishServicePatch(ctx context.Context, id string, p ServicePatch, read *appv1alpha1.App) (AppView, error) {
	// Every row saves only, as Render's Update Service does (rollout.WithSaveOnly,
	// w8/m135): "Changes will not be deployed automatically". A plan change
	// too (w6/m609): "The Update service endpoint does not trigger a new
	// deploy", and the plan changes with "the first successful deploy after
	// you update it" (render.com/docs/compute-plans).
	ctx = rollout.WithSaveOnly(context.WithValue(ctx, patchJudgedKey{}, true))
	// Each setter would also commit its own App write, and the operator
	// reconciles every one: clearing the health check and the pre-deploy
	// command together released "health cleared, old command" first, which ran
	// the command the request removed. The setters write to a stage instead;
	// their combined change is published once, below. Their store and audit
	// effects are unchanged, so a row failing partway still publishes the rows
	// before it — the truthful partial outcome the setters always had.
	stage := rollout.NewStage(s.Client, read)
	staged := s.withClient(stage)
	var ops core.PatchOps[AppView]
	// The patch answers with the LAST row's view, so the allowlist row's
	// proxied-domain warning (w1/m171) would be lost behind any later row;
	// carry it to the final view.
	var proxied []string
	for _, row := range presentServicePatchRows(p) {
		ops.Add(true, func() (AppView, error) {
			v, err := row.apply(ctx, staged, id, p)
			if v.IPAllowListProxiedDomains != nil {
				proxied = v.IPAllowListProxiedDomains
			}
			return v, err
		})
	}
	// The rows' view already shows the configuration the publish writes.
	v, err := ops.Run(func() (AppView, error) { return staged.Get(ctx, id) })
	// The inbound IP rules again, on the ones the publish replaces: another
	// write may have narrowed them since the preflight read them.
	_, publishErr := stage.Publish(ctx, s.authorizeInboundRules)
	if mapped, ok := core.InvalidFieldsError(publishErr); ok {
		publishErr = mapped
	}
	if err != nil {
		if publishErr != nil {
			log.Printf("apps: publish %s after a failed patch: %v", id, publishErr)
		}
		return AppView{}, err
	}
	if publishErr != nil {
		return AppView{}, publishErr
	}
	if v.IPAllowListProxiedDomains == nil {
		v.IPAllowListProxiedDomains = proxied
	}
	// The view is from before the publish, and so is what it says of a deploy.
	written := &appv1alpha1.App{}
	if err := stage.Get(ctx, client.ObjectKeyFromObject(read), written); err != nil {
		return AppView{}, err
	}
	saved := s.savedView(ctx, written)
	v.UndeployedChanges, v.UndeployedChangesApplying, v.UndeployedChangesReason = saved.UndeployedChanges, saved.UndeployedChangesApplying, saved.UndeployedChangesReason
	return v, nil
}

// patchJudgedKey marks ApplyServicePatch's apply pass, whose preflight already
// judged the finished service (checkNativeCommandsKept) and the rows' card and
// billing gates. Each row's verb sees only the rows before it, so judging
// there would refuse a source switch the patch's own commands, a row later,
// make buildable; and a gate judged again would be consulted twice.
type patchJudgedKey struct{}

// patchJudged reports whether ctx is that apply pass.
func patchJudged(ctx context.Context) bool {
	judged, _ := ctx.Value(patchJudgedKey{}).(bool)
	return judged
}

type patchTargetRuntimeKey struct{}

func withPatchTargetRuntime(ctx context.Context, runtime *string) context.Context {
	if runtime == nil {
		return ctx
	}
	return context.WithValue(ctx, patchTargetRuntimeKey{}, strings.ToLower(strings.TrimSpace(*runtime)))
}

func patchTargetRuntime(ctx context.Context) string {
	r, _ := ctx.Value(patchTargetRuntimeKey{}).(string)
	return r
}

type patchExplicitStartKey struct{}

func withPatchExplicitStart(ctx context.Context, hasStart bool) context.Context {
	if !hasStart {
		return ctx
	}
	return context.WithValue(ctx, patchExplicitStartKey{}, true)
}

func patchHasExplicitStart(ctx context.Context) bool {
	has, _ := ctx.Value(patchExplicitStartKey{}).(bool)
	return has
}

// ApplyServicePatchDryRun is ApplyServicePatch stopped before its first write
// (w5/m116): the same preflight — every present field's checks, protection
// guards included — and the service as those checks leave it. It needs only
// can_view (authorizeToChange).
func (s *Service) ApplyServicePatchDryRun(ctx context.Context, id string, p ServicePatch) (AppView, error) {
	return s.applyServicePatchDryRun(ctx, id, p)
}

// applyServicePatchDryRun is unexported so the verb a dry-run's audit row
// names is the one the caller made (ApplyServicePatchDryRun or SetPlanDryRun).
func (s *Service) applyServicePatchDryRun(ctx context.Context, id string, p ServicePatch) (AppView, error) {
	ctx = core.WithRequestMemo(ctx)
	_, _, probe, err := s.preflightServicePatch(ctx, id, p, true)
	if err != nil {
		return AppView{}, err
	}
	if probe == nil {
		return s.Get(ctx, id)
	}
	if err := core.NotFoundIfDeleting(probe); err != nil {
		return AppView{}, err
	}
	view := s.view(probe)
	if p.IPAllowList != nil {
		view.IPAllowListProxiedDomains = s.allowListProxiedDomains(ctx, probe)
	}
	return view, nil
}

// presentServicePatchRows is the rows p actually asks for, in table order.
// Both passes go through it so they cannot disagree about which rows the patch
// contains — a preflight that checked a different set from the one applied
// would be no preflight at all.
func presentServicePatchRows(p ServicePatch) []servicePatchOp {
	rows := make([]servicePatchOp, 0, len(servicePatchTable))
	for _, row := range servicePatchTable {
		if row.present(p) {
			rows = append(rows, row)
		}
	}
	return rows
}
