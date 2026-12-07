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
	"encoding/json"
	"errors"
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
	if _, err := svc.List(keyAlice, ListRequest{OwnerID: ws, Mine: true}); !errors.Is(err, core.ErrAuthzUnavailable) {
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
	outcome, _, _, err := svc.decideAutomationRun(context.Background(), AuditVerbFireAgentAutomation, store.ClaimedRun{
		Automation: store.AgentAutomation{ID: autoID, WorkspaceID: ws, Name: "legacy", Enabled: true, CreatedBy: "key-stale", Template: tplBytes},
		Run:        store.AgentAutomationRun{AutomationID: autoID, FireAt: automationTestNow},
	})
	if err != nil || outcome != store.AutomationRunDenied {
		t.Fatalf("decideAutomationRun(key-stale with demoted creator) = (%q, %v), want (%q, nil)", outcome, err, store.AutomationRunDenied)
	}

	// 2. SpawnChild: legacy parent session with CreatedBy="key-stale" must be denied via keyCeiling.
	cfgBytes, _ := json.Marshal(AgentConfig{Agent: "codex", Model: "gpt-5", Task: "parent"})
	parentID := ids.New(ids.AgentSession)
	st.rows[parentID] = store.AgentSession{
		ID: parentID, WorkspaceID: ws, Repo: "bex-co/example", Branch: "bex-agent/parent",
		AgentConfig: cfgBytes, Phase: PhaseRunning, SandboxID: "sbx-" + parentID, CreatedBy: "key-stale",
	}
	fga.parents[parentID] = ws
	if _, err := svc.SpawnChild(context.Background(), parentID, SpawnRequest{Task: "child"}); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("SpawnChild(key-stale with demoted creator) err = %v, want ErrForbidden", err)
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
	if _, _, _, err := svc.decideAutomationRun(context.Background(), AuditVerbFireAgentAutomation, store.ClaimedRun{
		Automation: store.AgentAutomation{ID: autoID, WorkspaceID: ws, Name: "legacy", Enabled: true, CreatedBy: "key-stale", Template: tplBytes},
		Run:        store.AgentAutomationRun{AutomationID: autoID, FireAt: automationTestNow},
	}); !errors.Is(err, core.ErrAuthzUnavailable) {
		t.Fatalf("decideAutomationRun on outage err = %v, want ErrAuthzUnavailable", err)
	}
	if _, err := svc.SpawnChild(context.Background(), parentID, SpawnRequest{Task: "child"}); !errors.Is(err, core.ErrAuthzUnavailable) {
		t.Fatalf("SpawnChild on outage err = %v, want ErrAuthzUnavailable", err)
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
