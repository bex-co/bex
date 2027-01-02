// The session composer: its form, its reads and the session it creates.
const {
  accessData,
  action,
  adapters,
  agentSetup,
  appState,
  capabilityData,
  composerText,
  confirmSession,
  everyGrant,
  fixture,
  grantsWith,
  h,
  headings,
  heard,
  inputs,
  leaveAndReturn,
  lost,
  modals,
  openApp,
  openComposer,
  openComposerWith,
  operations,
  pendingReads,
  press,
  refuse,
  replyNotification,
  repoRows,
  routes,
  storage,
  styleOf,
  swipe,
  swipeFrom,
  taskInput,
  timedOut,
  translate,
  translations,
  treeText,
  workspaceData,
} = require("./harness");
const { createRoot, test } = require("../harness");
const assert = require("node:assert/strict");
const React = require("react");
const {
  retainRepoFrequency,
} = require("../../src/features/agent-sessions/composer/repo-frequency");
const {
  SessionsListScreen,
} = require("../../src/features/agent-sessions/sessions-list-screen");

test("a task typed in the session composer survives leaving the app", async () => {
  const f = await fixture(() => React.createElement(SessionsListScreen));
  try {
    await f.reply("MobileWorkspaces", workspaceData());
    await f.reply("MobileViewerCapabilities", capabilityData());
    await replyNotification(f, "MobileAgentSessions", { agentSessions: [] });
    await press(f, translate("agentSessions.composer.new"));
    await replyNotification(f, "MobileAgentSessionCapabilities", {
      agentSessionCapabilities: {
        __typename: "AgentSessionCapabilities",
        enabled: true,
        ready: true,
        githubConnected: true,
        githubConnectUrl: null,
        githubInstallUrl: null,
        modelKeyConfigured: true,
        missing: [],
        agents: [],
        templates: [],
        defaultTemplate: null,
        blockers: [],
      },
    });
    await replyNotification(f, "MobileAgentRepos", { repos: [] });
    await React.act(async () =>
      taskInput(f).props.onChangeText("fix the flaky test"),
    );
    await leaveAndReturn(f);
    assert.equal(taskInput(f).props.value, "fix the flaky test");
    await f.reply("MobileWorkspaceAccess", accessData());
    assert.equal(taskInput(f).props.value, "fix the flaky test");
    assert.deepEqual(operations(f), [
      "MobileAgentSessionCapabilities",
      "MobileAgentRepos",
      "MobileAgentSessions",
    ]);
  } finally {
    await f.close();
  }
});
test("the composer reads nothing unconfirmed, keeps its form, and reads once when access returns", async (t) => {
  const app = await openApp(t);
  const { f } = app;
  const setup = ["MobileAgentRepos", "MobileAgentSessionCapabilities"];
  const ofSetup = () => app.asked().filter((name) => setup.includes(name));
  const task = () => taskInput(f);
  try {
    await openComposer(app);
    assert.deepEqual(ofSetup(), setup);
    await React.act(async () => task().props.onChangeText("fix it"));

    // Only the repository list needs can_create.
    app.answers.MobileViewerCapabilities = () =>
      grantsWith({ can_create: "unavailable" });
    for (let i = 0; f.observed.access.allows("can_create"); i += 1) {
      assert.ok(i < 60, "the access poll ran");
      await app.run(1);
    }
    await app.run(40);
    assert.deepEqual(ofSetup(), []);
    assert.equal(task().props.value, "fix it");
    app.answers.MobileViewerCapabilities = everyGrant;
    await app.run(40);
    assert.deepEqual(ofSetup(), ["MobileAgentRepos"]);

    // A return re-reads both; an answer that fails leaves the form in place.
    await appState("background");
    app.answers.MobileAgentSessionCapabilities = () => new Error("lost");
    await appState("active");
    assert.deepEqual(ofSetup(), []);
    await app.answer();
    assert.deepEqual([...new Set(ofSetup())], setup);
    assert.equal(task().props.value, "fix it");
    assert.ok(treeText(f.root).includes("web"));

    app.answers.MobileAgentSessionCapabilities = agentSetup;
    await app.run(40);
    await press(f, translate("agentSessions.composer.submit"));
    assert.ok(
      treeText(f.root).includes(`${translate("workspace.current")}: tea-a`),
    );
  } finally {
    await app.close();
  }
});
const sessionCreated = (id) => ({
  createAgentSession: {
    __typename: "AgentSession",
    id,
    repo: "acme/web",
    branch: "bex-agent/fix-it",
    phase: "pending",
    status: "pending",
    createdAt: "2026-12-21T00:00:00Z",
  },
});
test("the answer to a new session closes its confirmation and shows the result, and one create is sent", async (t) => {
  const create = "MobileCreateAgentSession";
  const results = [
    "agentSessions.composer.submitted",
    ...Object.keys(translations.en.safeActions.feedback).map(
      (key) => `safeActions.feedback.${key}`,
    ),
  ];
  for (const [feedback, answer] of [
    [
      "agentSessions.composer.submitted",
      (f) => replyNotification(f, create, sessionCreated("ags-a")),
    ],
    [
      "safeActions.feedback.failed",
      (f) => refuse(f, create, new Error("Received status code 500")),
    ],
    ...[timedOut, lost].map((unanswered) => [
      "safeActions.feedback.timeoutUnknown",
      (f) => refuse(f, create, unanswered()),
    ]),
  ]) {
    const app = await openApp(t);
    const { f } = app;
    try {
      await openComposer(app);
      await React.act(async () => taskInput(f).props.onChangeText("fix it"));
      const { confirm } = await confirmSession(f);
      assert.ok(action(f, translate("safeActions.pending")), feedback);
      assert.deepEqual(await heard(t), []);

      await React.act(async () => {
        await answer(f);
        await new Promise(setImmediate);
        // A second tap, before the answer is drawn.
        confirm();
      });
      assert.deepEqual(pendingReads(f, create), [], feedback);
      // The composer itself is the modal that stays.
      assert.equal(modals(f), 1, feedback);
      assert.equal(action(f, translate("safeActions.pending")), undefined);
      assert.equal(action(f, translate("safeActions.confirm")), undefined);
      const shown = treeText(f.root);
      assert.deepEqual(
        results.filter((key) => shown.includes(translate(key))),
        [feedback],
      );
      assert.deepEqual(await heard(t), [translate(feedback)]);
      // The card that says so has a title, which a screen reader can jump to.
      const [form] = f.root.container.queryAll((node) => node.type === "Modal");
      const titles = ["agentSessions.composer.title"];
      if (feedback === results[0]) titles.push(feedback);
      assert.deepEqual(
        headings(form),
        titles.map((key) => translate(key)),
      );
    } finally {
      await app.close();
    }
  }
});
test("a task confirmed again after a timeout is the same create, and a changed one is a new create", async (t) => {
  let keys = 0;
  t.mock.method(
    adapters["expo-crypto"],
    "randomUUID",
    () => `key-${(keys += 1)}`,
  );
  const app = await openApp(t);
  const { f } = app;
  const send = async (task) => {
    await React.act(async () => taskInput(f).props.onChangeText(task));
    const { variables } = await confirmSession(f);
    return variables;
  };
  const timeOut = async () => {
    await refuse(f, "MobileCreateAgentSession", timedOut());
    // A branch that comes from the time would be another one now.
    await app.run(2);
  };
  try {
    await openComposer(app);
    const first = await send("修复登录问题");
    assert.ok(first.idempotencyKey);
    assert.match(first.branch, /^bex-agent\/session-/);
    await timeOut();
    assert.deepEqual(await send("修复登录问题"), first);
    await timeOut();

    const changed = await send("修复注册问题");
    assert.notEqual(changed.idempotencyKey, first.idempotencyKey);
    assert.notEqual(changed.branch, first.branch);
    await timeOut();
    assert.deepEqual(await send("修复注册问题"), changed);
    await replyNotification(
      f,
      "MobileCreateAgentSession",
      sessionCreated("ags-first"),
    );
    await press(f, translate("agentSessions.composer.openSession"));
    assert.deepEqual(routes, ["/sessions/ags-first"]);
  } finally {
    await app.close();
  }
});
test("a new session counts its repository for this sign-in and workspace, and the next composer reads it", async (t) => {
  const key = "agent-repo-frequency:test-session:tea-a";
  const app = await openApp(t);
  const { f } = app;
  const read = t.mock.method(
    adapters["@react-native-async-storage/async-storage"],
    "getItem",
  );
  try {
    await React.act(async () => retainRepoFrequency([key]));
    await openComposer(app);
    await React.act(async () => taskInput(f).props.onChangeText("fix it"));
    await confirmSession(f);
    await replyNotification(
      f,
      "MobileCreateAgentSession",
      sessionCreated("ags-a"),
    );
    const uses = JSON.parse(storage.get(key));
    assert.equal(uses["acme/web"].count, 1);

    await press(f, translate("agentSessions.composer.openSession"));
    read.mock.resetCalls();
    await openComposer(app);
    assert.ok(read.mock.calls.some((call) => call.arguments[0] === key));
  } finally {
    await React.act(async () => retainRepoFrequency([]));
    await app.close();
  }
});
test("a session composer whose setup cannot be read says so, and reads it again in place", async (t) => {
  const app = await openComposerWith(t, {
    MobileAgentSessionCapabilities: lost,
  });
  try {
    const failed = app.form();
    assert.ok(failed.includes(composerText("setupError")), failed);
    assert.deepEqual(await heard(t), [composerText("setupError")]);
    for (const key of ["setupTitle", "needGithub", "connectGithub"])
      assert.ok(!failed.includes(composerText(key)), key);

    await app.readAgain();
    assert.equal(app.form(), failed, "reading");
    assert.equal(app.retries(0)[0].props.disabled, true);
    await app.answer();
    assert.equal(app.form(), failed, "failed again");
    assert.equal(app.retries(0)[0].props.disabled, false);

    app.answers.MobileAgentSessionCapabilities = agentSetup;
    await app.readAgain();
    await app.answer();
    assert.ok(!app.form().includes(composerText("setupError")));
    assert.equal(app.chosen(), "web");
    await app.type("fix it");
    assert.ok(app.sendable());
  } finally {
    await app.close();
  }
});
test("a session composer asks to connect GitHub only when the server says that it is not connected", async (t) => {
  const setup = (changes) => () => ({
    agentSessionCapabilities: {
      ...agentSetup().agentSessionCapabilities,
      ready: false,
      github: {
        __typename: "AgentSessionGitHubReadiness",
        connected: true,
        accountLogin: "acme",
        installUrl: "https://github.com/apps/bex",
      },
      ...changes,
    },
  });
  const github = {
    ...setup()().agentSessionCapabilities.github,
    connected: false,
  };
  const said = ["needGithub", "connectGithub", "needModelKey", "notEnabled"];
  for (const [answer, expected, title = "setupTitle"] of [
    [setup({ github }), ["needGithub", "connectGithub"]],
    [setup({ modelKeyReady: false }), ["needModelKey"]],
    // A server without the feature reports no connection either.
    [
      setup({ enabled: false, github: { ...github, installUrl: null } }),
      ["notEnabled"],
      "notEnabledTitle",
    ],
  ]) {
    const app = await openComposerWith(t, {
      MobileAgentSessionCapabilities: answer,
    });
    try {
      const text = app.form();
      assert.deepEqual(
        said.filter((key) => text.includes(composerText(key))),
        expected,
      );
      const [form] = app.f.root.container.queryAll(
        (node) => node.type === "Modal",
      );
      assert.deepEqual(headings(form), [
        composerText("title"),
        composerText(title),
      ]);
    } finally {
      await app.close();
    }
  }
});
test("a session composer without repositories says why, and reads them again from the form or its list", async (t) => {
  for (const [why, answer] of [
    ["reposError", lost],
    ["noRepos", () => repoRows()],
  ])
    for (const from of [0, 1]) {
      const app = await openComposerWith(t, { MobileAgentRepos: answer });
      const { f } = app;
      const when = `${why}, from the ${from ? "list" : "form"}`;
      try {
        await app.type("fix it");
        assert.ok(app.form().includes(composerText(why)), when);
        assert.equal(app.sendable(), false, when);

        if (from) {
          await press(f, composerText("repo"));
          assert.ok(app.list().includes(composerText(why)), when);
          assert.ok(!app.list().includes(composerText("searchEmpty")), when);
        }
        await app.readAgain(from);
        assert.equal(app.retries(from)[0].props.disabled, true, when);
        await app.answer();
        assert.ok(app.form().includes(composerText(why)), when);

        app.answers.MobileAgentRepos = () => repoRows("acme/web");
        await app.readAgain(from);
        await app.answer();
        assert.ok(!app.form().includes(composerText(why)), when);
        assert.equal(app.retries(0).length, 0, when);
        assert.equal(taskInput(f).props.value, "fix it", when);
        assert.equal(app.chosen(), "web", when);
        assert.ok(app.sendable(), when);

        if (!from) await press(f, composerText("repo"));
        assert.ok(app.list().includes("acme/web"), when);
        const search = inputs(f).find(
          (node) => node.props.placeholder === composerText("searchRepo"),
        );
        await React.act(async () => search.props.onChangeText("zzz"));
        assert.ok(app.list().includes(composerText("searchEmpty")), when);
      } finally {
        await app.close();
      }
    }
});
test("the repository list of a session composer says nothing of its rows before they are read", async (t) => {
  const app = await openComposerWith(t);
  const { f } = app;
  try {
    // A new visit without anything read before.
    await press(f, composerText("close"));
    await f.client.clearStore();
    await press(f, composerText("new"));
    await replyNotification(f, "MobileAgentSessionCapabilities", agentSetup());
    await press(f, composerText("repo"));
    for (const key of ["reposError", "noRepos", "searchEmpty"])
      for (const text of [app.form(), app.list()])
        assert.ok(!text.includes(composerText(key)), key);
    await app.answer();
    assert.ok(app.list().includes("acme/web"));
  } finally {
    await app.close();
  }
});
test("a session composer keeps its task and choices when a later read fails, and says so until one answers", async (t) => {
  for (const name of ["MobileAgentSessionCapabilities", "MobileAgentRepos"]) {
    const app = await openComposerWith(t, {
      MobileAgentRepos: () => repoRows("acme/web", "acme/api"),
    });
    const { f, answers } = app;
    const read = answers[name];
    const shown = () => ({
      task: taskInput(f)?.props.value,
      repo: app.chosen(),
      agent: app.form().includes(composerText("agentAuto")),
      sendable: app.sendable(),
      note: app.form().includes(composerText("refreshError")),
    });
    try {
      await app.type("fix it");
      await press(f, "acme/api");
      const kept = {
        task: "fix it",
        repo: "api",
        agent: true,
        sendable: true,
        note: false,
      };
      assert.deepEqual(shown(), kept, name);

      answers[name] = lost;
      await appState("background");
      await appState("active");
      await app.answer();
      const failed = { ...kept, note: true };
      assert.deepEqual(shown(), failed, name);
      assert.deepEqual(await heard(t), [composerText("refreshError")], name);
      answers[name] = read;
      await app.readAgain();
      assert.deepEqual(shown(), failed, `${name}, reading`);
      await app.answer();
      assert.deepEqual(shown(), kept, name);
    } finally {
      await app.close();
    }
  }
});
test("reading a session composer again asks for access first while it is unconfirmed", async (t) => {
  const app = await openComposerWith(t, { MobileAgentRepos: lost });
  const { f } = app;
  try {
    // The checks go on failing, as they do on a connection that is gone.
    app.answers.MobileViewerCapabilities = lost;
    app.answers.MobileWorkspaceAccess = lost;
    for (let i = 0; f.observed.access.allows("can_create"); i += 1) {
      assert.ok(i < 80, "access runs out");
      await app.run(1);
    }
    await app.run(10);
    app.answers.MobileViewerCapabilities = everyGrant;
    app.answers.MobileWorkspaceAccess = () => ({
      ...workspaceData(),
      ...everyGrant(),
    });
    app.answers.MobileAgentRepos = () => repoRows("acme/web");
    assert.ok(app.form().includes(composerText("reposError")));
    app.asked();

    // No time passes: neither a poll nor a return of the app is what reads.
    await app.readAgain();
    await app.answer();
    assert.ok(f.observed.access.allows("can_create"));
    assert.equal(
      app.asked().filter((name) => name === "MobileAgentRepos").length,
      1,
    );
    assert.ok(!app.form().includes(composerText("reposError")));
    assert.equal(app.chosen(), "web");
  } finally {
    await app.close();
  }
});
test("a session composer opens on the repository used most, and never replaces a choice", async (t) => {
  const key = "agent-repo-frequency:test-session:tea-a";
  const uses = JSON.stringify({
    "acme/api": { count: 1, lastUsed: 2 },
    "acme/docs": { count: 3, lastUsed: 1 },
    // Used most, but no longer in the list.
    "acme/gone": { count: 9, lastUsed: 3 },
  });
  const listed = () => repoRows("acme/web", "acme/api", "acme/docs");
  for (const person of ["leaves it", "chooses first"]) {
    let answerUses;
    t.mock.method(
      adapters["@react-native-async-storage/async-storage"],
      "getItem",
      (name) =>
        name === key
          ? new Promise((resolve) => (answerUses = () => resolve(uses)))
          : Promise.resolve(storage.get(name) ?? null),
    );
    const app = await openComposerWith(t, { MobileAgentRepos: listed });
    const { f } = app;
    try {
      // The list answers before the phone's own storage does.
      assert.equal(app.chosen(), undefined, person);
      if (person === "chooses first") {
        await press(f, composerText("repo"));
        await press(f, "acme/web");
        assert.equal(app.chosen(), "web");
      }
      await React.act(async () => answerUses());
      const expected = person === "chooses first" ? "web" : "docs";
      assert.equal(app.chosen(), expected, person);

      // Another order of the list changes nothing.
      app.answers.MobileAgentRepos = () => repoRows("acme/api", "acme/web");
      await appState("background");
      await appState("active");
      await app.answer();
      assert.equal(app.chosen(), expected, person);
    } finally {
      await app.close();
      t.mock.restoreAll();
    }
  }
});
test("a tap on a wheel's row turns it to the middle, the row there is the highlighted one, and Done takes it", async (t) => {
  const native = adapters["react-native"];
  const before = { ScrollView: native.ScrollView, Animated: native.Animated };
  t.after(() => Object.assign(native, before));
  const turns = [];
  Object.assign(native, {
    // With the one method of its ref that the wheel calls.
    ScrollView: ({ ref, ...props }) => {
      React.useImperativeHandle(ref, () => ({
        scrollTo: ({ y }) => turns.push(y),
      }));
      return h("ScrollView", props);
    },
    Animated: {
      Value: class {
        setValue = () => undefined;
        stopAnimation = () => undefined;
      },
      View: "View",
      timing: () => undefined,
      parallel: () => ({ start: () => undefined }),
    },
  });
  const { Picker } = require("../../src/components/picker");
  const rows = ["one", "two", "three", "four"];
  const root = createRoot();
  const selected = [];
  const all = (matches) => root.container.queryAll(matches);
  const row = (name) =>
    all((node) => node.props.testID === `picker-item-${name}`)[0];
  const highlighted = () =>
    rows.filter((name) => {
      const [text] = row(name).queryAll((node) => node.type === "Text");
      const bold = styleOf(text).fontWeight === "600";
      assert.equal(row(name).props.accessibilityState.selected, bold, name);
      return bold;
    });
  const wheel = () => all((node) => node.type === "ScrollView")[0];
  const turnTo = (y) =>
    React.act(async () =>
      wheel().props.onScroll({ nativeEvent: { contentOffset: { y } } }),
    );
  const done = () =>
    React.act(async () =>
      all((node) => node.props.testID === "picker-confirm")[0].props.onPress(),
    );
  const open = (visible = true) =>
    React.act(async () =>
      root.render(
        h(Picker, {
          visible,
          items: rows.map((value) => ({ value, label: value })),
          selectedValue: "two",
          onSelect: ({ value }) => selected.push(value),
          onCancel: () => undefined,
        }),
      ),
    );
  try {
    await open();
    assert.deepEqual(highlighted(), ["two"]);
    const height = styleOf(row("one")).height;

    // While it turns, whatever is in the middle is highlighted.
    await swipe(row("four"));
    assert.deepEqual(turns, [3 * height]);
    await turnTo(1.6 * height);
    assert.deepEqual(highlighted(), ["three"]);
    // Done does not wait for the wheel.
    await done();
    assert.deepEqual(selected, ["four"]);
    await turnTo(3 * height);
    assert.deepEqual(highlighted(), ["four"]);

    // A finger that turns it on ends what the tap asked for.
    await React.act(async () => wheel().props.onScrollBeginDrag());
    await turnTo(-0.7 * height);
    assert.deepEqual(highlighted(), ["one"]);
    await done();
    assert.deepEqual(selected, ["four", "one"]);

    // A sideways swipe is no tap (w42-routine/029).
    await swipeFrom(100, row("three"), [30, 0], [60, 0]);
    assert.equal(turns.length, 1);
    assert.deepEqual(highlighted(), ["one"]);

    // VoiceOver has no wheel to turn.
    await React.act(async () => row("three").props.onAccessibilityTap());
    assert.deepEqual(selected, ["four", "one", "three"]);

    await open(false);
    await open();
    assert.deepEqual(highlighted(), ["two"]);
  } finally {
    await React.act(async () => root.unmount());
  }
});
