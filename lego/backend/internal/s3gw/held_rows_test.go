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
	"net/http"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/objectstorage"
)

// take returns the rows a has recorded since the last take, as "<outcome> <verb>".
func (a *auditLog) take() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []string
	for _, ev := range a.rows {
		out = append(out, string(ev.Outcome)+" "+ev.Verb)
	}
	a.rows = nil
	return out
}

// w37/m947 (w34-routine/260): an S3 write the gateway authorized and then
// refused (a missing bucket, a bad key, the quota) leaves no success row; the
// same write, answered, leaves its one row; a key the relation refuses still
// leaves its denied row.
func TestAnS3WriteRefusedAfterAuthorizationRecordsNoRow(t *testing.T) {
	g := newRig(t)
	sink := &auditLog{}
	g.gw.cfg.Base.Audit = sink
	k := g.newKey(objectstorage.KeyPermissionReadWrite, 0)
	put := func() int {
		rec, _ := g.do(g.signed(k, http.MethodPut, "/bkt/o", strings.NewReader("x"), func(r *http.Request) { r.ContentLength = 1 }))
		return rec.Code
	}
	for _, refused := range []struct {
		name string
		fn   handler
	}{
		{"a missing bucket", func(*request) *Error {
			return newError(http.StatusNotFound, "NoSuchBucket", "The specified bucket does not exist.")
		}},
		{"a status the handler wrote itself", func(rq *request) *Error { rq.w.WriteHeader(http.StatusConflict); return nil }},
	} {
		spyOn(t, "PutObject", refused.fn)
		if code := put(); code < http.StatusBadRequest {
			t.Fatalf("%s: put answered %d, want a refusal", refused.name, code)
		}
		if rows := sink.take(); len(rows) != 0 {
			t.Errorf("%s: the refused put recorded %v, want no row", refused.name, rows)
		}
	}

	spyOn(t, "PutObject", func(*request) *Error { return nil })
	if code := put(); code != http.StatusOK {
		t.Fatalf("put answered %d, want 200", code)
	}
	if rows := sink.take(); len(rows) != 1 || rows[0] != "allowed "+objectstorage.AuditVerbPutObject {
		t.Errorf("the answered put recorded %v, want its one allowed row", rows)
	}

	g.authz.held[core.RelCanCreate] = false
	if code := put(); code != http.StatusForbidden {
		t.Fatalf("denied put answered %d, want 403", code)
	}
	if rows := sink.take(); len(rows) != 1 || rows[0] != "denied "+objectstorage.AuditVerbPutObject {
		t.Errorf("the denied put recorded %v, want its denied row", rows)
	}
}
