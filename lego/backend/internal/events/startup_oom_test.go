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
	"testing"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w4/630: a release that ran out of memory while starting ends with
// reason.failure.oomKilled naming its plan's limit, on the service's feed and
// on the by-id read, as server_failed does for a running instance. A crash
// that was not a memory kill carries no oomKilled at all.
func TestDeployEndedOOMNamesThePlansMemoryLimit(t *testing.T) {
	exit := int32(137)
	oom := store.ServiceEventRow{Key: "dep-oom:ended", At: now, Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded,
		DeployID: "dep-oom", Status: store.DeployUpdateFailed, End: store.DeployEnd{ExitCode: &exit, OOMKilled: true}}
	limit := func(ev Event) string {
		t.Helper()
		if ev.Type != TypeDeployEnded || ev.Details.EndReason == nil || ev.Details.EndReason.Failure == nil ||
			ev.Details.EndReason.Failure.OOMKilled == nil {
			t.Fatalf("event %+v carries no oomKilled", ev)
		}
		return ev.Details.EndReason.Failure.OOMKilled.MemoryLimit
	}
	app := sampleApp("web", "srv-1", "")
	app.Spec.Tier = "free"

	listed, err := newService(&fakeStore{rows: []store.ServiceEventRow{oom}}, app).List(t.Context(), "web", Filter{})
	if err != nil || len(listed) != 1 {
		t.Fatalf("List = %+v, %v", listed, err)
	}
	if got := limit(listed[0]); got != "512Mi" {
		t.Errorf("listed memoryLimit = %q, want 512Mi", got)
	}

	st := &fakeStore{lookup: store.ServiceEventLookup{Event: oom, ServiceID: "srv-1"}}
	got, err := newService(st, app).Get(t.Context(), ids.Derive(ids.Event, oom.Key))
	if err != nil {
		t.Fatal(err)
	}
	if got := limit(got); got != "512Mi" {
		t.Errorf("by-id memoryLimit = %q, want 512Mi", got)
	}

	crash := oom
	crash.End = store.DeployEnd{ExitCode: new(int32(3))}
	ev := view(crash, "srv-1")
	withMemoryLimit(&ev, crash, app)
	if f := ev.Details.EndReason.Failure; f == nil || f.OOMKilled != nil || ev.Details.MemoryLimit != "" {
		t.Errorf("a crash reads %+v, want no memory limit", ev.Details)
	}

	// w6/396: a build that ran out of memory names its build's limit on its
	// deploy's deploy_ended, as on its build_ended, never the plan's.
	build := store.ServiceEventRow{Key: "dep-bld:ended", At: now, Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded,
		DeployID: "dep-bld", Status: store.DeployBuildFailed, End: store.DeployEnd{ExitCode: &exit, OOMKilled: true},
		BuildMemoryLimit: "8G", DeployPlan: "free"}
	listed, err = newService(&fakeStore{rows: []store.ServiceEventRow{build}}, app).List(t.Context(), "web", Filter{})
	if err != nil || len(listed) != 1 {
		t.Fatalf("List = %+v, %v", listed, err)
	}
	if got := limit(listed[0]); got != "8G" {
		t.Errorf("a build's deploy_ended memoryLimit = %q, want the build's 8G", got)
	}
}

// w5/m930 (w34-routine/399): an out-of-memory event names the limit of the
// release that ran when it happened, on the feed and by id, whatever plan is
// saved since (w6/m609) or deployed since: the deploy's own plan for a
// deploy_ended or pre_deploy_ended, the limit a server_failed recorded as it
// happened. A row recorded before either was kept reads the plan the
// instances run, never a plan only saved.
func TestAnOOMEventKeepsTheLimitOfTheReleaseThatRan(t *testing.T) {
	exit := int32(137)
	deployEnded := store.ServiceEventRow{Key: "dep-oom:ended", At: now, Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded,
		DeployID: "dep-oom", Status: store.DeployUpdateFailed, End: store.DeployEnd{ExitCode: &exit, OOMKilled: true}, DeployPlan: "free"}
	preDeploy := store.ServiceEventRow{Key: "fact:pre:dep-pre", At: now, Source: store.EventSourceFact, FactType: string(store.EventFactPreDeployEnded),
		FactStatus: store.EventStatusFailed, DeployID: "dep-pre", PreDeployEnd: store.DeployEnd{ExitCode: &exit, OOMKilled: true}, DeployPlan: "free"}
	serverFailed := store.ServiceEventRow{Key: "fact:exit:srv-1:web-1:0", At: now, Source: store.EventSourceFact, FactType: string(store.EventFactServerFailed),
		ReasonCode: store.EventReasonOOMKilled, FactMemoryLimit: "512Mi"}
	legacy := deployEnded
	legacy.Key, legacy.DeployID, legacy.DeployPlan = "dep-old:ended", "dep-old", ""
	limit := func(ev Event) string {
		if ev.Type == TypeServerFailed {
			return ev.Details.MemoryLimit
		}
		if r := ev.Details.EndReason; r != nil && r.Failure != nil && r.Failure.OOMKilled != nil {
			return r.Failure.OOMKilled.MemoryLimit
		}
		return "none"
	}
	for name, tc := range map[string]struct {
		saved, running string
		legacy         string
	}{
		"before any change":          {"free", "free", "512Mi"},
		"after a save-only Standard": {"standard", "free", "512Mi"},
		"after a deployed Standard":  {"standard", "standard", "2Gi"},
	} {
		t.Run(name, func(t *testing.T) {
			app := sampleApp("web", "srv-1", "")
			app.Spec.Tier, app.Status.ServedTier = tc.saved, tc.running
			listed, err := newService(&fakeStore{rows: []store.ServiceEventRow{deployEnded, preDeploy, serverFailed, legacy}}, app).List(t.Context(), "web", Filter{})
			if err != nil || len(listed) != 4 {
				t.Fatalf("List = %+v, %v", listed, err)
			}
			for i, want := range []string{"512Mi", "512Mi", "512Mi", tc.legacy} {
				if got := limit(listed[i]); got != want {
					t.Errorf("listed %s memoryLimit = %q, want %q", listed[i].Type, got, want)
				}
			}
			for _, row := range []store.ServiceEventRow{deployEnded, preDeploy, serverFailed} {
				st := &fakeStore{lookup: store.ServiceEventLookup{Event: row, ServiceID: "srv-1"}}
				got, err := newService(st, app).Get(t.Context(), ids.Derive(ids.Event, row.Key))
				if err != nil {
					t.Fatal(err)
				}
				if got := limit(got); got != "512Mi" {
					t.Errorf("by-id %s memoryLimit = %q, want 512Mi", row.Key, got)
				}
			}
		})
	}
	// A service that is gone still names the recorded limit by id.
	st := &fakeStore{lookup: store.ServiceEventLookup{Event: deployEnded, ServiceID: "srv-gone"}}
	got, err := newService(st).Get(t.Context(), ids.Derive(ids.Event, deployEnded.Key))
	if err != nil {
		t.Fatal(err)
	}
	if got := limit(got); got != "512Mi" {
		t.Errorf("a deleted service's deploy_ended memoryLimit = %q, want the recorded 512Mi", got)
	}
}
