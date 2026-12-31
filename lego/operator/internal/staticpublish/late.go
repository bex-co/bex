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
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"golang.org/x/sync/errgroup"

	"github.com/bex-co/bex/lego/operator/internal/identity"
	"github.com/bex-co/bex/lego/operator/internal/staticmanifest"
)

// The pass over the images a publish left (w8-routine/m1003,
// docs/ADR029-static-sites.md § Images left) is a pod of three steps in turn. The
// two here hold the store's credential and decode nothing: fetchLeft reads
// the images into a volume, and storeLate stores what the step between them
// (static-variants late) made of them.

// maxLeftBytes bounds the images one pass reads: all a site can hold, whose
// publish stages it in a volume of that size (publish.publishEmptyDirLimit).
const maxLeftBytes = 2 << 30

// leftImage is an image a revision's manifest lists as left, by its path, with
// the size it was published at.
type leftImage struct {
	path string
	size int64
}

// fetchLeft is the fetch-left mode: it writes the images the manifest of the
// revision under c.prefix lists as left into c.site, the largest first within
// maxLeftBytes. A revision with no manifest, or none it can read, has none
// left. An image that is not in the store as listed is not written.
func fetchLeft(ctx context.Context, s *store, c config, stderr io.Writer) int {
	manifest, err := s.manifest(ctx, c.prefix)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "static-publish: read the revision's manifest: %v\n", err)
		return 1
	}
	if err := os.MkdirAll(c.site, 0o755); err != nil {
		_, _ = fmt.Fprintf(stderr, "static-publish: %v\n", err)
		return 1
	}
	dir, err := os.OpenRoot(c.site)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "static-publish: %v\n", err)
		return 1
	}
	defer func() { _ = dir.Close() }()
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(workers)
	for _, image := range imagesLeft(manifest) {
		g.Go(func() error {
			err := s.fetch(gctx, c.prefix+image.path, dir, image)
			if errors.Is(err, errNotAsListed) {
				_, _ = fmt.Fprintf(stderr, "static-publish: left out %s: %v\n", identity.ShownStaticPath(image.path), err)
				return nil
			}
			return err
		})
	}
	if err := g.Wait(); err != nil {
		_, _ = fmt.Fprintf(stderr, "static-publish: read the images left: %v\n", err)
		return 1
	}
	return 0
}

// imagesLeft is what manifest lists as left and as a file of the revision of
// the same size, the largest first, within maxLeftBytes. A path that would
// leave the directory it is written to is refused, though no publish lists
// one: the step that writes the manifest reads a customer's files.
func imagesLeft(manifest *staticmanifest.Index) []leftImage {
	if manifest == nil {
		return nil
	}
	var images []leftImage
	for sitePath, size := range manifest.ImagesLeft() {
		if published, ok := manifest.Size(staticmanifest.Name("", sitePath)); ok && published == size && fs.ValidPath(sitePath) {
			images = append(images, leftImage{sitePath, size})
		}
	}
	slices.SortStableFunc(images, func(a, b leftImage) int { return cmp.Compare(b.size, a.size) })
	var total int64
	for i, image := range images {
		if total += image.size; total > maxLeftBytes {
			return images[:i]
		}
	}
	return images
}

// manifest is the manifest of the revision under prefix, or nil when it has
// none that can be read.
func (s *store) manifest(ctx context.Context, prefix string) (*staticmanifest.Index, error) {
	var gz []byte
	err := s.get(ctx, identity.StaticManifestKey(prefix), func(out *s3.GetObjectOutput) (err error) {
		gz, err = io.ReadAll(io.LimitReader(out.Body, staticmanifest.MaxBytes))
		return err
	})
	if errors.Is(err, errMissing) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	m, err := staticmanifest.Parse(gz, staticmanifest.MaxBytes, func(int64) bool { return true })
	if err != nil {
		return nil, nil //nolint:nilerr // the static server serves such a revision as one with none
	}
	return m, nil
}

// errNotAsListed is an image the store does not hold as the manifest lists it.
var errNotAsListed = errors.New("the store does not hold it as the manifest lists it")

// fetchTries is how many times an image is asked for: the store's client
// retries a request, not a body that ends early.
const fetchTries = 3

// fetch writes the object at key into dir as image, or nothing.
func (s *store) fetch(ctx context.Context, key string, dir *os.Root, image leftImage) error {
	if err := dir.MkdirAll(path.Dir(image.path), 0o755); err != nil {
		return err
	}
	var err error
	for range fetchTries {
		err = s.get(ctx, key, func(out *s3.GetObjectOutput) error {
			if aws.ToInt64(out.ContentLength) != image.size {
				return errNotAsListed
			}
			f, err := dir.Create(image.path)
			if err != nil {
				return err
			}
			_, err = io.CopyN(f, out.Body, image.size)
			return errors.Join(err, f.Close())
		})
		if errors.Is(err, errMissing) {
			return errNotAsListed
		}
		if err == nil || errors.Is(err, errNotAsListed) || ctx.Err() != nil {
			return err
		}
	}
	return err
}

// errMissing is a key the store does not hold.
var errMissing = errors.New("no such object")

// get has read read the object at key.
func (s *store) get(ctx context.Context, key string, read func(*s3.GetObjectOutput) error) error {
	return s.request(ctx, func() error {
		out, err := s.client.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)})
		if _, missing := errors.AsType[*types.NoSuchKey](err); missing {
			return errMissing
		}
		if err != nil {
			return err
		}
		defer func() { _ = out.Body.Close() }()
		return read(out)
	})
}

// storeLate is the store-late mode: it stores the image forms of c.variants,
// laid out as staticmanifest.VariantPath, beside the revision under c.prefix,
// and then the late manifest that lists what it stored, so that manifest never
// names a form that is not there. It lists nothing when there was nothing to
// store, which says that nothing more will come. No other key is touched.
func storeLate(ctx context.Context, s *store, c config, stderr io.Writer) int {
	fail := func(err error) int {
		_, _ = fmt.Fprintf(stderr, "static-publish: store the images' forms: %v\n", err)
		return 1
	}
	dir, err := os.OpenRoot(c.variants)
	if err != nil {
		return fail(err)
	}
	defer func() { _ = dir.Close() }()
	to := identity.StaticVariantPrefix(c.prefix)
	files, _, err := walk(dir, to, stderr)
	if err != nil {
		return fail(err)
	}
	var manifest staticmanifest.Manifest
	var forms []localFile
	for _, f := range files {
		if form, sitePath, ok := staticmanifest.CutImageForm(f.rel); ok {
			manifest.AddVariant(form, sitePath, f.listed.Size())
			forms = append(forms, f)
		}
	}
	if err := s.putAll(ctx, dir, forms, to); err != nil {
		return fail(err)
	}
	var gz bytes.Buffer
	if err := manifest.Write(&gz); err != nil {
		return fail(err)
	}
	if err := s.putObject(ctx, identity.StaticLateManifestKey(c.prefix), bytes.NewReader(gz.Bytes()), int64(gz.Len())); err != nil {
		return fail(err)
	}
	return 0
}
