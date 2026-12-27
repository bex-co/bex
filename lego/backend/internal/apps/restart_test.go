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

package apps

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// w22/m1227: a restart is a deploy row, so without the deploy verb there is
// no restart. It used to stamp spec.restartedAt itself, a second path that
// recorded its own server_restarted row and that only the store-less mode
// reached.
func TestRestartWithoutTheDeployVerbRestartsNothing(t *testing.T) {
	sink := &captureAuditSink{}
	cl := fakeClient(sampleApp("web"))
	svc := &Service{Base: &core.Base{Client: cl, Namespace: "default", Audit: sink}}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	if _, err := svc.Restart(context.Background(), "web"); !errors.Is(err, core.ErrDeploysUnavailable) {
		t.Fatalf("Restart = %v, want ErrDeploysUnavailable", err)
	}
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/services/web/restart", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("POST restart = %d %s, want 503", rec.Code, rec.Body)
	}
	if got := getApp(t, cl, "web").Spec.RestartedAt; got != "" {
		t.Errorf("spec.restartedAt = %q, want the App untouched", got)
	}
	if n := sink.countVerb(core.AuditVerbDeploysRestart); n != 0 {
		t.Errorf("server_restarted rows = %d, want none", n)
	}
}

// With the deploys verb wired, REST and MCP run it — the one restart
// GraphQL restartServer runs — and never patch the App themselves.
func TestRestartRunsTheWiredDeployVerb(t *testing.T) {
	cl := fakeClient(sampleApp("web"))
	var restarted []string
	svc := &Service{
		Base: &core.Base{Client: cl, Namespace: "default"},
		RestartDeploy: func(_ context.Context, name string) error {
			restarted = append(restarted, name)
			return nil
		},
	}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/services/web/restart", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("POST restart = %d %s, want 200", rec.Code, rec.Body)
	}
	if len(restarted) != 1 || restarted[0] != "web" {
		t.Errorf("deploy verb calls = %v, want [web]", restarted)
	}
	if got := getApp(t, cl, "web").Spec.RestartedAt; got != "" {
		t.Errorf("apps patched spec.restartedAt = %q itself; the deploy verb owns the restart", got)
	}

	// w8/379: the deploy verb's no-live refusal, whatever the source type,
	// reaches REST as its 409 and MCP restart_service as a tool error, with
	// the same reason and nothing patched.
	refused := fmt.Errorf("%w: service %q has no live deploy to restart; deploy it first", core.ErrConflict, "web")
	svc.RestartDeploy = func(context.Context, string) error { return refused }
	if _, err := svc.Restart(context.Background(), "web"); !errors.Is(err, refused) {
		t.Errorf("Restart error = %v, want the deploy verb's refusal", err)
	}
	rec = httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/services/web/restart", nil))
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "has no live deploy to restart; deploy it first") {
		t.Errorf("refused POST restart = %d %s, want the 409 no-live refusal", rec.Code, rec.Body)
	}
	res := callMCPTool(t, svc, "restart_service", map[string]any{"serviceId": "web"})
	if !res.IsError || !strings.Contains(mcpResultText(res), "has no live deploy to restart; deploy it first") {
		t.Errorf("refused MCP restart_service = %s, want the no-live refusal", mcpResultText(res))
	}
	if got := getApp(t, cl, "web").Spec.RestartedAt; got != "" {
		t.Errorf("refused restart patched spec.restartedAt = %q", got)
	}
}

// restartThroughAuthorize stands in for deploys.Restart, which resolves and
// authorizes the service through the same AuthorizeApp the other verbs use.
func restartThroughAuthorize(svc *Service) func(context.Context, string) error {
	return func(ctx context.Context, name string) error {
		_, err := svc.AuthorizeApp(ctx, core.RelCanOperate, name)
		return err
	}
}
