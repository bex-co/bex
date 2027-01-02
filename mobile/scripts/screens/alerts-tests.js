// Alerts: the inbox, a tap on an alert, and the push subscriptions of the open workspace.
const {
  world,
  accessData,
  action,
  adapters,
  appState,
  capabilityData,
  closeSession,
  connection,
  fixture,
  followRedirects,
  formatTime,
  headings,
  healthyAnswers,
  heard,
  inboxData,
  notificationBadges,
  notificationReceived,
  notificationTapped,
  openLayout,
  operations,
  press,
  lost,
  pushResponse,
  readyInvite,
  refuse,
  replyNotification,
  retryButton,
  routes,
  sessionClearHooks,
  stops,
  storage,
  styleOf,
  translate,
  translations,
  treeText,
  workspaceData,
} = require("./harness");
const { test } = require("../harness");
const assert = require("node:assert/strict");
const React = require("react");

test("notification cold tap waits for the non-default workspace and access, then opens exactly once", async () => {
  world.initialNotification = pushResponse();
  const f = await fixture(undefined, true, [
    ["bex.mobile.workspace.test-session", "tea-b"],
  ]);
  try {
    assert.deepEqual(routes, []);
    assert.ok(world.initialNotification);
    const asked = await f.reply(
      "MobileWorkspaceAccess",
      accessData(undefined, ["tea-a", "tea-b"]),
    );
    assert.equal(asked.operation.variables.ownerId, "tea-b");
    assert.equal(f.observed.workspace.selected.id, "tea-b");
    assert.deepEqual(routes, ["/services/srv-one"]);
    assert.equal(world.initialNotification, null);
    assert.equal(f.observed.notifications.items.length, 1);
    const inbox = await replyNotification(
      f,
      "MobileNotificationInbox",
      inboxData(),
    );
    assert.equal(inbox.operation.variables.ownerId, "tea-b");
    const mark = await replyNotification(f, "MobileMarkPushNotificationRead", {
      markPushNotificationRead: true,
    });
    assert.equal(mark.operation.variables.ownerId, "tea-b");
    await React.act(async () => {
      for (const listener of notificationTapped) listener(pushResponse());
    });
    assert.deepEqual(routes, ["/services/srv-one"]);
    assert.equal(f.observed.notifications.unread, 0);
  } finally {
    await f.close();
    world.initialNotification = null;
  }
});
test("notification revocation prunes persisted session content and blocks a retained item callback", async () => {
  world.initialNotification = null;
  const f = await fixture(undefined, true);
  try {
    await f.reply("MobileWorkspaces", workspaceData());
    await f.reply("MobileViewerCapabilities", capabilityData());
    await replyNotification(f, "MobileNotificationInbox", inboxData());
    await React.act(async () => {
      for (const listener of notificationReceived)
        listener(
          pushResponse("tea-a", "agent_pr_ready", "/sessions/ags-one")
            .notification,
        );
    });
    assert.equal(f.observed.notifications.unread, 1);
    const oldItem = f.observed.notifications.items[0];
    const oldOpen = f.observed.notifications.open;
    await appState("background");
    await appState("active");
    assert.equal(f.observed.notifications.items.length, 0);
    const denied = accessData();
    for (const grant of denied.viewerCapabilities.grants)
      if (grant.action === "can_operate" || grant.action === "can_create")
        grant.outcome = "denied";
    await f.reply("MobileWorkspaceAccess", denied);
    await replyNotification(f, "MobileNotificationInbox", inboxData());
    assert.equal(f.observed.notifications.items.length, 0);
    assert.equal(notificationBadges.at(-1), 0);
    assert.deepEqual(
      JSON.parse(
        storage.get("bex.notifications.inbox.v1:test-session:tea-a") ?? "[]",
      ),
      [],
    );
    routes.length = 0;
    await React.act(async () => {
      await oldOpen(oldItem);
    });
    assert.deepEqual(routes, []);
  } finally {
    await f.close();
  }
});
test("a delayed receipt and inbox response cannot publish into a switched workspace", async () => {
  world.initialNotification = null;
  const f = await fixture(undefined, true);
  const adapter = adapters["@react-native-async-storage/async-storage"];
  const originalGet = adapter.getItem;
  let release;
  try {
    await f.reply("MobileWorkspaces", workspaceData(["tea-a", "tea-b"]));
    await f.reply("MobileViewerCapabilities", capabilityData());
    const lateInbox = f.requests.shift();
    assert.equal(lateInbox.operation.operationName, "MobileNotificationInbox");
    let started;
    const reading = new Promise((resolve) => {
      started = resolve;
    });
    const delayed = new Promise((resolve) => {
      release = resolve;
    });
    let once = true;
    adapter.getItem = async (key) => {
      if (once && key === "bex.notifications.inbox.v1:test-session:tea-a") {
        once = false;
        started();
        await delayed;
      }
      return originalGet(key);
    };
    await React.act(async () => {
      for (const listener of notificationReceived)
        listener(pushResponse("tea-a").notification);
    });
    await reading;
    await React.act(async () => {
      await f.observed.workspace.switchWorkspace("tea-b");
    });
    await f.reply("MobileViewerCapabilities", capabilityData());
    await replyNotification(f, "MobileNotificationInbox", inboxData());
    await React.act(async () => {
      release();
      lateInbox.observer.next({
        data: inboxData([
          {
            id: "late-a",
            event: "SERVER_FAILED",
            deepLink: "/services/srv-a",
            title: "Old A",
            body: "Old A",
            occurredAt: "2026-09-07T00:00:00Z",
            readAt: null,
          },
        ]),
      });
      lateInbox.observer.complete();
    });
    assert.deepEqual(f.observed.notifications.items, []);
    assert.equal(notificationBadges.at(-1), 0);
    assert.deepEqual(routes, []);
    assert.deepEqual(
      JSON.parse(
        storage.get("bex.notifications.inbox.v1:test-session:tea-a") ?? "[]",
      ),
      [],
    );
  } finally {
    release?.();
    adapter.getItem = originalGet;
    await f.close();
  }
});
test("a workspace's cached inbox is cleared when it is left, and kept while it is open, also through a closed session", async () => {
  world.initialNotification = null;
  const old = "bex.notifications.inbox.v1:test-session:tea-old";
  const a = "bex.notifications.inbox.v1:test-session:tea-a";
  const f = await fixture(undefined, true, [
    [old, "[]"],
    [a, "[]"],
  ]);
  try {
    assert.ok(storage.has(old), "nothing is left before the first selection");
    await f.reply("MobileWorkspaces", workspaceData(["tea-a", "tea-b"]));
    await f.reply("MobileViewerCapabilities", capabilityData());
    await replyNotification(f, "MobileNotificationInbox", inboxData());
    assert.ok(storage.has(a));
    assert.ok(!storage.has(old), "left by an earlier version of the app");
    await closeSession(true);
    assert.ok(storage.has(a));
    await closeSession(false);
    await React.act(async () => f.observed.workspace.switchWorkspace("tea-b"));
    assert.ok(!storage.has(a));
  } finally {
    await f.close();
  }
});
test("foreign-workspace and denied initial taps are terminal without routing details", async () => {
  for (const denied of [false, true]) {
    world.initialNotification = pushResponse(
      denied ? "tea-a" : "tea-b",
      "agent_pr_ready",
      "/sessions/ags-one",
    );
    const f = await fixture(undefined, true);
    try {
      await f.reply("MobileWorkspaces", workspaceData());
      const capabilities = capabilityData();
      if (denied)
        for (const grant of capabilities.viewerCapabilities.grants)
          if (grant.action === "can_operate") grant.outcome = "denied";
      await f.reply("MobileViewerCapabilities", capabilities);
      await replyNotification(f, "MobileNotificationInbox", inboxData());
      assert.deepEqual(routes, []);
      assert.deepEqual(f.observed.notifications.items, []);
      assert.equal(world.initialNotification, null);
    } finally {
      await f.close();
      world.initialNotification = null;
    }
  }
});
test("the native subscription transport sends explicit workspace on list, register, and opt-out", async () => {
  const f = await fixture();
  try {
    await f.reply("MobileWorkspaces", workspaceData(["tea-a", "tea-b"]));
    await f.reply("MobileViewerCapabilities", capabilityData());
    const {
      ApolloNotificationSubscriptionClient,
    } = require("../../src/features/notifications/graphql-client");
    const api = new ApolloNotificationSubscriptionClient(
      f.client,
      "tea-b",
      () => "ja",
    );
    const listing = api.list();
    const listed = await replyNotification(
      f,
      "MobileNotificationDeviceSubscriptions",
      { pushNotificationsAvailable: true, notificationDeviceSubscriptions: [] },
    );
    assert.deepEqual(listed.operation.variables, { ownerId: "tea-b" });
    assert.deepEqual(await listing, { available: true });
    const input = {
      deviceId: "phone-one",
      sessionId: "test-session",
      provider: "expo",
      platform: "ios",
      token: "ExponentPushToken[synthetic]",
    };
    const registering = api.register(input);
    const registered = await replyNotification(
      f,
      "MobileRegisterNotificationDeviceSubscription",
      {
        registerNotificationDeviceSubscription: {
          deviceId: input.deviceId,
          provider: "expo",
          platform: "ios",
          preferenceRef: "pref",
          createdAt: "2026-09-07T00:00:00Z",
          updatedAt: "2026-09-07T00:00:00Z",
          lastRegisteredAt: "2026-09-07T00:00:00Z",
        },
      },
    );
    assert.deepEqual(registered.operation.variables, {
      ...input,
      language: "ja",
      ownerId: "tea-b",
    });
    await registering;
    const unregistering = api.unregister(input.deviceId);
    const unregistered = await replyNotification(
      f,
      "MobileUnregisterNotificationDeviceSubscription",
      { unregisterNotificationDeviceSubscription: true },
    );
    // bex-api finds the workspace this phone is registered in.
    assert.deepEqual(unregistered.operation.variables, {
      deviceId: input.deviceId,
    });
    await unregistering;
  } finally {
    await f.close();
  }
});
test("refresh failure preserves authorized local history and reports recovery instead of empty success", async () => {
  world.initialNotification = null;
  const f = await fixture(undefined, true);
  try {
    await f.reply("MobileWorkspaces", workspaceData());
    await f.reply("MobileViewerCapabilities", capabilityData());
    await replyNotification(f, "MobileNotificationInbox", inboxData());
    await React.act(async () => {
      for (const listener of notificationReceived)
        listener(pushResponse("tea-a").notification);
    });
    await appState("background");
    await appState("active");
    await f.reply("MobileWorkspaceAccess", accessData());
    const request = f.requests.shift();
    assert.equal(request.operation.operationName, "MobileNotificationInbox");
    await React.act(async () => request.observer.error(new Error("offline")));
    assert.equal(f.observed.notifications.inboxState, "error");
    assert.equal(f.observed.notifications.items.length, 1);
    assert.equal(f.observed.notifications.unread, 1);
    assert.equal(notificationBadges.at(-1), 1);
  } finally {
    await f.close();
  }
});
// bex-api lists alerts for every member, with or without push (ADR052 D3c).
test("an empty Alerts list does not say that alerts need push notifications", async () => {
  const {
    NotificationInboxScreen,
  } = require("../../src/features/notifications/notifications-screen");
  const { mobileConfig } = adapters["@/features/auth/config"];
  const words = translations.en.notifications;
  assert.doesNotMatch(words.empty, /push/i);
  world.initialNotification = null;
  for (const [projectId, state, available] of [
    [null, "unconfigured", false],
    ["project", "unavailable", false],
    ["project", "disabled", true],
  ]) {
    mobileConfig.easProjectId = projectId;
    const f = await fixture(
      () => React.createElement(NotificationInboxScreen),
      true,
    );
    try {
      await f.reply("MobileWorkspaces", workspaceData());
      await f.reply("MobileViewerCapabilities", capabilityData());
      await replyNotification(f, "MobileNotificationInbox", inboxData());
      if (projectId)
        await replyNotification(f, "MobileNotificationDeviceSubscriptions", {
          pushNotificationsAvailable: available,
        });
      const text = treeText(f.root);
      assert.ok(text.includes(words.states[state]), `${state}: ${text}`);
      assert.ok(text.includes(words.empty), `${state}: ${text}`);
      assert.deepEqual(
        headings(f.root.container),
        [words.emptyTitle, words.settings, "tea-a"],
        state,
      );
    } finally {
      await f.close();
      mobileConfig.easProjectId = null;
    }
  }
});
test("Alerts says once that it could not be refreshed", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const {
    NotificationInboxScreen,
  } = require("../../src/features/notifications/notifications-screen");
  world.initialNotification = null;
  const f = await fixture(
    () => React.createElement(NotificationInboxScreen),
    true,
  );
  const pull = async () => {
    const [list] = f.root.container.queryAll(
      (node) => node.type === "ScrollView",
    );
    await React.act(async () => list.props.refreshControl.props.onRefresh());
  };
  try {
    await f.reply("MobileWorkspaces", workspaceData());
    await f.reply("MobileViewerCapabilities", capabilityData());
    await replyNotification(f, "MobileNotificationInbox", inboxData());
    assert.deepEqual(await heard(t), []);
    await pull();
    await refuse(f, "MobileNotificationInbox", lost());
    assert.deepEqual(await heard(t), [translate("notifications.inboxError")]);
    assert.deepEqual(await heard(t), []);
  } finally {
    await f.close();
  }
});
// On Android a row that loses a border width shows no content (w42-routine/074).
test("an alert's left edge has a width before and after it is read, here or on another device", async () => {
  const {
    NotificationInboxScreen,
  } = require("../../src/features/notifications/notifications-screen");
  const { StyleSheet } = adapters["react-native"];
  const alerts = ["one", "two", "three"];
  const inbox = (read) =>
    inboxData(
      alerts.map((id) => ({
        id,
        event: "SERVER_FAILED",
        title: `Alert ${id}`,
        body: "",
        deepLink: "/services/srv-one",
        occurredAt: "2026-12-28T00:00:00Z",
        readAt: read.includes(id) ? "2026-12-28T00:01:00Z" : null,
      })),
    );
  world.initialNotification = null;
  const f = await fixture(
    () => React.createElement(NotificationInboxScreen),
    true,
  );
  const withText = (text) =>
    f.root.container.queryAll(
      (node) =>
        node.type === "Pressable" &&
        treeText({ container: node }).includes(text),
    )[0].props;
  const press = (text) => React.act(async () => withText(text).onPress());
  const edges = () =>
    alerts.map((id) => {
      const style = withText(`Alert ${id}`).style({ pressed: false });
      return StyleSheet.flatten(style).borderLeftWidth;
    });
  try {
    await f.reply("MobileWorkspaces", workspaceData());
    await f.reply("MobileViewerCapabilities", capabilityData());
    await replyNotification(f, "MobileNotificationInbox", inbox([]));
    assert.deepEqual(edges(), [3, 3, 3]);
    await press("Alert one");
    assert.deepEqual(edges(), [1, 3, 3]);
    await replyNotification(f, "MobileMarkPushNotificationRead", {
      markPushNotificationRead: true,
    });
    await appState("background");
    await appState("active");
    await f.reply("MobileWorkspaceAccess", accessData());
    await replyNotification(f, "MobileNotificationInbox", inbox(["two"]));
    assert.deepEqual(edges(), [1, 1, 3]);
    await press(translate("notifications.markAllRead"));
    assert.deepEqual(edges(), [1, 1, 1]);
  } finally {
    await f.close();
  }
});
/** The Alerts tab with the inbox read: by default, alerts of two services. */
async function openAlerts(inbox = deployFailures()) {
  const {
    NotificationInboxScreen,
  } = require("../../src/features/notifications/notifications-screen");
  world.initialNotification = null;
  const f = await fixture(
    () => React.createElement(NotificationInboxScreen),
    true,
  );
  await f.reply("MobileWorkspaces", workspaceData());
  await f.reply("MobileViewerCapabilities", capabilityData());
  await replyNotification(f, "MobileNotificationInbox", inbox);
  return f;
}
const deployFailures = (...services) =>
  inboxData(
    ["web", "api", ...services].map((name, index) => ({
      id: name,
      event: "DEPLOY_FAILED",
      title: "Deploy failed",
      body: `${name} deploy failed.`,
      deepLink: "/services/srv-one",
      occurredAt: `2026-12-28T0${index}:00:00Z`,
      readAt: name === "web" ? "2026-12-28T09:00:00Z" : null,
    })),
  );
test("an event this app does not know is an alert in the server's words, and opens its route", async () => {
  const row = (id, event, deepLink) => ({
    id,
    event,
    title: `Title ${id}`,
    body: `Text ${id}`,
    deepLink,
    occurredAt: "2026-12-28T00:00:00Z",
    readAt: null,
  });
  const f = await openAlerts(
    inboxData([
      row("known", "DEPLOY_FAILED", "/services/srv-one"),
      row("newer", "DISK_NEARLY_FULL", "/services/srv-two"),
      row("elsewhere", "DISK_NEARLY_FULL", "/billing/two"),
    ]),
  );
  try {
    const text = treeText(f.root);
    for (const id of ["known", "newer"])
      assert.ok(
        text.includes(`Title ${id}`) && text.includes(`Text ${id}`),
        text,
      );
    assert.ok(!text.includes("elsewhere"), "the app has no such screen");
    routes.length = 0;
    const { items, open } = f.observed.notifications;
    await React.act(async () => open(items.find(({ id }) => id === "newer")));
    assert.deepEqual(routes, ["/services/srv-two"]);
  } finally {
    await f.close();
  }
});
test("a screen reader names an alert by its title, text and time, and says that it is unread", async () => {
  const f = await openAlerts();
  const alerts = () =>
    stops(f.root.container).filter((name) => name.startsWith("Deploy failed"));
  const web = `Deploy failed, web deploy failed., ${formatTime("2026-12-28T00:00:00Z")}`;
  const api = `Deploy failed, api deploy failed., ${formatTime("2026-12-28T01:00:00Z")}`;
  try {
    assert.deepEqual(headings(f.root.container), [
      translate("notifications.recent", { count: 2 }),
      translate("notifications.settings"),
      "tea-a",
    ]);
    assert.deepEqual(alerts(), [`${api}, unread`, web]);
    await React.act(async () => action(f, `${api}, unread`).props.onPress());
    assert.deepEqual(alerts(), [api, web]);
  } finally {
    await f.close();
  }
});
/** How wide Android's own font draws a digit, in font sizes. */
const DIGIT_WIDTH = 0.5615;
test("on Android the number on the Alerts tab fits its badge, also 100 and at the largest text size", async () => {
  const native = adapters["react-native"];
  native.Platform = { OS: "android", select: (values) => values.default };
  native.Animated = {
    Value: class {
      interpolate = () => 1;
      stopAnimation = () => undefined;
    },
    Text: "Text",
    timing: () => ({ start: () => undefined }),
  };
  const library = "expo-router/build/react-navigation";
  // The rest of it loads images.
  adapters["../../elements"] = require(`${library}/elements/Badge`);
  const { TabBarIcon } = require(`${library}/bottom-tabs/views/TabBarIcon`);
  const { ThemeProvider } = require(`${library}/core`);
  const { DefaultTheme } = require(`${library}/native/theming/DefaultTheme`);
  // What Expo Router's own bar hands to each tab's icon.
  const Tabs = ({ screenOptions, children }) =>
    React.Children.toArray(children)
      .filter(({ props }) => props.name === "notifications")
      .map(({ key, props }) =>
        React.createElement(TabBarIcon, {
          key,
          variant: "uikit",
          size: "regular",
          renderIcon: () => null,
          allowFontScaling: screenOptions.tabBarAllowFontScaling,
          badge: props.options.tabBarBadge,
          badgeStyle: screenOptions.tabBarBadgeStyle,
        }),
      );
  adapters["expo-router"].Tabs = Object.assign(Tabs, {
    Screen: () => null,
    Protected: () => null,
  });
  adapters["expo-router/unstable-native-tabs"] = {};
  adapters["@/components/haptic-tab"] = { HapticTab: "HapticTab" };
  adapters["@/components/tab-bar-icon"] = { TabBarIcon: "TabBarIcon" };
  const { default: TabLayout } = require("../../app/(app)/(tabs)/_layout");

  const unread = deployFailures().notificationInbox.at(-1);
  const f = await openAlerts(
    inboxData(
      Array.from({ length: 100 }, (_, id) => ({ ...unread, id: `${id}` })),
    ),
  );
  try {
    await f.update(() =>
      React.createElement(
        ThemeProvider,
        { value: DefaultTheme },
        React.createElement(TabLayout),
      ),
    );
    const [icon] = f.root.container.children;
    const [badge] = icon.queryAll(({ type }) => type === "Text");
    assert.deepEqual(badge.children, ["100"]);
    // Its box stays as it is when the phone's text size changes.
    assert.equal(badge.props.allowFontScaling, false);
    const { fontSize, lineHeight, height, paddingHorizontal } = styleOf(badge);
    const width = 3 * DIGIT_WIDTH * fontSize + 2 * paddingHorizontal;
    assert.ok(width < styleOf(icon).width, `100 is ${width} wide`);
    assert.ok(fontSize < lineHeight && lineHeight < height);
  } finally {
    await f.close();
  }
});
test("a pull on Alerts reads the inbox at once, and first the access only while that is not confirmed", async () => {
  const f = await openAlerts();
  const control = () =>
    f.root.container.queryAll((node) => node.props.refreshControl)[0].props
      .refreshControl.props;
  const pull = () => React.act(async () => control().onRefresh());
  const shows = (text) => treeText(f.root).includes(text);
  const failed = translate("notifications.inboxError");
  try {
    assert.deepEqual(operations(f), []);
    await pull();
    assert.deepEqual(operations(f), ["MobileNotificationInbox"]);
    assert.equal(control().refreshing, true);
    await replyNotification(
      f,
      "MobileNotificationInbox",
      deployFailures("worker"),
    );
    assert.equal(control().refreshing, false);
    assert.ok(shows("worker deploy failed."));

    await pull();
    const lost = f.requests.shift();
    await React.act(async () => lost.observer.error(new Error("offline")));
    assert.equal(control().refreshing, false);
    assert.ok(shows(failed) && shows("worker deploy failed."));
    const again = retryButton(f);
    assert.ok(styleOf(again).marginTop > 0, "clear of the text above it");
    await React.act(async () => again.props.onPress());
    assert.deepEqual(operations(f), ["MobileNotificationInbox"]);
    assert.ok(shows(failed) && shows("worker deploy failed."), "reading");
    await replyNotification(f, "MobileNotificationInbox", deployFailures());
    assert.ok(!shows(failed));

    await connection("offline");
    await pull();
    assert.deepEqual(operations(f), []);
    assert.equal(control().refreshing, false);
    await connection("online");
    const access = f.requests.shift();
    assert.equal(access.operation.operationName, "MobileWorkspaceAccess");
    await React.act(async () => access.observer.error(new Error("offline")));
    await pull();
    assert.deepEqual(operations(f), ["MobileWorkspaceAccess"]);
    assert.equal(control().refreshing, true);
    // It ends with its own question, although the app asks again later.
    const [unanswered] = f.requests.splice(0);
    await React.act(async () =>
      unanswered.observer.error(new Error("offline")),
    );
    assert.equal(control().refreshing, false);
    await pull();
    assert.equal(control().refreshing, true);
    await f.reply("MobileWorkspaceAccess", accessData());
    assert.equal(control().refreshing, false);
    assert.deepEqual(operations(f), ["MobileNotificationInbox"]);
  } finally {
    await f.close();
  }
});
test("logout hides items immediately and a delayed mark-read cannot navigate or resurrect persistence", async () => {
  world.initialNotification = null;
  const f = await fixture(undefined, true);
  const adapter = adapters["@react-native-async-storage/async-storage"];
  const originalSet = adapter.setItem;
  let release;
  try {
    await f.reply("MobileWorkspaces", workspaceData());
    await f.reply("MobileViewerCapabilities", capabilityData());
    await replyNotification(f, "MobileNotificationInbox", inboxData());
    await React.act(async () => {
      for (const listener of notificationReceived)
        listener(pushResponse("tea-a").notification);
    });
    let started;
    const writing = new Promise((resolve) => {
      started = resolve;
    });
    const delayed = new Promise((resolve) => {
      release = resolve;
    });
    adapter.setItem = async (key, value) => {
      if (value.includes('"read":true')) {
        started();
        await delayed;
      }
      await originalSet(key, value);
    };
    let opening;
    await React.act(async () => {
      opening = f.observed.notifications.open(
        f.observed.notifications.items[0],
      );
    });
    await writing;
    let clearing;
    await React.act(async () => {
      clearing = Promise.all(
        [...sessionClearHooks].map((hook) =>
          hook({ accessToken: "synthetic-logout-bearer" }),
        ),
      );
    });
    assert.deepEqual(f.observed.notifications.items, []);
    assert.equal(notificationBadges.at(-1), 0);
    await React.act(async () => {
      release();
      await opening;
    });
    await React.act(async () => {
      await clearing;
    });
    assert.deepEqual(routes, []);
    assert.equal(
      storage.has("bex.notifications.inbox.v1:test-session:tea-a"),
      false,
    );
    assert.equal(notificationBadges.at(-1), 0);
  } finally {
    release?.();
    adapter.setItem = originalSet;
    await f.close();
  }
});
test("a removed tap listener cannot replace the new workspace's pending valid tap", async () => {
  world.initialNotification = null;
  const f = await fixture(undefined, true);
  try {
    await f.reply("MobileWorkspaces", workspaceData(["tea-a", "tea-b"]));
    await f.reply("MobileViewerCapabilities", capabilityData());
    await replyNotification(f, "MobileNotificationInbox", inboxData());
    const oldListener = [...notificationTapped][0];
    await React.act(async () => {
      await f.observed.workspace.switchWorkspace("tea-b");
    });
    const next = pushResponse("tea-b");
    next.notification.request.identifier = "new-workspace-response";
    await React.act(async () => {
      for (const listener of notificationTapped) listener(next);
      oldListener(pushResponse("tea-a"));
    });
    await f.reply("MobileViewerCapabilities", capabilityData());
    assert.deepEqual(routes, ["/services/srv-one"]);
    await replyNotification(f, "MobileNotificationInbox", inboxData());
    await replyNotification(f, "MobileMarkPushNotificationRead", {
      markPushNotificationRead: true,
    });
  } finally {
    await f.close();
  }
});
// --- An alert over a page that a link started the app with (w42-routine/108) ---
/** The app over its real stack: the first link starts it, the others follow. */
async function openAtLink(t, start, ...links) {
  followRedirects();
  const app = await openLayout(
    {
      ...healthyAnswers(),
      MobileMarkPushNotificationRead: () => ({
        markPushNotificationRead: true,
      }),
    },
    start,
    undefined,
    ["index", "invite", "sign-in", "+not-found"],
  );
  t.after(app.close);
  for (const link of links) await app.link(link);
  return {
    ...app,
    /** An alert, by default one of the open session and workspace. */
    tap: async (response = pushResponse("tea-a")) => {
      world.initialNotification = response;
      await React.act(async () => {
        for (const listener of [...notificationTapped]) listener(response);
      });
      await app.answer();
    },
    /** What the invitation screen shows from now on. */
    invite: async (state) => {
      world.inviteState = state;
      await closeSession(false);
    },
  };
}
const answered = [
  readyInvite,
  { status: "terminal", failure: "invalid" },
  { status: "empty" },
  {
    status: "accepted",
    membership: { kind: "workspace", id: "tea-b", name: "Acme" },
    refreshFailed: false,
    alreadyMember: false,
  },
];
const opened = (app) => {
  assert.deepEqual(app.rootScreens(), ["(app)"]);
  assert.equal(app.pages().length, 1);
  assert.equal(world.initialNotification, null, "it does not open again");
};
test("an alert opens its page when a link started the app, over an invitation and over a missing page", async (t) => {
  for (const [link, state] of [
    ...answered.map((state) => ["/invite", state]),
    ["/no-such-page", readyInvite],
  ])
    await t.test(`${link}, ${state.status}`, async (t) => {
      world.inviteState = state;
      const app = await openAtLink(t, link);
      await app.tap();
      opened(app);
    });
});
test("an invitation that waits for its answer keeps the screen, and the alert opens after it", async (t) => {
  const accepting = { status: "accepting", kind: "workspace" };
  const lost = { status: "retryable", kind: "workspace", failure: "transport" };
  for (const [states, leaveKey] of [
    [[accepting, answered.at(-1)], "invite.received.open"],
    [[accepting, answered[1]], "common.backToStatus"],
    [[accepting, lost], "common.backToStatus"],
    [[lost], "common.backToStatus"],
  ])
    await t.test(states.map(({ status }) => status).join(), async (t) => {
      world.inviteState = states[0];
      const app = await openAtLink(t, "/invite");
      await app.tap();
      for (const state of states) {
        await app.invite(state);
        assert.deepEqual(app.rootScreens(), ["invite"], state.status);
      }
      await press(app, translate(leaveKey));
      await app.answer();
      opened(app);
    });
});
test("an alert opens after a sign-in from an invitation, with the sign-in screen still behind it", async (t) => {
  world.auth = { state: { status: "signedOut" } };
  const app = await openAtLink(t, "/sign-in", "/invite");
  assert.deepEqual(app.rootScreens(), ["sign-in", "invite"]);
  await closeSession(false);
  await app.tap();
  opened(app);
});
test("an alert that is not of the open session leaves the invitation where it is", async (t) => {
  const other = pushResponse("tea-a");
  other.notification.request.content.data.sessionId = "earlier-session";
  const app = await openAtLink(t, "/invite");
  await app.tap(other);
  assert.deepEqual(app.rootScreens(), ["invite"]);
  // The next one is.
  const own = pushResponse("tea-a");
  own.notification.request.identifier = "response-2";
  await app.tap(own);
  opened(app);
});
test("an alert opens on top of an invitation in an app that was open before it", async (t) => {
  const app = await openAtLink(t, "/", "/invite");
  await app.tap();
  assert.equal(world.initialNotification, null);
  assert.ok(app.rootScreens().includes("invite"), "Back leads to it");
  assert.notEqual(app.rootScreens().at(-1), "invite");
});
