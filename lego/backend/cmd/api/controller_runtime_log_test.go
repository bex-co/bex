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

package main

import (
	"strings"
	"testing"
)

// w37/m1145: controller-runtime's lines in bex-api, its client's Kubernetes
// API warnings among them, print through bex-api's log, one line each, named.
func TestControllerRuntimeLinesPrintThroughBexAPIsLog(t *testing.T) {
	logged := captureLog(t)
	controllerRuntimeLogger().WithName("KubeAPIWarningLogger").Info("v1 Endpoints is deprecated in v1.33+", "code", 299)
	controllerRuntimeLogger().Error(nil, "watch ended")
	lines := strings.Split(strings.TrimSpace(logged.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("bex-api's log = %q, want two lines", logged.String())
	}
	for i, want := range []string{
		`controller-runtime: KubeAPIWarningLogger: "level"=0 "msg"="v1 Endpoints is deprecated in v1.33+" "code"=299`,
		`controller-runtime: "msg"="watch ended" "error"=null`,
	} {
		if !strings.HasSuffix(lines[i], want) {
			t.Errorf("line %d = %q, want it to end %q", i, lines[i], want)
		}
	}
}
