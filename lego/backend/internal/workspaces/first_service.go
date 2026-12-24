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

package workspaces

import (
	"context"
	"fmt"

	"github.com/graphql-go/graphql"
	"golang.org/x/sync/errgroup"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// firstServiceStore reads whether a workspace has ever created a service, a
// Postgres or a Key Value (*store.PGStore, migration 0358).
type firstServiceStore interface {
	FirstServiceCreated(ctx context.Context, workspaceID string) (bool, error)
}

// FirstServiceCreationCompleted is Render's query of that name (w1/m686):
// whether the workspace ownerID names has ever created a service, a Postgres
// or a Key Value, deleted ones included. The dashboard puts the first one of a
// workspace with no project in "My project" / "Production"
// (docs/render-artifacts/project-environments.md). Any member may read it.
//
// A false record is checked against what the workspace holds, and corrected
// when it holds something: a create whose own write did not land, or one a
// bex-api replica still on the previous release served.
func (s *Service) FirstServiceCreationCompleted(ctx context.Context, ownerID string) (bool, error) {
	ws, err := s.GetWorkspace(ctx, ownerID)
	if err != nil {
		return false, err
	}
	st, ok := s.Store.(firstServiceStore)
	if !ok {
		return false, core.ErrWorkspacesUnavailable
	}
	created, err := st.FirstServiceCreated(ctx, ws.ID)
	if err != nil {
		return false, workspaceReadErr(err)
	}
	if created {
		return true, nil
	}
	if created, err = s.holdsService(ctx, ws.ID); err != nil {
		return false, err
	}
	if created {
		s.RecordServiceCreated(ctx, ws.ID)
	}
	return created, nil
}

// holdsService reports whether the workspace holds a service, a Postgres or a
// Key Value, one being deleted included. A build source is not a service. A
// list that fails is an error unless another found something, which settles
// the answer: false always means all three were read. The lists run together,
// since a workspace that holds nothing needs all of them.
func (s *Service) holdsService(ctx context.Context, workspaceID string) (bool, error) {
	if s.Client == nil {
		return false, nil
	}
	var apps appv1alpha1.AppList
	var dbs appv1alpha1.DatabaseList
	var kvs appv1alpha1.KeyValueList
	var g errgroup.Group // no shared cancellation: a failed list must not stop one that finds something
	list := func(what string, into client.ObjectList) {
		g.Go(func() error {
			if err := s.ListByTenant(ctx, into, workspaceID); err != nil {
				return fmt.Errorf("listing %s: %w", what, err)
			}
			return nil
		})
	}
	list("services", &apps)
	list("databases", &dbs)
	list("key-values", &kvs)
	err := g.Wait()
	if len(core.ServiceApps(apps.Items)) > 0 || len(dbs.Items) > 0 || len(kvs.Items) > 0 {
		return true, nil
	}
	return false, err
}

// firstServiceCreationCompletedField is the query with Render's own name and
// argument. GraphQL-only: Render's REST and MCP have no such read.
func (s *Service) firstServiceCreationCompletedField() *graphql.Field {
	field := gqlutil.KeyVerb(graphql.NewNonNull(graphql.Boolean), "ownerId", s.FirstServiceCreationCompleted)
	field.Description = "Whether the workspace has ever created a service, a Postgres or a Key Value, deleted ones included." // w1/m686
	return field
}
