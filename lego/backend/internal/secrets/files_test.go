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

package secrets

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
)

func TestSecretFiles_RoundTripAndProjection(t *testing.T) {
	store := newFakeSecretStore()
	svc := newService(store, sampleApp("web"))
	ctx := context.Background()

	// Set one file: stored, materialized into <svc>-files, App mounts it + rolls.
	if _, err := svc.SetSecretFile(ctx, "web", "ca.pem", "----CERT----"); err != nil {
		t.Fatalf("SetSecretFile: %v", err)
	}
	if store.m[filesPath("web")]["ca.pem"] != "----CERT----" {
		t.Fatalf("store not written: %+v", store.m[filesPath("web")])
	}
	sec := getSecret(t, svc.Client, "web-files")
	if string(sec.Data["ca.pem"]) != "----CERT----" {
		t.Fatalf("file not materialized: %+v", sec.Data)
	}
	if len(sec.OwnerReferences) != 1 || sec.OwnerReferences[0].Name != "web" {
		t.Fatalf("files Secret should be App-owned: %+v", sec.OwnerReferences)
	}
	app := getApp(t, svc.Client, "web")
	if !slices.Contains(app.Spec.FilesFromSecrets, "web-files") || app.Spec.RestartedAt == "" {
		t.Fatalf("app should mount <svc>-files and roll: %+v", app.Spec)
	}

	// List is names-only; single GET reveals content.
	list, err := svc.ListSecretFiles(ctx, "web")
	if err != nil || len(list) != 1 || list[0].Name != "ca.pem" {
		t.Fatalf("ListSecretFiles names-only: %+v err=%v", list, err)
	}
	one, err := svc.GetSecretFile(ctx, "web", "ca.pem")
	if err != nil || one.Content != "----CERT----" {
		t.Fatalf("GetSecretFile: %+v err=%v", one, err)
	}
	if _, err := svc.GetSecretFile(ctx, "web", "missing"); !errors.Is(err, core.ErrNotFound) || err.Error() != "secret file not found" {
		t.Errorf("unknown file => \"secret file not found\" (w4/154), got %v", err)
	}

	// Deleting the last file empties the Secret, which stays as the record of
	// its revision (w5/106), and drops the mount reference.
	if err := svc.DeleteSecretFile(ctx, "web", "ca.pem"); err != nil {
		t.Fatalf("DeleteSecretFile: %v", err)
	}
	if data := secretData(t, svc.Client, "web-files"); len(data) != 0 {
		t.Errorf("<svc>-files Secret should be empty once its last file goes, got %v", data)
	}
	app = getApp(t, svc.Client, "web")
	if slices.Contains(app.Spec.FilesFromSecrets, "web-files") {
		t.Errorf("mount reference should be removed once empty: %+v", app.Spec.FilesFromSecrets)
	}
}

func TestSeedSecretFilesWritesAllFilesTogether(t *testing.T) {
	store := newFakeSecretStore()
	svc := newService(store, sampleApp("web"))
	ctx := context.Background()
	files := []core.SecretFile{
		{Name: "ca.pem", Content: "CERT"},
		{Name: "config.json", Content: `{"enabled":true}`},
	}
	if err := svc.SeedSecretFiles(ctx, "web", files); err != nil {
		t.Fatalf("SeedSecretFiles: %v", err)
	}
	got, err := store.Get(ctx, filesPath("web"))
	if err != nil {
		t.Fatal(err)
	}
	if got["ca.pem"] != "CERT" || got["config.json"] != `{"enabled":true}` {
		t.Fatalf("stored files = %#v", got)
	}
	app := getApp(t, svc.Client, "web")
	if len(app.Spec.FilesFromSecrets) != 1 || app.Spec.FilesFromSecrets[0] != "web-files" {
		t.Fatalf("files projection = %#v", app.Spec.FilesFromSecrets)
	}
}

func TestPrepareSecretFilesMakesProjectionPartOfFirstAppRevision(t *testing.T) {
	store := newFakeSecretStore()
	svc := newService(store)
	ctx := context.Background()
	app := sampleApp("web")
	app.UID = types.UID("app-uid")
	files := []core.SecretFile{{Name: "token", Content: "first-boot-secret"}}

	if err := svc.prepareSecretFiles(ctx, "web", app, files); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(app.Spec.FilesFromSecrets, "web-files") {
		t.Fatalf("App spec did not reference prepared projection: %#v", app.Spec.FilesFromSecrets)
	}
	secret := getSecret(t, svc.Client, "web-files")
	if string(secret.Data["token"]) != "first-boot-secret" || len(secret.OwnerReferences) != 0 {
		t.Fatalf("prepared Secret = data %#v owners %#v", secret.Data, secret.OwnerReferences)
	}
	if err := svc.Client.Create(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := svc.commitSecretFiles(ctx, "web", app); err != nil {
		t.Fatal(err)
	}
	secret = getSecret(t, svc.Client, "web-files")
	if len(secret.OwnerReferences) != 1 || secret.OwnerReferences[0].UID != app.UID {
		t.Fatalf("committed Secret owner = %#v", secret.OwnerReferences)
	}
}

func TestSecretFiles_ReaderSeamAndValidation(t *testing.T) {
	store := newFakeSecretStore()
	svc := newService(store, sampleApp("web"))
	ctx := context.Background()

	// Invalid name (a path) => ErrBadRequest, content never leaks, nothing stored.
	_, err := svc.SetSecretFile(ctx, "web", "etc/passwd", "topsecret")
	if !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("want ErrBadRequest, got %v", err)
	}
	if strings.Contains(err.Error(), "topsecret") {
		t.Errorf("error must not carry the content: %v", err)
	}
	if _, ok := store.m[filesPath("web")]; ok {
		t.Error("invalid write should not have stored anything")
	}

	// Reader seam: names-only list, content on demand.
	if _, err := svc.SetSecretFile(ctx, "web", "token", "abc"); err != nil {
		t.Fatalf("seed: %v", err)
	}
	names, err := svc.SecretFileNames(ctx, "web")
	if err != nil || len(names) != 1 || names[0].Name != "token" || names[0].Content != "" || names[0].ID != "token" {
		t.Fatalf("SecretFileNames: %+v err=%v", names, err)
	}
	got, err := svc.SecretFileContent(ctx, "web", "token")
	if err != nil || got.Content != "abc" {
		t.Fatalf("SecretFileContent: %+v err=%v", got, err)
	}
}

// The GraphQL reveal seams (Service.envVar, Service.secretFile) answer a
// scoped API key only when its grant covers "View environment variables and
// secret files", whatever the gate in front of them decided.
func TestValueRevealSeamsNeedTheKeyGrant(t *testing.T) {
	store := newFakeSecretStore()
	store.m[envPath("web")] = map[string]string{"FOO": "env-s3cret"}
	store.m[filesPath("web")] = map[string]string{"a.txt": "file-s3cret"}
	svc := newService(store, sampleApp("web"))
	grants := coretest.KeyGrants{"key-1": core.KeyGrantFromEntries([]string{"services:read"})}
	svc.KeyGrants = grants
	key := core.WithIdentity(context.Background(), core.Identity{Subject: "key-1", ClientID: "key-1", Method: core.MethodOAuth2})

	refused := func(err error) bool {
		var coded *core.CodedError
		return errors.As(err, &coded) && coded.Code == core.KeyPermissionDeniedCode
	}
	if v, err := svc.EnvVarValue(key, "web", "FOO"); !refused(err) || v.Value != "" {
		t.Errorf("Services Read only key EnvVarValue = %+v, %v; want the grant refusal", v, err)
	}
	if f, err := svc.SecretFileContent(key, "web", "a.txt"); !refused(err) || f.Content != "" {
		t.Errorf("Services Read only key SecretFileContent = %+v, %v; want the grant refusal", f, err)
	}

	grants["key-1"] = core.KeyGrantFromEntries([]string{"services:read", "services_env:read"})
	if v, err := svc.EnvVarValue(key, "web", "FOO"); err != nil || v.Value != "env-s3cret" {
		t.Errorf("granted key EnvVarValue = %+v, %v", v, err)
	}
	if f, err := svc.SecretFileContent(key, "web", "a.txt"); err != nil || f.Content != "file-s3cret" {
		t.Errorf("granted key SecretFileContent = %+v, %v", f, err)
	}
}

// untouchedStore fails the test on any read or write: the store a refused
// caller must never reach.
type untouchedStore struct{ t *testing.T }

func (u untouchedStore) Get(_ context.Context, path string) (map[string]string, error) {
	u.t.Errorf("store read %s", path)
	return nil, errors.New("store read")
}

func (u untouchedStore) Put(_ context.Context, path string, _ map[string]string) error {
	u.t.Errorf("store write %s", path)
	return errors.New("store write")
}

func (u untouchedStore) Delete(_ context.Context, path string) error {
	u.t.Errorf("store delete %s", path)
	return errors.New("store delete")
}

func (u untouchedStore) List(_ context.Context, path string) ([]string, error) {
	u.t.Errorf("store list %s", path)
	return nil, errors.New("store list")
}

// w36/m921: a service's variable and secret-file names are Render's "View
// environment variables and secret files" as much as its values are, so the
// name seams (GraphQL envVarKeys and secretFileNames, the Blueprint's
// ListEnvVarNames, the rollback comparison's EnvironmentKeysAccess) refuse a
// key without services_env: read before the store is read, and a granted key
// reads them as before.
func TestNameSeamsNeedTheKeyGrantBeforeAnyStoreRead(t *testing.T) {
	grants := coretest.KeyGrants{"key-1": core.KeyGrantFromEntries([]string{"services:read"})}
	key := core.WithIdentity(context.Background(), core.Identity{Subject: "key-1", ClientID: "key-1", Method: core.MethodOAuth2})
	refused := newService(untouchedStore{t}, sampleApp("web"))
	refused.KeyGrants = grants
	denied := func(seam string, err error) {
		t.Helper()
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != core.KeyPermissionDeniedCode {
			t.Errorf("Services Read only key %s = %v, want the %s refusal", seam, err, core.KeyServicesEnv)
			return
		}
		if required, _ := coded.Params["required"].([]string); !slices.Equal(required, []string{string(core.KeyServicesEnv)}) {
			t.Errorf("Services Read only key %s refusal requires %v, want [%s]", seam, required, core.KeyServicesEnv)
		}
	}
	keys, err := refused.EnvVarKeys(key, "web")
	denied("EnvVarKeys", err)
	files, err := refused.SecretFileNames(key, "web")
	denied("SecretFileNames", err)
	names, err := refused.ListEnvVarNames(key, "web")
	denied("ListEnvVarNames", err)
	denied("EnvironmentKeysAccess", EnvironmentKeysAccess(refused)(key, "web"))
	if len(keys)+len(files)+len(names) != 0 {
		t.Errorf("a refused key got names: %v %v %v", keys, files, names)
	}

	store := newFakeSecretStore()
	store.m[envPath("web")] = map[string]string{"FOO": "env-s3cret"}
	store.m[filesPath("web")] = map[string]string{"a.txt": "file-s3cret"}
	svc := newService(store, sampleApp("web"))
	svc.KeyGrants = grants
	grants["key-1"] = core.KeyGrantFromEntries([]string{"services:read", "services_env:read"})
	for _, ctx := range []context.Context{key, context.Background()} {
		if keys, err := svc.EnvVarKeys(ctx, "web"); err != nil || len(keys) != 1 || keys[0].Key != "FOO" || keys[0].Value != "" {
			t.Errorf("EnvVarKeys = %+v, %v; want FOO without its value", keys, err)
		}
		if files, err := svc.SecretFileNames(ctx, "web"); err != nil || len(files) != 1 || files[0].Name != "a.txt" || files[0].Content != "" {
			t.Errorf("SecretFileNames = %+v, %v; want a.txt without its content", files, err)
		}
		if names, err := svc.ListEnvVarNames(ctx, "web"); err != nil || !slices.Equal(names, []string{"FOO"}) {
			t.Errorf("ListEnvVarNames = %v, %v; want [FOO]", names, err)
		}
		if err := EnvironmentKeysAccess(svc)(ctx, "web"); err != nil {
			t.Errorf("EnvironmentKeysAccess = %v", err)
		}
	}
}

func TestSecretFiles_Authorization(t *testing.T) {
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "c1", Method: "oauth2"})
	chk := &fakeChecker{allow: false}
	svc := &Service{Base: &core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default", Authz: chk}, Store: newFakeSecretStore()}

	if _, err := svc.ListSecretFiles(ctx, "web"); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("list deny: %v", err)
	}
	if chk.lastRelation != core.RelCanViewSensitive {
		t.Errorf("read checked %s, want can_view_sensitive", chk.lastRelation)
	}
	if _, err := svc.SetSecretFile(ctx, "web", "f", "v"); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("write deny: %v", err)
	}
	if chk.lastRelation != core.RelCanCreate {
		t.Errorf("write checked %s, want can_create", chk.lastRelation)
	}
}

// seedSecretFiles adds the given files (empty content) to a service in one loop,
// so a paging test has a stable name-sorted set to walk.
func seedSecretFiles(t *testing.T, svc *Service, service string, names ...string) {
	t.Helper()
	for _, name := range names {
		if _, err := svc.SetSecretFile(context.Background(), service, name, "x"); err != nil {
			t.Fatalf("seed %s: %v", name, err)
		}
	}
}

func TestListSecretFilesPageVisitsEveryNameExactlyOnce(t *testing.T) {
	svc := newService(newFakeSecretStore(), sampleApp("web"))
	ctx := context.Background()
	// Insert out of order; the store is name-sorted so the cursor is stable.
	seedSecretFiles(t, svc, "web", "e.pem", "a.pem", "d.pem", "b.pem", "c.pem")

	var got []string
	cursor := ""
	for {
		page, err := svc.ListSecretFilesPage(ctx, "web", cursor, 2)
		if err != nil {
			t.Fatal(err)
		}
		if len(page) == 0 {
			break
		}
		if len(page) > 2 {
			t.Fatalf("page of %d exceeds the requested limit", len(page))
		}
		for _, f := range page {
			got = append(got, f.Name)
		}
		cursor = page[len(page)-1].Name
	}
	if want := []string{"a.pem", "b.pem", "c.pem", "d.pem", "e.pem"}; !slices.Equal(got, want) {
		t.Fatalf("paged names = %v, want %v", got, want)
	}
	// Omitting both params keeps the pre-pagination full-list behavior.
	all, err := svc.ListSecretFilesPage(ctx, "web", "", 0)
	if err != nil || len(all) != 5 {
		t.Fatalf("omitted pagination = %d files, %v; want all 5", len(all), err)
	}
}

// TestListSecretFilesPageStableUnderInterleavedWrites is the m10 stable-name
// property applied to secret files: because the cursor is the file NAME (not an
// index) over a name-sorted list, writes that land between two page fetches
// never re-emit an already-seen file nor skip a not-yet-seen one. A new file
// sorting *before* the cursor is correctly not re-returned; one sorting *after*
// is picked up; a delete of an unreached file is respected — all without
// duplicates.
func TestListSecretFilesPageStableUnderInterleavedWrites(t *testing.T) {
	svc := newService(newFakeSecretStore(), sampleApp("web"))
	ctx := context.Background()
	seedSecretFiles(t, svc, "web", "a.pem", "b.pem", "c.pem", "d.pem", "e.pem")

	// Page 1 (limit 2) => a.pem, b.pem; resume cursor is b.pem.
	page1, err := svc.ListSecretFilesPage(ctx, "web", "", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(page1) != 2 || page1[0].Name != "a.pem" || page1[1].Name != "b.pem" {
		t.Fatalf("page1 = %+v, want [a.pem b.pem]", page1)
	}
	cursor := page1[len(page1)-1].Name

	// Interleave writes before resuming: one insert in the already-passed range
	// (< cursor), one in the unseen range (> cursor), and a delete of an unseen
	// file. None of these must corrupt the resume.
	seedSecretFiles(t, svc, "web", "aa.pem") // sorts before the cursor
	seedSecretFiles(t, svc, "web", "cc.pem") // sorts after the cursor, unseen
	if err := svc.DeleteSecretFile(ctx, "web", "d.pem"); err != nil {
		t.Fatal(err)
	}

	// Resume to completion; collect every name the tail yields.
	var tail []string
	for {
		page, err := svc.ListSecretFilesPage(ctx, "web", cursor, 2)
		if err != nil {
			t.Fatal(err)
		}
		if len(page) == 0 {
			break
		}
		for _, f := range page {
			tail = append(tail, f.Name)
		}
		cursor = page[len(page)-1].Name
	}

	// c.pem, the freshly-inserted cc.pem, and e.pem — d.pem deleted; the
	// before-cursor aa.pem must never resurface; no duplicates.
	if want := []string{"c.pem", "cc.pem", "e.pem"}; !slices.Equal(tail, want) {
		t.Fatalf("resumed tail = %v, want %v (stable-name property violated)", tail, want)
	}
	if slices.Contains(tail, "aa.pem") {
		t.Fatal("a file inserted before the cursor was wrongly re-emitted")
	}
}

func TestListSecretFilesPageBoundaries(t *testing.T) {
	svc := newService(newFakeSecretStore(), sampleApp("web"))
	ctx := context.Background()
	seedSecretFiles(t, svc, "web", "a.pem", "b.pem", "c.pem")

	// A negative limit is a bad request (mirrors ListEnvVarsPage).
	if _, err := svc.ListSecretFilesPage(ctx, "web", "", -1); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("negative limit err = %v, want ErrBadRequest", err)
	}
	// An over-limit request is clamped to the API maximum, not rejected.
	big, err := svc.ListSecretFilesPage(ctx, "web", "", core.MaxPageLimit+50)
	if err != nil || len(big) != 3 {
		t.Fatalf("over-limit clamp = %d files, %v; want the whole 3-file set", len(big), err)
	}
	// An unknown/expired cursor yields an empty tail, never a wraparound.
	if tail, err := svc.ListSecretFilesPage(ctx, "web", "zzz.pem", 10); err != nil || len(tail) != 0 {
		t.Fatalf("unknown cursor = %d files, %v; want empty tail", len(tail), err)
	}
	// A cursor with no explicit limit falls back to Render's default page size.
	if page, err := svc.ListSecretFilesPage(ctx, "web", "", 0); err != nil || len(page) != 3 {
		t.Fatalf("cursor default page unexpected: %d, %v", len(page), err)
	}
	// The last item's cursor pages past the end to an empty tail.
	if tail, err := svc.ListSecretFilesPage(ctx, "web", "c.pem", 2); err != nil || len(tail) != 0 {
		t.Fatalf("last cursor = %d files, %v; want empty tail", len(tail), err)
	}
}

func TestREST_SecretFiles(t *testing.T) {
	store := newFakeSecretStore()
	svc := newService(store, sampleApp("web"))

	// PUT one => bare {name, content}; store + materialize.
	var one SecretFileView
	_ = json.Unmarshal(serveREST(svc, "PUT", "/v1/services/web/secret-files/ca.pem", `{"content":"X"}`).Body.Bytes(), &one)
	if one.Name != "ca.pem" || one.Content != "X" {
		t.Fatalf("PUT secret file shape: %+v", one)
	}
	// GET list => Render cursor envelope; each file carries its content, which
	// Render's secretFile schema requires (w8/182).
	var list []secretFileContentWithCursor
	listBody := serveREST(svc, "GET", "/v1/services/web/secret-files", "").Body.Bytes()
	_ = json.Unmarshal(listBody, &list)
	if len(list) != 1 || list[0].SecretFile.Name != "ca.pem" || list[0].SecretFile.Content != "X" || list[0].Cursor == "" {
		t.Fatalf("list envelope with content: %+v", list)
	}
	// GET one => content; unknown => 404.
	_ = json.Unmarshal(serveREST(svc, "GET", "/v1/services/web/secret-files/ca.pem", "").Body.Bytes(), &one)
	if one.Content != "X" {
		t.Fatalf("single GET content: %+v", one)
	}
	if serveREST(svc, "GET", "/v1/services/web/secret-files/nope", "").Code != 404 {
		t.Error("unknown file => 404")
	}

	// Add a second file so the cursor/limit contract has something to page.
	seedSecretFiles(t, svc, "web", "db.pem")
	// Requested pagination is cursor-exclusive; omitting both params remains the
	// pre-pagination full-list behavior (the env-vars route's exact semantics).
	var firstPage, secondPage []secretFileWithCursor
	_ = json.Unmarshal(serveREST(svc, "GET", "/v1/services/web/secret-files?limit=1", "").Body.Bytes(), &firstPage)
	if len(firstPage) != 1 {
		t.Fatalf("first page = %+v, want one item", firstPage)
	}
	_ = json.Unmarshal(serveREST(svc, "GET", "/v1/services/web/secret-files?limit=1&cursor="+firstPage[0].Cursor, "").Body.Bytes(), &secondPage)
	if len(secondPage) != 1 || secondPage[0].SecretFile.Name == firstPage[0].SecretFile.Name {
		t.Fatalf("second page = %+v after %+v", secondPage, firstPage)
	}
	var unpaged []secretFileWithCursor
	_ = json.Unmarshal(serveREST(svc, "GET", "/v1/services/web/secret-files", "").Body.Bytes(), &unpaged)
	if len(unpaged) != 2 {
		t.Fatalf("unpaged list = %+v, want the complete two-item set", unpaged)
	}

	// DELETE => 204 on the canonical service route.
	if serveREST(svc, "DELETE", "/v1/services/web/secret-files/ca.pem", "").Code != 204 {
		t.Error("delete via canonical service route => 204")
	}
}

func TestREST_SecretFilesUnconfiguredIs503(t *testing.T) {
	svc := newService(nil, sampleApp("web"))
	if serveREST(svc, "GET", "/v1/services/web/secret-files", "").Code != 503 {
		t.Error("GET secret-files without a store => 503")
	}
}

// w6/m45 t002: an env var set in the New Web Service form was baked onto
// spec.Env and never written to the mutable env store, so envVars/the
// Environment tab could not see it — no reveal, no edit, no export, no delete.
// The create-time seeder must land it in the store AND in the projection Secret
// referenced by the spec, before the App CR exists, so the first pod carries it.
func TestPrepareCreateEnvVarsSeedsStoreAndFirstAppRevision(t *testing.T) {
	store := newFakeSecretStore()
	svc := newService(store)
	seeder := NewCreateSecretsSeeder(svc)
	ctx := context.Background()
	app := sampleApp("web")
	app.UID = types.UID("app-uid")

	if err := seeder.PrepareCreateSecrets(ctx, "web", app, nil, map[string]string{"MESSAGE": "marker-v1"}); err != nil {
		t.Fatal(err)
	}
	if app.Spec.EnvFromSecret != "web-env" {
		t.Fatalf("App spec did not reference the prepared env projection: %q", app.Spec.EnvFromSecret)
	}
	secret := getSecret(t, svc.Client, "web-env")
	if string(secret.Data["MESSAGE"]) != "marker-v1" || len(secret.OwnerReferences) != 0 {
		t.Fatalf("prepared Secret = data %#v owners %#v", secret.Data, secret.OwnerReferences)
	}
	if err := svc.Client.Create(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := seeder.CommitCreateSecrets(ctx, "web", app); err != nil {
		t.Fatal(err)
	}
	secret = getSecret(t, svc.Client, "web-env")
	if len(secret.OwnerReferences) != 1 || secret.OwnerReferences[0].UID != app.UID {
		t.Fatalf("committed Secret owner = %#v", secret.OwnerReferences)
	}

	// The whole point: the env-vars API now sees it, and every later verb works
	// on it exactly as on a var added after create.
	vars, err := svc.ListEnvVars(ctx, "web")
	if err != nil || len(vars) != 1 || vars[0].Key != "MESSAGE" || vars[0].Value != "marker-v1" {
		t.Fatalf("ListEnvVars = %+v err=%v", vars, err)
	}
	if _, err := svc.SetEnvVar(ctx, "web", "MESSAGE", EnvVarWrite{Value: "marker-v2"}); err != nil {
		t.Fatalf("edit creation-time var: %v", err)
	}
	if got, err := svc.GetEnvVar(ctx, "web", "MESSAGE"); err != nil || got.Value != "marker-v2" {
		t.Fatalf("GetEnvVar after edit = %+v err=%v", got, err)
	}
	if err := svc.DeleteEnvVar(ctx, "web", "MESSAGE"); err != nil {
		t.Fatalf("delete creation-time var: %v", err)
	}
	if data := getSecret(t, svc.Client, "web-env").Data; len(data) != 0 {
		t.Fatalf("deleted var still projected: %#v", data)
	}
}

// A rejected key must leave nothing behind, and its VALUE must never appear in
// the error (docs/ADR013-secrets.md).
func TestPrepareCreateEnvVarsRejectsBadKeyWithoutWriting(t *testing.T) {
	store := newFakeSecretStore()
	svc := newService(store)
	err := NewCreateSecretsSeeder(svc).PrepareCreateSecrets(context.Background(), "web", sampleApp("web"), nil,
		map[string]string{"bad key": "never-print-this"})
	if !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("want ErrBadRequest, got %v", err)
	}
	if strings.Contains(err.Error(), "never-print-this") {
		t.Errorf("error must not carry the value: %v", err)
	}
	if _, ok := store.m[envPath("web")]; ok {
		t.Error("rejected create seeded the env store anyway")
	}
}

// Aborting a failed create removes both legs' writes, so a retry starts clean.
func TestAbortCreateSecretsRemovesEnvProjectionAndStore(t *testing.T) {
	store := newFakeSecretStore()
	svc := newService(store)
	seeder := NewCreateSecretsSeeder(svc)
	ctx := context.Background()
	app := sampleApp("web")

	if err := seeder.PrepareCreateSecrets(ctx, "web", app, []core.SecretFile{{Name: "token", Content: "t"}},
		map[string]string{"MESSAGE": "marker"}); err != nil {
		t.Fatal(err)
	}
	if err := seeder.AbortCreateSecrets(ctx, "web", app); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{envPath("web"), filesPath("web")} {
		if _, ok := store.m[path]; ok {
			t.Errorf("abort left %s in the store", path)
		}
	}
	for _, name := range []string{"web-env", "web-files"} {
		var sec corev1.Secret
		if err := svc.Client.Get(ctx, client.ObjectKey{Namespace: "default", Name: name}, &sec); !apierrors.IsNotFound(err) {
			t.Errorf("abort left Secret %s: %v", name, err)
		}
	}
}

// w6/m45 t005 (Render parity): env vars are read identically across REST,
// GraphQL and MCP (docs/ADR006-bex-api.md), so a var seeded at service-creation
// time must be visible on all three — not just the GraphQL `envVars` the live
// hunt happened to probe. All three delegate to the same ListEnvVars(Page), so
// this pins that they keep doing so.
func TestCreationTimeEnvVarIsVisibleOnEverySecretsReadSurface(t *testing.T) {
	store := newFakeSecretStore()
	svc := newService(store)
	app := sampleApp("web")
	ctx := context.Background()
	if err := NewCreateSecretsSeeder(svc).PrepareCreateSecrets(ctx, "web", app, nil,
		map[string]string{"MESSAGE": "marker-v1"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.Client.Create(ctx, app); err != nil {
		t.Fatal(err)
	}

	t.Run("REST", func(t *testing.T) {
		var list []envVarWithCursor
		rec := serveREST(svc, "GET", "/v1/services/web/env-vars", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("GET env-vars = %d: %s", rec.Code, rec.Body.String())
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &list)
		if len(list) != 1 || list[0].EnvVar.Key != "MESSAGE" || list[0].EnvVar.Value != "marker-v1" {
			t.Fatalf("REST list = %+v", list)
		}
	})

	t.Run("GraphQL", func(t *testing.T) {
		field := svc.GraphQLQuery()["envVars"]
		value, err := field.Resolve(graphql.ResolveParams{
			Context: ctx,
			Args:    map[string]any{"serviceId": "web"},
		})
		if err != nil {
			t.Fatal(err)
		}
		vars, ok := value.([]envVarWithCursor)
		if !ok || len(vars) != 1 || vars[0].EnvVar.Key != "MESSAGE" || vars[0].EnvVar.Value != "marker-v1" {
			t.Fatalf("GraphQL envVars = %#v", value)
		}
	})

	t.Run("MCP", func(t *testing.T) {
		cs := mcpSession(t, svc)
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{
			Name: "list_env_vars", Arguments: map[string]any{"serviceId": "web"},
		})
		if err != nil || res.IsError {
			t.Fatalf("list_env_vars: err=%v isErr=%v", err, res != nil && res.IsError)
		}
		var out envVarsResult
		b, _ := json.Marshal(res.StructuredContent)
		_ = json.Unmarshal(b, &out)
		if len(out.EnvVars) != 1 || out.EnvVars[0].Key != "MESSAGE" || out.EnvVars[0].Value != "marker-v1" {
			t.Fatalf("MCP list_env_vars = %+v", out.EnvVars)
		}
	})
}

// w8/063: Render's replace-all PUT drops files it does not name, materializes
// the new set, and refuses a duplicated or invalid name before any write.
func TestSetSecretFilesReplacesTheWholeSet(t *testing.T) {
	store := newFakeSecretStore()
	svc := newService(store, sampleApp("web"))
	ctx := context.Background()
	if _, err := svc.SetSecretFile(ctx, "web", "old.pem", "old"); err != nil {
		t.Fatalf("SetSecretFile: %v", err)
	}

	got, err := svc.SetSecretFiles(ctx, "web", []SecretFileView{{Name: "b.txt", Content: "two"}, {Name: " a.txt ", Content: "one"}})
	if err != nil {
		t.Fatalf("SetSecretFiles: %v", err)
	}
	want := []SecretFileView{{Name: "a.txt", Content: "one"}, {Name: "b.txt", Content: "two"}}
	if !slices.Equal(got, want) {
		t.Fatalf("SetSecretFiles = %+v, want the new set name-sorted", got)
	}
	if stored := store.m[filesPath("web")]; len(stored) != 2 || stored["a.txt"] != "one" || stored["b.txt"] != "two" {
		t.Fatalf("store = %+v, want exactly a.txt and b.txt (old.pem removed)", stored)
	}
	sec := getSecret(t, svc.Client, "web-files")
	if _, stale := sec.Data["old.pem"]; stale || string(sec.Data["a.txt"]) != "one" {
		t.Fatalf("materialized Secret = %v, want the replaced set", sec.Data)
	}

	// An empty set clears every file.
	defer func() {
		if got, err := svc.SetSecretFiles(ctx, "web", []SecretFileView{}); err != nil || len(got) != 0 || len(store.m[filesPath("web")]) != 0 {
			t.Errorf("PUT [] = %+v, %v; store %+v, want every file removed", got, err, store.m[filesPath("web")])
		}
	}()
	for name, in := range map[string][]SecretFileView{
		"duplicate": {{Name: "a.txt", Content: "x"}, {Name: "a.txt", Content: "y"}},
		"invalid":   {{Name: "ok.txt", Content: "x"}, {Name: "../etc/passwd", Content: "y"}},
	} {
		if _, err := svc.SetSecretFiles(ctx, "web", in); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("%s: err = %v, want ErrBadRequest", name, err)
		}
		if stored := store.m[filesPath("web")]; len(stored) != 2 || stored["a.txt"] != "one" {
			t.Errorf("%s: a refused replace changed the store: %+v", name, stored)
		}
	}
}

// TestSetSecretFilesRefusesAnItemWithoutContent: Render's schema requires
// content on each replace-all item, so one without it — missing or null on the
// wire, neither of which sets ContentSet — is refused and changes nothing,
// while an explicit "" stores a real empty file. A non-empty Content counts as
// sent without wire presence, so Go-constructed inputs keep working.
func TestSetSecretFilesRefusesAnItemWithoutContent(t *testing.T) {
	store := newFakeSecretStore()
	svc := newService(store, sampleApp("web"))
	ctx := context.Background()
	if _, err := svc.SetSecretFile(ctx, "web", "keep.pem", "keep"); err != nil {
		t.Fatalf("SetSecretFile: %v", err)
	}
	for _, in := range [][]SecretFileView{
		{{Name: "qa.txt"}},
		{{Name: "keep.pem", Content: "keep"}, {Name: "qa.txt"}},
	} {
		if _, err := svc.SetSecretFiles(ctx, "web", in); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("%+v: err = %v, want ErrBadRequest", in, err)
		}
		if stored := store.m[filesPath("web")]; len(stored) != 1 || stored["keep.pem"] != "keep" {
			t.Errorf("%+v: a refused replace changed the store: %+v", in, stored)
		}
	}
	got, err := svc.SetSecretFiles(ctx, "web", []SecretFileView{
		{Name: "empty.txt", ContentSet: true},
		{Name: "full.txt", Content: "x"},
	})
	if err != nil {
		t.Fatalf("explicit empty + untracked non-empty: %v", err)
	}
	if len(got) != 2 || got[0].Content != "" || got[1].Content != "x" {
		t.Fatalf("replace = %+v, want the empty file kept beside the full one", got)
	}
}

// TestREST_EmptySecretFileKeepsContent: Render's secretFile schema requires
// content, and "" is an empty file's real content — the item GET/PUT and the
// replace-all PUT and the list must emit it (w8/073, w8/182).
func TestREST_EmptySecretFileKeepsContent(t *testing.T) {
	svc := newService(newFakeSecretStore(), sampleApp("web"))
	for _, tc := range []struct {
		method, path, body string
		code               int
		want               string
	}{
		// The item upsert is 201 whether it adds or updates (w8/074).
		{"PUT", "/v1/services/web/secret-files/empty.txt", `{"content":"x"}`, http.StatusCreated, `{"name":"empty.txt","content":"x"}`},
		{"PUT", "/v1/services/web/secret-files/empty.txt", `{"content":""}`, http.StatusCreated, `{"name":"empty.txt","content":""}`},
		{"GET", "/v1/services/web/secret-files/empty.txt", "", http.StatusOK, `{"name":"empty.txt","content":""}`},
		{
			"PUT", "/v1/services/web/secret-files", `[{"name":"empty.txt","content":""},{"name":"text.txt","content":"hi\n"}]`, http.StatusOK,
			`[{"secretFile":{"name":"empty.txt","content":""},"cursor":"empty.txt"},{"secretFile":{"name":"text.txt","content":"hi\n"},"cursor":"text.txt"}]`,
		},
		{"GET", "/v1/services/web/secret-files", "", http.StatusOK, `[{"secretFile":{"name":"empty.txt","content":""},"cursor":"empty.txt"},{"secretFile":{"name":"text.txt","content":"hi\n"},"cursor":"text.txt"}]`},
	} {
		rec := serveREST(svc, tc.method, tc.path, tc.body)
		if rec.Code != tc.code || strings.TrimSpace(rec.Body.String()) != tc.want {
			t.Errorf("%s %s = %d %s, want %d %s", tc.method, tc.path, rec.Code, rec.Body, tc.code, tc.want)
		}
	}
	if code := serveREST(svc, "GET", "/v1/services/web/secret-files/missing.txt", "").Code; code != http.StatusNotFound {
		t.Errorf("missing file = %d, want 404", code)
	}
}

// TestAbortProjectionDeletesClaimWhenRetireFails is w4/404: a store outage
// during a failed create's compensation must not strand the claim Secret,
// which would hold the service's name for the whole preparation window.
func TestAbortProjectionDeletesClaimWhenRetireFails(t *testing.T) {
	store := newFakeSecretStore()
	store.failDelete = errors.New("bao sealed")
	claim := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "web-env", Namespace: "default"}}
	svc := newService(store, sampleApp("web"), claim)
	err := svc.abortProjection(context.Background(), sampleApp("web"), "web-env", "services/web/env")
	if err == nil {
		t.Fatal("abortProjection: want the retire failure reported")
	}
	var gone corev1.Secret
	getErr := svc.Client.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "web-env"}, &gone)
	if !apierrors.IsNotFound(getErr) {
		t.Fatalf("claim Secret after failed retire: get err = %v, want NotFound", getErr)
	}
}
