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
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// fakeAutomations is the agent_automations table: unique names per
// workspace, version-checked updates, newest-first paging.
type fakeAutomations struct {
	// The scheduler-side methods are not faked here: calling one panics.
	AutomationStore
	mu   sync.Mutex
	seq  int
	rows map[string]store.AgentAutomation
}

func newFakeAutomations() *fakeAutomations {
	return &fakeAutomations{rows: map[string]store.AgentAutomation{}}
}

func (f *fakeAutomations) CreateAgentAutomation(_ context.Context, in store.AgentAutomation) (store.AgentAutomation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, row := range f.rows {
		if row.WorkspaceID == in.WorkspaceID && row.Name == in.Name {
			return store.AgentAutomation{}, store.ErrConflict
		}
	}
	f.seq++
	in.Version, in.CreatedAt, in.UpdatedAt = 1, time.Unix(int64(1000+f.seq), 0), time.Now()
	f.rows[in.ID] = in
	return in, nil
}

func (f *fakeAutomations) GetAgentAutomation(_ context.Context, id string) (store.AgentAutomation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	row, ok := f.rows[id]
	if !ok {
		return store.AgentAutomation{}, store.ErrNotFound
	}
	return row, nil
}

func (f *fakeAutomations) GetAgentAutomationByName(_ context.Context, ws, name string) (store.AgentAutomation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, row := range f.rows {
		if row.WorkspaceID == ws && row.Name == name {
			return row, nil
		}
	}
	return store.AgentAutomation{}, store.ErrNotFound
}

func (f *fakeAutomations) ListAgentAutomations(_ context.Context, ws, createdBy, cursor string, limit int) ([]store.AgentAutomation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []store.AgentAutomation
	for _, row := range f.rows {
		if row.WorkspaceID == ws && (createdBy == "" || row.CreatedBy == createdBy) {
			out = append(out, row)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	if cursor != "" {
		i := slices.IndexFunc(out, func(r store.AgentAutomation) bool { return r.ID == cursor })
		out = out[i+1:]
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (f *fakeAutomations) CountAgentAutomations(_ context.Context, ws string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, row := range f.rows {
		if row.WorkspaceID == ws {
			n++
		}
	}
	return n, nil
}

func (f *fakeAutomations) UpdateAgentAutomation(_ context.Context, in store.AgentAutomation, ifVersion int) (store.AgentAutomation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	cur, ok := f.rows[in.ID]
	if !ok || cur.WorkspaceID != in.WorkspaceID {
		return store.AgentAutomation{}, store.ErrNotFound
	}
	if cur.Version != ifVersion {
		return store.AgentAutomation{}, store.ErrAgentAutomationVersion
	}
	for _, row := range f.rows {
		if row.ID != in.ID && row.WorkspaceID == in.WorkspaceID && row.Name == in.Name {
			return store.AgentAutomation{}, store.ErrConflict
		}
	}
	cur.Name, cur.Enabled, cur.Triggers, cur.Template, cur.NextFireAt = in.Name, in.Enabled, in.Triggers, in.Template, in.NextFireAt
	cur.NotifyEmail, cur.NotifyIncludeFinalResponse, cur.App = in.NotifyEmail, in.NotifyIncludeFinalResponse, in.App
	if in.OverlapPolicy != "" {
		cur.OverlapPolicy = in.OverlapPolicy
	}
	if in.CreatedBy != "" {
		cur.CreatedBy = in.CreatedBy
	}
	cur.Version++
	cur.UpdatedAt = nextFakeUpdatedAt(cur.UpdatedAt)
	f.rows[in.ID] = cur
	return cur, nil
}

func nextFakeUpdatedAt(prev time.Time) time.Time {
	now := time.Now()
	if !now.After(prev) {
		return prev.Add(time.Microsecond)
	}
	return now
}

func (f *fakeAutomations) DeleteAgentAutomation(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.rows[id]; !ok {
		return store.ErrNotFound
	}
	delete(f.rows, id)
	return nil
}

func (f *fakeAutomations) SetAgentAutomationPaused(_ context.Context, id string, paused bool, reason string) (store.AgentAutomation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	cur, ok := f.rows[id]
	if !ok {
		return store.AgentAutomation{}, store.ErrNotFound
	}
	if paused && reason == "" && !cur.Enabled {
		return cur, nil
	}
	cur.Enabled, cur.PausedReason = !paused, ""
	if paused {
		cur.PausedReason = reason
		cur.NextFireAt = nil
		if reason == "" {
			cur.PausedAt = nil
			cur.PauseNotifiedAt = nil
		} else if cur.PausedAt == nil {
			now := time.Now()
			cur.PausedAt = &now
			cur.PauseNotifiedAt = nil
		}
	} else {
		cur.PausedAt = nil
		cur.PauseNotifiedAt = nil
		cur.ConsecutiveFailures = 0
		cur.NotifyFailureStreak = 0
	}
	cur.Version++
	cur.UpdatedAt = nextFakeUpdatedAt(cur.UpdatedAt)
	f.rows[id] = cur
	return cur, nil
}

func (f *fakeAutomations) ResumeAgentAutomation(_ context.Context, id, ws string, ifVersion int, createdBy string, app *store.AutomationApp, nextFireAt time.Time) (store.AgentAutomation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if nextFireAt.IsZero() {
		return store.AgentAutomation{}, store.ErrInvalid
	}
	cur, ok := f.rows[id]
	if !ok || cur.WorkspaceID != ws {
		return store.AgentAutomation{}, store.ErrNotFound
	}
	if cur.Version != ifVersion {
		return store.AgentAutomation{}, store.ErrAgentAutomationVersion
	}
	t := nextFireAt
	cur.Enabled = true
	cur.PausedReason = ""
	cur.PausedAt = nil
	cur.PauseNotifiedAt = nil
	cur.ConsecutiveFailures = 0
	cur.NotifyFailureStreak = 0
	if createdBy != "" {
		cur.CreatedBy = createdBy
	}
	cur.NextFireAt, cur.App = &t, app
	cur.Version++
	cur.UpdatedAt = nextFakeUpdatedAt(cur.UpdatedAt)
	f.rows[id] = cur
	return cur, nil
}

func automationTestService(ws string, automations AutomationStore) (*Service, *auditCapture) {
	svc := environmentService(ws, newFakeEnvironments())
	svc.Authz = roleChecker{workspace: ws, roles: map[string]string{
		"admin": "admin", "dev": "developer", "dev2": "developer", "viewer": "viewer",
	}}
	audit := &auditCapture{}
	svc.Audit = audit
	svc.Automations = automations
	// A fixed instant, not the wall clock: schedules, "past" checks and
	// nextFireAt all read it, so no test depends on when it runs.
	svc.Clock = func() time.Time { return automationTestNow }
	return svc, audit
}

// automationTestNow is the instant every automationTestService reads.
var automationTestNow = time.Date(2026, time.November, 7, 10, 0, 0, 0, time.UTC)

func validAutomationTemplate() *AutomationTemplate {
	return &AutomationTemplate{
		Task: "update the dependencies", Repo: "bex-co/example",
		AgentConfig: AutomationAgentConfig{Agent: "codex", Model: "gpt-5"},
	}
}

func dailyTrigger(at string) []AutomationTrigger {
	return []AutomationTrigger{{Type: "schedule", Schedule: &AutomationSchedule{Frequency: "day", At: at, Timezone: "Europe/Berlin"}}}
}

func automationInput(name string) AgentAutomationInput {
	return AgentAutomationInput{Name: str(name), Triggers: dailyTrigger("09:00"), Template: validAutomationTemplate()}
}

func TestAutomationAuthorizationAndLifecycle(t *testing.T) {
	exerciseAutomationAuthorization(t, func() (*Service, *auditCapture, string) {
		svc, audit := automationTestService("tea-a", newFakeAutomations())
		return svc, audit, "tea-a"
	})
}

func exerciseAutomationAuthorization(t *testing.T, build func() (*Service, *auditCapture, string)) {
	t.Helper()
	svc, audit, ws := build()
	devCtx, otherCtx, adminCtx, viewerCtx := caller("dev"), caller("dev2"), caller("admin"), caller("viewer")

	if _, err := svc.CreateAgentAutomation(viewerCtx, ws, automationInput("nightly")); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("a viewer created an automation: %v", err)
	}
	if _, err := svc.AgentAutomations(viewerCtx, ws, false, "", 0); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("a viewer listed automations: %v", err)
	}

	created, err := svc.CreateAgentAutomation(devCtx, ws, automationInput("nightly"))
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if !strings.HasPrefix(created.ID, "aut-") || created.CreatedBy != "dev" || !created.Enabled || created.Version != 1 ||
		created.OverlapPolicy != "skip" || created.NextFireAt == nil || !created.NextFireAt.After(automationTestNow) ||
		len(created.Triggers) != 1 || created.Template.AgentConfig.Agent != "codex" {
		t.Fatalf("created = %+v", created)
	}

	// Another developer lists, reads, but cannot change it.
	if got, err := svc.AgentAutomation(otherCtx, ws, "nightly"); err != nil || got.ID != created.ID {
		t.Fatalf("get by name = %+v, %v", got, err)
	}
	_, err = svc.UpdateAgentAutomation(otherCtx, ws, created.ID, AgentAutomationInput{Name: str("renamed")})
	if !isCode(err, CodeAutomationNotCreator) || !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("non-creator update = %v, want %s (403)", err, CodeAutomationNotCreator)
	}
	// Not even an admin edits another member's template or triggers.
	if _, err = svc.UpdateAgentAutomation(adminCtx, ws, created.ID, AgentAutomationInput{Template: validAutomationTemplate()}); !isCode(err, CodeAutomationNotCreator) {
		t.Fatalf("admin update = %v, want %s", err, CodeAutomationNotCreator)
	}
	// A non-creator developer cannot pause or delete either.
	if _, err = svc.PauseAgentAutomation(otherCtx, ws, created.ID); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("non-creator pause = %v", err)
	}
	if err = svc.DeleteAgentAutomation(otherCtx, ws, created.ID); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("non-creator delete = %v", err)
	}
	if _, err = svc.TakeOverAgentAutomation(devCtx, ws, created.ID); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("developer take-over = %v", err)
	}

	// The creator may pause and resume their own; pause clears nextFireAt and
	// resume moves nextFireAt in a single +1 version bump.
	paused, err := svc.PauseAgentAutomation(devCtx, ws, created.ID)
	if err != nil || paused.Enabled || paused.NextFireAt != nil || paused.Version != 2 {
		t.Fatalf("creator pause = %+v, %v", paused, err)
	}
	// An admin may pause, resume and delete anyone's.
	resumed, err := svc.ResumeAgentAutomation(adminCtx, ws, "nightly")
	if err != nil || !resumed.Enabled || resumed.PausedReason != "" || resumed.NextFireAt == nil || resumed.Version != 3 {
		t.Fatalf("admin resume = %+v, %v", resumed, err)
	}
	if resumed.CreatedBy != "dev" {
		t.Fatalf("resume changed the creator to %q", resumed.CreatedBy)
	}
	if paused, err = svc.PauseAgentAutomation(adminCtx, ws, created.ID); err != nil || paused.Enabled || paused.NextFireAt != nil || paused.Version != 4 {
		t.Fatalf("admin pause = %+v, %v", paused, err)
	}

	// Take-over: admin only, sets createdBy and keeps the template.
	taken, err := svc.TakeOverAgentAutomation(adminCtx, ws, created.ID)
	if err != nil || taken.CreatedBy != "admin" || taken.Template.Task != created.Template.Task || taken.Version != 5 {
		t.Fatalf("take-over = %+v, %v", taken, err)
	}
	if taken.Enabled {
		t.Fatal("a take-over resumed a manually paused automation")
	}
	// The previous creator is now a stranger to it.
	if _, err = svc.UpdateAgentAutomation(devCtx, ws, created.ID, AgentAutomationInput{Name: str("x")}); !isCode(err, CodeAutomationNotCreator) {
		t.Fatalf("old creator update = %v", err)
	}
	if updated, err := svc.UpdateAgentAutomation(adminCtx, ws, created.ID, AgentAutomationInput{Name: str("weekly")}); err != nil || updated.Name != "weekly" {
		t.Fatalf("new creator update = %+v, %v", updated, err)
	}
	if err = svc.DeleteAgentAutomation(adminCtx, ws, created.ID); err != nil {
		t.Fatalf("admin delete: %v", err)
	}
	if _, err = svc.AgentAutomation(adminCtx, ws, created.ID); !isCode(err, CodeAutomationNotFound) {
		t.Fatalf("get after delete = %v", err)
	}

	// Every write left an audit event against the automation target.
	writes := 0
	for _, ev := range audit.events {
		if ev.Target == AgentAutomationAuditTarget && ev.Outcome == core.AuditAllowed {
			writes++
		}
	}
	denied := 0
	for _, ev := range audit.events {
		if ev.Target == AgentAutomationAuditTarget && ev.Outcome == core.AuditDenied {
			denied++
		}
	}
	if writes < 8 || denied < 2 {
		t.Fatalf("audit: %d allowed, %d denied automation events in %s", writes, denied, audit.dump())
	}
	verbs := map[string]bool{}
	for _, ev := range audit.events {
		verbs[ev.Verb] = true
	}
	for _, verb := range []string{"CreateAgentAutomation", "UpdateAgentAutomation", "PauseAgentAutomation", "ResumeAgentAutomation", "TakeOverAgentAutomation", "DeleteAgentAutomation"} {
		found := false
		for v := range verbs {
			found = found || strings.HasSuffix(v, verb)
		}
		if !found {
			t.Errorf("no audit event for %s: %v", verb, verbs)
		}
	}
}

func TestAutomationTriggerAndTemplateValidation(t *testing.T) {
	svc, _ := automationTestService("tea-a", newFakeAutomations())
	ctx := caller("dev")
	create := func(mutate func(*AgentAutomationInput)) error {
		in := automationInput("auto-" + ids.New(ids.AgentAutomation))
		mutate(&in)
		_, err := svc.CreateAgentAutomation(ctx, "tea-a", in)
		return err
	}
	for name, mutate := range map[string]func(*AgentAutomationInput){
		"no triggers":  func(in *AgentAutomationInput) { in.Triggers = nil },
		"two triggers": func(in *AgentAutomationInput) { in.Triggers = append(dailyTrigger("09:00"), dailyTrigger("10:00")...) },
		"wrong type":   func(in *AgentAutomationInput) { in.Triggers[0].Type = "webhook" },
		"no schedule":  func(in *AgentAutomationInput) { in.Triggers[0].Schedule = nil },
		"no template":  func(in *AgentAutomationInput) { in.Template = nil },
		"bad name":     func(in *AgentAutomationInput) { in.Name = str("Not A Slug") },
		"ifVersion":    func(in *AgentAutomationInput) { in.IfVersion = ptr(1) },
	} {
		if err := create(mutate); !isCode(err, CodeAutomationInvalid) {
			t.Errorf("%s = %v, want %s", name, err, CodeAutomationInvalid)
		}
	}
	if err := create(func(in *AgentAutomationInput) { in.Triggers[0].Schedule.Timezone = "" }); !isCode(err, CodeAutomationScheduleInvalid) {
		t.Errorf("no timezone = %v", err)
	}
	if err := create(func(in *AgentAutomationInput) {
		in.Triggers = []AutomationTrigger{{Type: "schedule", Schedule: &AutomationSchedule{Frequency: "custom", Cron: "* * * * *", Timezone: "UTC"}}}
	}); !isCode(err, CodeAutomationScheduleTooFrequent) {
		t.Errorf("every minute = %v", err)
	}
	past := automationTestNow.Add(-time.Hour)
	if err := create(func(in *AgentAutomationInput) {
		in.Triggers = []AutomationTrigger{{Type: "schedule", Schedule: &AutomationSchedule{Frequency: "once", RunAt: &past, Timezone: "UTC"}}}
	}); !isCode(err, CodeAutomationSchedulePast) {
		t.Errorf("past once = %v", err)
	}

	// Unknown template fields never decode, so a template cannot carry
	// resumeSessionId, attachments or an idempotency key.
	for _, field := range []string{"resumeSessionId", "attachmentIds", "idempotencyKey", "approvalMode"} {
		var in AgentAutomationInput
		body := fmt.Sprintf(`{"name":"x","template":{"task":"t","%s":"v","agentConfig":{"agent":"codex"}}}`, field)
		if err := json.Unmarshal([]byte(body), &in); !isCode(err, CodeAutomationInvalid) {
			t.Errorf("template field %s decoded: %v", field, err)
		}
	}
}

// A template that a manual create refuses is refused on save with the same
// error code, because both run the same validation.
func TestAutomationTemplateFailsLikeManualCreate(t *testing.T) {
	svc, _, _, _ := fixture()
	svc.Automations = newFakeAutomations()
	ctx := caller("alice")
	cases := map[string]func(*AutomationTemplate){
		"bad repo":         func(tpl *AutomationTemplate) { tpl.Repo = "not a repo" },
		"bad model":        func(tpl *AutomationTemplate) { tpl.AgentConfig.Model = "bad model id" },
		"bad branch":       func(tpl *AutomationTemplate) { tpl.Branch = "main" },
		"bad secret name":  func(tpl *AutomationTemplate) { tpl.SecretNames = []string{"lower case!"} },
		"unknown agent":    func(tpl *AutomationTemplate) { tpl.AgentConfig.Agent = "nope" },
		"empty task":       func(tpl *AutomationTemplate) { tpl.Task = " " },
		"bad skill name":   func(tpl *AutomationTemplate) { tpl.Skills = []SkillInvocation{{Name: "Bad Name"}} },
		"bad egress":       func(tpl *AutomationTemplate) { tpl.EgressAllowlist = []string{"not a host!"} },
		"bad spend":        func(tpl *AutomationTemplate) { tpl.MaxSpendUSD = ptr(-1.0) },
		"spend unmetered":  func(tpl *AutomationTemplate) { tpl.MaxSpendUSD = ptr(5.0) },
		"bad output shape": func(tpl *AutomationTemplate) { tpl.OutputSchema = map[string]any{"type": 5} },
	}
	for name, mutate := range cases {
		tpl := validAutomationTemplate()
		tpl.Repo = "bex-co/example"
		mutate(tpl)
		in := createInput()
		in.Repo, in.Branch = optional(tpl.Repo), tpl.Branch
		in.AgentConfig = AgentConfig{Agent: tpl.AgentConfig.Agent, Model: tpl.AgentConfig.Model, Task: tpl.Task, ModelEndpoint: "https://api.openai.com/v1"}
		in.EgressAllowlist, in.Skills, in.MaxSpendUSD = tpl.EgressAllowlist, tpl.Skills, tpl.MaxSpendUSD
		in.SecretNames, in.OutputSchema = tpl.SecretNames, tpl.OutputSchema
		_, manual := svc.Create(ctx, in)
		_, auto := svc.CreateAgentAutomation(ctx, "tea-a", AgentAutomationInput{Name: str("t-" + strings.ReplaceAll(name, " ", "-")), Triggers: dailyTrigger("09:00"), Template: tpl})
		var want, got *core.CodedError
		if !errors.As(manual, &want) {
			t.Errorf("%s: manual create succeeded or is uncoded: %v", name, manual)
			continue
		}
		if !errors.As(auto, &got) || got.Code != want.Code {
			t.Errorf("%s: automation = %v, manual create = %v", name, auto, manual)
		}
	}
	// The valid template saves.
	if _, err := svc.CreateAgentAutomation(ctx, "tea-a", automationInput("valid")); err != nil {
		t.Fatalf("valid template: %v", err)
	}
}

// A template missing its task or agent is refused with the code a manual
// create answers, but the message names the template's own fields: the task
// sits at the template's top level, not in agentConfig as on a session.
func TestAutomationTemplateRequiredFieldsNameTheTemplate(t *testing.T) {
	svc, _ := automationTestService("tea-a", newFakeAutomations())
	for name, mutate := range map[string]func(*AutomationTemplate){
		"no task":  func(tpl *AutomationTemplate) { tpl.Task = " " },
		"no agent": func(tpl *AutomationTemplate) { tpl.AgentConfig.Agent = "" },
	} {
		in := automationInput("required-" + strings.ReplaceAll(name, " ", "-"))
		mutate(in.Template)
		_, err := svc.CreateAgentAutomation(caller("dev"), "tea-a", in)
		if !isCode(err, "AGENT_SESSION_INPUT_INVALID") || err.Error() != "template.task and template.agentConfig.agent are required" {
			t.Errorf("%s = %v", name, err)
		}
	}
}

func TestAutomationPlatformMeteredTemplateNeedsSpendCeiling(t *testing.T) {
	enablePlatformRoute(t)
	svc, _ := automationTestService("tea-a", newFakeAutomations())
	ctx := caller("dev")
	in := automationInput("metered")
	in.Template = &AutomationTemplate{Task: "triage", Repo: "bex-co/example", AgentConfig: AutomationAgentConfig{Agent: "claude"}}
	if _, err := svc.CreateAgentAutomation(ctx, "tea-a", in); !isCode(err, CodeAutomationSpendLimitNeeded) {
		t.Fatalf("metered without maxSpendUSD = %v, want %s", err, CodeAutomationSpendLimitNeeded)
	}
	in.Template.MaxSpendUSD = ptr(2.5)
	created, err := svc.CreateAgentAutomation(ctx, "tea-a", in)
	if err != nil {
		t.Fatalf("metered with maxSpendUSD: %v", err)
	}
	// Dropping the ceiling on update is refused too.
	noCeiling := *in.Template
	noCeiling.MaxSpendUSD = nil
	if _, err := svc.UpdateAgentAutomation(ctx, "tea-a", created.ID, AgentAutomationInput{Template: &noCeiling}); !isCode(err, CodeAutomationSpendLimitNeeded) {
		t.Fatalf("update dropping the ceiling = %v", err)
	}
}

func TestAutomationVersionNameAndLimit(t *testing.T) {
	f := newFakeAutomations()
	svc, _ := automationTestService("tea-a", f)
	ctx := caller("dev")
	a, err := svc.CreateAgentAutomation(ctx, "tea-a", automationInput("alpha"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.CreateAgentAutomation(ctx, "tea-a", automationInput("alpha")); !isCode(err, CodeAutomationConflict) || !errors.Is(err, core.ErrConflict) {
		t.Fatalf("duplicate name = %v, want %s (409)", err, CodeAutomationConflict)
	}
	b, err := svc.CreateAgentAutomation(ctx, "tea-a", automationInput("beta"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.UpdateAgentAutomation(ctx, "tea-a", b.ID, AgentAutomationInput{Name: str("alpha")}); !isCode(err, CodeAutomationConflict) {
		t.Fatalf("rename onto a taken name = %v", err)
	}
	updated, err := svc.UpdateAgentAutomation(ctx, "tea-a", a.ID, AgentAutomationInput{Name: str("gamma"), IfVersion: ptr(1)})
	if err != nil || updated.Version != 2 || updated.Name != "gamma" {
		t.Fatalf("update = %+v, %v", updated, err)
	}
	if _, err = svc.UpdateAgentAutomation(ctx, "tea-a", a.ID, AgentAutomationInput{Name: str("delta"), IfVersion: ptr(1)}); !isCode(err, CodeAutomationConflict) {
		t.Fatalf("stale ifVersion = %v, want %s", err, CodeAutomationConflict)
	}

	for i := 2; i < maxWorkspaceAutomations; i++ {
		if _, err = svc.CreateAgentAutomation(ctx, "tea-a", automationInput(fmt.Sprintf("auto-%d", i))); err != nil {
			t.Fatalf("create %d: %v", i, err)
		}
	}
	if n, _ := f.CountAgentAutomations(ctx, "tea-a"); n != maxWorkspaceAutomations {
		t.Fatalf("automations before the over-limit create = %d, want %d", n, maxWorkspaceAutomations)
	}
	if _, err = svc.CreateAgentAutomation(ctx, "tea-a", automationInput("one-too-many")); !isCode(err, CodeAutomationLimit) {
		t.Fatalf("over the limit = %v, want %s", err, CodeAutomationLimit)
	}
}

func TestAutomationNextFireAtMovesOnTriggerChangeAndResume(t *testing.T) {
	svc, _ := automationTestService("tea-a", newFakeAutomations())
	now := time.Date(2026, 11, 7, 10, 0, 0, 0, time.UTC)
	svc.Clock = func() time.Time { return now }
	ctx := caller("dev")
	created, err := svc.CreateAgentAutomation(ctx, "tea-a", automationInput("daily"))
	if err != nil {
		t.Fatal(err)
	}
	// 09:00 Berlin is 08:00 UTC; at 10:00 UTC on Nov 7 the next one is Nov 8.
	if want := time.Date(2026, 11, 8, 8, 0, 0, 0, time.UTC); created.NextFireAt == nil || !created.NextFireAt.Equal(want) {
		t.Fatalf("nextFireAt = %v, want %v", created.NextFireAt, want)
	}
	changed, err := svc.UpdateAgentAutomation(ctx, "tea-a", created.ID, AgentAutomationInput{Triggers: dailyTrigger("23:30")})
	if err != nil || !changed.NextFireAt.Equal(time.Date(2026, 11, 7, 22, 30, 0, 0, time.UTC)) {
		t.Fatalf("after trigger change = %+v, %v", changed, err)
	}
	if renamed, err := svc.UpdateAgentAutomation(ctx, "tea-a", created.ID, AgentAutomationInput{Name: str("renamed")}); err != nil || !renamed.NextFireAt.Equal(*changed.NextFireAt) {
		t.Fatalf("rename moved nextFireAt: %+v, %v", renamed, err)
	}
	if disabled, err := svc.UpdateAgentAutomation(ctx, "tea-a", created.ID, AgentAutomationInput{Enabled: ptr(false)}); err != nil || disabled.NextFireAt != nil || disabled.Enabled {
		t.Fatalf("disable = %+v, %v", disabled, err)
	}

	// A day passes while it is paused; resume computes from now and bumps version by 1.
	paused, err := svc.PauseAgentAutomation(ctx, "tea-a", created.ID)
	if err != nil || paused.NextFireAt != nil {
		t.Fatalf("pause = %+v, %v", paused, err)
	}
	now = now.Add(48 * time.Hour)
	resumed, err := svc.ResumeAgentAutomation(ctx, "tea-a", paused.ID)
	if err != nil || resumed.Version != paused.Version+1 || resumed.NextFireAt == nil || !resumed.NextFireAt.Equal(time.Date(2026, 11, 9, 22, 30, 0, 0, time.UTC)) {
		t.Fatalf("resume = %+v, %v (paused version %d)", resumed, err, paused.Version)
	}

	// A paused automation cannot be re-enabled through update.
	store := svc.Automations.(*fakeAutomations)
	if _, err = store.SetAgentAutomationPaused(context.Background(), created.ID, true, AutomationPausedRepeatedFailures); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.UpdateAgentAutomation(ctx, "tea-a", created.ID, AgentAutomationInput{Enabled: ptr(true)}); !isCode(err, CodeAutomationPaused) {
		t.Fatalf("enable a paused automation = %v", err)
	}
}

func TestAutomationTakeOverResumesCreatorLostAccess(t *testing.T) {
	svc, _ := automationTestService("tea-a", newFakeAutomations())
	created, err := svc.CreateAgentAutomation(caller("dev"), "tea-a", automationInput("orphan"))
	if err != nil {
		t.Fatal(err)
	}
	st := svc.Automations.(*fakeAutomations)
	paused, err := st.SetAgentAutomationPaused(context.Background(), created.ID, true, AutomationPausedCreatorLostAccess)
	if err != nil {
		t.Fatal(err)
	}
	taken, err := svc.TakeOverAgentAutomation(caller("admin"), "tea-a", created.ID)
	if err != nil || taken.CreatedBy != "admin" || !taken.Enabled || taken.PausedReason != "" || taken.NextFireAt == nil || taken.Version != paused.Version+1 {
		t.Fatalf("take-over of creator_lost_access = %+v, %v (paused version %d)", taken, err, paused.Version)
	}

	// A template that no longer validates refuses the take-over and changes nothing.
	bad, err := svc.CreateAgentAutomation(caller("dev"), "tea-a", automationInput("stale"))
	if err != nil {
		t.Fatal(err)
	}
	row := st.rows[bad.ID]
	row.Template = json.RawMessage(`{"task":"t","repo":"not a repo","agentConfig":{"agent":"codex"}}`)
	st.rows[bad.ID] = row
	if _, err = svc.TakeOverAgentAutomation(caller("admin"), "tea-a", bad.ID); !isCode(err, "AGENT_SESSION_INPUT_INVALID") {
		t.Fatalf("take-over of an invalid template = %v", err)
	}
	if st.rows[bad.ID].CreatedBy != "dev" {
		t.Fatal("a refused take-over changed the creator")
	}
}

func TestAutomationListMineAndPaging(t *testing.T) {
	svc, _ := automationTestService("tea-a", newFakeAutomations())
	for i, who := range []string{"dev", "dev2", "dev", "dev2", "dev"} {
		if _, err := svc.CreateAgentAutomation(caller(who), "tea-a", automationInput(fmt.Sprintf("auto-%d", i))); err != nil {
			t.Fatal(err)
		}
	}
	all, err := svc.AgentAutomations(caller("dev"), "tea-a", false, "", 0)
	if err != nil || len(all.Automations) != 5 || all.NextCursor != "" {
		t.Fatalf("all = %+v, %v", all, err)
	}
	mine, err := svc.AgentAutomations(caller("dev"), "tea-a", true, "", 0)
	if err != nil || len(mine.Automations) != 3 {
		t.Fatalf("mine = %d, %v", len(mine.Automations), err)
	}
	var seen []string
	cursor := ""
	for {
		page, err := svc.AgentAutomations(caller("dev"), "tea-a", false, cursor, 2)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range page.Automations {
			seen = append(seen, a.Name)
		}
		if page.NextCursor == "" {
			break
		}
		cursor = page.NextCursor
	}
	if want := []string{"auto-4", "auto-3", "auto-2", "auto-1", "auto-0"}; !slices.Equal(seen, want) {
		t.Fatalf("paged = %v, want %v", seen, want)
	}
}

func TestAutomationsUnavailableWithoutStore(t *testing.T) {
	svc, _ := automationTestService("tea-a", nil)
	svc.Automations = nil
	if _, err := svc.AgentAutomations(caller("dev"), "tea-a", false, "", 0); !isCode(err, CodeAutomationsUnavailableError) {
		t.Fatalf("list = %v", err)
	}
	if _, err := svc.CreateAgentAutomation(caller("dev"), "tea-a", automationInput("x")); !isCode(err, CodeAutomationsUnavailableError) {
		t.Fatalf("create = %v", err)
	}
	if _, err := svc.TakeOverAgentAutomation(caller("admin"), "tea-a", "aut-abcdefghijklmnopqrst"); !isCode(err, CodeAutomationsUnavailableError) {
		t.Fatalf("take-over = %v", err)
	}
}

// racingAutomationStore wraps an AutomationStore and runs onGet once on the
// next GetAgentAutomation, letting a test simulate a concurrent write between
// the service's read and its write call, while counting pause store writes.
type racingAutomationStore struct {
	AutomationStore
	onGet       func(store.AgentAutomation)
	pauseCalls  int
	resumeCalls int
	updateCalls int
}

func (r *racingAutomationStore) UpdateAgentAutomation(ctx context.Context, in store.AgentAutomation, ifVersion int) (store.AgentAutomation, error) {
	r.updateCalls++
	return r.AutomationStore.UpdateAgentAutomation(ctx, in, ifVersion)
}

func (r *racingAutomationStore) GetAgentAutomation(ctx context.Context, id string) (store.AgentAutomation, error) {
	row, err := r.AutomationStore.GetAgentAutomation(ctx, id)
	if err == nil && r.onGet != nil {
		fn := r.onGet
		r.onGet = nil
		fn(row)
	}
	return row, err
}

func (r *racingAutomationStore) SetAgentAutomationPaused(ctx context.Context, id string, paused bool, reason string) (store.AgentAutomation, error) {
	r.pauseCalls++
	return r.AutomationStore.SetAgentAutomationPaused(ctx, id, paused, reason)
}

func (r *racingAutomationStore) ResumeAgentAutomation(ctx context.Context, id, ws string, ifVersion int, createdBy string, app *store.AutomationApp, nextFireAt time.Time) (store.AgentAutomation, error) {
	r.resumeCalls++
	return r.AutomationStore.ResumeAgentAutomation(ctx, id, ws, ifVersion, createdBy, app, nextFireAt)
}

func TestAutomationResumeAndTakeOverAtomicVersionAndConflict(t *testing.T) {
	exerciseAutomationAtomicReactivate(t, func() (*Service, AutomationStore, string) {
		st := newFakeAutomations()
		svc, _ := automationTestService("tea-a", st)
		return svc, st, "tea-a"
	})
}

func exerciseAutomationAtomicReactivate(t *testing.T, build func() (*Service, AutomationStore, string)) {
	t.Helper()
	svc, rawStore, ws := build()
	racing := &racingAutomationStore{AutomationStore: rawStore}
	svc.Automations = racing
	ctx := context.Background()
	devCtx, adminCtx := caller("dev"), caller("admin")

	// 1. Exact bug repro: create disabled (v1) -> update (v2) -> pause on disabled (no-op, v2) -> resume (v3, not v4).
	in := automationInput("qa-auto-ver")
	in.Enabled = ptr(false)
	created, err := svc.CreateAgentAutomation(devCtx, ws, in)
	if err != nil || created.Version != 1 || created.Enabled || created.NextFireAt != nil {
		t.Fatalf("create disabled = %+v, %v", created, err)
	}
	updated, err := svc.UpdateAgentAutomation(devCtx, ws, created.ID, AgentAutomationInput{Name: str("qa-auto-ver-2")})
	if err != nil || updated.Version != 2 || updated.Enabled || updated.NextFireAt != nil {
		t.Fatalf("update = %+v, %v", updated, err)
	}
	paused, err := svc.PauseAgentAutomation(devCtx, ws, created.ID)
	if err != nil || paused.Version != 2 || paused.Enabled || paused.NextFireAt != nil {
		t.Fatalf("pause = %+v, %v", paused, err)
	}
	resumed, err := svc.ResumeAgentAutomation(devCtx, ws, created.ID)
	if err != nil || resumed.Version != 3 || !resumed.Enabled || resumed.NextFireAt == nil || resumed.PausedReason != "" {
		t.Fatalf("resume = %+v, %v (want version=3, enabled=true, nextFireAt!=nil)", resumed, err)
	}

	// 2. Concurrent version bump during resume returns AGENT_AUTOMATION_CONFLICT
	// without leaving the row committed as enabled=true, next_fire_at=NULL.
	pausedForRace, err := rawStore.SetAgentAutomationPaused(ctx, created.ID, true, AutomationPausedRepeatedFailures)
	if err != nil || pausedForRace.Version != 4 || pausedForRace.Enabled || pausedForRace.NextFireAt != nil {
		t.Fatalf("platform pause = %+v, %v", pausedForRace, err)
	}
	racing.onGet = func(row store.AgentAutomation) {
		row.Name = "concurrent-edit"
		if _, err := rawStore.UpdateAgentAutomation(ctx, row, row.Version); err != nil {
			t.Errorf("concurrent update failed: %v", err)
		}
	}
	if _, err := svc.ResumeAgentAutomation(devCtx, ws, created.ID); !isCode(err, CodeAutomationConflict) {
		t.Fatalf("concurrent resume err = %v, want %s", err, CodeAutomationConflict)
	}
	afterRace, err := rawStore.GetAgentAutomation(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if afterRace.Enabled || afterRace.NextFireAt != nil || afterRace.PausedReason != AutomationPausedRepeatedFailures || afterRace.Version != 5 {
		t.Fatalf("row after conflicted resume = %+v (must stay paused with next_fire_at=NULL, version=5)", afterRace)
	}

	// 3. TakeOverAgentAutomation on creator_lost_access atomically sets createdBy,
	// clears pause state, sets nextFireAt, and bumps version by 1; a concurrent
	// edit returns AGENT_AUTOMATION_CONFLICT and leaves the row paused.
	lost, err := rawStore.SetAgentAutomationPaused(ctx, created.ID, true, AutomationPausedCreatorLostAccess)
	if err != nil || lost.Version != 6 || lost.Enabled || lost.NextFireAt != nil {
		t.Fatalf("creator_lost_access pause = %+v, %v", lost, err)
	}
	racing.onGet = func(row store.AgentAutomation) {
		row.Name = "concurrent-before-takeover"
		if _, err := rawStore.UpdateAgentAutomation(ctx, row, row.Version); err != nil {
			t.Errorf("concurrent update before takeover failed: %v", err)
		}
	}
	if _, err := svc.TakeOverAgentAutomation(adminCtx, ws, created.ID); !isCode(err, CodeAutomationConflict) {
		t.Fatalf("concurrent take-over err = %v, want %s", err, CodeAutomationConflict)
	}
	afterTakeOverRace, err := rawStore.GetAgentAutomation(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if afterTakeOverRace.Enabled || afterTakeOverRace.NextFireAt != nil || afterTakeOverRace.CreatedBy != "dev" ||
		afterTakeOverRace.PausedReason != AutomationPausedCreatorLostAccess || afterTakeOverRace.Version != 7 {
		t.Fatalf("row after conflicted take-over = %+v (must stay paused, creator=dev, version=7)", afterTakeOverRace)
	}
	taken, err := svc.TakeOverAgentAutomation(adminCtx, ws, created.ID)
	if err != nil || taken.Version != 8 || !taken.Enabled || taken.CreatedBy != "admin" || taken.PausedReason != "" || taken.NextFireAt == nil {
		t.Fatalf("take-over = %+v, %v (want version=8, enabled=true, createdBy=admin, nextFireAt!=nil)", taken, err)
	}
}

// TestAutomationNoOpUpdateKeepsVersionAndUpdatedAt guards w34-routine/097:
// empty ({}) and identical-field updates leave version, updatedAt, and
// nextFireAt unchanged, still enforce ifVersion conflicts and validation, and
// preserve optimistic concurrency for concurrent callers.
func TestAutomationNoOpUpdateKeepsVersionAndUpdatedAt(t *testing.T) {
	exerciseAutomationNoOpUpdate(t, func() (*Service, AutomationStore, string) {
		st := newFakeAutomations()
		svc, _ := automationTestService("tea-a", st)
		return svc, st, "tea-a"
	})

	// Simulate Postgres jsonb key reordering and whitespace in stored JSON:
	// an identical trigger/template patch must still be detected as a no-op.
	st := newFakeAutomations()
	svc, _ := automationTestService("tea-a", st)
	ctx := caller("dev")
	in := automationInput("jsonb-noop")
	in.Template.OutputSchema = map[string]any{"type": "object", "properties": map[string]any{"ok": map[string]any{"type": "boolean"}}}
	created, err := svc.CreateAgentAutomation(ctx, "tea-a", in)
	if err != nil {
		t.Fatal(err)
	}
	row := st.rows[created.ID]
	row.Triggers = json.RawMessage(`[ { "schedule": { "timezone": "Europe/Berlin", "at": "09:00", "frequency": "day" }, "type": "schedule" } ]`)
	row.Template = json.RawMessage(`{ "repo": "bex-co/example", "task": "update the dependencies", "title": "update the dependencies", "agentConfig": { "model": "gpt-5", "agent": "codex" }, "outputSchema": { "properties": { "ok": { "type": "boolean" } }, "type": "object" } }`)
	st.rows[created.ID] = row
	got, err := svc.UpdateAgentAutomation(ctx, "tea-a", created.ID, AgentAutomationInput{
		Triggers:  dailyTrigger("09:00"),
		Template:  in.Template,
		IfVersion: ptr(1),
	})
	if err != nil {
		t.Fatalf("jsonb-formatted identical patch: %v", err)
	}
	if got.Version != 1 || !got.UpdatedAt.Equal(created.UpdatedAt) {
		t.Fatalf("jsonb-formatted identical patch mutated row: version=%d updatedAt=%v (want 1, %v)", got.Version, got.UpdatedAt, created.UpdatedAt)
	}
}

func exerciseAutomationNoOpUpdate(t *testing.T, build func() (*Service, AutomationStore, string)) {
	t.Helper()
	svc, _, ws := build()
	now := automationTestNow
	svc.Clock = func() time.Time { return now }
	devCtx, otherCtx := caller("dev"), caller("dev2")

	in := AgentAutomationInput{
		Name:    str("noop-weekly"),
		Enabled: ptr(true),
		Triggers: []AutomationTrigger{{
			Type:     automationTriggerSchedule,
			Schedule: &AutomationSchedule{Frequency: "week", At: "09:00", Weekdays: []string{"mon", "fri"}, Timezone: "UTC"},
		}},
		Template: &AutomationTemplate{
			Task:         "check deps",
			Repo:         "bex-co/example",
			AgentConfig:  AutomationAgentConfig{Agent: "codex", Model: "gpt-5"},
			OutputSchema: map[string]any{"type": "object", "required": []any{"ok"}},
		},
	}
	created, err := svc.CreateAgentAutomation(devCtx, ws, in)
	if err != nil || created.Version != 1 || created.NextFireAt == nil {
		t.Fatalf("create = %+v, %v", created, err)
	}
	wantUpdatedAt := created.UpdatedAt
	wantNextFireAt := *created.NextFireAt

	assertUnchanged := func(label string, got AgentAutomation, wantVersion int) {
		t.Helper()
		if got.Version != wantVersion {
			t.Errorf("%s: version = %d, want %d", label, got.Version, wantVersion)
		}
		if !got.UpdatedAt.Equal(wantUpdatedAt) {
			t.Errorf("%s: updatedAt = %v, want %v", label, got.UpdatedAt, wantUpdatedAt)
		}
		if wantVersion == 1 && (got.NextFireAt == nil || !got.NextFireAt.Equal(wantNextFireAt)) {
			t.Errorf("%s: nextFireAt = %v, want %v", label, got.NextFireAt, wantNextFireAt)
		}
	}

	// Advance clock slightly to ensure a no-op trigger save neither bumps
	// version/updatedAt nor shifts nextFireAt.
	now = now.Add(time.Minute)

	// 1. Empty and identical-field patches leave version, updatedAt, and nextFireAt unchanged.
	cases := map[string]AgentAutomationInput{
		"empty input": {},
		"empty input with matching ifVersion": {
			IfVersion: ptr(1),
		},
		"identical name": {
			Name: str("noop-weekly"),
		},
		"identical enabled": {
			Enabled: ptr(true),
		},
		"identical notifications": {
			Notifications: &AutomationNotificationsInput{Email: store.AutomationNotifyOnFailure},
		},
		"identical overlapPolicy": {
			OverlapPolicy: str(automationOverlapSkip),
		},
		"identical triggers with unnormalized casing and weekday order": {
			Triggers: []AutomationTrigger{{
				Type:     automationTriggerSchedule,
				Schedule: &AutomationSchedule{Frequency: "WEEK", At: "09:00", Weekdays: []string{"fri", "mon", "mon"}, Timezone: "UTC"},
			}},
		},
		"identical template with empty slices and matching outputSchema": {
			Template: &AutomationTemplate{
				Task:            "check deps",
				Repo:            " bex-co/example ",
				Tags:            []string{},
				SecretNames:     []string{},
				EgressAllowlist: []string{},
				AgentConfig:     AutomationAgentConfig{Agent: "codex", Model: "gpt-5"},
				OutputSchema:    map[string]any{"required": []any{"ok"}, "type": "object"},
			},
		},
		"full identical round-trip with matching ifVersion": {
			Name:          str("noop-weekly"),
			Enabled:       ptr(true),
			Notifications: &AutomationNotificationsInput{Email: store.AutomationNotifyOnFailure},
			OverlapPolicy: str(automationOverlapSkip),
			Triggers:      created.Triggers,
			Template:      &created.Template,
			IfVersion:     ptr(1),
		},
	}
	for label, patch := range cases {
		got, err := svc.UpdateAgentAutomation(devCtx, ws, created.ID, patch)
		if err != nil {
			t.Fatalf("%s: unexpected err = %v", label, err)
		}
		assertUnchanged(label, got, 1)
	}

	// 2. Stale ifVersion on empty or identical updates still returns 409 AGENT_AUTOMATION_CONFLICT.
	for label, patch := range map[string]AgentAutomationInput{
		"empty with stale ifVersion=99": {IfVersion: ptr(99)},
		"empty with stale ifVersion=0":  {IfVersion: ptr(0)},
		"same name with stale ifVersion": {
			Name:      str("noop-weekly"),
			IfVersion: ptr(99),
		},
		"same template with stale ifVersion": {
			Template:  &created.Template,
			IfVersion: ptr(2),
		},
	} {
		if _, err := svc.UpdateAgentAutomation(devCtx, ws, created.ID, patch); !isCode(err, CodeAutomationConflict) {
			t.Errorf("%s: err = %v, want %s", label, err, CodeAutomationConflict)
		}
	}

	// 3. Non-creator empty update is still refused with 403 AGENT_AUTOMATION_NOT_CREATOR.
	if _, err := svc.UpdateAgentAutomation(otherCtx, ws, created.ID, AgentAutomationInput{}); !isCode(err, CodeAutomationNotCreator) {
		t.Errorf("non-creator empty update = %v, want %s", err, CodeAutomationNotCreator)
	}

	// 4. Invalid inputs are still rejected even on partial/empty-like patches.
	for label, patch := range map[string]AgentAutomationInput{
		"bad name":          {Name: str("Bad Name")},
		"bad notifications": {Notifications: &AutomationNotificationsInput{Email: "sometimes"}},
		"bad overlapPolicy": {OverlapPolicy: str("queue")},
		"empty triggers":    {Triggers: []AutomationTrigger{}},
	} {
		if _, err := svc.UpdateAgentAutomation(devCtx, ws, created.ID, patch); !isCode(err, CodeAutomationInvalid) {
			t.Errorf("%s: err = %v, want %s", label, err, CodeAutomationInvalid)
		}
	}

	// 5. Optimistic concurrency: a caller holding v1 succeeds after earlier
	//    no-op updates because version stayed 1, and the genuine edit bumps
	//    version to 2 and advances updatedAt.
	renamed, err := svc.UpdateAgentAutomation(devCtx, ws, created.ID, AgentAutomationInput{
		Name:      str("noop-weekly-v2"),
		IfVersion: ptr(1),
	})
	if err != nil {
		t.Fatalf("genuine rename with ifVersion=1 after no-ops: %v", err)
	}
	if renamed.Version != 2 || renamed.Name != "noop-weekly-v2" || !renamed.UpdatedAt.After(wantUpdatedAt) {
		t.Fatalf("renamed = %+v, want version=2 name=noop-weekly-v2 updatedAt>%v", renamed, wantUpdatedAt)
	}
	wantUpdatedAt = renamed.UpdatedAt

	// Repeating the new name is a no-op, while disabling bumps version to 3
	// and repeating enabled=false stays at version 3.
	sameAgain, err := svc.UpdateAgentAutomation(devCtx, ws, created.ID, AgentAutomationInput{Name: str("noop-weekly-v2"), IfVersion: ptr(2)})
	if err != nil {
		t.Fatalf("repeat new name: %v", err)
	}
	assertUnchanged("repeat new name", sameAgain, 2)

	disabled, err := svc.UpdateAgentAutomation(devCtx, ws, created.ID, AgentAutomationInput{Enabled: ptr(false), IfVersion: ptr(2)})
	if err != nil || disabled.Version != 3 || disabled.Enabled || disabled.NextFireAt != nil || !disabled.UpdatedAt.After(wantUpdatedAt) {
		t.Fatalf("disable = %+v, %v (want version=3 enabled=false nextFireAt=nil updatedAt>%v)", disabled, err, wantUpdatedAt)
	}
	wantUpdatedAt = disabled.UpdatedAt

	sameDisabled, err := svc.UpdateAgentAutomation(devCtx, ws, created.ID, AgentAutomationInput{Enabled: ptr(false), IfVersion: ptr(3)})
	if err != nil {
		t.Fatalf("repeat enabled=false: %v", err)
	}
	assertUnchanged("repeat enabled=false", sameDisabled, 3)

	emptyDisabled, err := svc.UpdateAgentAutomation(devCtx, ws, created.ID, AgentAutomationInput{})
	if err != nil {
		t.Fatalf("empty patch on disabled automation: %v", err)
	}
	assertUnchanged("empty patch on disabled automation", emptyDisabled, 3)
}

// TestAutomationPauseIdempotentAndPreservesPlatformPause guards w34-routine/158:
// pausing an active automation clears nextFireAt and bumps version once;
// pausing an already-disabled or platform-paused automation is a no-op that
// preserves version, updatedAt, pausedReason, pausedAt, and the
// CodeAutomationPaused guard on update, including under concurrent races.
func TestAutomationPauseIdempotentAndPreservesPlatformPause(t *testing.T) {
	exerciseAutomationIdempotentPause(t, func() (*Service, AutomationStore, string) {
		st := newFakeAutomations()
		svc, _ := automationTestService("tea-a", st)
		return svc, st, "tea-a"
	})
}

// TestAutomationResumeIdempotent guards the resume twin of w34-routine/158:
// resume_agent_automation is annotated IdempotentHint, so resuming an
// already-enabled automation changes nothing (version, updatedAt, nextFireAt,
// failure counters), while resuming a disabled one still reactivates it once.
func TestAutomationResumeIdempotent(t *testing.T) {
	exerciseAutomationIdempotentResume(t, func() (*Service, AutomationStore, string) {
		st := newFakeAutomations()
		svc, _ := automationTestService("tea-a", st)
		return svc, st, "tea-a"
	})
}

func exerciseAutomationIdempotentResume(t *testing.T, build func() (*Service, AutomationStore, string)) {
	t.Helper()
	svc, rawStore, ws := build()
	racing := &racingAutomationStore{AutomationStore: rawStore}
	svc.Automations = racing
	ctx := context.Background()
	devCtx, otherCtx, adminCtx, viewerCtx := caller("dev"), caller("dev2"), caller("admin"), caller("viewer")

	// 1. Resuming an enabled automation right after create is a no-op, and
	//    leaves any failure counters a running automation accumulated intact.
	created, err := svc.CreateAgentAutomation(devCtx, ws, automationInput("qa-resume-enabled"))
	if err != nil || !created.Enabled || created.NextFireAt == nil || created.Version != 1 {
		t.Fatalf("create enabled = %+v, %v", created, err)
	}
	poked := false
	if fake, ok := rawStore.(*fakeAutomations); ok {
		fake.mu.Lock()
		row := fake.rows[created.ID]
		row.ConsecutiveFailures, row.NotifyFailureStreak = 2, 1
		fake.rows[created.ID] = row
		fake.mu.Unlock()
		poked = true
	}
	racing.resumeCalls = 0
	again, err := svc.ResumeAgentAutomation(devCtx, ws, created.ID)
	if err != nil {
		t.Fatalf("resume enabled = %v", err)
	}
	if racing.resumeCalls != 0 {
		t.Errorf("resume on enabled automation hit store %d times, want 0", racing.resumeCalls)
	}
	if !again.Enabled || again.Version != created.Version || !again.UpdatedAt.Equal(created.UpdatedAt) ||
		again.NextFireAt == nil || !again.NextFireAt.Equal(*created.NextFireAt) {
		t.Fatalf("resume enabled mutated row = %+v (want version=%d updatedAt=%v nextFireAt=%v)",
			again, created.Version, created.UpdatedAt, created.NextFireAt)
	}
	if poked {
		stored, err := rawStore.GetAgentAutomation(ctx, created.ID)
		if err != nil {
			t.Fatal(err)
		}
		if stored.ConsecutiveFailures != 2 || stored.NotifyFailureStreak != 1 {
			t.Fatalf("resume enabled cleared failure counters = %+v (want consecutiveFailures=2 notifyFailureStreak=1)", stored)
		}
	}

	// 2. Pause -> resume reactivates once; repeat resumes by creator and
	//    admin change nothing and do not hit the store.
	if _, err := svc.PauseAgentAutomation(devCtx, ws, created.ID); err != nil {
		t.Fatalf("pause = %v", err)
	}
	pausedRow, err := rawStore.GetAgentAutomation(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	racing.resumeCalls = 0
	resumed, err := svc.ResumeAgentAutomation(devCtx, ws, created.ID)
	if err != nil {
		t.Fatalf("resume paused = %v", err)
	}
	if racing.resumeCalls != 1 {
		t.Errorf("resume on disabled automation hit store %d times, want 1", racing.resumeCalls)
	}
	if !resumed.Enabled || resumed.NextFireAt == nil || resumed.Version != pausedRow.Version+1 || !resumed.UpdatedAt.After(pausedRow.UpdatedAt) {
		t.Fatalf("resume paused = %+v (want enabled version=%d updatedAt>%v)", resumed, pausedRow.Version+1, pausedRow.UpdatedAt)
	}
	for label, who := range map[string]context.Context{"creator repeat resume": devCtx, "admin repeat resume": adminCtx} {
		racing.resumeCalls = 0
		rep, err := svc.ResumeAgentAutomation(who, ws, created.ID)
		if err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		if racing.resumeCalls != 0 {
			t.Errorf("%s: hit store %d times, want 0", label, racing.resumeCalls)
		}
		if !rep.Enabled || rep.Version != resumed.Version || !rep.UpdatedAt.Equal(resumed.UpdatedAt) ||
			rep.NextFireAt == nil || !rep.NextFireAt.Equal(*resumed.NextFireAt) {
			t.Errorf("%s: mutated row = %+v (want version=%d updatedAt=%v nextFireAt=%v)", label, rep, resumed.Version, resumed.UpdatedAt, resumed.NextFireAt)
		}
	}

	// 3. Unauthorized callers are still refused even when the automation is
	//    already enabled.
	if _, err := svc.ResumeAgentAutomation(otherCtx, ws, created.ID); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("non-creator resume on enabled = %v, want ErrForbidden", err)
	}
	if _, err := svc.ResumeAgentAutomation(viewerCtx, ws, created.ID); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("viewer resume on enabled = %v, want ErrForbidden", err)
	}
}

// TestAutomationTakeOverIdempotent guards the takeover twin of the pause and
// resume no-ops: take_over_agent_automation is annotated IdempotentHint, so
// taking over an automation the caller already creates changes nothing
// (version, updatedAt, nextFireAt), while a first take-over by a new admin
// creator still lands once.
func TestAutomationTakeOverIdempotent(t *testing.T) {
	exerciseAutomationIdempotentTakeOver(t, func() (*Service, AutomationStore, string) {
		st := newFakeAutomations()
		svc, _ := automationTestService("tea-a", st)
		return svc, st, "tea-a"
	})
}

func exerciseAutomationIdempotentTakeOver(t *testing.T, build func() (*Service, AutomationStore, string)) {
	t.Helper()
	svc, _, ws := build()
	racing := &racingAutomationStore{AutomationStore: svc.Automations}
	svc.Automations = racing
	devCtx, adminCtx := caller("dev"), caller("admin")

	created, err := svc.CreateAgentAutomation(devCtx, ws, automationInput("qa-takeover"))
	if err != nil || !created.Enabled || created.NextFireAt == nil || created.Version != 1 {
		t.Fatalf("create enabled = %+v, %v", created, err)
	}

	// 1. A first take-over by an admin who is not the creator lands once.
	racing.updateCalls = 0
	taken, err := svc.TakeOverAgentAutomation(adminCtx, ws, created.ID)
	if err != nil {
		t.Fatalf("take over = %v", err)
	}
	if racing.updateCalls != 1 {
		t.Errorf("first take-over hit store %d times, want 1", racing.updateCalls)
	}
	if taken.CreatedBy != "admin" || !taken.Enabled || taken.Version != created.Version+1 {
		t.Fatalf("take-over = %+v (want creator admin, version %d)", taken, created.Version+1)
	}

	// 2. Repeating it as the recorded creator changes nothing and does not
	//    hit the store: no version bump, no nextFireAt recompute.
	racing.updateCalls = 0
	again, err := svc.TakeOverAgentAutomation(adminCtx, ws, created.ID)
	if err != nil {
		t.Fatalf("repeat take-over = %v", err)
	}
	if racing.updateCalls != 0 {
		t.Errorf("repeat take-over hit store %d times, want 0", racing.updateCalls)
	}
	if again.CreatedBy != "admin" || again.Version != taken.Version || !again.UpdatedAt.Equal(taken.UpdatedAt) ||
		again.NextFireAt == nil || taken.NextFireAt == nil || !again.NextFireAt.Equal(*taken.NextFireAt) {
		t.Fatalf("repeat take-over mutated row = %+v (want version=%d updatedAt=%v nextFireAt=%v)", again, taken.Version, taken.UpdatedAt, taken.NextFireAt)
	}

	// 3. A manually paused automation the caller already creates is likewise
	//    left as it stands: the pause stays, nothing is written.
	if _, err := svc.PauseAgentAutomation(adminCtx, ws, created.ID); err != nil {
		t.Fatalf("pause = %v", err)
	}
	paused, err := svc.TakeOverAgentAutomation(adminCtx, ws, created.ID)
	if err != nil {
		t.Fatalf("take-over of own paused automation = %v", err)
	}
	racing.updateCalls = 0
	pausedAgain, err := svc.TakeOverAgentAutomation(adminCtx, ws, created.ID)
	if err != nil {
		t.Fatalf("repeat take-over of paused = %v", err)
	}
	if racing.updateCalls != 0 {
		t.Errorf("repeat take-over of paused hit store %d times, want 0", racing.updateCalls)
	}
	if pausedAgain.Enabled || pausedAgain.Version != paused.Version || !pausedAgain.UpdatedAt.Equal(paused.UpdatedAt) {
		t.Fatalf("repeat take-over of paused mutated row = %+v (want disabled version=%d updatedAt=%v)", pausedAgain, paused.Version, paused.UpdatedAt)
	}

	// 4. A caller who may not manage the workspace is still refused.
	if _, err := svc.TakeOverAgentAutomation(devCtx, ws, created.ID); err == nil {
		t.Error("non-admin take-over = nil, want refusal")
	}
}

func exerciseAutomationIdempotentPause(t *testing.T, build func() (*Service, AutomationStore, string)) {
	t.Helper()
	svc, rawStore, ws := build()
	racing := &racingAutomationStore{AutomationStore: rawStore}
	svc.Automations = racing
	ctx := context.Background()
	devCtx, otherCtx, adminCtx, viewerCtx := caller("dev"), caller("dev2"), caller("admin"), caller("viewer")

	// 1. Pausing an already-disabled automation right after create is a no-op.
	disabledIn := automationInput("qa-pause-disabled")
	disabledIn.Enabled = ptr(false)
	createdDisabled, err := svc.CreateAgentAutomation(devCtx, ws, disabledIn)
	if err != nil || createdDisabled.Enabled || createdDisabled.NextFireAt != nil || createdDisabled.Version != 1 {
		t.Fatalf("create disabled = %+v, %v", createdDisabled, err)
	}
	racing.pauseCalls = 0
	pausedDisabled, err := svc.PauseAgentAutomation(devCtx, ws, createdDisabled.ID)
	if err != nil {
		t.Fatalf("pause disabled = %v", err)
	}
	if racing.pauseCalls != 0 {
		t.Errorf("pause on disabled automation hit store %d times, want 0", racing.pauseCalls)
	}
	if pausedDisabled.Enabled || pausedDisabled.NextFireAt != nil || pausedDisabled.Version != 1 || !pausedDisabled.UpdatedAt.Equal(createdDisabled.UpdatedAt) {
		t.Fatalf("pause disabled mutated row = %+v (want version=1 updatedAt=%v)", pausedDisabled, createdDisabled.UpdatedAt)
	}

	// 2. Resume -> pause active sets enabled=false, nextFireAt=nil, bumps version +1 and updatedAt;
	//    repeat pauses by creator and admin change nothing and do not hit the store.
	resumed, err := svc.ResumeAgentAutomation(devCtx, ws, createdDisabled.ID)
	if err != nil || !resumed.Enabled || resumed.NextFireAt == nil || resumed.Version != 2 {
		t.Fatalf("resume = %+v, %v", resumed, err)
	}
	racing.pauseCalls = 0
	paused, err := svc.PauseAgentAutomation(devCtx, ws, createdDisabled.ID)
	if err != nil {
		t.Fatalf("first pause = %v", err)
	}
	if racing.pauseCalls != 1 {
		t.Errorf("first pause hit store %d times, want 1", racing.pauseCalls)
	}
	if paused.Enabled || paused.NextFireAt != nil || paused.PausedReason != "" || paused.Version != 3 || !paused.UpdatedAt.After(resumed.UpdatedAt) {
		t.Fatalf("first pause = %+v (want enabled=false nextFireAt=nil version=3 updatedAt>%v)", paused, resumed.UpdatedAt)
	}
	for label, who := range map[string]context.Context{"creator repeat pause": devCtx, "admin repeat pause": adminCtx} {
		racing.pauseCalls = 0
		again, err := svc.PauseAgentAutomation(who, ws, createdDisabled.ID)
		if err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		if racing.pauseCalls != 0 {
			t.Errorf("%s: hit store %d times, want 0", label, racing.pauseCalls)
		}
		if again.Enabled || again.NextFireAt != nil || again.Version != paused.Version || !again.UpdatedAt.Equal(paused.UpdatedAt) {
			t.Errorf("%s: mutated row = %+v (want version=%d updatedAt=%v)", label, again, paused.Version, paused.UpdatedAt)
		}
	}

	// 3. Unauthorized callers are still refused even when the automation is already paused.
	if _, err := svc.PauseAgentAutomation(otherCtx, ws, createdDisabled.ID); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("non-creator pause on already-paused = %v, want ErrForbidden", err)
	}
	if _, err := svc.PauseAgentAutomation(viewerCtx, ws, createdDisabled.ID); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("viewer pause on already-paused = %v, want ErrForbidden", err)
	}

	// 4. Manual pause on a platform-paused automation preserves pausedReason, pausedAt,
	//    version, updatedAt, and keeps UpdateAgentAutomation(enabled: true) refused.
	for _, reason := range []string{
		AutomationPausedRepeatedFailures,
		AutomationPausedCreatorLostAccess,
		AutomationPausedTemplateInvalid,
		AutomationPausedAppDisconnected,
	} {
		t.Run("preserve_"+reason, func(t *testing.T) {
			a, err := svc.CreateAgentAutomation(devCtx, ws, automationInput("qa-pp-"+strings.ReplaceAll(reason, "_", "-")))
			if err != nil {
				t.Fatal(err)
			}
			plat, err := rawStore.SetAgentAutomationPaused(ctx, a.ID, true, reason)
			if err != nil || plat.Enabled || plat.NextFireAt != nil || plat.PausedReason != reason || plat.PausedAt == nil {
				t.Fatalf("platform pause (%s) = %+v, %v", reason, plat, err)
			}
			for label, who := range map[string]context.Context{"creator": devCtx, "admin": adminCtx} {
				racing.pauseCalls = 0
				got, err := svc.PauseAgentAutomation(who, ws, a.ID)
				if err != nil {
					t.Fatalf("%s pause on %s: %v", label, reason, err)
				}
				if racing.pauseCalls != 0 {
					t.Errorf("%s pause on %s hit store %d times, want 0", label, reason, racing.pauseCalls)
				}
				if got.Enabled || got.NextFireAt != nil || got.PausedReason != reason || got.Version != plat.Version || !got.UpdatedAt.Equal(plat.UpdatedAt) {
					t.Fatalf("%s pause on %s = %+v (want pausedReason=%q version=%d updatedAt=%v)", label, reason, got, reason, plat.Version, plat.UpdatedAt)
				}
				stored, err := rawStore.GetAgentAutomation(ctx, a.ID)
				if err != nil {
					t.Fatal(err)
				}
				if stored.PausedReason != reason || stored.PausedAt == nil || !stored.PausedAt.Equal(*plat.PausedAt) || stored.Version != plat.Version || !stored.UpdatedAt.Equal(plat.UpdatedAt) {
					t.Fatalf("stored row after %s pause on %s = %+v (want pausedReason=%q pausedAt=%v version=%d updatedAt=%v)",
						label, reason, stored, reason, plat.PausedAt, plat.Version, plat.UpdatedAt)
				}
			}
			if _, err := svc.UpdateAgentAutomation(devCtx, ws, a.ID, AgentAutomationInput{Enabled: ptr(true)}); !isCode(err, CodeAutomationPaused) {
				t.Fatalf("update enabled=true after manual pause on %s = %v, want %s", reason, err, CodeAutomationPaused)
			}
		})
	}

	// 5. Concurrent race: a platform auto-pause landing between PauseAgentAutomation's
	//    read and its store call is preserved without bumping version or wiping pausedReason/pausedAt.
	t.Run("concurrent_platform_pause_race", func(t *testing.T) {
		a, err := svc.CreateAgentAutomation(devCtx, ws, automationInput("qa-pause-race-plat"))
		if err != nil {
			t.Fatal(err)
		}
		var raced store.AgentAutomation
		racing.onGet = func(row store.AgentAutomation) {
			var rerr error
			raced, rerr = rawStore.SetAgentAutomationPaused(ctx, row.ID, true, AutomationPausedRepeatedFailures)
			if rerr != nil {
				t.Errorf("concurrent platform pause failed: %v", rerr)
			}
		}
		got, err := svc.PauseAgentAutomation(devCtx, ws, a.ID)
		if err != nil {
			t.Fatalf("raced pause = %v", err)
		}
		if got.Enabled || got.NextFireAt != nil || got.PausedReason != AutomationPausedRepeatedFailures ||
			got.Version != raced.Version || !got.UpdatedAt.Equal(raced.UpdatedAt) {
			t.Fatalf("raced pause returned %+v (want pausedReason=%q version=%d updatedAt=%v)",
				got, AutomationPausedRepeatedFailures, raced.Version, raced.UpdatedAt)
		}
		stored, err := rawStore.GetAgentAutomation(ctx, a.ID)
		if err != nil {
			t.Fatal(err)
		}
		if stored.PausedReason != AutomationPausedRepeatedFailures || stored.PausedAt == nil || !stored.PausedAt.Equal(*raced.PausedAt) ||
			stored.Version != raced.Version || !stored.UpdatedAt.Equal(raced.UpdatedAt) {
			t.Fatalf("stored row after raced platform pause = %+v (want pausedReason=%q pausedAt=%v version=%d updatedAt=%v)",
				stored, AutomationPausedRepeatedFailures, raced.PausedAt, raced.Version, raced.UpdatedAt)
		}
		if _, err := svc.UpdateAgentAutomation(devCtx, ws, a.ID, AgentAutomationInput{Enabled: ptr(true)}); !isCode(err, CodeAutomationPaused) {
			t.Fatalf("update enabled=true after raced pause = %v, want %s", err, CodeAutomationPaused)
		}
	})

	// 6. Concurrent race: two overlapping manual pauses bump version only once.
	t.Run("concurrent_manual_pause_race", func(t *testing.T) {
		a, err := svc.CreateAgentAutomation(devCtx, ws, automationInput("qa-pause-race-manual"))
		if err != nil {
			t.Fatal(err)
		}
		var first store.AgentAutomation
		racing.onGet = func(row store.AgentAutomation) {
			var rerr error
			first, rerr = rawStore.SetAgentAutomationPaused(ctx, row.ID, true, "")
			if rerr != nil {
				t.Errorf("concurrent manual pause failed: %v", rerr)
			}
		}
		got, err := svc.PauseAgentAutomation(devCtx, ws, a.ID)
		if err != nil {
			t.Fatalf("raced manual pause = %v", err)
		}
		if got.Enabled || got.NextFireAt != nil || got.Version != first.Version || !got.UpdatedAt.Equal(first.UpdatedAt) {
			t.Fatalf("raced manual pause returned %+v (want version=%d updatedAt=%v)", got, first.Version, first.UpdatedAt)
		}
	})
}
