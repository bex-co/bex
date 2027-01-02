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

// ErrObjectChanging is a conditional read whose object was replaced each time it was about
// to be opened (getJudged).
var ErrObjectChanging = errors.New("the object changed each time it was about to be read")

// ObjectOpen says how an opened read answers: the whole object or a range of it.
type ObjectOpen struct {
	// ContentRange is "bytes a-b/size" for a partial answer, "" for the whole object.
	ContentRange string
	// ETag and LastModified name the object that ErrNotModified held back: a 304 carries them.
	ETag         string
	LastModified time.Time
	// Size is the object's size when ErrRangeNotSatisfiable held the answer
	// back: a 416 names it ("bytes */size"), as the public gateway answers.
	// SizeKnown is false when the object could not be named again after the
	// store answered 416 (it vanished in between), and no size is named then.
	Size      int64
	SizeKnown bool
}

// OpenObjectWith opens key of bucket b with the caller's range and conditions, taking
// a stream slot that Close gives back. A condition that holds the object back is
// ErrNotModified or ErrPreconditionFailed, as S3 answers it (getJudged), and a range past
// its end ErrRangeNotSatisfiable. Wasabi answers a presigned Range past the end with the whole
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
	obj, err := getJudged(ctx, st, wasabiKey, opts)
	if err != nil {
		cancel()
		release()
		open := ObjectOpen{ETag: obj.ETag, LastModified: obj.LastModified}
		if errors.Is(err, ErrRangeNotSatisfiable) && obj.SizeKnown {
			open.Size, open.SizeKnown = obj.Size, true
		}
		return nil, open, err
	}
	if opts.Range != "" && obj.ContentRange == "" && !RangeSatisfiable(opts.Range, obj.Size) {
		_ = obj.Body.Close()
		cancel()
		release()
		return nil, ObjectOpen{Size: obj.Size, SizeKnown: true}, ErrRangeNotSatisfiable
	}
	obj.ObjectInfo.Key = key
	return &ObjectReader{Info: obj.ObjectInfo, body: obj.Body, done: func(bytes int64) {
		cancel()
		release()
		s.RecordEgress(ctx, workspaceID, bytes)
	}}, ObjectOpen{ContentRange: obj.ContentRange}, nil
}

// getJudged opens an object if its conditions let it, as S3 judges them. Almost every read
// is one GET: Wasabi judges the conditions it answers as S3 does (StoreConditions), which
// include the If-Match that `aws s3 cp` and boto3 send with each part of a download. The rest
// (a list of tags, or a 412 condition beside a 304 one) is judged by a HEAD, and the version
// that was judged is opened. An object replaced in between is judged from the start.
func getJudged(ctx context.Context, st Store, key string, opts GetOptions) (ObjectBody, error) {
	if send, ok := opts.StoreConditions(); ok {
		obj, err := st.GetObjectWith(ctx, key, send)
		if errors.Is(err, ErrRangeNotSatisfiable) {
			// A 416 names no size, and the answer must ("bytes */size"): name
			// the object once more. Wasabi's presigned reads answer a range
			// past the end with the whole object instead, so this is the
			// store that answered 416 itself, not the common path.
			if info, herr := st.Head(ctx, key); herr == nil {
				obj, obj.SizeKnown = ObjectBody{ObjectInfo: info}, true
			}
		}
		return obj, err
	}
	for range copySourceTries {
		info, err := st.Head(ctx, key)
		if err != nil {
			return ObjectBody{}, err
		}
		switch opts.ConditionStatus(info.ETag, info.LastModified) {
		case http.StatusNotModified:
			return ObjectBody{ObjectInfo: info}, ErrNotModified
		case http.StatusPreconditionFailed:
			return ObjectBody{}, ErrPreconditionFailed
		}
		obj, err := st.GetObjectWith(ctx, key, GetOptions{Range: opts.Range, IfMatch: info.ETag})
		if errors.Is(err, ErrRangeNotSatisfiable) {
			return ObjectBody{ObjectInfo: info, SizeKnown: true}, err
		}
		if !errors.Is(err, ErrPreconditionFailed) {
			return obj, err
		}
	}
	return ObjectBody{}, ErrObjectChanging
}

// RangeSatisfiable reports whether an HTTP Range header can be answered for an object
// of size bytes: its first byte is inside the object, or it asks for the last n bytes, which
// S3 answers for an empty object too. A header S3 ignores is satisfiable (the whole object
// is served).
func RangeSatisfiable(header string, size int64) bool {
	first, last, ok := singleRange(header)
	switch {
	case !ok:
		return true
	case first < 0:
		return last > 0
	}
	return first < size
}

// SingleRange returns a Range header that asks for one range of bytes, in its shortest form,
// and "" for any other. S3 ignores those and serves the whole object (measured on 2027-01-01):
// several ranges, another unit, a range that ends before it starts, and what is no range at all.
func SingleRange(header string) string {
	first, last, ok := singleRange(header)
	switch {
	case !ok:
		return ""
	case first < 0:
		return fmt.Sprintf("bytes=-%d", last)
	case last < 0:
		return fmt.Sprintf("bytes=%d-", first)
	}
	return fmt.Sprintf("bytes=%d-%d", first, last)
}

// RangeBounds returns the first and last byte, both inclusive, of the one range header
// asks for in an object of size bytes, clamped to the object: a HEAD answers a range
// without opening it, so it names the part its GET would serve. It is false when the
// header is no single range, when no byte of it is in the object, and for an empty
// object, whose suffix S3 answers with the whole (empty) object rather than a part.
func RangeBounds(header string, size int64) (first, last int64, ok bool) {
	f, l, single := singleRange(header)
	if !single || size == 0 {
		return 0, 0, false
	}
	if f < 0 {
		if l == 0 {
			return 0, 0, false
		}
		if l >= size {
			return 0, size - 1, true
		}
		return size - l, size - 1, true
	}
	if f >= size {
		return 0, 0, false
	}
	last = size - 1
	if l >= 0 && l < last {
		last = l
	}
	return f, last, true
}

// singleRange parses a Range header that asks for one range of bytes. first is -1 when it
// asks for the last bytes of the object, and last is then how many; last is -1 when the range
// has no end.
func singleRange(header string) (first, last int64, ok bool) {
	spec, ok := strings.CutPrefix(strings.TrimSpace(header), "bytes=")
	if !ok {
		return 0, 0, false
	}
	from, to, ok := strings.Cut(spec, "-")
	if !ok {
		return 0, 0, false
	}
	// Digits only: ParseUint takes no sign, and a comma makes it fail.
	if from == "" {
		n, err := strconv.ParseUint(to, 10, 63)
		return -1, int64(n), err == nil
	}
	start, err := strconv.ParseUint(from, 10, 63)
	if err != nil {
		return 0, 0, false
	}
	if to == "" {
		return int64(start), -1, true
	}
	end, err := strconv.ParseUint(to, 10, 63)
	return int64(start), int64(end), err == nil && end >= start
}

// copySourceTries is how often a copy, or a read bex judges itself, is judged and sent while
// its source keeps changing.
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
