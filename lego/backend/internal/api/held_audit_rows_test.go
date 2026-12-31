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
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/objectstorage"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// refusedAfterAuthorization is w37/m947 t001's inventory: the write verbs whose
// allowed row used to be written when authorization passed, before a guard that
// still refuses the call (a not-found, a failed validation, a conflict, the
// billing or protection gate). Each line names, per surface, the route, root
// field or tool the held-rows sweep below drives the verb to that refusal on,
// with the sweep's own arguments (an empty body, a placeholder id); "" where the
// surface has no such call or the sweep's fixture cannot reach it there. The
// Render event a verb's row carries is internal/audit's renderEvents.
//
// The held buffer makes every one of them safe by construction; this list is
// what TestNoRefusedCallRecordsASuccessRow proves it on. A verb named by the
// absorbed notes that is not here is in heldElsewhere.
var refusedAfterAuthorization = []struct{ verb, rest, graphql, mcp string }{
	{"agentsessions.Archive", "POST /v1/agent-sessions/{id}/archive", "archiveAgentSession", "archive_agent_session"},
	{"agentsessions.AttachTicket", "POST /v1/agent-sessions/{id}/attach-ticket", "attachAgentSession", "attach_agent_session"},
	{"agentsessions.BuildRepoEnvironment", "POST /v1/agent-repo-environments/{owner}/{repo}/builds", "buildAgentRepoEnvironment", "build_agent_repo_environment"},
	{"agentsessions.Cancel", "POST /v1/agent-sessions/{id}/cancel", "cancelAgentSession", "cancel_agent_session"},
	{"agentsessions.Create", "POST /v1/agent-sessions", "createAgentSession", "create_agent_session"},
	{"agentsessions.CreateAgentAutomation", "POST /v1/agent-automations", "createAgentAutomation", "create_agent_automation"},
	{"agentsessions.CreateAgentSkill", "POST /v1/agent-skills", "createAgentSkill", "create_agent_skill"},
	{"agentsessions.Delete", "DELETE /v1/agent-sessions/{id}", "deleteAgentSession", "delete_agent_session"},
	{"agentsessions.DeleteAgentAutomation", "DELETE /v1/agent-automations/{id}", "deleteAgentAutomation", "delete_agent_automation"},
	{"agentsessions.DeleteAgentSecret", "DELETE /v1/agent-secrets/{name}", "deleteAgentSecret", "delete_agent_secret"},
	{"agentsessions.DeleteAgentSkill", "DELETE /v1/agent-skills/{ref}", "deleteAgentSkill", "delete_agent_skill"},
	{"agentsessions.DeleteAttachment", "DELETE /v1/agent-attachments/{id}", "deleteAgentAttachment", "delete_agent_attachment"},
	{"agentsessions.DeleteQueuedMessage", "DELETE /v1/agent-sessions/{id}/queued-messages/{messageId}", "deleteQueuedAgentSessionMessage", "delete_agent_session_queued_message"},
	{"agentsessions.DeleteRepoEnvironment", "DELETE /v1/agent-repo-environments/{owner}/{repo}", "deleteAgentRepoEnvironment", "delete_agent_repo_environment"},
	{"agentsessions.EditQueuedMessage", "PATCH /v1/agent-sessions/{id}/queued-messages/{messageId}", "editQueuedAgentSessionMessage", "edit_agent_session_queued_message"},
	{"agentsessions.Interrupt", "POST /v1/agent-sessions/{id}/interrupt", "interruptAgentSession", "interrupt_agent_session"},
	{"agentsessions.MoveQueuedMessage", "POST /v1/agent-sessions/{id}/queued-messages/{messageId}/move", "moveQueuedAgentSessionMessage", "move_agent_session_queued_message"},
	{"agentsessions.PauseAgentAutomation", "POST /v1/agent-automations/{id}/pause", "pauseAgentAutomation", "pause_agent_automation"},
	{"agentsessions.ReplaceTags", "", "setAgentSessionTags", "set_agent_session_tags"},
	{"agentsessions.Resume", "", "resumeAgentSession", "resume_agent_session"},
	{"agentsessions.ResumeAgentAutomation", "POST /v1/agent-automations/{id}/resume", "resumeAgentAutomation", "resume_agent_automation"},
	{"agentsessions.RunAgentAutomationNow", "POST /v1/agent-automations/{id}/run", "runAgentAutomation", "run_agent_automation"},
	{"agentsessions.SetAgentSecret", "PUT /v1/agent-secrets/{name}", "setAgentSecret", "set_agent_secret"},
	{"agentsessions.SetRepoEnvironment", "PUT /v1/agent-repo-environments/{owner}/{repo}", "setAgentRepoEnvironment", "set_agent_repo_environment"},
	{"agentsessions.Steer", "POST /v1/agent-sessions/{id}/steer", "steerAgentSession", "steer_agent_session"},
	{"agentsessions.TakeOverAgentAutomation", "POST /v1/agent-automations/{id}/take-over", "takeOverAgentAutomation", "take_over_agent_automation"},
	{"agentsessions.Unarchive", "POST /v1/agent-sessions/{id}/unarchive", "unarchiveAgentSession", "unarchive_agent_session"},
	{"agentsessions.UpdateAgentAutomation", "PATCH /v1/agent-automations/{id}", "updateAgentAutomation", "update_agent_automation"},
	{"agentsessions.UpdateAgentSkill", "PATCH /v1/agent-skills/{ref}", "updateAgentSkill", "update_agent_skill"},
	{"agentsessions.UpdateEnvironment", "PATCH /v1/agent-environment", "updateAgentEnvironment", "update_agent_environment"},
	{"agentsessions.UpdateSession", "PATCH /v1/agent-sessions/{id}", "updateAgentSession", "update_agent_session"},
	{"agentsessions.UploadAttachment", "POST /v1/agent-attachments", "", ""},
	{"apikeys.CreateAPIKey", "POST /v1/api-keys", "createApiKey", "create_api_key"},
	{"apikeys.RevokeAPIKey", "DELETE /v1/api-keys/{id}", "revokeApiKey", "revoke_api_key"},
	{"apikeys.UpdateAPIKeyPermissions", "", "updateApiKeyPermissions", "update_api_key_permissions"},
	{"apps.ApproveBlueprint", "POST /v1/blueprints/{id}/approve", "approveBlueprint", ""},
	{"apps.CancelCronRun", "POST /v1/cron-jobs/{id}/runs/{runId}/cancel", "cancelCronJobRun", "cancel_cron_job_run"},
	{"apps.CancelCurrentCronRun", "DELETE /v1/cron-jobs/{id}/runs", "", "cancel_cron_job_run"},
	{"apps.DeployStack", "", "", "deploy"},
	{"apps.DisconnectBlueprint", "DELETE /v1/blueprints/{id}", "disconnectBlueprint", "disconnect_blueprint"},
	{"apps.PlanBlueprint", "POST /v1/blueprints/{id}/syncs", "planBlueprintSync", ""},
	{"apps.SyncBlueprint", "POST /v1/blueprints/{id}/sync", "syncBlueprint", "sync_blueprint"},
	{"apps.TriggerCronRun", "POST /v1/cron-jobs/{id}/runs", "runCronJob", "run_cron_job"},
	{"apps.UpdateBlueprint", "PATCH /v1/blueprints/{id}", "updateBlueprint", ""},
	{"billing.Checkout", "POST /v1/workspaces/{workspaceId}/billing/checkout-session", "createBillingCheckoutSession", "create_billing_checkout_session"},
	{"billing.Portal", "POST /v1/workspaces/{workspaceId}/billing/portal-session", "createBillingPortalSession", "create_billing_portal_session"},
	{"billing.SetBillingInfo", "PUT /v1/workspaces/{workspaceId}/billing/info", "setWorkspaceBillingInfo", "update_billing_info"},
	{"deploys.Cancel", "POST /v1/services/{id}/deploys/{deployId}/cancel", "cancelDeploy", "cancel_deploy"},
	{"deploys.Rollback", "POST /v1/services/{id}/rollback", "rollbackService", "rollback_deploy"},
	{"deploys.Trigger", "POST /v1/services/{id}/deploys", "", "trigger_deploy"},
	{"deploys.TriggerBuild", "POST /v1/build-sources/{buildSourceId}/builds", "triggerBuild", "trigger_build_source_build"},
	{"deploys.TriggerManual", "", "triggerDeploy", ""},
	{"github.Disconnect", "", "disconnectGit", ""},
	{"github.SelectClaim", "", "selectGitClaim", ""},
	{"github.StartClaim", "POST /v1/git/claim", "claimGit", ""},
	{"github.StartConnect", "POST /v1/git/connect", "connectGit", ""},
	{"keyvalue.DeleteKeyValue", "DELETE /v1/key-value/{id}", "deleteKeyValue", ""},
	{"keyvalue.EnableInternalAuth", "POST /v1/key-value/{id}/internal-auth", "enableKeyValueInternalAuth", "enable_keyvalue_internal_auth"},
	{"members.ResendInvite", "POST /v1/workspaces/{workspaceId}/invites/{inviteId}/resend", "resendWorkspaceInvite", "resend_workspace_invite"},
	{"members.RevokeInvite", "DELETE /v1/workspaces/{workspaceId}/invites/{inviteId}", "revokeWorkspaceInvite", "revoke_workspace_invite"},
	{"members.RevokeOrganizationInvite", "", "revokeOrganizationInvite", "revoke_organization_invite"},
	{"notifications.UpdateOwnerSettings", "PATCH /v1/notification-settings/owners/{ownerId}", "updateOwnerNotificationSettings", "update_owner_notification_settings"},
	{"objectstorage.DeleteObject", "DELETE /v1/objects/{ownerId}/{region}/{key...}", "", ""},
	{"objectstorage.PutObject", "PUT /v1/objects/{ownerId}/{region}/{key...}", "", ""},
	{"objectstorage.SetBucketPublic", "", "setObjectBucketPublic", ""},
	{"registrycreds.Create", "POST /v1/registrycredentials", "createRegistryCredential", "create_registry_credential"},
	{"registrycreds.Delete", "DELETE /v1/registrycredentials/{id}", "deleteRegistryCredential", "delete_registry_credential"},
	{"registrycreds.Update", "PATCH /v1/registrycredentials/{id}", "updateRegistryCredential", "update_registry_credential"},
	{"registrycreds.UpdateRegistryCredentialOnServices", "", "updateRegistryCredentialOnServices", ""},
	{"router.Create", "", "createRouterKey", ""},
	{"router.Delete", "", "deleteRouterKey", ""},
	{"router.Update", "", "updateRouterKey", ""},
	{"sshkeys.Create", "POST /v1/ssh-keys", "createSSHKey", "add_ssh_key"},
	{"sshkeys.Delete", "DELETE /v1/ssh-keys/{id}", "deleteSSHKey", "delete_ssh_key"},
	{"webhooks.Delete", "DELETE /v1/webhooks/{id}", "deleteWebhookEndpoint", "delete_webhook_endpoint"},
	{"webhooks.Resend", "POST /v1/webhooks/{id}/events/{attemptId}/resend", "resendWebhookDelivery", "resend_webhook_delivery"},
	{"webhooks.SetEnabled", "", "setWebhookEndpointEnabled", ""},
	{"webhooks.Update", "PATCH /v1/webhooks/{id}", "updateWebhookEndpoint", "update_webhook_endpoint"},
	{"workspaces.CancelWorkspaceCreation", "", "cancelWorkspaceCreation", ""},
	{"workspaces.ChangePlan", "", "changeWorkspacePlan", ""},
	{"workspaces.Delete", "", "deleteWorkspace", ""},
	{"workspaces.FinalizeWorkspaceCreation", "", "finalizeWorkspaceCreation", ""},
	{"workspaces.PrepareWorkspaceCreation", "", "prepareWorkspaceCreation", ""},
	{"workspaces.Rename", "", "renameWorkspace", ""},
	{"workspaces.SetBillingEmail", "PUT /v1/workspaces/{workspaceId}/billing/email", "setWorkspaceBillingEmail", "update_billing_email"},
	{"workspaces.SetPipelineSpendLimit", "", "setPipelineSpendLimit", ""},
}

// heldElsewhere is every other verb the absorbed notes name, with the commit
// that made it record its row only once its write landed before w37/m947
// ("deferred inline by …"), or the test that proves its refusal records no
// success row where this sweep's fixture cannot reach it.
var heldElsewhere = map[string]string{
	"billing.RemovePaymentMethod":           "deferred inline: AuditPaymentMethodRemoval records it once the card is detached",
	"postgres.Failover":                     "deferred inline by 64a85fcee8 (w36/m843)",
	"postgres.Suspend":                      "deferred inline by 64a85fcee8 (w36/m843)",
	"postgres.Resume":                       "deferred inline by 64a85fcee8 (w36/m843)",
	"keyvalue.Suspend":                      "deferred inline (w22/149), as postgres.Suspend is",
	"keyvalue.Resume":                       "deferred inline (w22/149), as postgres.Resume is",
	"postgres.Recover":                      "deferred inline by 64a85fcee8 (w36/m843)",
	"postgres.DeletePostgres":               "deferred inline by 64a85fcee8 (w36/m843)",
	"workspaces.SetOverlappingDeployPolicy": "deferred inline by 4ab89f2697 (w33/m754)",
	"projects.Rename":                       "deferred inline by 06153aaa61 (w2/m813)",
	"envgroups.RenameEnvGroup":              "deferred inline by 06153aaa61 (w2/m813)",
	"envgroups.SetGroupEnvironment":         "deferred inline by 06153aaa61 (w2/m813)",
	"environments.Rename":                   "deferred inline by 64bc61581c (w6/m815)",
	"environments.SetServices":              "deferred inline by 8327543f29 (w2/m810)",
	"environments.SetDatabases":             "deferred inline by 8327543f29 (w2/m810)",
	"environments.SetKeyValues":             "deferred inline by 8327543f29 (w2/m810)",
	"environments.SetEnvGroups":             "deferred inline by 8327543f29 (w2/m810)",
	"apps.SetCronJob":                       "deferred inline (w34-routine/134)",
	"apps.SetHealthCheckPath":               "deferred inline (w34-routine/134)",
	"workspaces.UpdateMember":               "TestMemberMutationsRecordOnlyTheMembersRow (internal/workspaces): members.ChangeRole records the one row",
	"workspaces.RemoveMember":               "TestMemberMutationsRecordOnlyTheMembersRow (internal/workspaces): members.Remove records the one row",
	"workspaces.ResumeWorkspaceCreation":    "a read since w37/m947 (core's readVerbs)",
	"objectstorage.CopyObject":              "TestAnS3WriteRefusedAfterAuthorizationRecordsNoRow (internal/s3gw), for the S3 gateway's writes",
	"deploys.Rebuild":                       "held by the adapters; this fixture serves no deploy to rebuild",
	"sandbox.CreateGroup":                   "held by the adapters; this fixture builds no sandbox service",
	"sandbox.SetGroupEnvironment":           "held by the adapters; this fixture builds no sandbox service",
	"sandbox.Create":                        "deferred inline (w2/138): recorded once the create answers, naming the sandbox",
	"sandbox.CreateSnapshot":                "held by the adapters; this fixture builds no sandbox service",
	"sandbox.StopExecution":                 "held by the adapters; this fixture builds no sandbox service",
	"avatars.PresignedUpload":               "deferred inline: the URL changes nothing, and the upload records avatars.UploadAvatar",
	"avatars.DeleteAvatar":                  "held by the adapters; this fixture builds no avatar store",
	"objectstorage.CreateAccessKey":         "held by the adapters; this fixture builds no access-key store",
	"objectstorage.RevokeAccessKey":         "held by the adapters; this fixture builds no access-key store",
}

// sweptCall is one call a held-rows sweep made: where, whether the surface
// answered a refusal, and the verbs of the allowed rows it left.
type sweptCall struct {
	surface, route string
	refused        bool
	allowed        []string
}

func allowedVerbs(events []core.AuditEvent) []string {
	var out []string
	for _, ev := range events {
		if ev.Outcome == core.AuditAllowed {
			out = append(out, ev.Verb)
		}
	}
	return out
}

var sweepIdentity = core.Identity{Subject: "user-held", Method: core.MethodSession, Human: true}

// sweepREST drives every route registered on mux through h as an allowed
// caller, with an empty body for a write: against the fixture's empty stores
// nearly every write is refused after it was authorized.
func sweepREST(h http.Handler, mux *http.ServeMux, ws string, sink *lockedAuditSink) []sweptCall {
	var out []sweptCall
	for _, pattern := range serveMuxPatterns(mux) {
		method, path := splitPattern(pattern)
		target := fillWildcards(path, ws)
		if strings.Contains(path, "{region}") {
			target = strings.Replace(path, "{region}", string(objectstorage.Oregon), 1)
			target = fillWildcards(strings.Replace(target, "{ownerId}", ws, 1), "k")
		}
		body := ""
		if method == http.MethodPost || method == http.MethodPut || method == http.MethodPatch {
			body = "{}"
		}
		rec := httptest.NewRecorder()
		func() {
			defer func() {
				if recover() != nil {
					rec.Code = http.StatusInternalServerError
				}
			}()
			ctx := core.WithIdentity(context.Background(), sweepIdentity)
			req := httptest.NewRequest(method, target, strings.NewReader(body)).WithContext(ctx)
			req.Header.Set("Content-Type", "application/json")
			h.ServeHTTP(rec, req)
		}()
		out = append(out, sweptCall{"rest", pattern, rec.Code >= http.StatusBadRequest, allowedVerbs(sink.take())})
	}
	return out
}

// sweepGraphQL calls every root Query and Mutation field of schema as an
// allowed caller, with its required arguments set to a value of their type.
func sweepGraphQL(schema graphql.Schema, sink *lockedAuditSink) []sweptCall {
	var out []sweptCall
	ctx := core.WithIdentity(context.Background(), sweepIdentity)
	for _, root := range []struct {
		op     string
		fields graphql.FieldDefinitionMap
	}{{"query", schema.QueryType().Fields()}, {"mutation", schema.MutationType().Fields()}} {
		for _, name := range slices.Sorted(maps.Keys(root.fields)) {
			refused := true
			func() {
				defer func() { _ = recover() }()
				res := graphql.Do(graphql.Params{Schema: schema, RequestString: gqlOperation(root.op, name, root.fields[name]), Context: ctx})
				refused = len(res.Errors) > 0
			}()
			out = append(out, sweptCall{"graphql", name, refused, allowedVerbs(sink.take())})
		}
	}
	return out
}

// sweepMCP calls every tool session lists with its required arguments, then
// with each optional one added, as an allowed caller.
func sweepMCP(t *testing.T, session *mcp.ClientSession, sink *lockedAuditSink) []sweptCall {
	t.Helper()
	listed, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var out []sweptCall
	for _, tool := range listed.Tools {
		encoded, _ := json.Marshal(tool.InputSchema)
		var schema map[string]any
		_ = json.Unmarshal(encoded, &schema)
		for _, args := range toolArgVariants(schema) {
			refused := true
			func() {
				defer func() { _ = recover() }()
				res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: tool.Name, Arguments: args})
				refused = err != nil || res == nil || res.IsError
			}()
			out = append(out, sweptCall{"mcp", tool.Name, refused, allowedVerbs(sink.take())})
		}
	}
	return out
}

// unheldMCPSession serves the features' tools with none of the MCP server's
// middleware: the sweep's control, where nothing holds a row.
func unheldMCPSession(t *testing.T, srv *Server) *mcp.ClientSession {
	t.Helper()
	raw := mcp.NewServer(&mcp.Implementation{Name: "held-control", Version: "0"}, nil)
	for _, f := range srv.features() {
		if r, ok := f.(mcpRegistrar); ok {
			r.RegisterMCP(raw)
		}
	}
	ctx := core.WithIdentity(context.Background(), sweepIdentity)
	a, b := mcp.NewInMemoryTransports()
	if _, err := raw.Connect(ctx, a, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "held", Version: "0"}, nil).Connect(ctx, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// leaks indexes the calls that were refused and still left an allowed row:
// verb -> surface -> the routes it leaked on.
func leaks(calls []sweptCall) map[string]map[string][]string {
	out := map[string]map[string][]string{}
	for _, c := range calls {
		if !c.refused {
			continue
		}
		for _, verb := range c.allowed {
			if out[verb] == nil {
				out[verb] = map[string][]string{}
			}
			out[verb][c.surface] = append(out[verb][c.surface], c.route)
		}
	}
	return out
}

// TestNoRefusedCallRecordsASuccessRow is w37/m947's guard. It drives every REST
// route, every GraphQL root field and every MCP tool as an allowed caller over
// a fixture whose stores are empty, so nearly every write is refused after it
// was authorized, twice: through the adapters production serves (REST under
// withHeldAuditRows, the schema newSchema builds, the MCP server MCPServer
// builds), where a refused call must leave no allowed row, and through the
// same routes, fields and tools with no buffer, the control, where the
// inventory's verbs must still leak. The control is what keeps the guard from
// passing vacuously: each inventoried verb has to have been driven to a
// refusal after authorization on each surface listed.
func TestNoRefusedCallRecordsASuccessRow(t *testing.T) {
	svc, ws := newObjectService(t)
	sink := &lockedAuditSink{}
	base := &core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default", Authz: &fakeChecker{allow: true}, Audit: sink}
	srv := NewServer(base, Deps{ObjectStorage: svc, BaseDomain: objectsTestBaseDomain})
	srv.HydraAdminURL = fakeHydraURL(t)
	restMux := srv.restHandler()
	control, err := srv.composeSchema()
	if err != nil {
		t.Fatal(err)
	}
	served, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}

	var held, unheld []sweptCall
	held = append(held, sweepREST(withHeldAuditRows(restMux), restMux, ws, sink)...)
	unheld = append(unheld, sweepREST(restMux, restMux, ws, sink)...)
	held = append(held, sweepGraphQL(served, sink)...)
	unheld = append(unheld, sweepGraphQL(control, sink)...)
	held = append(held, sweepMCP(t, mcpSessionIdentity(t, srv, sweepIdentity), sink)...)
	unheld = append(unheld, sweepMCP(t, unheldMCPSession(t, srv), sink)...)

	for verb, surfaces := range leaks(held) {
		for surface, routes := range surfaces {
			t.Errorf("%s %v was refused and recorded an allowed %s row: the call ran outside a held-rows buffer", surface, routes, verb)
		}
	}

	leaked := leaks(unheld)
	if len(leaked) < 80 {
		t.Fatalf("the control leaked only %d verbs: the sweep no longer reaches the writes it guards", len(leaked))
	}
	for _, row := range refusedAfterAuthorization {
		for surface, route := range map[string]string{"rest": row.rest, "graphql": row.graphql, "mcp": row.mcp} {
			if route == "" {
				continue
			}
			if !slices.Contains(leaked[row.verb][surface], route) {
				t.Errorf("inventory: %s %s no longer drives %s to a refusal after authorization (control leaked it on %v); update the line",
					surface, route, row.verb, leaked[row.verb])
			}
		}
	}
	listed := map[string]bool{}
	for _, row := range refusedAfterAuthorization {
		listed[row.verb] = true
		if heldElsewhere[row.verb] != "" {
			t.Errorf("%s is in both the inventory and heldElsewhere", row.verb)
		}
	}
	for verb, why := range heldElsewhere {
		if strings.HasPrefix(why, "deferred inline") && len(leaked[verb]) > 0 {
			t.Errorf("heldElsewhere says %s is %s, but the control leaked it on %v", verb, why, leaked[verb])
		}
	}
	var unlisted []string
	for verb := range leaked {
		if !listed[verb] && heldElsewhere[verb] == "" {
			unlisted = append(unlisted, verb)
		}
	}
	sort.Strings(unlisted)
	// A verb beyond the inventory is held all the same (the first loop); the
	// log names it for the inventory's next update.
	t.Logf("%d calls held; the control leaked %d verbs, %d of them beyond the inventory: %v", len(held), len(leaked), len(unlisted), unlisted)
}

// switchChecker is an OpenFGA whose answers a test changes between calls, and
// which keeps the relations it was asked for.
type switchChecker struct {
	mu sync.Mutex
	core.Checker
	asked []string
}

func (s *switchChecker) set(c core.Checker) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Checker = c
}

func (s *switchChecker) Check(ctx context.Context, subject, relation, object string) (bool, error) {
	s.mu.Lock()
	c := s.Checker
	s.asked = append(s.asked, relation)
	s.mu.Unlock()
	return c.Check(ctx, subject, relation, object)
}

// takeAsked is the relations asked for since it was last called.
func (s *switchChecker) takeAsked() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	asked := distinct(s.asked)
	s.asked = nil
	return asked
}

// heldRowsFixture is the full API (Handler) over workspace tea-a, holding a
// cron job that has served a release, a Key Value in protected environment
// env-1, and a webhook endpoint: definition of done 1 and 2's three calls.
type heldRowsFixture struct {
	handler http.Handler
	srv     *Server
	sink    *lockedAuditSink
	authz   *switchChecker
	kv      *appv1alpha1.KeyValue
	webhook string
}

func newHeldRowsFixture(t *testing.T) *heldRowsFixture {
	t.Helper()
	cron := ownedApp("nightly", "tea-a")
	cron.Spec = appv1alpha1.AppSpec{Type: appv1alpha1.TypeCronJob, Image: "busybox", Schedule: "*/5 * * * *"}
	cron.Status.ActiveRevision, cron.Status.Image = "rev-1", "busybox"
	kv := ownedKV(ids.New(ids.KeyValue), "tea-a")
	kv.Labels[core.LabelEnvironment] = "env-1"
	kv.Status = appv1alpha1.KeyValueStatus{Phase: appv1alpha1.KVPhaseReady, SecretName: kv.Name}
	webhooks := newConformWebhookStore()
	endpoint, err := webhooks.CreateWebhookEndpoint(context.Background(), "tea-a", "deploys", "https://example.com/hook", "whsec", []string{"deploy_ended"}, true, "client-1", store.MaxWebhookEndpointsPerWorkspace)
	if err != nil {
		t.Fatal(err)
	}
	sink := &lockedAuditSink{}
	authz := &switchChecker{Checker: &fakeChecker{allow: true}}
	base := &core.Base{
		Client: fakeClient(cron, kv), Namespace: "default", Audit: sink, Authz: authz,
		Workspace: fakeWorkspace{"identity-1": "tea-a"},
	}
	srv := NewServer(base, Deps{Store: protectedLifecycleStore{status: core.ProtectedStatusProtected}, WebhookStore: webhooks})
	srv.HydraAdminURL, srv.KratosURL = fakeHydraURL(t), fakeKratos(t).URL
	return &heldRowsFixture{handler: buildHandler(t, srv), srv: srv, sink: sink, authz: authz, kv: kv, webhook: endpoint.ID}
}

// serve sends one request as fakeKratos's signed-in identity-1.
func (f *heldRowsFixture) serve(method, path, body string, header map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Session-Token", "live-session")
	for k, v := range header {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	return rec
}

// call makes one call on surface and reports whether it was refused.
func (f *heldRowsFixture) call(t *testing.T, surface, method, path, body string) bool {
	t.Helper()
	switch surface {
	case "rest":
		return f.serve(method, path, body, nil).Code >= http.StatusBadRequest
	case "graphql":
		query, _ := json.Marshal(map[string]string{"query": body})
		var out struct{ Errors []any }
		rec := f.serve(http.MethodPost, "/graphql", string(query), nil)
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("graphql %s: %v %s", body, err, rec.Body)
		}
		return len(out.Errors) > 0
	}
	rec := f.serve(http.MethodPost, "/mcp", fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, path, body),
		map[string]string{"Accept": "application/json, text/event-stream", "Mcp-Protocol-Version": "2025-06-18", mcpSessionHeader: newMCPSessionID()})
	var res struct {
		Result *mcp.CallToolResult `json:"result"`
		Error  any                 `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatalf("mcp %s: %v %s", path, err, rec.Body)
	}
	return res.Error != nil || res.Result == nil || res.Result.IsError
}

// rows is what the sink received since the last read, as "<outcome> <verb>".
func (f *heldRowsFixture) rows() []string {
	var out []string
	for _, ev := range f.sink.take() {
		out = append(out, string(ev.Outcome)+" "+ev.Verb)
	}
	return out
}

// TestRefusedWritesLeaveNoSuccessRowOnEverySurface is w37/m947's definition of
// done 1 and 2 through the full API: a cron run on a service that does not
// exist, a Key Value delete (suspend over MCP, which has no delete) by a
// non-Admin Developer in a protected environment, and a webhook update that
// fails validation each leave no `success` row on REST, GraphQL and MCP; a
// denied caller's call still leaves its `error` row; and each call, made
// valid, leaves exactly one `success` row.
func TestRefusedWritesLeaveNoSuccessRowOnEverySurface(t *testing.T) {
	f := newHeldRowsFixture(t)
	const missing = "srv-d0000000000000000000"
	type call struct{ surface, method, path, body string }
	refused := []struct {
		name  string
		authz core.Checker
		calls []call
	}{
		{"a cron run on a service that does not exist", &fakeChecker{allow: true}, []call{
			{"rest", http.MethodPost, "/v1/cron-jobs/" + missing + "/runs", ""},
			{"graphql", "", "", fmt.Sprintf(`mutation { runCronJob(id: %q) { id } }`, missing)},
			{"mcp", "", "run_cron_job", fmt.Sprintf(`{"serviceId": %q}`, missing)},
		}},
		{"a Developer's delete or suspend in a protected environment", developerChecker{}, []call{
			{"rest", http.MethodDelete, "/v1/key-value/" + f.kv.Name, ""},
			{"graphql", "", "", fmt.Sprintf(`mutation { deleteKeyValue(id: %q) }`, f.kv.Name)},
			{"mcp", "", "suspend_keyvalue", fmt.Sprintf(`{"keyValueId": %q}`, f.kv.Name)},
		}},
		{"a webhook update that fails validation", &fakeChecker{allow: true}, []call{
			{"rest", http.MethodPatch, "/v1/webhooks/" + f.webhook, `{"name": "   "}`},
			{"graphql", "", "", fmt.Sprintf(`mutation { updateWebhookEndpoint(id: %q, name: "   ") { id } }`, f.webhook)},
			{"mcp", "", "update_webhook_endpoint", fmt.Sprintf(`{"id": %q, "name": "   "}`, f.webhook)},
		}},
	}
	for _, tc := range refused {
		f.authz.set(tc.authz)
		for _, c := range tc.calls {
			if !f.call(t, c.surface, c.method, c.path, c.body) {
				t.Errorf("%s over %s was not refused", tc.name, c.surface)
			}
			for _, row := range f.rows() {
				if strings.HasPrefix(row, string(core.AuditAllowed)) {
					t.Errorf("%s over %s recorded %q", tc.name, c.surface, row)
				}
			}
		}
	}

	t.Run("a denied caller's call still records its error row", func(t *testing.T) {
		f.authz.set(&fakeChecker{allow: false})
		for _, c := range refused[0].calls {
			f.call(t, c.surface, c.method, c.path, c.body)
			if got := f.rows(); !slices.Contains(got, "denied apps.TriggerCronRun") {
				t.Errorf("denied cron run over %s recorded %v, want its denied row", c.surface, got)
			}
		}
	})

	t.Run("each call made valid records exactly one success row", func(t *testing.T) {
		f.authz.set(&fakeChecker{allow: true})
		for _, c := range []struct {
			call
			verb string
		}{
			{call{"rest", http.MethodPost, "/v1/cron-jobs/nightly/runs", ""}, "apps.TriggerCronRun"},
			{call{"graphql", "", "", `mutation { runCronJob(id: "nightly") { id } }`}, "apps.TriggerCronRun"},
			{call{"mcp", "", "run_cron_job", `{"serviceId": "nightly", "cancelActiveRun": true}`}, "apps.TriggerCronRun"},
			{call{"rest", http.MethodPatch, "/v1/webhooks/" + f.webhook, `{"name": "deploys-rest"}`}, "webhooks.Update"},
			{call{"graphql", "", "", fmt.Sprintf(`mutation { updateWebhookEndpoint(id: %q, name: "deploys-graphql") { id } }`, f.webhook)}, "webhooks.Update"},
			{call{"mcp", "", "update_webhook_endpoint", fmt.Sprintf(`{"id": %q, "name": "deploys-mcp"}`, f.webhook)}, "webhooks.Update"},
			{call{"graphql", "", "", fmt.Sprintf(`mutation { deleteKeyValue(id: %q, confirm: %q) }`, f.kv.Name, "sudo delete key value "+f.kv.Name)}, "keyvalue.DeleteKeyValue"},
		} {
			if f.call(t, c.surface, c.method, c.path, c.body) {
				t.Errorf("%s %s%s was refused", c.surface, c.path, c.body)
			}
			if got := f.rows(); !slices.Equal(got, []string{"allowed " + c.verb}) {
				t.Errorf("%s %s%s recorded %v, want exactly one allowed %s row", c.surface, c.path, c.body, got, c.verb)
			}
		}
	})
}

// TestAGraphQLDocumentSettlesEachMutationOnItsOwn: one document with a refused
// and a successful mutation leaves the successful one's row alone (GraphQL
// answers 200 either way, so the request's status cannot decide).
func TestAGraphQLDocumentSettlesEachMutationOnItsOwn(t *testing.T) {
	f := newHeldRowsFixture(t)
	if !f.call(t, "graphql", "", "", `mutation { a: runCronJob(id: "srv-d0000000000000000000") { id } b: runCronJob(id: "nightly") { id } }`) {
		t.Fatal("the document answered no error: its first mutation should be refused")
	}
	if got := f.rows(); !slices.Equal(got, []string{"allowed apps.TriggerCronRun"}) {
		t.Fatalf("rows = %v, want the second mutation's one allowed row", got)
	}
}

// heldVerbBase authorizes verb "held.Write" for any caller and records into sink.
func heldVerbBase(sink *lockedAuditSink) *core.Base {
	return &core.Base{Client: fakeClient(), Namespace: "default", Authz: &fakeChecker{allow: true}, Audit: sink}
}

func authorizeHeldWrite(ctx context.Context, b *core.Base) {
	if err := b.AuthorizeAs(ctx, "held.Write", core.RelCanOperate); err != nil {
		panic(err)
	}
}

// TestMCPSettlesACallOnItsResult: a tool call's rows are written when it
// succeeded and dropped when it returned an error or a result marked isError
// with no Go error at all.
func TestMCPSettlesACallOnItsResult(t *testing.T) {
	sink := &lockedAuditSink{}
	b := heldVerbBase(sink)
	ctx := core.WithIdentity(context.Background(), sweepIdentity)
	for _, tc := range []struct {
		name string
		res  mcp.Result
		err  error
		want int
	}{
		{"a result", &mcp.CallToolResult{}, nil, 1},
		{"an isError result", &mcp.CallToolResult{IsError: true}, nil, 0},
		{"an error", nil, core.ErrNotFound, 0},
	} {
		handler := mcpHeldAuditRows(func(ctx context.Context, _ string, _ mcp.Request) (mcp.Result, error) {
			authorizeHeldWrite(ctx, b)
			return tc.res, tc.err
		})
		_, _ = handler(ctx, "tools/call", &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{Name: "held"}})
		if got := sink.take(); len(got) != tc.want {
			t.Errorf("%s: recorded %d rows, want %d", tc.name, len(got), tc.want)
		}
	}
}

// TestHTTPSettlesARequestOnItsStatus: a REST request's rows are written once
// its status says the write landed and dropped on a refusal or a panic; a
// stream keeps the row it earned when it started, and a row authorized after
// the answer is written at once.
func TestHTTPSettlesARequestOnItsStatus(t *testing.T) {
	sink := &lockedAuditSink{}
	b := heldVerbBase(sink)
	serve := func(h http.HandlerFunc) {
		defer func() { _ = recover() }()
		req := httptest.NewRequest(http.MethodPost, "/v1/held", nil)
		req = req.WithContext(core.WithIdentity(req.Context(), sweepIdentity))
		withHeldAuditRows(h).ServeHTTP(httptest.NewRecorder(), req)
	}
	for _, tc := range []struct {
		name string
		h    http.HandlerFunc
		want int
	}{
		{"201", func(w http.ResponseWriter, r *http.Request) {
			authorizeHeldWrite(r.Context(), b)
			w.WriteHeader(http.StatusCreated)
		}, 1},
		{"an implicit 200", func(_ http.ResponseWriter, r *http.Request) { authorizeHeldWrite(r.Context(), b) }, 1},
		{"404", func(w http.ResponseWriter, r *http.Request) {
			authorizeHeldWrite(r.Context(), b)
			w.WriteHeader(http.StatusNotFound)
		}, 0},
		{"100 Continue then 409", func(w http.ResponseWriter, r *http.Request) {
			authorizeHeldWrite(r.Context(), b)
			w.WriteHeader(http.StatusContinue)
			w.WriteHeader(http.StatusConflict)
		}, 0},
		{"a panic", func(_ http.ResponseWriter, r *http.Request) { authorizeHeldWrite(r.Context(), b); panic("handler") }, 0},
		{"a stream", func(w http.ResponseWriter, r *http.Request) {
			authorizeHeldWrite(r.Context(), b)
			w.(http.Flusher).Flush()
			if got := len(sink.take()); got != 1 {
				t.Errorf("a stream's row waited past its first flush (%d rows)", got)
			}
			authorizeHeldWrite(r.Context(), b) // after the answer: written at once
		}, 1},
	} {
		serve(tc.h)
		if got := sink.take(); len(got) != tc.want {
			t.Errorf("%s: recorded %d rows, want %d", tc.name, len(got), tc.want)
		}
	}
}
