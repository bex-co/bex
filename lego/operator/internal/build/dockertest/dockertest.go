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

// Package dockertest keeps the operator's tests that run docker from asking
// the caller's credential store for a login: the docker CLI asks it before
// every pull, a public image too, and on a Mac that can open a password dialog
// (scripts/lib/helm-isolated.sh). It sits under internal/build because
// native-common-image.yml checks that tree out and not its siblings.
package dockertest

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"strings"
)

// script is the shell scripts' isolation, from the package directory (an
// internal/<name>) go test runs a test binary in.
const script = "../../../../scripts/lib/helm-isolated.sh"

// Isolate points this process's docker, and its children's, at the caller's
// Docker config without its credentials. A package whose tests run docker
// calls it in TestMain. Every image they pull is public.
func Isolate() {
	if _, err := os.Stat(script); errors.Is(err, fs.ErrNotExist) {
		return // native-common-image.yml's partial checkout; a runner has no such dialog
	}
	isolate := exec.Command("bash", "-c", `. "$1" && docker_isolated_dir`, "bash", script)
	isolate.Stderr = os.Stderr
	out, err := isolate.Output()
	if err == nil {
		err = os.Setenv("DOCKER_CONFIG", strings.TrimSpace(string(out)))
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "isolate docker: %v\n", err)
		os.Exit(1)
	}
}
