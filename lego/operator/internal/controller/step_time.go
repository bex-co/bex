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

import "time"

// stepTime is how status records when a build, a pre-deploy plane step or a
// release began or ended (status.buildRun, status.preDeploy,
// status.initialDeployHook, status.releaseStart), which bex-api dates their
// events by: UTC, to the microsecond, trailing zeros trimmed, the digits
// Render's build_* and pre_deploy_* events read (…T04:20:07.5311Z, read live
// 2026-12-29, w37/069). A time Kubernetes keeps to the whole second reads
// none, as every such time did before.
func stepTime(t time.Time) string {
	return t.UTC().Truncate(time.Microsecond).Format(time.RFC3339Nano)
}

// endReportLag is how long after the second Kubernetes recorded a step's end
// in the operator may still be reading that end as it is reported. The
// kubelet relists a pod's containers each second, and reports a container's
// end about a second after it (w37/m1147).
const endReportLag = 2 * time.Second

// stepEnd is when a step that began at start ended, from end, its end as
// Kubernetes keeps it (a container's or a Job's, to the whole second), and
// seen, the operator's clock when it read that end. An end read as it was
// reported, within endReportLag of end's second, is dated by the read, to the
// microsecond (w37/069). One first read later (a late pass, a restarted
// manager) keeps Kubernetes' whole second rather than the read's (w6/m123),
// but never a second's start before start: the operator's clock dated start
// later in that same second, and no step ends before it began.
func stepEnd(end, seen, start time.Time) time.Time {
	second := end.Truncate(time.Second)
	switch {
	case !seen.Before(end) && seen.Before(second.Add(time.Second+endReportLag)):
		return seen
	case end.Before(start) && start.Truncate(time.Second).Equal(second):
		return start
	}
	return end
}
