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

package oidccsi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/bex-co/bex/lego/operator/internal/httpclient"
	"github.com/bex-co/bex/lego/types/v1alpha1"
)

// errorExcerptBytes is how much of a refusal's body a message quotes.
const errorExcerptBytes = 200

// answer is bex-api's reply for one pod: its files, or none when bex-api
// withheld new tokens (204).
type answer struct {
	files    map[string][]byte
	withheld bool
}

func (a answer) kind() string {
	if a.withheld {
		return answerWithheld
	}
	return answerTokens
}

// fetch asks bex-api for the pod's files, proving the pod with its own
// ServiceAccount token. bex-api signs from the pod's spec, so the request
// carries nothing else.
func (d *Driver) fetch(ctx context.Context, token string) (answer, error) {
	url := strings.TrimRight(d.cfg.APIURL, "/") + v1alpha1.ManagedOIDCPodTokensPath
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, http.NoBody)
	if err != nil {
		return answer{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := d.client.Do(req)
	if err != nil {
		return answer{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, readErr := httpclient.ReadAll(resp.Body)

	switch resp.StatusCode {
	case http.StatusNoContent:
		return answer{withheld: true}, nil
	case http.StatusOK:
		// Neither error quotes a 200 body: it holds tokens.
		if readErr != nil {
			return answer{}, fmt.Errorf("bex-api answered 200 with an unreadable body: %w", readErr)
		}
		var out v1alpha1.ManagedOIDCPodTokens
		if err := json.Unmarshal(body, &out); err != nil || out.Files == nil {
			return answer{}, errors.New("bex-api answered 200 with a body that is not the pod's files")
		}
		for name := range out.Files {
			if !plainFileName(name) {
				return answer{}, fmt.Errorf("bex-api answered a file name %q that is not a plain base name", name)
			}
		}
		return answer{files: out.Files}, nil
	}
	excerpt := string(body[:min(len(body), errorExcerptBytes)])
	return answer{}, fmt.Errorf("bex-api answered %s: %s", resp.Status, strings.TrimSpace(strings.ToValidUTF8(excerpt, "")))
}
