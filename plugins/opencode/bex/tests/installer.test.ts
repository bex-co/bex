// install.sh, the command bex's OpenCode setup contract gives, run as a user
// runs it: from this checkout (--source), from a git repository holding the
// plugin at plugins/opencode/bex, as it fetches bex-co/bex, and as packgen
// writes it for a repository of its own, which it downloads as a tarball with
// curl or wget and no git (w4/797).
import { execFile } from "node:child_process"
import { accessSync, constants } from "node:fs"
import { cp, mkdir, mkdtemp, readdir, readFile, rm, symlink, writeFile } from "node:fs/promises"
import { createServer, type Server } from "node:http"
import type { AddressInfo } from "node:net"
import { tmpdir } from "node:os"
import { delimiter, join, relative } from "node:path"
import { fileURLToPath } from "node:url"
import { promisify } from "node:util"
import { afterEach, describe, expect, it } from "vitest"

const exec = promisify(execFile)
const plugin = fileURLToPath(new URL("..", import.meta.url))
const installer = join(plugin, "install.sh")
const repoRoot = join(plugin, "../../..")
const roots: string[] = []
const servers: Server[] = []

afterEach(async () => {
  await Promise.all(servers.splice(0).map((server) => new Promise((resolve) => server.close(resolve))))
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

// Runs script as the contract's command does, piped to bash -s.
async function piped(script: string, args: string[], env: NodeJS.ProcessEnv, cwd: string) {
  const child = execFile("bash", ["-s", "--", ...args], { env, cwd })
  let stdout = ""
  let stderr = ""
  child.stdout!.on("data", (chunk) => (stdout += chunk))
  child.stderr!.on("data", (chunk) => (stderr += chunk))
  child.stdin!.end(script)
  const code = await new Promise<number | null>((resolve) => child.on("close", resolve))
  return { code, stdout, stderr }
}

// tool's path on this machine's PATH, if it has one.
function which(tool: string): string | undefined {
  if (tool === "node") return process.execPath
  for (const dir of (process.env.PATH ?? "").split(delimiter)) {
    try {
      accessSync(join(dir, tool), constants.X_OK)
      return join(dir, tool)
    } catch {}
  }
  return undefined
}

// A PATH holding bash, the runtime, the archive tools and fetch alone: no git.
async function toolsOnly(root: string, fetch: string[]) {
  const bin = join(root, "bin")
  await mkdir(bin)
  for (const tool of ["bash", "node", "tar", "gzip", "find", "head", "mktemp", "rm", ...fetch]) {
    const found = which(tool)
    if (found) await symlink(found, join(bin, tool))
  }
  return bin
}

// Serves file at path, as GitHub serves a repository's tarball, and returns its URL.
async function serve(file: string, path: string) {
  const server = createServer(async (req, res) => {
    if (req.url !== path) return void res.writeHead(404).end()
    res.writeHead(200, { "content-type": "application/x-gzip" }).end(await readFile(file))
  })
  servers.push(server)
  await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve))
  return `http://127.0.0.1:${(server.address() as AddressInfo).port}${path}`
}

const userConfig = {
  $schema: "https://opencode.ai/config.json",
  model: "anthropic/claude-sonnet-4-5",
  mcp: { github: { type: "remote", url: "https://example.invalid/github/mcp", enabled: true } },
}

async function expectInstalled(target: string) {
  const skills = (await readdir(join(target, "skills"))).sort()
  expect(skills).toEqual((await readdir(join(plugin, "assets", "opencode", "skills"))).sort())
  expect(skills.filter((name) => name.startsWith("bex-"))).toHaveLength(21)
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
    const run = await piped(await readFile(installer, "utf8"), ["--enable-mcp"], env, root)
    expect(run.code, run.stderr).toBe(0)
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

// The repository w4/785's layout choice creates, as `go run ./hack/plugins
// -opencode-plugin` writes it: its installer downloads the repository's
// tarball as GitHub serves it and installs the plugin from it, on a PATH with
// no git, as Render's installer needs only curl or wget.
describe("install.sh of a repository of its own", () => {
  const layouts = {
    own: { source: "bex-co/bex-opencode-plugin", dir: "." },
    shared: { source: "bex-co/bex-plugins", dir: "plugins/opencode/bex" },
  }

  // Writes layout's repository as GitHub's tarball of main holds it, serves
  // it, and returns its installer and the tarball's URL.
  async function repository(root: string, layout: (typeof layouts)[keyof typeof layouts]) {
    const name = layout.source.split("/")[1]
    const tree = join(root, "src", `${name}-main`)
    await exec(
      "go",
      ["run", "./hack/plugins", "-opencode-plugin", tree, "-opencode-source", layout.source, "-opencode-dir", layout.dir],
      { cwd: join(repoRoot, "lego/cli") },
    )
    const archive = join(root, "main.tar.gz")
    await exec("tar", ["-czf", archive, "-C", join(root, "src"), `${name}-main`])
    const script = await readFile(join(tree, layout.dir, "install.sh"), "utf8")
    expect(script).toContain(`https://github.com/${layout.source}/archive/refs/heads/main.tar.gz`)
    expect(script).not.toMatch(/\bgit\b/)
    return { script, url: await serve(archive, `/${layout.source}/archive/refs/heads/main.tar.gz`) }
  }

  function bare(root: string, bin: string, url: string) {
    return { PATH: bin, HOME: join(root, "home"), XDG_CONFIG_HOME: join(root, "config"), BEX_OPENCODE_PLUGIN_TARBALL_URL: url }
  }

  for (const [layout, fetch] of [
    ["own", "curl"],
    ["shared", "curl"],
    ["own", "wget"],
  ] as const) {
    it.skipIf(!which(fetch))(
      `installs from ${layout === "own" ? "its own repository" : "a shared repository"} with ${fetch} and no git`,
      async () => {
        const root = await tempRoot()
        const { script, url } = await repository(root, layouts[layout])
        const bin = await toolsOnly(root, [fetch])
        const target = join(root, "config", "opencode")
        await mkdir(target, { recursive: true })
        await writeFile(join(target, "opencode.json"), JSON.stringify(userConfig))

        const run = await piped(script, ["--enable-mcp"], bare(root, bin, url), root)
        expect(run.code, run.stderr).toBe(0)
        expect(run.stdout).toContain("Restart OpenCode")
        await expectInstalled(target)
      },
      300_000,
    )
  }

  it("refuses without curl or wget", async () => {
    const root = await tempRoot()
    const { script, url } = await repository(root, layouts.own)
    const run = await piped(script, [], bare(root, await toolsOnly(root, []), url), root)
    expect(run.code).toBe(1)
    expect(run.stderr).toContain("Install requires curl or wget.")
    await expect(readdir(join(root, "config"))).rejects.toMatchObject({ code: "ENOENT" })
  }, 300_000)
})
