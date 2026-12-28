package agentsessions

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/agentsessionticket"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/mcputil"
)

// CloudAgentsTools is the `cloud-agents` toolset (ADR094 D2): the task-shaped
// subset an orchestrator or CI bot needs to delegate coding work, served alone
// at /mcp/cloud-agents. Environment, archive and ticket tools stay on /mcp only.

var CloudAgentsTools = []string{
	"get_agent_session_capabilities",
	"create_agent_session",
	"wait_agent_sessions",
	"get_agent_session",
	"list_agent_sessions",
	"send_agent_session_message",
	"list_agent_session_queued_messages",
	"edit_agent_session_queued_message",
	"delete_agent_session_queued_message",
	"move_agent_session_queued_message",
	"interrupt_agent_session",
	"get_agent_session_transcript",
	"get_agent_session_tool_output",
	"cancel_agent_session",
	"set_agent_session_tags",
	"upload_agent_attachment",
	"get_agent_attachment",
	"list_agent_session_attachments",
	"delete_agent_attachment",
	"list_agent_secrets",
	"set_agent_secret",
	"delete_agent_secret",
	"list_agent_skills",
	"get_agent_skill",
	"create_agent_skill",
	"update_agent_skill",
	"delete_agent_skill",
	"list_agent_skill_versions",
	"get_agent_skill_version",
	"list_agent_automations",
	"get_agent_automation",
	"create_agent_automation",
	"update_agent_automation",
	"delete_agent_automation",
	"pause_agent_automation",
	"resume_agent_automation",
	"run_agent_automation",
	"take_over_agent_automation",
	"list_agent_automation_runs",
}

// CloudAgentsAdminTools are the CloudAgentsTools whose verb needs can_manage.
// /mcp/cloud-agents serves them, but bex.cloud_agents does not cover them: an
// OAuth token calls them with bex.write (ADR094 D9, ADR099 D3).
var CloudAgentsAdminTools = []string{
	"set_agent_secret",
	"delete_agent_secret",
	"create_agent_skill",
	"update_agent_skill",
	"delete_agent_skill",
	"take_over_agent_automation",
}

type listArgs struct {
	OwnerID string `json:"ownerId,omitempty"`
	// ADR065 D3 filters + keyset pagination (cursor = the prior page's last
	// session id; a shorter/empty page signals the end).
	Archived        string   `json:"archived,omitempty" jsonschema:"false (the default) for sessions that are not archived, true for archived ones, all for both"`
	Phases          []string `json:"phases,omitempty" jsonschema:"only sessions in these lifecycle phases: creating, running, resuming, redispatching, completed, failed, canceling, canceled"`
	States          []string `json:"states,omitempty" jsonschema:"only sessions in these states: working, succeeded, failed, canceled"`
	Tag             string   `json:"tag,omitempty" jsonschema:"only sessions with this tag"`
	Repo            string   `json:"repo,omitempty" jsonschema:"only sessions on this repository, as a session's repo reads: owner/name in lower case"`
	AutomationID    string   `json:"automationId,omitempty" jsonschema:"only the sessions this agent automation (aut-…) started"`
	ParentSessionID string   `json:"parentSessionId,omitempty" jsonschema:"only the direct children of this session (ags-…); get_agent_session_tree on /mcp reads the whole tree"`
	Mine            bool     `json:"mine,omitempty" jsonschema:"only the sessions you started"`
	CreatedBy       []string `json:"createdBy,omitempty" jsonschema:"only the sessions these members started, by usr- id as a session's createdBy reads (a raw subject still works); at most 20"`
	PRStates        []string `json:"prStates,omitempty" jsonschema:"only the sessions whose pull request is in one of these states: open, merged, closed"`
	CreatedBefore   string   `json:"createdBefore,omitempty" jsonschema:"only sessions created before this RFC 3339 time (2026-01-02T15:04:05Z)"`
	CreatedAfter    string   `json:"createdAfter,omitempty" jsonschema:"only sessions created after this RFC 3339 time (2026-01-02T15:04:05Z)"`
	Cursor          string   `json:"cursor,omitempty" jsonschema:"the previous page's nextCursor"`
	Limit           *int     `json:"limit,omitempty" jsonschema:"sessions per page; default 50, at most 200"`
}

// positiveMCPLimit validates an optional MCP limit argument: omitted (nil)
// returns 0 so the service applies its default page size, while an explicit
// non-positive value returns core.ErrLimitNotPositive (matching REST
// core.QueryLimit and GraphQL gqlutil.PositiveLimit).
func positiveMCPLimit(limit *int) (int, error) {
	if limit == nil {
		return 0, nil
	}
	if *limit < 1 {
		return 0, core.ErrLimitNotPositive
	}
	return *limit, nil
}

type capabilitiesArgs struct {
	OwnerID string `json:"ownerId,omitempty"`
}

type environmentArgs struct {
	OwnerID string `json:"ownerId,omitempty"`
}

type updateEnvironmentArgs struct {
	OwnerID string `json:"ownerId,omitempty"`
	EnvironmentInput
}

// UnmarshalJSON records an explicit null spend cap (clear the override),
// which the plain decode cannot tell from an omitted one.
func (a *updateEnvironmentArgs) UnmarshalJSON(data []byte) error {
	type wire updateEnvironmentArgs
	var decoded wire
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	*a = updateEnvironmentArgs(decoded)
	a.markNullablePresence(data)
	return nil
}

type updateSessionArgs struct {
	ID string `json:"id" jsonschema:"the agent session's id (ags-…, from list_agent_sessions)"`
	SessionUpdate
}

type idArgs struct {
	ID string `json:"id" jsonschema:"the agent session's id (ags-…, from list_agent_sessions)"`
}

type attachmentArgs struct {
	ID string `json:"id" jsonschema:"the attachment's id (att-…, from upload_agent_attachment or list_agent_session_attachments), not a session's"`
}

type setTagsArgs struct {
	ID   string   `json:"id" jsonschema:"the agent session's id (ags-…, from list_agent_sessions)"`
	Tags []string `json:"tags" jsonschema:"the session's new tags, replacing all current ones: at most 20, each [a-z0-9:_-]{1,64}; [] clears them"`
}

type transcriptArgs struct {
	ID       string `json:"id" jsonschema:"the agent session's id (ags-…, from list_agent_sessions)"`
	AfterSeq *int64 `json:"afterSeq,omitempty" jsonschema:"only the parts after this seq: the previous page's nextAfterSeq; omit it to read from the start"`
	Limit    *int   `json:"limit,omitempty" jsonschema:"parts per page; default 200, at most 1000. A page also ends at 4 MiB"`
}

type toolOutputArgs struct {
	ID         string `json:"id" jsonschema:"the agent session's id (ags-…, from list_agent_sessions)"`
	Turn       int    `json:"turn" jsonschema:"the turn of the transcript part, as get_agent_session_transcript reads it"`
	ToolCallID string `json:"toolCallId" jsonschema:"the toolCallId of the transcript part, at most 512 bytes"`
}

type deleteResult struct {
	Deleted bool `json:"deleted"`
}

type attachTicketArgs struct {
	ID     string `json:"id" jsonschema:"the agent session's id (ags-…, from list_agent_sessions)"`
	Action string `json:"action,omitempty" jsonschema:"read (the default) replays the transcript; turn runs a live prompt and needs the right to create sessions"`
}

type steerArgs struct {
	ID              string   `json:"id" jsonschema:"the agent session's id (ags-…, from list_agent_sessions)"`
	Prompt          string   `json:"prompt" jsonschema:"the message, at most 100,000 bytes"`
	IdempotencyKey  *string  `json:"idempotencyKey,omitempty" jsonschema:"makes a retried send harmless: the same key and message return what the first attempt did, the turn it started or the message it queued. 1-128 printable ASCII characters; an empty value is refused"`
	EgressAllowlist []string `json:"egressAllowlist,omitempty" jsonschema:"hosts to reach besides the ones the workspace's network tier allows (get_agent_environment on /mcp reads the tier): exact public hostnames, with no scheme, port, path or wildcard; at most 32, the workspace's customHosts included. Each message names its own: an earlier turn's are not kept"`
	AttachmentIDs   []string `json:"attachmentIds,omitempty" jsonschema:"files to give the turn, by attachment id (att-…, from upload_agent_attachment): at most 10, each once"`
	// OutputSchema and OutputRequired: this turn's structured-output contract (ADR094 D5).
	OutputSchema   map[string]any `json:"outputSchema,omitempty" jsonschema:"a JSON Schema object (at most 64 KiB, no external $ref) the turn's result must satisfy, read as Draft 7 unless its $schema or a 2020-12-only keyword makes it 2020-12; read the result from outcome.result"`
	OutputRequired *bool          `json:"outputRequired,omitempty" jsonschema:"default true when outputSchema is set: a turn that ends without a final valid result fails STRUCTURED_OUTPUT_MISSING"`
	SessionSecretsInput
	Skills []SkillInvocation `json:"skills,omitempty" jsonschema:"workspace skills (list_agent_skills) this turn must follow, at most 5, each with optional arguments for $ARGUMENTS"`
	Model  string            `json:"model,omitempty" jsonschema:"switch the session's model from the turn this message starts (a queued message switches it when it runs); on the platform model route one of the agent's models in get_agent_session_capabilities, else AGENT_SESSION_MODEL_NOT_OFFERED. Omit to keep the session's model"`
}

type repoEnvironmentArgs struct {
	OwnerID string `json:"ownerId,omitempty"`
	Repo    string `json:"repo" jsonschema:"the repository as owner/name"`
}

type repoEnvironmentBuildArgs struct {
	OwnerID string `json:"ownerId,omitempty"`
	ID      string `json:"id" jsonschema:"the build id (arb-…)"`
}

type setRepoEnvironmentArgs struct {
	repoEnvironmentArgs
	RepoEnvironmentInput
}

type agentSecretArgs struct {
	OwnerID string `json:"ownerId,omitempty"`
	Name    string `json:"name" jsonschema:"the secret's env var name"`
}

type setAgentSecretArgs struct {
	OwnerID string  `json:"ownerId,omitempty"`
	Name    string  `json:"name" jsonschema:"the env var name the agent reads: [A-Za-z_][A-Za-z0-9_]* (at most 128), not a platform-reserved name such as BEX_* or PATH"`
	Value   *string `json:"value,omitempty" jsonschema:"the secret value, 1 B to 32 KiB; write-only, never returned. Required for a new secret; omit it to change only an existing secret's scope"`
	Scope   *string `json:"scope,omitempty" jsonschema:"which sessions receive it without naming it: workspace (every session; the default for a new secret), repo (sessions on repo) or explicit (only sessions that name it in secretNames). Omit to keep an existing secret's scope"`
	Repo    *string `json:"repo,omitempty" jsonschema:"owner/name, required with scope repo"`
}

type agentSkillArgs struct {
	OwnerID string `json:"ownerId,omitempty"`
	Skill   string `json:"skill" jsonschema:"the skill's skl- id or its name"`
}

type listAgentSkillVersionsArgs struct {
	OwnerID string `json:"ownerId,omitempty"`
	Skill   string `json:"skill" jsonschema:"the skill's skl- id or its name"`
	Cursor  string `json:"cursor,omitempty" jsonschema:"the previous page's nextCursor"`
	Limit   *int   `json:"limit,omitempty" jsonschema:"versions per page, default 50, at most 200"`
}

type getAgentSkillVersionArgs struct {
	OwnerID string `json:"ownerId,omitempty"`
	Skill   string `json:"skill" jsonschema:"the skill's skl- id or its name"`
	Version int    `json:"version" jsonschema:"a version number from list_agent_skill_versions"`
}

type createAgentSkillArgs struct {
	OwnerID string `json:"ownerId,omitempty"`
	AgentSkillInput
}

type updateAgentSkillArgs struct {
	OwnerID string `json:"ownerId,omitempty"`
	Skill   string `json:"skill" jsonschema:"the skill's skl- id or its name"`
	AgentSkillInput
}

type uploadAttachmentArgs struct {
	OwnerID       string `json:"ownerId,omitempty"`
	Name          string `json:"name" jsonschema:"the file name the user and the agent see"`
	ContentBase64 string `json:"contentBase64" jsonschema:"the file's bytes, standard base64, at most 1 MiB decoded"`
}

type listAttachmentsArgs struct {
	ID        string `json:"id" jsonschema:"the agent session's id (ags-…, from list_agent_sessions)"`
	Direction string `json:"direction,omitempty" jsonschema:"input (uploaded by users) or output (shared by the agent); omit for both"`
	Turn      *int   `json:"turn,omitempty" jsonschema:"only the files of this turn"`
	Cursor    string `json:"cursor,omitempty" jsonschema:"the previous page's last attachment id"`
	Limit     *int   `json:"limit,omitempty" jsonschema:"attachments per page; default and most 100"`
}

type listAttachmentsResult struct {
	Attachments []Attachment `json:"attachments"`
}

type listResult struct {
	AgentSessions []View `json:"agentSessions"`
	// NextCursor, when set, is the cursor of the next (older) page.
	NextCursor string `json:"nextCursor,omitempty"`
}

// The tool names follow the existing early-access sandbox vocabulary:
// spawn/list/get/cancel/resume, with agent_session making the bex-native
// resource explicit rather than pretending Render has a corresponding API.
func (s *Service) RegisterMCP(server *mcp.Server) {
	// create_agent_session is the canonical name (ADR094 D2: `create_` is the
	// vocabulary every other bex create tool uses); spawn_agent_session stays
	// as an alias so existing clients keep working.
	createSession := func(ctx context.Context, _ *mcp.CallToolRequest, in CreateRequest) (*mcp.CallToolResult, View, error) {
		out, err := s.Create(ctx, in)
		return nil, out, err
	}
	mcputil.AddTool(server, &mcp.Tool{Name: "create_agent_session", Title: "Create agent session", Description: "Start a cloud coding-agent session on a repository. Returns the new session in phase creating; it does not return an attach ticket (attach_agent_session on /mcp mints one). Pass outputSchema (a JSON Schema) to get a machine-readable result: the agent submits one that validates against it and outcome.result carries it, or the turn fails with failureReasonCode STRUCTURED_OUTPUT_MISSING. Pass secretNames (workspace agent secrets) and secrets (inline, this session only) to give the agent API keys as env vars; values are redacted from the transcript. Pass skills to make the turn follow workspace skills (list_agent_skills). agentConfig.model picks the model: on the platform model route one of the agent's models in get_agent_session_capabilities (else AGENT_SESSION_MODEL_NOT_OFFERED); omitted runs the agent's model there. agentConfig.template picks the sandbox's size: one of the capabilities' templates (else AGENT_SESSION_INPUT_INVALID); omitted runs the workspace's defaultTemplate, and the session's agentConfig.template reports the one it runs on. agentConfig.githubCli binds this session's gh: omitted inherits the workspace's GitHub CLI setting, false turns gh off for it, true (workspace admins only, never under a mandatory off: AGENT_SESSION_GITHUB_CLI_LOCKED) turns it on."}, createSession)
	mcputil.AddTool(server, &mcp.Tool{Name: "spawn_agent_session", Title: "Spawn agent session", Description: "Alias of create_agent_session. Start a cloud coding-agent session on a repository; it does not return an attach ticket (call attach_agent_session for one)."}, createSession)
	s.registerWaitMCP(server)
	mcputil.AddTool(server, &mcp.Tool{
		Name:        "list_agent_sessions",
		Title:       "List agent sessions",
		Description: "List cloud coding-agent sessions in a workspace: one filtered page, newest first. Defaults to the unarchived working set; archived selects false|true|all; page with cursor (the previous nextCursor), which the last page does not carry.",
		InputSchema: mcputil.InputSchema[listArgs](),
	},
		func(ctx context.Context, _ *mcp.CallToolRequest, in listArgs) (*mcp.CallToolResult, listResult, error) {
			// Authorize-first head, like the deploy, jobs and audit lists:
			// the list's workspace is authorized before the time bounds and
			// limit are judged, so an unauthorized caller reads the authz
			// refusal, never a 400 naming which argument was wrong.
			bound, err := s.authorizeList(ctx, in.OwnerID)
			if err != nil {
				return nil, listResult{}, err
			}
			before, err := core.ParseTime("createdBefore", in.CreatedBefore)
			if err != nil {
				return nil, listResult{}, err
			}
			after, err := core.ParseTime("createdAfter", in.CreatedAfter)
			if err != nil {
				return nil, listResult{}, err
			}
			limit, err := positiveMCPLimit(in.Limit)
			if err != nil {
				return nil, listResult{}, err
			}
			out, next, err := s.listFetched(bound, ListRequest{
				OwnerID: in.OwnerID, Archived: in.Archived, Phases: in.Phases, States: in.States, Tag: in.Tag,
				Repo: in.Repo, AutomationID: in.AutomationID, ParentSessionID: in.ParentSessionID, Mine: in.Mine, CreatedBy: in.CreatedBy, PRStates: in.PRStates,
				CreatedBefore: before, CreatedAfter: after,
				Cursor: in.Cursor, Limit: limit,
			})
			return nil, listResult{AgentSessions: out, NextCursor: next}, err
		})
	mcputil.AddTool(server, &mcp.Tool{Name: "get_agent_session", Title: "Get agent session", Description: "Read one cloud coding-agent session: its state (working, succeeded, failed or canceled) and phase, its branch, head commit and pull request, its settings and tags, the messages queued behind its running turn, and, once a turn has ended, outcome: the agent's final answer, the files it shared, any structured result, and why it failed. It does not carry the conversation (get_agent_session_transcript) or the model cost (get_agent_session_model_cost on /mcp). To wait for a session to finish, use wait_agent_sessions."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in idArgs) (*mcp.CallToolResult, View, error) {
			out, err := s.Get(ctx, in.ID)
			if err == nil {
				s.fillQueue(ctx, &out) // the MCP read inlines the messages that wait
			}
			return nil, out, err
		})
	mcputil.AddTool(server, &mcp.Tool{Name: "get_agent_session_tree", Title: "Get agent session tree", Description: "Read the whole tree of cloud coding-agent sessions a session belongs to: pass any session id in the tree, get its root (rootSessionId) and every session below it (sessions), the root first and then by depth and creation time, each with its parentSessionId, depth, phase, state and outcome. Use it to see every child a session started in one call; list_agent_sessions with parentSessionId lists just the direct children."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in idArgs) (*mcp.CallToolResult, Tree, error) {
			out, err := s.Tree(ctx, in.ID)
			return nil, out, err
		})
	mcputil.AddTool(server, &mcp.Tool{Name: "get_agent_session_model_cost", Title: "Get agent session model cost", Description: "Read what a cloud coding-agent session's bex-provided model requests cost: the model source (platform = bex-billed, byo = billed by the workspace's own provider), the total in USD rounded to the cent (billed at the model provider's cost + 30%) and each turn's cost, request count, input/output/cache tokens and models. A stopped turn is charged for what was generated; estimatedRequests counts the stopped requests whose usage the provider never reported, estimated from the relayed text. A session on the workspace's own model key has no requests here; its provider bills it."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in idArgs) (*mcp.CallToolResult, ModelCost, error) {
			out, err := s.ModelCost(ctx, in.ID)
			return nil, out, err
		})
	mcputil.AddTool(server, &mcp.Tool{Name: "get_agent_session_capabilities", Title: "Get agent session capabilities", Description: "Report a workspace's selectable agent profiles and GitHub/model-key readiness for composing a cloud coding-agent session: each agent's model (what a session that names none runs) and models (what agentConfig.model or a message's model may name: on the platform model route the catalog models the workspace's admins left on; empty means any model the workspace's own provider serves), and the agent sandbox templates agentConfig.template may name (templates: name, cpu cores and memoryGb, smallest first) with defaultTemplate, the one a session that names none runs on. sshEnabled says sessions can be opened in an editor over SSH: every session that is neither canceled nor archived has an sshAddress, and connecting to it starts a sandbox that closed. terminalEnabled says a session's page in the dashboard can open a shell in its sandbox from the browser, which also starts a sandbox that closed. Never returns model endpoints, template images, egress, or credentials."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in capabilitiesArgs) (*mcp.CallToolResult, Capabilities, error) {
			out, err := s.Capabilities(ctx, in.OwnerID)
			return nil, out, err
		})
	mcputil.AddTool(server, &mcp.Tool{Name: "get_agent_environment", Title: "Get agent environment", Description: "Read a workspace's agent environment: the sandbox network tier (registries = GitHub plus the built-in package registries for the whole session, the default; custom = registries plus customHosts; full = any public host over HTTP(S) through the bex egress proxy, with model providers blocked and no raw TCP or SSH), the custom hostnames, the default model, the default sandbox template (defaultTemplate: the template a session or automation run naming no agentConfig.template runs on) and the agent sandbox templates (templates: name, cpu cores and memoryGb, smallest first), the platform model catalog (models, its default first; empty on the workspace's own key, where any model id is accepted), whether the workspace allows all of it (allowAllModels: true while every catalog model is offered, one added to the catalog later included; false under an allowlist, which leaves a later model off even while it lists every current model, or a filter by provider; true on the workspace's own key) and the part of it the workspace's admins left on (enabledModels: the models a claude session, a message, an automation and defaultModel may name, the catalog's default always first; every catalog model while allowAllModels, else the allowlist or the filter by provider; a defaultModel not in it does not take effect and the catalog's default runs) with the catalog models off only because they joined the catalog after an admin narrowed the list (newModels), the catalog's providers (providers: a model's provider is its id's prefix before /) and the filter by provider in force (enabledProviders: every catalog model of a listed provider is offered, a later one included, plus the catalog's default, and newModels is empty; null while the list is by model), whether the platform model route pins each session to its chosen model, the model source (byo = the workspace's own model provider key, platform = bex-provided and billed at the provider's cost + 30%, none) with modelKeySet (the key itself is never returned), and the agent-model spend controls (billing details: null, apart from agentModelSpendCapReached and billingBalanceDue, for a caller who may not view billing: a Contributor, a Viewer, an API key whose grant lacks Workspaces Read, or an app connected with OAuth): the effective monthly spend cap in USD (min of the admin override or plan default and the billing trust tier's ceiling), the plan default, the override, month-to-date spend, the trust tier (T0..T4) and the next charge threshold (billing credits pay agent-model spend first; the card is charged when the spend they leave reaches it) with the credit counted (agentModelCreditUsd) and the spend a charge would collect now (agentModelUnbilledUsd), whether a failed or disputed payment holds the tier (trustTierLocked), whether the tier's ceiling sets the cap (agentModelSpendCapTierLimited), whether new platform-model requests are refused at the cap now (agentModelSpendCapReached: false while the next request would charge the card at the tier's threshold instead), whether reaching the next charge threshold charges the card and the workspace keeps working (agentModelChargesAtThreshold), whether an unpaid failed invoice refuses platform-model requests (billingBalanceDue), the agent profiles members can start sessions with (enabledAgents), each profile whose model provider may train on what its sessions send with the admin acknowledgement turning it on requires (agentDataUse), and whether repo sessions get a gh that reaches their repository through bex (githubCliEnabled, true unless an admin turned it off), the gh binding of the sessions automations start (automationsGithubCliEnabled: null inherits githubCliEnabled), whether the workspace's gh off is mandatory (githubCliMandatory: no automation or session turns gh back on under it), how long in minutes the sandbox of a session a person started stays up after its turn ends or its last editor disconnects (idleTimeoutMinutes: the workspace's own on Enterprise, else 5; automations' and child sessions' sandboxes close when their turn ends) and whether its plan lets admins set it (idleTimeoutConfigurable)."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in environmentArgs) (*mcp.CallToolResult, Environment, error) {
			out, err := s.Environment(ctx, in.OwnerID)
			return nil, out, err
		})
	mcputil.AddTool(server, &mcp.Tool{Name: "update_agent_environment", Title: "Update agent environment", Description: "Update a workspace's agent environment (workspace admins only). Omitted fields keep their value: networkTier registries|custom|full; customHosts replaces the list (exact public hostnames, at most 32; [] clears); defaultModel \"\" returns to the provider default (on the platform model route, the catalog's first model) and must be one of the environment's enabledModels there (AGENT_ENVIRONMENT_MODEL_NOT_OFFERED); defaultTemplate names one of the environment's templates (\"\" returns to agent), else AGENT_ENVIRONMENT_TEMPLATE_INVALID listing them. agentModelMonthlySpendCapUsd sets the monthly agent-model spend cap in USD (more than 0, at most 10x the plan default; null or resetAgentModelMonthlySpendCap: true returns to the plan default); an app connected with OAuth cannot change it. modelApiKey (write-only) sets or rotates the workspace's own model provider key, which then wins over the bex-provided model (no token billing, no spend cap); clearModelApiKey: true removes it. enabledAgents replaces the agent profiles members can start sessions with (the others are turned off; running sessions keep running); a profile listed in agentDataUse can be enabled only with acknowledgeAgentDataUse naming it, now or earlier. githubCliEnabled false turns gh off for the workspace's sessions: turns dispatched afterwards get no gh configuration and a running session's next gh call is refused naming the setting, while Git pushes to the session branch and the bex MCP tools keep working; true turns it back on. automationsGithubCliEnabled binds the sessions automations start (false off, true on, null or resetAutomationsGithubCli: true inherits githubCliEnabled; an automation's own template.agentConfig.githubCli wins over it). githubCliMandatory true makes the workspace's gh off a floor: while githubCliEnabled is false no automations default, automation or session turns gh back on, and saving one that would is refused with AGENT_ENVIRONMENT_GITHUB_CLI_LOCKED, AGENT_AUTOMATION_GITHUB_CLI_LOCKED or AGENT_SESSION_GITHUB_CLI_LOCKED. allowAllModels: true offers every platform catalog model, one added to the catalog later included, from an allowlist or a filter by provider (refused beside enabledModels or enabledProviders); false alone keeps the models on now as an allowlist that leaves a model added to the catalog later off (newModels) until an admin turns it on, and changes nothing on an allowlist or a filter. enabledModels replaces the platform catalog models members may choose (the catalog's others are turned off) and keeps the mode: an allowlist stays one even when it lists every catalog model, and on a workspace that allows all, listing every model changes nothing while leaving any off makes it an allowlist; with allowAllModels false it stores that allowlist even when it lists every model. It must keep the catalog's default and name only catalog models, else AGENT_ENVIRONMENT_MODELS_INVALID. enabledProviders filters by provider instead, and only one kind of filter is in force at a time: the workspace offers every catalog model whose id starts with <provider>/ for a listed provider, one added to the catalog later included, plus the catalog's default; it lists at least one of the environment's providers, and a write naming enabledModels or allowAllModels true too, an empty list or another provider is AGENT_ENVIRONMENT_MODELS_INVALID; a later enabledModels write returns to the by-model list. Every model field is AGENT_ENVIRONMENT_MODELS_INVALID on the workspace's own key. A session, message or automation naming a turned-off model is then refused with AGENT_SESSION_MODEL_NOT_OFFERED, and a session or automation already on one runs the workspace default from its next turn (the catalog's default when the workspace default is off too). The network tier and hosts apply from each session's next turn; the default model and the default template apply to sessions created afterwards; allowAllModels, enabledModels and enabledProviders apply to new sessions, messages and automation saves at once and to a running session from its next turn; the spend cap applies within 20 seconds. idleTimeoutMinutes (Enterprise only, else PLAN_FEATURE_REQUIRED) sets how long the sandbox of a session a person started stays up after its turn ends or its last editor disconnects, 5 to 120 (else AGENT_ENVIRONMENT_IDLE_TIMEOUT_INVALID), from the next close on.", InputSchema: mcputil.InputSchema[updateEnvironmentArgs](mcputil.NullableProps("automationsGithubCliEnabled", "agentModelMonthlySpendCapUsd"))},
		func(ctx context.Context, _ *mcp.CallToolRequest, in updateEnvironmentArgs) (*mcp.CallToolResult, Environment, error) {
			out, err := s.UpdateEnvironment(ctx, in.OwnerID, in.EnvironmentInput)
			return nil, out, err
		})
	mcputil.AddTool(server, &mcp.Tool{
		Name:        "get_agent_session_transcript",
		Title:       "Get agent session transcript",
		Description: "Read one page of a cloud coding-agent session's durable conversation transcript, seq-ordered: each part is a completed item (a UIMessage text, reasoning or dynamic-tool part; a data snapshot; or a start/finish chunk), partial when the live stream ended inside it (a later page may carry its complete copy under a new seq with the same turn and partIndex, which supersedes it; render parts in turn, partIndex order). Works for live, completed, and archived sessions; page by echoing nextAfterSeq as afterSeq until parts is empty. Each turn in turns carries interrupted (a person stopped it) and what became of its undelivered work. retention: " + retentionDescription + " retainedUntil: " + retainedUntilDescription + " retentionLostReason: " + retentionLostReasonDescription + " retentionCause: " + retentionCauseDescription + " unpushedCommits: " + unpushedCommitsDescription + " uncommittedChanges: " + uncommittedChangesDescription + " Each of these but retention is absent when it does not apply or is unknown. startNote: " + startNoteDescription,
		InputSchema: mcputil.InputSchema[transcriptArgs](),
	},
		func(ctx context.Context, _ *mcp.CallToolRequest, in transcriptArgs) (*mcp.CallToolResult, TranscriptPage, error) {
			// Authorize-first head, like the session list.
			if err := s.authorizeTranscript(ctx, in.ID); err != nil {
				return nil, TranscriptPage{}, err
			}
			afterSeq := int64(-1)
			if in.AfterSeq != nil {
				afterSeq = *in.AfterSeq
			}
			limit, err := positiveMCPLimit(in.Limit)
			if err != nil {
				return nil, TranscriptPage{}, err
			}
			out, err := s.transcriptFetched(ctx, in.ID, afterSeq, limit, true)
			return nil, out, err
		})
	mcputil.AddTool(server, &mcp.Tool{Name: "get_agent_session_tool_output", Title: "Get agent session tool output", Description: "Read the complete output of one tool call in a cloud coding-agent session. A transcript tool part flagged fullOutput: true stores only the head and tail of a long output inline (around a [bex: N chars clipped] marker); this returns the full text by field (output, errorText, terminal:<terminalId>), each capped at 1 MiB. Pass the session id, the part's turn and its toolCallId. Not found when no full copy was kept."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in toolOutputArgs) (*mcp.CallToolResult, ToolOutput, error) {
			out, err := s.ToolOutput(ctx, in.ID, in.Turn, in.ToolCallID)
			return nil, out, err
		})
	mcputil.AddTool(server, &mcp.Tool{Name: "set_agent_session_tags", Title: "Set agent session tags", Description: "Replace all tags on a cloud coding-agent session (tags filter list_agent_sessions). Pass the complete new set; [] clears them. Refused on an archived session.", Annotations: mcputil.NonDestructiveAnnotations(true, false)},
		func(ctx context.Context, _ *mcp.CallToolRequest, in setTagsArgs) (*mcp.CallToolResult, View, error) {
			if in.Tags == nil {
				return nil, View{}, s.refuseMissingTags(ctx, in.ID) // null is not [] here, as on REST
			}
			out, err := s.ReplaceTags(ctx, in.ID, in.Tags)
			return nil, out, err
		})
	mcputil.AddTool(server, &mcp.Tool{Name: "update_agent_session", Title: "Update agent session", Description: "Change a cloud coding-agent session's settings after create: today its own gh binding, agentConfig.githubCli. Only a workspace admin changes it, in either direction (else AGENT_SESSION_GITHUB_CLI_LOCKED, reason admin_required); a call that keeps the stored binding is never refused. false turns gh off for the session, true turns it on against an inherited off, which nobody may while the workspace's gh off is mandatory (reason mandatory), and null or resetGithubCli: true returns it to inheriting. An off refuses the session's next gh call, and its child sessions'; gh returns from its next turn. A child's own true never turns gh on. Refused on an archived session.", InputSchema: mcputil.InputSchema[updateSessionArgs](mcputil.NullableProps("agentConfig.githubCli"))},
		func(ctx context.Context, _ *mcp.CallToolRequest, in updateSessionArgs) (*mcp.CallToolResult, View, error) {
			out, err := s.UpdateSession(ctx, in.ID, in.SessionUpdate)
			return nil, out, err
		})
	mcputil.AddTool(server, &mcp.Tool{Name: "archive_agent_session", Title: "Archive agent session", Description: "Archive a cloud coding-agent session: it leaves the working-set list (still viewable; resume/steer refused until unarchived), and a sandbox still up closes soon after, without canceling a turn that is running. Undelivered changes kept from a stopped or failed turn are deleted, and unarchiving does not bring them back.", Annotations: mcputil.NonDestructiveAnnotations(true, false)},
		func(ctx context.Context, _ *mcp.CallToolRequest, in idArgs) (*mcp.CallToolResult, View, error) {
			out, err := s.Archive(ctx, in.ID)
			return nil, out, err
		})
	mcputil.AddTool(server, &mcp.Tool{Name: "unarchive_agent_session", Title: "Unarchive agent session", Description: "Return an archived cloud coding-agent session to the working set, re-enabling resume/steer.", Annotations: mcputil.NonDestructiveAnnotations(true, false)},
		func(ctx context.Context, _ *mcp.CallToolRequest, in idArgs) (*mcp.CallToolResult, View, error) {
			out, err := s.Unarchive(ctx, in.ID)
			return nil, out, err
		})
	mcputil.AddTool(server, &mcp.Tool{Name: "delete_agent_session", Title: "Delete agent session", Description: "Permanently delete a finished cloud coding-agent session: its record and transcript are destroyed. Live sessions must be canceled first. Irreversible."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in idArgs) (*mcp.CallToolResult, deleteResult, error) {
			if err := s.Delete(ctx, in.ID); err != nil {
				return nil, deleteResult{}, err
			}
			return nil, deleteResult{Deleted: true}, nil
		})
	mcputil.AddTool(server, &mcp.Tool{Name: "resume_agent_session", Title: "Resume agent session", Description: "Give a cloud coding-agent session a sandbox an editor can open; an SSH login to its sshAddress does the same. A completed or failed session whose sandbox closed at its idle timeout starts one from its kept disk, else its branch, with its secrets and egress and no agent turn: the session reads phase resuming until the sandbox is up, then its finished phase again, and the sandbox closes at a person's idle timeout after the last editor disconnects. One whose sandbox is still up keeps it for that timeout from now; one whose turn runs is returned unchanged. A canceled session is AGENT_SESSION_NOT_RESUMABLE, an archived one AGENT_SESSION_ARCHIVED. Returns the session; it does not mint an attach ticket (call attach_agent_session for one)."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in idArgs) (*mcp.CallToolResult, View, error) {
			out, err := s.Resume(ctx, in.ID)
			return nil, out, err
		})
	mcputil.AddTool(server, &mcp.Tool{Name: "attach_agent_session", Title: "Attach to agent session", Description: "Mint a fresh attach ticket for a started cloud coding-agent session to (re)connect to its live or replayed conversation stream, without changing its lifecycle. Action 'read' replays the transcript (GET); 'turn' runs a live prompt (POST) and needs the right to create sessions.", Annotations: mcputil.NonDestructiveAnnotations(true, false),
		InputSchema: mcputil.InputSchema[attachTicketArgs](mcputil.PropEnum("action", agentsessionticket.ActionRead, agentsessionticket.ActionTurn))},
		func(ctx context.Context, _ *mcp.CallToolRequest, in attachTicketArgs) (*mcp.CallToolResult, View, error) {
			action := in.Action
			if action == "" {
				action = agentsessionticket.ActionRead // Default to read for safety
			}
			out, err := s.AttachTicket(ctx, in.ID, action)
			return nil, out, err
		})
	mcputil.AddTool(server, &mcp.Tool{Name: "cancel_agent_session", Title: "Cancel agent session", Description: "End a cloud coding-agent session for good: its running turn stops, its sandbox is deleted, and every session below it is canceled too. Commits already pushed and the pull request stay; changes that were not pushed are lost, any kept from a stopped turn included. A canceled session takes no more messages. To stop only the running turn, use interrupt_agent_session."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in idArgs) (*mcp.CallToolResult, View, error) {
			out, err := s.Cancel(ctx, in.ID)
			return nil, out, err
		})
	// send_agent_session_message is the canonical name for a follow-up turn
	// (ADR094 D2); steer_agent_session stays as an alias.
	sendMessage := func(ctx context.Context, _ *mcp.CallToolRequest, in steerArgs) (*mcp.CallToolResult, View, error) {
		out, err := s.Steer(ctx, SteerRequest{SessionID: in.ID, Prompt: in.Prompt, IdempotencyKey: in.IdempotencyKey, EgressAllowlist: in.EgressAllowlist, AttachmentIDs: in.AttachmentIDs, OutputSchema: in.OutputSchema, OutputRequired: in.OutputRequired, SessionSecretsInput: in.SessionSecretsInput, Skills: in.Skills, Model: in.Model})
		return nil, out, err
	}
	mcputil.AddTool(server, &mcp.Tool{Name: "send_agent_session_message", Title: "Send agent session message", Description: "Send a follow-up message to a cloud coding-agent session. On an idle session (state succeeded or failed) it runs a new turn, re-dispatches the sandbox on the same branch and updates its pull request, or opens a new one once that one was merged or closed. While a turn is running, or behind messages already queued, it is queued instead: the answer carries queuedMessage (its id and place), and it runs as its own turn when the turn before it settles, one message per turn in order, at most 10 queued per session (AGENT_SESSION_QUEUE_FULL). The session must not be archived or canceled. Manage queued messages with list/edit/delete/move_agent_session_queued_message; interrupt_agent_session stops the running turn so a queued message runs now. Pass outputSchema to require a machine-readable result for this turn, read from outcome.result; inline secrets cannot be queued (name workspace secrets in secretNames).", Annotations: mcputil.NonDestructiveAnnotations(false, true)}, sendMessage)
	mcputil.AddTool(server, &mcp.Tool{Name: "steer_agent_session", Title: "Steer agent session", Description: "Alias of send_agent_session_message, with the same input and behavior: it runs a follow-up turn on the session's branch, or queues the message while a turn is running.", Annotations: mcputil.NonDestructiveAnnotations(false, true)}, sendMessage)
	s.registerQueueMCP(server)
	s.registerAttachmentMCP(server)
	s.registerSecretMCP(server)
	s.registerRepoEnvironmentMCP(server)
	s.registerSkillMCP(server)
	s.registerAutomationMCP(server)
}

// registerSkillMCP adds the ADR099 D3 workspace skill tools.
func (s *Service) registerSkillMCP(server *mcp.Server) {
	mcputil.AddTool(server, &mcp.Tool{Name: "list_agent_skills", Title: "List agent skills", Description: "List a workspace's skills for cloud agents: reusable SKILL.md instructions (the Agent Skills format) every session receives. Shows name, description, triggers and enabled; read one with get_agent_skill. Pass names in skills to create_agent_session or send_agent_session_message to make a turn follow one."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in environmentArgs) (*mcp.CallToolResult, AgentSkillList, error) {
			out, err := s.AgentSkills(ctx, in.OwnerID)
			return nil, out, err
		})
	mcputil.AddTool(server, &mcp.Tool{Name: "get_agent_skill", Title: "Get agent skill", Description: "Read one workspace skill by skl- id or name, with its body and its whole SKILL.md (content)."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in agentSkillArgs) (*mcp.CallToolResult, AgentSkill, error) {
			out, err := s.AgentSkill(ctx, in.OwnerID, in.Skill)
			return nil, out, err
		})
	mcputil.AddTool(server, &mcp.Tool{
		Name:        "list_agent_skill_versions",
		Title:       "List agent skill versions",
		Description: "List a workspace skill's saved versions, newest first: version, short id, message, author, time and which one is current. Every save of the skill keeps a version (at most the newest 200). Read one with get_agent_skill_version; page with cursor (the previous nextCursor).",
		InputSchema: mcputil.InputSchema[listAgentSkillVersionsArgs](),
	},
		func(ctx context.Context, _ *mcp.CallToolRequest, in listAgentSkillVersionsArgs) (*mcp.CallToolResult, AgentSkillVersionList, error) {
			// Authorize-first head, like the session list.
			row, err := s.authorizeAgentSkillVersions(ctx, in.OwnerID, in.Skill)
			if err != nil {
				return nil, AgentSkillVersionList{}, err
			}
			limit, err := positiveMCPLimit(in.Limit)
			if err != nil {
				return nil, AgentSkillVersionList{}, err
			}
			out, err := s.agentSkillVersionsFetched(ctx, row, in.Cursor, limit)
			return nil, out, err
		})
	mcputil.AddTool(server, &mcp.Tool{Name: "get_agent_skill_version", Title: "Get agent skill version", Description: "Read one saved version of a workspace skill: its whole SKILL.md (content) and a unified line diff against the previous version. To restore a version, pass its content to update_agent_skill with ifVersion set to the skill's current version; that writes a new version."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in getAgentSkillVersionArgs) (*mcp.CallToolResult, AgentSkillVersion, error) {
			out, err := s.AgentSkillVersion(ctx, in.OwnerID, in.Skill, in.Version)
			return nil, out, err
		})
	mcputil.AddTool(server, &mcp.Tool{Name: "create_agent_skill", Title: "Create agent skill", Description: "Add a workspace skill (workspace admins only): name, description and body, or a whole SKILL.md as content. Skills are instructions, not secrets: workspace developers and admins can read them. triggers [\"user\"] applies it only when invoked. At most 100 per workspace; enabled skills total at most 1 MiB.", InputSchema: mcputil.InputSchema[createAgentSkillArgs](mcputil.OmitProps("ifVersion"))},
		func(ctx context.Context, _ *mcp.CallToolRequest, in createAgentSkillArgs) (*mcp.CallToolResult, AgentSkill, error) {
			out, err := s.CreateAgentSkill(ctx, in.OwnerID, in.AgentSkillInput)
			return nil, out, err
		})
	mcputil.AddTool(server, &mcp.Tool{Name: "update_agent_skill", Title: "Update agent skill", Description: "Change a workspace skill (workspace admins only); omitted fields keep their value. Pass ifVersion to refuse the write if someone changed it since you read it. Sessions use the new version from their next turn."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in updateAgentSkillArgs) (*mcp.CallToolResult, AgentSkill, error) {
			out, err := s.UpdateAgentSkill(ctx, in.OwnerID, in.Skill, in.AgentSkillInput)
			return nil, out, err
		})
	mcputil.AddTool(server, &mcp.Tool{Name: "delete_agent_skill", Title: "Delete agent skill", Description: "Delete a workspace skill (workspace admins only)."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in agentSkillArgs) (*mcp.CallToolResult, deleteResult, error) {
			if err := s.DeleteAgentSkill(ctx, in.OwnerID, in.Skill); err != nil {
				return nil, deleteResult{}, err
			}
			return nil, deleteResult{Deleted: true}, nil
		})
}

// registerRepoEnvironmentMCP adds the ADR109 repository environment tools.
func (s *Service) registerRepoEnvironmentMCP(server *mcp.Server) {
	mcputil.AddTool(server, &mcp.Tool{Name: "list_agent_repo_environments", Title: "List agent repository environments", Description: "List a workspace's repository environments: per repository, the setup steps bex runs from the repository root before the agent starts, and the checks (lint, test, build) the agent runs before it delivers, with its newest build. Each repository a session or automation used in the last 7 days with no environment is listed too, with no steps and no updatedAt: its sessions boot from a clone-only build."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in environmentArgs) (*mcp.CallToolResult, RepoEnvironmentList, error) {
			out, err := s.RepoEnvironments(ctx, in.OwnerID)
			return nil, out, err
		})
	mcputil.AddTool(server, &mcp.Tool{Name: "set_agent_repo_environment", Title: "Set agent repository environment", Description: "Create or replace a repository's environment (workspace admins only): setup steps run with bash from the repository root. A save that changes them queues a build that bakes them into the image the repository's sessions boot from; until a build of the current steps succeeds, each session runs them before its agent starts, with the session's secrets, at most 10 minutes each and 20 minutes in all, and a failing step fails the turn AGENT_SESSION_SETUP_FAILED. Checks are listed to the agent to run before it delivers. Sessions use it from their next turn."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in setRepoEnvironmentArgs) (*mcp.CallToolResult, RepoEnvironment, error) {
			out, err := s.SetRepoEnvironment(ctx, in.OwnerID, in.Repo, in.RepoEnvironmentInput)
			return nil, out, err
		})
	mcputil.AddTool(server, &mcp.Tool{Name: "list_agent_repo_environment_builds", Title: "List agent repository environment builds", Description: "List a repository's builds, newest first (the last 20): each build clones the repository and bakes its setup steps, if any, into the image its sessions boot from, with its status (queued, building, success, failed, cancelled), failure code and the environment version it built."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in repoEnvironmentArgs) (*mcp.CallToolResult, RepoEnvironmentBuildList, error) {
			out, err := s.RepoEnvironmentBuilds(ctx, in.OwnerID, in.Repo)
			return nil, out, err
		})
	mcputil.AddTool(server, &mcp.Tool{Name: "get_agent_repo_environment_build", Title: "Get agent repository environment build", Description: "Read one repository environment build with its redacted per-step log (exit code, duration and output tail of each setup step)."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in repoEnvironmentBuildArgs) (*mcp.CallToolResult, RepoEnvironmentBuild, error) {
			out, err := s.RepoEnvironmentBuild(ctx, in.OwnerID, in.ID)
			return nil, out, err
		})
	mcputil.AddTool(server, &mcp.Tool{Name: "build_agent_repo_environment", Title: "Build agent repository environment", Description: "Build a repository now (workspace admins only): the setup steps run once with the repository's secrets (workspace- and repo-scoped), at most 3 hours, and the result becomes the image its sessions boot from with the steps already run. Files a step writes are kept in the image. A repository with no setup steps, or with no environment that a session or automation used in the last 7 days, builds a clone alone; any other repository with no environment is AGENT_REPO_ENVIRONMENT_NOT_FOUND. A queued build is replaced; a running one finishes first. At most 12 builds start per repository in 24 hours (AGENT_REPO_ENVIRONMENT_BUILD_RATE_LIMITED).", Annotations: mcputil.NonDestructiveAnnotations(false, true)},
		func(ctx context.Context, _ *mcp.CallToolRequest, in repoEnvironmentArgs) (*mcp.CallToolResult, RepoEnvironmentBuild, error) {
			out, err := s.BuildRepoEnvironment(ctx, in.OwnerID, in.Repo)
			return nil, out, err
		})
	mcputil.AddTool(server, &mcp.Tool{Name: "delete_agent_repo_environment", Title: "Delete agent repository environment", Description: "Delete a repository's environment (workspace admins only); its sessions then run without setup steps or checks."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in repoEnvironmentArgs) (*mcp.CallToolResult, deleteResult, error) {
			if err := s.DeleteRepoEnvironment(ctx, in.OwnerID, in.Repo); err != nil {
				return nil, deleteResult{}, err
			}
			return nil, deleteResult{Deleted: true}, nil
		})
}

// registerSecretMCP adds the ADR098 D4 workspace agent secret tools. Values
// are write-only: no tool returns one.
func (s *Service) registerSecretMCP(server *mcp.Server) {
	mcputil.AddTool(server, &mcp.Tool{Name: "list_agent_secrets", Title: "List agent secrets", Description: "List a workspace's agent secrets with their scopes (values are never returned). A workspace-scoped secret reaches every session and a repo-scoped one every session on its repository, as env vars of the same name; pass an explicit secret's name in secretNames to create_agent_session or send_agent_session_message to expose it."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in environmentArgs) (*mcp.CallToolResult, AgentSecretList, error) {
			out, err := s.AgentSecrets(ctx, in.OwnerID)
			return nil, out, err
		})
	mcputil.AddTool(server, &mcp.Tool{Name: "set_agent_secret", Title: "Set agent secret", Description: "Create, rotate or rescope a workspace agent secret (workspace admins only). The value is write-only: no read returns it, and it is redacted from session transcripts. A new secret is workspace-wide unless scope says otherwise. Sessions read the new value and scope from their next turn. At most 50 per workspace."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in setAgentSecretArgs) (*mcp.CallToolResult, AgentSecret, error) {
			out, err := s.SetAgentSecret(ctx, in.OwnerID, in.Name, AgentSecretInput{Value: in.Value, Scope: in.Scope, Repo: in.Repo})
			return nil, out, err
		})
	mcputil.AddTool(server, &mcp.Tool{Name: "delete_agent_secret", Title: "Delete agent secret", Description: "Delete a workspace agent secret (workspace admins only). A session that still references it fails its next turn with failureReasonCode AGENT_SESSION_SECRET_UNAVAILABLE."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in agentSecretArgs) (*mcp.CallToolResult, deleteResult, error) {
			if err := s.DeleteAgentSecret(ctx, in.OwnerID, in.Name); err != nil {
				return nil, deleteResult{}, err
			}
			return nil, deleteResult{Deleted: true}, nil
		})
}

// registerAttachmentMCP adds the ADR095 D11 attachment tools. An upload is
// unattached until its id is passed as attachmentIds to create_agent_session
// or send_agent_session_message.
func (s *Service) registerAttachmentMCP(server *mcp.Server) {
	mcputil.AddTool(server, &mcp.Tool{
		Name:        "upload_agent_attachment",
		Title:       "Upload agent attachment",
		Description: fmt.Sprintf("Upload a file (a screenshot, log, dataset) for a cloud coding agent: pass its name and its bytes as standard base64, at most %d MiB decoded (use REST POST /v1/agent-attachments for up to %d MiB). Returns an unattached attachment; pass its id in attachmentIds to create_agent_session or send_agent_session_message within 24 hours. The type is detected from the bytes.", maxMCPUploadBytes>>20, maxAttachmentBytes>>20),
		Annotations: mcputil.NonDestructiveAnnotations(false, true),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in uploadAttachmentArgs) (*mcp.CallToolResult, Attachment, error) {
		// Authorize before judging the content, like the sibling lists:
		// an unauthorized caller reads the authz refusal, never the
		// base64 or size refusal naming contentBase64.
		ctx, err := s.authorizeUploadAttachment(ctx, in.OwnerID)
		if err != nil {
			return nil, Attachment{}, err
		}
		data, err := decodeMCPUpload(in.ContentBase64)
		if err != nil {
			return nil, Attachment{}, err
		}
		out, err := s.uploadAttachmentFetched(ctx, UploadAttachmentRequest{OwnerID: in.OwnerID, Name: in.Name, Size: int64(len(data)), Body: bytes.NewReader(data)})
		return nil, out, err
	})
	mcputil.AddTool(server, &mcp.Tool{
		Name:        "get_agent_attachment",
		Title:       "Get agent attachment",
		Description: "Read one agent attachment: its metadata and a downloadUrl valid for 15 minutes. A PNG, JPEG, GIF or WebP image up to 5 MiB is also returned as an image, and a text, JSON, YAML or CSV file up to 256 KiB as text, so you can look at it directly.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in attachmentArgs) (*mcp.CallToolResult, Attachment, error) {
		out, data, err := s.AttachmentInline(ctx, in.ID)
		if err != nil || data == nil {
			return nil, out, err
		}
		return inlineAttachmentResult(out, data), out, nil
	})
	mcputil.AddTool(server, &mcp.Tool{
		Name:        "list_agent_session_attachments",
		Title:       "List agent session attachments",
		Description: "List a cloud coding-agent session's files, oldest first: inputs the users attached and outputs the agent shared, each with a downloadUrl valid for 15 minutes. Filter by direction (input or output) and turn; page with cursor (the previous page's last id) until a shorter page.",
		InputSchema: mcputil.InputSchema[listAttachmentsArgs](),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listAttachmentsArgs) (*mcp.CallToolResult, listAttachmentsResult, error) {
		// Authorize-first head, like the transcript read.
		if err := s.authorizeListAttachments(ctx, in.ID); err != nil {
			return nil, listAttachmentsResult{}, err
		}
		limit, err := positiveMCPLimit(in.Limit)
		if err != nil {
			return nil, listAttachmentsResult{}, err
		}
		list, err := s.listAttachmentsFetched(ctx, in.ID, AttachmentListQuery{Direction: in.Direction, Turn: in.Turn, Cursor: in.Cursor, Limit: limit})
		return nil, listAttachmentsResult{Attachments: list}, err
	})
	mcputil.AddTool(server, &mcp.Tool{
		Name:        "delete_agent_attachment",
		Title:       "Delete agent attachment",
		Description: "Delete one of your unattached uploads. A file attached to a session cannot be deleted on its own; it is deleted with its session.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in attachmentArgs) (*mcp.CallToolResult, deleteResult, error) {
		if err := s.DeleteAttachment(ctx, in.ID); err != nil {
			return nil, deleteResult{}, err
		}
		return nil, deleteResult{Deleted: true}, nil
	})
}

// decodeMCPUpload decodes an inline upload, refusing an oversized or empty one.
func decodeMCPUpload(encoded string) ([]byte, error) {
	tooLarge := core.NewTooLargeError("AGENT_ATTACHMENT_TOO_LARGE",
		fmt.Sprintf("an MCP upload is limited to %d MiB; use REST POST /v1/agent-attachments for up to %d MiB", maxMCPUploadBytes>>20, maxAttachmentBytes>>20),
		map[string]any{"maxBytes": maxMCPUploadBytes})
	if base64.StdEncoding.DecodedLen(len(encoded)) > maxMCPUploadBytes+2 {
		return nil, tooLarge
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, core.NewBadRequestError("AGENT_ATTACHMENT_INVALID", "contentBase64 must be standard base64", map[string]any{"field": "contentBase64"})
	}
	if len(data) == 0 {
		return nil, core.NewBadRequestError("AGENT_ATTACHMENT_INVALID", "contentBase64 must not be empty", map[string]any{"field": "contentBase64"})
	}
	if len(data) > maxMCPUploadBytes {
		return nil, tooLarge
	}
	return data, nil
}

// inlineAttachmentResult is the JSON text block the SDK would generate for
// out, followed by the file itself as an image or text block.
func inlineAttachmentResult(out Attachment, data []byte) *mcp.CallToolResult {
	body, err := json.Marshal(out)
	if err != nil {
		return nil
	}
	file := mcp.Content(&mcp.TextContent{Text: string(data)})
	if strings.HasPrefix(out.MediaType, "image/") {
		file = &mcp.ImageContent{Data: data, MIMEType: out.MediaType}
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(body)}, file}}
}
