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

package agentsessions

import (
	"context"
	"errors"
	"log"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// actingSubject resolves the subject that owns or filters an agent session,
// automation, attachment, or queued message for the request in ctx.
//
//   - For a human session, delegated human OAuth token, operator-provisioned
//     client (!isKey), or a deployment with no KeyCreators, it returns
//     core.SubjectFrom(ctx).
//   - For an attributed bex API key (isKey && creator != ""), it returns the
//     human member who minted the key (w34-routine/040, ADR024 I1), so
//     automations, sessions, attachments, and queued messages belong to that
//     member across mine=true filters, edits, notifications, and key rotation.
//   - For an unattributed legacy bex API key (isKey && creator == ""),
//     requireAttributed fails closed with core.ErrForbidden (used by
//     automation create/take-over, which need a human creator per ADR101 D4);
//     otherwise the key keeps its own subject while backgroundIdentity enforces
//     keyCeiling on any background work.
//   - A key-registry lookup error fails closed with core.ErrAuthzUnavailable.
func (s *Service) actingSubject(ctx context.Context, requireAttributed bool) (string, error) {
	creator, isKey, err := s.KeyCreator(ctx)
	if err != nil {
		return "", err
	}
	if isKey {
		if creator != "" {
			return creator, nil
		}
		if requireAttributed {
			return "", core.ErrForbidden
		}
	}
	return core.SubjectFrom(ctx), nil
}

// ownedByCaller reports whether the caller in ctx owns a row whose stored
// creator is owner, returning the caller's resolved acting subject. In
// addition to direct matches, a pre-existing legacy row whose owner is an
// attributed bex API key client ID matches the human member who minted that
// key (and their other attributed keys).
func (s *Service) ownedByCaller(ctx context.Context, owner string) (caller string, owned bool, err error) {
	caller, err = s.actingSubject(ctx, false)
	if err != nil || caller == "" {
		return "", false, err
	}
	if owner == caller {
		return caller, true, nil
	}
	if s.KeyCreators != nil && owner != "" {
		creator, isKey, err := s.KeyCreators.APIKeyCreator(ctx, owner)
		if err != nil {
			log.Printf("agent-sessions: API key creator lookup unavailable: %v", err)
			return "", false, core.ErrAuthzUnavailable
		}
		if isKey && creator != "" && creator == caller {
			return caller, true, nil
		}
	}
	return caller, false, nil
}

// backgroundIdentity builds the Identity a background worker (automation
// scheduler, child spawn/coordination, PR feedback, message queue) runs as for
// a stored subject (created_by / author). A human or operator-provisioned
// subject runs as MethodSession (ADR101 D4). A stored bex API key client ID
// (from a legacy row written before API-key attribution) runs as MethodOAuth2
// so core.Base.keyCeiling and twofactor.Gate still enforce its creator's
// current role, workspace binding, and login requirements instead of bypassing
// them under MethodSession. A key-registry outage fails closed with
// core.ErrAuthzUnavailable.
func (s *Service) backgroundIdentity(ctx context.Context, subject string) (core.Identity, error) {
	if s.KeyCreators != nil && subject != "" {
		_, isKey, err := s.KeyCreators.APIKeyCreator(ctx, subject)
		if err != nil {
			log.Printf("agent-sessions: API key creator lookup unavailable: %v", err)
			return core.Identity{}, core.ErrAuthzUnavailable
		}
		if isKey {
			return core.Identity{Subject: subject, ClientID: subject, Method: core.MethodOAuth2}, nil
		}
	}
	return core.Identity{Subject: subject, Method: core.MethodSession}, nil
}

type backgroundIdentityResolver interface {
	backgroundIdentity(ctx context.Context, subject string) (core.Identity, error)
}

func resolveBackgroundIdentity(ctx context.Context, sessions any, subject string) (core.Identity, error) {
	if r, ok := sessions.(backgroundIdentityResolver); ok {
		return r.backgroundIdentity(ctx, subject)
	}
	return core.Identity{Subject: subject, Method: core.MethodSession}, nil
}

func isInternalUUID(s string) bool {
	return len(s) == 36 && uuid.Validate(s) == nil
}

// publicActors maps stored actor subjects (such as agent_skills.updated_by and
// agent_skill_versions.created_by) to their client-facing usr-… Render aliases
// (ADR020, w34-routine/096).
//
//   - Human subjects (and anonymized deleted:own-… rows whose owner_ids entry
//     was retained by CleanupAccountSubject) resolve through core.PublicUserIDs
//     to usr-….
//   - Legacy rows storing a live bex API key's Hydra client UUID resolve
//     through s.KeyCreators to the human creator and then through
//     core.PublicUserIDs.
//   - Unattributed or revoked legacy key UUIDs and unmapped internal UUIDs
//     resolve to "" when UserIDs is configured so raw Kratos/Hydra UUIDs never
//     leave the server.
//   - Anonymized deleted: markers without an owner_ids row (and non-UUID test
//     subjects when UserIDs is nil or unmapped) are preserved.
func (s *Service) publicActors(ctx context.Context, raw []string) (map[string]string, error) {
	subjects := make([]string, 0, len(raw))
	for _, subj := range raw {
		if subj != "" {
			subjects = append(subjects, subj)
		}
	}
	if len(subjects) == 0 {
		return nil, nil
	}
	slices.Sort(subjects)
	subjects = slices.Compact(subjects)

	users, err := core.PublicUserIDs(ctx, s.UserIDs, subjects)
	if err != nil {
		return nil, err
	}

	var keyCreators map[string]string
	var unattributedKeys map[string]bool
	var creatorUsers map[string]string
	if s.Base != nil && s.KeyCreators != nil {
		var creatorSubjects []string
		for _, subj := range subjects {
			if users[subj] != "" || store.DeletedSubject(subj) {
				continue
			}
			creator, isKey, keyErr := s.KeyCreators.APIKeyCreator(ctx, subj)
			if keyErr != nil {
				log.Printf("agent-sessions: legacy key creator lookup unavailable: %v", keyErr)
				continue
			}
			if !isKey {
				continue
			}
			if creator != "" {
				if keyCreators == nil {
					keyCreators = make(map[string]string)
				}
				keyCreators[subj] = creator
				creatorSubjects = append(creatorSubjects, creator)
			} else {
				if unattributedKeys == nil {
					unattributedKeys = make(map[string]bool)
				}
				unattributedKeys[subj] = true
			}
		}
		if len(creatorSubjects) > 0 {
			slices.Sort(creatorSubjects)
			creatorUsers, err = core.PublicUserIDs(ctx, s.UserIDs, slices.Compact(creatorSubjects))
			if err != nil {
				return nil, err
			}
		}
	}

	out := make(map[string]string, len(subjects))
	for _, subj := range subjects {
		switch {
		case users[subj] != "":
			out[subj] = users[subj]
		case keyCreators[subj] != "":
			creator := keyCreators[subj]
			if pub := creatorUsers[creator]; pub != "" {
				out[subj] = pub
			} else if s.UserIDs == nil {
				out[subj] = creator
			} else if isInternalUUID(creator) {
				out[subj] = ""
			} else {
				out[subj] = creator
			}
		case unattributedKeys[subj]:
			out[subj] = ""
		case s.UserIDs != nil && isInternalUUID(subj):
			out[subj] = ""
		default:
			out[subj] = subj
		}
	}
	return out, nil
}

// personIDs maps each stored creator subject that names a person to that
// person's usr- id (core.PersonUserIDs): a live API key's client id reads as
// the member who minted it. A subject that names no one is absent.
func (s *Service) personIDs(ctx context.Context, subjects []string) (map[string]string, error) {
	var keys core.KeyCreatorResolver
	if s.Base != nil {
		keys = s.KeyCreators
	}
	return core.PersonUserIDs(ctx, keys, s.UserIDs, subjects)
}

// namePeople rewrites each stored person subject the fields name to the
// person's usr- id, in one lookup for all of them. A subject that names no
// person reads empty (a deployment without user ids leaves subjects as
// stored), so no read carries a client UUID or a Kratos subject; a
// value already a usr- id stays, so a view built from named parts is safe to
// name again.
func (s *Service) namePeople(ctx context.Context, fields ...*string) error {
	if s.UserIDs == nil {
		return nil // no user-id table wired (unit tests): subjects stay as stored
	}
	var subjects []string
	for _, f := range fields {
		if *f != "" && !strings.HasPrefix(*f, "usr-") {
			subjects = append(subjects, *f)
		}
	}
	if len(subjects) == 0 {
		return nil
	}
	named, err := s.personIDs(ctx, subjects)
	if err != nil {
		return err
	}
	for _, f := range fields {
		if *f != "" && !strings.HasPrefix(*f, "usr-") {
			*f = named[*f]
		}
	}
	return nil
}

// resolveCreatedBy turns each usr- value of a createdBy filter into the stored
// subject of the person it names; a raw subject stays. A usr- id that names no
// member stays as written, which no row stores, so it filters to nothing.
func (s *Service) resolveCreatedBy(ctx context.Context, values []string) ([]string, error) {
	owners, _ := s.UserIDs.(interface {
		SubjectForOwnerID(ctx context.Context, ownID string) (string, error)
	})
	out := make([]string, 0, len(values))
	for _, v := range values {
		if strings.HasPrefix(v, "usr-") && owners != nil {
			subject, err := owners.SubjectForOwnerID(ctx, ids.UserStorageID(v))
			switch {
			case errors.Is(err, store.ErrNotFound):
			case err != nil:
				return nil, err
			default:
				v = subject
			}
		}
		out = append(out, v)
	}
	return out, nil
}
