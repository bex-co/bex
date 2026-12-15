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

package store

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// BlueprintSyncChange routes a wake-up, never a plan or a value. A new
// planning attempt can also supersede another waiting review.
type BlueprintSyncChange struct {
	BlueprintID string `json:"blueprintId"`
	SyncID      string `json:"syncId"`
	NewPlan     bool   `json:"newPlan"`
	DetailOnly  bool   `json:"detailOnly"`
}

// ListenBlueprintSyncs uses one dedicated connection for all of this
// instance's history and detail streams. A zero change after each LISTEN
// prompts a fresh read, including after a missed notification.
func (s *PGStore) ListenBlueprintSyncs(ctx context.Context, notify func(BlueprintSyncChange)) {
	core.Poll(ctx, "Blueprint sync listener", time.Second, func(ctx context.Context) error {
		return s.listenBlueprintSyncsOnce(ctx, notify)
	})
}

func (s *PGStore) listenBlueprintSyncsOnce(ctx context.Context, notify func(BlueprintSyncChange)) error {
	// Keep LISTEN off the query pool. Even a one-slot pool must still serve
	// the snapshot a notification prompts.
	conn, err := pgx.ConnectConfig(ctx, s.Pool.Config().ConnConfig)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(context.Background()) }()
	if _, err = conn.Exec(ctx, "LISTEN blueprint_sync"); err != nil {
		return err
	}
	notify(BlueprintSyncChange{})
	for {
		n, err := conn.WaitForNotification(ctx)
		if err != nil {
			return err
		}
		var change BlueprintSyncChange
		if json.Unmarshal([]byte(n.Payload), &change) == nil && change.BlueprintID != "" && change.SyncID != "" {
			notify(change)
		}
	}
}
