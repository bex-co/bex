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

package build

import (
	"strconv"
	"strings"

	"github.com/bex-co/bex/lego/types/renderlog"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The build pod writes the lines Render's captures show in Render's forms
// (w32/m576): its shell lines (`==> Downloading cache...`, the cache's
// second line, `==> Running build command '…'...`) in renderlog.BuildShell,
// and its runtime lines (the Node.js version and docs lines, `==> Uploading
// build...`, `==> Uploaded in …`) in renderlog.BuildRuntime, with `==> Build
// successful 🎉` in renderlog.BuildRuntimeSuccess and Node's end-of-life
// lines in renderlog.BuildRuntimeWarning. Every other line it writes stays
// plain until w32/085's capture shows Render's.

// The clone step's inputs for its lines: renderlog.CloneURL of the build's
// repository, so the script never parses a URL or prints a credential; the
// branch the service deploys; and the clone Secret's access verdict.
const (
	cloneURLEnv    = "BEX_CLONE_URL"
	cloneBranchEnv = "BEX_CLONE_BRANCH"
	repoAccessEnv  = "BEX_REPO_ACCESS"
	// cloneNarratedEnv is set when the deploy log already opened with
	// cloneLines, from the direct static publish that handed its release to
	// this build (Options.CloneNarrated), so the clone does not repeat them.
	cloneNarratedEnv = "BEX_CLONE_NARRATED"
)

// cloneLines is what the clone step writes before it fetches (w6/m771):
// Render's lost-access notice when bex-api found that the workspace's GitHub
// installation no longer grants the repository, then `==> Cloning from <url>`.
// A clone given cloneNarratedEnv writes neither (w3-routine/259).
var cloneLines = `if [ -z "${` + cloneNarratedEnv + `:-}" ]; then
if [ "${` + repoAccessEnv + `:-}" = '` + appv1alpha1.CloneAccessLost + `' ]; then ` +
	shellLine(renderlog.Plain, renderlog.LostRepoAccess) + ` >&2; fi
` + shellLine(renderlog.BuildShell, renderlog.CloningFrom("$"+cloneURLEnv)) + ` >&2
fi
`

// checkedOutLine is what the clone step writes once it has checked out
// $commit: `==> Checking out commit <sha> in branch <branch>`.
var checkedOutLine = shellLine(renderlog.BuildShell, renderlog.CheckingOutCommit("$commit", "$"+cloneBranchEnv)) + " >&2\n"

// plainMarker opens a line in renderlog.Plain.
var plainMarker = renderlog.Plain.Line("")

// missingRootDirectory is the clone step's refusal of a root directory the
// checkout does not hold, in Render's lines right after its checkout (w6/219):
// `==> Root directory "<dir>" does not exist. Verify the Root Directory
// configured in your service settings.`, then for a native build the line
// Render's native builder writes when its cd into the directory fails. A
// Docker build's next line on Render is not observed, so it writes none.
// bex_fail puts both in the deploy's failure reason, the sentence without its
// marker, and exits ExitTenantError.
func missingRootDirectory(o Options) string {
	lines := []string{renderlog.Plain.Line(renderlog.MissingRootDirectory("$BEX_ROOT_DIR"))}
	if o.Builder == BuilderNative {
		lines = append(lines, renderlog.RootDirectoryCdFailure("$BEX_ROOT_DIR"))
	}
	words := make([]string, len(lines))
	for i, line := range lines {
		words[i] = `"` + strings.ReplaceAll(line, `"`, `\"`) + `"`
	}
	return "bex_fail " + strconv.Itoa(ExitTenantError) + " " + strings.Join(words, " ")
}

// shellLine is a script command that prints text as one line in form f. text
// is the inside of a double-quoted shell word, so it expands variables and
// commands as the echo it replaces did.
func shellLine(f renderlog.Form, text string) string {
	open, closing := f.Shell()
	return `printf '` + open + `%s` + closing + `\n' "` + text + `"`
}

// awkString is text in form f as the inside of an awk string literal: a
// print of it writes the line. text must hold no quote or backslash, and a
// printf of it no % but its own conversions.
func awkString(f renderlog.Form, text string) string {
	open, closing := f.Shell()
	return open + text + closing
}
