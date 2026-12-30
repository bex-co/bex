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
	"errors"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The class guard for read-replica ids ("<primary>-ro-<key>"). #557, #567,
// #585, #590, #595, #605 and #614 each gave one more read its answer for one,
// where it had answered 404. Every exported method of Service is classified
// here by what it does with a replica's id, and every class but
// replicaNoAddress is checked by calling the verb, so a new verb fails until
// someone decides, and fails again if it does something else. The rule is in
// .claude/rt-shared-contract.md, "Postgres read-replica ids".
//
// REST, GraphQL and MCP reach a database through these methods. A route that
// looks one up in an unexported helper is not seen here:
// parameterOverridesNotAllowed is the one read that does, and has its own test
// below.
type replicaDisposition string

const (
	// replicaPrimaryOnly: a write only a primary takes. It refuses a replica
	// with POSTGRES_REPLICA_PRIMARY_ONLY.
	// TestPrimaryOnlyMutationsRefuseReplicaIDWithNamed400AfterAuthz runs them.
	replicaPrimaryOnly replicaDisposition = "primary-only"
	// replicaSharedRead: answers as for the primary, whose spec or status it
	// reads.
	replicaSharedRead replicaDisposition = "shared read"
	// replicaPerNode: reaches the replica's own instance, never the primary's.
	replicaPerNode replicaDisposition = "per node"
	// replicaOwnView: answers about the replica, not as for its primary.
	replicaOwnView replicaDisposition = "own view"
	// replicaPlacement: moves a database between projects and environments. A
	// replica goes where its primary goes, so its id is not found.
	replicaPlacement replicaDisposition = "placement"
	// replicaNoAddress: takes no database's id.
	replicaNoAddress replicaDisposition = "no address"
)

var replicaVerbs = map[replicaDisposition][]string{
	// ExecuteQuery with allowWrites and UpdatePostgres with any field but the
	// name are primary-only too, and primaryOnlyReplicaCalls has both.
	replicaPrimaryOnly: {
		"AcknowledgeUpgrade", "CreateCredential", "CreateExport", "CreateUser", "DeleteCredential", "DeletePostgres",
		"DeleteUser", "Failover", "Recover", "Resume", "SetIPAllowList", "SetLogicalReplication", "SetPlan",
		"SetPlanDryRun", "SetVersion", "Suspend", "UpdatePostgresDryRun",
	},
	replicaSharedRead: {
		"GetIPAllowList", "GetParameterSpec", "ListCredentials", "ListExports", "ListUsers", "ParameterSpec", "RecoveryInfo",
	},
	replicaPerNode: {
		"DatabaseExtensions", "ExecuteQuery", "ParameterOverrides", "PostgresConnectionInfo", "Processes", "Query",
		"QueryDatabaseLogs", "Restart", "Sizes", "TableScans", "TopQueries",
	},
	replicaOwnView: {"ActionCapabilities", "GetPostgres", "UpdatePostgres"},
	replicaPlacement: {
		"ClearEnvironmentID", "ClearProjectID", "RepairProjectID", "SetEnvironmentID", "SetEnvironmentIPAllowList",
		"SetEnvironmentIsolation", "SetProjectID", "Ungroup",
	},
	replicaNoAddress: {
		"CreatePostgres", "GraphQLMutation", "GraphQLQuery", "InstanceTypes", "ListPostgres", "RegisterMCP",
		"RegisterREST", "SetQueryExecutorForTest", "SetWorkspaceIPAllowList",
	},
}

// declaredServiceMethods lists the exported methods declared on Service
// itself: its method set without what the embedded core.Base promotes.
func declaredServiceMethods() []string {
	typ := reflect.TypeOf(&Service{})
	base := reflect.TypeOf(&core.Base{})
	promoted := map[string]bool{}
	for i := 0; i < base.NumMethod(); i++ {
		promoted[base.Method(i).Name] = true
	}
	var out []string
	for i := 0; i < typ.NumMethod(); i++ {
		if name := typ.Method(i).Name; !promoted[name] {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

func TestEveryPostgresVerbClassifiesReplicaIDs(t *testing.T) {
	classes := map[string][]replicaDisposition{}
	for class, verbs := range replicaVerbs {
		for _, verb := range verbs {
			classes[verb] = append(classes[verb], class)
		}
	}
	declared := declaredServiceMethods()
	for _, verb := range declared {
		if len(classes[verb]) != 1 {
			t.Errorf("Service.%s has classes %q in replicaVerbs, want one: decide what it does with a read replica's id, and add its call to replicaAnswerCalls or primaryOnlyReplicaCalls", verb, classes[verb])
		}
	}
	for verb := range classes {
		if !slices.Contains(declared, verb) {
			t.Errorf("replicaVerbs names %s, which Service does not declare (renamed or removed?)", verb)
		}
	}

	refused := map[string]bool{}
	for _, c := range primaryOnlyReplicaCalls(nil) {
		refused[c.name] = true
	}
	answered := replicaAnswerCalls(nil, nil)
	for class, verbs := range replicaVerbs {
		for _, verb := range verbs {
			switch {
			case class == replicaPrimaryOnly && !refused[verb]:
				t.Errorf("%s is primary-only, but primaryOnlyReplicaCalls does not call it", verb)
			case class != replicaPrimaryOnly && class != replicaNoAddress && answered[verb] == nil:
				t.Errorf("%s is %q, but replicaAnswerCalls does not call it", verb, class)
			}
		}
	}
}

// replicaAnswerCalls calls each verb that does not refuse a replica's id, and
// returns its answer. A per-node verb that dials nothing itself adds the
// instance it reached to reached.
func replicaAnswerCalls(svc *Service, reached *[]string) map[string]func(context.Context, string) (any, error) {
	name := "reports"
	placement := func(err error) (any, error) { return nil, err }
	return map[string]func(context.Context, string) (any, error){
		"GetIPAllowList":   func(ctx context.Context, id string) (any, error) { return svc.GetIPAllowList(ctx, id) },
		"GetParameterSpec": func(ctx context.Context, id string) (any, error) { return svc.GetParameterSpec(ctx, id) },
		// A session count is the one per-node field of a shared read, and a
		// replica's answer leaves it out
		// (TestReplicaSharedStateReadsResolveToPrimary).
		"ListCredentials": func(ctx context.Context, id string) (any, error) {
			return svc.ListCredentials(withoutOpenConnections(ctx), id)
		},
		"ListExports":   func(ctx context.Context, id string) (any, error) { return svc.ListExports(ctx, id) },
		"ListUsers":     func(ctx context.Context, id string) (any, error) { return svc.ListUsers(ctx, id) },
		"ParameterSpec": func(ctx context.Context, id string) (any, error) { return svc.ParameterSpec(ctx, id) },
		"RecoveryInfo":  func(ctx context.Context, id string) (any, error) { return svc.RecoveryInfo(ctx, id) },

		"DatabaseExtensions": func(ctx context.Context, id string) (any, error) { return svc.DatabaseExtensions(ctx, id) },
		"ExecuteQuery": func(ctx context.Context, id string) (any, error) {
			return svc.ExecuteQuery(ctx, id, "SELECT 1", false)
		},
		"ParameterOverrides": func(ctx context.Context, id string) (any, error) { return svc.ParameterOverrides(ctx, id) },
		"PostgresConnectionInfo": func(ctx context.Context, id string) (any, error) {
			info, err := svc.PostgresConnectionInfo(ctx, id)
			if err == nil {
				*reached = append(*reached, instanceOfURI(info.InternalConnectionString))
			}
			return info, err
		},
		"Processes": func(ctx context.Context, id string) (any, error) { return svc.Processes(ctx, id) },
		"Query":     func(ctx context.Context, id string) (any, error) { return svc.Query(ctx, id, "SELECT 1") },
		"QueryDatabaseLogs": func(ctx context.Context, id string) (any, error) {
			return svc.QueryDatabaseLogs(ctx, id, DatabaseLogQuery{Limit: 10})
		},
		"Restart": func(ctx context.Context, id string) (any, error) {
			view, err := svc.Restart(ctx, id)
			if err != nil {
				return view, err
			}
			primaryID, _, _ := strings.Cut(id, appv1alpha1.ReadReplicaIDInfix)
			var db appv1alpha1.Database
			if err := svc.Client.Get(ctx, client.ObjectKey{Namespace: "default", Name: primaryID}, &db); err != nil {
				return view, err
			}
			if db.Spec.RestartedAt != "" {
				*reached = append(*reached, "primary")
			}
			for _, r := range db.Spec.ReadReplicas {
				if r.RestartedAt != "" {
					*reached = append(*reached, r.Name)
				}
			}
			return view, nil
		},
		"Sizes":      func(ctx context.Context, id string) (any, error) { return svc.Sizes(ctx, id) },
		"TableScans": func(ctx context.Context, id string) (any, error) { return svc.TableScans(ctx, id) },
		"TopQueries": func(ctx context.Context, id string) (any, error) { return svc.TopQueries(ctx, id) },

		"ActionCapabilities": func(ctx context.Context, id string) (any, error) { return svc.ActionCapabilities(ctx, id) },
		"GetPostgres":        func(ctx context.Context, id string) (any, error) { return svc.GetPostgres(ctx, id) },
		"UpdatePostgres": func(ctx context.Context, id string) (any, error) {
			return svc.UpdatePostgres(ctx, id, PostgresPatch{Name: &name})
		},

		"ClearEnvironmentID": func(ctx context.Context, id string) (any, error) {
			return placement(svc.ClearEnvironmentID(ctx, id, "env-a"))
		},
		"ClearProjectID": func(ctx context.Context, id string) (any, error) {
			return placement(svc.ClearProjectID(ctx, id, "prj-a"))
		},
		"RepairProjectID": func(ctx context.Context, id string) (any, error) {
			return placement(svc.RepairProjectID(ctx, id, "env-a", "prj-a"))
		},
		"SetEnvironmentID": func(ctx context.Context, id string) (any, error) {
			return placement(svc.SetEnvironmentID(ctx, id, "env-a", "env-b"))
		},
		"SetEnvironmentIPAllowList": func(ctx context.Context, id string) (any, error) {
			return placement(svc.SetEnvironmentIPAllowList(ctx, id, "env-a", nil))
		},
		"SetEnvironmentIsolation": func(ctx context.Context, id string) (any, error) {
			return placement(svc.SetEnvironmentIsolation(ctx, id, "env-a", true))
		},
		"SetProjectID": func(ctx context.Context, id string) (any, error) {
			return placement(svc.SetProjectID(ctx, id, "env-a", "prj-a"))
		},
		"Ungroup": func(ctx context.Context, id string) (any, error) {
			return placement(svc.Ungroup(ctx, id, "env-a"))
		},
	}
}

// instanceOfURI is the instance of newReplicaTestService's Postgres that uri
// dials: "primary", or a replica's key.
func instanceOfURI(uri string) string {
	u, err := url.Parse(uri)
	if err != nil {
		return uri
	}
	host, _, _ := strings.Cut(u.Hostname(), ".")
	if _, key, ok := strings.Cut(host, "-ro-"); ok {
		return key
	}
	return "primary"
}

// newReplicaAnswerService is newReplicaTestService with something to answer in
// every shared read, and with each SQL dial and each pod whose log is read
// added to reached.
func newReplicaAnswerService(t *testing.T) (svc *Service, primaryID, eastID string, reached *[]string) {
	t.Helper()
	svc, primaryID, eastID = newReplicaTestService(t)
	seedReplicaSecrets(t, svc, primaryID)
	db := getDatabase(t, svc.Client, primaryID)
	db.Spec.Users = []appv1alpha1.DatabaseUser{{Name: "extra_user"}}
	db.Spec.Parameters = map[string]string{"timezone": "Europe/Paris"}
	db.Spec.Exports = []appv1alpha1.DatabaseExportRequest{{ID: "exp-1", RequestedAt: "2026-12-12T09:00:00Z"}}
	db.Status.ExternalCertificate = appv1alpha1.DBExternalCertificatePubliclyTrusted
	if err := svc.Client.Update(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	svc.Clock = func() time.Time { return time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC) }
	seedBarmanRecoveryWindow(t, svc.Client, primaryID, "2026-12-11T09:00:00Z", "2026-12-12T09:00:00Z")
	reached = &[]string{}
	svc.queryExecutor = func(_ context.Context, uri, sql string, _ queryLimits, _ bool) (QueryResult, error) {
		*reached = append(*reached, instanceOfURI(uri))
		if strings.Contains(sql, "pg_database ") {
			return QueryResult{Rows: [][]any{{"orders_db"}}}, nil
		}
		return QueryResult{}, nil
	}
	seedPods(t, svc, primaryID, "primary")
	for _, key := range []string{"east", "west"} {
		seedPods(t, svc, appv1alpha1.ReadReplicaClusterName(primaryID, key), key)
	}
	svc.PodLogs = func(_ context.Context, _, pod, _ string, _ int64) (io.ReadCloser, error) {
		*reached = append(*reached, pod)
		return io.NopCloser(strings.NewReader("2026-07-15T10:00:00.000000000Z LOG: a line\n")), nil
	}
	return svc, primaryID, eastID, reached
}

// TestPostgresVerbsTreatAReplicaIDAsClassified calls every verb that does not
// refuse a replica's id with one, on a fixture of its own.
func TestPostgresVerbsTreatAReplicaIDAsClassified(t *testing.T) {
	ctx := ctxAs("user-a")
	for class, verbs := range replicaVerbs {
		if class == replicaPrimaryOnly || class == replicaNoAddress {
			continue
		}
		for _, verb := range verbs {
			t.Run(verb, func(t *testing.T) {
				svc, primaryID, eastID, reached := newReplicaAnswerService(t)
				call := replicaAnswerCalls(svc, reached)[verb]
				if call == nil {
					t.Fatalf("replicaAnswerCalls does not call %s", verb)
				}
				got, err := call(ctx, eastID)
				if class == replicaPlacement {
					if !errors.Is(err, core.ErrNotFound) {
						t.Errorf("%s(replica) = %v, want ErrNotFound", verb, err)
					}
					return
				}
				if err != nil {
					t.Fatalf("%s(replica) = %v, want an answer: it is %q", verb, err, class)
				}
				dialed := slices.Clone(*reached)
				switch class {
				case replicaPerNode:
					if len(dialed) == 0 || slices.ContainsFunc(dialed, func(i string) bool { return i != "east" }) {
						t.Errorf("%s(replica) reached the instances %q, want only the replica's, east", verb, dialed)
					}
				case replicaSharedRead, replicaOwnView:
					want, err := call(ctx, primaryID)
					if err != nil {
						t.Fatalf("%s(primary) = %v", verb, err)
					}
					if v := reflect.ValueOf(want); v.IsZero() || (v.Kind() == reflect.Slice || v.Kind() == reflect.Map) && v.Len() == 0 {
						t.Fatalf("%s(primary) = %+v: an empty answer compares nothing, so seed it in newReplicaAnswerService", verb, want)
					}
					if same := reflect.DeepEqual(got, want); same != (class == replicaSharedRead) {
						t.Errorf("%s is %q, but answers %+v for the replica and %+v for its primary", verb, class, got, want)
					}
				}

				missing := core.ReadReplicaID(primaryID, "missing")
				if _, err := call(ctx, missing); !errors.Is(err, core.ErrNotFound) {
					t.Errorf("%s(missing replica) = %v, want ErrNotFound", verb, err)
				}
				svc.Authz = &denyAllAuthz{}
				if _, err := call(ctx, missing); !errors.Is(err, core.ErrForbidden) {
					t.Errorf("unauthorized %s(missing replica) = %v, want ErrForbidden before the replica is looked up", verb, err)
				}
			})
		}
	}
}

// parameterOverridesNotAllowed answers GET .../parameter-overrides without an
// exported verb, so the classification above does not see it.
func TestParameterOverridesRouteAnswersAReplicaAsItsPrimary(t *testing.T) {
	svc, primaryID, eastID := newReplicaTestService(t)
	for id, want := range map[string]int{
		primaryID:                                http.StatusBadRequest,
		eastID:                                   http.StatusBadRequest,
		core.ReadReplicaID(primaryID, "missing"): http.StatusNotFound,
	} {
		rec := serveRESTAs(ctxAs("user-a"), svc, http.MethodGet, "/v1/postgres/"+id+"/parameter-overrides")
		if rec.Code != want {
			t.Errorf("GET parameter-overrides of %s = %d %s, want %d", id, rec.Code, rec.Body, want)
		}
	}
}
