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
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/mcputil"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// An MCP session's selected workspace (w37/m946). Render's server keeps the
// workspace select_workspace chose per MCP session, keyed by the
// Mcp-Session-Id it issued at initialize, in Redis with a 24-hour sliding
// expiry (render-mcp-server pkg/session, #287). A call that names no
// workspaceId uses that selection before its sole-workspace rule
// (pkg/workspace/tools.go Resolve). bex's transport stays stateless, so any
// replica serves any request: the HTTP handler issues and reads the session id
// itself, and the selection lives in the control-plane Postgres every replica
// reads (store.MCPSessionWorkspace).

// mcpSessionHeader is the streamable-HTTP session header.
const mcpSessionHeader = "Mcp-Session-Id"

// mcpSessionlessProtocol is the MCP protocol version that removed sessions.
const mcpSessionlessProtocol = "2026-07-28"

// mcpSessionIDPrefix is how mark3labs/mcp-go, Render's MCP SDK, spells a
// session id: the prefix, then a UUID (server/streamable_http.go
// StatelessGeneratingSessionIdManager).
const mcpSessionIDPrefix = "mcp-session-"

func newMCPSessionID() string { return mcpSessionIDPrefix + uuid.NewString() }

// validMCPSessionID is mcp-go's check: the format alone, never whether this
// replica issued the id, so a session continues on any replica.
func validMCPSessionID(id string) bool {
	rest, ok := strings.CutPrefix(id, mcpSessionIDPrefix)
	return ok && uuid.Validate(rest) == nil
}

type mcpSessionKey struct{}

func withMCPSession(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, mcpSessionKey{}, id)
}

// mcpSessionFrom is the MCP session the request belongs to, "" for a
// sessionless request.
func mcpSessionFrom(ctx context.Context) string {
	id, _ := ctx.Value(mcpSessionKey{}).(string)
	return id
}

// mcpHTTPSession places a streamable-HTTP POST in its MCP session, as
// mcp-go's handler does: an initialize gets a new id in the Mcp-Session-Id
// response header, and a later request carries it back, to any replica. A
// request with no id is served as before, sessionless. An id that is not in
// mcp-go's format answers its 404 "Invalid session ID", which tells the client
// to initialize again. A request in the sessionless protocol, which bex does
// not speak (mcpProtocolVersions), is left for the SDK to refuse. It reports false when it has answered the request.
func mcpHTTPSession(w http.ResponseWriter, r *http.Request, initialize bool) (*http.Request, bool) {
	if r.Header.Get("Mcp-Protocol-Version") >= mcpSessionlessProtocol {
		return r, true
	}
	if initialize {
		w.Header().Set(mcpSessionHeader, newMCPSessionID())
		return r, true
	}
	id := r.Header.Get(mcpSessionHeader)
	if id == "" {
		return r, true
	}
	if !validMCPSessionID(id) {
		http.Error(w, "Invalid session ID", http.StatusNotFound)
		return r, false
	}
	return r.WithContext(withMCPSession(r.Context(), id)), true
}

// MCPSessionStore holds each MCP session's selected workspace, per caller.
// The control-plane store implements it (store.PGStore); without one, each
// bex-api process keeps its own (memMCPSessions).
type MCPSessionStore interface {
	MCPSessionWorkspace(ctx context.Context, sessionID, subject string, now time.Time) (string, error)
	SetMCPSessionWorkspace(ctx context.Context, sessionID, subject, workspaceID string, now time.Time) error
}

// memMCPSessions is MCPSessionStore in one process's memory, with the same
// sliding expiry. Render's server keeps the same in-memory store when it runs
// without Redis.
type memMCPSessions struct {
	mu   sync.Mutex
	rows map[[2]string]memMCPSession
}

type memMCPSession struct {
	workspace string
	expires   time.Time
}

func newMemMCPSessions() *memMCPSessions {
	return &memMCPSessions{rows: map[[2]string]memMCPSession{}}
}

func (m *memMCPSessions) MCPSessionWorkspace(_ context.Context, sessionID, subject string, now time.Time) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := [2]string{sessionID, subject}
	row, ok := m.rows[key]
	if !ok || !now.Before(row.expires) {
		return "", nil
	}
	row.expires = now.Add(store.MCPSessionTTL)
	m.rows[key] = row
	return row.workspace, nil
}

func (m *memMCPSessions) SetMCPSessionWorkspace(_ context.Context, sessionID, subject, workspaceID string, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for key, row := range m.rows {
		if !now.Before(row.expires) {
			delete(m.rows, key)
		}
	}
	m.rows[[2]string{sessionID, subject}] = memMCPSession{workspace: workspaceID, expires: now.Add(store.MCPSessionTTL)}
	return nil
}

// mcpSessions reads and writes the calling session's selection: the session
// the request belongs to, for the caller that sent it, so another credential
// presenting the same session id reads nothing.
type mcpSessions struct {
	store MCPSessionStore
	now   func() time.Time
}

// errNoMCPSession is Render's refusal to store a selection with no session to
// hold it (render-mcp-server pkg/session/session.go requestSession).
var errNoMCPSession = core.BadRequestSentence("cannot persist workspace without a session")

// selected is the workspace the calling session selected, "" when the request
// has no session or the session selected none or let it expire.
func (s mcpSessions) selected(ctx context.Context) (string, error) {
	id := mcpSessionFrom(ctx)
	if id == "" || s.store == nil {
		return "", nil
	}
	return s.store.MCPSessionWorkspace(ctx, id, core.SubjectFrom(ctx), s.now())
}

// selectWorkspace stores workspaceID as the calling session's selection.
func (s mcpSessions) selectWorkspace(ctx context.Context, workspaceID string) error {
	id := mcpSessionFrom(ctx)
	if id == "" || s.store == nil {
		return errNoMCPSession
	}
	return s.store.SetMCPSessionWorkspace(ctx, id, core.SubjectFrom(ctx), workspaceID, s.now())
}

// rememberSoleWorkspace is Render's list_workspaces: a listing of exactly one
// workspace selects it for the session (render-mcp-server pkg/owner/tools.go
// listWorkspaces). A sessionless request has nothing to store it in.
func (s mcpSessions) rememberSoleWorkspace(ctx context.Context, listed mcp.Result) error {
	result, ok := listed.(*mcp.CallToolResult)
	if !ok || result.IsError || len(result.Content) == 0 || mcpSessionFrom(ctx) == "" {
		return nil
	}
	text, ok := result.Content[0].(*mcp.TextContent)
	if !ok {
		return nil
	}
	var owners []struct {
		ID string `json:"id"`
	}
	if json.Unmarshal([]byte(text.Text), &owners) != nil || len(owners) != 1 || owners[0].ID == "" {
		return nil
	}
	return s.selectWorkspace(ctx, owners[0].ID)
}

type selectWorkspaceArgs struct {
	OwnerID string `json:"ownerID" jsonschema:"The ID of the workspace to select"`
}

// registerMCPSessionTools serves Render's select_workspace and
// get_selected_workspace (render-mcp-server pkg/owner/tools.go), with
// Render's descriptions, titles, hints and answers. Both are caller-scoped:
// neither takes workspaceId.
func registerMCPSessionTools(srv *mcp.Server, gate mcpWorkspaceGate) {
	mcputil.AddTool(srv, &mcp.Tool{
		Name:  "select_workspace",
		Title: "Select workspace",
		Description: "Deprecated: this tool is scheduled for removal; pass the confirmed workspaceId directly on each tool call instead. " +
			"Select a workspace for clients that rely on MCP session state. This tool should only be used after explicitly asking the user to select one, " +
			"it should not be invoked as part of an automated process. Having the wrong workspace selected can lead to destructive actions being performed on unintended resources.",
		Annotations: mcputil.NonDestructiveAnnotations(true, false),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in selectWorkspaceArgs) (*mcp.CallToolResult, any, error) {
		if err := gate.canAccessWorkspace(ctx, in.OwnerID); err != nil {
			return mcpCallError(ctx, err), nil, nil
		}
		if err := gate.sessions.selectWorkspace(ctx, in.OwnerID); err != nil {
			return mcpCallError(ctx, core.MCPError(err)), nil, nil
		}
		return mcputil.RenderPlainText(fmt.Sprintf("Workspace %s selected", in.OwnerID))
	})
	mcputil.AddTool(srv, &mcp.Tool{
		Name:  "get_selected_workspace",
		Title: "Get selected workspace",
		Description: "Get the workspace stored in the session compatibility fallback. " +
			"Request-scoped workspaces supplied with an explicit workspaceId are not reflected by this tool.",
		Annotations: mcputil.ReadOnlyAnnotations(),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
		workspace, err := gate.sessions.selected(ctx)
		if err != nil {
			return mcpCallError(ctx, core.MCPError(err)), nil, nil
		}
		if workspace == "" {
			return mcpCallError(ctx, errNoWorkspace), nil, nil
		}
		return mcputil.RenderPlainText(fmt.Sprintf("The currently selected workspace is: %s", workspace))
	})
}
