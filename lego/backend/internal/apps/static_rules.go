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

// What requireStaticSite says of a route or header write on another type.
const (
	routesStaticOnly  = "routes apply only to a static site"
	headersStaticOnly = "headers apply only to a static site"
)

// authorizeStaticSiteEdit authorizes a static-site rule write under deferred
// allowed-write audit and verifies the target is a static_site.
func (s *Service) authorizeStaticSiteEdit(ctx context.Context, name, rule string) (*appv1alpha1.App, error) {
	// Routes and headers are content/security mutations (round-5 finding 11).
	a, err := s.AuthorizeApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, name)
	if err != nil {
		return nil, err
	}
	return requireStaticSiteApp(a, name, rule)
}

// authorizeStaticSiteEditAs is authorizeStaticSiteEdit with the audit verb
// named by the caller, for an adapter head that reaches the seam through a
// closure (see authorizeMoveRoute).
func (s *Service) authorizeStaticSiteEditAs(ctx context.Context, verb, name, rule string) (*appv1alpha1.App, error) {
	a, err := s.AuthorizeAppAs(core.WithDeferredAllowedWriteAudit(ctx), verb, core.RelCanCreate, name)
	if err != nil {
		return nil, err
	}
	return requireStaticSiteApp(a, name, rule)
}

func requireStaticSiteApp(a *appv1alpha1.App, name, rule string) (*appv1alpha1.App, error) {
	if err := requireStaticSite(a, name, rule); err != nil {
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
	_, err := s.authorizeStaticSiteEditAs(ctx, "apps.MoveRoute", name, routesStaticOnly)
	return err
}

// editStaticRules authorizes and applies one rule edit to a static_site under
// optimistic locking (PatchLocked), re-evaluating mutate against the latest App
// CR on every conflict retry so concurrent single-rule edits never overwrite
// each other, bypass list limits, or emit an allowed audit row on a refused or
// no-op retry.
func (s *Service) editStaticRules(ctx context.Context, name, verb string, mutate func(*appv1alpha1.App) error) error {
	rule := routesStaticOnly
	if verb == core.AuditVerbSetHeaders {
		rule = headersStaticOnly
	}
	a, err := s.authorizeStaticSiteEdit(ctx, name, rule)
	if err != nil {
		return err
	}
	_, err = s.recordedPatchLocked(ctx, verb, a, mutate)
	return err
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
// appends. Returns the exact inserted rule with its canonical id and priority
// computed from the committed App.Spec snapshot.
func (s *Service) AddRoute(ctx context.Context, name string, route StaticRouteView, priority *int) (StaticRouteRule, error) {
	rule := routesFromViews([]StaticRouteView{route})[0]
	var added StaticRouteRule
	err := s.editStaticRules(ctx, name, core.AuditVerbSetRoutes, func(a *appv1alpha1.App) error {
		if err := validateRoutes([]StaticRouteView{route}); err != nil {
			return err
		}
		if priority != nil && *priority < 0 {
			return fmt.Errorf("%w: priority must be 0 or more", core.ErrBadRequest)
		}
		if len(a.Spec.Routes) >= maxStaticRoutes {
			return fmt.Errorf("%w: routes must not exceed %d items", core.ErrBadRequest, maxStaticRoutes)
		}
		at := len(a.Spec.Routes)
		if priority != nil && *priority < at {
			at = *priority
		}
		next := slices.Insert(slices.Clone(a.Spec.Routes), at, rule)
		a.Spec.Routes = next
		added = toRenderRouteObjects(publicID(a), staticRouteViews(next))[at]
		return nil
	})
	if err != nil {
		return StaticRouteRule{}, err
	}
	return added, nil
}

// movedRoutes returns a copy of routes with the entry at from moved to
// priority, shifting the entries between them by one.
func movedRoutes(routes []appv1alpha1.StaticRoute, from, priority int) []appv1alpha1.StaticRoute {
	next := slices.Clone(routes)
	rule := next[from]
	return slices.Insert(slices.Delete(next, from, from+1), priority, rule)
}

// MoveRoute moves the rule with routeID to priority (Render's patch-route),
// shifting the rules between its old and new position by one, and returns the
// exact moved rule computed from the committed (or unchanged no-op) snapshot.
func (s *Service) MoveRoute(ctx context.Context, name, routeID string, priority int) (StaticRouteRule, error) {
	var moved StaticRouteRule
	err := s.editStaticRules(ctx, name, core.AuditVerbSetRoutes, func(a *appv1alpha1.App) error {
		from := routeIndex(a, routeID)
		if from < 0 {
			return core.NotFound("route")
		}
		if priority < 0 || priority >= len(a.Spec.Routes) {
			return fmt.Errorf("%w: priority must be between 0 and %d", core.ErrBadRequest, len(a.Spec.Routes)-1)
		}
		next := movedRoutes(a.Spec.Routes, from, priority)
		moved = toRenderRouteObjects(publicID(a), staticRouteViews(next))[priority]
		if slices.Equal(a.Spec.Routes, next) {
			return errPatchNoOp
		}
		a.Spec.Routes = next
		return nil
	})
	if err != nil {
		return StaticRouteRule{}, err
	}
	return moved, nil
}

// DeleteRoute removes the rule with routeID (Render's delete-route).
func (s *Service) DeleteRoute(ctx context.Context, name, routeID string) error {
	return s.editStaticRules(ctx, name, core.AuditVerbSetRoutes, func(a *appv1alpha1.App) error {
		i := routeIndex(a, routeID)
		if i < 0 {
			return core.NotFound("route")
		}
		a.Spec.Routes = slices.Delete(slices.Clone(a.Spec.Routes), i, i+1)
		return nil
	})
}

// AddHeader adds one custom response-header rule (Render's add-headers),
// appended after the existing ones, and returns the exact inserted rule with
// its canonical id computed from the committed App.Spec snapshot.
func (s *Service) AddHeader(ctx context.Context, name string, header StaticHeaderView) (StaticHeaderRule, error) {
	rule := headersFromViews([]StaticHeaderView{header})[0]
	var added StaticHeaderRule
	err := s.editStaticRules(ctx, name, core.AuditVerbSetHeaders, func(a *appv1alpha1.App) error {
		if err := validateHeaders([]StaticHeaderView{header}); err != nil {
			return err
		}
		if len(a.Spec.Headers) >= maxStaticHeaders {
			return fmt.Errorf("%w: headers must not exceed %d items", core.ErrBadRequest, maxStaticHeaders)
		}
		next := append(slices.Clone(a.Spec.Headers), rule)
		a.Spec.Headers = next
		headers := toRenderHeaderObjects(publicID(a), staticHeaderViews(next))
		added = headers[len(headers)-1]
		return nil
	})
	if err != nil {
		return StaticHeaderRule{}, err
	}
	return added, nil
}

// DeleteHeader removes the rule with headerID (Render's delete-header).
func (s *Service) DeleteHeader(ctx context.Context, name, headerID string) error {
	return s.editStaticRules(ctx, name, core.AuditVerbSetHeaders, func(a *appv1alpha1.App) error {
		i := headerIndex(a, headerID)
		if i < 0 {
			return core.NotFound("header")
		}
		a.Spec.Headers = slices.Delete(slices.Clone(a.Spec.Headers), i, i+1)
		return nil
	})
}
