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

package apps

import (
	"context"
	"strings"

	"golang.org/x/sync/semaphore"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

const (
	// blueprintCompilesAtOnce is how many compiles this process runs at once.
	// Decoding a manifest at the size cap takes some 100 MiB.
	blueprintCompilesAtOnce = 2
	// blueprintSmallManifest is the size of a manifest whose compile never
	// waits: without an anchor to repeat, it holds a few MiB for a few
	// milliseconds.
	blueprintSmallManifest = 4 << 10
)

// blueprintCompileGate admits compiles, blueprintCompilesAtOnce of them at a
// time and one of each workspace. A workspace waits for its own turn first, so
// it never has more than one compile in the line of the others.
type blueprintCompileGate struct {
	workspaces core.Turns
	process    *semaphore.Weighted
}

// blueprintCompiles is the gate of every Service in this process: they share
// its memory.
var blueprintCompiles = newBlueprintCompileGate()

func newBlueprintCompileGate() *blueprintCompileGate {
	return &blueprintCompileGate{process: semaphore.NewWeighted(blueprintCompilesAtOnce)}
}

// enter returns when workspace may compile, which leave ends, or with ctx's
// error when ctx ends first.
func (g *blueprintCompileGate) enter(ctx context.Context, workspace string) (leave func(), err error) {
	endTurn, err := g.workspaces.Enter(ctx, workspace)
	if err != nil {
		return nil, err
	}
	if err := g.process.Acquire(ctx, 1); err != nil {
		endTurn()
		return nil, err
	}
	return func() {
		g.process.Release(1)
		endTurn()
	}, nil
}

// compileBlueprint is the canonical Blueprint intake boundary: every manifest
// a caller sends, Git holds or a Blueprint stored compiles here, as the
// Blueprint with suffix manages it. It returns the normalized resource view
// every downstream adapter requires, with source locations, or err when ctx
// ended before the compile's turn. The gate is held for the compile alone,
// which calls nothing that could wait for it again. The services a compile
// declares have resource names of their own, but which live services they are is
// compileBlueprintIn's to find.
func (s *Service) compileBlueprint(ctx context.Context, manifest, suffix string) (source *BlueprintSource, ir BlueprintIR, problems []BlueprintSourceProblem, err error) {
	if len(manifest) > blueprintSmallManifest || strings.Contains(manifest, "&") {
		leave, err := blueprintCompiles.enter(ctx, s.resolveTenantID(ctx))
		if err != nil {
			return nil, BlueprintIR{}, nil, err
		}
		defer leave()
	}
	source, ir, problems = compileBlueprintIRFor(manifest, suffix)
	return source, ir, problems, nil
}

// compileBlueprintIn is compileBlueprint for a file read against snap's
// workspace, as Blueprint blueprintID's ("" for none yet): each service it
// declares has the resource name of the live service it is
// (nameBlueprintServices). Everything that then looks a service up by name in
// that workspace compiles this way.
func (s *Service) compileBlueprintIn(ctx context.Context, manifest, suffix, blueprintID string, snap *workspaceSnapshot) (*BlueprintSource, BlueprintIR, []BlueprintSourceProblem, error) {
	source, ir, problems, err := s.compileBlueprint(ctx, manifest, suffix)
	if err != nil || len(problems) > 0 {
		return source, ir, problems, err
	}
	return source, ir, nil, s.nameBlueprintServices(ctx, source, &ir, blueprintID, snap)
}
