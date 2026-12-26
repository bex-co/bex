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

package deploys

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// rollback_kept_builds_test.go is w7/m429 t003. The registry keeps a paid
// service's 5, 15 or 30 newest replaced builds by workspace plan, besides the
// serving one (Render's "5 + current live build", w41/m5), and the operator
// publishes what it holds in status.storedImages. After more than 30
// releases, every surface offers exactly the builds held: the deploy list
// and GraphQL's buildAvailable mark the rest, and a rollback to one of them
// answers 409 while the oldest build held still rolls back. On Hobby that is
// the fifth replaced deploy, and the sixth is gone.
func TestRollbackOffersExactlyTheBuildsThePlanKeeps(t *testing.T) {
	const releases = 35
	digest := func(n int) string { return fmt.Sprintf("sha256:%064d", n) }
	for _, replaced := range []int{5, 15, 30} {
		kept := replaced + 1 // the registry's live- tags: the serving build too
		t.Run(fmt.Sprintf("%d replaced builds kept", replaced), func(t *testing.T) {
			ctx := context.Background()
			ds := newFakeStore()
			app := sampleApp("web", "srv-1")
			// A paid service: the Free expiry is not in play.
			app.Spec.Image, app.Spec.Repo, app.Spec.Tier = "", "https://github.com/a/app", "starter"
			deploys := map[int]store.Deploy{}
			for n := 1; n <= releases; n++ {
				deploys[n] = liveDeploy(t, ds, "srv-1", "", int64(n), fmt.Sprintf("%s:gen-%d@%s", clusterRepo, n, digest(n)))
			}
			app.Status.Image = fmt.Sprintf("%s:gen-%d@%s", clusterRepo, releases, digest(releases))
			app.Status.ImageDigest = &appv1alpha1.ImageDigestStatus{Generation: releases, Digest: digest(releases)}
			held := []string{}
			for n := releases - kept + 1; n <= releases; n++ {
				held = append(held, digest(n))
			}
			app.Status.StoredImages = &appv1alpha1.StoredImagesStatus{Generation: releases, Digests: held}
			svc, _ := newService(ds, app)

			recordLiveReleases(t, svc)
			rows, err := svc.List(ctx, "web", ListFilter{Limit: 100})
			if err != nil {
				t.Fatal(err)
			}
			if len(rows) != releases {
				t.Fatalf("listed %d deploys, want %d", len(rows), releases)
			}
			buildAvailable := deployGQLType.Fields()["buildAvailable"].Resolve
			offered := 0
			for _, row := range rows {
				available, err := buildAvailable(graphql.ResolveParams{Source: row})
				if err != nil {
					t.Fatal(err)
				}
				if available != !row.BuildGone {
					t.Errorf("deploy %s: buildAvailable = %v with BuildGone %v", row.ID, available, row.BuildGone)
				}
				if !row.BuildGone {
					offered++
				}
			}
			if offered != kept {
				t.Errorf("%d deploys read as having their build, want the live one and %d replaced", offered, replaced)
			}

			// The (replaced+1)-th replaced deploy is gone, the replaced-th
			// is the oldest still held.
			gone, oldestHeld := deploys[releases-replaced-1], deploys[releases-replaced]
			_, err = svc.Rollback(ctx, "web", gone.ID)
			if !errors.Is(err, core.ErrConflict) || !strings.Contains(err.Error(), "no longer stored") {
				t.Fatalf("rollback to replaced deploy %d = %v, want the no-longer-stored conflict", replaced+1, err)
			}
			if one, err := svc.Get(ctx, "web", gone.ID); err != nil || !one.BuildGone {
				t.Fatalf("Get(replaced deploy %d) BuildGone = %v (err %v), want true", replaced+1, one.BuildGone, err)
			}
			if pre := rollbackPrecondition(t, svc, "web"); pre != "" {
				t.Fatalf("deployActions rollback precondition = %q, want none", pre)
			}
			if _, err := svc.Rollback(ctx, "web", oldestHeld.ID); err != nil {
				t.Fatalf("rollback to replaced deploy %d, the oldest held: %v", replaced, err)
			}
		})
	}
}
