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
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// TestAResumeOntoFreeIsRefusedOnceTheMeterReadsTheFreeHoursSpentPG (w5/m929
// DoD 2): against the real meter, a Free web service its owner suspended
// cannot be resumed on REST, GraphQL or MCP once the workspace's Free
// instance run time for the month reaches Render's 750 hours, before any
// sweep has held it, and serverActions reads Resume blocked for that reason.
// One second short of the budget it reads ready, and with the month's usage
// gone the same resume brings the service back.
func TestAResumeOntoFreeIsRefusedOnceTheMeterReadsTheFreeHoursSpentPG(t *testing.T) {
	ctx, pool, st := ownerGuardPG(t)
	ws, err := st.CreateWorkspace(ctx, "freehours-resume-"+ids.New(ids.Workspace), store.PlanHobby, "client-1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM usage_hourly WHERE workspace_id = $1`, ws.ID)
		_ = st.DeleteTenant(context.Background(), ws.ID)
	})
	base := &core.Base{Client: fakeClient(), Namespace: "default", Workspace: fakeWorkspace{"client-1": ws.ID, "dana": ws.ID}}
	h, srv := serverWith(t, base, Deps{Store: st, ProjectsStore: st, EnvironmentsStore: st})

	created := do(t, h, http.MethodPost, "/v1/services", testToken, fmt.Sprintf(
		`{"type":"web_service","name":"web","ownerId":%[1]q,"image":{"ownerId":%[1]q,"imagePath":"nginx"},"serviceDetails":{"plan":"free","runtime":"image"}}`, ws.ID))
	var service struct{ Service struct{ ID string } }
	if created.Code != http.StatusCreated || json.Unmarshal(created.Body.Bytes(), &service) != nil || service.Service.ID == "" {
		t.Fatalf("create a Free web service = %d %s", created.Code, created.Body)
	}
	id := service.Service.ID
	if res := do(t, h, http.MethodPost, "/v1/services/"+id+"/suspend", testToken, ""); res.Code != http.StatusAccepted {
		t.Fatalf("suspend = %d %s, want 202", res.Code, res.Body)
	}

	now := time.Now().UTC()
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	meter := func(serviceID string, seconds int64) {
		t.Helper()
		if err := st.UpsertUsageHourly(ctx, store.HourlyRow{
			WorkspaceID: ws.ID, ServiceID: serviceID, ResourceKind: store.ResourceKindService,
			Kind: store.UsageKindInstanceSeconds, Tier: "free", WindowStart: monthStart, Quantity: seconds,
			SourceHealth: []store.UsageSourceObservation{{Source: store.UsageSourceInstance, State: store.UsageSourceHealthy, ExpectedFrom: monthStart}},
		}); err != nil {
			t.Fatal(err)
		}
	}
	resumePre := func() any {
		t.Helper()
		return actionField(gql(t, h, fmt.Sprintf(`{ serverActions(id: %q) { action precondition } }`, id))["serverActions"], core.ActionResume, "precondition")
	}

	meter(id, apps.DefaultFreeHoursBudget*3600-1)
	if pre := resumePre(); pre != nil {
		t.Fatalf("one second short of 750 h, serverActions resume = %v, want ready", pre)
	}
	meter("srv-another-free-service", 1)
	if pre := resumePre(); pre != core.PrecondFreeHoursExhausted {
		t.Fatalf("at 750 h, serverActions resume = %v, want %s", pre, core.PrecondFreeHoursExhausted)
	}
	refused := codedRefusal{
		status: http.StatusBadRequest, code: apps.FreeHoursErrorCode,
		msg:    `this workspace has used its monthly Free instance hours; Free web services resume at the start of next month, or upgrade "web" to a paid plan to run it now`,
		params: map[string]any{"month": apps.FreeHoursMonth(now)},
	}
	refused.onRenderREST(t, h, http.MethodPost, "/v1/services/"+id+"/resume", "")
	refused.onGraphQL(t, h, fmt.Sprintf(`mutation { resumeService(id: %q) { id } }`, id))
	refused.onMCP(t, mcpSessionAs(t, srv, "dana"), "resume_service", map[string]any{"serviceId": id})
	suspended := func() bool {
		t.Helper()
		var got struct{ Suspended string }
		res := do(t, h, http.MethodGet, "/v1/services/"+id, testToken, "")
		if res.Code != http.StatusOK || json.Unmarshal(res.Body.Bytes(), &got) != nil {
			t.Fatalf("GET service = %d %s", res.Code, res.Body)
		}
		return got.Suspended == "suspended"
	}
	if !suspended() {
		t.Fatal("a refused resume brought the service back")
	}

	if _, err := pool.Exec(ctx, `DELETE FROM usage_hourly WHERE workspace_id = $1`, ws.ID); err != nil {
		t.Fatal(err)
	}
	if res := do(t, h, http.MethodPost, "/v1/services/"+id+"/resume", testToken, ""); res.Code != http.StatusAccepted {
		t.Fatalf("resume with hours left = %d %s, want 202", res.Code, res.Body)
	}
	if suspended() {
		t.Fatal("a resume with hours left left the service suspended")
	}
}
