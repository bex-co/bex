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

package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The boundary refuses a NUL in request text (TestBoundaryRefusesUnbindableText),
// but YAML makes one out of "\0" only after it, so a Blueprint carried it into
// an App and into the deploy's record, which Postgres then refused
// (w27/m1142). Every surface refuses the file with one field, line and wording.
func TestBlueprintWithANULIsRefusedAlikeOnEverySurface(t *testing.T) {
	const git = "services:\n  - name: web\n    type: web\n    plan: starter\n    runtime: node\n    repo: https://github.com/a/b\n"
	const image = "services:\n  - name: web\n    type: web\n    runtime: image\n    image: {url: nginx:1}\n"
	const static = "services:\n  - name: web\n    type: web\n    runtime: static\n    repo: https://github.com/a/b\n    buildCommand: make\n"
	for _, tc := range []struct {
		name, manifest, path, message string
		line                          int
	}{
		{"buildCommand", git + `    buildCommand: "a\0b"`, "services[0].buildCommand", "", 7},
		{"startCommand", git + `    startCommand: "a\0b"`, "services[0].startCommand", "", 7},
		{"preDeployCommand", git + `    preDeployCommand: "tr '\0' '\n' < in > out"`, "services[0].preDeployCommand", "", 7},
		{"dockerCommand", image + `    dockerCommand: "a\0b"`, "services[0].dockerCommand", "", 6},
		{"staticPublishPath", static + `    staticPublishPath: "a\0b"`, "services[0].staticPublishPath", "", 7},
		{"ipAllowList description", image + "    ipAllowList:\n      - source: 203.0.113.0/24\n" + `        description: "a\0b"`, "services[0].ipAllowList[0].description", "", 8},
		{"mapping key", image + `    "a\0b": c`, "services[0]", "invalid mapping key in services[0] on line 6: text must be valid UTF-8 and must not contain NUL", 6},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.message == "" {
				tc.message = fmt.Sprintf("invalid value of %s on line %d: text must be valid UTF-8 and must not contain NUL", tc.path, tc.line)
			}
			cl := fakeClient()
			srv := NewServer(&core.Base{Client: cl, Namespace: "default"}, Deps{})
			srv.HydraAdminURL = fakeHydraURL(t)
			h := buildHandler(t, srv)
			body, err := json.Marshal(map[string]string{"bexYaml": tc.manifest})
			if err != nil {
				t.Fatal(err)
			}

			type refusal struct {
				Error, Path string
				Line        int
			}
			type validation struct {
				Valid                bool
				Errors, ErrorDetails json.RawMessage
			}
			check := func(surface string, valid bool, raw []byte) {
				t.Helper()
				var got []refusal
				if err := json.Unmarshal(raw, &got); err != nil {
					t.Fatalf("%s errors %s: %v", surface, raw, err)
				}
				want := refusal{Error: tc.message, Path: tc.path, Line: tc.line}
				if valid || len(got) != 1 || got[0] != want {
					t.Errorf("%s = valid %v, %+v, want only %+v", surface, valid, got, want)
				}
			}
			decode := func(surface string, raw []byte, into any) {
				t.Helper()
				if err := json.Unmarshal(raw, into); err != nil {
					t.Fatalf("%s answer %s: %v", surface, raw, err)
				}
			}

			var v validation
			form, contentType := blueprintValidationForm(t, tc.manifest)
			req := httptest.NewRequest(http.MethodPost, apps.BlueprintValidationPath, form)
			req.Header.Set("Content-Type", contentType)
			req.Header.Set("Authorization", "Bearer "+testToken)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			decode("REST multipart", rec.Body.Bytes(), &v)
			check("REST multipart", v.Valid, v.Errors)

			v = validation{}
			rec = do(t, h, http.MethodPost, apps.BlueprintValidationPath, testToken, string(body))
			decode("REST JSON", rec.Body.Bytes(), &v)
			check("REST JSON", v.Valid, v.Errors)

			var gql struct {
				Data struct{ ValidateBlueprint validation }
			}
			rec = do(t, h, http.MethodPost, "/graphql", testToken, signedOutGQL(
				"query($y:String!){validateBlueprint(bexYaml:$y){valid errorDetails{error path line}}}", map[string]any{"y": tc.manifest}))
			decode("GraphQL", rec.Body.Bytes(), &gql)
			check("GraphQL", gql.Data.ValidateBlueprint.Valid, gql.Data.ValidateBlueprint.ErrorDetails)

			v = callTool[validation](t, mcpSession(t, srv), "validate_bex_yml", map[string]any{"bexYaml": tc.manifest})
			check("MCP", v.Valid, v.Errors)

			rec = do(t, h, http.MethodPost, "/v1/blueprints/deploy", testToken, string(body))
			if rec.Code != http.StatusBadRequest || !bytes.Contains(rec.Body.Bytes(), []byte(tc.message)) {
				t.Errorf("deploy = %d %s, want 400 with %q", rec.Code, rec.Body, tc.message)
			}
			var stored appv1alpha1.AppList
			if err := cl.List(context.Background(), &stored); err != nil {
				t.Fatal(err)
			}
			if len(stored.Items) != 0 {
				t.Errorf("a refused deploy stored %d Apps", len(stored.Items))
			}
		})
	}
}
