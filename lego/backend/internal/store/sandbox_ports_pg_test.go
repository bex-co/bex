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
	"slices"
	"sync"
	"testing"
	"time"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// w22/m937: the edge resolves a public host by (sandbox, port) to the
// sandbox's workspace. A port not in the set, another sandbox's port and a
// port of a deleted workspace are not found; the store refuses a port Render
// would not accept.
func TestExposedSandboxPortPG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws := lifecycleTenant(t, st, "sandbox-ports").ID
	gone := lifecycleTenant(t, st, "sandbox-ports-gone").ID
	box, other, deleted := ids.New(ids.Sandbox), ids.New(ids.Sandbox), ids.New(ids.Sandbox)
	expose := func(workspace, sandbox string, port int) error {
		_, err := st.Pool.Exec(ctx, `INSERT INTO sandbox_exposed_ports (workspace_id, sandbox_id, port) VALUES ($1, $2, $3)`, workspace, sandbox, port)
		return err
	}
	for _, row := range []struct {
		ws, sandbox string
		port        int
	}{{ws, box, 8080}, {ws, box, 6080}, {ws, other, 3000}, {gone, deleted, 8080}} {
		if err := expose(row.ws, row.sandbox, row.port); err != nil {
			t.Fatal(err)
		}
	}

	for _, port := range []int{8080, 6080} {
		got, err := st.ExposedSandboxPort(ctx, box, port)
		if err != nil || got.Workspace != ws || got.Held {
			t.Fatalf("port %d resolved to %+v, %v; want %s, not held", port, got, err, ws)
		}
	}
	for _, miss := range []struct {
		sandbox string
		port    int
	}{{box, 3000}, {other, 8080}, {ids.New(ids.Sandbox), 8080}} {
		if got, err := st.ExposedSandboxPort(ctx, miss.sandbox, miss.port); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s:%d resolved to %+v, %v; want ErrNotFound", miss.sandbox, miss.port, got, err)
		}
	}

	if err := st.DeleteTenant(ctx, gone); err != nil {
		t.Fatal(err)
	}
	if _, err := st.ExposedSandboxPort(ctx, deleted, 8080); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a deleted workspace's port still resolves: %v", err)
	}
	for _, port := range []int{0, 65536} {
		if err := expose(ws, box, port); err == nil {
			t.Fatalf("the store took port %d, outside Render's 1-65535", port)
		}
	}
	if err := expose(ws, box, 8080); err == nil {
		t.Fatal("the store took one sandbox port twice")
	}
}

// w22/m938: an operator's hold on one sandbox covers that sandbox's ports and
// no other sandbox's; a hold on the workspace covers every sandbox of it; a
// hold names only its own workspace's rows, so a sandbox id held in one
// workspace holds nothing in another. Holding twice keeps the first reason,
// releasing what is not held changes nothing, and a deleted workspace's holds
// go with it.
func TestSandboxPortHoldsPG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws := lifecycleTenant(t, st, "sandbox-port-holds").ID
	peer := lifecycleTenant(t, st, "sandbox-port-holds-peer").ID
	box, other, peerBox := ids.New(ids.Sandbox), ids.New(ids.Sandbox), ids.New(ids.Sandbox)
	for _, row := range []struct {
		ws, sandbox string
	}{{ws, box}, {ws, other}, {peer, peerBox}} {
		if _, err := st.Pool.Exec(ctx, `INSERT INTO sandbox_exposed_ports (workspace_id, sandbox_id, port) VALUES ($1, $2, 8080)`, row.ws, row.sandbox); err != nil {
			t.Fatal(err)
		}
	}
	held := func(sandbox string) bool {
		t.Helper()
		p, err := st.ExposedSandboxPort(ctx, sandbox, 8080)
		if err != nil {
			t.Fatal(err)
		}
		return p.Held
	}

	if created, err := st.HoldSandboxPorts(ctx, ws, box, "phishing page"); err != nil || !created {
		t.Fatalf("hold = %v, %v", created, err)
	}
	if created, err := st.HoldSandboxPorts(ctx, ws, box, "a second reason"); err != nil || created {
		t.Fatalf("a second hold = %v, %v; want unchanged", created, err)
	}
	if !held(box) || held(other) || held(peerBox) {
		t.Fatalf("a sandbox hold: box %v other %v peer %v; want only box", held(box), held(other), held(peerBox))
	}
	// A hold written in the peer workspace for box's id holds nothing of ws.
	if _, err := st.HoldSandboxPorts(ctx, peer, other, "wrong workspace"); err != nil {
		t.Fatal(err)
	}
	if held(other) {
		t.Fatal("a hold in another workspace held this workspace's sandbox")
	}
	if _, err := st.HoldSandboxPorts(ctx, ws, "", "the workspace"); err != nil {
		t.Fatal(err)
	}
	if !held(box) || !held(other) || held(peerBox) {
		t.Fatalf("a workspace hold: box %v other %v peer %v; want both of ws", held(box), held(other), held(peerBox))
	}
	holds, err := st.SandboxPortHolds(ctx, ws)
	if err != nil || len(holds) != 2 || holds[0].Sandbox != box || holds[0].Reason != "phishing page" || holds[1].Sandbox != "" {
		t.Fatalf("holds = %+v, %v; want box's (its first reason) then the workspace's", holds, err)
	}

	if released, err := st.ReleaseSandboxPortHold(ctx, ws, ""); err != nil || !released {
		t.Fatalf("release = %v, %v", released, err)
	}
	if released, err := st.ReleaseSandboxPortHold(ctx, ws, ""); err != nil || released {
		t.Fatalf("a second release = %v, %v; want unchanged", released, err)
	}
	if !held(box) || held(other) {
		t.Fatal("releasing the workspace hold changed the sandbox hold")
	}

	if _, err := st.HoldSandboxPorts(ctx, ids.New(ids.Workspace), "", "x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a hold in a missing workspace = %v, want ErrNotFound", err)
	}
	if _, err := st.HoldSandboxPorts(ctx, ws, other, ""); err == nil {
		t.Fatal("the store took a hold with no reason")
	}
	if err := st.DeleteTenant(ctx, peer); err != nil {
		t.Fatal(err)
	}
	if holds, err := st.SandboxPortHolds(ctx, peer); err != nil || len(holds) != 0 {
		t.Fatalf("a deleted workspace's holds = %+v, %v; want none", holds, err)
	}
}

// SandboxWorkspaces finds a sandbox's workspace from its record, live or
// ended, and none for an id bex never recorded.
func TestSandboxWorkspacesPG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws := lifecycleTenant(t, st, "sandbox-port-records").ID
	box := ids.New(ids.Sandbox)
	if err := st.RecordSandbox(ctx, SandboxRecord{WorkspaceID: ws, SandboxID: box, Owner: "usr-a", View: []byte(`{}`)}); err != nil {
		t.Fatal(err)
	}
	if got, err := st.SandboxWorkspaces(ctx, box); err != nil || len(got) != 1 || got[0] != ws {
		t.Fatalf("workspaces = %v, %v; want [%s]", got, err, ws)
	}
	if got, err := st.SandboxWorkspaces(ctx, ids.New(ids.Sandbox)); err != nil || len(got) != 0 {
		t.Fatalf("an unknown sandbox = %v, %v; want none", got, err)
	}
}

// w22/m939: the verbs' writes. An expose adds a port once and answers the
// set's size; past the limit it adds nothing and says so with the size that
// refused it; concurrent exposes of one sandbox never pass the limit. A hide
// removes only that port and says whether it was there; an ended sandbox's
// set is dropped; a sandbox's set is read in its own workspace only.
func TestSandboxExposedPortSetPG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws := lifecycleTenant(t, st, "sandbox-port-set").ID
	peer := lifecycleTenant(t, st, "sandbox-port-set-peer").ID
	box, crowded := ids.New(ids.Sandbox), ids.New(ids.Sandbox)

	expose := func(sandbox string, port, limit int) (int, bool) {
		t.Helper()
		usage, exceeded, err := st.ExposeSandboxPort(ctx, ws, sandbox, port, limit)
		if err != nil {
			t.Fatal(err)
		}
		return usage, exceeded
	}
	if usage, exceeded := expose(box, 8080, 2); usage != 1 || exceeded {
		t.Fatalf("first expose = %d, %v; want 1, false", usage, exceeded)
	}
	if usage, exceeded := expose(box, 8080, 2); usage != 1 || exceeded {
		t.Fatalf("the same port again = %d, %v; want 1 unchanged", usage, exceeded)
	}
	if usage, exceeded := expose(box, 3000, 2); usage != 2 || exceeded {
		t.Fatalf("second port = %d, %v; want 2, false", usage, exceeded)
	}
	if usage, exceeded := expose(box, 6080, 2); usage != 2 || !exceeded {
		t.Fatalf("a port past the limit = %d, %v; want 2, exceeded", usage, exceeded)
	}
	if usage, exceeded := expose(box, 8080, 2); usage != 2 || exceeded {
		t.Fatalf("an exposed port at the limit = %d, %v; want 2, no change", usage, exceeded)
	}
	if ports, err := st.SandboxExposedPorts(ctx, ws, box); err != nil || !slices.Equal(ports, []int{3000, 8080}) {
		t.Fatalf("set = %v, %v; want [3000 8080]", ports, err)
	}
	if ports, err := st.SandboxExposedPorts(ctx, peer, box); err != nil || len(ports) != 0 || ports == nil {
		t.Fatalf("another workspace read %v, %v; want an empty list", ports, err)
	}

	var wg sync.WaitGroup
	for port := 1; port <= 12; port++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, _, err := st.ExposeSandboxPort(ctx, ws, crowded, port, 10); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if ports, err := st.SandboxExposedPorts(ctx, ws, crowded); err != nil || len(ports) != 10 {
		t.Fatalf("12 concurrent exposes left %v, %v; want exactly 10", ports, err)
	}

	if removed, err := st.HideSandboxPort(ctx, ws, box, 8080); err != nil || !removed {
		t.Fatalf("hide = %v, %v", removed, err)
	}
	if removed, err := st.HideSandboxPort(ctx, ws, box, 8080); err != nil || removed {
		t.Fatalf("a second hide = %v, %v; want nothing removed", removed, err)
	}
	if _, err := st.ExposedSandboxPort(ctx, box, 8080); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a hidden port still resolves: %v", err)
	}
	if removed, err := st.HideSandboxPort(ctx, peer, box, 3000); err != nil || removed {
		t.Fatalf("another workspace hid %v, %v", removed, err)
	}
	if err := st.DropSandboxExposedPorts(ctx, ws, box); err != nil {
		t.Fatal(err)
	}
	if ports, err := st.SandboxExposedPorts(ctx, ws, box); err != nil || len(ports) != 0 {
		t.Fatalf("an ended sandbox kept %v, %v", ports, err)
	}
}

// w22/m939: the record sweep drops the exposed ports of every sandbox whose
// record has ended, however it ended, and leaves a live sandbox's alone.
func TestEndedSandboxRecordsDropTheirExposedPortsPG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws := lifecycleTenant(t, st, "sandbox-port-sweep").ID
	live, ended := ids.New(ids.Sandbox), ids.New(ids.Sandbox)
	now := time.Now().UTC()
	for _, id := range []string{live, ended} {
		if _, _, err := st.ExposeSandboxPort(ctx, ws, id, 8080, 10); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.RecordSandbox(ctx, SandboxRecord{WorkspaceID: ws, SandboxID: live, Owner: "usr-a", View: []byte(`{}`)}); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordSandbox(ctx, SandboxRecord{WorkspaceID: ws, SandboxID: ended, Owner: "usr-a", View: []byte(`{}`), TerminatedAt: &now}); err != nil {
		t.Fatal(err)
	}
	if err := st.ExpireSandboxRecords(ctx, now); err != nil {
		t.Fatal(err)
	}
	if ports, err := st.SandboxExposedPorts(ctx, ws, ended); err != nil || len(ports) != 0 {
		t.Fatalf("the ended sandbox's ports = %v, %v; want none", ports, err)
	}
	if ports, err := st.SandboxExposedPorts(ctx, ws, live); err != nil || !slices.Equal(ports, []int{8080}) {
		t.Fatalf("the live sandbox's ports = %v, %v; want [8080]", ports, err)
	}
}
