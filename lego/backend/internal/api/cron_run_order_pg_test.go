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

package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/logs"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/types/renderlog"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestPGLetGoRunsThatTouchReadInOrderOnEveryPage reads the log of a cron job
// whose every run waited for the one before it, from the runs' facts alone
// (w3-routine/336). Each run's started line reads after the ending in its
// second, and pages of any size, either way, read each line once, at the moment
// the whole read gives it. It holds for facts recorded at one moment, as
// versions before the fix did, and for a start recorded just after the ending it
// follows. The later run's Job name sorts first, the order the index then lists
// a pair of one moment in.
func TestPGLetGoRunsThatTouchReadInOrderOnEveryPage(t *testing.T) {
	ctx, _, st := ownerGuardPG(t)
	tenant, err := st.CreateWorkspace(ctx, "cron-touch-"+uniqueRunSuffix(), store.PlanPro, "user-x")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })
	loki := httptest.NewServer(stubLoki{})
	t.Cleanup(loki.Close)
	const runs = 14
	first := settledHour()
	end := first.Add(runs*time.Minute + 5*time.Second)

	for _, c := range []struct {
		name string
		step time.Duration // from an ending to the start recorded after it
	}{{"recorded at one moment", 0}, {"recorded a step apart", time.Microsecond}} {
		t.Run(c.name, func(t *testing.T) {
			app, err := st.CreateApp(ctx, store.App{
				TenantID: tenant.ID, Name: "job-" + uniqueRunSuffix(), Image: "nginx:1", Type: appv1alpha1.TypeCronJob,
				Branch: "main", Port: 80, Replicas: 1, Tier: "starter",
			})
			if err != nil {
				t.Fatal(err)
			}
			var facts []store.ServiceEventFact
			for i := range runs {
				run := fmt.Sprintf("job-%d", 29970000-i)
				key, id := "cron:"+app.ID+":"+run, ids.Derive(ids.CronRun, run)
				started := first.Add(time.Duration(i) * time.Minute)
				ended := started.Add(time.Minute)
				if i > 0 {
					started = started.Add(c.step)
				}
				facts = append(facts,
					store.ServiceEventFact{SourceKey: key + ":started", AppID: app.ID, Type: store.EventFactCronRunStarted, At: started, RunID: id},
					store.ServiceEventFact{SourceKey: key + ":ended", AppID: app.ID, Type: store.EventFactCronRunEnded, At: ended, RunID: id, Status: store.EventStatusSucceeded})
			}
			if err := st.InsertServiceEventFacts(ctx, facts); err != nil {
				t.Fatal(err)
			}
			cr := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "job", Namespace: "default", Labels: map[string]string{core.LabelTenant: tenant.ID, store.LabelAppID: app.ID}},
				Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeCronJob, Schedule: "* * * * *"},
			}
			base := &core.Base{Client: fakeClient(cr), Namespace: "default", Authz: &fakeChecker{allow: true}}
			h, _ := serverWith(t, base, Deps{CronRunHistory: st, LogHistory: logs.NewLokiSource(loki.URL, loki.Client())})

			type line struct{ ID, Message, Timestamp string }
			type window struct {
				HasMore                    bool
				NextStartTime, NextEndTime string
				Logs                       []line
			}
			read := func(direction string, limit int) []line {
				t.Helper()
				from, to := first.Format(time.RFC3339), end.Format(time.RFC3339)
				var out []line
				for range 2*runs + 2 {
					q := url.Values{"ownerId": {tenant.ID}, "resource": {app.ID}, "instance": {""}, "direction": {direction}, "limit": {fmt.Sprint(limit)},
						"startTime": {from}, "endTime": {to}}
					res := do(t, h, http.MethodGet, "/v1/logs?"+q.Encode(), testToken, "")
					var page window
					if err := json.Unmarshal(res.Body.Bytes(), &page); res.Code != http.StatusOK || err != nil {
						t.Fatalf("GET /v1/logs?%s = %d %s", q.Encode(), res.Code, res.Body.String())
					}
					out = append(out, page.Logs...)
					if !page.HasMore {
						break
					}
					from, to = page.NextStartTime, page.NextEndTime
				}
				if direction == logs.DirectionBackward {
					slices.Reverse(out)
				}
				return out
			}

			// moments are the lines' minutes and the seconds they are placed at.
			moments := func(lines []line) (out []string) {
				for _, l := range lines {
					out = append(out, l.Timestamp[len("2026-12-30T10:"):])
				}
				return out
			}

			all := read(logs.DirectionForward, 100)
			started, finished := renderlog.PlatformStep.Line("Cron job run started"), renderlog.PlatformSuccess.Line("Cron job run finished successfully")
			if len(all) != 2*runs {
				t.Fatalf("the log reads %d lines, want %d", len(all), 2*runs)
			}
			for i, l := range all {
				if want := []string{started, finished}[i%2]; l.Message != want {
					t.Fatalf("line %d is %q, want %q", i, l.Message, want)
				}
			}
			for _, direction := range []string{logs.DirectionForward, logs.DirectionBackward} {
				for limit := range 13 {
					if got := read(direction, limit+1); !slices.Equal(got, all) {
						t.Errorf("%s, %d at a time = %s\nwant %s", direction, limit+1, moments(got), moments(all))
					}
				}
			}
		})
	}
}
