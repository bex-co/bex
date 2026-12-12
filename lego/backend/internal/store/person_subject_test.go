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

package store

import (
	"context"
	"errors"
	"testing"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

type fakeOwners map[string]string // own- id -> subject

func (f fakeOwners) SubjectForOwnerID(_ context.Context, ownID string) (string, error) {
	if subject, ok := f[ownID]; ok {
		return subject, nil
	}
	if ownID == "own-boom" {
		return "", errors.New("db down")
	}
	return "", ErrNotFound
}

func TestPersonSubjectResolvesEverySpellingOfAPerson(t *testing.T) {
	own := ids.New(ids.Owner)
	owners := fakeOwners{own: "subject-1"}
	for _, tc := range []struct {
		name, in, want string
		known          bool
	}{
		{"usr- id", ids.UserPublicID(own), "subject-1", true},
		{"own- id", own, "subject-1", true},
		{"raw subject", "subject-2", "subject-2", true},
		{"unknown usr- id", ids.UserPublicID(ids.New(ids.Owner)), ids.UserPublicID(ids.New(ids.Owner)), false},
	} {
		got, known, err := PersonSubject(context.Background(), owners, tc.in)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if tc.name == "unknown usr- id" {
			if known || got != tc.in {
				t.Errorf("%s: got %q known=%v, want the id as sent and unknown", tc.name, got, known)
			}
			continue
		}
		if got != tc.want || known != tc.known {
			t.Errorf("%s: got %q known=%v, want %q known=%v", tc.name, got, known, tc.want, tc.known)
		}
	}
	if _, known, _ := PersonSubject(context.Background(), nil, own); known {
		t.Error("an own- id with no lookup wired must be unknown")
	}
	if _, _, err := PersonSubject(context.Background(), owners, "own-boom"); err == nil {
		t.Error("a lookup failure must fail the call, not read as an unknown person")
	}
}
