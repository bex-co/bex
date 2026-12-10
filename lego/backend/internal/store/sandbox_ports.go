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

// ExposedSandboxPortWorkspace is the workspace of the sandbox whose port is
// exposed (w22/m937): the one read the sandbox-ports edge makes to resolve a
// public host. ErrNotFound when the port is not exposed, which is every port
// until w22/m939's verbs write the set.
func (s *PGStore) ExposedSandboxPortWorkspace(ctx context.Context, sandboxID string, port int) (string, error) {
	var workspace string
	err := s.Pool.QueryRow(ctx, `SELECT workspace_id FROM sandbox_exposed_ports WHERE sandbox_id = $1 AND port = $2`,
		sandboxID, port).Scan(&workspace)
	return workspace, classify("sandbox exposed port", err)
}
