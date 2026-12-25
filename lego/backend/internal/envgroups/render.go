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

package envgroups

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// renderEnvGroup is Render's envGroup, the group REST and MCP answer with. Its
// serviceLinks name each linked service as an envGroupLink object, where the
// view, and GraphQL with it, keeps the stored ids the dashboard reads
// (w5/092).
type renderEnvGroup struct {
	EnvGroupView
	ServiceLinks []serviceLink `json:"serviceLinks"`
}

// serviceLink is Render's envGroupLink.
type serviceLink struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"`
}

// renderEnvGroups renders views, listing the services of each workspace with a
// linked group once. A link whose service is gone or being deleted, deleted
// outside the API or not created yet, is left out: a Render link names a live
// service.
func (s *Service) renderEnvGroups(ctx context.Context, views []EnvGroupView) ([]renderEnvGroup, error) {
	services := map[string]map[string]*appv1alpha1.App{}
	out := make([]renderEnvGroup, 0, len(views))
	for _, view := range views {
		links := make([]serviceLink, 0, len(view.ServiceLinks))
		if len(view.ServiceLinks) > 0 {
			byID, listed := services[view.OwnerID]
			if !listed {
				apps, err := s.linkCandidates(ctx, view.OwnerID)
				if err != nil {
					return nil, err
				}
				byID = make(map[string]*appv1alpha1.App, len(apps))
				for i := range apps {
					if apps[i].DeletionTimestamp.IsZero() {
						byID[core.AppPublicID(&apps[i])] = &apps[i]
					}
				}
				services[view.OwnerID] = byID
			}
			for _, link := range view.ServiceLinks {
				if a, ok := byID[link]; ok {
					links = append(links, serviceLink{ID: link, Name: core.DisplayedAppName(a), Type: resourcemeta.ServiceTypeShort(a.Spec.Type)})
				}
			}
		}
		out = append(out, renderEnvGroup{EnvGroupView: view, ServiceLinks: links})
	}
	return out, nil
}

// rendered renders the group a read returned, passing its error through, so
// each read stays one call: s.rendered(ctx)(s.GetEnvGroup(ctx, id)).
func (s *Service) rendered(ctx context.Context) func(EnvGroupView, error) (renderEnvGroup, error) {
	return func(view EnvGroupView, err error) (renderEnvGroup, error) {
		if err != nil {
			return renderEnvGroup{}, err
		}
		out, err := s.renderEnvGroups(ctx, []EnvGroupView{view})
		if err != nil {
			return renderEnvGroup{}, err
		}
		return out[0], nil
	}
}

// committed is rendered for a write. The write has committed by then, so a
// failure to name its links answers them empty and is logged, rather than
// failing a call a retry cannot repeat: a create would find its name taken.
func (s *Service) committed(ctx context.Context) func(EnvGroupView, error) (renderEnvGroup, error) {
	return func(view EnvGroupView, err error) (renderEnvGroup, error) {
		if err != nil {
			return renderEnvGroup{}, err
		}
		out, err := s.renderEnvGroups(ctx, []EnvGroupView{view})
		if err != nil {
			log.Printf("envgroups: group %s: name its linked services: %v", view.ID, err)
			return renderEnvGroup{EnvGroupView: view, ServiceLinks: []serviceLink{}}, nil
		}
		return out[0], nil
	}
}

// revealedEnvGroup is the group REST answers with: Render's envGroup requires
// `value` on every envVar and `content` on every secretFile (w8/182), where the
// shared view keeps them off (the dashboard, GraphQL and MCP reveal per key). The
// outer SecretFiles shadows the embedded view's masked one so an empty file
// reads `content:""`.
type revealedEnvGroup struct {
	renderEnvGroup
	SecretFiles []SecretFileContent `json:"secretFiles"`
}

// AuditVerbRevealEnvGroup is the audit verb of the can_view_sensitive check that
// decides whether a REST response carries a group's values and file contents.
const AuditVerbRevealEnvGroup = "envgroups.RevealEnvGroup"

// retrieved is the group a REST read answers. Render's envGroup omits envVars
// and secretFiles "if the caller doesn't have the permission to read the
// environment group's secret values" (its 2026-11-16 contract, w8/m442), so a
// caller refused can_view_sensitive gets the group without them, from a probe
// that records nothing: nothing is revealed or denied. Every other caller goes
// through revealedOne's audited, fresh check, so a check that cannot be answered
// still fails the read rather than hiding values that exist. In a protected
// environment only Admins read them (render.com/docs/projects; w4/m594), so a
// non-Admin there is such a caller too (valuesWithheld).
func (s *Service) retrieved(ctx context.Context, group renderEnvGroup) (any, error) {
	if s.CanDecisionOn(ctx, core.RelCanViewSensitive, core.WorkspaceObject(group.OwnerID)).Outcome == core.DecisionDenied ||
		s.valuesWithheld(ctx, group) {
		return envGroupMeta(group), nil
	}
	// A scoped API key not granted the values reads the group without them,
	// as a member without can_view_sensitive does (w9/m496).
	if granted, err := s.KeyGrantAllows(ctx, core.KeyEnvGroupsValues); err != nil {
		return nil, err
	} else if !granted {
		return envGroupMeta(group), nil
	}
	return s.revealedOne(ctx, group, false)
}

// revealGroups fills each group's values and file contents from the store, for
// the REST read shapes. It is a sensitive read: every group is authorized for
// can_view_sensitive and re-asserted uncached, like the per-key reveals, and a
// caller without it is refused (retrieved serves a read's caller without it
// the group with no values instead). A read (not a write's response) of a
// group's values records Render's ViewEnvVarValuesEvent for it (w4/m321).
func (s *Service) revealGroups(ctx context.Context, groups []renderEnvGroup, read bool) ([]revealedEnvGroup, error) {
	// REST's reads and write responses reach this from route closures, whose names
	// a derived verb would record (w21/093).
	ctx = core.WithAuditVerb(ctx, AuditVerbRevealEnvGroup)
	out := make([]revealedEnvGroup, 0, len(groups))
	for _, group := range groups {
		g, err := s.authorizeGroup(ctx, core.RelCanViewSensitive, group.ID)
		if err != nil {
			return nil, err
		}
		if err := s.authorizeReveal(ctx, g); err != nil {
			return nil, err
		}
		var contents groupContents
		if group.writtenContents != nil {
			// The create itself just wrote these contents (w4/m242): reveal
			// them directly instead of re-reading a store whose read may lag
			// or fail in the window right after the write.
			contents = *group.writtenContents
		} else if err := s.withGroupContentRead(ctx, group.ID, groupBeingChanged(), s.authorizeReveal, func(ctx context.Context, g store.EnvGroup) error {
			// The names come from the row the values are read under: group may
			// have been read during a save, whose row shows none, or before one
			// that changed them.
			group.EnvGroupView = viewOf(g)
			var err error
			contents, err = s.readGroupContents(ctx, g)
			// A group with nothing saved yet has no maps: it reveals as empty.
			if errors.Is(err, core.ErrNotFound) {
				contents, err = groupContents{}, nil
			}
			return err
		}); err != nil {
			return nil, err
		}
		// A contents map missing a listed key is not an empty group: it is a
		// read that has not caught up with the write. Fail rather than invent
		// blank values for keys the group lists (w4/m242).
		for _, v := range group.EnvVars {
			if _, ok := contents.env[v.Key]; !ok {
				return nil, fmt.Errorf("env group %s contents are not readable yet", group.ID)
			}
		}
		for _, f := range group.SecretFiles {
			if _, ok := contents.files[f.Name]; !ok {
				return nil, fmt.Errorf("env group %s contents are not readable yet", group.ID)
			}
		}
		revealed := revealedEnvGroup{renderEnvGroup: group, SecretFiles: make([]SecretFileContent, 0, len(group.SecretFiles))}
		revealed.EnvVars = slices.Clone(group.EnvVars)
		for i, v := range revealed.EnvVars {
			revealed.EnvVars[i].Value, revealed.EnvVars[i].ValueSet = contents.env[v.Key], true
		}
		for _, f := range group.SecretFiles {
			revealed.SecretFiles = append(revealed.SecretFiles, SecretFileContent{Name: f.Name, Content: contents.files[f.Name]})
		}
		if read && len(revealed.EnvVars) > 0 {
			s.recordValuesViewed(ctx, g)
		}
		out = append(out, revealed)
	}
	return out, nil
}

// revealedOne is revealGroups for the single-group shapes. A group a write has
// already committed is answered masked, with the failure logged, when its values
// cannot be revealed: a retry cannot repeat the write.
func (s *Service) revealedOne(ctx context.Context, group renderEnvGroup, committed bool) (any, error) {
	// A write's response reveals the whole group's values, not only the ones
	// the write set, so a scoped key not granted them, or whose grant cannot
	// be read, gets the group a read gives it: without its variables, files
	// or revision (w9/m496, w36/m921).
	if committed && !s.namesShown(ctx) {
		return envGroupMeta(group), nil
	}
	out, err := s.revealGroups(ctx, []renderEnvGroup{group}, !committed)
	if err != nil {
		if committed {
			log.Printf("envgroups: group %s: reveal values for the write response: %v", group.ID, err)
			return group, nil
		}
		return nil, err
	}
	return out[0], nil
}

// committedRevealed is committed for a REST write response: the envGroup with
// its values and file contents, as Render's schema requires (w8/182).
func (s *Service) committedRevealed(ctx context.Context) func(EnvGroupView, error) (any, error) {
	return func(view EnvGroupView, err error) (any, error) {
		group, err := s.committed(ctx)(view, err)
		if err != nil {
			return nil, err
		}
		return s.revealedOne(ctx, group, true)
	}
}
