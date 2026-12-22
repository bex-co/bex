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
	"fmt"
	"slices"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// countingCommits answers every commit read and counts them.
type countingCommits struct{ calls int }

const countedCommit = "0123456789abcdef0123456789abcdef01234567"

func (c *countingCommits) RecentCommits(context.Context, string, string, string, int) ([]store.CommitInfo, error) {
	c.calls++
	return []store.CommitInfo{{Hash: countedCommit, Message: "m"}}, nil
}

func (c *countingCommits) ResolveCommit(context.Context, string, string, string) (store.CommitInfo, bool, error) {
	c.calls++
	return store.CommitInfo{Hash: countedCommit, Message: "m"}, true, nil
}

// A document that selects a service's or a build source's commits, at any
// depth, needs git.view of a scoped key, and is refused whole before any
// resolver runs. Other callers read them as before.
func TestNestedCommitReadsNeedGitView(t *testing.T) {
	srv, grants, bdsID, srvID := buildSourceScopeTestServer(t)
	srv.Apps.Workspace = nil // the services list then reads the one namespace
	src := &countingCommits{}
	srv.Apps.CommitList, srv.Apps.Commits = src, src
	var web appv1alpha1.App
	if err := srv.Apps.Client.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: srvID}, &web); err != nil {
		t.Fatal(err)
	}
	web.Spec.Image, web.Spec.Repo, web.Spec.Branch = "", "https://github.com/acme/web", "main"
	if err := srv.Apps.Client.Update(context.Background(), &web); err != nil {
		t.Fatal(err)
	}

	lacking, holding, all := keyOf("key-lacking"), keyOf("key-holding"), keyOf("key-all")
	grants.set(lacking.Subject, grantOf("services:read_write", "build_sources:read"))
	grants.set(holding.Subject, grantOf("services:read_write", "build_sources:read", "git:read"))

	for field, sel := range map[string]string{
		"repoCommits": `repoCommits(branch: "main") { id message }`,
		"repoCommit":  `repoCommit(ref: "main") { id message }`,
	} {
		for name, doc := range map[string]string{
			"service":         fmt.Sprintf(`{ service(id: %q) { %s } }`, srvID, sel),
			"server":          fmt.Sprintf(`{ server(id: %q) { %s } }`, srvID, sel),
			"services":        fmt.Sprintf(`{ services { %s } }`, sel),
			"buildSource":     fmt.Sprintf(`{ buildSource(id: %q) { %s } }`, bdsID, sel),
			"alias":           fmt.Sprintf(`{ service(id: %q) { x: %s } }`, srvID, sel),
			"inline fragment": fmt.Sprintf(`{ service(id: %q) { ... on Service { %s } } }`, srvID, sel),
			"named fragment":  fmt.Sprintf(`query { service(id: %q) { ...C } } fragment C on Service { %s }`, srvID, sel),
			"second root":     fmt.Sprintf(`{ services { id } service(id: %q) { %s } }`, srvID, sel),
			"mutation result": fmt.Sprintf(`mutation { suspendService(id: %q) { %s } }`, srvID, sel),
		} {
			t.Run(field+" "+name, func(t *testing.T) {
				src.calls = 0
				out := graphqlDo(t, srv, lacking, doc)
				if graphqlCode(out) != core.KeyPermissionDeniedCode || !slices.Equal(graphqlRequiredGrants(out), []string{string(core.KeyGitView)}) {
					t.Errorf("key without git:read: %v, want a refusal naming %s", out, core.KeyGitView)
				}
				if out["data"] != nil || src.calls != 0 {
					t.Errorf("refused document answered %v after %d repository reads", out["data"], src.calls)
				}
				for _, id := range []core.Identity{holding, all, sessionOf("member")} {
					src.calls = 0
					if out := graphqlDo(t, srv, id, doc); out["errors"] != nil || src.calls == 0 {
						t.Errorf("%s: errors %v after %d repository reads", id.Subject, out["errors"], src.calls)
					}
				}
			})
		}
	}

	// Without the commit fields the same key reads the service.
	if out := graphqlDo(t, srv, lacking, fmt.Sprintf(`{ service(id: %q) { id repo } }`, srvID)); out["errors"] != nil {
		t.Errorf("service read without commits: %v", out["errors"])
	}
}
