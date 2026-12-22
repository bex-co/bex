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
	"log"
	"strings"

	"github.com/bex-co/bex/lego/backend/internal/core"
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

// requestingApp is the third-party OAuth app the request came through, with
// the consent it acts under, or nil for a person's session, an API key and
// bex's own clients (the CLI, the mobile app). Read it before a write's
// validation, so a consent that ends while the write runs counts as later.
func (s *Service) requestingApp(ctx context.Context) (*store.AutomationApp, error) {
	id, ok := core.IdentityFrom(ctx)
	if !ok || !id.Human || id.ClientID == "" || id.PlatformClient {
		return nil, nil
	}
	// PlatformClient is set only when authentication needed it, so a bex
	// client with granular scopes still needs the registry.
	if s.PlatformClients != nil {
		platform, err := s.PlatformClients.IsPlatformClient(ctx, id.ClientID)
		if err != nil {
			return nil, err
		}
		if platform {
			return nil, nil
		}
	}
	return &store.AutomationApp{Subject: id.Subject, ClientID: id.ClientID, AuthorizedAt: s.Now().UTC()}, nil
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

// publicActors maps stored actor subjects (such as agent_skills.updated_by and
// agent_skill_versions.created_by) to what a read shows (core.ActorIDs, ADR020,
// w34-routine/096): a person's usr- id, and no raw Kratos or Hydra UUID.
func (s *Service) publicActors(ctx context.Context, subjects []string) (map[string]string, error) {
	return core.ActorIDs(ctx, s.keyCreators(), s.UserIDs, subjects)
}

// keyCreators is the creator lookup, nil when none is wired.
func (s *Service) keyCreators() core.KeyCreatorResolver {
	if s.Base == nil {
		return nil
	}
	return s.KeyCreators
}

// personIDs maps each stored creator subject that names a person to that
// person's usr- id (core.PersonUserIDs): a live API key's client id reads as
// the member who minted it. A subject that names no one is absent.
func (s *Service) personIDs(ctx context.Context, subjects []string) (map[string]string, error) {
	return core.PersonUserIDs(ctx, s.keyCreators(), s.UserIDs, subjects)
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
	owners, _ := s.UserIDs.(store.OwnerSubjects)
	out := make([]string, 0, len(values))
	for _, v := range values {
		subject, _, err := store.PersonSubject(ctx, owners, v)
		if err != nil {
			return nil, err
		}
		out = append(out, subject)
	}
	return out, nil
}
