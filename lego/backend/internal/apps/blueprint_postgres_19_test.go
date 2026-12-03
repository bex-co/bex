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
	"strings"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/postgres"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Render's Blueprint schema lists postgresMajorVersion "19" since 2026-12-02
// (re-pinned by w3/m746, which refused it by name until bex could provision
// it). bex offers PostgreSQL 19 for new databases since w3/m748, so a file
// that declares it validates on every surface and its sync creates the
// database on 19, as Render's does.
func TestBlueprintPostgres19CreatesADatabase(t *testing.T) {
	const manifest = "databases:\n  - name: db\n    plan: basic-1gb\n    postgresMajorVersion: \"19\"\n"
	svc, cl := versionedBlueprintService()
	for _, surface := range blueprintValidationSurfaces(t, svc) {
		t.Run(surface.name, func(t *testing.T) {
			if out := surface.validate(t, manifest); out["valid"] != true {
				t.Fatalf("a PostgreSQL 19 file did not validate: %+v", out)
			}
		})
	}
	if _, err := svc.DeployStack(context.Background(), DeployRequest{Manifest: manifest}); err != nil {
		t.Fatalf("sync: %v", err)
	}
	var created appv1alpha1.DatabaseList
	if err := cl.List(context.Background(), &created, client.InNamespace("default")); err != nil {
		t.Fatal(err)
	}
	if len(created.Items) != 1 || created.Items[0].Spec.Version != "19" {
		t.Fatalf("the sync created %+v, want one database on version 19", created.Items)
	}
}

// A file that names no version still writes none, so the database runs the
// operator's default major, which stays 18 (appv1alpha1.DefaultPostgresVersion;
// the operator's "still runs 18 when no version is named" envtest): 19 is
// offered, never defaulted to (Render: "defaults to 18").
func TestBlueprintWithoutAVersionStillLeavesTheDefault(t *testing.T) {
	svc, cl := versionedBlueprintService()
	if _, err := svc.DeployStack(context.Background(), DeployRequest{Manifest: "databases:\n  - name: db\n    plan: basic-1gb\n"}); err != nil {
		t.Fatalf("sync: %v", err)
	}
	var created appv1alpha1.DatabaseList
	if err := cl.List(context.Background(), &created, client.InNamespace("default")); err != nil {
		t.Fatal(err)
	}
	if len(created.Items) != 1 {
		t.Fatalf("the sync created %d database(s), want one", len(created.Items))
	}
	if got := created.Items[0].Spec.Version; got != "" {
		t.Fatalf("an unversioned file wrote version %q, want none (the operator's default)", got)
	}
}

// A file that raises an existing database to 19 asks for an in-place upgrade
// Render does not offer yet ("Until Render supports in-place upgrades to
// PostgreSQL 19, you can move an existing database to version 19 by migrating
// to a new instance"). It is refused at the field in the API's own sentence
// on every validation surface, and its sync writes nothing.
func TestBlueprintMoveToPostgres19IsRefusedAsTheAPIRefusesIt(t *testing.T) {
	const manifest = "databases:\n  - name: db\n    plan: basic-1gb\n    postgresMajorVersion: \"19\"\n"
	svc, cl := versionedBlueprintService(versionedLiveDB("18", "18", ""))
	for _, surface := range blueprintValidationSurfaces(t, svc) {
		t.Run(surface.name, func(t *testing.T) {
			if out := surface.validate(t, manifest); out["valid"] != false {
				t.Fatalf("an in-place move to 19 validated: %+v", out)
			}
		})
	}

	v, err := svc.ValidateBlueprint(ctxAs("dana"), "", manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Errors) != 1 {
		t.Fatalf("errors = %+v, want the one version refusal", v.Errors)
	}
	e := v.Errors[0]
	want := postgres.UpgradeBeyondInPlaceMessage("18", "19")
	if !strings.Contains(e.Error, want) || e.Path == nil || *e.Path != "databases[0].postgresMajorVersion" {
		t.Fatalf("refusal = %q at %v, want %q at databases[0].postgresMajorVersion", e.Error, ptrValue(e.Path), want)
	}
	for _, part := range []string{"PostgreSQL 18", "19", "migrating to a new instance"} {
		if !strings.Contains(e.Error, part) {
			t.Errorf("refusal %q does not name %q", e.Error, part)
		}
	}

	if _, err := svc.DeployStack(context.Background(), DeployRequest{Manifest: manifest}); err == nil ||
		!strings.Contains(err.Error(), want) {
		t.Fatalf("sync err = %v, want the in-place refusal", err)
	}
	stored := storedBlueprintDB(t, cl)
	if stored.Spec.Version != "18" || stored.Annotations["app.bex.co/upgrade-run"] != "" {
		t.Fatalf("the refused sync wrote version %q and run %q", stored.Spec.Version, stored.Annotations["app.bex.co/upgrade-run"])
	}
}
