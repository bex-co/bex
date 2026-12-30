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

package agentsessions

import (
	"encoding/json"
	"slices"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/bex-co/bex/lego/backend/internal/sandbox"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// CompletionMetrics contains only bounded platform-controlled labels. Session,
// workspace, sandbox, repository, and error strings never become labels.
type CompletionMetrics struct {
	statusReads  *prometheus.CounterVec
	convergences *prometheus.CounterVec
	// turnOutcomes counts successful terminal CASes by bounded outcome
	// (w5/m88). Includes never-running failures that must not fabricate a
	// running-duration sample.
	turnOutcomes *prometheus.CounterVec
	// turnDuration is the wall-clock a turn spent in its running phase before
	// terminalization (w5/m81, corrected w5/m88), labelled by terminal outcome.
	// Anchored on agent_session_turns.started_at (set at bind), not
	// agent_sessions.updated_at — pin/archive must not shorten the sample. A
	// turn that never reached running (started_at NULL) does not emit a
	// running-duration sample.
	turnDuration *prometheus.HistogramVec
	// provisionLatency is the wall-clock to stand a session's sandbox up: the
	// CreateAgentSessionSandbox call, which blocks until the pod is Running with an
	// IP (or fails), labelled running/failed (w5/m81 t002). It is the "accept fast,
	// provision async" (ADR047) gap the user waits through before the agent boots;
	// agent boot itself measured <1s on dev-5, so this closely tracks time-to-first
	// -model-call for a turn-1 session (ADR047 records that approximation).
	provisionLatency *prometheus.HistogramVec
	// retentions counts the saves of a stopped turn's disk by bounded result
	// (ADR047 D12, w22/m413).
	retentions *prometheus.CounterVec
	// sandboxWaiting is how many of this replica's dispatches wait for room
	// on the sandbox pool now, and sandboxWait how long each wait lasted, by
	// how it ended (ADR047 § w10/m497). Only a full pool waits, so the cause
	// label is always pool_full; it names what the sessions wait on.
	sandboxWaiting *prometheus.GaugeVec
	sandboxWait    *prometheus.HistogramVec
	// createRepeats counts the creates a dispatch sent again because the
	// sandbox runtime did not serve the last one (w3/m405). The dispatch's
	// provisionLatency sample still covers all of its creates, once.
	createRepeats prometheus.Counter
	// bootSeconds is how long each phase of a sandbox's boot took, from the
	// driver starting to the agent being handed its prompt, as the driver
	// reported it with the turn the sandbox was started for (w22/m1172),
	// by where its checkout came from (ADR111 D12).
	bootSeconds *prometheus.HistogramVec
}

// bootPhases are the phases of a sandbox's boot, in order (the driver's
// boot.ts). The status file is the sandbox's own word: any other phase it
// names is refused, so the label stays bounded.
var bootPhases = []string{"clone", "checkout", "setup", "first_model_request"}

// bootSources are where a boot's checkout came from (the driver's boot.ts):
// a clone, a snapshot build's image, a disk already holding it, or no
// repository. A report naming none of them, as a driver from before
// w22/m1216 sends, counts as unknown, so the label stays bounded.
var bootSources = []string{"clone", "snapshot", "disk", "none", bootSourceUnknown}

const bootSourceUnknown = "unknown"

// maxBootPhaseSeconds bounds a believed phase: no phase outlasts the
// sandbox's 24 h lifetime.
const maxBootPhaseSeconds = 24 * 60 * 60

// waitOutcome is how a dispatch's wait for a sandbox machine ended.
type waitOutcome string

const (
	// waitOutcomeStarted is a wait that ended with the sandbox placed.
	waitOutcomeStarted waitOutcome = "started"
	// waitOutcomeGaveUp is a wait that reached its bound.
	waitOutcomeGaveUp waitOutcome = "gave_up"
	// waitOutcomeEnded is a wait the session left (a cancel, an archive) or
	// that ended in another start failure.
	waitOutcomeEnded waitOutcome = "ended"
)

// retentionResult is the bounded result label of a stopped turn's save.
type retentionResult string

const (
	retentionKept        retentionResult = "kept"
	retentionFailed      retentionResult = "failed"
	retentionStorageFull retentionResult = "storage_limit"
	// retentionHeld is a save that gave up and left the disk in its sandbox,
	// where the next save finds it.
	retentionHeld retentionResult = "held"
	// retentionSuperseded is a save whose retention was released while it
	// ran: a cancel, an archive, a delete or a turn that started fresh.
	retentionSuperseded retentionResult = "superseded"
)

// provisionOutcome is the bounded outcome label on the provisioning histogram.
type provisionOutcome string

const (
	provisionRunning provisionOutcome = "running"
	provisionFailed  provisionOutcome = "failed"
	// provisionWaiting is a create that ended because the pool had no room,
	// after which the dispatch waits and creates again (ADR047 § w10/m497).
	provisionWaiting provisionOutcome = "waiting"
)

// provisionOutcomes is every provisionOutcome, so each series exists from
// the start.
var provisionOutcomes = []provisionOutcome{provisionRunning, provisionFailed, provisionWaiting}

// turnOutcome is the bounded terminal-outcome label on turn metrics. It never
// carries a session id, reason, or any tenant string.
type turnOutcome string

const (
	turnOutcomeCompleted          turnOutcome = "completed"
	turnOutcomeInterrupted        turnOutcome = "interrupted"
	turnOutcomeFailed             turnOutcome = "failed"
	turnOutcomeLost               turnOutcome = "lost"
	turnOutcomeCanceled           turnOutcome = "canceled"
	turnOutcomeVendorAuthRejected turnOutcome = "vendor_auth_rejected"
	turnOutcomeDispatchFailed     turnOutcome = "dispatch_failed"
)

type statusReadOutcome string

const (
	statusReadOK             statusReadOutcome = "ok"
	statusReadTerminal       statusReadOutcome = "terminal"
	statusReadTransientError statusReadOutcome = "transient_error"
	// statusReadError is a failed read that is neither transient nor a gone
	// sandbox (the platform cannot read sandboxes at all); it does not count
	// toward the retry window. AgentSessionStatusReadsFailing alerts on it.
	statusReadError statusReadOutcome = "error"
)

type terminalConvergenceReason string

const (
	convergenceTargetTerminated  terminalConvergenceReason = "target_terminated"
	convergenceStatusUnavailable terminalConvergenceReason = "status_unavailable"
	// convergenceStatusDeadline is a turn past pastStatusDeadline whose
	// status still could not be read, and convergenceTurnOverdue one whose
	// status could, and named no end.
	convergenceStatusDeadline terminalConvergenceReason = "status_deadline"
	convergenceTurnOverdue    terminalConvergenceReason = "turn_overdue"
)

func NewCompletionMetrics(reg prometheus.Registerer) *CompletionMetrics {
	m := &CompletionMetrics{
		statusReads: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "bex_agent_session_status_reads_total",
			Help: "Agent-session Completer status reads by bounded outcome.",
		}, []string{"outcome"}),
		convergences: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "bex_agent_session_terminal_convergences_total",
			Help: "Agent sessions terminalized by the lifecycle backstop.",
		}, []string{"reason"}),
		turnOutcomes: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "bex_agent_session_turn_outcomes_total",
			Help: "Agent-session turns terminalized by bounded outcome (successful CAS only).",
		}, []string{"outcome"}),
		turnDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: "bex_agent_session_turn_duration_seconds",
			Help: "Agent-session turn running wall-clock (started_at → terminal CAS) by outcome; omitted when the turn never reached running.",
			// Sub-second through ~30m: brackets a fast happy-path turn, a normal
			// coding turn, and a hung turn approaching the BEX_AGENT_TURN_TIMEOUT bound.
			Buckets: []float64{1, 5, 15, 30, 60, 120, 300, 600, 1200, 1800, 3600},
		}, []string{"outcome"}),
		provisionLatency: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: "bex_agent_session_provision_seconds",
			Help: "Agent-session sandbox provisioning wall-clock (create → Running) by outcome.",
			// Warm 3–10s; a cold image pull is ~23s (ADR059); the platform pod-ready
			// wait is ~300s, so the tail bracket captures a stuck provision.
			Buckets: []float64{1, 2, 5, 10, 20, 30, 60, 120, 300},
		}, []string{"outcome"}),
		retentions: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "bex_agent_session_retentions_total",
			Help: "Saves of a stopped agent turn's disk as a retained image, by bounded result.",
		}, []string{"result"}),
		sandboxWaiting: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "bex_agent_session_sandbox_waiting",
			Help: "Agent-session dispatches on this replica waiting for room on the sandbox pool now, by cause; sum across replicas.",
		}, []string{"cause"}),
		sandboxWait: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: "bex_agent_session_sandbox_wait_seconds",
			Help: "How long an agent-session dispatch waited for room on the sandbox pool, by how the wait ended (started, gave_up, ended).",
			// One create's 300 s wait through the hour bound.
			Buckets: []float64{30, 60, 120, 300, 600, 900, 1200, 1800, 2700, 3600},
		}, []string{"outcome"}),
		createRepeats: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "bex_agent_session_sandbox_create_repeats_total",
			Help: "Agent-session sandbox creates sent again because the sandbox runtime did not serve the previous one.",
		}),
		bootSeconds: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: "bex_agent_session_boot_seconds",
			Help: "Agent-session sandbox boot by phase, as its driver reported it with the turn the sandbox was started for: clone (the driver starting, then the first clone), checkout, setup (Python, attachments, skills and the repository's setup steps) and first_model_request (the agent starting, until it is handed its prompt). Each phase runs from the end of the one before, so a phase that did not happen has no sample and its time is in the next one's: checkout includes the driver starting when the checkout was already there. source is where the checkout came from: clone, snapshot (a repository snapshot build's image), disk (a stopped turn's disk), none (no repository) or unknown.",
			// From a checkout or an agent start (about 1 s) through a large
			// repository's full clone (about 60 s) to a slow setup step.
			Buckets: []float64{1, 2, 5, 10, 15, 20, 30, 45, 60, 90, 120, 180, 300},
		}, []string{"phase", "source"}),
	}
	reg.MustRegister(m.statusReads, m.convergences, m.turnOutcomes, m.turnDuration, m.provisionLatency, m.retentions, m.sandboxWaiting, m.sandboxWait, m.createRepeats, m.bootSeconds)
	// Every phase's and outcome's series exists from the start, so the first
	// sample a new bex-api pod takes is counted by increase() too: a series
	// born holding one sample has no earlier value to increase from. On a
	// new pod that first provision is the cold one after a deploy (w22/m1173).
	for _, phase := range bootPhases {
		for _, source := range bootSources {
			m.bootSeconds.WithLabelValues(phase, source)
		}
	}
	for _, outcome := range provisionOutcomes {
		m.provisionLatency.WithLabelValues(string(outcome))
	}
	return m
}

// observeBoot records the phases of a sandbox's boot from its driver's
// report: each known phase with a believable time once, under the source the
// report names, and nothing else.
// Called once per settled turn, after its terminal CAS; a turn the sandbox
// was not started for reports none.
func (m *CompletionMetrics) observeBoot(raw json.RawMessage) {
	if m == nil || len(raw) == 0 {
		return
	}
	var reported map[string]any
	if err := json.Unmarshal(raw, &reported); err != nil {
		return
	}
	source, _ := reported["source"].(string)
	if !slices.Contains(bootSources, source) {
		source = bootSourceUnknown
	}
	for _, phase := range bootPhases {
		seconds, ok := reported[phase].(float64)
		if ok && seconds >= 0 && seconds <= maxBootPhaseSeconds {
			m.bootSeconds.WithLabelValues(phase, source).Observe(seconds)
		}
	}
}

// waitBegan and waitOver count a dispatch into and out of the sessions
// waiting for a sandbox machine.
func (m *CompletionMetrics) waitBegan() {
	if m != nil {
		m.sandboxWaiting.WithLabelValues(string(sandbox.StartCausePoolFull)).Inc()
	}
}

func (m *CompletionMetrics) waitOver() {
	if m != nil {
		m.sandboxWaiting.WithLabelValues(string(sandbox.StartCausePoolFull)).Dec()
	}
}

// createRepeated counts one repeated create.
func (m *CompletionMetrics) createRepeated() {
	if m != nil {
		m.createRepeats.Inc()
	}
}

// observeWait records how long a wait for a sandbox machine lasted.
func (m *CompletionMetrics) observeWait(outcome waitOutcome, d time.Duration) {
	if m != nil {
		m.sandboxWait.WithLabelValues(string(outcome)).Observe(d.Seconds())
	}
}

// observeProvision records how long a session's sandbox took to reach Running
// (or to fail), under its outcome label. A non-positive duration is dropped.
func (m *CompletionMetrics) observeProvision(outcome provisionOutcome, d time.Duration) {
	if m != nil && d > 0 {
		m.provisionLatency.WithLabelValues(string(outcome)).Observe(d.Seconds())
	}
}

// observeTerminalTurn records a successful terminal CAS: always the outcome
// counter, and a running-duration sample only when started_at was set. Callers
// must invoke this only when the store reported the CAS won (err == nil).
func (m *CompletionMetrics) observeTerminalTurn(outcome turnOutcome, fact store.TerminalTurnFact) {
	if m == nil {
		return
	}
	m.turnOutcomes.WithLabelValues(string(outcome)).Inc()
	if fact.StartedAt == nil {
		return
	}
	d := fact.TerminalAt.Sub(*fact.StartedAt)
	if d > 0 {
		m.turnDuration.WithLabelValues(string(outcome)).Observe(d.Seconds())
	}
}

// ObserveVendorAuthRejected records a successful model-auth terminal CAS from
// the :8091 auth-failure verb (w5/m88). Exported so main can wire ModelAuthFailer
// without importing agentsessions' unexported outcome constants into agentsession.
func (m *CompletionMetrics) ObserveVendorAuthRejected(fact store.TerminalTurnFact) {
	m.observeTerminalTurn(turnOutcomeVendorAuthRejected, fact)
}

// observeDispatchFailed records a successful AbandonAgentDispatch session
// terminalization. A zero Turn means tombstone-only (no session phase change).
func (m *CompletionMetrics) observeDispatchFailed(fact store.TerminalTurnFact) {
	if fact.Turn > 0 {
		m.observeTerminalTurn(turnOutcomeDispatchFailed, fact)
	}
}

func (m *CompletionMetrics) read(outcome statusReadOutcome) {
	if m != nil {
		m.statusReads.WithLabelValues(string(outcome)).Inc()
	}
}

func (m *CompletionMetrics) converged(reason terminalConvergenceReason) {
	if m != nil {
		m.convergences.WithLabelValues(string(reason)).Inc()
	}
}

func (m *CompletionMetrics) retention(result retentionResult) {
	if m != nil {
		m.retentions.WithLabelValues(string(result)).Inc()
	}
}
