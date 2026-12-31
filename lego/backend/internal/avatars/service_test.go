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

package avatars

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

type allowChecker struct{}

func (allowChecker) Check(context.Context, string, string, string) (bool, error) { return true, nil }

type workspaceResolver struct{}

func (workspaceResolver) Tenant(context.Context, core.Identity) (string, bool) {
	return "tea-acme", true
}
func (workspaceResolver) IsMember(context.Context, core.Identity, string) (bool, error) {
	return true, nil
}

// fakeStore is the two tables, in memory.
type fakeStore struct {
	owners  map[string]string
	slots   map[string]store.AvatarUpload // by string(hash)
	avatars map[core.AvatarOwner]store.Avatar
	putErr  error
	reads   int
	asked   int // owners the last batch read named
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		owners:  map[string]string{"identity-a": "own-d4a5cbbpdc73dcrkvg00", "identity-b": "own-d4a5cbbpdc73dcrkvgbb"},
		slots:   map[string]store.AvatarUpload{},
		avatars: map[core.AvatarOwner]store.Avatar{},
	}
}

func (f *fakeStore) OwnerIDForSubject(_ context.Context, subject string) (string, error) {
	return f.owners[subject], nil
}

func (f *fakeStore) CreateAvatarUpload(_ context.Context, u store.AvatarUpload) error {
	f.slots[string(u.TokenHash)] = u
	return nil
}

func (f *fakeStore) RedeemAvatarUpload(_ context.Context, hash []byte, now time.Time) (store.AvatarUpload, error) {
	u, ok := f.slots[string(hash)]
	delete(f.slots, string(hash))
	if !ok || !now.Before(u.ExpiresAt) {
		return store.AvatarUpload{}, store.ErrNotFound
	}
	return u, nil
}

func (f *fakeStore) PutAvatar(_ context.Context, a store.Avatar, _ string) error {
	if f.putErr != nil {
		return f.putErr
	}
	f.avatars[a.Owner] = a
	return nil
}

func (f *fakeStore) DeleteAvatar(_ context.Context, o core.AvatarOwner) (bool, error) {
	_, ok := f.avatars[o]
	delete(f.avatars, o)
	return ok, nil
}

func (f *fakeStore) AvatarByDownloadKey(_ context.Context, key string) (store.Avatar, error) {
	for _, a := range f.avatars {
		if a.DownloadKey == key {
			return a, nil
		}
	}
	return store.Avatar{}, store.ErrNotFound
}

func (f *fakeStore) AvatarDownloadKeys(_ context.Context, owners []core.AvatarOwner) (map[core.AvatarOwner]string, error) {
	f.reads++
	f.asked = len(owners)
	out := map[core.AvatarOwner]string{}
	for _, o := range owners {
		if a, ok := f.avatars[o]; ok {
			out[o] = a.DownloadKey
		}
	}
	return out, nil
}

const ownUserID = "usr-d4a5cbbpdc73dcrkvg00"

var accountA = core.AvatarOwner{ID: "own-d4a5cbbpdc73dcrkvg00", Type: core.AvatarTypeAccount}

func newService(st *fakeStore) *Service {
	return &Service{Base: &core.Base{Authz: allowChecker{}, Workspace: workspaceResolver{}}, Store: st, PublicURL: "https://api.bex.test/"}
}

func person(subject string) context.Context {
	return core.WithIdentity(context.Background(), core.Identity{Subject: subject, Method: core.MethodSession, Human: true})
}

func encodePNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{G: 90, A: 255})
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func encodeJPEG(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, 128, 128)), nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func routes(s *Service) *http.ServeMux {
	mux := http.NewServeMux()
	mux.Handle(UploadPattern, s.UploadHandler())
	mux.Handle(DownloadPattern, s.DownloadHandler())
	return mux
}

func serve(mux *http.ServeMux, method, url string, body []byte) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, url[strings.Index(url, "/v1/"):], bytes.NewReader(body))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func codeOf(err error) string {
	var coded *core.CodedError
	if errors.As(err, &coded) {
		return coded.Code
	}
	return ""
}

// Render's own documents (owner-*.js, 2026-11-26), unchanged.
const (
	renderPresign = `query avatarPresignedUpload(
    $avatarOwnerId: String!
    $avatarType: AvatarType!
    $avatarSizeBytes: Int!
  ) {
    avatarPresignedUpload(
      avatarOwnerId: $avatarOwnerId
      avatarType: $avatarType
      avatarSizeBytes: $avatarSizeBytes
    ) {
      url
      verb
    }
  }`
	renderDelete = `mutation deleteAvatar($avatarOwnerId: String!, $avatarType: AvatarType!) {
    deleteAvatar(avatarOwnerId: $avatarOwnerId, avatarType: $avatarType)
  }`
)

func TestRenderDocumentsUploadAndResetAnAvatar(t *testing.T) {
	st := newFakeStore()
	s := newService(st)
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: s.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: s.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := person("identity-a")
	img := encodeJPEG(t)
	res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: renderPresign,
		VariableValues: map[string]any{"avatarOwnerId": ownUserID, "avatarType": "ACCOUNT", "avatarSizeBytes": len(img)}})
	if len(res.Errors) != 0 {
		t.Fatal(res.Errors)
	}
	up := res.Data.(map[string]any)["avatarPresignedUpload"].(map[string]any)
	url := up["url"].(string)
	if up["verb"] != "PUT" || !strings.HasPrefix(url, "https://api.bex.test/v1/avatar-uploads/") {
		t.Fatalf("presigned upload = %v", up)
	}
	// The store keeps the token's hash, never the token.
	token := strings.TrimPrefix(url, "https://api.bex.test/v1/avatar-uploads/")
	if _, kept := st.slots[token]; kept || len(st.slots) != 1 {
		t.Fatalf("slots = %v", st.slots)
	}
	if rec := serve(routes(s), http.MethodPut, url, img); rec.Code != http.StatusOK {
		t.Fatalf("PUT = %d %s", rec.Code, rec.Body)
	}
	if a := st.avatars[accountA]; a.ContentType != "image/jpeg" || !bytes.Equal(a.Content, img) {
		t.Fatalf("stored = %+v", a)
	}
	res = graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: renderDelete,
		VariableValues: map[string]any{"avatarOwnerId": ownUserID, "avatarType": "ACCOUNT"}})
	if len(res.Errors) != 0 || res.Data.(map[string]any)["deleteAvatar"] != true || len(st.avatars) != 0 {
		t.Fatalf("deleteAvatar = %v %v, avatars %v", res.Data, res.Errors, st.avatars)
	}
}

func TestPresignedUploadRefusals(t *testing.T) {
	s := newService(newFakeStore())
	for name, tc := range map[string]struct {
		ctx   context.Context
		owner string
		kind  string
		size  int
		code  string
	}{
		"another person's account": {person("identity-b"), ownUserID, core.AvatarTypeAccount, 10, core.NotFoundCode},
		"an unknown account":       {person("identity-a"), "usr-nobody", core.AvatarTypeAccount, 10, core.NotFoundCode},
		"an API key": {core.WithIdentity(context.Background(), core.Identity{Subject: "key", Method: core.MethodOAuth2, ClientID: "key"}),
			ownUserID, core.AvatarTypeAccount, 10, "AVATAR_PERSON_REQUIRED"},
		"no type":          {person("identity-a"), ownUserID, "", 10, codeType},
		"an empty image":   {person("identity-a"), ownUserID, core.AvatarTypeAccount, 0, codeSize},
		"over 1 MiB":       {person("identity-a"), ownUserID, core.AvatarTypeAccount, store.MaxAvatarBytes + 1, codeSize},
		"workspace, empty": {person("identity-a"), "tea-acme", core.AvatarTypeWorkspace, 0, codeSize},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := s.PresignedUpload(tc.ctx, tc.owner, tc.kind, tc.size)
			if got := codeOf(err); got != tc.code {
				t.Fatalf("code = %q (%v), want %q", got, err, tc.code)
			}
		})
	}
	// The own- spelling of your own id is yours too.
	if _, err := s.PresignedUpload(person("identity-a"), accountA.ID, core.AvatarTypeAccount, 10); err != nil {
		t.Fatalf("own- id: %v", err)
	}
	// Without BEX_API_PUBLIC_URL the URL is a path on the API origin.
	s.PublicURL = ""
	up, err := s.PresignedUpload(person("identity-a"), ownUserID, core.AvatarTypeAccount, 10)
	if err != nil || !strings.HasPrefix(up.URL, "/v1/avatar-uploads/") {
		t.Fatalf("relative upload URL = %v, %v", up, err)
	}
}

// TestUploadWritesOnlyTheSlotsOwner is t008's "a presigned upload cannot be
// confirmed for another user's or workspace's key": the PUT names nothing but
// its token, and the token is bound to the owner it was minted for.
func TestUploadWritesOnlyTheSlotsOwner(t *testing.T) {
	st := newFakeStore()
	s := newService(st)
	mux := routes(s)
	img := encodePNG(t, 4, 4)
	ws, err := s.PresignedUpload(person("identity-a"), "tea-acme", core.AvatarTypeWorkspace, len(img))
	if err != nil {
		t.Fatal(err)
	}
	// A query string or a path naming another owner changes nothing.
	if rec := serve(mux, http.MethodPut, ws.URL+"?avatarOwnerId="+ownUserID+"&avatarType=ACCOUNT", img); rec.Code != http.StatusOK {
		t.Fatalf("PUT = %d %s", rec.Code, rec.Body)
	}
	if _, ok := st.avatars[core.WorkspaceAvatar("tea-acme")]; !ok || len(st.avatars) != 1 {
		t.Fatalf("avatars = %v, want only the workspace's", st.avatars)
	}
	// Spent: a second PUT on the same URL stores nothing.
	if rec := serve(mux, http.MethodPut, ws.URL, encodePNG(t, 4, 4)); rec.Code != http.StatusNotFound {
		t.Fatalf("second PUT = %d, want 404", rec.Code)
	}
	// A made-up token is the same 404 as a spent one.
	if rec := serve(mux, http.MethodPut, "/v1/avatar-uploads/"+strings.Repeat("A", 43), img); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown token = %d, want 404", rec.Code)
	}
	if rec := serve(mux, http.MethodPut, "/v1/avatar-uploads/short", img); rec.Code != http.StatusNotFound {
		t.Fatalf("malformed token = %d, want 404", rec.Code)
	}
}

// roles is a core.FreshChecker: who holds can_manage now. Its cached answers
// are always yes, so a decision that is not asked fresh fails the tests.
type roles struct {
	admins map[string]bool
	down   bool
}

func (r *roles) Check(context.Context, string, string, string) (bool, error) { return true, nil }

func (r *roles) CheckFresh(_ context.Context, user, _, _ string) (bool, error) {
	if r.down {
		return false, errors.New("openfga down")
	}
	return r.admins[strings.TrimPrefix(user, "user:")], nil
}

// auditLog is a core.AuditSink that, as Postgres does, keeps no row of a
// context that is over.
type auditLog struct{ rows []core.AuditEvent }

func (l *auditLog) Record(ctx context.Context, ev core.AuditEvent) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	l.rows = append(l.rows, ev)
	return nil
}

// without is workspaceResolver after one person left the workspace.
type without struct {
	workspaceResolver
	subject string
}

func (w without) IsMember(_ context.Context, id core.Identity, _ string) (bool, error) {
	return id.Subject != w.subject, nil
}

type creatorsDown struct{}

func (creatorsDown) APIKeyCreator(context.Context, string) (string, bool, error) {
	return "", false, errors.New("hydra down")
}

// TestWorkspaceUploadIsItsAdminsAtThePut: a workspace's image is its Admins' to
// set when the image arrives, not only when its URL was made, and a refused
// upload leaves the image as it was. An API key is held to its creator. The
// workspace's audit log has one row for the upload or its refusal and none for
// the URL, naming the URL's maker while they belong to the workspace, and the
// app whose token they made it with.
func TestWorkspaceUploadIsItsAdminsAtThePut(t *testing.T) {
	key := core.WithIdentity(context.Background(), core.Identity{Subject: "key-a", ClientID: "key-a", Method: core.MethodOAuth2})
	app := core.WithIdentity(context.Background(), core.Identity{Subject: "identity-a", Method: core.MethodOAuth2, Human: true, ClientID: "app-a",
		AcceptedAudience: "https://api.bex.test", CanonicalScopes: core.ScopeRead + " " + core.ScopeWrite})
	nothing := func(*Service, *roles) {}
	for name, tc := range map[string]struct {
		maker  context.Context
		change func(*Service, *roles) // between the mint and the PUT
		status int
		caller string // whom the row names
	}{
		"an Admin":           {person("identity-a"), nothing, http.StatusOK, "identity-a"},
		"no longer an Admin": {person("identity-a"), func(_ *Service, r *roles) { r.admins["identity-a"] = false }, http.StatusForbidden, "identity-a"},
		"no longer in the workspace": {person("identity-a"), func(s *Service, r *roles) {
			r.admins["identity-a"], s.Workspace = false, without{subject: "identity-a"}
		}, http.StatusForbidden, ""},
		"an Admin's app":       {app, nothing, http.StatusOK, "identity-a"},
		"a former Admin's app": {app, func(_ *Service, r *roles) { r.admins["identity-a"] = false }, http.StatusForbidden, "identity-a"},
		"a former member's app": {app, func(s *Service, r *roles) {
			r.admins["identity-a"], s.Workspace = false, without{subject: "identity-a"}
		}, http.StatusForbidden, ""},
		"an Admin's key":                   {key, nothing, http.StatusOK, "key-a"},
		"a key without the role":           {key, func(_ *Service, r *roles) { r.admins["key-a"] = false }, http.StatusForbidden, "key-a"},
		"a key whose creator lost it":      {key, func(_ *Service, r *roles) { r.admins["identity-a"] = false }, http.StatusForbidden, "key-a"},
		"the role cannot be read":          {person("identity-a"), func(_ *Service, r *roles) { r.down = true }, http.StatusServiceUnavailable, ""},
		"the key's creator cannot be read": {key, func(s *Service, _ *roles) { s.KeyCreators = creatorsDown{} }, http.StatusServiceUnavailable, ""},
	} {
		t.Run(name, func(t *testing.T) {
			st, log := newFakeStore(), &auditLog{}
			s := newService(st)
			s.Audit = log
			held := &roles{admins: map[string]bool{"identity-a": true, "key-a": true}}
			s.Authz, s.KeyCreators = held, coretest.KeyCreators{"key-a": "identity-a"}
			acme := core.WorkspaceAvatar("tea-acme")
			before := store.Avatar{Owner: acme, DownloadKey: "before"}
			st.avatars[acme] = before
			img := encodePNG(t, 4, 4)
			up, err := s.PresignedUpload(tc.maker, "tea-acme", core.AvatarTypeWorkspace, len(img))
			if err != nil {
				t.Fatal(err)
			}
			if len(log.rows) != 0 {
				t.Fatalf("the URL alone recorded %+v", log.rows)
			}
			tc.change(s, held)
			if rec := serve(routes(s), http.MethodPut, up.URL, img); rec.Code != tc.status {
				t.Fatalf("PUT = %d %s, want %d", rec.Code, rec.Body, tc.status)
			}
			if kept := st.avatars[acme].DownloadKey == before.DownloadKey; kept == (tc.status == http.StatusOK) {
				t.Fatalf("PUT = %d, image unchanged = %v", tc.status, kept)
			}
			outcome, decided := map[int]core.AuditOutcome{http.StatusOK: core.AuditAllowed, http.StatusForbidden: core.AuditDenied}[tc.status]
			if !decided {
				if len(log.rows) != 0 {
					t.Fatalf("an upload nobody could decide recorded %+v", log.rows)
				}
				return
			}
			if len(log.rows) != 1 {
				t.Fatalf("rows = %+v, want one", log.rows)
			}
			maker, _ := core.IdentityFrom(tc.maker)
			if ev := log.rows[0]; ev.Verb != AuditVerbUploadAvatar || ev.Outcome != outcome || ev.Resource != core.WorkspaceObject("tea-acme") ||
				ev.Caller != tc.caller || ev.CallerMethod != maker.Method || ev.Relation != core.RelCanManage {
				t.Fatalf("row = %+v, want %s by %q", ev, outcome, tc.caller)
			}
			var token core.AuditEvent
			if tc.caller != "" {
				maker.AttachOAuthProvenance(&token)
			}
			if ev := log.rows[0]; ev.OAuthClientID != token.OAuthClientID || ev.OAuthAudience != token.OAuthAudience || !slices.Equal(ev.OAuthScopes, token.OAuthScopes) {
				t.Fatalf("row = %+v, want the app and grant of %+v", ev, token)
			}
		})
	}
}

// TestUploadToAnOlderReplicasURL: during a rollout an older replica makes URLs
// that say nothing of how their maker was signed in. The upload is stored, and
// its row names the maker as their stored identity does.
func TestUploadToAnOlderReplicasURL(t *testing.T) {
	st, log := newFakeStore(), &auditLog{}
	s := newService(st)
	s.Audit = log
	s.KeyCreators = coretest.KeyCreators{"key-a": "identity-a"}
	img := encodePNG(t, 4, 4)
	for subject, method := range map[string]string{"identity-a": core.MethodSession, "key-a": core.MethodOAuth2} {
		token, hash, err := newUploadToken()
		if err != nil {
			t.Fatal(err)
		}
		st.slots[string(hash)] = store.AvatarUpload{TokenHash: hash, Owner: core.WorkspaceAvatar("tea-acme"),
			SizeBytes: len(img), Subject: subject, ExpiresAt: s.Now().Add(UploadTTL)}
		log.rows = nil
		if rec := serve(routes(s), http.MethodPut, UploadPath+token, img); rec.Code != http.StatusOK {
			t.Fatalf("%s: PUT = %d %s", subject, rec.Code, rec.Body)
		}
		if len(log.rows) != 1 || log.rows[0].Caller != subject || log.rows[0].CallerMethod != method {
			t.Fatalf("%s: rows = %+v, want one by %s", subject, log.rows, method)
		}
	}
}

// TestOnlyAChangedWorkspaceImageIsRecorded: an upload that stored nothing, and
// a person's own avatar, which is in no workspace, leave the audit log as it
// was; a refused URL leaves its denial.
func TestOnlyAChangedWorkspaceImageIsRecorded(t *testing.T) {
	st, log := newFakeStore(), &auditLog{}
	s := newService(st)
	s.Audit = log
	img := encodePNG(t, 4, 4)
	for name, tc := range map[string]struct {
		owner, kind string
		body        []byte
		putErr      error
		status      int
	}{
		"not the size asked for": {"tea-acme", core.AvatarTypeWorkspace, img[:10], nil, http.StatusBadRequest},
		"not an image":           {"tea-acme", core.AvatarTypeWorkspace, make([]byte, len(img)), nil, http.StatusBadRequest},
		"a workspace now gone":   {"tea-acme", core.AvatarTypeWorkspace, img, store.ErrNotFound, http.StatusNotFound},
		"a store that is down":   {"tea-acme", core.AvatarTypeWorkspace, img, errors.New("postgres down"), http.StatusInternalServerError},
		"a person's own avatar":  {ownUserID, core.AvatarTypeAccount, img, nil, http.StatusOK},
	} {
		t.Run(name, func(t *testing.T) {
			up, err := s.PresignedUpload(person("identity-a"), tc.owner, tc.kind, len(img))
			if err != nil {
				t.Fatal(err)
			}
			st.putErr = tc.putErr
			if rec := serve(routes(s), http.MethodPut, up.URL, tc.body); rec.Code != tc.status {
				t.Fatalf("PUT = %d %s, want %d", rec.Code, rec.Body, tc.status)
			}
			if len(log.rows) != 0 {
				t.Fatalf("rows = %+v, want none", log.rows)
			}
		})
	}
	s.Authz = &roles{}
	if _, err := s.PresignedUpload(person("identity-a"), "tea-acme", core.AvatarTypeWorkspace, len(img)); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("a URL asked for without the role: %v, want ErrForbidden", err)
	}
	if len(log.rows) != 1 || log.rows[0].Verb != "avatars.PresignedUpload" || log.rows[0].Outcome != core.AuditDenied || log.rows[0].Caller != "identity-a" {
		t.Fatalf("rows = %+v, want the URL's denial", log.rows)
	}
}

// TestAStoredImageIsRecordedAfterItsClientLeft: the row outlives the request
// that earned it.
func TestAStoredImageIsRecordedAfterItsClientLeft(t *testing.T) {
	log := &auditLog{}
	st := &leavingStore{fakeStore: newFakeStore()}
	s := newService(st.fakeStore)
	s.Store, s.Audit = st, log
	img := encodePNG(t, 4, 4)
	up, err := s.PresignedUpload(person("identity-a"), "tea-acme", core.AvatarTypeWorkspace, len(img))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	st.leave = cancel
	req := httptest.NewRequest(http.MethodPut, up.URL[strings.Index(up.URL, "/v1/"):], bytes.NewReader(img)).WithContext(ctx)
	routes(s).ServeHTTP(httptest.NewRecorder(), req)
	if ctx.Err() == nil || len(log.rows) != 1 {
		t.Fatalf("client gone = %v, rows = %+v, want one", ctx.Err(), log.rows)
	}
}

// leavingStore is a fakeStore whose client hangs up as its image is stored.
type leavingStore struct {
	*fakeStore
	leave context.CancelFunc
}

func (s *leavingStore) PutAvatar(ctx context.Context, a store.Avatar, subject string) error {
	defer s.leave()
	return s.fakeStore.PutAvatar(ctx, a, subject)
}

// TestAccountUploadDependsOnNoRole: a person's own avatar stays theirs to set,
// whatever they are in any workspace.
func TestAccountUploadDependsOnNoRole(t *testing.T) {
	st := newFakeStore()
	s := newService(st)
	img := encodePNG(t, 4, 4)
	up, err := s.PresignedUpload(person("identity-a"), ownUserID, core.AvatarTypeAccount, len(img))
	if err != nil {
		t.Fatal(err)
	}
	s.Authz = &roles{}
	if rec := serve(routes(s), http.MethodPut, up.URL, img); rec.Code != http.StatusOK {
		t.Fatalf("PUT = %d %s", rec.Code, rec.Body)
	}
}

func TestUploadRefusesWhatIsNotAnAvatar(t *testing.T) {
	st := newFakeStore()
	s := newService(st)
	mux := routes(s)
	huge := encodePNG(t, maxDimension+1, 1)
	for name, body := range map[string][]byte{
		"html":               []byte("<html><script>alert(1)</script></html>"),
		"svg":                []byte(`<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"/>`),
		"truncated png":      encodePNG(t, 4, 4)[:20],
		"too wide to be one": huge,
	} {
		t.Run(name, func(t *testing.T) {
			up, err := s.PresignedUpload(person("identity-a"), ownUserID, core.AvatarTypeAccount, len(body))
			if err != nil {
				t.Fatal(err)
			}
			if rec := serve(mux, http.MethodPut, up.URL, body); rec.Code != http.StatusBadRequest {
				t.Fatalf("PUT = %d, want 400", rec.Code)
			}
			if len(st.avatars) != 0 {
				t.Fatal("a refused body was stored")
			}
		})
	}
	// A body that is not the size the URL was minted for, either way.
	img := encodePNG(t, 4, 4)
	for _, size := range []int{len(img) - 1, len(img) + 1} {
		up, err := s.PresignedUpload(person("identity-a"), ownUserID, core.AvatarTypeAccount, size)
		if err != nil {
			t.Fatal(err)
		}
		if rec := serve(mux, http.MethodPut, up.URL, img); rec.Code != http.StatusBadRequest {
			t.Fatalf("PUT %d bytes on a %d-byte URL = %d, want 400", len(img), size, rec.Code)
		}
	}
	// An expired URL is gone.
	up, err := s.PresignedUpload(person("identity-a"), ownUserID, core.AvatarTypeAccount, len(img))
	if err != nil {
		t.Fatal(err)
	}
	s.Clock = func() time.Time { return time.Now().Add(UploadTTL + time.Second) }
	if rec := serve(mux, http.MethodPut, up.URL, img); rec.Code != http.StatusNotFound {
		t.Fatalf("expired PUT = %d, want 404", rec.Code)
	}
}

func TestDownloadServesAnInertImage(t *testing.T) {
	st := newFakeStore()
	s := newService(st)
	img := encodePNG(t, 2, 2)
	st.avatars[accountA] = store.Avatar{Owner: accountA, DownloadKey: "k1", ContentType: "image/png", Content: img}
	rec := serve(routes(s), http.MethodGet, "/v1/avatars/k1", nil)
	h := rec.Result().Header
	if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), img) {
		t.Fatalf("GET = %d (%d bytes)", rec.Code, rec.Body.Len())
	}
	for k, want := range map[string]string{
		"Content-Type":                 "image/png",
		"X-Content-Type-Options":       "nosniff",
		"Content-Security-Policy":      "default-src 'none'; sandbox",
		"Cache-Control":                "public, max-age=31536000, immutable",
		"Cross-Origin-Resource-Policy": "cross-origin",
	} {
		if got := h.Get(k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
	if rec := serve(routes(s), http.MethodGet, "/v1/avatars/nope", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("missing key = %d %v", rec.Code, rec.Result().Header)
	}
}

type member struct{ ID string }

// TestAvatarDownloadFieldsReadInOneQuery is the batch: a list of objects that
// each show an avatar costs one store read, whatever its length.
func TestAvatarDownloadFieldsReadInOneQuery(t *testing.T) {
	st := newFakeStore()
	s := newService(st)
	st.avatars[accountA] = store.Avatar{Owner: accountA, DownloadKey: "k1"}
	memberType := graphql.NewObject(graphql.ObjectConfig{Name: "M", Fields: graphql.Fields{
		"avatarDownload": gqlutil.AvatarDownloadField(func(m member) core.AvatarOwner { return core.AccountAvatar(m.ID) }),
	}})
	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: graphql.Fields{
		"members": &graphql.Field{Type: graphql.NewList(memberType), Resolve: func(graphql.ResolveParams) (any, error) {
			return []member{{ownUserID}, {"usr-d4a5cbbpdc73dcrkvgbb"}, {"usr-d4a5cbbpdc73dcrkvgcc"}}, nil
		}},
	}})})
	if err != nil {
		t.Fatal(err)
	}
	ctx := core.WithAvatarBatch(context.Background(), core.NewAvatarBatch(s.URLs()))
	res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: `{ members { avatarDownload { url } } a: members { avatarDownload { url } } }`})
	if len(res.Errors) != 0 {
		t.Fatal(res.Errors)
	}
	list := res.Data.(map[string]any)["members"].([]any)
	first, _ := list[0].(map[string]any)["avatarDownload"].(map[string]any)
	if first["url"] != "https://api.bex.test/v1/avatars/k1" || list[1].(map[string]any)["avatarDownload"] != nil {
		t.Fatalf("members = %v", list)
	}
	if st.reads != 1 || st.asked != 3 {
		t.Fatalf("%d store reads naming %d owners for six avatar fields of three people, want 1 naming 3", st.reads, st.asked)
	}
}
