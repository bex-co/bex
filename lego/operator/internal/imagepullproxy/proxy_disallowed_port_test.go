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

package imagepullproxy

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/types/netutil"
)

// A CONNECT refusal for a port the egress proxy does not serve is definitive:
// the proxy repeats it on every retry. It must surface as netutil's
// ErrDisallowedPort on the platform callers' transports — never as a bare
// "Forbidden" transport error (which callers misread as a transient upstream
// failure) and never as ErrBlockedAddress (which names a different fix).
func TestDisallowedPortsSurfaceAsDisallowedPortEndToEnd(t *testing.T) {
	p := New(Config{DialTimeout: 2 * time.Second})
	srv := httptest.NewServer(p)
	defer srv.Close()
	proxyURL, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	tr := netutil.NewGuardedProxyTransport(nil, proxyURL, 2*time.Second)

	// Bounds are computed before the loop: deterministic boundary rows plus
	// seeded random ports, never the served 443.
	rng := rand.New(rand.NewPCG(20261129, 7))
	ports := map[int]struct{}{1: {}, 442: {}, 444: {}, 65535: {}}
	const randomPorts = 24
	wantPorts := len(ports) + randomPorts
	for len(ports) < wantPorts {
		if port := 1 + rng.IntN(65535); port != 443 {
			ports[port] = struct{}{}
		}
	}

	// 93.184.216.1 is a literal public IP, so the client-side target guard
	// admits it and the refusal below is the proxy's own port policy. The
	// proxy refuses before dialing, so the sweep makes no outbound connection.
	var low, high int
	for port := range ports {
		if port < 1024 {
			low++
		} else {
			high++
		}
		req, _ := http.NewRequest(http.MethodGet, fmt.Sprintf("https://93.184.216.1:%d/v2/", port), nil)
		resp, err := tr.RoundTrip(req)
		if resp != nil {
			_ = resp.Body.Close()
			t.Fatalf("port %d: RoundTrip returned status %d, want a refusal error", port, resp.StatusCode)
		}
		if err == nil {
			t.Fatalf("port %d: RoundTrip succeeded, want ErrDisallowedPort", port)
		}
		if !errors.Is(err, netutil.ErrDisallowedPort) {
			t.Errorf("port %d: RoundTrip error = %v, want ErrDisallowedPort", port, err)
		}
		if errors.Is(err, netutil.ErrBlockedAddress) {
			t.Errorf("port %d: RoundTrip error = %v, a port refusal must not read as a blocked address", port, err)
		}
	}
	if low == 0 || high == 0 {
		t.Fatalf("sweep hit low=%d high=%d ports, want both ranges covered", low, high)
	}
	t.Logf("swept %d refused ports (low=%d high=%d), all ErrDisallowedPort", len(ports), low, high)
}
