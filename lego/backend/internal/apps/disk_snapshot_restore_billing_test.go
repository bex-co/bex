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
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/snapshotticket"
)

// An invalid restore is a 400 on its own merits, never masked by the dunning
// refusal: authorization already ran, so the snapshot-key checks (a forged,
// expired or another disk's key) and the instanceId check answer before the
// billing gate, as an invalid custom domain does (#488). A valid restore
// still meets the gate. REST, GraphQL and MCP all call this verb, so the
// verb's order is every surface's order.
func TestInvalidDiskRestoreMeetsNoBillingGate(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)

	setup := func(t *testing.T) (*Service, *enforcingBillingGate, string, string) {
		t.Helper()
		svc, _, diskID := newSnapshotService(snapshotObject(1))
		svc.Base.Clock = func() time.Time { return now }
		pod := &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "web-7c9f8b7b4c-abcde",
				Namespace: "default",
				Labels:    map[string]string{core.PodLabelApp: "web"},
			},
			Status: corev1.PodStatus{Phase: corev1.PodRunning},
		}
		if err := svc.Client.Create(ctx, pod); err != nil {
			t.Fatalf("create pod: %v", err)
		}
		views, err := svc.ListDiskSnapshots(ctx, diskID)
		if err != nil || len(views) == 0 {
			t.Fatalf("ListDiskSnapshots: %v (%d)", err, len(views))
		}
		gate := &enforcingBillingGate{enforced: "tea-snap"}
		svc.Billing = gate
		return svc, gate, diskID, views[0].SnapshotKey
	}

	foreign, err := snapshotticket.Mint(snapshotSecret, "dsk-someone-else", "tea-other/app/x.tar.gz.age", time.Time{}, now)
	if err != nil {
		t.Fatalf("mint foreign key: %v", err)
	}
	forged, err := snapshotticket.Mint([]byte("not-our-secret"), "dsk-1", "tea-snap/web/x.tar.gz.age", time.Time{}, now)
	if err != nil {
		t.Fatalf("mint forged key: %v", err)
	}

	cases := []struct {
		name       string
		key        func(valid string) string
		instanceID string
	}{
		{"garbage key", func(string) string { return "nonsense" }, ""},
		{"forged key", func(string) string { return forged }, ""},
		{"another disk's key", func(string) string { return foreign }, ""},
		{"valid key, unknown instanceId", func(valid string) string { return valid }, "bogus-instance"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, gate, diskID, valid := setup(t)

			_, err := svc.RestoreDiskSnapshot(ctx, diskID, tc.key(valid), tc.instanceID)
			if err == nil || !errors.Is(err, core.ErrBadRequest) || errors.Is(err, core.ErrBillingEnforced) {
				t.Fatalf("RestoreDiskSnapshot (%s) under enforcement = %v, want the 400 validation refusal, never the billing refusal", tc.name, err)
			}
			if len(gate.calls) != 0 {
				t.Fatalf("invalid restore (%s) consulted the billing gate: %v", tc.name, gate.calls)
			}
		})
	}

	t.Run("a valid restore still meets the gate", func(t *testing.T) {
		svc, gate, diskID, valid := setup(t)

		_, err := svc.RestoreDiskSnapshot(ctx, diskID, valid, "")
		if !errors.Is(err, core.ErrBillingEnforced) {
			t.Fatalf("valid RestoreDiskSnapshot under enforcement = %v, want BILLING_ENFORCED", err)
		}
		if len(gate.calls) != 1 || gate.calls[0] != "tea-snap" {
			t.Fatalf("valid restore consulted the billing gate %v, want [tea-snap]", gate.calls)
		}
	})
}
