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
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/objectstorage"
)

// growsOf is every S3 operation billing enforcement refuses: those that add
// stored bytes, a bucket or a bucket's configuration (ADR112 D3, w22/m1211).
// Reads, deletes and aborts stay open, so a workspace can still take its data
// out or stop paying for it. A new route is a decision, not a default.
var growsOf = map[string]bool{
	"CreateBucket": true, "PutBucketCors": true, "PutBucketLifecycleConfiguration": true,
	"PutObject": true, "CreateMultipartUpload": true, "UploadPart": true, "CompleteMultipartUpload": true,
}

// billingGate refuses every mutation in one workspace.
type billingGate struct {
	enforced string
	err      error
	asked    int
}

func (g *billingGate) CheckBillingMutationAllowed(_ context.Context, workspaceID string) error {
	g.asked++
	if g.err != nil {
		return g.err
	}
	if workspaceID == g.enforced {
		return core.ErrBillingEnforced
	}
	return nil
}

func TestEveryRouteThatGrowsStorageIsRefusedUnderBillingEnforcement(t *testing.T) {
	for _, rt := range routes {
		if rt.grows != growsOf[rt.op] {
			t.Errorf("%s: grows = %v, growsOf says %v", rt.op, rt.grows, growsOf[rt.op])
		}
		if rt.grows && !rt.write {
			t.Errorf("%s grows storage but is not a write", rt.op)
		}
	}

	g := newRig(t)
	k := g.newKey(objectstorage.KeyPermissionReadWrite, 0)
	gate := &billingGate{enforced: g.ws}
	g.gw.cfg.Base.Billing = gate
	var reached string
	for _, rt := range routes {
		op := rt.op
		spyOn(t, op, func(*request) *Error { reached = op; return nil })
	}
	for _, c := range []struct{ method, target, op string }{
		{"GET", "/", "ListBuckets"}, {"PUT", "/b", "CreateBucket"}, {"HEAD", "/b", "HeadBucket"}, {"DELETE", "/b", "DeleteBucket"},
		{"GET", "/b?location", "GetBucketLocation"}, {"GET", "/b?cors", "GetBucketCors"}, {"PUT", "/b?cors", "PutBucketCors"},
		{"DELETE", "/b?cors", "DeleteBucketCors"}, {"GET", "/b?lifecycle", "GetBucketLifecycleConfiguration"},
		{"PUT", "/b?lifecycle", "PutBucketLifecycleConfiguration"}, {"DELETE", "/b?lifecycle", "DeleteBucketLifecycle"},
		{"GET", "/b", "ListObjects"}, {"GET", "/b?list-type=2", "ListObjectsV2"}, {"GET", "/b?uploads", "ListMultipartUploads"},
		{"POST", "/b?delete", "DeleteObjects"}, {"PUT", "/b/k", "PutObject"}, {"GET", "/b/k", "GetObject"}, {"HEAD", "/b/k", "HeadObject"},
		{"DELETE", "/b/k", "DeleteObject"}, {"GET", "/b/k?tagging", "GetObjectTagging"}, {"POST", "/b/k?uploads", "CreateMultipartUpload"},
		{"PUT", "/b/k?partNumber=1&uploadId=u", "UploadPart"}, {"POST", "/b/k?uploadId=u", "CompleteMultipartUpload"},
		{"DELETE", "/b/k?uploadId=u", "AbortMultipartUpload"}, {"GET", "/b/k?uploadId=u", "ListParts"},
	} {
		reached = ""
		rec, doc := g.do(g.signed(k, c.method, c.target, nil))
		if growsOf[c.op] {
			if rec.Code != http.StatusForbidden || doc.Code != "AccountProblem" || reached != "" {
				t.Errorf("%s %s under enforcement = %d %q (handler %q), want 403 AccountProblem and no handler", c.method, c.target, rec.Code, doc.Code, reached)
			}
			continue
		}
		if rec.Code != http.StatusOK || reached != c.op {
			t.Errorf("%s %s under enforcement = %d %q (handler %q), want it served", c.method, c.target, rec.Code, doc.Code, reached)
		}
	}
	if len(growsOf) == 0 || gate.asked != len(growsOf) {
		t.Errorf("the gate was asked %d times, want once per growing operation (%d)", gate.asked, len(growsOf))
	}

	// A copy is a put, and a part copy a part: refused alike.
	for _, target := range []string{"/b/k", "/b/k?partNumber=1&uploadId=u"} {
		rec, doc := g.do(g.signed(k, "PUT", target, nil, func(r *http.Request) { r.Header.Set(copySourceHeader, "/b/src") }))
		if rec.Code != http.StatusForbidden || doc.Code != "AccountProblem" {
			t.Errorf("a copy to %s under enforcement = %d %q, want 403 AccountProblem", target, rec.Code, doc.Code)
		}
	}
	// An invalid key is judged first, and a billing state that cannot be read
	// is a retryable 503, never a write let through.
	if rec, doc := g.do(g.signed(k, "PUT", "/b/a/../k", nil)); rec.Code != http.StatusBadRequest {
		t.Errorf("an invalid key under enforcement = %d %q, want 400 before the gate", rec.Code, doc.Code)
	}
	gate.err, reached = errors.New("billing store unreachable"), ""
	if rec, doc := g.do(g.signed(k, "PUT", "/b/k", nil)); rec.Code != http.StatusServiceUnavailable || reached != "" {
		t.Errorf("a put with an unreadable billing state = %d %q (handler %q), want 503 and no handler", rec.Code, doc.Code, reached)
	}
}
