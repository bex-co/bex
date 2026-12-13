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

package agentsession

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
)

//go:embed agent-profiles.json
var agentProfilesJSON []byte

// AgentProfileManifest is the release-locked, non-secret runtime profile contract
// shared by bex-api and the in-pod driver (w5/m77).
type AgentProfileManifest struct {
	Version  int            `json:"version"`
	Profiles []AgentProfile `json:"profiles"`
}

// AgentProfile binds a public profile id to an operator-owned executable and the
// model-proxy routing metadata the gateway credential path expects.
type AgentProfile struct {
	ID               string            `json:"id"`
	Executable       string            `json:"executable"`
	Args             []string          `json:"args"`
	Env              map[string]string `json:"env"`
	ModelEndpoint    string            `json:"modelEndpoint"`
	NPMPackage       string            `json:"npmPackage"`
	Authentication   string            `json:"authentication"`
	PermissionPolicy string            `json:"permissionPolicy"`
	ModelProxy       ModelProxyRoute   `json:"modelProxy"`
	// SessionState names the HOME-relative dirs/files carrying this agent's
	// on-disk conversation state — the substrate of ADR047 D3's `session/load`
	// resume rung inside one sandbox (w5/m84). A fresh sandbox has none, so a
	// follow-up there primes from the durable transcript instead.
	SessionState []string `json:"sessionState"`
	// NativeBinary is a provider CLI shipped as a native binary rather than an
	// npm package (ADR108 D2); the image build verifies and installs it.
	NativeBinary *NativeBinary `json:"nativeBinary,omitempty"`
	// Model is the only model the profile runs (ADR108 D4).
	Model string `json:"model,omitempty"`
	// PlatformOnly profiles run only on a bex-owned model route, never on a
	// workspace's own key (ADR108 D5).
	PlatformOnly bool `json:"platformOnly,omitempty"`
	// RequiresDataUseAcknowledgement marks a profile whose model provider may
	// train on what its sessions send: it stays off in a workspace until an
	// admin acknowledges that (w7/m392; originally set for muse on Meta's
	// contributor tier, removed when muse moved to Standard-mode muse-ember-1.1).
	RequiresDataUseAcknowledgement bool `json:"requiresDataUseAcknowledgement,omitempty"`
	// SessionConfig is the ACP session config the driver sets after
	// session/new and session/load (ADR108 D3).
	SessionConfig map[string]string `json:"sessionConfig,omitempty"`
	// NodeRuntime is the Node.js binary the driver runs the executable with,
	// for an adapter whose engines exclude the image's own Node (ADR114 D2:
	// DeepSeek Harness needs Node 24); the agent's shell keeps the image's.
	NodeRuntime string `json:"nodeRuntime,omitempty"`
}

// NativeBinary pins a downloaded executable: its version, install path and,
// per image architecture (amd64, arm64), the URL and SHA-256 of the artifact.
type NativeBinary struct {
	Version   string                    `json:"version"`
	Path      string                    `json:"path"`
	Artifacts map[string]NativeArtifact `json:"artifacts"`
}

// NativeArtifact is one architecture's download.
type NativeArtifact struct {
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
}

// ModelProxyRoute describes how the driver points a provider SDK at the gateway
// model proxy for a profile.
type ModelProxyRoute struct {
	BaseURLEnv    string  `json:"baseUrlEnv"`
	BaseURLSuffix *string `json:"baseUrlSuffix"`
	CredentialEnv string  `json:"credentialEnv"`
}

var (
	agentProfilesManifest    AgentProfileManifest
	agentProfilesMu          sync.RWMutex
	agentProfilesByID        map[string]AgentProfile
	profileIDPattern         = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	profileExecutablePattern = regexp.MustCompile(`^/usr/local/bin/[a-zA-Z0-9_-]+$`)
	// An exact version, prerelease included: DeepSeek Harness publishes only
	// release candidates (ADR114).
	profilePackagePattern  = regexp.MustCompile(`^@[a-z0-9-]+/[a-z0-9-]+@[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z]+(?:\.[0-9A-Za-z]+)*)?$`)
	profileStatePattern    = regexp.MustCompile(`^\.[a-zA-Z0-9_-]+(?:\.[a-zA-Z0-9_-]+)*$`)
	profileEndpointPattern = regexp.MustCompile(`^https://[a-z0-9]+(?:[.-][a-z0-9]+)*\.[a-z]+(?:/[a-zA-Z0-9_-]+)*$`)
	profileSuffixPattern   = regexp.MustCompile(`^(?:/[a-zA-Z0-9_-]+)*$`)
	envNamePattern         = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*$`)
	configTokenPattern     = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*$`)
	nativeURLPattern       = regexp.MustCompile(`^https://[a-z0-9]+(?:[.-][a-z0-9]+)*\.[a-z]+/[!#-~]*$`)
	nativeVersionPattern   = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z.+-]*$`)
	nativePathPattern      = regexp.MustCompile(`^/opt/[a-z0-9-]+/[a-z0-9-]+$`)
	nodeRuntimePattern     = regexp.MustCompile(`^/opt/[a-z0-9-]+/bin/node$`)
)

func init() {
	if err := json.Unmarshal(agentProfilesJSON, &agentProfilesManifest); err != nil {
		panic(fmt.Sprintf("agent profiles manifest: %v", err))
	}
	if err := validateAgentProfilesManifest(agentProfilesManifest); err != nil {
		panic(fmt.Sprintf("agent profiles manifest: %v", err))
	}
	agentProfilesByID = make(map[string]AgentProfile, len(agentProfilesManifest.Profiles))
	for _, profile := range agentProfilesManifest.Profiles {
		agentProfilesByID[profile.ID] = profile
	}
}

func validateAgentProfilesManifest(m AgentProfileManifest) error {
	if m.Version != 1 || len(m.Profiles) == 0 {
		return fmt.Errorf("version must be 1 and profiles must be nonempty")
	}
	seen := make(map[string]struct{}, len(m.Profiles))
	commands := make(map[string]bool)
	for _, profile := range m.Profiles {
		id := profile.ID
		if !profileIDPattern.MatchString(id) {
			return fmt.Errorf("profile id is required")
		}
		if _, dup := seen[id]; dup {
			return fmt.Errorf("duplicate profile id %q", id)
		}
		seen[id] = struct{}{}
		if !profileExecutablePattern.MatchString(profile.Executable) || commands[profile.Executable] {
			return fmt.Errorf("profile %q: executable must be a unique installed adapter path", id)
		}
		commands[profile.Executable] = true
		if profile.Args == nil || profile.Env == nil {
			return fmt.Errorf("profile %q: args and env are required", id)
		}
		for _, arg := range profile.Args {
			if strings.ContainsRune(arg, 0) {
				return fmt.Errorf("profile %q: unsafe arg", id)
			}
		}
		for key, value := range profile.Env {
			if !envNamePattern.MatchString(key) || strings.ContainsRune(value, 0) {
				return fmt.Errorf("profile %q: invalid env", id)
			}
		}
		if !profilePackagePattern.MatchString(profile.NPMPackage) {
			return fmt.Errorf("profile %q: exact npm package pin is required", id)
		}
		if profile.Authentication != "environment" || profile.PermissionPolicy != "sandbox-auto-approve" {
			return fmt.Errorf("profile %q: unsupported authentication or permission policy", id)
		}
		if len(profile.SessionState) == 0 {
			return fmt.Errorf("profile %q: session state is required", id)
		}
		for _, value := range profile.SessionState {
			if !profileStatePattern.MatchString(value) {
				return fmt.Errorf("profile %q: unsafe session state path", id)
			}
		}
		if !profileEndpointPattern.MatchString(profile.ModelEndpoint) {
			return fmt.Errorf("profile %q: invalid model endpoint", id)
		}

		route := profile.ModelProxy
		if route.BaseURLSuffix == nil || !profileSuffixPattern.MatchString(*route.BaseURLSuffix) || route.BaseURLEnv == route.CredentialEnv {
			return fmt.Errorf("profile %q: incomplete model proxy routing", id)
		}
		for _, name := range []string{"BEX_AGENT_MODEL_API_KEY", route.BaseURLEnv, route.CredentialEnv} {
			if _, exists := profile.Env[name]; exists {
				return fmt.Errorf("profile %q: bootstrap env overrides model routing", id)
			}
		}
		for _, name := range []string{route.BaseURLEnv, route.CredentialEnv} {
			if !envNamePattern.MatchString(name) {
				return fmt.Errorf("profile %q: model proxy env %q is invalid", id, name)
			}
		}
		if err := validateOptionalProfileFields(profile); err != nil {
			return err
		}
	}
	return nil
}

func validateOptionalProfileFields(profile AgentProfile) error {
	id := profile.ID
	if native := profile.NativeBinary; native != nil {
		if !nativeVersionPattern.MatchString(native.Version) || !nativePathPattern.MatchString(native.Path) || len(native.Artifacts) == 0 {
			return fmt.Errorf("profile %q: invalid native binary", id)
		}
		for arch, artifact := range native.Artifacts {
			if (arch != "amd64" && arch != "arm64") || !nativeURLPattern.MatchString(artifact.URL) || !sha256Hex.MatchString(artifact.SHA256) {
				return fmt.Errorf("profile %q: invalid native binary artifact", id)
			}
		}
	}
	// A model id as a route takes it: an OpenRouter one has a provider
	// segment and may be a ~ alias (ADR114).
	if profile.Model != "" && !modelIDPattern.MatchString(profile.Model) {
		return fmt.Errorf("profile %q: invalid model", id)
	}
	if profile.NodeRuntime != "" && !nodeRuntimePattern.MatchString(profile.NodeRuntime) {
		return fmt.Errorf("profile %q: invalid node runtime", id)
	}
	for key, value := range profile.SessionConfig {
		if !configTokenPattern.MatchString(key) || !configTokenPattern.MatchString(value) {
			return fmt.Errorf("profile %q: invalid sessionConfig entry", id)
		}
	}
	return nil
}

// AgentProfileIDs returns the supported public profile identifiers in stable order.
func AgentProfileIDs() []string {
	agentProfilesMu.RLock()
	defer agentProfilesMu.RUnlock()
	ids := make([]string, 0, len(agentProfilesByID))
	for id := range agentProfilesByID {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// LookupAgentProfile resolves a public profile id to the release-locked manifest row.
func LookupAgentProfile(agent string) (AgentProfile, bool) {
	agentProfilesMu.RLock()
	profile, ok := agentProfilesByID[strings.ToLower(strings.TrimSpace(agent))]
	agentProfilesMu.RUnlock()
	profile.Args = slices.Clone(profile.Args)
	profile.Env = maps.Clone(profile.Env)
	profile.SessionState = slices.Clone(profile.SessionState)
	profile.SessionConfig = maps.Clone(profile.SessionConfig)
	if profile.NativeBinary != nil {
		native := *profile.NativeBinary
		native.Artifacts = maps.Clone(native.Artifacts)
		profile.NativeBinary = &native
	}
	if profile.ModelProxy.BaseURLSuffix != nil {
		value := *profile.ModelProxy.BaseURLSuffix
		profile.ModelProxy.BaseURLSuffix = &value
	}
	return profile, ok
}

// SetProfileRequiresDataUseForTest overrides RequiresDataUseAcknowledgement on
// an existing manifest profile for a test and returns a restore function. It
// lets tests exercise the data-use acknowledgement gate even when no shipped
// profile currently requires one.
func SetProfileRequiresDataUseForTest(agent string, required bool) func() {
	id := strings.ToLower(strings.TrimSpace(agent))
	agentProfilesMu.Lock()
	prev, ok := agentProfilesByID[id]
	if ok {
		updated := prev
		updated.RequiresDataUseAcknowledgement = required
		agentProfilesByID[id] = updated
	}
	agentProfilesMu.Unlock()
	return func() {
		if !ok {
			return
		}
		agentProfilesMu.Lock()
		agentProfilesByID[id] = prev
		agentProfilesMu.Unlock()
	}
}

// AgentProfileCommand returns the operator-owned executable for a profile id.
func AgentProfileCommand(agent string) string {
	profile, _ := LookupAgentProfile(agent)
	return profile.Executable
}

// AgentProfileRuntimeJSON renders args/env JSON for the sandbox driver environment.
func AgentProfileRuntimeJSON(agent string) (argsJSON, envJSON string) {
	profile, ok := LookupAgentProfile(agent)
	if !ok {
		return "", ""
	}
	if len(profile.Args) > 0 {
		raw, _ := json.Marshal(profile.Args)
		argsJSON = string(raw)
	}
	if len(profile.Env) > 0 {
		raw, _ := json.Marshal(profile.Env)
		envJSON = string(raw)
	}
	return argsJSON, envJSON
}
