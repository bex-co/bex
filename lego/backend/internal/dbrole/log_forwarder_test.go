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

package dbrole

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/logforward"
	"github.com/bex-co/bex/lego/backend/internal/metricsstream"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// The log forwarder's login runs every query the forwarder and its metrics
// exporter make, holds no privilege that none of them needs, and is refused the
// rest by Postgres (ADR129 D1).
func TestTheLogForwardersLoginHoldsWhatItNeedsAndNothingMore(t *testing.T) {
	ctx := context.Background()
	role, admin, scoped := login(t, LogForwarder)
	st := store.NewPGStore(scoped)
	tenant, err := store.NewPGStore(admin).CreateTenant(ctx, "forwarder-login", store.PlanPro)
	if err != nil {
		t.Fatal(err)
	}
	ws, app, project, environment := tenant.ID, ids.New(ids.Service), ids.New(ids.Project), "env-forwarder-login"
	must(t, admin, `INSERT INTO projects (id, tenant_id, name) VALUES ($1, $2, 'shop')`, project, ws)
	must(t, admin, `INSERT INTO environments (id, project_id, tenant_id, name) VALUES ($1, $2, $3, 'live')`, environment, project, ws)
	must(t, admin, `INSERT INTO apps (id, tenant_id, name, slug, type, image, project_id, environment_id) VALUES ($1, $2, 'web', 'web', 'web_service', 'nginx', $3, $4)`, app, ws, project, environment)
	must(t, admin, `INSERT INTO metrics_stream_settings (workspace_id, provider, url) VALUES ($1, 'CUSTOM', 'https://metrics.example.invalid')`, ws)

	var rev int64
	counted := func() error {
		saved, err := st.PutMetricsStreamCodes(ctx, ws, app, store.MetricsStreamCodes{Through: time.Now(), Rev: rev})
		if err == nil && !saved {
			err = fmt.Errorf("revision %d was not saved", rev)
		}
		rev++
		return err
	}
	steps := func() []step {
		return []step{
			{"CheckMigrated", func() error { return store.CheckMigrated(ctx, scoped) }},
			{"ListAllLogStreamSettings", func() error { _, err := st.ListAllLogStreamSettings(ctx); return err }},
			{"DeployRefsByGeneration", func() error { _, err := st.DeployRefsByGeneration(ctx, app, 1); return err }},
			{"LiveDeployRefs", func() error { _, err := st.LiveDeployRefs(ctx, app); return err }},
			{"ListAllMetricsStreamSettings", func() error { _, err := st.ListAllMetricsStreamSettings(ctx); return err }},
			{"ListServiceGroupings", func() error {
				got, err := st.ListServiceGroupings(ctx, ws)
				if want := (store.ServiceGrouping{Project: "shop", Environment: "live"}); err == nil && got[app] != want {
					err = fmt.Errorf("groupings = %v", got)
				}
				return err
			}},
			{"ListPlacementNames", func() error { _, err := st.ListPlacementNames(ctx, ws); return err }},
			{"GetMetricsStreamCodes", func() error {
				got, err := st.GetMetricsStreamCodes(ctx, ws, app)
				rev = got.Rev
				return err
			}},
			{"PutMetricsStreamCodes", counted}, // the first run inserts the row, the second updates it
			{"PutMetricsStreamCodes", counted},
		}
	}
	allowsEachStepAndNeedsEachGrant(t, role, admin, scoped, steps)
	coversEveryMethod(t, steps(), nil,
		reflect.TypeFor[logforward.Settings](), reflect.TypeFor[logforward.Deploys](), reflect.TypeFor[metricsstream.Settings](), reflect.TypeFor[metricsstream.CodeTotals]())

	refusesTheRest(t, scoped,
		`UPDATE apps SET image = image`, `INSERT INTO deploys (id) VALUES ('dep-x')`, `UPDATE deploys SET status = 'live'`, `SELECT repo FROM apps`,
		`SELECT live_urls FROM deploys`, `UPDATE log_stream_settings SET endpoint = 'x'`, `UPDATE metrics_stream_settings SET url = 'x'`,
		`DELETE FROM metrics_stream_code_totals`, `SELECT 1 FROM tenants`, `SELECT 1 FROM tenant_members`, `SELECT 1 FROM audit_events`,
		`SELECT 1 FROM usage_hourly`, `SELECT 1 FROM object_access_keys`, `SELECT 1 FROM registry_credentials`, `SELECT ip_allow_list FROM environments`,
		`CREATE TABLE mine (id int)`)
}
