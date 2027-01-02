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

package objectstorage

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// The object operations only the S3 surface needs (ADR112 D3): a ranged and
// conditional read, a server-side copy and a batch delete.

// ErrCopyAcrossRegions refuses a copy whose two buckets are in different regions: v1
// copies inside one Wasabi bucket (ADR112 D3, D10).
var ErrCopyAcrossRegions = errors.New("copying between regions is not implemented")

// ObjectOpen says how an opened read answers: the whole object or a range of it.
type ObjectOpen struct {
	// ContentRange is "bytes a-b/size" for a partial answer, "" for the whole object.
	ContentRange string
	// ETag and LastModified name the version judged or opened, so a 304 answer
	// carries the validators its 200 would have, as a HEAD 304 does.
	ETag         string
	LastModified time.Time
}

// OpenObjectWith opens key of bucket b with the caller's range and conditions, taking
// a stream slot that Close gives back. A condition that holds the object back is
// ErrNotModified or ErrPreconditionFailed, and a range past its end
// ErrRangeNotSatisfiable. Wasabi answers a presigned Range past the end with the whole
// object and a 200 (ADR112 § Not verified), so a 200 to a ranged read is checked
// against the object's size here: a resume at bytes=<size>- would otherwise download
// everything again.
func (s *Service) OpenObjectWith(ctx context.Context, workspaceID string, b store.ObjectBucket, key string, opts GetOptions) (*ObjectReader, ObjectOpen, error) {
	st, wasabiKey, err := s.locate(workspaceID, b, key)
	if err != nil {
		return nil, ObjectOpen{}, err
	}
	if err := s.CheckEgressBudget(ctx, workspaceID); err != nil {
		return nil, ObjectOpen{}, err
	}
	release, err := s.AcquireStream(workspaceID)
	if err != nil {
		return nil, ObjectOpen{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, s.streamDeadline)
	fail := func(open ObjectOpen, err error) (*ObjectReader, ObjectOpen, error) {
		cancel()
		release()
		return nil, open, err
	}
	// A conditional read is judged here, as a HEAD is, not by the store: Wasabi
	// refuses a weak, list, star or unquoted validator S3 takes (measured
	// 2027-01-01, #771), so handing the conditions to a GET split it from its
	// HEAD. Judge the version a HEAD names, then open that version pinned by
	// its ETag, as a copy pins its judged source; a source that changed under
	// the pin is judged again, so the answer is for the object the key holds.
	conditional := opts.hasConditions()
	send := opts
	for try := range copySourceTries {
		open := ObjectOpen{}
		if conditional {
			info, err := st.Head(ctx, wasabiKey)
			if err != nil {
				return fail(open, err)
			}
			open.ETag, open.LastModified = info.ETag, info.LastModified
			switch opts.ConditionStatus(info.ETag, info.LastModified) {
			case http.StatusNotModified:
				return fail(open, ErrNotModified)
			case http.StatusPreconditionFailed:
				return fail(open, ErrPreconditionFailed)
			}
			send = GetOptions{Range: opts.Range}
			if info.ETag != "" {
				send.IfMatch = info.ETag
			}
		}
		obj, err := st.GetObjectWith(ctx, wasabiKey, send)
		if conditional && send.IfMatch != "" && errors.Is(err, ErrPreconditionFailed) && try < copySourceTries-1 {
			continue
		}
		if err != nil {
			return fail(open, err)
		}
		if send.Range != "" && obj.ContentRange == "" && !RangeSatisfiable(send.Range, obj.Size) {
			_ = obj.Body.Close()
			open.ETag, open.LastModified = obj.ETag, obj.LastModified
			return fail(open, ErrRangeNotSatisfiable)
		}
		obj.ObjectInfo.Key = key
		return &ObjectReader{Info: obj.ObjectInfo, body: obj.Body, done: func(bytes int64) {
			cancel()
			release()
			s.RecordEgress(ctx, workspaceID, bytes)
		}}, ObjectOpen{ContentRange: obj.ContentRange, ETag: obj.ETag, LastModified: obj.LastModified}, nil
	}
	return fail(ObjectOpen{}, ErrPreconditionFailed)
}

// hasConditions reports whether opts carries any of the four conditional fields.
func (o GetOptions) hasConditions() bool {
	return o.IfMatch != "" || o.IfNoneMatch != "" || !o.IfModifiedSince.IsZero() || !o.IfUnmodifiedSince.IsZero()
}

// RangeSatisfiable reports whether an HTTP Range header can be answered for an object
// of size bytes: its first byte is inside the object. A header that is not a single
// byte range is one S3 ignores, so it is satisfiable (the whole object is served).
func RangeSatisfiable(header string, size int64) bool {
	spec, ok := strings.CutPrefix(strings.TrimSpace(header), "bytes=")
	if !ok || strings.Contains(spec, ",") {
		return true
	}
	from, to, found := strings.Cut(spec, "-")
	if !found {
		return true
	}
	if from == "" {
		n, err := strconv.ParseInt(to, 10, 64)
		return err != nil || (n > 0 && size > 0)
	}
	start, err := strconv.ParseInt(from, 10, 64)
	if err != nil {
		return true
	}
	if to != "" {
		if end, err := strconv.ParseInt(to, 10, 64); err == nil && end < start {
			return true // malformed: S3 ignores it
		}
	}
	return start < size
}

// copySourceTries is how often a copy is judged and sent while its source keeps changing.
const copySourceTries = 3

// copyJudged copies the version of a source that was judged, for CopyObject and
// UploadPartCopy: it reads the source with a HEAD, checks cond (the x-amz-copy-source-if-*
// conditions, which `aws s3 cp` sends to be sure the source did not change under a multipart
// copy) and hands what the HEAD said to copyOf, which gates that size and copies that version.
// When the source has changed by then, the new one is judged from the start, so the caller
// gets S3's answer for the object the key holds now. One that changes every time is
// ErrCopySourceChanged.
func copyJudged(ctx context.Context, st Store, srcKey string, cond GetOptions, copyOf func(src ObjectInfo) (CopyResult, error)) (CopyResult, error) {
	for range copySourceTries {
		src, err := st.Head(ctx, srcKey)
		if err != nil {
			return CopyResult{}, err
		}
		if cond.ConditionStatus(src.ETag, src.LastModified) != 0 {
			return CopyResult{}, ErrPreconditionFailed
		}
		if res, err := copyOf(src); !errors.Is(err, ErrCopySourceChanged) {
			return res, err
		}
	}
	return CopyResult{}, ErrCopySourceChanged
}

// CopyObject copies an object to another key, inside Wasabi (ADR112 D3): both buckets
// are bex buckets of the workspace in one region and the source is at most 5 GiB. It
// gates the write by the source's size and copies with the source's headers kept
// (replace nil) or replaced, if the source meets cond (copyJudged).
func (s *Service) CopyObject(ctx context.Context, workspaceID string, src store.ObjectBucket, srcKey string, dst store.ObjectBucket, dstKey string, replace *ObjectHeaders, cond GetOptions) (CopyResult, error) {
	if src.Region != dst.Region {
		return CopyResult{}, ErrCopyAcrossRegions
	}
	st, srcWasabi, err := s.locate(workspaceID, src, srcKey)
	if err != nil {
		return CopyResult{}, err
	}
	_, dstWasabi, err := s.locate(workspaceID, dst, dstKey)
	if err != nil {
		return CopyResult{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, s.streamDeadline)
	defer cancel()
	return copyJudged(ctx, st, srcWasabi, cond, func(src ObjectInfo) (CopyResult, error) {
		if err := CheckObjectSize(src.Size, MaxObjectBytesPresigned); err != nil {
			return CopyResult{}, err
		}
		releaseGate, err := s.GateAndReserve(ctx, workspaceID, Region(dst.Region), src.Size)
		if err != nil {
			return CopyResult{}, err
		}
		defer releaseGate()
		if err := s.repo.CheckObjectBucketWritable(ctx, workspaceID, dst.ID); err != nil {
			return CopyResult{}, bucketWriteError(err)
		}
		res, err := st.Copy(ctx, src, dstWasabi, replace)
		if err != nil {
			return CopyResult{}, err
		}
		s.RecordWrite(ctx, workspaceID, Region(dst.Region), src.Size)
		if err := s.confirmOrDiscard(ctx, workspaceID, dst, st, dstWasabi, dstKey, "copy"); err != nil {
			return CopyResult{}, err
		}
		return res, nil
	})
}

// DeleteFailure is a key a batch delete could not remove.
type DeleteFailure struct {
	Key     string
	Invalid bool // the key is not one bex stores (ADR112 D7)
}

// DeleteObjects removes up to ListMaxLimit keys of bucket b in one request and
// reports the ones it could not remove. A key that was already gone is deleted, as
// on S3.
func (s *Service) DeleteObjects(ctx context.Context, workspaceID string, b store.ObjectBucket, keys []string) (deleted []string, failed []DeleteFailure, err error) {
	if len(keys) > ListMaxLimit {
		return nil, nil, fmt.Errorf("%w: at most %d keys", ErrInvalidKey, ListMaxLimit)
	}
	st, err := s.Store(Region(b.Region))
	if err != nil {
		return nil, nil, err
	}
	wasabi := make([]string, 0, len(keys))
	byWasabi := make(map[string]string, len(keys))
	for _, k := range keys {
		w, err := ObjectKey(workspaceID, b.ID, k)
		if err != nil {
			failed = append(failed, DeleteFailure{Key: k, Invalid: true})
			continue
		}
		wasabi = append(wasabi, w)
		byWasabi[w] = k
	}
	var gone []string
	if len(wasabi) > 0 {
		undone, delErr := st.DeleteKeys(ctx, wasabi)
		failedSet := map[string]bool{}
		for _, w := range undone {
			failedSet[w] = true
			failed = append(failed, DeleteFailure{Key: byWasabi[w]})
		}
		for _, w := range wasabi {
			if !failedSet[w] {
				gone = append(gone, byWasabi[w])
			}
		}
		if delErr != nil && len(undone) == 0 {
			return nil, nil, delErr
		}
	}
	return gone, failed, nil
}
