// The Sessions list and a session's page: what each session is about, and all of them.
const {
  world,
  announcements,
  appState,
  button,
  countdown,
  disabled,
  drawn,
  lost,
  minuteOf,
  openApp,
  press,
  refusal,
  rowOf,
  sessionRow,
  styleOf,
  textsIn,
  translate,
  treeText,
} = require("./harness");
const { test } = require("../harness");
const assert = require("node:assert/strict");
const React = require("react");

const textOf = (node) => treeText({ container: node });
const sessionRows = (app) =>
  app.f.root.container.queryAll(
    (node) =>
      node.type === "Pressable" &&
      textsIn(node)[0]?.children.join("").startsWith("Session "),
  );
test("a session is called by its title, or by its id, with its repository and pull request beside it", async (t) => {
  const pull = { prNumber: 7, prUrl: "https://github.com/acme/web/pull/7" };
  for (const [changes, name, rest, pullRequest] of [
    [{ title: "Fix the login" }, "Fix the login", ["acme/web"]],
    // Neither text is ever drawn as an empty line.
    [{ title: null }, "ags-a", ["acme/web"]],
    [{ title: "  " }, "ags-a", ["acme/web"]],
    [{ title: "Why did it fail?", repo: "", branch: "" }, "Why did it fail?"],
    [{ title: null, repo: "", branch: "" }, "ags-a"],
    [{ title: "A", ...pull, prState: "merged" }, "A", ["acme/web"], "Merged"],
    [{ title: "A", ...pull, prState: "closed" }, "A", ["acme/web"], "Closed"],
    [{ title: "A", ...pull, prState: "open" }, "A", ["acme/web"], "Open"],
    // Not read from GitHub yet, and a state of a newer server.
    [{ title: "A", ...pull }, "A", ["acme/web"], ""],
    [
      { title: "A", ...pull, prState: "in_queue" },
      "A",
      ["acme/web"],
      "In queue",
    ],
  ]) {
    const session = {
      ...sessionRow("acme/web"),
      branch: "bex-agent/ags-a",
      ...changes,
    };
    const app = await openApp(t, {
      changes: {
        MobileAgentSessions: () => ({ agentSessions: [session] }),
        MobileAgentSession: () => ({ agentSession: session }),
        MobileCancelAgentSession: () => ({
          cancelAgentSession: { ...session, phase: "canceling" },
        }),
      },
    });
    const what = JSON.stringify(changes);
    const state = pullRequest && ` · ${pullRequest}`;
    const number = pullRequest === undefined ? [] : [`#7${state}`];
    try {
      await app.tab("sessions");
      await app.run(1);
      const texts = textsIn(rowOf(app, name)).map((node) =>
        node.children.join(""),
      );
      const [time] = texts.filter((text) => text.includes("2026"));
      assert.deepEqual(
        texts,
        [name, ...(rest ?? []), time, ...number, "Running"],
        what,
      );

      await app.push("session");
      await app.run(1);
      const page = app.f.root.container
        .queryAll((node) => node.type === "ScrollView")
        .at(-1);
      const [heading] = textsIn(page);
      assert.equal(heading.children.join(""), name, what);
      assert.equal(heading.props.accessibilityRole, "header", what);
      // The whole title: nothing else on the phone shows it.
      assert.equal(heading.props.numberOfLines, undefined, what);
      const shown = textsIn(page).map((node) => node.children.join(""));
      assert.ok(!shown.includes(""), what);
      assert.deepEqual(
        shown.slice(1, shown.indexOf("Overview")),
        rest ? [...rest, "bex-agent/ags-a"] : [],
        what,
      );
      assert.deepEqual(
        shown.filter((text) => text.startsWith("#")),
        number,
        what,
      );

      // The confirmation names the session, also one without a repository.
      await press(app.f, translate("agentSessions.detail.cancel"));
      const [dialog] = app.f.root.container.queryAll(
        (node) => node.type === "Modal",
      );
      assert.ok(textOf(dialog).includes(name), what);
      await press(app.f, translate("safeActions.confirm"));
      await app.answer();
      assert.ok(app.asked().includes("MobileCancelAgentSession"), what);
    } finally {
      await app.close();
    }
  }
});
test("a session's state has one color, in the list and on its page", async (t) => {
  const { colorTheme } = require("../../src/common/theme").themes.light;
  for (const [phase, color] of [
    ["creating", "primary"],
    ["running", "primary"],
    ["resuming", "primary"],
    ["redispatching", "primary"],
    ["completed", "success"],
    ["failed", "error"],
    ["canceling", "mutedForeground"],
    ["canceled", "mutedForeground"],
    // Of a newer server.
    ["archived", "mutedForeground"],
  ]) {
    const session = {
      ...sessionRow("acme/web"),
      title: "Fix it",
      phase,
      failureReason: "Out of memory",
      deliveryNote: "No reviewer",
      prUrl: "https://github.com/acme/web/pull/7",
    };
    const app = await openApp(t, {
      changes: {
        MobileAgentSessions: () => ({ agentSessions: [session] }),
        MobileAgentSession: () => ({ agentSession: session }),
      },
    });
    const styleIn = (node, text) => {
      const found = textsIn(node).find((one) => one.children[0] === text);
      assert.ok(found, `${phase}: ${text}`);
      return styleOf(found);
    };
    const words = phase === "archived" ? "unknown" : phase;
    const state = translate(`agentSessions.phase.${words}`);
    try {
      await app.tab("sessions");
      await app.run(1);
      const listed = styleIn(rowOf(app, "Fix it"), state);
      assert.equal(listed.color, colorTheme[color], phase);

      await app.push("session");
      await app.run(1);
      const page = app.f.root.container
        .queryAll((node) => node.type === "ScrollView")
        .at(-1);
      assert.equal(styleIn(page, state).color, colorTheme[color], phase);
      // What went wrong has the color of the failure, and a note is a warning.
      const [note, noteColor] =
        phase === "failed"
          ? ["Out of memory", "error"]
          : ["No reviewer", "warning"];
      assert.equal(styleIn(page, note).color, colorTheme[noteColor], phase);
      const draft = styleIn(page, translate("agentSessions.detail.draftPr"));
      assert.ok(draft.marginBottom > 0, "clear of the button below it");
    } finally {
      await app.close();
    }
  }
});
test("a session's title takes two lines, and four at the largest text size", async (t) => {
  for (const [scale, lines] of [
    [1, 2],
    [3.571, 4],
  ]) {
    world.fontScale = scale;
    const app = await openApp(t, {
      changes: {
        MobileAgentSessions: () => ({
          agentSessions: [{ ...sessionRow("acme/web"), title: "Fix it" }],
        }),
      },
    });
    try {
      await app.tab("sessions");
      await app.run(1);
      const row = rowOf(app, "Fix it");
      assert.equal(drawn(row, "Fix it").lines, lines);
      // The time and the pull request share a line only where both fit.
      const time = textsIn(row).find((node) =>
        node.children.join("").includes("2026"),
      );
      assert.equal(styleOf(time.parent).flexWrap, "wrap");
    } finally {
      await app.close();
    }
  }
});
test("Load more reaches the sessions after the fiftieth, and a refresh keeps them and what they do now", async (t) => {
  const session = (n) => ({
    ...sessionRow("acme/web"),
    // The page this test opens is the one of "ags-a".
    id: n === 60 ? "ags-a" : `ags-${n}`,
    title: `Session ${n}`,
    phase: "completed",
    createdAt: minuteOf(n),
    updatedAt: minuteOf(n),
  });
  let sessions = countdown(120, 1).map(session);
  const change = (n, changes) => {
    sessions = sessions.map((row) =>
      row.title === `Session ${n}` ? { ...row, ...changes } : row,
    );
  };
  const reads = [];
  const app = await openApp(t, {
    changes: {
      MobileAgentSessions: ({ cursor, limit }) => {
        reads.push({ cursor, limit });
        const start = sessions.findIndex(({ id }) => id === cursor) + 1;
        return { agentSessions: sessions.slice(start, start + limit) };
      },
      MobileAgentSession: () => ({
        agentSession: sessions.find(({ id }) => id === "ags-a"),
      }),
    },
  });
  const { f, answers } = app;
  const shown = () =>
    sessionRows(app).map((row) =>
      Number(textsIn(row)[0].children.join("").slice("Session ".length)),
    );
  const row = (n) => textOf(rowOf(app, `Session ${n}`));
  const loadMore = translate("agentSessions.loadMore");
  try {
    await app.tab("sessions");
    await app.run(1);
    assert.deepEqual(shown(), countdown(120, 71));
    reads.length = 0;
    await app.run(31);
    // Nothing older is on the screen yet, so nothing older is read.
    assert.deepEqual(reads, [{ cursor: undefined, limit: 51 }]);

    // A page that could not be read is not the end of the list, and is said.
    const failed = translate("common.olderNotLoaded");
    const read = answers.MobileAgentSessions;
    for (const failure of [
      lost,
      () => ({ data: null, errors: [refusal("agentSessions", "INTERNAL")] }),
    ]) {
      answers.MobileAgentSessions = failure;
      announcements.length = 0;
      await press(f, loadMore);
      assert.ok(!treeText(f.root).includes(failed));
      await app.run(5);
      assert.deepEqual(shown(), countdown(120, 71));
      assert.ok(treeText(f.root).includes(`${failed} ${loadMore}`));
      assert.deepEqual(announcements, [failed]);
      assert.equal(disabled(f, loadMore), false);
    }
    answers.MobileAgentSessions = read;

    reads.length = 0;
    await press(f, loadMore);
    assert.equal(disabled(f, loadMore), true);
    await app.answer();
    assert.deepEqual(shown(), countdown(120, 21));
    assert.ok(!treeText(f.root).includes(failed));
    assert.deepEqual(reads, [{ cursor: "ags-71", limit: 51 }]);

    // A new session arrives, and an older one goes on and is merged.
    sessions = [session(121), ...sessions];
    change(40, { phase: "running", prNumber: 7, prState: "merged" });
    await app.run(31);
    assert.deepEqual(shown(), [
      40,
      ...countdown(121, 21).filter((n) => n !== 40),
    ]);
    assert.ok(row(40).includes("Running"), row(40));
    assert.ok(row(40).includes("#7 · Merged"), row(40));
    // It ends, and an older read that fails says so and keeps the rows.
    change(40, { phase: "failed" });
    await app.run(31);
    assert.deepEqual(shown(), countdown(121, 21));
    assert.ok(row(40).includes("Failed"), row(40));
    const notice = translate("agentSessions.refreshError");
    answers.MobileAgentSessions = (variables) =>
      variables.cursor ? lost() : read(variables);
    // The rows it asks for are others, because one more session arrives.
    sessions = [session(122), ...sessions];
    await app.run(35);
    assert.deepEqual(shown(), countdown(122, 21));
    assert.ok(row(40).includes("Failed"), row(40));
    assert.ok(treeText(f.root).includes(notice));
    answers.MobileAgentSessions = read;
    await app.run(35);
    assert.ok(!treeText(f.root).includes(notice));

    // What its own page has just read is on the row without another list read.
    change(60, { phase: "canceled" });
    await app.push("session");
    await app.answer();
    reads.length = 0;
    await app.back();
    // Apollo tells a query of a changed cache in the next turn of the clock.
    await React.act(async () => t.mock.timers.tick(1));
    assert.deepEqual(reads, []);
    assert.ok(row(60).includes("Canceled"), row(60));

    // A return to the app reads both parts again.
    await appState("background");
    await app.run(60);
    change(50, { phase: "failed" });
    await appState("active");
    await app.run(1);
    assert.ok(row(50).includes("Failed"), row(50));

    await press(f, loadMore);
    await app.answer();
    assert.deepEqual(shown(), countdown(122, 1));
    assert.equal(button(f.root, loadMore), undefined);
    await app.run(31);
    assert.deepEqual(shown(), countdown(122, 1));
  } finally {
    await app.close();
  }
});
