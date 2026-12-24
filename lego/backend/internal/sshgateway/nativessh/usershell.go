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

package nativessh

import (
	"strings"

	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
)

// A service's SSH session runs in the shell /etc/passwd gives the container's
// running user, as Render's sshd does (w4/m734, ADR035 § The shell a session
// runs): bash on bex's Debian native images, whose /bin/sh is dash.
//
// The script resolves that shell inside the container, in the same exec that
// starts the session, with POSIX sh alone: Alpine, BusyBox and slim images may
// have no getent, id or awk. It takes the effective uid from the kernel's
// /proc/self/status and the last field of the first /etc/passwd entry with
// that uid, as getpwuid does. An entry that is missing, relative, not an
// executable file, or a no-login shell (nologin, false, true) falls back to
// /bin/sh, where sshd would refuse the login: an image that opened a shell
// before still opens one.
//
// Its first argument is the request:
//
//   - exec runs the second argument as `<shell> -c <command>`, sshd's form. No
//     -l: Debian's /etc/profile overwrites PATH with its fixed default, which
//     drops the service's own directories (the Python virtualenv, Go's and
//     Rust's toolchains, node_modules/.bin), so `python` would no longer be the
//     service's.
//   - login (a shell on a terminal) starts bash as sshd does, argv0 -bash, so
//     it is a login shell and reads its profile files. bash's own exec -a sets
//     argv0, since dash has none. After the profile files, at the first prompt,
//     PROMPT_COMMAND puts the service's PATH back in front of whatever the
//     profiles left, then removes itself and its variables, leaving an
//     image's own PROMPT_COMMAND as it was; a profile that replaced
//     PROMPT_COMMAND keeps the login PATH instead. Any other shell
//     starts interactive without -l, as /bin/sh did before w4/m734, because
//     a POSIX login profile would drop the same PATH and only bash runs a
//     command after its profiles and before the first prompt.
//   - shell (a shell without a terminal, reading its commands from stdin)
//     starts the shell plainly, which keeps the service's PATH.
//
// Every variable the script sets is prefixed __bex_ or BEX_SSH_, so it never
// changes a variable of the container's environment, which the exec'd shell
// inherits. Agent-session sandboxes keep `/bin/sh` and `/bin/sh -lc`
// (serveSession): their image's ENV and /etc/profile carry the session's gh
// settings to the terminal, `ssh … '<cmd>'` and Zed alike (w10/027).
const userShellTemplate = `__bex_uid=
if [ -r "@status@" ]; then
	while read -r __bex_key __bex_real __bex_effective __bex_rest; do
		if [ "$__bex_key" = Uid: ]; then
			__bex_uid=$__bex_effective
			break
		fi
	done <"@status@"
fi
__bex_shell=
if [ -n "$__bex_uid" ] && [ -r "@passwd@" ]; then
	while IFS=: read -r __bex_name __bex_password __bex_id __bex_rest; do
		if [ "$__bex_id" = "$__bex_uid" ]; then
			__bex_shell=${__bex_rest##*:}
			break
		fi
	done <"@passwd@"
fi
case $__bex_shell in
/*/nologin | /*/false | /*/true) __bex_shell=/bin/sh ;;
/*) [ -f "$__bex_shell" ] && [ -x "$__bex_shell" ] || __bex_shell=/bin/sh ;;
*) __bex_shell=/bin/sh ;;
esac
case $1 in
exec) exec "$__bex_shell" -c "$2" ;;
login)
	case $__bex_shell in
	*/bash)
		if [ -n "$PATH" ]; then
			BEX_SSH_PATH=$PATH
			BEX_SSH_HOOK='__bex_path=$BEX_SSH_PATH
__bex_rest=$PATH:
while [ -n "$__bex_rest" ]; do
	__bex_dir=${__bex_rest%%:*}
	__bex_rest=${__bex_rest#*:}
	case :$__bex_path: in
	*:"$__bex_dir":*) ;;
	*) [ -z "$__bex_dir" ] || __bex_path=$__bex_path:$__bex_dir ;;
	esac
done
PATH=$__bex_path
unset __bex_path __bex_rest __bex_dir BEX_SSH_PATH BEX_SSH_HOOK
PROMPT_COMMAND=${PROMPT_COMMAND#"eval \"\$BEX_SSH_HOOK\""}
PROMPT_COMMAND=${PROMPT_COMMAND#;}
[ -n "$PROMPT_COMMAND" ] || unset PROMPT_COMMAND'
			PROMPT_COMMAND="eval \"\$BEX_SSH_HOOK\"${PROMPT_COMMAND:+;$PROMPT_COMMAND}"
			export BEX_SSH_PATH BEX_SSH_HOOK PROMPT_COMMAND
		fi
		exec "$__bex_shell" -c 'exec -a "$0" "$1"' -bash "$__bex_shell"
		;;
	esac
	;;
esac
exec "$__bex_shell"
`

// userShellScript is the script reading passwd and status in place of
// /etc/passwd and /proc/self/status, so a test can run it on any host.
func userShellScript(passwd, status string) string {
	return strings.NewReplacer("@passwd@", passwd, "@status@", status).Replace(userShellTemplate)
}

var serviceShellScript = userShellScript("/etc/passwd", "/proc/self/status")

// userShellCommand is the argv that runs a service channel's request in the
// running user's shell: mode is exec, login or shell, and command is exec's
// client command. /bin/sh runs the script, so an image without it still fails
// with the bounded shell-unavailable exit (runExec).
func userShellCommand(mode sshgateway.ShellMode, command ...string) []string {
	return append([]string{"/bin/sh", "-c", serviceShellScript, "sh", string(mode)}, command...)
}
