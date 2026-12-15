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
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/sandbox"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	dto "github.com/prometheus/client_model/go"
)

// --- w5/m80 t002: turn timeout is injected, never the driver's 4h fallback ---

func TestDriverEnvInjectsTurnTimeout(t *testing.T) {
	rec := store.AgentSession{ID: "ags-x", WorkspaceID: "tea-a", Turns: 1}

	// Default: the Service injects the 30m default so an unset knob is never 4h.
	def := (&Service{}).driverEnv(AgentConfig{Agent: "claude"}, rec, store.AgentEnvironment{}, "")
	if got := def["BEX_AGENT_TURN_TIMEOUT_MS"]; got != strconv.Itoa(int((30 * time.Minute).Milliseconds())) {
		t.Fatalf("default turn timeout = %q, want 1800000ms", got)
	}

	// A configured value flows through verbatim (in ms).
	set := (&Service{TurnTimeout: 12 * time.Minute}).driverEnv(AgentConfig{Agent: "claude"}, rec, store.AgentEnvironment{}, "")
	if got := set["BEX_AGENT_TURN_TIMEOUT_MS"]; got != strconv.Itoa(int((12 * time.Minute).Milliseconds())) {
		t.Fatalf("configured turn timeout = %q, want 720000ms", got)
	}
	if want := int64(4 * 60 * 60 * 1000); set["BEX_AGENT_TURN_TIMEOUT_MS"] == strconv.FormatInt(want, 10) {
		t.Fatal("turn timeout must never be the driver's 4h fallback")
	}
}

// The idle bound and the tool-call cap are always injected, never above the
// ceiling, and the ceiling never outlives the sandbox's 24h lifetime.
func TestDriverEnvInjectsIdleBoundsUnderACappedCeiling(t *testing.T) {
	rec := store.AgentSession{ID: "ags-x", WorkspaceID: "tea-a", Turns: 1}
	ms := func(d time.Duration) string { return strconv.FormatInt(d.Milliseconds(), 10) }
	bounds := func(env map[string]string) [3]string {
		return [3]string{env["BEX_AGENT_TURN_TIMEOUT_MS"], env["BEX_AGENT_TURN_IDLE_TIMEOUT_MS"], env["BEX_AGENT_TOOL_CALL_TIMEOUT_MS"]}
	}
	for _, tc := range []struct {
		name string
		svc  *Service
		want [3]time.Duration // ceiling, idle, tool call
	}{
		{"defaults under the 30m ceiling", &Service{}, [3]time.Duration{30 * time.Minute, 30 * time.Minute, 30 * time.Minute}},
		{"defaults under a 4h ceiling", &Service{TurnTimeout: 4 * time.Hour}, [3]time.Duration{4 * time.Hour, 30 * time.Minute, 2 * time.Hour}},
		{"configured", &Service{TurnTimeout: 4 * time.Hour, TurnIdleTimeout: 20 * time.Minute, ToolCallTimeout: time.Hour}, [3]time.Duration{4 * time.Hour, 20 * time.Minute, time.Hour}},
		{"bounds above the ceiling", &Service{TurnTimeout: time.Hour, TurnIdleTimeout: 2 * time.Hour, ToolCallTimeout: 3 * time.Hour}, [3]time.Duration{time.Hour, time.Hour, time.Hour}},
		{"ceiling past the sandbox lifetime", &Service{TurnTimeout: 72 * time.Hour}, [3]time.Duration{24 * time.Hour, 30 * time.Minute, 2 * time.Hour}},
	} {
		got := bounds(tc.svc.driverEnv(AgentConfig{Agent: "claude"}, rec, store.AgentEnvironment{}, ""))
		if want := [3]string{ms(tc.want[0]), ms(tc.want[1]), ms(tc.want[2])}; got != want {
			t.Errorf("%s: ceiling/idle/tool = %v, want %v", tc.name, got, want)
		}
	}
}

// ADR090 D5: a re-dispatched steering sandbox learns the PR earlier turns
// opened; turn 1 and repo-less sessions carry none.
func TestDriverEnvNamesTheExistingPullRequest(t *testing.T) {
	svc := &Service{}
	fresh := svc.driverEnv(AgentConfig{Agent: "claude"}, store.AgentSession{ID: "ags-x", WorkspaceID: "tea-a", Repo: "acme/widgets", Branch: "bex-agent/ags-x", Turns: 1}, store.AgentEnvironment{}, "")
	if _, ok := fresh["BEX_AGENT_PR_URL"]; ok {
		t.Fatal("turn 1 must not name a pull request")
	}
	steer := svc.driverEnv(AgentConfig{Agent: "claude"}, store.AgentSession{ID: "ags-x", WorkspaceID: "tea-a", Repo: "acme/widgets", Branch: "bex-agent/ags-x", Turns: 2, PRURL: "https://github.com/acme/widgets/pull/7", PRNumber: 7}, store.AgentEnvironment{}, "")
	if steer["BEX_AGENT_PR_URL"] != "https://github.com/acme/widgets/pull/7" || steer["BEX_AGENT_PR_NUMBER"] != "7" {
		t.Fatalf("steering env = %q #%q, want the recorded PR", steer["BEX_AGENT_PR_URL"], steer["BEX_AGENT_PR_NUMBER"])
	}
	chat := svc.driverEnv(AgentConfig{Agent: "claude"}, store.AgentSession{ID: "ags-y", WorkspaceID: "tea-a", Turns: 2, PRURL: "https://github.com/acme/widgets/pull/7", PRNumber: 7, PRState: store.PRStateMerged}, store.AgentEnvironment{}, "")
	if _, ok := chat["BEX_AGENT_PR_URL"]; ok {
		t.Fatal("a repo-less session must not name a pull request")
	}
	if _, ok := chat["BEX_AGENT_PR_STATE"]; ok {
		t.Fatal("a repo-less session must not name a pull request state")
	}
}

// w10/052: the steering env carries the recorded pull request's state, so the
// overlay can say the PR verb opens a new one once it is merged or closed. A
// state bex has not read yet is left out (the driver reads it as open).
func TestDriverEnvNamesThePullRequestState(t *testing.T) {
	svc := &Service{}
	for _, state := range []string{"", store.PRStateOpen, store.PRStateMerged, store.PRStateClosed} {
		env := svc.driverEnv(AgentConfig{Agent: "claude"}, store.AgentSession{ID: "ags-x", WorkspaceID: "tea-a", Repo: "acme/widgets", Branch: "bex-agent/ags-x", Turns: 2, PRURL: "https://github.com/acme/widgets/pull/7", PRNumber: 7, PRState: state}, store.AgentEnvironment{}, "")
		got, ok := env["BEX_AGENT_PR_STATE"]
		if ok != (state != "") || got != state {
			t.Errorf("state %q: BEX_AGENT_PR_STATE = %q (set %t)", state, got, ok)
		}
		if env["BEX_AGENT_PR_NUMBER"] != "7" {
			t.Errorf("state %q: BEX_AGENT_PR_NUMBER = %q, want 7", state, env["BEX_AGENT_PR_NUMBER"])
		}
	}
	// No recorded pull request, no state.
	fresh := svc.driverEnv(AgentConfig{Agent: "claude"}, store.AgentSession{ID: "ags-x", WorkspaceID: "tea-a", Repo: "acme/widgets", Branch: "bex-agent/ags-x", Turns: 1, PRState: store.PRStateMerged}, store.AgentEnvironment{}, "")
	if _, ok := fresh["BEX_AGENT_PR_STATE"]; ok {
		t.Fatal("a session with no recorded pull request must not name a state")
	}
}

// --- w5/m80 t004: a failed session skips the completed-result idle grace ------

func TestCompleterFailedSessionSkipsIdleGrace(t *testing.T) {
	raw, _ := json.Marshal(statusReport{State: "failed", Error: "agent crashed"})
	c, st, lc, id := completerFixture(string(raw), nil)
	c.IdleTTL = 30 * time.Minute // a live grace that a COMPLETED session would defer under
	base := st.now
	c.Now = func() time.Time { return base }

	c.Reconcile(context.Background())

	if st.rows[id].Phase != PhaseFailed {
		t.Fatalf("phase = %s, want failed", st.rows[id].Phase)
	}
	// Despite the 30m grace, the failed sandbox is reclaimed at this very tick.
	if lc.canceled != 1 || st.rows[id].SandboxID != "" {
		t.Fatalf("failed sandbox not reclaimed under grace (canceled=%d sandbox=%q)", lc.canceled, st.rows[id].SandboxID)
	}
}

// An open editor SSH still pins even a FAILED session — never kill a live edit.
func TestCompleterFailedSessionPinnedByOpenSSH(t *testing.T) {
	raw, _ := json.Marshal(statusReport{State: "failed", Error: "agent crashed"})
	c, st, lc, id := completerFixture(string(raw), nil)
	c.IdleTTL = 30 * time.Minute
	base := st.now
	c.Now = func() time.Time { return base }
	st.openSSH[id] = base // an editor is connected right now

	c.Reconcile(context.Background())

	if st.rows[id].Phase != PhaseFailed {
		t.Fatalf("phase = %s, want failed", st.rows[id].Phase)
	}
	if lc.canceled != 0 || st.rows[id].SandboxID == "" {
		t.Fatalf("failed sandbox reclaimed while an editor SSH is open (canceled=%d sandbox=%q)", lc.canceled, st.rows[id].SandboxID)
	}
}

// --- w5/m81 t001/t002: lifecycle latency histograms observe on terminalize ---

func TestCompleterObservesTurnAndProvisionMetrics(t *testing.T) {
	reg := prometheus.NewRegistry()
	metrics := NewCompletionMetrics(reg)

	// A completed turn observes the turn-duration histogram under outcome=completed.
	c, st, _, id := completerFixture(succeededStatus(true), nil)
	c.Metrics = metrics
	base := st.now
	c.Now = func() time.Time { return base.Add(42 * time.Second) } // 42s after the running transition
	c.Reconcile(context.Background())
	if st.rows[id].Phase != PhaseCompleted {
		t.Fatalf("phase = %s", st.rows[id].Phase)
	}
	// One outcome=completed series now exists (a series is created on first Observe).
	if n := testutil.CollectAndCount(metrics.turnDuration); n != 1 {
		t.Fatalf("turn-duration series after completed = %d, want 1", n)
	}

	// A failed turn observes under outcome=failed — a distinct second series.
	rawFail, _ := json.Marshal(statusReport{State: "failed", Error: "boom"})
	cf, _, _, _ := completerFixture(string(rawFail), nil)
	cf.Metrics = metrics
	cf.Now = func() time.Time { return base.Add(9 * time.Second) }
	cf.Reconcile(context.Background())
	if n := testutil.CollectAndCount(metrics.turnDuration); n != 2 {
		t.Fatalf("turn-duration series after completed+failed = %d, want 2", n)
	}

	// The Service records provisioning latency on a create failure.
	synctest.Test(t, func(t *testing.T) {
		svc, _, _, lc := fixture()
		svc.Metrics = metrics
		svc.Sandbox = timedProvisionFailure{SandboxLifecycle: lc}
		if _, err := svc.Create(caller("alice"), createInput()); err != nil {
			t.Fatal(err)
		}
		for _, outcome := range []provisionOutcome{provisionRunning, provisionWaiting} {
			if n := provisionSamples(t, metrics, outcome); n != 0 {
				t.Fatalf("a create failure took %d %s provision samples, want none", n, outcome)
			}
		}
		var sample dto.Metric
		if err := metrics.provisionLatency.WithLabelValues("failed").(prometheus.Metric).Write(&sample); err != nil {
			t.Fatal(err)
		}
		if h := sample.GetHistogram(); h.GetSampleCount() != 1 || h.GetSampleSum() != 1 {
			t.Fatalf("provision latency = %v, want one 1-second sample", h)
		}
	})
}

type timedProvisionFailure struct{ SandboxLifecycle }

func (timedProvisionFailure) CreateAgentSessionSandbox(context.Context, sandbox.AgentSessionSandbox) (sandbox.Sandbox, error) {
	// Virtual time models provisioning work. An instant fake can take zero clock
	// ticks, which observeProvision deliberately excludes from the histogram.
	time.Sleep(time.Second)
	return sandbox.Sandbox{}, errors.New("pod schedule timeout")
}
