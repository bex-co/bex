// Screens nobody can see ask for nothing, and catch up once they are in view again.
const {
  appState,
  connection,
  datastoreAnswers,
  disabled,
  label,
  modals,
  openApp,
  press,
  serviceRow,
  translate,
  treeText,
} = require("./harness");
const { test } = require("../harness");
const assert = require("node:assert/strict");

const SERVICE_READS = [
  "MobileCronRuns",
  "MobileDeployActions",
  "MobileDeployHistory",
  "MobileMetricSnapshot",
  "MobileServerActions",
  "MobileServerActions",
  "MobileServiceEvents",
  "MobileServiceSupervision",
];
test("with logs open, covered screens and other tabs ask for nothing, also when the app is reopened", async (t) => {
  const app = await openApp(t);
  try {
    for (const name of ["activity", "sessions", "index"]) {
      await app.tab(name);
      await app.run(1);
    }
    await app.push("service");
    await app.run(1);
    assert.deepEqual(
      [...new Set(app.asked())].filter((name) => SERVICE_READS.includes(name)),
      [...new Set(SERVICE_READS)],
      "every screen did load",
    );
    await app.push("logs");
    await app.run(120);
    assert.deepEqual(app.asked(), []);

    await appState("background");
    await app.run(3);
    await appState("active");
    await app.run(10);
    assert.deepEqual(app.asked(), ["MobileWorkspaceAccess"]);
    await connection("offline");
    await connection("online");
    await app.run(10);
    assert.deepEqual(app.asked(), ["MobileWorkspaceAccess"]);

    // The return the covered screens missed is caught up on, once each.
    await app.back();
    await app.answer();
    assert.deepEqual(app.asked(), SERVICE_READS);
    await app.back();
    await app.answer();
    assert.deepEqual(app.asked(), [
      "MobileReceivedInvites",
      "MobileResourceStatus",
      "MobileUsageGlance",
    ]);
  } finally {
    await app.close();
  }
});
test("a screen in view again keeps its content, reads once when it is older than one interval, and runs nothing before the answer", async (t) => {
  const app = await openApp(t);
  const { f } = app;
  const runNow = translate("cron.runNow");
  try {
    await app.push("service");
    await app.run(1);
    await app.push("logs");
    app.asked();
    await app.run(20);
    await app.back();
    await app.answer();
    assert.deepEqual(app.asked(), [], "read less than one interval ago");
    // The decisions kept from before run out before a full poll interval.
    for (let second = 0; second < 40; second += 1) {
      assert.equal(disabled(f, label("restartService")), false, `${second} s`);
      await app.run(1);
    }
    app.asked();

    await app.push("logs");
    await app.run(40);
    app.answers.MobileServiceSupervision = () =>
      serviceRow({ type: "cron_job", displayName: "Renamed" });
    const spinners = app.spinners();
    await app.back();
    assert.ok(treeText(f.root).includes("Web"));
    assert.equal(app.pulling(), false);
    assert.equal(app.spinners(), spinners);
    for (const name of [label("restartService"), runNow]) {
      assert.equal(disabled(f, name), true, name);
      await press(f, name);
    }
    assert.equal(modals(f), 0);
    await app.answer();
    assert.deepEqual(app.asked(), SERVICE_READS);
    assert.ok(treeText(f.root).includes("Renamed"));
    assert.equal(disabled(f, label("restartService")), false);

    // In view it polls as before.
    await app.run(31);
    assert.deepEqual([...new Set(app.asked())], [...new Set(SERVICE_READS)]);

    // Status: its age is real, an invite sent meanwhile appears.
    const age = () => treeText(f.root).includes(translate("freshness.stale"));
    app.answers.MobileReceivedInvites = () => ({
      viewerWorkspaceInvites: [
        {
          __typename: "ViewerWorkspaceInvite",
          id: "inv-a",
          workspaceId: "tea-b",
          workspaceName: "Second",
          inviterName: "Ann",
          inviterEmail: "ann@example.com",
        },
      ],
      viewerOrganizationInvites: [],
    });
    const before = app.spinners();
    await app.back();
    assert.equal(age(), true);
    assert.equal(app.pulling(), false);
    assert.equal(app.spinners(), before);
    await app.answer();
    assert.equal(age(), false);
    assert.ok(treeText(f.root).includes(translate("invite.received.title")));
  } finally {
    await app.close();
  }
});
test("a database and a Key Value store stop under another screen and catch up on return", async (t) => {
  const app = await openApp(t);
  Object.assign(app.answers, datastoreAnswers());
  try {
    for (const name of ["database", "keyValue"]) {
      await app.push(name);
      await app.run(1);
    }
    const spinners = app.spinners();
    await app.push("logs");
    app.asked();
    await app.run(120);
    assert.deepEqual(app.asked(), []);
    await app.back();
    assert.equal(app.pulling(), false);
    assert.equal(app.spinners(), spinners);
    assert.equal(disabled(app.f, label("suspendKeyValue")), true);
    await app.answer();
    assert.deepEqual(app.asked(), [
      "MobileKeyValueActions",
      "MobileKeyValueInsights",
      "MobileKeyValueLifecycle",
    ]);
    assert.equal(disabled(app.f, label("suspendKeyValue")), false);
    await app.back();
    await app.answer();
    assert.deepEqual(app.asked(), [
      "MobileDatabaseActions",
      "MobilePostgresCapacity",
      "MobilePostgresLifecycle",
      "MobilePostgresSizes",
      "MobilePostgresTableScans",
    ]);
  } finally {
    await app.close();
  }
});
test("a finished session is not read again on return, a running one is", async (t) => {
  const app = await openApp(t);
  const session = (phase) => () => ({
    agentSession: {
      __typename: "AgentSession",
      id: "ags-a",
      ownerId: "tea-a",
      phase,
      status: phase,
      title: null,
      repo: "acme/web",
      branch: "main",
      turns: 1,
      createdAt: "2026-12-21T00:00:00Z",
      updatedAt: "2026-12-21T00:00:00Z",
      canceledAt: null,
      failureReason: null,
      deliveryMode: null,
      deliveryNote: null,
      headSha: null,
      prNumber: null,
      prState: null,
      prUrl: null,
    },
  });
  try {
    app.answers.MobileAgentSession = session("running");
    await app.push("session");
    await app.run(1);
    await app.push("logs");
    app.asked();
    await app.run(60);
    app.answers.MobileAgentSession = session("completed");
    await app.back();
    await app.answer();
    assert.deepEqual(app.asked(), ["MobileAgentSession"]);
    await app.push("logs");
    await app.run(60);
    await appState("background");
    await appState("active");
    await app.run(1);
    app.asked();
    await app.back();
    await app.run(40);
    assert.deepEqual(app.asked(), []);
  } finally {
    await app.close();
  }
});
test("polls go on under the session composer, which is not a screen", async (t) => {
  const app = await openApp(t);
  try {
    app.answers.MobileAgentSessionCapabilities = () => ({
      agentSessionCapabilities: null,
    });
    app.answers.MobileAgentRepos = () => ({ repos: [] });
    await app.tab("sessions");
    await app.run(1);
    await press(app.f, translate("agentSessions.composer.new"));
    assert.equal(modals(app.f), 1);
    app.asked();
    await app.run(31);
    assert.ok(app.asked().includes("MobileAgentSessions"));
  } finally {
    await app.close();
  }
});
