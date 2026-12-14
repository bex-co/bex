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

package apps

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// prioritizedRoute is one create-time redirect/rewrite rule carrying Render's
// optional 0-based priority (routePost.priority, w4/751).
type prioritizedRoute struct {
	route    StaticRouteView
	priority *int
}

// orderCreateRoutes validates each route's priority (>= 0) and orders the list
// by ascending priority: routes with a priority come first, ties keep their
// array order, and routes without a priority keep their array order after
// those with one ("Defaults to last in the priority list", Render's routePost
// contract, w4/751).
func orderCreateRoutes(in []prioritizedRoute) ([]StaticRouteView, error) {
	if len(in) == 0 {
		return nil, nil
	}
	for i, r := range in {
		if r.priority != nil && *r.priority < 0 {
			return nil, fmt.Errorf("%w: routes[%d].priority must be 0 or more", core.ErrBadRequest, i)
		}
	}
	ordered := slices.Clone(in)
	slices.SortStableFunc(ordered, func(a, b prioritizedRoute) int {
		switch {
		case a.priority == nil && b.priority == nil:
			return 0
		case a.priority == nil:
			return 1
		case b.priority == nil:
			return -1
		default:
			return cmp.Compare(*a.priority, *b.priority)
		}
	})
	out := make([]StaticRouteView, len(ordered))
	for i, r := range ordered {
		out[i] = r.route
	}
	return out, nil
}

// static_rules.go is Render's single-rule static-site edge operations
// (add-headers, delete-header, add-route, patch-route, delete-route, w8/137)
// over the same spec lists the bulk SetRoutes/SetHeaders replace. A rule's id
// derives from its content (withRuleIDs), so each edit finds its rule by
// recomputing the ids of the list it is applied to: the fresh one inside the
// patch, so a concurrent edit is never overwritten.

// authorizeStaticSiteEdit authorizes a static-site rule write under deferred
// allowed-write audit and verifies the target is a static_site.
func (s *Service) authorizeStaticSiteEdit(ctx context.Context, name string) (*appv1alpha1.App, error) {
	// Routes and headers are content/security mutations (round-5 finding 11).
	a, err := s.AuthorizeApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, name)
	if err != nil {
		return nil, err
	}
	return requireStaticSiteApp(a, name)
}

// authorizeStaticSiteEditAs is authorizeStaticSiteEdit with the audit verb
// named by the caller, for an adapter head that reaches the seam through a
// closure (see authorizeMoveRoute).
func (s *Service) authorizeStaticSiteEditAs(ctx context.Context, verb, name string) (*appv1alpha1.App, error) {
	a, err := s.AuthorizeAppAs(core.WithDeferredAllowedWriteAudit(ctx), verb, core.RelCanCreate, name)
	if err != nil {
		return nil, err
	}
	return requireStaticSiteApp(a, name)
}

func requireStaticSiteApp(a *appv1alpha1.App, name string) (*appv1alpha1.App, error) {
	if err := requireStaticSite(a, name); err != nil {
		return nil, err
	}
	return a, nil
}

// authorizeMoveRoute is MoveRoute's authorization head: REST's patch-route
// adapter runs it before judging the body's priority presence, so an
// unauthorized caller reads the authz refusal, never that 400. MoveRoute
// re-runs the head on its own path, so the head changes nothing for an
// authorized caller. The verb is explicit so the denial audits as the
// MoveRoute call recorded.
func (s *Service) authorizeMoveRoute(ctx context.Context, name string) error {
	_, err := s.authorizeStaticSiteEditAs(ctx, "apps.MoveRoute", name)
	return err
}

// editStaticRules authorizes and applies one rule edit to a static_site, as
// SetRoutes/SetHeaders do. find validates the edit after authorization, against
// the current spec, so an unauthorized caller learns nothing from it; edit makes
// it on the patched spec.
func (s *Service) editStaticRules(ctx context.Context, name, verb string, find func(*appv1alpha1.App) error, edit func(*appv1alpha1.App)) (AppView, error) {
	a, err := s.authorizeStaticSiteEdit(ctx, name)
	if err != nil {
		return AppView{}, err
	}
	if err := find(a); err != nil {
		return AppView{}, err
	}
	return s.recordedPatch(ctx, verb, a, edit)
}

// routeIndex is the position of the route with routeID among a's routes, or -1.
// The ids are a's own, whatever name addressed it (w8/380).
func routeIndex(a *appv1alpha1.App, routeID string) int {
	return slices.IndexFunc(toRenderRouteObjects(publicID(a), staticRouteViews(a.Spec.Routes)), func(r renderRoute) bool { return r.ID == routeID })
}

// headerIndex is the position of the header with headerID among a's headers, or -1.
func headerIndex(a *appv1alpha1.App, headerID string) int {
	return slices.IndexFunc(toRenderHeaderObjects(publicID(a), staticHeaderViews(a.Spec.Headers)), func(h renderHeader) bool { return h.ID == headerID })
}

// AddRoute adds one redirect/rewrite rule (Render's add-route): appended, or
// inserted at priority, moving later rules down. A priority past the end
// appends. It also returns the position the rule landed at.
func (s *Service) AddRoute(ctx context.Context, name string, route StaticRouteView, priority *int) (AppView, int, error) {
	rule := routesFromViews([]StaticRouteView{route})[0]
	var at int
	view, err := s.editStaticRules(ctx, name, core.AuditVerbSetRoutes, func(a *appv1alpha1.App) error {
		if err := validateRoutes([]StaticRouteView{route}); err != nil {
			return err
		}
		if priority != nil && *priority < 0 {
			return fmt.Errorf("%w: priority must be 0 or more", core.ErrBadRequest)
		}
		if len(a.Spec.Routes) >= maxStaticRoutes {
			return fmt.Errorf("%w: routes must not exceed %d items", core.ErrBadRequest, maxStaticRoutes)
		}
		return nil
	}, func(a *appv1alpha1.App) {
		at = len(a.Spec.Routes)
		if priority != nil && *priority < at {
			at = *priority
		}
		a.Spec.Routes = slices.Insert(a.Spec.Routes, at, rule)
	})
	return view, at, err
}

// movedRoutes returns a copy of routes with the entry at from moved to
// priority, shifting the entries between them by one.
func movedRoutes(routes []appv1alpha1.StaticRoute, from, priority int) []appv1alpha1.StaticRoute {
	next := slices.Clone(routes)
	rule := next[from]
	return slices.Insert(slices.Delete(next, from, from+1), priority, rule)
}

// MoveRoute moves the rule with routeID to priority (Render's patch-route),
// shifting the rules between its old and new position by one.
func (s *Service) MoveRoute(ctx context.Context, name, routeID string, priority int) (AppView, error) {
	a, err := s.authorizeStaticSiteEdit(ctx, name)
	if err != nil {
		return AppView{}, err
	}
	from := routeIndex(a, routeID)
	if from < 0 {
		return AppView{}, core.NotFound("route")
	}
	if priority < 0 || priority >= len(a.Spec.Routes) {
		return AppView{}, fmt.Errorf("%w: priority must be between 0 and %d", core.ErrBadRequest, len(a.Spec.Routes)-1)
	}
	if slices.Equal(a.Spec.Routes, movedRoutes(a.Spec.Routes, from, priority)) {
		return s.view(a), nil
	}
	return s.recordedPatch(ctx, core.AuditVerbSetRoutes, a, func(a *appv1alpha1.App) {
		from := routeIndex(a, routeID)
		if from < 0 || priority >= len(a.Spec.Routes) {
			return
		}
		a.Spec.Routes = movedRoutes(a.Spec.Routes, from, priority)
	})
}

// DeleteRoute removes the rule with routeID (Render's delete-route).
func (s *Service) DeleteRoute(ctx context.Context, name, routeID string) error {
	_, err := s.editStaticRules(ctx, name, core.AuditVerbSetRoutes, func(a *appv1alpha1.App) error {
		if routeIndex(a, routeID) < 0 {
			return core.NotFound("route")
		}
		return nil
	}, func(a *appv1alpha1.App) {
		if i := routeIndex(a, routeID); i >= 0 {
			a.Spec.Routes = slices.Delete(a.Spec.Routes, i, i+1)
		}
	})
	return err
}

// AddHeader adds one custom response-header rule (Render's add-headers),
// appended after the existing ones.
func (s *Service) AddHeader(ctx context.Context, name string, header StaticHeaderView) (AppView, error) {
	rule := headersFromViews([]StaticHeaderView{header})[0]
	return s.editStaticRules(ctx, name, core.AuditVerbSetHeaders, func(a *appv1alpha1.App) error {
		if err := validateHeaders([]StaticHeaderView{header}); err != nil {
			return err
		}
		if len(a.Spec.Headers) >= maxStaticHeaders {
			return fmt.Errorf("%w: headers must not exceed %d items", core.ErrBadRequest, maxStaticHeaders)
		}
		return nil
	}, func(a *appv1alpha1.App) {
		a.Spec.Headers = append(a.Spec.Headers, rule)
	})
}

// DeleteHeader removes the rule with headerID (Render's delete-header).
func (s *Service) DeleteHeader(ctx context.Context, name, headerID string) error {
	_, err := s.editStaticRules(ctx, name, core.AuditVerbSetHeaders, func(a *appv1alpha1.App) error {
		if headerIndex(a, headerID) < 0 {
			return core.NotFound("header")
		}
		return nil
	}, func(a *appv1alpha1.App) {
		if i := headerIndex(a, headerID); i >= 0 {
			a.Spec.Headers = slices.Delete(a.Spec.Headers, i, i+1)
		}
	})
	return err
}
