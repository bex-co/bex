package main

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/render-oss/cli/pkg/client"
)

// TestSecretFileUpsertDecodesBex200 pins the consumer side of bex-api's
// service secret-file upsert: the pinned client fills its typed result only on
// the declared status, and an empty file's content:"" must survive the decode
// (lego/backend/internal/secrets TestREST_EmptySecretFileKeepsContent; w8/073).
// Render's OpenAPI moved the upsert from 201 to 200, bex-api followed in
// w2/m1156, and Render CLI v2.45.0's regenerated client declares 200 (w6/m1159).
// The 201 row is the status bex answered between w8/074 and w2/m1156, which
// this client no longer decodes.
func TestSecretFileUpsertDecodesBex200(t *testing.T) {
	for _, tc := range []struct {
		status  int
		body    string
		typed   bool
		content string
	}{
		{http.StatusOK, `{"name":"empty.txt","content":""}`, true, ""},
		{http.StatusOK, `{"name":"text.txt","content":"hi\n"}`, true, "hi\n"},
		{http.StatusCreated, `{"name":"text.txt","content":"hi\n"}`, false, ""},
	} {
		resp, err := client.ParseAddOrUpdateSecretFileResponse(&http.Response{
			StatusCode: tc.status,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(tc.body)),
		})
		if err != nil {
			t.Fatal(err)
		}
		if (resp.JSON200 != nil) != tc.typed {
			t.Fatalf("status %d: typed result present = %v, want %v", tc.status, resp.JSON200 != nil, tc.typed)
		}
		if tc.typed && resp.JSON200.Content != tc.content {
			t.Fatalf("status %d: content %q not decoded from %s", tc.status, resp.JSON200.Content, tc.body)
		}
	}
}
