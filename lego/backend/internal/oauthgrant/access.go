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

package oauthgrant

import (
	"context"
	"log"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/id"
)

// GrantWindow is how recently Hydra must have handled a consent for
// RecordGrant to record it. The dashboard reports an approval right after
// Hydra accepts it, so a consent any older is not the one being reported.
const GrantWindow = 5 * time.Minute

// grantClockSkew tolerates a Hydra clock slightly ahead of bex-api's.
const grantClockSkew = time.Minute

// listTimeout bounds the listing a revocation reads first, which only names the
// clients it ends: a slow one must not keep their access alive.
const listTimeout = 3 * time.Second

// recordTimeout bounds what follows Hydra's revocation, which no longer ends
// with the request.
const recordTimeout = 10 * time.Second

// WorkspaceLister lists the workspaces a subject belongs to.
// *store.PGStore is the production implementation.
type WorkspaceLister interface {
	SubjectWorkspaceIDs(ctx context.Context, subject string) ([]string, error)
}

// Access carries out a member's own decisions about an OAuth client's access to
// their account and records them in the audit log (w4/m454): approving it on
// the dashboard's consent page as Render's GrantOAuthAccessEvent, revoking it
// under Connected agents as RevokeOAuthAccessEvent. A grant covers every
// workspace the member belongs to, so each is recorded once in each of them,
// with the member as the actor and the client as the target. Hydra is the
// evidence of both: a row names only a client it listed for the member. An
// approval whose rows did not land is an error, which the dashboard answers by
// reporting it again; the consent itself never waits on the report. A
// revocation writes fail-open: it never fails because its audit row did not
// land.
type Access struct {
	// HydraAdminURL is Hydra's admin API (BEX_HYDRA_ADMIN_URL).
	HydraAdminURL string
	// Client calls Hydra; nil means a client with a 10 s timeout on the shared
	// Ory transport.
	Client *http.Client
	// Markers is the shared marker a revocation advances.
	Markers    Markers
	Workspaces WorkspaceLister
	Audit      core.AuditBatchSink
	// Now is the clock of the window check and the revocation rows; nil means
	// time.Now.
	Now func() time.Time
}

func (a *Access) hydra() hydraAdmin { return newHydraAdmin(a.HydraAdminURL, a.Client) }

func (a *Access) now() time.Time {
	if a.Now != nil {
		return a.Now()
	}
	return time.Now()
}

// RecordGrant records subject's approval of clientID in the consent
// consentRequestID, once in each of the subject's workspaces. The dashboard
// reports it, but Hydra is the evidence: it must list that consent for the
// pair, handled within GrantWindow, so a caller cannot record a grant they
// never gave. Hydra lists a consent only once the browser has followed the
// accepted request back to it, so an early report finds none and is repeated.
// It reports false, and records nothing, when there is no such session or the
// client is one of the platform's own (skip_consent: the bex CLI, the desktop
// and mobile apps, the ops portals), whose sign-in is not an agent being given
// access; true means Hydra vouched for the grant and its rows are in the audit
// log. Rows that did not land are an error, and the report can be repeated: the
// row ids derive from the consent's handled_at, so a repeated report of the same
// consent records nothing more.
func (a *Access) RecordGrant(ctx context.Context, subject, clientID, consentRequestID string) (bool, error) {
	sessions, err := a.hydra().consentSessions(ctx, subject)
	if err != nil {
		return false, err
	}
	i := slices.IndexFunc(sessions, func(s consentSession) bool {
		return s.ConsentRequestID == consentRequestID && s.ConsentRequest.Client.ClientID == clientID
	})
	if i < 0 {
		return false, nil
	}
	consent, now := sessions[i], a.now()
	if consent.HandledAt == nil || consent.ConsentRequest.Client.SkipConsent ||
		now.Sub(*consent.HandledAt) > GrantWindow || consent.HandledAt.Sub(now) > grantClockSkew {
		return false, nil
	}
	workspaces, err := a.Workspaces.SubjectWorkspaceIDs(ctx, subject)
	if err != nil {
		return false, err
	}
	handledAt := consent.HandledAt.UTC()
	evs := make([]core.AuditEvent, 0, len(workspaces))
	for _, workspace := range workspaces {
		ev := accessEvent(core.AuditVerbGrantOAuthAccess, subject, core.OAuthClientTarget(clientID), consent.ConsentRequest.Client.ClientName, workspace, handledAt)
		ev.ID = id.Derive(id.Audit, core.AuditVerbGrantOAuthAccess, subject, clientID, handledAt.Format(time.RFC3339Nano), workspace)
		ev.OAuthGrantScopes = consent.GrantScope
		evs = append(evs, ev)
	}
	// The dashboard gives up on one attempt after 3 s; its rows still land.
	if err := core.RecordAuditBatch(context.WithoutCancel(ctx), a.Audit, evs...); err != nil {
		return false, err
	}
	return true, nil
}

// Revoke ends clientID's access to subject's account at Hydra and on every
// bex-api replica, and answers the clients that had it: clientID, or none when
// Hydra listed no grant of theirs. Hydra answers a delete the same way whether
// or not there was a grant, so the listing is the evidence, and without it
// nothing is recorded. The delete and the marker are made either way: Hydra may
// hold a grant it does not list, and a repeat finds none listed.
func (a *Access) Revoke(ctx context.Context, subject, clientID string) ([]string, error) {
	grants := slices.DeleteFunc(a.listedGrants(ctx, subject), func(g Grant) bool { return g.ClientID != clientID })
	return a.revoke(ctx, subject, memberRevocation{
		sessions: url.Values{"client": {clientID}}, grants: grants, markers: []string{clientID},
	})
}

// RevokeAll ends every client's access to subject's account at once, the ones
// Hydra does not list included, and answers the ones it did. Beside a row for
// each of those it records one naming no client, which stands for everything
// the revocation reached. The mobile app's marker always moves, because it also
// ends the phones' alerts.
func (a *Access) RevokeAll(ctx context.Context, subject string) ([]string, error) {
	grants := a.listedGrants(ctx, subject)
	return a.revoke(ctx, subject, memberRevocation{
		sessions: url.Values{"all": {"true"}}, grants: grants,
		markers: append(clientIDs(grants), core.MobileClientID), every: true,
	})
}

// memberRevocation is what one of a member's revocations ends.
type memberRevocation struct {
	// sessions selects the consent sessions Hydra deletes.
	sessions url.Values
	// grants are the ones Hydra listed among them, each recorded by name.
	grants []Grant
	// markers are the clients whose shared marker moves.
	markers []string
	// every adds the row that stands for every client.
	every bool
}

// listedGrants are the grants a revocation can name. A listing that fails or
// stalls names none, and does not stop the revocation.
func (a *Access) listedGrants(ctx context.Context, subject string) []Grant {
	ctx, cancel := context.WithTimeout(ctx, listTimeout)
	defer cancel()
	grants, err := a.hydra().grants(ctx, subject)
	if err != nil {
		log.Printf("oauthgrant: a revocation is recorded without its clients: %v", err)
	}
	return grants
}

// revoke deletes the consent sessions at Hydra first, for the reason
// Revoker.record gives, and does nothing more when Hydra refuses. Access has
// ended after that, so the marker and the rows are written even when the caller
// has stopped waiting, and the rows even when the marker is not: a repeat, which
// the error asks for, no longer finds the grants listed.
func (a *Access) revoke(ctx context.Context, subject string, r memberRevocation) ([]string, error) {
	if _, err := a.hydra().deleteConsentSessions(ctx, subject, r.sessions); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), recordTimeout)
	defer cancel()
	err := a.Markers.RevokeOAuthClients(ctx, subject, r.markers...)
	a.recordRevoked(ctx, subject, r)
	if err != nil {
		return nil, err
	}
	return clientIDs(r.grants), nil
}

// recordRevoked writes one row in each of subject's workspaces for each grant,
// and one for every client when r says so. A grant's row ids derive from its
// approval, so two revocations that both found it listed record it once.
func (a *Access) recordRevoked(ctx context.Context, subject string, r memberRevocation) {
	if len(r.grants) == 0 && !r.every {
		return
	}
	workspaces, err := a.Workspaces.SubjectWorkspaceIDs(ctx, subject)
	if err != nil {
		log.Printf("oauthgrant: a revocation is not in the audit log: %v", err)
		return
	}
	at := a.now().UTC()
	var evs []core.AuditEvent
	for _, workspace := range workspaces {
		for _, g := range r.grants {
			ev := accessEvent(core.AuditVerbRevokeOAuthAccess, subject, core.OAuthClientTarget(g.ClientID), g.clientName, workspace, at)
			if g.HandledAt != nil {
				ev.ID = id.Derive(id.Audit, core.AuditVerbRevokeOAuthAccess, subject, g.ClientID, g.HandledAt.UTC().Format(time.RFC3339Nano), workspace)
			}
			evs = append(evs, ev)
		}
		if r.every {
			evs = append(evs, accessEvent(core.AuditVerbRevokeOAuthAccess, subject, core.OAuthAllClientsTarget, "", workspace, at))
		}
	}
	core.RecordAuditEvents(ctx, a.Audit, evs...)
}

func accessEvent(verb, subject, target, targetName, workspace string, at time.Time) core.AuditEvent {
	return core.AuditEvent{
		Caller:       subject,
		CallerMethod: core.MethodSession,
		Verb:         verb,
		Resource:     core.WorkspaceObject(workspace),
		Target:       target,
		TargetName:   targetName,
		Outcome:      core.AuditAllowed,
		At:           at,
	}
}
