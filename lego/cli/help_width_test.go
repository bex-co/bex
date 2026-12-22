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
	"regexp"
	"strings"
	"testing"
)

// helpAtWidth is `bex <args> --help` as a terminal cols wide draws it:
// upstream sizes its help from the terminal its stdout is.
func helpAtWidth(t *testing.T, cols uint16, args ...string) string {
	t.Helper()
	command := quietBex(t, append(args, "--help")...)
	var stderr bytes.Buffer
	command.Stderr = &stderr
	page, err := runOnPseudoTerminal(t, command, "", cols)
	if err != nil || stderr.Len() > 0 {
		t.Fatalf("bex %v --help at %d columns: %v\n%s", args, cols, err, stderr.String())
	}
	return terminalStyle.ReplaceAllString(page, "")
}

var terminalStyle = regexp.MustCompile("\x1b\\[[0-9;?]*[a-zA-Z]")

// Since v2.39.0 upstream wraps flag descriptions to the terminal width, as it
// already wrapped a page's DETAILS, and below 36 description columns it puts
// each description under its flag. A wrap can split a reference the overlay
// rewrites: at 40 columns `bex sandboxes ports --help` ends `"bex` on one line
// and `sandboxes create --expose-ports".` on the next. The overlay rewrites the
// text upstream wraps, not the wrapped page, so the page names bex at any
// width; this fails if a pin bump moves the wrap ahead of it. The pages are the
// root's and every command and flag v2.39.0 and v2.40.0 added (w3/m747),
// v2.41.0's shared-filesystem create (w8/m783), and v2.46.0's shared-filesystem
// delete under both of its names, with the sandbox pages v2.45.0 and v2.46.0
// changed: no --region, and the 32c-128g plan (w6/m1159).
func TestHelpNamesBexAtNarrowWidths(t *testing.T) {
	for _, tc := range []struct {
		command string
		want    []string
	}{
		{"", []string{"bex skills install --output json", "shared-filesystems"}},
		{"sandboxes", []string{"bex sandboxes ports expose sbx-abc123 8080", "bex sandboxes suspend sbx-abc123", "bex sandboxes create --plan=2c-4g"}},
		{"sandboxes suspend", []string{`such as "bex sandboxes exec", resumes the sandbox`, "bex sandboxes suspend sbx-abc123 --wait", "up to 60 seconds"}},
		{"sandboxes ports", []string{`with "bex sandboxes create --expose-ports".`, "bex sandboxes ports hide sbx-abc123 8080"}},
		{"sandboxes ports expose", []string{"bex sandboxes ports expose sbx-abc123 8080 --output json"}},
		{"sandboxes ports hide", []string{"bex sandboxes ports hide sbx-abc123 8080 --output json"}},
		{"sandboxes ports list", []string{"bex sandboxes ports list sbx-abc123 --output json"}},
		{"sandboxes create", []string{
			"--expose-ports <PORTS>", `Change them later with "bex sandboxes ports"`,
			"--shared-filesystem <NAME:MOUNT_PATH>", "bex sandboxes create --shared-filesystem data:/data",
			"16c-32g, 32c-64g, 32c-128g",
		}},
		{"shared-filesystems", []string{
			"for your Bex workspace", "with bex shared-filesystems create --name NAME,",
			"with bex sandboxes create --shared-filesystem NAME:MOUNT_PATH", "bex shared-filesystems create --name data", "bex sfs list -o json",
			"bex shared-filesystems delete data --confirm",
		}},
		{"shared-filesystems create", []string{"--name <NAME>", "bex shared-filesystems create --name data -o json"}},
		{"shared-filesystems list", []string{"bex shared-filesystems list -o json"}},
		{"shared-filesystems delete", sharedFilesystemsDeleteHelp},
		{"sfs delete", sharedFilesystemsDeleteHelp},
	} {
		t.Run(tc.command, func(t *testing.T) {
			pages := map[uint16]string{}
			for _, cols := range []uint16{80, 40} {
				page := helpAtWidth(t, cols, strings.Fields(tc.command)...)
				pages[cols] = page
				text := strings.Join(strings.Fields(page), " ")
				for _, want := range tc.want {
					if !strings.Contains(text, want) {
						t.Errorf("at %d columns the help is missing %q:\n%s", cols, want, page)
					}
				}
				// None of these pages has a reason to say the word: no
				// render.yaml, no RENDER_* variable.
				if strings.Contains(strings.ToLower(text), "render") {
					t.Errorf("at %d columns the help names Render:\n%s", cols, page)
				}
			}
			if pages[40] == pages[80] {
				t.Errorf("the page reads the same at 40 and at 80 columns, so the terminal's width did not reach it:\n%s", pages[40])
			}
		})
	}
}

// sharedFilesystemsDeleteHelp is what v2.46.0's `shared-filesystems delete`
// page, reached by either name, must say in bex's words.
var sharedFilesystemsDeleteHelp = []string{
	"bex shared-filesystems delete <sharedFilesystemId|name>",
	"bex shared-filesystems delete data --confirm",
	"bex shared-filesystems delete sfs-abc123 --confirm -o json",
	"Without --confirm, this command shows the filesystem that would be deleted and makes no changes.",
}
