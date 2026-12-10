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
	"context"
	"io"
	"net"
	"net/http"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// withHeldAuditRows runs every request under a core.HeldWrites (w37/m947): an
// allowed-write row its authorizations record is written once the response
// says the write landed (a status below 400) and dropped when it was refused,
// so the audit log never reads `success` for an action that did not happen.
// Handler mounts it outermost, over the root mux, so no route can be mounted
// outside it. GraphQL and MCP answer 200 whatever a field or tool did, so each
// root field and each tool call opens a buffer of its own inside this one
// (holdAuditRowsPerRootField, mcpHeldAuditRows).
//
// The buffer settles as soon as the status is known, not when the handler
// returns: a stream or an upgraded connection keeps the row it earned at its
// start, and a row authorized after the answer is written at once.
func withHeldAuditRows(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, held := core.WithHeldWrites(r.Context())
		hw := &heldWritesWriter{ResponseWriter: w, held: held}
		defer func() {
			if p := recover(); p != nil {
				held.Drop()
				panic(p)
			}
			// A handler that returned without a status answered net/http's 200.
			held.Commit()
		}()
		next.ServeHTTP(hw, r.WithContext(ctx))
	})
}

// heldWritesWriter settles its request's buffer on the first final status
// written through it, and forwards every optional ResponseWriter capability
// the handlers below rely on (statusWriter's contract).
type heldWritesWriter struct {
	http.ResponseWriter
	held    *core.HeldWrites
	settled bool // the answer is known: a stream's writes skip the buffer's lock
}

func (h *heldWritesWriter) settle(succeeded bool) {
	if !h.settled {
		h.settled = true
		h.held.Settle(succeeded)
	}
}

func (h *heldWritesWriter) WriteHeader(code int) {
	// An informational status (100 Continue, 103 Early Hints) is not the answer.
	if code >= http.StatusOK || code == http.StatusSwitchingProtocols {
		h.settle(code < http.StatusBadRequest)
	}
	h.ResponseWriter.WriteHeader(code)
}

func (h *heldWritesWriter) Write(b []byte) (int, error) {
	h.settle(true) // an implicit 200
	return h.ResponseWriter.Write(b)
}

func (h *heldWritesWriter) Flush() {
	h.settle(true)
	if f, ok := h.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (h *heldWritesWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hj, ok := h.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, http.ErrNotSupported
	}
	conn, buf, err := hj.Hijack()
	if err == nil {
		h.settle(true) // the handler owns the wire: the upgrade was accepted
	}
	return conn, buf, err
}

func (h *heldWritesWriter) ReadFrom(src io.Reader) (int64, error) {
	h.settle(true)
	if rf, ok := h.ResponseWriter.(io.ReaderFrom); ok {
		return rf.ReadFrom(src)
	}
	return io.Copy(h.ResponseWriter, src)
}

func (h *heldWritesWriter) Unwrap() http.ResponseWriter { return h.ResponseWriter }

// holdAuditRowsPerRootField gives every root Query and Mutation field its own
// held-rows buffer, settled on the field's own result (w37/m947): GraphQL
// answers 200 with an errors array, so the request's status cannot say which
// of a document's fields wrote. A field whose resolver returned an error drops
// its rows; one that returned none writes them, whatever its siblings did.
func holdAuditRowsPerRootField(schema *graphql.Schema) {
	for _, root := range []*graphql.Object{schema.QueryType(), schema.MutationType()} {
		if root == nil {
			continue
		}
		for _, f := range root.Fields() {
			if f.Resolve == nil {
				continue
			}
			resolve := f.Resolve
			f.Resolve = func(p graphql.ResolveParams) (any, error) {
				ctx, held := core.WithHeldWrites(p.Context)
				p.Context = ctx
				out, err := resolve(p)
				held.Settle(err == nil)
				return out, err
			}
		}
	}
}

// mcpHeldAuditRows gives every tools/call its own held-rows buffer, settled on
// the call's result (w37/m947): a tool that returned an error, or a result
// marked isError, drops its rows; one that succeeded writes them. MCP answers
// 200 either way, so the HTTP request's buffer cannot tell.
func mcpHeldAuditRows(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		if _, ok := req.(*mcp.CallToolRequest); !ok {
			return next(ctx, method, req)
		}
		ctx, held := core.WithHeldWrites(ctx)
		succeeded := false
		defer func() { held.Settle(succeeded) }()
		res, err := next(ctx, method, req)
		if err == nil {
			call, _ := res.(*mcp.CallToolResult)
			succeeded = call == nil || !call.IsError
		}
		return res, err
	}
}
