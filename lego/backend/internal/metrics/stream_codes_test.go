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
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// TestStreamCodesOnLoki reads, on the pinned Loki (BEX_TEST_LOKI_URL), request
// lines as the shipper labels them: each class line once under its own code
// and the route that served it, by the window's bounds, and with a list of
// codes any other one under its class, however many the service answered.
func TestStreamCodesOnLoki(t *testing.T) {
	base := os.Getenv("BEX_TEST_LOKI_URL")
	if base == "" {
		testenv.Skip(t, "BEX_TEST_LOKI_URL not set")
	}
	ns := fmt.Sprintf("w6529-%d", time.Now().UnixNano())
	to := time.Now().Add(-2 * time.Minute).Truncate(time.Second)
	from := to.Add(-90 * time.Second)
	hc := &http.Client{Timeout: 10 * time.Second}
	type stream struct {
		Stream map[string]string `json:"stream"`
		Values [][2]string       `json:"values"`
	}
	var streams []stream
	add := func(app string, at time.Time, host string, code int, duration time.Duration) {
		line, _ := json.Marshal(map[string]any{"RequestHost": host, "RequestPath": "/", "RequestMethod": "GET", "DownstreamStatus": code, "Duration": duration})
		streams = append(streams, stream{
			Stream: map[string]string{"namespace": ns, "app": app, "type": "request", "status": core.RequestStatusLabel(strconv.Itoa(code)), "method": "GET"},
			Values: [][2]string{{strconv.FormatInt(at.UnixNano(), 10), string(line)}},
		})
	}
	mid := from.Add(30 * time.Second)
	add("web", from, "api.example.com", 406, time.Second) // the window before has it
	add("web", from.Add(1), "api.example.com", 406, 100*time.Millisecond)
	add("web", mid, "API.example.com", 406, 300*time.Millisecond)
	add("web", to, "api.example.com", 520, 200*time.Millisecond)
	add("web", to.Add(1), "api.example.com", 406, time.Second) // and the one after
	add("web", mid, "api.example.com", 404, time.Second)       // the counters name it
	add("web", mid, "a.shop.example.com", 418, time.Second)
	add("web", mid, "a.eu.shop.example.com", 418, time.Second)
	add("web", mid, "elsewhere.example.org", 418, time.Second) // no route of the service
	add("other", mid, "api.example.com", 406, time.Second)
	unlisted := 0
	for code := 100; code <= 999; code++ {
		if core.RequestStatusInLine(strconv.Itoa(code)) {
			add("teapots", mid, "api.example.com", code, time.Second)
			unlisted++
		}
	}
	body, _ := json.Marshal(map[string]any{"streams": streams})
	resp, err := hc.Post(strings.TrimRight(base, "/")+"/loki/api/v1/push", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("push: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		t.Fatalf("push: HTTP %d", resp.StatusCode)
	}

	source := NewStreamCodes(base, hc)
	read := StreamCodeRead{Namespace: ns, App: "web", Hosts: []string{"*.shop.example.com", "api.example.com", "*.eu.shop.example.com"}, From: from, To: to}
	check := func(name string, got []StreamCodeValue, err error, want ...StreamCodeValue) {
		t.Helper()
		slices.SortFunc(got, func(a, b StreamCodeValue) int {
			return cmp.Or(cmp.Compare(a.Host, b.Host), cmp.Compare(a.Code, b.Code))
		})
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("%s = %v, %v, want %v", name, got, err, want)
		}
	}
	ctx := context.Background()
	for deadline := time.Now().Add(15 * time.Second); ; time.Sleep(200 * time.Millisecond) {
		if got, err := source.Requests(ctx, read); err == nil && len(got) >= 4 || time.Now().After(deadline) {
			break
		}
	}
	got, err := source.Requests(ctx, read)
	check("every code as itself", got, err,
		StreamCodeValue{"*.eu.shop.example.com", "418", 1}, StreamCodeValue{"*.shop.example.com", "418", 1},
		StreamCodeValue{"api.example.com", "406", 2}, StreamCodeValue{"api.example.com", "520", 1})
	read.Own = []string{"406", "418"}
	got, err = source.Requests(ctx, read)
	check("two codes as themselves", got, err,
		StreamCodeValue{"*.eu.shop.example.com", "418", 1}, StreamCodeValue{"*.shop.example.com", "418", 1},
		StreamCodeValue{"api.example.com", "406", 2}, StreamCodeValue{"api.example.com", "5xx", 1})
	read.Hosts = []string{"api.example.com"}
	got, err = source.Latency(ctx, read, 0.99)
	check("latency", got, err, StreamCodeValue{"api.example.com", "406", 0.298}, StreamCodeValue{"api.example.com", "5xx", 0.2})

	read.App, read.Own = "teapots", nil
	if got, err := source.Requests(ctx, read); !errors.Is(err, ErrTooManyStreamCodes) {
		t.Errorf("%d codes as themselves = %d series, %v, want ErrTooManyStreamCodes", unlisted, len(got), err)
	}
	read.Own = []string{"406", "777"}
	got, err = source.Requests(ctx, read)
	sum := 0.0
	for _, v := range got {
		sum += v.Value
	}
	if err != nil || len(got) != 11 || sum != float64(unlisted) {
		t.Errorf("two of %d codes as themselves = %v, %v, want them and nine classes", unlisted, got, err)
	}
}

// Past Loki's series limit with a list of codes, each host is read on its own.
func TestStreamCodesReadAHostAtATimePastTheSeriesLimit(t *testing.T) {
	var queries []string
	loki := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("query")
		queries = append(queries, q)
		i := strings.LastIndex(q, `| request_host="`)
		if i < 0 {
			http.Error(w, "maximum number of series (500) reached for a single query", http.StatusBadRequest)
			return
		}
		host, _, _ := strings.Cut(q[i+len(`| request_host="`):], `"`)
		_, _ = fmt.Fprintf(w, `{"status":"success","data":{"resultType":"vector","result":[{"metric":{"request_host":%q,"status":"4xx"},"value":[1,"3"]}]}}`, host)
	}))
	defer loki.Close()
	now := time.Unix(1_800_000_000, 0)
	read := StreamCodeRead{Namespace: "tea-a", App: "web", Hosts: []string{"a.example.com", "b.example.com"}, From: now.Add(-time.Minute), To: now, Own: []string{"406"}}
	got, err := NewStreamCodes(loki.URL, http.DefaultClient).Requests(context.Background(), read)
	if want := []StreamCodeValue{{"a.example.com", "4xx", 3}, {"b.example.com", "4xx", 3}}; err != nil || !slices.Equal(got, want) {
		t.Errorf("read = %v, %v, want %v", got, err, want)
	}
	for _, q := range queries {
		if !strings.Contains(q, `{namespace="tea-a", app="web", type="request", status=~"[1-9]xx"}`) || !strings.Contains(q, "[60s]") {
			t.Errorf("a read takes more than the class streams of the window: %s", q)
		}
	}
	read.To = read.From
	if _, err := NewStreamCodes(loki.URL, http.DefaultClient).Requests(context.Background(), read); err == nil {
		t.Error("an empty window was read")
	}
}
