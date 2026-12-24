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

package core

import (
	"context"
	"sync"

	"golang.org/x/sync/singleflight"
	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// AppLookups lets reads that name a service by its srv- id at the same moment
// share one List of Apps (w22/m1222/t004). AuthorizeApp finds the id with a
// cluster-wide List by label through bex-api's uncached client, and a Metrics
// page sends its 12 chart reads within a few milliseconds: on production each
// List took 11 to 14 ms alone and up to 163 ms in that burst, for the same id
// every time. A read joins a List of its id already in flight instead of
// sending its own, so it sees the App as of at most one List before it
// arrived, which is how old an unshared read's answer can be by the time it
// returns.
//
// A read that authorizes its service twice, once for the resource it names
// and once for the series it reads, lists it once (w22/m1223/t001): every
// lookup of an id after the read's first takes what the first found. Nothing
// outlives the read, and nothing else is shared: each lookup still runs its
// own authorization check and audit row, and still answers as not found once a
// delete is accepted (NotFoundIfDeleting runs on its own copy of the App).
//
// The zero value is ready to use. The owner of the reads keeps one for its
// lifetime and never copies it.
type AppLookups struct {
	inFlight singleflight.Group
}

type appLookupsKey struct{}

// readLookups is one read's mark: the Lists it shares, and what its own
// lookups have found so far, by id.
type readLookups struct {
	shared *AppLookups
	mu     sync.Mutex
	found  map[string]*appv1alpha1.AppList
}

// WithAppLookups marks ctx as one read whose lookups of a srv- id go through
// l. A read marks its context once, before it authorizes anything, and a
// context already marked for l is returned as it is, so the read's later
// lookups find what its first found. Only read verbs mark their context: a
// write keeps a List of its own.
func WithAppLookups(ctx context.Context, l *AppLookups) context.Context {
	if read, _ := ctx.Value(appLookupsKey{}).(*readLookups); read != nil && read.shared == l {
		return ctx
	}
	return context.WithValue(ctx, appLookupsKey{}, &readLookups{shared: l})
}

// listAppsByID lists the Apps carrying the public id, in every namespace,
// through the lookups ctx carries when it carries any.
func (b *Base) listAppsByID(ctx context.Context, id string, list *appv1alpha1.AppList) error {
	read, _ := ctx.Value(appLookupsKey{}).(*readLookups)
	if read == nil {
		return b.Client.List(ctx, list, client.MatchingLabels{LabelAppID: id})
	}
	found, err := read.find(ctx, id, func(ctx context.Context) (*appv1alpha1.AppList, error) {
		var found appv1alpha1.AppList
		err := b.Client.List(ctx, &found, client.MatchingLabels{LabelAppID: id})
		return &found, err
	})
	if err != nil {
		return err
	}
	// Every reader gets its own copy: the caller reorders and filters it.
	found.DeepCopyInto(list)
	return nil
}

// find is what the read's first lookup of id found, or, before it has one,
// the List of id in flight, joined or sent. A failed List is not kept.
func (r *readLookups) find(ctx context.Context, id string, list func(context.Context) (*appv1alpha1.AppList, error)) (*appv1alpha1.AppList, error) {
	r.mu.Lock()
	found, ok := r.found[id]
	r.mu.Unlock()
	if ok {
		return found, nil
	}
	found, err := SingleFlight(ctx, &r.shared.inFlight, id, list)
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.found == nil {
		r.found = map[string]*appv1alpha1.AppList{}
	}
	r.found[id] = found
	return found, nil
}
