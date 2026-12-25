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

package workspaces

import (
	"context"
	"log"
	"strings"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// A workspace's email (w39/m6, docs/render-artifacts/workspace-lifecycle.md):
// Render's Workspace Settings → Email, "Email address for workspace updates,
// such as system notifications.", apart from the billing email. Until an Admin
// sets one it is the owner's account email. An Admin may type any
// address, so notices go to it only while the account that verified it with
// Kratos is a member (core.WorkspaceNoticeEmail).

// WorkspaceEmailStore keeps the email a workspace set (*store.PGStore).
type WorkspaceEmailStore interface {
	core.WorkspaceEmailReader
	SetWorkspaceEmail(ctx context.Context, workspaceID, email string) error
}

// readEmails reads each workspace's email: the one it set, else its owner's
// account email, looked up only for the workspaces that set none.
func (s *Service) readEmails(ctx context.Context, ids []string) (map[string]string, error) {
	out := map[string]string{}
	if st, ok := s.Store.(WorkspaceEmailStore); ok && len(ids) > 0 {
		var err error
		if out, err = st.WorkspaceEmails(ctx, ids); err != nil {
			return nil, err
		}
	}
	var unset []string
	for _, id := range ids {
		if _, ok := out[id]; !ok {
			unset = append(unset, id)
		}
	}
	for id, email := range s.ownerEmails(ctx, unset) {
		out[id] = email
	}
	return out, nil
}

// workspaceEmails is readEmails, best-effort as ownerEmails is: when the
// stored ones cannot be read, none is answered, never the owner's in their
// place.
func (s *Service) workspaceEmails(ctx context.Context, ids []string) map[string]string {
	emails, err := s.readEmails(ctx, ids)
	if err != nil {
		log.Printf("workspaces: reading %d workspace emails: %v", len(ids), err)
	}
	return emails
}

// withEmails fills each view's Email with one read. As with the inbound IP
// rules, a workspace whose login requirement blocks the caller answers none.
func (s *Service) withEmails(ctx context.Context, views []WorkspaceView) ([]WorkspaceView, error) {
	ids := make([]string, len(views))
	for i, v := range views {
		ids[i] = v.ID
	}
	emails, err := s.readEmails(ctx, ids)
	if err != nil {
		return nil, mapStoreErr(err)
	}
	for i := range views {
		email := emails[views[i].ID]
		if views[i].requiresLogin() && s.CheckTwoFactor(ctx, views[i].ID) != nil {
			email = ""
		}
		views[i].Email = &email
	}
	return views, nil
}

// SetEmail sets a workspace's email. Admin only, on every plan, with Rename's
// export class: a delegated third-party client cannot redirect notices. The
// owner's account email stores none, so the workspace keeps following it.
func (s *Service) SetEmail(ctx context.Context, id, address string) (WorkspaceView, error) {
	if err := s.AuthorizeExportClass(ctx); err != nil {
		return WorkspaceView{}, err
	}
	id, err := s.AuthorizeWorkspace(ctx, core.RelCanManage, id)
	if err != nil {
		return WorkspaceView{}, err
	}
	st, ok := s.Store.(WorkspaceEmailStore)
	if !ok {
		return WorkspaceView{}, core.ErrWorkspacesUnavailable
	}
	normalized, err := normalizeEmail("email", address)
	if err != nil {
		return WorkspaceView{}, err
	}
	t, err := s.Store.GetTenant(ctx, id)
	if err != nil {
		return WorkspaceView{}, mapStoreErr(err)
	}
	stored, answered := normalized, normalized
	if owner := s.ownerEmail(ctx, id); strings.EqualFold(owner, normalized) {
		stored, answered = "", owner
	}
	if err := st.SetWorkspaceEmail(ctx, id, stored); err != nil {
		return WorkspaceView{}, mapStoreErr(err)
	}
	w := view(t, "admin")
	w.Email = &answered
	return w, nil
}
