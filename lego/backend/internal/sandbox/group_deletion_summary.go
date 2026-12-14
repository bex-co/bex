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

package sandbox

import (
	"context"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// GroupDeletionSummary is Render's SandboxGroupDeletionSummary: what deleting
// a sandbox group takes with it, which its delete confirmation counts row by
// row (w6/281). Active sandboxes are the ones that hold a concurrency slot,
// the same count runningSandboxCount reads; snapshots are the available ones,
// as the confirmation says "available"; images are every build of the group.
type GroupDeletionSummary struct {
	ActiveSandboxCount    int
	SuspendedSandboxCount int
	SnapshotCount         int
	ImageCount            int
	CredentialCount       int
}

// GroupDeletionSummary counts what deleting the group takes with it. A part
// the deployment does not keep (no snapshot, image or credential store) counts
// zero. The caller must be able to view the group.
func (s *Service) GroupDeletionSummary(ctx context.Context, groupID string) (GroupDeletionSummary, error) {
	ctx, boxes, err := s.groupSandboxes(ctx, groupID)
	if err != nil {
		return GroupDeletionSummary{}, err
	}
	group, err := s.storedGroup(ctx, groupID)
	if err != nil {
		return GroupDeletionSummary{}, err
	}
	return s.groupDeletionSummary(ctx, group.WorkspaceID, group.ID, boxes)
}

func (s *Service) groupDeletionSummary(ctx context.Context, workspaceID, groupID string, boxes []Sandbox) (GroupDeletionSummary, error) {
	var out GroupDeletionSummary
	for _, b := range boxes {
		switch {
		case holdsSlotStatus(b.Status):
			out.ActiveSandboxCount++
		case b.Status == StatusSuspended:
			out.SuspendedSandboxCount++
		}
	}
	if s.requireSnapshots() == nil {
		rows, err := s.Snapshots.Store.SandboxSnapshots(ctx, workspaceID, groupID, "",
			[]string{store.SandboxSnapshotAvailable}, s.Now())
		if err != nil {
			return out, store.MapError(err)
		}
		out.SnapshotCount = len(rows)
	}
	if s.requireImages() == nil {
		rows, err := s.Images.Store.SandboxBuilds(ctx, workspaceID, groupID, "", nil)
		if err != nil {
			return out, store.MapError(err)
		}
		out.ImageCount = len(rows)
	}
	if s.requireCredentials() == nil {
		rows, err := s.Credentials.ListSandboxGroupCredentials(ctx, workspaceID, groupID)
		if err != nil {
			return out, store.MapError(err)
		}
		out.CredentialCount = len(rows)
	}
	return out, nil
}

var groupDeletionSummaryGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "SandboxGroupDeletionSummary",
	Fields: graphql.Fields{
		"activeSandboxCount":    gqlutil.Typed(graphql.NewNonNull(graphql.Int), func(d GroupDeletionSummary) any { return d.ActiveSandboxCount }),
		"suspendedSandboxCount": gqlutil.Typed(graphql.NewNonNull(graphql.Int), func(d GroupDeletionSummary) any { return d.SuspendedSandboxCount }),
		"snapshotCount":         gqlutil.Typed(graphql.NewNonNull(graphql.Int), func(d GroupDeletionSummary) any { return d.SnapshotCount }),
		"imageCount":            gqlutil.Typed(graphql.NewNonNull(graphql.Int), func(d GroupDeletionSummary) any { return d.ImageCount }),
		"credentialCount":       gqlutil.Typed(graphql.NewNonNull(graphql.Int), func(d GroupDeletionSummary) any { return d.CredentialCount }),
	},
})

// deletionSummaryField is SandboxGroup.deletionSummary, read only when asked
// for: it lists the group's sandboxes, snapshots, images and credentials.
var deletionSummaryField = &graphql.Field{
	Type: groupDeletionSummaryGQLType,
	Resolve: func(p graphql.ResolveParams) (any, error) {
		g, ok := p.Source.(Group)
		if !ok || g.deletion == nil {
			return nil, nil
		}
		return g.deletion(p.Context)
	},
}
