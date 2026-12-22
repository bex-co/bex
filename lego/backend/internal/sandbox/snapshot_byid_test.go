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

package sandbox

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// snapshotByIDStore reads snapshots from memory, scoped exactly like the
// control-plane store: the unscoped SandboxSnapshotWorkspace routes, the
// scoped SandboxSnapshot loads one workspace. It records every scoped read's
// workspace so the test proves which workspace the verb acted in.
type snapshotByIDStore struct {
	SnapshotStore
	snaps map[string]store.SandboxSnapshot
	reads []string
}

func (f *snapshotByIDStore) SandboxSnapshotWorkspace(_ context.Context, id string) (string, error) {
	sn, ok := f.snaps[id]
	if !ok {
		return "", store.ErrNotFound
	}
	return sn.WorkspaceID, nil
}

func (f *snapshotByIDStore) SandboxSnapshot(_ context.Context, workspaceID, _groupID, id string, _ time.Time) (store.SandboxSnapshot, error) {
	f.reads = append(f.reads, workspaceID)
	sn, ok := f.snaps[id]
	if !ok || sn.WorkspaceID != workspaceID {
		return store.SandboxSnapshot{}, store.ErrNotFound
	}
	return sn, nil
}

func snapshotByIDFixture(t *testing.T) (*Service, *snapshotByIDStore) {
	t.Helper()
	members := coretest.Members{"id-a": {"tea-a", "tea-b"}, "id-x": {"tea-x"}}
	st := &snapshotByIDStore{snaps: map[string]store.SandboxSnapshot{}}
	svc := &Service{
		Base: &core.Base{
			Namespace: "default",
			Workspace: members,
			Authz:     adminChecker{},
			MemberWorkspaceIDs: func(_ context.Context, id core.Identity) ([]string, error) {
				return members[id.Subject], nil
			},
		},
		Groups:    &fakeGroupStore{},
		Images:    &Images{},
		Snapshots: &Snapshots{Store: st},
	}
	return svc, st
}

func snapshotByIDRow(id, workspace string) store.SandboxSnapshot {
	return store.SandboxSnapshot{
		ID: id, WorkspaceID: workspace,
		SandboxGroupID: ids.New(ids.SandboxGroup),
		Status:         "available",
	}
}

func snapshotCode(t *testing.T, err error) string {
	t.Helper()
	if err == nil {
		return ""
	}
	var coded *core.CodedError
	if !errors.As(err, &coded) {
		t.Fatalf("error without a code: %v", err)
	}
	return coded.Code
}

// TestSnapshotByIDReachesNonDefaultWorkspaceSnapshot: a member of [tea-a
// (default), tea-b] reads a tea-b snapshot by id with no ownerId, as a link to
// it resolves — the verb routes to the snapshot's own workspace, like the
// group and sandbox by-id reads do.
func TestSnapshotByIDReachesNonDefaultWorkspaceSnapshot(t *testing.T) {
	svc, st := snapshotByIDFixture(t)
	snpB := ids.New(ids.SandboxSnapshot)
	st.snaps[snpB] = snapshotByIDRow(snpB, "tea-b")

	got, err := svc.GetSnapshotByID(identityCtx("id-a"), snpB)
	if err != nil || got.ID != snpB {
		t.Fatalf("GetSnapshotByID = %+v, %v; want the tea-b snapshot", got, err)
	}
	if len(st.reads) != 1 || st.reads[0] != "tea-b" {
		t.Fatalf("scoped reads = %v; want exactly one, in tea-b", st.reads)
	}
}

// TestSnapshotByIDForeignAndMissingIDsAreIdenticalNotFound: a snapshot in a
// workspace the caller does not belong to answers exactly the not-found a
// nonexistent id does, and the message names no group, since the caller named
// none.
func TestSnapshotByIDForeignAndMissingIDsAreIdenticalNotFound(t *testing.T) {
	svc, st := snapshotByIDFixture(t)
	snpX := ids.New(ids.SandboxSnapshot)
	st.snaps[snpX] = snapshotByIDRow(snpX, "tea-x")
	missing := ids.New(ids.SandboxSnapshot)

	for _, id := range []string{snpX, missing} {
		_, err := svc.GetSnapshotByID(identityCtx("id-a"), id)
		if snapshotCode(t, err) != CodeSnapshotNotFound || err.Error() != "sandbox snapshot not found" {
			t.Fatalf("GetSnapshotByID(%s) = %v; want %s, naming no sandbox group", id, err, CodeSnapshotNotFound)
		}
	}
}

// TestSnapshotByIDExplicitOwnerKeepsScopedBehavior: a named workspace
// (ownerId) is honored as before — the snapshot is looked up only there, so a
// mismatched one is not-found and a correct one resolves.
func TestSnapshotByIDExplicitOwnerKeepsScopedBehavior(t *testing.T) {
	svc, st := snapshotByIDFixture(t)
	snpB := ids.New(ids.SandboxSnapshot)
	st.snaps[snpB] = snapshotByIDRow(snpB, "tea-b")

	inA := core.WithWorkspace(identityCtx("id-a"), "tea-a")
	if _, err := svc.GetSnapshotByID(inA, snpB); snapshotCode(t, err) != CodeSnapshotNotFound {
		t.Fatalf("GetSnapshotByID with mismatched ownerId = %v; want %s", err, CodeSnapshotNotFound)
	}
	inB := core.WithWorkspace(identityCtx("id-a"), "tea-b")
	if got, err := svc.GetSnapshotByID(inB, snpB); err != nil || got.ID != snpB {
		t.Fatalf("GetSnapshotByID with matching ownerId = %+v, %v", got, err)
	}
}
