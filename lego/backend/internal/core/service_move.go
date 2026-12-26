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
	"strings"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// AnnotServiceMove marks an App that a Blueprint sync moves between two
// environments, "<from>/<to>" with "" for none. The sync writes the App, whose
// new place goes with its new settings, and the service's row one after the
// other. While each holds a different one of the two, the App stays as the sync
// wrote it, and only a sync, or another move of the service, ends that.
const AnnotServiceMove = "app.bex.co/service-move"

// MarkServiceMove marks a as moving between two environments, or as not moving
// when they are the same.
func MarkServiceMove(a *appv1alpha1.App, from, to string) {
	if from == to {
		EndServiceMove(a)
		return
	}
	if a.Annotations == nil {
		a.Annotations = map[string]string{}
	}
	a.Annotations[AnnotServiceMove] = from + "/" + to
}

// ServiceMoveOpen reports whether a's sync has written only one of its App and
// its row, which is in rowEnvironment: the App is not to be brought to the row.
func ServiceMoveOpen(a *appv1alpha1.App, rowEnvironment string) bool {
	from, to, marked := strings.Cut(a.Annotations[AnnotServiceMove], "/")
	at := a.Labels[LabelEnvironment]
	return marked && (at == from && rowEnvironment == to || at == to && rowEnvironment == from)
}

// ServiceMoveOver reports whether a, whose row is in rowEnvironment as it is
// itself, still carries the mark of a move that took it there or that another
// has overtaken. Where the move starts from, it may be about to begin.
func ServiceMoveOver(a *appv1alpha1.App, rowEnvironment string) bool {
	from, _, marked := strings.Cut(a.Annotations[AnnotServiceMove], "/")
	return marked && a.Labels[LabelEnvironment] == rowEnvironment && rowEnvironment != from
}

// EndServiceMove takes the mark off a, and reports whether it had one.
func EndServiceMove(a *appv1alpha1.App) bool {
	_, marked := a.Annotations[AnnotServiceMove]
	delete(a.Annotations, AnnotServiceMove)
	return marked
}

type servicePlacementKey struct{}

type servicePlacement struct{ serviceID, environmentID string }

// WithServicePlacement says where the caller is moving a service, for the
// guards that would judge it by its row, which the move writes last.
func WithServicePlacement(ctx context.Context, serviceID, environmentID string) context.Context {
	return context.WithValue(ctx, servicePlacementKey{}, servicePlacement{serviceID, environmentID})
}

// ServicePlacement is the environment WithServicePlacement named for serviceID.
func ServicePlacement(ctx context.Context, serviceID string) (environmentID string, ok bool) {
	p, _ := ctx.Value(servicePlacementKey{}).(servicePlacement)
	return p.environmentID, serviceID != "" && p.serviceID == serviceID
}
