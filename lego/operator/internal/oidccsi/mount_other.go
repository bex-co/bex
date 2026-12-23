//go:build !linux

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

package oidccsi

import "errors"

// The driver's image is Linux. Elsewhere (a developer's laptop running the
// unit tests, which use a fake mounter) nothing mounts.
var errUnsupported = errors.New("the Managed OIDC CSI driver needs Linux")

type systemMounter struct{}

func (systemMounter) Mount(string, string) error     { return errUnsupported }
func (systemMounter) Unmount(string) error           { return errUnsupported }
func (systemMounter) IsMounted(string) (bool, error) { return false, errUnsupported }
func RequireTmpfs(string) error                      { return errUnsupported }
