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

package logs

import "context"

// readLogPage reads one page of the resources ids, as REST's /v1/logs and
// MCP's list_logs answer it: an empty page, with its cursors, when there are
// none.
func (s *Service) readLogPage(ctx context.Context, ids []string, q LogQuery) (logPage, error) {
	if err := s.checkSandboxShape(ctx, ids, q); err != nil {
		return logPage{}, err
	}
	if len(ids) == 0 {
		if err := q.validate(); err != nil {
			return logPage{}, err
		}
		n := q.normalized()
		page := logPage{Entries: []LogEntry{}}
		page.NextStartTime, page.NextEndTime = pageCursors(nil, n.Since, n.End, n.Direction)
		return page, nil
	}
	return s.queryLogPage(ctx, ids, q)
}
