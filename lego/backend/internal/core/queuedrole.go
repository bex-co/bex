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
	"log"
	"slices"
	"time"
)

// relationRoles are the workspace relations that some role lacks, with the
// roles that hold each (deploy/gitops/authz/model.fga). A role change can take
// one of these away. can_view and can_manage_ssh_keys are not here: every role
// holds them. TestRelationRolesAreTheModels holds the list to the model.
var relationRoles = map[string][]string{
	RelCanViewActivity:  {"admin", "developer", "contributor", "viewer"},
	RelCanViewLogs:      {"admin", "developer", "contributor"},
	RelCanOperate:       {"admin", "developer", "contributor"},
	RelCanCreate:        {"admin", "developer"},
	RelCanViewSensitive: {"admin", "developer"},
	RelCanManageKeys:    {"admin", "developer"},
	RelCanViewBilling:   {"admin", "developer", "billing"},
	RelCanManage:        {"admin"},
	RelCanManageBilling: {"admin", "billing"},
}

// holds is one subject's decision, the caller's or an API key's creator's.
// OpenFGA makes it. Its yes does not count while it is still owed the subject's
// role (round-19 #3) and that role lacks the relation: a role change commits
// its membership row first, and until OpenFGA has taken it, it answers from the
// role before. Nothing is granted here, and a role that is on its way up
// refuses nobody what they already held.
//
// Every gate and every capability passes through here, so no verb has to ask
// for itself. The question comes after OpenFGA's yes to a relation that some
// role lacks, and is as fresh as the decision: a fresh one, which every write
// and every read of a secret or a bill is, costs one primary-key read; a cached
// one costs none while no role is queued (AnyRoleQueued). whose names the
// subject in the refusal.
func (b *Base) holds(ctx context.Context, subject, whose, relation, object string, fresh bool) error {
	check := b.Authz.Check
	if checker, ok := b.Authz.(FreshChecker); ok && fresh {
		check = checker.CheckFresh
	}
	allowed, err := check(ctx, "user:"+subject, relation, object)
	if err != nil {
		return authzUnavailable(ctx, err)
	}
	if !allowed {
		return ErrForbidden
	}
	roles := relationRoles[relation]
	if roles == nil || b.QueuedRole == nil {
		return nil
	}
	if !fresh && b.AnyRoleQueued != nil {
		switch some, err := b.AnyRoleQueued(ctx); {
		case err != nil:
			return checkUnavailable(ctx, "queued role lookup", err)
		case !some:
			return nil
		}
	}
	workspaceID, err := b.objectWorkspace(ctx, object)
	if err != nil || workspaceID == "" {
		return err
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

// RoleQueue answers Base.QueuedRole and, before GlanceAtRoleQueue,
// Base.AnyRoleQueued from the database (store.PGStore).
type RoleQueue interface {
	QueuedRole(ctx context.Context, workspaceID, subject string) (role string, queued bool, err error)
	AnyRoleQueued(ctx context.Context) (bool, error)
}

// QueuedRoleAfterGlance is Base.QueuedRole for a program that decides nearly
// every request uncached and serves many a second, the S3 gateway: even a fresh
// decision reads the member's row only while a look (GlanceAtRoleQueue) says
// that some role is queued. So it misses a role queued since the last look, for
// up to roleQueueGlanceTTL.
func QueuedRoleAfterGlance(queue RoleQueue) func(ctx context.Context, workspaceID, subject string) (role string, queued bool, err error) {
	return queuedRoleAfterGlance(queue, time.Now)
}

func queuedRoleAfterGlance(queue RoleQueue, now func() time.Time) func(ctx context.Context, workspaceID, subject string) (role string, queued bool, err error) {
	anyQueued := glanceAtRoleQueue(queue.AnyRoleQueued, now)
	return func(ctx context.Context, workspaceID, subject string) (string, bool, error) {
		if some, err := anyQueued(ctx); err != nil || !some {
			return "", false, err
		}
		return queue.QueuedRole(ctx, workspaceID, subject)
	}
}

const (
	// roleQueueGlanceTTL is how long one look at the role queue serves a
	// replica's decisions. The cached ones are up to PositiveTTL old themselves.
	roleQueueGlanceTTL = 5 * time.Second
	// roleQueueGlanceTimeout bounds that look: an ordinary read waits for it.
	roleQueueGlanceTimeout = time.Second
)

// GlanceAtRoleQueue is Base.AnyRoleQueued over look, which asks the database
// whether any role is queued: at most one question each roleQueueGlanceTTL,
// whatever the traffic. A database that does not answer leaves the last answer
// standing for PositiveTTL, as long as a cached decision may; after that it is
// an error, which is no yes.
func GlanceAtRoleQueue(look func(context.Context) (bool, error)) func(context.Context) (bool, error) {
	return glanceAtRoleQueue(look, time.Now)
}

func glanceAtRoleQueue(look func(context.Context) (bool, error), now func() time.Time) func(context.Context) (bool, error) {
	seen, last := TTLCache[bool]{Now: now}, TTLCache[bool]{Now: now}
	return func(ctx context.Context) (bool, error) {
		return seen.Load(ctx, "", roleQueueGlanceTTL, func(ctx context.Context) (bool, error) {
			ctx, cancel := context.WithTimeout(ctx, roleQueueGlanceTimeout)
			defer cancel()
			some, err := look(ctx)
			if err != nil {
				if before, ok := last.Get(""); ok {
					log.Printf("core: queued roles unreadable, the last answer stands: %v", err)
					return before, nil
				}
				return false, err
			}
			last.Put("", some, now().Add(PositiveTTL))
			return some, nil
		})
	}
}
