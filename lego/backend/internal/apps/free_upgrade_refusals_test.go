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
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
)

// surfaceOutcome is whether one call was accepted, and what it answered.
type surfaceOutcome struct {
	ok      bool
	message string
}

// TestFreeServiceGetsNoShellTicketOrDiskOnAnySurface (w1/m693): a Free
// service's Shell and Disk tabs open Render's upgrade dialog, which only
// draws. Whatever the dashboard shows, bex-api still refuses a Free
// service's shell ticket and its disk on every surface that offers them,
// and writes nothing. The same service on Starter gets both, so the plan is
// what each refusal turns on.
func TestFreeServiceGetsNoShellTicketOrDiskOnAnySurface(t *testing.T) {
	surfaces := []struct {
		name string
		call func(t *testing.T, svc *Service) surfaceOutcome
	}{{
		"REST POST /v1/services/{id}/shell-ticket",
		func(t *testing.T, svc *Service) surfaceOutcome {
			return restCall(t, svc, http.MethodPost, "/v1/services/web/shell-ticket", `{}`, http.StatusCreated, http.StatusConflict)
		},
	}, {
		"GraphQL createShellSession",
		func(t *testing.T, svc *Service) surfaceOutcome {
			return gqlCall(t, svc, `mutation { createShellSession(id: "web") { ticket } }`)
		},
	}, {
		"REST POST /v1/disks",
		func(t *testing.T, svc *Service) surfaceOutcome {
			return restCall(t, svc, http.MethodPost, "/v1/disks", `{"serviceId":"web","name":"data","mountPath":"/var/data","sizeGB":10}`, http.StatusCreated, http.StatusBadRequest)
		},
	}, {
		"GraphQL addDisk",
		func(t *testing.T, svc *Service) surfaceOutcome {
			return gqlCall(t, svc, `mutation { addDisk(serviceId: "web", name: "data", mountPath: "/var/data", sizeGB: 10) { id } }`)
		},
	}, {
		"MCP add_disk",
		func(t *testing.T, svc *Service) surfaceOutcome {
			res := callMCPTool(t, svc, "add_disk", map[string]any{"serviceId": "web", "name": "data", "mountPath": "/var/data", "sizeGB": 10})
			return surfaceOutcome{ok: !res.IsError, message: mcpResultText(res)}
		},
	}}
	for _, surface := range surfaces {
		for _, tier := range []string{"free", "starter"} {
			t.Run(surface.name+"/"+tier, func(t *testing.T) {
				app := diskEligibleApp("web")
				app.Spec.Tier = tier
				app.Status.ActiveRevision = "rev-2"
				app.Status.Image = "example/web:v2"
				svc, cl, st := newDiskService(app)
				svc.Workspace = fakeWorkspace{"developer-1": "tea-disks"}
				svc.SSHHost = "ssh.bex.co"
				svc.ShellTicketSecret = []byte("test-shell-ticket-secret-32bytes!")
				svc.ShellWSURL = "wss://ssh.bex.co/shell"
				before := getApp(t, cl, "web").DeepCopy()

				got := surface.call(t, svc)
				if tier == "starter" {
					if !got.ok {
						t.Fatalf("a Starter service was refused: %s", got.message)
					}
					return
				}
				if got.ok || !strings.Contains(got.message, "paid compute plan") {
					t.Fatalf("a Free service got %+v, want the paid compute plan refusal", got)
				}
				if len(st.disks) != 0 {
					t.Fatal("a refused disk wrote a billable row")
				}
				if after := getApp(t, cl, "web"); !reflect.DeepEqual(before, after) {
					t.Fatal("a refusal changed the service")
				}
			})
		}
	}
}

// restCall sends one request as a workspace developer and reads whether it
// was accepted (okStatus) or refused (refusedStatus).
func restCall(t *testing.T, svc *Service, method, path, body string, okStatus, refusedStatus int) surfaceOutcome {
	t.Helper()
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctxAs("developer-1"))
	req.Header.Set("Content-Type", "application/json")
	validated(t, mux).ServeHTTP(rec, req)
	if rec.Code != okStatus && rec.Code != refusedStatus {
		t.Fatalf("%s %s = %d %s, want %d or %d", method, path, rec.Code, rec.Body.String(), okStatus, refusedStatus)
	}
	return surfaceOutcome{ok: rec.Code == okStatus, message: rec.Body.String()}
}

// gqlCall runs one mutation as a workspace developer.
func gqlCall(t *testing.T, svc *Service, mutation string) surfaceOutcome {
	t.Helper()
	result := graphql.Do(graphql.Params{Schema: blueprintSchema(t, svc), Context: ctxAs("developer-1"), RequestString: mutation})
	if len(result.Errors) == 0 {
		return surfaceOutcome{ok: true}
	}
	return surfaceOutcome{message: result.Errors[0].Message}
}
