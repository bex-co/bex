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
	"strings"

	"golang.org/x/sync/errgroup"

	"github.com/bex-co/bex/lego/operator/internal/identity"
)

// Roots copies and erases what static sites keep in the store under the roots
// from before workspace keys (docs/ADR029-static-sites.md § Workspace
// publishing keys). The operator does this itself, with the shared publishing
// key, so that no Job holds that key. Every byte stays in the store: it asks
// for listings, server-side copies and deletions alone.
type Roots struct{ store *store }

// OpenRoots is Roots over bucket at endpoint with the given key. An empty
// region is the store step's default.
func OpenRoots(endpoint, bucket, region, accessKey, secretKey string) *Roots {
	env := map[string]string{"AWS_DEFAULT_REGION": region, "AWS_ACCESS_KEY_ID": accessKey, "AWS_SECRET_ACCESS_KEY": secretKey}
	return &Roots{store: newStore(endpoint, bucket, func(name string) string { return env[name] })}
}

// CopyRevision makes the revision at the prefix to hold everything the one at
// from does, its variants and manifests included, and returns nil only once a
// listing of the copy shows each object at its size. It goes on from where an
// interrupted copy stopped: a revision's files and forms never change, so one the
// copy holds at its size is not copied again, and the manifests, which do, always
// are. It removes nothing, and a from that holds nothing leaves to as it is: its
// files may have been copied and erased already.
func (r *Roots) CopyRevision(ctx context.Context, from, to string) error {
	trees := [][2]string{{from, to}, {identity.StaticVariantPrefix(from), identity.StaticVariantPrefix(to)}}
	for _, tree := range trees {
		objects, err := r.store.list(ctx, tree[0])
		if err != nil {
			return fmt.Errorf("list %s: %w", tree[0], err)
		}
		if len(objects) == 0 {
			continue
		}
		left, err := r.notCopied(ctx, objects, tree[0], tree[1])
		if err != nil {
			return err
		}
		for _, manifest := range []string{identity.StaticManifestKey(from), identity.StaticLateManifestKey(from)} {
			if size, ok := objects[manifest]; ok {
				left[manifest] = size
			}
		}
		if err := r.store.copyAll(ctx, tree[0], tree[1], left); err != nil {
			return fmt.Errorf("copy %s: %w", tree[0], err)
		}
		if left, err = r.notCopied(ctx, objects, tree[0], tree[1]); err != nil {
			return err
		} else if len(left) > 0 {
			return fmt.Errorf("the copy of %s lacks %d of its %d objects", tree[0], len(left), len(objects))
		}
	}
	return nil
}

// notCopied are those of objects, under from, that to does not hold at their size.
func (r *Roots) notCopied(ctx context.Context, objects map[string]int64, from, to string) (map[string]int64, error) {
	copied, err := r.store.list(ctx, to)
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", to, err)
	}
	left := map[string]int64{}
	for key, size := range objects {
		if got, ok := copied[to+strings.TrimPrefix(key, from)]; !ok || got != size {
			left[key] = size
		}
	}
	return left, nil
}

// Erase deletes every object under prefix, page by page, so one that ends early
// has less to do the next time. An empty prefix, which would name the whole
// bucket, and one that is no folder are refused.
func (r *Roots) Erase(ctx context.Context, prefix string) error {
	if strings.Trim(prefix, "/ ") == "" || !strings.HasSuffix(prefix, "/") {
		return errors.New("erase: the prefix names no site's files")
	}
	return r.store.eachPage(ctx, prefix, func(page map[string]int64) error {
		g, gctx := errgroup.WithContext(ctx)
		g.SetLimit(workers)
		for key := range page {
			g.Go(func() error { return r.store.remove(gctx, key) })
		}
		return g.Wait()
	})
}
