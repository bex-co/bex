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
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// w1/m805: a deploy an OAuth token opens records that it came through the API
// and the client's User-Agent, on every path that inserts a deploy row, and
// keeps both when a waiting row is promoted. A dashboard session, a deploy
// hook and a row no caller opened record neither.

const cliAgent = "render-cli/2.1.0 (darwin; arm64)"

// requestAs is a request ctx: the caller's identity and the agent it sent.
func requestAs(id core.Identity, userAgent string) context.Context {
	return core.WithRequestOrigin(core.WithIdentity(context.Background(), id), core.RequestOrigin{Transport: core.TransportREST, UserAgent: userAgent})
}

var (
	keyRequest      = requestAs(core.Identity{Subject: "key-client", ClientID: "key-client", Method: core.MethodOAuth2}, cliAgent)
	personalToken   = requestAs(core.Identity{Subject: "kratos-alice", ClientID: "cli", Method: core.MethodOAuth2, Human: true}, cliAgent)
	sessionRequest  = requestAs(core.Identity{Subject: "kratos-alice", Method: core.MethodSession}, "Mozilla/5.0 (Macintosh)")
	backgroundWrite = context.Background()
)

func originOf(t *testing.T, st *PGStore, appID, id string) (bool, string) {
	t.Helper()
	d, err := st.GetDeploy(context.Background(), appID, id)
	if err != nil {
		t.Fatal(err)
	}
	return d.TriggeredWithAPIKey, d.TriggerUserAgent
}

func wantOrigin(t *testing.T, st *PGStore, name string, d Deploy, withKey bool, agent string) {
	t.Helper()
	if d.TriggeredWithAPIKey != withKey || d.TriggerUserAgent != agent {
		t.Errorf("%s answered key=%v agent=%q, want key=%v agent=%q", name, d.TriggeredWithAPIKey, d.TriggerUserAgent, withKey, agent)
	}
	if gotKey, gotAgent := originOf(t, st, d.AppID, d.ID); gotKey != withKey || gotAgent != agent {
		t.Errorf("%s stored key=%v agent=%q, want key=%v agent=%q", name, gotKey, gotAgent, withKey, agent)
	}
}

// insertDeploy (CreateDeploy, CreateRestartDeploy) and CreateRollbackDeploy.
func TestPGDeployRecordsItsAPIOriginOnInsert(t *testing.T) {
	st := openLifecyclePG(t)
	row, first := deferredRestartApp(t, st)
	gen := first.Generation
	for _, tc := range []struct {
		name        string
		ctx         context.Context
		trigger     string
		triggeredBy string
		withKey     bool
		agent       string
	}{
		{"an API key's deploy", keyRequest, TriggerAPI, "kratos-alice", true, cliAgent},
		{"a personal token's deploy", personalToken, TriggerManual, "kratos-alice", true, cliAgent},
		{"a dashboard deploy", sessionRequest, TriggerManual, "kratos-alice", false, ""},
		// No caller opened these, whatever request carried them.
		{"a deploy hook", keyRequest, TriggerDeployHook, "", false, ""},
		{"a background write", backgroundWrite, TriggerAPI, "kratos-alice", false, ""},
	} {
		gen++
		d, err := st.CreateDeploy(tc.ctx, row.ID, tc.trigger, "", gen, CommitInfo{}, tc.triggeredBy)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		wantOrigin(t, st, "CreateDeploy: "+tc.name, d, tc.withKey, tc.agent)
	}
	gen++
	restart, err := st.CreateRestartDeploy(keyRequest, row.ID, "img:1", gen, CommitInfo{}, "kratos-alice")
	if err != nil {
		t.Fatal(err)
	}
	wantOrigin(t, st, "CreateRestartDeploy by a key", restart, true, cliAgent)

	for _, tc := range []struct {
		name    string
		ctx     context.Context
		withKey bool
		agent   string
	}{
		{"by a key", keyRequest, true, cliAgent},
		{"from the dashboard", sessionRequest, false, ""},
	} {
		gen++
		d, err := st.CreateRollbackDeploy(tc.ctx, row.ID, "img:1", "img:1", first.ID, gen, CommitInfo{}, "kratos-alice")
		if err != nil {
			t.Fatal(err)
		}
		wantOrigin(t, st, "CreateRollbackDeploy "+tc.name, d, tc.withKey, tc.agent)
	}
}

// A deferred deploy records its origin when it waits and keeps it when the
// worker, which has no request of its own, promotes it.
func TestPGDeferredDeployKeepsItsAPIOriginWhenPromoted(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	row, inFlight := deferredRestartApp(t, st)
	session, deferred, err := st.CreateDeferredDeploy(sessionRequest, Deploy{AppID: row.ID, Trigger: TriggerRollback, Image: "img:0", RollbackOf: inFlight.ID, TriggeredBy: "kratos-alice"}, DeferredRequest{})
	if err != nil || !deferred {
		t.Fatalf("deferred=%v err=%v, want a waiting deploy", deferred, err)
	}
	wantOrigin(t, st, "a dashboard rollback waiting", session, false, "")
	waiting, deferred, err := st.CreateDeferredDeploy(keyRequest, Deploy{AppID: row.ID, Trigger: TriggerRestart, TriggeredBy: "kratos-alice"}, DeferredRequest{})
	if err != nil || !deferred {
		t.Fatalf("deferred=%v err=%v, want a waiting deploy", deferred, err)
	}
	wantOrigin(t, st, "a key's restart waiting", waiting, true, cliAgent)

	if _, err := st.TransitionDeploy(ctx, inFlight.ID, DeployLive, RanImage{}, "", "", "", nil); err != nil {
		t.Fatal(err)
	}
	promoted, err := st.CreateRestartDeploy(WithDeferredDeploy(backgroundWrite, waiting.ID), row.ID, "img:1", inFlight.Generation+1, CommitInfo{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if promoted.ID != waiting.ID {
		t.Fatalf("promoted %s, want %s", promoted.ID, waiting.ID)
	}
	wantOrigin(t, st, "a key's restart once promoted", promoted, true, cliAgent)
}

// A build source's linked deploy records its origin when its build is
// triggered, and keeps it when the build's success promotes it.
func TestPGAwaitingBuildDeployKeepsItsAPIOriginWhenPromoted(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	row, first := deferredRestartApp(t, st)
	if _, err := st.TransitionDeploy(ctx, first.ID, DeployLive, RanImage{}, "", "", "", nil); err != nil {
		t.Fatal(err)
	}
	const build = "bld-0000000000000000000c"
	planned, err := st.CreateAwaitingBuildDeploy(keyRequest, row.ID, TriggerAPI, build, CommitInfo{}, "kratos-alice")
	if err != nil {
		t.Fatal(err)
	}
	wantOrigin(t, st, "a key's linked deploy waiting on its build", planned, true, cliAgent)
	promoted, err := st.CreateDeploy(WithAwaitingBuildDeploy(backgroundWrite, planned.ID), row.ID, TriggerAPI, "img:2", first.Generation+1, CommitInfo{BuildID: build}, "")
	if err != nil {
		t.Fatalf("promote: %v", err)
	}
	if promoted.ID != planned.ID {
		t.Fatalf("promoted %s, want %s", promoted.ID, planned.ID)
	}
	wantOrigin(t, st, "a key's linked deploy once built", promoted, true, cliAgent)

	dashboard, err := st.CreateAwaitingBuildDeploy(sessionRequest, row.ID, TriggerAPI, "bld-0000000000000000000d", CommitInfo{}, "kratos-alice")
	if err != nil {
		t.Fatal(err)
	}
	wantOrigin(t, st, "a dashboard linked deploy", dashboard, false, "")
}

// The agent is stored as an audit row stores one: control characters gone,
// an invalid byte replaced, and cut to MaxAuditUserAgentBytes.
func TestPGDeployBoundsTheRecordedUserAgent(t *testing.T) {
	st := openLifecyclePG(t)
	row, first := deferredRestartApp(t, st)
	sent := "evil\x00\r\ncli/1 \xff" + strings.Repeat("x", 600)
	ctx := requestAs(core.Identity{Subject: "key-client", ClientID: "key-client", Method: core.MethodOAuth2}, sent)
	d, err := st.CreateDeploy(ctx, row.ID, TriggerAPI, "", first.Generation+1, CommitInfo{}, "kratos-alice")
	if err != nil {
		t.Fatal(err)
	}
	want := core.AuditUserAgent(sent)
	if !strings.HasPrefix(want, "evilcli/1 �x") || len(want) != core.MaxAuditUserAgentBytes {
		t.Fatalf("AuditUserAgent = %q (%d bytes), not the bounded form this test expects", want[:20], len(want))
	}
	wantOrigin(t, st, "a deploy with a long, dirty agent", d, true, want)
}

// w1/260: the service events that carry a deploy's trigger (its started phase,
// Build Started and Pipeline Minutes Exhausted) say it came through the API
// and from which client, in the list and by id. The ended phase and the other
// facts, which carry no trigger, say neither.
func TestPGServiceEventsCarryTheDeploysAPIOrigin(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	row, first := deferredRestartApp(t, st)
	byKey, err := st.CreateDeploy(keyRequest, row.ID, TriggerAPI, "img:1", first.Generation+1, CommitInfo{}, "kratos-alice")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.TransitionDeploy(ctx, byKey.ID, DeployLive, RanImage{}, "", "", "", nil); err != nil {
		t.Fatal(err)
	}
	fromDashboard, err := st.CreateDeploy(sessionRequest, row.ID, TriggerManual, "img:2", first.Generation+2, CommitInfo{}, "kratos-alice")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	facts := []ServiceEventFactType{EventFactBuildStarted, EventFactPipelineMinutesExhausted, EventFactBuildEnded}
	var inserted []ServiceEventFact
	for i, fact := range facts {
		f := ServiceEventFact{SourceKey: string(fact) + ":" + byKey.ID, AppID: row.ID, Type: fact,
			At: now.Add(time.Duration(i) * time.Millisecond), DeployID: byKey.ID}
		if fact == EventFactBuildEnded {
			f.Status = EventStatusFailed
		}
		inserted = append(inserted, f)
	}
	if err := st.InsertServiceEventFacts(ctx, inserted); err != nil {
		t.Fatal(err)
	}
	rows, err := st.ListServiceEvents(ctx, row.ID, row.TenantID, ServiceEventFilter{
		Phases:    []string{EventPhaseStarted, EventPhaseEnded},
		FactTypes: []string{string(facts[0]), string(facts[1]), string(facts[2])},
		Since:     now.Add(-time.Hour), Limit: 100,
	})
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, r := range rows {
		var what string
		withKey := false
		switch {
		case r.Source == EventSourceFact:
			what = r.FactType
			withKey = ServiceEventFactType(r.FactType) != EventFactBuildEnded
		case r.DeployID == byKey.ID:
			what = "key " + r.Phase
			withKey = r.Phase == EventPhaseStarted
		case r.DeployID == fromDashboard.ID:
			what = "dashboard " + r.Phase
		default:
			continue
		}
		seen[what] = true
		agent := ""
		if withKey {
			agent = cliAgent
		}
		byID, err := st.GetServiceEvent(ctx, row.TenantID, ids.Derive(ids.Event, r.Key))
		if err != nil {
			t.Fatalf("%s by id: %v", what, err)
		}
		for surface, got := range map[string]ServiceEventRow{"listed": r, "by id": byID.Event} {
			if got.TriggeredWithAPIKey != withKey || got.TriggerUserAgent != agent {
				t.Errorf("%s %s = key %v agent %q, want key %v agent %q", what, surface, got.TriggeredWithAPIKey, got.TriggerUserAgent, withKey, agent)
			}
		}
	}
	for _, what := range []string{"key started", "key ended", "dashboard started",
		string(EventFactBuildStarted), string(EventFactPipelineMinutesExhausted), string(EventFactBuildEnded)} {
		if !seen[what] {
			t.Errorf("no %s row in the feed", what)
		}
	}
}

func TestPGServiceEventsNameTheSettingThatOpenedTheDeploy(t *testing.T) {
	ctx := t.Context()
	st := openLifecyclePG(t)
	app, first := deferredRestartApp(t, st)
	bySetting, err := st.CreateDeploy(WithDeployUpdatedProperty(ctx, "Plan"), app.ID, TriggerSettingsChange,
		"img:1", first.Generation+1, CommitInfo{}, "kratos-alice")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.TransitionDeploy(ctx, bySetting.ID, DeployLive, RanImage{}, "", "", "", nil); err != nil {
		t.Fatal(err)
	}
	byEnvironment, err := st.CreateDeploy(WithDeployUpdatedProperty(ctx, "Plan"), app.ID, TriggerConfigChange,
		"img:2", first.Generation+2, CommitInfo{}, "kratos-alice")
	if err != nil {
		t.Fatal(err)
	}
	rows, err := st.ListServiceEvents(ctx, app.ID, app.TenantID, ServiceEventFilter{
		Phases: []string{EventPhaseStarted, EventPhaseEnded}, Since: time.Now().Add(-time.Hour), Limit: 100,
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		bySetting.ID + ":" + EventPhaseStarted:     "Plan",
		bySetting.ID + ":" + EventPhaseEnded:       "",
		byEnvironment.ID + ":" + EventPhaseStarted: "",
	}
	seen := map[string]bool{}
	for _, row := range rows {
		key := row.DeployID + ":" + row.Phase
		expected, ok := want[key]
		if !ok {
			continue
		}
		seen[key] = true
		byID, err := st.GetServiceEvent(ctx, app.TenantID, ids.Derive(ids.Event, row.Key))
		if err != nil {
			t.Fatal(err)
		}
		if row.UpdatedProperty != expected || byID.Event.UpdatedProperty != expected {
			t.Errorf("%s property = %q listed, %q by ID, want %q", key, row.UpdatedProperty, byID.Event.UpdatedProperty, expected)
		}
	}
	if len(seen) != len(want) {
		t.Errorf("found %d expected events, want %d", len(seen), len(want))
	}
}
