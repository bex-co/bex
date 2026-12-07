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

	"github.com/bex-co/bex/lego/backend/internal/core"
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
