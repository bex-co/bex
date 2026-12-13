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

package sandbox

import (
	"context"
	"slices"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// A sandbox's output in the logs API (w1/m757, ADR104 § Sandbox logs).
// Render's list-logs takes a sandbox group as its `resource` and narrows it
// with `sandbox`; the logs service asks this one question and builds its
// store selector only from the answer, never from the caller's ids.

// LogScopeQuery is one sandbox group read: the group, the sandboxes the
// caller named (Render's `sandbox` filter), and the window a read without
// them covers. Fresh re-asks the caller's relation uncached, as a live
// tail's watchdog does.
type LogScopeQuery struct {
	GroupID      string
	Sandboxes    []string
	Since, Until time.Time
	Fresh        bool
}

// LogScope is what a sandbox group read may return: the group's workspace,
// that workspace's sandbox namespace, where the shipper keeps the lines, and
// the public ids of the sandboxes to read.
type LogScope struct {
	Workspace string
	Namespace string
	Sandboxes []string
}

// authorizeLogGroup scopes ctx to groupID's workspace, verifies can_view and
// can_view_logs (uncached when fresh is true), and confirms the live group
// exists in that workspace — before any sandbox listing runs.
func (s *Service) authorizeLogGroup(ctx context.Context, groupID string, fresh bool) (context.Context, error) {
	ctx, err := s.scopeGroup(ctx, groupID)
	if err != nil {
		return ctx, err
	}
	if err := s.Authorize(ctx, core.RelCanView); err != nil {
		return ctx, err
	}
	// A sandbox's output is logs: the role's View service logs, which Render
	// gives Admin, Developer and Contributor and denies Viewer and Billing,
	// on top of the history read (a Viewer sees the events, not the output).
	if err := s.Authorize(ctx, core.RelCanViewLogs); err != nil {
		return ctx, err
	}
	if fresh {
		if err := s.AuthorizeFresh(ctx, core.RelCanView); err != nil {
			return ctx, err
		}
		if err := s.AuthorizeFresh(ctx, core.RelCanViewLogs); err != nil {
			return ctx, err
		}
	}
	if _, err := s.storedGroup(ctx, groupID); err != nil {
		return ctx, err
	}
	return ctx, nil
}

// LogGroupWorkspace authorizes a read of groupID's logs and resolves its
// workspace and sandbox namespace without listing group members. Callers that
// only need the workspace plan (logRetention) or need the retention floor
// before selecting members use this instead of LogScope.
func (s *Service) LogGroupWorkspace(ctx context.Context, groupID string) (LogScope, error) {
	ctx, err := s.authorizeLogGroup(ctx, groupID, false)
	if err != nil {
		return LogScope{}, err
	}
	ws := s.WorkspaceOrDefault(ctx)
	return LogScope{Workspace: ws, Namespace: store.SandboxNamespace(ws)}, nil
}

// LogScope authorizes a read of a group's sandbox output as a read of their
// execution history (executionsTarget) that also needs can_view_logs: the
// group in a workspace the caller belongs to (an explicit ownerId binds it),
// read with can_view and can_view_logs, and the sandboxes of the group the
// caller may see, live or ended. An ordinary member sees the sandboxes they
// started and an admin every fully hardened one; another member's, an
// ownerless or incompletely hardened sandbox reads as missing (ea-sandbox.md
// § Deliberate bex divergences).
//
// A named sandbox must be one of those. Any other id, whether of another
// group, of another workspace, hidden by the boundary or unknown, is the
// same SANDBOX_NOT_FOUND an unknown id answers, and a group the caller
// cannot reach is the same SANDBOX_GROUP_NOT_FOUND. With none named it is
// every such sandbox that existed during [Since, Until], newest first.
func (s *Service) LogScope(ctx context.Context, q LogScopeQuery) (LogScope, error) {
	ctx, err := s.authorizeLogGroup(ctx, q.GroupID, q.Fresh)
	if err != nil {
		return LogScope{}, err
	}
	ws := s.WorkspaceOrDefault(ctx)
	scope := LogScope{Workspace: ws, Namespace: store.SandboxNamespace(ws), Sandboxes: []string{}}
	if len(q.Sandboxes) == 0 && !q.Since.IsZero() && !q.Until.IsZero() && q.Until.Before(q.Since) {
		return scope, nil
	}
	_, boxes, err := s.groupSandboxes(ctx, q.GroupID)
	if err != nil {
		return LogScope{}, err
	}
	if len(q.Sandboxes) == 0 {
		for _, box := range boxes {
			if existedDuring(box, q.Since, q.Until) {
				scope.Sandboxes = append(scope.Sandboxes, box.ID)
			}
		}
		return scope, nil
	}
	for _, id := range q.Sandboxes {
		if slices.Contains(scope.Sandboxes, id) {
			continue
		}
		if !slices.ContainsFunc(boxes, func(box Sandbox) bool { return box.ID == id }) {
			return LogScope{}, sandboxNotFound(id)
		}
		scope.Sandboxes = append(scope.Sandboxes, id)
	}
	return scope, nil
}

// existedDuring reports whether box can have written a line in [since,
// until]: created by its end and not ended before its start. A zero bound is
// open, and a sandbox with no creation or end time is kept.
func existedDuring(box Sandbox, since, until time.Time) bool {
	if !since.IsZero() && !until.IsZero() && until.Before(since) {
		return false
	}
	if box.CreatedAt != nil && !until.IsZero() && box.CreatedAt.After(until) {
		return false
	}
	return box.TerminatedAt == nil || since.IsZero() || !box.TerminatedAt.Before(since)
}
