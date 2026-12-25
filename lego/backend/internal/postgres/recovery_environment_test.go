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
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/id"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

type mapEnvironmentResolver struct {
	envs   map[string]core.EnvironmentAssignment
	errs   map[string]error
	admin  bool
	placed []string
}

func (r *mapEnvironmentResolver) ResolveForCreate(_ context.Context, environmentID, workspaceID string) (core.EnvironmentAssignment, error) {
	if err, ok := r.errs[environmentID]; ok {
		return core.EnvironmentAssignment{}, err
	}
	env, ok := r.envs[environmentID]
	if !ok {
		return core.EnvironmentAssignment{}, core.ErrNotFound
	}
	if env.WorkspaceID != "" && env.WorkspaceID != workspaceID {
		return core.EnvironmentAssignment{}, core.ErrForbidden
	}
	return env, nil
}

func (r *mapEnvironmentResolver) RequirePlacement(_ context.Context, assignment core.EnvironmentAssignment) error {
	r.placed = append(r.placed, assignment.ID)
	if !assignment.Protected || r.admin {
		return nil
	}
	return core.PlacementRefusal(assignment.ID, core.ErrForbidden)
}

func TestRecoverEnvironmentID(t *testing.T) {
	const (
		srcEnvID    = "evm-source00000000000000"
		targetEnvID = "evm-target00000000000000"
		protEnvID   = "evm-prot0000000000000000"
		isoEnvID    = "evm-isolated000000000000"
		foreignEnv  = "evm-foreign0000000000000"
	)

	makeResolver := func(admin bool) *mapEnvironmentResolver {
		return &mapEnvironmentResolver{
			admin: admin,
			envs: map[string]core.EnvironmentAssignment{
				srcEnvID: {
					ID:          srcEnvID,
					ProjectID:   "prj-src",
					WorkspaceID: "tea-a",
					IPAllowList: []core.IPAllowListEntry{{CIDRBlock: "10.0.0.0/8"}},
				},
				targetEnvID: {
					ID:          targetEnvID,
					ProjectID:   "prj-target",
					WorkspaceID: "tea-a",
					IPAllowList: []core.IPAllowListEntry{{CIDRBlock: "192.0.2.0/24"}},
				},
				// Legacy env- spelling resolves to canonical evm- assignment.
				"env-target00000000000000": {
					ID:          targetEnvID,
					ProjectID:   "prj-target",
					WorkspaceID: "tea-a",
					IPAllowList: []core.IPAllowListEntry{{CIDRBlock: "192.0.2.0/24"}},
				},
				protEnvID: {
					ID:          protEnvID,
					ProjectID:   "prj-target",
					WorkspaceID: "tea-a",
					Protected:   true,
				},
				isoEnvID: {
					ID:                      isoEnvID,
					ProjectID:               "prj-iso",
					WorkspaceID:             "tea-a",
					NetworkIsolationEnabled: true,
				},
				foreignEnv: {
					ID:          foreignEnv,
					ProjectID:   "prj-other",
					WorkspaceID: "tea-b",
				},
			},
		}
	}

	seedSourceInEnv := func(t *testing.T, admin bool) (*Service, *mapEnvironmentResolver) {
		t.Helper()
		svc, src := backedUpSource(t, "basic-256mb")
		svc.Payment = &switchablePaymentGate{bound: true}
		src.Labels[core.LabelEnvironment] = srcEnvID
		src.Labels[core.LabelProject] = "prj-src"
		if err := svc.Client.Update(context.Background(), src); err != nil {
			t.Fatal(err)
		}
		res := makeResolver(admin)
		svc.Environments = res
		return svc, res
	}

	t.Run("explicit environmentId overrides source environment on every surface", func(t *testing.T) {
		for _, surface := range []string{"REST /recovery", "REST /recover", "GraphQL", "MCP"} {
			t.Run(surface, func(t *testing.T) {
				svc, _ := seedSourceInEnv(t, true)
				var gotID, gotEnvID string
				switch surface {
				case "REST /recovery":
					w := serveREST(svc, http.MethodPost, "/v1/postgres/dpg-src/recovery",
						`{"restoreName":"restored","environmentId":"`+targetEnvID+`"}`)
					if w.Code != http.StatusOK {
						t.Fatalf("POST /recovery = %d %s", w.Code, w.Body.String())
					}
					var body struct {
						ID            string `json:"id"`
						EnvironmentID string `json:"environmentId"`
					}
					if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
						t.Fatal(err)
					}
					gotID, gotEnvID = body.ID, body.EnvironmentID
				case "REST /recover":
					w := serveREST(svc, http.MethodPost, "/v1/postgres/dpg-src/recover",
						`{"name":"restored","environmentId":"env-target00000000000000"}`)
					if w.Code != http.StatusCreated {
						t.Fatalf("POST /recover = %d %s", w.Code, w.Body.String())
					}
					var body struct {
						ID            string `json:"id"`
						EnvironmentID string `json:"environmentId"`
					}
					if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
						t.Fatal(err)
					}
					gotID, gotEnvID = body.ID, body.EnvironmentID
				case "GraphQL":
					schema, err := pgGQLSchema(svc)
					if err != nil {
						t.Fatal(err)
					}
					res := graphql.Do(graphql.Params{
						Schema:         schema,
						Context:        ctxAs("user-a"),
						VariableValues: map[string]any{"e": targetEnvID},
						RequestString:  `mutation($e:String) { recoverDatabase(id:"dpg-src", name:"restored", environmentId:$e) { id environmentId } }`,
					})
					if len(res.Errors) > 0 {
						t.Fatalf("recoverDatabase errors = %v", res.Errors)
					}
					rec := res.Data.(map[string]any)["recoverDatabase"].(map[string]any)
					gotID, gotEnvID = rec["id"].(string), rec["environmentId"].(string)
				case "MCP":
					session, cleanup := pgMCPSession(t, svc)
					defer cleanup()
					res, err := session.CallTool(ctxAs("user-a"), &mcp.CallToolParams{
						Name: "recover_postgres",
						Arguments: map[string]any{
							"postgresId":    "dpg-src",
							"name":          "restored",
							"environmentId": targetEnvID,
						},
					})
					if err != nil || res.IsError {
						t.Fatalf("recover_postgres = %+v, err=%v", res, err)
					}
					var view PostgresView
					if err := json.Unmarshal([]byte(res.Content[0].(*mcp.TextContent).Text), &view); err != nil {
						t.Fatal(err)
					}
					gotID, gotEnvID = view.ID, view.EnvironmentID
				}
				if gotEnvID != id.EnvironmentPublicID(targetEnvID) {
					t.Fatalf("response environmentId = %q, want %q", gotEnvID, targetEnvID)
				}
				var persisted appv1alpha1.Database
				if err := svc.Client.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: gotID}, &persisted); err != nil {
					t.Fatal(err)
				}
				if persisted.Labels[core.LabelEnvironment] != targetEnvID || persisted.Labels[core.LabelProject] != "prj-target" {
					t.Fatalf("labels = %v, want env=%s project=prj-target", persisted.Labels, targetEnvID)
				}
				if len(persisted.Spec.EnvironmentIPAllowList) != 1 || persisted.Spec.EnvironmentIPAllowList[0] != "192.0.2.0/24" {
					t.Fatalf("EnvironmentIPAllowList = %v, want [192.0.2.0/24]", persisted.Spec.EnvironmentIPAllowList)
				}
			})
		}
	})

	t.Run("omitted environmentId inherits source environment", func(t *testing.T) {
		svc, _ := seedSourceInEnv(t, true)
		view, err := svc.Recover(ctxAs("user-a"), "dpg-src", RecoverRequest{Name: "restored"})
		if err != nil {
			t.Fatal(err)
		}
		if view.EnvironmentID != srcEnvID || view.ProjectID != "prj-src" {
			t.Fatalf("view = %+v, want source env %q and project prj-src", view, srcEnvID)
		}
	})

	t.Run("foreign and unknown environmentId are refused identically to CreatePostgres", func(t *testing.T) {
		for _, tc := range []struct {
			name  string
			envID string
			want  error
		}{
			{name: "foreign", envID: foreignEnv, want: core.ErrForbidden},
			{name: "unknown", envID: "evm-missing0000000000000", want: core.ErrNotFound},
		} {
			t.Run(tc.name, func(t *testing.T) {
				svc, _ := seedSourceInEnv(t, true)
				_, err := svc.Recover(ctxAs("user-a"), "dpg-src", RecoverRequest{Name: "restored", EnvironmentID: tc.envID})
				if !errors.Is(err, tc.want) {
					t.Fatalf("Recover(env=%s) = %v, want %v", tc.envID, err, tc.want)
				}
				var list appv1alpha1.DatabaseList
				if err := svc.Client.List(context.Background(), &list); err != nil || len(list.Items) != 1 {
					t.Fatalf("refused recovery wrote a database: count=%d err=%v", len(list.Items), err)
				}
			})
		}
	})

	t.Run("protected target environment requires Admin", func(t *testing.T) {
		for _, admin := range []bool{false, true} {
			svc, res := seedSourceInEnv(t, admin)
			view, err := svc.Recover(ctxAs("user-a"), "dpg-src", RecoverRequest{Name: "restored", EnvironmentID: protEnvID})
			if len(res.placed) != 1 || res.placed[0] != protEnvID {
				t.Fatalf("admin=%v: placed = %v, want [%s]", admin, res.placed, protEnvID)
			}
			var list appv1alpha1.DatabaseList
			if listErr := svc.Client.List(context.Background(), &list); listErr != nil {
				t.Fatal(listErr)
			}
			if !admin {
				var coded *core.CodedError
				if !errors.As(err, &coded) || coded.Code != core.ProtectedPlacementCode || !errors.Is(err, core.ErrForbidden) {
					t.Fatalf("non-admin recovery into protected target = %v, want %s", err, core.ProtectedPlacementCode)
				}
				if len(list.Items) != 1 {
					t.Fatalf("refused recovery wrote a database: count=%d", len(list.Items))
				}
				continue
			}
			if err != nil || view.EnvironmentID != protEnvID {
				t.Fatalf("admin recovery into protected target = %+v, err=%v", view, err)
			}
		}
	})

	t.Run("protected source environment requires Admin even when explicit unprotected environmentId is supplied", func(t *testing.T) {
		for _, surface := range []string{"REST /recovery", "REST /recover", "GraphQL", "MCP"} {
			t.Run(surface, func(t *testing.T) {
				for _, admin := range []bool{false, true} {
					svc, src := backedUpSource(t, "basic-256mb")
					svc.Payment = &switchablePaymentGate{bound: true}
					src.Labels[core.LabelEnvironment] = protEnvID
					src.Labels[core.LabelProject] = "prj-target"
					if err := svc.Client.Update(context.Background(), src); err != nil {
						t.Fatal(err)
					}
					svc.Environments = makeResolver(admin)

					var refused bool
					var errMsg string
					switch surface {
					case "REST /recovery":
						w := serveREST(svc, http.MethodPost, "/v1/postgres/dpg-src/recovery",
							`{"restoreName":"restored","environmentId":"`+targetEnvID+`"}`)
						refused = w.Code == http.StatusForbidden && strings.Contains(w.Body.String(), core.ProtectedPlacementCode)
						if admin && w.Code != http.StatusOK {
							t.Fatalf("admin POST /recovery = %d %s", w.Code, w.Body.String())
						}
						errMsg = w.Body.String()
					case "REST /recover":
						w := serveREST(svc, http.MethodPost, "/v1/postgres/dpg-src/recover",
							`{"name":"restored","environmentId":"`+targetEnvID+`"}`)
						refused = w.Code == http.StatusForbidden && strings.Contains(w.Body.String(), core.ProtectedPlacementCode)
						if admin && w.Code != http.StatusCreated {
							t.Fatalf("admin POST /recover = %d %s", w.Code, w.Body.String())
						}
						errMsg = w.Body.String()
					case "GraphQL":
						schema, err := pgGQLSchema(svc)
						if err != nil {
							t.Fatal(err)
						}
						res := graphql.Do(graphql.Params{
							Schema:         schema,
							Context:        ctxAs("user-a"),
							VariableValues: map[string]any{"e": targetEnvID},
							RequestString:  `mutation($e:String) { recoverDatabase(id:"dpg-src", name:"restored", environmentId:$e) { id environmentId } }`,
						})
						if admin && len(res.Errors) > 0 {
							t.Fatalf("admin recoverDatabase errors = %v", res.Errors)
						}
						if !admin && len(res.Errors) > 0 {
							if ext := res.Errors[0].Extensions; ext != nil && ext["code"] == core.ProtectedPlacementCode {
								refused = true
							}
							errMsg = res.Errors[0].Message
						}
					case "MCP":
						session, cleanup := pgMCPSession(t, svc)
						res, err := session.CallTool(ctxAs("user-a"), &mcp.CallToolParams{
							Name: "recover_postgres",
							Arguments: map[string]any{
								"postgresId":    "dpg-src",
								"name":          "restored",
								"environmentId": targetEnvID,
							},
						})
						cleanup()
						if err != nil {
							t.Fatal(err)
						}
						if admin && res.IsError {
							t.Fatalf("admin recover_postgres error: %+v", res.Content)
						}
						if !admin && res.IsError {
							txt := res.Content[0].(*mcp.TextContent).Text
							refused = strings.Contains(txt, core.ProtectedPlacementCode)
							errMsg = txt
						}
					}

					var list appv1alpha1.DatabaseList
					if err := svc.Client.List(context.Background(), &list); err != nil {
						t.Fatal(err)
					}
					if !admin {
						if !refused {
							t.Fatalf("%s non-admin leaving protected source = %q, want %s", surface, errMsg, core.ProtectedPlacementCode)
						}
						if len(list.Items) != 1 {
							t.Fatalf("%s refused recovery wrote a database: count=%d", surface, len(list.Items))
						}
					} else if len(list.Items) != 2 {
						t.Fatalf("%s admin recovery wrote %d databases, want 2", surface, len(list.Items))
					}
				}
			})
		}
	})

	t.Run("isolated source environment requires Admin to leave via explicit environmentId", func(t *testing.T) {
		for _, admin := range []bool{false, true} {
			svc, src := backedUpSource(t, "basic-256mb")
			svc.Payment = &switchablePaymentGate{bound: true}
			src.Labels[core.LabelEnvironment] = isoEnvID
			src.Labels[core.LabelProject] = "prj-iso"
			if err := svc.Client.Update(context.Background(), src); err != nil {
				t.Fatal(err)
			}
			svc.Environments = makeResolver(admin)

			view, err := svc.Recover(ctxAs("user-a"), "dpg-src", RecoverRequest{Name: "restored", EnvironmentID: targetEnvID})
			if !admin {
				var coded *core.CodedError
				if !errors.As(err, &coded) || coded.Code != core.ProtectedPlacementCode || !errors.Is(err, core.ErrForbidden) {
					t.Fatalf("non-admin leaving isolated source = %v, want %s", err, core.ProtectedPlacementCode)
				}
				// Recovering in place (omitting environmentId) keeps the isolated boundary and stays allowed.
				inPlace, err := svc.Recover(ctxAs("user-a"), "dpg-src", RecoverRequest{Name: "in-place"})
				if err != nil || inPlace.EnvironmentID != isoEnvID {
					t.Fatalf("non-admin in-place recovery of isolated source = %+v, %v", inPlace, err)
				}
				continue
			}
			if err != nil || view.EnvironmentID != targetEnvID {
				t.Fatalf("admin leaving isolated source = %+v, %v", view, err)
			}
		}
	})
}

// w34-routine/061 (Postgres slice): CreatePostgres and Recover with an explicit
// environmentId require KeyProjectsMove (projects.move), while plain CreatePostgres
// and omitted-environmentId Recover succeed on postgres:read_write alone.
func TestCreatePostgresAndRecoverExplicitEnvironmentRequireProjectsMove(t *testing.T) {
	const (
		srcEnvID    = "evm-source00000000000000"
		targetEnvID = "evm-target00000000000000"
	)
	resolver := &mapEnvironmentResolver{
		admin: true,
		envs: map[string]core.EnvironmentAssignment{
			srcEnvID:    {ID: srcEnvID, ProjectID: "prj-src", WorkspaceID: "tea-a"},
			targetEnvID: {ID: targetEnvID, ProjectID: "prj-target", WorkspaceID: "tea-a"},
		},
	}
	grants := coretest.KeyGrants{
		"key-pg-only": core.KeyGrantFromEntries([]string{"postgres:read_write"}),
		"key-pg-proj": core.KeyGrantFromEntries([]string{"postgres:read_write", "projects:read_write"}),
	}
	keyCtx := func(clientID string) context.Context {
		return core.WithIdentity(context.Background(), core.Identity{Subject: clientID, ClientID: clientID, Method: core.MethodOAuth2})
	}
	assertProjectsMoveDenied := func(t *testing.T, label string, err error) {
		t.Helper()
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != core.KeyPermissionDeniedCode || !errors.Is(err, core.ErrForbidden) {
			t.Fatalf("%s = %v, want %s", label, err, core.KeyPermissionDeniedCode)
		}
		if req, _ := coded.Params["required"].([]string); len(req) != 1 || req[0] != string(core.KeyProjectsMove) {
			t.Errorf("%s required = %v, want [%s]", label, coded.Params["required"], core.KeyProjectsMove)
		}
	}

	t.Run("CreatePostgres", func(t *testing.T) {
		svc, _ := newService()
		svc.Workspace = coretest.Members{"key-pg-only": {"tea-a"}, "key-pg-proj": {"tea-a"}}
		svc.Environments = resolver
		svc.KeyGrants = grants

		_, err := svc.CreatePostgres(keyCtx("key-pg-only"), CreatePostgresRequest{
			Name: "byp-pg", Plan: "free", EnvironmentID: targetEnvID, DryRun: true,
		})
		assertProjectsMoveDenied(t, "CreatePostgres with environmentId on postgres:read_write", err)

		if _, err := svc.CreatePostgres(keyCtx("key-pg-only"), CreatePostgresRequest{
			Name: "plain-pg", Plan: "free", DryRun: true,
		}); err != nil {
			t.Fatalf("CreatePostgres without environmentId on postgres:read_write: %v", err)
		}
		if _, err := svc.CreatePostgres(keyCtx("key-pg-proj"), CreatePostgresRequest{
			Name: "moved-pg", Plan: "free", EnvironmentID: targetEnvID, DryRun: true,
		}); err != nil {
			t.Fatalf("CreatePostgres with environmentId on postgres+projects:read_write: %v", err)
		}
	})

	t.Run("Recover", func(t *testing.T) {
		svc, src := backedUpSource(t, "basic-256mb")
		svc.Payment = &switchablePaymentGate{bound: true}
		src.Labels[core.LabelEnvironment] = srcEnvID
		src.Labels[core.LabelProject] = "prj-src"
		if err := svc.Client.Update(context.Background(), src); err != nil {
			t.Fatal(err)
		}
		svc.Environments = resolver
		svc.KeyGrants = grants

		_, err := svc.Recover(keyCtx("key-pg-only"), "dpg-src", RecoverRequest{
			Name: "byp-rec", EnvironmentID: targetEnvID,
		})
		assertProjectsMoveDenied(t, "Recover with explicit environmentId on postgres:read_write", err)

		// Omitted environmentId inherits the source environment and needs no projects.move.
		if _, err := svc.Recover(keyCtx("key-pg-only"), "dpg-src", RecoverRequest{
			Name: "inherit-rec",
		}); err != nil {
			t.Fatalf("Recover omitting environmentId on postgres:read_write: %v", err)
		}
		if _, err := svc.Recover(keyCtx("key-pg-proj"), "dpg-src", RecoverRequest{
			Name: "moved-rec", EnvironmentID: targetEnvID,
		}); err != nil {
			t.Fatalf("Recover with explicit environmentId on postgres+projects:read_write: %v", err)
		}
	})
}

// settlingEnvironment is an environment whose access settings a new member is
// settled to, or cannot be.
type settlingEnvironment struct {
	fixedCreateEnvironment
	settleErr error
	settled   []string
}

func (r *settlingEnvironment) SettleMember(_ context.Context, _, environmentID string, isolated bool, ipLayer []string) error {
	r.settled = append(r.settled, fmt.Sprintf("%s isolated=%v %v", environmentID, isolated, ipLayer))
	return r.settleErr
}

// A recovery is settled to its environment's access settings with the ones it
// was created with. One that cannot be leaves no database, so the same request
// can be sent again (w34-routine/635).
func TestARecoveryThatCannotBeSettledInItsEnvironmentLeavesNoDatabase(t *testing.T) {
	svc, _ := backedUpSource(t, "basic-256mb")
	env := &settlingEnvironment{settleErr: core.ErrConflict, fixedCreateEnvironment: fixedCreateEnvironment{assignment: core.EnvironmentAssignment{
		ID: "env-prod", ProjectID: "prj-shop", WorkspaceID: "tea-a", NetworkIsolationEnabled: true,
		IPAllowList: []core.IPAllowListEntry{{CIDRBlock: "203.0.113.1/32"}},
	}}}
	svc.Environments = env
	for _, want := range []struct {
		err       error
		databases int // the source among them
	}{{core.ErrConflict, 1}, {nil, 2}} {
		env.settleErr = want.err
		if _, err := svc.Recover(ctxAs("user-a"), "dpg-src", RecoverRequest{Name: "restored", EnvironmentID: "env-prod"}); !errors.Is(err, want.err) {
			t.Fatalf("recovery = %v, want %v", err, want.err)
		}
		var databases appv1alpha1.DatabaseList
		if err := svc.Client.List(t.Context(), &databases); err != nil {
			t.Fatal(err)
		}
		if len(databases.Items) != want.databases {
			t.Errorf("the recovery that answered %v left %d databases, want %d", want.err, len(databases.Items), want.databases)
		}
	}
	if want := "env-prod isolated=true [203.0.113.1/32]"; !slices.Equal(env.settled, []string{want, want}) {
		t.Errorf("settled %v, want %q for each recovery", env.settled, want)
	}
}
