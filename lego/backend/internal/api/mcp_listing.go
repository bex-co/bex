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
	"bytes"
	"context"
	"encoding/base64"
	"net/http"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// An MCP server's tools/list answers differ in their JSON-RPC id and in little
// else, so they share one encoding of the tools, and one compressed encoding.
// The go-sdk only takes a result it encodes itself, for each request anew. So
// mcpShareListing hands it a result with no tools, and mcpListingWriter writes
// the shared bytes where the SDK's answer has the empty array: the id, the
// event framing and every error stay the SDK's.

// mcpEncodedListing is every tool a server lists, encoded as the SDK encodes a
// result and escaped as mcp-go's encoder escapes it.
type mcpEncodedListing struct {
	tools  []*mcp.Tool
	json   []byte // the array's elements, without its brackets
	starts []int  // where each tool starts in json

	mu       sync.Mutex
	deflated map[int][]byte // json from a tool on, by that tool's index: one entry a tool at most
	devin    map[int][]byte // the same, in Devin's server's bytes
	modern   map[int][]byte // the same, as Devin's 2026-07-28 entry writes it
}

func encodeMCPListing(tools []*mcp.Tool) (*mcpEncodedListing, error) {
	l := &mcpEncodedListing{tools: tools, deflated: map[int][]byte{}, devin: map[int][]byte{}, modern: map[int][]byte{}}
	for i, tool := range tools {
		if i > 0 {
			l.json = append(l.json, ',')
		}
		l.starts = append(l.starts, len(l.json))
		encoded, err := encodeAsMCPResult(tool)
		if err != nil {
			return nil, err
		}
		// As mcp-go's encoder writes it (mcpGoBytes), which the SDK's answer
		// around it gets too.
		l.json = append(l.json, mcpGoEscaper.Replace(string(encoded))...)
	}
	return l, nil
}

// page is the listing from the tool that tools starts with, which is what a
// cursor asks for; false when tools is not how the listing ends.
func (l *mcpEncodedListing) page(tools []*mcp.Tool) (*mcpListingPage, bool) {
	first := len(l.tools) - len(tools)
	if len(tools) == 0 || first < 0 || !slices.Equal(l.tools[first:], tools) {
		return nil, false
	}
	return &mcpListingPage{listing: l, first: first}, true
}

// mcpListingPage is the listing from its first tool on.
type mcpListingPage struct {
	listing *mcpEncodedListing
	first   int
}

func (p *mcpListingPage) json() []byte { return p.listing.json[p.listing.starts[p.first]:] }

// deflate is json as deflate blocks, for gzipAround.
func (p *mcpListingPage) deflate() []byte { return p.cached(p.listing.deflated, deflateBlocks) }

// devinJSON is json as Devin's MCP server writes it (devinEncoded).
func (p *mcpListingPage) devinJSON() []byte { return p.cached(p.listing.devin, devinEncoded) }

// devinModernJSON is json as Devin's 2026-07-28 entry writes it, each tool
// through its wire model (devinModernTool).
func (p *mcpListingPage) devinModernJSON() []byte {
	return p.cached(p.listing.modern, func([]byte) []byte {
		l := p.listing
		var out []byte
		for i := p.first; i < len(l.starts); i++ {
			end := len(l.json)
			if i+1 < len(l.starts) {
				end = l.starts[i+1] - 1 // before the comma
			}
			if i > p.first {
				out = append(out, ',')
			}
			out = append(out, devinModernTool(l.json[l.starts[i]:end])...)
		}
		return out
	})
}

// cached is of(json), kept in by.
func (p *mcpListingPage) cached(by map[int][]byte, of func([]byte) []byte) []byte {
	l := p.listing
	l.mu.Lock()
	defer l.mu.Unlock()
	b, ok := by[p.first]
	if !ok {
		b = of(p.json())
		by[p.first] = b
	}
	return b
}

type mcpListingKey struct{}

// withMCPListingPage has mcpShareListing leave a tools/list answer's tools in
// the page it returns, for mcpListingWriter to write.
func withMCPListingPage(ctx context.Context) (context.Context, *atomic.Pointer[mcpListingPage]) {
	page := new(atomic.Pointer[mcpListingPage])
	return context.WithValue(ctx, mcpListingKey{}, page), page
}

// mcpShareListing takes the tools out of a tools/list result whose request
// carries a page to leave them in (withMCPListingPage). A session in memory, as
// the tests open, carries none and gets the SDK's own encoding.
func mcpShareListing(next mcp.MethodHandler) mcp.MethodHandler {
	var (
		mu      sync.Mutex
		listing = new(mcpEncodedListing)
	)
	// share finds tools' page, encoding the listing on the first request and
	// again if a tool was registered since.
	share := func(ctx context.Context, req mcp.Request, tools []*mcp.Tool) (*mcpListingPage, bool) {
		mu.Lock()
		defer mu.Unlock()
		if page, ok := listing.page(tools); ok {
			return page, true
		}
		session, _ := req.GetSession().(*mcp.ServerSession)
		result, err := next(ctx, "tools/list", &mcp.ListToolsRequest{Session: session, Params: &mcp.ListToolsParams{}})
		all, ok := result.(*mcp.ListToolsResult)
		if err != nil || !ok {
			return nil, false
		}
		encoded, err := encodeMCPListing(all.Tools)
		if err != nil {
			return nil, false
		}
		listing = encoded
		return listing.page(tools)
	}
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		result, err := next(ctx, method, req)
		answer, _ := ctx.Value(mcpListingKey{}).(*atomic.Pointer[mcpListingPage])
		listed, ok := result.(*mcp.ListToolsResult)
		if err != nil || !ok || answer == nil {
			return result, err
		}
		page, ok := share(ctx, req, listed.Tools)
		if !ok {
			return result, nil
		}
		answer.Store(page)
		out := *listed
		out.Tools = []*mcp.Tool{}
		return &out, nil
	}
}

// mcpListingPageSize is the go-sdk's page size, past any number of tools a
// server registers: Render's server sets no pagination limit
// (render-mcp-server cmd/server.go at 7466ded), so mcp-go lists every tool in
// one page and gives out no nextCursor, and bex does the same.
const mcpListingPageSize = 1 << 30

// mcpGoListCursor reads a tools/list cursor as mark3labs/mcp-go v1.4.0's
// listByPagination reads it for Render's server (server/server.go), where the
// go-sdk reads a gob of its own (w37/081). The cursor is the base64 of the
// name the listing starts after, or that, a dot and the base64 of a
// tie-break, which no tool has, so the listing holds the tools whose names
// sort after the name, as mcp-go's sort.Strings orders them and the go-sdk
// lists them. A cursor that does not decode answers -32602 in base64's words.
// Neither server pages (mcpListingPageSize), so only a client that makes a
// cursor up, or brings one from another server, sends one.
func mcpGoListCursor(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		list, ok := req.(*mcp.ListToolsRequest)
		if !ok || list.Params == nil || list.Params.Cursor == "" {
			return next(ctx, method, req)
		}
		name, tieBreak, hasTieBreak := strings.Cut(list.Params.Cursor, ".")
		after, err := base64.StdEncoding.DecodeString(name)
		if err == nil && hasTieBreak {
			_, err = base64.StdEncoding.DecodeString(tieBreak)
		}
		if err != nil {
			return nil, &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: err.Error()}
		}
		whole, params := *list, *list.Params
		params.Cursor = ""
		whole.Params = &params
		result, err := next(ctx, method, &whole)
		listed, ok := result.(*mcp.ListToolsResult)
		if err != nil || !ok {
			return result, err
		}
		out := *listed
		out.Tools = listed.Tools[sort.Search(len(listed.Tools), func(i int) bool { return listed.Tools[i].Name > string(after) }):]
		return &out, nil
	}
}

// mcpListingWriter puts page's tools in the tools/list answer the SDK writes
// without them, in Devin's server's bytes when devin is set.
type mcpListingWriter struct {
	http.ResponseWriter
	page   *atomic.Pointer[mcpListingPage]
	gzip   bool // the client takes gzip
	devin  bool
	modern bool // in the bytes of Devin's 2026-07-28 entry
}

func (w *mcpListingWriter) Write(b []byte) (int, error) {
	const array = `"tools":[`
	page := w.page.Load()
	if page == nil {
		return w.ResponseWriter.Write(b)
	}
	at := bytes.Index(b, []byte(array+"]"))
	if at < 0 {
		return w.ResponseWriter.Write(b)
	}
	w.page.Store(nil)
	head, tail := b[:at+len(array)], b[at+len(array):]
	tools := page.json()
	switch {
	case w.modern:
		tools = page.devinModernJSON()
	case w.devin:
		tools = page.devinJSON()
	}
	parts := [][]byte{head, tools, tail}
	// As withGzip does, which leaves an encoded answer alone: JSON is
	// compressed and an event stream is not. A modern answer's JSON is
	// withGzip's to compress, as it is not mcp-go's.
	if w.gzip && !w.modern && strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") {
		w.Header().Set("Content-Encoding", "gzip")
		parts = gzipAround(head, page.json(), page.deflate(), tail)
	}
	for _, part := range parts {
		if _, err := w.ResponseWriter.Write(part); err != nil {
			return 0, err
		}
	}
	return len(b), nil
}

// Unwrap lets http.ResponseController reach the writer underneath.
func (w *mcpListingWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
