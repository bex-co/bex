// The activity timeline of a service.
const {
  world,
  button,
  countdown,
  cronRun,
  deployRow,
  disabled,
  eventRow,
  everyGrant,
  fixture,
  grantsWith,
  lines,
  lost,
  minuteOf,
  openApp,
  openService,
  pageText,
  press,
  refusal,
  refuse,
  replyNotification,
  translate,
  translations,
  treeText,
  workspaceData,
} = require("./harness");
const { test } = require("../harness");
const assert = require("node:assert/strict");
const React = require("react");
const { print } = require("graphql");
const {
  useServiceActivity,
} = require("../../src/features/services/use-service-activity");
const { formatTimestamp } = require("../../src/common/format-util");

/** A server with these events and deploys, newest first. */
function activityServer(f) {
  const lists = { MobileServiceEvents: [], MobileDeployHistory: [] };
  return {
    lists,
    answer: async () => {
      for (;;) {
        const request = f.requests.find(
          (r) => lists[r.operation.operationName] !== undefined,
        );
        if (!request) return;
        const name = request.operation.operationName;
        const { cursor } = request.operation.variables;
        const start = cursor
          ? lists[name].findIndex(
              (row) => row.cursor === cursor || row.id === cursor,
            ) + 1
          : 0;
        // Without a start time the server answers the last hour only, and these
        // events are older.
        const asked =
          name !== "MobileServiceEvents" ||
          print(request.operation.query).includes("startTime:");
        const page = (asked ? lists[name] : []).slice(
          start,
          start + request.operation.variables.limit,
        );
        f.requests.splice(f.requests.indexOf(request), 1);
        await React.act(async () => {
          request.observer.next({
            data:
              name === "MobileServiceEvents"
                ? { serviceEvents: page }
                : { deploys: page },
          });
          request.observer.complete();
        });
      }
    },
  };
}
async function openActivity(events, deploys) {
  const f = await fixture();
  await f.reply("MobileWorkspaces", workspaceData());
  await f.reply("MobileViewerCapabilities", everyGrant());
  const server = activityServer(f);
  server.lists.MobileServiceEvents = events.map((m) => eventRow(m));
  server.lists.MobileDeployHistory = deploys.map(deployRow);
  const seen = {};
  function Activity() {
    seen.activity = useServiceActivity({
      serviceId: "srv-a",
      access: { open: true, active: true },
      pollInterval: 0,
    });
    return null;
  }
  await f.update(() => React.createElement(Activity));
  await server.answer();
  return {
    f,
    server,
    keys: () => seen.activity.timeline.map((item) => item.key),
    hasMore: () => seen.activity.hasMore,
    act: async (name, answer = server.answer) => {
      let done;
      await React.act(async () => {
        done = seen.activity[name]().catch(() => undefined);
      });
      await answer();
      await React.act(async () => done);
    },
  };
}
const eventKeys = (from, to) =>
  countdown(from, to).map((minute) => `event:evt-${minute}`);
test("events that arrive after earlier activity was loaded leave no hole", async () => {
  const a = await openActivity(countdown(50, 11), []);
  try {
    assert.deepEqual(a.keys(), eventKeys(50, 31));
    await a.act("loadMore");
    assert.deepEqual(a.keys(), eventKeys(50, 11));
    for (const newest of [52, 58]) {
      a.server.lists.MobileServiceEvents = countdown(newest, 11).map((m) =>
        eventRow(m),
      );
      await a.act("refetch");
      assert.deepEqual(a.keys(), eventKeys(newest, 11));
    }
    // More than a page since the last read: the pages in between are read too.
    a.server.lists.MobileServiceEvents = countdown(103, 11).map((m) =>
      eventRow(m),
    );
    await a.act("refetch");
    assert.deepEqual(a.keys(), eventKeys(103, 11));
  } finally {
    await a.f.close();
  }
});
test("the timeline ends where one of its lists has not been loaded yet", async () => {
  // Deploys reach back to minute 1, the first page of events to minute 31.
  const a = await openActivity(countdown(50, 11), [45, 20, 1]);
  try {
    // Rows of one minute: the deploy sorts first.
    const shown = [...eventKeys(50, 46), "deploy:dep-45", ...eventKeys(45, 31)];
    assert.deepEqual(a.keys(), shown);
    assert.equal(a.hasMore(), true);
    await a.act("loadMore");
    await a.act("loadMore");
    assert.equal(a.hasMore(), false);
    assert.equal(a.keys().length, 43);
    assert.equal(a.keys().at(-1), "deploy:dep-1");
  } finally {
    await a.f.close();
  }
});
test("nothing earlier means no button to load it, and a failed page keeps it", async () => {
  const short = await openActivity(countdown(12, 1), [5]);
  try {
    assert.equal(short.hasMore(), false);
  } finally {
    await short.f.close();
  }
  const a = await openActivity(countdown(50, 11), []);
  try {
    await a.act("loadMore", async () =>
      refuse(a.f, "MobileServiceEvents", new Error("connection lost")),
    );
    assert.deepEqual(a.keys(), eventKeys(50, 31));
    assert.equal(a.hasMore(), true);
    await a.act("loadMore");
    assert.deepEqual(a.keys(), eventKeys(50, 11));
    assert.equal(a.hasMore(), false);
  } finally {
    await a.f.close();
  }
});
test("Activity names only what the person's role can open", async (t) => {
  for (const [role, denied, title, body] of [
    [
      "Admin",
      [],
      "Explore service activity",
      "Choose a service to inspect deploys, events, metrics, and read-only live logs.",
    ],
    [
      "Viewer",
      ["can_view_logs", "can_operate", "can_create", "can_view_billing"],
      "Explore service activity",
      "Choose a service to inspect deploys, events, and metrics.",
    ],
    [
      "Billing",
      ["can_view_logs", "can_operate", "can_create", "can_view_activity"],
      "Services",
      "Choose a service to see its current state.",
    ],
  ]) {
    const app = await openApp(t, {
      changes: {
        MobileViewerCapabilities: () =>
          grantsWith(
            Object.fromEntries(denied.map((name) => [name, "denied"])),
          ),
      },
    });
    try {
      await app.tab("activity");
      await app.run(1);
      const page = pageText(app).trim();
      assert.ok(page.startsWith(`${title} ${body}`), `${role}: ${page}`);
      await app.tab("index");
      assert.ok(treeText(app.f.root).includes(translate("status.body")), role);
    } finally {
      await app.close();
    }
  }
});
test("a failed deploy and its event say why in the person's language, and a rollback's row says that it is one", async () => {
  const f = await openService(["tea-a"], ["can_view_activity"]);
  world.locale = "de";
  const failed = {
    failureReason:
      "The pre-deploy command exited with code 3; check the pre-deploy logs",
    failureReasonTemplate: {
      __typename: "DeployReason",
      code: "pre_deploy_exited",
      params: [{ __typename: "DeployReasonParam", name: "code", value: "3" }],
      parts: [],
      remainder: "",
    },
  };
  const why =
    "Der Pre-Deploy-Befehl wurde mit Code 3 beendet; prüfe die Pre-Deploy-Logs";
  const unknown = "The deploy failed in a new way.";
  const time = (minute) => formatTimestamp(minuteOf(minute), world.locale);
  const { deploy, rollbackTo } = translations.de.activity;
  const { status } = translations.de.vocabulary;
  try {
    await replyNotification(f, "MobileDeployHistory", {
      deploys: [
        { ...deployRow(30), rollbackOf: "dep-10" },
        { ...deployRow(20), status: "pre_deploy_failed", ...failed },
        { ...deployRow(10), status: "update_failed", failureReason: unknown },
      ],
    });
    await replyNotification(f, "MobileServiceEvents", {
      serviceEvents: [
        {
          ...eventRow(21, "deploy_ended"),
          details: {
            __typename: "ServiceEventDetails",
            deployStatus: "failed",
            ...failed,
          },
        },
      ],
    });
    const page = lines(f.root.container);
    assert.deepEqual(
      page.slice(page.indexOf(translate("activity.timelineTitle")) + 1),
      [
        [
          deploy,
          status.live,
          time(30),
          rollbackTo.replace("%{deploy}", "dep-10"),
        ],
        [translate("events.types.deploy_ended"), status.failed, time(21), why],
        [deploy, status.pre_deploy_failed, time(20), why],
        [deploy, status.update_failed, time(10), unknown],
      ].flat(),
    );
  } finally {
    await f.close();
  }
});
test("earlier cron runs and activity stay on return, and no gap opens in either list", async (t) => {
  const app = await openApp(t);
  const { f } = app;
  let runs = countdown(35, 1);
  let events = countdown(45, 1);
  const page = (rows, key, { cursor, limit }) => {
    const start = cursor ? rows.findIndex((row) => row[key] === cursor) + 1 : 0;
    return rows.slice(start, start + limit);
  };
  app.answers.MobileCronRuns = (variables) => ({
    cronJobRuns: page(
      runs.map((n) => cronRun(n)),
      "id",
      variables,
    ),
  });
  app.answers.MobileServiceEvents = (variables) => ({
    serviceEvents: page(
      events.map((n) => eventRow(n)),
      "cursor",
      variables,
    ),
  });
  const shownRuns = () =>
    [...new Set(treeText(f.root).match(/crr-\d+/g))].map((id) =>
      Number(id.slice(4)),
    );
  const suspensions = () =>
    treeText(f.root).split(translate("events.types.service_suspended")).length -
    1;
  const leaveFor = async (seconds) => {
    await app.push("logs");
    await app.run(seconds);
    await app.back();
    await app.answer();
  };
  try {
    await app.push("service");
    await app.run(1);
    for (const name of ["cron.loadMore", "activity.loadMore"]) {
      await press(f, translate(name));
      await app.answer();
    }
    const loadedRuns = shownRuns();
    const loadedEvents = suspensions();
    assert.ok(loadedRuns.length > 0);

    runs = countdown(38, 1);
    // More than a page of new events (w42-routine/m2/t002).
    events = countdown(70, 1);
    await leaveFor(60);
    assert.deepEqual(shownRuns(), [38, 37, 36, ...loadedRuns]);
    assert.equal(suspensions(), loadedEvents + 25);

    // So many new runs that the lists no longer meet: it starts over.
    runs = countdown(100, 1);
    await leaveFor(60);
    const latest = shownRuns();
    assert.deepEqual(latest, countdown(100, 101 - latest.length));
  } finally {
    await app.close();
  }
});
test("earlier cron runs or activity that could not be loaded are said beside their own button", async (t) => {
  const app = await openApp(t);
  const { f, answers } = app;
  const failed = translate("common.olderNotLoaded");
  const lists = {
    "cron.loadMore": [
      "MobileCronRuns",
      ({ cursor, limit }) => ({
        cronJobRuns: countdown(25, 1)
          .map((n) => cronRun(n))
          .slice(cursor ? 10 : 0)
          .slice(0, limit),
      }),
      "cronJobRuns",
    ],
    "activity.loadMore": [
      "MobileServiceEvents",
      ({ cursor, limit }) => ({
        serviceEvents: countdown(45, 1)
          .map((n) => eventRow(n))
          .slice(cursor ? 20 : 0)
          .slice(0, limit),
      }),
      "serviceEvents",
    ],
  };
  for (const [read, page] of Object.values(lists)) answers[read] = page;
  const page = () => lines(f.root.container);
  try {
    await app.push("service");
    await app.run(1);
    for (const [key, [read, rows, field]] of Object.entries(lists)) {
      const more = translate(key);
      const before = page();
      assert.ok(!before.includes(failed), key);
      for (const failure of [
        lost,
        () => ({ data: null, errors: [refusal(field, "INTERNAL")] }),
      ]) {
        answers[read] = failure;
        await press(f, more);
        // Not while the next try is on its way.
        assert.ok(!page().includes(failed), key);
        await app.answer();
        const at = before.indexOf(more);
        assert.deepEqual(page(), before.toSpliced(at, 0, failed), key);
        assert.equal(disabled(f, more), false, key);
      }
      answers[read] = rows;
      await press(f, more);
      await app.answer();
      assert.ok(!page().includes(failed), key);
      assert.ok(page().length > before.length, key);
    }
  } finally {
    await app.close();
  }
});
test("activity reads stop while can_view_activity alone is unconfirmed, and catch up once", async (t) => {
  const app = await openApp(t);
  const { f } = app;
  const activityReads = [
    "MobileCronRuns",
    "MobileDeployHistory",
    "MobileMetricSnapshot",
    "MobileServiceEvents",
  ];
  const ofActivity = () =>
    app.asked().filter((name) => activityReads.includes(name));
  try {
    app.answers.MobileCronRuns = ({ cursor }) => ({
      cronJobRuns: cursor
        ? []
        : countdown(10, 1).map((number) => cronRun(number)),
    });
    app.answers.MobileServiceEvents = ({ limit }) => ({
      serviceEvents: countdown(45, 1)
        .slice(0, limit)
        .map((m) => eventRow(m)),
    });
    await app.push("service");
    await app.run(1);
    const before = treeText(f.root);
    assert.ok(before.includes(translate("activity.loadMore")));
    app.asked();

    app.answers.MobileViewerCapabilities = () =>
      grantsWith({ can_view_activity: "unavailable" });
    // Up to the access poll that says so.
    for (let i = 0; f.observed.access.allows("can_view_activity"); i += 1) {
      assert.ok(i < 60, "the access poll ran");
      await app.run(1);
    }
    app.asked();
    await app.run(70);
    const [scroll] = f.root.container
      .queryAll((node) => node.props.refreshControl)
      .slice(-1);
    await React.act(async () => scroll.props.refreshControl.props.onRefresh());
    for (const name of ["activity.loadMore", "cron.loadMore"]) {
      const more = button(f.root, translate(name));
      if (more) await React.act(async () => more.props.onPress?.());
    }
    await app.run(1);
    assert.deepEqual(ofActivity(), [], "unconfirmed");
    const during = treeText(f.root);
    for (const key of [
      "service.partialError",
      "cron.loadError",
      "metrics.error",
    ])
      assert.ok(!during.includes(translate(key)), key);
    assert.ok(during.includes(translate("activity.timelineTitle")));
    assert.ok(during.includes(translate("cron.title")));

    app.answers.MobileViewerCapabilities = everyGrant;
    for (let i = 0; !f.observed.access.allows("can_view_activity"); i += 1) {
      assert.ok(i < 60, "the access poll ran");
      await app.answer();
      await React.act(async () => t.mock.timers.tick(500));
    }
    await app.answer();
    assert.deepEqual(ofActivity(), activityReads, "confirmed");
  } finally {
    await app.close();
  }
});
