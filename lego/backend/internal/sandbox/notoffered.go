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
	"fmt"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// Render CLI v2.40.0 (w3/m747) called two features Render then kept in early
// access: sandbox ports at a public URL, served since w22/m939
// (exposed_ports.go), and shared filesystems, served since w6/m888
// (sharedfs.go, sharedfs_mount.go). What stays refused here by name are the
// run operations of connect-sandbox-run that bex does not serve (w22/053).
const (
	// CodeSandboxRunOperationUnsupported names a run operation bex does not
	// serve. connect-sandbox-run is one of Render's operations, so REST drops
	// the code (w8/411) and the sentence alone names the operation.
	CodeSandboxRunOperationUnsupported = "SANDBOX_RUN_OPERATION_UNSUPPORTED"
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
