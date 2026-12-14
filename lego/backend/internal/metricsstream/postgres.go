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
	"fmt"
	"strings"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// Render's Postgres Datadog monitoring (w2/130, https://render.com/docs/datadog):
// a database with a datadogAPIKey and a datadogSite sends its metrics to
// that Datadog account. The exporter pushes its Postgres series (ADR129 D13)
// through the same Datadog encoder the workspace's metrics stream uses.

// DefaultDatadogSite is Render's default, "US1".
const DefaultDatadogSite = "US1"

// datadogSites maps the region codes to the Datadog site each reaches: the
// four of Render's own Datadog site list (observability-page.md).
var datadogSites = map[string]string{
	"US1": "datadoghq.com",
	"US3": "us3.datadoghq.com",
	"US5": "us5.datadoghq.com",
	"EU1": "datadoghq.eu",
}

// CanonicalDatadogSite folds a site code to its upper-case form, or reports
// false for one Datadog has no site for. An empty site is the default, US1.
func CanonicalDatadogSite(site string) (string, bool) {
	site = strings.ToUpper(strings.TrimSpace(site))
	if site == "" {
		return DefaultDatadogSite, true
	}
	_, ok := datadogSites[site]
	return site, ok
}

// DatadogSiteCodes lists the accepted site codes, for refusal messages.
func DatadogSiteCodes() string {
	return "US1, US3, US5, EU1"
}

// DatadogIntakeURL is the API origin of a canonical site code.
func DatadogIntakeURL(site string) string {
	return "https://api." + datadogSites[site]
}

// PostgresSecretPath is where a Postgres's Datadog API key is kept in OpenBao,
// under the metrics streams' prefix the exporter's role already reads.
func PostgresSecretPath(workspaceID, postgresID string) string {
	return "metrics-streams/" + workspaceID + "/postgres/" + postgresID
}

// MonitorStore is the Monitors' seam to the control-plane store.
type MonitorStore interface {
	PutPostgresDatadog(ctx context.Context, in store.PostgresDatadog) error
	GetPostgresDatadog(ctx context.Context, postgresID string) (store.PostgresDatadog, bool, error)
	ListPostgresDatadog(ctx context.Context, workspaceID string) ([]store.PostgresDatadog, error)
	DeletePostgresDatadog(ctx context.Context, postgresIDs ...string) error
}

// Monitors stores each Postgres's Datadog key and site. It does no
// authorization: the Postgres service authorizes the verb that reaches it.
type Monitors struct {
	Store  MonitorStore
	Secret core.SecretKV
}

// Set applies a create's or PATCH's datadogAPIKey and datadogSite. A nil
// field is absent. An empty key removes the monitoring (Render: "Pass empty
// string to remove"); a key stores it, with the site given or US1; a site
// alone changes the site of a monitored database. The key is never read back.
func (m *Monitors) Set(ctx context.Context, workspaceID, postgresID string, apiKey, site *string) error {
	if m == nil || m.Store == nil || m.Secret == nil {
		return core.Unavailable("Postgres Datadog monitoring is not configured on this platform")
	}
	if apiKey != nil && *apiKey == "" {
		return m.Remove(ctx, workspaceID, postgresID)
	}
	cur, had, err := m.Store.GetPostgresDatadog(ctx, postgresID)
	if err != nil {
		return err
	}
	canon := cur.Site
	if site != nil {
		var ok bool
		if canon, ok = CanonicalDatadogSite(*site); !ok {
			return fmt.Errorf("%w: datadogSite must be one of %s", core.ErrBadRequest, DatadogSiteCodes())
		}
	}
	if canon == "" {
		canon = DefaultDatadogSite
	}
	if apiKey == nil && !had {
		return fmt.Errorf("%w: datadogSite needs a datadogAPIKey: this database has none", core.ErrBadRequest)
	}
	if apiKey != nil {
		if err := m.Secret.Put(ctx, PostgresSecretPath(workspaceID, postgresID), map[string]string{SecretKey: *apiKey}); err != nil {
			return fmt.Errorf("store postgres datadog key: %w", err)
		}
	}
	return m.Store.PutPostgresDatadog(ctx, store.PostgresDatadog{PostgresID: postgresID, WorkspaceID: workspaceID, Site: canon})
}

// Site reports a Postgres's Datadog site, or "" when it is not monitored. It
// is all a read says: the key is never returned.
func (m *Monitors) Site(ctx context.Context, postgresID string) (string, error) {
	if m == nil || m.Store == nil {
		return "", nil
	}
	row, ok, err := m.Store.GetPostgresDatadog(ctx, postgresID)
	if err != nil || !ok {
		return "", err
	}
	return row.Site, nil
}

// Copy gives target the key of source and, when site is nil, source's site: a
// recovery's default (Render: "Defaults to the API key of the original
// database"). A source with no monitoring copies nothing.
func (m *Monitors) Copy(ctx context.Context, workspaceID, sourceID, targetID string, site *string) error {
	if m == nil || m.Store == nil || m.Secret == nil {
		return nil
	}
	row, ok, err := m.Store.GetPostgresDatadog(ctx, sourceID)
	if err != nil || !ok {
		return err
	}
	data, err := m.Secret.Get(ctx, PostgresSecretPath(workspaceID, sourceID))
	if err != nil || data[SecretKey] == "" {
		return err
	}
	key := data[SecretKey]
	if site == nil {
		site = &row.Site
	}
	return m.Set(ctx, workspaceID, targetID, &key, site)
}

// Remove drops the named Postgres's monitoring. Absent is no error.
func (m *Monitors) Remove(ctx context.Context, workspaceID string, postgresIDs ...string) error {
	if m == nil || m.Store == nil || m.Secret == nil {
		return nil
	}
	for _, id := range postgresIDs {
		if err := m.Secret.Delete(ctx, PostgresSecretPath(workspaceID, id)); err != nil {
			return fmt.Errorf("remove postgres datadog key: %w", err)
		}
	}
	return m.Store.DeletePostgresDatadog(ctx, postgresIDs...)
}

// PurgeWorkspace removes every monitored Postgres's key of a deleted workspace.
func (m *Monitors) PurgeWorkspace(ctx context.Context, tenantID string) error {
	if m == nil || m.Store == nil || m.Secret == nil {
		return nil
	}
	rows, err := m.Store.ListPostgresDatadog(ctx, tenantID)
	if err != nil {
		return err
	}
	for _, r := range rows {
		if err := m.Secret.Delete(ctx, PostgresSecretPath(tenantID, r.PostgresID)); err != nil {
			return fmt.Errorf("delete postgres datadog key: %w", err)
		}
	}
	return nil
}
