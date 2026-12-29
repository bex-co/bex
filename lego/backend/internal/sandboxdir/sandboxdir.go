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

// Package sandboxdir is the one definition of a sandbox's starting directory:
// where a command starts and where a relative file path resolves from
// (w3/m761, ADR104 D2 "Starting directory"). Render's rule
// (render.com/docs/sandboxes-executing § Starting directory, read 2026-12-03):
// the default image is "Always /root"; a custom image is "the image's defined
// WORKDIR, if it exists as a directory during sandbox boot", "Otherwise,
// /root"; "Relative file paths also resolve from this directory."
//
// The sandbox's entrypoint decides it once, at the first boot, and writes it
// to a record on the root filesystem (Decide). bex-api's exec wrapper and the
// SSH gateway's file scripts read the record (Resolve). It is a leaf: the
// three callers share the shell source and import nothing else through it.
package sandboxdir

// Record is the file a sandbox keeps its starting directory in: one line, an
// absolute path. It is on the root filesystem, so a suspend commits it and a
// snapshot carries it (ADR042 D5), beside the broker's CA files in /etc/bex.
// The tenant is root in its own sandbox and can rewrite it, as it could set
// HOME at create before, so Resolve reads it as input.
const Record = "/etc/bex/start-directory"

// Decide defines decide_start_dir <record> [image_workdir], which the base
// entrypoint runs at boot (from "/", because deploy/opensandbox's carried
// server patch sets the main container's workingDir to "/", w3-routine/m833).
// With no record it writes one; with one, whatever it holds, it does nothing,
// so a resume and a restored snapshot keep the first boot's answer.
//
// Because the container runtime starts the pod in "/" rather than the image's
// OCI WORKDIR, it never creates a missing WORKDIR directory, never fails to
// boot when WORKDIR names a regular file, and never breaks pods/exec if the
// tenant removes WORKDIR at runtime. The entrypoint therefore tests the saved
// image WORKDIR (the optional second argument, from sandbox_builds.working_dir,
// w3-routine/m828) directly with [ -d ]: an absolute path with no newline that
// exists as a directory (including a symlink to a directory, or "/") is
// recorded (collapsing redundant slashes on "/" to "/"); anything else — empty,
// missing, a regular file, a symlink to a file, relative, or containing a
// newline — records "/root".
//
// A record that cannot be written leaves the sandbox without one, and Resolve
// then follows $HOME: a sandbox created before w3-routine/m765 from an image
// whose USER is not root. Since then an imported image's USER is ignored, so
// the entrypoint is root.
const Decide = `decide_start_dir() {
  if [ -e "$1" ] || [ -L "$1" ]; then return 0; fi
  start=
  case ${2:-} in
  *'
'*) ;;
  /*)
    if [ -d "$2" ]; then
      case $2 in
      *[!/]*) start=$2 ;;
      *) start=/ ;;
      esac
    fi ;;
  esac
  mkdir -p -- "${1%/*}" 2>/dev/null
  { printf '%s\n' "${start:-/root}" >"$1"; } 2>/dev/null || :
}
`

// PickShell sets $shell to bash where the image has it and /bin/sh
// otherwise: the shell a sandbox's exec runs a command in, and its SSH
// shell (w8-routine/m991).
const PickShell = `shell=/bin/sh
if command -v bash >/dev/null 2>&1; then shell=bash; fi
`

// DockerWait holds a command or a shell until Docker's data is back after a
// resume (ADR104 D6 § Docker's data, w9-routine/m1196), so that a dockerd it
// starts finds it. It matters only in a customer's own image that runs as root:
// bex's images start Docker through a wrapper that restores first, and then no
// command waits. Everywhere else it is a few tests by the shell itself. When
// the restore failed, bootstrap.sh's or this one, the first command to come by
// says so on its stderr, and runs.
const DockerWait = `if [ -e /.bex/docker.tar.gz ] && [ ! -e /var/lib/docker/.bex-restored ] && [ ! -e /usr/local/libexec/bex-dockerd ] &&
  [ -O / ] && [ -x /opt/opensandbox/bex-docker-restore ]; then
  /opt/opensandbox/bex-docker-restore --command </dev/null >&2
fi
`

// Helper is where the execd-installer init container puts bex's static helper
// (cmd/bex-exec) in every sandbox pod (deploy/opensandbox).
const Helper = "/opt/opensandbox/bex-exec"

// HandToHelper runs a script through the helper where the pod has it. Its
// arguments are the helper's path, the contract the helper is asked for, the
// script and the script's own arguments. Everywhere else it runs the script
// itself, on those last arguments.
//
// The helper gets the script too. One that does not know the contract hands
// back to it before it does anything, so a pod keeps the helper it was created
// with while its callers move to a later contract.
const HandToHelper = `h=$1 c=$2 w=$3
shift 3
[ -x "$h" ] && exec "$h" "$c" "$w" "$@"
eval "$w"`

// SessionWorkdir is where an agent session's sandbox starts a command or a
// shell: the session's checkout, matching Devin (ADR047).
const SessionWorkdir = "/workspace"

// Resolve defines start_dir <record>, which sets $start to the sandbox's
// starting directory, or to nothing when there is none to enter.
//
//   - A record names it. One that is empty, relative, or names what is no
//     longer a directory falls back to /root, Render's "Otherwise".
//   - A sandbox with no record was created before w3/m761 (or could not write
//     one): it keeps $HOME, which its BatchSandbox sets to /home/render (or
//     leaves as the image's /root, before w32/019).
//
// The caller chooses what nothing means: exec starts in /, a file transfer
// answers that the parent does not exist. Only a regular file is read, so a
// FIFO or a device put in the record's place cannot hold a command.
const Resolve = `start_dir() {
  start=
  if [ -f "$1" ]; then
    IFS= read -r start <"$1" || :
    case $start in
    /*) [ -d "$start" ] || start=/root ;;
    *) start=/root ;;
    esac
  else
    start=${HOME:-}
  fi
  [ -n "$start" ] && [ -d "$start" ] || start=
}
`
