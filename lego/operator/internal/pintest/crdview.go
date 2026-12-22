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

// Package pintest proves, for tests, that a binary the deploy pins on its own
// stays byte-identical across an edit it does not read, so the deploy keeps
// its image and rolls none of its pods (scripts/ops/operator-pins.sh). The SNI
// proxies (internal/sniproxy, w6/150) and the static server
// (internal/staticserver, w37/m1136) watch a CRD through a narrow view of
// their own instead of linking lego/types/v1alpha1: Mismatches checks such a
// view against the CRD, and Builder builds the binaries before and after a
// build overlay. Only tests import it.
package pintest

import (
	"cmp"
	"reflect"
	"strings"
)

// Mismatches lists each field of view, a struct, that crd lacks at the same
// JSON name or holds with another kind, each named from path.
func Mismatches(path string, view, crd reflect.Type) []string {
	var problems []string
	for field := range view.Fields() {
		at := path + "." + cmp.Or(jsonName(field), field.Name)
		got, ok := crdField(crd, field)
		if !ok {
			problems = append(problems, at+": the CRD has no such field")
			continue
		}
		problems = append(problems, typeMismatches(at, field.Type, got.Type)...)
	}
	return problems
}

func typeMismatches(path string, view, crd reflect.Type) []string {
	switch {
	case view == crd:
		return nil
	case view.Kind() != crd.Kind():
		return []string{path + ": the view reads a " + view.Kind().String() + ", the CRD holds a " + crd.Kind().String()}
	case view.Kind() == reflect.Struct:
		return Mismatches(path, view, crd)
	case view.Kind() == reflect.Slice || view.Kind() == reflect.Pointer:
		return typeMismatches(path+"[]", view.Elem(), crd.Elem())
	}
	return nil
}

func jsonName(field reflect.StructField) string {
	name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
	return name
}

func inlined(field reflect.StructField) bool {
	return field.Anonymous && jsonName(field) == ""
}

// crdField finds the field of crd that decodes what the view's field does:
// the same JSON name, looked up inside the structs crd inlines too, or for an
// inlined view field (metav1.TypeMeta) an inlined field of the same type.
func crdField(crd reflect.Type, view reflect.StructField) (reflect.StructField, bool) {
	for field := range crd.Fields() {
		switch {
		case inlined(view):
			if inlined(field) && field.Type == view.Type {
				return field, true
			}
		case !inlined(field):
			if jsonName(field) == jsonName(view) {
				return field, true
			}
		case field.Type.Kind() == reflect.Struct:
			if inner, ok := crdField(field.Type, view); ok {
				return inner, true
			}
		}
	}
	return reflect.StructField{}, false
}
