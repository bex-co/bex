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

package secrets

import (
	"context"
	"net/http"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// rest.go is the env-vars + secret-files REST fragment — Render public-API
// compatible: all five of Render's env-var endpoints (list, retrieve-one,
// replace-all, upsert-one, delete-one) and its four secret-file endpoints (list,
// retrieve-one, upsert-one, delete-one). Served under Render's noun /v1/services
// service routes. Behavior lives in the Service, so GraphQL and MCP stay
// identical.

// envVarWithCursor is Render's env-vars list-item envelope
// ({envVar:{key,value}, cursor}); GET/PUT return an array of these.
type envVarWithCursor struct {
	EnvVar EnvVarView `json:"envVar"`
	Cursor string     `json:"cursor"`
}

// toEnvVarList wraps key-sorted env vars in Render's cursor envelope; the key is
// a stable, opaque-enough cursor (as the App name is for services).
func toEnvVarList(vars []EnvVarView) []envVarWithCursor {
	out := make([]envVarWithCursor, 0, len(vars))
	for _, v := range vars {
		out = append(out, envVarWithCursor{EnvVar: v, Cursor: v.Key})
	}
	return out
}

// secretFileWithCursor is Render's secret-files list envelope ({secretFile:{name},
// cursor}); GET returns an array of these.
type secretFileWithCursor struct {
	SecretFile SecretFileName `json:"secretFile"`
	Cursor     string         `json:"cursor"`
}

// secretFileContentWithCursor is the same envelope around name + content, the
// replace-all PUT's echo of the new set.
type secretFileContentWithCursor struct {
	SecretFile SecretFileView `json:"secretFile"`
	Cursor     string         `json:"cursor"`
}

// toSecretFileList wraps name-sorted file names in Render's cursor envelope.
func toSecretFileList(files []SecretFileName) []secretFileWithCursor {
	out := make([]secretFileWithCursor, 0, len(files))
	for _, f := range files {
		out = append(out, secretFileWithCursor{SecretFile: f, Cursor: f.Name})
	}
	return out
}

// RegisterREST adds the Render-shaped env-vars endpoints. Store unconfigured =>
// the Service returns core.ErrSecretsUnavailable => 503 on these routes only.
func (s *Service) RegisterREST(mux *http.ServeMux) {
	const base = "/v1/services"
	// Bex's coherent environment-save extension. Render's env-var and secret-file
	// routes below save without deploying, as Render's API does (w8/186).
	mux.HandleFunc("PATCH "+base+"/{id}/environment", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		in, err := core.DecodeBody[EnvironmentPatch](r)
		if err != nil {
			return nil, err
		}
		return s.PatchEnvironment(r.Context(), r.PathValue("id"), in)
	}))

	s.registerEnvRoutes(mux, envRoutes{base: base, idParam: "id", keyParam: "key", fileParam: "name"})
	// A build source's build-time environment (Render's /v1/build-sources/{id}
	// env-vars and secret-files, w2/m254 t004): the same staged writes — saved
	// without building, as Render does — on the carrier, resolved through
	// BuildSourceScope so these routes never reach a service.
	buildSources := envRoutes{base: "/v1/build-sources", idParam: "buildSourceId", keyParam: "envVarKey", fileParam: "envVarKey",
		scope: s.BuildSourceScope}
	s.registerEnvRoutes(mux, buildSources)
	// The same coherent save on a build source: save_only, or rebuild, which
	// saves and starts one build, as Render's "Save and rebuild" (w1/m700).
	mux.HandleFunc("PATCH /v1/build-sources/{buildSourceId}/environment", buildSources.scoped(core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		in, err := core.DecodeBody[EnvironmentPatch](r)
		if err != nil {
			return nil, err
		}
		return s.PatchEnvironment(r.Context(), buildSources.id(r), in)
	})))
}

// envRoutes is one mount of the env-var and secret-file routes.
type envRoutes struct {
	base, idParam, keyParam, fileParam string
	// scope, when set, is the context a route acts in on its id (the build
	// source surface's); nil acts in the request's.
	scope func(context.Context, string) (context.Context, error)
}

func (p envRoutes) id(r *http.Request) string { return r.PathValue(p.idParam) }

// scoped wraps a handler so it runs in the mount's scope.
func (p envRoutes) scoped(next http.HandlerFunc) http.HandlerFunc {
	if p.scope == nil {
		return next
	}
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, err := p.scope(r.Context(), p.id(r))
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		next(w, r.WithContext(ctx))
	}
}

func (s *Service) registerEnvRoutes(mux *http.ServeMux, p envRoutes) {
	base := p.base
	mux.HandleFunc("GET "+base+"/{"+p.idParam+"}/env-vars", p.scoped(core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		vars, err := listPaged(p, r, s.ListEnvVarsPage)
		if err != nil {
			return nil, err
		}
		return toEnvVarList(vars), nil
	})))
	mux.HandleFunc("PUT "+base+"/{"+p.idParam+"}/env-vars", p.scoped(core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		in, err := core.DecodeBody[[]EnvVarView](r)
		if err != nil {
			return nil, err
		}
		vars, err := s.SetEnvVars(WithStagedWrite(r.Context()), p.id(r), in)
		if err != nil {
			return nil, err
		}
		return toEnvVarList(vars), nil
	})))
	// Render: bare {key,value}, no cursor envelope.
	mux.HandleFunc("GET "+base+"/{"+p.idParam+"}/env-vars/{"+p.keyParam+"}", p.scoped(core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		return s.GetEnvVar(r.Context(), p.id(r), r.PathValue(p.keyParam))
	})))
	mux.HandleFunc("PUT "+base+"/{"+p.idParam+"}/env-vars/{"+p.keyParam+"}", p.scoped(core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		write, err := core.DecodeBody[EnvVarWrite](r)
		if err != nil {
			return nil, err
		}
		return s.SetEnvVar(WithStagedWrite(r.Context()), p.id(r), r.PathValue(p.keyParam), write)
	})))
	// Render: delete => 204.
	mux.HandleFunc("DELETE "+base+"/{"+p.idParam+"}/env-vars/{"+p.keyParam+"}", p.scoped(core.HandleNoBody(http.StatusNoContent, func(r *http.Request) error {
		return s.DeleteEnvVar(WithStagedWrite(r.Context()), p.id(r), r.PathValue(p.keyParam))
	})))

	// Secret files (Render's /v1/services/{id}/secret-files and /v1/build-sources/{id}/secret-files) — names in the
	// list, contents on a single GET, same store + roll mechanism as env vars.
	mux.HandleFunc("GET "+base+"/{"+p.idParam+"}/secret-files", p.scoped(core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		files, err := listPaged(p, r, s.ListSecretFilesWithContentPage)
		if err != nil {
			return nil, err
		}
		out := make([]secretFileContentWithCursor, 0, len(files))
		for _, f := range files {
			out = append(out, secretFileContentWithCursor{SecretFile: f, Cursor: f.Name})
		}
		return out, nil
	})))
	// Render's update-secret-files-for-service: replace the whole set.
	mux.HandleFunc("PUT "+base+"/{"+p.idParam+"}/secret-files", p.scoped(core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		in, err := core.DecodeBody[[]SecretFileView](r)
		if err != nil {
			return nil, err
		}
		files, err := s.SetSecretFiles(WithStagedWrite(r.Context()), p.id(r), in)
		if err != nil {
			return nil, err
		}
		out := make([]secretFileContentWithCursor, 0, len(files))
		for _, f := range files {
			out = append(out, secretFileContentWithCursor{SecretFile: f, Cursor: f.Name})
		}
		return out, nil
	})))
	// Bare {name, content}.
	mux.HandleFunc("GET "+base+"/{"+p.idParam+"}/secret-files/{"+p.fileParam+"}", p.scoped(core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		return s.GetSecretFile(r.Context(), p.id(r), r.PathValue(p.fileParam))
	})))
	// Render's add-or-update-secret-file declares 200 as its only success, for
	// a create and an update alike ("OK. The secret file is created or
	// replaced"): 201 until its 2026-12-14 document (w8/074; round 14,
	// w2/m1156).
	mux.HandleFunc("PUT "+base+"/{"+p.idParam+"}/secret-files/{"+p.fileParam+"}", p.scoped(core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		req, err := core.DecodeBody[struct {
			Content *string `json:"content"`
		}](r)
		if err != nil {
			return nil, err
		}
		// Authorize before judging the content's presence: an unauthorized
		// caller reads the authz refusal, never the content's 400. The
		// staged context is the verb's own, so the head's rollout-grant
		// check judges as the verb would.
		staged := WithStagedWrite(r.Context())
		if err := s.authorizeSetSecretFile(staged, p.id(r)); err != nil {
			return nil, err
		}
		content, err := core.SecretFileContent(r.PathValue(p.fileParam), req.Content)
		if err != nil {
			return nil, err
		}
		return s.SetSecretFile(staged, p.id(r), r.PathValue(p.fileParam), content)
	})))
	// Render: delete => 204.
	mux.HandleFunc("DELETE "+base+"/{"+p.idParam+"}/secret-files/{"+p.fileParam+"}", p.scoped(core.HandleNoBody(http.StatusNoContent, func(r *http.Request) error {
		return s.DeleteSecretFile(WithStagedWrite(r.Context()), p.id(r), r.PathValue(p.fileParam))
	})))
}

// listPaged reads one page of a list. Render pages by default (a limit of 20),
// so an omitted cursor and limit is the first page, not the whole list
// (w8/191), and a zero limit is every row (w6/m1164).
func listPaged[T any](p envRoutes, r *http.Request, page func(context.Context, string, string, int) ([]T, error)) ([]T, error) {
	after, limit := core.ZeroEveryRow.PageParams(r.URL.Query())
	return page(r.Context(), p.id(r), after, limit)
}
