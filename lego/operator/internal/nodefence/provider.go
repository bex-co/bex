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

package nodefence

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// HCloud powers off and labels Hetzner Cloud servers, the nodes CAPH creates
// (providerID hcloud://<server id>). It reads the token from a file on every
// call, so a rotated Secret takes effect without a restart.
type HCloud struct {
	// Endpoint is the API root, https://api.hetzner.cloud/v1 in production.
	Endpoint  string
	TokenFile string
	Client    *http.Client
}

// DefaultHCloudEndpoint is Hetzner Cloud's API.
const DefaultHCloudEndpoint = "https://api.hetzner.cloud/v1"

var hcloudServerID = regexp.MustCompile(`^[1-9][0-9]{0,19}$`)

func (h *HCloud) ServerID(providerID string) (string, bool) {
	id, ok := strings.CutPrefix(providerID, "hcloud://")
	return id, ok && hcloudServerID.MatchString(id)
}

// PowerOff cuts the server's power (Hetzner's poweroff action, not an ACPI
// shutdown a hung kernel would ignore).
func (h *HCloud) PowerOff(ctx context.Context, server string) error {
	return h.call(ctx, http.MethodPost, "/servers/"+server+"/actions/poweroff", nil, nil)
}

// Check lists one server: a token Hetzner refuses fails it.
func (h *HCloud) Check(ctx context.Context) error {
	return h.call(ctx, http.MethodGet, "/servers?per_page=1", nil, nil)
}

// PoweredOff is true when Hetzner reports the server's status as off. Every
// other status, a server Hetzner does not know included, is not a
// confirmation: a token for the wrong project must never read as off.
func (h *HCloud) PoweredOff(ctx context.Context, server string) (bool, error) {
	var out struct {
		Server struct {
			Status string `json:"status"`
		} `json:"server"`
	}
	if err := h.call(ctx, http.MethodGet, "/servers/"+server, nil, &out); err != nil {
		return false, err
	}
	return out.Server.Status == "off", nil
}

// LabelServer adds key=value to the server's labels and keeps every other
// one. Hetzner's update replaces the whole set, so it reads them first, and it
// writes nothing when the server already carries the label. It reports whether
// it wrote.
func (h *HCloud) LabelServer(ctx context.Context, server, key, value string) (bool, error) {
	var out struct {
		Server struct {
			Labels map[string]string `json:"labels"`
		} `json:"server"`
	}
	if err := h.call(ctx, http.MethodGet, "/servers/"+server, nil, &out); err != nil {
		return false, err
	}
	labels := out.Server.Labels
	if v, ok := labels[key]; ok && v == value {
		return false, nil
	}
	if labels == nil {
		labels = map[string]string{}
	}
	labels[key] = value
	if err := h.call(ctx, http.MethodPut, "/servers/"+server, map[string]any{"labels": labels}, nil); err != nil {
		return false, err
	}
	return true, nil
}

// call sends in, when not nil, as the JSON body and decodes the answer into
// out, when not nil.
func (h *HCloud) call(ctx context.Context, method, path string, in, out any) error {
	token, err := os.ReadFile(h.TokenFile)
	if err != nil {
		return fmt.Errorf("read the hcloud token: %w", err)
	}
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return fmt.Errorf("%s %s: encode: %w", method, path, err)
		}
		body = bytes.NewReader(b)
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(h.Endpoint, "/")+path, body)
	if err != nil {
		return err
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(token)))
	client := h.Client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("%s %s: %w", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	answer, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("%s %s: %w", method, path, err)
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return rateLimited(resp.Header.Get("RateLimit-Reset"))
	}
	if resp.StatusCode/100 != 2 {
		var e struct {
			Error struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.Unmarshal(answer, &e)
		return fmt.Errorf("%s %s: HTTP %d %s: %s", method, path, resp.StatusCode, e.Error.Code, e.Error.Message)
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(answer, out); err != nil {
		return fmt.Errorf("%s %s: decode: %w", method, path, err)
	}
	return nil
}

// RateLimitedError is the provider refusing a call until Reset: Hetzner's
// limit is per project, shared with CAPH, the CCM and the CSI driver.
type RateLimitedError struct{ Reset time.Time }

func (e *RateLimitedError) Error() string {
	return "rate limited until " + e.Reset.UTC().Format(time.RFC3339)
}

// rateLimited reads Hetzner's RateLimit-Reset, a Unix time; a minute when it
// is missing or unreadable.
func rateLimited(reset string) error {
	if s, err := strconv.ParseInt(reset, 10, 64); err == nil && s > 0 {
		return &RateLimitedError{Reset: time.Unix(s, 0)}
	}
	return &RateLimitedError{Reset: time.Now().Add(time.Minute)}
}

// Docker powers off the local CAPD cluster's nodes, which are containers
// (providerID docker:////<container>). It runs only from the host, against
// the local mock (scripts/node-loss-drill.sh).
type Docker struct {
	// Run runs the docker CLI; nil runs the real one.
	Run func(ctx context.Context, args ...string) ([]byte, error)
}

var dockerName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$`)

func (d *Docker) ServerID(providerID string) (string, bool) {
	name, ok := strings.CutPrefix(providerID, "docker:////")
	return name, ok && dockerName.MatchString(name)
}

// PowerOff kills the container. CAPD restarts a node container that exits
// with an error, so the restart policy goes first: a powered-off server stays
// off.
func (d *Docker) PowerOff(ctx context.Context, server string) error {
	if _, err := d.run(ctx, "update", "--restart=no", server); err != nil {
		return err
	}
	if out, err := d.run(ctx, "kill", server); err != nil && !bytes.Contains(out, []byte("is not running")) {
		return err
	}
	return nil
}

// Check reaches the Docker daemon.
func (d *Docker) Check(ctx context.Context) error {
	_, err := d.run(ctx, "version", "--format", "{{.Server.Version}}")
	return err
}

// LabelServer fails: a container has no labels a load balancer reads.
func (d *Docker) LabelServer(context.Context, string, string, string) (bool, error) {
	return false, errors.New("a docker container carries no server labels")
}

// PoweredOff is true when the container exists and is not running.
func (d *Docker) PoweredOff(ctx context.Context, server string) (bool, error) {
	out, err := d.run(ctx, "inspect", "--format", "{{.State.Running}}", server)
	if err != nil {
		return false, err
	}
	switch strings.TrimSpace(string(out)) {
	case "false":
		return true, nil
	case "true":
		return false, nil
	}
	return false, fmt.Errorf("docker inspect %s: unexpected %q", server, out)
}

func (d *Docker) run(ctx context.Context, args ...string) ([]byte, error) {
	if d.Run != nil {
		return d.Run(ctx, args...)
	}
	out, err := exec.CommandContext(ctx, "docker", args...).CombinedOutput()
	if err != nil {
		if _, exited := errors.AsType[*exec.ExitError](err); exited {
			return out, fmt.Errorf("docker %s: %s", strings.Join(args, " "), bytes.TrimSpace(out))
		}
		return out, err
	}
	return out, nil
}
