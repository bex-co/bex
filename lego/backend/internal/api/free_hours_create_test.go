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
	"net/http"
	"testing"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/core"
)

// TestAFreeWebServiceCreateIsRefusedOnEverySurfaceOnceTheFreeHoursAreSpent
// (w4/m725): with the workspace's Free instance hours for the month spent, a
// Free web service create answers 400 FREE_INSTANCE_HOURS_EXHAUSTED on REST,
// GraphQL and MCP, with the text Render's create page matches ("free tier
// usage quota has been exhausted"), and nothing is created. Render's REST
// operation carries no bex code (w8/411); the message and params do. With
// hours left the same create goes through.
func TestAFreeWebServiceCreateIsRefusedOnEverySurfaceOnceTheFreeHoursAreSpent(t *testing.T) {
	setup := func(t *testing.T, usedSeconds int64) (http.Handler, *Server, client.Client) {
		t.Helper()
		cl := fakeClient()
		base := &core.Base{Client: cl, Namespace: "default", Workspace: fakeWorkspace{"client-1": "tea-cli", "dana": "tea-cli"},
			Clock: func() time.Time { return time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC) }}
		h, srv := serverWith(t, base, Deps{})
		srv.Apps.FreeInstanceHours = 1
		srv.Apps.FreeInstanceSeconds = func(_ context.Context, workspaceID string, monthStart, _ time.Time) (int64, error) {
			if workspaceID != "tea-cli" || !monthStart.Equal(time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)) {
				t.Errorf("asked for %s from %s, want tea-cli's November", workspaceID, monthStart)
			}
			return usedSeconds, nil
		}
		return h, srv, cl
	}
	nothingCreated := func(t *testing.T, cl client.Client) {
		t.Helper()
		var list appv1alpha1.AppList
		if err := cl.List(context.Background(), &list); err != nil || len(list.Items) != 0 {
			t.Fatalf("Apps after a refused create = %d (%v), want none", len(list.Items), err)
		}
	}
	const restBody = `{"type":"web_service","name":"web","ownerId":"tea-cli","image":{"ownerId":"tea-cli","imagePath":"nginx"},"serviceDetails":{"plan":"free","runtime":"image"}}`
	refused := codedRefusal{
		status: http.StatusBadRequest, code: apps.FreeHoursErrorCode,
		msg:    "free tier usage quota has been exhausted: this workspace has used its Free instance hours for this month; select a paid compute plan to continue",
		params: map[string]any{"month": "2026-11"},
	}
	t.Run("REST", func(t *testing.T) {
		h, _, cl := setup(t, 3600)
		refused.onRenderREST(t, h, http.MethodPost, "/v1/services", restBody)
		nothingCreated(t, cl)
	})
	t.Run("GraphQL", func(t *testing.T) {
		h, _, cl := setup(t, 3600)
		refused.onGraphQL(t, h, `mutation { createService(ownerId: "tea-cli", name: "web", image: "nginx", plan: "free") { id } }`)
		nothingCreated(t, cl)
	})
	t.Run("MCP", func(t *testing.T) {
		_, srv, cl := setup(t, 3600)
		refused.onMCP(t, mcpSessionAs(t, srv, "dana"), "create_web_service", map[string]any{"name": "web", "image": "nginx", "runtime": "image", "plan": "free"})
		nothingCreated(t, cl)
	})
	t.Run("hours left", func(t *testing.T) {
		h, _, _ := setup(t, 3599)
		if res := do(t, h, http.MethodPost, "/v1/services", testToken, restBody); res.Code != http.StatusCreated {
			t.Fatalf("POST /v1/services with hours left = %d %s, want 201", res.Code, res.Body)
		}
	})
}

// meteringStore is an intent store that accounts the Free instance meter, as
// *store.PGStore does; every other IntentStore method is the nil interface's.
type meteringStore struct {
	apps.IntentStore
	asked string
}

func (m *meteringStore) FreeInstanceSecondsOf(_ context.Context, workspaceID string, _, _ time.Time) (int64, error) {
	m.asked = workspaceID
	return 42, nil
}

// TestTheFreeHoursGateReadsTheStoresMeter (w4/m725): the composition root
// hands the create gate the intent store's Free instance meter and
// BEX_FREE_INSTANCE_HOURS; a store that cannot account the meter (and no
// store at all) leaves the gate off, as it leaves the sweeper off.
func TestTheFreeHoursGateReadsTheStoresMeter(t *testing.T) {
	meter := &meteringStore{}
	metered := &apps.Service{}
	wireFreeHoursGate(metered, Deps{Store: meter, FreeInstanceHours: 0.5})
	if metered.FreeInstanceSeconds == nil || metered.FreeInstanceHours != 0.5 {
		t.Fatalf("gate = %v, %v hours; want the store's meter and the configured budget", metered.FreeInstanceSeconds != nil, metered.FreeInstanceHours)
	}
	if got, err := metered.FreeInstanceSeconds(context.Background(), "tea-cli", time.Time{}, time.Time{}); err != nil || got != 42 || meter.asked != "tea-cli" {
		t.Fatalf("meter read = %d, %v (asked %q); want the store's 42 for tea-cli", got, err, meter.asked)
	}
	for name, store := range map[string]apps.IntentStore{"no store": nil, "a store without the meter": protectedServices{}} {
		unmetered := &apps.Service{}
		wireFreeHoursGate(unmetered, Deps{Store: store, FreeInstanceHours: 0.5})
		if unmetered.FreeInstanceSeconds != nil {
			t.Fatalf("%s: the gate is on, want it off", name)
		}
	}
}
