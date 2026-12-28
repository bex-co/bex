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
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/gob"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/mcputil"
)

// gunzipOne decodes the one gzip member b must be: a client may stop reading
// at the first member's end.
func gunzipOne(t *testing.T, b []byte) []byte {
	t.Helper()
	rest := bufio.NewReader(bytes.NewReader(b))
	zr, err := gzip.NewReader(rest)
	if err != nil {
		t.Fatal(err)
	}
	zr.Multistream(false)
	plain, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	if left, _ := io.ReadAll(rest); len(left) > 0 {
		t.Fatalf("%d bytes follow the gzip member", len(left))
	}
	return plain
}

// mcpListAfter is the cursor the SDK gives out for the listing after tool.
func mcpListAfter(t *testing.T, tool string) string {
	t.Helper()
	var b bytes.Buffer
	if err := gob.NewEncoder(&b).Encode(struct{ LastUID string }{tool}); err != nil {
		t.Fatal(err)
	}
	return base64.URLEncoding.EncodeToString(b.Bytes())
}

// Every tools/list answer is, to the byte, the one the SDK encodes itself: on
// both endpoints, as JSON, compressed and as an event stream, from any cursor
// on, and whatever id the request carries.
func TestMCPListingIsTheSDKsAnswer(t *testing.T) {
	srv := fullyWiredServer()
	for path, server := range map[string]*mcp.Server{
		"/mcp":               srv.MCPServer(),
		cloudAgentsMountPath: srv.MCPToolsetServer(ToolsetCloudAgents),
	} {
		get := func(*http.Request) *mcp.Server { return server }
		sdkJSON := mcp.NewStreamableHTTPHandler(get, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
		sdkStream := mcp.NewStreamableHTTPHandler(get, &mcp.StreamableHTTPOptions{Stateless: true, StreamKeepAlive: -1})
		h := withGzip(mcpStreamableHandler(func() *mcp.Server { return server }, mcpEndpoint{path: path}))
		same := func(name string, got, want []byte) {
			t.Helper()
			if !bytes.Equal(got, want) {
				t.Errorf("%s %s = %d bytes %.120q, want the SDK's %d bytes %.120q", path, name, len(got), got, len(want), want)
			}
		}

		var all struct {
			Result struct{ Tools []struct{ Name string } }
		}
		if err := json.Unmarshal(postMCP(t, sdkJSON, mcpToolsListBody, nil).Body.Bytes(), &all); err != nil {
			t.Fatal(err)
		}
		tools := all.Result.Tools
		for name, params := range map[string]string{
			"whole":                 `"x":1`,
			"after the first tool":  `"cursor":"` + mcpListAfter(t, tools[0].Name) + `"`,
			"after a middle tool":   `"cursor":"` + mcpListAfter(t, tools[len(tools)/2].Name) + `"`,
			"after the last tool":   `"cursor":"` + mcpListAfter(t, tools[len(tools)-1].Name) + `"`,
			"from a cursor of none": `"cursor":"none"`,
		} {
			for _, id := range []string{`1`, `"\"tools\":[]"`, `"` + strings.Repeat("i", 70000) + `"`} {
				body := `{"jsonrpc":"2.0","id":` + id + `,"method":"tools/list","params":{` + params + `}}`
				want := postMCP(t, sdkJSON, body, nil).Body.Bytes()
				same(name, postMCP(t, h, body, nil).Body.Bytes(), want)
				zipped := postMCP(t, h, body, map[string]string{"Accept-Encoding": "gzip"})
				if encoding := zipped.Header().Get("Content-Encoding"); encoding != "gzip" {
					t.Fatalf("%s %s: Content-Encoding %q, want gzip", path, name, encoding)
				}
				same(name+", compressed", gunzipOne(t, zipped.Body.Bytes()), want)
			}
			body := `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{"progressToken":"p"},` + params + `}}`
			stream := postMCP(t, h, body, map[string]string{"Accept-Encoding": "gzip"})
			if kind, encoding := stream.Header().Get("Content-Type"), stream.Header().Get("Content-Encoding"); kind != "text/event-stream" || encoding != "" {
				t.Errorf("%s %s with a progress token = %q, Content-Encoding %q, want a plain event stream", path, name, kind, encoding)
			}
			same(name+", as an event stream", stream.Body.Bytes(), postMCP(t, sdkStream, body, nil).Body.Bytes())
		}
	}
}

// A tool registered after a listing is in the next one.
func TestMCPListingFollowsTheRegistry(t *testing.T) {
	server := fullyWiredServer().MCPServer()
	h := mcpStreamableHandler(func() *mcp.Server { return server }, mcpEndpoint{path: "/mcp"})
	const added = `"name":"zz_added"`
	if strings.Contains(postMCP(t, h, mcpToolsListBody, nil).Body.String(), added) {
		t.Fatalf("the listing has %s before it is registered", added)
	}
	mcputil.AddTool(server, &mcp.Tool{Name: "zz_added"}, func(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, any, error) {
		return nil, nil, nil
	})
	if listing := postMCP(t, h, mcpToolsListBody, nil).Body.String(); !strings.Contains(listing, added) || !strings.Contains(listing, `"name":"list_workspaces"`) {
		t.Fatalf("the listing after a registration lacks a tool: %.200s", listing)
	}
}

// heldWriter reports the write that takes an answer past its first kilobyte,
// and holds it until released.
type heldWriter struct {
	*httptest.ResponseRecorder
	arrived  *sync.WaitGroup
	released <-chan struct{}
	written  int
}

func (w *heldWriter) Write(b []byte) (int, error) {
	const kilobyte = 1 << 10
	if w.written <= kilobyte && w.written+len(b) > kilobyte {
		w.arrived.Done()
		<-w.released
	}
	w.written += len(b)
	return len(b), nil
}

// The tools/list answers being written share one encoding: however the client
// takes it, an answer holds no copy of the listing of its own.
func TestMCPListingAnswersShareOneEncoding(t *testing.T) {
	const answers = 500
	h := withGzip(mcpStreamableHandler(fullyWiredServer().MCPServer, mcpEndpoint{path: "/mcp"}))
	listing := postMCP(t, h, mcpToolsListBody, nil).Body.Len()
	after := mcpListAfter(t, "create_web_service")
	heap := func() int {
		var m runtime.MemStats
		runtime.GC()
		runtime.GC()
		runtime.ReadMemStats(&m)
		return int(m.HeapAlloc)
	}
	for _, c := range []struct{ name, params, encoding string }{
		{"JSON", ``, ""},
		{"compressed", ``, "gzip"},
		{"from a cursor on", `"cursor":"` + after + `"`, ""},
		{"from a cursor on, compressed", `"cursor":"` + after + `"`, "gzip"},
		{"an event stream", `"_meta":{"progressToken":"p"}`, ""},
	} {
		body := `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{` + c.params + `}}`
		header := map[string]string{"Accept-Encoding": c.encoding}
		postMCP(t, h, body, header)
		released := make(chan struct{})
		var arrived, done sync.WaitGroup
		before := heap()
		for range answers {
			arrived.Add(1)
			done.Go(func() {
				h.ServeHTTP(&heldWriter{ResponseRecorder: httptest.NewRecorder(), arrived: &arrived, released: released}, mcpPost(body, header))
			})
		}
		arrived.Wait()
		each := (heap() - before) / answers
		close(released)
		done.Wait()
		t.Logf("%s: %d KiB for each answer of a %d KiB listing", c.name, each>>10, listing>>10)
		if each > listing/8 {
			t.Errorf("%s: each answer being written holds %d bytes, want at most an eighth of the %d-byte listing", c.name, each, listing)
		}
	}
}
