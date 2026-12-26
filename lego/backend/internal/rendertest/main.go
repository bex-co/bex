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

package rendertest

import (
	"encoding/json"
	"flag"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// RunSuite is a validating suite's TestMain: it runs the package, then fails a
// passing full run in which one of suite's Allowlist entries excused no
// response. That divergence is gone, and its entry must go too, or it would
// silently excuse the next regression at the same pointer. The tally is only
// complete when every test ran with its dependencies — a full run (no -run or
// -skip) against the real test Postgres, which CI's backend job and /land
// provide — so other runs skip the check. Where testdb split the suite into
// parts, the last part to pass checks what they all tallied.
func RunSuite(m *testing.M, suite string) int {
	code := m.Run()
	if code != 0 {
		return code
	}
	if dir := os.Getenv(testenv.PartDirEnv); dir != "" {
		var err error
		if partsJoined, err = joinParts(dir, os.Getenv(testenv.PartsEnv)); err != nil {
			fmt.Fprintf(os.Stderr, "FAIL: join the suite's parts: %v\n", err)
			return 1
		}
	}
	if !fullRun() {
		return 0
	}
	if stale := Unexercised(suite); len(stale) > 0 {
		fmt.Fprintf(os.Stderr, "FAIL: %d rendertest.Allowlist entries for %s matched no response in a full run; bex now conforms there, so remove them (and lower allowlistSize):\n  %s\n",
			len(stale), suite, strings.Join(stale, "\n  "))
		return 1
	}
	return 0
}

// partsJoined says this process holds the tally of every part of its suite.
var partsJoined bool

// partTally is what one part of a split suite leaves for the others.
type partTally struct {
	Validated map[string]map[int]bool
	Hits      map[string]bool
}

// joinParts leaves this part's tally in dir and, once all the parts have left
// theirs, adds them to its own and reports true. A part leaves its tally whole
// and before it counts them, so the last one always finds them all.
func joinParts(dir, parts string) (bool, error) {
	want, err := strconv.Atoi(parts)
	if err != nil {
		return false, fmt.Errorf("%s: %w", testenv.PartsEnv, err)
	}
	hitsMu.Lock()
	own := partTally{Validated: ValidatedStatuses(), Hits: maps.Clone(hits)}
	hitsMu.Unlock()
	b, err := json.Marshal(own)
	if err != nil {
		return false, err
	}
	name := filepath.Join(dir, fmt.Sprintf("%d.json", os.Getpid()))
	if err := os.WriteFile(name+".tmp", b, 0o600); err != nil {
		return false, err
	}
	if err := os.Rename(name+".tmp", name); err != nil {
		return false, err
	}
	names, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil || len(names) < want {
		return false, err
	}
	for _, name := range names {
		b, err := os.ReadFile(name)
		if err != nil {
			return false, err
		}
		var part partTally
		if err := json.Unmarshal(b, &part); err != nil {
			return false, fmt.Errorf("%s: %w", name, err)
		}
		for op, statuses := range part.Validated {
			for status := range statuses {
				recordValidated(op, status)
			}
		}
		hitsMu.Lock()
		maps.Copy(hits, part.Hits)
		hitsMu.Unlock()
	}
	return true, nil
}

// FullPackageRun reports whether this test binary is executing the whole
// package, without -run or -skip filtering and not -list alone, or holds the
// tally of every part of a run testdb split.
func FullPackageRun() bool {
	if partsJoined {
		return true
	}
	for _, name := range []string{"test.run", "test.skip", "test.list"} {
		if f := flag.Lookup(name); f != nil && f.Value.String() != "" {
			return false
		}
	}
	return true
}

func fullRun() bool {
	if !FullPackageRun() {
		return false
	}
	return os.Getenv(testenv.RequireEnv) == "1" || os.Getenv("BEX_TEST_DB_URI") != ""
}
