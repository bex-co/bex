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

package publish

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/operator/internal/build/dockertest"
)

func TestMain(m *testing.M) {
	dockertest.Isolate()
	os.Exit(m.Run())
}

// GNU cp fails on an attribute it may not set; busybox's says so and goes on.
const (
	gnuCpImage     = "debian:12-slim@sha256:8fc23199a66929a35c183c2592c022cd5a99f07fd512fc0e1b9cee4b7329fe2c"
	busyboxCpImage = "busybox:1.37.0@sha256:a7dbc319b1438115a207e11930dc4bb3e643dcb3ec0bdd694bb36cd8fad289ec"
)

// A site is staged from an image whatever its USER and its cp
// (BEX_TEST_PUBLISH=1): the real extract script, run in Docker in the
// step's own security context, copies the site of a third user's files into
// a directory that, as an emptyDir's, is root's and open to all, and leaves
// the same files each time, a link still a link. An image that runs as root
// also stages a file its owner keeps private.
func TestExtractStagesTheSiteOfAnImageOfAnyUser(t *testing.T) {
	if os.Getenv("BEX_TEST_PUBLISH") != "1" {
		t.Skip("set BEX_TEST_PUBLISH=1 to run the extract step in Docker")
	}
	const want = "./.well-known/x:x\n./assets/app.js:app\n./index.html:home\n./link.html\n"
	for name, tc := range map[string]struct{ image, user string }{
		"debian":               {gnuCpImage, "0:0"},
		"debian, not as root":  {gnuCpImage, "1000:1000"},
		"busybox":              {busyboxCpImage, "0:0"},
		"busybox, not as root": {busyboxCpImage, "1000:1000"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			defer cancel()
			want, private := want, ""
			if tc.user == "0:0" {
				want += "./private/key.html\n"
				private = " && mkdir private && echo mine > private/key.html && chmod 700 private && chmod 600 private/key.html"
			}
			// A tag of its own: removing it leaves the image to another
			// run that built the same one.
			tag := fmt.Sprintf("bex-publish-test:%d-%d", os.Getpid(), time.Now().UnixNano())
			build := exec.CommandContext(ctx, "docker", "build", "-q", "-t", tag, "-")
			build.Stdin = strings.NewReader("FROM " + tc.image + `
RUN mkdir -p /srv/site/assets /srv/site/.well-known && cd /srv/site && echo home > index.html && \
  echo app > assets/app.js && echo x > .well-known/x && ln -s index.html link.html` + private + ` && chown -R 2000:2000 .
USER ` + tc.user + "\n")
			if out, err := build.CombinedOutput(); err != nil {
				t.Fatalf("build the image: %v\n%s", err, out)
			}
			t.Cleanup(func() { _ = exec.Command("docker", "rmi", tag).Run() })

			o := testOptions()
			o.PublishPath = "/srv/site"
			extract := extractContainer(o, false)
			args := make([]string, 0, 40)
			args = append(args, "run", "--rm", "--network", "none", "--tmpfs", outMount+":mode=0777", "--security-opt", "no-new-privileges")
			for _, dropped := range extract.SecurityContext.Capabilities.Drop {
				args = append(args, "--cap-drop", string(dropped))
			}
			for _, added := range extract.SecurityContext.Capabilities.Add {
				args = append(args, "--cap-add", string(added))
			}
			for _, e := range extract.Env {
				args = append(args, "-e", e.Name+"="+e.Value)
			}
			args = append(args, tag, "sh", "-c", extract.Command[2]+`
cd `+outMount+` && find . -type f ! -path './private/*' -exec grep -H . {} + | sort && find . -type l && find . -path './private/*'`)
			var said strings.Builder
			run := exec.CommandContext(ctx, "docker", args...)
			run.Stderr = &said
			if staged, err := run.Output(); err != nil || string(staged) != want {
				t.Errorf("extract = %v, staged:\n%swant:\n%sit said:\n%s", err, staged, want, said.String())
			}
		})
	}
}
