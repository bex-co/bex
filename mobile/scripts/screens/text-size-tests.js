// Large text, long names and the keyboard: what every page keeps whole and in view.
const {
  world,
  FALKENSTEIN,
  TURNED,
  UPRIGHT,
  accessData,
  adapters,
  appState,
  capabilityData,
  composerText,
  cronRun,
  datastoreAnswers,
  decisions,
  deployRow,
  deployRows,
  drawn,
  eventRow,
  everyGrant,
  fixture,
  h,
  healthyAnswers,
  inboxData,
  label,
  openApp,
  openComposerWith,
  openLayout,
  openService,
  press,
  readyInvite,
  replyNotification,
  rowOf,
  serviceRow,
  sessionRow,
  statusAnswer,
  styleOf,
  textsIn,
  translate,
  translations,
  treeText,
  turn,
  usageAnswer,
  workspaceData,
} = require("./harness");
const { createRoot, enableMockTimers, test } = require("../harness");
const { boldText } = require("../load-app");
const assert = require("node:assert/strict");
const { isDeepStrictEqual } = require("node:util");
const React = require("react");

/** Each row of `page` that is not free to wrap, as the texts it puts beside each other. */
const textsBeside = (page) =>
  page
    .queryAll(
      (node) =>
        styleOf(node).flexDirection === "row" &&
        styleOf(node).flexWrap !== "wrap",
    )
    .map((row) =>
      row.children
        .filter((child) => typeof child !== "string")
        .filter(
          (child) =>
            textsIn(child).length ||
            child.type === "Svg" ||
            child.queryAll((node) => node.type === "Svg").length,
        )
        .map((child) => treeText({ container: child })),
    )
    .filter((beside) => beside.length > 1);
/** Enough samples for a chart. */
const series = [
  {
    __typename: "MetricSeries",
    unit: "bytes",
    labels: [],
    values: [
      { __typename: "MetricValue", time: "2026-12-21T00:00:00Z", value: 1 },
      { __typename: "MetricValue", time: "2026-12-21T00:01:00Z", value: 2 },
    ],
  },
];
test("at the largest text size a label has its own line, and its longest word fits it", async (t) => {
  t.after(() => (world.fontScale = 1));
  // The longest names these pages show, in the two languages checked on a phone.
  const pages = {
    cronJob: ["cron.title", "metrics.network"],
    service: [
      "service.latestDeploy",
      "service.replicas",
      "metrics.memory",
      "metrics.network",
      "activity.timelineTitle",
      "events.types.env_vars_changed",
      "vocabulary.status.build_failed",
      "safeActions.actions.rollbackDeploy",
      "safeActions.actions.restartService",
    ],
    database: [
      "datastores.id",
      "postgresInsights.connection",
      "postgresInsights.logicalSize",
      "postgresInsights.diskCapacity",
      "safeActions.actions.restartDatabase",
    ],
    keyValue: [
      "keyValueInsights.connectionHealth",
      "keyValueInsights.storage",
      "keyValueInsights.memory",
      "safeActions.actions.suspendKeyValue",
    ],
  };
  for (const language of ["en", "de"]) {
    for (const [name, keys] of Object.entries(pages)) {
      world.fontScale = 3.571;
      const app = await openApp(t);
      try {
        world.locale = language;
        Object.assign(app.answers, datastoreAnswers(series), {
          MobileServiceSupervision: () =>
            serviceRow({
              type: name === "cronJob" ? "cron_job" : "web_service",
            }),
          MobileMetricSnapshot: () => ({
            metrics: { __typename: "Metrics", series, degradedSources: [] },
          }),
          MobileDeployHistory: () => ({
            deploys: [
              { ...deployRow(30), status: "build_failed" },
              deployRow(20),
              { ...deployRow(10), status: "deactivated" },
            ],
          }),
          MobileDeployActions: () => ({
            deployActions: deployRows(false, true),
          }),
          MobileServiceEvents: () => ({
            serviceEvents: [eventRow(20, "env_vars_changed")],
          }),
          MobileCronRuns: () => ({ cronJobRuns: [cronRun(1)] }),
        });
        await app.push(name === "cronJob" ? "service" : name);
        await app.run(1);
        const page = app.f.root.container
          .queryAll((node) => node.type === "ScrollView")
          .at(-1);
        assert.deepEqual(textsBeside(page), [], `${language} ${name}`);
        for (const key of keys) {
          const label = translate(key);
          const [text] = page.queryAll(
            (node) => node.type === "Text" && node.children.join("") === label,
          );
          assert.ok(text, `${label} is on the ${name} page`);
          const longest = Math.max(
            ...label.split(/[\s-]+/).map((word) => word.length),
          );
          // A letter of a long word is at most 0.6 of the font size wide, and
          // a card leaves 326 of the 390 points.
          const width =
            longest * 0.6 * styleOf(text).fontSize * world.fontScale;
          assert.ok(width <= 326, `${label}: ${width}`);
        }
      } finally {
        await app.close();
      }
    }
  }
});
test("at the largest text size the workspace chooser keeps its words whole", async () => {
  const {
    ChooseWorkspaceScreen,
  } = require("../../src/features/workspaces/choose-workspace-screen");
  const f = await fixture();
  try {
    await f.reply("MobileWorkspaces", workspaceData(["tea-a", "tea-b"]));
    await f.reply("MobileViewerCapabilities", capabilityData());
    await appState("background");
    await appState("active");
    await f.reply("MobileWorkspaceAccess", accessData(undefined, ["tea-b"]));
    world.fontScale = 3.571;
    for (const language of Object.keys(translations)) {
      world.locale = language;
      await f.update(() =>
        h(ChooseWorkspaceScreen, { onSignOut: () => undefined }),
      );
      const { container } = f.root;
      for (const text of [
        translate("workspace.choose"),
        translate("workspace.lost", { name: "tea-a" }),
        translate("auth.signOut"),
      ]) {
        const { lines, size, longest } = drawn(container, text);
        assert.equal(lines, undefined, text);
        assert.ok(size > 16, `${text}: ${size}`);
        // Of 390 points the screen leaves 358. These three break anywhere.
        if (!["ja", "ko", "zh"].includes(language))
          assert.ok(longest <= 358, `${text}: ${longest}`);
      }
    }
  } finally {
    await f.close();
  }
});
test("at the largest text size a full-screen message keeps its words whole, on lines that stay together", async (t) => {
  const { default: NotFound } = require("../../app/+not-found");
  const { AuthStateScreen } = require("../../src/features/auth/auth-screen");
  const { InviteScreen } = require("../../src/features/invites/invite-screen");
  t.after(async () => {
    world.fontScale = 1;
    world.inviteState = readyInvite;
    await turn(UPRIGHT);
  });
  const message = (name) => [
    () =>
      React.createElement(AuthStateScreen, {
        titleKey: `${name}Title`,
        bodyKey: `${name}Body`,
        noticeKey: "auth.signOutUnconfirmed",
        actionKey: "auth.signInAction",
        onAction: () => undefined,
      }),
    `${name}Title`,
  ];
  const invitation = (state, titleKey) => [
    () => {
      world.inviteState = state;
      return React.createElement(InviteScreen);
    },
    titleKey,
  ];
  const signIn = message("auth.signIn");
  const organization = invitation(
    { status: "ready", kind: "organization" },
    "invite.organizationTitle",
  );
  const membership = { kind: "workspace", id: "tea-a", name: "bex-canary" };
  const preview = { membership, inviter: "Ann Lee", alreadyMember: false };
  const messages = [
    signIn,
    ...[
      "auth.loading",
      "auth.expired",
      "auth.callback",
      "workspace.switching",
      "workspace.offline",
      "workspace.error",
      "workspace.empty",
      "deepLink.invalid",
      "service.notFound",
      "datastores.notFound",
      "agentSessions.detail.notFound",
    ].map(message),
    [() => React.createElement(NotFound), "common.notFoundTitle"],
    organization,
    invitation(readyInvite, "invite.title"),
    invitation({ ...readyInvite, preview }, "invite.title"),
    invitation(
      {
        status: "accepted",
        membership,
        refreshFailed: false,
        alreadyMember: true,
      },
      "invite.title",
    ),
    invitation(
      { status: "retryable", kind: "workspace", failure: "transport" },
      "invite.retryTitle",
    ),
    invitation(
      { status: "terminal", failure: "invalid" },
      "invite.failedTitle",
    ),
    invitation(
      { status: "accepted", membership, refreshFailed: true },
      "invite.acceptedTitle",
    ),
  ];
  const f = await fixture();
  /** The message's texts, its button's left out: size, line and longest word. */
  const show = async (render) => {
    await f.update(render);
    const { container } = f.root;
    const buttons = container.queryAll((node) => node.type === "Pressable");
    return textsIn(container)
      .filter((node) => !buttons.some((it) => textsIn(it).includes(node)))
      .map((node) => {
        const text = node.children.join("");
        const { fontSize, lineHeight, textAlign } = styleOf(node);
        assert.equal(textAlign, "center", text);
        const { longest } = drawn(container, text);
        return { text, fontSize, lineHeight, longest };
      });
  };
  try {
    for (const language of ["en", "de", "ru"]) {
      world.locale = language;
      for (const [render, titleKey] of messages) {
        world.fontScale = 1;
        const normal = await show(render);
        assert.equal(normal[0].text, translate(titleKey));
        world.fontScale = 3.571;
        // A message takes 560 points of a turned phone, and has two margins.
        for (const [window, room] of [
          [UPRIGHT, 358],
          [TURNED, 528],
        ]) {
          await turn(window);
          for (const [index, large] of (await show(render)).entries()) {
            const { text, fontSize, lineHeight } = normal[index];
            assert.equal(large.text, text);
            assert.ok(large.longest <= room, `${text}: ${large.longest}`);
            // Both are rounded up to whole points on the screen.
            const spread = large.lineHeight / large.fontSize;
            const change = Math.abs(spread - lineHeight / fontSize);
            assert.ok(change < 1 / large.fontSize, `${text}: ${change}`);
          }
        }
        await turn(UPRIGHT);
      }
    }
    // At the normal text size nothing is made smaller.
    world.fontScale = 1;
    world.locale = "de";
    const sizes = async (render) =>
      (await show(render)).map(({ fontSize, lineHeight }) => [
        fontSize,
        lineHeight,
      ]);
    assert.deepEqual(await sizes(signIn[0]), [
      [28, 33.99],
      [14, 20.99],
      [14, 20.99],
    ]);
    assert.deepEqual(await sizes(organization[0]), [
      [24, 28.99],
      [14, 23.99],
    ]);
  } finally {
    await f.close();
  }
});
test("at the largest text size Status puts each count and each amount on its own line, in whole words", async (t) => {
  t.after(() => (world.fontScale = 1));
  for (const language of ["en", "ru"]) {
    world.fontScale = 3.571;
    const app = await openApp(t);
    try {
      world.locale = language;
      const usage = usageAnswer("storage_gb_seconds").usage;
      app.answers.MobileUsageGlance = () => ({
        usage: {
          ...usage,
          coverage: {
            ...usage.coverage,
            state: "partial",
            degradedSources: ["storage"],
          },
        },
      });
      await app.run(301);
      const [page] = app.f.root.container.queryAll(
        (node) => node.type === "ScrollView",
      );
      assert.deepEqual(textsBeside(page), [], language);
      // A card leaves 326 of the 390 points, and the page 358.
      for (const [key, room] of [
        ["status.overview", 358],
        ["status.body", 358],
        ["status.healthy", 326],
        ["status.review", 326],
        ["status.unknown", 326],
        ["usageGlance.title", 326],
        ["usageGlance.states.partial", 326],
        ["usageGlance.meters.storage_gb_seconds", 326],
      ]) {
        const { longest } = drawn(page, translate(key));
        assert.ok(longest <= room, `${translate(key)}: ${longest}`);
      }
      // The three counts are a list, not columns.
      const counts = page.queryAll((node) =>
        ["healthy", "review", "unknown"].every((key) =>
          node.children.some(
            (child) =>
              typeof child !== "string" &&
              treeText({ container: child }).endsWith(
                translate(`status.${key}`),
              ),
          ),
        ),
      );
      assert.equal(counts.length, 1);
      assert.notEqual(styleOf(counts[0]).flexDirection, "row");
    } finally {
      await app.close();
    }
  }
});
test("an empty workspace says where services come from, and usage of zero says so, whole at the largest text size", async (t) => {
  t.after(() => (world.fontScale = 1));
  // The other three languages break a line anywhere.
  for (const language of ["en", "de", "es", "pt", "ru"])
    for (const scale of [1, 3.571]) {
      world.fontScale = scale;
      const { usage } = usageAnswer();
      const app = await openApp(t, {
        changes: {
          MobileResourceStatus: () => ({ ...statusAnswer(), services: [] }),
          MobileUsageGlance: () => ({ usage: { ...usage, totals: [] } }),
        },
      });
      try {
        world.locale = language;
        await app.run(31);
        for (const [tab, keys] of [
          [
            "index",
            [
              "resources.emptyTitle",
              "resources.emptyBody",
              "usageGlance.empty",
            ],
          ],
          // A database never shows there.
          ["activity", ["activity.noServices", "activity.noServicesBody"]],
        ]) {
          await app.tab(tab);
          await app.run(31);
          const page = app.f.root.container
            .queryAll((node) => node.type === "ScrollView")
            .at(tab === "index" ? 0 : -1);
          for (const key of keys) {
            const { longest, size } = drawn(page, translate(key));
            assert.ok(longest <= 326, `${translate(key)}: ${longest}`);
            // The address is the longest word, and still twice its usual size.
            assert.ok(scale === 1 || size > 28, `${translate(key)}: ${size}`);
          }
        }
      } finally {
        await app.close();
      }
    }
});
test("every state on Sessions keeps its words whole, and at the largest text size it stands below its session", async (t) => {
  t.after(() => (world.fontScale = 1));
  const phases = Object.keys(translations.en.agentSessions.phase);
  for (const language of ["en", "de", "pt", "ru"])
    // Just below the size at which texts go below each other, and above it.
    for (const scale of [1, 1.235, 3.571]) {
      world.fontScale = scale;
      const app = await openApp(t, {
        changes: {
          MobileAgentSessions: () => ({
            agentSessions: phases.map((phase) => ({
              ...sessionRow(`acme/${phase}`),
              id: `ags-${phase}`,
              phase,
            })),
          }),
        },
      });
      try {
        world.locale = language;
        await app.tab("sessions");
        await app.run(31);
        for (const phase of phases) {
          const row = rowOf(app, `ags-${phase}`);
          const state = translate(`agentSessions.phase.${phase}`);
          const what = `${state} at ${scale}`;
          const shown = drawn(row, state);
          assert.equal(shown.lines, undefined, what);
          const [name, ...others] = textsIn(row);
          const column = others.find(
            (node) => node.children.join("") === state,
          ).parent;
          const large = scale > 1.3;
          assert.equal(column === name.parent, large, what);
          // The row's 326 points less the icon, the gaps and the chevron.
          const room = large ? 258 : styleOf(column).maxWidth - 20;
          assert.ok(shown.longest <= room, `${what}: ${shown.longest}`);
        }
      } finally {
        await app.close();
      }
    }
});
test("on a session's page every state keeps its words whole, and goes below its name where it has no room beside it", async (t) => {
  t.after(() => (world.fontScale = 1));
  world.fontScale = 3.571;
  // The two with the longest words.
  for (const language of ["de", "ru"])
    for (const phase of Object.keys(translations.en.agentSessions.phase)) {
      const session = { ...sessionRow("acme/web"), phase };
      const app = await openApp(t, {
        changes: { MobileAgentSession: () => ({ agentSession: session }) },
      });
      try {
        world.locale = language;
        await app.push("session");
        await app.run(1);
        const page = app.f.root.container
          .queryAll((node) => node.type === "ScrollView")
          .at(-1);
        const state = translate(`agentSessions.phase.${phase}`);
        const { longest, lines } = drawn(page, state);
        assert.equal(lines, undefined, state);
        // The card's 326 points.
        assert.ok(longest <= 326, `${state}: ${longest}`);
        const row = textsIn(page).find(
          (node) => node.children.join("") === state,
        ).parent;
        assert.equal(styleOf(row).flexWrap, "wrap", state);
      } finally {
        await app.close();
      }
    }
});
/** The states' words with many narrow letters, by their width in points,
 * measured in the iPhone's font at a state's size, 13. */
const MEASURED = { Wiederherstellung: 110.7 };
/** Chinese, Japanese and Korean, which a line can break after any letter. */
const BREAKS_ANYWHERE = /[\p{sc=Han}\p{sc=Hira}\p{sc=Kana}\p{sc=Hang}]/u;
test("Status shows each type and state whole, and at the largest text size below its resource", async (t) => {
  t.after(() => (world.fontScale = 1));
  const { serviceType: types, status: states } = translations.en.vocabulary;
  const [service] = statusAnswer().services;
  const row = (id, changes) => ({
    ...service,
    id,
    displayName: id,
    ...changes,
  });
  for (const language of Object.keys(translations))
    // Just below the size at which texts go below each other, and above it.
    for (const scale of [1, 1.235, 3.571]) {
      world.fontScale = scale;
      const app = await openApp(t, {
        changes: {
          MobileResourceStatus: () => ({
            ...statusAnswer(),
            services: [
              ...Object.keys(types).map((type) => row(type, { type })),
              ...Object.keys(states).map((phase) => row(phase, { phase })),
            ],
          }),
        },
      });
      try {
        world.locale = language;
        await app.run(31);
        const large = scale > 1.3;
        const what = (text) => `${text} at ${scale}`;
        for (const type of Object.keys(types)) {
          const text = translate(`vocabulary.serviceType.${type}`);
          const { lines, longest } = drawn(rowOf(app, type), text);
          assert.equal(lines, large ? undefined : 1, what(text));
          if (large && !BREAKS_ANYWHERE.test(text))
            assert.ok(longest <= 248, `${what(text)}: ${longest}`);
        }
        for (const state of Object.keys(states)) {
          const text = translate(`vocabulary.status.${state}`);
          const line = rowOf(app, state);
          const { lines, longest, size } = drawn(line, text);
          assert.equal(lines, undefined, what(text));
          if (BREAKS_ANYWHERE.test(text)) continue;
          const [word] = text.split(/[ -]/).filter((it) => MEASURED[it]);
          const widest = word ? (MEASURED[word] * size) / 13 : longest;
          // The column less its chevron, the dot and their gaps.
          const column = line.queryAll((node) => styleOf(node).maxWidth)[0];
          const room = large ? 236 : styleOf(column).maxWidth - 34;
          assert.ok(widest <= room, `${what(text)}: ${widest}`);
        }
      } finally {
        await app.close();
      }
    }
});
test("a change of the text size reaches every input field, also one that is out of sight", async (t) => {
  t.after(() => (world.fontScale = 1));
  const app = await openApp(t);
  const search = () =>
    app.f.root.container.queryAll(
      (node) => node.props.testID === "resource-search",
    );
  try {
    await React.act(async () => search()[0].props.onChangeText("web"));
    // Status stays mounted below it.
    await app.tab("activity");
    await app.run(1);
    const fields = search();
    assert.equal(fields.length, 2);
    // On iOS a field takes the phone's text size anew when one of its text's
    // properties changes, whatever its color did in between.
    const limits = [];
    for (const scale of [1, 3.571, 3.143, 0.823]) {
      world.fontScale = scale;
      await turn({ ...UPRIGHT });
      const now = search();
      const [limit, other] = now.map((it) => it.props.maxFontSizeMultiplier);
      assert.equal(limit, other);
      // It limits no text size, nor the next one before this one is drawn.
      assert.ok(limit > 3.571, `${limit}`);
      // React Native takes two that are closer for the same.
      for (const earlier of limits)
        assert.ok(Math.abs(limit - earlier) > 0.005, `${limit} ${earlier}`);
      limits.push(limit);
      // A new field would lose its cursor and close the keyboard.
      assert.ok(now.every((field, index) => field === fields[index]));
      assert.equal(now[0].props.value, "web");
    }
  } finally {
    await app.close();
  }
});
// Android keeps a field's padding in the pixels of the display size before, which
// cuts its text, and tells a field under another page neither that nor bold text.
test("on Android a new display size and bold text reach every input field", async (t) => {
  const { TextSizeProvider } = require("../../src/components/text");
  const { TextInput } = require("../../src/components/text-input");
  const native = adapters["react-native"];
  native.Platform.OS = "android";
  native.findNodeHandle = (field) => field && "a field";
  const root = createRoot();
  t.after(async () => {
    await React.act(async () => root.unmount());
    boldText.turn(0);
    native.Platform.OS = "ios";
    delete native.findNodeHandle;
  });
  // What each leaves at its right side, where Android's own theme leaves 4.
  const styles = [
    [undefined, 4],
    [{ paddingVertical: 12 }, 4],
    [{ paddingHorizontal: 12 }, 12],
    [[{ padding: 20 }, { color: "black" }], 20],
    [{ paddingHorizontal: 12, paddingRight: 30 }, 30],
  ];
  await React.act(async () =>
    root.render(
      h(
        TextSizeProvider,
        null,
        styles.map(([style], key) => h(TextInput, { key, style })),
      ),
    ),
  );
  const fields = () =>
    root.container.queryAll((node) => node.type === "TextInput");
  const first = fields();
  assert.equal(first.length, styles.length);
  const earlier = [];
  for (const scale of [3.375, 2.625, 2.3375, 2]) {
    await turn({ ...UPRIGHT, scale });
    const now = fields().map((field, index) => {
      // A new one would lose its cursor and close the keyboard.
      assert.equal(field, first[index]);
      const { paddingRight } = styleOf(field);
      const [style, points] = styles[index];
      // Less than a pixel more than was asked for, and nothing else.
      assert.ok(paddingRight >= points && paddingRight - points < 0.01);
      assert.deepEqual(
        styleOf(field),
        styleOf({ props: { style: [style, { paddingRight }] } }),
      );
      return [paddingRight, field.props.maxFontSizeMultiplier];
    });
    // React Native takes two that are closer for the same.
    for (const before of earlier)
      for (const [index, [padding, limit]] of now.entries()) {
        assert.ok(Math.abs(padding - before[index][0]) > 0.0001);
        assert.ok(Math.abs(limit - before[index][1]) > 0.005);
      }
    earlier.push(now);
  }

  assert.deepEqual(boldText.redrawn, []);
  for (const weight of [300, 0]) {
    await React.act(async () => boldText.turn(weight));
    assert.deepEqual(
      boldText.redrawn.splice(0),
      styles.map(() => "a field"),
    );
  }
  assert.deepEqual(fields(), first);
});
test("the header shows the workspace's whole name at the largest text size, beside New too", async (t) => {
  t.after(() => (world.fontScale = 1));
  const name = "acme-platform";
  const accounts = () => {
    const { workspaces } = workspaceData();
    return { workspaces: [{ ...workspaces[0], name }] };
  };
  world.fontScale = 3.571;
  const app = await openApp(t, {
    changes: {
      MobileWorkspaces: accounts,
      MobileWorkspaceAccess: () => ({ ...accounts(), ...everyGrant() }),
    },
  });
  const { container } = app.f.root;
  try {
    // The header's spinner keeps its place, or the name would change its lines
    // with every refresh.
    const headers = () =>
      container.queryAll((node) =>
        node.children.some(({ type }) => type === "AppDrawerButton"),
      );
    const spinner = () =>
      headers()[0].children.find(({ type }) => type === "ActivityIndicator");
    assert.equal(spinner().props.animating, false);
    // The menu button, the spinner and three gaps leave 286 points.
    let title = drawn(headers()[0], name);
    assert.deepEqual([title.lines, title.ellipsis], [2, "middle"]);
    assert.ok(title.longest <= 286, `${title.longest}`);
    // It stays on screen, so it only doubles.
    assert.ok(title.size <= 40.01);

    await app.tab("sessions");
    await app.run(1);
    const sessions = headers().at(-1);
    const [right] = sessions.queryAll((node) => node.props.onLayout);
    assert.ok(treeText({ container: right }).includes("New"));
    await React.act(async () =>
      right.props.onLayout({ nativeEvent: { layout: { width: 120 } } }),
    );
    title = drawn(sessions, name);
    assert.ok(title.longest <= 286 - 128, `${title.longest}`);
    assert.equal(title.lines, 2);
  } finally {
    await app.close();
  }
});
test("a tab's header is no part of the page that scrolls, and iOS still finds that page for its tab bar", async (t) => {
  const app = await openApp(t);
  const { container } = app.f.root;
  try {
    for (const tab of ["index", "activity", "sessions"]) {
      await app.tab(tab);
      await app.run(1);
      const screen = container
        .queryAll((node) => node.type === "SafeAreaView")
        .at(-1);
      const buttons = (node) =>
        node.queryAll(({ type }) => type === "AppDrawerButton").length;
      assert.equal(buttons(screen), 1, tab);
      // React Native loses track of a header that it moves with the scrolling,
      // and its buttons then drop each press that moves.
      let first = screen;
      while (first.type !== "ScrollView") first = first.children[0];
      assert.equal(buttons(first), 0, tab);
    }
  } finally {
    await app.close();
  }
});
test("the page moves its search field above the keyboard", async (t) => {
  const app = await openApp(t);
  const { container } = app.f.root;
  try {
    for (const tab of ["index", "activity"]) {
      await app.tab(tab);
      await app.run(1);
      const page = container
        .queryAll((node) => node.type === "ScrollView")
        .filter(
          (node) =>
            node.queryAll(({ props }) => props.testID === "resource-search")
              .length,
        )
        .at(-1);
      assert.equal(page.props.automaticallyAdjustKeyboardInsets, true, tab);
    }
  } finally {
    await app.close();
  }
});
test("on a phone of either kind the keyboard leaves in view what belongs to its field", async (t) => {
  const { Platform } = adapters["react-native"];
  t.after(() => {
    Platform.OS = "ios";
    world.phone = UPRIGHT;
  });
  /** The view that makes room for the keyboard, around a field. */
  const roomAround = (container, placeholder) =>
    container
      .queryAll((node) => node.type === "KeyboardAvoidingView")
      .find(
        (node) =>
          node.queryAll(({ props }) => props.placeholder === placeholder)
            .length,
      ).props;
  const bar = 24;
  world.phone = { ...UPRIGHT, bottom: bar };
  for (const os of ["ios", "android"]) {
    Platform.OS = os;
    const app = await openComposerWith(t);
    try {
      const { container } = app.f.root;
      const form = roomAround(container, composerText("promptPlaceholder"));
      assert.equal(form.behavior, "padding", os);

      await press(app.f, composerText("repo"));
      const list = roomAround(container, composerText("searchRepo"));
      assert.equal(list.behavior, "padding", os);
      const sheet = container
        .queryAll((node) => styleOf(node).borderTopLeftRadius > 0)
        .at(-1);
      const below = styleOf(sheet).paddingBottom;
      assert.equal(below, 16 + bar, `${os}: the last row, above the bar`);
      assert.equal(
        below + list.keyboardVerticalOffset,
        16,
        `${os}: and above the keyboard, which covers the bar`,
      );
    } finally {
      await app.close();
    }

    const layout = await openLayout(healthyAnswers(), "/services/srv-a/logs");
    try {
      const { container } = layout.root;
      const [search] = container.queryAll((node) => node.type === "TextInput");
      const page = roomAround(container, search.props.placeholder);
      assert.equal(page.behavior, "padding", os);
    } finally {
      await layout.close();
    }
  }
});
test("on Android the field of a modal takes the focus again once the modal's window can open the keyboard", async (t) => {
  const { Platform } = adapters["react-native"];
  const { Modal } = require("../../src/components/modal");
  enableMockTimers(t, { apis: ["setTimeout"] });
  const root = createRoot();
  t.after(async () => {
    Platform.OS = "ios";
    world.focusedField = null;
    await React.act(async () => root.unmount());
  });
  let asked = [];
  const field = (name) => ({
    blur: () => asked.push(`${name} blur`),
    focus: () => asked.push(`${name} focus`),
  });
  const onPage = field("page");
  const inModal = field("modal");
  /** Opens the modal over the page's field; `taken` has the focus in it. */
  const open = async (taken) => {
    asked = [];
    world.focusedField = onPage;
    const render = (visible) =>
      React.act(async () => root.render(h(Modal, { visible }, "form")));
    await render(false);
    await render(true);
    world.focusedField = taken;
    const [native] = root.container.queryAll((node) => node.type === "Modal");
    native.props.onShow({});
    assert.deepEqual(asked, [], "the window has no focus yet");
    t.mock.timers.tick(1000);
    return asked;
  };
  Platform.OS = "android";
  assert.deepEqual(await open(inModal), ["modal blur", "modal focus"]);
  assert.deepEqual(await open(inModal), ["modal blur", "modal focus"], "again");
  assert.deepEqual(await open(onPage), [], "no field in the modal has it");
  assert.deepEqual(await open(null), []);
  Platform.OS = "ios";
  assert.deepEqual(await open(inModal), [], "iOS opens the keyboard itself");
});
test("at the normal text size the counts stay in a row, and the header on one line without room for a spinner", async (t) => {
  const app = await openApp(t);
  try {
    const page = app.f.root.container;
    const [title] = page.queryAll(
      (node) =>
        node.type === "Text" && node.props.accessibilityLabel === "tea-a",
    );
    assert.equal(title.props.numberOfLines, 1);
    assert.equal(styleOf(title).fontSize, 20);
    assert.equal(app.spinners(), 0);
    const rows = textsBeside(page).map((beside) => beside.join(", "));
    const counts = ["healthy", "review", "unknown"].map((key) =>
      translate(`status.${key}`),
    );
    for (const row of [
      `1 ${counts[0]}, 0 ${counts[1]}, 0 ${counts[2]}`,
      `2026-12, ${translate("usageGlance.states.complete")}`,
    ])
      assert.ok(rows.includes(row), rows.join("\n"));
  } finally {
    await app.close();
  }
});
// Only a phone lays a page out (mobile/e2e/m4-safe-actions.md). For a view with
// `flex: 1` React Native works out just once where its size starts from, so one
// that was measured in a column starts its width in a row from its old height.
test("a text-size change that turns a column into a row leaves no view with an old size to start from", async (t) => {
  t.after(() => (world.fontScale = 1));
  /** How each view is laid out: what `flex` decides, and in what direction. */
  const layout = (app) =>
    new Map(
      app.f.root.container
        .queryAll((node) => node.type === "View")
        .map((node) => {
          const { flex, flexBasis = "auto" } = styleOf(node);
          const { flexDirection = "column" } = styleOf(node.parent);
          return [
            node,
            { once: flex > 0 || flexBasis !== "auto", flexDirection },
          ];
        }),
    );
  const turned = [];
  const old = [];
  // Status lies under each of these pages.
  for (const [page, type] of [
    ["service", "web_service"],
    ["service", "cron_job"],
    ["keyValue"],
  ]) {
    world.fontScale = 3.571;
    const app = await openApp(t);
    try {
      Object.assign(app.answers, datastoreAnswers(series), {
        MobileServiceSupervision: () => serviceRow({ type }),
        MobileMetricSnapshot: () => ({
          metrics: { __typename: "Metrics", series, degradedSources: [] },
        }),
        MobileCronRuns: () => ({ cronJobRuns: [cronRun(1)] }),
      });
      await app.push(page);
      await app.run(1);
      for (const size of [1, 3.571, 1]) {
        const before = layout(app);
        world.fontScale = size;
        await turn({ ...UPRIGHT });
        for (const [node, now] of layout(app)) {
          if (!before.has(node) || isDeepStrictEqual(now, before.get(node)))
            continue;
          const text = treeText({ container: node });
          turned.push(text);
          if (now.once) old.push(text);
        }
      }
    } finally {
      await app.close();
    }
  }
  assert.deepEqual([...new Set(old)], []);
  for (const text of [
    translate("status.unknown"),
    translate("metrics.memory"),
    translate("keyValueInsights.storage"),
    "crr-1",
  ])
    assert.ok(
      turned.some((shown) => shown.includes(text)),
      `${text} turns`,
    );
});
// Android keeps the page for a new display size, and what is drawn in its pixels
// stays as large as it was: a chart is cut, or a text stands out of its box.
test("a new display size makes each text, icon and chart of an open page anew, and keeps the page", async (t) => {
  const app = await openApp(t);
  try {
    Object.assign(app.answers, datastoreAnswers(series));
    await app.push("keyValue");
    await app.run(1);
    const shown = () => treeText(app.f.root);
    const drawnNodes = () =>
      app.f.root.container.queryAll((node) =>
        ["Text", "Ionicons", "Svg"].includes(node.type),
      );
    const views = () =>
      app.f.root.container.queryAll((node) => node.type === "View");
    const [before, pages, text] = [drawnNodes(), views(), shown()];
    assert.deepEqual([...new Set(before.map(({ type }) => type))].sort(), [
      "Ionicons",
      "Svg",
      "Text",
    ]);
    await turn({ ...UPRIGHT, scale: 2.6 });
    const after = new Set(drawnNodes());
    assert.deepEqual(
      before.filter((node) => after.has(node)).map(({ type }) => type),
      [],
    );
    assert.equal(after.size, before.length);
    assert.deepEqual(views(), pages);
    assert.equal(shown(), text);
  } finally {
    await app.close();
  }
});
// Expo Router draws the number on Alerts, not with the app's `Text`.
test("a new display size makes what a tab shows anew, and keeps its button", async (t) => {
  const native = adapters["react-native"];
  const { Animated } = native;
  const root = createRoot();
  t.after(async () => {
    await React.act(async () => root.unmount());
    native.Animated = Animated;
  });
  native.Animated = {
    Value: class {
      interpolate = () => 1;
      setValue = () => undefined;
      stopAnimation = () => undefined;
    },
    View: "View",
    spring: () => ({ start: () => undefined, stop: () => undefined }),
  };
  const listen = () => ({ remove: () => undefined });
  native.AccessibilityInfo.addEventListener = listen;
  adapters["expo-haptics"] = {};
  adapters["expo-router/react-navigation"] = { PlatformPressable: "Pressable" };
  const { TextSizeProvider } = require("../../src/components/text");
  const { HapticTab } = require("../../src/components/haptic-tab");
  await React.act(async () =>
    root.render(h(TextSizeProvider, null, h(HapticTab, null, h("Badge")))),
  );
  const shown = (type) => {
    const [node, ...others] = root.container.queryAll((it) => it.type === type);
    assert.deepEqual(others, []);
    return node;
  };
  const [button, badge] = [shown("Pressable"), shown("Badge")];
  await turn({ ...UPRIGHT, scale: 2.6 });
  assert.equal(shown("Pressable"), button);
  assert.notEqual(shown("Badge"), badge);
});
test("a label and its value share a row at the normal text size", async (t) => {
  const app = await openApp(t);
  try {
    await app.push("service");
    await app.run(1);
    const page = app.f.root.container
      .queryAll((node) => node.type === "ScrollView")
      .at(-1);
    const rows = textsBeside(page).map((beside) => beside.join(": "));
    assert.ok(
      rows.includes(`${translate("dataCenter.label")}: ${FALKENSTEIN.name}`),
      rows.join("\n"),
    );
  } finally {
    await app.close();
  }
});
test("a long name keeps its end in the lists and above its page", async (t) => {
  const app = await openApp(t);
  const name = "qa-20261223-w013-abc";
  try {
    app.answers.MobileResourceStatus = () => statusAnswer(name);
    app.answers.MobileServiceSupervision = () =>
      serviceRow({ displayName: name });
    const cut = () => {
      const shown = app.f.root.container.queryAll(
        (node) => node.type === "Text" && node.children.join("") === name,
      );
      return shown.map(({ props }) => [
        props.numberOfLines,
        props.ellipsizeMode,
      ]);
    };
    await app.tab("activity");
    await app.run(31);
    assert.deepEqual(cut(), [
      [2, "middle"],
      [2, "middle"],
    ]);
    await app.push("service");
    await app.run(1);
    assert.deepEqual(cut().at(-1), [2, "middle"]);
  } finally {
    await app.close();
  }
});
test("on iOS a text of several lines gets a line height that leaves its box room", async (t) => {
  const { TextSizeProvider, Text } = require("../../src/components/text");
  const { Platform } = adapters["react-native"];
  t.after(() => {
    world.fontScale = 1;
    Platform.OS = "ios";
  });
  const root = createRoot();
  t.after(() => React.act(async () => root.unmount()));
  const lineHeight = async (numberOfLines, style) => {
    await React.act(async () =>
      root.render(
        h(TextSizeProvider, null, h(Text, { numberOfLines, style }, "a name")),
      ),
    );
    const [text] = root.container.queryAll((node) => node.type === "Text");
    return styleOf(text).lineHeight;
  };
  // What a line needs: in the iPhone's font, in the mono font, as given.
  const texts = [12, 13, 14, 16, 18, 20].flatMap((fontSize) => [
    [{ fontSize }, 1.1934 * fontSize],
    [{ fontSize, fontFamily: "mono" }, 1.32 * fontSize],
    [{ fontSize, lineHeight: 1.5 * fontSize }, 1.5 * fontSize],
  ]);
  for (const scale of [0.823, 1, 1.118, 1.235, 1.353, 2.143, 3.571]) {
    world.fontScale = scale;
    for (const [style, needed] of texts) {
      const what = `${JSON.stringify(style)} at ${scale}`;
      const line = (await lineHeight(2, style)) * scale;
      assert.ok(line > needed * scale - 0.03, `${what}: ${line}`);
      for (const lines of [2, 3, 33]) {
        // React Native makes the box whole pixels high, a third of a point each.
        const box = Math.ceil(lines * line * 3) / 3;
        assert.ok(Math.abs(box - Math.round(box)) < 1e-9, `${what}: ${box}`);
        assert.ok(box - lines * line > 0.001, `${what}: ${line}`);
      }
      // A text without a limit can be as long.
      assert.equal((await lineHeight(undefined, style)) * scale, line, what);
      // One line is always drawn, and Android measures in another way.
      assert.equal(await lineHeight(1, style), style.lineHeight, what);
      Platform.OS = "android";
      assert.equal(await lineHeight(2, style), style.lineHeight, what);
      assert.equal(await lineHeight(undefined, style), style.lineHeight, what);
      Platform.OS = "ios";
    }
  }
});
// Android draws a text without a weight bolder by itself, in the box of a thin one.
test("Android's bold text gives every text a bolder weight, and takes it back", async (t) => {
  const { TextSizeProvider, Text } = require("../../src/components/text");
  const { fonts } = require("../../src/common/theme");
  const { Platform } = adapters["react-native"];
  const root = createRoot();
  t.after(async () => {
    await React.act(async () => root.unmount());
    boldText.turn(0);
    Platform.OS = "ios";
  });
  const styles = {
    plain: { fontSize: 14 },
    medium: { fontWeight: "500" },
    semibold: [{ fontWeight: "400" }, { fontWeight: "600" }],
    mono: { fontFamily: fonts.mono },
  };
  const letters = () =>
    Object.fromEntries(
      root.container
        .queryAll((node) => node.type === "Text")
        .map((text) => {
          const { fontFamily, fontWeight } = styleOf(text);
          return [text.props.testID, fontFamily ?? fontWeight];
        }),
    );
  const open = (os) => {
    Platform.OS = os;
    return React.act(async () =>
      root.render(
        h(
          TextSizeProvider,
          { key: os },
          Object.entries(styles).map(([testID, style]) =>
            h(Text, { key: testID, testID, style }, testID),
          ),
          // A colored word of a log line: it keeps the font of the line.
          h(
            Text,
            { testID: "line", style: styles.mono },
            h(Text, { testID: "word", style: { fontWeight: "600" } }, "word"),
          ),
        ),
      ),
    );
  };
  const turn = (weight) => React.act(async () => boldText.turn(weight));
  const thin = {
    plain: undefined,
    medium: "500",
    semibold: "600",
    mono: fonts.mono,
    line: fonts.mono,
    word: "600",
  };

  await open("android");
  assert.deepEqual(letters(), thin);
  // With the page open.
  await turn(300);
  const bold = {
    plain: "700",
    medium: "800",
    semibold: "900",
    // From 700 on React Native would draw it in the phone's font.
    mono: fonts.monoMedium,
    line: fonts.monoMedium,
    word: "600",
  };
  assert.deepEqual(letters(), bold);
  // React Native knows no other than whole hundreds, up to 900.
  await turn(340);
  assert.deepEqual(letters(), bold);
  await turn(500);
  assert.deepEqual(letters(), { ...bold, plain: "900", medium: "900" });
  await turn(0);
  assert.deepEqual(letters(), thin);

  // A start with it on.
  await turn(300);
  await open("ios");
  assert.deepEqual(letters(), thin);
  await open("android");
  assert.deepEqual(letters(), bold);
});
test("on Alerts the link that marks all read goes below a heading it does not fit beside", async (t) => {
  const {
    NotificationInboxScreen,
  } = require("../../src/features/notifications/notifications-screen");
  t.after(() => (world.fontScale = 1));
  world.initialNotification = null;
  const alerts = Array.from({ length: 15 }, (_, index) => ({
    id: `notification-${index}`,
    event: "deploy_failed",
    title: "Deploy failed",
    body: "",
    deepLink: "/services/srv-a",
    occurredAt: "2026-12-26T00:00:00Z",
    readAt: null,
  }));
  for (const language of ["en", "de", "ru"]) {
    for (const scale of [1, 3.571]) {
      world.fontScale = scale;
      const f = await fixture(
        () => React.createElement(NotificationInboxScreen),
        true,
      );
      try {
        world.locale = language;
        await f.reply("MobileWorkspaces", workspaceData());
        await f.reply("MobileViewerCapabilities", capabilityData());
        await replyNotification(
          f,
          "MobileNotificationInbox",
          inboxData(alerts),
        );
        const page = f.root.container;
        const heading = translate("notifications.recent", { count: 15 });
        const link = translate("notifications.markAllRead");
        // `textsBeside` leaves out a row that is free to wrap.
        for (const beside of textsBeside(page))
          assert.ok(!beside.includes(heading), beside.join(", "));
        for (const [text, size] of [
          [heading, 16],
          [link, 14],
        ]) {
          const shown = drawn(page, text);
          if (scale === 1) assert.equal(shown.size, size);
          assert.ok(shown.longest <= 358, `${text}: ${shown.longest}`);
        }
      } finally {
        await f.close();
      }
    }
  }
});
test("two deploys of one long image can be told apart by their tag", async (t) => {
  const { Platform } = adapters["react-native"];
  t.after(() => {
    world.fontScale = 1;
    Platform.OS = "ios";
  });
  const path = "registry.example/a-team/a-project/a-service-with-a-long-name";
  const images = [`${path}:v1.25.2-alpine`, `${path}:v1.25.1-alpine`];
  // Only iOS cuts the middle of two lines. Large text leaves too little of
  // the tag there, so nothing is cut.
  for (const [os, scale, lines, ellipsis] of [
    ["ios", 1, 2, "middle"],
    ["ios", 3.571, undefined, undefined],
    ["android", 1, undefined, undefined],
  ]) {
    world.fontScale = scale;
    Platform.OS = os;
    const app = await openApp(t);
    try {
      app.answers.MobileDeployHistory = () => ({
        deploys: images.map((image, index) => ({
          ...deployRow(20 - index),
          image,
        })),
      });
      await app.push("service");
      await app.run(1);
      for (const image of images) {
        const shown = drawn(app.f.root.container, image);
        assert.equal(shown.lines, lines, `${os} ${scale}`);
        assert.equal(shown.ellipsis, ellipsis, `${os} ${scale}`);
      }
    } finally {
      await app.close();
    }
  }
});
test("a dialog turns with the phone, and its safe area is its own", async () => {
  const f = await openService();
  try {
    await decisions(f);
    await press(f, label("restartService"));
    const [modal] = f.root.container.queryAll((node) => node.type === "Modal");
    const turns = modal.props.supportedOrientations;
    assert.ok(turns.includes("portrait") && turns.includes("landscape"));
    assert.equal(modal.children[0].type, "SafeAreaProvider");
  } finally {
    await f.close();
  }
});
