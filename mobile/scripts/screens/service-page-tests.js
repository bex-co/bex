// A service's page: its type, status and metrics, and a read that fails or finds nothing.
const {
  world,
  FALKENSTEIN,
  accessData,
  accessTitle,
  action,
  appState,
  button,
  capabilityData,
  datastoreAnswers,
  decisions,
  deployRow,
  disabled,
  eventRow,
  fixture,
  formatTime,
  h,
  itemRow,
  label,
  leaveAndReturn,
  lines,
  lost,
  metricAnswer,
  minuteOf,
  mockPollClock,
  oneSample,
  openApp,
  openService,
  operations,
  pageText,
  pendingReads,
  press,
  refuse,
  replyNotification,
  routes,
  serviceRow,
  translate,
  translations,
  treeText,
  untilOnlyRead,
  workspaceData,
} = require("./harness");
const { createRoot, test } = require("../harness");
const assert = require("node:assert/strict");
const React = require("react");
const {
  ServiceDetailScreen,
} = require("../../src/features/services/service-detail-screen");
const {
  AccessBoundary,
} = require("../../src/features/capabilities/access-required-screen");

test("the page of a service, a database and a store says the data center in the app's language, and the server's name of one the app does not know", async (t) => {
  const stores = datastoreAnswers();
  for (const [page, name, known] of [
    ["service", "MobileServiceSupervision", serviceRow()],
    ["database", "MobilePostgresLifecycle", stores.MobilePostgresLifecycle()],
    ["keyValue", "MobileKeyValueLifecycle", stores.MobileKeyValueLifecycle()],
  ]) {
    const [[field, row]] = Object.entries(known);
    const ashburn = { ...FALKENSTEIN, id: "ash", name: "Ashburn, Virginia" };
    for (const [locale, dataCenter, title, place] of [
      ["en", FALKENSTEIN, "Data center", "Falkenstein, Germany"],
      ["de", FALKENSTEIN, "Rechenzentrum", "Falkenstein, Deutschland"],
      ["de", ashburn, "Rechenzentrum", "Ashburn, Virginia"],
    ]) {
      const answer = () => ({ [field]: { ...row, dataCenter } });
      const app = await openApp(t, { changes: { ...stores, [name]: answer } });
      try {
        world.locale = locale;
        await app.push(page);
        await app.run(1);
        const shown = lines(app.f.root.container);
        assert.equal(shown[shown.lastIndexOf(title) + 1], place, page);
      } finally {
        await app.close();
      }
    }
  }
});
test("metric numbers on every card follow the chosen language", async () => {
  const {
    MetricSnapshots,
  } = require("../../src/features/metrics/metric-snapshots");
  const {
    PostgresInsightsCard,
  } = require("../../src/features/postgres/postgres-insights-card");
  const {
    KeyValueInsightsCard,
  } = require("../../src/features/keyvalue/keyvalue-insights-card");
  const series = (unit, value) => [
    {
      __typename: "MetricSeries",
      unit,
      labels: [],
      values: [
        { __typename: "MetricValue", time: new Date().toISOString(), value },
      ],
    },
  ];
  const f = await fixture();
  try {
    world.locale = "de";
    await f.reply("MobileWorkspaces", workspaceData());
    const access = capabilityData();
    access.viewerCapabilities.grants.push({
      action: "can_view_activity",
      outcome: "allowed",
      reason: null,
    });
    await f.reply("MobileViewerCapabilities", access);
    await f.update(() =>
      React.createElement(
        React.Fragment,
        null,
        React.createElement(MetricSnapshots, {
          resourceId: "srv-a",
          instances: true,
        }),
        React.createElement(PostgresInsightsCard, {
          databaseId: "dpg-a",
          status: "available",
          suspended: "not_suspended",
        }),
        React.createElement(KeyValueInsightsCard, {
          resourceId: "red-a",
          status: "available",
          suspended: "not_suspended",
        }),
      ),
    );
    for (const [metric, unit, value] of [
      ["CPU", "cpu", 0.0002],
      ["MEMORY", "bytes", 1.5 * 1024 ** 2],
      ["BANDWIDTH", "MB", 2.5],
    ]) {
      const request = pendingReads(f, "MobileMetricSnapshot").find(
        (candidate) => candidate.operation.variables.name === metric,
      );
      assert.ok(request, metric);
      f.requests.splice(f.requests.indexOf(request), 1);
      await React.act(async () => {
        request.observer.next({
          data: {
            metrics: {
              __typename: "MetricsResult",
              series: series(unit, value),
            },
          },
        });
        request.observer.complete();
      });
    }
    await replyNotification(f, "MobilePostgresCapacity", {
      disk: series("bytes", 3.5 * 1024 ** 2),
      capacity: series("bytes", 4.5 * 1024 ** 3),
      connections: series("count", 1_234),
    });
    await replyNotification(f, "MobilePostgresSizes", {
      databaseSizes: {
        __typename: "DatabaseSizes",
        database: { __typename: "DatabaseSize", sizePretty: "7798 kB" },
        tables: [],
      },
    });
    await replyNotification(f, "MobilePostgresTableScans", {
      databaseTableScans: [
        {
          __typename: "DatabaseTableScan",
          schema: "public",
          name: "orders",
          seqScans: 12_345,
          indexScans: 23_456,
          deadRows: 34_567,
        },
      ],
    });
    await replyNotification(f, "MobileKeyValueInsights", {
      disk: series("bytes", 5.5 * 1024 ** 2),
      diskCapacity: series("bytes", 11 * 1024 ** 2),
      memory: series("bytes", 6.5 * 1024 ** 2),
      connections: series("count", 2_345),
    });
    const text = treeText(f.root);
    for (const shown of [
      "<0,001 Kerne",
      "1,5 MiB",
      "2,5 MiB",
      "3,5 MiB",
      "4,5 GiB",
      "1.234",
      "12.345",
      "23.456",
      "34.567",
      "5,5 MiB / 11,0 MiB (50,0\u00a0%)",
      "6,5 MiB",
      "2.345",
    ])
      assert.ok(text.includes(shown), `${shown} in ${text}`);
  } finally {
    await f.close();
  }
});
test("a service page names its type and status in the chosen language", async () => {
  const f = await fixture(() =>
    React.createElement(
      AccessBoundary,
      null,
      React.createElement(ServiceDetailScreen, { serviceId: "srv-a" }),
    ),
  );
  try {
    world.locale = "zh";
    await f.reply("MobileWorkspaces", workspaceData());
    await f.reply("MobileViewerCapabilities", capabilityData());
    await replyNotification(f, "MobileServiceSupervision", serviceRow());
    const text = treeText(f.root);
    for (const word of [
      translations.zh.vocabulary.serviceType.web_service,
      translations.zh.vocabulary.status.running,
    ])
      assert.ok(text.includes(word), `${word} in ${text}`);
    assert.ok(!text.includes("Running"), text);
  } finally {
    await f.close();
  }
});
test("a service page re-reads everything once after a return, without an error", async () => {
  const f = await fixture(() =>
    React.createElement(
      AccessBoundary,
      null,
      React.createElement(ServiceDetailScreen, { serviceId: "srv-a" }),
    ),
  );
  try {
    await f.reply("MobileWorkspaces", workspaceData());
    await f.reply("MobileViewerCapabilities", capabilityData());
    await replyNotification(f, "MobileServiceSupervision", serviceRow());
    await decisions(f);
    const settled = () => {
      const text = treeText(f.root);
      assert.ok(text.includes("Web"), text);
      assert.ok(action(f, label("restartService")), "the actions stay");
      assert.ok(!text.includes(translate("service.partialError")), text);
      assert.ok(!text.includes(translate("access.checking")), text);
      assert.ok(!text.includes(translate("access.unavailable")), text);
      assert.equal(accessTitle(f), null, text);
    };
    settled();
    // A system prompt over the app: it stays in view.
    await appState("inactive");
    settled();
    await leaveAndReturn(f);
    settled();
    assert.equal(disabled(f, label("restartService")), true);
    await f.reply("MobileWorkspaceAccess", accessData());
    settled();
    assert.deepEqual(operations(f).sort(), [
      "MobileDeployActions",
      "MobileServerActions",
      "MobileServiceSupervision",
    ]);
    await replyNotification(f, "MobileServiceSupervision", serviceRow());
    await decisions(f);
    assert.equal(disabled(f, label("restartService")), false);
  } finally {
    await f.close();
  }
});
test("a missing service opens one not-found screen; an outage keeps the page and its refresh", async () => {
  const open = async () => {
    const f = await fixture();
    await f.reply("MobileWorkspaces", workspaceData());
    const access = capabilityData();
    access.viewerCapabilities.grants.push({
      action: "can_view_activity",
      outcome: "allowed",
      reason: null,
    });
    await f.reply("MobileViewerCapabilities", access);
    await f.update(() =>
      React.createElement(ServiceDetailScreen, { serviceId: "srv-a" }),
    );
    return f;
  };
  const cards = ["metrics.title", "logs.title", "activity.timelineTitle"];

  for (const extensions of [
    { code: "NOT_FOUND", errorCode: "NOT_FOUND" },
    { code: 404, errorCode: "NOT_FOUND" },
  ]) {
    const missing = await open();
    try {
      await refuse(missing, "MobileServiceSupervision", {
        message: "not found",
        extensions,
      });
      const text = treeText(missing.root);
      assert.ok(text.includes(translate("service.notFoundTitle")), text);
      for (const key of [...cards, "service.loadError"])
        assert.ok(!text.includes(translate(key)), key);
      await press(missing, translate("common.backToStatus"));
      assert.deepEqual(routes, ["/"]);
    } finally {
      await missing.close();
    }
  }

  const outage = await open();
  try {
    await refuse(
      outage,
      "MobileServiceSupervision",
      new Error("connection lost"),
    );
    const text = treeText(outage.root);
    assert.ok(text.includes(translate("service.loadError")), text);
    assert.ok(!text.includes(translate("service.notFoundTitle")), text);
    // Nobody knows yet whose service it is.
    for (const key of cards) assert.ok(!text.includes(translate(key)), key);
    assert.deepEqual(operations(outage), []);
    const [scroll] = outage.root.container.queryAll(
      (node) => node.props.refreshControl,
    );
    await React.act(async () => {
      scroll.props.refreshControl.props.onRefresh();
    });
    await replyNotification(outage, "MobileServiceSupervision", serviceRow());
    assert.ok(treeText(outage.root).includes("Web"));
    for (const key of cards)
      assert.ok(treeText(outage.root).includes(translate(key)), key);
  } finally {
    await outage.close();
  }
});
test("every row of a deploy says its commit's subject alone, and the commit's id where there is none", async () => {
  const f = await openService(["tea-a"], ["can_view_activity"]);
  const fix = {
    commitId: "c0ffee1",
    commitMessage: "Fix the login page\r\n\r\nIt was blank.\n\nFixes: #12",
  };
  const unnamed = { commitId: "c0ffee2", commitMessage: "\nNo subject." };
  const event = (minute, type, commit) => ({
    ...eventRow(minute, type),
    details: { __typename: "ServiceEventDetails", ...commit },
  });
  const { deploy_started: started, deploy_ended: ended } =
    translations.en.events.types;
  const { deploy } = translations.en.activity;
  const { live } = translations.en.vocabulary.status;
  const time = (minute) => formatTime(minuteOf(minute));
  try {
    await replyNotification(f, "MobileDeployHistory", {
      deploys: [
        { ...deployRow(20), ...unnamed },
        { ...deployRow(10), ...fix },
      ],
    });
    await replyNotification(f, "MobileServiceEvents", {
      serviceEvents: [
        event(22, "deploy_ended", unnamed),
        event(21, "deploy_started", unnamed),
        event(12, "deploy_ended", fix),
        event(11, "deploy_started", fix),
      ],
    });
    const page = lines(f.root.container);
    assert.deepEqual(
      page.slice(page.indexOf(translate("activity.timelineTitle")) + 1),
      [
        [ended, time(22), "c0ffee2"],
        [started, time(21), "c0ffee2"],
        [deploy, live, time(20), "c0ffee2"],
        [ended, time(12), "Fix the login page"],
        [started, time(11), "Fix the login page"],
        [deploy, live, time(10), "Fix the login page"],
      ].flat(),
    );
  } finally {
    await f.close();
  }
});
test("an event says who caused it, the viewer as you, and nothing where the API names nobody", async () => {
  const ada = { email: "ada@example.com" };
  const bob = { email: "bob@example.com" };
  const { by, byYou, types } = translations.en.events;
  const byBob = by.replace("%{person}", bob.email);
  const rows = [
    ["suspender_added", { suspendedByUser: ada }, byYou],
    ["suspender_added", { suspendedByUser: bob }, byBob],
    ["service_suspended", {}],
    ["suspender_removed", { resumedByUser: ada }, byYou],
    ["deploy_started", { trigger: { user: bob } }, byBob],
    ["deploy_started", { trigger: { user: null } }],
    ["build_started", { trigger: { user: ada } }, byYou],
    ["server_restarted", { user: ada }, byYou],
    ["server_restarted", { user: { email: "" } }],
    ["cron_job_run_ended", { user: bob }, byBob],
    ["edge_cache_purged", { edgeCacheTrigger: { user: bob } }, byBob],
  ];
  for (const [account, you] of [
    [
      { status: "ready", user: { name: "Ada", email: "Ada@Example.com" } },
      byYou,
    ],
    // Nobody knows yet who the viewer is.
    [{ status: "loading" }, by.replace("%{person}", ada.email)],
  ]) {
    world.account = account;
    const f = await openService(["tea-a"], ["can_view_activity"]);
    try {
      await replyNotification(f, "MobileDeployHistory", { deploys: [] });
      await replyNotification(f, "MobileServiceEvents", {
        serviceEvents: rows.map(([type, details], index) => ({
          ...eventRow(40 - index, type),
          details: { __typename: "ServiceEventDetails", ...details },
        })),
      });
      const page = lines(f.root.container);
      assert.deepEqual(
        page.slice(page.indexOf(translate("activity.timelineTitle")) + 1),
        rows.flatMap(([type, , who], index) => [
          types[type],
          formatTime(minuteOf(40 - index)),
          ...(who ? [who === byYou ? you : who] : []),
        ]),
      );
    } finally {
      await f.close();
    }
  }
});
test("a failed read keeps its notice, moves nothing and allows nothing while it is tried again", async (t) => {
  const datastore = "datastores.loadError";
  const session = "agentSessions.detail";
  for (const [page, name, notice, neverRead = notice, action_] of [
    [
      "service",
      "MobileServiceSupervision",
      "service.partialError",
      "service.loadError",
      translate("cron.runNow"),
    ],
    ["service", "MobileDeployHistory", "service.partialError"],
    ["service", "MobileServiceEvents", "service.partialError"],
    [
      "database",
      "MobilePostgresLifecycle",
      datastore,
      datastore,
      label("suspendDatabase"),
    ],
    [
      "keyValue",
      "MobileKeyValueLifecycle",
      datastore,
      datastore,
      label("suspendKeyValue"),
    ],
    [
      "session",
      "MobileAgentSession",
      `${session}.refreshError`,
      `${session}.unavailable`,
    ],
  ])
    for (const wasRead of [true, false]) {
      const app = await openApp(t, {
        changes: {
          ...datastoreAnswers(),
          MobileAgentSession: () => ({
            agentSession: {
              ...itemRow("AgentSession", "ags-a", "tea-a"),
              phase: "running",
            },
          }),
        },
      });
      const { f, answers } = app;
      const read = answers[name];
      const message = translate(wasRead ? notice : neverRead);
      const when = `${page}: ${name}, ${wasRead ? "read before" : "never read"}`;
      const shown = () => ({ text: pageText(app), spinners: app.spinners() });
      const allowed = () => {
        const row = action_ && button(f.root, action_);
        return Boolean(row && !row.props.disabled);
      };
      try {
        if (!wasRead) answers[name] = lost;
        await app.push(page);
        await app.run(1);
        assert.equal(allowed(), Boolean(action_ && wasRead), when);
        answers[name] = lost;
        if (wasRead) await untilOnlyRead(t, app, name);
        await app.answer();
        const failed = shown();
        assert.ok(failed.text.includes(message), `${when}: ${failed.text}`);
        assert.equal(allowed(), false, when);

        await untilOnlyRead(t, app, name);
        assert.deepEqual(shown(), failed, `${when}, reading`);
        assert.equal(allowed(), false, `${when}, reading`);

        answers[name] = read;
        await app.answer();
        assert.ok(!pageText(app).includes(message), when);
        assert.equal(allowed(), Boolean(action_), when);
      } finally {
        await app.close();
      }
    }
});
test("a metric without samples says so also while it is read again", async (t) => {
  const app = await openApp(t);
  try {
    await app.push("service");
    await app.run(1);
    const shown = pageText(app);
    assert.ok(shown.includes(translate("metrics.noData")), shown);
    await untilOnlyRead(t, app, "MobileMetricSnapshot");
    assert.equal(pageText(app), shown);
  } finally {
    await app.close();
  }
});
test("a service's page has the rows of its type and plan, and asks for no other metric", async (t) => {
  const everyRow = [
    "service.replicas",
    "metrics.cpu",
    "metrics.memory",
    "metrics.network",
    "safeActions.actions.restartService",
  ];
  const free = { runningPlan: "free" };
  for (const [changes, missing] of [
    [{ type: "web_service" }, []],
    [{ type: "private_service" }, []],
    [{ type: "background_worker" }, []],
    [{ type: "web_service", ...free }, ["metrics.cpu", "metrics.memory"]],
    [
      { type: "static_site", runningInstances: null, ...free },
      everyRow.filter((row) => row !== "metrics.network"),
    ],
    [
      { type: "cron_job", runningInstances: null },
      ["service.replicas", "metrics.cpu", "metrics.memory"],
    ],
  ]) {
    const metrics = new Set();
    const app = await openApp(t, {
      changes: {
        MobileServiceSupervision: () => serviceRow(changes),
        MobileMetricSnapshot: ({ name }) => {
          metrics.add(name);
          return metricAnswer(1);
        },
      },
    });
    try {
      await app.push("service");
      await app.run(1);
      const text = pageText(app);
      const type = JSON.stringify(changes);
      assert.deepEqual(
        everyRow.filter((row) => !text.includes(translate(row))),
        missing,
        type,
      );
      assert.ok(text.includes(translate("safeActions.actions.suspendService")));
      assert.deepEqual(
        [...metrics].sort(),
        missing.includes("metrics.cpu")
          ? ["BANDWIDTH"]
          : ["BANDWIDTH", "CPU", "MEMORY"],
        type,
      );
    } finally {
      await app.close();
    }
  }
});
test("CPU and memory of a service that stopped are no current values, and say when the last sample was", async (t) => {
  let stoppedAt = null;
  // The API's samples are two minutes apart and end at the time of the read, so
  // the newest one of a stopped service is another one at each read. This
  // phone's clock is 20 seconds slow.
  const newest = () => {
    const step = 120_000;
    const now = Date.now();
    const missed = stoppedAt ? Math.ceil((now - stoppedAt) / step) : 0;
    return new Date(now + 20_000 - missed * step).toISOString();
  };
  const app = await openApp(t, {
    changes: {
      MobileServiceSupervision: () => serviceRow(),
      // Outbound network has a sample at every step, also of a stopped one.
      MobileMetricSnapshot: ({ name }) =>
        name === "BANDWIDTH"
          ? metricAnswer(8765)
          : {
              metrics: {
                __typename: "MetricsResult",
                series: oneSample(4321, newest()),
              },
            },
    },
  });
  const rows = () => {
    const text = pageText(app).replace(/(\d),(\d)/g, "$1$2");
    return {
      values: text.split("4321").length - 1,
      ages:
        text.split(translate("metrics.lastSample", { time: "" }).trim())
          .length - 1,
      network: text.includes("8765"),
    };
  };
  const running = { values: 2, ages: 0, network: true };
  try {
    await app.push("service");
    await app.run(600);
    assert.deepEqual(rows(), running);

    stoppedAt = Date.now();
    await app.run(239);
    assert.deepEqual(rows(), running, "two samples are missing");
    let seconds = 239;
    while (rows().values) {
      await app.run(1);
      seconds += 1;
      assert.ok(seconds <= 300, "five minutes");
    }
    for (const end = seconds + 300; seconds < end; seconds += 1) {
      assert.deepEqual(
        rows(),
        { values: 0, ages: 2, network: true },
        `${seconds} s`,
      );
      await app.run(1);
    }
    const [lastSample] = translate("metrics.lastSample", { time: "|" }).split(
      "|",
    );
    assert.ok(
      pageText(app).includes(lastSample + formatTime(newest()).split(",")[0]),
    );

    stoppedAt = null;
    await app.run(31);
    assert.deepEqual(rows(), running, "it runs again");

    // Reads that fail keep the values, under the notice that they may be old.
    app.answers.MobileMetricSnapshot = lost;
    await app.run(600);
    assert.deepEqual(rows(), running);
    assert.ok(pageText(app).includes(translate("metrics.refreshError")));
  } finally {
    await app.close();
  }
});
test("an age is counted at its limit, and every 30 seconds before and after it", async (t) => {
  mockPollClock(t);
  const { useFreshness } = require("../../src/common/hooks/freshness");
  const updatedAt = Date.now();
  let draws = 0;
  let status;
  const Age = () => {
    draws += 1;
    ({ status } = useFreshness(updatedAt, { staleAfterMs: 100_000 }));
    return null;
  };
  const root = createRoot();
  const run = async (seconds) => {
    for (let i = 0; i < seconds; i += 1)
      await React.act(async () => t.mock.timers.tick(1_000));
  };
  try {
    await React.act(async () => root.render(h(Age)));
    await run(99);
    assert.deepEqual({ status, draws }, { status: "fresh", draws: 4 });
    await run(1);
    assert.deepEqual({ status, draws }, { status: "stale", draws: 5 });
    await run(300);
    assert.deepEqual({ status, draws }, { status: "stale", draws: 15 });
  } finally {
    await React.act(async () => root.unmount());
    t.mock.timers.reset();
  }
});
