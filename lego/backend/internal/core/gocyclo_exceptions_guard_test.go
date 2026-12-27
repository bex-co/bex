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
package core

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// gocycloCeiling is the most a backend function may score before `make lint`
// refuses it (w7/m1094).
const gocycloCeiling = 50

// TestGocycloCeilingHolds fails when the backend's lint config stops enabling
// gocyclo or lets a function score above gocycloCeiling.
func TestGocycloCeilingHolds(t *testing.T) {
	raw, err := os.ReadFile("../../.golangci.yml")
	if err != nil {
		t.Fatal(err)
	}
	config := string(raw)
	if !regexp.MustCompile(`(?m)^\s+- gocyclo$`).MatchString(config) {
		t.Fatal(".golangci.yml does not enable gocyclo")
	}
	m := regexp.MustCompile(`(?m)^\s+gocyclo:\n\s+min-complexity: (\d+)$`).FindStringSubmatch(config)
	if m == nil {
		t.Fatal(".golangci.yml sets no gocyclo min-complexity")
	}
	if n, _ := strconv.Atoi(m[1]); n > gocycloCeiling {
		t.Errorf(".golangci.yml lets a function reach %d; the ceiling is %d", n, gocycloCeiling)
	}
}

// TestGocycloExceptionsNameTheirItem fails when a production function lifts
// the ceiling with `//nolint:gocyclo` and no board item in its reason. The
// directive lifts the cap entirely, so a function under one can grow without
// bound unless an item answers for it: the one that will split it, or the one
// that decided it stays.
func TestGocycloExceptionsNameTheirItem(t *testing.T) {
	directive := regexp.MustCompile(`//nolint:[a-z,]*\bgocyclo\b`)
	item := regexp.MustCompile(`\bw\d+(-routine)?/(m\d+|\d+)\b`)
	root := "../.."
	walkedMain := false
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		walkedMain = walkedMain || filepath.ToSlash(rel) == "cmd/api/main.go"
		lines := strings.Split(string(raw), "\n")
		for i, line := range lines {
			loc := directive.FindStringIndex(line)
			if loc == nil {
				continue
			}
			_, reason, ok := strings.Cut(line[loc[1]:], "//")
			if !ok || !item.MatchString(reason) {
				t.Errorf("%s:%d: //nolint:gocyclo names no board item (wN/mN) that will split it or decided it stays", filepath.ToSlash(rel), i+1)
			}
			if i+1 >= len(lines) || !strings.HasPrefix(lines[i+1], "func ") {
				t.Errorf("%s:%d: //nolint:gocyclo is not on the line above a function declaration", filepath.ToSlash(rel), i+1)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !walkedMain {
		t.Fatal("the walk never reached cmd/api/main.go; it missed the module")
	}
}
