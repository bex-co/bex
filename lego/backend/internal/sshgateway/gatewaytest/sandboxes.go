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

package gatewaytest

import (
	"context"
	"sync"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
)

// Sandboxes plays bex-api's two sandbox SSH verbs (w8-routine/m991,
// agentsession.SandboxSSHHandler) for the gateway's sshgateway.SandboxResolver:
// each sandbox id answers what Set gave it (a running one by default once
// Running names it), and every question and touch is recorded. Safe to change
// while server goroutines run.
type Sandboxes struct {
	mu      sync.Mutex
	answers map[string][]agentsession.SandboxSSHResponse
	err     error
	asked   []agentsession.SandboxSSHRequest
	holds   []agentsession.SandboxSSHHoldRequest
	held    chan agentsession.SandboxSSHHoldRequest
}

// Running answers id as a running sandbox of workspace ws, OpenSandbox id
// substrate.
func (s *Sandboxes) Running(id, ws, substrate string) {
	s.Set(id, agentsession.SandboxSSHResponse{SandboxID: id, WorkspaceID: ws, Namespace: ws + "-sandbox", PodName: substrate + "-0"})
}

// Set queues id's answers: each question takes the next, and the last one
// keeps answering.
func (s *Sandboxes) Set(id string, answers ...agentsession.SandboxSSHResponse) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.answers == nil {
		s.answers = map[string][]agentsession.SandboxSSHResponse{}
	}
	s.answers[id] = answers
}

// Fail makes every question go unanswered (nil restores the answers).
func (s *Sandboxes) Fail(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.err = err
}

// Held delivers each touch as it arrives, besides recording it.
func (s *Sandboxes) Held() <-chan agentsession.SandboxSSHHoldRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.held == nil {
		s.held = make(chan agentsession.SandboxSSHHoldRequest, 64)
	}
	return s.held
}

func (s *Sandboxes) Resolve(_ context.Context, req agentsession.SandboxSSHRequest) (agentsession.SandboxSSHResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asked = append(s.asked, req)
	if s.err != nil {
		return agentsession.SandboxSSHResponse{}, s.err
	}
	queue := s.answers[req.SandboxID]
	if len(queue) == 0 {
		return agentsession.SandboxSSHResponse{SandboxID: req.SandboxID, Refusal: agentsession.SandboxSSHNotFound}, nil
	}
	answer := queue[0]
	if len(queue) > 1 {
		s.answers[req.SandboxID] = queue[1:]
	}
	return answer, nil
}

func (s *Sandboxes) Hold(_ context.Context, req agentsession.SandboxSSHHoldRequest) (agentsession.SandboxSSHHoldResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.holds = append(s.holds, req)
	if s.held != nil {
		select {
		case s.held <- req:
		default:
		}
	}
	if s.err != nil {
		return agentsession.SandboxSSHHoldResponse{}, s.err
	}
	return agentsession.SandboxSSHHoldResponse{SandboxID: req.SandboxID, Held: true}, nil
}

// Asked is every question so far, in order.
func (s *Sandboxes) Asked() []agentsession.SandboxSSHRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]agentsession.SandboxSSHRequest(nil), s.asked...)
}

// Holds is every touch so far, in order.
func (s *Sandboxes) Holds() []agentsession.SandboxSSHHoldRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]agentsession.SandboxSSHHoldRequest(nil), s.holds...)
}
