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

package api

import (
	"context"

	"github.com/bex-co/bex/lego/backend/internal/logs"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
)

// sandboxLogSource answers the logs service's sandbox group reads (w1/m757)
// with the sandbox service's history authorization; neither package imports
// the other.
type sandboxLogSource struct{ sandboxes *sandbox.Service }

func (s sandboxLogSource) SandboxLogWorkspace(ctx context.Context, group string) (logs.SandboxLogScope, error) {
	scope, err := s.sandboxes.LogGroupWorkspace(ctx, group)
	return logs.SandboxLogScope{Workspace: scope.Workspace, Namespace: scope.Namespace}, err
}

func (s sandboxLogSource) SandboxLogScope(ctx context.Context, q logs.SandboxLogQuery) (logs.SandboxLogScope, error) {
	scope, err := s.sandboxes.LogScope(ctx, sandbox.LogScopeQuery{
		GroupID: q.Group, Sandboxes: q.Sandboxes, Since: q.Since, Until: q.Until, Fresh: q.Fresh,
	})
	return logs.SandboxLogScope{Workspace: scope.Workspace, Namespace: scope.Namespace, Sandboxes: scope.Sandboxes}, err
}
