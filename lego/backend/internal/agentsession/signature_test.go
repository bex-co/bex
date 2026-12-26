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
	"bytes"
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"
)

// signedVerb is one verb of the gateway→bex-api hop. handler and call, the
// gateway's request to it, are set for the verbs whose body names no kind; the
// kind-tagged ones have their own tests.
type signedVerb struct {
	kind    string
	handler func(secret []byte, nonce NonceClaimer) http.Handler
	call    func(url string, secret []byte)
}

// signedVerbs is every signed verb of this package, by the name of its path
// constant.
var signedVerbs = map[string]signedVerb{
	"InternalMintPath": {gitCredentialKind, func(s []byte, n NonceClaimer) http.Handler {
		return &Handler{Secret: s, Nonce: n, Minter: &Minter{}}
	}, func(url string, s []byte) {
		_, _ = (&Client{URL: url, Secret: s}).Mint(context.Background(), MintRequest{})
	}},
	"InternalGitHubReadMintPath": {gitHubReadCredentialKind, func(s []byte, n NonceClaimer) http.Handler {
		return &GitHubReadHandler{Secret: s, Nonce: n, Minter: &Minter{}}
	}, func(url string, s []byte) {
		_, _ = (&Client{URL: url, Secret: s}).MintGitHubRead(context.Background(), MintRequest{})
	}},
	"InternalGitHubWriteMintPath": {gitHubWriteCredentialKind, func(s []byte, n NonceClaimer) http.Handler {
		return &GitHubWriteHandler{Secret: s, Nonce: n, Minter: &Minter{}}
	}, func(url string, s []byte) {
		_, _ = (&Client{URL: url, Secret: s}).MintGitHubWrite(context.Background(), MintRequest{})
	}},
	"InternalPullRequestPath": {pullRequestKind, func(s []byte, n NonceClaimer) http.Handler {
		return &PullRequestHandler{Secret: s, Nonce: n, PullRequests: &PullRequester{}}
	}, func(url string, s []byte) {
		_, _ = (&PullRequestClient{URL: url, Secret: s}).Sync(context.Background(), PullRequestRequest{})
	}},
	"InternalModelMintPath": {modelCredentialKind, func(s []byte, n NonceClaimer) http.Handler {
		return &ModelHandler{Secret: s, Nonce: n, Minter: &ModelMinter{}}
	}, func(url string, s []byte) {
		_, _ = (&ModelClient{URL: url, Secret: s}).Mint(context.Background(), ModelMintRequest{})
	}},
	"InternalModelAuthFailurePath": {modelAuthFailureKind, func(s []byte, n NonceClaimer) http.Handler {
		return &ModelAuthFailureHandler{Secret: s, Nonce: n, Failer: &ModelAuthFailer{}}
	}, func(url string, s []byte) {
		_ = (&ModelClient{URL: url, Secret: s}).ReportAuthFailure(context.Background(), ModelMintRequest{})
	}},
	"InternalModelUpstreamFailurePath": {modelUpstreamFailureKind, func(s []byte, n NonceClaimer) http.Handler {
		return &ModelUpstreamFailureHandler{Secret: s, Nonce: n, Recorder: &ModelUpstreamFailureRecorder{}}
	}, func(url string, s []byte) {
		_ = (&ModelClient{URL: url, Secret: s}).ReportUpstreamFailure(context.Background(), ModelMintRequest{}, http.StatusBadGateway)
	}},
	"InternalModelUsagePath": {modelUsageKind, func(s []byte, n NonceClaimer) http.Handler {
		return &ModelUsageHandler{Secret: s, Nonce: n, Recorder: &ModelUsageRecorder{}}
	}, func(url string, s []byte) {
		_ = (&ModelClient{URL: url, Secret: s}).ReportUsage(context.Background(), ModelUsageReport{})
	}},
	"InternalEgressGrantPath": {egressGrantKind, func(s []byte, n NonceClaimer) http.Handler {
		return &EgressGrantHandler{Secret: s, Nonce: n, Granter: &EgressGranter{}}
	}, func(url string, s []byte) {
		_, _ = (&EgressGrantClient{URL: url, Secret: s}).Grant(context.Background(), ModelMintRequest{})
	}},
	"InternalEmailVerificationPath": {emailVerificationKind, func(s []byte, n NonceClaimer) http.Handler {
		return &EmailVerificationHandler{Secret: s, Nonce: n, Resolve: func(context.Context, string) (bool, bool, error) { return false, false, nil }}
	}, func(url string, s []byte) {
		_ = (&EmailVerificationClient{URL: url, Secret: s}).Check(context.Background(), "subject")
	}},
	"InternalTwoFactorPath": {twoFactorKind, func(s []byte, n NonceClaimer) http.Handler {
		return &TwoFactorHandler{Secret: s, Nonce: n, Policy: &fakeTwoFactorPolicy{}}
	}, func(url string, s []byte) {
		_, _, _ = (&TwoFactorClient{URL: url, Secret: s}).Ask(context.Background(), "tea-a", "subject", "", "")
	}},
	"InternalKeyGrantPath": {keyGrantKind, func(s []byte, n NonceClaimer) http.Handler {
		return &KeyGrantHandler{Secret: s, Nonce: n, Grants: &fakeKeyGrants{}}
	}, func(url string, s []byte) {
		_, _, _ = (&KeyGrantClient{URL: url, Secret: s}).Ask(context.Background(), "subject", "action")
	}},
	"InternalSessionSandboxPath": {sessionSandboxKind, func(s []byte, n NonceClaimer) http.Handler {
		return &SessionSandboxHandler{Secret: s, Nonce: n, Closing: func(context.Context, string, string) (bool, error) { return false, nil }}
	}, func(url string, s []byte) {
		_, _ = (&SessionSandboxClient{URL: url, Secret: s}).Closing(context.Background(), "ags-x", "sandbox")
	}},
	"InternalPullRequestCommentPath": {kind: PullRequestCommentKind},
	"InternalPullRequestReviewPath":  {kind: PullRequestReviewKind},
	"InternalPullRequestReadyPath":   {kind: PullRequestReadyKind},
	"InternalPullRequestMergePath":   {kind: PullRequestMergeKind},
	"InternalShareFilePath":          {kind: ShareFileKind},
	"InternalResultPath":             {kind: ResultKind},
	"InternalSpawnPath":              {kind: SpawnKind},
	"InternalSessionWakePath":        {kind: SessionWakeKind},
	// w8-routine/m991: one handler serves both sandbox SSH verbs, each in
	// its own kind (sandbox_ssh_test.go reads them).
	"InternalSandboxSSHPath":     {kind: SandboxSSHKind},
	"InternalSandboxSSHHoldPath": {kind: SandboxSSHHoldKind},
}

// claimProbe records whether a request got as far as its nonce claim, which
// only a verified signature does, and refuses it there, so no verb runs.
type claimProbe struct{ asked bool }

func (p *claimProbe) ClaimShellNonce(context.Context, string, time.Time) (bool, error) {
	p.asked = true
	return false, nil
}

// Every signed verb has a kind, and no two share one. A new verb's path
// constant fails here until signedVerbs names its kind.
func TestEverySignedVerbHasItsOwnKind(t *testing.T) {
	pkgs, err := parser.ParseDir(token.NewFileSet(), ".", func(f fs.FileInfo) bool { return !strings.HasSuffix(f.Name(), "_test.go") }, 0)
	if err != nil {
		t.Fatal(err)
	}
	pathName := regexp.MustCompile(`^Internal\w*Path$`)
	declared := map[string]bool{}
	for _, file := range pkgs["agentsession"].Files {
		ast.Inspect(file, func(n ast.Node) bool {
			if spec, ok := n.(*ast.ValueSpec); ok {
				for _, name := range spec.Names {
					if pathName.MatchString(name.Name) {
						declared[name.Name] = true
					}
				}
			}
			return true
		})
	}
	for path := range declared {
		if _, ok := signedVerbs[path]; !ok {
			t.Errorf("%s has no kind in signedVerbs", path)
		}
	}
	owner := map[string]string{}
	for path, verb := range signedVerbs {
		if !declared[path] {
			t.Errorf("signedVerbs names %s, which is not declared", path)
		}
		if verb.kind == "" {
			t.Errorf("%s has an empty kind", path)
		}
		if other, taken := owner[verb.kind]; taken {
			t.Errorf("%s and %s share the kind %q", path, other, verb.kind)
		}
		owner[verb.kind] = path
	}
}

// A verb whose body names no kind verifies a signature made for its own kind,
// and neither one over the bare body nor one made for another verb.
func TestVerbVerifiesOnlyItsOwnKind(t *testing.T) {
	secret := []byte("exec-secret")
	body := []byte(`{"nonce":"n"}`)
	for path, verb := range signedVerbs {
		if verb.handler == nil {
			continue
		}
		t.Run(path, func(t *testing.T) {
			verified := func(signed []byte) bool {
				probe := &claimProbe{}
				req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
				signHeaders(req.Header, secret, signed, time.Now())
				rec := httptest.NewRecorder()
				verb.handler(secret, probe).ServeHTTP(rec, req)
				if rec.Code != http.StatusUnauthorized {
					t.Fatalf("code = %d, want 401: a bad signature and an unclaimed nonce both answer it", rec.Code)
				}
				return probe.asked
			}
			if verified(body) {
				t.Error("verified a signature over the bare body")
			}
			for otherPath, other := range signedVerbs {
				if got, want := verified(kindMACInput(other.kind, body)), otherPath == path; got != want {
					t.Errorf("signature made for %s: verified = %v, want %v", otherPath, got, want)
				}
			}
		})
	}
}

// The gateway signs each verb's request for that verb alone: the signature
// covers the body in the verb's kind, and neither the bare body nor the body in
// another verb's kind.
func TestGatewaySignsEachVerbInItsOwnKind(t *testing.T) {
	secret := []byte("exec-secret")
	for path, verb := range signedVerbs {
		if verb.handler == nil {
			continue
		}
		t.Run(path, func(t *testing.T) {
			var body []byte
			var header http.Header
			api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, _ = io.ReadAll(r.Body)
				header = r.Header.Clone()
				w.WriteHeader(http.StatusInternalServerError)
			}))
			defer api.Close()
			verb.call(api.URL, secret)
			if len(body) == 0 {
				t.Fatal("the client sent no request")
			}
			signed := func(over []byte) bool {
				return Verify(secret, over, header.Get(TimestampHeader), header.Get(SignatureHeader), time.Now(), mintClockSkew) == nil
			}
			if signed(body) {
				t.Error("signed the bare body")
			}
			for otherPath, other := range signedVerbs {
				if got, want := signed(kindMACInput(other.kind, body)), otherPath == path; got != want {
					t.Errorf("signature covers the body for %s = %v, want %v", otherPath, got, want)
				}
			}
		})
	}
}
