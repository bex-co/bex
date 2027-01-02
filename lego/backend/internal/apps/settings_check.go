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
	"errors"
	"fmt"
	"log"
	"net/url"
	"slices"
	"strings"
	"unicode"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// This file holds each patchable setting's POST-AUTHORIZATION CHECK, split out
// of the setter that used to inline it (w9/m166).
//
// The split exists so one refusal can be reached twice: by the setter itself,
// on the single-setting path GraphQL and the dashboard still use, and by
// ApplyServicePatch's preflight (see preflightServicePatch for why that pass
// exists).
//
// Every function here is READ-ONLY: it may fetch and it may compute the
// normalized value its caller will write, but it must never write. A setter
// calls its check and then writes the value the check returned, so the two
// paths cannot drift on either the rule or the normalization.

// Per-type applicability, one rule per setting that create
// (validateTypeSpecificCreate, and so Blueprints), update and the patch
// preflight share — so "nothing accepted is ignored" holds on every path
// (w8/056: create used to store a setting update refuses).

// errHealthCheckPathNotApplicable refuses a path where
// appv1alpha1.TypeHasHTTPHealthCheck does not hold. Render's "Private services
// only support default TCP checks", workers and cron jobs are never probed, and
// its CLI refuses --health-check-path on every type but web_service (w8/406). A
// Blueprint drops the path instead (blueprintDropsHealthCheckPath).
func errHealthCheckPathNotApplicable(svcType string) error {
	return fmt.Errorf("%w: healthCheckPath is not applicable to a %s; only a web_service has an HTTP health check", core.ErrBadRequest, svcType)
}

// preDeployCommandApplies: cron jobs and static sites run no pre-deploy phase.
func preDeployCommandApplies(svcType string) bool {
	return svcType != appv1alpha1.TypeCronJob && svcType != appv1alpha1.TypeStaticSite
}

func errPreDeployCommandNotApplicable(svcType string) error {
	return fmt.Errorf("%w: preDeployCommand does not apply to a %s", core.ErrBadRequest, svcType)
}

// errPreDeployCommandFreePlan is Render's rule: "The pre-deploy command is
// available for paid web services, private services, and background workers"
// (render.com/docs/deploys; w8/m131).
var errPreDeployCommandFreePlan = fmt.Errorf("%w: preDeployCommand is available only for paid web services, private services, and background workers; choose a paid plan first", core.ErrBadRequest)

// checkPreDeployPlan refuses a non-empty pre-deploy command on the free tier.
// An empty command clears the step and is allowed on any plan, so a free
// service can always remove one. An empty tier is the free tier.
func checkPreDeployPlan(tier, command string) error {
	if strings.TrimSpace(command) != "" && !core.PaidPlan(tier) {
		return errPreDeployCommandFreePlan
	}
	return nil
}

// planClearsPreDeploy reports whether moving a to tier clears its pre-deploy
// command: a paid service moving to Free loses it in the same write, as
// Render's plan change does ("Changing to the Free compute plan will disable
// your service's pre-deploy command (available only for paid compute plans)",
// its dashboard's ServerUpdatePlan chunk, read 2026-12-01; w4/762). A legacy
// Free service's command is not touched by a Free-to-Free write.
func planClearsPreDeploy(a *appv1alpha1.App, tier string) bool {
	return tier == "free" && core.PaidPlan(a.Spec.Tier) && strings.TrimSpace(a.Spec.PreDeployCommand) != ""
}

// startCommandApplies: a static site serves files and runs no start command
// (create used to store one, w5/090).
func startCommandApplies(svcType string) bool {
	return svcType != appv1alpha1.TypeStaticSite
}

// errCronFieldNotApplicable refuses a cron job's command or schedule on
// another type, pointing a command at the start command (the Docker Command
// for an image or Docker service).
func errCronFieldNotApplicable(field, svcType string) error {
	msg := fmt.Sprintf("%s applies only to a cron_job; a %s has no %s", field, svcType, field)
	if field == "command" {
		msg += "; set startCommand (the Docker Command for an image or Docker service) instead"
	}
	return core.NewBadRequestError("FIELD_NOT_APPLICABLE", msg, map[string]any{"field": field})
}

// startCommandField is the name req's start command was sent under.
func (req CreateRequest) startCommandField() string {
	if req.startIsDockerCommand {
		return startCommandKeyDocker
	}
	return startCommandKeyNative
}

// errStartCommandNotApplicable names the start command as the write sent it
// (field): startCommand, or a Docker or image build's dockerCommand.
func errStartCommandNotApplicable(field, svcType string) error {
	return fmt.Errorf("%w: %s is not applicable to a %s", core.ErrBadRequest, field, svcType)
}

// The platform subdomain and the inbound IP allowlist (a Traefik middleware on
// the App's Ingress) exist only for a publicly routable type.
func errSubdomainPolicyNotApplicable(svcType string) error {
	return fmt.Errorf("%w: renderSubdomainPolicy applies only to web services and static sites; a %s has no platform subdomain to toggle", core.ErrBadRequest, svcType)
}

// serviceAllowList is spec's inbound rule set as every read reports it
// (core.ServiceAllowList).
func serviceAllowList(spec appv1alpha1.AppSpec) []core.IPAllowListEntry {
	return core.ServiceAllowList(spec.PubliclyRoutable(), spec.EffectiveIPAllowListEntries())
}

// requireServiceInboundRules refuses a restricting inbound IP rule set below the
// Scale plan (w8/m137). next is the spec the write would save and current the
// App it changes, nil on create: a legacy list stays enforced, may be opened
// with the allow-all rule, and may be re-sent unchanged. An explicitly empty
// list blocks every source, so it restricts (w8/m157). A type with no public
// endpoint has no rule to gate.
func (s *Service) requireServiceInboundRules(ctx context.Context, tenantID string, next appv1alpha1.AppSpec, current *appv1alpha1.App) error {
	if !next.PubliclyRoutable() {
		return nil
	}
	// A service being created starts from the allow-all rule, not from an
	// empty list: an empty list compared with "nothing yet" would pass as
	// unchanged.
	existing := core.ServiceDefaultAllowList()
	if current != nil {
		existing = serviceAllowList(current.Spec)
	}
	return s.RequireServiceInboundIPRules(ctx, tenantID, serviceAllowList(next), existing)
}

// stageIPAllowList validates entries as a's new inbound rule set and returns
// the rules to save (core.ServiceAllowListToSpec). On a type with no public
// endpoint only a clear is accepted, and it saves nothing.
func (s *Service) stageIPAllowList(ctx context.Context, a *appv1alpha1.App, entries []core.IPAllowListEntry) ([]appv1alpha1.IPAllowEntry, error) {
	if err := checkIPAllowList(a, entries); err != nil {
		return nil, err
	}
	var saved []appv1alpha1.IPAllowEntry
	if a.Spec.PubliclyRoutable() {
		saved = core.ServiceAllowListToSpec(entries)
	}
	next := a.Spec // SetIPAllowListEntries assigns fresh slices, so a's are untouched
	next.SetIPAllowListEntries(saved)
	if err := s.authorizeInboundRules(ctx, a.Spec, next); err != nil {
		return nil, err
	}
	// In a protected environment only an Admin changes a service's inbound IP
	// rules (render.com/docs/inbound-ip-rules, w6/m815). Re-sending the rules
	// a read returned changes nothing and stays open.
	if !slices.Equal(serviceAllowList(a.Spec), serviceAllowList(next)) {
		if err := s.requireUnprotected(ctx, a, core.VerbChangeAccessControl); err != nil {
			return nil, err
		}
	}
	if err := s.requireServiceInboundRules(ctx, a.Labels[core.LabelTenant], next, a); err != nil {
		return nil, err
	}
	return saved, nil
}

// authorizeInboundRules refuses an app a person connected over OAuth a change
// of a service's own inbound IP rules from one spec to another that lets in
// addresses the first did not (core.AllowListWidens): the rules stay after the
// app's consent ends (ADR012 § 7). Narrowing them stays open to it.
func (s *Service) authorizeInboundRules(ctx context.Context, from, to appv1alpha1.AppSpec) error {
	if !core.AllowListWidens(serviceAllowList(from), serviceAllowList(to)) {
		return nil
	}
	return s.AuthorizeExportClass(ctx)
}

func errIPAllowListNotApplicable(svcType string) error {
	return core.AllowListNotApplicable(fmt.Sprintf("applies only to web services and static sites; a %s has no public endpoint to restrict", svcType))
}

// checkIPAllowList validates entries for a; clearing stays allowed on any
// type so a legacy stored list can be removed (w8/056).
func checkIPAllowList(a *appv1alpha1.App, entries []core.IPAllowListEntry) error {
	if err := core.ValidateAllowList(entries); err != nil {
		return err
	}
	if len(entries) > 0 && !a.Spec.PubliclyRoutable() {
		return errIPAllowListNotApplicable(effectiveType(a.Spec.Type))
	}
	return nil
}

// checkHealthCheckPath validates path for a; clearing stays allowed on any type
// so a path stored before w8/406 (a private service's) can be removed.
func checkHealthCheckPath(a *appv1alpha1.App, path string) (string, error) {
	if strings.TrimSpace(path) != "" && !appv1alpha1.TypeHasHTTPHealthCheck(a.Spec.Type) {
		return "", errHealthCheckPathNotApplicable(a.Spec.Type)
	}
	return normalizeHealthCheckPath(path)
}

const maxHealthCheckPathLen = 2048

// normalizeHealthCheckPath is the one path rule create and update share
// (w2/041, w34-routine/100): trimmed, and either empty (TCP probe) or a valid
// HTTP origin-form request target rooted at "/".
func normalizeHealthCheckPath(path string) (string, error) {
	if strings.ContainsFunc(path, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
		return "", fmt.Errorf("%w: healthCheckPath must not contain control characters", core.ErrBadRequest)
	}
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return "", nil
	}
	if !strings.HasPrefix(trimmed, "/") {
		return "", fmt.Errorf("%w: healthCheckPath must start with /", core.ErrBadRequest)
	}
	if strings.HasPrefix(trimmed, "//") {
		return "", fmt.Errorf("%w: healthCheckPath must be a relative path, not a scheme-relative URL", core.ErrBadRequest)
	}
	if len(trimmed) > maxHealthCheckPathLen {
		return "", fmt.Errorf("%w: healthCheckPath must not exceed %d bytes", core.ErrBadRequest, maxHealthCheckPathLen)
	}
	if strings.ContainsFunc(trimmed, func(r rune) bool { return r <= 0x20 || r == 0x7f || unicode.IsSpace(r) }) {
		return "", fmt.Errorf("%w: healthCheckPath must not contain whitespace or control characters", core.ErrBadRequest)
	}
	if strings.Contains(trimmed, "#") {
		return "", fmt.Errorf("%w: healthCheckPath must not contain a # fragment", core.ErrBadRequest)
	}
	u, err := url.ParseRequestURI(trimmed)
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || u.Opaque != "" {
		return "", fmt.Errorf("%w: healthCheckPath must be a valid URL path", core.ErrBadRequest)
	}
	if _, err := url.QueryUnescape(u.RawQuery); err != nil {
		return "", fmt.Errorf("%w: healthCheckPath must have a valid query string", core.ErrBadRequest)
	}
	return trimmed, nil
}

// IdleTTLFixedMessage is the one refusal REST PATCH and MCP update_service
// give a non-zero idleTTLSeconds (w1/m1124). Render spins a Free web service
// down after a fixed 15 minutes without inbound traffic and has no field or
// control for the window (render.com/docs/free § Spinning down on idle), so
// neither does bex.
const IdleTTLFixedMessage = "idleTTLSeconds must be 0: a free web service spins down after 15 minutes without inbound traffic, as on Render, and the window cannot be changed"

// checkIdleTTL refuses every window but 0, the platform's 15 minutes, on every
// service type and plan. 0 stays accepted so a client that echoes the field it
// read keeps working.
func checkIdleTTL(seconds int32) error {
	if seconds != 0 {
		return fmt.Errorf("%w: %s", core.ErrBadRequest, IdleTTLFixedMessage)
	}
	return nil
}

// checkRootDir gates a change to a's root directory and reports whether
// rootDir (already normalized) changes it. The service's own root directory
// changes nothing, so it is not refused for an image service: Render's
// Terraform provider sends every service's rootDir on each update, "" for an
// image service, and Render answers 200 (w9/113).
func (s *Service) checkRootDir(ctx context.Context, a *appv1alpha1.App, name, rootDir string) (bool, error) {
	// What gets built is what runs, so this is the same identity change that
	// repointing the source is (w4/m126). Like the source's guard, it runs
	// before the no-op return, so the error does not tell a caller whether
	// the value was already set.
	if err := s.requireUnprotected(ctx, a, "redefine"); err != nil {
		return false, err
	}
	if rootDir == viewRootDir(a.Spec) {
		return false, nil
	}
	if err := requireRepoBacked(a, name, "rootDir only applies to build-from-git"); err != nil {
		return false, err
	}
	if problem := store.RootDirProblem(rootDir); problem != "" {
		return false, fmt.Errorf("%w: rootDir %s", core.ErrBadRequest, problem)
	}
	return true, nil
}

// defaultDockerfilePath is Render's default Dockerfile path, relative to
// rootDir: reported on REST (render.go), GraphQL Service.dockerfilePath, and
// BuildSourceGit.dockerfilePath for a Dockerfile build with no custom path.
const defaultDockerfilePath = "./Dockerfile"

// viewDockerfilePath reports the Dockerfile path a service actually builds
// from: empty when it runs a prebuilt image or links a build source, since
// spec.DockerfilePath is retained only for a later switch back to Git
// (w4/m202, w32/103) and a build source provides its own path via
// linkedBuildView; defaultDockerfilePath ("./Dockerfile") for a Dockerfile
// build with no explicit spec.DockerfilePath (matching REST's
// envSpecificDetails); and empty for any other build that stores no path.
func viewDockerfilePath(spec appv1alpha1.AppSpec) string {
	if prebuiltImageSource(spec) || spec.BuildSource != nil {
		return ""
	}
	if spec.DockerfilePath != "" {
		return spec.DockerfilePath
	}
	if buildStrategy(spec) != buildDockerfile {
		return ""
	}
	return defaultDockerfilePath
}

// sameDockerfilePath reports whether incoming (already trimmed) names the same
// Dockerfile path that spec currently builds from. Echoing the read-back value
// is always a no-op; on a repo-backed Dockerfile build, "" and the read-back
// default "./Dockerfile" both name the default Dockerfile when no custom path
// is set (w35/m1117).
func sameDockerfilePath(spec appv1alpha1.AppSpec, incoming string) bool {
	current := viewDockerfilePath(spec)
	if incoming == current {
		return true
	}
	return incoming == "" && current == defaultDockerfilePath && buildStrategy(spec) == buildDockerfile
}

func (s *Service) checkDockerfilePath(ctx context.Context, a *appv1alpha1.App, name, dockerfilePath string) (string, bool, error) {
	// What gets built is what runs, so this is the same identity change that
	// repointing the source is (w4/m126).
	if err := s.requireUnprotected(ctx, a, "redefine"); err != nil {
		return "", false, err
	}
	dockerfilePath = strings.TrimSpace(dockerfilePath)
	// Echoing the read value changes nothing: on a prebuilt-image or
	// build-source-linked service the read value is "" (the retained path stays
	// for a switch back), and on a repo-backed Dockerfile build both "" and the
	// read-back default "./Dockerfile" name the default Dockerfile when none is
	// customized. Either way there is nothing to refuse and no rebuild to start
	// (w32/103, w35/m1117).
	if sameDockerfilePath(a.Spec, dockerfilePath) {
		return a.Spec.DockerfilePath, false, nil
	}
	if err := s.checkDockerBuildSetting(ctx, a, name, "dockerfilePath"); err != nil {
		return "", false, err
	}
	if err := checkRepoPath("dockerfilePath", dockerfilePath); err != nil {
		return "", false, err
	}
	return dockerfilePath, true, nil
}

// checkDockerBuildSetting gates a change to a Dockerfile-build setting (the
// Dockerfile path or the build context): an unprotected, repo-backed App that
// can be a Dockerfile build. setting names the field in the refusal.
func (s *Service) checkDockerBuildSetting(ctx context.Context, a *appv1alpha1.App, name, setting string) error {
	// What gets built is what runs, so this is the same identity change that
	// repointing the source is (w4/m126).
	if err := s.requireUnprotected(ctx, a, "redefine"); err != nil {
		return err
	}
	if err := requireRepoBacked(a, name, setting+" only applies to Dockerfile builds"); err != nil {
		return err
	}
	if refuse := dockerBuildSettingRefusal(a.Spec.Type, buildStrategy(a.Spec)); refuse != nil {
		return refuse(setting)
	}
	return nil
}

// dockerBuildSettingRefusal is the refusal of a Dockerfile-build setting on a
// service of svcType that builds with build, or nil where the build reads it.
// A static site refuses one whatever it builds with (w33/m972): a static site
// with no build input would read as a Dockerfile build once it stored a
// Dockerfile path. Create and update answer alike (w5/090).
func dockerBuildSettingRefusal(svcType, build string) func(setting string) error {
	switch {
	case svcType == appv1alpha1.TypeStaticSite:
		return errStaticSiteDockerSetting
	case build != buildDockerfile:
		return errDockerfileBuildOnly
	}
	return nil
}

// checkDockerContext validates a rootDir-relative Docker build context for an
// update: the same Dockerfile-build-only refusal as a Dockerfile path, and
// create's path rule (no '..', not absolute). Empty restores the default
// context, rootDir itself (w8/m128).
func (s *Service) checkDockerContext(ctx context.Context, a *appv1alpha1.App, name, dockerContext string) (string, bool, error) {
	// What gets built is what runs, so this is the same identity change that
	// repointing the source is (w4/m126).
	if err := s.requireUnprotected(ctx, a, "redefine"); err != nil {
		return "", false, err
	}
	dockerContext = strings.TrimSpace(dockerContext)
	// Echoing the read value changes nothing. On a prebuilt-image service the
	// read value is "" (the retained context stays for a switch back); on a
	// repo-backed service the stored form of the sent wire value already
	// matches, so there is no rebuild to start (w32/103).
	if prebuiltImageSource(a.Spec) {
		if dockerContext == "" {
			return "", false, nil
		}
	} else if storedDockerContext(a.Spec.RootDir, dockerContext) == a.Spec.DockerContext {
		return dockerContext, false, nil
	}
	if err := s.checkDockerBuildSetting(ctx, a, name, "dockerContext"); err != nil {
		return "", false, err
	}
	if err := checkDockerContextPath("dockerContext", dockerContext); err != nil {
		return "", false, err
	}
	return dockerContext, true, nil
}

// buildFilterInputIsEmpty reports whether filter carries no pattern: nil, or
// only blank entries that normalizeBuildFilter would drop. It never validates,
// so an invalid glob still reaches normalizeBuildFilter's error after the
// repo-backed gate, exactly as before.
func buildFilterInputIsEmpty(filter *BuildFilterView) bool {
	if filter == nil {
		return true
	}
	for _, g := range filter.Paths {
		if strings.TrimSpace(g) != "" {
			return false
		}
	}
	for _, g := range filter.IgnoredPaths {
		if strings.TrimSpace(g) != "" {
			return false
		}
	}
	return true
}

func checkBuildFilter(a *appv1alpha1.App, name string, filter *BuildFilterView) (*appv1alpha1.BuildFilterSpec, bool, error) {
	// Echoing the read value changes nothing: on a prebuilt-image service
	// reads publish no filter (the retained one stays for a switch back), so
	// an empty filter is a no-op while a patterned one is refused below
	// (w32/103).
	if prebuiltImageSource(a.Spec) && buildFilterInputIsEmpty(filter) {
		return nil, false, nil
	}
	if err := requireRepoBacked(a, name, "buildFilter only applies to build-from-git"); err != nil {
		return nil, false, err
	}
	bf, err := normalizeBuildFilter(filter)
	if err != nil {
		return nil, false, err
	}
	// Echoing the stored filter changes nothing: no write, no rollout.
	if (bf == nil && a.Spec.BuildFilter == nil) ||
		(bf != nil && a.Spec.BuildFilter != nil &&
			slices.Equal(bf.Paths, a.Spec.BuildFilter.Paths) &&
			slices.Equal(bf.IgnoredPaths, a.Spec.BuildFilter.IgnoredPaths)) {
		return bf, false, nil
	}
	return bf, true, nil
}

// imageBuildCommandEcho reports whether buildCommand restates the read value
// ("") of a prebuilt-image service. Its retained spec.BuildCommand stays for
// a switch back to Git (w4/m202, w32/103): writing the echo would clear what
// reads hide, so callers leave the spec alone.
func imageBuildCommandEcho(spec appv1alpha1.AppSpec, buildCommand *string) bool {
	return buildCommand != nil && prebuiltImageSource(spec) && strings.TrimSpace(*buildCommand) == ""
}

func (s *Service) checkPreDeployCommand(ctx context.Context, a *appv1alpha1.App, command string) error {
	// Same class as the build/start commands: attacker-chosen code the service
	// runs with its own identity, so a protected environment asks (w4/m126).
	if err := s.requireUnprotected(ctx, a, "redefine"); err != nil {
		return err
	}
	if !preDeployCommandApplies(a.Spec.Type) {
		return errPreDeployCommandNotApplicable(a.Spec.Type)
	}
	return checkPreDeployPlan(a.Spec.Tier, command)
}

// checkCommands judges a build and start command write. startKey is the REST
// envSpecificDetails key the start command arrived under, "" on MCP and
// GraphQL (ServicePatch.StartCommandKey).
func (s *Service) checkCommands(ctx context.Context, a *appv1alpha1.App, buildCommand, startCommand *string, startKey string) error {
	// What gets built is what runs, so this is the same identity change that
	// repointing the source is (w4/m126).
	if err := s.requireUnprotected(ctx, a, "redefine"); err != nil {
		return err
	}
	if startCommand != nil && !startCommandApplies(a.Spec.Type) {
		return errStartCommandNotApplicable(cmp.Or(startKey, startCommandKeyNative), a.Spec.Type)
	}
	if a.Spec.BuildSource != nil {
		if buildCommand != nil && strings.TrimSpace(*buildCommand) != "" {
			return fmt.Errorf("%w: buildCommand cannot be set on a service linked to a build source; the build source provides it", core.ErrBadRequest)
		}
		if startCommand == nil {
			return nil
		}
		return s.checkLinkedStart(ctx, a, *startCommand, startKey, startCommandKeyNative)
	}
	// A runtime change in the same PATCH is applied after the commands, so
	// judge the build the service will have (w33/m972).
	build := targetBuildStrategy(a.Spec, patchTargetRuntime(ctx))
	if buildCommand != nil && strings.TrimSpace(*buildCommand) != "" {
		if prebuiltImageSource(a.Spec) {
			return errPrebuiltImageField("buildCommand")
		}
		if err := checkBuildCommandRuns(build, *buildCommand); err != nil {
			return err
		}
	}
	return checkStartCommandKey(a.Spec.Type, startKey, build)
}

// checkLinkedStart judges command, the command a service linked to a build
// source runs (a cron's included), by Render's link rule for that build
// source (buildSourceStartRule): an update keeps what linking it requires, so
// a native source's service is never left without the start command its
// deploys and its Blueprint export need (w33/027). key is the REST
// envSpecificDetails key it arrived under. A command without one (MCP,
// GraphQL) is the one the source's runtime reads, as on an unlinked service,
// and a cron's command takes either key on a Docker or image source
// (checkStartCommandKey). field is the name a refusal gives the command.
func (s *Service) checkLinkedStart(ctx context.Context, a *appv1alpha1.App, command, key, field string) error {
	command = strings.TrimSpace(command)
	if key == "" && command != "" {
		return nil
	}
	ref := core.BuildSourceIDOf(a)
	carrier := s.linkedBuildSource(ctx, a.Labels[core.LabelTenant], ref)
	if carrier == nil {
		return fmt.Errorf("%w: build source %s of this service cannot be read", core.ErrUnavailable, ref)
	}
	native := buildSourceNative(carrier.Spec)
	docker := key == startCommandKeyDocker || (!native && (key == "" || a.Spec.Type == appv1alpha1.TypeCronJob))
	return buildSourceStartRule(native, command, docker, ref, commandWords{start: field, override: bothCommands.override})
}

// The envSpecificDetails keys a REST PATCH may send a start command under
// (ServicePatch.StartCommandKey).
const (
	startCommandKeyNative = "startCommand"
	startCommandKeyDocker = "dockerCommand"
)

// checkStartCommandKey refuses a REST start command sent under the key the
// service's build does not read. Render's envSpecificDetailsPATCH is a oneOf
// of dockerDetailsPATCH (dockerCommand) and nativeEnvironmentDetailsPATCH
// (startCommand); its CLI picks the member by the service's runtime and
// refuses "--start-command" on a Docker or image service ("only supported for
// native runtimes"), and its Terraform provider sends dockerCommand to those
// alone. build is the strategy the service will have, a runtime switch in the
// same PATCH included. A cron's command is runtime-independent on bex's wire:
// its read carries startCommand on every runtime, which the pinned CLI's clone
// reads, so a Docker or image cron takes either key (w9/m165). A service
// linked to a build source is judged by its source (checkLinkedStart).
// Without a key (MCP, GraphQL) there is nothing to judge (w33/026).
func checkStartCommandKey(svcType, key, build string) error {
	if key == "" {
		return nil
	}
	docker := readsDockerCommand(build)
	switch {
	case key == startCommandKeyDocker && !docker:
		return fmt.Errorf("%w: dockerCommand is only supported for docker and image runtimes; send startCommand instead", core.ErrBadRequest)
	case key == startCommandKeyNative && docker && svcType != appv1alpha1.TypeCronJob:
		return fmt.Errorf("%w: startCommand is only supported for native runtimes; send dockerCommand instead", core.ErrBadRequest)
	}
	return nil
}

// checkBuildCommandRuns refuses a non-blank build command on a build that
// never runs one: only a native build does (the operator's BuilderNative), so a
// Dockerfile or buildpack service would store a command nothing runs. Render:
// "You can't set a build command for services that use Docker"
// (render.com/docs/deploys), and its CLI refuses --build-command on them.
// Create and every update answer alike (w33/m972).
func checkBuildCommandRuns(build, buildCommand string) error {
	if strings.TrimSpace(buildCommand) != "" && (build == buildDockerfile || build == buildBuildpack) {
		return fmt.Errorf("%w: buildCommand only applies to a native runtime; a Dockerfile or buildpack build runs no build command", core.ErrBadRequest)
	}
	return nil
}

// errDockerfileBuildOnly refuses a Dockerfile-build setting on a service whose
// build reads no Dockerfile. Create and update answer alike (w5/090).
func errDockerfileBuildOnly(setting string) error {
	return fmt.Errorf("%w: %s only applies to a Dockerfile-built service", core.ErrBadRequest, setting)
}

// errStaticSiteDockerSetting refuses a Dockerfile-build setting on a static
// site: Render's static sites take no Docker settings (staticSiteDetailsPATCH,
// the Blueprint spec's static fields), so a stored one would only break its
// Blueprint export.
func errStaticSiteDockerSetting(setting string) error {
	return fmt.Errorf("%w: %s is not applicable to a %s", core.ErrBadRequest, setting, appv1alpha1.TypeStaticSite)
}

func checkPublishPath(a *appv1alpha1.App, name, publishPath string) error {
	if err := requireStaticSite(a, name, "publishPath applies only to a static site"); err != nil {
		return err
	}
	return validatePublishPath(publishPath)
}

// portUnsupportedMessage is the one refusal REST, GraphQL and MCP give a port,
// on create, update and dry run (w1/m1203). Render's API and render.yaml have
// no port field: "The default value of PORT is 10000 for all Render web
// services. You can override this value by setting the environment variable"
// (render.com/docs/web-services).
const portUnsupportedMessage = "a service has no port setting, as on Render: set its PORT environment variable to the port it listens on"

// portDeprecation marks GraphQL createService's port argument and setPort,
// which stay in the schema so an old client reads portUnsupportedMessage
// instead of a schema error.
const portDeprecation = "A service has no port setting, as on Render: set its PORT environment variable. createService refuses a port, and setPort accepts only the port the service already has, or 0 to clear one set before."

func errPortUnsupported() error {
	return core.NewBadRequestError("SERVICE_PORT_UNSUPPORTED", portUnsupportedMessage, map[string]any{"field": "port"})
}

// checkCreatePort refuses a port in a client's create. 0 asks for nothing, as
// an omitted port does. The create transports call it, not Create, which bex's
// own PgHero reaches with a port (postgres_admin_apps.go).
func checkCreatePort(port int32) error {
	if port != 0 {
		return errPortUnsupported()
	}
	return nil
}

// portChange resolves a requested port into the port and port mode to store,
// and whether they change anything. No surface sets a port any more, but one
// stored before w1/m1203 keeps serving, so an update still accepts two values:
// the port the service has, which changes nothing (keepsPort), and 0, which
// clears a stored port. The service then listens where one created without a
// port does: on its image's port, or on the default or detected one.
func portChange(a *appv1alpha1.App, port int32) (next int32, mode string, changed bool, err error) {
	spec := a.Spec
	if !spec.InternallyAddressable() {
		return 0, "", false, fmt.Errorf("%w: port only applies to a web_service or private_service; %q has no listening port",
			core.ErrBadRequest, effectiveType(spec.Type))
	}
	switch {
	case port != 0 && !keepsPort(a, port):
		return 0, "", false, errPortUnsupported()
	case port != 0 || !hasStoredPort(spec):
		return spec.Port, spec.PortMode, false, nil
	}
	return appv1alpha1.DefaultPort, unconfiguredPortMode(spec), true, nil
}

// keepsPort reports a port the service already has: the stored one, or one a
// read gives (AppView.Port and ConfiguredPort), which differs from it while
// PORT, the image or a detected listener decides. A client that sends back
// what it read keeps working.
func keepsPort(a *appv1alpha1.App, port int32) bool {
	stored := !a.Spec.HasImagePorts() || hasStoredPort(a.Spec)
	return stored && port == a.Spec.EffectivePort() || port == a.ServicePort() || port == a.SavedPort()
}

// hasStoredPort reports a port set before w1/m1203, which the service serves on
// unless its PORT variable names another.
func hasStoredPort(spec appv1alpha1.AppSpec) bool {
	if spec.HasImagePorts() {
		return appv1alpha1.IsConfiguredPortMode(spec.PortMode)
	}
	return spec.EffectivePort() != appv1alpha1.DefaultPort
}

// unconfiguredPortMode is the port mode spec has with no port stored: its
// image's ports for a service whose image supplies them.
func unconfiguredPortMode(spec appv1alpha1.AppSpec) string {
	switch {
	case spec.UsesImagePorts():
		return appv1alpha1.PortModeImageV1
	case spec.UsesWebImagePorts():
		return appv1alpha1.PortModeWebImageV1
	}
	return spec.PortMode
}

// specHasCustomDomain reports whether a's spec names at least one custom domain
// other than its own platform host, whatever its role in a www/apex pair.
// That is Render's prerequisite for turning the platform subdomain off: "Disabling
// a service's onrender.com subdomain requires the service to have at least one
// custom domain" (blueprint-spec), and its dashboard switch reads only
// domains.length > 0. Verification is not part of it, so Render's own Blueprint
// example, a new service declaring domains with the subdomain disabled, applies
// (w4/m965; the verified-only rule of w22/m829 and w36/m891 had no sign-off).
func (s *Service) specHasCustomDomain(a *appv1alpha1.App) bool {
	platformHost := s.ownPlatformHost(a)
	custom := func(h string) bool { return h != "" && h != platformHost }
	return custom(a.Spec.Host) || slices.ContainsFunc(a.Spec.Hosts, custom)
}

// hasCustomDomain is specHasCustomDomain for a service as stored: a managed
// service's custom domains are its claims, pending ones included, while its
// spec carries only the verified ones it serves.
func (s *Service) hasCustomDomain(ctx context.Context, a *appv1alpha1.App) (bool, error) {
	if claims, appID, ok := s.managedDomainClaims(a); ok {
		rows, err := claims.ListDomainClaims(ctx, appID)
		return len(rows) > 0, err
	}
	return s.specHasCustomDomain(a), nil
}

// errSubdomainNeedsCustomDomain refuses turning the platform subdomain off on
// a service with no custom domain, in the words of Render's switch. It names no
// field: GraphQL setSubdomainPolicy takes the value as policy, and the
// dashboard shows the sentence under its switch (w4/142).
var errSubdomainNeedsCustomDomain = fmt.Errorf("%w: %s", core.ErrBadRequest, subdomainNeedsCustomDomain)

const subdomainNeedsCustomDomain = "add a custom domain before disabling the platform subdomain"

// nameSubdomainPolicy is err for a write that carries the policy under its own
// name, renderSubdomainPolicy: a REST or MCP update, a create, a Blueprint.
func nameSubdomainPolicy(err error) error {
	if errors.Is(err, errSubdomainNeedsCustomDomain) {
		return fmt.Errorf("%w: renderSubdomainPolicy cannot be disabled yet: %s", core.ErrBadRequest, subdomainNeedsCustomDomain)
	}
	return err
}

// checkSubdomainPolicy validates policy for a service as stored.
func (s *Service) checkSubdomainPolicy(ctx context.Context, a *appv1alpha1.App, policy string) (string, error) {
	return checkSubdomainPolicyWith(a, policy, func() (bool, error) { return s.hasCustomDomain(ctx, a) })
}

// checkSubdomainPolicyWith validates policy for a, asking hasCustomDomain only
// when the policy turns the platform subdomain off.
func checkSubdomainPolicyWith(a *appv1alpha1.App, policy string, hasCustomDomain func() (bool, error)) (string, error) {
	normalized, err := normalizeSubdomainPolicy(policy)
	if err != nil {
		return "", err
	}
	// renderSubdomainPolicy toggles the platform subdomain, which only a web
	// service or static site HAS. A private service, background worker or cron
	// job has no ingress, so there is no subdomain to enable or disable — refuse
	// with exactly that reason, not the misleading custom-domain guard below
	// (which then sends the caller into an add-domain call that itself 400s
	// because the type has no ingress) and not a silent success (w6/m130).
	if !a.Spec.PubliclyRoutable() {
		return "", errSubdomainPolicyNotApplicable(effectiveType(a.Spec.Type))
	}
	if normalized == appv1alpha1.SubdomainPolicyDisabled {
		has, err := hasCustomDomain()
		if err != nil {
			return "", err
		}
		if !has {
			return "", errSubdomainNeedsCustomDomain
		}
	}
	return normalized, nil
}

// checkServingDomain checks a stored service's own policy against its custom
// domains.
func (s *Service) checkServingDomain(ctx context.Context, a *appv1alpha1.App) error {
	if a.Spec.SubdomainPolicy == appv1alpha1.SubdomainPolicyDisabled {
		_, err := s.checkSubdomainPolicy(ctx, a, a.Spec.SubdomainPolicy)
		return nameSubdomainPolicy(err)
	}
	return nil
}

// checkDeclaredServingDomain checks a's own policy against the custom domains
// its spec declares: a new service, or a Blueprint replacing a service's
// domains, before any claim for them is written.
func (s *Service) checkDeclaredServingDomain(a *appv1alpha1.App) error {
	if a.Spec.SubdomainPolicy == appv1alpha1.SubdomainPolicyDisabled {
		_, err := checkSubdomainPolicyWith(a, a.Spec.SubdomainPolicy, func() (bool, error) {
			return s.specHasCustomDomain(a), nil
		})
		return nameSubdomainPolicy(err)
	}
	return nil
}

// cronOnlyRule names whichever of a cron job's two settings a write sent.
func cronOnlyRule(schedule, command *string) string {
	switch {
	case schedule != nil && command != nil:
		return "schedule and command apply only to a cron job"
	case command != nil:
		return "command applies only to a cron job"
	}
	return "schedule applies only to a cron job"
}

func (s *Service) checkCronJob(ctx context.Context, a *appv1alpha1.App, name string, schedule, command *string) error {
	// Changing what the cron runs is the identity change a protected
	// environment asks about (w4/m126); rescheduling when it runs is not.
	if command != nil {
		if err := s.requireUnprotected(ctx, a, "redefine"); err != nil {
			return err
		}
	}
	if schedule != nil {
		trimmed := strings.TrimSpace(*schedule)
		if trimmed == "" {
			return core.NewBadRequestError(cronScheduleInvalid, "schedule is required", map[string]any{"field": "schedule"})
		}
		if err := checkCronSchedule(trimmed); err != nil {
			return err
		}
	}
	if a.Spec.Type != appv1alpha1.TypeCronJob {
		return errOtherServiceType(a, name, cronOnlyRule(schedule, command))
	}
	if command != nil && a.Spec.BuildSource != nil {
		return s.checkLinkedStart(ctx, a, *command, "", "command")
	}
	return nil
}

// checkAutoscaling validates req as a's new autoscaling settings, then the
// workspace plan (requireAutoscalingPlan): the request is refused before any
// write, on every surface that turns autoscaling on.
func (s *Service) checkAutoscaling(ctx context.Context, a *appv1alpha1.App, req SetAutoscalingRequest) (appv1alpha1.AutoscalingSpec, error) {
	if a.Spec.Disk != nil {
		return appv1alpha1.AutoscalingSpec{}, fmt.Errorf("%w: detach the disk before enabling autoscaling", core.ErrBadRequest)
	}
	if before := a.Spec.Autoscaling; before != nil {
		req.DisabledCPUPercent = keptPercent(req.DisabledCPUPercent, req.TargetCPUPercent, before.DisabledCPUPercent)
		req.DisabledMemoryPercent = keptPercent(req.DisabledMemoryPercent, req.TargetMemoryPercent, before.DisabledMemoryPercent)
	}
	as, err := autoscalingSpec(req, a.Spec.Type, a.Spec.Tier)
	if err != nil {
		return as, err
	}
	if running := a.RunningTier(); running != a.Spec.Tier && !core.PaidPlan(running) {
		return appv1alpha1.AutoscalingSpec{}, fmt.Errorf("%w: autoscaling requires a paid compute plan; deploy the saved %s plan first",
			core.ErrBadRequest, planLabel(a.Spec.Tier))
	}
	return as, s.requireAutoscalingPlan(ctx, a.Labels[core.LabelTenant], &as, a, "")
}

// requireAutoscalingPlan refuses turning autoscaling on below the Pro plan
// (w7/m429; render.com/docs/scaling: "Available only for Pro workspaces and
// higher") with PLAN_FEATURE_REQUIRED, params.feature "autoscaling". next is
// the settings the write would save, and current the App it changes, nil on
// create.
// Turning a policy off is always accepted, including a stale policy on a
// downgraded workspace. field names the authored field in the refusal (a
// Blueprint's "scaling"); empty for the API's own autoscaling settings.
//
// Enabling or changing autoscaling also passes the dunning gate, like Scale
// does: it hands future scale-ups to the autoscaler, which has no billing
// gate of its own and seeds above the running count at once, so a workspace
// under enforcement cannot grow spend via autoscaling while a manual scale-up
// is refused. The off and unchanged exemptions above return first, so a
// dunning workspace can still shed spend and its unchanged syncs keep
// applying; previews pass through BillingHiddenFromPreview.
func (s *Service) requireAutoscalingPlan(ctx context.Context, tenantID string, next *appv1alpha1.AutoscalingSpec, current *appv1alpha1.App, field string) error {
	if !autoscalingOn(next) {
		return nil
	}
	if err := s.RequirePlanFeatureAt(ctx, tenantID, field, core.FeatureAutoscaling); err != nil {
		return err
	}
	if current != nil && autoscalingOn(current.Spec.Autoscaling) && !autoscalingChanged(current.Spec.Autoscaling, *next) {
		return nil
	}
	return s.RequireBillingMutation(ctx, tenantID)
}

// freePlanMaintenanceError refuses a move to tier while the service holds a
// Maintenance Mode setting Free cannot have: Render offers Maintenance Mode,
// its custom page included, only on paid web services
// (render.com/docs/maintenance-mode), as validateMaintenanceEligibility does.
// Maintenance mode turned on, and a custom page URL stored with it off, each
// stop a move to Free with the way out (w5/m931).
func freePlanMaintenanceError(tier string, mode *appv1alpha1.MaintenanceModeSpec) error {
	switch {
	case tier != "free" || mode == nil:
		return nil
	case mode.Enabled:
		return fmt.Errorf("%w: disable maintenance mode before changing to the free plan", core.ErrBadRequest)
	case strings.TrimSpace(mode.URI) != "":
		return fmt.Errorf("%w: clear the custom maintenance page URL (maintenanceMode.uri) before changing to the free plan", core.ErrBadRequest)
	}
	return nil
}

// checkPlanPolicy resolves the requested Render plan to its tier and runs
// every refusal the request and the fetched service decide — type, disk,
// maintenance and downgrade. Its gates, billing and Free instance hours, are
// requirePlanGates', which a service patch judges only once every row has
// passed (w22/160). It returns the resolved tier so the setter writes exactly
// what was checked.
func checkPlanPolicy(a *appv1alpha1.App, plan string) (string, error) {
	// Static sites run no compute instance and have no compute plan
	// (w34-routine/057): refuse before tier/paused/billing checks so no
	// misleading compute-plan hint, payment gate, or plan_changed event fires.
	if a.Spec.Type == appv1alpha1.TypeStaticSite {
		return "", errStaticSitePlanNotApplicable
	}
	// Resolve the full catalog spelling family — bex tier ids ("pro-plus"),
	// Render's Blueprint space spellings ("pro plus") and spec ids — exactly
	// as create does (normalizeTierOrPlan), so an update refuses precisely
	// what a create refuses. An explicit empty plan stays unknown: only an
	// omitted create plan defaults the tier.
	tier, err := normalizeTierOrPlan(plan)
	if err != nil || plan == "" {
		return "", errUnknownPlanForType(a.Spec.Type, plan)
	}
	if err := errPausedTier(tier, a.Spec.Tier); err != nil {
		return "", err
	}
	// Paid-only types refuse a downgrade to free here, which is the SetPlan
	// half (dry-run included) of the create-time rule in normalizeTierForType
	// (ADR030 §7; private services added by w1/111, cron jobs by w8/048).
	if paidOnlyServiceType(a.Spec.Type) && !core.PaidPlan(tier) {
		return "", errFreePlanForType(a.Spec.Type)
	}
	if err := diskPlanError(a, tier); err != nil {
		return "", err
	}
	// The maintenance and downgrade refusals are pure functions of the
	// fetched service and the resolved tier, so they answer on their own
	// merits before the billing gate, as keyvalue's and postgres' SetPlan
	// order their downgrade refusal. Every check here judges every call,
	// same-tier included; only the billing gate exempts an unchanged tier.
	if err := freePlanMaintenanceError(tier, a.Spec.MaintenanceMode); err != nil {
		return "", err
	}
	if err := planDowngradeError(a, tier, plan); err != nil {
		return "", err
	}
	return tier, nil
}

// requirePlanGates is the move of a to tier (checkPlanPolicy's) through the
// billing gate and the Free instance hours. The billing gate fires on the
// tier change: naming the plan already in effect (any spelling) changes
// nothing — SetPlan records no plan_changed row on an equal pair — so it
// answers the current view under enforcement and with no card on file, as
// Scale's same-count gate and the datastore same-plan PATCH gates already do.
// The Free-hours lookup stays behind the gate: it reads the store, not only
// the fetched service.
func (s *Service) requirePlanGates(ctx context.Context, a *appv1alpha1.App, tier string) error {
	if tier != a.Spec.Tier {
		if err := s.RequirePlanBilling(ctx, a.Labels[core.LabelTenant], tier); err != nil {
			return err
		}
	}
	next := a.Spec
	next.Tier = tier
	return s.requireFreeHoursLeft(ctx, a.Labels[core.LabelTenant], next, a)
}

// checkMaintenanceMode validates the two-key object and returns it normalized.
// In a protected environment turning maintenance mode on or off is an Admin's,
// as on Render ("toggling maintenance mode", render.com/docs/projects; both
// ways since w4/725, as Resume is restricted beside Suspend); a URI-only edit
// toggles nothing.
func (s *Service) checkMaintenanceMode(ctx context.Context, a *appv1alpha1.App, in MaintenanceModeView) (MaintenanceModeView, error) {
	in.URI = strings.TrimSpace(in.URI)
	current := maintenanceModeView(a.Spec.MaintenanceMode)
	if current == in {
		return in, nil
	}
	if err := maintenancePendingPlanError(a, in); err != nil {
		return MaintenanceModeView{}, err
	}
	if err := s.validateMaintenanceMode(ctx, a, in); err != nil {
		return MaintenanceModeView{}, err
	}
	if in.Enabled != current.Enabled && !core.BlueprintSync(ctx) {
		if err := s.requireUnprotected(ctx, a, core.VerbToggleMaintenanceMode); err != nil {
			return MaintenanceModeView{}, err
		}
	}
	return in, nil
}

// maintenancePendingPlanError refuses a write that leaves Maintenance Mode on
// while a plan change waits for its deploy (w6/m609) and either side of it is
// Free (w5/m928, w6/m795's convention). Maintenance Mode takes effect at the
// save, with no deploy (render.com/docs/maintenance-mode: "Render immediately
// enables maintenance mode for the service"), so the plan the instances run
// (App.RunningTier) must be paid; and the next deploy applies the saved plan,
// so it must be paid too. Turning it off is never refused. A Blueprint sync
// that also deploys reaches validateMaintenanceMode alone: its deploy applies
// the plan it declares.
func maintenancePendingPlanError(a *appv1alpha1.App, mode MaintenanceModeView) error {
	running := a.RunningTier()
	if !mode.Enabled || running == a.Spec.Tier || effectiveType(a.Spec.Type) != appv1alpha1.TypeWebService {
		return nil
	}
	switch {
	case !core.PaidPlan(running) && core.PaidPlan(a.Spec.Tier):
		return fmt.Errorf("%w: maintenanceMode requires a paid web service plan; deploy the saved %s plan first", core.ErrBadRequest, planLabel(a.Spec.Tier))
	case !core.PaidPlan(a.Spec.Tier):
		return fmt.Errorf("%w: maintenanceMode requires a paid web service plan; the saved %s plan applies at the next deploy", core.ErrBadRequest, planLabel(a.Spec.Tier))
	}
	return nil
}

// probedSourceKey carries the exact source ApplyServicePatch's preflight
// already probed, so its apply pass does not repeat the two OUTBOUND calls
// checkSourcePatch makes — the registry-credential resolve and the GitHub
// repository check.
//
// Every other check in the table is local arithmetic, so running it in both
// passes costs nothing. These two are calls to someone else's API: repeating
// them would double the latency of every source change and double the load bex
// puts on that API, for an answer taken microseconds earlier in the same
// request.
//
// The marker carries the resolved source ITSELF rather than the service id, so
// the skip is gated on value equality: the probes are reused only for a source
// byte-identical to the one that was probed. An id would have had to be matched
// against the App, and the caller-supplied id, `metadata.name` and the two name
// labels are four different spellings of "which service" — guessing among them
// is how this skip silently stopped firing in review.
type probedSourceKey struct{}

func withProbedSource(ctx context.Context, probed sourceFields) context.Context {
	return context.WithValue(ctx, probedSourceKey{}, probed)
}

// probedSource is the source the preflight probed when it is next, carrying
// what the probes learned (the repository's GitHub id and, on a repo switch
// with no explicit branch, the resolved default branch).
func probedSource(ctx context.Context, next sourceFields) (sourceFields, bool) {
	probed, ok := ctx.Value(probedSourceKey{}).(sourceFields)
	branchMatch := probed.resolveDefaultBranch == next.resolveDefaultBranch &&
		(next.resolveDefaultBranch || probed.branch == next.branch)
	same := ok && probed.repo == next.repo && probed.image == next.image &&
		branchMatch &&
		sameStringPtr(probed.registryCredentialID, next.registryCredentialID)
	return probed, same
}

// linksNativeBuildSource reports whether a deploys a native build source's
// builds, whose start command the build bakes into its image; a Docker or image
// source's is a Docker Command (w3/069). A carrier that cannot be read counts
// as native, so a source switch drops the command rather than run it on an
// image it was not written for.
func (s *Service) linksNativeBuildSource(ctx context.Context, a *appv1alpha1.App) bool {
	if a.Spec.BuildSource == nil {
		return false
	}
	carrier, err := s.linkedCarrier(ctx, a)
	if err != nil {
		log.Printf("apps: %v; treating its command as a native one", err)
		return true
	}
	return buildSourceNative(carrier.Spec)
}

// checkSourcePatch folds patch onto a's current source and runs every gate
// SetSourceAndRegistryCredential owes before its first write: the owner match,
// the protected-environment guard, per-field validation, and — only when the
// resolved source actually moves — the registry-credential and repository
// reachability probes. It returns the resolved source and whether it changed,
// so the setter reuses the same answer rather than recomputing it.
func (s *Service) checkSourcePatch(ctx context.Context, a *appv1alpha1.App, patch sourcePatch) (sourceFields, bool, error) {
	if patch.ImageOwnerID != nil {
		ownerID := strings.TrimSpace(*patch.ImageOwnerID)
		if ownerID != "" && ownerID != a.Labels[core.LabelTenant] {
			return sourceFields{}, false, fmt.Errorf("%w: image.ownerId does not match the service owner", core.ErrBadRequest)
		}
	}
	// A protected environment guards what the service RUNS, not only whether it
	// runs (w4/m126). Placed before resolveSourcePatch's own no-op return, so a
	// caller cannot learn whether a change would have applied by watching which
	// error comes back.
	if verb := protectedSourceVerb(patch); verb != "" {
		if err := s.requireUnprotected(ctx, a, verb); err != nil {
			return sourceFields{}, false, err
		}
	}
	next, err := resolveSourcePatch(a, patch)
	if err != nil {
		return sourceFields{}, false, err
	}
	if next.repo == a.Spec.Repo &&
		next.image == a.Spec.Image &&
		next.branch == a.Spec.Branch &&
		sameStringPtr(next.registryCredentialID, a.Spec.RegistryCredentialID) {
		return next, false, nil
	}
	next.nativeLink = s.linksNativeBuildSource(ctx, a)
	if probed, ok := probedSource(ctx, next); ok {
		probed.nativeLink = next.nativeLink
		return probed, true, nil
	}
	probe := a.DeepCopy()
	next.applyTo(probe)
	if err := s.validateExternalRegistryCredential(ctx, probe); err != nil {
		return sourceFields{}, false, err
	}
	if next.repo != "" && next.repo != a.Spec.Repo && s.GitHub != nil {
		defaultBranch, repoID, err := s.GitHub.ValidateRepo(ctx, s.AppWorkspace(ctx, a), next.repo)
		if err != nil {
			return sourceFields{}, false, err
		}
		next.githubRepoID = repoID
		if next.resolveDefaultBranch {
			if err := useRepositoryDefaultBranch(&probe.Spec, defaultBranch); err != nil {
				return sourceFields{}, false, err
			}
			next.branch = probe.Spec.Branch
		}
	}
	return next, true, nil
}

// serviceAllowListInputs is core.ResolveAllowListInputs for a service. The
// flat CIDR form reads ["0.0.0.0/0"] for a service nobody restricted and
// cannot carry descriptions, so writing back what it read is Render's default
// rule (core.ServiceAllowListFromCIDRs), not a rule saved as written (w8/284).
func serviceAllowListInputs(args core.AllowListArgs, entries []core.IPAllowListEntry, entriesSet bool, cidrs []string, cidrsSet bool) ([]core.IPAllowListEntry, error) {
	if cidrsSet {
		flat := core.ProvidedAllowList(core.ServiceAllowListFromCIDRs(cidrs))
		// Alone, or beside the entries it was read with.
		if !entriesSet || slices.Equal(entries, flat) {
			return flat, nil
		}
	}
	return core.ResolveAllowListInputs(args, entries, entriesSet, cidrs, cidrsSet)
}

// serviceAllowListPatch is serviceAllowListInputs in update_service's pointer
// shape, where nil means unchanged.
func serviceAllowListPatch(entries *[]core.IPAllowListEntry, cidrs *[]string) (*[]core.IPAllowListEntry, error) {
	if cidrs != nil {
		flat := core.ProvidedAllowList(core.ServiceAllowListFromCIDRs(*cidrs))
		// Alone, or beside the entries it was read with: a bad entry is
		// refused as ipAllowListCidrs' before the flat form becomes a rule.
		if entries == nil || slices.Equal(*entries, flat) {
			if _, err := core.ResolveAllowListPatch(nil, cidrs); err != nil {
				return nil, err
			}
			return &flat, nil
		}
	}
	return core.ResolveAllowListPatch(entries, cidrs)
}
