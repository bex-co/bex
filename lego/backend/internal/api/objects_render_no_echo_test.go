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
	"net/http"
	"strings"
	"testing"
)

// A region the object routes do not serve answers REGION_NOT_OFFERED naming
// the field, never the path segment the caller sent, in the message or in
// params (w34-routine/464).
func TestRenderObjectsRegionRefusalNeverRepeatsTheValue(t *testing.T) {
	const marker = "SECRET-MARKER-7f3a"
	h := newObjectsHarness(t)
	for _, c := range []struct{ method, path, body string }{
		{http.MethodGet, h.path(marker, ""), ""},
		{http.MethodGet, h.path(marker, "hello.txt"), ""},
		{http.MethodPut, h.path(marker, "hello.txt"), `{"sizeBytes":1}`},
		{http.MethodDelete, h.path(marker, "hello.txt"), ""},
	} {
		got := h.do(t, c.method, c.path, c.body)
		params, _ := got.Body["params"].(map[string]any)
		if got.Code != http.StatusBadRequest || got.Body["code"] != "REGION_NOT_OFFERED" || params["field"] != "region" || strings.Contains(got.Raw, marker) {
			t.Errorf("%s %s = %d %s, want REGION_NOT_OFFERED naming the field without the value", c.method, c.path, got.Code, got.Raw)
		}
	}
}
