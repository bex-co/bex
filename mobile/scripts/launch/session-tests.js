// The session: a refresh and a rotation of its tokens, and what UserInfo confirms.
const {
  world,
  DISCOVER,
  ISSUER,
  OPENING,
  access,
  appState,
  ended,
  h,
  html,
  json,
  launched,
  lost,
  network,
  newServer,
  pass,
  pressBack,
  seed,
  settle,
  signInAs,
  signOut,
  storedDiscovery,
  storedSession,
  translations,
  until,
  waitsForToken,
  watch,
  workspaces,
} = require("./harness");
const { evenWaits, mockClock, test } = require("../harness");
const assert = require("node:assert/strict");
const React = require("react");

test("a refused refresh token signs out at once; any other error keeps the session", async (t) => {
  mockClock(t);
  seed();
  world.server["/token"] = () => json({ error: "invalid_grant" }, 400);
  await launched(async (a) => {
    assert.equal(await a.finish(), "redirect /sign-in");
    assert.deepEqual(a.waves, [[DISCOVER, "/token"]]);
    assert.equal(storedSession(), null);
  });
  // The endpoint moved, but the old one gave a real answer: no second try.
  seed({ document: storedDiscovery({ tokenEndpoint: `${ISSUER}/old` }) });
  world.server["/old"] = () => json({ error: "invalid_grant" }, 400);
  await launched(async (a) => {
    await a.finish();
    assert.equal(a.count("/token"), 0);
    assert.equal(storedSession(), null);
  });
  for (const answer of [
    () => json({ message: "not found" }, 404),
    () => json({ error: "Not Found" }, 404),
    () => html(503),
    lost,
  ]) {
    seed();
    world.server["/token"] = answer;
    await launched(async (a) => {
      await a.finish();
      assert.equal(world.auth.state.status, "expired");
      assert.equal(a.count("/token"), 1, "the endpoint did not change");
      assert.equal(storedSession().refreshToken, "refresh-1");
      world.server["/token"] = newServer()["/token"];
      await React.act(async () => void world.auth.retryRestore());
      await settle();
      assert.equal(await a.finish(), "status of tea-b loaded");
    });
  }
});
test("a rotated token waits for UserInfo and is not rotated again", async (t) => {
  mockClock(t);
  for (const answer of [
    () => json({ message: "not found" }, 404),
    () => html(503),
    lost,
  ]) {
    seed();
    world.server["/userinfo"] = answer;
    await launched(async (a) => {
      await a.finish();
      assert.equal(world.auth.state.status, "expired");
      assert.equal(a.count("/token"), 1);
      assert.ok(!a.requests.some(({ name }) => name.startsWith("Mobile")));
      assert.ok(storedSession(), "the session stays");
      world.server["/userinfo"] = newServer()["/userinfo"];
      await React.act(async () => void world.auth.retryRestore());
      await settle();
      assert.equal(await a.finish(), "status of tea-b loaded");
      assert.equal(a.count("/token"), 1);
      assert.equal(storedSession().refreshToken, "refresh-2");
    });
  }
});
test("a rotated token that expired unconfirmed is replaced with its own refresh token", async (t) => {
  mockClock(t);
  seed();
  world.server["/userinfo"] = () => html(503);
  await launched(async (a) => {
    await a.finish();
    t.mock.timers.setTime(Date.now() + 900_000);
    world.server["/userinfo"] = newServer()["/userinfo"];
    await React.act(async () => void world.auth.retryRestore());
    await settle();
    assert.equal(await a.finish(), "status of tea-b loaded");
    assert.deepEqual(
      a.requests
        .filter(({ name }) => name === "/token")
        .map(({ form }) => form.get("refresh_token")),
      ["refresh-1", "refresh-2"],
    );
    assert.equal(storedSession().refreshToken, "refresh-3");
  });
});
test("an app that ends before UserInfo answers starts with the token it was given", async (t) => {
  mockClock(t);
  // It ends while it waits, or after no answer came.
  for (const answered of [false, true]) {
    seed();
    const { "/userinfo": userInfo, "/token": token } = world.server;
    let newest = 1;
    // As Hydra does a minute after it replaced a token.
    world.server["/token"] = ({ form }) => {
      if (form.get("refresh_token") !== `refresh-${newest}`)
        return json({ error: "invalid_grant" }, 400);
      newest += 1;
      return token();
    };
    world.server["/userinfo"] = lost;
    for (const start of [1, 2])
      await launched(async (a) => {
        await until(a, "/userinfo");
        if (answered) await a.finish();
        const { accessToken, refreshToken } = storedSession();
        assert.equal(refreshToken, `refresh-${start + 1}`);
        assert.equal(accessToken, "access-1", "not the unconfirmed one");
        for (const screen of a.screens)
          assert.ok([OPENING, "redirect /sign-in"].includes(screen), screen);
        assert.ok(!a.requests.some(({ name }) => name.startsWith("Mobile")));
      });
    world.server["/userinfo"] = userInfo;
    await launched(async (a) => {
      assert.equal(await a.finish(), "status of tea-b loaded");
      assert.equal(storedSession().refreshToken, "refresh-4");
      assert.equal(storedSession().accessToken, "access-4");
    });
  }
});
test("another subject from UserInfo ends the session before anything protected", async () => {
  seed();
  world.server["/userinfo"] = () => json({ sub: "someone-else" });
  await launched(async (a) => {
    assert.equal(await a.finish(), "redirect /sign-in");
    assert.ok(!a.requests.some(({ name }) => name.startsWith("Mobile")));
    assert.equal(storedSession(), null);
  });
});
test("signing out during a refresh revokes the new token and keeps none", async () => {
  const confirmed = newServer()["/userinfo"];
  for (const [point, userInfo] of [
    ["/token", confirmed],
    ["/userinfo", confirmed],
    // Unconfirmed, the token never leaves the transport by itself.
    ["/token", lost],
    ["/userinfo", lost],
  ]) {
    seed();
    await launched(async (a) => {
      await a.finish();
      a.requests.length = 0;
      world.server["/userinfo"] = userInfo;
      await React.act(async () => void world.auth.retryRestore());
      await settle();
      if (point === "/userinfo") await a.answer();
      assert.ok(world.inFlight.some(({ name }) => name === point));
      await signOut();
      await a.finish();
      const revoked = ended(a).map((line) => line.split(" ").at(-1));
      assert.ok(revoked.includes("access-3"), `${point}: ${revoked}`);
      assert.equal(a.screen(), "redirect /sign-in");
      assert.equal(storedSession(), null);
      // Nothing held: the next refresh starts from the new session's token.
      a.requests.length = 0;
      await signInAs(a, "user");
      await React.act(async () => void world.auth.retryRestore());
      await settle();
      await a.finish();
      const rotated = a.requests.filter(({ name }) => name === "/token").at(-1);
      assert.equal(rotated.form.get("refresh_token"), "refresh-4");
    });
  }
});
test("a 401 and a lost refresh keep the session, which opens again online", async (t) => {
  mockClock(t);
  const unauthorized = () =>
    json({ errors: [{ message: "unauthorized" }] }, 401);
  seed();
  await launched(async (a) => {
    await a.finish();
    world.server.MobileWorkspaceAccess = unauthorized;
    world.server["/token"] = lost;
    world.server[DISCOVER] = lost;
    await appState("background", "active");
    await a.finish();
    assert.equal(world.auth.state.status, "expired");
    assert.equal(storedSession().refreshToken, "refresh-2");
    assert.equal(a.count("/v1/oauth/revoke"), 0);
    await network("offline");
    Object.assign(world.server, newServer());
    await network("online");
    assert.equal(await a.finish(), "status of tea-b loaded");
  });
  seed();
  await launched(async (a) => {
    await a.finish();
    world.server.MobileWorkspaceAccess = unauthorized;
    world.server["/token"] = () => json({ error: "invalid_grant" }, 400);
    await appState("background", "active");
    await a.finish();
    assert.equal(world.auth.state.status, "signedOut");
    assert.equal(storedSession(), null);
  });
});
test("a cron run that waits for a token is not sent once its caller gave up", async () => {
  for (const givesUp of [false, true]) {
    seed();
    const grants = access();
    const [view] = grants.viewerCapabilities.grants;
    grants.viewerCapabilities.grants.push({ ...view, action: "can_operate" });
    world.server.MobileWorkspaceAccess = () =>
      json({ data: { ...workspaces("tea-a", "tea-b"), ...grants } });
    world.server.MobileRunCronJob = () => json({ data: { runCronJob: null } });
    await launched(async (a) => {
      await a.finish();
      const { apolloClient } = require("../../src/common/apollo/apollo-client");
      const {
        MobileRunCronJobDocument: mutation,
      } = require("../../src/generated-graphql");
      const caller = new AbortController();
      let result;
      void apolloClient
        .mutate({
          mutation,
          variables: { id: "crn-a" },
          context: { fetchOptions: { signal: caller.signal } },
        })
        .then(
          () => (result = "answered"),
          (error) => (result = error.name),
        );
      await settle();
      const userInfo = await waitsForToken(a, "MobileRunCronJob");
      if (givesUp) caller.abort();
      userInfo.resolve(json({ sub: "user" }));
      await settle();
      await a.finish();
      assert.equal(a.count("MobileRunCronJob"), givesUp ? 0 : 1);
      assert.equal(result, givesUp ? "AbortError" : "answered");
    });
  }
});

// --- A session that is closed while its pages are open (ADR012 §8b) ---
const { auth: said } = translations;
const UNANSWERED = `${said.unansweredTitle} ${said.unansweredBody} ${said.retry}`;
const OFFLINE = `${said.expiredTitle} ${said.expiredBody} ${said.retry}`;
const HOUR = 3_600_000;
const TYPED = /fix the build/;
/** A page that polls, with a text typed on it and one more in a modal over it. */
function Draft() {
  const [text, setText] = React.useState("");
  const { selected } = world.app.useWorkspace();
  world.app.useQuery(world.app.MobileResourceStatusDocument, {
    variables: { ownerId: selected.id },
    fetchPolicy: "no-cache",
    pollInterval: world.app.useForegroundPollInterval(),
  });
  world.type = setText;
  const { Modal, TextInput } = world.app;
  return h(
    React.Fragment,
    null,
    h("Text", null, `page ${text}`),
    h(
      Modal,
      { onRequestClose: () => world.native.push("closed the modal") },
      h("Text", null, `modal ${text}`),
      h(TextInput, { value: text }),
    ),
    h(TextInput, { value: text, autoCorrect: false }),
  );
}
/** The modal's field and the page's. */
const fields = (a) => a.views((node) => node.type === "TextInput");
const OPEN = "status of tea-b loaded page fix the build modal fix the build";
const noAnswer = {
  "a 500": () => html(500),
  "a cut connection": lost,
};
/** What asks for a new token, and nothing of a workspace. */
const RENEWAL = [DISCOVER, "/token", "/userinfo"];
const texts = (a) =>
  a
    .views((node) => node.type === "Text")
    .map((node) => node.children.join(""))
    .join("\n");
const clock = (t) => {
  mockClock(t);
  evenWaits(t);
};
/**
 * Types on a page, then lets the token end while no refresh is answered.
 * `typesIn` is the field that has the keyboard then.
 */
async function closed(
  t,
  run,
  { answer = noAnswer["a 500"], typesIn = 0 } = {},
) {
  seed();
  world.Page = Draft;
  await launched(async (a) => {
    await a.finish();
    await React.act(async () => world.type("fix the build"));
    fields(a)[typesIn].props.onFocus();
    assert.ok(world.focusedField);
    assert.equal(a.screen(), OPEN);
    t.mock.timers.setTime(Date.now() + HOUR);
    world.server["/token"] = answer;
    a.screens.length = 0;
    // The next poll meets it.
    while (world.auth.state.status === "signedIn") {
      await pass(t, 1_000);
      await a.finish();
    }
    assert.equal(world.auth.state.status, "expired");
    a.requests.length = 0;
    await run(a);
  });
}

test("a refresh that fails while the token still works closes nothing", async (t) => {
  mockClock(t);
  for (const [name, answer] of Object.entries(noAnswer)) {
    seed();
    await launched(async (a) => {
      await a.finish();
      const comeBack = async () => {
        a.requests.length = 0;
        a.screens.length = 0;
        await appState("background", "active");
        await a.finish();
        assert.equal(world.auth.state.status, "signedIn", name);
        assert.deepEqual(a.screens, ["status of tea-b loaded"], name);
      };
      t.mock.timers.setTime(Date.now() + 880_000);
      world.server["/token"] = answer;
      await comeBack();
      assert.ok(a.count("/token") > 0, "it was asked for ahead of time");
      assert.deepEqual(
        a.requests
          .filter((asked) => asked.name.startsWith("Mobile"))
          .map(({ bearer }) => bearer),
        ["Bearer access-2", "Bearer access-2"],
      );
      world.server["/token"] = newServer()["/token"];
      await comeBack();
      assert.equal(a.count("/token"), 1, "and is asked for again");
    });
  }
});
test("a closed session covers its pages, asks for a token alone, and opens where it was", async (t) => {
  clock(t);
  for (const answer of Object.values(noAnswer))
    await closed(
      t,
      async (a) => {
        assert.equal(a.screen(), UNANSWERED);
        assert.ok(!a.screens.some((s) => /Restricted|redirect/.test(s)));
        const mounted = world.stackMounts;
        assert.deepEqual(await watch(t, a, 100), [1, 2, 4, 8, 16, 32, 62, 92]);
        assert.deepEqual(
          a.requests.filter((asked) => !RENEWAL.includes(asked.name)),
          [],
        );
        world.server["/token"] = newServer()["/token"];
        a.screens.length = 0;
        assert.deepEqual(await watch(t, a, 30), [22]);
        assert.deepEqual(a.screens, [UNANSWERED, OPEN]);
        assert.equal(world.stackMounts, mounted);
        assert.equal(a.count("MobileWorkspaceAccess"), 1, "access is checked");
        const read = a.count("MobileResourceStatus");
        await watch(t, a, 40);
        assert.ok(a.count("MobileResourceStatus") > read, "the polls go on");
        assert.equal(a.screen(), OPEN);
      },
      { answer },
    );
});
test("a closed session takes the keyboard from the field that had it, and nothing is typed into what it covers", async (t) => {
  clock(t);
  for (const typesIn of [0, 1])
    await closed(
      t,
      async (a) => {
        const open = [
          { value: "fix the build", editable: true, autoCorrect: undefined },
          { value: "fix the build", editable: true, autoCorrect: false },
        ];
        const now = () =>
          fields(a).map(
            ({ props: { value, editable = true, autoCorrect } }) => ({
              value,
              editable,
              autoCorrect,
            }),
          );
        assert.equal(world.focusedField, null);
        now().forEach((field, index) => {
          assert.equal(field.editable, false);
          assert.equal(field.value, open[index].value);
          // Android's keyboard lets go of a field when this changes.
          assert.notEqual(field.autoCorrect, open[index].autoCorrect);
        });
        world.server["/token"] = newServer()["/token"];
        await a.press(said.retry);
        await a.finish();
        assert.deepEqual(now(), open);
        assert.equal(world.focusedField, null, "only a tap opens it again");
      },
      { typesIn },
    );
});
test("what a closed session covers is neither seen nor read out, in the app and in a modal", async (t) => {
  clock(t);
  await closed(t, async (a) => {
    // It is all there, and nobody gets it.
    assert.match(texts(a), TYPED);
    const hidden = ({ props }) =>
      props.accessibilityElementsHidden === true &&
      props.importantForAccessibility === "no-hide-descendants" &&
      Object.assign({}, ...props.style).opacity === 0;
    const [app, modal, ...others] = a.views(hidden);
    assert.deepEqual(others, []);
    assert.equal(modal.parent.parent.type, "Modal");
    for (const covered of [app, modal]) {
      const { children } = covered.parent;
      const cover = children[children.indexOf(covered) + 1];
      const [{ props }] = cover.queryAll(({ type }) => type === "SafeAreaView");
      assert.deepEqual(cover.props.style, {
        position: "absolute",
        top: 0,
        right: 0,
        bottom: 0,
        left: 0,
      });
      const { backgroundColor } = Object.assign({}, ...props.style);
      assert.match(backgroundColor, /^#[0-9a-f]{6}$/i, "nothing shows through");
    }
    world.server["/token"] = newServer()["/token"];
    await a.press(said.retry);
    await a.finish();
    assert.deepEqual(a.views(hidden), []);
  });
});
test("a closed session waits while the app is left or offline, and is asked for at once on the return", async (t) => {
  clock(t);
  await closed(t, async (a) => {
    for (const [leave, back, says] of [
      [() => appState("background"), () => appState("active"), UNANSWERED],
      [() => network("offline"), () => network("online"), OFFLINE],
    ]) {
      await leave();
      await a.finish();
      a.requests.length = 0;
      assert.equal(a.screen(), says);
      assert.deepEqual(await watch(t, a, 120), []);
      assert.deepEqual(a.requests, []);
      await back();
      assert.equal(a.screen(), UNANSWERED);
      assert.ok(world.inFlight.some(({ name }) => name === "/token"));
      await a.finish();
      assert.equal(world.auth.state.status, "expired");
    }
    await appState("background");
    world.server["/token"] = newServer()["/token"];
    await appState("active");
    assert.equal(await a.finish(), OPEN);
  });
});
test("Try again opens a closed session at once, and Back leaves the app and closes no page", async (t) => {
  clock(t);
  await closed(t, async (a) => {
    world.native.length = 0;
    await pressBack();
    const [modal] = a.views(({ type }) => type === "Modal");
    await React.act(async () => modal.props.onRequestClose());
    assert.deepEqual(world.native, ["left the app", "left the app"]);
    await a.press(said.retry);
    await a.finish();
    assert.equal(a.screen(), UNANSWERED);
    world.server["/token"] = newServer()["/token"];
    await a.press(said.retry);
    assert.equal(await a.finish(), OPEN);
    world.native.length = 0;
    await React.act(async () => modal.props.onRequestClose());
    await pressBack();
    assert.deepEqual(world.native, ["closed the modal"]);
  });
});
test("a closed session that is refused or logged out loses its pages and tokens at once", async (t) => {
  clock(t);
  for (const end of [
    async (a) => {
      world.server["/token"] = () => json({ error: "invalid_grant" }, 400);
      await watch(t, a, 1);
    },
    // Before any answer: a dead network must not hold it open.
    signOut,
  ])
    await closed(t, async (a) => {
      a.screens.length = 0;
      await end(a);
      assert.equal(storedSession(), null);
      assert.doesNotMatch(texts(a), TYPED);
      assert.deepEqual(
        a.views(({ type }) => type === "Modal"),
        [],
      );
      assert.equal(a.screen(), "redirect /sign-in");
      assert.deepEqual(
        a.screens.filter((screen) => screen !== UNANSWERED),
        [OPENING, "redirect /sign-in"],
      );
      await a.finish();
      a.requests.length = 0;
      await watch(t, a, 60);
      await appState("background", "active");
      assert.deepEqual([a.requests, world.inFlight], [[], []]);
    });
});
test("another account that signs in over a closed session gets none of its pages", async (t) => {
  clock(t);
  await closed(t, async (a) => {
    a.screens.length = 0;
    const { sessionId } = storedSession();
    world.server["/token"] = newServer()["/token"];
    await signInAs(a, "someone-else");
    assert.equal(storedSession().subject, "someone-else");
    assert.notEqual(storedSession().sessionId, sessionId);
    assert.doesNotMatch(texts(a), TYPED);
    assert.ok(!a.screens.some((screen) => TYPED.test(screen)));
    // Its own first workspace, not the one that was open.
    assert.equal(a.screen(), "status of tea-a loaded page  modal");
  });
});
test("a start whose refresh fails shows nothing of a workspace, and opens by itself", async (t) => {
  clock(t);
  seed();
  world.server["/token"] = lost;
  await launched(async (a) => {
    await a.finish();
    await watch(t, a, 10);
    assert.deepEqual(a.screens, [OPENING, "redirect /sign-in"]);
    assert.ok(a.requests.every(({ name }) => RENEWAL.includes(name)));
    assert.equal(world.stackMounts, 0);
    world.server["/token"] = newServer()["/token"];
    await watch(t, a, 30);
    assert.equal(a.screen(), "status of tea-b loaded");
  });
});
