package telemetry

import (
	"errors"
	"io"
	"testing"
	"time"

	"github.com/render-oss/cli/pkg/client"
	"github.com/render-oss/cli/pkg/command"
)

// captureSend swaps the upstream sender for the duration of a test.
func captureSend(t *testing.T) *[]command.ExecutionResult {
	t.Helper()
	original := send
	sent := []command.ExecutionResult{}
	send = func(result command.ExecutionResult, _ io.Writer) {
		sent = append(sent, result)
	}
	t.Cleanup(func() { send = original })
	return &sent
}

// EmitLaunch forwards the command path it is given, so the exact equality
// below only rules out the emitter adding argv detail of its own. The privacy
// floor (nothing after the matched command names, such as prompts, paths or
// flags, reaches an event) rests on each caller passing cobra's
// c.CommandPath(), never os.Args.
func TestEmitLaunchDescribesTheLauncherNotTheProgram(t *testing.T) {
	sent := captureSend(t)
	startedAt := time.Now().Add(-250 * time.Millisecond)

	EmitLaunch("bex edit", startedAt, io.Discard)

	if len(*sent) != 1 {
		t.Fatalf("sent %d events, want exactly one", len(*sent))
	}
	got := (*sent)[0]
	if got.CommandPath != "bex edit" {
		t.Errorf("CommandPath = %q, want the matched command path", got.CommandPath)
	}
	if got.CompletionKind != command.CompletionKindSuccess {
		t.Errorf("CompletionKind = %q, want success (the launcher handed off)", got.CompletionKind)
	}
	if got.ExitCode != 0 {
		t.Errorf("ExitCode = %d, want 0", got.ExitCode)
	}
	if !got.AnalyticsEligible {
		t.Error("AnalyticsEligible = false; these paths exist because nothing else reports them")
	}
	// The process is about to be replaced, so it must not claim the right to
	// draw the one-time notice.
	if got.AnalyticsNoticeEligible {
		t.Error("AnalyticsNoticeEligible = true, want false before an exec")
	}
	if got.Duration <= 0 {
		t.Errorf("Duration = %v, want the elapsed launcher time", got.Duration)
	}
	if !got.StartedAt.Equal(startedAt) {
		t.Errorf("StartedAt = %v, want the caller's start instant %v", got.StartedAt, startedAt)
	}
}

func TestEmitVersionUsesTheVersionCompletionKind(t *testing.T) {
	sent := captureSend(t)

	EmitVersion("bex", time.Now(), io.Discard)

	if len(*sent) != 1 {
		t.Fatalf("sent %d events, want exactly one", len(*sent))
	}
	// A separable kind is what keeps version probes out of real command usage
	// on every panel.
	if got := (*sent)[0].CompletionKind; got != command.CompletionKindVersion {
		t.Errorf("CompletionKind = %q, want version", got)
	}
}

// TestSendChecksConsentBeforeBuildingAClient guards a real cost, not a style
// preference. Upstream's client constructor reads the CLI config and, when a
// stored token is near expiry, performs a synchronous OAuth refresh with a
// five-second timeout. Both callers of send run where that is unaffordable —
// immediately before the process is replaced by the launched program, and on
// `--version` — so an opted-out user must not reach it at all.
func TestSendChecksConsentBeforeBuildingAClient(t *testing.T) {
	originalConsent, originalGate, originalClient := consentGranted, gateOpen, newAPIClient
	t.Cleanup(func() { consentGranted, gateOpen, newAPIClient = originalConsent, originalGate, originalClient })
	gateOpen = func() bool { return true }

	built := 0
	newAPIClient = func() (*client.ClientWithResponses, error) {
		built++
		return nil, errors.New("client construction must not be reached")
	}

	consentGranted = func() bool { return false }
	send(command.ExecutionResult{CommandPath: "bex edit"}, io.Discard)
	if built != 0 {
		t.Fatalf("built %d clients while opted out, want 0", built)
	}

	consentGranted = func() bool { return true }
	send(command.ExecutionResult{CommandPath: "bex edit"}, io.Discard)
	if built != 1 {
		t.Fatalf("built %d clients while opted in, want 1", built)
	}
}

// TestSendWaitsForTheDisclosureGate: a consenting user on a machine that has
// not seen the Bex notice (and is not CI) reports nothing, and pays no client
// construction for it (ADR113 D5).
func TestSendWaitsForTheDisclosureGate(t *testing.T) {
	originalConsent, originalGate, originalClient := consentGranted, gateOpen, newAPIClient
	t.Cleanup(func() { consentGranted, gateOpen, newAPIClient = originalConsent, originalGate, originalClient })

	built := 0
	newAPIClient = func() (*client.ClientWithResponses, error) {
		built++
		return nil, errors.New("stop before sending")
	}
	consentGranted = func() bool { return true }

	gateOpen = func() bool { return false }
	send(command.ExecutionResult{CommandPath: "bex edit"}, io.Discard)
	if built != 0 {
		t.Fatalf("built %d clients before the notice was shown, want 0", built)
	}

	gateOpen = func() bool { return true }
	send(command.ExecutionResult{CommandPath: "bex edit"}, io.Discard)
	if built != 1 {
		t.Fatalf("built %d clients once the notice was shown, want 1", built)
	}
}
