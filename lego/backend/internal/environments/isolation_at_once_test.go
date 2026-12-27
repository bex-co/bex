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

package environments

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	networkingv1 "k8s.io/api/networking/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/envtest"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// policyCluster is a Kubernetes API for a workspace's network policies: a real
// API server when KUBEBUILDER_ASSETS names envtest's binaries (the operator
// gate keeps them in ~/.cache/bex-envtest), else the fake client, which refuses
// a stale write as a real one does.
func policyCluster(t *testing.T) client.WithWatch {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("KUBEBUILDER_ASSETS") == "" {
		return fake.NewClientBuilder().WithScheme(scheme).Build()
	}
	server := &envtest.Environment{}
	t.Cleanup(func() {
		if err := server.Stop(); err != nil {
			t.Error(err)
		}
	})
	cfg, err := server.Start()
	if err != nil {
		t.Fatal(err)
	}
	cl, err := client.NewWithWatch(cfg, client.Options{Scheme: scheme})
	if err != nil {
		t.Fatal(err)
	}
	return cl
}

// isolatingReplica is one bex-api replica: its own locks and queues, on a
// database and a cluster it shares.
func isolatingReplica(pg *store.PGStore, cl client.Client) *Service {
	own := store.NewPGStore(pg.Pool)
	policies := store.NewNamespaceReconciler(cl, own)
	return &Service{
		Base: &core.Base{
			Authz: allowChecker{}, Client: cl, Namespace: "default",
			EnsureNamespaces: policies.EnsureWorkspace, EnforceIsolation: policies.EnsureEnvironmentIsolation,
		},
		Store: own,
	}
}

// enforcedIsolation is the environments a workspace's ordinary private network
// leaves out, and the names of the policies that are isolated environments'
// boundaries.
func enforcedIsolation(t *testing.T, cl client.Client, workspaceID string) (leftOut, boundaries []string) {
	t.Helper()
	var policies networkingv1.NetworkPolicyList
	if err := cl.List(context.Background(), &policies, client.InNamespace(store.WorkspaceNamespace(workspaceID))); err != nil {
		t.Error(err)
	}
	for _, np := range policies.Items {
		if np.Labels[appv1alpha1.LabelIsolatedEnvironment] != "" {
			boundaries = append(boundaries, np.Name)
		}
		if np.Name != "allow-same-namespace" {
			continue
		}
		for _, clause := range np.Spec.PodSelector.MatchExpressions {
			if clause.Key == core.LabelEnvironment {
				leftOut = clause.Values
			}
		}
	}
	return leftOut, boundaries
}

func assertIsolates(t *testing.T, cl client.Client, workspaceID string, want []string) {
	t.Helper()
	leftOut, boundaries := enforcedIsolation(t, cl, workspaceID)
	slices.Sort(boundaries)
	want = slices.Sorted(slices.Values(want))
	var wantBoundaries []string
	for _, env := range want {
		wantBoundaries = append(wantBoundaries, "allow-postgres-replication-"+env, "isolate-"+env)
	}
	slices.Sort(wantBoundaries)
	if !slices.Equal(leftOut, want) || !slices.Equal(boundaries, wantBoundaries) {
		t.Errorf("the private network leaves out %v and the boundaries are %v, want %v left out and %v", leftOut, boundaries, want, wantBoundaries)
	}
}

// w34-routine/633: network isolation turned on, then off, for several
// environments of a workspace at once, on two replicas. Every call succeeds,
// and what it asked for holds when it returns.
func TestEnvironmentsIsolatedAtOnceAreAllEnforcedPG(t *testing.T) {
	cl := policyCluster(t)
	for _, n := range []int{2, 6} {
		t.Run(fmt.Sprintf("%d environments", n), func(t *testing.T) {
			pg, workspaceID, stamp := resourcesWorkspace(t)
			replicas := []*Service{isolatingReplica(pg, cl), isolatingReplica(pg, cl)}
			if err := replicas[0].EnsureNamespaces(t.Context(), workspaceID); err != nil {
				t.Fatal(err)
			}
			envs := make([]string, n)
			for i := range envs {
				project, err := pg.CreateProject(t.Context(), workspaceID, fmt.Sprintf("stack-%d-%s", i, stamp))
				if err != nil {
					t.Fatal(err)
				}
				env, err := pg.CreateEnvironment(t.Context(), project.ID, workspaceID, "production")
				if err != nil {
					t.Fatal(err)
				}
				envs[i] = env.ID
			}
			for round := range 4 {
				on := round%2 == 0
				var calls sync.WaitGroup
				start := make(chan struct{})
				for i, env := range envs {
					calls.Go(func() {
						<-start
						v, err := replicas[i%2].Update(ctxAs("user-a"), ids.EnvironmentPublicID(env), EnvironmentPatch{NetworkIsolationEnabled: &on})
						if err != nil || v.NetworkIsolationEnabled != on {
							t.Errorf("isolation %v of one of %d = %v, %v", on, n, v.NetworkIsolationEnabled, err)
							return
						}
						if leftOut, _ := enforcedIsolation(t, cl, workspaceID); slices.Contains(leftOut, env) != on {
							t.Errorf("the call that turned isolation %v for %s returned while the policies left out %v", on, env, leftOut)
						}
					})
				}
				close(start)
				calls.Wait()
				if on {
					assertIsolates(t, cl, workspaceID, envs)
				} else {
					assertIsolates(t, cl, workspaceID, nil)
				}
			}
		})
	}
}

// Creating and deleting isolated environments changes the same policies as a
// toggle does.
func TestIsolatedEnvironmentsCreatedAndDeletedAtOnceAreAllEnforcedPG(t *testing.T) {
	pg, workspaceID, stamp := resourcesWorkspace(t)
	cl := policyCluster(t)
	replicas := []*Service{isolatingReplica(pg, cl), isolatingReplica(pg, cl)}
	if err := replicas[0].EnsureNamespaces(t.Context(), workspaceID); err != nil {
		t.Fatal(err)
	}
	project, err := pg.CreateProject(t.Context(), workspaceID, "stack-"+stamp)
	if err != nil {
		t.Fatal(err)
	}
	create := func(svc *Service, name string) string {
		v, err := svc.CreateWithACL(ctxAs("user-a"), CreateEnvironmentRequest{ProjectID: project.ID, Name: name, NetworkIsolationEnabled: true})
		if err != nil {
			t.Errorf("create %s: %v", name, err)
		}
		return ids.EnvironmentStorageID(v.ID)
	}
	kept, lifted, deleted := create(replicas[0], "kept"), create(replicas[0], "lifted"), create(replicas[0], "deleted")
	assertIsolates(t, cl, workspaceID, []string{kept, lifted, deleted})

	off := false
	var created [2]string
	var calls sync.WaitGroup
	for i, svc := range replicas {
		calls.Go(func() { created[i] = create(svc, fmt.Sprintf("created-%d", i)) })
	}
	calls.Go(func() {
		if _, err := replicas[0].Update(ctxAs("user-a"), ids.EnvironmentPublicID(lifted), EnvironmentPatch{NetworkIsolationEnabled: &off}); err != nil {
			t.Errorf("turning isolation off: %v", err)
		}
	})
	calls.Go(func() {
		if err := replicas[1].Delete(ctxAs("user-a"), ids.EnvironmentPublicID(deleted)); err != nil {
			t.Errorf("delete: %v", err)
		}
	})
	calls.Wait()
	assertIsolates(t, cl, workspaceID, []string{kept, created[0], created[1]})
}

// refusedIsolationStore is a replica's database that says when another replica
// holds a workspace's isolation lock.
type refusedIsolationStore struct {
	*store.PGStore
	refused func()
}

func (s refusedIsolationStore) WithIsolationLock(ctx context.Context, workspaceID string, fn func(context.Context) error) error {
	err := s.PGStore.WithIsolationLock(ctx, workspaceID, fn)
	if errors.Is(err, store.ErrIsolationLocked) {
		s.refused()
	}
	return err
}

// One replica is about to write that an environment is no longer isolated when
// another isolates it again. The policies already isolate it, so without a turn
// the second call would find nothing to write, and the first would then open
// the environment.
func TestIsolationIsAppliedInTurnAcrossReplicasPG(t *testing.T) {
	pg, workspaceID, stamp := resourcesWorkspace(t)
	cl := policyCluster(t)
	project, err := pg.CreateProject(t.Context(), workspaceID, "stack-"+stamp)
	if err != nil {
		t.Fatal(err)
	}
	applying, overtaken := make(chan struct{}), make(chan struct{})
	overtake := sync.OnceFunc(func() { close(overtaken) })
	slow := func() {}
	first := isolatingReplica(pg, interceptor.NewClient(cl, interceptor.Funcs{
		Update: func(ctx context.Context, cl client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
			slow()
			return cl.Update(ctx, obj, opts...)
		},
	}))
	second := isolatingReplica(pg, cl)
	second.EnforceIsolation = store.NewNamespaceReconciler(cl, refusedIsolationStore{store.NewPGStore(pg.Pool), overtake}).EnsureEnvironmentIsolation
	if err := first.EnsureNamespaces(t.Context(), workspaceID); err != nil {
		t.Fatal(err)
	}
	env, err := first.CreateWithACL(ctxAs("user-a"), CreateEnvironmentRequest{ProjectID: project.ID, Name: "production", NetworkIsolationEnabled: true})
	if err != nil {
		t.Fatal(err)
	}
	slow = sync.OnceFunc(func() {
		close(applying)
		within(t, "the other call's wait or end", overtaken)
	})

	off, on := false, true
	var errs [2]error
	var calls sync.WaitGroup
	calls.Go(func() {
		_, errs[0] = first.Update(ctxAs("user-a"), env.ID, EnvironmentPatch{NetworkIsolationEnabled: &off})
	})
	calls.Go(func() {
		defer overtake()
		within(t, "the first call's write", applying)
		_, errs[1] = second.Update(ctxAs("user-a"), env.ID, EnvironmentPatch{NetworkIsolationEnabled: &on})
	})
	calls.Wait()
	if err := errors.Join(errs[:]...); err != nil {
		t.Fatal(err)
	}
	assertIsolates(t, cl, workspaceID, []string{ids.EnvironmentStorageID(env.ID)})
}

// A call that saved an environment's isolation and could not write the policies
// says so, and the same call again writes them.
func TestTheSameCallEnforcesIsolationThatWasOnlySavedPG(t *testing.T) {
	cluster := policyCluster(t)
	pg, workspaceID, stamp := resourcesWorkspace(t)
	project, err := pg.CreateProject(t.Context(), workspaceID, "stack-"+stamp)
	if err != nil {
		t.Fatal(err)
	}
	env, err := pg.CreateEnvironment(t.Context(), project.ID, workspaceID, "production")
	if err != nil {
		t.Fatal(err)
	}
	var down atomic.Bool
	svc := isolatingReplica(pg, interceptor.NewClient(cluster, interceptor.Funcs{
		Update: func(ctx context.Context, cl client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
			if down.Load() {
				return errors.New("api server unavailable")
			}
			return cl.Update(ctx, obj, opts...)
		},
	}))
	if err := svc.EnsureNamespaces(t.Context(), workspaceID); err != nil {
		t.Fatal(err)
	}
	for _, on := range []bool{true, false} {
		call := func() error {
			_, err := svc.Update(ctxAs("user-a"), ids.EnvironmentPublicID(env.ID), EnvironmentPatch{NetworkIsolationEnabled: &on})
			return err
		}
		down.Store(true)
		if err := call(); err == nil {
			t.Fatalf("isolation %v with no policy written answered success", on)
		}
		if row, err := pg.GetEnvironment(t.Context(), env.ID); err != nil || row.NetworkIsolationEnabled != on {
			t.Fatalf("the refused call saved isolation %v, %v, want %v", row.NetworkIsolationEnabled, err, on)
		}
		down.Store(false)
		if err := call(); err != nil {
			t.Fatalf("the same call again: %v", err)
		}
		var want []string
		if on {
			want = []string{env.ID}
		}
		assertIsolates(t, cluster, workspaceID, want)
	}
}
