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
package core

import (
	"context"
	"errors"
	"testing"
	"time"
)

// A create that landed is never refused, or repeated by its caller, because
// its record did not: the write outlives the caller's request, has a bound of
// its own, and its failure is only logged (w1/m686).
func TestRecordServiceCreatedNeverFailsTheCreate(t *testing.T) {
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	var recorded []string
	b := &Base{MarkFirstServiceCreated: func(ctx context.Context, workspaceID string) error {
		if err := ctx.Err(); err != nil {
			t.Errorf("the record was handed the caller's canceled request: %v", err)
		}
		if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > time.Second {
			t.Errorf("the record's deadline = %v, %v; want at most a second", deadline, ok)
		}
		recorded = append(recorded, workspaceID)
		return errors.New("the store is down")
	}}
	b.RecordServiceCreated(canceled, "tea-a")
	// A store-off create resolves no workspace.
	b.RecordServiceCreated(canceled, "")
	(&Base{}).RecordServiceCreated(canceled, "tea-a")
	if len(recorded) != 1 || recorded[0] != "tea-a" {
		t.Fatalf("recorded %v, want tea-a once", recorded)
	}
}
