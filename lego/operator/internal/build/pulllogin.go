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

package build

import (
	"encoding/json"
	"fmt"

	"github.com/bex-co/bex/lego/types/registrylogin"
)

// A Dockerfile's private bases with a credential that names its registry and
// no host (w27/m1136). An ECR or Google Artifact Registry credential serves
// every account, region and location, and the hosts a Dockerfile names are
// known only once BuildKit has resolved each ARG, stage and COPY --from. So
// the phase gives buildctl Docker's own credential helper, which BuildKit
// asks host by host, and which answers for the registry's hosts alone.

const (
	// credentialHelperDir holds the helper Docker's configuration names.
	credentialHelperDir  = "/tmp/bex-credentials"
	credentialHelperFile = credentialHelperDir + "/docker-credential-bex"
	// pullLoginKey is the build Secret's key for the login the helper gives.
	pullLoginKey = "login.json"
)

// PullLoginData is the docker configuration and login of a build Secret
// (Options.PullSecret) whose Options.PullRegistry is login's. It refuses a
// registry with no hosts of its own to hold the login to.
func PullLoginData(login registrylogin.Login) (map[string][]byte, error) {
	if registrylogin.HostPattern(login.Registry) == "" {
		return nil, fmt.Errorf("a registry login needs a host: registry %q has no host pattern", login.Registry)
	}
	answer, err := json.Marshal(struct{ ServerURL, Username, Secret string }{Username: login.Username, Secret: login.Password})
	if err != nil {
		return nil, err
	}
	return map[string][]byte{"config.json": []byte(`{"credsStore":"bex"}`), pullLoginKey: answer}, nil
}

// credentialHelper is docker-credential-bex: Docker's credential helper
// protocol, answering `get` with the build's login when the host on stdin is
// one of registry's, and otherwise with the protocol's own words for having
// none, on which BuildKit pulls anonymously.
func credentialHelper(registry string) string {
	return `#!/bin/sh
[ "${1:-}" = get ] || exit 1
host=$(tr 'A-Z' 'a-z')
case $host in
'' | *[!a-z0-9.-]*) ;;
*) if printf '%s\n' "$host" | grep -Eq '` + registrylogin.HostPattern(registry) + `'; then
  exec cat ` + dockerConfigMount + "/" + pullLoginKey + `
fi ;;
esac
echo 'credentials not found in native keychain'
exit 1
`
}

// credentialHelperSetup puts registry's helper on the phase's PATH, or nothing
// for "", a build whose docker configuration names its hosts. It is fixed
// platform text: the login stays in the mounted Secret.
func credentialHelperSetup(registry string) string {
	if registry == "" {
		return ""
	}
	return "mkdir -p " + credentialHelperDir + "\ncat > " + credentialHelperFile + " <<'BEX_CREDENTIAL'\n" +
		credentialHelper(registry) + "BEX_CREDENTIAL\nchmod 755 " + credentialHelperFile + "\nexport PATH=\"$PATH:" + credentialHelperDir + "\"\n"
}
