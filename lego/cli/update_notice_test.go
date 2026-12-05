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

package main_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Since v2.38.0 the imported CLI ends every command with a once-a-day "Update
// available" notice (render-oss/cli internal/updatenotice, started in
// cmd.Execute). It compares the pinned Render CLI version against
// render-oss/cli releases and tells the reader to install Render's CLI from
// render.com, so it must never print in bex, whatever the state directory
// holds: bex's own release hint (internal/update) speaks for bex. Upstream
// gives AI agents the notice as one line, terminal or not, so an agent's
// marker drives the check here without a pseudo-terminal.
func TestUpstreamUpdateNoticeNeverPrints(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/owners" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"owner":{"id":"tea-bex","name":"Bex","email":"bex@example.test","type":"team"}}]`))
	}))
	t.Cleanup(api.Close)

	// The states upstream reads from <state dir>/update-check.json: none yet, a
	// lookup younger than its four-hour reuse window (no request at all), and
	// one older than it, whose refreshed lookup fails here and keeps the cached
	// release. The newer release is what Render's own CLI records when the two
	// share a state directory (an explicit RENDER_CLI_CONFIG_DIR).
	newer := func(checked time.Time) string {
		raw, _ := json.Marshal(map[string]any{
			"latest_version": "99.0.0",
			"checked_at":     checked.UTC().Format(time.RFC3339),
			"published_at":   checked.Add(-48 * time.Hour).UTC().Format(time.RFC3339),
		})
		return string(raw)
	}
	for name, cached := range map[string]string{
		"no cache":    "",
		"fresh cache": newer(time.Now().Add(-time.Hour)),
		"stale cache": newer(time.Now().Add(-5 * time.Hour)),
	} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			state := filepath.Join(home, ".bex", "state")
			if err := os.MkdirAll(state, 0o700); err != nil {
				t.Fatal(err)
			}
			cache := filepath.Join(state, "update-check.json")
			if cached != "" {
				if err := os.WriteFile(cache, []byte(cached), 0o600); err != nil {
					t.Fatal(err)
				}
			}

			for _, args := range [][]string{{"workspaces", "-o", "text"}, {"help"}} {
				command := exec.Command(buildBex(), args...)
				command.Env = append(updateTestEnv(home),
					"BEX_HOST="+api.URL+"/v1/",
					"BEX_ACCESS_TOKEN=test-access-token",
					// No bex release hint either: this test is about upstream's.
					"BEX_NO_UPDATE_NOTIFIER=1",
					"CLAUDECODE=1")
				output, err := command.CombinedOutput()
				if err != nil {
					t.Fatalf("bex %v: %v\n%s", args, err, output)
				}
				for _, leak := range []string{"Update available", "render-oss/cli", "render.com/docs/cli", "99.0.0", "brew upgrade render"} {
					if strings.Contains(string(output), leak) {
						t.Fatalf("bex %v printed upstream's release notice (%q):\n%s", args, leak, output)
					}
				}
			}

			// Upstream's check did not run: it left the state as it found it.
			got, err := os.ReadFile(cache)
			switch {
			case cached == "" && !os.IsNotExist(err):
				t.Errorf("the release check ran and wrote %s: %s (%v)", cache, got, err)
			case cached != "" && string(got) != cached:
				t.Errorf("the release check ran and rewrote %s:\n%s\nwant it untouched:\n%s", cache, got, cached)
			}
		})
	}
}

// bexReleaseURL is the page of the newest release releasesServer lists.
const bexReleaseURL = "https://example.test/releases/bex-cli-v9.9.9"

// agentNotice is bex's release notice as an agent reads it: Render's one line,
// naming bex's release, upgrade command and release page.
const agentNotice = "Update available: v" + testBexVersion + " → v9.9.9. To upgrade, run: bex upgrade. Release notes: " + bexReleaseURL

// seedBexRelease records that a lookup checkedAgo ago found v9.9.9, published
// two days ago, as bex's newest release. Within four hours of the lookup the
// notice needs no request.
func seedBexRelease(t *testing.T, home string, checkedAgo time.Duration) {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"checked_at": time.Now().Add(-checkedAgo).UTC(),
		"release": map[string]any{
			"version":      "9.9.9",
			"url":          bexReleaseURL,
			"published_at": time.Now().Add(-48 * time.Hour).UTC(),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	path := bexUpdateState(home)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

// bexUpdateState is where bex keeps its release lookup for home.
func bexUpdateState(home string) string {
	return filepath.Join(home, ".bex", "cache", "bex-cli-update.json")
}

// noticeShownAt reads when bex last showed its release notice, zero if never.
func noticeShownAt(t *testing.T, home string) time.Time {
	t.Helper()
	var saved struct {
		NotifiedAt time.Time `json:"notified_at"`
	}
	raw, err := os.ReadFile(bexUpdateState(home))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	return saved.NotifiedAt
}

// workspacesAPI answers the workspace list `bex workspaces` prints.
func workspacesAPI(t *testing.T) string {
	t.Helper()
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/owners" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"owner":{"id":"tea-bex","name":"Bex","email":"bex@example.test","type":"team"}}]`))
	}))
	t.Cleanup(api.Close)
	return api.URL
}

// noticeEnv is the environment of a bex run against apiURL with home's state
// and releases' release list, plus extra.
func noticeEnv(home, apiURL, releases string, extra ...string) []string {
	return append(append(updateTestEnv(home),
		"BEX_HOST="+apiURL+"/v1/",
		"BEX_ACCESS_TOKEN=test-access-token",
		"BEX_UPDATE_API_URL="+releases,
	), extra...)
}

// runPiped runs bex with stdout and stderr on pipes, as an agent's tool call
// does, failing the test when bex fails.
func runPiped(t *testing.T, env []string, args ...string) (stdout, stderr string) {
	t.Helper()
	command := exec.Command(buildBex(), args...)
	command.Env = env
	var out, errOut bytes.Buffer
	command.Stdout, command.Stderr = &out, &errOut
	if err := command.Run(); err != nil {
		t.Fatalf("bex %v: %v\nstdout:\n%s\nstderr:\n%s", args, err, out.String(), errOut.String())
	}
	return out.String(), errOut.String()
}

// TestBexNoticeTellsAnAgentInOneLine: since Render CLI v2.38.0 an AI agent
// hears of a newer release in one plain line on stderr, terminal or not, at
// most once a day. bex tells it of bex's own release the same way.
func TestBexNoticeTellsAnAgentInOneLine(t *testing.T) {
	api := workspacesAPI(t)
	for _, marker := range []string{"CLAUDECODE=1", "CODEX_THREAD_ID=thread-1"} {
		t.Run(marker, func(t *testing.T) {
			var requests atomic.Int32
			releases := releasesServer(t, &requests)
			home := t.TempDir()
			seedBexRelease(t, home, time.Hour)
			env := noticeEnv(home, api, releases.URL, marker)

			stdout, stderr := runPiped(t, env, "workspaces", "-o", "text")
			if !strings.HasSuffix(stderr, "\n"+agentNotice+"\n") && stderr != agentNotice+"\n" || strings.Count(stderr, "Update available") != 1 {
				t.Errorf("stderr = %q, want it to end with the one line %q", stderr, agentNotice)
			}
			if strings.Contains(stdout, "Update available") || !strings.Contains(stdout, "tea-bex") {
				t.Errorf("stdout = %q, want the workspaces and no notice", stdout)
			}
			if noticeShownAt(t, home).IsZero() {
				t.Error("the notice was not recorded as shown")
			}

			if _, stderr := runPiped(t, env, "workspaces", "-o", "text"); strings.Contains(stderr, "Update available") {
				t.Errorf("a second notice within the day:\n%s", stderr)
			}
			if got := requests.Load(); got != 0 {
				t.Errorf("a lookup an hour old was not reused (requests = %d)", got)
			}
		})
	}
}

// TestBexNoticeKeepsStructuredOutputClean: after JSON or YAML output, however
// it was asked for, nothing is told and nothing recorded, so the next command
// in text still tells.
func TestBexNoticeKeepsStructuredOutputClean(t *testing.T) {
	api := workspacesAPI(t)
	var requests atomic.Int32
	releases := releasesServer(t, &requests)
	home := t.TempDir()
	seedBexRelease(t, home, time.Hour)

	for _, run := range []struct {
		args  []string
		extra string
	}{
		{[]string{"workspaces", "-o", "json"}, ""},
		{[]string{"workspaces", "--output=yaml"}, ""},
		{[]string{"workspaces"}, "BEX_OUTPUT=json"},
		{[]string{"workspaces"}, "RENDER_OUTPUT=yaml"},
	} {
		env := noticeEnv(home, api, releases.URL, "CLAUDECODE=1")
		if run.extra != "" {
			env = append(env, run.extra)
		}
		stdout, stderr := runPiped(t, env, run.args...)
		if strings.Contains(stdout+stderr, "Update available") {
			t.Errorf("bex %v %s told of a release:\nstdout:\n%s\nstderr:\n%s", run.args, run.extra, stdout, stderr)
		}
		if !strings.Contains(stdout, "tea-bex") {
			t.Errorf("bex %v %s printed no workspaces:\n%s", run.args, run.extra, stdout)
		}
	}
	if at := noticeShownAt(t, home); !at.IsZero() {
		t.Errorf("structured output recorded a notice at %v", at)
	}
	if _, stderr := runPiped(t, noticeEnv(home, api, releases.URL, "CLAUDECODE=1"), "workspaces", "-o", "text"); !strings.Contains(stderr, agentNotice) {
		t.Errorf("the text run after them did not tell:\n%s", stderr)
	}
}

// TestBexNoticeOnATerminal drives bex the way a person at a terminal runs it:
// stdin, stdout and stderr on one pseudo-terminal. JSON and YAML output stay
// clean even there, the run that shows the telemetry notice leaves the release
// notice to a later run, and a text run then shows Render's three lines.
func TestBexNoticeOnATerminal(t *testing.T) {
	api := workspacesAPI(t)
	var requests atomic.Int32
	releases := releasesServer(t, &requests)
	home := t.TempDir()
	seedBexRelease(t, home, time.Hour)
	run := func(home string, extra []string, args ...string) string {
		t.Helper()
		command := exec.Command(buildBex(), args...)
		command.Env = noticeEnv(home, api, releases.URL, append([]string{"TERM=xterm"}, extra...)...)
		transcript, err := runAtPrompt(t, command, "")
		if err != nil {
			t.Fatalf("bex %v: %v\n%s", args, err, transcript)
		}
		return terminalStyle.ReplaceAllString(transcript, "")
	}

	// A machine's first command shows the telemetry notice: one notice per
	// command, so the release waits.
	if shown := run(home, nil, "workspaces", "-o", "text"); !strings.Contains(shown, bexNoticeLine) || strings.Contains(shown, "Update available") {
		t.Errorf("the first command should show the telemetry notice alone:\n%s", shown)
	}
	for _, format := range []string{"json", "yaml"} {
		if shown := run(home, nil, "workspaces", "-o", format); strings.Contains(shown, "Update available") || !strings.Contains(shown, "tea-bex") {
			t.Errorf("-o %s on a terminal:\n%s", format, shown)
		}
	}
	want := "\nUpdate available: v" + testBexVersion + " → v9.9.9\nTo upgrade, run: bex upgrade\nRelease notes: " + bexReleaseURL + "\n"
	if shown := run(home, nil, "workspaces", "-o", "text"); !strings.HasSuffix(shown, want) {
		t.Errorf("a person's text run should end with %q:\n%s", want, shown)
	}
	if shown := run(home, nil, "workspaces", "-o", "text"); strings.Contains(shown, "Update available") {
		t.Errorf("a second notice within the day:\n%s", shown)
	}

	// A dumb terminal is no person at a terminal.
	dumb := t.TempDir()
	seedBexRelease(t, dumb, time.Hour)
	seedNoticeMarkerIn(t, analyticsState(dumb))
	if shown := run(dumb, []string{"TERM=dumb"}, "workspaces", "-o", "text"); strings.Contains(shown, "Update available") {
		t.Errorf("TERM=dumb told of a release:\n%s", shown)
	}
	if got := requests.Load(); got != 0 {
		t.Errorf("requests = %d, want the seeded lookup reused", got)
	}
}

// TestBexNoticeOptOuts: BEX_NO_UPDATE_NOTIFIER, the user's own
// RENDER_CLI_DISABLE_UPDATE_NOTIFIER (read as upstream reads it), and CI each
// keep an agent's notice off with no request, as does the analytics sender the
// launcher re-executes; the launcher's own setting of the Render variable,
// which keeps upstream's notice off, does not count.
func TestBexNoticeOptOuts(t *testing.T) {
	api := workspacesAPI(t)
	for _, gate := range []string{
		"BEX_NO_UPDATE_NOTIFIER=1",
		"RENDER_CLI_DISABLE_UPDATE_NOTIFIER=1",
		"RENDER_CLI_DISABLE_UPDATE_NOTIFIER=TRUE",
		"CI=true",
		"RENDER_CLI_ANALYTICS_SUBPROCESS=1",
	} {
		var requests atomic.Int32
		releases := releasesServer(t, &requests)
		home := t.TempDir()
		// Five hours old: a run that checked would ask again.
		seedBexRelease(t, home, 5*time.Hour)
		_, stderr := runPiped(t, noticeEnv(home, api, releases.URL, "CLAUDECODE=1", gate), "workspaces", "-o", "text")
		if strings.Contains(stderr, "Update available") || requests.Load() != 0 || !noticeShownAt(t, home).IsZero() {
			t.Errorf("%s: requests = %d, stderr:\n%s", gate, requests.Load(), stderr)
		}
	}

	for _, setting := range []string{"RENDER_CLI_DISABLE_UPDATE_NOTIFIER=0", "RENDER_CLI_DISABLE_UPDATE_NOTIFIER=", "CI=false"} {
		var requests atomic.Int32
		releases := releasesServer(t, &requests)
		home := t.TempDir()
		seedBexRelease(t, home, time.Hour)
		if _, stderr := runPiped(t, noticeEnv(home, api, releases.URL, "CLAUDECODE=1", setting), "workspaces", "-o", "text"); !strings.Contains(stderr, agentNotice) {
			t.Errorf("%s kept the notice off:\n%s", setting, stderr)
		}
	}
}

// TestLaunchedAgentReadsTheUsersUpdateNotifierSetting: the launcher sets
// RENDER_CLI_DISABLE_UPDATE_NOTIFIER=1 for upstream's notice only. The agent
// `bex glm` starts, and every bex or render it runs, read the user's own
// setting, or they would all read as opted out.
func TestLaunchedAgentReadsTheUsersUpdateNotifierSetting(t *testing.T) {
	for _, setting := range []string{"", "true", "0"} {
		dir := t.TempDir()
		seen := filepath.Join(dir, "seen")
		script := "#!/bin/sh\necho \"${RENDER_CLI_DISABLE_UPDATE_NOTIFIER-unset}\" > " + seen + "\n"
		if err := os.WriteFile(filepath.Join(dir, "claude"), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
		extra := []string{"PATH=" + dir + string(os.PathListSeparator) + os.Getenv("PATH"), "ZAI_API_KEY=test-provider-key", "BEX_NO_UPDATE_NOTIFIER=1"}
		want := "unset"
		if setting != "" {
			extra = append(extra, "RENDER_CLI_DISABLE_UPDATE_NOTIFIER="+setting)
			want = setting
		}
		command := exec.Command(buildBex(), "glm")
		command.Env = telemetryEnv(t, t.TempDir(), "http://127.0.0.1:1", extra...)
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("bex glm: %v\n%s", err, output)
		}
		got, err := os.ReadFile(seen)
		if err != nil {
			t.Fatal(err)
		}
		if strings.TrimSpace(string(got)) != want {
			t.Errorf("with the user's setting %q the launched agent saw %q, want %q", setting, strings.TrimSpace(string(got)), want)
		}
	}
}

// TestBexUpgradeIsNotFollowedByTheNotice: `bex upgrade` reports the newest
// release itself, so no notice repeats it, as none follows `render --version`.
func TestBexUpgradeIsNotFollowedByTheNotice(t *testing.T) {
	var requests atomic.Int32
	releases := releasesServer(t, &requests)
	home := t.TempDir()
	seedBexRelease(t, home, time.Hour)
	stdout, stderr := runPiped(t, noticeEnv(home, "http://127.0.0.1:1", releases.URL, "CLAUDECODE=1"), "upgrade", "--check")
	if !strings.Contains(stdout, "v"+testBexVersion+" → v9.9.9") {
		t.Fatalf("bex upgrade --check did not report the release:\n%s", stdout)
	}
	if strings.Contains(stdout+stderr, "Update available") || !noticeShownAt(t, home).IsZero() {
		t.Errorf("the notice followed bex upgrade:\nstdout:\n%s\nstderr:\n%s", stdout, stderr)
	}
}
