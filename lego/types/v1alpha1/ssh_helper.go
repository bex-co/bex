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

// The relay protocol (w6/m997): for a `direct-tcpip` channel, which `ssh -L`
// opens, the gateway execs `SSHHelperPath relay HOST PORT` in the instance's
// app container. The helper dials HOST:PORT from inside the instance, writes
// SSHHelperRelayReady as the first byte of its stdout once the connection is
// open, and then copies bytes both ways. A dial that fails prints one line
// with its reason on stderr and exits 1, before any byte on stdout, so the
// gateway refuses the channel with that reason. A helper from before relay
// (w6/m996's, sftp only) exits SSHHelperExitUsage, as the helper does for
// any arguments it does not know.
const SSHHelperRelayReady byte = 0x06

// SSHHelperExitUsage is the helper's exit status for arguments it does not
// know.
const SSHHelperExitUsage = 2
