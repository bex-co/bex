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

package registrycreds

import (
	"context"
	"errors"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

type everyRelation struct{}

func (everyRelation) Check(context.Context, string, string, string) (bool, error) { return true, nil }

type auditRows struct{ events []core.AuditEvent }

func (a *auditRows) Record(_ context.Context, ev core.AuditEvent) error {
	a.events = append(a.events, ev)
	return nil
}

// Registry credential writes stay in the write class (ADR012 § 7): an app an
// Admin connected with bex.write stores, rotates and deletes one, each write
// is recorded under that app, and one a service uses cannot be deleted. An app
// with bex.read alone changes nothing.
func TestAConnectedAppManagesRegistryCredentialsWithWrite(t *testing.T) {
	app := func(scopes string) context.Context {
		return core.WithIdentity(context.Background(), core.Identity{
			Subject: "admin", Method: core.MethodOAuth2, ClientID: "claude", Human: true, CanonicalScopes: scopes,
		})
	}
	write, read := app(core.ScopeRead+" "+core.ScopeWrite), app(core.ScopeRead)
	svc, st, kv := newTestService()
	sink := &auditRows{}
	svc.Authz, svc.Audit, svc.PlatformClients = everyRelation{}, sink, coretest.PlatformClients{}

	created, err := svc.Create(write, CreateRequest{Host: "ghcr.io", Username: "alice", Secret: "one"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	path := secretPath(created.OwnerID, created.ID)

	rotated := "two"
	for name, call := range map[string]func() error{
		"Create": func() error {
			_, err := svc.Create(read, CreateRequest{Host: "docker.io", Username: "bob", Secret: "three"})
			return err
		},
		"Update": func() error {
			_, err := svc.Update(read, created.ID, UpdateRequest{Secret: &rotated})
			return err
		},
		"Delete": func() error { return svc.Delete(read, created.ID) },
	} {
		if err := call(); !errors.Is(err, core.ErrForbidden) {
			t.Errorf("%s with bex.read alone = %v, want ErrForbidden", name, err)
		}
	}
	if len(st.rows) != 1 || len(kv.m) != 1 || kv.m[path]["password"] != "one" {
		t.Fatalf("a read token changed the stores: %d rows, %d secrets", len(st.rows), len(kv.m))
	}

	sink.events = nil
	if _, err := svc.Update(write, created.ID, UpdateRequest{Secret: &rotated}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if kv.m[path]["password"] != rotated {
		t.Error("Update did not rotate the stored token")
	}

	bound := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"},
		Spec:       appv1alpha1.AppSpec{RegistryCredentialID: &created.ID},
	}
	if err := svc.Client.Create(write, bound); err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(write, created.ID); !errors.Is(err, core.ErrConflict) {
		t.Errorf("Delete while a service uses it = %v, want ErrConflict", err)
	}
	if err := svc.Client.Delete(write, bound); err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(write, created.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if len(st.rows) != 0 || len(kv.m) != 0 {
		t.Errorf("Delete left %d rows and %d secrets", len(st.rows), len(kv.m))
	}

	recorded := map[string]bool{}
	for _, ev := range sink.events {
		if ev.OAuthClientID != "claude" {
			t.Errorf("%s recorded client %q, want claude", ev.Verb, ev.OAuthClientID)
		}
		recorded[ev.Verb] = true
	}
	for _, verb := range []string{"registrycreds.Update", "registrycreds.Delete"} {
		if !recorded[verb] {
			t.Errorf("no audit row for %s", verb)
		}
	}
}
