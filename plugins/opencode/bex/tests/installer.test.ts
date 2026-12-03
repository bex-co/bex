// install.sh, the command bex's OpenCode setup contract gives, run as a user
// runs it: from this checkout (--source) and from a git repository holding the
// plugin at plugins/opencode/bex, as it fetches bex-co/bex.
import { execFile } from "node:child_process"
import { cp, mkdir, mkdtemp, readdir, readFile, rm, writeFile } from "node:fs/promises"
import { tmpdir } from "node:os"
import { join, relative } from "node:path"
import { fileURLToPath } from "node:url"
import { promisify } from "node:util"
import { afterEach, describe, expect, it } from "vitest"

const exec = promisify(execFile)
const plugin = fileURLToPath(new URL("..", import.meta.url))
const installer = join(plugin, "install.sh")
const roots: string[] = []

afterEach(async () => {
  await Promise.all(roots.splice(0).map((path) => rm(path, { recursive: true, force: true })))
})

async function tempRoot() {
  const root = await mkdtemp(join(tmpdir(), "bex-opencode-install-"))
  roots.push(root)
  return root
}

async function files(dir: string): Promise<string[]> {
  const entries = await readdir(dir, { recursive: true, withFileTypes: true })
  return entries.filter((e) => e.isFile()).map((e) => relative(dir, join(e.parentPath, e.name)))
}

// OpenCode's XDG location under a throwaway root, with no other config.
function environment(root: string, extra: Record<string, string> = {}) {
  const env: NodeJS.ProcessEnv = { ...process.env, HOME: join(root, "home"), XDG_CONFIG_HOME: join(root, "config"), ...extra }
  delete env.OPENCODE_CONFIG_DIR
  return env
}

const userConfig = {
  $schema: "https://opencode.ai/config.json",
  model: "anthropic/claude-sonnet-4-5",
  mcp: { github: { type: "remote", url: "https://example.invalid/github/mcp", enabled: true } },
}

async function expectInstalled(target: string) {
  const skills = (await readdir(join(target, "skills"))).sort()
  expect(skills).toEqual((await readdir(join(plugin, "assets", "opencode", "skills"))).sort())
  expect(skills.filter((name) => name.startsWith("bex-"))).toHaveLength(20)
  expect((await files(join(target, "skills"))).sort()).toEqual((await files(join(plugin, "assets", "opencode", "skills"))).sort())
  expect(await readFile(join(target, "plugins", "bex.ts"), "utf8")).toBe(
    await readFile(join(plugin, "assets", "opencode", "plugins", "bex.ts"), "utf8"),
  )
  expect((await readdir(join(target, "commands"))).sort()).toEqual(["check-bex-status.md", "deploy-to-bex.md"])
  expect(await readdir(join(target, "agents"))).toEqual(["bex.md"])
  const config = JSON.parse(await readFile(join(target, "opencode.json"), "utf8"))
  expect(config).toEqual({
    ...userConfig,
    mcp: { ...userConfig.mcp, bex: JSON.parse(await readFile(join(plugin, "assets", "mcp.json"), "utf8")) },
  })
}

describe("install.sh", () => {
  it("installs from a checkout into OpenCode's XDG config, keeps the user's settings, and reruns as a no-op", async () => {
    const root = await tempRoot()
    const target = join(root, "config", "opencode")
    await mkdir(target, { recursive: true })
    await writeFile(join(target, "opencode.json"), `${JSON.stringify(userConfig, null, 2)}\n`)
    const env = environment(root)

    const first = await exec("bash", [installer, "--source", plugin, "--enable-mcp"], { env })
    expect(first.stdout).toContain(`wrote ${join(target, "opencode.json")}`)
    expect(first.stdout).toContain("Restart OpenCode")
    await expectInstalled(target)

    const before = new Map<string, string>()
    for (const file of await files(target)) before.set(file, await readFile(join(target, file), "utf8"))
    const second = await exec("bash", [installer, "--source", plugin, "--enable-mcp"], { env })
    expect(second.stdout).not.toMatch(/^(wrote|removed) /m)
    expect(second.stdout).toContain(`skipped unchanged or user-owned ${join(target, "opencode.json")}`)
    for (const file of await files(target)) expect(await readFile(join(target, file), "utf8")).toBe(before.get(file))
    expect(before.size).toBe((await files(target)).length)
  })

  it("keeps an existing bex server until --force, and changes nothing on --dry-run", async () => {
    const root = await tempRoot()
    const target = join(root, "config", "opencode")
    await mkdir(target, { recursive: true })
    const own = { mcp: { bex: { type: "remote", url: "https://example.invalid/mcp", enabled: false } } }
    await writeFile(join(target, "opencode.json"), JSON.stringify(own))
    const env = environment(root)

    await exec("bash", [installer, "--source", plugin, "--enable-mcp", "--dry-run"], { env })
    expect(await readdir(target)).toEqual(["opencode.json"])

    await exec("bash", [installer, "--source", plugin, "--enable-mcp"], { env })
    expect(JSON.parse(await readFile(join(target, "opencode.json"), "utf8"))).toEqual(own)

    await exec("bash", [installer, "--source", plugin, "--enable-mcp", "--force"], { env })
    expect(JSON.parse(await readFile(join(target, "opencode.json"), "utf8")).mcp.bex.url).toBe("https://api.bex.co/mcp")
  })

  it("installs without the MCP server unless --enable-mcp, into --config-dir", async () => {
    const root = await tempRoot()
    const target = join(root, "elsewhere")
    await exec("bash", [installer, "--source", plugin, "--config-dir", target], { env: environment(root) })
    expect(await readdir(join(target, "skills"))).toContain("bex-deploy")
    await expect(readFile(join(target, "opencode.json"))).rejects.toMatchObject({ code: "ENOENT" })
  })

  it("fetches the plugin directory from the repository with git", async () => {
    const root = await tempRoot()
    const repo = join(root, "repo")
    const dir = join(repo, "plugins", "opencode", "bex")
    await mkdir(dir, { recursive: true })
    for (const entry of ["assets", "install.sh"]) await cp(join(plugin, entry), join(dir, entry), { recursive: true })
    await mkdir(join(repo, "lego"))
    await writeFile(join(repo, "lego", "unrelated.txt"), "not part of the plugin\n")
    const git = (...args: string[]) => exec("git", ["-C", repo, ...args])
    await git("init", "--quiet", "--initial-branch", "main")
    await git("config", "uploadpack.allowFilter", "true")
    await git("add", ".")
    await git("-c", "user.name=test", "-c", "user.email=test@example.invalid", "commit", "--quiet", "-m", "plugin")

    const target = join(root, "config", "opencode")
    await mkdir(target, { recursive: true })
    await writeFile(join(target, "opencode.json"), JSON.stringify(userConfig))
    const env = environment(root, { BEX_OPENCODE_PLUGIN_REPOSITORY: `file://${repo}` })
    // Piped to bash, as the contract's command runs it.
    const script = await readFile(installer, "utf8")
    const child = execFile("bash", ["-s", "--", "--enable-mcp"], { env, cwd: root })
    child.stdin!.end(script)
    const code = await new Promise<number | null>((resolve) => child.on("exit", resolve))
    expect(code).toBe(0)
    await expectInstalled(target)
  })

  it("refuses an unknown option", async () => {
    const root = await tempRoot()
    await expect(exec("bash", [installer, "--mcp"], { env: environment(root) })).rejects.toMatchObject({
      code: 1,
      stderr: expect.stringContaining("Unknown option: --mcp"),
    })
  })
})
