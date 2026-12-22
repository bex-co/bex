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
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

func assertMCPRejectsBadLimit(t *testing.T, client *mcp.ClientSession, who, tool string, baseArgs map[string]any) {
	t.Helper()
	for _, bad := range []int{0, -1} {
		args := maps.Clone(baseArgs)
		args["limit"] = bad
		res := callTool(t, client, who, tool, args)
		if !res.IsError || !strings.Contains(toolText(res, 0), "limit must be a positive integer") {
			t.Errorf("%s(limit=%d): isError=%v text=%q, want positive-limit refusal", tool, bad, res.IsError, toolText(res, 0))
		}
	}
	nullArgs := maps.Clone(baseArgs)
	nullArgs["limit"] = nil
	res, err := client.CallTool(caller(who), &mcp.CallToolParams{Name: tool, Arguments: nullArgs})
	if err == nil && !res.IsError {
		t.Errorf("%s(limit=null): unexpectedly succeeded: %s", tool, toolText(res, 0))
	}
}

func TestMCPListToolsRejectNonPositiveLimitAndAllowOmitted(t *testing.T) {
	t.Run("list_agent_sessions", func(t *testing.T) {
		svc, st, fga, _ := fixture()
		seedSession(st, fga, func(*store.AgentSession) {})
		seedSession(st, fga, func(*store.AgentSession) {})
		client := newMCPClient(t, caller("alice"), svc)

		assertMCPRejectsBadLimit(t, client, "alice", "list_agent_sessions", map[string]any{"ownerId": "tea-a"})

		omitted := callTool(t, client, "alice", "list_agent_sessions", map[string]any{"ownerId": "tea-a"})
		var omittedOut listResult
		if omitted.IsError || json.Unmarshal([]byte(toolText(omitted, 0)), &omittedOut) != nil || len(omittedOut.AgentSessions) != 2 {
			t.Fatalf("omitted limit = isError=%v %s, want 2 sessions", omitted.IsError, toolText(omitted, 0))
		}
		limited := callTool(t, client, "alice", "list_agent_sessions", map[string]any{"ownerId": "tea-a", "limit": 1})
		var limitedOut listResult
		if limited.IsError || json.Unmarshal([]byte(toolText(limited, 0)), &limitedOut) != nil || len(limitedOut.AgentSessions) != 1 {
			t.Fatalf("limit=1 = isError=%v %s, want 1 session", limited.IsError, toolText(limited, 0))
		}
	})

	t.Run("get_agent_session_transcript", func(t *testing.T) {
		svc, st, fga, _ := fixture()
		id := seedSession(st, fga, func(r *store.AgentSession) { r.Phase = PhaseCompleted })
		seedCompletedTurn(st, id, 1, `{"type":"text","text":"one"}`, `{"type":"text","text":"two"}`)
		client := newMCPClient(t, caller("alice"), svc)

		assertMCPRejectsBadLimit(t, client, "alice", "get_agent_session_transcript", map[string]any{"id": id})

		omitted := callTool(t, client, "alice", "get_agent_session_transcript", map[string]any{"id": id})
		var omittedOut TranscriptPage
		if omitted.IsError || json.Unmarshal([]byte(toolText(omitted, 0)), &omittedOut) != nil || len(omittedOut.Parts) != 2 {
			t.Fatalf("omitted limit = isError=%v %s, want 2 parts", omitted.IsError, toolText(omitted, 0))
		}
		limited := callTool(t, client, "alice", "get_agent_session_transcript", map[string]any{"id": id, "limit": 1})
		var limitedOut TranscriptPage
		if limited.IsError || json.Unmarshal([]byte(toolText(limited, 0)), &limitedOut) != nil || len(limitedOut.Parts) != 1 {
			t.Fatalf("limit=1 = isError=%v %s, want 1 part", limited.IsError, toolText(limited, 0))
		}
	})

	t.Run("list_agent_session_attachments", func(t *testing.T) {
		svc, _, _, _, _, _ := attachmentFixture()
		client := newMCPClient(t, caller("alice"), svc)
		a1 := mcpUpload(t, client, "alice", "one.log", []byte("1"))
		a2 := mcpUpload(t, client, "alice", "two.log", []byte("2"))
		res := callTool(t, client, "alice", "create_agent_session", map[string]any{
			"ownerId":       "tea-a",
			"agentConfig":   map[string]any{"agent": "claude", "task": "t"},
			"attachmentIds": []string{a1.ID, a2.ID},
		})
		var view View
		if res.IsError || json.Unmarshal([]byte(toolText(res, 0)), &view) != nil {
			t.Fatalf("create = %s", toolText(res, 0))
		}

		assertMCPRejectsBadLimit(t, client, "alice", "list_agent_session_attachments", map[string]any{"id": view.ID})

		omitted := callTool(t, client, "alice", "list_agent_session_attachments", map[string]any{"id": view.ID})
		var omittedOut listAttachmentsResult
		if omitted.IsError || json.Unmarshal([]byte(toolText(omitted, 0)), &omittedOut) != nil || len(omittedOut.Attachments) != 2 {
			t.Fatalf("omitted limit = isError=%v %s, want 2 attachments", omitted.IsError, toolText(omitted, 0))
		}
		limited := callTool(t, client, "alice", "list_agent_session_attachments", map[string]any{"id": view.ID, "limit": 1})
		var limitedOut listAttachmentsResult
		if limited.IsError || json.Unmarshal([]byte(toolText(limited, 0)), &limitedOut) != nil || len(limitedOut.Attachments) != 1 {
			t.Fatalf("limit=1 = isError=%v %s, want 1 attachment", limited.IsError, toolText(limited, 0))
		}
	})

	t.Run("list_agent_automations_and_runs", func(t *testing.T) {
		a := newAutomationAdapters(t)
		history := &runHistoryFake{fakeAutomations: a.fake}
		a.svc.Automations = history
		status1, first := a.rest(http.MethodPost, "/v1/agent-automations?ownerId=tea-a", automationBody("nightly-1"), "dev")
		status2, _ := a.rest(http.MethodPost, "/v1/agent-automations?ownerId=tea-a", automationBody("nightly-2"), "dev")
		if status1 != http.StatusCreated || status2 != http.StatusCreated {
			t.Fatalf("create automations = %d, %d", status1, status2)
		}
		autoID := first["id"].(string)
		base := time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)
		for i := range 2 {
			history.runs = append(history.runs, store.AgentAutomationRun{
				AutomationID: autoID, FireAt: base.Add(-time.Duration(i) * time.Hour), Outcome: "started",
				SessionID: fmt.Sprintf("ags-%d", i), CreatedAt: base,
			})
		}

		client := newMCPClient(t, caller("dev"), a.svc)
		assertMCPRejectsBadLimit(t, client, "dev", "list_agent_automations", map[string]any{"ownerId": "tea-a"})
		assertMCPRejectsBadLimit(t, client, "dev", "list_agent_automation_runs", map[string]any{"ownerId": "tea-a", "automation": autoID})

		omittedAutos := callTool(t, client, "dev", "list_agent_automations", map[string]any{"ownerId": "tea-a"})
		var autoOut AgentAutomationList
		if omittedAutos.IsError || json.Unmarshal([]byte(toolText(omittedAutos, 0)), &autoOut) != nil || len(autoOut.Automations) != 2 {
			t.Fatalf("omitted automations = isError=%v %s, want 2", omittedAutos.IsError, toolText(omittedAutos, 0))
		}
		limitedAutos := callTool(t, client, "dev", "list_agent_automations", map[string]any{"ownerId": "tea-a", "limit": 1})
		var limitedAutoOut AgentAutomationList
		if limitedAutos.IsError || json.Unmarshal([]byte(toolText(limitedAutos, 0)), &limitedAutoOut) != nil || len(limitedAutoOut.Automations) != 1 {
			t.Fatalf("limit=1 automations = isError=%v %s, want 1", limitedAutos.IsError, toolText(limitedAutos, 0))
		}

		omittedRuns := callTool(t, client, "dev", "list_agent_automation_runs", map[string]any{"ownerId": "tea-a", "automation": autoID})
		var runOut AgentAutomationRunList
		if omittedRuns.IsError || json.Unmarshal([]byte(toolText(omittedRuns, 0)), &runOut) != nil || len(runOut.Runs) != 2 {
			t.Fatalf("omitted runs = isError=%v %s, want 2", omittedRuns.IsError, toolText(omittedRuns, 0))
		}
		limitedRuns := callTool(t, client, "dev", "list_agent_automation_runs", map[string]any{"ownerId": "tea-a", "automation": autoID, "limit": 1})
		var limitedRunOut AgentAutomationRunList
		if limitedRuns.IsError || json.Unmarshal([]byte(toolText(limitedRuns, 0)), &limitedRunOut) != nil || len(limitedRunOut.Runs) != 1 {
			t.Fatalf("limit=1 runs = isError=%v %s, want 1", limitedRuns.IsError, toolText(limitedRuns, 0))
		}
	})

	t.Run("list_agent_skill_versions", func(t *testing.T) {
		s := newSkillVersionSurfaces(t)
		created, err := s.svc.CreateAgentSkill(caller("admin"), "tea-a", AgentSkillInput{
			Name:        scopePtr("deploy-check"),
			Description: scopePtr("v1"),
			Body:        scopePtr("step 1\n"),
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.svc.UpdateAgentSkill(caller("admin"), "tea-a", created.ID, AgentSkillInput{
			Body: scopePtr("step 1\nstep 2\n"),
		}); err != nil {
			t.Fatal(err)
		}

		client := newMCPClient(t, caller("dev"), s.svc)
		assertMCPRejectsBadLimit(t, client, "dev", "list_agent_skill_versions", map[string]any{"ownerId": "tea-a", "skill": created.ID})

		omitted := callTool(t, client, "dev", "list_agent_skill_versions", map[string]any{"ownerId": "tea-a", "skill": created.ID})
		var omittedOut AgentSkillVersionList
		if omitted.IsError || json.Unmarshal([]byte(toolText(omitted, 0)), &omittedOut) != nil || len(omittedOut.Versions) != 2 {
			t.Fatalf("omitted versions = isError=%v %s, want 2", omitted.IsError, toolText(omitted, 0))
		}
		limited := callTool(t, client, "dev", "list_agent_skill_versions", map[string]any{"ownerId": "tea-a", "skill": created.ID, "limit": 1})
		var limitedOut AgentSkillVersionList
		if limited.IsError || json.Unmarshal([]byte(toolText(limited, 0)), &limitedOut) != nil || len(limitedOut.Versions) != 1 {
			t.Fatalf("limit=1 versions = isError=%v %s, want 1", limited.IsError, toolText(limited, 0))
		}
	})
}

func TestMCPWaitRejectsZeroAndNullTimeoutSeconds(t *testing.T) {
	svc, _, ids := waitFixture(t, PhaseRunning, PhaseCompleted)
	client := newMCPClient(t, caller("alice"), svc)

	// Explicit timeoutSeconds=0 fails fast in normalizeWait for a live
	// working session (never silently blocking for 25 s). A synthetic id is
	// refused first, as get_agent_session refuses it, and as fast
	// (w34-routine/232).
	start := time.Now()
	if res := callTool(t, client, "alice", "wait_agent_sessions", map[string]any{"ids": []string{"ags-00000000000000000000"}, "timeoutSeconds": 0}); !res.IsError || toolText(res, 0) != "FORBIDDEN: forbidden" || time.Since(start) > time.Second {
		t.Errorf("zero on synthetic id: isError=%v text=%q after %s, want an immediate FORBIDDEN", res.IsError, toolText(res, 0), time.Since(start))
	}
	for name, args := range map[string]map[string]any{
		"zero on working": {"ids": []string{ids[0]}, "timeoutSeconds": 0},
		"negative":        {"ids": []string{ids[0]}, "timeoutSeconds": -5},
		"above max":       {"ids": []string{ids[0]}, "timeoutSeconds": 999},
	} {
		start := time.Now()
		res := callTool(t, client, "alice", "wait_agent_sessions", args)
		if elapsed := time.Since(start); elapsed > time.Second {
			t.Errorf("%s took %s, want immediate rejection", name, elapsed)
		}
		text := toolText(res, 0)
		if !res.IsError || !strings.Contains(text, "AGENT_SESSION_INPUT_INVALID") || !strings.Contains(text, "timeoutSeconds must be 1-25") {
			t.Errorf("%s: isError=%v text=%q, want AGENT_SESSION_INPUT_INVALID: timeoutSeconds must be 1-25", name, res.IsError, text)
		}
	}

	// Explicit null is refused by the non-nullable integer schema.
	res, err := client.CallTool(caller("alice"), &mcp.CallToolParams{
		Name:      "wait_agent_sessions",
		Arguments: map[string]any{"ids": []string{ids[1]}, "timeoutSeconds": nil},
	})
	if err == nil && !res.IsError {
		t.Fatalf("timeoutSeconds=null unexpectedly succeeded: %s", toolText(res, 0))
	}

	// Omitted timeoutSeconds defaults to 25 s and succeeds on a settled session.
	okRes := callTool(t, client, "alice", "wait_agent_sessions", map[string]any{"ids": []string{ids[1]}})
	if okRes.IsError {
		t.Fatalf("omitted timeoutSeconds failed: %s", toolText(okRes, 0))
	}
}

func TestServiceListsRejectNegativeLimit(t *testing.T) {
	a := newAutomationAdapters(t)
	history := &runHistoryFake{fakeAutomations: a.fake}
	a.svc.Automations = history
	status, createdAuto := a.rest(http.MethodPost, "/v1/agent-automations?ownerId=tea-a", automationBody("neg-limit"), "dev")
	if status != http.StatusCreated {
		t.Fatalf("create automation = %d", status)
	}
	autoID := createdAuto["id"].(string)

	if _, err := a.svc.AgentAutomations(caller("dev"), "tea-a", false, "", -1); !errors.Is(err, core.ErrLimitNotPositive) {
		t.Errorf("AgentAutomations(limit=-1) = %v, want core.ErrLimitNotPositive", err)
	}
	if _, err := a.svc.AgentAutomationRuns(caller("dev"), "tea-a", autoID, "", -1); !errors.Is(err, core.ErrLimitNotPositive) {
		t.Errorf("AgentAutomationRuns(limit=-1) = %v, want core.ErrLimitNotPositive", err)
	}

	s := newSkillVersionSurfaces(t)
	skill, err := s.svc.CreateAgentSkill(caller("admin"), "tea-a", AgentSkillInput{
		Name:        scopePtr("neg-limit-skill"),
		Description: scopePtr("d"),
		Body:        scopePtr("b\n"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.svc.AgentSkillVersions(caller("dev"), "tea-a", skill.ID, "", -1); !errors.Is(err, core.ErrLimitNotPositive) {
		t.Errorf("AgentSkillVersions(limit=-1) = %v, want core.ErrLimitNotPositive", err)
	}

	attSvc, _, _, _, _, _ := attachmentFixture()
	sess, err := attSvc.Create(caller("alice"), CreateRequest{OwnerID: "tea-a", AgentConfig: AgentConfig{Agent: "claude", Task: "t"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := attSvc.ListAttachments(caller("alice"), sess.ID, AttachmentListQuery{Limit: -1}); !errors.Is(err, core.ErrLimitNotPositive) {
		t.Errorf("ListAttachments(limit=-1) = %v, want core.ErrLimitNotPositive", err)
	}
}
