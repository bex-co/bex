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

	"github.com/bex-co/bex/lego/backend/internal/objectstorage"
)

// A CreateBucket LocationConstraint bex does not serve answers S3's
// InvalidLocationConstraint without repeating the value in the XML error: a
// secret pasted there would come back to the client (w34-routine/464). The
// Resource element still names the bucket the request addressed, as S3 does.
func TestInvalidLocationConstraintNeverRepeatsTheValue(t *testing.T) {
	const marker = "SECRET-MARKER-7f3a"
	g := newRig(t)
	useRealHandlers(t)
	k := g.newKey(objectstorage.KeyPermissionReadWrite, 0)
	body := `<CreateBucketConfiguration xmlns="http://s3.amazonaws.com/doc/2006-03-01/"><LocationConstraint>` + marker + `</LocationConstraint></CreateBucketConfiguration>`
	rec, doc := g.do(g.signed(k, http.MethodPut, "/no-echo-bucket", strings.NewReader(body), func(r *http.Request) {
		r.ContentLength = int64(len(body))
		r.Header.Set("X-Amz-Content-Sha256", unsignedPayload)
	}))
	if rec.Code != http.StatusBadRequest || doc.Code != "InvalidLocationConstraint" || doc.Resource != "/no-echo-bucket" || strings.Contains(rec.Body.String(), marker) {
		t.Errorf("CreateBucket = %d %s, want InvalidLocationConstraint without the value", rec.Code, rec.Body)
	}
}
