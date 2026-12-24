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
	"reflect"
	"strings"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"
)

// blankArgumentTargets are a service of each kind that takes one of the three
// arguments, with what the trigger does when it is left out.
var blankArgumentTargets = []struct {
	field, want string
	service     func() []client.Object
}{
	{"commitId", "commitId must name the commit to deploy; leave it out to deploy the newest commit on the service's branch", func() []client.Object {
		app := sampleApp("web", "srv-1")
		app.Spec.Image, app.Spec.Repo = "", "https://github.com/acme/web"
		return []client.Object{app}
	}},
	{"imageUrl", "imageUrl must name the image to deploy; leave it out to deploy the service's saved image", func() []client.Object {
		return []client.Object{sampleApp("web", "srv-1")}
	}},
	{"buildId", "buildId must name the build to deploy; leave it out to deploy the build source's current build", func() []client.Object {
		return []client.Object{builtCarrier("bds-1", "zot/src@sha256:new"), linkedService("web", "srv-1", "bds-1", "zot/src@sha256:old", false)}
	}},
}

// w34-routine/581: a caller whose variable is empty sends commitId "". Read as
// left out, it deployed the branch's newest commit, or the saved image or the
// current build for the other two, and was told it had succeeded.
func TestTriggerRefusesABlankCommitImageOrBuild(t *testing.T) {
	for _, tc := range blankArgumentTargets {
		for _, surface := range buildSurfaces {
			for _, blank := range []string{"", "   "} {
				t.Run(tc.field+"/"+surface+"/"+blank, func(t *testing.T) {
					ds := newFakeStore()
					svc, cl := newService(ds, tc.service()...)
					before := getApp(t, cl, "web")
					if ok, message := triggerVia(t, svc, surface, map[string]string{tc.field: blank}); ok || !strings.Contains(message, tc.want) {
						t.Errorf("%s %q = ok %v %q, want %q", tc.field, blank, ok, message, tc.want)
					}
					if after := getApp(t, cl, "web"); !reflect.DeepEqual(before, after) {
						t.Error("a refused trigger changed the App")
					}
					if ds.nextID != 0 || len(ds.byApp) != 0 {
						t.Errorf("a refused trigger opened %+v", ds.byApp)
					}
				})
			}
		}
	}
}

// Without the argument, or with GraphQL's null, the deploy opens as before.
// (Render's schema refuses a null on REST, and MCP's input schemas do too.)
func TestTriggerWithNoCommitImageOrBuildDeploys(t *testing.T) {
	for _, tc := range blankArgumentTargets {
		for _, surface := range buildSurfaces {
			for name, args := range map[string]map[string]any{"left out": {}, "null": {tc.field: nil}} {
				if name == "null" && surface != "GraphQL" {
					continue
				}
				t.Run(tc.field+"/"+surface+"/"+name, func(t *testing.T) {
					ds := newFakeStore()
					svc, _ := newService(ds, tc.service()...)
					if ok, message := triggerVia(t, svc, surface, args); !ok {
						t.Fatalf("%s %s refused: %s", tc.field, name, message)
					}
					if n := len(ds.byApp["srv-1"]); n != 1 {
						t.Errorf("%s %s opened %d deploys, want 1", tc.field, name, n)
					}
				})
			}
		}
	}
}

// A build's blank commitId built the branch's newest commit, whatever the
// scope, and spaces did too.
func TestTriggerBuildRefusesABlankCommit(t *testing.T) {
	const want = "commitId must name the commit to build; leave it out to build the newest commit on the build source's branch"
	for _, surface := range buildSurfaces {
		t.Run(surface, func(t *testing.T) {
			svc, ds, bdsID, _, manualID, _, _ := buildSourceScopeFixture(t)
			resolver := sourceHistory()
			svc.Commits = resolver
			none := map[string]any{"serviceScope": BuildDeployScopeNone}
			for _, blank := range []string{"", "   "} {
				for name, body := range map[string]map[string]any{
					"no scope": {"commitId": blank},
					"none":     {"commitId": blank, "deploy": none},
					"custom":   {"commitId": blank, "deploy": custom(manualID)},
				} {
					if _, message := triggerBuildOn(t, svc, surface, bdsID, body); !strings.Contains(message, want) {
						t.Errorf("commitId %q, %s = %q, want %q", blank, name, message, want)
					}
				}
			}
			if len(ds.byApp) != 0 || len(resolver.refs) != 0 {
				t.Errorf("refused builds opened %+v and looked up %q", ds.byApp, resolver.refs)
			}

			bodies := []map[string]any{{"deploy": none}}
			if surface == "GraphQL" { // the others' schemas refuse a null
				bodies = append(bodies, map[string]any{"commitId": nil, "deploy": none})
			}
			for _, body := range bodies {
				res, message := triggerBuildOn(t, svc, surface, bdsID, body)
				if message != "" || res.BuildRun == nil || res.BuildRun.CommitID != headCommit {
					t.Errorf("build with %v = %+v %q, want the branch head %s", body, res.BuildRun, message, headCommit)
				}
			}
		})
	}
}
