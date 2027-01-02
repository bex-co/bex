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

package staticpublish

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"syscall"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"golang.org/x/sync/errgroup"

	"github.com/bex-co/bex/lego/operator/internal/identity"
	"github.com/bex-co/bex/lego/operator/internal/listedfile"
	"github.com/bex-co/bex/lego/operator/internal/stagesignal"
)

// upload is the upload mode (see the package comment).
func upload(ctx context.Context, s *store, c config, stderr io.Writer) int {
	if c.staged != "" {
		// Nothing goes to the store, a removal included, before the site
		// is staged in full.
		if err := stagesignal.Await(ctx, c.staged, stagesignal.StartWait); err != nil {
			_, _ = fmt.Fprintf(stderr, "static-publish: %v; nothing was stored\n", err)
			return stagesignal.NotStagedExit
		}
	}
	if c.variants != "" {
		if err := s.remove(ctx, identity.StaticManifestKey(c.prefix)); err != nil {
			_, _ = fmt.Fprintf(stderr, "static-publish: remove the revision's manifest: %v\n", err)
			return 1
		}
	}
	left, err := s.syncDir(ctx, c.site, c.prefix, "", stderr)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "static-publish: store the site: %v\n", err)
		return 1
	}
	if c.variants != "" {
		if c.variantsRunning != "" && !awaitStep(ctx, c.variantsRunning, stepStartWait) {
			_, _ = fmt.Fprintf(stderr, "static-publish: the variants step did not start within %s\n", stepStartWait)
		}
		// The site is published whatever happens to its variants: a file
		// without one is served identity.
		if _, err := s.syncDir(ctx, c.variants, identity.StaticVariantPrefix(c.prefix), identity.StaticManifestName, stderr); err != nil {
			_, _ = fmt.Fprintf(stderr, "static-publish: store the variants: %v\n", err)
		}
	}
	// The site is published without them, and the deploy's log names each
	// (w8-routine/m988, w8-routine/489).
	if report := identity.UnpublishedReport(left); report != "" && c.terminationLog != "" {
		if err := os.WriteFile(c.terminationLog, []byte(report), 0o644); err != nil {
			_, _ = fmt.Fprintf(stderr, "static-publish: report the files left out: %v\n", err)
		}
	}
	return 0
}

// stepStartWait bounds the wait for the variants step's lock to appear. The
// kubelet starts that step before the upload, so a lock still absent then
// means the step is not running, and the upload stores what the variants
// volume holds. Once the lock exists, the wait for its end is the Job's
// deadline: the pod cannot finish before the step does anyway.
var stepStartWait = time.Minute

// stepPoll is how often awaitStep looks at the lock.
const stepPoll = 10 * time.Millisecond

// awaitStep waits until the file at path exists and no process holds it
// locked, which is when the variants step has ended, however it ended (a
// kill releases the lock too). It reports false if the file did not appear
// within start, or ctx ended first.
func awaitStep(ctx context.Context, path string, start time.Duration) bool {
	absent := time.Now().Add(start)
	tick := time.NewTicker(stepPoll)
	defer tick.Stop()
	for {
		switch stepState(path) {
		case stepEnded:
			return true
		case stepAbsent:
			if time.Now().After(absent) {
				return false
			}
		}
		select {
		case <-ctx.Done():
			return false
		case <-tick.C:
		}
	}
}

type step int

const (
	stepAbsent step = iota
	stepRunning
	stepEnded
)

// stepState reads the variants step's lock at path. The file sits in the
// step's own volume, so it is opened without following a link or waiting on
// a FIFO, and a file that cannot be watched reads as ended rather than hold
// the upload.
func stepState(path string) step {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return stepAbsent
	}
	if err != nil {
		return stepEnded
	}
	defer func() { _ = f.Close() }()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH|syscall.LOCK_NB); errors.Is(err, syscall.EWOULDBLOCK) {
		return stepRunning
	}
	return stepEnded
}

// localFile is a regular file to store, by its slash-separated path under
// the directory synced, as the walk listed it.
type localFile struct {
	rel    string
	listed fs.FileInfo
}

// syncDir makes the objects under prefix the regular files of dir: each is
// stored, the one named last after every other, and every other key under
// prefix is removed, as `aws s3 sync --delete --no-follow-symlinks` did. A
// symlink is left out silently. A file whose key the store cannot name
// (identity.StaticKeyFault), or a directory whose every file's key it cannot,
// is left out and returned in left: no visitor could reach it. So is an entry
// the sync skipped with a warning and exit status 2, which failed the deploy
// (w8-routine/489): a FIFO, socket or device, and a file or directory that
// cannot be read. A dir that cannot itself be read is an error.
func (s *store) syncDir(ctx context.Context, dir, prefix, last string, stderr io.Writer) (left []identity.UnpublishedFile, err error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	files, left, err := walk(root, prefix, stderr)
	if err != nil {
		return nil, err
	}
	stored, err := s.list(ctx, prefix)
	if err != nil {
		return left, fmt.Errorf("list %s: %w", prefix, err)
	}
	keep := make(map[string]bool, len(files))
	var first, held []localFile
	for _, f := range files {
		keep[prefix+f.rel] = true
		if f.rel == last {
			held = append(held, f)
		} else {
			first = append(first, f)
		}
	}
	for _, batch := range [][]localFile{first, held} {
		if err := s.putAll(ctx, root, batch, prefix); err != nil {
			return left, err
		}
	}
	return left, s.prune(ctx, stored, keep)
}

// putAll stores each of files under prefix, several at once.
func (s *store) putAll(ctx context.Context, root *os.Root, files []localFile, prefix string) error {
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(workers)
	for _, f := range files {
		g.Go(func() error { return s.put(gctx, root, f, prefix) })
	}
	return g.Wait()
}

// walk lists the regular files under root that the store can name under
// prefix and the upload can read, and every entry it leaves out
// (identity.UnpublishedReasons: a directory as one entry). It fails only on
// root itself that cannot be read: nothing of the site could be stored.
func walk(root *os.Root, prefix string, stderr io.Writer) (files []localFile, left []identity.UnpublishedFile, err error) {
	leave := func(rel string, dir bool, reason string, cause error) {
		shown := identity.ShownStaticPath(rel)
		if dir {
			shown += "/"
		}
		left = append(left, identity.UnpublishedFile{Path: shown, Reason: reason})
		why := reason
		if cause != nil {
			why += ": " + cause.Error()
		}
		_, _ = fmt.Fprintf(stderr, "static-publish: left out %s (%s)\n", shown, why)
	}
	walked := fs.WalkDir(root.FS(), ".", func(rel string, d fs.DirEntry, err error) error {
		switch {
		case err != nil && rel == ".":
			return err
		case err != nil:
			// A directory that cannot be read, left out with any entries
			// it did list, as one.
			leave(rel, true, identity.StaticEntryUnreadable, err)
			return fs.SkipDir
		case d.Type()&fs.ModeSymlink != 0, rel == ".":
			return nil
		case d.IsDir():
			if fault := identity.StaticPathFault(prefix, rel, true); fault != "" {
				leave(rel, true, fault, nil)
				return fs.SkipDir
			}
			return nil
		case !d.Type().IsRegular():
			leave(rel, false, identity.StaticEntryNotRegular, nil)
			return nil
		}
		if fault := identity.StaticPathFault(prefix, rel, false); fault != "" {
			leave(rel, false, fault, nil)
			return nil
		}
		info, err := d.Info()
		if err == nil {
			err = readable(root, rel, info)
		}
		if err != nil {
			leave(rel, false, identity.StaticEntryUnreadable, err)
			return nil
		}
		files = append(files, localFile{rel: rel, listed: info})
		return nil
	})
	return files, left, walked
}

// readable is why the upload cannot open the file at rel, or nil. The walk
// checks each file so before any is sent, as the sync did (os.access), so the
// report keeps the walk's order and the prune keeps no key for such a file.
func readable(root *os.Root, rel string, listed fs.FileInfo) error {
	f, err := listedfile.Open(root, rel, listed)
	if err != nil {
		return err
	}
	return f.Close()
}

// put stores f as prefix+f.rel: in one request below partSize, else in parts.
// It names no Content-Type: the static server serves a file under its
// extension's, whatever is stored (staticserver.renderType). A file that cannot
// be opened, is no longer the regular file the walk listed or shrank is an
// error, as the sync's was.
func (s *store) put(ctx context.Context, root *os.Root, f localFile, prefix string) error {
	file, err := listedfile.Open(root, f.rel, f.listed)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	size := f.listed.Size()
	key := prefix + f.rel
	if size < partSize {
		return s.putObject(ctx, key, io.NewSectionReader(file, 0, size), size)
	}
	return s.inParts(ctx, key, size, func(ctx context.Context, id *string, number int32, offset, length int64) (*string, error) {
		out, err := s.client.UploadPart(ctx, &s3.UploadPartInput{
			Bucket: aws.String(s.bucket), Key: aws.String(key), UploadId: id, PartNumber: aws.Int32(number),
			Body: io.NewSectionReader(file, offset, length), ContentLength: aws.Int64(length),
		})
		if err != nil {
			return nil, err
		}
		return out.ETag, nil
	})
}

// putObject stores the size bytes of body as key, in one request.
func (s *store) putObject(ctx context.Context, key string, body io.ReadSeeker, size int64) error {
	return s.request(ctx, func() error {
		if _, err := body.Seek(0, io.SeekStart); err != nil {
			return err
		}
		_, err := s.client.PutObject(ctx, &s3.PutObjectInput{
			Bucket: aws.String(s.bucket), Key: aws.String(key), Body: body, ContentLength: aws.Int64(size),
		})
		return err
	})
}

// inParts stores the size bytes of key as a multipart upload, in parts of
// partSize, several at once, each sent by part to the upload id. A failed
// upload is aborted, so it leaves no parts behind.
func (s *store) inParts(ctx context.Context, key string, size int64, part func(ctx context.Context, id *string, number int32, offset, length int64) (*string, error)) error {
	var created *s3.CreateMultipartUploadOutput
	err := s.request(ctx, func() (err error) {
		created, err = s.client.CreateMultipartUpload(ctx, &s3.CreateMultipartUploadInput{
			Bucket: aws.String(s.bucket), Key: aws.String(key),
		})
		return err
	})
	if err != nil {
		return err
	}
	id := created.UploadId
	parts := make([]types.CompletedPart, (size+partSize-1)/partSize)
	g, gctx := errgroup.WithContext(ctx)
	for i := range parts {
		number := int32(i + 1)
		offset := int64(i) * partSize
		length := min(partSize, size-offset)
		g.Go(func() error {
			return s.request(gctx, func() error {
				etag, err := part(gctx, id, number, offset, length)
				parts[i] = types.CompletedPart{ETag: etag, PartNumber: aws.Int32(number)}
				return err
			})
		})
	}
	err = g.Wait()
	if err == nil {
		err = s.request(ctx, func() error {
			_, err := s.client.CompleteMultipartUpload(ctx, &s3.CompleteMultipartUploadInput{
				Bucket: aws.String(s.bucket), Key: aws.String(key), UploadId: id,
				MultipartUpload: &types.CompletedMultipartUpload{Parts: parts},
			})
			return err
		})
	}
	if err != nil {
		// The Job's deadline may be what failed it: the abort gets a moment
		// of its own.
		abort, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		_, _ = s.client.AbortMultipartUpload(abort, &s3.AbortMultipartUploadInput{Bucket: aws.String(s.bucket), Key: aws.String(key), UploadId: id})
	}
	return err
}
