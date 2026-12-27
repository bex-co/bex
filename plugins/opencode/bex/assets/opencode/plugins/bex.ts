// bex's OpenCode plugin: the bex_validate_blueprint tool, and validation after
// an agent writes, edits or patches a Blueprint. Adapted from Render's
// assets/opencode/plugins/render.ts (render-oss/render-opencode-plugin, MIT),
// with bex's CLI, names and legacy bex.yml. The installer copies this file to
// <OpenCode config>/plugins/bex.ts, where OpenCode loads it at startup.
import type { Plugin, ToolContext } from "@opencode-ai/plugin"
import { tool } from "@opencode-ai/plugin"
import type { Effect } from "effect"
import { execFile } from "node:child_process"
import { realpath } from "node:fs/promises"
import { basename, dirname, isAbsolute, join, relative, resolve, sep } from "node:path"
import { promisify } from "node:util"

const execFileAsync = promisify(execFile)

const SERVICE = "bex-opencode-plugin"
const BLUEPRINT_NAMES = new Set(["render.yaml", "render.yml", "bex.yml"])
const FILE_PATH_KEYS = new Set(["file", "filePath", "file_path", "filename", "path"])
const MUTATING_TOOLS = new Set(["write", "edit", "multiedit", "apply_patch"])
const INSTALL_HINT = "bex CLI not found. Install it to validate render.yaml:\n  https://bex.co/docs/cli#install-bex"

type ValidationResult = {
  ok: boolean
  command: string
  cwd: string
  output: string
  error?: string
}

function isBlueprintFile(filePath: string) {
  return BLUEPRINT_NAMES.has(basename(filePath))
}

// The path with its symlinks followed, up to the first part that does not exist.
async function followLinks(path: string): Promise<string> {
  try {
    return await realpath(path)
  } catch {
    const parent = dirname(path)
    return parent === path ? path : join(await followLinks(parent), basename(path))
  }
}

function contains(root: string, path: string) {
  const rest = relative(root, path)
  return !isAbsolute(rest) && rest.split(sep)[0] !== ".."
}

async function ask(context: ToolContext, request: Parameters<ToolContext["ask"]>[0]) {
  const asked: unknown = context.ask(request)
  if (asked instanceof Promise) {
    await asked
    return
  }
  // OpenCode 1.4.5 to 1.15.4 return an Effect, which asks nothing until it runs.
  const { Effect } = await import("effect")
  await Effect.runPromise(asked as Effect.Effect<void>)
}

// OpenCode leaves a plugin's tool to ask for its own permissions. This asks for
// what OpenCode's read tool does, external_directory for a file outside the
// project and then read, and returns the file it asked about.
async function askToRead(filePath: string, context: ToolContext) {
  const [path, directory, worktree] = await Promise.all(
    [resolve(context.directory, filePath), context.directory, context.worktree].map(followLinks),
  )
  // Outside a git repository the worktree is "/", which contains every file.
  const inProject = contains(directory, path) || (context.worktree !== "/" && contains(worktree, path))
  if (!inProject) {
    const parentDir = dirname(path)
    const pattern = join(parentDir, "*").replaceAll("\\", "/")
    await ask(context, {
      permission: "external_directory",
      patterns: [pattern],
      always: [pattern],
      metadata: { filepath: path, parentDir },
    })
  }
  await ask(context, { permission: "read", patterns: [relative(worktree, path)], always: ["*"], metadata: {} })
  return path
}

async function validateBlueprint(path: string, signal?: AbortSignal): Promise<ValidationResult> {
  const cwd = dirname(path)
  const command = `bex blueprints validate ${JSON.stringify(path)} --output json`
  try {
    const result = await execFileAsync("bex", ["blueprints", "validate", path, "--output", "json"], {
      cwd,
      signal,
      timeout: 30_000,
    })
    const output = [result.stdout, result.stderr].filter(Boolean).join("\n").trim()
    return { ok: true, command, cwd, output: output || "bex blueprints validate completed successfully." }
  } catch (error) {
    if (isRecord(error) && error.code === "ENOENT") {
      return { ok: false, command, cwd, output: INSTALL_HINT, error: "bex-cli-not-found" }
    }
    return { ok: false, command, cwd, output: execErrorOutput(error) || String(error), error: "validation-failed" }
  }
}

function execErrorOutput(error: unknown) {
  if (!isRecord(error)) return ""
  return [error.stdout, error.stderr, error.message]
    .filter((value): value is string => typeof value === "string" && value.length > 0)
    .join("\n")
    .trim()
}

// The files a tool call wrote: none for reads and other tools, the path
// arguments of write and edit, and every surviving file of a patch.
function extractMutatedFiles(name: string, args: unknown, metadata: unknown): string[] {
  if (!MUTATING_TOOLS.has(name)) return []
  if (name !== "apply_patch") return [...new Set(collectTouchedFiles(args))]

  // OpenCode's patch result names every affected file, moves and deletions included.
  if (isRecord(metadata) && Array.isArray(metadata.files)) {
    return [
      ...new Set(
        metadata.files.flatMap((file) => {
          if (!isRecord(file) || file.type === "delete") return []
          const path = file.movePath ?? file.filePath
          return typeof path === "string" ? [path] : []
        }),
      ),
    ]
  }

  // Older clients can omit the metadata: read only the path headers, never the patch's contents.
  if (!isRecord(args) || typeof args.patchText !== "string") return []
  const files: string[] = []
  for (const line of args.patchText.split(/\r?\n/)) {
    const match = /^\*\*\* (Add File|Update File|Move to): (.+)$/.exec(line)
    if (!match) continue
    if (match[1] === "Move to") files.pop()
    files.push(match[2])
  }
  return [...new Set(files)]
}

function collectTouchedFiles(value: unknown, files: string[] = [], key?: string): string[] {
  if (typeof value === "string") {
    if (key && FILE_PATH_KEYS.has(key)) files.push(value)
  } else if (Array.isArray(value)) {
    for (const item of value) collectTouchedFiles(item, files)
  } else if (isRecord(value)) {
    for (const [entryKey, entryValue] of Object.entries(value)) collectTouchedFiles(entryValue, files, entryKey)
  }
  return files
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value)
}

export const BexPlugin: Plugin = async ({ client, directory }) => {
  await client.app.log({ body: { service: SERVICE, level: "info", message: "bex OpenCode plugin initialized" } })

  return {
    tool: {
      bex_validate_blueprint: tool({
        description: "Validate a bex Blueprint file (render.yaml) with the bex CLI.",
        args: {
          path: tool.schema.string().describe("Path to render.yaml, render.yml or bex.yml."),
        },
        async execute(args, context) {
          const result = await validateBlueprint(await askToRead(args.path, context), context.abort)
          return {
            title: result.ok ? "bex Blueprint valid" : "bex Blueprint validation failed",
            output: result.output,
            metadata: { command: result.command, cwd: result.cwd, ok: result.ok, error: result.error },
          }
        },
      }),
    },

    "tool.execute.after": async (input, output) => {
      const paths = [
        ...new Set(
          extractMutatedFiles(input.tool, input.args, output.metadata)
            .filter(isBlueprintFile)
            .map((path) => resolve(directory, path)),
        ),
      ]
      const failures = []
      for (const path of paths) {
        const result = await validateBlueprint(path)
        if (!result.ok) {
          failures.push({ path, ...result })
          continue
        }
        await client.app.log({
          body: { service: SERVICE, level: "info", message: "Validated bex Blueprint", extra: { path, cwd: result.cwd } },
        })
      }
      if (failures.length === 0) return

      output.title = "bex Blueprint validation"
      output.output = [output.output, ...failures.map((result) => `${result.path}\n${result.output}`)]
        .filter(Boolean)
        .join("\n\n")
      output.metadata = {
        ...output.metadata,
        bexBlueprintValidation: {
          ok: false,
          command: failures[0].command,
          cwd: failures[0].cwd,
          error: failures[0].error,
          results: failures,
        },
      }
    },
  }
}

export default BexPlugin
