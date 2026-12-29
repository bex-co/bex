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

package bridge

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/render-oss/cli/pkg/command"
)

// The imported CLI's tables draw a name as it is, so an escape sequence in one
// never reaches them. Every other answer keeps the name as typed: text output
// is made safe where it is written, and a script's JSON is the API's own.
func TestInteractiveViewsGetNamesTheyCanDraw(t *testing.T) {
	const typed = " a\x1b]0;owned\x07\x1b[2J\x1b[31mb\r\nc\u009b2J \"quoted\" "
	answer, err := json.Marshal([]map[string]any{{"service": map[string]any{"id": "srv-1", "name": typed, "repo": "\"name\":\"x\x1b\""}}})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write(answer)
	}))
	defer srv.Close()
	host, _ := url.Parse(srv.URL)
	client := &http.Client{Transport: &controlPlaneTransport{
		base:  http.DefaultTransport,
		hosts: func() map[string]struct{} { return map[string]struct{}{host.Host: {}} },
	}}
	get := func(ctx context.Context) string {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/v1/services", nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return string(body)
	}

	interactive, text, jsonFormat := command.Interactive, command.TEXT, command.JSON
	var got []struct {
		Service struct{ ID, Name, Repo string }
	}
	if err := json.Unmarshal([]byte(get(command.SetFormatInContext(context.Background(), &interactive))), &got); err != nil || len(got) != 1 {
		t.Fatalf("%v, %v", got, err)
	}
	if want := " ab c2J \"quoted\" "; got[0].Service.Name != want {
		t.Errorf("a view draws %q, want %q", got[0].Service.Name, want)
	}
	if s := got[0].Service; s.ID != "srv-1" || s.Repo != "\"name\":\"x\x1b\"" {
		t.Errorf("another field changed: %+v", s)
	}
	for name, ctx := range map[string]context.Context{
		"text":       command.SetFormatInContext(context.Background(), &text),
		"json":       command.SetFormatInContext(context.Background(), &jsonFormat),
		"no command": context.Background(),
	} {
		if body := get(ctx); body != string(answer) {
			t.Errorf("%s: the answer changed: %s", name, body)
		}
	}
}
