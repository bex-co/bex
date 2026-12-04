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

package environments

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// requireLastEnvironment fails unless err is the 409 LAST_ENVIRONMENT refusal
// carrying the words Render's dashboard matches.
func requireLastEnvironment(t *testing.T, what string, err error) {
	t.Helper()
	var coded *core.CodedError
	if !errors.Is(err, core.ErrConflict) || !errors.As(err, &coded) || coded.Code != codeLastEnvironment {
		t.Fatalf("%s = %v, want 409 %s", what, err, codeLastEnvironment)
	}
	if !strings.Contains(err.Error(), "project contains only this environment") {
		t.Fatalf("%s message %q lacks Render's words", what, err.Error())
	}
}

// w1/181: Render's projects require at least one environment, and its server
// refuses deleting the only one. The cascading delete (GraphQL, MCP) and
// Render's REST delete refuse it before anything is deleted, and record no
// allowed row; with a second environment the first goes, and the second is
// then the only one.
func TestDeleteRefusesAProjectsOnlyEnvironment(t *testing.T) {
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	svc, _ := newServiceWithClient(st, sampleApp("web"))
	del := &recordingServiceDeleter{}
	svc.Services = del
	sink := &recordingSink{}
	svc.Audit = sink
	production, err := svc.Create(ctxAs("user-a"), "prj-1", "production")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetServices(ctxAs("user-a"), production.ID, []string{"web"}); err != nil {
		t.Fatal(err)
	}

	sink.events = nil
	requireLastEnvironment(t, "Delete of the only environment", svc.Delete(ctxAs("user-a"), production.ID))
	requireLastEnvironment(t, "DeleteIfEmpty of the only, occupied environment", svc.DeleteIfEmpty(ctxAs("user-a"), production.ID))
	if len(del.deleted) != 0 {
		t.Fatalf("a refused delete deleted services %v", del.deleted)
	}
	for _, ev := range sink.events {
		if ev.Outcome == core.AuditAllowed {
			t.Errorf("a refused delete recorded %+v", ev)
		}
	}
	if got, err := svc.Get(ctxAs("user-a"), production.ID); err != nil || len(got.ServiceIDs) != 1 {
		t.Fatalf("the refused environment = %+v, %v; want it with its service", got, err)
	}

	if _, err := svc.SetServices(ctxAs("user-a"), production.ID, nil); err != nil {
		t.Fatal(err)
	}
	requireLastEnvironment(t, "DeleteIfEmpty of the only, empty environment", svc.DeleteIfEmpty(ctxAs("user-a"), production.ID))

	staging, err := svc.Create(ctxAs("user-a"), "prj-1", "staging")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteIfEmpty(ctxAs("user-a"), production.ID); err != nil {
		t.Fatalf("DeleteIfEmpty with a second environment: %v", err)
	}
	requireLastEnvironment(t, "Delete of the environment left", svc.Delete(ctxAs("user-a"), staging.ID))
}

// lastEnvironmentRaceStore lists the project's other environment, as the
// preflight read it, while its delete refuses as the PG store does once a
// concurrent delete removed that other one first.
type lastEnvironmentRaceStore struct{ *fakeStore }

func (s lastEnvironmentRaceStore) DeleteEnvironment(context.Context, string) error {
	return store.ErrLastEnvironment
}

func TestDeleteMapsTheStoresLastEnvironmentRefusal(t *testing.T) {
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	st.addSibling("prj-1")
	svc := newService(lastEnvironmentRaceStore{st})
	e, err := svc.Create(ctxAs("user-a"), "prj-1", "staging")
	if err != nil {
		t.Fatal(err)
	}
	for name, del := range map[string]func(context.Context, string) error{"Delete": svc.Delete, "DeleteIfEmpty": svc.DeleteIfEmpty} {
		requireLastEnvironment(t, fmt.Sprintf("%s refused by the store", name), del(ctxAs("user-a"), e.ID))
	}
}
