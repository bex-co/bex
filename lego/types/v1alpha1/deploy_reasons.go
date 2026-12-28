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
	"cmp"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// A deploy's in-flight and failure reasons are English sentences the operator
// and bex-api compose for every surface, REST and MCP included, as Render's
// API does. The dashboard words them in its own language instead (w4/566), so
// the sentences it knows live here as templates with a stable code: the
// writer formats one, and bex-api parses the stored text back into its code
// and parameters. A sentence no template matches stays English everywhere.
const (
	DeployReasonHTTPPortWaiting      = "http_port_waiting"
	DeployReasonHTTPPortDetecting    = "http_port_detecting"
	DeployReasonHTTPPortLimit        = "http_port_limit"
	DeployReasonHTTPPortDetected     = "http_port_detected"
	DeployReasonHTTPPortNotAnswering = "http_port_not_answering"
	DeployReasonHTTPPortNoneYet      = "http_port_none_yet"
	DeployReasonHTTPPortFallback     = "http_port_fallback"
	DeployReasonImageNotFound        = "image_not_found"
	DeployReasonImageCredential      = "image_credential_refused"
	DeployReasonImageAccess          = "image_access_refused"
	DeployReasonImageRead            = "image_read_refused"
	// w9-routine/171: the same two refusals of a service that runs its build
	// source's image, whose registry credential is set on that source (ADR097).
	DeployReasonImageSourceCredential = "image_source_credential_refused"
	DeployReasonImageSourceAccess     = "image_source_access_refused"
	// w8/388: what HTTP discovery found when nothing answers HTTP yet.
	DeployReasonHTTPPortLocalhostOnly = "http_port_localhost_only"
	DeployReasonHTTPPortNoneHTTP      = "http_port_none_http"
	// w4/692: the registry failed every read (a network error, 5xx or 429)
	// for the deploy's whole rollout budget of {minutes} minutes.
	DeployReasonImageRegistryUnreachable = "image_registry_unreachable"
	// w4/m669: Render's other two Image Pull Failed causes, "Rate limited
	// (429 error)" and "Registry unavailable", each with Render's remedies
	// (render.com/docs/deploying-an-image). The rate limit is the metadata
	// read's and the node's alike; unavailable is a node's pull that a 5xx or
	// a network error stopped.
	DeployReasonImageRegistryRateLimited = "image_registry_rate_limited"
	DeployReasonImageRegistryUnavailable = "image_registry_unavailable"
	// w27/014: a pull the platform itself failed, such as one that never got
	// past bex's image pull proxy, while the node retries it and once the
	// deploy failed (ImagePullRetryWaiting and ImagePullRetryFailed). Render
	// words its INTERNAL failure step "because of an internal system error"
	// (docs/render-artifacts/service-events.md). {image} is the image as the
	// user names it, or a build's repository and tag.
	DeployReasonImagePullInternalRetrying = "image_pull_internal_retrying"
	DeployReasonImagePullInternalFailed   = "image_pull_internal_failed"
	// w4/734: a prebuilt image whose compressed layers total more than
	// MaxImageCompressedBytes, refused before any node pulls it. {size} is
	// its compressed size in decimal GB, rounded up to the hundredth.
	DeployReasonImageTooLarge = "image_too_large"
	// w9-routine/178: a prebuilt image the registry served and bex cannot run,
	// refused before any node pulls it: one with no build for {platform}, the
	// hosting platform ("linux/amd64"), and one whose manifest, config or token
	// answer could not be read, {cause} saying what was wrong with it.
	DeployReasonImagePlatform   = "image_platform_unsupported"
	DeployReasonImageUnreadable = "image_unreadable"
	// w6/m716: a disk-bearing service whose image configures a named user or
	// group that does not exist in the image's /etc/passwd or /etc/group,
	// refused before dispatch so the disk is never initialized with a guessed
	// owner.
	DeployReasonImageUserUnknown = "image_user_unknown"
	// w4/m671: the image a running service runs is no longer served (its
	// ConditionImageAvailable turned False). {cause} is one of the image
	// reasons above, worded as a part of its own; the sentence says what
	// Render's page does: the running instances are unaffected, but a fresh
	// pull fails.
	DeployReasonImageUnavailableServing = "image_unavailable_serving"
	DeployReasonBuildTimedOut           = "build_timed_out"
	// w33/m590: the build's image phase ran out of its memory limit; Render's
	// sentence with {memory} the limit in Render's words, then bex's remedy
	// (BuildOutOfMemoryReason).
	DeployReasonBuildOutOfMemory  = "build_out_of_memory"
	DeployReasonPreDeployTimedOut = "pre_deploy_timed_out"
	DeployReasonHealthTimedOut    = "health_timed_out"
	// w4/630: the service container was OOM-killed while starting; {memory}
	// is its compute plan's limit, as Render's "Out of memory" names it.
	DeployReasonStartupOutOfMemory = "startup_out_of_memory"
	// w8/386: a start command that exits during startup, restarting while
	// the rollout waits and stopped once the deploy failed (CrashStallWaiting
	// and CrashStallFailed). Exit code 0 is Render's "Your app exited
	// "successfully" but early" (render.com/docs/troubleshooting-deploys).
	DeployReasonStartupCrashRestarting     = "startup_crash_restarting"
	DeployReasonStartupCrashStopped        = "startup_crash_stopped"
	DeployReasonStartupEarlyExitRestarting = "startup_early_exit_restarting"
	DeployReasonStartupEarlyExitStopped    = "startup_early_exit_stopped"
	// w3-routine/299: the runtime could not launch the container's program, so
	// it never ran (a StartError, w4/m177): {program} does not exist in the
	// image, is not executable, or could not be executed, its environment is
	// too large, or the runtime named no program. The start_shell_ forms are
	// the first three when {program} is the shell a Docker Command runs
	// through, whose advice differs.
	DeployReasonStartProgramMissing       = "start_program_missing"
	DeployReasonStartProgramNotExecutable = "start_program_not_executable"
	DeployReasonStartProgramNotExecuted   = "start_program_not_executed"
	DeployReasonStartShellMissing         = "start_shell_missing"
	DeployReasonStartShellNotExecutable   = "start_shell_not_executable"
	DeployReasonStartShellNotExecuted     = "start_shell_not_executed"
	DeployReasonStartEnvironmentTooLarge  = "start_environment_too_large"
	DeployReasonStartCouldNotLaunch       = "start_could_not_launch"

	// w4/591: the health-check stall, by its target and whether liveness has
	// restarted the container. The operator writes the waiting half;
	// TerminalStallText restates it as the failed half.
	DeployReasonProbeHTTPWaiting          = "probe_http_waiting"
	DeployReasonProbeHTTPWaitingRestarted = "probe_http_waiting_restarted"
	DeployReasonProbeHTTPFailed           = "probe_http_failed"
	DeployReasonProbeHTTPFailedRestarted  = "probe_http_failed_restarted"
	DeployReasonProbeTCPWaiting           = "probe_tcp_waiting"
	DeployReasonProbeTCPWaitingRestarted  = "probe_tcp_waiting_restarted"
	DeployReasonProbeTCPFailed            = "probe_tcp_failed"
	DeployReasonProbeTCPFailedRestarted   = "probe_tcp_failed_restarted"
	// w5/m356: a check that is neither a GET nor a TCP connect.
	DeployReasonProbeOtherWaiting          = "probe_other_waiting"
	DeployReasonProbeOtherWaitingRestarted = "probe_other_waiting_restarted"
	DeployReasonProbeOtherFailed           = "probe_other_failed"
	DeployReasonProbeOtherFailedRestarted  = "probe_other_failed_restarted"
	// w8/384: Render's default check, a TCP connect to any open port, which
	// a first web image release with no Health Check Path runs while its HTTP
	// port is discovered (w4/m350). It has no path to advise on.
	DeployReasonProbeOpenPortWaiting          = "probe_open_port_waiting"
	DeployReasonProbeOpenPortWaitingRestarted = "probe_open_port_waiting_restarted"
	DeployReasonProbeOpenPortFailed           = "probe_open_port_failed"
	DeployReasonProbeOpenPortFailedRestarted  = "probe_open_port_failed_restarted"
	// The rollout deadline's verdict when nothing diagnosed the stall.
	DeployReasonRolloutDeadline = "rollout_deadline_exceeded"

	// w4/591: the operator's pre-deploy verdicts, and bex-api's closes of a
	// build that never started and of a deploy whose App it could not read.
	// build_never_started's {cause} is the operator's wait message: its
	// sentences are parts (below).
	DeployReasonPreDeployWindowExceeded = "pre_deploy_window_exceeded"
	DeployReasonPreDeployOutOfMemory    = "pre_deploy_out_of_memory"
	DeployReasonPreDeployExited         = "pre_deploy_exited"
	DeployReasonPreDeployFailed         = "pre_deploy_failed"
	DeployReasonPreDeployCouldNotLaunch = "pre_deploy_could_not_launch"
	// w3-routine/299: the same StartError, when the runtime names {program}.
	DeployReasonPreDeployProgramMissing       = "pre_deploy_program_missing"
	DeployReasonPreDeployProgramNotExecutable = "pre_deploy_program_not_executable"
	DeployReasonPreDeployProgramNotExecuted   = "pre_deploy_program_not_executed"

	// PreDeployCouldNotStartPrefix and PreDeployNeverRanSuffix frame the
	// operator's StartError verdicts for a pre-deploy container whose program
	// the runtime could not launch (predeploy.startErrorMessage, w8/172).
	// IsPreDeployCouldNotLaunch reads them back so the deploy log can close
	// those runs with Render's `==> Exited with status 128` (w32/091).
	PreDeployCouldNotStartPrefix  = "The pre-deploy command could not start: "
	PreDeployNeverRanSuffix       = "; the program never ran, so there are no pre-deploy logs"
	DeployReasonBuildNeverStarted = "build_never_started"
	DeployReasonBuildAbandoned    = "build_abandoned"
	DeployReasonDeployAbandoned   = "deploy_abandoned"

	// w9/090: the API server refused one of the operator's own writes (an
	// admission policy, RBAC, a schema check). The customer reads this in
	// place of the raw refusal, which names internal policies and the tenant
	// namespace; {ref} finds the raw text in the operator log.
	DeployReasonPlatformError = "platform_error"

	// w4/591: a canceled deploy's cancelReason.
	DeployReasonCanceledSuspended   = "canceled_suspended"
	DeployReasonSupersededByNewer   = "superseded_by_newer_release"
	DeployReasonSupersededBy        = "superseded_by"
	DeployReasonCanceledByRestart   = "canceled_by_restart"
	DeployReasonCanceledAlongWith   = "canceled_along_with"
	DeployReasonCanceledAlongNewer  = "canceled_along_with_newer"
	DeployReasonRestartServiceGone  = "restart_service_gone"
	DeployReasonRestartWaitTimedOut = "restart_wait_timed_out"
	// w4/652: a Rollback or another deploy that waited, as a Restart does.
	DeployReasonDeployWaitTimedOut = "deploy_wait_timed_out"
)

// LegacyCanceledSuspendedReason is the canceled_suspended sentence before
// w1/232. Migration 0377 rewrites the rows that carry it; one an older bex-api
// writes while a rollout overlaps the migration still reads as the code
// (ParseDeployReason) and as no supersede in the events feed.
const LegacyCanceledSuspendedReason = "Canceled: the service was suspended"

// w5/m356: the sentences that ride another reason's tail, a probe stall's
// {hint} (rolloutStallDiagnosis' port hints) and a never-started build's
// {cause} (the operator's wait). Each parses only off that tail
// (ParseDeployReasonParts), never as a reason of its own, so a stored sentence
// reads as the same code it always did. A hint starts with the space that
// joins it to the sentence before.
const (
	DeployReasonHintImageDefaultPort       = "hint_image_default_port"
	DeployReasonHintImageDeclaredPorts     = "hint_image_declared_ports"
	DeployReasonHintEnvPortOnly            = "hint_env_port_only"
	DeployReasonHintConfiguredPortOnly     = "hint_configured_port_only"
	DeployReasonHintEnvPortDeclared        = "hint_env_port_declared"
	DeployReasonHintConfiguredPortDeclared = "hint_configured_port_declared"
	DeployReasonHintBackgroundWorker       = "hint_background_worker"
	DeployReasonHintNoHTTPDiscovered       = "hint_no_http_discovered"
	DeployReasonHintListening              = "hint_listening"
	DeployReasonHintListeningAdopted       = "hint_listening_adopted"
	DeployReasonHintListeningPorts         = "hint_listening_ports"
	DeployReasonHintListeningPrimary       = "hint_listening_primary"
	DeployReasonHintNoOpenPort             = "hint_no_open_port"
	DeployReasonHintNoOpenPortBefore       = "hint_no_open_port_before"
	DeployReasonHintNoOpenServicePort      = "hint_no_open_service_port"
	// w8/388: Render's two other port-scan findings on a web service.
	DeployReasonHintNoOpenPortLocalhost = "hint_no_open_port_localhost"
	DeployReasonHintNoOpenHTTPPort      = "hint_no_open_http_port"
	// w1/m659: the only listener answering HTTP is on a port bex reserves
	// (ReservedImagePorts), which nothing routes to; Render's deploy page
	// warns about it on a free plan.
	DeployReasonHintReservedPort = "hint_reserved_port"
	// w8/386: a startup crash's port advice, by how the process exited.
	DeployReasonHintCrashPortBind = "hint_crash_port_bind"
	DeployReasonHintEarlyExitPort = "hint_early_exit_port"
	// w8/416: a web service's PORT variable names the one port Render scans,
	// so a closed PORT gets Render's fix, on a native service as on an image.
	// A private image service keeps hint_env_port_only and
	// hint_env_port_declared.
	DeployReasonHintEnvPortClosed = "hint_env_port_closed"
	// w8-routine/431: a web image service with no port of its own is given
	// Render's PORT whatever its image declares (w4/615), "The default value
	// of PORT is 10000 for all Render web services"
	// (render.com/docs/web-services#port-binding), and a listener there is
	// served (w8-routine/m818), so its closed primary names that PORT beside
	// the declared ports. A private image service keeps
	// hint_image_declared_ports.
	DeployReasonHintWebImageDeclaredPorts = "hint_web_image_declared_ports"
	// w6/m634: what the failing health check last got back, in Render's
	// words (HealthCheckFailureStatus), ending a probe stall.
	DeployReasonHintLastResult = "hint_last_result"

	DeployReasonQueuedBuildLimit     = "queued_build_limit"
	DeployReasonQueuedClusterFull    = "queued_cluster_full"
	DeployReasonQueuedSlotTaken      = "queued_slot_taken"
	DeployReasonQueuedDatabase       = "queued_database"
	DeployReasonQueuedKeyValue       = "queued_key_value"
	DeployReasonQueuedService        = "queued_service"
	DeployReasonQueuedDatastore      = "queued_datastore"
	DeployReasonWaitingDatabase      = "waiting_database"
	DeployReasonWaitingKeyValue      = "waiting_key_value"
	DeployReasonWaitingService       = "waiting_service"
	DeployReasonQueuedBuildCred      = "queued_build_credential"
	DeployReasonQueuedPullCred       = "queued_pull_credential"
	DeployReasonQueuedCapacity       = "queued_capacity"
	DeployReasonQueuedCapacityPod    = "queued_capacity_pod"
	DeployReasonQueuedCapacityNoNode = "queued_capacity_no_node"
	DeployReasonQueuedCapacityShort  = "queued_capacity_short"
)

// The health-check stall sentence's parts, shared by its templates.
const (
	probeStallHead      = "The container is running but its {kind} health check "
	probeStallHTTP      = ": GET {path} on port {port}."
	probeStallTCP       = ": a TCP connect to port {port}."
	probeStallOther     = ": the configured health check."
	probeStallRestarted = " The liveness check has already restarted the container {restarts} time(s), so the check is failing rather than merely slow."
	probeStallPathTail  = " Check that the path returns a 2xx or 3xx status on the service's own port."
	probeStallTCPTail   = " No Health Check Path is set, so the check is a TCP connect, which only asks whether the process is listening on that port."
	// Render's default check names no port, as Render's port scan asks for
	// "at least one open port" (w8/384).
	probeStallOpenPort     = ": a TCP connect to any open port on the instance."
	probeStallOpenPortTail = " No Health Check Path is set, so the check is a TCP connect, which only asks whether the process is listening on at least one port."
	// The operator appends port hints to the sentence (rolloutStallDiagnosis);
	// {hint} carries them, so the sentence keeps its code with or without
	// one, and ParseDeployReasonParts reads their sentences.
	probeStallHint = "{hint}"
)

// The startup crash sentence's parts (w8/386). Its {hint} is the port advice.
const (
	crashHead      = "Container exited "
	crashCodeTail  = " (last exit code {code}) — check the service logs for the crash output.{hint}"
	earlyExitTail  = " (last exit code 0): the process exited \"successfully\" but early. A service runs continuously and must not exit until it receives SIGTERM; use a cron job for a task that ends when its work is done. Check the service logs for why it ended.{hint}"
	crashRestarted = crashHead + CrashStallWaiting
	crashStopped   = crashHead + CrashStallFailed
)

// The sentence's parts of a container whose program never ran
// (w3-routine/299), by what the runtime said of {program}.
const (
	startHead          = "Container could not start: "
	startMissing       = `the startup program "{program}" does not exist in this image.`
	startNotExecutable = `the startup program "{program}" is not executable in this image.`
	startNotExecuted   = `the container runtime could not execute the startup program "{program}".`
	startNeverRan      = " The program never ran, so there is no application output in the logs."
	startCheckCommand  = startNeverRan + " Check the Docker Command and the image's entrypoint."
	startShellAdvice   = startNeverRan + " A Docker Command runs through {program} -c, so clear the Docker Command to use the image's default program, or use an image that includes {program}."
)

// imagePullInternal opens the sentence of a pull the platform itself failed.
const imagePullInternal = "The image {image} could not be pulled because of an internal system error, not a problem with your code or settings. "

// deployReasonTemplates are the sentences, {name} marking a parameter. A
// reason stands on its own in the deploy page's Notices, the deploys list,
// Events, REST, MCP and the failure email, so each opens with a capital
// unless it opens with the brand or a value (w1/171, w3-routine/245); a row
// stored before opens in lower case and still reads as its code
// (ParseDeployReason).
var deployReasonTemplates = map[string]string{
	DeployReasonHTTPPortWaiting:          "Waiting for the container to start before detecting its HTTP port",
	DeployReasonHTTPPortDetecting:        "Detecting the container's HTTP port",
	DeployReasonHTTPPortLimit:            "The detected HTTP port exceeds the service's 75-port limit; set PORT explicitly",
	DeployReasonHTTPPortDetected:         "Detected HTTP on port {port}; serving it",
	DeployReasonHTTPPortNotAnswering:     "Port {port} accepted a connection but has not answered HTTP yet; continuing to scan while the container starts",
	DeployReasonHTTPPortNoneYet:          "No port answers HTTP yet; continuing to scan while the container starts",
	DeployReasonHTTPPortFallback:         "No port answered HTTP; using fallback port {port}. Set PORT to the HTTP listener if it binds elsewhere",
	DeployReasonHTTPPortLocalhostOnly:    "No open port was detected on 0.0.0.0, but ports are open on localhost ({ports}); bind the server to host 0.0.0.0. Continuing to scan while the container starts",
	DeployReasonHTTPPortNoneHTTP:         "Ports are open on 0.0.0.0 ({ports}) but none answers HTTP yet; continuing to scan while the container starts. " + hintPrivateService,
	DeployReasonImageNotFound:            "The image {image} was not found in its registry: the repository or tag does not exist. Check the image URL and tag, or deploy a digest that exists",
	DeployReasonImageCredential:          "{host} refused this service's registry credential for the image {image} (HTTP {status}). Check the credential's username and token, or remove the credential from this service to pull a public image anonymously",
	DeployReasonImageAccess:              "The registry refused access to the image {image}. If the image is private, add a registry credential for {host} to this service",
	DeployReasonImageSourceCredential:    "{host} refused the registry credential of this service's build source for the image {image} (HTTP {status}). Check the credential's username and token, or remove the credential from the build source to pull a public image anonymously",
	DeployReasonImageSourceAccess:        "The registry refused access to the image {image}. If the image is private, add a registry credential for {host} to this service's build source",
	DeployReasonImageRead:                "The registry refused to read the image {image} (HTTP {status}). Check the image URL and tag",
	DeployReasonImageRegistryUnreachable: "The registry {host} did not answer the read of the image {image} for {minutes} minutes. " + registryUnavailableRemedy,
	DeployReasonImageRegistryUnavailable: "The registry {host} is unavailable and could not serve the image {image}. " + registryUnavailableRemedy,
	DeployReasonImageRegistryRateLimited: "The registry {host} rate-limited the pull of the image {image} (HTTP 429). Wait for the rate limit to reset, use a registry credential for an account with a higher rate limit, or mirror the image to another registry",
	DeployReasonImageTooLarge:            "The image {image} is {size} GB compressed, over the 10 GB limit on an image's compressed size. Reduce the image's size, for example with a multi-stage build or a smaller base image, then deploy again",
	DeployReasonImagePlatform:            "The image {image} is not built for {platform}, the platform services run on. Build it for that platform, for example with docker build --platform {platform}, push it, then deploy again",
	DeployReasonImageUnreadable:          "The image {image} could not be read: {cause}. Check the image and its registry, push the image again if it is damaged, then deploy again",
	DeployReasonImageUserUnknown:         "The image {image} configures user {user}, which could not be found in the image's /etc/passwd or /etc/group. Set USER to a numeric uid:gid or a user defined in the image, then deploy again",
	DeployReasonImageUnavailableServing:  "{cause}. Running instances are unaffected, but any action that pulls the image again, such as a restart or a scale-up, will fail until the image is reachable again",
	DeployReasonBuildTimedOut:            "The build did not finish within the build window; check the build logs",
	DeployReasonBuildOutOfMemory:         "Ran out of memory (used over {memory}) while building your code. Reduce the memory your build uses: move work it does not need, such as type-checking, out of the build, or cap a Node.js build's heap with NODE_OPTIONS=--max-old-space-size",
	DeployReasonPreDeployTimedOut:        "The pre-deploy command did not finish within its window; check the pre-deploy logs",
	DeployReasonHealthTimedOut:           "The deploy did not become healthy within the health-gate window; check the service logs",
	DeployReasonStartupOutOfMemory:       "The instance ran out of memory during startup ({memory} limit on its compute plan; exit code {code}) — reduce memory use or choose a larger compute plan",

	DeployReasonImagePullInternalRetrying: imagePullInternal + ImagePullRetryWaiting,
	DeployReasonImagePullInternalFailed:   imagePullInternal + ImagePullRetryFailed,

	DeployReasonStartupCrashRestarting:     crashRestarted + crashCodeTail,
	DeployReasonStartupCrashStopped:        crashStopped + crashCodeTail,
	DeployReasonStartupEarlyExitRestarting: crashRestarted + earlyExitTail,
	DeployReasonStartupEarlyExitStopped:    crashStopped + earlyExitTail,

	DeployReasonStartProgramMissing:       startHead + startMissing + startCheckCommand,
	DeployReasonStartProgramNotExecutable: startHead + startNotExecutable + startCheckCommand,
	DeployReasonStartProgramNotExecuted:   startHead + startNotExecuted + startCheckCommand,
	DeployReasonStartShellMissing:         startHead + startMissing + startShellAdvice,
	DeployReasonStartShellNotExecutable:   startHead + startNotExecutable + startShellAdvice,
	DeployReasonStartShellNotExecuted:     startHead + startNotExecuted + startShellAdvice,
	DeployReasonStartEnvironmentTooLarge:  startHead + `the environment is too large to start "{program}": one variable can be at most 128 KiB and the whole environment about 2 MiB.` + startNeverRan + " Move large values into secret files, or unlink an environment group.",
	DeployReasonStartCouldNotLaunch:       startHead + "the container runtime could not launch the startup program." + startCheckCommand,

	DeployReasonProbeHTTPWaiting:          probeStallHead + ProbeStallWaiting + probeStallHTTP + probeStallPathTail + probeStallHint,
	DeployReasonProbeHTTPWaitingRestarted: probeStallHead + ProbeStallWaiting + probeStallHTTP + probeStallRestarted + probeStallPathTail + probeStallHint,
	DeployReasonProbeHTTPFailed:           probeStallHead + ProbeStallFailed + probeStallHTTP + probeStallPathTail + probeStallHint,
	DeployReasonProbeHTTPFailedRestarted:  probeStallHead + ProbeStallFailed + probeStallHTTP + probeStallRestarted + probeStallPathTail + probeStallHint,
	DeployReasonProbeTCPWaiting:           probeStallHead + ProbeStallWaiting + probeStallTCP + probeStallTCPTail + probeStallHint,
	DeployReasonProbeTCPWaitingRestarted:  probeStallHead + ProbeStallWaiting + probeStallTCP + probeStallRestarted + probeStallTCPTail + probeStallHint,
	DeployReasonProbeTCPFailed:            probeStallHead + ProbeStallFailed + probeStallTCP + probeStallTCPTail + probeStallHint,
	DeployReasonProbeTCPFailedRestarted:   probeStallHead + ProbeStallFailed + probeStallTCP + probeStallRestarted + probeStallTCPTail + probeStallHint,
	// Render's default check has no path to advise on (w8/384).
	DeployReasonProbeOpenPortWaiting:          probeStallHead + ProbeStallWaiting + probeStallOpenPort + probeStallOpenPortTail + probeStallHint,
	DeployReasonProbeOpenPortWaitingRestarted: probeStallHead + ProbeStallWaiting + probeStallOpenPort + probeStallRestarted + probeStallOpenPortTail + probeStallHint,
	DeployReasonProbeOpenPortFailed:           probeStallHead + ProbeStallFailed + probeStallOpenPort + probeStallOpenPortTail + probeStallHint,
	DeployReasonProbeOpenPortFailedRestarted:  probeStallHead + ProbeStallFailed + probeStallOpenPort + probeStallRestarted + probeStallOpenPortTail + probeStallHint,
	// Any other check keeps the path advice its sentence has always ended on.
	DeployReasonProbeOtherWaiting:          probeStallHead + ProbeStallWaiting + probeStallOther + probeStallPathTail + probeStallHint,
	DeployReasonProbeOtherWaitingRestarted: probeStallHead + ProbeStallWaiting + probeStallOther + probeStallRestarted + probeStallPathTail + probeStallHint,
	DeployReasonProbeOtherFailed:           probeStallHead + ProbeStallFailed + probeStallOther + probeStallPathTail + probeStallHint,
	DeployReasonProbeOtherFailedRestarted:  probeStallHead + ProbeStallFailed + probeStallOther + probeStallRestarted + probeStallPathTail + probeStallHint,
	DeployReasonRolloutDeadline:            "Rollout did not become healthy within the progress deadline",

	DeployReasonPreDeployWindowExceeded: "The pre-deploy command did not finish within its {minutes}-minute window; check the pre-deploy logs",
	DeployReasonPreDeployOutOfMemory:    "The pre-deploy command ran out of memory (exit code {code}); check the pre-deploy logs",
	DeployReasonPreDeployExited:         "The pre-deploy command exited with code {code}; check the pre-deploy logs",
	DeployReasonPreDeployFailed:         "The pre-deploy command failed; check the pre-deploy logs",
	DeployReasonPreDeployCouldNotLaunch: PreDeployCouldNotStartPrefix + "the container runtime could not launch its program" + PreDeployNeverRanSuffix,
	DeployReasonBuildNeverStarted:       "The build never started: {cause}",
	DeployReasonBuildAbandoned:          "The build did not finish within the build window, and this service's App record could not be read to explain why",
	DeployReasonDeployAbandoned:         "The deploy did not finish within its window, and this service's App record could not be read to explain why",
	DeployReasonPlatformError:           "bex could not apply this release because of a platform error, not a problem with your code or settings. Contact support with reference {ref}",

	DeployReasonPreDeployProgramMissing:       PreDeployCouldNotStartPrefix + `the program "{program}" does not exist in this image` + PreDeployNeverRanSuffix,
	DeployReasonPreDeployProgramNotExecutable: PreDeployCouldNotStartPrefix + `the program "{program}" is not executable in this image` + PreDeployNeverRanSuffix,
	DeployReasonPreDeployProgramNotExecuted:   PreDeployCouldNotStartPrefix + `the container runtime could not execute "{program}"` + PreDeployNeverRanSuffix,

	// Render's CancelReasonText for a suspend (w1/232).
	DeployReasonCanceledSuspended:   "Canceled when the service was suspended",
	DeployReasonSupersededByNewer:   "Superseded by a newer release",
	DeployReasonSupersededBy:        "Superseded by {deploy}",
	DeployReasonCanceledByRestart:   "Canceled by restart {deploy}, which kept the running release: what this deploy was applying was not deployed",
	DeployReasonCanceledAlongWith:   "Canceled along with {deploy}",
	DeployReasonCanceledAlongNewer:  "Canceled along with a newer deploy",
	DeployReasonRestartServiceGone:  "The service no longer exists",
	DeployReasonRestartWaitTimedOut: "The deploy this restart waited for did not finish within {wait}",
	DeployReasonDeployWaitTimedOut:  "The deploy this one waited for did not finish within {wait}",
	DeployReasonWaitingDatabase:     "Waiting for linked database {database} to become available",
	DeployReasonWaitingKeyValue:     "Waiting for linked Key Value {keyvalue} to become available",
	DeployReasonWaitingService:      "Waiting for linked service {service} to go live",
}

// registryUnavailableRemedy is Render's "Wait and retry, or check your
// registry provider's status page" (render.com/docs/deploying-an-image).
const registryUnavailableRemedy = "Wait and deploy again, or check the registry provider's status page"

// The parts' shared wording. A fix that moves the port names the PORT
// environment variable, the one way Render's dashboard sets a service's port
// ("You can override this value by setting the environment variable",
// render.com/docs/web-services): bex's dashboard has no port setting either
// (w1/m1128).
const (
	hintNothingAccepted = " Nothing accepted a TCP connection on port {port}, "
	hintSetByEnv        = "set by the service's PORT environment variable; "
	hintSetByConfigured = "set by the service's configured port; "
	hintNoOtherPort     = "the image declares no other TCP port. Bind the server to 0.0.0.0 on port {port}, or set the PORT environment variable to the port it listens on."
	hintDeclaresPorts   = "the image declares TCP ports ({ports})."
	hintDeclaredPrimary = "the primary port selected from the image's declared TCP ports ({ports})."
	hintNoOpenPort      = " No open port was detected on the instance: the server must bind host 0.0.0.0 on "
	queuedCapacity      = "Waiting for build capacity: "
	queuedNoBuildNode   = "no build node has room for it yet"
	// Render's no-HTTP timeout line: "If you don't need to receive public
	// HTTP traffic, create a private service instead."
	hintPrivateService = "If the service does not need to receive public HTTP traffic, create a private service instead"
)

// deployReasonPartTemplates are the tail sentences, {name} marking a
// parameter.
var deployReasonPartTemplates = map[string]string{
	DeployReasonHintImageDefaultPort:       hintNothingAccepted + "the default because the image declares no TCP ports. The server must bind host 0.0.0.0 on the port in PORT ({port}).",
	DeployReasonHintImageDeclaredPorts:     hintNothingAccepted + hintDeclaredPrimary + " Bind the server to 0.0.0.0 on one of those ports, or set the PORT environment variable to the port it listens on.",
	DeployReasonHintWebImageDeclaredPorts:  hintNothingAccepted + hintDeclaredPrimary + " The server must bind host 0.0.0.0 on the port in PORT ({env}), or on one of the image's declared ports.",
	DeployReasonHintEnvPortOnly:            hintNothingAccepted + hintSetByEnv + hintNoOtherPort,
	DeployReasonHintConfiguredPortOnly:     hintNothingAccepted + hintSetByConfigured + hintNoOtherPort,
	DeployReasonHintEnvPortDeclared:        hintNothingAccepted + hintSetByEnv + hintDeclaresPorts + " Change the PORT environment variable to the port it listens on, or remove it to use the image's port.",
	DeployReasonHintConfiguredPortDeclared: hintNothingAccepted + hintSetByConfigured + hintDeclaresPorts + " Set the PORT environment variable to the port it listens on.",
	DeployReasonHintBackgroundWorker:       " If the service does not need to receive traffic on any port, create a background worker instead.",
	DeployReasonHintNoHTTPDiscovered:       " No port answered HTTP during startup discovery.",
	DeployReasonHintListening:              " The process is listening on port {port}.",
	DeployReasonHintListeningAdopted:       " The process is listening on port {port}, which the service now uses.",
	DeployReasonHintListeningPorts:         " The process is listening on ports {ports}, not on port {port}; set the PORT environment variable to the one that serves HTTP.",
	DeployReasonHintListeningPrimary:       " The process is listening on port {port}, which the service now uses as its primary port.",
	DeployReasonHintNoOpenPort:             hintNoOpenPort + "the port in PORT ({port}).",
	DeployReasonHintNoOpenPortBefore:       hintNoOpenPort + "the port in PORT ({port}); it listened on port {previous} before.",
	DeployReasonHintNoOpenServicePort:      hintNoOpenPort + "the service's port ({port}).",
	DeployReasonHintNoOpenPortLocalhost:    " No open port was detected on 0.0.0.0, but ports are open on localhost ({ports}): the server must bind host 0.0.0.0 on the port in PORT ({port}).",
	DeployReasonHintNoOpenHTTPPort:         " Ports are open on 0.0.0.0 ({ports}) but none answers HTTP: the server must serve HTTP on the port in PORT ({port}). " + hintPrivateService + ".",
	DeployReasonHintReservedPort:           " The process serves HTTP on port {reserved}, which is reserved: bind the server to 0.0.0.0 on the port in PORT ({port}) instead. The reserved ports are 18012, 18013 and 19099.",
	DeployReasonHintCrashPortBind:          " If the crash is a port bind: the process must listen on $PORT ({port}).",
	DeployReasonHintEarlyExitPort:          " The server must keep listening on $PORT ({port}) until it receives SIGTERM.",
	// Render's "Bind your service to port {port} or update the PORT
	// environment variable to the correct port" (w8/416).
	DeployReasonHintEnvPortClosed: hintNothingAccepted + "set by the service's PORT environment variable. Bind the server to 0.0.0.0 on port {port}, or update the PORT environment variable to the port it listens on.",
	// The result is Render's English in every language (w6/m634).
	DeployReasonHintLastResult: " Last result: {result}.",

	DeployReasonQueuedBuildLimit:  "{noun} has {active}/{limit} concurrent builds active; waiting for a slot",
	DeployReasonQueuedClusterFull: "The cluster's build capacity is full; waiting for a slot",
	DeployReasonQueuedSlotTaken:   "A concurrent dispatch took the last build slot; waiting for a slot",
	DeployReasonQueuedDatabase:    "Waiting for linked database {database} to become available before building",
	DeployReasonQueuedKeyValue:    "Waiting for linked Key Value {keyvalue} to become available before building",
	DeployReasonQueuedService:     "Waiting for linked service {service} to go live before building",
	DeployReasonQueuedDatastore:   "Waiting for a linked datastore's connection details before building",
	DeployReasonQueuedBuildCred:   "Waiting for the registry to accept this app's build credential",
	DeployReasonQueuedPullCred:    "Waiting for the registry to accept this app's pull credential",
	// The operator writes the capacity wait with the build's own {detail};
	// the details bex words parse as their own, more specific templates, and
	// any other (an older row's raw scheduler verdict) stays English.
	DeployReasonQueuedCapacity:       queuedCapacity + "{detail}",
	DeployReasonQueuedCapacityPod:    queuedCapacity + "build job dispatched; waiting for its build pod to be created",
	DeployReasonQueuedCapacityNoNode: queuedCapacity + queuedNoBuildNode,
	DeployReasonQueuedCapacityShort:  queuedCapacity + queuedNoBuildNode + " (not enough {resources} free)",
}

// DeployReasonTemplates returns every code's sentence, parts included, {name}
// marking a parameter.
func DeployReasonTemplates() map[string]string {
	all := maps.Clone(deployReasonTemplates)
	maps.Copy(all, deployReasonPartTemplates)
	return all
}

// DeployReasonPartTemplates returns the tail sentences' templates.
func DeployReasonPartTemplates() map[string]string {
	return maps.Clone(deployReasonPartTemplates)
}

// DeployReasonParam is one named value a reason sentence carries. It is no
// part of a CRD, so it gets no deepcopy.
// +kubebuilder:object:generate=false
type DeployReasonParam struct {
	Name, Value string
}

var deployReasonParam = regexp.MustCompile(`\{([a-z]+)\}`)

// FormatDeployReason is code's sentence with params filled in, in order of
// their names; a missing param reads as empty. Unknown codes read as "".
func FormatDeployReason(code string, params ...DeployReasonParam) string {
	values := make(map[string]string, len(params))
	for _, p := range params {
		values[p.Name] = p.Value
	}
	tmpl, ok := deployReasonTemplates[code]
	if !ok {
		tmpl = deployReasonPartTemplates[code]
	}
	return deployReasonParam.ReplaceAllStringFunc(tmpl, func(m string) string {
		return values[m[1:len(m)-1]]
	})
}

// ProbeStallReason is the in-flight health-check stall for a GET of path on
// port, or with tcp a TCP connect to port; kind is the stalling probe,
// "startup" or "readiness", and restarts the liveness restarts so far.
func ProbeStallReason(kind string, tcp bool, path, port string, restarts int32) string {
	code := DeployReasonProbeHTTPWaiting
	switch {
	case tcp && restarts > 0:
		code = DeployReasonProbeTCPWaitingRestarted
	case tcp:
		code = DeployReasonProbeTCPWaiting
	case restarts > 0:
		code = DeployReasonProbeHTTPWaitingRestarted
	}
	return FormatDeployReason(code, DeployReasonParam{Name: "kind", Value: kind}, DeployReasonParam{Name: "path", Value: path},
		DeployReasonParam{Name: "port", Value: port}, DeployReasonParam{Name: "restarts", Value: strconv.Itoa(int(restarts))})
}

// StartupCrashReason is the in-flight crash of a start command that last
// exited with code, with the advice for port unless it is 0. Exit code 0 is
// Render's early exit, which no port bind explains (w8/386); TerminalStallText
// restates either as the instance that stopped.
func StartupCrashReason(code int32, port int) string {
	reason, hint := DeployReasonStartupCrashRestarting, DeployReasonHintCrashPortBind
	if code == 0 {
		reason, hint = DeployReasonStartupEarlyExitRestarting, DeployReasonHintEarlyExitPort
	}
	advice := ""
	if port > 0 {
		advice = FormatDeployReason(hint, DeployReasonParam{Name: "port", Value: strconv.Itoa(port)})
	}
	return FormatDeployReason(reason, DeployReasonParam{Name: "code", Value: strconv.Itoa(int(code))},
		DeployReasonParam{Name: "hint", Value: advice})
}

// OtherProbeStallReason is ProbeStallReason for a check that is neither a GET
// nor a TCP connect.
func OtherProbeStallReason(kind string, restarts int32) string {
	return portlessProbeStallReason(DeployReasonProbeOtherWaiting, DeployReasonProbeOtherWaitingRestarted, kind, restarts)
}

// OpenPortProbeStallReason is ProbeStallReason for Render's default check, a
// TCP connect to any open port (w8/384).
func OpenPortProbeStallReason(kind string, restarts int32) string {
	return portlessProbeStallReason(DeployReasonProbeOpenPortWaiting, DeployReasonProbeOpenPortWaitingRestarted, kind, restarts)
}

// portlessProbeStallReason is the in-flight stall of a check that names no
// port: code, or restarted once liveness has restarted the container.
func portlessProbeStallReason(code, restarted, kind string, restarts int32) string {
	if restarts > 0 {
		code = restarted
	}
	return FormatDeployReason(code, DeployReasonParam{Name: "kind", Value: kind},
		DeployReasonParam{Name: "restarts", Value: strconv.Itoa(int(restarts))})
}

type deployReasonMatcher struct {
	code string
	re   *regexp.Regexp
}

// deployReasonParamPattern is what a parameter may match: a hint is empty or
// a whole appended sentence, a path, a cause or a result is free text, a detail is the
// rest of its part, a list of ports or resources is comma-separated, and every
// other value (an id, a port, a code, an image, a host) is one token, so it
// cannot swallow the text of a sentence it is part of.
func deployReasonParamPattern(name string) string {
	switch name {
	case "hint":
		return "(?P<hint>(?: .+)?)"
	case "path", "cause", "result":
		return "(?P<" + name + ">.+?)"
	case "detail":
		return "(?P<detail>.+)"
	case "ports":
		return `(?P<ports>\d+(?:, \d+)*)`
	case "resources":
		return `(?P<resources>[a-z-]+(?:, [a-z-]+)*)`
	}
	return "(?P<" + name + `>\S+?)`
}

// deployReasonMatchersFor are templates as anchored patterns, each parameter
// a named group. A parameter can stretch over text that another template
// fixes ("Superseded by {deploy}" over "Superseded by a newer release"), so
// the template with the most fixed text is tried first: it is the more
// specific one. A whole reason is anchored at both ends. A part is anchored
// at its start and ends where a word does, its text in the first group.
func deployReasonMatchersFor(templates map[string]string, part bool) []deployReasonMatcher {
	codes := slices.Collect(maps.Keys(templates))
	fixed := func(code string) int {
		return len(deployReasonParam.ReplaceAllString(templates[code], ""))
	}
	slices.SortFunc(codes, func(a, b string) int {
		return cmp.Or(fixed(b)-fixed(a), strings.Compare(a, b))
	})
	out := make([]deployReasonMatcher, 0, len(codes))
	for _, code := range codes {
		tmpl := templates[code]
		var pattern strings.Builder
		last := 0
		for _, m := range deployReasonParam.FindAllStringSubmatchIndex(tmpl, -1) {
			pattern.WriteString(regexp.QuoteMeta(tmpl[last:m[0]]))
			pattern.WriteString(deployReasonParamPattern(tmpl[m[2]:m[3]]))
			last = m[1]
		}
		pattern.WriteString(regexp.QuoteMeta(tmpl[last:]))
		re := "^" + pattern.String() + "$"
		if part {
			re = "^(" + pattern.String() + ")(?: |$)"
		}
		out = append(out, deployReasonMatcher{code, regexp.MustCompile(re)})
	}
	return out
}

var (
	deployReasonMatchers     = deployReasonMatchersFor(deployReasonTemplates, false)
	deployReasonPartMatchers = deployReasonMatchersFor(deployReasonPartTemplates, true)
)

// params are the named groups of match, each once: a parameter a template
// repeats must read the same everywhere, or the text is not that template's.
func (m deployReasonMatcher) params(match []string) ([]DeployReasonParam, bool) {
	var params []DeployReasonParam
	seen := map[string]string{}
	for i, name := range m.re.SubexpNames() {
		if name == "" {
			continue
		}
		if value, ok := seen[name]; ok {
			if value != match[i] {
				return nil, false
			}
			continue
		}
		seen[name] = match[i]
		params = append(params, DeployReasonParam{Name: name, Value: match[i]})
	}
	return params, true
}

// ParseDeployReason names the template a stored sentence came from, with its
// parameters. ok is false for a sentence no template matches.
func ParseDeployReason(text string) (code string, params []DeployReasonParam, ok bool) {
	if text == LegacyCanceledSuspendedReason {
		text = deployReasonTemplates[DeployReasonCanceledSuspended]
	}
	if code, params, ok := matchDeployReason(text); ok {
		return code, params, true
	}
	if raised, lower := raiseOpening(text); lower {
		return matchDeployReason(raised)
	}
	return "", nil, false
}

// matchDeployReason is the template text is, as written.
func matchDeployReason(text string) (code string, params []DeployReasonParam, ok bool) {
	for _, m := range deployReasonMatchers {
		match := m.re.FindStringSubmatch(text)
		if match == nil {
			continue
		}
		if params, ok := m.params(match); ok {
			return m.code, params, true
		}
	}
	return "", nil, false
}

// raiseOpening is text with its opening letter in upper case, and whether it
// was in lower case: a reason stored before its template opened a sentence
// (w1/171, w3-routine/245) reads as the template it came from.
func raiseOpening(text string) (string, bool) {
	if text == "" || text[0] < 'a' || text[0] > 'z' {
		return text, false
	}
	return string(text[0]-'a'+'A') + text[1:], true
}

// DeployReasonPart is one templated sentence of a reason's tail. It is no
// part of a CRD, so it gets no deepcopy.
// +kubebuilder:object:generate=false
type DeployReasonPart struct {
	Code   string
	Params []DeployReasonParam
	// Text is the sentence as the tail has it.
	Text string
}

// ParseDeployReasonParts reads tail, a probe stall's {hint} or a never-started
// build's {cause}, as the part sentences it is made of, in order. From the
// first text no part template matches, the tail is the remainder, unchanged.
func ParseDeployReasonParts(tail string) (parts []DeployReasonPart, remainder string) {
	for tail != "" {
		part, ok := parseDeployReasonPart(tail)
		if !ok {
			break
		}
		parts = append(parts, part)
		tail = tail[len(part.Text):]
	}
	return parts, tail
}

// IsPreDeployWindowExceeded reports a reason formatted from
// DeployReasonPreDeployWindowExceeded — the operator's verdict when a
// pre-deploy Job hit its 30-minute deadline (w32/091). The control plane's own
// backstop (DeployReasonPreDeployTimedOut) and every other reason return false.
func IsPreDeployWindowExceeded(reason string) bool {
	code, _, ok := ParseDeployReason(reason)
	return ok && code == DeployReasonPreDeployWindowExceeded
}

// IsPreDeployCouldNotLaunch reports a reason written by the operator's
// pre-deploy StartError diagnosis, whether or not the runtime message named
// the program (w32/091).
func IsPreDeployCouldNotLaunch(reason string) bool {
	reason, _ = raiseOpening(reason)
	return strings.HasPrefix(reason, PreDeployCouldNotStartPrefix) &&
		strings.HasSuffix(reason, PreDeployNeverRanSuffix)
}

// parseDeployReasonPart is the part tail starts with; ok is false when no part
// template matches.
func parseDeployReasonPart(tail string) (part DeployReasonPart, ok bool) {
	if part, ok := matchDeployReasonPart(tail); ok {
		return part, true
	}
	raised, lower := raiseOpening(tail)
	if !lower {
		return DeployReasonPart{}, false
	}
	part, ok = matchDeployReasonPart(raised)
	// The part's text stays as the tail has it.
	part.Text = tail[:len(part.Text)]
	return part, ok
}

// matchDeployReasonPart is the part tail starts with, as written.
func matchDeployReasonPart(tail string) (part DeployReasonPart, ok bool) {
	for _, m := range deployReasonPartMatchers {
		if match := m.re.FindStringSubmatch(tail); match != nil {
			if params, ok := m.params(match); ok {
				return DeployReasonPart{Code: m.code, Params: params, Text: match[1]}, true
			}
		}
	}
	return DeployReasonPart{}, false
}
