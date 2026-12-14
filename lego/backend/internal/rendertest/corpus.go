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

package rendertest

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// CorpusEnv names a directory Wrap writes the responses it checks to, as
// JSON lines, for scripts/render-sdk-compat/models_check.py (w22/m987).
// Whether Render's Python SDK can parse a response is a separate question
// from the schema check: the Allowlist excuses divergences, some of which
// crash the SDK's generated models and some of which it reads. So a checked
// response is written whether or not the Allowlist excuses it, except the
// answer to a bex extension (Divergence.Extension), which no Render client
// asks for. A field missing only because the server under test lacks the
// Source that fills it is written as production would send it, with a
// placeholder of its type. Each test binary writes its own
// corpus-<pid>.jsonl, once per distinct response; unset, nothing is
// written.
const CorpusEnv = "BEX_RENDERTEST_CORPUS"

// corpusRecord is one line of the corpus: a Render operation's answer, its
// body decoded from gzip when it was sent so, and the test that first got
// it, so a failure leads to its fixture.
type corpusRecord struct {
	OperationID string `json:"operationId"`
	Status      int    `json:"status"`
	Body        string `json:"body"`
	Test        string `json:"test"`
}

var corpus struct {
	sync.Mutex
	dir  string
	file *os.File
	seen map[[sha256.Size]byte]bool
}

// writeCorpus appends one response to the corpus when CorpusEnv is set, with
// the fields violations show missing that an unconfigured source would fill
// filled in. It fails t when it cannot: a corpus with holes would pass the
// SDK check for responses it never saw.
func writeCorpus(t testing.TB, operationID string, status int, header http.Header, body []byte, violations []string, unconfigured []Source) {
	dir := os.Getenv(CorpusEnv)
	if dir == "" {
		return
	}
	if strings.EqualFold(header.Get("Content-Encoding"), "gzip") {
		decoded, err := gunzip(body)
		if err != nil {
			return // Validate reports a body that does not decode
		}
		body = decoded
	}
	body, err := fillUnconfigured(body, violations, unconfigured)
	if err != nil {
		t.Errorf("rendertest corpus: %v", err)
		return
	}
	line, err := json.Marshal(corpusRecord{OperationID: operationID, Status: status, Body: string(body), Test: t.Name()})
	if err != nil {
		t.Errorf("rendertest corpus: %v", err)
		return
	}
	sum := sha256.Sum256(fmt.Appendf(nil, "%s\x00%d\x00%s", operationID, status, body))
	corpus.Lock()
	defer corpus.Unlock()
	if corpus.dir != dir {
		if corpus.file != nil {
			_ = corpus.file.Close()
		}
		corpus.dir, corpus.file, corpus.seen = dir, nil, map[[sha256.Size]byte]bool{}
	}
	if corpus.seen[sum] {
		return
	}
	if corpus.file == nil {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Errorf("rendertest corpus: %v", err)
			return
		}
		f, err := os.OpenFile(filepath.Join(dir, fmt.Sprintf("corpus-%d.jsonl", os.Getpid())), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			t.Errorf("rendertest corpus: %v", err)
			return
		}
		corpus.file = f
	}
	if _, err := corpus.file.Write(append(line, '\n')); err != nil {
		t.Errorf("rendertest corpus: %v", err)
		return
	}
	corpus.seen[sum] = true
}

// fillUnconfigured returns body with each field that one of violations
// reports missing, and that a source in unconfigured would fill, set to its
// placeholder: the answer production, which has every source, gives.
func fillUnconfigured(body []byte, violations []string, unconfigured []Source) ([]byte, error) {
	var root any
	for _, v := range violations {
		placeholder, explained := unconfiguredPlaceholder(v, unconfigured)
		if !explained {
			continue
		}
		if root == nil {
			decoder := json.NewDecoder(bytes.NewReader(body))
			decoder.UseNumber() // numbers round-trip as sent
			if err := decoder.Decode(&root); err != nil {
				return nil, err
			}
		}
		pointer, _, _ := strings.Cut(v, ": ")
		if err := setAt(root, pointer, placeholder); err != nil {
			return nil, err
		}
	}
	if root == nil {
		return body, nil
	}
	return json.Marshal(root)
}

// setAt sets the object member a JSON pointer such as /0/service/ownerId
// names.
func setAt(root any, pointer string, value any) error {
	segments := strings.Split(strings.TrimPrefix(pointer, "/"), "/")
	node := root
	for _, segment := range segments[:len(segments)-1] {
		switch n := node.(type) {
		case map[string]any:
			node = n[segment]
		case []any:
			i, err := strconv.Atoi(segment)
			if err != nil || i < 0 || i >= len(n) {
				return fmt.Errorf("fill %s: no item %q", pointer, segment)
			}
			node = n[i]
		default:
			return fmt.Errorf("fill %s: nothing at %q", pointer, segment)
		}
	}
	object, ok := node.(map[string]any)
	if !ok {
		return fmt.Errorf("fill %s: not in an object", pointer)
	}
	object[segments[len(segments)-1]] = value
	return nil
}
