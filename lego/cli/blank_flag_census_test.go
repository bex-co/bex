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

package main

import (
	"cmp"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/pflag"
)

// What a bex-native command does with a text flag given "".
const (
	// flagRefused: a usage error, before anything is written.
	flagRefused = "refused"
	// flagSent: it goes to the API, which refuses it by name.
	flagSent = "sent"
	// flagClears: an empty text is an instruction, sent as one.
	flagClears = "clears"
	// flagLeftOut: the command sends what it sends without the flag.
	flagLeftOut = "left out"
)

// blankFlags is every text flag of bex's own commands, by what a blank one does
// there, one command a line. A script whose variable is empty sends one, and is
// told the command worked: read as left out, a session started outside its
// parent's spend ceiling and an automation without its repository
// (w34-routine/622, 625, 626). So a new flag that names something, picks a
// moment or chooses what a command acts on refuses a blank value, with
// usage.NotBlank. One that is read as left out says why that is harmless.
//
// Not listed: a flag that takes a number or a duration, which cannot parse a
// blank one; the commands that follow Render's CLI, `bex skills` included,
// which do what Render's do; and `bex edit` and the coding-agent launchers,
// which hand every argument to another program.
var blankFlags = []struct{ does, why, flags string }{
	{does: flagRefused, flags: `
		agent automations apply: file
		agent automations create: attach ends every file github-cli idempotency-key name notify-email once output-schema parent repo secret-from-env skill timezone
		agent automations update: attach ends every file github-cli idempotency-key notify-email once parent secret-from-env skill timezone
		agent chat: attach file github-cli idempotency-key output-schema parent repo secret-from-env skill
		agent env set: automations-github-cli github-cli github-cli-mandatory models providers spend-cap
		agent files: direction download
		agent handoff: attach branch file github-cli notes output-schema parent remote secret-from-env skill
		agent list: archived automation created-by parent phase repo since state tag until
		agent pickup: remote
		agent run: attach file github-cli idempotency-key output-schema parent repo secret-from-env skill
		agent secrets rescope: repo scope
		agent secrets set: from-env repo scope
		agent send: attach file output-schema secret-from-env skill
		agent skills create: file
		agent skills update: file
		agent update: github-cli
		s3: region
		s3 cors set: file
		s3 cp: exclude include metadata
		s3 keys create: permission
		s3 lifecycle set: file
		s3 mv: exclude include metadata
		s3 rm: exclude include
		s3 sync: exclude include
	`},
	{does: flagSent, why: "the API names what it must be, and nothing is made or changed", flags: `
		agent automations create: agent at cron on secret tag
		agent automations update: agent at cron name on secret tag
		agent chat: agent secret tag
		agent env set: acknowledge-data-use custom-host network-tier
		agent handoff: agent secret tag
		agent run: agent secret tag
		agent send: secret
		s3 keys create: name
	`},
	{does: flagClears, why: "the setting is removed or returns to its default", flags: `
		agent automations update: branch model output-schema repo template title
		agent env set: agents default-model default-template
	`},
	{does: flagLeftOut, why: "the documented default, which the answer shows, as the API reads a blank one", flags: `
		agent automations create: branch model template title
		agent chat: branch model template title
		agent handoff: model template title
		agent run: branch model template title
		agent send: model
	`},
	{does: flagLeftOut, why: "the commit's own key, which makes a rerun resume the session, and the repository of --remote", flags: `
		agent handoff: idempotency-key repo
	`},
	{does: flagLeftOut, why: "the first page, which is where a loop over the pages starts", flags: `
		agent automations list: cursor
		agent automations runs: cursor
		agent list: cursor
		agent skills versions: cursor
	`},
	{does: flagLeftOut, why: "the type is guessed from the file's name", flags: `
		s3 cp: content-type
		s3 mv: content-type
	`},
}

// blankFlagArgs is a command line of each command that reads its own flags, for
// a flag that needs another one, by command and flag.
var blankFlagArgs = map[string]string{
	"agent automations create":        "--name nightly --timezone UTC --every day task",
	"agent automations create --cron": "--name nightly --timezone UTC task",
	"agent automations create --on":   "--name nightly --timezone UTC --every week task",
	"agent automations create --once": "--name nightly --timezone UTC task",
	"agent automations runs":          "nightly",
	"agent automations update":        "nightly",
	"agent files":                     "ags-one",
	"agent handoff":                   "task",
	"agent run":                       "task",
	"agent send":                      "ags-one message",
	"agent skills update":             "lint",
	"agent skills versions":           "lint",
	"agent update":                    "ags-one",
	"s3 cors set":                     "photos",
	"s3 cp":                           "a.txt s3://photos/a.txt",
	"s3 lifecycle set":                "photos",
	"s3 mv":                           "a.txt s3://photos/a.txt",
}

// storedAutomation is what the update in blankFlagArgs changes.
const storedAutomation = `{"id":"aut-one","name":"nightly","version":1,
	"triggers":[{"type":"schedule","schedule":{"frequency":"week","at":"09:00","weekdays":["mon"],"timezone":"UTC"}}],
	"template":{"task":"t","repo":"acme/api","branch":"main","title":"T","agentConfig":{"agent":"claude","model":"m","template":"agent"},"outputSchema":{}}}`

// checkBlankFlag holds what blankFlags says of command's flag f to what the
// command does. run is what the command line sent.
func checkBlankFlag(t *testing.T, run func(command, flag string, more ...string) ([]string, error), command string, f *pflag.Flag, does string) {
	row := command + " --" + f.Name
	if does == flagRefused && f.Value.Set("") != nil {
		if f.Value.Set("  ") == nil {
			t.Errorf("bex %s refuses an empty value and takes spaces", row)
		}
		return
	}
	// chat needs a terminal and handoff a checkout; both take run's flags
	// through run's code.
	if command == "agent chat" || command == "agent handoff" && does != flagRefused {
		return
	}
	got, err := run(command, f.Name, "--"+f.Name, "")
	if does == flagRefused {
		said := fmt.Sprint(err)
		names := strings.Contains(said, "--"+f.Name) || f.Shorthand != "" && strings.Contains(said, "-"+f.Shorthand+" ")
		if exitCodeOf(err) != 2 || !names || len(got) != 0 {
			t.Errorf("bex %s \"\": exit %d (%v) after %q, want a usage error that names the flag and nothing sent", row, exitCodeOf(err), err, got)
		}
		return
	}
	if len(got) == 0 {
		t.Errorf("bex %s \"\" sent nothing: %v", row, err)
	}
	if without, _ := run(command, f.Name); slices.Equal(got, without) != (does == flagLeftOut) {
		t.Errorf("bex %s \"\" is listed as %s: it sent %q, and without the flag %q", row, does, got, without)
	}
}

// TestEveryTextFlagSaysWhatABlankOneDoes is w34-routine/626, the third note in
// a row on one fault. A new text flag fails here until blankFlags says what a
// blank one does, and each row is run: a refused one exits 2 and names the
// flag, one left out sends what the command sends without it, and the others
// send something else.
func TestEveryTextFlagSaysWhatABlankOneDoes(t *testing.T) {
	var requests []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/v1/agent-automations/nightly" {
			_, _ = io.WriteString(w, storedAutomation)
			return
		}
		body, _ := io.ReadAll(r.Body)
		requests = append(requests, fmt.Sprintf("%s %s %s %s", r.Method, r.URL, r.Header.Get("Content-Type"), body))
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer srv.Close()
	for name, value := range map[string]string{
		"RENDER_HOST": srv.URL + "/v1/", "RENDER_API_KEY": "test-key", "RENDER_WORKSPACE": "tea-one", "RENDER_CLI_CONFIG_DIR": t.TempDir(),
		"BEX_S3_ENDPOINT": srv.URL, "BEX_S3_ACCESS_KEY_ID": "id", "BEX_S3_SECRET_ACCESS_KEY": "secret",
	} {
		t.Setenv(name, value)
	}
	t.Chdir(t.TempDir()) // no checkout, so nothing to hand off
	if err := os.WriteFile("a.txt", []byte("a"), 0o600); err != nil {
		t.Fatal(err)
	}
	// run is what the command line sent.
	run := func(command, flag string, more ...string) ([]string, error) {
		requests = nil
		args := strings.Fields(cmp.Or(blankFlagArgs[command+" --"+flag], blankFlagArgs[command]))
		_, err := runNative(slices.Concat(strings.Fields(command), args, more)...)
		return requests, err
	}

	paths := nativePaths()
	live := map[string]*pflag.Flag{}
	for path, c := range paths {
		c.LocalFlags().VisitAll(func(f *pflag.Flag) {
			switch f.Value.Type() {
			case "bool", "int", "float64", "duration":
			default:
				live[path+" --"+f.Name] = f
			}
		})
	}
	if len(live) == 0 {
		t.Fatal("no bex-native command has a text flag; the census would be vacuous")
	}

	listed := map[string]bool{}
	for _, group := range blankFlags {
		if group.does != flagRefused && group.why == "" {
			t.Errorf("a blank flag is %s with no reason: %s", group.does, group.flags)
		}
		for line := range strings.Lines(group.flags) {
			command, flags, _ := strings.Cut(strings.TrimSpace(line), ":")
			for _, flag := range strings.Fields(flags) {
				row := command + " --" + flag
				if listed[row] {
					t.Errorf("bex %s is listed twice", row)
				}
				listed[row] = true
				f := live[row]
				if f == nil {
					t.Errorf("bex %s is in blankFlags, and no bex-native command has it", row)
					continue
				}
				checkBlankFlag(t, run, command, f, group.does)
			}
		}
	}
	for _, row := range slices.Sorted(maps.Keys(live)) {
		if !listed[row] {
			t.Errorf("bex %s: say in blankFlags what a blank one does. If it names something, refuse it with usage.NotBlank", row)
		}
	}
}
