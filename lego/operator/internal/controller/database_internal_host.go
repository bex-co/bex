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
	"net"
	"net/url"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A Postgres's private address is a bare host, as on Render (w22/072).
// Render's internal host is the database id, `dpg-<id>-a`, and templates rely
// on its having no dot: Render's `answer-arena` verifies TLS only for a host
// with a dot, because "a bare hostname with no dots is a private-network
// endpoint … whose self-signed certificate cannot chain to a public CA".
// bex's id is `dpg-<id>` without the suffix, so the host is the id with
// Render's `-a`: a second read-write Service CNPG keeps on the primary beside
// its own `<id>-rw` (cnpgClusterSpec's managed services). Inside the workspace's
// namespace the bare name resolves through the pod's DNS search path, as a
// service's slug does (docs/ADR041 D2); a build outside it gets that search
// path too (appNamespaceDNS).

// readWriteServices is a Cluster's spec.managed.services: one additional
// read-write Service called name, which CNPG keeps on the (designated)
// primary across failovers. A primary's is its private host; a read
// replica's, its direct Service (readReplicaClusterSpec). A pooled
// database's also carries PgBouncer's port (pooledDirectPort).
func readWriteServices(name string, pooled bool) map[string]any {
	spec := map[string]any{}
	if pooled {
		spec["ports"] = []any{pooledDirectPort()}
	}
	return map[string]any{"additional": []any{map[string]any{
		"selectorType": cnpgReadWrite,
		// CNPG's defaults, spelled out: the list is replaced whole on every
		// projection, so a defaulted field would be a write each pass.
		"updateStrategy": "patch",
		"serviceTemplate": map[string]any{
			"metadata": map[string]any{"name": name},
			"spec":     spec,
		},
	}}}
}

// primaryServices is the primary Cluster's spec.managed.services: its private
// host, and none of CNPG's default read Services. On Render a client "can't
// connect to a HA database's standby instance" (w6/m1094), and since w6/m467
// readers have clusters of their own, so the primary's `<id>-ro` selected only
// the HA standby and `<id>-r` any instance. CNPG cannot disable `<id>-rw`, and
// it deletes the two from a Cluster that had them without restarting a Pod.
func primaryServices(name string, pooled bool) map[string]any {
	services := readWriteServices(name, pooled)
	services["disabledDefaultServices"] = []any{"ro", "r"}
	return services
}

// clusterServiceHost is the -rw Service's namespaced host: the private
// address until CNPG has made the bare one.
func clusterServiceHost(db *appv1alpha1.Database) string {
	return fmt.Sprintf("%s-%s.%s.svc", db.Name, cnpgReadWrite, db.Namespace)
}

// databaseInternalHost is the host consumers reach db on: the bare "<id>-a"
// once CNPG has created that Service for db's Cluster, else the -rw
// Service's namespaced host, so no consumer is handed a name that does not
// resolve yet. A read error keeps the host status already carries.
func (r *DatabaseReconciler) databaseInternalHost(ctx context.Context, db *appv1alpha1.Database) string {
	var svc corev1.Service
	err := r.Get(ctx, client.ObjectKey{Namespace: db.Namespace, Name: appv1alpha1.DatabasePrivateHost(db.Name)}, &svc)
	switch {
	case err == nil && svc.Labels[cnpgClusterLabel] == db.Name:
		return svc.Name
	case err == nil || apierrors.IsNotFound(err):
		return clusterServiceHost(db)
	default:
		logf.FromContext(ctx).V(1).Info("reading the private host's Service failed", "database", db.Name, "error", err)
		if db.Status.Host != "" {
			return db.Status.Host
		}
		return clusterServiceHost(db)
	}
}

// applicationSecretHosts is what the "<id>-app" Secret names for
// internalHost, in its "host" key and in its "uri": the bare host once it
// exists, else CNPG's own, "<id>-rw" and "<id>-rw.<namespace>".
func applicationSecretHosts(db *appv1alpha1.Database, internalHost string) (host, uriHost string) {
	if internalHost == appv1alpha1.DatabasePrivateHost(db.Name) {
		return internalHost, internalHost
	}
	rw := db.Name + "-" + cnpgReadWrite
	return rw, rw + "." + db.Namespace
}

// reconcileApplicationSecretHost writes the private host into the
// "<id>-app" Secret, whose "host" and "uri" a fromDatabase `host` and
// `connectionString` read, so a service gets Render's `dpg-<id>-a` on its
// next deploy. CNPG writes the data of a Secret it generated once and
// afterwards patches only its labels and annotations
// (createOrPatchClusterCredentialSecret), and never writes one the operator
// made (ensureApplicationSecret), so the values stay. A default credential's
// own Secret copies them (defaultConnectionData). bex-api, which dials the
// uri from outside the workspace's namespace, qualifies the bare host itself
// (dialURI). A Secret that does not exist yet is left for a later pass.
func (r *DatabaseReconciler) reconcileApplicationSecretHost(ctx context.Context, db *appv1alpha1.Database, internalHost string) error {
	sec, ok, err := r.optionalSecret(ctx, db.Namespace, appv1alpha1.ApplicationSecretName(db.Name))
	if !ok || err != nil {
		return err
	}
	host, uriHost := applicationSecretHosts(db, internalHost)
	want := map[string]string{pgKeyHost: host}
	if uri, ok := sec.Data["uri"]; ok {
		u, err := url.Parse(string(uri))
		if err != nil {
			return fmt.Errorf("parse %s's uri: %w", sec.Name, err)
		}
		if port := u.Port(); port != "" {
			uriHost = net.JoinHostPort(uriHost, port)
		}
		u.Host = uriHost
		want["uri"] = u.String()
	}
	patch := client.MergeFrom(sec.DeepCopy())
	if sec.Data == nil {
		sec.Data = map[string][]byte{}
	}
	changed := false
	for key, value := range want {
		if string(sec.Data[key]) != value {
			sec.Data[key] = []byte(value)
			changed = true
		}
	}
	if !changed {
		return nil
	}
	return r.secretClient().Patch(ctx, sec, patch)
}
