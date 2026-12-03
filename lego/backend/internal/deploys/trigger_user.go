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

// withTriggerUsers names, on each deploy a person triggered, that person:
// their usr- id and email, resolved from the stored subject in one read of
// each lookup for every deploy given, as the events feed resolves its trigger
// user (core.ResolveUserRefs). A deploy names nobody when its trigger is not a
// person's (personTriggers), when its subject is not a person's (an API key's
// client, which has no user id) or has no email (an account since deleted),
// when a lookup fails, and for a scoped API key without View workspace
// members, the permission that reads people's emails (keyPermissionOps). The
// deploy read itself never fails on it.
func (s *Service) withTriggerUsers(ctx context.Context, views []DeployView) {
	refs := make([]*core.UserRef, len(views))
	var asked []*core.UserRef
	for i, v := range views {
		if personTriggers[v.Trigger] && v.triggeredBy != "" {
			refs[i] = &core.UserRef{ID: v.triggeredBy}
			asked = append(asked, refs[i])
		}
	}
	if len(asked) == 0 {
		return
	}
	if granted, err := s.KeyGrantAllows(ctx, core.KeyWorkspaceMembers); err != nil || !granted {
		return
	}
	people := core.ResolveUserRefs(ctx, s.Emails, s.UserIDs, asked)
	for i, ref := range refs {
		if _, person := people[views[i].triggeredBy]; ref != nil && person && ref.Email != "" {
			views[i].TriggerUser = ref
		}
	}
}

// deployTriggerDetailsGQLType is Render's deploy triggerDetails (w1/m756)
// with the member bex's deploy page reads: user, the person who triggered the
// deploy, or null (withTriggerUsers). The rest of Render's trigger is flat on
// Deploy, as trigger and rollbackOf.
var deployTriggerDetailsGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "DeployTriggerDetails",
	Fields: graphql.Fields{
		"user": gqlutil.UserRefField(func(d DeployView) *core.UserRef { return d.TriggerUser }),
	},
})

// withSelectedTriggerUsers names each deploy's trigger user when the GraphQL
// selection reads triggerDetails: one read for the page, none otherwise.
func (s *Service) withSelectedTriggerUsers(p graphql.ResolveParams, views []DeployView) []DeployView {
	if gqlutil.Selects(p, "triggerDetails") {
		s.withTriggerUsers(p.Context, views)
	}
	return views
}

// gqlDeploy answers one deploy to a GraphQL selection, its trigger user named
// when the selection reads it.
func (s *Service) gqlDeploy(p graphql.ResolveParams, v DeployView, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	return s.withSelectedTriggerUsers(p, []DeployView{v})[0], nil
}
