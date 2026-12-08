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
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

type deferredAuditSink struct {
	events []core.AuditEvent
}

func (s *deferredAuditSink) Record(_ context.Context, ev core.AuditEvent) error {
	s.events = append(s.events, ev)
	return nil
}

func (s *deferredAuditSink) allowed() []core.AuditEvent {
	var out []core.AuditEvent
	for _, ev := range s.events {
		if ev.Outcome == core.AuditAllowed {
			out = append(out, ev)
		}
	}
	return out
}

func (s *deferredAuditSink) denied() []core.AuditEvent {
	var out []core.AuditEvent
	for _, ev := range s.events {
		if ev.Outcome == core.AuditDenied {
			out = append(out, ev)
		}
	}
	return out
}

// w34-routine/122: every envgroups write caller of authorizeGroup (and
// SetGroupEnvironment) must authorize under WithDeferredAllowedWriteAudit so
// 400/403/404 refusals and no-ops emit zero "allowed" audit rows while real
// mutations emit one allowed row and denied callers emit AuditDenied.
func TestEnvGroupMutationsDeferAllowedAuditUntilSuccess(t *testing.T) {
	st := newFakeStore()
	svc := newService(st)
	ctx := testCtx()
	g, err := svc.CreateEnvGroup(ctx, CreateEnvGroupRequest{
		Name:        "shared",
		EnvVars:     []CreateEnvVarInput{{Key: "FOO", Value: "bar"}},
		SecretFiles: []SecretFileView{{Name: "app.conf", Content: "hello"}},
	})
	if err != nil {
		t.Fatalf("CreateEnvGroup: %v", err)
	}

	sink := &deferredAuditSink{}
	svc.Audit = sink
	missing := "evg-00000000000000000000"

	// 1. Refusals across all write verbs emit ZERO allowed rows.
	if _, err := svc.RenameEnvGroup(ctx, missing, "x"); err == nil {
		t.Fatal("RenameEnvGroup(missing) must fail")
	}
	if _, err := svc.RenameEnvGroup(ctx, g.ID, "   "); err == nil {
		t.Fatal("RenameEnvGroup(blank) must fail")
	}
	if _, err := svc.MoveEnvGroup(ctx, missing, ""); err == nil {
		t.Fatal("MoveEnvGroup(missing) must fail")
	}
	if err := svc.SetGroupEnvironment(ctx, "no-such-group", ""); err == nil {
		t.Fatal("SetGroupEnvironment(missing) must fail")
	}
	if err := svc.DeleteEnvGroup(ctx, missing); err == nil {
		t.Fatal("DeleteEnvGroup(missing) must fail")
	}
	if _, err := svc.SetEnvGroupVars(ctx, missing, []EnvVarView{{Key: "A", Value: "1", ValueSet: true}}); err == nil {
		t.Fatal("SetEnvGroupVars(missing) must fail")
	}
	if _, err := svc.SetEnvGroupVars(ctx, g.ID, []EnvVarView{{Key: "bad key!", Value: "1", ValueSet: true}}); err == nil {
		t.Fatal("SetEnvGroupVars(bad key) must fail")
	}
	if _, err := svc.SetEnvGroupVar(ctx, missing, "A", "1"); err == nil {
		t.Fatal("SetEnvGroupVar(missing) must fail")
	}
	if _, err := svc.SetEnvGroupVarInput(ctx, g.ID, EnvVarView{Key: "bad key!", Value: "1", ValueSet: true}); err == nil {
		t.Fatal("SetEnvGroupVarInput(bad key) must fail")
	}
	if err := svc.DeleteEnvGroupVar(ctx, g.ID, "DOES_NOT_EXIST"); err == nil {
		t.Fatal("DeleteEnvGroupVar(missing key) must fail")
	}
	if _, err := svc.SetEnvGroupFile(ctx, missing, "a.conf", "x"); err == nil {
		t.Fatal("SetEnvGroupFile(missing) must fail")
	}
	if _, err := svc.SetEnvGroupFile(ctx, g.ID, "../bad", "x"); err == nil {
		t.Fatal("SetEnvGroupFile(bad name) must fail")
	}
	if err := svc.DeleteEnvGroupFile(ctx, g.ID, "missing.conf"); err == nil {
		t.Fatal("DeleteEnvGroupFile(missing file) must fail")
	}
	if _, err := svc.PatchEnvironment(ctx, missing, EnvironmentPatch{SaveMode: SaveModeOnly}); err == nil {
		t.Fatal("PatchEnvironment(missing) must fail")
	}
	if _, err := svc.PatchEnvironment(ctx, g.ID, EnvironmentPatch{SaveMode: "bogus"}); err == nil {
		t.Fatal("PatchEnvironment(invalid saveMode) must fail")
	}
	if got := sink.allowed(); len(got) != 0 {
		t.Fatalf("refused envgroup writes emitted allowed audit rows: %+v", got)
	}

	// 2. No-op writes emit ZERO allowed rows.
	if _, err := svc.RenameEnvGroup(ctx, g.ID, "shared"); err != nil {
		t.Fatalf("no-op RenameEnvGroup: %v", err)
	}
	if _, err := svc.MoveEnvGroup(ctx, g.ID, ""); err != nil {
		t.Fatalf("no-op MoveEnvGroup: %v", err)
	}
	if _, err := svc.SetEnvGroupVar(ctx, g.ID, "FOO", "bar"); err != nil {
		t.Fatalf("no-op SetEnvGroupVar: %v", err)
	}
	if _, err := svc.SetEnvGroupVars(ctx, g.ID, []EnvVarView{{Key: "FOO", Value: "bar", ValueSet: true}}); err != nil {
		t.Fatalf("no-op SetEnvGroupVars: %v", err)
	}
	if _, err := svc.SetEnvGroupFile(ctx, g.ID, "app.conf", "hello"); err != nil {
		t.Fatalf("no-op SetEnvGroupFile: %v", err)
	}
	if _, err := svc.PatchEnvironment(ctx, g.ID, EnvironmentPatch{SaveMode: SaveModeOnly}); err != nil {
		t.Fatalf("no-op PatchEnvironment(save_only): %v", err)
	}
	if got := sink.allowed(); len(got) != 0 {
		t.Fatalf("no-op envgroup writes emitted allowed audit rows: %+v", got)
	}

	// 3. Real mutations emit one allowed row each with canonical verbs.
	if _, err := svc.RenameEnvGroup(ctx, g.ID, "shared-v2"); err != nil {
		t.Fatalf("real RenameEnvGroup: %v", err)
	}
	if _, err := svc.SetEnvGroupVar(ctx, g.ID, "FOO", "baz"); err != nil {
		t.Fatalf("real SetEnvGroupVar: %v", err)
	}
	if _, err := svc.SetEnvGroupVarInput(ctx, g.ID, EnvVarView{Key: "NEW", Value: "1", ValueSet: true}); err != nil {
		t.Fatalf("real SetEnvGroupVarInput: %v", err)
	}
	if err := svc.DeleteEnvGroupVar(ctx, g.ID, "NEW"); err != nil {
		t.Fatalf("real DeleteEnvGroupVar: %v", err)
	}
	if _, err := svc.SetEnvGroupFile(ctx, g.ID, "app.conf", "updated"); err != nil {
		t.Fatalf("real SetEnvGroupFile: %v", err)
	}
	if err := svc.DeleteEnvGroupFile(ctx, g.ID, "app.conf"); err != nil {
		t.Fatalf("real DeleteEnvGroupFile: %v", err)
	}
	if _, err := svc.PatchEnvironment(ctx, g.ID, EnvironmentPatch{
		EnvVars:  []EnvVarPatch{{Key: "PATCHED", Value: "yes", ValueSet: true}},
		SaveMode: SaveModeOnly,
	}); err != nil {
		t.Fatalf("real PatchEnvironment: %v", err)
	}
	if err := svc.DeleteEnvGroup(ctx, g.ID); err != nil {
		t.Fatalf("real DeleteEnvGroup: %v", err)
	}
	wantVerbs := []string{
		"envgroups.RenameEnvGroup",
		"envgroups.SetEnvGroupVar",
		"envgroups.SetEnvGroupVarInput",
		"envgroups.DeleteEnvGroupVar",
		"envgroups.SetEnvGroupFile",
		"envgroups.DeleteEnvGroupFile",
		"envgroups.PatchEnvironment",
		"envgroups.DeleteEnvGroup",
	}
	got := sink.allowed()
	if len(got) != len(wantVerbs) {
		t.Fatalf("allowed count = %d (%+v), want %d (%v)", len(got), got, len(wantVerbs), wantVerbs)
	}
	for i, w := range wantVerbs {
		if got[i].Verb != w || got[i].Target != core.EnvGroupTarget(g.ID) {
			t.Errorf("row[%d] = (%s, %s), want (%s, %s)", i, got[i].Verb, got[i].Target, w, core.EnvGroupTarget(g.ID))
		}
	}

	// 4. Denied write still emits AuditDenied.
	svc.Authz = &fakeChecker{allow: false}
	if _, err := svc.RenameEnvGroup(ctx, g.ID, "nope"); err == nil {
		t.Fatal("denied RenameEnvGroup must fail")
	}
	if len(sink.denied()) != 1 {
		t.Fatalf("denied rows = %+v, want 1", sink.denied())
	}
}
