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

package core_test

import (
	"context"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

const (
	sentinelPerson  = "11111111-1111-4111-8111-111111111111" // a Kratos subject
	sentinelKey     = "22222222-2222-4222-8222-222222222222" // a live key's Hydra client id
	sentinelNoOwner = "33333333-3333-4333-8333-333333333333" // a key with no creator
	sentinelStray   = "44444444-4444-4444-8444-444444444444" // a UUID that names no one
)

type fakeKeys map[string]string // client id -> creator; "" is a key with none

func (k fakeKeys) APIKeyCreator(_ context.Context, clientID string) (string, bool, error) {
	creator, ok := k[clientID]
	return creator, ok, nil
}

type fakeUserIDs map[string]string // subject -> own- id

func (u fakeUserIDs) LookupOwnerIDs(_ context.Context, subjects []string) (map[string]string, error) {
	out := map[string]string{}
	for _, s := range subjects {
		if own, ok := u[s]; ok {
			out[s] = own
		}
	}
	return out, nil
}

func TestPersonUserIDsNamesAPersonAKeyCreatorOrNobody(t *testing.T) {
	own := ids.New(ids.Owner)
	users := fakeUserIDs{sentinelPerson: own}
	keys := fakeKeys{sentinelKey: sentinelPerson, sentinelNoOwner: ""}

	got, err := core.PersonUserIDs(context.Background(), keys, users,
		[]string{sentinelPerson, sentinelKey, sentinelNoOwner, sentinelStray})
	if err != nil {
		t.Fatal(err)
	}
	want := ids.UserPublicID(own)
	if got[sentinelPerson] != want || got[sentinelKey] != want {
		t.Errorf("person and key creator = %q and %q, want both %q", got[sentinelPerson], got[sentinelKey], want)
	}
	for _, subject := range []string{sentinelNoOwner, sentinelStray} {
		if id, ok := got[subject]; ok {
			t.Errorf("%s named %q, want no person", subject, id)
		}
	}
}

func TestActorIDsNeverLetsAnInternalUUIDOut(t *testing.T) {
	own, goneOwn := ids.New(ids.Owner), ids.New(ids.Owner)
	gone := "deleted:" + goneOwn // account deletion moves the user id to the marker
	users := fakeUserIDs{sentinelPerson: own, gone: goneOwn}
	keys := fakeKeys{sentinelKey: sentinelPerson, sentinelNoOwner: ""}
	subjects := []string{sentinelPerson, sentinelKey, sentinelNoOwner, sentinelStray, gone, "system", ""}

	got, err := core.ActorIDs(context.Background(), keys, users, subjects)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		sentinelPerson:  ids.UserPublicID(own),
		sentinelKey:     ids.UserPublicID(own),
		sentinelNoOwner: "",
		sentinelStray:   "",
		gone:            ids.UserPublicID(goneOwn),
		"system":        "system",
	}
	if len(got) != len(want) {
		t.Errorf("got %v, want %v", got, want)
	}
	for subject, w := range want {
		if g, ok := got[subject]; !ok || g != w {
			t.Errorf("ActorIDs[%q] = %q (present %v), want %q", subject, g, ok, w)
		}
	}
}

func TestActorIDsWithoutUserIDsKeepsStoredSubjectsButReadsAKeyAsItsCreator(t *testing.T) {
	keys := fakeKeys{sentinelKey: "alice"}
	got, err := core.ActorIDs(context.Background(), keys, nil, []string{"alice", sentinelKey})
	if err != nil {
		t.Fatal(err)
	}
	if got["alice"] != "alice" || got[sentinelKey] != "alice" {
		t.Errorf("got %v, want alice for both", got)
	}
}
