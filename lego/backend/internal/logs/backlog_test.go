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
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// backlogFixture is web's pod web-1, which logged "line 1" to "line 153" a
// second apart up to a second before the tail opened and "live 1" and "live 2"
// after it, and a store that has ingested lines 1 to 150 only: the last three
// are still on their way when the tail opens.
type backlogFixture struct {
	opened time.Time
	store  *frontendLoki
	srv    string

	mu    sync.Mutex
	since []time.Time // each pod follow's bound
}

const (
	backlogPodLines    = 153
	backlogStoredLines = 150
)

func newBacklogFixture(t *testing.T) *backlogFixture {
	t.Helper()
	f := &backlogFixture{opened: time.Now().UTC().Truncate(time.Second)}
	prev := tailOpenedAt
	tailOpenedAt = func() time.Time { return f.opened }
	t.Cleanup(func() { tailOpenedAt = prev })

	var pod []string
	stored := fakeStream{
		labels: map[string]string{"namespace": "default", "app": "web", "container": "app", "pod": "web-1", "type": LogTypeApp, "level": "info"},
		text:   func(ns int64) string { return f.lineAt(time.Unix(0, ns)) },
	}
	for i := 1; i <= backlogPodLines; i++ {
		pod = append(pod, f.stamp(i).Format(time.RFC3339Nano)+" "+fmt.Sprintf("line %d", i))
		if i <= backlogStoredLines {
			stored.stamps = append(stored.stamps, f.stamp(i).UnixNano())
		}
	}
	for i := 1; i <= 2; i++ {
		pod = append(pod, f.opened.Add(time.Duration(i)*time.Second).Format(time.RFC3339Nano)+" "+fmt.Sprintf("live %d", i))
	}
	f.store = newFrontendLoki(t, stored)
	record := recordingLogStream(map[string][]string{"web-1": pod}, &f.since)
	svc := &Service{
		Base:    &core.Base{Client: fakeClientWith(sampleApp("web"), podFor("web", "web-1")), Namespace: "default"},
		History: NewLokiSource(f.store.srv.URL, f.store.srv.Client()),
		PodLogsFollow: func(ctx context.Context, ns, pod, container string, from time.Time) (io.ReadCloser, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			return record(ctx, ns, pod, container, from)
		},
	}
	srv := revalidationTestServer(svc)
	t.Cleanup(srv.Close)
	f.srv = srv.URL
	return f
}

// stamp is when line i (1 to backlogPodLines) was logged.
func (f *backlogFixture) stamp(i int) time.Time {
	return f.opened.Add(-time.Duration(backlogPodLines+1-i) * time.Second)
}

func (f *backlogFixture) lineAt(at time.Time) string {
	return fmt.Sprintf("line %d", backlogPodLines+1-int(f.opened.Sub(at)/time.Second))
}

// storeReads is how many line reads the store has answered.
func (f *backlogFixture) storeReads() int {
	f.store.mu.Lock()
	defer f.store.mu.Unlock()
	return len(f.store.rangeCalls)
}

// readWS opens a WebSocket tail of web with params and reads n frames.
func (f *backlogFixture) readWS(t *testing.T, params url.Values, n int) []string {
	t.Helper()
	params.Set("resource", "web")
	conn, resp, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(f.srv, "http")+"/v1/logs/subscribe?"+params.Encode(), nil)
	if err != nil {
		var body []byte
		if resp != nil {
			body, _ = io.ReadAll(resp.Body)
		}
		t.Fatalf("dial the WebSocket tail: %v %s", err, body)
	}
	defer conn.Close()
	var got []string
	for len(got) < n {
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		_, payload, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("frame %d of %d: %v; read so far: %q", len(got)+1, n, err, got)
		}
		var line renderLog
		if err := json.Unmarshal(payload, &line); err != nil {
			t.Fatalf("frame %s: %v", payload, err)
		}
		got = append(got, line.Message)
	}
	// Nothing follows the last line: no line is sent twice.
	_ = conn.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	if _, payload, err := conn.ReadMessage(); err == nil {
		t.Fatalf("a frame past the last line: %s", payload)
	}
	return got
}

// numbered is "line from" to "line to".
func numbered(from, to int) []string {
	var out []string
	for i := from; i <= to; i++ {
		out = append(out, fmt.Sprintf("line %d", i))
	}
	return out
}

// w6/391: Render's WebSocket tail with no startTime first sends the 100 lines
// stamped before it opened, oldest first, under every limit, a zero and none
// included, and then the live lines (read live 2026-12-24 during
// w6/m1164/t005). bex's began when it opened and sent nothing before it
// (w8/288). The backlog is what GET /v1/logs reads up to the open; the lines
// the store had not ingested yet arrive from the pod, each once. A zero limit
// reaches the handler as none: the API's gate drops it (admitLogReadValues).
func TestAWebSocketTailWithNoStartTimeSendsRendersBacklogFirst(t *testing.T) {
	f := newBacklogFixture(t)
	want := slices.Concat(numbered(backlogStoredLines-renderBacklogLines+1, backlogPodLines), []string{"live 1", "live 2"})
	for _, limit := range []string{"", "1", "5", "100"} {
		params := url.Values{"type": {LogTypeApp}}
		if limit != "" {
			params.Set("limit", limit)
		}
		got := f.readWS(t, params, len(want))
		if !slices.Equal(got, want) {
			t.Fatalf("limit=%q: the tail sent\n%q\nwant lines 51 to 150 from the store, then 151 to 153 and the live lines from the pod", limit, got)
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	from := newLineCap().replayFrom(f.stamp(backlogStoredLines).Add(time.Nanosecond))
	for _, since := range f.since {
		if !since.Equal(from) {
			t.Fatalf("pod follows opened at %v, want the line cap's replay point for just past the backlog's newest line (%v)", f.since, from)
		}
	}
}

// A tail that names its own window takes no backlog: a WebSocket tail with a
// startTime (the CLI's --start, and the start a reconnecting CLI resumes
// from), and the dashboard's SSE tails, which always send one, read from it,
// and none of them reads the store.
func TestATailWithAStartTimeKeepsItsWindow(t *testing.T) {
	f := newBacklogFixture(t)
	start := f.stamp(152).Format(time.RFC3339Nano)
	want := []string{"line 152", "line 153", "live 1", "live 2"}
	if got := f.readWS(t, url.Values{"type": {LogTypeApp}, "startTime": {start}}, len(want)); !slices.Equal(got, want) {
		t.Fatalf("WebSocket tail from line 152 sent %q, want %q", got, want)
	}

	params := url.Values{"resource": {"web"}, "type": {LogTypeApp}, "startTime": {start}}
	req, _ := http.NewRequest(http.MethodGet, f.srv+"/v1/logs/subscribe?"+params.Encode(), nil)
	req.Header.Set("Accept", "text/event-stream")
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		t.Fatalf("open the SSE tail: %v", err)
	}
	defer resp.Body.Close()
	var got []string
	sc := bufio.NewScanner(resp.Body)
	for len(got) < len(want) && sc.Scan() {
		data, ok := strings.CutPrefix(sc.Text(), "data: ")
		if !ok {
			continue
		}
		var line renderLog
		if err := json.Unmarshal([]byte(data), &line); err != nil {
			t.Fatalf("SSE frame %s: %v", data, err)
		}
		got = append(got, line.Message)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("SSE tail from line 152 sent %q, want %q", got, want)
	}
	if n := f.storeReads(); n != 0 {
		t.Fatalf("tails with a startTime read the store %d times, want none", n)
	}
}
