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
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// countPoolerSecretReads counts the Secret reads cl answers for name's
// PgBouncer credentials (PoolerConnectionSecretName, any generation).
func countPoolerSecretReads(name string, reads *int) interceptor.Funcs {
	return interceptor.Funcs{
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
			if _, ok := obj.(*corev1.Secret); ok && strings.HasPrefix(key.Name, name+"-pooler") {
				*reads++
			}
			return c.Get(ctx, key, obj, opts...)
		},
	}
}

// w22/119: every pass of a Database without a pooler read its pooler Secret
// through the uncached Secret client before deleting it, so each pass, about
// seven a second per new Database while CloudNativePG bootstraps its Cluster,
// was a GET answered 404. A Database that never had a pooler now reads no
// pooler Secret on any pass, from its first through CNPG's bootstrap.
func TestADatabaseThatNeverHadAPoolerReadsNoPoolerSecret(t *testing.T) {
	withBexOperands(t, map[string]string{})
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-unpooled", Namespace: "default", UID: "uid-dpg-unpooled", Finalizers: []string{dbFinalizer}},
		Spec:       appv1alpha1.DatabaseSpec{Name: "unpooled", Plan: "free", Version: "18"},
	}
	reads := 0
	r, cl, req := newDatabaseReconciler(t, db, countPoolerSecretReads(db.Name, &reads))
	reconcileDB(t, r, cl, req)
	for _, frame := range []struct {
		phase string
		ready int64
	}{
		{"Setting up primary", 0},
		{"Waiting for the instances to become active", 0},
		{"Cluster in healthy state", 1},
	} {
		setClusterStatus(t, cl, req, frame.phase, frame.ready, 18)
		reconcileDB(t, r, cl, req)
		reconcileDB(t, r, cl, req)
	}
	if reads != 0 {
		t.Errorf("%d pooler Secret read(s) over seven passes of a Database that never had a pooler, want none", reads)
	}
}

// poolerSecretFixture is a reconciler whose Secrets, as in production, are on
// a client of their own (ADR043 D8.2), with reads of db's pooler Secret
// counted there. The other client holds db and the Poolers.
func poolerSecretFixture(t *testing.T, db *appv1alpha1.Database, secrets ...client.Object) (r *DatabaseReconciler, cl, secretCl client.Client, reads *int) {
	t.Helper()
	r, cl = replicaFixture(t, db)
	reads = new(int)
	secretCl = fake.NewClientBuilder().WithScheme(r.Scheme).WithObjects(secrets...).
		WithInterceptorFuncs(countPoolerSecretReads(db.Name, reads)).Build()
	r.SecretClient = secretCl
	return r, cl, secretCl, reads
}

func poolerExists(t *testing.T, cl client.Client, db *appv1alpha1.Database) bool {
	t.Helper()
	_, ok := liveObject(t, cl, cnpgPoolerGVK, db.Namespace, poolerName(db.Name))
	return ok
}

func poolerSecretExists(t *testing.T, secretCl client.Client, db *appv1alpha1.Database) bool {
	t.Helper()
	err := secretCl.Get(context.Background(), client.ObjectKey{Namespace: db.Namespace, Name: db.CurrentPoolerSecretName()}, &corev1.Secret{})
	if err != nil && !apierrors.IsNotFound(err) {
		t.Fatal(err)
	}
	return err == nil
}

// Turning the pooler off still takes its credentials away with it, and the
// passes after that read no pooler Secret.
func TestTurningThePoolerOffDeletesItsSecretAndThenReadsNone(t *testing.T) {
	ctx := context.Background()
	const ns = "tea-pooler-off"
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-p", Namespace: ns, UID: "db-uid"},
		Spec:       appv1alpha1.DatabaseSpec{Plan: "basic-1gb", Pooler: true},
		Status:     appv1alpha1.DatabaseStatus{SecretName: "dpg-p-app"},
	}
	source := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "dpg-p-app", Namespace: ns},
		Data: map[string][]byte{"username": []byte("p_user"), "password": []byte("pw"), "dbname": []byte("p")}}
	r, cl, secretCl, reads := poolerSecretFixture(t, db, source)
	svc := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-p-a", Namespace: ns, UID: "svc-uid", Labels: map[string]string{cnpgClusterLabel: "dpg-p"}},
		Spec:       corev1.ServiceSpec{Ports: []corev1.ServicePort{{Name: "postgres", Port: 5432, TargetPort: intstr.FromInt32(5432)}}},
	}
	if err := cl.Create(ctx, svc); err != nil {
		t.Fatal(err)
	}
	cluster := replicaPrimary(t, db, 1, 18)
	pass := func() {
		t.Helper()
		if _, err := r.reconcilePooler(ctx, db, cluster); err != nil {
			t.Fatal(err)
		}
	}

	pass()
	if !poolerExists(t, cl, db) || !poolerSecretExists(t, secretCl, db) || db.Status.PoolerHost == "" {
		t.Fatalf("pooled: Pooler %v, Secret %v, status.poolerHost %q, want all three", poolerExists(t, cl, db), poolerSecretExists(t, secretCl, db), db.Status.PoolerHost)
	}

	db.Spec.Pooler = false
	pass()
	if poolerSecretExists(t, secretCl, db) {
		t.Error("the pooler's Secret survived turning the pooler off")
	}
	if poolerExists(t, cl, db) || db.Status.PoolerHost != "" {
		t.Errorf("unpooled: Pooler %v, status.poolerHost %q, want neither", poolerExists(t, cl, db), db.Status.PoolerHost)
	}

	*reads = 0
	pass()
	pass()
	if *reads != 0 {
		t.Errorf("%d pooler Secret read(s) in two passes after the pooler was removed, want none", *reads)
	}
}

// Either record that a Database may still hold its pooler's Secret is enough
// to delete it: the Pooler, when the status that named its host was never
// written (a pass that created both lost its status write to the update that
// turned pooling off), and status.poolerHost, when the Pooler went first (as
// it did before w22/119, or by another hand).
func TestAPoolerSecretIsDeletedWhileEitherRecordOfItRemains(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name       string
		pooler     bool
		poolerHost string
	}{
		{name: "the Pooler, with no host recorded", pooler: true},
		{name: "the host, with no Pooler left", poolerHost: "dpg-r-a"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := &appv1alpha1.Database{
				ObjectMeta: metav1.ObjectMeta{Name: "dpg-r", Namespace: "tea-pooler-record", UID: "db-uid"},
				Spec:       appv1alpha1.DatabaseSpec{Plan: "basic-1gb"},
				Status:     appv1alpha1.DatabaseStatus{SecretName: "dpg-r-app", PoolerHost: tc.poolerHost},
			}
			secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: db.CurrentPoolerSecretName(), Namespace: db.Namespace},
				Data: map[string][]byte{"uri": []byte("postgresql://r_user:pw@dpg-r-a:6432/r")}}
			r, cl, secretCl, _ := poolerSecretFixture(t, db, secret)
			if tc.pooler {
				pooler := &unstructured.Unstructured{}
				pooler.SetGroupVersionKind(cnpgPoolerGVK)
				pooler.SetName(poolerName(db.Name))
				pooler.SetNamespace(db.Namespace)
				if err := cl.Create(ctx, pooler); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := r.reconcilePooler(ctx, db, replicaPrimary(t, db, 1, 18)); err != nil {
				t.Fatal(err)
			}
			if poolerSecretExists(t, secretCl, db) {
				t.Error("the pooler's Secret survived a pass with pooling off")
			}
			if poolerExists(t, cl, db) {
				t.Error("the Pooler survived a pass with pooling off")
			}
		})
	}
}
