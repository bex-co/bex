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
	"encoding/json"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// create_registry_credential refuses a registry outside Render's enum in its
// input schema, and the server's redaction keeps the value out of that
// refusal, as it keeps it out of the verb's host refusals (w34-routine/430).
func TestMCPCreateRegistryCredentialNeverRepeatsTheValue(t *testing.T) {
	const marker = "SECRET-MARKER-7f3a"
	srv := NewServer(&core.Base{Client: fakeClient(), Namespace: "default"}, Deps{
		RegistryCredsStore: newFakeRCStore(), Secrets: newFakeRCSecretKV(),
	})
	cs := mcpSession(t, srv)
	for _, tc := range []struct {
		args  map[string]any
		names string
	}{
		{map[string]any{"registry": marker}, "registry must be one of GITHUB, "},
		{map[string]any{"host": "https://" + marker + "/bad/path"}, "host must be a registry host"},
		{map[string]any{"registry": "GITHUB", "host": marker}, "does not match host"},
	} {
		tc.args["username"], tc.args["authToken"] = "alice", "hunter2"
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "create_registry_credential", Arguments: tc.args})
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(res.Content)
		if !res.IsError || strings.Contains(strings.ToLower(string(raw)), strings.ToLower(marker)) || !strings.Contains(string(raw), tc.names) {
			t.Errorf("create_registry_credential(%v) = %s, want a refusal saying %q without the value", tc.args, raw, tc.names)
		}
	}
}
