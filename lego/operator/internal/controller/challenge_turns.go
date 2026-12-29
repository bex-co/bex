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
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
)

// +kubebuilder:rbac:groups=acme.cert-manager.io,resources=challenges,verbs=list;watch;delete

const (
	// challengeTurn is how long cert-manager works on a challenge before it can
	// lose its slot to one that waits. One that passes needs seconds.
	challengeTurn = 15 * time.Minute
	// challengeTurnsInterval is how often turns are given. cert-manager fills
	// free slots every second, so a challenge older than this that is not being
	// worked on is waiting for a slot.
	challengeTurnsInterval = time.Minute
)

// ChallengeTurns has ACME challenges take turns (docs/ADR005 § Projection and
// certificates). cert-manager works on a fixed number at once in the whole
// cluster, HTTP-01 and DNS-01 alike (maxConcurrentChallenges,
// deploy/gitops/base/cert-manager.yaml), oldest first, and on each until it is
// final. While others wait for a slot, this deletes the workspace challenges
// that have been worked on longest, no more than wait. cert-manager makes a
// deleted challenge again for the Order that needs it, behind the ones that
// wait. Its Certificate, Secret, Ingress and domain stay as they are.
type ChallengeTurns struct {
	// Client is the manager's cached client.
	Client client.Client

	// since is when this process first saw each challenge being worked on, by
	// UID. The creation time would count the wait for a slot too.
	since map[types.UID]time.Time
}

func (t *ChallengeTurns) NeedLeaderElection() bool { return true }

func (t *ChallengeTurns) Start(ctx context.Context) error {
	ctx = logf.IntoContext(ctx, logf.FromContext(ctx).WithName("challenge-turns"))
	ticker := time.NewTicker(challengeTurnsInterval)
	defer ticker.Stop()
	for {
		if err := t.pass(ctx, time.Now()); err != nil && ctx.Err() == nil {
			logf.FromContext(ctx).Error(err, "giving ACME challenges their turns; retrying next pass")
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

func (t *ChallengeTurns) pass(ctx context.Context, now time.Time) error {
	list := &unstructured.UnstructuredList{}
	list.SetGroupVersionKind(acmeChallengeGVK.GroupVersion().WithKind(acmeChallengeGVK.Kind + "List"))
	if err := t.Client.List(ctx, list); meta.IsNoMatchError(err) {
		return nil // no cert-manager
	} else if err != nil {
		return fmt.Errorf("list Challenges: %w", err)
	}
	var failures []error
	for _, challenge := range t.over(list.Items, now) {
		uid, version := challenge.GetUID(), challenge.GetResourceVersion()
		// Only as it was read: one that has since passed or been made again
		// keeps its slot.
		err := t.Client.Delete(ctx, &challenge, client.Preconditions{UID: &uid, ResourceVersion: &version})
		switch {
		case err == nil:
			logf.FromContext(ctx).Info("an ACME challenge gave its slot to one that waits",
				"challenge", client.ObjectKeyFromObject(&challenge), "workedOnFor", now.Sub(t.since[uid]).Round(time.Second).String())
		case !apierrors.IsNotFound(err) && !apierrors.IsConflict(err):
			failures = append(failures, fmt.Errorf("delete Challenge %s/%s: %w", challenge.GetNamespace(), challenge.GetName(), err))
		}
	}
	return errors.Join(failures...)
}

// over picks the challenges whose turn is over, longest worked on first, and
// remembers which are being worked on. It reads slots as cert-manager's
// scheduler does (acmechallenges/scheduler, v1.20): status.processing holds
// one, and a challenge waits for none while another for its name and type is
// being worked on.
func (t *ChallengeTurns) over(challenges []unstructured.Unstructured, now time.Time) []unstructured.Unstructured {
	type subject struct{ dnsName, kind string }
	since := make(map[types.UID]time.Time)
	inProgress, waiting := map[subject]bool{}, map[subject]bool{}
	var ended []unstructured.Unstructured
	leaving := 0
	for _, challenge := range challenges {
		var of subject
		of.dnsName, _, _ = unstructured.NestedString(challenge.Object, "spec", "dnsName")
		of.kind, _, _ = unstructured.NestedString(challenge.Object, "spec", "type")
		processing, _, _ := unstructured.NestedBool(challenge.Object, "status", "processing")
		deleted := challenge.GetDeletionTimestamp()
		switch {
		case processing:
			uid := challenge.GetUID()
			first, seen := t.since[uid]
			if !seen {
				first = now
			}
			since[uid] = first
			inProgress[of] = true
			switch {
			case deleted != nil:
				// Its slot is about to be free, unless its cleanup is stuck.
				if now.Sub(deleted.Time) < challengeTurn {
					leaving++
				}
			case !challengeFinal(challenge) && now.Sub(first) >= challengeTurn && backupWorkspaceName.MatchString(challenge.GetNamespace()):
				ended = append(ended, challenge)
			}
		case deleted == nil && !challengeFinal(challenge) && now.Sub(challenge.GetCreationTimestamp().Time) >= challengeTurnsInterval:
			waiting[of] = true
		}
	}
	t.since = since
	for of := range inProgress {
		delete(waiting, of)
	}
	slices.SortStableFunc(ended, func(a, b unstructured.Unstructured) int {
		return cmp.Or(
			since[a.GetUID()].Compare(since[b.GetUID()]),
			a.GetCreationTimestamp().Compare(b.GetCreationTimestamp().Time),
		)
	})
	return ended[:min(len(ended), max(len(waiting)-leaving, 0))]
}

// challengeFinal reports whether cert-manager is done with a challenge.
func challengeFinal(challenge unstructured.Unstructured) bool {
	state, _, _ := unstructured.NestedString(challenge.Object, "status", "state")
	return slices.Contains([]string{"valid", "invalid", "expired", "errored"}, state)
}
