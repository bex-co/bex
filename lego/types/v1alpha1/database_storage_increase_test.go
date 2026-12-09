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

package v1alpha1

import (
	"testing"
	"time"
)

// NextStorageIncrease is the single spelling of the 6-hour storage cooldown:
// the later of the autoscale and manual stamps plus StorageIncreaseWait, zero
// when an increase is allowed now. bex-api's gate and the dashboard's
// nextStorageIncreaseAt field share it.
func TestNextStorageIncrease(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	stamp := func(d time.Duration) map[string]string {
		return map[string]string{
			AnnotationStorageIncreasedAt: now.Add(d).Format(time.RFC3339),
		}
	}
	for _, tc := range []struct {
		name        string
		annotations map[string]string
		want        string // "" means allowed now
	}{
		{name: "no stamp allows an increase now"},
		{name: "an unparsable stamp allows an increase now", annotations: map[string]string{AnnotationStorageIncreasedAt: "not-a-time"}},
		{name: "an increase an hour ago waits five more", annotations: stamp(-time.Hour), want: now.Add(5 * time.Hour).Format(time.RFC3339)},
		{name: "an increase six hours ago allows an increase now", annotations: stamp(-StorageIncreaseWait)},
		{name: "an increase seven hours ago allows an increase now", annotations: stamp(-7 * time.Hour)},
		{
			name: "the later of the autoscale and manual stamps wins",
			annotations: map[string]string{
				AnnotationDiskAutoscaleAt:    now.Add(-5 * time.Hour).Format(time.RFC3339),
				AnnotationStorageIncreasedAt: now.Add(-time.Hour).Format(time.RFC3339),
			},
			want: now.Add(5 * time.Hour).Format(time.RFC3339),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			db := &Database{}
			db.Annotations = tc.annotations
			got := db.NextStorageIncrease(now)
			if tc.want == "" {
				if !got.IsZero() {
					t.Fatalf("NextStorageIncrease = %v, want zero (allowed now)", got)
				}
				return
			}
			if got.UTC().Format(time.RFC3339) != tc.want {
				t.Fatalf("NextStorageIncrease = %v, want %v", got.UTC().Format(time.RFC3339), tc.want)
			}
		})
	}
}
