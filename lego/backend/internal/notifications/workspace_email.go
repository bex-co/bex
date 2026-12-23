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

package notifications

import (
	"context"
	"slices"
	"strings"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

func containsAddress(addresses []string, address string) bool {
	return slices.ContainsFunc(addresses, func(a string) bool {
		return strings.EqualFold(strings.TrimSpace(a), address)
	})
}

// withoutDuplicateWorkspaceEmail drops each failure queued for a workspace's
// own email that is also queued for a member with the same address. A lookup
// that fails is an error, so the failures are projected again, not mailed
// twice.
func withoutDuplicateWorkspaceEmail(ctx context.Context, st core.WorkspaceEmailReader, identities EmailLookup, items []store.AlertEmailItem) ([]store.AlertEmailItem, error) {
	var workspaces, subjects []string
	for _, item := range items {
		if item.Subject == store.WorkspaceEmailRecipient && !slices.Contains(workspaces, item.TenantID) {
			workspaces = append(workspaces, item.TenantID)
		}
	}
	if len(workspaces) == 0 || identities == nil {
		return items, nil
	}
	members := map[string][]string{} // workspace and failure → members' subjects
	key := func(item store.AlertEmailItem) string { return item.TenantID + "\x00" + item.SourceKey }
	for _, item := range items {
		if item.Subject != store.WorkspaceEmailRecipient && slices.Contains(workspaces, item.TenantID) {
			members[key(item)] = append(members[key(item)], item.Subject)
			if !slices.Contains(subjects, item.Subject) {
				subjects = append(subjects, item.Subject)
			}
		}
	}
	if len(subjects) == 0 {
		return items, nil
	}
	own, err := st.WorkspaceEmails(ctx, workspaces)
	if err != nil {
		return nil, err
	}
	addresses, err := identities.LookupEmails(ctx, subjects)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(items, func(item store.AlertEmailItem) bool {
		return item.Subject == store.WorkspaceEmailRecipient && slices.ContainsFunc(members[key(item)], func(member string) bool {
			return strings.EqualFold(addresses[member], own[item.TenantID])
		})
	}), nil
}
