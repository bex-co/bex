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
	"maps"
	"reflect"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestDatabaseTLSFloorAndSuites (w6/m723): every primary Cluster and read
// replica Cluster projects ssl_min_protocol_version=TLSv1.2,
// ssl_max_protocol_version=TLSv1.3, and Render's TLS 1.2 ECDHE AEAD cipher
// suites plus their ECDHE-ECDSA counterparts; legacy declared spellings are
// dropped while unrelated parameters stay identical; and every Pooler projects
// client_tls_ciphers to the same list without setting client_tls_protocols
// (which CNPG v1.30.1's admission webhook rejects).
func TestDatabaseTLSFloorAndSuites(t *testing.T) {
	const wantCiphers = "ECDHE-RSA-AES128-GCM-SHA256:ECDHE-RSA-CHACHA20-POLY1305:ECDHE-RSA-AES256-GCM-SHA384:ECDHE-ECDSA-AES128-GCM-SHA256:ECDHE-ECDSA-CHACHA20-POLY1305:ECDHE-ECDSA-AES256-GCM-SHA384"

	declarations := []map[string]string{
		nil,
		{
			"ssl_min_protocol_version": "TLSv1.3",
			"ssl_max_protocol_version": "TLSv1.2",
			"ssl_ciphers":              "ALL",
		},
		{
			" SSL_Min_Protocol_Version ": "TLSv1.1",
			"SSL_MAX_PROTOCOL_VERSION":   "TLSv1.2",
			" Ssl_Ciphers ":              "HIGH:!aNULL",
			"work_mem":                   "8MB",
		},
	}

	plan := tiers.Postgres.Resolve("basic-1gb")
	for _, operand := range []string{"upstream", "bex"} {
		t.Run(operand, func(t *testing.T) {
			if operand == "bex" {
				withBexOperands(t, map[string]string{"18": "ghcr.io/bex-co/bex-operator:18.0-postgres-abc@sha256:0123"})
			}
			var baseline map[string]any
			for _, declared := range declarations {
				spec := cnpgClusterSpec(clusterParams{
					plan:       plan,
					storageGB:  10,
					version:    "18",
					dbname:     "app",
					owner:      "app",
					parameters: declared,
				})
				params, _, _ := unstructured.NestedMap(spec, "postgresql", "parameters")
				if params["ssl_min_protocol_version"] != "TLSv1.2" {
					t.Errorf("declared %v: ssl_min_protocol_version = %v, want TLSv1.2", declared, params["ssl_min_protocol_version"])
				}
				if params["ssl_max_protocol_version"] != "TLSv1.3" {
					t.Errorf("declared %v: ssl_max_protocol_version = %v, want TLSv1.3", declared, params["ssl_max_protocol_version"])
				}
				if params["ssl_ciphers"] != wantCiphers {
					t.Errorf("declared %v: ssl_ciphers = %v, want %q", declared, params["ssl_ciphers"], wantCiphers)
				}
				for name := range params {
					lower := strings.ToLower(strings.TrimSpace(name))
					if postgresTLSParameter(lower) && name != lower {
						t.Errorf("declared %v: legacy spelling %q leaked into postgresql.parameters", declared, name)
					}
				}
				if declared == nil {
					baseline = params
					continue
				}
				want := maps.Clone(baseline)
				if wm := declared["work_mem"]; wm != "" {
					want["work_mem"] = wm
				}
				if !reflect.DeepEqual(params, want) {
					t.Errorf("declared %v: postgresql.parameters = %v, want %v", declared, params, want)
				}
			}
		})
	}

	// Read replica cluster inherits the primary's exact TLS floor, ceiling, and suites.
	baseSpec := cnpgClusterSpec(clusterParams{
		plan:      plan,
		storageGB: 10,
		version:   "18",
		dbname:    "app",
		owner:     "app",
	})
	baseParams, _, _ := unstructured.NestedMap(baseSpec, "postgresql", "parameters")
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: replicaDB, Namespace: "tea-a"},
		Spec: appv1alpha1.DatabaseSpec{
			Plan:         "basic-1gb",
			Public:       true,
			Pooler:       true,
			ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "a"}},
		},
	}
	replicaSpec := readReplicaClusterSpec(db, "a", baseSpec, readReplicaPublicNames(db, "db.example", "a"))
	replicaParams, _, _ := unstructured.NestedMap(replicaSpec, "postgresql", "parameters")
	if !reflect.DeepEqual(replicaParams, baseParams) {
		t.Errorf("replica postgresql.parameters = %v, want primary's %v", replicaParams, baseParams)
	}
	if replicaParams["ssl_min_protocol_version"] != "TLSv1.2" ||
		replicaParams["ssl_max_protocol_version"] != "TLSv1.3" ||
		replicaParams["ssl_ciphers"] != wantCiphers {
		t.Errorf("replica TLS params = (%v, %v, %v)", replicaParams["ssl_min_protocol_version"], replicaParams["ssl_max_protocol_version"], replicaParams["ssl_ciphers"])
	}

	// Primary and replica Poolers project client_tls_ciphers and omit client_tls_protocols.
	for _, cluster := range []string{db.Name, appv1alpha1.ReadReplicaClusterName(db.Name, "a")} {
		poolParams, _, _ := unstructured.NestedMap(poolerSpec(cluster, plan), "pgbouncer", "parameters")
		if poolParams["client_tls_ciphers"] != wantCiphers {
			t.Errorf("pooler %s client_tls_ciphers = %v, want %q", cluster, poolParams["client_tls_ciphers"], wantCiphers)
		}
		if _, has := poolParams["client_tls_protocols"]; has {
			t.Errorf("pooler %s sets client_tls_protocols, which CNPG v1.30.1 rejects", cluster)
		}
	}
}
