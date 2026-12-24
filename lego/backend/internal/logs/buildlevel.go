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

package logs

import (
	"regexp"
	"strings"
)

// buildlevel.go is the `level` a build line carries, as Render's log API
// gives one: the first of Render's level words that stands alone in the
// line, else info. Render reads `warning …` (yarn), `#10 0.829 warning …`
// (a Docker build's step), `Found 1 warning while …`, `error Found
// incompatible module.`, `(… 7 critical)` and `Import trace for requested
// module:` (debug) by their word, and gives info to a word inside another,
// a file name such as `…-triangle-warning.svg-….js` or
// `error-reporting-….js`, and to `warnings` or `errors` (read live
// 2026-12-24, w6/m1163; docs/ADR018/logs.md, Build logs). An App line's
// level is never guessed from its words (applevel.go); a build line's is.
// The shipper's build_logs pipeline stores the same level
// (deploy/gitops/base/log-shipper.yaml), and TestBuildLevelMatchesShipper
// keeps the two equal over testdata/build-line-levels.json.

// buildLevelWord finds a level word standing alone: after the line's start
// or a space and any opening quote or bracket, before a space or the line's
// end and any closing punctuation. The shipper's stage.regex is this
// expression, which captures the word as level.
var buildLevelWord = regexp.MustCompile(buildLevelExpression)

const buildLevelExpression = `(?i)(?:^|\s)[("'\[{]*(?P<level>debug|trace|info|notice|warning|error|critical|alert|emergency)[)"'\]},.:;!?]*(?:\s|$)`

// buildDefaultLevel is a build line's level when no level word stands alone
// in it, Render's info: the build's own `==>` lines and most of a build
// command's output (w4/833).
const buildDefaultLevel = "info"

// buildLevel is the level of a build or pre-deploy line whose message is
// msg: its first standalone level word, lowercased, with trace read as
// debug, else buildDefaultLevel.
func buildLevel(msg string) string {
	m := buildLevelWord.FindStringSubmatch(msg)
	if m == nil {
		return buildDefaultLevel
	}
	if level := strings.ToLower(m[1]); level != "trace" {
		return level
	}
	return "debug"
}
