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
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/envgroups"
	"github.com/bex-co/bex/lego/backend/internal/rollout"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// linkKV is the smallest OpenBao stand-in an environment group needs: one map
// per path, versioned for the group's compare-and-set content writes.
type linkKV struct {
	mu       sync.Mutex
	data     map[string]map[string]string
	versions map[string]uint64
}

func (k *linkKV) Get(_ context.Context, path string) (map[string]string, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.data[path], nil
}

func (k *linkKV) Put(_ context.Context, path string, data map[string]string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.data[path], k.versions[path] = data, k.versions[path]+1
	return nil
}

func (k *linkKV) Delete(_ context.Context, path string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	delete(k.data, path)
	return nil
}

func (k *linkKV) List(_ context.Context, prefix string) ([]string, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	var out []string
	for path := range k.data {
		if rest, ok := strings.CutPrefix(path, prefix); ok {
			out = append(out, rest)
		}
	}
	return out, nil
}

func (k *linkKV) GetVersioned(_ context.Context, path string) (core.SecretKVSnapshot, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	return core.SecretKVSnapshot{Data: k.data[path], Version: k.versions[path]}, nil
}

func (k *linkKV) PutCAS(_ context.Context, path string, data map[string]string, version uint64) (uint64, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.versions[path] != version {
		return 0, core.ErrConflict
	}
	k.data[path], k.versions[path] = data, version+1
	return version + 1, nil
}

// Render: "If you select Link only, your service uses the group's values on
// its next deploy" (render.com/docs/configure-environment-variables, read
// 2026-12-01). Against the real deploy store: "Link only" on a repo-backed
// service with Auto-Deploy off opens no deploy and leaves the running release
// alone, and the owner's next deploy carries the group; "Link, rebuild, and
// deploy" opens one rebuild whose release carries it (w4/m740).
func TestPGLinkOnlyWaitsForTheNextDeployAndARebuildLinkShipsIt(t *testing.T) {
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "link-mode-owner", Method: "session"})
	st := openPGStore(t)
	stamp := fmt.Sprintf("w4-m740-%d", time.Now().UnixNano())
	ten, err := st.CreateWorkspace(ctx, stamp, store.PlanHobby, "link-mode-owner")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), ten.ID) })

	repo := "https://example.com/acme/site.git"
	newApp := func(name string) (*appv1alpha1.App, string) {
		t.Helper()
		row, err := st.CreateApp(ctx, store.App{TenantID: ten.ID, Name: name, Repo: repo, Branch: "main", Port: 80, Replicas: 1, Tier: "free"})
		if err != nil {
			t.Fatal(err)
		}
		history, err := st.ListDeploys(ctx, row.ID, store.DeployFilter{})
		if err != nil || len(history) != 1 {
			t.Fatalf("CreateApp history = %+v (err %v), want its first deploy", history, err)
		}
		if _, err := st.TransitionDeploy(ctx, history[0].ID, store.DeployLive, store.RanImage{}, "", "", "", nil); err != nil {
			t.Fatal(err)
		}
		a := sampleApp(name, row.ID)
		a.Namespace = ten.ID
		a.Labels[core.LabelTenant] = ten.ID
		a.Labels[core.LabelServiceName] = name
		a.Spec.Image, a.Spec.Repo, a.Spec.Branch, a.Spec.AutoDeploy = "", repo, "main", false
		a.Generation = history[0].Generation
		a.Status.ReleaseGeneration = history[0].Generation
		return a, row.ID
	}
	waiting, waitingID := newApp("waiting")
	rebuilt, rebuiltID := newApp("rebuilt")
	cl := generationBumpingClient(waiting, rebuilt)
	base := &core.Base{Client: cl, Namespace: "default", Clock: time.Now, Workspace: coretest.Workspaces{ten.ID}}
	deploys := &Service{Base: base, Store: st}
	groups := &envgroups.Service{
		Base: base, Store: &linkKV{data: map[string]map[string]string{}, versions: map[string]uint64{}}, Groups: st,
		Rollout: &rollout.Tracker{Store: st},
		RebuildService: func(ctx context.Context, id string) (string, error) {
			d, err := deploys.Rebuild(ctx, id)
			return d.ID, err
		},
	}
	group, err := groups.CreateEnvGroup(ctx, envgroups.CreateEnvGroupRequest{
		Name: "shared", EnvVars: []envgroups.CreateEnvVarInput{{Key: "MESSAGE", Value: "from-the-group", ValueSet: true}},
	})
	if err != nil {
		t.Fatalf("create group: %v", err)
	}
	groupEnv := group.ID + "-env"
	deployCount := func(id string) int {
		t.Helper()
		rows, err := st.ListDeploys(ctx, id, store.DeployFilter{})
		if err != nil {
			t.Fatal(err)
		}
		return len(rows)
	}
	app := func(name string) *appv1alpha1.App {
		t.Helper()
		var a appv1alpha1.App
		if err := cl.Get(ctx, client.ObjectKey{Namespace: ten.ID, Name: name}, &a); err != nil {
			t.Fatalf("get app %s: %v", name, err)
		}
		return &a
	}

	before := app("waiting")
	if _, err := groups.LinkService(ctx, group.ID, waitingID, envgroups.DeployModeNoDeploy); err != nil {
		t.Fatalf("Link only: %v", err)
	}
	if n := deployCount(waitingID); n != 1 {
		t.Fatalf("Link only opened a deploy: %d rows, want the first deploy only", n)
	}
	linked := app("waiting")
	if linked.Spec.RestartedAt != before.Spec.RestartedAt || slices.Contains(linked.Spec.EnvFromSecrets, groupEnv) {
		t.Fatalf("Link only reached the running release: %+v", linked.Spec)
	}
	if _, err := deploys.Trigger(ctx, waitingID, TriggerParams{}); err != nil {
		t.Fatalf("the owner's next deploy: %v", err)
	}
	if n := deployCount(waitingID); n != 2 {
		t.Fatalf("deploy rows = %d, want the first deploy and the owner's", n)
	}
	if got := app("waiting"); !slices.Contains(got.Spec.EnvFromSecrets, groupEnv) || got.Annotations[appv1alpha1.AnnotationPendingGroupLinks] != "" {
		t.Fatalf("the next deploy did not carry the group: %+v %v", got.Spec, got.Annotations)
	}

	if _, err := groups.LinkService(ctx, group.ID, rebuiltID, envgroups.DeployModeBuildAndDeploy); err != nil {
		t.Fatalf("Link, rebuild, and deploy: %v", err)
	}
	rows, err := st.ListDeploys(ctx, rebuiltID, store.DeployFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Trigger != store.TriggerConfigChange {
		t.Fatalf("rows %+v, want the first deploy and one config_change rebuild", rows)
	}
	if got := app("rebuilt"); !slices.Contains(got.Spec.EnvFromSecrets, groupEnv) || got.Annotations[appv1alpha1.AnnotationPendingGroupLinks] != "" {
		t.Fatalf("the rebuild's release does not carry the group: %+v %v", got.Spec, got.Annotations)
	}
}
