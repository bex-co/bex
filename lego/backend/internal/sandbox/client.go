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

package sandbox

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"syscall"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// tenantKeyHeader is OpenSandbox's multi-tenant API-key header (OSEP-0014): the
// server forwards it to the HTTP tenant-lookup provider, which resolves it to a
// `<ws>-sandbox` namespace and scopes every lifecycle op there (ADR042 D4, m32
// t006). bex-api mints one key per workspace and sends it per request.
const tenantKeyHeader = "OPEN-SANDBOX-API-KEY"

var errOpenSandboxNotFound = errors.New("opensandbox sandbox not found")

// errOpenSandboxConflict is the server's 409 for a pause or resume that the
// sandbox's current phase refuses (already Pausing/Paused/Resuming). Idle
// suspension and wake-on-exec race each other across replicas by design, so
// callers treat it as "someone else is already moving the sandbox".
var errOpenSandboxConflict = errors.New("opensandbox lifecycle conflict")

// errPodReadyTimeout marks the one create failure whose cause bex can honestly
// name: the OpenSandbox server answered with its pod-ready-timeout error code,
// meaning the sandbox pod never became Running within the server's synchronous
// create wait (sandbox_create_timeout_seconds, deploy/opensandbox/
// sandbox-cluster.toml). The dominant live cause is the workspace's
// `<ws>-sandbox` ResourceQuota refusing another pod (.pm/w3/011.md); the
// service maps it to a typed capacity refusal instead of a generic 500.
var errPodReadyTimeout = errors.New("opensandbox pod-ready timeout")

// podReadyTimeoutCode is the OpenSandbox server's own error code for an
// elapsed pod-ready wait, matched as a body substring. The server is an
// external component, so this signature is the only signal bex-api gets.
const podReadyTimeoutCode = "KUBERNETES::POD_READY_TIMEOUT"

// CodeSandboxRuntimeUnavailable is the 503 a sandbox verb answers while the
// OpenSandbox lifecycle server cannot be reached or is not answering (w8/248).
// The server is one replica that is recreated on a rollout, so every restart
// has a window with no server; until this code that window read as a bare
// `500 internal error` on list, get and stop in every workspace. It differs
// from core.ErrSandboxesUnavailable, which says the feature is not configured.
const CodeSandboxRuntimeUnavailable = "SANDBOX_RUNTIME_UNAVAILABLE"

// runtimeRetryAfterSeconds is the Retry-After a runtime-unavailable answer
// carries: the lifecycle server is back within seconds of its pod starting.
const runtimeRetryAfterSeconds = 5

var errRuntimeUnavailable = core.NewUnavailableError(CodeSandboxRuntimeUnavailable,
	"the sandbox runtime is not answering right now; retry in a few seconds",
	map[string]any{"retryAfterSeconds": runtimeRetryAfterSeconds})

// errCreateNotServed is a create the lifecycle server did not serve, beyond
// the runtime-unavailable answer: any other 503, which the server sends only
// for a request it did not take (its tenant lookup or Kubernetes client not
// ready); its KUBERNETES::API_ERROR 500, its own Kubernetes API failing, as
// while the cluster's control plane rolls; a 502 or 504 without the server's
// own error code; or a connection that ended before the answer, as replacing
// the server's pod ends it. After all but the first the sandbox may exist all
// the same, so a caller sends the create again only as a repeat
// (AgentSessionSandbox.Repeat, w3/m405).
var errCreateNotServed = errors.New("the sandbox runtime did not serve the create")

// IsTransientCreateFailure reports whether err is a create the sandbox runtime
// could not serve right now: the runtime-unavailable answer or
// errCreateNotServed. Every other failure, such as a capacity refusal or a
// start that did not become ready, is an answer about the sandbox itself.
func IsTransientCreateFailure(err error) bool {
	var coded *core.CodedError
	return errors.Is(err, errCreateNotServed) || (errors.As(err, &coded) && coded.Code == CodeSandboxRuntimeUnavailable)
}

// defaultReadRetryBackoff spaces the repeats of a read the lifecycle server
// failed to answer. A read changes nothing, so repeating it is safe, and about
// a second rides out an endpoint switch without holding the request for long.
var defaultReadRetryBackoff = []time.Duration{300 * time.Millisecond, 900 * time.Millisecond}

// readRetryBudget stops the repeats of a read whose failures are slow: a
// connection that is dropped instead of refused fails only at runtimeDialTimeout,
// and repeating that would hold a list for the sum of them.
const readRetryBudget = 3 * time.Second

// runtimeDialTimeout bounds connecting to the lifecycle server, an in-cluster
// Service that connects in milliseconds when it is there. The default dialer's
// 30s would hold a request that long when the dataplane drops the connection.
const runtimeDialTimeout = 5 * time.Second

// Client is bex-api's in-package OpenSandbox lifecycle client. It is separate
// from the operator's runtime/opensandbox client (unimportable across the
// operator→types←backend boundary) and adds per-workspace tenant-key scoping.
type Client struct {
	BaseURL string
	HTTP    *http.Client
	// readRetryBackoff is the waits between repeats of an unanswered GET; none
	// means a GET is sent once.
	readRetryBackoff []time.Duration
}

// NewClient builds a Client against an OpenSandbox server base URL.
//
// The timeout must exceed the server's own pod-ready wait
// (informer_watch_timeout_seconds in sandbox-cluster.toml): OpenSandbox's
// create is SYNCHRONOUS — it holds the HTTP request open until the sandbox pod
// is Running with an IP, which on a cold agent-image pull (a fresh digest after
// every deploy, ~minutes for the large image) legitimately takes longer than a
// short client budget. A 30s timeout here gave up before the server responded,
// surfacing as "sandbox create failed: context deadline exceeded" and a failed
// session even though the pod was coming up fine. 330s comfortably covers the
// 300s pod-ready wait; list/stop/status still return in milliseconds, so this is
// only a higher ceiling for the one synchronous create path.
func NewClient(baseURL string) *Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DialContext = (&net.Dialer{Timeout: runtimeDialTimeout, KeepAlive: 30 * time.Second}).DialContext
	return &Client{
		BaseURL:          baseURL,
		readRetryBackoff: defaultReadRetryBackoff,
		HTTP: &http.Client{
			Timeout:   330 * time.Second,
			Transport: transport,
			// The workspace tenant key is a capability for one OpenSandbox
			// namespace. Never forward it through an upstream-controlled redirect.
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

// osSandbox is the OpenSandbox server's sandbox representation (a subset).
// The server's status carries `state` (Running/Suspended/…), validated on prod.
type osSandbox struct {
	ID       string            `json:"id"`
	Metadata map[string]string `json:"metadata,omitempty"`
	Created  *time.Time        `json:"createdAt,omitempty"`
	Image    osImageSpec       `json:"image,omitempty"`
	Status   struct {
		State string `json:"state"`
		// Reason and Message explain State. bex reads them for a pause that
		// could not be saved (osReasonPauseFailed).
		Reason  string `json:"reason,omitempty"`
		Message string `json:"message,omitempty"`
		// LastTransitionAt is when the sandbox reached State. Upstream's
		// BatchSandbox provider answers its creation time whatever the state;
		// bex's carried server patch (deploy/opensandbox/patches/
		// server-status-last-transition.py) answers the controller's time.
		// Kept as text so a malformed one cannot fail the whole read.
		LastTransitionAt string `json:"lastTransitionAt,omitempty"`
	} `json:"status"`
}

// UnmarshalJSON reads a sandbox with one creation time: bex's own stamp where
// it has one (metadataCreatedAt, w32/020), so every read of it, its views,
// its record, its lifetime deadline and the idle sweeper agree. A transition
// time that is only the server's creation time dates no transition, so it
// reads as none.
func (s *osSandbox) UnmarshalJSON(data []byte) error {
	type plain osSandbox
	if err := json.Unmarshal(data, (*plain)(s)); err != nil {
		return err
	}
	if at := s.transitionAt(); at == nil || (s.Created != nil && at.Equal(*s.Created)) {
		s.Status.LastTransitionAt = ""
	}
	if at := metadataMicroTime(s.Metadata[metadataCreatedAt]); at != nil {
		s.Created = at
	}
	return nil
}

// transitionAt is when the provider says the sandbox reached its state, or nil.
func (s osSandbox) transitionAt() *time.Time {
	at, err := time.Parse(time.RFC3339Nano, s.Status.LastTransitionAt)
	if err != nil {
		return nil
	}
	at = at.UTC()
	return &at
}

// createRequest is the OpenSandbox server's create body (validated against the
// live API, 2026-07-28): image is an object with a `uri`, `entrypoint` is
// required when an image is given, and `resourceLimits` is required when no
// pool is referenced. bex resolves all of these from a template (never an
// arbitrary caller image), so this is server-facing only.
//
// Env and Entrypoint go as they are: the server's Kubernetes path escapes the
// `$$` and `$(NAME)` the kubelet would rewrite (deploy/opensandbox/patches/
// server-caller-env.py), so an escape on this side would reach the sandbox.
type createRequest struct {
	Image            osImageSpec       `json:"image"`
	Entrypoint       []string          `json:"entrypoint"`
	ResourceLimits   osResourceLimits  `json:"resourceLimits"`
	ResourceRequests osResourceLimits  `json:"resourceRequests,omitempty"`
	Env              map[string]string `json:"env,omitempty"`
	Metadata         map[string]string `json:"metadata,omitempty"`
	Timeout          int               `json:"timeout,omitempty"`
	// Volumes are the sandbox's storage mounts: one per shared filesystem
	// (sharedFilesystemVolume, w6/m888). The server adds each to the pod spec
	// of the BatchSandbox it creates, on the `sandbox` container only
	// (services/k8s/volume_helper.py apply_volumes_to_pod_spec, 0.2.2), so a
	// resumed sandbox's pod, which the controller rebuilds from that spec,
	// mounts it again.
	Volumes []osVolume `json:"volumes,omitempty"`
}

// osVolume is one entry of the OpenSandbox 0.2.2 create request's `volumes`
// (api/schema.py Volume): a name unique in the sandbox (a DNS label), exactly
// one backend, and where it is mounted.
type osVolume struct {
	Name      string `json:"name"`
	PVC       *osPVC `json:"pvc,omitempty"`
	MountPath string `json:"mountPath"`
	ReadOnly  bool   `json:"readOnly"`
	SubPath   string `json:"subPath,omitempty"`
}

// osPVC is the `pvc` backend (api/schema.py PVC): a PersistentVolumeClaim of
// the sandbox's namespace, which the server creates from the provisioning
// hints when createIfNotExists is set and the claim does not exist yet
// (services/k8s/kubernetes_service.py _ensure_pvc_volumes). A claim it
// creates with deleteOnSandboxTermination false carries no owner label, so no
// sandbox's end deletes it.
type osPVC struct {
	ClaimName                  string   `json:"claimName"`
	CreateIfNotExists          bool     `json:"createIfNotExists"`
	DeleteOnSandboxTermination bool     `json:"deleteOnSandboxTermination"`
	StorageClass               string   `json:"storageClass,omitempty"`
	Storage                    string   `json:"storage,omitempty"`
	AccessModes                []string `json:"accessModes,omitempty"`
}

type osImageSpec struct {
	URI string `json:"uri"`
}

type osResourceLimits struct {
	CPU    string `json:"cpu"`
	Memory string `json:"memory"`
	// EphemeralStorage caps the container's writable layer when set; without
	// it the namespace LimitRange's default (10Gi) applies.
	EphemeralStorage string `json:"ephemeral-storage,omitempty"`
}

// withoutReadRetry is c with a read sent once, for a caller that holds
// something other requests wait on while it reads.
func (c *Client) withoutReadRetry() *Client {
	once := *c
	once.readRetryBackoff = nil
	return &once
}

// do issues a JSON request to the OpenSandbox server, attaching the workspace's
// tenant key when non-empty. Returns the raw body and HTTP status.
//
// A server that cannot be reached, or a status that says it could not serve
// the request, answers errRuntimeUnavailable instead of the transport error or
// the status, which would reach the caller as a bare 500 (w8/248). A read is
// repeated first. The caller's own cancellation or deadline is returned as it
// is.
func (c *Client) do(ctx context.Context, method, path, tenantKey string, body any) ([]byte, int, error) {
	var raw []byte
	if body != nil {
		var err error
		if raw, err = json.Marshal(body); err != nil {
			return nil, 0, err
		}
	}
	var backoff []time.Duration
	if method == http.MethodGet {
		backoff = c.readRetryBackoff
	}
	start := time.Now()
	for attempt := 0; ; attempt++ {
		data, code, err := c.once(ctx, method, path, tenantKey, raw)
		if ctx.Err() != nil {
			return data, code, err
		}
		down := runtimeUnreachable(method, err) || (err == nil && runtimeNotAnswering(method, code, data))
		if !down {
			return data, code, err
		}
		if attempt >= len(backoff) || time.Since(start) > readRetryBudget {
			// The coded answer is not logged where it is written, so the cause
			// is logged here.
			if err != nil {
				log.Printf("sandbox runtime unreachable (%s %s): %v", method, path, err)
			} else {
				log.Printf("sandbox runtime not answering (%s %s): status %d: %s", method, path, code, truncate(data))
			}
			return nil, 0, errRuntimeUnavailable
		}
		select {
		case <-ctx.Done():
			return nil, 0, ctx.Err()
		case <-time.After(backoff[attempt]):
		}
	}
}

// once is one attempt of do.
func (c *Client) once(ctx context.Context, method, path, tenantKey string, raw []byte) ([]byte, int, error) {
	var rdr io.Reader
	if raw != nil {
		rdr = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, rdr)
	if err != nil {
		return nil, 0, err
	}
	if raw != nil {
		req.Header.Set("content-type", "application/json")
	}
	if tenantKey != "" {
		req.Header.Set(tenantKeyHeader, tenantKey)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	return data, resp.StatusCode, nil
}

// runtimeUnreachable reports a transport failure that means no lifecycle
// server took the request: the connection was never made (refused, no route,
// no endpoint behind the Service, a dial that timed out). For a read it also
// covers a connection that ended before an answer, which is what a pod being
// replaced does to a request in flight; a write cut off that way may have been
// applied, so it stays the error it is.
func runtimeUnreachable(method string, err error) bool {
	if err == nil {
		return false
	}
	var op *net.OpError
	if errors.As(err, &op) && op.Op == "dial" {
		return true
	}
	return method == http.MethodGet && connectionEnded(err)
}

// connectionEnded reports a request whose connection ended before its answer.
func connectionEnded(err error) bool {
	return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, syscall.ECONNRESET)
}

// k8sAPIErrorCode is the OpenSandbox server's code for its own Kubernetes API
// call failing.
const k8sAPIErrorCode = "KUBERNETES::API_ERROR"

// createNotServed reports a create status that says the server could not
// serve it, or that a hop in front of it sent (errCreateNotServed).
func createNotServed(code int, body []byte) bool {
	switch code {
	case http.StatusServiceUnavailable:
		return true
	case http.StatusInternalServerError:
		return serverErrorCode(body) == k8sAPIErrorCode
	case http.StatusBadGateway, http.StatusGatewayTimeout:
		return serverErrorCode(body) == ""
	}
	return false
}

// runtimeNotAnswering reports a status that says the server could not serve
// the request. On a read that is any 5xx, where the server has nothing of the
// caller's to refuse. On a write it is 503 alone, the one status that says the
// request was not taken: after a 502 or 504 the write may have been applied,
// as after a connection that ended, so those stay the errors they are. A 5xx
// the lifecycle server sent with its own error code is the server answering
// (its pod-ready timeout is a 504), so it is never this.
func runtimeNotAnswering(method string, code int, body []byte) bool {
	if code < http.StatusInternalServerError || serverErrorCode(body) != "" {
		return false
	}
	return method == http.MethodGet || code == http.StatusServiceUnavailable
}

// serverErrorCode is the `code` of an OpenSandbox error body
// ("KUBERNETES::POD_READY_TIMEOUT"), "" for any other body.
func serverErrorCode(body []byte) string {
	var envelope struct {
		Code string `json:"code"`
	}
	if json.Unmarshal(body, &envelope) != nil {
		return ""
	}
	return envelope.Code
}

// Create starts a sandbox from a resolved template image and returns its id and
// mapped status. tenantKey scopes it to the caller's `<ws>-sandbox` namespace;
// volumes are its storage mounts, none for most sandboxes.
func (c *Client) Create(ctx context.Context, tenantKey, image string, entrypoint []string, limits osResourceLimits, timeout int, env, metadata map[string]string, volumes ...osVolume) (osSandbox, error) {
	// Overcommit: request a fraction of the limit so bursty, mostly-idle sandboxes
	// pack the node instead of each reserving its full limit at schedule time
	// (which capped a node at ~2 sandboxes and produced "Insufficient cpu/memory"
	// scheduling failures at low real load). The limit still caps a burst.
	reqCPU, reqMem := requestFor(limits.CPU, limits.Memory)
	data, code, err := c.do(ctx, http.MethodPost, "/sandboxes", tenantKey, createRequest{
		Image:            osImageSpec{URI: image},
		Entrypoint:       entrypoint,
		ResourceLimits:   limits,
		ResourceRequests: osResourceLimits{CPU: reqCPU, Memory: reqMem, EphemeralStorage: ephemeralRequestFor(limits.EphemeralStorage)},
		Env:              env,
		Metadata:         metadata,
		Timeout:          timeout,
		Volumes:          volumes,
	})
	if err != nil {
		if ctx.Err() == nil && connectionEnded(err) {
			return osSandbox{}, fmt.Errorf("opensandbox create: %w: %w", errCreateNotServed, err)
		}
		return osSandbox{}, err
	}
	if code != http.StatusOK && code != http.StatusCreated && code != http.StatusAccepted {
		if bytes.Contains(data, []byte(podReadyTimeoutCode)) {
			return osSandbox{}, fmt.Errorf("opensandbox create: status %d: %w", code, errPodReadyTimeout)
		}
		if createNotServed(code, data) {
			return osSandbox{}, fmt.Errorf("opensandbox create: status %d: %w: %s", code, errCreateNotServed, truncate(data))
		}
		return osSandbox{}, fmt.Errorf("opensandbox create: status %d: %s", code, truncate(data))
	}
	var s osSandbox
	if err := json.Unmarshal(data, &s); err != nil || s.ID == "" {
		return osSandbox{}, fmt.Errorf("opensandbox create: bad response: %s", truncate(data))
	}
	return s, nil
}

// validOpenSandboxID rejects empty and dot path segments ("", ".", "..") that
// url.PathEscape leaves unescaped and would otherwise address OpenSandbox's
// collection (/sandboxes/, /snapshots/) or parent endpoints instead of a single
// resource.
func validOpenSandboxID(id string) bool {
	return id != "" && id != "." && id != ".."
}

// Get returns a sandbox's durable OpenSandbox representation. A missing object
// remains distinguishable so the service can map it to one non-enumerating 404.
func (c *Client) Get(ctx context.Context, tenantKey, id string) (osSandbox, error) {
	if !validOpenSandboxID(id) {
		return osSandbox{}, errOpenSandboxNotFound
	}
	data, code, err := c.do(ctx, http.MethodGet, "/sandboxes/"+url.PathEscape(id), tenantKey, nil)
	if err != nil {
		return osSandbox{}, err
	}
	if code == http.StatusNotFound {
		return osSandbox{}, errOpenSandboxNotFound
	}
	if code != http.StatusOK {
		return osSandbox{}, fmt.Errorf("opensandbox get: status %d", code)
	}
	var s osSandbox
	if err := json.Unmarshal(data, &s); err != nil || s.ID == "" {
		return osSandbox{}, fmt.Errorf("opensandbox get: bad response")
	}
	return s, nil
}

// List returns every sandbox visible to the tenant key (the server scopes to
// the resolved namespace), each with its mapped status.
//
// OpenSandbox pages its list, 20 newest by default (round 24, S-1): reading
// only the first page hid every older sandbox from the meter, the caps, the
// idle sweeper, teardown and by-id resolution, so they ran unbilled and lost
// their snapshots. A caller acting on absence, such as the meter ending what
// it no longer sees, must never get a partial list, so a list that changed
// while it was read is read again once and otherwise refused.
func (c *Client) List(ctx context.Context, tenantKey string) ([]osSandbox, error) {
	return c.listAll(ctx, tenantKey, nil)
}

// ListByMetadata is List narrowed by OpenSandbox's server-side metadata filter
// (an exact match on every key), applied before paging: one sandbox's public
// id costs one small page, not the workspace's whole list.
func (c *Client) ListByMetadata(ctx context.Context, tenantKey string, metadata map[string]string) ([]osSandbox, error) {
	filter := url.Values{}
	for k, v := range metadata {
		filter.Set(k, v)
	}
	return c.listAll(ctx, tenantKey, url.Values{"metadata": {filter.Encode()}})
}

func (c *Client) listAll(ctx context.Context, tenantKey string, query url.Values) ([]osSandbox, error) {
	all, err := c.listPages(ctx, tenantKey, query)
	if errors.Is(err, errListMoved) {
		all, err = c.listPages(ctx, tenantKey, query)
	}
	return all, err
}

var errListMoved = errors.New("opensandbox list: the list changed while it was read")

// listPages reads every page. Each page reports the list's total; a create or
// delete between pages shifts a sandbox onto a page already read or past one
// not yet read, and changes that total, so differing totals mean the pages do
// not add up to the list.
func (c *Client) listPages(ctx context.Context, tenantKey string, query url.Values) ([]osSandbox, error) {
	var all []osSandbox
	seen := map[string]bool{}
	total := -1
	q := url.Values{"pageSize": {strconv.Itoa(listPageSize)}}
	for k, v := range query {
		q[k] = v
	}
	for page := 1; page <= listMaxPages; page++ {
		q.Set("page", strconv.Itoa(page))
		data, code, err := c.do(ctx, http.MethodGet, "/sandboxes?"+q.Encode(), tenantKey, nil)
		if err != nil {
			return nil, err
		}
		if code != http.StatusOK {
			return nil, fmt.Errorf("opensandbox list: status %d", code)
		}
		items, pagination, err := decodeSandboxList(data)
		if err != nil {
			return nil, err
		}
		for _, s := range items {
			if !seen[s.ID] {
				seen[s.ID] = true
				all = append(all, s)
			}
		}
		if pagination == nil {
			// A server that does not page answers everything at once, but a
			// full page with no paging data may be one page of many.
			if len(items) >= listPageSize {
				return nil, fmt.Errorf("opensandbox list: %d sandboxes with no paging data; cannot tell whether that is all", len(items))
			}
			return all, nil
		}
		if total >= 0 && pagination.TotalItems != total {
			return nil, errListMoved
		}
		total = pagination.TotalItems
		if !pagination.HasNextPage {
			if len(all) != total {
				return nil, errListMoved
			}
			return all, nil
		}
	}
	return nil, fmt.Errorf("opensandbox list: more than %d pages", listMaxPages)
}

// listPageSize is OpenSandbox 0.2.2's largest pageSize (le=200); listMaxPages
// (10,000 sandboxes) bounds a server that never says it is done and the
// memory one list may take.
const (
	listPageSize = 200
	listMaxPages = 50
)

type listPagination struct {
	TotalItems  int  `json:"totalItems"`
	HasNextPage bool `json:"hasNextPage"`
}

// decodeSandboxList reads a bare array (an unpaged server) or OpenSandbox's
// {items, pagination}.
func decodeSandboxList(data []byte) ([]osSandbox, *listPagination, error) {
	var arr []osSandbox
	if err := json.Unmarshal(data, &arr); err == nil {
		return arr, nil, nil
	}
	var wrap struct {
		Items      []osSandbox     `json:"items"`
		Pagination *listPagination `json:"pagination"`
	}
	if err := json.Unmarshal(data, &wrap); err != nil {
		return nil, nil, fmt.Errorf("opensandbox list: bad response")
	}
	return wrap.Items, wrap.Pagination, nil
}

// Suspend pauses a sandbox (OpenSandbox rootfs snapshot, ADR042 D5). The
// server answers 202 and moves the sandbox through Pausing to Paused.
func (c *Client) Suspend(ctx context.Context, tenantKey, id string) error {
	if !validOpenSandboxID(id) {
		return errOpenSandboxNotFound
	}
	return c.expectOK(c.do(ctx, http.MethodPost, "/sandboxes/"+url.PathEscape(id)+"/pause", tenantKey, nil))
}

// Resume wakes a suspended sandbox: 202, then Resuming until Running.
func (c *Client) Resume(ctx context.Context, tenantKey, id string) error {
	if !validOpenSandboxID(id) {
		return errOpenSandboxNotFound
	}
	return c.expectOK(c.do(ctx, http.MethodPost, "/sandboxes/"+url.PathEscape(id)+"/resume", tenantKey, nil))
}

// PatchMetadata merges values into a sandbox's metadata (OpenSandbox's
// RFC 7396 merge patch; absent keys are kept). It does not restart the
// sandbox.
func (c *Client) PatchMetadata(ctx context.Context, tenantKey, id string, values map[string]string) error {
	if !validOpenSandboxID(id) {
		return errOpenSandboxNotFound
	}
	return c.expectOK(c.do(ctx, http.MethodPatch, "/sandboxes/"+url.PathEscape(id)+"/metadata", tenantKey, values))
}

// RenewExpiration moves a sandbox's absolute expiry (BatchSandbox
// spec.expireTime) to at, which must be in the future; it may be earlier
// than the current expiry. A sandbox created without a timeout has no expiry
// to move: the server answers 409 (errOpenSandboxConflict).
func (c *Client) RenewExpiration(ctx context.Context, tenantKey, id string, at time.Time) error {
	if !validOpenSandboxID(id) {
		return errOpenSandboxNotFound
	}
	return c.expectOK(c.do(ctx, http.MethodPost, "/sandboxes/"+url.PathEscape(id)+"/renew-expiration", tenantKey,
		map[string]string{"expiresAt": at.UTC().Format(time.RFC3339)}))
}

// Terminate deletes a sandbox.
func (c *Client) Terminate(ctx context.Context, tenantKey, id string) error {
	if !validOpenSandboxID(id) {
		return errOpenSandboxNotFound
	}
	_, code, err := c.do(ctx, http.MethodDelete, "/sandboxes/"+url.PathEscape(id), tenantKey, nil)
	if err != nil {
		return err
	}
	if code != http.StatusOK && code != http.StatusNoContent && code != http.StatusNotFound {
		return fmt.Errorf("opensandbox terminate: status %d", code)
	}
	return nil
}

// The states of an OpenSandbox snapshot (status.state).
const (
	osSnapshotCreating = "Creating"
	osSnapshotReady    = "Ready"
	osSnapshotFailed   = "Failed"
)

// osSnapshotNotStarted is the server's reason (status.reason) for a Failed
// snapshot whose SandboxSnapshot object it could not create, so nothing froze
// or committed the sandbox. Its Kubernetes client gives this when the API
// server drops the connection under the create, which it does not repeat
// (w32/m285 t009).
const osSnapshotNotStarted = "snapshot_runtime_create_failed"

// osSnapshot is the OpenSandbox server's snapshot (a subset): a standalone
// commit of a running sandbox's root filesystem, which leaves the sandbox
// running (the server's `POST /sandboxes/{id}/snapshots`, w32/m285). Its id is
// a UUID, and the image the commit pushes is tagged from it (commitTag).
type osSnapshot struct {
	ID     string `json:"id"`
	Status struct {
		State   string `json:"state"`
		Reason  string `json:"reason"`
		Message string `json:"message"`
	} `json:"status"`
}

// CreateSnapshot asks the server to commit a running sandbox's root
// filesystem. It answers 202 with the snapshot in Creating; a sandbox that is
// not Running is a 409 (errOpenSandboxConflict). name only labels the
// server's own record.
func (c *Client) CreateSnapshot(ctx context.Context, tenantKey, sandboxID, name string) (osSnapshot, error) {
	if !validOpenSandboxID(sandboxID) {
		return osSnapshot{}, errOpenSandboxNotFound
	}
	data, code, err := c.do(ctx, http.MethodPost, "/sandboxes/"+url.PathEscape(sandboxID)+"/snapshots", tenantKey,
		map[string]string{"name": name})
	if err != nil {
		return osSnapshot{}, err
	}
	switch code {
	case http.StatusAccepted, http.StatusOK, http.StatusCreated:
	case http.StatusConflict:
		return osSnapshot{}, errOpenSandboxConflict
	case http.StatusNotFound:
		return osSnapshot{}, errOpenSandboxNotFound
	default:
		return osSnapshot{}, fmt.Errorf("opensandbox create snapshot: status %d: %s", code, truncate(data))
	}
	return decodeSnapshot(data, "create snapshot")
}

// Snapshot reads one snapshot's state; a snapshot the server no longer has is
// errOpenSandboxNotFound.
func (c *Client) Snapshot(ctx context.Context, tenantKey, id string) (osSnapshot, error) {
	if !validOpenSandboxID(id) {
		return osSnapshot{}, errOpenSandboxNotFound
	}
	data, code, err := c.do(ctx, http.MethodGet, "/snapshots/"+url.PathEscape(id), tenantKey, nil)
	if err != nil {
		return osSnapshot{}, err
	}
	if code == http.StatusNotFound {
		return osSnapshot{}, errOpenSandboxNotFound
	}
	if code != http.StatusOK {
		return osSnapshot{}, fmt.Errorf("opensandbox get snapshot: status %d", code)
	}
	return decodeSnapshot(data, "get snapshot")
}

func decodeSnapshot(data []byte, op string) (osSnapshot, error) {
	var snap osSnapshot
	if err := json.Unmarshal(data, &snap); err != nil || snap.ID == "" {
		return osSnapshot{}, fmt.Errorf("opensandbox %s: bad response", op)
	}
	return snap, nil
}

// DeleteSnapshot deletes the server's record of a settled snapshot and its
// SandboxSnapshot object, with the commit Jobs that object owns. The pushed
// image stays in the registry. A snapshot already gone is deleted; one still
// Creating is refused with a 409 (errOpenSandboxConflict).
func (c *Client) DeleteSnapshot(ctx context.Context, tenantKey, id string) error {
	if !validOpenSandboxID(id) {
		return errOpenSandboxNotFound
	}
	_, code, err := c.do(ctx, http.MethodDelete, "/snapshots/"+url.PathEscape(id), tenantKey, nil)
	if err != nil {
		return err
	}
	switch code {
	case http.StatusOK, http.StatusNoContent, http.StatusNotFound:
		return nil
	case http.StatusConflict:
		return errOpenSandboxConflict
	}
	return fmt.Errorf("opensandbox delete snapshot: status %d", code)
}

func (c *Client) expectOK(_ []byte, code int, err error) error {
	if err != nil {
		return err
	}
	switch code {
	case http.StatusOK, http.StatusNoContent, http.StatusAccepted:
		return nil
	case http.StatusConflict:
		return errOpenSandboxConflict
	case http.StatusNotFound:
		return errOpenSandboxNotFound
	}
	return fmt.Errorf("opensandbox: unexpected status %d", code)
}

func truncate(b []byte) string {
	return core.BoundText(string(b), 200)
}
