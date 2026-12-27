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

package bridge

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/render-oss/cli/pkg/client/oauth"
)

// The imported CLI hands connection values from the API to a program on the
// user's machine: `psql`, `pgcli` and `ssh` get an address as an argument, and
// `kv-cli` runs a whole command split at its spaces (pkg/tui/views psql.go,
// ssh.go, rediscli.go). A login opens a page with the desktop's opener
// (login.go). The checks here hold each value to the one shape bex
// and Render serve, before the command reads it. An absent or empty value
// passes: the command reports that itself. Every form bex-api builds is in
// testdata/connection-values-contract.json, which its own tests read too.

// sshName is a user or a host in an SSH address: an id, a DNS name or an IPv4
// address.
var sshName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// CheckSSHAddress refuses an sshAddress from server that is not user@host.
func CheckSSHAddress(server, address string) error {
	user, host, ok := strings.Cut(address, "@")
	if !ok || !sshName.MatchString(user) || !sshName.MatchString(host) {
		return refusedValue(server, "an sshAddress", "user@host")
	}
	return nil
}

// refusedValue names the field and never quotes its value, which can hold a
// password.
func refusedValue(server, field, want string) error {
	return fmt.Errorf("%s sent %s that is not %s, so bex did not use it", server, field, want)
}

// connectionCheck returns the check for the answer to a request for u, or nil
// when that answer holds no connection value. An id in u can itself come from
// the server, so the match is on the parts of u the CLI writes.
func connectionCheck(u *url.URL) func(server string, body []byte) error {
	segments := strings.Split(u.EscapedPath(), "/")
	fromEnd := func(n int) string {
		if n > len(segments) {
			return ""
		}
		return segments[len(segments)-n]
	}
	switch {
	case fromEnd(1) == "device-grant":
		return checkDeviceGrant
	case fromEnd(1) == "connection-info" && fromEnd(3) == "key-value":
		return checkKeyValueInfo
	case fromEnd(1) == "connection-info":
		return checkPostgresInfo
	case fromEnd(1) == "services", fromEnd(2) == "services", fromEnd(1) == "instances",
		strings.HasSuffix(u.String(), "/ephemeral-shell"):
		return checkServices
	}
	return nil
}

// The checks below ignore a decoding error: encoding/json keeps the fields it
// could read, and so do the commands.

// checkDeviceGrant holds the page a login opens, and the one it saves as the
// dashboard, to web pages. It decodes the answer exactly as the login does.
func checkDeviceGrant(server string, body []byte) error {
	var grant oauth.DeviceGrant
	_ = json.NewDecoder(bytes.NewReader(body)).Decode(&grant)
	if grant.VerificationUri != "" && !isWebPage(grant.VerificationUri) {
		return refusedValue(server, "a verification_uri", "an http:// or https:// page")
	}
	if grant.VerificationUriComplete != "" && !isWebPage(grant.VerificationUriComplete) {
		return refusedValue(server, "a verification_uri_complete", "an http:// or https:// page")
	}
	return nil
}

// isWebPage allows plain http and any host: a self-hosted dashboard can be on
// a private name or address without a certificate.
func isWebPage(value string) bool {
	u, err := url.Parse(value)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" && u.User == nil
}

func checkPostgresInfo(server string, body []byte) error {
	var info struct {
		URL string `json:"externalConnectionString"`
	}
	_ = json.Unmarshal(body, &info)
	if info.URL != "" && !isPostgresURL(info.URL) {
		return refusedValue(server, "an externalConnectionString", "a postgresql:// URL with only the parameters bex knows")
	}
	return nil
}

func checkKeyValueInfo(server string, body []byte) error {
	var info struct {
		URL     string `json:"externalConnectionString"`
		Command string `json:"cliCommand"`
	}
	_ = json.Unmarshal(body, &info)
	if info.URL != "" && !isRedisURL(info.URL) {
		return refusedValue(server, "an externalConnectionString", "a rediss:// URL")
	}
	if info.Command != "" && !isKeyValueCommand(info.Command) {
		return refusedValue(server, "a cliCommand", "a valkey-cli or redis-cli command with only the flags bex knows")
	}
	return nil
}

// servedService is a service, a list's {"service": …} item, a service
// instance or an ephemeral shell. `bex ssh` builds its address from the
// sshAddress and any of their ids.
type servedService struct {
	ID             string `json:"id"`
	ServiceDetails struct {
		SSHAddress string `json:"sshAddress"`
	} `json:"serviceDetails"`
	Service *servedService `json:"service"`
}

func checkServices(server string, body []byte) error {
	var served []servedService
	if bytes.HasPrefix(bytes.TrimLeft(body, " \t\r\n"), []byte("[")) {
		_ = json.Unmarshal(body, &served)
	} else {
		served = make([]servedService, 1)
		_ = json.Unmarshal(body, &served[0])
	}
	for _, item := range served {
		for s := &item; s != nil; s = s.Service {
			if s.ID != "" && !sshName.MatchString(s.ID) {
				return refusedValue(server, "an id", "a plain resource id")
			}
			if address := s.ServiceDetails.SSHAddress; address != "" {
				if err := CheckSSHAddress(server, address); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// postgresParameters are the libpq parameters a served URL may set. One that
// names something on the user's machine (sslkey, passfile, service, …) is the
// user's to set.
var postgresParameters = []string{
	"application_name", "channel_binding", "connect_timeout", "gssencmode", "options",
	"sslmode", "sslnegotiation", "sslsni", "target_session_attrs",
}

func isPostgresURL(value string) bool {
	if !strings.HasPrefix(value, "postgresql://") && !strings.HasPrefix(value, "postgres://") {
		return false
	}
	if _, err := url.Parse(value); err != nil {
		return false
	}
	// libpq has no fragment, so the query is what follows the "?". It also lets
	// a "?" stand in the user part, so a second one leaves the query uncertain.
	_, query, _ := strings.Cut(value, "?")
	if strings.Contains(query, "?") {
		return false
	}
	parameters, err := url.ParseQuery(query)
	if err != nil {
		return false
	}
	for name := range parameters {
		if !slices.Contains(postgresParameters, name) {
			return false
		}
	}
	return true
}

func isRedisURL(value string) bool {
	u, err := url.Parse(value)
	return err == nil && (u.Scheme == "redis" || u.Scheme == "rediss")
}

// isKeyValueCommand splits command as `kv-cli` does: the words before the
// client are its whole environment, the words after it its arguments.
func isKeyValueCommand(command string) bool {
	client := false
	var args []string
	for _, word := range strings.Split(command, " ") {
		switch {
		case word == "valkey-cli" || word == "redis-cli":
			client = true
		case client:
			args = append(args, word)
		case word != "" && !strings.HasPrefix(word, "REDISCLI_AUTH="):
			return false
		}
	}
	for len(args) > 0 {
		flag := args[0]
		args = args[1:]
		if flag == "--tls" {
			continue
		}
		if !slices.Contains([]string{"-h", "-p", "-u", "--sni", "--user"}, flag) || len(args) == 0 {
			return false
		}
		if flag == "-u" && !isRedisURL(args[0]) {
			return false
		}
		args = args[1:]
	}
	return client
}
