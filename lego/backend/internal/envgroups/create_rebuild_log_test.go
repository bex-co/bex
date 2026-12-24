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
	"bytes"
	"context"
	"errors"
	"log"
	"slices"
	"strings"
	"testing"
)

// w37/m1145: this line went through controller-runtime's logger, which
// bex-api never set, so it was dropped. A linked service whose rebuild the
// create could not start is named pending and in bex-api's own log.
func TestACreateLogsALinkedServiceWhoseRebuildWasRefused(t *testing.T) {
	svc := newService(newFakeStore(), repoApp("on", true))
	svc.RebuildService = func(context.Context, string) (string, error) {
		return "", errors.New("a deploy is already queued")
	}
	var logged bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&logged)
	group, err := svc.CreateEnvGroup(testCtx(), CreateEnvGroupRequest{Name: "shared", ServiceIDs: []string{"on"}})
	log.SetOutput(previous)
	if err != nil {
		t.Fatalf("create group: %v", err)
	}
	if !slices.Equal(group.PendingServiceIDs, []string{"on"}) {
		t.Fatalf("pendingServiceIds = %v, want [on]", group.PendingServiceIDs)
	}
	want := "envgroups: create of " + group.ID + ": linked service on's rebuild was refused, so its link waits for its next deploy: a deploy is already queued"
	if !strings.Contains(logged.String(), want) {
		t.Fatalf("bex-api's log = %q, want a line with %q", logged.String(), want)
	}
}
