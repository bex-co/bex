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
	"maps"
	"slices"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rollout"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// liveCtxStore refuses a call whose context has ended, as OpenBao's client does.
type liveCtxStore struct{ *versionedFakeSecretStore }

func (s liveCtxStore) GetVersioned(ctx context.Context, path string) (core.SecretKVSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return core.SecretKVSnapshot{}, err
	}
	return s.versionedFakeSecretStore.GetVersioned(ctx, path)
}

func (s liveCtxStore) PutCAS(ctx context.Context, path string, data map[string]string, expected uint64) (uint64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	return s.versionedFakeSecretStore.PutCAS(ctx, path, data, expected)
}

// liveCtxDeploys refuses a cancel whose context has ended, as Postgres does.
type liveCtxDeploys struct{ *deferringDeploys }

func (d liveCtxDeploys) CancelDeferredDeploy(ctx context.Context, id, reason string, by store.DeployCanceler) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	return d.deferringDeploys.CancelDeferredDeploy(ctx, id, reason, by)
}

// cutOffFixture is a service whose stored environment is projected, and whose
// App patch ends the request: ctx is canceled during it, after the patch
// landed when lands is set. Every dependency refuses an ended context.
func cutOffFixture(t *testing.T, app *appv1alpha1.App, lands bool) (context.Context, *Service, *versionedFakeSecretStore) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	kv := newVersionedFakeSecretStore()
	kv.m[envPath("web")] = map[string]string{"TOKEN": "before"}
	kv.versions[envPath("web")] = 1
	app.Spec.EnvFromSecret = "web-env"
	cl := interceptor.NewClient(fakeClient(app, &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "web-env", Namespace: "default", Annotations: map[string]string{envProjectionRevisionAnnotation: encodeEnvRevision(1)}},
		Data:       map[string][]byte{"TOKEN": []byte("before")},
	}).(client.WithWatch), interceptor.Funcs{
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			return c.Get(ctx, key, obj, opts...)
		},
		Update: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			return c.Update(ctx, obj, opts...)
		},
		Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
			if lands {
				if err := c.Patch(ctx, obj, patch, opts...); err != nil {
					return err
				}
			}
			cancel()
			return ctx.Err()
		},
	})
	return ctx, &Service{Base: &core.Base{Client: cl, Namespace: "default", Clock: fixedNow}, Store: liveCtxStore{kv}}, kv
}

// w34-routine/416: a save whose request ended before its App patch landed
// undid nothing, because the undo ran on the request's ended context: the
// store and the Secret kept a value the caller was told had failed. One that
// ended during its store write undid nothing either, because OpenBao commits a
// write it has received and the save never learned that it had.
func TestASaveCutOffByItsRequestIsUndone(t *testing.T) {
	listed := encodeEnvRevision(1)
	for name, tc := range map[string]struct {
		save func(context.Context, *Service) error
		code string
	}{
		"revision-checked patch": {code: "ENVIRONMENT_UPDATE_RESTORED", save: func(ctx context.Context, svc *Service) error {
			_, err := svc.PatchEnvironment(ctx, "web", EnvironmentPatch{SaveMode: SaveModeOnly, ExpectedEnvRevision: &listed,
				EnvVars: []EnvVarPatch{{Key: "TOKEN", Value: "after"}}})
			return err
		}},
		"sparse patch": {save: func(ctx context.Context, svc *Service) error {
			_, err := svc.PatchEnvironment(ctx, "web", EnvironmentPatch{SaveMode: SaveModeOnly,
				EnvVars: []EnvVarPatch{{Key: "TOKEN", Value: "after"}}})
			return err
		}},
		"single variable": {save: func(ctx context.Context, svc *Service) error {
			_, err := svc.SetEnvVar(ctx, "web", "TOKEN", EnvVarWrite{Value: "after"})
			return err
		}},
	} {
		for _, during := range []string{"App patch", "store write"} {
			t.Run(name+" during its "+during, func(t *testing.T) {
				ctx, svc, _ := cutOffFixture(t, sampleApp("web"), false)
				want := map[string]string{"TOKEN": "before"}
				if during == "store write" {
					bao, raft := newRaftKV(t)
					if _, err := bao.PutCAS(ctx, envPath("web"), want, 0); err != nil {
						t.Fatal(err)
					}
					svc.Store = bao
					ctx, raft.onWrite = context.WithCancel(ctx)
				}
				err := tc.save(ctx, svc)
				var coded *core.CodedError
				switch {
				case tc.code != "":
					if !errors.As(err, &coded) || coded.Code != tc.code {
						t.Errorf("err = %v, want %s", err, tc.code)
					}
				case during == "App patch":
					if !errors.Is(err, context.Canceled) {
						t.Errorf("err = %v, want the request's own end", err)
					}
				case err == nil:
					t.Error("a save whose request ended must fail")
				}
				if got, err := svc.Store.Get(t.Context(), envPath("web")); err != nil || !maps.Equal(got, want) {
					t.Errorf("store = %v (%v), want %v", got, err, want)
				}
				if got := string(getSecret(t, svc.Client, "web-env").Data["TOKEN"]); got != "before" {
					t.Errorf("the Secret mounts TOKEN=%q, want the restored value", got)
				}
			})
		}
	}
}

// A sparse patch whose secret-file write is refused because the request ended
// puts its environment write back too.
func TestASaveCutOffBeforeItsFilesWriteIsUndone(t *testing.T) {
	ctx, svc, kv := cutOffFixture(t, sampleApp("web"), false)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	kv.afterCAS = func(string, uint64) { cancel() }
	if _, err := svc.PatchEnvironment(ctx, "web", EnvironmentPatch{SaveMode: SaveModeOnly,
		EnvVars:     []EnvVarPatch{{Key: "TOKEN", Value: "after"}},
		SecretFiles: []SecretFilePatch{{Name: "a.txt", Content: "a"}},
	}); err == nil {
		t.Fatal("a save whose request ended must fail")
	}
	if got := kv.m[envPath("web")]["TOKEN"]; got != "before" {
		t.Fatalf("store holds TOKEN=%q, want the environment write undone", got)
	}
}

// A request that has already ended writes nothing.
func TestAnEndedRequestStartsNoStoreWrite(t *testing.T) {
	bao, _ := newRaftKV(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := bao.PutCAS(ctx, envPath("web"), map[string]string{"TOKEN": "after"}, 0); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want the request's own end", err)
	}
	if stored, err := bao.Get(t.Context(), envPath("web")); err != nil || len(stored) != 0 {
		t.Fatalf("store = %v (%v), want nothing written", stored, err)
	}
}

// A deploying save that waits behind a deploy in flight closes its waiting
// deploy when its request ends, or that deploy would run later for a save that
// was undone.
func TestASaveCutOffByItsRequestCancelsItsWaitingDeploy(t *testing.T) {
	app := managedApp("web")
	app.Spec.Repo = "https://github.com/bex-co/example"
	ctx, svc, kv := cutOffFixture(t, app, false)
	deploys := &deferringDeploys{inFlight: true, liveDeploys: &liveDeploys{recordingDeploys: &recordingDeploys{}, live: []store.Deploy{
		{ID: "dep-live", Status: store.DeployLive, ResolvedImage: "registry.example/web@sha256:4d8c"},
	}}}
	svc.Rollout = &rollout.Tracker{Store: liveCtxDeploys{deploys}}
	if _, err := svc.PatchEnvironment(ctx, "web", EnvironmentPatch{SaveMode: SaveModeDeploy,
		EnvVars: []EnvVarPatch{{Key: "TOKEN", Value: "after"}}}); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want the request's own end", err)
	}
	if len(deploys.waiting) != 1 || !slices.Equal(deploys.canceled, []string{"dep-waiting"}) {
		t.Fatalf("waiting %v, canceled %v; want the one waiting deploy closed", deploys.waiting, deploys.canceled)
	}
	if got := kv.m[envPath("web")]["TOKEN"]; got != "before" {
		t.Fatalf("store holds TOKEN=%q, want the save undone", got)
	}
}

// A request can end after the API server took its App patch. A variable that
// patch moved out of spec.Env is then in the store alone, so undoing the store
// write would lose it: the save stands, and the answer is the request's end.
func TestASaveCutOffAfterItsAppPatchLandedKeepsTheMovedVariable(t *testing.T) {
	for _, lands := range []bool{true, false} {
		app := sampleApp("web")
		app.Spec.Env = []appv1alpha1.EnvVar{{Name: "DECLARED", Value: "literal"}}
		ctx, svc, kv := cutOffFixture(t, app, lands)
		_, err := svc.PatchEnvironment(ctx, "web", EnvironmentPatch{SaveMode: SaveModeOnly,
			EnvVars: []EnvVarPatch{{Key: "DECLARED", Value: "edited"}}})
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("lands=%v: err = %v, want the request's own end", lands, err)
		}
		stored, inStore := kv.m[envPath("web")]["DECLARED"]
		inSpec := len(getApp(t, svc.Client, "web").Spec.Env) == 1
		if inStore != lands || inSpec == lands || lands && stored != "edited" {
			t.Errorf("lands=%v: store holds DECLARED=%q (%v), spec.Env holds it: %v; want it in exactly one", lands, stored, inStore, inSpec)
		}
	}
}
