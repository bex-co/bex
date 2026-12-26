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

package envgroups

import (
	"errors"
	"maps"
	"strconv"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/secrets"
)

// w22/m1210: a Blueprint plan asks GroupCreatesFit how many of the groups a
// file creates fit under the workspace's group limit, so a file whose groups
// fit one at a time and not together is refused before the sync's first
// write, with the refusal the apply gives the first past the limit.
func TestGroupCreatesFitCountsTheFilesGroupsTogether(t *testing.T) {
	svc := newService(newFakeStore())
	svc.MaxEnvGroups = 3
	ctx := testCtx()
	if _, err := svc.ApplyEnvGroup(ctx, "kept", nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	fit := GroupCreatesFit(svc)
	if fits, err := fit(ctx, 2); err != nil || fits != 2 {
		t.Fatalf("two creates beside one group = %d, %v; want both fit", fits, err)
	}
	fits, err := fit(ctx, 3)
	var coded *core.CodedError
	if fits != 2 || !errors.As(err, &coded) || coded.Code != "ENV_GROUP_LIMIT" || !errors.Is(err, core.ErrConflict) {
		t.Fatalf("three creates beside one group = %d, %v; want two fit and ENV_GROUP_LIMIT", fits, err)
	}
	if rows, _ := svc.Groups.ListEnvGroups(ctx, core.DefaultTenant); len(rows) != 1 {
		t.Fatalf("the question created groups: %d rows", len(rows))
	}
	for _, name := range []string{"a", "b"} {
		if _, err := svc.ApplyEnvGroup(ctx, name, nil, nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	if _, applied := svc.ApplyEnvGroup(ctx, "c", nil, nil, nil); applied == nil || applied.Error() != err.Error() {
		t.Errorf("the apply's refusal of the third = %v, want the plan's %v", applied, err)
	}
	unlimited := newService(newFakeStore())
	if fits, err := GroupCreatesFit(unlimited)(ctx, 500); err != nil || fits != 500 {
		t.Errorf("no limit = %d, %v; want every create to fit", fits, err)
	}
}

// w22/m1210: GroupWritesOwed refuses a write the group's variable limits
// refuse once merged with the variables it keeps, as ApplyEnvGroup does, and
// the refusal names counts, never a value.
func TestGroupWritesOwedRefusesWritesPastTheGroupsLimitsOnceMerged(t *testing.T) {
	st := newFakeStore()
	svc := newService(st)
	ctx := testCtx()
	full := map[string]string{}
	for i := range 500 {
		full["KEY_"+strconv.Itoa(i)] = "kept-value-" + strconv.Itoa(i)
	}
	if _, err := svc.ApplyEnvGroup(ctx, "full", full, nil, nil); err != nil {
		t.Fatal(err)
	}
	stored := maps.Clone(st.m[st.key(ctx, envPath(idNamed(ctx, svc, "full")))])
	owed := GroupWritesOwed(svc)
	if got, err := owed(ctx, "full", map[string]string{"KEY_0": "changed"}, nil); err != nil || !got {
		t.Errorf("a changed value within the limits = %v, %v; want a write owed", got, err)
	}
	extra := map[string]string{"ONE_MORE": "declared-value"}
	_, err := owed(ctx, "full", extra, nil)
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != secrets.EnvVarLimitCode || !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("a variable past the limit = %v, want ENVIRONMENT_VARIABLE_LIMIT", err)
	}
	if strings.Contains(err.Error(), "kept-value") || strings.Contains(err.Error(), "declared-value") {
		t.Errorf("the refusal shows a value: %v", err)
	}
	if _, applied := svc.ApplyEnvGroup(ctx, "full", extra, nil, nil); applied == nil || applied.Error() != err.Error() {
		t.Errorf("the apply's refusal = %v, want the plan's %v", applied, err)
	}
	if after := st.m[st.key(ctx, envPath(idNamed(ctx, svc, "full")))]; !maps.Equal(after, stored) {
		t.Fatal("the question or the refused apply wrote the group")
	}
}
