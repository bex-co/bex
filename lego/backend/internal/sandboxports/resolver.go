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

package sandboxports

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/sandboxhost"
)

// ErrNotExposed is a host that serves nothing: the edge answers 404.
var ErrNotExposed = errors.New("sandbox port not exposed")

// Resolver answers where a request for one sandbox port goes. Wake is the
// resolve a request asks of a suspended sandbox: it may resume the sandbox and
// answer it resuming (sandboxhost.WakeParam, w8-routine/m990).
type Resolver interface {
	Resolve(ctx context.Context, sandboxID string, port int) (sandboxhost.Target, error)
	Wake(ctx context.Context, sandboxID string, port int) (sandboxhost.Target, error)
}

// maxResolveBody bounds the resolve verb's answer, a few short fields.
const maxResolveBody = 4 << 10

// APIResolver asks bex-api's resolve verb (sandboxhost.ResolvePattern) on its
// sandbox-ports listener. The edge holds no database credential and no
// Kubernetes token: bex-api reads the exposed set, the sandbox's state and its
// pod, and the listener admits only the edge's Cilium identity.
type APIResolver struct {
	// BaseURL is the listener's origin, e.g.
	// http://bex-api.bex-system.svc.cluster.local:8095.
	BaseURL string
	HTTP    *http.Client
}

// Resolve asks once. A 404 is ErrNotExposed; any other failure is an error the
// edge answers 503 for and never caches.
func (r *APIResolver) Resolve(ctx context.Context, sandboxID string, port int) (sandboxhost.Target, error) {
	return r.ask(ctx, sandboxhost.ResolvePath(sandboxID, port))
}

// Wake asks once with the wake, as Resolve does without it.
func (r *APIResolver) Wake(ctx context.Context, sandboxID string, port int) (sandboxhost.Target, error) {
	return r.ask(ctx, sandboxhost.WakePath(sandboxID, port))
}

func (r *APIResolver) ask(ctx context.Context, path string) (sandboxhost.Target, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(r.BaseURL, "/")+path, nil)
	if err != nil {
		return sandboxhost.Target{}, err
	}
	resp, err := r.HTTP.Do(req)
	if err != nil {
		return sandboxhost.Target{}, fmt.Errorf("resolve: %w", err)
	}
	defer core.DrainClose(resp)
	switch resp.StatusCode {
	case http.StatusOK:
		var target sandboxhost.Target
		if err := core.DecodeLimitedJSON(resp.Body, maxResolveBody, &target); err != nil {
			return sandboxhost.Target{}, fmt.Errorf("resolve: decode: %w", err)
		}
		return target, nil
	case http.StatusNotFound:
		return sandboxhost.Target{}, ErrNotExposed
	default:
		return sandboxhost.Target{}, fmt.Errorf("resolve: bex-api answered %d", resp.StatusCode)
	}
}
