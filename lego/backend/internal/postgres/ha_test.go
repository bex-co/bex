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

package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestHACreate: every ≥1-CPU plan (w2/m171), by bex id or Render alias, is
// admitted with enableHighAvailability and wires the CR spec intent.
func TestHACreate(t *testing.T) {
	for _, plan := range []string{"1c-2g", "pro-4gb", "1c-4g", "pro_4gb", "basic-4gb", "2c-4g"} {
		t.Run(plan, func(t *testing.T) { testHACreate(t, plan) })
	}
}

func testHACreate(t *testing.T, plan string) {
	svc, cl := newService()
	w := serveREST(svc, "POST", "/v1/postgres",
		`{"name":"ha-db","version":"16","plan":"`+plan+`","enableHighAvailability":true}`)
	if w.Code != 201 {
		t.Fatalf("create => 201, got %d: %s", w.Code, w.Body.String())
	}
	var view PostgresView
	_ = json.Unmarshal(w.Body.Bytes(), &view)
	var cr appv1alpha1.Database
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: view.ID}, &cr); err != nil {
		t.Fatalf("CR not created: %v", err)
	}
	if !cr.Spec.HighAvailability || cr.Spec.Plan != tiers.Postgres.CanonicalID(plan) {
		t.Errorf("spec = plan %q HA %v, want plan %q with HA", cr.Spec.Plan, cr.Spec.HighAvailability, tiers.Postgres.CanonicalID(plan))
	}
	// As on Render, the create response already reports the configured HA
	// while no standby exists yet (w2/059).
	if !view.HighAvailabilityEnabled {
		t.Errorf("create response highAvailabilityEnabled = false, want the requested true")
	}
}

// TestHighAvailabilityViewIsConfiguredNotObserved pins w2/059: the wire field
// is the configured value in every lifecycle state, as on Render (its create
// response says true while `creating`), and the observed standby is a separate
// bex field the dashboard and metrics read.
func TestHighAvailabilityViewIsConfiguredNotObserved(t *testing.T) {
	for _, tc := range []struct {
		name               string
		spec, observed     bool
		wantEnabled, ready bool
	}{
		{"enabling, standby not ready yet", true, false, true, false},
		{"enabled and ready", true, true, true, true},
		{"disabling, standby still running", false, true, false, true},
		{"off", false, false, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := &appv1alpha1.Database{
				ObjectMeta: metav1.ObjectMeta{Name: "ha-db", Namespace: "default"},
				Spec:       appv1alpha1.DatabaseSpec{Plan: "1c-2g", HighAvailability: tc.spec},
				Status:     appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseProvisioning, HighAvailabilityEnabled: tc.observed},
			}
			v := pgView(db)
			if v.HighAvailabilityEnabled != tc.wantEnabled || v.HighAvailabilityRequested != tc.wantEnabled {
				t.Errorf("enabled/requested = %v/%v, want %v (configured)", v.HighAvailabilityEnabled, v.HighAvailabilityRequested, tc.wantEnabled)
			}
			if v.HighAvailabilityReady != tc.ready {
				t.Errorf("ready = %v, want %v (observed)", v.HighAvailabilityReady, tc.ready)
			}
		})
	}
}

// TestHARefusedBelowOneCPU pins Render's plan rule on every service write path
// (w8/m43): create, PATCH, the plan-only SetPlan, and their dry runs refuse HA
// on a sub-1-CPU plan with a 400 naming the requirement, and nothing is written.
func TestHARefusedBelowOneCPU(t *testing.T) {
	const want = "high availability requires a Postgres plan with at least 1 CPU"
	for _, plan := range []string{"", "free", "basic-256mb", "basic-1gb", "0.5c-1g"} {
		svc, cl := newService()
		planField := "" // left out: the default plan
		if plan != "" {
			planField = `"plan":"` + plan + `",`
		}
		w := serveREST(svc, "POST", "/v1/postgres",
			`{"name":"ha-db","version":"16",`+planField+`"enableHighAvailability":true}`)
		if w.Code != 400 || !strings.Contains(w.Body.String(), want) || !strings.Contains(w.Body.String(), "POSTGRES_HA_PLAN_UNSUPPORTED") {
			t.Errorf("create plan %q + HA => want 400 %q, got %d: %s", plan, want, w.Code, w.Body.String())
		}
		var list appv1alpha1.DatabaseList
		if err := cl.List(context.Background(), &list); err != nil || len(list.Items) != 0 {
			t.Errorf("create plan %q + HA wrote %d databases (err %v)", plan, len(list.Items), err)
		}
	}

	svc, cl := newService()
	seedDatabase(t, cl, "free-db")
	for _, body := range []string{`{"enableHighAvailability":true}`, `{"enableHighAvailability":true,"plan":"basic-1gb"}`} {
		w := serveREST(svc, "PATCH", "/v1/postgres/free-db", body)
		if w.Code != 400 || !strings.Contains(w.Body.String(), want) {
			t.Errorf("PATCH %s => want 400 %q, got %d: %s", body, want, w.Code, w.Body.String())
		}
	}
	enabled := true
	if _, err := svc.UpdatePostgresDryRun(context.Background(), "free-db", PostgresPatch{EnableHighAvailability: &enabled}); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("UpdatePostgresDryRun HA on free => want ErrBadRequest, got %v", err)
	}
	var cr appv1alpha1.Database
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "free-db"}, &cr); err != nil {
		t.Fatal(err)
	}
	if cr.Spec.HighAvailability {
		t.Error("refused PATCH must leave spec.highAvailability false")
	}
}

// TestHAPlanChangeUnderHARefused: moving an HA database to a plan without HA is
// refused with the remedy — never by silently switching HA off — while
// disabling HA, doing both in one PATCH, and unrelated edits stay allowed.
func TestHAPlanChangeUnderHARefused(t *testing.T) {
	ctx := context.Background()
	svc, cl := newService()
	seedDatabaseSpec(t, cl, "ha-db", appv1alpha1.DatabaseSpec{Plan: "basic-256mb", HighAvailability: true}, false)

	const remedy = "disable high availability first"
	w := serveREST(svc, "PATCH", "/v1/postgres/ha-db", `{"plan":"free"}`)
	if w.Code != 400 || !strings.Contains(w.Body.String(), remedy) {
		t.Errorf("PATCH plan under HA => want 400 %q, got %d: %s", remedy, w.Code, w.Body.String())
	}
	if _, err := svc.SetPlan(ctx, "ha-db", "basic-1gb"); err == nil || !strings.Contains(err.Error(), remedy) {
		t.Errorf("SetPlan under HA => want %q, got %v", remedy, err)
	}
	if _, err := svc.SetPlanDryRun(ctx, "ha-db", "free"); err == nil || !strings.Contains(err.Error(), remedy) {
		t.Errorf("SetPlanDryRun under HA => want %q, got %v", remedy, err)
	}

	// A database already running HA on an unsupported plan keeps it through an
	// unrelated edit and an idempotent re-enable: no silent conversion.
	if w := serveREST(svc, "PATCH", "/v1/postgres/ha-db", `{"name":"renamed-db"}`); w.Code != 200 {
		t.Errorf("rename under grandfathered HA => 200, got %d: %s", w.Code, w.Body.String())
	}
	if w := serveREST(svc, "PATCH", "/v1/postgres/ha-db", `{"enableHighAvailability":true}`); w.Code != 200 {
		t.Errorf("idempotent HA re-enable => 200, got %d: %s", w.Code, w.Body.String())
	}
	var cr appv1alpha1.Database
	if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "ha-db"}, &cr); err != nil {
		t.Fatal(err)
	}
	if cr.Spec.Plan != "basic-256mb" || !cr.Spec.HighAvailability {
		t.Fatalf("refused plan changes must leave plan/HA alone, got plan %q HA %v", cr.Spec.Plan, cr.Spec.HighAvailability)
	}

	// Disabling HA with a storage-compatible downgrade in one PATCH is allowed.
	if w := serveREST(svc, "PATCH", "/v1/postgres/ha-db", `{"plan":"free","enableHighAvailability":false}`); w.Code != 200 {
		t.Fatalf("downgrade + HA off => 200, got %d: %s", w.Code, w.Body.String())
	}
	if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "ha-db"}, &cr); err != nil {
		t.Fatal(err)
	}
	if cr.Spec.Plan != "free" || cr.Spec.HighAvailability {
		t.Errorf("downgrade + HA off => plan free HA false, got plan %q HA %v", cr.Spec.Plan, cr.Spec.HighAvailability)
	}
}

// TestHAPlanChangesOnEligiblePlans walks the w2/m171 journeys with real ≥1-CPU
// plans: upgrade basic-1gb → 1c-2g then enable HA; move between HA-eligible
// plans with HA on (including by Render alias); a downgrade below 1 CPU under
// HA is refused with POSTGRES_HA_PLAN_UNSUPPORTED and the remedy unless the same
// request disables HA — nothing is silently turned off.
func TestHAPlanChangesOnEligiblePlans(t *testing.T) {
	ctx := context.Background()
	svc, cl := newService()
	seedDatabaseSpec(t, cl, "grow-db", appv1alpha1.DatabaseSpec{Plan: "basic-1gb", StorageGB: 10}, false)
	get := func() appv1alpha1.Database {
		t.Helper()
		var cr appv1alpha1.Database
		if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "grow-db"}, &cr); err != nil {
			t.Fatal(err)
		}
		return cr
	}

	if w := serveREST(svc, "PATCH", "/v1/postgres/grow-db", `{"plan":"1c-2g"}`); w.Code != 200 {
		t.Fatalf("upgrade to 1c-2g => 200, got %d: %s", w.Code, w.Body.String())
	}
	if w := serveREST(svc, "PATCH", "/v1/postgres/grow-db", `{"enableHighAvailability":true}`); w.Code != 200 {
		t.Fatalf("enable HA on 1c-2g => 200, got %d: %s", w.Code, w.Body.String())
	}
	if _, err := svc.SetPlan(ctx, "grow-db", "2c-4g"); err != nil {
		t.Fatalf("SetPlan 2c-4g under HA: %v", err)
	}
	if cr := get(); cr.Spec.Plan != "basic-4gb" || !cr.Spec.HighAvailability {
		t.Fatalf("after alias upgrade: plan %q HA %v, want basic-4gb with HA", cr.Spec.Plan, cr.Spec.HighAvailability)
	}
	if w := serveREST(svc, "PATCH", "/v1/postgres/grow-db", `{"plan":"pro_4gb"}`); w.Code != 200 {
		t.Fatalf("HA-eligible downgrade to pro_4gb under HA => 200, got %d: %s", w.Code, w.Body.String())
	}

	w := serveREST(svc, "PATCH", "/v1/postgres/grow-db", `{"plan":"basic-1gb"}`)
	if w.Code != 400 || !strings.Contains(w.Body.String(), "POSTGRES_HA_PLAN_UNSUPPORTED") || !strings.Contains(w.Body.String(), "disable high availability first") {
		t.Errorf("downgrade below 1 CPU under HA => want 400 POSTGRES_HA_PLAN_UNSUPPORTED, got %d: %s", w.Code, w.Body.String())
	}
	if cr := get(); cr.Spec.Plan != "pro-4gb" || !cr.Spec.HighAvailability {
		t.Fatalf("refused downgrade changed spec: plan %q HA %v", cr.Spec.Plan, cr.Spec.HighAvailability)
	}
	if w := serveREST(svc, "PATCH", "/v1/postgres/grow-db", `{"plan":"basic-1gb","enableHighAvailability":false}`); w.Code != 200 {
		t.Fatalf("downgrade + HA off in one PATCH => 200, got %d: %s", w.Code, w.Body.String())
	}
	if cr := get(); cr.Spec.Plan != "basic-1gb" || cr.Spec.HighAvailability {
		t.Errorf("downgrade + HA off: plan %q HA %v, want basic-1gb without HA", cr.Spec.Plan, cr.Spec.HighAvailability)
	}
}

func TestHACreateWithReadReplicas(t *testing.T) {
	svc, cl := newService()
	w := serveREST(svc, "POST", "/v1/postgres",
		`{"name":"rep-db","version":"16","plan":"basic-1gb","diskSizeGB":10,"readReplicas":[{"name":"reader-1"},{"name":"reader-2"}]}`)
	if w.Code != 201 {
		t.Fatalf("create => 201, got %d: %s", w.Code, w.Body.String())
	}
	var view PostgresView
	_ = json.Unmarshal(w.Body.Bytes(), &view)
	var cr appv1alpha1.Database
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: view.ID}, &cr); err != nil {
		t.Fatalf("CR not created: %v", err)
	}
	if len(cr.Spec.ReadReplicas) != 2 {
		t.Fatalf("spec.readReplicas = %d, want 2", len(cr.Spec.ReadReplicas))
	}
	if cr.Spec.ReadReplicas[0].Name != "reader-1" || cr.Spec.ReadReplicas[1].Name != "reader-2" {
		t.Errorf("readReplica names = %v", cr.Spec.ReadReplicas)
	}
}

func TestReadReplicaView(t *testing.T) {
	// pgView lists the configured replicas (spec) with the hosts the operator
	// reports for them (status, w5/m138).
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "rr-db", Namespace: "default"},
		Spec: appv1alpha1.DatabaseSpec{Plan: "basic-1gb", Public: true, HighAvailability: true,
			ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "reader-1"}, {Name: "reader-2"}}},
		Status: appv1alpha1.DatabaseStatus{
			Phase:                   appv1alpha1.DBPhaseReady,
			HighAvailabilityEnabled: true,
			ReadReplicaStatuses: []appv1alpha1.DatabaseReadReplicaStatus{
				{Name: "reader-1", InternalHost: "rr-db-ro.default.svc", ExternalHost: "rr-db-ro-reader-1.db.bex.co"},
				{Name: "reader-2", InternalHost: "rr-db-ro.default.svc"},
			},
		},
	}

	v := pgView(db)

	if !v.HighAvailabilityEnabled {
		t.Error("highAvailabilityEnabled want true")
	}
	if len(v.ReadReplicas) != 2 {
		t.Fatalf("readReplicas = %d, want 2", len(v.ReadReplicas))
	}
	r0 := v.ReadReplicas[0]
	if r0.ID != "rr-db-ro-reader-1" {
		t.Errorf("replica[0] id = %q, want rr-db-ro-reader-1 (w5/066)", r0.ID)
	}
	if r0.Name != "reader-1" || r0.ConnectionInfo == nil {
		t.Errorf("replica[0] = %+v", r0)
	}
	if again := pgView(db); again.ReadReplicas[0].ID != r0.ID {
		t.Errorf("read replica id must be stable across reads: %q vs %q", again.ReadReplicas[0].ID, r0.ID)
	}
	if r0.ConnectionInfo.InternalHost != "rr-db-ro.default.svc" {
		t.Errorf("replica[0] internalHost = %q", r0.ConnectionInfo.InternalHost)
	}
	if r0.ConnectionInfo.ExternalHost != "rr-db-ro-reader-1.db.bex.co" {
		t.Errorf("replica[0] externalHost = %q", r0.ConnectionInfo.ExternalHost)
	}
	// Reader-2 has only internal host — external should be empty.
	r1 := v.ReadReplicas[1]
	if r1.Name != "reader-2" || r1.ConnectionInfo == nil {
		t.Errorf("replica[1] = %+v", r1)
	}
	if r1.ConnectionInfo.ExternalHost != "" {
		t.Errorf("replica[1] externalHost want empty, got %q", r1.ConnectionInfo.ExternalHost)
	}
}

func TestFailoverREST(t *testing.T) {
	svc, cl := newService()
	seedDatabaseSpec(t, cl, "fo-db", appv1alpha1.DatabaseSpec{Plan: "1c-2g", HighAvailability: true}, false)
	// Seed observed ready HA standby (w5/m1057 t003).
	var readyDB appv1alpha1.Database
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "fo-db"}, &readyDB); err != nil {
		t.Fatal(err)
	}
	readyDB.Status.HighAvailabilityEnabled = true
	if err := cl.Update(context.Background(), &readyDB); err != nil {
		t.Fatal(err)
	}

	// POST /failover => 202, no body — Render's documented contract.
	w := serveREST(svc, "POST", "/v1/postgres/fo-db/failover", "")
	if w.Code != 202 {
		t.Fatalf("failover => 202, got %d: %s", w.Code, w.Body.String())
	}
	if w.Body.Len() != 0 {
		t.Errorf("failover body want empty, got %q", w.Body.String())
	}

	// spec.failoverAt must be stamped (operator picks it up for the switchover).
	var cr appv1alpha1.Database
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "fo-db"}, &cr); err != nil {
		t.Fatalf("reading CR after failover: %v", err)
	}
	if cr.Spec.FailoverAt == "" {
		t.Error("spec.failoverAt want RFC3339Nano timestamp after failover, got empty")
	}
}

// TestFailoverRefusesStandbyNotReadyAndUpgradingAcrossSurfaces (w5/m1057 t003):
// Failover returns 409 Conflict across service, REST, GraphQL, and MCP when
// the HA standby is not ready yet (!Status.HighAvailabilityEnabled) or when a
// major-version upgrade is active (DBPhaseUpgrading) or pending observation
// (Spec.Version > Status.CurrentVersion), without stamping spec.failoverAt.
func TestFailoverRefusesStandbyNotReadyAndUpgradingAcrossSurfaces(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name     string
		id       string
		status   appv1alpha1.DatabaseStatus
		specVer  string
		wantCode string
	}{
		{
			name:     "HA standby not ready yet",
			id:       "dpg-ha-not-ready",
			specVer:  "16",
			status:   appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseReady, CurrentVersion: "16", HighAvailabilityEnabled: false},
			wantCode: "POSTGRES_HA_STANDBY_NOT_READY",
		},
		{
			name:     "active major upgrade",
			id:       "dpg-ha-upgrading",
			specVer:  "17",
			status:   appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseUpgrading, CurrentVersion: "16", HighAvailabilityEnabled: true},
			wantCode: "POSTGRES_UPGRADE_IN_PROGRESS",
		},
		{
			name:     "pre-observation pending major upgrade",
			id:       "dpg-ha-upg-pending",
			specVer:  "17",
			status:   appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseReady, CurrentVersion: "16", HighAvailabilityEnabled: true},
			wantCode: "POSTGRES_UPGRADE_IN_PROGRESS",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := &appv1alpha1.Database{
				ObjectMeta: metav1.ObjectMeta{Name: tc.id, Namespace: "default"},
				Spec:       appv1alpha1.DatabaseSpec{Name: tc.id, Plan: "1c-2g", Version: tc.specVer, HighAvailability: true},
				Status:     tc.status,
			}
			svc, cl := newService(db)

			// Service
			if err := svc.Failover(ctx, tc.id); !errors.Is(err, core.ErrConflict) || codedErrorCode(err) != tc.wantCode {
				t.Fatalf("Failover err = %v (code=%q), want 409 %s", err, codedErrorCode(err), tc.wantCode)
			}

			// REST
			rec := serveREST(svc, http.MethodPost, "/v1/postgres/"+tc.id+"/failover", "")
			if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), tc.wantCode) {
				t.Fatalf("REST failover => %d %s, want 409 %s", rec.Code, rec.Body.String(), tc.wantCode)
			}

			// GraphQL
			schema := newPostgresMutationSchema(t, svc)
			gqlRes := graphql.Do(graphql.Params{
				Schema:        schema,
				RequestString: `mutation { failoverDatabase(id: "` + tc.id + `") }`,
				Context:       ctx,
			})
			if len(gqlRes.Errors) != 1 || gqlRes.Errors[0].Extensions["code"] != tc.wantCode {
				t.Fatalf("GraphQL failoverDatabase errors = %+v, want single %s", gqlRes.Errors, tc.wantCode)
			}

			// MCP
			cs := newPostgresMCPClient(t, svc)
			mcpRes, err := cs.CallTool(ctx, &mcp.CallToolParams{
				Name:      "failover_postgres",
				Arguments: map[string]any{"postgresId": tc.id},
			})
			if err != nil || mcpRes == nil || !mcpRes.IsError || len(mcpRes.Content) == 0 {
				t.Fatalf("MCP failover_postgres = %+v err=%v, want error", mcpRes, err)
			}
			if text, ok := mcpRes.Content[0].(*mcp.TextContent); !ok || !strings.Contains(text.Text, tc.wantCode) {
				t.Fatalf("MCP failover_postgres text = %+v, want %s", mcpRes.Content, tc.wantCode)
			}

			// spec.failoverAt must stay empty.
			var after appv1alpha1.Database
			if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: tc.id}, &after); err != nil {
				t.Fatal(err)
			}
			if after.Spec.FailoverAt != "" {
				t.Fatalf("refused failover stamped spec.failoverAt = %q", after.Spec.FailoverAt)
			}
		})
	}
}

// TestBackToBackRestartAndFailoverProduceDistinctRFC3339NanoTimestamps (w5/m1057 t003):
// two Restart or Failover calls within the same second (or even on the same
// nanosecond) stamp strictly increasing RFC3339Nano values so the operator
// never drops the second trigger.
func TestBackToBackRestartAndFailoverProduceDistinctRFC3339NanoTimestamps(t *testing.T) {
	ctx := context.Background()
	t1 := time.Date(2026, 12, 13, 12, 0, 0, 125_000_000, time.UTC)
	t2 := time.Date(2026, 12, 13, 12, 0, 0, 750_000_000, time.UTC)

	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-subsec", Namespace: "default"},
		Spec:       appv1alpha1.DatabaseSpec{Name: "subsec", Plan: "1c-2g", Version: "16", HighAvailability: true},
		Status:     appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseReady, CurrentVersion: "16", HighAvailabilityEnabled: true},
	}
	svc, cl := newService(db)
	now := t1
	svc.Clock = func() time.Time { return now }

	// Failover at t1, then t2 (same second), then t2 again (exact same nanosecond).
	if err := svc.Failover(ctx, "dpg-subsec"); err != nil {
		t.Fatal(err)
	}
	firstFO := getDatabase(t, cl, "dpg-subsec").Spec.FailoverAt
	if firstFO != t1.Format(time.RFC3339Nano) {
		t.Fatalf("first FailoverAt = %q, want %q", firstFO, t1.Format(time.RFC3339Nano))
	}

	now = t2
	if err := svc.Failover(ctx, "dpg-subsec"); err != nil {
		t.Fatal(err)
	}
	secondFO := getDatabase(t, cl, "dpg-subsec").Spec.FailoverAt
	if secondFO != t2.Format(time.RFC3339Nano) || secondFO == firstFO {
		t.Fatalf("second FailoverAt = %q (first=%q), want distinct %q", secondFO, firstFO, t2.Format(time.RFC3339Nano))
	}

	// Same nanosecond: monotonic bump advances by 1ns.
	if err := svc.Failover(ctx, "dpg-subsec"); err != nil {
		t.Fatal(err)
	}
	thirdFO := getDatabase(t, cl, "dpg-subsec").Spec.FailoverAt
	if thirdFO != t2.Add(time.Nanosecond).Format(time.RFC3339Nano) || thirdFO == secondFO {
		t.Fatalf("third FailoverAt = %q (second=%q), want +1ns", thirdFO, secondFO)
	}

	// Restart at t1, then t2 (same second), then t2 again (same nanosecond).
	now = t1
	if _, err := svc.Restart(ctx, "dpg-subsec"); err != nil {
		t.Fatal(err)
	}
	firstRS := getDatabase(t, cl, "dpg-subsec").Spec.RestartedAt
	if firstRS != t1.Format(time.RFC3339Nano) {
		t.Fatalf("first RestartedAt = %q, want %q", firstRS, t1.Format(time.RFC3339Nano))
	}

	now = t2
	if _, err := svc.Restart(ctx, "dpg-subsec"); err != nil {
		t.Fatal(err)
	}
	secondRS := getDatabase(t, cl, "dpg-subsec").Spec.RestartedAt
	if secondRS != t2.Format(time.RFC3339Nano) || secondRS == firstRS {
		t.Fatalf("second RestartedAt = %q (first=%q), want distinct %q", secondRS, firstRS, t2.Format(time.RFC3339Nano))
	}

	if _, err := svc.Restart(ctx, "dpg-subsec"); err != nil {
		t.Fatal(err)
	}
	thirdRS := getDatabase(t, cl, "dpg-subsec").Spec.RestartedAt
	if thirdRS != t2.Add(time.Nanosecond).Format(time.RFC3339Nano) || thirdRS == secondRS {
		t.Fatalf("third RestartedAt = %q (second=%q), want +1ns", thirdRS, secondRS)
	}
}

func TestReadReplicaConnectionInfo(t *testing.T) {
	// PostgresConnectionInfo includes per-replica full connection strings when
	// ReadReplicaStatuses are present in the Database status.
	// Only a public database answers its replicas' external strings (w9/140).
	svc, cl := newService()
	seedDatabaseCA(t, cl, "rci-db")

	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "rci-db", Namespace: "default"},
		Spec: appv1alpha1.DatabaseSpec{
			Plan:   "basic-1gb",
			Public: true,
			ReadReplicas: []appv1alpha1.DatabaseReadReplica{
				{Name: "reader-a"},
				{Name: "reader-b"},
			},
		},
		Status: appv1alpha1.DatabaseStatus{
			Phase:      appv1alpha1.DBPhaseReady,
			SecretName: "rci-db-app", ExternalHost: "rci-db.db.bex.co",
			ReadReplicaStatuses: []appv1alpha1.DatabaseReadReplicaStatus{
				{Name: "reader-a", InternalHost: "rci-db-ro.default.svc", ExternalHost: "rci-db-ro-reader-a.db.bex.co"},
				{Name: "reader-b", InternalHost: "rci-db-ro.default.svc"},
			},
		},
	}
	if err := cl.Create(context.Background(), db); err != nil {
		t.Fatalf("create db: %v", err)
	}
	sec := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "rci-db-app", Namespace: "default"},
		Data: map[string][]byte{
			"username": []byte("rci_db_user"),
			"password": []byte("pw"),
			"dbname":   []byte("rci_db"),
			"uri":      []byte("postgresql://rci_db_user:pw@rci-db-rw.default:5432/rci_db"),
		},
	}
	if err := cl.Create(context.Background(), sec); err != nil {
		t.Fatalf("create secret: %v", err)
	}

	w := serveREST(svc, "GET", "/v1/postgres/rci-db/connection-info", "")
	if w.Code != 200 {
		t.Fatalf("connection-info => 200, got %d: %s", w.Code, w.Body.String())
	}
	var ci PostgresConnectionInfo
	_ = json.Unmarshal(w.Body.Bytes(), &ci)

	if len(ci.ReadReplicaConnectionStrings) != 2 {
		t.Fatalf("readReplicaConnectionStrings = %d, want 2", len(ci.ReadReplicaConnectionStrings))
	}
	ra := ci.ReadReplicaConnectionStrings[0]
	if ra.Name != "reader-a" {
		t.Errorf("replica[0] name = %q, want reader-a", ra.Name)
	}
	wantInternal := "postgresql://rci_db_user:pw@rci-db-ro.default.svc:5432/rci_db"
	if ra.InternalConnectionString != wantInternal {
		t.Errorf("replica[0] internal = %q, want %q", ra.InternalConnectionString, wantInternal)
	}
	wantExternal := "postgresql://rci_db_user:pw@rci-db-ro-reader-a.db.bex.co:5432/rci_db?sslmode=verify-full"
	if ra.ExternalConnectionString != wantExternal {
		t.Errorf("replica[0] external = %q, want %q", ra.ExternalConnectionString, wantExternal)
	}
	// reader-b has only internal host.
	rb := ci.ReadReplicaConnectionStrings[1]
	if rb.ExternalConnectionString != "" {
		t.Errorf("replica[1] external want empty, got %q", rb.ExternalConnectionString)
	}
}
