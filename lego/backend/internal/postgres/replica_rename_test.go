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
	"k8s.io/apimachinery/pkg/util/validation"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A replica's id, objects and history take its key, so a rename changes only
// its name (w6/m1160). These tests pin bex-api's half: resolving, reporting,
// admitting and renaming replicas by their key.

// renameEastInCR renames the fixture's replica east to name the way a rename
// stores it, keeping east as its key.
func renameEastInCR(t *testing.T, svc *Service, primaryID, name string) {
	t.Helper()
	db := getDatabase(t, svc.Client, primaryID)
	db.Spec.ReadReplicas[0] = appv1alpha1.DatabaseReadReplica{Name: name, Key: "east", RestartedAt: "2026-12-12T09:00:00Z"}
	db.Status.ExternalCertificate = appv1alpha1.DBExternalCertificatePubliclyTrusted
	if err := svc.Client.Update(context.Background(), db); err != nil {
		t.Fatal(err)
	}
}

// A renamed replica answers under the id it was created with, everywhere a
// replica id is read, with its new name; its new name is no id.
func TestARenamedReplicaAnswersUnderItsKey(t *testing.T) {
	svc, primaryID, eastID := newReplicaTestService(t)
	renameEastInCR(t, svc, primaryID, "reports")

	res := serveREST(svc, http.MethodGet, "/v1/postgres/"+eastID, "")
	var detail map[string]any
	if err := json.Unmarshal(res.Body.Bytes(), &detail); err != nil || res.Code != http.StatusOK {
		t.Fatalf("GET %s = %d %s", eastID, res.Code, res.Body)
	}
	if detail["id"] != eastID || detail["name"] != "reports" || detail["status"] != "available" ||
		detail["dashboardUrl"] != "https://dashboard.bex.co/d/"+eastID {
		t.Errorf("GET renamed replica = %v, want id %s, name reports, its own status and page", detail, eastID)
	}
	if res := serveREST(svc, http.MethodGet, "/v1/postgres/"+core.ReadReplicaID(primaryID, "reports"), ""); res.Code != http.StatusNotFound {
		t.Errorf("GET by the new name = %d, want 404", res.Code)
	}

	var primary struct {
		ReadReplicas []struct{ ID, Name string } `json:"readReplicas"`
	}
	res = serveREST(svc, http.MethodGet, "/v1/postgres/"+primaryID, "")
	if err := json.Unmarshal(res.Body.Bytes(), &primary); err != nil {
		t.Fatal(err)
	}
	if len(primary.ReadReplicas) != 2 || primary.ReadReplicas[0].ID != eastID || primary.ReadReplicas[0].Name != "reports" {
		t.Errorf("the Postgres's readReplicas = %+v, want %s named reports first", primary.ReadReplicas, eastID)
	}

	schema, err := pgGQLSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	gql := graphql.Do(graphql.Params{Schema: schema, Context: ctxAs("user-a"),
		RequestString: fmt.Sprintf(`{ database(id: %q) { id name role } }`, eastID)})
	if len(gql.Errors) != 0 {
		t.Fatalf("GraphQL errors: %v", gql.Errors)
	}
	if got := gql.Data.(map[string]any)["database"].(map[string]any); got["id"] != eastID || got["name"] != "reports" {
		t.Errorf("GraphQL database(replica) = %v", got)
	}

	var mcpGet map[string]any
	rendertest.DecodeMCPText(t, pgMCPCall(t, svc)("get_postgres", map[string]any{"postgresId": eastID}), &mcpGet)
	if mcpGet["id"] != eastID || mcpGet["name"] != "reports" {
		t.Errorf("MCP get_postgres(replica) = %v", mcpGet)
	}

	seedReplicaSecrets(t, svc, primaryID)
	info, err := svc.PostgresConnectionInfo(ctxAs("user-a"), eastID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(info.InternalConnectionString, "@"+primaryID+"-ro-east.default.svc") {
		t.Errorf("renamed replica's internal URL = %q, want its key's host", info.InternalConnectionString)
	}
	primaryInfo, err := svc.PostgresConnectionInfo(ctxAs("user-a"), primaryID)
	if err != nil {
		t.Fatal(err)
	}
	if rcs := primaryInfo.ReadReplicaConnectionStrings; len(rcs) == 0 || rcs[0].Name != "reports" ||
		!strings.Contains(rcs[0].InternalConnectionString, primaryID+"-ro-east.default.svc") {
		t.Errorf("the Postgres's replica strings = %+v, want reports on its key's host", rcs)
	}
}

// Render replaces a replica set by name: a set that names the renamed
// replica keeps it, with its key and its restart stamp, and a new replica
// named after its former name gets an id of its own.
func TestAReplicaSetReplacedByNameKeepsKeys(t *testing.T) {
	for _, surface := range []string{"REST", "GraphQL", "MCP"} {
		t.Run(surface, func(t *testing.T) {
			svc, primaryID, eastID := newReplicaTestService(t)
			renameEastInCR(t, svc, primaryID, "reports")
			if names, code := replicaSetCall(t, svc, surface, primaryID, []string{"reports", "west"}, false); code != "" || !slices.Equal(names, []string{"reports", "west"}) {
				t.Fatalf("keeping both = %v %q", names, code)
			}
			db := getDatabase(t, svc.Client, primaryID)
			if got := db.Spec.ReadReplicas[0]; got != (appv1alpha1.DatabaseReadReplica{Name: "reports", Key: "east", RestartedAt: "2026-12-12T09:00:00Z"}) {
				t.Errorf("kept replica = %+v, want its key and restart stamp", got)
			}

			if _, code := replicaSetCall(t, svc, surface, primaryID, []string{"reports", "west", "east"}, false); code != "" {
				t.Fatalf("adding east beside the renamed replica = %q", code)
			}
			db = getDatabase(t, svc.Client, primaryID)
			added := db.Spec.ReadReplicas[2]
			if added.Name != "east" || added.IDKey() == "east" || added.IDKey() == "west" {
				t.Fatalf("new replica east = %+v, want a key of its own", added)
			}
			for _, id := range []string{eastID, core.ReadReplicaID(primaryID, added.IDKey())} {
				if res := serveREST(svc, http.MethodGet, "/v1/postgres/"+id, ""); res.Code != http.StatusOK {
					t.Errorf("GET %s = %d, want both replicas reachable", id, res.Code)
				}
			}
		})
	}
}

func TestReplaceReadReplicas(t *testing.T) {
	long := strings.Repeat("x", readReplicaNameMaxLength)
	for _, tc := range []struct {
		name            string
		current, wanted []appv1alpha1.DatabaseReadReplica
		want            []appv1alpha1.DatabaseReadReplica
	}{
		{"a new set takes its names",
			nil, []appv1alpha1.DatabaseReadReplica{{Name: "a"}, {Name: "b"}},
			[]appv1alpha1.DatabaseReadReplica{{Name: "a"}, {Name: "b"}}},
		{"a kept replica keeps its key and stamp, in the order asked",
			[]appv1alpha1.DatabaseReadReplica{{Name: "c"}, {Name: "b", Key: "a", RestartedAt: "t"}},
			[]appv1alpha1.DatabaseReadReplica{{Name: "b"}, {Name: "c"}},
			[]appv1alpha1.DatabaseReadReplica{{Name: "b", Key: "a", RestartedAt: "t"}, {Name: "c"}}},
		{"a renamed replica's former name gets a key of its own",
			[]appv1alpha1.DatabaseReadReplica{{Name: "b", Key: "a"}},
			[]appv1alpha1.DatabaseReadReplica{{Name: "b"}, {Name: "a"}},
			[]appv1alpha1.DatabaseReadReplica{{Name: "b", Key: "a"}, {Name: "a", Key: "a-2"}}},
		{"even while the renamed one is removed",
			[]appv1alpha1.DatabaseReadReplica{{Name: "b", Key: "a"}},
			[]appv1alpha1.DatabaseReadReplica{{Name: "a"}},
			[]appv1alpha1.DatabaseReadReplica{{Name: "a", Key: "a-2"}}},
		{"a fresh key skips every key in use",
			[]appv1alpha1.DatabaseReadReplica{{Name: "b", Key: "a"}, {Name: "c", Key: "a-2"}},
			[]appv1alpha1.DatabaseReadReplica{{Name: "a"}, {Name: "a-3"}},
			[]appv1alpha1.DatabaseReadReplica{{Name: "a", Key: "a-4"}, {Name: "a-3"}}},
		{"a fresh key fits the id's label",
			[]appv1alpha1.DatabaseReadReplica{{Name: "y", Key: long}},
			[]appv1alpha1.DatabaseReadReplica{{Name: long}},
			[]appv1alpha1.DatabaseReadReplica{{Name: long, Key: long[:readReplicaNameMaxLength-2] + "-2"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := ReplaceReadReplicas(tc.current, tc.wanted)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("ReplaceReadReplicas = %+v, want %+v", got, tc.want)
			}
			for _, r := range got {
				if label := core.ReadReplicaID("dpg-d0000000000000000000", r.IDKey()); len(validation.IsDNS1123Label(label)) != 0 {
					t.Errorf("replica %+v's id %q is no DNS label", r, label)
				}
			}
		})
	}
}

// A replica a rename keys by its former name is kept as it is: its new
// free-form name passes, and it adds no instance, so a legacy set outside
// the plan's replica policy is not refused for it. A new replica's name still
// has to form its hostname.
func TestAdmissionKeepsARenamedReplica(t *testing.T) {
	current := &appv1alpha1.Database{Spec: appv1alpha1.DatabaseSpec{Plan: "free", StorageGB: 1,
		ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "a"}}}}
	renamed := current.Spec
	renamed.ReadReplicas = []appv1alpha1.DatabaseReadReplica{{Name: "Reports (EU)", Key: "a"}}
	if err := CheckDatabaseAdmission(current, renamed); err != nil {
		t.Errorf("renaming a legacy replica = %v, want admitted", err)
	}
	added := renamed
	added.ReadReplicas = append(slices.Clone(renamed.ReadReplicas), appv1alpha1.DatabaseReadReplica{Name: "b"})
	if err := CheckDatabaseAdmission(current, added); err == nil {
		t.Error("adding a replica on a plan without replicas was admitted")
	}

	paid := &appv1alpha1.Database{Spec: appv1alpha1.DatabaseSpec{Plan: "basic-1gb", StorageGB: 10,
		ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "Reports (EU)", Key: "a"}}}}
	for name, set := range map[string][]appv1alpha1.DatabaseReadReplica{
		"a new name that is no hostname": {{Name: "Reports (EU)", Key: "a"}, {Name: "Bad Name"}},
		"a key that is no hostname":      {{Name: "Reports (EU)", Key: "a"}, {Name: "b", Key: "B_"}},
		"a repeated key":                 {{Name: "Reports (EU)", Key: "a"}, {Name: "b", Key: "a"}},
		"a repeated name":                {{Name: "Reports (EU)", Key: "a"}, {Name: "Reports (EU)", Key: "c"}},
	} {
		next := paid.Spec
		next.ReadReplicas = set
		var coded *core.CodedError
		if err := CheckDatabaseAdmission(paid, next); !errors.As(err, &coded) || !strings.HasPrefix(coded.Code, "POSTGRES_READ_REPLICA_NAME_") {
			t.Errorf("%s = %v, want a read replica name refusal", name, err)
		}
	}
}

// renameCall renames id to name on one surface and answers the response's
// id and name, or the refusal's code.
func renameCall(t *testing.T, svc *Service, surface, id, name string, dryRun bool) (gotID, gotName, code string) {
	t.Helper()
	var view struct{ ID, Name string }
	switch surface {
	case "REST":
		body, _ := json.Marshal(map[string]any{"name": name, "dryRun": dryRun})
		res := serveREST(svc, http.MethodPatch, "/v1/postgres/"+id, string(body))
		if res.Code != http.StatusOK {
			var out struct{ Code string }
			_ = json.Unmarshal(res.Body.Bytes(), &out)
			return "", "", fmt.Sprintf("%d %s", res.Code, out.Code)
		}
		if err := json.Unmarshal(res.Body.Bytes(), &view); err != nil {
			t.Fatal(err)
		}
	case "GraphQL":
		schema, err := pgGQLSchema(svc)
		if err != nil {
			t.Fatal(err)
		}
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctxAs("user-a"),
			VariableValues: map[string]any{"id": id, "name": name, "dryRun": dryRun},
			RequestString:  `mutation($id:String!, $name:String!, $dryRun:Boolean) { renameDatabase(id:$id, name:$name, dryRun:$dryRun) { id name } }`})
		if len(res.Errors) != 0 {
			code, _ := res.Errors[0].Extensions["code"].(string)
			return "", "", code
		}
		body, _ := json.Marshal(res.Data.(map[string]any)["renameDatabase"])
		if err := json.Unmarshal(body, &view); err != nil {
			t.Fatal(err)
		}
	case "MCP":
		session, cleanup := pgMCPSession(t, svc)
		defer cleanup()
		res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "update_postgres",
			Arguments: map[string]any{"postgresId": id, "name": name, "dryRun": dryRun}})
		if err != nil {
			t.Fatal(err)
		}
		if res.IsError {
			return "", "", admissionMCPErrorCode(t, res)
		}
		body, _ := json.Marshal(res.StructuredContent)
		if err := json.Unmarshal(body, &view); err != nil {
			t.Fatal(err)
		}
	}
	return view.ID, view.Name, ""
}

// Renaming a replica by its id on GraphQL, REST and MCP changes its name
// alone: the id answers with the new name, the CR stores the former name as
// the key, a dry run writes nothing, and a name another replica has is
// refused as a primary's duplicate name is.
func TestRenamingAReplicaKeepsItsID(t *testing.T) {
	for _, surface := range []string{"REST", "GraphQL", "MCP"} {
		t.Run(surface, func(t *testing.T) {
			svc, primaryID, eastID := newReplicaTestService(t)
			sink := &webhookAuditSink{}
			svc.Audit = sink
			if gotID, gotName, code := renameCall(t, svc, surface, eastID, "reports", true); code != "" || gotID != eastID || gotName != "reports" {
				t.Fatalf("dry run = %q %q %q, want the replica's id with the new name", gotID, gotName, code)
			}
			if got := getDatabase(t, svc.Client, primaryID).Spec.ReadReplicas[0]; got != (appv1alpha1.DatabaseReadReplica{Name: "east"}) {
				t.Fatalf("a dry run wrote %+v", got)
			}

			if gotID, gotName, code := renameCall(t, svc, surface, eastID, "reports", false); code != "" || gotID != eastID || gotName != "reports" {
				t.Fatalf("rename = %q %q %q, want %s named reports", gotID, gotName, code, eastID)
			}
			db := getDatabase(t, svc.Client, primaryID)
			if got := db.Spec.ReadReplicas; got[0] != (appv1alpha1.DatabaseReadReplica{Name: "reports", Key: "east"}) || got[1] != (appv1alpha1.DatabaseReadReplica{Name: "west"}) {
				t.Fatalf("replicas after the rename = %+v, want reports keyed east beside west", got)
			}
			if db.Annotations[annotationRestartFreeGeneration] == "" {
				t.Error("a rename was not marked restart-free")
			}
			if !slices.ContainsFunc(sink.events, func(ev core.AuditEvent) bool { return ev.Outcome == core.AuditAllowed }) {
				t.Error("a rename recorded no allowed event")
			}

			// A second rename keeps the first key; a rename to its own name
			// writes nothing.
			if _, gotName, code := renameCall(t, svc, surface, eastID, "east reporting", false); code != "" || gotName != "east reporting" {
				t.Fatalf("second rename = %q %q", gotName, code)
			}
			if got := getDatabase(t, svc.Client, primaryID).Spec.ReadReplicas[0]; got != (appv1alpha1.DatabaseReadReplica{Name: "east reporting", Key: "east"}) {
				t.Errorf("after a second rename = %+v, want the first key kept", got)
			}
			before := getDatabase(t, svc.Client, primaryID).ResourceVersion
			if _, _, code := renameCall(t, svc, surface, eastID, "east reporting", false); code != "" {
				t.Fatalf("renaming to its own name = %q", code)
			}
			if getDatabase(t, svc.Client, primaryID).ResourceVersion != before {
				t.Error("renaming a replica to its own name wrote the CR")
			}

			for name, want := range map[string]string{"west": "CONFLICT", "  ": "RESOURCE_NAME_INVALID"} {
				if _, _, code := renameCall(t, svc, surface, eastID, name, false); !strings.Contains(code, want) {
					t.Errorf("rename to %q = %q, want %s", name, code, want)
				}
			}
			if _, _, code := renameCall(t, svc, surface, core.ReadReplicaID(primaryID, "ghost"), "x", false); code == "" {
				t.Error("renaming an unknown replica succeeded")
			}
		})
	}
}

// A rename is a primary write: a member who cannot change the Postgres gets
// 403 before the replica is looked up, and an unknown replica is 404.
func TestRenamingAReplicaIsAuthorizedAsItsPostgres(t *testing.T) {
	svc, primaryID, eastID := newReplicaTestService(t)
	if _, err := svc.UpdatePostgres(ctxAs("user-a"), core.ReadReplicaID(primaryID, "ghost"), PostgresPatch{Name: new("x")}); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("unknown replica = %v, want ErrNotFound", err)
	}
	if _, err := svc.UpdatePostgres(ctxAs("user-a"), core.ReadReplicaID(primaryID, "reports"), PostgresPatch{Name: new("x")}); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("a replica's name as its id = %v, want ErrNotFound", err)
	}
	svc.Authz = &relationAuthz{allow: map[string]bool{core.RelCanView: true}}
	if _, err := svc.UpdatePostgres(ctxAs("user-a"), eastID, PostgresPatch{Name: new("x")}); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("a viewer's rename = %v, want ErrForbidden", err)
	}
	if v, err := svc.UpdatePostgresDryRun(ctxAs("user-a"), eastID, PostgresPatch{Name: new("x")}); err != nil || v.Name != "x" {
		t.Errorf("a viewer's preview = %+v %v, want the preview", v, err)
	}
	svc.Authz = &denyAllAuthz{}
	if _, err := svc.UpdatePostgres(ctxAs("user-a"), core.ReadReplicaID(primaryID, "ghost"), PostgresPatch{Name: new("x")}); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("an outsider's rename of an unknown replica = %v, want ErrForbidden first", err)
	}
	if got := getDatabase(t, svc.Client, primaryID).Spec.ReadReplicas[0]; got.Name != "east" {
		t.Errorf("a refused rename wrote %+v", got)
	}
}

// A rename adds nothing billed, so a workspace under billing enforcement makes
// it, as it renames a Postgres; a set that swaps a replica for another name
// adds one and is still refused.
func TestRenamingAReplicaUnderBillingEnforcement(t *testing.T) {
	svc, primaryID, eastID := newReplicaTestService(t)
	svc.Billing = &stubBillingGate{enforced: map[string]bool{"tea-a": true}}
	if v, err := svc.UpdatePostgres(ctxAs("user-a"), eastID, PostgresPatch{Name: new("reports")}); err != nil || v.ID != eastID || v.Name != "reports" {
		t.Fatalf("rename under enforcement = %+v %v, want it renamed", v, err)
	}
	swap := []ReadReplicaInput{{Name: "reports"}, {Name: "north"}}
	if _, err := svc.UpdatePostgres(ctxAs("user-a"), primaryID, PostgresPatch{ReadReplicas: &swap}); !errors.Is(err, core.ErrBillingEnforced) {
		t.Errorf("swapping west for north under enforcement = %v, want the billing refusal", err)
	}
}

// A renamed replica restarts by the id it was created with: the stamp lands
// on it, under its key, and on no other replica; its new name is no id.
func TestARenamedReplicaRestartsByItsID(t *testing.T) {
	svc, primaryID, eastID := newReplicaTestService(t)
	renameEastInCR(t, svc, primaryID, "reports")
	if res := serveREST(svc, http.MethodPost, "/v1/postgres/"+eastID+"/restart", ""); res.Code != http.StatusAccepted {
		t.Fatalf("POST %s/restart = %d %s, want 202", eastID, res.Code, res.Body)
	}
	got := getDatabase(t, svc.Client, primaryID).Spec.ReadReplicas
	if got[0].Name != "reports" || got[0].Key != "east" || got[0].RestartedAt == "2026-12-12T09:00:00Z" || got[0].RestartedAt == "" {
		t.Errorf("renamed replica after its restart = %+v, want a new stamp under key east", got[0])
	}
	if got[1].RestartedAt != "" {
		t.Errorf("west after east's restart = %+v, want it untouched", got[1])
	}
	if res := serveREST(svc, http.MethodPost, "/v1/postgres/"+core.ReadReplicaID(primaryID, "reports")+"/restart", ""); res.Code != http.StatusNotFound {
		t.Errorf("restart by the new name = %d, want 404", res.Code)
	}
}
