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

package apps

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// w5/m777: render.com/docs/free § Service-initiated traffic threshold. A Free
// web service suspended for its traffic to the public internet reports the
// billing suspender, is not resumed by hand or by time while it runs Free,
// and comes back once it runs any paid plan.

const highEgressAt = "2026-12-05T10:00:00Z"

// highEgressApp is a store-managed Free web service the high-egress sweeper
// suspended, with extra holds beside its own.
func highEgressApp(name string, extra map[string]string) *appv1alpha1.App {
	annotations := map[string]string{core.AnnotHighEgressSuspended: highEgressAt}
	for k, v := range extra {
		annotations[k] = v
	}
	a := heldApp(name, annotations)
	a.Spec.Tier = "free"
	return a
}

func TestHighEgressSuspensionLiftsOnlyOnAPaidPlan(t *testing.T) {
	ctx := context.Background()
	svc, cl := newService(nil, highEgressApp("chatty", nil))
	// A month later, with nothing sent since, it is still held.
	svc.Clock = func() time.Time { return time.Date(2027, 1, 20, 0, 0, 0, 0, time.UTC) }

	v, err := svc.Get(ctx, "chatty")
	if err != nil || !v.Suspended || v.BillingSuspension != BillingSuspensionHighEgress || !slices.Equal(v.Suspenders(), []string{"billing"}) {
		t.Fatalf("view = %+v err=%v, want suspended by billing for free_tier_high_egress", v, err)
	}
	_, err = svc.Resume(ctx, "chatty")
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != HighEgressErrorCode || !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("manual resume = %v, want 400 %s", err, HighEgressErrorCode)
	}
	const want = `this Free web service has been suspended due to a high volume of service-initiated traffic to the public internet; upgrade "chatty" to a paid plan to resume it`
	if coded.Error() != want || coded.Params["suspendedAt"] != highEgressAt {
		t.Errorf("refusal = %q %v, want %q with the suspension time", coded.Error(), coded.Params, want)
	}
	if a := getApp(t, cl, "chatty"); !a.Spec.Suspended || a.Annotations[core.AnnotHighEgressSuspended] != highEgressAt {
		t.Fatal("the refused resume changed the suspension")
	}

	if _, err := svc.SetPlan(ctx, "chatty", "starter"); err != nil {
		t.Fatalf("upgrade: %v", err)
	}
	if a := getApp(t, cl, "chatty"); a.Spec.Suspended || a.Annotations[core.AnnotHighEgressSuspended] != "" {
		t.Fatalf("an upgraded service must run at once: %v / %v", a.Spec.Suspended, a.Annotations)
	}
}

// A paid plan saved through Update Service waits for its deploy (w6/m609):
// the service stays suspended, the refusal names that deploy, and the deploy
// is the one that lifts the hold. With spent Free hours beside it, the deploy
// lifts both: each is a Free plan's hold.
func TestASavedUpgradeWaitsForItsDeploy(t *testing.T) {
	ctx := context.Background()
	month := FreeHoursMonth(time.Now())
	a := highEgressApp("chatty", map[string]string{core.AnnotFreeHoursSuspended: month})
	a.Status.ServedTier = "free"
	svc, cl := newService(nil, a)
	plan := "starter"
	if _, err := svc.ApplyServicePatch(ctx, "chatty", ServicePatch{Plan: &plan}); err != nil {
		t.Fatalf("saved upgrade: %v", err)
	}
	stored := getApp(t, cl, "chatty")
	if stored.Spec.Tier != "starter" || !stored.Spec.Suspended || stored.Annotations[core.AnnotHighEgressSuspended] == "" {
		t.Fatalf("tier %q suspended %v %v, want starter saved and the hold kept", stored.Spec.Tier, stored.Spec.Suspended, stored.Annotations)
	}
	if !core.DeployLiftsFreePlanSuspension(stored) {
		t.Fatal("the deploy that applies the saved plan must lift both Free plan holds")
	}
	stored.LiftSuspension(core.FreePlanHolds()...)
	if stored.Spec.Suspended || stored.Annotations[core.AnnotFreeHoursSuspended] != "" || stored.Annotations[core.AnnotHighEgressSuspended] != "" {
		t.Fatalf("the deploy's lift left %v / %v", stored.Spec.Suspended, stored.Annotations)
	}

	only := highEgressApp("solo", nil)
	only.Status.ServedTier = "free"
	only.Spec.Tier = "starter"
	svc, _ = newService(nil, only)
	if _, err := svc.Resume(ctx, "solo"); err == nil || !strings.Contains(err.Error(), `deploy "solo" to apply its saved starter plan and resume it`) {
		t.Fatalf("manual resume = %v, want the refusal naming the deploy", err)
	}
}

// REST resumes only a user's suspension (w5/m776): high egress alone answers
// 400, and with a user's hold beside it the call is accepted and the service
// stays suspended by billing.
func TestRESTResumeLeavesTheHighEgressHold(t *testing.T) {
	user := time.Now().UTC().Format(time.RFC3339)
	svc, cl := newService(&recordingStore{},
		highEgressApp("chatty", nil),
		highEgressApp("paused", map[string]string{core.AnnotUserSuspended: user}),
	)
	if got := post(t, svc, "/v1/services/chatty/resume"); got.Code != http.StatusBadRequest || !strings.Contains(got.Body.String(), ResumeErrorNotUserSuspended) {
		t.Fatalf("resume high egress alone = %d %s, want 400 %s", got.Code, got.Body, ResumeErrorNotUserSuspended)
	}
	if got := post(t, svc, "/v1/services/paused/resume"); got.Code != http.StatusAccepted {
		t.Fatalf("resume user + high egress = %d %s, want 202", got.Code, got.Body)
	}
	if got := suspendersOf(t, svc, "paused"); !slices.Equal(got, []string{"billing"}) {
		t.Fatalf("after the resume suspenders = %v, want [billing]", got)
	}
	if a := getApp(t, cl, "paused"); !a.Spec.Suspended || a.Annotations[core.AnnotHighEgressSuspended] != highEgressAt {
		t.Fatalf("the resume lifted the high-egress hold: %v / %v", a.Spec.Suspended, a.Annotations)
	}
}

// The MCP explanation names the cause and the only way back.
func TestMCPExplainsTheHighEgressHold(t *testing.T) {
	got := explainSuspender(AppView{BillingSuspension: BillingSuspensionHighEgress}, core.SuspenderBilling)
	for _, want := range []string{"high volume of service-initiated traffic", "paid compute plan"} {
		if !strings.Contains(got, want) {
			t.Errorf("explanation %q lacks %q", got, want)
		}
	}
}
