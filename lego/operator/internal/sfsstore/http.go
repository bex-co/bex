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

package sfsstore

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
)

// NewHandler serves the agent's API to bex-api. JSON in and out; every error
// is {"error": "..."}.
//
//	PUT    /v1/workspaces/{workspaceId}/filesystems/{sfsId}  200 {workspaceId, id, usedBytes, limitBytes}
//	DELETE /v1/workspaces/{workspaceId}/filesystems/{sfsId}  204, also when already absent
//	GET    /v1/workspaces/{workspaceId}                      200 {workspaceId, usedBytes, filesystems: [{id, usedBytes, limitBytes}]}, 404
//	GET    /v1/workspaces                                    200 {workspaces: [{workspaceId, usedBytes}]}
//	DELETE /v1/workspaces/{workspaceId}                      204, also when already absent
//
// A DELETE answers once what it names is out of reach; its files go after that
// (Store.Reap). usedBytes of a workspace counts them until then.
//
// An id that is not bex's format is 400 and touches nothing. Other paths are
// 404, other methods 405.
func NewHandler(s *Store, logger *slog.Logger) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	h := &handler{store: s, log: logger}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/workspaces", h.workspaces)
	mux.HandleFunc("/v1/workspaces/{workspaceId}", h.workspace)
	mux.HandleFunc("/v1/workspaces/{workspaceId}/filesystems/{sfsId}", h.filesystem)
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "not found")
	})
	return mux
}

type handler struct {
	store *Store
	log   *slog.Logger
}

func (h *handler) workspaces(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	usage, err := h.store.Workspaces()
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Workspaces []WorkspaceUsage `json:"workspaces"`
	}{usage})
}

func (h *handler) workspace(w http.ResponseWriter, r *http.Request) {
	ws := r.PathValue("workspaceId")
	switch r.Method {
	case http.MethodGet:
		workspace, err := h.store.Workspace(ws)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, workspace)
	case http.MethodDelete:
		if err := h.store.Delete(ws); err != nil {
			h.fail(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		methodNotAllowed(w, http.MethodGet+", "+http.MethodDelete)
	}
}

func (h *handler) filesystem(w http.ResponseWriter, r *http.Request) {
	ws, sfs := r.PathValue("workspaceId"), r.PathValue("sfsId")
	switch r.Method {
	case http.MethodPut:
		f, err := h.store.Put(ws, sfs)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, struct {
			WorkspaceID string `json:"workspaceId"`
			Filesystem
		}{ws, f})
	case http.MethodDelete:
		if err := h.store.DeleteFilesystem(ws, sfs); err != nil {
			h.fail(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		methodNotAllowed(w, http.MethodPut+", "+http.MethodDelete)
	}
}

func (h *handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrInvalidID):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	default:
		h.log.Error("request failed", "method", r.Method, "path", r.URL.Path, "error", err)
		writeError(w, http.StatusInternalServerError, err.Error())
	}
}

func methodNotAllowed(w http.ResponseWriter, allow string) {
	w.Header().Set("Allow", allow)
	writeError(w, http.StatusMethodNotAllowed, "method not allowed")
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, struct {
		Error string `json:"error"`
	}{message})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
