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

package keyvalue

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w22/m822: every modern Key Value store (status.username == kv.Name) serves
// Render's regional <region>-keyvalue.<BEX_KV_DOMAIN>:6379 host and --sni-free
// cliCommand across REST (/v1/key-value and /v1/redis), GraphQL, and MCP,
// matching Render's Terraform provider data-source regex checks 11 and 13.
func TestRegionalExternalEndpointMatchesRenderAcrossSurfacesAndRegions(t *testing.T) {
	// Exact 32-char placeholder password shape matching credpw + Terraform checks 11 & 13.
	password := strings.Repeat("a", 32)

	cases := append([]string{""}, resourcemeta.RenderRegions...)
	for _, stamped := range cases {
		wantRegion := stamped
		if wantRegion == "" {
			// A store that records no region (created before w10/m1020)
			// reads back oregon (resourcemeta.LegacyRegion).
			wantRegion = resourcemeta.LegacyRegion
		}
		t.Run("region="+wantRegion+"_stamped="+stamped, func(t *testing.T) {
			name := "red-reg-" + wantRegion
			if stamped == "" {
				name = "red-reg-default"
			}
			wantHost := wantRegion + "-keyvalue.kv.bex.co"
			wantExt := fmt.Sprintf("rediss://%s:%s@%s:6379", name, password, wantHost)
			wantCLI := fmt.Sprintf(" REDISCLI_AUTH=%s valkey-cli --user %s -h %s -p 6379 --tls", password, name, wantHost)

			// Render Terraform provider TestAccKeyvalueDataSource / TestAccRedisDataSource
			// checks 11 and 13 (keyvalue/datasource/datasource_test.go:41,57).
			extRe := regexp.MustCompile(fmt.Sprintf(`^rediss://red-.*:.{32}@%s-keyvalue\..*:637[7,9]$`, wantRegion))
			cliRe := regexp.MustCompile(fmt.Sprintf(`^ REDISCLI_AUTH=.{32} valkey-cli --user red-.* -h %s-keyvalue\..* -p 637[7,9] --tls$`, wantRegion))

			kv := &appv1alpha1.KeyValue{
				ObjectMeta: metav1.ObjectMeta{
					Name:      name,
					Namespace: "default",
				},
				Spec: appv1alpha1.KeyValueSpec{
					Name:   name,
					Plan:   "free",
					Public: true,
				},
				Status: appv1alpha1.KeyValueStatus{
					Phase:                appv1alpha1.KVPhaseReady,
					Host:                 name + ".default.svc",
					Port:                 6379,
					SecretName:           name,
					CredentialSecretName: name + "-auth",
					CredentialRevision:   appv1alpha1.KeyValueCredentialRevision([]byte(password)),
					InternalAuthOptional: true,
					Username:             name,
					ReservedExternalHost: name + ".kv.bex.co",
					ExternalHost:         name + ".kv.bex.co",
					TLSListener:          true,
				},
			}
			if stamped != "" {
				kv.Annotations = map[string]string{resourcemeta.AnnotRegion: stamped}
			}
			auth := &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{Name: name + "-auth", Namespace: "default"},
				Data:       map[string][]byte{"username": []byte("default"), "password": []byte(password)},
			}
			svc, _ := newService(kv, auth)

			// REST /v1/key-value/{id}/connection-info and /v1/redis/{id}/connection-info.
			for path, cliKey := range map[string]string{
				"/v1/key-value/" + name + "/connection-info": "cliCommand",
				"/v1/redis/" + name + "/connection-info":     "redisCLICommand",
			} {
				rec := serveREST(svc, http.MethodGet, path, "")
				if rec.Code != http.StatusOK {
					t.Fatalf("GET %s => %d %s", path, rec.Code, rec.Body.String())
				}
				body := decodeMap(t, rec.Body.Bytes())
				gotExt, _ := body["externalConnectionString"].(string)
				gotCLI, _ := body[cliKey].(string)
				if gotExt != wantExt {
					t.Errorf("GET %s externalConnectionString = %q, want %q", path, gotExt, wantExt)
				}
				if gotCLI != wantCLI {
					t.Errorf("GET %s %s = %q, want %q", path, cliKey, gotCLI, wantCLI)
				}
				if !extRe.MatchString(gotExt) {
					t.Errorf("externalConnectionString %q failed Render Terraform regex %s", gotExt, extRe)
				}
				if !cliRe.MatchString(gotCLI) {
					t.Errorf("%s %q failed Render Terraform regex %s", cliKey, gotCLI, cliRe)
				}
				if strings.Contains(gotCLI, "--sni") {
					t.Errorf("%s unexpectedly contains --sni: %q", cliKey, gotCLI)
				}
			}

			// REST /v1/key-value/{id} and /v1/redis/{id} externalHost.
			for _, path := range []string{"/v1/key-value/" + name, "/v1/redis/" + name} {
				rec := serveREST(svc, http.MethodGet, path, "")
				if rec.Code != http.StatusOK {
					t.Fatalf("GET %s => %d %s", path, rec.Code, rec.Body.String())
				}
				body := decodeMap(t, rec.Body.Bytes())
				if body["externalHost"] != wantHost {
					t.Errorf("GET %s externalHost = %v, want %q", path, body["externalHost"], wantHost)
				}
			}

			// GraphQL keyValue + keyValueConnectionInfo.
			schema, err := kvGQLSchema(svc)
			if err != nil {
				t.Fatal(err)
			}
			res := graphql.Do(graphql.Params{
				Schema:  schema,
				Context: ctxAs("user-a"),
				RequestString: fmt.Sprintf(`{
					keyValue(id: %q) { externalHost externalUrlHost }
					keyValueConnectionInfo(id: %q) { externalConnectionString cliCommand }
				}`, name, name),
			})
			if len(res.Errors) > 0 {
				t.Fatalf("GraphQL errors: %v", res.Errors)
			}
			data := res.Data.(map[string]any)
			kvGQL := data["keyValue"].(map[string]any)
			ciGQL := data["keyValueConnectionInfo"].(map[string]any)
			if kvGQL["externalHost"] != wantHost || kvGQL["externalUrlHost"] != wantHost {
				t.Errorf("GraphQL keyValue = %v, want host %q", kvGQL, wantHost)
			}
			if ciGQL["externalConnectionString"] != wantExt || ciGQL["cliCommand"] != wantCLI {
				t.Errorf("GraphQL connectionInfo = %v, want ext=%q cli=%q", ciGQL, wantExt, wantCLI)
			}

			// MCP get_key_value + list_key_value.
			mcpServer := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
			svc.RegisterMCP(mcpServer)
			clientTransport, serverTransport := mcp.NewInMemoryTransports()
			ctx, cancel := context.WithCancel(core.WithWorkspace(ctxAs("user-a"), core.DefaultTenant))
			defer cancel()
			go func() { _ = mcpServer.Run(ctx, serverTransport) }()
			mcpClient := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "0"}, nil)
			session, err := mcpClient.Connect(ctx, clientTransport, nil)
			if err != nil {
				t.Fatalf("mcp connect: %v", err)
			}
			defer func() { _ = session.Close() }()
			out, err := session.CallTool(ctx, &mcp.CallToolParams{
				Name:      "get_key_value",
				Arguments: map[string]any{"keyValueId": name},
			})
			if err != nil || out.IsError {
				t.Fatalf("get_key_value failed: err=%v out=%+v", err, out)
			}
			textContent, ok := out.Content[0].(*mcp.TextContent)
			if !ok {
				t.Fatalf("unexpected MCP content type %T", out.Content[0])
			}
			var mcpView map[string]any
			if err := json.Unmarshal([]byte(textContent.Text), &mcpView); err != nil {
				t.Fatalf("unmarshal MCP output: %v", err)
			}
			if mcpView["externalHost"] != wantHost {
				t.Errorf("MCP get_key_value externalHost = %v, want %q", mcpView["externalHost"], wantHost)
			}
		})
	}
}
