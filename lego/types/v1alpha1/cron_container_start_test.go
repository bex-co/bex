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

package v1alpha1

import "testing"

func TestCronRunEffectiveStartedAt(t *testing.T) {
	const (
		jobStart       = "2026-12-13T10:00:00Z"
		containerStart = "2026-12-13T10:03:00Z"
	)
	cases := []struct {
		name        string
		run         CronRun
		wantTracked bool
		wantStart   string
	}{
		{
			name:        "waited for node then started container",
			run:         CronRun{StartedAt: jobStart, ContainerStartedAt: containerStart, ContainerStartTracked: true},
			wantTracked: true,
			wantStart:   containerStart,
		},
		{
			name:        "container started even without explicit tracked bit",
			run:         CronRun{StartedAt: jobStart, ContainerStartedAt: containerStart},
			wantTracked: true,
			wantStart:   containerStart,
		},
		{
			name:        "waiting for node or image pull stays empty",
			run:         CronRun{StartedAt: jobStart, ContainerStartTracked: true, Status: CronRunRunning},
			wantTracked: true,
			wantStart:   "",
		},
		{
			name:        "image pull failure never falls back to job start",
			run:         CronRun{StartedAt: jobStart, Status: CronRunFailed, FailureReason: CronRunReasonImagePullFailed},
			wantTracked: true,
			wantStart:   "",
		},
		{
			name:        "historical pre-m934 run falls back to job start",
			run:         CronRun{StartedAt: jobStart, Status: CronRunSucceeded},
			wantTracked: false,
			wantStart:   jobStart,
		},
		{
			name:        "canceled before job start has no start",
			run:         CronRun{Status: CronRunCanceled},
			wantTracked: false,
			wantStart:   "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.run.TracksContainerStart(); got != tc.wantTracked {
				t.Errorf("TracksContainerStart() = %v, want %v", got, tc.wantTracked)
			}
			if got := tc.run.EffectiveStartedAt(); got != tc.wantStart {
				t.Errorf("EffectiveStartedAt() = %q, want %q", got, tc.wantStart)
			}
		})
	}
}
