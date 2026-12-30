// What a screen reader finds on a page: the headings that it jumps between, and
// one stop for each metric, with all that its row shows.
const {
  answerAll,
  datastoreAnswers,
  formatTime,
  headings,
  lost,
  metricAnswer,
  oneSample,
  openApp,
  serviceRow,
  sessionRow,
  stops,
  translate,
} = require("./harness");
const { test } = require("../harness");
const assert = require("node:assert/strict");

const words = (...keys) => keys.map((key) => translate(key));

/** Answers all that is asked except `held`, which waits for `app.answer()`. */
async function answerAllBut(app, held) {
  const { requests } = app.f;
  const waiting = [];
  while (requests.length) {
    const next = requests.shift();
    if (next.operation.operationName === held) waiting.push(next);
    else await answerAll([next], app.answers);
  }
  requests.push(...waiting);
}

/** Opens a page over Status. `read` leaves out what Status has. */
async function openPage(t, name, changes, held) {
  const app = await openApp(t, { changes });
  const { container } = app.f.root;
  const under = new Map([headings, stops].map((of) => [of, of(container)]));
  await app.push(name);
  await (held ? answerAllBut(app, held) : app.run(1));
  const read = (of) => of(container).slice(under.get(of).length);
  return { ...app, read, status: under.get(headings) };
}

test("the name of a page and the title of each of its cards are headings", async (t) => {
  const session = { ...sessionRow("acme/web"), title: "Fix it" };
  const pages = {
    service: [
      "Web",
      ...words(
        "service.overview",
        "safeActions.cardTitle",
        "metrics.title",
        "logs.title",
        "activity.timelineTitle",
      ),
    ],
    database: [
      "orders",
      ...words(
        "datastores.overview",
        "postgresInsights.title",
        "postgresInsights.connection",
        "postgresInsights.capacity",
        "postgresInsights.tables",
        "safeActions.cardTitle",
      ),
    ],
    keyValue: [
      "orders",
      ...words(
        "datastores.overview",
        "keyValueInsights.title",
        "safeActions.cardTitle",
      ),
    ],
    session: [
      translate("agentSessions.detail.title"),
      "Fix it",
      translate("agentSessions.detail.overview"),
    ],
  };
  for (const [name, expected] of Object.entries(pages)) {
    const app = await openPage(t, name, {
      ...datastoreAnswers(),
      MobileServiceSupervision: () => serviceRow(),
      MobileAgentSession: () => ({ agentSession: session }),
    });
    try {
      assert.deepEqual(app.status, [
        ...words("status.overview", "resources.ungrouped", "usageGlance.title"),
        "tea-a",
      ]);
      assert.deepEqual(app.read(headings), expected, name);
    } finally {
      await app.close();
    }
  }
});

test("the title of an empty list is a heading", async (t) => {
  const none = { services: [], databases: [], keyValues: [], projects: [] };
  const app = await openApp(t, {
    changes: { MobileResourceStatus: () => none },
  });
  const listed = () => headings(app.f.root.container);
  try {
    const [status, sessions] = words(
      "resources.emptyTitle",
      "agentSessions.emptyTitle",
    );
    assert.ok(listed().includes(status), listed().join("\n"));
    await app.tab("sessions");
    await app.run(1);
    assert.ok(listed().includes(sessions), listed().join("\n"));
  } finally {
    await app.close();
  }
});

test("a metric is one stop, with its value, its samples and its note", async (t) => {
  const step = 120_000;
  /** `count` samples, two minutes apart, the last one `age` ago. */
  const series = (unit, value, count, age = 0) => {
    const [one] = oneSample(value);
    const [sample] = one.values;
    const time = (index) => Date.now() - age - (count - 1 - index) * step;
    return {
      ...one,
      unit,
      values: Array.from({ length: count }, (_, index) => ({
        ...sample,
        time: new Date(time(index)).toISOString(),
      })),
    };
  };
  const bad = { __typename: "MetricValue", time: "bad", value: 1 };
  const partial = (one) => ({ ...one, values: [...one.values, bad] });
  const answers = {
    CPU: () => series("cpu", 0.39, 1),
    MEMORY: () => partial(series("bytes", 90 * 1024 ** 2, 2)),
    BANDWIDTH: () => null,
  };
  const measured = ({ name }) => {
    const one = answers[name]();
    return one instanceof Error
      ? one
      : { metrics: { __typename: "MetricsResult", series: one ? [one] : [] } };
  };
  const app = await openPage(t, "service", {
    MobileServiceSupervision: () => serviceRow(),
    MobileMetricSnapshot: measured,
  });
  /** The stops between the card's window and the title of the next card. */
  const metrics = () => {
    const all = app.read(stops);
    return all.slice(
      all.indexOf(translate("metrics.window")) + 1,
      all.indexOf(translate("logs.title")),
    );
  };
  try {
    assert.deepEqual(metrics(), [
      "CPU, current 0.390 cores, samples in the last hour: 1",
      `Memory, current 90.0 MiB, samples in the last hour: 2, ${translate("metrics.partial")}`,
      `Outbound network, ${translate("metrics.noData")}`,
    ]);

    // One that stopped, one that cannot be read again and one never read.
    const stoppedAt = Date.now();
    answers.CPU = () => series("cpu", 0.39, 3, Date.now() - stoppedAt);
    answers.MEMORY = lost;
    await app.run(330);
    const time = formatTime(new Date(stoppedAt).toISOString());
    assert.deepEqual(metrics(), [
      `CPU, samples in the last hour: 3, ${translate("metrics.lastSample", { time })}`,
      `Memory, current 90.0 MiB, samples in the last hour: 2, ${translate("metrics.refreshError")}`,
      `Outbound network, ${translate("metrics.noData")}`,
    ]);
  } finally {
    await app.close();
  }
});

test("a metric is one stop also while it is read first, and when it cannot be read", async (t) => {
  const all = {
    service: {
      read: "MobileMetricSnapshot",
      rows: {
        "metrics.cpu": "3",
        "metrics.memory": "3",
        "metrics.network": "3",
      },
      measured: () => metricAnswer(3),
    },
    keyValue: {
      read: "MobileKeyValueInsights",
      rows: {
        "keyValueInsights.storage": "3 / 3 (100.0%)",
        "keyValueInsights.memory": "3",
        "keyValueInsights.connections": "3",
      },
      measured: () => datastoreAnswers(oneSample(3)).MobileKeyValueInsights(),
    },
  };
  for (const [name, { read, rows, measured }] of Object.entries(all)) {
    const titles = words(...Object.keys(rows));
    const app = await openPage(
      t,
      name,
      {
        ...datastoreAnswers(),
        MobileServiceSupervision: () => serviceRow(),
        [read]: lost,
      },
      read,
    );
    const metrics = () =>
      app
        .read(stops)
        .filter((said) => titles.some((title) => said.includes(title)));
    try {
      assert.deepEqual(
        metrics(),
        titles.map((metric) => translate("metrics.loading", { metric })),
      );
      await app.answer();
      assert.deepEqual(
        metrics(),
        titles.map((metric) => `${metric}, ${translate("metrics.error")}`),
      );
      app.answers[read] = measured;
      await app.run(60);
      assert.deepEqual(
        metrics(),
        Object.values(rows).map(
          (value, index) =>
            `${titles[index]}, current ${value}, samples in the last hour: 1`,
        ),
      );
    } finally {
      await app.close();
    }
  }
});
