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
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// A payment-refused create meets the payment gate before group admission:
// authorization, then pure validation, then the payment and billing gates,
// then the slot/default-group bookkeeping admission does. The explicit and
// implicit resume verbs already judge billing before admitResume; create
// judges its gates the same way, so a refused create neither answers a
// group refusal in the payment gate's place nor creates the workspace's
// default group or takes a slot on its way to the gate.
type countingGroupStore struct {
	*fakeGroupStore
	ensureDefault int
}

func (c *countingGroupStore) EnsureDefaultSandboxGroup(ctx context.Context, workspace string, limit int) (store.SandboxGroup, error) {
	c.ensureDefault++
	return c.fakeGroupStore.EnsureDefaultSandboxGroup(ctx, workspace, limit)
}

// countingAdmission counts admission's in-transaction ensure through the
// same counter, so a cell sees an ensure whichever path ran it.
type countingAdmission struct {
	store.SandboxAdmission
	c *countingGroupStore
}

func (a countingAdmission) EnsureDefault(ctx context.Context, limit int) (store.SandboxGroup, error) {
	a.c.ensureDefault++
	return a.SandboxAdmission.EnsureDefault(ctx, limit)
}

func (c *countingGroupStore) WithSandboxAdmission(ctx context.Context, workspace string, fn func(store.SandboxAdmission) error) error {
	return c.fakeGroupStore.WithSandboxAdmission(ctx, workspace, func(adm store.SandboxAdmission) error {
		return fn(countingAdmission{adm, c})
	})
}

func TestPaymentRefusedCreateMeetsNoGroupAdmission(t *testing.T) {
	t.Run("named group without a group store", func(t *testing.T) {
		svc, gate := gatedSandboxService(t)
		_, err := svc.Create(callerCtx(), CreateRequest{
			Template: "base", SandboxGroupID: ids.New(ids.SandboxGroup),
		})
		if !errors.Is(err, core.ErrPaymentRequired) {
			t.Fatalf("payment-refused create naming a group = %v, want the payment refusal, never the groups-unavailable refusal", err)
		}
		if len(gate.calls) != 1 {
			t.Fatalf("payment gate calls = %v, want exactly one", gate.calls)
		}
	})

	// The form of the id is what the request itself decides, so it answers
	// before the gates (w22/160), with a group store or without one; which
	// group a well-formed id names stays behind them.
	for _, withStore := range []bool{true, false} {
		t.Run(fmt.Sprintf("a malformed group id meets no gate, group store %v", withStore), func(t *testing.T) {
			svc, gate := gatedSandboxService(t)
			groups := &countingGroupStore{fakeGroupStore: &fakeGroupStore{}}
			if withStore {
				svc.Groups = groups
			}
			_, err := svc.Create(callerCtx(), CreateRequest{Template: "base", SandboxGroupID: "sbg-unknown"})
			if core.ErrorStatus(err) != http.StatusBadRequest || codeOf(err) != CodeInvalidSandboxGroupID {
				t.Fatalf("payment-refused create naming a malformed group id = %v, want %s, never the payment refusal", err, CodeInvalidSandboxGroupID)
			}
			if len(gate.calls) != 0 {
				t.Fatalf("payment gate calls = %v, want none before pure validation", gate.calls)
			}
			if groups.ensureDefault != 0 {
				t.Fatalf("pure validation ensured the default group %d times, want 0", groups.ensureDefault)
			}
		})
	}

	t.Run("default group is not created", func(t *testing.T) {
		svc, gate := gatedSandboxService(t)
		groups := &countingGroupStore{fakeGroupStore: &fakeGroupStore{}}
		svc.Groups = groups
		_, err := svc.Create(callerCtx(), CreateRequest{Template: "base"})
		if !errors.Is(err, core.ErrPaymentRequired) {
			t.Fatalf("payment-refused create = %v, want the payment refusal", err)
		}
		if len(gate.calls) != 1 {
			t.Fatalf("payment gate calls = %v, want exactly one", gate.calls)
		}
		if groups.ensureDefault != 0 {
			t.Fatalf("refused create ensured the default group %d times, want 0", groups.ensureDefault)
		}
	})
}

// gateOrderImageStore is an ImageStore whose every build answers not-found;
// it only counts lookups, so a gate-order cell can prove no lookup ran.
type gateOrderImageStore struct {
	ImageStore
	lookups int
}

func (c *gateOrderImageStore) SandboxBuild(context.Context, string, string, string) (store.SandboxBuild, error) {
	c.lookups++
	return store.SandboxBuild{}, store.ErrNotFound
}

func (c *gateOrderImageStore) NewestSucceededSandboxBuild(context.Context, string, string, string) (store.SandboxBuild, error) {
	c.lookups++
	return store.SandboxBuild{}, store.ErrNotFound
}

func (c *gateOrderImageStore) SandboxBuilds(context.Context, string, string, string, []string) ([]store.SandboxBuild, error) {
	c.lookups++
	return nil, nil
}

// A build-named create meets the same ladder as a plain one (#549's qualifying
// redo): pure selection validation (both names, a malformed build id) still
// answers before the gates, but the build lookup itself — resolving the
// group, ensuring the default one, reading the build — runs only after the
// payment and billing gates pass, so a payment-refused create naming an
// unknown build answers the payment refusal and changes nothing. The
// snapshot path keeps its order: restoreSource's capture authorization
// (requireAgentSessionAccess) still runs ahead of the gates.
func TestPaymentRefusedBuildCreateMeetsNoBuildLookup(t *testing.T) {
	wired := func(t *testing.T) (*Service, *sandboxRejectingPaymentGate, *countingGroupStore, *gateOrderImageStore) {
		t.Helper()
		svc, gate := gatedSandboxService(t)
		groups := &countingGroupStore{fakeGroupStore: &fakeGroupStore{}}
		images := &gateOrderImageStore{}
		svc.Groups = groups
		svc.Images = &Images{Store: images}
		return svc, gate, groups, images
	}

	t.Run("unknown build id meets the payment gate first", func(t *testing.T) {
		svc, gate, groups, images := wired(t)
		_, err := svc.Create(callerCtx(), CreateRequest{
			Template: "base", BuildID: "sbb-00000000000000000000",
		})
		if !errors.Is(err, core.ErrPaymentRequired) {
			t.Fatalf("payment-refused create naming an unknown build = %v, want the payment refusal, never build_not_found", err)
		}
		if len(gate.calls) != 1 {
			t.Fatalf("payment gate calls = %v, want exactly one", gate.calls)
		}
		if groups.ensureDefault != 0 {
			t.Fatalf("refused create ensured the default group %d times, want 0", groups.ensureDefault)
		}
		if images.lookups != 0 {
			t.Fatalf("refused create looked up builds %d times, want 0", images.lookups)
		}
	})

	t.Run("unknown build name meets the payment gate first", func(t *testing.T) {
		svc, gate, groups, images := wired(t)
		_, err := svc.Create(callerCtx(), CreateRequest{
			Template: "base", BuildName: "nope",
		})
		if !errors.Is(err, core.ErrPaymentRequired) {
			t.Fatalf("payment-refused create naming an unknown build name = %v, want the payment refusal, never build_not_found", err)
		}
		if len(gate.calls) != 1 {
			t.Fatalf("payment gate calls = %v, want exactly one", gate.calls)
		}
		if groups.ensureDefault != 0 {
			t.Fatalf("refused create ensured the default group %d times, want 0", groups.ensureDefault)
		}
		if images.lookups != 0 {
			t.Fatalf("refused create looked up builds %d times, want 0", images.lookups)
		}
	})

	t.Run("both build names are pure validation and meet no gate", func(t *testing.T) {
		svc, gate, _, images := wired(t)
		_, err := svc.Create(callerCtx(), CreateRequest{
			Template: "base", BuildID: "sbb-00000000000000000000", BuildName: "py",
		})
		if err == nil || !strings.Contains(err.Error(), "not both") {
			t.Fatalf("create naming both buildId and buildName = %v, want the invalid-selection refusal", err)
		}
		if len(gate.calls) != 0 {
			t.Fatalf("payment gate calls = %v, want none before pure validation", gate.calls)
		}
		if images.lookups != 0 {
			t.Fatalf("pure validation looked up builds %d times, want 0", images.lookups)
		}
	})

	t.Run("a malformed build id is pure validation and ensures no group", func(t *testing.T) {
		svc, gate, groups, images := wired(t)
		_, err := svc.Create(callerCtx(), CreateRequest{
			Template: "base", BuildID: "not-a-build-id",
		})
		if err == nil || !strings.Contains(err.Error(), "invalid build ID") {
			t.Fatalf("create naming a malformed build id = %v, want the invalid-id refusal", err)
		}
		if len(gate.calls) != 0 {
			t.Fatalf("payment gate calls = %v, want none before pure validation", gate.calls)
		}
		if groups.ensureDefault != 0 {
			t.Fatalf("pure validation ensured the default group %d times, want 0", groups.ensureDefault)
		}
		if images.lookups != 0 {
			t.Fatalf("pure validation looked up builds %d times, want 0", images.lookups)
		}
	})

	t.Run("an unknown template on a plain create meets no gate", func(t *testing.T) {
		svc, gate, _, _ := wired(t)
		_, err := svc.Create(callerCtx(), CreateRequest{Template: "nope"})
		if err == nil || !strings.Contains(err.Error(), "unknown template") {
			t.Fatalf("create naming an unknown template = %v, want the unknown-template refusal", err)
		}
		if len(gate.calls) != 0 {
			t.Fatalf("payment gate calls = %v, want none before pure validation", gate.calls)
		}
	})
}

// The snapshot sibling of the build cells above (#569's fix, applied to
// restoreSource): a malformed snapshotId or snapshotName is pure validation,
// so it answers before resolveGroup ensures the workspace's default group or
// loads a named one — a refused create changes nothing, and the malformed
// reference is never masked by a group answer.
func TestMalformedSnapshotCreateMeetsNoGroup(t *testing.T) {
	wired := func(t *testing.T) (*Service, *sandboxRejectingPaymentGate, *countingGroupStore) {
		t.Helper()
		svc, gate := gatedSandboxService(t)
		groups := &countingGroupStore{fakeGroupStore: &fakeGroupStore{}}
		svc.Groups = groups
		svc.Images = &Images{Store: &gateOrderImageStore{}}
		svc.Snapshots = &Snapshots{Store: fakeSnapshotLimitStore{}}
		return svc, gate, groups
	}

	t.Run("a malformed snapshot id ensures no group", func(t *testing.T) {
		svc, gate, groups := wired(t)
		_, err := svc.Create(callerCtx(), CreateRequest{
			Template: "base", SnapshotID: "not-a-snapshot-id",
		})
		if err == nil || !strings.Contains(err.Error(), "invalid snapshot ID") {
			t.Fatalf("create naming a malformed snapshot id = %v, want the invalid-id refusal", err)
		}
		if len(gate.calls) != 0 {
			t.Fatalf("payment gate calls = %v, want none before pure validation", gate.calls)
		}
		if groups.ensureDefault != 0 {
			t.Fatalf("pure validation ensured the default group %d times, want 0", groups.ensureDefault)
		}
	})

	t.Run("a malformed snapshot id meets no group lookup", func(t *testing.T) {
		svc, gate, groups := wired(t)
		_, err := svc.Create(callerCtx(), CreateRequest{
			Template: "base", SnapshotID: "not-a-snapshot-id", SandboxGroupID: "sbg-unknown",
		})
		if err == nil || !strings.Contains(err.Error(), "invalid snapshot ID") {
			t.Fatalf("create naming a malformed snapshot id and an unknown group = %v, want the invalid-id refusal, never the group answer", err)
		}
		if len(gate.calls) != 0 {
			t.Fatalf("payment gate calls = %v, want none before pure validation", gate.calls)
		}
		if groups.ensureDefault != 0 {
			t.Fatalf("pure validation ensured the default group %d times, want 0", groups.ensureDefault)
		}
	})

	t.Run("a malformed snapshot name ensures no group", func(t *testing.T) {
		svc, gate, groups := wired(t)
		_, err := svc.Create(callerCtx(), CreateRequest{
			Template: "base", SnapshotName: strings.Repeat("n", maxSnapshotName+1),
		})
		if err == nil || !strings.Contains(err.Error(), "snapshot name") {
			t.Fatalf("create naming a malformed snapshot name = %v, want the invalid-name refusal", err)
		}
		if len(gate.calls) != 0 {
			t.Fatalf("payment gate calls = %v, want none before pure validation", gate.calls)
		}
		if groups.ensureDefault != 0 {
			t.Fatalf("pure validation ensured the default group %d times, want 0", groups.ensureDefault)
		}
	})
}

// The snapshot sibling the malformed-reference cells above leave behind:
// restoreSource resolves (and, unnamed, ensures) the group before Create
// judges the request's other pure validation — plan, region, timeouts,
// policy, name, env, template — so a snapshot create carrying an invalid
// one ensured the default group and looked the snapshot up before refusing.
// Pure validation of what was sent answers first; what inheritance fills is
// judged again after it fills.
func TestSnapshotCreatePureValidationMeetsNoGroup(t *testing.T) {
	digest := "sha256:abc"
	snap := store.SandboxSnapshot{
		ID: ids.New(ids.SandboxSnapshot), WorkspaceID: "tea-a", SandboxGroupID: "grp-1",
		SourceSandboxID: "sbx-1", Status: store.SandboxSnapshotAvailable,
		Plan: string(PlanStarter), ImageDigest: &digest,
	}
	wired := func(t *testing.T) (*Service, *sandboxRejectingPaymentGate, *countingGroupStore) {
		t.Helper()
		svc, gate := gatedSandboxService(t)
		groups := &countingGroupStore{fakeGroupStore: &fakeGroupStore{}}
		svc.Groups = groups
		svc.Images = &Images{Store: &gateOrderImageStore{}, Registry: RegistryConfig{BaseURL: "https://registry.example.com"}}
		svc.Snapshots = &Snapshots{Store: &availableSnapshotStore{stubSnapshotStore: &stubSnapshotStore{}, snap: snap}}
		return svc, gate, groups
	}

	shortTimeout, negativeIdle := 30, -1
	for _, tc := range []struct {
		name string
		want string
		req  CreateRequest
	}{
		{"an invalid plan", "unknown sandbox plan", CreateRequest{Template: "base", SnapshotID: snap.ID, Plan: Plan("nope-plan")}},
		{"an invalid region", "region", CreateRequest{Template: "base", SnapshotID: snap.ID, Region: "bad region"}},
		{"an invalid timeout", "timeoutSeconds", CreateRequest{Template: "base", SnapshotID: snap.ID, TimeoutSeconds: &shortTimeout}},
		{"an invalid idle timeout", "idleTimeoutSeconds", CreateRequest{Template: "base", SnapshotID: snap.ID, IdleTimeoutSeconds: &negativeIdle}},
		{"an invalid network policy", "networkPolicy.type", CreateRequest{Template: "base", SnapshotID: snap.ID, NetworkPolicy: &NetworkPolicy{Type: "nope"}}},
		{"an invalid env value", "environment variable", CreateRequest{Template: "base", SnapshotID: snap.ID, Env: map[string]string{"GOOD_NAME": "bad\x00value"}}},
		{"a too-long name", "sandbox name", CreateRequest{Template: "base", SnapshotID: snap.ID, Name: strings.Repeat("n", maxSandboxName+1)}},
		{"an unknown template", "unknown template", CreateRequest{Template: "nope", SnapshotID: snap.ID}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, gate, groups := wired(t)
			_, err := svc.Create(callerCtx(), tc.req)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("snapshot create with %s = %v, want the %q refusal", tc.name, err, tc.want)
			}
			if len(gate.calls) != 0 {
				t.Fatalf("payment gate calls = %v, want none before pure validation", gate.calls)
			}
			if groups.ensureDefault != 0 {
				t.Fatalf("pure validation ensured the default group %d times, want 0", groups.ensureDefault)
			}
		})
	}
}

// missingSnapshotStore is a snapshot store holding nothing: every read
// answers not-found, so a gate-order cell can prove a refused lookup ensured
// no group on its way to the refusal.
type missingSnapshotStore struct{ *stubSnapshotStore }

func (*missingSnapshotStore) SandboxSnapshot(context.Context, string, string, string, time.Time) (store.SandboxSnapshot, error) {
	return store.SandboxSnapshot{}, store.ErrNotFound
}

func (*missingSnapshotStore) NewestAvailableSandboxSnapshot(context.Context, string, string, string, time.Time) (store.SandboxSnapshot, error) {
	return store.SandboxSnapshot{}, store.ErrNotFound
}

func (*missingSnapshotStore) SandboxSnapshots(context.Context, string, string, string, []string, time.Time) ([]store.SandboxSnapshot, error) {
	return nil, nil
}

// The lookup refusals the gate cells above leave behind: a create naming a
// snapshot or a build in the unnamed group resolves that group to look the
// name up, and resolving ensured the default group — so a create refused by
// the lookup itself (unknown snapshot, unknown build) changed something on
// its way out, exactly what #688 and #569 refused for the malformed and
// payment-refused spellings. The lookups resolve the group read-only; the
// default group is ensured only by admission, on the path that creates.
func TestRefusedSnapshotLookupEnsuresNoGroup(t *testing.T) {
	digest := "sha256:abc"
	snap := store.SandboxSnapshot{
		ID: ids.New(ids.SandboxSnapshot), WorkspaceID: "tea-a", SandboxGroupID: "grp-1",
		SourceSandboxID: "sbx-1", Status: store.SandboxSnapshotAvailable,
		Plan: string(PlanStarter), ImageDigest: &digest,
	}
	wired := func(t *testing.T, snapshots SnapshotStore) (*Service, *sandboxRejectingPaymentGate, *countingGroupStore) {
		t.Helper()
		svc, gate := gatedSandboxService(t)
		groups := &countingGroupStore{fakeGroupStore: &fakeGroupStore{
			defaultGroup: store.SandboxGroup{ID: ids.New(ids.SandboxGroup), WorkspaceID: "tea-a", Name: "Default", IsDefault: true},
		}}
		svc.Groups = groups
		svc.Images = &Images{Store: &gateOrderImageStore{}, Registry: RegistryConfig{BaseURL: "https://registry.example.com"}}
		svc.Snapshots = &Snapshots{Store: snapshots}
		return svc, gate, groups
	}

	t.Run("an unknown snapshot id ensures no group", func(t *testing.T) {
		svc, _, groups := wired(t, &missingSnapshotStore{stubSnapshotStore: &stubSnapshotStore{}})
		_, err := svc.Create(callerCtx(), CreateRequest{Template: "base", SnapshotID: ids.New(ids.SandboxSnapshot)})
		if core.ErrorStatus(err) != http.StatusNotFound || codeOf(err) != CodeSnapshotNotFound {
			t.Fatalf("create naming an unknown snapshot = %v, want %s", err, CodeSnapshotNotFound)
		}
		if groups.ensureDefault != 0 {
			t.Fatalf("refused create ensured the default group %d times, want 0", groups.ensureDefault)
		}
	})

	t.Run("an unknown snapshot name ensures no group", func(t *testing.T) {
		svc, _, groups := wired(t, &missingSnapshotStore{stubSnapshotStore: &stubSnapshotStore{}})
		_, err := svc.Create(callerCtx(), CreateRequest{Template: "base", SnapshotName: "nope"})
		if core.ErrorStatus(err) != http.StatusNotFound || codeOf(err) != CodeSnapshotNotFound {
			t.Fatalf("create naming an unknown snapshot name = %v, want %s", err, CodeSnapshotNotFound)
		}
		if groups.ensureDefault != 0 {
			t.Fatalf("refused create ensured the default group %d times, want 0", groups.ensureDefault)
		}
	})

	// The snapshot path keeps its order (capture authorization ahead of the
	// gates, above), but resolving its group to look the snapshot up is a
	// read: a payment-refused create from an available snapshot still
	// answers the payment refusal and ensures nothing.
	t.Run("a payment-refused snapshot create ensures no group", func(t *testing.T) {
		svc, gate, groups := wired(t, &availableSnapshotStore{stubSnapshotStore: &stubSnapshotStore{}, snap: snap})
		_, err := svc.Create(callerCtx(), CreateRequest{Template: "base", SnapshotID: snap.ID})
		if !errors.Is(err, core.ErrPaymentRequired) {
			t.Fatalf("payment-refused snapshot create = %v, want the payment refusal", err)
		}
		if len(gate.calls) != 1 {
			t.Fatalf("payment gate calls = %v, want exactly one", gate.calls)
		}
		if groups.ensureDefault != 0 {
			t.Fatalf("refused create ensured the default group %d times, want 0", groups.ensureDefault)
		}
	})
}

func TestRefusedBuildLookupEnsuresNoGroup(t *testing.T) {
	wired := func(t *testing.T) (*Service, *countingGroupStore) {
		t.Helper()
		svc := stubServer(t, func(w http.ResponseWriter, _ *http.Request) {
			t.Error("refused create reached OpenSandbox")
			w.WriteHeader(http.StatusTeapot)
		})
		groups := &countingGroupStore{fakeGroupStore: &fakeGroupStore{}}
		svc.Groups = groups
		svc.Images = &Images{Store: &gateOrderImageStore{}}
		return svc, groups
	}

	t.Run("an unknown build id ensures no group", func(t *testing.T) {
		svc, groups := wired(t)
		_, err := svc.Create(callerCtx(), CreateRequest{
			Template: "node", BuildID: "sbb-00000000000000000000",
		})
		if core.ErrorStatus(err) != http.StatusNotFound || codeOf(err) != CodeBuildNotFound {
			t.Fatalf("create naming an unknown build = %v, want %s", err, CodeBuildNotFound)
		}
		if groups.ensureDefault != 0 {
			t.Fatalf("refused create ensured the default group %d times, want 0", groups.ensureDefault)
		}
	})

	t.Run("an unknown build name ensures no group", func(t *testing.T) {
		svc, groups := wired(t)
		_, err := svc.Create(callerCtx(), CreateRequest{Template: "node", BuildName: "nope"})
		if core.ErrorStatus(err) != http.StatusNotFound || codeOf(err) != CodeBuildNotFound {
			t.Fatalf("create naming an unknown build name = %v, want %s", err, CodeBuildNotFound)
		}
		if groups.ensureDefault != 0 {
			t.Fatalf("refused create ensured the default group %d times, want 0", groups.ensureDefault)
		}
	})
}

// An import's sourceImage that does not parse, or that names the sandbox
// registry itself, is decided by the reference alone, so it answers before
// the billing gates an import takes (w22/160). A reference that parses meets
// the gate before any registry is asked for it.
func TestUnparseableSourceImageMeetsNoGate(t *testing.T) {
	wired := func(t *testing.T) (*Service, *sandboxRejectingPaymentGate, *gateOrderImageStore, string) {
		t.Helper()
		svc, gate := gatedSandboxService(t)
		group := store.SandboxGroup{ID: ids.New(ids.SandboxGroup), WorkspaceID: "tea-a", Name: "images"}
		svc.Groups = &fakeGroupStore{groups: map[string]store.SandboxGroup{group.ID: group}}
		images := &gateOrderImageStore{}
		// A registry that refuses every request: a gate-order cell that
		// reached it would fail on the registry, never on the gate.
		registry := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			t.Error("an import judged before its gate asked a registry")
			w.WriteHeader(http.StatusTeapot)
		}))
		t.Cleanup(registry.Close)
		svc.Images = &Images{Store: images, Registry: RegistryConfig{BaseURL: "https://sandbox-registry.example.com"}, SourceTransport: registry.Client().Transport}
		return svc, gate, images, group.ID
	}

	for _, tc := range []struct{ name, ref, want string }{
		{"a reference that does not parse", "Not An Image!", "is not an image reference"},
		{"a reference on the sandbox registry", "sandbox-registry.example.com/library/python:3.12", "in the sandbox registry itself"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, gate, images, groupID := wired(t)
			_, err := svc.ImportImage(callerCtx(), groupID, ImportImageRequest{Name: "py", SourceImage: tc.ref})
			if core.ErrorStatus(err) != http.StatusBadRequest || codeOf(err) != CodeSandboxImageInvalid || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("payment-refused import of %q = %v, want the %q refusal, never the payment refusal", tc.ref, err, tc.want)
			}
			if len(gate.calls) != 0 {
				t.Fatalf("payment gate calls = %v, want none before the reference is judged", gate.calls)
			}
			if images.lookups != 0 {
				t.Fatalf("a refused import looked up builds %d times, want 0", images.lookups)
			}
		})
	}

	t.Run("a reference that parses meets the gate, once", func(t *testing.T) {
		svc, gate, _, groupID := wired(t)
		_, err := svc.ImportImage(callerCtx(), groupID, ImportImageRequest{Name: "py", SourceImage: "docker.io/library/python:3.12"})
		if !errors.Is(err, core.ErrPaymentRequired) {
			t.Fatalf("payment-refused import of a well-formed reference = %v, want the payment refusal", err)
		}
		if len(gate.calls) != 1 {
			t.Fatalf("payment gate calls = %v, want exactly one", gate.calls)
		}
	})
}

// admissionGateService is a sandbox service whose OpenSandbox list is empty
// (slots are held through member leases, as countSlots counts them) and whose
// create answers a minimal echo, for cells that must reach admission through
// the real Create verb.
func admissionGateService(t *testing.T, groups *countingGroupStore) *Service {
	t.Helper()
	svc := stubServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/sandboxes":
			_, _ = w.Write([]byte(`[]`))
		case r.Method == http.MethodPost && r.URL.Path == "/sandboxes":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"os-1","metadata":{"bex.co/owner":"id-a"},"status":{"state":"Creating"}}`))
		default:
			t.Errorf("admission cell reached unexpected OpenSandbox %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusTeapot)
		}
	})
	svc.Templates = map[string]Template{"base": {Image: "alpine:3", CPU: "500m", Memory: "512Mi"}}
	svc.DefaultTemplate = "base"
	svc.DefaultPlan = PlanStarter
	svc.Groups = groups
	return svc
}

// The admission refusals the cells above leave behind (#709's still-open
// class): admission ensured the default group before it could refuse, so a
// create naming a group at its concurrency limit — or a resume held by the
// same limit, or a create at the workspace cap — answered 429 and left a new
// Default group behind in a workspace that had none. The default group is
// resolved read-only for the count and ensured only once admission has
// taken the slot, on the path that creates or resumes. Each refusal cell
// asserts its 429 code, so admission provably ran.
func TestRefusedAdmissionEnsuresNoDefaultGroup(t *testing.T) {
	leased := time.Now().Add(time.Hour)
	namedGroup := func(limit int) store.SandboxGroup {
		return store.SandboxGroup{
			ID: ids.New(ids.SandboxGroup), WorkspaceID: "tea-a",
			Name: "limited", ConcurrencyLimit: limit,
		}
	}

	t.Run("a create naming a group at its limit ensures no default group", func(t *testing.T) {
		named := namedGroup(1)
		groups := &countingGroupStore{fakeGroupStore: &fakeGroupStore{
			groups:  map[string]store.SandboxGroup{named.ID: named},
			members: map[string]store.SandboxGroupMember{"sbx-existing": {GroupID: named.ID, LeaseUntil: &leased}},
		}}
		svc := admissionGateService(t, groups)
		_, err := svc.Create(callerCtx(), CreateRequest{Template: "base", SandboxGroupID: named.ID})
		if core.ErrorStatus(err) != http.StatusTooManyRequests || codeOf(err) != CodeSandboxGroupConcurrencyLimit {
			t.Fatalf("create naming a group at its limit = %v, want 429 %s", err, CodeSandboxGroupConcurrencyLimit)
		}
		if groups.ensureDefault != 0 {
			t.Fatalf("refused create ensured the default group %d times, want 0", groups.ensureDefault)
		}
	})

	t.Run("a create at the workspace cap ensures no default group", func(t *testing.T) {
		named := namedGroup(100)
		groups := &countingGroupStore{fakeGroupStore: &fakeGroupStore{
			groups:  map[string]store.SandboxGroup{named.ID: named},
			members: map[string]store.SandboxGroupMember{"sbx-existing": {GroupID: named.ID, LeaseUntil: &leased}},
		}}
		svc := admissionGateService(t, groups)
		svc.MaxActive = 1
		_, err := svc.Create(callerCtx(), CreateRequest{Template: "base"})
		if core.ErrorStatus(err) != http.StatusTooManyRequests || codeOf(err) != CodeSandboxWorkspaceConcurrencyLimit {
			t.Fatalf("create at the workspace cap = %v, want 429 %s", err, CodeSandboxWorkspaceConcurrencyLimit)
		}
		if groups.ensureDefault != 0 {
			t.Fatalf("refused create ensured the default group %d times, want 0", groups.ensureDefault)
		}
	})

	t.Run("a resume held by a group's limit ensures no default group", func(t *testing.T) {
		named := namedGroup(1)
		groups := &countingGroupStore{fakeGroupStore: &fakeGroupStore{
			groups: map[string]store.SandboxGroup{named.ID: named},
			members: map[string]store.SandboxGroupMember{
				"os-paused":    {GroupID: named.ID},
				"sbx-existing": {GroupID: named.ID, LeaseUntil: &leased},
			},
		}}
		svc := admissionGateService(t, groups)
		_, _, err := svc.admitResume(callerCtx(), "", "tea-a", osSandbox{ID: "os-paused"})
		if core.ErrorStatus(err) != http.StatusTooManyRequests || codeOf(err) != CodeSandboxGroupConcurrencyLimit {
			t.Fatalf("resume held by a group's limit = %v, want 429 %s", err, CodeSandboxGroupConcurrencyLimit)
		}
		if groups.ensureDefault != 0 {
			t.Fatalf("refused resume ensured the default group %d times, want 0", groups.ensureDefault)
		}
	})

	// The admitted sibling: with room, admission still ensures the default
	// group exactly once, and the create binds to the named group.
	t.Run("an admitted create in a named group ensures the default once and binds there", func(t *testing.T) {
		named := namedGroup(100)
		def := store.SandboxGroup{ID: ids.New(ids.SandboxGroup), WorkspaceID: "tea-a", Name: "Default", IsDefault: true, ConcurrencyLimit: 100}
		groups := &countingGroupStore{fakeGroupStore: &fakeGroupStore{
			defaultGroup: def,
			groups:       map[string]store.SandboxGroup{named.ID: named, def.ID: def},
			members:      map[string]store.SandboxGroupMember{},
		}}
		svc := admissionGateService(t, groups)
		sb, err := svc.Create(callerCtx(), CreateRequest{Template: "base", SandboxGroupID: named.ID})
		if err != nil {
			t.Fatalf("create in a named group with room = %v, want admitted", err)
		}
		if groups.ensureDefault != 1 {
			t.Fatalf("admitted create ensured the default group %d times, want 1", groups.ensureDefault)
		}
		if got := groups.fakeGroupStore.members[sb.ID].GroupID; got != named.ID {
			t.Fatalf("admitted create bound to group %q, want the named group %q", got, named.ID)
		}
	})
}
