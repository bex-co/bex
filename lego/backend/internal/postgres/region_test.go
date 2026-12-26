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
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestCreatePostgresRegionPolicyAcrossSurfaces pins w8/152's one region
// policy on Postgres create: a Render region is accepted and the database is
// placed in BEX_REGION; anything else, BEX_REGION's own spelling included, is
// a 400 that names no bex placement, on REST, GraphQL and MCP alike (w8/415),
// on REST in the words of Render's own create (w6/400). The create's answer
// and every later read report the Render region it was created with, as
// Render's do (w9/105: Render's Terraform provider aborts an apply that reads
// back another region), and frankfurt when it named none (ADR128, w10/m1020;
// it was Render's default, oregon, under w8/m784). Every create records the
// data center its region maps to, fsn1.
func TestCreatePostgresRegionPolicyAcrossSurfaces(t *testing.T) {
	type outcome struct{ id, region, err string }
	surfaces := map[string]func(t *testing.T, svc *Service, name, region string) outcome{
		"REST": func(t *testing.T, svc *Service, name, region string) outcome {
			body := map[string]any{"name": name, "plan": "free", "version": "16"}
			if region != "" {
				body["region"] = region
			}
			raw, _ := json.Marshal(body)
			w := serveREST(svc, http.MethodPost, "/v1/postgres", string(raw))
			if w.Code != http.StatusCreated {
				return outcome{err: fmt.Sprintf("%d %s", w.Code, w.Body.String())}
			}
			created := decodeMap(t, w.Body.Bytes())
			id, _ := created["id"].(string)
			answered, _ := created["region"].(string)
			return outcome{id: id, region: answered}
		},
		"GraphQL": func(t *testing.T, svc *Service, name, region string) outcome {
			schema, err := pgGQLSchema(svc)
			if err != nil {
				t.Fatalf("schema: %v", err)
			}
			arg := ""
			if region != "" {
				arg = fmt.Sprintf(", region: %q", region)
			}
			res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
				RequestString: fmt.Sprintf(`mutation { createDatabase(name: %q, plan: "free"%s) { id region } }`, name, arg)})
			if len(res.Errors) > 0 {
				return outcome{err: res.Errors[0].Message}
			}
			created := res.Data.(map[string]any)["createDatabase"].(map[string]any)
			return outcome{id: created["id"].(string), region: created["region"].(string)}
		},
		"MCP": func(t *testing.T, svc *Service, name, region string) outcome {
			cs, done := pgMCPSession(t, svc)
			defer done()
			args := map[string]any{"name": name, "plan": "free", "version": 16}
			if region != "" {
				args["region"] = region
			}
			res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "create_postgres", Arguments: args})
			if err != nil {
				t.Fatalf("create_postgres: %v", err)
			}
			if res.IsError {
				var b strings.Builder
				for _, c := range res.Content {
					if text, ok := c.(*mcp.TextContent); ok {
						b.WriteString(text.Text)
					}
				}
				return outcome{err: b.String()}
			}
			var out struct {
				ID     string `json:"id"`
				Region string `json:"region"`
			}
			raw, _ := json.Marshal(res.StructuredContent)
			_ = json.Unmarshal(raw, &out)
			return outcome{id: out.ID, region: out.Region}
		},
	}
	for surface, create := range surfaces {
		t.Run(surface, func(t *testing.T) {
			for i, tc := range []struct {
				region string
				ok     bool
				want   string
			}{
				{"oregon", true, "oregon"},
				{"frankfurt", true, "frankfurt"},
				{"singapore", true, "singapore"},
				{"", true, "frankfurt"},
				{"fsn1", false, ""},
				{"Vietnam", false, ""},
			} {
				svc, _ := newService()
				got := create(t, svc, fmt.Sprintf("db-%d", i), tc.region)
				if (got.err == "") != tc.ok {
					t.Errorf("region %q: err=%q, want ok=%v", tc.region, got.err, tc.ok)
					continue
				}
				if !tc.ok {
					if surface == "MCP" {
						// Render's create tool relays its REST create's refusal (w6/415).
						if !strings.HasPrefix(got.err, "received response code 400: ") || !strings.HasSuffix(got.err, " must be one of [frankfurt, ohio, oregon, singapore, virginia]") {
							t.Errorf("region %q: error = %q, want Render's create refusal relayed", tc.region, got.err)
						}
						continue
					}
					if surface == "REST" {
						// Render's own create's words (w6/400).
						if !strings.Contains(got.err, "must be one of [frankfurt, ohio, oregon, singapore, virginia]") {
							t.Errorf("region %q: error = %q, want Render's create refusal listing its regions", tc.region, got.err)
						}
						continue
					}
					if !strings.Contains(got.err, "region must be one of: frankfurt, ohio, oregon, singapore, virginia") || strings.Contains(got.err, "fsn1") {
						t.Errorf("region %q: error = %q, want the shared region message and no placement", tc.region, got.err)
					}
					continue
				}
				if got.region != tc.want {
					t.Errorf("region %q: create answered region %q, want %q", tc.region, got.region, tc.want)
				}
				v, err := svc.GetPostgres(context.Background(), got.id)
				if err != nil || v.Region != tc.want {
					t.Errorf("region %q: readback region = %q (err %v), want %q", tc.region, v.Region, err, tc.want)
				}
				if v.DataCenter.ID != "fsn1" {
					t.Errorf("region %q: readback data center = %q, want fsn1", tc.region, v.DataCenter.ID)
				}
				var stored appv1alpha1.DatabaseList
				if err := svc.Client.List(context.Background(), &stored); err != nil || len(stored.Items) != 1 {
					t.Fatalf("region %q: stored %d (err %v), want 1", tc.region, len(stored.Items), err)
				}
				if got := stored.Items[0].Annotations; got[resourcemeta.AnnotRegion] != tc.want || got[resourcemeta.AnnotDataCenter] != "fsn1" {
					t.Errorf("region %q: the created resource records %v, want region %q and data center fsn1", tc.region, got, tc.want)
				}
			}
		})
	}
}

// A point-in-time recovery is a new database in its source's placement, so it
// reads back the region its source was created with (w9/105).
func TestRecoverReadsBackTheSourcesRegion(t *testing.T) {
	ctx := context.Background()
	svc, cl := newServicePostgresResources()
	src := seedDatabaseSpec(t, cl, "src-db", appv1alpha1.DatabaseSpec{Plan: "basic-1gb", StorageGB: 10}, true)
	resourcemeta.StampRegion(src, "ohio")
	if err := cl.Update(ctx, src); err != nil {
		t.Fatal(err)
	}
	seedBarmanRecoveryWindow(t, cl, "src-db", "2026-07-01T00:00:00Z", "2026-07-10T00:00:00Z")
	v, err := svc.Recover(ctx, "src-db", RecoverRequest{Name: "restored-db", TargetTime: new("2026-07-09T10:00:00Z")})
	if err != nil {
		t.Fatalf("Recover: %v", err)
	}
	restored, err := svc.GetPostgres(ctx, v.ID)
	if err != nil || restored.Region != "ohio" {
		t.Errorf("restored region = %q (err %v), want the source's ohio", restored.Region, err)
	}
}

// A recovery of a source that records no region (created without one before
// w10/m1020) reads back the source's oregon, not frankfurt, the region a new
// create that names none is given, and records the data center fsn1.
func TestRecoverOfAnUnstampedSourceReadsBackOregon(t *testing.T) {
	ctx := context.Background()
	svc, cl := newServicePostgresResources()
	seedDatabaseSpec(t, cl, "legacy-db", appv1alpha1.DatabaseSpec{Plan: "basic-1gb", StorageGB: 10}, true)
	seedBarmanRecoveryWindow(t, cl, "legacy-db", "2026-07-01T00:00:00Z", "2026-07-10T00:00:00Z")
	v, err := svc.Recover(ctx, "legacy-db", RecoverRequest{Name: "restored-legacy", TargetTime: new("2026-07-09T10:00:00Z")})
	if err != nil {
		t.Fatalf("Recover: %v", err)
	}
	restored, err := svc.GetPostgres(ctx, v.ID)
	if err != nil || restored.Region != "oregon" || restored.DataCenter.ID != "fsn1" {
		t.Errorf("restored region = %q, data center = %q (err %v), want the source's oregon in fsn1", restored.Region, restored.DataCenter.ID, err)
	}
	var stored appv1alpha1.DatabaseList
	if err := cl.List(ctx, &stored); err != nil {
		t.Fatal(err)
	}
	for _, d := range stored.Items {
		if d.Name == v.ID {
			if got := d.Annotations; got[resourcemeta.AnnotRegion] != "oregon" || got[resourcemeta.AnnotDataCenter] != "fsn1" {
				t.Errorf("the recovery records %v, want region oregon and data center fsn1", got)
			}
			return
		}
	}
	t.Fatalf("no stored Database named %s", v.ID)
}
