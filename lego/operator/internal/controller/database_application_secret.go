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
	"net/url"
	"strconv"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"github.com/bex-co/bex/lego/types/credpw"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A new Postgres's owner password is 32 letters and digits, as Render's is
// (w22/078): Render's Terraform provider checks `.{32}` in both connection
// strings, and its recordings answer a 32-character alphanumeric password in
// `password`, the strings and `psqlCommand`. CloudNativePG generates 64.
//
// So the operator writes the "<id>-app" Secret itself, before the Cluster
// exists, with the keys CloudNativePG's own carries (pkg/specs/secrets.go
// CreateSecret, 1.30.1) and a credpw password. CloudNativePG then finds the
// Secret, leaves a Secret no Cluster owns untouched
// (createOrPatchClusterCredentialSecret), its initdb Job takes the owner's
// name from it, and its instance manager sets the owner's password to it on
// the primary, as it does for a Secret it generated (refreshCredentialsFromSecret).
// A restore to a new database is created the same way, so the restored owner
// gets a new 32-character password too.
//
// An existing database keeps the Secret and the password it has: the Secret
// is written only when it does not exist and the Cluster does not exist yet.

// cnpgUserTypeLabel and cnpgUserTypeApp are the label CloudNativePG stamps on
// the application Secret it generates.
const (
	cnpgUserTypeLabel = "cnpg.io/userType"
	cnpgUserTypeApp   = "app"
	// cnpgClusterDomain is the cluster domain CloudNativePG's fqdn keys name,
	// its default; every bex host name assumes it.
	cnpgClusterDomain = "cluster.local"
	// libpq's parameter names, which the Secret's keys and the JDBC URIs'
	// query reuse.
	pgKeyHost     = "host"
	pgKeyUser     = "user"
	pgKeyPassword = "password"
	pgKeyPort     = "port"
)

// ensureApplicationSecret writes the "<id>-app" Secret for a Database whose
// Cluster is about to be created. One that already exists (an earlier pass
// whose Cluster write failed) is kept, with its password.
func (r *DatabaseReconciler) ensureApplicationSecret(ctx context.Context, db *appv1alpha1.Database, dbname, owner string) error {
	password, err := credpw.Generate()
	if err != nil {
		return fmt.Errorf("generate the owner's password: %w", err)
	}
	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      appv1alpha1.ApplicationSecretName(db.Name),
			Namespace: db.Namespace,
			Labels: map[string]string{
				cnpgUserTypeLabel: cnpgUserTypeApp,
				// A Secret no Cluster owns reaches CloudNativePG's watch
				// only with this label, so a later write (the private host,
				// reconcileApplicationSecretHost) is applied as promptly as on
				// a Secret CloudNativePG generated.
				cnpgReloadLabel: "",
			},
		},
		Type: corev1.SecretTypeBasicAuth,
		Data: applicationSecretData(db.Namespace, db.Name+"-"+cnpgReadWrite, dbname, owner, password),
	}
	// Collected with the Database, as CloudNativePG's is with the Cluster the
	// Database owns.
	if err := controllerutil.SetControllerReference(db, secret, r.Scheme); err != nil {
		return err
	}
	if err := r.secretClient().Create(ctx, secret); err != nil && !apierrors.IsAlreadyExists(err) {
		return fmt.Errorf("create the application Secret: %w", err)
	}
	return nil
}

// applicationSecretData is CloudNativePG's application-Secret key set for
// the read-write Service host: the plain fields, the namespaced and fully
// qualified URIs and JDBC URIs, and the pgpass line.
func applicationSecretData(namespace, host, dbname, user, password string) map[string][]byte {
	port := strconv.Itoa(pgPort)
	namespaced := fmt.Sprintf("%s.%s:%s", host, namespace, port)
	fqdn := fmt.Sprintf("%s.%s.svc.%s:%s", host, namespace, cnpgClusterDomain, port)
	return map[string][]byte{
		"username":      []byte(user),
		pgKeyUser:       []byte(user),
		pgKeyPassword:   []byte(password),
		"dbname":        []byte(dbname),
		pgKeyHost:       []byte(host),
		pgKeyPort:       []byte(port),
		"pgpass":        fmt.Appendf(nil, "%s:%s:%s:%s:%s\n", host, port, dbname, user, password),
		"uri":           []byte(postgresURI(namespaced, dbname, user, password)),
		"jdbc-uri":      []byte(jdbcURI(namespaced, dbname, user, password)),
		"fqdn-uri":      []byte(postgresURI(fqdn, dbname, user, password)),
		"fqdn-jdbc-uri": []byte(jdbcURI(fqdn, dbname, user, password)),
	}
}

func postgresURI(host, dbname, user, password string) string {
	u := url.URL{Scheme: "postgresql", User: url.UserPassword(user, password), Host: host, Path: dbname}
	return u.String()
}

func jdbcURI(host, dbname, user, password string) string {
	u := url.URL{Scheme: "jdbc:postgresql", Host: host, Path: dbname}
	u.RawQuery = url.Values{pgKeyUser: {user}, pgKeyPassword: {password}}.Encode()
	return u.String()
}
