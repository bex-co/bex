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

package planfee

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

type fakeStore struct {
	live    bool
	due     []store.PlanFeeNotice
	plans   []string
	charged map[string]time.Time
	sent    map[string]time.Time
}

func (f *fakeStore) PlanFeeLive(time.Time) bool { return f.live }

func (f *fakeStore) ClaimPlanFeeNotices(_ context.Context, plans []string, _ time.Duration) ([]store.PlanFeeNotice, error) {
	f.plans = plans
	return f.due, nil
}

func (f *fakeStore) RecordPlanFeeNotice(_ context.Context, n store.PlanFeeNotice, sentAt, chargedFrom time.Time) error {
	f.sent[n.WorkspaceID], f.charged[n.WorkspaceID] = sentAt, chargedFrom
	return nil
}

type mail struct {
	workspaceID string
	from        time.Time
}

// fakeMailer reaches the workspaces in reaches and fails for those in fails.
type fakeMailer struct {
	reaches, fails []string
	mailed         []mail
}

func (f *fakeMailer) NotifyPlanFee(_ context.Context, n store.PlanFeeNotice, chargedFrom time.Time) (bool, error) {
	f.mailed = append(f.mailed, mail{n.WorkspaceID, chargedFrom})
	var err error
	if slices.Contains(f.fails, n.WorkspaceID) {
		err = errors.New("relay unavailable")
	}
	return slices.Contains(f.reaches, n.WorkspaceID), err
}

// w4/m689: a workspace gets a start date only when its notice reached someone,
// at least 30 days after it was sent and on the date the notice names.
func TestNoticesGiveAStartDateOnlyOnceSent(t *testing.T) {
	now := time.Date(2027, 1, 10, 23, 30, 0, 0, time.UTC)
	st := &fakeStore{live: true, charged: map[string]time.Time{}, sent: map[string]time.Time{}, due: []store.PlanFeeNotice{
		{WorkspaceID: "tea-pro", Plan: store.PlanPro}, {WorkspaceID: "tea-scale", Plan: store.PlanScale},
		{WorkspaceID: "tea-partly", Plan: store.PlanPro}, {WorkspaceID: "tea-down", Plan: store.PlanPro}, {WorkspaceID: "tea-nobody", Plan: store.PlanPro},
	}}
	mailer := &fakeMailer{reaches: []string{"tea-pro", "tea-scale", "tea-partly"}, fails: []string{"tea-partly", "tea-down"}}
	w := &Noticer{Store: st, Mailer: mailer, Now: func() time.Time { return now }}
	if err := w.SweepOnce(context.Background()); err == nil {
		t.Error("a sweep with a failed send and an unreachable workspace reported nothing")
	}
	from := time.Date(2027, 2, 11, 0, 0, 0, 0, time.UTC)
	want := []mail{{"tea-pro", from}, {"tea-scale", from}, {"tea-partly", from}, {"tea-down", from}, {"tea-nobody", from}}
	if !slices.Equal(mailer.mailed, want) {
		t.Errorf("mailed %v, want %v", mailer.mailed, want)
	}
	if !slices.Equal(st.plans, []string{store.PlanPro, store.PlanScale}) {
		t.Errorf("claimed notices of %v, want the plans with a fee", st.plans)
	}
	for _, id := range mailer.reaches {
		if !st.charged[id].Equal(from) || !st.sent[id].Equal(now) {
			t.Errorf("%s: sent %s, charged from %s; want %s, %s", id, st.sent[id], st.charged[id], now, from)
		}
	}
	if len(st.charged) != len(mailer.reaches) {
		t.Errorf("start dates = %v, want only the workspaces reached", st.charged)
	}
}

func TestNoNoticeBeforeTheFeesAreLive(t *testing.T) {
	mailer := &fakeMailer{}
	w := &Noticer{Store: &fakeStore{due: []store.PlanFeeNotice{{WorkspaceID: "tea-pro", Plan: store.PlanPro}}}, Mailer: mailer, Now: time.Now}
	if err := w.SweepOnce(context.Background()); err != nil || len(mailer.mailed) != 0 {
		t.Errorf("mailed %v (%v), want nothing", mailer.mailed, err)
	}
}

// The first charge is a day's start at least 30 days after the notice, at
// every time of day.
func TestFirstChargeIsThirtyDaysAway(t *testing.T) {
	for now := time.Date(2027, 1, 31, 0, 0, 0, 0, time.UTC); now.Day() == 31; now = now.Add(7 * time.Minute) {
		from := firstCharge(now)
		if notice := from.Sub(now); notice < 30*24*time.Hour+time.Hour-time.Second || notice > 32*24*time.Hour || !from.Equal(from.Truncate(24*time.Hour)) {
			t.Fatalf("a notice at %s charges from %s, %s later", now, from, notice)
		}
	}
}
