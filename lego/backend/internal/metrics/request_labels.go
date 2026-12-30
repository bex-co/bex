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

package metrics

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// request_labels.go answers a request read in each line's own status code and
// method where its stream's label stands for several (core.RequestStatusLabel,
// core.RequestMethodLabel). A breakdown by either is two reads: the streams
// whose label is the value itself, from the recorded series or by label as
// ever, and, when the window has any, the streams of a shared label, line by
// line. A status filter that names a code of a class label is one read of both
// kinds of stream, line by line.
//
// Traefik's own counters name an answer's code by the same labels and have no
// line to read, so what is read from them alone names a class. A metrics stream
// takes the codes from the lines (stream_codes.go).

// requestLines is which of a service's request streams a read by status code
// or method covers.
type requestLines int

const (
	allLines    requestLines = iota
	exactLines               // the streams whose label is the value itself
	sharedLines              // the streams whose label stands for several values
)

// The labels a json stage extracts a line's own code and method to.
const (
	lokiOwnStatus = "request_status"
	lokiOwnMethod = "request_method"
)

// brokenDownLabel is the request label a breakdown names, "" for none: a
// host is no label of a stream.
func brokenDownLabel(groupBy string) string {
	switch lokiGroupLabel(groupBy) {
	case "status", "status, " + lokiLabelRequestHost:
		return "status"
	case "method":
		return "method"
	}
	return ""
}

// labelMatchers are the matchers, in LogQL and PromQL alike, that narrow the
// request labels to the read's status filter and to its lines.
func (req RequestMetricsRequest) labelMatchers() []string {
	var out []string
	if pattern, _ := statusLabelPattern(req.StatusCodes); pattern != "" {
		out = append(out, fmt.Sprintf("status=~%q", pattern))
	}
	label := brokenDownLabel(req.GroupBy)
	if req.lines == allLines || label == "" {
		return out
	}
	op, shared := "!~", core.RequestStatusClassPattern
	if req.lines == sharedLines {
		op = "=~"
	}
	if label == "method" {
		shared = core.RequestOtherMethod
	}
	return append(out, fmt.Sprintf("%s%s%q", label, op, shared))
}

// statusLabelPattern is a status filter as a pattern of the `status` label,
// and as one of a line's own code when a label the first names stands for
// more codes than the filter does, else "".
func statusLabelPattern(statusCodes []string) (label, own string) {
	own = codesMatcher(statusCodes)
	codes, err := normalizeStatusCodeFilters(statusCodes)
	if err != nil {
		return own, ""
	}
	patterns := make([]string, len(codes))
	var classes []string
	for i, code := range codes {
		patterns[i] = statusCodePattern(code)
		if class := core.RequestStatusLabel(code); class != code && !slices.Contains(classes, class) {
			classes = append(classes, class)
		}
	}
	// A class shorthand (`4xx`) is its own label, and its pattern matches it.
	if len(classes) == 0 {
		return own, ""
	}
	return "^(" + strings.Join(append(patterns, classes...), "|") + ")$", own
}

// readsOwnValues reports whether the read takes a line's code or method from
// the line, which the recorded series cannot answer.
func (req RequestMetricsRequest) readsOwnValues() bool {
	_, own := statusLabelPattern(req.StatusCodes)
	return own != "" || req.lines == sharedLines
}

// ownValueStages are what a read that takes the values from the line adds to
// its pipeline: the json fields, the status filter on the line's own code, and
// the breakdown's label set to the line's own value.
func (req RequestMetricsRequest) ownValueStages() (fields []string, filter, relabel string) {
	if !req.readsOwnValues() {
		return nil, "", ""
	}
	label := brokenDownLabel(req.GroupBy)
	_, code := statusLabelPattern(req.StatusCodes)
	if code != "" {
		filter = fmt.Sprintf("%s=~%q", lokiOwnStatus, code)
	}
	if code != "" || label == "status" {
		fields = append(fields, fmt.Sprintf("%s=%q", lokiOwnStatus, core.RequestStatusField))
	}
	switch label {
	case "status":
		relabel = " | label_format status=" + lokiOwnStatus
	case "method":
		fields = append(fields, fmt.Sprintf("%s=%q", lokiOwnMethod, core.RequestMethodField))
		relabel = " | label_format method=" + lokiOwnMethod
	}
	return fields, filter, relabel
}

// readByOwnValue answers a breakdown by status code or method, reading the
// streams of a shared label beside the others when the window has any.
func readByOwnValue(ctx context.Context, req RequestMetricsRequest, hc *http.Client, loki string, read RequestMetricsSource) ([]MetricSeries, error) {
	exact, shared := req, req
	exact.lines, shared.lines = exactLines, sharedLines
	var byLabel, byLine []MetricSeries
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() (err error) {
		byLabel, err = read(gctx, exact)
		return err
	})
	g.Go(func() error {
		found, err := hasRequestStreams(gctx, shared, hc, loki)
		if err != nil || !found {
			return err
		}
		byLine, err = read(gctx, shared)
		return err
	})
	if err := g.Wait(); err != nil {
		return nil, err
	}
	if len(byLine) == 0 {
		return byLabel, nil
	}
	if req.Metric == MetricHTTPLatency && !req.LatencyBuckets {
		// Counts add up; two percentiles do not. A code has both only in the
		// bucket in which the shipper began to label it by its class.
		read := map[string]bool{}
		for _, s := range byLine {
			for _, p := range s.Points {
				read[labelSetKey(s.Labels)+p.Timestamp] = true
			}
		}
		for i, s := range byLabel {
			byLabel[i].Points = slices.DeleteFunc(s.Points, func(p MetricPoint) bool { return read[labelSetKey(s.Labels)+p.Timestamp] })
		}
	}
	return addByLabels(append(byLabel, byLine...)), nil
}

// hasRequestStreams reports whether Loki's index lists a stream req reads in
// its window.
func hasRequestStreams(ctx context.Context, req RequestMetricsRequest, hc *http.Client, loki string) (bool, error) {
	u := fmt.Sprintf("%s/loki/api/v1/label/status/values?%s", loki, url.Values{
		"query": {lokiRequestSelector(req.Namespace, req.App, req.labelMatchers()...)},
		"start": {strconv.FormatInt(req.Start.UnixNano(), 10)},
		"end":   {strconv.FormatInt(req.End.Add(time.Nanosecond).UnixNano(), 10)},
	}.Encode())
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return false, err
	}
	resp, err := hc.Do(r)
	if err != nil {
		return false, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return false, lokiStatusError(resp)
	}
	var values struct {
		Data []string `json:"data"`
	}
	if err := core.DecodeUpstreamJSON(resp.Body, &values); err != nil {
		return false, fmt.Errorf("decode loki response: %w", err)
	}
	return len(values.Data) > 0, nil
}

// ownStatusCodes are the codes that values, the `code` labels of a service's
// counters, stand for: a code itself, and in place of a class the codes req's
// request lines hold under it. A class stays where the log holds none or does
// not answer.
func (s *Service) ownStatusCodes(ctx context.Context, values []string, req HTTPFilterValuesRequest) []string {
	classes := core.RequestStatusClasses()
	if s.HTTPFilterValuesSource == nil || !slices.ContainsFunc(values, func(v string) bool { return slices.Contains(classes, v) }) {
		return values
	}
	req.lines = sharedLines
	got, err := s.HTTPFilterValuesSource(ctx, req)
	if err != nil {
		log.Printf("metrics: status codes of %s/%s by class only: %v", req.Namespace, req.App, err)
		return values
	}
	named := func(v string) bool {
		return slices.ContainsFunc(got.StatusCodes, func(code string) bool { return core.RequestStatusLabel(code) == v })
	}
	return append(slices.DeleteFunc(slices.Clone(values), named), got.StatusCodes...)
}
