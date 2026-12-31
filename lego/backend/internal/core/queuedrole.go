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

package core

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

// adminRelations are the workspace relations a Developer does not hold, with
// the roles that do (deploy/gitops/authz/model.fga). They decide the workspace
// itself: its name, members, billing, keys, login rules and protected
// environments. TestAdminRelationsAreTheModels holds the list to the model.
var adminRelations = map[string][]string{
	RelCanManage:        {"admin"},
	RelCanManageBilling: {"admin", "billing"},
}

// holds is one subject's decision, the caller's or an API key's creator's.
// OpenFGA makes it, through check. A yes to an Admin's relation does not count
// while OpenFGA is still owed the subject's role (round-19 #3) and that role
// lacks the relation: a role change commits its membership row first, and until
// OpenFGA has taken it, it answers from the role before. Nothing is granted
// here, and a role that is on its way up refuses nobody what they already held.
//
// Every gate and every capability passes through here, so no verb has to ask
// for itself. The question costs one primary-key read, and only once OpenFGA
// said yes to an Admin's relation. whose names the subject in the refusal.
func (b *Base) holds(ctx context.Context, subject, whose, relation, object string, check checkFunc) error {
	allowed, err := check(ctx, "user:"+subject, relation, object)
	if err != nil {
		return authzUnavailable(ctx, err)
	}
	if !allowed {
		return ErrForbidden
	}
	workspaceID, isWorkspace := strings.CutPrefix(object, WorkspaceObjectPrefix)
	roles := adminRelations[relation]
	if roles == nil || !isWorkspace || b.QueuedRole == nil {
		return nil
	}
	role, queued, err := b.QueuedRole(ctx, workspaceID, subject)
	switch {
	case err != nil:
		return checkUnavailable(ctx, "queued role lookup", err)
	case queued && !slices.Contains(roles, role):
		return fmt.Errorf("%w: %s workspace role change is still being applied; retry shortly", ErrForbidden, whose)
	}
	return nil
}
