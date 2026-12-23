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

// Package oidccsi is the managed-oidc.csi.bex.co node driver
// (docs/ADR116-managed-oidc.md D9, w41/m9), the Kubernetes shape of Render's
// OIDC daemon. For each pod's ephemeral inline volume it asks bex-api for the
// pod's own Managed OIDC token files, keeps them in an in-memory directory,
// bind-mounts that directory read-only into the pod and refreshes it on the
// kubelet's republish calls. It holds no signing key: the pod's own
// ServiceAccount token, which the kubelet passes in, proves the pod to
// bex-api.
package oidccsi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/bex-co/bex/lego/operator/internal/httpclient"
	"github.com/bex-co/bex/lego/types/v1alpha1"
)

// Version is the driver's vendor version, reported by GetPluginInfo.
const Version = "1.0.0"

// The volume context keys the kubelet sets: ephemeralKey for an inline
// volume, tokensKey from the CSIDriver's tokenRequests, the pod keys from
// podInfoOnMount.
const (
	ephemeralKey    = "csi.storage.k8s.io/ephemeral"
	tokensKey       = "csi.storage.k8s.io/serviceAccount.tokens"
	podNamespaceKey = "csi.storage.k8s.io/pod.namespace"
	podNameKey      = "csi.storage.k8s.io/pod.name"
)

// fetchTimeout bounds one call to bex-api; the kubelet retries a failed
// publish and republishes about every minute.
const fetchTimeout = 10 * time.Second

// volumeIDPattern keeps a volume id a single directory name under the state
// dir. The kubelet's inline volume ids are csi-<hex>.
var volumeIDPattern = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// Config is the driver's wiring. Every decision about a volume comes from
// StateDir, so a restarted driver picks up where the last one stopped.
type Config struct {
	NodeID string
	// StateDir is an in-memory (tmpfs) directory holding one directory per
	// volume.
	StateDir string
	// APIURL is bex-api's control-plane base URL.
	APIURL string
	// RefreshAfter is how old a volume's last answer may get before a
	// republish asks bex-api again.
	RefreshAfter time.Duration
	Mounter      Mounter
	Logger       *slog.Logger     // nil discards
	Now          func() time.Time // nil is time.Now
}

// Driver serves the CSI node service; Register adds the identity service.
type Driver struct {
	csi.UnimplementedNodeServer

	cfg             Config
	client          *http.Client
	locks           keyedMutex
	refreshFailures atomic.Uint64
}

func New(cfg Config) *Driver {
	if cfg.Logger == nil {
		cfg.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	// No ambient proxy: these requests carry the pod's ServiceAccount token.
	return &Driver{cfg: cfg, client: httpclient.New(fetchTimeout), locks: keyedMutex{locks: map[string]*refMutex{}}}
}

// Register serves the driver's identity and node services on s.
func (d *Driver) Register(s grpc.ServiceRegistrar) {
	csi.RegisterIdentityServer(s, identity{})
	csi.RegisterNodeServer(s, d)
}

type identity struct {
	csi.UnimplementedIdentityServer
}

func (identity) GetPluginInfo(context.Context, *csi.GetPluginInfoRequest) (*csi.GetPluginInfoResponse, error) {
	return &csi.GetPluginInfoResponse{Name: v1alpha1.ManagedOIDCCSIDriver, VendorVersion: Version}, nil
}

// GetPluginCapabilities lists no CONTROLLER_SERVICE: inline volumes need no
// controller.
func (identity) GetPluginCapabilities(
	context.Context, *csi.GetPluginCapabilitiesRequest,
) (*csi.GetPluginCapabilitiesResponse, error) {
	return &csi.GetPluginCapabilitiesResponse{}, nil
}

// Probe leaves ready unset, which the CSI spec reads as ready: the driver has
// nothing to initialize once it serves.
func (identity) Probe(context.Context, *csi.ProbeRequest) (*csi.ProbeResponse, error) {
	return &csi.ProbeResponse{}, nil
}

func (d *Driver) NodeGetCapabilities(
	context.Context, *csi.NodeGetCapabilitiesRequest,
) (*csi.NodeGetCapabilitiesResponse, error) {
	return &csi.NodeGetCapabilitiesResponse{}, nil
}

func (d *Driver) NodeGetInfo(context.Context, *csi.NodeGetInfoRequest) (*csi.NodeGetInfoResponse, error) {
	return &csi.NodeGetInfoResponse{NodeId: d.cfg.NodeID}, nil
}

// NodePublishVolume puts the pod's token files at the target path: the first
// call fetches them before the container starts, and each republish fetches
// again once the last answer is RefreshAfter old.
func (d *Driver) NodePublishVolume(
	ctx context.Context, req *csi.NodePublishVolumeRequest,
) (*csi.NodePublishVolumeResponse, error) {
	token, err := checkPublish(req)
	if err != nil {
		return nil, err
	}
	id, target := req.GetVolumeId(), req.GetTargetPath()
	log := d.cfg.Logger.With("volume", id,
		"namespace", req.GetVolumeContext()[podNamespaceKey], "pod", req.GetVolumeContext()[podNameKey])
	unlock := d.locks.lock(id)
	defer unlock()

	vol := d.volume(id)
	switch _, err := os.Stat(vol.data()); {
	case err == nil:
		if err := d.republish(ctx, log, vol, target, token); err != nil {
			return nil, err
		}
		return &csi.NodePublishVolumeResponse{}, nil
	case !errors.Is(err, fs.ErrNotExist):
		return nil, status.Errorf(codes.Internal, "read the volume's state: %v", err)
	}
	if err := d.firstPublish(ctx, log, vol, target, token); err != nil {
		return nil, err
	}
	return &csi.NodePublishVolumeResponse{}, nil
}

// NodeUnpublishVolume unmounts and forgets the volume. Each step tolerates
// what an earlier, interrupted call already did.
func (d *Driver) NodeUnpublishVolume(
	_ context.Context, req *csi.NodeUnpublishVolumeRequest,
) (*csi.NodeUnpublishVolumeResponse, error) {
	id, target := req.GetVolumeId(), req.GetTargetPath()
	if err := checkVolumeID(id); err != nil {
		return nil, err
	}
	if target == "" {
		return nil, status.Error(codes.InvalidArgument, "no target path")
	}
	unlock := d.locks.lock(id)
	defer unlock()

	if err := d.unmount(target); err != nil {
		return nil, status.Errorf(codes.Internal, "unmount %s: %v", target, err)
	}
	if err := os.Remove(target); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, status.Errorf(codes.Internal, "remove %s: %v", target, err)
	}
	if err := os.RemoveAll(d.volume(id).dir); err != nil {
		return nil, status.Errorf(codes.Internal, "remove the volume's state: %v", err)
	}
	d.cfg.Logger.Info("unpublished Managed OIDC volume", "volume", id)
	return &csi.NodeUnpublishVolumeResponse{}, nil
}

// firstPublish fetches before it creates anything, so a refused pod leaves
// nothing behind and the kubelet's retry starts clean.
func (d *Driver) firstPublish(ctx context.Context, log *slog.Logger, vol volume, target, token string) error {
	ans, err := d.fetch(ctx, token)
	if err != nil {
		d.refreshFailures.Add(1)
		log.Warn("could not fetch a new pod's Managed OIDC tokens", "error", err)
		return status.Errorf(codes.Unavailable, "fetch the pod's Managed OIDC tokens: %v", err)
	}
	if err := d.build(vol, ans); err != nil {
		_ = os.RemoveAll(vol.dir)
		return status.Errorf(codes.Internal, "write the pod's Managed OIDC tokens: %v", err)
	}
	created, err := d.mountFresh(vol.data(), target)
	if err != nil {
		_ = os.RemoveAll(vol.dir)
		if created {
			_ = os.Remove(target)
		}
		return status.Errorf(codes.Internal, "mount the pod's Managed OIDC tokens: %v", err)
	}
	log.Info("published Managed OIDC volume", "answer", ans.kind(), "files", len(ans.files))
	return nil
}

// republish fails the call only when it cannot mount. A failed fetch keeps
// the pod's last valid tokens (each lives an hour) and the next republish,
// about a minute later, retries.
func (d *Driver) republish(ctx context.Context, log *slog.Logger, vol volume, target, token string) error {
	if err := d.ensureMounted(vol.data(), target); err != nil {
		return status.Errorf(codes.Internal, "mount the pod's Managed OIDC tokens: %v", err)
	}
	if _, at, err := readStamp(vol); err == nil {
		if age := d.cfg.Now().Sub(at); age >= 0 && age < d.cfg.RefreshAfter {
			return nil
		}
	}
	ans, err := d.fetch(ctx, token)
	if err == nil {
		err = d.refresh(vol, ans)
	}
	if err != nil {
		d.refreshFailures.Add(1)
		log.Warn("could not refresh the pod's Managed OIDC tokens; it keeps its last ones", "error", err)
		return nil
	}
	log.Info("refreshed Managed OIDC volume", "answer", ans.kind(), "files", len(ans.files))
	return nil
}

// mountFresh mounts source at target, replacing a mount a lost state dir
// left behind. created reports whether this call made target.
func (d *Driver) mountFresh(source, target string) (created bool, err error) {
	if err := d.unmount(target); err != nil {
		return false, err
	}
	return d.mount(source, target)
}

func (d *Driver) ensureMounted(source, target string) error {
	mounted, err := d.cfg.Mounter.IsMounted(target)
	if err != nil || mounted {
		return err
	}
	_, err = d.mount(source, target)
	return err
}

func (d *Driver) mount(source, target string) (created bool, err error) {
	if _, err := os.Stat(target); errors.Is(err, fs.ErrNotExist) {
		if err := os.MkdirAll(target, 0o750); err != nil {
			return false, err
		}
		created = true
	}
	return created, d.cfg.Mounter.Mount(source, target)
}

// unmount removes target's mount, one already gone included.
func (d *Driver) unmount(target string) error { return d.cfg.Mounter.Unmount(target) }

// checkPublish refuses what the driver does not serve and returns the pod's
// ServiceAccount token, which no message or log ever carries.
func checkPublish(req *csi.NodePublishVolumeRequest) (string, error) {
	if err := checkVolumeID(req.GetVolumeId()); err != nil {
		return "", err
	}
	if !filepath.IsAbs(req.GetTargetPath()) {
		return "", status.Error(codes.InvalidArgument, "the target path must be an absolute path")
	}
	volumeContext := req.GetVolumeContext()
	if volumeContext[ephemeralKey] != "true" {
		return "", status.Error(codes.InvalidArgument, "only ephemeral inline volumes are served")
	}
	if req.GetVolumeCapability().GetMount() == nil {
		return "", status.Error(codes.InvalidArgument, "only mount volumes are served")
	}
	// The CSIDriver's serviceAccountTokenInSecrets has the kubelet pass the
	// pod's token in the request's secrets, which nothing logs; a kubelet
	// without it passes the token in the volume context.
	raw, ok := req.GetSecrets()[tokensKey]
	if !ok {
		raw = volumeContext[tokensKey]
	}
	var tokens map[string]struct {
		Token string `json:"token"`
	}
	// The decode error is dropped: it could quote the token's bytes.
	_ = json.Unmarshal([]byte(raw), &tokens)
	token := tokens[v1alpha1.ManagedOIDCCSIDriver].Token
	if token == "" {
		return "", status.Errorf(codes.InvalidArgument,
			"the volume context carries no ServiceAccount token for audience %s", v1alpha1.ManagedOIDCCSIDriver)
	}
	return token, nil
}

func checkVolumeID(id string) error {
	if !volumeIDPattern.MatchString(id) || id == "." || id == ".." {
		return status.Errorf(codes.InvalidArgument, "volume id %q is not a plain directory name", id)
	}
	return nil
}

// plainFileName is a name that stays inside the token directory and that a
// directory listing shows.
func plainFileName(name string) bool {
	return name != "" && !strings.ContainsRune(name, '/') && !strings.HasPrefix(name, ".")
}

// keyedMutex serializes calls per volume id and forgets an id once no call
// holds or waits for it.
type keyedMutex struct {
	mu    sync.Mutex
	locks map[string]*refMutex
}

type refMutex struct {
	sync.Mutex
	refs int
}

func (k *keyedMutex) lock(key string) (unlock func()) {
	k.mu.Lock()
	m := k.locks[key]
	if m == nil {
		m = &refMutex{}
		k.locks[key] = m
	}
	m.refs++
	k.mu.Unlock()
	m.Lock()
	return func() {
		m.Unlock()
		k.mu.Lock()
		if m.refs--; m.refs == 0 {
			delete(k.locks, key)
		}
		k.mu.Unlock()
	}
}
