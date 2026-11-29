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

import "context"

// FirstServiceCreated reports whether workspaceID has ever created a service,
// a Postgres or a Key Value (migration 0358, w1/m686).
func (s *PGStore) FirstServiceCreated(ctx context.Context, workspaceID string) (bool, error) {
	var created bool
	if err := s.Pool.QueryRow(ctx,
		`SELECT first_service_created FROM tenants WHERE id = $1`, workspaceID).Scan(&created); err != nil {
		return false, classify("workspace", err)
	}
	return created, nil
}

// MarkFirstServiceCreated records that workspaceID has created one. Only its
// first call writes, so every create can make it, and nothing clears it.
func (s *PGStore) MarkFirstServiceCreated(ctx context.Context, workspaceID string) error {
	_, err := s.Pool.Exec(ctx,
		`UPDATE tenants SET first_service_created = true WHERE id = $1 AND NOT first_service_created`, workspaceID)
	return err
}
