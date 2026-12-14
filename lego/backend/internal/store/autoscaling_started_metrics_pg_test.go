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

package store

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w33/m752, w37/034: migration 0382, Reconciler.recordAutoscalingObservations,
// and PGStore.attachAutoscalingMetrics persist and load current_cpu, target_cpu,
// current_memory, and target_memory on both autoscaling_started and
// autoscaling_ended facts across ListServiceEvents and GetServiceEvent,
// preserve explicit 0% utilization, recover paired :started metrics for
// historical NULL autoscaling_ended rows, and leave bounds-only/legacy and
// non-autoscaling rows NULL.
func TestPGAutoscalingStartedMetricsAttachToListAndGet(t *testing.T) {
	ctx := context.Background()
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	if err := Migrate(uri); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	st := NewPGStore(pool)
	rec := &Reconciler{Store: st}

	ten, err := st.CreateWorkspace(ctx, fmt.Sprintf("autoscale-metrics-%d", time.Now().UnixNano()), PlanHobby, "test-autoscale-metrics")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.DeleteTenant(ctx, ten.ID) }()

	assertOptInt32 := func(t *testing.T, label string, got, want *int32) {
		t.Helper()
		if want == nil {
			if got != nil {
				t.Errorf("%s = %d, want nil", label, *got)
			}
			return
		}
		if got == nil || *got != *want {
			t.Errorf("%s = %v, want %d", label, got, *want)
		}
	}

	startedAt := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	finishedAt := startedAt.Add(30 * time.Second)

	for _, tc := range []struct {
		name          string
		from, to      int32
		currentCPU    *int32
		targetCPU     *int32
		currentMemory *int32
		targetMemory  *int32
	}{
		{
			name: "cpu-only", from: 1, to: 2,
			currentCPU: new(int32(90)), targetCPU: new(int32(70)),
		},
		{
			name: "memory-only", from: 2, to: 3,
			currentMemory: new(int32(82)), targetMemory: new(int32(60)),
		},
		{
			name: "combined with zero cpu", from: 3, to: 1,
			currentCPU: new(int32(0)), targetCPU: new(int32(70)),
			currentMemory: new(int32(18)), targetMemory: new(int32(80)),
		},
		{
			name: "legacy or bounds-only null", from: 1, to: 3,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, err := st.CreateApp(ctx, App{
				TenantID: ten.ID, Name: "as-" + tc.name, Image: "nginx:1.25", Type: "web_service",
				Branch: "main", Port: 80, Replicas: tc.from, Tier: "starter",
			})
			if err != nil {
				t.Fatal(err)
			}

			tr := &appv1alpha1.AutoscalingStatus{
				TransitionID:  fmt.Sprintf("tr-%s", tc.name),
				FromReplicas:  tc.from,
				ToReplicas:    tc.to,
				State:         appv1alpha1.AutoscalingTransitionEnded,
				StartedAt:     startedAt.Format(time.RFC3339Nano),
				FinishedAt:    finishedAt.Format(time.RFC3339Nano),
				CurrentCPU:    tc.currentCPU,
				TargetCPU:     tc.targetCPU,
				CurrentMemory: tc.currentMemory,
				TargetMemory:  tc.targetMemory,
			}
			resource := &appv1alpha1.App{Status: appv1alpha1.AppStatus{Autoscaling: tr}}
			rec.recordAutoscalingObservations(ctx, app.ID, resource)
			// Replaying is an idempotent no-op.
			rec.recordAutoscalingObservations(ctx, app.ID, resource)

			page, err := st.ListServiceEvents(ctx, app.ID, ten.ID, ServiceEventFilter{
				FactTypes: []string{string(EventFactAutoscalingStarted), string(EventFactAutoscalingEnded)},
				Limit:     10,
			})
			if err != nil {
				t.Fatalf("ListServiceEvents: %v", err)
			}
			if len(page) != 2 {
				t.Fatalf("got %d rows, want 2: %+v", len(page), page)
			}
			ended, started := page[0], page[1]
			if ended.FactType != string(EventFactAutoscalingEnded) || started.FactType != string(EventFactAutoscalingStarted) {
				t.Fatalf("unexpected row order: %s, %s", ended.FactType, started.FactType)
			}

			checkMetrics := func(label string, row ServiceEventRow) {
				t.Helper()
				assertOptInt32(t, label+".CurrentCPU", row.CurrentCPU, tc.currentCPU)
				assertOptInt32(t, label+".TargetCPU", row.TargetCPU, tc.targetCPU)
				assertOptInt32(t, label+".CurrentMemory", row.CurrentMemory, tc.currentMemory)
				assertOptInt32(t, label+".TargetMemory", row.TargetMemory, tc.targetMemory)
			}

			checkMetrics("List(started)", started)
			checkMetrics("List(ended)", ended)

			for _, row := range page {
				eventID := ids.Derive(ids.Event, row.Key)
				lookup, err := st.GetServiceEvent(ctx, ten.ID, eventID)
				if err != nil {
					t.Fatalf("GetServiceEvent(%s): %v", eventID, err)
				}
				if row.FactType == string(EventFactAutoscalingStarted) {
					checkMetrics("Get(started)", lookup.Event)
				} else {
					checkMetrics("Get(ended)", lookup.Event)
				}
			}
		})
	}

	t.Run("historical null autoscaling_ended recovers paired started metrics", func(t *testing.T) {
		app, err := st.CreateApp(ctx, App{
			TenantID: ten.ID, Name: "as-legacy-ended", Image: "nginx:1.25", Type: "web_service",
			Branch: "main", Port: 80, Replicas: 1, Tier: "starter",
		})
		if err != nil {
			t.Fatal(err)
		}
		startedKey := fmt.Sprintf("autoscaling:%s:tr-legacy:started", app.ID)
		endedKey := fmt.Sprintf("autoscaling:%s:tr-legacy:ended", app.ID)
		if _, err := st.InsertServiceEventFact(ctx, ServiceEventFact{
			SourceKey:     startedKey,
			AppID:         app.ID,
			Type:          EventFactAutoscalingStarted,
			At:            startedAt,
			FromCount:     new(int32(1)),
			ToCount:       new(int32(3)),
			CurrentCPU:    new(int32(91)),
			TargetCPU:     new(int32(70)),
			CurrentMemory: new(int32(40)),
			TargetMemory:  new(int32(80)),
		}); err != nil {
			t.Fatal(err)
		}
		// Simulate an autoscaling_ended row written before w37/034 with NULL columns.
		if _, err := st.InsertServiceEventFact(ctx, ServiceEventFact{
			SourceKey: endedKey,
			AppID:     app.ID,
			Type:      EventFactAutoscalingEnded,
			At:        finishedAt,
			FromCount: new(int32(1)),
			ToCount:   new(int32(3)),
		}); err != nil {
			t.Fatal(err)
		}

		// Filter to autoscaling_ended alone so :started is absent from the page.
		page, err := st.ListServiceEvents(ctx, app.ID, ten.ID, ServiceEventFilter{
			FactTypes: []string{string(EventFactAutoscalingEnded)},
			Limit:     10,
		})
		if err != nil || len(page) != 1 {
			t.Fatalf("ListServiceEvents(ended) = (%d, %v), want 1", len(page), err)
		}
		assertOptInt32(t, "List(legacy ended).CurrentCPU", page[0].CurrentCPU, new(int32(91)))
		assertOptInt32(t, "List(legacy ended).TargetCPU", page[0].TargetCPU, new(int32(70)))
		assertOptInt32(t, "List(legacy ended).CurrentMemory", page[0].CurrentMemory, new(int32(40)))
		assertOptInt32(t, "List(legacy ended).TargetMemory", page[0].TargetMemory, new(int32(80)))

		eventID := ids.Derive(ids.Event, page[0].Key)
		lookup, err := st.GetServiceEvent(ctx, ten.ID, eventID)
		if err != nil {
			t.Fatalf("GetServiceEvent(%s): %v", eventID, err)
		}
		assertOptInt32(t, "Get(legacy ended).CurrentCPU", lookup.Event.CurrentCPU, new(int32(91)))
		assertOptInt32(t, "Get(legacy ended).TargetCPU", lookup.Event.TargetCPU, new(int32(70)))
		assertOptInt32(t, "Get(legacy ended).CurrentMemory", lookup.Event.CurrentMemory, new(int32(40)))
		assertOptInt32(t, "Get(legacy ended).TargetMemory", lookup.Event.TargetMemory, new(int32(80)))
	})

	t.Run("non-autoscaling fact ignores utilization columns on insert", func(t *testing.T) {
		app, err := st.CreateApp(ctx, App{
			TenantID: ten.ID, Name: "as-non-scaling-guard", Image: "nginx:1.25", Type: "web_service",
			Branch: "main", Port: 80, Replicas: 1, Tier: "starter",
		})
		if err != nil {
			t.Fatal(err)
		}
		sourceKey := fmt.Sprintf("server-failed:%s:direct", app.ID)
		inserted, err := st.InsertServiceEventFact(ctx, ServiceEventFact{
			SourceKey:     sourceKey,
			AppID:         app.ID,
			Type:          EventFactServerFailed,
			At:            finishedAt,
			ReasonCode:    EventReasonOOMKilled,
			CurrentCPU:    new(int32(95)),
			TargetCPU:     new(int32(70)),
			CurrentMemory: new(int32(80)),
			TargetMemory:  new(int32(60)),
		})
		if err != nil || !inserted {
			t.Fatalf("InsertServiceEventFact = (%v, %v), want (true, nil)", inserted, err)
		}
		var cCPU, tCPU, cMem, tMem *int32
		if err := pool.QueryRow(ctx,
			`SELECT current_cpu, target_cpu, current_memory, target_memory FROM service_event_facts WHERE source_key = $1`,
			sourceKey).Scan(&cCPU, &tCPU, &cMem, &tMem); err != nil {
			t.Fatalf("query stored columns: %v", err)
		}
		assertOptInt32(t, "stored current_cpu", cCPU, nil)
		assertOptInt32(t, "stored target_cpu", tCPU, nil)
		assertOptInt32(t, "stored current_memory", cMem, nil)
		assertOptInt32(t, "stored target_memory", tMem, nil)
	})
}
