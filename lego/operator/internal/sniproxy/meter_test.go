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

package sniproxy

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"golang.org/x/sys/unix"

	"github.com/bex-co/bex/lego/types/sockbuf"
)

func TestCopyBidirectionalCountsOnlyBackendToClient(t *testing.T) {
	registry := prometheus.NewRegistry()
	meter := NewByteMeter(registry, "test_proxy", "postgres")
	client, proxyClient := net.Pipe()
	proxyBackend, backend := net.Pipe()
	done := make(chan struct{})
	go func() {
		CopyBidirectional(proxyClient, proxyBackend, meter, "tea-one", "dpg-one", "postgres", 0, 0)
		close(done)
	}()

	request := []byte("client request is deliberately larger than response")
	go func() { _, _ = client.Write(request) }()
	gotRequest := make([]byte, len(request))
	if _, err := io.ReadFull(backend, gotRequest); err != nil {
		t.Fatal(err)
	}
	response := []byte("response")
	go func() { _, _ = backend.Write(response) }()
	gotResponse := make([]byte, len(response))
	if _, err := io.ReadFull(client, gotResponse); err != nil {
		t.Fatal(err)
	}
	_ = backend.Close()
	_ = client.Close()
	<-done

	deadline := time.Now().Add(time.Second)
	for testutil.ToFloat64(meter.responseBytes.WithLabelValues("dpg-one", "postgres")) != float64(len(response)) && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if got := testutil.ToFloat64(meter.responseBytes.WithLabelValues("dpg-one", "postgres")); got != float64(len(response)) {
		t.Fatalf("egress counter = %v, want backend response %d (request must be zero)", got, len(response))
	}
}

func TestByteMeterConcurrentAddsAreRaceSafe(t *testing.T) {
	registry := prometheus.NewRegistry()
	meter := NewByteMeter(registry, "race_proxy", "key_value")
	var wg sync.WaitGroup
	for range 100 {
		wg.Go(func() {
			meter.Add("kv-one", "key_value", 7)
		})
	}
	wg.Wait()
	if got := testutil.ToFloat64(meter.responseBytes.WithLabelValues("kv-one", "key_value")); got != 700 {
		t.Fatalf("concurrent counter = %v, want 700", got)
	}
}

func TestByteMeterExportsProcessStartForBoundaryResetDetection(t *testing.T) {
	registry := prometheus.NewRegistry()
	NewByteMeter(registry, "test_proxy", "postgres")
	families, err := registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, family := range families {
		if family.GetName() == "bex_test_proxy_process_start_time_seconds" {
			if len(family.Metric) != 1 || family.Metric[0].GetGauge().GetValue() <= 0 {
				t.Fatalf("invalid process-start metric: %v", family.Metric)
			}
			return
		}
	}
	t.Fatal("process-start metric was not registered")
}

// Billing counts a series that first appears inside an hour from zero
// (w6/133), so a resource's series must be absent until its first copied
// bytes and then stay, at its running total, in every later scrape.
func TestByteMeterSeriesAppearsAtFirstBytesAndStays(t *testing.T) {
	registry := prometheus.NewRegistry()
	meter := NewByteMeter(registry, "series_proxy", "postgres")
	const name = "bex_series_proxy_egress_bytes_total"
	meter.Add("dpg-one", "postgres", 0)
	if got := testutil.CollectAndCount(meter.responseBytes, name); got != 0 {
		t.Fatalf("%d series before any bytes were copied, want 0", got)
	}
	meter.Add("dpg-one", "postgres", 5737)
	for range 3 {
		if err := testutil.GatherAndCompare(registry, strings.NewReader(`
# HELP bex_series_proxy_egress_bytes_total Bytes copied from a managed datastore backend to a public client.
# TYPE bex_series_proxy_egress_bytes_total counter
bex_series_proxy_egress_bytes_total{resource_id="dpg-one",resource_kind="postgres"} 5737
`), name); err != nil {
			t.Fatal(err)
		}
	}
}

// w6/151: the proxies counted a stream's bytes only when it closed, and a
// draining pod exits with its last stream, so the bytes of that stream and of
// every stream its bound closed never reached a scrape. Each write now counts
// as it lands, so a scrape taken while the stream runs reads what it has
// delivered. Loopback TCP is the socket pair the proxies relay, where io.Copy
// splices and reports nothing until the stream ends.
func TestAnOpenStreamsBytesAreCountedAsTheyReachTheClient(t *testing.T) {
	registry := prometheus.NewRegistry()
	meter := NewByteMeter(registry, "open_proxy", "key_value")
	client, proxyClient := tcpPair(t)
	proxyBackend, backend := tcpPair(t)
	done := make(chan struct{})
	go func() {
		CopyBidirectional(proxyClient, proxyBackend, meter, "tea-one", "red-one", "key_value", 0, 0)
		close(done)
	}()
	counted := func() float64 {
		return testutil.ToFloat64(meter.responseBytes.WithLabelValues("red-one", "key_value"))
	}
	delivered := 0
	for _, size := range []int{100 << 10, 7} {
		go func() { _, _ = backend.Write(make([]byte, size)) }()
		if _, err := io.ReadFull(client, make([]byte, size)); err != nil {
			t.Fatal(err)
		}
		delivered += size
		deadline := time.Now().Add(time.Second)
		for counted() != float64(delivered) && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
		}
		if got := counted(); got != float64(delivered) {
			t.Fatalf("an open stream that delivered %d bytes counts %v: its bytes wait for the close", delivered, got)
		}
	}
	_ = client.Close()
	<-done
	if got := counted(); got != float64(delivered) {
		t.Fatalf("the stream counts %v after it closed, want the %d bytes it delivered, once", got, delivered)
	}
}

// w6/151: a drained proxy exits just after a Prometheus scrape that began once
// its last stream had ended, so that scrape read every byte it counted. A
// scrape from before the drain ended, or the kubelet's readiness probe on the
// same path without Prometheus's header, never stands in for it. That scrape
// reads the drained gauge at 1, and every scrape before the drain ended at 0
// (w6/155): the egress meter bills a pod that exits only on that proof.
func TestAwaitFinalScrapeReturnsJustAfterAScrapeReadTheLastBytes(t *testing.T) {
	registry := prometheus.NewRegistry()
	meter := NewByteMeter(registry, "final_proxy", "postgres")
	server := httptest.NewServer(meter.Handler(registry))
	t.Cleanup(server.Close)
	read := func(scrape bool) string {
		req, err := http.NewRequest(http.MethodGet, server.URL+"/metrics", nil)
		if err != nil {
			t.Error(err)
			return ""
		}
		if scrape {
			req.Header.Set("X-Prometheus-Scrape-Timeout-Seconds", "10")
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Error(err)
			return ""
		}
		defer func() { _ = resp.Body.Close() }()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Error(err)
		}
		return string(body)
	}

	const running, drained = `bex_final_proxy_drained{resource_kind="postgres"} 0`, `bex_final_proxy_drained{resource_kind="postgres"} 1`
	meter.Add("dpg-one", "postgres", 4096)
	if body := read(true); !strings.Contains(body, running) {
		t.Fatalf("a scrape before the drain ended does not read %q:\n%s", running, body)
	}
	if meter.AwaitFinalScrape(50 * time.Millisecond) {
		t.Fatal("a scrape from before the call released the wait")
	}
	meter.Add("dpg-one", "postgres", 1904)
	scraped := make(chan string, 1)
	go func() {
		time.Sleep(100 * time.Millisecond)
		read(false)
		time.Sleep(100 * time.Millisecond)
		scraped <- read(true)
	}()
	start := time.Now()
	if !meter.AwaitFinalScrape(5 * time.Second) {
		t.Fatal("no scrape released the wait")
	}
	if waited := time.Since(start); waited < 200*time.Millisecond {
		t.Fatalf("returned after %v, before the scrape: the readiness probe stood in for it", waited)
	}
	const series = `bex_final_proxy_egress_bytes_total{resource_id="dpg-one",resource_kind="postgres"} 6000`
	body := <-scraped
	if !strings.Contains(body, series) {
		t.Fatalf("the scrape that released the wait did not read the last bytes:\n%s", body)
	}
	if !strings.Contains(body, drained) {
		t.Fatalf("the scrape that released the wait does not read %q:\n%s", drained, body)
	}
}

// TestARelayBoundsWhatWaitsForAPeer: while a stream runs, both of its sockets
// leave at most sockbuf.MaxUnsent waiting for a peer that has stopped reading.
func TestARelayBoundsWhatWaitsForAPeer(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("sockbuf sets Linux's socket options only")
	}
	client, proxyClient := tcpPair(t)
	proxyBackend, backend := tcpPair(t)
	relay(proxyClient, proxyBackend, 0, 0)
	echoThrough(t, client, backend)
	for side, conn := range map[string]net.Conn{"client": proxyClient, "backend": proxyBackend} {
		if got := socketOption(t, conn, unix.IPPROTO_TCP, unix.TCP_NOTSENT_LOWAT); got != sockbuf.MaxUnsent {
			t.Errorf("the %s's socket leaves up to %d bytes waiting, want %d", side, got, sockbuf.MaxUnsent)
		}
	}
}

// TestARelayCountsItsStoreSideBuffer: a stream's receive buffer towards its
// store grows only within storeBuffers, and every byte arrives without it.
func TestARelayCountsItsStoreSideBuffer(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("sockbuf sets Linux's socket options only")
	}
	before := storeBuffers
	t.Cleanup(func() { storeBuffers = before })
	storeBuffers = sockbuf.NewBudget(0, 0)

	client, proxyClient := tcpPair(t)
	proxyBackend, backend := tcpPair(t)
	start := socketOption(t, proxyBackend, unix.SOL_SOCKET, unix.SO_RCVBUF)
	done := relay(proxyClient, proxyBackend, 0, 0)
	const size = 32 << 20
	go func() { _, _ = backend.Write(make([]byte, size)) }()
	_ = client.SetReadDeadline(time.Now().Add(30 * time.Second))
	// A client that takes its time lets the store fill the buffer, which is what
	// the kernel grows it for.
	for got := 0; got < size; got += size / 32 {
		time.Sleep(4 * time.Millisecond)
		if _, err := io.CopyN(io.Discard, client, size/32); err != nil {
			t.Fatalf("after %d of %d bytes: %v", got, size, err)
		}
	}
	if got := socketOption(t, proxyBackend, unix.SOL_SOCKET, unix.SO_RCVBUF); got != start {
		t.Errorf("the buffer towards the store went from %d to %d bytes with no budget", start, got)
	}
	_ = client.Close()
	<-done
}

// echoThrough passes one message each way over a relayed stream.
func echoThrough(t *testing.T, client, backend net.Conn) {
	t.Helper()
	for _, way := range []struct{ from, to net.Conn }{{client, backend}, {backend, client}} {
		_ = way.to.SetReadDeadline(time.Now().Add(5 * time.Second))
		if _, err := way.from.Write([]byte("message")); err != nil {
			t.Fatal(err)
		}
		if _, err := io.ReadFull(way.to, make([]byte, len("message"))); err != nil {
			t.Fatal(err)
		}
	}
}

// socketOption reads one integer option of conn's TCP socket.
func socketOption(t *testing.T, conn net.Conn, level, name int) int {
	t.Helper()
	raw, err := conn.(*net.TCPConn).SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	var value int
	var optErr error
	if err := raw.Control(func(fd uintptr) {
		value, optErr = unix.GetsockoptInt(int(fd), level, name)
	}); err != nil {
		t.Fatal(err)
	}
	if optErr != nil {
		t.Fatal(optErr)
	}
	return value
}
