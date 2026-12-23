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

package registrytest

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/google/go-containerregistry/pkg/registry"
)

// An ECR registry's host, and the two tokens it tells apart from any other.
const (
	ECRHost         = "123456789012.dkr.ecr.us-east-1.amazonaws.com"
	ECRToken        = "fixture-ecr-token"
	ECRExpiredToken = "fixture-ecr-expired-token"
)

// NewECR starts a registry that signs clients in as AWS ECR does, under host.
// ECR has no token endpoint: it takes Basic auth on the registry API, answers
// any login name but "AWS" with 401, a token it cannot read with 400 and an
// expired one with 403 (ECR's own answers and wording, probed with dummy
// tokens on 2026-12-23). A repository under "denied/" is one the token's
// identity has no permission on, in IAM's usual wording; seeing ECR send it
// takes a real token, so that one is not probed.
func NewECR(t testing.TB, host string) *Registry {
	t.Helper()
	reg := registry.New()
	return start(t, host, reg, func(w http.ResponseWriter, req *http.Request) {
		denied := func(status int, message string) {
			http.Error(w, fmt.Sprintf(`{"errors":[{"code":"DENIED","message":%q}]}`, message), status)
		}
		name, token, _ := req.BasicAuth()
		switch {
		case name != "AWS":
			w.Header().Set("WWW-Authenticate", fmt.Sprintf(`Basic realm="https://%s/",service="ecr.amazonaws.com"`, host))
			http.Error(w, "Not Authorized", http.StatusUnauthorized)
		case token == ECRExpiredToken:
			denied(http.StatusForbidden, "Your authorization token has expired. Reauthenticate and try again.")
		case token != ECRToken:
			denied(http.StatusBadRequest, "Your Authorization Token is invalid.")
		case strings.HasPrefix(req.URL.Path, "/v2/denied/"):
			denied(http.StatusForbidden, "User: arn:aws:iam::123456789012:user/ci is not authorized to perform: ecr:BatchGetImage on resource: arn:aws:ecr:us-east-1:123456789012:repository/denied/app because no identity-based policy allows the ecr:BatchGetImage action")
		default:
			reg.ServeHTTP(w, req)
		}
	})
}
