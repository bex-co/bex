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
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// CI's setup-go installs the Go that go.mod's go line names (a toolchain line
// would win over it), and lego/Dockerfile builds the binaries with its golang
// image. They must name one release, or CI tests a Go production does not run:
// Go 1.26.0 read any number of ranges, so CI stayed green while the image's
// 1.26.11 answered more than 200 with the whole body (w6/217). A lower go line
// also lets a Go that refuses main.go's setting build the server. bex-api's
// copy of this check is in lego/backend/cmd/api.
func TestTheModuleIsTestedOnTheGoTheImageBuildsItWith(t *testing.T) {
	dockerfile, err := os.ReadFile(filepath.Join("..", "..", "..", "Dockerfile"))
	if err != nil {
		t.Fatal(err)
	}
	gomod, err := os.ReadFile(filepath.Join("..", "..", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	image := regexp.MustCompile(`(?m)^FROM\s.*\bgolang:(\S+)@sha256:`).FindSubmatch(dockerfile)
	if image == nil {
		t.Fatal("lego/Dockerfile has no digest-pinned golang builder image")
	}
	release := regexp.MustCompile(`^(\d+\.\d+\.\d+)(-\S+)?$`).FindSubmatch(image[1])
	if release == nil {
		t.Fatalf("lego/Dockerfile's builder tag golang:%s names no Go release such as 1.26.11", image[1])
	}
	want := string(release[1])
	directive := func(name string) string {
		if m := regexp.MustCompile(`(?m)^` + name + ` (\S+)\s*$`).FindSubmatch(gomod); m != nil {
			return string(m[1])
		}
		return ""
	}
	if got := directive("go"); got != want {
		t.Errorf("lego/operator/go.mod says go %q, lego/Dockerfile builds with Go %s: set `go %s`, which CI installs",
			got, want, want)
	}
	if got := directive("toolchain"); got != "" && got != "go"+want {
		t.Errorf("lego/operator/go.mod names toolchain %s, which CI installs over its go line: drop it", got)
	}
}
