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

package envgroups

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// groupWriteTools are the tools that write one group's variables or files, in
// an order in which each changes the group: what it is called with, besides the
// group's id, and the field that names what it wrote.
var groupWriteTools = []struct {
	name string
	args map[string]any
	echo string
}{
	{"update_env_group_vars", map[string]any{"envVars": []map[string]any{{"key": "A", "value": "1"}}}, `"ok":true`},
	{"set_env_group_var", map[string]any{"key": "B", "value": "2"}, `"key":"B"`},
	{"delete_env_group_var", map[string]any{"key": "B"}, `"ok":true`},
	{"set_env_group_secret_file", map[string]any{"name": "f", "content": "x"}, `"name":"f"`},
	{"delete_env_group_secret_file", map[string]any{"name": "f"}, `"ok":true`},
}

// rolloutAnswer calls a group tool and answers which services it says did not
// deploy. echo has to be in its answer.
func rolloutAnswer(t *testing.T, cs *mcp.ClientSession, gid, tool string, args map[string]any, echo string) groupRollout {
	t.Helper()
	call := map[string]any{"id": gid}
	for k, v := range args {
		call[k] = v
	}
	var raw json.RawMessage
	callTool(t, cs, tool, call, &raw)
	var got groupRollout
	if err := json.Unmarshal(raw, &got); err != nil || !strings.Contains(string(raw), echo) {
		t.Fatalf("%s answered %s (%v), want %s", tool, raw, err, echo)
	}
	return got
}

// linkedGroup is a group that every service in names links, with nothing
// deployed for it yet.
func linkedGroup(t *testing.T, svc *Service, names ...string) string {
	t.Helper()
	ctx := core.WithBuildSources(testCtx())
	group, err := svc.CreateEnvGroup(ctx, CreateEnvGroupRequest{Name: "shared"})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		if _, err := svc.LinkService(ctx, group.ID, name, DeployModeNoDeploy); err != nil {
			t.Fatalf("link %s: %v", name, err)
		}
	}
	return group.ID
}

// w34-routine/663: the tools that write a group answered ok, or what they
// wrote, when a linked service kept its old release. Each now names the
// services that take the change at their next deploy: every one rollLink
// leaves alone, and no other.
func TestGroupToolsNameTheServicesThatWait(t *testing.T) {
	asleep := trackedRepoApp("asleep", true)
	asleep.Spec.Suspended = true
	rec := &recordingDeploys{}
	svc := recordedService(rec, trackedRepoApp("on", true), managedApp("image"), trackedRepoApp("off", false), asleep, trackedBuildSource("source"))
	svc.Base.Clock = time.Now // each write restarts the services it deploys
	gid := linkedGroup(t, svc, "on", "image", "off", "asleep", "source")
	cs := mcpSession(t, svc)
	want := []string{"srv-off", "srv-asleep", "srv-source"}

	deployed := func(t *testing.T, tool string, got groupRollout) {
		t.Helper()
		var opened []string
		for _, row := range rec.rows {
			opened = append(opened, row.AppID)
		}
		rec.rows = nil
		slices.Sort(opened)
		if !slices.Equal(got.PendingServiceIDs, want) || len(got.FailedServiceIDs) != 0 || got.RolloutError != "" {
			t.Errorf("%s answered %+v, want %v pending", tool, got, want)
		}
		if !slices.Equal(opened, []string{"srv-image", "srv-on"}) {
			t.Errorf("%s deployed %v, want the two services it does not name", tool, opened)
		}
	}
	for _, tool := range groupWriteTools {
		deployed(t, tool.name, rolloutAnswer(t, cs, gid, tool.name, tool.args, tool.echo))
	}

	// What the group already holds changes nothing, so nothing waits for it.
	got := rolloutAnswer(t, cs, gid, "set_env_group_var", map[string]any{"key": "A", "value": "1"}, `"key":"A"`)
	if len(got.PendingServiceIDs) != 0 || len(rec.rows) != 0 {
		t.Errorf("a write of the stored value answered %+v and deployed %+v", got, rec.rows)
	}

	// REST answers Render's object here, and nothing of bex's.
	if w := serveREST(svc, http.MethodPut, "/v1/env-groups/"+gid+"/env-vars/A", `{"value":"2"}`); w.Code != http.StatusOK || strings.Contains(w.Body.String(), "ServiceIds") {
		t.Errorf("PUT /env-vars/A = %d %s, want Render's envGroup alone", w.Code, w.Body)
	}
	rec.rows = nil

	deployed(t, "delete_env_group", rolloutAnswer(t, cs, gid, "delete_env_group", nil, `"ok":true`))
}

// A service whose deploy waits behind the one in progress has its deploy, so
// no tool names it.
func TestGroupToolsDoNotNameAServiceWhoseDeployIsQueued(t *testing.T) {
	svc, history := behindDeploy(managedApp("web"), "", servedBuild)
	gid := linkedGroup(t, svc, "web")
	got := rolloutAnswer(t, mcpSession(t, svc), gid, "set_env_group_var", map[string]any{"key": "A", "value": "1"}, `"key":"A"`)
	if len(history.waiting) != 1 || len(got.PendingServiceIDs) != 0 || len(got.FailedServiceIDs) != 0 {
		t.Fatalf("answered %+v with %+v queued; want one queued deploy and nobody named", got, history.waiting)
	}
}

// Billing enforcement refuses a save's deploy, and the save stands: the tools
// name the service and the reason, as patch_env_group_environment does. A
// delete has no save to repeat, so its service waits.
func TestGroupToolsNameTheServicesWhoseDeployIsRefused(t *testing.T) {
	rec := &recordingDeploys{}
	svc := enforcedService(rec, trackedRepoApp("web", true))
	gid := linkedGroup(t, svc, "web")
	cs := mcpSession(t, svc)
	for _, tool := range groupWriteTools {
		got := rolloutAnswer(t, cs, gid, tool.name, tool.args, tool.echo)
		if !slices.Equal(got.FailedServiceIDs, []string{"srv-web"}) || got.RolloutError != core.BillingEnforcedMessage || len(got.PendingServiceIDs) != 0 {
			t.Errorf("%s answered %+v, want srv-web refused with %q", tool.name, got, core.BillingEnforcedMessage)
		}
	}
	if got := rolloutAnswer(t, cs, gid, "delete_env_group", nil, `"ok":true`); !slices.Equal(got.PendingServiceIDs, []string{"srv-web"}) || len(got.FailedServiceIDs) != 0 {
		t.Errorf("delete_env_group answered %+v, want srv-web pending", got)
	}
	if len(rec.rows) != 0 {
		t.Errorf("deployed %+v under enforcement", rec.rows)
	}
}

// Every tool that deploys a group's linked services states the exceptions in
// the same words: five of them said that every linked service rolls.
func TestGroupToolsStateWhichServicesWait(t *testing.T) {
	svc := newService(newFakeStore())
	listed, err := mcpSession(t, svc).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	notes := map[string]string{"delete_env_group": pendingServicesNote, "patch_env_group_environment": groupSaveNote}
	for _, tool := range groupWriteTools {
		notes[tool.name] = groupSaveNote
	}
	for _, tool := range listed.Tools {
		if !strings.HasSuffix(tool.Description, notes[tool.Name]) {
			t.Errorf("%s = %q, want it to state %q", tool.Name, tool.Description, notes[tool.Name])
		}
		delete(notes, tool.Name)
	}
	if len(notes) > 0 {
		t.Errorf("not listed: %v", notes)
	}
}
