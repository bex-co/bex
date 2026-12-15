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

// generate_test.go covers generateValue on the env-var write verb (w8/m10/t001)
// and the blueprint seed-once seam (w1/m35): SeedEnvVars.

import (
	"context"
	"errors"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func TestSetEnvVarsGenerateValue(t *testing.T) {
	store := newFakeSecretStore()
	svc := newService(store, sampleApp("web"))
	ctx := context.Background()

	got, err := svc.SetEnvVars(ctx, "web", []EnvVarView{{Key: "SESSION_SECRET", Generate: true}})
	if err != nil {
		t.Fatalf("SetEnvVars generate: %v", err)
	}
	// A minted value comes back in the response (the caller must see what was
	// generated) and matches Render's shape: base64 256-bit (44 chars).
	if len(got) != 1 || len(got[0].Value) != 44 {
		t.Fatalf("generated value = %+v, want one 44-char base64 value", got)
	}
	if store.m[envPath("web")]["SESSION_SECRET"] != got[0].Value {
		t.Errorf("stored value != returned value")
	}
}

func TestSetEnvVarGenerateValueIsFresh(t *testing.T) {
	store := newFakeSecretStore()
	svc := newService(store, sampleApp("web"))
	ctx := context.Background()

	first, err := svc.SetEnvVar(ctx, "web", "TOKEN", EnvVarWrite{GenerateValue: true})
	if err != nil {
		t.Fatalf("first generated SetEnvVar: %v", err)
	}
	second, err := svc.SetEnvVar(ctx, "web", "TOKEN", EnvVarWrite{GenerateValue: true})
	if err != nil {
		t.Fatalf("second generated SetEnvVar: %v", err)
	}
	if len(first.Value) != 44 || len(second.Value) != 44 || first.Value == second.Value {
		t.Fatalf("generated values = %q, %q; want distinct 44-char values", first.Value, second.Value)
	}
}

func TestSetEnvVarValuePlusGenerateRejected(t *testing.T) {
	svc := newService(newFakeSecretStore(), sampleApp("web"))
	_, err := svc.SetEnvVar(context.Background(), "web", "TOKEN", EnvVarWrite{Value: "literal", GenerateValue: true})
	if !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("single value + generateValue => ErrBadRequest, got %v", err)
	}
}

func TestSetEnvVarsValuePlusGenerateRejected(t *testing.T) {
	svc := newService(newFakeSecretStore(), sampleApp("web"))
	_, err := svc.SetEnvVars(context.Background(), "web", []EnvVarView{{Key: "X", Value: "v", Generate: true}})
	if !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("value + generateValue => ErrBadRequest, got %v", err)
	}
}

func TestSeedEnvVarsSeedsOnce(t *testing.T) {
	store := newFakeSecretStore()
	svc := newService(store, sampleApp("web"))
	ctx := context.Background()

	// First seed: a sync:false literal + a generateValue key both land.
	if err := svc.SeedEnvVars(ctx, "web", map[string]string{"API_KEY": "seed-1"}, []string{"TOKEN"}); err != nil {
		t.Fatalf("SeedEnvVars: %v", err)
	}
	env := store.m[envPath("web")]
	if env["API_KEY"] != "seed-1" {
		t.Errorf("literal not seeded: %q", env["API_KEY"])
	}
	minted := env["TOKEN"]
	if len(minted) != 44 {
		t.Errorf("generated value = %q, want 44-char base64", minted)
	}

	// Simulate a dashboard edit through the normal env-vars API.
	if _, err := svc.SetEnvVar(ctx, "web", "API_KEY", EnvVarWrite{Value: "edited-live"}); err != nil {
		t.Fatalf("SetEnvVar: %v", err)
	}

	// Re-seed (a later blueprint sync): seed-once means the live edit survives and
	// the generated value is NOT re-minted.
	if err := svc.SeedEnvVars(ctx, "web", map[string]string{"API_KEY": "seed-2"}, []string{"TOKEN"}); err != nil {
		t.Fatalf("SeedEnvVars re-seed: %v", err)
	}
	env = store.m[envPath("web")]
	if env["API_KEY"] != "edited-live" {
		t.Errorf("re-seed overwrote a live edit: %q, want edited-live", env["API_KEY"])
	}
	if env["TOKEN"] != minted {
		t.Errorf("re-seed re-minted the generated value: %q -> %q", minted, env["TOKEN"])
	}
}

func TestSeedEnvVarsAllPresentIsNoOp(t *testing.T) {
	store := newFakeSecretStore()
	svc := newService(store, sampleApp("web"))
	ctx := context.Background()
	if err := svc.SeedEnvVars(ctx, "web", map[string]string{"K": "v"}, nil); err != nil {
		t.Fatalf("SeedEnvVars: %v", err)
	}
	firstRA := getApp(t, svc.Client, "web").Spec.RestartedAt
	// Re-seeding the same, already-present key must not roll the pod.
	if err := svc.SeedEnvVars(ctx, "web", map[string]string{"K": "v"}, nil); err != nil {
		t.Fatalf("SeedEnvVars re-seed: %v", err)
	}
	if got := getApp(t, svc.Client, "web").Spec.RestartedAt; got != firstRA {
		t.Errorf("no-op re-seed bumped RestartedAt: %q -> %q", firstRA, got)
	}
}

func TestSeedEnvVarsNoStore(t *testing.T) {
	svc := &Service{Base: newService(newFakeSecretStore(), sampleApp("web")).Base} // Store nil
	if err := svc.SeedEnvVars(context.Background(), "web", map[string]string{"K": "v"}, nil); !errors.Is(err, core.ErrSecretsUnavailable) {
		t.Errorf("SeedEnvVars no store => ErrSecretsUnavailable, got %v", err)
	}
}

// Blueprint generation checks names, including retained variables and
// unresolved references, without reading their values or projecting a copy.
func TestSeedEnvVarsSkipsServiceVariables(t *testing.T) {
	a := retainedApp("web")
	a.Labels[core.LabelTenant] = "tea-a"
	a.Spec.Env = append(a.Spec.Env, appv1alpha1.EnvVar{Name: "EMPTY"}, secretRef("REF", "missing", "value"))
	store := newVersionedFakeSecretStore()
	path := envPath("web")
	store.m[path] = map[string]string{"DASHBOARD": "edited"}
	svc := newService(store, a)
	sink := &recordingAuditSink{}
	svc.Authz, svc.Audit = &fakeChecker{allow: true}, sink
	ctx := auditCtx()
	svc.Client = interceptor.NewClient(svc.Client.(client.WithWatch), interceptor.Funcs{
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
			if _, ok := obj.(*corev1.Secret); ok && key.Name == "missing" {
				t.Fatal("generation dereferenced a Secret to check its name")
			}
			return c.Get(ctx, key, obj, opts...)
		},
	})
	keys := []string{"MESSAGE", "KEEPME", "EMPTY", "REF", "DASHBOARD"}
	seed := func(names []string) {
		t.Helper()
		if err := svc.SeedEnvVars(ctx, "web", nil, names); err != nil {
			t.Fatal(err)
		}
	}
	before := getApp(t, svc.Client, "web")
	seed(keys)
	if store.casCalls != 0 || store.puts != 0 || len(sink.events) != 0 || getApp(t, svc.Client, "web").ResourceVersion != before.ResourceVersion {
		t.Errorf("existing keys caused %d CAS attempts, %d writes, %d audit events", store.casCalls, store.puts, len(sink.events))
	}
	var projected corev1.SecretList
	if err := svc.Client.List(ctx, &projected); err != nil || len(projected.Items) != 0 {
		t.Errorf("unexpected projection: %d secrets, err=%v", len(projected.Items), err)
	}
	keys = append(keys, "ABSENT")
	seed(keys)
	minted := store.m[path]["ABSENT"]
	if len(minted) != 44 || len(store.m[path]) != 2 || store.m[path]["DASHBOARD"] != "edited" || store.casCalls != 1 || len(sink.events) == 0 {
		t.Fatal("expected one audited generation for the missing key only")
	}
	sink.events = nil
	version := getApp(t, svc.Client, "web").ResourceVersion
	seed(keys)
	if store.casCalls != 1 || store.m[path]["ABSENT"] != minted || len(sink.events) != 0 || getApp(t, svc.Client, "web").ResourceVersion != version {
		t.Fatal("repeat seed changed the service")
	}
}

func TestSeedEnvVarsPreservesConcurrentWrite(t *testing.T) {
	store := newVersionedFakeSecretStore()
	svc := newService(store, retainedApp("web"))
	path := envPath("web")
	store.afterGet = func() {
		store.m[path] = map[string]string{"TOKEN": "concurrent"}
		store.versions[path]++
	}
	if err := svc.SeedEnvVars(context.Background(), "web", nil, []string{"TOKEN", "MESSAGE"}); err != nil {
		t.Fatal(err)
	}
	if store.casCalls != 1 || store.puts != 0 || store.m[path]["TOKEN"] != "concurrent" {
		t.Fatalf("lost CAS race: %d attempts, %d writes", store.casCalls, store.puts)
	}
}
