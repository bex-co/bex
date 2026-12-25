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

package deploys

import (
	"context"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// personTriggers are the triggers Render's deploy page names a person for
// (w1/m756): its trigger kinds manual, api, rollback and env-update, the ones
// its helpers read triggerDetails.user for. Every other deploy names nobody,
// whoever's request opened it: an auto-deploy on a push, a deploy hook, a
// Blueprint sync, a restart, a resume, a settings save, the platform's own
// rebuild and the first deploy.
var personTriggers = map[string]bool{
	store.TriggerManual:       true,
	store.TriggerAPI:          true,
	store.TriggerRollback:     true,
	store.TriggerConfigChange: true,
}

// withPeople names, on each deploy, the people Render's deploy page names:
// who triggered it, on a deploy a person triggered (personTriggers, w1/m756),
// and who canceled it, on a canceled deploy (w1/m762). Each is a person's
// usr- id and email, resolved from the stored subject in one read of each
// lookup for every deploy given, as the events feed resolves its people
// (core.ResolveUserRefs). An API key's deploy and cancel stored its
// creator's subject (core.ActingSubject, w1/m805), so they name that member;
// one made before w1/m805 stored the key's client id, which names the key's
// creator at read time (core.KeyCreatorSubjects), as the events feed names
// her for the same deploy (w37/011). The creators cost a second read only on
// a page that names a key.
//
// A deploy names nobody when the subject is not a person's and no live key's
// with a recorded creator (a key with no recorded creator, a revoked key, any
// other client), when the person has no email (an account since deleted),
// when a lookup fails, and for a scoped API key without View workspace
// members, the permission that reads people's emails (core.KeyWorkspaceMembers). The
// deploy read itself never fails on it.
func (s *Service) withPeople(ctx context.Context, views []DeployView) {
	type ask struct {
		subject string
		ref     *core.UserRef
		named   **core.UserRef
	}
	var asks []ask
	var refs []*core.UserRef
	asking := func(subject string, named **core.UserRef) {
		ref := &core.UserRef{ID: subject}
		asks = append(asks, ask{subject, ref, named})
		refs = append(refs, ref)
	}
	for i := range views {
		v := &views[i]
		if personTriggers[v.Trigger] && v.triggeredBy != "" {
			asking(v.triggeredBy, &v.TriggerUser)
		}
		if v.Status == store.DeployCanceled && v.canceledBy != "" {
			asking(v.canceledBy, &v.CancelUser)
		}
	}
	if len(asks) == 0 {
		return
	}
	if granted, err := s.KeyGrantAllows(ctx, core.KeyWorkspaceMembers); err != nil || !granted {
		return
	}
	people := core.ResolveUserRefs(ctx, s.Emails, s.UserIDs, refs)
	if people == nil {
		// Nothing tells a person from a key, so no key's creator is asked for.
		return
	}
	var keys []string
	for _, a := range asks {
		if _, person := people[a.subject]; !person && !store.DeletedSubject(a.subject) {
			keys = append(keys, a.subject)
		}
	}
	var creators, creatorIDs map[string]string
	if s.Base != nil {
		creators = core.KeyCreatorSubjects(ctx, s.KeyCreators, keys)
	}
	var creatorRefs []*core.UserRef
	for _, a := range asks {
		if creator, ok := creators[a.subject]; ok {
			a.ref.ID, a.ref.Email = creator, ""
			creatorRefs = append(creatorRefs, a.ref)
		}
	}
	if len(creatorRefs) > 0 {
		creatorIDs = core.ResolveUserRefs(ctx, s.Emails, s.UserIDs, creatorRefs)
	}
	for _, a := range asks {
		_, named := people[a.subject]
		if creator, ok := creators[a.subject]; ok {
			_, named = creatorIDs[creator]
		}
		if named && a.ref.Email != "" {
			*a.named = a.ref
		}
	}
}

// renderTriggerAPI is Render's triggerDetails.type for a deploy an API
// request opened.
const renderTriggerAPI = "api"

// renderTriggerType is Render's triggerDetails.type for d (w1/m805), the
// values its dashboard reads (api, deploy_key, env_updated, first_build, iac,
// manual, new_commit, other, resumed, rollback, system, updated_property). A
// deploy, a manual trigger or a rollback opened with an OAuth token is "api"
// (D3), as Render's API trigger kind carries a rollback's target too; every
// other trigger keeps its kind whoever opened it. A restart is "other", as
// REST's trigger spells it (renderTrigger).
func renderTriggerType(d store.Deploy) string {
	switch d.Trigger {
	case store.TriggerAPI:
		return renderTriggerAPI
	case store.TriggerManual, store.TriggerRollback:
		if d.TriggeredWithAPIKey {
			return renderTriggerAPI
		}
		return d.Trigger
	case store.TriggerNewCommit:
		return d.Trigger
	case store.TriggerCreate:
		return "first_build"
	case store.TriggerDeployHook:
		return "deploy_key"
	case store.TriggerConfigChange:
		return "env_updated"
	case store.TriggerSettingsChange:
		return "updated_property"
	case store.TriggerServiceResumed:
		return "resumed"
	case store.TriggerDeployedByRender:
		return "system"
	case store.TriggerBlueprintSync:
		return "iac"
	default:
		return "other"
	}
}

// deployTriggerDetailsGQLType is Render's deploy triggerDetails (w1/m756)
// with the members bex's deploy page reads: user, the person who triggered
// the deploy, or null (withPeople); type, the trigger in Render's spelling;
// and userAgent, the client an API deploy came from, null for any other
// (w1/m805). type and userAgent are the deploy's own, read under View
// deploys: they name a client, not a person. The rest of Render's trigger is
// flat on Deploy, as trigger and rollbackOf.
var deployTriggerDetailsGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "DeployTriggerDetails",
	Fields: graphql.Fields{
		"user":      gqlutil.UserRefField(func(d DeployView) *core.UserRef { return d.TriggerUser }),
		"type":      gqlutil.ReqStrField(func(d DeployView) any { return d.TriggerType }),
		"userAgent": gqlutil.OptionalStrField(func(d DeployView) any { return d.TriggerUserAgent }),
	},
})

// withSelectedPeople names each deploy's people when the GraphQL selection
// reads triggerDetails or canceledBy: one read for the page, none otherwise.
func (s *Service) withSelectedPeople(p graphql.ResolveParams, views []DeployView) []DeployView {
	if gqlutil.Selects(p, "triggerDetails") || gqlutil.Selects(p, "canceledBy") {
		s.withPeople(p.Context, views)
	}
	return views
}

// gqlDeploy answers one deploy to a GraphQL selection, its people named when
// the selection reads them.
func (s *Service) gqlDeploy(p graphql.ResolveParams, v DeployView, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	return s.withSelectedPeople(p, []DeployView{v})[0], nil
}
