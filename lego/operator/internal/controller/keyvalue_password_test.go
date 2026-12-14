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
	"cmp"
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/bex-co/bex/lego/types/credpw"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestKeyValueMintsLettersAndDigitsAndKeepsASeededPassword is w22/m985. Every
// store created now gets a tenant and a platform password of 32 letters and
// digits, which Render's TypeScript SDK can parse out of a connection URL
// (its password class has no `-`). A store whose legacy connection Secret
// already holds a password keeps that one as given, `-` included: a password
// is chosen once and never changes (w2/m61), unless no client can hold it
// (w22/m1092, TestKeyValueReplacesAPasswordNoClientCanHold).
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

// legacyKeyValuePassword is 32 base64url characters with a `-`, as the stores
// minted before w22/078 hold; Render's TypeScript SDK cannot parse it.
const legacyKeyValuePassword = "legacy-pass_word-0123456789abcde"

// TestKeyValueReplacesAPasswordNoClientCanHold is w22/m1092. A store whose
// password is not Render's 32 letters and digits gets a new one, but only
// while no client can hold the old one: private (no external route), cut over
// to the auth proxy with internal authentication off (the proxy accepts any
// password a client sends), and keeping its data across the restart. Each
// other store keeps its password, as every store did before.
func TestKeyValueReplacesAPasswordNoClientCanHold(t *testing.T) {
	const shaped = "Shaped0123456789abcdefghijKLMNOP"
	cutOver := appv1alpha1.KeyValueStatus{InternalAuthOptional: true}
	cases := []struct {
		name               string
		spec               appv1alpha1.KeyValueSpec
		status             appv1alpha1.KeyValueStatus
		auth, connection   string // "" for no Secret
		direct             bool   // its stable Service still selects Valkey, not the auth proxy
		replaced           bool
		credentialRevision bool // the store reads Ready on the new revision (no pod to wait for)
	}{
		{name: "red-unheld", spec: appv1alpha1.KeyValueSpec{Plan: "starter"}, status: cutOver,
			auth: legacyKeyValuePassword, connection: legacyKeyValuePassword, replaced: true},
		{name: "red-snapshot", spec: appv1alpha1.KeyValueSpec{Plan: "starter", PersistenceMode: "snapshot"}, status: cutOver,
			auth: legacyKeyValuePassword, connection: legacyKeyValuePassword, replaced: true},
		// The legacy connection Secret seeds a missing authority; its password
		// is replaced too, not brought back.
		{name: "red-seed-only", spec: appv1alpha1.KeyValueSpec{Plan: "starter"}, status: cutOver,
			connection: legacyKeyValuePassword, replaced: true},
		// No process runs, so nothing in memory is lost.
		{name: "red-suspended-off", spec: appv1alpha1.KeyValueSpec{Plan: "starter", PersistenceMode: "off", Suspended: true}, status: cutOver,
			auth: legacyKeyValuePassword, connection: legacyKeyValuePassword, replaced: true, credentialRevision: true},
		{name: "red-public", spec: appv1alpha1.KeyValueSpec{Plan: "starter", Public: true}, status: cutOver,
			auth: legacyKeyValuePassword, connection: legacyKeyValuePassword},
		// The pass that sees internal authentication enabled, before the
		// route clears status.internalAuthOptional.
		{name: "red-internal-auth", spec: appv1alpha1.KeyValueSpec{Plan: "starter", InternalAuth: true}, status: cutOver,
			auth: legacyKeyValuePassword, connection: legacyKeyValuePassword},
		{name: "red-not-cut-over", spec: appv1alpha1.KeyValueSpec{Plan: "starter"}, direct: true,
			auth: legacyKeyValuePassword, connection: legacyKeyValuePassword},
		{name: "red-persistence-off", spec: appv1alpha1.KeyValueSpec{Plan: "starter", PersistenceMode: "off"}, status: cutOver,
			auth: legacyKeyValuePassword, connection: legacyKeyValuePassword},
		// An in-memory Free store runs without persistence whatever its spec
		// says (w4/m726).
		{name: "red-in-memory", spec: appv1alpha1.KeyValueSpec{Plan: "free", PersistenceMode: "journal-snapshot"}, status: cutOver,
			auth: legacyKeyValuePassword, connection: legacyKeyValuePassword},
		{name: "red-shaped", spec: appv1alpha1.KeyValueSpec{Plan: "starter"}, status: cutOver,
			auth: shaped, connection: shaped},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			kv := &appv1alpha1.KeyValue{
				ObjectMeta: metav1.ObjectMeta{Name: tc.name, Namespace: "default", UID: types.UID("uid-" + tc.name)},
				Spec:       tc.spec,
				Status:     tc.status,
			}
			objects := []client.Object{kv}
			for name, password := range map[string]string{tc.name + "-auth": tc.auth, tc.name: tc.connection} {
				if password != "" {
					objects = append(objects, &corev1.Secret{
						ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
						Data:       map[string][]byte{kvPasswordKey: []byte(password)},
						Immutable:  new(true),
					})
				}
			}
			if tc.direct {
				objects = append(objects, &corev1.Service{
					ObjectMeta: metav1.ObjectMeta{Name: tc.name, Namespace: "default"},
					Spec:       corev1.ServiceSpec{Selector: map[string]string{labelKeyValue: tc.name}},
				})
			}
			cl := fake.NewClientBuilder().WithScheme(keyValueBackupTestScheme(t)).WithObjects(objects...).
				WithStatusSubresource(&appv1alpha1.KeyValue{}).Build()
			r := &KeyValueReconciler{Client: cl, Scheme: cl.Scheme(), KvDomain: "kv.example.test", ClusterIssuer: "letsencrypt-prod",
				InternalProxyImage: "bex@sha256:fixture"}
			nn := types.NamespacedName{Name: tc.name, Namespace: "default"}
			for range 4 {
				if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn}); err != nil {
					t.Fatalf("reconcile: %v", err)
				}
			}

			auth := keyValueSecretPassword(t, cl, tc.name+"-auth")
			kept := cmp.Or(tc.auth, tc.connection)
			switch {
			case tc.replaced && (auth == kept || !credpw.Shaped([]byte(auth))):
				t.Fatalf("password %q, want a new one of 32 letters and digits", auth)
			case !tc.replaced && auth != kept:
				t.Fatalf("password %q, want %q kept", auth, kept)
			}
			assertKeyValueConnectionCarries(t, cl, nn, auth)
			revision := appv1alpha1.KeyValueCredentialRevision([]byte(auth))
			var sts appsv1.StatefulSet
			if err := cl.Get(ctx, nn, &sts); err != nil {
				t.Fatal(err)
			}
			var proxy appsv1.Deployment
			if err := cl.Get(ctx, types.NamespacedName{Name: keyValueInternalProxyName(kv), Namespace: "default"}, &proxy); err != nil {
				t.Fatal(err)
			}
			// Both templates carry the authority's revision, so a new
			// password rolls the server and its auth proxy.
			for kind, annotations := range map[string]map[string]string{
				"StatefulSet": sts.Spec.Template.Annotations, "proxy": proxy.Spec.Template.Annotations,
			} {
				if annotations[credentialRevisionAnnotation] != revision {
					t.Fatalf("%s template revision %q, want the authority's %q", kind, annotations[credentialRevisionAnnotation], revision)
				}
			}
			if tc.credentialRevision {
				if err := cl.Get(ctx, nn, kv); err != nil {
					t.Fatal(err)
				}
				if kv.Status.CredentialRevision != revision || kv.Status.Phase != appv1alpha1.KVPhaseReady {
					t.Fatalf("status: revision %q, phase %s; want Ready on %q", kv.Status.CredentialRevision, kv.Status.Phase, revision)
				}
			}
		})
	}
}

// keyValueSecretPassword reads the password a Key Value Secret holds.
func keyValueSecretPassword(t *testing.T, cl client.Client, name string) string {
	t.Helper()
	var s corev1.Secret
	if err := cl.Get(context.Background(), types.NamespacedName{Name: name, Namespace: "default"}, &s); err != nil {
		t.Fatalf("get Secret %s: %v", name, err)
	}
	return string(s.Data[kvPasswordKey])
}

// assertKeyValueConnectionCarries checks that the store's connection Secret
// serves password: its own field, and every credentialed URL in it.
func assertKeyValueConnectionCarries(t *testing.T, cl client.Client, nn types.NamespacedName, password string) {
	t.Helper()
	var connection corev1.Secret
	if err := cl.Get(context.Background(), nn, &connection); err != nil {
		t.Fatal(err)
	}
	if got := string(connection.Data[kvPasswordKey]); got != password {
		t.Fatalf("connection Secret password %q, want the authority's %q", got, password)
	}
	for _, field := range []string{"uri", "externalUri"} {
		url := string(connection.Data[field])
		if _, credentials, ok := strings.Cut(url, "://"); ok && strings.Contains(credentials, "@") && !strings.Contains(url, ":"+password+"@") {
			t.Fatalf("connection Secret %s %q does not carry the authority's password", field, url)
		}
	}
}
