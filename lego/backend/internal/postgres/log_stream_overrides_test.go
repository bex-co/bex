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
	"slices"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

type recordingRemover struct {
	calls [][]string
	err   error
}

func (r *recordingRemover) RemoveOverrides(_ context.Context, ws string, ids ...string) error {
	r.calls = append(r.calls, append([]string{ws}, ids...))
	return r.err
}

// TestAGonePostgresOrReplicaTakesItsLogStreamOverrides: deleting a Postgres
// removes its and its read replicas' log stream overrides, and an update that
// removes a replica removes that replica's (w22/m1041). A replica's id is its
// name, so one added again under that name would otherwise inherit the old
// override; Render's provider relies on the server dropping the row.
func TestAGonePostgresOrReplicaTakesItsLogStreamOverrides(t *testing.T) {
	seed := func(t *testing.T) (*Service, *recordingRemover) {
		t.Helper()
		svc, cl := newService()
		d := seedDatabaseSpec(t, cl, "dpg-logs", appv1alpha1.DatabaseSpec{
			Plan: "basic-1gb", StorageGB: 10, ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "keep"}, {Name: "drop"}},
		}, false)
		d.Labels = map[string]string{core.LabelTenant: "tea-logs"}
		if err := svc.Client.Update(context.Background(), d); err != nil {
			t.Fatal(err)
		}
		rem := &recordingRemover{}
		svc.LogStreamOverrides = rem
		return svc, rem
	}

	t.Run("an update that removes a replica", func(t *testing.T) {
		svc, rem := seed(t)
		keep := []ReadReplicaInput{{Name: "keep"}}
		if _, err := svc.UpdatePostgresDryRun(context.Background(), "dpg-logs", PostgresPatch{ReadReplicas: &keep}); err != nil {
			t.Fatal(err)
		}
		if len(rem.calls) != 0 {
			t.Fatalf("a dry run removed overrides: %v", rem.calls)
		}
		if _, err := svc.UpdatePostgres(context.Background(), "dpg-logs", PostgresPatch{ReadReplicas: &keep}); err != nil {
			t.Fatal(err)
		}
		if want := []string{"tea-logs", "dpg-logs-ro-drop"}; len(rem.calls) != 1 || !slices.Equal(rem.calls[0], want) {
			t.Fatalf("removed = %v, want only the removed replica's %v", rem.calls, want)
		}
		both := []ReadReplicaInput{{Name: "keep"}, {Name: "new"}}
		if _, err := svc.UpdatePostgres(context.Background(), "dpg-logs", PostgresPatch{ReadReplicas: &both}); err != nil {
			t.Fatal(err)
		}
		if len(rem.calls) != 1 {
			t.Fatalf("an update that removed no replica removed overrides: %v", rem.calls)
		}
	})

	t.Run("a delete", func(t *testing.T) {
		svc, rem := seed(t)
		rem.err = errors.New("store down")
		if err := svc.DeletePostgres(context.Background(), "dpg-logs"); err != nil {
			t.Fatalf("a failed override removal failed the delete: %v", err)
		}
		if want := []string{"tea-logs", "dpg-logs", "dpg-logs-ro-keep", "dpg-logs-ro-drop"}; len(rem.calls) != 1 || !slices.Equal(rem.calls[0], want) {
			t.Fatalf("removed = %v, want the Postgres's and each replica's %v", rem.calls, want)
		}
	})
}
