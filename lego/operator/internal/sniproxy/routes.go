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

package sniproxy

import (
	"context"
	"strings"
	"sync"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/manager"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
)

// Hostname is a DNS name as both routers compare it: lower case, with no
// trailing dot. Each router passes its configured domain and every
// ClientHello's SNI through it, so every casing of the domain routes the same
// clients: a cased BEX_KV_DOMAIN once dropped every Key Value client before its
// handshake, because only the Postgres router lowercased its domain (#226).
func Hostname(name string) string {
	return strings.ToLower(strings.TrimSuffix(name, "."))
}

// Router is a proxy's routing table, which its Watcher keeps.
type Router[PT client.Object] interface {
	// Set applies one resource. A public one gets its routes; one that is
	// not, or whose allow list does not parse, loses them, and Set returns
	// why a malformed one was refused.
	Set(PT) error
	// Delete drops the routes of a resource that is gone.
	Delete(name string)
	// Healthy reports whether no resource is held refused as malformed.
	Healthy() bool
}

// RouteHealth is a router's record of the resources it refused as malformed
// and left unrouted. A proxy reports itself unhealthy while it holds any, and
// stays Ready: one tenant's resource must not hold every node's pod unready.
// The zero value is ready to use.
type RouteHealth struct {
	mu      sync.Mutex
	invalid map[string]bool
}

// Record notes how applying name's resource ended, err marking it malformed
// and nil clearing it, and returns err.
func (h *RouteHealth) Record(name string, err error) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if err == nil {
		delete(h.invalid, name)
		return nil
	}
	if h.invalid == nil {
		h.invalid = map[string]bool{}
	}
	h.invalid[name] = true
	return err
}

// Forget clears name, whose resource is gone.
func (h *RouteHealth) Forget(name string) { _ = h.Record(name, nil) }

// Healthy reports whether no resource is held malformed.
func (h *RouteHealth) Healthy() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.invalid) == 0
}

// Watcher keeps a proxy's Router in step with the resources of its kind, in
// every namespace. It only reads.
type Watcher[T any, PT interface {
	*T
	client.Object
}] struct {
	client.Client
	Router Router[PT]
	// Meter publishes the Router's health, and Loaded each resource applied.
	Meter  *ByteMeter
	Loaded *Loaded
}

func (w *Watcher[T, PT]) Reconcile(ctx context.Context, req reconcile.Request) (reconcile.Result, error) {
	obj := PT(new(T))
	err := w.Get(ctx, req.NamespacedName, obj)
	switch {
	case apierrors.IsNotFound(err):
		w.Router.Delete(req.Name)
		err = nil
	case err != nil:
		return reconcile.Result{}, err
	case !obj.GetDeletionTimestamp().IsZero():
		w.Router.Delete(obj.GetName())
	default:
		err = w.Router.Set(obj)
	}
	// Health is published on every path: a deletion clears its resource's
	// malformed mark, and the Key Value watcher's early return on deletion
	// once left its gauge at 0 after the last malformed store was deleted
	// (w1/m76/t006).
	w.Meter.SetHealthy(w.Router.Healthy())
	// A malformed allow list leaves its resource unrouted, and that counts as
	// applied: one tenant's resource must not hold every node's new pod
	// unready.
	w.Loaded.Applied(req.NamespacedName)
	return reconcile.Result{}, err
}

// Watch sets up a Watcher of T on mgr that keeps router and publishes its
// health on meter, and returns where it reports each resource it applies.
func Watch[T any, PT interface {
	*T
	client.Object
}](mgr manager.Manager, router Router[PT], meter *ByteMeter) (*Loaded, error) {
	loaded := &Loaded{}
	watcher := &Watcher[T, PT]{Client: mgr.GetClient(), Router: router, Meter: meter, Loaded: loaded}
	if err := builder.ControllerManagedBy(mgr).For(PT(new(T))).Complete(watcher); err != nil {
		return nil, err
	}
	return loaded, nil
}
