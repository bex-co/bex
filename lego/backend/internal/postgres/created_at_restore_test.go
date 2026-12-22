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
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/id/idtest"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w8-routine/467: an etcd restore re-applies every Database with a fresh
// creationTimestamp.

func mintedDatabaseID(at time.Time) string { return idtest.At(ids.Postgres, at) }

// A Postgres and its original credential read the creation the dpg- id
// records, on the view and the time-window filters; one created today still
// reads its own second.
func TestRestoredPostgresReadsItsIDsCreationTime(t *testing.T) {
	today := time.Date(2026, 12, 21, 9, 0, 5, 0, time.UTC)
	restored := freeDatabase(mintedDatabaseID(time.Date(2026, 11, 3, 8, 56, 37, 0, time.UTC)), "basic-256mb", time.Date(2026, 12, 18, 9, 24, 10, 0, time.UTC))
	restored.Spec.Name = "orders"
	fresh := freeDatabase(mintedDatabaseID(today), "basic-256mb", today)
	fresh.Spec.Name = "fresh"
	svc, _ := newService(restored, fresh)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	list := func(query string) map[string]string {
		t.Helper()
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", "/v1/postgres"+query, nil))
		var page []struct {
			Postgres struct{ Name, CreatedAt string } `json:"postgres"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &page); rec.Code != http.StatusOK || err != nil {
			t.Fatalf("GET /v1/postgres%s = %d %s (%v)", query, rec.Code, rec.Body.String(), err)
		}
		out := map[string]string{}
		for _, p := range page {
			out[p.Postgres.Name] = p.Postgres.CreatedAt
		}
		return out
	}
	if got := list(""); got["orders"] != "2026-11-03T08:56:37Z" || got["fresh"] != "2026-12-21T09:00:05Z" {
		t.Errorf("createdAt = %v, want orders at its id's 2026-11-03T08:56:37Z and fresh at its own 2026-12-21T09:00:05Z", got)
	}
	for query, want := range map[string][]string{
		"?createdBefore=2026-12-01T00:00:00Z": {"orders"},
		"?createdAfter=2026-12-15T00:00:00Z":  {"fresh"},
	} {
		if got := slices.Sorted(maps.Keys(list(query))); !slices.Equal(got, want) {
			t.Errorf("%s = %v, want %v", query, got, want)
		}
	}

	creds := svc.credentialViews(context.Background(), restored)
	if len(creds) != 1 || creds[0].CreatedAt != "2026-11-03T08:56:37Z" {
		t.Errorf("original credential = %+v, want createdAt 2026-11-03T08:56:37Z", creds)
	}
}

// A free database the 2026-12-18 rebuild re-created keeps the expiry it read
// after the rebuild, not its id's creation + 30 days, which the sweeper would
// have collapsed into an unwarned delete. The sweeper records that start, so
// a later restore keeps it too.
func TestRebuiltFreeDatabaseKeepsTheExpiryItShows(t *testing.T) {
	rebuilt := time.Date(2026, 12, 18, 9, 24, 10, 0, time.UTC)
	shown := time.Date(2027, 1, 17, 9, 24, 10, 0, time.UTC)
	d := freeDatabase(mintedDatabaseID(time.Date(2026, 11, 3, 8, 56, 37, 0, time.UTC)), "free", rebuilt)
	if got, ok := FreeExpiresAt(d); !ok || !got.Equal(shown) {
		t.Fatalf("FreeExpiresAt = %s, %v; want the %s it showed", got, ok, shown)
	}

	h := newExpiryHarness(t, d)
	h.sweepAt(time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC))
	swept, err := h.get(d.Name)
	if err != nil || len(h.notifier.notices) != 0 || swept.Spec.Suspended {
		t.Fatalf("sweep after the fix: err=%v notices=%v suspended=%v, want the database untouched", err, h.stages(), err == nil && swept.Spec.Suspended)
	}
	if got := swept.Annotations[annotationFreeSince]; got != "2026-12-18T09:24:10Z" {
		t.Fatalf("free-since = %q, want the clock it read recorded as 2026-12-18T09:24:10Z", got)
	}

	restoredAgain := freeDatabase(d.Name, "free", time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC))
	restoredAgain.Annotations = swept.Annotations
	if got, ok := FreeExpiresAt(restoredAgain); !ok || !got.Equal(shown) {
		t.Errorf("after a later restore FreeExpiresAt = %s, %v; want %s still", got, ok, shown)
	}
}

// A free database created since the fix counts its 30 days from its id, so
// a restore does not restart them, and the sweeper records nothing for it.
func TestFreeClockStartsAtTheIDsCreation(t *testing.T) {
	minted := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	d := freeDatabase(mintedDatabaseID(minted), "free", time.Date(2027, 1, 20, 0, 0, 0, 0, time.UTC))
	if got, ok := FreeExpiresAt(d); !ok || !got.Equal(minted.Add(FreeLifetime)) {
		t.Errorf("restored FreeExpiresAt = %s, %v; want its id's creation + 30 days, %s", got, ok, minted.Add(FreeLifetime))
	}
	h := newExpiryHarness(t, d)
	h.sweepAt(time.Date(2027, 1, 21, 0, 0, 0, 0, time.UTC))
	if got, err := h.get(d.Name); err != nil || got.Annotations[annotationFreeSince] != "" {
		t.Errorf("sweep: err=%v free-since=%q, want none recorded", err, got.Annotations[annotationFreeSince])
	}
}

// The free-slot race fallback orders by creation too (core.ResolveFreeSlotRace
// decides which free database deletes itself), so a restored database's slot
// view reads its id's creation, not the restore's: a rival created after it
// — its CR timestamp earlier than the restore's — still yields to it.
func TestRestoredPostgresFreeSlotReadsItsIDsCreationTime(t *testing.T) {
	minted := time.Date(2026, 11, 3, 8, 56, 37, 0, time.UTC)
	holderID := mintedDatabaseID(minted)
	rivalAt := time.Date(2026, 12, 18, 8, 0, 0, 0, time.UTC)
	rivalID := mintedDatabaseID(rivalAt)
	holder := freeDatabase(holderID, "free", time.Date(2026, 12, 18, 9, 24, 10, 0, time.UTC))
	holder.Spec.Name = "orders"
	rival := freeDatabase(rivalID, "free", rivalAt)
	rival.Spec.Name = "rival-db"
	slots := FreeSlots([]appv1alpha1.Database{*rival, *holder}, "tea-expiry")
	if len(slots) != 2 {
		t.Fatalf("FreeSlots = %v, want both databases", slots)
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
