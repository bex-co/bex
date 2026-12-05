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
	"encoding/json"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// Render CLI v2.40.0 (w3/m747) calls two features Render keeps in early
// access and bex does not offer (ADR104 § Out of scope): a sandbox port at a
// public URL (`sandboxes ports expose|hide|list`, `sandboxes create
// --expose-ports`) and shared filesystems (`shared-filesystems list`,
// `sandboxes create --shared-filesystem`, and since v2.41.0
// `shared-filesystems create --name`, w8/m783). Neither is in Render's public
// OpenAPI. Each request is refused with a sentence that names the feature,
// never the router's bare 404 or strict decoding's `unknown field
// "exposedPorts"`, which the CLI prints as they come.
const (
	// CodeSandboxPortsUnsupported names sandbox ports at a public URL.
	CodeSandboxPortsUnsupported = "SANDBOX_PORTS_UNSUPPORTED"
	// CodeSharedFilesystemsUnsupported names shared filesystems.
	CodeSharedFilesystemsUnsupported = "SHARED_FILESYSTEMS_UNSUPPORTED"

	portsNotOffered             = "sandbox ports at a public URL are not available on bex yet"
	sharedFilesystemsNotOffered = "shared filesystems are not available on bex yet"
)

// NotOfferedRoutes are the routes of those two features, as the pinned
// client's generated requests name them. Each answers a 404 with the sentence
// above (ADR018 § Render operation omissions). The composition root mounts
// them apart from the Service: they answer the same for every id and whether
// or not a sandbox runtime is configured, they read no workspace data, and so
// they cannot tell a caller whether a sandbox exists.
var NotOfferedRoutes = map[string]core.NotOffered{
	"GET /v1/sandboxes/{id}/ports":           {Code: CodeSandboxPortsUnsupported, Message: portsNotOffered},
	"GET /v1/sandboxes/{id}/ports/{port}":    {Code: CodeSandboxPortsUnsupported, Message: portsNotOffered},
	"PUT /v1/sandboxes/{id}/ports/{port}":    {Code: CodeSandboxPortsUnsupported, Message: portsNotOffered},
	"DELETE /v1/sandboxes/{id}/ports/{port}": {Code: CodeSandboxPortsUnsupported, Message: portsNotOffered},
	"GET /v1/shared-filesystems":             {Code: CodeSharedFilesystemsUnsupported, Message: sharedFilesystemsNotOffered},
	"POST /v1/shared-filesystems":            {Code: CodeSharedFilesystemsUnsupported, Message: sharedFilesystemsNotOffered},
}

// refuseNotOfferedCreateFields refuses a create that asks for either feature:
// `--expose-ports` sends exposedPorts and `--shared-filesystem` sends
// sharedFilesystems. A declared field bex cannot honor is refused, never
// dropped, so no sandbox starts without the ports or the mount its caller
// asked for. An empty list asks for nothing and is accepted.
func refuseNotOfferedCreateFields(exposedPorts, sharedFilesystems []json.RawMessage) error {
	if len(exposedPorts) > 0 {
		return core.NewBadRequestError(CodeSandboxPortsUnsupported,
			portsNotOffered+": create the sandbox without exposedPorts (--expose-ports)",
			map[string]any{"field": "exposedPorts", "flag": "--expose-ports"})
	}
	if len(sharedFilesystems) > 0 {
		return core.NewBadRequestError(CodeSharedFilesystemsUnsupported,
			sharedFilesystemsNotOffered+": create the sandbox without sharedFilesystems (--shared-filesystem)",
			map[string]any{"field": "sharedFilesystems", "flag": "--shared-filesystem"})
	}
	return nil
}
