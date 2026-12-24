// Install the plugin with install.sh into an isolated OpenCode, start real
// OpenCode on it, and check what it loaded: the 21 bex skills, both commands,
// the bex agent, the bex_validate_blueprint tool and the bex MCP server's
// config. A scripted local model then drives skills, the validation tool and
// the hook, against a fake bex CLI, with no model charges and no bex account.
// Adapted from Render's scripts/test-integration.mjs
// (render-oss/render-opencode-plugin, MIT), for its GitHub installer flow.
//
//   npm install --prefix /tmp/opencode-cli opencode-ai@1.19.6
//   OPENCODE_BIN=/tmp/opencode-cli/node_modules/.bin/opencode npm run test:integration
import assert from "node:assert/strict"
import { execFile, spawn } from "node:child_process"
import { chmod, mkdir, mkdtemp, readdir, readFile, realpath, rm, writeFile } from "node:fs/promises"
import { createServer } from "node:http"
import { tmpdir } from "node:os"
import { dirname, join, resolve } from "node:path"
import { fileURLToPath } from "node:url"
import { promisify } from "node:util"

const run = promisify(execFile)
const plugin = resolve(dirname(fileURLToPath(import.meta.url)), "..")
const root = await realpath(await mkdtemp(join(tmpdir(), "bex-opencode-integration-")))
const cli = process.env.OPENCODE_BIN || "opencode"
let scenario = []
let modelError
let succeeded = false

// Only tool-enabled turns consume the script; OpenCode also requests session titles.
const model = createServer(async (request, response) => {
  try {
    let body = ""
    for await (const chunk of request) body += chunk
    const input = JSON.parse(body)
    const call = input.tools?.length ? scenario.shift() : undefined
    if (call) assert(input.tools.some((t) => t.function.name === call[0]), `Tool unavailable: ${call[0]}`)
    response.writeHead(200, { "Content-Type": "text/event-stream" })
    const send = (delta, finish_reason = null) =>
      response.write(
        `data: ${JSON.stringify({
          id: "integration",
          object: "chat.completion.chunk",
          created: 1,
          model: input.model,
          choices: [{ index: 0, delta, finish_reason }],
        })}\n\n`,
      )
    send({ role: "assistant", content: "" })
    send(
      call
        ? {
            tool_calls: [
              {
                index: 0,
                id: `call_${Date.now()}`,
                type: "function",
                function: { name: call[0], arguments: JSON.stringify(call[1]) },
              },
            ],
          }
        : { content: "Integration test complete." },
    )
    send({}, call ? "tool_calls" : "stop")
    response.end("data: [DONE]\n\n")
  } catch (error) {
    modelError = error
    response.writeHead(500).end("Local test model failed")
  }
})

async function listen(server) {
  await new Promise((done, fail) => {
    server.once("error", fail)
    server.listen(0, "127.0.0.1", done)
  })
  return server.address().port
}

async function freePort() {
  const server = createServer()
  const port = await listen(server)
  await new Promise((done) => server.close(done))
  return port
}

async function calls(path) {
  try {
    return (await readFile(path, "utf8"))
      .trim()
      .split("\n")
      .filter(Boolean)
      .map((line) => JSON.parse(line))
  } catch (error) {
    if (error.code === "ENOENT") return []
    throw error
  }
}

function environment(base, configDir, log) {
  const env = {
    ...process.env,
    HOME: join(base, "home"),
    OPENCODE_TEST_HOME: join(base, "home"),
    OPENCODE_CONFIG_DIR: configDir,
    XDG_CONFIG_HOME: join(base, "config"),
    XDG_DATA_HOME: join(base, "data"),
    XDG_CACHE_HOME: join(base, "cache"),
    XDG_STATE_HOME: join(base, "state"),
    OPENCODE_DISABLE_PROJECT_CONFIG: "1",
    OPENCODE_DISABLE_AUTOUPDATE: "1",
    OPENCODE_DISABLE_MODELS_FETCH: "1",
    OPENCODE_DISABLE_DEFAULT_PLUGINS: "1",
    OPENCODE_DISABLE_EXTERNAL_SKILLS: "1",
    OPENCODE_DISABLE_AUTOCOMPACT: "1",
    OPENCODE_DISABLE_LSP_DOWNLOAD: "1",
    OPENCODE_AUTH_CONTENT: "{}",
    // OpenCode installs @opencode-ai/plugin into each config directory with
    // npm's Arborist, which audits by default: working out which published
    // versions of the plugin and its SDK the advisories reach costs OpenCode's
    // runtime 40 s or more of CPU per directory, for a report nothing reads.
    npm_config_audit: "false",
    PATH: `${join(root, "bin")}:${process.env.PATH}`,
    BEX_PLUGIN_TEST_LOG: log,
    // A stand-in, never sent: the bex server stays disabled.
    BEX_API_KEY: "bex-integration-test-key",
  }
  return env
}

async function exercise(modelPort) {
  const base = join(root, "github")
  const cfg = join(base, "opencode")
  const project = join(base, "project")
  const serverCwd = join(base, "server-cwd")
  const log = join(base, "bex-calls.jsonl")
  for (const path of [cfg, project, serverCwd]) await mkdir(path, { recursive: true })
  const env = environment(base, cfg, log)

  const modelDefinition = {
    name: "Local integration model",
    attachment: false,
    reasoning: false,
    temperature: false,
    tool_call: true,
    release_date: "2025-01-01",
    limit: { context: 100000, output: 10000 },
    cost: { input: 0, output: 0 },
    options: {},
  }
  const config = {
    $schema: "https://opencode.ai/config.json",
    formatter: false,
    lsp: false,
    share: "disabled",
    model: "review/review-model",
    small_model: "review/review-model",
    enabled_providers: ["review"],
    permission: { edit: "allow", read: "allow", skill: "allow", external_directory: "deny" },
    provider: {
      review: {
        id: "review",
        name: "Local test model",
        env: [],
        npm: "@ai-sdk/openai-compatible",
        models: {
          "review-model": { ...modelDefinition, id: "review-model" },
          "gpt-review": { ...modelDefinition, id: "gpt-review" },
        },
        options: { apiKey: "local-test-only", baseURL: `http://127.0.0.1:${modelPort}/v1` },
      },
    },
  }
  // The user's own settings, which the installer merges into rather than replaces.
  await writeFile(join(cfg, "opencode.json"), JSON.stringify(config))
  await run("bash", [join(plugin, "install.sh"), "--source", plugin, "--config-dir", cfg, "--enable-mcp"], { env })
  const installed = JSON.parse(await readFile(join(cfg, "opencode.json"), "utf8"))
  const mcp = JSON.parse(await readFile(join(plugin, "assets", "mcp.json"), "utf8"))
  assert.deepEqual(installed, { ...config, mcp: { bex: mcp } })
  // Started with no BEX_API_KEY, bex's server would answer 401 to every
  // connection: OpenCode keeps the config, so turn the server off rather
  // than wait on production from CI.
  await writeFile(join(cfg, "opencode.json"), JSON.stringify({ ...installed, mcp: { bex: { ...mcp, enabled: false } } }))
  await writeFile(join(serverCwd, "render.yaml"), "INVALID server working directory\n")

  const port = await freePort()
  const server = spawn(cli, ["serve", "--hostname", "127.0.0.1", "--port", String(port)], { env, cwd: serverCwd })
  let serverOutput = ""
  server.stdout.on("data", (chunk) => {
    serverOutput += chunk
  })
  server.stderr.on("data", (chunk) => {
    serverOutput += chunk
  })
  const api = async (path, body) => {
    const response = await fetch(`http://127.0.0.1:${port}${path}`, {
      method: body === undefined ? "GET" : "POST",
      headers: { "Content-Type": "application/json", "x-opencode-directory": project },
      body: body === undefined ? undefined : JSON.stringify(body),
      // The first request waits while OpenCode installs @opencode-ai/plugin
      // into the config directory for the plugin.
      signal: AbortSignal.timeout(240000),
    })
    const text = await response.text()
    assert(response.ok, `${path}: ${response.status} ${text.slice(0, 500)}`)
    return JSON.parse(text)
  }
  try {
    let ready = false
    for (let attempt = 0; attempt < 120; attempt++) {
      assert.equal(server.exitCode, null, `OpenCode exited: ${serverOutput.slice(-2000)}`)
      // OpenCode leaves a request it accepts before it prints this line
      // unanswered until the request times out.
      if (serverOutput.includes("opencode server listening on")) {
        try {
          await api("/global/health")
          ready = true
          break
        } catch {}
      }
      await new Promise((done) => setTimeout(done, 250))
    }
    assert(ready, "OpenCode did not start")

    const skills = await api("/skill")
    const names = await readdir(join(plugin, "assets", "opencode", "skills"))
    assert.equal(names.length, 21)
    assert.deepEqual(
      skills
        .filter((s) => s.name.startsWith("bex-"))
        .map((s) => s.name)
        .sort(),
      names.sort(),
    )
    const commands = await api("/command")
    for (const name of ["deploy-to-bex", "check-bex-status"]) assert(commands.some((c) => c.name === name), `command ${name}`)
    assert((await api("/agent")).some((a) => a.name === "bex"), "agent bex")
    assert((await api("/experimental/tool/ids")).includes("bex_validate_blueprint"), "tool bex_validate_blueprint")
    const resolved = await api("/config")
    assert.equal(resolved.mcp?.bex?.url, mcp.url, "OpenCode's resolved config carries the bex MCP server")
    // OpenCode fills {env:BEX_API_KEY} from the environment it started in.
    assert.deepEqual(resolved.mcp.bex.headers, { Authorization: "Bearer bex-integration-test-key" })
    console.log("OpenCode loaded 21 bex skills, both commands, the bex agent, bex_validate_blueprint and the bex MCP config")

    async function test(name, script, expectedPaths, modelID = "review-model", verify = () => {}) {
      const before = (await calls(log)).length
      scenario = [...script]
      modelError = undefined
      const session = await api("/session", {})
      await api(`/session/${session.id}/message`, {
        parts: [{ type: "text", text: "Run the scripted integration test." }],
        model: { providerID: "review", modelID },
      })
      if (modelError) throw modelError
      assert.equal(scenario.length, 0, `${name}: not all scripted tools ran`)
      const parts = (await api(`/session/${session.id}/message`)).flatMap((m) => m.parts).filter((p) => p.type === "tool")
      for (const part of parts) assert.equal(part.state.status, "completed", `${name}: ${JSON.stringify(part.state)}`)
      const actual = (await calls(log)).slice(before)
      assert.deepEqual(
        actual.map((c) => c.args[2]).sort(),
        expectedPaths.map((p) => resolve(project, p)).sort(),
        `${name}: validation call count or filename`,
      )
      for (const call of actual) {
        assert.deepEqual(call.args, ["blueprints", "validate", call.args[2], "--output", "json"])
        assert.equal(call.cwd, dirname(call.args[2]))
        assert.equal(call.exists, true)
      }
      verify(parts, actual)
      console.log(`${name} passed`)
    }

    const yaml = join(project, "render.yaml")
    await writeFile(yaml, "services: []\n")
    await test("skill loading", [["skill", { name: "bex-deploy" }]], [], "review-model", (parts) => {
      assert(parts.some((p) => p.tool === "skill" && p.state.output.includes("bex")))
    })
    const valid = (parts, actual) => {
      assert.equal(parts.at(-1).state.metadata.ok, true)
      assert(actual.every((c) => c.valid))
    }
    await test("relative validation from the session directory", [["bex_validate_blueprint", { path: "render.yaml" }]], [yaml], "review-model", valid)
    const failed = (parts) => {
      const part = parts.find((p) => p.state.metadata.bexBlueprintValidation)
      assert(part && part.state.output.includes("invalid blueprint"), "the agent must see the validation failure")
      assert.equal(part.state.metadata.bexBlueprintValidation.ok, false)
    }
    await test("write hook reports a validation failure", [["write", { filePath: yaml, content: "INVALID\n" }]], [yaml], "review-model", failed)
    await test("read skips validation", [["read", { filePath: yaml }]], [])
    await test(
      "edit hook",
      [
        ["read", { filePath: yaml }],
        ["edit", { filePath: yaml, oldString: "INVALID", newString: "services: []" }],
      ],
      [yaml],
      "review-model",
      (_, actual) => assert(actual[0].valid),
    )
    await test(
      "GPT apply_patch hook",
      [["apply_patch", { patchText: `*** Begin Patch\n*** Update File: ${yaml}\n@@\n-services: []\n+INVALID\n*** End Patch` }]],
      [yaml],
      "gpt-review",
      failed,
    )

    for (const [command, skill] of [
      ["check-bex-status", "bex-monitor"],
      ["deploy-to-bex", "bex-deploy"],
    ]) {
      scenario = [["skill", { name: skill }]]
      const session = await api("/session", {})
      await api(`/session/${session.id}/command`, { command, arguments: "", model: "review/review-model" })
      if (modelError) throw modelError
      const children = await api(`/session/${session.id}/children`)
      const messages = (await Promise.all(children.map((c) => api(`/session/${c.id}/message`)))).flat()
      assert(messages.some((m) => m.info.agent === "bex"), `/${command} runs in the bex agent`)
      assert(
        messages
          .flatMap((m) => m.parts)
          .some((p) => p.tool === "skill" && p.state.status === "completed" && p.state.input.name === skill),
        `/${command} loads ${skill}`,
      )
      assert.equal(scenario.length, 0)
      console.log(`/${command} delegates to @bex and loads ${skill}`)
    }
  } finally {
    server.kill("SIGTERM")
    if (server.exitCode === null) {
      await new Promise((done) => {
        const timeout = setTimeout(() => {
          server.kill("SIGKILL")
          done()
        }, 5000)
        server.once("exit", () => {
          clearTimeout(timeout)
          done()
        })
      })
    }
    await writeFile(join(base, "server.log"), serverOutput)
  }
}

try {
  console.log(`Testing OpenCode ${(await run(cli, ["--version"])).stdout.trim()}`)
  await mkdir(join(root, "bin"))
  const bex = join(root, "bin", "bex")
  await writeFile(
    bex,
    `#!${process.execPath}\nconst fs = require('node:fs');\nconst args = process.argv.slice(2);\nconst exists = fs.existsSync(args[2]);\nconst valid = exists && !fs.readFileSync(args[2], 'utf8').includes('INVALID');\nfs.appendFileSync(process.env.BEX_PLUGIN_TEST_LOG, JSON.stringify({args,cwd:process.cwd(),exists,valid})+'\\n');\nconsole.log(valid ? 'valid blueprint' : 'invalid blueprint');\nprocess.exitCode = valid ? 0 : 1;\n`,
  )
  await chmod(bex, 0o755)
  await exercise(await listen(model))
  succeeded = true
  console.log("install.sh's plugin passed every real OpenCode integration check.")
} finally {
  model.closeAllConnections()
  await new Promise((done) => model.close(done))
  if (succeeded && !process.env.OPENCODE_INTEGRATION_KEEP) await rm(root, { recursive: true, force: true })
  else console.log(`Integration artifacts: ${root}`)
}
