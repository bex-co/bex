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
	"errors"
	"slices"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// scopeSandbox resolves the workspace a by-id sandbox verb acts in (w4/m172):
// an explicit ownerID or a workspace the request already names decides as
// before; otherwise the sandbox's OWN workspace does, so a member of several
// workspaces reaches a sandbox by id without ?ownerId= (Render's by-id
// sandbox endpoints take no owner). A non-member's id — like a nonexistent
// one — answers the same SANDBOX_NOT_FOUND: ownership is only discoverable in
// the caller's own workspaces (ADR072's by-id matrix exemption).
func (s *Service) scopeSandbox(ctx context.Context, ownerID, id string) (context.Context, error) {
	return s.ScopeByVisibleID(ctx, ownerID, s.sandboxOwner(id))
}

// authorizeSandbox scopes a by-id verb (scopeSandbox) and authorizes relation
// in the workspace it acts in, recording verb and any refusal. A read whose
// request names a workspace the caller holds no role in reads like a sandbox
// that is not there (authorizeNamed).
func (s *Service) authorizeSandbox(ctx context.Context, id, verb, relation string) (context.Context, error) {
	named := core.NamedWorkspace(ctx)
	ctx, err := s.scopeSandbox(ctx, "", id)
	if err != nil {
		return ctx, err
	}
	return ctx, s.authorizeNamed(ctx, named, verb, relation, sandboxNotFound(id))
}

// authorizeNamed authorizes relation in the workspace ctx acts in, recording
// verb and any refusal. A read (can_view) whose request names a workspace the
// caller holds no role in, or one that does not exist, answers notFound, the
// route's 404, as Render's sandbox reads and lists answer such an ownerId
// (w6/420, w6/m1173): ADR072's sandbox exemption holds for a named workspace
// too. A member's refusal, one with a cause of its own (a scope, a login
// requirement, a key's grant) and a write's keep their 403.
func (s *Service) authorizeNamed(ctx context.Context, named, verb, relation string, notFound error) error {
	err := s.AuthorizeAs(ctx, verb, relation)
	if relation == core.RelCanView && named != "" && core.IsRoleRefusal(err) && s.notAMember(ctx, named) {
		return notFound
	}
	return err
}

// authorizeList authorizes a list of the workspace ctx acts in: Render's 404
// `not found` for a named one the caller cannot see (authorizeNamed).
func (s *Service) authorizeList(ctx context.Context, verb string) error {
	return s.authorizeNamed(ctx, core.NamedWorkspace(ctx), verb, core.RelCanView, core.ErrNotFound)
}

// notAMember reports whether the caller holds no role in workspace. It is
// false when that cannot be told (no caller, no membership store, or the
// store failing), so the refusal the caller met stands.
func (s *Service) notAMember(ctx context.Context, workspace string) bool {
	caller, ok := core.IdentityFrom(ctx)
	if !ok || s.Workspace == nil {
		return false
	}
	member, err := s.Workspace.IsMember(ctx, caller, workspace)
	return err == nil && !member
}

// sandboxOwner is the unscoped routing read behind scopeSandbox. A live
// sandbox's truth is OpenSandbox (ADR042 D4), so it probes the caller's member
// workspaces through each one's EXISTING tenant key — looked up, never minted
// (a workspace with no key has never created a sandbox) — default first,
// stopping at the first whose namespace holds the id with matching workspace
// metadata: a sandbox in the caller's default never depends on another member
// namespace answering. An id no namespace holds is routed to the member
// workspace holding its record (recordedSandboxOwner). It only routes:
// liveOrRecorded still applies the owner/admin boundary in the chosen
// workspace. Anything it cannot decide (no membership listing) leaves the verb
// on its default-workspace path.
func (s *Service) sandboxOwner(id string) core.ResourceOwner {
	return func(ctx context.Context) ([]string, error) {
		if !validOpenSandboxID(id) || !s.enabled() || s.MemberWorkspaceIDs == nil {
			return nil, nil
		}
		caller, ok := core.IdentityFrom(ctx)
		if !ok {
			return nil, nil
		}
		members, err := s.MemberWorkspaceIDs(ctx, caller)
		if err != nil || len(members) == 0 {
			return nil, err
		}
		def, _ := s.Workspace.Tenant(ctx, caller)
		if len(members) == 1 && members[0] == def {
			return nil, nil // the verb's default path already looks there
		}
		live, err := s.liveSandboxOwner(ctx, id, members, def)
		if err != nil || live != nil {
			return live, err
		}
		return s.recordedSandboxOwner(ctx, id, members)
	}
}

// recordedSandboxOwner is the member workspace holding id's record, whatever
// the record's state: the sandbox ended (w3/m318), OpenSandbox does not list it
// yet (w22/m791), or its create settled after liveSandboxOwner asked, and it
// runs there now (w6/483). Which of these it is, the verb finds out in that
// workspace.
func (s *Service) recordedSandboxOwner(ctx context.Context, id string, members []string) ([]string, error) {
	if s.Records == nil {
		return nil, nil
	}
	return s.Records.RecordedSandboxWorkspaces(ctx, id, members)
}

// liveSandboxOwner is the member workspace whose OpenSandbox namespace holds
// id, probed default first; nil when none does.
func (s *Service) liveSandboxOwner(ctx context.Context, id string, members []string, def string) ([]string, error) {
	if s.Keys == nil {
		// Single-tenant OpenSandbox: one keyless namespace holds every
		// workspace's sandboxes, so one read names the owner.
		ws, found, err := s.probeSandbox(ctx, "", id)
		if err != nil || !found || !slices.Contains(members, ws) {
			return nil, err
		}
		return []string{ws}, nil
	}
	if i := slices.Index(members, def); i > 0 {
		members = slices.Concat([]string{def}, members[:i], members[i+1:])
	}
	for _, member := range members {
		key, minted, err := s.Keys.SandboxKeyLookup(ctx, member)
		if err != nil {
			return nil, err
		}
		if !minted {
			continue
		}
		ws, found, err := s.probeSandbox(ctx, key, id)
		if err != nil {
			return nil, err
		}
		if found && ws == member {
			return []string{member}, nil
		}
	}
	return nil, nil
}

// probeSandbox reads one sandbox's workspace metadata through tenant key.
func (s *Service) probeSandbox(ctx context.Context, key, id string) (string, bool, error) {
	raw, err := s.resolveSandbox(ctx, key, id)
	if errors.Is(err, errOpenSandboxNotFound) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	ws := raw.Metadata[metadataWorkspace]
	return ws, ws != "", nil
}
