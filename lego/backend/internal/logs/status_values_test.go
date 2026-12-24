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
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// Render's /logs/values reads `statusCode` from the window's lines (w6/372):
// a one-minute window answers only its own codes, and a week all of them,
// sorted. Loki's label-values API lists every stream of the UTC days a window
// touches, and every stream its ingesters hold, so each code it lists is
// checked against the window's lines (lokiValuesInWindow).

// statusStream is one request line of web answering status at the instant at.
func statusStream(status string, at time.Time) fakeStream {
	l := requestStored("GET", status, "web.onbex.co", "/", "curl/8.5")
	return fakeStream{labels: l.labels, stamps: []int64{at.UnixNano()}, text: func(int64) string { return l.message }}
}

// window is the REST parameters of a read of [from, to].
func window(from, to time.Time) map[string]string {
	return map[string]string{"startTime": from.UTC().Format(time.RFC3339), "endTime": to.UTC().Format(time.RFC3339)}
}

// A day holding a 200 at noon, a 503 half an hour later and a 404 at one:
// the minute of the 503 answers it alone, a minute with no line none, and
// the day all three, sorted, on REST, GraphQL and MCP alike, where the index
// lists the day's three for any part of it.
func TestStatusCodeValuesAreTheWindowsOwnLines(t *testing.T) {
	day := orderDay(2)
	at := func(h, m int) time.Time {
		return day.Add(time.Duration(h)*time.Hour + time.Duration(m)*time.Minute + 10*time.Second)
	}
	f := newFrontendLoki(t, statusStream("200", at(12, 0)), statusStream("503", at(12, 30)), statusStream("404", at(13, 0)))
	svc := storeService(f, sampleApp("web"))

	minute := at(12, 30).Truncate(time.Minute)
	index, err := http.Get(f.srv.URL + "/loki/api/v1/label/status/values?" + url.Values{
		"query": {`{namespace="default", app="web"}`},
		"start": {strconv.FormatInt(minute.UnixNano(), 10)},
		"end":   {strconv.FormatInt(minute.Add(time.Minute).UnixNano(), 10)},
	}.Encode())
	if err != nil {
		t.Fatal(err)
	}
	var listed lokiLabelValuesResponse
	if err := json.NewDecoder(index.Body).Decode(&listed); err != nil || !slices.Equal(listed.Data, []string{"200", "404", "503"}) {
		t.Fatalf("the index lists %v for the minute (%v), want the day's three", listed.Data, err)
	}
	_ = index.Body.Close()

	whole := window(day, dayEnd(day))
	fiveHundreds := maps.Clone(whole)
	fiveHundreds["statusCode"] = "5xx"
	for _, tc := range []struct {
		name    string
		filters map[string]string
		want    []string
	}{
		{"the minute of the 503", window(minute, minute.Add(time.Minute)), []string{"503"}},
		{"a minute with no line", window(at(12, 45), at(12, 46)), []string{}},
		{"the hour from noon", window(at(12, 0).Truncate(time.Hour), at(12, 59)), []string{"200", "503"}},
		{"the day", whole, []string{"200", "404", "503"}},
		{"the day's 5xx", fiveHundreds, []string{"503"}},
	} {
		for surface, got := range valuesOnEverySurface(t, svc, LabelStatusCode, tc.filters) {
			if !slices.Equal(got, tc.want) {
				t.Errorf("%s on %s = %v, want %v", tc.name, surface, got, tc.want)
			}
		}
	}
}

// A check the store cannot answer fails the read with the store's outage,
// never drops the code it was checking.
func TestStatusCodeValuesFailWithAFailedCheck(t *testing.T) {
	day := orderDay(2)
	f := newFrontendLoki(t, statusStream("200", day.Add(12*time.Hour)), statusStream("503", day.Add(13*time.Hour)))
	f.rangeCode = map[int]int{2: http.StatusBadGateway}
	svc := storeService(f, sampleApp("web"))
	q := url.Values{"resource": {"web"}, "label": {LabelStatusCode}}
	for k, v := range window(day, dayEnd(day)) {
		q.Set(k, v)
	}
	rec := serveREST(svc, http.MethodGet, "/v1/logs/values?"+q.Encode())
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "log history is temporarily unavailable") {
		t.Errorf("a failed check answered %d %s, want the store's outage", rec.Code, rec.Body)
	}
}

// On the pinned Loki (BEX_TEST_LOKI_URL), whose ingester lists every stream
// it holds for any window ending within 3 hours of now: a one-minute window
// answers only its own code beside a window holding three, and a minute with
// no line none, on REST, GraphQL and MCP alike. A class filter, a second
// matcher on the label each check names, keeps its own.
func TestStatusCodeValuesOnThePinnedLoki(t *testing.T) {
	base := os.Getenv("BEX_TEST_LOKI_URL")
	if base == "" {
		testenv.Skip(t, "BEX_TEST_LOKI_URL not set")
	}
	base = strings.TrimRight(base, "/")
	name := fmt.Sprintf("w6-372-%d", time.Now().UnixNano())
	now := time.Now().Truncate(time.Second)
	request := func(status string, at time.Time) lokiPushLine {
		l := requestStored("GET", status, name+".onbex.co", "/", "curl/8.5")
		l.labels["app"] = name
		return lokiPushLine{labels: l.labels, at: at, line: l.message}
	}
	lokiPush(t, base, request("200", now.Add(-150*time.Second)), request("503", now.Add(-90*time.Second)), request("404", now.Add(-30*time.Second)))

	svc := newService(nil, sampleApp(name))
	svc.History = NewLokiSource(base, nil)
	svc.LabelValues = NewLokiLabelValuesSource(base, nil)
	read := func(from, to time.Time, filters map[string]string) map[string][]string {
		t.Helper()
		f := window(from, to)
		f["resource"] = name
		maps.Copy(f, filters)
		return valuesOnEverySurface(t, svc, LabelStatusCode, f)
	}
	all := []string{"200", "404", "503"}
	// The store indexes pushed lines within a moment; ask until they are in.
	for i := 0; ; i++ {
		if got := read(now.Add(-10*time.Minute), now, nil)["REST"]; slices.Equal(got, all) {
			break
		} else if i == 50 {
			t.Fatalf("the ten minutes = %v, want %v", got, all)
		}
		time.Sleep(100 * time.Millisecond)
	}
	for _, tc := range []struct {
		name     string
		from, to time.Time
		filters  map[string]string
		want     []string
	}{
		{"the ten minutes", now.Add(-10 * time.Minute), now, nil, all},
		{"the minute of the 503", now.Add(-2 * time.Minute), now.Add(-time.Minute), nil, []string{"503"}},
		{"a minute with no line", now.Add(-5 * time.Minute), now.Add(-4 * time.Minute), nil, []string{}},
		{"the ten minutes' 5xx", now.Add(-10 * time.Minute), now, map[string]string{"statusCode": "5xx"}, []string{"503"}},
	} {
		for surface, got := range read(tc.from, tc.to, tc.filters) {
			if !slices.Equal(got, tc.want) {
				t.Errorf("%s on %s = %v, want %v", tc.name, surface, got, tc.want)
			}
		}
	}
}
