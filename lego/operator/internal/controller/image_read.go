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

package controller

import (
	"context"
	"errors"
	"fmt"
	"runtime/debug"
	"sync"

	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// imageRead is one read of an App's image from its registry, run off the
// reconcile worker. answer and err are set before done closes.
type imageRead[T any] struct {
	uid             types.UID
	image, revision string
	stop            context.CancelFunc
	done            chan struct{}
	answer          T
	err             error
}

func (read *imageRead[T]) running() bool {
	select {
	case <-read.done:
		return false
	default:
		return true
	}
}

// imageReadOf is app's read of image for its current release in reads, running
// or ended, or nil. A read of another image, release or App of that name is
// dropped.
func imageReadOf[T any](reads *sync.Map, app *appv1alpha1.App, image string) *imageRead[T] {
	key := client.ObjectKeyFromObject(app)
	v, ok := reads.Load(key)
	if !ok {
		return nil
	}
	read := v.(*imageRead[T])
	if read.uid != app.UID || read.image != image || read.revision != releaseRevision(app) {
		dropImageRead[T](reads, key)
		return nil
	}
	return read
}

// dropImageRead forgets an App's read in reads, stopping it if it still runs.
func dropImageRead[T any](reads *sync.Map, app client.ObjectKey) {
	if v, ok := reads.LoadAndDelete(app); ok {
		v.(*imageRead[T]).stop()
	}
}

// startImageRead runs ask in the background, keeps it in reads as app's read of
// image, and wakes app when it ends.
func startImageRead[T any](ctx context.Context, r *AppReconciler, reads *sync.Map, app *appv1alpha1.App, image string, ask func(context.Context) (T, error)) {
	ctx, stop := context.WithCancel(context.WithoutCancel(ctx))
	read := &imageRead[T]{uid: app.UID, image: image, revision: releaseRevision(app), stop: stop, done: make(chan struct{})}
	key := client.ObjectKeyFromObject(app)
	reads.Store(key, read)
	go func() {
		defer stop()
		read.answer, read.err = guardedImageRead(ctx, ask)
		close(read.done) // before the wake, so the woken pass finds the answer
		r.wakeApp(key)
	}()
}

// guardedImageRead is ask with a panic as its error (imageReadPanicked).
func guardedImageRead[T any](ctx context.Context, ask func(context.Context) (T, error)) (answer T, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = imageReadPanicked(ctx, p)
		}
	}()
	return ask(ctx)
}

// imageReadPanicked logs p, what a read off the worker panicked with, and
// returns the read's error. That panic is outside the controller's own recovery
// and would end the manager.
func imageReadPanicked(ctx context.Context, p any) error {
	logf.FromContext(ctx).Error(fmt.Errorf("%v", p), "image read panicked", "stack", string(debug.Stack()))
	return errors.New("an internal error stopped the read of the image")
}
