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

package api

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/objectstorage"
	"github.com/bex-co/bex/lego/backend/internal/objectstorage/fakekeys"
)

// staleObjectsChecker is a replica whose cache still allows what OpenFGA,
// asked uncached, refuses.
type staleObjectsChecker struct{}

func (staleObjectsChecker) Check(context.Context, string, string, string) (bool, error) {
	return true, nil
}

func (staleObjectsChecker) CheckFresh(context.Context, string, string, string) (bool, error) {
	return false, nil
}

// Creating or revoking a key and publishing a bucket decide uncached: a cached
// allow changes nothing (w34-routine/214).
func TestObjectAdminWritesDecideUncached(t *testing.T) {
	svc, ws := newPhotosBucketForTest(t)
	ctx := sessionCtx(ws)
	repo, kv := fakekeys.NewRepo(), fakekeys.NewKV()
	keys := objectstorage.NewAccessKeys(repo, kv)
	kept, err := keys.Create(ctx, objectstorage.CreateKeyInput{WorkspaceID: ws, CreatedBy: "usr-alice", Name: "kept", Permission: "read"})
	if err != nil {
		t.Fatal(err)
	}
	a := newObjectStorageAdmin(&core.Base{Authz: staleObjectsChecker{}}, svc, keys, "onbex.co")

	if got, err := a.CreateAccessKey(ctx, ws, createAccessKeyRequest{Name: "new", Permission: "read"}); !errors.Is(err, core.ErrForbidden) || got.Secret != "" {
		t.Errorf("CreateAccessKey = %v, want ErrForbidden and no secret", err)
	}
	if err := a.RevokeAccessKey(ctx, ws, kept.Key.ID); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("RevokeAccessKey = %v, want ErrForbidden", err)
	}
	if len(repo.Keys) != 1 || kv.Len() != 1 {
		t.Errorf("refused callers left %d keys and %d secrets, want the one kept", len(repo.Keys), kv.Len())
	}
	if _, err := a.SetBucketPublic(ctx, ws, "photos", new(true)); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("SetBucketPublic = %v, want ErrForbidden", err)
	}
	if b, err := svc.GetBucket(ctx, ws, "photos"); err != nil || b.Public {
		t.Errorf("a refused publish left the bucket %+v, %v", b, err)
	}
}

// A download URL is minted on an uncached decision; a refusal mints none and
// records no view (w34-routine/214), only the refused read's denial, which the
// opening gate now decides uncached itself (w22/m1213).
func TestRenderObjectDownloadDecidesUncached(t *testing.T) {
	h := newObjectsHarness(t)
	put := h.do(t, http.MethodPut, h.path("oregon", "k"), `{"sizeBytes":1}`)
	resp, err := http.DefaultClient.Do(mustPut(put.Body["url"].(string), []byte("x")))
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("uploading: %v %v", resp, err)
	}
	resp.Body.Close()
	before := len(h.fake.Requests())
	sink := &fakeAuditSink{}
	h.base.Authz, h.base.Audit = staleObjectsChecker{}, sink

	if got := h.do(t, http.MethodGet, h.path("oregon", "k"), ""); got.Code != http.StatusForbidden || got.Body["url"] != nil {
		t.Errorf("GET = %d %s, want 403 and no URL", got.Code, got.Raw)
	}
	if n := len(h.fake.Requests()) - before; n != 0 {
		t.Errorf("a refused download caused %d Wasabi requests", n)
	}
	if len(sink.events) != 1 || sink.events[0].Outcome != core.AuditDenied || sink.events[0].Relation != core.RelCanViewSensitive {
		t.Errorf("a refused download recorded %+v, want its one denial and no view", sink.events)
	}
	if got := h.do(t, http.MethodGet, h.path("oregon", ""), ""); got.Code != http.StatusOK {
		t.Errorf("a list, which stays cached, = %d %s", got.Code, got.Raw)
	}
}
