# shellcheck shell=bash
# private_file writes what a command prints to a file that is private to its
# owner from the first byte. A command that fails leaves the file as it was.
private_file() ( # <file> <command...>
  file=$1 copy=""
  shift
  umask 077
  trap 'rm -f -- "$copy"' EXIT
  copy=$(mktemp "$file.tmp.XXXXXX") && "$@" >"$copy" && mv "$copy" "$file"
)
