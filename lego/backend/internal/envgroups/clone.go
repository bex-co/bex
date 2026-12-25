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
	"strings"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

type CloneEnvGroupRequest struct {
	Name          string `json:"name"`
	OwnerID       string `json:"ownerId,omitempty"`
	EnvironmentID string `json:"environmentId,omitempty"`
	// invalid is an argument the caller sent blank, refused once it may read
	// the source: read as left out, it copied the source's secrets into a
	// workspace nobody named (w34-routine/619), or outside the environment the
	// caller meant (w34-routine/618).
	invalid error
}

// blankCloneOwner refuses a blank ownerId on a REST or GraphQL clone. MCP calls
// the destination targetWorkspaceId.
func blankCloneOwner(ownerID *string) error {
	return core.BlankArgument(ownerID, "ownerId must name the workspace to clone into; leave it out to clone into your default workspace")
}

// blankCloneEnvironment refuses a blank environmentId on any clone.
func blankCloneEnvironment(environmentID *string) error {
	return core.BlankEnvironment(environmentID, "clone into none")
}

// CloneEnvGroup copies a consistent source snapshot entirely server-side. It
// freshly authorizes sensitive source access, separately authorizes target
// creation, takes the source revision lock across the copy, and intentionally
// supplies no service ids to the target create transaction.
func (s *Service) CloneEnvGroup(ctx context.Context, sourceID string, req CloneEnvGroupRequest) (EnvGroupView, error) {
	// Cloning reads source secret values and writes them to the new group, and
	// optionally places the clone into an environment (w34-routine/056). Check
	// the scoped API-key grant before any group lookup or lock.
	needed := []core.KeyAction{core.KeyEnvGroupsManage, core.KeyEnvGroupsValues, core.KeyEnvGroupsValuesSet}
	if strings.TrimSpace(req.EnvironmentID) != "" {
		needed = append(needed, core.KeyProjectsMove)
	}
	if err := s.RequireMissingKeyGrants(ctx, needed...); err != nil {
		return EnvGroupView{}, err
	}
	source, err := s.authorizeGroup(ctx, core.RelCanViewSensitive, sourceID)
	if err != nil {
		return EnvGroupView{}, err
	}
	// A clone copies every value of the source: in a protected environment
	// only an Admin reads them (w4/m594).
	if err := s.authorizeReveal(ctx, source); err != nil {
		return EnvGroupView{}, err
	}
	if req.invalid != nil {
		return EnvGroupView{}, req.invalid
	}
	targetCtx := core.WithWorkspace(ctx, req.OwnerID)
	if err := s.Authorize(core.WithDeferredAllowedWriteAudit(targetCtx), core.RelCanCreate); err != nil {
		return EnvGroupView{}, err
	}
	var env, files map[string]string
	err = s.withGroupContent(ctx, sourceID, s.authorizeReveal, func(ctx context.Context, source store.EnvGroup) error {
		opID, err := newGroupOpID()
		if err != nil {
			return core.ErrSecretsUnavailable
		}
		claimVersion, err := s.claimContent(ctx, source, store.EnvGroupOp{ID: opID, Kind: opKindClone})
		if err != nil {
			return err
		}
		var readErr error
		env, readErr = s.getGroupMap(ctx, source.TenantID, envPath(sourceID))
		if readErr == nil {
			files, readErr = s.getGroupMap(ctx, source.TenantID, filesPath(sourceID))
		}
		cleanupCtx, cancel := groupCleanupContext(ctx)
		defer cancel()
		if err := s.releaseContent(cleanupCtx, sourceID, claimVersion, store.EnvGroupRelease{}); err != nil {
			return envGroupRestorationFailed()
		}
		if readErr != nil {
			return core.ErrSecretsUnavailable
		}
		return nil
	})
	if err != nil {
		return EnvGroupView{}, err
	}
	create := CreateEnvGroupRequest{
		Name: req.Name, OwnerID: req.OwnerID, EnvironmentID: req.EnvironmentID,
		EnvVars:     make([]CreateEnvVarInput, 0, len(env)),
		SecretFiles: make([]SecretFileView, 0, len(files)),
	}
	for _, key := range core.SortedKeys(env) {
		create.EnvVars = append(create.EnvVars, CreateEnvVarInput{Key: key, Value: env[key], ValueSet: true})
	}
	for _, name := range core.SortedKeys(files) {
		// A stored empty file is a real empty file: it carries presence so the
		// create validation keeps it instead of refusing it as content-less.
		create.SecretFiles = append(create.SecretFiles, SecretFileView{Name: name, Content: files[name], ContentSet: true})
	}
	return s.createEnvGroupRecorded(targetCtx, "envgroups.CloneEnvGroup", create)
}
