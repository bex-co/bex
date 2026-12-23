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

package egressquery

import (
	"bytes"
	"context"
	"errors"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// memoryHours is a HourStore that lives as long as a test.
type memoryHours struct {
	mu      sync.Mutex
	answers map[string]map[time.Time]string // by query
	reads   int
	fail    error
}

func newMemoryHours() *memoryHours { return &memoryHours{answers: map[string]map[time.Time]string{}} }

func (m *memoryHours) EgressHours(_ context.Context, query string, first, last time.Time) (map[time.Time]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.reads++
	if m.fail != nil {
		return nil, m.fail
	}
	out := maps.Clone(m.answers[query])
	maps.DeleteFunc(out, func(end time.Time, _ string) bool { return end.Before(first) || end.After(last) })
	return out, nil
}

func (m *memoryHours) SaveEgressHours(ctx context.Context, query string, answers map[time.Time]string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := errors.Join(m.fail, ctx.Err()); err != nil {
		return err
	}
	if m.answers[query] == nil {
		m.answers[query] = map[time.Time]string{}
	}
	maps.Copy(m.answers[query], answers)
	return nil
}

// roundTrip is an http.RoundTripper that is one function.
type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// w27/008: a rollout starts every Reader empty. One over a store another has
// filled asks Prometheus only for the hours the store lacks.
func TestAnEmptyReaderAsksOnlyForTheHoursTheStoreLacks(t *testing.T) {
	month := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	specs := App("srv-one", []string{"r@kubernetes"}, true)
	prom := newHourlyServer(t)
	store := newMemoryHours()
	const step = 240
	// read is one page's reads at an instant: the month and a chart since then.
	read := func(reader *Reader, at time.Time) (hours, instants int) {
		t.Helper()
		reader.now = func() time.Time { return at }
		for _, spec := range specs {
			bytes, _, err := reader.MonthToDate(context.Background(), spec, month, at)
			if want := 1000 * float64(at.Sub(month)/time.Hour); err != nil || bytes != want {
				t.Errorf("%s month to %s = %v bytes, %v, want %v", spec.Source, at, bytes, err, want)
			}
			sent, err := reader.Increases(context.Background(), spec, month, at, step)
			if want := int(at.Sub(month)/time.Second)/step + 1; err != nil || len(sent) != want {
				t.Errorf("%s chart to %s = %d points, %v, want %d", spec.Source, at, len(sent), err, want)
			}
		}
		asked, instants := prom.take()
		return len(asked), instants
	}
	started := func() *Reader {
		reader := NewReader(prom.URL, prom.Client())
		reader.Store = store
		return reader
	}

	// Twenty minutes into an hour, a chart has five points of it.
	const inProgress, perHour = 20 * 60 / step, 2 + hourSeconds/step // the bytes, the health and the chart's points
	at := month.Add(82*time.Hour + 20*time.Minute)
	if hours, _ := read(started(), at); hours <= len(specs)*82*perHour {
		t.Errorf("the first read of all asked for %d answers, want every ended hour's", hours)
	}
	if hours, instants := read(started(), at); hours != len(specs)*inProgress || instants != len(specs) {
		t.Errorf("an empty Reader asked for %d points and %d instants, want only each source's hour in progress", hours, instants)
	}
	restarted := started()
	if hours, _ := read(restarted, at.Add(3*time.Hour)); hours != len(specs)*(3*perHour+inProgress) {
		t.Errorf("an empty Reader three hours later asked for %d answers, want %d: the hours nobody had read", hours, len(specs)*(3*perHour+inProgress))
	}
	// A Reader that holds the hours does not ask the store for them again.
	store.reads = 0
	read(restarted, at.Add(3*time.Hour+time.Minute))
	if store.reads != 0 {
		t.Errorf("a poll read the store %d times, want none", store.reads)
	}
}

// An hour is stored when it is kept: once no scrape can still add to it.
func TestReaderStoresAnHourOnlyOnceItSettled(t *testing.T) {
	prom := newHourlyServer(t)
	store := newMemoryHours()
	reader := NewReader(prom.URL, prom.Client())
	reader.Store = store
	spec := App("srv-one", []string{"r@kubernetes"}, false)[0]
	month := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	hour := month.Add(5 * time.Hour)
	for _, c := range []struct {
		after time.Duration
		want  int
	}{{29 * time.Second, 4}, {30 * time.Second, 5}} {
		at := hour.Add(c.after)
		reader.now = func() time.Time { return at }
		if _, _, err := reader.MonthToDate(context.Background(), spec, month, at); err != nil {
			t.Fatal(err)
		}
		for _, query := range []string{Billed(spec, hourSeconds), wholeHourTerms(spec)} {
			if got := len(store.answers[query]); got != c.want {
				t.Errorf("%s after the hour, the store holds %d hours, want %d", c.after, got, c.want)
			}
		}
	}
}

// The store is a cache: without it, or with an answer in it no longer
// readable, a read is as it was before there was one.
func TestAReadOutlivesItsStore(t *testing.T) {
	prom := newHourlyServer(t)
	store := newMemoryHours()
	spec := App("srv-one", []string{"r@kubernetes"}, false)[0]
	month := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	at := month.Add(5*time.Hour + time.Minute)
	read := func(what string, wantHours int) {
		t.Helper()
		reader := NewReader(prom.URL, prom.Client())
		reader.Store = store
		bytes, _, err := reader.MonthToDate(context.Background(), spec, month, at)
		if err != nil || bytes != 5000 {
			t.Errorf("%s: %v bytes, %v, want 5000", what, bytes, err)
		}
		if hours, _ := prom.take(); len(hours) != wantHours {
			t.Errorf("%s: asked for %d ended hours, want %d", what, len(hours), wantHours)
		}
	}
	store.fail = errors.New("bex-db is away")
	read("a store that is away", 2*5)
	store.fail = nil
	read("the store is back, empty", 2*5)
	store.answers[Billed(spec, hourSeconds)][month.Add(2*time.Hour)] = `{"a":"format of another version"}`
	read("one answer unreadable", 1)
	read("the unreadable answer replaced", 0)
}

// A page left while it loads keeps what Prometheus had already answered.
func TestAReadStoresItsHoursWhenItsRequestHasGone(t *testing.T) {
	prom := newHourlyServer(t)
	store := newMemoryHours()
	ctx, leave := context.WithCancel(context.Background())
	reader := NewReader(prom.URL, &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		resp, err := prom.Client().Transport.RoundTrip(r)
		if err != nil {
			return nil, err
		}
		body, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		resp.Body = io.NopCloser(bytes.NewReader(body))
		leave()
		return resp, err
	})})
	reader.Store = store
	if _, err := reader.hours(ctx, "bytes", hourSeconds, hourSeconds, 5*hourSeconds); err != nil {
		t.Fatal(err)
	}
	if ctx.Err() == nil || len(store.answers["bytes"]) != 5 {
		t.Errorf("the store holds %d hours of a request that has gone, want 5", len(store.answers["bytes"]))
	}
}

func TestAStoredHourIsTheHourPrometheusAnswered(t *testing.T) {
	up := newTermSeries(map[string]string{termLabel: termUp, "instance": "10.0.0.1:9100", "pod": "a"})
	replaced := newTermSeries(map[string]string{termLabel: termUp, "instance": "10.0.0.1:9100", "pod": "b"})
	total := newTermSeries(nil)
	if *up == *replaced {
		t.Fatal("two pods at one address are one series")
	}
	series := map[termSeries]*termSeries{}
	for _, answer := range [][]termSample{
		nil,
		{{up, 240}, {replaced, 12}},
		{{total, 0}, {total, 0.1 + 0.2}, {total, 13207111056.951542}, {total, 5e-324}, {total, 1.7976931348623157e308}},
	} {
		encoded, err := encodeHour(answer)
		if err != nil {
			t.Fatal(err)
		}
		got, err := decodeHour(encoded, series)
		if err != nil || !slices.EqualFunc(got, answer, func(a, b termSample) bool { return *a.series == *b.series && a.value == b.value }) {
			t.Errorf("%s = %v, %v, want %v", encoded, got, err, answer)
		}
	}
	if len(series) != 3 {
		t.Errorf("three hours of three series share %d of them", len(series))
	}
}

// refusingHours fails every read of ended hours, so a Reader over it answers
// from its store or not at all.
func refusingHours(client *http.Client) *http.Client {
	return &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, "/query_range") {
			return nil, errors.New("Prometheus was asked for an ended hour the store holds")
		}
		return client.Transport.RoundTrip(r)
	})}
}
