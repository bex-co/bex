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
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// Every Render log filter value is one of three forms (api-docs.render.com
// list-logs: "wildcards and regex are supported", w8/176):
//
//   - `/…/` is an RE2 regular expression;
//   - a value containing `*` is a wildcard pattern, `*` matching any run of characters;
//   - anything else is a literal.
//
// Each compares without case. A `text` one is found anywhere in the line, and a
// line's level, method, status code, host or path is matched by the whole of
// it: `/GE/` reads no GET (read live 2026-12-31, w6/540, ADR018 § Logs). A
// `type` is matched by the whole of it too, but with case (patternTypes).
//
// maxFilterPatternLen bounds one value so a pattern cannot be used to make the
// store or the line matcher expensive.
const maxFilterPatternLen = 1024

// validateFilterPatterns refuses a filter value that is too long or a regex
// that does not compile, naming the filter and the rule, instead of letting
// the search silently match nothing.
func (q LogQuery) validateFilterPatterns() error {
	for _, f := range []struct {
		name   string
		values []string
	}{
		{"text", q.Search}, {"host", q.Host}, {"statusCode", q.StatusCode},
		{"method", q.Method}, {"path", q.Path}, {"instance", q.Instance}, {"level", q.Level},
		{"type", q.typePatterns},
	} {
		for _, v := range f.values {
			if len(v) > maxFilterPatternLen {
				return fmt.Errorf("%w: invalid %s filter: the value is longer than %d bytes", core.ErrBadRequest, f.name, maxFilterPatternLen)
			}
			if err := core.CheckFilterExpression(f.name, v); err != nil {
				return err
			}
		}
	}
	return nil
}

// renderInstanceID is the only shape Render's log reads take for an
// `instance` value: a service's or cron job's instance id, `srv-` or `crn-`
// and two runs of word characters, the slug of any length or case (read live
// 2026-12-23, w6/353). Render refuses every other value on every resource: the
// bare slug a line shows, a Postgres's or Key Value's id, a raw pod name and
// a deploy id among them.
var renderInstanceID = regexp.MustCompile(`^(?:srv|crn)-\w*-\w*$`)

// checkInstanceIDs refuses an `instance` value no instance id could be, as
// Render's reads do: `invalid instance ID <value>`, the first such value,
// repeated only when it is made of an id's characters (core.IDCharacters,
// ADR006). An empty value is no id and passes, as on Render. Unlike the other
// line filters it takes no pattern: a `*` wildcard is refused, and a `/…/`
// value is judged by what it holds (unslashedInstanceID, w6/362).
func checkInstanceIDs(values []string) error {
	for _, v := range values {
		v = unslashedInstanceID(v)
		if v == "" || renderInstanceID.MatchString(v) {
			continue
		}
		if core.IDCharacters.MatchString(v) {
			return core.BadRequestSentence("invalid instance ID " + v)
		}
		return core.BadRequestSentence("invalid instance ID")
	}
	return nil
}

// unslashedInstanceID is the id a caller's `instance` value names: the value
// itself, or what a `/…/` one holds. Render reads `/srv-…-<slug>/` as that id
// exactly, never as an expression: the same value less the slug's last
// character reads no line (read live 2026-12-29, w6/362).
func unslashedInstanceID(v string) string {
	if body, ok := core.FilterExpression(v); ok {
		return body
	}
	return v
}

// textMatcher compiles one normalized `text` term. Regexes run without case on
// the message as written; literals and wildcards on its lowercase form
// (normalizeLogText lowercased them), as the literal search always has.
func textMatcher(term string) func(original, lower string) bool {
	if body, ok := core.FilterExpression(term); ok {
		re, err := regexp.Compile("(?i)(?:" + body + ")")
		if err != nil {
			return func(string, string) bool { return false }
		}
		return func(original, _ string) bool { return re.MatchString(original) }
	}
	if strings.Contains(term, "*") {
		parts := strings.Split(term, "*")
		for i, p := range parts {
			parts[i] = regexp.QuoteMeta(p)
		}
		re := regexp.MustCompile(strings.Join(parts, ".*"))
		return func(_, lower string) bool { return re.MatchString(lower) }
	}
	return func(_, lower string) bool { return strings.Contains(lower, term) }
}

// labelValueAlternative is one value of a filter on name as an alternative of
// an anchored matcher: a literal is quoted, `*` becomes `.*`, and a `/…/` regex
// is of the whole value. A path may leave out its first slash
// (normalizePathValue), and one between slashes is also itself, since a line's
// path may end in one: `/login/` reads `/login/`.
func labelValueAlternative(name, v string) string {
	if body, ok := core.FilterExpression(v); ok {
		alternative := "(?:" + body + ")"
		if name == lokiRequestPath {
			alternative = regexp.QuoteMeta(v) + "|" + alternative
		}
		return alternative
	}
	if name == lokiRequestPath {
		v = normalizePathValue(v)
	}
	return strings.ReplaceAll(regexp.QuoteMeta(v), `\*`, ".*")
}

// isFilterPattern reports whether v is a `*` wildcard or a `/…/` regex rather
// than a literal.
func isFilterPattern(v string) bool {
	_, regex := core.FilterExpression(v)
	return regex || strings.Contains(v, "*")
}

// matchesAnything reports whether v is `*` alone, however often repeated.
func matchesAnything(v string) bool {
	return v != "" && strings.Trim(v, "*") == ""
}

// caseMatters reports whether v names less of the label name with case than
// without, so that its matcher has to fold case.
func caseMatters(name, v string) bool {
	if _, regex := core.FilterExpression(v); regex {
		return true
	}
	if !strings.Contains(v, "*") && spelledOnce(name, v) {
		return false
	}
	return strings.ContainsFunc(v, func(r rune) bool { return unicode.SimpleFold(r) != r })
}

// spelledOnce reports whether v is a value the label name has in no other case:
// a level, a listed method, a status class or a resolved pod name. One takes an
// equality matcher, which Loki's index answers.
func spelledOnce(name, v string) bool {
	switch name {
	case lokiLabelFor(LabelInstance):
		return true
	case LabelLevel:
		return slices.Contains(storedLevelNames, v)
	case LabelMethod:
		return core.RequestMethodLabel(v) == v
	case lokiLabelFor(LabelStatusCode):
		return slices.Contains(core.RequestStatusClasses(), v)
	}
	return false
}

// compileInstancePattern compiles one wildcard (`*`) or `/RE2/` regex instance
// selector of a project view's saved `INSTANCE`, the only one that can hold one: a
// caller's `instance` names ids alone (checkInstanceIDs). A `/…/` regex matches
// unanchored and with case, as it did when the view was saved; a `*` wildcard is
// anchored across the whole candidate string.
func compileInstancePattern(selector string) *regexp.Regexp {
	if body, ok := core.FilterExpression(selector); ok {
		re, err := regexp.Compile(body)
		if err != nil {
			return nil
		}
		return re
	}
	re, err := regexp.Compile("^" + labelValueAlternative(lokiLabelFor(LabelInstance), selector) + "$")
	if err != nil {
		return nil
	}
	return re
}

// matchInstancePattern reports whether re matches candidate's public instance
// ID, the 20-character ID bex issued before w4/m736 (so a pattern saved
// against it keeps matching), the legacy UID-derived ID (when UID is
// non-empty), or the raw pod name.
func matchInstancePattern(re *regexp.Regexp, resourceID string, c ids.InstanceCandidate) bool {
	if c.Name == "" {
		return false
	}
	if re.MatchString(c.Name) {
		return true
	}
	if resourceID != "" {
		if re.MatchString(ids.ServiceInstanceID(resourceID, c.Name)) || re.MatchString(ids.LegacyNameInstanceID(resourceID, c.Name)) {
			return true
		}
		if c.UID != "" && re.MatchString(ids.LegacyServiceInstanceID(resourceID, c.UID)) {
			return true
		}
	}
	return false
}

// resolveInstanceSelectors translates instance selectors into the internal pod
// names Loki and live tails match on, bounded strictly to the authorized
// candidate set (w32/114). An exact selector, a public or legacy id or a raw
// pod name, keeps ids.ResolveInstanceSelector's uniqueness check.
//
// Two forms reach it only from a project view that was saved with one, which
// keeps reading as it did: the caller's `instance` refuses both, as Render's
// does (checkInstanceIDs).
//
//   - A `*` wildcard or `/RE2/` regex selects every candidate it matches
//     (deduplicated, preserving candidate order per selector).
//   - A bare slug, the `18cfc` every log line shows in brackets, is read as
//     `<resourceID>-<slug>` (w3-routine/240). The dashboard sends the id a
//     typed slug names. Public and legacy ids, deploy ids and the pod names
//     bex runs all have a hyphen, so none is read this way.
func resolveInstanceSelectors(selectors []string, resourceID string, candidates []ids.InstanceCandidate) []string {
	if len(selectors) == 0 {
		return nil
	}
	var out []string
	seen := make(map[string]struct{}, len(selectors))
	add := func(name string) {
		if name == "" {
			return
		}
		if _, dup := seen[name]; dup {
			return
		}
		seen[name] = struct{}{}
		out = append(out, name)
	}
	for _, sel := range selectors {
		if sel == "" {
			continue
		}
		if !isFilterPattern(sel) {
			if resourceID != "" && !strings.Contains(sel, "-") {
				sel = resourceID + "-" + sel
			}
			if name, ok := ids.ResolveInstanceSelector(sel, resourceID, candidates); ok {
				add(name)
			}
			continue
		}
		re := compileInstancePattern(sel)
		if re == nil {
			continue
		}
		for _, c := range candidates {
			if matchInstancePattern(re, resourceID, c) {
				add(c.Name)
			}
		}
	}
	return out
}

// mergeResolvedInstances resolves selectors against newly discovered live
// candidates and appends any newly matched internal names to q.Instance
// without mutating an earlier backing array shared with a concurrent goroutine.
func (q *LogQuery) mergeResolvedInstances(selectors []string, resourceID string, candidates []ids.InstanceCandidate) {
	if len(selectors) == 0 {
		return
	}
	resolved := resolveInstanceSelectors(selectors, resourceID, candidates)
	var added []string
	for _, name := range resolved {
		if !slices.Contains(q.Instance, name) {
			added = append(added, name)
		}
	}
	if len(added) > 0 {
		q.Instance = append(slices.Clip(q.Instance), added...)
	}
}
