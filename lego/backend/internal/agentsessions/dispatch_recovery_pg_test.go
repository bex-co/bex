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

package agentsessions

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/bex-co/bex/lego/backend/internal/sandbox"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// pgSandboxKeys is bex-api's tenant-key provider (cmd/api sandboxKeyProvider)
// over the real store: WorkspaceKey mints on a miss, SandboxKeyLookup never.
type pgSandboxKeys struct{ *store.PGStore }

func (k pgSandboxKeys) WorkspaceKey(ctx context.Context, workspaceID string) (string, error) {
	return k.SandboxKeyForWorkspace(ctx, workspaceID)
}

// w37/m1145, against the real store: a deleted workspace's dispatch tombstone
// outlives its tenant key, which went with the workspace. Recovery used to
// mint a key to clean it, which failed on the workspace's foreign key, so it
// retried the tombstone every minute without end. It is clean now, and
// revisited an hour out like any clean tombstone; a cleanup that fails is
// still retried a minute out.
func TestRecoveryCleansADeletedWorkspacesTombstoneOnce(t *testing.T) {
	e := newLineageEnv(t)
	ctx := context.Background()
	for _, tc := range []struct {
		name        string
		openSandbox http.HandlerFunc
		deleteWS    bool
		wantAfter   time.Duration
	}{
		{"deleted workspace", nil, true, 50 * time.Minute},
		{"OpenSandbox failing", func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
		}, false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ws := e.ws
			if tc.deleteWS {
				tenant, err := e.pg.CreateTenant(ctx, "agent-recovery-"+time.Now().Format("150405.000000000"), store.PlanPro)
				if err != nil {
					t.Fatal(err)
				}
				ws = tenant.ID
			} else if _, err := e.pg.SandboxKeyForWorkspace(ctx, ws); err != nil {
				t.Fatal(err)
			}
			session := "ags-recovery-" + time.Now().Format("150405.000000000")
			if _, err := e.pg.Pool.Exec(ctx, `INSERT INTO agent_session_dispatches (session_id, turn, workspace_id, abandoned, next_check_at)
				VALUES ($1, 1, $2, true, now() - interval '1 second')`, session, ws); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				_, _ = e.pg.Pool.Exec(ctx, `DELETE FROM agent_session_dispatches WHERE session_id=$1`, session)
			})
			if tc.deleteWS {
				if err := e.pg.DeleteTenant(ctx, ws); err != nil {
					t.Fatal(err)
				}
			}
			handler := tc.openSandbox
			if handler == nil {
				handler = func(w http.ResponseWriter, r *http.Request) {
					t.Errorf("OpenSandbox call %s %s for a deleted workspace", r.Method, r.URL.Path)
				}
			}
			srv := httptest.NewServer(handler)
			t.Cleanup(srv.Close)
			sb := &sandbox.Service{Client: sandbox.NewClient(srv.URL), Keys: pgSandboxKeys{e.pg}}
			c := &Completer{Store: e.pg, Sandbox: sandbox.NewAgentSessionLifecycle(sb), Metrics: NewCompletionMetrics(prometheus.NewRegistry()), Now: time.Now}
			c.recoverDispatches(ctx)

			next, ok := e.dispatchNextCheck(t, session, 1)
			if !ok {
				t.Fatal("the tombstone is gone, want it kept for its revisit")
			}
			if wait := time.Until(next); tc.wantAfter > 0 && wait < tc.wantAfter {
				t.Fatalf("the tombstone is revisited in %v, want an hour out: its cleanup failed", wait.Round(time.Second))
			} else if tc.wantAfter == 0 && (wait < 0 || wait > 2*time.Minute) {
				t.Fatalf("a failed cleanup is revisited in %v, want about a minute", wait.Round(time.Second))
			}
			if _, found, err := e.pg.SandboxKeyLookup(ctx, ws); err != nil || found == tc.deleteWS {
				t.Fatalf("tenant key found=%v err=%v after recovery, want found=%v", found, err, !tc.deleteWS)
			}
		})
	}
}
