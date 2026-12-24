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
	"log"

	"github.com/go-logr/logr"
	"github.com/go-logr/logr/funcr"
)

// controllerRuntimeLogger is controller-runtime's logger in bex-api: the lines
// the library writes, its client's Kubernetes API warnings among them, print
// through bex-api's own log, one line each. With no logger set, the first such
// line printed a stack dump 30 s after startup and every line after it was
// dropped (w37/m1145).
func controllerRuntimeLogger() logr.Logger {
	return funcr.New(func(prefix, args string) {
		if prefix != "" {
			args = prefix + ": " + args
		}
		log.Print("controller-runtime: " + args)
	}, funcr.Options{})
}
