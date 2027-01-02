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

// Package logs is the logs feature: the aggregated read (MCP list_logs), the
// richer filtered query (REST/GraphQL), and the live tail (SSE). One Service
// implementation over an injected PodLogSource/PodLogStream, so Core stays
// clientset-free and the three surfaces read pod logs the same way.
package logs

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/datastorelogs"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// Log types — Render's `type` vocabulary. `app` is the App container's own
// output; `request` is Traefik's access log, shipped and labelled by the
// log-shipper (deploy/gitops/base/log-shipper.yaml) and served from the durable
// store. `build` history is store-backed, while the SSE tail follows the active
// build pod directly in BEX_BUILD_NAMESPACE. Any other value names no line
// (NormalizeTypes).
const (
	LogTypeApp     = "app"
	LogTypeRequest = "request"
	LogTypeBuild   = "build"
	// LogTypePreDeploy selects the pre-deploy step's Job-pod logs (w1/m33) — a
	// distinct LIVE source (the migration's own container), read directly rather
	// than from a Loki `predeploy` stream, so it is requested alone (validate()
	// rejects mixing it with app/request/build). The same Job's stdout is also
	// shipped into Loki as LogTypeBuild by the Alloy build_pods pipeline
	// (w5/m100) for Render-compatible clients. The one-time initialDeployHook
	// runs as a Job of the same plane (w33/m435), so both sources carry its
	// output too: its pod is named predeploy-<service>-gen-<n>-hook-<suffix>.
	LogTypePreDeploy = "predeploy"
)

// ErrBuildNotRunning terminates a type=build SSE subscription when there is no
// active build pod — none pending, none running; a build that hasn't started
// yet is waited for, not refused (followBuildLogs).
// A named terminal event is honest and lets clients fall back
// to history instead of holding an empty stream forever.
var ErrBuildNotRunning = errors.New("no running build is available to follow")

// DefaultRevalidateInterval is how often an established live log tail re-runs
// its FRESH authorization check (w4/034): admission authorized once, but
// without the watchdog a successful SSE/WebSocket/NDJSON tail would outlive a
// membership or key revocation indefinitely — the checker's positive cache
// hides the revocation for its TTL, and nothing re-checks after that. The
// watchdog closes the window to one interval. The same cadence the SSH
// gateway's stream watchdog uses (sshgateway.DefaultRevalidateInterval).
const DefaultRevalidateInterval = core.DefaultStreamRevalidateInterval

// DefaultTailRelistInterval is how often an app tail looks for new pods: the
// build tail's pod-wait cadence, so a new cron run's first line is at most ~2 s
// behind.
const DefaultTailRelistInterval = 2 * time.Second

// DefaultRequestPollInterval is how often the subscribe stream's store poll
// looks for new request lines (w4/m237): a request line is at most ~2 s of
// poll cadence (plus shipper ingest) behind the request it records.
const DefaultRequestPollInterval = 2 * time.Second

// DefaultTailHeartbeatInterval is how often a tail writes a keepalive. It
// bounds how long a closed tail still holds its subscription slot: over HTTP/3
// and HTTP/1.1 Cloudflare keeps its request to bex-api open once the client has
// gone, and ends it at the next write (one is enough, measured on production,
// w3-routine/339). It also keeps a quiet tail well inside the 100 seconds after
// which Cloudflare ends a proxied response that sends nothing.
const DefaultTailHeartbeatInterval = 5 * time.Second

// The log labels Render's clients filter and discover by (`list_log_label_values`'s
// enum). Each maps onto a stream label the shipper attaches — except LabelHost,
// which is deliberately NOT a label (unbounded per request; it lives in the access
// line) and is read from request lines, as LabelPath is.
const (
	LabelType       = "type"
	LabelLevel      = "level"
	LabelInstance   = "instance"
	LabelMethod     = "method"
	LabelStatusCode = "statusCode"
	// LabelRequestID is a request line's edge-minted Rndr-Id (w8/m125), read
	// from the line, never a stream label: it is unique per request. Only
	// GraphQL shows it as a field; REST and MCP carry it in the message, as
	// Render does (w4/m325).
	LabelRequestID = "requestID"
	LabelHost      = "host"
	// LabelPath is a request line's path, read from the line like LabelHost.
	LabelPath = "path"
	// LabelResource is the resource a line belongs to, Render's `resource`
	// label. A line keeps it under its "service" key (renderLabels).
	LabelResource = "resource"
)

// DiscoverableLabels is Render's documented label enum, the six its
// `list_log_label_values` declares (render-oss/render-mcp-server), sorted so
// the MCP tool description reads the same. The domain owns this vocabulary;
// translating it to a particular store's label names is the store adapter's
// job (see NewLokiLabelValuesSource).
var DiscoverableLabels = []string{LabelHost, LabelInstance, LabelLevel, LabelMethod, LabelStatusCode, LabelType}

// projectDiscoverableLabels is what a project view's value discovery lists
// from the lines (w3/084): Render's six and `path`, which its Edit view lists
// from the same logValues read. Render's public read answers path with no
// value (w6/355), so REST, MCP and one resource's GraphQL read list
// DiscoverableLabels.
var projectDiscoverableLabels = []string{LabelHost, LabelInstance, LabelLevel, LabelMethod, LabelPath, LabelStatusCode, LabelType}

// valueLabels are the labels Render's live `/logs/values` takes: its
// document's six, and resource, task, taskRun, sandbox, build, text and path
// (read 2026-12-23, w6/348). Render answers the seven beyond the six as its
// log store labels its lines (read 2026-12-23, w6/355): resource lists the
// resources with a line in the read, build the builds of its build lines, and
// task, taskRun, sandbox, text and path list nothing on a web service with
// request lines, a cron job, a static site or a suspended service. Every read
// that takes a label takes these (checkLabel). Which of them bex lists values
// for is the read's own (labelValues).
var valueLabels = []string{
	LabelInstance, LabelHost, LabelStatusCode, LabelMethod, LabelLevel, LabelType,
	LabelResource, "task", "taskRun", LabelSandbox, LabelBuild, "text", LabelPath,
}

// renderListedValues are the labels Render's `/logs/values` answers with one
// fixed list, in its order, for every resource and whatever filters sit
// beside them: all eight syslog levels and nine HTTP methods, read on a web
// service, a static site, a cron job and a database whose lines carry fewer
// (w6/344). `limit` does not shorten them.
var renderListedValues = map[string][]string{
	LabelLevel:  {"debug", "info", "notice", "warning", "error", "critical", "alert", "emergency"},
	LabelMethod: {"GET", "HEAD", "POST", "PUT", "DELETE", "CONNECT", "OPTIONS", "TRACE", "PATCH"},
}

// listedValues is label's fixed list (renderListedValues), a copy the caller
// may keep, and whether it has one.
func listedValues(label string) ([]string, bool) {
	values, ok := renderListedValues[label]
	return slices.Clone(values), ok
}

// Render defaults the logs `limit` to 20 and its pinned spec caps it at 100.
// defaultLogTail caps the MCP list_logs read when the caller gives no limit.
//
// REST's list-logs admits and serves up to maxRESTLogLimit (1,000), as
// Render's live /v1/logs does whatever its scope (read 2026-12-23, w6/359).
// GraphQL's read of one resource serves the same: Render's dashboard Download
// logs pages its own GraphQL logs 1,000 lines at a time (useDownloadLogs-*.js,
// read 2026-12-09; w4/820). MCP list_logs keeps the 100 Render's MCP server
// refuses past, and a GraphQL project read serves 100.
const (
	defaultLogLimit = 20
	maxLogLimit     = 100
	defaultLogTail  = 100
)

// PodLogSource fetches the raw (timestamped) log stream for one pod container.
// The Service depends on this narrow function instead of a full clientset so the
// domain layer stays apiserver-thin and is trivial to fake; production wires it
// via NewPodLogSource. nil => the read verbs report core.ErrLogsUnavailable.
// Type alias of core.PodLogSource so the postgres logs feature (w3/m28) can
// inject the same source without importing the logs package.
type PodLogSource = core.PodLogSource

// PodLogStream streams a pod container's logs live (Follow:true) until ctx is
// cancelled. PodLogSource's tail-follow sibling — kept separate so the domain
// stays clientset-free. nil => FollowLogs reports core.ErrLogsUnavailable.
// since bounds where the follow starts (zero == from the beginning); it is the
// query's lower bound pushed down to kubelet instead of being applied only
// after the whole log has already crossed the wire.
type PodLogStream func(ctx context.Context, namespace, pod, container string, since time.Time) (io.ReadCloser, error)

// LogHistorySource reads durable log history for one App from a log store (Loki),
// applying the resolved LogQuery filters (label selector, time range, text, limit)
// server-side and returning entries oldest-first, capped at q.Limit — the same
// shape parseLogLine yields, so the adapters render either backend identically.
// It supersedes the live pod-log read for QueryLogs/Logs when wired (production
// keeps PodLogsFollow on pod logs for the tail; see docs/ADR010-observability.md). nil =>
// those verbs read live pod logs (the byte-identical default). Injected from
// BEX_LOKI_URL via NewLokiSource, like PodLogSource keeps the clientset out of the
// domain.
type LogHistorySource func(ctx context.Context, namespace string, q LogQuery) ([]LogEntry, error)

// LogLabelValuesSource discovers the values one stream label takes among the logs
// a LogQuery selects — the backend of `list_log_label_values`. label is Render's
// name for it (the store maps it onto its own, lokiLabelFor), or `path`, a
// request line's field, for a project view's discovery; the query is scoped to
// one App, so a caller can never enumerate another tenant's pods or hostnames.
// nil => the discovery verb reports core.ErrLogStoreUnavailable for the
// store-backed labels. Injected from BEX_LOKI_URL via NewLokiLabelValuesSource,
// the logs sibling of MetricsFilterValuesSource.
type LogLabelValuesSource func(ctx context.Context, namespace, label string, q LogQuery) ([]string, error)

// LogFirstLinesSource answers when each pod q reads first logged in q's
// window, in one read: the instant of its earliest line, by pod name, a pod
// with no line there left out. A cron job's runs are ordered by it within
// their day (runStarts). q names its pods in Instance, at most
// maxRunStartPods of them, and is scoped to one App as every read is.
// Injected from BEX_LOKI_URL via NewLokiFirstLinesSource; nil leaves those
// runs' starts unknown.
type LogFirstLinesSource func(ctx context.Context, namespace string, q LogQuery) (map[string]time.Time, error)

// LogEntry is one log line in Render's log shape: a timestamp, the message, and
// a label set (service/instance/container). Adapters render it verbatim.
type LogEntry struct {
	Timestamp string            `json:"timestamp,omitempty"`
	Message   string            `json:"message"`
	Labels    map[string]string `json:"labels,omitempty"`
	// idStamp is the moment logID names the line by when it is not Timestamp:
	// a verdict held after its build's last line is named by its close
	// (closeAfterBuild), and a rollout line held after a first exit's verdict
	// by its moment without the verdict (rolloutLines, w6/m772), and a cron
	// run's start held after another run's ending by the start its Job has
	// (cronRunLines, w3-routine/336). "" for every other line.
	idStamp string
	// idOwner is the deploy, or the cron run, a platform line belongs to,
	// which names it in logID before its labels do: a rollout line names no
	// build and a restart line its instance only (w6/m1166), and each keeps
	// the id it had as a build line. A build pod's line is named by its
	// deploy's buildOwner too, the build it carried until its build became a
	// bld- id (w6/m1167). "" for every other line a pod or the edge wrote.
	idOwner string
}

// Service reads an App's pod logs over the injected sources.
type Service struct {
	*core.Base
	// PodLogs fetches pod logs for the read verbs; the live default when History
	// is unset. nil AND History nil => ErrLogsUnavailable.
	PodLogs PodLogSource
	// PodLogsFollow streams live pod logs for FollowLogs (the SSE tail); nil =>
	// FollowLogs reports ErrLogsUnavailable. The app/build producers always read
	// pod logs — real-time, zero ingest lag, and they survive Loki being down;
	// request lines poll History instead (w4/m237).
	PodLogsFollow PodLogStream
	// History, when wired (BEX_LOKI_URL), backs QueryLogs/Logs with durable
	// history that survives pod restarts; nil => those verbs read live pod logs.
	History LogHistorySource
	// Metrics times each history page by query shape (w5/m503); nil records
	// nothing.
	Metrics *Metrics
	// LabelValues, when wired (BEX_LOKI_URL), backs LogLabelValues — filter-value
	// discovery over the store's labels and lines; nil => an App's discovery
	// reports ErrLogStoreUnavailable.
	LabelValues LogLabelValuesSource
	// FirstLines, when wired (BEX_LOKI_URL), reads when many cron runs began
	// in one read (runStarts); nil leaves the starts their pods' names do not
	// carry unknown.
	FirstLines LogFirstLinesSource
	// MaxQueryHours, when positive, caps the startTime–endTime window accepted by
	// REST log queries. 0 = unlimited.
	MaxQueryHours int
	// MaxSSEConns, when positive, caps concurrent GET /v1/logs/subscribe SSE
	// connections. Excess connections receive 429. 0 = unlimited.
	MaxSSEConns int64
	// MaxSSEConnsPerSubject and MaxSSEConnsPerWorkspace partition the global
	// stream pool so one caller or tenant cannot consume every slot. 0 disables
	// the corresponding dimension.
	MaxSSEConnsPerSubject   int
	MaxSSEConnsPerWorkspace int
	// SubscriptionStore, when wired (control-plane Postgres, w8/m579), enforces
	// MaxSSEConns, MaxSSEConnsPerSubject, and MaxSSEConnsPerWorkspace across all
	// bex-api replicas via TTL leases with heartbeat renewal. On store errors it
	// falls back fail-open to the in-process counters below.
	SubscriptionStore core.StreamLeaseStore
	// SubscriptionLeaseTTL and SubscriptionRenewInterval tune the shared lease
	// lifetime and heartbeat cadence (0 => defaults 60s / 20s; tests shrink).
	SubscriptionLeaseTTL      time.Duration
	SubscriptionRenewInterval time.Duration
	// SubscriptionNow supplies the current time for lease operations; nil => time.Now.
	SubscriptionNow func() time.Time
	// RevalidateInterval is the live tail's authorization watchdog cadence
	// (w4/034): an established FollowLogs stream re-runs a FRESH
	// AuthorizeApp(can_view_logs) — bypassing the checker's positive cache — on
	// this interval, so a membership/key revocation or the App's deletion ends
	// the stream within one interval instead of at the next admission. 0 = the
	// DefaultRevalidateInterval default; negative disables the watchdog
	// (admission-only, the pre-watchdog behavior).
	RevalidateInterval time.Duration
	// BuildNamespace is BEX_BUILD_NAMESPACE — where the operator runs build Job
	// pods, so `type=build` reads/tails them from the right namespace. Empty
	// falls back to the API's own namespace, the operator's default when the env
	// is unset. (Pre-deploy Jobs are co-located with their App, ADR043 D8 — the
	// predeploy path uses the App CR's namespace, never this one.)
	BuildNamespace string
	// KpackNamespace is BEX_KPACK_BUILD_NAMESPACE, where a buildpack build's
	// kpack pod runs; "" is in BuildNamespace.
	KpackNamespace string
	// BuildPodWaitInterval is the re-list cadence while a type=build tail waits
	// for a Pending build pod to start (scheduling + image pull take minutes on
	// a cold node). 0 = the 2s default; tests shrink it.
	BuildPodWaitInterval time.Duration
	// BuildCloseWait bounds how long a build tail stays open once the build's
	// output has ended, for its deploy row to leave the build. 0 = the
	// defaultBuildCloseWait; tests shrink it.
	BuildCloseWait time.Duration
	// TailRelistInterval is how often an app tail re-lists the App's pods to
	// attach to new ones (w1/m146). 0 = DefaultTailRelistInterval; tests shrink
	// it.
	TailRelistInterval time.Duration
	// TailHeartbeatInterval is how often a tail writes a transport keepalive,
	// so a quiet stream is not cut by a proxy on the way to the client
	// (w1/m146) and a closed one ends soon (w3-routine/339).
	// 0 = DefaultTailHeartbeatInterval; tests shrink it.
	TailHeartbeatInterval time.Duration
	// RequestPollInterval is how often the subscribe stream's store poll
	// looks for new request lines (w4/m237). 0 = DefaultRequestPollInterval;
	// tests shrink it.
	RequestPollInterval time.Duration
	// GoingAway, once closed, ends every live tail so its client reconnects
	// to another replica (w8-routine/446). bex-api closes it when its
	// listener closes during a shutdown, which may then wait up to an hour for
	// sandbox command streams. A WebSocket tail gets close code 1001, which
	// the pinned Render CLI answers by reconnecting; an SSE or NDJSON tail
	// ends its response, and the dashboard's EventSource reconnects with
	// Last-Event-ID. nil never fires.
	GoingAway <-chan struct{}
	// DeployProgress, when wired (the control-plane store is configured), backs
	// platform progress-line synthesis (w1/m48) — Render-style `==>` narration
	// derived from deploy rows, merged into explicit type=build reads and the
	// live build tail. nil => no synthesis (byte-identical prior behavior).
	DeployProgress DeployProgressSource
	// DeployReads, when wired beside DeployProgress, read the deploys of a
	// history read's window, and those a filter names, however many are newer.
	// nil => a history read narrates the deploys DeployProgress lists.
	DeployReads *DeployReads
	// CronRuns, when wired, reads a cron job's runs that status.runs has let
	// go of, so a read writes their run lines too (w6/393). nil => a read
	// writes the lines of status.runs alone.
	CronRuns CronRunSource
	// Projects lists a project's resources for its log views (w3/m505);
	// nil => a project-scoped read answers ErrProjectLogsUnavailable.
	Projects ProjectResources
	// Sandboxes resolves a sandbox group read (w1/m757); nil => a sandbox
	// group resource answers core.ErrSandboxesUnavailable.
	Sandboxes SandboxLogSource
	// Jobs finds a one-off job's service for a read of the job's lines
	// (w6/m998); nil => a job id is answered as an unknown resource.
	Jobs JobLookup
	// ProjectRescopeInterval is how often a project tail re-resolves its
	// scope. 0 = DefaultProjectRescopeInterval; tests shrink it.
	ProjectRescopeInterval time.Duration

	tails core.StreamLeases
}

// Query directions — Render's `direction`: which end of the time window the
// `limit` lines are taken from. Backward (the default) keeps the most recent;
// forward keeps the oldest. Either way the returned slice stays oldest-first.
// The vocabulary itself is core's (shared with the audit log), aliased here
// for the adapters' convenience.
const (
	DirectionBackward = core.DirectionBackward
	DirectionForward  = core.DirectionForward
)

// LogQuery is the resolved filter set for QueryLogs / FollowLogs — Render's logs
// filter vocabulary (api-docs.render.com/reference/list-logs). Every filter here
// is honored; a filter bex cannot honor is refused at the adapter or with
// core.ErrLogStoreUnavailable, never silently dropped.
type LogQuery struct {
	App string
	// Database is resolved internally after a dpg- resource has passed
	// AuthorizeDatabase. Adapters continue to use Render's single `resource`
	// field (stored in App on input); callers cannot set this selector directly.
	Database string
	// databaseCluster narrows a Database read to one read replica's CNPG
	// cluster when the resource is the replica's own id (w6/m1158); empty
	// reads every cluster of Database.
	databaseCluster string
	// KeyValue is resolved internally after a red- resource has passed
	// AuthorizeKeyValue. Adapters use Render's single `resource` field (stored
	// in App on input); callers cannot set this selector directly.
	KeyValue string
	Types    []string // empty == all types, unless noType; values: app | request | build | predeploy | sandbox
	// noType says the `type` values sent name none of the read's lines
	// (setTypes): Render matches each value against a line's type, so the
	// read answers an empty page, no label value and an idle tail (w6/346).
	// Types is then empty.
	noType bool
	// typePatterns are the `type` values sent that are a `*` wildcard or a
	// `/…/` regex; Types holds the types they name (setTypes).
	typePatterns []string
	Search       []string // `text` terms, OR within the filter: case-insensitive literals, `*` wildcards, or `/…/` RE2 (filterpattern.go)
	// TextMode picks what Search compares against: TextModeRaw ("" — the
	// default) the stored message bytes, TextModeDisplay the terminal-display
	// text a log row shows (displayText). A Bex extension; see display.go.
	TextMode string
	Since    time.Time // zero == no lower bound
	End      time.Time // zero == no upper bound
	Limit    int64     // max lines
	// Direction picks which end of the window Limit keeps: DirectionForward
	// the oldest, and any other value, as on Render, the newest (w6/364).
	Direction string
	// Resolve, when set by an adapter (e.g. datastoreLogsAdapter), parses raw
	// transport query params AFTER resource authorization and before validate()
	// so unauthorized/nonexistent-ID callers receive 403/404 before 400.
	Resolve func(*LogQuery) error

	// Structured filters. Each is a value set (OR within a filter, AND across
	// filters — Render's semantics); a `*` wildcard is supported per value,
	// except in a caller's Instance, which names ids alone (checkInstanceIDs).
	// Level applies to app and datastore logs; Host/StatusCode/Method/Path to request logs;
	// Instance to app and datastore logs (request logs originate at the edge).
	Level      []string
	Instance   []string
	Host       []string
	StatusCode []string
	Method     []string
	Path       []string
	// negated names the structured filters above, by their label (LabelLevel,
	// LabelInstance, LabelMethod, LabelStatusCode, LabelHost, LabelPath), that
	// exclude their values instead of selecting them: a project view's IS_NOT
	// (w3/m523). Such a filter keeps every line its values do not match, a
	// line without the label included. Its values are validated, routed and
	// counted as the selecting form's are (requestFilters), so only matching
	// inverts. Set by newProjectView, never by a caller: Render's public log
	// filters have no operator.
	negated []string
	// viewInstance marks an Instance that a project view's filter document
	// set rather than the caller's `instance` (w3/m505): a saved view keeps
	// the values it was saved with, so checkInstanceIDs judges only the
	// caller's. Set by newProjectView, never by a caller.
	viewInstance bool
	// Deploy scopes a build or pre-deploy read to one deploy (w21/m324): the
	// deploy page's log is the service's build stream cut by the deploy's time
	// window, so two deploys that overlap in time would share lines. A GraphQL
	// extension (Render's REST contract has no deploy filter); only the
	// service's own deploys are consulted, so it cannot reach another tenant.
	Deploy string
	// Build is Render's `build` filter (w8/m442): the builds whose lines to
	// keep, OR within the filter. Only build lines carry a build (LabelBuild),
	// so it narrows a read to them (narrowToBuilds).
	Build []string
	// noBuild says the `build` values sent were all blank, which reads the
	// lines that name no build: none of an App's build lines
	// (withBlankValuesRead, scopeToBuildLines). Build is then empty.
	noBuild bool
	// Sandbox is Render's `sandbox` filter (w1/m757): sandboxes of the
	// sandbox group resource(s) whose output to read. It is the caller's input:
	// sandboxTarget / resolveSandboxSelection resolves it, and only what that
	// answers (sandboxes) reaches the store.
	Sandbox []string
	// sandboxes are the sandboxes a sandbox group read selects, by public
	// id, as the sandbox service resolved them for the caller. Set by
	// sandboxTarget, never by a caller.
	sandboxes []string
	// sandboxPartition, when non-nil, maps each authorized sandbox group in a
	// multi-group named-sandbox read to its resolved SandboxLogScope (w36/m1047;
	// an empty Sandboxes slice marks a group with zero matched members, keeping
	// it distinct from an omitted Sandbox filter). Set by
	// resolveSandboxSelection, never by a caller.
	sandboxPartition map[string]SandboxLogScope
	// sandboxResolved and sandboxScope carry the already-authorized single-group
	// SandboxLogScope chosen by forResource from sandboxPartition, avoiding
	// repeated group/member listings across page reads, boundary probes, label
	// discovery, and subscription admission.
	sandboxResolved bool
	sandboxScope    SandboxLogScope

	// appID and notBefore scope an App read to its own incarnation (w8/m124):
	// a service recreated under a deleted one's name has a new id, and nothing
	// it owns predates its App. Set by scopeToApp, never by a caller.
	appID     string
	notBefore time.Time
	// job marks a read of a one-off job's lines (scopeToJob): appID is the
	// job's id, matched exactly, never the unlabeled streams an App read also
	// admits.
	job bool
	// retentionFloor is the workspace plan's log floor (w9/m389): no read
	// returns a line stamped before it. Set by floorAt, never by a caller;
	// zero where no plan applies or the read cannot reach it.
	retentionFloor time.Time
	// capFloor is where BEX_MAX_QUERY_HOURS clamps the caller's start
	// (resolveWindow): the start already lies at or after it, and a
	// discovery that widens its window to whole days (wholeDays) stops at
	// it. Set by resolveWindow, never by a caller.
	capFloor time.Time
	// byDay marks a discovery of a day label (dayLabels), which reads the
	// whole UTC days its window touches (wholeDays), so the plan's floor is
	// taken over those days. Set by labelValues, never by a caller.
	byDay bool
	// dayRead marks one of such a discovery's store reads, of one UTC day
	// (dayQueries). Set by dayQueries, never by a caller.
	dayRead bool

	// excludeJobs are the Job names of the OTHER deploys' builds, pre-deploy
	// steps and initial deploy hooks a Deploy-scoped read drops; set by
	// scopeToDeploy, never by a caller. Only lines positively attributed to
	// another deploy are dropped, so
	// a pod this cannot attribute (a kpack buildpack build) stays visible
	// rather than the page going empty.
	excludeJobs []string
	// includeJobs are the build Jobs of the builds Build names; set by
	// scopeToBuilds, never by a caller.
	includeJobs []string

	levelFilter *regexp.Regexp // pod-line severity matcher (datastore, App tail), compiled once per query
	// textMatchers are Search's compiled terms, built by normalized().
	textMatchers []func(original, lower string) bool
	// noRequest drops request lines from an all-types query: the workspace plan
	// has no HTTP request logs (w8/m138), so only an explicit type=request is
	// refused and everything else answers with app and build lines.
	noRequest bool
	// probe lets a page read one line past the caller's (clamped) Limit, so the
	// page can tell whether any line lies beyond it (queryLogPage).
	probe bool
	// maxLimit is the most lines a page of this read serves; zero is
	// maxLogLimit. REST's list-logs (w6/359) and GraphQL's read of one
	// resource (w4/820) raise it to maxRESTLogLimit.
	maxLimit int64
	// projectScope marks a project view's or project-wide scope's read
	// (w3/m505, w4/m596): its type filter names the scope, not a datastore's
	// lines (forResource). Set by newProjectView / resolveLogScope, never by a
	// caller.
	projectScope bool
	// mixedResources marks a multi-resource read that mixes at least one
	// service (App) with at least one managed datastore (w32/107): a datastore
	// contributes its process logs when the query includes `app` (stripping
	// q.Types in forResource) and is authorized then skipped when the query
	// asks only for service-specific types, request/build/deploy filters, or
	// service-only labels. Single-datastore and datastore-only reads leave
	// this false: such a filter reads none of their lines (datastoreTarget).
	mixedResources bool
	// renderStream marks the tail of Render's own transport, the WebSocket
	// subscription the pinned Render CLI opens (w8/m159). Render's subscribe
	// "stream[s] logs matching the provided filters ... in real-time as they are
	// generated": a build tail follows every build while it is open, and a tail
	// with no type carries build lines too, which the CLI's deploy stream (a
	// type-less tail from now) needs to show the build it started. The
	// dashboard's SSE tails keep their own contract: the deploy page's build
	// tail ends with its build.
	renderStream bool
	// liveFrom is where a renderStream tail with no startTime begins following,
	// set once its backlog is sent (sendBacklog, w6/391); zero leaves it one
	// second before the tail opened (w8/288). Never set by a caller.
	liveFrom time.Time
	// noReplay is a request lines' tail opened beside a history read: it begins
	// storeTailOverlap back and leaves what came before Since to that read. The
	// dashboard's stream asks for it (replayRequests=false), and a Last-Event-ID
	// overrides it.
	noReplay bool
	// requestsFrom begins a noReplay tail's request lines further back than
	// that: where the dashboard's earlier stream of the same view stopped
	// (replayRequests=<time>, w4/872). Zero for a view just opened.
	requestsFrom time.Time
	// pace is a scoped tail follower's share of the tail's polling
	// (tailPace). Set by followDynamicScope, never by a caller; the zero
	// value polls on every tick.
	pace tailPace
}

// tailPaceUnit is how many followers a project or environment tail polls for
// at the base intervals (TailRelistInterval, RequestPollInterval, and the
// build tail's idle wait): what the whole tail cost when 20 resources were
// its cap (w3-routine/m505). A larger scope polls each follower on one tick in
// every ceil(n/20), the followers taking turns, so the tail lists pods and
// polls the store at 20 followers' rate whatever its size, and a pod that
// starts or a request line reaches it within that many ticks instead of one
// (w4/m886). Nothing is skipped: a follower's next poll reads from where its
// last one ended.
const tailPaceUnit = 20

// tailPace is one follower's turn: it polls on the ticks whose count leaves
// slot as the remainder of every.
type tailPace struct{ every, slot int }

// newTailPace is the turn of the index-th follower a tail of followers
// resources starts.
func newTailPace(followers, index int) tailPace {
	every := max(1, (followers+tailPaceUnit-1)/tailPaceUnit)
	return tailPace{every: every, slot: index % every}
}

// due reports whether the tick-th tick (counting from 1) is this follower's.
func (p tailPace) due(tick int) bool {
	return p.every <= 1 || tick%p.every == p.slot
}

// validate rejects a filter value outside the accepted vocabulary — an unknown
// `textMode` or log `type`. It runs inside the verbs (before normalized(), which
// coerces), so the refusal is the service's, not each adapter's: a fourth caller
// cannot forget it, and all three surfaces refuse identically. core.ErrBadRequest
// maps to 400; a refusal names the field and what it accepts, never the value
// sent (w22/m1214). A `direction` is never refused: Render reads every value
// but `forward` as the default (w6/364), as normalized() does.
func (q LogQuery) validate() error {
	if err := core.ValidateInclusiveQueryRange(q.Since, q.End); err != nil {
		return err
	}
	// After the window and the resource, before every other argument, as
	// Render judges it (w6/353).
	if !q.viewInstance {
		if err := checkInstanceIDs(q.Instance); err != nil {
			return err
		}
	}
	if _, err := core.ParseEnum("textMode", q.TextMode, TextModeRaw, TextModeDisplay); err != nil {
		return err
	}
	if err := q.validateFilterPatterns(); err != nil {
		return err
	}
	for _, t := range q.Types {
		if !slices.Contains(logTypes, t) {
			return errUnknownLogType
		}
	}
	// Pre-deploy logs are a distinct live source (the step Job's pod, w1/m33),
	// not a store stream, so they are requested alone rather than silently
	// ignored inside a mixed query. Build logs combine with app and request
	// logs, as Render's type list does: the store read is split (mixesBuild).
	if slices.Contains(q.Types, LogTypePreDeploy) && len(q.Types) > 1 {
		return fmt.Errorf("%w: log type %q must be requested on its own", core.ErrBadRequest, LogTypePreDeploy)
	}
	// A deploy owns build and pre-deploy output; an app or request line belongs
	// to the service, so a deploy filter on one would silently do nothing.
	if q.Deploy != "" && !(len(q.Types) == 1 && (q.Types[0] == LogTypeBuild || q.Types[0] == LogTypePreDeploy)) {
		return fmt.Errorf("%w: the deploy filter applies only to build and predeploy logs", core.ErrBadRequest)
	}
	return nil
}

// normalized clamps Limit to the read's paging range (maxLimit), defaults the
// direction, and normalizes the text terms and the caller's instance ids
// (unslashedInstanceID) without mutating caller-owned slices.
func (q LogQuery) normalized() LogQuery {
	if q.Limit <= 0 {
		q.Limit = defaultLogLimit
	}
	limit := max(q.maxLimit, maxLogLimit)
	if q.probe {
		limit++ // the one line past the caller's maximum
	}
	if q.Limit > limit {
		q.Limit = limit
	}
	if q.Direction != DirectionForward {
		q.Direction = DirectionBackward
	}
	q.Search = normalizeLogText(q.Search)
	q.textMatchers = compileTextMatchers(q.Search)
	if !q.viewInstance {
		q.Instance = slices.Clone(q.Instance)
		for i, v := range q.Instance {
			q.Instance[i] = unslashedInstanceID(v)
		}
	}
	return q
}

func compileTextMatchers(terms []string) []func(original, lower string) bool {
	matchers := make([]func(original, lower string) bool, len(terms))
	for i, t := range terms {
		matchers[i] = textMatcher(t)
	}
	return matchers
}

func normalizeLogText(values []string) []string {
	terms := make([]string, 0, len(values))
	for _, term := range values {
		if term == "" {
			continue
		}
		// A regex is matched as written: lowercasing would turn \D into \d.
		if _, regex := core.FilterExpression(term); !regex {
			term = strings.ToLower(term)
		}
		terms = append(terms, term)
	}
	slices.Sort(terms)
	return slices.Compact(terms)
}

// negates reports whether q's filter on label excludes its values (negated).
func (q LogQuery) negates(label string) bool {
	return slices.Contains(q.negated, label)
}

// hasFilters reports whether any line-level filter (search/time/level, or the
// plan's retention floor) is set — the ones the pod-log path applies in Go.
func (q LogQuery) hasFilters() bool {
	return len(q.Search) > 0 || !q.Since.IsZero() || !q.End.IsZero() || q.levelFilter != nil || !q.retentionFloor.IsZero()
}

// readFrom is the earliest instant a read of q reaches: its own start, or the
// plan's retention floor when that is later (w9/m389). Zero means unbounded.
func (q LogQuery) readFrom() time.Time {
	return later(q.Since, q.retentionFloor)
}

// wants reports whether the query asks for a log type. An empty Types means "all
// types", so it wants every one of them, unless the types sent name none.
func (q LogQuery) wants(t string) bool {
	if q.noType || (q.noRequest && t == LogTypeRequest) {
		return false
	}
	if len(q.Types) == 0 {
		return true
	}
	return slices.Contains(q.Types, t)
}

// includesBuild reports whether q reads build lines: a `build` type, which
// a `build=` filter (narrowToBuilds) and an App read that names no type
// (scopeToBuildLines) carry too. Managed datastores carry no build lines.
func (q LogQuery) includesBuild() bool {
	return q.App != "" && slices.Contains(q.Types, LogTypeBuild)
}

// needsStore reports whether the query asks for something only the durable log
// store can answer: request logs, build logs, or a structured filter over labels
// the shipper attaches. The pod-log fallback has neither — it reads one
// container's stdout — so these must be refused there rather than quietly ignored.
func (q LogQuery) needsStore() bool {
	return slices.Contains(q.Types, LogTypeRequest) || // asked for request logs explicitly
		q.includesBuild() || // build logs live only in the store
		q.hasStoreOnlyFilters()
}

// hasStoreOnlyFilters reports whether the query carries a structured filter
// only the log store can honor: the labels those filters select on are
// attached by the shipper on the way into the store, and are simply not
// present on a stream read straight off the kubelet.
func (q LogQuery) hasStoreOnlyFilters() bool {
	return len(q.Level) > 0 || len(q.requestFilters()) > 0
}

// onlyRequest reports whether the query asks for request logs and nothing a
// pod producer would also have to answer for.
func (q LogQuery) onlyRequest() bool {
	return len(q.Types) == 1 && q.Types[0] == LogTypeRequest
}

// requestFilters names the request-only filters the query sets, in Render's
// parameter spelling: only request lines carry a status code, method, host or
// path.
func (q LogQuery) requestFilters() []string {
	var names []string
	for _, f := range []struct {
		name   string
		values []string
	}{{LabelStatusCode, q.StatusCode}, {LabelMethod, q.Method}, {LabelHost, q.Host}, {LabelPath, q.Path}} {
		if len(f.values) > 0 {
			names = append(names, f.name)
		}
	}
	return names
}

// liveSubscribable returns q routed to its live producers, or refuses (as a
// 400) a subscription with no live producer for some part of what it asks.
// The stream has three producers — app pod stdout, build Job stdout, and a
// short-interval store poll for request logs (w4/m237). An App tail's
// structured filters select producers the way the same labels narrow a
// history query's streams (w8/m147): request filters select request lines
// alone, and `level` selects app lines, request lines, whose level is their
// status class (w4/584), and build lines, which carry their buildLevel
// (w4/833, w6/m1163), as on Render. Every filter applies to every line it
// follows. Refused: a filter the requested type cannot carry, named, and a
// producerless type (e.g. type=predeploy). Refusing up front keeps such a
// subscription from being accepted into an idle stream that holds a
// process-global SSE slot until the client disconnects (codex #3).
// Note: build logs CAN be tailed live (the build Job's pod stdout, w3/m14).
func (q LogQuery) liveSubscribable() (LogQuery, error) {
	// A sandbox group's tail polls the store under its own contract.
	if isSandboxGroupResource(q.App) {
		return q, q.sandboxFilters()
	}
	if err := q.refuseSandboxFilters(); err != nil {
		return q, err
	}
	// A datastore tail reads its pods' process log and applies the level
	// filter per line (compileLevelFilter); a filter its lines cannot match
	// leaves it open and idle (datastoreTarget), as Render's does.
	// So does a tail whose types name no line (followLogs), as Render's does
	// (w6/346).
	if core.IsDatastoreResource(q.App) || q.noType {
		return q, nil
	}
	// A build filter follows build lines alone, the only lines with a build.
	if !q.narrowToBuilds() {
		return q, fmt.Errorf("%w: %s filters %s logs, which type=%v does not include — add type=%s or drop the filter", core.ErrBadRequest, LabelBuild, LogTypeBuild, q.Types, LogTypeBuild)
	}
	var routed []string
	if filters := q.requestFilters(); len(filters) > 0 {
		if !q.wants(LogTypeRequest) {
			return q, fmt.Errorf("%w: %s filters %s logs, which type=%v does not include — add type=%s or drop the filter", core.ErrBadRequest, strings.Join(filters, ", "), LogTypeRequest, q.Types, LogTypeRequest)
		}
		routed = []string{LogTypeRequest}
	}
	// The types a live tail can stream, written once for both refusals
	// below. A closure, so the check after routing re-reads q.Types as the
	// two hand-written conjunctions did.
	wantsLiveType := func() bool {
		return q.wants(LogTypeApp) || q.wants(LogTypeBuild) || q.wants(LogTypeRequest)
	}
	if len(q.Level) > 0 && !wantsLiveType() {
		return q, fmt.Errorf("%w: %s filters %s, %s and %s logs, which type=%v does not include — drop the filter, or ask for app, request or build logs", core.ErrBadRequest, LabelLevel, LogTypeApp, LogTypeRequest, LogTypeBuild, q.Types)
	}
	if routed != nil {
		q.Types = routed
	}
	if len(q.Types) > 0 && !wantsLiveType() {
		return q, fmt.Errorf("%w: the live tail streams only app, build and request logs; type=%v has no live producer — use the historical logs query", core.ErrBadRequest, q.Types)
	}
	return q, nil
}

// dropStaticSiteRequests drops a static site's request lines from q and
// reports whether app is one: Render emits no logs for static sites
// (render.com/docs/logging; a live type=request read returned none, w4/m325),
// so neither does bex (w4/585). Its build logs stay.
func dropStaticSiteRequests(app *appv1alpha1.App, q *LogQuery) bool {
	if app.Spec.Type != appv1alpha1.TypeStaticSite {
		return false
	}
	q.noRequest = true
	return true
}

// scopeToBuildSource adapts q for a Build Source carrier (TypeBuildSource,
// w2/m611): carriers run build Jobs only — no app pods, no HTTP edge routes,
// and no pre-deploy Jobs (ADR097 §Decision 1). Untyped reads without request
// filters default to type=build, a level filter selecting build lines by
// their buildLevel (w4/833); reads asking solely for non-build types or request
// filters answer empty. Its lines carry no instance (namesNoInstances), so an
// instance filter selects none of them, reading as types that name no line
// (an empty page, no value and an idle tail), and a negated one excludes none.
func scopeToBuildSource(app *appv1alpha1.App, q *LogQuery) (isBuildSource, empty bool) {
	if !core.IsBuildSource(app) {
		return false, false
	}
	q.noRequest = true
	if len(q.Instance) > 0 && !q.negates(LabelInstance) {
		q.noType = true
		return true, true
	}
	q.Instance = nil
	if len(q.Types) == 0 {
		if len(q.requestFilters()) > 0 {
			return true, true
		}
		q.Types = []string{LogTypeBuild}
		return true, false
	}
	if !slices.Contains(q.Types, LogTypeBuild) {
		return true, true
	}
	q.Types = []string{LogTypeBuild}
	return true, false
}

// scopeAppLogRead excludes request lines where the resource cannot produce
// them, before the workspace plan decides whether it permits access to them.
// Types that name no line leave nothing to read (w6/346).
func scopeAppLogRead(app *appv1alpha1.App, q *LogQuery) (isBuildSource, empty bool) {
	if q.noType {
		return false, true
	}
	if dropStaticSiteRequests(app, q) && (len(q.requestFilters()) > 0 ||
		(len(q.Types) > 0 && !slices.ContainsFunc(q.Types, q.wants))) {
		return false, true
	}
	return scopeToBuildSource(app, q)
}

// workspacePlan is a workspace's plan and the log floor its last plan change
// kept, from one tenant read (core.WorkspaceLogPlanOf). ok is false where no
// plan applies.
type workspacePlan struct {
	plan        string
	visibleFrom time.Time
	ok          bool
}

// workspacePlanOf reads workspaceID's plan once per request: the resources of
// one workspace in a multi-resource read share it (core.Memoized).
func (s *Service) workspacePlanOf(ctx context.Context, workspaceID string) (workspacePlan, error) {
	return core.Memoized(ctx, "logs.workspacePlan:"+workspaceID, func() (workspacePlan, error) {
		plan, visibleFrom, ok, err := s.WorkspaceLogPlanOf(ctx, workspaceID)
		return workspacePlan{plan: plan, visibleFrom: visibleFrom, ok: ok}, err
	})
}

// mayReachPastFloor reports whether a read of q can return a line older than
// now − core.ShortestLogRetention(), the latest any retention floor can lie.
// Only such a read needs the plan's floor. fromStore says the lines come from
// the store, whose window without a start begins lokiLookback before its end
// (lokiRange); a pod read without one reaches the container's whole log.
func (q LogQuery) mayReachPastFloor(now time.Time, fromStore bool) bool {
	start := q.Since
	if start.IsZero() && fromStore {
		start, _ = lokiRange(q, now)
	}
	if q.byDay && !start.IsZero() {
		start = utcDay(start) // the read reaches its first day's midnight (wholeDays)
	}
	return start.IsZero() || start.Before(now.Add(-core.ShortestLogRetention()))
}

// floorAt floors q at plan's log retention (w9/m389, core.LogFloor): the one
// place every read takes its floor from, App and datastore alike. A start
// before it is clamped, never refused.
func (q *LogQuery) floorAt(wp workspacePlan, now time.Time) {
	if wp.ok {
		q.retentionFloor = core.LogFloor(wp.plan, wp.visibleFrom, now)
	}
}

// applyWorkspacePlan applies app's workspace plan to q from one tenant read:
// its log retention floor where the read can reach past it (w9/m389) and its
// HTTP-request-log rule (w8/m138). fromStore is as for mayReachPastFloor.
func (s *Service) applyWorkspacePlan(ctx context.Context, app *appv1alpha1.App, q *LogQuery, fromStore bool) error {
	wp, err := s.workspacePlanOf(ctx, app.Labels[core.LabelTenant])
	if err != nil || !wp.ok {
		return err
	}
	if now := time.Now(); q.mayReachPastFloor(now, fromStore) {
		q.floorAt(wp, now)
	}
	return requireRequestLogsPlan(wp.plan, q)
}

// scopeToRetention is applyWorkspacePlan's retention half for a datastore
// read, which has no request-log rule: a read that cannot reach past any
// floor reads no plan at all.
func (s *Service) scopeToRetention(ctx context.Context, workspaceID string, q *LogQuery, fromStore bool) error {
	now := time.Now()
	if !q.mayReachPastFloor(now, fromStore) {
		return nil
	}
	wp, err := s.workspacePlanOf(ctx, workspaceID)
	q.floorAt(wp, now)
	return err
}

// RetentionWindow is how far back one resource's logs reach (w9/m389), as the
// dashboard bounds its range picker by it: the workspace plan, the days it
// keeps (core.LogRetention), the floor an upgrade kept while it is later than
// that window (zero otherwise), and the cheapest plan that keeps logs longer,
// with its days (empty and 0 on the longest window). It holds still between
// reads: the client slides the window's own floor forward with its clock.
type RetentionWindow struct {
	Plan        string
	Days        int
	VisibleFrom time.Time
	UpgradePlan string
	UpgradeDays int
}

// LogRetention is resource's log window — the floor every read of it applies
// — for an App, managed Postgres, Key Value, or sandbox group the caller may
// read the logs of. nil, with no error, where no plan applies: logs then reach
// as far back as the log store keeps them.
func (s *Service) LogRetention(ctx context.Context, resource string) (*RetentionWindow, error) {
	workspace, err := s.logWorkspace(ctx, resource)
	if err != nil {
		return nil, err
	}
	wp, err := s.workspacePlanOf(ctx, workspace)
	if err != nil || !wp.ok {
		return nil, err
	}
	const day = 24 * time.Hour
	retention := core.LogRetention(wp.plan)
	window := &RetentionWindow{Plan: wp.plan, Days: int(retention / day)}
	if wp.visibleFrom.After(time.Now().Add(-retention)) {
		window.VisibleFrom = wp.visibleFrom
	}
	if next, longer, ok := core.LogRetentionUpgrade(wp.plan); ok {
		window.UpgradePlan, window.UpgradeDays = next, int(longer/day)
	}
	return window, nil
}

// logWorkspace authorizes the caller to read resource's logs and answers the
// workspace they belong to: a sandbox group's (w1/m757), or the workspace of
// the App, Build Source carrier, managed Postgres or Key Value that owns them.
func (s *Service) logWorkspace(ctx context.Context, resource string) (string, error) {
	if isSandboxGroupResource(resource) {
		return s.sandboxGroupWorkspace(ctx, resource)
	}
	owner, err := s.authorizeLogOwner(ctx, resource)
	if err != nil {
		return "", err
	}
	return owner.GetLabels()[core.LabelTenant], nil
}

// authorizeLogOwner authorizes the caller to read resource's logs and answers
// the App, Build Source carrier, managed Postgres or Key Value that owns them.
func (s *Service) authorizeLogOwner(ctx context.Context, resource string) (client.Object, error) {
	var owner client.Object
	var err error
	switch {
	case isPostgresResource(resource):
		owner, _, err = s.authorizeLogDatabase(ctx, resource)
	case isKeyValueResource(resource):
		owner, err = s.AuthorizeKeyValue(ctx, core.RelCanViewLogs, resource)
	case isJobResource(resource):
		owner, err = s.authorizeJobOwner(ctx, resource)
	default:
		owner, err = s.AuthorizeApp(logResourceCtx(ctx, resource), core.RelCanViewLogs, resource)
	}
	if err != nil {
		return nil, err
	}
	// A datastore whose delete was accepted is absent, as a service is through
	// AuthorizeApp (w8/m35, w8/366).
	if err := core.NotFoundIfDeleting(owner); err != nil {
		return nil, err
	}
	return owner, nil
}

// requireRequestLogsPlan applies the workspace plan's HTTP-request-log rule
// (w8/m138, Render: Pro and higher) to q: an explicit request type is refused,
// an all-types query silently loses its request lines. Render's exact Hobby
// behavior is unverified, so this takes the documented plan error.
func requireRequestLogsPlan(plan string, q *LogQuery) error {
	if q.noRequest || core.PlanAllows(plan, core.FeatureRequestLogs) {
		return nil
	}
	if q.namesRequest() {
		return core.NewPlanFeatureError("type", plan, core.FeatureRequestLogs)
	}
	q.noRequest = true
	return nil
}

// namesRequest reports whether q asks for request lines by their type. A
// pattern that names other types too (`type=*`) does not: on a plan without
// request lines it reads the rest, as it does in Render's Hobby workspace (read
// live 2026-12-31, w6/540).
func (q LogQuery) namesRequest() bool {
	return slices.Contains(q.Types, LogTypeRequest) && (len(q.typePatterns) == 0 || len(q.Types) == 1)
}

// scopeToApp points q at app's own streams and pods: its CR name (the label
// the shipper and the pods carry), its id, and nothing before it existed.
func (q *LogQuery) scopeToApp(app *appv1alpha1.App) {
	q.App = app.Name
	q.appID = core.AppIncarnationID(app)
	q.notBefore = core.CreatedAt(app)
}

// ownPods is the App's pods without an earlier incarnation's (core.OwnAppPods)
// and without helper or job pods: a disk holder (w6/m559), a disk pre-pull
// (w6/m595), or a one-off job / ephemeral shell (w38/001). Disk helpers run no
// app container (kubelet's refusal failed store-less reads while a disk
// service deployed), and job/shell pods carry app.bex.co/component=job with no
// bex.co/app-id and belong to their own job log streams, not the base
// service's live tail, pod-log fallback, or label-value instance resolution.
func (s *Service) ownPods(ctx context.Context, namespace string, q LogQuery) ([]corev1.Pod, error) {
	pods, err := s.AppPodsIn(ctx, namespace, q.App)
	pods = slices.DeleteFunc(pods, func(p corev1.Pod) bool {
		component := p.Labels[core.PodLabelComponent]
		return component == appv1alpha1.ComponentDiskHolder ||
			component == appv1alpha1.ComponentDiskPrePull ||
			component == appv1alpha1.ComponentJob
	})
	if q.appID == "" {
		return pods, err
	}
	return core.DropOtherIncarnations(pods, q.appID, q.notBefore), err
}

// keepPod reports whether q reads pod: not a dropped Job's, in the builds q
// names, and among the pods q's instance filter selects, or outside the ones
// a negated one names.
func (q LogQuery) keepPod(pod string) bool {
	if q.excludesPod(pod) || !q.inBuilds(pod) {
		return false
	}
	if len(q.Instance) == 0 {
		return true
	}
	return slices.Contains(q.Instance, pod) != q.negates(LabelInstance)
}

// excludesPod reports whether pod belongs to a Job a Deploy-scoped read drops
// (isJobPod).
func (q LogQuery) excludesPod(pod string) bool {
	return slices.ContainsFunc(q.excludeJobs, func(job string) bool { return isJobPod(pod, job) })
}

// scopeToDeploy turns q.Deploy into the Jobs to drop: every other deploy's
// build and pre-deploy Jobs, named from its release generation as the operator
// names them. It fails open — no source, a failed read, or a deploy the service
// does not have leaves the read as the window alone cut it, and a deploy past
// the first batch of those open in the window keeps its lines — because a
// missing scope costs a stray line while a wrong one would hide real output.
func (s *Service) scopeToDeploy(ctx context.Context, resource string, app *appv1alpha1.App, q *LogQuery) {
	if q.Deploy == "" {
		return
	}
	rows, err := s.deploysOfReleases(ctx, resource, *q)
	if err != nil {
		return
	}
	if s.DeployReads != nil {
		beside, _, err := s.DeployReads.InWindow(ctx, resource, deployWindow(q.readFrom(), q.End, q.Direction == DirectionForward))
		if err != nil {
			return
		}
		rows = append(rows, beside...)
	}
	isBS := core.IsBuildSource(app)
	target := slices.IndexFunc(rows, func(d DeployProgress) bool { return matchesDeployFilter(*q, isBS, d.ID) })
	if target < 0 {
		return
	}
	// The shipper files the pre-deploy plane's pods under build, so a build
	// read carries every deploy's pre-deploy step as well as its build: both
	// Job families of every other deploy are dropped, whichever type the read
	// asks for (w33/008). Their names never collide. Either read also carries
	// the initial deploy hook's output, and a hook runs after its deploy is
	// live, inside the next deploy's window (w33/m435). Only a service with a
	// hook has such Jobs to name.
	hooked := strings.TrimSpace(app.Spec.InitialDeployHook) != "" || app.Status.InitialDeployHook != nil
	seen := map[int64]bool{rows[target].Generation: true}
	if hook := app.Status.InitialDeployHook; hook != nil {
		rows = append(rows, DeployProgress{Generation: hook.Generation}) // which may have closed long before the window
	}
	for _, d := range rows {
		if d.Generation <= 0 || seen[d.Generation] {
			continue
		}
		seen[d.Generation] = true
		revision := appv1alpha1.BuildRevision(d.Generation)
		q.excludeJobs = append(q.excludeJobs, appv1alpha1.BuildJobName(app.Name, revision), appv1alpha1.PreDeployJobName(app.Name, revision))
		if hooked {
			q.excludeJobs = append(q.excludeJobs, appv1alpha1.InitialDeployHookJobName(app.Name, revision))
		}
	}
}

// capToLimit keeps q.Limit entries from the end the direction asks for: the
// newest (backward, the default) or the oldest (forward). entries are oldest-first
// and stay that way — direction chooses which lines, not how they're ordered.
//
// When the cut lands inside a shared-timestamp group (fan-out across instances),
// the group is kept whole so page cursors (which are timestamps) cannot drop a
// sibling that shares the boundary instant (w4/m107).
func (q LogQuery) capToLimit(entries []LogEntry) []LogEntry {
	lim := lokiLimit(q)
	if int64(len(entries)) <= lim {
		return entries
	}
	if q.Direction == DirectionForward {
		end := lim
		t := entries[end-1].Timestamp
		for end < int64(len(entries)) && entries[end].Timestamp == t {
			end++
		}
		return entries[:end]
	}
	start := int64(len(entries)) - lim
	t := entries[start].Timestamp
	for start > 0 && entries[start-1].Timestamp == t {
		start--
	}
	return entries[start:]
}

// NormalizeTypes reads Render's repeatable `type` filter as Render matches it:
// each value against a line's type, with case. It answers the canonical
// types among the values (app/request/build/predeploy/sandbox) and those a
// pattern names (patternTypes), sorted and once each. Any other value names no
// line and is dropped: `all`, `application`, an empty value, a different case
// and an unknown word select nothing, so `type=all` alone reads no line and
// `type=app&type=bogus` reads the app lines (Render's reference web service,
// 2026-12-23, w6/346). Shared by the three surfaces' parse (setTypes) and their
// pre-authorization scope.
func NormalizeTypes(types []string) []string {
	var out []string
	for _, t := range types {
		if slices.Contains(logTypes, t) {
			out = append(out, t)
		} else if isFilterPattern(t) {
			out = append(out, patternTypes(t)...)
		}
	}
	if len(out) == 0 {
		return nil
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// patternTypes are the types of a service's lines the whole of which a `*`
// wildcard or `/…/` regex matches, with case, unlike the other filters: Render
// reads the request lines for `req*` and `/app|request/`, and none for `REQ*`
// or `/ap/` (read live 2026-12-31, w6/540). An expression that does not compile
// names none; validate() refuses it.
func patternTypes(v string) []string {
	re, err := regexp.Compile("^(?:" + labelValueAlternative(LabelType, v) + ")$")
	if err != nil {
		return nil
	}
	return slices.DeleteFunc([]string{LogTypeApp, LogTypeBuild, LogTypeRequest}, func(t string) bool { return !re.MatchString(t) })
}

// setTypes sets the `type` values sent with a read of resources, for the
// three surfaces' parse alike: Types takes the canonical ones
// (NormalizeTypes), and a filter that names none of the read's lines sets
// noType. A managed datastore's lines are of type app alone, so a read naming
// datastores alone selects them by a list naming app, as Render's reference
// database does (w6/333), and judges no other value: `type=predeploy&type=app`
// reads its lines.
func (q *LogQuery) setTypes(sent, resources []string) {
	types := NormalizeTypes(sent)
	q.typePatterns = slices.DeleteFunc(slices.Clone(sent), func(t string) bool { return !isFilterPattern(t) })
	if len(resources) > 0 && !slices.ContainsFunc(resources, func(id string) bool { return !core.IsDatastoreResource(id) }) {
		q.Types, q.noType = nil, len(sent) > 0 && !slices.Contains(types, LogTypeApp)
		return
	}
	q.Types = types
	q.noType = len(sent) > 0 && len(types) == 0
}

// withBlankValuesRead gives a blank value of q's filters Render's reading,
// for the three surfaces' parse alike (read live 2026-12-24 on the reference
// account's web service, w6/383). A blank text, level, host, statusCode,
// method, path or sandbox value selects nothing of its own: alone it reads
// as though the filter were absent, and beside another value as that value
// alone. So does a `*` alone as a text, level, host, statusCode or method (read
// live 2026-12-31, w6/540), where a path's reads the request lines
// (normalizePathValue). A build filter of blank values reads the lines that name
// no build (noBuild), and a blank beside a build id the id alone, as an instance
// filter reads its blanks (namesNoInstance). A blank type names no line
// (setTypes).
func (q LogQuery) withBlankValuesRead() LogQuery {
	for _, values := range []*[]string{&q.Search, &q.Level, &q.Host, &q.StatusCode, &q.Method} {
		*values = slices.DeleteFunc(slices.Clone(*values), matchesAnything)
	}
	for _, values := range []*[]string{&q.Search, &q.Level, &q.Host, &q.StatusCode, &q.Method, &q.Path, &q.Sandbox} {
		*values = nonBlank(*values)
	}
	if len(q.Build) > 0 {
		q.Build = nonBlank(q.Build)
		q.noBuild = len(q.Build) == 0
	}
	return q
}

// splitAtCommas is values with each one split at its commas, for the three
// surfaces' parse of a list filter alike: Render's log reads split every value
// of every list filter so, an encoded comma too, and read the parts as values
// sent one by one (read live 2026-12-25 on the reference account's web
// services, w6/399). A part keeps its spaces (`level=warning, info` reads the
// warning lines alone), a blank part reads as a blank value does
// (withBlankValuesRead), and a comma in a text term, a path, a `*` pattern
// or a `/…/` regex splits it too: `text=/a{1,3}/` reads as the literals
// `/a{1` and `3}/`.
func splitAtCommas(values []string) []string {
	if !slices.ContainsFunc(values, func(v string) bool { return strings.Contains(v, ",") }) {
		return values
	}
	out := make([]string, 0, len(values)+1)
	for _, v := range values {
		out = append(out, strings.Split(v, ",")...)
	}
	return out
}

// nonBlank is values without the blank ones, nil when none is left.
func nonBlank(values []string) []string {
	if !slices.Contains(values, "") {
		return values
	}
	if out := slices.DeleteFunc(slices.Clone(values), func(v string) bool { return v == "" }); len(out) > 0 {
		return out
	}
	return nil
}

// logTypes are the canonical log types, in the order a refusal names them.
var logTypes = []string{LogTypeApp, LogTypeRequest, LogTypeBuild, LogTypePreDeploy, LogTypeSandbox}

// errUnknownLogType refuses a Go caller's type outside logTypes, which the
// surfaces' parse never passes on (NormalizeTypes): it names the vocabulary,
// never the value (w34-routine/429, w22/m1214).
var errUnknownLogType = fmt.Errorf("%w: type must be one of %s", core.ErrBadRequest, strings.Join(logTypes, "|"))

// localTextSearch reports whether Loki must return raw candidate lines and let
// Go apply the final text matcher. Loki's regexp simplifier can turn some
// case-insensitive Unicode literals into byte contains filters that are not a
// superset of Go's strings.ToLower + literal contains contract (for example
// Greek iota folds through U+0345). Running the same matcher for raw and display
// history keeps the REST/GraphQL/MCP/CLI contract exact. Loki is sent only a
// prefilter proven to keep every line the matcher can accept
// (lokiTextPrefilter); scanLokiWindow still bounds the work and returns an
// honest partial page when it cannot cover the whole window.
func (q LogQuery) localTextSearch() bool {
	return len(q.Search) > 0
}

// matchesText reports whether message contains any normalized Search term, in
// the query's TextMode. No terms matches everything.
func (q LogQuery) matchesText(message string) bool {
	if len(q.Search) == 0 {
		return true
	}
	if q.TextMode == TextModeDisplay {
		message = displayText(message)
	}
	lower := strings.ToLower(message)
	matchers := q.textMatchers
	if len(matchers) != len(q.Search) {
		matchers = compileTextMatchers(q.Search)
	}
	return slices.ContainsFunc(matchers, func(m func(original, lower string) bool) bool { return m(message, lower) })
}

// keep reports whether an entry satisfies the search/time/level filters. Assumes
// normalized() has run.
func (q LogQuery) keep(e LogEntry) bool {
	return q.keepFilters(e) && q.keepInstant(e.Timestamp, time.Time{})
}

// keepFilters reports whether an entry satisfies the search/level filters,
// without any time window.
func (q LogQuery) keepFilters(e LogEntry) bool {
	if q.levelFilter != nil && q.levelFilter.MatchString(e.Labels[LabelLevel]) == q.negates(LabelLevel) {
		return false
	}
	if !q.matchesText(e.Message) {
		return false
	}
	return true
}

// keepInstant applies q's time window to a line stamped ts. The lower bound is
// judged at at when set: a finished row's closing-earned lines are its close's
// news even when their display instant (run 1's exit, long before a
// crashlooping deploy settled) predates the tail. The upper bound always uses
// the line's own instant, and an unparseable timestamp passes, as in keep.
func (q LogQuery) keepInstant(ts string, at time.Time) bool {
	from, end := q.readFrom(), q.End
	if from.IsZero() && end.IsZero() {
		return true
	}
	t, err := time.Parse(time.RFC3339Nano, ts)
	if err != nil {
		return true
	}
	lower := t
	if !at.IsZero() {
		lower = at
	}
	if !from.IsZero() && lower.Before(from) {
		return false
	}
	if !end.IsZero() && t.After(end) {
		return false
	}
	return true
}

// keepProgressLine reports whether a deploy row's platform line belongs in a
// tail of q: the query's filters, except that a finished row's closing-earned
// lines (the first-exit verdict pair, which closingLines suppresses in favor
// of the timeline) are judged by the close for the lower bound, so a tail
// that attached after run 1 exited still shows the failure a full read shows.
// Pure relaxation: any line keep accepts still passes. A history read has none
// (keep): the verdict is on the page that holds its moment, and a page after
// it would repeat it (w3-routine/345).
func (q LogQuery) keepProgressLine(d DeployProgress, e LogEntry, closingEarned bool) bool {
	if !q.keepFilters(e) {
		return false
	}
	if q.keepInstant(e.Timestamp, time.Time{}) {
		return true
	}
	if !closingEarned || d.FinishedAt.IsZero() {
		return false
	}
	return q.keepInstant(e.Timestamp, d.FinishedAt)
}

// Logs returns recent log lines for an App, aggregated across its pods and
// sorted by timestamp. tail caps lines per instance (<=0 => defaultLogTail). It
// fails with core.ErrNotFound for an unknown App and core.ErrLogsUnavailable
// when no source is wired. It's the unfiltered convenience read; the REST and
// MCP adapters go through QueryLogs (Render's type/text/time filters).
func (s *Service) Logs(ctx context.Context, name string, tail int64) ([]LogEntry, error) {
	app, err := s.AuthorizeApp(logResourceCtx(ctx, name), core.RelCanViewLogs, name)
	if err != nil {
		return nil, err // ErrNotFound for unknown apps, exactly like Get
	}
	resource := appLogResource(app.Labels, name)
	if s.History == nil && s.PodLogs == nil {
		return nil, core.ErrLogsUnavailable
	}
	if tail <= 0 {
		tail = defaultLogTail
	}
	var q LogQuery
	q.scopeToApp(app)
	if err := s.applyWorkspacePlan(ctx, app, &q, s.History != nil); err != nil {
		return nil, err
	}
	if core.IsBuildSource(app) {
		if s.History == nil {
			return nil, core.ErrLogStoreUnavailable
		}
		q.Types = []string{LogTypeBuild}
		q.noRequest = true
		q.Limit = tail
		entries, err := s.queryHistory(ctx, app.Namespace, q.normalized(), resource, newProgressContext(app))
		var partial *ScanIncompleteError
		if errors.As(err, &partial) {
			entries, err = partial.Entries, nil
		}
		return setLogResource(entries, resource), err
	}
	if s.History != nil {
		// Durable history: the unfiltered tail-N read is a limit-only query.
		q.Limit = tail
		entries, err := s.History(ctx, app.Namespace, q.normalized())
		// A tail is best-effort: the newest lines a budget-limited scan found
		// are the answer, not a failure.
		var partial *ScanIncompleteError
		if errors.As(err, &partial) {
			entries, err = partial.Entries, nil
		}
		return setLogResource(entries, resource), err
	}
	entries, err := s.collectPodLogs(ctx, app.Namespace, q, tail)
	return setLogResource(entries, resource), err
}

// QueryLogs returns an App's log lines matching the filter set, oldest-first and
// capped at Limit. With the durable store wired it serves all log types (app +
// request + build) and every structured filter; in pod-log fallback mode it
// serves app logs and refuses what it cannot honor (ErrLogStoreUnavailable)
// rather than returning unfiltered lines. `type=build` without the store is a
// 503, not a silent empty — the same honesty rule as request logs.
func (s *Service) QueryLogs(ctx context.Context, q LogQuery) ([]LogEntry, error) {
	if isSandboxGroupResource(q.App) {
		return s.querySandboxLogs(ctx, q)
	}
	if isJobResource(q.App) {
		return s.queryJobLogs(ctx, q)
	}
	if core.IsDatastoreResource(q.App) {
		return s.queryDatastoreLogs(ctx, q)
	}
	requested := q.App
	app, err := s.AuthorizeApp(logResourceCtx(ctx, requested), core.RelCanViewLogs, requested)
	if err != nil {
		return nil, err
	}
	if err := q.refuseSandboxFilters(); err != nil {
		return nil, err
	}
	resource := appLogResource(app.Labels, requested)
	// Logs are indexed and pod-selected by the App CR's actual metadata.name,
	// which may be tenant-prefixed. The public name/srv-id is only an API
	// address and must not leak into the Kubernetes label selector.
	q.scopeToApp(app)
	if err := q.validate(); err != nil {
		return nil, err
	}
	isBuildSource, empty := scopeAppLogRead(app, &q)
	if empty || !q.narrowToBuilds() {
		return []LogEntry{}, nil
	}
	fromStore := s.History != nil && !slices.Contains(q.Types, LogTypePreDeploy)
	if err := s.applyWorkspacePlan(ctx, app, &q, fromStore); err != nil {
		return nil, err
	}
	if q.scopeToBuildLines(fromStore) {
		return []LogEntry{}, nil
	}
	// The App CR's namespace is where its pods and Loki streams live (ADR043).
	appNS := app.Namespace
	if s.History == nil && s.PodLogs == nil {
		return nil, core.ErrLogsUnavailable
	}
	q = q.normalized()
	s.scopeToDeploy(ctx, resource, app, &q)
	if err := s.scopeToBuilds(ctx, resource, isBuildSource, &q); err != nil {
		return nil, err
	}
	// Pre-deploy step logs (w1/m33): a distinct LIVE source (the migration Job's
	// pod), read directly from the App's own namespace — the Job is co-located
	// with the App (ADR043 D8), not in the build namespace — never the durable
	// store, which has no predeploy stream — like the SSE tail always reads pod
	// logs. validate() guarantees predeploy is requested alone, so it owns the
	// whole response.
	if slices.Contains(q.Types, LogTypePreDeploy) {
		entries, err := s.collectPreDeployLogs(ctx, appNS, resource, q)
		return setLogResource(entries, resource), err
	}
	pods, err := s.ownPods(ctx, appNS, q)
	if err != nil {
		return nil, err
	}
	s.translateInstanceFilter(ctx, resource, appNS, &q, candidatesFromPods(pods))
	if s.History != nil {
		// The store applies every filter (labels + line) server-side and returns
		// oldest-first, capped at q.Limit.
		entries, err := s.queryHistory(ctx, appNS, q, resource, newProgressContext(app))
		return labelHistory(entries, err, resource)
	}
	if q.needsStore() {
		return nil, core.ErrLogStoreUnavailable
	}
	var out []LogEntry
	for i := range pods {
		if !q.keepPod(pods[i].Name) {
			continue
		}
		entries, err := s.readPodLogs(ctx, appNS, q.App, pods[i].Name, q.Limit)
		if err != nil {
			return nil, err
		}
		out = append(out, entries...)
	}
	sort.SliceStable(out, func(i, j int) bool { return core.TimestampLess(out[i].Timestamp, out[j].Timestamp) })
	return setLogResource(q.capToLimit(q.filter(out)), resource), nil
}

// mixesBuild reports whether q asks for build lines beside app or request
// lines (w8/m159). The store keeps build streams under their own label
// (lokiTypeMatcher), so such a read is two reads (storeReads).
func (q LogQuery) mixesBuild() bool {
	return len(q.Types) > 1 && q.includesBuild()
}

// storeReads is q as the store can select it: one read, or for a build type
// beside others the build read and a read of the rest, leaving out a type q
// cannot want (a static site's request lines). Every caller that hands the
// store a type list goes through it, so lokiTypeMatcher never sees build
// combined (w8/m159).
func (q LogQuery) storeReads() []LogQuery {
	if !q.mixesBuild() {
		return []LogQuery{q}
	}
	build, rest := q, q
	build.Types = []string{LogTypeBuild}
	build.Instance = nil // a build line names none: a negated filter excludes none (scopeToBuildLines)
	rest.Types = slices.DeleteFunc(withoutBuild(q.Types), func(t string) bool { return !q.wants(t) })
	if len(rest.Types) == 0 {
		return []LogQuery{build}
	}
	return []LogQuery{build, rest}
}

// queryHistory is one durable-store read of an App's lines, with the platform's
// narrated ones (synthesizeProgress), which a scan that ran out of time carries
// too: the next page starts at its edge and would not read them. A read that
// reached its bound of deploys ends at its edge the same way. A build type
// beside app or request types is read as storeReads' parts, at once, each to
// q's limit (mergeReads), and narrated once.
func (s *Service) queryHistory(ctx context.Context, ns string, q LogQuery, resource string, pc progressContext) ([]LogEntry, error) {
	parts := q.storeReads()
	reads := make([]resourceRead, len(parts))
	var wg sync.WaitGroup
	for i, part := range parts {
		wg.Go(func() { reads[i].entries, reads[i].err = s.History(ctx, ns, part) })
	}
	wg.Wait()
	entries, edge, err := q.mergeReads(reads)
	if err != nil {
		return nil, err
	}
	scanned := q
	if edge != nil {
		scanned = q.scannedTo(*edge)
	}
	entries, deployEdge := s.synthesizeProgress(ctx, scanned, resource, pc, entries)
	if !deployEdge.IsZero() {
		edge = &deployEdge
	}
	entries = q.capToLimit(entries)
	if edge != nil {
		return nil, &ScanIncompleteError{Entries: entries, ScannedTo: *edge}
	}
	return entries, nil
}

// queryDatastoreLogs is the one datastore-scoped core read behind the REST,
// GraphQL, and MCP log adapters, for a managed Postgres or Key Value alike.
// Render addresses every log-producing resource through the generic `resource`
// filter, so no parallel public API is needed. The datastore's authorization
// gate runs before either a Loki selector or a pod selector is constructed.
func (s *Service) queryDatastoreLogs(ctx context.Context, q LogQuery) ([]LogEntry, error) {
	target, err := s.datastoreTarget(ctx, &q, s.History != nil)
	if err != nil {
		return nil, err
	}
	if err := q.compileLevelFilter(); err != nil {
		return nil, err
	}
	if s.History == nil && s.PodLogs == nil {
		return nil, core.ErrLogsUnavailable
	}
	if target.idle {
		return []LogEntry{}, nil
	}
	q = q.normalized()
	pods, err := target.list(ctx)
	if err != nil {
		return nil, err
	}
	s.translateInstanceFilter(ctx, target.resource, target.namespace, &q, candidatesFromPods(pods))
	if s.History != nil {
		entries, err := s.History(ctx, target.namespace, q)
		return labelHistory(entries, err, target.resource)
	}
	entries, err := s.collectDatastorePodLogs(ctx, q, pods, target)
	if err != nil {
		return nil, err
	}
	return setLogResource(q.capToLimit(q.filter(entries)), target.resource), nil
}

// datastoreTarget is the opening every managed-datastore read shares —
// history, label discovery and the live tail (w5/m139): authorize the `dpg-` or
// `red-` resource for can_view_logs, point q at the datastore's own streams,
// and validate q. The target it answers says where the datastore's process log
// lives and how to follow it, and whether q can match a line of it at all:
// Render matches each filter against a datastore line's labels, so a type
// filter without app, a request filter (method, statusCode, host, path) or a
// build filter answers an empty page and an idle tail on its reference
// database, not a 400 (read 2026-12-22, w6/333), and so does an instance
// filter, since its lines carry none (read 2026-12-23, w6/345).
func (s *Service) datastoreTarget(ctx context.Context, q *LogQuery, fromStore bool) (tailTarget, error) {
	requested := q.App
	var target tailTarget
	if isPostgresResource(requested) {
		database, cluster, err := s.authorizeLogDatabase(ctx, requested)
		if err != nil {
			return tailTarget{}, err
		}
		if err := core.NotFoundIfDeleting(database); err != nil {
			return tailTarget{}, err
		}
		q.App, q.Database, q.databaseCluster = "", database.Name, cluster
		target = tailTarget{
			workspace: database.Labels[core.LabelTenant],
			namespace: database.Namespace, name: database.Name,
			container: core.CNPGPostgresContainer, logType: datastorelogs.KindPostgres,
			list: func(ctx context.Context) ([]corev1.Pod, error) {
				pods, err := s.DatabasePods(ctx, database)
				if cluster == "" || err != nil {
					return pods, err
				}
				return slices.DeleteFunc(pods, func(p corev1.Pod) bool { return p.Labels[core.PodLabelCNPGCluster] != cluster }), nil
			},
			revalidate: func(ctx context.Context) error {
				var fresh appv1alpha1.Database
				if err := s.Client.Get(ctx, client.ObjectKeyFromObject(database), &fresh); err != nil {
					return err
				}
				if err := s.AuthorizeDatabaseFresh(ctx, core.RelCanViewLogs, &fresh); err != nil {
					return err
				}
				if _, replica, ok := core.SplitReadReplicaID(requested); ok && !core.HasReadReplica(&fresh, replica) {
					return core.NotFound("read replica")
				}
				return nil
			},
		}
	} else {
		kv, err := s.AuthorizeKeyValue(ctx, core.RelCanViewLogs, requested)
		if err != nil {
			return tailTarget{}, err
		}
		if err := core.NotFoundIfDeleting(kv); err != nil {
			return tailTarget{}, err
		}
		q.App, q.KeyValue = "", kv.Name
		target = tailTarget{
			workspace: kv.Labels[core.LabelTenant],
			namespace: kv.Namespace, name: kv.Name,
			container: core.ValkeyContainer, logType: datastorelogs.KindKeyValue,
			list: func(ctx context.Context) ([]corev1.Pod, error) {
				return s.KeyValuePods(ctx, kv.Namespace, kv.Name)
			},
			revalidate: func(ctx context.Context) error {
				var fresh appv1alpha1.KeyValue
				if err := s.Client.Get(ctx, client.ObjectKeyFromObject(kv), &fresh); err != nil {
					return err
				}
				return s.AuthorizeKeyValueFresh(ctx, core.RelCanViewLogs, &fresh)
			},
		}
	}
	target.resource = requested
	if err := q.refuseSandboxFilters(); err != nil {
		return tailTarget{}, err
	}
	// CNPG and Valkey pods change rarely, and a slower re-list only delays
	// re-attaching to a restarted container; each is an uncached pod LIST.
	target.relist = 5 * s.tailRelistInterval()
	if q.Resolve != nil {
		if err := q.Resolve(q); err != nil {
			return tailTarget{}, err
		}
	}
	if err := q.validate(); err != nil {
		return tailTarget{}, err
	}
	if err := s.scopeToRetention(ctx, target.workspace, q, fromStore); err != nil {
		return tailTarget{}, err
	}
	target.idle = !q.matchesInstancelessAppLines()
	// An instance filter left here is a negated one, and a datastore's lines
	// carry no instance for it to exclude (w6/345, w6/365).
	q.Instance = nil
	q.Types = nil
	return target, nil
}

// labelHistory attributes a durable-history read to the requested resource,
// including the covered part of a scan that ran out of time, which travels as
// a *ScanIncompleteError for the adapters to page on from (w4/m140).
func labelHistory(entries []LogEntry, err error, resource string) ([]LogEntry, error) {
	var partial *ScanIncompleteError
	if errors.As(err, &partial) {
		partial.Entries = setLogResource(partial.Entries, resource)
		return nil, partial
	}
	return setLogResource(entries, resource), err
}

// isPostgresResource reports whether resource is a Postgres's id or one of
// its read replicas' ("<dpg- id>-ro-<key>", core.ReadReplicaID), whose own
// lines a read by that id answers (w6/m1158).
func isPostgresResource(resource string) bool {
	if _, _, replica := core.SplitReadReplicaID(resource); replica {
		return true
	}
	kind, ok := ids.KindOf(resource)
	return ok && kind == ids.Postgres
}

// authorizeLogDatabase authorizes can_view_logs on the Postgres resource
// names, or on the Postgres whose read replica's id it is: a Postgres owns its
// replicas, so reading a replica's logs is authorized as reading its
// Postgres's, as its metrics are (w6/m871). cluster is that replica's CNPG
// cluster, the only one its read selects, and "" for the Postgres itself. A
// replica the Postgres does not declare is absent (404), after the Postgres's
// own 403-before-404.
func (s *Service) authorizeLogDatabase(ctx context.Context, resource string) (_ *appv1alpha1.Database, cluster string, _ error) {
	primary, replica, isReplica := core.SplitReadReplicaID(resource)
	if !isReplica {
		primary = resource
	}
	database, err := s.AuthorizeDatabase(ctx, core.RelCanViewLogs, primary)
	if err != nil || !isReplica {
		return database, "", err
	}
	if !core.HasReadReplica(database, replica) {
		return nil, "", core.NotFound("read replica")
	}
	return database, appv1alpha1.ReadReplicaClusterName(database.Name, replica), nil
}

func isKeyValueResource(resource string) bool {
	kind, ok := ids.KindOf(resource)
	return ok && kind == ids.KeyValue
}

func isBuildSourceResource(resource string) bool {
	kind, ok := ids.KindOf(resource)
	return ok && kind == ids.BuildSource
}

// namesNoInstances reports whether resource's lines carry no instance: a
// Postgres's, a Key Value's, a Build Source's and a one-off job's. Render's
// database lines carry none (read 2026-12-23, w6/345), and its instance
// filter refuses every id but a service's or a cron job's (w6/353), so a Key
// Value's, a Build Source's or a job's instance would be one no read could
// filter by (w6/365, w6/374). Render's Build Source drawer and its job's
// Logs explorer show no instance either (w4/834, w6/374).
func namesNoInstances(resource string) bool {
	return core.IsDatastoreResource(resource) || isBuildSourceResource(resource) || isJobResource(resource)
}

// logResourceCtx opts into Build Source carrier resolution only when the
// caller explicitly addresses a bds-… resource, keeping service-only lookups
// and unscoped enumerations carrier-free (w2/m611, ADR097).
func logResourceCtx(ctx context.Context, resource string) context.Context {
	if isBuildSourceResource(resource) {
		return core.WithBuildSources(ctx)
	}
	return ctx
}

// compileLevelFilter turns a query's level filter into the line-level matcher
// its pod reads apply — a datastore's reads and an App's tail (the store
// applies it as a label matcher instead). App, Postgres and Key Value lines
// carry the shipper's level vocabulary (an App tail line through
// appLineLevel), so storedLevels maps Render's names as the store's matcher does.
// keep inverts it for a negated level, so a line with no level passes one.
func (q *LogQuery) compileLevelFilter() error {
	if len(q.Level) == 0 {
		return nil
	}
	filter, err := regexp.Compile(labelValuePattern(LabelLevel, q.storedLevels()))
	if err != nil {
		return core.FilterExpressionRefusal("level", err)
	}
	q.levelFilter = filter
	return nil
}

// filter keeps the entries that pass the line-level filters (keep), in place,
// and skips the pass when the query sets none: the pod-log paths' common case.
func (q LogQuery) filter(entries []LogEntry) []LogEntry {
	if !q.hasFilters() {
		return entries
	}
	return slices.DeleteFunc(entries, func(e LogEntry) bool { return !q.keep(e) })
}

// LogLabelValues lists the values a log label takes for one App — Render's
// `list_log_label_values` / `GET /v1/logs/values`, so a client discovers which
// levels, statuses, methods, instances, hosts or types actually occur instead of
// guessing. Values are always scoped to the requested App's streams: no caller can
// enumerate another tenant's pods. As on Render, they are the values "in the logs
// matching the provided filters": every filter the query carries, the line filters
// (text, path, host) included, narrows them (w4/m883). `host` is read from the
// matching request lines, as `path` is: it is not a stream label (the cardinality
// budget keeps it in the line). `level` and `method` are the exception: they
// answer Render's fixed lists (renderListedValues) once the read is authorized
// and its filters judged, whatever the lines carry (w6/344). The labels beyond
// Render's documented six answer as Render's read does (valueLabels, w6/355).
func (s *Service) LogLabelValues(ctx context.Context, label string, q LogQuery) ([]string, error) {
	values, err := s.labelValues(ctx, label, q, DiscoverableLabels)
	if err != nil {
		return nil, err
	}
	return orderedValues(label, values), nil
}

// labelValues is LogLabelValues with the labels listed from the lines:
// Render's six for its public read, and path besides for a project view's
// pickers (w3/084). Of the other labels the read takes (valueLabels),
// resource and build list what the lines carry, as on Render, and the rest
// list nothing. Each value comes placed for orderedValues: instance, type and
// build at the UTC day of their first line over the whole days the window
// touches (dayLabels), the rest unplaced, which sorts them.
func (s *Service) labelValues(ctx context.Context, label string, q LogQuery, fromLines []string) ([]labelValue, error) {
	q.byDay = isDayLabel(label)
	if label == LabelResource {
		values, err := s.resourceLabelValues(ctx, q)
		return sortedValues(values), err
	}
	if isSandboxGroupResource(q.App) {
		return s.sandboxLogLabelValues(ctx, label, q)
	}
	if isJobResource(q.App) {
		return s.jobLogLabelValues(ctx, label, q, fromLines)
	}
	if core.IsDatastoreResource(q.App) {
		return s.datastoreLogLabelValues(ctx, label, q)
	}
	requested := q.App
	app, err := s.AuthorizeApp(logResourceCtx(ctx, requested), core.RelCanViewLogs, requested)
	if err != nil {
		return nil, err
	}
	if err := q.refuseSandboxFilters(); err != nil {
		return nil, err
	}
	resource := appLogResource(app.Labels, requested)
	if err := q.validate(); err != nil {
		return nil, err
	}
	q.scopeToApp(app)
	if err := checkLabel(label); err != nil {
		return nil, err
	}
	isBuildSource, empty := scopeAppLogRead(app, &q)
	if empty || !q.narrowToBuilds() {
		// orderedValues answers a listed label's fixed list.
		return nil, nil
	}
	if err := s.applyWorkspacePlan(ctx, app, &q, true); err != nil {
		return nil, err
	}
	if q.scopeToBuildLines(true) {
		return nil, nil
	}
	if _, ok := listedValues(label); ok {
		return nil, nil
	}
	if label != LabelBuild && !slices.Contains(fromLines, label) {
		// No line of an App carries a task, a task run, a sandbox or a text,
		// and Render's public read lists no path, on a web service with
		// request lines too (w6/355).
		return nil, nil
	}
	if label == LabelInstance && q.includesBuild() {
		// A build line names no instance (tagLogEntry), and a Build Source
		// reads build lines alone (scopeToBuildSource).
		q.Types = withoutBuild(q.Types)
		if len(q.Types) == 0 {
			return nil, nil
		}
	}
	if s.LabelValues == nil {
		return nil, core.ErrLogStoreUnavailable
	}
	if err := s.scopeToBuilds(ctx, resource, isBuildSource, &q); err != nil {
		return nil, err
	}
	if q.noRequest && label == LabelStatusCode {
		// A request-only label: a plan without HTTP request logs has none to
		// discover (w8/m138 t012).
		return nil, nil
	}
	if label == LabelPath || label == LabelHost {
		// Only a request line has a path or a host: an app or build read, a
		// static site, or a plan without request logs, has none. The read
		// asks for request lines alone, so no app line that happens to carry
		// the same JSON field names a value (w4/m883).
		if !q.wants(LogTypeRequest) {
			return nil, nil
		}
		q.Types = []string{LogTypeRequest}
	}
	if label == LabelBuild {
		// Only a build line has a build: Render's read answers type=app or
		// type=request with none, and a read naming no type with its builds
		// (w6/355).
		if !q.wants(LogTypeBuild) {
			return nil, nil
		}
		q.Types = []string{LogTypeBuild}
	}
	// app.Namespace is the App's `<ws>` namespace under ADR043 (see QueryLogs);
	// the discoverable stream labels live there, not in the shared s.Namespace.
	nq := q.valuesQuery()
	if len(nq.Instance) > 0 {
		pods, _ := s.ownPods(ctx, app.Namespace, nq)
		s.translateInstanceFilter(ctx, resource, app.Namespace, &nq, candidatesFromPods(pods))
	}
	if label == LabelBuild {
		return s.buildLabelValues(ctx, app, resource, isBuildSource, nq)
	}
	found, err := s.readValues(ctx, app.Namespace, label, nq)
	if err != nil || !nq.byDay {
		return found, err // statusCode, host and path: the window's own lines
	}
	if label == LabelInstance {
		return s.appInstanceValues(ctx, app, resource, found), nil
	}
	// The type of a deploy's narrated build lines, placed at the first of them.
	found = append(found, progressLabelValues(s.readBuildDeploys(ctx, nq, resource, newProgressContext(app), true).lines, label)...)
	if q.noRequest {
		found = slices.DeleteFunc(found, func(v labelValue) bool { return v.value == LogTypeRequest })
	}
	return found, nil
}

// appInstanceValues names an App's instances found (nameInstances) and keys a
// cron job's by when each started (runStarts, runKey), as Render's day lists a
// cron job's runs in the order they ran; a service's day lists its instances
// sorted.
func (s *Service) appInstanceValues(ctx context.Context, app *appv1alpha1.App, resource string, found []labelValue) []labelValue {
	cron := app.Spec.Type == appv1alpha1.TypeCronJob
	if cron {
		found = s.runStarts(ctx, app.Namespace, appv1alpha1.CronJobName(app.Name), found)
	}
	found = nameInstances(resource, found)
	if cron {
		for i := range found {
			found[i].key = runKey(resource, found[i])
		}
	}
	return found
}

// buildLabelValues lists the builds of an App's build lines that nq reads, as
// a /logs read labels them: a build Job pod's build (buildIndex) and a
// platform line's own (progressLabelValues), each at the day of the first
// line that names it. A window with more deploys than a read looks at
// (maxDeployBatches) lists the newest ones' builds.
func (s *Service) buildLabelValues(ctx context.Context, app *appv1alpha1.App, resource string, isBuildSource bool, nq LogQuery) ([]labelValue, error) {
	pods, err := s.storeValues(ctx, app.Namespace, LabelInstance, nq)
	if err != nil {
		return nil, err
	}
	deploys := s.readBuildDeploys(ctx, nq, resource, newProgressContext(app), false)
	if deploys.err != nil {
		return nil, deploys.err
	}
	index := newBuildIndex(nq.App, deploys.rows, isBuildSource)
	values := progressLabelValues(deploys.lines, LabelBuild)
	for _, pod := range pods {
		if build := index.buildOf(pod.value); build != "" {
			values = append(values, labelValue{value: build, day: pod.day, at: pod.at})
		}
	}
	return values, nil
}

// resourceLabelValues answers the resource label for one resource: its id
// when the read finds a line of it, and nothing otherwise. Render's read
// lists a resource only with a line: a static site with none, or a cron job
// read for request lines, answers [] (read 2026-12-23, w6/355). The line is
// read as a /logs page reads it (QueryLogs), so every kind of resource, its
// authorization, its filters and its plan answer as they answer there.
func (s *Service) resourceLabelValues(ctx context.Context, q LogQuery) ([]string, error) {
	q.Limit = 1
	entries, err := s.QueryLogs(ctx, q)
	var partial *ScanIncompleteError
	if errors.As(err, &partial) {
		entries, err = partial.Entries, nil
	}
	if err != nil {
		return nil, err
	}
	if len(entries) == 0 {
		return []string{}, nil
	}
	return []string{entries[0].Labels["service"]}, nil
}

// errLabelRequired is Render's `/logs/values` refusal of a read naming no
// label, or a blank one (read live 2026-12-23, w6/348).
var errLabelRequired = core.BadRequestSentence("label is required")

// checkLabel refuses a label no read takes (valueLabels) in Render's
// sentences (read live 2026-12-23, w6/348): none, or a blank one, `label is
// required`, and any other `invalid label: <label>`, which repeats the label
// only when it is made of an id's characters (core.IDCharacters, ADR006).
// REST, GraphQL and the reads of each resource answer it alike; MCP's schema
// takes Render's six alone.
func checkLabel(label string) error {
	switch {
	case label == "":
		return errLabelRequired
	case slices.Contains(valueLabels, label):
		return nil
	case core.IDCharacters.MatchString(label):
		return core.BadRequestSentence("invalid label: " + label)
	default:
		return core.BadRequestSentence("invalid label")
	}
}

// datastoreLogLabels are the labels a managed datastore's lines carry: a
// level (a Postgres record's severity, a Valkey line's marker — w5/m139), and
// on a Postgres its type, app (w6/326). Neither carries an instance
// (namesNoInstances): Render labels a database's lines resource, level and
// type alone (read 2026-12-23, w6/345), and refuses a Key Value's instance id
// (w6/365).
func datastoreLogLabels(resource string) []string {
	if isPostgresResource(resource) {
		return []string{LabelLevel, LabelType}
	}
	return []string{LabelLevel}
}

// datastoreLogLabelValues discovers a Postgres's type values
// (datastoreLogLabels); level and method answer Render's fixed lists
// (renderListedValues), as on every resource. Any other label it takes
// (checkLabel) has no values: Render documents every label for every
// resource, and a datastore's lines carry no instance, host, statusCode or
// build, nor a Key Value's a type a filter names (they read keyvalue), so a
// datastore-only read answers [] rather than refusing (w22/076), as one whose
// filters match none of its lines does (w6/333).
func (s *Service) datastoreLogLabelValues(ctx context.Context, label string, q LogQuery) ([]labelValue, error) {
	target, err := s.datastoreTarget(ctx, &q, true)
	if err != nil {
		return nil, err
	}
	if err := checkLabel(label); err != nil {
		return nil, err
	}
	if _, ok := listedValues(label); ok {
		return nil, nil // orderedValues answers its fixed list
	}
	if target.idle || !slices.Contains(datastoreLogLabels(target.resource), label) {
		return nil, nil
	}
	// What is left is a Postgres's type, read with no instance filter: its
	// lines carry none (datastoreTarget).
	if s.LabelValues != nil {
		found, err := s.storeValues(ctx, target.namespace, label, q.valuesQuery())
		if err != nil {
			return nil, err
		}
		for i := range found {
			found[i].value = historyType(found[i].value)
		}
		return found, nil
	}
	pods, err := target.list(ctx)
	if err != nil || len(pods) == 0 {
		return nil, err
	}
	return sortedValues([]string{LogTypeApp}), nil // every line of a Postgres's pods is type app
}

// tailOpenedAt is the moment a Render-transport tail with no startTime opens:
// its backlog ends there and its live part begins about then (w8/288, w6/391).
// A variable so this package's tests, whose fixture lines are dated in the
// past, can keep reading them.
var tailOpenedAt = time.Now

// AuditVerbFollowLogs is the audit verb of a live tail on every transport: the
// exported FollowLogs derives it, and REST's subscribe route, which reaches the
// tail from a handler and a goroutine per resource, names it.
const AuditVerbFollowLogs = "logs.FollowLogs"

// FollowLogs streams a resource's new log lines to emit until ctx is cancelled
// or emit errors. The tail always reads live pod logs (never the store —
// real-time, zero ingest lag). It serves app logs from App pods and type=build
// from the active build pod in the build namespaces, with the text/time/instance
// filters, refusing store-only filters over those; and a managed datastore's
// process log with its instance/text/level filters (w5/m139). Requires a PodLogStream (nil =>
// core.ErrLogsUnavailable).
//
// An app tail stays open for as long as it is authorized and the App exists:
// it attaches to each app pod once that pod's container has started — the next
// cron run, a wake from hibernation, a new deploy, a scale-up — and never ends
// merely because every pod it was following has exited (w1/m146). Before, a
// cron job between runs closed the stream ~300 ms after replaying its last run,
// and the dashboard reconnected every ~3 s behind a "disconnected" banner.
func (s *Service) FollowLogs(ctx context.Context, q LogQuery, emit func(LogEntry) error) error {
	return s.followLogs(ctx, q, emit, nil)
}

// followLogs is FollowLogs with a transport keepalive. A non-nil heartbeat is
// called every TailHeartbeatInterval on every tail, serialized with emit, so a
// transport can write its keepalive without racing a log frame.
func (s *Service) followLogs(ctx context.Context, q LogQuery, emit func(LogEntry) error, heartbeat func() error) error {
	// Render's subscribe with no startTime sends its backlog (sendBacklog) and
	// then what is generated from that point on: a zero Since followed each pod
	// from offset 0 and replayed its whole log first (w8/288). With no backlog
	// it begins one second before it opened, which absorbs clock skew between
	// bex-api and the node, whose kubelet bound is whole seconds anyway. A
	// caller's startTime, endTime or Last-Event-ID resume keeps its own bound,
	// and the dashboard's SSE tails keep theirs.
	if opened := tailOpenedAt(); q.renderStream && q.Since.IsZero() && q.End.IsZero() && !opened.IsZero() {
		q.Since = q.liveFrom
		if q.Since.IsZero() {
			q.Since = opened.Add(-time.Second)
		}
	}
	if isSandboxGroupResource(q.App) {
		return s.followSandboxLogs(ctx, q, emit, heartbeat)
	}
	if isJobResource(q.App) {
		return s.followJobLogs(ctx, q, emit, heartbeat)
	}
	if core.IsDatastoreResource(q.App) {
		return s.followDatastore(ctx, q, emit, heartbeat)
	}
	requested := q.App
	app, err := s.AuthorizeApp(logResourceCtx(ctx, requested), core.RelCanViewLogs, requested)
	if err != nil {
		return err
	}
	if err := q.refuseSandboxFilters(); err != nil {
		return err
	}
	resource := appLogResource(app.Labels, requested)
	q.scopeToApp(app)
	if err := q.validate(); err != nil {
		return err
	}
	// The refusal is about the PRODUCERS, not the deployment: a filter the
	// requested type cannot carry is a bad request (400), never "the store is
	// missing". It routes before the plan rule: request filters select
	// request lines, so on a plan without request logs they answer its plan
	// error, as type=request does.
	if q, err = q.liveSubscribable(); err != nil {
		return err
	}
	// A static site's tail without type=build stays open on keepalives.
	staticSite := dropStaticSiteRequests(app, &q)
	isBuildSource, _ := scopeToBuildSource(app, &q)
	if err := s.applyWorkspacePlan(ctx, app, &q, false); err != nil {
		return err
	}
	// A tail follows the build pods themselves, whether or not a store is
	// wired.
	q.scopeToBuildLines(true)
	if err := s.scopeToBuilds(ctx, resource, isBuildSource, &q); err != nil {
		return err
	}
	if err := q.compileLevelFilter(); err != nil {
		return err
	}
	// Each producer needs its own source: pod lines (and the build tail) read
	// pod stdout, request lines poll the log store. A request-only stream on
	// a store-less deployment fails closed here, before any streaming header;
	// a mixed or all-types stream without a store still serves its pod lines
	// (the pre-poll behavior), just with no request producer. A static site
	// drops request polling (q.noRequest), so it never reads the store.
	if q.onlyRequest() && !q.noRequest && s.History == nil {
		return core.ErrLogStoreUnavailable
	}
	if (q.wants(LogTypeApp) || q.wants(LogTypeBuild)) && s.PodLogsFollow == nil {
		return core.ErrLogsUnavailable
	}
	q = q.normalized()
	podsLive, err := s.ownPods(ctx, app.Namespace, q)
	if err != nil {
		return err
	}
	// The caller's instance selectors, before translation: a pod that starts
	// after subscribe is matched against these, not against the names that
	// resolved from the pods present now. Only the App's pods take them: a
	// build line names no instance, so a build tail takes none
	// (scopeToBuildLines).
	selectors := slices.Clone(q.Instance)
	s.translateInstanceFilter(ctx, resource, app.Namespace, &q, candidatesFromPods(podsLive))
	// Authorization lifetime (w4/034): admission authorized once above, but an
	// established tail must not outlive the grant. The watchdog re-checks FRESH
	// (uncached) on the interval; a deny, a checker failure, or the App's
	// deletion cancels the stream ctx, which ends every producer goroutine and
	// the emit loops below — and with them the caller's subscription cap slots.
	// An allowed re-check touches nothing: the tail is not interrupted.
	target := tailTarget{
		resource: resource, namespace: app.Namespace, name: app.Name,
		container: core.AppContainer, logType: LogTypeApp,
		list: func(ctx context.Context) ([]corev1.Pod, error) { return s.ownPods(ctx, app.Namespace, q) },
		revalidate: func(ctx context.Context) error {
			return s.revalidateTailTarget(ctx, app.Namespace, app.Name)
		},
		relist:       s.tailRelistInterval(),
		pollRequests: true,
	}
	ctx, stopWatchdog := core.WithRevalidation(ctx, s.revalidateInterval(), s.withKeyGrant(target.revalidate))
	defer stopWatchdog()
	pc := newProgressContext(app)
	target.rollout = s.newRolloutFollower(q, resource, pc)
	if q.noType {
		// Types that name no line: the tail follows nothing and stays open on
		// its keepalives under the watchdog, as Render's does (w6/346).
		target.idle = true
		return s.followPods(ctx, q, selectors, target, nil, emit, heartbeat)
	}
	if len(q.Types) == 1 && q.Types[0] == LogTypeBuild {
		if q.renderStream {
			return s.followBuilds(ctx, q, resource, pc, emit, heartbeat)
		}
		return s.followBuildLogs(ctx, q, resource, pc, emit, heartbeat)
	}
	if q.mixesBuild() {
		return s.followPodsAndBuilds(ctx, q, selectors, target, podsLive, resource, pc, emit, heartbeat)
	}
	if !q.wants(LogTypeApp) && !q.wants(LogTypeRequest) && !((staticSite || isBuildSource) && q.onlyRequest()) {
		// SECURITY (codex #3): a query wanting no produced type (e.g.
		// type=predeploy) has nothing to stream; it must NOT park on
		// ctx.Done() holding one of the process-global SSE slots until the
		// client disconnects. Refuse immediately so the slot is released.
		// (liveSubscribable refuses it above and pre-slot in logsSubscribe;
		// this is the backstop beside the producers.)
		// A static site whose request-only tail was dropped by
		// dropStaticSiteRequests is the deliberate exception: it stays open
		// quietly on keepalives in followPods (w4/585, w32/102).
		return fmt.Errorf("%w: the live tail streams only app, build and request logs; type=%v has no live producer — use the historical logs query", core.ErrBadRequest, q.Types)
	}

	// app.Namespace: the pods stream from their `<ws>` namespace under ADR043,
	// the same namespace translateInstanceFilter selected them in.
	return s.followPods(ctx, q, selectors, target, podsLive, emit, heartbeat)
}

// followBuildsIdleWait is how long a build tail waits between looks for the
// next build when none is running (BuildPodWaitInterval overrides it in
// tests): each look reads the build pods and the newest deploy row.
const followBuildsIdleWait = 5 * time.Second

// followBuildsDedupe is how many recent line identities a build tail keeps, a
// second guard against sending a line twice: each pass resumes after the last
// line sent, and one narration follower serves every pass.
const followBuildsDedupe = 1024

// followBuilds is a build tail that follows every build of the App while it is
// open (w8/m159): Render's subscription is a filter over what is generated
// from now on. A pass is followBuild, which streams the running build to its
// end. With no build running it answers ErrBuildNotRunning, and a failed read
// of the build pods ends it too; both mean "look again". Only the client
// going away ends the tail. Nothing from before the tail opened (or the
// caller's startTime, which never moves back) is sent: each pass resumes after
// the last line sent, one progress follower narrates each platform line once,
// and recent line identities are kept as a second guard. heartbeat (nil-safe)
// is written on its interval under the same lock as every line.
func (s *Service) followBuilds(ctx context.Context, q LogQuery, resource string, pc progressContext, emit func(LogEntry) error, heartbeat func() error) error {
	if q.Since.IsZero() {
		q.Since = time.Now()
	}
	wait := s.BuildPodWaitInterval
	if wait <= 0 {
		wait = followBuildsIdleWait
	}
	// A large scoped tail's followers look less often, as they re-list.
	wait *= time.Duration(max(1, q.pace.every))
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	out := &tailWriter{cancel: cancel}
	stop := out.keepAlive(ctx, s.tailHeartbeatInterval(), heartbeat)
	defer stop()
	var last time.Time
	sent := newRecentKeys(followBuildsDedupe)
	send := func(e LogEntry) error {
		return out.do(func() error {
			if !sent.add(logID(e)) {
				return nil
			}
			if err := emit(e); err != nil {
				return err
			}
			if t, err := time.Parse(time.RFC3339Nano, e.Timestamp); err == nil && t.After(last) {
				last = t
			}
			return nil
		})
	}
	prog := s.newProgressFollower(q, resource, pc)
	if prog != nil {
		prog.streamPreDeploy = !pc.isBuildSource()
	}
	seenPreDeploy := map[string]bool{}
	for {
		passStart := time.Now()
		_ = s.followBuild(ctx, q, resource, pc.isBuildSource(), prog, send)
		if failed := out.failed(); failed != nil {
			return failed
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !pc.isBuildSource() {
			_ = s.followPreDeploy(ctx, q, resource, pc.namespace, prog, seenPreDeploy, send)
		}
		if failed := out.failed(); failed != nil {
			return failed
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// The next pass starts after the last line sent, and no later than
		// this pass's start, so a build that began while it looked is read
		// whole.
		next := passStart
		if resume := last.Add(time.Nanosecond); !last.IsZero() && resume.Before(next) {
			next = resume
		}
		if next.After(q.Since) {
			q.Since = next
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
	}
}

// followPreDeploy streams the active deploy's pre-deploy Job pod from the App's
// own namespace (ADR043 D8) onto a WebSocket build tail (w32/092). It emits
// each line as type=build with the pod's projected instance id — matching the
// Alloy-shipped history read's labels and logID — between the step's start/
// Running narration and its verdict. When DeployProgress is wired, progressFollower
// holds the step's verdict and everything after it until this pod finishes
// streaming (or the step settles with no started container), so even a fast
// step prints its output before `==> Pre-deploy has failed` or `==> Pre-deploy
// complete!`.
func (s *Service) followPreDeploy(ctx context.Context, q LogQuery, resource, appNS string, prog *progressFollower, seenPods map[string]bool, emit func(LogEntry) error) error {
	if prog == nil {
		pod, found := s.findPreDeployPod(ctx, q, appNS, 0, q.readFrom(), seenPods)
		if !found || !containerStarted(&pod, core.PreDeployContainer) {
			return nil
		}
		opened, err := s.streamPreDeployPod(ctx, q, appNS, resource, pod.Name, "", q.readFrom(), nil, emit)
		if opened || podFinished(&pod) {
			seenPods[podFollowKey(&pod)] = true
		}
		return err
	}
	if !prog.needsPreDeploy(prog.row) {
		return nil
	}
	deployID, gen := prog.row.ID, prog.row.Generation
	since := prog.q.readFrom()
	wait := s.buildPodWait()
	// On a native runtime, wait briefly for the operator/reconciler to record
	// ContainerStartedAt so `==> Running '<command>'` prints before the
	// command's first output line. Kubelet keeps the container's log from
	// `since`, so delaying open loses no lines.
	runningWaitLeft := 2
	for {
		if prog.readRow(ctx, deployID) {
			if err := prog.emitRow(prog.row, false, emit); err != nil {
				return err
			}
			if gen <= 0 && prog.row.Generation > 0 {
				gen = prog.row.Generation
			}
		}
		pod, found := s.findPreDeployPod(ctx, q, appNS, gen, since, seenPods)
		if found && containerStarted(&pod, core.PreDeployContainer) {
			if prog.row.PreDeploy.Native && prog.row.PreDeploy.ContainerStartedAt.IsZero() && preDeployOpen(prog.row) && runningWaitLeft > 0 {
				runningWaitLeft--
			} else {
				opened, err := s.streamPreDeployPod(ctx, prog.q, appNS, resource, pod.Name, deployID, since, prog, emit)
				if err != nil {
					return err
				}
				if opened || podFinished(&pod) || !preDeployOpen(prog.row) {
					seenPods[podFollowKey(&pod)] = true
					prog.markPreDeployDrained(deployID)
					return prog.awaitPreDeployClose(ctx, deployID, emit)
				}
			}
		} else if !preDeployOpen(prog.row) {
			// The step already settled and no started pod exists (e.g.,
			// StartError, ImagePullBackOff, or pod already reaped).
			prog.markPreDeployDrained(deployID)
			return prog.emitRow(prog.row, false, emit)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
	}
}

// findPreDeployPod resolves the newest unseen pre-deploy step pod for q.App in
// appNS. When gen > 0 it matches the exact Job name for that release
// generation, excluding other deploys' pods and initialDeployHook pods.
func (s *Service) findPreDeployPod(ctx context.Context, q LogQuery, appNS string, gen int64, since time.Time, seenPods map[string]bool) (corev1.Pod, bool) {
	pods, err := s.PreDeployPods(ctx, q.App, appNS)
	if err != nil {
		return corev1.Pod{}, false
	}
	var job string
	if gen > 0 {
		job = appv1alpha1.PreDeployJobName(q.App, appv1alpha1.BuildRevision(gen))
	}
	var matches []corev1.Pod
	for i := range pods {
		p := pods[i]
		if !q.keepPod(p.Name) || seenPods[podFollowKey(&p)] {
			continue
		}
		if job != "" {
			if !isJobPod(p.Name, job) {
				continue
			}
		} else if isInitialDeployHookPod(&p) || terminatedBefore(p, since)[core.PreDeployContainer] {
			continue
		}
		matches = append(matches, p)
	}
	if len(matches) == 0 {
		return corev1.Pod{}, false
	}
	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].CreationTimestamp.Time.Equal(matches[j].CreationTimestamp.Time) {
			return matches[i].Name < matches[j].Name
		}
		return matches[i].CreationTimestamp.Time.Before(matches[j].CreationTimestamp.Time)
	})
	return matches[len(matches)-1], true
}

func isInitialDeployHookPod(pod *corev1.Pod) bool {
	return pod.Labels[appv1alpha1.LabelPreDeployStep] == appv1alpha1.PreDeployStepInitialDeployHook || strings.Contains(pod.Name, "-hook-")
}

// streamPreDeployPod follows one pre-deploy pod's `predeploy` container onto
// emit as LogTypeBuild lines, while polling deployID's row for start-phase
// narration (verdict held until EOF).
func (s *Service) streamPreDeployPod(ctx context.Context, q LogQuery, appNS, resource, podName, deployID string, since time.Time, prog *progressFollower, emit func(LogEntry) error) (bool, error) {
	ns := appNS
	if ns == "" {
		ns = s.Namespace
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	ch := make(chan LogEntry, 64)
	var opened atomic.Bool
	go func() {
		defer close(ch)
		s.streamContainerLogs(ctx, ns, q.App, podName, core.PreDeployContainer, LogTypeBuild, since, false, ch, &opened)
	}()
	var narrateC <-chan time.Time
	if prog != nil && deployID != "" {
		ticker := time.NewTicker(s.buildPodWait())
		defer ticker.Stop()
		narrateC = ticker.C
	}
	for {
		select {
		case <-ctx.Done():
			return opened.Load(), ctx.Err()
		case <-narrateC:
			if prog.readRow(ctx, deployID) {
				if err := prog.emitRow(prog.row, false, emit); err != nil {
					return opened.Load(), err
				}
			}
		case e, ok := <-ch:
			if !ok {
				return opened.Load(), nil
			}
			if !q.keep(e) {
				continue
			}
			setLogEntryResource(&e, resource)
			if err := emit(e); err != nil {
				return opened.Load(), err
			}
		}
	}
}

// recentKeys is a bounded set of the most recently added keys.
type recentKeys struct {
	set   map[string]bool
	order []string
	next  int
}

func newRecentKeys(n int) *recentKeys {
	return &recentKeys{set: make(map[string]bool, n), order: make([]string, 0, max(n, 1))}
}

// add records key and reports whether it was new. Past capacity, the oldest
// key is forgotten.
func (r *recentKeys) add(key string) bool {
	if r.set[key] {
		return false
	}
	if len(r.order) < cap(r.order) {
		r.order = append(r.order, key)
	} else {
		delete(r.set, r.order[r.next])
		r.order[r.next] = key
		r.next = (r.next + 1) % len(r.order)
	}
	r.set[key] = true
	return true
}

// withoutBuild is types with build left out.
func withoutBuild(types []string) []string {
	return slices.DeleteFunc(slices.Clone(types), func(t string) bool { return t == LogTypeBuild })
}

// followPodsAndBuilds is a tail of build lines beside app or request lines
// (w8/m159), a tail that names no type among them (w6/m1163): the App's pods
// and request log as followPods streams them, and every build as followBuilds
// does, onto one transport. Writes and keepalives are serialized; the first
// producer to fail ends both. A build line names no instance, so a negated
// instance filter excludes none of them (scopeToBuildLines).
func (s *Service) followPodsAndBuilds(ctx context.Context, q LogQuery, selectors []string, target tailTarget, pods []corev1.Pod, resource string, pc progressContext, emit func(LogEntry) error, heartbeat func() error) error {
	rest := q
	rest.Types = withoutBuild(q.Types)
	var mu sync.Mutex
	serial := func(e LogEntry) error {
		mu.Lock()
		defer mu.Unlock()
		return emit(e)
	}
	var beat func() error
	if heartbeat != nil {
		beat = func() error {
			mu.Lock()
			defer mu.Unlock()
			return heartbeat()
		}
	}
	builds := q
	builds.Types, builds.Instance = []string{LogTypeBuild}, nil
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	buildErr := make(chan error, 1)
	go func() {
		err := s.followBuilds(ctx, builds, resource, pc, serial, nil)
		cancel()
		buildErr <- err
	}()
	podErr := s.followPods(ctx, rest, selectors, target, pods, serial, beat)
	cancel()
	err := <-buildErr
	for _, e := range []error{podErr, err} {
		if e != nil && !errors.Is(e, context.Canceled) {
			return e
		}
	}
	return ctx.Err()
}

// followDatastore is the live tail of a managed Postgres or Key Value
// (w5/m139): its pods' process log, followed and parsed as the historical pod
// read parses it, under the same authorization, filters and watchdog as an
// app tail. Render's /logs/subscribe takes a postgres or redis resource as it
// takes a service.
func (s *Service) followDatastore(ctx context.Context, q LogQuery, emit func(LogEntry) error, heartbeat func() error) error {
	target, err := s.datastoreTarget(ctx, &q, false)
	if err != nil {
		return err
	}
	if err := q.compileLevelFilter(); err != nil {
		return err
	}
	if s.PodLogsFollow == nil {
		return core.ErrLogsUnavailable
	}
	q = q.normalized()
	pods, err := target.list(ctx)
	if err != nil {
		return err
	}
	selectors := slices.Clone(q.Instance)
	s.translateInstanceFilter(ctx, target.resource, target.namespace, &q, candidatesFromPods(pods))
	ctx, stopWatchdog := core.WithRevalidation(ctx, s.revalidateInterval(), s.withKeyGrant(target.revalidate))
	defer stopWatchdog()
	return s.followPods(ctx, q, selectors, target, pods, emit, heartbeat)
}

// withKeyGrant adds the caller's grant to a live tail's watchdog: a scoped API
// key whose "View service logs" is taken away loses its open tail at the next
// tick, as one whose role is does (w9/m496, I8).
func (s *Service) withKeyGrant(check func(context.Context) error) func(context.Context) error {
	return func(ctx context.Context) error {
		if err := s.RequireKeyGrant(ctx, core.KeyMonitoringLogs); err != nil {
			return err
		}
		return check(ctx)
	}
}

// podFollow is a pod tail's record of one pod it has attached to.
type podFollow struct {
	active   bool  // a follow goroutine is still reading the pod's log
	opened   bool  // the last follow opened a log (false: kubelet refused it)
	restarts int32 // the app container's restart count when it was attached
}

type followEnd struct {
	key    string // the pod incarnation's podFollowKey
	opened bool
}

// podFollowKey names one pod incarnation: its name and UID. A StatefulSet
// replaces a Key Value or Postgres pod under the same name with a new
// container whose restart count starts at 0 again, so a tail keyed by the
// name alone never attached to the replacement (w8/239).
func podFollowKey(pod *corev1.Pod) string {
	return pod.Name + "/" + string(pod.UID)
}

// tailTarget is what a pod tail follows: one App's app container, or one
// managed datastore's process container (w5/m139).
type tailTarget struct {
	resource  string // the requested id, stamped on every emitted entry
	workspace string // the datastore's own workspace, whose plan floors its reads
	namespace string
	name      string // the CR name: the entries' service label
	container string
	logType   string
	list      func(context.Context) ([]corev1.Pod, error)
	// revalidate is the tail watchdog's fresh check: the target still exists
	// and the caller may still read its logs.
	revalidate func(context.Context) error
	relist     time.Duration
	// pollRequests adds the store poll's request lines: an App's edge traffic.
	pollRequests bool
	// idle says the query matches none of a datastore's lines: a read answers
	// none and a tail follows no pod (datastoreTarget).
	idle bool
	// rollout narrates an App's platform app lines, its deploys' rollouts and
	// a cron job's runs (w6/m1166); nil narrates none.
	rollout *rolloutFollower
}

// followPods is the pod tail's producer loop. It attaches a follow to every
// admitted pod whose target container has started, re-lists the target's pods
// every TailRelistInterval to attach to new ones, and ends only on ctx
// cancellation or an emit/heartbeat error.
//
// A pod is attached once per container life: a Succeeded cron run replays once
// per subscription (the part after the tail's lower bound; a WebSocket tail
// with none begins when it opens, w8/288), not on every re-list. A container that restarted after its
// follow ended is attached again — kubelet follows the current container, so
// the new follow reads only the new life's log — which is what a crash-looping
// service's tail used to get from the client reconnecting when its stream ended.
// A pod replaced under the same name (a StatefulSet's Key Value or Postgres
// pod) is a new incarnation, attached as a new pod (w8/239).
func (s *Service) followPods(ctx context.Context, q LogQuery, selectors []string, target tailTarget, pods []corev1.Pod, emit func(LogEntry) error, heartbeat func() error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	ch := make(chan LogEntry, 64)
	ended := make(chan followEnd, 8)
	follows := make(map[string]*podFollow, len(pods))
	// Render's per-instance line cap, as the shipper keeps it for history
	// (linecap.go). It is applied before the filters: the cap drops lines
	// whatever the viewer asked for, so a filtered tail shows what a filtered
	// history read does.
	capped := newLineCap()
	// An App container's follow opens where the cap's replay starts, up to
	// appLineReseed and appLineWindow before the tail's bound. Its earlier
	// lines pass the cap and then fail q.keep's bound, so a tail opened
	// mid-flood holds the shipper's window, not an empty one (w8/341,
	// w3/m758). The kubelet serves a follow from the container's current log
	// file, which bounds the replay: a tail that gets less keeps the
	// shipper's lines again from the next boundary before which it has read
	// a whole window or appLineLimit lines. A follow from offset 0 replays
	// the whole file anyway.
	openFrom := q.readFrom()
	warming := target.logType == LogTypeApp && !openFrom.IsZero()
	if warming {
		openFrom = capped.replayFrom(openFrom)
	}

	attach := func(pods []corev1.Pod) {
		for i := range pods {
			pod := &pods[i]
			if !q.keepPod(pod.Name) || !containerStarted(pod, target.container) {
				continue
			}
			restarts := containerRestarts(pod, target.container)
			key := podFollowKey(pod)
			if f := follows[key]; f != nil {
				restarted := f.opened && restarts > f.restarts
				// A follow kubelet refused is retried while the pod can still
				// produce output; a finished pod's unreadable log is not retried
				// every tick for the life of the subscription.
				refused := !f.opened && !podFinished(pod)
				if f.active || !(restarted || refused) {
					continue
				}
			}
			follows[key] = &podFollow{active: true, restarts: restarts}
			go func(name, key string) {
				var opened atomic.Bool
				s.streamContainerLogs(ctx, target.namespace, target.name, name, target.container, target.logType, openFrom, warming, ch, &opened)
				select {
				case ended <- followEnd{key: key, opened: opened.Load()}:
				case <-ctx.Done():
				}
			}(pod.Name, key)
		}
	}
	// A request-only subscription follows no pods: its only producer is the
	// store poll below. An idle one follows nothing and keeps its keepalives.
	tailPods := !target.idle && (!target.pollRequests || q.wants(LogTypeApp))
	if tailPods {
		attach(pods)
	}
	if target.pollRequests && q.wants(LogTypeRequest) && s.History != nil {
		go s.pollRequestLogs(ctx, q, target.namespace, ch)
	}

	relist := time.NewTicker(target.relist)
	defer relist.Stop()
	relists := 0
	// The platform's app lines are read on their own cadence, the first time
	// at once, with the tail's pace.
	var narrate <-chan time.Time
	narrations := 0
	if target.rollout != nil && !target.idle {
		if err := target.rollout.emitReached(ctx, emit); err != nil {
			return err
		}
		ticker := time.NewTicker(s.rolloutPollInterval())
		defer ticker.Stop()
		narrate = ticker.C
	}
	var beat <-chan time.Time
	if heartbeat != nil {
		ticker := time.NewTicker(s.tailHeartbeatInterval())
		defer ticker.Stop()
		beat = ticker.C
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-relist.C:
			relists++
			if !tailPods || !q.pace.due(relists) {
				continue
			}
			current, err := target.list(ctx)
			if err != nil {
				continue // a failed list is retried next tick; the tail stays up
			}
			q.mergeResolvedInstances(selectors, target.resource, candidatesFromPods(current))
			attach(current)
		case <-narrate:
			narrations++
			if !q.pace.due(narrations) {
				continue
			}
			if err := target.rollout.emitReached(ctx, emit); err != nil {
				return err
			}
		case end := <-ended:
			if f := follows[end.key]; f != nil {
				f.active, f.opened = false, end.opened
			}
		case <-beat:
			if err := heartbeat(); err != nil {
				return err
			}
		case e := <-ch:
			if !isMissedRequests(e) && (!capped.admit(e) || !q.keep(e)) {
				continue
			}
			setLogEntryResource(&e, target.resource)
			if err := emit(e); err != nil {
				return err
			}
		}
	}
}

// requestCursor is the store poll's exactly-once cursor: the newest emitted
// instant plus the identities emitted at that instant. The store query's
// start is inclusive, so the boundary instant is re-read every poll; the
// seen set is what keeps its siblings from re-emitting (w4/m107's
// group-whole rule, from the emitting side). A same-instant group larger
// than one poll page can still lose its tail past the page — the store
// stamps at nanosecond precision, so a page-sized group at one instant is
// not a shape real traffic produces.
type requestCursor struct {
	at   time.Time
	seen map[string]struct{}
}

// newRequestCursor is a cursor that has sent nothing, and admits lines from at.
func newRequestCursor(at time.Time) *requestCursor {
	return &requestCursor{at: at, seen: map[string]struct{}{}}
}

// logEntryKey is one log line's identity for exactly-once bookkeeping —
// shared with the store scan's boundary dedupe in loki.go.
func logEntryKey(e LogEntry) string {
	return e.Timestamp + "\x00" + e.Labels[LabelInstance] + "\x00" + e.Labels[LabelSandbox] + "\x00" + e.Message
}

func (c *requestCursor) admitAt(ts time.Time, e LogEntry) bool {
	if ts.Before(c.at) {
		return false
	}
	key := logEntryKey(e)
	if ts.After(c.at) {
		c.at = ts
		c.seen = map[string]struct{}{key: {}}
		return true
	}
	if _, dup := c.seen[key]; dup {
		return false
	}
	c.seen[key] = struct{}{}
	return true
}

const (
	// requestTailMaxLines and requestTailMaxAge bound what a tail of request
	// lines catches up on: a longer backlog, after a store outage, from a start
	// further back or behind a service that writes faster than the tail reads, is
	// skipped, and the tail says so (missedRequestsEntry). The dashboard keeps as
	// many live lines.
	requestTailMaxLines = 5000
	requestTailMaxAge   = time.Hour
)

// missedRequestsEntry is the platform line that tells a tail's reader which
// request lines it skipped. It is stamped where the tail goes on, so a client
// that reconnects from it does not read the gap again.
func missedRequestsEntry(from, to time.Time) LogEntry {
	return LogEntry{
		Timestamp: to.UTC().Format(time.RFC3339Nano),
		Message: fmt.Sprintf("==> This live tail leaves out request logs between %s and %s. Search that time range to see them.",
			from.UTC().Format(time.RFC3339), to.UTC().Format(time.RFC3339)),
		Labels: map[string]string{LabelType: LogTypeRequest, "container": progressContainer},
	}
}

// isMissedRequests reports whether e is missedRequestsEntry's line. No filter
// of the reader's hides it: it says their filtered lines are incomplete too.
func isMissedRequests(e LogEntry) bool {
	return e.Labels[LabelType] == LogTypeRequest && e.Labels["container"] == progressContainer
}

// pollRequestLogs is the subscribe stream's store producer (w4/m237): every
// RequestPollInterval it reads the request lines that have reached the log
// store and feeds the same merge channel the pod follows feed, so app and
// request lines interleave on one stream. It runs on the tail's revalidated
// ctx, so a revoked grant ends it with the pods. A store error retries next
// tick: a Loki blip must not tear down an established tail, exactly like a
// failed pod re-list.
//
// It keeps its position as a sandbox group's tail does (storeTailState), so the
// first read after an outage starts where the last good one ended (w4/867), but
// tells sent lines by identity: they reach the store out of order. Its first read starts at the subscription's
// start, or its Last-Event-ID, within the same bounds (w4/868); see noReplay for
// the tail that has a history read beside it.
func (s *Service) pollRequestLogs(ctx context.Context, q LogQuery, namespace string, ch chan<- LogEntry) {
	q.Types = []string{LogTypeRequest}
	st := newRequestTailState(q, time.Now())
	send := func(e LogEntry) error {
		select {
		case ch <- e:
			return nil
		case <-ctx.Done():
			return context.Cause(ctx)
		}
	}
	leftOut := func(from, to time.Time) error {
		if !q.End.IsZero() {
			to = earlier(to, q.End)
		}
		return send(missedRequestsEntry(from, to))
	}
	// skippedFrom is where a span the tail gave up on begins, until a read
	// succeeds and the reader is told. backlog counts the lines read since
	// the tail was last caught up.
	var skippedFrom time.Time
	backlog := 0
	tick := func() error {
		if st.ended(st.scanFrom) {
			return nil // past the caller's endTime: nothing is left to read or miss
		}
		if floor := time.Now().Add(-requestTailMaxAge); st.covered.Before(floor) {
			if skippedFrom.IsZero() {
				skippedFrom = st.scanFrom
			}
			st.skipTo(floor)
		}
		resumed := st.scanFrom
		tell := func() error {
			if skippedFrom.IsZero() {
				return nil
			}
			from := skippedFrom
			skippedFrom = time.Time{}
			return leftOut(from, resumed)
		}
		// The lines keep their pods' names, which the cursors go by; followPods
		// names their resource and instance.
		behind, err := s.drainStoreTail(ctx, namespace, "", st, func(e LogEntry) error {
			if err := tell(); err != nil {
				return err
			}
			return send(e)
		})
		if err != nil || st.failing {
			return err
		}
		if err := tell(); err != nil {
			return err
		}
		if !behind {
			backlog = 0
			return nil
		}
		if backlog += storeTailMaxPages * maxLogLimit; backlog < requestTailMaxLines {
			return nil
		}
		from, now := st.covered, time.Now()
		backlog = 0
		st.skipTo(now)
		return leftOut(from, now)
	}
	if tick() != nil {
		return
	}
	ticker := time.NewTicker(s.requestPollInterval())
	defer ticker.Stop()
	for ticks := 1; ; ticks++ {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if q.pace.due(ticks) && tick() != nil {
				return
			}
		}
	}
}

func (s *Service) requestPollInterval() time.Duration {
	if s.RequestPollInterval > 0 {
		return s.RequestPollInterval
	}
	return DefaultRequestPollInterval
}

// appContainerStarted reports whether a pod's app container has a log to
// follow: it is running or has run. A container still waiting (scheduling, an
// image pull) has none yet, and the pod is attached on a later re-list once it
// starts. A pod with no reported app container status is attempted unless it
// is Pending.
func containerStarted(pod *corev1.Pod, container string) bool {
	for _, status := range pod.Status.ContainerStatuses {
		if status.Name == container {
			return status.State.Waiting == nil
		}
	}
	return pod.Status.Phase != corev1.PodPending
}

func containerRestarts(pod *corev1.Pod, container string) int32 {
	for _, status := range pod.Status.ContainerStatuses {
		if status.Name == container {
			return status.RestartCount
		}
	}
	return 0
}

func podFinished(pod *corev1.Pod) bool {
	return pod.Status.Phase == corev1.PodSucceeded || pod.Status.Phase == corev1.PodFailed
}

func (s *Service) tailRelistInterval() time.Duration {
	if s.TailRelistInterval > 0 {
		return s.TailRelistInterval
	}
	return DefaultTailRelistInterval
}

func (s *Service) tailHeartbeatInterval() time.Duration {
	if s.TailHeartbeatInterval > 0 {
		return s.TailHeartbeatInterval
	}
	return DefaultTailHeartbeatInterval
}

// tailWriter is the writer of a build tail or of a scope's
// (followDynamicScope): its lines and its transport keepalive go out under one
// lock, so a keepalive never lands inside a frame, and the first write that
// fails ends the tail (cancel) and answers every later write.
type tailWriter struct {
	mu     sync.Mutex
	err    error
	cancel context.CancelFunc
}

// do runs write under the lock unless an earlier write failed; an error from
// write fails the tail.
func (t *tailWriter) do(write func() error) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.err != nil {
		return t.err
	}
	if err := write(); err != nil {
		t.err = err
		t.cancel()
		return err
	}
	return nil
}

// failed is the write that failed the tail, or nil.
func (t *tailWriter) failed() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.err
}

// keepAlive writes heartbeat (nil-safe) every interval until ctx ends or a
// write fails. A build's quiet phase (a module download, an upload) writes no
// line, and Cloudflare ends a response idle for 100 s. stop ends it and waits,
// so no keepalive races the refusal frame a transport writes once the tail
// returns.
func (t *tailWriter) keepAlive(ctx context.Context, every time.Duration, heartbeat func() error) (stop func()) {
	if heartbeat == nil {
		return func() {}
	}
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(every)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
			if t.do(heartbeat) != nil {
				return
			}
		}
	}()
	return func() {
		cancel()
		<-done
	}
}

// revalidateInterval resolves the watchdog cadence: 0 means "not configured"
// and falls back to DefaultRevalidateInterval; a negative value disables the
// watchdog outright (admission-only, the pre-w4/034 behavior).
func (s *Service) revalidateInterval() time.Duration {
	if s.RevalidateInterval == 0 {
		return DefaultRevalidateInterval
	}
	return s.RevalidateInterval
}

// revalidateTailTarget is the watchdog check for an established tail: re-fetch
// the App (its deletion ends the stream too — a tail of a gone resource has
// nothing left to be authorized FOR) and reassert can_view_logs against its
// OWN workspace through the Fresh seam, bypassing the checker's positive cache
// so a revocation takes effect within one interval, not at the next admission.
func (s *Service) revalidateTailTarget(ctx context.Context, namespace, name string) error {
	var fresh appv1alpha1.App
	if err := s.Client.Get(ctx, client.ObjectKey{Namespace: namespace, Name: name}, &fresh); err != nil {
		return err
	}
	if err := s.AuthorizeAppFresh(ctx, core.RelCanViewLogs, &fresh); err != nil {
		return err
	}
	return core.NotFoundIfDeleting(&fresh)
}

// followBuildLogs streams every currently-running container from the newest
// active build pod. Container discovery covers unsigned BuildKit (buildkit),
// signed BuildKit (buildkit init then sign), and kpack's generated step names.
// Completed pods are deliberately excluded: their history comes from Loki and
// following them would replay an older deploy under the current subscription.
//
// Platform progress lines (w1/m48): before and while waiting for the pod, the
// tail speaks the deploy's own narration — queued/building lines at subscribe,
// new phases as the wait loop observes them — so a subscriber never stares at
// a silent stream while the build image pulls. While the pod streams, the
// narration is read on the same cadence, so the line a deploy's start earns
// (`==> Building from` on a row an older operator built, the clone lines of a
// direct publish, w6/m771) arrives when the row records the build's start,
// not after the build (w8/m159 t009); after
// the pod's streams end, the tail waits for the row's verdict (awaitClose).
//
// heartbeat (nil-safe) is written on its interval under the same lock as every
// line, as followBuilds does, so a quiet build phase keeps the stream open.
func (s *Service) followBuildLogs(ctx context.Context, q LogQuery, resource string, pc progressContext, emit func(LogEntry) error, heartbeat func() error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	out := &tailWriter{cancel: cancel}
	stop := out.keepAlive(ctx, s.tailHeartbeatInterval(), heartbeat)
	defer stop()
	err := s.followBuild(ctx, q, resource, pc.isBuildSource(), s.newProgressFollower(q, resource, pc), func(e LogEntry) error {
		return out.do(func() error { return emit(e) })
	})
	if failed := out.failed(); failed != nil {
		return failed
	}
	return err
}

// followBuild is followBuildLogs with its narration follower supplied, so a
// tail that follows several builds narrates each platform line once
// (followBuilds).
func (s *Service) followBuild(ctx context.Context, q LogQuery, resource string, isBuildSource bool, prog *progressFollower, emit func(LogEntry) error) error {
	prog.beginBuild()
	if err := prog.emitReached(ctx, emit); err != nil {
		return err
	}
	pod, err := s.awaitBuildPod(ctx, q, resource, isBuildSource, prog, emit)
	if err != nil {
		return err
	}
	// The pod's build, read as the tail attaches to it: a tail outlives the
	// deploys that existed when it opened. Labels are best-effort.
	var rows []DeployProgress
	if s.DeployProgress != nil {
		rows, _ = s.DeployProgress(ctx, resource, time.Time{})
	}
	index := newBuildIndex(q.App, rows, isBuildSource)
	if err := prog.follow(rows, index.ownerOf(pod.Name), emit); err != nil {
		return err
	}
	// A phase that ended before the tail's lower bound ran before it; any
	// other is followed once seen, ended or not, from that bound. A fast phase
	// (the clone) can start and end between two polls after the tail opened,
	// and its lines are the tail's (w8/m159 t008).
	before := terminatedBefore(pod, q.readFrom())

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	ch := make(chan LogEntry, 64)
	var opened atomic.Bool
	var wg sync.WaitGroup
	startStream := func(container string) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.streamContainerLogs(ctx, pod.Namespace, q.App, pod.Name, container, LogTypeBuild, q.readFrom(), false, ch, &opened)
		}()
	}
	// Phases are attached in the pod's own order: those that ended (after
	// the tail's bound) are read to their end before a running one starts, so
	// a phase read late never prints after the one that followed it.
	started := map[string]bool{}
	attach := func(p corev1.Pod) {
		ended, running := phasesToAttach(p, started, before)
		for _, container := range append(slices.Clone(ended), running...) {
			started[container] = true
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			for _, container := range ended {
				s.streamContainerLogs(ctx, pod.Namespace, q.App, pod.Name, container, LogTypeBuild, q.readFrom(), false, ch, &opened)
			}
			for _, container := range running {
				startStream(container)
			}
		}()
	}
	attach(pod)
	// The build's phases are sequential init containers, so the set running at
	// subscribe time is not the set that will run: a subscriber connected while
	// the clone streams would otherwise never see BuildKit's output at all
	// (w6/m123). Keep watching the pod and attach to each phase as it starts —
	// until every container the spec declares has been attached (nothing more
	// can begin) or the pod turns terminal. The stream then ends the way it
	// always has: when the attached streams finish.
	allAttached := func(p *corev1.Pod) bool {
		return len(started)+len(before) >= len(p.Spec.InitContainers)+len(p.Spec.Containers)
	}
	if !allAttached(&pod) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			wait := s.buildPodWait()
			for {
				select {
				case <-ctx.Done():
					return
				case <-time.After(wait):
				}
				pods, err := s.BuildPods(ctx, q.App, s.BuildNamespace, s.KpackNamespace)
				if err != nil {
					continue
				}
				var cur *corev1.Pod
				for i := range pods {
					if pods[i].Name == pod.Name {
						cur = &pods[i]
						break
					}
				}
				if cur == nil {
					return
				}
				attach(*cur)
				if allAttached(cur) ||
					cur.Status.Phase == corev1.PodSucceeded || cur.Status.Phase == corev1.PodFailed {
					return
				}
			}
		}()
	}
	go func() { wg.Wait(); close(ch) }()

	narrate := time.NewTicker(s.buildPodWait())
	defer narrate.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-narrate.C:
			if err := prog.emitStarted(ctx, emit); err != nil {
				return err
			}
		case e, ok := <-ch:
			if !ok {
				if !opened.Load() {
					return ErrBuildNotRunning
				}
				return prog.awaitClose(ctx, emit)
			}
			if !q.keep(e) {
				continue
			}
			setLogEntryResource(&e, resource)
			index.attribute(&e, pod.Name)
			if err := emit(e); err != nil {
				return err
			}
		}
	}
}

// awaitBuildPod resolves the newest build pod with at least one running
// container. A Pending pod (or a Running one whose containers haven't started)
// is a build in flight, not a missing one — scheduling plus a cold image pull
// keep the pod silent for minutes in production, and a subscriber connecting
// the moment its deploy opens must wait for the first line rather than receive
// the terminal "no running build" event and give up right before the build
// speaks. With no pod at all it keeps waiting while the deploy row is still
// open before or during its build (w8/020: a tail started while the deploy was
// queued used to end in a second). ErrBuildNotRunning is returned only when
// nothing is pending or running and the row is not building — the
// honestly-terminal case (no build, or it already completed and its history
// belongs to Loki). Each wait tick also re-reads the deploy row
// through prog (nil-safe) so phase transitions narrate live while the pod is
// still silent.
func (s *Service) awaitBuildPod(ctx context.Context, q LogQuery, resource string, isBuildSource bool, prog *progressFollower, emit func(LogEntry) error) (corev1.Pod, error) {
	wait := s.buildPodWait()
	for {
		pods, err := s.BuildPods(ctx, q.App, s.BuildNamespace, s.KpackNamespace)
		if err != nil {
			return corev1.Pod{}, err
		}
		if len(pods) > 0 && len(q.includeJobs) < len(q.Build) {
			// A named build whose deploy waits for another one to finish has no
			// release, and so no Job to select, until that deploy runs.
			_ = s.scopeToBuilds(ctx, resource, isBuildSource, &q)
		}
		var active []corev1.Pod
		waiting := false
		for i := range pods {
			if !q.keepPod(pods[i].Name) {
				continue
			}
			// A build's steps are init containers, and Kubernetes reports a
			// pod whose init containers run as Pending until its one regular
			// container (the push) starts. So a pod is followed once any of
			// its containers runs, whatever its phase; it used to wait for
			// Running and attach only at the push, after the build's own
			// output was over (w8/m159 t008).
			switch pods[i].Status.Phase {
			case corev1.PodRunning, corev1.PodPending:
				if running := runningContainers(pods[i]); len(running) > 0 {
					active = append(active, pods[i])
				} else {
					waiting = true
				}
			}
		}
		if len(active) > 0 {
			sort.SliceStable(active, func(i, j int) bool {
				if active[i].CreationTimestamp.Time.Equal(active[j].CreationTimestamp.Time) {
					return active[i].Name < active[j].Name
				}
				return active[i].CreationTimestamp.Time.Before(active[j].CreationTimestamp.Time)
			})
			return active[len(active)-1], nil
		}
		if err := prog.emitReached(ctx, emit); err != nil {
			return corev1.Pod{}, err
		}
		if !waiting && !prog.buildOpen() {
			return corev1.Pod{}, ErrBuildNotRunning
		}
		select {
		case <-ctx.Done():
			return corev1.Pod{}, ctx.Err()
		case <-time.After(wait):
		}
	}
}

// defaultBuildPodWait is BuildPodWaitInterval's default.
const defaultBuildPodWait = 2 * time.Second

// buildPodWait is a build tail's poll cadence.
func (s *Service) buildPodWait() time.Duration {
	if s.BuildPodWaitInterval > 0 {
		return s.BuildPodWaitInterval
	}
	return defaultBuildPodWait
}

// defaultBuildCloseWait is BuildCloseWait's default. The reconciler moves a
// deploy row off its build only after it sees the build Job end: a failed
// build's `==> Build failed` came 16 s after its last line in production
// (w8/m159 t009), and a row that skipped `build_in_progress` moved on up to a
// minute after the build (w8/287).
const defaultBuildCloseWait = 2 * time.Minute

// buildCloseWait bounds a build tail's wait for its row to close.
func (s *Service) buildCloseWait() time.Duration {
	if s.BuildCloseWait > 0 {
		return s.BuildCloseWait
	}
	return defaultBuildCloseWait
}

// terminatedBefore names pod's containers that finished before since; none
// when since is zero (a tail with no lower bound reads every phase).
func terminatedBefore(pod corev1.Pod, since time.Time) map[string]bool {
	out := map[string]bool{}
	if since.IsZero() {
		return out
	}
	for _, statuses := range [][]corev1.ContainerStatus{pod.Status.InitContainerStatuses, pod.Status.ContainerStatuses} {
		for i := range statuses {
			if t := statuses[i].State.Terminated; t != nil && t.FinishedAt.Time.Before(since) {
				out[statuses[i].Name] = true
			}
		}
	}
	return out
}

// phasesToAttach is pod's containers a build tail has not attached or skipped
// yet, in the pod's own order (init containers, then regular): the ones that
// ended, then the ones running. A phase shorter than the tail's poll, such as
// the push and its "Build successful" line (w4/582), is seen ended and still
// read.
func phasesToAttach(pod corev1.Pod, started, before map[string]bool) (ended, running []string) {
	for _, statuses := range [][]corev1.ContainerStatus{pod.Status.InitContainerStatuses, pod.Status.ContainerStatuses} {
		for i := range statuses {
			name := statuses[i].Name
			if started[name] || before[name] {
				continue
			}
			switch {
			case statuses[i].State.Terminated != nil:
				ended = append(ended, name)
			case statuses[i].State.Running != nil:
				running = append(running, name)
			}
		}
	}
	return ended, running
}

func runningContainers(pod corev1.Pod) []string {
	var out []string
	for i := range pod.Status.InitContainerStatuses {
		if pod.Status.InitContainerStatuses[i].State.Running != nil {
			out = append(out, pod.Status.InitContainerStatuses[i].Name)
		}
	}
	for i := range pod.Status.ContainerStatuses {
		if pod.Status.ContainerStatuses[i].State.Running != nil {
			out = append(out, pod.Status.ContainerStatuses[i].Name)
		}
	}
	return out
}

// appLogResource is the public resource identity each returned log line carries.
// Store-managed and API-created Apps use their Render-shaped srv- id; legacy
// hand-applied CRs retain the identifier the caller used.
func appLogResource(labels map[string]string, requested string) string {
	if id := labels[core.LabelAppID]; id != "" {
		return id
	}
	return requested
}

// noSuchInstance is an internal pod selector that can never match a real name.
// Used when every public/legacy instance filter fails to resolve so the query
// stays narrow instead of dropping the filter and returning every line.
const noSuchInstance = "__bex_no_such_instance__"

// noInstance is the pod selector of an `instance` filter whose every value is
// empty: Render's `instance=` reads the lines that name no instance, a
// service's request lines, and none of its instances', builds' or
// datastores' (read live 2026-12-24, w6/363). A store stream with no pod label
// matches it (Loki's `pod=""`), and no pod, build or deploy does.
const noInstance = ""

// namesNoInstance reports whether every value of an `instance` filter is
// empty. One empty value beside an id is no filter of its own: Render reads
// `instance=&instance=<id>` as the id alone, as resolveInstanceSelectors
// does.
func namesNoInstance(values []string) bool {
	return len(values) > 0 && !slices.ContainsFunc(values, func(v string) bool { return v != "" })
}

// projectLogInstance is the public id of a line streamed on its own: the
// pod's 5-character id (w4/m736).
func projectLogInstance(resourceID, podName string) string {
	if resourceID == "" || podName == "" {
		return podName
	}
	return ids.ServiceInstanceID(resourceID, podName)
}

func candidatesFromPods(pods []corev1.Pod) []ids.InstanceCandidate {
	out := make([]ids.InstanceCandidate, 0, len(pods))
	for i := range pods {
		out = append(out, ids.InstanceCandidate{Name: pods[i].Name, UID: string(pods[i].UID)})
	}
	return out
}

// translateInstanceFilter rewrites public instance ids (and legacy raw-name /
// UID-derived selectors) into the internal pod names Loki and the live tail
// match on. Candidates are the authorized live pods plus, when the store is
// wired, historical pod names from label discovery — never a cross-resource
// enumeration. A build line names no instance (scopeToBuildLines), so no
// build pod or deploy is a candidate (which w32/105 made a deploy's id).
func (s *Service) translateInstanceFilter(ctx context.Context, resourceID, namespace string, q *LogQuery, live []ids.InstanceCandidate) {
	if len(q.Instance) == 0 {
		return
	}
	if namesNoInstance(q.Instance) && !q.negates(LabelInstance) {
		q.Instance = []string{noInstance}
		return
	}
	cands := append([]ids.InstanceCandidate(nil), live...)
	seen := make(map[string]struct{}, len(cands))
	for _, c := range cands {
		seen[c.Name] = struct{}{}
	}
	addCand := func(name string) {
		if name == "" {
			return
		}
		if _, ok := seen[name]; ok {
			return
		}
		seen[name] = struct{}{}
		cands = append(cands, ids.InstanceCandidate{Name: name})
	}
	if s.LabelValues != nil {
		disc := *q
		disc.Instance = nil
		// One discovery per store read beside build lines, which name no
		// instance (scopeToBuildLines): a build type beside others is two
		// (storeReads).
		for _, part := range disc.normalized().storeReads() {
			if part.includesBuild() {
				continue
			}
			vals, err := s.LabelValues(ctx, namespace, LabelInstance, part)
			if err != nil {
				continue
			}
			for _, name := range vals {
				addCand(name)
			}
		}
	}
	resolved := resolveInstanceSelectors(q.Instance, resourceID, cands)
	if len(resolved) == 0 {
		// A negated set that resolves to none excludes noSuchInstance, which
		// is nothing: a project view's instance of one resource leaves
		// another resource's lines (w3/m523).
		q.Instance = []string{noSuchInstance}
		return
	}
	q.Instance = resolved
}

// setLogResource tags a page of lines with resource and names their instances
// together, so two pods of the page whose 5-character ids collide stay apart
// (w4/m736).
func setLogResource(entries []LogEntry, resource string) []LogEntry {
	pods := make([]string, 0, len(entries))
	for i := range entries {
		if !isPlatformLine(entries[i]) {
			pods = append(pods, entries[i].Labels[LabelInstance])
		}
	}
	named := ids.ServiceInstanceIDs(resource, pods)
	for i := range entries {
		tagLogEntry(&entries[i], resource, func(pod string) string {
			if resource == "" {
				return pod
			}
			return named[pod]
		})
	}
	return entries
}

func setLogEntryResource(entry *LogEntry, resource string) {
	tagLogEntry(entry, resource, func(pod string) string { return projectLogInstance(resource, pod) })
}

// tagLogEntry stamps entry with resource and its instance's public id, which
// name gives for the line's pod. A build line, and a line of a resource whose
// lines name no instance (namesNoInstances), carries none: Render's build
// line names its build alone (w6/m1163). A pre-deploy line carries none
// either: the store keeps its copy as a build line, and a deploy's page and
// its downloaded log, which read both copies, know them for one line by the
// one id logID gives them (w3-routine/287). A build pod's name has named its
// build by then (buildIndex.label). A platform line's instance, a restart
// line's, is the instance's public id already (isPlatformLine).
func tagLogEntry(entry *LogEntry, resource string, name func(pod string) string) {
	if entry.Labels == nil {
		entry.Labels = map[string]string{}
	}
	entry.Labels["service"] = resource
	logType := entry.Labels[LabelType]
	if namesNoInstances(resource) || logType == LogTypeBuild || logType == LogTypePreDeploy {
		delete(entry.Labels, LabelInstance)
		return
	}
	if pod := entry.Labels[LabelInstance]; pod != "" && !isPlatformLine(*entry) {
		entry.Labels[LabelInstance] = name(pod)
	}
}

// collectPodLogs reads up to tail lines from every replica of an App the query's
// `instance` filter admits, tagged and timestamp-sorted. Shared by Logs (MCP) and
// QueryLogs (REST/GraphQL).
func (s *Service) collectPodLogs(ctx context.Context, namespace string, q LogQuery, tail int64) ([]LogEntry, error) {
	pods, err := s.appPodNames(ctx, namespace, q)
	if err != nil {
		return nil, err
	}
	var out []LogEntry
	for _, pod := range pods {
		entries, err := s.readPodLogs(ctx, namespace, q.App, pod, tail)
		if err != nil {
			return nil, err
		}
		out = append(out, entries...)
	}
	sort.SliceStable(out, func(i, j int) bool { return core.TimestampLess(out[i].Timestamp, out[j].Timestamp) })
	return q.filter(out), nil
}

// datastore names everything the managed Postgres and Key Value pod-log reads
// do differently: which instance, which container carries the process log, and
// which type label the entries are stamped with.

// collectDatastorePodLogs reads one managed datastore's logs from its pods.
// namespace is the datastore CR's own namespace (ADR043 D8) — reading from the
// shared one instead returns no error and no logs, which is how the App-side
// version of this bug stayed invisible.
func (s *Service) collectDatastorePodLogs(ctx context.Context, q LogQuery, pods []corev1.Pod, ds tailTarget) ([]LogEntry, error) {
	var out []LogEntry
	for i := range pods {
		if !q.keepPod(pods[i].Name) {
			continue
		}
		entries, err := s.readContainerLogs(ctx, ds.namespace, ds.name, pods[i].Name, ds.container, ds.logType, q.Limit)
		if err != nil {
			return nil, err
		}
		out = append(out, entries...)
	}
	sort.SliceStable(out, func(i, j int) bool { return core.TimestampLess(out[i].Timestamp, out[j].Timestamp) })
	return out, nil
}

// appPodNames lists the App's replica names the query's `instance` filter admits
// — the pod-log path's honoring of that filter (a pod name is a pod name, so this
// one structured filter needs no store).
func (s *Service) appPodNames(ctx context.Context, namespace string, q LogQuery) ([]string, error) {
	pods, err := s.ownPods(ctx, namespace, q)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(pods))
	for i := range pods {
		if q.keepPod(pods[i].Name) {
			out = append(out, pods[i].Name)
		}
	}
	return out, nil
}

// readPodLogs is the store-less history read of one App pod. It keeps the
// shipper's per-instance line cap (linecap.go), so a deployment without Loki
// never shows more of a flood than one with it stores. A read of the last
// tail lines asks for capWarmUpLines more (w8/341). When the kubelet sends
// them all, more log lies before them, so they only count: they fill the
// window as a re-seed would, with the last lines written before the ones
// shown. That is the fullest the shipper's window can be, so during a flood
// this read can show fewer lines than the store holds, until its lines pass a
// boundary. A shorter answer is the container's whole log, whose window
// starts at its first line, as the shipper's did, so every line it holds
// counts and shows.
func (s *Service) readPodLogs(ctx context.Context, namespace, service, pod string, tail int64) ([]LogEntry, error) {
	read := tail
	if tail > 0 {
		read += capWarmUpLines
	}
	entries, err := s.readContainerLogs(ctx, namespace, service, pod, core.AppContainer, LogTypeApp, read)
	warm := 0
	if tail > 0 && len(entries) >= int(read) {
		warm = len(entries) - int(tail)
	}
	capped := newLineCap()
	for _, e := range entries[:warm] {
		capped.admit(e)
	}
	return slices.DeleteFunc(entries[warm:], func(e LogEntry) bool { return !capped.admit(e) }), err
}

// readContainerLogs reads up to tail lines from one pod's container, tagged with
// service+pod and labelled with that container and logType. Generalizes
// readPodLogs so the pre-deploy and datastore paths read their containers with
// the same parsing and say what they are.
func (s *Service) readContainerLogs(ctx context.Context, namespace, service, pod, container, logType string, tail int64) ([]LogEntry, error) {
	rc, err := s.PodLogs(ctx, namespace, pod, container, tail)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()

	parse := func(line string) (LogEntry, bool) {
		return parseContainerLogLine(service, pod, container, logType, line), true
	}
	if isDatastoreLog(logType) {
		parse = func(line string) (LogEntry, bool) { return datastoreLogEntry(service, pod, container, logType, line) }
	}
	var entries []LogEntry
	sc := bufio.NewScanner(rc)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024) // allow long lines
	for sc.Scan() {
		if entry, keep := parse(sc.Text()); keep {
			entries = append(entries, entry)
		}
	}
	return entries, sc.Err()
}

func isDatastoreLog(logType string) bool {
	return logType == datastorelogs.KindPostgres || logType == datastorelogs.KindKeyValue
}

// datastoreLogEntry parses one datastore container line by the rule its own
// fallback reader applies: the kubelet's answers and CNPG's chatter are
// dropped, and a Postgres record is unwrapped, as the shipper does for history
// (w8/030), with its level — or a Valkey line's (w5/m139) — as a label.
func datastoreLogEntry(service, pod, container, kind, line string) (LogEntry, bool) {
	ts, msg, level, keep := datastorelogs.ParseLine(kind, line)
	if !keep {
		return LogEntry{}, false
	}
	entry := newLogEntry(service, pod, container, datastorelogs.TypeLabel(kind), ts, msg)
	if level != "" {
		entry.Labels[LabelLevel] = level
	}
	return entry, true
}

// collectPreDeployLogs reads the pre-deploy step's Job-pod logs (w1/m33) for an
// App, oldest-first and capped at q.Limit, applying the same text/time/level filters
// the app pod-log path does. appNS is the App CR's own namespace — the Job is
// co-located with the App (ADR043 D8), so its pods live there, NOT in the build
// namespace. Live-only: a Job pod that has been TTL-reaped is simply gone (an
// empty read), never an error — the same ephemerality as build logs. Requires
// PodLogs to be wired (ErrLogsUnavailable otherwise).
func (s *Service) collectPreDeployLogs(ctx context.Context, appNS, resource string, q LogQuery) ([]LogEntry, error) {
	if s.PodLogs == nil {
		return nil, core.ErrLogsUnavailable
	}
	if err := q.compileLevelFilter(); err != nil {
		return nil, err
	}
	pods, err := s.PreDeployPods(ctx, q.App, appNS)
	if err != nil {
		return nil, err
	}
	if len(q.Instance) > 0 {
		// This source reads only extant migration pods, so historical App
		// instance discovery cannot supply its candidates.
		q.Instance = resolveInstanceSelectors(q.Instance, resource, candidatesFromPods(pods))
		if len(q.Instance) == 0 && !q.negates(LabelInstance) {
			return nil, nil
		}
	}
	var out []LogEntry
	for i := range pods {
		pod := pods[i].Name
		if !q.keepPod(pod) {
			continue
		}
		entries, err := s.readContainerLogs(ctx, appNS, q.App, pod, core.PreDeployContainer, LogTypePreDeploy, q.Limit)
		if err != nil {
			// A reaped pod (or a container that never produced logs) drops out of
			// the read rather than failing the whole query.
			continue
		}
		out = append(out, entries...)
	}
	sort.SliceStable(out, func(i, j int) bool { return core.TimestampLess(out[i].Timestamp, out[j].Timestamp) })
	return q.capToLimit(q.filter(out)), nil
}

// streamContainerLogs follows one container's log from since onto ch. warming
// says the follow opens at the line cap's replay point, before the tail's own
// bound (followPods), so its first line can be older than anything the tail
// shows.
func (s *Service) streamContainerLogs(ctx context.Context, namespace, service, pod, container, logType string, since time.Time, warming bool, ch chan<- LogEntry, opened *atomic.Bool) {
	rc, err := s.PodLogsFollow(ctx, namespace, pod, container, since)
	if err != nil {
		return
	}
	defer func() { _ = rc.Close() }()
	if opened != nil {
		opened.Store(true)
	}

	send := func(entry LogEntry) bool {
		select {
		case <-ctx.Done():
			return false
		case ch <- entry:
			return true
		}
	}
	// A follow starts at its since second, and the kubelet stamps nothing on
	// the rest of a split line whose first chunk it skipped as older. So an
	// unstamped first line is held: the kubelet's own answer when the stream
	// ends there, the tenant's text when more output follows. A warming
	// follow drops that text: its line began before the warm-up did.
	sc := bufio.NewScanner(rc)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	// A datastore follow drops what its historical read drops, the kubelet's
	// unstamped answers included, so it has no first line to hold.
	if isDatastoreLog(logType) {
		for sc.Scan() {
			if entry, keep := datastoreLogEntry(service, pod, container, logType, sc.Text()); keep && !send(entry) {
				return
			}
		}
		return
	}
	var held *string
	for first := true; sc.Scan(); first = false {
		line := sc.Text()
		entry := parseContainerLogLine(service, pod, container, logType, line)
		if first && entry.Timestamp == "" {
			held = &line
			continue
		}
		if held != nil {
			if !warming && !send(tenantLogEntry(service, pod, container, logType, "", *held)) {
				return
			}
			held = nil
		}
		if !send(entry) {
			return
		}
	}
	if held != nil {
		send(parseContainerLogLine(service, pod, container, logType, *held))
	}
}

// maxLogMessageBytes caps one log record's message (round-5 finding 17). The
// stream/query scanners accept lines up to ~1 MiB; a tenant workload emitting
// repeated near-limit lines otherwise flows unbounded into every viewer (the
// dashboard/mobile clients cap by record COUNT, not bytes). 64 KiB is generous
// (containerd already splits raw lines at 16 KiB) and bounds every downstream
// consumer at the source. Truncation trims to a valid-UTF-8 boundary so the
// marker never rides a split rune.
const maxLogMessageBytes = 64 * 1024

// logsGoneMessage is the platform line that stands in for the kubelet's own
// answer: the untimestamped body, naming the internal containerd id or the
// /var/log/pods path, it returns once a container's log file no longer exists
// because the container was evicted or collected (w8/025, w8/050).
const logsGoneMessage = "==> logs for this instance are no longer available: its container was removed"

func parseContainerLogLine(service, pod, container, logType, line string) LogEntry {
	ts, msg, stamped := core.SplitPodLogLine(line)
	// Every line a container wrote carries the Timestamps:true prefix, so a
	// line without one is the kubelet's own answer, never the tenant's output.
	// It is re-typed as a platform line and never shows the containerd id or
	// the node's paths (w8/025). The rule is the line's source, not its words
	// (w5/m122): the shipper reads containers' files, which hold only what
	// they wrote.
	if !stamped {
		return newLogEntry(service, pod, progressContainer, logType, ts, logsGoneMessage)
	}
	return tenantLogEntry(service, pod, container, logType, ts, msg)
}

// tenantLogEntry is a line a container wrote. An App line carries the level
// the shipper would store for it (appLineLevel), and a build or pre-deploy
// line its buildLevel, so a tail's line has the labels the same line has in
// history, and a tail's level filter selects what history's does (w8/m147).
func tenantLogEntry(service, pod, container, logType, ts, msg string) LogEntry {
	entry := newLogEntry(service, pod, container, logType, ts, msg)
	switch logType {
	case LogTypeApp:
		entry.Labels[LabelLevel] = appLineLevel(msg)
	case LogTypeBuild, LogTypePreDeploy:
		entry.Labels[LabelLevel] = buildLevel(entry.Message)
	}
	return entry
}

// capLogMessage applies maxLogMessageBytes. Every reader — live pod stream,
// fallback, and durable history — returns messages through it, so one emitted
// record has one message shape (and one dashboard key) on either path (w4/256).
func capLogMessage(msg string) string {
	if len(msg) <= maxLogMessageBytes {
		return msg
	}
	return strings.ToValidUTF8(msg[:maxLogMessageBytes], "") + logTruncationMarker
}

// logTruncationMarker ends a message capLogMessage cut. A text search matches
// it like any other text, so the Loki prefilter must not drop a line a term
// could match only there (lokiTextPrefilter).
const logTruncationMarker = " …[truncated]"

// newLogEntry is one container record, its message capped at
// maxLogMessageBytes.
func newLogEntry(service, pod, container, logType, ts, msg string) LogEntry {
	return LogEntry{
		Timestamp: ts,
		Message:   capLogMessage(msg),
		Labels: map[string]string{
			"service":   service,
			"instance":  pod,
			"container": container,
			LabelType:   logType,
		},
	}
}
