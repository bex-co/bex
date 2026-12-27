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

package sandboxbroker

import (
	"cmp"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/bex-co/bex/lego/backend/internal/sandbox"
)

const secretPlaceholder = "${SECRET}"

// RenderTemplate renders a credential injection template by replacing 1-5
// occurrences of `${SECRET}` with secretValue (or returning secretValue
// verbatim when template is empty). An empty secretValue renders like any
// other, as Render "replaces each occurrence with the secret value": the
// template `Bearer ${SECRET}` becomes `Bearer ` (w6/253). Never includes
// secretValue in errors.
func RenderTemplate(tmpl, secretValue string) (string, error) {
	if tmpl == "" {
		return secretValue, nil
	}
	count := strings.Count(tmpl, secretPlaceholder)
	if count < 1 || count > 5 {
		return "", errors.New("credential template must contain 1 to 5 ${SECRET} placeholders")
	}
	return strings.ReplaceAll(tmpl, secretPlaceholder, secretValue), nil
}

// Inject applies a single matched BrokerCredential to req in place using
// Render's header, basic, cookie, or query injection semantics. Re-validates
// injection settings at injection time as defense in depth (including forbidden
// routing/connection headers). Errors never contain secret bytes.
func Inject(req *http.Request, cred sandbox.BrokerCredential) error {
	if req == nil || req.URL == nil {
		return errors.New("cannot inject credential into nil request")
	}
	// Defense in depth: re-run the canonical Render injection & forbidden-header
	// validator before mutating any outbound request.
	if _, err := sandbox.ValidateCredentialInjection(&cred.Injection, cred.Value); err != nil {
		return errors.New("credential injection configuration failed validation")
	}
	rendered, err := RenderTemplate(cred.Injection.Template, cred.Value)
	if err != nil {
		return err
	}

	switch cred.Injection.Type {
	case sandbox.CredentialInjectionHeader:
		// Replace any caller-supplied value(s) for this header name.
		req.Header.Set(cred.Injection.Name, rendered)
		return nil

	case sandbox.CredentialInjectionBasic:
		encoded := base64.StdEncoding.EncodeToString([]byte(rendered))
		req.Header.Set("Authorization", "Basic "+encoded)
		return nil

	case sandbox.CredentialInjectionCookie:
		injectCookie(req.Header, cred.Injection.Name, rendered)
		return nil

	case sandbox.CredentialInjectionQuery:
		injectQuery(req.URL, cred.Injection.Name, rendered)
		return nil

	default:
		return errors.New("unsupported credential injection type")
	}
}

func injectCookie(header http.Header, name, value string) {
	existing := header.Values("Cookie")
	kept := make([]string, 0, len(existing)+1)
	for _, line := range existing {
		for _, pair := range strings.Split(line, ";") {
			pair = strings.TrimSpace(pair)
			if pair == "" {
				continue
			}
			k, _, ok := strings.Cut(pair, "=")
			if ok && strings.TrimSpace(k) == name {
				continue
			}
			kept = append(kept, pair)
		}
	}
	kept = append(kept, name+"="+value)
	header.Set("Cookie", strings.Join(kept, "; "))
}

// injectQuery sets the credential's own name=value pair in u's raw query and
// leaves every other pair byte for byte as the sandbox sent it, in its order
// and encoding (Render "sets the value of a named URL query parameter"). The
// pair takes the place of the first pair whose decoded name is name, and later
// ones are dropped; with none it is appended. A pair that does not decode (a
// `;` or a bad escape) is kept as it is, never a reason to refuse the request.
func injectQuery(u *url.URL, name, value string) {
	pair := url.QueryEscape(name) + "=" + url.QueryEscape(value)
	if u.RawQuery == "" {
		u.RawQuery = pair
		return
	}
	parts := strings.Split(u.RawQuery, "&")
	kept := make([]string, 0, len(parts)+1)
	placed := false
	for _, part := range parts {
		key, _, _ := strings.Cut(part, "=")
		if decoded, err := url.QueryUnescape(key); err == nil && decoded == name {
			if !placed {
				kept = append(kept, pair)
				placed = true
			}
			continue
		}
		kept = append(kept, part)
	}
	if !placed {
		kept = append(kept, pair)
	}
	u.RawQuery = strings.Join(kept, "&")
}

// minScrubBytes is the length below which scrubResponse leaves a form of a
// secret in place: a shorter one cannot be told apart from a header's own
// text.
const minScrubBytes = 8

// scrubResponse removes cred's secret, in each form Inject sends it upstream,
// from the status text and header values of a response the broker relays to
// the sandbox, so a Location or any other header that repeats the request
// carries none of it. The body is relayed as the upstream sent it (ADR123,
// Accepted residuals).
func scrubResponse(resp *http.Response, cred sandbox.BrokerCredential) {
	forms := []string{cred.Value}
	switch cred.Injection.Type {
	case sandbox.CredentialInjectionBasic:
		if rendered, err := RenderTemplate(cred.Injection.Template, cred.Value); err == nil {
			forms = append(forms, base64.StdEncoding.EncodeToString([]byte(rendered)))
		}
	case sandbox.CredentialInjectionQuery:
		forms = append(forms, url.QueryEscape(cred.Value), url.PathEscape(cred.Value))
	}
	forms = slices.DeleteFunc(forms, func(f string) bool { return len(f) < minScrubBytes })
	if len(forms) == 0 {
		return
	}
	// Longest first, so a form inside another never leaves the rest behind.
	slices.SortFunc(forms, func(a, b string) int { return cmp.Compare(len(b), len(a)) })
	scrub := func(s string) string {
		for _, f := range forms {
			s = strings.ReplaceAll(s, f, "")
		}
		return s
	}
	resp.Status = scrub(resp.Status)
	for _, values := range resp.Header {
		for i, v := range values {
			values[i] = scrub(v)
		}
	}
}
