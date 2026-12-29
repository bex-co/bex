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

package healthprobe

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func serve(t *testing.T, h http.Handler) (addr string, port int) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	host, p, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	port, _ = strconv.Atoi(p)
	return host, port
}

// A status is healthy exactly when it is 2xx or 3xx, as on Render.
func TestHealthy(t *testing.T) {
	for status, want := range map[int]bool{
		100: false, 199: false, 200: true, 204: true, 299: true, 300: true, 301: true, 302: true,
		304: true, 399: true, 400: false, 404: false, 429: false, 500: false, 503: false,
	} {
		if got := Healthy(status); got != want {
			t.Errorf("Healthy(%d) = %v, want %v", status, got, want)
		}
	}
}

// A redirect answers the check and is never followed: the kubelet's HTTP
// prober followed a relative Location and scored the 500 behind it.
func TestCheckNeverFollowsARedirect(t *testing.T) {
	var elsewhere atomic.Int32
	addr, port := serve(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/elsewhere":
			elsewhere.Add(1)
			http.Error(w, "boom", http.StatusInternalServerError)
		case "/rel":
			http.Redirect(w, r, "/elsewhere", http.StatusFound)
		case "/abs":
			http.Redirect(w, r, "https://example.invalid/", http.StatusMovedPermanently)
		case "/ok":
			w.WriteHeader(http.StatusOK)
		case "/missing":
			http.NotFound(w, r)
		default:
			http.Error(w, "boom", http.StatusInternalServerError)
		}
	}))
	for path, wantErr := range map[string]bool{"/ok": false, "/rel": false, "/abs": false, "/missing": true, "/boom": true} {
		err := Check(context.Background(), addr, port, path, "", 2*time.Second)
		if (err != nil) != wantErr {
			t.Errorf("Check(%s) = %v, want error %v", path, err, wantErr)
		}
	}
	if n := elsewhere.Load(); n != 0 {
		t.Fatalf("the redirect target was requested %d times, want 0", n)
	}
}

// The query string reaches the app as authored, and the Host header is the one
// asked for, not the pod address.
func TestCheckSendsPathQueryAndHost(t *testing.T) {
	var gotURI, gotHost string
	addr, port := serve(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotURI, gotHost = r.RequestURI, r.Host
	}))
	if err := Check(context.Background(), addr, port, "/hc?echo_code=302&echo_header=Location:/x", "app.onbex.co", 2*time.Second); err != nil {
		t.Fatal(err)
	}
	if gotURI != "/hc?echo_code=302&echo_header=Location:/x" || gotHost != "app.onbex.co" {
		t.Fatalf("request = %q Host %q", gotURI, gotHost)
	}
	if err := Check(context.Background(), addr, port, "/hc", "", 2*time.Second); err != nil || gotHost != net.JoinHostPort(addr, strconv.Itoa(port)) {
		t.Fatalf("no Host asked for: %v, Host %q", err, gotHost)
	}
}

// w8-routine/437: every check arrives as Render's do, with User-Agent
// "Render/1.0" beside the Host asked for, never Go's default
// "Go-http-client/1.1". Apps compare the string exactly, so it is spelled out
// here rather than read from UserAgent.
func TestCheckSendsRendersUserAgent(t *testing.T) {
	var gotAgent, gotHost string
	addr, port := serve(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAgent, gotHost = r.Header.Get("User-Agent"), r.Host
	}))
	for host, wantHost := range map[string]string{
		"app.onbex.co": "app.onbex.co",
		"":             net.JoinHostPort(addr, strconv.Itoa(port)),
	} {
		if err := Check(context.Background(), addr, port, "/healthz", host, 2*time.Second); err != nil {
			t.Fatal(err)
		}
		if gotAgent != "Render/1.0" || gotHost != wantHost {
			t.Errorf("Host asked %q: got User-Agent %q, Host %q; want Render/1.0, %q", host, gotAgent, gotHost, wantHost)
		}
	}
}

// w34-routine/100: a malformed or scheme-relative path fails closed without
// issuing any HTTP request (never silently falling back to GET / or stripping
// a leading //host).
func TestCheckRejectsMalformedHealthCheckPathWithoutProbing(t *testing.T) {
	var hits atomic.Int32
	addr, port := serve(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	for _, bad := range []string{
		"/health%ZZ",
		"/health\r\nBad: 1",
		"/health with space",
		"//evil.com/health",
		"//",
		"/health#frag",
		"/health?q=%ZZ",
		"healthz",
		"http://evil.com/health",
	} {
		err := Check(t.Context(), addr, port, bad, "", 2*time.Second)
		if err == nil {
			t.Errorf("Check(%q) = nil, want error", bad)
			continue
		}
		if err.Error() != HTTPFailed+": invalid health check path" {
			t.Errorf("Check(%q) = %q, want %q", bad, err.Error(), HTTPFailed+": invalid health check path")
		}
	}
	if n := hits.Load(); n != 0 {
		t.Fatalf("malformed paths sent %d HTTP requests, want 0", n)
	}
}

// A response slower than the timeout fails the check, and a closed port too.
func TestCheckTimeoutAndRefused(t *testing.T) {
	addr, port := serve(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}))
	start := time.Now()
	if err := Check(context.Background(), addr, port, "/", "", 200*time.Millisecond); err == nil {
		t.Fatal("a response slower than the timeout passed")
	}
	if time.Since(start) > 3*time.Second {
		t.Fatalf("timeout not enforced: %v", time.Since(start))
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closedPort := l.Addr().(*net.TCPAddr).Port
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	if err := Check(context.Background(), "127.0.0.1", closedPort, "/", "", time.Second); err == nil {
		t.Fatal("a refused connection passed")
	}
}

// w6/m634: a failed HTTP check is one line in Render's words: the status code
// it answered, the timeout it ran out of, or what the dial got back, without
// the request's URL.
func TestCheckWordsItsFailureAsRender(t *testing.T) {
	addr, port := serve(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/unavailable":
			w.WriteHeader(http.StatusServiceUnavailable)
		case "/slow":
			select {
			case <-r.Context().Done():
			case <-time.After(5 * time.Second):
			}
		}
	}))
	if err := Check(t.Context(), addr, port, "/unavailable", "", 2*time.Second); err == nil ||
		err.Error() != "HTTP health check failed with status code 503" {
		t.Errorf("503: %v", err)
	}
	if err := Check(t.Context(), addr, port, "/slow", "", 200*time.Millisecond); err == nil ||
		err.Error() != "HTTP health check failed (timed out after 0.2 seconds)" {
		t.Errorf("slow: %v", err)
	}
	// A deadline the caller set sooner still reads as the configured timeout:
	// the helper stops short of the kubelet's own, which counts the same 5 s.
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if err := Check(ctx, addr, port, "/slow", "", 5*time.Second); err == nil ||
		err.Error() != "HTTP health check failed (timed out after 5 seconds)" {
		t.Errorf("slow under a shorter deadline: %v", err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closed := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()
	err = Check(t.Context(), "127.0.0.1", closed, "/hc", "", time.Second)
	want := "HTTP health check failed: dial tcp 127.0.0.1:" + strconv.Itoa(closed) + ": connect: connection refused"
	if err == nil || err.Error() != want {
		t.Errorf("refused: %v, want %q", err, want)
	}
}

// Render's timeout reads in whole seconds, one of them singular.
func TestTimeoutFailure(t *testing.T) {
	for timeout, want := range map[time.Duration]string{
		5 * time.Second:         "HTTP health check failed (timed out after 5 seconds)",
		time.Second:             "HTTP health check failed (timed out after 1 second)",
		1500 * time.Millisecond: "HTTP health check failed (timed out after 1.5 seconds)",
	} {
		if got := TimeoutFailure(HTTPFailed, timeout); got != want {
			t.Errorf("TimeoutFailure(%s) = %q, want %q", timeout, got, want)
		}
	}
	if got := TimeoutFailure(TCPFailed, 5*time.Second); got != "TCP health check failed (timed out after 5 seconds)" {
		t.Errorf("TCP: %q", got)
	}
}

// Install copies the executable read-and-execute only, and replaces an existing
// file atomically.
func TestInstall(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "health-probe")
	if err := os.WriteFile(dest, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Install(dest); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(dest)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o555 || info.Size() < 1024 {
		t.Fatalf("installed %v size %d", info.Mode(), info.Size())
	}
	entries, _ := os.ReadDir(filepath.Dir(dest))
	if len(entries) != 1 {
		t.Fatalf("temporary files left behind: %v", entries)
	}
}

// install copies the helpers beside the executable into the destination's
// directory, so a pod that installs them finds ssh-helper where an image
// volume mounts it, and an image without one still installs the probe.
func TestInstallCopiesTheHelpersBesideIt(t *testing.T) {
	image := t.TempDir()
	src := filepath.Join(image, "health-probe")
	for name, body := range map[string]string{"health-probe": "probe", "ssh-helper": "helper"} {
		if err := os.WriteFile(filepath.Join(image, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	volume := t.TempDir()
	if err := install(src, filepath.Join(volume, "health-probe")); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"health-probe": "probe", "ssh-helper": "helper"} {
		path := filepath.Join(volume, name)
		got, err := os.ReadFile(path)
		if err != nil || string(got) != body {
			t.Fatalf("%s = %q, %v; want %q", name, got, err, body)
		}
		if info, _ := os.Stat(path); info.Mode().Perm() != 0o555 {
			t.Errorf("%s installed %v, want r-xr-xr-x", name, info.Mode())
		}
	}

	if err := os.Remove(filepath.Join(image, "ssh-helper")); err != nil {
		t.Fatal(err)
	}
	bare := t.TempDir()
	if err := install(src, filepath.Join(bare, "health-probe")); err != nil {
		t.Fatalf("an image without ssh-helper: %v", err)
	}
	if entries, _ := os.ReadDir(bare); len(entries) != 1 {
		t.Fatalf("installed %v, want the probe alone", entries)
	}
}

// loopbackPorts starts one loopback listener per handler, lowest port first,
// and serves the i-th port with handlers[i]: nil for a port nothing listens
// on, which is released before the call returns.
func loopbackPorts(t *testing.T, handlers ...func(net.Listener)) []int {
	t.Helper()
	ls := make([]net.Listener, len(handlers))
	for i := range ls {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		ls[i] = l
	}
	slices.SortFunc(ls, func(a, b net.Listener) int { return a.Addr().(*net.TCPAddr).Port - b.Addr().(*net.TCPAddr).Port })
	ports := make([]int, len(ls))
	for i, l := range ls {
		ports[i] = l.Addr().(*net.TCPAddr).Port
		if handlers[i] == nil {
			_ = l.Close()
			continue
		}
		t.Cleanup(func() { _ = l.Close() })
		go handlers[i](l)
	}
	return ports
}

// answering serves status on every path and counts the requests for path.
func answering(status int, path string, hits *atomic.Int32) func(net.Listener) {
	return func(l net.Listener) {
		_ = http.Serve(l, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == path && hits != nil {
				hits.Add(1)
			}
			if status/100 == 3 {
				w.Header().Set("Location", "/elsewhere")
			}
			w.WriteHeader(status)
		}))
	}
}

// binary is a listener that speaks another protocol: it writes AMQP's
// protocol header to every connection and closes it, as RabbitMQ's 5672 does
// to an HTTP request.
func binary(l net.Listener) {
	for {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		_, _ = conn.Write([]byte("AMQP\x00\x00\x09\x01"))
		_ = conn.Close()
	}
}

// silent accepts every connection and never answers it.
func silent(t *testing.T) func(net.Listener) {
	var mu sync.Mutex
	var held []net.Conn
	t.Cleanup(func() {
		mu.Lock()
		defer mu.Unlock()
		for _, c := range held {
			_ = c.Close()
		}
	})
	return func(l net.Listener) {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			held = append(held, conn)
			mu.Unlock()
		}
	}
}

func listed(ports ...int) func() []int { return func() []int { return ports } }

// w22/m1236: while a web image's HTTP port is discovered, its Health Check
// Path is checked on the port discovery would choose: the lowest declared
// port answering HTTP, else the lowest listener that does. A declared port
// nothing listens on and a lower listener that speaks another protocol are
// passed over, an undeclared listener answering HTTP below a declared one
// does not take the check from it, and the request is the check's own GET of
// the path, never a GET / first.
func TestCheckPortsChecksThePortDiscoveryWouldChoose(t *testing.T) {
	var hits, roots atomic.Int32
	count := func(l net.Listener) {
		_ = http.Serve(l, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/" {
				roots.Add(1)
			}
			if r.URL.Path == "/health" {
				hits.Add(1)
			}
			w.WriteHeader(http.StatusOK)
		}))
	}

	t.Run("a declared port nothing listens on, then a declared HTTP port", func(t *testing.T) {
		hits.Store(0)
		ports := loopbackPorts(t, nil, count)
		if err := CheckPorts(t.Context(), "127.0.0.1", []int{ports[1], ports[0]}, listed(), nil, "/health", "", 2*time.Second); err != nil {
			t.Fatal(err)
		}
		if hits.Load() != 1 || roots.Load() != 0 {
			t.Fatalf("/health asked %d times and / %d, want the path once and never the root", hits.Load(), roots.Load())
		}
	})

	t.Run("a lower listener that speaks another protocol", func(t *testing.T) {
		hits.Store(0)
		ports := loopbackPorts(t, binary, count)
		if err := CheckPorts(t.Context(), "127.0.0.1", ports, listed(), nil, "/health", "", 2*time.Second); err != nil {
			t.Fatalf("declared: %v", err)
		}
		if err := CheckPorts(t.Context(), "127.0.0.1", nil, listed(ports...), nil, "/health", "", 2*time.Second); err != nil {
			t.Fatalf("listening: %v", err)
		}
		if hits.Load() != 2 {
			t.Fatalf("/health asked %d times, want once per check", hits.Load())
		}
	})

	t.Run("a lower undeclared HTTP listener and a declared port answering 503", func(t *testing.T) {
		ports := loopbackPorts(t, answering(http.StatusOK, "/health", nil), answering(http.StatusServiceUnavailable, "/health", nil))
		err := CheckPorts(t.Context(), "127.0.0.1", []int{ports[1]}, listed(ports...), nil, "/health", "", 2*time.Second)
		if err == nil || err.Error() != "HTTP health check failed with status code 503" {
			t.Fatalf("CheckPorts = %v, want the declared port's 503", err)
		}
	})

	t.Run("no declared port listens and an undeclared listener answers 200", func(t *testing.T) {
		ports := loopbackPorts(t, nil, answering(http.StatusOK, "/health", nil))
		if err := CheckPorts(t.Context(), "127.0.0.1", []int{ports[0]}, listed(ports[1]), nil, "/health", "", 2*time.Second); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("a declared port that answers a redirect", func(t *testing.T) {
		var elsewhere atomic.Int32
		ports := loopbackPorts(t, answering(http.StatusFound, "/elsewhere", &elsewhere))
		if err := CheckPorts(t.Context(), "127.0.0.1", ports, listed(), nil, "/health", "", 2*time.Second); err != nil {
			t.Fatal(err)
		}
		if elsewhere.Load() != 0 {
			t.Fatal("the redirect was followed")
		}
	})

	t.Run("a skipped port that answers HTTP", func(t *testing.T) {
		ports := loopbackPorts(t, answering(http.StatusOK, "/health", nil))
		err := CheckPorts(t.Context(), "127.0.0.1", nil, listed(ports...), ports, "/health", "", 2*time.Second)
		if err == nil || err.Error() != NoOpenPorts {
			t.Fatalf("CheckPorts = %v, want %q: bex's own port is not the service's", err, NoOpenPorts)
		}
	})
}

// w22/m1236: a check on the port discovery would choose fails with one line
// in Render's words: the timeout of a port that accepts and stays silent, which
// ends the whole check, "no open HTTP ports detected" when listeners answer
// another protocol, the refusal when nothing listens, and "no open ports
// detected" when there is no port to try. Listening is read only when no
// declared port answers HTTP.
func TestCheckPortsWordsItsFailureAsRender(t *testing.T) {
	never := func() []int { t.Error("listening read although a declared port answered HTTP"); return nil }
	ports := loopbackPorts(t, silent(t), binary, nil, answering(http.StatusOK, "/health", nil))
	quiet, other, closed, ok := ports[0], ports[1], ports[2], ports[3]
	for _, tc := range []struct {
		name      string
		declared  []int
		listening func() []int
		want      string
	}{
		{"a silent declared port", []int{quiet, ok}, never, "HTTP health check failed (timed out after 0.2 seconds)"},
		{"a listener of another protocol", []int{closed}, listed(other), NoHTTPPorts},
		{"nothing listening", []int{closed}, listed(), "HTTP health check failed: dial tcp 127.0.0.1:" + strconv.Itoa(closed) + ": connect: connection refused"},
		{"no port at all", nil, listed(), NoOpenPorts},
		{"no listener reader", nil, nil, NoOpenPorts},
	} {
		t.Run(tc.name, func(t *testing.T) {
			start := time.Now()
			err := CheckPorts(t.Context(), "127.0.0.1", tc.declared, tc.listening, nil, "/health", "", 200*time.Millisecond)
			if err == nil || err.Error() != tc.want {
				t.Fatalf("CheckPorts = %v, want %q", err, tc.want)
			}
			if elapsed := time.Since(start); elapsed > 2*time.Second {
				t.Fatalf("the check took %s, past its timeout", elapsed)
			}
		})
	}
	if err := CheckPorts(t.Context(), "127.0.0.1", []int{ok}, never, nil, "/health", "", time.Second); err != nil {
		t.Fatal(err)
	}
	if err := CheckPorts(t.Context(), "127.0.0.1", []int{ok}, never, nil, "health", "", time.Second); err == nil ||
		err.Error() != HTTPFailed+": invalid health check path" {
		t.Fatalf("an invalid path: %v", err)
	}
}

// w22/m1236: a pod with only an IPv6 address is checked on it, the port joined
// in brackets, as Check's is.
func TestCheckPortsOnAnIPv6PodAddress(t *testing.T) {
	l, err := net.Listen("tcp", "[::1]:0")
	if err != nil {
		t.Skip("no IPv6 loopback:", err)
	}
	t.Cleanup(func() { _ = l.Close() })
	var host atomic.Value
	go func() {
		_ = http.Serve(l, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { host.Store(r.Host) }))
	}()
	port := l.Addr().(*net.TCPAddr).Port
	if err := CheckPorts(t.Context(), "::1", nil, listed(port), nil, "/health", "", 2*time.Second); err != nil {
		t.Fatal(err)
	}
	if got, want := host.Load(), "[::1]:"+strconv.Itoa(port); got != want {
		t.Fatalf("Host %v, want %q", got, want)
	}
}
