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

package objectstorage_test

import (
	"context"
	"sort"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/objectstorage"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// delimitedStubStore answers ListDelimited the way Wasabi (and fakes3) does:
// keys under prefix sorting after startAfter, folded at the delimiter, at
// most limit entries, with Last the last entry of either kind.
type delimitedStubStore struct {
	objectstorage.Store
	keys []string
}

func (s *delimitedStubStore) ListDelimited(_ context.Context, prefix, delimiter, startAfter string, limit int) (objectstorage.DelimitedPage, error) {
	var keys []string
	for _, k := range s.keys {
		if strings.HasPrefix(k, prefix) && k > startAfter {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	page := objectstorage.DelimitedPage{}
	seenPrefix := map[string]bool{}
	entries := 0
	for _, k := range keys {
		if delimiter != "" {
			if at := strings.Index(k[len(prefix):], delimiter); at >= 0 {
				common := k[:len(prefix)+at+len(delimiter)]
				if seenPrefix[common] {
					continue
				}
				if entries == limit {
					page.Truncated = true
					break
				}
				seenPrefix[common] = true
				page.CommonPrefixes = append(page.CommonPrefixes, common)
				page.Last = max(page.Last, common)
				entries++
				continue
			}
		}
		if entries == limit {
			page.Truncated = true
			break
		}
		page.Objects = append(page.Objects, objectstorage.ObjectInfo{Key: k})
		page.Last = max(page.Last, k)
		entries++
	}
	return page, nil
}

// A listing pages the folded entries exactly once and its continuation token
// strictly advances: a page resuming past a common prefix must not mint a
// token that resumes behind it. The key sorting after "<prefix><maxRune>"
// folds back to that same prefix on the next page, where the skip filter
// drops it from the answer — the token must still name it as a prefix, or
// the listing walks backwards and repeats the prefix forever.
func TestListS3TokenPastAMaxRuneKeyDoesNotWalkBackwards(t *testing.T) {
	const ws, bucketID = "tea-list", "obk-list"
	base := objectstorage.Prefix(ws, bucketID)
	stub := &delimitedStubStore{keys: []string{
		base + "dir/a",
		base + "dir/\U0010FFFFz",
		base + "e",
	}}
	svc := objectstorage.NewService(nil, map[objectstorage.Region]objectstorage.Store{objectstorage.Oregon: stub})
	bucket := store.ObjectBucket{ID: bucketID, WorkspaceID: ws, Region: string(objectstorage.Oregon)}

	for _, v2 := range []bool{true, false} {
		token := ""
		var got []string
		for page := 0; page < 10; page++ {
			res, err := svc.ListS3(context.Background(), ws, bucket, objectstorage.ListRequest{
				V2: v2, Delimiter: "/", MaxKeys: 1, Token: token, Marker: token,
			})
			if err != nil {
				t.Fatalf("v2=%v page %d: %v", v2, page, err)
			}
			for _, o := range res.Objects {
				got = append(got, o.Key)
			}
			got = append(got, res.CommonPrefixes...)
			if !res.Truncated {
				if want := []string{"dir/", "e"}; strings.Join(got, "\x00") != strings.Join(want, "\x00") {
					t.Fatalf("v2=%v listing = %v, want %v", v2, got, want)
				}
				break
			}
			token = res.NextToken
			if !v2 {
				token = res.NextMarker
			}
			if token == "" {
				t.Fatalf("v2=%v page %d truncated with no next token", v2, page)
			}
			if page == 9 {
				t.Fatalf("v2=%v listing did not terminate in 10 pages, got %v (token walks backwards)", v2, got)
			}
		}
	}
}

// A common prefix so long that appending the largest code point to resume
// past it crosses the key-length bound must still page: the bound judges the
// resumed-after key the listing itself builds (the prefix plus the max rune),
// not only a client's own key. Keys of MaxKeyBytes can sit under such a
// prefix, and a listing that answered the prefix on one page must answer the
// rest on the next instead of ending in an invalid-cursor refusal.
func TestListS3TokenPastALongCommonPrefixStillPages(t *testing.T) {
	const ws, bucketID = "tea-list", "obk-list"
	base := objectstorage.Prefix(ws, bucketID)
	bucket := store.ObjectBucket{ID: bucketID, WorkspaceID: ws, Region: string(objectstorage.Oregon)}
	for _, segment := range []int{objectstorage.MaxKeyBytes - 3, objectstorage.MaxKeyBytes - 2} {
		prefix := strings.Repeat("a", segment) + "/"
		longKey := prefix + "x"
		if len(longKey) > objectstorage.MaxKeyBytes {
			t.Fatalf("key %d bytes over the %d-byte limit", len(longKey), objectstorage.MaxKeyBytes)
		}
		stub := &delimitedStubStore{keys: []string{base + longKey, base + "zz"}}
		svc := objectstorage.NewService(nil, map[objectstorage.Region]objectstorage.Store{objectstorage.Oregon: stub})
		for _, v2 := range []bool{true, false} {
			token := ""
			var got []string
			for page := 0; page < 10; page++ {
				res, err := svc.ListS3(context.Background(), ws, bucket, objectstorage.ListRequest{
					V2: v2, Delimiter: "/", MaxKeys: 1, Token: token, Marker: token,
				})
				if err != nil {
					t.Fatalf("segment %d v2=%v page %d: %v", segment, v2, page, err)
				}
				for _, o := range res.Objects {
					got = append(got, o.Key)
				}
				got = append(got, res.CommonPrefixes...)
				if !res.Truncated {
					if want := []string{prefix, "zz"}; strings.Join(got, "\x00") != strings.Join(want, "\x00") {
						t.Fatalf("segment %d v2=%v listing = %v, want %v", segment, v2, got, want)
					}
					break
				}
				token = res.NextToken
				if !v2 {
					token = res.NextMarker
				}
				if token == "" {
					t.Fatalf("segment %d v2=%v page %d truncated with no next token", segment, v2, page)
				}
				if page == 9 {
					t.Fatalf("segment %d v2=%v listing did not terminate in 10 pages, got %v", segment, v2, got)
				}
			}
		}
	}
}

// A page that ends on the common prefix one delimiter past the listing
// prefix — "d/" under prefix "d", "-" under an empty prefix with delimiter
// "-" — must continue past it. Classifying that marker as a key resumes
// behind the prefix, so the next page folds the same keys into it again and
// the listing repeats it forever. A key that equals the prefix itself stays
// a key: its marker is the prefix, with nothing past it.
func TestListS3V1MarkerOneDelimiterPastThePrefixContinuesPastIt(t *testing.T) {
	const ws, bucketID = "tea-list", "obk-list"
	base := objectstorage.Prefix(ws, bucketID)
	bucket := store.ObjectBucket{ID: bucketID, WorkspaceID: ws, Region: string(objectstorage.Oregon)}
	for _, tc := range []struct {
		prefix, delimiter string
		keys              []string // client keys
		want              []string // folded entries, in page order
	}{
		{"d", "/", []string{"d/a", "d/b", "da", "e"}, []string{"d/", "da"}},
		{"", "-", []string{"-b-/", "a"}, []string{"-", "a"}},
		{"x/", "/", []string{"x/", "x/y"}, []string{"x/", "x/y"}},
	} {
		stubKeys := make([]string, len(tc.keys))
		for i, k := range tc.keys {
			stubKeys[i] = base + k
		}
		svc := objectstorage.NewService(nil, map[objectstorage.Region]objectstorage.Store{objectstorage.Oregon: &delimitedStubStore{keys: stubKeys}})
		var got []string
		token := ""
		for page := 0; page < 10; page++ {
			res, err := svc.ListS3(context.Background(), ws, bucket, objectstorage.ListRequest{
				Prefix: tc.prefix, Delimiter: tc.delimiter, MaxKeys: 1, Marker: token,
			})
			if err != nil {
				t.Fatalf("prefix %q delimiter %q page %d: %v", tc.prefix, tc.delimiter, page, err)
			}
			for _, o := range res.Objects {
				got = append(got, o.Key)
			}
			got = append(got, res.CommonPrefixes...)
			if !res.Truncated {
				break
			}
			token = res.NextMarker
			if token == "" {
				t.Fatalf("prefix %q delimiter %q page %d truncated with no next marker", tc.prefix, tc.delimiter, page)
			}
			if page == 9 {
				t.Fatalf("prefix %q delimiter %q listing did not terminate in 10 pages, got %v", tc.prefix, tc.delimiter, got)
			}
		}
		if strings.Join(got, "\x00") != strings.Join(tc.want, "\x00") {
			t.Fatalf("prefix %q delimiter %q listing = %v, want %v", tc.prefix, tc.delimiter, got, tc.want)
		}
	}
}
