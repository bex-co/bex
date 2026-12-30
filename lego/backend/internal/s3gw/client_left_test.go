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

package s3gw

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/objectstorage"
	"github.com/bex-co/bex/lego/backend/internal/objectstorage/fakekeys"
)

// w6/487: the S3GatewayServerErrors alert reads requests_total, so a client that
// leaves before its answer starts is not a 5xx, and a failure under a client that
// still waits is one, whoever ended the request's context. These tests hang up real
// connections, because only net/http says how a request's context ends.

// liveGateway is a rig's gateway behind a socket, on the real clock.
type liveGateway struct {
	*rig
	srv    *httptest.Server
	m      *Metrics
	ended  chan struct{} // one value per request served, however it ended
	logged func() string
	// early is how much earlier than now the gateway's next look at its clock reads,
	// which brings a deadline it sets by that look so much closer.
	early atomic.Int64
}

func serveLive(t *testing.T, g *rig) *liveGateway {
	t.Helper()
	l := &liveGateway{rig: g, ended: make(chan struct{}, 8), logged: captureLog(t)}
	l.m, _ = newTestMetrics(t, g)
	g.gw.cfg.Now = func() time.Time { return time.Now().Add(-time.Duration(l.early.Swap(0))) }
	g.keys.Now = time.Now
	g.now = time.Now()
	l.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() { l.ended <- struct{}{} }()
		g.gw.ServeHTTP(w, r)
	}))
	t.Cleanup(l.srv.Close)
	return l
}

// send writes r, signed for the public host, to the gateway's socket: a body of size
// bytes of which only sent go out.
func (l *liveGateway) send(r *http.Request, size int, sent []byte) *net.TCPConn {
	l.t.Helper()
	conn, err := net.Dial("tcp", l.srv.Listener.Addr().String())
	if err != nil {
		l.t.Fatal(err)
	}
	l.t.Cleanup(func() { _ = conn.Close() })
	var head bytes.Buffer
	fmt.Fprintf(&head, "%s %s HTTP/1.1\r\nHost: %s\r\nContent-Length: %d\r\n", r.Method, r.URL.RequestURI(), r.Host, size)
	_ = r.Header.Write(&head)
	head.WriteString("\r\n")
	if _, err := conn.Write(append(head.Bytes(), sent...)); err != nil {
		l.t.Fatal(err)
	}
	return conn.(*net.TCPConn)
}

// leaves sends a request and hangs up once reached says where the gateway is with it
// and the client has read the first received bytes of the answer's body, then waits for
// the gateway to be done.
func (l *liveGateway) leaves(r *http.Request, size int, sent []byte, reached <-chan struct{}, received int) {
	l.t.Helper()
	conn := l.send(r, size, sent)
	l.wait(reached, "the request to reach the step the client leaves at")
	if received > 0 {
		resp, err := http.ReadResponse(bufio.NewReader(conn), r)
		if err != nil {
			l.t.Fatal(err)
		}
		if _, err := io.ReadFull(resp.Body, make([]byte, received)); err != nil {
			l.t.Fatal(err)
		}
	}
	_ = conn.Close()
	l.wait(l.ended, "the gateway to end the request")
}

func (l *liveGateway) wait(c <-chan struct{}, what string) {
	l.t.Helper()
	select {
	case <-c:
	case <-time.After(time.Minute):
		l.t.Fatalf("waited a minute for %s", what)
	}
}

// series is every series of a counter that was ever counted, by its labels' values.
func series(t *testing.T, c prometheus.Collector) map[string]float64 {
	t.Helper()
	reg := prometheus.NewRegistry()
	reg.MustRegister(c)
	families, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]float64{}
	for _, f := range families {
		for _, metric := range f.GetMetric() {
			var labels []string
			for _, pair := range metric.GetLabel() {
				labels = append(labels, pair.GetValue())
			}
			if v := metric.GetCounter().GetValue(); v != 0 {
				out[strings.Join(labels, " ")] = v
			}
		}
	}
	return out
}

func wantSeries(t *testing.T, what string, c prometheus.Collector, want map[string]float64) {
	t.Helper()
	if got := series(t, c); !maps.Equal(got, want) {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

// captureLog collects what the standard logger writes during one test.
func captureLog(t *testing.T) func() string {
	t.Helper()
	var mu sync.Mutex
	var buf bytes.Buffer
	out, flags := log.Writer(), log.Flags()
	log.SetFlags(0)
	log.SetOutput(writerFunc(func(p []byte) (int, error) {
		mu.Lock()
		defer mu.Unlock()
		return buf.Write(p)
	}))
	t.Cleanup(func() { log.SetOutput(out); log.SetFlags(flags) })
	return func() string {
		mu.Lock()
		defer mu.Unlock()
		return buf.String()
	}
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

// stallingStore replaces the rig's Wasabi with one that takes takes bytes of a body or
// sends the first sends of a larger object, says so on reached, and then does nothing
// until its caller goes.
func (p *pgRig) stallingStore(takes, sends int) (reached <-chan struct{}) {
	p.t.Helper()
	at := make(chan struct{}, 8)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.CopyN(io.Discard, r.Body, int64(takes))
		if sends > 0 {
			w.Header().Set("Content-Length", fmt.Sprint(2*sends))
			_, _ = w.Write(payload(sends))
			_ = http.NewResponseController(w).Flush()
		}
		at <- struct{}{}
		_, _ = io.Copy(io.Discard, r.Body)
		<-r.Context().Done()
	}))
	p.t.Cleanup(srv.Close)
	p.Svc = objectstorage.NewService(p.Own, storesAt(func(objectstorage.Region) string { return srv.URL }))
	p.Svc.SetUsageSink(p.Own)
	p.gw.cfg.Service = p.Svc
	return at
}

func TestAClientWhoLeavesIsCountedOnlyOnceAnswered(t *testing.T) {
	for _, tc := range []struct {
		name, method string
		// The body the request declares, what of it reached the store, and what of the
		// answer reached the client, before the client left.
		declares, takes, received int

		wantRequests map[string]float64
		wantRows     []string
	}{
		{name: "a get, before the store answers", method: http.MethodGet},
		{name: "a put, partway through its body", method: http.MethodPut, declares: 2000, takes: 1000},
		{name: "a put, before the store answers", method: http.MethodPut, declares: 2000, takes: 2000},
		{
			name: "a get, partway through its body", method: http.MethodGet, received: 50_000,
			wantRequests: map[string]float64{"OK GetObject 200": 1}, wantRows: []string{"allowed " + objectstorage.AuditVerbGetObject},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newPGRig(t)
			p.bucket("bkt", objectstorage.Oregon)
			k := p.newKey(objectstorage.KeyPermissionReadWrite, 0)
			reached := p.stallingStore(tc.takes, 2*tc.received)
			l := serveLive(t, p.rig)
			l.leaves(p.signed(k, tc.method, "/bkt/o", nil), tc.declares, payload(tc.takes), reached, tc.received)

			wantSeries(t, "requests_total", l.m.requests, tc.wantRequests)
			moved := series(t, l.m.bytes)
			if got := int(moved["in"]); got != tc.takes {
				t.Errorf("%d bytes in, want the %d the client sent", got, tc.takes)
			}
			// What the gateway wrote and the client had not read when it left is sent too.
			if got := int(moved["out"]); got < tc.received || got > 2*tc.received {
				t.Errorf("%d bytes out, want at least the %d the client read and no more than the store sent", got, tc.received)
			}
			p.flushMeter()
			if got := p.billedBytes(); got != int64(moved["out"]) {
				t.Errorf("billed %d bytes of download, want the %v sent", got, moved["out"])
			}
			if got := p.Audit.take(); !slices.Equal(got, tc.wantRows) {
				t.Errorf("audit rows = %v, want %v", got, tc.wantRows)
			}
			if got := l.logged(); got != "" {
				t.Errorf("logged %q, want nothing", got)
			}
		})
	}
}

// stallingChecker is an OpenFGA that answers nothing until its caller goes.
type stallingChecker struct{ reached chan struct{} }

func (c stallingChecker) Check(ctx context.Context, _, _, _ string) (bool, error) {
	c.reached <- struct{}{}
	<-ctx.Done()
	return false, fmt.Errorf("openfga check: %w", ctx.Err())
}

// stallingKV is an OpenBao that answers nothing until release closes.
type stallingKV struct {
	*fakekeys.KV
	reached chan struct{}
	release <-chan struct{}
}

func (kv stallingKV) Get(ctx context.Context, path string) (map[string]string, error) {
	kv.reached <- struct{}{}
	<-kv.release
	return kv.KV.Get(ctx, path)
}

// Before an operation runs, the S3SecretStoreErrors alert is the second reader: it
// fires on any authentication that OpenBao failed.
func TestAClientWhoLeavesACheckIsNoFailureOfIt(t *testing.T) {
	for _, tc := range []struct {
		name  string
		stall func(g *rig, reached chan struct{}, release <-chan struct{})
		// A write that could not be authorized leaves its denied row, whoever waits.
		wantRows []string
	}{
		{"the read of the key's secret", func(g *rig, reached chan struct{}, release <-chan struct{}) {
			g.keys = objectstorage.NewAccessKeys(g.repo, stallingKV{g.kv, reached, release})
			g.gw.cfg.Keys = g.keys
		}, nil},
		{"the check of the creator's email", func(g *rig, reached chan struct{}, _ <-chan struct{}) {
			g.gw.cfg.EmailVerification = func(ctx context.Context, _ string) (bool, bool, error) {
				reached <- struct{}{}
				<-ctx.Done()
				return false, false, ctx.Err()
			}
		}, nil},
		{"the authorization check", func(g *rig, reached chan struct{}, _ <-chan struct{}) {
			g.gw.cfg.Base.Authz = stallingChecker{reached}
		}, []string{"denied " + objectstorage.AuditVerbPutObject}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := newRig(t)
			rows := &auditLog{}
			g.gw.cfg.Base.Audit = rows
			k := g.newKey(objectstorage.KeyPermissionReadWrite, 0)
			reached, release := make(chan struct{}, 8), make(chan struct{})
			defer close(release)
			tc.stall(g, reached, release)
			l := serveLive(t, g)
			l.leaves(g.signed(k, http.MethodPut, "/bkt/o", nil), 0, nil, reached, 0)

			wantSeries(t, "requests_total", l.m.requests, nil)
			wantSeries(t, "auth_failures_total", l.m.authFailures, nil)
			if got := rows.take(); !slices.Equal(got, tc.wantRows) {
				t.Errorf("audit rows = %v, want %v", got, tc.wantRows)
			}
			if got := l.logged(); got != "" {
				t.Errorf("logged %q, want nothing", got)
			}
		})
	}
}

// A credential that does not verify is a guess whether or not its client stayed for the
// answer: it still spends the address's budget and shows in the flood alert.
func TestAWrongSignatureCountsThoughItsClientLeft(t *testing.T) {
	g := newRig(t)
	m, _ := newTestMetrics(t, g)
	k := g.newKey(objectstorage.KeyPermissionRead, 0)
	if rec, doc := g.do(g.signed(k, http.MethodGet, "/", nil)); rec.Code != http.StatusOK { // its secret is cached now
		t.Fatalf("a good signature = %d %q", rec.Code, doc.Code)
	}
	gone, hangUp := context.WithCancel(t.Context())
	hangUp()
	r := g.signed(testKey{id: k.id, secret: k.secret + "x"}, http.MethodGet, "/", nil).WithContext(gone)
	client := g.gw.clientKey(r)
	for range objectstorage.MaxFailedAuthsPerMinute {
		func() {
			defer func() {
				if got := recover(); got != http.ErrAbortHandler {
					t.Fatalf("the gateway ended with %v, want the connection aborted", got)
				}
			}()
			g.gw.ServeHTTP(httptest.NewRecorder(), r)
		}()
	}
	wantSeries(t, "auth_failures_total", m.authFailures, map[string]float64{"bad_signature": objectstorage.MaxFailedAuthsPerMinute})
	wantSeries(t, "requests_total", m.requests, map[string]float64{"OK ListBuckets 200": 1})
	if !g.gw.failures.exhausted(client) {
		t.Error("the address still has failed authentications to spend")
	}
}

// The gateway's own deadlines cancel the context of a client that still waits, just as
// one that leaves does. They are failures all the same, as is one during a shutdown.
func TestAFailureUnderAWaitingClientIsCountedAndLogged(t *testing.T) {
	const soon = 300 * time.Millisecond
	for _, tc := range []struct {
		name, method string
		// The body the request declares, and what of it the client sends.
		declares, sends int
		arrange         func(*pgRig, *liveGateway)
	}{
		{"the store is down", http.MethodGet, 0, 0, func(p *pgRig, _ *liveGateway) { p.Fakes[objectstorage.Oregon].SetDown(true) }},
		{"OpenFGA is down", http.MethodGet, 0, 0, func(p *pgRig, _ *liveGateway) {
			chk := newRevocable(p.authz)
			chk.down = true
			p.gw.cfg.Base.Authz = chk
		}},
		{"the request deadline passes", http.MethodGet, 0, 0, func(p *pgRig, l *liveGateway) {
			p.stallingStore(0, 0)
			l.early.Store(int64(RequestDeadline - soon))
		}},
		{"the stream deadline passes", http.MethodPut, 2000, 1000, func(p *pgRig, l *liveGateway) {
			p.stallingStore(0, 0)
			// The stream starts once the request is authorized.
			p.gw.cfg.Base.Authz = checkerFunc(func(ctx context.Context, subject, relation, object string) (bool, error) {
				l.early.Store(int64(objectstorage.StreamDeadline - soon))
				return p.authz.Check(ctx, subject, relation, object)
			})
		}},
		{"the gateway shuts down", http.MethodGet, 0, 0, func(p *pgRig, l *liveGateway) {
			p.Fakes[objectstorage.Oregon].SetDown(true)
			p.gw.cfg.Base.Authz = checkerFunc(func(ctx context.Context, subject, relation, object string) (bool, error) {
				draining := make(chan struct{})
				l.srv.Config.RegisterOnShutdown(func() { close(draining) })
				go func() { _ = l.srv.Config.Shutdown(context.WithoutCancel(ctx)) }()
				<-draining
				return p.authz.Check(ctx, subject, relation, object)
			})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newPGRig(t)
			p.bucket("bkt", objectstorage.Oregon)
			k := p.newKey(objectstorage.KeyPermissionReadWrite, 0)
			l := serveLive(t, p.rig)
			tc.arrange(p, l)
			conn := l.send(p.signed(k, tc.method, "/bkt/o", nil), tc.declares, payload(tc.sends))
			l.wait(l.ended, "the gateway to end the request")
			// Past its own deadline the gateway can no longer write the answer.
			if status := answered(conn); status != 0 && status < http.StatusInternalServerError {
				t.Errorf("answered %d, want a 5xx", status)
			}
			failures := 0.0
			for labels, n := range series(t, l.m.requests) {
				if strings.Contains(labels, " 50") {
					failures += n
				}
			}
			if failures != 1 {
				t.Errorf("requests_total = %v, want one 5xx", series(t, l.m.requests))
			}
			if got := l.logged(); !strings.Contains(got, "s3gw: request ") {
				t.Errorf("logged %q, want the request and what failed", got)
			}
		})
	}
}

type checkerFunc func(ctx context.Context, subject, relation, object string) (bool, error)

func (f checkerFunc) Check(ctx context.Context, subject, relation, object string) (bool, error) {
	return f(ctx, subject, relation, object)
}

var _ core.Checker = checkerFunc(nil)

// answered reads the status of the answer on conn, 0 when it closed without one.
func answered(conn net.Conn) int {
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		return 0
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}

// net/http takes a client that closed its sending side for one that left. It may still
// read, so a put it cut short must not read as stored.
func TestAPutCutShortIsNeverAnsweredAsStored(t *testing.T) {
	p := newPGRig(t)
	p.bucket("bkt", objectstorage.Oregon)
	k := p.newKey(objectstorage.KeyPermissionReadWrite, 0)
	l := serveLive(t, p.rig)
	conn := l.send(p.signed(k, http.MethodPut, "/bkt/o", nil), 2000, payload(1000))
	if err := conn.CloseWrite(); err != nil {
		t.Fatal(err)
	}
	if status := answered(conn); status != 0 && status < http.StatusBadRequest {
		t.Errorf("a put cut short was answered %d", status)
	}
	l.wait(l.ended, "the gateway to end the request")
}
