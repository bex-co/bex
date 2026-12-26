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

// Package sandboxfiles defines the path-bound file-transfer ticket and limits
// shared by bex-api and the isolated gateway. File tickets cannot authorize exec.
package sandboxfiles

import (
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/hmacticket"
)

const (
	TicketHeader                 = "X-Bex-Sandbox-File-Ticket"
	GatewayPath                  = "/sandbox-files"
	OperationUpload              = "upload"
	OperationDownload            = "download"
	MaxTransferBytes       int64 = 256 << 20
	MaxPathBytes                 = 4096
	MaxPathDepth                 = 64
	DefaultTransferTimeout       = 5 * time.Minute
)

type Claims struct {
	Subject        string `json:"sub"`
	Workspace      string `json:"ws"`
	SandboxID      string `json:"sbx"`
	Namespace      string `json:"ns"`
	AgentSessionID string `json:"ags,omitempty"`
	Operation      string `json:"op"`
	Path           string `json:"path"`
	// KeyAction is sandboxexec.Claims.KeyAction for a file transfer: the
	// action a bex API key's file token was minted under, "" otherwise
	// (w9/125).
	KeyAction string `json:"ka,omitempty"`
	IssuedAt  int64  `json:"iat"`
	ExpiresAt int64  `json:"exp"`
	Nonce     string `json:"jti"`
}

var codec = hmacticket.New("sandbox file ticket")

var (
	ErrMalformed = codec.Malformed()
	ErrSignature = codec.Signature()
	ErrExpired   = codec.Expired()
)

func Mint(secret []byte, claims Claims) (string, error) {
	if err := hmacticket.EnsureNonce(&claims.Nonce); err != nil {
		return "", err
	}
	return codec.Sign(secret, claims)
}

func Verify(secret []byte, token string, now time.Time) (Claims, error) {
	var c Claims
	if err := codec.Open(secret, token, &c); err != nil {
		return Claims{}, err
	}
	if c.Subject == "" || c.Workspace == "" || c.SandboxID == "" || c.Namespace != c.Workspace+"-sandbox" ||
		strings.ContainsAny(c.SandboxID, "/\\") || c.Nonce == "" || c.ExpiresAt == 0 ||
		(c.Operation != OperationUpload && c.Operation != OperationDownload) || ValidatePath(c.Path) != nil {
		return Claims{}, ErrMalformed
	}
	if err := codec.CheckBounds(now, c.IssuedAt, c.ExpiresAt); err != nil {
		return Claims{}, err
	}
	return c, nil
}

func (c Claims) NonceExpiry() time.Time { return hmacticket.NonceExpiry(c.ExpiresAt) }

// AgentAttachmentsPath is where dispatch extracts an agent session's attached
// files (ADR095 D4); the sandbox image links /attachments to it.
// AgentSkillsPath is where it extracts the workspace's skills (ADR099 D5);
// the image links /bex/skills to it. They are the only destinations a
// platform-initiated file ticket may name.
const (
	AgentAttachmentsPath = "/var/lib/bex-agent/attachments"
	AgentSkillsPath      = "/var/lib/bex-agent/skills"
)

// PlatformUploadAllowed reports whether a ticket minted for platformSubject (a
// subject no user can hold) is one of the transfers the platform makes: an
// upload into an agent session's attachments or skills directory.
func (c Claims) PlatformUploadAllowed(platformSubject string) bool {
	return c.Subject != platformSubject ||
		(c.Operation == OperationUpload && c.AgentSessionID != "" && (c.Path == AgentAttachmentsPath || c.Path == AgentSkillsPath))
}

// ReplacesDestination reports whether the transfer replaces the directory at
// its path. Only the platform's own upload does: a sandbox that starts from a
// kept disk (ADR047 D12) holds the copy of an earlier turn, and each turn gets
// its own. Any other upload is refused a directory that exists.
func (c Claims) ReplacesDestination(platformSubject string) bool {
	return c.Subject == platformSubject && c.PlatformUploadAllowed(platformSubject)
}

// LimitKey is the concurrency-limiter key: the user for a user's transfer,
// the session for a platform one, so platform copies for different sessions
// never queue behind each other.
func (c Claims) LimitKey(platformSubject string) string {
	if c.Subject == platformSubject {
		return c.Subject + "/" + c.AgentSessionID
	}
	return c.Subject
}
func (c Claims) PodName() string { return c.SandboxID + "-0" }

// pathDepth counts a path's levels below / or below the starting directory.
func pathDepth(value string) int {
	if path.IsAbs(value) {
		return strings.Count(value, "/")
	}
	return strings.Count(value, "/") + 1
}

// ValidatePath requires one exact clean sandbox path: absolute, or relative
// to the sandbox's starting directory, where its commands start, as Render
// resolves it (render.com/docs/sandboxes-files § Sandbox paths, read
// 2026-12-03; internal/sandboxdir). Rejecting instead of silently cleaning
// preserves the byte binding of the public connect token, and a relative path
// may not climb out of that directory. "." is the directory itself.
//
// A name may hold any byte a Linux name can, a backslash or a control
// character included, as Render's SDK sends it (w8-routine/452): on Linux
// neither separates nor climbs. A NUL cannot be in a Linux path, and the
// sandbox's argv would end the path at it, so it stays refused.
func ValidatePath(value string) error {
	if value == "" || value == "/" || value == ".." || strings.HasPrefix(value, "../") ||
		len(value) > MaxPathBytes || path.Clean(value) != value ||
		strings.ContainsRune(value, 0) || pathDepth(value) > MaxPathDepth {
		return fmt.Errorf("sandbox path must be a clean non-root path (absolute, or relative to the sandbox's starting directory without '..'), at most %d bytes and %d levels, without a NUL byte", MaxPathBytes, MaxPathDepth)
	}
	return nil
}
