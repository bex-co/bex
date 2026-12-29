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
	"slices"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The operator tests that a new WAL archive is empty itself, with one listing
// under the archive's own prefix, and turns Barman's test off
// (annotationSkipArchiveCheck). Barman's asks for the whole bucket first
// (HeadBucket), which a workspace's key need not be allowed (ADR050 §3).
// Archiving into an archive that holds another cluster's WAL would mix two
// histories, so an occupied one is refused.
const (
	// annotationSkipArchiveCheck is CloudNativePG's switch for Barman's test
	// (barman-cloud-check-wal-archive), which the Barman Cloud plugin runs at
	// a new cluster's first WAL and at the end of a restore.
	annotationSkipArchiveCheck = "cnpg.io/skipEmptyWalArchiveCheck"
	skipArchiveCheckEnabled    = "enabled"
	// annotationBackupArchives lists the archives a Cluster may write to
	// without a test, written with the change that first names each one. A
	// failed major upgrade leaves its target here, so a retry is not refused
	// for the WAL the old primary archived there as it shut down.
	annotationBackupArchives = "app.bex.co/backup-archives"
	// archiveListTimeout bounds one listing, which a reconcile waits for.
	archiveListTimeout = 10 * time.Second
)

// clusterArchive is the archive the Cluster's spec sends WAL to through the
// Barman Cloud plugin, "" when it archives nothing.
func clusterArchive(cluster *unstructured.Unstructured) string {
	plugins, _, _ := unstructured.NestedSlice(cluster.Object, "spec", "plugins")
	for _, plugin := range plugins {
		if p, ok := plugin.(map[string]any); ok && p["name"] == barmanCloudPluginName && p["isWALArchiver"] == true {
			serverName, _, _ := unstructured.NestedString(p, "parameters", "serverName")
			return cmp.Or(serverName, cluster.GetName())
		}
	}
	return ""
}

// recordedArchives are the archives annotationBackupArchives lists.
func recordedArchives(cluster *unstructured.Unstructured) []string {
	return strings.Fields(cluster.GetAnnotations()[annotationBackupArchives])
}

// ownsArchive reports whether the WAL in serverName is the live Cluster's own,
// so it is not tested. A Cluster still to be created owns none, whatever the
// Database's status says: WAL there is an earlier Cluster's.
func ownsArchive(db *appv1alpha1.Database, live *unstructured.Unstructured, serverName string) bool {
	return live.GetResourceVersion() != "" &&
		(serverName == clusterArchive(live) || serverName == db.Status.BackupServerName ||
			slices.Contains(recordedArchives(live), serverName))
}

// settleArchiveCheck turns Barman's test off on a Cluster that has its new spec
// and records the archive that spec names. previous is the archive the Cluster
// had before. One it already had and no operator recorded keeps Barman's test
// until CloudNativePG reports that it archives, since nothing else has tested
// it.
func settleArchiveCheck(cluster *unstructured.Unstructured, previous string) {
	archive, recorded := clusterArchive(cluster), recordedArchives(cluster)
	if archive != "" && !slices.Contains(recorded, archive) {
		if archive == previous && continuousArchiving(cluster)["status"] != string(metav1.ConditionTrue) {
			return
		}
		cluster.SetAnnotations(withEntry(cluster.GetAnnotations(), annotationBackupArchives, strings.Join(append(recorded, archive), " ")))
	}
	cluster.SetAnnotations(withEntry(cluster.GetAnnotations(), annotationSkipArchiveCheck, skipArchiveCheckEnabled))
}

// continuousArchiving is the Cluster's ContinuousArchiving condition, nil until
// CloudNativePG reports one.
func continuousArchiving(cluster *unstructured.Unstructured) map[string]any {
	conditions, _, _ := unstructured.NestedSlice(cluster.Object, "status", "conditions")
	for _, raw := range conditions {
		if condition, ok := raw.(map[string]any); ok && condition["type"] == "ContinuousArchiving" {
			return condition
		}
	}
	return nil
}

// testArchive tests the archive the Database is about to start on, unless it is
// its Cluster's own: before the Cluster is created, starts to archive or moves
// to a major upgrade's archive. An error with a reason is a refusal, and the
// reason the Database fails with. One without is a test that could not be made,
// which never passes for an empty archive.
func (r *DatabaseReconciler) testArchive(ctx context.Context, db *appv1alpha1.Database, live *unstructured.Unstructured, intent databaseBackupIntent) (reason string, err error) {
	archive := intent.targetServerName
	if ownsArchive(db, live, archive) {
		return "", nil
	}
	occupied, err := r.archiveHoldsWAL(ctx, db.Namespace, archive)
	if err != nil {
		return "", fmt.Errorf("testing that the backup archive %s is empty: %w", archive, err)
	}
	if !occupied {
		return "", nil
	}
	reason = appv1alpha1.ReasonBackupStoreUnavailable
	if live.GetResourceVersion() != "" && archive != intent.currentServerName {
		reason = appv1alpha1.ReasonMajorVersionUpgradeFailed
	}
	return reason, fmt.Errorf("the backup archive %s already holds WAL and is not recorded as this database's, so nothing is archived there", archive)
}

// failBackups fails the Database for prepareBackups' reason. A refused upgrade
// is settled as any failed one: the database returns to the version it runs.
func (r *DatabaseReconciler) failBackups(ctx context.Context, db *appv1alpha1.Database, reason string, err error) (ctrl.Result, error) {
	if reason == appv1alpha1.ReasonMajorVersionUpgradeFailed {
		return r.settleMajorUpgradeFailed(ctx, db, err.Error())
	}
	return r.dbFail(ctx, db, reason, err)
}

// archiveHoldsWAL reports whether serverName's archive holds any WAL, read with
// the backup key in namespace, the one the Cluster archives with.
func (r *DatabaseReconciler) archiveHoldsWAL(ctx context.Context, namespace, serverName string) (bool, error) {
	var key corev1.Secret
	if err := r.secretClient().Get(ctx, client.ObjectKey{Namespace: namespace, Name: r.Backup.S3Secret}, &key); err != nil {
		return false, err
	}
	if !holdsS3Key(&key) {
		return false, fmt.Errorf("the Secret %s holds no key", key.Name)
	}
	wals := strings.TrimRight(r.Backup.DestinationPath, "/") + "/" + serverName + "/wals/"
	bucket, prefix, _ := strings.Cut(strings.TrimPrefix(wals, "s3://"), "/")
	store := s3.New(s3.Options{
		// What the export Jobs sign with; signing needs one even where the
		// store ignores it.
		Region: cmp.Or(string(key.Data["AWS_REGION"]), string(key.Data["AWS_DEFAULT_REGION"]), "us-east-1"),
		// Path-style: no S3-compatible store bex targets needs the bucket in
		// the host name.
		BaseEndpoint: &r.Backup.EndpointURL, UsePathStyle: true, HTTPClient: r.s3HTTP,
		Credentials: credentials.NewStaticCredentialsProvider(string(key.Data[backupAccessKey]), string(key.Data[backupSecretKey]), ""),
	})
	ctx, cancel := context.WithTimeout(ctx, archiveListTimeout)
	defer cancel()
	page, err := store.ListObjectsV2(ctx, &s3.ListObjectsV2Input{Bucket: &bucket, Prefix: &prefix, MaxKeys: aws.Int32(1)})
	if refusal, ok := errors.AsType[smithy.APIError](err); ok {
		// Without the request id, which would make the condition that shows
		// this a new one on every retry.
		return false, fmt.Errorf("list %s: %s: %s", prefix, refusal.ErrorCode(), refusal.ErrorMessage())
	}
	if err != nil {
		return false, fmt.Errorf("list %s: %w", prefix, err)
	}
	return len(page.Contents) > 0, nil
}
