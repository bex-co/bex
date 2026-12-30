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
	"path/filepath"
	"testing"

	"github.com/bex-co/bex/lego/operator/internal/pintest"
)

// TestTheAgentLinksOnlyTheStore: the deploy keeps the agent's image while
// /sfs-agent is byte-identical (scripts/ops/operator-pins.sh), and an edit to
// any package it links changes it. Each such edit replaces the sfs-store pod,
// the one NFS server behind every workspace's shared filesystems (ADR104
// § Shared filesystems), so link another bex package only when the agent
// cannot work without it.
func TestTheAgentLinksOnlyTheStore(t *testing.T) {
	t.Parallel()
	const (
		command = "./cmd/sfs-agent"
		store   = "github.com/bex-co/bex/lego/operator/internal/sfsstore"
	)
	links := pintest.NewBuilder(t, filepath.Join("..", "..")).Links(command)
	if len(links) != 1 || links[0] != store {
		t.Errorf("%s links %q, want only %s: each edit of another one would restart the shared filesystems' server",
			command, links, store)
	}
}
