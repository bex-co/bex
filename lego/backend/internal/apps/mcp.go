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
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/robfig/cron/v3"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/github"
	"github.com/bex-co/bex/lego/backend/internal/mcputil"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"

	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Shared MCP input-schema enum vocabularies for service create tools. Each is
// a superset of Render's pinned render-mcp-server enum that preserves
// documented bex extensions (runtime "image", hyphenated tier IDs).
var (
	// MCPCreateRuntimes is the runtime enum create_web_service and
	// create_cron_job list: Render's and bex's image. The schema the SDK
	// checks declares none, as Render's tools forward runtime to the REST
	// create, whose refusal checkMCPRuntime relays (api.mcpForwardedEnums,
	// w6/423).
	MCPCreateRuntimes = mcputil.MergeEnums([]string{"docker", "image"}, nativeRuntimes)
	mcpComputePlans   = mcputil.MergeEnums(
		tiers.Compute.RenderPlans(),
		tiers.Compute.IDs(),
		// Render's Blueprint space spellings ("pro plus"), which the Service
		// accepts (normalizeTierOrPlan) — one source (tiers.SpaceVariants)
		// with the REST-accepted family, so the schema cannot drift apart.
		tiers.SpaceVariants(tiers.Compute.RenderPlans()),
		[]string{
			"0.5c-512mb", "1c-2g", "2c-4g", "2c-8g", "2c-16g",
			"4c-8g", "4c-16g", "4c-32g", "8c-16g", "8c-32g", "8c-64g",
			"12c-24g", "12c-48g", "12c-96g",
		},
	)
	mcpComputeCreateSchemaOpts = []mcputil.SchemaOption{
		mcputil.PropEnum("plan", mcpComputePlans...),
		// autoDeploy, region and runtime declare no enum here: Render's
		// create tools forward them to the REST create, whose refusals
		// checkMCPAutoDeploy, checkMCPRegion and checkMCPRuntime relay, and
		// tools/list shows the enums (api.mcpForwardedEnums, w6/415, w6/423).
		mcputil.NullableProps("envVars"),
		mcputil.NullableEnvVarValue("envVars"),
	}
)

// mcp.go is the MCP fragment for services. Tool names track Render's official
// MCP server (render-oss/render-mcp-server): list_services / get_service are 1:1,
// suspend_service and resume_service answer Render's contract
// (mcp_suspension.go, w5/m774), and restart_service, scale_service and
// delete_service are bex extensions named after Render's REST verbs. Every tool
// delegates to the same Service method REST/GraphQL call, so the three surfaces
// cannot drift.

// serviceArgs is the shared single-service argument. Render's tools key on
// `serviceId` (see get_service); for bex that id is the minted srv-… id
// (opaque, round-tripped from list_services; legacy hand-applied CRs fall
// back to the App name — w1/m46).
type serviceArgs struct {
	ServiceID string `json:"serviceId" jsonschema:"the service id (srv-…, or crn-… for a cron job), as returned by list_services"`
}

// listServicesArgs takes Render's includePreviews (w4/660), type and mode
// (render-mcp-server #297, w5/205). bex has no preview services
// (.pm/DO_NOT_DO.md), so either includePreviews value returns the same list.
type listServicesArgs struct {
	IncludePreviews bool   `json:"includePreviews,omitempty" jsonschema:"accepted for compatibility with Render's MCP server; bex has no preview services, so the list is the same either way"`
	Type            string `json:"type,omitempty" jsonschema:"Return only services of this type."`
	Mode            string `json:"mode,omitempty" jsonschema:"compact returns only id, name and type, and is recommended unless you need every service's full configuration. full returns each service's whole configuration. Defaults to full."`
}

// mcpListServicesTypes is list_services' type enum: Render's five service
// types (#297), the values REST's ?type= filter compares.
var mcpListServicesTypes = []string{
	appv1alpha1.TypeWebService, appv1alpha1.TypeStaticSite, appv1alpha1.TypePrivateService,
	appv1alpha1.TypeBackgroundWorker, appv1alpha1.TypeCronJob,
}

// compactService is list_services' mode=compact item, Render's compactService.
type compactService struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"`
}

// scaleArgs is scale_service's input — the desired running instance count,
// keyed on numInstances like Render's REST/GraphQL surfaces.
type scaleArgs struct {
	ServiceID    string `json:"serviceId" jsonschema:"the service id, as returned by list_services"`
	NumInstances int32  `json:"numInstances" jsonschema:"the desired number of running instances (1-100)"`
}

// updateServiceArgs is update_service's input: the patch-shaped fold of the
// eighteen per-field service setters w1/m71 retired (set_root_directory,
// set_branch, set_build_command, …). Every settable field is a POINTER, and the
// pointer is the whole contract:
//
//   - absent  => that setting is not touched at all (no write, no build, no roll)
//   - present => that setting is written to exactly this value, INCLUDING the
//     empty value, which is how each old setter cleared a field
//
// Argument names mirror PATCH /v1/services/{id}, and both surfaces reduce to
// the one ordered op table (ApplyServicePatch, settings.go, w1/m78), so the
// same combination behaves identically on both — structurally, now that MCP
// no longer has one tool per field.
//
// This family is a bex invention throughout: upstream ships no update tools for
// any of these fields, and REMOVED its placeholder update_web_service /
// update_static_site / update_cron_job in #89 (2026-07-23) rather than making
// them work. The parity pin classifies update_service as Extension — see
// internal/api/mcp_parity_ledger_test.go.
type updateServiceArgs struct {
	ServiceID   string  `json:"serviceId" jsonschema:"the service id (srv-…, or crn-… for a cron job), as returned by list_services"`
	DisplayName *string `json:"displayName,omitempty" jsonschema:"the service's name, kept exactly as sent and never empty; its id, slug and URL stay as they are"`
	// Plan is a BILLING change: the next deploy resizes the instances, and the
	// workspace is charged at the new rate from then (w6/m609). Folded from
	// update_service_plan (w1/m74) because REST carries it in the same PATCH
	// body; the payment and plan-billing gates in the Service layer are
	// unchanged by the fold.
	Plan *string `json:"plan,omitempty" jsonschema:"the instance plan/size, e.g. starter, standard, pro, pro_plus, pro_max (pro_ultra is temporarily unavailable: INSTANCE_TYPE_UNAVAILABLE). Changing it resizes the service's instances and CHANGES WHAT THE WORKSPACE IS BILLED, both from the next deploy. Moving a paid service to free clears its preDeployCommand, which is available only on paid plans. Pass dryRun:true to preview it without any writes"`
	// DryRun mirrors PATCH /v1/services/{id}: the whole patch's checks with zero
	// writes, answered with the service as the patch would leave it (w5/m116).
	DryRun bool `json:"dryRun,omitempty" jsonschema:"if true, check the whole update and return the service as it would leave it, without any writes (zero side effects)"`
	// IdleTTLSeconds stays in the closed input schema only so a positive value
	// gets the same 400 REST and GraphQL give, not a schema error, and an
	// echoed 0 still works (w1/m1124). get_service no longer returns it.
	IdleTTLSeconds          *int32                   `json:"idleTTLSeconds,omitempty" jsonschema:"deprecated: only 0 is accepted. A free web service spins down after a fixed 15 minutes without inbound traffic, as on Render, and the window cannot be changed; any other value is refused"`
	PublishPath             *string                  `json:"publishPath,omitempty" jsonschema:"static sites only: the built output directory served as the site root, e.g. dist, build, or public"`
	Schedule                *string                  `json:"schedule,omitempty" jsonschema:"cron jobs only: the 5-field crontab expression, e.g. '0 0 * * *'"`
	Command                 *string                  `json:"command,omitempty" jsonschema:"cron jobs only: the command each run executes. On a repo-backed native-runtime cron it runs in Bash, as startCommand does, and the next run uses it without a deploy; empty falls back to the start command the build carries. On a Docker or prebuilt-image cron — and a build-source-linked one, which carries no repo — it overrides the image's command through /bin/sh and waits for the next deploy; empty runs the image's own. A cron linked to a native-runtime build source keeps one: empty is refused. Do not combine with startCommand, which sets the same command"`
	Repo                    *string                  `json:"repo,omitempty" jsonschema:"Git repository URL to build from. Setting it switches an image-backed service to Git and clears the image; mutually exclusive with image"`
	Image                   *string                  `json:"image,omitempty" jsonschema:"prebuilt OCI image to deploy. Setting it switches a Git-backed service to an image and clears the repository; mutually exclusive with repo"`
	Branch                  *string                  `json:"branch,omitempty" jsonschema:"the Git branch to build and deploy (requires a repo-backed service; non-empty values are refused on prebuilt-image services); empty restores the default (the new repository's default branch on a repo switch, or main on the same repo)"`
	RegistryCredentialID    *string                  `json:"registryCredentialId,omitempty" jsonschema:"stored private-registry credential id to bind to an image-backed service or Dockerfile build; empty clears the binding"`
	RootDir                 *string                  `json:"rootDir,omitempty" jsonschema:"subdirectory of the repo to build from (monorepo support); empty builds from the repo root. Triggers a fresh build scoped to that subdirectory"`
	Runtime                 *string                  `json:"runtime,omitempty" jsonschema:"Render runtime to move a repo-backed service to: docker, elixir, go, node, python, ruby, or rust. A native runtime needs its startCommand (send buildCommand and startCommand with the switch from docker); a move to docker drops the native build command, and a move off docker drops dockerfilePath and dockerContext. Not for a static site, a prebuilt image, or a service linked to a build source"`
	BuildCommand            *string                  `json:"buildCommand,omitempty" jsonschema:"the build command (e.g. npm run build) for static sites and native-runtime services; empty clears it, and the build then runs none. Refused on a service linked to a build source, which provides the build"`
	StartCommand            *string                  `json:"startCommand,omitempty" jsonschema:"the command used to start the service — Render's Docker Command for a Docker service, Start Command for a native runtime; empty restores the image default where supported. A service linked to a native-runtime build source keeps one: empty is refused. On a cron job send this or command, not both"`
	DockerfilePath          *string                  `json:"dockerfilePath,omitempty" jsonschema:"path to the Dockerfile relative to rootDir; empty restores Dockerfile. Triggers a fresh build"`
	DockerContext           *string                  `json:"dockerContext,omitempty" jsonschema:"Docker build context directory relative to rootDir; empty restores the default (rootDir itself). Docker builds only. Triggers a fresh build"`
	HealthCheckPath         *string                  `json:"healthCheckPath,omitempty" jsonschema:"HTTP path the platform GETs to decide whether an instance is ready for traffic and still healthy; must start with /. Empty CLEARS the path, switching the service to a TCP check that only verifies the process is listening — the right choice for a service with no cheap 2xx route. Probed every 10s, so point it at a cheap endpoint. web_service only: any other type refuses a path (a private_service gets the default TCP check), and empty clears one"`
	PreDeployCommand        *string                  `json:"preDeployCommand,omitempty" jsonschema:"a command run to completion against the new revision's image before it serves traffic (typically a database migration); a non-zero exit fails the deploy and leaves the previous revision serving. Empty clears the step. No effect on cron_job or static_site"`
	Port                    *int32                   `json:"port,omitempty" jsonschema:"do not send: a service has no port setting, as on Render. To change the port, set the service's PORT environment variable with update_env_vars and deploy. Only two values are accepted, for services given a port before this was removed: the port the service already has, which changes nothing, and 0, which clears that port"`
	MaxShutdownDelaySeconds *int32                   `json:"maxShutdownDelaySeconds,omitempty" jsonschema:"maximum seconds to wait after SIGTERM before SIGKILL (1-300; default 30); web, private, and background-worker services. A service with a disk keeps 30, as on Render, and refuses any other value"`
	AutoDeploy              *bool                    `json:"autoDeploy,omitempty" jsonschema:"true = a signed git push to the tracked branch redeploys (Render's Auto-Deploy); false = only explicit deploys. Setting it does not itself redeploy"`
	AutoDeployTrigger       *string                  `json:"autoDeployTrigger,omitempty" jsonschema:"Render's Auto-Deploy enum: off, commit (deploy on push), or checksPass (deploy a pushed commit once all its GitHub checks pass; needs the GitHub App's Checks: read). Can't be sent with autoDeploy, as on Render's API"`
	BuildFilter             *buildFilterArg          `json:"buildFilter,omitempty" jsonschema:"Render's Build Filters: repository-root-relative globs (paths/ignoredPaths) deciding whether a git push triggers an auto-deploy; ignored wins over included. Pass empty paths and ignoredPaths to clear the filter"`
	NotifyOnFail            *string                  `json:"notifyOnFail,omitempty" jsonschema:"deploy-failure notification override: default (defer to each member's own preference), notify (always email every member on a failed deploy), or ignore (never email anyone for this service). Governs failure mail only; mutually exclusive with notificationsToSend"`
	NotificationsToSend     *string                  `json:"notificationsToSend,omitempty" jsonschema:"service notification policy: default (inherit workspace/member preferences, failure-only), failure, all, or none; mutually exclusive with notifyOnFail"`
	MaintenanceMode         *maintenanceModeArg      `json:"maintenanceMode,omitempty" jsonschema:"take a web service offline behind an interstitial page without suspending it — its instances keep running, every host answers 503. web_service only"`
	RenderSubdomainPolicy   *string                  `json:"renderSubdomainPolicy,omitempty" jsonschema:"enabled (the platform subdomain bex gave the service serves it) or disabled (that subdomain stops serving; only custom domains serve it — requires at least one custom domain first)"`
	IPAllowList             *[]core.IPAllowListEntry `json:"ipAllowList,omitempty" jsonschema:"replaces the inbound allowlist for a web service or static site with these {cidrBlock, description} entries; [] blocks every public request, and Render's default rule {cidrBlock: 0.0.0.0/0, description: everywhere} allows all again. An app connected with OAuth is refused rules that let in more addresses: the person sets those in the bex dashboard or CLI"`
	IPAllowListCidrs        *[]string                `json:"ipAllowListCidrs,omitempty" jsonschema:"the plain-CIDR-string form of ipAllowList, for callers with no descriptions to keep; setting both to conflicting values is rejected"`
	Autoscaling             *autoscalingArg          `json:"autoscaling,omitempty" jsonschema:"enable or update autoscaling: the platform holds the target utilization by changing the instance count within [minInstances, maxInstances]. Needs a paid compute plan and a Pro workspace plan or higher (PLAN_FEATURE_REQUIRED below Pro). Use disable_autoscaling to turn it off"`
	Confirm                 string                   `json:"confirm,omitempty" jsonschema:"accepted for compatibility and ignored: no phrase is needed in a protected environment, where only a workspace Admin may change maintenanceMode or the IP allowlist"`

	// PreviewNotificationsEnabled is the rest of Render's per-service
	// notification override (w9/112), beside notificationsToSend.
	PreviewNotificationsEnabled *string `json:"previewNotificationsEnabled,omitempty" jsonschema:"whether the service's preview environments notify: default or false. bex has no preview environments, so the value is only kept and read back; true is refused"`

	// CacheProfile is Render's serviceDetails.cache.profile, the one setting
	// update_service lacked (w2/m1038).
	CacheProfile *string `json:"cacheProfile,omitempty" jsonschema:"edge caching profile of a paid web service, as Render's serviceDetails.cache.profile: no-cache (off), origin-controlled (cache what the origin marks cacheable) or origin-controlled-all (cache every response the origin allows, static and dynamic). Takes effect without a deploy"`
}

// autoscalingArg is the autoscaling object update_service accepts. It is the
// same shape set_autoscaling took as flat arguments; nesting it keeps the
// enable/update verb distinguishable from a field write in one patch call.
type autoscalingArg struct {
	MinInstances          int32  `json:"minInstances" jsonschema:"minimum running instances (1-100)"`
	MaxInstances          int32  `json:"maxInstances" jsonschema:"maximum running instances (1-100; must be ≥ minInstances)"`
	TargetCPUPercent      *int32 `json:"targetCPUPercent,omitempty" jsonschema:"target average CPU utilization % of tier limit (1-90); required if targetMemoryPercent is absent"`
	TargetMemoryPercent   *int32 `json:"targetMemoryPercent,omitempty" jsonschema:"target average memory utilization % of tier limit (1-90); required if targetCPUPercent is absent"`
	DisabledCPUPercent    *int32 `json:"disabledCPUPercent,omitempty" jsonschema:"CPU percentage to save while the CPU target is off (0-90, 0 clears); ignored when targetCPUPercent is set"`
	DisabledMemoryPercent *int32 `json:"disabledMemoryPercent,omitempty" jsonschema:"memory percentage to save while the memory target is off (0-90, 0 clears); ignored when targetMemoryPercent is set"`
}

func (a *autoscalingArg) toRequest() *SetAutoscalingRequest {
	if a == nil {
		return nil
	}
	return &SetAutoscalingRequest{
		MinInstances: a.MinInstances, MaxInstances: a.MaxInstances,
		TargetCPUPercent: a.TargetCPUPercent, TargetMemoryPercent: a.TargetMemoryPercent,
		DisabledCPUPercent: a.DisabledCPUPercent, DisabledMemoryPercent: a.DisabledMemoryPercent,
	}
}

// buildFilterArg is Render's Build Filters object, shared by update_service and
// create_web_service: repository-root-relative globs deciding whether a git push
// triggers an auto-deploy. Patterns support *, **, ?, and [class] wildcards.
type buildFilterArg struct {
	Paths        []string `json:"paths,omitempty" jsonschema:"include globs (e.g. 'src/**'); a push deploys only when a changed file matches one, even outside rootDir — empty means every path under rootDir is included"`
	IgnoredPaths []string `json:"ignoredPaths,omitempty" jsonschema:"exclude globs (e.g. 'docs/**'); a changed file matching one never triggers a deploy, even if it also matches paths"`
}

// toView converts the tool arg to the neutral view; a nil receiver (absent arg)
// projects as nil so create leaves the filter unset.
func (a *buildFilterArg) toView() *BuildFilterView {
	if a == nil {
		return nil
	}
	return &BuildFilterView{Paths: a.Paths, IgnoredPaths: a.IgnoredPaths}
}

// maintenanceModeArg is Render's maintenanceMode object, shared by
// update_service and create_web_service (docs/render-artifacts/
// maintenance-mode.md): web_service only.
type maintenanceModeArg struct {
	Enabled bool   `json:"enabled" jsonschema:"true takes every host this service serves offline behind an interstitial page (its instances keep running); false restores normal serving"`
	URI     string `json:"uri,omitempty" jsonschema:"an absolute http(s) URL to a custom maintenance page, fetched and served in place of the default page; empty uses the default page"`
}

// toView converts the tool arg to the neutral view; a nil receiver (absent
// arg) projects as nil so create leaves maintenanceMode unset (disabled).
func (a *maintenanceModeArg) toView() *MaintenanceModeView {
	if a == nil {
		return nil
	}
	return &MaintenanceModeView{Enabled: a.Enabled, URI: a.URI}
}

// createWebServiceArgs is create_web_service's input — Render's MCP tool name.
// name/repo/branch/plan/envVars track Render's tool; image/replicas are bex
// extensions (Render's tool is git-only and has no replicas), and port is
// refused (w1/m1203). One of
// repo/image is required. Runtime/buildCommand/startCommand use Render's native
// contract and dockerfilePath/dockerContext/dockerCommand its docker one
// (upstream bc94f8d, w1/118); builder and image are bex extensions. region is
// Render's argument, checked and recorded like every other create surface
// (w8/152, ADR128).
type createWebServiceArgs struct {
	EnvironmentID        *string         `json:"environmentId,omitempty" jsonschema:"an environment id (evm-...) in the target workspace; assignment also joins its project; an empty value is refused"`
	Name                 string          `json:"name" jsonschema:"A unique name for your service. This will be used to generate the service's URL if it is public."`
	Type                 string          `json:"type,omitempty" jsonschema:"service type: web_service (default), private_service, or background_worker. Use create_cron_job for a cron_job"`
	Repo                 *string         `json:"repo,omitempty" jsonschema:"git repository URL to build from (build-from-git); omit if using image or buildSourceId"`
	Image                string          `json:"image,omitempty" jsonschema:"a prebuilt OCI image to run directly; omit if using repo or buildSourceId"`
	BuildSourceID        string          `json:"buildSourceId,omitempty" jsonschema:"an existing build source id (bds-...) to build and deploy from; omit repo, branch, image, runtime, buildCommand, rootDir, buildFilter, dockerfilePath, dockerContext, and registryCredentialId when set. Native-runtime build sources require startCommand; Docker/image build sources refuse startCommand and accept optional dockerCommand"`
	RegistryCredentialID *string         `json:"registryCredentialId,omitempty" jsonschema:"stored registry credential id for a private prebuilt image or Dockerfile FROM; omit to pull anonymously, since no credential is chosen for you"`
	Branch               string          `json:"branch,omitempty" jsonschema:"branch to track when building from a repo; omitted or empty, the repository's default branch"`
	RootDir              *string         `json:"rootDir,omitempty" jsonschema:"subdirectory of the repo to build from, for monorepos, relative to the repository root and not starting with / (omit for the repo root)"`
	BuildFilter          *buildFilterArg `json:"buildFilter,omitempty" jsonschema:"Render's Build Filters: glob patterns (paths/ignoredPaths) gating git-push auto-deploys; omit for no filter"`
	Runtime              *string         `json:"runtime,omitempty" jsonschema:"Render runtime: node, python, go, rust, ruby, elixir, docker, or image (a prebuilt OCI image — a bex extension, pass it with image and no repo); omit when using buildSourceId"`
	// buildCommand/startCommand stay optional in the JSON Schema so runtime
	// docker, runtime image, buildSourceId and builder are not deadlocked
	// (w4/114). For any other runtime (MCPRuntimeTakesNativeCommands),
	// checkNativeCommands requires both as Render's validatedNativeCommands
	// does (w37/022, w6/423): pointers
	// distinguish absent (refused with Render's sentence) from "" (accepted,
	// running no build command on native builds per w6/m782).
	BuildCommand            *string                 `json:"buildCommand,omitempty" jsonschema:"command used to build a native-runtime service; required for a native runtime (pass an empty string to run no build command). Ignored when runtime is 'docker', as on Render; refused for runtime image and for builder dockerfile or buildpack, whose builds run no build command"`
	StartCommand            *string                 `json:"startCommand,omitempty" jsonschema:"command used to start the service; required for a native runtime. Ignored when runtime is 'docker', as on Render: the Dockerfile's command runs unless dockerCommand is set. For runtime image it overrides the image's command (or pass dockerCommand)"`
	DockerfilePath          string                  `json:"dockerfilePath,omitempty" jsonschema:"path to the Dockerfile, relative to rootDir, for a Dockerfile build: runtime docker, or no runtime with builder auto or dockerfile; ignored for a native runtime, as on Render (default Dockerfile)"`
	DockerContext           string                  `json:"dockerContext,omitempty" jsonschema:"Docker build context directory, relative to rootDir, for a Dockerfile build: runtime docker, or no runtime with builder auto or dockerfile; ignored for a native runtime, as on Render (default: rootDir itself)"`
	DockerCommand           string                  `json:"dockerCommand,omitempty" jsonschema:"overrides the image's startup command; omitted or empty uses the image's ENTRYPOINT and CMD. Applies when runtime is 'docker' or 'image', or to a Dockerfile builder; ignored for a native runtime or buildpacks. Do not combine with startCommand, except with runtime docker, which ignores startCommand"`
	Builder                 string                  `json:"builder,omitempty" jsonschema:"repo build strategy: auto (default), buildpack, or dockerfile"`
	Region                  *string                 `json:"region,omitempty" jsonschema:"Render region (frankfurt, ohio, oregon, singapore, virginia); defaults to frankfurt. Accepted for Render compatibility; bex runs every resource in its data center in Falkenstein, Germany. The service reads back the region it was created in; a region partitions nothing, so it reaches and is reached over the private network by every resource of its environment, whatever region each names. Any other value is refused"`
	Plan                    string                  `json:"plan,omitempty" jsonschema:"instance plan, e.g. free, starter, standard, pro, pro_plus, pro_max (pro_ultra is temporarily unavailable: INSTANCE_TYPE_UNAVAILABLE; defaults to free for web_service matching Render's MCP tool; a background_worker or private_service is paid-only, defaults to starter, and rejects free)"`
	EnvVars                 []envVarInput           `json:"envVars,omitempty" jsonschema:"literal (non-secret) environment variables to set on the service"`
	SecretFiles             []secretFileInput       `json:"secretFiles,omitempty" jsonschema:"secret files mounted under /etc/secrets from first boot"`
	AutoDeploy              *string                 `json:"autoDeploy,omitempty" jsonschema:"redeploy on a git push to the branch: yes or no (default yes for a repo)"`
	NotifyOnFail            string                  `json:"notifyOnFail,omitempty" jsonschema:"deploy-failure notification override: default (defer to each member's own preference), notify (always email every member), or ignore (never email anyone for this service); default if omitted"`
	HealthCheckPath         *string                 `json:"healthCheckPath,omitempty" jsonschema:"HTTP path the platform GETs to decide whether an instance is ready for traffic and still healthy; must start with /, and an empty string is refused as on Render; omit it for the default TCP check that only verifies the process is listening. web_service only: any other type refuses a path (a private_service gets the default TCP check)"`
	MaxShutdownDelaySeconds *int32                  `json:"maxShutdownDelaySeconds,omitempty" jsonschema:"maximum seconds to wait after SIGTERM before SIGKILL (1-300; default 30). Attaching a disk returns it to 30: a service with a disk keeps the default, as on Render"`
	PreDeployCommand        string                  `json:"preDeployCommand,omitempty" jsonschema:"a command run to completion against the new image before it serves traffic (Render's Pre-Deploy Command, e.g. a DB migration); a non-zero exit fails the deploy"`
	MaintenanceMode         *maintenanceModeArg     `json:"maintenanceMode,omitempty" jsonschema:"Render's maintenanceMode object at create time; web_service only, omit for disabled"`
	Port                    int32                   `json:"port,omitempty" jsonschema:"do not send: a port is refused, as Render has no port setting. A service that listens on a port other than the default 10000 names it in a PORT environment variable (envVars)"`
	Replicas                *int32                  `json:"replicas,omitempty" jsonschema:"desired running instances, 1-100 (default 1)"`
	DryRun                  bool                    `json:"dryRun,omitempty" jsonschema:"if true, return the resolved spec preview without any writes — zero side effects"` // w2/m29
	IPAllowList             []string                `json:"ipAllowList,omitempty" jsonschema:"CIDR blocks to restrict inbound HTTP to (e.g. '203.0.113.0/24'); omit to leave the service open to all source IPs (Render default); [] blocks every public request. Only applies to web_service and static_site."`
	IPAllowListEntries      []core.IPAllowListEntry `json:"ipAllowListEntries,omitempty" jsonschema:"description-preserving allowlist entries as {cidrBlock, description}; use instead of ipAllowList"`
}

type listCronJobRunsArgs struct {
	ServiceID string `json:"serviceId" jsonschema:"the cron job service id (starts with crn-), as returned by list_services"`
	Limit     *int   `json:"limit,omitempty" jsonschema:"page size, 1-100 (default 10)"`
	Cursor    string `json:"cursor,omitempty" jsonschema:"resume after this cursor; omit for the first page"`
}

type cronJobRunArgs struct {
	ServiceID string `json:"serviceId" jsonschema:"the cron job service id (starts with crn-), as returned by list_services"`
	RunID     string `json:"runId" jsonschema:"the crr- run id, as returned by list_cron_job_runs"`
}

// runCronJobArgs is Render's run_cron_job input (render-mcp-server #268).
type runCronJobArgs struct {
	ServiceID       string `json:"serviceId" jsonschema:"the cron job service id (starts with crn-), as returned by list_services"`
	CancelActiveRun bool   `json:"cancelActiveRun,omitempty" jsonschema:"whether to cancel a run already in progress so the new run can start. Defaults to false, which refuses and names the run in progress. Set it to true only after the user agrees to cancel that run; canceling can leave the job's work half done"`
}

// runCronJobResult is Render's run_cron_job answer (its CronJobRunResult):
// the new run, and the run it canceled when one was in progress. Render's
// warning is never set: bex's new run is readable, and so refused by the next
// call, the moment this returns.
type runCronJobResult struct {
	Run         renderCronJobRun  `json:"run"`
	CanceledRun *activeCronJobRun `json:"canceledRun,omitempty"`
}

// activeCronJobRun is Render's ActiveCronJobRun. startedAt is omitted for a
// run canceled before its Job started, where Render's (which only sees
// started runs) always carries one.
type activeCronJobRun struct {
	ID        string `json:"id"`
	StartedAt string `json:"startedAt,omitempty"`
}

// cancelCronJobRunArgs is Render's cancel_cron_job_run input, plus bex's
// optional runId.
type cancelCronJobRunArgs struct {
	ServiceID string  `json:"serviceId" jsonschema:"the cron job service id (starts with crn-), as returned by list_services"`
	RunID     *string `json:"runId,omitempty" jsonschema:"bex extension: the crr- id of one pending run to cancel, as returned by list_cron_job_runs. Omit it to cancel the run in progress, as on Render; an empty value is refused"`
}

// cancelCronJobRunResult is Render's {serviceId, canceled} answer, plus the
// canceled run (a bex extension).
type cancelCronJobRunResult struct {
	ServiceID string           `json:"serviceId"`
	Canceled  bool             `json:"canceled"`
	Run       renderCronJobRun `json:"run"`
}

type listCronJobRunsResult struct {
	CronJobRuns []renderCronJobRun `json:"cronJobRuns"`
	Cursor      string             `json:"cursor"`
}

// errNoRuntime is Render's refusal when create_web_service or create_cron_job
// omits runtime and sends no bex stand-in (buildSourceId, image, builder),
// matching render-oss/render-mcp-server pkg/service/tools.go (w9/m798 / w31/525).
var (
	errNoRuntime      = core.BadRequestSentence("required parameter not present: runtime")
	errNoBuildCommand = core.BadRequestSentence("required parameter not present: buildCommand")
	errNoStartCommand = core.BadRequestSentence("required parameter not present: startCommand")
)

// MCPRuntimeTakesNativeCommands reports whether a create_web_service or
// create_cron_job call that sends runtime beside bex's stand-ins for one
// (buildSourceId, image, builder) must send buildCommand and startCommand
// too. Render's handler requires them for every runtime but docker, compared
// as sent, a runtime outside Render's or a blank one included
// (validatedWebServiceRuntimeDetails at the pin, w6/423). bex's image runtime
// takes neither, nor does a build source, nor a blank runtime beside a
// stand-in, which reads as one left out (w4/114, mcpSentRuntime).
func MCPRuntimeTakesNativeCommands(runtime, buildSourceID, image, builder string) bool {
	if strings.TrimSpace(buildSourceID) != "" || mcpSentRuntime(&runtime, buildSourceID, image, builder) == nil {
		return false
	}
	return runtime != "docker" && runtime != "image"
}

// mcpSentRuntime is the runtime a create tool's call names: nil when it sends
// none, or a blank one beside a bex stand-in (buildSourceId, image, builder),
// which then stands in for it, as a client that always sends the runtime
// Render's schema requires may (createBuildInputs) and as on REST.
func mcpSentRuntime(runtime *string, buildSourceID, image, builder string) *string {
	if runtime != nil && strings.TrimSpace(*runtime) == "" && runtimeStandIn(buildSourceID, image, builder) {
		return nil
	}
	return runtime
}

// runtimeStandIn reports whether a create tool's call sends a bex stand-in for
// a runtime: a build source, an image or a builder.
func runtimeStandIn(buildSourceID, image, builder string) bool {
	for _, v := range []string{buildSourceID, image, builder} {
		if strings.TrimSpace(v) != "" {
			return true
		}
	}
	return false
}

// checkRuntimeOrStandIn refuses a create that sends no runtime and no bex
// stand-in for one. A runtime the call sends passes, a blank one included, as
// Render's RequiredToolParam passes any string: its REST create judges it
// (checkMCPRuntime).
func checkRuntimeOrStandIn(runtime *string, buildSourceID, image, builder string) error {
	if runtime != nil || runtimeStandIn(buildSourceID, image, builder) {
		return nil
	}
	return errNoRuntime
}

// checkNativeCommands enforces Render's validatedNativeCommands on MCP
// create_web_service and create_cron_job (render-mcp-server
// pkg/service/tools.go:392, w37/022): for a runtime that takes them
// (MCPRuntimeTakesNativeCommands), buildCommand and then startCommand must be
// present in the call (an empty string is accepted). docker, image and the
// stand-ins for a runtime left out (buildSourceId, image, builder) take
// neither (w4/114).
func checkNativeCommands(runtime *string, buildSourceID, image, builder string, buildCommand, startCommand *string) error {
	if runtime == nil || !MCPRuntimeTakesNativeCommands(*runtime, buildSourceID, image, builder) {
		return nil
	}
	if buildCommand == nil {
		return errNoBuildCommand
	}
	if startCommand == nil {
		return errNoStartCommand
	}
	return nil
}

// CheckMCPCronSchedule is Render's validate.CronSchedule for MCP
// create_cron_job (render-mcp-server pkg/validate/params.go:182, w37/022).
// REST and GraphQL keep checkCronSchedule's coded SCHEDULE_INVALID; only MCP's
// create tool answers Render's sentence.
func CheckMCPCronSchedule(schedule string) error {
	if _, err := cron.ParseStandard(schedule); err != nil {
		return core.BadRequestSentence(fmt.Sprintf(
			"invalid schedule expression %q: %v (expected 5 fields: minute hour day-of-month month day-of-week)",
			schedule, err,
		))
	}
	return nil
}

func derefString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// dropNativeCommandsOnDocker clears the native commands of a runtime docker
// create, as Render's create_web_service and create_cron_job never send them
// (render-mcp-server@11c519d pkg/service/tools.go:318-402,
// validatedWebServiceRuntimeDetails): runtime docker reads only
// dockerfilePath, dockerContext and dockerCommand, so its buildCommand is never
// stored and its startCommand never becomes the Docker Command. A native
// runtime's Docker arguments are already inert (dockerDetails), and bex's
// runtime image and the stand-ins for an omitted runtime keep every argument
// (w33/m972).
func dropNativeCommandsOnDocker(runtime string, buildCommand, startCommand **string) {
	if strings.EqualFold(strings.TrimSpace(runtime), "docker") {
		*buildCommand, *startCommand = nil, nil
	}
}

// checkRuntime refuses a create that sends no runtime and no stand-in; it is
// also the check that runs ahead of a call naming no workspace, as Render
// reads runtime first (w37/m971).
func (a createWebServiceArgs) checkRuntime() error {
	return checkRuntimeOrStandIn(a.Runtime, a.BuildSourceID, a.Image, a.Builder)
}

func (a createWebServiceArgs) checkNativeCommands() error {
	return checkNativeCommands(a.Runtime, a.BuildSourceID, a.Image, a.Builder, a.BuildCommand, a.StartCommand)
}

// mcpCreateWebServiceTypes are the service types create_web_service creates; a
// static site and a cron job take fields it has no argument for, so they have
// their own tools.
var mcpCreateWebServiceTypes = []string{
	appv1alpha1.TypeWebService, appv1alpha1.TypePrivateService, appv1alpha1.TypeBackgroundWorker,
}

// checkType refuses a type the tool cannot create, for a caller that bypasses
// the schema's enum (w2/m1038).
func (a createWebServiceArgs) checkType() error {
	switch a.Type {
	case appv1alpha1.TypeStaticSite:
		return fmt.Errorf("%w: create_web_service cannot create a static_site; use create_static_site", core.ErrBadRequest)
	case appv1alpha1.TypeCronJob:
		return fmt.Errorf("%w: create_web_service cannot create a cron_job; use create_cron_job", core.ErrBadRequest)
	}
	if a.Type != "" && !slices.Contains(mcpCreateWebServiceTypes, a.Type) {
		return fmt.Errorf("%w: type must be one of %s", core.ErrBadRequest, strings.Join(mcpCreateWebServiceTypes, "|"))
	}
	return nil
}

// privateRepoHint is what a refusal of a repository bex cannot read adds, on MCP
// and on the REST service update (restRepoRefusal).
const privateRepoHint = "If the repository is private, the workspace's GitHub connection may not have access to it."

// mcpRepoAccessHint is what an agent is told after a create failed because bex
// cannot read the repository, branch or Blueprint file. Render's server
// (render-mcp-server 1ffa7b3, #317) appends the same advice, naming the
// member's Git Deployment Credentials; bex's Git access belongs to the
// workspace (.pm/DO_NOT_DO.md #GIT-WORKSPACE-OWNED), so this names the
// workspace's GitHub connection and the bex GitHub app instead.
const mcpRepoAccessHint = privateRepoHint + " Before retrying, confirm the repository, branch and file exist, then ask the user to connect the repository's owner under the workspace's GitHub connection and grant the bex GitHub app access to this repository."

// repoAccessCodes are the codes of a coded refusal that says bex could not
// read the repository, branch or Blueprint file.
var repoAccessCodes = []string{
	string(BlueprintFetchRepoNotFound), string(BlueprintFetchBranchNotFound),
	string(BlueprintFetchFileNotFound), github.CodeGitHubAccessDenied,
}

// withRepoAccessHint appends mcpRepoAccessHint to a repository-access refusal
// of create_web_service, create_static_site, create_cron_job and
// create_blueprint, and returns any other error as it is.
func withRepoAccessHint(err error) error {
	var coded *core.CodedError
	switch {
	case errors.As(err, &coded) && slices.Contains(repoAccessCodes, coded.Code):
	case errors.Is(err, github.ErrRepoNotGranted):
	default:
		return err
	}
	return &repoAccessHintError{err}
}

// repoAccessHintError is err with the hint after its message, as a sentence of
// its own whether or not the message ends in a period; errors.Is and errors.As
// still see err, so its code and status are unchanged.
type repoAccessHintError struct{ error }

func (e *repoAccessHintError) Error() string {
	return strings.TrimSuffix(e.error.Error(), ".") + ". " + mcpRepoAccessHint
}
func (e *repoAccessHintError) Unwrap() error { return e.error }

// checkHealthCheckPath is Render's create_web_service refusal of a
// healthCheckPath that is present and does not start with "/", "" included
// (render-mcp-server pkg/service/tools.go, 01fc094 #318). Render reads it
// before the workspace, so it also runs ahead of a call naming none.
func (a createWebServiceArgs) checkHealthCheckPath() error {
	if a.HealthCheckPath == nil {
		return nil
	}
	return CheckMCPHealthCheckPath(*a.HealthCheckPath)
}

// CheckMCPHealthCheckPath is checkHealthCheckPath for a path the call sent.
// The MCP gate also answers it ahead of the SDK's refusal of an argument
// Render reads after healthCheckPath, name among them.
func CheckMCPHealthCheckPath(path string) error {
	if strings.HasPrefix(path, "/") {
		return nil
	}
	return core.BadRequestSentence(fmt.Sprintf("healthCheckPath must start with '/', for example '/healthz'; got %q. Omit it to create the service without a health check", path))
}

// trimmedRootDir is the rootDir a create sends: Render trims it, and an absent
// one is the repository root.
func trimmedRootDir(rootDir *string) string {
	return strings.TrimSpace(derefString(rootDir))
}

// checkMCPRootDir is Render's refusal of a create tool's rootDir that is
// present and, once trimmed, empty or absolute (render-mcp-server
// pkg/service/tools.go, 01fc094 #318). Render reads it after the workspace,
// so unlike healthCheckPath it does not run ahead of a call naming none.
func checkMCPRootDir(rootDir *string) error {
	if rootDir == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*rootDir)
	if trimmed == "" || strings.HasPrefix(trimmed, "/") {
		return core.BadRequestSentence(fmt.Sprintf("rootDir must be a subdirectory path relative to the repository root, for example 'backend'; got %q. Omit it to use the repository root", trimmed))
	}
	return nil
}

// checkMCPAutoDeploy, checkMCPRegion and checkMCPRuntime are the refusals
// Render's service create tools relay for an argument the call sent that
// their handler forwards to POST /services unchecked, answered as `received
// response code 400: <REST's sentence>` (read live 2026-12-25 and
// 2026-12-26, w6/415, w6/423), a blank value included. They answer in the
// REST create's order, after every argument the handler checks itself,
// rootDir last, and before what that create judges after them: a missing
// repo or image or a repo that is no URL (checkMCPSource), an env var's key
// (checkMCPEnvKeys), the environment, the instance count and the name
// (createFromMCP). One left out is the default.
//
// autoDeploy other than yes or no: `invalid autoDeploy: <v>. Valid values
// are: [yes, no]` (resourcemeta.ServiceCreateAutoDeployError).
func checkMCPAutoDeploy(autoDeploy *string) error {
	if autoDeploy == nil || *autoDeploy == "yes" || *autoDeploy == "no" {
		return nil
	}
	return mcputil.RelayedRefusal(resourcemeta.ServiceCreateAutoDeployError(*autoDeploy))
}

// checkMCPRegion: a region Render does not know, `invalid region: <r>. valid
// regions are: [...]` (resourcemeta.ServiceCreateRegionError).
func checkMCPRegion(region *string) error {
	if region == nil {
		return nil
	}
	if err := resourcemeta.ServiceCreateRegionError(*region); err != nil {
		return mcputil.RelayedRefusal(err)
	}
	return nil
}

// checkMCPRuntime: a runtime the create does not take, read in any case as
// Render's create and bex's REST create read it ("Node" is node), `invalid
// runtime: <r>. valid runtimes are: [docker, elixir, go, node, python, ruby,
// rust, image]` (resourcemeta.ServiceCreateRuntimeError).
func checkMCPRuntime(runtime *string) error {
	if runtime == nil || takesRuntime(strings.ToLower(strings.TrimSpace(*runtime))) {
		return nil
	}
	return mcputil.RelayedRefusal(resourcemeta.ServiceCreateRuntimeError(*runtime, takesRuntime))
}

// checkMCPSource relays the REST create's refusal of a call with no repo, or
// of bex's image runtime with no image, `repo is required when using runtime:
// node`, and of a repo it does not take (createSource.refusal): Render's handler
// forwards a call without one, and one sent empty (read live 2026-12-26 and
// 2026-12-27, w6/423, w6/436). It adds its repository hint to the second, and
// bex its own.
func checkMCPSource(source createSource) error {
	err := source.refusal()
	if err == nil {
		return nil
	}
	err = mcputil.RelayedRefusal(err)
	if source.repoIsRefused() {
		return &repoAccessHintError{err}
	}
	return err
}

// checkMCPEnvKeys relays the REST create's refusal of an env var with an empty
// key, `empty environment variable key`, or one that breaks Render's rule
// (createEnvKeyRefusal), which Render's handler forwards (read live
// 2026-12-27, w6/437). A key left out never reaches it: Render's handler
// refuses the list, `parameter envVars is not of expected type`, and so does
// the tools' schema.
func checkMCPEnvKeys(vars []envVarInput) error {
	if err := createEnvKeyRefusal(vars); err != nil {
		return mcputil.RelayedRefusal(err)
	}
	return nil
}

// checkMCPForwarded judges rootDir, the last argument the service create
// tools' handler checks itself, and then what it forwards, in the REST
// create's order: autoDeploy, the region, the runtime, a missing repo or
// image or a repo it does not take, an env var's key. The environment, the
// instance count and the name (createFromMCP) come after it.
// create_static_site sends no region or runtime.
func checkMCPForwarded(rootDir, autoDeploy, region, runtime *string, source createSource, envVars []envVarInput) error {
	if err := checkMCPRootDir(rootDir); err != nil {
		return err
	}
	if err := checkMCPAutoDeploy(autoDeploy); err != nil {
		return err
	}
	if err := checkMCPRegion(region); err != nil {
		return err
	}
	if err := checkMCPRuntime(runtime); err != nil {
		return err
	}
	if err := checkMCPSource(source); err != nil {
		return err
	}
	return checkMCPEnvKeys(envVars)
}

// createFromMCP is Create for the service create tools, relaying the REST
// create's refusals of a name, which Render's handlers forward (read from the
// pin's source, w6/438): one in use (renderNameInUse), and one sent empty,
// `Name must not be empty`. The empty one answers once the environment is
// found, as on REST (judgeAfterEnvironment); an environmentId that names
// nothing keeps bex's words, being a bex argument here. A secret file with no
// name, bex's argument too, is answered as on REST: the service stays, with no
// deploy (w7/125).
func (s *Service) createFromMCP(ctx context.Context, req CreateRequest) (AppView, error) {
	if req.Name == "" {
		tenantID, _ := s.Tenant(ctx)
		if _, err := core.ResolveEnvironmentForCreate(ctx, s.Environments, req.EnvironmentID, tenantID); err != nil {
			return AppView{}, err
		}
		return AppView{}, mcputil.RelayedRefusal(resourcemeta.ServiceCreateNameRequired())
	}
	req.unnamedFileAfterWrite = true
	v, err := s.Create(ctx, req)
	if inUse := renderNameInUse(err); inUse != nil {
		return AppView{}, mcputil.RelayedRefusal(inUse)
	}
	if errors.Is(err, errUnnamedSecretFile) {
		return AppView{}, mcputil.RelayedRefusal(err)
	}
	return v, err
}

func (a createCronJobArgs) checkRuntime() error {
	return checkRuntimeOrStandIn(a.Runtime, a.BuildSourceID, a.Image, a.Builder)
}

func (a createCronJobArgs) checkNativeCommands() error {
	return checkNativeCommands(a.Runtime, a.BuildSourceID, a.Image, a.Builder, a.BuildCommand, a.StartCommand)
}

func (a createWebServiceArgs) source() createSource {
	return createSource{runtime: derefString(a.Runtime), repo: a.Repo, image: a.Image, buildSourceID: a.BuildSourceID}
}

func (a createCronJobArgs) source() createSource {
	return createSource{runtime: derefString(a.Runtime), repo: a.Repo, image: a.Image, buildSourceID: a.BuildSourceID}
}

// createRequest is create_web_service's whole wire-to-request step: the
// tool's refusals, then toCreateRequest with the call's workspace, the
// resolved allowlist and the checked instance count
// (TestCreateWireFieldsReachTheRequest drives it).
func (a createWebServiceArgs) createRequest(ctx context.Context) (CreateRequest, error) {
	if err := a.checkType(); err != nil {
		return CreateRequest{}, err
	}
	if err := checkCreatePort(a.Port); err != nil {
		return CreateRequest{}, err
	}
	if err := a.checkRuntime(); err != nil {
		return CreateRequest{}, err
	}
	if err := a.checkNativeCommands(); err != nil {
		return CreateRequest{}, err
	}
	if err := a.checkHealthCheckPath(); err != nil {
		return CreateRequest{}, err
	}
	dropNativeCommandsOnDocker(derefString(a.Runtime), &a.BuildCommand, &a.StartCommand)
	if err := checkMCPForwarded(a.RootDir, a.AutoDeploy, a.Region, mcpSentRuntime(a.Runtime, a.BuildSourceID, a.Image, a.Builder), a.source(), a.EnvVars); err != nil {
		return CreateRequest{}, err
	}
	if err := core.BlankEnvironment(a.EnvironmentID, core.CreateInNoEnvironment); err != nil {
		return CreateRequest{}, err
	}
	if err := a.dockerDetails().conflict(); err != nil {
		return CreateRequest{}, err
	}
	// replicas is this tool's name for Render's numInstances (w8/364).
	replicas, err := optionalReplicas(a.Replicas)
	if err != nil {
		return CreateRequest{}, err
	}
	allowList, err := serviceAllowListInputs(core.FieldAllowListArgs, a.IPAllowListEntries, a.IPAllowListEntries != nil, a.IPAllowList, a.IPAllowList != nil)
	if err != nil {
		return CreateRequest{}, err
	}
	req := a.toCreateRequest()
	env, err := toEnvVars(a.EnvVars)
	if err != nil {
		return CreateRequest{}, err
	}
	req.Env = env
	req.OwnerID = core.NamedWorkspace(ctx)
	req.IPAllowList = allowList
	req.Replicas, req.replicasKey = replicas, "replicas"
	return req, nil
}

// dockerDetails are the tool's docker arguments beside its build inputs.
func (a createWebServiceArgs) dockerDetails() dockerDetails {
	return dockerDetails{runtime: derefString(a.Runtime), builder: a.Builder, image: a.Image,
		startCommand: derefString(a.StartCommand), dockerCommand: a.DockerCommand, dockerContext: a.DockerContext}
}

func (a createWebServiceArgs) toCreateRequest() CreateRequest {
	docker := a.dockerDetails()
	startCommand, _, dockerContext := docker.resolve()
	plan := a.Plan
	// Pinned render-oss/render-mcp-server (pkg/service/tools.go:206-210,300-310)
	// defaults create_web_service's omitted plan to "free". Paid-only bex
	// extensions (background_worker, private_service) leave Plan empty so
	// resolveTierForType keeps defaulting them to "starter" (w9/m798 / w31/518).
	if strings.TrimSpace(plan) == "" {
		if t := strings.ToLower(strings.TrimSpace(a.Type)); t == "" || t == appv1alpha1.TypeWebService {
			plan = core.FreePlanID
		}
	}
	return CreateRequest{
		BuildSourceID:           a.BuildSourceID,
		EnvironmentID:           derefString(a.EnvironmentID),
		Name:                    a.Name,
		Type:                    a.Type,
		Repo:                    withRepoScheme(derefString(a.Repo)),
		Image:                   a.Image,
		RegistryCredentialID:    clonePtr(a.RegistryCredentialID),
		Branch:                  a.Branch,
		RootDir:                 trimmedRootDir(a.RootDir),
		BuildFilter:             a.BuildFilter.toView(),
		Runtime:                 derefString(a.Runtime),
		BuildCommand:            derefString(a.BuildCommand),
		StartCommand:            startCommand,
		DockerfilePath:          docker.dockerfileOnly(a.DockerfilePath),
		DockerContext:           dockerContext,
		Builder:                 a.Builder,
		Plan:                    plan,
		Region:                  derefString(a.Region),
		SecretFiles:             toSecretFiles(a.SecretFiles),
		AutoDeploy:              parseYesNo(derefString(a.AutoDeploy)),
		NotifyOnFail:            a.NotifyOnFail,
		HealthCheckPath:         derefString(a.HealthCheckPath),
		MaxShutdownDelaySeconds: clonePtr(a.MaxShutdownDelaySeconds),
		PreDeployCommand:        a.PreDeployCommand,
		MaintenanceMode:         a.MaintenanceMode.toView(),
		DryRun:                  a.DryRun,
		startIsDockerCommand:    docker.startIsDockerCommand(),
	}
}

// createCronJobArgs is create_cron_job's input — Render's MCP tool name. It
// tracks create_web_service but requires a schedule and has no port/replicas
// (a cron runs its command to completion on the schedule, not as a server).
type createCronJobArgs struct {
	EnvironmentID        *string `json:"environmentId,omitempty" jsonschema:"an environment id (evm-...) in the target workspace; assignment also joins its project; an empty value is refused"`
	Name                 string  `json:"name" jsonschema:"A unique name for your cron job."`
	Schedule             string  `json:"schedule" jsonschema:"the cron schedule (standard 5-field crontab, e.g. '0 * * * *')"`
	Command              string  `json:"command,omitempty" jsonschema:"overrides the image's default entrypoint for each run under /bin/sh, e.g. 'npm run report'; omit to run the image's own command. A native runtime takes startCommand instead and runs it in Bash. Do not combine with dockerCommand, or with startCommand except with runtime docker, which ignores startCommand"`
	Repo                 *string `json:"repo,omitempty" jsonschema:"git repository URL to build from (build-from-git); omit if using image or buildSourceId"`
	Image                string  `json:"image,omitempty" jsonschema:"a prebuilt OCI image to run directly; omit if using repo or buildSourceId"`
	BuildSourceID        string  `json:"buildSourceId,omitempty" jsonschema:"an existing build source id (bds-...) to build and deploy from; omit repo, branch, image, runtime, buildCommand, rootDir, dockerfilePath, dockerContext, and registryCredentialId when set. Native-runtime build sources require startCommand or command; Docker/image build sources refuse startCommand and accept optional dockerCommand"`
	RegistryCredentialID *string `json:"registryCredentialId,omitempty" jsonschema:"stored registry credential id for a private prebuilt image or Dockerfile FROM; omit to pull anonymously, since no credential is chosen for you"`
	Branch               string  `json:"branch,omitempty" jsonschema:"branch to track when building from a repo; omitted or empty, the repository's default branch"`
	RootDir              *string `json:"rootDir,omitempty" jsonschema:"subdirectory of the repo to build from, for monorepos, relative to the repository root and not starting with / (omit for the repo root)"`
	Runtime              *string `json:"runtime,omitempty" jsonschema:"Render runtime: node, python, go, rust, ruby, elixir, docker, or image (a prebuilt OCI image — a bex extension, pass it with image and no repo); omit when using buildSourceId"`
	// Optional in the schema for the same reason as create_web_service's pair
	// (w4/114); checkNativeCommands requires both for any other runtime
	// (w37/022, w6/423).
	BuildCommand   *string           `json:"buildCommand,omitempty" jsonschema:"command used to build a native-runtime cron job; required for a native runtime (pass an empty string to run no build command). Ignored when runtime is 'docker', as on Render; refused for runtime image and for builder dockerfile or buildpack, whose builds run no build command"`
	StartCommand   *string           `json:"startCommand,omitempty" jsonschema:"command run by the cron job; required for a native runtime. Ignored when runtime is 'docker', as on Render: each run uses the Dockerfile's command unless dockerCommand or command is set. For runtime image it overrides the image's command (or pass dockerCommand). Do not combine with command"`
	DockerfilePath string            `json:"dockerfilePath,omitempty" jsonschema:"path to the Dockerfile, relative to rootDir, for a Dockerfile build: runtime docker, or no runtime with builder auto or dockerfile; ignored for a native runtime, as on Render (default Dockerfile)"`
	DockerContext  string            `json:"dockerContext,omitempty" jsonschema:"Docker build context directory, relative to rootDir, for a Dockerfile build: runtime docker, or no runtime with builder auto or dockerfile; ignored for a native runtime, as on Render (default: rootDir itself)"`
	DockerCommand  string            `json:"dockerCommand,omitempty" jsonschema:"overrides the image's command for each run; omitted or empty uses the image's ENTRYPOINT and CMD. Applies when runtime is 'docker' or 'image', or to a Dockerfile builder; ignored for a native runtime or buildpacks. Do not combine with command, or with startCommand except with runtime docker, which ignores startCommand"`
	Builder        string            `json:"builder,omitempty" jsonschema:"repo build strategy: auto (default), buildpack, or dockerfile"`
	Region         *string           `json:"region,omitempty" jsonschema:"Render region (frankfurt, ohio, oregon, singapore, virginia); defaults to frankfurt. Accepted for Render compatibility; bex runs every resource in its data center in Falkenstein, Germany. The service reads back the region it was created in; a region partitions nothing, so it reaches and is reached over the private network by every resource of its environment, whatever region each names. Any other value is refused"`
	Plan           string            `json:"plan,omitempty" jsonschema:"paid instance plan, e.g. starter, standard, pro (default starter, Render's 0.5c-512mb); a cron job cannot use free"`
	EnvVars        []envVarInput     `json:"envVars,omitempty" jsonschema:"literal (non-secret) environment variables to set on the job"`
	SecretFiles    []secretFileInput `json:"secretFiles,omitempty" jsonschema:"secret files mounted under /etc/secrets from first boot"`
	AutoDeploy     *string           `json:"autoDeploy,omitempty" jsonschema:"redeploy on a git push to the branch: yes or no (default yes for a repo)"`
	NotifyOnFail   string            `json:"notifyOnFail,omitempty" jsonschema:"deploy-failure notification override: default (defer to each member's own preference), notify (always email every member), or ignore (never email anyone for this service); default if omitted"`
	DryRun         bool              `json:"dryRun,omitempty" jsonschema:"if true, return the resolved spec preview without any writes — zero side effects"` // w2/m29
}

// createRequest is create_cron_job's whole wire-to-request step.
func (a createCronJobArgs) createRequest(ctx context.Context) (CreateRequest, error) {
	if err := a.checkRuntime(); err != nil {
		return CreateRequest{}, err
	}
	if err := a.checkNativeCommands(); err != nil {
		return CreateRequest{}, err
	}
	if err := CheckMCPCronSchedule(a.Schedule); err != nil {
		return CreateRequest{}, err
	}
	dropNativeCommandsOnDocker(derefString(a.Runtime), &a.BuildCommand, &a.StartCommand)
	if err := checkMCPForwarded(a.RootDir, a.AutoDeploy, a.Region, mcpSentRuntime(a.Runtime, a.BuildSourceID, a.Image, a.Builder), a.source(), a.EnvVars); err != nil {
		return CreateRequest{}, err
	}
	if err := core.BlankEnvironment(a.EnvironmentID, core.CreateInNoEnvironment); err != nil {
		return CreateRequest{}, err
	}
	if err := a.dockerDetails().conflict(); err != nil {
		return CreateRequest{}, err
	}
	req := a.toCreateRequest()
	env, err := toEnvVars(a.EnvVars)
	if err != nil {
		return CreateRequest{}, err
	}
	req.Env = env
	req.OwnerID = core.NamedWorkspace(ctx)
	return req, nil
}

// dockerDetails are the tool's docker arguments beside its build inputs.
func (a createCronJobArgs) dockerDetails() dockerDetails {
	return dockerDetails{runtime: derefString(a.Runtime), builder: a.Builder, image: a.Image,
		startCommand: derefString(a.StartCommand), command: a.Command, dockerCommand: a.DockerCommand, dockerContext: a.DockerContext}
}

func (a createCronJobArgs) toCreateRequest() CreateRequest {
	docker := a.dockerDetails()
	startCommand, command, dockerContext := docker.resolve()
	// REST's cron bridge for a prebuilt image or build source: its run command
	// may arrive as startCommand, and REST stores it as the cron's command (rest.go).
	if command == "" && (docker.build() == buildImage || a.BuildSourceID != "") {
		command = startCommand
	}
	return CreateRequest{
		BuildSourceID:        a.BuildSourceID,
		EnvironmentID:        derefString(a.EnvironmentID),
		Name:                 a.Name,
		Type:                 appv1alpha1.TypeCronJob,
		Schedule:             a.Schedule,
		Command:              command,
		Repo:                 withRepoScheme(derefString(a.Repo)),
		Image:                a.Image,
		RegistryCredentialID: clonePtr(a.RegistryCredentialID),
		Branch:               a.Branch,
		RootDir:              trimmedRootDir(a.RootDir),
		Runtime:              derefString(a.Runtime),
		BuildCommand:         derefString(a.BuildCommand),
		StartCommand:         startCommand,
		DockerfilePath:       docker.dockerfileOnly(a.DockerfilePath),
		DockerContext:        dockerContext,
		Builder:              a.Builder,
		Plan:                 a.Plan,
		Region:               derefString(a.Region),
		SecretFiles:          toSecretFiles(a.SecretFiles),
		AutoDeploy:           parseYesNo(derefString(a.AutoDeploy)),
		NotifyOnFail:         a.NotifyOnFail,
		DryRun:               a.DryRun,
		startIsDockerCommand: docker.startIsDockerCommand(),
	}
}

// deployArgs is the deploy tool's input: a repo + its render.yaml Blueprint. Deploy-from-chat
// is create with a manifest — one agent call takes code (one service or a whole
// stack) to live URLs.
type deployArgs struct {
	Repo    *string `json:"repo,omitempty" jsonschema:"git repository URL to deploy (overrides the repo in bexYaml, if any); an empty value is refused"`
	Branch  *string `json:"branch,omitempty" jsonschema:"branch to deploy (overrides the branch in bexYaml, if any); an empty value is refused"`
	BexYAML string  `json:"bexYaml" jsonschema:"the project's render.yaml Blueprint manifest. May declare a whole stack: services: (web/worker/cron) + databases:, wired by fromDatabase env references. One call converges all of it; validation is all-or-nothing, but for a new background worker on plan: free; re-applying an unchanged file is a no-op"`
	Confirm string  `json:"confirm,omitempty" jsonschema:"accepted for compatibility and ignored: no phrase is needed in a protected environment"`

	ManualEnvVars []suppliedManualEnvVar `json:"manualEnvVars,omitempty" jsonschema:"values the user provided for variables bexYaml declares with sync: false and no value: {serviceType, serviceName, key, value}, named as validate_bex_yml's plan.requiredManualEnvVars names them. A variable the service already has keeps its value"`
}

// renderStack is a deploy's result, and a sync's stack, on MCP and REST for a
// multi-resource render.yaml: the services + databases + key values + env
// groups one call converged (env groups and databases applied first, then
// services — dependents reference them via fromGroup/fromDatabase). A
// single-service render.yaml returns a one-element services list and nothing
// else. Poll each service to a live URL via get_service, databases via
// get_postgres and key values via get_key_value.
type renderStack struct {
	Services  []renderService     `json:"services"`
	Databases []StackDatabaseView `json:"databases,omitempty"`
	KeyValues []StackKeyValueView `json:"keyValues,omitempty"`
	EnvGroups []StackEnvGroupView `json:"envGroups,omitempty"`
	// BuildSources are the build sources the file declares (ADR097 §
	// Blueprints), applied before the services that link them.
	BuildSources []StackBuildSourceView `json:"buildSources,omitempty"`
	// RequiredManualEnvVars are the variables the call left unset
	// (StackResult.RequiredManualEnvVars).
	RequiredManualEnvVars []ManualEnvVar `json:"requiredManualEnvVars,omitempty"`
}

// toRenderStack maps a StackResult onto the deploy result shape. services are
// res.Services as the calling surface projects them (mcpServices, restServices).
func toRenderStack(res StackResult, services []renderService) renderStack {
	return renderStack{Services: services, Databases: res.Databases, KeyValues: res.KeyValues, EnvGroups: res.EnvGroups, BuildSources: res.BuildSources, RequiredManualEnvVars: res.RequiredManualEnvVars}
}

// renderBlueprintSync is a sync's result on MCP and REST: its services are the
// service object that surface's other operations answer (w34-routine/563).
type renderBlueprintSync struct {
	Blueprint         BlueprintView       `json:"blueprint"`
	Stack             renderStack         `json:"stack"`
	DetachedResources []BlueprintResource `json:"detachedResources"`
}

func toRenderBlueprintSync(res SyncBlueprintResult, services []renderService) renderBlueprintSync {
	return renderBlueprintSync{Blueprint: res.Blueprint, Stack: toRenderStack(res.Stack, services), DetachedResources: res.DetachedResources}
}

// validateBlueprintArgs is validate_bex_yml's input; the wire name remains
// compatible while the Blueprint filename contract is render.yaml.
type validateBlueprintArgs struct {
	BlueprintID string `json:"blueprintId,omitempty" jsonschema:"existing blueprint to compare for detach actions; omit for an unscoped manifest validation"`
	BexYAML     string `json:"bexYaml" jsonschema:"the render.yaml content to validate; parsed and checked for per-entry errors with no apply (the wire field name is retained for compatibility)"`
}

// listBlueprintsArgs is Render's list_blueprints (render-mcp-server #245,
// pinned at aad66ef by w5/m774): one page of at most limit Blueprints after
// cursor.
type listBlueprintsArgs struct {
	Limit  *int   `json:"limit,omitempty" jsonschema:"the maximum number of Blueprints to return in one page, an integer from 1 to 100 (default 20)"`
	Cursor string `json:"cursor,omitempty" jsonschema:"the cursor returned by the previous list_blueprints call; omit it or pass an empty string for the first page"`
}

// syncBlueprintArgs is sync_blueprint's input (w2/m15 + w8/m41 reviewed pin).
type syncBlueprintArgs struct {
	ID       string  `json:"id" jsonschema:"the blueprint id (exs-…, or the legacy blp-…), as returned by list_blueprints or a prior deploy call"`
	BexYAML  *string `json:"bexYaml,omitempty" jsonschema:"optional updated render.yaml content to store and apply; omit to pull from Git (or re-apply the stored manifest when the Blueprint has no repo); an empty value is refused. Mutually exclusive with commitId"`
	Confirm  string  `json:"confirm,omitempty" jsonschema:"exact confirmation phrase returned by a BLUEPRINT_RESOURCE_CONFLICT refusal (takeover blueprint exs-…): it takes over the resources in this file that the named Blueprint manages, so this Blueprint manages them from then on"`
	CommitID *string `json:"commitId,omitempty" jsonschema:"optional immutable commit SHA from preview_blueprint.commitId — when set, sync applies that revision and never re-resolves the branch tip; omit to resolve HEAD (default / auto-sync semantics); an empty value is refused"`
	Path     *string `json:"path,omitempty" jsonschema:"required with commitId: the Blueprint path that was reviewed (must still match the Blueprint's configured path)"`
	Repo     *string `json:"repo,omitempty" jsonschema:"optional with commitId: the repo URL that was reviewed (must CanonicalRepo-match the Blueprint)"`
}

// previewBlueprintArgs is preview_blueprint's input.
type previewBlueprintArgs struct {
	Repo   string `json:"repo" jsonschema:"Git repo URL (https://github.com/org/repo)"`
	Branch string `json:"branch,omitempty" jsonschema:"branch holding render.yaml (default: with blueprintId, that Blueprint's branch; else the repository's default branch)"`
	Path   string `json:"path,omitempty" jsonschema:"path to a Blueprint within the repo (default render.yaml)"`
	// blueprintId previews on behalf of an existing blueprint, in its own mode.
	BlueprintID string `json:"blueprintId,omitempty" jsonschema:"preview on behalf of this existing blueprint (exs-…, or the legacy blp-…); omit when previewing before a create"`
	// existingResources is the mode a not-yet-created Blueprint is reviewed in (w8/m153).
	ExistingResources string `json:"existingResources,omitempty" jsonschema:"review a not-yet-created Blueprint as create_new (the default, as in create_blueprint: a separate set of resources whose names carry a suffix; the review shows one as resourceSuffix, and create_blueprint assigns its own) or adopt (manage and update the existing resources the file names). Pass create_blueprint the same value; omit it with blueprintId"`
	// commitId pins the file read to an exact Git commit SHA instead of branch HEAD (w3/m719).
	CommitID string `json:"commitId,omitempty" jsonschema:"optional Git commit SHA to read the Blueprint file at instead of resolving branch HEAD; a branch named with it must exist"`
}

// generateBlueprintArgs is generate_blueprint's input (w8/m22 + w4/040).
type generateBlueprintArgs struct {
	ServiceIDs  []string `json:"serviceIds,omitempty" jsonschema:"service ids (srv-… or crn-…) to export"`
	PostgresIDs []string `json:"postgresIds,omitempty" jsonschema:"Postgres ids (dpg-…) to export; a read replica is exported with its primary, so send its primaryPostgresID"`
	KeyValueIDs []string `json:"keyValueIds,omitempty" jsonschema:"Key Value ids (red-…) to export"`
	EnvGroupIDs []string `json:"envGroupIds,omitempty" jsonschema:"Environment group ids (evg-…) to export as root envVarGroups + fromGroup links"`
}

// listBlueprintSyncsArgs is list_blueprint_syncs's input (w2/m62).
type listBlueprintSyncsArgs struct {
	ID     string `json:"id" jsonschema:"blueprint id (exs-…, or the legacy blp-…)"`
	Cursor string `json:"cursor,omitempty" jsonschema:"opaque cursor from a prior call for pagination"`
	Limit  *int   `json:"limit,omitempty" jsonschema:"max runs to return (1–100, default 20)"`
}

// listBlueprintSyncsResult wraps the array and trailing page cursor.
type listBlueprintSyncsResult struct {
	Syncs  []BlueprintSyncView `json:"syncs"`
	Cursor string              `json:"cursor,omitempty"`
}

// disconnectedBlueprintResult is disconnect_blueprint's output.
type disconnectedBlueprintResult struct {
	Disconnected bool `json:"disconnected" jsonschema:"true when the blueprint was disconnected"`
}

// disconnectBlueprintArgs is disconnect_blueprint's input (w2/m62).
type disconnectBlueprintArgs struct {
	ID string `json:"id" jsonschema:"blueprint id (exs-…, or the legacy blp-…) to disconnect"`
}

// domainArgs is the shared custom-domain argument (serviceId + domain name).
type domainArgs struct {
	ServiceID string `json:"serviceId" jsonschema:"the service id, as returned by list_services"`
	Name      string `json:"name" jsonschema:"the custom domain FQDN, e.g. www.example.com"`
}

// listCustomDomainsArgs extends serviceId with Render's list-custom-domains
// pagination + filter params, as REST takes them (w7/m40, w33/022).
type listCustomDomainsArgs struct {
	ServiceID          string   `json:"serviceId" jsonschema:"the service id, as returned by list_services"`
	Cursor             string   `json:"cursor,omitempty" jsonschema:"resume after this cursor; omit for the first page"`
	Limit              *int     `json:"limit,omitempty" jsonschema:"page size, 1-100 (default 20)"`
	Name               []string `json:"name,omitempty" jsonschema:"only custom domains with these exact names"`
	VerificationStatus *string  `json:"verificationStatus,omitempty" jsonschema:"filter by DNS verification status: unverified (traffic record not pointing here yet) or verified"`
	DomainType         *string  `json:"domainType,omitempty" jsonschema:"filter by domain type: apex or subdomain"`
	CreatedBefore      *string  `json:"createdBefore,omitempty" jsonschema:"RFC3339; only custom domains created before this time"`
	CreatedAfter       *string  `json:"createdAfter,omitempty" jsonschema:"RFC3339; only custom domains created after this time"`
}

// staticRouteArg / staticHeaderArg are the MCP shapes of a static_site's edge
// rules — Render's route (type/source/destination) and header (path/name/value).
type staticRouteArg struct {
	Type        string `json:"type" jsonschema:"redirect (301 to destination) or rewrite (serve destination's content with 200)"`
	Source      string `json:"source" jsonschema:"request path pattern to match, e.g. /old, /app/* or /blog*: * matches any string, / included, from its position, and a whole :name segment matches one segment"`
	Destination string `json:"destination" jsonschema:"target path or http(s) URL, e.g. /new, /index.html or /new-*: each * takes the string the source's * captured, and :name the source's segment"`
}

// createStaticRouteArg is create_static_site's route input: Render's routePost
// shape (type/source/destination plus optional 0-based priority, w4/751).
// set_routes keeps staticRouteArg (no priority, matching bulk PUT).
type createStaticRouteArg struct {
	Type        string `json:"type" jsonschema:"redirect (301 to destination) or rewrite (serve destination's content with 200)"`
	Source      string `json:"source" jsonschema:"request path pattern to match, e.g. /old, /app/* or /blog*: * matches any string, / included, from its position, and a whole :name segment matches one segment"`
	Destination string `json:"destination" jsonschema:"target path or http(s) URL, e.g. /new, /index.html or /new-*: each * takes the string the source's * captured, and :name the source's segment"`
	Priority    *int   `json:"priority,omitempty" jsonschema:"optional 0-based rule priority (lower runs first; omitted rules keep their array order after prioritized ones)"`
}

type staticHeaderArg struct {
	Path  string `json:"path" jsonschema:"request path pattern the header applies to, e.g. /* or /assets/*"`
	Name  string `json:"name" jsonschema:"response header name, e.g. X-Frame-Options"`
	Value string `json:"value" jsonschema:"response header value, e.g. DENY"`
}

// createStaticSiteArgs is create_static_site's input — Render's MCP tool name.
// A static site builds a repo and serves its publishPath output from the
// object-store origin (no running container). Omitted or blank publishPath
// defaults to "public" (matching Render's MCP and REST, w5/201); routes and
// headers are the optional edge rules. autoDeploy + buildCommand match Render's
// upstream args (w2/m91).
type createStaticSiteArgs struct {
	EnvironmentID      *string                 `json:"environmentId,omitempty" jsonschema:"an environment id (evm-...) in the target workspace; assignment also joins its project; an empty value is refused"`
	Name               string                  `json:"name" jsonschema:"A unique name for your service. This will be used to generate the service's URL if it is public."`
	Repo               *string                 `json:"repo,omitempty" jsonschema:"git repository URL to build from"`
	Branch             string                  `json:"branch,omitempty" jsonschema:"branch to track; omitted or empty, the repository's default branch"`
	RootDir            *string                 `json:"rootDir,omitempty" jsonschema:"subdirectory of the repo to build from, for monorepos, relative to the repository root and not starting with / (omit for the repo root)"`
	BuildCommand       string                  `json:"buildCommand" jsonschema:"command used to build the static site (e.g. npm run build; pass an empty string if no build step is needed)"`
	PublishPath        string                  `json:"publishPath,omitempty" jsonschema:"the built output directory to serve as the site root, e.g. dist, build, or public (defaults to public when omitted or blank)"`
	EnvVars            []envVarInput           `json:"envVars,omitempty" jsonschema:"literal (non-secret) build-time environment variables"`
	SecretFiles        []secretFileInput       `json:"secretFiles,omitempty" jsonschema:"secret files available to the static-site build from first boot"`
	AutoDeploy         *string                 `json:"autoDeploy,omitempty" jsonschema:"redeploy on a git push to the branch: yes or no (default yes)"`
	Domains            []string                `json:"domains,omitempty" jsonschema:"custom domains to serve the site at, in addition to the platform hostname"`
	Routes             []createStaticRouteArg  `json:"routes,omitempty" jsonschema:"redirect/rewrite rules (first match wins; ordered by optional 0-based priority, then array order), e.g. an SPA fallback rewrite of /* to /index.html"`
	Headers            []staticHeaderArg       `json:"headers,omitempty" jsonschema:"custom response-header rules scoped by request path"`
	IPAllowList        []string                `json:"ipAllowList,omitempty" jsonschema:"legacy CIDR allowlist; use ipAllowListEntries to preserve descriptions"`
	IPAllowListEntries []core.IPAllowListEntry `json:"ipAllowListEntries,omitempty" jsonschema:"description-preserving allowlist entries as {cidrBlock, description}"`
	DryRun             bool                    `json:"dryRun,omitempty" jsonschema:"if true, return the resolved spec preview without any writes — zero side effects"` // w2/m29
}

// createRequest is create_static_site's whole wire-to-request step.
func (a createStaticSiteArgs) createRequest(ctx context.Context) (CreateRequest, error) {
	if err := checkMCPForwarded(a.RootDir, a.AutoDeploy, nil, nil, createSource{serviceType: appv1alpha1.TypeStaticSite, repo: a.Repo}, a.EnvVars); err != nil {
		return CreateRequest{}, err
	}
	if err := core.BlankEnvironment(a.EnvironmentID, core.CreateInNoEnvironment); err != nil {
		return CreateRequest{}, err
	}
	allowList, err := serviceAllowListInputs(core.FieldAllowListArgs, a.IPAllowListEntries, a.IPAllowListEntries != nil, a.IPAllowList, a.IPAllowList != nil)
	if err != nil {
		return CreateRequest{}, err
	}
	routes, err := orderMCPCreateRoutes(a.Routes)
	if err != nil {
		return CreateRequest{}, err
	}
	req := a.toCreateRequest()
	env, err := toEnvVars(a.EnvVars)
	if err != nil {
		return CreateRequest{}, err
	}
	req.Env = env
	req.Routes = routes
	req.OwnerID = core.NamedWorkspace(ctx)
	req.IPAllowList = allowList
	return req, nil
}

func (a createStaticSiteArgs) toCreateRequest() CreateRequest {
	publishPath := a.PublishPath
	if strings.TrimSpace(publishPath) == "" {
		publishPath = "public"
	}
	return CreateRequest{
		EnvironmentID: derefString(a.EnvironmentID),
		Name:          a.Name,
		Type:          appv1alpha1.TypeStaticSite,
		Repo:          withRepoScheme(derefString(a.Repo)),
		Branch:        a.Branch,
		RootDir:       trimmedRootDir(a.RootDir),
		BuildCommand:  a.BuildCommand,
		PublishPath:   publishPath,
		SecretFiles:   toSecretFiles(a.SecretFiles),
		AutoDeploy:    parseYesNo(derefString(a.AutoDeploy)),
		Hosts:         a.Domains,
		Headers:       headerArgViews(a.Headers),
		DryRun:        a.DryRun,
	}
}

// routesArgs / headersArgs are the static-site edge-rule tool inputs; each tool
// replaces the whole list (Render's bulk update, and REST's own PUT routes —
// which is why w1/m74 left them standalone while folding publishPath, a plain
// PATCH field, into update_service).
type routesArgs struct {
	ServiceID string           `json:"serviceId" jsonschema:"the static site id, as returned by list_services"`
	Routes    []staticRouteArg `json:"routes" jsonschema:"the full ordered list of redirect/rewrite rules to set (replaces the existing routes)"`
}

type headersArgs struct {
	ServiceID string            `json:"serviceId" jsonschema:"the static site id, as returned by list_services"`
	Headers   []staticHeaderArg `json:"headers" jsonschema:"the full list of custom response-header rules to set (replaces the existing headers)"`
}

// routesResult / headersResult wrap the canonical Render rule objects in
// objects, bex's choice for these bex-only tools (w4/659, w33/m1111).
type routesResult struct {
	Routes []StaticRouteRule `json:"routes"`
}

type headersResult struct {
	Headers []StaticHeaderRule `json:"headers"`
}

func routeArgViews(in []staticRouteArg) []StaticRouteView {
	if len(in) == 0 {
		return nil
	}
	out := make([]StaticRouteView, len(in))
	for i, r := range in {
		out[i] = StaticRouteView{Type: r.Type, Source: r.Source, Destination: r.Destination}
	}
	return out
}

func orderMCPCreateRoutes(in []createStaticRouteArg) ([]StaticRouteView, error) {
	if len(in) == 0 {
		return nil, nil
	}
	items := make([]prioritizedRoute, len(in))
	for i, r := range in {
		items[i] = prioritizedRoute{
			route:    StaticRouteView{Type: r.Type, Source: r.Source, Destination: r.Destination},
			priority: r.Priority,
		}
	}
	return orderCreateRoutes(items)
}

func headerArgViews(in []staticHeaderArg) []StaticHeaderView {
	if len(in) == 0 {
		return nil
	}
	out := make([]StaticHeaderView, len(in))
	for i, h := range in {
		out[i] = StaticHeaderView{Path: h.Path, Name: h.Name, Value: h.Value}
	}
	return out
}

// domainListResult wraps the array in an object, bex's choice for this
// bex-only tool (w4/659).
// Cursor is the last item's domain name; omit to get the next page.
type domainListResult struct {
	CustomDomains []renderCustomDomain `json:"customDomains"`
	Cursor        string               `json:"cursor,omitempty"`
}

// deletedResult is delete_custom_domain's return object.
type deletedResult struct {
	Deleted bool `json:"deleted"`
}

// serviceConfirmArgs is serviceArgs plus an optional confirm — used by
// delete_service/suspend_service, the two lifecycle verbs w6/m19's protected-
// environment guard (apps.ProtectedConfirmation) can block. confirm is
// ignored: since w8/187 a protected Environment restricts both to workspace
// Admins and asks for no phrase.
type serviceConfirmArgs struct {
	ServiceID string `json:"serviceId" jsonschema:"the service id (srv-…, or crn-… for a cron job), as returned by list_services"`
	Confirm   string `json:"confirm,omitempty" jsonschema:"accepted for compatibility and ignored: a protected environment restricts this to workspace Admins and needs no phrase"`
}

// RegisterMCP adds the service and custom-domain tools to the shared MCP server.
// The tools group into five independent families; each registers its own so no
// one function carries the whole surface.
func (s *Service) RegisterMCP(srv *mcp.Server) {
	s.registerServiceTools(srv)
	s.registerAutoscalingTools(srv)
	s.registerCustomDomainTools(srv)
	s.registerStaticSiteTools(srv)
	s.registerBlueprintTools(srv)
	s.registerOnboardingMCP(srv)
	s.registerDiskTools(srv)
	s.registerDiskSnapshotTools(srv)
	s.registerBuildSourceTools(srv)
}

func (s *Service) registerServiceTools(srv *mcp.Server) {
	mcputil.AddTool(srv, &mcp.Tool{
		Name:  "list_services",
		Title: "List services",
		Description: "List all services in a workspace. " +
			"Use mode=compact, which returns only each service's id, name and type, unless you need every service's full configuration: " +
			"full output can be very large in workspaces with many services. " +
			"To see one service's full configuration, find its id with mode=compact and call get_service. " +
			"Pass type to list only the services of one type.",
		InputSchema: mcputil.InputSchema[listServicesArgs](
			mcputil.PropEnum("type", mcpListServicesTypes...),
			mcputil.PropEnum("mode", "full", "compact"),
		),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listServicesArgs) (*mcp.CallToolResult, any, error) {
		apps, err := s.List(ctx, core.NamedWorkspace(ctx))
		if err != nil {
			return nil, nil, err
		}
		if in.Type != "" { // REST's ?type= comparison
			apps = core.Filter(apps, func(a AppView) bool { return effectiveType(a.Type) == in.Type })
		}
		// Render's text: the bare service array (pkg/service/tools.go), or
		// for mode=compact each service's id, name and type.
		if in.Mode == "compact" {
			compact := make([]compactService, 0, len(apps))
			for _, app := range apps {
				svc := toRenderService(app)
				compact = append(compact, compactService{ID: svc.ID, Name: svc.Name, Type: svc.Type})
			}
			return mcputil.RenderText(compact)
		}
		return mcputil.RenderText(s.mcpServices(ctx, apps))
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "get_service",
		Title:       "Get service details",
		Description: "Get details about a specific service by id.",
	}, s.serviceTool(func(ctx context.Context, id string) (AppView, error) {
		v, err := s.Get(ctx, id)
		return v, mcputil.RelayedMissing(err, mcputil.MissingService(id))
	}))

	// Without a published egress set (ADR125 D2) the answer is the tenant node
	// pool's external IPs, which change as nodes join and leave.
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "get_service_outbound_ips",
		Title:       "Get service outbound IPs",
		Description: "Get the IP addresses a service's outbound traffic originates from ({type, ips}), tracking Render's REST retrieve-service-outbound-ips read. They are the current public addresses of the machines bex runs services on, shared with other workspaces, and the set can change as machines are added or removed — re-read before relying on it. type is always \"shared\"; bex offers no dedicated outbound IP sets.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in serviceArgs) (*mcp.CallToolResult, core.OutboundIPs, error) {
		out, err := s.OutboundIPs(ctx, in.ServiceID)
		if err != nil {
			return nil, core.OutboundIPs{}, err
		}
		return nil, out, nil
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "create_web_service",
		Title:       "Create web service",
		Description: "Create a web service from a repo or a prebuilt image and get back Render's {service, deployId}: poll the service until its url is live, or get_deploy the deploy. A name already used in the target workspace is rejected (name already in use) rather than redeployed — use restart_service to redeploy an existing one. Tracks Render's MCP tool.",
		InputSchema: mcputil.InputSchema[createWebServiceArgs](append(slices.Clone(mcpComputeCreateSchemaOpts),
			mcputil.PropEnum("type", mcpCreateWebServiceTypes...))...),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in createWebServiceArgs) (*mcp.CallToolResult, serviceAndDeploy, error) {
		// Authorize before judging any argument below: an unauthorized
		// caller reads the authz refusal, not the argument's 400.
		headCtx, err := s.authorizeCreate(ctx, core.NamedWorkspace(ctx), in.Type, createKeyGrantNeeds{
			envOrSecrets: len(in.EnvVars) > 0 || len(in.SecretFiles) > 0,
			buildSource:  strings.TrimSpace(in.BuildSourceID) != "",
			environment:  strings.TrimSpace(derefString(in.EnvironmentID)) != "",
		})
		if err != nil {
			return nil, serviceAndDeploy{}, err
		}
		ctx = headCtx
		req, err := in.createRequest(ctx)
		if err != nil {
			return nil, serviceAndDeploy{}, err
		}
		v, err := s.createFromMCP(ctx, req)
		return s.createdServiceResult(ctx)(v, core.FieldAllowListArgs.Refusal(err, in.IPAllowListEntries))
	}, createWebServiceArgs.checkRuntime, createWebServiceArgs.checkNativeCommands, createWebServiceArgs.checkHealthCheckPath)

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "create_cron_job",
		Title:       "Create cron job",
		Description: "Create a cron job that runs a repo/image's command on a schedule, and get back Render's {service, deployId} (its id starts with crn-). A name already used in the target workspace is rejected (name already in use) rather than redeployed — use trigger_deploy to redeploy an existing one. Tracks Render's MCP tool.",
		InputSchema: mcputil.InputSchema[createCronJobArgs](mcpComputeCreateSchemaOpts...),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in createCronJobArgs) (*mcp.CallToolResult, serviceAndDeploy, error) {
		headCtx, err := s.authorizeCreate(ctx, core.NamedWorkspace(ctx), appv1alpha1.TypeCronJob, createKeyGrantNeeds{
			envOrSecrets: len(in.EnvVars) > 0 || len(in.SecretFiles) > 0,
			buildSource:  strings.TrimSpace(in.BuildSourceID) != "",
			environment:  strings.TrimSpace(derefString(in.EnvironmentID)) != "",
		})
		if err != nil {
			return nil, serviceAndDeploy{}, err
		}
		ctx = headCtx
		req, err := in.createRequest(ctx)
		if err != nil {
			return nil, serviceAndDeploy{}, err
		}
		return s.createdServiceResult(ctx)(s.createFromMCP(ctx, req))
	}, createCronJobArgs.checkRuntime, createCronJobArgs.checkNativeCommands, func(in createCronJobArgs) error { return CheckMCPCronSchedule(in.Schedule) })

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "create_static_site",
		Title:       "Create static site",
		Description: "Create a static site: build a repo and serve its publishPath output from the object-store origin (no running container). Redirects/rewrites (routes) and custom response headers apply at the edge. A name already used in the target workspace is rejected (name already in use) rather than republished — use restart_service to republish an existing one. Tracks Render's MCP tool.",
		// autoDeploy declares no enum: the tool forwards it to the REST
		// create, whose refusal checkMCPAutoDeploy relays
		// (api.mcpForwardedEnums, w6/423).
		InputSchema: mcputil.InputSchema[createStaticSiteArgs](
			mcputil.NullableProps("envVars"),
			mcputil.NullableEnvVarValue("envVars"),
		),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in createStaticSiteArgs) (*mcp.CallToolResult, serviceAndDeploy, error) {
		headCtx, err := s.authorizeCreate(ctx, core.NamedWorkspace(ctx), appv1alpha1.TypeStaticSite, createKeyGrantNeeds{
			envOrSecrets: len(in.EnvVars) > 0 || len(in.SecretFiles) > 0,
			environment:  strings.TrimSpace(derefString(in.EnvironmentID)) != "",
		})
		if err != nil {
			return nil, serviceAndDeploy{}, err
		}
		ctx = headCtx
		req, err := in.createRequest(ctx)
		if err != nil {
			return nil, serviceAndDeploy{}, err
		}
		v, err := s.createFromMCP(ctx, req)
		return s.createdServiceResult(ctx)(v, core.FieldAllowListArgs.Refusal(err, in.IPAllowListEntries))
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:  "run_cron_job",
		Title: "Run cron job",
		Description: "Start a run of a cron job now, outside its schedule. The run uses the cron job's currently deployed build, command and environment; it does not deploy new code (use trigger_deploy for that). " +
			"A cron job runs one run at a time and starting a new run cancels the one in progress, so this tool refuses while a run is in progress unless cancelActiveRun is true. " +
			"Returns {run, canceledRun?}: the new pending run and, if one was canceled, the run it replaced. Follow the run with get_cron_job_run or list_logs. Tracks Render's MCP tool.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in runCronJobArgs) (*mcp.CallToolResult, runCronJobResult, error) {
		run, canceled, err := s.TriggerCronRun(withMCPCronRules(ctx), in.ServiceID, in.CancelActiveRun)
		if err != nil {
			return nil, runCronJobResult{}, mcputil.RelayedMissingService(err, in.ServiceID)
		}
		out := runCronJobResult{Run: toRenderCronJobRun(run)}
		if canceled != nil {
			out.CanceledRun = &activeCronJobRun{ID: canceled.ID, StartedAt: canceled.StartedAt}
		}
		return nil, out, nil
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "list_cron_job_runs",
		Title:       "List cron job runs",
		Description: "List a cron job's runs, newest first, each as get_cron_job_run returns it. Returns up to limit runs (default 10) plus a cursor to pass to the next call.",
		InputSchema: mcputil.InputSchema[listCronJobRunsArgs](),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listCronJobRunsArgs) (*mcp.CallToolResult, listCronJobRunsResult, error) {
		// Authorize before judging the limit, like ListDomains: an
		// unauthorized caller reads the authz refusal, never the limit's 400.
		a, err := s.authorizeCronRunsList(ctx, in.ServiceID)
		if err != nil {
			return nil, listCronJobRunsResult{}, err
		}
		limit := 10
		if in.Limit != nil {
			if err := core.CheckLimitRange(int64(*in.Limit), core.MaxPageLimit); err != nil {
				return nil, listCronJobRunsResult{}, err
			}
			limit = *in.Limit
		}
		runs, err := s.listCronRunsFetched(withMCPCronRules(ctx), a, in.Cursor, limit)
		if err != nil {
			return nil, listCronJobRunsResult{}, err
		}
		out := listCronJobRunsResult{CronJobRuns: make([]renderCronJobRun, len(runs))}
		for i, run := range runs {
			out.CronJobRuns[i] = toRenderCronJobRun(run)
		}
		if len(runs) > 0 {
			out.Cursor = runs[len(runs)-1].ID
		}
		return nil, out, nil
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "get_cron_job_run",
		Title:       "Get cron job run",
		Description: "Get one run of a cron job by its crr- id (from list_cron_job_runs or run_cron_job): its status (pending until it ends, then successful, unsuccessful or canceled), startedAt and finishedAt, and the email of whoever triggered or canceled it by hand.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in cronJobRunArgs) (*mcp.CallToolResult, renderCronJobRun, error) {
		run, err := s.GetCronRun(withMCPCronRules(ctx), in.ServiceID, in.RunID)
		return nil, toRenderCronJobRun(run), err
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:  "cancel_cron_job_run",
		Title: "Cancel cron job run",
		Description: "Cancel the in-progress run of a cron job. Canceling stops the run partway, which can leave its work half done, so confirm with the user first. It does not pause the schedule: the next scheduled run still starts on time. " +
			"With no run in progress it returns a conflict. Pass runId (a bex extension) to cancel one pending run by its crr- id instead; a run that already ended returns a conflict. " +
			"Returns {serviceId, canceled: true, run}, where run is the canceled run. Tracks Render's MCP tool.",
		Annotations: mcputil.DestructiveAnnotations(true),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in cancelCronJobRunArgs) (*mcp.CallToolResult, cancelCronJobRunResult, error) {
		var run CronRunView
		var err error
		if in.RunID == nil {
			run, err = s.CancelCurrentCronRun(withMCPCronRules(ctx), in.ServiceID)
		} else {
			run, err = s.CancelCronRun(withMCPCronRules(ctx), in.ServiceID, *in.RunID)
		}
		if err != nil {
			return nil, cancelCronJobRunResult{}, mcputil.RelayedMissingService(err, in.ServiceID)
		}
		return nil, cancelCronJobRunResult{ServiceID: in.ServiceID, Canceled: true, Run: toRenderCronJobRun(run)}, nil
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:  "deploy",
		Title: "Deploy Blueprint stack",
		Description: "Deploy a project from a git repo and render.yaml content in one call. A Blueprint may declare a whole stack — several services (web/worker/cron) plus managed databases, wired by fromDatabase env references — and one call converges all of it, databases first. Validation is all-or-nothing: one invalid entry rejects the whole deploy. The exception is a new background worker on plan: free, which cannot be created: the deploy applies the rest and then fails with BLUEPRINT_PARTIALLY_APPLIED, naming what it created. Give the worker a paid plan or take it out, then deploy again. Re-applying unchanged content is an idempotent no-op (changed services redeploy, unchanged ones don't). Returns the services (poll each to a live url via get_service), databases (poll via get_postgres) and keyValues (poll via get_key_value); a database's or key value's status is the one its tool answers. " +
			"A variable declared with sync: false and no value is one the file asks the user for: pass the values the user provides in manualEnvVars, and never invent one. " +
			"A missing value does not stop the deploy. requiredManualEnvVars in the result lists each one left unset on a service or build source this call created: tell the user which they are, and set them with update_environment_variables, which deploys (for a build source, pass its id as serviceId). " +
			"In a protectedStatus=protected Environment only a workspace Admin may create or move a resource, or change environment variables, maintenance mode or inbound IP rules (PROTECTED_ENVIRONMENT_ADMIN_REQUIRED); other changes to an existing service need no Admin, and no confirm phrase is needed.",
		InputSchema: mcputil.InputSchema[deployArgs](
			mcputil.PropItemEnum("manualEnvVars", "serviceType", ManualEnvVarServiceTypes...),
		),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in deployArgs) (*mcp.CallToolResult, renderStack, error) {
		res, err := s.DeployStack(ctx, DeployRequest{Manifest: in.BexYAML, Confirm: in.Confirm, ManualEnvVars: toManualEnvVars(in.ManualEnvVars)}.of(in.Repo, in.Branch))
		if err != nil {
			return nil, renderStack{}, err
		}
		return nil, toRenderStack(res, s.mcpServices(ctx, res.Services)), nil
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "delete_service",
		Title:       "Delete service",
		Description: "Delete a service permanently, with its running instances and its URLs. This is irreversible. In a protectedStatus=protected Environment only a workspace Admin may delete; no confirm phrase is needed. Returns {deleted: true}. Render's own MCP server has no delete tool.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in serviceConfirmArgs) (*mcp.CallToolResult, deletedResult, error) {
		err := s.Delete(core.WithConfirm(ctx, in.Confirm), in.ServiceID)
		return nil, deletedResult{Deleted: err == nil}, err
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "restart_service",
		Title:       "Restart service",
		Description: "Restart a service on the commit or image it is running now; commits pushed since are not deployed. Opens a deploy, like Render's restart. Returns the service, not the deploy: list_deploys reads that.",
	}, s.serviceTool(s.Restart))

	// Render's descriptions (pkg/service/tools.go, #291) with bex's names. Its
	// sentences on pull request previews are left out: bex builds none
	// (.pm/DO_NOT_DO.md). A suspend cancels a cron job's run in progress as
	// Render's does (w5/m775).
	mcputil.AddTool(srv, &mcp.Tool{
		Name:  "suspend_service",
		Title: "Suspend service",
		Description: "Suspend a service: take it offline without deleting it. Works on web services, private services, " +
			"background workers, static sites, and cron jobs. A suspended service stops running and stops serving " +
			"traffic, a static site stops being served, and a cron job stops running on its schedule. Suspending " +
			"also cancels a deploy or cron job run that is in progress.\n\n" +
			"Suspending is reversible: the service, its settings, environment variables, and disk are kept, and " +
			"resume_service brings it back. It does not delete anything, and it does not suspend a Postgres " +
			"database or Key Value instance the service uses; those keep running.\n\n" +
			"This causes downtime, so confirm with the user before suspending anything that could be in " +
			"production use: for example a service with a custom domain, a name or environment that says " +
			"production, or one you did not create in this conversation. Do not use it to restart a service or " +
			"to stop one failing deploy. In a protectedStatus=protected environment only a workspace Admin may " +
			"suspend; confirm is accepted for compatibility and ignored.\n\n" +
			"Safe to repeat: if the service is already suspended, the result has status already_suspended and " +
			"says who suspended it.",
		Annotations: mcputil.DestructiveAnnotations(true),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in serviceConfirmArgs) (*mcp.CallToolResult, suspensionResult, error) {
		out, err := s.suspendServiceMCP(ctx, in)
		return nil, out, err
	}, func(in serviceConfirmArgs) error { return checkSuspensionServiceID(in.ServiceID) })

	mcputil.AddTool(srv, &mcp.Tool{
		Name:  "resume_service",
		Title: "Resume service",
		Description: "Resume a service that a user suspended, with suspend_service or in the bex Dashboard. Most " +
			"services come back through a new deploy, which for a service built from a Git repo builds the latest " +
			"commit on its branch, so the code that comes back can be newer than what was running when it was " +
			"suspended. Such a service is not serving again until that deploy is live: follow it with " +
			"list_deploys. A web service on the free plan resumes without a new deploy; get_service shows " +
			"suspended as not_suspended once it is back.\n\n" +
			"This only works on a suspension a user made. get_service lists who suspended a service in " +
			"suspenders. If bex suspended it for billing (suspenders contains billing), resume_service will not " +
			"work: the user has to fix the workspace's billing in the bex Dashboard first. The same goes for a " +
			"crash loop (stuck_crashlooping without user) and any suspender this tool does not recognize. In " +
			"those cases the tool changes nothing and returns an error that says what to do. In a " +
			"protectedStatus=protected environment only a workspace Admin may resume.\n\n" +
			"Safe to repeat: if the service is not suspended, the result has status not_suspended and nothing " +
			"is changed.",
		Annotations: mcputil.DestructiveAnnotations(true), // a resume deploys, which can ship a newer commit
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in serviceArgs) (*mcp.CallToolResult, suspensionResult, error) {
		out, err := s.resumeServiceMCP(ctx, in)
		return nil, out, err
	}, func(in serviceArgs) error { return checkSuspensionServiceID(in.ServiceID) })

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "scale_service",
		Title:       "Scale service",
		Description: "Scale a service to a specific number of running instances (numInstances, 1-100). Returns the updated service.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in scaleArgs) (*mcp.CallToolResult, renderService, error) {
		return s.renderServiceResult(ctx)(s.Scale(ctx, in.ServiceID, in.NumInstances))
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:  "update_service",
		Title: "Update service",
		InputSchema: mcputil.InputSchema[updateServiceArgs](
			mcputil.PropEnum("notifyOnFail", "default", "notify", "ignore"),
			mcputil.PropEnum("notificationsToSend", "default", "none", "failure", "all"),
			mcputil.PropEnum("previewNotificationsEnabled", "default", "false", "true"),
			mcputil.PropEnum("renderSubdomainPolicy", "enabled", "disabled"),
			mcputil.PropEnum("cacheProfile", appv1alpha1.CacheProfileNone, appv1alpha1.CacheProfileStatic, appv1alpha1.CacheProfileAll),
		),
		Description: "Update a service's settings in one call. Pass only the settings you want to change: an omitted argument is left exactly as it is, and a present argument is written to exactly the value given — including the empty value, which is how you clear a command, a path, or a list. Covers source (repo, image, branch, registryCredentialId), build (runtime, rootDir, buildCommand, startCommand, dockerfilePath, dockerContext, buildFilter), runtime (startCommand, healthCheckPath, preDeployCommand, maxShutdownDelaySeconds, maintenanceMode, autoscaling), delivery (autoDeploy), naming (displayName), networking (renderSubdomainPolicy, ipAllowList), edge caching (cacheProfile), and notifications (notifyOnFail, notificationsToSend, previewNotificationsEnabled). Changes are saved without deploying, as Render's Update Service, a plan change included: the service reports undeployedChanges until you call trigger_deploy, which applies every saved change together (repo or image switches the source kind; runtime, rootDir and dockerfilePath take effect as a fresh build). Until that deploy the service keeps running, and being billed on, the plan it runs. Static sites also take publishPath here; cron jobs take schedule and command, and a repo-backed native-runtime cron job's command (or startCommand) and any schedule apply from its next run, with no deploy. A plan change is billable — pass dryRun:true to check any update and preview its result without writes. Verbs REST keeps behind their own routes keep their own tools: scale_service (instance count), update_static_routes / update_static_headers (edge rules), disable_autoscaling. Returns the updated service, or its preview under dryRun.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in updateServiceArgs) (*mcp.CallToolResult, renderService, error) {
		return s.renderServiceResult(ctx)(s.applyServicePatch(core.WithConfirm(ctx, in.Confirm), in))
	})

}

// applyServicePatch maps update_service's tool arguments onto the neutral
// ServicePatch and delegates to ApplyServicePatch — the single ordered op
// table PATCH /v1/services/{id} shares (settings.go, w1/m78) — so a
// multi-field call behaves identically on both surfaces by construction, not
// by parallel maintenance. A call with no settable field is a read-only no-op
// that reflects current state, exactly as the REST handler does.
func (s *Service) applyServicePatch(ctx context.Context, in updateServiceArgs) (AppView, error) {
	p, err := in.servicePatch()
	if err != nil {
		return AppView{}, s.refuseServicePatch(ctx, in.ServiceID, in.DryRun, err)
	}
	// A dry-run is the same patch stopped before its first write (w5/m116),
	// exactly as PATCH /v1/services/{id} runs it.
	apply := s.ApplyServicePatch
	if in.DryRun {
		apply = s.ApplyServicePatchDryRun
	}
	v, err := apply(ctx, in.ServiceID, p)
	// ipAllowList, the name the refusal already carries, unless the rules came
	// as ipAllowListCidrs alone.
	if in.IPAllowList == nil {
		err = core.PatchAllowListArgs.Refusal(err, nil)
	}
	return v, err
}

// servicePatch is update_service's wire-to-ServicePatch fill.
func (in updateServiceArgs) servicePatch() (ServicePatch, error) {
	allowList, err := serviceAllowListPatch(in.IPAllowList, in.IPAllowListCidrs)
	if err != nil {
		return ServicePatch{}, err
	}
	autoDeploy, checksPass, err := parseAutoDeployBool(in.AutoDeploy, in.AutoDeployTrigger)
	if err != nil {
		return ServicePatch{}, err
	}

	p := ServicePatch{
		DisplayName:          in.DisplayName,
		Repo:                 in.Repo,
		Image:                in.Image,
		Branch:               in.Branch,
		RegistryCredentialID: in.RegistryCredentialID,
		// Same reorder REST arms: disable-maintenance + free downgrade must
		// apply maintenance first (SetPlan refuses a free plan while
		// maintenance is still on). The condition lives in the core table.
		MaintenanceBeforeFreeDowngrade: true,
		PreDeployBeforeFreeDowngrade:   true,
		MaintenanceMode:                in.MaintenanceMode.toView(),
		Plan:                           in.Plan,
		IdleTTLSeconds:                 in.IdleTTLSeconds,
		MaxShutdownDelaySeconds:        in.MaxShutdownDelaySeconds,
		RootDir:                        in.RootDir,
		Runtime:                        in.Runtime,
		BuildFilter:                    in.BuildFilter.toView(),
		AutoDeploy:                     autoDeploy,
		AutoDeployChecksPass:           checksPass,
		Schedule:                       in.Schedule,
		Command:                        in.Command,
		HealthCheckPath:                in.HealthCheckPath,
		PreDeployCommand:               in.PreDeployCommand,
		PublishPath:                    in.PublishPath,
		BuildCommand:                   in.BuildCommand,
		StartCommand:                   in.StartCommand,
		DockerfilePath:                 in.DockerfilePath,
		DockerContext:                  in.DockerContext,
		Port:                           in.Port,
		NotifyOnFail:                   in.NotifyOnFail,
		CacheProfile:                   in.CacheProfile,
		// MCP-only (divergence): notificationsToSend and
		// previewNotificationsEnabled are update_service arguments Render's
		// PATCH body has no spelling for; REST's toServicePatch leaves them nil.
		NotificationsToSend:         in.NotificationsToSend,
		PreviewNotificationsEnabled: in.PreviewNotificationsEnabled,
		RenderSubdomainPolicy:       in.RenderSubdomainPolicy,
		IPAllowList:                 allowList,
	}
	// MCP-only (divergence): autoscaling is an update_service argument REST
	// keeps behind its own PUT /v1/services/{id}/autoscaling route, so REST's
	// toServicePatch leaves it nil.
	p.Autoscaling = in.Autoscaling.toRequest()
	return p, nil
}

// registerAutoscalingTools tracks Render's PUT/DELETE .../autoscaling contract.
func (s *Service) registerAutoscalingTools(srv *mcp.Server) {
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "get_autoscaling",
		Title:       "Get autoscaling settings",
		Description: "Get the autoscaling configuration for a service (minInstances, maxInstances, targetCPUPercent, targetMemoryPercent, and disabledCPUPercent/disabledMemoryPercent: the percentage kept for a criterion turned off, as Render's REST reads it back; it never scales). Returns enabled:false when autoscaling is off, with the settings a disable kept, or zeros when it was never configured.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in serviceArgs) (*mcp.CallToolResult, AutoscalingView, error) {
		av, err := s.GetAutoscaling(ctx, in.ServiceID)
		if err != nil {
			return nil, AutoscalingView{}, err
		}
		return nil, av, nil
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "disable_autoscaling",
		Title:       "Disable autoscaling",
		Description: "Disable autoscaling for a service, returning it to its manual instance count (numInstances). Tracks Render's DELETE /v1/services/{id}/autoscaling.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in serviceArgs) (*mcp.CallToolResult, deletedResult, error) {
		err := s.DeleteAutoscaling(ctx, in.ServiceID)
		return nil, deletedResult{Deleted: err == nil}, err
	})

}

// registerCustomDomainTools tracks render-oss/render-mcp-server tool names.
func (s *Service) registerCustomDomainTools(srv *mcp.Server) {
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "list_custom_domains",
		Title:       "List custom domains",
		Description: "List custom domains configured for a service. Each carries its DNS verification status (unverified until its traffic record points at the service), certificate status, and the exact traffic DNS record to create (dnsRecord); an apex also carries edgeAddresses, the IP an A record at @ points to when the DNS provider has no ALIAS, ANAME or CNAME flattening. Optional name (exact names), verificationStatus (unverified|pending|verified; pending is a bex alias), domainType (apex|subdomain) and createdBefore/createdAfter (RFC3339) filters narrow the result; it comes in name order, and cursor/limit page it (default 20 per page).",
		InputSchema: mcputil.InputSchema[listCustomDomainsArgs](),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listCustomDomainsArgs) (*mcp.CallToolResult, domainListResult, error) {
		// Authorize before judging the limit, like the sibling lists: an
		// unauthorized caller reads the authz refusal, never the limit's
		// 400. The As seam in the head keeps the verb the ListDomains
		// call recorded.
		app, err := s.authorizeDomainsList(ctx, in.ServiceID)
		if err != nil {
			return nil, domainListResult{}, err
		}
		domains, err := s.listDomainsFetched(ctx, app)
		if err != nil {
			return nil, domainListResult{}, err
		}
		byName := func(d DomainView) string { return d.Name }
		if err := core.CheckBareCursor(in.Cursor, core.NamesRow(domains, byName)); err != nil {
			return nil, domainListResult{}, err
		}
		limit, err := core.ZeroEveryRow.PageLimitOrDefault(in.Limit)
		if err != nil {
			return nil, domainListResult{}, err
		}
		domains, err = filterDomains(domains, domainFilter{
			Names: in.Name, VerificationStatus: in.VerificationStatus, DomainType: in.DomainType,
			CreatedBefore: in.CreatedBefore, CreatedAfter: in.CreatedAfter,
		})
		if err != nil {
			return nil, domainListResult{}, err
		}
		// Every call pages in name order, as REST does, so the cursor the
		// first page returns continues the same walk.
		page := core.StablePage(domains, in.Cursor, limit, true, byName)
		out := make([]renderCustomDomain, 0, len(page))
		for _, d := range page {
			out = append(out, toRenderCustomDomain(d))
		}
		result := domainListResult{CustomDomains: out}
		if len(page) > 0 {
			result.Cursor = page[len(page)-1].Name
		}
		return nil, result, nil
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "get_custom_domain",
		Title:       "Get custom domain",
		Description: "Get one custom domain of a service by its hostname (from list_custom_domains): its verificationStatus, certificateStatus and serverStatus, and the traffic DNS record to create (dnsRecord). While a check has not passed, verificationReason or certificateReason says what is wrong, when bex knows.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in domainArgs) (*mcp.CallToolResult, renderCustomDomain, error) {
		return customDomainResult(s.GetDomain(ctx, in.ServiceID, in.Name))
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "add_custom_domain",
		Title:       "Add custom domain",
		Description: "Add a custom domain (adding an apex also adds www redirecting to it, and vice versa, returned in pairedDomain when created). The result is unverified and includes the exact traffic DNS record to create (dnsRecord: CNAME for a subdomain, ALIAS for an apex, with edgeAddresses naming the IP for an A record at @ when the DNS provider has no ALIAS, ANAME or CNAME flattening); once that record points at the service, verification completes automatically and the domain routes. A wildcard (*.example.com) serves every name one label below it; it needs both its CNAME at * and the _acme-challenge CNAME in challengeRecord, which its certificate is issued through.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in domainArgs) (*mcp.CallToolResult, addCustomDomainResult, error) {
		return addCustomDomainPairResult(s.addDomainPair(ctx, in.ServiceID, in.Name))
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "delete_custom_domain",
		Title:       "Delete custom domain",
		Description: "Remove a custom domain from a service. Deleting the canonical half of an auto-added www/apex pair also removes its generated redirecting sibling; deleting the generated sibling preserves the canonical domain.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in domainArgs) (*mcp.CallToolResult, deletedResult, error) {
		err := s.DeleteDomain(ctx, in.ServiceID, in.Name)
		return nil, deletedResult{Deleted: err == nil}, err
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "verify_custom_domain",
		Title:       "Verify custom domain",
		Description: "Trigger a DNS verification check for a custom domain now (it also runs automatically). If the traffic record points at the service, the domain is promoted into serving intent and returned verified; otherwise it is returned still unverified. For an already-verified domain whose TLS certificate is still pending, triggers a cooldown-bounded (60s) fresh TLS issuance attempt when live DNS points at the service; already-issued domains are idempotent.",
		Annotations: mcputil.NonDestructiveAnnotations(true, true),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in domainArgs) (*mcp.CallToolResult, renderCustomDomain, error) {
		return customDomainResult(s.VerifyDomain(ctx, in.ServiceID, in.Name))
	})

}

// registerStaticSiteTools adds the static-site edge-rule tools. Render's
// official MCP ships only a non-functional update_static_site stub; bex makes
// routes/headers/publishPath real, delegating to the same Service verbs
// REST/GraphQL use.
func (s *Service) registerStaticSiteTools(srv *mcp.Server) {
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "list_static_routes",
		Title:       "List static site routes",
		Description: "List a static site's redirect/rewrite rules (in order, first match wins). Any other service has none, so its list is empty.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in serviceArgs) (*mcp.CallToolResult, routesResult, error) {
		serviceID, routes, err := s.ListRoutes(ctx, in.ServiceID)
		if err != nil {
			return nil, routesResult{}, err
		}
		return nil, routesResult{Routes: toRenderRouteObjects(serviceID, routes)}, nil
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "update_static_routes",
		Title:       "Update static site routes",
		Description: "Replace a static site's redirect/rewrite rules with the given ordered list (Render's routes). The change takes effect without a rebuild. Rejected for a non-static-site service.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in routesArgs) (*mcp.CallToolResult, routesResult, error) {
		app, err := s.SetRoutes(ctx, in.ServiceID, routeArgViews(in.Routes))
		if err != nil {
			return nil, routesResult{}, err
		}
		return nil, routesResult{Routes: toRenderRouteObjects(app.ID, app.Routes)}, nil
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "list_static_headers",
		Title:       "List static site headers",
		Description: "List a static site's custom response-header rules. Any other service has none, so its list is empty.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in serviceArgs) (*mcp.CallToolResult, headersResult, error) {
		serviceID, headers, err := s.ListHeaders(ctx, in.ServiceID)
		if err != nil {
			return nil, headersResult{}, err
		}
		return nil, headersResult{Headers: toRenderHeaderObjects(serviceID, headers)}, nil
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "update_static_headers",
		Title:       "Update static site headers",
		Description: "Replace a static site's custom response-header rules with the given list (Render's headers). The change takes effect without a rebuild. Rejected for a non-static-site service.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in headersArgs) (*mcp.CallToolResult, headersResult, error) {
		app, err := s.SetHeaders(ctx, in.ServiceID, headerArgViews(in.Headers))
		if err != nil {
			return nil, headersResult{}, err
		}
		return nil, headersResult{Headers: toRenderHeaderObjects(app.ID, app.Headers)}, nil
	})

}

// registerBlueprintTools adds the Blueprint verbs (w2/m15 + w2/m41 + w2/m62).
func (s *Service) registerBlueprintTools(srv *mcp.Server) {
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "validate_bex_yml",
		Title:       "Validate Blueprint file",
		Description: "Dry-run parse a render.yaml Blueprint and return structured per-entry errors plus a resource plan without applying anything — the safe pre-flight check before a deploy call. bex.yml remains a filename-only alias. Returns {valid, errors: [{code?, error, line?, column?, path?}], plan?, estimatedPricing?: {totalUsd, lines, variable}} — the pricing object is the always-on monthly cost projection on bex's price sheet (free tiers filtered; cron/autoscaling/multi-instance listed as variable, excluded from the total). Unscoped validation needs no Blueprint store; optional blueprintId requires it and includes detach actions for currently owned resources.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in validateBlueprintArgs) (*mcp.CallToolResult, BlueprintValidation, error) {
		v, err := s.ValidateBlueprint(ctx, core.NamedWorkspace(ctx), in.BexYAML, in.BlueprintID)
		return nil, v, err
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "preview_blueprint",
		Title:       "Preview Blueprint file",
		Description: "Fetch a repo's render.yaml and dry-run validate it WITHOUT creating anything — the pre-flight for create_blueprint. Empty path discovers render.yaml first, then the legacy bex.yml alias (with a warning); both files require an explicit path. Returns {found, manifest?, commitId?, warning?, error?, existingResources?, resourceSuffix?, matchedResources?: [{kind, name}], validation?: {valid, errors, plan, estimatedPricing?}, notices?: [{severity, message, path?, line?, column?}]}. notices are the warnings plan_blueprint would give, such as a key that does nothing. matchedResources are the declared resources whose names already exist in the workspace. By default (create_new), as in create_blueprint, the plan leaves those alone and creates a separate set under an example resourceSuffix; create_blueprint assigns the real one. existingResources adopt reviews managing and updating them instead: send create_blueprint adopt too. estimatedPricing is the always-on monthly cost projection on bex's price sheet. A missing file reports found=false with the fetch error instead of failing.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in previewBlueprintArgs) (*mcp.CallToolResult, BlueprintPreview, error) {
		p, err := s.previewBlueprintWith(ctx, core.NamedWorkspace(ctx), in.Repo, in.Branch, in.Path,
			blueprintPreviewOptions{ForBlueprintID: in.BlueprintID, ExistingResources: in.ExistingResources, PlannedCreate: true, CommitID: in.CommitID})
		return nil, p, err
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "generate_blueprint",
		Title:       "Generate Blueprint file",
		Description: "Export selected existing resources (services, Postgres, Key Value, environment groups) as a render.yaml Blueprint manifest — Render's dashboard-only Generate Blueprint as an API. Every service env var is named with sync:false and no value, as Render's generated Blueprints are (no variable value is ever included); selected env groups emit root envVarGroups (keys as generateValue) and per-service fromGroup links (unselected linked groups degrade to sync:false keys). The manifest is self-validated against bex's own Blueprint contract before it is returned, and create_blueprint on a repo that holds it manages these same resources, matched by name, only with existingResources adopt: its default, create_new, creates a separate copy of them. Returns {filename, manifest}.",
		Annotations: mcputil.ReadOnlyAnnotations(),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in generateBlueprintArgs) (*mcp.CallToolResult, GenerateBlueprintResult, error) {
		out, err := s.GenerateBlueprint(ctx, GenerateBlueprintRequest{
			OwnerID:     core.NamedWorkspace(ctx),
			ServiceIDs:  in.ServiceIDs,
			PostgresIDs: in.PostgresIDs,
			KeyValueIDs: in.KeyValueIDs,
			EnvGroupIDs: in.EnvGroupIDs,
		})
		return nil, out, err
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:  "list_blueprints",
		Title: "List Blueprints",
		Description: "List one page of Blueprints in the workspace whose first sync has been approved. " +
			"Blueprints awaiting their first approval are excluded, even after create_blueprint or plan_blueprint succeeds. " +
			"Use get_blueprint with a known Blueprint ID to retrieve those Blueprints or inspect managed resource IDs. " +
			"The response contains a JSON array followed by a cursor. Pass that cursor to list_blueprints with the same workspace to continue. " +
			"A cursor does not guarantee another page has results; an empty page ends the list. " +
			"Blueprint status describes syncing, not service health or approval of the latest plan. Tracks Render's MCP tool.",
		Annotations: mcputil.ReadOnlyAnnotations(),
		InputSchema: mcputil.InputSchema[listBlueprintsArgs](),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listBlueprintsArgs) (*mcp.CallToolResult, any, error) {
		page, err := s.listApprovedBlueprints(ctx, in)
		if err != nil {
			return nil, nil, err
		}
		cursor := ""
		if len(page) > 0 {
			cursor = page[len(page)-1].ID
		}
		return mcputil.RenderListWithCursor(page, cursor)
	}, func(in listBlueprintsArgs) error { _, err := in.pageLimit(); return err })

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "list_blueprint_syncs",
		Title:       "List Blueprint syncs",
		Description: "List sync run history for a blueprint, newest first. Each run records state (running/success/error), commitId, startedAt, and completedAt. A sync planned but not yet approved (the `created` state) is not listed, as on Render; approve_blueprint applies it, and from then on it is listed under the same id.",
		InputSchema: mcputil.InputSchema[listBlueprintSyncsArgs](),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listBlueprintSyncsArgs) (*mcp.CallToolResult, listBlueprintSyncsResult, error) {
		// Authorize before judging the limit, like the sibling lists: an
		// unauthorized caller reads the authz refusal, never the limit's
		// 400. The As seam in the head keeps the verb the service call
		// recorded.
		sctx, bpID, err := s.authorizeBlueprintSyncsList(ctx, in.ID, core.NamedWorkspace(ctx))
		if err != nil {
			return nil, listBlueprintSyncsResult{}, err
		}
		limit, err := core.ZeroFirstThousand.PageLimitOrDefault(in.Limit)
		if err != nil {
			return nil, listBlueprintSyncsResult{}, err
		}
		syncs, err := s.listBlueprintSyncsFetched(sctx, bpID, in.Cursor, limit, false)
		if err != nil {
			return nil, listBlueprintSyncsResult{}, err
		}
		result := listBlueprintSyncsResult{Syncs: syncs}
		if len(syncs) > 0 {
			result.Cursor = syncs[len(syncs)-1].ID
		}
		return nil, result, nil
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "sync_blueprint",
		Title:       "Sync Blueprint",
		Description: "Re-apply a Blueprint by pulling render.yaml from its Git repo (or from the stored manifest if no repo). Pass commitId+path from a prior preview_blueprint to pin the reviewed revision (branch moves cannot silently apply unreviewed bytes); omit commitId to resolve the current branch HEAD. Records a sync run. Returns {blueprint, stack: {services, databases?, keyValues?, envGroups?, buildSources?, requiredManualEnvVars?}, detachedResources: [{id, name, type}]}: services are the objects get_service returns, the status of a database or key value is the one get_postgres or get_key_value answers, a kind the file does not declare is left out, requiredManualEnvVars are the sync: false variables of what it created that have no value (a Blueprint whose whole file was applied before ignores them), and detachedResources are the resources this sync stopped managing, which keep running.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in syncBlueprintArgs) (*mcp.CallToolResult, renderBlueprintSync, error) {
		res, err := s.syncBlueprintAsSent(ctx, in.ID, core.NamedWorkspace(ctx), sentBlueprintSync{
			BexYAML: in.BexYAML, CommitID: in.CommitID, Path: in.Path, Repo: in.Repo, Confirm: in.Confirm})
		if err != nil {
			return nil, renderBlueprintSync{}, err
		}
		return nil, toRenderBlueprintSync(res, s.mcpServices(ctx, res.Stack.Services)), nil
	})

	// The empty groupings are reclaimed under w8/m20.
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "disconnect_blueprint",
		Title:       "Disconnect Blueprint",
		Description: "Disconnect a Blueprint from its Git repo: stops auto-sync on push and hides it from list_blueprints. Resources created by the blueprint remain untouched; empty project/environment groupings the blueprint minted (no member services or datastores) are removed. Returns {disconnected: true}.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in disconnectBlueprintArgs) (*mcp.CallToolResult, disconnectedBlueprintResult, error) {
		err := s.DisconnectBlueprint(ctx, in.ID, core.NamedWorkspace(ctx))
		return nil, disconnectedBlueprintResult{Disconnected: err == nil}, err
	})
}

// serviceTool adapts a single-service verb (Get/Restart) into an
// MCP tool handler returning the Render service object — the same mapping REST's
// verb handlers use, so the surfaces stay identical.
func (s *Service) serviceTool(fn func(context.Context, string) (AppView, error)) mcp.ToolHandlerFor[serviceArgs, renderService] {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in serviceArgs) (*mcp.CallToolResult, renderService, error) {
		return s.renderServiceResult(ctx)(fn(ctx, in.ServiceID))
	}
}

// mcpServices projects apps as MCP's service results, sharing REST's
// renderServices enrichments (metadata, linked build source, registryCredential,
// and serviceDetails.disk.id) while omitting REST-only nested owner (w35/m824).
func (s *Service) mcpServices(ctx context.Context, apps []AppView) []renderService {
	return s.renderServices(ctx, apps, false)
}

func (s *Service) mcpService(ctx context.Context, app AppView) renderService {
	return s.mcpServices(ctx, []AppView{app})[0]
}

// renderServiceResult adapts a service verb's (AppView, error) return into the
// MCP tool result shape, read in ctx — serviceTool's value-level sibling for
// handlers that take extra arguments: s.renderServiceResult(ctx)(s.Scale(…)).
func (s *Service) renderServiceResult(ctx context.Context) func(AppView, error) (*mcp.CallToolResult, renderService, error) {
	return func(app AppView, err error) (*mcp.CallToolResult, renderService, error) {
		if err != nil {
			return nil, renderService{}, err
		}
		out := s.mcpService(ctx, app)
		return mcputil.WithWarning(out, core.ProxiedAllowListWarning(app.IPAllowListProxiedDomains)), out, nil
	}
}

// createdServiceResult is the create tools' result: Render's ServiceAndDeploy
// ({service, deployId}), the envelope its MCP server and bex's REST create both
// return (w4/m378), so an agent learns the first deploy without list_deploys.
// A dry run mints no deploy, so its deployId is omitted.
func (s *Service) createdServiceResult(ctx context.Context) func(AppView, error) (*mcp.CallToolResult, serviceAndDeploy, error) {
	return func(app AppView, err error) (*mcp.CallToolResult, serviceAndDeploy, error) {
		if err != nil {
			return nil, serviceAndDeploy{}, withRepoAccessHint(err)
		}
		out := serviceAndDeploy{Service: s.mcpService(ctx, app), DeployID: app.LatestDeployID}
		return mcputil.WithWarning(out, core.ProxiedAllowListWarning(app.IPAllowListProxiedDomains)), out, nil
	}
}

// addCustomDomainResult is add_custom_domain's wire shape: the requested
// customDomain at top level (backward-compatible) plus the auto-paired
// www<->apex sibling when this call created one (omitted otherwise).
type addCustomDomainResult struct {
	renderCustomDomain
	PairedDomain *renderCustomDomain `json:"pairedDomain,omitempty"`
}

func addCustomDomainPairResult(d DomainView, sibling *DomainView, err error) (*mcp.CallToolResult, addCustomDomainResult, error) {
	if err != nil {
		return nil, addCustomDomainResult{}, err
	}
	out := addCustomDomainResult{renderCustomDomain: toRenderCustomDomain(d)}
	if sibling != nil {
		paired := toRenderCustomDomain(*sibling)
		out.PairedDomain = &paired
	}
	return nil, out, nil
}

// customDomainResult is renderServiceResult's twin for the domain verbs.
func customDomainResult(d DomainView, err error) (*mcp.CallToolResult, renderCustomDomain, error) {
	if err != nil {
		return nil, renderCustomDomain{}, err
	}
	return nil, toRenderCustomDomain(d), nil
}
