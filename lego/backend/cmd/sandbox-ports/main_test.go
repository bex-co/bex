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
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/sandboxports"
)

// The ceiling's variable is optional, and a value that would admit nothing
// or that does not parse stops the edge at start rather than serving 503s.
func TestMaxOpenFromEnv(t *testing.T) {
	for v, want := range map[string]int{"": sandboxports.DefaultMaxOpen, "  ": sandboxports.DefaultMaxOpen, "8": 8, " 4096 ": 4096} {
		if got, err := maxOpenFromEnv(v); err != nil || got != want {
			t.Errorf("maxOpenFromEnv(%q) = %d, %v; want %d", v, got, err, want)
		}
	}
	for _, v := range []string{"0", "-1", "lots", "4k", "1.5"} {
		if _, err := maxOpenFromEnv(v); err == nil {
			t.Errorf("maxOpenFromEnv(%q): want an error", v)
		}
	}
}
