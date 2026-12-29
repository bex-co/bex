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
	"context"
	"fmt"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Edge caching (w5/m151): Render's serviceDetails.cache.profile on a web
// service, and its POST /services/{id}/cache/purge. The operator fronts a
// caching web service with bex's edge-cache proxy (lego/operator/internal/
// edgecache); this file is the API half.

func cacheProfileForTier(svcType, tier, profile string) string {
	if svcType != appv1alpha1.TypeWebService {
		return ""
	}
	if profile == "" || !core.PaidPlan(tier) {
		return appv1alpha1.CacheProfileNone
	}
	return profile
}

// viewCacheProfile is the profile a web service reads back, "no-cache" when
// unset, as Render's default; other types have none.
func viewCacheProfile(a *appv1alpha1.App, svcType string) string {
	// A service whose instances run Free never caches, so it reads as not
	// caching — judged on the plan the instances run (App.RunningTier), like
	// purge and the operator, not on the plan saved for the next deploy
	// (w6/m609): a saved paid plan starts the cache only with the deploy that
	// applies it, and a saved Free plan stops it only there.
	return cacheProfileForTier(svcType, a.RunningTier(), a.Spec.CacheProfile)
}

// viewSavedCacheProfile is the edge caching profile that will take effect on
// the next deploy, judged on the saved plan (a.Spec.Tier) rather than
// RunningTier. GraphQL exposes it beside cacheProfile so the dashboard can
// display a saved profile awaiting a paid-plan deploy without changing REST's
// running-plan serviceDetails.cache.profile (w2/m770).
func viewSavedCacheProfile(a *appv1alpha1.App, svcType string) string {
	return cacheProfileForTier(svcType, a.Spec.Tier, a.Spec.CacheProfile)
}

// cacheProfileField is the profile's name on MCP, and on GraphQL's Service.
// REST nests it as cache.profile (ServicePatch.CacheProfileKey).
const cacheProfileField = "cacheProfile"

// checkCacheProfile normalizes profile (Render's default no-cache is stored as
// unset, so setting it is no change) and refuses what Render refuses: an
// unknown profile, caching on a type other than a web service, and caching on
// a free web service ("Edge caching is not available for free web services").
// field is the name the write sent the profile as, for the refusal.
func checkCacheProfile(a *appv1alpha1.App, field, profile string) (string, error) {
	switch profile {
	case appv1alpha1.CacheProfileNone, appv1alpha1.CacheProfileStatic, appv1alpha1.CacheProfileAll:
	default:
		return "", fmt.Errorf("%w: %s must be one of %s, %s, %s", core.ErrBadRequest, field,
			appv1alpha1.CacheProfileNone, appv1alpha1.CacheProfileStatic, appv1alpha1.CacheProfileAll)
	}
	if t := a.Spec.Type; t != "" && t != appv1alpha1.TypeWebService {
		return "", fmt.Errorf("%w: %s is available only for web services", core.ErrBadRequest, field)
	}
	if profile == appv1alpha1.CacheProfileNone {
		return "", nil
	}
	if !core.PaidPlan(a.Spec.Tier) {
		return "", fmt.Errorf("%w: %s must be %s: edge caching is not available for free web services; choose a paid plan first",
			core.ErrBadRequest, field, appv1alpha1.CacheProfileNone)
	}
	return profile, nil
}

// requireCacheBilling refuses turning caching on, or changing what it caches,
// in a workspace under billing enforcement (409 BILLING_ENFORCED); turning it
// off and an unchanged profile pass (w22/m1211). profile is checkCacheProfile's.
func (s *Service) requireCacheBilling(ctx context.Context, a *appv1alpha1.App, profile string) error {
	if profile == "" || profile == a.Spec.CacheProfile {
		return nil
	}
	return s.RequireBillingMutation(ctx, a.Labels[core.LabelTenant])
}

// SetCacheProfile changes a web service's edge caching profile. Like Render's
// CDN setting it opens no deploy (appv1alpha1.AppSpec.CacheProfile is
// operational, w3/m486): the running proxies take the new profile without a
// restart. A save that turns caching on or off is Render's edge_cache_enabled
// or edge_cache_disabled (w9/m345); one that keeps it on (static <-> all) is
// audited with no event, as Render records none.
func (s *Service) SetCacheProfile(ctx context.Context, name, profile string) (AppView, error) {
	a, err := s.AuthorizeApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, name)
	if err != nil {
		return AppView{}, err
	}
	profile, err = checkCacheProfile(a, cacheProfileField, profile)
	if err != nil {
		return AppView{}, err
	}
	if profile == a.Spec.CacheProfile {
		return s.view(a), nil
	}
	// A service patch's preflight judged the gate once, after every row
	// (w22/160).
	if !patchJudged(ctx) {
		if err := s.requireCacheBilling(ctx, a, profile); err != nil {
			return AppView{}, err
		}
	}
	// On the plan the instances run (App.RunsEdgeCache): a plan saved for the
	// next deploy moves the cache only with that deploy (w6/m609).
	before := a.RunsEdgeCache()
	view, err := s.patchFetched(ctx, a, func(a *appv1alpha1.App) {
		a.Spec.CacheProfile = profile
	})
	if err != nil {
		return AppView{}, err
	}
	var enabledTo *bool
	if after := a.RunsEdgeCache(); after != before {
		enabledTo = &after
	}
	s.RecordCacheProfileChanged(ctx, a, enabledTo)
	return view, nil
}

// PurgeCache empties a caching web service's edge cache, as Render's
// purge-cache does. The cache lives in each pod's edge-cache proxy: the purge
// stamps the App, and the operator hands the stamp to every running proxy
// through its pod's annotations, so the cache empties while every instance
// keeps running (w3/m486), and no deploy is opened. A service that does not
// cache has nothing to purge.
func (s *Service) PurgeCache(ctx context.Context, name string) (AppView, error) {
	a, err := s.AuthorizeApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanOperate, name)
	if err != nil {
		return AppView{}, err
	}
	if !a.RunsEdgeCache() {
		return AppView{}, fmt.Errorf("%w: edge caching is not enabled for this service", core.ErrBadRequest)
	}
	stamp := time.Now().UTC().Format(time.RFC3339Nano)
	return s.recordedPatch(ctx, core.AuditVerbPurgeCache, a, func(a *appv1alpha1.App) {
		if a.Annotations == nil {
			a.Annotations = map[string]string{}
		}
		a.Annotations[appv1alpha1.CachePurgedAtAnnotation] = stamp
	})
}
