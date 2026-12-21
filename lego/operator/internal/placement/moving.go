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

package placement

import (
	"strings"
	"time"
)

// MovingFromAnnotation, on a disk service's Deployment, is drain-guard's
// notice to the operator that the node its instance runs on is about to be
// drained (w9/m1194). Its value is MovingFrom's. The operator answers by
// pulling the instance's images onto the node the instance will move to, and
// drain-guard drains once that pull has ended.
const MovingFromAnnotation = "drain-guard.bex.co/moving-from"

// MovingFrom is the notice that node is about to be drained, given at.
func MovingFrom(node string, at time.Time) string {
	return node + "/" + at.UTC().Format(time.RFC3339)
}

// ReadMovingFrom reads the notice in annotations: the node, and when it was
// given. node is "" when there is none or it does not parse.
func ReadMovingFrom(annotations map[string]string) (node string, at time.Time) {
	node, given, _ := strings.Cut(annotations[MovingFromAnnotation], "/")
	at, err := time.Parse(time.RFC3339, given)
	if err != nil {
		return "", time.Time{}
	}
	return node, at
}
