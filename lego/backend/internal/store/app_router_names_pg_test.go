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
	"slices"
	"testing"
	"time"
)

// w6/m869: every egress-identity record keeps the history of an App's router
// names, so a metrics read covering a window when a since-removed host served
// still reads that host's router. Asserted against real Postgres because the
// one-statement history update and the cascade are the contract.
func TestAppRouterNamesHistoryPG(t *testing.T) {
	st, pool, tenant := openDatastoreTestStore(t)
	ctx := context.Background()
	app, err := st.CreateApp(ctx, App{TenantID: tenant.ID, Name: "routed", Type: "web_service", Image: "nginx:1", Replicas: 1})
	if err != nil {
		t.Fatalf("CreateApp: %v", err)
	}
	record := func(t *testing.T, id string, routers ...string) {
		t.Helper()
		if err := st.RecordAppEgressIdentity(ctx, id, EgressIdentity{Routers: routers, Direct: true}); err != nil {
			t.Fatalf("RecordAppEgressIdentity(%v): %v", routers, err)
		}
	}
	since := func(t *testing.T, at time.Time, want ...string) {
		t.Helper()
		got, err := st.AppRouterNamesSince(ctx, app.ID, at)
		if err != nil {
			t.Fatalf("AppRouterNamesSince: %v", err)
		}
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Fatalf("names since %s = %v, want %v", at.Format(time.RFC3339Nano), got, want)
		}
	}
	const (
		subdomain = "websecure-ws-routed-routed-onbex-co-ab12@kubernetes"
		custom    = "websecure-ws-routed-shop-example-com-cd34@kubernetes"
	)
	hourAgo := time.Now().Add(-time.Hour)

	record(t, app.ID, subdomain, custom)
	since(t, hourAgo, custom, subdomain)

	// The custom domain is removed: its name stays for every window that
	// starts before it was seen gone, and only for those.
	record(t, app.ID, subdomain)
	since(t, hourAgo, custom, subdomain)
	since(t, time.Now().Add(time.Minute), subdomain)

	// The subdomain is disabled too: no name is current, and both still read.
	record(t, app.ID)
	since(t, hourAgo, custom, subdomain)
	since(t, time.Now().Add(time.Minute))

	// A host added back is current again; a name listed twice is one name.
	record(t, app.ID, custom, custom)
	since(t, time.Now().Add(time.Minute), custom)

	// A name gone longer than the longest metrics window is forgotten at the
	// next record, and one gone more recently is kept.
	if _, err := pool.Exec(ctx, `UPDATE app_router_names SET gone_at = now() - interval '33 days' WHERE service_id = $1 AND router = $2`, app.ID, subdomain); err != nil {
		t.Fatal(err)
	}
	record(t, app.ID, custom)
	since(t, time.Now().Add(-40*24*time.Hour), custom)

	// An App with no row keeps no history, and the record does not fail.
	record(t, "srv-has-no-row-"+tenant.ID, subdomain)
	if got, err := st.AppRouterNamesSince(ctx, "srv-has-no-row-"+tenant.ID, hourAgo); err != nil || len(got) != 0 {
		t.Fatalf("a rowless App's names = %v, %v; want none", got, err)
	}

	// The names go with the App's row.
	if err := st.DeleteApp(ctx, app.ID); err != nil {
		t.Fatalf("DeleteApp: %v", err)
	}
	var left int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM app_router_names WHERE service_id = $1`, app.ID).Scan(&left); err != nil || left != 0 {
		t.Fatalf("a deleted App kept %d router names (%v)", left, err)
	}
}
