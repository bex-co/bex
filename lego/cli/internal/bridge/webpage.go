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
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/render-oss/cli/pkg/cfg"
	"github.com/render-oss/cli/pkg/config"
)

// A BEX_HOST that names a website, such as the dashboard, answers the API's
// requests with pages. The imported CLI decodes a 2xx answer only when it is
// JSON and does not ask whether it was, so on a page it crashed, or reported a
// restart that never happened; of a 404 page it prints all of it
// (w8-routine/650).

// webPageReason says why resp, the answer to asked, is refused as a web page,
// with the setting to change. It is "" for any other answer and for one that
// did not come from the API's address. Neither the page nor a credential in
// the address is quoted.
func webPageReason(asked *url.URL, resp *http.Response) string {
	if !isWebPageAnswer(resp) {
		return ""
	}
	variable := bexHost
	if filledFromBex[renderHost] == "" && !isDefaultHost(cfg.GetHost()) {
		variable = renderHost
	}
	base, advice := cfg.GetHost(), "; set "+variable+" to the API's address, such as "+DefaultHost
	// The stored login brings its own address, which the variable replaces only
	// at the next login.
	if stored, err := config.OAuthConfig(); err == nil && cfg.GetAPIKey() == "" && isUnder(asked, stored.Host) {
		base, advice = stored.Host, advice+", and run `bex login`"
	}
	if !isUnder(asked, base) {
		return ""
	}
	if isDefaultHost(base) {
		advice = "" // the address is right, and something in between answered
	}
	return asked.Host + " answered with a web page, not the bex API" + advice
}

// isWebPageAnswer reports whether resp is a page where the API would have
// answered: the API never sends HTML. A 403 or a 5xx page can come from a proxy
// in front of the API, so it says nothing about the address.
func isWebPageAnswer(resp *http.Response) bool {
	switch {
	case resp.StatusCode/100 == 2, resp.StatusCode == http.StatusNotFound, resp.StatusCode == http.StatusMethodNotAllowed:
		return resp.ContentLength != 0 &&
			strings.HasPrefix(strings.ToLower(resp.Header.Get("Content-Type")), "text/html")
	}
	return false
}

// isUnder reports whether u is a request to the API at base. A file served
// beside the API on the same host is not, and may be a web page.
func isUnder(u *url.URL, base string) bool {
	b, err := url.Parse(base)
	return err == nil && b.Host != "" && b.Host == u.Host &&
		strings.HasPrefix(u.Path, strings.TrimSuffix(b.Path, "/")+"/")
}

// addressCheckTimeout bounds CheckAddress, which runs before a command.
const addressCheckTimeout = 10 * time.Second

// CheckAddress returns an error when a web page answers at the API's address.
// It is for a command that reaches the API outside http.DefaultTransport: the
// log stream, whose WebSocket dialer prints the page it got instead. The
// request carries no credential, and any other failure is left for the command
// to report.
func CheckAddress(ctx context.Context) error {
	transport, installed := http.DefaultTransport.(*controlPlaneTransport)
	api, err := config.DefaultAPIConfig()
	if !installed || err != nil || isDefaultHost(api.Host) {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, addressCheckTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(api.Host, "/")+"/users", nil)
	if err != nil {
		return nil
	}
	req.Header = cfg.AddUserAgent(req.Header)
	resp, err := (&http.Client{Transport: transport}).Do(req)
	if err != nil {
		return nil
	}
	_ = resp.Body.Close()
	if reason := transport.refused.Load(); reason != nil {
		return errors.New(*reason)
	}
	return nil
}
