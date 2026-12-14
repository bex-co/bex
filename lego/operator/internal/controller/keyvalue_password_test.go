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
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestKeyValueMintsLettersAndDigitsAndKeepsASeededPassword is w22/m985. Every
// store created now gets a tenant and a platform password of 32 letters and
// digits, which Render's TypeScript SDK can parse out of a connection URL
// (its password class has no `-`). A store whose legacy connection Secret
// already holds a password keeps that one as given, `-` included: a password
// is chosen once and never changes (w2/m61).
func TestKeyValueMintsLettersAndDigitsAndKeepsASeededPassword(t *testing.T) {
	scheme := keyValueBackupTestScheme(t)
	ctx := context.Background()
	alphanumeric := regexp.MustCompile(`^[A-Za-z0-9]{32}$`)

	const stores = 25
	const seeded, seed = "red-seeded", "legacy-pass_word-0123456789abcde"
	objects := make([]client.Object, 0, stores+2)
	names := make([]string, 0, stores)
	for i := range stores {
		names = append(names, fmt.Sprintf("red-mint%02d", i))
	}
	for _, name := range append(names, seeded) {
		objects = append(objects, &appv1alpha1.KeyValue{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default", UID: types.UID("uid-" + name)},
			Spec:       appv1alpha1.KeyValueSpec{Plan: "free"},
		})
	}
	objects = append(objects, &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: seeded, Namespace: "default"},
		Data:       map[string][]byte{kvPasswordKey: []byte(seed)},
	})
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(objects...).
		WithStatusSubresource(&appv1alpha1.KeyValue{}).Build()
	r := &KeyValueReconciler{Client: cl, Scheme: scheme}

	password := func(name string) string {
		t.Helper()
		var s corev1.Secret
		if err := cl.Get(ctx, types.NamespacedName{Name: name, Namespace: "default"}, &s); err != nil {
			t.Fatalf("get Secret %s: %v", name, err)
		}
		return string(s.Data[kvPasswordKey])
	}
	for _, name := range append(names, seeded) {
		if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: types.NamespacedName{Name: name, Namespace: "default"}}); err != nil {
			t.Fatalf("reconcile %s: %v", name, err)
		}
	}

	for _, name := range names {
		tenant, platform := password(name+"-auth"), password(name+"-platform")
		if !alphanumeric.MatchString(tenant) {
			t.Fatalf("store %s minted tenant password %q, want 32 letters and digits", name, tenant)
		}
		if !alphanumeric.MatchString(platform) {
			t.Fatalf("store %s minted platform password %q, want 32 letters and digits", name, platform)
		}
		if got := password(name); got != tenant {
			t.Fatalf("store %s connection Secret password %q, want the auth Secret's %q", name, got, tenant)
		}
	}

	if got := password(seeded + "-auth"); got != seed {
		t.Fatalf("seeded store's auth password = %q, want the legacy %q kept as given", got, seed)
	}
	var connection corev1.Secret
	if err := cl.Get(ctx, types.NamespacedName{Name: seeded, Namespace: "default"}, &connection); err != nil {
		t.Fatal(err)
	}
	if uri := string(connection.Data["uri"]); !strings.Contains(uri, ":"+seed+"@") {
		t.Fatalf("seeded store's internal URI %q does not carry its kept password", uri)
	}
}
