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
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"text/template"
	"time"

	"github.com/klauspost/compress/snappy"
	"google.golang.org/protobuf/encoding/protowire"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// w22/m1206: the request-log recorder writes each minute's line counts and
// latency buckets, with the minute's marker, in one remote-write request, and
// only once every read of the minute has answered.

// decodeWriteRequest is the inverse of encodeWriteRequest, as Prometheus's
// receiver parses a prometheus.WriteRequest.
func decodeWriteRequest(t *testing.T, b []byte) []writeSample {
	t.Helper()
	fields := func(b []byte, each func(num protowire.Number, typ protowire.Type, b []byte) int) {
		for len(b) > 0 {
			num, typ, n := protowire.ConsumeTag(b)
			if n < 0 {
				t.Fatalf("bad tag: %v", protowire.ParseError(n))
			}
			b = b[n:]
			n = each(num, typ, b)
			if n < 0 {
				t.Fatalf("bad field %d: %v", num, protowire.ParseError(n))
			}
			b = b[n:]
		}
	}
	var out []writeSample
	fields(b, func(num protowire.Number, typ protowire.Type, b []byte) int {
		ts, n := protowire.ConsumeBytes(b)
		if num != 1 || typ != protowire.BytesType {
			t.Fatalf("WriteRequest field %d type %d, want timeseries (1, bytes)", num, typ)
		}
		s := writeSample{Labels: map[string]string{}}
		var names []string
		samples := 0
		fields(ts, func(num protowire.Number, typ protowire.Type, b []byte) int {
			v, n := protowire.ConsumeBytes(b)
			switch num {
			case 1:
				var name, value string
				fields(v, func(num protowire.Number, _ protowire.Type, b []byte) int {
					str, n := protowire.ConsumeString(b)
					if num == 1 {
						name = str
					} else {
						value = str
					}
					return n
				})
				names = append(names, name)
				s.Labels[name] = value
			case 2:
				samples++
				fields(v, func(num protowire.Number, _ protowire.Type, b []byte) int {
					if num == 1 {
						bits, n := protowire.ConsumeFixed64(b)
						s.Value = math.Float64frombits(bits)
						return n
					}
					ms, n := protowire.ConsumeVarint(b)
					s.TimestampMs = int64(ms)
					return n
				})
			default:
				t.Fatalf("TimeSeries field %d", num)
			}
			return n
		})
		if !slices.IsSorted(names) {
			t.Errorf("labels %v are not sorted by name, which the receiver requires", names)
		}
		if samples != 1 {
			t.Errorf("series %v carries %d samples, want 1", s.Labels, samples)
		}
		out = append(out, s)
		return n
	})
	return out
}

func TestEncodeWriteRequestRoundTrips(t *testing.T) {
	in := []writeSample{
		{Labels: map[string]string{"__name__": recordedMinuteSeries}, Value: 1, TimestampMs: 1797830400000},
		{Labels: map[string]string{"__name__": recordedLatencySeries, "namespace": "tea-a", "app": "web", "status": "200", "bucket": "0.25"}, Value: 0.5, TimestampMs: 1797830400000},
	}
	if got := decodeWriteRequest(t, encodeWriteRequest(in)); fmt.Sprint(got) != fmt.Sprint(in) {
		t.Fatalf("decoded %v, want %v", got, in)
	}
}

// fakeRecorderStores is a Loki answering the recorder's instant queries and a
// remote-write receiver keeping what it was sent.
type fakeRecorderStores struct {
	mu      sync.Mutex
	queries []string
	writes  [][]writeSample
	// answer is a query's vector result, or "" for a 500.
	answer func(query string) string
	// writeStatus is the receiver's answer; 0 means 204.
	writeStatus int
}

func (f *fakeRecorderStores) start(t *testing.T) (loki, write string) {
	lokiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("query")
		f.mu.Lock()
		f.queries = append(f.queries, q)
		f.mu.Unlock()
		body := f.answer(q)
		switch {
		case body == "":
			http.Error(w, "boom", http.StatusInternalServerError)
		case strings.HasPrefix(body, "series limit"):
			http.Error(w, "maximum number of series (500) reached for a single query; consider reducing query cardinality", http.StatusBadRequest)
		default:
			_, _ = io.WriteString(w, `{"status":"success","data":{"resultType":"vector","result":[`+body+`]}}`)
		}
	}))
	t.Cleanup(lokiSrv.Close)
	writeSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		raw, err := snappy.Decode(nil, body)
		if err != nil || r.Header.Get("Content-Encoding") != "snappy" || r.Header.Get("Content-Type") != "application/x-protobuf" {
			http.Error(w, "not a remote-write request", http.StatusBadRequest)
			return
		}
		f.mu.Lock()
		f.writes = append(f.writes, decodeWriteRequest(t, raw))
		status := f.writeStatus
		f.mu.Unlock()
		if status == 0 {
			status = http.StatusNoContent
		}
		w.WriteHeader(status)
	}))
	t.Cleanup(writeSrv.Close)
	return lokiSrv.URL, writeSrv.URL + "/api/v1/write"
}

func vectorSample(value string, labels ...string) string {
	var pairs []string
	for i := 0; i+1 < len(labels); i += 2 {
		pairs = append(pairs, fmt.Sprintf("%q:%q", labels[i], labels[i+1]))
	}
	return fmt.Sprintf(`{"metric":{%s},"value":[1797830400,%q]}`, strings.Join(pairs, ","), value)
}

// twoServices answers as a Loki holding one minute of two services' lines.
func twoServices(q string) string {
	switch {
	case q == recordedServicesQuery(""):
		return vectorSample("5", "namespace", "tea-a", "app", "web") + "," + vectorSample("1", "namespace", "tea-b", "app", "api")
	case q == recordedLinesQuery("tea-a", "web"):
		return vectorSample("4", "status", "200", "method", "GET") + "," + vectorSample("1", "status", "500", "method", "POST")
	case q == recordedLinesQuery("tea-b", "api"):
		return vectorSample("1", "status", "200", "method", "GET")
	case q == recordedLatencyQuery("tea-a", "web", ""):
		return vectorSample("3", "status", "200", "bucket", "0.25") + "," + vectorSample("1", "status", "200", "bucket", recordedNoLatency) + "," + vectorSample("1", "status", "500", "bucket", recordedOverflowBucket)
	case q == recordedLatencyQuery("tea-b", "api", ""):
		return vectorSample("1", "status", "200", "bucket", "0.0625")
	}
	return ""
}

func TestRecordMinuteWritesEveryServiceAndTheMarkerInOneRequest(t *testing.T) {
	f := &fakeRecorderStores{answer: twoServices}
	loki, write := f.start(t)
	end := time.Unix(1797830400, 0)
	if err := (&RequestLogRecorder{Loki: loki, Write: write}).RecordMinute(context.Background(), end); err != nil {
		t.Fatal(err)
	}
	if len(f.writes) != 1 {
		t.Fatalf("%d remote-write requests, want 1", len(f.writes))
	}
	got := map[string]float64{}
	for _, s := range f.writes[0] {
		if s.TimestampMs != end.UnixMilli() {
			t.Errorf("sample %v stamped %d, want the minute's end %d", s.Labels, s.TimestampMs, end.UnixMilli())
		}
		got[labelSetKey(s.Labels)] = s.Value
	}
	want := map[string]float64{}
	for _, s := range []writeSample{
		{Labels: map[string]string{"__name__": recordedMinuteSeries}, Value: 1},
		{Labels: map[string]string{"__name__": recordedLinesSeries, "namespace": "tea-a", "app": "web", "status": "200", "method": "GET"}, Value: 4},
		{Labels: map[string]string{"__name__": recordedLinesSeries, "namespace": "tea-a", "app": "web", "status": "500", "method": "POST"}, Value: 1},
		{Labels: map[string]string{"__name__": recordedLinesSeries, "namespace": "tea-b", "app": "api", "status": "200", "method": "GET"}, Value: 1},
		// The line without a latency is counted above but has no bucket.
		{Labels: map[string]string{"__name__": recordedLatencySeries, "namespace": "tea-a", "app": "web", "status": "200", "bucket": "0.25"}, Value: 3},
		{Labels: map[string]string{"__name__": recordedLatencySeries, "namespace": "tea-a", "app": "web", "status": "500", "bucket": recordedOverflowBucket}, Value: 1},
		{Labels: map[string]string{"__name__": recordedLatencySeries, "namespace": "tea-b", "app": "api", "status": "200", "bucket": "0.0625"}, Value: 1},
	} {
		want[labelSetKey(s.Labels)] = s.Value
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("wrote\n%v\nwant\n%v", got, want)
	}
}

func TestRecordMinuteReadsLatencyPerStatusPastLokisSeriesLimit(t *testing.T) {
	f := &fakeRecorderStores{answer: func(q string) string {
		switch q {
		case recordedLatencyQuery("tea-a", "web", ""):
			return "series limit"
		case recordedLatencyQuery("tea-a", "web", "200"):
			return vectorSample("3", "status", "200", "bucket", "0.25")
		case recordedLatencyQuery("tea-a", "web", "500"):
			return vectorSample("1", "status", "500", "bucket", "2")
		}
		return twoServices(q)
	}}
	loki, write := f.start(t)
	if err := (&RequestLogRecorder{Loki: loki, Write: write}).RecordMinute(context.Background(), time.Unix(1797830400, 0)); err != nil {
		t.Fatal(err)
	}
	var buckets []string
	for _, s := range f.writes[0] {
		if s.Labels["__name__"] == recordedLatencySeries && s.Labels["app"] == "web" {
			buckets = append(buckets, s.Labels["status"]+"/"+s.Labels["bucket"])
		}
	}
	slices.Sort(buckets)
	if want := []string{"200/0.25", "500/2"}; !slices.Equal(buckets, want) {
		t.Errorf("web's latency buckets %v, want %v read status by status", buckets, want)
	}
}

// w6/501: a service with several hosts is recorded by host too, under names no
// client chooses. One whose minute cannot be is marked as skipped, so that its
// hosts are read from Loki, and its other series are written all the same.
// TestRecordedSeriesOfAServiceAreBounded: a minute that would take a service
// past maxRecordedSeries, or whose lines Loki cannot count in one read, writes
// the service's skip marker in place of its series. The other services are
// recorded as ever, and so is that one once its earlier series have ended.
func TestRecordedSeriesOfAServiceAreBounded(t *testing.T) {
	var statuses []string
	linesRefused := false
	f := &fakeRecorderStores{answer: func(q string) string {
		switch {
		case q == recordedLinesQuery("tea-a", "web") && linesRefused:
			return "series limit"
		case q == recordedLatencyQuery("tea-a", "web", ""):
			var out []string
			for _, status := range statuses {
				for _, bound := range recordedLatencyBounds {
					out = append(out, vectorSample("1", "status", status, "bucket", recordedBucketName(bound)))
				}
			}
			return strings.Join(out, ",")
		}
		return twoServices(q)
	}}
	loki, write := f.start(t)
	r := &RequestLogRecorder{Loki: loki, Write: write}
	start := time.Unix(1797830400, 0)
	labels := []string{"0"}
	for code := 100; code <= 999; code++ {
		if label := core.RequestStatusLabel(strconv.Itoa(code)); !slices.Contains(labels, label) {
			labels = append(labels, label)
		}
	}
	// minute records the minute that many minutes after start and reports how
	// many series each service was written in, and whether web was skipped.
	minute := func(after int) (web, api int, skipped bool) {
		t.Helper()
		if err := r.RecordMinute(context.Background(), start.Add(time.Duration(after)*time.Minute)); err != nil {
			t.Fatal(err)
		}
		for _, s := range f.writes[len(f.writes)-1] {
			switch {
			case s.Labels["__name__"] == recordedSkippedSeries:
				skipped = s.Labels["namespace"] == "tea-a" && s.Labels["app"] == "web"
			case s.Labels["app"] == "web":
				web++
			case s.Labels["app"] == "api":
				api++
			}
		}
		return web, api, skipped
	}
	// Two line counts (twoServices), and a series per status and bucket.
	half := len(labels) / 2
	want := 2 + half*len(recordedLatencyBounds)

	statuses = labels[:half]
	if web, api, skipped := minute(0); web != want || api != 2 || skipped {
		t.Errorf("first minute: %d and %d series, skipped %v; want %d and 2", web, api, skipped, want)
	}
	statuses = labels[half:]
	if web, api, skipped := minute(1); web != 0 || api != 2 || !skipped {
		t.Errorf("a minute past the bound: %d and %d series, skipped %v; want the marker alone, and 2", web, api, skipped)
	}
	statuses = labels[:half]
	if web, _, skipped := minute(2); web != want || skipped {
		t.Errorf("a minute of the series it has: %d, skipped %v; want %d", web, skipped, want)
	}
	linesRefused = true
	if web, api, skipped := minute(3); web != 0 || api != 2 || !skipped {
		t.Errorf("a minute Loki cannot count: %d and %d series, skipped %v; want the marker alone, and 2", web, api, skipped)
	}
	linesRefused, statuses = false, labels[half:]
	if web, _, skipped := minute(2 + int(recordedSeriesSpan/time.Minute)); web != 2+(len(labels)-half)*len(recordedLatencyBounds) || skipped {
		t.Errorf("once the earlier series ended: %d series, skipped %v; want them all", web, skipped)
	}
	if n := len(r.written["tea-a/web"]); n > maxRecordedSeries {
		t.Errorf("the recorder holds %d series of one service, want at most %d", n, maxRecordedSeries)
	}
	f.answer = func(string) string { return " " }
	minute(3 + 2*int(recordedSeriesSpan/time.Minute))
	if len(r.written) != 0 {
		t.Errorf("the recorder still holds the series of %d services with no lines", len(r.written))
	}
}

func TestRecordMinuteByHost(t *testing.T) {
	const web, www = "web.example.com", "www.example.com"
	routed := func(hosts ...string) func(string) ([]string, error) {
		return func(app string) ([]string, error) {
			if app != "web" {
				return []string{"api.example.com"}, nil
			}
			return hosts, nil
		}
	}
	perHost := vectorSample("2", "status", "200", "request_host", web, "bucket", "0.25") + "," +
		vectorSample("1", "status", "200", "request_host", www, "bucket", "0.25") + "," +
		vectorSample("1", "status", "200", "request_host", www, "bucket", recordedNoLatency) + "," +
		vectorSample("1", "status", "500", "request_host", web, "bucket", recordedOverflowBucket)
	many := make([]string, maxRecordedHosts+1)
	for i := range many {
		many[i] = fmt.Sprintf("h%d.example.com", i)
	}
	byHost := map[string]float64{
		"lines 200 " + web: 2, "lines 200 " + www: 2, "lines 500 " + web: 1,
		"latency 200 " + web + " 0.25": 2, "latency 200 " + www + " 0.25": 1, "latency 500 " + web + " +Inf": 1,
		"skipped api": 1,
	}
	skipped := map[string]float64{"skipped web": 1, "skipped api": 1}
	for _, tc := range []struct {
		name  string
		hosts func(app string) ([]string, error)
		// asked are the hosts Loki may answer, and answer what it says.
		asked  []string
		answer string
		want   map[string]float64
	}{
		{"several hosts", routed(www, web), []string{web, www}, perHost, byHost},
		// Loki names no host of a line whose host is none of the service's.
		{"a host no route names", routed(www, web), []string{web, www}, perHost + "," + vectorSample("1", "status", "200", "bucket", "0.25"), skipped},
		{"a wildcard domain beside a host", routed("*.example.com", web), []string{web}, perHost, byHost},
		{"more series than Loki answers", routed(www, web), []string{web, www}, "series limit", skipped},
		{"one host", routed(web), nil, "", skipped},
		{"a wildcard domain alone", routed("*.example.com"), nil, "", skipped},
		{"more hosts than are recorded", routed(many...), nil, "", skipped},
		{"routes that cannot be read", func(string) ([]string, error) { return nil, errors.New("down") }, nil, "", skipped},
		{"no host lookup", nil, nil, "", map[string]float64{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeRecorderStores{answer: func(q string) string {
				if len(tc.asked) > 0 && q == recordedHostLatencyQuery("tea-a", "web", tc.asked) {
					return tc.answer
				}
				return twoServices(q)
			}}
			loki, write := f.start(t)
			r := &RequestLogRecorder{Loki: loki, Write: write}
			if tc.hosts != nil {
				r.Hosts = func(_ context.Context, _, app string) ([]string, error) { return tc.hosts(app) }
			}
			if err := r.RecordMinute(context.Background(), time.Unix(1797830400, 0)); err != nil {
				t.Fatal(err)
			}
			got, plain := map[string]float64{}, map[string]float64{}
			marked := false
			for _, s := range f.writes[0] {
				l := s.Labels
				switch l["__name__"] {
				case recordedHostLinesSeries:
					got[strings.Join([]string{"lines", l["status"], l["request_host"]}, " ")] = s.Value
				case recordedHostLatencySeries:
					got[strings.Join([]string{"latency", l["status"], l["request_host"], l["bucket"]}, " ")] = s.Value
				case recordedHostSkippedSeries:
					got["skipped "+l["app"]] = s.Value
				case recordedHostMinuteSeries:
					marked = true
				case recordedLatencySeries:
					plain[strings.Join([]string{l["app"], l["status"], l["bucket"]}, " ")] = s.Value
				}
			}
			if fmt.Sprint(got) != fmt.Sprint(tc.want) {
				t.Errorf("by host wrote %v, want %v", got, tc.want)
			}
			if marked != (tc.hosts != nil) {
				t.Errorf("the minute's marker by host written: %v", marked)
			}
			// The lines per bucket are the same whichever query read them.
			want := map[string]float64{"web 200 0.25": 3, "web 500 +Inf": 1, "api 200 0.0625": 1}
			if strings.HasPrefix(tc.name, "a host no route") {
				want["web 200 0.25"] = 4
			}
			if fmt.Sprint(plain) != fmt.Sprint(want) {
				t.Errorf("lines per bucket %v, want %v", plain, want)
			}
		})
	}
}

func TestRecordDue(t *testing.T) {
	base := time.Unix(1797830400, 0) // a minute boundary
	cases := []struct {
		name        string
		now         time.Time
		next        time.Time
		failQuery   string
		writeStatus int
		wantNext    time.Time
		wantWrites  []time.Time
	}{
		{
			name: "records every due minute in order",
			now:  base.Add(DefaultRequestLogRecordDelay + 2*time.Minute + 30*time.Second),
			next: base, wantNext: base.Add(3 * time.Minute),
			wantWrites: []time.Time{base, base.Add(time.Minute), base.Add(2 * time.Minute)},
		},
		{
			name: "a minute not yet Delay old waits",
			now:  base.Add(DefaultRequestLogRecordDelay - time.Second),
			next: base, wantNext: base,
		},
		{
			name:      "a failed read writes nothing and retries the minute",
			now:       base.Add(DefaultRequestLogRecordDelay + 2*time.Minute),
			next:      base,
			failQuery: recordedLatencyQuery("tea-b", "api", ""),
			wantNext:  base,
		},
		{
			name:        "a write the receiver refuses moves on",
			now:         base.Add(DefaultRequestLogRecordDelay + time.Minute),
			next:        base,
			writeStatus: http.StatusBadRequest,
			wantNext:    base.Add(2 * time.Minute),
			wantWrites:  []time.Time{base, base.Add(time.Minute)},
		},
		{
			name:        "a write that fails otherwise retries the minute",
			now:         base.Add(DefaultRequestLogRecordDelay + time.Minute),
			next:        base,
			writeStatus: http.StatusServiceUnavailable,
			wantNext:    base,
			wantWrites:  []time.Time{base},
		},
		{
			name: "minutes past their grace are skipped, never written; the rest are recorded",
			now:  base.Add(DefaultRequestLogRecordDelay + DefaultRequestLogRecordGrace + 2*time.Minute + 30*time.Second),
			next: base, wantNext: base.Add(DefaultRequestLogRecordGrace + 3*time.Minute),
			wantWrites: minutes(base.Add(3*time.Minute), base.Add(DefaultRequestLogRecordGrace+2*time.Minute)),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeRecorderStores{writeStatus: tc.writeStatus, answer: func(q string) string {
				if q == tc.failQuery {
					return ""
				}
				return twoServices(q)
			}}
			loki, write := f.start(t)
			r := &RequestLogRecorder{Loki: loki, Write: write, Now: func() time.Time { return tc.now }}
			if got := r.RecordDue(context.Background(), tc.next); !got.Equal(tc.wantNext) {
				t.Errorf("next = %s, want %s", got.UTC(), tc.wantNext.UTC())
			}
			var wrote []time.Time
			for _, w := range f.writes {
				for _, s := range w {
					if s.Labels["__name__"] == recordedMinuteSeries {
						wrote = append(wrote, time.UnixMilli(s.TimestampMs))
					}
				}
			}
			if fmt.Sprint(wrote) != fmt.Sprint(tc.wantWrites) {
				t.Errorf("wrote the minutes %v, want %v", wrote, tc.wantWrites)
			}
		})
	}
}

// minutes are the minute ends from first to last.
func minutes(first, last time.Time) []time.Time {
	var out []time.Time
	for m := first; !m.After(last); m = m.Add(time.Minute) {
		out = append(out, m)
	}
	return out
}

func TestRecordedLatencyTemplateMatchesBounds(t *testing.T) {
	if n := len(recordedLatencyBounds); n != 125 {
		t.Fatalf("%d latency bounds, want 125", n)
	}
	if lo, hi := recordedLatencyBounds[0], recordedLatencyBounds[len(recordedLatencyBounds)-1]; lo != 61035 || hi != 131072000000000 {
		t.Errorf("bounds run from %d to %d ns, want 61035 (2^-14 s) to 131072000000000 (2^17 s)", lo, hi)
	}
	for i := 1; i < len(recordedLatencyBounds); i++ {
		ratio := float64(recordedLatencyBounds[i]) / float64(recordedLatencyBounds[i-1])
		if math.Abs(ratio-recordedBucketRatio) > 1e-4 {
			t.Errorf("bound %d is %g times the one below it, want %g", i, ratio, recordedBucketRatio)
		}
	}
	// The template, as Loki runs it on each line, names the bucket of the
	// latency at each bound and either side of it.
	tmpl, err := template.New("bucket").Funcs(template.FuncMap{"int": strconv.Atoi}).Parse(recordedLatencyTemplate)
	if err != nil {
		t.Fatal(err)
	}
	bucket := func(latencyNs string) string {
		var b strings.Builder
		if err := tmpl.Execute(&b, map[string]string{"latency_ns": latencyNs}); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	for i, ns := range recordedLatencyBounds {
		above := recordedOverflowBucket
		if i+1 < len(recordedLatencyBounds) {
			above = recordedBucketName(recordedLatencyBounds[i+1])
		}
		for latency, want := range map[int64]string{ns - 1: recordedBucketName(ns), ns: recordedBucketName(ns), ns + 1: above} {
			if got := bucket(strconv.FormatInt(latency, 10)); got != want {
				t.Errorf("a latency of %d ns is in bucket %q, want %q", latency, got, want)
			}
		}
	}
	if zero, none := bucket("0"), bucket(""); zero != recordedBucketName(recordedLatencyBounds[0]) || none != recordedNoLatency {
		t.Errorf("latencies 0 and missing are in buckets %q and %q, want the first and %q", zero, none, recordedNoLatency)
	}
}
