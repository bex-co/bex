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

package main

import (
	"strings"
	"sync"
	"testing"

	"github.com/render-oss/cli/cmd"
	"github.com/spf13/cobra"
)

var setupPinnedTree sync.Once

// pinnedTree is the pinned CLI's whole command tree: upstream registers most
// of it in SetupCommands, during Execute. The API client that builds takes
// RENDER_API_KEY as it is, so nothing is read from a config or sent.
func pinnedTree(t *testing.T) *cobra.Command {
	t.Helper()
	t.Setenv("RENDER_API_KEY", "test-key")
	t.Setenv("RENDER_CLI_CONFIG_DIR", t.TempDir())
	var err error
	setupPinnedTree.Do(func() { err = cmd.SetupCommands() })
	if err != nil {
		t.Fatalf("set up the pinned command tree: %v", err)
	}
	return cmd.RootCmd
}

// v2.44.0 serves Render's Blueprint commands twice, from one set of
// constructors: at the root and under the hidden `ea blueprints`
// (cmd/root.go setupBlueprintCommands). A command that takes a <blueprintId>
// sends only that id, so a typed exs- id skips the workspace read on either
// path, and a name never does (w32/117). A pin that adds such a command, or a
// path that leaves the typed-id list, fails here (w6/m1155).
func TestBlueprintTwinsAddressTypedIDsAlike(t *testing.T) {
	root := pinnedTree(t)
	ea, _, err := root.Find([]string{"ea", "blueprints"})
	if err != nil || ea.CommandPath() != root.Name()+" ea blueprints" || len(ea.Commands()) == 0 {
		t.Fatalf("the pinned tree has no `ea blueprints` commands (%v): the layout changed", err)
	}
	const typed = "exs-d0k8jv3e4t2s73a1b2c0"
	takesID := 0
	for _, c := range ea.Commands() {
		eaPath, rootPath := "ea blueprints "+c.Name(), "blueprints "+c.Name()
		twin, _, err := root.Find(strings.Fields(rootPath))
		if err != nil || twin.Name() != c.Name() {
			t.Errorf("`%s` has no twin at `%s`", eaPath, rootPath)
			continue
		}
		wantTyped := strings.Contains(c.Use, "<blueprintId>")
		if wantTyped {
			takesID++
		}
		for _, tc := range []struct {
			path   string
			target *cobra.Command
		}{{eaPath, c}, {rootPath, twin}} {
			if got := usesDirectResourceAddress(tc.path, tc.target, typed); got != wantTyped {
				t.Errorf("`%s %s` addresses the Blueprint directly = %v, want %v", tc.path, typed, got, wantTyped)
			}
			if usesDirectResourceAddress(tc.path, tc.target, "my-blueprint") {
				t.Errorf("`%s my-blueprint` skips the workspace read for a name", tc.path)
			}
		}
	}
	if takesID == 0 {
		t.Fatal("no `ea blueprints` command takes a <blueprintId>: the layout changed")
	}
}
