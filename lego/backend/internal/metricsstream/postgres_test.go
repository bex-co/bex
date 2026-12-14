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

package metricsstream

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

type memMonitorStore struct {
	rows map[string]store.PostgresDatadog
}

func (m *memMonitorStore) PutPostgresDatadog(_ context.Context, in store.PostgresDatadog) error {
	m.rows[in.PostgresID] = in
	return nil
}
func (m *memMonitorStore) GetPostgresDatadog(_ context.Context, id string) (store.PostgresDatadog, bool, error) {
	r, ok := m.rows[id]
	return r, ok, nil
}
func (m *memMonitorStore) ListPostgresDatadog(_ context.Context, ws string) ([]store.PostgresDatadog, error) {
	var out []store.PostgresDatadog
	for _, r := range m.rows {
		if ws == "" || r.WorkspaceID == ws {
			out = append(out, r)
		}
	}
	return out, nil
}
func (m *memMonitorStore) DeletePostgresDatadog(_ context.Context, ids ...string) error {
	for _, id := range ids {
		delete(m.rows, id)
	}
	return nil
}

func newMonitors() (*Monitors, *memMonitorStore, *memKV) {
	st := &memMonitorStore{rows: map[string]store.PostgresDatadog{}}
	kv := &memKV{m: map[string]map[string]string{}}
	return &Monitors{Store: st, Secret: kv}, st, kv
}

func TestMonitorsSetStoresTheKeyInTheSecretStoreAndTheSiteInTheDatabase(t *testing.T) {
	m, st, kv := newMonitors()
	ctx := context.Background()
	if err := m.Set(ctx, "tea-a", "dpg-1", str("k1"), nil); err != nil {
		t.Fatal(err)
	}
	if row := st.rows["dpg-1"]; row.Site != "US1" || row.WorkspaceID != "tea-a" {
		t.Fatalf("row = %+v, want the default site US1", row)
	}
	if kv.m[PostgresSecretPath("tea-a", "dpg-1")][SecretKey] != "k1" {
		t.Fatal("the key is not in the secret store")
	}
	// A site alone moves a monitored database and keeps its key.
	if err := m.Set(ctx, "tea-a", "dpg-1", nil, str("eu1")); err != nil {
		t.Fatal(err)
	}
	if st.rows["dpg-1"].Site != "EU1" || kv.m[PostgresSecretPath("tea-a", "dpg-1")][SecretKey] != "k1" {
		t.Fatalf("site change lost the key or the site: %+v", st.rows["dpg-1"])
	}
	if site, _ := m.Site(ctx, "dpg-1"); site != "EU1" {
		t.Fatalf("Site = %q", site)
	}
	// An empty key removes it, key and row.
	if err := m.Set(ctx, "tea-a", "dpg-1", str(""), nil); err != nil {
		t.Fatal(err)
	}
	if len(st.rows) != 0 || len(kv.m) != 0 {
		t.Fatalf("empty key left rows %v, secrets %v", st.rows, kv.m)
	}
}

func TestMonitorsRefuseASiteAloneOnAnUnmonitoredDatabaseAndAnUnknownSite(t *testing.T) {
	m, _, _ := newMonitors()
	for _, c := range []struct {
		key, site *string
		want      string
	}{
		{nil, str("US1"), "needs a datadogAPIKey"},
		{str("k"), str("moon"), "datadogSite must be one of"},
	} {
		err := m.Set(context.Background(), "tea-a", "dpg-1", c.key, c.site)
		if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("Set(%v, %v) = %v, want a 400 containing %q", c.key, c.site, err, c.want)
		}
	}
}

func TestMonitorsCopyGivesARecoveryTheSourceKeyAndSite(t *testing.T) {
	m, st, kv := newMonitors()
	ctx := context.Background()
	if err := m.Set(ctx, "tea-a", "dpg-src", str("k1"), str("US3")); err != nil {
		t.Fatal(err)
	}
	if err := m.Copy(ctx, "tea-a", "dpg-src", "dpg-new", nil); err != nil {
		t.Fatal(err)
	}
	if st.rows["dpg-new"].Site != "US3" || kv.m[PostgresSecretPath("tea-a", "dpg-new")][SecretKey] != "k1" {
		t.Fatalf("copy = %+v", st.rows["dpg-new"])
	}
	// A source without monitoring copies nothing.
	if err := m.Copy(ctx, "tea-a", "dpg-none", "dpg-new2", nil); err != nil || st.rows["dpg-new2"].PostgresID != "" {
		t.Fatalf("copy of an unmonitored source = %v, %+v", err, st.rows["dpg-new2"])
	}
}

func TestMonitorsPurgeWorkspaceDeletesEveryKey(t *testing.T) {
	m, _, kv := newMonitors()
	ctx := context.Background()
	_ = m.Set(ctx, "tea-a", "dpg-1", str("k"), nil)
	_ = m.Set(ctx, "tea-a", "dpg-2", str("k"), nil)
	_ = m.Set(ctx, "tea-b", "dpg-3", str("k"), nil)
	if err := m.PurgeWorkspace(ctx, "tea-a"); err != nil {
		t.Fatal(err)
	}
	if len(kv.m) != 1 || kv.m[PostgresSecretPath("tea-b", "dpg-3")] == nil {
		t.Fatalf("secrets after purge = %v", kv.m)
	}
}
