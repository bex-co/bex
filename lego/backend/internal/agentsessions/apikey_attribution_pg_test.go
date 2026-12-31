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
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

func TestAPIKeyAutomationLifecycleAndKeyRevocationPG(t *testing.T) {
	e := newSchedEnv(t, "apikey-attr-auto")
	e.fga.roles["key-alice"] = "developer"
	e.fga.roles["key-stale"] = "developer"
	creators := coretest.KeyCreators{
		"key-alice": "alice",
		"key-stale": "bob",
	}
	e.svc.KeyCreators = creators

	// 1. Create an automation via attributed API key "key-alice": Postgres stores created_by="alice".
	name := "key-owned"
	tpl := e.template()
	created, err := e.svc.CreateAgentAutomation(apiKeyCaller("key-alice"), e.ws, AgentAutomationInput{
		Name: &name,
		Triggers: []AutomationTrigger{{
			Type:     automationTriggerSchedule,
			Schedule: &AutomationSchedule{Frequency: "custom", Cron: "*/5 * * * *", Timezone: "UTC"},
		}},
		Template: &tpl,
	})
	if err != nil {
		t.Fatalf("CreateAgentAutomation(key-alice): %v", err)
	}
	if created.CreatedBy != "alice" {
		t.Fatalf("created.CreatedBy = %q, want alice", created.CreatedBy)
	}

	// Human "alice" sees it in mine=true and can update it.
	mine, err := e.svc.AgentAutomations(caller("alice"), e.ws, true, "", 20)
	if err != nil || len(mine.Automations) != 1 || mine.Automations[0].ID != created.ID {
		t.Fatalf("AgentAutomations(alice, mine=true) = %+v / %v", mine, err)
	}
	renamed := "key-owned-edited"
	if updated, err := e.svc.UpdateAgentAutomation(caller("alice"), e.ws, created.ID, AgentAutomationInput{Name: &renamed}); err != nil || updated.Name != renamed {
		t.Fatalf("UpdateAgentAutomation(alice) = %+v / %v", updated, err)
	}

	// 2. Revoking key-alice does NOT pause the automation while alice still holds can_create.
	e.fga.remove("key-alice")
	delete(creators, "key-alice")
	e.clock.Advance(5 * time.Minute) // 12:06 > nextFireAt 12:05
	e.tick()

	runs, err := e.pg.ListRuns(context.Background(), created.ID, time.Time{}, 10)
	if err != nil || len(runs) != 1 || runs[0].Outcome != store.AutomationRunStarted {
		t.Fatalf("runs after key revoke = %+v / %v, want 1 started", runs, err)
	}
	row, err := e.pg.GetAgentAutomation(context.Background(), created.ID)
	if err != nil || !row.Enabled || row.PausedReason != "" {
		t.Fatalf("automation after key revoke = enabled:%v paused:%q err:%v, want enabled", row.Enabled, row.PausedReason, err)
	}
	// Mark the started session completed so the next tick does not skip for overlap.
	if _, _, err := e.pg.FinalizeAgentSession(context.Background(), runs[0].SessionID, 1, PhaseCompleted, "", "", ""); err != nil {
		t.Fatal(err)
	}

	// 3. Demoting human creator "alice" immediately denies and pauses on the next fire.
	e.fga.roles["alice"] = "viewer"
	e.clock.Advance(5 * time.Minute) // 12:11 > nextFireAt 12:10
	e.tick()

	runs, err = e.pg.ListRuns(context.Background(), created.ID, time.Time{}, 10)
	if err != nil || len(runs) != 2 || runs[0].Outcome != store.AutomationRunDenied {
		t.Fatalf("runs after creator demote = %+v / %v, want latest denied", runs, err)
	}
	row, err = e.pg.GetAgentAutomation(context.Background(), created.ID)
	if err != nil || row.Enabled || row.PausedReason != AutomationPausedCreatorLostAccess {
		t.Fatalf("automation after creator demote = enabled:%v paused:%q err:%v, want paused creator_lost_access", row.Enabled, row.PausedReason, err)
	}

	// 4. Legacy row whose created_by is an API key ("key-stale"): demoting creator "bob"
	//    denies and pauses even while key-stale keeps a stale developer FGA tuple.
	legacy := e.automation("legacy-stale-key", "key-stale", e.clock.Now().Add(-time.Minute))
	e.fga.roles["bob"] = "viewer"
	e.tick()

	legacyRuns, err := e.pg.ListRuns(context.Background(), legacy.ID, time.Time{}, 10)
	if err != nil || len(legacyRuns) != 1 || legacyRuns[0].Outcome != store.AutomationRunDenied {
		t.Fatalf("legacy key-stale runs = %+v / %v, want 1 denied", legacyRuns, err)
	}
	legacyRow, err := e.pg.GetAgentAutomation(context.Background(), legacy.ID)
	if err != nil || legacyRow.Enabled || legacyRow.PausedReason != AutomationPausedCreatorLostAccess {
		t.Fatalf("legacy automation = enabled:%v paused:%q err:%v, want paused creator_lost_access", legacyRow.Enabled, legacyRow.PausedReason, err)
	}
}

func TestAPIKeySpawnAndFeedbackKeyCeilingPG(t *testing.T) {
	e := newSchedEnv(t, "apikey-attr-spawn")
	e.fga.roles["key-alice"] = "developer"
	e.fga.roles["key-stale"] = "developer"
	creators := coretest.KeyCreators{
		"key-alice": "alice",
		"key-stale": "bob",
	}
	e.svc.KeyCreators = creators

	// 1. Session created by attributed API key records created_by="alice" in Postgres.
	in := createInput()
	in.OwnerID = e.ws
	in.Branch = ""
	created, err := e.svc.Create(apiKeyCaller("key-alice"), in)
	if err != nil {
		t.Fatalf("Create(key-alice): %v", err)
	}
	if created.CreatedBy != "alice" {
		t.Fatalf("created.CreatedBy = %q, want alice", created.CreatedBy)
	}
	// Revoking key-alice still lets the parent spawn because its creator is "alice".
	e.fga.remove("key-alice")
	delete(creators, "key-alice")
	child, err := spawnUnder(context.Background(), e.svc, created.ID, SpawnRequest{Task: "child task"})
	if err != nil || child.CreatedBy != "alice" {
		t.Fatalf("spawnChild after key revoke = %+v / %v, want createdBy=alice", child, err)
	}

	// 2. Legacy parent session with created_by="key-stale" (stale developer FGA tuple, creator bob demoted to viewer):
	//    spawnChild, MessageChildSession, and PRFeedback must all enforce keyCeiling and deny.
	in2 := createInput()
	in2.OwnerID = e.ws
	in2.Branch = ""
	legacyParent, err := e.svc.Create(caller("bob"), in2)
	if err != nil {
		t.Fatalf("Create(bob): %v", err)
	}
	if _, err := e.pool.Exec(context.Background(), `UPDATE agent_sessions SET created_by='key-stale', phase=$2, sandbox_id=$3 WHERE id=$1`,
		legacyParent.ID, PhaseRunning, "sbx-"+legacyParent.ID); err != nil {
		t.Fatal(err)
	}
	legacyChild, err := spawnUnder(context.Background(), e.svc, legacyParent.ID, SpawnRequest{Task: "before demote"})
	if err != nil {
		t.Fatalf("spawnChild before bob demote: %v", err)
	}
	if _, _, err := e.pg.FinalizeAgentSession(context.Background(), legacyChild.ID, legacyChild.Turns, PhaseCompleted, "0123456789abcdef0123", "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(context.Background(), `UPDATE agent_sessions SET created_by='key-stale', pr_number=7, pr_url='https://github.com/bex-co/app/pull/7' WHERE id=$1`, legacyChild.ID); err != nil {
		t.Fatal(err)
	}

	// Demote bob while key-stale keeps its stale developer tuple.
	e.fga.roles["bob"] = "viewer"

	if _, err := spawnUnder(context.Background(), e.svc, legacyParent.ID, SpawnRequest{Task: "after demote"}); err == nil {
		t.Fatal("spawnChild on legacy key-stale after creator demote succeeded, want forbidden")
	}
	env := agentsession.SpawnEnvelope{
		Kind: agentsession.SpawnKind, Workspace: e.ws, SessionID: legacyParent.ID,
		PodName: "sbx-" + legacyParent.ID + "-0", PodUID: "uid-" + legacyParent.ID,
		Op: agentsession.SpawnOpMessage, ChildID: legacyChild.ID,
		Message: &agentsession.SpawnMessage{Prompt: "keep going"},
	}
	if _, err := e.svc.MessageChildSession(context.Background(), env); spawnCode(err) != SpawnCreatorForbiddenCode {
		t.Fatalf("MessageChildSession on legacy key-stale code = %q (%v), want %s", spawnCode(err), err, SpawnCreatorForbiddenCode)
	}

	// PRFeedback CI-failure steer on legacyChild must also be denied and dropped via keyCeiling.
	if _, err := e.pg.QueueAgentSessionFeedback(context.Background(), store.AgentSessionFeedback{
		SessionID: legacyChild.ID, SourceKey: "suite:99", Kind: store.FeedbackCIFailure,
		Actor: "key-stale", Body: "CI failed", HeadSHA: "0123456789abcdef0123",
	}); err != nil {
		t.Fatal(err)
	}
	fb := &PRFeedback{Sessions: e.svc, Store: e.pg, Now: e.clock.Now}
	if err := fb.RunOnce(context.Background()); err != nil {
		t.Fatalf("PRFeedback.RunOnce: %v", err)
	}
	row, err := e.pg.GetAgentSession(context.Background(), legacyChild.ID)
	if err != nil {
		t.Fatal(err)
	}
	if row.Turns != 1 {
		t.Fatalf("legacyChild turns = %d, want 1 (CI feedback must not steer demoted creator's key)", row.Turns)
	}
}

func TestAPIKeyUnboundAttachmentCrossCallerAndQuotaPG(t *testing.T) {
	e := newSchedEnv(t, "apikey-attr-att")
	e.svc.Attachments = &fakeObjects{data: map[string][]byte{}}
	e.svc.AttachmentRows = e.pg
	e.svc.AttachmentCopier = &fakeCopier{}
	e.fga.roles["key-alice"] = "developer"
	e.fga.roles["key-alice-2"] = "developer"
	e.fga.roles["key-bob"] = "developer"
	e.svc.KeyCreators = coretest.KeyCreators{
		"key-alice":   "alice",
		"key-alice-2": "alice",
		"key-bob":     "bob",
	}

	aliceCtx := caller("alice")
	keyAlice1 := apiKeyCaller("key-alice")
	keyAlice2 := apiKeyCaller("key-alice-2")
	bobCtx := caller("bob")
	keyBob := apiKeyCaller("key-bob")

	// 1. API key 1 uploads; Postgres records created_by="alice".
	//    Human alice and sibling key-alice-2 read/inline/bind/delete; bob/key-bob get 404.
	keyAtt1, err := e.svc.UploadAttachment(keyAlice1, UploadAttachmentRequest{
		OwnerID: e.ws, Name: "pg-key1.txt", Size: int64(len("pg-key-body")), Body: strings.NewReader("pg-key-body"),
	})
	if err != nil {
		t.Fatalf("UploadAttachment(key-alice): %v", err)
	}
	stored, err := e.pg.GetAgentAttachment(context.Background(), keyAtt1.ID)
	if err != nil || stored.CreatedBy != "alice" {
		t.Fatalf("PG GetAgentAttachment = %+v / %v, want created_by=alice", stored, err)
	}
	if _, data, err := e.svc.AttachmentInline(aliceCtx, keyAtt1.ID); err != nil || string(data) != "pg-key-body" {
		t.Fatalf("AttachmentInline(alice) = %q / %v", string(data), err)
	}
	if _, data, err := e.svc.AttachmentInline(keyAlice2, keyAtt1.ID); err != nil || string(data) != "pg-key-body" {
		t.Fatalf("AttachmentInline(key-alice-2) = %q / %v", string(data), err)
	}
	if _, err := e.svc.GetAttachment(bobCtx, keyAtt1.ID); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("GetAttachment(bob) = %v, want ErrNotFound", err)
	}
	if _, err := e.svc.GetAttachment(keyBob, keyAtt1.ID); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("GetAttachment(key-bob) = %v, want ErrNotFound", err)
	}

	// Sibling key-alice-2 binds key-alice's upload via real SQL bindAgentAttachments.
	in := createInput()
	in.OwnerID = e.ws
	in.Branch = ""
	in.AttachmentIDs = []string{keyAtt1.ID}
	sess, err := e.svc.Create(keyAlice2, in)
	if err != nil {
		t.Fatalf("Create(key-alice-2) binding key-alice upload: %v", err)
	}
	bound, err := e.pg.GetAgentAttachment(context.Background(), keyAtt1.ID)
	if err != nil || bound.SessionID != sess.ID {
		t.Fatalf("bound attachment = %+v / %v, want sessionID=%q", bound, err, sess.ID)
	}

	// 2. Human uploads; key-alice binds via real SQL Steer and key-alice-2 deletes another.
	if _, _, err := e.pg.FinalizeAgentSession(context.Background(), sess.ID, sess.Turns, PhaseCompleted, "", "", ""); err != nil {
		t.Fatal(err)
	}
	humanAtt1, err := e.svc.UploadAttachment(aliceCtx, UploadAttachmentRequest{
		OwnerID: e.ws, Name: "pg-human.txt", Size: int64(len("pg-human-body")), Body: strings.NewReader("pg-human-body"),
	})
	if err != nil {
		t.Fatalf("UploadAttachment(alice): %v", err)
	}
	if _, data, err := e.svc.AttachmentInline(keyAlice1, humanAtt1.ID); err != nil || string(data) != "pg-human-body" {
		t.Fatalf("AttachmentInline(key-alice) on human upload = %q / %v", string(data), err)
	}
	if _, err := e.svc.Steer(keyAlice1, SteerRequest{
		SessionID: sess.ID, Prompt: "inspect human attachment", AttachmentIDs: []string{humanAtt1.ID},
	}); err != nil {
		t.Fatalf("Steer(key-alice) binding human upload: %v", err)
	}
	humanBound, err := e.pg.GetAgentAttachment(context.Background(), humanAtt1.ID)
	if err != nil || humanBound.SessionID != sess.ID {
		t.Fatalf("human bound attachment = %+v / %v, want sessionID=%q", humanBound, err, sess.ID)
	}

	humanAtt2, err := e.svc.UploadAttachment(aliceCtx, UploadAttachmentRequest{
		OwnerID: e.ws, Name: "pg-human-del.txt", Size: 1, Body: strings.NewReader("d"),
	})
	if err != nil {
		t.Fatalf("UploadAttachment(alice) del fixture: %v", err)
	}
	if err := e.svc.DeleteAttachment(keyAlice2, humanAtt2.ID); err != nil {
		t.Fatalf("DeleteAttachment(key-alice-2) on human upload: %v", err)
	}
	if _, err := e.svc.GetAttachment(aliceCtx, humanAtt2.ID); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("GetAttachment(alice) after delete = %v, want ErrNotFound", err)
	}

	// 3. Real Postgres BeginAgentAttachment enforces one shared MaxUnboundAttachmentsPerUser
	//    quota bucket across alice, key-alice, and key-alice-2.
	callers := []context.Context{aliceCtx, keyAlice1, keyAlice2}
	for i := range store.MaxUnboundAttachmentsPerUser {
		c := callers[i%len(callers)]
		if _, err := e.svc.UploadAttachment(c, UploadAttachmentRequest{
			OwnerID: e.ws, Name: fmt.Sprintf("pg-quota-%02d.txt", i), Size: 1, Body: strings.NewReader("q"),
		}); err != nil {
			t.Fatalf("PG upload %d/%d failed: %v", i+1, store.MaxUnboundAttachmentsPerUser, err)
		}
	}
	for label, c := range map[string]context.Context{
		"alice":       aliceCtx,
		"key-alice":   keyAlice1,
		"key-alice-2": keyAlice2,
	} {
		if _, err := e.svc.UploadAttachment(c, UploadAttachmentRequest{
			OwnerID: e.ws, Name: "pg-over.txt", Size: 1, Body: strings.NewReader("q"),
		}); !errors.Is(err, core.ErrConflict) || codeOf(err) != "AGENT_ATTACHMENT_UNBOUND_QUOTA" {
			t.Fatalf("PG 51st upload as %s err = %v, want 409 AGENT_ATTACHMENT_UNBOUND_QUOTA", label, err)
		}
	}
	// Bob's independent quota bucket still accepts uploads.
	if _, err := e.svc.UploadAttachment(keyBob, UploadAttachmentRequest{
		OwnerID: e.ws, Name: "pg-bob.txt", Size: 1, Body: strings.NewReader("b"),
	}); err != nil {
		t.Fatalf("PG UploadAttachment(key-bob) while alice is at cap: %v", err)
	}
}
