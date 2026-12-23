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
	"strings"
	"time"
)

// BuildOrigin is where one of an app's builds came from (w41/m5): when the
// first of the app's deploys that ran it was created, the plan that deploy
// ran, and the runtime it was built with. A deploy that reuses an earlier
// build (a configuration-only deploy, a restart, a rollback) runs that build's
// digest, records no runtime of its own and records the plan it runs now, so a
// rollback rule that asks how old a build is, what plan made it, or what it
// was built for, reads it here instead of off that deploy.
type BuildOrigin struct {
	// FirstDeployedAt is the creation of the oldest of the app's deploys that
	// ran the digest: on Render a Free web service's build "expires 7 days
	// after it's created" (render.com/docs/rollbacks § Build retention).
	FirstDeployedAt time.Time
	// Plan is the compute plan the oldest of those deploys ran (Deploy.Plan,
	// w41/016): a build that deploy made on Free is a Free web service's, and
	// expires 7 days after it whatever plan the service moves to. "" when
	// that deploy recorded none (it predates w5/m930): a later deploy's plan
	// says nothing about the plan the build was made on.
	Plan string
	// Runtime is the runtime the oldest of those deploys that recorded one ran
	// with (Deploy.Runtime), "" when none did.
	Runtime string
}

// BuildOrigins is the BuildOrigin of each of digests among appID's deploys. A
// deploy runs a digest when its image.sha is that digest or its resolved
// reference pins it; only a deploy that went live records either. A digest
// none of them ran is absent from the result.
func (s *PGStore) BuildOrigins(ctx context.Context, appID string, digests []string) (map[string]BuildOrigin, error) {
	out := map[string]BuildOrigin{}
	if len(digests) == 0 {
		return out, nil
	}
	rows, err := s.Pool.Query(ctx,
		`SELECT image_sha, resolved_image, plan, runtime, created_at FROM deploys
		 WHERE app_id = $1 AND (image_sha = ANY($2) OR split_part(resolved_image, '@', 2) = ANY($2))
		 ORDER BY created_at, id`, appID, digests)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var d Deploy
		if err := rows.Scan(&d.ImageSHA, &d.ResolvedImage, &d.Plan, &d.Runtime, &d.CreatedAt); err != nil {
			return nil, err
		}
		addBuildOrigin(out, d)
	}
	return out, rows.Err()
}

// addBuildOrigin folds d into origins, which holds the deploys before it in
// creation order: the first deploy of a digest sets its FirstDeployedAt and
// Plan, and the first one that recorded a runtime sets its Runtime.
func addBuildOrigin(origins map[string]BuildOrigin, d Deploy) {
	_, pinned, _ := strings.Cut(d.ResolvedImage, "@")
	for _, digest := range []string{d.ImageSHA, pinned} {
		if digest == "" {
			continue
		}
		origin, seen := origins[digest]
		if !seen {
			origin.FirstDeployedAt, origin.Plan = d.CreatedAt, d.Plan
		}
		if origin.Runtime == "" {
			origin.Runtime = d.Runtime
		}
		origins[digest] = origin
	}
}
