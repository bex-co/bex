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
)

// w33/m590: the build_ended fact of a build that ran out of memory keeps the
// limit it ran out of, and the feed and the by-id read both return it; a
// build that failed otherwise reads none.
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

	limits := map[string]string{}
	for name, oom := range map[string]bool{"oom": true, "exit": false} {
		app, err := st.CreateApp(ctx, App{
			TenantID: ten.ID, Name: name, Repo: "https://github.com/bex-co/hello", Type: "web_service",
			Branch: "main", Port: 10000, Replicas: 1, Tier: "starter",
		})
		if err != nil {
			t.Fatal(err)
		}
		open := Deploy{ID: app.FirstDeployID, AppID: app.ID, Generation: 2, Status: DeployBuildInProgress, CreatedAt: time.Now().UTC()}
		for _, fact := range withBuildOutOfMemory(buildLifecycleFacts(open, DeployBuildFailed, nil, nil), builtApp(2, oom), open.Generation) {
			if _, err := st.InsertServiceEventFact(ctx, fact); err != nil {
				t.Fatalf("%s: insert %s: %v", name, fact.Type, err)
			}
		}
		page, err := st.ListServiceEvents(ctx, app.ID, ten.ID, ServiceEventFilter{FactTypes: []string{string(EventFactBuildEnded)}, Limit: 10})
		if err != nil || len(page) != 1 || page[0].FactStatus != EventStatusFailed {
			t.Fatalf("%s: build_ended rows = %+v, %v", name, page, err)
		}
		lookup, err := st.GetServiceEvent(ctx, ten.ID, ids.Derive(ids.Event, page[0].Key))
		if err != nil {
			t.Fatal(err)
		}
		if page[0].BuildMemoryLimit != lookup.Event.BuildMemoryLimit || page[0].ReasonCode != lookup.Event.ReasonCode {
			t.Fatalf("%s: feed %+v and by-id %+v disagree", name, page[0], lookup.Event)
		}
		limits[name] = page[0].ReasonCode + " " + page[0].BuildMemoryLimit
	}
	if limits["oom"] != EventReasonOOMKilled+" 8G" || limits["exit"] != " " {
		t.Fatalf("reason and limit = %q, want the OOM build's %q and nothing for the other", limits, EventReasonOOMKilled+" 8G")
	}
}
