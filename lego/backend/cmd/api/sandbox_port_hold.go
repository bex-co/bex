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

package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/sandbox"
)

// sandboxPortHoldCommand is the operators' kill switch for public sandbox URLs
// (w22/m938, docs/runbooks/sandbox-port-abuse.md), run inside the bex-api pod:
//
//	kubectl -n bex-system exec deploy/bex-api -- /api sandbox-port-hold hold --sandbox sbx-… --reason "phishing page reported 2026-12-10"
//	kubectl -n bex-system exec deploy/bex-api -- /api sandbox-port-hold hold --workspace tea-… --reason "…"
//	kubectl -n bex-system exec deploy/bex-api -- /api sandbox-port-hold release --sandbox sbx-…
//	kubectl -n bex-system exec deploy/bex-api -- /api sandbox-port-hold list --workspace tea-…
//
// A thin client of the running server's :8091 verb, like platform-rebuild, so
// the control-plane token never leaves the pod. It prints the workspace's
// holds after the call.
const sandboxPortHoldCommand = "sandbox-port-hold"

const sandboxPortHoldUsage = "usage: " + sandboxPortHoldCommand + " hold (--sandbox <sbx-id> | --workspace <tea-id>) --reason <sentence>\n" +
	"       " + sandboxPortHoldCommand + " release (--sandbox <sbx-id> | --workspace <tea-id>)\n" +
	"       " + sandboxPortHoldCommand + " list (--sandbox <sbx-id> | --workspace <tea-id>)\n" +
	"--sandbox holds one sandbox's public URLs; --workspace alone holds every sandbox of the workspace, later ones included."

func parseSandboxPortHoldArgs(args []string) (sandbox.PortHoldRequest, error) {
	usage := errors.New(sandboxPortHoldUsage)
	if len(args) == 0 {
		return sandbox.PortHoldRequest{}, usage
	}
	action := args[0]
	if action != sandbox.PortHoldActionHold && action != sandbox.PortHoldActionRelease && action != sandbox.PortHoldActionList {
		return sandbox.PortHoldRequest{}, usage
	}
	fs := flag.NewFlagSet(sandboxPortHoldCommand, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	sbx := fs.String("sandbox", "", "the sandbox whose public URLs to hold")
	ws := fs.String("workspace", "", "the workspace whose every sandbox's public URLs to hold")
	reason := fs.String("reason", "", "why, for the next operator (hold only)")
	if err := fs.Parse(args[1:]); err != nil || fs.NArg() > 0 || (*sbx == "" && *ws == "") ||
		(action == sandbox.PortHoldActionHold) != (*reason != "") {
		return sandbox.PortHoldRequest{}, usage
	}
	return sandbox.PortHoldRequest{Action: action, Workspace: *ws, Sandbox: *sbx, Reason: *reason}, nil
}

// runSandboxPortHold posts the request to the local :8091 verb, prints the
// JSON answer, and returns the exit code: 0 done, 1 refused or failed, 2 a
// usage error.
func runSandboxPortHold(ctx context.Context, cfg *Config, args []string, out, errOut io.Writer) int {
	req, err := parseSandboxPortHoldArgs(args)
	if err != nil {
		_, _ = io.WriteString(errOut, err.Error()+"\n")
		return 2
	}
	_, code := postControlPlaneVerb(ctx, cfg, sandboxPortHoldCommand, sandbox.PortHoldPath, req, time.Minute, out, errOut)
	return code
}
