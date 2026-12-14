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
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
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

			// The authority is the Secret the status names, and only a
			// replacement moves it off <id>-auth (w22/m1113).
			if err := cl.Get(ctx, nn, kv); err != nil {
				t.Fatal(err)
			}
			authority := kv.Status.CredentialSecretName
			switch {
			case tc.replaced && !strings.HasPrefix(authority, tc.name+"-auth-"):
				t.Fatalf("status names authority %q, want a new name for the new password", authority)
			case !tc.replaced && authority != tc.name+"-auth":
				t.Fatalf("status names authority %q, want %s-auth kept", authority, tc.name)
			}
			auth := keyValueSecretPassword(t, cl, authority)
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
			assertKeyValuePodsReadAuthority(t, &sts, &proxy, authority)
			if tc.replaced {
				// No pod names the old authority here, so it is gone.
				assertKeyValueAuthorities(t, cl, tc.name, authority)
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

// assertKeyValuePodsReadAuthority checks that every container of the
// StatefulSet's and the proxy's pod templates that reads the tenant password
// (Valkey, the persistence-handoff init container, the proxy) names authority,
// and that at least the server and the proxy do.
func assertKeyValuePodsReadAuthority(t *testing.T, sts *appsv1.StatefulSet, proxy *appsv1.Deployment, authority string) {
	t.Helper()
	readers := 0
	for kind, spec := range map[string]corev1.PodSpec{"StatefulSet": sts.Spec.Template.Spec, "proxy": proxy.Spec.Template.Spec} {
		for _, c := range append(slices.Clone(spec.InitContainers), spec.Containers...) {
			for _, env := range c.Env {
				if env.Name != kvPasswordEnv {
					continue
				}
				readers++
				if env.ValueFrom == nil || env.ValueFrom.SecretKeyRef == nil || env.ValueFrom.SecretKeyRef.Name != authority {
					t.Fatalf("%s container %s reads %s from %+v, want authority %s", kind, c.Name, kvPasswordEnv, env.ValueFrom, authority)
				}
			}
		}
	}
	if readers < 2 {
		t.Fatalf("%d containers read %s, want at least the server and the proxy", readers, kvPasswordEnv)
	}
}

// assertKeyValueAuthorities checks that store's authorities are exactly want.
func assertKeyValueAuthorities(t *testing.T, cl client.Client, store string, want ...string) {
	t.Helper()
	var secrets corev1.SecretList
	if err := cl.List(context.Background(), &secrets, client.InNamespace("default"),
		client.MatchingLabels{labelKeyValueAuthority: store}); err != nil {
		t.Fatal(err)
	}
	got := make([]string, 0, len(secrets.Items))
	for _, s := range secrets.Items {
		got = append(got, s.Name)
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("store %s has authorities %v, want %v", store, got, want)
	}
}

// replaceableKeyValue is a store whose legacy password the operator replaces
// (keyValuePasswordUnheld): private, cut over to the auth proxy with internal
// authentication off, persisted. Its authority and connection Secret hold
// legacyKeyValuePassword, as the stores minted before w22/078 did.
func replaceableKeyValue(name string) []client.Object {
	objects := make([]client.Object, 0, 3)
	objects = append(objects, &appv1alpha1.KeyValue{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default", UID: types.UID("uid-" + name)},
		Spec:       appv1alpha1.KeyValueSpec{Plan: "starter"},
		Status:     appv1alpha1.KeyValueStatus{InternalAuthOptional: true, CredentialSecretName: name + "-auth"},
	})
	for _, secret := range []string{name + "-auth", name} {
		objects = append(objects, &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: secret, Namespace: "default"},
			Data:       map[string][]byte{kvPasswordKey: []byte(legacyKeyValuePassword)},
			Immutable:  new(true),
		})
	}
	return objects
}

// keyValuePodNaming is a running pod whose env reads secret's password.
func keyValuePodNaming(name string, labels map[string]string, secret string) *corev1.Pod {
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default", Labels: labels},
		Spec: corev1.PodSpec{Containers: []corev1.Container{{
			Name: "c", Image: "busybox", Env: []corev1.EnvVar{kvSecretEnv(kvPasswordEnv, secret)},
		}}},
	}
}

func reconcileKeyValueTimes(t *testing.T, r *KeyValueReconciler, name string, passes int) {
	t.Helper()
	for range passes {
		if _, err := r.Reconcile(context.Background(), reconcile.Request{NamespacedName: types.NamespacedName{Name: name, Namespace: "default"}}); err != nil {
			t.Fatalf("reconcile: %v", err)
		}
	}
}

// TestKeyValueReplacementKeepsTheOldAuthorityWhileAPodNamesIt is w22/m1113.
// The replacement writes the new password under a new name, so a pod starting
// on a node that still runs one naming the old authority cannot be served its
// cached copy (w22/097). The old authority stays while any pod of the store
// names it, so a container restart in an old pod still reads its password, and
// goes once none does. A pod of another workload never holds it: only the
// store's own pods name an authority.
func TestKeyValueReplacementKeepsTheOldAuthorityWhileAPodNamesIt(t *testing.T) {
	const name = "red-held"
	ctx := context.Background()
	old := name + "-auth"
	kv := &appv1alpha1.KeyValue{ObjectMeta: metav1.ObjectMeta{Name: name}}
	server := keyValuePodNaming(name+"-0", map[string]string{labelKeyValue: name}, old)
	proxy := keyValuePodNaming(keyValueInternalProxyName(kv)+"-abc", map[string]string{labelKeyValueInternalProxy: name}, old)
	holder := keyValuePodNaming("holder", map[string]string{"app": "holder"}, old)
	cl := fake.NewClientBuilder().WithScheme(keyValueBackupTestScheme(t)).
		WithObjects(append(replaceableKeyValue(name), server, proxy, holder)...).
		WithStatusSubresource(&appv1alpha1.KeyValue{}).Build()
	r := &KeyValueReconciler{Client: cl, Scheme: cl.Scheme(), InternalProxyImage: "bex@sha256:fixture"}

	reconcileKeyValueTimes(t, r, name, 4)
	nn := types.NamespacedName{Name: name, Namespace: "default"}
	if err := cl.Get(ctx, nn, kv); err != nil {
		t.Fatal(err)
	}
	current := kv.Status.CredentialSecretName
	if current == old || !credpw.Shaped([]byte(keyValueSecretPassword(t, cl, current))) {
		t.Fatalf("status names authority %q, want a new one holding Render's shape", current)
	}
	assertKeyValueAuthorities(t, cl, name, old, current)
	if got := keyValueSecretPassword(t, cl, old); got != legacyKeyValuePassword {
		t.Fatalf("the old authority holds %q, want its password kept while pods name it", got)
	}

	// The server's old pod is replaced; the proxy's old pod still names it.
	if err := cl.Delete(ctx, server); err != nil {
		t.Fatal(err)
	}
	if err := cl.Create(ctx, keyValuePodNaming(name+"-0", map[string]string{labelKeyValue: name}, current)); err != nil {
		t.Fatal(err)
	}
	reconcileKeyValueTimes(t, r, name, 2)
	assertKeyValueAuthorities(t, cl, name, old, current)

	// The proxy's old pod goes too. The holder, another workload's pod, still
	// names the old authority and does not keep it.
	if err := cl.Delete(ctx, proxy); err != nil {
		t.Fatal(err)
	}
	reconcileKeyValueTimes(t, r, name, 1)
	assertKeyValueAuthorities(t, cl, name, current)
	if err := cl.Get(ctx, nn, kv); err != nil {
		t.Fatal(err)
	}
	if kv.Status.CredentialSecretName != current {
		t.Fatalf("status names %q after the old authority went, want %q", kv.Status.CredentialSecretName, current)
	}
}

// TestKeyValueReplacementSurvivesARestart is w22/m1113. An operator that stops
// after writing the new authority and before the status records it finds the
// same authority on its next pass, so the store ends with one new password,
// not two Secrets holding different ones.
func TestKeyValueReplacementSurvivesARestart(t *testing.T) {
	const name = "red-restart"
	ctx := context.Background()
	cl := fake.NewClientBuilder().WithScheme(keyValueBackupTestScheme(t)).WithObjects(replaceableKeyValue(name)...).
		WithStatusSubresource(&appv1alpha1.KeyValue{}).Build()
	r := &KeyValueReconciler{Client: cl, Scheme: cl.Scheme(), InternalProxyImage: "bex@sha256:fixture"}

	reconcileKeyValueTimes(t, r, name, 1)
	var authorities corev1.SecretList
	if err := cl.List(ctx, &authorities, client.InNamespace("default"), client.MatchingLabels{labelKeyValueAuthority: name}); err != nil {
		t.Fatal(err)
	}
	var successor string
	for _, s := range authorities.Items {
		if s.Name != name+"-auth" {
			successor = s.Name
		}
	}
	if successor == "" {
		t.Fatal("the first pass wrote no new authority")
	}
	password := keyValueSecretPassword(t, cl, successor)

	// The restart loses whatever the status would have recorded.
	kv := &appv1alpha1.KeyValue{}
	if err := cl.Get(ctx, types.NamespacedName{Name: name, Namespace: "default"}, kv); err != nil {
		t.Fatal(err)
	}
	kv.Status.CredentialSecretName = name + "-auth"
	if err := cl.Status().Update(ctx, kv); err != nil {
		t.Fatal(err)
	}
	reconcileKeyValueTimes(t, r, name, 4)
	assertKeyValueAuthorities(t, cl, name, successor)
	if got := keyValueSecretPassword(t, cl, successor); got != password {
		t.Fatal("the new authority's password changed across the restart")
	}
	if err := cl.Get(ctx, types.NamespacedName{Name: name, Namespace: "default"}, kv); err != nil {
		t.Fatal(err)
	}
	if kv.Status.CredentialSecretName != successor {
		t.Fatalf("status names %q, want the one new authority %q", kv.Status.CredentialSecretName, successor)
	}
	assertKeyValueConnectionCarries(t, cl, types.NamespacedName{Name: name, Namespace: "default"}, password)
}

// TestKeyValueUpgradeKeepsAnUnchangedStoresAuthority is w22/m1113. A store
// whose password does not change keeps <id>-auth, as every store created
// before w22/m1113 holds it, so the operator's upgrade rolls no store: its
// StatefulSet's and proxy's pod templates and the proxy's roll inputs are
// unchanged. The upgrade only labels the authority, which an immutable
// Secret's metadata allows.
func TestKeyValueUpgradeKeepsAnUnchangedStoresAuthority(t *testing.T) {
	const shaped = "Shaped0123456789abcdefghijKLMNOP"
	for name, spec := range map[string]appv1alpha1.KeyValueSpec{
		"red-up-shaped": {Plan: "starter"},
		// A legacy password no client could be told about: a public store
		// keeps it (keyValuePasswordUnheld), and its name.
		"red-up-public": {Plan: "starter", Public: true},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			password := shaped
			if spec.Public {
				password = legacyKeyValuePassword
			}
			objects := replaceableKeyValue(name)
			objects[0].(*appv1alpha1.KeyValue).Spec = spec
			for _, o := range objects[1:] {
				o.(*corev1.Secret).Data[kvPasswordKey] = []byte(password)
			}
			cl := fake.NewClientBuilder().WithScheme(keyValueBackupTestScheme(t)).WithObjects(objects...).
				WithStatusSubresource(&appv1alpha1.KeyValue{}).Build()
			r := &KeyValueReconciler{Client: cl, Scheme: cl.Scheme(), KvDomain: "kv.example.test", ClusterIssuer: "letsencrypt-prod",
				InternalProxyImage: "bex@sha256:fixture"}
			reconcileKeyValueTimes(t, r, name, 4)

			nn := types.NamespacedName{Name: name, Namespace: "default"}
			kv := &appv1alpha1.KeyValue{}
			if err := cl.Get(ctx, nn, kv); err != nil {
				t.Fatal(err)
			}
			if kv.Status.CredentialSecretName != name+"-auth" || keyValueSecretPassword(t, cl, name+"-auth") != password {
				t.Fatalf("status names %q; want %s-auth, with its password kept", kv.Status.CredentialSecretName, name)
			}
			assertKeyValueAuthorities(t, cl, name, name+"-auth")
			var sts appsv1.StatefulSet
			if err := cl.Get(ctx, nn, &sts); err != nil {
				t.Fatal(err)
			}
			var proxy appsv1.Deployment
			if err := cl.Get(ctx, types.NamespacedName{Name: keyValueInternalProxyName(kv), Namespace: "default"}, &proxy); err != nil {
				t.Fatal(err)
			}
			assertKeyValuePodsReadAuthority(t, &sts, &proxy, name+"-auth")

			// The authority as an operator before w22/m1113 left it: no
			// label. The next pass writes neither workload.
			var auth corev1.Secret
			if err := cl.Get(ctx, types.NamespacedName{Name: name + "-auth", Namespace: "default"}, &auth); err != nil {
				t.Fatal(err)
			}
			delete(auth.Labels, labelKeyValueAuthority)
			if err := cl.Update(ctx, &auth); err != nil {
				t.Fatal(err)
			}
			reconcileKeyValueTimes(t, r, name, 1)
			var stsAfter appsv1.StatefulSet
			var proxyAfter appsv1.Deployment
			if err := cl.Get(ctx, nn, &stsAfter); err != nil {
				t.Fatal(err)
			}
			if err := cl.Get(ctx, client.ObjectKeyFromObject(&proxy), &proxyAfter); err != nil {
				t.Fatal(err)
			}
			if stsAfter.ResourceVersion != sts.ResourceVersion || proxyAfter.ResourceVersion != proxy.ResourceVersion {
				t.Fatal("the upgrade's pass wrote the StatefulSet or the proxy, which would roll the store")
			}
			assertKeyValueAuthorities(t, cl, name, name+"-auth")
		})
	}
}

// TestKeyValueReplacementRetiresNoAuthorityTheStatusNames is w22/m1113. The
// old authority goes only once the status records the new one. An operator
// that stops before its status write must find, on its next pass, the
// authority the status names: else it would seed <id>-auth again and roll
// the store a second time.
func TestKeyValueReplacementRetiresNoAuthorityTheStatusNames(t *testing.T) {
	const name = "red-lost-status"
	ctx := context.Background()
	lose := true
	cl := fake.NewClientBuilder().WithScheme(keyValueBackupTestScheme(t)).WithObjects(replaceableKeyValue(name)...).
		WithStatusSubresource(&appv1alpha1.KeyValue{}).
		WithInterceptorFuncs(interceptor.Funcs{SubResourceUpdate: func(ctx context.Context, c client.Client, subResource string, obj client.Object, opts ...client.SubResourceUpdateOption) error {
			if _, ok := obj.(*appv1alpha1.KeyValue); ok && lose {
				return errors.New("the operator stopped before its status write")
			}
			return c.SubResource(subResource).Update(ctx, obj, opts...)
		}}).Build()
	r := &KeyValueReconciler{Client: cl, Scheme: cl.Scheme(), InternalProxyImage: "bex@sha256:fixture"}
	nn := types.NamespacedName{Name: name, Namespace: "default"}
	for range 4 {
		_, _ = r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
		kv := &appv1alpha1.KeyValue{}
		if err := cl.Get(ctx, nn, kv); err != nil {
			t.Fatal(err)
		}
		if err := cl.Get(ctx, types.NamespacedName{Name: kv.Status.CredentialSecretName, Namespace: "default"}, &corev1.Secret{}); err != nil {
			t.Fatalf("the status names authority %q, which is gone: %v", kv.Status.CredentialSecretName, err)
		}
	}
	lose = false
	reconcileKeyValueTimes(t, r, name, 3)
	kv := &appv1alpha1.KeyValue{}
	if err := cl.Get(ctx, nn, kv); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(kv.Status.CredentialSecretName, name+"-auth-") {
		t.Fatalf("status names %q, want the new authority", kv.Status.CredentialSecretName)
	}
	assertKeyValueAuthorities(t, cl, name, kv.Status.CredentialSecretName)
}
