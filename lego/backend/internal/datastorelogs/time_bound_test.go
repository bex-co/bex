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

package datastorelogs

import (
	"errors"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// w2/m1010: Resolve reads a raw bound sent "" as present and refuses it.
func TestResolveRefusesABoundSentEmpty(t *testing.T) {
	empty, bad, ok := "", "yesterday", "2026-07-05T00:00:00Z"
	for _, q := range []Query{{StartTimeRaw: &empty}, {EndTimeRaw: &empty}, {StartTimeRaw: &bad}} {
		if err := q.Resolve(); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("Resolve(%+v) = %v, want a bad request", q, err)
		}
	}
	for _, q := range []Query{{}, {StartTimeRaw: &ok}} {
		if err := q.Resolve(); err != nil {
			t.Errorf("Resolve(%+v) = %v, want nil", q, err)
		}
	}
}
