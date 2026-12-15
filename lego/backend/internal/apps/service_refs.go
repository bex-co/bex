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

package apps

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/rollout"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const (
	// Legacy records are inert. Disconnect still removes them.
	serviceRefsAnnotation = "app.bex.co/service-refs"
	serviceRefsLabel      = "app.bex.co/has-service-refs"

	initialPortsAnnotation = "app.bex.co/pending-first-ports"
	initialPortsLabel      = "app.bex.co/awaiting-first-ports"
)

// A newly created image may not yet have served a port. Only a literal
// seeded with the default for that reason can need a one-time correction.
type initialPort struct {
	Key      string    `json:"key"`
	Target   string    `json:"target"`
	UID      types.UID `json:"uid"`
	Property string    `json:"property"`
}

func encodeInitialPorts(refs []initialPort) string {
	if len(refs) == 0 {
		return ""
	}
	b, _ := json.Marshal(refs) // all fields are strings
	return string(b)
}

func setInitialPorts(a *appv1alpha1.App, value string) {
	if value == "" {
		delete(a.Annotations, initialPortsAnnotation)
		delete(a.Labels, initialPortsLabel)
		return
	}
	metav1.SetMetaDataAnnotation(&a.ObjectMeta, initialPortsAnnotation, value)
	metav1.SetMetaDataLabel(&a.ObjectMeta, initialPortsLabel, "true")
}

// Once both apply passes have resolved forward references, remember only
// targets awaiting their first serving port. A sync dropping a reference
// also cancels its outstanding discovery.
func (s *Service) recordInitialPorts(ctx context.Context, st parsedStack, serviceApps map[string]*appv1alpha1.App, lookup func(string) *appv1alpha1.App) error {
	for i := range st.services {
		svc := &st.services[i]
		applied := serviceApps[svc.req.Name]
		if applied == nil {
			continue
		}
		var refs []initialPort
		for _, ref := range svc.hostRefs {
			if !ref.carriesPort() {
				continue
			}
			target := lookup(ref.target)
			if target == nil {
				return fmt.Errorf("blueprint apply: service %q: fromService target %q does not exist", svc.req.Name, ref.target)
			}
			if _, pending := serviceRefPort(target); pending {
				refs = append(refs, initialPort{Key: ref.key, Target: target.Name, UID: target.UID, Property: ref.property})
			}
		}
		want := encodeInitialPorts(refs)
		_, labeled := applied.Labels[initialPortsLabel]
		if applied.Annotations[initialPortsAnnotation] == want && labeled == (want != "") {
			continue
		}
		if err := requireDeployAuthority(ctx, s); err != nil {
			return err
		}
		if err := rollout.PatchAppLocked(ctx, s.Client, applied.DeepCopy(), func(a *appv1alpha1.App) error {
			setInitialPorts(a, want)
			return nil
		}); err != nil {
			return fmt.Errorf("blueprint apply: recording %q's pending ports: %w", svc.req.Name, err)
		}
	}
	return nil
}

// InitialServicePorts finishes first provisioning for image targets whose
// primary port was unknown at apply. Settled consumers never enter the scan.
type InitialServicePorts struct{ Svc *Service }

func (p *InitialServicePorts) Run(ctx context.Context) {
	if p == nil || p.Svc == nil || p.Svc.Client == nil {
		return
	}
	core.Poll(ctx, "initial service ports", 20*time.Second, p.tick)
}

func (p *InitialServicePorts) tick(ctx context.Context) error {
	var consumers appv1alpha1.AppList
	if err := p.Svc.Client.List(ctx, &consumers, client.HasLabels{initialPortsLabel}); err != nil {
		return err
	}
	type result struct {
		target *appv1alpha1.App
		err    error
	}
	consumers.Items = core.ServiceApps(consumers.Items)
	cache := make(map[client.ObjectKey]result, len(consumers.Items))
	for i := range consumers.Items {
		a := &consumers.Items[i]
		cache[client.ObjectKeyFromObject(a)] = result{target: a}
	}
	lookup := func(key client.ObjectKey) (*appv1alpha1.App, error) {
		if got, ok := cache[key]; ok {
			return got.target, got.err
		}
		target := &appv1alpha1.App{}
		err := p.Svc.Client.Get(ctx, key, target)
		if apierrors.IsNotFound(err) {
			target, err = nil, nil
		}
		cache[key] = result{target, err}
		return target, err
	}
	for i := range consumers.Items {
		consumer := &consumers.Items[i]
		if ctx.Err() != nil {
			return nil
		}
		if consumer.DeletionTimestamp != nil {
			continue
		}
		if err := p.finish(ctx, consumer, lookup); err != nil {
			log.Printf("initial service ports: %s/%s: %v", consumer.Namespace, consumer.Name, err)
		}
	}
	return nil
}

var errInitialPortsChanged = errors.New("initial port discovery superseded")

func (p *InitialServicePorts) finish(ctx context.Context, consumer *appv1alpha1.App, lookup func(client.ObjectKey) (*appv1alpha1.App, error)) error {
	raw := consumer.Annotations[initialPortsAnnotation]
	var refs []initialPort
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &refs); err != nil {
			return err
		}
	}
	var pending []initialPort
	type correction struct{ seeded, serving string }
	ready := map[string]correction{}
	for _, ref := range refs {
		target, err := lookup(client.ObjectKey{Namespace: consumer.Namespace, Name: ref.Target})
		if err != nil {
			return err
		}
		if target == nil || target.UID != ref.UID || target.DeletionTimestamp != nil || !target.Spec.HasImagePorts() {
			continue
		}
		// PORT from a linked group can appear before the image serves.
		// Only promotion completes a discovery already in progress.
		if target.Status.ServingNetwork == nil {
			pending = append(pending, ref)
			continue
		}
		host := hostRef{property: ref.Property}
		ready[ref.Key] = correction{
			seeded:  host.addressValue(target, appv1alpha1.DefaultPort),
			serving: host.addressValue(target, target.Status.ServingNetwork.PrimaryPort),
		}
	}
	if len(pending) > 0 && len(pending) == len(refs) {
		return nil
	}
	// Consume the marker in the same locked patch as both literals, even
	// when the first promotion confirmed the default. A concurrent sync,
	// disconnect or second replica takes precedence on a conflict.
	err := p.Svc.rollouts().PatchLocked(ctx, p.Svc.Client, consumer, store.TriggerConfigChange, func(a *appv1alpha1.App) error {
		if a.Annotations[initialPortsAnnotation] != raw {
			return errInitialPortsChanged
		}
		setInitialPorts(a, encodeInitialPorts(pending))
		changed := false
		for i, e := range a.Spec.Env {
			if fix, ok := ready[e.Name]; ok && e.ValueFrom == nil && e.Value == fix.seeded && e.Value != fix.serving {
				a.Spec.Env[i].Value = fix.serving
				changed = true
			}
		}
		if changed {
			resourcemeta.Touch(a, p.Svc.Now())
		}
		return nil
	})
	if errors.Is(err, errInitialPortsChanged) {
		return nil
	}
	return err
}
