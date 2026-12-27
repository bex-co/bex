// The plugin's tool and hook against a fake bex CLI, adapted from Render's
// tests/plugin.test.ts and tests/touched-files.test.ts
// (render-oss/render-opencode-plugin, MIT).
import { Effect } from "effect"
import { chmod, mkdir, mkdtemp, readFile, realpath, rm, symlink, writeFile } from "node:fs/promises"
import { tmpdir } from "node:os"
import { join } from "node:path"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"

import { BexPlugin } from "../assets/opencode/plugins/bex.ts"

type Hooks = Awaited<ReturnType<typeof BexPlugin>>
type ToolContext = Parameters<NonNullable<Hooks["tool"]>[string]["execute"]>[1]

let root: string
let project: string
let log: string
let hooks: Hooks

beforeEach(async () => {
  root = await realpath(await mkdtemp(join(tmpdir(), "bex-plugin-test-")))
  project = join(root, "project")
  log = join(root, "calls.jsonl")
  await mkdir(join(root, "bin"))
  await mkdir(project)
  const executable = join(root, "bin", "bex")
  await writeFile(
    executable,
    `#!/usr/bin/env node
const fs = require('node:fs');
const args = process.argv.slice(2);
fs.appendFileSync(process.env.BEX_PLUGIN_TEST_LOG, JSON.stringify({args,cwd:process.cwd()})+'\\n');
const contents = fs.readFileSync(args[2], 'utf8');
console.log(contents.includes('INVALID') ? 'invalid blueprint' : 'valid blueprint');
process.exitCode = contents.includes('INVALID') ? 1 : 0;
`,
  )
  await chmod(executable, 0o755)
  vi.stubEnv("PATH", `${join(root, "bin")}:${process.env.PATH}`)
  vi.stubEnv("BEX_PLUGIN_TEST_LOG", log)
  hooks = await BexPlugin({
    directory: project,
    client: { app: { log: vi.fn().mockResolvedValue({}) } },
  } as unknown as Parameters<typeof BexPlugin>[0])
})

afterEach(async () => {
  vi.unstubAllEnvs()
  await rm(root, { recursive: true, force: true })
})

async function calls(): Promise<{ args: string[]; cwd: string }[]> {
  try {
    return (await readFile(log, "utf8"))
      .trim()
      .split("\n")
      .map((line) => JSON.parse(line))
  } catch (error) {
    if ((error as NodeJS.ErrnoException).code === "ENOENT") return []
    throw error
  }
}

async function after(tool: string, args: unknown, metadata: Record<string, unknown> = {}) {
  const output = { title: tool, output: "done", metadata }
  await hooks["tool.execute.after"]!({ tool, sessionID: "test", callID: "test", args }, output)
  return output
}

type Ask = Parameters<ToolContext["ask"]>[0]

// Runs the validation tool as OpenCode does, in a session of the project's root
// unless `at` says otherwise. A permission in `deny` is refused, as OpenCode
// refuses it: `ask` rejects.
async function validate(path: string, { deny = [] as string[], ...at }: Partial<ToolContext> & { deny?: string[] } = {}) {
  const asked: Ask[] = []
  const result = await hooks
    .tool!.bex_validate_blueprint.execute({ path }, {
      directory: project,
      worktree: project,
      abort: new AbortController().signal,
      ask: async (request: Ask) => {
        asked.push(request)
        if (deny.includes(request.permission)) throw new Error(`${request.permission} denied`)
      },
      ...at,
    } as ToolContext)
    .catch((error: Error) => error.message)
  return { result, asked, permissions: asked.map((request) => [request.permission, ...request.patterns]) }
}

describe("bex OpenCode plugin", () => {
  it("validates a relative path from the tool's session directory with bex blueprints validate", async () => {
    const sessionDirectory = join(root, "session")
    await mkdir(sessionDirectory)
    await writeFile(join(sessionDirectory, "render.yml"), "services: []")
    const { result } = await validate("render.yml", { directory: sessionDirectory, worktree: sessionDirectory })
    expect(result).toMatchObject({ title: "bex Blueprint valid", metadata: { ok: true, cwd: sessionDirectory } })
    expect(await calls()).toEqual([
      { cwd: sessionDirectory, args: ["blueprints", "validate", join(sessionDirectory, "render.yml"), "--output", "json"] },
    ])
  })

  it("reports the CLI's output when a Blueprint is invalid", async () => {
    await writeFile(join(project, "render.yaml"), "INVALID")
    const { result } = await validate(join(project, "render.yaml"))
    expect(result).toMatchObject({
      title: "bex Blueprint validation failed",
      metadata: { ok: false, error: "validation-failed" },
    })
    expect(typeof result === "string" ? result : result.output).toContain("invalid blueprint")
  })

  it("says how to install the bex CLI when it is missing", async () => {
    vi.stubEnv("PATH", join(root, "empty"))
    await writeFile(join(project, "render.yaml"), "services: []")
    const { result } = await validate("render.yaml")
    expect(result).toMatchObject({ metadata: { ok: false, error: "bex-cli-not-found" } })
    expect(typeof result === "string" ? result : result.output).toContain("https://bex.co/docs/cli#install-bex")
  })

  it("asks only to read a Blueprint of the project, whatever its name and wherever the session started", async () => {
    await mkdir(join(project, "infra"))
    await mkdir(join(project, "apps"))
    await writeFile(join(project, "render.yaml"), "services: []")
    await writeFile(join(project, "infra", "render.production.yaml"), "services: []")
    const deny = ["external_directory"]
    expect((await validate("render.yaml", { deny })).permissions).toEqual([["read", "render.yaml"]])
    expect((await validate("infra/render.production.yaml", { deny })).permissions).toEqual([
      ["read", join("infra", "render.production.yaml")],
    ])
    const fromSubdirectory = await validate("../render.yaml", { deny, directory: join(project, "apps") })
    expect(fromSubdirectory.permissions).toEqual([["read", "render.yaml"]])
    expect((await calls()).map((call) => call.args[2])).toEqual([
      join(project, "render.yaml"),
      join(project, "infra", "render.production.yaml"),
      join(project, "render.yaml"),
    ])
  })

  it("asks for a file outside the project by its real path, and runs nothing when that is denied", async () => {
    const shared = join(root, "shared")
    await mkdir(shared)
    await writeFile(join(shared, "render.yaml"), "services: []")
    await symlink(join(shared, "render.yaml"), join(project, "file-link.yaml"))
    await symlink(shared, join(project, "directory-link"))
    const paths = ["../shared/render.yaml", join(shared, "render.yaml"), "file-link.yaml", "directory-link/render.yaml"]
    for (const path of paths) {
      // "/" is the worktree OpenCode gives a session outside a git repository.
      for (const worktree of [project, "/"]) {
        const { result, asked } = await validate(path, { deny: ["external_directory"], worktree })
        expect(result, path).toBe("external_directory denied")
        expect(asked, path).toEqual([
          {
            permission: "external_directory",
            patterns: [join(shared, "*")],
            always: [join(shared, "*")],
            metadata: { filepath: join(shared, "render.yaml"), parentDir: shared },
          },
        ])
      }
    }
    expect(await calls()).toEqual([])

    const allowed = await validate("file-link.yaml")
    expect(allowed.permissions.map(([permission]) => permission)).toEqual(["external_directory", "read"])
    expect((await calls()).map((call) => call.args[2])).toEqual([join(shared, "render.yaml")])
  })

  it("follows the user's read permission for the file a link leads to", async () => {
    await writeFile(join(project, ".env"), "KEY=value")
    await symlink(join(project, ".env"), join(project, "render.yaml"))
    const { result, permissions } = await validate("render.yaml", { deny: ["read"] })
    expect(result).toBe("read denied")
    expect(permissions).toEqual([["read", ".env"]])
    expect(await calls()).toEqual([])
  })

  it("takes a missing file of a project behind a link as the project's own", async () => {
    await symlink(project, join(root, "project-link"))
    const at = { directory: join(root, "project-link"), worktree: join(root, "project-link") }
    const { result, permissions } = await validate("infra/render.yaml", { deny: ["external_directory"], ...at })
    expect(permissions).toEqual([["read", join("infra", "render.yaml")]])
    expect(result).toMatchObject({ metadata: { ok: false } })
  })

  it("waits for the answer of an OpenCode whose ask returns an Effect", async () => {
    await writeFile(join(root, "render.yaml"), "services: []")
    const answer = (allowed: boolean) =>
      (() => (allowed ? Effect.void : Effect.die(new Error("denied")))) as unknown as ToolContext["ask"]
    expect((await validate("../render.yaml", { ask: answer(false) })).result).toBe("denied")
    expect(await calls()).toEqual([])
    expect((await validate("../render.yaml", { ask: answer(true) })).result).toMatchObject({ metadata: { ok: true } })
  })

  it("does not validate reads, other tools, other files or repeat explicit validation", async () => {
    await writeFile(join(project, "render.yaml"), "INVALID")
    for (const tool of ["read", "grep", "bex_validate_blueprint", "bex_list_services"]) {
      await after(tool, { path: "render.yaml" })
    }
    await after("write", { filePath: "render.production.yaml" })
    await after("write", { filePath: "render.yaml.bak" })
    expect(await calls()).toEqual([])
  })

  it("validates a relative write and keeps the tool's metadata", async () => {
    await writeFile(join(project, "render.yaml"), "INVALID")
    const output = await after("write", { filePath: "render.yaml" }, { existing: true })
    expect(output.title).toBe("bex Blueprint validation")
    expect(output.output).toContain("done")
    expect(output.output).toContain("invalid blueprint")
    expect(output.metadata).toMatchObject({ existing: true, bexBlueprintValidation: { ok: false } })
    expect(await calls()).toHaveLength(1)
  })

  it("leaves the output alone when the Blueprint is valid", async () => {
    await writeFile(join(project, "render.yaml"), "services: []")
    const output = await after("edit", { filePath: join(project, "render.yaml") })
    expect(output).toEqual({ title: "edit", output: "done", metadata: {} })
    expect(await calls()).toHaveLength(1)
  })

  it("validates bex's legacy bex.yml and every Blueprint a multiedit names, once each", async () => {
    await mkdir(join(project, "nested"))
    await writeFile(join(project, "bex.yml"), "services: []")
    await writeFile(join(project, "nested", "render.yaml"), "services: []")
    await after("multiedit", {
      file_path: "bex.yml",
      edits: [{ filePath: "nested/render.yaml" }, { filePath: "bex.yml" }, { filePath: "src/index.ts" }],
    })
    expect((await calls()).map((call) => call.args[2]).sort()).toEqual(
      [join(project, "bex.yml"), join(project, "nested", "render.yaml")].sort(),
    )
  })

  it("validates every surviving patched Blueprint and skips deleted files", async () => {
    await mkdir(join(project, "nested"))
    await writeFile(join(project, "render.yaml"), "INVALID")
    await writeFile(join(project, "nested", "render.yml"), "INVALID")
    const output = await after(
      "apply_patch",
      { patchText: "patch" },
      {
        files: [
          { type: "update", filePath: join(project, "render.yaml") },
          { type: "add", filePath: join(project, "nested", "render.yml") },
          { type: "delete", filePath: join(project, "deleted", "render.yaml") },
        ],
      },
    )
    expect(await calls()).toHaveLength(2)
    expect(output.metadata).toMatchObject({
      bexBlueprintValidation: {
        ok: false,
        results: [{ path: join(project, "render.yaml") }, { path: join(project, "nested", "render.yml") }],
      },
    })
  })

  it("follows a patch's moves when OpenCode gives no file metadata", async () => {
    await mkdir(join(project, "new"))
    await writeFile(join(project, "new", "render.yaml"), "services: []")
    await writeFile(join(project, "render.yml"), "services: []")
    const patchText = [
      "*** Begin Patch",
      "*** Update File: old/render.yaml",
      "*** Move to: new/render.yaml",
      "@@",
      "-old",
      "+new",
      "*** Add File: render.yml",
      "+services: []",
      "*** Delete File: deleted/render.yaml",
      "*** End Patch",
    ].join("\r\n")
    await after("apply_patch", { patchText })
    expect((await calls()).map((call) => call.args[2])).toEqual([join(project, "new", "render.yaml"), join(project, "render.yml")])
  })
})
