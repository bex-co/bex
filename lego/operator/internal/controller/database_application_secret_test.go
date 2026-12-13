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
	"regexp"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// rendersPassword is Render's Postgres password: 32 letters and digits, the
// `.{32}` its Terraform provider's resource test checks in both connection
// strings (w22/078).
var rendersPassword = regexp.MustCompile(`^[A-Za-z0-9]{32}$`)

func applicationSecret(t *testing.T, cl client.Client, req reconcile.Request) *corev1.Secret {
	t.Helper()
	var secret corev1.Secret
	key := client.ObjectKey{Namespace: req.Namespace, Name: appv1alpha1.ApplicationSecretName(req.Name)}
	if err := cl.Get(context.Background(), key, &secret); err != nil {
		t.Fatalf("the application Secret %s: %v", key.Name, err)
	}
	return &secret
}

// A new database's owner gets Render's 32-character alphanumeric password in
// the Secret every connection string is built from, with CloudNativePG's
// keys, and keeps it on later passes. A restore to a new database is a new
// database too.
func TestANewDatabasesOwnerHasRendersPassword(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		setup                 func(t *testing.T) (*DatabaseReconciler, client.Client, reconcile.Request)
		dbname, owner, rwHost string
	}{{
		name: "initdb, Render's identity",
		setup: func(t *testing.T) (*DatabaseReconciler, client.Client, reconcile.Request) {
			db := &appv1alpha1.Database{
				ObjectMeta: metav1.ObjectMeta{Name: "dpg-new", Namespace: "default", UID: "uid-dpg-new", Finalizers: []string{dbFinalizer}},
				Spec:       appv1alpha1.DatabaseSpec{Name: "orders", DatabaseName: "db_name_ehyv", DatabaseUser: "db_user"},
			}
			return newDatabaseReconciler(t, db)
		},
		dbname: "db_name_ehyv", owner: "db_user", rwHost: "dpg-new-rw",
	}, {
		name: "restore to a new database",
		setup: func(t *testing.T) (*DatabaseReconciler, client.Client, reconcile.Request) {
			now := recoveryStart
			return recoveringDatabase(t, &now)
		},
		dbname: "dpg_copy", owner: "dpg_copy_user", rwHost: "dpg-copy-rw",
	}} {
		t.Run(tc.name, func(t *testing.T) {
			r, cl, req := tc.setup(t)
			reconcileDB(t, r, cl, req)
			secret := applicationSecret(t, cl, req)

			password := string(secret.Data["password"])
			if !rendersPassword.MatchString(password) {
				t.Fatalf("the owner's password is %d characters (%q), want Render's 32 letters and digits", len(password), password)
			}
			if secret.Type != corev1.SecretTypeBasicAuth || string(secret.Data["username"]) != tc.owner || string(secret.Data["user"]) != tc.owner {
				t.Errorf("type %q username %q user %q, want basic-auth for %q, as CloudNativePG's initdb and instance manager read it",
					secret.Type, secret.Data["username"], secret.Data["user"], tc.owner)
			}
			if string(secret.Data["dbname"]) != tc.dbname || string(secret.Data["host"]) != tc.rwHost || string(secret.Data["port"]) != "5432" {
				t.Errorf("dbname %q host %q port %q, want %q on %s:5432", secret.Data["dbname"], secret.Data["host"], secret.Data["port"], tc.dbname, tc.rwHost)
			}
			uri, err := url.Parse(string(secret.Data["uri"]))
			if err != nil {
				t.Fatal(err)
			}
			if got, _ := uri.User.Password(); got != password || uri.User.Username() != tc.owner || uri.Host != tc.rwHost+".default:5432" || uri.Path != "/"+tc.dbname {
				t.Errorf("uri %q does not carry the owner's password to %s.default:5432/%s", uri, tc.rwHost, tc.dbname)
			}
			if ref := metav1.GetControllerOf(secret); ref == nil || ref.Kind != "Database" || ref.Name != req.Name {
				t.Errorf("owner references %v, want the Database's, so the Secret is collected with it", secret.OwnerReferences)
			}
			if _, watched := secret.Labels[cnpgReloadLabel]; !watched {
				t.Errorf("labels %v, want %s so CloudNativePG watches a Secret no Cluster owns", secret.Labels, cnpgReloadLabel)
			}

			reconcileDB(t, r, cl, req)
			if again := applicationSecret(t, cl, req); string(again.Data["password"]) != password {
				t.Errorf("a later pass changed the owner's password from %q to %q", password, again.Data["password"])
			}
		})
	}
}

// An existing database keeps the password it has: the operator never
// rewrites a Secret CloudNativePG generated, never writes one for a Cluster
// that already exists, and keeps its own from a pass whose Cluster write
// failed.
func TestAnExistingDatabaseKeepsItsPassword(t *testing.T) {
	const existing = "x7Kq2mZp9vB4nL8sR1tY6wE3uI0oP5aSd2F4g7H9j1K3l5Z8x0C6v4B2n9M7q1W3" // 64 characters, as CloudNativePG generates
	for _, tc := range []struct {
		name            string
		cluster, secret bool
	}{
		{"with CloudNativePG's Secret", true, true},
		{"before CloudNativePG wrote it", true, false},
		{"the operator's, before the Cluster was written", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := &appv1alpha1.Database{
				ObjectMeta: metav1.ObjectMeta{Name: "dpg-old", Namespace: "default", UID: "uid-dpg-old", Finalizers: []string{dbFinalizer}},
				Spec:       appv1alpha1.DatabaseSpec{Name: "legacy"},
			}
			r, cl, req := newDatabaseReconciler(t, db)
			ctx := context.Background()
			cluster := &unstructured.Unstructured{Object: map[string]any{
				"spec": map[string]any{"instances": int64(1), "bootstrap": map[string]any{"initdb": map[string]any{"database": "legacy", "owner": "legacy_user"}}},
			}}
			cluster.SetGroupVersionKind(cnpgClusterGVK)
			cluster.SetName(db.Name)
			cluster.SetNamespace(db.Namespace)
			if tc.cluster {
				if err := cl.Create(ctx, cluster); err != nil {
					t.Fatal(err)
				}
			}
			key := client.ObjectKey{Namespace: db.Namespace, Name: appv1alpha1.ApplicationSecretName(db.Name)}
			if tc.secret {
				if err := cl.Create(ctx, &corev1.Secret{
					ObjectMeta: metav1.ObjectMeta{Name: key.Name, Namespace: key.Namespace},
					Data:       map[string][]byte{"username": []byte("legacy_user"), "password": []byte(existing)},
				}); err != nil {
					t.Fatal(err)
				}
			}

			reconcileDB(t, r, cl, req)
			var secret corev1.Secret
			err := cl.Get(ctx, key, &secret)
			switch {
			case tc.secret && (err != nil || string(secret.Data["password"]) != existing):
				t.Fatalf("the existing password was not kept: %v %q", err, secret.Data["password"])
			case !tc.secret && !apierrors.IsNotFound(err):
				t.Fatalf("the operator wrote an application Secret for a Cluster that already exists: %v", err)
			}
		})
	}
}

// The Secret's keys are CloudNativePG's, byte for byte (pkg/specs/secrets.go
// CreateSecret, 1.30.1), so every reader of a Secret CloudNativePG generated
// reads this one the same way, and a default credential's own Secret can be
// derived from it without the owner's password.
func TestApplicationSecretDataIsCloudNativePGs(t *testing.T) {
	data := applicationSecretData("ns", "dpg-x-rw", "db", "u", "Pw0")
	want := map[string]string{
		"username":      "u",
		"user":          "u",
		"password":      "Pw0",
		"dbname":        "db",
		"host":          "dpg-x-rw",
		"port":          "5432",
		"pgpass":        "dpg-x-rw:5432:db:u:Pw0\n",
		"uri":           "postgresql://u:Pw0@dpg-x-rw.ns:5432/db",
		"jdbc-uri":      "jdbc:postgresql://dpg-x-rw.ns:5432/db?password=Pw0&user=u",
		"fqdn-uri":      "postgresql://u:Pw0@dpg-x-rw.ns.svc.cluster.local:5432/db",
		"fqdn-jdbc-uri": "jdbc:postgresql://dpg-x-rw.ns.svc.cluster.local:5432/db?password=Pw0&user=u",
	}
	if len(data) != len(want) {
		t.Errorf("%d keys, want CloudNativePG's %d", len(data), len(want))
	}
	for key, value := range want {
		if string(data[key]) != value {
			t.Errorf("%s = %q, want %q", key, data[key], value)
		}
	}
	derived, err := defaultConnectionData(data, "rotated", "Other1")
	if err != nil {
		t.Fatal(err)
	}
	for key, value := range derived {
		if strings.Contains(string(value), "Pw0") {
			t.Errorf("the default credential's %s = %q carries the owner's password", key, value)
		}
	}
}
