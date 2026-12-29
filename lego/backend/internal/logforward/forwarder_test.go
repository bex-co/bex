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

package logforward

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"fmt"
	"io"
	"maps"
	"math/big"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/logstreams"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/types/netutil"
)

// --- a TLS syslog receiver ----------------------------------------------------

type testCA struct {
	pool *x509.CertPool
	cert tls.Certificate
}

func newTestCert(t *testing.T) testCA {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "receiver"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		DNSNames: []string{"a.example.com", "b.example.com", "slow.example.com", "http-intake.logs.datadoghq.com", "logs-01.loggly.com", "logs7.papertrailapp.com", "newrelic.syslog.nr-data.net", "newrelic.syslog.eu.nr-data.net", "syslog.collection.us2.sumologic.com", "syslog.collector.na-01.cloud.solarwinds.com", "syslog.eu2.coralogix.com", "syslog.observability.app.launchdarkly.com"}, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")},
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true, IsCA: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	leaf, _ := x509.ParseCertificate(der)
	pool := x509.NewCertPool()
	pool.AddCert(leaf)
	return testCA{pool: pool, cert: tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}}
}

// receiver accepts TLS connections and collects octet-counted syslog messages.
type receiver struct {
	ln   net.Listener
	mu   sync.Mutex
	msgs []string
	stop chan struct{}
	// block makes the receiver accept but never read, as a stalled provider.
	block bool
}

func newReceiver(t *testing.T, ca testCA, block bool) *receiver {
	t.Helper()
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{ca.cert}, MinVersion: tls.VersionTLS12})
	if err != nil {
		t.Fatal(err)
	}
	r := &receiver{ln: ln, stop: make(chan struct{}), block: block}
	t.Cleanup(func() { close(r.stop); _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go r.serve(c)
		}
	}()
	return r
}

func (r *receiver) serve(c net.Conn) {
	defer c.Close()
	if r.block {
		<-r.stop
		return
	}
	br := bufio.NewReader(c)
	for {
		lenStr, err := br.ReadString(' ')
		if err != nil {
			return
		}
		n, err := strconv.Atoi(strings.TrimSpace(lenStr))
		if err != nil {
			return
		}
		buf := make([]byte, n)
		if _, err := io.ReadFull(br, buf); err != nil {
			return
		}
		r.mu.Lock()
		r.msgs = append(r.msgs, string(buf))
		r.mu.Unlock()
	}
}

func (r *receiver) lines() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.msgs...)
}

func (r *receiver) wait(t *testing.T, n int) []string {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if got := r.lines(); len(got) >= n {
			return got
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("receiver got %d lines, want %d: %v", len(r.lines()), n, r.lines())
	return nil
}

// dialerTo routes an endpoint name to a local receiver, verifying its certificate.
func dialerTo(ca testCA, addrs map[string]string) Dialer {
	return func(ctx context.Context, endpoint string) (net.Conn, error) {
		host, _, _ := net.SplitHostPort(endpoint)
		addr, ok := addrs[endpoint]
		if !ok {
			return nil, errors.New("no route")
		}
		d := tls.Dialer{Config: &tls.Config{RootCAs: ca.pool, ServerName: host, MinVersion: tls.VersionTLS12}}
		return d.DialContext(ctx, "tcp", addr)
	}
}

// --- fakes ----------------------------------------------------------------------

type fakeSettings struct {
	mu   sync.Mutex
	rows []store.LogStreamSetting
}

func (f *fakeSettings) ListAllLogStreamSettings(context.Context) ([]store.LogStreamSetting, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]store.LogStreamSetting(nil), f.rows...), nil
}

func (f *fakeSettings) set(rows ...store.LogStreamSetting) {
	f.mu.Lock()
	f.rows = rows
	f.mu.Unlock()
}

type fakeTokens map[string]string

func (f fakeTokens) Get(_ context.Context, path string) (map[string]string, error) {
	if v, ok := f[path]; ok {
		return map[string]string{logstreams.SecretKey: v}, nil
	}
	return nil, core.ErrNotFound
}

type fakeLister Directory

func (f fakeLister) Resources(context.Context) (Directory, error) { return Directory(f), nil }

// fakeSource answers each workspace's lines in the window, as Loki would.
type fakeSource map[string][]Entry

func (f fakeSource) Query(_ context.Context, ws string, start, end time.Time, limit int) ([]Entry, error) {
	var out []Entry
	for _, e := range f[ws] {
		if !e.Time.Before(start) && e.Time.Before(end) && len(out) < limit {
			out = append(out, e)
		}
	}
	return out, nil
}

func appLine(at time.Time, app, level, msg string) Entry {
	return Entry{Time: at, Line: msg, Labels: map[string]string{"type": "app", "container": "app", "app": app, "pod": app + "-7d9f-x7k2p", "level": level}}
}

func counter(t *testing.T, reg *prometheus.Registry, name string) float64 {
	t.Helper()
	mfs, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	var total float64
	for _, mf := range mfs {
		if mf.GetName() != name {
			continue
		}
		for _, m := range mf.GetMetric() {
			total += value(m)
		}
	}
	return total
}

func value(m *dto.Metric) float64 {
	if m.Counter != nil {
		return m.Counter.GetValue()
	}
	return m.Gauge.GetValue()
}

var t0 = time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)

// --- tests -----------------------------------------------------------------------

func TestFormatMatchesRendersExample(t *testing.T) {
	got := string(FormatTo("", Line{
		Time: time.Date(2021, 4, 1, 0, 0, 0, 0, time.UTC), Level: "info", Slug: "test-service", Type: "cron", Instance: "12345",
		ResourceID: "cron-12345", Message: "hello this is a test",
	}, ""))
	want := "<6>1 2021-04-01T00:00:00Z test-service cron-12345 - cron-12345 - hello this is a test"
	if got != want {
		t.Fatalf("Format =\n %s\nwant\n %s", got, want)
	}
	if framed := string(Frame([]byte(want))); framed != fmt.Sprintf("%d %s", len(want), want) {
		t.Fatalf("Frame = %q", framed)
	}
}

func TestFormatMapsRendersLevelsAndKeepsTheMessageWhole(t *testing.T) {
	for level, pri := range map[string]int{"emergency": 0, "alert": 1, "critical": 2, "error": 3, "warning": 4, "notice": 5, "info": 6, "debug": 7, "": 6, "mystery": 6, "ERROR": 3} {
		if got := string(FormatTo("", Line{Time: t0, Level: level, Slug: "s", Type: "web", Instance: "1", ResourceID: "srv-1", Message: "m"}, "")); !strings.HasPrefix(got, fmt.Sprintf("<%d>1 ", pri)) {
			t.Errorf("level %q = %s, want severity %d", level, got, pri)
		}
	}
	line := Line{Time: t0, Slug: "my service\n", Type: "web", Instance: "1", ResourceID: "srv-1", Message: "a\nb\r\n"}
	got := string(FormatTo("", line, "tok]en"))
	if !strings.Contains(got, " my-service ") && !strings.Contains(got, " myservice ") {
		t.Errorf("a slug with whitespace must stay one header field: %s", got)
	}
	if !strings.HasSuffix(got, "a\nb") || !strings.Contains(got, " - tok]en a") {
		t.Errorf("message or token field wrong: %q", got)
	}
}

func newForwarder(ca testCA, settings *fakeSettings, tokens fakeTokens, dir Directory, src Source, addrs map[string]string, reg *prometheus.Registry) *Forwarder {
	return &Forwarder{
		Settings: settings, Tokens: tokens, Resources: fakeLister(dir), Source: src,
		Dial: dialerTo(ca, addrs), Metrics: NewMetrics(reg),
		Config: Config{Interval: time.Hour, SyncEvery: time.Hour, Lags: []time.Duration{time.Second}, Sender: Options{Buffer: 50, MinBackoff: time.Millisecond, MaxBackoff: 5 * time.Millisecond}},
		Now:    func() time.Time { return t0.Add(10 * time.Second) },
	}
}

func TestEachWorkspaceReachesItsOwnReceiverOnly(t *testing.T) {
	ca := newTestCert(t)
	ra, rb := newReceiver(t, ca, false), newReceiver(t, ca, false)
	settings := &fakeSettings{}
	settings.set(
		store.LogStreamSetting{WorkspaceID: "tea-a", Setting: "send", Endpoint: "a.example.com:6514", HasToken: true},
		store.LogStreamSetting{WorkspaceID: "tea-b", Setting: "send", Endpoint: "b.example.com:6514"},
		// tea-a drops its worker and sends its cron job to b's receiver.
		store.LogStreamSetting{WorkspaceID: "tea-a", ResourceID: "srv-worker", Setting: "drop"},
		store.LogStreamSetting{WorkspaceID: "tea-a", ResourceID: "srv-cron", Setting: "send", Endpoint: "b.example.com:6514"},
	)
	dir := Directory{
		"tea-a": {"app/web": {ID: "srv-web", Slug: "web", Type: "web"}, "app/worker": {ID: "srv-worker", Slug: "worker", Type: "worker"}, "app/cron": {ID: "srv-cron", Slug: "cron", Type: "cron"}},
		"tea-b": {"app/api": {ID: "srv-api", Slug: "api", Type: "pserv"}},
	}
	src := fakeSource{
		"tea-a": {appLine(t0, "web", "info", "a-web"), appLine(t0.Add(time.Second), "worker", "info", "a-worker"), appLine(t0.Add(2*time.Second), "cron", "error", "a-cron")},
		"tea-b": {appLine(t0, "api", "warning", "b-api")},
	}
	reg := prometheus.NewRegistry()
	f := newForwarder(ca, settings, fakeTokens{logstreams.SecretPath("tea-a", ""): "tok-a"},
		dir, src, map[string]string{"a.example.com:6514": ra.ln.Addr().String(), "b.example.com:6514": rb.ln.Addr().String()}, reg)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f.Sync(ctx)
	t.Cleanup(f.Stop)
	for _, ws := range []string{"tea-a", "tea-b"} {
		f.tick(ctx, ws, f.readFrom(t0.Add(-time.Second)))
	}

	gotA := ra.wait(t, 1)
	if len(gotA) != 1 || gotA[0] != "<6>1 2026-12-12T10:00:00Z web web-x7k2p - srv-web [tok-a] a-web" {
		t.Errorf("tea-a's receiver = %q; want only its web service's line, formatted as Render's, with its token", gotA)
	}
	gotB := rb.wait(t, 2)
	joined := strings.Join(gotB, "\n")
	if len(gotB) != 2 || !strings.Contains(joined, "b-api") || !strings.Contains(joined, "a-cron") || strings.Contains(joined, "a-worker") || strings.Contains(joined, "a-web") {
		t.Errorf("tea-b's receiver = %q; want its api line and tea-a's redirected cron line, never the dropped worker", gotB)
	}
	time.Sleep(50 * time.Millisecond)
	if n := len(ra.lines()); n != 1 {
		t.Errorf("tea-a's receiver later holds %d lines, want 1", n)
	}
}

func TestSettingsChangesApplyOnTheNextSyncWithoutARestart(t *testing.T) {
	ca := newTestCert(t)
	ra, rb := newReceiver(t, ca, false), newReceiver(t, ca, false)
	settings := &fakeSettings{}
	settings.set(store.LogStreamSetting{WorkspaceID: "tea-a", Setting: "send", Endpoint: "a.example.com:6514"})
	dir := Directory{"tea-a": {"app/web": {ID: "srv-web", Slug: "web", Type: "web"}}}
	src := fakeSource{"tea-a": {appLine(t0, "web", "info", "one"), appLine(t0.Add(time.Second), "web", "info", "two")}}
	f := newForwarder(ca, settings, nil, dir, src, map[string]string{"a.example.com:6514": ra.ln.Addr().String(), "b.example.com:6514": rb.ln.Addr().String()}, prometheus.NewRegistry())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f.Sync(ctx)
	t.Cleanup(f.Stop)
	f.tick(ctx, "tea-a", f.readFrom(t0.Add(-time.Second)))
	ra.wait(t, 2)

	settings.set(store.LogStreamSetting{WorkspaceID: "tea-a", Setting: "send", Endpoint: "b.example.com:6514"})
	f.Sync(ctx)
	f.tick(ctx, "tea-a", f.readFrom(t0.Add(-time.Second)))
	rb.wait(t, 2)

	settings.set()
	f.Sync(ctx)
	if n, _, _ := f.Health(); n != 0 {
		t.Errorf("a workspace with no stream still holds %d senders", n)
	}
}

func TestAStalledReceiverCostsOnlyItsOwnBuffer(t *testing.T) {
	ca := newTestCert(t)
	slow, fast := newReceiver(t, ca, true), newReceiver(t, ca, false)
	settings := &fakeSettings{}
	settings.set(
		store.LogStreamSetting{WorkspaceID: "tea-a", Setting: "send", Endpoint: "slow.example.com:6514"},
		store.LogStreamSetting{WorkspaceID: "tea-b", Setting: "send", Endpoint: "b.example.com:6514"},
	)
	dir := Directory{"tea-a": {"app/web": {ID: "srv-web", Slug: "web", Type: "web"}}, "tea-b": {"app/api": {ID: "srv-api", Slug: "api", Type: "pserv"}}}
	var aLines, bLines []Entry
	for i := range 400 {
		aLines = append(aLines, appLine(t0.Add(time.Duration(i)*time.Millisecond), "web", "info", strings.Repeat("x", 4096)))
	}
	for i := range 20 {
		bLines = append(bLines, appLine(t0.Add(time.Duration(i)*time.Millisecond), "api", "info", fmt.Sprintf("b-%d", i)))
	}
	reg := prometheus.NewRegistry()
	f := newForwarder(ca, settings, nil, dir, fakeSource{"tea-a": aLines, "tea-b": bLines},
		map[string]string{"slow.example.com:6514": slow.ln.Addr().String(), "b.example.com:6514": fast.ln.Addr().String()}, reg)
	f.Config.PageLimit = 1000
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f.Sync(ctx)
	t.Cleanup(f.Stop)
	f.tick(ctx, "tea-a", f.readFrom(t0.Add(-time.Second)))
	f.tick(ctx, "tea-b", f.readFrom(t0.Add(-time.Second)))

	if got := fast.wait(t, 20); len(got) != 20 {
		t.Fatalf("the healthy receiver got %d lines, want 20", len(got))
	}
	// The stalled receiver's 400 lines exceed the 50-line buffer plus what the
	// socket takes: the oldest are dropped and counted.
	deadline := time.Now().Add(5 * time.Second)
	for counter(t, reg, "bex_log_forwarder_lines_dropped_total") == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if counter(t, reg, "bex_log_forwarder_lines_dropped_total") == 0 {
		t.Error("a stalled destination dropped nothing past its bounded buffer")
	}
	if _, _, oldest := f.Health(); oldest <= 0 {
		t.Errorf("the oldest buffered age = %v, want a positive age while a line waits", oldest)
	}
}

func TestADestinationThatIsNotPublicIsNeverDialed(t *testing.T) {
	dial := DialTLS(time.Second)
	for _, endpoint := range []string{
		"127.0.0.1:6514", "10.1.2.3:6514", "172.16.5.5:6514", "192.168.1.1:6514", "169.254.169.254:80", "[fd00::1]:6514", "[::1]:6514", "100.64.0.9:6514",
		// A name that resolves to a loopback address after the write-time check
		// passed: the dialer resolves again and refuses it.
		"localhost:6514",
	} {
		_, err := dial(context.Background(), endpoint)
		if !errors.Is(err, netutil.ErrBlockedAddress) {
			t.Errorf("DialTLS(%q) = %v, want the blocked-address refusal", endpoint, err)
		}
	}
}

func TestABlockedDestinationIsCountedAndKeepsItsLines(t *testing.T) {
	reg := prometheus.NewRegistry()
	m := NewMetrics(reg)
	s := NewSender(Spec{Workspace: "tea-a", Endpoint: "127.0.0.1:6514"}, DialTLS(time.Second), Options{Buffer: 3, MinBackoff: time.Millisecond, MaxBackoff: 2 * time.Millisecond}, m)
	defer s.Close()
	for i := range 5 {
		s.Enqueue([]byte(fmt.Sprintf("m%d", i)))
	}
	deadline := time.Now().Add(3 * time.Second)
	for counter(t, reg, "bex_log_forwarder_send_failures_total") == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if counter(t, reg, "bex_log_forwarder_send_failures_total") == 0 {
		t.Fatal("a refused dial was not counted as a failure")
	}
	if got := counter(t, reg, "bex_log_forwarder_lines_dropped_total"); got != 2 {
		t.Errorf("dropped = %v, want 2: five lines into a buffer of three drop the two oldest, and only those", got)
	}
	if got := counter(t, reg, "bex_log_forwarder_lines_sent_total"); got != 0 {
		t.Errorf("sent = %v, want 0", got)
	}
	if !s.Failing() {
		t.Error("a destination whose dial is refused does not report failing")
	}
}

func TestResumesFromNowAndNeverReplaysAnEarlierLine(t *testing.T) {
	ca := newTestCert(t)
	ra := newReceiver(t, ca, false)
	settings := &fakeSettings{}
	settings.set(store.LogStreamSetting{WorkspaceID: "tea-a", Setting: "send", Endpoint: "a.example.com:6514"})
	dir := Directory{"tea-a": {"app/web": {ID: "srv-web", Slug: "web", Type: "web"}}}
	// One line is older than the forwarder's start (t0+10s) and one is after.
	src := fakeSource{"tea-a": {appLine(t0, "web", "info", "old"), appLine(t0.Add(10*time.Second), "web", "info", "new")}}
	f := newForwarder(ca, settings, nil, dir, src, map[string]string{"a.example.com:6514": ra.ln.Addr().String()}, prometheus.NewRegistry())
	f.Now = func() time.Time { return t0.Add(12 * time.Second) }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f.Sync(ctx)
	t.Cleanup(f.Stop)
	r := f.readFrom(t0.Add(10 * time.Second))
	f.tick(ctx, "tea-a", r)
	got := ra.wait(t, 1)
	if len(got) != 1 || !strings.HasSuffix(got[0], "new") {
		t.Fatalf("got %q, want only the new line", got)
	}
	cursor := r.cursors[0]
	if f.tick(ctx, "tea-a", r); !r.cursors[0].Equal(cursor) {
		t.Errorf("a tick with nothing new moved the cursor to %v from %v", r.cursors[0], cursor)
	}
	time.Sleep(30 * time.Millisecond)
	if n := len(ra.lines()); n != 1 {
		t.Errorf("a line was delivered twice: %d lines", n)
	}
}

// lateSource answers as Loki does while its shipper is behind: a line can be
// read only once it has arrived, however old its own time is.
type lateSource struct {
	now     func() time.Time
	entries []Entry
	arrives []time.Time
}

func (l lateSource) Query(ctx context.Context, ws string, start, end time.Time, limit int) ([]Entry, error) {
	var here []Entry
	for i, e := range l.entries {
		if !l.arrives[i].After(l.now()) {
			here = append(here, e)
		}
	}
	return fakeSource{ws: here}.Query(ctx, ws, start, end, limit)
}

// A burst reaches Loki over many seconds with the times it was written at:
// 6,000 lines took 10.3 s on production, and the forwarder, which read each
// moment once, two seconds later, sent 2,730 of them and counted no loss
// (w6/m1002, 2026-12-29).
func TestALineThatReachesLokiLateIsSentOnce(t *testing.T) {
	ca := newTestCert(t)
	ra := newReceiver(t, ca, false)
	settings := &fakeSettings{}
	settings.set(store.LogStreamSetting{WorkspaceID: "tea-a", Setting: "send", Endpoint: "a.example.com:6514"})
	dir := Directory{"tea-a": {"app/web": {ID: "srv-web", Slug: "web", Type: "web"}}}
	var clock atomic.Int64
	now := func() time.Time { return t0.Add(time.Duration(clock.Load())) }
	src := lateSource{now: now}
	want := map[string]bool{}
	add := func(msg string, wrote, arrives time.Duration) {
		src.entries = append(src.entries, appLine(t0.Add(wrote), "web", "info", msg))
		src.arrives = append(src.arrives, t0.Add(arrives))
		want[msg] = true
	}
	// Forty lines written within 40 ms arrive over 10 s, and one written
	// while the shipper restarted arrives 100 s later.
	for i := range 40 {
		add(fmt.Sprintf("burst-%02d", i), time.Duration(i)*time.Millisecond, time.Duration(i+1)*250*time.Millisecond)
	}
	add("restart", time.Second, 101*time.Second)
	f := newForwarder(ca, settings, nil, dir, src, map[string]string{"a.example.com:6514": ra.ln.Addr().String()}, prometheus.NewRegistry())
	f.Config.Lags, f.Now = nil, now
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f.Sync(ctx)
	t.Cleanup(f.Stop)

	r := f.readFrom(t0)
	step := func(until time.Duration) {
		for now().Before(t0.Add(until)) {
			clock.Add(int64(5 * time.Second))
			f.tick(ctx, "tea-a", r)
		}
	}
	step(20 * time.Second)
	if n := len(ra.wait(t, 40)); n != 40 {
		t.Fatalf("%d of the burst's 40 lines were sent 20 s after it", n)
	}
	step(3 * time.Minute)
	got := map[string]bool{}
	for _, l := range ra.wait(t, len(want)) {
		got[l[strings.LastIndexByte(l, ' ')+1:]] = true
	}
	if !maps.Equal(got, want) {
		t.Errorf("sent %d of %d lines", len(got), len(want))
	}
	time.Sleep(30 * time.Millisecond)
	if n := len(ra.lines()); n != len(want) {
		t.Errorf("%d lines were sent for %d written", n, len(want))
	}
	if len(r.settled) != 0 {
		t.Errorf("%d lines are remembered after the last read has passed them", len(r.settled))
	}
}

// A new service's first lines can be read before the directory lists it.
func TestANewServicesFirstLinesAreSentOnceItIsListed(t *testing.T) {
	ca := newTestCert(t)
	ra := newReceiver(t, ca, false)
	settings := &fakeSettings{}
	settings.set(store.LogStreamSetting{WorkspaceID: "tea-a", Setting: "send", Endpoint: "a.example.com:6514"})
	dir := Directory{"tea-a": {}}
	reg := prometheus.NewRegistry()
	f := newForwarder(ca, settings, nil, dir, fakeSource{"tea-a": {appLine(t0, "web", "info", "first"), appLine(t0, "gone", "info", "never")}},
		map[string]string{"a.example.com:6514": ra.ln.Addr().String()}, reg)
	f.Config.Lags = []time.Duration{time.Second, 11 * time.Second}
	var clock atomic.Int64
	clock.Store(int64(10 * time.Second))
	f.Now = func() time.Time { return t0.Add(time.Duration(clock.Load())) }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f.Sync(ctx)
	t.Cleanup(f.Stop)

	r := f.readFrom(t0.Add(-time.Second))
	f.tick(ctx, "tea-a", r)
	if n := counter(t, reg, "bex_log_forwarder_lines_unrouted_total"); n != 0 {
		t.Errorf("%v lines were given up before the last read", n)
	}
	dir["tea-a"]["app/web"] = Resource{ID: "srv-web", Slug: "web", Type: "web"}
	clock.Store(int64(15 * time.Second))
	f.tick(ctx, "tea-a", r)
	if got := ra.wait(t, 1); len(got) != 1 || !strings.HasSuffix(got[0], "first") {
		t.Errorf("got %q, want the new service's first line", got)
	}
	if n := counter(t, reg, "bex_log_forwarder_lines_unrouted_total"); n != 1 {
		t.Errorf("%v lines are counted as unrouted, want the 1 no resource owns", n)
	}
}

func TestOnlyApplicationDatastoreAndKeyValueStreamsAreRouted(t *testing.T) {
	dir := Directory{"tea-a": {
		"app/web": {ID: "srv-web", Slug: "web", Type: "web"}, "database/dpg-1": {ID: "dpg-1", Slug: "db", Type: "postgres"},
		"keyvalue/red-1": {ID: "red-1", Slug: "cache", Type: "keyvalue"},
	}}
	for name, tc := range map[string]struct {
		labels map[string]string
		want   string
	}{
		"app":               {map[string]string{"type": "app", "container": "app", "app": "web"}, "srv-web"},
		"a sidecar":         {map[string]string{"type": "app", "container": "istio", "app": "web"}, "NONE"},
		"postgres":          {map[string]string{"type": "app", "container": "postgres", "database": "dpg-1"}, "dpg-1"},
		"postgres before":   {map[string]string{"type": "postgres", "container": "postgres", "database": "dpg-1"}, "dpg-1"},
		"a read replica":    {map[string]string{"type": "app", "container": "postgres", "database": "dpg-1-ro-ab12cd34"}, "dpg-1"},
		"key value":         {map[string]string{"type": "keyvalue", "keyvalue": "red-1"}, "red-1"},
		"a request line":    {map[string]string{"type": "request", "app": "web"}, "NONE"},
		"a build line":      {map[string]string{"type": "build", "app": "web"}, "NONE"},
		"an unknown app":    {map[string]string{"type": "app", "container": "app", "app": "gone"}, "NONE"},
		"another workspace": {map[string]string{"type": "app", "container": "app", "app": "web", "namespace": "tea-b"}, "srv-web"},
	} {
		r, ok := dir.resource("tea-a", tc.labels)
		if got := r.ID; (tc.want == "NONE") == ok || (ok && got != tc.want) {
			t.Errorf("%s: resource = %q (%v), want %s", name, got, ok, tc.want)
		}
	}
	if _, ok := dir.resource("tea-b", map[string]string{"type": "app", "container": "app", "app": "web"}); ok {
		t.Error("tea-b resolved tea-a's service")
	}
	if got := Selector("tea-a"); got != `{namespace="tea-a", type=~"app|postgres|keyvalue"}` {
		t.Errorf("Selector = %s", got)
	}
}
