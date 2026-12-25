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
	"fmt"
	"slices"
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

// auditRowNames is each row's verb with the variables and secret files it names.
func auditRowNames(rows []core.AuditEvent) []string {
	out := make([]string, 0, len(rows))
	for _, ev := range rows {
		out = append(out, fmt.Sprintf("%s vars%v files%v", ev.Verb, ev.EnvVarKeys, ev.SecretFileNames))
	}
	return out
}

// w34-routine/122: every envgroups write caller of authorizeGroup (and
// SetGroupEnvironment) must authorize under WithDeferredAllowedWriteAudit so
// 400/403/404 refusals and no-ops emit zero "allowed" audit rows while real
// mutations record what they did and denied callers emit AuditDenied. A write to
// the group's contents records Render's env var events, and a per-key write over
// a variable or file the group holds records a create and a delete, as Render's
// log does (captured 2026-12-24, w9-routine/100).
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
	if _, err := svc.MoveEnvGroup(ctx, missing, nil); err == nil {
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
	if _, err := svc.MoveEnvGroup(ctx, g.ID, nil); err != nil {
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

	// 3. Real mutations record what they did.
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
	want := []string{
		"envgroups.RenameEnvGroup vars[] files[]",
		"secrets.CreateEnvVars vars[FOO] files[]", "secrets.DeleteEnvVars vars[FOO] files[]",
		"secrets.CreateEnvVars vars[NEW] files[]",
		"secrets.DeleteEnvVars vars[NEW] files[]",
		"secrets.CreateEnvVars vars[] files[app.conf]", "secrets.DeleteEnvVars vars[] files[app.conf]",
		"secrets.DeleteEnvVars vars[] files[app.conf]",
		"secrets.CreateEnvVars vars[PATCHED] files[]",
		"envgroups.DeleteEnvGroup vars[] files[]",
	}
	rows := sink.allowed()
	if got := auditRowNames(rows); !slices.Equal(got, want) {
		t.Fatalf("rows = %q, want %q", got, want)
	}
	for i, ev := range rows {
		if ev.Target != core.EnvGroupTarget(g.ID) || ev.TargetName != "shared-v2" {
			t.Errorf("%s names %s %q, want the group", want[i], ev.Target, ev.TargetName)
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

// w9-routine/100: a group created with contents, and a save that changes
// several at once, record one row per kind of change naming everything of that
// kind; the empty save that retries a rollout keeps bex's own name.
func TestEnvGroupContentWritesRecordOneRowPerKind(t *testing.T) {
	svc := newService(newFakeStore(), sampleApp("web"))
	ctx := testCtx()
	sink := &deferredAuditSink{}
	svc.Audit = sink
	rows := func() []string {
		got := auditRowNames(sink.allowed())
		sink.events = nil
		return got
	}

	if _, err := svc.CreateEnvGroup(ctx, CreateEnvGroupRequest{Name: "empty"}); err != nil {
		t.Fatal(err)
	}
	if got, want := rows(), []string{"envgroups.CreateEnvGroup vars[] files[]"}; !slices.Equal(got, want) {
		t.Errorf("empty create = %q, want %q", got, want)
	}

	g, err := svc.CreateEnvGroup(ctx, CreateEnvGroupRequest{
		Name:        "shared",
		EnvVars:     []CreateEnvVarInput{{Key: "KEEP", Value: "1"}, {Key: "CHANGE", Value: "1"}, {Key: "DROP", Value: "1"}},
		SecretFiles: []SecretFileView{{Name: "a.conf", Content: "1"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := rows(), []string{
		"envgroups.CreateEnvGroup vars[] files[]",
		"secrets.CreateEnvVars vars[CHANGE DROP KEEP] files[a.conf]",
	}; !slices.Equal(got, want) {
		t.Errorf("create = %q, want %q", got, want)
	}

	if _, err := svc.PatchEnvironment(ctx, g.ID, EnvironmentPatch{
		EnvVars: []EnvVarPatch{
			{Key: "KEEP", Value: "1", ValueSet: true}, {Key: "CHANGE", Value: "2", ValueSet: true},
			{Key: "DROP", Delete: true}, {Key: "NEW", Value: "1", ValueSet: true},
		},
		SecretFiles: []SecretFilePatch{{Name: "a.conf", Content: "2", ContentSet: true}},
		SaveMode:    SaveModeOnly,
	}); err != nil {
		t.Fatal(err)
	}
	if got, want := rows(), []string{
		"secrets.CreateEnvVars vars[NEW] files[]",
		"secrets.UpdateEnvVars vars[CHANGE] files[a.conf]",
		"secrets.DeleteEnvVars vars[DROP] files[]",
	}; !slices.Equal(got, want) {
		t.Errorf("save = %q, want %q", got, want)
	}

	if _, err := svc.SetEnvGroupVars(ctx, g.ID, []EnvVarView{{Key: "KEEP", Value: "2", ValueSet: true}}); err != nil {
		t.Fatal(err)
	}
	if got, want := rows(), []string{
		"secrets.UpdateEnvVars vars[KEEP] files[]",
		"secrets.DeleteEnvVars vars[CHANGE NEW] files[]",
	}; !slices.Equal(got, want) {
		t.Errorf("replace-all = %q, want %q", got, want)
	}

	if _, err := svc.LinkService(ctx, g.ID, "web", ""); err != nil {
		t.Fatal(err)
	}
	sink.events = nil
	if _, err := svc.PatchEnvironment(ctx, g.ID, EnvironmentPatch{SaveMode: SaveModeDeploy}); err != nil {
		t.Fatal(err)
	}
	if got, want := rows(), []string{"envgroups.PatchEnvironment vars[] files[]"}; !slices.Equal(got, want) {
		t.Errorf("rollout retry = %q, want %q", got, want)
	}
}
