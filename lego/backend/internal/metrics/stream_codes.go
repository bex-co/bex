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
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"k8s.io/apimachinery/pkg/util/validation"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// stream_codes.go reads from the request log what a metrics stream cannot take
// from the edge's counters: the codes that a series named by a class
// (core.RequestStatusLabel) stands for. Both reads take only the log's own
// class streams, so a service that answers no such code costs Loki a lookup in
// its index.

// StreamCodeRead is which request lines of one service a read takes.
type StreamCodeRead struct {
	Namespace, App string
	// Hosts are the names the service's routes serve, a wildcard domain's as
	// "*.<base>". A line counts under the one that served it, and a line for
	// any other name, which is what its client sent, under none.
	Hosts []string
	// The lines are those stamped in (From, To], both on whole seconds.
	From, To time.Time
	// Own are the codes read as themselves, any other as its class. Nil reads
	// every code as itself.
	Own []string
}

// StreamCodeValue is a read's value for one host and status code.
type StreamCodeValue struct {
	Host, Code string
	Value      float64
}

// ErrTooManyStreamCodes refuses a read of every code as itself whose answer
// would pass Loki's series limit.
var ErrTooManyStreamCodes = errors.New("too many status codes to read each as itself")

// streamCodeReads bounds the reads at Loki at once, over every workspace that
// streams: of the four queries Loki runs at a time, the rest stay for charts
// and logs.
const streamCodeReads = 2

// StreamCodes reads the request log in Loki for the metrics stream exporter.
type StreamCodes struct {
	loki  string
	hc    *http.Client
	slots chan struct{}
}

// NewStreamCodes reads the Loki at loki (BEX_LOKI_URL).
func NewStreamCodes(loki string, hc *http.Client) *StreamCodes {
	return &StreamCodes{loki: loki, hc: hc, slots: make(chan struct{}, streamCodeReads)}
}

// Requests counts the read's request lines.
func (s *StreamCodes) Requests(ctx context.Context, r StreamCodeRead) ([]StreamCodeValue, error) {
	return s.read(ctx, r, RequestMetricsRequest{Metric: MetricHTTPRequests})
}

// Latency is a quantile of the read's response times, in seconds. Own must
// name the codes.
func (s *StreamCodes) Latency(ctx context.Context, r StreamCodeRead, quantile float64) ([]StreamCodeValue, error) {
	return s.read(ctx, r, RequestMetricsRequest{Metric: MetricHTTPLatency, Quantile: quantile})
}

func (s *StreamCodes) read(ctx context.Context, r StreamCodeRead, req RequestMetricsRequest) ([]StreamCodeValue, error) {
	req.Namespace, req.App, req.GroupBy, req.lines = r.Namespace, r.App, groupByStatusHost, sharedLines
	req.Resolution = r.To.Sub(r.From)
	if req.Resolution < time.Second {
		return nil, fmt.Errorf("no whole second between %s and %s", r.From, r.To)
	}
	out, err := s.query(ctx, lokiRequestQueryFor(req, r.nameStage()), r.To)
	if !errors.Is(err, errLokiSeriesLimit) {
		return out, err
	}
	if r.Own == nil {
		return nil, ErrTooManyStreamCodes
	}
	// One host's codes are at most Own and the classes, well within the limit.
	out = nil
	for _, host := range r.Hosts {
		one, err := s.query(ctx, lokiRequestQueryFor(req, r.nameStage()+fmt.Sprintf(" | %s=%q", lokiLabelRequestHost, host)), r.To)
		if err != nil {
			return nil, err
		}
		out = append(out, one...)
	}
	return out, nil
}

// nameStage names each line's host by the route that served it, "" for none,
// and a code that is not one of Own by its class. It bounds what the answer
// holds, whatever hosts clients send and codes the service answers.
func (r StreamCodeRead) nameStage() string {
	var exact, wildcards []string
	for _, h := range r.Hosts {
		if len(validation.IsDNS1123Subdomain(h)) == 0 {
			exact = append(exact, h)
		} else if len(validation.IsWildcardDNS1123Subdomain(h)) == 0 {
			wildcards = append(wildcards, h)
		}
	}
	// The narrowest wildcard that covers a name serves it.
	slices.SortFunc(wildcards, func(a, b string) int { return cmp.Compare(len(b), len(a)) })
	host := fmt.Sprintf("{{ $h := lower .%s }}{{ if eq $h \"\" %s }}{{ $h }}", lokiLabelRequestHost, templateStrings(exact))
	for _, w := range wildcards {
		host += fmt.Sprintf("{{ else if hasSuffix %q $h }}%s", strings.TrimPrefix(w, "*"), w)
	}
	stage := fmt.Sprintf(" | label_format %s=`%s{{ end }}`", lokiLabelRequestHost, host)
	if r.Own != nil {
		stage += fmt.Sprintf(" | label_format status=`{{ if eq .status \"\" %s }}{{ .status }}{{ else }}{{ trunc 1 .status }}xx{{ end }}`", templateStrings(r.Own))
	}
	return stage
}

func (s *StreamCodes) query(ctx context.Context, logql string, at time.Time) ([]StreamCodeValue, error) {
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	vector, err := lokiInstantVector(ctx, s.hc, s.loki, logql, at)
	if err != nil {
		return nil, err
	}
	var out []StreamCodeValue
	for _, v := range vector {
		host, code := v.Labels[lokiLabelRequestHost], v.Labels["status"]
		if host != "" && core.RequestStatusInLine(code) {
			out = append(out, StreamCodeValue{Host: host, Code: code, Value: v.Value})
		}
	}
	return out, nil
}
