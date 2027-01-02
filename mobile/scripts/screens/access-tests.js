// Access checks: membership, the grants of the open workspace, and the polls that check them again.
const {
  world,
  FALKENSTEIN,
  accessData,
  accessTitle,
  announcements,
  appState,
  assertLogsKept,
  button,
  capabilityData,
  connection,
  everyGrant,
  fixture,
  grantsWith,
  healthyAnswers,
  inboxData,
  inputs,
  leaveAndReturn,
  lost,
  modals,
  notificationBadges,
  notificationReceived,
  openApp,
  openComposer,
  openLayout,
  openLogs,
  operations,
  pendingReads,
  pushResponse,
  refusal,
  refuse,
  replyNotification,
  restartOption,
  restricted,
  retryButton,
  routes,
  serviceRow,
  storage,
  styleOf,
  taskInput,
  translate,
  treeText,
  unconfirmed,
  workspaceData,
} = require("./harness");
const {
  enableMockTimers,
  evenWaits,
  test,
  unevenWaits,
} = require("../harness");
const assert = require("node:assert/strict");
const React = require("react");
const { ServerError } = require("@apollo/client/errors");
const { print } = require("graphql");
const {
  useCapabilities,
} = require("../../src/features/capabilities/capabilities-provider");
const {
  AccessBoundary,
} = require("../../src/features/capabilities/access-required-screen");
const { dataBoundary } = require("../../src/common/apollo/data-boundary");
const { MobileResourceStatusDocument } = require("../../src/generated-graphql");
const {
  SafeActionPanel,
} = require("../../src/components/safe-action/safe-action-panel");
const { LogSession } = require("../../src/features/logs/log-session");
const { LogViewer } = require("../../src/features/logs/log-viewer");
const { useLogSession } = require("../../src/features/logs/use-log-session");

test("mounted recovery serializes membership and distinguishes outage from denial", async () => {
  const f = await fixture();
  const { client, requests, reply } = f;
  try {
    assert.equal(f.observed.access.allows("can_view"), false);
    await assert.rejects(
      client.query({
        query: MobileResourceStatusDocument,
        variables: { ownerId: "tea-a" },
        fetchPolicy: "no-cache",
      }),
      /not currently verified/,
    );
    await reply("MobileWorkspaces", workspaceData());
    assert.equal(f.observed.access.allows("can_view"), false);
    const initial = await reply("MobileViewerCapabilities", capabilityData());
    assert.equal(initial.operation.variables.fresh, true);
    assert.equal(f.observed.access.allows("can_operate"), true);
    const realNow = Date.now;
    try {
      const expiredAt = realNow() + 30_000;
      Date.now = () => expiredAt;
      // Dispatch checks time even before React's expiry timer renders.
      assert.equal(f.observed.access.allows("can_view"), false);
      assert.equal(f.observed.access.shows("can_operate"), true);
      await assert.rejects(
        client.query({
          query: MobileResourceStatusDocument,
          variables: { ownerId: "tea-a" },
          fetchPolicy: "no-cache",
        }),
        /not currently verified/,
      );
    } finally {
      Date.now = realNow;
    }
    await appState("background");
    assert.equal(f.observed.access.allows("can_operate"), false);
    assert.equal(f.observed.access.shows("can_operate"), true);
    await appState("active");
    assert.equal(f.observed.access.allows("can_operate"), false);
    assert.deepEqual(
      requests.map(({ operation }) => operation.operationName),
      ["MobileWorkspaceAccess"],
    );
    await assert.rejects(
      client.query({
        query: MobileResourceStatusDocument,
        variables: { ownerId: "tea-a" },
        fetchPolicy: "no-cache",
      }),
      /not currently verified/,
    );
    const foreground = await reply(
      "MobileWorkspaceAccess",
      { ...workspaceData(), viewerCapabilities: null },
      [refusal("viewerCapabilities", "INTERNAL")],
    );
    assert.equal(foreground.operation.variables.ownerId, "tea-a");
    assert.match(print(foreground.operation.query), /fresh: true/);
    assert.equal(requests.length, 0);
    assert.equal(f.observed.access.allows("can_operate"), false);
    assert.equal(f.observed.access.shows("can_operate"), true);
    assert.equal(f.observed.access.state.status, "unavailable");
    assert.deepEqual(announcements, []);
    await appState("background");
    await appState("active");
    await reply("MobileWorkspaceAccess", accessData("denied"));
    assert.equal(f.observed.access.denied("can_operate"), true);
    assert.equal(f.observed.access.shows("can_operate"), false);
    assert.deepEqual(announcements, [translate("access.changed")]);
    assert.deepEqual(routes, ["/"]);
    assert.ok(dataBoundary.getGeneration() > 0);
    await appState("background");
    await appState("active");
    await reply("MobileWorkspaceAccess", accessData(undefined, []));
    assert.equal(f.observed.workspace.selected, null);
    assert.equal(f.observed.workspace.status, "empty");
    assert.equal(f.observed.access.allows("can_view"), false);
    assert.equal(storage.has("bex.mobile.workspace.test-session"), false);
    assert.equal(requests.length, 0);
  } finally {
    await f.close();
  }
});
test("mounted logs and confirmation stop at recovery, reject late stream data, and never replay", async () => {
  let sends = 0;
  const streams = [];
  const session = new LogSession({
    history: async () => ({
      logs: [
        {
          id: "line-a",
          message: "private log contents",
          timestamp: "2026-09-07T12:00:00Z",
          labels: [],
        },
      ],
      hasMore: false,
    }),
    subscribe: async (_, callbacks, signal) => {
      const stream = { callbacks, signal, closed: false };
      streams.push(stream);
      return {
        close: () => {
          stream.closed = true;
        },
      };
    },
  });
  const options = [
    restartOption(async () => {
      sends++;
      return { status: "success" };
    }),
  ];
  const f = await fixture(({ access }) =>
    React.createElement(
      React.Fragment,
      null,
      access.allows("can_view_logs")
        ? React.createElement(LogViewer, { resource: "srv-a", session })
        : null,
      React.createElement(SafeActionPanel, { options }),
    ),
  );
  try {
    await f.reply("MobileWorkspaces", workspaceData());
    await f.reply("MobileViewerCapabilities", capabilityData());
    assert.ok(treeText(f.root).includes("private log contents"));
    const oldStream = streams[0];
    await React.act(async () => button(f.root, "Restart").props.onPress());
    const oldConfirm = button(f.root, translate("safeActions.confirm")).props
      .onPress;
    await connection("offline", "background");
    assert.equal(oldStream.closed, true);
    assert.equal(oldStream.signal.aborted, true);
    assert.deepEqual(session.snapshot().lines, []);
    assert.equal(
      f.root.container.queryAll((node) => node.type === "Modal").length,
      0,
    );
    assert.ok(treeText(f.root).includes(translate("access.offline")));
    await React.act(async () => oldConfirm());
    assert.equal(sends, 0);
    await connection("online", "active");
    assert.deepEqual(
      f.requests.map((item) => item.operation.operationName),
      ["MobileWorkspaceAccess"],
    );
    await f.reply("MobileWorkspaceAccess", accessData());
    assert.equal(sends, 0);
    assert.ok(treeText(f.root).includes("private log contents"));
    await React.act(async () => {
      void f.observed.access.retry();
    });
    await f.reply("MobileWorkspaceAccess", accessData("unavailable"));
    assert.equal(f.observed.access.shows("can_operate"), true);
    assert.equal(f.observed.access.allows("can_operate"), false);
    assert.deepEqual(announcements, []);
    assert.ok(treeText(f.root).includes(translate("access.unavailable")));
    await React.act(async () => {
      void f.observed.access.retry();
    });
    await f.reply("MobileWorkspaceAccess", accessData("denied"));
    assert.deepEqual(announcements, [translate("access.changed")]);
    await React.act(async () =>
      oldStream.callbacks.onLine({
        id: "late",
        message: "late private data",
        timestamp: "2026-09-07T12:00:01Z",
        labels: [],
      }),
    );
    assert.deepEqual(session.snapshot().lines, []);
    assert.ok(!treeText(f.root).includes("private log contents"));
    assert.ok(!treeText(f.root).includes("late private data"));
    assert.deepEqual(routes, ["/"]);
    assert.equal(sends, 0);
  } finally {
    await f.close();
  }
});
test("creation controls explain a denied operational grant even when creation is allowed", async () => {
  let sends = 0;
  const option = {
    ...restartOption(async () => {
      sends++;
    }),
    definition: { id: "rollback-service", targetKind: "service" },
    label: "Rollback",
  };
  const f = await fixture(() =>
    React.createElement(SafeActionPanel, { options: [option] }),
  );
  try {
    await f.reply("MobileWorkspaces", workspaceData());
    const data = capabilityData();
    data.viewerCapabilities.grants.find(
      (grant) => grant.action === "can_operate",
    ).outcome = "denied";
    await f.reply("MobileViewerCapabilities", data);
    assert.ok(treeText(f.root).includes(translate("access.cannotOpen")));
    assert.equal(button(f.root, "Rollback").props.disabled, true);
    await React.act(async () => button(f.root, "Rollback").props.onPress());
    assert.equal(sends, 0);
    assert.equal(
      f.root.container.queryAll((node) => node.type === "Modal").length,
      0,
    );
  } finally {
    await f.close();
  }
});
test("workspace switch and identity reset invalidate a mounted confirmation callback", async () => {
  for (const boundary of ["workspace", "identity"]) {
    let sends = 0;
    const f = await fixture(() =>
      React.createElement(SafeActionPanel, {
        options: [
          restartOption(async () => {
            sends++;
            return { status: "success" };
          }),
        ],
      }),
    );
    try {
      await f.reply("MobileWorkspaces", workspaceData(["tea-a", "tea-b"]));
      await f.reply("MobileViewerCapabilities", capabilityData());
      await React.act(async () => button(f.root, "Restart").props.onPress());
      const obsolete = button(f.root, translate("safeActions.confirm")).props
        .onPress;
      if (boundary === "workspace") {
        await React.act(async () =>
          f.observed.workspace.switchWorkspace("tea-b"),
        );
        await f.reply("MobileViewerCapabilities", capabilityData());
      } else {
        await React.act(async () => dataBoundary.reset(null));
      }
      assert.equal(
        f.root.container.queryAll((node) => node.type === "Modal").length,
        0,
      );
      await React.act(async () => obsolete());
      assert.equal(sends, 0, boundary);
    } finally {
      await f.close();
    }
  }
});
test("foreground retries failed startup membership before any protected request", async () => {
  const f = await fixture();
  try {
    const startup = f.requests.shift();
    assert.equal(startup.operation.operationName, "MobileWorkspaces");
    await React.act(async () =>
      startup.observer.error(new Error("offline during startup")),
    );
    assert.equal(f.observed.workspace.status, "error");
    assert.equal(f.observed.access.allows("can_view"), false);
    await appState("background");
    await appState("active");
    await f.reply("MobileWorkspaces", workspaceData());
    assert.equal(f.requests[0].operation.variables.fresh, true);
    await f.reply("MobileViewerCapabilities", capabilityData());
    assert.equal(f.observed.workspace.status, "ready");
    assert.equal(f.observed.access.allows("can_view"), true);
  } finally {
    await f.close();
  }
});
test("a network that reports online after the workspaces arrive opens the app once", async (t) => {
  // React only logs an effect that renders without end; make it a failure.
  t.mock.method(console, "error", (message) => {
    throw new Error(String(message));
  });
  const f = await fixture(undefined, false, [], "checking");
  const recheck = async () => {
    assert.deepEqual(
      f.requests.map(({ operation }) => operation.operationName),
      ["MobileWorkspaceAccess"],
    );
    await f.reply("MobileWorkspaceAccess", accessData());
    assert.equal(f.requests.length, 0);
    assert.equal(f.observed.access.allows("can_view"), true);
  };
  try {
    await f.reply("MobileWorkspaces", workspaceData());
    assert.equal(f.observed.workspace.status, "ready");
    assert.equal(f.requests.length, 0);
    await connection("online");
    await recheck();
    await connection("offline");
    assert.equal(f.requests.length, 0);
    await connection("online");
    await recheck();
    await appState("background");
    await appState("active");
    await recheck();
  } finally {
    await f.close();
  }
});
test("identity reset aborts an actual Apollo request and rejects its late protected payload", async () => {
  const f = await fixture();
  try {
    await f.reply("MobileWorkspaces", workspaceData());
    await f.reply("MobileViewerCapabilities", capabilityData());
    const result = f.client
      .query({
        query: MobileResourceStatusDocument,
        variables: { ownerId: "tea-a" },
        fetchPolicy: "network-only",
      })
      .then(
        (value) => value.data,
        () => null,
      );
    const request = f.requests.shift();
    assert.equal(request.operation.operationName, "MobileResourceStatus");
    const signal = request.operation.getContext().fetchOptions.signal;
    assert.equal(signal.aborted, false);
    await React.act(async () => dataBoundary.reset(null));
    assert.equal(signal.aborted, true);
    await React.act(async () => {
      request.observer.next({
        data: {
          projects: [],
          services: [],
          databases: [],
          keyValues: [],
        },
      });
      request.observer.complete();
    });
    assert.equal(await result, null);
    assert.equal(
      f.client.cache.readQuery({
        query: MobileResourceStatusDocument,
        variables: { ownerId: "tea-a" },
      }),
      null,
    );
    assert.equal(f.observed.access.allows("can_view"), false);
  } finally {
    await f.close();
  }
});
test("a newer boundary supersedes an access upgrade waiting for reset handlers", async () => {
  const f = await fixture();
  const finishes = [];
  let removeHandler = () => {};
  try {
    await f.reply("MobileWorkspaces", workspaceData());
    await f.reply("MobileViewerCapabilities", capabilityData("denied"));
    removeHandler = dataBoundary.registerResetHandler(
      () => new Promise((resolve) => finishes.push(resolve)),
    );
    await appState("background");
    await appState("active");
    await f.reply("MobileWorkspaceAccess", accessData());
    assert.equal(finishes.length, 1);
    let newerReset;
    await React.act(async () => {
      newerReset = dataBoundary.reset("tea-a");
    });
    assert.equal(finishes.length, 2);
    await React.act(async () => {
      finishes.forEach((finish) => finish());
      await newerReset;
    });
    assert.equal(f.observed.access.allows("can_operate"), false);
    assert.deepEqual(routes, []);
    assert.deepEqual(announcements, []);
  } finally {
    removeHandler();
    finishes.forEach((finish) => finish());
    await f.close();
  }
});
test("membership removal requires explicit selection from verified remaining workspaces", async () => {
  const f = await fixture();
  try {
    await f.reply("MobileWorkspaces", workspaceData(["tea-a", "tea-b"]));
    await f.reply("MobileViewerCapabilities", capabilityData());
    await appState("background");
    await appState("active");
    await f.reply("MobileWorkspaceAccess", accessData(undefined, ["tea-b"]));
    assert.equal(f.observed.workspace.status, "choose");
    assert.equal(f.observed.workspace.selected, null);
    assert.deepEqual(
      f.observed.workspace.workspaces.map((workspace) => workspace.id),
      ["tea-b"],
    );
    assert.equal(f.requests.length, 0);
    await React.act(async () => f.observed.workspace.switchWorkspace("tea-b"));
    assert.equal(f.observed.access.allows("can_view"), false);
    const request = await f.reply("MobileViewerCapabilities", capabilityData());
    assert.equal(request.operation.variables.ownerId, "tea-b");
    assert.equal(f.observed.workspace.selected.id, "tea-b");
    assert.equal(f.observed.access.allows("can_view"), true);
  } finally {
    await f.close();
  }
});
test("a removal with a page open says which workspace is gone, over the list and a way to log out", async () => {
  let signOuts = 0;
  world.auth = { signOut: async () => (signOuts += 1) };
  const named = (ids) => ({
    workspaces: workspaceData(ids).workspaces.map((row) => ({
      ...row,
      name: { "tea-a": "acme-production", "tea-b": "Side project" }[row.id],
    })),
  });
  const answers = {
    ...healthyAnswers(),
    MobileWorkspaces: () => named(["tea-a", "tea-b"]),
    MobileServiceSupervision: () => serviceRow({ displayName: "Open page" }),
  };
  const app = await openLayout(answers);
  const returnWith = async (ids) => {
    answers.MobileWorkspaceAccess = () => ({
      ...named(ids),
      ...everyGrant(),
    });
    await appState("background");
    await appState("active");
    await app.answer();
  };
  const sentence = () =>
    translate("workspace.lost", { name: "acme-production" });
  const row = () => button(app.root, "Side project, Admin · Free");
  try {
    await app.link("/services/srv-a");
    await app.answer();
    assert.match(app.text(), /Open page/);

    await returnWith(["tea-b"]);
    assert.doesNotMatch(app.text(), /Open page/);
    assert.equal(app.selected(), undefined);
    assert.match(
      app.text(),
      /Choose workspace .*This account no longer has access to acme-production\. .*Side project/,
    );
    await React.act(async () => button(app.root, "Log out").props.onPress());
    assert.equal(signOuts, 1);

    // Let in again before the choice: the list has it, and nothing is said.
    await returnWith(["tea-a", "tea-b"]);
    assert.ok(row());
    assert.ok(!app.text().includes(sentence()));
    assert.ok(app.text().includes(translate("workspace.choose")));

    await React.act(async () => row().props.onPress());
    await app.answer();
    assert.equal(app.selected(), "tea-b");
    assert.match(app.text(), /Tabs/);
    assert.ok(!app.text().includes(translate("workspace.choose")));
  } finally {
    await app.close();
  }
});
/** Opens tea-a of two workspaces, then returns to the app. */
async function returning() {
  const f = await fixture();
  await f.reply("MobileWorkspaces", workspaceData(["tea-a", "tea-b"]));
  await f.reply("MobileViewerCapabilities", capabilityData());
  await appState("background");
  await appState("active");
  return f;
}
const both = (outcome) => accessData(outcome, ["tea-a", "tea-b"]);
test("switching workspace during a combined read discards its answer", async () => {
  const f = await returning();
  try {
    const late = f.requests.shift();
    assert.equal(late.operation.operationName, "MobileWorkspaceAccess");
    await React.act(async () => f.observed.workspace.switchWorkspace("tea-b"));
    await React.act(async () => {
      late.observer.next({ data: both() });
      late.observer.complete();
    });
    assert.equal(f.observed.workspace.selected.id, "tea-b");
    assert.equal(f.observed.access.allows("can_view"), false);
    const own = await f.reply("MobileViewerCapabilities", capabilityData());
    assert.equal(own.operation.variables.ownerId, "tea-b");
    assert.equal(f.observed.access.allows("can_view"), true);
  } finally {
    await f.close();
  }
});
test("access is handed out once, for its own workspace and data boundary", async () => {
  const f = await fixture();
  const read = async () => {
    await React.act(async () => void f.observed.workspace.retry());
    await f.reply("MobileWorkspaceAccess", both());
  };
  const take = (id) => f.observed.workspace.takeAccess(id);
  try {
    await f.reply("MobileWorkspaces", workspaceData(["tea-a", "tea-b"]));
    await f.reply("MobileViewerCapabilities", capabilityData());
    await read();
    assert.equal(take("tea-a").workspaceId, "tea-a");
    assert.equal(take("tea-a"), null);
    await read();
    assert.equal(take("tea-b"), null);
    await read();
    await React.act(async () => dataBoundary.reset("tea-a"));
    assert.equal(take("tea-a"), null);
  } finally {
    await f.close();
  }
});
test("a grant asked for before the app was left does not count as the check of the return", async (t) => {
  t.mock.timers.enable({ apis: ["Date"], now: 1_800_000_000_000 });
  const f = await fixture(undefined, false, [
    ["bex.mobile.workspace.test-session", "tea-a"],
  ]);
  try {
    t.mock.timers.setTime(1_800_000_001_000);
    await appState("background");
    t.mock.timers.setTime(1_800_000_002_000);
    await appState("active");
    assert.equal(f.requests.length, 1, "the read under way is shared");
    await f.reply("MobileWorkspaceAccess", both());
    assert.equal(f.observed.workspace.selected.id, "tea-a");
    assert.equal(f.observed.access.allows("can_view"), false);
    const asked = await f.reply(
      "MobileViewerCapabilities",
      capabilityData("denied"),
    );
    assert.equal(asked.operation.variables.fresh, true);
    assert.equal(f.observed.access.denied("can_view"), true);
  } finally {
    await f.close();
  }
});
test("an unanswered access check keeps the workspaces and is not a denial", async () => {
  for (const code of ["TWO_FACTOR_REQUIRED", "AUTHZ_UNAVAILABLE"]) {
    const f = await returning();
    try {
      await f.reply(
        "MobileWorkspaceAccess",
        { ...both(), viewerCapabilities: null },
        [refusal("viewerCapabilities", code)],
      );
      assert.equal(f.observed.workspace.status, "ready");
      assert.equal(f.observed.workspace.selected.id, "tea-a");
      assert.equal(f.observed.access.state.status, "unavailable");
      assert.equal(f.observed.access.denied("can_view"), false);
      assert.equal(f.observed.access.allows("can_view"), false);
      assert.equal(f.requests.length, 0);
    } finally {
      await f.close();
    }
  }
});
test("a workspace list with an error is not a lost membership", async () => {
  const f = await returning();
  try {
    await f.reply(
      "MobileWorkspaceAccess",
      { ...capabilityData(), workspaces: null },
      [refusal("workspaces", "INTERNAL")],
    );
    assert.equal(f.observed.workspace.status, "ready");
    assert.equal(f.observed.workspace.selected.id, "tea-a");
    assert.equal(f.observed.access.state.status, "unavailable");
    assert.equal(f.observed.access.allows("can_view"), false);
  } finally {
    await f.close();
  }
});
test("the running poll reads capabilities only", async (t) => {
  enableMockTimers(t, { apis: ["Date", "setInterval", "setTimeout"] });
  const f = await fixture();
  try {
    await f.reply("MobileWorkspaces", workspaceData());
    await f.reply("MobileViewerCapabilities", capabilityData());
    await React.act(async () => t.mock.timers.tick(25_000));
    const poll = await f.reply("MobileViewerCapabilities", capabilityData());
    assert.equal(poll.operation.variables.fresh, false);
    assert.equal(f.requests.length, 0);
    // Pulling the workspace list to refresh leaves the poll its own question.
    await React.act(async () => void f.observed.workspace.retry());
    await f.reply("MobileWorkspaceAccess", accessData());
    await React.act(async () => t.mock.timers.tick(25_000));
    await f.reply("MobileViewerCapabilities", capabilityData());
    assert.equal(f.observed.access.allows("can_view"), true);
  } finally {
    await f.close();
  }
});
test("equal-grant polling preserves mounted logs and confirmation until actual expiry", async (t) => {
  enableMockTimers(t, {
    apis: ["Date", "setTimeout", "setInterval"],
    now: 1_800_000_000_000,
  });
  let histories = 0;
  let closes = 0;
  const session = new LogSession({
    history: async () => {
      histories++;
      return { logs: [], hasMore: false };
    },
    subscribe: async () => ({
      close: () => {
        closes++;
      },
    }),
  });
  const options = [restartOption(async () => ({ status: "success" }))];
  const f = await fixture(({ access }) =>
    React.createElement(
      React.Fragment,
      null,
      access.allows("can_view_logs")
        ? React.createElement(LogViewer, { resource: "srv-a", session })
        : null,
      React.createElement(SafeActionPanel, { options }),
    ),
  );
  try {
    await f.reply("MobileWorkspaces", workspaceData());
    await f.reply("MobileViewerCapabilities", capabilityData());
    await React.act(async () => button(f.root, "Restart").props.onPress());
    assert.equal(histories, 1);
    await React.act(async () => t.mock.timers.tick(25_000));
    assert.equal(f.observed.access.allows("can_operate"), true);
    assert.equal(
      f.root.container.queryAll((node) => node.type === "Modal").length,
      1,
    );
    assert.equal(closes, 0);
    await f.reply("MobileViewerCapabilities", capabilityData());
    assert.equal(histories, 1);
    assert.equal(closes, 0);
    assert.equal(
      f.root.container.queryAll((node) => node.type === "Modal").length,
      1,
    );
    await React.act(async () => t.mock.timers.tick(25_000));
    assert.equal(f.requests.length, 1);
    await React.act(async () => t.mock.timers.tick(5_000));
    assert.equal(f.observed.access.allows("can_view"), false);
    assert.equal(f.observed.access.shows("can_operate"), true);
    assert.equal(closes, 1);
    assert.equal(
      f.root.container.queryAll((node) => node.type === "Modal").length,
      0,
    );
    await f.reply("MobileViewerCapabilities", capabilityData());
    assert.equal(histories, 2);
    assert.equal(
      f.root.container.queryAll((node) => node.type === "Modal").length,
      0,
    );
  } finally {
    await f.close();
    t.mock.timers.reset();
  }
});
test("a Billing member reads no events, deploys, cron runs or metrics, and still sees the service (w9/m621)", async () => {
  const {
    ServiceDetailScreen,
  } = require("../../src/features/services/service-detail-screen");
  const {
    PostgresInsightsCard,
  } = require("../../src/features/postgres/postgres-insights-card");
  const {
    KeyValueInsightsCard,
  } = require("../../src/features/keyvalue/keyvalue-insights-card");
  const activityReads = [
    "MobileDeployHistory",
    "MobileServiceEvents",
    "MobileCronRuns",
    "MobileMetricSnapshot",
    "MobilePostgresCapacity",
    "MobileKeyValueInsights",
  ];
  // Billing and Viewer on Render: neither reads logs or operates; only
  // Billing reads billing details, and only Viewer reads activity.
  const grants = (canViewActivity, canViewBilling) => ({
    viewerCapabilities: {
      fresh: true,
      grants: [
        ["can_view", "allowed"],
        ["can_view_activity", canViewActivity],
        ["can_view_logs", "denied"],
        ["can_operate", "denied"],
        ["can_create", "denied"],
        ["can_view_billing", canViewBilling],
      ].map(([action, outcome]) => ({ action, outcome, reason: null })),
    },
  });
  const screen = () =>
    React.createElement(
      React.Fragment,
      null,
      React.createElement(ServiceDetailScreen, { serviceId: "srv-a" }),
      React.createElement(PostgresInsightsCard, { databaseId: "dpg-a" }),
      React.createElement(KeyValueInsightsCard, {
        resourceId: "red-a",
        status: "available",
        suspended: "not_suspended",
      }),
    );
  const mount = async (role) => {
    const f = await fixture();
    await f.reply("MobileWorkspaces", workspaceData());
    await f.reply(
      "MobileViewerCapabilities",
      role === "billing"
        ? grants("denied", "allowed")
        : grants("allowed", "denied"),
    );
    await f.update(screen);
    const sent = f.requests.map((r) => r.operation.operationName);
    // A cron job's run history mounts once the service has loaded.
    await replyNotification(f, "MobileServiceSupervision", {
      service: {
        __typename: "Service",
        id: "srv-a",
        ownerId: "tea-a",
        name: "nightly-report",
        displayName: "Nightly report",
        type: "cron_job",
        runtime: "image",
        phase: "running",
        suspended: "not_suspended",
        replicas: 1,
        runningInstances: 1,
        runningPlan: "starter",
        revision: "rev-1",
        dataCenter: FALKENSTEIN,
        latestDeployId: "dep-a",
        updatedAt: "2026-11-24T00:00:00Z",
      },
    });
    sent.push(...f.requests.map((r) => r.operation.operationName));
    return { f, sent };
  };

  const billing = await mount("billing");
  try {
    assert.deepEqual(
      billing.sent.filter((name) => activityReads.includes(name)),
      [],
    );
    // The database's own reads stay: reachability, sizes and tables.
    assert.ok(billing.sent.includes("MobilePostgresSizes"));
    assert.ok(billing.sent.includes("MobilePostgresTableScans"));
    const text = treeText(billing.f.root);
    assert.ok(text.includes("Nightly report"), text);
    assert.ok(text.includes(translate("service.overview")), text);
    assert.ok(text.includes(translate("keyValueInsights.connectionHealth")));
    assert.ok(text.includes(translate("postgresInsights.logicalSize")));
    for (const hidden of [
      "service.loadError",
      "service.partialError",
      "activity.timelineTitle",
      "metrics.title",
      "cron.title",
      "postgresInsights.diskUsed",
      "keyValueInsights.storage",
    ]) {
      assert.equal(text.includes(translate(hidden)), false, hidden);
    }
  } finally {
    await billing.f.close();
  }

  // Every other role, down to a Viewer, holds can_view_activity.
  const viewer = await mount("viewer");
  try {
    for (const name of activityReads) {
      assert.ok(viewer.sent.includes(name), `${name}: ${viewer.sent}`);
    }
  } finally {
    await viewer.f.close();
  }
});
test("a screen whose access was lost closes after the check, and reads nothing before it", async () => {
  const { f, reads, session } = await openLogs();
  try {
    const before = reads.histories.length;
    await leaveAndReturn(f);
    await f.reply("MobileWorkspaceAccess", accessData("denied"));
    assert.equal(reads.histories.length, before);
    assert.equal(inputs(f).length, 0);
    assert.deepEqual(session.snapshot().lines, []);
    assert.ok(!treeText(f.root).includes("private line"));
    assert.equal(accessTitle(f), restricted());
    assert.ok(treeText(f.root).includes(translate("access.cannotOpen")));
    assert.deepEqual(announcements, [translate("access.changed")]);
    assert.deepEqual(routes, ["/"]);
  } finally {
    await f.close();
  }
});
test("only a refused check reads as restricted", async () => {
  const f = await fixture(() =>
    React.createElement(AccessBoundary, null, "private page"),
  );
  const shows = (key) => treeText(f.root).includes(translate(key));
  try {
    await f.reply("MobileWorkspaces", workspaceData());
    // Opened while the server is down.
    await refuse(f, "MobileViewerCapabilities", new Error("502"));
    assert.equal(accessTitle(f), unconfirmed());
    assert.ok(shows("access.unavailable"));
    assert.ok(
      styleOf(retryButton(f)).marginTop > 0,
      "clear of the text above it",
    );
    await React.act(async () => retryButton(f).props.onPress());
    await f.reply("MobileWorkspaceAccess", accessData("denied"));
    assert.equal(accessTitle(f), restricted());
    assert.ok(shows("access.cannotOpen"));
    assert.equal(retryButton(f), undefined);

    // The refusal is asked for again, and may have ended.
    await leaveAndReturn(f);
    assert.equal(accessTitle(f), unconfirmed());
    assert.ok(shows("access.checking"));
    await connection("offline");
    assert.equal(accessTitle(f), unconfirmed());
    assert.ok(shows("access.offline"));
    assert.ok(!treeText(f.root).includes("private page"));
  } finally {
    await f.close();
  }
});
test("another workspace does not inherit the open screen", async () => {
  const { f, reads, session } = await openLogs(["tea-a", "tea-b"]);
  try {
    const before = reads.histories.length;
    await React.act(async () => f.observed.workspace.switchWorkspace("tea-b"));
    assert.equal(inputs(f).length, 0);
    assert.deepEqual(session.snapshot().lines, []);
    assert.equal(reads.histories.length, before);
    // Removed from the workspace while the app was away: the same.
    await f.reply("MobileViewerCapabilities", capabilityData());
    assert.equal(inputs(f)[0].props.value, "");
    await leaveAndReturn(f);
    await f.reply("MobileWorkspaceAccess", accessData(undefined, ["tea-a"]));
    assert.equal(f.observed.workspace.status, "choose");
    assert.equal(inputs(f).length, 0);
  } finally {
    await f.close();
  }
});
test("a check that fails covers the screen, and a later one gives it back", async () => {
  const { f, reads } = await openLogs();
  const covered = () =>
    f.root.container.queryAll(
      (node) =>
        node.type === "View" && node.props.accessibilityElementsHidden === true,
    ).length === 1 && accessTitle(f) === unconfirmed();
  const search = () => inputs(f)[0].props;
  try {
    search().onFocus();
    assert.ok(world.focusedField);
    await connection("offline");
    assert.ok(covered(), "offline");
    assert.equal(world.focusedField, null, "nobody sees what is typed");
    assert.equal(search().editable, false);
    assert.ok(treeText(f.root).includes(translate("access.offline")));
    await connection("online");
    const before = reads.histories.length;
    // The first request after a return often fails.
    const membership = f.requests.shift();
    await React.act(async () => membership.observer.error(new Error("lost")));
    assert.equal(f.observed.workspace.status, "ready");
    assert.ok(covered(), "failed");
    assert.ok(treeText(f.root).includes(translate("access.unavailable")));
    await React.act(async () => retryButton(f).props.onPress());
    assert.ok(covered(), "a retry does not flash the screen");
    assert.equal(reads.histories.length, before);
    await f.reply("MobileWorkspaceAccess", accessData());
    assert.ok(!covered());
    assertLogsKept(f);
    assert.notEqual(search().editable, false);
    assert.equal(world.focusedField, null, "only a tap opens the keyboard");
  } finally {
    await f.close();
  }
});
test("a page that is covered leaves the keyboard to a field over it and to another page", async (t) => {
  evenWaits(t);
  const app = await openWork(t);
  const { f } = app;
  const keepsKeyboard = (field) => {
    field.props.onFocus();
    const typing = world.focusedField;
    assert.ok(typing);
    return (message) => {
      assert.equal(world.focusedField, typing, message);
      assert.notEqual(field.props.editable, false, message);
    };
  };
  try {
    // The composer is a modal over the Sessions page.
    const composerKeeps = keepsKeyboard(taskInput(f));
    await app.poll();
    await app.outage(31);
    assert.equal(accessTitle(f), unconfirmed());
    composerKeeps("over a covered page");
    await app.poll();
    await app.say("MobileViewerCapabilities", GRANTED);
    composerKeeps("over an open one");

    // Status is in front, and Sessions alone cannot be confirmed.
    await app.back();
    await app.tab("index");
    const searchKeeps = keepsKeyboard(
      inputs(f).find((field) => field.props.testID === "resource-search"),
    );
    const partly = grantsWith({ can_operate: "unavailable" });
    await app.poll();
    await app.say("MobileViewerCapabilities", { data: partly });
    assert.equal(f.observed.access.allows("can_view"), true);
    assert.equal(f.observed.access.allows("can_operate"), false);
    searchKeeps("before another page");
  } finally {
    await app.close();
  }
});
test("an unchanged access check renders no consumer; the badge updates and access still expires", async (t) => {
  let renders = 0;
  const Consumer = React.memo(() => {
    useCapabilities();
    renders += 1;
    return null;
  });
  const app = await openApp(t, { extra: Consumer });
  const { f } = app;
  try {
    await app.push("logs");
    await app.run(1);
    assert.equal(f.observed.notifications.unread, 0);
    const before = renders;
    app.answers.MobileNotificationInbox = () =>
      inboxData([
        {
          __typename: "PushNotification",
          id: "ntf-unread",
          event: "deploy_failed",
          title: "Deploy failed",
          body: "web",
          deepLink: "/services/srv-a",
          occurredAt: "2026-12-21T00:00:00Z",
          readAt: null,
        },
      ]);
    await app.run(60);
    assert.equal(renders, before);
    assert.equal(f.observed.notifications.unread, 1);
    assert.equal(notificationBadges.at(-1), 1);
    assert.equal(f.observed.notifications.inboxState, "ready");

    // The checks stop being answered: 30 s after the last answer, it is over.
    const checks = () => pendingReads(f, "MobileViewerCapabilities").length;
    while (!checks()) await React.act(async () => t.mock.timers.tick(500));
    await replyNotification(f, "MobileViewerCapabilities", everyGrant());
    await React.act(async () => t.mock.timers.tick(29_500));
    assert.equal(renders, before);
    assert.equal(f.observed.access.allows("can_view_logs"), true);
    await React.act(async () => t.mock.timers.tick(500));
    assert.equal(renders, before + 1);
    assert.equal(f.observed.access.allows("can_view_logs"), false);
    assert.equal(f.observed.access.state.status, "checking");
    await app.answer();
    assert.equal(f.observed.access.allows("can_view_logs"), true);

    // A confirmed loss closes the screen.
    app.answers.MobileViewerCapabilities = () => capabilityData("denied");
    await app.run(26);
    assert.equal(f.observed.access.denied("can_view_logs"), true);
    assert.equal(inputs(f).length, 0);
  } finally {
    await app.close();
  }
});
const accessRefused = (code = "FORBIDDEN", ids) => ({
  data: { ...(ids ? workspaceData(ids) : {}), viewerCapabilities: null },
  errors: [refusal("viewerCapabilities", code)],
});
const ACCESS_READS = ["MobileViewerCapabilities", "MobileWorkspaceAccess"];
/**
 * The whole app with a task typed in the session composer and a live log on
 * top. `poll` goes on to the next access poll, which stays unanswered.
 */
async function openWork(t) {
  const reads = { histories: 0, open: 0 };
  const session = new LogSession({
    history: async () => {
      reads.histories += 1;
      return {
        logs: [
          {
            id: "line-a",
            message: "private line",
            timestamp: "2026-12-21T12:00:00Z",
            labels: [],
          },
        ],
        hasMore: false,
      };
    },
    subscribe: async () => {
      reads.open += 1;
      return { close: () => (reads.open -= 1) };
    },
  });
  const filters = { resource: "srv-a" };
  const app = await openApp(t, {
    extra: () => {
      useLogSession(session, filters);
      return null;
    },
  });
  const { f } = app;
  await openComposer(app);
  await React.act(async () => taskInput(f).props.onChangeText("fix it"));
  await app.push("logs");
  await app.answer();
  assert.equal(session.snapshot().lines.length, 1);
  assert.equal(reads.open, 1);
  const waiting = () =>
    operations(f).filter((name) => ACCESS_READS.includes(name));
  /** Half a second goes by, and no answer to a question about access. */
  const halfSecond = async () => {
    await React.act(async () => t.mock.timers.tick(500));
    for (const request of [...f.requests]) {
      const { operationName: name, variables } = request.operation;
      if (!ACCESS_READS.includes(name))
        await replyNotification(f, name, app.answers[name](variables));
    }
  };
  const say = async (name, answer) => {
    const [request] = pendingReads(f, name);
    assert.ok(request, `Missing ${name}: ${operations(f)}`);
    f.requests.splice(f.requests.indexOf(request), 1);
    await React.act(async () => {
      if (answer instanceof Error) return request.observer.error(answer);
      request.observer.next(answer);
      request.observer.complete();
    });
  };
  return {
    ...app,
    session,
    reads,
    /** The access questions that wait for an answer. */
    waiting,
    poll: async (asks = "MobileViewerCapabilities") => {
      for (let i = 0; !waiting().length; i += 1) {
        assert.ok(i < 60, "the access poll ran");
        await halfSecond();
      }
      assert.deepEqual(waiting(), [asks]);
    },
    halfSecond,
    say,
    /**
     * Every question about access gets `answer` for so many seconds. Says how
     * long each came after the one before it.
     */
    outage: async (seconds, answer = lost()) => {
      const waits = [];
      for (let half = 1, last = 0; half <= seconds * 2; half += 1) {
        await halfSecond();
        const [name] = waiting();
        if (!name) continue;
        await say(name, answer);
        waits.push((half - last) / 2);
        last = half;
      }
      return waits;
    },
  };
}
test("a refused access poll reads the membership, and a workspace that is gone leaves nothing behind", async (t) => {
  const inbox = "bex.notifications.inbox.v1:test-session:tea-a";
  for (const [left, status] of [
    [[], "empty"],
    [["tea-b"], "choose"],
  ]) {
    const app = await openWork(t);
    const { f, session, reads } = app;
    const forget = dataBoundary.registerResetHandler(() =>
      f.client.clearStore(),
    );
    try {
      await React.act(async () => {
        for (const listener of notificationReceived)
          listener(pushResponse("tea-a").notification);
      });
      assert.ok(storage.has(inbox));
      assert.notDeepEqual(f.client.cache.extract(), {});
      const generation = dataBoundary.getGeneration();

      await app.poll();
      await app.say("MobileViewerCapabilities", accessRefused());
      // Closed at once; what is held waits for the membership.
      assert.deepEqual(app.waiting(), ["MobileWorkspaceAccess"]);
      assert.equal(f.observed.access.state.status, "unavailable");
      assert.equal(f.observed.access.allows("can_view"), false);
      assert.equal(reads.open, 0);
      assert.equal(f.observed.workspace.selected.id, "tea-a");
      assert.equal(dataBoundary.getGeneration(), generation);
      assert.equal(taskInput(f).props.value, "fix it");

      await app.say("MobileWorkspaceAccess", accessRefused("FORBIDDEN", left));
      assert.equal(f.observed.workspace.selected, null);
      assert.equal(f.observed.workspace.status, status);
      assert.equal(dataBoundary.getGeneration(), generation + 1);
      assert.deepEqual(f.client.cache.extract(), {});
      assert.deepEqual(session.snapshot().lines, []);
      assert.ok(!storage.has(inbox));
      assert.equal(modals(f), 0);
      assert.deepEqual(app.waiting(), []);
    } finally {
      forget();
      await app.close();
    }
  }
});
test("an access poll that fails for another reason does not read the membership", async (t) => {
  const gateway = new ServerError("Response not successful", {
    response: new Response("", { status: 503 }),
    bodyText: "",
  });
  for (const [answer, status] of [
    // No answer: the one before it counts until it has run out.
    [lost(), "ready"],
    [gateway, "ready"],
    ...[
      "NOT_FOUND",
      "AUTHZ_UNAVAILABLE",
      "WORKSPACE_2FA_REQUIRED",
      "WORKSPACE_GOOGLE_LOGIN_REQUIRED",
      "WORKSPACE_LOGIN_METHOD_REQUIRED",
      "insufficient_token_scope",
    ].map((code) => [accessRefused(code), "unavailable"]),
  ]) {
    const app = await openWork(t);
    const { f, session } = app;
    try {
      const generation = dataBoundary.getGeneration();
      await app.poll();
      await app.say("MobileViewerCapabilities", answer);
      assert.deepEqual(app.waiting(), []);
      assert.equal(f.observed.access.state.status, status);
      assert.equal(f.observed.workspace.selected.id, "tea-a");
      assert.equal(dataBoundary.getGeneration(), generation);
      assert.equal(session.snapshot().lines.length, 1);
      assert.equal(taskInput(f).props.value, "fix it");
    } finally {
      await app.close();
    }
  }
});
const GRANTED = { data: everyGrant() };
test("a check without an answer is asked again soon, and covers the page only once the last answer has run out", async (t) => {
  evenWaits(t);
  const app = await openWork(t);
  const { f, reads } = app;
  const isOpen = () => {
    assert.equal(accessTitle(f), null);
    assert.equal(f.observed.access.allows("can_operate"), true);
    assert.equal(reads.open, 1);
  };
  try {
    const { histories } = reads;
    // Three seconds: nobody sees them.
    await app.poll();
    await app.say("MobileViewerCapabilities", lost());
    isOpen();
    assert.deepEqual(await app.outage(3), [0.5, 1]);
    await app.poll();
    isOpen();
    await app.say("MobileViewerCapabilities", GRANTED);
    isOpen();
    assert.equal(reads.histories, histories, "the live log went on");

    // Longer: open for the 30 seconds of the last answer, and no more.
    await app.poll();
    await app.say("MobileViewerCapabilities", GRANTED);
    await app.poll();
    await app.say("MobileViewerCapabilities", lost());
    assert.deepEqual(await app.outage(4.5), [0.5, 1, 2]);
    isOpen();
    await app.outage(0.5);
    assert.equal(accessTitle(f), unconfirmed());
    assert.ok(treeText(f.root).includes(translate("access.unavailable")));
    assert.equal(f.observed.access.allows("can_view"), false);
    assert.equal(reads.open, 0);

    // The server is back, and so is the page, as it was left.
    await app.poll();
    assert.equal(accessTitle(f), unconfirmed(), "not before the answer");
    await app.say("MobileViewerCapabilities", GRANTED);
    isOpen();
    assert.equal(taskInput(f).props.value, "fix it");
    assert.deepEqual(announcements, [
      `${unconfirmed()}, ${translate("access.unavailable")}`,
    ]);
  } finally {
    await app.close();
  }
});
test("an app that was left in an outage waits for its own check, with the page as it was", async (t) => {
  evenWaits(t);
  const app = await openWork(t);
  const { f } = app;
  try {
    await app.poll();
    await app.say("MobileViewerCapabilities", lost());
    await leaveAndReturn(f);
    // The answer from before runs out meanwhile: that says nothing any more.
    await React.act(async () => t.mock.timers.tick(6_000));
    assert.equal(f.observed.access.state.status, "checking");
    assert.equal(accessTitle(f), null);
    assert.equal(f.observed.access.allows("can_view"), false);
    await app.say("MobileWorkspaceAccess", lost());
    assert.equal(accessTitle(f), unconfirmed());
  } finally {
    await app.close();
  }
});
test("in an outage the page is covered as soon as the phone's clock calls the last answer old", async (t) => {
  evenWaits(t);
  const app = await openWork(t);
  const now = Date.now;
  try {
    await app.poll();
    await app.say("MobileViewerCapabilities", lost());
    Date.now = () => now() + 10_000;
    await app.poll();
    assert.equal(accessTitle(app.f), unconfirmed());
  } finally {
    Date.now = now;
    await app.close();
  }
});
test("a server that stays away is asked about access less and less often, and not by an app nobody uses", async (t) => {
  evenWaits(t);
  const app = await openWork(t);
  const { f } = app;
  const unavailable = () =>
    assert.equal(f.observed.access.state.status, "unavailable");
  try {
    await app.poll();
    await app.say("MobileViewerCapabilities", lost());
    assert.deepEqual(
      await app.outage(180),
      [0.5, 1, 2, 4, 8, 16, 25, 25, 25, 25, 25],
    );
    unavailable();

    // Whoever taps does not wait for the next try.
    await React.act(async () => retryButton(f).props.onPress());
    assert.deepEqual(app.waiting(), ["MobileWorkspaceAccess"]);
    await app.say("MobileWorkspaceAccess", lost());
    unavailable();
    assert.deepEqual(await app.outage(4), [0.5, 1, 2]);

    for (const [leave, back] of [
      [() => appState("background"), () => appState("active")],
      [() => connection("offline"), () => connection("online")],
    ]) {
      await leave();
      assert.deepEqual(await app.outage(120), []);
      await back();
      assert.deepEqual(app.waiting(), ["MobileWorkspaceAccess"]);
      await app.say("MobileWorkspaceAccess", lost());
      unavailable();
      unevenWaits(t);
      const { length } = await app.outage(60);
      assert.ok(length <= 7, `one loop, which asked ${length} times`);
    }
    await app.poll("MobileWorkspaceAccess");
    await app.say("MobileWorkspaceAccess", {
      data: { ...workspaceData(), ...everyGrant() },
    });
    assert.equal(accessTitle(f), null);
    assert.equal(taskInput(f).props.value, "fix it");
  } finally {
    await app.close();
  }
});
test("a permission that the server could not check is asked for again soon", async (t) => {
  evenWaits(t);
  const app = await openWork(t);
  const { f, reads } = app;
  try {
    await app.poll();
    const partly = everyGrant();
    partly.viewerCapabilities.grants.find(
      ({ action }) => action === "can_view_logs",
    ).outcome = "unavailable";
    await app.say("MobileViewerCapabilities", { data: partly });
    // That one is gone at once, and the others stay.
    assert.equal(accessTitle(f), unconfirmed());
    assert.equal(reads.open, 0);
    assert.equal(f.observed.access.allows("can_operate"), true);
    assert.deepEqual(await app.outage(3, { data: partly }), [0.5, 1]);
    // However long it lasts, also with waits as long as chance makes them.
    unevenWaits(t);
    for (let half = 0; half < 360; half += 1) {
      await app.halfSecond();
      assert.equal(f.observed.access.allows("can_operate"), true);
      if (app.waiting().length)
        await app.say("MobileViewerCapabilities", { data: partly });
    }
    await app.poll();
    await app.say("MobileViewerCapabilities", GRANTED);
    assert.equal(accessTitle(f), null);
    assert.equal(reads.open, 1);
  } finally {
    await app.close();
  }
});
test("a refused access poll of someone who is still a member takes nothing away, and asks once", async (t) => {
  const app = await openWork(t);
  const { f } = app;
  const kept = () => {
    assert.equal(f.observed.workspace.selected.id, "tea-a");
    assert.equal(taskInput(f).props.value, "fix it");
    assert.equal(app.session.snapshot().lines.length, 1);
  };
  const refusedPoll = async () => {
    await app.poll();
    await app.say("MobileViewerCapabilities", accessRefused());
    assert.deepEqual(app.waiting(), ["MobileWorkspaceAccess"]);
  };
  const member = { data: { ...workspaceData(), ...everyGrant() } };
  try {
    // The same refusal again, or no answer at all: not asked again at once.
    for (const answer of [accessRefused("FORBIDDEN", ["tea-a"]), lost()]) {
      await refusedPoll();
      await app.say("MobileWorkspaceAccess", answer);
      assert.deepEqual(app.waiting(), []);
      assert.equal(f.observed.access.state.status, "unavailable");
      kept();
    }

    // The membership check brings the access with it.
    await refusedPoll();
    await app.say("MobileWorkspaceAccess", member);
    assert.deepEqual(app.waiting(), []);
    assert.equal(f.observed.access.allows("can_view_logs"), true);
    assert.equal(app.reads.open, 1);
    kept();

    // Unless that was asked before the refusal.
    await app.poll();
    await React.act(async () => void f.observed.workspace.retry());
    await React.act(async () => t.mock.timers.tick(1));
    await app.say("MobileViewerCapabilities", accessRefused());
    await app.say("MobileWorkspaceAccess", member);
    assert.equal(f.observed.access.allows("can_view_logs"), false);
    assert.deepEqual(app.waiting(), ["MobileViewerCapabilities"]);
    assert.equal(
      pendingReads(f, "MobileViewerCapabilities")[0].operation.variables.fresh,
      true,
    );
    await app.say("MobileViewerCapabilities", accessRefused());
    assert.deepEqual(app.waiting(), []);
    assert.equal(f.observed.access.state.status, "unavailable");
    kept();
  } finally {
    await app.close();
  }
});
test("an answer about access runs out after 30 seconds, whatever the phone's clock says", async (t) => {
  for (const offset of [-1, -60_000]) {
    const app = await openWork(t);
    const { f } = app;
    const now = Date.now;
    try {
      await app.poll();
      await app.say("MobileViewerCapabilities", { data: everyGrant() });
      await app.poll();
      assert.equal(f.observed.access.state.status, "ready");
      assert.equal(app.reads.open, 1);
      Date.now = () => now() + offset;
      await React.act(async () => t.mock.timers.tick(5_000));
      assert.equal(f.observed.access.state.status, "checking", `${offset}`);
      assert.equal(app.reads.open, 0);

      await app.say("MobileViewerCapabilities", { data: everyGrant() });
      assert.equal(f.observed.access.state.status, "ready");
      assert.equal(app.reads.open, 1);
    } finally {
      Date.now = now;
      await app.close();
    }
  }
});
