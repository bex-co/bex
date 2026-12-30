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

package metricsstream

import (
	"cmp"
	"context"
	"errors"
	"log"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/metrics"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// codes.go sends a request's own status code where the edge's counters name
// its class (w6/529, ADR129 D12a). The class's series is never sent: its codes'
// requests are counted from the request log, which holds each one's code and
// is what every other request metric reads.
//
// A stream's sums are cumulative, so a code's count must hold every line once
// and never go down. It is the lines up to a point in time, counted once and
// kept in the control plane's database, and every line since, counted anew
// each time it is sent. Lines are only ever added to the log, so the second
// part can take in one that arrives late, and grows into the first when the
// point moves up. An exporter that restarts goes on from the same row. When
// the log or the database does not answer, the codes are left out of that
// push, and the next one that can be read holds what they missed.

// RequestLines reads the lines of the codes a class stands for
// (metrics.StreamCodes).
type RequestLines interface {
	Requests(ctx context.Context, r metrics.StreamCodeRead) ([]metrics.StreamCodeValue, error)
	Latency(ctx context.Context, r metrics.StreamCodeRead, quantile float64) ([]metrics.StreamCodeValue, error)
}

// CodeTotals keeps the requests counted for a service between pushes.
type CodeTotals interface {
	GetMetricsStreamCodes(ctx context.Context, workspaceID, serviceID string) (store.MetricsStreamCodes, error)
	PutMetricsStreamCodes(ctx context.Context, workspaceID, serviceID string, in store.MetricsStreamCodes) (bool, error)
}

const (
	// codeFirstLookback is how far back a service's lines are counted when it
	// has no totals. The edge's series is read within a minute or two of the
	// first request it counts, which must not be missed.
	codeFirstLookback = time.Hour
	// codeSettleDelay is how long a line may take to reach the log and still
	// be counted: the log away for 25 minutes, and the log shipper's longest
	// wait of 5 before it tries again. Each push counts the lines of about as
	// long anew.
	codeSettleDelay = 30 * time.Minute
	// codeSettleEvery is how often the totals take in the lines past it.
	codeSettleEvery = 5 * time.Minute
	// codeMaxWindow bounds one read of lines not yet in the totals, after the
	// exporter, the log or the database was away.
	codeMaxWindow = 2 * time.Hour
	// codeLogRetention is how long the log keeps a line (720h, loki.yaml).
	codeLogRetention = 30 * 24 * time.Hour
	// codeReadBudget is how long into a push the log is read for its codes, so
	// that a slow log does not hold up every other metric.
	codeReadBudget = 20 * time.Second
	// maxOwnCodes is how many unregistered codes of a service are sent as
	// themselves. A service chooses its codes, up to 871 of them beside the
	// listed ones; any later one is sent as its class.
	maxOwnCodes = 20
)

// registeredCodes are the codes HTTP defines that label no request series by
// themselves. They are always sent as themselves.
var registeredCodes = func() []string {
	var out []string
	for n := 100; n <= 999; n++ {
		if code := strconv.Itoa(n); http.StatusText(n) != "" && core.RequestStatusInLine(code) {
			out = append(out, code)
		}
	}
	return out
}()

// serviceCodes reads one service's codes for one push.
type serviceCodes struct {
	e           *Exporter
	workspaceID string
	svc         Workload
	hosts       []string
	now         time.Time
	// logUntil ends the push's reads of the log (codeReadBudget).
	logUntil time.Time
	// totals are the service's as last read or written; read says that this
	// push's requests were counted, so its latencies may be read.
	totals store.MetricsStreamCodes
	read   bool
}

func (e *Exporter) newServiceCodes(workspaceID string, svc Workload, logUntil time.Time) *serviceCodes {
	hosts := slices.Compact(slices.Sorted(maps.Values(svc.RouterHost)))
	return &serviceCodes{e: e, workspaceID: workspaceID, svc: svc, hosts: hosts, now: e.now().Truncate(time.Second), logUntil: logUntil}
}

// requests counts the service's requests by host and code.
func (c *serviceCodes) requests(ctx context.Context) ([]Point, error) {
	var err error
	if c.totals, err = c.e.CodeTotals.GetMetricsStreamCodes(ctx, c.workspaceID, c.svc.ID); err != nil {
		return nil, err
	}
	switch oldest := c.now.Add(-codeLogRetention); {
	case c.totals.Through.IsZero():
		c.totals.Through = c.now.Add(-codeFirstLookback)
	case c.totals.Through.Before(oldest):
		c.totals.Through = oldest
	}
	for settled := c.now.Add(-codeSettleDelay); settled.Sub(c.totals.Through) >= codeSettleEvery; {
		through := settled
		if next := c.totals.Through.Add(codeMaxWindow); next.Before(settled) {
			through = next
		}
		if c.totals.Totals, _, err = c.count(ctx, through); err != nil {
			return nil, err
		}
		c.totals.Through = through
		if err := c.save(ctx); err != nil {
			return nil, err
		}
	}
	counted, named, err := c.count(ctx, c.now)
	if err != nil {
		return nil, err
	}
	if named {
		// Before a code is sent: the next push must name the same ones.
		if err := c.save(ctx); err != nil {
			return nil, err
		}
	}
	c.read = true
	var out []Point
	for _, host := range slices.Sorted(maps.Keys(counted)) {
		for _, code := range slices.Sorted(maps.Keys(counted[host])) {
			out = append(out, Point{Attrs: httpAttrs("", host, code), Value: counted[host][code]})
		}
	}
	return out, nil
}

// count is the totals with the lines stamped after them, through to, of the
// hosts the service still serves. named reports that the codes it sends as
// themselves have changed.
func (c *serviceCodes) count(ctx context.Context, to time.Time) (counted map[string]map[string]float64, named bool, err error) {
	var lines []metrics.StreamCodeValue
	if !c.totals.Closed {
		lines, err = c.e.RequestLines.Requests(ctx, c.window(c.totals.Through, to, nil))
		if errors.Is(err, metrics.ErrTooManyStreamCodes) {
			c.totals.Closed, named = true, true
		}
	}
	if c.totals.Closed {
		lines, err = c.e.RequestLines.Requests(ctx, c.window(c.totals.Through, to, c.ownCodes()))
	}
	if err != nil {
		return nil, false, err
	}
	counted = map[string]map[string]float64{}
	for _, host := range c.hosts {
		if codes := c.totals.Totals[host]; codes != nil {
			counted[host] = maps.Clone(codes)
		}
	}
	// The codes a service answers most are the first to be named.
	slices.SortFunc(lines, func(a, b metrics.StreamCodeValue) int {
		return cmp.Or(cmp.Compare(b.Value, a.Value), cmp.Compare(a.Code, b.Code))
	})
	for _, l := range lines {
		if !slices.Contains(registeredCodes, l.Code) && !slices.Contains(c.totals.Codes, l.Code) {
			if c.totals.Closed {
				l.Code = core.RequestStatusLabel(l.Code)
			} else {
				c.totals.Codes, named = append(c.totals.Codes, l.Code), true
				c.totals.Closed = len(c.totals.Codes) >= maxOwnCodes
			}
		}
		if counted[l.Host] == nil {
			counted[l.Host] = map[string]float64{}
		}
		counted[l.Host][l.Code] += l.Value
	}
	return counted, named, nil
}

// latency is one quantile of the last streamed window by host and code.
func (c *serviceCodes) latency(ctx context.Context, quantile string) ([]Point, error) {
	if !c.read {
		return nil, nil // the requests' failure is already told
	}
	q, err := strconv.ParseFloat(quantile, 64)
	if err != nil {
		return nil, err
	}
	values, err := c.e.RequestLines.Latency(ctx, c.window(c.now.Add(-metrics.StreamHTTPWindow), c.now, c.ownCodes()), q)
	if err != nil {
		return nil, err
	}
	out := make([]Point, 0, len(values))
	for _, v := range values {
		out = append(out, Point{Attrs: httpAttrs(quantile, v.Host, v.Code), Value: v.Value})
	}
	return out, nil
}

func (c *serviceCodes) ownCodes() []string {
	return slices.Concat(registeredCodes, c.totals.Codes)
}

func (c *serviceCodes) window(from, to time.Time, own []string) metrics.StreamCodeRead {
	return metrics.StreamCodeRead{Namespace: c.svc.App.Namespace, App: c.svc.App.Name, Hosts: c.hosts, From: from, To: to, Own: own}
}

func (c *serviceCodes) save(ctx context.Context) error {
	ok, err := c.e.CodeTotals.PutMetricsStreamCodes(ctx, c.workspaceID, c.svc.ID, c.totals)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("another exporter counted the same requests")
	}
	c.totals.Rev++
	return nil
}

// codePoints are the points of q for the codes the edge names by class, none
// when they could not be read.
func (e *Exporter) codePoints(ctx context.Context, c *serviceCodes, q metrics.StreamQuery) []Point {
	ctx, cancel := context.WithDeadline(ctx, c.logUntil)
	defer cancel()
	var pts []Point
	var err error
	if q.Cumulative {
		pts, err = c.requests(ctx)
	} else {
		pts, err = c.latency(ctx, q.Quantile)
	}
	if err != nil {
		e.Metrics.failure("codes")
		log.Printf("metrics-exporter: workspace %s service %s: status codes of %s: %v", c.workspaceID, c.svc.ID, q.Name, err)
	}
	return pts
}

// httpAttrs are the attributes of an HTTP series; quantile is empty but for a
// latency.
func httpAttrs(quantile, host, code string) []Attr {
	attrs := []Attr{{"host", host}, {"status_code", code}}
	if quantile != "" {
		attrs = append([]Attr{{"quantile", quantile}}, attrs...)
	}
	return attrs
}
