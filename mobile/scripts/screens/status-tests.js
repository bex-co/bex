// The Status tab: its lists and the usage card.
const {
  world,
  LISTS,
  accessData,
  answerAll,
  appState,
  connection,
  datastoreAnswers,
  deployRow,
  eventRow,
  fixture,
  h,
  healthyAnswers,
  listShown,
  lost,
  mockPollClock,
  openApp,
  openList,
  press,
  serviceRow,
  stops,
  translate,
  treeText,
  unread,
  untilOnlyRead,
  untilRead,
  usageAnswer,
  workspaceData,
} = require("./harness");
const { test } = require("../harness");
const assert = require("node:assert/strict");
const React = require("react");
const {
  SessionsListScreen,
} = require("../../src/features/agent-sessions/sessions-list-screen");
const {
  ResourceStatusScreen,
} = require("../../src/features/resources/resource-status-screen");

test("the usage card reads every five minutes, retries a failure each minute, and keeps its totals", async (t) => {
  const app = await openApp(t);
  const { f } = app;
  const usageReads = () =>
    app.asked().filter((name) => name === "MobileUsageGlance").length;
  const text = () => treeText(f.root);
  const compute = translate("usageGlance.meters.instance_seconds");
  const egress = translate("usageGlance.meters.egress_bytes");
  try {
    assert.equal(usageReads(), 1);
    assert.ok(text().includes(compute), text());
    await app.run(290);
    assert.equal(usageReads(), 0);
    app.answers.MobileUsageGlance = () => new Error("offline");
    await app.run(15);
    assert.equal(usageReads(), 1);
    assert.ok(text().includes(compute), "the old totals stay");
    assert.ok(text().includes(translate("usageGlance.refreshUnavailable")));
    await app.run(60);
    assert.equal(usageReads(), 1);
    assert.ok(text().includes(compute), "also after a second failure");

    // The month changed: period and totals come from one answer.
    app.answers.MobileUsageGlance = () =>
      usageAnswer("egress_bytes", "2027-01");
    await app.run(60);
    assert.equal(usageReads(), 1);
    assert.ok(text().includes("2027-01") && text().includes(egress), text());
    assert.ok(!text().includes("2026-12") && !text().includes(compute));
    assert.ok(!text().includes(translate("usageGlance.refreshUnavailable")));
    await app.run(240);
    assert.equal(usageReads(), 0);

    // A pull, a return to the app and a network that is back read at once.
    const [scroll] = f.root.container.queryAll(
      (node) => node.props.refreshControl,
    );
    await React.act(async () => {
      scroll.props.refreshControl.props.onRefresh();
    });
    assert.equal(app.pulling(), true);
    await app.answer();
    assert.equal(app.pulling(), false);
    assert.equal(usageReads(), 1);
    await appState("background");
    await appState("active");
    await app.answer();
    assert.equal(usageReads(), 1);
    await connection("offline");
    await connection("online");
    await app.answer();
    assert.equal(usageReads(), 1);

    // Back from a screen after a minute, the resources are due and usage is not.
    await app.push("logs");
    await app.run(60);
    await app.back();
    await app.answer();
    assert.deepEqual(app.asked(), [
      "MobileReceivedInvites",
      "MobileResourceStatus",
    ]);
  } finally {
    await app.close();
  }
});
for (const chosen of ["Second", "Third"])
  test(`with two invites accepted on the card, the way to the workspace ${chosen} stays`, async (t) => {
    const open = { "tea-b": "Second", "tea-c": "Third", "org-a": "Acme" };
    const names = { ...open };
    const ids = ["tea-a"];
    const lists = () => {
      const data = accessData("allowed", ids);
      for (const row of data.workspaces) row.name = names[row.id] ?? row.id;
      return data;
    };
    const invite = (id, field) => ({
      __typename: "ReceivedInvite",
      id: `inv-${id}`,
      [`${field}Id`]: id,
      [`${field}Name`]: open[id],
      inviterName: null,
      inviterEmail: null,
    });
    const accepts =
      (field, answer) =>
      ({ inviteId }) => {
        const id = inviteId.replace("inv-", "");
        const joined = invite(id, field);
        delete open[id];
        if (field === "workspace") ids.push(id);
        return { [answer]: { ...joined, role: "Member" } };
      };
    const app = await openApp(t, {
      changes: {
        MobileWorkspaces: lists,
        MobileWorkspaceAccess: lists,
        MobileReceivedInvites: () => ({
          viewerWorkspaceInvites: Object.keys(open)
            .filter((id) => id.startsWith("tea-"))
            .map((id) => invite(id, "workspace")),
          viewerOrganizationInvites: Object.keys(open)
            .filter((id) => id.startsWith("org-"))
            .map((id) => invite(id, "organization")),
        }),
        MobileAcceptWorkspaceInvite: accepts(
          "workspace",
          "acceptWorkspaceInvite",
        ),
        MobileAcceptOrganizationInvite: accepts(
          "organization",
          "acceptOrganizationInvite",
        ),
      },
    });
    const ways = () =>
      stops(app.f.root.container).filter((said) =>
        said.startsWith(translate("invite.received.open")),
      );
    const wayTo = (name) => `${translate("invite.received.open")}: ${name}`;
    try {
      for (const name of ["Second", "Acme", "Third"]) {
        await press(app.f, `${translate("invite.accept")}: ${name}`);
        await app.answer();
        const joined = translate("invite.acceptedBody", { name });
        assert.ok(treeText(app.f.root).includes(joined), joined);
      }
      // An organization has no page in the app.
      assert.deepEqual(ways(), [wayTo("Second"), wayTo("Third")]);
      await press(app.f, wayTo(chosen));
      await app.answer();
      assert.equal(app.f.observed.workspace.selected.name, chosen);
    } finally {
      await app.close();
    }
  });
test("the usage card says that it could not refresh until it does", async (t) => {
  const app = await openApp(t, { changes: { MobileUsageGlance: lost } });
  const shown = () => {
    const text = treeText(app.f.root);
    return {
      total: text.includes(translate("usageGlance.meters.instance_seconds")),
      never: text.includes(translate("usageGlance.states.unavailable")),
      old: text.includes(translate("usageGlance.refreshUnavailable")),
    };
  };
  try {
    const never = { total: false, never: true, old: false };
    assert.deepEqual(shown(), never);
    await untilOnlyRead(t, app, "MobileUsageGlance");
    assert.deepEqual(shown(), never, "reading");
    app.answers.MobileUsageGlance = () => usageAnswer();
    await app.answer();
    assert.deepEqual(shown(), { total: true, never: false, old: false });

    app.answers.MobileUsageGlance = lost;
    await untilOnlyRead(t, app, "MobileUsageGlance");
    await app.answer();
    const old = { total: true, never: false, old: true };
    assert.deepEqual(shown(), old);
    await untilOnlyRead(t, app, "MobileUsageGlance");
    assert.deepEqual(shown(), old, "reading");
  } finally {
    await app.close();
  }
});
test("a screen reader hears each count of Status with its word, and stops at no icon there or on a service", async (t) => {
  t.after(() => (world.fontScale = 1));
  for (const scale of [1, 3.571]) {
    world.fontScale = scale;
    const app = await openApp(t, {
      changes: {
        MobileServiceSupervision: () => serviceRow(),
        MobileDeployHistory: () => ({ deploys: [deployRow(20)] }),
        MobileServiceEvents: () => ({ serviceEvents: [eventRow(10)] }),
      },
    });
    const heard = () => stops(app.f.root.container);
    try {
      const status = heard();
      const first = status.indexOf("1 Healthy");
      assert.deepEqual(status.slice(first, first + 3), [
        "1 Healthy",
        "0 Review",
        "0 Unknown",
      ]);
      assert.ok(status.includes("web, Web service, status Running"));
      assert.ok(!status.includes("an icon"), status.join("\n"));
      await app.push("service");
      await app.run(1);
      const service = heard().slice(status.length);
      assert.ok(service.includes(translate("activity.deploy")));
      assert.ok(!service.includes("an icon"), service.join("\n"));
    } finally {
      await app.close();
    }
  }
});
const nothing = { first: false, second: false, notice: false, failed: false };
test("a list keeps what it showed, with its notice, until it is read again", async (t) => {
  for (const list of LISTS) {
    const app = await openList(t, list);
    const { f, answers, shown } = app;
    const kept = { ...nothing, first: true, notice: true };
    try {
      assert.deepEqual(shown(), { ...nothing, first: true }, list.read);
      for (const [failure, answer] of [
        ["lost", lost],
        ["unread", () => unread(list, "INTERNAL")],
        ["lost again", lost],
      ]) {
        const label = `${list.read}: ${failure}`;
        answers[list.read] = answer;
        await app.run(31);
        assert.deepEqual(shown(), kept, label);
        await untilRead(t, f, list.read);
        assert.deepEqual(shown(), kept, `${label}, reading`);
      }
      answers[list.read] = () => list.answer(list.second);
      await app.answer();
      assert.deepEqual(shown(), { ...nothing, second: true }, list.read);
    } finally {
      await app.close();
    }
  }
});
test("the counts of a kept Status list are kept with it, and only an answer makes it new", async (t) => {
  const app = await openList(t, LISTS[0]);
  const { f, answers } = app;
  const updated = () =>
    treeText(f.root).includes(translate("freshness.current"));
  try {
    assert.equal(updated(), true);
    answers.MobileResourceStatus = lost;
    await app.run(31);
    assert.match(treeText(f.root), / 1 Healthy 0 Review 0 Unknown /);
    assert.equal(updated(), false);
    await untilRead(t, f, "MobileResourceStatus");
    assert.equal(updated(), false);
  } finally {
    await app.close();
  }
});
test("a list keeps nothing that the server refuses", async (t) => {
  for (const list of LISTS) {
    const app = await openList(t, list);
    const { answers, shown } = app;
    try {
      answers[list.read] = lost;
      await app.run(31);
      assert.equal(shown().first, true, list.read);
      for (const answer of [() => unread(list, "FORBIDDEN"), lost]) {
        answers[list.read] = answer;
        await app.run(31);
        assert.equal(shown().first, false, list.read);
      }
    } finally {
      await app.close();
    }
  }
});
test("a list that stays on screen shows nothing of another workspace or service", async (t) => {
  const {
    MetricSnapshots,
  } = require("../../src/features/metrics/metric-snapshots");
  const { CronRunsCard } = require("../../src/features/cron/cron-runs-card");
  const {
    KeyValueInsightsCard,
  } = require("../../src/features/keyvalue/keyvalue-insights-card");
  const {
    PostgresInsightsCard,
  } = require("../../src/features/postgres/postgres-insights-card");
  const running = { status: "available", suspended: "not_suspended" };
  const database = (id) =>
    h(PostgresInsightsCard, { databaseId: id, ...running });
  const cards = {
    MobileKeyValueInsights: (id) =>
      h(KeyValueInsightsCard, { resourceId: id, ...running }),
    MobilePostgresCapacity: database,
    MobilePostgresSizes: database,
    MobilePostgresTableScans: database,
    MobileMetricSnapshot: (id) => h(MetricSnapshots, { resourceId: id }),
    MobileCronRuns: (id) =>
      h(CronRunsCard, {
        serviceId: id,
        serviceLabel: id,
        suspended: false,
        serviceEvidenceCurrent: true,
        onOpenLogs: () => undefined,
      }),
    MobileAgentSessions: () => h(SessionsListScreen),
    // Without the AccessBoundary that would unmount it.
    MobileResourceStatus: () => h(ResourceStatusScreen),
  };
  for (const list of LISTS) {
    const card = cards[list.read];
    mockPollClock(t);
    const answers = {
      ...healthyAnswers(),
      ...datastoreAnswers(),
      MobileWorkspaces: () => workspaceData(["tea-a", "tea-b"]),
      [list.read]: () => list.answer(list.first),
    };
    const f = await fixture();
    const run = async (seconds) => {
      for (let i = 0; i < seconds * 2; i += 1) {
        await answerAll(f.requests, answers);
        await React.act(async () => t.mock.timers.tick(500));
      }
    };
    const shown = () => listShown(f, list);
    try {
      await run(1);
      await f.update(() => card("srv-a"));
      await run(1);
      answers[list.read] = lost;
      await run(31);
      const kept = { ...nothing, first: true, notice: true };
      assert.deepEqual(shown(), kept, list.read);

      await f.update(() => card("srv-b"));
      if (card.length === 0)
        await React.act(async () =>
          f.observed.workspace.switchWorkspace("tea-b"),
        );
      assert.equal(shown().first, false, `${list.read}: reading`);
      await run(31);
      const failed = { ...nothing, failed: true };
      const spinners = () =>
        f.root.container.queryAll((node) => node.type === "ActivityIndicator")
          .length;
      assert.deepEqual(shown(), failed, list.read);
      assert.equal(spinners(), 0, list.read);
      // Only the header of a tab says that it is read again.
      await untilRead(t, f, list.read);
      assert.deepEqual(shown(), failed, `${list.read}: read again`);
      assert.equal(spinners(), card.length === 0 ? 1 : 0, list.read);
    } finally {
      await f.close();
      t.mock.timers.reset();
    }
  }
});
