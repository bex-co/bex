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
	"slices"
	"testing"
)

// directory answers emails and own- ids for the subjects it knows, and keeps
// what each lookup was asked.
type directory struct {
	emails      map[string]string
	ownIDs      map[string]string
	emailErr    error
	idErr       error
	emailsAsked [][]string
	idsAsked    [][]string
}

func (d *directory) LookupEmails(_ context.Context, subjects []string) (map[string]string, error) {
	d.emailsAsked = append(d.emailsAsked, slices.Clone(subjects))
	if d.emailErr != nil {
		return nil, d.emailErr
	}
	out := map[string]string{}
	for _, s := range subjects {
		if e, ok := d.emails[s]; ok {
			out[s] = e
		}
	}
	return out, nil
}

func (d *directory) LookupOwnerIDs(_ context.Context, subjects []string) (map[string]string, error) {
	d.idsAsked = append(d.idsAsked, slices.Clone(subjects))
	if d.idErr != nil {
		return nil, d.idErr
	}
	out := map[string]string{}
	for _, s := range subjects {
		if id, ok := d.ownIDs[s]; ok {
			out[s] = id
		}
	}
	return out, nil
}

// w1/m756: the events feed and a deploy's trigger user resolve people through
// one helper: emails for the user objects, usr- ids for every subject named,
// one read of each, a person told from a machine client by having a user id.
func TestResolveUserRefsNamesPeopleInOneReadOfEach(t *testing.T) {
	dir := &directory{
		emails: map[string]string{"kratos-a": "a@example.com", "kratos-b": "b@example.com"},
		ownIDs: map[string]string{"kratos-a": "own-00000000000000000001", "kratos-b": "own-00000000000000000002"},
	}
	a1, a2 := &UserRef{ID: "kratos-a"}, &UserRef{ID: "kratos-a"}
	key := &UserRef{ID: "key-client"}
	people := ResolveUserRefs(context.Background(), dir, dir, []*UserRef{a1, nil, key, a2}, "kratos-b", "", "kratos-a")

	if len(dir.emailsAsked) != 1 || !slices.Equal(dir.emailsAsked[0], []string{"kratos-a", "key-client"}) {
		t.Errorf("emails asked %v, want the user objects' subjects once each", dir.emailsAsked)
	}
	if len(dir.idsAsked) != 1 || !slices.Equal(dir.idsAsked[0], []string{"kratos-a", "key-client", "kratos-b"}) {
		t.Errorf("ids asked %v, want every subject once", dir.idsAsked)
	}
	for _, ref := range []*UserRef{a1, a2} {
		if ref.ID != "usr-00000000000000000001" || ref.Email != "a@example.com" {
			t.Errorf("person = %+v", ref)
		}
	}
	if key.ID != "key-client" || key.Email != "" {
		t.Errorf("an API key's client keeps its subject and has no email: %+v", key)
	}
	if people["kratos-b"] != "usr-00000000000000000002" || people["kratos-a"] == "" {
		t.Errorf("people = %v", people)
	}
	if _, ok := people["key-client"]; ok {
		t.Errorf("a client with no user id is no person: %v", people)
	}
}

// A lookup that fails leaves what it would have filled and fails nothing; a
// nil lookup reads nothing.
func TestResolveUserRefsDegrades(t *testing.T) {
	dir := &directory{
		emails:   map[string]string{"kratos-a": "a@example.com"},
		ownIDs:   map[string]string{"kratos-a": "own-00000000000000000001"},
		emailErr: errors.New("kratos down"),
	}
	ref := &UserRef{ID: "kratos-a"}
	if people := ResolveUserRefs(context.Background(), dir, dir, []*UserRef{ref}); people["kratos-a"] == "" {
		t.Errorf("ids still resolve when emails fail: %v", people)
	}
	if ref.Email != "" || ref.ID != "usr-00000000000000000001" {
		t.Errorf("ref = %+v, want no email and the usr- id", ref)
	}

	dir = &directory{emails: map[string]string{"kratos-a": "a@example.com"}, idErr: errors.New("db down")}
	ref = &UserRef{ID: "kratos-a"}
	if people := ResolveUserRefs(context.Background(), dir, dir, []*UserRef{ref}); people != nil {
		t.Errorf("a failed id lookup names nobody a person: %v", people)
	}
	if ref.ID != "kratos-a" || ref.Email != "a@example.com" {
		t.Errorf("ref = %+v, want its subject and email", ref)
	}

	ref = &UserRef{ID: "kratos-a"}
	if people := ResolveUserRefs(context.Background(), nil, nil, []*UserRef{ref}); people != nil || *ref != (UserRef{ID: "kratos-a"}) {
		t.Errorf("nil lookups: people %v, ref %+v", people, ref)
	}
}
