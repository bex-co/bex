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
	"io"
	"net/http"
	"regexp"
	"strings"

	"github.com/render-oss/cli/pkg/command"
	rstrings "github.com/render-oss/cli/pkg/strings"
)

// nameValue is a "name" field of a JSON answer. A quote inside a string is
// escaped, so no value's text matches.
var nameValue = regexp.MustCompile(`"name":\s*"(?:[^"\\]|\\.)*"`)

// printableNames returns resp with each name in it safe to draw, when req came
// from an interactive view: the imported CLI's tables and forms draw a name as
// it is, and a service's, a Postgres's or a Key Value's is any text its owner
// typed, an escape sequence included (w6/465). Those views address a resource
// by its ID. Text output is made safe as it is written (package branding), and
// JSON and YAML escape the name themselves.
func printableNames(req *http.Request, resp *http.Response) (*http.Response, error) {
	format := command.GetFormatFromContext(req.Context())
	if format == nil || *format != command.Interactive ||
		!strings.HasPrefix(resp.Header.Get("Content-Type"), "application/json") {
		return resp, nil
	}
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		return nil, err
	}
	body = nameValue.ReplaceAllFunc(body, func(field []byte) []byte {
		value := field[bytes.IndexByte(field, ':')+1:]
		var name string
		if json.Unmarshal(value, &name) != nil {
			return field
		}
		shown, err := json.Marshal(rstrings.SanitizeTerminalPlain(rstrings.StripNewlines(name)))
		if err != nil {
			return field
		}
		return append([]byte(`"name":`), shown...)
	})
	resp.Body, resp.ContentLength = io.NopCloser(bytes.NewReader(body)), int64(len(body))
	return resp, nil
}
