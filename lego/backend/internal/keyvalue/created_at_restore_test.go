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

package keyvalue

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/id/idtest"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w8-routine/467: an etcd restore re-applies every KeyValue with a fresh
// creationTimestamp. A Key Value reads the creation its red- id records, on
// the view and the time-window filters, and its last update is not the
// restore; a store created today still reads its own second.
func TestRestoredKeyValueReadsItsIDsCreationTime(t *testing.T) {
	restoredID := idtest.At(ids.KeyValue, time.Date(2026, 11, 10, 10, 33, 12, 0, time.UTC))
	today := time.Date(2026, 12, 21, 9, 0, 5, 0, time.UTC)
	freshID := idtest.At(ids.KeyValue, today)
	kv := func(id, name string, created time.Time, annotations map[string]string) *appv1alpha1.KeyValue {
		return &appv1alpha1.KeyValue{
			ObjectMeta: metav1.ObjectMeta{Name: id, Namespace: "default", CreationTimestamp: metav1.NewTime(created), Annotations: annotations},
			Spec:       appv1alpha1.KeyValueSpec{Name: name, Plan: "free"},
		}
	}
	svc, _ := newService(
		kv(restoredID, "qa-kv", time.Date(2026, 12, 18, 9, 24, 10, 0, time.UTC),
			map[string]string{resourcemeta.UpdatedAtAnnotation: "2026-11-12T08:00:00Z"}),
		kv(freshID, "fresh-kv", today, map[string]string{resourcemeta.UpdatedAtAnnotation: "2026-12-21T09:00:05Z"}),
	)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	type times struct{ CreatedAt, UpdatedAt string }
	list := func(query string) map[string]times {
		t.Helper()
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", "/v1/key-value"+query, nil))
		var page []struct {
			KeyValue struct{ Name, CreatedAt, UpdatedAt string } `json:"keyValue"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &page); rec.Code != http.StatusOK || err != nil {
			t.Fatalf("GET /v1/key-value%s = %d %s (%v)", query, rec.Code, rec.Body.String(), err)
		}
		out := map[string]times{}
		for _, p := range page {
			out[p.KeyValue.Name] = times{p.KeyValue.CreatedAt, p.KeyValue.UpdatedAt}
		}
		return out
	}
	got := list("")
	if want := (times{"2026-11-10T10:33:12Z", "2026-11-12T08:00:00Z"}); got["qa-kv"] != want {
		t.Errorf("restored Key Value = %+v, want %+v: its id's creation and its own last update", got["qa-kv"], want)
	}
	if got["fresh-kv"].CreatedAt != "2026-12-21T09:00:05Z" {
		t.Errorf("fresh Key Value createdAt = %q, want its own 2026-12-21T09:00:05Z", got["fresh-kv"].CreatedAt)
	}
	for query, want := range map[string][]string{
		"?createdBefore=2026-12-01T00:00:00Z": {"qa-kv"},
		"?createdAfter=2026-12-15T00:00:00Z":  {"fresh-kv"},
		"?updatedBefore=2026-12-01T00:00:00Z": {"qa-kv"},
	} {
		if got := slices.Sorted(maps.Keys(list(query))); !slices.Equal(got, want) {
			t.Errorf("%s = %v, want %v", query, got, want)
		}
	}
}

// The free-slot race fallback orders by creation too (core.ResolveFreeSlotRace
// decides which free store deletes itself), so a restored store's slot view
// reads its id's creation, not the restore's: a rival created after it —
// its CR timestamp earlier than the restore's — still yields to it.
func TestRestoredKeyValueFreeSlotReadsItsIDsCreationTime(t *testing.T) {
	minted := time.Date(2026, 11, 10, 10, 33, 12, 0, time.UTC)
	holderID := idtest.At(ids.KeyValue, minted)
	rivalAt := time.Date(2026, 12, 18, 8, 0, 0, 0, time.UTC)
	rivalID := idtest.At(ids.KeyValue, rivalAt)
	kv := func(id, name string, created time.Time) appv1alpha1.KeyValue {
		return appv1alpha1.KeyValue{
			ObjectMeta: metav1.ObjectMeta{
				Name: id, Namespace: "default", CreationTimestamp: metav1.NewTime(created),
				Labels: map[string]string{core.LabelTenant: "tea-kv"},
			},
			Spec: appv1alpha1.KeyValueSpec{Name: name, Plan: "free"},
		}
	}
	slots := FreeSlots([]appv1alpha1.KeyValue{
		kv(rivalID, "rival-kv", rivalAt),
		kv(holderID, "qa-kv", time.Date(2026, 12, 18, 9, 24, 10, 0, time.UTC)),
	}, "tea-kv")
	if len(slots) != 2 {
		t.Fatalf("FreeSlots = %v, want both stores", slots)
	}
	for _, slot := range slots {
		if slot.Name == holderID && !slot.CreatedAt.Equal(minted) {
			t.Errorf("restored holder's slot CreatedAt = %s, want its id's %s", slot.CreatedAt, minted)
		}
	}
	keeper, mineKeeps := core.ResolveFreeSlotRace(slots, rivalID)
	if mineKeeps || keeper.Name != holderID {
		t.Errorf("rival race = keeper %q keeps %v, want keeper %q keeps false: the later create yields to the restored holder", keeper.Name, mineKeeps, holderID)
	}
}
