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
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// w34-routine/226: a workspaceId the caller cannot act in was answered as
// "cannot access workspace <value>: forbidden" whatever the value was, a
// secret pasted into the wrong field included. Render's sentence still names
// a value shaped as a workspace id; anything else is not repeated, and the
// tool does not run either way.
func TestMCPWorkspaceRefusalRepeatsOnlyAWorkspaceID(t *testing.T) {
	srv, _, _, _ := soleWorkspaceServer(t)
	const marker = "SECRET-MARKER-7f3a"
	for _, id := range []core.Identity{
		{Subject: "person", Method: "session", Human: true},
		{Subject: "person", ClientID: "claude", Method: "oauth2", Human: true, CanonicalScopes: core.ScopeRead + " " + core.ScopeWrite},
	} {
		cs := mcpSessionIdentity(t, srv, id)
		for _, tc := range []struct{ workspaceID, want string }{
			{marker, "cannot access workspace: "},
			{"sk_live=" + marker, "cannot access workspace: "},
			{"tea-" + marker, "cannot access workspace: "},
			{"tea-d0000000000000000000", "cannot access workspace tea-d0000000000000000000: "},
		} {
			for _, tool := range []string{"list_services", "delete_service"} {
				args := map[string]any{"workspaceId": tc.workspaceID}
				if tool == "delete_service" {
					args["serviceId"] = "srv-d0000000000000000000"
				}
				failed, got := callResult(t, cs, tool, args)
				if !failed || !strings.HasPrefix(got, tc.want) {
					t.Errorf("%s %s %s = error=%t %q, want %q…", id.Method, tool, tc.workspaceID, failed, got, tc.want)
				}
				if strings.Contains(got, marker) {
					t.Errorf("%s %s repeats the workspaceId: %q", id.Method, tool, got)
				}
			}
		}
	}
}
