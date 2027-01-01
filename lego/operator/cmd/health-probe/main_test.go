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

package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

// fakeDrain points the checks at loopback and records the drain's sleep
// instead of taking it.
func fakeDrain(t *testing.T) *[]time.Duration {
	t.Helper()
	slept := &[]time.Duration{}
	oldAddrs, oldListening, oldSleep := podAddrs, listening, drainSleep
	podAddrs = func() []string { return []string{"127.0.0.1"} }
	listening = func() []int { return nil }
	drainSleep = func(d time.Duration) { *slept = append(*slept, d) }
	t.Cleanup(func() { podAddrs, listening, drainSleep = oldAddrs, oldListening, oldSleep })
	return slept
}

// serveStatus serves status on loopback and returns its port.
func serveStatus(t *testing.T, status int, delay time.Duration) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(delay)
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	return strconv.Itoa(srv.Listener.Addr().(*net.TCPAddr).Port)
}

// closedPort is a loopback port nothing listens on.
func closedPort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
	_ = l.Close()
	return port
}

// w4/m353: the preStop drain waits only for an instance that passes its own
// health check. A failing one — out of rotation, or being restarted by its
// liveness probe — returns at once, and it has no failure exit, so the hook
// can never hold up termination.
func TestDrainWaitsOnlyForAPassingInstance(t *testing.T) {
	healthy := serveStatus(t, http.StatusOK, 0)
	failing := serveStatus(t, http.StatusInternalServerError, 0)
	slow := serveStatus(t, http.StatusOK, 2*time.Second)
	for _, tc := range []struct {
		name      string
		args      []string
		wantSleep bool
	}{
		{"http check passes", []string{"--seconds", "60", "check", "--port", healthy, "--path", "/health"}, true},
		{"http check on the discovered port passes", []string{"--seconds", "60", "check",
			"--ports", closedPort(t) + "," + healthy, "--skip", "18012,18013,19099", "--path", "/health"}, true},
		{"http check on the discovered port answers 500", []string{"--seconds", "60", "check",
			"--ports", failing, "--path", "/health"}, false},
		{"tcp check passes", []string{"--seconds", "60", "tcp", "--port", healthy}, true},
		{"http check answers 500", []string{"--seconds", "60", "check", "--port", failing, "--path", "/health"}, false},
		{"http check refused", []string{"--seconds", "60", "check", "--port", closedPort(t), "--path", "/health"}, false},
		{"http check times out", []string{"--seconds", "60", "check", "--port", slow, "--timeout", "100ms"}, false},
		{"tcp check refused", []string{"--seconds", "60", "tcp", "--port", closedPort(t)}, false},
		{"no seconds", []string{"tcp", "--port", healthy}, false},
		{"no check", []string{"--seconds", "60"}, false},
		{"unknown check", []string{"--seconds", "60", "ping", "--port", healthy}, false},
		{"bad check flag", []string{"--seconds", "60", "check", "--port", "x"}, false},
		{"bad port list", []string{"--seconds", "60", "check", "--ports", "80,x", "--path", "/health"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			slept := fakeDrain(t)
			start := time.Now()
			drain(tc.args)
			if elapsed := time.Since(start); elapsed > time.Second {
				t.Fatalf("drain took %s outside its sleep, want it at once", elapsed)
			}
			if tc.wantSleep {
				if len(*slept) != 1 || (*slept)[0] != 60*time.Second {
					t.Fatalf("slept %v, want the 60 s drain", *slept)
				}
			} else if len(*slept) != 0 {
				t.Fatalf("slept %v, want no drain", *slept)
			}
		})
	}
}

// w6/m634: a failed check prints exactly one line, in Render's words, and a
// check slower than its 5 s timeout gives up soon enough to print it before the
// kubelet's own 5 s probe timeout kills the command and keeps no output.
func TestCheckPrintsOneLineInRendersWords(t *testing.T) {
	fakeDrain(t)
	unavailable := serveStatus(t, http.StatusServiceUnavailable, 0)
	slow := serveStatus(t, http.StatusOK, 6*time.Second)
	refused := closedPort(t)
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"503", []string{"check", "--port", unavailable, "--path", "/health", "--timeout", "5s"},
			"HTTP health check failed with status code 503"},
		{"a 6-second answer", []string{"check", "--port", slow, "--path", "/health", "--timeout", "5s"},
			"HTTP health check failed (timed out after 5 seconds)"},
		{"a closed port", []string{"check", "--port", refused, "--path", "/health", "--timeout", "5s"},
			"HTTP health check failed: dial tcp 127.0.0.1:" + refused + ": connect: connection refused"},
		{"a closed port by TCP", []string{"tcp", "--port", refused, "--timeout", "5s"},
			"TCP health check failed: dial tcp 127.0.0.1:" + refused + ": connect: connection refused"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out strings.Builder
			old := failures
			failures = &out
			t.Cleanup(func() { failures = old })
			start := time.Now()
			if code := runCheck(tc.args); code != 1 {
				t.Fatalf("exit %d, want 1", code)
			}
			if elapsed := time.Since(start); elapsed >= 5*time.Second {
				t.Fatalf("the check took %s, not short of the kubelet's 5 s", elapsed)
			}
			if got := out.String(); got != tc.want+"\n" {
				t.Fatalf("printed %q, want the one line %q", got, tc.want)
			}
		})
	}
}

// w22/m1236: "check --ports" runs the check on the port discovery would
// choose, falling back to the pod's listeners, and prints its failure as one
// line. A check names its port one way: --port or --ports, never both or
// neither.
func TestCheckOnTheDiscoveredPort(t *testing.T) {
	fakeDrain(t)
	healthy := serveStatus(t, http.StatusOK, 0)
	unavailable := serveStatus(t, http.StatusServiceUnavailable, 0)
	refused := closedPort(t)
	listen := func(ports ...string) {
		listening = func() []int {
			out := make([]int, 0, len(ports))
			for _, p := range ports {
				n, _ := strconv.Atoi(p)
				out = append(out, n)
			}
			return out
		}
	}
	for _, tc := range []struct {
		name      string
		args      []string
		listening []string
		code      int
		printed   string
	}{
		{"a declared port answers", []string{"check", "--ports", refused + "," + healthy, "--path", "/health"}, nil, 0, ""},
		{"a listener answers", []string{"check", "--ports", refused, "--skip", unavailable, "--path", "/health"},
			[]string{unavailable, healthy}, 0, ""},
		{"a declared port answers 503", []string{"check", "--ports", unavailable, "--path", "/health"}, []string{healthy}, 1,
			"HTTP health check failed with status code 503\n"},
		{"nothing listens", []string{"check", "--ports", refused, "--path", "/health"}, nil, 1,
			"HTTP health check failed: dial tcp 127.0.0.1:" + refused + ": connect: connection refused\n"},
		{"no declared port", []string{"check", "--ports", "", "--path", "/health"}, []string{healthy}, 0, ""},
		{"both forms", []string{"check", "--port", healthy, "--ports", healthy, "--path", "/health"}, nil, 2, ""},
		{"neither form", []string{"check", "--path", "/health"}, nil, 2, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			listen(tc.listening...)
			var out strings.Builder
			old := failures
			failures = &out
			t.Cleanup(func() { failures = old })
			if code := runCheck(tc.args); code != tc.code || out.String() != tc.printed {
				t.Fatalf("exit %d printing %q, want %d printing %q", code, out.String(), tc.code, tc.printed)
			}
		})
	}
}

// w8-routine/m1009: with --wait a check looks again every second in the one
// process, answers as soon as a look passes, and starts no look once the wait
// is over, so that it ends before the kubelet's timeout and prints the last
// failure alone. A failure takes the whole wait: 90 of them are the 15 minutes
// an instance has to start. Without --wait a check looks once.
func TestCheckWithWaitLooksAgainUntilItPasses(t *testing.T) {
	for _, tc := range []struct {
		name    string
		wait    []string
		opensAt int // the look at which the app listens
		code    int
		looks   int
		took    time.Duration
	}{
		{"listening from the start", []string{"--wait", "10s"}, 1, 0, 1, 0},
		{"listening after 3 s", []string{"--wait", "10s"}, 4, 0, 4, 3 * time.Second},
		{"never listening", []string{"--wait", "10s"}, 99, 1, 10, 10 * time.Second},
		{"no wait", nil, 2, 1, 1, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fakeDrain(t)
			healthy, refused := serveStatus(t, http.StatusOK, 0), closedPort(t)
			// Each sleep is a second of the fake clock the deadline is read on.
			looks, start := 0, time.Now()
			clock := start
			oldSleep, oldNow := waitSleep, now
			now = func() time.Time { return clock }
			waitSleep = func(d time.Duration) { clock = clock.Add(d) }
			listening = func() []int {
				looks++
				port := refused
				if looks >= tc.opensAt {
					port = healthy
				}
				n, _ := strconv.Atoi(port)
				return []int{n}
			}
			var out strings.Builder
			old := failures
			failures = &out
			t.Cleanup(func() { failures, waitSleep, now = old, oldSleep, oldNow })
			for _, check := range [][]string{{"open-port"}, {"check", "--ports", "", "--path", "/health"}} {
				looks, clock = 0, start
				out.Reset()
				code := runCheck(append(check, tc.wait...))
				took := clock.Sub(start)
				if code != tc.code || looks != tc.looks || took != tc.took {
					t.Errorf("%s: exit %d after %d looks and %s, want %d after %d and %s",
						check[0], code, looks, took, tc.code, tc.looks, tc.took)
				}
				if got := strings.Count(out.String(), "\n"); got != tc.code {
					t.Errorf("%s: printed %q, want %d line", check[0], out.String(), tc.code)
				}
			}
		})
	}
}
