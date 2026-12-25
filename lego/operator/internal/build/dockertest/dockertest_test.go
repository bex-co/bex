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

package dockertest

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

func TestIsolateDropsTheCredentialsAndKeepsTheRest(t *testing.T) {
	config := t.TempDir()
	if err := os.WriteFile(filepath.Join(config, "config.json"), []byte(
		`{"auths":{"r.example":{"auth":"x"}},"credsStore":"standin","credHelpers":{"ghcr.io":"standin"},"currentContext":"elsewhere"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DOCKER_CONFIG", config)
	t.Setenv("TMPDIR", t.TempDir())
	t.Chdir("..") // a caller's directory

	Isolate()

	raw, err := os.ReadFile(filepath.Join(os.Getenv("DOCKER_CONFIG"), "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	// An auths entry, or the CLI falls back to the platform's own store.
	want := map[string]any{"auths": map[string]any{"bex-anonymous.invalid": map[string]any{}}, "currentContext": "elsewhere"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("isolated config = %s, want %v", raw, want)
	}
}

// runsDocker is a docker command that can pull, in a test's Go source.
var runsDocker = regexp.MustCompile(`exec\.Command(Context)?\([^"\n]*"docker"|"docker", "(build|create|pull|run)"`)

func TestEveryPackageWhoseTestsRunDockerIsolatesIt(t *testing.T) {
	runs, isolates := map[string]string{}, map[string]bool{}
	module := filepath.Join("..", "..", "..")
	err := filepath.WalkDir(module, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || !strings.HasSuffix(path, "_test.go") {
			return err
		}
		source, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if runsDocker.Match(source) {
			runs[filepath.Dir(path)] = path
		}
		if regexp.MustCompile(`(?m)^\tdockertest\.Isolate\(\)$`).Match(source) {
			isolates[filepath.Dir(path)] = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) == 0 {
		t.Error("found no test that runs docker")
	}
	for dir, path := range runs {
		if !isolates[dir] {
			t.Errorf("%s runs docker, but no TestMain in %s calls dockertest.Isolate: its pulls can open a password dialog", path, dir)
		}
		if _, err := os.Stat(filepath.Join(dir, script)); err != nil {
			t.Errorf("Isolate finds no isolation script from %s: %v", dir, err)
		}
	}
}
