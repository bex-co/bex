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

package postgres

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// markStorageFull suspends the database the way the operator does when its
// storage stays full (w6/m730).
func markStorageFull(t *testing.T, cl client.Client, id string, edit func(*appv1alpha1.Database)) {
	t.Helper()
	var d appv1alpha1.Database
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: id}, &d); err != nil {
		t.Fatal(err)
	}
	d.Spec.Suspended = true
	if d.Annotations == nil {
		d.Annotations = map[string]string{}
	}
	d.Annotations[appv1alpha1.AnnotationStorageFullSuspended] = "2026-11-30T12:05:00Z"
	d.Annotations[appv1alpha1.AnnotationStorageFullGB] = "1"
	if edit != nil {
		edit(&d)
	}
	if err := cl.Update(context.Background(), &d); err != nil {
		t.Fatal(err)
	}
}

// TestAFullDatabaseReadsTheSameOnEverySurface pins w6/m730 t004: REST
// GET /v1/postgres/{id}, GraphQL database and MCP get_postgres all read
// status suspended, suspended "suspended", the admin suspender and the
// full-storage reason.
func TestAFullDatabaseReadsTheSameOnEverySurface(t *testing.T) {
	svc, cl := newService()
	created := serveREST(svc, http.MethodPost, "/v1/postgres", `{"name":"full-pg","plan":"free"}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("create => %d: %s", created.Code, created.Body.String())
	}
	id, _ := decodeMap(t, created.Body.Bytes())["id"].(string)
	markStorageFull(t, cl, id, nil)

	got := serveREST(svc, http.MethodGet, "/v1/postgres/"+id, "")
	if got.Code != http.StatusOK {
		t.Fatalf("GET => %d: %s", got.Code, got.Body.String())
	}
	schema, err := pgGQLSchema(svc)
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	res := graphql.Do(graphql.Params{
		Schema: schema, Context: context.Background(),
		RequestString: fmt.Sprintf(`{ database(id: %q) { status suspended suspenders statusReason statusReasonCode } }`, id),
	})
	if len(res.Errors) > 0 {
		t.Fatalf("GraphQL errors: %v", res.Errors)
	}
	call, cleanup := pgMCPClient(t, svc)
	defer cleanup()

	surfaces := map[string]map[string]any{
		"REST":    decodeMap(t, got.Body.Bytes()),
		"GraphQL": res.Data.(map[string]any)["database"].(map[string]any),
		"MCP":     call("get_postgres", map[string]any{"postgresId": id}),
	}
	for surface, view := range surfaces {
		if view["status"] != "suspended" || view["suspended"] != "suspended" {
			t.Errorf("%s status=%v suspended=%v, want suspended", surface, view["status"], view["suspended"])
		}
		if fmt.Sprint(view["suspenders"]) != "[admin]" {
			t.Errorf("%s suspenders = %v, want [admin]", surface, view["suspenders"])
		}
		if view["statusReasonCode"] != reasonCodeStorageFull || view["statusReason"] != storageFullReason {
			t.Errorf("%s reason = %v / %v, want the full-storage reason", surface, view["statusReasonCode"], view["statusReason"])
		}
	}
}

// Render's page: "click Resume Database". The resume is allowed; the
// operator turns the marker into the start of the grace window once the
// database runs.
func TestAFullDatabaseCanBeResumed(t *testing.T) {
	svc, cl := newService()
	seedLifecycleDB(t, cl, "dpg-full", false)
	markStorageFull(t, cl, "dpg-full", nil)

	view, err := svc.Resume(context.Background(), "dpg-full")
	if err != nil {
		t.Fatalf("Resume of a full database = %v, want it resumed", err)
	}
	if view.Suspended != "not_suspended" || len(view.Suspenders) != 0 || view.StatusReasonCode != "" {
		t.Fatalf("resumed view = suspended %q suspenders %v reason %q", view.Suspended, view.Suspenders, view.StatusReasonCode)
	}
	var d appv1alpha1.Database
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "dpg-full"}, &d); err != nil {
		t.Fatal(err)
	}
	if d.Spec.Suspended {
		t.Fatal("spec.suspended still set after the resume")
	}
}

func TestTheFullStorageSuspenderYieldsToBillingAndToTheOwner(t *testing.T) {
	full := func(edit func(*appv1alpha1.Database)) *appv1alpha1.Database {
		d := freeDatabase("dpg-a", "basic-256mb", expiryCreated)
		d.Spec.Suspended = true
		d.Annotations = map[string]string{
			appv1alpha1.AnnotationStorageFullSuspended: "2026-11-30T12:05:00Z",
			appv1alpha1.AnnotationStorageFullGB:        "1",
		}
		edit(d)
		return d
	}
	tests := []struct {
		name           string
		d              *appv1alpha1.Database
		wantSuspenders []string
		wantCode       string
	}{
		{"full", full(func(*appv1alpha1.Database) {}), []string{"admin"}, reasonCodeStorageFull},
		{"full and billing-enforced", full(func(d *appv1alpha1.Database) {
			d.Annotations[core.AnnotBillingEnforcement] = "enf-1"
		}), []string{"billing"}, reasonCodeStorageFull},
		{"full and its free plan expired", full(func(d *appv1alpha1.Database) {
			d.Spec.Plan = "free"
			d.Annotations[annotationFreeExpiry] = "expired@" + expiryCreated.Add(FreeLifetime).Format("2006-01-02T15:04:05Z07:00")
			d.Annotations[annotationFreeExpirySuspended] = "true"
		}), []string{"billing"}, reasonCodeFreeExpired},
		// The owner suspended it in the grace window: their suspension.
		{"suspended by its owner after a resume", full(func(d *appv1alpha1.Database) {
			delete(d.Annotations, appv1alpha1.AnnotationStorageFullSuspended)
			d.Annotations[appv1alpha1.AnnotationStorageFullResumed] = "2026-11-30T12:10:00Z"
		}), []string{"user"}, ""},
		{"running in the grace window", full(func(d *appv1alpha1.Database) {
			d.Spec.Suspended = false
			delete(d.Annotations, appv1alpha1.AnnotationStorageFullSuspended)
			d.Annotations[appv1alpha1.AnnotationStorageFullResumed] = "2026-11-30T12:10:00Z"
		}), []string{}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := pgView(tt.d)
			if !slices.Equal(v.Suspenders, tt.wantSuspenders) || v.StatusReasonCode != tt.wantCode {
				t.Fatalf("suspenders %v reason %q, want %v %q", v.Suspenders, v.StatusReasonCode, tt.wantSuspenders, tt.wantCode)
			}
		})
	}
}

func TestAFullDatabaseCanBeDeleted(t *testing.T) {
	svc, cl := newService()
	svc.Retirements = &fakeRetirements{}
	seedLifecycleDB(t, cl, "dpg-full", false)
	markStorageFull(t, cl, "dpg-full", nil)
	if err := svc.DeletePostgres(context.Background(), "dpg-full"); err != nil {
		t.Fatalf("delete a full database: %v", err)
	}
	var d appv1alpha1.Database
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "dpg-full"}, &d); !apierrors.IsNotFound(err) {
		t.Fatalf("after delete = %v, want gone", err)
	}
}

// The reason names the operator's window, which lego/types shares.
func TestTheFullStorageReasonNamesTheGraceWindow(t *testing.T) {
	want := fmt.Sprintf("within %d minutes", int(appv1alpha1.StorageFullResumeGrace.Minutes()))
	if !strings.Contains(storageFullReason, want) {
		t.Fatalf("reason %q does not say %q", storageFullReason, want)
	}
}
