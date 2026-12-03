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

// Command plugins regenerates bex's agent plugins (Claude Code, Codex,
// Cursor, Pi) and the repository files that list them from the skills pack
// (w4/m631, w4/m745). Run it from lego/cli after changing the pack or a
// plugin's files under internal/skills/packgen: go run ./hack/plugins.
//
// With -pi-package DIR -pi-source SOURCE it regenerates nothing and writes
// the checkout's Pi package into DIR as a source of its own holds it, a
// repository or an npm package that `pi install SOURCE` fetches (w4/785).
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/bex-co/bex/lego/cli/internal/skills/packgen"
)

func main() {
	piPackage := flag.String("pi-package", "", "write the Pi package into this empty directory instead of regenerating")
	piSource := flag.String("pi-source", "", "with -pi-package, what pi install takes: https://github.com/<owner>/<repo> or npm:<name>")
	flag.Parse()
	var err error
	switch {
	case *piPackage != "":
		err = packgen.GeneratePiPackage("../..", *piPackage, *piSource)
	case *piSource != "":
		err = errors.New("-pi-source needs -pi-package")
	default:
		err = packgen.GeneratePlugins("internal/skills/pack", "../..")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "plugins:", err)
		os.Exit(1)
	}
}
