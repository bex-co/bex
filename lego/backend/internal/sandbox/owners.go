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
	"strings"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// A sandbox and its executions belong to a person, as Render's do (an
// execution's userId is "the ID of the user the execution token was created
// for"): an API key acts as the member who minted it (core.ActingSubject), so
// a Developer reaches what their own key created, and every read names the
// person by usr- id, never by a key's client UUID (w9/m1015).

// actingSubject is the person the caller acts as: a key's creator, a session's
// own subject. "" for a caller with no identity.
func (s *Service) actingSubject(ctx context.Context) string {
	if s.Base == nil {
		id, _ := core.IdentityFrom(ctx)
		return id.Subject
	}
	return s.ActingSubject(ctx)
}

// actingOwner is the owner label a sandbox the caller creates carries.
func (s *Service) actingOwner(ctx context.Context) string {
	return ownerLabel(s.actingSubject(ctx))
}

// keyCreators is the creator lookup, nil when none is wired.
func (s *Service) keyCreators() core.KeyCreatorResolver {
	if s.Base == nil {
		return nil
	}
	return s.KeyCreators
}

// createdByCaller reports whether owner, a stored owner label that is a live
// bex API key's client id (a sandbox made through a key before w9/m1015), names
// a key the caller's person minted. acting is the caller's owner label.
func (s *Service) createdByCaller(ctx context.Context, owner, acting string) bool {
	if owner == "" || owner == "local" || strings.HasPrefix(owner, "subject-") || owner == acting {
		return false
	}
	creator, ok := core.KeyCreatorSubjects(ctx, s.keyCreators(), []string{owner})[owner]
	return ok && ownerLabel(creator) == acting
}

// personIDs maps each stored subject that names a person to that person's
// usr- id: a live key's client id through the member who minted it. A subject
// that names no one (a key with no recorded creator or a revoked one, a person
// never listed, "local", a hashed label) is absent, so no read carries a client
// UUID.
func (s *Service) personIDs(ctx context.Context, subjects []string) (map[string]string, error) {
	creators := core.KeyCreatorSubjects(ctx, s.keyCreators(), subjects)
	people := make([]string, 0, len(subjects))
	for _, subject := range subjects {
		if creator, ok := creators[subject]; ok {
			subject = creator
		}
		people = append(people, subject)
	}
	slices.Sort(people)
	users, err := core.PublicUserIDs(ctx, s.UserIDs, slices.Compact(people))
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(subjects))
	for _, subject := range subjects {
		person := subject
		if creator, ok := creators[subject]; ok {
			person = creator
		}
		if id, ok := users[person]; ok {
			out[subject] = id
		}
	}
	return out, nil
}

// nameOwners shows each sandbox's owner as its person's usr- id, in place; one
// that names no one reads empty. An owner already a usr- id stays, so a list
// built from named parts is safe to name again.
func (s *Service) nameOwners(ctx context.Context, boxes []Sandbox) error {
	var subjects []string
	for _, box := range boxes {
		if box.Owner != "" && !strings.HasPrefix(box.Owner, ids.UserPublicPrefix) {
			subjects = append(subjects, box.Owner)
		}
	}
	if len(subjects) == 0 {
		return nil
	}
	named, err := s.personIDs(ctx, subjects)
	if err != nil {
		return err
	}
	for i := range boxes {
		if boxes[i].Owner != "" && !strings.HasPrefix(boxes[i].Owner, ids.UserPublicPrefix) {
			boxes[i].Owner = named[boxes[i].Owner]
		}
	}
	return nil
}

// nameOwner is nameOwners for one sandbox.
func (s *Service) nameOwner(ctx context.Context, box Sandbox) (Sandbox, error) {
	boxes := []Sandbox{box}
	err := s.nameOwners(ctx, boxes)
	return boxes[0], err
}
