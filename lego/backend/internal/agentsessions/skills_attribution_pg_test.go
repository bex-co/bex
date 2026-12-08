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
	"testing"

	"github.com/google/uuid"

	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// TestAgentSkillAPIKeyAttributionAndAccountDeletionPG proves against real
// Postgres that skills created and updated with an attributed API key store
// the human creator's subject in agent_skills.updated_by and
// agent_skill_versions.created_by, emit the member's usr-… public ID on read,
// and are anonymized by CleanupAccountSubject on account deletion
// (w34-routine/096).
func TestAgentSkillAPIKeyAttributionAndAccountDeletionPG(t *testing.T) {
	e := newSchedEnv(t, "skill-attr-pg")
	ctx := context.Background()

	adminSub := uuid.NewString()
	adminKeyID := uuid.NewString()
	e.fga.roles[adminSub] = "admin"
	e.fga.roles[adminKeyID] = "admin"
	e.svc.KeyCreators = coretest.KeyCreators{adminKeyID: adminSub}
	e.svc.Skills = e.pg
	e.svc.UserIDs = e.pg

	adminOwnID, err := e.pg.OwnerIDForSubject(ctx, adminSub)
	if err != nil {
		t.Fatalf("OwnerIDForSubject: %v", err)
	}
	adminPubID := ids.UserPublicID(adminOwnID)
	t.Cleanup(func() {
		_, _ = e.pg.Pool.Exec(context.Background(), `DELETE FROM owner_ids WHERE own_id = $1`, adminOwnID)
	})

	keyCtx := apiKeyCaller(adminKeyID)
	created, err := e.svc.CreateAgentSkill(keyCtx, e.ws, AgentSkillInput{
		Name:        str("pg-api-key-skill"),
		Description: str("Created via API key"),
		Body:        str("# Skill\nv1\n"),
	})
	if err != nil {
		t.Fatalf("CreateAgentSkill: %v", err)
	}
	if created.UpdatedBy != adminPubID {
		t.Fatalf("created.UpdatedBy = %q, want %q", created.UpdatedBy, adminPubID)
	}

	updated, err := e.svc.UpdateAgentSkill(keyCtx, e.ws, created.ID, AgentSkillInput{
		Body: str("# Skill\nv2\n"),
	})
	if err != nil {
		t.Fatalf("UpdateAgentSkill: %v", err)
	}
	if updated.UpdatedBy != adminPubID || updated.Version != 2 {
		t.Fatalf("updated = (%+v), want updatedBy=%q version=2", updated, adminPubID)
	}

	// Raw Postgres rows must hold the human creator's subject, never the API key UUID.
	rawSkill, err := e.pg.GetAgentSkill(ctx, created.ID)
	if err != nil || rawSkill.UpdatedBy != adminSub {
		t.Fatalf("raw agent_skills.updated_by = (%q, %v), want %q", rawSkill.UpdatedBy, err, adminSub)
	}
	rawVers, err := e.pg.ListAgentSkillVersions(ctx, created.ID, 0, 10)
	if err != nil || len(rawVers) != 2 {
		t.Fatalf("raw versions = (%d, %v), want 2", len(rawVers), err)
	}
	for _, v := range rawVers {
		if v.CreatedBy != adminSub {
			t.Fatalf("raw agent_skill_versions v%d created_by = %q, want %q", v.Version, v.CreatedBy, adminSub)
		}
	}

	// Service reads emit the usr-… public ID.
	vers, err := e.svc.AgentSkillVersions(caller(adminSub), e.ws, created.ID, "", 10)
	if err != nil || len(vers.Versions) != 2 {
		t.Fatalf("AgentSkillVersions = (%+v, %v), want 2", vers, err)
	}
	for _, v := range vers.Versions {
		if v.CreatedBy != adminPubID {
			t.Fatalf("AgentSkillVersions v%d createdBy = %q, want %q", v.Version, v.CreatedBy, adminPubID)
		}
	}

	// Account deletion anonymizes both agent_skills.updated_by and agent_skill_versions.created_by.
	marker := "deleted:" + adminOwnID
	if err := e.pg.CleanupAccountSubject(ctx, adminSub, marker); err != nil {
		t.Fatalf("CleanupAccountSubject: %v", err)
	}
	rawSkill, err = e.pg.GetAgentSkill(ctx, created.ID)
	if err != nil || rawSkill.UpdatedBy != marker {
		t.Fatalf("after CleanupAccountSubject, agent_skills.updated_by = (%q, %v), want %q", rawSkill.UpdatedBy, err, marker)
	}
	rawVers, err = e.pg.ListAgentSkillVersions(ctx, created.ID, 0, 10)
	if err != nil || len(rawVers) != 2 {
		t.Fatalf("raw versions after cleanup = (%d, %v)", len(rawVers), err)
	}
	for _, v := range rawVers {
		if v.CreatedBy != marker {
			t.Fatalf("after CleanupAccountSubject, version %d created_by = %q, want %q", v.Version, v.CreatedBy, marker)
		}
	}

	// Reads after deletion continue projecting the retained owner_ids mapping to usr-… (no raw UUID or marker leak).
	viewerSub := uuid.NewString()
	e.fga.roles[viewerSub] = "developer"
	afterSkill, err := e.svc.AgentSkill(caller(viewerSub), e.ws, created.ID)
	if err != nil || afterSkill.UpdatedBy != adminPubID {
		t.Fatalf("AgentSkill after cleanup = (%q, %v), want %q", afterSkill.UpdatedBy, err, adminPubID)
	}
	afterVers, err := e.svc.AgentSkillVersions(caller(viewerSub), e.ws, created.ID, "", 10)
	if err != nil || len(afterVers.Versions) != 2 {
		t.Fatalf("AgentSkillVersions after cleanup = (%+v, %v)", afterVers, err)
	}
	for _, v := range afterVers.Versions {
		if v.CreatedBy != adminPubID {
			t.Fatalf("version %d createdBy after cleanup = %q, want %q", v.Version, v.CreatedBy, adminPubID)
		}
	}
}
