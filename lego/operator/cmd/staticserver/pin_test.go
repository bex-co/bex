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
	"slices"
	"testing"

	"github.com/bex-co/bex/lego/operator/internal/pintest"
)

// staticServerBexPackages are the bex packages /staticserver may link. The
// deploy keeps the static server's image while /staticserver is byte-identical
// (scripts/ops/operator-pins.sh), and an edit to any of these changes it, so
// each one rolls both replicas and empties their caches (w37/m1136): add one
// only when the static server cannot serve without it.
var staticServerBexPackages = []string{
	"github.com/bex-co/bex/lego/operator/internal/appwatch",
	"github.com/bex-co/bex/lego/operator/internal/byterange",
	"github.com/bex-co/bex/lego/operator/internal/cachepolicy",
	"github.com/bex-co/bex/lego/operator/internal/edgetypes",
	"github.com/bex-co/bex/lego/operator/internal/hostingdomain",
	"github.com/bex-co/bex/lego/operator/internal/identity",
	"github.com/bex-co/bex/lego/operator/internal/notserving",
	"github.com/bex-co/bex/lego/operator/internal/staticmanifest",
	"github.com/bex-co/bex/lego/operator/internal/staticserver",
	"github.com/bex-co/bex/lego/types/env",
	"github.com/bex-co/bex/lego/types/netutil",
	"github.com/bex-co/bex/lego/types/routepattern",
}

// TestAnUnrelatedEditLeavesTheStaticServerByteIdentical (w37/m1136): the
// static server reads App through its own view (internal/staticserver) and
// Render's cache rules from cachepolicy, so it links neither
// lego/types/v1alpha1 nor the web services' edge cache. A field added to a CRD
// and a change to edgecache then leave /staticserver byte-identical, and the
// deploy keeps its pin (operator-pins.sh logs "kept"). Of the 35 production
// deploys from 2026-12-08 to 2026-12-22, 24 edited a package /staticserver
// linked then, most of them lego/types/v1alpha1, and at most 9 one it links
// now. An edit to the view still changes the binary, so it reaches the
// replicas with their next roll.
func TestAnUnrelatedEditLeavesTheStaticServerByteIdentical(t *testing.T) {
	t.Parallel()
	const command = "./cmd/staticserver"
	b := pintest.NewBuilder(t, filepath.Join("..", ".."), command)
	for _, dep := range b.Links(command) {
		if !slices.Contains(staticServerBexPackages, dep) {
			t.Errorf("%s links %s: each edit there would roll both replicas and empty their caches (w37/m1136)", command, dep)
		}
	}

	field := "\tSyntheticW37M1136 string `json:\"syntheticW37M1136,omitempty\"`\n"
	types := b.PackageDir("github.com/bex-co/bex/lego/types/v1alpha1")
	edge := b.PackageDir("github.com/bex-co/bex/lego/operator/internal/edgecache")
	view := b.PackageDir("github.com/bex-co/bex/lego/operator/internal/staticserver")
	unrelated := b.Overlay("unrelated", map[string][][2]string{
		filepath.Join(types, "app_types.go"):      {{"type AppSpec struct {\n", "type AppSpec struct {\n" + field}},
		filepath.Join(types, "keyvalue_types.go"): {{"type KeyValueSpec struct {\n", "type KeyValueSpec struct {\n" + field}},
		filepath.Join(edge, "edgecache.go"):       {{"\nfunc New(", "\nfunc syntheticW37M1136() {}\n\nfunc New("}},
	})
	served := b.Overlay("served", map[string][][2]string{
		filepath.Join(view, "crd.go"): {{"type AppStatus struct {\n", "type AppStatus struct {\n" + field}},
	})
	before := b.Build("before", "")["staticserver"]
	if after := b.Build("unrelated", unrelated)["staticserver"]; after != before {
		t.Errorf("/staticserver changed with a CRD field and an edge-cache edit it does not read (%x → %x): "+
			"the deploy would move its pin", before, after)
	}
	if b.Build("served", served)["staticserver"] == before {
		t.Error("/staticserver did not change with a field of its own view: " +
			"the check above would pass whatever the binary links")
	}
}
