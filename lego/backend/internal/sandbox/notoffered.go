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
	"fmt"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// Render CLI v2.40.0 (w3/m747) calls two features Render keeps in early
// access, neither in Render's public OpenAPI: a sandbox port at a public URL
// (`sandboxes ports expose|hide|list`, `sandboxes create --expose-ports`),
// which bex does not offer (ADR104 § Out of scope), and shared filesystems
// (`shared-filesystems list`, `sandboxes create --shared-filesystem`, and
// since v2.41.0 `shared-filesystems create --name`, w8/m783). bex serves the
// shared-filesystem list and create (sharedfs.go, w6/m888); a sandbox create
// that mounts one is still refused here until it can mount it. Each refused
// request gets a sentence that names the feature, never the router's bare 404
// or strict decoding's `unknown field "exposedPorts"`, which the CLI prints as
// they come.
const (
	// CodeSandboxPortsUnsupported names sandbox ports at a public URL.
	CodeSandboxPortsUnsupported = "SANDBOX_PORTS_UNSUPPORTED"
	// CodeSharedFilesystemsUnsupported names shared filesystems.
	CodeSharedFilesystemsUnsupported = "SHARED_FILESYSTEMS_UNSUPPORTED"

	// CodeSandboxRunOperationUnsupported names a run operation bex does not
	// serve. connect-sandbox-run is one of Render's operations, so REST drops
	// the code (w8/411) and the sentence alone names the operation.
	CodeSandboxRunOperationUnsupported = "SANDBOX_RUN_OPERATION_UNSUPPORTED"

	portsNotOffered             = "sandbox ports at a public URL are not available on bex yet"
	sharedFilesystemsNotOffered = "shared filesystems are not available on bex yet"
)

// notOfferedRunOperations are the run operations of Render's
// connect-sandbox-run that bex does not serve, each with the feature its
// refusal names (w22/053). `sync` is a buffered response whose shape Render
// does not document. `session` is a WebSocket that also carries the command's
// stdin and signals, documented in Render's OpenAPI since 2026-12-09 and not
// built on bex yet. No first-party Render client sends either: the CLI's and
// both SDKs' exec mint `stream`.
var notOfferedRunOperations = map[string]string{
	ExecutionOperationSync: "buffered sandbox runs",
	"session":              "sandbox run sessions over a WebSocket",
}

// checkRunOperation judges a run connect mint's {operation}: `stream` is
// served, an operation in notOfferedRunOperations is refused by name, and any
// other value is a bad request.
func checkRunOperation(operation string) error {
	if operation == ConnectOperationStream {
		return nil
	}
	if feature, ok := notOfferedRunOperations[operation]; ok {
		return core.NewBadRequestError(CodeSandboxRunOperationUnsupported,
			fmt.Sprintf("%s (operation %q) are not available on bex yet: use the %q operation", feature, operation, ConnectOperationStream),
			map[string]any{"operation": operation})
	}
	return fmt.Errorf("%w: unsupported run operation %q (only %q is supported)", core.ErrBadRequest, operation, ConnectOperationStream)
}

// NotOfferedRoutes are the routes of sandbox ports, as the pinned client's
// generated requests name them. Each answers a 404 with the sentence
// above (ADR018 § Render operation omissions). The composition root mounts
// them apart from the Service: they answer the same for every id and whether
// or not a sandbox runtime is configured, they read no workspace data, and so
// they cannot tell a caller whether a sandbox exists.
var NotOfferedRoutes = map[string]core.NotOffered{
	"GET /v1/sandboxes/{id}/ports":           {Code: CodeSandboxPortsUnsupported, Message: portsNotOffered},
	"GET /v1/sandboxes/{id}/ports/{port}":    {Code: CodeSandboxPortsUnsupported, Message: portsNotOffered},
	"PUT /v1/sandboxes/{id}/ports/{port}":    {Code: CodeSandboxPortsUnsupported, Message: portsNotOffered},
	"DELETE /v1/sandboxes/{id}/ports/{port}": {Code: CodeSandboxPortsUnsupported, Message: portsNotOffered},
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
