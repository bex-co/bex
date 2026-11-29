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

package registryread

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/types/netutil"
)

// A registry port the egress proxy does not serve fails the create-time image
// check with a coded, actionable verdict — not the uncoded "the registry
// could not be read: ... Forbidden" a bare CONNECT refusal used to surface
// as, which matches Render's "no code names this failure" convention by
// accident and tells the user nothing to fix.
func TestCheckerNamesTheEgressProxyPortPolicy(t *testing.T) {
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(netutil.ProxyErrorHeader, netutil.ProxyErrorDisallowedPort)
		http.Error(w, "target port is not allowed", http.StatusForbidden)
	}))
	defer proxy.Close()
	proxyURL, err := url.Parse(proxy.URL)
	if err != nil {
		t.Fatal(err)
	}

	c := &Checker{
		Transport: CapManifests{Next: netutil.NewGuardedProxyTransport(nil, proxyURL, 2*time.Second)},
		Timeout:   10 * time.Second,
	}
	got := c.Check(context.Background(), "93.184.216.1:8443/library/app:v1", nil)
	if got.Deployable {
		t.Fatal("image on a refused registry port checked as deployable")
	}
	if got.Code != FailureInvalidInputURL {
		t.Errorf("Code = %q, want %q", got.Code, FailureInvalidInputURL)
	}
	if got.Reason == "" {
		t.Error("Reason is empty, want the port policy named")
	}
	if !strings.Contains(got.Reason, "TCP 443") {
		t.Errorf("Reason = %q, want it to name the TCP 443 policy", got.Reason)
	}
	if strings.Contains(got.Reason, "Forbidden") {
		t.Errorf("Reason = %q, must not leak the proxy's transport wording", got.Reason)
	}
}
