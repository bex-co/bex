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

	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// UserIDLookup resolves identity subjects to the own- ids already minted for
// them, minting none (*store.PGStore.LookupOwnerIDs).
type UserIDLookup interface {
	LookupOwnerIDs(ctx context.Context, subjects []string) (map[string]string, error)
}

// PublicUserIDs maps each subject that has a user id to that id's Render
// usr- spelling (w5/m277), in one read. A subject without one — an API-key
// client, a removed person never listed — is absent, and callers keep what
// they showed before. A nil lookup resolves nothing.
func PublicUserIDs(ctx context.Context, lookup UserIDLookup, subjects []string) (map[string]string, error) {
	if lookup == nil || len(subjects) == 0 {
		return nil, nil
	}
	ownIDs, err := lookup.LookupOwnerIDs(ctx, subjects)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(ownIDs))
	for subject, own := range ownIDs {
		out[subject] = ids.UserPublicID(own)
	}
	return out, nil
}

// EmailLookup resolves identity subjects to emails; a subject without one is
// absent.
type EmailLookup interface {
	LookupEmails(ctx context.Context, subjects []string) (map[string]string, error)
}

// UserRef is Render's {id, email} user object (w4/391): who triggered,
// suspended or resumed something. ID is the identity subject until
// ResolveUserRefs replaces it with the person's usr- id.
type UserRef struct {
	ID    string
	Email string
}

// ResolveUserRefs fills each ref's Email from the subject its ID names, then
// replaces the ID of each subject that has a user id with its usr- spelling
// (w5/m277): one read of each lookup for every ref and extra subject. It
// answers the subject → usr- id map, which tells a person (present) from an
// API-key client or a subject never listed (absent), for callers that name
// subjects outside a ref too. Best-effort: a lookup that fails or is nil
// leaves what it would have filled, never failing the caller's read.
func ResolveUserRefs(ctx context.Context, emails EmailLookup, userIDs UserIDLookup, refs []*UserRef, extra ...string) map[string]string {
	var subjects []string
	seen := map[string]struct{}{}
	collect := func(subject string) {
		if _, dup := seen[subject]; subject != "" && !dup {
			seen[subject] = struct{}{}
			subjects = append(subjects, subject)
		}
	}
	for _, ref := range refs {
		if ref != nil {
			collect(ref.ID)
		}
	}
	refSubjects := len(subjects)
	for _, subject := range extra {
		collect(subject)
	}
	if emails != nil && refSubjects > 0 {
		if found, err := emails.LookupEmails(ctx, subjects[:refSubjects]); err == nil {
			for _, ref := range refs {
				if ref != nil {
					ref.Email = found[ref.ID]
				}
			}
		}
	}
	public, err := PublicUserIDs(ctx, userIDs, subjects)
	if err != nil {
		return nil
	}
	for _, ref := range refs {
		if ref == nil {
			continue
		}
		if id, ok := public[ref.ID]; ok {
			ref.ID = id
		}
	}
	return public
}
