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
	"strconv"
	"strings"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// AnnotationRestartFreeGeneration names the generation a restart-free write
// (a rename, an allow-list or external-access change that restarts nothing)
// lands at, or a run of them ("5-7"), so the datastore status does not read
// config_restart while the operator catches up. Stamped and read by bex-api on
// Database and KeyValue CRs; both datastore services alias this instead of
// hand-writing the key.
const AnnotationRestartFreeGeneration = "app.bex.co/restart-free-generation"

// MarkRestartFree records on a datastore whose spec is about to be written that
// the write restarts nothing. It lands at the next generation, and joins the
// restart-free ones right before it: a move to another environment is two such
// writes, and the operator may have seen neither (w34-routine/638). A write
// that leaves the spec alone adds no generation, so it must not be marked: the
// mark would hide the next one that does restart. An App has no such status.
func MarkRestartFree(datastore client.Object) {
	if _, ok := datastore.(*appv1alpha1.App); ok {
		return
	}
	next := datastore.GetGeneration() + 1
	mark := strconv.FormatInt(next, 10)
	if first, last, ok := restartFreeRun(datastore); ok && last == next-1 {
		mark = strconv.FormatInt(first, 10) + "-" + mark
	}
	annotations := datastore.GetAnnotations()
	if annotations == nil {
		annotations = map[string]string{}
	}
	annotations[AnnotationRestartFreeGeneration] = mark
	datastore.SetAnnotations(annotations)
}

// RestartFreePending reports whether a datastore whose phase is Ready served
// all of its generations but the last ones, which restart nothing.
func RestartFreePending(datastore client.Object, conditions []metav1.Condition) bool {
	first, last, ok := restartFreeRun(datastore)
	return ok && last == datastore.GetGeneration() && DatastoreReadyStatus(conditions, first-1) == DatastoreAvailable
}

// restartFreeRun is the run of generations datastore's mark names.
func restartFreeRun(datastore client.Object) (first, last int64, ok bool) {
	from, to, run := strings.Cut(datastore.GetAnnotations()[AnnotationRestartFreeGeneration], "-")
	if !run {
		to = from
	}
	first, errFirst := strconv.ParseInt(from, 10, 64)
	last, errLast := strconv.ParseInt(to, 10, 64)
	return first, last, errFirst == nil && errLast == nil
}
