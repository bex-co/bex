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

package v1alpha1

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"

	"k8s.io/apimachinery/pkg/util/validation"
)

// Each named read replica of a Database is its own one-instance CNPG replica
// cluster, with its own Service and its own PgBouncer, as each Render replica
// has its own instance, URLs and pool (w6/m467, ADR009 § Per-replica readers
// and pools). Both sides of the Database CR boundary derive these names: the
// operator creates the objects, pg-sni-proxy routes to them, and bex-api finds
// a replica's Pods, logs and metrics by its cluster name. Each takes the
// replica's key (DatabaseReadReplica.IDKey), not its display name, so a
// rename moves none of them (w6/m1160).

const (
	readReplicaClusterInfix = "-r-"
	// nameDigestBytes of sha256 name a replica cluster (and a logical
	// subscription's objects): 10 hex.
	nameDigestBytes = 5
)

// ReadReplicaClusterName is a replica's CNPG Cluster, "<db>-r-<the first 10 hex
// of sha256(key)>". CNPG caps a Cluster name at 50 characters and the replica
// id "<db>-ro-<key>" reaches 63, so the cluster carries a digest of the key.
// Its Pods are "<cluster>-<n>".
func ReadReplicaClusterName(db, key string) string {
	return db + readReplicaClusterInfix + nameDigest(key)
}

// ClusterDatabase is the Database a CNPG cluster of bex's serves: a primary's
// cluster is named after it, and a read replica's adds "-r-<digest>"
// (ReadReplicaClusterName). It lets the operator find the Database of a Pod
// that carries only its cluster's name, such as a replica's PgBouncer.
func ClusterDatabase(cluster string) string {
	i := strings.LastIndex(cluster, readReplicaClusterInfix)
	if i <= 0 {
		return cluster
	}
	digest := cluster[i+len(readReplicaClusterInfix):]
	if len(digest) != 2*nameDigestBytes || strings.Trim(digest, "0123456789abcdef") != "" {
		return cluster
	}
	return cluster[:i]
}

// DatabaseClustersPattern is an unanchored regexp (RE2, as PromQL and LogQL
// read it) for every CNPG cluster of a Database: the primary's, named after
// it, and each read replica's, removed ones included, so a replica's history
// stays.
func DatabaseClustersPattern(db string) string {
	return fmt.Sprintf("%s(%s[0-9a-f]{%d})?", regexp.QuoteMeta(db), readReplicaClusterInfix, 2*nameDigestBytes)
}

// ReadReplicaIDInfix joins a Database's id and a replica's key into the
// replica's id.
const ReadReplicaIDInfix = "-ro-"

// ReadReplicaID is a replica's public id, "<db>-ro-<key>" (w5/066): bex-api
// reads the replica's metrics by it, and pg-sni-proxy meters the replica's
// public egress under it (w6/261). Unlike its Service's name it keeps the
// key as declared, a legacy name that cannot form a DNS label included.
func ReadReplicaID(db, key string) string {
	return db + ReadReplicaIDInfix + key
}

// ReadReplicaServiceName is a replica's direct Service, "<db>-ro-<key>": its
// internal host, and its public SNI label under BEX_DB_DOMAIN.
func ReadReplicaServiceName(db, key string) string {
	return readReplicaLabel(db, "ro", key)
}

// ReadReplicaPoolerName is a replica's PgBouncer, the CNPG Pooler and its
// Service "<db>-rp-<key>": its pooled internal host, and its pooled public SNI
// label. "-rp-" is as long as "-ro-", so every key admission accepts fits one
// DNS label.
func ReadReplicaPoolerName(db, key string) string {
	return readReplicaLabel(db, "rp", key)
}

// DatabasePoolerName is a Database's own PgBouncer, the CNPG Pooler and its
// Service "<db>-pooler" fronting its primary.
func DatabasePoolerName(db string) string { return db + "-pooler" }

// readReplicaLabel is "<db>-<kind>-<key>", or the key's digest in place of a
// key that cannot form a DNS label: admission has refused one since
// 2026-10-19 (w5/m138), but a replica declared before keeps its name as its
// key.
func readReplicaLabel(db, kind, key string) string {
	if label := db + "-" + kind + "-" + key; len(validation.IsDNS1035Label(label)) == 0 {
		return label
	}
	return db + "-" + kind + "-" + nameDigest(key)
}

func nameDigest(replica string) string {
	sum := sha256.Sum256([]byte(replica))
	return hex.EncodeToString(sum[:nameDigestBytes])
}
