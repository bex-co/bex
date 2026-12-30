/*
 * Copyright 2026.
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

// Shared driver test fixtures: a hermetic AgentDriverConfig pointing at the
// fixture ACP agent, the signed-grant key pair, the child environment, and a
// seeded bare Git remote.

import assert from "node:assert/strict";
import { execFileSync, spawn } from "node:child_process";
import { generateKeyPairSync, randomUUID, sign } from "node:crypto";
import { existsSync } from "node:fs";
import { mkdtemp, mkdir, readFile, rm, writeFile } from "node:fs/promises";
import { createServer } from "node:http";
import type { AddressInfo } from "node:net";
import { tmpdir } from "node:os";
import path from "node:path";
import { setTimeout as sleep } from "node:timers/promises";
import { fileURLToPath } from "node:url";
import {
  modelProxyPlaceholder,
  type AgentDriverConfig,
} from "../src/config.js";
import { agentEnvironment } from "../src/credentials.js";

const here = path.dirname(fileURLToPath(import.meta.url));
export const fixture = path.join(here, "..", "fixtures", "acp-agent.mjs");
const grantKeys = generateKeyPairSync("ed25519");
const grantPublicKey = (
  grantKeys.publicKey.export({ format: "jwk" }) as JsonWebKey
).x!;

export function turnGrant(sessionID = "ags-test"): string {
  const now = Math.floor(Date.now() / 1000);
  const body = Buffer.from(
    JSON.stringify({
      ses: sessionID,
      act: "turn",
      iat: now,
      exp: now + 30,
      jti: randomUUID(),
    }),
  ).toString("base64url");
  return `${body}.${sign(null, Buffer.from(body), grantKeys.privateKey).toString("base64url")}`;
}

export type TestConfig = AgentDriverConfig & { root: string };

export async function tempConfig(
  overrides: Partial<TestConfig> = {},
): Promise<TestConfig> {
  const root = await mkdtemp(path.join(tmpdir(), "bex-agent-driver-"));
  const workspace = path.join(root, "workspace");
  await mkdir(workspace);
  return {
    command: process.execPath,
    args: [fixture],
    profile: "test",
    model: "",
    sessionConfig: {},
    nodeRuntime: "",
    cwd: workspace,
    prompt: "Make the requested change and commit it.",
    branch: "",
    repoUrl: "",
    baseBranch: "",
    repository: "",
    githubCli: true,
    githubCliLevel: "workspace",
    contextJson: "",
    originalTask: "",
    deliver: false,
    gitName: "bex agent",
    gitEmail: "agent@bex.co",
    existingSessionId: "",
    persistSession: true,
    listenHost: "127.0.0.1",
    listenPort: 0,
    sessionLogPath: path.join(root, "session.jsonl"),
    statusPath: path.join(root, "status.json"),
    prRecordPath: path.join(root, "pull-request.json"),
    spawnUrl: "",
    existingPrUrl: "",
    existingPrNumber: null,
    existingPrState: "open",
    prTakeover: false,
    reviewPrNumber: null,
    reviewCommit: "",
    reviewRecordPath: path.join(root, "review.json"),
    turn: 1,
    exitAfterTurn: false,
    editor: false,
    // Only a turn that hangs meets these bounds. A healthy fixture turn takes
    // under a second, but seconds on a machine as busy as a ship gate's: a
    // test about a bound sets its own.
    turnTimeoutMs: 60_000,
    turnIdleTimeoutMs: 60_000,
    toolCallTimeoutMs: 60_000,
    credentialEnvName: "ANTHROPIC_API_KEY",
    modelCredential: modelProxyPlaceholder("ags-test"),
    sessionID: "ags-test",
    grantPublicKey,
    agentEnv: {},
    modelBaseUrl: "",
    modelBaseUrlEnvName: "",
    networkTier: "",
    secretValues: new Map(),
    prebuilt: "",
    root,
    ...overrides,
  };
}

export function childEnv(config: AgentDriverConfig): Record<string, string> {
  return agentEnvironment(config, {});
}

// until waits for the event a test means, however long a busy machine takes to
// get there, and fails naming it after a minute. It runs on the real clock
// also in a test that moves the driver's by hand (t.mock.timers).
export async function until(event: string, seen: () => boolean) {
  const start = performance.now();
  while (!seen()) {
    assert.ok(performance.now() - start < 60_000, `never came: ${event}`);
    await sleep(10);
  }
}

// heldStep is a setup step that runs until the test ends it, so a test that
// moves the driver's clock says how long the step took. One never ended fails
// after about a minute.
export function heldStep(root: string, name: string) {
  const started = path.join(root, `${name}-started`);
  const ended = path.join(root, `${name}-ended`);
  return {
    step: {
      name,
      run: `touch '${started}'; for i in $(seq 3000); do [ -e '${ended}' ] && exit; sleep 0.02; done; exit 1`,
    },
    running: () => until(`step ${name}'s start`, () => existsSync(started)),
    end: () => writeFile(ended, ""),
  };
}

// git runs a test-side Git command (unhardened, unlike the driver's own).
export function git(cwd: string, args: string[]): string {
  return execFileSync("git", args, { cwd, stdio: "pipe" }).toString().trim();
}

// missingObjects lists the objects the checkout's history names but does not
// hold: in a filtered clone, the files it left on origin.
export function missingObjects(cwd: string): string[] {
  return git(cwd, ["rev-list", "--objects", "--missing=print", "--all"])
    .split("\n")
    .filter((line) => line.startsWith("?"))
    .map((line) => line.slice(1));
}

// seedBareRemote creates `root/remote.git`, a bare origin whose main branch
// holds one seed commit, and returns its path.
export async function seedBareRemote(root: string): Promise<string> {
  const remote = path.join(root, "remote.git");
  await mkdir(remote);
  git(remote, ["init", "--bare", "--initial-branch=main"]);
  const seed = path.join(root, "seed");
  await mkdir(seed);
  git(seed, ["init", "--initial-branch=main"]);
  git(seed, ["config", "user.email", "seed@bex.co"]);
  git(seed, ["config", "user.name", "seed"]);
  await writeFile(path.join(seed, "README.md"), "seed\n");
  git(seed, ["add", "-A"]);
  git(seed, ["commit", "-m", "seed"]);
  git(seed, ["push", remote, "main"]);
  return remote;
}

// GitHttpServer serves the bare repositories under a directory over Git's
// smart HTTP protocol, through `git http-backend`, the way the session Git
// proxy relays GitHub's. requests lists what it answered, one line per HTTP
// request, each a credential mint on the proxy: `GET info/refs` opens every
// Git command's conversation with the remote, so counting those counts the
// commands.
export interface GitHttpServer {
  url(repository: string): string;
  requests: string[];
  connections(): number;
  close(): Promise<void>;
}

export async function serveGitOverHttp(root: string): Promise<GitHttpServer> {
  const requests: string[] = [];
  const server = createServer((req, res) => {
    const url = new URL(req.url ?? "/", "http://git.test");
    requests.push(
      `${req.method} ${url.pathname.split("/").slice(2).join("/")}`,
    );
    const header = (name: string) => {
      const value = req.headers[name];
      return typeof value === "string" ? value : "";
    };
    const backend = spawn("git", ["http-backend"], {
      env: {
        PATH: process.env.PATH ?? "/usr/bin:/bin",
        GIT_CONFIG_NOSYSTEM: "1",
        GIT_CONFIG_GLOBAL: "/dev/null",
        GIT_PROJECT_ROOT: root,
        GIT_HTTP_EXPORT_ALL: "1",
        // http-backend accepts pushes from an authenticated user only.
        REMOTE_USER: "agent",
        REQUEST_METHOD: req.method ?? "GET",
        PATH_INFO: decodeURIComponent(url.pathname),
        QUERY_STRING: url.search.slice(1),
        CONTENT_TYPE: header("content-type"),
        HTTP_CONTENT_ENCODING: header("content-encoding"),
        GIT_PROTOCOL: header("git-protocol"),
      },
      stdio: ["pipe", "pipe", "ignore"],
    });
    // A client that hangs up mid-request must not leave the backend waiting
    // for the rest of its body, and a backend that exits early must not
    // crash the test on the write.
    res.on("close", () => backend.kill());
    backend.stdin.on("error", () => undefined);
    req.pipe(backend.stdin);
    // A CGI response: header lines, a blank line, then the body.
    let head = Buffer.alloc(0);
    let started = false;
    backend.stdout.on("data", (chunk: Buffer) => {
      if (started) {
        res.write(chunk);
        return;
      }
      head = Buffer.concat([head, chunk]);
      const end = head.indexOf("\r\n\r\n");
      if (end < 0) return;
      let status = 200;
      for (const line of head.subarray(0, end).toString().split("\r\n")) {
        const at = line.indexOf(":");
        const name = line.slice(0, at).trim();
        const value = line.slice(at + 1).trim();
        if (name.toLowerCase() === "status")
          status = Number(value.split(" ")[0]);
        else res.setHeader(name, value);
      }
      res.writeHead(status);
      started = true;
      res.write(head.subarray(end + 4));
    });
    backend.stdout.on("end", () => res.end());
  });
  await new Promise<void>((resolve) =>
    server.listen(0, "127.0.0.1", () => resolve()),
  );
  const { port } = server.address() as AddressInfo;
  return {
    url: (repository) => `http://127.0.0.1:${port}/${repository}`,
    requests,
    connections: () =>
      requests.filter((request) => request === "GET info/refs").length,
    close: () =>
      new Promise<void>((resolve) => {
        server.closeAllConnections();
        server.close(() => resolve());
      }),
  };
}

// largeFile is a file's contents just over the session clone's 1 MiB limit
// (git-setup.ts's sessionCloneFilter), which a clone leaves on origin.
export const largeFile = "x".repeat(1024 * 1024 + 1);

// An origin served over smart HTTP, as the session Git proxy serves GitHub's,
// that answers filtered fetches the way GitHub does. Its main branch has two
// versions of app.txt, and its history a file larger than the session clone's
// limit, large.bin, which the latest commit deleted: a fresh clone lacks it
// and nothing else. The server runs in this process: a Git command that talks
// to it must not block the event loop, so run those asynchronously
// (git-setup.ts's git), never through git below.
export async function httpRemote(t: { after(fn: () => unknown): void }) {
  const root = await mkdtemp(path.join(tmpdir(), "bex-agent-git-http-"));
  const repos = path.join(root, "repos");
  await mkdir(repos);
  const remote = await seedBareRemote(repos);
  git(remote, ["config", "uploadpack.allowFilter", "true"]);
  git(remote, ["config", "uploadpack.allowAnySHA1InWant", "true"]);
  await pushToRemote(root, remote, "main", {
    "app.txt": "two\n",
    "large.bin": largeFile,
  });
  await pushToRemote(root, remote, "main", {
    "app.txt": "three\n",
    "large.bin": null,
  });
  const server = await serveGitOverHttp(repos);
  t.after(() => server.close());
  const cwd = path.join(root, "workspace");
  await mkdir(cwd);
  return { root, remote, server, cwd, repoUrl: server.url("remote.git") };
}

// pushToRemote commits files onto a branch of the bare remote, from a clone
// of its own, and returns the commit. A file whose contents are null is
// deleted.
export async function pushToRemote(
  root: string,
  remote: string,
  branch: string,
  files: Record<string, string | null>,
): Promise<string> {
  const clone = await mkdtemp(path.join(root, "push-"));
  git(clone, ["clone", "-q", remote, "."]);
  git(clone, ["config", "user.email", "dev@bex.co"]);
  git(clone, ["config", "user.name", "dev"]);
  git(clone, ["checkout", "-q", "-B", branch]);
  for (const [name, contents] of Object.entries(files)) {
    if (contents === null) await rm(path.join(clone, name));
    else await writeFile(path.join(clone, name), contents);
  }
  git(clone, ["add", "-A"]);
  git(clone, ["commit", "-q", "-m", `update ${Object.keys(files).join(", ")}`]);
  git(clone, ["push", "-q", "origin", `HEAD:refs/heads/${branch}`]);
  return git(clone, ["rev-parse", "HEAD"]);
}

// promptsSent reads the prompt texts the fixture agent logged, in order.
export async function promptsSent(file: string): Promise<string[]> {
  return (await readFile(file, "utf8"))
    .trim()
    .split("\n")
    .map((line) => JSON.parse(line)[0].text as string);
}

// The image's /etc/profile.d/bex-agent-tools.sh, which an interactive sh (the
// web Shell's and SSH's /bin/sh) reads through ENV and every bash through
// BASH_ENV.
const profileScript = path.join(here, "..", "..", "bex-agent-tools.sh");

// terminal runs a command the way a session's terminal does, with only the
// environment the image gives every process (plus `env`, the sandbox's own
// variables), and returns its output. Its stdin is not a socket, as a
// terminal's is not: bash reads no BASH_ENV when stdin is one, which is what
// a Node pipe is.
export function terminal(
  statusPath: string,
  cwd: string,
  shell: string[],
  command: string,
  env: Record<string, string> = {},
): Promise<string> {
  return new Promise((resolve, reject) => {
    const child = spawn(shell[0], [...shell.slice(1), command], {
      cwd,
      env: {
        PATH: process.env.PATH ?? "/usr/bin:/bin",
        HOME: cwd,
        ENV: profileScript,
        BASH_ENV: profileScript,
        BEX_AGENT_STATUS_FILE: statusPath,
        ...env,
      },
      stdio: ["ignore", "pipe", "ignore"],
    });
    let stdout = "";
    child.stdout.on("data", (chunk: Buffer) => (stdout += chunk));
    child.on("error", reject);
    child.on("close", (code) =>
      code === 0
        ? resolve(stdout)
        : reject(new Error(`${shell.join(" ")} ${command} exited ${code}`)),
    );
  });
}

// museFailure is the JSON-RPC error the Muse adapter rejects a prompt with
// when its turn fails (w9/m1195).
export function museFailure(
  detail: string,
  failure: Record<string, unknown> = {},
) {
  return {
    code: -32603,
    message: `Internal error: Muse SDK turn failed: ${detail}. Inspect the failure and session state before explicitly submitting again.`,
    data: {
      failure: {
        source: "provider",
        kind: "modelError",
        retryable: true,
        outcome: "failed",
        execution: "possiblySubmitted",
        ...failure,
      },
    },
  };
}
