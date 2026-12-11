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

// SSHHelperPath is where a running service's app container holds bex's
// static ssh-helper (w6/m996): the operator mounts it read-only beside the
// health probe in the pods of every paid web service, private service and
// background worker, and the SSH gateway execs `SSHHelperPath sftp`, with no
// shell, for a session's `sftp` subsystem, which `scp -s`, `scp` and `sftp`
// open. An instance started before its service carried it has no file here.
const SSHHelperPath = "/bex-health/ssh-helper"
