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
	"reflect"
	"slices"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// The replica-id classification guard for the chain #557, #567, #585, #590,
// #595, #605 and #614 fixed one surface at a time: a derived read-replica id
// ("<primary>-ro-<key>") must authorize on its primary, answer the primary's
// state on shared reads, dial the replica itself on per-node reads, and be
// refused with POSTGRES_REPLICA_PRIMARY_ONLY after authorization on every
// primary-only write. Those fixes landed cell by cell; nothing enumerated
// the verbs, so a new verb could join — or silently miss — a disposition.
//
// replicaVerbClassifications is that enumeration. TestEveryPostgresVerb
// ClassifiesReplicaIDs requires every exported method declared on Service to
// appear in it exactly once, so a new verb fails until its replica
// disposition is decided — and, for a primary-only write, given a cell in
// TestReplicaClassifiedPrimaryOnlyVerbsRefuseReplicaID.
type replicaDisposition int

const (
	// dispositionPrimaryOnly: a write only the primary may be addressed to.
	dispositionPrimaryOnly replicaDisposition = iota
	// dispositionSharedRead: answers the primary's spec/status state.
	dispositionSharedRead
	// dispositionPerNode: dials the replica instance itself (or, for
	// Restart, restarts only that replica).
	dispositionPerNode
	// dispositionRename: UpdatePostgres — a name-only patch renames the
	// replica; every other patch is primary-only.
	dispositionRename
	// dispositionNoAddress: addresses no single database by id (creates,
	// lists, workspace fan-outs, internal placement writes driven by
	// membership lists that refuse replica members upstream).
	dispositionNoAddress
)

var replicaVerbClassifications = map[string]replicaDisposition{
	"AcknowledgeUpgrade":        dispositionPrimaryOnly,
	"CreateCredential":          dispositionPrimaryOnly,
	"CreateExport":              dispositionPrimaryOnly,
	"CreateUser":                dispositionPrimaryOnly,
	"DeleteCredential":          dispositionPrimaryOnly,
	"DeletePostgres":            dispositionPrimaryOnly,
	"DeleteUser":                dispositionPrimaryOnly,
	"Failover":                  dispositionPrimaryOnly,
	"Recover":                   dispositionPrimaryOnly,
	"Resume":                    dispositionPrimaryOnly,
	"SetIPAllowList":            dispositionPrimaryOnly,
	"SetLogicalReplication":     dispositionPrimaryOnly,
	"SetPlan":                   dispositionPrimaryOnly,
	"SetPlanDryRun":             dispositionPrimaryOnly,
	"SetVersion":                dispositionPrimaryOnly,
	"Suspend":                   dispositionPrimaryOnly,
	"UpdatePostgresDryRun":      dispositionPrimaryOnly,
	"ActionCapabilities":        dispositionSharedRead,
	"GetIPAllowList":            dispositionSharedRead,
	"GetParameterSpec":          dispositionSharedRead,
	"GetPostgres":               dispositionSharedRead,
	"ListCredentials":           dispositionSharedRead,
	"ListExports":               dispositionSharedRead,
	"ListUsers":                 dispositionSharedRead,
	"ParameterSpec":             dispositionSharedRead,
	"RecoveryInfo":              dispositionSharedRead,
	"DatabaseExtensions":        dispositionPerNode,
	"ExecuteQuery":              dispositionPerNode,
	"ParameterOverrides":        dispositionPerNode,
	"PostgresConnectionInfo":    dispositionPerNode,
	"Processes":                 dispositionPerNode,
	"Query":                     dispositionPerNode,
	"QueryDatabaseLogs":         dispositionPerNode,
	"Restart":                   dispositionPerNode,
	"Sizes":                     dispositionPerNode,
	"TableScans":                dispositionPerNode,
	"TopQueries":                dispositionPerNode,
	"UpdatePostgres":            dispositionRename,
	"ClearEnvironmentID":        dispositionNoAddress,
	"ClearProjectID":            dispositionNoAddress,
	"CreatePostgres":            dispositionNoAddress,
	"GraphQLMutation":           dispositionNoAddress,
	"GraphQLQuery":              dispositionNoAddress,
	"InstanceTypes":             dispositionNoAddress,
	"ListPostgres":              dispositionNoAddress,
	"RegisterMCP":               dispositionNoAddress,
	"RegisterREST":              dispositionNoAddress,
	"RepairProjectID":           dispositionNoAddress,
	"SetEnvironmentID":          dispositionNoAddress,
	"SetEnvironmentIPAllowList": dispositionNoAddress,
	"SetEnvironmentIsolation":   dispositionNoAddress,
	"SetProjectID":              dispositionNoAddress,
	"SetQueryExecutorForTest":   dispositionNoAddress,
	"SetWorkspaceIPAllowList":   dispositionNoAddress,
	"Ungroup":                   dispositionNoAddress,
}

// declaredServiceMethods lists the exported methods declared on Service
// itself: its full method set minus the one promoted from the embedded
// core.Base. A method Service declared over a promoted name of the same
// spelling would be missed by the subtraction — and caught instead by the
// classification's exact-match check below, which refuses to name a verb
// the walk cannot see.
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
	declared := declaredServiceMethods()
	if len(declared) == 0 {
		t.Fatal("reflection found no methods on Service; the walk is broken")
	}
	// Coverage counters: the enumeration must actually see the classified
	// surface, disposition by disposition.
	counts := map[replicaDisposition]int{}
	for _, name := range declared {
		d, ok := replicaVerbClassifications[name]
		if !ok {
			t.Errorf("Service.%s is not classified for replica ids: add it to replicaVerbClassifications and give it a cell", name)
			continue
		}
		counts[d]++
	}
	for name := range replicaVerbClassifications {
		if !slices.Contains(declared, name) {
			t.Errorf("replicaVerbClassifications names %s, which Service does not declare (renamed or removed?)", name)
		}
	}
	for _, d := range []replicaDisposition{dispositionPrimaryOnly, dispositionSharedRead, dispositionPerNode, dispositionRename, dispositionNoAddress} {
		if counts[d] == 0 {
			t.Errorf("no declared verb classified %v; the walk lost a disposition", d)
		}
	}
}

// TestReplicaClassifiedPrimaryOnlyVerbsRefuseReplicaID runs every verb
// classified primary-only against a replica id through the real verb: each
// must refuse with the named 400 after authorization, answer 404 for a
// replica key that does not exist, and 403 for an unauthorized caller
// before either. SetLogicalReplication is cluster-internal (no user
// Authz), as in TestPrimaryOnlyMutationsRefuseReplicaIDWithNamed400AfterAuthz.
func TestReplicaClassifiedPrimaryOnlyVerbsRefuseReplicaID(t *testing.T) {
	svc, primaryID, eastID := newReplicaTestService(t)
	ctx := ctxAs("user-a")
	newName, plan := "renamed", "basic-4gb"

	calls := map[string]func(context.Context, string) error{
		"AcknowledgeUpgrade": func(ctx context.Context, target string) error {
			_, err := svc.AcknowledgeUpgrade(ctx, target, "run-1")
			return err
		},
		"CreateCredential": func(ctx context.Context, target string) error {
			_, err := svc.CreateCredential(ctx, target, "rot_user")
			return err
		},
		"CreateExport": func(ctx context.Context, target string) error {
			_, err := svc.CreateExport(ctx, target)
			return err
		},
		"CreateUser": func(ctx context.Context, target string) error {
			_, err := svc.CreateUser(ctx, target, "extra_user")
			return err
		},
		"DeleteCredential": func(ctx context.Context, target string) error {
			_, err := svc.DeleteCredential(ctx, target, "orders_user")
			return err
		},
		"DeletePostgres": func(ctx context.Context, target string) error {
			return svc.DeletePostgres(ctx, target)
		},
		"DeleteUser": func(ctx context.Context, target string) error {
			return svc.DeleteUser(ctx, target, "extra_user")
		},
		"Failover": func(ctx context.Context, target string) error {
			return svc.Failover(ctx, target)
		},
		"Recover": func(ctx context.Context, target string) error {
			_, err := svc.Recover(ctx, target, RecoverRequest{Name: "restored"})
			return err
		},
		"Resume": func(ctx context.Context, target string) error {
			_, err := svc.Resume(ctx, target)
			return err
		},
		"SetIPAllowList": func(ctx context.Context, target string) error {
			_, err := svc.SetIPAllowList(ctx, target, nil)
			return err
		},
		"SetLogicalReplication": func(ctx context.Context, target string) error {
			_, err := svc.SetLogicalReplication(ctx, LogicalReplicationRequest{Database: target, Enable: true})
			return err
		},
		"SetPlan": func(ctx context.Context, target string) error {
			_, err := svc.SetPlan(ctx, target, "basic-4gb")
			return err
		},
		"SetPlanDryRun": func(ctx context.Context, target string) error {
			_, err := svc.SetPlanDryRun(ctx, target, "basic-4gb")
			return err
		},
		"SetVersion": func(ctx context.Context, target string) error {
			_, err := svc.SetVersion(ctx, target, "18")
			return err
		},
		"Suspend": func(ctx context.Context, target string) error {
			_, err := svc.Suspend(ctx, target)
			return err
		},
		"UpdatePostgresDryRun": func(ctx context.Context, target string) error {
			_, err := svc.UpdatePostgresDryRun(ctx, target, PostgresPatch{Name: &newName, Plan: &plan})
			return err
		},
	}

	// The behavioral table and the classification must name the same set,
	// so a verb classified primary-only without a cell — or a cell for a
	// verb no longer classified so — fails here.
	var classified []string
	for name, d := range replicaVerbClassifications {
		if d == dispositionPrimaryOnly {
			classified = append(classified, name)
		}
	}
	if len(classified) != len(calls) {
		t.Fatalf("classified primary-only verbs = %v, behavioral cells = %v; they must be the same set", classified, keysOf(calls))
	}
	for _, name := range classified {
		if _, ok := calls[name]; !ok {
			t.Errorf("primary-only verb %s has no behavioral cell", name)
		}
	}

	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			err := call(ctx, eastID)
			if !errors.Is(err, core.ErrBadRequest) {
				t.Fatalf("%s(replicaId) err = %v, want ErrBadRequest", name, err)
			}
			var coded *core.CodedError
			if !errors.As(err, &coded) || coded.Code != PostgresReplicaPrimaryOnlyCode || coded.Params["primaryPostgresID"] != primaryID {
				t.Errorf("%s(replicaId) coded = %#v, want code %s and primaryPostgresID=%s", name, coded, PostgresReplicaPrimaryOnlyCode, primaryID)
			}
			if err := call(ctx, core.ReadReplicaID(primaryID, "missing")); !errors.Is(err, core.ErrNotFound) {
				t.Errorf("%s(missing replica) = %v, want ErrNotFound", name, err)
			}
		})
	}

	svc.Authz = &denyAllAuthz{}
	for name, call := range calls {
		if name == "SetLogicalReplication" {
			continue // cluster-internal Bearer [REDACTED], no user Authz
		}
		if err := call(ctx, eastID); !errors.Is(err, core.ErrForbidden) {
			t.Errorf("unauthorized %s(replicaId) = %v, want ErrForbidden", name, err)
		}
	}
}

func keysOf[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}
