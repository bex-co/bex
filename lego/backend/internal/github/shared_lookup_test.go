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

package github

import (
	"context"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// slowGitHub is a fakeClient that takes a second over a commit or a tree, and
// gives up when its context ends first, as the real client does.
type slowGitHub struct {
	*fakeClient
	reads atomic.Int32
}

func (c *slowGitHub) wait(ctx context.Context) error {
	c.reads.Add(1)
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(time.Second):
		return nil
	}
}

func (c *slowGitHub) GetCommit(ctx context.Context, token, owner, repo, ref string) (Commit, error) {
	if err := c.wait(ctx); err != nil {
		return Commit{}, err
	}
	return c.fakeClient.GetCommit(ctx, token, owner, repo, ref)
}

func (c *slowGitHub) ListRepoTree(ctx context.Context, token, owner, repo, path, ref string) ([]RepoTreeEntry, error) {
	if err := c.wait(ctx); err != nil {
		return nil, err
	}
	return c.fakeClient.ListRepoTree(ctx, token, owner, repo, path, ref)
}

// leaveWhileAnotherWaits starts first, then second, and ends first's context
// while both wait. It returns once both have.
func leaveWhileAnotherWaits(first, second func(context.Context)) {
	leaving, leave := context.WithCancel(context.Background())
	defer leave()
	go first(leaving)
	synctest.Wait()
	go second(context.Background())
	synctest.Wait()
	leave()
	time.Sleep(2 * time.Second)
	synctest.Wait()
}

// A public commit's lookup is shared by every workspace that asks for the same
// repository and ref, and so is its cached answer: a caller that leaves neither
// ends it for the others nor leaves them a miss.
func TestAPublicCommitLookupGoesOnWhenItsFirstCallerLeaves(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client := &slowGitHub{fakeClient: &fakeClient{commit: Commit{SHA: testCommitA}}}
		svc := &Service{Base: &core.Base{Namespace: "default"}, GitHub: client, Store: newFakeStore()}
		resolve := func(ctx context.Context, workspace string) string {
			info, ok, err := svc.resolveCommit(ctx, workspace, "https://github.com/render-examples/express-hello-world", "main")
			if err != nil || !ok {
				return "no commit"
			}
			return info.Hash
		}

		var stayed string
		leaveWhileAnotherWaits(
			func(ctx context.Context) { resolve(ctx, "tea-a") },
			func(ctx context.Context) { stayed = resolve(ctx, "tea-b") },
		)
		if stayed != testCommitA {
			t.Errorf("the workspace that stayed got %q, want %s", stayed, testCommitA)
		}
		if later := resolve(context.Background(), "tea-c"); later != testCommitA {
			t.Errorf("the next workspace got %q, want the commit cached", later)
		}
		if got := client.reads.Load(); got != 1 {
			t.Errorf("GitHub was asked %d times, want once", got)
		}
	})
}

func TestARuntimeDetectionGoesOnWhenItsFirstCallerLeaves(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client := &slowGitHub{fakeClient: &fakeClient{token: "ghs", tree: []RepoTreeEntry{{Name: "go.mod", Type: "file"}}}}
		svc := runtimeProbeService(client.fakeClient)
		svc.GitHub = client
		detect := func(ctx context.Context) string {
			detection, err := svc.DetectRepoRuntime(ctx, "", "https://github.com/acme/mono", "main", "")
			if err != nil {
				return err.Error()
			}
			return detection.Runtime
		}

		var stayed string
		leaveWhileAnotherWaits(
			func(ctx context.Context) { detect(ctx) },
			func(ctx context.Context) { stayed = detect(ctx) },
		)
		if stayed != "go" {
			t.Errorf("the caller that stayed got runtime %q, want go", stayed)
		}
		if got := client.reads.Load(); got != 1 {
			t.Errorf("GitHub was asked %d times, want once", got)
		}
	})
}
