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
	"context"
	"encoding/json"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestMCPArgumentNumbersReadAsFloat64: a tool call's arguments reach the SDK
// with every number as Render's server reads it, a float64 (w37/047).
func TestMCPArgumentNumbersReadAsFloat64(t *testing.T) {
	for _, tc := range []struct{ args, want string }{
		{`{"limit":1.0}`, `{"limit":1}`},
		{`{"limit":1e2}`, `{"limit":100}`},
		{`{"limit":1E2,"serviceId":"web"}`, `{"limit":100,"serviceId":"web"}`},
		{`{"a":{"b":[1.50,2]}}`, `{"a":{"b":[1.5,2]}}`},
		{`{"id":9007199254740993}`, `{"id":9007199254740992}`},
		// Numbers that read back as written leave the bytes as sent.
		{`{"limit": 1, "serviceId":"web"}`, `{"limit": 1, "serviceId":"web"}`},
		{`{"limit":-0.5,"x":"1.0"}`, `{"limit":-0.5,"x":"1.0"}`},
		// So do arguments that are not one object, and a number past
		// float64's range: the SDK refuses those in its own words.
		{`[1.0]`, `[1.0]`},
		{`{"limit":1.0} {}`, `{"limit":1.0} {}`},
		{`{"limit":1e400}`, `{"limit":1e400}`},
		{``, ``},
	} {
		got, changed := mcpArgumentsAsFloat64(json.RawMessage(tc.args))
		if string(got) != tc.want || changed != (tc.args != tc.want) {
			t.Errorf("mcpArgumentsAsFloat64(%s) = %s, %v; want %s", tc.args, got, changed, tc.want)
		}
	}
}

// TestMCPIntegerArgumentSentAsAFloatIsThatInteger: scale_service reads
// numInstances 3.0, 3e0 and 30E-1 as 3, as Render's server and go-sdk v1.8.0
// did. go-sdk v1.9.0 refused them for the integer argument ("cannot unmarshal
// \"3.0\" into ... of type int32").
func TestMCPIntegerArgumentSentAsAFloatIsThatInteger(t *testing.T) {
	app := sampleApp("web")
	cl := fakeClient(app)
	srv := NewServer(&core.Base{Client: cl, Namespace: "default"}, Deps{})
	cs := mcpSessionAs(t, srv, "user-1")
	for i, n := range []string{"3.0", "3e0", "30E-1"} {
		args := `{"serviceId":"web","numInstances":` + n + `}`
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "scale_service", Arguments: json.RawMessage(args)})
		if err != nil {
			t.Fatalf("scale_service %s: protocol error: %v", args, err)
		}
		if res.IsError {
			t.Fatalf("scale_service %s => isError: %s", args, mcpText(res))
		}
		var got appv1alpha1.App
		if err := cl.Get(t.Context(), client.ObjectKeyFromObject(app), &got); err != nil {
			t.Fatal(err)
		}
		if got.Spec.Replicas != 3 {
			t.Fatalf("scale_service %s left %d replicas, want 3", args, got.Spec.Replicas)
		}
		// Back to one, so the next form has a change to make.
		if i < 2 {
			callTool[map[string]any](t, cs, "scale_service", map[string]any{"serviceId": "web", "numInstances": 1})
		}
	}
}
