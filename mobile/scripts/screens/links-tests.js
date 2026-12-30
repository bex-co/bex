// Links and the workspace on screen: which page a link, an alert or a button opens.
const {
  world,
  adapters,
  agentSetup,
  appState,
  confirmAction,
  datastoreAnswers,
  disabled,
  grantsWith,
  h,
  healthyAnswers,
  inputs,
  itemRow,
  label,
  lifecycleRows,
  lines,
  lost,
  modals,
  openApp,
  openDrawerLayout,
  openLayout,
  operations,
  plainTabs,
  press,
  serviceRow,
  statusAnswer,
  translate,
  treeText,
  workspaceData,
} = require("./harness");
const { test } = require("../harness");
const assert = require("node:assert/strict");
const React = require("react");
const { gql } = require("@apollo/client");
const { CombinedGraphQLErrors } = require("@apollo/client/errors");
const {
  SessionsListScreen,
} = require("../../src/features/agent-sessions/sessions-list-screen");
const {
  ResourceStatusScreen,
} = require("../../src/features/resources/resource-status-screen");

test("a workspace switch closes an open detail, whether a tap or a link opened it", async () => {
  for (const how of ["tap", "link", "cold link"]) {
    const app = await openLayout(
      {
        ...healthyAnswers(),
        MobileWorkspaces: () => workspaceData(["tea-a", "tea-b"]),
      },
      how === "cold link" ? "/services/srv-a" : undefined,
    );
    try {
      assert.match(app.text(), /Tabs/, how);
      if (app[how]) await app[how]("/services/srv-a");
      await app.answer();
      assert.ok(app.text().includes("Web"), how);

      await app.switchTo("tea-b");
      const asked = await app.answer();
      assert.ok(asked.length > 0, how);
      assert.deepEqual(
        asked.filter(({ variables }) =>
          JSON.stringify(variables).includes("srv-a"),
        ),
        [],
        how,
      );
      assert.equal(app.text().trim(), "Tabs", how);

      // The same link in the new workspace is still followed.
      await app.link("/services/srv-a");
      await app.answer();
      assert.ok(app.text().includes(translate("service.notFoundTitle")), how);
    } finally {
      await app.close();
    }
  }
});
const DETAILS = [
  {
    url: "/services/srv-a",
    typename: "Service",
    read: ["MobileServiceSupervision", "service"],
    title: "service.notFoundTitle",
  },
  {
    url: "/services/srv-a/logs",
    typename: "Service",
    read: ["MobileServiceSupervision", "service"],
    title: "service.notFoundTitle",
  },
  {
    url: "/databases/dpg-a",
    typename: "Database",
    read: ["MobilePostgresLifecycle", "database"],
    title: "datastores.notFoundTitle",
  },
  {
    url: "/key-values/red-a",
    typename: "KeyValue",
    read: ["MobileKeyValueLifecycle", "keyValue"],
    title: "datastores.notFoundTitle",
  },
  {
    url: "/sessions/ags-a",
    typename: "AgentSession",
    read: ["MobileAgentSession", "agentSession"],
    title: "agentSessions.detail.notFoundTitle",
  },
];
test("a link to another workspace's item reads like one to an item that does not exist, and asks nothing else", async () => {
  const historyReads = [];
  const realFetch = globalThis.fetch;
  globalThis.fetch = async (url) => {
    historyReads.push(String(url));
    return new Response(JSON.stringify({ logs: [], hasMore: false }));
  };
  try {
    for (const { url, typename, read, title } of DETAILS) {
      const [name, field] = read;
      const id = url.split("/")[2];
      const refusedWith = (code) =>
        new CombinedGraphQLErrors({
          errors: [{ message: "x", extensions: { errorCode: code } }],
        });
      const shown = new Set();
      for (const answer of [
        { [field]: itemRow(typename, id, "tea-b") },
        { [field]: itemRow(typename, id, null) },
        { [field]: null },
        refusedWith("NOT_FOUND"),
        refusedWith("FORBIDDEN"),
      ]) {
        const app = await openLayout({
          ...healthyAnswers(),
          [name]: () => answer,
        });
        try {
          await app.link(url);
          const asked = await app.answer();
          assert.deepEqual(
            asked.map((operation) => operation.operationName),
            [name],
            url,
          );
          assert.ok(app.text().includes(translate(title)), app.text());
          assert.ok(!app.text().includes("Private item"), url);
          shown.add(app.text());
          assert.deepEqual(
            app.root.container
              .queryAll((node) => node.type === "Pressable")
              .map((node) => node.props.accessibilityLabel),
            [translate("common.backToStatus")],
            url,
          );
        } finally {
          await app.close();
        }
      }
      assert.equal(shown.size, 1, `${url} says which case it is`);
    }
    assert.deepEqual(historyReads, []);
  } finally {
    globalThis.fetch = realFetch;
  }
});
test("a link to an item of the workspace on screen opens it, and offers its actions", async () => {
  const store = { ...itemRow("", "", "tea-a") };
  const answers = {
    ...healthyAnswers(),
    MobileServiceSupervision: () => ({
      service: itemRow("Service", "srv-a", "tea-a"),
    }),
    MobilePostgresLifecycle: () => ({
      database: { ...store, __typename: "Database", id: "dpg-a" },
    }),
    MobileKeyValueLifecycle: () => ({
      keyValue: { ...store, __typename: "KeyValue", id: "red-a" },
    }),
    MobileAgentSession: () => ({
      agentSession: {
        ...itemRow("AgentSession", "ags-a", "tea-a"),
        phase: "running",
      },
    }),
    MobileDatabaseActions: () => ({ databaseActions: lifecycleRows(false) }),
    MobileKeyValueActions: () => ({ keyValueActions: lifecycleRows(false) }),
    MobilePostgresCapacity: () => ({ disk: [], capacity: [], connections: [] }),
    MobilePostgresSizes: () => ({ databaseSizes: null }),
    MobilePostgresTableScans: () => ({ databaseTableScans: [] }),
    MobileKeyValueInsights: () => ({
      disk: [],
      diskCapacity: [],
      memory: [],
      connections: [],
    }),
  };
  for (const [url, offered] of [
    ["/services/srv-a", label("restartService")],
    ["/databases/dpg-a", label("suspendDatabase")],
    ["/key-values/red-a", label("suspendKeyValue")],
    ["/sessions/ags-a", translate("agentSessions.detail.cancel")],
  ]) {
    const app = await openLayout(answers);
    try {
      await app.link(url);
      await app.answer();
      assert.ok(app.text().includes("Private item"), url);
      assert.equal(disabled(app, offered), false, url);
      // Every safe action names the workspace it was prepared in.
      await press(app, offered);
      assert.ok(
        app.text().includes(`${translate("workspace.current")}: tea-a`),
        url,
      );
    } finally {
      await app.close();
    }
  }
});
test("a service opened from its list waits for no owner check, and its logs ask for none", async (t) => {
  const app = await openApp(t);
  try {
    await app.push("service");
    // All of it at once: the list named the owner.
    for (const name of [
      "MobileServiceSupervision",
      "MobileDeployHistory",
      "MobileServiceEvents",
      "MobileMetricSnapshot",
    ])
      assert.ok(operations(app.f).includes(name), name);
  } finally {
    await app.close();
  }

  const realFetch = globalThis.fetch;
  const reads = [];
  globalThis.fetch = async (url) => {
    reads.push(String(url));
    return new Response(JSON.stringify({ logs: [], hasMore: false }));
  };
  const layout = await openLayout(healthyAnswers());
  try {
    await layout.link("/services/srv-a");
    await layout.answer();
    await layout.tap("/services/srv-a/logs");
    assert.deepEqual(await layout.answer(), []);
    assert.ok(inputs(layout).length > 0, "the log view is open");
    await React.act(() => new Promise((resolve) => setTimeout(resolve, 0)));
    assert.match(reads[0], /ownerId=tea-a/);
  } finally {
    await layout.close();
    globalThis.fetch = realFetch;
  }
});
/** Status over one item of each kind, all of them named `name`. */
const statusOf = (name) => {
  const row = (typename, id) => ({
    ...itemRow(typename, id, "tea-a"),
    name,
    displayName: name,
    projectId: null,
  });
  return {
    ...statusAnswer(),
    services: [row("Service", "srv-a")],
    databases: [row("Database", "dpg-a")],
    keyValues: [row("KeyValue", "red-a")],
  };
};
/** The page in front of Status: the two lines at its top. */
const header = ({ root }) =>
  lines(
    root.container.queryAll(({ type }) => type === "SafeAreaView").at(-1),
  ).slice(0, 2);
const ROWS = {
  "/services/srv-a": {
    read: ["MobileServiceSupervision", "service"],
    listed: () => ["orders", translate("vocabulary.serviceType.web_service")],
    unknown: () => [translate("service.title"), translate("resources.service")],
  },
  "/services/srv-a/logs": {
    read: ["MobileServiceSupervision", "service"],
    listed: () => [translate("logs.title"), "orders"],
    unknown: () => [translate("logs.title"), "srv-a"],
  },
  "/databases/dpg-a": {
    read: ["MobilePostgresLifecycle", "database"],
    listed: () => ["orders", "PostgreSQL 17"],
    unknown: () => Array(2).fill(translate("datastores.postgres")),
  },
  "/key-values/red-a": {
    read: ["MobileKeyValueLifecycle", "keyValue"],
    listed: () => ["orders", "Valkey 17"],
    unknown: () => Array(2).fill(translate("datastores.keyValue")),
  },
};
/** The app with Status open, which `status` answers. */
async function openFromStatus(status, changes) {
  world.tabs = () => h(ResourceStatusScreen);
  return openLayout({
    ...healthyAnswers(),
    ...datastoreAnswers(),
    MobileResourceStatus: () => status,
    ...changes,
  });
}
test("a page opened from Status has its row's name and type in the first picture, and the server's after that", async (t) => {
  t.after(() => (world.tabs = plainTabs));
  for (const [url, { read, listed }] of Object.entries(ROWS)) {
    const [name, field] = read;
    const [, , id] = url.split("/");
    const { typename } = DETAILS.find((detail) => detail.url === url);
    for (const renamed of [true, false]) {
      const app = await openFromStatus(statusOf("orders"), {
        [name]: () =>
          renamed ? { [field]: itemRow(typename, id, "tea-a") } : lost(),
      });
      try {
        await app.tap(url);
        assert.deepEqual(header(app), listed(), url);
        await app.answer();
        // Without an answer the row is still the last that is known.
        const now = renamed ? "Private item" : "orders";
        assert.deepEqual(
          header(app),
          listed().map((line) => (line === "orders" ? now : line)),
          url,
        );
      } finally {
        await app.close();
      }
    }
  }
});
test("a page never shows what is stored of another workspace's item, and has general words where nothing is stored", async (t) => {
  const native = adapters["react-native"];
  const { Text } = native;
  t.after(() => (native.Text = Text));
  const drawn = [];
  native.Text = (props) => {
    drawn.push([props.children].flat(Infinity).join(""));
    return Text(props);
  };
  for (const [url, { unknown }] of Object.entries(ROWS)) {
    const [, , id] = url.split("/");
    const { typename, title } = DETAILS.find((detail) => detail.url === url);
    for (const ownerId of ["tea-a", "tea-b", null]) {
      const app = await openLayout(healthyAnswers());
      try {
        const { cache } = world.notificationClient;
        const row = itemRow(typename, id, ownerId);
        if (ownerId)
          cache.writeFragment({
            id: cache.identify(row),
            fragment: gql`fragment Row on ${typename} {
              ownerId name displayName type runtime version
            }`,
            data: row,
          });
        await app.tap(url);
        // In no picture, not only in the last one.
        const own = ownerId === "tea-a";
        assert.equal(drawn.includes("Private item"), own, `${url} ${ownerId}`);
        if (!ownerId) assert.deepEqual(header(app), unknown(), url);
        if (ownerId === "tea-b")
          assert.ok(app.text().includes(translate(title)), url);
      } finally {
        await app.close();
        drawn.length = 0;
      }
    }
  }
});
test("a page opens in front of Settings and the drawer, whether a link or an alert opened it", async () => {
  for (const how of ["link", "tap"]) {
    const app = await openDrawerLayout();
    try {
      // The second time the page is already the one in front.
      for (const id of ["srv-a", "srv-a", "srv-b"]) {
        await app.openSettings();
        await app[how](`/services/${id}`);
        await app.answer();
        assert.equal(app.settings(), false, `${how} ${id}`);
        assert.equal(app.drawer(), false, `${how} ${id}`);
        assert.ok(app.text().includes(`Page of ${id}`), `${how} ${id}`);
      }
      await app.openDrawer();
      assert.ok(app.drawer());
      await app[how]("/services/srv-a");
      await app.answer();
      assert.equal(app.drawer(), false, how);
    } finally {
      await app.close();
    }
  }
});
test("a page that opens closes a confirmation and a session composer, unless one is sending or holds a task", async () => {
  for (const how of ["link", "tap"]) {
    world.tabs = () => h(SessionsListScreen);
    const app = await openDrawerLayout({
      ...datastoreAnswers(),
      MobileAgentSessionCapabilities: agentSetup,
      MobileAgentRepos: () => ({ repos: [] }),
    });
    const task = () => inputs(app).find((node) => node.props.multiline);
    const compose = async () => {
      await app.pressRow(translate("agentSessions.composer.new"));
      await app.answer();
      assert.ok(task());
    };
    try {
      await compose();
      await app[how]("/services/srv-a");
      await app.answer();
      assert.equal(modals(app), 0, how);

      await app.link("/");
      await compose();
      await app.pressRow(translate("agentSessions.composer.repo"));
      await app[how]("/services/srv-a");
      await app.answer();
      assert.equal(modals(app), 2, how);
      const [, list] = app.root.container.queryAll(
        (node) => node.type === "Modal",
      );
      await React.act(async () => list.props.onRequestClose());

      await React.act(async () => task().props.onChangeText("fix the test"));
      await app[how]("/services/srv-a");
      await app.answer();
      assert.ok(app.text().includes("Page of srv-a"), how);
      assert.equal(task()?.props.value, "fix the test", how);
      await app.pressRow(translate("agentSessions.composer.close"));

      await press(app, label("restartService"));
      assert.equal(modals(app), 1);
      await app[how]("/databases/dpg-a");
      await app.answer();
      assert.equal(modals(app), 0, how);

      await app.link("/services/srv-a");
      await app.answer();
      await confirmAction(app, "restartService");
      await app[how]("/databases/dpg-a");
      assert.equal(modals(app), 1, how);
      assert.ok(app.text().includes(translate("safeActions.pending")), how);
    } finally {
      world.tabs = plainTabs;
      await app.close();
    }
  }
});
// --- A link keeps the page behind it (w42-routine/017) ---
test("an action's result is on its page after a link or an alert opened another item before the answer", async () => {
  for (const [path, one, other, name, result] of [
    ["services", "srv-a", "srv-b", "restartService", "success"],
    ["databases", "dpg-a", "dpg-b", "suspendDatabase", "success"],
    ["key-values", "red-a", "red-b", "suspendKeyValue", "success"],
    ["sessions", "ags-a", "ags-b", null, "acceptedUnverified"],
  ]) {
    for (const how of ["link", "tap"]) {
      const sent = [];
      const send = (field) => (variables) => {
        const id = variables.id ?? variables.serviceId;
        sent.push(id);
        return { [field]: item(id) };
      };
      const item = (id) => ({
        ...itemRow("Item", id, "tea-a"),
        displayName: `Page of ${id}`,
        name: `Page of ${id}`,
        repo: `Page of ${id}`,
        serviceId: id,
        ...(sent.includes(id) && {
          revision: "rev-2",
          suspended: "suspended",
          updatedAt: "2026-12-21T00:01:00Z",
        }),
      });
      const app = await openDrawerLayout({
        ...datastoreAnswers(),
        MobileServiceSupervision: ({ id }) => ({
          service: { ...item(id), suspended: "not_suspended" },
        }),
        MobilePostgresLifecycle: ({ id }) => ({ database: item(id) }),
        MobileKeyValueLifecycle: ({ id }) => ({ keyValue: item(id) }),
        MobileAgentSession: ({ id }) => ({ agentSession: item(id) }),
        MobileRestartService: send("restartServer"),
        MobileSuspendPostgres: send("suspendDatabase"),
        MobileSuspendKeyValue: send("suspendKeyValue"),
        MobileCancelAgentSession: send("cancelAgentSession"),
      });
      const about = `${path} ${how}`;
      try {
        await app[how](`/${path}/${one}`);
        await app.answer();
        await press(
          app,
          name ? label(name) : translate("agentSessions.detail.cancel"),
        );
        await press(app, translate("safeActions.confirm"));
        await app[how](`/${path}/${other}`);
        assert.ok(app.text().includes(translate("safeActions.pending")), about);
        assert.equal(modals(app), 1, about);

        await app.answer();
        assert.deepEqual(sent, [one], about);
        assert.equal(modals(app), 0, about);
        assert.ok(app.text().includes(`Page of ${other}`), about);

        await app.back();
        assert.ok(!app.text().includes(`Page of ${other}`), about);
        assert.ok(app.text().includes(`Page of ${one}`), about);
        assert.ok(
          app.text().includes(translate(`safeActions.feedback.${result}`)),
          about,
        );
      } finally {
        await app.close();
      }
    }
  }
});
test("links in a row leave each item once to go back through", async () => {
  const app = await openDrawerLayout();
  try {
    for (const id of ["srv-a", "srv-b", "srv-a", "srv-b", "srv-b", "srv-b"])
      await app.link(`/services/${id}`);
    await app.answer();
    assert.equal(app.pages().length, 2);
    await app.back();
    assert.ok(app.text().includes("Page of srv-a"));
    assert.ok(!app.text().includes("Page of srv-b"));

    // Neither does tapping the alert for the page in front.
    for (let i = 0; i < 3; i += 1) await app.tap("/services/srv-a");
    assert.equal(app.pages().length, 1);
    await app.back();
    assert.match(app.text(), /Tabs/);
  } finally {
    await app.close();
  }
});
test("an alert or a button never moves a page that is open further back", async () => {
  const realFetch = globalThis.fetch;
  globalThis.fetch = async () =>
    new Response(JSON.stringify({ logs: [], hasMore: false }));
  const app = await openDrawerLayout();
  try {
    await app.link("/services/srv-a/logs");
    await app.link("/services/srv-a");
    await app.answer();
    for (const open of [
      () => press(app, translate("logs.open")),
      () => app.tap("/services/srv-a"),
    ]) {
      const before = app.pages();
      await open();
      await app.answer();
      const after = app.pages();
      assert.equal(after.length, before.length + 1);
      assert.deepEqual(after.slice(0, -1), before);
      assert.ok(!before.includes(after.at(-1)));
    }
  } finally {
    await app.close();
    globalThis.fetch = realFetch;
  }
});
test("Back to Status closes the pages behind a link that led nowhere", async () => {
  for (const url of [
    "/services/srv-gone",
    "/services/no-such-kind",
    "/services/srv-a/logs",
  ]) {
    const app = await openDrawerLayout({
      MobileServiceSupervision: ({ id }) =>
        id === "srv-gone" ? { service: null } : serviceRow({ id }),
      MobileViewerCapabilities: () => grantsWith({ can_view_logs: "denied" }),
    });
    try {
      await app.link("/services/srv-b");
      await app.link(url);
      await app.answer();
      assert.equal(app.pages().length, 2, url);
      const button = app.root.container
        .queryAll(
          (node) =>
            node.props.onPress &&
            treeText({ container: node }).trim() ===
              translate("common.backToStatus"),
        )
        .at(-1);
      await React.act(async () => button.props.onPress());
      assert.deepEqual(app.pages(), [], url);
      assert.ok(app.text().trim().endsWith("Tabs"), url);
    } finally {
      await app.close();
    }
  }
});
test("a role change shows Status with no page left over the tabs", async () => {
  let outcomes = {};
  const app = await openDrawerLayout({
    MobileWorkspaceAccess: () => ({
      ...workspaceData(["tea-a", "tea-b"]),
      ...grantsWith(outcomes),
    }),
  });
  try {
    await app.link("/services/srv-a");
    await app.link("/services/srv-b");
    await app.answer();
    assert.equal(app.pages().length, 2);

    outcomes = { can_operate: "denied" };
    await appState("background");
    await appState("active");
    await app.answer();
    assert.deepEqual(app.pages(), []);
    assert.ok(app.text().trim().endsWith("Tabs"));
  } finally {
    await app.close();
  }
});
