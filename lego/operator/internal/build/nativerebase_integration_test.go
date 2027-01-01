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
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/operator/internal/registry"
)

// testZotImage is the Zot production runs (deploy/gitops/base/zot.yaml): bex's
// build of v2.1.24 (deploy/zot, w8-routine/627).
const testZotImage = "ghcr.io/bex-co/bex-operator:zot-2.1.24-bex.1-cc7c12264375e27e9db3b1f3cb132e20162a52d2@sha256:a9f5a6063d491f9c92cd42b374aac305ae1211eba517e09e2fdc7143644590ce"

func startTestZot(t *testing.T, client *http.Client) string {
	t.Helper()
	zotName := fmt.Sprintf("bex-m1080-zot-%d", time.Now().UnixNano())
	if startOut, err := exec.Command("docker", "run", "-d", "--rm",
		"--name", zotName, "-p", "127.0.0.1::5000", testZotImage,
	).CombinedOutput(); err != nil {
		t.Fatalf("start zot: %v\n%s", err, startOut)
	}
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", zotName).Run() })

	portOut, err := exec.Command("docker", "port", zotName, "5000/tcp").CombinedOutput()
	if err != nil {
		t.Fatalf("inspect zot port: %v\n%s", err, portOut)
	}
	zotHost := strings.TrimSpace(strings.Split(strings.TrimSpace(string(portOut)), "\n")[0])
	host := "localhost:" + zotHost[strings.LastIndex(zotHost, ":")+1:]

	for range 40 {
		resp, err := client.Get("http://" + host + "/v2/")
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return host
			}
		}
		time.Sleep(150 * time.Millisecond)
	}
	t.Fatalf("zot at %s did not become ready", host)
	return ""
}

func buildAndPushTestImage(t *testing.T, client *http.Client, host, tmpDir, name, dockerfile, repoTag, annContent string, platform registry.Platform) string {
	t.Helper()
	work := filepath.Join(tmpDir, name)
	ctxDir, outDir, nativeDir := filepath.Join(work, "ctx"), filepath.Join(work, "out"), filepath.Join(work, "native")
	for _, d := range []string{ctxDir, outDir, nativeDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(nativeDir, "Dockerfile"), []byte(dockerfile), 0o644); err != nil {
		t.Fatal(err)
	}
	startScript := "#!/bin/sh\necho \"app=deploy-1 base=$(cat /etc/bex-base-version) rt=$(/usr/local/bin/myrt) os_env=$OS_BASE node_env=$NODE_VERSION app_env=$APP_SECRET\"\n"
	if err := os.WriteFile(filepath.Join(ctxDir, "start.sh"), []byte(startScript), 0o755); err != nil {
		t.Fatal(err)
	}
	if annContent != "" {
		if err := os.WriteFile(filepath.Join(nativeDir, nativeBaseAnnotationsName), []byte(annContent), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	bkCmd := exec.Command("docker", "run", "--rm", "--privileged", "--network", "host",
		"-v", ctxDir+":/source:ro", "-v", nativeDir+":/native:ro", "-v", outDir+":/output",
		"--entrypoint", "sh", defaultBuildkitImage,
		"-eu", "-c", nativeBaseAnnotationsStamp+`buildctl-daemonless.sh "$@"`, "bex-buildkit",
		"build", "--frontend", "dockerfile.v0",
		"--local", "context=/source", "--local", "dockerfile=/native",
		"--output", imageOutput,
	)
	if out, err := bkCmd.CombinedOutput(); err != nil {
		t.Fatalf("buildkit %s failed: %v\n%s", name, err, out)
	}
	skCmd := exec.Command("docker", "run", "--rm", "--network", "host",
		"-v", outDir+":/output:ro", defaultPushImage,
		"copy", "--dest-tls-verify=false",
		"oci-archive:/output/image.tar", "docker://"+host+"/"+repoTag,
	)
	if out, err := skCmd.CombinedOutput(); err != nil {
		t.Fatalf("skopeo push %s failed: %v\n%s", name, err, out)
	}
	repo, tag, _ := strings.Cut(repoTag, ":")
	detail, err := registry.ReadImageDetailForPlatform(context.Background(), client, host, repo, tag, "", platform)
	if err != nil {
		t.Fatalf("read pushed %s from zot: %v", repoTag, err)
	}
	return detail.Digest
}

// TestNativeRollbackRebaseRealZotAndBuildKit verifies w35/m1080 end-to-end
// against real Zot, real BuildKit (v0.30.0) with nativeBaseAnnotationsStamp,
// real Skopeo (v1.22.2), and real `docker run` execution of the rebased image.
func TestNativeRollbackRebaseRealZotAndBuildKit(t *testing.T) {
	if os.Getenv("BEX_BUILDKIT_INTEGRATION") != "1" {
		t.Skip("set BEX_BUILDKIT_INTEGRATION=1 to run real Zot + BuildKit + docker rebase verification")
	}
	if _, err := exec.LookPath("docker"); err != nil {
		t.Skip("docker unavailable")
	}
	saveRestoreNativeCatalog(t)

	client := &http.Client{Timeout: 30 * time.Second}
	host := startTestZot(t, client)
	platform := registry.Platform{OS: "linux", Architecture: runtime.GOARCH}
	tmpDir := t.TempDir()
	buildAndPush := func(name, dockerfile, repoTag, annContent string) string {
		return buildAndPushTestImage(t, client, host, tmpDir, name, dockerfile, repoTag, annContent, platform)
	}

	// 2. Build and push real multi-layer common bases (v1 & v2) and runtime primaries (v1 & v2) to Zot.
	commonV1Digest := buildAndPush("common-v1", fmt.Sprintf(`FROM %s
RUN mkdir -p /etc /usr/local /opt/render/project/src && echo common-v1 > /etc/bex-base-version
ENV OS_BASE=v1
`, nativePreparerImage), "bases/common:v1", "")

	commonV2Digest := buildAndPush("common-v2", fmt.Sprintf(`FROM %s
RUN mkdir -p /etc /usr/local /opt/render/project/src && echo common-v2 > /etc/bex-base-version
ENV OS_BASE=v2
`, nativePreparerImage), "bases/common:v2", "")

	primaryV1Digest := buildAndPush("primary-v1", fmt.Sprintf(`FROM %s
RUN mkdir -p /usr/local/bin /usr/lib && printf '#!/bin/sh\necho runtime-24.21.0\n' > /usr/local/bin/myrt && chmod +x /usr/local/bin/myrt && echo VERSION_CODENAME=bookworm > /usr/lib/os-release
ENV NODE_VERSION=24.21.0
`, nativePreparerImage), "bases/node:24.21", "")

	primaryV2Digest := buildAndPush("primary-v2", fmt.Sprintf(`FROM %s
RUN mkdir -p /usr/local/bin /usr/lib && printf '#!/bin/sh\necho runtime-24.22.3\n' > /usr/local/bin/myrt && chmod +x /usr/local/bin/myrt && echo VERSION_CODENAME=bookworm > /usr/lib/os-release
ENV NODE_VERSION=24.22.3
`, nativePreparerImage), "bases/node:24.22", "")

	commonV1Ref := host + "/bases/common@" + commonV1Digest
	commonV2Ref := host + "/bases/common@" + commonV2Digest
	primaryV1Ref := host + "/bases/node@" + primaryV1Digest
	primaryV2Ref := host + "/bases/node@" + primaryV2Digest

	// 3. Build Deploy 1 on commonV1 + primaryV1 with real OCI manifest annotations.
	deploy1Anns, err := FormatNativeBaseAnnotations(NativeBaseAnnotations(
		"node", "24", "24.21.0", false,
		commonV1Ref, primaryV1Ref, primaryV1Ref,
	))
	if err != nil {
		t.Fatal(err)
	}
	deploy1DF := fmt.Sprintf(`FROM %s
COPY --link --from=%s /usr/lib/os-release /opt/bex-primary-os-release
COPY --link --from=%s /usr/local/ /usr/local/
ENV NODE_VERSION="24.21.0"
WORKDIR /opt/render/project/src
COPY . .
CMD ["/bin/sh", "/opt/render/project/src/start.sh"]
`, commonV1Ref, primaryV1Ref, primaryV1Ref)
	deploy1Digest := buildAndPush("deploy-1", deploy1DF, "tea-w1/app:gen-1", deploy1Anns)
	deploy1Ref := host + "/tea-w1/app:gen-1@" + deploy1Digest

	runImage := func(imgRef string) string {
		t.Helper()
		t.Cleanup(func() {
			_ = exec.Command("docker", "rmi", "-f", imgRef).Run()
		})
		if pullOut, err := exec.Command("docker", "pull", "-q", imgRef).CombinedOutput(); err != nil {
			t.Fatalf("docker pull %s failed: %v\n%s", imgRef, err, pullOut)
		}
		out, err := exec.Command("docker", "run", "--rm", "-e", "APP_SECRET=from-deploy-1", imgRef).Output()
		if err != nil {
			t.Fatalf("docker run %s failed: %v", imgRef, err)
		}
		return strings.TrimSpace(string(out))
	}

	gotBefore := runImage(deploy1Ref)
	wantBefore := "app=deploy-1 base=common-v1 rt=runtime-24.21.0 os_env=v1 node_env=24.21.0 app_env=from-deploy-1"
	if gotBefore != wantBefore {
		t.Fatalf("deploy 1 output:\n got: %q\nwant: %q", gotBefore, wantBefore)
	}

	// 4. Advance the platform's current native common base and Node 24 runtime line to v2.
	nativeCommonBase = commonV2Ref
	nativeRuntimeArtifacts = map[string]string{}
	setNode24LineImage(primaryV2Ref)

	// 5. Rebase Deploy 1 onto the current v2 base + primary via real Zot (no build Job).
	res := NativeRollbackRebase(context.Background(), RebaseNativeOptions{
		TargetImage:        deploy1Ref,
		DestTag:            "gen-3",
		PlatformHTTPClient: client,
		ExternalHTTPClient: client,
		Platform:           &platform,
	})
	if !res.Applied || res.Reason != RebaseReasonRebased {
		t.Fatalf("expected rebased outcome, got %+v", res)
	}
	if res.Digest == deploy1Digest {
		t.Fatalf("rebased digest equals deploy 1 digest %s", deploy1Digest)
	}
	if res.Note != "Using current Node 24.22.3 runtime base for rollback" {
		t.Fatalf("unexpected deploy log note: %q", res.Note)
	}

	// 6. Execute the rebased rollback image pulled straight from Zot!
	gotAfter := runImage(res.Image)
	wantAfter := "app=deploy-1 base=common-v2 rt=runtime-24.22.3 os_env=v2 node_env=24.22.3 app_env=from-deploy-1"
	if gotAfter != wantAfter {
		t.Fatalf("rebased rollback container output:\n got: %q\nwant: %q", gotAfter, wantAfter)
	}

	// 7. Verify Deploy 1's stored artifact in Zot is completely untouched.
	gen1After, err := registry.ReadImageDetailForPlatform(context.Background(), client, host, "tea-w1/app", "gen-1", "", platform)
	if err != nil {
		t.Fatalf("read gen-1 after rebase: %v", err)
	}
	if gen1After.Digest != deploy1Digest {
		t.Fatalf("deploy 1 tag gen-1 was modified: got %s, want %s", gen1After.Digest, deploy1Digest)
	}

	// 8. A second rollback targeting the already-current rebased image reports already_current.
	res2 := NativeRollbackRebase(context.Background(), RebaseNativeOptions{
		TargetImage:        res.Image,
		DestTag:            "gen-4",
		PlatformHTTPClient: client,
		ExternalHTTPClient: client,
		Platform:           &platform,
	})
	if res2.Applied || res2.Reason != RebaseReasonAlreadyCurrent || res2.Image != res.Image {
		t.Fatalf("expected already_current on second rollback, got %+v", res2)
	}
	t.Logf("E2E verified: deploy1=%s -> rebased=%s (output=%q)", deploy1Digest[:19], res.Digest[:19], gotAfter)
}
