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
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

type recordingRemover struct {
	calls [][]string
	err   error
}

func (r *recordingRemover) RemoveOverrides(_ context.Context, ws string, ids ...string) error {
	r.calls = append(r.calls, append([]string{ws}, ids...))
	return r.err
}

// TestADeletedKeyValueTakesItsLogStreamOverride: deleting a Key Value removes
// its log stream override, as Render drops a deleted resource's (w22/081),
// and a failed removal does not fail the delete that already happened.
func TestADeletedKeyValueTakesItsLogStreamOverride(t *testing.T) {
	for _, removeErr := range []error{nil, errors.New("store down")} {
		obj := keyValueForProtection("red-logs", "cache", false)
		obj.Labels[core.LabelTenant] = "tea-logs"
		svc, _ := newService(obj)
		rem := &recordingRemover{err: removeErr}
		svc.LogStreamOverrides = rem
		if err := svc.DeleteKeyValue(context.Background(), obj.Name); err != nil {
			t.Fatalf("DeleteKeyValue with removal error %v: %v", removeErr, err)
		}
		if want := []string{"tea-logs", "red-logs"}; len(rem.calls) != 1 || !slices.Equal(rem.calls[0], want) {
			t.Fatalf("removed = %v, want %v", rem.calls, want)
		}
	}

	// A delete that fails before the CR goes removes nothing.
	obj := keyValueForProtection("red-kept", "cache", false)
	obj.Labels[core.LabelTenant] = "tea-logs"
	svc, _ := newService(obj)
	rem := &recordingRemover{}
	svc.LogStreamOverrides = rem
	svc.Retirements = &fakeRetirements{err: errors.New("usage store down")}
	if err := svc.DeleteKeyValue(context.Background(), obj.Name); err == nil {
		t.Fatal("a delete whose usage record failed succeeded")
	}
	if len(rem.calls) != 0 {
		t.Fatalf("a failed delete removed overrides: %v", rem.calls)
	}
}
