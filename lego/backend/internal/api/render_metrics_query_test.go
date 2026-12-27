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

package api

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/metrics"
)

// w6/419: every REST /metrics read reads its query through the composed
// server as Render's live reads do (read 2026-12-26 on the reference
// account, read-only). A value is unescaped once with the query and again
// piece by piece between its commas, so `%2B` reads as a space and `%252B` as
// a `+`, and an escape that does not unescape either time answers `invalid
// query string: invalid URL escape "%zz"` before everything else.
// http-latency splits its quantile at the commas, reads NaN as a percentile
// no series has, and answers the series of each quantile in the query's
// order, a repeated one's again, with no label naming it. bex leaves out of
// each sentence a value not made of an id's characters (ADR006).
func TestRenderMetricsReadQueryAndQuantilesAsRendersLiveRead(t *testing.T) {
	const (
		badEscape        = "invalid query string: invalid URL escape"
		outOfRange       = "quantile must be between 0 and 1"
		badText          = "invalid query parameter: text must be valid UTF-8 and must not contain NUL"
		nowhere          = "srv-c185th5c2rvvnhbfiltg"
		nowhereDatastore = "dpg-c185th5c2rvvnhbfilug"
	)
	unparsed := func(field, input string) string {
		return "invalid filter parameter: could not parse input " + input + " for field " + field
	}
	hidden := func(field string) string {
		return "invalid filter parameter: could not parse input for field " + field
	}

	var mu sync.Mutex
	var reads []float64
	m := newRenderMetricsArgumentServer(t, func(_ context.Context, req metrics.RequestMetricsRequest) ([]metrics.MetricSeries, error) {
		mu.Lock()
		defer mu.Unlock()
		reads = append(reads, req.Quantile)
		return []metrics.MetricSeries{{Unit: "seconds", Points: []metrics.MetricPoint{{Timestamp: currentHour().Format("2006-01-02T15:04:05Z"), Value: req.Quantile}}}}, nil
	})

	// An escape that does not unescape, in a name or a value, once or twice,
	// answers first on every read: before a statusCode or a window that does
	// not parse, a parameter the read does not declare and a read that names
	// nothing.
	walked := 0
	for path, item := range renderMetricsReads(t) {
		walked++
		metric := "/v1" + path + "?"
		resource := nowhere
		if renderMetricsDatastorePaths[path] {
			resource = nowhereDatastore
		}
		named := renderMetricsScope(item) + "=" + resource
		for _, bad := range []string{"foo=%25zz", "foo%zz=1", "quantile=%zz", "foo=0.5%25", "foo=1&bar=a,%25", "startTime=bogus&endTime=%25zz", "statusCode=abc&foo=%25zz", "foo=1;bar=%zz"} {
			m.refuses(metric+bad, http.StatusBadRequest, badEscape)
			m.refuses(metric+named+"&"+bad, http.StatusBadRequest, badEscape)
		}
		// `;` separates pairs beside `&` (w6/430).
		for _, query := range []string{named + ";foo=1", "foo=1;" + named, named + ";foo", "limit=1;foo=1"} {
			m.refuses(metric+query, http.StatusBadRequest, "invalid filter parameter: foo is not a valid field")
		}
		// A resource escaped twice reads as the one it names.
		if path != "/metrics/filters/path" {
			extra := ""
			if path == "/metrics/http-latency" {
				extra = "&quantile=0.5"
			}
			m.refuses(metric+renderMetricsScope(item)+"="+strings.Replace(resource, "-", "%252D", 1)+extra, http.StatusNotFound, "not found: "+resource)
		}
	}
	if walked != 25 {
		t.Errorf("walked %d /metrics reads, want the 25 bex serves", walked)
	}
	// A bex /metrics path Render has none of reads its query so too.
	m.refuses("/v1/metrics/db-connections?resource="+nowhereDatastore+"&foo=%25zz", http.StatusBadRequest, badEscape)
	m.refuses("/v1/metrics/db-connections?foo=1;resource="+nowhereDatastore, http.StatusNotFound, "not found: "+nowhereDatastore)
	// A piece that unescapes to text no store can hold answers bex's text
	// guard, as the same text escaped once does.
	m.refuses("/v1/metrics/http-latency?resource="+m.web+"&quantile=%2500", http.StatusBadRequest, badText)

	latency := "/v1/metrics/http-latency?resource=" + nowhere + "&quantile="
	// `%2B` reads as a space and `%252B` as a `+`: on quantile, startTime,
	// resolutionSeconds and statusCode alike.
	for query, want := range map[string]string{
		latency + "%2B0.5":                      hidden("quantile"),
		latency + "%2BInf":                      hidden("quantile"),
		latency + "%2BNaN":                      hidden("quantile"),
		latency + "0.5&resolutionSeconds=%2B60": hidden("resolutionSeconds"),
		latency + "0.5&statusCode=%2B200":       hidden("statusCode"),
		latency + "0.5&startTime=" + m.start.Format("2006-01-02T15:04:05") + "%2B00:00": hidden("startTime"),
		// A comma escaped twice separates nothing: the piece holding it
		// does not parse.
		latency + "0.5%252C0.9": hidden("quantile"),
		latency + "0.5&startTime=" + m.start.Format("2006-01-02T15:04:05Z") + "%252C" + m.end.Format("2006-01-02T15:04:05Z"): hidden("startTime"),
		"/v1/metrics/http-requests?resource=" + nowhere + "&aggregateBy=host%252CstatusCode":                                 "field aggregateBy has invalid value",
	} {
		m.refuses(query, http.StatusBadRequest, want)
	}
	for _, query := range []string{
		latency + "%252B0.5",
		latency + "%252D0",
		latency + "0.5&resolutionSeconds=%252B60",
		latency + "0.5&statusCode=%252B200",
		latency + "0.5;quantile=0.9;",
		latency + "0.5;resolutionSeconds=60&;",
		"/v1/metrics/http-requests?resource=" + nowhere + "&statusCode=%252B200",
		"/v1/metrics/http-requests?resource=" + nowhere + "&aggregateBy=host%2CstatusCode",
	} {
		m.refuses(query, http.StatusNotFound, "not found: "+nowhere)
	}

	// quantile splits at its commas, escaped once or not, each piece judged
	// as one value is; NaN reads, in any case, beside another or alone.
	for _, quantile := range []string{"0.5,0.9", "0.5%2C0.9", "0.9,0.5&quantile=0.5", "0.5,0.5", "-0,1", "NaN", "nan", "NAN", "NaN,NaN", "NaN&quantile=0.5", "0.5,NaN"} {
		m.refuses(latency+quantile, http.StatusNotFound, "not found: "+nowhere)
	}
	for quantile, want := range map[string]string{
		"0.5,2": outOfRange, "2,0.5": outOfRange, "NaN,2": outOfRange, "2,NaN": outOfRange, "0.5,Inf": outOfRange,
		"abc,0.5": unparsed("quantile", "abc"), "0.5,abc": unparsed("quantile", "abc"), "2,abc": unparsed("quantile", "abc"),
		"0.5,": unparsed("quantile", ""), ",0.5": unparsed("quantile", ""), "0.5,,0.9": unparsed("quantile", ""),
	} {
		m.refuses(latency+quantile, http.StatusBadRequest, want)
	}
	m.refuses(latency+"0.5;quantile=2", http.StatusBadRequest, outOfRange)
	m.refuses(latency+"0.5;startTime=bogus", http.StatusBadRequest, unparsed("startTime", "bogus"))
	// NaN alone still answers the window's order, the instance and a missing
	// resource as any quantile does.
	m.refuses("/v1/metrics/http-latency?resource="+m.web+"&quantile=NaN"+m.inverted, http.StatusBadRequest, "end time must be after start time")
	m.refuses("/v1/metrics/http-latency?resource="+m.web+"&quantile=NaN&instance=bogus", http.StatusBadRequest, "invalid filter for query name")
	m.refuses("/v1/metrics/http-latency?quantile=NaN", http.StatusBadRequest, "must specify at least one required filter")

	// The series: those of each quantile named, in the query's order, a
	// repeated one's again and NaN's none, each labelled with its resource
	// alone. Each distinct quantile is read once.
	type series struct {
		Labels []struct{ Field, Value string } `json:"labels"`
		Values []struct {
			Value float64 `json:"value"`
		} `json:"values"`
	}
	answer := func(quantile string) (string, []float64) {
		t.Helper()
		mu.Lock()
		reads = nil
		mu.Unlock()
		status, _, body := m.read("/v1/metrics/http-latency?resource=" + m.web + "&quantile=" + quantile)
		if status != http.StatusOK {
			t.Fatalf("quantile=%s = %d %s, want 200", quantile, status, body)
		}
		var got []series
		if err := json.Unmarshal([]byte(body), &got); err != nil {
			t.Fatalf("quantile=%s: %v in %s", quantile, err, body)
		}
		var values []string
		for _, s := range got {
			if fmt.Sprint(s.Labels) != fmt.Sprintf("[{resource %s}]", m.web) || len(s.Values) != 1 {
				t.Errorf("quantile=%s: series %+v, want one point labelled with its resource alone", quantile, s)
				continue
			}
			values = append(values, fmt.Sprint(s.Values[0].Value))
		}
		mu.Lock()
		defer mu.Unlock()
		slices.Sort(reads)
		return strings.Join(values, " "), slices.Clone(reads)
	}
	for quantile, want := range map[string]struct {
		values string
		reads  string
	}{
		"0.9,0.5&quantile=0.5&quantile=NaN": {"0.9 0.5 0.5", "[0.5 0.9]"},
		"0.5%2C0.9":                         {"0.5 0.9", "[0.5 0.9]"},
		"0.99,0,1":                          {"0.99 0 1", "[0 0.99 1]"},
		"0.9;quantile=0.5":                  {"0.9 0.5", "[0.5 0.9]"},
		"0.5":                               {"0.5", "[0.5]"},
		"NaN,0.5":                           {"0.5", "[0.5]"},
		"NaN":                               {"", "[]"},
		"nan&quantile=NAN":                  {"", "[]"},
	} {
		values, reads := answer(quantile)
		if values != want.values || fmt.Sprint(reads) != want.reads {
			t.Errorf("quantile=%s = series [%s] after reads %v, want [%s] after %s", quantile, values, reads, want.values, want.reads)
		}
	}
}

// w6/431: http-latency reads any number of quantiles, as Render's live reads
// did (2026-12-27: 1,500 distinct ones, 5,000 copies of 0.5), where bex
// refused more than 10 distinct ones. Past 10 they are all computed from one
// read of the lines per latency bucket. What bounds them is the points they
// would answer, 1,100,000, repeats included.
func TestRenderMetricsLatencyReadsAnyNumberOfQuantiles(t *testing.T) {
	var mu sync.Mutex
	var reads []string
	m := newRenderMetricsArgumentServer(t, func(_ context.Context, req metrics.RequestMetricsRequest) ([]metrics.MetricSeries, error) {
		mu.Lock()
		defer mu.Unlock()
		at := currentHour().Format("2006-01-02T15:04:05Z")
		if !req.LatencyBuckets {
			reads = append(reads, fmt.Sprint(req.Quantile))
			return []metrics.MetricSeries{{Unit: "seconds", Points: []metrics.MetricPoint{{Timestamp: at, Value: req.Quantile}}}}, nil
		}
		// One line of up to 0.5 s and one of up to 2 s.
		reads = append(reads, "buckets")
		var out []metrics.MetricSeries
		for _, bucket := range []string{"0.5", "2"} {
			out = append(out, metrics.MetricSeries{Labels: map[string]string{"bucket": bucket}, Points: []metrics.MetricPoint{{Timestamp: at, Value: 1}}})
		}
		return out, nil
	})
	distinct := func(n int) []float64 {
		out := make([]float64, n)
		for i := range out {
			out[i] = float64(i) / 10_000
		}
		return out
	}
	copies := func(n int, quantile float64) []float64 {
		out := make([]float64, n)
		for i := range out {
			out[i] = quantile
		}
		return out
	}
	latency := "/v1/metrics/http-latency?resource=" + m.web
	target := func(base string, quantiles []float64) string {
		var list []string
		for _, quantile := range quantiles {
			list = append(list, strconv.FormatFloat(quantile, 'g', -1, 64))
		}
		return base + "&quantile=" + strings.Join(list, ",")
	}
	day := "&startTime=" + m.end.Add(-24*time.Hour).Format("2006-01-02T15:04:05Z") + "&endTime=" + m.end.Format("2006-01-02T15:04:05Z")

	for _, tc := range []struct {
		name      string
		base      string
		quantiles []float64
		reads     int    // how many reads of the store
		read      string // what each asks for, when they are not percentiles
	}{
		{"ten distinct", latency, distinct(10), 10, ""},
		{"eleven distinct", latency, distinct(11), 1, "buckets"},
		{"Render's 1,500 distinct", latency, distinct(1_500), 1, "buckets"},
		{"Render's 5,000 copies", latency, copies(5_000, 0.5), 1, ""},
		{"the last of an hour's points", latency, copies(18_333, 1), 1, ""},
		{"the last of a day's points", latency + day, distinct(763), 1, "buckets"},
	} {
		mu.Lock()
		reads = nil
		mu.Unlock()
		status, _, body := m.read(target(tc.base, tc.quantiles))
		var got []struct {
			Labels []struct{ Field, Value string } `json:"labels"`
			Values []struct {
				Value float64 `json:"value"`
			} `json:"values"`
		}
		if err := json.Unmarshal([]byte(body), &got); err != nil || status != http.StatusOK {
			t.Errorf("%s = %d %.300s, want 200", tc.name, status, body)
			continue
		}
		mu.Lock()
		if len(reads) != tc.reads || tc.read != "" && reads[0] != tc.read {
			t.Errorf("%s made the reads %v, want %d %s", tc.name, reads, tc.reads, tc.read)
		}
		mu.Unlock()
		if len(got) != len(tc.quantiles) {
			t.Errorf("%s answered %d series, want %d, one for each named", tc.name, len(got), len(tc.quantiles))
			continue
		}
		for i, s := range got {
			want := tc.quantiles[i]
			if tc.read == "buckets" {
				// Between the two lines, each in the middle of its bucket.
				lo, hi := 0.5*math.Pow(2, -0.125), 2*math.Pow(2, -0.125)
				want = lo*(1-want) + hi*want
			}
			if fmt.Sprint(s.Labels) != fmt.Sprintf("[{resource %s}]", m.web) || len(s.Values) != 1 || math.Abs(s.Values[0].Value-want) > 1e-6 {
				t.Errorf("%s: series %d is %+v, want %g labelled with its resource alone", tc.name, i, s, want)
				break
			}
		}
	}

	// One quantile more answers bex's bound, before the 404 of a resource that
	// exists nowhere, as every argument's refusal does, and before any store
	// is read.
	mu.Lock()
	reads = nil
	mu.Unlock()
	const pastHour = "bad request: 18334 quantiles over this window and step answer 1100040 points; the limit is 1100000 — raise resolutionSeconds or name fewer quantiles"
	const pastDay = "bad request: 764 quantiles over this window and step answer 1100160 points; the limit is 1100000 — raise resolutionSeconds or name fewer quantiles"
	const nowhere = "srv-c185th5c2rvvnhbfiltg"
	m.refuses(target(latency, copies(18_334, 1)), http.StatusBadRequest, pastHour)
	m.refuses(target("/v1/metrics/http-latency?resource="+nowhere, copies(18_334, 1)), http.StatusBadRequest, pastHour)
	m.refuses(target(latency+day, distinct(764)), http.StatusBadRequest, pastDay)
	mu.Lock()
	defer mu.Unlock()
	if len(reads) != 0 {
		t.Errorf("a refused read asked the store for %v", reads)
	}
}
