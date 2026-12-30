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
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"slices"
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

// mcpListAfter is the cursor mcp-go gives out for the listing after tool
// (server/server.go encodePageCursor), as bex reads it (mcpGoListCursor).
func mcpListAfter(tool string) string { return base64.StdEncoding.EncodeToString([]byte(tool)) }

// mcpListedNames are the names a tools/list answer lists, in its order, and
// its nextCursor; names is nil for an answer that is no listing.
func mcpListedNames(answer []byte) (names []string, nextCursor *string) {
	var listing struct {
		Result *struct {
			NextCursor *string
			Tools      []struct{ Name string }
		}
	}
	if json.Unmarshal(answer, &listing) != nil || listing.Result == nil {
		return nil, nil
	}
	names = []string{}
	for _, tool := range listing.Result.Tools {
		names = append(names, tool.Name)
	}
	return names, listing.Result.NextCursor
}

// Every tools/list answer is, to the byte, the one the SDK encodes itself as
// mcp-go writes it (mcpGoBytes, which TestMCPServedAnswersAreMCPGos pins): on
// both endpoints, plain and compressed, with a progress token or none, from
// any cursor on, and whatever id the request carries. /mcp/cloud-agents lists
// every tool from any cursor, as Devin's server does (w37/m1154), as one
// event of Devin's stream in its bytes (devinBytes), never compressed
// (w37/087).
func TestMCPListingIsTheSDKsAnswer(t *testing.T) {
	srv := fullyWiredServer()
	for path, server := range map[string]*mcp.Server{
		"/mcp":               srv.MCPServer(),
		cloudAgentsMountPath: srv.MCPToolsetServer(ToolsetCloudAgents),
	} {
		get := func(*http.Request) *mcp.Server { return server }
		sdkJSON := mcp.NewStreamableHTTPHandler(get, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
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
			"after the first tool":  `"cursor":"` + mcpListAfter(tools[0].Name) + `"`,
			"after a middle tool":   `"cursor":"` + mcpListAfter(tools[len(tools)/2].Name) + `"`,
			"after the last tool":   `"cursor":"` + mcpListAfter(tools[len(tools)-1].Name) + `"`,
			"from a cursor of none": `"cursor":"none"`,
		} {
			for _, id := range []string{`1`, `"\"tools\":[]"`, `"` + strings.Repeat("i", 70000) + `"`} {
				for _, meta := range []string{``, `"_meta":{"progressToken":"p"},`} {
					body := `{"jsonrpc":"2.0","id":` + id + `,"method":"tools/list","params":{` + meta + params + `}}`
					sent := body
					if path == cloudAgentsMountPath {
						// Devin's server lists every tool whatever the cursor (w37/m1154).
						sent = `{"jsonrpc":"2.0","id":` + id + `,"method":"tools/list","params":{}}`
					}
					sdk, encoding := postMCP(t, sdkJSON, sent, nil).Body.Bytes(), "gzip"
					want := mcpServed{method: "tools/list"}.mcpGoBytes(sdk, "application/json")
					if path == cloudAgentsMountPath {
						want, encoding = devinEvent(mcpServed{method: "tools/list"}.devinBytes(sdk)), ""
					}
					same(name, postMCP(t, h, body, nil).Body.Bytes(), want)
					zipped := postMCP(t, h, body, map[string]string{"Accept-Encoding": "gzip"})
					if got := zipped.Header().Get("Content-Encoding"); got != encoding {
						t.Fatalf("%s %s: Content-Encoding %q, want %q", path, name, got, encoding)
					}
					if encoding == "" {
						same(name+", offered gzip", zipped.Body.Bytes(), want)
						continue
					}
					same(name+", compressed", gunzipOne(t, zipped.Body.Bytes()), want)
				}
			}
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

// A tools/list cursor is read as mark3labs/mcp-go v1.4.0's listByPagination
// reads it for Render's server (w37/081, replayed by
// TestMCPServedMethodsReplayMCPGo). The base64 of a name, alone or with a dot
// and a tie-break's base64, lists the tools whose names sort after it, on
// both endpoints and with the key in any case. A cursor that does not decode,
// the go-sdk's own among them, answers HTTP 200 -32602 in base64's words. The
// go-sdk answered each of these -32602 "invalid params", or for its own
// cursor the listing after the name. No listing carries a nextCursor.
//
// /mcp/cloud-agents lists every tool for a cursor that is a str, under its
// exact name, as Devin's server does, and refuses any other value as its
// request model does (w37/m1154).
func TestMCPListCursorIsMCPGos(t *testing.T) {
	srv, _, _, _ := soleWorkspaceServer(t)
	for path, e := range mcpServedEndpoints(srv) {
		if path == cloudAgentsMountPath {
			whole := func(params string) []string {
				names, _ := mcpListedNames([]byte(mcpAnswered(path, postMCP(t, e.h, `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":`+params+`}`, nil))))
				return names
			}
			all := whole(`{}`)
			for _, cursor := range []string{`"bGlzdF93b3Jrc3BhY2Vz"`, `"x"`, `""`, `null`, `"bGlzdF93b3Jrc3BhY2Vz."`, `"F38DAQL_gAABAQEHTGFzdFVJRAEMAAAAFP-AAQ9saXN0X3dvcmtzcGFjZXMA"`} {
				for _, params := range []string{`{"cursor":` + cursor + `}`, `{"CURSOR":1,"cursor":` + cursor + `}`, `{"cursor":1,"cursor":` + cursor + `}`} {
					if got := whole(params); len(all) < 2 || !slices.Equal(got, all) {
						t.Errorf("%s tools/list %s lists %d tools, want all %d, as Devin's server lists them", path, params, len(got), len(all))
					}
				}
			}
			refused := `{"jsonrpc":"2.0","id":1,"error":{"code":-32602,"message":"Invalid request parameters","data":""}}`
			for _, params := range []string{`{"cursor":1}`, `{"cursor":{}}`, `{"cursor":"x","cursor":[]}`, `{"cursor":true}`} {
				if rec := postMCP(t, e.h, `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":`+params+`}`, nil); mcpAnswered(path, rec) != refused {
					t.Errorf("%s tools/list %s = %q, want Devin's %q", path, params, rec.Body.String(), refused)
				}
			}
			continue
		}
		list := func(params string) (*httptest.ResponseRecorder, []string) {
			t.Helper()
			rec := postMCP(t, e.h, `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":`+params+`}`, nil)
			names, next := mcpListedNames(rec.Body.Bytes())
			if next != nil {
				t.Errorf("%s tools/list %s carries nextCursor %q, where mcp-go pages nothing for Render", path, params, *next)
			}
			return rec, names
		}
		_, all := list(`{}`)
		if len(all) < 2 || !slices.IsSorted(all) {
			t.Fatalf("%s lists %v, want its tools sorted by name, as mcp-go's sort.Strings orders them", path, all)
		}
		for params, after := range map[string]string{
			`{"cursor":"bGlzdF93b3Jrc3BhY2Vz"}`:                  "list_workspaces",
			`{"cursor":"bGlzdF93b3Jrc3BhY2Vz."}`:                 "list_workspaces",
			`{"cursor":"bGlzdF93b3Jrc3BhY2Vz.eA=="}`:             "list_workspaces",
			`{"Cursor":"bGlzdF93b3Jrc3BhY2Vz"}`:                  "list_workspaces",
			`{"cursor":"x","CURSOR":"bGlzdF93b3Jr"}`:             "list_work",
			`{"cursor":"bGlz\ndF93b3Jrc3BhY2Vz\r\n"}`:            "list_workspaces",
			`{"cursor":"\u0062GlzdF93b3Jrc3BhY2Vz"}`:             "list_workspaces",
			`{"cursor":"."}`:                                     "",
			`{"cursor":"enp6"}`:                                  "zzz",
			`{"cursor":"/w=="}`:                                  "\xff",
			`{"cursor":"` + mcpListAfter(all[0]) + `"}`:          all[0],
			`{"cursor":"` + mcpListAfter(all[1]) + `."}`:         all[1],
			`{"cursor":"` + mcpListAfter(all[len(all)-1]) + `"}`: all[len(all)-1],
		} {
			want := slices.DeleteFunc(slices.Clone(all), func(name string) bool { return name <= after })
			rec, got := list(params)
			if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/json" || !slices.Equal(got, want) ||
				!strings.HasPrefix(rec.Body.String(), `{"jsonrpc":"2.0","id":1,"result":{"tools":[`) || !strings.HasSuffix(rec.Body.String(), "]}}\n") {
				t.Errorf("%s tools/list %s = %d %s %.200q, want mcp-go's listing of the %d tools after %q", path, params, rec.Code, rec.Header().Get("Content-Type"), rec.Body.String(), len(want), after)
			}
		}
		for params, at := range map[string]string{
			`{"cursor":"x"}`:                      "0",
			`{"Cursor":"x"}`:                      "0",
			`{"cursor":"bGlzdF93b3Jrc3BhY2Vz.x"}`: "0",
			`{"cursor":".."}`:                     "0",
			`{"cursor":" bGlzdF93b3Jrc3BhY2Vz"}`:  "0",
			`{"cursor":"-_8="}`:                   "0",
			`{"cursor":"bGlzdF93b3Jrc3BhY2V"}`:    "16",
			`{"cursor":"bGlzdF93b3Jrc3BhY2Vz=="}`: "20",
			`{"cursor":"YQ="}`:                    "3",
			// The go-sdk's own cursor for the listing after list_workspaces.
			`{"cursor":"F38DAQL_gAABAQEHTGFzdFVJRAEMAAAAFP-AAQ9saXN0X3dvcmtzcGFjZXMA"}`: "7",
			`{"cursor":"x","_meta":{"progressToken":"p"}}`:                              "0",
		} {
			want := `{"jsonrpc":"2.0","id":1,"error":{"code":-32602,"message":"illegal base64 data at input byte ` + at + `"}}` + "\n"
			if rec, _ := list(params); rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/json" || rec.Body.String() != want {
				t.Errorf("%s tools/list %s = %d %s %q, want mcp-go's 200 %q", path, params, rec.Code, rec.Header().Get("Content-Type"), rec.Body.String(), want)
			}
		}
	}
}

// However many tools a server registers, one listing holds them all, as
// mcp-go's does for Render's server, which sets no pagination limit
// (mcpListingPageSize): the go-sdk's default would page past 1,000.
func TestMCPListingNeverPages(t *testing.T) {
	server := fullyWiredServer().MCPServer()
	for i := range mcp.DefaultPageSize {
		mcputil.AddTool(server, &mcp.Tool{Name: fmt.Sprintf("zz_%04d", i)}, func(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, any, error) {
			return nil, nil, nil
		})
	}
	h := mcpStreamableHandler(func() *mcp.Server { return server }, mcpEndpoint{path: "/mcp"})
	names, next := mcpListedNames(postMCP(t, h, mcpToolsListBody, nil).Body.Bytes())
	if n := len(names); n <= mcp.DefaultPageSize || next != nil || names[n-1] != fmt.Sprintf("zz_%04d", mcp.DefaultPageSize-1) {
		t.Fatalf("a server of %d tools and more lists %d, nextCursor %v, want every tool in one listing", mcp.DefaultPageSize, n, next)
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
	after := mcpListAfter("create_web_service")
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
