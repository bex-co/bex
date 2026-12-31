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
	"context"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// request_labels.go reads the exact status and method of a request line where
// its stream's label stands for several (core.RequestStatusLabel,
// core.RequestMethodLabel): a filter, a discovery and a line's own labels all
// answer in the code and the method the line holds.

// The labels a json stage extracts a line's own code and method to.
const (
	lokiExactStatus = "request_status"
	lokiExactMethod = "request_method"
)

// requestLabelFilter is a status or method filter as LogQL.
type requestLabelFilter struct {
	// matcher is its stream matcher, "" when no stream is ruled out by label.
	matcher string
	// stage is the pipeline stage that reads the lines of a shared label for
	// their own value, "" when the labels alone answer the filter.
	stage string
}

// sharedLabel is a label value that stands for several values of a line, and
// whether the filter keeps some of them (any) and every one (all).
type sharedLabel struct {
	value    string
	any, all bool
}

// lokiRequestLabelFilters are q's method and status filters.
func lokiRequestLabelFilters(q LogQuery) []requestLabelFilter {
	var out []requestLabelFilter
	if methods := listedMethods(q.Method); len(methods) > 0 {
		negate := q.negates(LabelMethod)
		// No filter value but a listed method's own name rules on the label.
		named := !slices.ContainsFunc(methods, func(v string) bool {
			return core.RequestMethodLabel(v) == core.RequestOtherMethod
		})
		out = append(out, newRequestLabelFilter(LabelMethod, lokiExactMethod, core.RequestMethodField, methods, negate,
			[]sharedLabel{{value: core.RequestOtherMethod, any: negate || !named, all: negate && named}}))
	}
	if values := q.StatusCode; len(values) > 0 {
		negate := q.negates(LabelStatusCode)
		out = append(out, newRequestLabelFilter(LabelStatusCode, lokiExactStatus, core.RequestStatusField, values, negate, sharedStatuses(values, negate)))
	}
	return out
}

// listedMethods is values with a listed method in the spelling its label has,
// so `get` reads the GET streams alone and no line of the others. A request
// sent as `get` itself, a method of its own to HTTP, is under `other`, where a
// pattern (`/get/`) finds it.
func listedMethods(values []string) []string {
	out := slices.Clone(values)
	for i, v := range out {
		if upper := strings.ToUpper(v); core.RequestMethodLabel(upper) != core.RequestOtherMethod {
			out[i] = upper
		}
	}
	return out
}

// sharedStatuses are the class labels as a status filter reads them.
func sharedStatuses(values []string, negate bool) []sharedLabel {
	pattern, err := regexp.Compile(labelValuePattern(lokiLabelFor(LabelStatusCode), values))
	if err != nil {
		return nil // validate() refuses it before a read
	}
	var out []sharedLabel
	for i, class := range core.RequestStatusClasses() {
		s := sharedLabel{value: class, all: true}
		for n := (i + 1) * 100; n < (i+2)*100; n++ {
			code := strconv.Itoa(n)
			if core.RequestStatusLabel(code) != class {
				continue
			}
			if pattern.MatchString(code) != negate {
				s.any = true
			} else {
				s.all = false
			}
		}
		out = append(out, s)
	}
	return out
}

// newRequestLabelFilter renders the filter of label by values. The matcher
// also names each shared label some of whose values the filter keeps, and the
// stage then holds those streams' lines to the filter by the line's own field;
// a line under any other label is judged by that label alone, so a line that
// is no request line passes the stage.
func newRequestLabelFilter(label, exact, field string, values []string, negate bool, shared []sharedLabel) requestLabelFilter {
	name := lokiLabelFor(label)
	f := requestLabelFilter{matcher: labelMatcher(name, values, negate)}
	pattern, err := regexp.Compile(labelValuePattern(name, values))
	if err != nil {
		return f
	}
	named := slices.Clone(values)
	var inexact []string
	hidden := false
	for _, s := range shared {
		kept := pattern.MatchString(s.value) != negate
		if s.any && !kept {
			named, hidden = append(named, s.value), true
		}
		if (s.any || kept) && !s.all {
			inexact = append(inexact, s.value)
		}
	}
	extract := fmt.Sprintf(" | json %s=%q", exact, field)
	switch {
	case hidden && negate:
		// The filter's pattern matches a shared label itself (`x`), which a
		// negative matcher cannot let through: every line answers for itself.
		return requestLabelFilter{stage: extract + " | " + labelMatcher(exact, values, negate)}
	case hidden:
		f.matcher = labelMatcher(name, named, false)
	}
	if len(inexact) > 0 {
		f.stage = fmt.Sprintf("%s | %s!~%q or %s", extract, name, strings.Join(inexact, "|"), labelMatcher(exact, values, negate))
	}
	return f
}

// lokiRequestLabelStages are the pipeline stages of q's status and method
// filters.
func lokiRequestLabelStages(q LogQuery) string {
	var stages string
	for _, f := range lokiRequestLabelFilters(q) {
		stages += f.stage
	}
	return stages
}

// lokiExactStatuses is listed, the status labels with a line of q in
// [start, end], with each class label replaced by the codes its lines hold
// there, sorted.
func lokiExactStatuses(ctx context.Context, hc *http.Client, base, namespace string, q LogQuery, start, end time.Time, listed []string) ([]string, error) {
	classes := core.RequestStatusClasses()
	var out []string
	for _, v := range listed {
		if !slices.Contains(classes, v) {
			out = append(out, v)
			continue
		}
		codes, err := lokiClassStatuses(ctx, hc, base, namespace, q, start, end, v)
		if err != nil {
			return nil, err
		}
		out = append(out, codes...)
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

// lokiClassStatuses are the codes of the lines labelled class: those of the
// newest lokiValuesSample lines, then of the newest with a code not found yet,
// until a read comes back short. Each read finds a code more, of the class's
// hundred.
func lokiClassStatuses(ctx context.Context, hc *http.Client, base, namespace string, q LogQuery, start, end time.Time, class string) ([]string, error) {
	query := fmt.Sprintf("%s, %s=%q} | json %s=%q | %[4]s!=\"\"",
		strings.TrimSuffix(lokiSelectorFor(namespace, q), "}"), lokiLabelFor(LabelStatusCode), class, lokiExactStatus, core.RequestStatusField)
	var found []string
	for {
		read := query
		if len(found) > 0 {
			read += fmt.Sprintf(" | %s!~%q", lokiExactStatus, strings.Join(found, "|"))
		}
		lr, err := lokiNewestLines(ctx, hc, base, read+fmt.Sprintf(` | line_format "{{.%s}}"`, lokiExactStatus), q, start, end, lokiValuesSample)
		if err != nil {
			return nil, err
		}
		lines, known := 0, len(found)
		for _, st := range lr.Data.Result {
			for _, pair := range st.Values {
				lines++
				if len(pair) == 2 && !slices.Contains(found, pair[1]) {
					found = append(found, pair[1])
				}
			}
		}
		if lines < lokiValuesSample || len(found) == known {
			return found, nil
		}
	}
}
