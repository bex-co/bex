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

package envgroups

import (
	"context"
	"errors"
	"testing"

	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func environmentResolver(ids ...string) func(context.Context, string) (string, error) {
	allowed := make(map[string]bool, len(ids))
	for _, id := range ids {
		allowed[id] = true
	}
	return func(_ context.Context, id string) (string, error) {
		if !allowed[id] {
			return "", core.ErrNotFound
		}
		return core.DefaultTenant, nil
	}
}

func TestEnvGroupScopeConstrainsLinksAndMoveIsAtomic(t *testing.T) {
	ctx := testCtx()
	web := sampleApp("web")
	web.Labels = map[string]string{core.LabelEnvironment: "env-a"}
	standalone := sampleApp("standalone")
	svc := newService(newFakeStore(), web, standalone)
	svc.EnvironmentWorkspace = environmentResolver("env-a", "env-b")
	group, err := svc.CreateEnvGroup(ctx, CreateEnvGroupRequest{
		Name: "scoped", EnvironmentID: "env-a", ServiceIDs: []string{"web"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.LinkService(ctx, group.ID, "standalone", ""); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("cross-scope link = %v", err)
	}
	// web holds the group in env-a, as on Render (w1/191).
	if _, err := svc.MoveEnvGroup(ctx, group.ID, ptr.To("env-b")); !hasCode(err, core.CodeEnvGroupMoveLinkedServices) || !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("move out of a linked service's environment = %v, want %s", err, core.CodeEnvGroupMoveLinkedServices)
	}
	unchanged, _ := svc.GetEnvGroup(ctx, group.ID)
	if unchanged.EnvironmentID != "env-a" || len(unchanged.ServiceLinks) != 1 {
		t.Fatalf("failed move mutated group: %+v", unchanged)
	}
	app := getApp(t, svc.Client, "web")
	base := client.MergeFrom(app.DeepCopy())
	app.Labels[core.LabelEnvironment] = "env-b"
	if err := svc.Client.Patch(ctx, app, base); err != nil {
		t.Fatal(err)
	}
	moved, err := svc.MoveEnvGroup(ctx, group.ID, ptr.To("env-b"))
	if err != nil || moved.EnvironmentID != "env-b" || len(moved.ServiceLinks) != 1 {
		t.Fatalf("compatible move = %+v err=%v", moved, err)
	}
	// Leaving for workspace scope is leaving the environment too: Render's
	// refusal names no destination (w1/191). Once web is unlinked, the group
	// leaves.
	if _, err := svc.MoveEnvGroup(ctx, group.ID, nil); !hasCode(err, core.CodeEnvGroupMoveLinkedServices) {
		t.Fatalf("workspace move with web linked in env-b = %v, want %s", err, core.CodeEnvGroupMoveLinkedServices)
	}
	if g, _ := svc.GetEnvGroup(ctx, group.ID); g.EnvironmentID != "env-b" {
		t.Fatalf("refused workspace move left the group in %q", g.EnvironmentID)
	}
	if _, err := svc.UnlinkService(ctx, group.ID, "web", ""); err != nil {
		t.Fatal(err)
	}
	if g, err := svc.MoveEnvGroup(ctx, group.ID, nil); err != nil || g.EnvironmentID != "" {
		t.Fatalf("workspace move of an unlinked group = %+v, %v", g, err)
	}
}

// hasCode reports whether err carries the coded refusal code.
func hasCode(err error, code string) bool {
	var coded *core.CodedError
	return errors.As(err, &coded) && coded.Code == code
}

// w8/179: Render links a group with no environment to any service in the
// workspace, in a project environment or not.
func TestWorkspaceEnvGroupLinksServicesInAnyEnvironment(t *testing.T) {
	ctx := testCtx()
	inEnv := sampleApp("in-env")
	inEnv.Labels = map[string]string{core.LabelEnvironment: "env-a"}
	standalone := sampleApp("standalone")
	svc := newService(newFakeStore(), inEnv, standalone)
	svc.EnvironmentWorkspace = environmentResolver("env-a", "env-b")
	group, err := svc.CreateEnvGroup(ctx, CreateEnvGroupRequest{Name: "shared", ServiceIDs: []string{"standalone"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.LinkService(ctx, group.ID, "in-env", ""); err != nil {
		t.Fatalf("workspace group → environment service = %v", err)
	}
	// Scoping the group into an environment still requires every link to be in it.
	if _, err := svc.MoveEnvGroup(ctx, group.ID, ptr.To("env-a")); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("scoping a group with an outside link = %v", err)
	}
	scoped, err := svc.CreateEnvGroup(ctx, CreateEnvGroupRequest{Name: "scoped", EnvironmentID: "env-b"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.LinkService(ctx, scoped.ID, "in-env", ""); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("env-b group → env-a service = %v", err)
	}
}

func TestCloneEnvGroupCopiesContentsWithoutLinksOrValues(t *testing.T) {
	ctx := testCtx()
	svc := newService(newFakeStore(), sampleApp("web"))
	source, err := svc.CreateEnvGroup(ctx, CreateEnvGroupRequest{
		Name: "source", EnvVars: []CreateEnvVarInput{{Key: "TOKEN", Value: "secret"}},
		SecretFiles: []SecretFileView{{Name: "cert.pem", Content: "pem-secret"}},
		ServiceIDs:  []string{"web"},
	})
	if err != nil {
		t.Fatal(err)
	}
	clone, err := svc.CloneEnvGroup(ctx, source.ID, CloneEnvGroupRequest{Name: "copy"})
	if err != nil {
		t.Fatal(err)
	}
	if clone.ID == source.ID || clone.Name != "copy" || len(clone.ServiceLinks) != 0 ||
		len(clone.EnvVars) != 1 || clone.EnvVars[0].Value != "" ||
		len(clone.SecretFiles) != 1 || clone.SecretFiles[0].Content != "" {
		t.Fatalf("clone response leaked or copied links: %+v", clone)
	}
	if got, _ := svc.GetEnvGroupVar(ctx, clone.ID, "TOKEN"); got.Value != "secret" {
		t.Fatalf("cloned value = %+v", got)
	}
	if got, _ := svc.GetEnvGroupFile(ctx, clone.ID, "cert.pem"); got.Content != "pem-secret" {
		t.Fatalf("cloned file = %+v", got)
	}
	if sourceAfter, _ := svc.GetEnvGroup(ctx, source.ID); len(sourceAfter.ServiceLinks) != 1 {
		t.Fatalf("source mutated: %+v", sourceAfter)
	}
}

func TestCreateEnvGroupRejectsEnvironmentMismatchedInitialServiceWithoutOrphan(t *testing.T) {
	web := &appv1alpha1.App{}
	*web = *sampleApp("web")
	web.Labels = map[string]string{core.LabelEnvironment: "env-b"}
	store := newFakeStore()
	svc := newService(store, web)
	svc.EnvironmentWorkspace = environmentResolver("env-a", "env-b")
	_, err := svc.CreateEnvGroup(testCtx(), CreateEnvGroupRequest{
		Name: "scoped", EnvironmentID: "env-a", ServiceIDs: []string{"web"},
	})
	if !errors.Is(err, core.ErrConflict) {
		t.Fatalf("create mismatch = %v", err)
	}
	ids, _ := store.List(testCtx(), "env-groups")
	if len(ids) != 0 {
		t.Fatalf("orphan group paths: %v", ids)
	}
}

func TestEnvironmentAliasesPreserveGroupMetadataLinksAndWorkspace(t *testing.T) {
	const stored = "env-c185th5c2rvvnhbfiltg"
	const public = "evm-c185th5c2rvvnhbfiltg"
	const otherStored = "env-c185th5c2rvvnhbfilt0"
	const otherPublic = "evm-c185th5c2rvvnhbfilt0"
	const foreignPublic = "evm-c185th5c2rvvnhbfilt1"

	for _, input := range []string{stored, public} {
		t.Run(input, func(t *testing.T) {
			web := sampleApp("web")
			web.Labels = map[string]string{core.LabelEnvironment: stored}
			svc := newService(newFakeStore(), web)
			svc.EnvironmentWorkspace = func(_ context.Context, environmentID string) (string, error) {
				switch environmentID {
				case stored, otherStored:
					return core.DefaultTenant, nil
				case "env-c185th5c2rvvnhbfilt1":
					return "tea-foreign", nil
				default:
					return "", core.ErrNotFound
				}
			}
			group, err := svc.CreateEnvGroup(tctx(t), CreateEnvGroupRequest{
				Name: "shared", EnvironmentID: input, ServiceIDs: []string{"web"},
			})
			if err != nil || group.EnvironmentID != public || len(group.ServiceLinks) != 1 {
				t.Fatalf("create with %s: %+v, %v", input, group, err)
			}
			storedGroup, ok := svc.fakeGroups().Row(group.ID)
			if !ok || storedGroup.EnvironmentID != stored {
				t.Fatalf("stored group environment=%q, found=%v", storedGroup.EnvironmentID, ok)
			}
			memberships, err := svc.ListEnvironmentMemberships(tctx(t), "")
			if err != nil || len(memberships) != 1 || memberships[0].EnvironmentID != stored {
				t.Fatalf("internal membership = %+v, err=%v", memberships, err)
			}
			for _, selector := range []string{stored, public} {
				filter := EnvGroupListFilter{EnvironmentIDs: []string{selector}}
				groups, err := svc.ListEnvGroupsFiltered(tctx(t), filter)
				if filter.EnvironmentIDs[0] != selector {
					t.Fatal("list mutated the caller's environment selector")
				}
				if err != nil || len(groups) != 1 || groups[0].ID != group.ID || groups[0].EnvironmentID != public {
					t.Fatalf("filter with %s: %+v, %v", selector, groups, err)
				}
			}
			if moved, err := svc.MoveEnvGroup(tctx(t), group.ID, ptr.To(public)); err != nil || moved.EnvironmentID != public {
				t.Fatalf("move to same environment via alias: %+v, %v", moved, err)
			}
			if _, err := svc.MoveEnvGroup(tctx(t), group.ID, ptr.To(otherPublic)); !hasCode(err, core.CodeEnvGroupMoveLinkedServices) {
				t.Fatalf("alias bypassed linked-service placement: %v", err)
			} else {
				var coded *core.CodedError
				if !errors.As(err, &coded) || coded.Params["environmentId"] != public {
					t.Fatalf("move refusal did not expose the canonical environment: %v", err)
				}
			}
			if _, err := svc.MoveEnvGroup(tctx(t), group.ID, ptr.To(foreignPublic)); !errors.Is(err, core.ErrForbidden) {
				t.Fatalf("alias bypassed workspace binding: %v", err)
			}
			storedGroup, ok = svc.fakeGroups().Row(group.ID)
			if !ok || storedGroup.EnvironmentID != stored || getApp(t, svc.Client, "web").Labels[core.LabelEnvironment] != stored {
				t.Fatalf("alias or refused move changed durable placement: group=%q, found=%v", storedGroup.EnvironmentID, ok)
			}
			clone, err := svc.CloneEnvGroup(tctx(t), group.ID, CloneEnvGroupRequest{Name: "copy", EnvironmentID: public})
			if err != nil || clone.EnvironmentID != public || len(clone.ServiceLinks) != 0 {
				t.Fatalf("clone into canonical environment: %+v, %v", clone, err)
			}
			moved, err := svc.MoveEnvGroup(tctx(t), clone.ID, ptr.To(otherPublic))
			if err != nil || moved.EnvironmentID != otherPublic {
				t.Fatalf("move unlinked clone: %+v, %v", moved, err)
			}
			storedClone, ok := svc.fakeGroups().Row(clone.ID)
			if !ok || storedClone.EnvironmentID != otherStored {
				t.Fatalf("move persisted public alias: environment=%q, found=%v", storedClone.EnvironmentID, ok)
			}
		})
	}
}

// w4/m187: grouping teardown detaches a group, keeping its contents and links;
// a group a concurrent writer already moved is left alone. A workspace group
// links to any service, so a link into another environment no longer blocks
// the detach (w8/179).
func TestDetachEnvironmentKeepsContentAndOnlyAcceptsDepartingLinks(t *testing.T) {
	ctx := testCtx()
	web := sampleApp("web")
	web.Labels = map[string]string{core.LabelEnvironment: "env-a"}
	other := sampleApp("other")
	other.Labels = map[string]string{core.LabelEnvironment: "env-b"}
	svc := newService(newFakeStore(), web, other)
	svc.EnvironmentWorkspace = environmentResolver("env-a", "env-b")
	group, err := svc.CreateEnvGroup(ctx, CreateEnvGroupRequest{
		Name: "scoped", EnvironmentID: "env-a", ServiceIDs: []string{"web"},
		EnvVars: []CreateEnvVarInput{{Key: "QA_PLACEMENT", Value: "saved"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	before, err := svc.GetEnvGroup(ctx, group.ID)
	if err != nil {
		t.Fatal(err)
	}
	// A different expected environment (a concurrent move already happened)
	// is a no-op, not a clear.
	if err := svc.DetachEnvironment(ctx, group.ID, "env-b"); err != nil {
		t.Fatalf("detach from a stale environment: %v", err)
	}
	if got, _ := svc.GetEnvGroup(ctx, group.ID); got.EnvironmentID != "env-a" {
		t.Fatalf("stale-environment detach changed scope to %q", got.EnvironmentID)
	}

	if err := svc.DetachEnvironment(ctx, group.ID, "env-a"); err != nil {
		t.Fatalf("teardown detach with a departing linked service: %v", err)
	}
	after, err := svc.GetEnvGroup(ctx, group.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.EnvironmentID != "" || len(after.ServiceLinks) != 1 || after.ServiceLinks[0] != before.ServiceLinks[0] || after.Revision != before.Revision {
		t.Fatalf("after detach = %+v, want workspace scope with links %v and revision %q kept", after, before.ServiceLinks, before.Revision)
	}
	if v, _ := svc.GetEnvGroupVar(ctx, group.ID, "QA_PLACEMENT"); v.Value != "saved" {
		t.Fatalf("group value after detach = %+v", v)
	}
	// Retry after the detach already landed is a no-op.
	if err := svc.DetachEnvironment(ctx, group.ID, "env-a"); err != nil {
		t.Fatalf("retry detach: %v", err)
	}

	// A link into ANOTHER environment stays valid for a workspace group.
	foreign, err := svc.CreateEnvGroup(ctx, CreateEnvGroupRequest{Name: "foreign-link", EnvironmentID: "env-b", ServiceIDs: []string{"other"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.DetachEnvironment(ctx, foreign.ID, "env-b"); err != nil {
		t.Fatalf("detach with a link into another environment = %v", err)
	}
	if got, _ := svc.GetEnvGroup(ctx, foreign.ID); got.EnvironmentID != "" || len(got.ServiceLinks) != 1 {
		t.Fatalf("detached group = %+v, want workspace scope with its link", got)
	}
}
