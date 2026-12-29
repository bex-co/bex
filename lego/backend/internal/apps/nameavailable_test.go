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

package apps

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func TestNameAvailable_FreeNameNoSuggestion(t *testing.T) {
	svc, _ := newTenantService(fakeWorkspace{"identity-a": "tea-a"}, tenantApp("web", "tea-a"))
	ctx := ctxAs("identity-a")

	got, err := svc.NameAvailable(ctx, "api")
	if err != nil {
		t.Fatalf("NameAvailable: %v", err)
	}
	if !got.Available || got.Suggestion != "" {
		t.Errorf("free name = %+v, want available with no suggestion", got)
	}
}

func TestNameAvailable_TakenSuggestsFirstFreeSuffix(t *testing.T) {
	svc, _ := newTenantService(fakeWorkspace{"identity-a": "tea-a"}, tenantApp("beancount-cms-v2", "tea-a"))
	ctx := ctxAs("identity-a")

	got, err := svc.NameAvailable(ctx, "beancount-cms-v2")
	if err != nil {
		t.Fatalf("NameAvailable: %v", err)
	}
	if got.Available || got.Suggestion != "beancount-cms-v2-1" {
		t.Errorf("taken name = %+v, want unavailable with suggestion beancount-cms-v2-1", got)
	}
}

// w2/m361: a deleted service's name is free while its teardown finishes, as
// on Render.
func TestNameAvailable_DeletedServiceNameIsFree(t *testing.T) {
	held := tenantApp("web", "tea-a")
	held.Finalizers = []string{"app.bex.co/finalizer"}
	svc, cl := newTenantService(fakeWorkspace{"identity-a": "tea-a"}, held)
	if err := cl.Delete(context.Background(), held); err != nil {
		t.Fatal(err)
	}
	got, err := svc.NameAvailable(ctxAs("identity-a"), "web")
	if err != nil || !got.Available || got.Suggestion != "" {
		t.Fatalf("NameAvailable(web) during its teardown = %+v, %v; want available", got, err)
	}
}

func TestNameAvailable_SuffixChainSkipsOccupied(t *testing.T) {
	svc, _ := newTenantService(fakeWorkspace{"identity-a": "tea-a"},
		tenantApp("web", "tea-a"), tenantApp("web-1", "tea-a"))
	ctx := ctxAs("identity-a")

	got, err := svc.NameAvailable(ctx, "web")
	if err != nil {
		t.Fatalf("NameAvailable: %v", err)
	}
	if got.Available || got.Suggestion != "web-2" {
		t.Errorf("chained suffix = %+v, want unavailable with suggestion web-2 (web-1 already taken)", got)
	}
}

func TestNameAvailable_TruncatesAtMaxLength(t *testing.T) {
	base := strings.Repeat("a", 30) // ValidResourceName's cap
	svc, _ := newTenantService(fakeWorkspace{"identity-a": "tea-a"}, tenantApp(base, "tea-a"))
	ctx := ctxAs("identity-a")

	got, err := svc.NameAvailable(ctx, base)
	if err != nil {
		t.Fatalf("NameAvailable: %v", err)
	}
	if got.Available {
		t.Fatalf("max-length taken name reported available")
	}
	if len(got.Suggestion) > 30 {
		t.Errorf("suggestion %q is %d chars, want <=30", got.Suggestion, len(got.Suggestion))
	}
	if !appv1alpha1.ValidResourceName(got.Suggestion) {
		t.Errorf("suggestion %q does not pass ValidResourceName", got.Suggestion)
	}
}

// The check takes any name a create takes and compares it as typed (w6/465); an
// empty one gets create's refusal (w5/093).
func TestNameAvailable_ComparesTheNameAsTyped(t *testing.T) {
	padded := tenantApp("padded", "tea-a")
	padded.Spec.DisplayName = " My API "
	svc, _ := newTenantService(fakeWorkspace{"identity-a": "tea-a"}, padded)
	ctx := ctxAs("identity-a")
	for name, want := range map[string]bool{" My API ": false, "My API": true, " ": true, "Not_Valid!": true, "a\nb": true} {
		if got, err := svc.NameAvailable(ctx, name); err != nil || got.Available != want {
			t.Errorf("NameAvailable(%q) = %+v, %v; want available %v", name, got, err, want)
		}
	}

	_, err := svc.NameAvailable(ctx, "")
	var coded *core.CodedError
	if !errors.Is(err, core.ErrBadRequest) || !errors.As(err, &coded) || coded.Code != "RESOURCE_NAME_INVALID" || coded.Params["field"] != "name" {
		t.Fatalf("empty name: got %v, want 400 RESOURCE_NAME_INVALID, as create answers", err)
	}
}

// TestNameAvailable_NeverReflectsAnotherWorkspace is the check's whole point
// (w4/m19): tenant A's "web" must never leak into tenant B's availability
// check — cross-workspace existence leaks are exactly what the create path
// was fixed to stop (t003); the pre-check must not reopen the same leak.
func TestNameAvailable_NeverReflectsAnotherWorkspace(t *testing.T) {
	svc, _ := newTenantService(fakeWorkspace{"identity-a": "tea-a", "identity-b": "tea-b"},
		tenantApp("web", "tea-a"))
	ctx := ctxAs("identity-b")

	got, err := svc.NameAvailable(ctx, "web")
	if err != nil {
		t.Fatalf("NameAvailable: %v", err)
	}
	if !got.Available {
		t.Errorf("tenant B's check reflected tenant A's name: %+v", got)
	}
}

// A hyphen run is a name of its own beside the one its resource name collapses
// to (w8/230): Create takes it under a suffixed resource name (w6/465).
func TestNameAvailable_TellsAHyphenRunFromTheCollapsedName(t *testing.T) {
	svc, _ := newTenantService(fakeWorkspace{"identity-a": "tea-a"}, tenantApp("my-app", "tea-a"))
	got, err := svc.NameAvailable(ctxAs("identity-a"), "my--app")
	if err != nil {
		t.Fatalf("NameAvailable: %v", err)
	}
	if !got.Available {
		t.Errorf("my--app = %+v, want available beside my-app", got)
	}
}
