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

package update

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

var (
	person  = Conditions{Interactive: true}
	agent   = Conditions{Agent: true}
	selfRun = func() Install { return Install{Command: "bex upgrade"} }
	brew    = func() Install { return Install{Command: "brew upgrade bex", Homebrew: true} }
)

// noticeFixture is a checker against a releases server whose newest bex-cli
// release, v1.5.2, was published at published, with a clock the test moves.
type noticeFixture struct {
	checker  *Checker
	requests *atomic.Int32
	now      time.Time
}

func newNoticeFixture(t *testing.T, published time.Time) *noticeFixture {
	t.Helper()
	f := &noticeFixture{requests: &atomic.Int32{}, now: time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.requests.Add(1)
		_, _ = fmt.Fprintf(w, `[
			{"tag_name": "bex-cli/v1.5.2", "html_url": "https://example.test/r/1.5.2", "published_at": %q},
			{"tag_name": "bex-cli/v1.4.0", "html_url": "https://example.test/r/1.4.0", "published_at": "2026-01-01T00:00:00Z"}
		]`, published.Format(time.RFC3339))
	}))
	t.Cleanup(server.Close)
	f.checker = &Checker{
		APIBase:   server.URL,
		Repo:      "bex-co/bex",
		CachePath: filepath.Join(t.TempDir(), "cache.json"),
		Now:       func() time.Time { return f.now },
	}
	return f
}

func (f *noticeFixture) saved(t *testing.T) state {
	t.Helper()
	s, err := f.checker.readState()
	if err != nil {
		t.Fatalf("read state: %v", err)
	}
	return s
}

func show(c *Check) (string, bool) {
	var out bytes.Buffer
	shown := c.Show(&out)
	return out.String(), shown
}

func TestStartRunsOnlyForAPersonOrAnAgent(t *testing.T) {
	f := newNoticeFixture(t, time.Now().Add(-48*time.Hour))
	for name, conditions := range map[string]Conditions{
		"no terminal, no agent":       {},
		"a person who opted out":      {Interactive: true, Disabled: true},
		"an agent that opted out":     {Agent: true, Disabled: true},
		"a person and an agent, both": {Interactive: true, Agent: true, Disabled: true},
	} {
		if c := Start(conditions, f.checker, "1.0.0", selfRun); c != nil {
			t.Errorf("%s: Start returned a check", name)
		}
	}
	if c := Start(person, f.checker, "dev", selfRun); c != nil {
		t.Error("a dev build started a check")
	}
	if got := f.requests.Load(); got != 0 {
		t.Errorf("gated runs made %d request(s)", got)
	}
}

func TestShowTellsAPersonInThreeLinesOnceADay(t *testing.T) {
	f := newNoticeFixture(t, time.Now().Add(-48*time.Hour))

	out, shown := show(Start(person, f.checker, "1.0.0", selfRun))
	want := "\nUpdate available: v1.0.0 → v1.5.2\nTo upgrade, run: bex upgrade\nRelease notes: https://example.test/r/1.5.2\n"
	if !shown || out != want {
		t.Fatalf("notice = %q (shown %v), want %q", out, shown, want)
	}
	if got := f.saved(t).NotifiedAt; !got.Equal(f.now) {
		t.Errorf("notified_at = %v, want %v", got, f.now)
	}

	// Within the day: no check at all, so no request either.
	f.now = f.now.Add(notifyInterval - time.Minute)
	if c := Start(person, f.checker, "1.0.0", selfRun); c != nil {
		t.Error("a second notice started within a day of the first")
	}
	f.now = f.now.Add(2 * time.Minute)
	if _, shown := show(Start(person, f.checker, "1.0.0", selfRun)); !shown {
		t.Error("no notice a day after the last one")
	}
}

func TestShowTellsAnAgentInOneLine(t *testing.T) {
	f := newNoticeFixture(t, time.Now().Add(-48*time.Hour))
	// A person who runs an agent in a terminal is an agent too: one line.
	for _, conditions := range []Conditions{agent, {Interactive: true, Agent: true}} {
		f.now = f.now.Add(notifyInterval)
		out, shown := show(Start(conditions, f.checker, "1.0.0", selfRun))
		want := "Update available: v1.0.0 → v1.5.2. To upgrade, run: bex upgrade. Release notes: https://example.test/r/1.5.2\n"
		if !shown || out != want {
			t.Errorf("%+v: notice = %q (shown %v), want %q", conditions, out, shown, want)
		}
	}
}

func TestShowSaysNothingOnTheLatestRelease(t *testing.T) {
	f := newNoticeFixture(t, time.Now().Add(-48*time.Hour))
	for _, current := range []string{"1.5.2", "1.6.0"} {
		if out, shown := show(Start(person, f.checker, current, selfRun)); shown || out != "" {
			t.Errorf("v%s: printed %q", current, out)
		}
	}
	if got := f.saved(t).NotifiedAt; !got.IsZero() {
		t.Errorf("a notice nobody saw was recorded at %v", got)
	}
}

// Homebrew picks a release up only once its tap is refreshed, so a Homebrew
// install hears of a release six hours after it was published, as Render's
// does; every other install hears at once.
func TestShowWaitsSixHoursForHomebrew(t *testing.T) {
	published := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	f := newNoticeFixture(t, published)

	f.now = published.Add(homebrewGracePeriod - time.Minute)
	if out, shown := show(Start(person, f.checker, "1.0.0", brew)); shown {
		t.Fatalf("Homebrew heard of a release %s after it was published:\n%s", f.now.Sub(published), out)
	}
	if got := f.saved(t).NotifiedAt; !got.IsZero() {
		t.Errorf("the held notice was recorded at %v", got)
	}
	if _, shown := show(Start(person, f.checker, "1.0.0", selfRun)); !shown {
		t.Error("the install script's binary did not hear at once")
	}

	f.now = published.Add(homebrewGracePeriod + notifyInterval)
	out, shown := show(Start(person, f.checker, "1.0.0", brew))
	if !shown || !strings.Contains(out, "To upgrade, run: brew upgrade bex\n") {
		t.Errorf("Homebrew notice after the wait = %q (shown %v)", out, shown)
	}
}

func TestStartReusesALookupForFourHours(t *testing.T) {
	f := newNoticeFixture(t, time.Now().Add(-48*time.Hour))
	if _, shown := show(Start(person, f.checker, "1.5.2", selfRun)); shown {
		t.Fatal("no newer release, yet a notice")
	}
	if got := f.requests.Load(); got != 1 {
		t.Fatalf("requests = %d, want 1", got)
	}
	f.now = f.now.Add(checkInterval - time.Minute)
	show(Start(person, f.checker, "1.5.2", selfRun))
	if got := f.requests.Load(); got != 1 {
		t.Errorf("a lookup younger than %s was not reused (requests = %d)", checkInterval, got)
	}
	f.now = f.now.Add(2 * time.Minute)
	show(Start(person, f.checker, "1.5.2", selfRun))
	if got := f.requests.Load(); got != 2 {
		t.Errorf("an older lookup was reused (requests = %d)", got)
	}
}

// A failed lookup is recorded, keeping the release seen before, so an offline
// machine neither retries on every command nor forgets a release it knew of.
func TestAFailedLookupKeepsTheKnownRelease(t *testing.T) {
	failing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "rate limited", http.StatusForbidden)
	}))
	t.Cleanup(failing.Close)
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	c := &Checker{APIBase: failing.URL, Repo: "bex-co/bex", CachePath: filepath.Join(t.TempDir(), "cache.json"), Now: func() time.Time { return now }}
	known := Release{Version: "1.5.2", URL: "https://example.test/r/1.5.2"}
	c.writeState(state{CheckedAt: now.Add(-5 * time.Hour), Release: known})

	out, shown := show(Start(agent, c, "1.0.0", selfRun))
	if !shown || !strings.Contains(out, "v1.0.0 → v1.5.2") {
		t.Errorf("notice = %q (shown %v), want the known release", out, shown)
	}
	saved, err := c.readState()
	if err != nil {
		t.Fatal(err)
	}
	if !saved.CheckedAt.Equal(now) || saved.Release != known {
		t.Errorf("state = %+v, want the attempt recorded and the release kept", saved)
	}
}

// A quick command does not wait on GitHub: a lookup still running 300 ms after
// the command is cancelled, prints nothing and records nothing, so the next
// command asks again.
func TestShowCancelsASlowLookup(t *testing.T) {
	release := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	t.Cleanup(func() { close(release); slow.Close() })
	cache := filepath.Join(t.TempDir(), "cache.json")
	c := &Checker{APIBase: slow.URL, Repo: "bex-co/bex", CachePath: cache, Now: time.Now}

	started := time.Now()
	out, shown := show(Start(person, c, "1.0.0", selfRun))
	if waited := time.Since(started); waited > 2*time.Second {
		t.Errorf("Show waited %s for the lookup", waited)
	}
	if shown || out != "" {
		t.Errorf("printed %q", out)
	}
	if _, err := os.Stat(cache); !os.IsNotExist(err) {
		t.Errorf("a cancelled lookup was recorded (%v)", err)
	}
}

// Cancel is the run that will not show the notice (JSON or YAML output, or the
// telemetry notice printed): nothing is printed, so nothing is recorded as
// shown, and the next run may still tell.
func TestCancelRecordsNoNotice(t *testing.T) {
	f := newNoticeFixture(t, time.Now().Add(-48*time.Hour))
	c := Start(agent, f.checker, "1.0.0", selfRun)
	c.Cancel()
	if s, err := f.checker.readState(); err == nil && !s.NotifiedAt.IsZero() {
		t.Errorf("a cancelled check recorded a notice at %v", s.NotifiedAt)
	}
	if _, shown := show(Start(agent, f.checker, "1.0.0", selfRun)); !shown {
		t.Error("the run after a cancelled one did not tell")
	}
	var nilCheck *Check
	nilCheck.Cancel()
	if nilCheck.Show(&bytes.Buffer{}) {
		t.Error("a nil check showed a notice")
	}
}

// Two commands that started together tell once: the second sees the first's
// record before printing.
func TestShowDefersToANoticeAnotherCommandShowed(t *testing.T) {
	f := newNoticeFixture(t, time.Now().Add(-48*time.Hour))
	first := Start(person, f.checker, "1.0.0", selfRun)
	other := *f.checker // Separate commands share only the on-disk cache.
	second := Start(person, &other, "1.0.0", selfRun)
	if _, shown := show(first); !shown {
		t.Fatal("the first command did not tell")
	}
	if out, shown := show(second); shown {
		t.Errorf("the second command told again:\n%s", out)
	}
}

// The state file from before the notice followed Render's rules has no
// notified_at or published_at; it still reads.
func TestStateFromAnOlderBexReads(t *testing.T) {
	f := newNoticeFixture(t, time.Now().Add(-48*time.Hour))
	old, _ := json.Marshal(map[string]any{
		"checked_at": f.now.Add(-time.Hour),
		"release":    map[string]string{"version": "1.5.2", "url": "https://example.test/r/1.5.2"},
	})
	if err := os.WriteFile(f.checker.CachePath, old, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, shown := show(Start(person, f.checker, "1.0.0", selfRun)); !shown {
		t.Error("an older state file hid the notice")
	}
	if got := f.requests.Load(); got != 0 {
		t.Errorf("a fresh older state file was not reused (requests = %d)", got)
	}
}

func TestRenderStatusForTheVersionFlag(t *testing.T) {
	latest := Release{Version: "1.5.2", URL: "https://example.test/r/1.5.2"}
	cases := []struct {
		current string
		line    bool
		want    string
	}{
		{"1.5.2", false, "You are using the latest version"},
		{"1.0.0", true, "Update available: v1.0.0 → v1.5.2. To upgrade, run: bex upgrade. Release notes: https://example.test/r/1.5.2"},
		{"1.0.0", false, "Update available: v1.0.0 → v1.5.2\nTo upgrade, run: bex upgrade\nRelease notes: https://example.test/r/1.5.2"},
	}
	for _, c := range cases {
		if got := RenderStatus(nil, c.current, latest, "bex upgrade", c.line); got != c.want {
			t.Errorf("RenderStatus(%s, line=%v) = %q, want %q", c.current, c.line, got, c.want)
		}
	}
}
