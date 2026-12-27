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
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// Agent automations (ADR101): a schedule trigger plus a session template,
// owned by the member who created it. Every fire runs as that member
// (D4). The service is a set of methods on Service, like workspace skills
// (ADR099), and shares its workspace authorization and audit helpers.
const (
	maxWorkspaceAutomations = 50
	// AgentAutomationAuditTarget is the audit target of an automation write.
	AgentAutomationAuditTarget = "agent-automation"

	automationTriggerSchedule = "schedule"
	automationOverlapSkip     = "skip"
	defaultAutomationPageSize = 50

	// Pause reasons (ADR101 D7). The scheduler sets them; the service only
	// exposes them and clears them on resume.
	AutomationPausedRepeatedFailures  = store.AutomationPausedRepeatedFailures
	AutomationPausedCreatorLostAccess = store.AutomationPausedCreatorLostAccess
	AutomationPausedTemplateInvalid   = store.AutomationPausedTemplateInvalid
	AutomationPausedAppDisconnected   = store.AutomationPausedAppDisconnected

	// Named error codes.
	CodeAutomationInvalid           = "AGENT_AUTOMATION_INVALID"
	CodeAutomationNotFound          = "AGENT_AUTOMATION_NOT_FOUND"
	CodeAutomationConflict          = "AGENT_AUTOMATION_CONFLICT"
	CodeAutomationLimit             = "AGENT_AUTOMATION_LIMIT"
	CodeAutomationNotCreator        = "AGENT_AUTOMATION_NOT_CREATOR"
	CodeAutomationPaused            = "AGENT_AUTOMATION_PAUSED"
	CodeAutomationSpendLimitNeeded  = "AGENT_AUTOMATION_SPEND_LIMIT_REQUIRED"
	CodeAutomationsUnavailableError = "AGENT_AUTOMATIONS_UNAVAILABLE"
)

// AutomationTrigger is one trigger of an automation. Phase 1 accepts exactly
// one, of type "schedule"; the array is the public contract so further types
// are additive.
type AutomationTrigger struct {
	Type     string              `json:"type" jsonschema:"schedule"`
	Schedule *AutomationSchedule `json:"schedule,omitempty" jsonschema:"when the automation runs"`
}

// AutomationAgentConfig is the agent part of a template. GitHubCLI is the
// automation's `gh` binding (w10/m561), read live by its sessions' mints and
// dispatches rather than copied into them, and set or changed only by a
// workspace admin (w10/044): nil inherits the automations default, false
// turns `gh` off and true turns it on.
type AutomationAgentConfig struct {
	Agent     string `json:"agent" jsonschema:"a supported agent profile, as on a session create"`
	Model     string `json:"model,omitempty" jsonschema:"the model the agent runs, by id: on the platform model route one of the agent's models in get_agent_session_capabilities; default the workspace's default model"`
	Template  string `json:"template,omitempty" jsonschema:"the sandbox template to run on, one of templates in get_agent_session_capabilities (agent, with 2 CPUs and 4 GB, or a larger one); default the workspace's defaultTemplate"`
	GitHubCLI *bool  `json:"githubCli,omitempty" jsonschema:"this automation's gh binding, which only a workspace admin may set or change (AGENT_AUTOMATION_GITHUB_CLI_LOCKED, reason admin_required; an unchanged one is kept): omit to inherit the workspace's automations default; false turns gh off for its sessions; true turns it on against an inherited off, which nobody may while the workspace's gh off is mandatory (reason mandatory). An edit applies to its running sessions from their next gh call"`
}

// AutomationTemplate is the session an automation starts (ADR101 D5): the
// create-session request without resumeSessionId, attachments, inline
// secrets and idempotencyKey. Decoding rejects unknown fields, so those can
// never be stored.
type AutomationTemplate struct {
	Task            string                `json:"task" jsonschema:"what the agent is to do, as its first prompt: at most 100,000 bytes"`
	Repo            string                `json:"repo,omitempty" jsonschema:"the GitHub repository to work on, as owner/name, which the workspace must have connected (AGENT_SESSION_REPO_NOT_CONNECTED otherwise); omit it for a session with no repository, branch or pull request"`
	Branch          string                `json:"branch,omitempty" jsonschema:"the branch to push to, which must start with bex-agent/ and have at most 255 characters; default bex-agent/<the session's id>. Ignored without repo"`
	Title           string                `json:"title,omitempty" jsonschema:"the session's display title, at most 200 characters; default the task's first line"`
	Tags            []string              `json:"tags,omitempty" jsonschema:"labels list_agent_sessions can filter by: at most 20, each [a-z0-9:_-]{1,64}"`
	AgentConfig     AutomationAgentConfig `json:"agentConfig" jsonschema:"which agent runs, and optionally its model and sandbox"`
	MaxSpendUSD     *float64              `json:"maxSpendUSD,omitempty" jsonschema:"required when the model is platform-metered"`
	SecretNames     []string              `json:"secretNames,omitempty" jsonschema:"names of workspace agent secrets (list_agent_secrets) to give the agent as env vars, at most 20"`
	Skills          []SkillInvocation     `json:"skills,omitempty" jsonschema:"workspace skills (list_agent_skills) each run must follow, at most 5"`
	OutputSchema    map[string]any        `json:"outputSchema,omitempty" jsonschema:"a JSON Schema object (at most 64 KiB, no external $ref) each run's result must satisfy; read the result from the session's outcome.result"`
	OutputRequired  *bool                 `json:"outputRequired,omitempty" jsonschema:"default true when outputSchema is set: a run that ends without a valid result fails STRUCTURED_OUTPUT_MISSING"`
	EgressAllowlist []string              `json:"egressAllowlist,omitempty" jsonschema:"hosts to reach besides the ones the workspace's network tier allows (get_agent_environment on /mcp reads the tier): exact public hostnames, with no scheme, port, path or wildcard; at most 32, the workspace's customHosts included"`
	// invalid is a repo sent blank, refused once the caller is authorized
	// (validateAutomationTemplate).
	invalid error
}

// UnmarshalJSON refuses any field a template does not define, with the named
// 400, so resumeSessionId, attachmentIds, idempotencyKey and the like are
// rejected on every surface.
func (t *AutomationTemplate) UnmarshalJSON(data []byte) error {
	type plain AutomationTemplate
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var out plain
	if err := dec.Decode(&out); err != nil {
		return automationDecodeError("template", nil, err)
	}
	*t = AutomationTemplate(out)
	var sent struct {
		Repo *string `json:"repo"`
	}
	_ = json.Unmarshal(data, &sent) // it decoded above
	t.invalid = blankRepo("template.repo", sent.Repo)
	return nil
}

// automationDecodeError maps an encoding/json or time.Parse decode failure for
// an AgentAutomationInput onto a client-safe AGENT_AUTOMATION_INVALID 400,
// naming the offending field without echoing caller-supplied values, raw
// *time.ParseError text, or Go struct/type names (w34-routine/054).
func automationDecodeError(field string, data []byte, err error) error {
	if coded := new(core.CodedError); errors.As(err, &coded) {
		return err
	}
	// A bad runAt or endsAt is found in the body itself: time.Time's decode
	// error is a *time.ParseError for a malformed string, but for a non-string
	// it is a plain error on Go 1.26 (the release image's Go) and a
	// *json.UnmarshalTypeError on 1.27, so the error alone cannot name it.
	if tsErr := invalidAutomationTimestamp(data); tsErr != nil {
		return tsErr
	}
	var parseErr *time.ParseError
	if errors.As(err, &parseErr) {
		return automationInvalid("body", "timestamp must be an RFC3339 timestamp (e.g. 2026-01-02T15:04:05Z)")
	}
	if errors.Is(err, io.EOF) {
		return automationInvalid(field, "invalid JSON request body")
	}
	return automationInvalid(field, core.SafeJSONDecodeError(err).Error())
}

// invalidAutomationTimestamp names the first runAt or endsAt inside an
// automation input body that is not an RFC3339 timestamp string, with the same
// non-echoing message shape as core.ParseTime, or returns nil when there is
// none.
func invalidAutomationTimestamp(data []byte) error {
	var raw struct {
		Triggers []struct {
			Schedule *struct {
				RunAt  json.RawMessage `json:"runAt"`
				EndsAt json.RawMessage `json:"endsAt"`
			} `json:"schedule"`
		} `json:"triggers"`
	}
	if json.Unmarshal(data, &raw) == nil {
		for _, tr := range raw.Triggers {
			if tr.Schedule == nil {
				continue
			}
			for _, f := range []struct {
				name string
				raw  json.RawMessage
			}{
				{"runAt", tr.Schedule.RunAt},
				{"endsAt", tr.Schedule.EndsAt},
			} {
				if len(f.raw) == 0 || bytes.Equal(bytes.TrimSpace(f.raw), []byte("null")) {
					continue
				}
				var s string
				if err := json.Unmarshal(f.raw, &s); err != nil {
					return automationInvalid(f.name, f.name+" must be an RFC3339 timestamp (e.g. 2026-01-02T15:04:05Z)")
				}
				if _, err := time.Parse(time.RFC3339, s); err != nil {
					return automationInvalid(f.name, f.name+" must be an RFC3339 timestamp (e.g. 2026-01-02T15:04:05Z)")
				}
			}
		}
	}
	return nil
}

// AutomationNotifications is how an automation tells its creator about runs
// (w9/m343, Devin's Email notification action). Email is always, on_failure
// (the default, as Devin's scheduled sessions), on_success or never. A
// platform auto-pause is always notified, whatever it says.
// IncludeFinalResponse is Devin's include_final_response: a run-end email (a
// run whose session completed or failed) quotes the session's final agent
// response.
type AutomationNotifications struct {
	Email                string `json:"email" jsonschema:"always, on_failure (default), on_success or never: which run outcomes email the automation's creator"`
	IncludeFinalResponse bool   `json:"includeFinalResponse" jsonschema:"whether a run-end email (a run whose session completed or failed) includes the session's final agent response"`
}

// AutomationNotificationsInput writes AutomationNotifications. Email is
// required; IncludeFinalResponse may be omitted, which on create is false and
// on update keeps the stored value.
type AutomationNotificationsInput struct {
	Email                string `json:"email" jsonschema:"always, on_failure (default), on_success or never: which run outcomes email the automation's creator"`
	IncludeFinalResponse *bool  `json:"includeFinalResponse,omitempty" jsonschema:"include the session's final agent response in run-end emails (a run whose session completed or failed); default false, and an update that omits it keeps the stored value"`
}

// AgentAutomation is an automation as every surface shows it.
type AgentAutomation struct {
	ID                  string                  `json:"id"`
	OwnerID             string                  `json:"ownerId"`
	Name                string                  `json:"name"`
	Enabled             bool                    `json:"enabled"`
	CreatedBy           string                  `json:"createdBy"`
	Triggers            []AutomationTrigger     `json:"triggers"`
	Template            AutomationTemplate      `json:"template"`
	OverlapPolicy       string                  `json:"overlapPolicy"`
	Notifications       AutomationNotifications `json:"notifications"`
	NextFireAt          *time.Time              `json:"nextFireAt"`
	LastFireAt          *time.Time              `json:"lastFireAt"`
	LastSessionID       string                  `json:"lastSessionId,omitempty"`
	PausedReason        string                  `json:"pausedReason,omitempty"`
	ConsecutiveFailures int                     `json:"consecutiveFailures"`
	Version             int                     `json:"version"`
	CreatedAt           time.Time               `json:"createdAt"`
	UpdatedAt           time.Time               `json:"updatedAt"`
}

// AgentAutomationList is one page of a workspace's automations, newest first.
// NextCursor is empty on the last page.
type AgentAutomationList struct {
	OwnerID     string            `json:"ownerId"`
	Automations []AgentAutomation `json:"automations"`
	NextCursor  string            `json:"nextCursor,omitempty"`
}

// AgentAutomationInput creates or patches an automation. On update an omitted
// field keeps its value; Triggers and Template replace the stored ones whole.
// IfVersion, when set, refuses the write unless the automation is still at it.
type AgentAutomationInput struct {
	Name     *string             `json:"name,omitempty" jsonschema:"lowercase letters, digits and single hyphens, at most 64"`
	Enabled  *bool               `json:"enabled,omitempty" jsonschema:"default true on create; resume a paused automation with resume, not enabled"`
	Triggers []AutomationTrigger `json:"triggers,omitempty" jsonschema:"exactly one trigger, of type schedule"`
	Template *AutomationTemplate `json:"template,omitempty" jsonschema:"the session each fire starts"`
	// OverlapPolicy is what a fire does while the previous run's session is
	// still active (ADR101 D6). skip is the default and, until queue and allow
	// ship, the only policy; on update an omitted value keeps the stored one.
	OverlapPolicy *string `json:"overlapPolicy,omitempty" jsonschema:"skip (the default and the only policy so far): a fire while the previous run's session is still active is recorded skipped_overlap and starts nothing"`
	// Notifications on create defaults to email on_failure without the final
	// response; on update an omitted value keeps the stored one.
	Notifications *AutomationNotificationsInput `json:"notifications,omitempty" jsonschema:"which run outcomes email the creator and whether a run-end email includes the agent's final response; default {email: on_failure, includeFinalResponse: false}"`
	IfVersion     *int                          `json:"ifVersion,omitempty" jsonschema:"update only: refuse with AGENT_AUTOMATION_CONFLICT unless the automation is still at this version"`
}

// AutomationStore is the agent_automations table.
type AutomationStore interface {
	CreateAgentAutomation(ctx context.Context, in store.AgentAutomation) (store.AgentAutomation, error)
	GetAgentAutomation(ctx context.Context, id string) (store.AgentAutomation, error)
	GetAgentAutomationByName(ctx context.Context, workspaceID, name string) (store.AgentAutomation, error)
	ListAgentAutomations(ctx context.Context, workspaceID, createdBy, cursor string, limit int) ([]store.AgentAutomation, error)
	CountAgentAutomations(ctx context.Context, workspaceID string) (int, error)
	UpdateAgentAutomation(ctx context.Context, in store.AgentAutomation, ifVersion int) (store.AgentAutomation, error)
	DeleteAgentAutomation(ctx context.Context, id string) error
	SetAgentAutomationPaused(ctx context.Context, id string, paused bool, reason string) (store.AgentAutomation, error)
	ResumeAgentAutomation(ctx context.Context, id, workspaceID string, ifVersion int, createdBy string, app *store.AutomationApp, nextFireAt time.Time) (store.AgentAutomation, error)
	// OAuthRevokedAt is when the member last ended the app's consent.
	OAuthRevokedAt(ctx context.Context, subject, clientID string) (time.Time, bool, error)

	// The scheduler's side (ADR101 D3): claim due automations and stale runs,
	// settle a run, read the run history and the latest started session's phase, and
	// record a run-now fire.
	ClaimDueAutomations(ctx context.Context, now time.Time, limit int, lease time.Duration,
		advance func(a store.AgentAutomation) (fireAt time.Time, next *time.Time, missedTicks int, err error)) (store.ClaimResult, error)
	ClaimStaleRuns(ctx context.Context, now time.Time, lease time.Duration, limit int) ([]store.ClaimedRun, error)
	SettleRun(ctx context.Context, automationID string, fireAt time.Time, outcome, sessionID, errText string) (int, error)
	ListRuns(ctx context.Context, automationID string, cursor time.Time, limit int) ([]store.AgentAutomationRun, error)
	LatestStartedSessionPhase(ctx context.Context, automationID string) (sessionID, phase string, found bool, err error)
	InsertManualRun(ctx context.Context, automationID string, fireAt, now time.Time, lease time.Duration) (store.AgentAutomationRun, bool, error)
}

func automationInvalid(field, msg string) error {
	return core.NewBadRequestError(CodeAutomationInvalid, msg, map[string]any{"field": field})
}

// errAutomationNotFound answers the kind of thing the caller's reference
// should have named, never the reference (w22/m1214).
func errAutomationNotFound() error {
	return core.NewNotFoundError(CodeAutomationNotFound, "no workspace automation has this id or name", nil)
}

func errAutomationConflict(msg string) error {
	return core.NewConflictError(CodeAutomationConflict, msg, nil)
}

func errAutomationNotCreator() error {
	return core.NewForbiddenError(CodeAutomationNotCreator,
		"only the member who created an automation can change what it runs; a workspace admin can pause, resume, delete or take it over", nil)
}

func errAutomationsUnavailable() error {
	return core.NewUnavailableError(CodeAutomationsUnavailableError, "agent automations need the database, which this deployment does not configure", nil)
}

func isAutomationID(ref string) bool {
	kind, ok := ids.KindOf(ref)
	return ok && kind == ids.AgentAutomation
}

// applyAutomationNotifications validates a requested notification setting
// onto row; nil keeps row's.
func applyAutomationNotifications(row *store.AgentAutomation, n *AutomationNotificationsInput) error {
	if n == nil {
		return nil
	}
	if !slices.Contains(store.AutomationNotifyEmails, n.Email) {
		return automationInvalid("notifications.email", "notifications.email must be one of "+strings.Join(store.AutomationNotifyEmails, ", "))
	}
	row.NotifyEmail = n.Email
	if n.IncludeFinalResponse != nil {
		row.NotifyIncludeFinalResponse = *n.IncludeFinalResponse
	}
	return nil
}

// applyAutomationOverlap sets the overlap policy an input names. Only skip
// exists so far (ADR101 D6), so any other value is the named 400 rather than
// a policy the scheduler would ignore.
func applyAutomationOverlap(row *store.AgentAutomation, policy *string) error {
	if policy == nil {
		return nil
	}
	if *policy != automationOverlapSkip {
		return automationInvalid("overlapPolicy", "overlapPolicy must be skip: a fire while the previous run's session is still active is skipped (queue and allow are not available yet)")
	}
	row.OverlapPolicy = *policy
	return nil
}

func automationView(row store.AgentAutomation) (AgentAutomation, error) {
	out := AgentAutomation{
		ID: row.ID, OwnerID: row.WorkspaceID, Name: row.Name, Enabled: row.Enabled, CreatedBy: row.CreatedBy,
		OverlapPolicy: row.OverlapPolicy, NextFireAt: row.NextFireAt, LastFireAt: row.LastFireAt,
		Notifications: AutomationNotifications{Email: row.NotifyEmail, IncludeFinalResponse: row.NotifyIncludeFinalResponse},
		LastSessionID: row.LastSessionID, PausedReason: row.PausedReason, ConsecutiveFailures: row.ConsecutiveFailures,
		Version: row.Version, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
	if err := json.Unmarshal(row.Triggers, &out.Triggers); err != nil {
		return AgentAutomation{}, fmt.Errorf("agent automation %s: stored triggers: %w", row.ID, err)
	}
	if err := json.Unmarshal(row.Template, &out.Template); err != nil {
		return AgentAutomation{}, fmt.Errorf("agent automation %s: stored template: %w", row.ID, err)
	}
	return out, nil
}

// AgentAutomations lists the workspace's automations, newest first. mine
// keeps the caller's own (the dashboard's Mine tab). Anyone who can start a
// session may list: they see what runs in their workspace.
func (s *Service) AgentAutomations(ctx context.Context, ownerID string, mine bool, cursor string, limit int) (AgentAutomationList, error) {
	workspaceID, err := s.authorizeAutomationsList(ctx, ownerID)
	if err != nil {
		return AgentAutomationList{}, err
	}
	return s.agentAutomationsFetched(ctx, workspaceID, mine, cursor, limit)
}

// authorizeAutomationsList is AgentAutomations' head: it resolves the listed
// workspace and authorizes the list's read there. Adapters run it before
// judging filter arguments so an unauthorized caller reads the authz refusal,
// never a 400 naming which argument was wrong. The As seam keeps the
// agentsessions.AgentAutomations audit verb the s.AgentAutomations call
// recorded instead of the closure's frame.
func (s *Service) authorizeAutomationsList(ctx context.Context, ownerID string) (string, error) {
	return s.AuthorizeWorkspaceAs(ctx, "agentsessions.AgentAutomations", core.RelCanCreate, ownerID)
}

// agentAutomationsFetched is AgentAutomations for a workspace the caller
// already authorized (authorizeAutomationsList): the page and the views,
// without the gate.
func (s *Service) agentAutomationsFetched(ctx context.Context, workspaceID string, mine bool, cursor string, limit int) (AgentAutomationList, error) {
	if s.Automations == nil {
		return AgentAutomationList{}, errAutomationsUnavailable()
	}
	limit, err := normalizePageLimit(limit, defaultAutomationPageSize, 200)
	if err != nil {
		return AgentAutomationList{}, err
	}
	createdBy := ""
	if mine {
		if createdBy, err = s.actingSubject(ctx, false); err != nil {
			return AgentAutomationList{}, err
		}
		if createdBy == "" {
			return AgentAutomationList{}, core.ErrForbidden
		}
	}
	rows, err := s.Automations.ListAgentAutomations(ctx, workspaceID, createdBy, cursor, limit+1)
	if err != nil {
		return AgentAutomationList{}, err
	}
	out := AgentAutomationList{OwnerID: workspaceID, Automations: make([]AgentAutomation, 0, len(rows))}
	if len(rows) > limit {
		rows = rows[:limit]
		out.NextCursor = rows[limit-1].ID
	}
	for _, row := range rows {
		view, err := automationView(row)
		if err != nil {
			return AgentAutomationList{}, err
		}
		out.Automations = append(out.Automations, view)
	}
	creators := make([]*string, 0, len(out.Automations))
	for i := range out.Automations {
		creators = append(creators, &out.Automations[i].CreatedBy)
	}
	if err := s.namePeople(ctx, creators...); err != nil {
		return AgentAutomationList{}, err
	}
	return out, nil
}

// AgentAutomation reads one automation by id or name.
func (s *Service) AgentAutomation(ctx context.Context, ownerID, ref string) (AgentAutomation, error) {
	row, _, err := s.scopeAutomation(ctx, ownerID, ref, core.RelCanCreate, "")
	if err != nil {
		return AgentAutomation{}, err
	}
	return s.namedAutomation(ctx, row)
}

// CreateAgentAutomation adds an automation owned by the caller (can_create).
func (s *Service) CreateAgentAutomation(ctx context.Context, ownerID string, in AgentAutomationInput) (AgentAutomation, error) {
	if in.Template != nil && in.Template.AgentConfig.GitHubCLI != nil {
		if err := s.RequireMissingKeyGrants(ctx, core.KeyWorkspaceSettingsManage); err != nil {
			return AgentAutomation{}, err
		}
	}
	workspaceID, err := s.AuthorizeWorkspaceTarget(ctx, core.RelCanCreate, ownerID, AgentAutomationAuditTarget)
	if err != nil {
		return AgentAutomation{}, err
	}
	if s.Automations == nil {
		return AgentAutomation{}, errAutomationsUnavailable()
	}
	caller, err := s.actingSubject(ctx, true)
	if err != nil {
		return AgentAutomation{}, err
	}
	if caller == "" {
		return AgentAutomation{}, core.ErrForbidden
	}
	if in.IfVersion != nil {
		return AgentAutomation{}, automationInvalid("ifVersion", "ifVersion applies to an update only")
	}
	if in.Name == nil {
		return AgentAutomation{}, automationInvalid("name", "an automation needs a name")
	}
	if in.Template == nil {
		return AgentAutomation{}, automationInvalid("template", "an automation needs a template")
	}
	app, err := s.requestingApp(ctx)
	if err != nil {
		return AgentAutomation{}, err
	}
	row := store.AgentAutomation{
		App: app,
		ID:  ids.New(ids.AgentAutomation), WorkspaceID: workspaceID, Name: *in.Name, Enabled: in.Enabled == nil || *in.Enabled,
		CreatedBy: caller, OverlapPolicy: automationOverlapSkip, NotifyEmail: store.AutomationNotifyOnFailure,
	}
	if err := validateAutomationName(row.Name); err != nil {
		return AgentAutomation{}, err
	}
	if err := applyAutomationNotifications(&row, in.Notifications); err != nil {
		return AgentAutomation{}, err
	}
	if err := applyAutomationOverlap(&row, in.OverlapPolicy); err != nil {
		return AgentAutomation{}, err
	}
	if err := s.applyAutomationDefinition(ctx, workspaceID, &row, in.Triggers, in.Template); err != nil {
		return AgentAutomation{}, err
	}
	if err := s.refuseGitHubCLIBinding(ctx, workspaceID, nil, in.Template.AgentConfig.GitHubCLI, CodeAutomationGitHubCLILocked, templateGitHubCLIField); err != nil {
		return AgentAutomation{}, err
	}
	if row.NextFireAt, err = s.nextFireFor(row); err != nil {
		return AgentAutomation{}, err
	}
	// The count check is advisory: two concurrent creates at 49 may both pass.
	if existing, err := s.Automations.CountAgentAutomations(ctx, workspaceID); err != nil {
		return AgentAutomation{}, err
	} else if existing >= maxWorkspaceAutomations {
		return AgentAutomation{}, core.NewConflictError(CodeAutomationLimit,
			fmt.Sprintf("a workspace holds at most %d automations", maxWorkspaceAutomations), map[string]any{"limit": maxWorkspaceAutomations})
	}
	created, err := s.Automations.CreateAgentAutomation(ctx, row)
	if errors.Is(err, store.ErrConflict) {
		return AgentAutomation{}, errAutomationConflict("the workspace already has an automation with this name")
	}
	if err != nil {
		return AgentAutomation{}, err
	}
	s.ObserveProductActivity(ctx, core.ProductActivity{WorkspaceID: workspaceID, ResourceID: created.ID, ResourceType: "agent_automation", EventType: "created"})
	return s.namedAutomation(ctx, created)
}

// UpdateAgentAutomation patches an automation. Only its creator may: a
// change to what runs would otherwise execute under another member's
// identity (ADR101 D4). Changing the triggers moves nextFireAt. A patch that
// leaves every editable field unchanged returns the current automation without
// bumping version or advancing updatedAt, after validating the input and
// checking ifVersion.
func (s *Service) UpdateAgentAutomation(ctx context.Context, ownerID, ref string, in AgentAutomationInput) (AgentAutomation, error) {
	row, workspaceID, err := s.scopeAutomation(ctx, ownerID, ref, core.RelCanCreate, AgentAutomationAuditTarget)
	if err != nil {
		return AgentAutomation{}, err
	}
	caller, owned, err := s.ownedByCaller(ctx, row.CreatedBy)
	if err != nil {
		return AgentAutomation{}, err
	}
	if !owned {
		return AgentAutomation{}, errAutomationNotCreator()
	}
	before := row
	row.CreatedBy = caller
	if row.App, err = s.requestingApp(ctx); err != nil {
		return AgentAutomation{}, err
	}
	version := row.Version
	if in.IfVersion != nil {
		version = *in.IfVersion
	}
	wasEnabled := row.Enabled
	if in.Name != nil {
		if err := validateAutomationName(*in.Name); err != nil {
			return AgentAutomation{}, err
		}
		row.Name = *in.Name
	}
	if in.Enabled != nil {
		if *in.Enabled && row.PausedReason != "" {
			return AgentAutomation{}, core.NewConflictError(CodeAutomationPaused,
				"the automation is paused ("+row.PausedReason+"); resume it instead", map[string]any{"pausedReason": row.PausedReason})
		}
		row.Enabled = *in.Enabled
	}
	if err := applyAutomationNotifications(&row, in.Notifications); err != nil {
		return AgentAutomation{}, err
	}
	if err := applyAutomationOverlap(&row, in.OverlapPolicy); err != nil {
		return AgentAutomation{}, err
	}
	triggersChanged := false
	templateChanged := false
	if in.Triggers != nil || in.Template != nil {
		cur, err := automationView(before)
		if err != nil {
			return AgentAutomation{}, err
		}
		beforeTriggers, err := json.Marshal(cur.Triggers)
		if err != nil {
			return AgentAutomation{}, err
		}
		beforeTemplate, err := json.Marshal(cur.Template)
		if err != nil {
			return AgentAutomation{}, err
		}
		triggers, template := in.Triggers, in.Template
		if triggers == nil {
			triggers = cur.Triggers
		}
		if template == nil {
			template = &cur.Template
		}
		if !sameBinding(cur.Template.AgentConfig.GitHubCLI, template.AgentConfig.GitHubCLI) {
			if err := s.RequireMissingKeyGrants(ctx, core.KeyWorkspaceSettingsManage); err != nil {
				return AgentAutomation{}, err
			}
		}
		if err := s.applyAutomationDefinition(ctx, workspaceID, &row, triggers, template); err != nil {
			return AgentAutomation{}, err
		}
		// Only a change of the binding is checked, so a creator's save that
		// keeps the stored one keeps it (w10/m561, w10/044).
		if err := s.refuseGitHubCLIBinding(ctx, workspaceID, cur.Template.AgentConfig.GitHubCLI, template.AgentConfig.GitHubCLI, CodeAutomationGitHubCLILocked, templateGitHubCLIField); err != nil {
			return AgentAutomation{}, err
		}
		triggersChanged = !bytes.Equal(beforeTriggers, row.Triggers)
		templateChanged = !bytes.Equal(beforeTemplate, row.Template)
	}
	switch {
	case !row.Enabled:
		row.NextFireAt = nil
	case triggersChanged || !wasEnabled || row.NextFireAt == nil:
		if row.NextFireAt, err = s.nextFireFor(row); err != nil {
			return AgentAutomation{}, err
		}
	}
	if !triggersChanged && !templateChanged && automationScalarUnchanged(before, row) {
		if in.IfVersion != nil && *in.IfVersion != before.Version {
			return AgentAutomation{}, errAutomationConflict("the automation changed since that version; read it again")
		}
		return s.namedAutomation(ctx, before)
	}
	updated, err := s.Automations.UpdateAgentAutomation(ctx, row, version)
	return s.automationResult(ctx, updated, err, ref)
}

func automationScalarUnchanged(before, after store.AgentAutomation) bool {
	return after.Name == before.Name &&
		after.Enabled == before.Enabled &&
		after.CreatedBy == before.CreatedBy &&
		after.NotifyEmail == before.NotifyEmail &&
		after.NotifyIncludeFinalResponse == before.NotifyIncludeFinalResponse &&
		after.OverlapPolicy == before.OverlapPolicy &&
		sameOptionalTime(before.NextFireAt, after.NextFireAt)
}

func sameOptionalTime(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Equal(*b)
}

// DeleteAgentAutomation removes an automation and its run history; the
// sessions it started stay. The creator or a workspace admin may.
func (s *Service) DeleteAgentAutomation(ctx context.Context, ownerID, ref string) error {
	row, _, err := s.scopeAutomationManaged(ctx, ownerID, ref)
	if err != nil {
		return err
	}
	if err := s.Automations.DeleteAgentAutomation(ctx, row.ID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return errAutomationNotFound()
		}
		return err
	}
	return nil
}

// PauseAgentAutomation stops an automation firing (the creator or an admin).
// A manual pause carries no pausedReason: it is a disabled automation. Pausing
// an already-paused or disabled automation changes nothing: it preserves
// version, updatedAt, and any platform pause metadata.
func (s *Service) PauseAgentAutomation(ctx context.Context, ownerID, ref string) (AgentAutomation, error) {
	row, _, err := s.scopeAutomationManaged(ctx, ownerID, ref)
	if err != nil {
		return AgentAutomation{}, err
	}
	if !row.Enabled {
		return s.namedAutomation(ctx, row)
	}
	updated, err := s.Automations.SetAgentAutomationPaused(ctx, row.ID, true, "")
	return s.automationResult(ctx, updated, err, ref)
}

// ResumeAgentAutomation re-enables an automation (the creator or an admin):
// it clears the pause reason and the failure count and sets nextFireAt to the
// schedule's next fire from now. The template is validated again first, so a
// template_invalid pause is not undone for a template that still fails. A
// schedule with no future fire (a past once) is refused. Resuming an
// already-enabled automation changes nothing: it preserves version,
// updatedAt, nextFireAt, and any failure counters (the resume tool is
// annotated idempotent, mirroring PauseAgentAutomation above).
func (s *Service) ResumeAgentAutomation(ctx context.Context, ownerID, ref string) (AgentAutomation, error) {
	row, workspaceID, err := s.scopeAutomationManaged(ctx, ownerID, ref)
	if err != nil {
		return AgentAutomation{}, err
	}
	if row.Enabled {
		return s.namedAutomation(ctx, row)
	}
	app, err := s.requestingApp(ctx)
	if err != nil {
		return AgentAutomation{}, err
	}
	return s.reactivate(ctx, workspaceID, row, "", app, ref)
}

// TakeOverAgentAutomation makes the calling admin (can_manage) the creator of
// an automation and validates its template under the workspace as the admin
// sees it (ADR101 D4). A creator_lost_access pause is resumed in the same
// call, since the cause is gone; a failed validation refuses the whole
// take-over and changes nothing. Any other pause or a manual pause stays: use
// resume. Taking over an automation the caller already creates changes
// nothing: it preserves version, updatedAt and nextFireAt, as the pause and
// resume no-ops do (the take-over tool is annotated idempotent).
func (s *Service) TakeOverAgentAutomation(ctx context.Context, ownerID, ref string) (AgentAutomation, error) {
	if err := s.RequireMissingKeyGrants(ctx, core.KeyAgentsManage, core.KeyWorkspaceSettingsManage); err != nil {
		return AgentAutomation{}, err
	}
	row, workspaceID, err := s.scopeAutomation(ctx, ownerID, ref, core.RelCanManage, AgentAutomationAuditTarget)
	if err != nil {
		return AgentAutomation{}, err
	}
	caller, err := s.actingSubject(ctx, true)
	if err != nil {
		return AgentAutomation{}, err
	}
	if caller == "" {
		return AgentAutomation{}, core.ErrForbidden
	}
	app, err := s.requestingApp(ctx)
	if err != nil {
		return AgentAutomation{}, err
	}
	if row.PausedReason == AutomationPausedCreatorLostAccess {
		return s.reactivate(ctx, workspaceID, row, caller, app, ref)
	}
	if row.CreatedBy == caller {
		return s.namedAutomation(ctx, row)
	}
	view, err := automationView(row)
	if err != nil {
		return AgentAutomation{}, err
	}
	if _, err := s.validateAutomationTemplate(ctx, workspaceID, view.Template); err != nil {
		return AgentAutomation{}, err
	}
	row.CreatedBy, row.App = caller, app
	if row.Enabled {
		if row.NextFireAt, err = s.nextFireFor(row); err != nil {
			return AgentAutomation{}, err
		}
	}
	updated, err := s.Automations.UpdateAgentAutomation(ctx, row, row.Version)
	return s.automationResult(ctx, updated, err, ref)
}

// reactivate validates row, clears its pause and writes the new nextFireAt
// (and createdBy when taking over a creator_lost_access pause) in one atomic
// version-checked update that records app as what set the automation up.
func (s *Service) reactivate(ctx context.Context, workspaceID string, row store.AgentAutomation, createdBy string, app *store.AutomationApp, ref string) (AgentAutomation, error) {
	if err := s.validateStoredAutomation(ctx, workspaceID, row); err != nil {
		return AgentAutomation{}, err
	}
	row.Enabled = true
	next, err := s.nextFireFor(row)
	if err != nil {
		return AgentAutomation{}, err
	}
	resumed, err := s.Automations.ResumeAgentAutomation(ctx, row.ID, row.WorkspaceID, row.Version, createdBy, app, *next)
	return s.automationResult(ctx, resumed, err, ref)
}

func (s *Service) automationResult(ctx context.Context, row store.AgentAutomation, err error, ref string) (AgentAutomation, error) {
	switch {
	case errors.Is(err, store.ErrAgentAutomationVersion):
		return AgentAutomation{}, errAutomationConflict("the automation changed since that version; read it again")
	case errors.Is(err, store.ErrConflict):
		return AgentAutomation{}, errAutomationConflict("the workspace already has an automation with this name")
	case errors.Is(err, store.ErrNotFound):
		return AgentAutomation{}, errAutomationNotFound()
	case err != nil:
		return AgentAutomation{}, err
	}
	return s.namedAutomation(ctx, row)
}

// namedAutomation is automationView with its creator named as a usr- id
// (w9/m1018). The scheduler and the edit paths read the stored subject.
func (s *Service) namedAutomation(ctx context.Context, row store.AgentAutomation) (AgentAutomation, error) {
	view, err := automationView(row)
	if err != nil {
		return AgentAutomation{}, err
	}
	return view, s.namePeople(ctx, &view.CreatedBy)
}

// refuseAutomationInput answers an input the GraphQL adapter could not read
// once the caller is authorized for the verb it was sent to, as that verb
// authorizes: a caller with no access reads that refusal and its denied audit
// row, never how to shape the input (w34-routine/389). An empty ref is a
// create.
func (s *Service) refuseAutomationInput(ctx context.Context, ownerID, ref string, refusal error) error {
	var err error
	if ref == "" {
		_, err = s.AuthorizeWorkspaceTarget(core.WithAuditVerb(ctx, "agentsessions.CreateAgentAutomation"), core.RelCanCreate, ownerID, AgentAutomationAuditTarget)
	} else {
		_, _, err = s.scopeAutomation(core.WithAuditVerb(ctx, "agentsessions.UpdateAgentAutomation"), ownerID, ref, core.RelCanCreate, AgentAutomationAuditTarget)
	}
	if err != nil {
		return err
	}
	return refusal
}

// scopeAutomation authorizes relation on the workspace owning ref and loads
// the automation, as scopeSkill does: an aut- id finds its workspace from the
// row, a name is looked up in ownerID (or the caller's workspace), and an
// automation of another workspace reads as not found. It returns the
// authorized workspace id.
func (s *Service) scopeAutomation(ctx context.Context, ownerID, ref, relation, target string) (store.AgentAutomation, string, error) {
	var row store.AgentAutomation
	var owner core.ResourceOwner
	if s.Automations != nil && isAutomationID(ref) {
		owner = func(ctx context.Context) ([]string, error) {
			var err error
			row, err = s.Automations.GetAgentAutomation(ctx, ref)
			return store.OwnerWorkspaces(row.WorkspaceID, err)
		}
	}
	ctx, err := s.ScopeByID(ctx, ownerID, owner)
	if err != nil {
		return store.AgentAutomation{}, "", err
	}
	workspaceID, err := s.AuthorizeWorkspaceTarget(ctx, relation, ownerID, target)
	if err != nil {
		return store.AgentAutomation{}, "", err
	}
	if s.Automations == nil {
		return store.AgentAutomation{}, "", errAutomationsUnavailable()
	}
	switch {
	case isAutomationID(ref):
		if row.ID == "" {
			row, err = s.Automations.GetAgentAutomation(ctx, ref)
		}
	case validAutomationName(ref):
		row, err = s.Automations.GetAgentAutomationByName(ctx, workspaceID, ref)
	default:
		return store.AgentAutomation{}, "", errAutomationNotFound()
	}
	if errors.Is(err, store.ErrNotFound) || (err == nil && row.WorkspaceID != workspaceID) {
		return store.AgentAutomation{}, "", errAutomationNotFound()
	}
	return row, workspaceID, err
}

// scopeAutomationManaged is scopeAutomation for pause, resume and delete: the
// creator (who must still be able to create sessions) or a workspace admin.
func (s *Service) scopeAutomationManaged(ctx context.Context, ownerID, ref string) (store.AgentAutomation, string, error) {
	row, workspaceID, err := s.scopeAutomation(ctx, ownerID, ref, core.RelCanCreate, AgentAutomationAuditTarget)
	if err != nil {
		return store.AgentAutomation{}, "", err
	}
	_, owned, err := s.ownedByCaller(ctx, row.CreatedBy)
	if err != nil {
		return store.AgentAutomation{}, "", err
	}
	if !owned {
		if err := s.RequireMissingKeyGrants(ctx, core.KeyWorkspaceSettingsManage); err != nil {
			return store.AgentAutomation{}, "", err
		}
		if _, err := s.AuthorizeWorkspaceTarget(ctx, core.RelCanManage, workspaceID, AgentAutomationAuditTarget); err != nil {
			return store.AgentAutomation{}, "", err
		}
	}
	return row, workspaceID, nil
}

func validAutomationName(name string) bool { return validSkillName(name) }

func validateAutomationName(name string) error {
	if !validAutomationName(name) {
		return automationInvalid("name", fmt.Sprintf("an automation name is lowercase letters, digits and single hyphens, at most %d characters", maxSkillNameLen))
	}
	return nil
}

// applyAutomationDefinition validates triggers and template and stores their
// normalized JSON on row.
func (s *Service) applyAutomationDefinition(ctx context.Context, workspaceID string, row *store.AgentAutomation, triggers []AutomationTrigger, template *AutomationTemplate) error {
	normalized, err := validateAutomationTriggers(triggers, s.Now())
	if err != nil {
		return err
	}
	tpl, err := s.validateAutomationTemplate(ctx, workspaceID, *template)
	if err != nil {
		return err
	}
	if row.Triggers, err = json.Marshal(normalized); err != nil {
		return err
	}
	row.Template, err = json.Marshal(tpl)
	return err
}

// validateAutomationTriggers enforces phase 1 (exactly one schedule trigger)
// and returns the triggers with the schedule normalized.
func validateAutomationTriggers(in []AutomationTrigger, now time.Time) ([]AutomationTrigger, error) {
	if len(in) != 1 {
		return nil, automationInvalid("triggers", "an automation has exactly one trigger")
	}
	if in[0].Type != automationTriggerSchedule || in[0].Schedule == nil {
		return nil, automationInvalid("triggers", `the trigger must be {"type":"schedule","schedule":{...}}`)
	}
	sched, err := in[0].Schedule.Normalize()
	if err != nil {
		return nil, err
	}
	if err := sched.Validate(now); err != nil {
		return nil, err
	}
	return []AutomationTrigger{{Type: automationTriggerSchedule, Schedule: &sched}}, nil
}

// validateAutomationTemplate runs the checks a manual session create runs
// before it persists anything (validateCreateInput, resolveCreateModel,
// parseSessionCeiling, requireRepoConnected) against workspaceID, and adds
// the ADR101 D7 rule that a platform-metered template carries maxSpendUSD. It
// returns the template with the create-time normalization (agent name, repo,
// branch, title, tags) applied; the workspace-dependent model resolution is
// not stored, so a later change of the workspace environment still applies at
// fire time.
func (s *Service) validateAutomationTemplate(ctx context.Context, workspaceID string, t AutomationTemplate) (AutomationTemplate, error) {
	// The session create's own message names its body's fields
	// (agentConfig.task); a template keeps the task at its top level, so the
	// refusal names the template's, with the code a manual create answers.
	if strings.TrimSpace(t.Task) == "" || strings.TrimSpace(t.AgentConfig.Agent) == "" {
		return AutomationTemplate{}, core.NewBadRequestError("AGENT_SESSION_INPUT_INVALID",
			"template.task and template.agentConfig.agent are required",
			map[string]any{"field": "template"})
	}
	if t.invalid != nil {
		return AutomationTemplate{}, t.invalid
	}
	req := CreateRequest{
		OwnerID: workspaceID, Repo: optional(t.Repo), Branch: t.Branch,
		AgentConfig:     AgentConfig{Agent: t.AgentConfig.Agent, Model: t.AgentConfig.Model, Task: t.Task, Template: t.AgentConfig.Template},
		EgressAllowlist: t.EgressAllowlist, Title: t.Title, Tags: t.Tags,
		OutputSchema: t.OutputSchema, OutputRequired: t.OutputRequired, MaxSpendUSD: t.MaxSpendUSD,
		SessionSecretsInput: SessionSecretsInput{SecretNames: t.SecretNames}, Skills: t.Skills,
	}
	if _, err := s.validateCreateInput(&req); err != nil {
		return AutomationTemplate{}, err
	}
	out := t
	out.Repo, out.Branch, out.Title, out.Tags = deref(req.Repo), req.Branch, req.Title, req.Tags
	out.AgentConfig = AutomationAgentConfig{Agent: req.AgentConfig.Agent, Model: req.AgentConfig.Model, Template: req.AgentConfig.Template, GitHubCLI: t.AgentConfig.GitHubCLI}

	env, _, err := s.resolveCreateModel(ctx, workspaceID, &req)
	if err != nil {
		return AutomationTemplate{}, err
	}
	metered := agentsession.PlatformRouteMeters(req.AgentConfig.Agent, env.ModelKeySet())
	if metered && t.MaxSpendUSD == nil {
		return AutomationTemplate{}, core.NewBadRequestError(CodeAutomationSpendLimitNeeded,
			"a template on the platform model needs maxSpendUSD: a recurring run with no spend ceiling is refused",
			map[string]any{"field": "template.maxSpendUSD"})
	}
	if _, err := parseSessionCeiling(t.MaxSpendUSD, metered); err != nil {
		return AutomationTemplate{}, err
	}
	if err := s.requireRepoConnected(ctx, workspaceID, out.Repo); err != nil {
		return AutomationTemplate{}, err
	}
	return out, nil
}

// validateStoredAutomation re-runs the save-time validation on a stored row
// (resume, take-over): the schedule must still have a future fire and the
// template must still pass under the workspace as it is now.
func (s *Service) validateStoredAutomation(ctx context.Context, workspaceID string, row store.AgentAutomation) error {
	view, err := automationView(row)
	if err != nil {
		return err
	}
	if _, err := validateAutomationTriggers(view.Triggers, s.Now()); err != nil {
		return err
	}
	_, err = s.validateAutomationTemplate(ctx, workspaceID, view.Template)
	return err
}

// nextFireFor is the schedule's first fire after now for an enabled row, nil
// for a disabled one.
func (s *Service) nextFireFor(row store.AgentAutomation) (*time.Time, error) {
	if !row.Enabled {
		return nil, nil
	}
	var triggers []AutomationTrigger
	if err := json.Unmarshal(row.Triggers, &triggers); err != nil || len(triggers) != 1 || triggers[0].Schedule == nil {
		return nil, automationInvalid("triggers", "an automation has exactly one schedule trigger")
	}
	next, ok := triggers[0].Schedule.Next(s.Now())
	if !ok {
		return nil, core.NewBadRequestError(CodeAutomationSchedulePast, "the schedule has no future fire", map[string]any{"field": "triggers"})
	}
	return &next, nil
}
