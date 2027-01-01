// Copyright 2026.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package bex_client_ip_headers

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// holdApp is the app behind a holding route: it records, for each request,
// when it arrived, the framing it saw and the body it read.
type holdApp struct {
	mu   sync.Mutex
	seen []holdSeen
	// proxied counts the requests the route passed on to its proxy.
	proxied int
}

type holdSeen struct {
	at            time.Time
	contentLength int64
	chunked       bool
	body          string
}

func (a *holdApp) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s := holdSeen{at: time.Now(), contentLength: r.ContentLength, chunked: len(r.TransferEncoding) > 0}
	body, _ := io.ReadAll(r.Body)
	s.body = string(body)
	a.mu.Lock()
	a.seen = append(a.seen, s)
	a.mu.Unlock()
	_, _ = io.WriteString(w, "got="+strconv.Itoa(len(body)))
}

func (a *holdApp) requests() []holdSeen {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]holdSeen(nil), a.seen...)
}

// holdRooms replaces the edge pod's rooms and the hold's limits for one
// test: memory and disk bytes, a share and the largest body. The test's New
// is then the pod's first, as it is whenever Yaegi, which runs tests in no
// fixed order, runs that test first: a first New that replaced the rooms
// held a body past its share whole.
func holdRooms(t *testing.T, memory, disk, share, maxBody int64) {
	t.Helper()
	holdOnce = sync.Once{}
	savedMemory, savedDisk, savedLimit := holdMemory, holdDisk, holdLimit
	holdMemory = &holdPool{limit: memory, byWorkspace: map[string]int64{}}
	holdDisk = &holdPool{limit: disk, byWorkspace: map[string]int64{}}
	holdLimit = holdLimits{dir: t.TempDir(), maxBody: maxBody, share: share}
	t.Cleanup(func() { holdMemory, holdDisk, holdLimit = savedMemory, savedDisk, savedLimit })
}

// holdEdge is a web service's route: the redirect instance for workspace, then
// the origin-server one, in front of a reverse proxy to app.
func holdEdge(t *testing.T, app http.Handler, workspace string) *httptest.Server {
	t.Helper()
	backend := httptest.NewServer(app)
	t.Cleanup(backend.Close)
	target, err := url.Parse(backend.URL)
	if err != nil {
		t.Fatal(err)
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	counter, _ := app.(*holdApp)
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if counter != nil {
			counter.mu.Lock()
			counter.proxied++
			counter.mu.Unlock()
		}
		proxy.ServeHTTP(w, r)
	})
	origin, err := New(context.Background(), next, &Config{OriginServer: true}, "origin-server")
	if err != nil {
		t.Fatal(err)
	}
	h, err := New(context.Background(), origin, &Config{HTTPSRedirect: true, Workspace: workspace}, "https")
	if err != nil {
		t.Fatal(err)
	}
	edge := httptest.NewServer(h)
	t.Cleanup(edge.Close)
	return edge
}

// holdHTTP2 serves edge's route over HTTP/2.
func holdHTTP2(t *testing.T, edge *httptest.Server) *httptest.Server {
	t.Helper()
	h2 := httptest.NewUnstartedServer(edge.Config.Handler)
	h2.EnableHTTP2 = true
	h2.StartTLS()
	t.Cleanup(h2.Close)
	return h2
}

// holdUpload is an upload of size bytes to the edge at url, its length
// declared or not.
func holdUpload(t *testing.T, url string, size int, sized bool) *http.Request {
	t.Helper()
	body := io.Reader(strings.NewReader(strings.Repeat("a", size)))
	if !sized {
		body = io.MultiReader(body) // no length the client can name
	}
	r, err := http.NewRequest(http.MethodPost, url, body)
	if err != nil {
		t.Fatal(err)
	}
	r.Host = "probe.onbex.co"
	r.Header.Set("X-Forwarded-Proto", "https")
	return r
}

// holdSend writes pieces to edge with pause between them and returns the
// answer's status line and body, and when the last piece started out.
func holdSend(t *testing.T, edge *httptest.Server, pause time.Duration, pieces ...string) (string, string, time.Time) {
	t.Helper()
	conn, err := net.Dial("tcp", edge.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	var last time.Time
	for i, piece := range pieces {
		if i > 0 {
			time.Sleep(pause)
		}
		last = time.Now() // the moment before it, so a quick app cannot seem early
		if _, err := io.WriteString(conn, piece); err != nil {
			t.Fatal(err)
		}
	}
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	res, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		return "", "", last
	}
	defer func() { _ = res.Body.Close() }()
	body, _ := io.ReadAll(res.Body)
	return res.Status, string(body), last
}

func holdHead(framing string) string {
	return "POST /upload HTTP/1.1\r\nHost: probe.onbex.co\r\nX-Forwarded-Proto: https\r\nConnection: close\r\n" + framing + "\r\n\r\n"
}

// holdOpenFiles counts the body files the process has open. They are unlinked
// once made, so only /proc still names them.
func holdOpenFiles(t *testing.T) int {
	t.Helper()
	files, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Skip("no /proc to count open files in")
	}
	open := 0
	for _, file := range files {
		if name, err := os.Readlink("/proc/self/fd/" + file.Name()); err == nil && strings.HasPrefix(name, holdLimit.dir+"/") {
			open++
		}
	}
	return open
}

func holdIdle(t *testing.T) {
	t.Helper()
	if m, d := holdMemory.held(), holdDisk.held(); m != 0 || d != 0 {
		t.Errorf("once answered, the pod still holds %d B in memory and %d B on disk", m, d)
	}
}

// The app gets the request only once its last byte has arrived, held in
// memory or past it on disk, framed by its length (w37/m1148).
func TestHoldHandsTheAppAWholeBody(t *testing.T) {
	a, b, c := strings.Repeat("a", 1000), strings.Repeat("b", 1000), strings.Repeat("c", 1000)
	for _, tc := range []struct {
		name   string
		memory int64
		pieces []string
		body   string
	}{
		{"in memory", 1 << 20, []string{holdHead("Content-Length: 6") + "ab", "cd", "ef"}, "abcdef"},
		{"past memory, on disk", 1 << 10, []string{holdHead("Content-Length: 3000") + a, b, c}, a + b + c},
		{"chunked", 1 << 20, []string{holdHead("Transfer-Encoding: chunked") + "2\r\nab\r\n", "2\r\ncd\r\n", "0\r\n\r\n"}, "abcd"},
		{"chunked, empty", 1 << 20, []string{holdHead("Transfer-Encoding: chunked"), "0\r\n\r\n"}, ""},
		{"chunked, on disk", 1 << 10, []string{holdHead("Transfer-Encoding: chunked") + "bb8\r\n" + a + b, c + "\r\n", "0\r\n\r\n"}, a + b + c},
	} {
		t.Run(tc.name, func(t *testing.T) {
			holdRooms(t, tc.memory, 1<<20, 1, 1<<20)
			app := &holdApp{}
			edge := holdEdge(t, app, "tea-test")
			status, answer, last := holdSend(t, edge, 200*time.Millisecond, tc.pieces...)
			if status != "200 OK" || answer != "got="+strconv.Itoa(len(tc.body)) {
				t.Fatalf("answer %q %q", status, answer)
			}
			seen := app.requests()
			if len(seen) != 1 {
				t.Fatalf("the app saw %d requests", len(seen))
			}
			if seen[0].at.Before(last) {
				t.Errorf("the app got the request %v before the last byte", last.Sub(seen[0].at))
			}
			if seen[0].body != tc.body || seen[0].contentLength != int64(len(tc.body)) || seen[0].chunked {
				t.Errorf("the app read %d B framed by length %d, chunked %v; want %d B by its length", len(seen[0].body), seen[0].contentLength, seen[0].chunked, len(tc.body))
			}
			holdIdle(t)
		})
	}
}

// Render's edge writes no "100 Continue" over HTTP/2, so the hold has bex's
// Traefik build write none before it reads the body (w8-routine/553).
func TestHoldHasNo100WrittenOverHTTP2(t *testing.T) {
	var events []string
	r := edgeRequest(http.MethodPost, "https://web.onbex.co/", "web.onbex.co", 2, http.Header{})
	r.Body = &orderBody{r: strings.NewReader("abc"), events: &events}
	r.ContentLength = 3
	r = r.WithContext(context.WithValue(r.Context(), noContinueKey, func() { events = append(events, "no-100") }))
	_, release, ok := holdBody(httptest.NewRecorder(), r, "tea-test")
	if !ok {
		t.Fatal("the hold answered the request")
	}
	release()
	if len(events) < 2 || events[0] != "no-100" || events[1] != "read" {
		t.Errorf("the hold did %q, want no-100 ahead of its first read", events)
	}
}

// A client that stops before its body is whole never reaches the app, from
// memory, from disk or between the two.
func TestHoldKeepsAnUnfinishedBodyFromTheApp(t *testing.T) {
	for _, tc := range []struct {
		name   string
		memory int64
		size   int
	}{{"in memory", 1 << 10, 10}, {"on disk", 1 << 10, 3000}, {"all memory holds", maxHeldBody, maxHeldBody}} {
		t.Run(tc.name, func(t *testing.T) {
			holdRooms(t, tc.memory, 1<<20, 1, holdMaxBody)
			app := &holdApp{}
			edge := holdEdge(t, app, "tea-test")
			conn, err := net.Dial("tcp", edge.Listener.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			_, _ = io.WriteString(conn, holdHead("Content-Length: "+strconv.Itoa(tc.size+1))+strings.Repeat("x", tc.size))
			time.Sleep(100 * time.Millisecond)
			_ = conn.Close()
			time.Sleep(300 * time.Millisecond)
			app.mu.Lock()
			proxied := app.proxied
			app.mu.Unlock()
			if seen := app.requests(); len(seen) != 0 || proxied != 0 {
				t.Errorf("the app saw %d unfinished requests, the proxy %d", len(seen), proxied)
			}
			holdIdle(t)
		})
	}
}

// Requests whose bodies find no room keep no file open while their app
// answers.
func TestHoldOpensNoFileWithoutRoom(t *testing.T) {
	holdRooms(t, 1, 1, 1, 1<<20) // less than any body's first step
	before := holdOpenFiles(t)
	const requests = 20
	arrived, end, done := make(chan bool, requests), make(chan struct{}), make(chan string, requests)
	edge := holdEdge(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		arrived <- true
		<-end
		_, _ = io.Copy(io.Discard, r.Body)
	}), "tea-test")
	for i := 0; i < requests; i++ {
		go func() {
			status, _, _ := holdSend(t, edge, 0, holdHead("Content-Length: 1")+"a")
			done <- status
		}()
	}
	for i := 0; i < requests; i++ {
		<-arrived
	}
	open := holdOpenFiles(t) - before
	close(end)
	for i := 0; i < requests; i++ {
		if status := <-done; status != "200 OK" {
			t.Errorf("answer %q", status)
		}
	}
	if open != 0 {
		t.Errorf("%d requests the app was answering kept %d files open; want none", requests, open)
	}
	holdIdle(t)
}

// A body of exactly what memory holds of one is held whole there, and keeps no
// file open while its app answers, however its end is told: by a chunk, or by
// the end of its HTTP/2 stream with or without a length ahead of it.
func TestHoldOpensNoFileForABodyMemoryHolds(t *testing.T) {
	holdRooms(t, maxHeldBodies, holdPodDisk, holdShare, holdMaxBody)
	before := holdOpenFiles(t)
	arrived, end := make(chan int64, 1), make(chan struct{})
	edge := holdEdge(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		arrived <- r.ContentLength
		<-end
		_, _ = io.Copy(io.Discard, r.Body)
	}), "tea-test")
	h2 := holdHTTP2(t, edge)
	for _, tc := range []struct {
		name   string
		server *httptest.Server
		sized  bool
	}{{"HTTP/1.1, chunked", edge, false}, {"HTTP/2, a length", h2, true}, {"HTTP/2, no length", h2, false}} {
		r := holdUpload(t, tc.server.URL, maxHeldBody, tc.sized)
		client, done := tc.server.Client(), make(chan string, 1)
		go func() {
			res, err := client.Do(r)
			if err != nil {
				done <- err.Error()
				return
			}
			_ = res.Body.Close()
			done <- res.Status
		}()
		length := <-arrived
		open := holdOpenFiles(t) - before
		end <- struct{}{}
		if status := <-done; status != "200 OK" || length != maxHeldBody {
			t.Errorf("%s: answer %q, the app read length %d; want %d", tc.name, status, length, maxHeldBody)
		}
		if open != 0 {
			t.Errorf("%s: %d files open while the app answered; want none", tc.name, open)
		}
	}
	holdIdle(t)
}

// A body that ends where the room in memory does is held whole with no file
// left open: disk only told its end.
func TestHoldKeepsNoFileABodyPutNothingIn(t *testing.T) {
	holdRooms(t, holdFirstStep, 1<<20, 1, 1<<20)
	r, release, ok := holdUnsized("tea-test", io.NopCloser(strings.NewReader(strings.Repeat("a", holdFirstStep))))
	if !ok || r.ContentLength != holdFirstStep {
		t.Fatalf("held %v, length %d; want %d", ok, r.ContentLength, holdFirstStep)
	}
	if open := holdOpenFiles(t); open != 0 {
		t.Errorf("%d files open; want none", open)
	}
	release()
	holdIdle(t)
}

// An unsized body that proves empty passes on as no body at all, with nothing
// held for it, whether or not memory had room to read it in.
func TestHoldPassesAnEmptyBodyOnAsNone(t *testing.T) {
	for _, memory := range []int64{1 << 20, 1} {
		holdRooms(t, memory, 1<<20, 1, 1<<20)
		r, release, ok := holdUnsized("tea-test", io.NopCloser(strings.NewReader("")))
		if !ok || r.ContentLength != 0 || r.Body != http.NoBody {
			t.Errorf("%d B of memory: passed on %v with length %d and body %T; want http.NoBody", memory, ok, r.ContentLength, r.Body)
		}
		if open := holdOpenFiles(t); open != 0 {
			t.Errorf("%d B of memory: %d files open; want none", memory, open)
		}
		holdIdle(t)
		release()
		holdIdle(t)
	}
}

// Every byte of a body about as long as memory holds of one passes on in
// order, whether the rest has room on disk or follows as it arrives.
func TestHoldKeepsEveryByteAroundWhatMemoryHolds(t *testing.T) {
	for _, disk := range []int64{holdPodDisk, 1} {
		for _, size := range []int{maxHeldBody - 1, maxHeldBody, maxHeldBody + 1, maxHeldBody + 2, maxHeldBody + holdDiskStep} {
			holdRooms(t, maxHeldBodies, disk, 1, holdMaxBody)
			body := strings.Repeat("0123456789a", size/11+1)[:size]
			r, release, ok := holdUnsized("tea-test", io.NopCloser(strings.NewReader(body)))
			if !ok {
				t.Fatalf("%d B with %d B of disk: the hold answered the request", size, disk)
			}
			want := int64(size)
			if disk == 1 && size > maxHeldBody {
				want = -1 // passed on before it was whole
			}
			got, err := io.ReadAll(r.Body)
			if err != nil || string(got) != body || r.ContentLength != want {
				t.Errorf("%d B with %d B of disk: %d B passed on with length %d, %v, the same %v; want all of them with length %d",
					size, disk, len(got), r.ContentLength, err, string(got) == body, want)
			}
			release()
			holdIdle(t)
		}
	}
}

// A body of the largest Render passes on reaches the app; one byte more,
// declared or chunked, gets Cloudflare's 413 page once that much has come,
// and never reaches the app.
func TestHoldRefusesABodyPastTheLargest(t *testing.T) {
	holdRooms(t, 1<<10, 1<<20, 1, 2500)
	app := &holdApp{}
	edge := holdEdge(t, app, "tea-test")
	if status, _, _ := holdSend(t, edge, 0, holdHead("Content-Length: 2500")+strings.Repeat("a", 2500)); status != "200 OK" {
		t.Fatalf("a body of the largest: %q", status)
	}
	for _, request := range []string{
		holdHead("Content-Length: 2501") + strings.Repeat("a", 2501),
		holdHead("Transfer-Encoding: chunked") + "9c5\r\n" + strings.Repeat("a", 2501) + "\r\n0\r\n\r\n",
	} {
		conn, err := net.Dial("tcp", edge.Listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(conn, request)
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		res, err := http.ReadResponse(bufio.NewReader(conn), nil)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(res.Body)
		_ = conn.Close()
		if res.StatusCode != http.StatusRequestEntityTooLarge || string(body) != tooLargeBody || len(tooLargeBody) != 167 {
			t.Errorf("answer %q %q; want Cloudflare's 167-byte 413 page", res.Status, body)
		}
		if res.Header.Get("Content-Type") != "text/html; charset=UTF-8" || !res.Close || res.Header.Get("Rndr-Id") != "" {
			t.Errorf("413 header %v; want text/html; charset=UTF-8, the connection closed and no Rndr-Id", res.Header)
		}
	}
	if seen := app.requests(); len(seen) != 1 {
		t.Errorf("the app saw %d requests; want only the body of the largest", len(seen))
	}
	holdIdle(t)
}

// A body that would pass its workspace's share goes on with what is held
// and the rest as it arrives, every byte in order, while another
// workspace's body on the same pod is still held whole.
func TestHoldSharesThePodsRoom(t *testing.T) {
	holdRooms(t, 1<<10, 8<<10, 4, 1<<20) // a workspace's share: 256 B of memory and 2 KiB of disk
	app := &holdApp{}
	greedy, other := holdEdge(t, app, "tea-greedy"), holdEdge(t, app, "tea-other")
	before := holdOverflows.Load()
	a, b := strings.Repeat("a", 3000), strings.Repeat("b", 3000)
	status, answer, last := holdSend(t, greedy, 500*time.Millisecond, holdHead("Content-Length: 6000")+a, b)
	if status != "200 OK" || answer != "got=6000" {
		t.Fatalf("answer %q %q", status, answer)
	}
	seen := app.requests()
	if len(seen) != 1 || seen[0].body != a+b {
		t.Fatalf("the app saw %d requests", len(seen))
	}
	if !seen[0].at.Before(last) {
		t.Error("the app got the body past the share only once it was whole; want it passed on")
	}
	if holdOverflows.Load() != before+1 {
		t.Errorf("overflows %d; want one more than %d", holdOverflows.Load(), before)
	}
	// The greedy workspace keeps its share full; the other's body is held.
	holdDisk.take("tea-greedy", 2<<10, 4)
	defer holdDisk.give("tea-greedy", 2<<10)
	status, _, last = holdSend(t, other, 200*time.Millisecond, holdHead("Content-Length: 1200")+a[:600], b[:600])
	if seen = app.requests(); status != "200 OK" || len(seen) != 2 || seen[1].at.Before(last) || seen[1].body != a[:600]+b[:600] {
		t.Errorf("another workspace's body: %q, the app saw %d requests; want it held whole", status, len(seen))
	}
}

// An unsized body that passes on before it is whole is held to the largest
// too: at the largest it reaches the app whole, and past it the client gets
// the answer a declared length gets, over HTTP/1.1 and HTTP/2, while the app
// never reads the body as whole.
func TestHoldRefusesAnUnsizedBodyPastTheLargestOnceItPassedOn(t *testing.T) {
	// A share of 2 KiB on disk, below the largest body, as in production.
	holdRooms(t, 1<<10, 8<<10, 4, 6000)
	cut := make(chan error, 8)
	app := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n, err := io.Copy(io.Discard, r.Body)
		cut <- err
		_, _ = io.WriteString(w, "got="+strconv.FormatInt(n, 10))
	})
	edge := holdEdge(t, app, "tea-test")
	client := edge.Client()
	h2 := holdHTTP2(t, edge)
	post := func(url string, client *http.Client, size int, sized bool) (*http.Response, string) {
		t.Helper()
		r := holdUpload(t, url, size, sized)
		r.Header.Set("Cf-Ray", "0123456789abcdef-FRA")
		res, err := client.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		answer, _ := io.ReadAll(res.Body)
		return res, string(answer)
	}
	for _, server := range []struct {
		url    string
		client *http.Client
	}{{edge.URL, client}, {h2.URL, h2.Client()}} {
		overflows, refusals := holdOverflows.Load(), holdRefusals.Load()
		res, answer := post(server.url, server.client, 6000, false)
		if res.StatusCode != http.StatusOK || answer != "got=6000" {
			t.Errorf("%s: a body of the largest: %q %q", res.Proto, res.Status, answer)
		}
		if err := <-cut; err != nil {
			t.Errorf("%s: the app read a body of the largest with %v", res.Proto, err)
		}
		if got := holdOverflows.Load(); got != overflows+1 {
			t.Fatalf("%s: overflows %d; want one more than %d: the body must pass on before it is whole", res.Proto, got, overflows)
		}
		want, wantBody := post(server.url, server.client, 6001, true)
		for _, size := range []int{6001, 20000} {
			res, answer = post(server.url, server.client, size, false)
			if res.StatusCode != http.StatusRequestEntityTooLarge || answer != tooLargeBody || answer != wantBody {
				t.Errorf("%s: %d B: %q %q; want Cloudflare's 413 page", res.Proto, size, res.Status, answer)
			}
			want.Header.Del("Date")
			res.Header.Del("Date")
			if !reflect.DeepEqual(res.Header, want.Header) || res.Close != want.Close {
				t.Errorf("%s: %d B: header %v; want a declared length's %v", res.Proto, size, res.Header, want.Header)
			}
			if err := <-cut; err == nil {
				t.Errorf("%s: %d B: the app read the body as whole", res.Proto, size)
			}
		}
		if got := holdRefusals.Load(); got != refusals+3 {
			t.Errorf("%s: refusals %d; want three more than %d", res.Proto, got, refusals)
		}
	}
	holdIdle(t)
}

// An app that ends its connection with no answer while an unsized body is on
// its way to it is answered as for any other request.
func TestHoldAnswersAnAppThatGoesAwayDuringAnUnsizedBody(t *testing.T) {
	holdRooms(t, 1<<10, 8<<10, 4, 6000)
	app := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		if conn, _, err := w.(http.Hijacker).Hijack(); err == nil {
			_ = conn.Close()
		}
	})
	edge := holdEdge(t, app, "tea-test")
	body := strings.Repeat("a", 5000)
	status, _, _ := holdSend(t, edge, 0, holdHead("Transfer-Encoding: chunked")+"1388\r\n"+body+"\r\n0\r\n\r\n")
	if status != "502 Bad Gateway" {
		t.Errorf("answer %q; want the proxy's 502", status)
	}
	holdIdle(t)
}

// An app that starts its answer before an unsized body proves too large keeps
// it, its head and each piece flushed as the app sends them, and the stream
// then ends short.
func TestHoldKeepsAnAnswerStartedBeforeTheBodyPassedTheLargest(t *testing.T) {
	holdRooms(t, 1<<10, 8<<10, 4, 6000)
	headRead := make(chan struct{})
	app := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = http.NewResponseController(w).EnableFullDuplex()
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		<-headRead
		_, _ = io.WriteString(w, "data: started\n\n")
		w.(http.Flusher).Flush()
		_, _ = io.Copy(io.Discard, r.Body)
	})
	edge := holdEdge(t, app, "tea-test")
	conn, err := net.Dial("tcp", edge.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	chunk := func(n int) string { return strconv.FormatInt(int64(n), 16) + "\r\n" + strings.Repeat("a", n) + "\r\n" }
	_, _ = io.WriteString(conn, holdHead("Transfer-Encoding: chunked")+chunk(3000))
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	res, err := http.ReadResponse(bufio.NewReader(conn), nil)
	close(headRead)
	if err != nil {
		t.Fatalf("no answer while the body is still on its way: %v", err)
	}
	piece := make([]byte, len("data: started\n\n"))
	if _, err := io.ReadFull(res.Body, piece); err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("%q, first piece %q, %v", res.Status, piece, err)
	}
	_, _ = io.WriteString(conn, chunk(4000)+"0\r\n\r\n")
	if rest, err := io.ReadAll(res.Body); err == nil || len(rest) != 0 {
		t.Errorf("after the largest the stream read %q, %v; want it cut short", rest, err)
	}
}

// stalledBody is a body whose client has sent some bytes and keeps the rest
// to itself until end is closed, when the body ends.
type stalledBody struct {
	sent int
	end  chan struct{}
}

func (b *stalledBody) Read(p []byte) (int, error) {
	if b.sent == 0 {
		<-b.end
		return 0, io.EOF
	}
	n := len(p)
	if n > b.sent {
		n = b.sent
	}
	b.sent -= n
	return n, nil
}

func (b *stalledBody) Close() error { return nil }

// holdUnsized holds a body of no declared length for workspace, and returns
// the request that passes on and what gives its room back.
func holdUnsized(workspace string, body io.ReadCloser) (*http.Request, func(), bool) {
	r := httptest.NewRequest(http.MethodPost, "https://probe.onbex.co/upload", nil)
	r.Body = body
	r.ContentLength = -1
	_, release, ok := holdBody(httptest.NewRecorder(), r, workspace)
	return r, release, ok
}

// holdSettles waits until the pod holds want bytes in memory and on disk.
func holdSettles(t *testing.T, memory, disk int64) {
	t.Helper()
	for deadline := time.Now().Add(30 * time.Second); holdMemory.held() != memory || holdDisk.held() != disk; {
		if time.Now().After(deadline) {
			t.Fatalf("the pod holds %d B in memory and %d B on disk; want %d and %d", holdMemory.held(), holdDisk.held(), memory, disk)
		}
		time.Sleep(time.Millisecond)
	}
}

// The room a body on its way takes follows the bytes that have arrived: what
// is held, and as much again for what comes next, between the first step and
// the largest, in memory and on disk.
func TestHoldMakesRoomAsABodyArrives(t *testing.T) {
	for _, tc := range []struct {
		name         string
		room         int64
		sent         int
		memory, disk int64
	}{
		{"a byte", maxHeldBodies, 1, 4 << 10, 0},
		{"the first step", maxHeldBodies, 4 << 10, 8 << 10, 0},
		{"20 KiB", maxHeldBodies, 20 << 10, 32 << 10, 0},
		{"1 MiB", maxHeldBodies, 1 << 20, 1<<20 + 64<<10, 0},
		{"all memory holds of one", maxHeldBodies, maxHeldBody, maxHeldBody, 0},
		{"past memory", maxHeldBodies, maxHeldBody + 1, maxHeldBody, 1 << 20},
		{"a byte, on disk", 1, 1, 0, 64 << 10},
		{"200 KiB, on disk", 1, 200 << 10, 0, 256 << 10},
		{"3 MiB, on disk", 1, 3 << 20, 0, 4 << 20},
	} {
		t.Run(tc.name, func(t *testing.T) {
			holdRooms(t, tc.room, holdPodDisk, 1, holdMaxBody)
			body := &stalledBody{sent: tc.sent, end: make(chan struct{})}
			done := make(chan int64)
			go func() {
				r, release, _ := holdUnsized("tea-test", body)
				release()
				done <- r.ContentLength
			}()
			holdSettles(t, tc.memory, tc.disk)
			close(body.end)
			if length := <-done; length != int64(tc.sent) {
				t.Errorf("the body passed on with length %d; want %d, held whole", length, tc.sent)
			}
			holdIdle(t)
		})
	}
}

// At production's limits, bodies that have only started to arrive leave an
// edge pod's disk alone and most of its memory free, so each workspace's next
// upload is still held whole.
func TestHoldKeepsRoomBesideStartedBodies(t *testing.T) {
	holdRooms(t, maxHeldBodies, holdPodDisk, holdShare, holdMaxBody)
	const each = 1536
	workspaces := []string{"tea-a", "tea-b", "tea-c", "tea-d"}
	end := make(chan struct{})
	var started sync.WaitGroup
	for _, workspace := range workspaces {
		for i := 0; i < each; i++ {
			started.Add(1)
			go func(workspace string) {
				defer started.Done()
				if _, release, ok := holdUnsized(workspace, &stalledBody{sent: 1, end: end}); ok {
					release()
				}
			}(workspace)
		}
	}
	holdSettles(t, 24<<20, 0)
	for _, workspace := range workspaces {
		const size = 9 << 20 // past what memory holds of one body
		r, release, ok := holdUnsized(workspace, &countedBody{left: size})
		if !ok || r.ContentLength != size {
			t.Errorf("%s's next upload passed on with length %d, %v; want it held whole", workspace, r.ContentLength, ok)
		}
		if ok {
			release()
		}
	}
	close(end)
	started.Wait()
	holdIdle(t)
}

// At production's largest body, one of no declared length that passes on
// before it is whole reaches its end at the app at 5,000 MiB, and fails there
// when it is longer.
func TestHoldCapsAnUnsizedBodyAtProductionsLargest(t *testing.T) {
	holdRooms(t, 1<<10, 4<<20, holdShare, holdMaxBody)
	for _, size := range []int64{holdMaxBody, holdMaxBody + 1<<20} {
		r, release, ok := holdUnsized("tea-test", &countedBody{left: size})
		if !ok || r.ContentLength != -1 {
			t.Fatalf("%d B: passed on %v with length %d; want it on its way", size, ok, r.ContentLength)
		}
		n, err := io.Copy(io.Discard, r.Body)
		release()
		if n != 5000<<20 || (err == nil) != (size == holdMaxBody) {
			t.Errorf("%d B: the app reads %d B, %v; want 5,000 MiB, whole only when that is all of it", size, n, err)
		}
	}
	holdIdle(t)
}

// Each held part's room comes back as the proxy reads past it, no sooner.
func TestHoldGivesBackEachPartAsItIsRead(t *testing.T) {
	holdRooms(t, 1<<20, 1<<20, 1, 1<<20)
	const size = 200 << 10
	r, release, ok := holdUnsized("tea-test", io.NopCloser(strings.NewReader(strings.Repeat("a", size))))
	if !ok || r.ContentLength != size {
		t.Fatalf("held %v, length %d", ok, r.ContentLength)
	}
	// Parts of 4, 4, 8, 16, 32, 64 and 64 KiB, and the last 8.
	read := int64(0)
	for _, part := range []int64{4 << 10, 4 << 10, 8 << 10, 16 << 10, 32 << 10, 64 << 10, 64 << 10} {
		if _, err := io.CopyN(io.Discard, r.Body, part); err != nil {
			t.Fatal(err)
		}
		read += part
		if held := holdMemory.held(); held < size-read || held > size-read+part {
			t.Errorf("after %d B of %d the pod holds %d B", read, size, held)
		}
	}
	if n, err := io.Copy(io.Discard, r.Body); err != nil || n != size-read {
		t.Errorf("the last part read %d B, %v; want %d", n, err, size-read)
	}
	holdIdle(t)
	release()
	holdIdle(t)
}

// The room of a held body comes back once the proxy has read it, in memory,
// each part of it, and on disk, while the app is still answering.
func TestHoldGivesRoomBackAsTheBodyIsRead(t *testing.T) {
	const size = 3*holdStep + 1000
	for _, tc := range []struct {
		name   string
		memory int64
	}{{"in memory", 1 << 20}, {"on disk", 1 << 10}, {"in both", 2 * holdStep}} {
		t.Run(tc.name, func(t *testing.T) {
			holdRooms(t, tc.memory, 2<<20, 1, 1<<20)
			read, end := make(chan struct{}), make(chan struct{})
			app := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.Copy(io.Discard, r.Body)
				w.Header().Set("Content-Type", "text/event-stream")
				_, _ = io.WriteString(w, "data: open\n\n")
				w.(http.Flusher).Flush()
				close(read)
				<-end
			})
			edge := holdEdge(t, app, "tea-test")
			done := make(chan string)
			go func() {
				status, _, _ := holdSend(t, edge, 0, holdHead("Content-Length: "+strconv.Itoa(size))+strings.Repeat("a", size))
				done <- status
			}()
			<-read
			for deadline := time.Now().Add(2 * time.Second); holdMemory.held()+holdDisk.held() != 0 && time.Now().Before(deadline); {
				time.Sleep(5 * time.Millisecond)
			}
			holdIdle(t)
			close(end)
			if status := <-done; status != "200 OK" {
				t.Errorf("answer %q", status)
			}
			holdIdle(t)
		})
	}
}

// A body gives back no more than it took, however often its parts and its
// request end and in whatever order, so another body's room is never freed.
func TestHoldNeverFreesAnotherBodysRoom(t *testing.T) {
	holdRooms(t, 1<<20, 1<<20, 1, 1<<20)
	holdMemory.take("tea-test", 1000, 1) // another body's
	holdDisk.take("tea-test", 1000, 1)
	for _, releaseFirst := range []bool{false, true} {
		file, err := os.CreateTemp(t.TempDir(), "body-")
		if err != nil {
			t.Fatal(err)
		}
		holdMemory.take("tea-test", holdFirstStep+100, 1)
		holdDisk.take("tea-test", 700, 1)
		b := &heldBody{workspace: "tea-test", memory: holdFirstStep + 100, disk: 700, file: file}
		var parts []io.Reader // as holdBody hands them on
		parts = append(parts, &partRead{body: b}, &partRead{body: b, disk: true})
		if releaseFirst {
			b.release()
		}
		for i := 0; i < 2; i++ { // Yaegi v0.16.1 cannot read "range 2"
			if n, err := io.MultiReader(parts...).Read(make([]byte, 8)); n != 0 || err != io.EOF {
				t.Errorf("a part's end read %d B, %v", n, err)
			}
		}
		b.release()
		b.release()
		if m, d := holdMemory.held(), holdDisk.held(); m != 1000 || d != 1000 {
			t.Errorf("release first %v: %d B in memory and %d B on disk held; want the other body's 1000 and 1000", releaseFirst, m, d)
		}
	}
}

// Without its scratch volume the edge holds what memory takes and passes
// the rest on as it arrives.
func TestHoldPassesOnWithoutTheVolume(t *testing.T) {
	holdRooms(t, 1<<10, 1<<20, 1, 1<<20)
	holdLimit.dir = "/nonexistent/bex-hold"
	app := &holdApp{}
	edge := holdEdge(t, app, "tea-test")
	status, _, last := holdSend(t, edge, 300*time.Millisecond, holdHead("Content-Length: 3000")+strings.Repeat("a", 1500), strings.Repeat("b", 1500))
	if seen := app.requests(); status != "200 OK" || len(seen) != 1 || !seen[0].at.Before(last) || len(seen[0].body) != 3000 {
		t.Errorf("%q, the app saw %v; want the body passed on as it arrived", status, seen)
	}
	holdIdle(t)
}

// A tenant route names its workspace to the handlers behind it on the
// answer's header, under a key no server writes: neither protocol's client
// reads it, and the app's request never carries it. A route that names no
// workspace adds no key.
func TestTheRouteNamesItsWorkspaceOnTheAnswerOnly(t *testing.T) {
	for _, workspace := range []string{"tea-a", ""} {
		var named []string
		var asked http.Header
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			named = w.Header()[edgeWorkspaceKey]
			asked = r.Header.Clone()
			_, _ = io.WriteString(w, "app")
		})
		h, err := New(context.Background(), next, &Config{HTTPSRedirect: true, Workspace: workspace}, "https")
		if err != nil {
			t.Fatal(err)
		}
		for _, major := range []int{1, 2} {
			edge := httptest.NewUnstartedServer(h)
			edge.EnableHTTP2 = major == 2
			edge.StartTLS()
			t.Cleanup(edge.Close)
			r, err := http.NewRequest(http.MethodGet, edge.URL, nil)
			if err != nil {
				t.Fatal(err)
			}
			r.Host = "probe.onbex.co" // a host with a port is redirected
			res, err := edge.Client().Do(r)
			if err != nil {
				t.Fatal(err)
			}
			_ = res.Body.Close()
			if got := strings.Join(named, ","); got != workspace || res.ProtoMajor != major {
				t.Errorf("%q over %s: the handler behind the route reads %q", workspace, res.Proto, got)
			}
			for _, header := range []http.Header{asked, res.Header} {
				for name := range header {
					if strings.HasPrefix(strings.ToLower(name), "edge") {
						t.Errorf("%q over %s: the key leaves the edge as %q", workspace, res.Proto, name)
					}
				}
			}
		}
	}
}

// A workspace holds at most its share of a room, and what it gives back is
// free for the others.
func TestHoldPoolShares(t *testing.T) {
	p := &holdPool{limit: 100, byWorkspace: map[string]int64{}}
	if !p.take("a", 25, 4) || p.take("a", 1, 4) {
		t.Error("a workspace took past its quarter")
	}
	if !p.take("b", 25, 4) || !p.take("c", 25, 4) || !p.take("d", 25, 4) || p.take("e", 1, 4) {
		t.Error("the room did not hold four quarters and refuse a fifth")
	}
	p.give("a", 25)
	if !p.take("e", 25, 4) {
		t.Error("what a gave back was not free for e")
	}
	if p.held() != 100 || len(p.byWorkspace) != 4 {
		t.Errorf("held %d across %d workspaces; want 100 across 4", p.held(), len(p.byWorkspace))
	}
}

// The gauges name what the pod holds against its room.
func TestHoldMetrics(t *testing.T) {
	holdRooms(t, 1<<10, 4<<20, 1, 1<<20)
	holdDisk.take("tea-test", 4096, 1)
	defer holdDisk.give("tea-test", 4096)
	body := holdMetricsBody()
	for _, want := range []string{
		`bex_edge_hold_bytes{store="disk"} 4096`,
		`bex_edge_hold_limit_bytes{store="disk"} 4194304`,
		`bex_edge_hold_bytes{store="memory"} 0`,
		`bex_edge_hold_limit_bytes{store="memory"} 1024`,
		"bex_edge_hold_overflows_total ",
		"bex_edge_hold_refusals_total ",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("metrics lack %q:\n%s", want, body)
		}
	}
}
