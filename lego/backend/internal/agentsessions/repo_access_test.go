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
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// A session works only in a repository its workspace has connected
// (w9-routine/175). The refusal is one check with one code on every surface,
// and a clone that fails later never shows its command line.

// fakeRepos reaches the repositories in reached, answers err for every other
// one when set, and records what it was asked as "<workspace> <repository>".
type fakeRepos struct {
	reached []string
	err     error
	asked   []string
}

func (f *fakeRepos) Reaches(_ context.Context, workspaceID, repository string) (bool, error) {
	f.asked = append(f.asked, workspaceID+" "+repository)
	if slices.Contains(f.reached, repository) {
		return true, nil
	}
	return false, f.err
}

func TestCreateRefusesARepositoryTheWorkspaceHasNotConnected(t *testing.T) {
	for _, surface := range []string{"REST", "GraphQL", "create_agent_session", "spawn_agent_session"} {
		t.Run(surface, func(t *testing.T) {
			svc, st, _, lifecycle := fixture()
			repos := &fakeRepos{reached: []string{"bex-co/example"}}
			svc.Repos = repos
			answer := createSessionOn(t, svc, surface, "repo", "Acme/"+marker)
			if !strings.Contains(answer, CodeRepoNotConnected) || !strings.Contains(answer, repoNotConnectedMessage) {
				t.Fatalf("answer = %s, want %s and what to do", answer, CodeRepoNotConnected)
			}
			withoutTheValue(t, surface, answer)
			if len(st.rows) != 0 || lifecycle.created != 0 {
				t.Fatalf("a refused create left %d sessions and %d sandboxes", len(st.rows), lifecycle.created)
			}
			if want := []string{"tea-a acme/" + strings.ToLower(marker)}; !slices.Equal(repos.asked, want) {
				t.Fatalf("asked %q, want %q", repos.asked, want)
			}
			if answer := createSessionOn(t, svc, surface, "repo", "bex-co/example"); strings.Contains(answer, CodeRepoNotConnected) || len(st.rows) != 1 {
				t.Fatalf("a connected repository: %s, %d sessions", answer, len(st.rows))
			}
		})
	}
}

func TestCreateNeedsNoAnswerAboutARepository(t *testing.T) {
	for name, tc := range map[string]struct {
		repos  RepoAccess
		noRepo bool
	}{
		"GitHub does not answer":       {repos: &fakeRepos{err: errors.New("github: unexpected status 503")}},
		"no GitHub App":                {},
		"a session with no repository": {repos: &fakeRepos{}, noRepo: true},
	} {
		t.Run(name, func(t *testing.T) {
			svc, _, _, _ := fixture()
			svc.Repos = tc.repos
			req := createInput()
			if tc.noRepo {
				req.Repo, req.Branch = nil, ""
			}
			if _, err := svc.Create(caller("alice"), req); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// A retry answers with the session its first send started, also after the
// connection is gone.
func TestCreateReplaysWithoutTheConnection(t *testing.T) {
	svc, _, _, _ := fixture()
	repos := &fakeRepos{reached: []string{"bex-co/example"}}
	svc.Repos = repos
	req := createInput()
	req.IdempotencyKey = str("retry-1")
	first, err := svc.Create(caller("alice"), req)
	if err != nil {
		t.Fatal(err)
	}
	repos.reached = nil
	again, err := svc.Create(caller("alice"), req)
	if err != nil || again.ID != first.ID || len(repos.asked) != 1 {
		t.Fatalf("replay = %q %v after %d questions, want %q after one", again.ID, err, len(repos.asked), first.ID)
	}
}

// Every other way a session starts goes through the same Create, and asks
// about the repository the session clones: for a fork's pull request the one
// it was opened on, which the workspace has connected.
func TestEveryKindOfSessionAsksAboutItsOwnRepository(t *testing.T) {
	for name, start := range map[string]func(*Service) error{
		"pull request takeover": func(svc *Service) error {
			_, err := svc.Create(caller("alice"), takeoverCreate())
			return err
		},
		"pull request review": func(svc *Service) error {
			_, err := svc.Create(caller("alice"), reviewCreate())
			return err
		},
		"a fork's pull request review": func(svc *Service) error {
			_, err := svc.Create(caller("alice"), forkReviewCreate())
			return err
		},
		"automation run": func(svc *Service) error {
			template, _ := json.Marshal(validAutomationTemplate())
			decision, err := svc.decideAutomationRun(context.Background(), AuditVerbFireAgentAutomation, store.ClaimedRun{
				Automation: store.AgentAutomation{ID: "aat-1", WorkspaceID: "tea-a", Name: "nightly", Enabled: true, CreatedBy: "alice", Template: template},
				Run:        store.AgentAutomationRun{AutomationID: "aat-1", FireAt: automationTestNow},
			})
			if err != nil || decision.outcome == store.AutomationRunStarted {
				return err
			}
			// The run's own record says why, in the refusal's words.
			if decision.outcome != store.AutomationRunFailedCreate || !strings.Contains(decision.errText, repoNotConnectedMessage) {
				return fmt.Errorf("run = %+v", decision)
			}
			return core.NewBadRequestError(CodeRepoNotConnected, decision.errText, nil)
		},
	} {
		t.Run(name, func(t *testing.T) {
			svc, st, _, _ := fixture()
			svc.Automations = &claimingAutomations{fakeAutomations: newFakeAutomations()}
			repos := &fakeRepos{reached: []string{"bex-co/example"}}
			svc.Repos = repos
			if err := start(svc); err != nil {
				t.Fatalf("on a connected repository: %v", err)
			}
			if want := []string{"tea-a bex-co/example"}; !slices.Equal(repos.asked, want) || len(st.rows) != 1 {
				t.Fatalf("asked %q and started %d, want %q and one", repos.asked, len(st.rows), want)
			}

			svc, st, _, _ = fixture()
			svc.Automations, svc.Repos = &claimingAutomations{fakeAutomations: newFakeAutomations()}, &fakeRepos{}
			if err := start(svc); !isCode(err, CodeRepoNotConnected) || len(st.rows) != 0 {
				t.Fatalf("on one that is not: %v, %d sessions", err, len(st.rows))
			}
		})
	}
}

// A child works in its parent's repository. Once the workspace has
// disconnected it, the parent's agent is told by the refusal's own name.
func TestAChildSessionAsksAboutItsParentsRepository(t *testing.T) {
	svc, st, _, _ := fixture()
	repos := &fakeRepos{reached: []string{"bex-co/example"}}
	svc.Repos = repos
	parent, err := svc.Create(caller("alice"), createInput())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := spawnUnder(context.Background(), svc, parent.ID, SpawnRequest{Task: "child"}); err != nil || len(repos.asked) != 2 || repos.asked[1] != "tea-a bex-co/example" {
		t.Fatalf("child on a connected repository: %v, asked %q", err, repos.asked)
	}
	repos.reached = nil
	_, err = spawnUnder(context.Background(), svc, parent.ID, SpawnRequest{Task: "another"})
	if refusal := spawnRefusal(parent.ID, err); refusal.Code != CodeRepoNotConnected || len(st.rows) != 2 {
		t.Fatalf("child after the disconnect = %+v, %d sessions", refusal, len(st.rows))
	}
}

// An automation is held to the same check when it is saved, and when someone
// makes a stored one run again. Turning one off never asks.
func TestAutomationSavesRefuseARepositoryTheWorkspaceHasNotConnected(t *testing.T) {
	a := newAutomationAdapters(t)
	repos := &fakeRepos{reached: []string{"bex-co/example"}}
	a.svc.Repos = repos
	status, created := a.rest(http.MethodPost, "/v1/agent-automations?ownerId=tea-a", automationBody("nightly"), "dev")
	id, _ := created["id"].(string)
	if status != http.StatusCreated || id == "" {
		t.Fatalf("create on a connected repository = %d %v", status, created)
	}
	path := "/v1/agent-automations/" + id
	for _, surface := range []string{"REST", "GraphQL", "MCP"} {
		for verb, target := range map[string]string{"create": "", "update": id} {
			if text := saveAutomationRepo(t, a, surface, target, "acme/widgets"); !strings.Contains(text, CodeRepoNotConnected) || !strings.Contains(text, repoNotConnectedMessage) {
				t.Errorf("%s %s = %q, want %s and what to do", surface, verb, text, CodeRepoNotConnected)
			}
		}
	}
	if len(a.fake.rows) != 1 {
		t.Fatalf("%d automations stored, want the first alone", len(a.fake.rows))
	}

	// The workspace disconnects the repository: the automation can be paused,
	// and resumes only once the repository is back.
	repos.reached = nil
	asked := len(repos.asked)
	if status, body := a.rest(http.MethodPost, path+"/pause?ownerId=tea-a", nil, "dev"); status != http.StatusOK || len(repos.asked) != asked {
		t.Fatalf("pause = %d %v after %d questions", status, body, len(repos.asked)-asked)
	}
	if status, body := a.rest(http.MethodPost, path+"/resume?ownerId=tea-a", nil, "dev"); status != http.StatusBadRequest || body["code"] != CodeRepoNotConnected {
		t.Fatalf("resume = %d %v, want %s", status, body, CodeRepoNotConnected)
	}
	repos.reached = []string{"bex-co/example"}
	if status, body := a.rest(http.MethodPost, path+"/resume?ownerId=tea-a", nil, "dev"); status != http.StatusOK {
		t.Fatalf("resume with the repository back = %d %v", status, body)
	}
}

// rawCloneFailure is what a driver from before AGENT_SESSION_CLONE_FAILED
// reports for a refused clone, as production recorded it.
const rawCloneFailure = "Command failed: git -c core.hooksPath=/dev/null -c core.fsmonitor=false clone --filter=blob:limit=1m http://bex-ssh-gateway.bex-system.svc.cluster.local:8082/git/dGVhLWEtc2FuZGJveA/YWdzLTE/YmV4LWNvL2V4YW1wbGU/YmV4LWFnZW50L3Mx .\nCloning into '.'...\nremote: forbidden\nfatal: unable to access 'http://bex-ssh-gateway.bex-system.svc.cluster.local:8082/git/dGVhLWEtc2FuZGJveA/': The requested URL returned error: 403\n (code 128)"

func TestAFailedCloneSaysWhyWithoutItsCommandLine(t *testing.T) {
	const sentence = "bex could not clone this session's repository (error: RPC failed; HTTP 502); retry the session."
	reached, lost := &fakeRepos{reached: []string{"bex-co/example"}}, &fakeRepos{}
	unanswered := &fakeRepos{err: errors.New("github: unexpected status 503")}
	for name, tc := range map[string]struct {
		report       statusReport
		repos        RepoAccess
		reason, code string
	}{
		"the driver's sentence stands":        {statusReport{Error: sentence, Code: FailureCodeCloneFailed}, reached, sentence, FailureCodeCloneFailed},
		"no sentence":                         {statusReport{Code: FailureCodeCloneFailed}, reached, cloneFailedReason, FailureCodeCloneFailed},
		"the repository was disconnected":     {statusReport{Error: sentence, Code: FailureCodeCloneFailed}, lost, repoLostReason, CodeRepoNotConnected},
		"GitHub does not answer":              {statusReport{Error: sentence, Code: FailureCodeCloneFailed}, unanswered, sentence, FailureCodeCloneFailed},
		"no GitHub App":                       {statusReport{Error: sentence, Code: FailureCodeCloneFailed}, nil, sentence, FailureCodeCloneFailed},
		"an older driver":                     {statusReport{Error: rawCloneFailure}, reached, cloneFailedReason, FailureCodeCloneFailed},
		"an older driver, and disconnected":   {statusReport{Error: rawCloneFailure}, lost, repoLostReason, CodeRepoNotConnected},
		"another failure asks nothing":        {statusReport{Error: "agent exited", Code: FailureCodeSetupFailed}, lost, "agent exited", FailureCodeSetupFailed},
		"a code only bex-api sets is dropped": {statusReport{Error: "agent exited", Code: CodeRepoNotConnected}, lost, "agent exited", ""},
	} {
		t.Run(name, func(t *testing.T) {
			tc.report.State = driverStateFailed
			raw, _ := json.Marshal(tc.report)
			c, st, _, id := completerFixture(string(raw), nil)
			c.Repos = tc.repos
			c.Reconcile(context.Background())
			row := st.rows[id]
			if row.Phase != PhaseFailed || row.FailureReason != tc.reason || row.FailureReasonCode != tc.code {
				t.Fatalf("row = %s %q %q, want failed %q %q", row.Phase, row.FailureReason, row.FailureReasonCode, tc.reason, tc.code)
			}
			for _, internal := range []string{"Command failed", "svc.cluster.local", "/git/", "core."} {
				if strings.Contains(row.FailureReason, internal) {
					t.Errorf("the reason holds %q: %s", internal, row.FailureReason)
				}
			}
		})
	}
}
