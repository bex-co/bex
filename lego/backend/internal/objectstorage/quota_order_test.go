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
	"errors"
	"io"
	"testing"
	"time"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/objectstorage"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// steppingRepo is the real store with a step before and after each of the gate's
// reads, where another write can move on.
type steppingRepo struct {
	*store.PGStore
	step func()
}

func (r *steppingRepo) ObjectStorageUsageTotals(ctx context.Context, workspaceID, region string) (int64, int64, error) {
	r.step()
	defer r.step()
	return r.PGStore.ObjectStorageUsageTotals(ctx, workspaceID, region)
}

func (r *steppingRepo) ObjectStorageWriteTotals(ctx context.Context, workspaceID, region string) (int64, int64, error) {
	r.step()
	defer r.step()
	return r.PGStore.ObjectStorageWriteTotals(ctx, workspaceID, region)
}

func (r *steppingRepo) OpenMultipartBytes(ctx context.Context, workspaceID, region string) (int64, error) {
	r.step()
	defer r.step()
	return r.PGStore.OpenMultipartBytes(ctx, workspaceID, region)
}

// heldWasabi takes any write without reading it, and holds the one underWay started
// until it is let go. A listing answers objects.
type heldWasabi struct {
	objectstorage.Store
	arrived, letGo chan struct{}
	objects        []objectstorage.ObjectInfo
}

func (w *heldWasabi) hold() {
	if w.arrived != nil {
		close(w.arrived)
		<-w.letGo
	}
}

func (w *heldWasabi) PutStream(context.Context, string, int64, io.Reader, objectstorage.ObjectHeaders) (string, error) {
	w.hold()
	return "etag", nil
}

func (w *heldWasabi) PresignPut(context.Context, string, int64, time.Duration) (string, error) {
	w.hold()
	return "https://wasabi.example/put", nil
}

func (w *heldWasabi) CreateMultipart(context.Context, string, objectstorage.ObjectHeaders) (string, error) {
	return "wasabi-upload", nil
}

func (w *heldWasabi) UploadPartStream(context.Context, string, string, int, int64, io.Reader) (string, error) {
	w.hold()
	return "etag", nil
}

func (w *heldWasabi) CompleteMultipart(context.Context, string, string, []objectstorage.CompletedPart) (string, error) {
	return "etag", nil
}

func (w *heldWasabi) List(context.Context, string, string, int) (objectstorage.ListPage, error) {
	return objectstorage.ListPage{Objects: w.objects}, nil
}

// underWay starts write and returns once Wasabi has it. What it returns lets the write
// finish and waits for it.
func (w *heldWasabi) underWay(t *testing.T, write func() error) (finish func()) {
	t.Helper()
	w.arrived, w.letGo = make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	go func() { done <- write() }()
	select {
	case <-w.arrived:
	case err := <-done:
		t.Fatalf("the write ended before it reached Wasabi: %v", err)
	}
	return func() {
		w.arrived = nil
		close(w.letGo)
		if err := <-done; err != nil {
			t.Errorf("the write under way: %v", err)
		}
	}
}

// A write is counted in one place after another: in flight, in the part rows of an open
// upload, in the write-through counter, in an observation. The gate reads them one at a
// time, and must see the write whichever move happens between two of its reads.
func TestTheGateCountsAWriteThatMovesWhileItReads(t *testing.T) {
	e := newPGEnv(t, "gate-order")
	ctx := context.Background()
	const size = objectstorage.MaxObjectBytesPresigned
	repo, wasabi := &steppingRepo{PGStore: e.PG}, &heldWasabi{}
	svc := objectstorage.NewService(repo, map[objectstorage.Region]objectstorage.Store{objectstorage.Oregon: wasabi})

	must := func(t *testing.T, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	// Each begins a write of size bytes into b and returns what makes it move.
	moves := map[string]func(t *testing.T, b store.ObjectBucket) (move func()){
		"a put is stored": func(t *testing.T, b store.ObjectBucket) func() {
			return wasabi.underWay(t, func() error {
				_, err := svc.PutObject(ctx, b.WorkspaceID, b, "k", size, nil, objectstorage.ObjectHeaders{})
				return err
			})
		},
		"an upload URL is signed": func(t *testing.T, b store.ObjectBucket) func() {
			return wasabi.underWay(t, func() error {
				_, err := svc.MintPut(ctx, b.WorkspaceID, objectstorage.Oregon, "k", size)
				return err
			})
		},
		"a part is stored": func(t *testing.T, b store.ObjectBucket) func() {
			upload, err := svc.CreateMultipartUpload(ctx, b.WorkspaceID, b, "k", "key", objectstorage.ObjectHeaders{})
			must(t, err)
			return wasabi.underWay(t, func() error {
				_, err := svc.UploadPart(ctx, b.WorkspaceID, b, "k", upload, 1, size, nil)
				return err
			})
		},
		"a multipart upload completes": func(t *testing.T, b store.ObjectBucket) func() {
			upload, err := svc.CreateMultipartUpload(ctx, b.WorkspaceID, b, "k", "key", objectstorage.ObjectHeaders{})
			must(t, err)
			etag, err := svc.UploadPart(ctx, b.WorkspaceID, b, "k", upload, 1, size, nil)
			must(t, err)
			return func() {
				_, err := svc.CompleteMultipartUpload(ctx, b.WorkspaceID, b, "k", upload, []objectstorage.CompletedPart{{Number: 1, ETag: etag}})
				must(t, err)
			}
		},
		"a listing takes over what was counted": func(t *testing.T, b store.ObjectBucket) func() {
			_, err := svc.PutObject(ctx, b.WorkspaceID, b, "k", size, nil, objectstorage.ObjectHeaders{})
			must(t, err)
			sweeper := objectstorage.NewSweeper(svc, e.PG)
			sweeper.MinGap = 0
			return func() {
				listed, err := sweeper.SweepWorkspace(ctx, b.WorkspaceID)
				if err != nil || !listed {
					t.Errorf("the sweep listed the region: %t, %v", listed, err)
				}
			}
		},
	}
	for name, begin := range moves {
		t.Run(name, func(t *testing.T) {
			for at := 0; ; at++ {
				// A region with room for the write under way and not a byte more.
				ws := ids.New(ids.Workspace)
				e.cleanup(t, ws)
				repo.step = func() {}
				b, err := svc.CreateBucket(ctx, ws, "photos", objectstorage.Oregon)
				must(t, err)
				const stored = objectstorage.MaxWorkspaceBytes - size
				must(t, e.PG.UpsertObjectStorageUsage(ctx, store.ObjectStorageUsage{
					BucketID: b.ID, WorkspaceID: ws, Region: b.Region, Bytes: stored, Objects: 1, ObservedAt: time.Now().Add(-time.Minute),
				}))
				storedKey, err := objectstorage.ObjectKey(ws, b.ID, "stored")
				must(t, err)
				movedKey, err := objectstorage.ObjectKey(ws, b.ID, "k")
				must(t, err)
				wasabi.objects = []objectstorage.ObjectInfo{{Key: movedKey, Size: size}, {Key: storedKey, Size: stored}}

				move, moved, steps := begin(t, b), false, 0
				repo.step = func() {
					steps++
					if steps == at+1 {
						moved = true
						move()
					}
				}
				err = svc.Gate(ctx, ws, objectstorage.Oregon, 1)
				if !moved { // past the gate's last read
					move()
					if at == 0 {
						t.Fatal("the gate read nothing")
					}
					return
				}
				var full *objectstorage.QuotaError
				if !errors.As(err, &full) {
					t.Errorf("moved at step %d of the gate's reads: a byte over the cap = %v, want a QuotaError", at, err)
				}
				if err := svc.Gate(ctx, ws, objectstorage.Oregon, 0); err != nil {
					t.Errorf("moved at step %d: the write is still counted twice once it has moved: %v", at, err)
				}
			}
		})
	}
}
