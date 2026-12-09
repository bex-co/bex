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
	"encoding/json"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The Database view carries the storage cooldown the dashboard's storage
// control renders (nextStorageIncreaseAt): the same NextStorageIncrease the
// server's gate enforces, so the client never reimplements the wait.
func TestPostgresViewCarriesTheStorageCooldown(t *testing.T) {
	stamped := func(ago time.Duration) *appv1alpha1.Database {
		db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "dpg-a"}}
		db.Annotations = map[string]string{
			appv1alpha1.AnnotationStorageIncreasedAt: time.Now().Add(ago).UTC().Format(time.RFC3339),
		}
		return db
	}
	active := pgView(stamped(-time.Hour))
	want := time.Now().Add(5 * time.Hour).Truncate(time.Second)
	got, err := time.Parse(time.RFC3339, active.NextStorageIncreaseAt)
	if err != nil {
		t.Fatalf("nextStorageIncreaseAt %q does not parse: %v", active.NextStorageIncreaseAt, err)
	}
	if got.Sub(want) > time.Minute || want.Sub(got) > time.Minute {
		t.Fatalf("nextStorageIncreaseAt = %v, want about %v", got, want)
	}
	if expired := pgView(stamped(-7 * time.Hour)); expired.NextStorageIncreaseAt != "" {
		t.Fatalf("an increase 7 hours ago still cools down: %q", expired.NextStorageIncreaseAt)
	}
	db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "dpg-a"}}
	if fresh := pgView(db); fresh.NextStorageIncreaseAt != "" {
		t.Fatalf("a database never increased cools down: %q", fresh.NextStorageIncreaseAt)
	}
	body, err := json.Marshal(pgView(db))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), "nextStorageIncreaseAt") {
		t.Errorf("REST view carries the GraphQL-only cooldown: %s", body)
	}
}
