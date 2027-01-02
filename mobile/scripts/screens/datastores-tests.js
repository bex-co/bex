// A database's and a Key Value store's page: insights, capacity, and one that is missing or suspended.
const {
  world,
  FALKENSTEIN,
  LISTS,
  adapters,
  capabilityData,
  datastoreAnswers,
  fixture,
  formatTime,
  healthyAnswers,
  lines,
  lost,
  mockPollClock,
  oneSample,
  openApp,
  openList,
  pageText,
  pendingReads,
  press,
  refusal,
  refuse,
  replyNotification,
  routes,
  scansAnswer,
  sizesAnswer,
  translate,
  translations,
  treeText,
  untilRead,
  workspaceData,
} = require("./harness");
const { test } = require("../harness");
const assert = require("node:assert/strict");
const React = require("react");
const {
  PostgresDetailScreen,
} = require("../../src/features/postgres/postgres-detail-screen");
const {
  KeyValueDetailScreen,
} = require("../../src/features/keyvalue/keyvalue-detail-screen");

test("a missing database opens one not-found screen in every language; an outage keeps the page and its refresh", async () => {
  for (const [id, screen, idProp, readName, field, typename] of [
    [
      "dpg-a",
      PostgresDetailScreen,
      "databaseId",
      "MobilePostgresLifecycle",
      "database",
      "Database",
    ],
    [
      "red-a",
      KeyValueDetailScreen,
      "keyValueId",
      "MobileKeyValueLifecycle",
      "keyValue",
      "KeyValue",
    ],
  ]) {
    const open = async () => {
      const f = await fixture();
      await f.reply("MobileWorkspaces", workspaceData());
      await f.reply("MobileViewerCapabilities", capabilityData());
      await f.update(() => React.createElement(screen, { [idProp]: id }));
      return f;
    };
    const row = {
      __typename: typename,
      id,
      ownerId: "tea-a",
      name: "orders",
      status: "available",
      suspended: "not_suspended",
      version: "17",
      plan: "starter",
      dataCenter: FALKENSTEIN,
      updatedAt: "2026-12-21T00:00:00Z",
    };
    const gone = {
      message: "not found",
      extensions: { code: 404, errorCode: "NOT_FOUND" },
    };
    const page = ["datastores.overview", "safeActions.cardTitle"];
    const assertMissing = (f) => {
      const text = treeText(f.root);
      for (const key of ["datastores.notFoundTitle", "datastores.notFoundBody"])
        assert.ok(text.includes(translate(key)), text);
      for (const key of [...page, "datastores.loadError"])
        assert.ok(!text.includes(translate(key)), key);
    };

    for (const language of Object.keys(translations)) {
      const missing = await open();
      try {
        world.locale = language;
        await refuse(missing, readName, gone);
        assertMissing(missing);
        await press(missing, translate("common.backToStatus"));
        assert.deepEqual(routes, ["/"]);
      } finally {
        await missing.close();
      }
    }

    const outage = await open();
    try {
      await refuse(outage, readName, new Error("connection lost"));
      const text = treeText(outage.root);
      for (const key of [...page, "datastores.loadError"])
        assert.ok(text.includes(translate(key)), text);
      assert.ok(!text.includes(translate("datastores.notFoundTitle")), text);
      const pull = async () => {
        const [scroll] = outage.root.container.queryAll(
          (node) => node.props.refreshControl,
        );
        await React.act(async () => {
          scroll.props.refreshControl.props.onRefresh();
        });
      };
      await pull();
      await replyNotification(outage, readName, { [field]: row });
      assert.ok(treeText(outage.root).includes("orders"));
      // Deleted while its page is open.
      await pull();
      await refuse(outage, readName, gone);
      assertMissing(outage);
    } finally {
      await outage.close();
    }
  }
});
test("a suspended database's insights say so, and recover once it answers", async (t) => {
  mockPollClock(t);
  const row = (status, suspended = "not_suspended") => ({
    __typename: "Database",
    id: "dpg-a",
    ownerId: "tea-a",
    name: "orders",
    status,
    suspended,
    version: "17",
    plan: "free",
    dataCenter: FALKENSTEIN,
    updatedAt: "2026-12-21T00:00:00Z",
  });
  const reads = [
    ["MobilePostgresSizes", "databaseSizes"],
    ["MobilePostgresTableScans", "databaseTableScans"],
  ];
  const f = await fixture();
  // What production answers while the database runs no queries.
  const refuseReads = async (sentence) => {
    for (const [name, field] of reads) {
      const [request] = pendingReads(f, name);
      assert.ok(request, `Missing ${name}`);
      f.requests.splice(f.requests.indexOf(request), 1);
      await React.act(async () => {
        request.observer.next({
          data: { [field]: null },
          errors: [
            { message: `service unavailable: ${sentence}`, path: [field] },
          ],
        });
        request.observer.complete();
      });
    }
  };
  const answerReads = async () => {
    await replyNotification(f, "MobilePostgresSizes", {
      databaseSizes: {
        __typename: "DatabaseSizes",
        database: { __typename: "DatabaseSize", sizePretty: "7798 kB" },
        tables: [],
      },
    });
    await replyNotification(f, "MobilePostgresTableScans", {
      databaseTableScans: [],
    });
  };
  // Access is confirmed again within its 30 s, so the page keeps polling.
  const nextPoll = async () => {
    await React.act(async () => t.mock.timers.tick(25_000));
    await replyNotification(f, "MobileViewerCapabilities", capabilityData());
    await React.act(async () => t.mock.timers.tick(5_000));
  };
  const shows = (present, absent) => {
    const text = treeText(f.root);
    for (const key of present)
      assert.ok(text.includes(translate(`postgresInsights.${key}`)), text);
    for (const key of absent)
      assert.ok(!text.includes(translate(`postgresInsights.${key}`)), text);
  };
  const alerts = () =>
    f.root.container.queryAll(
      (node) => node.props.accessibilityRole === "alert",
    ).length;
  const failed = ["state.transport-error", "transportError"];
  try {
    await f.reply("MobileWorkspaces", workspaceData());
    await f.reply("MobileViewerCapabilities", capabilityData());
    await f.update(() =>
      React.createElement(PostgresDetailScreen, { databaseId: "dpg-a" }),
    );
    await replyNotification(f, "MobilePostgresLifecycle", {
      database: row("available"),
    });
    await answerReads();
    shows(["connectionState.current"], failed);
    await React.act(async () => t.mock.timers.tick(1));

    // Suspended elsewhere: these reads learn it before the page's own read.
    await nextPoll();
    await refuseReads("database is suspended; resume it to run SQL");
    shows(
      ["state.suspended", "connectionState.suspended", "blocked.suspended"],
      [...failed, "noTableData"],
    );
    assert.equal(alerts(), 0);

    await replyNotification(f, "MobilePostgresLifecycle", {
      database: row("suspended", "suspended"),
    });
    shows(["connectionState.suspended", "blocked.suspended"], failed);

    // Resumed: it restarts first, and refuses until it serves.
    await nextPoll();
    await refuseReads("database is restarting; run SQL once it is available");
    await replyNotification(f, "MobilePostgresLifecycle", {
      database: row("config_restart"),
    });
    shows(["connectionState.starting", "blocked.starting"], failed);

    // The page's next read finds it back before the insights are read again:
    // no failure, and a new read without waiting for the poll after.
    await nextPoll();
    await refuseReads("database is restarting; run SQL once it is available");
    await replyNotification(f, "MobilePostgresLifecycle", {
      database: row("available"),
    });
    shows([], failed);
    await React.act(async () => t.mock.timers.tick(1));
    shows([], failed);
    await answerReads();
    shows(["connectionState.current"], [...failed, "blocked.starting"]);
    assert.ok(treeText(f.root).includes("7798 kB"));
  } finally {
    await f.close();
    t.mock.timers.reset();
  }
});
test("a resumed Key Value store reads as restarting until it is available", async () => {
  const { StyleSheet } = adapters["react-native"];
  const { colorTheme } = require("../../src/common/theme").themes.light;
  const {
    KeyValueInsightsCard,
  } = require("../../src/features/keyvalue/keyvalue-insights-card");
  const f = await fixture();
  try {
    await f.reply("MobileWorkspaces", workspaceData());
    await f.reply("MobileViewerCapabilities", capabilityData());
    for (const [status, suspended, health, color] of [
      ["suspended", "suspended", "suspended", colorTheme.mutedForeground],
      ["config_restart", "not_suspended", "restarting", colorTheme.warning],
      ["available", "not_suspended", "available", colorTheme.success],
      ["not_a_status", "not_suspended", "unknown", colorTheme.mutedForeground],
    ]) {
      await f.update(() =>
        React.createElement(KeyValueInsightsCard, {
          resourceId: "red-a",
          status,
          suspended,
        }),
      );
      const label = translate(`keyValueInsights.health.${health}`);
      const [shown] = f.root.container.queryAll(
        (node) => node.type === "Text" && node.children.join("") === label,
      );
      assert.ok(shown, `${status}: ${treeText(f.root)}`);
      assert.equal(StyleSheet.flatten(shown.props.style).color, color, status);
    }
  } finally {
    await f.close();
  }
});
test("an unreachable server is still a connection error, also for a suspended database", async () => {
  for (const suspended of ["not_suspended", "suspended"]) {
    const f = await fixture();
    try {
      await f.reply("MobileWorkspaces", workspaceData());
      await f.reply("MobileViewerCapabilities", capabilityData());
      await f.update(() =>
        React.createElement(PostgresDetailScreen, { databaseId: "dpg-a" }),
      );
      await replyNotification(f, "MobilePostgresLifecycle", {
        database: {
          __typename: "Database",
          id: "dpg-a",
          ownerId: "tea-a",
          name: "orders",
          status: suspended === "suspended" ? "suspended" : "available",
          suspended,
          version: "17",
          plan: "free",
          dataCenter: FALKENSTEIN,
          updatedAt: "2026-12-21T00:00:00Z",
        },
      });
      for (const name of ["MobilePostgresSizes", "MobilePostgresTableScans"])
        await refuse(f, name, new Error("Network request failed"));
      const text = treeText(f.root);
      assert.ok(
        text.includes(translate("postgresInsights.state.transport-error")),
        text,
      );
    } finally {
      await f.close();
    }
  }
});
test("a suspended database keeps its disk figures, and its connections only while they are current", async (t) => {
  // The API's samples are two minutes apart and end at the time of the read.
  const step = 120_000;
  let stoppedAt = null;
  const newest = () => {
    const missed = stoppedAt ? Math.ceil((Date.now() - stoppedAt) / step) : 0;
    return new Date(Date.now() - missed * step).toISOString();
  };
  const measured = () => ({
    disk: oneSample(5432, newest()),
    capacity: oneSample(6543, newest()),
    connections: oneSample(4321, newest()),
  });
  const app = await openInsights(t, { MobilePostgresCapacity: measured });
  const { answers } = app;
  const [lastSample] = translate("metrics.lastSample", { time: "|" }).split(
    "|",
  );
  const age = () =>
    lastSample + formatTime(newest()).replace(/(\d),(\d)/g, "$1$2");
  const shown = () => app.shown("5432", "6543", "4321", lastSample);
  const current = ["5432", "6543", "4321"];
  const old = ["5432", "6543", lastSample];
  const page = answers.MobilePostgresLifecycle;
  try {
    await app.run(600);
    assert.deepEqual(shown(), current, "running");

    stoppedAt = Date.now();
    answers.MobilePostgresLifecycle = () => ({
      database: {
        ...page().database,
        status: "suspended",
        suspended: "suspended",
      },
    });
    await app.run(239);
    assert.deepEqual(shown(), current, "two samples are missing");
    let seconds = 239;
    while (shown().includes("4321")) {
      await app.run(1);
      seconds += 1;
      assert.ok(seconds <= 300, "five minutes");
    }
    for (const end = seconds + 300; seconds < end; seconds += 1) {
      assert.deepEqual(shown(), old, `${seconds} s`);
      await app.run(1);
    }
    assert.deepEqual(app.shown(age()), [age()]);

    stoppedAt = null;
    answers.MobilePostgresLifecycle = page;
    await app.run(31);
    assert.deepEqual(shown(), current, "it runs again");

    // Reads that fail keep the values, under the notice that they may be old.
    answers.MobilePostgresCapacity = lost;
    await app.run(600);
    assert.deepEqual(shown(), current);
    assert.equal(app.notices(), 1);
  } finally {
    await app.close();
  }
});
test("a datastore's plan has the name the dashboard shows, and its id only where the catalog has none", async (t) => {
  for (const [page, kind, id, name] of [
    ["database", "Postgres", "basic-256mb", "Basic 256MB"],
    ["keyValue", "KeyValue", "pro_plus", "Pro Plus"],
  ]) {
    const lifecycle = `Mobile${kind}Lifecycle`;
    const catalog = `Mobile${kind}Plans`;
    const answers = datastoreAnswers();
    const onPlan = (plan) => () => ({
      [page]: { ...answers[lifecycle]()[page], plan },
    });
    const app = await openApp(t, {
      changes: { ...answers, [lifecycle]: onPlan(id), [catalog]: lost },
    });
    const { f } = app;
    /** What stands beside "Plan". */
    const plan = () => {
      const shown = lines(f.root.container);
      return shown[shown.lastIndexOf(translate("datastores.plan")) + 1];
    };
    const reads = () => app.asked().filter((read) => read === catalog).length;
    try {
      await app.push(page);
      // The page is read, the catalog is not: neither the id nor a guess.
      await replyNotification(f, lifecycle, onPlan(id)());
      assert.equal(plan(), "—", kind);
      await app.run(1);
      assert.equal(plan(), id, "the catalog cannot be read");

      const healthy = healthyAnswers()[catalog];
      await untilRead(t, f, catalog);
      assert.equal(plan(), id, "it is read again");
      app.answers[catalog] = healthy;
      await app.answer();
      assert.equal(plan(), name);

      app.asked();
      app.answers[lifecycle] = onPlan("plan-of-tomorrow");
      await app.run(65);
      assert.equal(plan(), "plan-of-tomorrow");
      app.answers[lifecycle] = onPlan(id);
      await app.back();
      await app.push(page);
      await app.run(1);
      assert.equal(plan(), name);
      assert.equal(reads(), 0, "one answer is enough");
    } finally {
      await app.close();
    }
  }
});
test("a store in memory says that it has no disk, and any other keeps its storage row", async (t) => {
  const noDisk = translate("keyValueInsights.noDisk");
  const noData = translate("metrics.noData");
  const stored = "4321 / 4321 (100.0%)";
  for (const [inMemory, series, expected] of [
    [true, [], { noDisk: true, noData: false, stored: false }],
    [false, oneSample(4321), { noDisk: false, noData: false, stored: true }],
    [false, [], { noDisk: false, noData: true, stored: false }],
    // The server did not say.
    [null, oneSample(4321), { noDisk: false, noData: false, stored: true }],
  ]) {
    const answers = datastoreAnswers();
    const app = await openApp(t, {
      changes: {
        ...answers,
        MobileKeyValueLifecycle: () => ({
          keyValue: { ...answers.MobileKeyValueLifecycle().keyValue, inMemory },
        }),
        MobileKeyValueInsights: () => ({
          disk: series,
          diskCapacity: series,
          memory: oneSample(8765),
          connections: oneSample(9876),
        }),
      },
    });
    const shown = () => {
      const text = pageText(app).replace(/(\d),(\d)/g, "$1$2");
      assert.ok(text.includes(translate("keyValueInsights.storage")), text);
      assert.ok(text.includes("8765") && text.includes("9876"), text);
      return {
        noDisk: text.includes(noDisk),
        noData: text.includes(noData),
        stored: text.includes(stored),
      };
    };
    try {
      await app.push("keyValue");
      await app.run(1);
      const about = `inMemory ${inMemory}, ${series.length} series`;
      assert.deepEqual(shown(), expected, about);
      // The page keeps what it knew when it cannot be read again.
      app.answers.MobileKeyValueLifecycle = lost;
      await app.run(31);
      assert.deepEqual(shown(), expected, `${about}, page lost`);
    } finally {
      await app.close();
    }
  }
});
/** The page of a database whose three insight reads answer, and its texts. */
async function openInsights(t, changes = {}) {
  const app = await openApp(t, {
    changes: {
      ...datastoreAnswers(oneSample(4321)),
      MobilePostgresSizes: () => sizesAnswer("7798 kB"),
      MobilePostgresTableScans: () => scansAnswer("orders"),
      ...changes,
    },
  });
  await app.push("database");
  await app.run(1);
  const reads = [
    "MobilePostgresCapacity",
    "MobilePostgresSizes",
    "MobilePostgresTableScans",
  ];
  return {
    ...app,
    reads,
    lose: () => reads.forEach((name) => (app.answers[name] = lost)),
    /** Each of these keys or values, and whether the card shows it. */
    shown: (...wanted) => {
      const page = treeText(app.f.root).replace(/(\d),(\d)/g, "$1$2");
      // Not the Status screen below it, whose words are the same.
      const text = page.slice(
        page.indexOf(translate("postgresInsights.title")),
      );
      return wanted.filter((key) => {
        const copy = translate(`postgresInsights.${key}`);
        return text.includes(copy === `postgresInsights.${key}` ? key : copy);
      });
    },
    notices: () =>
      treeText(app.f.root).split(translate("metrics.refreshError")).length - 1,
  };
}
const INSIGHT_VALUES = ["4321", "7798 kB", "public.orders"];
test("a database is not called reachable on an answer that could not be had again", async (t) => {
  const app = await openInsights(t);
  const { f, answers, reads, lose, shown, notices } = app;
  const states = [
    ...["current", "stale", "degraded", "transport-error"].map(
      (state) => `connectionState.${state}`,
    ),
    "transportError",
  ];
  const partial = "state.degraded";
  const healthy = Object.fromEntries(
    reads.map((name) => [name, answers[name]]),
  );
  try {
    assert.deepEqual(shown(...states), ["connectionState.current"]);
    lose();
    await app.run(31);
    const kept = [...INSIGHT_VALUES, "connectionState.stale"];
    assert.deepEqual(shown(...INSIGHT_VALUES, ...states, partial), kept);
    await untilRead(t, f, "MobilePostgresSizes");
    assert.deepEqual(shown(...INSIGHT_VALUES, ...states, partial), kept);
    Object.assign(answers, healthy);
    await app.answer();
    assert.deepEqual(shown(...states, partial), ["connectionState.current"]);

    // The logical size is under Capacity, a table's size under the tables.
    answers.MobilePostgresSizes = lost;
    await app.run(31);
    assert.equal(notices(), 2);
    answers.MobilePostgresSizes = healthy.MobilePostgresSizes;

    // Opened again, the page begins with what the cache holds.
    await app.back();
    lose();
    await app.push("database");
    await app.run(1);
    assert.deepEqual(shown(...INSIGHT_VALUES, ...states, partial), kept);
  } finally {
    await app.close();
  }
});
test("a database that is suspended or starting keeps no earlier insights, also when it cannot be asked again", async (t) => {
  const refused = (field, sentence) => () => ({
    data: { [field]: null },
    errors: [{ message: `service unavailable: ${sentence}`, path: [field] }],
  });
  const ofDatabase = ["7798 kB", "public.orders"];
  for (const [state, sentence] of [
    ["suspended", "database is suspended; resume it to run SQL"],
    ["starting", "database is restarting; run SQL once it is available"],
  ]) {
    const app = await openInsights(t);
    const { f, answers, lose, shown } = app;
    const blocked = [`connectionState.${state}`, `blocked.${state}`];
    try {
      assert.deepEqual(shown(...ofDatabase), ofDatabase);
      answers.MobilePostgresSizes = refused("databaseSizes", sentence);
      answers.MobilePostgresTableScans = refused(
        "databaseTableScans",
        sentence,
      );
      await app.run(31);
      assert.deepEqual(shown(...ofDatabase, ...blocked), blocked);
      await untilRead(t, f, "MobilePostgresSizes");
      assert.deepEqual(shown(...ofDatabase, ...blocked), blocked, "reading");

      // Its metrics are not read from the database: they stay.
      lose();
      await app.run(31);
      assert.deepEqual(shown(...INSIGHT_VALUES, "transportError"), [
        "4321",
        "transportError",
      ]);
    } finally {
      await app.close();
    }
  }
});
test("a suspended database's insights do not come back with a lost poll", async (t) => {
  const app = await openInsights(t);
  const { answers, lose, shown, notices } = app;
  const page = answers.MobilePostgresLifecycle;
  const blocked = ["connectionState.suspended", "blocked.suspended"];
  try {
    // The page learns it, and no insight can be read after that.
    answers.MobilePostgresLifecycle = () => ({
      database: {
        ...page().database,
        status: "suspended",
        suspended: "suspended",
      },
    });
    lose();
    await app.run(31);
    assert.deepEqual(shown("public.orders", ...blocked), blocked);
    // One notice, for the capacity that is still shown.
    assert.equal(notices(), 1);
  } finally {
    await app.close();
  }
});
test("a part of the capacity that was never read is missing, not old", async (t) => {
  const answer = {
    disk: oneSample(4321),
    capacity: oneSample(5432),
    connections: null,
  };
  const app = await openInsights(t, {
    MobilePostgresCapacity: () => ({
      data: answer,
      errors: [refusal("connections", "INTERNAL")],
    }),
  });
  const { answers, shown, notices } = app;
  try {
    assert.deepEqual(shown("4321", "state.degraded", "state.stale"), [
      "4321",
      "state.degraded",
    ]);
    assert.equal(notices(), 0);
    await app.run(31);
    assert.equal(notices(), 0, "the rest is new");

    // Nothing was measured: there is no value to call old.
    answers.MobilePostgresCapacity = () => ({
      disk: [],
      capacity: [],
      connections: [],
    });
    await app.run(31);
    answers.MobilePostgresCapacity = lost;
    await app.run(31);
    assert.equal(notices(), 0);
    assert.deepEqual(shown("state.degraded", "state.stale"), [
      "state.degraded",
    ]);
  } finally {
    await app.close();
  }
});
/** One sample of `value` that is `minutes` old, or none for null. */
const sampled = (value, minutes) =>
  minutes === null
    ? []
    : oneSample(value, new Date(Date.now() - minutes * 60_000).toISOString());
test("a store's storage is as old as the last sample of its disk, not as the read", async (t) => {
  const store = datastoreAnswers().MobileKeyValueLifecycle().keyValue;
  // The age of the disk's last sample, and of the other two. The capacity is
  // the plan's: the server dates it at each read.
  let disk;
  let others;
  const app = await openApp(t, {
    changes: {
      ...datastoreAnswers(),
      MobileKeyValueLifecycle: () => ({
        keyValue: { ...store, inMemory: false },
      }),
      MobileKeyValueInsights: () => ({
        disk: sampled(4321, disk),
        diskCapacity: sampled(8642, 0),
        memory: sampled(1234, others),
        connections: sampled(5, others),
      }),
    },
  });
  const line = (state) =>
    `${translate("keyValueInsights.window")} · ${translate(`freshness.${state}`)}`;
  const shown = () => ({
    line: ["notLoaded", "current", "stale"].filter((state) =>
      pageText(app).includes(line(state)),
    ),
    storage: app.f.root.container
      .queryAll(({ props }) =>
        props.accessibilityLabel?.startsWith(
          translate("keyValueInsights.storage"),
        ),
      )
      .map(({ props }) => props.accessibilityLabel.split(", ").at(-1)),
    used: pageText(app).includes("4,321 / 8,642 (50.0%)"),
    unmeasured: pageText(app).includes("— / 8,642"),
  });
  const stale = translate("freshness.stale");
  const measured = { used: true, unmeasured: false };
  const samples = translate("metrics.samples", { points: 1 });
  try {
    await app.push("keyValue");
    for (const [about, ages, expected] of [
      ["fresh", [0, 0], { line: ["current"], storage: [samples], ...measured }],
      ["all old", [20, 20], { line: ["stale"], storage: [stale], ...measured }],
      // The line is about the card, which has newer numbers.
      [
        "disk old",
        [20, 0],
        { line: ["current"], storage: [stale], ...measured },
      ],
      [
        "never measured",
        [null, null],
        {
          line: ["notLoaded"],
          storage: [translate("metrics.noData")],
          used: false,
          unmeasured: true,
        },
      ],
    ]) {
      [disk, others] = ages;
      await app.run(31);
      assert.deepEqual(shown(), expected, about);
    }

    // Suspended within the hour, it has the same old samples.
    [disk, others] = [20, 20];
    app.answers.MobileKeyValueLifecycle = () => ({
      keyValue: {
        ...store,
        inMemory: false,
        status: "suspended",
        suspended: "suspended",
      },
    });
    await app.run(31);
    const old = { line: ["stale"], storage: [stale], ...measured };
    assert.deepEqual(shown(), old, "suspended");
  } finally {
    await app.close();
  }
});
test("a database's capacity is as old as the last sample of its disk, and partial without one", async (t) => {
  let disk = 0;
  let connections = 0;
  const measured = () => ({
    disk: sampled(4321, disk),
    capacity: sampled(8642, 0),
    connections: sampled(1234, connections),
  });
  const app = await openInsights(t, { MobilePostgresCapacity: measured });
  const { f, answers, shown } = app;
  /** What the section says between its heading and its first row. */
  const state = () => {
    const text = treeText(f.root);
    const title = text.indexOf(translate("postgresInsights.title"));
    const from = text.indexOf(translate("postgresInsights.capacity"), title);
    const to = text.indexOf(translate("postgresInsights.logicalSize"), from);
    return text
      .slice(from, to)
      .replace(translate("postgresInsights.capacity"), "")
      .trim();
  };
  const [lastSample] = translate("metrics.lastSample", { time: "|" }).split(
    "|",
  );
  const values = () => shown("4321", "8642", "1234", lastSample);
  try {
    for (const [about, ages, label, expected] of [
      ["fresh", [0, 0], "current", ["4321", "8642", "1234"]],
      ["all old", [20, 20], "stale", ["4321", "8642", lastSample]],
      ["disk old", [20, 0], "stale", ["4321", "8642", "1234"]],
      // The connections say their own age.
      ["connections old", [0, 20], "current", ["4321", "8642", lastSample]],
      ["no disk", [null, 0], "degraded", ["8642", "1234"]],
      ["never measured", [null, null], "degraded", ["8642"]],
    ]) {
      [disk, connections] = ages;
      await app.run(31);
      const copy = translate(`postgresInsights.state.${label}`);
      assert.equal(state(), copy, about);
      assert.deepEqual(values(), expected, about);
      await untilRead(t, f, "MobilePostgresCapacity");
      assert.equal(state(), copy, `${about}, reading`);
      await app.answer();
    }

    // The capacity was read, and could not be read again.
    answers.MobilePostgresCapacity = lost;
    await app.run(31);
    assert.deepEqual(values(), ["8642"]);
    const old = ["postgresInsights.state.stale", "metrics.refreshError"];
    assert.equal(state(), old.map((key) => translate(key)).join(" "));
  } finally {
    await app.close();
  }
});
test("the Key Value card is not current on values that could not be read again", async (t) => {
  const list = LISTS.find(({ read }) => read === "MobileKeyValueInsights");
  const measured = () => {
    const now = new Date().toISOString();
    return {
      disk: oneSample(1, now),
      diskCapacity: oneSample(2, now),
      memory: oneSample(3, now),
      connections: oneSample(4, now),
    };
  };
  const app = await openList(t, { ...list, answer: measured });
  const { f, answers } = app;
  const says = (state) =>
    treeText(f.root)
      .replace(/\s+/g, " ")
      .includes(
        `${translate("keyValueInsights.window")} · ${translate(`freshness.${state}`)}`,
      );
  try {
    assert.equal(says("current"), true, treeText(f.root));
    answers[list.read] = lost;
    await app.run(31);
    assert.equal(says("stale"), true, treeText(f.root));
    await untilRead(t, f, list.read);
    assert.equal(says("stale"), true, "reading");
    answers[list.read] = measured;
    await app.answer();
    assert.equal(says("current"), true);
  } finally {
    await app.close();
  }
});
test("a suspended Key Value store asks to be resumed once its last hour holds no sample, and only then", async (t) => {
  const store = datastoreAnswers().MobileKeyValueLifecycle().keyValue;
  for (const inMemory of [true, false]) {
    let measured = [];
    const answers = {
      MobileKeyValueLifecycle: () => ({ keyValue: { ...store, inMemory } }),
      // The capacity is the plan's: the server dates it at each read.
      MobileKeyValueInsights: () => ({
        disk: inMemory ? [] : measured,
        diskCapacity: inMemory ? [] : oneSample(5432),
        memory: measured,
        connections: measured,
      }),
    };
    const turns = (status, suspended) => () => ({
      keyValue: { ...store, inMemory, status, suspended },
    });
    const app = await openApp(t, {
      changes: { ...datastoreAnswers(), ...answers },
    });
    /** Which of these the card says, and how often it asks to be resumed. */
    const says = () => {
      const text = pageText(app);
      const has = (key) => text.includes(translate(key));
      return {
        window: has("keyValueInsights.window"),
        waiting: has("freshness.notLoaded"),
        noData: has("metrics.noData"),
        failed: has("metrics.error"),
        resume: text.split(translate("keyValueInsights.suspended")).length - 1,
      };
    };
    const rows = () =>
      app.f.root.container
        .queryAll((node) => node.props.accessibilityLabel)
        .map((node) => node.props.accessibilityLabel)
        .filter((label) =>
          ["memory", "connections"].some((row) =>
            label.startsWith(translate(`keyValueInsights.${row}`)),
          ),
        );
    const nothing = {
      window: true,
      waiting: false,
      noData: false,
      failed: false,
      resume: 0,
    };
    const unmeasured = { ...nothing, waiting: true, noData: true };
    const resume = { ...nothing, window: false, resume: 1 };
    const about = (state) => `${state}, inMemory ${inMemory}`;
    try {
      await app.push("keyValue");
      await app.run(1);
      assert.deepEqual(says(), unmeasured, about("new"));

      measured = oneSample(4321);
      await app.run(31);
      assert.deepEqual(says(), nothing, about("running"));

      app.answers.MobileKeyValueLifecycle = turns("suspended", "suspended");
      await app.run(300);
      assert.match(pageText(app), /4,321/);
      assert.equal(says().resume, 0, about("suspended for five minutes"));
      assert.equal(says().noData, false, about("suspended for five minutes"));

      measured = [];
      for (world.locale of inMemory ? Object.keys(translations) : ["en"]) {
        await app.run(31);
        assert.deepEqual(says(), resume, about(world.locale));
        // Each row is a stop of its own, which says why it has no value.
        assert.deepEqual(
          rows().map((row) =>
            row.endsWith(`, ${translate("keyValueInsights.suspended")}`),
          ),
          [true, true],
          about(world.locale),
        );
      }
      world.locale = "en";

      app.answers.MobileKeyValueInsights = lost;
      await app.run(31);
      assert.deepEqual(says(), { ...resume, failed: true }, about("lost"));

      app.answers.MobileKeyValueInsights = answers.MobileKeyValueInsights;
      app.answers.MobileKeyValueLifecycle = turns(
        "config_restart",
        "not_suspended",
      );
      await app.run(31);
      assert.deepEqual(says(), unmeasured, about("resumed"));
    } finally {
      await app.close();
    }
  }
});
test("a suspended Key Value store whose samples could not be read is not said to have none", async (t) => {
  const page = datastoreAnswers().MobileKeyValueLifecycle().keyValue;
  const none = { disk: [], diskCapacity: [], memory: [], connections: [] };
  for (const [about, unreadable] of [
    ["no answer", lost],
    [
      "one metric failed",
      () => ({
        data: { ...none, memory: null },
        errors: [refusal("memory", "INTERNAL")],
      }),
    ],
  ]) {
    const app = await openApp(t, {
      changes: {
        ...datastoreAnswers(),
        MobileKeyValueLifecycle: () => ({
          keyValue: { ...page, status: "suspended", suspended: "suspended" },
        }),
        MobileKeyValueInsights: unreadable,
      },
    });
    const has = (key) => pageText(app).includes(translate(key));
    try {
      await app.push("keyValue");
      await app.run(1);
      assert.ok(has("metrics.error"), about);
      assert.ok(!has("keyValueInsights.suspended"), about);
      app.answers.MobileKeyValueInsights = () => none;
      await app.run(31);
      assert.ok(has("keyValueInsights.suspended"), about);
    } finally {
      await app.close();
    }
  }
});
