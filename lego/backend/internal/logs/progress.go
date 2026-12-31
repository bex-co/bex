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

package logs

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/types/renderlog"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// Platform progress lines (w1/m48): Render's deploy feed is never silent — the
// platform itself narrates (`==> Cloning from…`, `==> Your service is live 🎉`)
// while the build pod schedules and pulls. bex synthesizes the equivalent from
// the deploy row's observed lifecycle (created/started/finished + terminal
// status), so a cold node's minutes-long pre-build window shows the deploy's
// own narration instead of nothing. The contract table lives in
// docs/render-artifacts/live-deploy-following.md § Platform progress-line
// contract. The build's lines carry type=build and the deploy as `build`, the
// rollout's type=app and neither (w6/m1166), all container "platform"; ids
// derive from logID (the deploy+timestamp+message), so identical lines are
// deterministic across reads and dedupe against the live tail for free.

// progressContainer is the `container` label on synthesized lines — no pod
// container is called this (buildkit / sign / kpack step names), so the
// platform's own narration stays distinguishable from real build stdout.
const progressContainer = "platform"

// DeployProgress is one deploy row's lifecycle facts, the input to line
// synthesis — the logs domain's own shape so it stays store-free (the
// composition root adapts store.Deploy, the way PodLogSource keeps the
// clientset out).
type DeployProgress struct {
	ID     string
	Status string
	// Generation is the release generation the deploy ran as — the revision its
	// build and pre-deploy Jobs are named by (appv1alpha1.BuildRevision), so a
	// Deploy-scoped read can tell one deploy's pods from another's.
	Generation int64
	Image      string // image-backed deploys; "" for repo builds
	// PlatformImage reports that Image is a build bex made from the
	// service's source and retains (store.PlatformImage), which a Git-backed
	// service's restart, rollback or config-change deploy runs again. No read
	// of such a deploy names it (core.GitBacked, w10/m373), so its log does
	// not either (w32/127).
	PlatformImage bool
	// Rollback reports that the deploy restores an earlier one
	// (store.TriggerRollback). What Render's log says of a rollback to an
	// image is unread (w32/085), so its opening lines stay bex's own.
	Rollback bool
	// Repo and Branch are the Git source saved on this deploy row (w32/m608),
	// never borrowed from the current App once recorded. Empty on image
	// deploys, rollbacks, restarts, and pre-migration rows.
	Repo             string
	Branch           string
	Commit           string    // resolved commit sha; "" when unresolved
	DetectedHTTPPort int32     // serving port saved on this deploy, never borrowed from the current App
	DeactivatedAt    time.Time // when a newer release took over, if recorded
	FailureReason    string    // human-actionable cause on a failed deploy (w5/064); "" when none
	// Built reports that a build actually ran for this deploy — the same
	// evidence the Events tab shows as Build started/ended (a `build_started`
	// service event fact). Deploys that run no build (rollbacks, and any
	// rollout that reuses the active artifact) are false, and earn rollout
	// narration instead of a build story (w4/m110 t004).
	Built      bool
	CreatedAt  time.Time
	StartedAt  time.Time // zero until the deploy starts
	FinishedAt time.Time // zero until terminal
	// PortScanSince is when the rollout's stall first said no port was open,
	// PortScanUntil when a later stall said the scan was over; zero when not
	// (w8/385). ReadAt is when the row was read: an open scan's lines run up
	// to it.
	PortScanSince time.Time
	PortScanUntil time.Time
	// PortScanFound is the finding Render words apart from "no open ports"
	// (appv1alpha1.PortScanFound*), recorded at PortScanFoundAt; "" when none
	// (w8/388). Lines from that moment on carry its wording.
	PortScanFound   appv1alpha1.PortScanFinding
	PortScanFoundAt time.Time
	// TimedOut reports that the deploy failed because its rollout ran out of
	// its budget (the close's DeployEnd.TimedOutSeconds, w8/m146), which the
	// log closes with Render's timeout lines (w8/391).
	TimedOut bool
	// ExitCode is how the app container last exited, as the close recorded
	// it (DeployEnd.ExitCode, w8/m146); nil when nothing exited. OOMKilled
	// reports that the kernel killed it for memory. A start command that
	// exited closes the log with Render's exit lines (w8/393).
	ExitCode  *int32
	OOMKilled bool
	// RolloutStartedAt is when the operator first wrote the release's serving
	// template, AppStartedAt each start of its app container while the
	// rollout ran (oldest first), StartCommand the start command that
	// container ran on a native image, InstanceAnnounces whether the
	// instance writes that command's `==> Running` line itself (w32/m575),
	// and WebConcurrencyDefault the WEB_CONCURRENCY default it got
	// (status.releaseRollout, w32/m560). Zero values are none. They time
	// Render's rollout lines (rolloutLines).
	RolloutStartedAt time.Time
	AppStartedAt     []time.Time
	// AppRestarts are the starts that restarted an instance, each with that
	// instance's public id and when the platform first observed the restart
	// (w6/m772, w6/227); nil for a row an older control plane stamped.
	// AppStartedAt may not show one: it holds each whole second once and stops
	// at ten starts. Each writes Render's `==> Instance <id>
	// restarted` at ObservedAt when recorded, falling back to At for older
	// rows.
	AppRestarts           []InstanceRestart
	StartCommand          string
	InstanceAnnounces     bool
	WebConcurrencyDefault int32
	// FirstExitAt and FirstExitCode record the earliest non-OOM exit of the
	// release's app container while the rollout ran (status.releaseRollout,
	// w32/m591). When the deploy settles update_failed without a timeout or
	// OOM kill, `==> Exited with status N` and the troubleshooting line are
	// placed right after that first exit instead of at FinishedAt. Zero/nil
	// keeps the closing verdict at FinishedAt.
	FirstExitAt   time.Time
	FirstExitCode *int32
	// LiveURLs are the URLs the deploy went live at, primary first, as its
	// row recorded them when it closed live (w32/m567); nil is no record.
	// They write Render's primary URL block after the live line.
	LiveURLs []string
	// CloneLines is how the operator cloned the deploy's release, as its row
	// recorded it (w6/m771): appv1alpha1.CloneLinesBuild when the build's
	// clone step writes Render's clone lines, CloneLinesNarration when a
	// direct static publish cloned it and this log writes them; "" for a row
	// an older operator built, which keeps `==> Building from`.
	CloneLines string
	// CloneAccessLost reports that the release's clone Secret carried
	// CloneAccessLost (w6/223): the workspace's GitHub installation no longer
	// grants a repository the service was connected through. A direct static
	// publish narrates Render's plain lost-access notice before `==> Cloning
	// from`.
	CloneAccessLost bool
	// RollbackRuntimeNote is the operator's native-base decision for a
	// rollback release (w35/m1080): which current native runtime base the
	// rollback ran on, or why it kept the target deploy's original image.
	RollbackRuntimeNote string
	// CloneStartedAt and CloneCheckedOutAt are when a direct static publish's
	// clone step started and checked out its commit (status.cloneLines,
	// w6/225). A build that took the release over from one keeps
	// CloneStartedAt (w3-routine/259). Zero for other builds and for rows an
	// older operator wrote, which keep d.StartedAt.
	CloneStartedAt    time.Time
	CloneCheckedOutAt time.Time
	// CloneCheckoutOutput is what git printed as a direct static publish's
	// clone checked out its commit (status.cloneLines.checkoutOutput,
	// w41/034): its `Updating files` and `Filtering content` meters, each
	// one line of git's updates. "" when git drew none, for other builds and
	// for rows an older operator wrote.
	CloneCheckoutOutput string
	// PreDeploy is the deploy's pre-deploy step as its row recorded it
	// (w32/m572); the zero value is no step, or one an older operator ran.
	PreDeploy PreDeployRun
	// QueuedWaits are the dependency waits that held the deploy's release
	// while its row was queued, as its row recorded them (w22/073): the
	// operator's Ready reason and message, oldest first. Their wait lines
	// stay in the log once the deploy starts.
	QueuedWaits []QueuedWait
	// Unpublished is what a static deploy's publish left out because the
	// static-site store cannot name it, as its row recorded it
	// (w8-routine/m988); the zero value is none. Its log names each file
	// before its closing lines (skippingLines).
	Unpublished Unpublished
	ReadAt      time.Time
}

// Unpublished is what a static deploy's publish left out (w8-routine/m988):
// each file in the order the publish walked them, and how many more its
// record had no room for.
type Unpublished struct {
	Files []UnpublishedFile
	More  int
}

// UnpublishedFile is one file, or a directory with everything in it (its path
// ending in "/"), that a static deploy's publish left out: its path as the
// log names it, each byte that is not UTF-8 and each control character
// written \xNN, and appv1alpha1.UnpublishedNotUTF8 or one of its siblings.
type UnpublishedFile struct {
	Path   string
	Reason string
}

// QueuedWait is one dependency wait a deploy's row recorded while queued
// (w22/073): the operator's Ready reason and message, which waitLine renders
// through its allow-list.
type QueuedWait struct {
	Reason  string
	Message string
}

// InstanceRestart is one restart of a deploy's app container while its rollout
// ran, as its row recorded it (w6/m772, w6/227): the restarted run's start in
// whole seconds as the kubelet reports it, the microsecond moment the platform
// first observed the restart (zero for rows an older control plane or operator
// recorded), and the instance's public id.
type InstanceRestart struct {
	At         time.Time
	ObservedAt time.Time
	Instance   string
}

func (r InstanceRestart) stamp() time.Time {
	if !r.ObservedAt.IsZero() {
		return r.ObservedAt
	}
	return r.At
}

// PreDeployRun is a deploy's pre-deploy step as its row recorded it from the
// operator's status.preDeploy (w32/m572). Zero values are none.
type PreDeployRun struct {
	// Status is the row's pre_deploy_status: running, succeeded, failed or
	// canceled.
	Status string
	// StartedAt is when the operator launched the step (microseconds),
	// ContainerStartedAt when its container started (whole seconds), and
	// FinishedAt when the operator settled its verdict (microseconds).
	StartedAt          time.Time
	ContainerStartedAt time.Time
	FinishedAt         time.Time
	// Command is the command the step ran, as configured; Native reports that
	// a native image's entrypoint ran it.
	Command string
	Native  bool
	// ExitCode is the exit status of a command that ended on its own or was
	// killed for memory (OOMKilled); nil when none was recorded.
	ExitCode  *int32
	OOMKilled bool
}

// DeployProgressSource lists an App's deploy rows, newest-first, created
// before `end` (zero = no upper bound), bounded to a reasonable page by the
// implementation. nil => no synthesis (byte-identical prior behavior). The
// resource key is the public srv- id — the store's app_id — so legacy
// label-less Apps simply resolve to no rows.
type DeployProgressSource func(ctx context.Context, resource string, end time.Time) ([]DeployProgress, error)

// These are store.DeployCreated/DeployQueued/DeployBuildInProgress. The logs
// domain stays store-free (DeployProgress carries the status as a plain
// string), so the values the tail branches on are restated here rather than
// imported.
const (
	deployStatusCreated             = "created"
	deployStatusQueued              = "queued"
	deployStatusBuildInProgress     = "build_in_progress"
	deployStatusPreDeployInProgress = "pre_deploy_in_progress"
	deployStatusPreDeployFailed     = "pre_deploy_failed"
	deployStatusCanceled            = "canceled"
	// store.PreDeploySucceeded, a row's pre_deploy_status.
	preDeploySucceeded = "succeeded"
)

// buildWait is the App's CURRENT reason for a not-yet-running build, read from
// the `Ready` condition the operator writes (`BuildQueued` for every
// dispatched-but-not-running wait, `RegistryCredsPending` for the pre-dispatch
// registry window). Zero value = nothing to narrate.
type buildWait struct {
	Reason  string
	Message string
}

// progressContext is the App-derived input to line synthesis: the fields that
// shape the lines (repo/branch/type), the App's current queued-wait reason, and
// the object key a live tail re-reads that reason from each tick. Bundled into
// one value so the read path and the tail path cannot drift apart, and so
// neither verb grows a sixth positional string.
type progressContext struct {
	repo        string
	branch      string
	serviceType string
	wait        buildWait
	hook        hookRun
	oidc        oidcRefusal
	// runs is a cron job's run history (status.runs), whose run lines an app
	// read and tail carry (cronRunLines, w6/m1166); nil for other Apps.
	runs      []appv1alpha1.CronRun
	namespace string
	name      string
}

func (pc progressContext) isBuildSource() bool {
	return pc.serviceType == appv1alpha1.TypeBuildSource
}

// oidcRefusal is the release whose environment asked for Managed OIDC tokens
// it does not get (status.managedOIDC): its workspace plan does not include
// them (w2/m477), its GCP variables are not ones Google can take (w2/m479),
// or its MONGODB_ATLAS_OIDC_AUDIENCE is empty, over 255 bytes or reserved
// (w41/m6). lines are the deploy log's explanations; the zero value is none.
type oidcRefusal struct {
	generation int64
	lines      []string
}

// appOIDCRefusal reads the App's current release decision. Only the running
// release's is kept, so an older deploy's log stops carrying the lines once a
// newer release replaces the decision.
func appOIDCRefusal(app *appv1alpha1.App) oidcRefusal {
	st := app.Status.ManagedOIDC
	var lines []string
	var triggers []string
	for _, p := range appv1alpha1.ManagedOIDCProvidersNamed(st.Refused()) {
		triggers = append(triggers, p.Trigger)
	}
	if len(triggers) > 0 {
		lines = append(lines, oidcRefusalLine(triggers))
	}
	if st != nil && st.GCP != nil && st.GCP.Refused != "" {
		lines = append(lines, "==> "+st.GCP.Refused)
	}
	if st != nil && st.MongoDBAtlas != nil && st.MongoDBAtlas.Refused != "" {
		lines = append(lines, "==> "+st.MongoDBAtlas.Refused)
	}
	if len(lines) == 0 {
		return oidcRefusal{}
	}
	return oidcRefusal{generation: st.Generation, lines: lines}
}

// oidcRefusalLine is the deploy log's explanation, in Render's own words for
// the plan rule (render.com/docs/oidc: "With a Pro workspace or higher").
func oidcRefusalLine(triggers []string) string {
	named, verb := triggers[0], "is"
	if n := len(triggers); n > 1 {
		named, verb = strings.Join(triggers[:n-1], ", ")+" and "+triggers[n-1], "are"
	}
	return "==> Managed OIDC requires a Pro workspace or higher: " + named + " " + verb + " set, but no identity token is mounted"
}

// hookRun is the App's latest initialDeployHook run (status.initialDeployHook,
// w33/m435): the one-time command the operator starts after a release is
// live. The zero value is no run.
type hookRun struct {
	generation int64 // the release generation that was live when it started
	status     string
	message    string
	startedAt  time.Time
	finishedAt time.Time // zero while it runs
}

// appHookRun reads the App's recorded hook run; a record with no start time
// narrates nothing.
func appHookRun(app *appv1alpha1.App) hookRun {
	run := app.Status.InitialDeployHook
	if run == nil {
		return hookRun{}
	}
	started, err := time.Parse(time.RFC3339, run.StartedAt)
	if err != nil {
		return hookRun{}
	}
	out := hookRun{generation: run.Generation, status: run.Status, message: run.Message, startedAt: started}
	if finished, err := time.Parse(time.RFC3339, run.FinishedAt); err == nil {
		out.finishedAt = finished
	}
	return out
}

// ranFor reports whether the run belongs to d: the hook starts only once d's
// release is live, so only a row that went live under the run's generation.
func (h hookRun) ranFor(d DeployProgress) bool {
	return h.generation > 0 && h.generation == d.Generation && !d.FinishedAt.IsZero() &&
		(d.Status == "live" || d.Status == "deactivated")
}

// newProgressContext snapshots an App CR for narration.
func newProgressContext(app *appv1alpha1.App) progressContext {
	if app == nil {
		return progressContext{}
	}
	return progressContext{
		repo:        app.Spec.Repo,
		branch:      app.Spec.Branch,
		serviceType: app.Spec.Type,
		wait:        appBuildWait(app),
		hook:        appHookRun(app),
		oidc:        appOIDCRefusal(app),
		runs:        appCronRuns(app),
		namespace:   app.Namespace,
		name:        app.Name,
	}
}

// appBuildWait extracts the queued-wait reason from an App's `Ready` condition,
// matching the same currency rule the deploy projector uses
// (store.failureReasonFor): only the condition observed for THIS generation
// counts, so a stale reason from a superseded spec is never narrated. Any
// reason other than the two wait reasons means the App is not waiting to build,
// which is the empty (silent) answer.
func appBuildWait(app *appv1alpha1.App) buildWait {
	if app == nil {
		return buildWait{}
	}
	for i := range app.Status.Conditions {
		c := &app.Status.Conditions[i]
		if c.Type != appv1alpha1.ConditionReady || c.ObservedGeneration != app.Generation {
			continue
		}
		switch c.Reason {
		case appv1alpha1.ReasonBuildQueued, appv1alpha1.ReasonRegistryCredsPending, appv1alpha1.ReasonDatastorePending, appv1alpha1.ReasonServicePending:
			return buildWait{Reason: c.Reason, Message: c.Message}
		}
		return buildWait{}
	}
	return buildWait{}
}

// The queued-wait narration vocabulary. Exactly two shapes reach a tenant:
// its OWN workspace's slot usage, and a countless, tenant-neutral line for
// every wait whose cause lives outside this workspace.
//
// SECURITY (m99 t002): the operator's `Ready` message is platform-internal
// text. The cluster-wide cap message ("cluster has 4/4 concurrent builds
// active…") counts OTHER tenants' builds, and the scheduler wait ("waiting for
// build capacity: <kube scheduler message>") names nodes, taints and quotas.
// Neither may be echoed. waitLine is therefore an allow-list that renders
// operator text only for the one message shape that is provably this
// workspace's own, and falls back to the neutral line for everything else —
// including any wait message a newer operator invents.
const (
	waitLineNeutral          = "==> Waiting for platform build capacity"
	waitLineRegistryCreds    = "==> Preparing registry credentials"
	waitLineDatastore        = "==> Waiting for a linked datastore to become available"
	waitLineService          = "==> Waiting for a linked service to go live"
	workspaceCapMessageStart = "workspace has "
	workspaceCapMessageEnd   = " concurrent builds active; waiting for a slot"
)

// waitLine renders the tenant-visible line for a queued wait; "" when there is
// nothing to say.
func waitLine(w buildWait) string {
	switch w.Reason {
	case appv1alpha1.ReasonRegistryCredsPending:
		return waitLineRegistryCreds
	case appv1alpha1.ReasonDatastorePending:
		if line, ok := datastoreWaitLine(w.Message); ok {
			return line
		}
		return waitLineDatastore
	case appv1alpha1.ReasonServicePending:
		if line, ok := serviceWaitLine(w.Message); ok {
			return line
		}
		return waitLineService
	case appv1alpha1.ReasonBuildQueued:
		if counts, ok := workspaceCapCounts(w.Message); ok {
			return "==> Waiting for a build slot: this workspace has " + counts + " builds running"
		}
		if line, ok := buildDatastoreWaitLine(w.Message); ok {
			return line
		}
		return waitLineNeutral
	}
	return ""
}

// datastoreWaitLine recognizes the operator's allow-listed datastore wait
// sentences for a runtime release (w6/184), validating the datastore id so
// free-form operator text can never reach a tenant.
func datastoreWaitLine(message string) (string, bool) {
	code, params, ok := appv1alpha1.ParseDeployReason(message)
	if !ok {
		return "", false
	}
	switch code {
	case appv1alpha1.DeployReasonWaitingDatabase, appv1alpha1.DeployReasonWaitingKeyValue:
		if len(params) == 1 && isDatastoreID(params[0].Value) {
			return "==> " + appv1alpha1.FormatDeployReason(code, params...), true
		}
	}
	return "", false
}

// serviceWaitLine recognizes the operator's allow-listed linked-service wait
// sentence for a runtime release (w6/189), validating the service id so
// free-form operator text can never reach a tenant.
func serviceWaitLine(message string) (string, bool) {
	code, params, ok := appv1alpha1.ParseDeployReason(message)
	if !ok || code != appv1alpha1.DeployReasonWaitingService {
		return "", false
	}
	if len(params) == 1 && isDatastoreID(params[0].Value) {
		return "==> " + appv1alpha1.FormatDeployReason(code, params...), true
	}
	return "", false
}

// buildDatastoreWaitLine recognizes the operator's allow-listed datastore and
// linked-service wait sentences for a queued build (w8/m129, w6/184, w6/189).
func buildDatastoreWaitLine(message string) (string, bool) {
	parts, remainder := appv1alpha1.ParseDeployReasonParts(message)
	if len(parts) != 1 || remainder != "" {
		return "", false
	}
	switch parts[0].Code {
	case appv1alpha1.DeployReasonQueuedDatabase, appv1alpha1.DeployReasonQueuedKeyValue, appv1alpha1.DeployReasonQueuedService:
		if len(parts[0].Params) == 1 && isDatastoreID(parts[0].Params[0].Value) {
			return "==> " + parts[0].Text, true
		}
	case appv1alpha1.DeployReasonQueuedDatastore:
		return "==> " + parts[0].Text, true
	}
	return "", false
}

// isDatastoreID restricts allow-listed datastore wait parameters to a single
// Kubernetes resource identifier (lowercase ASCII alphanumeric and hyphens).
func isDatastoreID(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
			return false
		}
	}
	return true
}

// workspaceCapCounts recognizes the per-workspace concurrency-cap message and
// returns its `<active>/<limit>` fragment. The match is exact on both ends and
// the fragment must be two digit runs around a single slash, so the only
// operator-authored bytes that can ever reach a tenant are that workspace's own
// two numbers — never free-form text, and never the `cluster` noun's counts.
func workspaceCapCounts(message string) (string, bool) {
	rest, ok := strings.CutPrefix(message, workspaceCapMessageStart)
	if !ok {
		return "", false
	}
	counts, ok := strings.CutSuffix(rest, workspaceCapMessageEnd)
	if !ok {
		return "", false
	}
	active, limit, ok := strings.Cut(counts, "/")
	if !ok || !digitsOnly(active) || !digitsOnly(limit) {
		return "", false
	}
	return counts, true
}

func digitsOnly(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// progressEntry is one platform line of the build of the deploy named owner
// (its buildOwner: a service's deploy id, a Build Source carrier's bld- id),
// stamped at t. It carries its build's `bld-` id (store.DeployBuildID), as
// Render's build narration does (w6/m1167), is named by owner in logID, and
// names no instance, as a build line names none (w6/m1163).
func progressEntry(owner string, t time.Time, msg string) LogEntry {
	return LogEntry{
		Timestamp: t.UTC().Format(time.RFC3339Nano),
		Message:   msg,
		Labels: map[string]string{
			LabelType:   LogTypeBuild,
			LabelBuild:  store.DeployBuildID(owner),
			"container": progressContainer,
		},
		idOwner: owner,
	}
}

// rolloutEntry is one platform line of the deploy deployID's rollout, stamped
// at t: an app line that names no build and no instance, as Render's
// `==> Deploying...` through `==> Detected service running on port <p>` carry
// `resource` and `type: app` alone (read live 2026-12-24, w6/m1166). Its id
// still names the deploy (idOwner), as it did while it was a build line.
func rolloutEntry(deployID string, t time.Time, msg string) LogEntry {
	return LogEntry{
		Timestamp: t.UTC().Format(time.RFC3339Nano),
		Message:   msg,
		Labels:    map[string]string{LabelType: LogTypeApp, "container": progressContainer},
		idOwner:   deployID,
	}
}

// rolloutWrittenEntry is a rollout line Render's native instance writes, which
// the deploy log narrates from the row (`==> Running '<command>'` for an image
// that predates native-init's own line): a rolloutEntry with the level its
// words name, as buildWrittenEntry gives a build's.
func rolloutWrittenEntry(deployID string, t time.Time, msg string) LogEntry {
	e := rolloutEntry(deployID, t, msg)
	e.Labels[LabelLevel] = buildLevel(msg)
	return e
}

// isPlatformLine reports whether e is one of the platform's narrated lines
// (progressEntry, rolloutEntry, a cron run's), which no pod wrote: its
// instance, a restart line's, is already the instance's public id.
func isPlatformLine(e LogEntry) bool {
	return e.Labels["container"] == progressContainer
}

// lineWriter makes one of the deploy deployID's lines, stamped at t:
// progressEntry for the platform's, buildWrittenEntry for its build's, and
// their rollout twins.
type lineWriter func(deployID string, t time.Time, msg string) LogEntry

// phaseWriters are the writers of one phase of a deploy's log: the platform's
// own lines and the lines its build or instance writes.
type phaseWriters struct {
	platform, written lineWriter
}

var (
	buildPhase   = phaseWriters{progressEntry, buildWrittenEntry}
	rolloutPhase = phaseWriters{rolloutEntry, rolloutWrittenEntry}
)

// buildWrittenEntry is a line Render's build or native instance writes, which
// the deploy log narrates from the row: the clone lines and lost-access notice,
// the empty build command line, the publish step's output and `==> Running
// '<command>'`. bex's build pod and native-init write the same lines where
// their output reaches the log. Render's log API gives each the level its
// words name (buildLevel), where the platform's own lines carry no level
// (ivanseibel/tretta's 04b-render-logs.json, w4/837), so a level read judges
// each narrated line as it judges the written one.
func buildWrittenEntry(deployID string, t time.Time, msg string) LogEntry {
	e := progressEntry(deployID, t, msg)
	e.Labels[LabelLevel] = buildLevel(msg)
	return e
}

// styled is line, a plain `==> <text>` narration line, written in Render's
// form f (w32/m576). Each line is given its form where it is written: Render's
// own where a capture of Render's log API shows the line, renderlog.Plain for
// bex's own lines and for Render's lines no capture shows with their codes
// (w32/085). The constants keep the plain words, which displayText gives back.
func styled(f renderlog.Form, line string) string {
	return f.Line(strings.TrimPrefix(line, renderlog.Plain.Open))
}

// progressLines renders the platform lines a deploy row has earned so far.
// Only observed moments produce lines. A build's clone step writes Render's
// clone lines itself, so a deploy whose row records it gets none here
// (sourceLines, w6/m771). `deactivated` keeps its live line: finished_at
// records when this deploy went live; its later replacement is outside this
// deploy's own story.
//
// A row still `queued` also earns the wait line for pc.wait: the whole point of
// m99 is that a capacity wait reads differently from a stuck deploy. It is
// timestamped at CreatedAt (the moment the wait began) so the line is
// deterministic across reads — identical reasons collapse to one id, and a
// CHANGED reason is a new id — which is what makes the tail's dedupe "re-emit
// on change, never per tick" for free.
func progressLines(d DeployProgress, pc progressContext) []LogEntry {
	return buildProgressLines(d, pc, true, false)
}

// deploySource resolves the Git repo and branch used to narrate d (w32/m608).
// A row that recorded its own Repo always uses its own Repo and Branch, never
// borrowing from the current App. A row with an explicit Image (prebuilt image,
// image override, rollback, container restart) never borrows a Git repo. Only
// pre-migration rows with neither Repo nor Image fall back to pc.
func deploySource(d DeployProgress, pc progressContext) (repo, branch string) {
	if d.Repo != "" {
		return d.Repo, d.Branch
	}
	if d.Image != "" {
		return "", ""
	}
	return pc.repo, pc.branch
}

// sourceEntries are the lines a deploy that built from repo writes when it
// starts, by how its release was cloned (DeployProgress.CloneLines, w6/m771).
// A build whose clone step writes Render's `==> Cloning from` and
// `==> Checking out commit` gets none here, unless a direct publish handed it
// the release after this log had opened with that publish's clone
// (CloneStartedAt, w3-routine/259): the build writes the lines after
// `==> Cloning from` only. A static site's direct publish gets the same two
// lines from its row, since its clone's output reaches no build log (narratedCloneEntries),
// stamped at the clone's own start and checkout moments when recorded (w6/225;
// rows an older operator wrote keep d.StartedAt), then Render's `==> Empty build command; skipping build` once
// the clone checked out: a direct publish is a site with no build command, and
// runs none (w6/m782). A root directory the checkout did not hold stops
// Render's build before that line (w6/219), and so does a clone that failed
// after its checkout on a submodule or a link (w41/038). A row an older
// operator built keeps bex's own `==> Building from`.
func sourceEntries(owner string, d DeployProgress, repo, branch string) []LogEntry {
	switch d.CloneLines {
	case appv1alpha1.CloneLinesBuild:
		if d.CloneStartedAt.IsZero() {
			return nil
		}
		return cloningEntries(owner, d, repo, cloneStartMoment(d))
	case appv1alpha1.CloneLinesNarration:
		return narratedCloneEntries(owner, d, repo, branch)
	}
	return []LogEntry{progressEntry(owner, d.StartedAt, buildingFromLine(repo, branch, d.Commit))}
}

// narratedCloneEntries are Render's clone lines (and empty-build line) for a
// direct publish: Render's plain lost-access notice when the installation no
// longer grants the repository (w6/223), the repository it cloned, then, once
// its row shows the clone got past the checkout (cloneCheckedOut), what git
// printed as it checked out (w41/034), the commit it checked out when the row
// records the full commit, and Render's empty-build line once the clone got as
// far as the build command (reachedBuildCommand). Cloning from and Checking
// out commit carry Render's BuildShell form, as the build's clone writes
// them. git's lines are written as printed, each meter one line of its
// updates, as a build's clone step prints them between the two (w41/025).
//
// They are narrated as the clone runs, once the row records its start, as
// Render's arrive (w3-routine/259). A root directory holding a dependency
// manifest may still hand the release over to a native build (w6/m786); that
// build's clone leaves out the lines narrated here and the row keeps writing
// them (sourceEntries), so a live tail and a later read alike hold them once
// (w6/229). A row that records no start narrates nothing until its clone has
// settled (directCloneSettled), since a build it hands over to writes them all.
//
// When the operator recorded CloneStartedAt / CloneCheckedOutAt (w6/225),
// Cloning from (and any lost-access notice) is stamped at CloneStartedAt and
// Checking out commit (and Empty build command) at CloneCheckedOutAt, clamped
// to [d.CreatedAt+1ms, d.FinishedAt] so whole-second kubelet timestamps never
// sort ahead of the deploy's start window (or a pre-cutoff `==> Build queued`)
// or after the close.
func narratedCloneEntries(owner string, d DeployProgress, repo, branch string) []LogEntry {
	if d.CloneStartedAt.IsZero() && !directCloneSettled(d) {
		return nil
	}
	cloningAt := cloneStartMoment(d)
	checkedOutAt := cloningAt
	if !d.CloneCheckedOutAt.IsZero() {
		checkedOutAt = d.CloneCheckedOutAt
		if checkedOutAt.Before(cloningAt) {
			checkedOutAt = cloningAt
		}
		if !d.FinishedAt.IsZero() && checkedOutAt.After(d.FinishedAt) {
			checkedOutAt = d.FinishedAt
		}
	}
	out := cloningEntries(owner, d, repo, cloningAt)
	if cloneCheckedOut(d) {
		for line := range strings.SplitSeq(d.CloneCheckoutOutput, "\n") {
			if line = strings.TrimSpace(line); line != "" {
				out = append(out, buildWrittenEntry(owner, checkedOutAt, line))
			}
		}
		if core.ValidCommitSHA(d.Commit) {
			out = append(out, buildWrittenEntry(owner, checkedOutAt, renderlog.BuildShell.Line(renderlog.CheckingOutCommit(d.Commit, cmp.Or(branch, appv1alpha1.DefaultBranch)))))
		}
		if reachedBuildCommand(d) {
			out = append(out, buildWrittenEntry(owner, checkedOutAt, renderlog.BuildShell.Line(renderlog.EmptyBuildCommand)))
		}
	}
	return out
}

// cloneStartMoment is when d's log stamps `==> Cloning from`: its recorded
// clone start inside the deploy's own window, else d.StartedAt.
func cloneStartMoment(d DeployProgress) time.Time {
	if d.CloneStartedAt.IsZero() {
		return d.StartedAt
	}
	at := d.CloneStartedAt
	if !d.CreatedAt.IsZero() && !at.After(d.CreatedAt) {
		at = d.CreatedAt.Add(rolloutLineStep)
	}
	if !d.FinishedAt.IsZero() && at.After(d.FinishedAt) {
		at = d.FinishedAt
	}
	return at
}

// cloningEntries are the lines a direct publish's log opens its clone with, at
// the moment at: the lost-access notice when the row records one, then
// `==> Cloning from`. They keep d.StartedAt as their idStamp when at differs,
// so a live tail that emitted them before CloneStartedAt arrived or was
// clamped does not emit them again.
func cloningEntries(owner string, d DeployProgress, repo string, at time.Time) []LogEntry {
	entry := func(msg string) LogEntry {
		e := buildWrittenEntry(owner, at, msg)
		if !at.Equal(d.StartedAt) {
			e.idStamp = d.StartedAt.UTC().Format(time.RFC3339Nano)
		}
		return e
	}
	var out []LogEntry
	if d.CloneAccessLost {
		out = append(out, entry(renderlog.Plain.Line(renderlog.LostRepoAccess)))
	}
	return append(out, entry(renderlog.BuildShell.Line(renderlog.CloningFrom(renderlog.CloneURL(repo)))))
}

// directCloneSettled reports whether a direct publish's clone has exited and
// will not hand its release over to a native build (w6/229). While the deploy
// is created, queued or build_in_progress, the clone has not cleared the
// hand-over check (w6/m786).
func directCloneSettled(d DeployProgress) bool {
	switch d.Status {
	case deployStatusCreated, deployStatusQueued, deployStatusBuildInProgress:
		return false
	}
	return true
}

// cloneCheckedOut reports whether a direct publish's row shows its clone
// checked the commit out: the row records when, or the deploy went on to
// publish, or failed on a root or publish directory the checkout did not hold
// (missingDirectory).
// A clone still running, one that failed on the tenant's source (a branch or
// commit it could not fetch, or a Git LFS download its checkout failed on,
// w41/032, among them) and a cancel say nothing about it.
// An update failure before the clone checked out (infrastructure that killed
// the publish first) recorded no checkout moment, and the log must not
// narrate a checkout that never ran; a failure after it recorded when it did.
func cloneCheckedOut(d DeployProgress) bool {
	if !d.CloneCheckedOutAt.IsZero() {
		return true
	}
	switch d.Status {
	case deployStatusCreated, deployStatusQueued, deployStatusBuildInProgress, deployStatusCanceled, "update_failed":
		return false
	case "build_failed":
		return missingDirectory(d)
	}
	return true
}

// missingDirectory reports a direct publish that failed on a root or publish
// directory its checkout did not hold (w6/219, w8/395).
func missingDirectory(d DeployProgress) bool {
	return missingDirectoryLine(publishFailureLine(d))
}

// reachedBuildCommand reports whether a direct publish whose clone checked
// out got as far as Render's build command, which its log then says it
// skipped. Not when the checkout held no root directory, which Render's log
// reports before that line (w6/219), and not when the clone itself then
// failed on the tenant's source, on a submodule it could not fetch or a
// directory that leaves the repository, whose reason is the clone's own
// sentence and not the publish step's output (w41/038): a build's log ends
// at its clone's failure there too.
func reachedBuildCommand(d DeployProgress) bool {
	if d.Status != "build_failed" {
		return true
	}
	line := publishFailureLine(d)
	return line != "" && !renderlog.IsMissingRootDirectory(line)
}

// publishFailureLine is the first line a direct publish's failing step said
// (appv1alpha1.PublishOutput), "" for any other failure.
func publishFailureLine(d DeployProgress) string {
	output, ok := appv1alpha1.PublishOutput(strings.TrimSpace(d.FailureReason))
	if !ok {
		return ""
	}
	first, _, _ := strings.Cut(output, "\n")
	return first
}

// missingDirectoryLine reports Render's line for a root or publish directory
// that does not exist, its marker dropped: the publish step's only lines
// Render's log writes as narration.
func missingDirectoryLine(line string) bool {
	return renderlog.IsMissingRootDirectory(line) || renderlog.IsMissingPublishDirectory(line)
}

func buildingFromLine(repo, branch, commit string) string {
	ref := commit
	if len(ref) > 7 {
		ref = ref[:7]
	}
	if ref == "" {
		ref = branch
	}
	if ref != "" {
		return fmt.Sprintf("==> Building from %s@%s", repo, ref)
	}
	return fmt.Sprintf("==> Building from %s", repo)
}

// buildQueuedCutoff is when Git deploys stopped opening with bex's own
// `==> Build queued` line (w6/226): deploys created before it keep the line
// they always read, while deploys created on or after it (both service builds
// and Build Source builds) omit it so their build logs open with Render's
// clone (or cache) line. Active queued-wait reasons (`waitLine`) still appear
// while a deploy is `queued` and disappear once it starts.
var buildQueuedCutoff = time.Date(2026, time.December, 6, 0, 0, 0, 0, time.UTC)

func buildProgressLines(d DeployProgress, pc progressContext, includeClosing, holdPreDeployEnd bool) []LogEntry {
	repo, branch := deploySource(d, pc)
	isBuildSource := pc.isBuildSource()
	owner := buildOwner(isBuildSource, d.ID)
	if isBuildSource {
		// An image-backed Build Source never builds (ADR097); emit no
		// build or runtime rollout narration for it.
		if repo == "" {
			return nil
		}
		var out []LogEntry
		add := func(t time.Time, msg string) { out = append(out, progressEntry(owner, t, msg)) }
		if !d.CreatedAt.IsZero() {
			if d.CreatedAt.Before(buildQueuedCutoff) {
				add(d.CreatedAt, "==> Build queued")
			}
			if d.Status == deployStatusQueued && d.StartedAt.IsZero() && d.FinishedAt.IsZero() {
				if line := waitLine(pc.wait); line != "" {
					add(d.CreatedAt, line)
				}
			}
		}
		if !d.StartedAt.IsZero() {
			out = append(out, sourceEntries(owner, d, repo, branch)...)
		}
		// Build Source carriers never run pre-deploy, rollout, port scans,
		// live URLs, or Managed OIDC (ADR097 §Decision 1, ADR116 D12).
		if includeClosing && !d.FinishedAt.IsZero() {
			out = append(out, closingEntries(owner, d, pc.serviceType, buildPhase)...)
		}
		return out
	}
	// A build story is owed only by a deploy that actually built (w4/m110
	// t004). Every repo-backed deploy used to get one, so a rollback and a
	// config-change rollout that reused the active artifact each read as a
	// 14-30s build: `==> Build queued` / `==> Building from <repo>@<sha>` with
	// no build steps between them and no Build events behind them. The lines
	// were synthesized from the row's own timestamps, which are observed —
	// but their WORDING asserted a build nobody ran.
	//
	// Absence of evidence counts only once the deploy is OVER: build_started is
	// written by the reconciler as it observes the dispatch, so an in-flight
	// row may legitimately have no fact yet (a still-queued deploy has none by
	// design — there is no build to report until a slot opens). A terminal row
	// with no build fact, though, is settled: nothing will arrive later, and a
	// missing fact for a build that did run costs only the two synthetic lines
	// — which is the safe direction to be wrong in.
	built := repo != ""
	if !d.FinishedAt.IsZero() {
		built = built && d.Built
	}
	// The build's lines are build lines, and from `==> Deploying...` on the
	// rollout's are app lines that name no build and no instance, as on
	// Render (read live 2026-12-24, w6/m1166). A deploy that ran no build
	// opens with its rollout, as Render's platform-run redeploy and a cron
	// job's rollout do, so every line of it is an app line. A static site's
	// whole log is its build's: Render's static deploy shows Build logs alone.
	static := pc.serviceType == appv1alpha1.TypeStaticSite
	opening, rollout := buildPhase, rolloutPhase
	switch {
	case static:
		rollout = buildPhase
	case !built:
		opening = rolloutPhase
	}
	startsService := !built && startsImage(d, repo, pc.serviceType)
	var out []LogEntry
	add := func(t time.Time, msg string) { out = append(out, opening.platform(owner, t, msg)) }
	if !d.CreatedAt.IsZero() {
		switch {
		case startsService:
			// Render's log of an image's deploy has no line before
			// `==> Starting service...` (w6/504).
		case !built:
			add(d.CreatedAt, "==> Deploy queued")
		case d.CreatedAt.Before(buildQueuedCutoff):
			add(d.CreatedAt, "==> Build queued")
		}
		for _, line := range queuedWaitLines(d, pc.wait) {
			add(d.CreatedAt, line)
		}
	}
	if !d.StartedAt.IsZero() {
		switch {
		case built:
			out = append(out, sourceEntries(owner, d, repo, branch)...)
		case d.PlatformImage, startsService:
			// Render's own line opens the rollout (rolloutLines). A Git-backed
			// service's restart, rollback or config-change deploy reruns bex's
			// own build, a registry path the user never configured.
		case d.Image != "":
			// A rollback to an image the user configured, or a cron job's
			// deploy of one, which no Render log shows (w32/085): the row
			// carries the image, so name it.
			add(d.StartedAt, fmt.Sprintf("==> Deploying image %s", d.Image))
		default:
			// Repo-backed, but no build ran and the row names no image: a
			// rollout of the artifact already active. Narrate the rollout.
			add(d.StartedAt, "==> Rolling out the current release")
		}
		if d.RollbackRuntimeNote != "" {
			add(d.StartedAt, "==> "+d.RollbackRuntimeNote)
		}
		// The operator decides a release's token mounts as it projects
		// the release, after the deploy started.
		if pc.oidc.generation > 0 && pc.oidc.generation == d.Generation {
			for _, line := range pc.oidc.lines {
				add(d.StartedAt, line)
			}
		}
	}
	out = append(out, preDeployLinesWith(d, !holdPreDeployEnd)...)
	if holdPreDeployEnd {
		return out
	}
	rolloutOpening := ""
	switch {
	case startsService:
		rolloutOpening = startingServiceLine
	case (repo != "" && d.Built) || d.PlatformImage:
		rolloutOpening = deployingLine
	}
	out = append(out, rolloutLines(d, rolloutOpening, includeClosing, rollout)...)
	out = append(out, portScanLines(d, rollout)...)
	roll := func(t time.Time, msg string) { out = append(out, rollout.platform(owner, t, msg)) }
	if includeClosing && !d.FinishedAt.IsZero() {
		closing := rollout
		if closesBuild(d, built) {
			closing = buildPhase
		}
		out = append(out, closingEntries(owner, d, pc.serviceType, closing)...)
		// Each line of the block has its own moment: a line's id is its
		// instance, moment and text, and the block repeats two of its lines.
		for i, msg := range primaryURLLines(d) {
			roll(d.FinishedAt.Add(time.Duration(i+1)*primaryURLLineStep), msg)
		}
	}
	// The confirmation is earned at its own timestamp, independent of
	// the deploy's verdict and the latter's catch-up window.
	if at := portConfirmationAt(d, pc); !at.IsZero() && !at.After(d.ReadAt) {
		roll(at, styled(renderlog.PlatformSuccess, fmt.Sprintf(detectedPortLineFormat, d.DetectedHTTPPort)))
		roll(at, styled(renderlog.PlatformSuccess, portScanDocsLine))
	}
	return out
}

// startsImage reports whether d, which ran no build, is a deploy whose log
// Render opens with `==> Starting service...`: an image-backed service's first
// deploy, its redeploy, its restart or a saved change's deploy. A rollback and
// a cron job's deploy, which starts no service, are not: no Render log of
// either is read (w32/085). A deploy that waits for the one ahead of it records
// its image only as it runs, so one with no source at all is an image's too;
// its log would otherwise lose a line as it starts.
func startsImage(d DeployProgress, repo, serviceType string) bool {
	if d.Rollback || d.PlatformImage || serviceType == appv1alpha1.TypeCronJob {
		return false
	}
	return d.Image != "" || (repo == "" && d.StartedAt.IsZero())
}

// closesBuild reports whether d's closing lines are its build's verdict: a
// build that failed, a pre-deploy step that failed (the shipper files the
// step's output under build, and its narration is a build line), and a cancel
// of a deploy that built or ran its step before the rollout started. A
// rollout's verdict, live or failed, a cancel during it and a cancel of a
// deploy that ran neither are the rollout's.
func closesBuild(d DeployProgress, built bool) bool {
	switch d.Status {
	case "build_failed", deployStatusPreDeployFailed:
		return true
	case deployStatusCanceled:
		return d.RolloutStartedAt.IsZero() && (built || !d.PreDeploy.StartedAt.IsZero())
	}
	return false
}

// queuedWaitLines are the wait lines d's log writes at its creation, once
// each: every dependency wait its row recorded while queued, which stay once
// the deploy starts as Render's log keeps every line it printed (w22/073),
// then the App's current wait while the row is still queued. Each keeps the
// moment and words a tail read while the deploy waited, so a tail never sends
// one twice.
func queuedWaitLines(d DeployProgress, current buildWait) []string {
	var lines []string
	add := func(w buildWait) {
		if line := waitLine(w); line != "" && !slices.Contains(lines, line) {
			lines = append(lines, line)
		}
	}
	for _, w := range d.QueuedWaits {
		add(buildWait(w))
	}
	if d.Status == deployStatusQueued && d.StartedAt.IsZero() && d.FinishedAt.IsZero() {
		add(current)
	}
	return lines
}

// liveLinesEnd is the moment of the last line d's close wrote: its live
// line's primary URL block, else the close itself.
func liveLinesEnd(d DeployProgress) time.Time {
	return d.FinishedAt.Add(time.Duration(len(primaryURLLines(d))) * primaryURLLineStep)
}

// Render's pre-deploy narration (w32/m572, w32/091), from deploy logs users
// quoted in GitHub issues (docs/ADR018/logs.md, Build logs):
// `==> Starting pre-deploy: <command>` a few seconds after the build's own last
// line, `==> Running '<command>'` when the step's container starts on a
// native runtime, the command's output, then `==> Pre-deploy complete!`
// (BerriAI/litellm#9549, ganjasan/mapsurvey#73), `==> Pre-deploy timed out`
// when stopped at its 30-minute limit (MalaysiaKaki/astrail-webmcp#10), or
// `==> Pre-deploy has failed`, after which the deploy closes `==> Exited with
// status N` and the troubleshooting line
// (Unwrenchable/ATOMIC-FIZZ-CAPS-VAULT-77-WASTELAND-GPS#82,
// dukens11-create/Flupflap#206, and status 128 for a program that cannot be
// launched in briankeane/alloy-client-portal#8 and
// ernestkasajtp-glitch/albania-sky#8). Both quote the command as configured.
const (
	preDeployStartingLineFormat = "==> Starting pre-deploy: %s"
	preDeployCompleteLine       = "==> Pre-deploy complete!"
	preDeployFailedLine         = "==> Pre-deploy has failed"
	preDeployTimedOutLine       = "==> Pre-deploy timed out"
	// preDeployStartErrorExitCode is the exit status the kubelet reports for a
	// StartError container and what Render's log closes an unlaunchable
	// pre-deploy program with (briankeane/alloy-client-portal#8; w32/091).
	preDeployStartErrorExitCode int32 = 128
)

// preDeployLines are the lines d earned from the operator's record of its
// pre-deploy step: the start at the step's launch, `==> Running '<command>'`
// at a native step container's start, and the step's own verdict at the
// moment the operator settled it, which follows the command's last output
// line. Only a step whose launch was recorded is narrated. Each line is held
// just after the one before it when its moment does not order it (a
// container's start is whole seconds), and a closed row's lines stay at or
// before its close, which records the step's failure after the operator
// settled it. The operator starts the rollout after it settles a passing
// step, so the rollout's lines follow these.
func preDeployLinesWith(d DeployProgress, includeVerdict bool) []LogEntry {
	run, last := d.PreDeploy, d.StartedAt
	if run.StartedAt.IsZero() || run.Command == "" {
		return nil
	}
	var out []LogEntry
	put := func(write lineWriter, t time.Time, msg string) {
		if !last.IsZero() && !t.After(last) {
			t = last.Add(rolloutLineStep)
		}
		if !d.FinishedAt.IsZero() && t.After(d.FinishedAt) {
			t = d.FinishedAt
		}
		last = t
		out = append(out, write(d.ID, t, msg))
	}
	add := func(t time.Time, msg string) { put(progressEntry, t, msg) }
	add(run.StartedAt, fmt.Sprintf(preDeployStartingLineFormat, run.Command))
	if run.Native && !run.ContainerStartedAt.IsZero() {
		put(buildWrittenEntry, run.ContainerStartedAt, runningLine(run.Command))
	}
	if !includeVerdict {
		return out
	}
	switch {
	case run.FinishedAt.IsZero():
	case run.Status == preDeploySucceeded:
		add(run.FinishedAt, preDeployCompleteLine)
	case preDeployTimedOut(d):
		add(run.FinishedAt, preDeployTimedOutLine)
	case preDeployExitStatus(d) != nil:
		add(run.FinishedAt, preDeployFailedLine)
	}
	return out
}

// preDeployTimedOut reports that a failed deploy's narrated pre-deploy step
// was stopped at its 30-minute window (DeployReasonPreDeployWindowExceeded),
// which Render's log closes with `==> Pre-deploy timed out`
// (MalaysiaKaki/astrail-webmcp#10; w32/091). The public excerpt ends at that
// line, so nothing follows it at the deploy's close. The control plane's own
// backstop (DeployReasonPreDeployTimedOut, whose PreDeploy.FinishedAt is zero)
// and rows an older operator recorded keep bex's own line.
func preDeployTimedOut(d DeployProgress) bool {
	run := d.PreDeploy
	if d.Status != deployStatusPreDeployFailed || run.StartedAt.IsZero() || run.Command == "" || run.FinishedAt.IsZero() ||
		run.ExitCode != nil || run.OOMKilled {
		return false
	}
	return appv1alpha1.IsPreDeployWindowExceeded(strings.TrimSpace(d.FailureReason))
}

// preDeployExitStatus is the exit status a failed deploy's narrated
// pre-deploy step ended with, which Render's log closes with: a command that
// exited non-zero on its own, or status 128 when the runtime could not launch
// its program (StartError, briankeane/alloy-client-portal#8; w32/091). nil for
// every other failure, which keeps bex's own line (or preDeployTimedOut's
// line): an image pull failure, one killed for memory, one stopped at its time
// limit, a step refused before it launched, and a deploy whose step the log
// does not narrate.
func preDeployExitStatus(d DeployProgress) *int32 {
	run := d.PreDeploy
	if d.Status != deployStatusPreDeployFailed || run.StartedAt.IsZero() || run.Command == "" || run.FinishedAt.IsZero() ||
		run.OOMKilled {
		return nil
	}
	if run.ExitCode != nil {
		if *run.ExitCode == 0 {
			return nil
		}
		return run.ExitCode
	}
	if appv1alpha1.IsPreDeployCouldNotLaunch(strings.TrimSpace(d.FailureReason)) {
		code := preDeployStartErrorExitCode
		return &code
	}
	return nil
}

// Render's rollout narration (w32/m560), from deploy logs users quoted in
// GitHub issues (docs/ADR018/logs.md, Build logs): `==>
// Deploying...` opens the rollout of every built service, native or Docker
// (DerekSopok/EMS-Kahoot#3, darthjee/ward#109); the WEB_CONCURRENCY line
// follows about 0.1 s later; and on a native runtime `==> Running
// '<command>'` comes each time the start command starts, quoted as configured
// with $PORT unexpanded (frayel/devagent#62). A prebuilt image's rollout opens
// with `==> Starting service...` in place of `==> Deploying...`, the
// WEB_CONCURRENCY line 0.06 s after it (bex's own read of Render's log API,
// 2026-12-28, w6/504) and the app's first line 18 s after it
// (lss233/kirara-ai#1498).
const (
	deployingLine            = "==> Deploying..."
	startingServiceLine      = "==> Starting service..."
	webConcurrencyLineFormat = "==> Setting WEB_CONCURRENCY=%d by default, based on available CPUs in the instance"
	runningLineFormat        = "==> Running '%s'"
	// w6/m772, w6/228: Render's line at each restart of an instance during a
	// deploy, after the exit's verdict and before the restarted run's
	// `==> Running` (BirkeHealth/moc#15; aulak11238-eng/meovv#1, 0.5 s after
	// the exit, a Dockerfile service with no `Running`; render-examples/
	// workflow-agents-workshop-ts#1). The id is the instance's public id,
	// Render's `srv-…-<5 characters>`. Written in renderlog.PlatformWarning
	// (yellow marker, bold text), as MichaelAbateTSU/TradeAgent's Render log
	// API captures show.
	instanceRestartedLineFormat = "==> Instance %s restarted"
	// rolloutLineStep is how far a rollout line is held after the line before
	// it when their moments do not order them.
	rolloutLineStep = time.Millisecond
)

// hasFirstExitVerdict reports that d settled update_failed with a recorded
// first non-OOM app-container exit before close, so its single
// `==> Exited with status N` and troubleshooting pair belong right after run
// 1's exit rather than at d.FinishedAt (w32/m591). Never true while the deploy
// is still open, for eventually-live deploys, or for timeouts / OOM kills.
func hasFirstExitVerdict(d DeployProgress) bool {
	return d.Status == "update_failed" && !d.FinishedAt.IsZero() && !d.TimedOut && !d.OOMKilled &&
		!d.FirstExitAt.IsZero() && d.FirstExitCode != nil && !d.FirstExitAt.After(d.FinishedAt)
}

// rolloutLines are the lines d earned from the operator's record of its
// rollout: opening at the rollout's start (`==> Deploying...` for a deploy that
// built or reruns bex's own build, `==> Starting service...` for one of a
// prebuilt image, "" for any other, which keeps bex's own line at its start),
// the WEB_CONCURRENCY line when the release's instance got that default, one
// `==> Running '<command>'` at each recorded start and restart of a native
// start command whose instance does not write that line itself, `==> Instance
// <id> restarted` when the platform noticed each recorded restart of an
// instance, on every runtime (w6/m772, w6/227), and — for a failed rollout
// with a recorded first non-OOM exit (w32/m591), when includeClosing — its
// single `==> Exited with status N` (`==> Application exited early` for status
// 0) and troubleshooting pair right after run 1's exit. An image built
// since w32/m575 writes `==> Running` itself from native-init, in the
// instance's own stream with its labels, where Render's line is
// (ivanseibel/tretta's log capture), so the deploy views that interleave the
// app's lines show it once; an older image's release keeps the narrated copy.
// A record stamped after d closed, and a start after it, are not d's. Each
// line is held just after the one before it when its moment does not order it:
// the row's start is the dispatch, in whole seconds for a deploy that ran no
// build, and the kubelet stamps a container's start in whole seconds too, so a
// start in the rollout's first second would read before it.
func rolloutLines(d DeployProgress, opening string, includeClosing bool, w phaseWriters) []LogEntry {
	verdict := includeClosing && hasFirstExitVerdict(d)
	closed := func(t time.Time) bool { return !d.FinishedAt.IsZero() && t.After(d.FinishedAt) }
	hasRollout := !d.RolloutStartedAt.IsZero() && !closed(d.RolloutStartedAt)
	if !hasRollout && !verdict {
		return nil
	}
	var out []LogEntry
	hold := func(t, after time.Time) time.Time {
		if !after.IsZero() && !t.After(after) {
			t = after.Add(rolloutLineStep)
		}
		if closed(t) {
			t = d.FinishedAt
		}
		return t
	}
	// last is the moment of the line before; unheld is the same without the
	// first exit's verdict. A line the verdict holds later keeps the id it
	// has without it (idStamp): the live tail sent it before the deploy
	// settled, and must not send it again (w6/m772).
	last, unheld := d.StartedAt, d.StartedAt
	put := func(write lineWriter, t time.Time, msg string) {
		at, own := hold(t, last), hold(t, unheld)
		last, unheld = at, own
		e := write(d.ID, at, msg)
		if !at.Equal(own) {
			e.idStamp = own.UTC().Format(time.RFC3339Nano)
		}
		out = append(out, e)
	}
	add := func(t time.Time, msg string) { put(w.platform, t, msg) }
	emitVerdict := func() {
		at := d.FirstExitAt
		// Kubelet stamps Terminated.FinishedAt in whole seconds; hold it at
		// the close of that second (as hookMoments does) so nanosecond app
		// output from run 1 in the same second sorts before the verdict and
		// run 2 in a later second sorts after it.
		if at.Nanosecond() == 0 {
			at = at.Add(time.Second - time.Nanosecond)
		}
		if !last.IsZero() && !at.After(last) {
			at = last.Add(rolloutLineStep)
		}
		if at.After(d.FinishedAt) {
			at = d.FinishedAt
		}
		last = at
		out = append(out,
			w.platform(d.ID, at, styled(renderlog.PlatformFailure, appExitLine(*d.FirstExitCode))),
			w.platform(d.ID, at, styled(renderlog.PlatformStep, troubleshootLine)),
		)
	}
	if hasRollout {
		if opening != "" {
			add(d.RolloutStartedAt, styled(renderlog.PlatformStep, opening))
		}
		if d.WebConcurrencyDefault > 0 {
			add(d.RolloutStartedAt, styled(renderlog.PlatformStep, fmt.Sprintf(webConcurrencyLineFormat, d.WebConcurrencyDefault)))
		}
	}
	narrateRunning := d.StartCommand != "" && !d.InstanceAnnounces
	if !hasRollout || (!narrateRunning && len(d.AppRestarts) == 0) {
		if verdict {
			emitVerdict()
		}
		return out
	}
	var restarts []InstanceRestart
	for _, r := range d.AppRestarts {
		if r.Instance != "" && !r.At.IsZero() && !closed(r.At) {
			restarts = append(restarts, r)
		}
	}
	// An event is one line: the restart line of instance, or a `Running` line
	// when instance is empty. restart marks both lines of a restart.
	type rolloutEvent struct {
		at       time.Time
		instance string
		restart  bool
	}
	var events []rolloutEvent
	if narrateRunning {
		// Every restart writes its own run's `Running` below, so the starts
		// left here are first runs. The oldest start always is one, even in a
		// restart's second: starts in the same second share one record.
		for i, start := range d.AppStartedAt {
			if closed(start) {
				break
			}
			restarted := slices.ContainsFunc(restarts, func(r InstanceRestart) bool { return r.At.Equal(start) })
			if i == 0 || !restarted {
				events = append(events, rolloutEvent{at: start})
			}
		}
	}
	for _, r := range restarts {
		events = append(events, rolloutEvent{at: r.stamp(), instance: r.Instance, restart: true})
		if narrateRunning {
			events = append(events, rolloutEvent{at: r.At, restart: true})
		}
	}
	// The sort is stable, so at one moment a first run's `Running` leads and a
	// restart's line precedes its run's `Running` (BirkeHealth/moc#15).
	slices.SortStableFunc(events, func(a, b rolloutEvent) int { return a.at.Compare(b.at) })
	for i, ev := range events {
		// A restart follows an exit, so one in the first exit's own second is
		// after it. A row with no restart recorded takes its second start for
		// one.
		afterExit := ev.at.After(d.FirstExitAt) ||
			(ev.restart && ev.at.Equal(d.FirstExitAt)) ||
			(i > 0 && len(restarts) == 0)
		if verdict && afterExit {
			emitVerdict()
			verdict = false
		}
		if ev.instance != "" {
			// Render labels the line with the instance it restarted, though
			// an instance filter reads it as a line that names none
			// (keepsRolloutLine, w6/m1166).
			add(ev.at, styled(renderlog.PlatformWarning, fmt.Sprintf(instanceRestartedLineFormat, ev.instance)))
			out[len(out)-1].Labels[LabelInstance] = ev.instance
		} else {
			put(w.written, ev.at, runningLine(d.StartCommand))
		}
	}
	if verdict {
		emitVerdict()
	}
	return out
}

// runningLine is the narration's copy of the native instance's `==> Running
// '<command>'`, in the instance's own form (renderlog.Instance), as
// native-init writes it for a newer image: a start command whose image
// predates that line, and a pre-deploy step's command, which native-init
// leaves to the narration (w32/m575).
func runningLine(command string) string {
	return styled(renderlog.Instance, fmt.Sprintf(runningLineFormat, command))
}

// Render's port-scan narration (w8/385, w8/389). While a web service listens
// on no port, Render's deploy log writes the scan line about a minute after
// the instance starts and about once a minute after that, then gives up with
// the timeout line about five minutes in; the docs line follows each. An app
// that binds within the first minute gets no scan line (w22/175). The deploy
// itself runs on to its 15-minute budget. The wording and the timing are
// Render's own, read from deploy logs users quoted in GitHub issues
// (docs/ADR018/logs.md, Build logs). The docs line names bex's page on the
// topic, where Render's names render.com/docs/web-services#port-binding
// (w3-routine/357).
const (
	// w32/099: Render's green port-detection pair (kush252/Sentry-AI
	// investigation_data.jsonl at 13d4e291cc; render.com/tutorials/
	// when-deploys-go-wrong/boot-and-port-binding).
	detectedPortLineFormat = "==> Detected service running on port %d"
	portScanLine           = "==> No open ports detected, continuing to scan..."
	portScanDocsLine       = "==> Docs on specifying a port: https://bex.co/docs/platform/web-services#port-rules"
	portScanTimeoutLine    = "==> Port scan timeout reached, no open ports detected. Bind your service to at least one port. " +
		"If you don't need to receive traffic on any port, create a background worker instead."
	// w8/388: Render's wording when the scan finds listeners only on
	// localhost (rkendel1/freq#97, 2026-01) and when its open ports answer
	// no HTTP (docusealco/docuseal#684, 2026-05; mx-space/core#2762,
	// 2026-07). The no-HTTP lines carry no docs line (langflow-ai/langflow#3151).
	portScanLocalhostLine        = "==> No open ports detected on 0.0.0.0, continuing to scan..."
	portScanLocalhostTimeoutLine = "==> Port scan timeout reached, no open ports detected on 0.0.0.0. " +
		"Detected open ports on localhost -- did you mean to bind one of these to 0.0.0.0?"
	portScanNoHTTPLine        = "==> No open HTTP ports detected on 0.0.0.0, continuing to scan..."
	portScanNoHTTPTimeoutLine = "==> Port scan timeout reached, no open HTTP ports detected. " +
		"If you don't need to receive public HTTP traffic, create a private service instead."
	// w8/416: once a web service sets PORT, Render scans that port alone and
	// names it (community.render.com/t/21740, 2024-05;
	// htdio-stg/deploy-templates#1, 2025-02), with no docs line.
	portScanEnvPortLine        = "==> Continuing to scan for open port %d (from PORT environment variable)..."
	portScanEnvPortTimeoutLine = "==> Port scan timeout reached, failed to detect open port %d from PORT environment variable. " +
		"Bind your service to port %d or update the PORT environment variable to the correct port."
	portScanInterval = time.Minute
	portScanTimeout  = 5 * time.Minute
)

// portScanWording is one of Render's scan narrations: the line it repeats,
// its timeout line, the docs line that follows them ("" for none), and the
// form its timeout line and that line's docs line take (w32/m576). Render's
// log API returns the plain wording's timeout and docs lines in red
// (kush252/Sentry-AI, Ishan2036924/upmyrank-poc). No capture shows the codes
// on a scan line, on the docs line after it, which Render colours as the
// line before it, or on the other wordings' timeouts, so those stay plain
// (w32/085).
type portScanWording struct {
	scan, timeout, docs string
	timeoutForm         renderlog.Form
}

// entries is line at at, followed by w's docs line when w has one, both in
// form f.
func (w portScanWording) entries(write lineWriter, id string, at time.Time, line string, f renderlog.Form) []LogEntry {
	out := []LogEntry{write(id, at, styled(f, line))}
	if w.docs != "" {
		out = append(out, write(id, at, styled(f, w.docs)))
	}
	return out
}

var (
	portScanPlain    = portScanWording{portScanLine, portScanTimeoutLine, portScanDocsLine, renderlog.PlatformFailure}
	portScanWordings = map[appv1alpha1.PortScanFinding]portScanWording{
		appv1alpha1.PortScanFoundLocalhost: {portScanLocalhostLine, portScanLocalhostTimeoutLine, portScanDocsLine, renderlog.Plain},
		appv1alpha1.PortScanFoundNoHTTP:    {portScanNoHTTPLine, portScanNoHTTPTimeoutLine, "", renderlog.Plain},
	}
)

// portScanWordingAt is the narration of d's line at t: its scan's finding's
// from the moment the finding was recorded, the plain one before, so a line
// already read keeps its text.
func portScanWordingAt(d DeployProgress, t time.Time) portScanWording {
	if d.PortScanFound == "" || t.Before(d.PortScanFoundAt) {
		return portScanPlain
	}
	if port := d.PortScanFound.EnvPort(); port > 0 {
		return portScanWording{scan: fmt.Sprintf(portScanEnvPortLine, port), timeout: fmt.Sprintf(portScanEnvPortTimeoutLine, port, port),
			timeoutForm: renderlog.Plain}
	}
	if w, ok := portScanWordings[d.PortScanFound]; ok {
		return w
	}
	return portScanPlain
}

// Render's successful port scan reports the serving port about five minutes
// after the live message (w33/021). A release replaced before then has no
// confirmation. A confirmation that was already due survives replacement.
const portConfirmationDelay = 5 * time.Minute

func portConfirmationAt(d DeployProgress, pc progressContext) time.Time {
	if (pc.serviceType != "" && pc.serviceType != appv1alpha1.TypeWebService) ||
		(d.Status != "live" && d.Status != "deactivated") || d.FinishedAt.IsZero() ||
		d.DetectedHTTPPort <= 0 || d.DetectedHTTPPort > 65535 {
		return time.Time{}
	}
	at := d.FinishedAt.Add(portConfirmationDelay)
	if !d.DeactivatedAt.IsZero() && d.DeactivatedAt.Before(at) {
		return time.Time{}
	}
	return at
}

// portScanLines are the scan lines d has earned: one a minute after its stall
// first said no port was open and one each minute after while the scan runs,
// four at most, each followed by the docs line, then the timeout line and the
// docs line five minutes after that stall. The stall itself comes seconds
// after the app starts and still drives the Events and the deploy's status;
// only the log waits the minute Render's does (w22/175). The scan ends when a
// stall says it is over or the deploy ends, and an open one runs up to the
// read. After the timeout line the rollout still serves a port found before
// its budget runs out; nothing more is written until the deploy ends. A
// deploy that failed with its scan still running before the timeout line was
// due gets it at the moment it failed, before the failure line. Each line is
// worded for what the scan had found by its moment (portScanWordingAt).
func portScanLines(d DeployProgress, phase phaseWriters) []LogEntry {
	since := d.PortScanSince
	if since.IsZero() {
		return nil
	}
	due := func(t time.Time) bool { return !t.After(d.ReadAt) }
	switch {
	case !d.PortScanUntil.IsZero():
		due = func(t time.Time) bool { return t.Before(d.PortScanUntil) }
	case !d.FinishedAt.IsZero():
		due = func(t time.Time) bool { return t.Before(d.FinishedAt) }
	}
	var out []LogEntry
	timeoutAt := since.Add(portScanTimeout)
	for at := since.Add(portScanInterval); at.Before(timeoutAt) && due(at); at = at.Add(portScanInterval) {
		w := portScanWordingAt(d, at)
		out = append(out, w.entries(phase.platform, d.ID, at, w.scan, renderlog.Plain)...)
	}
	if !due(timeoutAt) {
		if d.Status != "update_failed" || !d.PortScanUntil.IsZero() || d.FinishedAt.Before(since) {
			return out
		}
		timeoutAt = d.FinishedAt
	}
	w := portScanWordingAt(d, timeoutAt)
	return append(out, w.entries(phase.platform, d.ID, timeoutAt, w.timeout, w.timeoutForm)...)
}

// The initial deploy hook's narration (w33/m435). Render runs the hook after
// the first successful deploy, so its lines follow the deploy's live line, and
// a failure is a line in the log, never the deploy's status.
const (
	hookLineRunning   = "==> Running the initial deploy hook"
	hookLineSucceeded = "==> Initial deploy hook succeeded"
	hookLineFailed    = "==> Initial deploy hook failed"
	hookLineRetry     = "==> The deploy stays live. The hook runs again after the next deploy goes live."
)

// hookMoments are the moments of h's lines on d. The operator stamps both in
// whole seconds, so the start is held just after the lines d's live close
// wrote and the end at the close of its second: the hook's own output, which
// the pod stamps in nanoseconds, then reads between the two. finished is zero
// while the hook runs.
func hookMoments(d DeployProgress, h hookRun) (started, finished time.Time) {
	started = h.startedAt
	if live := liveLinesEnd(d).Add(time.Millisecond); started.Before(live) {
		started = live
	}
	if h.finishedAt.IsZero() {
		return started, time.Time{}
	}
	finished = h.finishedAt.Add(time.Second - time.Nanosecond)
	if finished.Before(started) {
		finished = started
	}
	return started, finished
}

// hookLines renders the lines d earned from the initial deploy hook that ran
// once it was live: one when it started, and how it ended (hookMoments).
func hookLines(d DeployProgress, h hookRun) []LogEntry {
	if !h.ranFor(d) {
		return nil
	}
	var out []LogEntry
	add := func(t time.Time, msg string) { out = append(out, progressEntry(d.ID, t, msg)) }
	started, finished := hookMoments(d, h)
	add(started, hookLineRunning)
	if finished.IsZero() {
		return out
	}
	switch h.status {
	case appv1alpha1.PreDeploySucceeded:
		add(finished, hookLineSucceeded)
	case appv1alpha1.PreDeployFailed:
		line := hookLineFailed
		if msg := strings.TrimSpace(h.message); msg != "" {
			line += ": " + msg
		}
		add(finished, line)
		add(finished, hookLineRetry)
	}
	return out
}

// storyEnd is the moment of d's last line once its hook is counted: the
// hook's end line, the zero time while it runs, else the last line d's close
// wrote (zero while d is open).
func storyEnd(d DeployProgress, h hookRun) time.Time {
	if !h.ranFor(d) {
		return liveLinesEnd(d)
	}
	_, finished := hookMoments(d, h)
	return finished
}

// Render's closing lines for a failed deploy, from deploy logs users quoted
// in GitHub issues (docs/ADR018/logs.md, Build logs): the
// verdict carries no cause, and the troubleshooting line follows it in the
// same instant. A deploy that ran out its rollout budget reads `==> Timed Out`
// since 2026-05 (vincentbellemare90-commits/Mon-bot#1, frayel/devagent#38 and
// #62; w8/391). A failed build reads `==> Build failed 😞` after its output
// (thedimlebowski/soakup#35, thephm/the-beans#417, zerot-atomic/
// TaskManagerDevOps#20), and a start command that exited `==> Exited with
// status N` (rkendel1/freq#187 and #191, darthjee/ward#109; w8/393), as does
// a pre-deploy command that exited (w32/m572). A start command that exited
// with status 0 reads `==> Application exited early` instead, with the same
// troubleshooting line after it (alessandroledda-del/Ebook-creator#7, with
// timestamps; danchik1407/dan4Bot#50; aniketjumde/AgriRent#20; w6/m772). That
// line names bex's page, where Render's names
// render.com/docs/troubleshooting-deploys (w3-routine/357).
const (
	timedOutLine     = "==> Timed Out"
	buildFailedLine  = "==> Build failed 😞"
	exitedLineFormat = "==> Exited with status %d"
	exitedEarlyLine  = "==> Application exited early"
	troubleshootLine = "==> Common ways to troubleshoot your deploy: https://bex.co/docs/platform/troubleshoot-deploys"
)

// appExitLine is Render's verdict for a start command that exited with code:
// `==> Application exited early` for status 0 and `==> Exited with status N`
// otherwise. Render's log API writes both in red, renderlog.PlatformFailure
// (w32/m576, w6/228). A pre-deploy command's exit keeps `Exited with status N`
// whatever its status (w32/m572).
func appExitLine(code int32) string {
	if code == 0 {
		return exitedEarlyLine
	}
	return fmt.Sprintf(exitedLineFormat, code)
}

// Render's primary URL block (w32/m567), from deploy logs users quoted in
// GitHub issues (docs/ADR018/logs.md, Build logs): six lines
// after a web service's `==> Your service is live 🎉`, a blank marker that
// keeps its trailing space, a rule of 59 slashes, the URL line between two
// more blank markers, and the rule again (falcon-Z/z0-auth#12,
// lelewithheart/Pixel-Breach#10 and ten more). The URL ends at its host, as
// Render's API reads give it (lss233/kirara-ai#1498, falcon-Z/z0-auth#12);
// the dashboard's viewer links it and adds a slash. A custom domain is the
// primary and counts the service's other domains (barouu78-wq/teranga-ai#417
// and mvryhan-web/video-variator-android#233, `+ 2 more domains`;
// bookorbit/bookorbit#31, `+ 1 more domain`). A static site's log has no
// block (muppetbrown/mana_meeples_singles_market#226).
const (
	primaryURLBlank    = "==> "
	primaryURLRule     = "==> ///////////////////////////////////////////////////////////"
	primaryURLLine     = "==> Available at your primary URL "
	primaryURLLineStep = time.Millisecond // each line follows the one before it by this
)

// primaryURLLines is Render's block after d's live line, from the URLs d's
// row recorded when it went live: the first is the primary, the rest are
// counted. A deploy that did not go live and a row with no record (a static
// site, a private service, a worker, a cron job, a row closed before the
// record existed) get none. Each line is green, as the live line is, the
// blank ones with the marker's space inside its colour (ivanseibel/tretta's
// and kush252/Sentry-AI's captures of Render's log API, w32/m576).
func primaryURLLines(d DeployProgress) []string {
	if (d.Status != "live" && d.Status != "deactivated") || d.FinishedAt.IsZero() || len(d.LiveURLs) == 0 {
		return nil
	}
	url := primaryURLLine + d.LiveURLs[0]
	switch more := len(d.LiveURLs) - 1; more {
	case 0:
	case 1:
		url += " + 1 more domain"
	default:
		url += fmt.Sprintf(" + %d more domains", more)
	}
	block := []string{primaryURLBlank, primaryURLRule, primaryURLBlank, url, primaryURLBlank, primaryURLRule}
	for i, line := range block {
		block[i] = styled(renderlog.PlatformSuccess, line)
	}
	return block
}

// closingLines is a finished deploy's closing line(s): Render's verdict and
// troubleshooting line for a failure Render's logs confirm, and bex's own
// terminalLines for the rest. Render's verdict names no cause; the deploy's
// failureReason and its page's header carry it, as Render shows its own.
//
// A static site's publish Job writes nothing to the build log, so what its
// failing step said comes first, as Render's log carries `==> Publish
// directory <dir> does not exist!` before its verdict (EthanM32122/cloaket#1;
// w8/395), or `==> Root directory "<dir>" does not exist. …` and its
// builder's line (w6/219), or git's own smudge error and bex's sentence for a
// Git LFS download the checkout failed on, as a build's log shows them
// (w41/032). A build's own output is in the log already, but
// the output of one that ran out of memory stops where the kernel killed it,
// so its reason, Render's "Ran out of memory (used over 8GB) while building
// your code", comes first too (w33/m590).
//
// output is the publish step's lines, which Render's build writes (and bex's
// build pod writes for a build that checks its own directories), and closing
// the platform's lines after them.
func closingLines(d DeployProgress, serviceType string) (output, closing []string) {
	if serviceType != appv1alpha1.TypeBuildSource && (hasFirstExitVerdict(d) || preDeployTimedOut(d)) {
		return nil, nil
	}
	verdict, form := rendersVerdict(d, serviceType)
	if verdict == "" {
		return nil, terminalLines(d.Status, serviceType, d.FailureReason)
	}
	if reason := strings.TrimSpace(d.FailureReason); verdict == buildFailedLine {
		if published, ok := appv1alpha1.PublishOutput(reason); ok {
			output = publishOutputLines(published)
		} else if appv1alpha1.IsBuildOutOfMemory(reason) {
			closing = narrated([]string{reason})
		}
	}
	return output, append(closing, styled(form, verdict), styled(renderlog.PlatformStep, troubleshootLine))
}

// closingEntries are closingLines as the lines of the build id at d's close,
// in the phase w closes, the publish step's output written as its build's
// (w.written), after the files its publish left out (skippingLines).
func closingEntries(id string, d DeployProgress, serviceType string, w phaseWriters) []LogEntry {
	output, closing := closingLines(d, serviceType)
	skipping := skippingLines(d.Unpublished)
	out := make([]LogEntry, 0, len(skipping)+len(output)+len(closing))
	for _, msg := range skipping {
		out = append(out, w.platform(id, d.FinishedAt, msg))
	}
	for _, msg := range output {
		out = append(out, w.written(id, d.FinishedAt, msg))
	}
	for _, msg := range closing {
		out = append(out, w.platform(id, d.FinishedAt, msg))
	}
	return out
}

// skippingLines are bex's lines for the files a static deploy's publish left
// out (w8-routine/m988): files the static-site store cannot name, and
// entries with nothing to store, a FIFO, socket or device or one that cannot
// be read (w8-routine/489). One each, at the publish's end before its closing
// line, `==> Your site is live 🎉` for a live one. They name the one cause
// that applies; a record past its room counts the rest. No capture shows what
// Render's log says for such a file (docs/ADR018/logs.md), and a Render
// visitor cannot reach one with a name the store cannot hold either
// (w8-routine/483), so the words are bex's own.
func skippingLines(u Unpublished) []string {
	var out []string
	for _, f := range u.Files {
		what := f.Path
		if strings.HasSuffix(what, "/") {
			what += " and everything in it"
		}
		why, ok := unpublishedWhy[f.Reason]
		if !ok {
			why = "it cannot be published"
		}
		out = append(out, "==> Skipping "+what+": "+why)
	}
	switch {
	case u.More == 1:
		out = append(out, "==> Skipping 1 more file that cannot be published")
	case u.More > 1:
		out = append(out, fmt.Sprintf("==> Skipping %d more files that cannot be published", u.More))
	}
	return out
}

// unpublishedWhy is why skippingLines says a file was left out, by its
// record's reason.
var unpublishedWhy = map[string]string{
	appv1alpha1.UnpublishedNotUTF8:    "its name is not UTF-8, so it cannot be published",
	appv1alpha1.UnpublishedLineFeed:   "its name holds a line feed, so it cannot be published",
	appv1alpha1.UnpublishedTooLong:    "its path is too long, so it cannot be published",
	appv1alpha1.UnpublishedNotRegular: "it is not a regular file, so it cannot be published",
	appv1alpha1.UnpublishedUnreadable: "it cannot be read, so it cannot be published",
}

// rendersVerdict is Render's verdict line for a failed deploy whose close
// Render's logs confirm, "" otherwise: a build whose own work failed (not one
// that timed out, hit an infrastructure fault or never ran), a rollout that
// ran out its budget, a start command that exited, not one the kernel killed
// for memory, and a pre-deploy command that exited or whose program could not
// be launched (preDeployExitStatus; a timed-out pre-deploy step closes at the
// step's end with `==> Pre-deploy timed out` in preDeployLines).
// Render's lines for an image pull failure, a step refused before it launched
// and an out-of-memory kill are not observed, so those keep bex's. form is the
// line's form (w32/m576): `==> Timed Out` and `==> Exited with status N` are
// red, as Render's log API returns them (Ishan2036924/upmyrank-poc,
// kush252/Sentry-AI); no capture shows the codes on `==> Build failed 😞`,
// which stays plain (w32/085).
func rendersVerdict(d DeployProgress, serviceType string) (verdict string, form renderlog.Form) {
	switch d.Status {
	case "build_failed":
		if appv1alpha1.IsBuildFailed(strings.TrimSpace(d.FailureReason)) {
			return buildFailedLine, renderlog.Plain
		}
	case deployStatusPreDeployFailed:
		if serviceType == appv1alpha1.TypeBuildSource {
			return "", renderlog.Plain
		}
		if code := preDeployExitStatus(d); code != nil {
			return fmt.Sprintf(exitedLineFormat, *code), renderlog.PlatformFailure
		}
	case "update_failed":
		if serviceType == appv1alpha1.TypeBuildSource {
			return "", renderlog.Plain
		}
		switch {
		case d.TimedOut:
			return timedOutLine, renderlog.PlatformFailure
		case d.ExitCode != nil && !d.OOMKilled:
			return appExitLine(*d.ExitCode), renderlog.PlatformFailure
		}
	}
	return "", renderlog.Plain
}

// terminalLines maps a terminal deploy status to bex's closing line(s). An
// empty reason keeps the historical bare line (w1/m48); a non-empty reason is
// appended so the CLI's type=build narration carries the same cause the events
// feed already exposes as failureReason (w5/064). Multi-line reasons become
// one stream line per segment (the feed is line-oriented).
func terminalLines(status, serviceType, reason string) []string {
	base := terminalLine(status, serviceType)
	if base == "" {
		return nil
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return []string{base}
	}
	switch status {
	case "build_failed", "pre_deploy_failed", "update_failed":
		// only failure statuses carry a failureReason into the narration
	default:
		return []string{base}
	}
	parts := strings.Split(reason, "\n")
	out := make([]string, 0, len(parts))
	if first := unmarked(parts[0]); first != "" {
		out = append(out, base+": "+first)
	} else {
		out = append(out, base)
	}
	return append(out, narrated(parts[1:])...)
}

// publishOutputLines is what a static site's publish step said, each line as
// Render's log writes it: Render's own lines for a root or publish directory
// that does not exist as narration lines, and every other line as the step
// printed it, with no marker, as a build's log carries its output: the line
// Render's builder writes after a missing root directory (w6/219), and git's
// own lines over bex's sentence for a failed Git LFS download (w41/032).
func publishOutputLines(output string) []string {
	var out []string
	for _, line := range strings.Split(output, "\n") {
		if shown := unmarked(line); missingDirectoryLine(shown) {
			out = append(out, "==> "+shown)
		} else if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}

// narrated is each non-empty line as one narration line, with one marker.
func narrated(lines []string) []string {
	var out []string
	for _, line := range lines {
		if line = unmarked(line); line != "" {
			out = append(out, "==> "+line)
		}
	}
	return out
}

// unmarked trims a reason line and drops any "==>" markers it already opens
// with: a native build's failure tail quotes bex's own narration lines
// ("==> Installing Bundler …"), and the marker terminalLines adds must be the
// line's only one (w8/369). A quoted line written in one of Render's coloured
// forms (w32/m576) opens with its marker only once its codes are read, so
// such a line is taken as the text it shows.
func unmarked(line string) string {
	line = strings.TrimSpace(line)
	if shown := strings.TrimSpace(displayText(line)); strings.HasPrefix(shown, "==>") {
		line = shown
	}
	for strings.HasPrefix(line, "==>") {
		line = strings.TrimSpace(strings.TrimPrefix(line, "==>"))
	}
	return line
}

// terminalLine maps a terminal deploy status to its closing line; "" for the
// open states (no line yet) and unknown values (never invent an outcome). A
// static site closes with Render's site wording (w32/081): Render's static
// site logs end `==> Uploading build...` then `==> Your site is live 🎉`,
// where a web service's, a background worker's and a cron job's end `==> Your
// service is live 🎉` (a cron job's read live on Render, w6/394). The
// service's line is green, as Render's log API returns it (ivanseibel/tretta,
// kush252/Sentry-AI; w32/m576); no capture shows the codes on the site's
// line, and the rest are bex's own, so they stay plain.
func terminalLine(status, serviceType string) string {
	switch status {
	case "live", "deactivated":
		switch serviceType {
		case appv1alpha1.TypeStaticSite:
			return "==> Your site is live 🎉"
		case appv1alpha1.TypeBuildSource:
			return "==> Build succeeded 🎉"
		}
		return styled(renderlog.PlatformSuccess, "==> Your service is live 🎉")
	case "build_failed":
		return "==> Build failed"
	case "pre_deploy_failed":
		if serviceType == appv1alpha1.TypeBuildSource {
			return "==> Build failed"
		}
		return "==> Pre-deploy failed"
	case "update_failed":
		if serviceType == appv1alpha1.TypeBuildSource {
			return "==> Build failed"
		}
		return "==> Deploy failed"
	case "canceled":
		if serviceType == appv1alpha1.TypeBuildSource {
			return "==> Build canceled"
		}
		return "==> Deploy canceled"
	}
	return ""
}

// excludesProgressLines reports whether q carries a positive (non-negated)
// filter on a label synthetic deploy progress and hook lines never carry
// (`statusCode`, `method`, `host`, `path`). Negated filters keep unlabeled
// build lines, matching Loki's `!=`/`!~` semantics. A `level` filter is
// judged line by line (narrating): a line Render's build or instance writes
// carries its buildLevel, the platform's none (w4/837).
func (q LogQuery) excludesProgressLines() bool {
	for _, f := range []struct {
		label  string
		values []string
	}{
		{LabelStatusCode, q.StatusCode},
		{LabelMethod, q.Method},
		{LabelHost, q.Host},
		{LabelPath, q.Path},
	} {
		if len(f.values) > 0 && !q.negates(f.label) {
			return true
		}
	}
	return false
}

// narrating is q as it judges a deploy's narrated lines, or false when it
// keeps none of them (excludesProgressLines). Its level filter is compiled
// here, since a history read leaves that filter to the store, so each
// narrated line is kept by its own level (keepFilters, w4/837).
func (q LogQuery) narrating() (LogQuery, bool) {
	if q.excludesProgressLines() {
		return q, false
	}
	if q.levelFilter == nil && q.compileLevelFilter() != nil {
		return q, false
	}
	return q, true
}

// rowStoryEnd bounds the history of d, including its delayed port
// confirmation. An ongoing hook still leaves the end open.
func rowStoryEnd(d DeployProgress, pc progressContext) time.Time {
	if pc.isBuildSource() {
		return d.FinishedAt
	}
	end := storyEnd(d, pc.hook)
	if at := portConfirmationAt(d, pc); !end.IsZero() && at.After(end) {
		return at
	}
	return end
}

// rowProgress splits d's platform lines into the story so far and the IDs of
// the lines it earned by closing (the first-exit verdict pair, the verdict at
// its close, and the primary URL block after it). Only the verdict pair can
// predate the close: judging it by its backdated display instant against a
// tail's lower bound would swallow the failure verdict that closingLines
// deliberately omits, while a full read shows it. Hook lines keep their own
// instants: they are a pod's history, not the close's news.
func rowProgress(d DeployProgress, pc progressContext, firstRow bool) (lines []LogEntry, closingEarned map[string]bool) {
	rowPC := pc
	if !firstRow {
		// The App's `Ready` condition describes the CURRENT wait, which can
		// only belong to the newest row; an older row must never borrow it.
		rowPC.wait = buildWait{}
	}
	story := progressLines(d, rowPC)
	lines = story
	if !pc.isBuildSource() {
		lines = append(lines, hookLines(d, pc.hook)...)
	}
	if d.FinishedAt.IsZero() {
		return lines, nil
	}
	base := map[string]bool{}
	for _, e := range buildProgressLines(d, rowPC, false, false) {
		base[logID(e)] = true
	}
	for _, e := range story {
		if id := logID(e); !base[id] {
			if closingEarned == nil {
				closingEarned = map[string]bool{}
			}
			closingEarned[id] = true
		}
	}
	return lines, closingEarned
}

// A build canceled while it runs can write a line after its deploy closed: the
// cancel records the close, then deletes the build Job, and the running phase
// prints until the kubelet's signal reaches it (w8/412). The live tail sends
// the verdict only once the build's stream has ended, after that line; a
// history read holds it there too (w32/123).
const (
	// buildStopWindow is how long after a canceled deploy's close its build
	// Job's lines are looked for. Since ec5f3298d9 a canceled build stops at
	// the kubelet's signal, a second or two after the cancel; a build pod from
	// before it ran on for its 30 s grace period.
	buildStopWindow = time.Minute
	// closeAfterBuildStep is how far a held verdict follows the build's last
	// line.
	closeAfterBuildStep = time.Millisecond
)

// stoppedMidBuild reports that d was canceled while its build ran: its build
// Job was dispatched under its own generation, and neither the pre-deploy step
// nor the rollout, which only follow a build that ended, had started.
func stoppedMidBuild(d DeployProgress, pc progressContext) bool {
	return d.Status == deployStatusCanceled && !d.FinishedAt.IsZero() && !d.StartedAt.IsZero() &&
		d.Generation > 0 && (d.Built || pc.isBuildSource()) &&
		d.PreDeploy.StartedAt.IsZero() && d.RolloutStartedAt.IsZero()
}

// rowEnd is the latest moment one of d's platform lines can have: its story's
// end, or for a deploy stopped mid-build, the latest its verdict can be held
// to (closeAfterBuild).
func rowEnd(d DeployProgress, pc progressContext) time.Time {
	end := rowStoryEnd(d, pc)
	if stoppedMidBuild(d, pc) {
		end = end.Add(buildStopWindow + closeAfterBuildStep)
	}
	return end
}

// closeAfterBuild holds the lines d earned by closing (rowProgress) just after
// the last line d's build Job wrote after d closed, keeping their order and
// spacing, as the live tail sends them after it. A held line keeps the id it
// has at the close, so the tail's copy, and a read from before the late line
// reached the store, name the same line. Every other line, and every deploy
// whose build wrote nothing after it closed, keeps its moment.
func (s *Service) closeAfterBuild(ctx context.Context, q LogQuery, pc progressContext, d DeployProgress, lines []LogEntry, earned map[string]bool) []LogEntry {
	if !stoppedMidBuild(d, pc) || (!q.End.IsZero() && d.FinishedAt.After(q.End)) || !q.placesHeld(d) ||
		!slices.ContainsFunc(lines, func(e LogEntry) bool { return earned[logID(e)] && q.keepFilters(e) }) {
		return lines
	}
	last := s.buildLineAfterClose(ctx, q, pc, d)
	if !last.After(d.FinishedAt) {
		return lines
	}
	shift := last.Add(closeAfterBuildStep).Sub(d.FinishedAt)
	held := slices.Clone(lines)
	for i, e := range held {
		at, err := time.Parse(time.RFC3339Nano, e.Timestamp)
		if !earned[logID(e)] || err != nil || at.Before(d.FinishedAt) {
			continue
		}
		held[i].Timestamp, held[i].idStamp = at.Add(shift).UTC().Format(time.RFC3339Nano), e.Timestamp
	}
	return held
}

// placesHeld reports whether q's answer depends on how long d's closing lines
// are held (closeAfterBuild). A read of lines always does. A label's values
// (byDay) take a line's day alone, so theirs does only where the hold can cross
// a bound of the window or a midnight.
func (q LogQuery) placesHeld(d DeployProgress) bool {
	if !q.byDay {
		return true
	}
	last := d.FinishedAt.Add(buildStopWindow + closeAfterBuildStep)
	crosses := func(at time.Time) bool { return !at.Before(d.FinishedAt) && !at.After(last) }
	return crosses(q.readFrom()) || crosses(q.End) || crosses(utcDay(last))
}

// buildLineAfterClose is the moment of the last line d's build Job wrote in the
// buildStopWindow after d closed, read from the store: zero when it wrote
// none, and when the read fails, as narration never breaks a read. It reads d's
// build alone, whatever q's window, filters and page, so every read and every
// page holds d's verdict at the same moment.
func (s *Service) buildLineAfterClose(ctx context.Context, q LogQuery, pc progressContext, d DeployProgress) time.Time {
	if s.History == nil {
		return time.Time{}
	}
	job := appv1alpha1.BuildJobName(q.App, appv1alpha1.BuildRevision(d.Generation))
	from, until := d.FinishedAt.Add(time.Nanosecond), d.FinishedAt.Add(buildStopWindow)
	read := LogQuery{
		App: q.App, appID: q.appID, notBefore: q.notBefore, retentionFloor: q.retentionFloor,
		Types: []string{LogTypeBuild}, Build: []string{store.DeployBuildID(d.ID)}, includeJobs: []string{job},
		Since: from, End: until, Limit: 1, Direction: DirectionBackward,
	}
	entries, err := s.History(ctx, pc.namespace, read.normalized())
	if err != nil {
		return time.Time{}
	}
	var last time.Time
	for _, e := range entries {
		at, err := time.Parse(time.RFC3339Nano, e.Timestamp)
		if err == nil && isJobPod(e.Labels[LabelInstance], job) && !at.Before(from) && !at.After(until) && at.After(last) {
			last = at
		}
	}
	return last
}

// matchesDeployFilter reports whether q's deployId, when it has one, names
// the deploy deployID: by its own id, or a Build Source carrier's by its bld-
// id.
func matchesDeployFilter(q LogQuery, isBuildSource bool, deployID string) bool {
	return q.Deploy == "" || deployID == q.Deploy || (isBuildSource && store.DeployBuildID(deployID) == q.Deploy)
}

// readsRollout reports whether q reads a deploy's rollout lines: app lines
// of an App that name no instance, which an instance filter reads as Render's
// does, an empty `instance=` keeping them and an instance's id none
// (keepPod's reading of noInstance, w6/m1166). A restart line's instance is
// shown, not selected. One predicate decides it for every read and tail.
func (q LogQuery) readsRollout() bool {
	return q.App != "" && q.wants(LogTypeApp) && q.keepPod(noInstance)
}

// isBuildLine reports whether e, one of a deploy's narrated lines, is its
// build's rather than its rollout's.
func isBuildLine(e LogEntry) bool {
	return e.Labels[LabelType] == LogTypeBuild
}

// keepsPhase reports whether a read that keeps the build's lines of a deploy
// (builds) and its rollout's (rollout) keeps e, one of them.
func keepsPhase(e LogEntry, builds, rollout bool) bool {
	if isBuildLine(e) {
		return builds
	}
	return rollout
}

// synthesizeProgress merges platform progress lines into a windowed read's
// entries: a build's lines when the query asks for build logs (the same
// condition under which the store selector includes build streams), a
// rollout's when it reads them (readsRollout), when a source is wired and no
// positive filter excludes unlabeled lines. The entries that are build lines
// take the build of the deploy that ran them (buildIndex), which was open as
// they were written. edge is where a read that reached its bound of deploys
// stopped (readDeploys), as ScanIncompleteError's ScannedTo, or zero; no line
// beyond it is kept. Additive by design: a source error degrades to the plain
// read (narration must never break a log query), and it runs only on the
// store-backed path — a missing Loki still reports buildStoreUnavailable, so
// platform lines never masquerade as a successful empty build history.
func (s *Service) synthesizeProgress(ctx context.Context, q LogQuery, resource string, pc progressContext, entries []LogEntry) (merged []LogEntry, edge time.Time) {
	q, narrates := q.narrating()
	rollout := q.readsRollout()
	if !(q.includesBuild() || rollout) || !narrates {
		return entries, time.Time{}
	}
	merged = entries
	if rollout {
		for _, e := range cronRunLines(s.cronRunsRead(ctx, q, resource, pc)) {
			if q.keep(e) {
				merged = append(merged, e)
			}
		}
		if len(merged) > len(entries) {
			sortByMoment(merged)
		}
	}
	deploys := s.readDeploys(ctx, q, resource, pc, merged)
	if q.includesBuild() {
		merged = newBuildIndex(q.App, deploys.rows, pc.isBuildSource()).label(merged)
	}
	if len(deploys.lines) > 0 {
		merged = append(merged, deploys.lines...)
		sortByMoment(merged)
	}
	if !deploys.edge.IsZero() {
		merged = slices.DeleteFunc(merged, func(e LogEntry) bool { return !q.inScan(e, deploys.edge) })
	}
	return merged, deploys.edge
}

// sortByMoment orders entries oldest first, those of one moment as they are.
func sortByMoment(entries []LogEntry) {
	sort.SliceStable(entries, func(i, j int) bool { return core.TimestampLess(entries[i].Timestamp, entries[j].Timestamp) })
}

// readBuildDeploys reads the deploys whose build lines a value discovery of q
// finds in its window (lokiRange), and those lines: the first line forward
// when first is set, else the newest deploys' (maxDeployBatches).
func (s *Service) readBuildDeploys(ctx context.Context, q LogQuery, resource string, pc progressContext, first bool) deployRead {
	q, narrates := q.narrating()
	if !q.includesBuild() || !narrates {
		return deployRead{}
	}
	start, end := lokiRange(q, time.Now())
	if start.After(end) {
		return deployRead{}
	}
	q.Types, q.Since, q.End = []string{LogTypeBuild}, start, end
	q.Direction, q.Limit = DirectionBackward, math.MaxInt64
	if first {
		q.Direction, q.Limit = DirectionForward, 1
	}
	return s.readDeploys(ctx, q, resource, pc, nil)
}

// progressLabelValues lists the values label takes on lines, the synthetic
// build progress and initial-deploy-hook lines a discovery's window keeps
// (readBuildDeploys; a rollout's lines list none, as Render's
// `label=type&instance=` lists no type for them, w6/m1166), so LogLabelValues
// on a type=build (or build-filtered) read discovers their type and their
// build, and no instance, as a build line names none (scopeToBuildLines); a
// level's values are Render's fixed list (renderListedValues). Each value is
// placed at its first line (labelValue).
func progressLabelValues(lines []LogEntry, label string) []labelValue {
	var out []labelValue
	for _, e := range lines {
		if v := e.Labels[label]; v != "" {
			at, _ := time.Parse(time.RFC3339Nano, e.Timestamp)
			out = append(out, labelValue{value: v, day: utcDay(at), at: at})
		}
	}
	return firstPlacings(out)
}

// progressFollower tracks which platform lines a live build tail has already
// emitted, so subscribe-time catch-up, wait-loop transitions, the reads while
// the build streams and the close wait each emit a line exactly once.
type progressFollower struct {
	s        *Service
	q        LogQuery
	resource string
	pc       progressContext
	emitted  map[string]bool
	row      DeployProgress // the deploy row read last: the newest, or the followed one
	// followed is the deploy whose build pod the tail attached to; the reads
	// while the build streams and the close wait read its row, not a newer one.
	followed string
	// streamPreDeploy is true for Render's WebSocket build tail (followBuilds):
	// a deploy whose pre-deploy step has started holds its step verdict and
	// everything after it until the step's pod has been streamed (w32/092).
	streamPreDeploy  bool
	preDeployDrained map[string]bool
}

// preDeployOpen reports that d is currently in its pre-deploy step.
func preDeployOpen(d DeployProgress) bool {
	return d.Status == deployStatusPreDeployInProgress && d.FinishedAt.IsZero()
}

// needsPreDeploy reports that this tail still owes d's pre-deploy pod output
// before emitting d's pre-deploy verdict or anything after it. An older deploy
// whose step already finished before the tail's lower bound is never replayed.
func (f *progressFollower) needsPreDeploy(d DeployProgress) bool {
	if f == nil || !f.streamPreDeploy || f.pc.isBuildSource() || d.ID == "" || f.preDeployDrained[d.ID] || !f.q.keepPod(store.DeployBuildID(d.ID)) {
		return false
	}
	if preDeployOpen(d) {
		return true
	}
	if d.PreDeploy.StartedAt.IsZero() {
		return false
	}
	if from := f.q.readFrom(); !from.IsZero() {
		if !d.PreDeploy.FinishedAt.IsZero() && d.PreDeploy.FinishedAt.Before(from) {
			return false
		}
		if !d.FinishedAt.IsZero() && d.FinishedAt.Before(from) {
			return false
		}
	}
	if !f.q.End.IsZero() && d.PreDeploy.StartedAt.After(f.q.End) {
		return false
	}
	return true
}

func (f *progressFollower) markPreDeployDrained(deployID string) {
	if f == nil || deployID == "" {
		return
	}
	if f.preDeployDrained == nil {
		f.preDeployDrained = map[string]bool{}
	}
	f.preDeployDrained[deployID] = true
}

// buildOpen reports that the followed deploy has not finished building: its
// row is still created/queued/build_in_progress. A build tail with no pod yet
// (the registry-credentials wait, the workspace/cluster slot caps, the gap
// before the Job exists) waits on it rather than calling the build over.
func (f *progressFollower) buildOpen() bool {
	if f == nil {
		return false
	}
	switch f.row.Status {
	case deployStatusCreated, deployStatusQueued, deployStatusBuildInProgress:
		return true
	}
	return false
}

// newProgressFollower returns nil when no source is wired — every method is
// nil-safe, so the tail path stays a straight line.
func (s *Service) newProgressFollower(q LogQuery, resource string, pc progressContext) *progressFollower {
	q, narrates := q.narrating()
	if s.DeployProgress == nil || !narrates {
		return nil
	}
	return &progressFollower{s: s, q: q, resource: resource, pc: pc, emitted: map[string]bool{}}
}

// refreshWait re-reads the App's `Ready` condition so a tail narrates the
// CURRENT reason rather than the one that held at subscribe. It runs only while
// the row is still queued — the one window in which the reason can change and
// matter — so a normal build tail costs no extra read. A failed read keeps the
// last known reason: narration must never tear down (or stall) a tail, and the
// dedupe below makes a repeated reason a no-op anyway.
func (f *progressFollower) refreshWait(ctx context.Context, d DeployProgress) {
	if d.Status != deployStatusQueued || f.pc.name == "" || f.s.Client == nil {
		return
	}
	var fresh appv1alpha1.App
	if err := f.s.Client.Get(ctx, client.ObjectKey{Namespace: f.pc.namespace, Name: f.pc.name}, &fresh); err != nil {
		return
	}
	f.pc.wait = appBuildWait(&fresh)
}

// emitReached sends every not-yet-emitted line the newest deploy row has
// earned. Source errors are swallowed (narration never tears down a tail);
// emit errors propagate (the client is gone).
func (f *progressFollower) emitReached(ctx context.Context, emit func(LogEntry) error) error {
	if f == nil {
		return nil
	}
	rows, err := f.s.DeployProgress(ctx, f.resource, time.Time{})
	if err != nil || len(rows) == 0 {
		return nil
	}
	idx := -1
	if len(f.q.Build) == 0 {
		if f.q.keepPod(store.DeployBuildID(rows[0].ID)) {
			idx = 0
		}
	} else {
		for i := range rows {
			if f.q.keepPod(store.DeployBuildID(rows[i].ID)) {
				idx = i
				break
			}
		}
	}
	if idx < 0 {
		return nil
	}
	f.row = rows[idx]
	if idx == 0 {
		f.refreshWait(ctx, f.row)
	} else {
		f.pc.wait = buildWait{}
	}
	return f.emitRow(f.row, false, emit)
}

// beginBuild forgets the previous build's rows: one follower serves every
// build of a tail that follows them all (followBuilds), and a row left over
// from the last build would read as this one's.
func (f *progressFollower) beginBuild() {
	if f != nil {
		f.row, f.followed = DeployProgress{}, ""
	}
}

// follow pins the deploy whose build pod the tail attached to, and sends what
// its row has earned before the build's output. rows are the deploys as the
// tail attached, newest first, and owner the pod's deploy (buildIndex.ownerOf).
// The newest deploy is often not it: one that waits for this one to finish is
// queued while this one builds.
func (f *progressFollower) follow(rows []DeployProgress, owner string, emit func(LogEntry) error) error {
	if f == nil {
		return nil
	}
	for _, isFollowed := range []func(DeployProgress) bool{
		func(d DeployProgress) bool { return owner != "" && buildOwner(f.pc.isBuildSource(), d.ID) == owner },
		// A pod no build Job owns (a kpack build) is the building deploy's.
		func(d DeployProgress) bool { return d.Status == deployStatusBuildInProgress },
		func(d DeployProgress) bool { return d.ID == f.row.ID },
	} {
		if i := slices.IndexFunc(rows, isFollowed); i >= 0 {
			if i > 0 {
				f.pc.wait = buildWait{} // the App's wait is the newest deploy's
			}
			f.row = rows[i]
			break
		}
	}
	f.followed = f.row.ID
	if f.followed == "" {
		return nil
	}
	return f.emitRow(f.row, true, emit)
}

// emitStarted sends what the followed row has earned while its build output
// is still arriving, so `==> Building from` comes when the row records the
// build's start, not after the build (w8/m159 t009). It holds the row's
// closing lines, which must not print before the build's last line, and stops
// reading once the row has recorded its start: nothing else is due before the
// row closes, which awaitClose reads. A row that still says a direct publish
// clones its release is read on until it names the build it was handed to,
// whose `==> Cloning from` this log writes (w3-routine/259).
func (f *progressFollower) emitStarted(ctx context.Context, emit func(LogEntry) error) error {
	if f == nil || f.followed == "" || (!f.row.StartedAt.IsZero() && f.row.CloneLines != appv1alpha1.CloneLinesNarration) {
		return nil
	}
	if !f.readFollowed(ctx) {
		return nil
	}
	return f.emitRow(f.row, true, emit)
}

// awaitClose keeps a build tail open once the build's output has ended, until
// the followed row leaves its build, and sends the lines that earns: a failed
// build's verdict, which the reconciler writes only after it sees the build
// Job end. A row that moves on to its rollout has nothing more for a build
// stream; a tail that follows every build (followBuilds) reads its closing
// line on its next pass. With no followed row it reads the newest row once.
func (f *progressFollower) awaitClose(ctx context.Context, emit func(LogEntry) error) error {
	if f == nil {
		return nil
	}
	if f.followed == "" {
		return f.emitReached(ctx, emit)
	}
	deadline := time.Now().Add(f.s.buildCloseWait())
	for {
		if f.readFollowed(ctx) {
			if err := f.emitRow(f.row, false, emit); err != nil {
				return err
			}
			if !f.buildOpen() {
				return nil
			}
		}
		if !time.Now().Before(deadline) {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(f.s.buildPodWait()):
		}
	}
}

// readFollowed re-reads the followed deploy's row into f.row. A newer deploy
// does not displace it: its lines are not this build's.
func (f *progressFollower) readFollowed(ctx context.Context) bool {
	return f.readRow(ctx, f.followed)
}

// readRow re-reads id's deploy row into f.row without letting a newer deploy
// displace it.
func (f *progressFollower) readRow(ctx context.Context, id string) bool {
	rows, err := f.s.DeployProgress(ctx, f.resource, time.Time{})
	if err != nil {
		return false
	}
	for _, d := range rows {
		if d.ID == id {
			f.row = d
			return true
		}
	}
	return false
}

// awaitPreDeployClose waits for deployID's row to leave pre_deploy_in_progress
// after its pre-deploy pod has finished streaming, emitting the step's verdict
// (and any rollout or closing lines earned since). Bounded by buildCloseWait.
func (f *progressFollower) awaitPreDeployClose(ctx context.Context, deployID string, emit func(LogEntry) error) error {
	if f == nil || deployID == "" {
		return nil
	}
	deadline := time.Now().Add(f.s.buildCloseWait())
	for {
		if f.readRow(ctx, deployID) {
			if err := f.emitRow(f.row, false, emit); err != nil {
				return err
			}
			if !preDeployOpen(f.row) {
				return nil
			}
		}
		if !time.Now().Before(deadline) {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(f.s.buildPodWait()):
		}
	}
}

// emitRow sends the lines d has earned that this tail has not sent yet. With
// holdClosing it keeps back the lines d earned by closing: a first-exit
// verdict, the verdict at its close and the primary URL block after it. When
// needsPreDeploy holds, it also keeps back the pre-deploy verdict and
// everything after it until the step's pod has been streamed.
func (f *progressFollower) emitRow(d DeployProgress, holdClosing bool, emit func(LogEntry) error) error {
	holdPreDeploy := f.needsPreDeploy(d)
	hold := holdClosing && !d.FinishedAt.IsZero()
	includeClosing := !holdClosing && !holdPreDeploy
	lines := buildProgressLines(d, f.pc, includeClosing, holdPreDeploy)
	// Lines the finished row earned by closing are its close's news: judge
	// them by the close below, so a tail that attached after run 1 exited
	// still shows the failure verdict closingLines omits.
	var earned map[string]bool
	if includeClosing && !d.FinishedAt.IsZero() {
		base := map[string]bool{}
		for _, e := range buildProgressLines(d, f.pc, false, holdPreDeploy) {
			base[logID(e)] = true
		}
		for _, e := range lines {
			if id := logID(e); !base[id] {
				if earned == nil {
					earned = map[string]bool{}
				}
				earned[id] = true
			}
		}
	}
	for _, e := range lines {
		if hold {
			if at, err := time.Parse(time.RFC3339Nano, e.Timestamp); err == nil && !at.Before(d.FinishedAt) {
				continue
			}
		}
		// logID is the adapters' stable line identity — reusing it here keeps
		// the follower's dedupe in lockstep with what clients see. A build
		// tail follows the build's lines alone: the rollout's are app lines.
		key := logID(e)
		if f.emitted[key] || !isBuildLine(e) || !f.q.keepProgressLine(d, e, earned[key]) {
			continue
		}
		f.emitted[key] = true
		setLogEntryResource(&e, f.resource)
		if err := emit(e); err != nil {
			return err
		}
	}
	return nil
}
