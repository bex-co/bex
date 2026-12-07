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
// snapshot carries it (/tmp comes back empty, ADR042 D5), beside the broker's
// CA files in /etc/bex. The tenant is root in its own sandbox and can rewrite
// it, as it could set HOME at create before, so Resolve reads it as input.
const Record = "/etc/bex/start-directory"

// Decide defines decide_start_dir <record> [image_workdir], which the base
// entrypoint runs from the directory the container runtime started it in. With
// no record it writes one; with one, whatever it holds, it does nothing, so a
// resume and a restored snapshot keep the first boot's answer.
//
// The entrypoint's own directory is the image's WORKDIR: OpenSandbox's create
// has no working-directory field, so the runtime uses the image's, and "/"
// for an image that defines none. An explicit WORKDIR / (passed as the optional
// second argument from sandbox_builds.working_dir, w3-routine/m828) therefore
// records "/"; when the second argument is absent or not "/", "/" reads as no
// WORKDIR and records "/root".
//
// The runtime also creates a WORKDIR the image does not hold, before the
// entrypoint runs (runc measured 2026-12-04; gVisor's runsc/boot/vfs.go does
// the same), so the directory always exists. It counts as made by the runtime
// when it is empty and was modified within 10 seconds of this boot: an
// image's own directory carries its build's time, and an import, a pull and a
// pod start separate that from the first boot. On runc the gap between the
// runtime's mkdir and the record's write measured 21 ms. A directory that
// holds anything is the image's whatever its time, because the runtime also
// creates mount points (/opt for /opt/opensandbox) in directories the image
// does hold. Where the time cannot be read (no stat), the directory is taken
// as the image's: an empty WORKDIR an image holds is far more common than one
// it lacks.
//
// The made directory stays in place: pods/exec still starts every command in
// it before the wrapper changes directory. A record that cannot be written
// (an image whose USER is not root) leaves the sandbox without one, and
// Resolve then follows $HOME.
const Decide = `decide_start_dir() {
  if [ -e "$1" ] || [ -L "$1" ]; then return 0; fi
  start=$(pwd 2>/dev/null) || start=
  case $start in
  *'
'*) start= ;;
  /?*) ;;
  /)
    case ${2:-} in
    "" | *[!/]*) start= ;;
    esac ;;
  *) start= ;;
  esac
  if [ -n "$start" ] && [ "$start" != / ] && [ -z "$(ls -A . 2>/dev/null)" ]; then
    now=$(date +%s 2>/dev/null) made=$(stat -c %Y . 2>/dev/null)
    case $now:$made in
    *[!0-9:]* | :* | *:) ;;
    *)
      age=$(($now - $made))
      if [ "$age" -ge -10 ] && [ "$age" -le 10 ]; then start=; fi ;;
    esac
  fi
  mkdir -p -- "${1%/*}" 2>/dev/null
  { printf '%s\n' "${start:-/root}" >"$1"; } 2>/dev/null || :
}
`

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
