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

package build

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/operator/internal/registry"
)

// A rollback can run a build older than every build the registry keeps, when
// GC has not yet dropped it: the operator then tags it live- again, and that
// newest tag must hold the image the service runs. Zot v2.1.22 dated a tag by
// the first push of its image, so the next GC removed it; v2.1.24 dates a tag
// by its own push (w8-routine/627). BEX_TEST_ZOT_IMAGE runs it on another Zot.
func TestGCKeepsTheBuildARollbackServesHoweverOldItIs(t *testing.T) {
	if os.Getenv("BEX_TEST_ZOT") != "1" {
		t.Skip("set BEX_TEST_ZOT=1 to push to the pinned Zot with the pinned skopeo in Docker")
	}
	dir := t.TempDir()
	z := startReloadingZot(t, dir, cmp.Or(os.Getenv("BEX_TEST_ZOT_IMAGE"), testZotImage), 1, 1)
	z.waitForIdle(t) // the next GC is the one this test starts

	const app, builds = "site-0", 11 // one more than the ten live- builds kept
	repo := z.repo(app)
	tagLive := func(release int, digest string) {
		t.Helper()
		// Not the operator's own client, which dials only the first address of
		// a name: a runner's localhost is ::1 first, and Docker publishes on
		// 127.0.0.1.
		if err := registry.TagManifest(context.Background(), http.DefaultClient, z.host, repo, digest, fmt.Sprintf("live-%d", release), z.appAuth[app]); err != nil {
			t.Fatal(err)
		}
	}
	first := ""
	for n := 1; n <= builds; n++ {
		image := ociImage(t, randomLayer(t, "out"))
		z.push(t, dir, app, image)
		first = cmp.Or(first, image.manifest.digest)
		tagLive(n, image.manifest.digest)
	}
	tagLive(builds+1, first)

	// A change of retention restarts GC, as a plan change does.
	collected := "gc successfully completed for /var/lib/registry/" + repo
	before := countIn(z.log(t), collected)
	z.creds = &registry.Creds{Client: z.cl, ZotNamespace: z.creds.ZotNamespace, HTPasswdName: z.creds.HTPasswdName,
		ConfigName: z.creds.ConfigName, Registry: z.creds.Registry, RetentionCount: 6}
	z.grant(t, "site-new")
	for deadline := time.Now().Add(time.Minute); countIn(z.log(t), collected) == before; time.Sleep(200 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("no GC followed the change of retention")
		}
	}

	// GC drops a tag first, and the image itself once its push is gcDelay old.
	tagged := func(tag string) bool {
		t.Helper()
		req, err := http.NewRequest(http.MethodHead, "http://"+z.host+"/v2/"+repo+"/manifests/"+tag, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", z.appAuth[app])
		req.Header.Set("Accept", "application/vnd.oci.image.manifest.v1+json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		return resp.StatusCode == http.StatusOK
	}
	if serving := fmt.Sprintf("live-%d", builds+1); !tagged(serving) {
		t.Errorf("GC dropped %s, the build the rollback serves", serving)
	}
	if tagged("live-2") {
		t.Error("GC kept live-2, which eleven newer live- tags put out of the ten kept: this run shows nothing")
	}
}
