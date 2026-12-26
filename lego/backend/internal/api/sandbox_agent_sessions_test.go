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

package api

import (
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/agentsessions"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
)

// The sandbox API checks what a sandbox's session is before a person may use
// it, and with no session store it checks nothing.
func TestTheSandboxAPIReadsAgentSessions(t *testing.T) {
	svc := sandboxService(&core.Base{}, Deps{
		SandboxClient:     sandbox.NewClient("http://127.0.0.1:1"),
		AgentSessionStore: struct{ agentsessions.Store }{},
	}, nil, nil)
	if svc.AgentSessions == nil {
		t.Fatal("the sandbox service has no agent session store")
	}
}
