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
	"encoding/base64"
	"strings"
	"testing"
)

// upload_authz_order_test.go pins the authorize-before-judging contract for
// the MCP upload_agent_attachment tool: its adapter decoded and judged
// contentBase64 (standard-base64 validity, the MCP size cap) before
// UploadAttachment ran its can_create check, so a caller who may not create
// in the named workspace read AGENT_ATTACHMENT_INVALID or
// AGENT_ATTACHMENT_TOO_LARGE instead of the authz refusal. REST streams the
// body straight into the verb, which authorizes first. An authorized caller
// still reads each content refusal unchanged.

func TestMCPUploadAuthorizesBeforeJudgingContent(t *testing.T) {
	svc, _, _, _, _, _ := attachmentFixture()
	// bob belongs to tea-b; ownerId tea-a denies him can_create there.
	bob := newMCPClient(t, caller("bob"), svc)
	for name, content := range map[string]string{
		"not base64":       "%%%not-base64%%%",
		"over the MCP cap": base64.StdEncoding.EncodeToString(make([]byte, maxMCPUploadBytes+1)),
		"empty":            "",
	} {
		res := callTool(t, bob, "bob", "upload_agent_attachment", map[string]any{"ownerId": "tea-a", "name": "f.bin", "contentBase64": content})
		text := toolText(res, 0)
		if !res.IsError || !strings.Contains(text, "FORBIDDEN") {
			t.Errorf("denied upload (%s) = %q, want the FORBIDDEN authz refusal, never the content judgment", name, text)
		}
		if strings.HasPrefix(text, "AGENT_ATTACHMENT_") {
			t.Errorf("denied upload (%s) read the content refusal %q before authorizing", name, text)
		}
	}

	// Control: an authorized caller still reads each content refusal.
	alice := newMCPClient(t, caller("alice"), svc)
	for name, tc := range map[string]struct{ content, code string }{
		"not base64":       {"%%%not-base64%%%", "AGENT_ATTACHMENT_INVALID"},
		"over the MCP cap": {base64.StdEncoding.EncodeToString(make([]byte, maxMCPUploadBytes+1)), "AGENT_ATTACHMENT_TOO_LARGE"},
		"empty":            {"", "AGENT_ATTACHMENT_INVALID"},
	} {
		res := callTool(t, alice, "alice", "upload_agent_attachment", map[string]any{"ownerId": "tea-a", "name": "f.bin", "contentBase64": tc.content})
		if !res.IsError || !strings.HasPrefix(toolText(res, 0), tc.code) {
			t.Errorf("authorized upload (%s) = %q, want %s unchanged", name, toolText(res, 0), tc.code)
		}
	}
}
