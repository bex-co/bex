// Logs: the viewer, its filters and its search.
const {
  world,
  accessData,
  accessTitle,
  adapters,
  appState,
  assertLogsKept,
  button,
  capabilityData,
  fixture,
  healthyAnswers,
  heard,
  inputs,
  leaveAndReturn,
  lines,
  lost,
  mockPollClock,
  openLayout,
  openLogs,
  press,
  searchLogs,
  serviceRow,
  setClock,
  swipeFrom,
  translate,
  treeText,
  workspaceData,
} = require("./harness");
const { test } = require("../harness");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const React = require("react");
const { dataBoundary } = require("../../src/common/apollo/data-boundary");
const { LogSession } = require("../../src/features/logs/log-session");
const {
  classifyLogError,
  SSEParser,
} = require("../../src/features/logs/sse-parser");
const { LogViewer } = require("../../src/features/logs/log-viewer");

test("LogViewer renders ANSI display vectors cleanly, colours Render forms, and searches with textMode=display (w32/094)", async () => {
  const vectorsPath = path.resolve(
    __dirname,
    "../../../lego/backend/internal/logs/testdata/display-text-vectors.json",
  );
  const vectors = JSON.parse(fs.readFileSync(vectorsPath, "utf8"));
  const historyCalls = [];
  const subscribeCalls = [];
  const logLines = vectors.map((v, index) => ({
    id: `vec-${index}`,
    message: v.in,
    timestamp: `2026-11-23T12:00:${String(index % 60).padStart(2, "0")}.000Z`,
    labels: [],
  }));
  const session = new LogSession({
    history: async (filters) => {
      historyCalls.push(filters);
      return {
        logs: [...logLines].reverse(),
        hasMore: false,
      };
    },
    subscribe: async (filters) => {
      subscribeCalls.push(filters);
      return { close: () => undefined };
    },
  });
  const exactText = (node) =>
    typeof node === "string"
      ? node
      : (node.children ?? []).map(exactText).join("");

  const f = await fixture(() =>
    React.createElement(LogViewer, { resource: "srv-a", session }),
  );
  try {
    await f.reply("MobileWorkspaces", workspaceData());
    await f.reply("MobileViewerCapabilities", capabilityData());

    const messageNodes = f.root.container.queryAll(
      (node) => node.type === "Text" && node.props.selectable === true,
    );
    assert.equal(messageNodes.length, vectors.length);
    for (let i = 0; i < vectors.length; i++) {
      const rendered = exactText(messageNodes[i]);
      assert.equal(rendered, vectors[i].want, vectors[i].name);
      assert.equal(rendered.includes("\u001b"), false, vectors[i].name);
      assert.equal(/\[[0-9;]*m/.test(rendered), false, vectors[i].name);
      assert.equal(rendered.includes("(B"), false, vectors[i].name);
    }

    const renderForms = [
      {
        name: "Render platform step (w32/m576)",
        color: "#1d4ed8",
        words: "Deploying...",
        wordsColored: false,
      },
      {
        name: "Render platform success (w32/m576)",
        color: "#15803d",
        words: "Your service is live",
        wordsColored: false,
      },
      {
        name: "Render platform failure (w32/m576)",
        color: "#b91c1c",
        words: "Exited with status 1",
        wordsColored: true,
      },
      {
        name: "Render build shell (w32/m576)",
        color: "#1d4ed8",
        words: "Downloading cache...",
        wordsColored: false,
      },
      {
        name: "Render build runtime (w32/m576)",
        color: "#1d4ed8",
        words: "Uploading build...",
        wordsColored: false,
      },
      {
        name: "Render build runtime success (w32/m576)",
        color: "#15803d",
        words: "Build successful",
        wordsColored: false,
      },
      {
        name: "Render instance (w32/m576)",
        color: "#15803d",
        words: "Running 'node main.js'",
        wordsColored: false,
      },
    ];
    for (const form of renderForms) {
      const idx = vectors.findIndex((v) => v.name === form.name);
      assert.ok(idx >= 0, form.name);
      const spans = messageNodes[idx].queryAll(
        (node) => node.type === "Text" && node !== messageNodes[idx],
      );
      const markerSpan = spans.find((n) => exactText(n).includes("==>"));
      const wordsSpan = spans.find((n) => exactText(n).includes(form.words));
      assert.equal(markerSpan.props.style.color, form.color, form.name);
      assert.equal(markerSpan.props.style.fontWeight, "600", form.name);
      assert.equal(wordsSpan.props.style.fontWeight, "600", form.name);
      assert.equal(
        wordsSpan.props.style.color,
        form.wordsColored ? form.color : undefined,
        form.name,
      );
    }

    assert.equal(historyCalls[0].text, undefined);
    assert.equal(historyCalls[0].textMode, undefined);
    assert.equal(subscribeCalls[0].textMode, undefined);

    const searchInput = f.root.container.queryAll(
      (node) => node.type === "TextInput",
    )[0];
    await searchLogs(f, "==> Deploying...");
    assert.equal(historyCalls.at(-1).text, "==> Deploying...");
    assert.equal(historyCalls.at(-1).textMode, "display");
    assert.equal(subscribeCalls.at(-1).text, "==> Deploying...");
    assert.equal(subscribeCalls.at(-1).textMode, "display");

    await React.act(async () => {
      searchInput.props.onChangeText("   ");
    });
    assert.equal(historyCalls.at(-1).text, undefined);
    assert.equal(historyCalls.at(-1).textMode, undefined);
  } finally {
    await f.close();
  }
});
test("logs keep their search, pause and lines while access is checked again", async () => {
  const { f, reads, session } = await openLogs();
  try {
    const before = reads.histories.length;
    await appState("inactive");
    // A system prompt over the app: the screen under it is as it was.
    assertLogsKept(f);
    assert.ok(treeText(f.root).includes(`private line ${before}`));
    assert.equal(accessTitle(f), null);
    assert.ok(reads.streams.every((stream) => stream.closed));
    await leaveAndReturn(f);
    assert.equal(accessTitle(f), null);
    assertLogsKept(f);
    assert.equal(reads.histories.length, before, "nothing is read unconfirmed");
    await f.reply("MobileWorkspaceAccess", accessData());
    assertLogsKept(f);
    assert.equal(reads.histories.length, before + 1);
    assert.equal(reads.histories.at(-1).text, "private");
    assert.equal(reads.streams.filter((stream) => !stream.closed).length, 1);
    assert.ok(treeText(f.root).includes(`private line ${before}`));
    // Still paused: the missed line is counted, and shown once following.
    assert.ok(!treeText(f.root).includes(`private line ${before + 1}`));
    assert.ok(treeText(f.root).includes(`${translate("logs.follow")} (1)`));
    await React.act(async () => session.setPaused(false));
    const text = treeText(f.root);
    assert.ok(text.includes(`private line ${before}`), text);
    assert.ok(text.includes(`private line ${before + 1}`), text);
  } finally {
    await f.close();
  }
});
test("every log filter opens a stream only where bex-api has one, and Pre-deploy and Build read on without", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const streams = JSON.parse(
    fs.readFileSync(
      path.resolve(
        __dirname,
        "../../../lego/backend/internal/logs/testdata/live-tail-types.json",
      ),
      "utf8",
    ),
  );
  let opened = [];
  let lines = [];
  let stream;
  const session = new LogSession({
    history: async () => ({ logs: lines, hasMore: false }),
    subscribe: async ({ types }, callbacks) => {
      opened.push(types?.join() ?? "all");
      stream = callbacks;
      return { close: () => undefined };
    },
  });
  const f = await fixture(() =>
    React.createElement(LogViewer, { resource: "srv-a", session }),
  );
  const status = () =>
    f.root.container
      .queryAll((node) => node.type === "Text")
      .map((node) => node.children.join(""));
  try {
    await f.reply("MobileWorkspaces", workspaceData());
    await f.reply("MobileViewerCapabilities", capabilityData());
    const offered = Object.keys(translate("logs.type"));
    const chips = offered.filter((type) =>
      button(f.root, translate(`logs.type.${type}`)),
    );
    assert.deepEqual(chips, offered);
    // The view opens on All, so it comes last.
    for (const type of [...chips.filter((name) => name !== "all"), "all"]) {
      opened = [];
      await press(f, translate(`logs.type.${type}`));
      const live = streams[type] ?? type === "all";
      if (type === "build") {
        assert.ok(!status().includes(translate("logs.phase.live")));
        await React.act(async () => t.mock.timers.tick(4_000));
      }
      assert.deepEqual(opened, live ? [type] : [], type);
      assert.equal(status().includes(translate("logs.phase.live")), live, type);
    }

    await press(f, translate("logs.type.predeploy"));
    assert.ok(status().includes(translate("logs.phase.polling")));
    assert.ok(!status().includes(translate("logs.unavailable")));
    lines = [
      {
        id: "step",
        message: "migrating",
        timestamp: "2026-12-23T12:00:00Z",
        labels: [],
      },
    ];
    await React.act(async () => t.mock.timers.tick(5_000));
    assert.ok(treeText(f.root).includes("migrating"));
    lines = null;
    await React.act(async () => t.mock.timers.tick(5_000));
    assert.ok(treeText(f.root).includes("migrating"));
    assert.ok(status().includes(translate("logs.unavailable")));

    lines = [];
    await press(f, translate("logs.type.build"));
    const [noBuild] = new SSEParser().feed(
      'event: error\ndata: "no running build is available to follow"\n\n',
    );
    await React.act(async () => stream.onError(noBuild.error));
    assert.ok(status().includes(translate("logs.phase.polling")));
    assert.ok(!status().includes(translate("logs.unavailable")));
  } finally {
    await f.close();
  }
});
test("log search waits for a pause in typing and keeps the lines until the results are in", async (t) => {
  t.mock.timers.enable({
    apis: ["Date", "setTimeout"],
    now: 1_800_000_000_000,
  });
  const histories = [];
  let tails = 0;
  const session = new LogSession({
    history: (filters) =>
      new Promise((resolve, reject) => {
        histories.push({
          filters,
          fail: () => reject(new Error("lost")),
          answer: (message) =>
            resolve({
              logs: [
                {
                  id: message,
                  message,
                  timestamp: "2026-12-21T12:00:00Z",
                  labels: [],
                },
              ],
              hasMore: false,
            }),
        });
      }),
    subscribe: async () => {
      tails += 1;
      return { close: () => undefined };
    },
  });
  const f = await fixture(() =>
    React.createElement(LogViewer, { resource: "srv-a", session }),
  );
  const type = (text) =>
    React.act(async () => inputs(f)[0].props.onChangeText(text));
  const wait = (ms) => React.act(async () => t.mock.timers.tick(ms));
  const last = (method, message) =>
    React.act(async () => histories.at(-1)[method](message));
  const shows = (text) => treeText(f.root).includes(text);
  try {
    await f.reply("MobileWorkspaces", workspaceData());
    await f.reply("MobileViewerCapabilities", capabilityData());
    assert.equal(histories.length, 1, "the first load does not wait");
    await last("answer", "first result");

    for (const text of ["t", "ti", "tim", "time", "timeo", "timeou"]) {
      await type(text);
      await wait(299);
    }
    await type("timeout");
    await wait(299);
    assert.equal(histories.length, 1);
    await wait(1);
    assert.equal(histories.length, 2);
    assert.equal(histories[1].filters.text, "timeout");
    assert.ok(shows("first result"));
    assert.ok(shows(translate("logs.updating")));
    await last("answer", "timeout result");
    assert.ok(shows("timeout result"));
    assert.ok(!shows("first result"));
    assert.ok(!shows(translate("logs.updating")));
    assert.equal(tails, 2);

    await type("timeouts");
    await press(f, translate("logs.type.build"));
    assert.equal(histories.length, 3, "a type is applied at once");
    assert.deepEqual(histories[2].filters.types, ["build"]);
    assert.equal(histories[2].filters.text, "timeouts");
    assert.ok(!shows("timeout result"));
    await last("answer", "build result");
    await wait(300);
    assert.equal(histories.length, 3, "the text went with the type");

    await type("");
    assert.equal(histories.length, 4, "clearing the search does not wait");
    assert.equal(histories[3].filters.text, undefined);
    assert.ok(shows("build result"));
    await last("fail");
    assert.ok(!shows("build result"));
    assert.ok(shows(translate("logs.unavailable")));
    assert.deepEqual(await heard(t), [translate("logs.unavailable")]);

    await type("late");
    await React.act(async () => dataBoundary.reset("tea-a"));
    await wait(1_000);
    assert.equal(histories.length, 4, "a reset drops the waiting search");
  } finally {
    await f.close();
    t.mock.timers.reset();
  }
});
test("with the keyboard open one tap on a type chooses it, searches for what was typed and closes the keyboard", async () => {
  adapters["react-native"].Keyboard.dismiss = () => {
    world.focusedField = null;
  };
  const asked = [];
  const session = new LogSession({
    history: async (filters) => {
      asked.push(filters);
      return { logs: [], hasMore: false };
    },
    subscribe: async () => ({ close: () => undefined }),
  });
  const f = await fixture(() =>
    React.createElement(LogViewer, { resource: "srv-a", session }),
  );
  const chip = (type) => button(f.root, translate(`logs.type.${type}`));
  const chosen = (type) => chip(type).props.accessibilityState.selected;
  try {
    await f.reply("MobileWorkspaces", workspaceData());
    await f.reply("MobileViewerCapabilities", capabilityData());
    for (const [type, typed] of [
      ["request", ""],
      ["build", "timeout"],
    ]) {
      world.focusedField = inputs(f)[0];
      await React.act(async () => inputs(f)[0].props.onChangeText(typed));
      assert.equal(chosen(type), false);
      await swipeFrom(100, chip(type));
      assert.equal(chosen(type), true);
      assert.deepEqual(asked.at(-1).types, [type]);
      assert.equal(asked.at(-1).text, typed || undefined);
      assert.ok(!world.focusedField, "the lines have the keyboard's room");
    }
  } finally {
    await f.close();
  }
});
test("a log search reads operators where lines have them, and an empty one says what to type", async () => {
  const reads = [];
  const streams = [];
  let refusal;
  const session = new LogSession({
    history: async (filters) => {
      reads.push(filters);
      if (refusal) throw classifyLogError(400, refusal);
      return { logs: [], hasMore: false };
    },
    subscribe: async (filters) => {
      streams.push(filters);
      return { close: () => undefined };
    },
  });
  const viewer = (requests) => () =>
    React.createElement(LogViewer, {
      resource: "srv-a",
      session,
      initialType: "app",
      requests,
    });
  const f = await fixture(viewer(true));
  const asked = (filters) =>
    Object.fromEntries(
      ["types", "text", "level", "method", "statusCode", "path", "instance"]
        .filter((name) => filters.at(-1)[name])
        .map((name) => [name, filters.at(-1)[name]]),
    );
  const shows = (key, values) =>
    treeText(f.root).includes(translate(`logs.${key}`, values));
  const requestOperators = "level, method, status_code, host, path, instance";
  const requestHint = { type: translate("logs.type.request") };
  try {
    await f.reply("MobileWorkspaces", workspaceData());
    await f.reply("MobileViewerCapabilities", capabilityData());
    assert.ok(shows("empty"), "no search, no advice");
    assert.ok(!shows("emptySearch"));
    assert.ok(inputs(f)[0].props.placeholder.includes("level:error"));

    // App lines have a level and an instance. A path stays text, and the
    // screen says where to search for it.
    await searchLogs(f, "level:error instance:18cfc path:/zzz* boom");
    const onApp = {
      types: ["app"],
      text: "path:/zzz* boom",
      level: ["error"],
      instance: ["srv-a-18cfc"],
    };
    assert.deepEqual(asked(reads), onApp);
    assert.deepEqual(asked(streams), onApp);
    assert.ok(shows("emptySearch"));
    assert.ok(
      shows("searchHelp", {
        fields: "level, instance",
        example: "level:error",
      }),
    );
    assert.ok(shows("searchRequests", requestHint));

    await searchLogs(f, "status_code:404 method:POST path:/zzz*");
    for (const [chip, types] of [
      ["request", { types: ["request"] }],
      ["all", {}],
    ]) {
      await press(f, translate(`logs.type.${chip}`));
      const onRequests = {
        ...types,
        method: ["POST"],
        statusCode: ["404"],
        path: ["/zzz*"],
      };
      assert.deepEqual(asked(reads), onRequests);
      assert.deepEqual(asked(streams), onRequests);
      assert.ok(
        shows("searchHelp", {
          fields: requestOperators,
          example: "path:/orders*",
        }),
      );
      assert.ok(!shows("searchRequests", requestHint));
      assert.ok(inputs(f)[0].props.placeholder.includes("path:/orders*"));
    }

    // A build line names no instance.
    await searchLogs(f, "level:error instance:18cfc");
    await press(f, translate("logs.type.build"));
    assert.deepEqual(asked(reads), {
      types: ["build"],
      text: "instance:18cfc",
      level: ["error"],
    });

    refusal =
      "bad request: invalid path filter: a /…/ value must be an RE2 regular expression (missing closing ])";
    await press(f, translate("logs.type.all"));
    await searchLogs(f, "path:/[/");
    assert.ok(shows("invalidSearch"));
    assert.ok(!shows("unavailable"));
    // An instance is one id: bex-api refuses a pattern of them.
    refusal = "invalid instance ID";
    await searchLogs(f, "instance:18*");
    assert.deepEqual(asked(reads), { instance: ["18*"] });
    assert.ok(shows("invalidSearch"));
    refusal = undefined;

    // A service or a plan without request lines is not sent to look there.
    await f.update(viewer(false));
    await searchLogs(f, "path:/zzz");
    assert.deepEqual(asked(reads), { text: "path:/zzz" });
    assert.ok(shows("emptySearch"));
    assert.ok(!shows("searchRequests", requestHint));
  } finally {
    await f.close();
  }
});
test("the lines of an open log follow the phone's time zone, and are not read again", async () => {
  const { f, reads } = await openLogs();
  const times = () => treeText(f.root).match(/\d\d:\d\d:\d\d\.\d{3}/g);
  try {
    const { length } = reads.histories;
    for (const [timeZone, want] of [
      ["America/Los_Angeles", /^04:00:0\d\.000$/],
      ["Asia/Kolkata", /^17:30:0\d\.000$/],
    ]) {
      await setClock({ timeZone, uses24hourClock: false });
      assert.equal(times().length, 1);
      assert.match(times()[0], want);
    }
    assertLogsKept(f);
    assert.equal(reads.histories.length, length);
  } finally {
    await f.close();
  }
});
test("a log line's time is above the message at large text sizes", async () => {
  const { StyleSheet } = adapters["react-native"];
  const layout = async (scale) => {
    world.fontScale = scale;
    const { f } = await openLogs();
    try {
      const message = f.root.container.queryAll(
        (node) => node.type === "Text" && node.props.selectable === true,
      )[0];
      const [time] = message.parent.children;
      return {
        line: StyleSheet.flatten([message.parent.props.style]),
        time: StyleSheet.flatten([time.props.style]),
      };
    } finally {
      world.fontScale = 1;
      await f.close();
    }
  };
  const normal = await layout(1);
  assert.equal(normal.line.flexDirection, "row");
  // Sized by its text, never narrower: nothing to wrap in.
  assert.equal(normal.time.width, undefined);
  assert.equal(normal.time.flexShrink, 0);
  assert.equal((await layout(3)).line.flexDirection, "column");
});
test("a service's log search takes the operators of its type and its workspace's plan", async () => {
  const realFetch = globalThis.fetch;
  let read;
  globalThis.fetch = async (url) => {
    read = new URL(url).searchParams;
    return new Response(JSON.stringify({ logs: [], hasMore: false }));
  };
  try {
    for (const [type, plan, sent] of [
      [
        "web_service",
        "pro",
        { level: "error", path: "/x", instance: "srv-a-18cfc" },
      ],
      [
        "web_service",
        "hobby",
        { level: "error", text: "path:/x", instance: "srv-a-18cfc" },
      ],
      ["cron_job", "pro", { level: "error", text: "path:/x instance:18cfc" }],
    ]) {
      const layout = await openLayout({
        ...healthyAnswers(),
        MobileWorkspaces: () => {
          const { workspaces } = workspaceData();
          return { workspaces: workspaces.map((row) => ({ ...row, plan })) };
        },
        MobileServiceSupervision: () => serviceRow({ type }),
      });
      try {
        await layout.link("/services/srv-a/logs");
        await layout.answer();
        await press(layout, translate("logs.type.all"));
        await searchLogs(layout, "level:error path:/x instance:18cfc");
        assert.deepEqual(
          Object.fromEntries(
            ["level", "text", "path", "instance"]
              .filter((name) => read.has(name))
              .map((name) => [name, read.get(name)]),
          ),
          sent,
          `${type} on ${plan}`,
        );
      } finally {
        await layout.close();
      }
    }
  } finally {
    globalThis.fetch = realFetch;
  }
});
test("a service's logs carry its name, and offer no filter that its type leaves empty", async (t) => {
  const realFetch = globalThis.fetch;
  let read;
  globalThis.fetch = async (url) => {
    read = new URL(url).searchParams;
    return new Response(JSON.stringify({ logs: [], hasMore: false }));
  };
  const every = Object.keys(translate("logs.type"));
  const subtitle = ({ root }) => {
    const shown = lines(root.container);
    return shown[shown.indexOf(translate("logs.title")) + 1];
  };
  try {
    for (const [type, offered, opensOn] of [
      ["static_site", ["all", "build"], "build"],
      ["cron_job", ["all", "app", "build"], "app"],
      ["private_service", ["all", "app", "build", "predeploy"], "app"],
      ["background_worker", ["all", "app", "build", "predeploy"], "app"],
      ["web_service", every, "app"],
    ]) {
      const layout = await openLayout({
        ...healthyAnswers(),
        MobileServiceSupervision: () => serviceRow({ type }),
      });
      const chip = (name) =>
        button(layout.root, translate(`logs.type.${name}`));
      const selected = () =>
        every.filter((name) => chip(name)?.props.accessibilityState.selected);
      try {
        await layout.link("/services/srv-a/logs");
        await layout.answer();
        await React.act(() => new Promise((done) => setTimeout(done, 0)));
        assert.deepEqual(every.filter(chip), offered, type);
        assert.equal(subtitle(layout), "Web", type);
        assert.deepEqual(selected(), [opensOn], type);
        assert.deepEqual(read.getAll("type"), [opensOn], type);
        await press(layout, translate("logs.type.all"));
        assert.deepEqual(selected(), ["all"], type);
      } finally {
        await layout.close();
      }
    }
    mockPollClock(t);
    const unread = await openLayout({
      ...healthyAnswers(),
      MobileServiceSupervision: lost,
    });
    try {
      await unread.link("/services/srv-a/logs");
      await unread.answer();
      assert.equal(subtitle(unread), "srv-a", "its id until the name is read");
      assert.deepEqual(await heard(t), [translate("logs.unavailable")]);
    } finally {
      await unread.close();
    }
  } finally {
    globalThis.fetch = realFetch;
  }
});
/** The live streams of the page, each ended by hand. */
class Stream {
  static opened = [];
  responseText = "";
  open() {}
  setRequestHeader() {}
  send() {
    Stream.opened.push(this);
  }
  abort() {
    this.onload = undefined;
  }
  end(status, responseText = "") {
    return React.act(async () => {
      Object.assign(this, { status, responseText });
      this.onload?.();
    });
  }
}
test("the logs of a service that was deleted say so after one retry, and a lost connection still reconnects", async (t) => {
  mockPollClock(t);
  const realFetch = globalThis.fetch;
  const gone = JSON.stringify({
    id: "not_found",
    message: "not found: service: srv-a",
  });
  let history;
  globalThis.fetch = async () => history();
  globalThis.XMLHttpRequest = Stream;
  const empty = () =>
    new Response(JSON.stringify({ logs: [], hasMore: false }));
  const deleted = () => new Response(gone, { status: 404 });
  const wait = (ms) => React.act(async () => t.mock.timers.tick(ms));
  const opened = async () => {
    history = empty;
    Stream.opened = [];
    const layout = await openLayout({
      ...healthyAnswers(),
      MobileServiceSupervision: () => serviceRow(),
    });
    await layout.link("/services/srv-a/logs");
    await layout.answer();
    await wait(1);
    assert.equal(Stream.opened.length, 1);
    return {
      ...layout,
      says: (key) => layout.text().includes(translate(key)),
    };
  };
  const assertMissing = async (page) => {
    // The message takes the page's place: its own error was never in view.
    assert.deepEqual(await heard(t), []);
    assert.ok(page.says("service.notFoundTitle"), page.text());
    assert.ok(page.says("common.backToStatus"));
    assert.ok(!page.says("logs.title"));
  };
  try {
    // bex-api ends the stream of a deleted service, and refuses the next one.
    const followed = await opened();
    try {
      await Stream.opened[0].end(200);
      assert.ok(followed.says("logs.phase.reconnecting"));
      await wait(1_000);
      await Stream.opened[1].end(404, gone);
      await assertMissing(followed);
      await wait(60_000);
      assert.equal(Stream.opened.length, 2, "nothing asks again");
    } finally {
      await followed.close();
    }

    // Pre-deploy has no stream: its reads go on, and one of them says it.
    const read = await opened();
    try {
      await press(read, translate("logs.type.predeploy"));
      assert.ok(read.says("logs.phase.polling"));
      history = deleted;
      await wait(5_000);
      await assertMissing(read);
    } finally {
      await read.close();
    }

    // Deleted before the page's first read of its lines.
    const late = await opened();
    try {
      history = deleted;
      await press(late, translate("logs.type.all"));
      await assertMissing(late);
    } finally {
      await late.close();
    }

    // Neither a lost connection nor a proxy's own 404 is an answer.
    const cut = await opened();
    try {
      for (const [attempt, [status, body]] of [
        [0],
        [404, "404 page not found"],
        [404, '{"message":"not found"}'],
      ].entries()) {
        await Stream.opened.at(-1).end(status, body);
        assert.ok(cut.says("logs.phase.reconnecting"), cut.text());
        assert.ok(cut.says("logs.unavailable"));
        assert.ok(!cut.says("service.notFoundTitle"));
        // Not when the stream breaks: it mostly follows again at once.
        assert.deepEqual(
          await heard(t),
          attempt === 1 ? [translate("logs.unavailable")] : [],
        );
        await wait(1_000 * 2 ** attempt - 1_000);
        assert.equal(Stream.opened.length, attempt + 2);
      }
      assert.ok(cut.says("logs.phase.live"));
      assert.ok(!cut.says("logs.unavailable"));
    } finally {
      await cut.close();
    }
  } finally {
    globalThis.fetch = realFetch;
    delete globalThis.XMLHttpRequest;
  }
});
