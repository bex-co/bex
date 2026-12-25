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

package postgres

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// recoverSurfaces are the calls that start a recovery, with the targetTime and
// environmentId each sends: a string, nil for null, or none when the map lacks
// it. Each answers its refusal, "" for a recovery that started.
var recoverSurfaces = map[string]func(t *testing.T, svc *Service, target map[string]any) string{
	"REST": func(t *testing.T, svc *Service, target map[string]any) string {
		return recoverOverREST(t, svc, "/v1/postgres/src-db/recover", "name", "targetTime", target)
	},
	"REST Render route": func(t *testing.T, svc *Service, target map[string]any) string {
		return recoverOverREST(t, svc, "/v1/postgres/src-db/recovery", "restoreName", "restoreTime", target)
	},
	"GraphQL": func(t *testing.T, svc *Service, target map[string]any) string {
		res := datadogGQL(t, svc, `mutation($targetTime: String, $environmentId: String) { recoverDatabase(id: "src-db", name: "restored", targetTime: $targetTime, environmentId: $environmentId) { id } }`, target)
		if len(res.Errors) == 0 {
			return ""
		}
		return res.Errors[0].Message
	},
	"MCP": func(t *testing.T, svc *Service, target map[string]any) string {
		args := map[string]any{"postgresId": "src-db", "name": "restored"}
		maps.Copy(args, target)
		res := datadogMCP(t, svc, "recover_postgres", args)
		if !res.IsError {
			return ""
		}
		raw, _ := json.Marshal(res.Content)
		return string(raw)
	},
}

func recoverOverREST(t *testing.T, svc *Service, path, nameField, timeField string, target map[string]any) string {
	t.Helper()
	body := map[string]any{nameField: "restored"}
	if at, sent := target["targetTime"]; sent {
		body[timeField] = at
	}
	if environment, sent := target["environmentId"]; sent {
		body["environmentId"] = environment
	}
	raw, _ := json.Marshal(body)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, strings.NewReader(string(raw))).WithContext(ctxAs("user-a")))
	if rec.Code < 300 {
		return ""
	}
	return rec.Body.String()
}

// recoverable is a service holding src-db, whose window is established.
func recoverable(t *testing.T) (*Service, func() []appv1alpha1.Database) {
	t.Helper()
	svc, cl := newServicePostgresResources()
	seedDatabaseSpec(t, cl, "src-db", appv1alpha1.DatabaseSpec{Plan: "basic-1gb", Version: "16"}, true)
	seedBarmanRecoveryWindow(t, cl, "src-db", "2026-07-01T00:00:00Z", "2026-07-10T00:00:00Z")
	return svc, func() []appv1alpha1.Database {
		t.Helper()
		var list appv1alpha1.DatabaseList
		if err := cl.List(context.Background(), &list, client.InNamespace("default")); err != nil {
			t.Fatal(err)
		}
		return list.Items
	}
}

// w34-routine/619: a caller whose variable is empty sends targetTime "". Read
// as left out, it restored the newest point, on a new paid instance, where the
// caller had asked for an earlier one.
func TestRecoverRefusesABlankTargetTime(t *testing.T) {
	for surface, start := range recoverSurfaces {
		for _, blank := range []string{"", "   "} {
			t.Run(surface+"/"+blank, func(t *testing.T) {
				svc, databases := recoverable(t)
				if text := start(t, svc, map[string]any{"targetTime": blank}); !strings.Contains(text, "targetTime must be an RFC3339 timestamp") {
					t.Errorf("targetTime %q = %q, want a refusal naming it", blank, text)
				}
				if made := databases(); len(made) != 1 {
					t.Errorf("a refused recovery left %d databases, want the source alone", len(made))
				}
			})
		}
	}
}

// Left out, or null on REST and GraphQL (MCP's input schema refuses one), it
// restores the newest point.
func TestRecoverWithNoTargetTimeRestoresTheNewestPoint(t *testing.T) {
	for surface, start := range recoverSurfaces {
		for name, target := range map[string]map[string]any{"left out": {}, "null": {"targetTime": nil, "environmentId": nil}} {
			if surface == "MCP" && name == "null" {
				continue
			}
			t.Run(surface+"/"+name, func(t *testing.T) {
				svc, databases := recoverable(t)
				if text := start(t, svc, target); text != "" {
					t.Fatalf("refused: %s", text)
				}
				made := databases()
				if len(made) != 2 {
					t.Fatalf("%d databases, want the source and its copy", len(made))
				}
				for _, d := range made {
					if d.Name != "src-db" && (d.Spec.Recovery == nil || d.Spec.Recovery.TargetTime != "") {
						t.Errorf("recovery = %+v, want the newest point", d.Spec.Recovery)
					}
				}
			})
		}
	}
}

// w34-routine/618: an environmentId sent blank was read as left out, which
// recovers into the source's environment. Render's own route takes no part:
// what Render answers there is unread (w34-routine/583).
func TestRecoverRefusesABlankEnvironment(t *testing.T) {
	for surface, start := range recoverSurfaces {
		for _, blank := range []string{"", "   "} {
			if surface == "REST Render route" {
				continue
			}
			t.Run(surface+"/"+blank, func(t *testing.T) {
				svc, databases := recoverable(t)
				if text := start(t, svc, map[string]any{"environmentId": blank}); !strings.Contains(text, "environmentId must name an environment; leave it out to recover into the source's") {
					t.Errorf("environmentId %q = %q, want a refusal naming it", blank, text)
				}
				if made := databases(); len(made) != 1 {
					t.Errorf("a refused recovery left %d databases, want the source alone", len(made))
				}
			})
		}
	}
}
