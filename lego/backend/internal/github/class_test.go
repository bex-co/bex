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

package github

import (
	"context"
	"errors"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

type auditRows struct{ events []core.AuditEvent }

func (a *auditRows) Record(_ context.Context, ev core.AuditEvent) error {
	a.events = append(a.events, ev)
	return nil
}

// Disconnecting GitHub stays in the write class (ADR012 § 7): an app an Admin
// connected with bex.write removes a connection, by id or as the workspace's
// only one, and the audit row names the app. An app with bex.read alone removes
// nothing. Connecting is a signed-in browser's alone
// (TestBrowserOnlyGitHubVerbsRejectNonSessionCallers).
func TestAConnectedAppDisconnectsGitHubWithWrite(t *testing.T) {
	app := func(scopes string) context.Context {
		return core.WithIdentity(context.Background(), core.Identity{
			Subject: testCallerSubject, Method: core.MethodOAuth2, ClientID: "claude", Human: true, CanonicalScopes: scopes,
		})
	}
	for name, installationID := range map[string]int64{"by installation id": 7, "the only connection": 0} {
		t.Run(name, func(t *testing.T) {
			svc, st, _ := newSessionTestService(t, allowChecker{core.RelCanManage: true, core.RelCanView: true})
			sink := &auditRows{}
			svc.Audit, svc.PlatformClients = sink, coretest.PlatformClients{}
			st.conns = append(st.conns, store.GitConnection{WorkspaceID: "tea-other", InstallationID: 7, AccountLogin: "existing-org"})

			if err := svc.Disconnect(app(core.ScopeRead), "", installationID); !errors.Is(err, core.ErrForbidden) {
				t.Fatalf("Disconnect with bex.read alone = %v, want ErrForbidden", err)
			}
			if len(st.conns) != 2 {
				t.Fatalf("a read token left %d connections, want 2", len(st.conns))
			}

			sink.events = nil
			if err := svc.Disconnect(app(core.ScopeRead+" "+core.ScopeWrite), "", installationID); err != nil {
				t.Fatalf("Disconnect with bex.write = %v", err)
			}
			if len(st.conns) != 1 || st.conns[0].WorkspaceID != "tea-other" {
				t.Fatalf("connections after Disconnect = %+v, want only the other workspace's", st.conns)
			}
			if len(sink.events) != 1 || sink.events[0].Verb != "github.Disconnect" || sink.events[0].OAuthClientID != "claude" {
				t.Errorf("audit rows = %+v, want one github.Disconnect naming claude", sink.events)
			}
		})
	}
}
