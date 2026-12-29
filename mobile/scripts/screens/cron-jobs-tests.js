// Cron jobs: a run started from the phone, and its outcome and history.
const {
  world,
  LISTS,
  action,
  actionRows,
  adapters,
  countdown,
  cronRun,
  deployRows,
  disabled,
  eventRow,
  grantsWith,
  lifecycleRows,
  lines,
  lost,
  minuteOf,
  modals,
  pageText,
  openApp,
  openService,
  pendingReads,
  press,
  replyNotification,
  serviceRow,
  timedOut,
  translate,
  translations,
  treeText,
  unread,
} = require("./harness");
const { test } = require("../harness");
const assert = require("node:assert/strict");
const React = require("react");
const { formatTimestamp } = require("../../src/common/format-util");

test("a cron run started from the phone keeps its result through the re-read", async () => {
  const f = await openService(["tea-a"], ["can_view_activity"], {
    type: "cron_job",
  });
  const rows = (active) => ({
    serverActions: [
      ...lifecycleRows(false),
      ...actionRows({
        cron_run_now: active ? "unavailable" : "",
        cron_cancel_run: active ? "" : "no_active_run",
      }),
    ],
  });
  const run = {
    __typename: "CronJobRun",
    id: "crr-a",
    status: "pending",
    startedAt: "2026-12-21T00:01:00Z",
    finishedAt: null,
  };
  const answer = async (active) => {
    while (pendingReads(f, "MobileServerActions").length)
      await replyNotification(f, "MobileServerActions", rows(active));
    while (pendingReads(f, "MobileDeployActions").length)
      await replyNotification(f, "MobileDeployActions", {
        deployActions: deployRows(),
      });
  };
  const runNow = translate("cron.runNow");
  try {
    await replyNotification(f, "MobileCronRuns", { cronJobRuns: [] });
    await answer(false);
    await press(f, runNow);
    await press(f, translate("safeActions.confirm"));
    await replyNotification(f, "MobileRunCronJob", { runCronJob: run });
    assert.equal(modals(f), 0);
    await replyNotification(f, "MobileCronRuns", { cronJobRuns: [run] });
    assert.equal(disabled(f, runNow), true);
    await answer(true);
    assert.ok(action(f, translate("cron.cancelCurrent")));
    assert.ok(
      treeText(f.root).includes(translate("safeActions.feedback.success")),
    );
  } finally {
    await f.close();
  }
});
test("a cron run's outcome is on its event and has its color, there and in the history", async () => {
  const { StyleSheet } = adapters["react-native"];
  const { colorTheme } = require("../../src/common/theme").themes.light;
  const f = await openService(["tea-a"], ["can_view_activity"], {
    type: "cron_job",
  });
  // Where a run and a deploy each have their own word for "succeeded".
  world.locale = "es";
  const time = (minute) => formatTimestamp(minuteOf(minute), world.locale);
  const { types, branchTransition } = translations.es.events;
  const words = translations.es.cron.status;
  // bex-api sends "" for each text that an event does not have.
  const event = (minute, type, details) => ({
    ...eventRow(minute, type),
    details: {
      __typename: "ServiceEventDetails",
      deployStatus: "",
      status: "",
      failureReason: "",
      reasonCode: "",
      branchFrom: "",
      branchTo: "",
      ...details,
    },
  });
  try {
    await replyNotification(f, "MobileCronRuns", {
      cronJobRuns: ["pending", "unsuccessful", "canceled", "successful"].map(
        (status, number) => cronRun(number, status),
      ),
    });
    await replyNotification(f, "MobileDeployHistory", { deploys: [] });
    await replyNotification(f, "MobileServiceEvents", {
      serviceEvents: [
        event(24, "cron_job_run_started"),
        event(23, "cron_job_run_ended", {
          status: "failed",
          reasonCode: "non_zero_exit",
          exitCode: 7,
        }),
        event(22, "cron_job_run_ended", { status: "canceled" }),
        event(21, "cron_job_run_ended", { status: "succeeded" }),
        event(20, "branch_deleted", { branchFrom: "feature" }),
      ],
    });
    const page = lines(f.root.container);
    const ended = types.cron_job_run_ended;
    assert.deepEqual(
      page.slice(page.indexOf(translate("activity.timelineTitle")) + 1),
      [
        [types.cron_job_run_started, time(24)],
        [
          ended,
          words.failed,
          time(23),
          translate("events.reasons.non_zero_exit", { exitCode: 7 }),
        ],
        [ended, words.canceled, time(22)],
        [ended, words.succeeded, time(21)],
        [
          types.branch_deleted,
          time(20),
          branchTransition.replace("%{from}", "feature").replace("%{to}", "—"),
        ],
      ].flat(),
    );
    const outcomes = Object.values(words);
    assert.deepEqual(
      f.root.container
        .queryAll((node) => node.type === "Text")
        .slice(page.indexOf(translate("cron.title")))
        .map((text) => [
          text.children.join(""),
          StyleSheet.flatten(text.props.style).color,
        ])
        .filter(([text]) => outcomes.includes(text)),
      [
        [words.inProgress, colorTheme.warning],
        [words.failed, colorTheme.error],
        [words.canceled, colorTheme.mutedForeground],
        [words.succeeded, colorTheme.success],
        [words.failed, colorTheme.error],
        [words.canceled, colorTheme.mutedForeground],
        [words.succeeded, colorTheme.success],
      ],
    );
  } finally {
    await f.close();
  }
});
test("a cron run started before leaving still settles and shows its result", async (t) => {
  const app = await openApp(t);
  const { f } = app;
  try {
    await app.push("service");
    await app.run(1);
    // Not in the history yet, so the result is waited for.
    app.answers.MobileRunCronJob = () => ({
      runCronJob: cronRun(1, "pending"),
    });
    await press(f, translate("cron.runNow"));
    await press(f, translate("safeActions.confirm"));
    await app.answer();
    await app.push("logs");
    app.answers.MobileCronRuns = () => ({
      cronJobRuns: [cronRun(1, "pending")],
    });
    await app.run(10);
    await app.back();
    await app.answer();
    assert.ok(
      treeText(f.root).includes(translate("safeActions.feedback.success")),
    );
  } finally {
    await app.close();
  }
});
test("Run now names the run it ends, as long as that one is in progress", async (t) => {
  const app = await openApp(t);
  const { f, answers } = app;
  const runNow = translate("cron.runNow");
  const ends = (number) =>
    treeText(f.root).includes(
      translate("cron.endsRun", { run: `crr-${number}` }),
    );
  const history = (status) => () => ({
    cronJobRuns: [cronRun(2, status), cronRun(1)],
  });
  try {
    answers.MobileCronRuns = history("pending");
    answers.MobileServerActions = () => ({
      serverActions: [
        ...lifecycleRows(false),
        ...actionRows({ cron_run_now: "", cron_cancel_run: "" }),
      ],
    });
    await app.push("service");
    await app.run(1);
    assert.ok(!ends(2), "nothing is asked yet");
    await press(f, runNow);
    assert.ok(ends(2));
    // It ends by itself while the question is open.
    answers.MobileCronRuns = history("successful");
    await app.run(31);
    assert.equal(modals(f), 1);
    assert.ok(!ends(2));
    await press(f, translate("safeActions.cancel"));

    answers.MobileCronRuns = history("pending");
    await app.run(31);
    await press(f, translate("cron.cancelCurrent"));
    assert.equal(modals(f), 1);
    assert.ok(!ends(2), "only Run now says it");
  } finally {
    await app.close();
  }
});
test("what Run now ends stays as it was confirmed until the server has answered", async (t) => {
  const ends = (number) => translate("cron.endsRun", { run: `crr-${number}` });
  const [done, running] = [cronRun(1), cronRun(2, "pending")];
  const started = cronRun(3, "pending");
  for (const [what, opened, confirmed, said] of [
    ["no run", [done], [done], []],
    ["a run", [running, done], [running, done], [ends(2)]],
    ["a run that began while it asked", [done], [running, done], [ends(2)]],
  ]) {
    const app = await openApp(t);
    const { f, answers } = app;
    const warnings = () => {
      const [dialog] = f.root.container.queryAll(
        (node) => node.type === "Modal",
      );
      assert.ok(dialog, `${what}: the question is open`);
      return lines(dialog).filter((text) => [1, 2, 3].map(ends).includes(text));
    };
    try {
      answers.MobileCronRuns = () => ({ cronJobRuns: opened });
      await app.push("service");
      await app.run(25);
      await press(f, translate("cron.runNow"));
      answers.MobileCronRuns = () => ({ cronJobRuns: confirmed });
      await app.run(30);
      assert.deepEqual(warnings(), said, what);
      await press(f, translate("safeActions.confirm"));
      // The server starts the run, and is slow to answer: the page reads it first.
      const [sent] = f.requests.splice(
        f.requests.indexOf(pendingReads(f, "MobileRunCronJob")[0]),
        1,
      );
      answers.MobileCronRuns = () => ({
        cronJobRuns: [started, cronRun(2, "canceled"), done],
      });
      await app.run(10);
      assert.ok(treeText(f.root).includes(started.id), what);
      assert.deepEqual(warnings(), said, what);

      answers.MobileRunCronJob = () => ({ runCronJob: started });
      f.requests.push(sent);
      await app.answer();
      assert.equal(modals(f), 0, what);
      assert.ok(
        treeText(f.root).includes(translate("safeActions.feedback.success")),
        what,
      );
    } finally {
      await app.close();
    }
  }
});
test("a cron job's page speaks of Run now only where the button is", async (t) => {
  const runNow = translate("cron.runNow");
  for (const [who, grants, actions, shown] of [
    ["an Admin", {}, undefined, true],
    [
      "a Viewer",
      { can_operate: "denied", can_create: "denied" },
      undefined,
      false,
    ],
    ["an Admin whose actions cannot be read", {}, lost, false],
  ]) {
    for (const suspended of ["not_suspended", "suspended"]) {
      const app = await openApp(t, {
        changes: {
          MobileViewerCapabilities: () => grantsWith(grants),
          MobileServiceSupervision: () =>
            serviceRow({ type: "cron_job", suspended }),
          ...(actions && { MobileServerActions: actions }),
        },
      });
      const about = `${who}, ${suspended}`;
      try {
        await app.push("service");
        await app.run(1);
        const page = pageText(app);
        assert.ok(
          page.includes("Recent runs and timing from the server."),
          about,
        );
        assert.equal(Boolean(action(app.f, runNow)), shown, about);
        assert.equal(
          page
            .replace(/\s+/g, " ")
            .includes(
              "from the server. Run now replaces any currently active run.",
            ),
          shown,
          about,
        );
        // The reason it cannot run now is for those who could run it.
        assert.equal(
          page.includes(translate("cron.suspended")),
          suspended === "suspended" && !grants.can_operate,
          about,
        );
        if (grants.can_operate) assert.ok(!page.includes(runNow), about);
      } finally {
        await app.close();
      }
    }
  }
});
test("a service's page has one way to its logs, and names only the types it has", async () => {
  for (const [type, types] of [
    ["cron_job", ["app", "build"]],
    ["static_site", ["build"]],
    ["web_service", ["app", "build", "predeploy", "request"]],
  ]) {
    const f = await openService(
      ["tea-a"],
      ["can_view_activity", "can_view_logs", "can_operate"],
      { type },
    );
    try {
      if (type === "cron_job")
        await replyNotification(f, "MobileCronRuns", {
          cronJobRuns: [cronRun(1)],
        });
      const named = f.root.container
        .queryAll((node) => node.type === "Pressable")
        .map((node) => node.props.accessibilityLabel)
        .filter((name) => /\blogs\b/i.test(name));
      assert.deepEqual(named, [translate("logs.open")], type);
      assert.ok(
        lines(f.root.container).includes(
          translate("logs.description", {
            types: types
              .map((name) => translate(`logs.type.${name}`))
              .join(", "),
          }),
        ),
        type,
      );
    } finally {
      await f.close();
    }
  }
});
const CRON_RUNS = LISTS.find(({ field }) => field === "cronJobRuns");
test("a refresh of the cron runs that fails keeps the earlier ones, and is not the refresh an action waits for", async (t) => {
  const app = await openApp(t);
  const { f, answers } = app;
  const runs = countdown(25, 1).map((number) => cronRun(number));
  const history = ({ cursor, limit }) => {
    const start = runs.findIndex((run) => run.id === cursor) + 1;
    return { cronJobRuns: runs.slice(start, start + limit) };
  };
  const shown = () => new Set(treeText(f.root).match(/crr-\d+/g)).size;
  const required = () =>
    treeText(f.root).includes(translate("cron.refreshRequired"));
  try {
    answers.MobileCronRuns = history;
    await app.push("service");
    await app.run(1);
    await press(f, translate("cron.loadMore"));
    await app.answer();
    assert.equal(shown(), 20);

    answers.MobileCronRuns = lost;
    const scroll = f.root.container
      .queryAll((node) => node.props.refreshControl)
      .at(-1);
    await React.act(async () => {
      scroll.props.refreshControl.props.onRefresh();
    });
    await app.answer();
    assert.equal(shown(), 20);
    assert.ok(action(f, translate("cron.loadMore")));
    assert.equal(action(f, translate("cron.runNow")), undefined);

    answers.MobileCronRuns = history;
    await app.run(31);
    answers.MobileRunCronJob = timedOut;
    await press(f, translate("cron.runNow"));
    await press(f, translate("safeActions.confirm"));
    await app.run(10);
    assert.equal(required(), true);
    for (const [answer, still] of [
      [lost, true],
      [() => unread(CRON_RUNS, "INTERNAL"), true],
      [history, false],
    ]) {
      answers.MobileCronRuns = answer;
      await press(f, translate("cron.refresh"));
      await app.answer();
      assert.equal(required(), still);
    }
  } finally {
    await app.close();
  }
});
