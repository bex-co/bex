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
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

func apiKeyCaller(clientID string) context.Context {
	return core.WithIdentity(context.Background(), core.Identity{
		Subject:  clientID,
		ClientID: clientID,
		Method:   core.MethodOAuth2,
	})
}

type failingKeyCreators struct {
	err error
}

func (f failingKeyCreators) APIKeyCreator(context.Context, string) (string, bool, error) {
	return "", false, f.err
}

func TestAPIKeyAutomationAttributionAcrossSurfaces(t *testing.T) {
	fake := newFakeAutomations()
	svc, audit := automationTestService("tea-a", fake)
	svc.Authz = roleChecker{workspace: "tea-a", roles: map[string]string{
		"admin":      "admin",
		"dev":        "developer",
		"dev2":       "developer",
		"viewer":     "viewer",
		"key-dev":    "developer",
		"key-dev-2":  "developer",
		"key-admin":  "admin",
		"key-unattr": "developer",
	}}
	svc.KeyCreators = coretest.KeyCreators{
		"key-dev":    "dev",
		"key-dev-2":  "dev",
		"key-admin":  "admin",
		"key-unattr": "",
	}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	restAs := func(ctx context.Context, method, path string, body any) (int, map[string]any) {
		t.Helper()
		var reader *strings.Reader
		if body == nil {
			reader = strings.NewReader("")
		} else {
			raw, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			reader = strings.NewReader(string(raw))
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(method, path, reader).WithContext(ctx))
		var out map[string]any
		if rec.Body.Len() > 0 {
			if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
				t.Fatalf("%s %s: body %q: %v", method, path, rec.Body.String(), err)
			}
		}
		return rec.Code, out
	}

	gqlAs := func(ctx context.Context, query string) (map[string]any, string) {
		t.Helper()
		result := graphql.Do(graphql.Params{Schema: environmentSchema(t, svc), Context: ctx, RequestString: query})
		if len(result.Errors) > 0 {
			code, _ := result.Errors[0].Extensions["code"].(string)
			return nil, code
		}
		data, _ := result.Data.(map[string]any)
		return data, ""
	}

	mcpAs := func(ctx context.Context, tool string, args map[string]any) (map[string]any, string) {
		t.Helper()
		res, err := newMCPClient(t, ctx, svc).CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Fatalf("MCP %s: %v", tool, err)
		}
		if res.IsError {
			return nil, res.Content[0].(*mcp.TextContent).Text
		}
		out, _ := res.StructuredContent.(map[string]any)
		return out, ""
	}

	keyCtx := apiKeyCaller("key-dev")

	// 1. MCP create with an attributed API key attributes createdBy to "dev".
	mcpCreated, errText := mcpAs(keyCtx, "create_agent_automation", withOwner(automationBody("from-mcp-key")))
	if errText != "" || mcpCreated["createdBy"] != "dev" {
		t.Fatalf("MCP create_agent_automation = %v / %q, want createdBy=dev", mcpCreated, errText)
	}
	mcpID, _ := mcpCreated["id"].(string)
	// Audit rows still record the actual calling key subject from ctx.
	if len(audit.events) == 0 || audit.events[len(audit.events)-1].Caller != "key-dev" {
		t.Fatalf("audit caller = %+v, want key-dev", audit.events)
	}

	// 2. REST create with an attributed API key attributes createdBy to "dev".
	status, restCreated := restAs(keyCtx, http.MethodPost, "/v1/agent-automations?ownerId=tea-a", automationBody("from-rest-key"))
	if status != http.StatusCreated || restCreated["createdBy"] != "dev" {
		t.Fatalf("REST create = %d %v, want 201 createdBy=dev", status, restCreated)
	}
	restID, _ := restCreated["id"].(string)

	// 3. GraphQL create with an attributed API key attributes createdBy to "dev".
	gqlData, gqlCode := gqlAs(keyCtx, `mutation { createAgentAutomation(ownerId: "tea-a", input: {name: "from-gql-key", triggers: [{type: "schedule", schedule: {frequency: "day", at: "09:00", timezone: "UTC"}}], template: {task: "t", repo: "bex-co/example", agentConfig: {agent: "codex", model: "gpt-5"}}}) { id createdBy } }`)
	if gqlCode != "" {
		t.Fatalf("GraphQL create error = %q", gqlCode)
	}
	gqlCreated := gqlData["createAgentAutomation"].(map[string]any)
	if gqlCreated["createdBy"] != "dev" {
		t.Fatalf("GraphQL createdBy = %v, want dev", gqlCreated["createdBy"])
	}
	gqlID, _ := gqlCreated["id"].(string)

	wantIDs := []string{mcpID, restID, gqlID}
	slices.Sort(wantIDs)

	// 4. The human creator ("dev") sees all three in mine=true on REST, GraphQL, and MCP.
	status, restList := restAs(caller("dev"), http.MethodGet, "/v1/agent-automations?ownerId=tea-a&mine=true", nil)
	if status != http.StatusOK {
		t.Fatalf("REST mine=true = %d %v", status, restList)
	}
	gotREST := make([]string, 0, 3)
	for _, item := range restList["automations"].([]any) {
		gotREST = append(gotREST, item.(map[string]any)["id"].(string))
	}
	slices.Sort(gotREST)
	if !slices.Equal(gotREST, wantIDs) {
		t.Fatalf("REST dev mine=true ids = %v, want %v", gotREST, wantIDs)
	}

	gqlList, gqlCode := gqlAs(caller("dev"), `{ agentAutomations(ownerId: "tea-a", mine: true) { automations { id createdBy } } }`)
	if gqlCode != "" {
		t.Fatalf("GraphQL mine=true error = %q", gqlCode)
	}
	gotGQL := make([]string, 0, 3)
	for _, item := range gqlList["agentAutomations"].(map[string]any)["automations"].([]any) {
		gotGQL = append(gotGQL, item.(map[string]any)["id"].(string))
	}
	slices.Sort(gotGQL)
	if !slices.Equal(gotGQL, wantIDs) {
		t.Fatalf("GraphQL dev mine=true ids = %v, want %v", gotGQL, wantIDs)
	}

	mcpList, errText := mcpAs(apiKeyCaller("key-dev-2"), "list_agent_automations", map[string]any{"ownerId": "tea-a", "mine": true})
	if errText != "" {
		t.Fatalf("MCP key-dev-2 mine=true error = %q", errText)
	}
	gotMCP := make([]string, 0, 3)
	for _, item := range mcpList["automations"].([]any) {
		gotMCP = append(gotMCP, item.(map[string]any)["id"].(string))
	}
	slices.Sort(gotMCP)
	if !slices.Equal(gotMCP, wantIDs) {
		t.Fatalf("MCP key-dev-2 mine=true ids = %v, want %v", gotMCP, wantIDs)
	}

	// 5. The human creator can update, pause, resume, and delete what their API key created.
	status, patched := restAs(caller("dev"), http.MethodPatch, "/v1/agent-automations/"+mcpID+"?ownerId=tea-a", map[string]any{"name": "from-mcp-key-edited"})
	if status != http.StatusOK || patched["name"] != "from-mcp-key-edited" || patched["createdBy"] != "dev" {
		t.Fatalf("REST dev PATCH = %d %v, want 200", status, patched)
	}
	status, paused := restAs(caller("dev"), http.MethodPost, "/v1/agent-automations/"+mcpID+"/pause?ownerId=tea-a", nil)
	if status != http.StatusOK || paused["enabled"] != false {
		t.Fatalf("REST dev pause = %d %v", status, paused)
	}
	status, resumed := restAs(caller("dev"), http.MethodPost, "/v1/agent-automations/"+mcpID+"/resume?ownerId=tea-a", nil)
	if status != http.StatusOK || resumed["enabled"] != true {
		t.Fatalf("REST dev resume = %d %v", status, resumed)
	}
	// Another member still gets 403 AGENT_AUTOMATION_NOT_CREATOR on PATCH and cannot delete.
	status, denied := restAs(caller("dev2"), http.MethodPatch, "/v1/agent-automations/"+mcpID+"?ownerId=tea-a", map[string]any{"name": "hijack"})
	if status != http.StatusForbidden || denied["code"] != CodeAutomationNotCreator {
		t.Fatalf("dev2 PATCH = %d %v, want 403 %s", status, denied, CodeAutomationNotCreator)
	}
	status, _ = restAs(caller("dev"), http.MethodDelete, "/v1/agent-automations/"+gqlID+"?ownerId=tea-a", nil)
	if status != http.StatusNoContent {
		t.Fatalf("dev DELETE = %d, want 204", status)
	}

	// 6. TakeOverAgentAutomation via an admin's attributed API key attributes createdBy to "admin".
	taken, err := svc.TakeOverAgentAutomation(apiKeyCaller("key-admin"), "tea-a", restID)
	if err != nil || taken.CreatedBy != "admin" {
		t.Fatalf("TakeOverAgentAutomation(key-admin) = %+v / %v, want createdBy=admin", taken, err)
	}

	// 7. A pre-existing legacy row with created_by="key-dev" is still editable/manageable
	//    by "dev" (and heals created_by to "dev" on update).
	legacyRow := fake.rows[mcpID]
	legacyRow.ID = ids.New(ids.AgentAutomation)
	legacyRow.Name = "legacy-key-row"
	legacyRow.CreatedBy = "key-dev"
	fake.rows[legacyRow.ID] = legacyRow
	newName := "legacy-healed"
	healed, err := svc.UpdateAgentAutomation(caller("dev"), "tea-a", legacyRow.ID, AgentAutomationInput{Name: &newName})
	if err != nil || healed.CreatedBy != "dev" || healed.Name != newName {
		t.Fatalf("UpdateAgentAutomation on legacy row = %+v / %v, want healed createdBy=dev", healed, err)
	}

	// 8. Unattributed legacy API key cannot create a new automation.
	unattrName := "unattr-auto"
	triggers := []AutomationTrigger{{
		Type:     automationTriggerSchedule,
		Schedule: &AutomationSchedule{Frequency: "day", At: "09:00", Timezone: "UTC"},
	}}
	_, err = svc.CreateAgentAutomation(apiKeyCaller("key-unattr"), "tea-a", AgentAutomationInput{
		Name:     &unattrName,
		Triggers: triggers,
		Template: validAutomationTemplate(),
	})
	if !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("CreateAgentAutomation(key-unattr) err = %v, want ErrForbidden", err)
	}

	// 9. Key-registry outage fails closed with ErrAuthzUnavailable.
	svc.KeyCreators = failingKeyCreators{err: errors.New("hydra down")}
	if _, err := svc.CreateAgentAutomation(keyCtx, "tea-a", AgentAutomationInput{
		Name: &unattrName, Triggers: triggers, Template: validAutomationTemplate(),
	}); !errors.Is(err, core.ErrAuthzUnavailable) {
		t.Fatalf("CreateAgentAutomation on outage err = %v, want ErrAuthzUnavailable", err)
	}
	if _, err := svc.AgentAutomations(keyCtx, "tea-a", true, "", 20); !errors.Is(err, core.ErrAuthzUnavailable) {
		t.Fatalf("AgentAutomations(mine=true) on outage err = %v, want ErrAuthzUnavailable", err)
	}
	if _, err := svc.UpdateAgentAutomation(keyCtx, "tea-a", mcpID, AgentAutomationInput{Name: &newName}); !errors.Is(err, core.ErrAuthzUnavailable) {
		t.Fatalf("UpdateAgentAutomation on outage err = %v, want ErrAuthzUnavailable", err)
	}
	if _, err := svc.TakeOverAgentAutomation(apiKeyCaller("key-admin"), "tea-a", mcpID); !errors.Is(err, core.ErrAuthzUnavailable) {
		t.Fatalf("TakeOverAgentAutomation on outage err = %v, want ErrAuthzUnavailable", err)
	}
	if err := svc.DeleteAgentAutomation(keyCtx, "tea-a", mcpID); !errors.Is(err, core.ErrAuthzUnavailable) {
		t.Fatalf("DeleteAgentAutomation on outage err = %v, want ErrAuthzUnavailable", err)
	}
}

func TestAPIKeySessionAndAttachmentAttribution(t *testing.T) {
	svc, st, fga, _ := fixture()
	rows := &fakeAttachmentRows{rows: map[string]store.AgentAttachment{}, state: map[string]string{}}
	svc.Store = bindingStore{fakeStore: st, rows: rows}
	svc.Attachments = &fakeObjects{data: map[string][]byte{}}
	svc.AttachmentRows = rows
	svc.AttachmentCopier = &fakeCopier{}

	ws := fga.members["alice"]
	fga.members["key-alice"] = ws
	fga.members["bob"] = ws
	fga.members["key-bob"] = ws
	svc.KeyCreators = coretest.KeyCreators{
		"key-alice": "alice",
		"key-bob":   "bob",
	}

	keyAlice := apiKeyCaller("key-alice")
	keyBob := apiKeyCaller("key-bob")

	// Upload an attachment via key-alice: attributed to "alice".
	att, err := svc.UploadAttachment(keyAlice, UploadAttachmentRequest{
		OwnerID: ws, Name: "notes.txt", Size: int64(len("hello")), Body: strings.NewReader("hello"),
	})
	if err != nil {
		t.Fatalf("UploadAttachment(key-alice): %v", err)
	}
	if rows.rows[att.ID].CreatedBy != "alice" {
		t.Fatalf("attachment CreatedBy = %q, want alice", rows.rows[att.ID].CreatedBy)
	}

	// Both human "alice" and "key-alice" can read the unbound attachment; bob/key-bob cannot.
	if _, err := svc.GetAttachment(caller("alice"), att.ID); err != nil {
		t.Fatalf("GetAttachment(alice) on key-alice upload: %v", err)
	}
	if _, err := svc.GetAttachment(keyAlice, att.ID); err != nil {
		t.Fatalf("GetAttachment(key-alice) on key-alice upload: %v", err)
	}
	if _, err := svc.GetAttachment(keyBob, att.ID); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("GetAttachment(key-bob) err = %v, want ErrNotFound", err)
	}

	// key-alice binds its own uploaded attachment in Create; session CreatedBy is "alice".
	in := createInput()
	in.AttachmentIDs = []string{att.ID}
	created, err := svc.Create(keyAlice, in)
	if err != nil {
		t.Fatalf("Create(key-alice) with attachment: %v", err)
	}
	if created.CreatedBy != "alice" {
		t.Fatalf("session CreatedBy = %q, want alice", created.CreatedBy)
	}
	if rows.rows[att.ID].SessionID != created.ID {
		t.Fatalf("attachment SessionID = %q, want %q", rows.rows[att.ID].SessionID, created.ID)
	}

	// Human "alice" creates a second session; bob creates a third.
	st.now = st.now.Add(time.Second)
	humanSession, err := svc.Create(caller("alice"), createInput())
	if err != nil {
		t.Fatalf("Create(alice): %v", err)
	}
	st.now = st.now.Add(time.Second)
	bobSession, err := svc.Create(keyBob, createInput())
	if err != nil {
		t.Fatalf("Create(key-bob): %v", err)
	}
	if bobSession.CreatedBy != "bob" {
		t.Fatalf("bob session CreatedBy = %q, want bob", bobSession.CreatedBy)
	}

	// Both human "alice" and "key-alice" see the exact same mine=true sessions (created + humanSession, not bobSession).
	wantAlice := []string{created.ID, humanSession.ID}
	slices.Sort(wantAlice)
	gotHuman := listIDs(t, svc, caller("alice"), ListRequest{OwnerID: ws, Mine: true})
	slices.Sort(gotHuman)
	if !slices.Equal(gotHuman, wantAlice) {
		t.Fatalf("List(alice, mine=true) = %v, want %v", gotHuman, wantAlice)
	}
	gotKey := listIDs(t, svc, keyAlice, ListRequest{OwnerID: ws, Mine: true})
	slices.Sort(gotKey)
	if !slices.Equal(gotKey, wantAlice) {
		t.Fatalf("List(key-alice, mine=true) = %v, want %v", gotKey, wantAlice)
	}

	// Direct Steer by key-alice attaches a file uploaded by human "alice" cleanly.
	row := st.rows[created.ID]
	row.Phase = PhaseCompleted
	st.rows[created.ID] = row
	att2, err := svc.UploadAttachment(caller("alice"), UploadAttachmentRequest{
		OwnerID: ws, Name: "followup.txt", Size: int64(len("more")), Body: strings.NewReader("more"),
	})
	if err != nil {
		t.Fatalf("UploadAttachment(alice): %v", err)
	}
	if _, err := svc.Steer(keyAlice, SteerRequest{SessionID: created.ID, Prompt: "use followup", AttachmentIDs: []string{att2.ID}}); err != nil {
		t.Fatalf("Steer(key-alice) with alice's attachment: %v", err)
	}
	if rows.rows[att2.ID].SessionID != created.ID {
		t.Fatalf("second attachment SessionID = %q, want %q", rows.rows[att2.ID].SessionID, created.ID)
	}

	// Key-registry outage fails closed on session/attachment verbs.
	svc.KeyCreators = failingKeyCreators{err: errors.New("hydra down")}
	if _, _, err := svc.List(keyAlice, ListRequest{OwnerID: ws, Mine: true}); !errors.Is(err, core.ErrAuthzUnavailable) {
		t.Fatalf("List(mine=true) on outage = %v, want ErrAuthzUnavailable", err)
	}
	if _, err := svc.UploadAttachment(keyAlice, UploadAttachmentRequest{
		OwnerID: ws, Name: "fail.txt", Size: 1, Body: strings.NewReader("x"),
	}); !errors.Is(err, core.ErrAuthzUnavailable) {
		t.Fatalf("UploadAttachment on outage = %v, want ErrAuthzUnavailable", err)
	}
}

func TestBackgroundWorkersEnforceKeyCeilingOnLegacyAPIKeyRows(t *testing.T) {
	ws := "tea-a"
	fga := &schedFGA{
		ws:      ws,
		parents: map[string]string{},
		roles: map[string]string{
			"alice":     "viewer",    // demoted: lost can_create
			"key-stale": "developer", // stale FGA tuple still holds can_create
		},
	}
	st := newFakeStore()
	automations := newFakeAutomations()
	svc := &Service{
		Base: &core.Base{
			Authz:       fga,
			Workspace:   fga,
			KeyCreators: coretest.KeyCreators{"key-stale": "alice"},
			Clock:       func() time.Time { return automationTestNow },
		},
		Store:          st,
		Tuples:         fga,
		Sandbox:        &fakeLifecycle{},
		TicketSecret:   []byte("session-secret"),
		GatewayURL:     "wss://ssh.bex.co/agent-sessions",
		ModelProxyURL:  "http://bex-ssh-gateway.bex-system.svc.cluster.local:8084",
		ModelKeys:      fixtureModelKeys(ws),
		Automations:    automations,
		dispatchRunner: func(func()) {},
	}

	// 1. Automation scheduler: legacy row with CreatedBy="key-stale" must be denied via keyCeiling.
	tplBytes, _ := json.Marshal(AutomationTemplate{
		Task: "nightly check", Repo: "bex-co/example",
		AgentConfig: AutomationAgentConfig{Agent: "codex", Model: "gpt-5"},
	})
	autoID := ids.New(ids.AgentAutomation)
	decision, err := svc.decideAutomationRun(context.Background(), AuditVerbFireAgentAutomation, store.ClaimedRun{
		Automation: store.AgentAutomation{ID: autoID, WorkspaceID: ws, Name: "legacy", Enabled: true, CreatedBy: "key-stale", Template: tplBytes},
		Run:        store.AgentAutomationRun{AutomationID: autoID, FireAt: automationTestNow},
	})
	if err != nil || decision.outcome != store.AutomationRunDenied {
		t.Fatalf("decideAutomationRun(key-stale with demoted creator) = (%q, %v), want (%q, nil)", decision.outcome, err, store.AutomationRunDenied)
	}

	// 2. spawnChild: legacy parent session with CreatedBy="key-stale" must be denied via keyCeiling.
	cfgBytes, _ := json.Marshal(AgentConfig{Agent: "codex", Model: "gpt-5", Task: "parent"})
	parentID := ids.New(ids.AgentSession)
	st.rows[parentID] = store.AgentSession{
		ID: parentID, WorkspaceID: ws, Repo: "bex-co/example", Branch: "bex-agent/parent",
		AgentConfig: cfgBytes, Phase: PhaseRunning, SandboxID: "sbx-" + parentID, CreatedBy: "key-stale",
	}
	fga.parents[parentID] = ws
	if _, err := spawnUnder(context.Background(), svc, parentID, SpawnRequest{Task: "child"}); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("spawnChild(key-stale with demoted creator) err = %v, want ErrForbidden", err)
	}

	// 3. coordinatingParent (MessageChildSession): legacy parent session with CreatedBy="key-stale" must be denied via keyCeiling.
	childID := ids.New(ids.AgentSession)
	st.rows[childID] = store.AgentSession{
		ID: childID, WorkspaceID: ws, Repo: "bex-co/example", Branch: "bex-agent/child",
		AgentConfig: cfgBytes, Phase: PhaseCompleted, ParentSessionID: parentID, RootSessionID: parentID, Depth: 1, CreatedBy: "key-stale",
	}
	fga.parents[childID] = ws
	env := agentsession.SpawnEnvelope{
		Kind: agentsession.SpawnKind, Workspace: ws, SessionID: parentID,
		PodName: "sbx-" + parentID + "-0", PodUID: "uid-" + parentID,
		Op: agentsession.SpawnOpMessage, ChildID: childID,
		Message: &agentsession.SpawnMessage{Prompt: "keep going"},
	}
	if _, err := svc.MessageChildSession(context.Background(), env); spawnCode(err) != SpawnCreatorForbiddenCode {
		t.Fatalf("MessageChildSession(key-stale with demoted creator) code = %q (%v), want %s", spawnCode(err), err, SpawnCreatorForbiddenCode)
	}

	// 4. PRFeedback.deliver: legacy session with CreatedBy="key-stale" receiving CI failure must be denied and dropped via keyCeiling.
	fbItems := []store.AgentSessionFeedback{{
		SessionID: childID, SourceKey: "suite:1", Kind: store.FeedbackCIFailure,
		Actor: "key-stale", Body: "CI failed", HeadSHA: st.rows[childID].HeadSHA, CreatedAt: automationTestNow,
	}}
	fbStore := &fakeFeedbackStore{session: st.rows[childID]}
	fb := &PRFeedback{Sessions: svc, Store: fbStore, Now: func() time.Time { return automationTestNow }}
	fb.deliver(context.Background(), store.FeedbackBatch{Session: st.rows[childID], Items: fbItems})
	if len(fbStore.dropped) != 1 || len(fbStore.delivered) != 0 {
		t.Fatalf("PRFeedback.deliver(key-stale with demoted creator): dropped=%v delivered=%v, want 1 dropped and 0 delivered", fbStore.dropped, fbStore.delivered)
	}

	// 5. MessageQueue.deliver: legacy queued message with Author="key-stale" must be denied and dropped via keyCeiling.
	mq := newMemQueue()
	mq.message = store.QueuedAgentMessage{ID: "aqm-stale", SessionID: childID, Author: "key-stale", Prompt: "next step", CreatedAt: automationTestNow}
	d := &MessageQueue{Sessions: svc, Store: mq, Metrics: NewQueueMetrics(prometheus.NewRegistry()), Now: func() time.Time { return automationTestNow }}
	d.deliver(context.Background(), store.QueuedMessageClaim{Session: st.rows[childID], Message: mq.message})
	if mq.dropped == "" || mq.delivered {
		t.Fatalf("MessageQueue.deliver(key-stale with demoted creator): dropped=%q delivered=%v, want dropped", mq.dropped, mq.delivered)
	}

	// 6. Key-registry outage fails closed as transient (does not settle denied or drop).
	svc.KeyCreators = failingKeyCreators{err: errors.New("hydra down")}
	if _, err := svc.decideAutomationRun(context.Background(), AuditVerbFireAgentAutomation, store.ClaimedRun{
		Automation: store.AgentAutomation{ID: autoID, WorkspaceID: ws, Name: "legacy", Enabled: true, CreatedBy: "key-stale", Template: tplBytes},
		Run:        store.AgentAutomationRun{AutomationID: autoID, FireAt: automationTestNow},
	}); !errors.Is(err, core.ErrAuthzUnavailable) {
		t.Fatalf("decideAutomationRun on outage err = %v, want ErrAuthzUnavailable", err)
	}
	if _, err := spawnUnder(context.Background(), svc, parentID, SpawnRequest{Task: "child"}); !errors.Is(err, core.ErrAuthzUnavailable) {
		t.Fatalf("spawnChild on outage err = %v, want ErrAuthzUnavailable", err)
	}
	if _, err := svc.MessageChildSession(context.Background(), env); spawnCode(err) != agentsession.SpawnUnavailable {
		t.Fatalf("MessageChildSession on outage code = %q (%v), want %s", spawnCode(err), err, agentsession.SpawnUnavailable)
	}
	fbItems2 := []store.AgentSessionFeedback{{
		SessionID: childID, SourceKey: "suite:2", Kind: store.FeedbackCIFailure,
		Actor: "key-stale", Body: "CI failed", HeadSHA: st.rows[childID].HeadSHA, CreatedAt: automationTestNow,
	}}
	fbStore2 := &fakeFeedbackStore{session: st.rows[childID]}
	fb2 := &PRFeedback{Sessions: svc, Store: fbStore2, Now: func() time.Time { return automationTestNow }}
	fb2.deliver(context.Background(), store.FeedbackBatch{Session: st.rows[childID], Items: fbItems2})
	if len(fbStore2.dropped) != 0 || len(fbStore2.released) != 1 {
		t.Fatalf("PRFeedback.deliver on outage: dropped=%v released=%v, want 0 dropped and 1 released", fbStore2.dropped, fbStore2.released)
	}
	mq2 := newMemQueue()
	mq2.message = store.QueuedAgentMessage{ID: "aqm-outage", SessionID: childID, Author: "key-stale", Prompt: "next step", CreatedAt: automationTestNow}
	d2 := &MessageQueue{Sessions: svc, Store: mq2, Metrics: NewQueueMetrics(prometheus.NewRegistry()), Now: func() time.Time { return automationTestNow }}
	d2.deliver(context.Background(), store.QueuedMessageClaim{Session: st.rows[childID], Message: mq2.message})
	if mq2.dropped != "" || mq2.blocked == "" {
		t.Fatalf("MessageQueue.deliver on outage: dropped=%q blocked=%q, want released/blocked", mq2.dropped, mq2.blocked)
	}
}

func TestAPIKeyUnboundAttachmentCrossCallerAndQuotaAcrossSurfaces(t *testing.T) {
	svc, st, fga, _ := fixture()
	rows := &fakeAttachmentRows{rows: map[string]store.AgentAttachment{}, state: map[string]string{}}
	svc.Store = bindingStore{fakeStore: st, rows: rows}
	svc.Attachments = &fakeObjects{data: map[string][]byte{}}
	svc.AttachmentRows = rows
	svc.AttachmentCopier = &fakeCopier{}

	ws := fga.members["alice"]
	fga.members["key-alice"] = ws
	fga.members["key-alice-2"] = ws
	fga.members["bob"] = ws
	fga.members["key-bob"] = ws
	creators := coretest.KeyCreators{
		"key-alice":   "alice",
		"key-alice-2": "alice",
		"key-bob":     "bob",
	}
	svc.KeyCreators = creators

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	schema := environmentSchema(t, svc)

	aliceCtx := caller("alice")
	keyAlice1 := apiKeyCaller("key-alice")
	keyAlice2 := apiKeyCaller("key-alice-2")
	bobCtx := caller("bob")
	keyBob := apiKeyCaller("key-bob")

	restReq := func(ctx context.Context, method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
		if body != "" {
			req.Header.Set("Content-Type", "text/plain")
			req.ContentLength = int64(len(body))
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	mcpClients := map[context.Context]*mcp.ClientSession{}
	mcpCall := func(ctx context.Context, tool string, args map[string]any) *mcp.CallToolResult {
		t.Helper()
		client := mcpClients[ctx]
		if client == nil {
			client = newMCPClient(t, ctx, svc)
			mcpClients[ctx] = client
		}
		res, err := client.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Fatalf("MCP %s: %v", tool, err)
		}
		return res
	}

	gqlCall := func(ctx context.Context, query string) (map[string]any, string) {
		t.Helper()
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: query})
		if len(res.Errors) > 0 {
			code, _ := res.Errors[0].Extensions["code"].(string)
			return nil, code
		}
		data, _ := res.Data.(map[string]any)
		return data, ""
	}

	uploadMCP := func(ctx context.Context, name, content string) Attachment {
		t.Helper()
		res := mcpCall(ctx, "upload_agent_attachment", map[string]any{
			"ownerId":       ws,
			"name":          name,
			"contentBase64": base64.StdEncoding.EncodeToString([]byte(content)),
		})
		if res.IsError {
			t.Fatalf("MCP upload_agent_attachment(%s): %s", name, toolText(res, 0))
		}
		var out Attachment
		if err := json.Unmarshal([]byte(toolText(res, 0)), &out); err != nil {
			t.Fatalf("decode MCP upload: %v", err)
		}
		return out
	}

	uploadREST := func(ctx context.Context, name, content string) Attachment {
		t.Helper()
		rec := restReq(ctx, http.MethodPost, "/v1/agent-attachments?ownerId="+ws+"&name="+name, content)
		if rec.Code != http.StatusCreated {
			t.Fatalf("REST upload(%s) = %d %s, want 201", name, rec.Code, rec.Body.String())
		}
		var out Attachment
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode REST upload: %v", err)
		}
		return out
	}

	assertCanReadAllSurfaces := func(label string, ctx context.Context, id, wantText string) {
		t.Helper()
		// REST GET metadata
		rec := restReq(ctx, http.MethodGet, "/v1/agent-attachments/"+id, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("%s REST GET = %d %s, want 200", label, rec.Code, rec.Body.String())
		}
		// REST GET content redirect
		rec = restReq(ctx, http.MethodGet, "/v1/agent-attachments/"+id+"/content", "")
		if rec.Code != http.StatusFound || rec.Header().Get("Location") == "" {
			t.Fatalf("%s REST GET /content = %d loc=%q, want 302", label, rec.Code, rec.Header().Get("Location"))
		}
		// MCP get_agent_attachment (inline text)
		res := mcpCall(ctx, "get_agent_attachment", map[string]any{"id": id})
		if res.IsError || toolText(res, 1) != wantText {
			t.Fatalf("%s MCP get_agent_attachment = isErr:%v blocks:%d text:%q, want %q", label, res.IsError, len(res.Content), toolText(res, 1), wantText)
		}
		// GraphQL agentAttachment
		data, code := gqlCall(ctx, fmt.Sprintf(`{ agentAttachment(id: %q) { id name downloadUrl } }`, id))
		if code != "" || data["agentAttachment"] == nil {
			t.Fatalf("%s GraphQL agentAttachment = data:%v code:%q, want non-null", label, data, code)
		}
	}

	assertNotFoundAllSurfaces := func(label string, ctx context.Context, id string) {
		t.Helper()
		// REST GET / content / DELETE
		for _, tc := range []struct{ method, path string }{
			{http.MethodGet, "/v1/agent-attachments/" + id},
			{http.MethodGet, "/v1/agent-attachments/" + id + "/content"},
			{http.MethodDelete, "/v1/agent-attachments/" + id},
		} {
			rec := restReq(ctx, tc.method, tc.path, "")
			if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "AGENT_ATTACHMENT_NOT_FOUND") {
				t.Fatalf("%s REST %s %s = %d %s, want 404 AGENT_ATTACHMENT_NOT_FOUND", label, tc.method, tc.path, rec.Code, rec.Body.String())
			}
		}
		// MCP get / delete
		for _, tool := range []string{"get_agent_attachment", "delete_agent_attachment"} {
			res := mcpCall(ctx, tool, map[string]any{"id": id})
			if !res.IsError || !strings.HasPrefix(toolText(res, 0), "AGENT_ATTACHMENT_NOT_FOUND") {
				t.Fatalf("%s MCP %s = isErr:%v %q, want AGENT_ATTACHMENT_NOT_FOUND", label, tool, res.IsError, toolText(res, 0))
			}
		}
		// GraphQL query / delete
		if _, code := gqlCall(ctx, fmt.Sprintf(`{ agentAttachment(id: %q) { id } }`, id)); code != "AGENT_ATTACHMENT_NOT_FOUND" {
			t.Fatalf("%s GraphQL agentAttachment code = %q, want AGENT_ATTACHMENT_NOT_FOUND", label, code)
		}
		if _, code := gqlCall(ctx, fmt.Sprintf(`mutation { deleteAgentAttachment(id: %q) }`, id)); code != "AGENT_ATTACHMENT_NOT_FOUND" {
			t.Fatalf("%s GraphQL deleteAgentAttachment code = %q, want AGENT_ATTACHMENT_NOT_FOUND", label, code)
		}
	}

	// 1. Direction 1: API key 1 uploads via MCP; human creator & sibling API key 2
	//    can read, inline-read, bind, and delete; another member (human bob and key-bob) gets 404.
	keyAtt1 := uploadMCP(keyAlice1, "notes-a.txt", "hello-from-a")
	if rows.rows[keyAtt1.ID].CreatedBy != "alice" {
		t.Fatalf("key-alice upload CreatedBy = %q, want alice", rows.rows[keyAtt1.ID].CreatedBy)
	}
	assertCanReadAllSurfaces("alice on key-alice upload", aliceCtx, keyAtt1.ID, "hello-from-a")
	assertCanReadAllSurfaces("key-alice-2 on key-alice upload", keyAlice2, keyAtt1.ID, "hello-from-a")
	assertNotFoundAllSurfaces("bob on key-alice upload", bobCtx, keyAtt1.ID)
	assertNotFoundAllSurfaces("key-bob on key-alice upload", keyBob, keyAtt1.ID)

	// Another member cannot bind alice's unbound upload.
	bobIn := createInput()
	bobIn.AttachmentIDs = []string{keyAtt1.ID}
	if _, err := svc.Create(bobCtx, bobIn); codeOf(err) != "AGENT_ATTACHMENT_INVALID" {
		t.Fatalf("Create(bob) with key-alice upload err = %v, want AGENT_ATTACHMENT_INVALID", err)
	}
	if _, err := svc.Create(keyBob, bobIn); codeOf(err) != "AGENT_ATTACHMENT_INVALID" {
		t.Fatalf("Create(key-bob) with key-alice upload err = %v, want AGENT_ATTACHMENT_INVALID", err)
	}

	// Sibling key-alice-2 binds key-alice's upload in Create.
	in1 := createInput()
	in1.AttachmentIDs = []string{keyAtt1.ID}
	s1, err := svc.Create(keyAlice2, in1)
	if err != nil || rows.rows[keyAtt1.ID].SessionID != s1.ID {
		t.Fatalf("Create(key-alice-2) binding key-alice upload = %+v / %v", s1, err)
	}

	// Human alice binds another key-alice upload in Create, then key-alice-2 binds another in Steer.
	keyAtt2 := uploadMCP(keyAlice1, "for-human-create.txt", "bind-by-human")
	st.now = st.now.Add(time.Second)
	in2 := createInput()
	in2.AttachmentIDs = []string{keyAtt2.ID}
	s2, err := svc.Create(aliceCtx, in2)
	if err != nil || rows.rows[keyAtt2.ID].SessionID != s2.ID {
		t.Fatalf("Create(alice) binding key-alice upload = %+v / %v", s2, err)
	}
	r2 := st.rows[s2.ID]
	r2.Phase = PhaseCompleted
	st.rows[s2.ID] = r2
	keyAtt3 := uploadMCP(keyAlice1, "for-sibling-steer.txt", "steer-by-sibling")
	if _, err := svc.Steer(keyAlice2, SteerRequest{SessionID: s2.ID, Prompt: "use sibling file", AttachmentIDs: []string{keyAtt3.ID}}); err != nil || rows.rows[keyAtt3.ID].SessionID != s2.ID {
		t.Fatalf("Steer(key-alice-2) binding key-alice upload err = %v, sessionID = %q", err, rows.rows[keyAtt3.ID].SessionID)
	}

	// Human alice deletes a key-alice upload via REST; sibling key-alice-2 deletes another via MCP.
	keyAttDelHuman := uploadMCP(keyAlice1, "del-by-human.txt", "bye-1")
	if rec := restReq(aliceCtx, http.MethodDelete, "/v1/agent-attachments/"+keyAttDelHuman.ID, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("REST DELETE(alice) on key-alice upload = %d %s, want 204", rec.Code, rec.Body.String())
	}
	assertNotFoundAllSurfaces("after human REST delete", keyAlice1, keyAttDelHuman.ID)

	keyAttDelSibling := uploadMCP(keyAlice1, "del-by-sibling.txt", "bye-2")
	if res := mcpCall(keyAlice2, "delete_agent_attachment", map[string]any{"id": keyAttDelSibling.ID}); res.IsError {
		t.Fatalf("MCP delete(key-alice-2) on key-alice upload = %s", toolText(res, 0))
	}
	assertNotFoundAllSurfaces("after sibling MCP delete", aliceCtx, keyAttDelSibling.ID)

	// 2. Direction 2: Human alice uploads via REST; key-alice and key-alice-2
	//    can read, inline-read, bind, and delete; bob/key-bob get 404.
	humanAtt1 := uploadREST(aliceCtx, "from-human.txt", "hello-from-human")
	assertCanReadAllSurfaces("key-alice on human upload", keyAlice1, humanAtt1.ID, "hello-from-human")
	assertCanReadAllSurfaces("key-alice-2 on human upload", keyAlice2, humanAtt1.ID, "hello-from-human")
	assertNotFoundAllSurfaces("bob on human upload", bobCtx, humanAtt1.ID)
	assertNotFoundAllSurfaces("key-bob on human upload", keyBob, humanAtt1.ID)

	// key-alice binds human upload in Create.
	st.now = st.now.Add(time.Second)
	in3 := createInput()
	in3.AttachmentIDs = []string{humanAtt1.ID}
	s3, err := svc.Create(keyAlice1, in3)
	if err != nil || rows.rows[humanAtt1.ID].SessionID != s3.ID {
		t.Fatalf("Create(key-alice) binding human upload = %+v / %v", s3, err)
	}
	// key-alice-2 binds another human upload in Steer.
	r3 := st.rows[s3.ID]
	r3.Phase = PhaseCompleted
	st.rows[s3.ID] = r3
	humanAtt2 := uploadREST(aliceCtx, "from-human-steer.txt", "steer-from-human")
	if _, err := svc.Steer(keyAlice2, SteerRequest{SessionID: s3.ID, Prompt: "use human file", AttachmentIDs: []string{humanAtt2.ID}}); err != nil || rows.rows[humanAtt2.ID].SessionID != s3.ID {
		t.Fatalf("Steer(key-alice-2) binding human upload err = %v, sessionID = %q", err, rows.rows[humanAtt2.ID].SessionID)
	}
	// key-alice deletes a human upload via MCP; key-alice-2 deletes another via GraphQL.
	humanAttDelKey1 := uploadREST(aliceCtx, "human-del-mcp.txt", "bye-3")
	if res := mcpCall(keyAlice1, "delete_agent_attachment", map[string]any{"id": humanAttDelKey1.ID}); res.IsError {
		t.Fatalf("MCP delete(key-alice) on human upload = %s", toolText(res, 0))
	}
	assertNotFoundAllSurfaces("after key-alice MCP delete", aliceCtx, humanAttDelKey1.ID)

	humanAttDelKey2 := uploadREST(aliceCtx, "human-del-gql.txt", "bye-4")
	if data, code := gqlCall(keyAlice2, fmt.Sprintf(`mutation { deleteAgentAttachment(id: %q) }`, humanAttDelKey2.ID)); code != "" || data["deleteAgentAttachment"] != true {
		t.Fatalf("GraphQL delete(key-alice-2) on human upload = data:%v code:%q", data, code)
	}
	assertNotFoundAllSurfaces("after key-alice-2 GraphQL delete", aliceCtx, humanAttDelKey2.ID)

	// 3. Shared MaxUnboundAttachmentsPerUser quota bucket across human session,
	//    key-alice, and key-alice-2.
	callers := []context.Context{aliceCtx, keyAlice1, keyAlice2}
	uploaded := make([]string, 0, store.MaxUnboundAttachmentsPerUser)
	for i := range store.MaxUnboundAttachmentsPerUser {
		c := callers[i%len(callers)]
		a, err := svc.UploadAttachment(c, UploadAttachmentRequest{
			OwnerID: ws,
			Name:    fmt.Sprintf("quota-%02d.txt", i),
			Size:    1,
			Body:    strings.NewReader("x"),
		})
		if err != nil {
			t.Fatalf("upload %d/%d failed: %v", i+1, store.MaxUnboundAttachmentsPerUser, err)
		}
		uploaded = append(uploaded, a.ID)
	}
	for label, c := range map[string]context.Context{
		"alice":       aliceCtx,
		"key-alice":   keyAlice1,
		"key-alice-2": keyAlice2,
	} {
		if _, err := svc.UploadAttachment(c, UploadAttachmentRequest{
			OwnerID: ws, Name: "over-quota.txt", Size: 1, Body: strings.NewReader("x"),
		}); !errors.Is(err, core.ErrConflict) || codeOf(err) != "AGENT_ATTACHMENT_UNBOUND_QUOTA" {
			t.Fatalf("51st upload as %s err = %v, want 409 AGENT_ATTACHMENT_UNBOUND_QUOTA", label, err)
		}
	}
	// Another workspace member still has an independent quota bucket.
	bobAtt, err := svc.UploadAttachment(keyBob, UploadAttachmentRequest{
		OwnerID: ws, Name: "bob-ok.txt", Size: 1, Body: strings.NewReader("b"),
	})
	if err != nil {
		t.Fatalf("UploadAttachment(key-bob) while alice is at cap: %v", err)
	}
	// Human alice deletes a file originally uploaded by key-alice (index 1);
	// sibling key-alice-2 can now upload one more before hitting the shared cap again.
	if err := svc.DeleteAttachment(aliceCtx, uploaded[1]); err != nil {
		t.Fatalf("DeleteAttachment(alice) on key-alice quota file: %v", err)
	}
	if _, err := svc.UploadAttachment(keyAlice2, UploadAttachmentRequest{
		OwnerID: ws, Name: "reclaimed-slot.txt", Size: 1, Body: strings.NewReader("y"),
	}); err != nil {
		t.Fatalf("UploadAttachment(key-alice-2) after slot freed: %v", err)
	}
	if _, err := svc.UploadAttachment(aliceCtx, UploadAttachmentRequest{
		OwnerID: ws, Name: "over-quota-again.txt", Size: 1, Body: strings.NewReader("z"),
	}); codeOf(err) != "AGENT_ATTACHMENT_UNBOUND_QUOTA" {
		t.Fatalf("UploadAttachment(alice) after refilling cap err = %v, want AGENT_ATTACHMENT_UNBOUND_QUOTA", err)
	}

	// 4. Legacy pre-attribution row (created_by="key-alice") remains readable and
	//    deletable by human alice and sibling key-alice-2, and 404 to bob.
	legacyID := ids.New(ids.AgentAttachment)
	rows.rows[legacyID] = store.AgentAttachment{
		ID: legacyID, WorkspaceID: ws, Direction: store.AgentAttachmentInput,
		Name: "legacy.txt", MediaType: "text/plain", SizeBytes: 6,
		ObjectKey: ws + "/" + legacyID, CreatedBy: "key-alice",
	}
	rows.state[legacyID] = "ready"
	svc.Attachments.(*fakeObjects).data[ws+"/"+legacyID] = []byte("legacy")
	assertCanReadAllSurfaces("alice on legacy key-alice row", aliceCtx, legacyID, "legacy")
	assertCanReadAllSurfaces("key-alice-2 on legacy key-alice row", keyAlice2, legacyID, "legacy")
	assertNotFoundAllSurfaces("bob on legacy key-alice row", bobCtx, legacyID)
	if err := svc.DeleteAttachment(keyAlice2, legacyID); err != nil {
		t.Fatalf("DeleteAttachment(key-alice-2) on legacy key-alice row: %v", err)
	}

	// 5. Key-registry outage fails closed on all unbound attachment read/delete verbs.
	svc.KeyCreators = failingKeyCreators{err: errors.New("hydra down")}
	if _, err := svc.GetAttachment(keyAlice1, uploaded[0]); !errors.Is(err, core.ErrAuthzUnavailable) {
		t.Fatalf("GetAttachment on outage = %v, want ErrAuthzUnavailable", err)
	}
	if _, _, err := svc.AttachmentInline(keyAlice1, uploaded[0]); !errors.Is(err, core.ErrAuthzUnavailable) {
		t.Fatalf("AttachmentInline on outage = %v, want ErrAuthzUnavailable", err)
	}
	if _, err := svc.AttachmentURL(keyAlice1, uploaded[0]); !errors.Is(err, core.ErrAuthzUnavailable) {
		t.Fatalf("AttachmentURL on outage = %v, want ErrAuthzUnavailable", err)
	}
	if err := svc.DeleteAttachment(keyAlice1, uploaded[0]); !errors.Is(err, core.ErrAuthzUnavailable) {
		t.Fatalf("DeleteAttachment on outage = %v, want ErrAuthzUnavailable", err)
	}
	_ = bobAtt
}
