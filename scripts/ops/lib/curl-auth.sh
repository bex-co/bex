# shellcheck shell=bash
# Send a bearer token, an OpenBao token or an OAuth2 client secret to curl
# without putting it on a command line (w3/m472).
#
# `curl -H "Authorization: Bearer $TOKEN"` puts the token in curl's argv, which
# any local user can read with `ps` (and /proc/<pid>/cmdline, and process
# accounting) for as long as the request runs. The w3/m302 worker saw
# HCLOUD_TOKEN, which controls the whole Hetzner project, that way. These
# helpers hand the secret to curl on stdin instead, as a here-string: a pipe on
# bash 5.1+, a 0600 temp file unlinked once opened on older bash. Either way
# only this user can read it, and no process's argv carries it. A here-string
# rather than `printf | curl`: bash fills it before curl starts, so a curl that
# exits without reading stdin cannot SIGPIPE the writer and fail the call under
# pipefail. scripts/secret-argv-validate.sh refuses the argv form for every
# production-class name.
#
# Usage (sourced):
#   bex_curl_bearer <VAR_NAME> <curl args...>
# It runs curl with "Authorization: Bearer <value of VAR_NAME>" and returns
# curl's exit status. curl's stdin carries the config, so the other arguments
# cannot also read stdin (`-d @-`, `-T -`): the helper refuses them.
#
#   bex_curl_bao <VAR_NAME> <curl args...>
# The same, with OpenBao's header: "X-Vault-Token: <value of VAR_NAME>".
#
#   bex_hydra_token_request <SECRET_VAR_NAME> <client-id> <token-url> [curl args...]
# It POSTs an OAuth2 client-credentials grant for <client-id>, with the value
# of SECRET_VAR_NAME as its client_secret, to <token-url> and prints the
# response body; the caller parses .access_token. The body goes to `curl -d @-`
# on stdin. curl strips line breaks from a `-d @file` body, so the bytes sent
# are exactly grant_type=client_credentials&client_id=<id>&client_secret=<value>,
# without the here-string's newline. It returns curl's exit status, and the
# extra arguments cannot also read stdin (refused, as above). Send the minted token with
# bex_curl_bearer: the gate treats a variable assigned from
# $(bex_hydra_token_request <listed name> ...) as that listed name.

# _bex_curl_secret_check <VAR_NAME>: fail, saying why, unless the variable
# holds a value that passes through a curl config line or a `-d @-` body
# unchanged: non-empty, and no quote, backslash or line break, which would end
# or reinterpret the config line or be stripped from the body.
_bex_curl_secret_check() {
  local value="${!1:-}"
  if [ -z "$value" ]; then
    echo "error: $1 is empty" >&2
    return 1
  fi
  case "$value" in
    *[\"\\]* | *$'\n'* | *$'\r'*)
      echo "error: $1 contains a quote, backslash or line break; refusing to pass it to curl" >&2
      return 1
      ;;
  esac
}

# _bex_curl_stdin_check <curl args...>: fail, saying why, when an argument
# would have curl read stdin, which already carries the secret. curl would
# send the here-string's config or form line instead, or nothing, and a
# request body piped into the helper is silently lost (logs-verify.sh's
# workspace POST answered `bad request body`, w22/146).
_bex_curl_stdin_check() {
  local arg prev=""
  for arg in "$@"; do
    case "$prev:$arg" in
      *:*@- | -T:- | --upload-file:- | -K:- | --config:-)
        echo "error: curl argument '$arg' reads stdin, which carries the secret; pass the body with -d \"\$body\" or from a file" >&2
        return 1
        ;;
    esac
    prev="$arg"
  done
}

# _bex_curl_header <header up to the value> <VAR_NAME> <curl args...>
_bex_curl_header() {
  local header="$1" name="$2"
  shift 2
  _bex_curl_secret_check "$name" || return 1
  _bex_curl_stdin_check "$@" || return 1
  curl --config - "$@" <<< "header = \"$header${!name}\""
}

bex_curl_bearer() { _bex_curl_header "Authorization: Bearer " "$@"; }
bex_curl_bao() { _bex_curl_header "X-Vault-Token: " "$@"; }

bex_hydra_token_request() {
  if [ "$#" -lt 3 ]; then
    echo "usage: bex_hydra_token_request <SECRET_VAR_NAME> <client-id> <token-url> [curl args...]" >&2
    return 2
  fi
  local name="$1" client_id="$2" url="$3"
  shift 3
  _bex_curl_secret_check "$name" || return 1
  _bex_curl_stdin_check "$@" || return 1
  curl -sS -X POST -d @- "$@" "$url" \
    <<< "grant_type=client_credentials&client_id=$client_id&client_secret=${!name}"
}
