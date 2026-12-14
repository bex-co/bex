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
	"net/url"
	"reflect"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w22/072: the primary's Cluster asks CNPG for a read-write Service named
// Render's way, "<id>-a", beside its managed roles.
func TestClusterSpecServesTheBarePrivateHost(t *testing.T) {
	plan, gb := resolvePlan(appv1alpha1.DatabaseSpec{})
	for _, users := range [][]appv1alpha1.DatabaseUser{nil, {{Name: "reader", SecretName: "dpg-x-user-1"}}} {
		spec := cnpgClusterSpec(clusterParams{name: "dpg-x", plan: plan, storageGB: gb, dbname: "d", owner: "d_user", users: users})
		managed, _ := spec["managed"].(map[string]any)
		want := []any{map[string]any{
			"selectorType":   "rw",
			"updateStrategy": "patch",
			"serviceTemplate": map[string]any{
				"metadata": map[string]any{"name": "dpg-x-a"},
				"spec":     map[string]any{},
			},
		}}
		services, _ := managed["services"].(map[string]any)
		if got := services["additional"]; !reflect.DeepEqual(got, want) {
			t.Fatalf("managed.services.additional = %v, want %v", got, want)
		}
		if _, ok := managed["roles"]; !ok {
			t.Fatalf("the private host's Service displaced the managed roles: %v", managed)
		}
	}
}

// The private host is the bare "<id>-a" exactly while CNPG serves that
// Service for this Database's Cluster: status, CNPG's Secret (a fromDatabase
// `host`) and a default credential's own Secret all name it, and the value a
// service's env reads has no dot. Until then, and if it goes, everything
// names the -rw Service as before.
func TestPrivateHostIsBareOnceCNPGServesIt(t *testing.T) {
	scheme := datastoreSecretScheme(t)
	const ns = "tea-bare"
	db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "dpg-x", Namespace: ns}}
	db.Spec.Users = []appv1alpha1.DatabaseUser{{Name: "rotated", SecretName: "dpg-x-user-1", OwnerPrivileges: true}}
	db.Spec.DefaultUser = "rotated"
	cnpgSecret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "dpg-x-app", Namespace: ns}, Data: map[string][]byte{
		"username": []byte("d_user"), "password": []byte("ownerpw"), "dbname": []byte("d"), "port": []byte("5432"),
		"host": []byte("dpg-x-rw"),
		"uri":  []byte("postgresql://d_user:ownerpw@dpg-x-rw." + ns + ":5432/d"),
	}}
	userSecret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "dpg-x-user-1", Namespace: ns},
		Data: map[string][]byte{"username": []byte("rotated"), "password": []byte("newpw")}}
	secrets := fake.NewClientBuilder().WithScheme(scheme).WithObjects(cnpgSecret, userSecret).Build()
	cached := fake.NewClientBuilder().WithScheme(scheme).Build()
	r := &DatabaseReconciler{Client: cached, Scheme: scheme, SecretClient: secrets}
	ctx := context.Background()
	cluster := cnpgClusterWithManagedRoles([]string{"d_user", "rotated"}, map[string]string{"rotated": readSecret(t, secrets, ns, "dpg-x-user-1").ResourceVersion})

	pass := func() {
		t.Helper()
		host := r.databaseInternalHost(ctx, db)
		if err := r.reconcileApplicationSecretHost(ctx, db, host); err != nil {
			t.Fatal(err)
		}
		current, err := r.reconcileDefaultConnectionSecret(ctx, db, cluster)
		if err != nil {
			t.Fatal(err)
		}
		r.stampConnectionStatus(db, host, 1, databaseBackupIntent{}, current)
	}
	expect := func(step, statusHost, secretHost, uriHost string) {
		t.Helper()
		if db.Status.Host != statusHost {
			t.Fatalf("%s: status.host = %q, want %q", step, db.Status.Host, statusHost)
		}
		for name, login := range map[string]string{"dpg-x-app": "d_user:ownerpw", "dpg-x-default-1-app": "rotated:newpw"} {
			sec := readSecret(t, secrets, ns, name)
			if got := string(sec.Data["host"]); got != secretHost {
				t.Fatalf("%s: Secret %s host = %q, want %q", step, name, got, secretHost)
			}
			if got, want := string(sec.Data["uri"]), "postgresql://"+login+"@"+uriHost+":5432/d"; got != want {
				t.Fatalf("%s: Secret %s uri = %q, want %q", step, name, got, want)
			}
		}
	}

	pass()
	expect("no Service yet", "dpg-x-rw."+ns+".svc", "dpg-x-rw", "dpg-x-rw."+ns)

	foreign := &corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: "dpg-x-a", Namespace: ns, Labels: map[string]string{cnpgClusterLabel: "dpg-other"}}}
	if err := cached.Create(ctx, foreign); err != nil {
		t.Fatal(err)
	}
	pass()
	expect("another cluster's Service", "dpg-x-rw."+ns+".svc", "dpg-x-rw", "dpg-x-rw."+ns)

	foreign.Labels[cnpgClusterLabel] = "dpg-x"
	if err := cached.Update(ctx, foreign); err != nil {
		t.Fatal(err)
	}
	pass()
	expect("CNPG's Service", "dpg-x-a", "dpg-x-a", "dpg-x-a")

	// What a service's `fromDatabase` `connectionString` and `host` read, as
	// a Blueprint resolves them (the default credential's Secret, and CNPG's
	// for the host) and as the build and the container read them.
	app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: ns}}
	app.Spec.Env = []appv1alpha1.EnvVar{
		{Name: "DATABASE_URL", ValueFrom: &appv1alpha1.EnvVarSource{SecretKeyRef: &appv1alpha1.SecretKeySelector{Name: db.Status.SecretName, Key: "uri"}}},
		{Name: "DB_HOST", ValueFrom: &appv1alpha1.EnvVarSource{SecretKeyRef: &appv1alpha1.SecretKeySelector{Name: "dpg-x-app", Key: "host"}}},
	}
	values, err := (&AppReconciler{Client: secrets, Scheme: scheme}).readBuildEnvRefs(ctx, app, buildEnvRefs(app))
	if err != nil {
		t.Fatal(err)
	}
	databaseURL, err := url.Parse(string(values["DATABASE_URL"]))
	if err != nil || databaseURL.Hostname() != "dpg-x-a" || strings.Contains(databaseURL.Hostname(), ".") {
		t.Fatalf("fromDatabase connectionString = %q (%v), want a URL on Render's bare dpg-x-a", values["DATABASE_URL"], err)
	}
	if got := string(values["DB_HOST"]); got != "dpg-x-a" {
		t.Fatalf("fromDatabase host = %q, want Render's bare dpg-x-a", got)
	}

	if err := cached.Delete(ctx, foreign); err != nil {
		t.Fatal(err)
	}
	pass()
	expect("Service gone", "dpg-x-rw."+ns+".svc", "dpg-x-rw", "dpg-x-rw."+ns)
}

// A Secret CNPG has not generated yet is left alone, not created.
func TestPrivateHostWaitsForCNPGsSecret(t *testing.T) {
	scheme := datastoreSecretScheme(t)
	secrets := fake.NewClientBuilder().WithScheme(scheme).Build()
	r := &DatabaseReconciler{Client: fake.NewClientBuilder().WithScheme(scheme).Build(), Scheme: scheme, SecretClient: secrets}
	db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "dpg-new", Namespace: "tea-new"}}
	if err := r.reconcileApplicationSecretHost(context.Background(), db, "dpg-new-a"); err != nil {
		t.Fatal(err)
	}
	var sec corev1.Secret
	if err := secrets.Get(context.Background(), client.ObjectKey{Namespace: "tea-new", Name: "dpg-new-app"}, &sec); err == nil {
		t.Fatalf("created CNPG's Secret before CNPG did: %v", sec.Data)
	}
}
