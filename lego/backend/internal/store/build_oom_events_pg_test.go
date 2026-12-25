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
	"maps"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w33/m590, w6/396: the build_ended fact of a build that ran out of memory
// keeps the limit it ran out of, and of a build that exited its exit status;
// the feed and the by-id read both return them, on the build_ended and on its
// build_failed deploy's deploy_ended alike; a build that recorded neither
// reads nothing.
func TestPGBuildOutOfMemoryReachesEventReads(t *testing.T) {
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
	ten, err := st.CreateWorkspace(ctx, fmt.Sprintf("build-oom-%d", time.Now().UnixNano()), PlanHobby, "test-build-oom")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.DeleteTenant(ctx, ten.ID) }()

	// read is a row's reason code, memory limit and exit, as one string.
	read := func(reason, limit string, exit *int32) string {
		got := reason + " " + limit
		if exit != nil {
			got += fmt.Sprintf(" exit %d", *exit)
		}
		return got
	}
	builds := map[string]*appv1alpha1.App{"oom": builtApp(2, true), "exit": builtAppExited(2, 2), "none": builtApp(2, false)}
	got := map[string]string{}
	for name, built := range builds {
		app, err := st.CreateApp(ctx, App{
			TenantID: ten.ID, Name: name, Repo: "https://github.com/bex-co/hello", Type: "web_service",
			Branch: "main", Port: 10000, Replicas: 1, Tier: "starter",
		})
		if err != nil {
			t.Fatal(err)
		}
		open := Deploy{ID: app.FirstDeployID, AppID: app.ID, Generation: 2, Status: DeployBuildInProgress, CreatedAt: time.Now().UTC()}
		for _, fact := range withBuildFailure(buildLifecycleFacts(open, DeployBuildFailed, nil, nil), built, open.Generation) {
			if _, err := st.InsertServiceEventFact(ctx, fact); err != nil {
				t.Fatalf("%s: insert %s: %v", name, fact.Type, err)
			}
		}
		if ok, err := st.TransitionDeploy(ctx, open.ID, DeployBuildFailed, RanImage{}, "build failed", "", "", nil); err != nil || !ok {
			t.Fatalf("%s: close the deploy build_failed: %v, %v", name, ok, err)
		}
		page, err := st.ListServiceEvents(ctx, app.ID, ten.ID, ServiceEventFilter{FactTypes: []string{string(EventFactBuildEnded)}, Limit: 10})
		if err != nil || len(page) != 1 || page[0].FactStatus != EventStatusFailed {
			t.Fatalf("%s: build_ended rows = %+v, %v", name, page, err)
		}
		lookup, err := st.GetServiceEvent(ctx, ten.ID, ids.Derive(ids.Event, page[0].Key))
		if err != nil {
			t.Fatal(err)
		}
		buildEnd, byID := read(page[0].ReasonCode, page[0].BuildMemoryLimit, page[0].FactExitCode), read(lookup.Event.ReasonCode, lookup.Event.BuildMemoryLimit, lookup.Event.FactExitCode)
		if buildEnd != byID {
			t.Fatalf("%s: build_ended feed %q and by-id %q disagree", name, buildEnd, byID)
		}
		got[name] = buildEnd

		// The deploy_ended reads the same build's end, by the fact.
		ended, err := st.ListServiceEvents(ctx, app.ID, ten.ID, ServiceEventFilter{Phases: []string{EventPhaseEnded}, Limit: 10})
		if err != nil || len(ended) != 1 || ended[0].Status != DeployBuildFailed {
			t.Fatalf("%s: deploy_ended rows = %+v, %v", name, ended, err)
		}
		endedLookup, err := st.GetServiceEvent(ctx, ten.ID, ids.Derive(ids.Event, ended[0].Key))
		if err != nil {
			t.Fatal(err)
		}
		deployEnd := func(r ServiceEventRow) string {
			reason := ""
			if r.End.OOMKilled {
				reason = EventReasonOOMKilled
			}
			return read(reason, r.BuildMemoryLimit, r.End.ExitCode)
		}
		if feed, byID := deployEnd(ended[0]), deployEnd(endedLookup.Event); feed != buildEnd || byID != buildEnd {
			t.Fatalf("%s: deploy_ended feed %q and by-id %q, want its build_ended's %q", name, feed, byID, buildEnd)
		}
	}
	want := map[string]string{"oom": EventReasonOOMKilled + " 8G exit 137", "exit": "  exit 2", "none": " "}
	if !maps.Equal(got, want) {
		t.Fatalf("build_ended reason, limit and exit = %q, want %q", got, want)
	}
}
