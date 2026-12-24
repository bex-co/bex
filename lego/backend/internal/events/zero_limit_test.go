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
	"fmt"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// TestAZeroLimitReadsAServicesFirstThousandEvents: Render answered an
// explicit zero limit on a service's 1,864 events with the first 1000, those
// the paged reads give first (read live 2026-12-24, w6/m1164). Of 1,003
// events every surface answers 1000, the page the store is asked for, where
// an absent limit reads the default 20. The store's cursor carries on from
// the 1000th (store TestPGHistoryReadsTakeAZeroLimitsFirstThousand).
func TestAZeroLimitReadsAServicesFirstThousandEvents(t *testing.T) {
	ctx := limitCtx()
	rows := make([]store.ServiceEventRow, 0, 1003)
	for i := range 1003 {
		rows = append(rows, store.ServiceEventRow{Key: fmt.Sprintf("dep-%04d:ended", i), At: now.Add(-time.Duration(i) * time.Second),
			Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded, DeployID: fmt.Sprintf("dep-%04d", i), Status: store.DeployLive})
	}
	fixture := func() (*Service, *pagingFakeStore) {
		st := &pagingFakeStore{fakeStore{rows: rows}}
		return newService(st, sampleApp("web", "srv-1", "tea-a")), st
	}
	for _, tc := range []struct {
		query string
		want  int
	}{{"", 20}, {"?limit=0", 1000}, {"?limit=-0", 1000}, {"?limit=100", 100}} {
		svc, st := fixture()
		if got := countRESTEvents(t, svc, ctx, "/v1/services/web/events"+tc.query); got != tc.want || st.got.Limit != tc.want {
			t.Errorf("REST events%s = %d events (the store asked for %d), want %d", tc.query, got, st.got.Limit, tc.want)
		}
	}
	svc, _ := fixture()
	if got := countGraphQLEvents(t, svc, ctx, `, limit: 0`); got != 1000 {
		t.Errorf("GraphQL limit: 0 = %d events, want 1000", got)
	}
	for _, tool := range []string{"list_events", "list_service_events"} {
		svc, st := fixture()
		mcpEventsError(t, svc, ctx, tool, map[string]any{"serviceId": "web", "limit": 0})
		if st.got.Limit != 1000 {
			t.Errorf("MCP %s limit 0 asked the store for %d events, want 1000", tool, st.got.Limit)
		}
	}
}
