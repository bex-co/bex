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

package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"path"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// RuntimeDetection is the dashboard-facing verdict for one repository
// directory. Empty fields mean unknown; GraphQL renders them as null.
type RuntimeDetection struct {
	Runtime         string
	MatchedManifest string
}

type runtimeManifest struct {
	name    string
	runtime string
}

const dockerManifest = "Dockerfile"

// Render's public docs do not publish its auto-detection precedence. The
// milestone's conservative fallback is therefore Dockerfile-first, with native
// manifests in one tier. If more than one native runtime appears, returning
// unknown is safer than silently choosing an undocumented language precedence.
//
// Render reads more: its repoSuggestion falls back to the repository's
// languages (repoSuggestion.languages), which are unknown here.
var nativeRuntimeManifests = []runtimeManifest{
	{name: "go.mod", runtime: "go"},
	{name: "package.json", runtime: "node"},
	{name: "requirements.txt", runtime: "python"},
	{name: "pyproject.toml", runtime: "python"},
	{name: "Gemfile", runtime: "ruby"},
	{name: "mix.exs", runtime: "elixir"},
	{name: "Cargo.toml", runtime: "rust"},
}

// DetectRuntime is a pure manifest-to-runtime mapping. Dockerfile wins; one
// unique native runtime wins; no signal or conflicting native signals are
// unknown. Multiple manifests for the same runtime (Python's two supported
// forms) are not ambiguous and retain the first table entry as evidence.
func DetectRuntime(entries []RepoTreeEntry) RuntimeDetection {
	files := make(map[string]struct{}, len(entries))
	for _, entry := range entries {
		if entry.Type == "file" {
			files[entry.Name] = struct{}{}
		}
	}
	if _, ok := files[dockerManifest]; ok {
		return RuntimeDetection{Runtime: "docker", MatchedManifest: dockerManifest}
	}
	var detection RuntimeDetection
	for _, manifest := range nativeRuntimeManifests {
		if _, ok := files[manifest.name]; !ok {
			continue
		}
		if detection.Runtime == "" {
			detection = RuntimeDetection{Runtime: manifest.runtime, MatchedManifest: manifest.name}
			continue
		}
		if detection.Runtime != manifest.runtime {
			return RuntimeDetection{}
		}
	}
	return detection
}

// publicRepoManifests answers which runtime manifests a public repository has
// in target's folder, as anyone reads it, spending no budget that other reads
// of its host need and every workspace shares (w6/185, w3-routine/358):
//
//   - github.com: a HEAD each on its raw CDN, after the Git advertisement when
//     target names no branch. api.github.com allows 60 requests an hour.
//   - gitlab.com: one GraphQL question for all of them. GraphQL has 240
//     requests an hour of its own, and everything else but Git shares 60
//     (https://docs.gitlab.com/user/gitlab_com/rate_limits/).
//   - bitbucket.org: a HEAD each on its raw files. Its API allows 60 requests
//     an hour, which the commit lookups of deploys need (publicHostCommitURL).
//
// It answers none unless every read was an answer: a manifest the host did not
// speak for (a timeout, a 429) could be the one that decides the runtime. A
// private repository and a missing one have none alike.
func (s *Service) publicRepoManifests(ctx context.Context, target repoTreeTarget) []RepoTreeEntry {
	files := []string{path.Join(target.rootDir, dockerManifest)}
	for _, manifest := range nativeRuntimeManifests {
		files = append(files, path.Join(target.rootDir, manifest.name))
	}
	var found []string
	var err error
	switch target.elsewhere.host {
	case "gitlab.com":
		found, err = gitlabFiles(ctx, s.anonymousGitClient(noPublicGitRedirect), target.elsewhere.path, target.branch, files)
	case "bitbucket.org":
		ref := "HEAD"
		if target.branch != "" {
			ref = "refs/heads/" + target.branch
		}
		// Its names are lowercase, and it redirects any other spelling.
		prefix := strings.ToLower(target.elsewhere.rawPrefix) + escapeRepoPath(ref) + "/"
		found, err = publicFiles(ctx, s.anonymousGitClient(noPublicGitRedirect), files, func(file string) string {
			return prefix + escapeRepoPath(file)
		})
	default:
		branch := target.branch
		if branch == "" {
			branch = s.readPublicGitHead(ctx, githubPublicAdvertisementURL(target.owner, target.repo)).branch
			if !core.ValidGitRefName(branch) {
				return nil
			}
		}
		found, err = publicFiles(ctx, s.anonymousGitClient(publicGitRedirect), files, func(file string) string {
			return rawContentURL(target.owner, target.repo, "refs/heads/"+branch, file)
		})
	}
	if err != nil {
		log.Printf("github: runtime manifests of public %q had no answer: %v", target.repository(), err)
		return nil
	}
	entries := make([]RepoTreeEntry, len(found))
	for i, file := range found {
		entries[i] = RepoTreeEntry{Name: path.Base(file), Type: "file"}
	}
	return entries
}

// publicFiles answers which of files exist at the URL each has, asked for all
// at once.
func publicFiles(ctx context.Context, client *http.Client, files []string, urlOf func(file string) string) ([]string, error) {
	exists := make([]bool, len(files))
	group, ctx := errgroup.WithContext(ctx)
	for i, file := range files {
		group.Go(func() (err error) {
			exists[i], err = publicFileExists(ctx, client, urlOf(file))
			return err
		})
	}
	if err := group.Wait(); err != nil {
		return nil, err
	}
	var found []string
	for i, file := range files {
		if exists[i] {
			found = append(found, file)
		}
	}
	return found, nil
}

const (
	gitlabGraphQLURL = "https://gitlab.com/api/graphql"
	// maxGitLabFilesAnswer is far past gitlabFilesQuery's answer: a path and a
	// mode for each file asked about.
	maxGitLabFilesAnswer = 64 << 10
	// No $branch is the default one. HEADS keeps a tag of the same name out.
	gitlabFilesQuery = `query($project: ID!, $branch: String, $files: [String!]!) {
  project(fullPath: $project) {
    repository { blobs(ref: $branch, refType: HEADS, paths: $files) { nodes { path mode } } }
  }
}`
)

// gitlabFiles answers which of files a public gitlab.com project has on branch
// ("" for its default one). A project it does not show, private or missing,
// has none.
func gitlabFiles(ctx context.Context, client *http.Client, project, branch string, files []string) ([]string, error) {
	variables := map[string]any{"project": project, "files": files}
	if branch != "" {
		variables["branch"] = branch
	}
	question, err := json.Marshal(map[string]any{"query": gitlabFilesQuery, "variables": variables})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, gitlabGraphQLURL, bytes.NewReader(question))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}
	var answer struct {
		Data *struct {
			Project struct {
				Repository struct {
					Blobs struct {
						Nodes []struct{ Path, Mode string }
					}
				}
			}
		}
		Errors []struct{}
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxGitLabFilesAnswer)).Decode(&answer); err != nil {
		return nil, err
	}
	if answer.Data == nil || len(answer.Errors) != 0 {
		return nil, errors.New("GraphQL errors")
	}
	var found []string
	for _, node := range answer.Data.Project.Repository.Blobs.Nodes {
		// A folder and a submodule are listed too, by their Git modes.
		if strings.HasPrefix(node.Mode, "100") || node.Mode == "120000" {
			found = append(found, node.Path)
		}
	}
	return found, nil
}

// publicFileExists asks for a file's headers alone. Any answer but the file or
// a 404 is an error: it says nothing about the file.
func publicFileExists(ctx context.Context, client *http.Client, file string) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, file, nil)
	if err != nil {
		return false, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return false, err
	}
	_ = resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		return true, nil
	case http.StatusNotFound:
		return false, nil
	}
	return false, fmt.Errorf("status %d", resp.StatusCode)
}

func (s *Service) runtimeDetectionMemo() *core.TTLCache[RuntimeDetection] {
	s.runtimeDetectionOnce.Do(func() {
		s.runtimeDetectionCache = core.NewTTLCache[RuntimeDetection]()
	})
	return s.runtimeDetectionCache
}

// DetectRepoRuntime combines the authorized probe with the pure heuristic, for
// a connected GitHub repository or a public one on GitHub, GitLab or Bitbucket;
// an empty branch is the default one. Probe failures and unrecognized trees
// intentionally return an empty verdict without a transport error so the wizard
// remains manual.
func (s *Service) DetectRepoRuntime(ctx context.Context, ownerID, repoURL, branch, rootDir string) (RuntimeDetection, error) {
	ctx = core.WithWorkspace(ctx, ownerID)
	if err := s.Authorize(ctx, repoReadRelation); err != nil {
		return RuntimeDetection{}, err
	}
	target, ok, err := s.repoTreeTarget(ctx, repoURL, branch, rootDir)
	if err != nil {
		return RuntimeDetection{}, err
	}
	if !ok {
		return RuntimeDetection{}, nil
	}
	cacheKey := target.cacheKey()
	if cached, ok := s.runtimeDetectionMemo().Get(cacheKey); ok {
		return cached, nil
	}
	value, err, _ := s.runtimeDetectionFlight.Do(cacheKey, func() (any, error) {
		if cached, ok := s.runtimeDetectionMemo().Get(cacheKey); ok {
			return cached, nil
		}
		// The probe answers every caller waiting on it, so it does not end with
		// the one that started it; probeRepoTree bounds it.
		probe, err := s.probeRepoTree(context.WithoutCancel(ctx), target)
		if err != nil {
			return RuntimeDetection{}, err
		}
		detection := RuntimeDetection{}
		ttl := runtimeDetectionUnknownTTL
		if !probe.Unknown {
			detection = DetectRuntime(probe.Entries)
			if detection.Runtime != "" {
				ttl = runtimeDetectionCacheTTL
			}
		}
		s.runtimeDetectionMemo().Put(cacheKey, detection, time.Now().Add(ttl))
		return detection, nil
	})
	if err != nil {
		return RuntimeDetection{}, err
	}
	return value.(RuntimeDetection), nil
}
