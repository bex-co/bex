#!/usr/bin/env bash
# Cursor postToolUse hook of the bex plugin: after the agent writes or edits a
# Blueprint (render.yaml, render.yml, or bex's legacy bex.yml), ask it to
# validate the file with `bex blueprints validate`.
#
# Render's Cursor plugin (render-oss/render-cursor-plugin, MIT) runs `render
# blueprints validate` from an afterFileEdit hook. Cursor drops that hook's
# output, so this one runs on postToolUse, whose additional_context reaches
# the agent, and only suggests, as bex's Claude Code hook does: validation
# uses the user's bex login, so it goes through the user's normal approval.
# It runs nothing but jq, never reads the edited file, and quotes the path in
# the command it suggests. With no jq, an unreadable payload or any other file
# it prints nothing and exits 0, so it never blocks an edit. It also reads
# afterFileEdit's payload (file_path at the top).

jq -c --arg install 'https://bex.co/docs/cli#install-bex' '
  (try (.tool_input.file_path // .tool_input.path // .file_path) catch null)
  | strings
  | select((split("/") | last | split("\\") | last) as $name | ["render.yaml", "render.yml", "bex.yml"] | index($name))
  | {additional_context:
      "[bex plugin] \(.) changed. Validate it by running `bex blueprints validate \(@sh)` and fix any errors it reports. If the bex CLI is not installed, see \($install)."}
' 2>/dev/null
exit 0
