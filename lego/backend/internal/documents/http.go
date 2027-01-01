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

package documents

import (
	"mime"
	"net/http"
	"strconv"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

const downloadPath = "/documents/"

// DownloadPattern is the address DownloadURL answers, behind the auth gate. It
// is outside /v1 because it is the dashboard's, not a route of the REST API.
const DownloadPattern = "GET " + downloadPath + "{ownerId}/{documentId}"

// DownloadHandler serves a document's exact bytes to a signed-in member.
func (s *Service) DownloadHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// A GET pattern takes HEAD too, which would record a download of nothing.
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			core.WriteErrStatus(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		d, err := s.Download(r.Context(), r.PathValue("ownerId"), r.PathValue("documentId"))
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		h := w.Header()
		h.Set("Content-Type", "application/pdf")
		h.Set("Content-Length", strconv.Itoa(len(d.Content)))
		// Opened in the tab, as on Render, and saved under a name with the version.
		h.Set("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": d.File}))
		// The API's default-src 'none' would also stop a browser's PDF viewer.
		h.Set("Content-Security-Policy", "frame-ancestors 'none'")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(d.Content)
	})
}
