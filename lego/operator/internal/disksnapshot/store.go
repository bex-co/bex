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

package disksnapshot

import (
	"context"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/feature/s3/transfermanager"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Store is the S3-compatible object store snapshots live in. It is the same
// bucket contract the KeyValue backups use (BackupStore), reached with an
// in-process client rather than the AWS CLI: the encrypted stream is produced
// and uploaded by one process, so the plaintext never lands on a disk or
// crosses a container boundary on its way out.
type Store struct {
	Endpoint string
	Bucket   string
	Prefix   string
	Region   string
	// Credentials signs the requests. Nil is the process's own environment,
	// where a Job's credential Secret puts them.
	Credentials aws.CredentialsProvider
	// Upload sizes the multipart upload of a snapshot. The zero value is the
	// uploader's defaults, which cap a snapshot near 78 GiB (see PlanUpload).
	Upload UploadPlan
}

// The uploader's defaults, which every disk up to about 78 GiB has used, and the
// constants PlanUpload sizes a bigger disk's upload from.
const (
	defaultPartSize          = int64(8) << 20
	defaultUploadConcurrency = 5
	// maxPlannedParts leaves a tenth of S3's 10,000-part limit unused, so a
	// stream a little longer than estimated still fits.
	maxPlannedParts = 9000
	// streamOverheadPercent is what a snapshot stream can exceed the volume by:
	// tar headers, gzip on data that does not compress, and age's per-chunk tags.
	streamOverheadPercent = 110
	// uploadBufferBudget is what the uploader may hold in memory (concurrency
	// times the part size) before it gives up concurrency for part size.
	uploadBufferBudget = int64(256) << 20
	// maxPartSize is S3's limit on one part.
	maxPartSize = int64(5) << 30
)

// UploadPlan sizes a snapshot's multipart upload: the part size and how many
// parts upload at once. The zero value leaves both to the uploader's defaults.
type UploadPlan struct {
	PartSize    int64
	Concurrency int
}

// PlanUpload sizes the upload of a snapshot of a volume of capacityGB. A snapshot
// is one stream whose length is unknown until its last byte, so the uploader
// cannot size its parts from the object; with its default 8 MiB parts and S3's
// limit of 10,000, a stream past about 78 GiB fails and the disk never snapshots.
// The volume's capacity bounds the stream, so the part size is that bound over
// the part limit, rounded up to a whole MiB, and the concurrency falls as the
// parts grow to keep what the uploader buffers near uploadBufferBudget. A disk
// of an unknown size gets the defaults.
func PlanUpload(capacityGB int64) UploadPlan {
	plan := UploadPlan{PartSize: defaultPartSize, Concurrency: defaultUploadConcurrency}
	if capacityGB <= 0 {
		return plan
	}
	stream := capacityGB << 30 * streamOverheadPercent / 100
	if need := (stream + maxPlannedParts - 1) / maxPlannedParts; need > plan.PartSize {
		const mib = int64(1) << 20
		plan.PartSize = min((need+mib-1)/mib*mib, maxPartSize)
	}
	plan.Concurrency = int(max(1, min(defaultUploadConcurrency, uploadBufferBudget/plan.PartSize)))
	return plan
}

// BufferBytes is the most memory the uploader holds for the plan's parts.
func (p UploadPlan) BufferBytes() int64 { return int64(p.Concurrency) * p.PartSize }

// SnapshotSuffix is the object extension every snapshot carries. It names the
// whole pipeline, so an operator listing the bucket can tell what a byte stream
// is without opening it — and so the retention sweep can never match an object
// some other system put in the same prefix.
const SnapshotSuffix = ".tar.gz.age"

// Object is one stored snapshot.
type Object struct {
	Key       string
	CreatedAt time.Time
	Size      int64
}

func (s Store) client(ctx context.Context) (*s3.Client, error) {
	cfg, err := config.LoadDefaultConfig(ctx, config.WithRegion(s.region()))
	if err != nil {
		return nil, fmt.Errorf("load aws config: %w", err)
	}
	return s3.NewFromConfig(cfg, func(o *s3.Options) {
		if s.Credentials != nil {
			o.Credentials = s.Credentials
		}
		if s.Endpoint != "" {
			o.BaseEndpoint = aws.String(s.Endpoint)
		}
		// Path-style addressing: the bucket is a path segment, not a hostname
		// label. Every S3-compatible store bex targets (Hetzner, Wasabi, MinIO)
		// needs this, and bucket names with dots break virtual-host TLS anyway.
		o.UsePathStyle = true
	}), nil
}

func (s Store) region() string {
	if s.Region != "" {
		return s.Region
	}
	// Signing needs a region even where the store ignores it.
	return "us-east-1"
}

// Put streams body to key. The upload manager splits it into parts as it
// reads, so a 10 TB volume never has to be sized, buffered, or staged first —
// the length is not known until the last byte of the tar has been produced.
func (s Store) Put(ctx context.Context, key string, body io.Reader) error {
	client, err := s.client(ctx)
	if err != nil {
		return err
	}
	uploader := transfermanager.New(client, func(o *transfermanager.Options) {
		if s.Upload.PartSize > 0 {
			o.PartSizeBytes = s.Upload.PartSize
		}
		if s.Upload.Concurrency > 0 {
			o.Concurrency = s.Upload.Concurrency
		}
	})
	if _, err := uploader.UploadObject(ctx, &transfermanager.UploadObjectInput{
		Bucket: aws.String(s.Bucket),
		Key:    aws.String(s.join(key)),
		Body:   body,
	}); err != nil {
		return fmt.Errorf("upload %s: %w", key, err)
	}
	return nil
}

// Get opens key for reading. The caller closes it.
func (s Store) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	client, err := s.client(ctx)
	if err != nil {
		return nil, err
	}
	out, err := client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.Bucket),
		Key:    aws.String(s.join(key)),
	})
	if err != nil {
		return nil, fmt.Errorf("get %s: %w", key, err)
	}
	return out.Body, nil
}

// List returns the snapshots under prefix, oldest first.
func (s Store) List(ctx context.Context, prefix string) ([]Object, error) {
	client, err := s.client(ctx)
	if err != nil {
		return nil, err
	}
	var out []Object
	pages := s3.NewListObjectsV2Paginator(client, &s3.ListObjectsV2Input{
		Bucket: aws.String(s.Bucket),
		Prefix: aws.String(s.join(prefix)),
	})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("list %s: %w", prefix, err)
		}
		for _, item := range page.Contents {
			key := aws.ToString(item.Key)
			if !strings.HasSuffix(key, SnapshotSuffix) {
				continue
			}
			out = append(out, Object{
				Key:       strings.TrimPrefix(key, s.join("")),
				CreatedAt: aws.ToTime(item.LastModified),
				Size:      aws.ToInt64(item.Size),
			})
		}
	}
	// Sort by key, not by LastModified: the key carries the snapshot's own
	// timestamp, so it stays stable if an object is ever re-uploaded, and the
	// retention sweep must never be re-ordered by a touch.
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

// Delete removes one object. A missing object is not an error: retention and
// purge are both idempotent sweeps that may race a previous run.
func (s Store) Delete(ctx context.Context, key string) error {
	client, err := s.client(ctx)
	if err != nil {
		return err
	}
	if _, err := client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(s.Bucket),
		Key:    aws.String(s.join(key)),
	}); err != nil {
		return fmt.Errorf("delete %s: %w", key, err)
	}
	return nil
}

// Prune deletes the oldest snapshots under prefix until retain remain — the
// 7-day retention Render documents. It returns what it deleted.
func (s Store) Prune(ctx context.Context, prefix string, retain int) ([]string, error) {
	if retain < 1 {
		return nil, fmt.Errorf("retain must be at least 1, got %d", retain)
	}
	objects, err := s.List(ctx, prefix)
	if err != nil {
		return nil, err
	}
	if len(objects) <= retain {
		return nil, nil
	}
	var deleted []string
	for _, obj := range objects[:len(objects)-retain] {
		if err := s.Delete(ctx, obj.Key); err != nil {
			return deleted, err
		}
		deleted = append(deleted, obj.Key)
	}
	return deleted, nil
}

// PurgeAll removes every snapshot under prefix — what a deleted disk's
// snapshots get, so a detached volume stops costing storage and stops holding
// tenant data nobody can reach any more.
func (s Store) PurgeAll(ctx context.Context, prefix string) (int, error) {
	objects, err := s.List(ctx, prefix)
	if err != nil {
		return 0, err
	}
	for i, obj := range objects {
		if err := s.Delete(ctx, obj.Key); err != nil {
			return i, err
		}
	}
	// A deleted disk keeps nothing behind, its failure record included. A
	// successful delete response alone is not proof that the prefix is empty.
	if err := s.ClearFailures(ctx, prefix); err != nil {
		return len(objects), err
	}
	client, err := s.client(ctx)
	if err != nil {
		return len(objects), err
	}
	remaining, err := client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{
		Bucket: aws.String(s.Bucket), Prefix: aws.String(s.join(prefix)), MaxKeys: aws.Int32(1),
	})
	if err != nil {
		return len(objects), fmt.Errorf("verify empty snapshot prefix %s: %w", prefix, err)
	}
	if len(remaining.Contents) != 0 || aws.ToInt32(remaining.KeyCount) != 0 || aws.ToBool(remaining.IsTruncated) {
		return len(objects), fmt.Errorf("snapshot prefix %s is not empty after purge", prefix)
	}
	return len(objects), nil
}

func (s Store) join(key string) string {
	prefix := strings.Trim(s.Prefix, "/")
	key = strings.TrimPrefix(key, "/")
	if prefix == "" {
		return key
	}
	if key == "" {
		return prefix + "/"
	}
	return prefix + "/" + key
}

// DiskPrefix is where one disk's snapshots live: a path segment per workspace
// and per disk, so a listing is naturally scoped and a purge cannot reach
// another tenant's objects by prefix collision.
func DiskPrefix(workspaceID, diskID string) string {
	return strings.Trim(workspaceID, "/") + "/" + strings.Trim(diskID, "/") + "/"
}

// SnapshotKey names a snapshot taken at t. RFC3339 in UTC sorts lexically in
// time order, which is what lets List/Prune work on names alone.
func SnapshotKey(prefix string, t time.Time) string {
	return prefix + t.UTC().Format("2006-01-02T15:04:05Z") + SnapshotSuffix
}

// Failure stages and record naming are the shared contract in lego/types
// (DiskSnapshotFailure*), so bex-api reads exactly what the Job writes.
const (
	FailureRead         = appv1alpha1.DiskSnapshotFailureRead
	FailureUpload       = appv1alpha1.DiskSnapshotFailureUpload
	FailureConfig       = appv1alpha1.DiskSnapshotFailureConfig
	FailureRecordPrefix = appv1alpha1.DiskSnapshotFailureRecordPrefix
)

var failureStages = []string{FailureRead, FailureUpload, FailureConfig}

// RecordFailure records that the disk's latest backup stopped at stage. The
// new record is written first and stale stages removed after, best-effort, so
// a failed delete can never hide the current failure; readers take the newest.
func (s Store) RecordFailure(ctx context.Context, prefix, stage string) error {
	if err := s.Put(ctx, prefix+FailureRecordPrefix+stage, strings.NewReader("")); err != nil {
		return err
	}
	for _, other := range failureStages {
		if other != stage {
			_ = s.Delete(ctx, prefix+FailureRecordPrefix+other)
		}
	}
	return nil
}

// ClearFailures removes the disk's failure record, if any: a snapshot has
// since succeeded, or the disk is being purged.
func (s Store) ClearFailures(ctx context.Context, prefix string) error {
	for _, stage := range failureStages {
		if err := s.Delete(ctx, prefix+FailureRecordPrefix+stage); err != nil {
			return err
		}
	}
	return nil
}
