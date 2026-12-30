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

// Package renderlog holds the bytes Render's log writes its `==>` lines in
// (w32/m576). Render's log API, its CLI's `-o json` and its MCP server's
// list_logs return each of these lines with ANSI colour codes. Three Render
// writers use nine forms between them: the platform's deploy narration, the
// build's shell and runtime installer, and the native instance. Each form
// but BuildRuntimeWarning is copied byte for byte from public captures of
// Render's log API
// (ivanseibel/tretta docs/work/reports/assets/T014-public/04b-render-logs.json
// at b0f216c985, kush252/Sentry-AI investigation_data.jsonl at 13d4e291cc,
// Ishan2036924/upmyrank-poc reports/smoke_v0207_1_r2_063029.json,
// MichaelAbateTSU/TradeAgent
// research/results/render-incident-20260908-r5-recorder-startup-logs.json at
// 39b0a0d25d and paper-sep11-event-startup-logs.json at b0c1f16ec8). bex's
// control plane, build pod and native-init write the same bytes from here, so
// they cannot drift apart.
//
// A line no capture shows with its codes stays Plain until w32/085's capture
// shows it (docs/ADR018/logs.md, Build logs), except a line Render's writer
// prints in place of a line a capture shows: it takes that line's form
// (EmptyBuildCommand, w6/m782). A line an older capture shows in a form
// Render's writer has since replaced takes the new form in the colour that
// capture shows (BuildRuntimeWarning, w6/220).
package renderlog

import "strings"

// A Form is the bytes one kind of Render `==>` line is written in: Open, the
// line's text, then Close. Open carries the `==>` marker. The zero Form
// writes as Plain, so a line nobody gave a form keeps its marker and no codes.
type Form struct {
	Open, Close string
}

// Line is text written in f.
func (f Form) Line(text string) string {
	f = f.orPlain()
	return f.Open + text + f.Close
}

func (f Form) orPlain() Form {
	if f == (Form{}) {
		return Plain
	}
	return f
}

// Shell is f for a printf format or an awk string literal in a script bex
// generates: each ESC spelled as the octal escape \033, which sh's printf,
// busybox, mawk and gawk all read. The forms carry no quote, backslash or %
// of their own.
func (f Form) Shell() (open, close string) {
	f = f.orPlain()
	return strings.ReplaceAll(f.Open, "\x1b", `\033`), strings.ReplaceAll(f.Close, "\x1b", `\033`)
}

var (
	// Plain is a line with no codes: bex's own lines, and Render's lines no
	// capture shows with their codes yet.
	Plain = Form{Open: "==> "}

	// The platform's deploy narration. A step, a success and a warning colour
	// the marker and its space, reset, then bold the text: `==> Deploying...`,
	// the WEB_CONCURRENCY line and the troubleshooting line are blue (tretta,
	// Sentry-AI, upmyrank-poc), as is a prebuilt image's `==> Starting
	// service...` (bex's own read of Render's log API, 2026-12-28, w6/504);
	// `==> Your service is live 🎉`, each line of
	// the primary URL block, `==> Detected service running on port N` and its
	// port docs line are green (tretta, Sentry-AI), the blank one
	// `\x1b[0;32m\x1b[1m==> \x1b[0m\x1b[1m\x1b[0m`; `==> Instance <id>
	// restarted` is yellow (TradeAgent, w6/228). A failure is the whole line
	// in red and bold, no reset after the marker: `==> Exited with status 1`,
	// the port scan's timeout and its docs line (Sentry-AI), `==> Timed Out`
	// (upmyrank-poc), `==> Application exited early` (bex's own read of
	// Render's log API, 2026-12-28, w6/228).
	PlatformStep    = Form{Open: "\x1b[0;34m\x1b[1m==> \x1b[0m\x1b[1m", Close: "\x1b[0m"}
	PlatformSuccess = Form{Open: "\x1b[0;32m\x1b[1m==> \x1b[0m\x1b[1m", Close: "\x1b[0m"}
	PlatformWarning = Form{Open: "\x1b[0;33m\x1b[1m==> \x1b[0m\x1b[1m", Close: "\x1b[0m"}
	PlatformFailure = Form{Open: "\x1b[0;31m\x1b[1m==> ", Close: "\x1b[0m"}

	// The build's shell lines, as `tput setaf 4; tput bold` … `tput sgr0`
	// write them, `ESC ( B` included: `==> Downloading cache...`, the cache's
	// `Downloaded … Extraction took …` line and `==> Running build command
	// '…'...` (tretta).
	BuildShell = Form{Open: "\x1b[34m\x1b[1m==>\x1b(B\x1b[m \x1b[1m", Close: "\x1b(B\x1b[m"}

	// The build's runtime lines: `==> Using Node.js version … via environment
	// variable NODE_VERSION` and its docs line, `==> Uploading build...` and
	// `==> Uploaded in …` in blue, `==> Build successful 🎉` in green
	// (tretta).
	BuildRuntime        = Form{Open: "\x1b[34;1m==>\x1b[0;22m \x1b[1m", Close: "\x1b[22m"}
	BuildRuntimeSuccess = Form{Open: "\x1b[32;1m==>\x1b[0;22m \x1b[1m", Close: "\x1b[22m"}

	// BuildRuntimeWarning is the runtime form in yellow, for the three lines
	// after a Node.js version line whose release has reached its end of life
	// (w6/220). Its colour is captured, its bytes inferred: caleb3296/
	// WordGame2025's logs/frontend_live.log (2025-05-26) show those lines in
	// the shell form with `33` where the version line around them has `34`,
	// from when Render's build wrote the version line in the shell form too.
	// Render's writer has since moved that line and its docs line to the
	// runtime form (tretta), and the end-of-life lines are printed between
	// the two.
	BuildRuntimeWarning = Form{Open: "\x1b[33;1m==>\x1b[0;22m \x1b[1m", Close: "\x1b[22m"}

	// Instance is the native instance's `==> Running '<command>'`, green in
	// the shell form, at each start of the command (tretta).
	Instance = Form{Open: "\x1b[32m\x1b[1m==>\x1b(B\x1b[m \x1b[1m", Close: "\x1b(B\x1b[m"}
)

// EmptyBuildCommand is the line Render's build writes where `==> Running
// build command '…'...` would be when the build command is empty (w6/m782):
// after the runtime's version lines and any dependency install, before
// `==> Uploading build...` or a static site's publish directory check
// (nickmora38-blip/My-CRM#24, a native web service, 2026-04-12;
// kimpoy813/extensiondata#1 and Anaxagorius/S.I.R.E.#24, static sites). No
// capture shows its codes. It is written in BuildShell, the form of the line
// it stands in for.
const EmptyBuildCommand = "Empty build command; skipping build"
