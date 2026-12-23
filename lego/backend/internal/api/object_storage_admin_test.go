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
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/objectstorage"
	"github.com/bex-co/bex/lego/backend/internal/objectstorage/fakekeys"
	"github.com/bex-co/bex/lego/backend/internal/objectstorage/fakes3"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

func newAdminForTest() (*objectStorageAdmin, *fakekeys.Repo, *fakekeys.KV) {
	repo, kv := fakekeys.NewRepo(), fakekeys.NewKV()
	keys := objectstorage.NewAccessKeys(repo, kv)
	return newObjectStorageAdmin(&core.Base{}, objectstorage.NewService(nil, nil), keys, "onbex.co"), repo, kv
}

func sessionCtx(workspace string) context.Context {
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "usr-alice", Method: core.MethodSession, SignIn: core.SignInGoogle})
	return core.WithWorkspace(ctx, workspace)
}

func TestObjectAdminCreatesListsAndRevokesAKeyAndShowsTheSecretOnce(t *testing.T) {
	a, repo, kv := newAdminForTest()
	a.userIDs = coretest.UserIDs{"usr-alice": "own-a1a2b3c4d5e6f7g8h9i0"}
	ctx := sessionCtx("tea-aaaaaaaaaaaaaaaaaaaa")
	created, err := a.CreateAccessKey(ctx, "tea-aaaaaaaaaaaaaaaaaaaa", createAccessKeyRequest{Name: "ci", Permission: "readwrite"})
	if err != nil {
		t.Fatal(err)
	}
	if len(created.Secret) != objectstorage.KeySecretLength || created.CreatedBy != "usr-a1a2b3c4d5e6f7g8h9i0" || created.Status != "active" {
		t.Fatalf("created = %+v", created)
	}
	if row := repo.Keys[created.ID]; row.CreatedSignIn != core.SignInGoogle {
		t.Errorf("the key carries the sign-in %q, want the creator's Google stamp", row.CreatedSignIn)
	}
	listed, err := a.ListAccessKeys(ctx, "tea-aaaaaaaaaaaaaaaaaaaa")
	if err != nil || len(listed) != 1 || listed[0].ID != created.ID {
		t.Fatalf("list = %+v, %v", listed, err)
	}
	raw, _ := json.Marshal(listed)
	if strings.Contains(string(raw), created.Secret) || strings.Contains(strings.ToLower(string(raw)), "secret") {
		t.Errorf("a listing carries the secret: %s", raw)
	}
	if err := a.RevokeAccessKey(ctx, "tea-aaaaaaaaaaaaaaaaaaaa", created.ID); err != nil {
		t.Fatal(err)
	}
	listed, _ = a.ListAccessKeys(ctx, "tea-aaaaaaaaaaaaaaaaaaaa")
	if len(listed) != 1 || listed[0].Status != "revoked" {
		t.Errorf("list after revoke = %+v, want the key revoked", listed)
	}
	if kv.Len() != 0 {
		t.Errorf("OpenBao still holds %d secrets after the revoke", kv.Len())
	}
}

func TestAnAPIKeyAndAThirdPartyTokenCannotCreateOrRevokeAKey(t *testing.T) {
	a, repo, _ := newAdminForTest()
	for name, id := range map[string]core.Identity{
		// A machine API key: an OAuth2 token with no end user behind it.
		"api key": {Subject: "client-1", ClientID: "client-1", Method: core.MethodOAuth2},
		// A consented third-party client's human token.
		"third-party token": {Subject: "usr-alice", ClientID: "dcr-client", Method: core.MethodOAuth2, Human: true, CanonicalScopes: "bex.read bex.write"},
		// An S3 key's own identity, which no route authenticates, still cannot mint.
		"s3 key": {Subject: "usr-alice", Method: core.MethodS3Key},
	} {
		ctx := core.WithWorkspace(core.WithIdentity(context.Background(), id), "tea-aaaaaaaaaaaaaaaaaaaa")
		_, err := a.CreateAccessKey(ctx, "tea-aaaaaaaaaaaaaaaaaaaa", createAccessKeyRequest{Name: "x", Permission: "read"})
		if !errors.Is(err, core.ErrForbidden) {
			t.Errorf("%s: CreateAccessKey = %v, want ErrForbidden", name, err)
		}
		if err := a.RevokeAccessKey(ctx, "tea-aaaaaaaaaaaaaaaaaaaa", "s3k-"+strings.Repeat("a", 20)); !errors.Is(err, core.ErrForbidden) {
			t.Errorf("%s: RevokeAccessKey = %v, want ErrForbidden", name, err)
		}
	}
	if len(repo.Keys) != 0 {
		t.Errorf("a refused caller left %d keys", len(repo.Keys))
	}
}

func TestObjectAdminRefusesWhatItCannotKeep(t *testing.T) {
	a, _, _ := newAdminForTest()
	ctx := sessionCtx("tea-aaaaaaaaaaaaaaaaaaaa")
	for name, req := range map[string]createAccessKeyRequest{
		"admin permission": {Name: "x", Permission: "manage"},
		"13 hours":         {Name: "x", Permission: "read", ExpiresInSeconds: 13 * 3600},
		"negative":         {Name: "x", Permission: "read", ExpiresInSeconds: -1},
		"no name":          {Permission: "read"},
	} {
		_, err := a.CreateAccessKey(ctx, "tea-aaaaaaaaaaaaaaaaaaaa", req)
		if err == nil {
			t.Errorf("%s: CreateAccessKey succeeded", name)
		}
	}
	// No secret store: 503, not a 500.
	off := newObjectStorageAdmin(&core.Base{}, objectstorage.NewService(nil, nil), nil, "onbex.co")
	if _, err := off.CreateAccessKey(ctx, "tea-aaaaaaaaaaaaaaaaaaaa", createAccessKeyRequest{Name: "x", Permission: "read"}); !errors.Is(adminError(err), core.ErrUnavailable) {
		t.Errorf("without OpenBao CreateAccessKey = %v, want a 503", adminError(err))
	}
}

func TestAnAccessKeyLifetimeIsBoundedWhateverItsSize(t *testing.T) {
	a, repo, _ := newAdminForTest()
	const workspace = "tea-aaaaaaaaaaaaaaaaaaaa"
	ctx := sessionCtx(workspace)
	for _, secs := range []int64{43201, 18446744075, 1 << 55, math.MaxInt64} {
		_, err := a.CreateAccessKey(ctx, workspace, createAccessKeyRequest{Name: "x", Permission: "read", ExpiresInSeconds: secs})
		if !errors.Is(err, objectstorage.ErrAccessKeyInvalidInput) {
			t.Errorf("expiresInSeconds %d = %v, want ErrAccessKeyInvalidInput", secs, err)
		}
	}
	if len(repo.Keys) != 0 {
		t.Errorf("refused lifetimes left %d keys", len(repo.Keys))
	}
	persistent, err := a.CreateAccessKey(ctx, workspace, createAccessKeyRequest{Name: "x", Permission: "read"})
	if err != nil || repo.Keys[persistent.ID].ExpiresAt != nil {
		t.Errorf("no lifetime: expiresAt = %v, err = %v; want a persistent key", repo.Keys[persistent.ID].ExpiresAt, err)
	}
	before := time.Now()
	longest, err := a.CreateAccessKey(ctx, workspace, createAccessKeyRequest{Name: "x", Permission: "read", ExpiresInSeconds: 43200})
	if err != nil {
		t.Fatalf("12 hours: %v", err)
	}
	if exp := repo.Keys[longest.ID].ExpiresAt; exp == nil || exp.Before(before.Add(12*time.Hour)) || exp.After(time.Now().Add(12*time.Hour)) {
		t.Errorf("12 hours: expiresAt = %v, want 12 hours from now", exp)
	}
}

func TestObjectAdminListsNoKeysAsAnEmptyArray(t *testing.T) {
	a, _, _ := newAdminForTest()
	mux := http.NewServeMux()
	a.RegisterREST(mux)
	req := httptest.NewRequest(http.MethodGet, "/v1/object-storage/tea-aaaaaaaaaaaaaaaaaaaa/access-keys", nil).WithContext(sessionCtx(""))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("GET access-keys = %d %q, want 200 []", rec.Code, rec.Body.String())
	}
}

// fakeAPIKeys is the API-key half of credentialDisposal.
func TestCredentialDisposalDisposesS3KeysWithTheMembersOtherKeys(t *testing.T) {
	repo, kv := fakekeys.NewRepo(), fakekeys.NewKV()
	keys := objectstorage.NewAccessKeys(repo, kv)
	ctx := context.Background()
	mine, err := keys.Create(ctx, objectstorage.CreateKeyInput{WorkspaceID: "tea-a", CreatedBy: "usr-bob", Name: "m", Permission: "read"})
	if err != nil {
		t.Fatal(err)
	}
	other, _ := keys.Create(ctx, objectstorage.CreateKeyInput{WorkspaceID: "tea-b", CreatedBy: "usr-bob", Name: "o", Permission: "read"})
	theirs, _ := keys.Create(ctx, objectstorage.CreateKeyInput{WorkspaceID: "tea-a", CreatedBy: "usr-carol", Name: "t", Permission: "read"})

	d := newCredentialDisposal(nil, keys) // a deployment with no Hydra has no API keys
	if d == nil {
		t.Fatal("no disposal with S3 keys alone")
	}
	got, err := d.CleanupSubjectInWorkspace(ctx, "usr-bob", "tea-a")
	if err != nil || len(got) != 1 || got[0] != mine.Key.ID {
		t.Fatalf("CleanupSubjectInWorkspace = %v, %v, want only bob's key in tea-a", got, err)
	}
	if _, ok := repo.Keys[other.Key.ID]; !ok {
		t.Error("leaving one workspace disposed of the person's key in another")
	}
	if _, ok := repo.Keys[theirs.Key.ID]; !ok {
		t.Error("another member's key was disposed of")
	}
	if err := d.CleanupSubject(ctx, "usr-bob"); err != nil {
		t.Fatal(err)
	}
	if _, ok := repo.Keys[other.Key.ID]; ok {
		t.Error("an account's deletion left the person's key in another workspace")
	}
	if kv.Len() != 1 {
		t.Errorf("OpenBao holds %d secrets, want only carol's", kv.Len())
	}
	if newCredentialDisposal(nil, nil) != nil {
		t.Error("a disposal with nothing to dispose of must be nil")
	}
}

// newPhotosBucketForTest is an object store holding one private bucket,
// "photos", in the workspace it returns.
func newPhotosBucketForTest(t *testing.T) (*objectstorage.Service, string) {
	t.Helper()
	fake := fakes3.New(objectstorage.Oregon.Bucket())
	t.Cleanup(fake.Close)
	st := objectstorage.NewStore(objectstorage.Config{
		Endpoint: fake.URL, Region: "us-west-1", Bucket: objectstorage.Oregon.Bucket(), AccessKey: "a", SecretKey: "s", MaxAttempts: 1,
	})
	svc := objectstorage.NewService(&memObjectRepo{}, map[objectstorage.Region]objectstorage.Store{objectstorage.Oregon: st})
	ws := ids.New(ids.Workspace)
	if _, err := svc.CreateBucket(context.Background(), ws, "photos", objectstorage.Oregon); err != nil {
		t.Fatal(err)
	}
	return svc, ws
}

func TestPublishingABucketNeedsCanManageAndABucketIsResolvedInsideTheCallersWorkspace(t *testing.T) {
	svc, ws := newPhotosBucketForTest(t)
	other := ids.New(ids.Workspace)
	ctx := context.Background()
	callCtx := sessionCtx(ws)

	// A developer: can view and create, cannot manage.
	dev := newObjectStorageAdmin(&core.Base{Authz: &relationChecker{workspace: ws, held: map[string]bool{core.RelCanView: true, core.RelCanCreate: true, core.RelCanViewSensitive: true}}}, svc, nil, "onbex.co")
	if _, err := dev.SetBucketPublic(callCtx, ws, "photos", new(true)); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("a developer publishing a bucket = %v, want ErrForbidden", err)
	}
	if b, _ := svc.GetBucket(ctx, ws, "photos"); b.Public {
		t.Fatal("a refused publish made the bucket public")
	}
	// They can read whether it is public, and its facts.
	if got, err := dev.BucketPublic(callCtx, ws, "photos"); err != nil || got.Public || !strings.HasPrefix(got.Host, "pub-obk-") && !strings.HasPrefix(got.Host, "pub-") {
		t.Errorf("BucketPublic = %+v, %v", got, err)
	}
	info, err := dev.BucketInfo(callCtx, ws, "photos")
	if err != nil || info.Name != "photos" || info.Region != "oregon" || info.Objects != 0 {
		t.Errorf("BucketInfo = %+v, %v", info, err)
	}

	// An admin may publish and unpublish.
	admin := newObjectStorageAdmin(&core.Base{Authz: &relationChecker{workspace: ws, held: map[string]bool{core.RelCanView: true, core.RelCanCreate: true, core.RelCanManage: true}}}, svc, nil, "onbex.co")
	got, err := admin.SetBucketPublic(callCtx, ws, "photos", new(true))
	if err != nil || !got.Public || got.Host == "" {
		t.Fatalf("an admin publishing = %+v, %v", got, err)
	}
	if b, _ := svc.GetBucket(ctx, ws, "photos"); !b.Public {
		t.Error("the bucket is not public after an admin's publish")
	}
	if got, err := admin.SetBucketPublic(callCtx, ws, "photos", new(false)); err != nil || got.Public {
		t.Errorf("an admin unpublishing = %+v, %v", got, err)
	}
	// A deployment with no hosting domain cannot publish at all.
	noDomain := newObjectStorageAdmin(&core.Base{}, svc, nil, "")
	if _, err := noDomain.SetBucketPublic(callCtx, ws, "photos", new(true)); !errors.Is(err, objectstorage.ErrNoHostingDomain) {
		t.Errorf("publishing with no hosting domain = %v, want ErrNoHostingDomain", err)
	}
	// A bucket is resolved inside the named workspace, after the caller is
	// authorized on it: another workspace's is forbidden, never read, and a name
	// the workspace does not hold is not found.
	if _, err := admin.BucketInfo(sessionCtx(other), other, "photos"); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("another workspace's bucket = %v, want ErrForbidden", err)
	}
	if _, err := admin.BucketInfo(callCtx, ws, "nope"); !errors.Is(err, objectstorage.ErrBucketNotFound) {
		t.Errorf("a missing bucket = %v, want ErrBucketNotFound", err)
	}
}

// PUT .../public without enabled authorizes before it says so: a caller who may
// not publish reads 403 with one denied audit row, a bucket the workspace does
// not hold is 404, and an admin keeps the 400 (w34-routine/208).
func TestSetBucketPublicAuthorizesBeforeRequiringEnabled(t *testing.T) {
	svc, ws := newPhotosBucketForTest(t)
	foreign := ids.New(ids.Workspace)
	for _, tc := range []struct {
		name, workspace, bucket string
		held                    []string
		wantCode                int
		want                    string
		denied                  int
	}{
		{"a developer", ws, "photos", []string{core.RelCanView, core.RelCanCreate}, http.StatusForbidden, "FORBIDDEN", 1},
		{"another workspace's admin", foreign, "photos", []string{core.RelCanManage}, http.StatusForbidden, "FORBIDDEN", 1},
		{"an admin, missing bucket", ws, "nope", []string{core.RelCanManage}, http.StatusNotFound, "BUCKET_NOT_FOUND", 0},
		{"an admin", ws, "photos", []string{core.RelCanManage}, http.StatusBadRequest, "ENABLED_REQUIRED", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			held := map[string]bool{}
			for _, rel := range tc.held {
				held[rel] = true
			}
			sink := &fakeAuditSink{}
			mux := http.NewServeMux()
			newObjectStorageAdmin(&core.Base{Authz: &relationChecker{workspace: ws, held: held}, Audit: sink}, svc, nil, "onbex.co").RegisterREST(mux)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/v1/object-storage/"+tc.workspace+"/buckets/"+tc.bucket+"/public",
				strings.NewReader(`{}`)).WithContext(sessionCtx(tc.workspace)))
			if rec.Code != tc.wantCode || !strings.Contains(rec.Body.String(), tc.want) {
				t.Errorf("=> %d %s, want %d %s", rec.Code, rec.Body.String(), tc.wantCode, tc.want)
			}
			denied := 0
			for _, ev := range sink.events {
				if ev.Outcome == core.AuditDenied && ev.Verb == objectstorage.AuditVerbSetBucketPublic {
					denied++
				}
			}
			if denied != tc.denied {
				t.Errorf("recorded %+v, want %d denied rows", sink.events, tc.denied)
			}
			if b, err := svc.GetBucket(context.Background(), ws, "photos"); err != nil || b.Public {
				t.Errorf("a refused request left the bucket %+v, %v", b, err)
			}
		})
	}
}

// w9/m1017: a key made through an API key names that key's creator, and one
// whose creator names no person reads empty, never the client UUID.
func TestObjectAdminNamesAKeysCreatorByUsrID(t *testing.T) {
	a, repo, _ := newAdminForTest()
	const ws = "tea-aaaaaaaaaaaaaaaaaaaa"
	a.base.KeyCreators = coretest.KeyCreators{"key-live": "usr-alice", "key-orphan": ""}
	a.userIDs = coretest.UserIDs{"usr-alice": "own-a1a2b3c4d5e6f7g8h9i0"}
	for id, creator := range map[string]string{"s3k-1": "usr-alice", "s3k-2": "key-live", "s3k-3": "key-orphan", "s3k-4": "9f0c1d2e-0000-4000-8000-000000000000"} {
		repo.Keys[id] = store.ObjectAccessKey{ID: id, WorkspaceID: ws, Name: id, Permission: "readwrite", CreatedBy: creator, CreatedAt: time.Now()}
	}
	listed, err := a.ListAccessKeys(sessionCtx(ws), ws)
	if err != nil || len(listed) != 4 {
		t.Fatalf("list = %+v, %v", listed, err)
	}
	for _, k := range listed {
		want := map[string]string{"s3k-1": "usr-a1a2b3c4d5e6f7g8h9i0", "s3k-2": "usr-a1a2b3c4d5e6f7g8h9i0", "s3k-3": "", "s3k-4": ""}[k.ID]
		if k.CreatedBy != want {
			t.Errorf("key %s createdBy = %q, want %q", k.ID, k.CreatedBy, want)
		}
	}
}

// w22/m1211 (w34-routine/351): publishing a bucket serves its egress, so it
// waits out billing enforcement (409); unpublishing, and publishing a bucket
// already public, still stand, and a missing bucket is still not found.
func TestPublishingABucketWaitsOutBillingEnforcement(t *testing.T) {
	fake := fakes3.New(objectstorage.Oregon.Bucket())
	t.Cleanup(fake.Close)
	st := objectstorage.NewStore(objectstorage.Config{
		Endpoint: fake.URL, Region: "us-west-1", Bucket: objectstorage.Oregon.Bucket(), AccessKey: "a", SecretKey: "s", MaxAttempts: 1,
	})
	svc := objectstorage.NewService(&memObjectRepo{}, map[objectstorage.Region]objectstorage.Store{objectstorage.Oregon: st})
	ws := ids.New(ids.Workspace)
	ctx := context.Background()
	for _, name := range []string{"photos", "site"} {
		if _, err := svc.CreateBucket(ctx, ws, name, objectstorage.Oregon); err != nil {
			t.Fatal(err)
		}
	}
	base := &core.Base{Authz: &relationChecker{workspace: ws, held: map[string]bool{core.RelCanView: true, core.RelCanCreate: true, core.RelCanManage: true}}}
	admin := newObjectStorageAdmin(base, svc, nil, "onbex.co")
	callCtx := sessionCtx(ws)
	if _, err := admin.SetBucketPublic(callCtx, ws, "site", new(true)); err != nil {
		t.Fatal(err)
	}
	base.Billing = scalingBillingEnforced{}

	if _, err := admin.SetBucketPublic(callCtx, ws, "nope", new(true)); !errors.Is(err, objectstorage.ErrBucketNotFound) {
		t.Fatalf("publishing a missing bucket under enforcement = %v, want not found first", err)
	}
	if _, err := admin.SetBucketPublic(callCtx, ws, "photos", new(true)); !errors.Is(err, core.ErrBillingEnforced) {
		t.Fatalf("publishing under enforcement = %v, want BILLING_ENFORCED", err)
	}
	if b, _ := svc.GetBucket(ctx, ws, "photos"); b.Public {
		t.Fatal("a refused publish made the bucket public")
	}
	if got, err := admin.SetBucketPublic(callCtx, ws, "site", new(true)); err != nil || !got.Public {
		t.Fatalf("re-publishing a public bucket = %+v, %v; want it to stand", got, err)
	}
	if got, err := admin.SetBucketPublic(callCtx, ws, "site", new(false)); err != nil || got.Public {
		t.Fatalf("unpublishing under enforcement = %+v, %v; want it to stand", got, err)
	}
}
