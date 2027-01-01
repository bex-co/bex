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

package objectgw

import (
	"context"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/bex-co/bex/lego/backend/internal/objectstorage"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// sentBytes flushes the meter and is what it has reported in all.
func (e *gwEnv) sentBytes() int64 {
	e.t.Helper()
	if err := e.handler.Meter.Flush(e.t.Context()); err != nil {
		e.t.Fatal(err)
	}
	e.reports.mu.Lock()
	defer e.reports.mu.Unlock()
	var n int64
	for _, batch := range e.reports.batches {
		n += batch[e.bucket.WorkspaceID]
	}
	return n
}

func (e *gwEnv) counter(origin responseOrigin) float64 {
	return testutil.ToFloat64(e.handler.Metrics.responseBytes.WithLabelValues(string(origin)))
}

func (e *gwEnv) requests(result requestResult) float64 {
	return testutil.ToFloat64(e.handler.Metrics.requests.WithLabelValues(string(result)))
}

// TestTheBytesOutOfARequestAreCountedExactly: what the visitor received, from
// Wasabi or from the cache, whole or partial, and nothing for a HEAD, a 304 or an
// error.
func TestTheBytesOutOfARequestAreCountedExactly(t *testing.T) {
	e := newGW(t)
	small := randomBytes(t, 3000)
	big := randomBytes(t, CacheMaxObjectBytes+777)
	e.put("small", small, objectstorage.ObjectHeaders{})
	e.put("big", big, objectstorage.ObjectHeaders{})

	step := func(name string, rec *httptest.ResponseRecorder, wasabi, cache int) {
		t.Helper()
		if int(e.counter(originWasabi)) != wasabi || int(e.counter(originCache)) != cache {
			t.Errorf("%s: counted wasabi %v and cache %v, want %d and %d (answered %d with %d bytes)",
				name, e.counter(originWasabi), e.counter(originCache), wasabi, cache, rec.Code, rec.Body.Len())
		}
		if got := int(e.sentBytes()); got != wasabi+cache {
			t.Errorf("%s: the meter reported %d, want %d", name, got, wasabi+cache)
		}
	}
	step("a miss, filled into the cache", e.do(http.MethodGet, "/small"), 3000, 0)
	step("a cache hit", e.do(http.MethodGet, "/small"), 3000, 3000)
	step("a ranged read of a cached object goes to the store", e.do(http.MethodGet, "/small", "Range", "bytes=0-99"), 3100, 3000)
	step("a streamed object", e.do(http.MethodGet, "/big"), 3100+len(big), 3000)
	step("a ranged stream", e.do(http.MethodGet, "/big", "Range", "bytes=10-19"), 3110+len(big), 3000)
	etag := e.do(http.MethodGet, "/small").Header().Get("ETag") // another hit: +3000 cache
	step("a 304", e.do(http.MethodGet, "/small", "If-None-Match", etag), 3100+len(big)+10, 6000)
	step("a HEAD", e.do(http.MethodHead, "/big"), 3100+len(big)+10, 6000)
	step("a 404", e.do(http.MethodGet, "/nope"), 3100+len(big)+10, 6000)
	step("a 405", e.do(http.MethodPost, "/small"), 3100+len(big)+10, 6000)
	step("a refused 416", e.do(http.MethodGet, "/big", "Range", "bytes=999999999-"), 3100+len(big)+10, 6000)

	for result, want := range map[requestResult]float64{resultOK: 6, resultNotModified: 1, resultNotFound: 1, resultMethodNotAllowed: 1, resultRangeNotSatisfiable: 1} {
		if e.requests(result) < want {
			t.Errorf("requests{result=%s} = %v, want at least %v", result, e.requests(result), want)
		}
	}
}

func TestTheMeterReportsPerWorkspaceAndKeepsWhatFailed(t *testing.T) {
	reporter := &flakyReporter{}
	m := NewMeter(reporter)
	m.Add("tea-a", 100)
	m.Add("tea-b", 50)
	m.Add("tea-a", 25)
	m.Add("", 999)     // no workspace: nothing to attribute
	m.Add("tea-c", 0)  // nothing sent
	m.Add("tea-c", -5) // never negative
	reporter.fail = true
	if err := m.Flush(context.Background()); err == nil {
		t.Fatal("a failed report should be an error")
	}
	m.Add("tea-a", 5)
	reporter.fail = false
	if err := m.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := map[string]int64{}
	for _, batch := range reporter.batches {
		for ws, n := range batch {
			got[ws] += n
		}
	}
	if len(got) != 2 || got["tea-a"] != 130 || got["tea-b"] != 50 {
		t.Errorf("reported %v, want tea-a 130 and tea-b 50: a failed report is kept, not lost or doubled", reporter.batches)
	}
	sent := len(reporter.batches)
	if err := m.Flush(context.Background()); err != nil || len(reporter.batches) != sent {
		t.Errorf("an empty flush reported again: %v %v", err, reporter.batches)
	}
}

type flakyReporter struct {
	fail    bool
	batches []map[string]int64
}

func (f *flakyReporter) Report(_ context.Context, _ string, _ time.Time, counts map[string]int64) error {
	if f.fail {
		return errors.New("bex-api is unreachable")
	}
	f.batches = append(f.batches, maps.Clone(counts))
	return nil
}

// TestAReportWhoseAnswerWasLostIsBilledOnce: bex-api writes the report and the
// gateway hears an error, so it sends the report again. The workspace is billed
// for what it sent, once, on both meters.
func TestAReportWhoseAnswerWasLostIsBilledOnce(t *testing.T) {
	a := newAPI(t, testBaseDomain)
	m := NewMeter(&HTTPReporter{APIClient{URL: a.server.URL, Token: testToken}})
	m.Add(a.ws, 1000)
	a.sink.loseAnswers = true
	if err := m.Flush(t.Context()); err == nil {
		t.Fatal("a report bex-api answered with an error was taken as delivered")
	}
	a.sink.loseAnswers = false
	m.Add(a.ws, 24)
	if err := m.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if billed, reading := a.sink.billed(a.ws), a.sink.total(a.ws); billed != 1024 || reading != 1024 {
		t.Errorf("billed %d and read %d bytes, want 1024 of each", billed, reading)
	}
}

// TestAReportCountsInTheHourItsBytesWereSent: a report that waited for bex-api
// over the turn of a month still counts in the month before.
func TestAReportCountsInTheHourItsBytesWereSent(t *testing.T) {
	a := newAPI(t, testBaseDomain)
	m := NewMeter(&HTTPReporter{APIClient{URL: a.server.URL, Token: testToken}})
	december := time.Date(2026, 12, 31, 23, 59, 0, 0, time.UTC)
	m.now = func() time.Time { return december }
	m.Add(a.ws, 4000)
	a.sink.fail = errors.New("database is down")
	if err := m.Flush(t.Context()); err == nil {
		t.Fatal("a report that was not written was taken as delivered")
	}
	a.sink.fail = nil
	m.now = func() time.Time { return december.Add(2 * time.Minute) }
	m.Add(a.ws, 500)
	if err := m.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	got := map[time.Time]int64{}
	for _, d := range a.sink.deltas {
		if d.Kind == store.UsageKindEgressBytes {
			got[d.Window] += d.Quantity
		}
	}
	if len(got) != 2 || got[december.Truncate(time.Hour)] != 4000 || got[december.Truncate(time.Hour).Add(time.Hour)] != 500 {
		t.Errorf("billed %v, want 4000 in December's last hour and 500 in January's first", got)
	}
}

func TestTheHTTPReporterPostsTheCountsWithTheBearer(t *testing.T) {
	hour := time.Date(2026, 12, 31, 23, 0, 0, 0, time.UTC)
	var gotAuth, gotReceipt, gotHour, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth, gotReceipt, gotHour = r.Header.Get("Authorization"), r.Header.Get(ReceiptHeader), r.Header.Get(HourHeader)
		raw, _ := io.ReadAll(r.Body)
		gotBody = string(raw)
		if r.Method != http.MethodPost || r.URL.Path != EgressPath {
			http.Error(w, "wrong route", http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(`{"accepted":1}`))
	}))
	defer srv.Close()
	rep := &HTTPReporter{APIClient{URL: srv.URL, Token: "t0ken"}}
	if err := rep.Report(context.Background(), "r1", hour, map[string]int64{"tea-a": 42}); err != nil {
		t.Fatal(err)
	}
	if gotAuth != "Bearer t0ken" || gotReceipt != "r1" || gotHour != "2026-12-31T23:00:00Z" || gotBody != `{"bytes":{"tea-a":42}}` {
		t.Errorf("sent %q %q %q %q", gotAuth, gotReceipt, gotHour, gotBody)
	}
	srv.Close()
	if err := rep.Report(context.Background(), "r1", hour, map[string]int64{"tea-a": 1}); err == nil {
		t.Error("an unreachable bex-api should be an error")
	}
}
