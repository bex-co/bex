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
  lifecycleRows,
  lines,
  lost,
  minuteOf,
  modals,
  openApp,
  openService,
  pendingReads,
  press,
  replyNotification,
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
    status: "running",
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
  const time = (minute) => formatTimestamp(minuteOf(minute), world.locale);
  const { types, reason, branchTransition } = translations.en.events;
  const vocabulary = translations.en.vocabulary;
  const history = translations.en.cron.status;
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
      cronJobRuns: ["running", "unsuccessful", "canceled", "successful"].map(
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
          vocabulary.status.failed,
          time(23),
          reason.replace("%{reason}", vocabulary.reason.non_zero_exit),
        ],
        [ended, vocabulary.status.canceled, time(22)],
        [ended, vocabulary.status.succeeded, time(21)],
        [
          types.branch_deleted,
          time(20),
          branchTransition.replace("%{from}", "feature").replace("%{to}", "—"),
        ],
      ].flat(),
    );
    const outcomes = [vocabulary.status, history].flatMap(Object.values);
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
        [history.running, colorTheme.warning],
        [history.failed, colorTheme.error],
        [history.canceled, colorTheme.mutedForeground],
        [history.successful, colorTheme.success],
        [vocabulary.status.failed, colorTheme.error],
        [vocabulary.status.canceled, colorTheme.mutedForeground],
        [vocabulary.status.succeeded, colorTheme.success],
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
      runCronJob: cronRun(1, "running"),
    });
    await press(f, translate("cron.runNow"));
    await press(f, translate("safeActions.confirm"));
    await app.answer();
    await app.push("logs");
    app.answers.MobileCronRuns = () => ({
      cronJobRuns: [cronRun(1, "running")],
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
