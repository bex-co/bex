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
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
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

// LogScopesQuery resolves a log read across one or more sandbox groups: every
// requested group is authorized in the caller's workspace, and each distinct
// named sandbox ID must belong to the visible sandboxes of one of those groups.
// When Sandboxes is empty, each group resolves its visible sandboxes that
// existed during [Since, Until]. Fresh re-asks the caller's relation uncached,
// as a live tail's watchdog does.
type LogScopesQuery struct {
	GroupIDs     []string
	Sandboxes    []string
	Since, Until time.Time
	Fresh        bool
}

// LogScope is what a sandbox group read may return: the group id, the group's
// workspace, that workspace's sandbox namespace, where the shipper keeps the
// lines, and the public ids of the sandboxes to read.
type LogScope struct {
	GroupID   string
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
	// A sandbox's output is logs: the role's View service logs, which Render
	// gives Admin, Developer and Contributor and denies Viewer and Billing,
	// on top of the history read (a Viewer sees the events, not the output).
	if fresh {
		if err := s.AuthorizeFresh(ctx, core.RelCanView); err != nil {
			return ctx, err
		}
		if err := s.AuthorizeFresh(ctx, core.RelCanViewLogs); err != nil {
			return ctx, err
		}
	} else {
		if err := s.Authorize(ctx, core.RelCanView); err != nil {
			return ctx, err
		}
		if err := s.Authorize(ctx, core.RelCanViewLogs); err != nil {
			return ctx, err
		}
	}
	// Render's log reads answer every group they cannot find not found, so
	// an id of a group's shape whose xid does not decode names no group here,
	// where the group routes refuse it (w6/395).
	if kind, ok := ids.KindOf(groupID); ok && kind == ids.SandboxGroup && !ids.Is(ids.SandboxGroup, groupID) {
		return ctx, core.SandboxGroupNotFound(groupID)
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
	return LogScope{GroupID: groupID, Workspace: ws, Namespace: store.SandboxNamespace(ws)}, nil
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
	scopes, err := s.LogScopes(ctx, LogScopesQuery{
		GroupIDs:  []string{q.GroupID},
		Sandboxes: q.Sandboxes,
		Since:     q.Since,
		Until:     q.Until,
		Fresh:     q.Fresh,
	})
	if err != nil {
		return LogScope{}, err
	}
	return scopes[0], nil
}

// LogScopes authorizes every distinct group in q.GroupIDs before listing any
// group's sandboxes, then resolves q.Sandboxes across the combined visible set
// of those groups (preserving group order and deduplicating repeated IDs).
// Each named sandbox ID is associated with its owning authorized group; an
// unknown, hidden, or out-of-scope ID returns the same SANDBOX_NOT_FOUND that
// single-group LogScope returns, and a group with no matched IDs keeps an
// empty Sandboxes slice so the caller can skip it without widening to an
// unfiltered read.
func (s *Service) LogScopes(ctx context.Context, q LogScopesQuery) ([]LogScope, error) {
	if q.Fresh {
		ctx = core.WithoutRequestMemo(ctx)
	}
	groupIDs := distinctStrings(q.GroupIDs)
	if len(groupIDs) == 0 {
		if _, err := s.authorizeLogGroup(ctx, "", q.Fresh); err != nil {
			return nil, err
		}
		return nil, nil
	}
	type wsGroups struct {
		ctx      context.Context
		groupIdx map[string]int
	}
	scopes := make([]LogScope, len(groupIDs))
	var workspaces []string
	byWS := make(map[string]*wsGroups)
	for i, id := range groupIDs {
		gctx, err := s.authorizeLogGroup(ctx, id, q.Fresh)
		if err != nil {
			return nil, err
		}
		ws := s.WorkspaceOrDefault(gctx)
		scopes[i] = LogScope{
			GroupID:   id,
			Workspace: ws,
			Namespace: store.SandboxNamespace(ws),
			Sandboxes: []string{},
		}
		entry, ok := byWS[ws]
		if !ok {
			entry = &wsGroups{ctx: gctx, groupIdx: map[string]int{}}
			byWS[ws] = entry
			workspaces = append(workspaces, ws)
		}
		entry.groupIdx[id] = i
	}
	if len(q.Sandboxes) == 0 && !q.Since.IsZero() && !q.Until.IsZero() && q.Until.Before(q.Since) {
		return scopes, nil
	}
	// List each distinct workspace once and partition its visible sandboxes
	// across the requested groups in that workspace, preserving newest-first
	// order for unfiltered reads and avoiding N identical workspace listings.
	ownerIdx := make(map[string]int)
	for _, ws := range workspaces {
		entry := byWS[ws]
		boxes, err := s.workspaceLogSandboxes(entry.ctx, ws, q.Fresh)
		if err != nil {
			return nil, err
		}
		for _, box := range boxes {
			idx, ok := entry.groupIdx[box.SandboxGroupID]
			if !ok {
				continue
			}
			if len(q.Sandboxes) == 0 {
				if existedDuring(box, q.Since, q.Until) {
					scopes[idx].Sandboxes = append(scopes[idx].Sandboxes, box.ID)
				}
				continue
			}
			if _, exists := ownerIdx[box.ID]; !exists {
				ownerIdx[box.ID] = idx
			}
		}
	}
	if len(q.Sandboxes) == 0 {
		return scopes, nil
	}
	for _, id := range distinctStrings(q.Sandboxes) {
		idx, ok := ownerIdx[id]
		if !ok {
			return nil, sandboxNotFound(id)
		}
		scopes[idx].Sandboxes = append(scopes[idx].Sandboxes, id)
	}
	return scopes, nil
}

// workspaceLogSandboxes returns every live and ended sandbox of ws that the
// caller may see (newest first), memoized per request unless fresh is true.
func (s *Service) workspaceLogSandboxes(ctx context.Context, ws string, fresh bool) ([]Sandbox, error) {
	if fresh {
		return s.listFilteredRules(ctx, renderListStatuses, "", "", false)
	}
	return core.Memoized(ctx, "sandbox.workspaceLogSandboxes:"+ws, func() ([]Sandbox, error) {
		return s.listFilteredRules(ctx, renderListStatuses, "", "", false)
	})
}

func distinctStrings(in []string) []string {
	if len(in) <= 1 {
		return in
	}
	out := make([]string, 0, len(in))
	seen := make(map[string]struct{}, len(in))
	for _, v := range in {
		if _, dup := seen[v]; dup {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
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
