// @vitest-environment node
//
// Exercises the actual local-bex.mjs dev-stub server (not a reimplementation of
// it) over real HTTP, so drift between this stub and the real bex-api schema
// (WorkspaceMembersQuery: subject/userId/email/role/createdAt, w6/m10) fails a
// test instead of silently rotting — the offline Team page verification
// w6/m11/t004 exists to cover.
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { spawn } from "node:child_process";
import { readFileSync } from "node:fs";
import { connect } from "node:net";
import { networkInterfaces } from "node:os";
import { fileURLToPath } from "node:url";
import path from "node:path";
import { TranscriptStreamStore } from "../../src/features/agent-sessions/lib/transcript-stream-store";
import { createAgentSessionTransport } from "../../src/features/agent-sessions/lib/transport";

const scriptPath = fileURLToPath(new URL("../local-bex.mjs", import.meta.url));
const PORT = 8137; // distinct from the dev default (8099) to avoid clashing with a running `yarn local-bex`
const BASE = `http://localhost:${PORT}`;

let child;

async function graphql(operationName, query, variables = {}, base = BASE) {
  const res = await fetch(`${base}/graphql`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ operationName, query, variables }),
  });
  return res.json();
}

async function waitForServer(base = BASE) {
  const deadline = Date.now() + 10_000;
  while (Date.now() < deadline) {
    try {
      const res = await fetch(`${base}/graphql`, { method: "OPTIONS" });
      if (res.status === 204) return;
    } catch {
      // not up yet
    }
    await new Promise((r) => setTimeout(r, 100));
  }
  throw new Error("local-bex.mjs did not start in time");
}

beforeAll(async () => {
  child = spawn(process.execPath, [scriptPath], {
    cwd: path.dirname(scriptPath),
    env: { ...process.env, PORT: String(PORT) },
    stdio: "ignore",
  });
  await waitForServer();
});

afterAll(() => {
  child?.kill();
});

const WORKSPACE_MEMBERS_QUERY = `
  query WorkspaceMembers($workspaceId: String!) {
    workspaceMembers(workspaceId: $workspaceId) {
      subject
      userId
      email
      role
      createdAt
    }
  }
`;

describe("local-bex.mjs listener", () => {
  const opens = (host) =>
    new Promise((resolve) => {
      const socket = connect({ host, port: PORT, timeout: 3000 });
      const end = (answer) => {
        socket.destroy();
        resolve(answer);
      };
      socket.on("connect", () => end(true));
      socket.on("error", () => end(false));
      socket.on("timeout", () => end(false));
    });
  const own = Object.values(networkInterfaces())
    .flat()
    .find(({ family, internal }) => family === "IPv4" && !internal)?.address;

  it.skipIf(!own)("answers this machine only", async () => {
    expect(await opens("127.0.0.1")).toBe(true);
    expect(await opens(own)).toBe(false);
  });
});

describe("local-bex.mjs GitHub connections", () => {
  it("answers the plural connection query used by create source pickers", async () => {
    const { data, errors } = await graphql(
      "GitConnections",
      `
        query GitConnections {
          gitConnections {
            accountLogin
            installationId
            installUrl
          }
        }
      `,
    );

    expect(errors).toBeUndefined();
    expect(data.gitConnections).toEqual([
      expect.objectContaining({
        accountLogin: "acme-corp",
        installationId: 87654321,
      }),
    ]);
  });
});

describe("local-bex.mjs workspaceMembers", () => {
  it("returns enriched member rows (userId + email) for the default workspace", async () => {
    const { data, errors } = await graphql(
      "WorkspaceMembers",
      WORKSPACE_MEMBERS_QUERY,
      {
        workspaceId: "tea-localdefault00000001",
      },
    );

    expect(errors).toBeUndefined();
    expect(Array.isArray(data.workspaceMembers)).toBe(true);
    expect(data.workspaceMembers.length).toBeGreaterThan(0);

    for (const member of data.workspaceMembers) {
      expect(typeof member.subject).toBe("string");
      expect(member.subject.length).toBeGreaterThan(0);
      // userId/email/role/createdAt must at least be present on the shape
      // (possibly empty string for email — the honest-degrade case below),
      // matching WorkspaceMembersQuery's selection set exactly.
      expect(member).toHaveProperty("userId");
      expect(member).toHaveProperty("email");
      expect(member).toHaveProperty("role");
      expect(member).toHaveProperty("createdAt");
    }

    // At least one row must be fully enriched (email-primary identity, the
    // behavior w6/m10's Team page click-through verifies) ...
    expect(data.workspaceMembers.some((m) => m.email && m.userId)).toBe(true);
    // ... and at least one row exercises the degraded case (userId resolved,
    // email lookup missed) so the userId-fallback rendering path isn't dead code.
    expect(data.workspaceMembers.some((m) => m.userId && !m.email)).toBe(true);
  });

  it("scopes members per workspace — an unseeded workspace returns none, not another workspace's rows", async () => {
    const { data, errors } = await graphql(
      "WorkspaceMembers",
      WORKSPACE_MEMBERS_QUERY,
      {
        workspaceId: "tea-localsecond000000002",
      },
    );

    expect(errors).toBeUndefined();
    expect(data.workspaceMembers).toEqual([]);
  });

  it("returns an empty list for an unknown workspace id rather than erroring", async () => {
    const { data, errors } = await graphql(
      "WorkspaceMembers",
      WORKSPACE_MEMBERS_QUERY,
      {
        workspaceId: "tea-does-not-exist",
      },
    );

    expect(errors).toBeUndefined();
    expect(data.workspaceMembers).toEqual([]);
  });
});

const DEPLOY_HOOK_QUERY = `
  query DeployHook($serviceId: String!) {
    deployHook(serviceId: $serviceId) { url }
  }
`;

const REGENERATE_DEPLOY_HOOK_MUTATION = `
  mutation RegenerateDeployHook($serviceId: String!) {
    regenerateDeployHook(serviceId: $serviceId) { url }
  }
`;

describe("local-bex.mjs deploy hooks", () => {
  it("triggers without auth and invalidates the old URL after regeneration", async () => {
    const firstResult = await graphql("DeployHook", DEPLOY_HOOK_QUERY, {
      serviceId: "eden-cms-v2",
    });
    const firstURL = firstResult.data.deployHook.url;

    const firstTrigger = await fetch(firstURL, { method: "POST" });
    expect(firstTrigger.status).toBe(200);
    await expect(firstTrigger.json()).resolves.toMatchObject({
      deploy: { id: expect.stringMatching(/^dep-local-hook-/) },
    });

    const rotatedResult = await graphql(
      "RegenerateDeployHook",
      REGENERATE_DEPLOY_HOOK_MUTATION,
      { serviceId: "eden-cms-v2" },
    );
    const rotatedURL = rotatedResult.data.regenerateDeployHook.url;
    expect(rotatedURL).not.toBe(firstURL);

    expect((await fetch(firstURL)).status).toBe(404);
    expect((await fetch(rotatedURL)).status).toBe(200);
  });
});

// The stub's sandboxes are what a group's Sandboxes page is walked against
// offline (w3/m749): a suspension that reads suspending and then suspended, a
// refusal with bex-api's kind of sentence, and a selection that can hold a
// sandbox that is not running.
describe("local-bex.mjs sandbox group pages", () => {
  const page = () =>
    graphql("SandboxGroupSandboxesPage", "", {
      id: "sbg-localdefault",
      input: { sandboxGroupId: "sbg-localdefault" },
    });
  const statusOf = (result, id) =>
    result.data.sandboxesForGroup.sandboxes.find((s) => s.id === id)?.status;

  it("lists a group's sandboxes in every state the page's actions tell apart", async () => {
    const result = await page();
    const statuses = result.data.sandboxesForGroup.sandboxes.map(
      (s) => s.status,
    );
    expect(statuses.filter((s) => s === "running").length).toBeGreaterThan(1);
    expect(statuses).toEqual(
      expect.arrayContaining(["suspended", "creating", "terminated"]),
    );
    expect(result.data.sandboxGroup.runningSandboxCount).toBe(
      statuses.filter((s) => s === "running" || s === "creating").length,
    );
  });

  it("suspends a running sandbox and refuses the one named for it", async () => {
    const id = "sbx-localrunning00000001";
    const accepted = await graphql("SuspendGroupSandbox", "", { id });
    expect(accepted.data.suspendSandbox).toBe(true);
    expect(statusOf(await page(), id)).toBe("suspending");
    const details = await graphql("SandboxDetails", "", { id });
    expect(details.data.sandbox.status).toBe("suspending");

    const refused = await graphql("SuspendGroupSandbox", "", {
      id: "sbx-localrefused00000003",
    });
    expect(refused.data).toBeUndefined();
    expect(refused.errors[0].message).toMatch(/cannot be suspended/);
    expect(statusOf(await page(), "sbx-localrefused00000003")).toBe("running");
  });

  it("renames a group, refusing a taken name as bex-api does (w1/m760)", async () => {
    const rename = (name) =>
      graphql("UpdateSandboxGroupName", "", { id: "sbg-localnightly", name });
    const taken = await rename("default");
    expect(taken.errors[0].extensions).toEqual({
      code: "SANDBOX_GROUP_NAME_TAKEN",
      field: "name",
    });
    const invalid = await rename(" padded");
    expect(invalid.errors[0].extensions.code).toBe(
      "SANDBOX_GROUP_NAME_INVALID",
    );
    const renamed = await rename("nightly-evals");
    expect(renamed.data.updateSandboxGroup).toEqual({
      __typename: "SandboxGroup",
      id: "sbg-localnightly",
      name: "nightly-evals",
    });
    const read = await graphql("SandboxGroup", "", { id: "sbg-localnightly" });
    expect(read.data.sandboxGroup.name).toBe("nightly-evals");
  });

  // w1/227: a link to a group of the local user's other workspace is walked
  // offline against bex-api's read, which the page makes by id alone.
  it("reads a group as bex-api does: by id alone from any of the user's workspaces", async () => {
    const read = (variables) => graphql("SandboxGroup", "", variables);
    const staging = await read({ id: "sbg-localstaging00000001" });
    expect(staging.data.sandboxGroup.ownerId).toBe("tea-localsecond000000002");
    const named = await read({
      id: "sbg-localstaging00000001",
      ownerId: "tea-localdefault00000001",
    });
    expect(named.errors[0].extensions.code).toBe("SANDBOX_GROUP_NOT_FOUND");
    const foreign = await read({ id: "sbg-localforeign00000001" });
    expect(foreign.errors[0].extensions.code).toBe("SANDBOX_GROUP_NOT_FOUND");
  });

  it("answers a sandbox's cost on the drawer's read and none on the list (w1/m759)", async () => {
    const details = await graphql("SandboxDetails", "", {
      id: "sbx-localended0000000006",
    });
    expect(details.data.sandbox.cost).toEqual({
      __typename: "SandboxCost",
      amountUsd: expect.stringMatching(/^\d+\.\d{2,6}$/),
      currency: "USD",
    });
    for (const sandbox of (await page()).data.sandboxesForGroup.sandboxes) {
      expect(sandbox).not.toHaveProperty("cost");
    }
  });
});

describe("local-bex.mjs Build & Deploy settings", () => {
  it("persists Start Command and Dockerfile Path across a fresh server read", async () => {
    const start = await graphql(
      "SetStartCommand",
      `
        mutation SetStartCommand($id: String!, $command: String!) {
          setStartCommand(id: $id, command: $command) {
            startCommand
          }
        }
      `,
      { id: "eden-cms-v2", command: "bin/server" },
    );
    expect(start.errors).toBeUndefined();
    expect(start.data.setStartCommand.startCommand).toBe("bin/server");

    const pathResult = await graphql(
      "SetDockerfilePath",
      `
        mutation SetDockerfilePath($id: String!, $dockerfilePath: String!) {
          setDockerfilePath(id: $id, dockerfilePath: $dockerfilePath) {
            dockerfilePath
          }
        }
      `,
      {
        id: "eden-cms-v2",
        dockerfilePath: "docker/Dockerfile.prod",
      },
    );
    expect(pathResult.errors).toBeUndefined();
    expect(pathResult.data.setDockerfilePath.dockerfilePath).toBe(
      "docker/Dockerfile.prod",
    );

    const read = await graphql(
      "Server",
      `
        query Server($id: String!) {
          server(id: $id) {
            startCommand
            dockerfilePath
          }
        }
      `,
      { id: "eden-cms-v2" },
    );
    expect(read.data.server).toMatchObject({
      startCommand: "bin/server",
      dockerfilePath: "docker/Dockerfile.prod",
    });
  });
});

describe("local-bex.mjs service environment", () => {
  it("returns paged key/name shapes without bulk secret material", async () => {
    const env = await graphql(
      "EnvVarKeys",
      `
        query EnvVarKeys($serviceId: String!) {
          envVars(serviceId: $serviceId) {
            envVar {
              id
              key
            }
            cursor
          }
        }
      `,
      { serviceId: "eden-cms-v2" },
    );
    expect(env.errors).toBeUndefined();
    expect(env.data.envVars).toEqual(
      expect.arrayContaining([
        expect.objectContaining({
          envVar: {
            id: "APP_MODE",
            key: "APP_MODE",
            managedBy: "",
            __typename: "EnvVarListValue",
          },
          cursor: "APP_MODE",
        }),
      ]),
    );
    expect(JSON.stringify(env.data)).not.toContain("production");

    const files = await graphql(
      "SecretFileNames",
      `
        query SecretFileNames($serviceId: String!) {
          secretFiles(serviceId: $serviceId) {
            secretFile {
              id
              name
            }
            cursor
          }
        }
      `,
      { serviceId: "eden-cms-v2" },
    );
    expect(files.errors).toBeUndefined();
    expect(files.data.secretFiles[0].secretFile.name).toBe(
      "service-account.json",
    );
    expect(JSON.stringify(files.data)).not.toContain("project");
  });

  it("applies one sparse save-only patch and preserves omitted values", async () => {
    const patched = await graphql(
      "PatchServiceEnvironment",
      `
        mutation PatchServiceEnvironment(
          $serviceId: String!
          $envVars: [EnvironmentEnvVarPatchInput!]
          $secretFiles: [EnvironmentSecretFilePatchInput!]
          $saveMode: String!
        ) {
          patchServiceEnvironment(
            serviceId: $serviceId
            envVars: $envVars
            secretFiles: $secretFiles
            saveMode: $saveMode
          ) {
            envVarKeys
            secretFileNames
            rolledOut
          }
        }
      `,
      {
        serviceId: "eden-cms-v2",
        saveMode: "save_only",
        envVars: [
          { key: "APP_STAGE", fromKey: "APP_MODE" },
          { key: "ADDED", value: "new-secret" },
        ],
        secretFiles: [
          { name: "renamed.json", fromName: "service-account.json" },
        ],
      },
    );
    expect(patched.errors).toBeUndefined();
    expect(patched.data.patchServiceEnvironment).toMatchObject({
      envVarKeys: ["ADDED", "APP_STAGE", "DATABASE_URL"],
      secretFileNames: ["renamed.json"],
      rolledOut: false,
    });
    expect(JSON.stringify(patched.data)).not.toContain("new-secret");

    const unchanged = await graphql(
      "EnvVarValue",
      `
        query EnvVarValue($id: String!, $key: String!) {
          service(id: $id) {
            envVar(key: $key) {
              key
              value
            }
          }
        }
      `,
      { id: "eden-cms-v2", key: "DATABASE_URL" },
    );
    expect(unchanged.data.service.envVar.value).toContain("postgres://");
  });

  // w1/208: the Environment page opens the deploy a save started, so a
  // deploying save answers one the deploy page can read.
  it("answers the deploy a deploying save started, and none for Save only", async () => {
    const saveAs = async (saveMode) =>
      (
        await graphql(
          "PatchServiceEnvironment",
          `
            mutation PatchServiceEnvironment(
              $serviceId: String!
              $envVars: [EnvironmentEnvVarPatchInput!]
              $saveMode: String!
            ) {
              patchServiceEnvironment(
                serviceId: $serviceId
                envVars: $envVars
                saveMode: $saveMode
              ) {
                rolledOut
                deployId
                buildId
              }
            }
          `,
          {
            serviceId: "eden-cms-v2",
            saveMode,
            envVars: [{ key: "FAKE_FLAG", value: saveMode }],
          },
        )
      ).data.patchServiceEnvironment;

    expect(await saveAs("save_only")).toMatchObject({
      rolledOut: false,
      deployId: null,
      buildId: null,
    });
    const deployed = await saveAs("deploy");
    expect(deployed).toMatchObject({ rolledOut: true, buildId: null });
    const opened = await graphql(
      "Deploy",
      `
        query Deploy($serviceId: String!, $deployId: String!) {
          deploy(serviceId: $serviceId, deployId: $deployId) {
            id
            trigger
          }
        }
      `,
      { serviceId: "eden-cms-v2", deployId: deployed.deployId },
    );
    expect(opened.data.deploy).toMatchObject({
      id: deployed.deployId,
      trigger: "config_change",
    });
  });
});

describe("local-bex.mjs service environment groups", () => {
  it("creates a populated group already linked, then unlinks and relinks it", async () => {
    const created = await graphql(
      "CreateEnvGroup",
      `
        mutation CreateEnvGroup($name: String!) {
          createEnvGroup(name: $name) {
            id
            name
          }
        }
      `,
      {
        name: "browser-shared",
        ownerId: "tea-localdefault00000001",
        envVars: [{ key: "SHARED_BROWSER", value: "fixture-only" }],
        secretFiles: [{ name: "shared.pem", content: "fixture-only" }],
        serviceIds: ["eden-cms-v2"],
      },
    );
    expect(created.errors).toBeUndefined();
    const id = created.data.createEnvGroup.id;

    const list = async () =>
      graphql(
        "EnvGroups",
        `
          query EnvGroups($ownerId: String) {
            envGroups(ownerId: $ownerId) {
              id
              name
              serviceLinks
              envVars {
                key
              }
              secretFiles {
                name
              }
            }
          }
        `,
        { ownerId: "tea-localdefault00000001" },
      );
    let group = (await list()).data.envGroups.find(
      (candidate) => candidate.id === id,
    );
    expect(group).toMatchObject({
      name: "browser-shared",
      serviceLinks: ["eden-cms-v2"],
      envVars: [{ key: "SHARED_BROWSER", __typename: "EnvVar" }],
      secretFiles: [{ name: "shared.pem", __typename: "SecretFile" }],
    });
    expect(JSON.stringify(group)).not.toContain("fixture-only");

    await graphql(
      "UnlinkEnvGroup",
      `
        mutation UnlinkEnvGroup($id: String!, $serviceId: String!) {
          unlinkEnvGroup(id: $id, serviceId: $serviceId) {
            deployId
            buildId
          }
        }
      `,
      { id, serviceId: "eden-cms-v2" },
    );
    group = (await list()).data.envGroups.find(
      (candidate) => candidate.id === id,
    );
    expect(group.serviceLinks).toEqual([]);

    await graphql(
      "LinkEnvGroup",
      `
        mutation LinkEnvGroup($id: String!, $serviceId: String!) {
          linkEnvGroup(id: $id, serviceId: $serviceId) {
            deployId
            buildId
          }
        }
      `,
      { id, serviceId: "eden-cms-v2" },
    );
    group = (await list()).data.envGroups.find(
      (candidate) => candidate.id === id,
    );
    expect(group.serviceLinks).toEqual(["eden-cms-v2"]);
  });

  it("answers the group's own page by id, and null for an unknown id (w1/214)", async () => {
    const read = (id) =>
      graphql(
        "EnvGroup",
        `
          query EnvGroup($id: String!) {
            envGroup(id: $id) {
              id
              name
              serviceLinks
            }
          }
        `,
        { id },
      );
    const seeded = await read("evg-localproduction");
    expect(seeded.errors).toBeUndefined();
    expect(seeded.data.envGroup).toMatchObject({
      id: "evg-localproduction",
      name: "production-shared",
      serviceLinks: ["eden-cms-v2"],
    });
    expect((await read("evg-missing")).data.envGroup).toBeNull();
  });
});

describe("local-bex.mjs API keys", () => {
  it("mints one bearer key from its id and secret, and never lists either again", async () => {
    // bex-api's contract (docs/ADR012-auth.md §8e, w7/m426): `key` is the one
    // string sent as Authorization: Bearer, `bex_<id>_<secret>`, and it exists
    // only in the create response.
    const ownerId = "tea-localdefault00000001";
    const { data, errors } = await graphql(
      "CreateApiKey",
      `
        mutation CreateApiKey($name: String!, $ownerId: String) {
          createApiKey(name: $name, ownerId: $ownerId) {
            id
            name
            key
            secret
            createdAt
          }
        }
      `,
      { name: "deploy-agent", ownerId },
    );

    expect(errors).toBeUndefined();
    const { id, key, secret } = data.createApiKey;
    expect(id).toMatch(
      /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/,
    );
    expect(secret).toMatch(/^[A-Za-z0-9_-]{26}$/);
    expect(key).toBe(`bex_${id}_${secret}`);

    const listed = await graphql(
      "ApiKeys",
      `
        query ApiKeys($ownerId: String) {
          apiKeys(ownerId: $ownerId) {
            id
            name
            createdAt
            createdBy
            lastUsedAt
          }
        }
      `,
      { ownerId },
    );
    const row = listed.data.apiKeys.find((candidate) => candidate.id === id);
    expect(row).toMatchObject({ id, name: "deploy-agent" });
    expect(row).not.toHaveProperty("key");
    expect(row).not.toHaveProperty("secret");

    await graphql(
      "RevokeApiKey",
      `
        mutation RevokeApiKey($id: String!, $ownerId: String) {
          revokeApiKey(id: $id, ownerId: $ownerId)
        }
      `,
      { id, ownerId },
    );
  });

  it("keeps a key's permissions: All by default, then whatever the editor saves (w9/m496)", async () => {
    const ownerId = "tea-localdefault00000001";
    const PERMISSIONS = "permissions { all grants { permission level } }";
    const created = await graphql(
      "CreateApiKey",
      `
        mutation CreateApiKey($name: String!, $ownerId: String) {
          createApiKey(name: $name, ownerId: $ownerId) {
            id
          }
        }
      `,
      { name: "scoped-agent", ownerId },
    );
    const { id } = created.data.createApiKey;
    const list = async () =>
      (
        await graphql(
          "ApiKeys",
          `query ApiKeys($ownerId: String) { apiKeys(ownerId: $ownerId) { id ${PERMISSIONS} } }`,
          { ownerId },
        )
      ).data.apiKeys.find((key) => key.id === id);
    expect((await list()).permissions).toMatchObject({ all: true, grants: [] });

    const grants = [{ permission: "services", level: "read" }];
    const updated = await graphql(
      "UpdateApiKeyPermissions",
      `
        mutation UpdateApiKeyPermissions($id: String!, $ownerId: String, $permissions: ApiKeyPermissionsInput!) {
          updateApiKeyPermissions(id: $id, ownerId: $ownerId, permissions: $permissions) { id ${PERMISSIONS} }
        }
      `,
      { id, ownerId, permissions: { grants } },
    );
    expect(updated.errors).toBeUndefined();
    expect((await list()).permissions).toMatchObject({ all: false, grants });

    const catalog = await graphql(
      "ApiKeyPermissionCatalog",
      `
        query ApiKeyPermissionCatalog($ownerId: String) {
          apiKeyPermissionCatalog(ownerId: $ownerId) {
            id
            permissions {
              id
              levels {
                level
                grantable
              }
            }
          }
        }
      `,
      { ownerId },
    );
    const offered = catalog.data.apiKeyPermissionCatalog.flatMap((area) =>
      area.permissions.map((p) => p.id),
    );
    expect(offered).toContain("services");
  });
});

// Every chart of the Metrics pages has data. They read `metrics.series` for a
// service (w2/m852) and a bare list for a datastore: the other shape, or a
// metric the stub does not name, draws an empty chart with no error.
describe("local-bex.mjs metrics", () => {
  const read = (path) => readFileSync(new URL(path, import.meta.url), "utf8");
  const documents = read("../../src/features/metrics/api/metrics.graphql");
  const document = (name) =>
    documents.match(new RegExp(`^query ${name}\\([\\s\\S]*?^}`, "m"))[0];
  const window = {
    start: "2026-12-24T00:00:00Z",
    end: "2026-12-24T00:10:00Z",
    resolution: 60,
  };
  const names = (table) => {
    const types = read("../../src/features/metrics/types.ts");
    const body = types.match(new RegExp(`const ${table}[^{]*\\{([^}]*)\\}`))[1];
    return [...body.matchAll(/"([A-Z_]+)"/g)].map((match) => match[1]);
  };

  it("answers every metric a service's page charts", async () => {
    const listed = names("RENDER_METRIC_NAMES");
    expect(listed).toContain("CPU");
    for (const name of [...listed, "ENRICHED_BANDWIDTH"]) {
      if (name.endsWith("_TARGET")) continue; // the stub does not autoscale
      const { data } = await graphql("Metrics", document("Metrics"), {
        query: {
          ...window,
          name,
          filters: [{ field: "RESOURCE", values: ["eden-cms-v2"] }],
        },
      });
      expect(data.metrics.series[0]?.values, name).toHaveLength(11);
    }
  });

  it("answers every metric a datastore's page charts", async () => {
    const listed = names("RENDER_DATASTORE_METRIC_NAMES");
    expect(listed).toContain("DISK_ACTIVITY");
    for (const name of listed) {
      if (name.includes("REPLICATION")) continue; // no replica and no slot
      const { data } = await graphql(
        "DatastoreMetrics",
        document("DatastoreMetrics"),
        { query: { ...window, name, resource: "dpg-stub", kind: "database" } },
      );
      expect(data.datastoreMetrics[0]?.values, name).toHaveLength(11);
    }
  });
});

// A coding session's page: it crashes without a list of turns, and draws only
// the part types the agent driver sends (w3-routine/282).
describe("local-bex.mjs coding sessions", () => {
  const sessionId = "ags-demo00000000000000006";

  it("answers the session page's turn metadata with a list of turns", async () => {
    const { data } = await graphql("AgentSessionTurnMeta", "query", {
      id: sessionId,
    });
    expect(data.agentSessionTranscript.turns).toEqual([]);
  });

  it("replays a conversation the page reads as a plan, a diff and a terminal output", async () => {
    const store = new TranscriptStreamStore(
      sessionId,
      createAgentSessionTransport({
        sessionId,
        api: `${BASE}/v1/agent-sessions/${sessionId}/stream`,
        mintTicket: async () => ({ ticket: "mock-attach-ticket" }),
      }),
    );
    await store.resumeStream();
    const blocks = store.getSnapshot().blocks.toArray();

    const plan = blocks.find((block) => block.type === "plan");
    expect(plan.entries.map((entry) => entry.status)).toEqual([
      "completed",
      "completed",
      "in_progress",
    ]);
    const activity = blocks.find((block) => block.type === "activity");
    expect(activity.steps.toArray()).toEqual([
      expect.objectContaining({ kind: "thought" }),
      expect.objectContaining({ kind: "tool", name: "List the repo" }),
      expect.objectContaining({ kind: "diff", path: "healthz.go" }),
      expect.objectContaining({
        kind: "terminal",
        output: expect.stringContaining("go test ./..."),
      }),
    ]);
  });
});

// A project's observability views (w3/m505, w3/m508) run offline: the seeded
// project has Render's three default views and its Service Metrics charts
// answer one series per service, labelled RESOURCE (w3/099's touch-target
// walk was taken on these pages).
describe("local-bex.mjs project observability views", () => {
  it("lists the seeded project's default views, by type, and none for an unknown project", async () => {
    const query = `
      query SavedSearches($projectId: String!, $type: SavedSearchType) {
        savedSearches(projectId: $projectId, type: $type) { id name type filters }
      }
    `;
    const all = await graphql("SavedSearches", query, {
      projectId: "prj-local0001",
    });
    expect(all.data.savedSearches.map((v) => [v.type, v.name])).toEqual([
      ["APPLICATION_LOGS", "Application Logs"],
      ["REQUEST_LOGS", "Request Logs"],
      ["METRICS", "Service Metrics"],
    ]);
    expect(all.data.savedSearches[0].filters).toEqual({
      filters: [],
      version: 1,
    });
    const metrics = await graphql("SavedSearches", query, {
      projectId: "prj-local0001",
      type: "METRICS",
    });
    expect(metrics.data.savedSearches.map((v) => v.type)).toEqual(["METRICS"]);
    const unknown = await graphql("SavedSearches", query, {
      projectId: "prj-missing",
    });
    expect(unknown.data.savedSearches).toEqual([]);
  });

  it("charts each of the project's services as its own RESOURCE series", async () => {
    const result = await graphql(
      "ProjectMetrics",
      `
        query ProjectMetrics($query: ProjectMetricsQueryInput!) {
          projectMetrics(query: $query) {
            series {
              unit
              labels {
                field
                value
              }
              values {
                time
                value
              }
            }
            resources {
              id
              name
              type
              status
            }
          }
        }
      `,
      { query: { project: "prj-local0001", name: "CPU" } },
    );
    const { series, resources } = result.data.projectMetrics;
    expect(resources.length).toBeGreaterThan(0);
    expect(
      series.map((s) => s.labels.map(({ field, value }) => [field, value])),
    ).toEqual(resources.map((r) => [["RESOURCE", r.id]]));
    expect(series.every((s) => s.values.length > 0)).toBe(true);
  });
});

// w1/m683: a field the dashboard reads and the stub leaves out makes the cached
// list incomplete. The page then reads it again, and a loading frame that
// draws from the cache finds no environment in it.
describe("environments", () => {
  it("answers every field the dashboard's EnvironmentFields selects, for a seeded and a created one", async () => {
    const source = readFileSync(
      new URL(
        "../../src/features/environments/api/environments.graphql",
        import.meta.url,
      ),
      "utf8",
    );
    const fragment = source.match(
      /fragment EnvironmentFields on Environment \{\n([\s\S]*?)\n\}/,
    )[1];
    const fields = [...fragment.matchAll(/^ {2}(\w+)/gm)].map(([, f]) => f);
    expect(fields).toContain("ipAllowListProxiedDomains");

    const created = await graphql("CreateEnvironment", "mutation", {
      projectId: "prj-local0001",
      name: "Fields",
    });
    const { id } = created.data.createEnvironment;
    try {
      const body = await graphql("Environments", "query", {
        projectId: "prj-local0001",
      });
      expect(body.data.environments.map((e) => e.id)).toContain(id);
      for (const environment of body.data.environments) {
        expect(Object.keys(environment)).toEqual(
          expect.arrayContaining(fields),
        );
      }
    } finally {
      await graphql("DeleteEnvironment", "mutation", { id });
    }
  });
});

// w1/m686: the second workspace has created nothing, so the create forms put
// its first resource in "My project" / "Production".
describe("a workspace's first resource", () => {
  const ownerId = "tea-localsecond000000002";
  const completed = async (id) =>
    (await graphql("FirstServiceCreationCompleted", "query", { ownerId: id }))
      .data.firstServiceCreationCompleted;
  const createProject = () =>
    graphql("CreateProject", "mutation", {
      ownerId,
      name: "My project",
      environments: [{ name: "Production" }],
    });

  // w1/192: the forms ask the create as a dry run before making the project.
  it("is not made by a dry run of any create", async () => {
    const lists = async () => {
      const ids = [];
      for (const list of ["Services", "Databases", "KeyValues"]) {
        const { data } = await graphql(list, "query", { ownerId });
        ids.push(Object.values(data)[0].map((resource) => resource.id));
      }
      return ids;
    };
    const before = await lists();
    for (const [operation, plan] of [
      ["CreateService", "starter"],
      ["CreateDatabase", "basic-256mb"],
      ["CreateKeyValue", "starter"],
    ]) {
      const answer = await graphql(operation, "mutation", {
        name: "first",
        ownerId,
        plan,
        dryRun: true,
      });
      expect(answer.errors).toBeUndefined();
    }
    expect(await completed(ownerId)).toBe(false);
    expect(await lists()).toEqual(before);
  });

  it("is made in a project's environment, once, and stays made after a delete", async () => {
    expect(await completed("tea-localdefault00000001")).toBe(true);
    expect(await completed(ownerId)).toBe(false);

    const project = (await createProject()).data.createProject;
    expect((await createProject()).errors[0].extensions.code).toBe("CONFLICT");
    expect(await completed(ownerId)).toBe(false);
    const projects = await graphql("Projects", "query", { ownerId });
    expect(projects.data.projects.map((p) => p.name)).toEqual(["My project"]);
    const { environments } = (
      await graphql("Environments", "query", { projectId: project.id })
    ).data;
    expect(environments.map((e) => e.name)).toEqual(["Production"]);

    const database = (
      await graphql("CreateDatabase", "mutation", {
        name: "first",
        ownerId,
        environmentId: environments[0].id,
      })
    ).data.createDatabase;
    expect(database).toMatchObject({
      ownerId,
      environmentId: environments[0].id,
      projectId: project.id,
    });
    expect(await completed(ownerId)).toBe(true);

    await graphql("DeleteDatabase", "mutation", { id: database.id });
    await graphql("DeleteProject", "mutation", { id: project.id });
    expect(await completed(ownerId)).toBe(true);
  });
});

// w1/m683: the environment settings page saves through Render's
// updateEnvironment patch, field by field, and a name another environment of
// the project holds is refused as bex-api refuses it.
describe("updateEnvironment", () => {
  const UPDATE = `
    mutation UpdateEnvironment($id: String!, $name: String, $protectedStatus: String) {
      updateEnvironment(id: $id, name: $name, protectedStatus: $protectedStatus) {
        id
        name
        protectedStatus
        networkIsolationEnabled
      }
    }
  `;

  it("changes only the fields it is sent", async () => {
    const body = await graphql("UpdateEnvironment", UPDATE, {
      id: "env-localstaging",
      protectedStatus: "protected",
    });
    expect(body.data.updateEnvironment).toMatchObject({
      name: "Staging",
      protectedStatus: "protected",
      networkIsolationEnabled: false,
    });
  });

  it("refuses a name another environment of the project has, coded CONFLICT", async () => {
    const body = await graphql("UpdateEnvironment", UPDATE, {
      id: "env-localstaging",
      name: "Production",
    });
    expect(body.errors[0].extensions.code).toBe("CONFLICT");
    expect(body.errors[0].message).toMatch(/already exists in this project/);
  });
});

// w1/m685: Move Services, and Move to the workspace, across projects. As in
// bex-api, a resource is in one project and one environment at most.
describe("moves between projects", () => {
  async function placement() {
    const { data } = await graphql("EnvGroupScopeIndex", "query");
    const holders = [...data.projects, ...data.workspaceEnvironments];
    return (id) =>
      holders
        .filter((h) =>
          [h.serviceIds, h.databaseIds, h.keyValueIds, h.envGroupIds]
            .flat()
            .includes(id),
        )
        .map((h) => h.name);
  }

  it("takes a resource out of the project and environment it came from", async () => {
    const project = await graphql("CreateProject", "mutation", {
      name: "Tools",
      ownerId: "tea-localdefault00000001",
    });
    const environment = await graphql("CreateEnvironment", "mutation", {
      projectId: project.data.createProject.id,
      name: "Ops",
    });
    const { id } = environment.data.createEnvironment;
    expect((await placement())("email-worker")).toEqual([
      "storefront",
      "Staging",
    ]);

    await graphql("SetEnvironmentServices", "mutation", {
      id,
      serviceIds: ["email-worker"],
    });
    expect((await placement())("email-worker")).toEqual(["Tools", "Ops"]);

    await graphql("SetProjectServices", "mutation", {
      id: project.data.createProject.id,
      serviceIds: [],
    });
    expect((await placement())("email-worker")).toEqual([]);
  });

  it("moves an env group and a sandbox group in and out of an environment", async () => {
    const moveEnvGroup = (environmentId) =>
      graphql("MoveEnvGroup", "mutation", {
        id: "evg-localproduction",
        environmentId,
      });
    await moveEnvGroup("");
    expect((await placement())("evg-localproduction")).toEqual([]);
    await moveEnvGroup("env-localproduction");
    expect((await placement())("evg-localproduction")).toEqual(["Production"]);

    for (const environmentId of ["env-localstaging", null]) {
      await graphql("SetSandboxGroupEnvironment", "mutation", {
        id: "sbg-localdefault",
        environmentId,
      });
      const { data } = await graphql("SandboxGroups", "query");
      expect(data.sandboxGroups[0]).toMatchObject({ environmentId });
    }
  });
});

// w1/192: LOCAL_BEX_CREATE_PAYMENT_REQUIRED=1 refuses a paid create for
// payment, its dry run too, until the payment dialog's checkout adds a card.
describe("LOCAL_BEX_CREATE_PAYMENT_REQUIRED", () => {
  const base = "http://localhost:8138";
  let walled;
  beforeAll(async () => {
    walled = spawn(process.execPath, [scriptPath], {
      cwd: path.dirname(scriptPath),
      env: {
        ...process.env,
        PORT: "8138",
        LOCAL_BEX_CREATE_PAYMENT_REQUIRED: "1",
      },
      stdio: "ignore",
    });
    await waitForServer(base);
  });
  afterAll(() => {
    walled?.kill();
  });
  const ownerId = "tea-localsecond000000002";
  const create = (operation, plan, dryRun) =>
    graphql(
      operation,
      "mutation",
      { name: "paid", ownerId, plan, dryRun },
      base,
    );
  const ready = async () =>
    (await graphql("BillingReadiness", "query", { workspaceId: ownerId }, base))
      .data.workspaceBillingReadiness;

  it("refuses a paid create and its dry run until checkout, and never a free one", async () => {
    for (const dryRun of [true, false]) {
      for (const operation of ["CreateService", "CreateKeyValue"]) {
        const answer = await create(operation, "starter", dryRun);
        expect(answer.errors[0].extensions.code).toBe("PAYMENT_REQUIRED");
        expect(answer.errors[0].extensions.errorCode).toBe(
          "payment_info_required",
        );
      }
    }
    expect(
      (await create("CreateKeyValue", "free", true)).errors,
    ).toBeUndefined();
    expect(await ready()).toMatchObject({
      paymentMethodReady: false,
      paymentMethodOnboardingRequired: false,
    });

    await graphql(
      "CreateBillingCheckoutSession",
      "mutation",
      { workspaceId: ownerId },
      base,
    );
    expect((await ready()).paymentMethodReady).toBe(true);
    expect(
      (await create("CreateService", "starter", true)).errors,
    ).toBeUndefined();
  });
});
