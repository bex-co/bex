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

// w22/m937: the edge resolves a public host by (sandbox, port) to the
// sandbox's workspace. A port not in the set, another sandbox's port and a
// port of a deleted workspace are not found; the store refuses a port Render
// would not accept.
func TestExposedSandboxPortWorkspacePG(t *testing.T) {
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
		got, err := st.ExposedSandboxPortWorkspace(ctx, box, port)
		if err != nil || got != ws {
			t.Fatalf("port %d resolved to %q, %v; want %s", port, got, err, ws)
		}
	}
	for _, miss := range []struct {
		sandbox string
		port    int
	}{{box, 3000}, {other, 8080}, {ids.New(ids.Sandbox), 8080}} {
		if got, err := st.ExposedSandboxPortWorkspace(ctx, miss.sandbox, miss.port); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s:%d resolved to %q, %v; want ErrNotFound", miss.sandbox, miss.port, got, err)
		}
	}

	if err := st.DeleteTenant(ctx, gone); err != nil {
		t.Fatal(err)
	}
	if _, err := st.ExposedSandboxPortWorkspace(ctx, deleted, 8080); !errors.Is(err, ErrNotFound) {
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
