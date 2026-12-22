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

package sandbox

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// SharedFilesystemAgent is bex-api's client of the shared filesystem store's
// agent (ADR104 § Shared filesystems, w6/m888): the HTTP sidecar of the
// sfs-store StatefulSet, reachable only from bex-api, that creates a
// filesystem's directory in its workspace's tree with the filesystem's quota.
// bex-api asks it before OpenSandbox starts any pod that mounts the filesystem
// (a create, a resume), so no write lands outside the quota: the kubelet
// creates a missing subPath directory itself, and that directory would have
// none. BEX_SFS_AGENT_URL names it; unset, no sandbox mounts a shared
// filesystem.
type SharedFilesystemAgent struct {
	baseURL string
	http    *http.Client
}

// sfsAgentTimeout bounds one call: the agent makes a directory and sets its
// quota, which takes milliseconds. A delete removes a workspace's whole tree
// or one filesystem's, which takes longer for a large one, so it has its own
// bound.
const (
	sfsAgentTimeout       = 10 * time.Second
	sfsAgentDeleteTimeout = 2 * time.Minute
)

// sfsAgentMaxBody bounds an answer read: the workspace list is the largest,
// about 60 bytes a workspace. A list cut short does not parse, so it is
// refused, never read as a shorter list.
const sfsAgentMaxBody = 8 << 20

// sfsAgentRetryAfterSeconds is the Retry-After of the agent-down answer.
const sfsAgentRetryAfterSeconds = 5

// errSharedFilesystemStoreDown is a call the agent did not answer, or answered
// with its own failure (a 5xx or 429): the create or resume that needed it is
// refused, and may be sent again.
var errSharedFilesystemStoreDown = core.NewUnavailableError(CodeSharedFilesystemsUnavailable,
	"the shared filesystem store is not answering right now; retry in a few seconds",
	map[string]any{"retryAfterSeconds": sfsAgentRetryAfterSeconds})

// NewSharedFilesystemAgent builds the agent's client against its base URL
// (production: http://sfs-store.bex-sfs.svc:8080).
func NewSharedFilesystemAgent(baseURL string) *SharedFilesystemAgent {
	return &SharedFilesystemAgent{
		baseURL: strings.TrimRight(baseURL, "/"),
		http: &http.Client{
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

// call sends one request with no body to the agent, within timeout, and
// returns its status and body.
func (a *SharedFilesystemAgent) call(ctx context.Context, method, path string, timeout time.Duration) (int, []byte, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, a.baseURL+path, nil)
	if err != nil {
		return 0, nil, err
	}
	resp, err := a.http.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, sfsAgentMaxBody))
	return resp.StatusCode, body, err
}

// Ensure makes sure workspaceID's shared filesystem sfsID has its directory
// and quota on the store: the agent's `PUT
// /v1/workspaces/{workspaceId}/filesystems/{sfsId}`, which creates them, or
// finds them, and answers 200 with the filesystem's usage. The answer must
// name the filesystem asked for.
func (a *SharedFilesystemAgent) Ensure(ctx context.Context, workspaceID, sfsID string) error {
	status, body, err := a.call(ctx, http.MethodPut, "/v1/workspaces/"+url.PathEscape(workspaceID)+"/filesystems/"+url.PathEscape(sfsID), sfsAgentTimeout)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		log.Printf("sandbox: shared filesystem store unreachable (ensure %s in %s): %v", sfsID, workspaceID, err)
		return errSharedFilesystemStoreDown
	}
	switch {
	case status == http.StatusOK || status == http.StatusCreated:
		var got struct {
			WorkspaceID string `json:"workspaceId"`
			ID          string `json:"id"`
		}
		if json.Unmarshal(body, &got) != nil || got.WorkspaceID != workspaceID || got.ID != sfsID {
			return fmt.Errorf("shared filesystem store: ensure %s in %s answered %d %s", sfsID, workspaceID, status, truncate(body))
		}
		return nil
	case status >= http.StatusInternalServerError || status == http.StatusTooManyRequests:
		log.Printf("sandbox: shared filesystem store failed (ensure %s in %s): %d %s", sfsID, workspaceID, status, agentError(body))
		return errSharedFilesystemStoreDown
	default:
		// A 4xx is a request the agent refuses: bex-api's own fault, never the
		// caller's, so it is the 500 it is.
		return fmt.Errorf("shared filesystem store: ensure %s in %s: %d %s", sfsID, workspaceID, status, agentError(body))
	}
}

// DeleteWorkspace deletes everything the store holds of workspaceID: every
// one of its shared filesystems' directories, their data and their quotas.
// The agent's `DELETE /v1/workspaces/{workspaceId}` answers 204, also for a
// workspace it holds nothing of, so a repeat is a success.
func (a *SharedFilesystemAgent) DeleteWorkspace(ctx context.Context, workspaceID string) error {
	return a.delete(ctx, "/v1/workspaces/"+url.PathEscape(workspaceID), "workspace "+workspaceID)
}

// delete sends one of the agent's deletes, whose 204 (or 200) is done.
func (a *SharedFilesystemAgent) delete(ctx context.Context, path, what string) error {
	status, body, err := a.call(ctx, http.MethodDelete, path, sfsAgentDeleteTimeout)
	if err != nil {
		return fmt.Errorf("shared filesystem store: delete %s: %w", what, err)
	}
	if status != http.StatusNoContent && status != http.StatusOK {
		return fmt.Errorf("shared filesystem store: delete %s: %d %s", what, status, agentError(body))
	}
	return nil
}

// Delete deletes workspaceID's shared filesystem sfsID from the store: its
// directory, its data and its quota (w8-routine/m986). The agent's `DELETE
// /v1/workspaces/{workspaceId}/filesystems/{sfsId}` answers 204, also for a
// filesystem it holds nothing of, so a repeat is a success.
func (a *SharedFilesystemAgent) Delete(ctx context.Context, workspaceID, sfsID string) error {
	return a.delete(ctx, "/v1/workspaces/"+url.PathEscape(workspaceID)+"/filesystems/"+url.PathEscape(sfsID), sfsID+" in "+workspaceID)
}

// Filesystems is the ids of every shared filesystem of workspaceID the store
// holds a directory of: the agent's `GET /v1/workspaces/{workspaceId}`, whose
// 404 is a workspace it holds nothing of. An answer that does not parse is an
// error, never an empty list.
func (a *SharedFilesystemAgent) Filesystems(ctx context.Context, workspaceID string) ([]string, error) {
	status, body, err := a.call(ctx, http.MethodGet, "/v1/workspaces/"+url.PathEscape(workspaceID), sfsAgentTimeout)
	if err != nil {
		return nil, fmt.Errorf("shared filesystem store: list the filesystems of %s: %w", workspaceID, err)
	}
	if status == http.StatusNotFound {
		return []string{}, nil
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("shared filesystem store: list the filesystems of %s: %d %s", workspaceID, status, agentError(body))
	}
	var w struct {
		WorkspaceID string `json:"workspaceId"`
		Filesystems *[]struct {
			ID string `json:"id"`
		} `json:"filesystems"`
	}
	if err := json.Unmarshal(body, &w); err != nil || w.Filesystems == nil || w.WorkspaceID != workspaceID {
		return nil, fmt.Errorf("shared filesystem store: list the filesystems of %s answered %s", workspaceID, truncate(body))
	}
	out := make([]string, 0, len(*w.Filesystems))
	for _, f := range *w.Filesystems {
		out = append(out, f.ID)
	}
	return out, nil
}

// ListWorkspaces is every workspace the store holds data of: the agent's
// `GET /v1/workspaces`. An answer that does not parse is an error, never an
// empty list.
func (a *SharedFilesystemAgent) ListWorkspaces(ctx context.Context) ([]string, error) {
	status, body, err := a.call(ctx, http.MethodGet, "/v1/workspaces", sfsAgentTimeout)
	if err != nil {
		return nil, fmt.Errorf("shared filesystem store: list workspaces: %w", err)
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("shared filesystem store: list workspaces: %d %s", status, agentError(body))
	}
	var page struct {
		Workspaces *[]struct {
			WorkspaceID string `json:"workspaceId"`
		} `json:"workspaces"`
	}
	if err := json.Unmarshal(body, &page); err != nil || page.Workspaces == nil {
		return nil, fmt.Errorf("shared filesystem store: list workspaces answered %s", truncate(body))
	}
	out := make([]string, 0, len(*page.Workspaces))
	for _, w := range *page.Workspaces {
		out = append(out, w.WorkspaceID)
	}
	return out, nil
}

// agentError is the agent's `{"error": "..."}` message, or the body as it is.
func agentError(body []byte) string {
	var envelope struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(body, &envelope) == nil && envelope.Error != "" {
		return envelope.Error
	}
	return truncate(body)
}
