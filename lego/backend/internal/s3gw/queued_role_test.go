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

package s3gw

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/objectstorage"
)

// An access key acts with its creator's role (ADR112 D6), and from the moment a
// role is queued with no more than that role holds, under the gateway's own
// database login: what a Viewer may not do is refused before anything reaches
// Wasabi, in a presigned link as in a signed request, and what every role may do
// goes on.
func TestAnAccessKeyFollowsItsCreatorsQueuedRole(t *testing.T) {
	p := newPGRig(t)
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(p.PG.AddMember(ctx, "usr-another-admin", p.ws, "admin"))
	must(p.PG.AddMember(ctx, p.creator, p.ws, "developer"))
	k := p.newKey(objectstorage.KeyPermissionReadWrite, 0)
	fake := p.Fakes[objectstorage.Oregon]
	p.bucket("files", objectstorage.Oregon)
	for _, key := range []string{"read", "gone", "gone-too"} {
		if rec, doc := p.put(k, "/files/"+key, 10); rec.Code != http.StatusOK {
			t.Fatalf("put %s = %d %q", key, rec.Code, doc.Code)
		}
	}
	upload := p.createUpload(k, "files", "parts")

	signed := func(method, target, body string, mutate ...func(*http.Request)) func() (*httptest.ResponseRecorder, errorDoc) {
		return func() (*httptest.ResponseRecorder, errorDoc) { return p.call(k, method, target, body, mutate...) }
	}
	presigned := func(method, target string) func() (*httptest.ResponseRecorder, errorDoc) {
		return func() (*httptest.ResponseRecorder, errorDoc) { return p.do(p.presign(k, method, target, time.Minute)) }
	}
	copied := func(r *http.Request) { r.Header.Set(copySourceHeader, "/files/read") }
	everyRole := map[string]func() (*httptest.ResponseRecorder, errorDoc){
		"ListBuckets":          signed("GET", "/", ""),
		"ListObjects":          signed("GET", "/files", ""),
		"ListObjectsV2":        signed("GET", "/files?list-type=2", ""),
		"HeadObject":           signed("HEAD", "/files/read", ""),
		"presigned HeadObject": presigned("HEAD", "/files/read"),
	}
	developers := map[string]func() (*httptest.ResponseRecorder, errorDoc){
		"GetObject":             signed("GET", "/files/read", ""),
		"presigned GetObject":   presigned("GET", "/files/read"),
		"PutObject":             signed("PUT", "/files/new", "hello"),
		"presigned PutObject":   presigned("PUT", "/files/new"),
		"CopyObject":            signed("PUT", "/files/copy", "", copied),
		"UploadPart":            signed("PUT", "/files/parts?partNumber=1&uploadId="+upload, "hello"),
		"UploadPartCopy":        signed("PUT", "/files/parts?partNumber=2&uploadId="+upload, "", copied),
		"CreateMultipartUpload": signed("POST", "/files/more?uploads", ""),
		"DeleteObject":          signed("DELETE", "/files/gone", ""),
		"DeleteObjects":         signed("POST", "/files?delete", `<Delete><Object><Key>gone-too</Key></Object></Delete>`),
	}
	// expect asks a fresh replica, one that has not looked at the queue before.
	expect := func(when string, developer bool) {
		t.Helper()
		p.gw = p.replica().gw
		p.gw.cfg.Base.QueuedRole = core.QueuedRoleAfterGlance(p.Own)
		for op, run := range everyRole {
			if rec, doc := run(); rec.Code != http.StatusOK {
				t.Errorf("%s: %s = %d %q, want 200", when, op, rec.Code, doc.Code)
			}
		}
		before := len(fake.Requests())
		for op, run := range developers {
			rec, doc := run()
			switch {
			case developer && rec.Code/100 != 2:
				t.Errorf("%s: %s = %d %q, want it done", when, op, rec.Code, doc.Code)
			case !developer && (rec.Code != http.StatusForbidden || doc.Code != "AccessDenied"):
				t.Errorf("%s: %s = %d %q, want 403 AccessDenied", when, op, rec.Code, doc.Code)
			}
		}
		if sent := fake.Requests()[before:]; !developer && len(sent) != 0 {
			t.Errorf("%s: refused requests sent Wasabi %+v", when, sent)
		}
	}
	openFGA := func(relations ...string) {
		held := map[string]bool{}
		for _, relation := range relations {
			held[relation] = true
		}
		p.authz.held = held
	}

	must(p.PG.UpdateMemberRole(ctx, p.ws, p.creator, "viewer"))
	expect("a Developer whose change to Viewer is queued", false)
	openFGA(core.RelCanView)
	must(p.PG.CompleteRoleReconciliation(ctx, p.ws, p.creator, "viewer"))
	expect("a Viewer", false)
	must(p.PG.UpdateMemberRole(ctx, p.ws, p.creator, "developer"))
	expect("a Viewer whose change to Developer is queued", false)
	openFGA(core.RelCanView, core.RelCanViewSensitive, core.RelCanCreate)
	expect("a Developer, still queued", true)
	must(p.PG.CompleteRoleReconciliation(ctx, p.ws, p.creator, "developer"))
	expect("a Developer", true)
}

// Whether a role is queued is no guess: when the database cannot say, an SDK
// gets the 503 it retries, and what every role may do goes on.
func TestAnUnreadableRoleQueueIsA503(t *testing.T) {
	g := newRig(t)
	k := g.newKey(objectstorage.KeyPermissionReadWrite, 0)
	g.gw.cfg.Base.QueuedRole = func(context.Context, string, string) (string, bool, error) {
		return "", false, errors.New("db down")
	}
	for _, c := range []struct {
		method, target string
		want           int
	}{
		{"GET", "/files/k", http.StatusServiceUnavailable}, {"PUT", "/files/k", http.StatusServiceUnavailable}, {"DELETE", "/files/k", http.StatusServiceUnavailable},
		{"GET", "/files", http.StatusOK}, {"HEAD", "/files/k", http.StatusOK},
	} {
		rec, doc := g.do(g.signed(k, c.method, c.target, strings.NewReader("")))
		if rec.Code != c.want || c.want != http.StatusOK && doc.Code != "ServiceUnavailable" {
			t.Errorf("%s %s = %d %q, want %d", c.method, c.target, rec.Code, doc.Code, c.want)
		}
	}
}
