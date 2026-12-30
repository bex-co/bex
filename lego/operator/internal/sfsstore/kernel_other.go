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

package sfsstore

import "errors"

// errNoXFS is every answer off Linux, where XFS project quotas do not exist.
var errNoXFS = errors.New("XFS project quotas need Linux; run with --quota=none")

// XFS is the Linux Kernel; off Linux OpenXFS always fails, so the package (and
// its unit tests, which use a fake) still build on a developer's Mac.
type XFS struct{}

// OpenXFS fails off Linux.
func OpenXFS(string) (*XFS, error) { return nil, errNoXFS }

// Close implements io.Closer.
func (*XFS) Close() error { return nil }

// ProjectID implements Kernel.
func (*XFS) ProjectID(string) (uint32, error) { return 0, errNoXFS }

// SetProject implements Kernel.
func (*XFS) SetProject(string, uint32) error { return errNoXFS }

// Quota implements Kernel.
func (*XFS) Quota(uint32) (used, limit Amount, err error) { return Amount{}, Amount{}, errNoXFS }

// SetLimit implements Kernel.
func (*XFS) SetLimit(uint32, Amount) error { return errNoXFS }
