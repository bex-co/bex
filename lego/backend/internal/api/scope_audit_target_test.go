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

package api

import (
	"context"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
)

// A scope denial's audit row is written best-effort, so a target Postgres
// refuses is a row silently lost: the bound target is always storable text.
func TestScopeDenialTargetIsStorableText(t *testing.T) {
	_, srv, sink := scopedAPI(t, "identity-1", "dcr-client", "openid "+core.ScopeRead,
		[]string{bexResource}, map[string]bool{"dcr-client": false})
	prefix := "MCP " + strings.Repeat("x", maxScopeAuditOpLen-5)
	srv.recordScopeClassDenial(context.Background(), prefix+"\u00e9", core.OpClassWrite)

	rows := auditOfVerb(sink.events, core.AuditVerbScopeClass)
	if len(rows) != 1 || rows[0].Target != prefix {
		t.Fatalf("denial rows = %+v, want one whose target drops the character across the cap", rows)
	}
}

// A scope denial is filed in a workspace its caller belongs to: naming another
// one leaves the row out of every log.
func TestScopeDenialIsFiledOnlyInTheCallersWorkspace(t *testing.T) {
	_, srv, sink := scopedAPI(t, "identity-1", "dcr-client", "openid "+core.ScopeRead,
		[]string{bexResource}, map[string]bool{"dcr-client": false})
	srv.scopeBase().Workspace = coretest.Members{"identity-1": {"tea-own", "tea-second"}}
	caller := core.WithIdentity(context.Background(), core.Identity{Subject: "identity-1", Method: core.MethodSession, Human: true})
	for named, want := range map[string]string{
		"":           core.WorkspaceObject("tea-own"),
		"tea-second": core.WorkspaceObject("tea-second"),
		"tea-other":  scopeAuditUnscoped,
	} {
		sink.events = nil
		ctx := caller
		if named != "" {
			ctx = core.WithWorkspace(caller, named)
		}
		srv.recordScopeClassDenial(ctx, "REST GET /v1/services", core.OpClassRead)
		if rows := auditOfVerb(sink.events, core.AuditVerbScopeClass); len(rows) != 1 || rows[0].Resource != want {
			t.Errorf("naming %q files %+v, want one row in %s", named, rows, want)
		}
	}
}
