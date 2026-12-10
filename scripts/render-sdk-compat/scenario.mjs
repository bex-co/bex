// Drive bex sandboxes with the unmodified Render TypeScript SDK (w32/m284).
// Walks every sandbox method of the client and every typed error a situation
// on bex can raise (the `codes` of
// lego/backend/internal/sandbox/testdata/sdk-v1.15.0-contract.json; w22/033,
// w22/052).
// Prints `PASS <step>` / `FAIL <step>: <error>`; exits with the failure count.
// Every sandbox, group, image and project it creates is removed at the end.
// Reads RENDER_API_KEY,
// RENDER_WORKSPACE_ID, BEX_API_URL (bare origin) and, optionally,
// SDK_COMPAT_IMAGE (a public linux/amd64 Alpine image to import, whose
// WORKDIR is SDK_COMPAT_IMAGE_WORKDIR).
import { randomBytes } from "node:crypto";
import { mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import {
  ClientError,
  Render,
  SandboxCredentialNotFoundError,
  SandboxEndedError,
  SandboxGroupDefaultNotDeletableError,
  SandboxImageInUseError,
  SandboxImageNotFoundError,
  SandboxImageNotReadyError,
  SandboxNotFoundError,
  SandboxSnapshotNotFoundError,
  SandboxSnapshotNotReadyError,
} from "@renderinc/sdk";

const render = new Render({ baseUrl: process.env.BEX_API_URL });
const sandboxes = render.sandboxes;
const run = randomBytes(3).toString("hex");
// The imported image has a WORKDIR it holds, so its sandbox shows where a
// custom image's commands start (w3/m761): caddy's is /srv, on Alpine.
const imageSource = process.env.SDK_COMPAT_IMAGE || "docker.io/library/caddy:2-alpine";
const imageWorkdir = process.env.SDK_COMPAT_IMAGE_WORKDIR || "/srv";
const imageName = `sdk-compat-${run}`;
const denyAll = { type: "deny-all" };
const missingSandbox = "sbx-d0000000000000000000";
const missingImage = "sbb-d0000000000000000000";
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
    headers: { Authorization: `Bearer ${process.env.RENDER_API_KEY}`, "Content-Type": "application/json" },
    body: body && JSON.stringify(body),
  });
  const text = await res.text();
  if (!res.ok) throw new Error(`${method} ${path}: ${res.status} ${text.slice(0, 200)}`);
  return text ? JSON.parse(text) : undefined;
}

async function step(name, fn) {
  try {
    const detail = await fn();
    console.log(`PASS ${name}${detail ? ` (${detail})` : ""}`);
  } catch (err) {
    failures++;
    console.log(`FAIL ${name}: ${err?.name ?? "Error"}: ${err?.message ?? err}`);
  }
}

// The call must raise ErrorClass, with code when one is given.
async function raises(ErrorClass, fn, code) {
  try {
    await fn();
  } catch (err) {
    if (!(err instanceof ErrorClass)) throw err;
    if (code !== undefined && err.code !== code) throw new Error(`${err.constructor.name} with code ${err.code}, want ${code}: ${err.message}`);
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
  assert(box.name === state.name && box.timeoutSeconds === 1800 && box.idleTimeoutSeconds === 300, box);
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
    const ids = (await sandboxes.list({ limit: 100 })).map((it) => it.sandbox.id);
    assert(ids.includes(state.id), ids);
    return `${ids.length} listed`;
  });
  await step("list status filter", async () => {
    const running = (await sandboxes.list({ status: ["running"] })).map((it) => it.sandbox.id);
    const ended = (await sandboxes.list({ status: ["terminated"] })).map((it) => it.sandbox.id);
    assert(running.includes(state.id) && !ended.includes(state.id), { running, ended });
  });
  await step("list name filter", async () => {
    const ids = (await sandboxes.list({ name: state.name })).map((it) => it.sandbox.id);
    assert(ids.length === 1 && ids[0] === state.id, ids);
  });
  await step("exec output and exit code", async () => {
    const { out, code } = await runCommand(state.id, "printf sdk-ok; echo err >&2; exit 3");
    assert(out.includes("sdk-ok") && code === 3, { out, code });
  });
  await step("exec().result()", async () => {
    // v1.11.0: result() collects both streams and the exit code.
    const got = await sandboxes.exec(state.id, "printf out-ok; printf err-ok >&2; exit 5").result();
    assert(got.stdout === "out-ok" && got.stderr === "err-ok" && got.exitCode === 5, got);
    return "stdout, stderr, exitCode 5";
  });
  await step("exec env, HOME and cwd", async () => {
    const { out, code } = await runCommand(state.id, 'printf %s "$SDK_COMPAT_ENV"; printf " %s" "$HOME"; printf " %s" "$PWD"');
    assert(code === 0 && out.startsWith("env-ok "), { out, code });
    // The default image starts a command in /root, its home directory.
    const [, home, cwd] = out.split(" ");
    assert(cwd === "/root" && home === cwd, { out, code });
    return out;
  });
  await step("upload / download", async () => {
    await sandboxes.upload(state.id, "/tmp/sdk-compat-ts.txt", new TextEncoder().encode("payload-ts\n"));
    const got = text(await sandboxes.download(state.id, "/tmp/sdk-compat-ts.txt"));
    assert(got === "payload-ts\n", got);
  });
  await step("upload / download relative path", async () => {
    await sandboxes.upload(state.id, "sdk-compat-rel.txt", "relative\n");
    // A relative path resolves from the directory a command starts in.
    const { out } = await runCommand(state.id, "cat sdk-compat-rel.txt");
    assert(out === "relative\n", out);
    assert(text(await sandboxes.download(state.id, "sdk-compat-rel.txt")) === "relative\n", "download");
    return "from the starting directory";
  });
  await step("copyTo / copyFrom", async () => {
    // v1.10.0: stream from and to a local file.
    await writeFile(join(scratch, "in.txt"), "copy-ts\n");
    await sandboxes.copyTo(state.id, { localPath: join(scratch, "in.txt"), remotePath: "/tmp/sdk-compat-copy.txt" });
    const got = await sandboxes.copyFrom(state.id, { remotePath: "/tmp/sdk-compat-copy.txt", localPath: join(scratch, "out.txt") });
    assert(got.size === 8 && (await readFile(join(scratch, "out.txt"), "utf8")) === "copy-ts\n", got);
    return `${got.size} bytes round trip`;
  });
  await step("download missing file", () => notFound(() => sandboxes.download(state.id, "/tmp/does-not-exist-sdk")));
  await step("create with idleTimeoutSeconds 59 refused", async () => {
    // Render's 400 invalid_idle_timeout_seconds, which no class maps: a ClientError.
    try {
      const box = await sandboxes.create({ plan: "1c-2g", idleTimeoutSeconds: 59, networkPolicy: denyAll });
      created.add(box.id);
    } catch (err) {
      if (!(err instanceof ClientError) || err.statusCode !== 400 || !/idle/i.test(err.message)) throw err;
      return `${err.constructor.name} 400 code=${err.code}: ${err.message}`;
    }
    throw new Error("a 59 s idle timeout was accepted");
  });
  await step("get / terminate / suspend unknown sandbox", async () => {
    // v1.12.0: SandboxNotFoundError for an id that was never valid.
    const said = await raises(SandboxNotFoundError, () => sandboxes.get(missingSandbox));
    await raises(SandboxNotFoundError, () => sandboxes.terminate(missingSandbox));
    await raises(SandboxNotFoundError, () => sandboxes.suspend(missingSandbox));
    return said;
  });
  if (state.defaultGroup) {
    await step("listGroups", async () => {
      const list = await sandboxes.listGroups();
      const defaults = list.filter((it) => it.sandboxGroup.isDefault).map((it) => it.sandboxGroup.id);
      assert(defaults.length === 1 && defaults[0] === state.defaultGroup, defaults);
      return `${list.length} groups`;
    });
    await step("setDefaultGroup (current default)", async () => {
      const group = await sandboxes.setDefaultGroup(state.defaultGroup);
      assert(group.id === state.defaultGroup && group.isDefault, group);
    });
    await step("deleteGroup default refused", () =>
      raises(SandboxGroupDefaultNotDeletableError, () => sandboxes.deleteGroup(state.defaultGroup)),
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
    await step("createGroup({environmentId}) / setGroupEnvironment", async () => {
      // v1.10.0, on a second group in a disposable project with two environments.
      const project = await api("POST", "/projects", {
        name: `sdk-compat-${run}`,
        ownerId: process.env.RENDER_WORKSPACE_ID,
        environments: [{ name: "a" }, { name: "b" }],
      });
      projects.add(project.id);
      const [envA, envB] = project.environmentIds;
      const group = await sandboxes.createGroup({ name: `${state.name}-env`, environmentId: envA });
      groups.add(group.id);
      assert(group.environmentId === envA, group);
      assert((await sandboxes.getGroup(group.id)).environmentId === envA, "getGroup");
      const moved = await sandboxes.setGroupEnvironment(group.id, envB);
      assert(moved.environmentId === envB, moved);
      const cleared = await sandboxes.setGroupEnvironment(group.id, null);
      assert(cleared.environmentId == null, cleared);
      // Clearing a group in no environment returns it unchanged.
      assert((await sandboxes.setGroupEnvironment(group.id, null)).environmentId == null, "cleared again");
      await sandboxes.deleteGroup(group.id);
      groups.delete(group.id);
      await api("DELETE", `/projects/${project.id}`);
      projects.delete(project.id);
      return "created in A, moved to B, cleared, cleared again";
    });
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
      assert(box.sandboxGroupId === state.group && box.status === "running", box);
      const ids = (await sandboxes.list({ sandboxGroupId: state.group })).map((it) => it.sandbox.id);
      assert(ids.length === 1 && ids[0] === box.id, ids);
    });
    await step("list limit and cursor", async () => {
      const first = await sandboxes.list({ limit: 1 });
      const second = await sandboxes.list({ limit: 1, cursor: first[0].cursor });
      assert(first.length === 1 && second.length === 1 && second[0].sandbox.id !== first[0].sandbox.id, { first, second });
    });
    await step("images.import / waitUntilReady / get", async () => {
      const image = await sandboxes.images.import({ sandboxGroupId: state.group, name: imageName, source: imageSource });
      state.image = image.id;
      const ready = await sandboxes.images.waitUntilReady({ sandboxGroupId: state.group, imageId: image.id }, { timeoutMs: 600_000 });
      assert(ready.status === "succeeded", ready);
      const again = await sandboxes.images.get({ sandboxGroupId: state.group, imageId: image.id });
      assert(again.id === image.id, again);
      // v1.10.0: null unless the import failed.
      assert(ready.failureCode === null && again.failureCode === null, { ready: ready.failureCode, again: again.failureCode });
      return `${image.id}, failureCode null`;
    });
    if (state.image) {
      await step("create from an image still importing", async () => {
        // A second name, imported now: a create naming it while the import
        // runs is refused, and it succeeds afterwards.
        const name = `${imageName}-2`;
        const image = await sandboxes.images.import({ sandboxGroupId: state.group, name, source: imageSource });
        state.image2 = image.id;
        const said = await raises(
          SandboxImageNotReadyError,
          () => sandboxes.create({ sandboxGroupId: state.group, image: name, networkPolicy: denyAll }),
          "build_not_succeeded",
        );
        await sandboxes.images.waitUntilReady({ sandboxGroupId: state.group, imageId: image.id }, { timeoutMs: 600_000 });
        return said;
      });
    }
    if (state.image2) {
      await step("images.list filters and paging", async () => {
        const group = state.group;
        const ids = (items) => items.map((it) => it.image.id);
        const newestFirst = ids(await sandboxes.images.list({ sandboxGroupId: group }));
        assert(newestFirst.indexOf(state.image2) < newestFirst.indexOf(state.image), newestFirst);
        const named = ids(await sandboxes.images.list({ sandboxGroupId: group, name: imageName }));
        assert(named.length === 1 && named[0] === state.image, named);
        const done = await sandboxes.images.list({ sandboxGroupId: group, status: ["succeeded", "failed"] });
        assert(ids(done).includes(state.image) && ids(done).includes(state.image2), ids(done));
        assert(done.every((it) => ["succeeded", "failed"].includes(it.image.status)), done);
        const pending = ids(await sandboxes.images.list({ sandboxGroupId: group, status: ["pending"] }));
        assert(!pending.includes(state.image), pending);
        const first = await sandboxes.images.list({ sandboxGroupId: group, limit: 1 });
        const second = await sandboxes.images.list({ sandboxGroupId: group, limit: 1, cursor: first[0].cursor });
        assert(ids(first)[0] === newestFirst[0] && ids(second)[0] === newestFirst[1], { first, second });
        return `${newestFirst.length} newest first; name, status and limit with cursor`;
      });
      await step("images.delete / gone afterwards", async () => {
        const ref = { sandboxGroupId: state.group, imageId: state.image2 };
        await sandboxes.images.delete(ref);
        await sandboxes.images.delete(ref); // already deleted: succeeds
        await raises(SandboxImageNotFoundError, () => sandboxes.images.get(ref));
        const listed = (await sandboxes.images.list({ sandboxGroupId: state.group })).map((it) => it.image.id);
        assert(!listed.includes(state.image2), listed);
        const said = await raises(
          SandboxImageNotFoundError,
          () => sandboxes.images.delete({ sandboxGroupId: state.group, imageId: missingImage }),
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
        const { out, code } = await runCommand(box.id, "cat /etc/alpine-release");
        assert(code === 0 && out.trim(), { out, code });
        // A custom image's commands start, and its relative paths resolve, in
        // the image's WORKDIR.
        const cwd = (await runCommand(box.id, "pwd")).out.trim();
        assert(cwd === imageWorkdir, cwd);
        await sandboxes.upload(box.id, "sdk-compat-image-rel.txt", "relative\n");
        const got = await runCommand(box.id, `cat ${cwd}/sdk-compat-image-rel.txt`);
        assert(got.out === "relative\n" && got.code === 0, got);
        return `alpine ${out.trim()}, starts in ${cwd}`;
      });
      if (state.imageBox) {
        await step("images.delete of an image in use", async () => {
          const ref = { sandboxGroupId: state.group, imageId: state.image };
          try {
            await sandboxes.images.delete(ref);
          } catch (err) {
            assert(err instanceof SandboxImageInUseError && err.code === "image_in_use", { name: err.name, code: err.code, message: err.message });
            assert(err.message.includes(state.imageBox), err.message);
            await sandboxes.images.get(ref);
            return `${err.constructor.name} ${err.statusCode} ${err.code}`;
          }
          throw new Error("an image in use was deleted");
        });
      }
      await step("builds.create / builds.get (deprecated)", async () => {
        // The same import again returns the image the group already has.
        const again = await sandboxes.builds.create({ sandboxGroupId: state.group, name: imageName, sourceImage: imageSource });
        assert(again.id === state.image, again);
        const build = await sandboxes.builds.get({ sandboxGroupId: state.group, buildId: state.image });
        assert(build.id === state.image, build);
      });
    }
    await step("create / images.get with unknown image", async () => {
      const said = await raises(SandboxImageNotFoundError, () =>
        sandboxes.create({ sandboxGroupId: state.group, image: `sdk-compat-none-${run}`, networkPolicy: denyAll }),
      );
      await raises(SandboxImageNotFoundError, () => sandboxes.images.get({ sandboxGroupId: state.group, imageId: missingImage }));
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
          const got = await raises(ClientError, () => sandboxes.snapshots.create(input));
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
        const snap = await sandboxes.snapshots.create({ sandboxId: state.grouped, kind: "filesystem", name: snapshotName, wait: true });
        state.snapshot = snap.id;
        assert(snap.status === "available" && snap.kind === "filesystem" && snap.sizeBytes && snap.capturedAt, snap);
        assert(snap.sandboxGroupId === group && snap.sourceSandboxId === state.grouped, snap);
        const box = await sandboxes.get(state.grouped);
        assert(box.status === "running", box.status);
        return `${snap.id} ${snap.sizeBytes} B, the sandbox kept running`;
      });
      if (state.snapshot) {
        await step("snapshots.get / list", async () => {
          const snap = await sandboxes.snapshots.get({ sandboxGroupId: group, snapshotId: state.snapshot });
          assert(snap.id === state.snapshot && snap.name === snapshotName, snap);
          const listed = (await sandboxes.snapshots.list({ sandboxGroupId: group })).map((it) => it.snapshot.id);
          const available = (await sandboxes.snapshots.list({ sandboxGroupId: group, status: ["available"] })).map((it) => it.snapshot.id);
          assert(listed.includes(state.snapshot) && available.includes(state.snapshot), { listed, available });
          return `${listed.length} listed`;
        });
        await step("create({snapshotId}) / create({snapshotName})", async () => {
          const said = [];
          for (const [label, source] of [
            ["snapshotId", { snapshotId: state.snapshot }],
            ["snapshotName", { snapshotName }],
          ]) {
            const box = await sandboxes.create({ sandboxGroupId: group, timeoutSeconds: 600, wait: true, ...source });
            created.add(box.id);
            const { out, code } = await runCommand(box.id, "cat $HOME/sdk-compat-marker.txt /tmp/sdk-compat-marker.txt");
            assert(out === run + run && code === 0, { label, out, code });
            assert(box.networkPolicy.type === "deny-all", box.networkPolicy);
            // The group's concurrency limit is 3 (updateGroup): make room again.
            await sandboxes.terminate(box.id);
            created.delete(box.id);
            said.push(`${label}: $HOME and /tmp markers back`);
          }
          await sandboxes.snapshots.get({ sandboxGroupId: group, snapshotId: state.snapshot });
          return `${said.join("; ")}; the snapshot remains`;
        });
        await step("snapshots.create({ttlSeconds}) / delete and restore while creating", async () => {
          // v1.10.0's ttlSeconds is echoed; a capture still running can be
          // neither deleted (snapshot_creating) nor restored (snapshot_not_available).
          const snap = await sandboxes.snapshots.create({ sandboxId: state.grouped, kind: "filesystem", ttlSeconds: 600 });
          assert(snap.ttlSeconds === 600, snap);
          const said = await raises(
            SandboxSnapshotNotReadyError,
            () => sandboxes.snapshots.delete({ sandboxGroupId: group, snapshotId: snap.id }),
            "snapshot_creating",
          );
          const restore = await raises(
            SandboxSnapshotNotReadyError,
            () => sandboxes.create({ sandboxGroupId: group, snapshotId: snap.id }),
            "snapshot_not_available",
          );
          await sandboxes.snapshots.waitUntilAvailable({ sandboxGroupId: group, snapshotId: snap.id });
          await sandboxes.snapshots.delete({ sandboxGroupId: group, snapshotId: snap.id });
          return `ttlSeconds=600 echoed; delete: ${said}; restore: ${restore}`;
        });
        await step("snapshots.delete / gone afterwards", async () => {
          const ref = { sandboxGroupId: group, snapshotId: state.snapshot };
          await sandboxes.snapshots.delete(ref);
          await raises(SandboxSnapshotNotFoundError, () => sandboxes.snapshots.get(ref));
          await sandboxes.snapshots.delete(ref); // 204 again
          await raises(SandboxSnapshotNotFoundError, () => sandboxes.create({ sandboxGroupId: group, snapshotId: state.snapshot }));
          const listed = (await sandboxes.snapshots.list({ sandboxGroupId: group })).map((it) => it.snapshot.id);
          assert(!listed.includes(state.snapshot), listed);
          return "reads, restores and lists as gone; a second delete succeeds";
        });
      }
      await step("snapshots.get unknown", () =>
        raises(SandboxSnapshotNotFoundError, () =>
          sandboxes.snapshots.get({ sandboxGroupId: group, snapshotId: "snp-d0000000000000000000" }),
        ),
      );
    }
    await step("credentials.* / SandboxCredentialNotFoundError", async () => {
      const creds = sandboxes.credentials;
      const ref = { sandboxGroupId: state.group, credentialId: `sdk-cred-ts-${run}` };
      const made = await creds.create({
        ...ref,
        domain: "api.example.com",
        value: `sk-sdk-compat-ts-${run}`,
        injection: { type: "header", name: "Authorization", template: "Bearer ${SECRET}" },
        methods: ["GET"],
      });
      assert(made.id === ref.credentialId && made.version.id === 1 && !JSON.stringify(made).includes("sk-sdk-compat"), made);
      assert((await creds.get(ref)).id === ref.credentialId, "get");
      assert((await creds.list({ sandboxGroupId: state.group })).map((c) => c.id).join() === ref.credentialId, "list");
      const changed = await creds.update({ ...ref, value: `sk-sdk-compat-ts2-${run}`, enabled: false });
      assert(changed.version.id === 2 && changed.enabled === false, changed);
      assert((await creds.listVersions(ref)).map((v) => v.id).join() === "2,1", "listVersions");
      const back = await creds.restore({ ...ref, versionId: 1 });
      assert(back.version.restoredFromVersionId === 1 && back.enabled === true, back);
      await creds.delete(ref);
      await creds.delete(ref); // one that does not exist: succeeds
      const said = await raises(SandboxCredentialNotFoundError, () => creds.get(ref));
      await raises(SandboxCredentialNotFoundError, () => creds.listVersions(ref));
      return `create/get/list/update/listVersions/restore/delete; ${said}`;
    });
    await step("deleteGroup", async () => {
      await sandboxes.deleteGroup(state.group);
      groups.delete(state.group);
      for (const id of [...created]) {
        if ((await sandboxes.get(id)).status === "terminated") created.delete(id);
      }
    });
  }
  await step("suspend / exec resumes", async () => {
    // v1.11.0: suspend returns once the suspension starts, and again while
    // the sandbox is suspending or suspended; the next connection resumes it.
    // A file in /tmp is kept, as Render keeps the local filesystem while
    // suspended (w4/m819, ADR104 D4).
    const marked = await runCommand(state.id, `printf ${run} > /tmp/sdk-compat-suspend.txt`);
    assert(marked.code === 0, marked);
    await sandboxes.suspend(state.id);
    await sandboxes.suspend(state.id);
    const deadline = Date.now() + 300_000;
    for (;;) {
      const { status } = await sandboxes.get(state.id);
      if (status === "suspended") break;
      assert(["running", "suspending"].includes(status) && Date.now() < deadline, status);
      await new Promise((resolve) => setTimeout(resolve, 3000));
    }
    await sandboxes.suspend(state.id);
    const started = Date.now();
    const got = await sandboxes.exec(state.id, "printf resumed; cat /tmp/sdk-compat-suspend.txt").result();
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
      assert(ok, { name: err.name, status: err.statusCode, code: err.code, message: err.message });
      return `${err.constructor.name} ${err.statusCode} ${err.code}: ${err.message}`;
    }
    throw new Error("an ended sandbox did not refuse");
  };
  await step("exec after terminate", () => ended(() => runCommand(state.id, "true")));
  await step("upload / download after terminate", async () => {
    await ended(() => sandboxes.upload(state.id, "/tmp/sdk-compat-ts.txt", "late\n"));
    return ended(() => sandboxes.download(state.id, "/tmp/sdk-compat-ts.txt"));
  });
  await step("copyTo / copyFrom after terminate", async () => {
    await ended(() => sandboxes.copyTo(state.id, { localPath: join(scratch, "in.txt"), remotePath: "/tmp/sdk-compat-copy.txt" }));
    return ended(() => sandboxes.copyFrom(state.id, { remotePath: "/tmp/sdk-compat-copy.txt", localPath: join(scratch, "late.txt") }));
  });
  await step("suspend after terminate", async () => {
    // Not running: a ClientError with code sandbox_not_running (v1.11.0).
    const said = await raises(ClientError, () => sandboxes.suspend(state.id), "sandbox_not_running");
    assert(/ 409 /.test(said), said);
    return said;
  });
}
for (const id of created) {
  await sandboxes.terminate(id).catch((err) => console.error(`cleanup: ${id}: ${err.message}`));
}
for (const id of groups) {
  await sandboxes.deleteGroup(id).catch((err) => console.error(`cleanup: group ${id}: ${err.message}`));
}
for (const id of projects) {
  await api("DELETE", `/projects/${id}`).catch((err) => console.error(`cleanup: project ${id}: ${err.message}`));
}
await rm(scratch, { recursive: true, force: true });
process.exit(failures);
