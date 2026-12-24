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
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// TestADeployListReadsAZeroLimitAsItsFirstThousand: Render answered an
// explicit zero limit on a service's deploys with all 409 of them in the
// paged order, and a cursor at the 100th with the 309 after it (read live
// 2026-12-24, w6/m1164). bex reads a history's first 1000 rows under a zero
// (core.ZeroFirstThousand), so of 1,003 deploys REST, GraphQL and MCP each answer the
// newest 1000, the same 1000 ten pages of 100 walk, and a cursor at the
// 1000th reads the other three.
func TestADeployListReadsAZeroLimitAsItsFirstThousand(t *testing.T) {
	ds := newFakeStore()
	base := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	const total = 1003
	for i := range total {
		created := base.Add(time.Duration(i) * time.Minute)
		ds.byApp["srv-1"] = append([]store.Deploy{{ID: fmt.Sprintf("dep-%04d", i), AppID: "srv-1", Trigger: store.TriggerAPI,
			Status: store.DeployLive, CreatedAt: created, UpdatedAt: created, FinishedAt: &created}}, ds.byApp["srv-1"]...)
	}
	svc, _ := newService(ds, sampleApp("web", "srv-1"))
	do := newRESTHarness(t, svc)
	page := func(query string) []string {
		t.Helper()
		rec := do(http.MethodGet, "/v1/services/web/deploys?"+query)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET ?%s = %d %s", query, rec.Code, rec.Body)
		}
		var ids []string
		for _, item := range decodeList(t, rec) {
			ids = append(ids, item.Deploy.ID)
		}
		return ids
	}
	var walked []string
	for cursor := ""; len(walked) < int(core.ZeroFirstThousand); {
		ids := page("limit=100&cursor=" + cursor)
		walked, cursor = append(walked, ids...), ids[len(ids)-1]
	}
	for _, zero := range []string{"0", "-0", "00"} {
		if got := page("limit=" + zero); !slices.Equal(got, walked) {
			t.Errorf("REST limit=%s read %d deploys, want the %d ten pages of 100 walk, in their order", zero, len(got), len(walked))
		}
	}
	if got := page("limit=0&cursor=" + walked[len(walked)-1]); len(got) != total-int(core.ZeroFirstThousand) {
		t.Errorf("REST limit=0 after the 1000th read %d deploys, want the other %d", len(got), total-int(core.ZeroFirstThousand))
	}
	if got := page("limit=0&cursor=" + walked[99]); len(got) != total-100 || got[0] != walked[100] {
		t.Errorf("REST limit=0 after the 100th read %d deploys from %v, want the other %d from the 101st", len(got), got[:1], total-100)
	}
	for _, adapter := range []string{"GraphQL", "MCP"} {
		if ids, refusal := listVia(t, svc, adapter, 0, nil); refusal != "" || !slices.Equal(ids, walked) {
			t.Errorf("%s limit 0 = %d deploys %q, want REST's %d", adapter, len(ids), refusal, len(walked))
		}
	}
}
