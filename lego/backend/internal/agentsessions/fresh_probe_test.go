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
	"errors"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// demotedChecker is a replica that still caches positives the source of
// truth no longer holds: Check answers as cached does; CheckFresh refuses the
// revoked "subject relation" pairs and cannot answer for the relations down
// names.
type demotedChecker struct {
	cached  core.Checker
	revoked map[string]bool
	down    map[string]bool
}

func (c demotedChecker) Check(ctx context.Context, subject, relation, object string) (bool, error) {
	return c.cached.Check(ctx, subject, relation, object)
}

func (c demotedChecker) CheckFresh(ctx context.Context, subject, relation, object string) (bool, error) {
	if c.down[relation] {
		return false, errors.New("openfga: connection refused")
	}
	if c.revoked[subject+" "+relation] {
		return false, nil
	}
	return c.cached.Check(ctx, subject, relation, object)
}

// Who may change a session's gh is decided uncached (w22/m1213): an admin
// demoted a moment ago is refused admin_required on a positive another
// replica still caches, and a check OpenFGA cannot answer is a 503, never a
// refusal that names the wrong reason.
func TestADemotedAdminCannotChangeASessionsGitHubCLI(t *testing.T) {
	svc, _, _ := adminAndMembers(t, nil)
	cached := svc.Authz
	create := func() error {
		_, err := svc.Create(caller("admin"), CreateRequest{OwnerID: "tea-a", Repo: "bex-co/example", AgentConfig: AgentConfig{Agent: "codex", Task: "t", GitHubCLI: ptr(false)}})
		return err
	}

	svc.Authz = demotedChecker{cached: cached}
	if err := create(); err != nil {
		t.Fatalf("an admin's githubCli false = %v, want it stored", err)
	}
	svc.Authz = demotedChecker{cached: cached, revoked: map[string]bool{"user:admin " + core.RelCanManage: true}}
	if err := create(); lockedReason(err, CodeSessionGitHubCLILocked) != "admin_required" {
		t.Fatalf("a just-demoted admin's githubCli false = %v, want admin_required", err)
	}
	svc.Authz = demotedChecker{cached: cached, down: map[string]bool{core.RelCanManage: true}}
	if err := create(); !errors.Is(err, core.ErrAuthzUnavailable) {
		t.Fatalf("githubCli false with OpenFGA down = %v, want ErrAuthzUnavailable", err)
	}
}

// The spend figures are billing details, asked uncached as every billing read
// is (w22/m1213): a member whose can_view_billing was revoked a moment ago
// reads the environment without them, keeps the two verdicts every member
// reads, and so does everyone while OpenFGA cannot answer.
func TestARevokedBillingReaderSeesNoSpendFigures(t *testing.T) {
	svc, spend := spendEnvironmentService("pro", paidT1)
	spend.used, spend.balanceDue = 1_000_000, true
	cached := svc.Authz
	figures := func(checker core.Checker, who string) Environment {
		t.Helper()
		svc.Authz = checker
		env, err := svc.Environment(caller(who), "tea-a")
		if err != nil {
			t.Fatalf("%s's environment: %v", who, err)
		}
		if env.AgentModelSpendCapReached == nil || env.BillingBalanceDue == nil || !*env.BillingBalanceDue {
			t.Fatalf("%s's environment lost the verdicts every member reads", who)
		}
		return env
	}

	if env := figures(demotedChecker{cached: cached}, "dev"); env.AgentModelSpendMonthToDateUSD == nil {
		t.Fatal("a developer's environment has no spend figures, want them")
	}
	revoked := demotedChecker{cached: cached, revoked: map[string]bool{"user:dev " + core.RelCanViewBilling: true}}
	if env := figures(revoked, "dev"); env.AgentModelSpendMonthToDateUSD != nil || env.AgentModelMonthlySpendCapUSD != nil || env.TrustTier != nil {
		t.Error("a just-revoked developer still reads the spend figures")
	}
	if env := figures(revoked, "admin"); env.AgentModelSpendMonthToDateUSD == nil {
		t.Error("revoking one member withheld the admin's figures")
	}
	down := demotedChecker{cached: cached, down: map[string]bool{core.RelCanViewBilling: true}}
	if env := figures(down, "admin"); env.AgentModelSpendMonthToDateUSD != nil {
		t.Error("with OpenFGA down the admin still reads the spend figures, want them withheld")
	}
}
