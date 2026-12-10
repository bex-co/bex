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

// Render CLI v2.40.0 (w3/m747) calls shared filesystems, a feature Render
// keeps in alpha and outside its public OpenAPI (`shared-filesystems list`,
// `sandboxes create --shared-filesystem`, and since v2.41.0
// `shared-filesystems create --name`, w8/m783). bex serves the
// shared-filesystem list and create (sharedfs.go, w6/m888); a sandbox create
// that mounts one is still refused here until it can mount it, with a
// sentence that names the feature, never strict decoding's `unknown field`,
// which the CLI prints as it comes. Sandbox ports at a public URL, refused
// here from w3/m747, are served since w22/m939 (exposed_ports.go).
const (
	// CodeSharedFilesystemsUnsupported names shared filesystems.
	CodeSharedFilesystemsUnsupported = "SHARED_FILESYSTEMS_UNSUPPORTED"

	// CodeSandboxRunOperationUnsupported names a run operation bex does not
	// serve. connect-sandbox-run is one of Render's operations, so REST drops
	// the code (w8/411) and the sentence alone names the operation.
	CodeSandboxRunOperationUnsupported = "SANDBOX_RUN_OPERATION_UNSUPPORTED"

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

// refuseNotOfferedCreateFields refuses a create that mounts a shared
// filesystem: `--shared-filesystem` sends sharedFilesystems. A declared field
// bex cannot honor is refused, never dropped, so no sandbox starts without the
// mount its caller asked for. An empty list asks for nothing and is accepted.
func refuseNotOfferedCreateFields(sharedFilesystems []json.RawMessage) error {
	if len(sharedFilesystems) > 0 {
		return core.NewBadRequestError(CodeSharedFilesystemsUnsupported,
			sharedFilesystemsNotOffered+": create the sandbox without sharedFilesystems (--shared-filesystem)",
			map[string]any{"field": "sharedFilesystems", "flag": "--shared-filesystem"})
	}
	return nil
}
