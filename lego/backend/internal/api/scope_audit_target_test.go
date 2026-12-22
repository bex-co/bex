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
