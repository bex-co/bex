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
)

// w8/102: a service declaring the same key as a literal and as a reference
// gets the reference at runtime (it is appended last), but the copy index
// kept the literal, so a sibling's envVarKey copy silently took the losing
// value. That copy was refused from then on, like a pure reference chain;
// since w4/m742 it takes the reference itself, so it resolves to the value
// the caller runs with, as Render's copy does, never to the shadowed literal.
func TestBlueprintCopyOfAReferenceTakesTheReferencesValue(t *testing.T) {
	const image = `"runtime":"image","image":{"url":"nginx:1"}`
	source := `{"name":"source","type":"web",` + image + `,"envVars":[{"key":"SOURCE_VALUE","value":"source value"}]}`
	ref := `{"key":"VALUE","fromService":{"type":"web","name":"source","envVarKey":"SOURCE_VALUE"}}`
	lit := func(v string) string { return `{"key":"VALUE","value":"` + v + `"}` }
	caller := func(envs ...string) string {
		return `{"name":"caller","type":"web",` + image + `,"envVars":[` + strings.Join(envs, ",") + `]}`
	}
	consumer := `{"name":"consumer","type":"web",` + image + `,"envVars":[{"key":"COPY_VALUE","fromService":{"type":"web","name":"caller","envVarKey":"VALUE"}}]}`
	doc := func(services ...string) string { return `{"services":[` + strings.Join(services, ",") + `]}` }

	referenced := map[string]string{
		"literal then reference": doc(source, caller(lit("literal value"), ref), consumer),
		"reference then literal": doc(source, caller(ref, lit("literal value")), consumer),
		"consumer first":         doc(consumer, source, caller(lit("literal value"), ref)),
		"empty shadowed literal": doc(source, caller(lit(""), ref), consumer),
		"pure reference chain":   doc(source, caller(ref), consumer),
	}
	for name, manifest := range referenced {
		t.Run(name, func(t *testing.T) {
			svc, cl := newService(nil)
			if result, err := svc.ValidateBlueprint(context.Background(), "", manifest, ""); err != nil || !result.Valid {
				t.Fatalf("validation = %+v, %v; want valid", result, err)
			}
			if _, err := svc.DeployStack(context.Background(), DeployRequest{Manifest: manifest}); err != nil {
				t.Fatalf("DeployStack: %v", err)
			}
			for _, e := range getApp(t, cl, "consumer").Spec.Env {
				if e.Name == "COPY_VALUE" {
					if e.Value != "source value" {
						t.Fatalf("COPY_VALUE = %q, want the reference's %q, never the shadowed literal", e.Value, "source value")
					}
					return
				}
			}
			t.Fatal("the consumer has no COPY_VALUE")
		})
	}

	// Controls: duplicate literals copy the final literal; unique keys copy the intended literal.
	for name, tc := range map[string]struct{ manifest, want string }{
		"duplicate literals": {doc(source, caller(lit("first"), lit("final")), consumer), "final"},
		"unique keys":        {doc(source, caller(lit("literal value"), `{"key":"OTHER","fromService":{"type":"web","name":"source","envVarKey":"SOURCE_VALUE"}}`), consumer), "literal value"},
	} {
		t.Run(name, func(t *testing.T) {
			svc, cl := newService(nil)
			if _, err := svc.DeployStack(context.Background(), DeployRequest{Manifest: tc.manifest}); err != nil {
				t.Fatalf("DeployStack: %v", err)
			}
			var copied, effective string
			for _, e := range getApp(t, cl, "consumer").Spec.Env {
				if e.Name == "COPY_VALUE" {
					copied = e.Value
				}
			}
			for _, e := range getApp(t, cl, "caller").Spec.Env {
				if e.Name == "VALUE" {
					effective = e.Value // the last entry wins at runtime
				}
			}
			if copied != tc.want || effective != tc.want {
				t.Fatalf("copy %q, caller's effective VALUE %q; want both %q", copied, effective, tc.want)
			}
		})
	}
}
