// A bex-api and a sign-in issuer for the Android run (../android/run.js): one
// workspace's data, no credential and no network. The app signs in through its
// own PKCE flow, so what is refused here is what Hydra would refuse.
const { createHash, randomUUID } = require("node:crypto");
const { readFileSync } = require("node:fs");
const http = require("node:http");
const path = require("node:path");
const {
  buildSchema,
  defaultFieldResolver,
  graphql,
  GraphQLError,
} = require("graphql");

const SCHEMA = path.join(
  __dirname,
  "../../../lego/backend/internal/api/testdata/schema.graphql",
);
const CLIENT_ID = "bex-mobile";
const REDIRECT_URI = "co.bex.mobile:/oauth2redirect";
const SUBJECT = "fixture-owner";

const WORKSPACE = "tea-fixture";
const SERVICE = "srv-fixture";
const DATABASE = "dpg-fixture";
const KEY_VALUE = "red-fixture";
const DEPLOY = "dep-fixture";

const NEWEST_LOG = "newest line in history";
const LIVE_LOG = "line from the live stream";

const ago = (minutes) => new Date(Date.now() - minutes * 60_000).toISOString();

/** An hour of samples, each two minutes, the last one now. */
const samples = (unit, value) => ({
  unit,
  labels: [{ field: "resource", value: SERVICE }],
  values: Array.from({ length: 30 }, (_, index) => ({
    time: ago(2 * (29 - index)),
    value: value + index / 100,
  })),
});

const allowed = (actions) =>
  actions.map((action) => ({
    action,
    outcome: "allowed",
    reason: null,
    precondition: null,
  }));

const dataCenter = { id: "fsn1", name: "Falkenstein, Germany" };

const service = () => ({
  id: SERVICE,
  ownerId: WORKSPACE,
  name: "fixture-web",
  displayName: "fixture-web",
  type: "web_service",
  runtime: "node",
  phase: "Running",
  suspended: "not_suspended",
  projectId: null,
  replicas: 1,
  runningInstances: 1,
  runningPlan: "starter",
  revision: "rev-fixture",
  dataCenter,
  autoDeploy: true,
  updatedAt: ago(5),
});

const database = () => ({
  id: DATABASE,
  ownerId: WORKSPACE,
  name: "fixture-postgres",
  status: "available",
  suspended: "not_suspended",
  version: "18",
  plan: "basic-256mb",
  dataCenter,
  projectId: null,
  updatedAt: ago(6),
});

const keyValue = () => ({
  id: KEY_VALUE,
  ownerId: WORKSPACE,
  name: "fixture-cache",
  status: "available",
  suspended: "not_suspended",
  version: "8",
  plan: "starter",
  inMemory: false,
  dataCenter,
  projectId: null,
  updatedAt: ago(7),
});

const DATASTORE_METRICS = {
  DISK: ["bytes", 200 * 1024 * 1024],
  DISK_CAPACITY: ["bytes", 1024 * 1024 * 1024],
  DB_CONNECTIONS: ["count", 4],
  CONNECTIONS: ["count", 3],
  MEMORY: ["bytes", 12 * 1024 * 1024],
};
const SERVICE_METRICS = {
  CPU: ["cpu", 0.1],
  MEMORY: ["bytes", 90 * 1024 * 1024],
  BANDWIDTH: ["MB", 2],
};

const inviter = {
  inviterName: "Fixture teammate",
  inviterEmail: "teammate@example.com",
  alreadyMember: false,
};

const only = (id, item) => (args) => (args.id === id ? item() : null);

/** What each query answers. A field that a query asks for and the answer lacks
 * is an error, never a silent null. */
const queries = {
  workspaces: () => [
    {
      id: WORKSPACE,
      name: "Fixture workspace",
      plan: "pro",
      role: "admin",
      createdAt: ago(60 * 24 * 30),
    },
  ],
  viewerCapabilities: () => ({
    fresh: true,
    grants: [
      "can_view",
      "can_view_logs",
      "can_operate",
      "can_create",
      "can_view_billing",
      "can_view_activity",
    ].map((action) => ({ action, outcome: "allowed", reason: null })),
  }),
  viewerWorkspaceInvites: () => [],
  viewerOrganizationInvites: () => [],
  workspaceInvitePreview: () => ({
    workspaceId: "tea-invited",
    workspaceName: "Invited workspace",
    ...inviter,
  }),
  organizationInvitePreview: () => ({
    organizationId: "org-invited",
    organizationName: "Invited organization",
    ...inviter,
  }),
  projects: () => [],
  services: () => [service()],
  databases: () => [database()],
  keyValues: () => [keyValue()],
  service: only(SERVICE, service),
  database: only(DATABASE, database),
  keyValue: only(KEY_VALUE, keyValue),
  databaseInstanceTypes: () => [{ id: "basic-256mb", name: "Basic 256MB" }],
  keyValueInstanceTypes: () => [{ id: "starter", name: "Starter" }],
  usage: () => ({
    period: new Date().toISOString().slice(0, 7),
    coverage: { state: "complete", through: ago(10), degradedSources: [] },
    totals: [{ kind: "instance_seconds", total: 7200 }],
  }),
  serverActions: () => allowed(["restart", "suspend"]),
  deployActions: () => allowed(["trigger_deploy"]),
  databaseActions: () => allowed(["restart", "suspend"]),
  keyValueActions: () => allowed(["suspend"]),
  deploys: ({ cursor }) =>
    cursor
      ? []
      : [
          {
            id: DEPLOY,
            serviceId: SERVICE,
            status: "live",
            trigger: "new_commit",
            image: null,
            rollbackOf: null,
            commitId: "0123456789abcdef0123456789abcdef01234567",
            commitMessage: "Serve the fixture page",
            commitCreatedAt: ago(20),
            createdAt: ago(15),
            updatedAt: ago(12),
            startedAt: ago(15),
            finishedAt: ago(12),
            preDeployStatus: null,
            failureReason: null,
            failureReasonTemplate: null,
            buildAvailable: true,
            runtimeChanged: false,
            settingsAvailable: true,
          },
        ],
  serviceEvents: ({ cursor }) =>
    cursor
      ? []
      : [
          {
            id: "evt-fixture",
            type: "server_available",
            timestamp: ago(11),
            cursor: "evt-fixture",
            details: null,
          },
        ],
  cronJobRuns: () => [],
  metrics: ({ query }) => ({
    series: [samples(...SERVICE_METRICS[query.name])],
  }),
  datastoreMetrics: ({ query }) => [samples(...DATASTORE_METRICS[query.name])],
  databaseSizes: () => ({
    database: { sizePretty: "42 MB" },
    tables: [{ schema: "public", name: "orders", sizePretty: "12 MB" }],
  }),
  databaseTableScans: () => [
    {
      schema: "public",
      name: "orders",
      seqScans: 3,
      indexScans: 900,
      deadRows: 0,
    },
  ],
  agentSessions: () => [agentSession()],
  agentSession: only("ags-fixture", agentSession),
  agentSessionCapabilities: () => ({
    enabled: true,
    ready: true,
    modelKeyReady: true,
    github: { connected: true, accountLogin: "fixture", installUrl: null },
    agents: [{ id: "claude", label: "Claude Code", model: null, models: [] }],
    defaultTemplate: "small",
    templates: [{ name: "small", cpu: 1, memoryGb: 2 }],
  }),
  repos: () => [
    { fullName: "fixture/web", defaultBranch: "main", private: false },
  ],
  pushNotificationsAvailable: () => false,
  notificationDeviceSubscriptions: () => [],
  notificationInbox: () => [
    {
      id: "ntf-fixture",
      event: "DEPLOY_FAILED",
      title: "Deploy failed for fixture-web",
      body: "The build exited with status 1.",
      deepLink: `/services/${SERVICE}`,
      occurredAt: ago(30),
      readAt: null,
    },
  ],
  unreadPushNotificationCount: () => 1,
};

const mutations = {
  restartServer: ({ serviceId }) => ({
    id: DEPLOY,
    serviceId,
    status: "created",
    createdAt: ago(0),
  }),
  markPushNotificationRead: () => true,
};
const roots = { Query: queries, Mutation: mutations };

/** What bex-api sends with an alert to a phone that is in this session. */
const alertData = (sessionId, event, route) => ({
  schema: "bex.notification.v1",
  notificationId: `ntf-${randomUUID()}`,
  event,
  route,
  subject: SUBJECT,
  workspaceId: WORKSPACE,
  sessionId,
});

function agentSession() {
  return {
    id: "ags-fixture",
    ownerId: WORKSPACE,
    title: "Fix the fixture page",
    repo: "fixture/web",
    branch: "main",
    phase: "completed",
    status: "completed",
    headSha: null,
    prUrl: null,
    prNumber: null,
    prState: null,
    failureReason: null,
    failureReasonCode: null,
    deliveryNote: null,
    turns: 2,
    deliveryMode: null,
    createdAt: ago(90),
    updatedAt: ago(45),
    canceledAt: null,
  };
}

function resolveField(source, args, context, info) {
  const root = roots[info.parentType.name];
  if (root) {
    const answer = Object.hasOwn(root, info.fieldName)
      ? root[info.fieldName]
      : null;
    if (answer) return answer(args);
  } else if (Object.hasOwn(source, info.fieldName)) {
    return defaultFieldResolver(source, args, context, info);
  }
  throw new GraphQLError(
    `the fixture has no ${info.parentType.name}.${info.fieldName}`,
  );
}

function createApi(sdl = readFileSync(SCHEMA, "utf8")) {
  const schema = buildSchema(sdl);
  return {
    /** Runs one operation as bex-api would: validated, and coerced by type. */
    execute: ({ query, variables, operationName }) =>
      graphql({
        schema,
        source: query,
        variableValues: variables,
        operationName,
        fieldResolver: resolveField,
      }),
  };
}

/**
 * The newest line first, as bex-api answers a backward page. The lines wrap,
 * each to its own height: a list that guesses where its end is stops short.
 */
function logHistory() {
  const lines = Array.from({ length: 100 }, (_, index) => ({
    id: `log-${index}`,
    message:
      index === 0
        ? NEWEST_LOG
        : `request ${100 - index} served ${"a long value that wraps ".repeat(4 + (index % 9))}`,
    timestamp: new Date(Date.now() - (index + 1) * 1_000).toISOString(),
    labels: [
      { name: "resource", value: SERVICE },
      { name: "type", value: "app" },
    ],
  }));
  return {
    hasMore: false,
    nextStartTime: lines.at(-1).timestamp,
    nextEndTime: lines.at(-1).timestamp,
    logs: lines,
  };
}

const base64url = (value) => Buffer.from(value).toString("base64url");

function createIssuer(origin) {
  const codes = new Map();
  const tokens = new Set();
  const refreshTokens = new Set();

  function grant(nonce) {
    const accessToken = `access-${randomUUID()}`;
    const refreshToken = `refresh-${randomUUID()}`;
    tokens.add(accessToken);
    refreshTokens.add(refreshToken);
    const now = Math.floor(Date.now() / 1000);
    const claims = { iss: origin, aud: [CLIENT_ID], sub: SUBJECT, nonce };
    return {
      access_token: accessToken,
      refresh_token: refreshToken,
      token_type: "bearer",
      expires_in: 3600,
      scope: "openid offline_access bex.read bex.write",
      // The app reads the claims and does not check the signature: the token
      // comes to it straight from the issuer.
      id_token: [
        base64url(JSON.stringify({ alg: "none" })),
        base64url(JSON.stringify({ ...claims, iat: now, exp: now + 3600 })),
        "fixture",
      ].join("."),
    };
  }

  return {
    signedIn: (request) =>
      tokens.has((request.headers.authorization ?? "").replace("Bearer ", "")),
    discovery: {
      issuer: origin,
      authorization_endpoint: `${origin}/oauth2/auth`,
      token_endpoint: `${origin}/oauth2/token`,
      userinfo_endpoint: `${origin}/userinfo`,
      revocation_endpoint: `${origin}/oauth2/revoke`,
      code_challenge_methods_supported: ["S256"],
    },
    /** What is wrong with an authorization request, or null. */
    refuses(params) {
      const wanted = {
        client_id: CLIENT_ID,
        redirect_uri: REDIRECT_URI,
        response_type: "code",
        code_challenge_method: "S256",
        audience: `${origin}/mcp`,
      };
      for (const [name, value] of Object.entries(wanted))
        if (params.get(name) !== value)
          return `${name} is ${params.get(name)}, not ${value}`;
      for (const name of ["state", "nonce", "code_challenge"])
        if (!params.get(name)) return `${name} is missing`;
      return null;
    },
    approve(params) {
      const code = randomUUID();
      codes.set(code, {
        challenge: params.get("code_challenge"),
        nonce: params.get("nonce"),
      });
      const answer = new URLSearchParams({ code, state: params.get("state") });
      return `${REDIRECT_URI}?${answer}`;
    },
    /** Answers tokens, or null for a grant that Hydra would refuse. */
    redeem(params) {
      if (params.get("client_id") !== CLIENT_ID) return null;
      if (params.get("grant_type") === "refresh_token")
        return refreshTokens.delete(params.get("refresh_token"))
          ? grant()
          : null;
      const asked = codes.get(params.get("code"));
      codes.delete(params.get("code"));
      const challenge = createHash("sha256")
        .update(params.get("code_verifier") ?? "")
        .digest("base64url");
      return asked?.challenge === challenge &&
        params.get("redirect_uri") === REDIRECT_URI
        ? grant(asked.nonce)
        : null;
    },
  };
}

async function readBody(request) {
  let body = "";
  for await (const chunk of request) body += chunk;
  return body;
}

/** `onProblem` hears of every request the fixture could not answer. */
function createServer({ origin, onProblem = () => undefined }) {
  const api = createApi();
  const issuer = createIssuer(origin);
  /** How often each operation was asked, and how often it is still to break. */
  const asked = {};
  const breaking = {};

  async function answer(request, response) {
    const url = new URL(request.url, origin);
    const route = `${request.method} ${url.pathname}`;
    const json = (status, body) => {
      response.writeHead(status, { "content-type": "application/json" });
      response.end(JSON.stringify(body));
    };

    switch (route) {
      case "GET /.well-known/openid-configuration":
        return json(200, issuer.discovery);
      case "GET /oauth2/auth": {
        const problem = issuer.refuses(url.searchParams);
        if (problem) {
          onProblem(`authorize: ${problem}`);
          return json(400, { error: "invalid_request", problem });
        }
        // A page with a button, as Kratos and the consent page have: Chrome
        // opens another app only after a tap.
        response.writeHead(200, { "content-type": "text/html" });
        return response.end(
          `<!doctype html><meta name="viewport" content="width=device-width">` +
            `<title>Fixture sign-in</title><form method="post">` +
            `<button style="font-size:32px">Allow fixture sign-in</button></form>`,
        );
      }
      case "POST /oauth2/auth":
        response.writeHead(302, { location: issuer.approve(url.searchParams) });
        return response.end();
      case "POST /oauth2/token": {
        const granted = issuer.redeem(
          new URLSearchParams(await readBody(request)),
        );
        if (!granted) onProblem("token: the grant was refused");
        return granted
          ? json(200, granted)
          : json(400, { error: "invalid_grant" });
      }
      case "GET /favicon.ico":
        return json(404, {});
    }

    if (!issuer.signedIn(request)) {
      onProblem(`${route} without a token of this issuer`);
      return json(401, { message: "Unauthorized" });
    }
    switch (route) {
      case "GET /userinfo":
        return json(200, { sub: SUBJECT });
      case "GET /v1/users":
        return json(200, { name: "Fixture Owner", email: "owner@example.com" });
      case "POST /graphql": {
        const operation = JSON.parse(await readBody(request));
        const result = await api.execute(operation);
        for (const { message } of result.errors ?? [])
          onProblem(`${operation.operationName}: ${message}`);
        const { operationName } = operation;
        asked[operationName] = (asked[operationName] ?? 0) + 1;
        const broken = breaking[operationName];
        if (!broken?.times) return json(200, result);
        broken.times -= 1;
        if (broken.unanswered) return request.socket.destroy();
        const body = Buffer.from(JSON.stringify(result));
        response.writeHead(200, {
          "content-type": "application/json",
          "content-length": body.length,
        });
        return response.write(body.subarray(0, body.length / 2), () =>
          response.destroy(),
        );
      }
      case "POST /v1/oauth/revoke":
        response.writeHead(204);
        return response.end();
      case "GET /v1/logs":
        return json(200, logHistory());
      case "GET /v1/logs/subscribe": {
        response.writeHead(200, { "content-type": "text/event-stream" });
        response.write(": open\n\n");
        const timer = setTimeout(() => {
          const line = {
            ...logHistory().logs[0],
            id: "log-live",
            message: LIVE_LOG,
            timestamp: new Date().toISOString(),
          };
          response.write(`data: ${JSON.stringify(line)}\n\n`);
        }, 15_000);
        response.on("close", () => clearTimeout(timer));
        return undefined;
      }
    }
    onProblem(`${route} is not in the fixture`);
    return json(404, { message: "not found" });
  }

  const server = http.createServer((request, response) => {
    answer(request, response).catch((error) => {
      onProblem(`${request.method} ${request.url}: ${error.stack}`);
      if (!response.headersSent) response.writeHead(500);
      response.end();
    });
  });
  // Longer than the app is quiet, as production keeps one: a phone sends a request
  // again by itself only when a connection breaks that it had used before.
  server.keepAliveTimeout = 60_000;
  return Object.assign(server, {
    asked: (operationName) => asked[operationName] ?? 0,
    /**
     * Carries the operation out, and ends the connection in the middle of the
     * answer, or before any of it.
     */
    breakOff: (operationName, times, { unanswered = false } = {}) =>
      (breaking[operationName] = { times, unanswered }),
  });
}

/** createServer's, listening on this machine alone (port 0: any free one). */
async function startServer(port, options) {
  const server = createServer(options);
  await new Promise((resolve) => server.listen(port, "127.0.0.1", resolve));
  return server;
}

module.exports = {
  alertData,
  createApi,
  startServer,
  LIVE_LOG,
  NEWEST_LOG,
  SCHEMA,
};
