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
	"errors"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// The disk action rows name the plan and billing preconditions their verbs
// enforce, in the verbs' own order: validateDisk refuses a free saved tier
// (or a paid plan saved over a free release) before AddDisk's payment gate,
// a rename through UpdateDisk, a valid restore and DeleteDisk's rolling
// detach meet the dunning gate (a suspended service's detach is exempt, as
// the rollout gate exempts it), and a refused verb writes nothing — no disk
// row deleted, no spec detached. Each cell invokes the real verb beside the
// projection row it must agree with.
func TestActionCapabilities_DiskRowsNameTheirBillingGates(t *testing.T) {
	ctx := ctxAs("user-a")

	newSvc := func(t *testing.T, specTier, servedTier string) (*Service, *recordingStore) {
		t.Helper()
		app := diskEligibleApp("web")
		app.Spec.Tier = specTier
		app.Status.ServedTier = servedTier
		svc, _, st := newDiskService(app)
		svc.Workspace = fakeWorkspace{"user-a": "tea-disks"}
		svc.Authz = allowAllRelations{}
		svc.DiskSnapshots = &fakeSnapshotLister{objects: []DiskSnapshotObject{{
			Key:       "tea-disks/web/2026-08-01T02:00:00Z.tar.gz.age",
			CreatedAt: time.Date(2026, 8, 1, 2, 0, 0, 0, time.UTC),
		}}}
		svc.SnapshotSecret = snapshotSecret
		return svc, st
	}
	acts := func(t *testing.T, svc *Service) []core.ActionDecision {
		t.Helper()
		got, err := svc.ActionCapabilities(ctx, "web")
		if err != nil {
			t.Fatalf("ActionCapabilities: %v", err)
		}
		return got
	}

	for _, tc := range []struct {
		name       string
		specTier   string
		servedTier string
	}{
		{"free saved and running", "free", ""},
		{"paid saved over a free release", "starter", "free"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newSvc(t, tc.specTier, tc.servedTier)
			add := actionByID(t, acts(t, svc), core.ActionAddDisk)
			if add.Outcome != core.DecisionAllowed || add.Precondition != core.PrecondPaidPlanRequired {
				t.Fatalf("add_disk = %+v, want allowed/%s", add, core.PrecondPaidPlanRequired)
			}
			if _, err := svc.AddDisk(ctx, "web", "data", "/var/data", 10); !errors.Is(err, core.ErrBadRequest) {
				t.Fatalf("AddDisk = %v, want the paid-plan refusal (400)", err)
			}
		})
	}

	t.Run("under enforcement every disk row names billing_blocked and a refusal writes nothing", func(t *testing.T) {
		svc, st := newSvc(t, "starter", "")
		view, err := svc.AddDisk(ctx, "web", "data", "/var/data", 10)
		if err != nil {
			t.Fatalf("seed AddDisk: %v", err)
		}
		keys, err := svc.ListDiskSnapshots(ctx, view.ID)
		if err != nil || len(keys) == 0 {
			t.Fatalf("ListDiskSnapshots: %v (%d views)", err, len(keys))
		}
		svc.Billing = &enforcingBillingGate{enforced: "tea-disks"}

		got := acts(t, svc)
		for _, action := range []string{core.ActionAddDisk, core.ActionUpdateDisk, core.ActionRestoreDiskSnapshot, core.ActionDeleteDisk} {
			row := actionByID(t, got, action)
			if row.Outcome != core.DecisionAllowed || row.Precondition != core.PrecondBillingBlocked {
				t.Errorf("%s = %+v, want allowed/%s", action, row, core.PrecondBillingBlocked)
			}
		}

		// The real verbs behind each row, on this same enforced service.
		if _, err := svc.UpdateDisk(ctx, view.ID, ptrTo("renamed"), nil, nil); !errors.Is(err, core.ErrBillingEnforced) {
			t.Errorf("UpdateDisk rename under enforcement = %v, want BILLING_ENFORCED", err)
		}
		if _, err := svc.RestoreDiskSnapshot(ctx, view.ID, keys[0].SnapshotKey, ""); !errors.Is(err, core.ErrBillingEnforced) {
			t.Errorf("RestoreDiskSnapshot under enforcement = %v, want BILLING_ENFORCED", err)
		}
		if err := svc.DeleteDisk(ctx, view.ID); !errors.Is(err, core.ErrBillingEnforced) {
			t.Fatalf("DeleteDisk under enforcement = %v, want BILLING_ENFORCED", err)
		}
		if row, ok := st.disks[view.ID]; !ok || row.DeletedAt != nil {
			t.Fatalf("refused DeleteDisk deleted the disk row: %+v", st.disks[view.ID])
		}
		if got := getApp(t, svc.Client, "web"); got.Spec.Disk == nil {
			t.Fatalf("refused DeleteDisk detached the spec disk")
		}

		// Past enforcement the same delete sheds the volume.
		svc.Billing = nil
		if err := svc.DeleteDisk(ctx, view.ID); err != nil {
			t.Fatalf("DeleteDisk with no gate = %v, want the volume shed", err)
		}
	})

	t.Run("a suspended service's detach is exempt from the gate its row would name", func(t *testing.T) {
		svc, _ := newSvc(t, "starter", "")
		view, err := svc.AddDisk(ctx, "web", "data", "/var/data", 10)
		if err != nil {
			t.Fatalf("seed AddDisk: %v", err)
		}
		svc.Billing = &enforcingBillingGate{enforced: "tea-disks"}
		a := getApp(t, svc.Client, "web")
		a.Spec.Suspended = true
		if err := svc.Client.Update(ctx, a); err != nil {
			t.Fatalf("suspend fixture: %v", err)
		}
		row := actionByID(t, acts(t, svc), core.ActionDeleteDisk)
		if row.Outcome != core.DecisionAllowed || row.Precondition != "" {
			t.Fatalf("suspended delete_disk = %+v, want allowed with no precondition (the rollout gate exempts it)", row)
		}
		if err := svc.DeleteDisk(ctx, view.ID); err != nil {
			t.Fatalf("suspended DeleteDisk under enforcement = %v, want the volume shed", err)
		}
	})

	t.Run("a valid add under enforcement meets the gate its row names", func(t *testing.T) {
		svc, _ := newSvc(t, "starter", "")
		svc.Billing = &enforcingBillingGate{enforced: "tea-disks"}
		row := actionByID(t, acts(t, svc), core.ActionAddDisk)
		if row.Precondition != core.PrecondBillingBlocked {
			t.Fatalf("add_disk = %+v, want %s", row, core.PrecondBillingBlocked)
		}
		if _, err := svc.AddDisk(ctx, "web", "data", "/var/data", 10); !errors.Is(err, core.ErrBillingEnforced) {
			t.Fatalf("AddDisk under enforcement = %v, want BILLING_ENFORCED", err)
		}
	})

	t.Run("with no gate wired every disk row stays ready", func(t *testing.T) {
		svc, _ := newSvc(t, "starter", "")
		for _, row := range acts(t, svc) {
			switch row.Action {
			case core.ActionAddDisk, core.ActionUpdateDisk, core.ActionDeleteDisk, core.ActionRestoreDiskSnapshot:
				if row.Outcome != core.DecisionAllowed || row.Precondition != "" {
					t.Errorf("%s = %+v, want allowed with no precondition", row.Action, row)
				}
			}
		}
	})
}

func ptrTo(s string) *string { return &s }
