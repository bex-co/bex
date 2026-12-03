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
// (re-pinned by w3/m746), so the schema stage no longer stops it. bex
// provisions 13 through 18 until w3/m748 adds 19: a file that declares it is
// refused at the field, in the create API's own words and list, on every
// validation surface, and a sync creates nothing. It must never validate and
// then fail when the database is provisioned.
//
// When w3/m748 ships 19, this test turns into the acceptance check.
func TestBlueprintPostgres19IsRefusedByNameUntilItIsOffered(t *testing.T) {
	const manifest = "databases:\n  - name: db\n    plan: basic-1gb\n    postgresMajorVersion: \"19\"\n"
	svc, cl := versionedBlueprintService()
	for _, surface := range blueprintValidationSurfaces(t, svc) {
		t.Run(surface.name, func(t *testing.T) {
			if out := surface.validate(t, manifest); out["valid"] != false {
				t.Fatalf("a PostgreSQL 19 file validated: %+v", out)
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
	want := "postgresMajorVersion: " + postgres.UnsupportedVersionMessage("19")
	if e.Error != want || e.Path == nil || *e.Path != "databases[0].postgresMajorVersion" || e.Line == nil || *e.Line != 4 {
		t.Fatalf("refusal = %q at %v, want %q at databases[0].postgresMajorVersion, line 4", e.Error, ptrValue(e.Path), want)
	}
	// The sentence names what the tenant can choose instead.
	if !strings.Contains(e.Error, "13|14|15|16|17|18") {
		t.Fatalf("refusal %q does not list the supported versions", e.Error)
	}

	if _, err := svc.DeployStack(context.Background(), DeployRequest{Manifest: manifest}); err == nil ||
		!strings.Contains(err.Error(), "postgresMajorVersion") {
		t.Fatalf("sync err = %v, want a postgresMajorVersion refusal", err)
	}
	var created appv1alpha1.DatabaseList
	if err := cl.List(context.Background(), &created, client.InNamespace("default")); err != nil {
		t.Fatal(err)
	}
	if len(created.Items) != 0 {
		t.Fatalf("the refused sync created %d database(s)", len(created.Items))
	}
}
