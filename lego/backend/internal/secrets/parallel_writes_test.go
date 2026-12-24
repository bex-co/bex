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

package secrets

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// The round trips the fixtures below take, in a synctest bubble's time. An App
// patch slower than a store write is what makes writers that got through the
// store meet again at the App.
const (
	storeRoundTrip   = 10 * time.Millisecond
	clusterRoundTrip = 20 * time.Millisecond
)

// sharedStore is a versioned store that writers on several goroutines share. A
// compare-and-set is judged when it lands, a round trip after it was sent, or
// always refused when busy is set.
type sharedStore struct {
	*versionedFakeSecretStore
	busy bool
	mu   sync.Mutex
}

func (s *sharedStore) GetVersioned(ctx context.Context, path string) (core.SecretKVSnapshot, error) {
	time.Sleep(storeRoundTrip)
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.versionedFakeSecretStore.GetVersioned(ctx, path)
}

func (s *sharedStore) PutCAS(ctx context.Context, path string, data map[string]string, expected uint64) (uint64, error) {
	time.Sleep(storeRoundTrip)
	if s.busy {
		return 0, core.ErrConflict
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.versionedFakeSecretStore.PutCAS(ctx, path, data, expected)
}

// slowCluster is a cluster whose every read and write takes a round trip.
func slowCluster(objs ...client.Object) client.Client {
	return interceptor.NewClient(fakeClient(objs...).(client.WithWatch), interceptor.Funcs{
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
			time.Sleep(clusterRoundTrip)
			return c.Get(ctx, key, obj, opts...)
		},
		Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
			time.Sleep(clusterRoundTrip)
			return c.Create(ctx, obj, opts...)
		},
		Update: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
			time.Sleep(clusterRoundTrip)
			return c.Update(ctx, obj, opts...)
		},
		Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
			time.Sleep(clusterRoundTrip)
			return c.Patch(ctx, obj, patch, opts...)
		},
	})
}

// sparseWrite is one of the writes that name their own variables or files and
// carry no revision, so no two of them on different names disagree.
type sparseWrite struct {
	path    func(service string) string
	secret  func(app string) string
	deletes bool // the write removes the name, which is stored before it
	do      func(ctx context.Context, svc *Service, name string) error
}

var sparseWrites = map[string]sparseWrite{
	"patch variables": {path: envPath, secret: envSecretName, do: func(ctx context.Context, svc *Service, name string) error {
		_, err := svc.PatchEnvironment(ctx, "web", EnvironmentPatch{SaveMode: SaveModeOnly, EnvVars: []EnvVarPatch{{Key: name, Value: "saved"}}})
		return err
	}},
	"patch files": {path: filesPath, secret: filesSecretName, do: func(ctx context.Context, svc *Service, name string) error {
		_, err := svc.PatchEnvironment(ctx, "web", EnvironmentPatch{SaveMode: SaveModeOnly, SecretFiles: []SecretFilePatch{{Name: name, Content: "saved"}}})
		return err
	}},
	"set a variable": {path: envPath, secret: envSecretName, do: func(ctx context.Context, svc *Service, name string) error {
		_, err := svc.SetEnvVar(ctx, "web", name, EnvVarWrite{Value: "saved"})
		return err
	}},
	"set a file": {path: filesPath, secret: filesSecretName, do: func(ctx context.Context, svc *Service, name string) error {
		_, err := svc.SetSecretFile(ctx, "web", name, "saved")
		return err
	}},
	"delete a variable": {path: envPath, secret: envSecretName, deletes: true, do: func(ctx context.Context, svc *Service, name string) error {
		return svc.DeleteEnvVar(ctx, "web", name)
	}},
	"delete a file": {path: filesPath, secret: filesSecretName, deletes: true, do: func(ctx context.Context, svc *Service, name string) error {
		return svc.DeleteSecretFile(ctx, "web", name)
	}},
}

// fixture is a service whose stored map holds KEPT, and the names w deletes.
func (w sparseWrite) fixture(names []string) (*Service, *sharedStore) {
	kv := newVersionedFakeSecretStore()
	stored := map[string]string{"KEPT": "kept"}
	if w.deletes {
		for _, name := range names {
			stored[name] = "stored"
		}
	}
	kv.m[w.path("web")], kv.versions[w.path("web")] = stored, 1
	shared := &sharedStore{versionedFakeSecretStore: kv}
	return &Service{Base: &core.Base{Client: slowCluster(sampleApp("web")), Namespace: "default", Clock: time.Now}, Store: shared}, shared
}

// w34-routine/593: an agent that set 6 variables with 6 calls at once lost one
// to "secret changed; refresh before saving". Each write tried again at once, 4
// times in all, and each round of tries has one winner; one that did get its
// change stored could then lose the App patch the same way. Every one of them
// is now saved and projected.
func TestWritesAtOnceOfDifferentNamesAreAllSaved(t *testing.T) {
	for title, w := range sparseWrites {
		t.Run(title, func(t *testing.T) {
			// A delete projects before it commits, so each of its tries is
			// several times as long.
			writers := 20
			if w.deletes {
				writers = 8
			}
			synctest.Test(t, func(t *testing.T) {
				names := make([]string, writers)
				for i := range names {
					names[i] = fmt.Sprintf("NAME_%02d", i)
				}
				svc, kv := w.fixture(names)
				errs := make([]error, writers)
				var wg sync.WaitGroup
				for i, name := range names {
					wg.Go(func() { errs[i] = w.do(t.Context(), svc, name) })
				}
				wg.Wait()
				if err := errors.Join(errs...); err != nil {
					t.Fatalf("a write was refused:\n%v", err)
				}
				want := map[string]string{"KEPT": "kept"}
				if !w.deletes {
					for _, name := range names {
						want[name] = "saved"
					}
				}
				if got := kv.m[w.path("web")]; !maps.Equal(got, want) {
					t.Errorf("stored %v, want %v", got, want)
				}
				if got := getSecret(t, svc.Client, w.secret("web")).Data; !equalSecretData(got, want) {
					t.Errorf("the service's Secret holds %v, want %v", got, want)
				}
			})
		})
	}
}

// A streak of changes to the service's Secret, each landing between a write's
// read and its update, no longer fails the write: its projection lands once the
// streak ends.
func TestAProjectionOutlastsAStreakOfConflicts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := sparseWrites["set a variable"]
		svc, _ := w.fixture(nil)
		if err := w.do(t.Context(), svc, "FIRST"); err != nil {
			t.Fatal(err)
		}
		streak := 8
		svc.Client = interceptor.NewClient(svc.Client.(client.WithWatch), interceptor.Funcs{
			Update: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
				if _, ok := obj.(*corev1.Secret); ok && streak > 0 {
					streak--
					return apierrors.NewConflict(corev1.Resource("secrets"), obj.GetName(), errors.New("changed"))
				}
				return c.Update(ctx, obj, opts...)
			},
		})
		if err := w.do(t.Context(), svc, "SECOND"); err != nil {
			t.Fatal(err)
		}
		want := map[string]string{"KEPT": "kept", "FIRST": "saved", "SECOND": "saved"}
		if got := getSecret(t, svc.Client, w.secret("web")).Data; streak != 0 || !equalSecretData(got, want) {
			t.Errorf("the service's Secret holds %v with %d conflicts left, want %v", got, streak, want)
		}
	})
}

// A store that never yields ends the write within its bound, and the refusal
// says what is true for a caller that sent no revision: nothing was saved, and
// the same request can be sent again.
func TestAWriteThatNeverWinsEndsAndSaysSo(t *testing.T) {
	for title, w := range sparseWrites {
		t.Run(title, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				svc, kv := w.fixture([]string{"NAME"})
				kv.busy = true
				before := maps.Clone(kv.m[w.path("web")])
				began := time.Now()
				err := w.do(t.Context(), svc, "NAME")
				const want = "conflict: this change was not saved because other changes to the service's environment were being saved at the same time; send the same request again"
				if !errors.Is(err, core.ErrConflict) || err.Error() != want {
					t.Errorf("err = %v, want %q", err, want)
				}
				if took := time.Since(began); took > core.ContentionBound+time.Second {
					t.Errorf("the write took %s, want at most its bound of %s and one try", took, core.ContentionBound)
				}
				if got := kv.m[w.path("web")]; !maps.Equal(got, before) {
					t.Errorf("stored %v, want %v", got, before)
				}
			})
		})
	}
}
