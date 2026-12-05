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
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// HighEgressErrorCode is the refusal for resuming a Free web service the
// platform suspended because it sent an uncommonly high volume of traffic to
// the public internet (w5/m777).
const HighEgressErrorCode = "FREE_TIER_HIGH_EGRESS"

// requireHighEgressLifted refuses a manual resume of a service its high egress
// suspended while it still runs the free plan: Render restores it only "by
// moving it to any paid compute plan" (render.com/docs/free § Service-initiated
// traffic threshold), and no month's turn lifts it. A paid plan saved for the
// next deploy does not count, as the service would resume on Free (w6/m609),
// so the refusal names the deploy that applies the saved plan instead.
func (s *Service) requireHighEgressLifted(a *appv1alpha1.App) error {
	at := a.Annotations[core.AnnotHighEgressSuspended]
	if at == "" || core.PaidPlan(a.RunningTier()) {
		return nil
	}
	return core.NewBadRequestError(HighEgressErrorCode,
		"this Free web service has been suspended due to a high volume of service-initiated traffic to the public internet; "+paidPlanNext(a, "resume it"),
		map[string]any{"serviceId": publicID(a), "suspendedAt": at})
}
