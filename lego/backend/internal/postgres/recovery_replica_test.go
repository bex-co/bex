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
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/id"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A read replica shares its primary's recovery state (backups are the
// primary cluster's), so a replica id resolves to its primary for
// RecoveryInfo, as GetPostgres, the access reads and ListExports already
// do; an unknown replica key still answers not found.
func TestRecoveryInfoResolvesReplicaIDToPrimary(t *testing.T) {
	svc, cl := newService()
	primaryID := id.New(id.Postgres)
	seedDatabaseSpec(t, cl, primaryID, appv1alpha1.DatabaseSpec{
		Plan:         "basic-1gb",
		ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "east"}},
	}, false)

	replicaID := core.ReadReplicaID(primaryID, "east")
	info, err := svc.RecoveryInfo(context.Background(), replicaID)
	if err != nil {
		t.Fatalf("RecoveryInfo(%q): %v", replicaID, err)
	}
	if info.Enabled {
		t.Errorf("replica RecoveryInfo enabled = true, want the primary's false")
	}

	if _, err := svc.RecoveryInfo(context.Background(), core.ReadReplicaID(primaryID, "nope")); err == nil {
		t.Errorf("RecoveryInfo with an unknown replica key answered nil error, want not found")
	}
}
