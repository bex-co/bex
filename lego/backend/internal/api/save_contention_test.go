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
	"net/http"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// w4/880: a service write that keeps losing to other writers answers a
// conflict the caller can retry, on every surface, and never an internal error.
func TestAServiceWriteThatKeepsLosingAnswersAConflict(t *testing.T) {
	base := &core.Base{Namespace: "default", Client: interceptor.NewClient(fakeClient(sampleApp("web")).(client.WithWatch), interceptor.Funcs{
		Patch: func(_ context.Context, _ client.WithWatch, obj client.Object, _ client.Patch, _ ...client.PatchOption) error {
			return apierrors.NewConflict(schema.GroupResource{Group: "app.bex.co", Resource: "apps"}, obj.GetName(), nil)
		},
	})}
	srv := NewServer(base, Deps{})
	srv.HydraAdminURL = fakeHydraURL(t)
	h, session := buildHandler(t, srv), mcpSession(t, srv)
	for surface, call := range map[string]func(*testing.T) string{
		"REST": func(t *testing.T) string {
			w := do(t, h, http.MethodPost, "/v1/services/web/suspend", testToken, "")
			if w.Code != http.StatusConflict {
				t.Errorf("answered %d, want 409", w.Code)
			}
			return w.Body.String()
		},
		"GraphQL": func(t *testing.T) string {
			return do(t, h, http.MethodPost, "/graphql", testToken, `{"query":"mutation { setMaxShutdownDelay(id:\"web\", seconds:60) { id } }"}`).Body.String()
		},
		"MCP": func(t *testing.T) string {
			res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "suspend_service", Arguments: map[string]any{"serviceId": "web"}})
			if err != nil {
				return err.Error()
			}
			if !res.IsError {
				t.Error("the tool call succeeded")
			}
			return res.Content[0].(*mcp.TextContent).Text
		},
	} {
		t.Run(surface, func(t *testing.T) {
			t.Parallel()
			if got := call(t); !strings.Contains(got, "too many concurrent updates to service") {
				t.Errorf("answered %s", got)
			}
		})
	}
}
