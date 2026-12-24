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

package rendertest

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
	apiequality "k8s.io/apimachinery/pkg/api/equality"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/kube-openapi/pkg/validation/spec"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	sigsyaml "sigs.k8s.io/yaml"
)

// AppWrites makes a fake client store an App as the API server does: a field
// the write leaves out gets the default its CRD declares, and
// metadata.generation counts the changes to the spec. The fake client does
// neither, so a projection that never settles on a cluster looks settled on it
// (w34-routine/591).
func AppWrites(t testing.TB) interceptor.Funcs {
	t.Helper()
	crd, ok := CRDSchemas(t)[appv1alpha1.SchemeGroupVersion.WithKind("App").GroupKind()]
	if !ok {
		t.Fatal("no App CRD")
	}
	return interceptor.Funcs{
		Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
			if app, ok := obj.(*appv1alpha1.App); ok {
				if err := applyDefaults(crd, app); err != nil {
					return err
				}
				app.Generation = 1
			}
			return c.Create(ctx, obj, opts...)
		},
		Update: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
			if app, ok := obj.(*appv1alpha1.App); ok {
				before := &appv1alpha1.App{}
				if err := c.Get(ctx, client.ObjectKeyFromObject(app), before); err != nil {
					return err
				}
				if err := settle(crd, before, app); err != nil {
					return err
				}
			}
			return c.Update(ctx, obj, opts...)
		},
		Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
			app, ok := obj.(*appv1alpha1.App)
			if !ok {
				return c.Patch(ctx, obj, patch, opts...)
			}
			before := &appv1alpha1.App{}
			if err := c.Get(ctx, client.ObjectKeyFromObject(app), before); err != nil {
				return err
			}
			if err := c.Patch(ctx, app, patch, opts...); err != nil {
				return err
			}
			if err := settle(crd, before, app); err != nil {
				return err
			}
			return c.Update(ctx, app)
		},
	}
}

// settle gives app, about to replace before, its defaults and its generation.
func settle(crd *spec.Schema, before, app *appv1alpha1.App) error {
	if err := applyDefaults(crd, app); err != nil {
		return err
	}
	app.Generation = before.Generation
	if !apiequality.Semantic.DeepEqual(before.Spec, app.Spec) {
		app.Generation++
	}
	return nil
}

func applyDefaults(crd *spec.Schema, app *appv1alpha1.App) error {
	content, err := runtime.DefaultUnstructuredConverter.ToUnstructured(app)
	if err != nil {
		return err
	}
	fillDefaults(crd, content)
	return runtime.DefaultUnstructuredConverter.FromUnstructured(content, app)
}

// fillDefaults fills each absent property that declares a default inside the
// objects and lists value holds, as the API server's structural defaulting
// does.
func fillDefaults(s *spec.Schema, value any) {
	switch v := value.(type) {
	case map[string]any:
		for name, property := range s.Properties {
			if _, ok := v[name]; !ok && property.Default != nil {
				v[name] = runtime.DeepCopyJSONValue(property.Default)
			}
			fillDefaults(&property, v[name])
		}
	case []any:
		if s.Items != nil && s.Items.Schema != nil {
			for _, item := range v {
				fillDefaults(s.Items.Schema, item)
			}
		}
	}
}

// crdBasesDir holds the CRDs the operator module generates from lego/types.
// The backend never imports the operator, so its tests read them as files, from
// a package at internal/<package>.
var crdBasesDir = filepath.Join("..", "..", "..", "operator", "config", "crd", "bases")

// CRDSchemas is the storage version's openAPIV3Schema of every bex CRD, keyed
// by the kind it serves.
func CRDSchemas(t testing.TB) map[schema.GroupKind]*spec.Schema {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(crdBasesDir, "*.yaml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no CRDs in %s: %v", crdBasesDir, err)
	}
	schemas := map[schema.GroupKind]*spec.Schema{}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var crd struct {
			Spec struct {
				Group string `json:"group"`
				Names struct {
					Kind string `json:"kind"`
				} `json:"names"`
				Versions []struct {
					Storage bool `json:"storage"`
					Schema  struct {
						OpenAPIV3Schema json.RawMessage `json:"openAPIV3Schema"`
					} `json:"schema"`
				} `json:"versions"`
			} `json:"spec"`
		}
		if err := sigsyaml.Unmarshal(raw, &crd); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		for _, v := range crd.Spec.Versions {
			if !v.Storage {
				continue
			}
			s := &spec.Schema{}
			if err := json.Unmarshal(v.Schema.OpenAPIV3Schema, s); err != nil {
				t.Fatalf("%s: openAPIV3Schema: %v", f, err)
			}
			schemas[schema.GroupKind{Group: crd.Spec.Group, Kind: crd.Spec.Names.Kind}] = s
		}
	}
	return schemas
}
