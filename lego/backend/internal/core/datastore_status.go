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

package core

import (
	"fmt"
	"slices"
	"strings"

	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Render's databaseStatus values a managed datastore (Postgres or Key Value,
// which reuses the enum) moves through around readiness. The operators reuse
// one not-ready phase for a first provision and for every later restart, so the
// two helpers below recover the distinction from status they already persist
// (w4/m137).
const (
	DatastoreAvailable     = "available"
	DatastoreCreating      = "creating"
	DatastoreConfigRestart = "config_restart"
	// A point-in-time recovery's new Postgres reads recovery_in_progress
	// while its backup is restored, then creating and available, and
	// recovery_failed when the restore fails (w6/m731).
	DatastoreRecoveryInProgress = "recovery_in_progress"
	DatastoreRecoveryFailed     = "recovery_failed"
)

// DatastoreReadyStatus is the status of a datastore whose phase is Ready. The
// phase alone can be stale: resuming a suspended store leaves the suspended
// Ready in place until the controller observes the new generation, and a
// config change is live in spec before the pod restarts. So it is `available`
// only when the Ready condition is true, not the suspended placeholder, and
// current for the object's generation. Otherwise the store is restarting onto
// a spec it has not yet served. A store without a Ready condition trusts its
// phase.
func DatastoreReadyStatus(conditions []metav1.Condition, generation int64) string {
	ready := meta.FindStatusCondition(conditions, appv1alpha1.ConditionReady)
	if ready == nil ||
		(ready.Status == metav1.ConditionTrue &&
			ready.Reason != appv1alpha1.ReasonSuspended &&
			ready.ObservedGeneration >= generation) {
		return DatastoreAvailable
	}
	return DatastoreConfigRestart
}

// DatastoreNotReadyStatus is the status of a datastore that is neither Ready
// nor Failed: `creating` until it has served once, then `config_restart`.
func DatastoreNotReadyStatus(servedBefore bool) string {
	if servedBefore {
		return DatastoreConfigRestart
	}
	return DatastoreCreating
}

// DatastoreStatusReason explains an unavailable datastore from its Ready
// condition: a fixed sentence from sentences, keyed by the condition's reason,
// and that reason as the code a client translates (w5/079, w5/m129). The
// condition's own message can carry raw API-server text, so it is never
// published, except StorageShrinkRejected's, which the operator authors from
// the sizes alone. noun names the datastore in the fallback sentences.
func DatastoreStatusReason(conditions []metav1.Condition, noun string, sentences map[string]string) (sentence, code string) {
	c := meta.FindStatusCondition(conditions, appv1alpha1.ConditionReady)
	if c == nil || c.Status == metav1.ConditionTrue {
		return fmt.Sprintf("The %s failed to reconcile.", noun), ""
	}
	if c.Reason == appv1alpha1.ReasonStorageShrinkRejected {
		return c.Message, c.Reason
	}
	if sentence, ok := sentences[c.Reason]; ok {
		return sentence, c.Reason
	}
	return fmt.Sprintf("The %s failed to reconcile (%s).", noun, c.Reason), c.Reason
}

// externalCertificate values (bex extension, w4/m357): the certificate a
// public Postgres or Key Value's external endpoint presents, on the REST,
// GraphQL and MCP reads and on connection info. Absent when there is no
// external endpoint, or no publicly trusted certificate is managed for it
// (a local or dev cluster without a public issuer).
const (
	// ExternalCertificatePubliclyTrusted: system roots verify it; a copied
	// external URL connects from any stock client, as on Render.
	ExternalCertificatePubliclyTrusted = "publiclyTrusted"
	// ExternalCertificatePending: still being issued. A Postgres serves its
	// private CA meanwhile; a Key Value's external endpoint is not open yet.
	ExternalCertificatePending = "pending"
	// ExternalCertificateFailed: the last issuance attempt failed; cert-manager
	// retries it with backoff. externalCertificateReason says why.
	ExternalCertificateFailed = "failed"
)

// PublicCertificateState reads a public datastore's externalCertificate from
// its PublicCertificateReady condition. trusted is the operator's own proof
// that the endpoint serves a certificate clients accept (a Database's
// status.externalCertificate, a Key Value's open TLS listener unless its
// condition says the certificate expired), which wins over the condition:
// Issued alone is not yet served. reason is a fixed sentence, never the
// condition's message, which carries the raw ACME error.
func PublicCertificateState(conditions []metav1.Condition, trusted bool) (state, reason string) {
	if trusted {
		return ExternalCertificatePubliclyTrusted, ""
	}
	c := meta.FindStatusCondition(conditions, appv1alpha1.ConditionPublicCertificateReady)
	switch {
	case c == nil || !slices.Contains(appv1alpha1.PublicCertificateFailedReasons, c.Reason):
		return ExternalCertificatePending, ""
	case c.Reason == appv1alpha1.ReasonPublicCertificateRateLimited:
		return ExternalCertificateFailed, "The certificate authority's issuance rate limit was reached. Issuance is retried automatically."
	default:
		return ExternalCertificateFailed, "Issuing the certificate failed. Issuance is retried automatically."
	}
}

// IsDatastoreResource reports whether a Render resource id names a managed
// datastore (Postgres dpg-, one of its read replicas "<dpg- id>-ro-<key>",
// or Key Value red-) rather than a service. It is the one predicate for this
// question: the metrics and logs surfaces shared copies that could drift when
// a family is added, so both delegate here. Both read a replica by its own id
// (w6/m871, w6/m1158).
func IsDatastoreResource(resource string) bool {
	if _, _, replica := SplitReadReplicaID(resource); replica {
		return true
	}
	kind, _ := ids.KindOf(resource)
	return kind == ids.Postgres || kind == ids.KeyValue
}

// ReadReplicaID is the stable public id of the read replica keyed key of the
// Postgres primaryID, "<primary>-ro-<key>" (w5/066): derived, not a
// separately minted dpg- id. A replica's key is its name unless a rename
// kept its former one (appv1alpha1.DatabaseReadReplica.IDKey, w6/m1160), so
// the id outlives a rename. pg-sni-proxy meters the replica's egress under
// it (appv1alpha1.ReadReplicaID, w6/261).
func ReadReplicaID(primaryID, key string) string {
	return appv1alpha1.ReadReplicaID(primaryID, key)
}

// ReadReplicaIndex is the index in d.Spec.ReadReplicas of the replica keyed
// key, or -1.
func ReadReplicaIndex(d *appv1alpha1.Database, key string) int {
	return slices.IndexFunc(d.Spec.ReadReplicas, func(r appv1alpha1.DatabaseReadReplica) bool { return r.IDKey() == key })
}

// ReadReplicaByKey is the read replica d declares under key.
func ReadReplicaByKey(d *appv1alpha1.Database, key string) (appv1alpha1.DatabaseReadReplica, bool) {
	i := ReadReplicaIndex(d, key)
	if i < 0 {
		return appv1alpha1.DatabaseReadReplica{}, false
	}
	return d.Spec.ReadReplicas[i], true
}

// ReadReplicaStatus is the status entry the operator reports for d's read
// replica keyed key, which it names by the key; nil until it has reported
// one.
func ReadReplicaStatus(d *appv1alpha1.Database, key string) *appv1alpha1.DatabaseReadReplicaStatus {
	for i := range d.Status.ReadReplicaStatuses {
		if d.Status.ReadReplicaStatuses[i].Name == key {
			return &d.Status.ReadReplicaStatuses[i]
		}
	}
	return nil
}

// HasReadReplica reports whether d declares a read replica keyed key.
func HasReadReplica(d *appv1alpha1.Database, key string) bool {
	_, ok := ReadReplicaByKey(d, key)
	return ok
}

// SplitReadReplicaID is ReadReplicaID's inverse for a Postgres's dpg- id: ok
// is false for any id that is not "<dpg- id>-ro-<key>". A dpg- id holds no
// "-ro-" of its own, so the first one ends it (w6/m871).
func SplitReadReplicaID(id string) (primaryID, key string, ok bool) {
	primaryID, key, found := strings.Cut(id, appv1alpha1.ReadReplicaIDInfix)
	if kind, _ := ids.KindOf(primaryID); !found || kind != ids.Postgres || key == "" {
		return "", "", false
	}
	return primaryID, key, true
}
