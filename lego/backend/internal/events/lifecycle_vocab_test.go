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

package events

import (
	"slices"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// TestPushDownRoutesEveryFactType keeps the fact vocabulary consistent: every
// type in allFactTypes must push down to its single fact type, and to no
// deploy-phase filter, so a type filter selects exactly its rows. A type that
// fell out of the switch would silently match nothing. Only the suspender
// pair also comes from the audit arm (the owner's apps.Suspend and
// apps.Resume, w5/m776), and only there may a fact type carry verbs too.
func TestPushDownRoutesEveryFactType(t *testing.T) {
	alsoAudited := map[string][]string{
		TypeSuspenderAdded:   {"apps.Suspend"},
		TypeSuspenderRemoved: {"apps.Resume"},
	}
	for _, ft := range allFactTypes {
		f := pushDown([]string{ft})
		if !slices.Equal(f.Verbs, alsoAudited[ft]) || len(f.Phases) != 0 || f.AutoDeploy != store.AutoDeployFilterNone || f.EdgeCache != store.EdgeCacheFilterNone {
			t.Errorf("%s: pushDown returned non-fact filters verbs=%v phases=%v ad=%v ec=%v", ft, f.Verbs, f.Phases, f.AutoDeploy, f.EdgeCache)
		}
		if len(f.FactTypes) != 1 || f.FactTypes[0] != ft {
			t.Errorf("%s: pushDown factTypes = %v, want [%s]", ft, f.FactTypes, ft)
		}
	}
}

// TestCronRunEventsComeFromObservedFactsNotIntentVerbs is the regression for
// w4/m118, and the feed's copy of the invariant webhooks already hold (see
// webhooks' TestCronWebhookEventsComeFromObservedFactsNotIntentVerbs).
//
// An every-minute cron whose first scheduled run failed after 10m 54s of
// crash-loop backoff showed nothing in Activity — only the two deploy events —
// while Recent Runs said Failed with a duration, webhooks fired, and push said
// "Cron run failed". The feed mapped the three INTENT verbs (somebody asked for
// a run, or asked for one to stop) and omitted both observed fact types from
// allFactTypes, so it could only ever show manual actions.
//
// Both halves have to hold together. Re-adding the verbs would show every
// manual run twice; dropping the facts brings back the invisible schedule.
func TestCronRunEventsComeFromObservedFactsNotIntentVerbs(t *testing.T) {
	for _, verb := range []string{"apps.TriggerCronRun", "apps.CancelCronRun", "apps.CancelCurrentCronRun"} {
		if eventType, ok := eventTypes[verb]; ok {
			t.Errorf("intent verb %q maps to %q — a manual run would appear twice", verb, eventType)
		}
		if slices.Contains(allVerbs, verb) {
			t.Errorf("intent verb %q is still in the feed's audit-verb query", verb)
		}
	}
	for _, ft := range []string{TypeCronJobRunStarted, TypeCronJobRunEnded} {
		if !slices.Contains(allFactTypes, ft) {
			t.Errorf("%s missing from allFactTypes — a scheduled run stays invisible in an unfiltered feed", ft)
		}
		f := pushDown([]string{ft})
		if len(f.FactTypes) != 1 || f.FactTypes[0] != ft {
			t.Errorf("%s: filtering by it must ask the store for exactly its fact rows, got %v", ft, f.FactTypes)
		}
		if len(f.Verbs) != 0 || len(f.Phases) != 0 || f.AutoDeploy != store.AutoDeployFilterNone {
			t.Errorf("%s: filtering by it must not fall back to verbs/phases: %v %v %v", ft, f.Verbs, f.Phases, f.AutoDeploy)
		}
	}
}

// TestLifecycleTypesInVocabulary pins the w7/m66 additions into the unfiltered
// feed's fact-type set — omission would make them invisible to a "show all" read.
func TestLifecycleTypesInVocabulary(t *testing.T) {
	for _, ft := range []string{
		TypeBuildStarted, TypeBuildEnded,
		TypePreDeployStarted, TypePreDeployEnded,
		TypeInitialDeployHookStarted, TypeInitialDeployHookEnded,
		TypeJobRunEnded, TypeBranchDeleted,
	} {
		if !slices.Contains(allFactTypes, ft) {
			t.Errorf("%s missing from allFactTypes — it would never appear in an unfiltered feed", ft)
		}
	}
}

// TestObservedDatastoreTypesStayOutOfTheServiceFeed pins the w3/m82 t004
// boundary. The datastore fact types are advertised on outbound webhooks and
// retrievable by evt-… id, but they live in datastore_event_facts and belong to
// a dpg-/red- resource with no apps row — GET /services/{id}/events can never
// join them. Listing them in allFactTypes would push a filter down onto
// service_event_facts that matches nothing, which reads as "this event does not
// exist" rather than "this feed is not its home".
func TestObservedDatastoreTypesStayOutOfTheServiceFeed(t *testing.T) {
	for _, ft := range []string{
		TypePostgresUnavailable, TypePostgresAvailable,
		TypeKeyValueUnhealthy, TypeKeyValueAvailable,
		TypePostgresBackupCompleted, TypePostgresBackupFailed,
		TypePostgresRestoreSucceeded, TypePostgresRestoreFailed,
		TypePostgresUpgradeStarted, TypePostgresUpgradeSucceeded, TypePostgresUpgradeFailed,
		TypePostgresClusterLeaderChanged, TypePostgresReadReplicaStale,
	} {
		if slices.Contains(allFactTypes, ft) {
			t.Errorf("%s is in allFactTypes — the service feed would filter service_event_facts by a datastore fact type and match nothing", ft)
		}
	}
}

// w5/m776: a platform hold's suspender fact reads as Render's suspender_added
// / suspender_removed with the suspender kind as its actor, and no reason
// code of its own. So does the user's hold a resume deploy that did not go
// live logs back (w5/203): actor user, with no suspendedByUser, as nobody
// suspended it again.
func TestPlatformSuspenderFactsReadTheirActor(t *testing.T) {
	for _, tc := range []struct {
		fact, actor string
	}{
		{TypeSuspenderAdded, "billing"},
		{TypeSuspenderRemoved, "stuck_crashlooping"},
		{TypeSuspenderAdded, "user"},
	} {
		ev := view(store.ServiceEventRow{Key: "k", Source: store.EventSourceFact, FactType: tc.fact, ReasonCode: tc.actor}, "srv-1")
		if ev.Type != tc.fact || ev.Details.Actor != tc.actor || ev.Details.ReasonCode != "" || ev.Details.SuspendedByUser != nil {
			t.Errorf("%s fact = type %q actor %q reason %q, want actor %q alone", tc.fact, ev.Type, ev.Details.Actor, ev.Details.ReasonCode, tc.actor)
		}
	}
}
