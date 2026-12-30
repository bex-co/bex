// Drive bex sandboxes with the unmodified Render TypeScript SDK (w32/m284).
// Walks every sandbox method of the client and every typed error a situation
// on bex can raise (the `codes` of
// lego/backend/internal/sandbox/testdata/sdk-v1.18.0-contract.json; w22/033,
// w22/052).
// Prints `PASS <step>` / `FAIL <step>: <error>`; exits with the failure count.
// Every sandbox, group, image and project it creates is removed at the end.
// The shared filesystem it mounts (sharedFsName) stays: Render has no delete,
// so every run reuses the one name in the fixture workspace, and removes the
// files it wrote there.
// Reads RENDER_API_KEY,
// RENDER_WORKSPACE_ID, BEX_API_URL (bare origin) and, optionally,
// SDK_COMPAT_IMAGE (a public linux/amd64 Alpine image to import, whose
// WORKDIR is SDK_COMPAT_IMAGE_WORKDIR), SDK_COMPAT_USER_IMAGE (a public
// linux/amd64 image whose config names a USER) and SDK_COMPAT_PORTS_DIAL
// (host:port to dial a public sandbox URL at, for a dev stack whose sandbox
// hosts do not resolve; its certificate is then not checked).
import { randomBytes } from "node:crypto";
import { mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { setTimeout as sleep } from "node:timers/promises";
import { connect } from "node:tls";
import {
  ClientError,
  Render,
  RenderError,
  SandboxCredentialNotFoundError,
  SandboxEndedError,
  SandboxGroupDefaultNotDeletableError,
  SandboxImageInUseError,
  SandboxImageNotFoundError,
  SandboxImageNotReadyError,
  SandboxNotFoundError,
  SandboxPortLimitExceededError,
  SandboxPortNotExposedError,
  SandboxSnapshotNotFoundError,
  SandboxSnapshotNotReadyError,
} from "@renderinc/sdk";

// The SDK sends its requests through the global fetch, so a wrapper installed
// before the client exists sees every response's headers (the error metadata
// steps compare an error's requestId with its own response) and each
// GET /warmup the SDK sends for a sandbox's connectHost (w2/m1159); the timing
// step turns the warm-up off by answering it locally.
const seen = [];
const warmups = [];
let skipWarmup = false;
const realFetch = globalThis.fetch;
globalThis.fetch = async (input, init) => {
  const url = new URL(
    typeof input === "string" ? input : (input.url ?? String(input)),
  );
  if (url.pathname === "/warmup") {
    if (skipWarmup) return new Response(null, { status: 204 });
    const response = await realFetch(input, init).catch((err) => {
      warmups.push({ host: url.host, error: String(err) });
      throw err;
    });
    warmups.push({ host: url.host, status: response.status });
    return response;
  }
  const response = await realFetch(input, init);
  seen.push({
    path: url.pathname,
    status: response.status,
    headers: response.headers,
  });
  if (seen.length > 50) seen.shift();
  return response;
};

const render = new Render({ baseUrl: process.env.BEX_API_URL });
const sandboxes = render.sandboxes;
const run = randomBytes(3).toString("hex");
// The imported image has a WORKDIR it holds, so its sandbox shows where a
// custom image's commands start (w3/m761): caddy's is /srv, on Alpine.
const imageSource =
  process.env.SDK_COMPAT_IMAGE || "docker.io/library/caddy:2-alpine";
const imageWorkdir = process.env.SDK_COMPAT_IMAGE_WORKDIR || "/srv";
const imageName = `sdk-compat-${run}`;
// A second image names a USER and a TLS variable of its own
// (w3-routine/m765): Render ignores the first ("All commands you execute in a
// sandbox start as root") and overrides the second at boot. curl's image is
// USER curl_user (uid 100) with ENV CURL_CA_BUNDLE=/cacert.pem.
const userImageSource =
  process.env.SDK_COMPAT_USER_IMAGE || "docker.io/curlimages/curl:8.11.1";
const denyAll = { type: "deny-all" };
const missingSandbox = "sbx-d0000000000000000000";
const missingImage = "sbb-d0000000000000000000";
// The fixture workspace's one shared filesystem (w6/m888): an SFS cannot be
// deleted, so every run, of either SDK, mounts this name.
const sharedFsName = "sdk-compat-sfs";
let failures = 0;
const created = new Set();
const groups = new Set();
const projects = new Set();
const state = { name: `sdk-compat-ts-${run}` };
const scratch = await mkdtemp(join(tmpdir(), "sdk-compat-"));

// Fixture projects go through bex-api's REST routes: the SDK has no project client.
async function api(method, path, body) {
  const res = await fetch(`${process.env.BEX_API_URL}/v1${path}`, {
    method,
    headers: {
      Authorization: `Bearer ${process.env.RENDER_API_KEY}`,
      "Content-Type": "application/json",
    },
    body: body && JSON.stringify(body),
  });
  const text = await res.text();
  if (!res.ok)
    throw new Error(`${method} ${path}: ${res.status} ${text.slice(0, 200)}`);
  return text ? JSON.parse(text) : undefined;
}

async function step(name, fn) {
  try {
    const detail = await fn();
    console.log(`PASS ${name}${detail ? ` (${detail})` : ""}`);
  } catch (err) {
    failures++;
    console.log(
      `FAIL ${name}: ${err?.name ?? "Error"}: ${err?.message ?? err}`,
    );
  }
}

// The call must raise ErrorClass, with code when one is given.
async function raises(ErrorClass, fn, code) {
  try {
    await fn();
  } catch (err) {
    if (!(err instanceof ErrorClass)) throw err;
    if (code !== undefined && err.code !== code)
      throw new Error(
        `${err.constructor.name} with code ${err.code}, want ${code}: ${err.message}`,
      );
    return `${err.constructor.name} ${err.statusCode ?? ""} ${err.code ?? ""}`.trim();
  }
  throw new Error(`expected ${ErrorClass.name}`);
}

// The TypeScript SDK has no class for a missing file: a plain 404.
async function notFound(fn) {
  const said = await raises(ClientError, fn);
  if (!said.includes(" 404")) throw new Error(said);
  return said;
}

async function runCommand(id, command) {
  let out = "";
  let code;
  for await (const event of await sandboxes.exec(id, command)) {
    if (event.type === "output") out += event.data;
    if (event.type === "exit") code = event.exit_code;
  }
  return { out, code };
}

const text = (download) => new TextDecoder().decode(download.data);
const assert = (ok, detail) => {
  if (!ok) throw new Error(JSON.stringify(detail));
};
const apiOrigin = new URL(process.env.BEX_API_URL);
const edge = !["localhost", "127.0.0.1", "[::1]"].includes(apiOrigin.hostname);
// The request id an answer carries, as the SDK reads it: render-request-id,
// or rndr-id when it has none (w6/m1153).
const requestIdHeader = (headers) =>
  headers.get("render-request-id") ? "render-request-id" : "rndr-id";
// err's requestId is its own response's request id, and through the edge it
// is never empty. Returns which header carried it.
const requestIdOf = (err, status) => {
  const response = seen.findLast((r) => r.status === status);
  const header = requestIdHeader(response.headers);
  const want = response.headers.get(header) ?? undefined;
  assert(err.requestId === want, { requestId: err.requestId, want });
  assert(!edge || want, "bex answered no request id through the edge");
  return want ? `requestId from ${header}` : "no edge, so no requestId";
};

// A sandbox's public ports (w22/m939). The server answers HTTP with the run's
// token on both ports and, after an upgrade, echoes what it reads. The edge
// copies an upgraded connection's bytes both ways, so a bare echo shows the
// WebSocket path.
const portsServer = `const http = require("http");
for (const port of [8080, 6080]) {
  const srv = http.createServer((req, res) => res.end("sdk-compat ${run}\\n"));
  srv.on("upgrade", (req, sock) => {
    sock.write("HTTP/1.1 101 Switching Protocols\\r\\nUpgrade: websocket\\r\\nConnection: Upgrade\\r\\n\\r\\n");
    sock.on("data", (d) => sock.write(d));
    sock.on("error", () => {});
  });
  srv.listen(port, "0.0.0.0");
}
`;

// Sends request to a public sandbox URL over TLS. Resolves with everything
// read once the server closes, or, with `echo`, sends it after the upgrade
// and resolves with the answer's head and the bytes echoed back.
function publicExchange(url, request, echo) {
  const host = new URL(url).hostname;
  const dial = process.env.SDK_COMPAT_PORTS_DIAL;
  const [name, port] = dial
    ? [
        dial.slice(0, dial.lastIndexOf(":")),
        Number(dial.slice(dial.lastIndexOf(":") + 1)),
      ]
    : [host, 443];
  return new Promise((resolve, reject) => {
    const sock = connect(
      { host: name, port, servername: host, rejectUnauthorized: !dial },
      () => sock.write(request(host)),
    );
    let data = "";
    let head;
    sock.setTimeout(15000, () =>
      sock.destroy(new Error(`timed out reading ${url}`)),
    );
    sock.on("data", (chunk) => {
      data += chunk.toString();
      if (!echo) return;
      if (head === undefined && data.includes("\r\n\r\n")) {
        head = data.slice(0, data.indexOf("\r\n"));
        data = "";
        if (!head.startsWith("HTTP/1.1 101"))
          return sock.destroy(new Error(head));
        sock.write(echo);
      } else if (head !== undefined && data.length >= echo.length) {
        sock.destroy();
        resolve({ head, data });
      }
    });
    sock.on("end", () => resolve({ data }));
    sock.on("error", reject);
  });
}

async function publicGet(url) {
  const { data } = await publicExchange(
    url,
    (host) => `GET / HTTP/1.1\r\nHost: ${host}\r\nConnection: close\r\n\r\n`,
  );
  return {
    status: Number(data.split(" ")[1]),
    body: data.slice(data.indexOf("\r\n\r\n") + 4),
  };
}

const publicEcho = (url, payload) =>
  publicExchange(
    url,
    (host) =>
      `GET / HTTP/1.1\r\nHost: ${host}\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n` +
      "Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\nSec-WebSocket-Version: 13\r\n\r\n",
    payload,
  );

// Calls fn once a second until done(answer) or seconds pass; returns the last answer.
async function until(fn, done, seconds = 30) {
  const deadline = Date.now() + seconds * 1000;
  for (;;) {
    const got = await fn();
    if (done(got) || Date.now() > deadline) return got;
    await sleep(1000);
  }
}

await step("create", async () => {
  const box = await sandboxes.create({
    name: state.name,
    plan: "1c-2g",
    timeoutSeconds: 1800,
    idleTimeoutSeconds: 300,
    networkPolicy: denyAll,
    env: { SDK_COMPAT_ENV: "env-ok" },
  });
  state.id = box.id;
  created.add(box.id);
  assert(
    box.name === state.name &&
      box.timeoutSeconds === 1800 &&
      box.idleTimeoutSeconds === 300,
    box,
  );
  assert(box.networkPolicy.type === "deny-all", box.networkPolicy);
  return box.id;
});
if (state.id) {
  await step("waitUntilRunning", async () => {
    const box = await sandboxes.waitUntilRunning(state.id);
    assert(box.status === "running", box.status);
  });
  await step("get", async () => {
    const box = await sandboxes.get(state.id);
    assert(box.name === state.name && box.createdAt && box.sandboxGroupId, box);
    state.defaultGroup = box.sandboxGroupId;
    return `region=${box.region}`;
  });
  await step("list", async () => {
    const ids = (await sandboxes.list({ limit: 100 })).map(
      (it) => it.sandbox.id,
    );
    assert(ids.includes(state.id), ids);
    return `${ids.length} listed`;
  });
  await step("list status filter", async () => {
    const running = (await sandboxes.list({ status: ["running"] })).map(
      (it) => it.sandbox.id,
    );
    const ended = (await sandboxes.list({ status: ["terminated"] })).map(
      (it) => it.sandbox.id,
    );
    assert(running.includes(state.id) && !ended.includes(state.id), {
      running,
      ended,
    });
  });
  await step("list name filter", async () => {
    const ids = (await sandboxes.list({ name: state.name })).map(
      (it) => it.sandbox.id,
    );
    assert(ids.length === 1 && ids[0] === state.id, ids);
  });
  await step("exec output and exit code", async () => {
    const { out, code } = await runCommand(
      state.id,
      "printf sdk-ok; echo err >&2; exit 3",
    );
    assert(out.includes("sdk-ok") && code === 3, { out, code });
  });
  await step("exec().result()", async () => {
    // v1.11.0: result() collects both streams and the exit code.
    const got = await sandboxes
      .exec(state.id, "printf out-ok; printf err-ok >&2; exit 5")
      .result();
    assert(
      got.stdout === "out-ok" && got.stderr === "err-ok" && got.exitCode === 5,
      got,
    );
    return "stdout, stderr, exitCode 5";
  });
  await step("a new sandbox's /tmp is empty", async () => {
    // Render puts nothing of its own in a sandbox's /tmp (w4/m1209, ADR104 D4).
    // It runs before any step that copies a file there.
    const { out, code } = await runCommand(state.id, "ls -A /tmp");
    assert(code === 0 && out === "", { out, code });
    return "no entry";
  });
  await step("exec env, HOME and cwd", async () => {
    const { out, code } = await runCommand(
      state.id,
      'printf %s "$SDK_COMPAT_ENV"; printf " %s" "$HOME"; printf " %s" "$PWD"',
    );
    assert(code === 0 && out.startsWith("env-ok "), { out, code });
    // The default image starts a command in /root, its home directory.
    const [, home, cwd] = out.split(" ");
    assert(cwd === "/root" && home === cwd, { out, code });
    return out;
  });
  await step("upload / download", async () => {
    await sandboxes.upload(
      state.id,
      "/tmp/sdk-compat-ts.txt",
      new TextEncoder().encode("payload-ts\n"),
    );
    const got = text(
      await sandboxes.download(state.id, "/tmp/sdk-compat-ts.txt"),
    );
    assert(got === "payload-ts\n", got);
  });
  await step("upload / download relative path", async () => {
    await sandboxes.upload(state.id, "sdk-compat-rel.txt", "relative\n");
    // A relative path resolves from the directory a command starts in.
    const { out } = await runCommand(state.id, "cat sdk-compat-rel.txt");
    assert(out === "relative\n", out);
    assert(
      text(await sandboxes.download(state.id, "sdk-compat-rel.txt")) ===
        "relative\n",
      "download",
    );
    return "from the starting directory";
  });
  await step("copyTo / copyFrom", async () => {
    // v1.10.0: stream from and to a local file.
    await writeFile(join(scratch, "in.txt"), "copy-ts\n");
    await sandboxes.copyTo(state.id, {
      localPath: join(scratch, "in.txt"),
      remotePath: "/tmp/sdk-compat-copy.txt",
    });
    const got = await sandboxes.copyFrom(state.id, {
      remotePath: "/tmp/sdk-compat-copy.txt",
      localPath: join(scratch, "out.txt"),
    });
    assert(
      got.size === 8 &&
        (await readFile(join(scratch, "out.txt"), "utf8")) === "copy-ts\n",
      got,
    );
    return `${got.size} bytes round trip`;
  });
  await step("download missing file", () =>
    notFound(() => sandboxes.download(state.id, "/tmp/does-not-exist-sdk")),
  );
  await step("stat / listdir / rename / rm", async () => {
    // v1.18.0: stat, listdir, rename and rm run GNU stat, find, mv and rm
    // through exec (the contract's fileHelpers), which the default image has.
    const id = state.id;
    const base = `/tmp/sdk-compat-fs-ts-${run}`;
    const rel = `sdk-compat-fs-ts-${run}`;
    const { out, code } = await runCommand(
      id,
      `mkdir -p ${base}/dir/sub && printf 12345 > ${base}/dir/f.txt && touch ${base}/dir/.hidden` +
        ` && ln -s f.txt ${base}/dir/link && ln -s missing ${base}/dir/broken && printf abc > ${rel}`,
    );
    assert(code === 0, { out, code });
    const st = await sandboxes.stat(id, `${base}/dir/f.txt`);
    assert(
      st.type === "file" && st.size === 5 && (st.mode & 0o170000) === 0o100000,
      st,
    );
    assert(Math.abs(Date.now() - st.modifiedAt.getTime()) < 900_000, st);
    assert(
      (await sandboxes.stat(id, `${base}/dir/`)).type === "directory",
      "dir",
    );
    // The final symlink is not followed, so a broken one still reads.
    for (const name of ["link", "broken"]) {
      const link = await sandboxes.stat(id, `${base}/dir/${name}`);
      assert(link.type === "symlink", { name, link });
    }
    assert((await sandboxes.stat(id, rel)).size === 3, "a relative path");
    const names = (await sandboxes.listdir(id, `${base}/dir`)).sort();
    assert(
      JSON.stringify(names) ===
        JSON.stringify([".hidden", "broken", "f.txt", "link", "sub"]),
      names,
    );
    await sandboxes.rename(id, `${base}/dir/f.txt`, `${base}/dir/sub/g.txt`);
    const moved = await sandboxes.listdir(id, `${base}/dir/sub`);
    assert(moved.length === 1 && moved[0] === "g.txt", moved);
    // A failed command is a plain RenderError carrying what it said.
    const fails = async (fn, said) => {
      try {
        await fn();
      } catch (err) {
        if (err.constructor !== RenderError || !err.message.startsWith(said))
          throw err;
        return;
      }
      throw new Error(`expected RenderError: ${said}`);
    };
    const failed = "Sandbox file operation failed (exit code 1)";
    await fails(() => sandboxes.stat(id, `${base}/dir/f.txt`), failed);
    await fails(() => sandboxes.listdir(id, `${base}/dir/link`), failed);
    await fails(
      () => sandboxes.rm(id, `${base}/dir`),
      "Failed to remove sandbox path",
    );
    await sandboxes.rm(id, `${base}/dir/sub/g.txt`);
    await sandboxes.rm(id, rel);
    await sandboxes.rm(id, base, { recursive: true });
    await fails(() => sandboxes.listdir(id, base), failed);
    return "stat of a file, directory, symlink, broken symlink and relative path; listdir with a hidden entry; rename; rm and rm({recursive: true})";
  });
  await step("create with idleTimeoutSeconds 59 refused", async () => {
    // Render's 400 invalid_idle_timeout_seconds, which no class maps: a
    // ClientError carrying the code (REST since the round-11 OpenAPI pin, w22/055).
    try {
      const box = await sandboxes.create({
        plan: "1c-2g",
        idleTimeoutSeconds: 59,
        networkPolicy: denyAll,
      });
      created.add(box.id);
    } catch (err) {
      if (
        !(err instanceof ClientError) ||
        err.statusCode !== 400 ||
        err.code !== "invalid_idle_timeout_seconds"
      )
        throw err;
      return `${err.constructor.name} 400 code=${err.code}, ${requestIdOf(err, 400)}: ${err.message}`;
    }
    throw new Error("a 59 s idle timeout was accepted");
  });
  await step("get / terminate / suspend unknown sandbox", async () => {
    // v1.12.0: SandboxNotFoundError for an id that was never valid.
    const said = await raises(SandboxNotFoundError, () =>
      sandboxes.get(missingSandbox),
    );
    await raises(SandboxNotFoundError, () =>
      sandboxes.terminate(missingSandbox),
    );
    await raises(SandboxNotFoundError, () => sandboxes.suspend(missingSandbox));
    return said;
  });
  await step("create({exposePorts}) / waitUntilRunning", async () => {
    const box = await sandboxes.create({
      name: `${state.name}-ports`,
      plan: "1c-2g",
      timeoutSeconds: 900,
      networkPolicy: denyAll,
      exposePorts: [8080],
    });
    created.add(box.id);
    state.ports = box.id;
    const ports = box.exposedPorts ?? [];
    assert(
      ports.length === 1 &&
        ports[0].protocol === "tcp" &&
        ports[0].port === 8080,
      ports,
    );
    assert(ports[0].url.startsWith(`https://${box.id}--8080.`), ports[0].url);
    state.url = ports[0].url;
    const running = await sandboxes.waitUntilRunning(box.id);
    assert(
      (running.exposedPorts ?? []).map((p) => p.url).join() === state.url,
      running.exposedPorts,
    );
    return state.url;
  });
  if (state.ports) {
    const sandboxId = state.ports;
    const listed = async () =>
      (await sandboxes.ports.list({ sandboxId })).map((p) => p.port).join();
    await step(
      "ports.list / ports.get / SandboxPortNotExposedError",
      async () => {
        const ports = await sandboxes.ports.list({ sandboxId });
        assert(
          ports.length === 1 &&
            ports[0].port === 8080 &&
            ports[0].url === state.url,
          ports,
        );
        const got = await sandboxes.ports.get({ sandboxId, port: 8080 });
        assert(
          got.protocol === "tcp" && got.port === 8080 && got.url === state.url,
          got,
        );
        return raises(
          SandboxPortNotExposedError,
          () => sandboxes.ports.get({ sandboxId, port: 6080 }),
          "port_not_exposed",
        );
      },
    );
    await step("ports.expose twice", async () => {
      const first = await sandboxes.ports.expose({ sandboxId, port: 6080 });
      const again = await sandboxes.ports.expose({ sandboxId, port: 6080 });
      assert(
        first.url === again.url &&
          first.url.startsWith(`https://${sandboxId}--6080.`),
        { first, again },
      );
      state.url6080 = first.url;
      assert((await listed()) === "6080,8080", await listed());
      return "a second expose answers the same URL";
    });
    await step(
      "ports.expose past the limit / SandboxPortLimitExceededError",
      async () => {
        const extra = [3001, 3002, 3003, 3004, 3005, 3006, 3007, 3008]; // with 6080 and 8080, ten
        for (const port of extra)
          await sandboxes.ports.expose({ sandboxId, port });
        let said;
        try {
          await sandboxes.ports.expose({ sandboxId, port: 3009 });
        } catch (err) {
          if (!(err instanceof SandboxPortLimitExceededError)) throw err;
          assert(
            err.code === "port_limit_exceeded" &&
              err.limit === 10 &&
              err.usage === 10,
            { code: err.code, limit: err.limit, usage: err.usage },
          );
          said = `${err.constructor.name}: limit ${err.limit}, usage ${err.usage}, ${requestIdOf(err, 409)}`;
        }
        assert(said, "an eleventh port was exposed");
        await sandboxes.ports.expose({ sandboxId, port: 8080 });
        for (const port of extra)
          await sandboxes.ports.hide({ sandboxId, port });
        return `${said}; an exposed port still exposes at the limit`;
      },
    );
    if (state.url6080) {
      await step(
        "public URL over HTTPS and an upgraded connection",
        async () => {
          await sandboxes.upload(
            sandboxId,
            "/tmp/sdk-compat-ports.js",
            portsServer,
          );
          const { code } = await runCommand(
            sandboxId,
            "nohup node /tmp/sdk-compat-ports.js >/dev/null 2>&1 &",
          );
          assert(code === 0, code);
          const { status, body } = await until(
            () => publicGet(state.url),
            (got) => got.status === 200,
          );
          assert(status === 200 && body.includes(`sdk-compat ${run}`), {
            status,
            body,
          });
          const { data } = await publicEcho(state.url6080, run);
          assert(data === run, data);
          return "HTTPS 200 from the sandbox; the upgraded connection echoed";
        },
      );
      await step("ports.hide / hidden URL", async () => {
        await sandboxes.ports.hide({ sandboxId, port: 6080 });
        const said = await raises(
          SandboxPortNotExposedError,
          () => sandboxes.ports.get({ sandboxId, port: 6080 }),
          "port_not_exposed",
        );
        await sandboxes.ports.hide({ sandboxId, port: 6080 }); // hiding a port that is not exposed succeeds
        assert((await listed()) === "8080", await listed());
        const { status } = await until(
          () => publicGet(state.url6080),
          (got) => got.status === 404,
          10,
        );
        assert(status === 404, status);
        return `its URL answers 404, a second hide succeeds; get: ${said}`;
      });
    }
    await step("terminate drops the ports", async () => {
      await sandboxes.terminate(sandboxId);
      created.delete(sandboxId);
      // Render answers a terminated sandbox's ports operations 404
      // sandbox_ingress_not_found (OpenAPI round 14, w2/m1156).
      const said = await raises(
        ClientError,
        () => sandboxes.ports.list({ sandboxId }),
        "sandbox_ingress_not_found",
      );
      const { status } = await until(
        () => publicGet(state.url),
        (got) => got.status === 404,
        10,
      );
      assert(status === 404, status);
      return `ports.list raises ${said}, and its URL answers 404`;
    });
  }
  if (state.defaultGroup) {
    await step("listGroups", async () => {
      const list = await sandboxes.listGroups();
      const defaults = list
        .filter((it) => it.sandboxGroup.isDefault)
        .map((it) => it.sandboxGroup.id);
      assert(
        defaults.length === 1 && defaults[0] === state.defaultGroup,
        defaults,
      );
      return `${list.length} groups`;
    });
    await step("setDefaultGroup (current default)", async () => {
      const group = await sandboxes.setDefaultGroup(state.defaultGroup);
      assert(group.id === state.defaultGroup && group.isDefault, group);
    });
    await step("deleteGroup default refused", () =>
      raises(SandboxGroupDefaultNotDeletableError, () =>
        sandboxes.deleteGroup(state.defaultGroup),
      ),
    );
  }
  await step("createGroup", async () => {
    const group = await sandboxes.createGroup({ name: state.name });
    state.group = group.id;
    groups.add(group.id);
    assert(!group.isDefault, group);
    return group.id;
  });
  if (state.group) {
    await step("getGroup", async () => {
      const group = await sandboxes.getGroup(state.group);
      assert(group.id === state.group && group.name === state.name, group);
    });
    await step("updateGroup", async () => {
      const group = await sandboxes.updateGroup(state.group, 3);
      assert(group.concurrencyLimit === 3, group);
    });
    await step(
      "createGroup({environmentId}) / setGroupEnvironment",
      async () => {
        // v1.10.0, on a second group in a disposable project with two environments.
        const project = await api("POST", "/projects", {
          name: `sdk-compat-${run}`,
          ownerId: process.env.RENDER_WORKSPACE_ID,
          environments: [{ name: "a" }, { name: "b" }],
        });
        projects.add(project.id);
        const [envA, envB] = project.environmentIds;
        const group = await sandboxes.createGroup({
          name: `${state.name}-env`,
          environmentId: envA,
        });
        groups.add(group.id);
        assert(group.environmentId === envA, group);
        assert(
          (await sandboxes.getGroup(group.id)).environmentId === envA,
          "getGroup",
        );
        const moved = await sandboxes.setGroupEnvironment(group.id, envB);
        assert(moved.environmentId === envB, moved);
        const cleared = await sandboxes.setGroupEnvironment(group.id, null);
        assert(cleared.environmentId == null, cleared);
        // Clearing a group in no environment returns it unchanged.
        assert(
          (await sandboxes.setGroupEnvironment(group.id, null)).environmentId ==
            null,
          "cleared again",
        );
        await sandboxes.deleteGroup(group.id);
        groups.delete(group.id);
        await api("DELETE", `/projects/${project.id}`);
        projects.delete(project.id);
        return "created in A, moved to B, cleared, cleared again";
      },
    );
    await step("create in group (wait) / list group filter", async () => {
      const box = await sandboxes.create({
        sandboxGroupId: state.group,
        plan: "1c-2g",
        timeoutSeconds: 1200,
        networkPolicy: denyAll,
        wait: true,
      });
      created.add(box.id);
      state.grouped = box.id;
      assert(
        box.sandboxGroupId === state.group && box.status === "running",
        box,
      );
      const ids = (await sandboxes.list({ sandboxGroupId: state.group })).map(
        (it) => it.sandbox.id,
      );
      assert(ids.length === 1 && ids[0] === box.id, ids);
    });
    await step("list limit and cursor", async () => {
      const first = await sandboxes.list({ limit: 1 });
      const second = await sandboxes.list({
        limit: 1,
        cursor: first[0].cursor,
      });
      assert(
        first.length === 1 &&
          second.length === 1 &&
          second[0].sandbox.id !== first[0].sandbox.id,
        { first, second },
      );
    });
    await step("images.import / waitUntilReady / get", async () => {
      const image = await sandboxes.images.import({
        sandboxGroupId: state.group,
        name: imageName,
        source: imageSource,
      });
      state.image = image.id;
      const ready = await sandboxes.images.waitUntilReady(
        { sandboxGroupId: state.group, imageId: image.id },
        { timeoutMs: 600_000 },
      );
      assert(ready.status === "succeeded", ready);
      const again = await sandboxes.images.get({
        sandboxGroupId: state.group,
        imageId: image.id,
      });
      assert(again.id === image.id, again);
      // v1.10.0: null unless the import failed.
      assert(ready.failureCode === null && again.failureCode === null, {
        ready: ready.failureCode,
        again: again.failureCode,
      });
      return `${image.id}, failureCode null`;
    });
    if (state.image) {
      await step("create from an image still importing", async () => {
        // A second name, imported now: a create naming it while the import
        // runs is refused, and it succeeds afterwards.
        const name = `${imageName}-2`;
        const image = await sandboxes.images.import({
          sandboxGroupId: state.group,
          name,
          source: imageSource,
        });
        state.image2 = image.id;
        const said = await raises(
          SandboxImageNotReadyError,
          () =>
            sandboxes.create({
              sandboxGroupId: state.group,
              image: name,
              networkPolicy: denyAll,
            }),
          "build_not_succeeded",
        );
        await sandboxes.images.waitUntilReady(
          { sandboxGroupId: state.group, imageId: image.id },
          { timeoutMs: 600_000 },
        );
        return said;
      });
    }
    if (state.image2) {
      await step("images.list filters and paging", async () => {
        const group = state.group;
        const ids = (items) => items.map((it) => it.image.id);
        const newestFirst = ids(
          await sandboxes.images.list({ sandboxGroupId: group }),
        );
        assert(
          newestFirst.indexOf(state.image2) < newestFirst.indexOf(state.image),
          newestFirst,
        );
        const named = ids(
          await sandboxes.images.list({
            sandboxGroupId: group,
            name: imageName,
          }),
        );
        assert(named.length === 1 && named[0] === state.image, named);
        const done = await sandboxes.images.list({
          sandboxGroupId: group,
          status: ["succeeded", "failed"],
        });
        assert(
          ids(done).includes(state.image) && ids(done).includes(state.image2),
          ids(done),
        );
        assert(
          done.every((it) => ["succeeded", "failed"].includes(it.image.status)),
          done,
        );
        const pending = ids(
          await sandboxes.images.list({
            sandboxGroupId: group,
            status: ["pending"],
          }),
        );
        assert(!pending.includes(state.image), pending);
        const first = await sandboxes.images.list({
          sandboxGroupId: group,
          limit: 1,
        });
        const second = await sandboxes.images.list({
          sandboxGroupId: group,
          limit: 1,
          cursor: first[0].cursor,
        });
        assert(
          ids(first)[0] === newestFirst[0] && ids(second)[0] === newestFirst[1],
          { first, second },
        );
        return `${newestFirst.length} newest first; name, status and limit with cursor`;
      });
      await step("images.delete / gone afterwards", async () => {
        const ref = { sandboxGroupId: state.group, imageId: state.image2 };
        await sandboxes.images.delete(ref);
        await sandboxes.images.delete(ref); // already deleted: succeeds
        await raises(SandboxImageNotFoundError, () =>
          sandboxes.images.get(ref),
        );
        const listed = (
          await sandboxes.images.list({ sandboxGroupId: state.group })
        ).map((it) => it.image.id);
        assert(!listed.includes(state.image2), listed);
        const said = await raises(
          SandboxImageNotFoundError,
          () =>
            sandboxes.images.delete({
              sandboxGroupId: state.group,
              imageId: missingImage,
            }),
          "build_not_found",
        );
        return `204, 204 again, reads and lists as gone; never had: ${said}`;
      });
    }
    if (state.image) {
      await step("create from image", async () => {
        const box = await sandboxes.create({
          sandboxGroupId: state.group,
          image: imageName,
          plan: "1c-2g",
          timeoutSeconds: 600,
          networkPolicy: denyAll,
          wait: true,
        });
        created.add(box.id);
        state.imageBox = box.id;
        const { out, code } = await runCommand(
          box.id,
          "cat /etc/alpine-release",
        );
        assert(code === 0 && out.trim(), { out, code });
        // A custom image's commands start, and its relative paths resolve, in
        // the image's WORKDIR.
        const cwd = (await runCommand(box.id, "pwd")).out.trim();
        assert(cwd === imageWorkdir, cwd);
        await sandboxes.upload(
          box.id,
          "sdk-compat-image-rel.txt",
          "relative\n",
        );
        const got = await runCommand(
          box.id,
          `cat ${cwd}/sdk-compat-image-rel.txt`,
        );
        assert(got.out === "relative\n" && got.code === 0, got);
        return `alpine ${out.trim()}, starts in ${cwd}`;
      });
      if (state.imageBox) {
        await step("images.delete of an image in use", async () => {
          const ref = { sandboxGroupId: state.group, imageId: state.image };
          try {
            await sandboxes.images.delete(ref);
          } catch (err) {
            assert(
              err instanceof SandboxImageInUseError &&
                err.code === "image_in_use",
              { name: err.name, code: err.code, message: err.message },
            );
            assert(err.message.includes(state.imageBox), err.message);
            await sandboxes.images.get(ref);
            return `${err.constructor.name} ${err.statusCode} ${err.code}`;
          }
          throw new Error("an image in use was deleted");
        });
      }
      await step("create from an image with a USER", async () => {
        const name = `${imageName}-user`;
        const image = await sandboxes.images.import({
          sandboxGroupId: state.group,
          name,
          source: userImageSource,
        });
        await sandboxes.images.waitUntilReady(
          { sandboxGroupId: state.group, imageId: image.id },
          { timeoutMs: 600_000 },
        );
        // The default network policy, so the bundle holds the credential
        // broker's certificate too where the deployment has a broker.
        const box = await sandboxes.create({
          sandboxGroupId: state.group,
          image: name,
          plan: "1c-2g",
          timeoutSeconds: 600,
          wait: true,
        });
        created.add(box.id);
        const { out, code } = await runCommand(
          box.id,
          'id -u; echo "$SSL_CERT_FILE"; echo "$CURL_CA_BUNDLE"; [ -s "$CURL_CA_BUNDLE" ] && echo held',
        ).finally(() => sandboxes.terminate(box.id)); // the group's concurrency limit is 3 (updateGroup): make room again
        const [uid, named, bundle, held] = out.split("\n");
        assert(uid === "0", `the command ran as uid ${uid}, the image's USER`);
        // The image's own CURL_CA_BUNDLE is replaced by a bundle the sandbox
        // holds.
        assert(named && bundle === named && held === "held" && code === 0, {
          out,
          code,
        });
        return `root, CURL_CA_BUNDLE=${bundle}`;
      });
      await step("builds.create / builds.get (deprecated)", async () => {
        // The same import again returns the image the group already has.
        const again = await sandboxes.builds.create({
          sandboxGroupId: state.group,
          name: imageName,
          sourceImage: imageSource,
        });
        assert(again.id === state.image, again);
        const build = await sandboxes.builds.get({
          sandboxGroupId: state.group,
          buildId: state.image,
        });
        assert(build.id === state.image, build);
      });
    }
    await step("create / images.get with unknown image", async () => {
      const said = await raises(SandboxImageNotFoundError, () =>
        sandboxes.create({
          sandboxGroupId: state.group,
          image: `sdk-compat-none-${run}`,
          networkPolicy: denyAll,
        }),
      );
      await raises(SandboxImageNotFoundError, () =>
        sandboxes.images.get({
          sandboxGroupId: state.group,
          imageId: missingImage,
        }),
      );
      return said;
    });
    if (state.grouped) {
      const group = state.group;
      const snapshotName = `sdk-compat-${run}`;
      // bex captures the filesystem only until w2/m322; Render's default kind
      // is runtime, so an omitted kind is refused by the same name (ADR018).
      await step("snapshots.create runtime kind refused", async () => {
        const said = [];
        for (const [label, input] of [
          ["default kind", { sandboxId: state.grouped }],
          ["kind runtime", { sandboxId: state.grouped, kind: "runtime" }],
        ]) {
          const got = await raises(ClientError, () =>
            sandboxes.snapshots.create(input),
          );
          assert(/ 400/.test(got), got);
          said.push(`${label}: ${got}`);
        }
        return said.join("; ");
      });
      await step("snapshots.create(filesystem, wait)", async () => {
        // /tmp too: a filesystem snapshot captures the local filesystem, /tmp
        // included (w4/m819, ADR104 D4).
        const { code } = await runCommand(
          state.grouped,
          `printf ${run} > $HOME/sdk-compat-marker.txt && printf ${run} > /tmp/sdk-compat-marker.txt`,
        );
        assert(code === 0, code);
        // The source exposes a port, which a restore does not take (w22/m939).
        await sandboxes.ports.expose({ sandboxId: state.grouped, port: 8080 });
        const snap = await sandboxes.snapshots.create({
          sandboxId: state.grouped,
          kind: "filesystem",
          name: snapshotName,
          wait: true,
        });
        state.snapshot = snap.id;
        assert(
          snap.status === "available" &&
            snap.kind === "filesystem" &&
            snap.sizeBytes &&
            snap.capturedAt,
          snap,
        );
        assert(
          snap.sandboxGroupId === group &&
            snap.sourceSandboxId === state.grouped,
          snap,
        );
        const box = await sandboxes.get(state.grouped);
        assert(box.status === "running", box.status);
        return `${snap.id} ${snap.sizeBytes} B, the sandbox kept running`;
      });
      if (state.snapshot) {
        await step("snapshots.get / list", async () => {
          const snap = await sandboxes.snapshots.get({
            sandboxGroupId: group,
            snapshotId: state.snapshot,
          });
          assert(
            snap.id === state.snapshot && snap.name === snapshotName,
            snap,
          );
          const listed = (
            await sandboxes.snapshots.list({ sandboxGroupId: group })
          ).map((it) => it.snapshot.id);
          const available = (
            await sandboxes.snapshots.list({
              sandboxGroupId: group,
              status: ["available"],
            })
          ).map((it) => it.snapshot.id);
          assert(
            listed.includes(state.snapshot) &&
              available.includes(state.snapshot),
            { listed, available },
          );
          return `${listed.length} listed`;
        });
        await step(
          "create({snapshotId}) / create({snapshotName})",
          async () => {
            const said = [];
            for (const [label, source] of [
              ["snapshotId", { snapshotId: state.snapshot }],
              ["snapshotName", { snapshotName }],
            ]) {
              const box = await sandboxes.create({
                sandboxGroupId: group,
                timeoutSeconds: 600,
                wait: true,
                ...source,
              });
              created.add(box.id);
              const { out, code } = await runCommand(
                box.id,
                "cat $HOME/sdk-compat-marker.txt /tmp/sdk-compat-marker.txt",
              );
              assert(out === run + run && code === 0, { label, out, code });
              assert(box.networkPolicy.type === "deny-all", box.networkPolicy);
              assert((box.exposedPorts ?? []).length === 0, box.exposedPorts);
              // The group's concurrency limit is 3 (updateGroup): make room again.
              await sandboxes.terminate(box.id);
              created.delete(box.id);
              said.push(
                `${label}: $HOME and /tmp markers back, no exposed port`,
              );
            }
            await sandboxes.snapshots.get({
              sandboxGroupId: group,
              snapshotId: state.snapshot,
            });
            return `${said.join("; ")}; the snapshot remains`;
          },
        );
        await step(
          "snapshots.create({ttlSeconds}) / delete and restore while creating",
          async () => {
            // v1.10.0's ttlSeconds is echoed; a capture still running can be
            // neither deleted (snapshot_creating) nor restored (snapshot_not_available).
            const snap = await sandboxes.snapshots.create({
              sandboxId: state.grouped,
              kind: "filesystem",
              ttlSeconds: 600,
            });
            assert(snap.ttlSeconds === 600, snap);
            const said = await raises(
              SandboxSnapshotNotReadyError,
              () =>
                sandboxes.snapshots.delete({
                  sandboxGroupId: group,
                  snapshotId: snap.id,
                }),
              "snapshot_creating",
            );
            const restore = await raises(
              SandboxSnapshotNotReadyError,
              () =>
                sandboxes.create({
                  sandboxGroupId: group,
                  snapshotId: snap.id,
                }),
              "snapshot_not_available",
            );
            await sandboxes.snapshots.waitUntilAvailable({
              sandboxGroupId: group,
              snapshotId: snap.id,
            });
            await sandboxes.snapshots.delete({
              sandboxGroupId: group,
              snapshotId: snap.id,
            });
            return `ttlSeconds=600 echoed; delete: ${said}; restore: ${restore}`;
          },
        );
        await step("snapshots.delete / gone afterwards", async () => {
          const ref = { sandboxGroupId: group, snapshotId: state.snapshot };
          await sandboxes.snapshots.delete(ref);
          await raises(SandboxSnapshotNotFoundError, () =>
            sandboxes.snapshots.get(ref),
          );
          await sandboxes.snapshots.delete(ref); // 204 again
          await raises(SandboxSnapshotNotFoundError, () =>
            sandboxes.create({
              sandboxGroupId: group,
              snapshotId: state.snapshot,
            }),
          );
          const listed = (
            await sandboxes.snapshots.list({ sandboxGroupId: group })
          ).map((it) => it.snapshot.id);
          assert(!listed.includes(state.snapshot), listed);
          return "reads, restores and lists as gone; a second delete succeeds";
        });
      }
      await step("snapshots.get unknown", () =>
        raises(SandboxSnapshotNotFoundError, () =>
          sandboxes.snapshots.get({
            sandboxGroupId: group,
            snapshotId: "snp-d0000000000000000000",
          }),
        ),
      );
    }
    await step("credentials.* / SandboxCredentialNotFoundError", async () => {
      const creds = sandboxes.credentials;
      const ref = {
        sandboxGroupId: state.group,
        credentialId: `sdk-cred-ts-${run}`,
      };
      const made = await creds.create({
        ...ref,
        domain: "api.example.com",
        value: `sk-sdk-compat-ts-${run}`,
        injection: {
          type: "header",
          name: "Authorization",
          template: "Bearer ${SECRET}",
        },
        methods: ["GET"],
      });
      assert(
        made.id === ref.credentialId &&
          made.version.id === 1 &&
          !JSON.stringify(made).includes("sk-sdk-compat"),
        made,
      );
      assert((await creds.get(ref)).id === ref.credentialId, "get");
      assert(
        (await creds.list({ sandboxGroupId: state.group }))
          .map((c) => c.id)
          .join() === ref.credentialId,
        "list",
      );
      const changed = await creds.update({
        ...ref,
        value: `sk-sdk-compat-ts2-${run}`,
        enabled: false,
      });
      assert(changed.version.id === 2 && changed.enabled === false, changed);
      assert(
        (await creds.listVersions(ref)).map((v) => v.id).join() === "2,1",
        "listVersions",
      );
      const back = await creds.restore({ ...ref, versionId: 1 });
      assert(
        back.version.restoredFromVersionId === 1 && back.enabled === true,
        back,
      );
      await creds.delete(ref);
      await creds.delete(ref); // one that does not exist: succeeds
      const said = await raises(SandboxCredentialNotFoundError, () =>
        creds.get(ref),
      );
      await raises(SandboxCredentialNotFoundError, () =>
        creds.listVersions(ref),
      );
      return `create/get/list/update/listVersions/restore/delete; ${said}`;
    });
    await step("deleteGroup", async () => {
      await sandboxes.deleteGroup(state.group);
      groups.delete(state.group);
      for (const id of [...created]) {
        if ((await sandboxes.get(id)).status === "terminated")
          created.delete(id);
      }
    });
  }
  await step("suspend / exec resumes", async () => {
    // v1.11.0: suspend returns once the suspension starts, and again while
    // the sandbox is suspending or suspended; the next connection resumes it.
    // A file in /tmp is kept, as Render keeps the local filesystem while
    // suspended (w4/m819, ADR104 D4).
    const marked = await runCommand(
      state.id,
      `printf ${run} > /tmp/sdk-compat-suspend.txt`,
    );
    assert(marked.code === 0, marked);
    await sandboxes.suspend(state.id);
    await sandboxes.suspend(state.id);
    const deadline = Date.now() + 300_000;
    for (;;) {
      const { status } = await sandboxes.get(state.id);
      if (status === "suspended") break;
      assert(
        ["running", "suspending"].includes(status) && Date.now() < deadline,
        status,
      );
      await new Promise((resolve) => setTimeout(resolve, 3000));
    }
    await sandboxes.suspend(state.id);
    const started = Date.now();
    const got = await sandboxes
      .exec(state.id, "printf resumed; cat /tmp/sdk-compat-suspend.txt")
      .result();
    assert(got.stdout === `resumed${run}` && got.exitCode === 0, got);
    return `suspended, suspend again returns, exec resumed it in ${Math.round((Date.now() - started) / 1000)}s with /tmp kept`;
  });
  await step("terminate", async () => {
    await sandboxes.terminate(state.id);
    created.delete(state.id);
    const box = await sandboxes.get(state.id);
    assert(box.status === "terminated" && box.terminatedAt, box);
  });
  // A mint for an ended sandbox answers 409 sandbox_not_running; since v1.9.0
  // the SDK reads the sandbox and raises SandboxEndedError naming the end time.
  const ended = async (fn) => {
    try {
      await fn();
    } catch (err) {
      const ok =
        err instanceof SandboxEndedError &&
        err.statusCode === 409 &&
        err.code === "sandbox_not_running" &&
        err.sandboxStatus === "terminated" &&
        err.message.includes(`sandbox ${state.id} was terminated at `);
      assert(ok, {
        name: err.name,
        status: err.statusCode,
        code: err.code,
        message: err.message,
      });
      return `${err.constructor.name} ${err.statusCode} ${err.code}: ${err.message}`;
    }
    throw new Error("an ended sandbox did not refuse");
  };
  await step("exec after terminate", () =>
    ended(() => runCommand(state.id, "true")),
  );
  await step("upload / download after terminate", async () => {
    await ended(() =>
      sandboxes.upload(state.id, "/tmp/sdk-compat-ts.txt", "late\n"),
    );
    return ended(() => sandboxes.download(state.id, "/tmp/sdk-compat-ts.txt"));
  });
  await step("copyTo / copyFrom after terminate", async () => {
    await ended(() =>
      sandboxes.copyTo(state.id, {
        localPath: join(scratch, "in.txt"),
        remotePath: "/tmp/sdk-compat-copy.txt",
      }),
    );
    return ended(() =>
      sandboxes.copyFrom(state.id, {
        remotePath: "/tmp/sdk-compat-copy.txt",
        localPath: join(scratch, "late.txt"),
      }),
    );
  });
  await step("suspend after terminate", async () => {
    // Not running: a ClientError with code sandbox_not_running (v1.11.0).
    const said = await raises(
      ClientError,
      () => sandboxes.suspend(state.id),
      "sandbox_not_running",
    );
    assert(/ 409 /.test(said), said);
    return said;
  });
}
// Shared filesystems (w6/m888, alpha on Render).
await step("sharedFilesystems.create twice / list", async () => {
  // create is idempotent by name: 201 the first time ever, 200 with the same
  // filesystem after, and the SDK returns it either way.
  const first = await render.sharedFilesystems.create({ name: sharedFsName });
  const again = await render.sharedFilesystems.create({ name: sharedFsName });
  assert(
    first.id === again.id &&
      first.id.startsWith("sfs-") &&
      first.name === sharedFsName,
    { first, again },
  );
  const listed = (await render.sharedFilesystems.list()).map((fs) => fs.id);
  assert(listed.includes(first.id), listed);
  state.sfs = first.id;
  return `${first.id} in ${first.region}, the same id twice, listed`;
});
if (state.sfs) {
  await step(
    "create({ sharedFilesystems }) / two sandboxes share a file",
    async () => {
      // Two sandboxes mount the filesystem at different paths: a file one
      // writes, the other reads.
      const boxes = [];
      for (const mountPath of ["/data", "/shared"]) {
        const box = await sandboxes.create({
          plan: "1c-2g",
          timeoutSeconds: 900,
          networkPolicy: denyAll,
          sharedFilesystems: [{ name: sharedFsName, mountPath }],
          wait: true,
        });
        created.add(box.id);
        boxes.push(box);
      }
      const [a, b] = boxes;
      const got = await sandboxes.get(a.id);
      const mounts = (got.sharedFilesystems ?? []).map(
        (m) => `${m.name}:${m.mountPath}`,
      );
      assert(
        mounts.length === 1 && mounts[0] === `${sharedFsName}:/data`,
        got.sharedFilesystems,
      );
      const wrote = await runCommand(
        a.id,
        `printf ${run} > /data/sdk-compat-ts-${run}.txt`,
      );
      assert(wrote.code === 0, wrote);
      const read = await runCommand(
        b.id,
        `cat /shared/sdk-compat-ts-${run}.txt && rm /shared/sdk-compat-ts-${run}.txt`,
      );
      assert(read.out === run && read.code === 0, read);
      for (const box of boxes) {
        await sandboxes.terminate(box.id);
        created.delete(box.id);
      }
      return "a file one sandbox wrote, the other read";
    },
  );
}
// The SDKs' error metadata and the connectHost warm-up (w2/m1159, TypeScript
// v1.16.0).
await step(
  "a sandbox's connectHost is the host of its connect URIs, and /warmup answers 204",
  async () => {
    const owner = encodeURIComponent(process.env.RENDER_WORKSPACE_ID);
    const box = await sandboxes.create({
      plan: "1c-2g",
      timeoutSeconds: 300,
      networkPolicy: denyAll,
      wait: true,
    });
    created.add(box.id);
    const detail = await api("GET", `/sandboxes/${box.id}?ownerId=${owner}`);
    assert(detail.connectHost === apiOrigin.host, {
      connectHost: detail.connectHost,
      want: apiOrigin.host,
    });
    const minted = await api(
      "POST",
      `/sandboxes/${box.id}/runs/stream/token?ownerId=${owner}`,
      { command: "true" },
    );
    assert(new URL(minted.uri).host === detail.connectHost, {
      uri: minted.uri,
      connectHost: detail.connectHost,
    });
    // No credential, no body.
    const bare = await realFetch(`${apiOrigin.origin}/warmup`);
    assert(bare.status === 204 && (await bare.text()) === "", bare.status);
    // The create above sent the SDK's own warm-up to that host (https, as it
    // always does; a dev stack served over http cannot answer it).
    assert(
      warmups.some((w) => w.host === detail.connectHost),
      warmups,
    );
    const answered = warmups.filter((w) => w.status !== undefined);
    assert(
      apiOrigin.protocol !== "https:" ||
        (answered.length > 0 && answered.every((w) => w.status === 204)),
      warmups,
    );
    return `connectHost ${detail.connectHost}; the SDK sent ${warmups.length} warm-ups, answered ${answered.map((w) => w.status).join()}`;
  },
);
await step(
  "a typed error's requestId is the response's request id",
  async () => {
    const err = await sandboxes.get(missingSandbox).then(
      () => undefined,
      (e) => e,
    );
    assert(err instanceof SandboxNotFoundError, err);
    const said = requestIdOf(err, 404);
    // bex sends RateLimit-* on every answer, so a 404 carries the state too, and no Retry-After.
    assert(err.retryAfter === undefined && err.rateLimit?.limit > 0, {
      retryAfter: err.retryAfter,
      rateLimit: err.rateLimit,
    });
    return said;
  },
);
// The data plane: a connect URI refuses a token it did not mint, before any
// sandbox lookup, and that answer carries the request id as an API answer
// does (w6/m1153). The SDK reads these headers from a refused run too.
await step("a refused connect URI answers a request id", async () => {
  const refused = await realFetch(
    `${apiOrigin.origin}/v1/sandboxes/${missingSandbox}/runs/exe-d0000000000000000000/stream`,
    {
      method: "POST",
      headers: {
        Authorization: "Bearer not-a-connect-token",
        "Content-Type": "application/json",
      },
      body: JSON.stringify({ command: "true" }),
    },
  );
  await refused.text();
  assert(refused.status === 401, refused.status);
  const header = requestIdHeader(refused.headers);
  assert(
    !edge || refused.headers.get(header),
    "the connect URI answered no request id through the edge",
  );
  return edge
    ? `401 with a request id from ${header}`
    : "401; no edge, so no request id";
});
// create -> first exec, with the SDK's warm-up and with it answered locally.
const firstExec = async (warm) => {
  skipWarmup = !warm;
  const start = performance.now();
  const box = await sandboxes.create({
    plan: "1c-2g",
    timeoutSeconds: 300,
    networkPolicy: denyAll,
    wait: true,
  });
  created.add(box.id);
  const running = performance.now();
  const { code } = await runCommand(box.id, "true");
  const done = performance.now();
  skipWarmup = false;
  await sandboxes.terminate(box.id);
  created.delete(box.id);
  assert(code === 0, code);
  return { total: done - start, exec: done - running };
};
const median = (xs) => [...xs].sort((a, b) => a - b)[Math.floor(xs.length / 2)];
await step("first exec timings with and without the warm-up", async () => {
  const runs = { warm: [], cold: [] };
  for (let i = 0; i < 3; i++) {
    runs.warm.push(await firstExec(true));
    runs.cold.push(await firstExec(false));
  }
  const show = (label, xs) =>
    `${label} create→exec ${Math.round(median(xs.map((x) => x.total)))} ms, exec ${Math.round(median(xs.map((x) => x.exec)))} ms`;
  return `median of 3: ${show("warm-up", runs.warm)}; ${show("none", runs.cold)}`;
});
for (const id of created) {
  await sandboxes
    .terminate(id)
    .catch((err) => console.error(`cleanup: ${id}: ${err.message}`));
}
for (const id of groups) {
  await sandboxes
    .deleteGroup(id)
    .catch((err) => console.error(`cleanup: group ${id}: ${err.message}`));
}
for (const id of projects) {
  await api("DELETE", `/projects/${id}`).catch((err) =>
    console.error(`cleanup: project ${id}: ${err.message}`),
  );
}
// Last, because it spends the caller's capture budget; the fixtures above are
// gone. Render's smallest sandbox budget is snapshot capture, 10 a minute per
// user (the read budget is 20,000 since w41/010); the limiter charges it
// before the route runs, so captures of a sandbox that does not exist run it
// down and create nothing.
await step("a 429 carries retryAfter and rateLimit", async () => {
  let limited;
  for (let i = 0; i < 30 && !limited; i++) {
    try {
      await sandboxes.snapshots.create({
        sandboxId: missingSandbox,
        kind: "filesystem",
      });
    } catch (err) {
      if (err instanceof ClientError && err.statusCode === 429) limited = err;
    }
  }
  assert(limited, "no 429 in 30 captures");
  assert(
    Number.isInteger(limited.retryAfter) && limited.retryAfter >= 0,
    limited.retryAfter,
  );
  assert(
    limited.rateLimit &&
      limited.rateLimit.limit > 0 &&
      limited.rateLimit.remaining === 0,
    limited.rateLimit,
  );
  assert(!edge || limited.requestId, "no request id on the 429");
  // Let the budget refill for whoever runs next.
  await sleep((limited.retryAfter + 1) * 1000);
  return `retryAfter ${limited.retryAfter} s, rateLimit ${JSON.stringify(limited.rateLimit)}`;
});
await rm(scratch, { recursive: true, force: true });
process.exit(failures);
