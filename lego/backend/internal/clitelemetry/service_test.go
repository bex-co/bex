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

package clitelemetry

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

type fakeStore struct {
	mu     sync.Mutex
	rows   []store.CLITelemetryEvent
	retErr error
}

func (f *fakeStore) InsertCLITelemetryEvent(_ context.Context, ev store.CLITelemetryEvent) error {
	if f.retErr != nil {
		return f.retErr
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rows = append(f.rows, ev)
	return nil
}

type fakeMetrics struct {
	mu    sync.Mutex
	calls [][3]string
}

func (f *fakeMetrics) ObserveTelemetry(completionKind, outputFormat, client string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, [3]string{completionKind, outputFormat, client})
}

func newTestService() (*Service, *fakeStore) {
	st := &fakeStore{}
	return &Service{Base: &core.Base{}, Store: st}, st
}

func sampleInput() EventInput {
	tui := true
	return EventInput{
		Command:               "services list",
		DurationMs:            123,
		ExitCode:              0,
		CompletionKind:        "success",
		CLIVersion:            "2.27.0",
		OS:                    "darwin",
		Arch:                  "arm64",
		OutputFormat:          "json",
		InstallationID:        "install-1",
		LaunchedFullScreenTUI: &tui,
		IsStdoutTTY:           true,
		AgentSignals:          []string{"CLAUDECODE"},
		CISignals:             []string{"GITHUB_ACTIONS"},
		ReportedWorkspaceID:   "tea-client-claim",
		StartedAt:             "2026-09-10T04:00:00Z",
	}
}

func TestRecordPersistsAttributedRow(t *testing.T) {
	s, st := newTestService()
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-1"})

	eventID, err := s.Record(ctx, sampleInput())
	if err != nil {
		t.Fatalf("Record: %v", err)
	}
	if !strings.HasPrefix(eventID, "cte-") || !id.WellFormed(eventID) {
		t.Errorf("event id = %q, want well-formed cte- id", eventID)
	}
	if len(st.rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(st.rows))
	}
	got := st.rows[0]
	if got.ID != eventID {
		t.Errorf("row id = %q, want %q", got.ID, eventID)
	}
	if got.Subject != "user-1" {
		t.Errorf("subject = %q, want reporter identity (never the client claim)", got.Subject)
	}
	if got.ReportedWorkspaceID != "tea-client-claim" {
		t.Errorf("reported workspace = %q, want the client claim kept verbatim", got.ReportedWorkspaceID)
	}
	if got.WorkspaceID == "tea-client-claim" {
		t.Errorf("workspace = client claim %q, want server-resolved attribution", got.WorkspaceID)
	}
	if got.Command != "services list" || got.DurationMs != 123 || got.ExitCode != 0 {
		t.Errorf("core fields = %+v", got)
	}
	if got.AgentSignals != "CLAUDECODE" || got.CISignals != "GITHUB_ACTIONS" {
		t.Errorf("signals = %q/%q", got.AgentSignals, got.CISignals)
	}
	if got.StartedAt == nil || got.StartedAt.UTC().Format(time.RFC3339) != "2026-09-10T04:00:00Z" {
		t.Errorf("started_at = %v", got.StartedAt)
	}
	if got.LaunchedFullScreenTUI == nil || !*got.LaunchedFullScreenTUI {
		t.Errorf("tui flag not preserved")
	}
	if got.ReceivedAt.IsZero() {
		t.Errorf("received_at not stamped")
	}
}

func TestRecordRequiresCommand(t *testing.T) {
	s, st := newTestService()
	in := sampleInput()
	in.Command = "   "
	if _, err := s.Record(context.Background(), in); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("empty command err = %v, want ErrBadRequest", err)
	}
	if len(st.rows) != 0 {
		t.Errorf("rows = %d, want 0", len(st.rows))
	}
}

func TestRecordStoreOff503s(t *testing.T) {
	s := &Service{Base: &core.Base{}}
	if _, err := s.Record(context.Background(), sampleInput()); !errors.Is(err, core.ErrCLITelemetryUnavailable) {
		t.Errorf("store-off err = %v, want ErrCLITelemetryUnavailable", err)
	}
}

func TestRecordTruncatesHostileFields(t *testing.T) {
	s, st := newTestService()
	in := sampleInput()
	in.Command = strings.Repeat("x", maxTelemetryCommandBytes+100)
	in.CLIVersion = strings.Repeat("y", maxTelemetryFieldBytes+10)
	in.AgentSignals = []string{"A", "B", "C"}
	// Pad past the cap with filler that must not survive.
	for len(in.CISignals) < maxTelemetrySignals+5 {
		in.CISignals = append(in.CISignals, "CI_FILLER")
	}
	if _, err := s.Record(context.Background(), in); err != nil {
		t.Fatalf("Record: %v", err)
	}
	got := st.rows[0]
	if len(got.Command) != maxTelemetryCommandBytes {
		t.Errorf("command len = %d, want truncated %d", len(got.Command), maxTelemetryCommandBytes)
	}
	if len(got.CLIVersion) != maxTelemetryFieldBytes {
		t.Errorf("cli_version len = %d, want truncated %d", len(got.CLIVersion), maxTelemetryFieldBytes)
	}
	if got.AgentSignals != "A,B,C" {
		t.Errorf("agent signals = %q", got.AgentSignals)
	}
	if strings.Count(got.CISignals, ",")+1 != maxTelemetrySignals {
		t.Errorf("ci signals kept = %d entries, want %d", strings.Count(got.CISignals, ",")+1, maxTelemetrySignals)
	}
}

func TestRecordObservesStoredEventsOnce(t *testing.T) {
	s, _ := newTestService()
	fm := &fakeMetrics{}
	s.Metrics = fm
	in := sampleInput()
	in.BexVersion = "0.2.1"
	if _, err := s.Record(context.Background(), in); err != nil {
		t.Fatalf("Record: %v", err)
	}
	if len(fm.calls) != 1 {
		t.Fatalf("observe calls = %d, want 1", len(fm.calls))
	}
	if got, want := fm.calls[0], [3]string{"success", "json", ClientBex}; got != want {
		t.Errorf("labels = %q, want %q", got, want)
	}
}

// TestMetricLabelsAreClosedSets pins ADR113 D8: each label of the stored-events
// counter is one of a fixed list, whatever the body says, while the stored row
// keeps what was sent (TestRecordStoresGarbageVerbatimButCountsItClamped).
func TestMetricLabelsAreClosedSets(t *testing.T) {
	for _, tc := range []struct {
		name                 string
		in                   EventInput
		kind, format, client string
	}{
		{"every field known, bex launcher", EventInput{CompletionKind: "execution_error", OutputFormat: "yaml", BexVersion: "0.2.1"}, "execution_error", "yaml", ClientBex},
		{"render CLI without the release header", EventInput{CompletionKind: "explicit_exit", OutputFormat: "interactive"}, "explicit_exit", "interactive", ClientRenderCLI},
		{"upstream's own unknown format", EventInput{CompletionKind: "setup_error", OutputFormat: "unknown"}, "setup_error", "unknown", ClientRenderCLI},
		{"a kind a newer CLI may add", EventInput{CompletionKind: "interrupted", OutputFormat: "json"}, CompletionKindOther, "json", ClientRenderCLI},
		{"case is not normalized into a known value", EventInput{CompletionKind: "SUCCESS", OutputFormat: "JSON"}, CompletionKindOther, OutputFormatUnknown, ClientRenderCLI},
		{"blank fields", EventInput{}, CompletionKindOther, OutputFormatUnknown, ClientRenderCLI},
		{"a blank release header is no header", EventInput{CompletionKind: "help", OutputFormat: "text", BexVersion: "   "}, "help", "text", ClientRenderCLI},
		{"any release header names the launcher", EventInput{CompletionKind: "version", OutputFormat: "text", BexVersion: "not a version"}, "version", "text", ClientBex},
	} {
		t.Run(tc.name, func(t *testing.T) {
			kind, format, client := MetricLabels(tc.in)
			if kind != tc.kind || format != tc.format || client != tc.client {
				t.Errorf("MetricLabels = (%q, %q, %q), want (%q, %q, %q)", kind, format, client, tc.kind, tc.format, tc.client)
			}
		})
	}
	// Every upstream kind passes through unchanged, so the counter splits the
	// outcomes exactly as the stored rows do.
	for _, kind := range CompletionKinds {
		if got, _, _ := MetricLabels(EventInput{CompletionKind: kind}); got != kind {
			t.Errorf("known kind %q became %q", kind, got)
		}
	}
}

// TestRecordStoresGarbageVerbatimButCountsItClamped: the row is the record and
// keeps what the client sent (w5/m92's truncate-never-reject rule); only the
// counter's labels are clamped.
func TestRecordStoresGarbageVerbatimButCountsItClamped(t *testing.T) {
	s, st := newTestService()
	fm := &fakeMetrics{}
	s.Metrics = fm
	in := sampleInput()
	in.CompletionKind, in.OutputFormat, in.CLIVersion = "kind-from-the-future", "html", "2.99.0 beta"
	if _, err := s.Record(context.Background(), in); err != nil {
		t.Fatalf("Record: %v", err)
	}
	row := st.rows[0]
	if row.CompletionKind != "kind-from-the-future" || row.OutputFormat != "html" || row.CLIVersion != "2.99.0 beta" {
		t.Errorf("stored row = kind %q, format %q, version %q, want the values sent", row.CompletionKind, row.OutputFormat, row.CLIVersion)
	}
	if got, want := fm.calls[0], [3]string{CompletionKindOther, OutputFormatUnknown, ClientRenderCLI}; got != want {
		t.Errorf("labels = %q, want %q", got, want)
	}
}

func TestRecordSkipsMetricsOnRejection(t *testing.T) {
	s, _ := newTestService()
	fm := &fakeMetrics{}
	s.Metrics = fm
	in := sampleInput()
	in.Command = ""
	if _, err := s.Record(context.Background(), in); err == nil {
		t.Fatal("want validation error")
	}
	s.Store.(*fakeStore).retErr = errors.New("boom")
	if _, err := s.Record(context.Background(), sampleInput()); err == nil {
		t.Fatal("want store error")
	}
	if len(fm.calls) != 0 {
		t.Errorf("observe calls = %d, want 0 (rejections stay on the request counter)", len(fm.calls))
	}
}

func TestRecordBadTimestampDegradesToAbsent(t *testing.T) {
	s, st := newTestService()
	in := sampleInput()
	in.StartedAt = "not-a-time"
	if _, err := s.Record(context.Background(), in); err != nil {
		t.Fatalf("Record: %v", err)
	}
	if st.rows[0].StartedAt != nil {
		t.Errorf("started_at = %v, want nil for unparseable input", st.rows[0].StartedAt)
	}
}

// TestRecordRejectsNonReleaseBexVersion covers the low-cardinality guard: the
// version column feeds per-release panels, so a value that is not release-tag
// shaped is dropped whole rather than truncated into a plausible release.
func TestRecordRejectsNonReleaseBexVersion(t *testing.T) {
	for _, tc := range []struct {
		name, in, want string
	}{
		{"plain release", "0.2.1", "0.2.1"},
		{"prerelease and build metadata", "1.2.3-rc.1+build.4", "1.2.3-rc.1+build.4"},
		{"dev build", "dev", "dev"},
		{"surrounding space is trimmed", "  0.2.1  ", "0.2.1"},
		{"absent", "", ""},
		{"spaces inside", "0.2.1 evil", ""},
		{"newline injection", "0.2.1\nX-Evil: 1", ""},
		{"sql-ish punctuation", "0.2.1'; DROP TABLE--", ""},
		{"over the length bound", strings.Repeat("9", 65), ""},
		{"at the length bound", strings.Repeat("9", 64), strings.Repeat("9", 64)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, st := newTestService()
			ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-1"})
			if _, err := s.Record(ctx, EventInput{Command: "workspaces", BexVersion: tc.in}); err != nil {
				t.Fatalf("Record: %v", err)
			}
			if got := st.rows[0].BexVersion; got != tc.want {
				t.Errorf("BexVersion = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestVersionAxesAreDeliberatelyAsymmetric documents a difference that looks
// like a bug from either side. The bex release is rejected whole when it is not
// release-shaped; the upstream pin beside it is merely truncated, because
// w5/m92 shipped every body field as truncate-never-reject and tightening one
// now would drop data that is stored today. Anyone "fixing" the asymmetry is
// changing that rule, and should say so.
func TestVersionAxesAreDeliberatelyAsymmetric(t *testing.T) {
	s, st := newTestService()
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-1"})
	if _, err := s.Record(ctx, EventInput{
		Command:    "workspaces",
		CLIVersion: "2.27.0 not a version",
		BexVersion: "0.2.1 not a version",
	}); err != nil {
		t.Fatalf("Record: %v", err)
	}
	if got := st.rows[0].BexVersion; got != "" {
		t.Errorf("BexVersion = %q, want it rejected whole", got)
	}
	if got := st.rows[0].CLIVersion; got != "2.27.0 not a version" {
		t.Errorf("CLIVersion = %q, want it kept verbatim under m92's liberal-ingest rule", got)
	}
}

// w2/m1039: a value cut at its byte cap must not end mid-rune (invalid UTF-8 is
// a Postgres 22021 and a 500), and a string no store can hold is a 400.
func TestRecordKeepsStoredTextValid(t *testing.T) {
	s, st := newTestService()
	in := sampleInput()
	in.Command = strings.Repeat("x", maxTelemetryCommandBytes-1) + "€" // the rune straddles the cap
	if _, err := s.Record(context.Background(), in); err != nil {
		t.Fatalf("Record: %v", err)
	}
	if got := st.rows[0].Command; !utf8.ValidString(got) || len(got) > maxTelemetryCommandBytes {
		t.Errorf("command = %d bytes, valid=%v; want a rune-aligned cut within %d", len(got), utf8.ValidString(got), maxTelemetryCommandBytes)
	}

	for name, mutate := range map[string]func(*EventInput){
		"command":        func(in *EventInput) { in.Command = "a\x00b" },
		"os":             func(in *EventInput) { in.OS = "\xff" },
		"installationId": func(in *EventInput) { in.InstallationID = "\x00" },
		"signals":        func(in *EventInput) { in.CISignals = []string{"OK", "A\x00"} },
	} {
		in := sampleInput()
		mutate(&in)
		before := len(st.rows)
		_, err := s.Record(context.Background(), in)
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != core.InvalidTextCode || len(st.rows) != before {
			t.Errorf("%s: err = %v, rows %d -> %d; want INVALID_TEXT and nothing stored", name, err, before, len(st.rows))
		}
	}
}
