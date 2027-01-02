// Safe actions on an open page: their dialogs, results and refusals.
const {
  world,
  FALKENSTEIN,
  accessData,
  action,
  button,
  capabilityData,
  closeSession,
  confirmAction,
  confirmSession,
  connection,
  datastoreAnswers,
  decisions,
  deployRow,
  disabled,
  fixture,
  formatTime,
  headings,
  itemRow,
  label,
  lifecycleRows,
  lines,
  lost,
  minuteOf,
  mockPollClock,
  modals,
  openApp,
  openComposer,
  openService,
  pendingReads,
  press,
  refuse,
  replyNotification,
  restartOption,
  serviceRow,
  stops,
  taskInput,
  timedOut,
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
  SafeActionPanel,
} = require("../../src/components/safe-action/safe-action-panel");
const {
  ServiceDetailScreen,
} = require("../../src/features/services/service-detail-screen");
const {
  PostgresDetailScreen,
} = require("../../src/features/postgres/postgres-detail-screen");
const {
  KeyValueDetailScreen,
} = require("../../src/features/keyvalue/keyvalue-detail-screen");
const { CombinedGraphQLErrors } = require("@apollo/client/errors");

test("confirmation checks the latest target, submits once, and preserves ambiguous feedback", async () => {
  let sends = 0;
  let finish;
  const run = () => {
    sends++;
    return new Promise((resolve) => {
      finish = resolve;
    });
  };
  let options = [restartOption(run)];
  const content = () => React.createElement(SafeActionPanel, { options });
  const f = await fixture(content);
  try {
    await f.reply("MobileWorkspaces", workspaceData());
    await f.reply("MobileViewerCapabilities", capabilityData());
    await React.act(async () => button(f.root, "Restart").props.onPress());
    const obsolete = button(f.root, translate("safeActions.confirm")).props
      .onPress;
    options = [restartOption(run, "srv-b")];
    await f.update(content);
    assert.equal(
      f.root.container.queryAll((node) => node.type === "Modal").length,
      0,
    );
    await React.act(async () => obsolete());
    assert.equal(sends, 0);
    await React.act(async () => button(f.root, "Restart").props.onPress());
    const confirm = button(f.root, translate("safeActions.confirm")).props
      .onPress;
    await React.act(async () => {
      confirm();
      confirm();
    });
    assert.equal(sends, 1);
    await React.act(async () => finish({ status: "accepted_unverified" }));
    assert.ok(
      treeText(f.root).includes(
        translate("safeActions.feedback.acceptedUnverified"),
      ),
    );
    world.locale = "zh";
    await connection("offline");
    assert.ok(treeText(f.root).includes(translations.zh.access.offline));
    await connection("online");
    await f.reply("MobileWorkspaceAccess", accessData());
    assert.equal(sends, 1);
  } finally {
    await f.close();
  }
});
test("an accepted action closes its dialog, shows progress, and keeps its result through the re-read, also when the session closes before the answer", async () => {
  const f = await openService();
  try {
    await decisions(f);
    await confirmAction(f, "restartService");
    assert.equal(modals(f), 1);
    await closeSession(true);
    await replyNotification(f, "MobileRestartService", {
      restartServer: {
        __typename: "Deploy",
        id: "dep-b",
        serviceId: "srv-a",
        status: "created",
        createdAt: "2026-12-21T00:01:00Z",
      },
    });
    await closeSession(false);
    // Accepted, not yet converged.
    assert.equal(modals(f), 0);
    assert.ok(treeText(f.root).includes(translate("safeActions.accepted")));
    assert.equal(disabled(f, label("suspendService")), true);

    await replyNotification(
      f,
      "MobileServiceSupervision",
      serviceRow({ revision: "rev-2", updatedAt: "2026-12-21T00:01:00Z" }),
    );
    const success = translate("safeActions.feedback.success");
    assert.ok(!treeText(f.root).includes(translate("safeActions.accepted")));
    assert.ok(treeText(f.root).includes(success));
    // The refresh that follows the action is still in flight: the decisions
    // stay on screen and none can run.
    assert.ok(pendingReads(f, "MobileServerActions").length > 0);
    assert.equal(disabled(f, label("restartService")), true);
    await press(f, label("restartService"));
    assert.equal(modals(f), 0);
    await decisions(f);
    assert.ok(treeText(f.root).includes(success));
    assert.equal(disabled(f, label("restartService")), false);
    await press(f, translate("safeActions.dismiss"));
    assert.ok(!treeText(f.root).includes(success));
  } finally {
    await f.close();
  }
});
test("a refused action keeps the server's reason, also when the re-read fails", async () => {
  const reason = "service is suspended; resume it first";
  for (const [name, operation] of [
    ["restartService", "MobileRestartService"],
    ["triggerDeploy", "MobileTriggerDeploy"],
  ]) {
    const f = await openService();
    try {
      await decisions(f);
      await confirmAction(f, name);
      await refuse(f, operation, {
        message: reason,
        extensions: { errorCode: "CONFLICT", code: 409 },
      });
      const shown = () => {
        const text = treeText(f.root);
        return (
          text.includes(translate("safeActions.feedback.conflict")) &&
          text.includes(reason)
        );
      };
      assert.equal(modals(f), 0, name);
      assert.equal(shown(), true, name);
      for (const read of ["MobileServerActions", "MobileDeployActions"])
        while (pendingReads(f, read).length)
          await refuse(f, read, new Error("offline"));
      assert.equal(shown(), true, name);
      // Nobody could check, so nothing is offered and the page says so.
      assert.equal(action(f, label("restartService")), undefined);
      assert.ok(
        treeText(f.root).includes(
          translate("resourceActions.blocked.unavailable"),
        ),
      );
    } finally {
      await f.close();
    }
  }
});
test("only a coded server refusal has a reason to show", () => {
  const { serverReason } = require("../../src/components/safe-action/executor");
  const refusal = (message, extensions) =>
    new CombinedGraphQLErrors({ errors: [{ message, extensions }] });
  assert.equal(
    serverReason(refusal("plan required", { errorCode: "PAYMENT_REQUIRED" })),
    "plan required",
  );
  assert.equal(
    serverReason(
      Object.assign(new Error("local"), {
        cause: refusal("billing hold", { errorCode: "CONFLICT" }),
      }),
    ),
    "billing hold",
  );
  assert.equal(
    serverReason(refusal("internal error", { errorCode: "INTERNAL" })),
    null,
  );
  assert.equal(serverReason(refusal("uncoded", {})), null);
  assert.equal(serverReason(new Error("Network request failed")), null);
});
test("a service suspended elsewhere offers Resume after one poll or a pull to refresh", async (t) => {
  mockPollClock(t);
  const suspended = serviceRow({
    suspended: "suspended",
    phase: "suspended",
  });
  const f = await openService();
  await React.act(async () => t.mock.timers.tick(1));
  try {
    await decisions(f);
    assert.equal(disabled(f, label("resumeService")), true);
    // Pull to refresh reads the decisions with the rest of the page.
    const pull = async () => {
      const [scroll] = f.root.container.queryAll(
        (node) => node.type === "ScrollView",
      );
      await React.act(async () =>
        scroll.props.refreshControl.props.onRefresh(),
      );
    };
    await pull();
    assert.equal(pendingReads(f, "MobileServerActions").length, 1);
    assert.equal(pendingReads(f, "MobileDeployActions").length, 1);
    // The decisions left before the suspension; the service came back after.
    const stale = pendingReads(f, "MobileServerActions")[0];
    await replyNotification(f, "MobileServiceSupervision", suspended);
    assert.ok(
      pendingReads(f, "MobileServerActions").some((r) => r !== stale),
      "a changed service must be asked about again",
    );
    await React.act(async () => {
      stale.observer.next({ data: { serverActions: lifecycleRows(false) } });
      stale.observer.complete();
    });
    f.requests.splice(f.requests.indexOf(stale), 1);
    assert.equal(disabled(f, label("restartService")), true);
    await decisions(f, { suspended: true });
    assert.equal(disabled(f, label("resumeService")), false);
    assert.equal(disabled(f, label("restartService")), true);
    assert.equal(disabled(f, label("suspendService")), true);

    // Resumed elsewhere: the next poll finds it.
    f.requests.length = 0;
    await React.act(async () => t.mock.timers.tick(25_000));
    await replyNotification(f, "MobileViewerCapabilities", capabilityData());
    await React.act(async () => t.mock.timers.tick(5_000));
    assert.ok(pendingReads(f, "MobileServerActions").length > 0);
    assert.ok(pendingReads(f, "MobileDeployActions").length > 0);
  } finally {
    await f.close();
    t.mock.timers.reset();
  }
});
test("the page asks about its own workspace, and never about its service in another one", async () => {
  const f = await openService(["tea-a", "tea-b"]);
  try {
    for (const name of ["MobileServerActions", "MobileDeployActions"])
      assert.equal(
        pendingReads(f, name)[0].operation.variables.ownerId,
        "tea-a",
      );
    await decisions(f);
    assert.ok(action(f, label("restartService")));
    await React.act(async () => f.observed.workspace.switchWorkspace("tea-b"));
    assert.equal(action(f, label("restartService")), undefined);
    await replyNotification(f, "MobileViewerCapabilities", capabilityData());
    assert.ok(treeText(f.root).includes(translate("service.notFoundTitle")));
    assert.deepEqual(pendingReads(f, "MobileServerActions"), []);
  } finally {
    await f.close();
  }
});
test("a datastore action's result survives the options changing under it", async () => {
  for (const kind of [
    {
      id: "dpg-a",
      screen: PostgresDetailScreen,
      idProp: "databaseId",
      read: ["MobilePostgresLifecycle", "database", "Database"],
      decisions: ["MobileDatabaseActions", "databaseActions"],
      suspend: ["MobileSuspendPostgres", "suspendDatabase"],
      resume: "resumeDatabase",
    },
    {
      id: "red-a",
      screen: KeyValueDetailScreen,
      idProp: "keyValueId",
      read: ["MobileKeyValueLifecycle", "keyValue", "KeyValue"],
      decisions: ["MobileKeyValueActions", "keyValueActions"],
      suspend: ["MobileSuspendKeyValue", "suspendKeyValue"],
      resume: "resumeKeyValue",
    },
  ]) {
    const [readName, readField, typename] = kind.read;
    const [decisionsName, decisionsField] = kind.decisions;
    const [suspendName, suspendField] = kind.suspend;
    const store = (changes = {}) => ({
      __typename: typename,
      id: kind.id,
      ownerId: "tea-a",
      name: "orders",
      status: "available",
      suspended: "not_suspended",
      version: "17",
      plan: "starter",
      dataCenter: FALKENSTEIN,
      updatedAt: "2026-12-21T00:00:00Z",
      ...changes,
    });
    const f = await fixture();
    await f.reply("MobileWorkspaces", workspaceData());
    await f.reply("MobileViewerCapabilities", capabilityData());
    await f.update(() =>
      React.createElement(kind.screen, { [kind.idProp]: kind.id }),
    );
    try {
      await replyNotification(f, readName, { [readField]: store() });
      const [asked] = pendingReads(f, decisionsName);
      assert.equal(asked.operation.variables.ownerId, "tea-a");
      await replyNotification(f, decisionsName, {
        [decisionsField]: lifecycleRows(false),
      });
      await confirmAction(f, suspendField);
      const suspended = store({
        suspended: "suspended",
        status: "suspended",
        updatedAt: "2026-12-21T00:01:00Z",
      });
      await replyNotification(f, suspendName, { [suspendField]: suspended });
      assert.equal(modals(f), 0, typename);
      await replyNotification(f, readName, { [readField]: suspended });
      while (pendingReads(f, decisionsName).length)
        await replyNotification(f, decisionsName, {
          [decisionsField]: lifecycleRows(true),
        });
      assert.ok(
        treeText(f.root).includes(translate("safeActions.feedback.success")),
        typename,
      );
      assert.equal(disabled(f, label(kind.resume)), false, typename);
      assert.equal(disabled(f, label(suspendField)), true, typename);
    } finally {
      await f.close();
    }
  }
});
test("a suspended datastore's suspend row says it already is, in every language", async () => {
  for (const [screen, props, read, field, typename, reads, rows, suffix] of [
    [
      PostgresDetailScreen,
      { databaseId: "dpg-a" },
      "MobilePostgresLifecycle",
      "database",
      "Database",
      "MobileDatabaseActions",
      "databaseActions",
      "Database",
    ],
    [
      KeyValueDetailScreen,
      { keyValueId: "red-a" },
      "MobileKeyValueLifecycle",
      "keyValue",
      "KeyValue",
      "MobileKeyValueActions",
      "keyValueActions",
      "KeyValue",
    ],
  ])
    for (const language of Object.keys(translations)) {
      const f = await fixture();
      try {
        world.locale = language;
        await f.reply("MobileWorkspaces", workspaceData());
        await f.reply("MobileViewerCapabilities", capabilityData());
        await f.update(() => React.createElement(screen, props));
        await replyNotification(f, read, {
          [field]: {
            __typename: typename,
            id: Object.values(props)[0],
            ownerId: "tea-a",
            name: "orders",
            status: "suspended",
            suspended: "suspended",
            version: "17",
            plan: "free",
            dataCenter: FALKENSTEIN,
            updatedAt: "2026-12-21T00:00:00Z",
          },
        });
        await replyNotification(f, reads, { [rows]: lifecycleRows(true) });
        assert.equal(disabled(f, label(`suspend${suffix}`)), true);
        // A restart does wait for a resume.
        const [restart, suspend] = ["suspended", "alreadySuspended"].map(
          (reason) => translate(`resourceActions.blocked.${reason}`),
        );
        const said = stops(f.root.container);
        assert.deepEqual(
          said.slice(said.indexOf(translate("safeActions.cardTitle")) + 1),
          [
            ...(typename === "Database"
              ? [label("restartDatabase"), restart]
              : []),
            label(`suspend${suffix}`),
            suspend,
            label(`resume${suffix}`),
          ],
          language,
        );
      } finally {
        await f.close();
      }
    }
});
test("a deploy started elsewhere offers Cancel, and its result outlives the option", async () => {
  const f = await openService(["tea-a"], ["can_view_activity"]);
  const deploy = (id, status) => ({
    __typename: "Deploy",
    id,
    serviceId: "srv-a",
    status,
    trigger: "api",
    image: null,
    rollbackOf: null,
    commitId: null,
    commitMessage: null,
    commitCreatedAt: null,
    createdAt: "2026-12-21T00:00:00Z",
    updatedAt: "2026-12-21T00:00:00Z",
    startedAt: null,
    finishedAt: null,
    preDeployStatus: null,
    failureReason: null,
    buildAvailable: false,
  });
  const history = async (...deploys) =>
    replyNotification(f, "MobileDeployHistory", { deploys });
  try {
    await history(deploy("dep-a", "live"));
    await decisions(f);
    assert.equal(action(f, label("cancelDeploy")), undefined);
    const [scroll] = f.root.container.queryAll(
      (node) => node.type === "ScrollView",
    );
    await React.act(async () => scroll.props.refreshControl.props.onRefresh());
    await decisions(f);
    // Only the history read says it: that alone re-reads the decisions.
    await history(
      deploy("dep-b", "build_in_progress"),
      deploy("dep-a", "live"),
    );
    assert.ok(pendingReads(f, "MobileDeployActions").length > 0);
    await decisions(f, { deploying: true });
    await confirmAction(f, "cancelDeploy");
    await replyNotification(f, "MobileCancelDeploy", {
      cancelDeploy: {
        __typename: "Deploy",
        id: "dep-b",
        serviceId: "srv-a",
        status: "canceled",
        updatedAt: "2026-12-21T00:01:00Z",
        finishedAt: "2026-12-21T00:01:00Z",
      },
    });
    await history(deploy("dep-b", "canceled"), deploy("dep-a", "live"));
    await decisions(f);
    assert.equal(action(f, label("cancelDeploy")), undefined);
    assert.ok(
      treeText(f.root).includes(translate("safeActions.feedback.success")),
    );
  } finally {
    await f.close();
  }
});
test("the rollback and cancel dialogs name the service and the version, and a rollback says that it turns auto-deploy off", async () => {
  const f = await openService(["tea-a"], ["can_view_activity"], {
    autoDeploy: true,
  });
  const time = (minute) => formatTime(minuteOf(minute));
  const dialog = () =>
    f.root.container
      .queryAll((node) => node.type === "Modal")
      .flatMap((modal) => modal.queryAll((node) => node.type === "ScrollView"))
      .flatMap(lines);
  const asks = (name, ...target) => [
    translate("safeActions.title"),
    translate("safeActions.message"),
    label(name),
    "Web",
    ...target,
    `${translate("workspace.current")}: tea-a`,
  ];
  const server = { deploying: true, rollback: true };
  try {
    await replyNotification(f, "MobileDeployHistory", {
      deploys: [
        {
          ...deployRow(30),
          status: "build_in_progress",
          image: "registry.example/web:v3",
        },
        deployRow(20),
        {
          ...deployRow(10),
          status: "deactivated",
          image: "registry.example/web:v1",
          commitId: "0123456789abcdef",
          commitMessage: "Fix the login page\n\nIt was blank.",
        },
      ],
    });
    await decisions(f, server);
    for (world.locale of Object.keys(translations)) {
      await f.update(() =>
        React.createElement(ServiceDetailScreen, { serviceId: "srv-a" }),
      );
      await press(f, label("rollbackDeploy"));
      assert.deepEqual(dialog(), [
        ...asks(
          "rollbackDeploy",
          translate("activity.rollbackTo", { deploy: "dep-10" }),
          "Fix the login page",
          time(10),
        ),
        translate("safeActions.autoDeployOff"),
      ]);
      await press(f, translate("safeActions.cancel"));
      await press(f, label("cancelDeploy"));
      assert.deepEqual(
        dialog(),
        asks("cancelDeploy", "dep-30", "registry.example/web:v3", time(30)),
      );
      await press(f, translate("safeActions.cancel"));
      assert.deepEqual(dialog(), []);
    }

    // Auto-deploy turned off elsewhere, with the dialog open.
    await press(f, label("rollbackDeploy"));
    const [modal] = f.root.container.queryAll((node) => node.type === "Modal");
    assert.deepEqual(headings(modal), [translate("safeActions.title")]);
    const warned = dialog();
    const [page] = f.root.container.queryAll(
      (node) => node.type === "ScrollView",
    );
    await React.act(async () => page.props.refreshControl.props.onRefresh());
    await replyNotification(f, "MobileServiceSupervision", serviceRow());
    await decisions(f, server);
    assert.deepEqual(dialog(), warned.slice(0, -1));
  } finally {
    await f.close();
  }
});
test("an action nobody answers says that it may have been accepted, whatever becomes of access meanwhile", async (t) => {
  const unknown = translate("safeActions.feedback.timeoutUnknown");
  const pending = translate("safeActions.pending");
  const pass = (ms) => React.act(async () => t.mock.timers.tick(ms));
  /** The next access check is due `seconds` after this. */
  const untilCheck = async (app, seconds) => {
    const checks = () => pendingReads(app.f, "MobileViewerCapabilities").length;
    while (!checks()) await pass(500);
    await app.run(25 - seconds);
  };
  for (const [action_, name, open, confirm] of [
    [
      "a new session",
      "MobileCreateAgentSession",
      async (app) => {
        await openComposer(app);
        await React.act(async () =>
          taskInput(app.f).props.onChangeText("fix it"),
        );
      },
      (app) => confirmSession(app.f),
    ],
    [
      "a restart",
      "MobileRestartService",
      async (app) => {
        await app.push("service");
        await app.run(1);
      },
      async ({ f }) => {
        await press(f, translate("safeActions.actions.restartService"));
        await press(f, translate("safeActions.confirm"));
      },
    ],
  ]) {
    // Access expires 5 s after a check that is not answered: during the wait,
    // or after it.
    for (const seconds of [24, 5]) {
      const app = await openApp(t);
      const { f } = app;
      const label = `${action_}, ${seconds} s before the check`;
      try {
        await open(app);
        await untilCheck(app, seconds);
        await confirm(app);
        await pass(19_500);
        assert.ok(action(f, pending), label);
        assert.equal(
          f.observed.access.allows("can_operate"),
          seconds === 24,
          label,
        );
        await pass(1_000);
        assert.equal(action(f, pending), undefined, label);
        assert.ok(treeText(f.root).includes(unknown), label);
        assert.equal(pendingReads(f, name).length, 1, `${label}: sent once`);
      } finally {
        await app.close();
      }
    }
  }
});
test("a page keeps its item and the result of an action when it cannot be read again", async (t) => {
  const timeoutUnknown = translate("safeActions.feedback.timeoutUnknown");
  for (const [page, name, action_, mutation, notice] of [
    [
      "service",
      "MobileServiceSupervision",
      label("restartService"),
      "MobileRestartService",
      "service.partialError",
    ],
    [
      "database",
      "MobilePostgresLifecycle",
      label("suspendDatabase"),
      "MobileSuspendPostgres",
      "datastores.loadError",
    ],
    [
      "keyValue",
      "MobileKeyValueLifecycle",
      label("suspendKeyValue"),
      "MobileSuspendKeyValue",
      "datastores.loadError",
    ],
    [
      "session",
      "MobileAgentSession",
      translate("agentSessions.detail.cancel"),
      "MobileCancelAgentSession",
      "agentSessions.detail.refreshError",
    ],
  ]) {
    const session = itemRow("AgentSession", "ags-a", "tea-a");
    const app = await openApp(t, {
      changes: {
        ...datastoreAnswers(),
        MobileAgentSession: () => ({
          agentSession: { ...session, phase: "running", repo: "acme/web" },
        }),
        [mutation]: timedOut,
      },
    });
    const { f, answers } = app;
    const read = answers[name];
    const ofItem = page === "session" ? "acme/web" : FALKENSTEIN.name;
    const shown = () => ({
      item: treeText(f.root).includes(ofItem),
      result: treeText(f.root).includes(timeoutUnknown),
      notice: treeText(f.root).includes(translate(notice)),
    });
    try {
      await app.push(page);
      await app.run(1);
      await press(f, action_);
      await press(f, translate("safeActions.confirm"));
      await app.answer();
      const answered = { item: true, result: true, notice: false };
      assert.deepEqual(shown(), answered, page);

      answers[name] = lost;
      await app.run(31);
      const failed = { ...answered, notice: true };
      assert.deepEqual(shown(), failed, page);
      await untilRead(t, f, name);
      assert.deepEqual(shown(), failed, `${page}: reading`);
      answers[name] = read;
      await app.answer();
      assert.deepEqual(shown(), answered, page);
    } finally {
      await app.close();
    }
  }
});
