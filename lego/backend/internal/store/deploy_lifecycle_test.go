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

package store

import (
	"strings"
	"testing"
)

func TestDeployStatusVocabularyAndTransitionTable(t *testing.T) {
	want := []string{
		DeployCreated,
		DeployQueued,
		DeployBuildInProgress,
		DeployBuildFailed,
		DeployPreDeployInProgress,
		DeployPreDeployFailed,
		DeployUpdateInProgress,
		DeployUpdateFailed,
		DeployLive,
		DeployDeactivated,
		DeployCanceled,
	}
	got := DeployStatuses()
	if len(got) != len(want) {
		t.Fatalf("DeployStatuses = %v, want all eleven statuses", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("DeployStatuses[%d] = %q, want %q", i, got[i], want[i])
		}
	}

	valid := [][2]string{
		{DeployCreated, DeployQueued},
		{DeployQueued, DeployBuildInProgress},
		{DeployBuildInProgress, DeployPreDeployInProgress},
		{DeployPreDeployInProgress, DeployUpdateInProgress},
		{DeployUpdateInProgress, DeployLive},
		{DeployLive, DeployDeactivated},
		// Sampling may skip unobserved phases.
		{DeployCreated, DeployLive},
		{DeployQueued, DeployBuildFailed},
		{DeployBuildInProgress, DeployPreDeployFailed},
		{DeployCreated, DeployUpdateFailed},
		{DeployCreated, DeployCanceled},
		// A static site's publish step fails the build (w4/515).
		{DeployUpdateInProgress, DeployBuildFailed},
	}
	for _, edge := range valid {
		if !CanTransitionDeploy(edge[0], edge[1]) {
			t.Errorf("expected legal transition %s -> %s", edge[0], edge[1])
		}
	}

	invalid := [][2]string{
		{DeployQueued, DeployCreated},
		{DeployBuildInProgress, DeployQueued},
		{DeployUpdateInProgress, DeployBuildInProgress},
		{DeployBuildFailed, DeployUpdateInProgress},
		{DeployPreDeployFailed, DeployLive},
		{DeployUpdateFailed, DeployLive},
		{DeployCanceled, DeployLive},
		{DeployDeactivated, DeployLive},
		{DeployLive, DeployUpdateFailed},
		{DeployLive, DeployLive},
	}
	for _, edge := range invalid {
		if CanTransitionDeploy(edge[0], edge[1]) {
			t.Errorf("unexpected legal transition %s -> %s", edge[0], edge[1])
		}
	}
}

// TestDeployStatusStampingSplit is w6/m123 + w4/m156: a terminal status can be
// reached by a forward skip straight from created/queued, so its transition
// time is not the moment work began — only in-progress transitions may stamp
// started_at from the clock. Live is terminal too: a first observation at live
// used to stamp the live observation as the start of an image rollout whose
// container had been serving for 13 seconds. DeployStatusStartsExecution keeps
// answering the separate question "did work begin at all", which the build
// facts rely on.
func TestDeployStatusStampingSplit(t *testing.T) {
	for _, s := range []string{DeployBuildInProgress, DeployPreDeployInProgress, DeployUpdateInProgress} {
		if !DeployStatusStampsDispatch(s) {
			t.Errorf("%s must stamp started_at from the clock", s)
		}
	}
	for _, s := range []string{DeployCreated, DeployQueued, DeployLive, DeployCanceled, DeployDeactivated,
		DeployBuildFailed, DeployPreDeployFailed, DeployUpdateFailed} {
		if DeployStatusStampsDispatch(s) {
			t.Errorf("%s must not stamp started_at from the clock", s)
		}
	}
	for _, s := range []string{DeployBuildFailed, DeployPreDeployFailed, DeployUpdateFailed} {
		if !DeployStatusStartsExecution(s) || !DeployFailureStatus(s) {
			t.Errorf("%s must both start execution and classify as a failure", s)
		}
	}
	if DeployFailureStatus(DeployCanceled) || DeployFailureStatus(DeployLive) {
		t.Error("canceled/live are not failure statuses")
	}
	if !DeployStatusStartsExecution(DeployLive) {
		t.Error("live still means work happened, even when its start is unknown")
	}
}

// w4/519 + w34-routine/157: a keyset cursor Postgres text cannot hold is an
// empty page, never a bind (which raised SQLSTATE 22021 as a server fault on
// every keyset list), an empty scopeWhere fails closed, and a valid cursor
// subquery always embeds the caller's scope predicate.
func TestPageKeysetNeverBindsUnbindableCursor(t *testing.T) {
	for _, cursor := range []string{"\x00", "a\xffb"} {
		q, args := pageKeyset("SELECT 1 FROM t WHERE w = $1", []any{"ws"}, "t", "at", "w = $1", cursor, 10, false)
		if !strings.Contains(q, "AND false") || len(args) != 2 {
			t.Fatalf("cursor %q => %q %v, want an empty page and no cursor bind", cursor, q, args)
		}
	}
	for _, emptyScope := range []string{"", "   \t\n "} {
		for _, cursor := range []string{"", "evt-1"} {
			q, args := pageKeyset("SELECT 1 FROM t WHERE w = $1", []any{"ws"}, "t", "at", emptyScope, cursor, 10, false)
			if !strings.Contains(q, "AND false") || len(args) != 2 {
				t.Fatalf("empty scope %q cursor %q => %q %v, want fail-closed AND false without cursor bind", emptyScope, cursor, q, args)
			}
		}
	}
	q, args := pageKeyset("SELECT 1 FROM t WHERE w = $1", []any{"ws"}, "t", "at", "w = $1", "evt-1", 10, false)
	if strings.Contains(q, "AND false") || len(args) != 3 || !strings.Contains(q, "WHERE id = $2 AND (w = $1)") {
		t.Fatalf("real cursor => %q %v, want scoped cursor subquery", q, args)
	}
}
