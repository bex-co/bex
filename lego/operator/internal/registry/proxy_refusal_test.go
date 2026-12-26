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

package registry

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/operator/internal/imagepullproxy"
	"github.com/bex-co/bex/lego/types/netutil"
)

// A registry port the egress proxy does not serve is a definitive refusal on
// every registry read, not a transient failure: the proxy repeats the CONNECT
// refusal on every retry, so a deploy must fail fast instead of waiting out
// its rollout budget, and the read gate must not count it against the host.
func TestProxyRefusedPortIsDefinitiveOnEveryRead(t *testing.T) {
	p := imagepullproxy.New(imagepullproxy.Config{DialTimeout: 2 * time.Second})
	srv := httptest.NewServer(p)
	defer srv.Close()
	proxyURL, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{
		Transport: netutil.NewGuardedProxyTransport(nil, proxyURL, 2*time.Second),
		Timeout:   10 * time.Second,
	}
	ctx := context.Background()
	// 93.184.216.1:8443 passes the client-side target guard and is refused by
	// the proxy's port policy before any dial, so the test makes no outbound
	// connection.
	const host = "93.184.216.1:8443"

	if err := CheckImageManifest(ctx, client, host, "library/app", "v1", ""); err == nil {
		t.Fatal("CheckImageManifest through a refused port succeeded")
	} else {
		assertDefinitivePortRefusal(t, "CheckImageManifest", err)
	}

	if _, err := ReadImageConfig(ctx, client, host, "library/app", "v1", ""); err == nil {
		t.Fatal("ReadImageConfig through a refused port succeeded")
	} else {
		assertDefinitivePortRefusal(t, "ReadImageConfig", err)
	}

	// A token realm on a refused port is refused the same way: exchanging a
	// credential there can never succeed.
	challenge := `Bearer realm="https://93.184.216.1:8443/token",service="registry.example",scope="repository:library/app:pull"`
	if _, err := bearerToken(ctx, client, challengeParams(t, challenge), ""); err == nil {
		t.Fatal("bearerToken through a refused port succeeded")
	} else {
		assertDefinitivePortRefusal(t, "bearerToken", err)
	}
}

func assertDefinitivePortRefusal(t *testing.T, verb string, err error) {
	t.Helper()
	if _, isTransient := errors.AsType[*TransientError](err); isTransient {
		t.Errorf("%s: error is transient (%v); a refused port repeats on every retry", verb, err)
	}
	if _, isRefused := errors.AsType[*RefusedError](err); !isRefused {
		t.Errorf("%s: error type %T (%v), want *RefusedError", verb, err, err)
	}
	if !errors.Is(err, netutil.ErrDisallowedPort) {
		t.Errorf("%s: error = %v, want ErrDisallowedPort in the chain", verb, err)
	}
}
