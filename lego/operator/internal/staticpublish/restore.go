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
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"golang.org/x/sync/errgroup"

	"github.com/bex-co/bex/lego/operator/internal/identity"
)

// The copy's failures in fixed words: it holds the store's credentials, so
// it never quotes the store's own error to the tenant. The first two are the
// retained fetch's sentences (w4/m197), word for word.
const (
	sourceUnreadable = "the retained publication %s could not be read from the static-site store; this is a platform fault, not a problem with your site"
	sourceEmpty      = "the retained publication %s is empty or no longer available, so there is nothing to restore"
	restoreFailed    = "the retained publication %s could not be restored into the new revision; this is a platform fault, not a problem with your site"
)

// emptySourceExit is the copy's exit status for a retained publication with
// nothing in it, the fetch's own.
const emptySourceExit = 3

// restore is the copy mode (see the package comment): the retained
// publication's objects become the revision's, copied in the store, so no
// byte leaves it. Restoring nothing fails: an empty site must not go live as
// a success.
func restore(ctx context.Context, s *store, c config, stderr io.Writer) int {
	fail := func(code int, sentence string, err error) int {
		said := fmt.Sprintf(sentence, c.source)
		if c.terminationLog != "" {
			_ = os.WriteFile(c.terminationLog, []byte(said+"\n"), 0o644)
		}
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "static-publish: %s: %v\n", said, err)
		}
		return code
	}
	source, err := s.list(ctx, c.source)
	if err != nil {
		return fail(1, sourceUnreadable, err)
	}
	if len(source) == 0 {
		return fail(emptySourceExit, sourceEmpty, nil)
	}
	// As the upload does, so a manifest an earlier attempt copied never
	// outlives a variants copy that fails.
	if err := s.remove(ctx, identity.StaticManifestKey(c.prefix)); err != nil {
		return fail(1, restoreFailed, err)
	}
	// Which images a pass has yet to give their forms, read beside the copy,
	// which someone waits for.
	var retained manifests
	var unread error
	read := make(chan struct{})
	go func() {
		defer close(read)
		retained, unread = s.manifests(ctx, c.source)
	}()
	if err := s.copyTree(ctx, c.source, c.prefix, source); err != nil {
		return fail(1, restoreFailed, err)
	}
	if <-read; unread != nil {
		_, _ = fmt.Fprintf(stderr, "static-publish: read the images left: %v\n", unread)
	}
	// The variants and the manifest are best effort, as the upload's: a
	// revision published before them has none, and a file without one is
	// served identity.
	//
	// The late manifest is stored as it was read, before the forms were listed: a
	// pass over the source may store another meanwhile, which would name forms
	// this copy does not bring (w8-routine/620).
	from, to := identity.StaticVariantPrefix(c.source), identity.StaticVariantPrefix(c.prefix)
	variants, err := s.list(ctx, from)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "static-publish: copy the variants: %v\n", err)
		return 0
	}
	if err := s.copyVariants(ctx, from, to, variants, retained.lateGz); err != nil {
		_, _ = fmt.Fprintf(stderr, "static-publish: copy the variants: %v\n", err)
		return 0
	}
	reportImagesLeft(c, len(retained.left()), stderr)
	return 0
}

// copyVariants makes the objects under to the variants under from, and stores
// lateGz as their late manifest when there is one. Each manifest comes after what
// it lists.
func (s *store) copyVariants(ctx context.Context, from, to string, variants map[string]int64, lateGz []byte) error {
	first, listed := variants[from+identity.StaticManifestName]
	delete(variants, from+identity.StaticManifestName)
	delete(variants, from+identity.StaticLateManifestName)
	if err := s.copyTree(ctx, from, to, variants); err != nil {
		return err
	}
	if lateGz != nil {
		if err := s.putObject(ctx, to+identity.StaticLateManifestName, bytes.NewReader(lateGz), int64(len(lateGz))); err != nil {
			return err
		}
	}
	if !listed {
		return nil
	}
	return s.copyObject(ctx, from+identity.StaticManifestName, to+identity.StaticManifestName, first)
}

// copyTree makes the objects under to the objects under from: each copied in
// the store, and every other key under to removed.
func (s *store) copyTree(ctx context.Context, from, to string, objects map[string]int64) error {
	stored, err := s.list(ctx, to)
	if err != nil {
		return fmt.Errorf("list %s: %w", to, err)
	}
	if err := s.copyAll(ctx, from, to, objects); err != nil {
		return err
	}
	keep := make(map[string]bool, len(objects))
	for key := range objects {
		keep[to+strings.TrimPrefix(key, from)] = true
	}
	return s.prune(ctx, stored, keep)
}

// copyAll copies each of objects from under from to the same name under to,
// several at once.
func (s *store) copyAll(ctx context.Context, from, to string, objects map[string]int64) error {
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(workers)
	for key, size := range objects {
		g.Go(func() error { return s.copyObject(gctx, key, to+strings.TrimPrefix(key, from), size) })
	}
	return g.Wait()
}

// copyObject copies src to dst: in one request below partSize, else in parts
// of partSize, which an object the upload or the sync stored in parts had, so
// the copy's store ETag is the original's. A copy in parts has none of src's
// metadata, which for a publish is at most a type the static server does not
// read (put).
func (s *store) copyObject(ctx context.Context, src, dst string, size int64) error {
	source := copySource(s.bucket, src)
	if size < partSize {
		return s.request(ctx, func() error {
			_, err := s.client.CopyObject(ctx, &s3.CopyObjectInput{
				Bucket: aws.String(s.bucket), Key: aws.String(dst), CopySource: aws.String(source),
				MetadataDirective: types.MetadataDirectiveCopy,
			})
			return err
		})
	}
	return s.inParts(ctx, dst, size, func(ctx context.Context, id *string, number int32, offset, length int64) (*string, error) {
		out, err := s.client.UploadPartCopy(ctx, &s3.UploadPartCopyInput{
			Bucket: aws.String(s.bucket), Key: aws.String(dst), UploadId: id, PartNumber: aws.Int32(number),
			CopySource: aws.String(source), CopySourceRange: aws.String(fmt.Sprintf("bytes=%d-%d", offset, offset+length-1)),
		})
		if err != nil {
			return nil, err
		}
		if out.CopyPartResult == nil {
			return nil, fmt.Errorf("copy part %d of %s: no result", number, src)
		}
		return out.CopyPartResult.ETag, nil
	})
}

// copySource is the x-amz-copy-source of key in bucket: URL-encoded, which
// S3 requires, each byte but an unreserved one or a slash, as the AWS CLI
// encodes it, so a key's spaces, #, ?, %, + and UTF-8 survive.
func copySource(bucket, key string) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	b.WriteString(bucket + "/")
	for i := 0; i < len(key); i++ {
		switch c := key[i]; {
		case 'A' <= c && c <= 'Z', 'a' <= c && c <= 'z', '0' <= c && c <= '9', c == '-', c == '.', c == '_', c == '~', c == '/':
			b.WriteByte(c)
		default:
			b.WriteByte('%')
			b.WriteByte(hex[c>>4])
			b.WriteByte(hex[c&15])
		}
	}
	return b.String()
}
