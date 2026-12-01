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

package controller

import (
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	apiequality "k8s.io/apimachinery/pkg/api/equality"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestOlderFreeKeyValueTemplateIsUnchanged: a Free store created before
// w4/m726 has a volume, and the StatefulSet the operator writes for it now is
// the one it wrote from the catalog's free entry before w4/m726 (100m, 128Mi,
// a 1 GB floor, 50 connections), claim template included, so nothing rolls
// and no data moves.
func TestOlderFreeKeyValueTemplateIsUnchanged(t *testing.T) {
	before := tiers.ValkeyTier{ID: "free", CPU: "100m", Memory: "128Mi", StorageGB: 1, Instances: 1, ConnectionLimit: 50}
	for _, spec := range []appv1alpha1.KeyValueSpec{
		{Plan: "free", PersistenceMode: "journal-snapshot", MaxmemoryPolicy: "allkeys-lru"},
		{Plan: "free", PersistenceMode: "snapshot", MaxmemoryPolicy: "volatile-ttl"},
		{Plan: "free", PersistenceMode: appv1alpha1.KeyValuePersistenceOff},
		{Plan: "free"},
	} {
		kv := &appv1alpha1.KeyValue{ObjectMeta: metav1.ObjectMeta{Name: "red-older", Namespace: "tea-x"}, Spec: spec}
		build := func(plan tiers.ValkeyTier) *appsv1.StatefulSet {
			intent := keyValueIntentFor(kv, plan, 1, "", false, true)
			intent.authSecretName, intent.platformSecretName, intent.credentialRevision = "red-older-auth", "red-older-platform", "sha256:x"
			intent.persistenceSource = keyValuePersistenceMode(spec.PersistenceMode)
			sts := &appsv1.StatefulSet{}
			applyKeyValueStatefulSet(sts, kv, intent)
			return sts
		}
		if got, want := build(tiers.Valkey.ForStore("free", 1)), build(before); !apiequality.Semantic.DeepEqual(got.Spec, want.Spec) {
			t.Errorf("%+v: the StatefulSet of a Free store with a volume changed from the one written before w4/m726:\n got %+v\nwant %+v", spec, got.Spec, want.Spec)
		}
	}
}

// TestInMemoryKeyValueStorageIsReadyWithNoVolume: an in-memory store's
// storage is ready at once, with no allocation for bex-api to read as a
// volume, whatever an earlier pass recorded.
func TestInMemoryKeyValueStorageIsReadyWithNoVolume(t *testing.T) {
	kv := &appv1alpha1.KeyValue{Spec: appv1alpha1.KeyValueSpec{Plan: "free"}}
	kv.Status.StorageCapacityGB = 3
	state := inMemoryKeyValueStorage(kv)
	if !state.ready || state.reason != appv1alpha1.ReasonStorageInMemory {
		t.Fatalf("state = %+v, want ready, %s", state, appv1alpha1.ReasonStorageInMemory)
	}
	if kv.Status.AllocatedStorageGB != 0 || kv.Status.StorageCapacityGB != 0 {
		t.Fatalf("status = %+v, want no storage, which bex-api reads as in memory", kv.Status)
	}
}
