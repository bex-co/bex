// Sign-in: the browser, the callback and the code it redeems.
const {
  world,
  DISCOVER,
  InFront,
  OFFER,
  PENDING_KEY,
  SESSION_KEY,
  atBexApi,
  beginSignIn,
  discovery,
  ended,
  h,
  html,
  idToken,
  inviteLink,
  isRefresh,
  json,
  launched,
  lost,
  network,
  newServer,
  outcomeOf,
  pass,
  redeemed,
  refusing,
  resetRoute,
  revocations,
  router,
  secure,
  seed,
  settle,
  signInAs,
  signOut,
  storedSession,
  translations,
} = require("./harness");
const { mockClock, test } = require("../harness");
const assert = require("node:assert/strict");
const React = require("react");
const authorizeRequest = require("../../src/features/auth/authorize-request.json");

test("a sign-in asks Hydra for what authorize-request.json lists and nothing else", async () => {
  // scripts/auth-oauth21-e2e.sh sends that file's request to a real Hydra.
  seed({ workspace: null });
  secure.delete(SESSION_KEY);
  await launched(async (a) => {
    await a.finish();
    for (const chosen of [{}, authorizeRequest.chooseAccount]) {
      await React.act(async () => void world.auth.signIn());
      await a.finish();
      const { state, extraParams, ...request } = world.server.request;
      const { nonce, audience, ...extra } = extraParams;
      assert.ok(state && nonce && audience);
      assert.deepEqual(extra, chosen);
      assert.deepEqual(request, {
        clientId: "bex-mobile",
        redirectUri: "co.bex.mobile:/oauth2redirect",
        responseType: "code",
        scopes: authorizeRequest.scopes,
        usePKCE: true,
        codeChallengeMethod: "S256",
      });
      // Android would show an earlier page again: e2e/android/run.js.
      assert.equal(world.server.browserTask, false);
      await signOut();
      await a.finish();
    }
  });
});
test("one callback seen by two observers redeems its code once, whatever else it carries", async () => {
  for (const second of [
    (callback) => `${callback}&scope=openid`,
    (callback) => {
      const [address, query] = callback.split("?");
      return `${address}?iss=x&${query.split("&").reverse().join("&")}`;
    },
  ]) {
    seed({ workspace: null });
    secure.delete(SESSION_KEY);
    await launched(async (a) => {
      const failures = [];
      const observe = (callback) =>
        React.act(async () => {
          void world.auth
            .completeSignIn(callback)
            .catch((error) => failures.push(error.code));
        });
      await React.act(async () => void world.auth.signIn());
      await settle();
      await a.answer();
      // The exchange is in progress. Neither of these is that callback.
      await observe("co.bex.mobile:/oauth2redirect?code=c&state=other");
      await observe(world.server.callback.replace("co.bex.mobile:/", "bex://"));
      await observe(second(world.server.callback));
      await settle();
      assert.deepEqual(failures.sort(), ["invalid_redirect", "replay"]);
      assert.equal(await a.finish(), "status of tea-a loaded");
      await observe(second(world.server.callback));
      await settle();
      assert.equal(a.count("/token"), 1);
      assert.equal(failures.length, 2);
    });
  }
});
test("Deny returns to the plain sign-in screen, and every other refusal still says that sign-in failed", async (t) => {
  t.after(resetRoute);
  const refusal = (error, description) =>
    `${new URLSearchParams({ error, error_description: description })}`;
  const deny = refusal("access_denied", "The user denied the request");
  const {
    signInTitle,
    signInBody,
    signInError,
    signInExpired,
    signInAction,
    retry,
  } = translations.auth;
  const plain = `${signInTitle} ${signInBody} ${signInAction}`;
  const failed = `${signInTitle} ${signInError} ${signInAction}`;
  const cases = [
    [deny, plain],
    [
      refusal(
        "access_denied",
        "Verify your email address before signing in to other apps",
      ),
      failed,
    ],
    ["error=access_denied", failed],
    [refusal("server_error", "The user denied the request"), failed],
    [
      refusal(
        "request_unauthorized",
        "The login request has expired, please try again.",
      ),
      `${signInTitle} ${signInExpired} ${signInAction}`,
    ],
  ];

  // The sheet hands the answer to the screen that asked.
  seed({ workspace: null });
  secure.delete(SESSION_KEY);
  await launched(async (a) => {
    world.Screen = require("../../app/sign-in").default;
    await React.act(async () => world.auth.retryRestore());
    for (const [answer, screen] of cases) {
      world.server.refusal = answer;
      await a.press(signInAction);
      assert.equal(await a.finish(), screen, answer);
      assert.equal(secure.size, 1, "only the discovery document is kept");
    }
    // The same Deny with the state of another sign-in is not this person's.
    world.server.prompt = () =>
      void (world.server.callback = world.server.callback.replace(
        /state=.*/,
        "state=x",
      ));
    world.server.refusal = deny;
    await a.press(signInAction);
    assert.equal(await a.finish(), failed);
    assert.equal(a.count("/token"), 0);
  });

  // On Android the address also opens the callback's own screen, before or
  // after the sheet's answer, or in a new process.
  const routes = [];
  router.replace = (to) => routes.push(to);
  router.back = () => routes.push("back");
  for (const [answer, screen] of cases)
    for (const order of ["sheet first", "link first", "new process"]) {
      const name = `${answer}, ${order}`;
      world.Screen = undefined;
      seed({ workspace: null });
      secure.delete(SESSION_KEY);
      world.server.refusal = answer;
      router.canGoBack = () => order !== "new process";
      let asked;
      const ask = async (a) => {
        await React.act(async () => {
          asked = world.auth.signIn().catch((error) => error.code);
        });
        await a.finish();
      };
      const open = async (a) => {
        world.linkingURL = world.server.callback;
        world.Screen = require("../../app/oauth2redirect").default;
        await React.act(async () => world.auth.retryRestore());
        await a.finish();
      };
      let closeSheet = () => undefined;
      if (order !== "sheet first")
        world.server.prompt = () =>
          new Promise((resolve) => (closeSheet = resolve));
      if (order === "new process") await launched(ask);
      await launched(async (a) => {
        if (order !== "new process") await ask(a);
        await open(a);
        closeSheet();
        await settle();
        const denied = screen === plain;
        const shown = `${screen.slice(0, -signInAction.length)}${retry}`;
        if (order !== "new process")
          assert.equal((await asked) === "cancelled", denied, name);
        assert.deepEqual(
          routes.splice(0),
          !denied ? [] : order === "new process" ? ["/sign-in"] : ["back"],
          name,
        );
        if (!denied) assert.equal(a.screen(), shown, name);
        assert.equal(a.count("/token"), 0);
      });
    }
});
/**
 * Draws these routes as the root stack does: the last one is in front, the ones
 * behind it stay mounted, and the router moves between them.
 */
function openPages(...names) {
  const screens = {
    "/(app)": () => world.app.AppLayout,
    "/sign-in": () => require("../../app/sign-in").default,
    "/invite": () => world.app.InviteScreen,
    "/oauth2redirect": () => require("../../app/oauth2redirect").default,
  };
  let pages = [];
  let draw = () => undefined;
  const open = (name) => {
    pages = [...pages, { name, key: `${name} ${++world.uuids}` }];
    draw();
  };
  names.forEach(open);
  router.canGoBack = () => pages.length > 1;
  router.back = () => {
    assert.ok(pages.length > 1, "nothing to go back to");
    pages = pages.slice(0, -1);
    draw();
  };
  router.replace = (name) => {
    pages = pages.slice(0, -1);
    open(name);
  };
  world.Screen = () => {
    [, draw] = React.useReducer((count) => count + 1, 0);
    return pages.map(({ name, key }, i) => {
      const behind = i < pages.length - 1;
      return h(
        InFront.Provider,
        { key, value: !behind },
        h("Page", { behind }, h(screens[name]())),
      );
    });
  };
  return { open, names: () => pages.map(({ name }) => name) };
}

test("on Android, a sign-in ends on the screen that asked, and on Status when its answer starts the app", async (t) => {
  mockClock(t);
  t.after(resetRoute);
  const signedOut = () => {
    seed({ workspace: null });
    secure.delete(SESSION_KEY);
  };
  /** The browser's answer opens its own page, `late` once the app has it too. */
  const answerOpensPage = async (a, pages, late) => {
    if (late) await a.finish();
    world.linkingURL = world.server.callback;
    await React.act(async () => pages.open("/oauth2redirect"));
    await settle();
  };
  const { signInAction, retry } = translations.auth;
  const { signIn } = translations.invite;
  for (const [asks, label, ends] of [
    ["/invite", signIn, OFFER],
    ["/sign-in", signInAction, "redirect /(app)"],
  ])
    for (const late of [false, true]) {
      const name = `${asks}, ${late}`;
      signedOut();
      const pages = openPages("/sign-in", asks);
      world.linkingURL = asks === "/invite" ? inviteLink("1") : null;
      await launched(async (a) => {
        await a.finish();
        // The first answer is lost, and Try again leaves nothing on the way.
        const token = world.server["/token"];
        world.server["/token"] = lost;
        await a.press(label);
        await answerOpensPage(a, pages, late);
        await a.finish();
        assert.equal(pages.names().at(-1), "/oauth2redirect", name);
        await a.press(retry);
        assert.deepEqual(pages.names(), ["/sign-in", asks], name);
        world.server["/token"] = token;
        a.requests.length = 0;
        await a.press(label);
        await answerOpensPage(a, pages, late);
        const shown = await a.finish();
        assert.equal(world.auth.state.status, "signedIn", name);
        assert.deepEqual(pages.names(), ["/sign-in", asks], name);
        assert.ok(shown.endsWith(ends), `${name}: ${shown}`);
        assert.equal(a.count("/token"), 1, name);
        assert.deepEqual(redeemed(a), [], name);
      });
    }

  // The system ended the app while the browser was open.
  world.linkingURL = await killedInTheBrowser();
  const started = openPages("/oauth2redirect");
  await launched(async (a) => {
    assert.equal(await a.finish(), "status of tea-a loaded");
    assert.deepEqual(started.names(), ["/(app)"]);
  });

  // An invitation opens on top before the sign-in is done, and stays there.
  signedOut();
  const pages = openPages("/sign-in");
  await launched(async (a) => {
    await a.finish();
    await a.press(signInAction);
    await answerOpensPage(a, pages, false);
    await React.act(async () => pages.open("/invite"));
    await a.finish();
    assert.equal(world.auth.state.status, "signedIn");
    assert.equal(pages.names().at(-1), "/invite");
    await React.act(async () => router.back());
    assert.deepEqual(pages.names(), ["/sign-in"]);
    assert.equal(a.screen(), "redirect /(app)");
  });
});
test("an app that Android ended starts at the link that brought it back", (t) => {
  t.after(resetRoute);
  const { redirectSystemPath } = require("../../app/+native-intent");
  const home = "bex:///";
  const opens = (told, last, initial = true) => {
    world.linkingURL = last;
    return redirectSystemPath({ path: told, initial });
  };
  const callback = "co.bex.mobile:/oauth2redirect?code=c&state=ended";
  const service = "bex://services/srv-a";
  assert.equal(opens(home, null), home);
  // The router is told of the app's first start: from the icon, or by a link.
  assert.equal(opens(home, callback), callback);
  assert.equal(opens(service, `${callback}-2`), `${callback}-2`);
  assert.equal(opens(home, inviteLink("7")), "/invite");
  // One link in the running app, and one whose event came while Android built
  // the screens again: they start at it, or it would be lost.
  assert.equal(opens(service, service, false), service);
  assert.equal(opens(home, service), service);
  // bex-launcher has made expo-linking forget what was opened before that.
  assert.equal(opens(home, null), home);
});
test("a callback at another address is refused unredeemed, and one that failed can be tried again", async () => {
  seed({ workspace: null });
  secure.delete(SESSION_KEY);
  await launched(async (a) => {
    // The browser is open when the system ends the app.
    world.server.prompt = () => new Promise(() => undefined);
    await React.act(async () => void world.auth.signIn());
    await settle();
    await a.finish();
  });
  const { callback } = world.server;
  await launched(async (a) => {
    const complete = async (address) => {
      const done = world.auth.completeSignIn(address).then(
        () => "signed in",
        (error) => error.code,
      );
      await settle();
      await a.finish();
      return done;
    };
    for (const address of [
      callback.replace("co.bex.mobile:/", "bex://"),
      callback.replace("co.bex.mobile:/", "https://dashboard.bex.co/"),
      callback.replace("oauth2redirect", "oauth2redirect/x"),
    ])
      assert.equal(await complete(address), "invalid_redirect", address);
    assert.deepEqual(a.requests, []);
    world.server[DISCOVER] = lost;
    assert.equal(await complete(callback), "offline");
    world.server[DISCOVER] = () => json(discovery());
    assert.equal(await complete(callback), "signed in");
    assert.equal(a.count("/token"), 1);
  });
});
const isExchange = ({ form }) =>
  form?.get("grant_type") === "authorization_code";
/** A stored session that could not open, and a sign-in the app died under. */
async function killedInTheBrowser() {
  seed({ workspace: null });
  world.server["/token"] = lost;
  world.server[DISCOVER] = lost;
  await launched(async (a) => {
    await a.finish();
    assert.equal(world.auth.state.status, "expired");
    Object.assign(world.server, newServer());
    world.server.prompt = () => new Promise(() => undefined);
    await React.act(async () => void world.auth.signIn());
    await a.finish();
  });
  world.server.prompt = undefined;
  assert.ok(secure.has(PENDING_KEY));
  return world.server.callback;
}
const complete = (callback) =>
  outcomeOf(() => world.auth.completeSignIn(callback));
/** A sign-in whose page the person leaves, with this told to the app. */
async function leftPage(a, how) {
  world.server.prompt = async () => how;
  const { result } = await beginSignIn();
  await a.finish();
  world.server.prompt = undefined;
  assert.equal(await result, "cancelled");
  assert.equal(world.auth.state.status, "signedOut");
  return world.server.callback;
}
test("on Android, a page that was made small still signs in, once and only its own sign-in", async () => {
  const signedOut = async (check) => {
    seed({ workspace: null });
    secure.delete(SESSION_KEY);
    await launched(async (a) => {
      await a.finish();
      const answered = async (callback) => {
        const { result } = await complete(callback);
        await a.finish();
        return result;
      };
      await check(a, answered);
    });
  };
  await signedOut(async (a, answered) => {
    const callback = await leftPage(a, "dismiss");
    for (const wrong of ["state=other", ""])
      assert.equal(
        await answered(callback.replace(/state=.*/, wrong)),
        "replay",
      );
    assert.equal(a.count("/token"), 0);
    assert.equal(await answered(callback), "signed in");
    assert.ok(!secure.has(PENDING_KEY));
    await signOut();
    await a.finish();
    assert.equal(await answered(callback), "replay");
    assert.equal(a.count("/token"), 1);
  });
  // Deny ends it.
  await signedOut(async (a, answered) => {
    const callback = await leftPage(a, "dismiss");
    const deny = new URLSearchParams({
      error: "access_denied",
      error_description: "The user denied the request",
    });
    assert.equal(
      await answered(callback.replace("code=c", `${deny}`)),
      "cancelled",
    );
    assert.equal(await answered(callback), "replay");
    assert.equal(a.count("/token"), 0);
  });
  // The next sign-in takes its place.
  await signedOut(async (a, answered) => {
    const before = await leftPage(a, "dismiss");
    const callback = await leftPage(a, "dismiss");
    assert.equal(await answered(before), "replay");
    assert.equal(a.count("/token"), 0);
    assert.equal(await answered(callback), "signed in");
  });
  // An iPhone says that the person closed the page.
  await signedOut(async (a, answered) => {
    const callback = await leftPage(a, "cancel");
    assert.ok(!secure.has(PENDING_KEY));
    assert.equal(await answered(callback), "replay");
    assert.equal(a.count("/token"), 0);
  });
});
test("an answer is taken for as long as Hydra gives one, and a later one says that it took too long", async (t) => {
  mockClock(t);
  const minute = 60_000;
  for (const [minutes, outcome] of [
    [31, "signed in"],
    [36, "expired"],
  ]) {
    const callback = await killedInTheBrowser();
    world.server["/token"] = refusing(world.server["/token"]);
    await launched(async (a) => {
      await a.finish();
      assert.equal(world.auth.state.status, "signedOut");
      t.mock.timers.setTime(Date.now() + minutes * minute);
      const seen = [await complete(callback), await complete(callback)];
      await a.finish();
      for (const { result } of seen) assert.equal(await result, outcome);
      assert.ok(!secure.has(PENDING_KEY));
      assert.equal(
        a.requests.filter(isExchange).length,
        outcome === "expired" ? 0 : 1,
      );
    });
  }
});
test("signing out while a callback is being completed stays signed out", async (t) => {
  mockClock(t);
  t.after(resetRoute);
  const routes = [];
  router.replace = (to) => routes.push(to);
  router.back = () => routes.push("back");
  router.canGoBack = () => true;
  world.linkingURL = await killedInTheBrowser();
  world.server["/userinfo"] = lost;
  await launched(async (a) => {
    world.Screen = require("../../app/oauth2redirect").default;
    while (!world.inFlight.some(isExchange)) await a.answer();
    assert.ok(!secure.has(PENDING_KEY), "spent before it is sent");
    const [exchange] = world.inFlight.splice(
      world.inFlight.findIndex(isExchange),
      1,
    );
    // The stored session opens first, and its screens replace the callback's.
    world.Screen = undefined;
    world.server["/userinfo"] = newServer()["/userinfo"];
    await network("offline");
    await network("online");
    assert.equal(await a.finish(), "status of tea-a loaded");
    await signOut();
    await a.finish();
    a.requests.length = 0;
    const answer = world.server["/token"]();
    const { access_token: token } = await answer.clone().json();
    await React.act(async () => exchange.resolve(answer));
    await settle();
    assert.equal(await a.finish(), "redirect /sign-in");
    assert.equal(storedSession(), null);
    assert.deepEqual(ended(a), [`/v1/oauth/revoke Bearer ${token}`]);
    assert.deepEqual(routes, [], "nobody is moved");
    // The next sign-in still asks which account.
    await signInAs(a, "user");
    assert.equal(world.server.screenHint, "select_account");
  });
});
test("one callback is redeemed once, also when the old session is refused meanwhile", async (t) => {
  mockClock(t);
  // The first observer still waits for the endpoints, or has sent the code.
  for (const point of [DISCOVER, "/token"]) {
    const callback = await killedInTheBrowser();
    world.server["/token"] = lost;
    if (point === DISCOVER) world.server[DISCOVER] = lost;
    await launched(async (a) => {
      await a.finish();
      assert.equal(world.auth.state.status, "expired");
      Object.assign(world.server, newServer());
      world.server["/token"] = refusing(world.server["/token"]);
      // The restore first: a sign-in waits for the document it fetches.
      await React.act(async () => void world.auth.retryRestore());
      await settle();
      const first = await complete(callback);
      const held = world.inFlight.filter(
        (request) => request.name === point && !isRefresh(request),
      );
      assert.equal(held.length, 1, point);
      world.inFlight = world.inFlight.filter(
        (request) => !held.includes(request),
      );
      await a.finish();
      assert.equal(world.auth.state.status, "signedOut");
      const second = await complete(callback);
      world.inFlight.push(...held);
      assert.equal(await a.finish(), "status of tea-a loaded");
      assert.equal(await first.result, "signed in");
      assert.equal(await second.result, "replay");
      assert.equal(a.requests.filter(isExchange).length, 1, point);
    });
  }
});
test("a sign-in that fails after its code was exchanged ends the grant it got", async () => {
  const token = (changes) => async () => {
    const answer = await newServer()["/token"]().json();
    return json({ ...answer, ...changes() });
  };
  const idTokenWith = (changes) =>
    token(() => ({ id_token: idToken(changes) }));
  for (const [point, answer, code] of [
    ["/userinfo", () => html(503), "offline"],
    ["/userinfo", lost, "offline"],
    ["/userinfo", () => json({}), "invalid_response"],
    // Not the person the ID token names.
    ["/userinfo", () => json({ sub: "someone-else" }), "invalid_response"],
    ["/token", token(() => ({ id_token: undefined })), "invalid_response"],
    ["/token", token(() => ({ refresh_token: undefined })), "invalid_response"],
    ["/token", idTokenWith({ nonce: "another" }), "invalid_response"],
    ["/token", idTokenWith({ sub: undefined }), "invalid_response"],
  ]) {
    seed({ workspace: null });
    secure.delete(SESSION_KEY);
    world.server[point] = answer;
    await launched(async (a) => {
      await a.finish();
      const { result } = await beginSignIn();
      await a.finish();
      const name = `${point} ${answer}`;
      assert.equal(await result, code, name);
      assert.equal(world.auth.state.status, "signedOut");
      assert.equal(storedSession(), null);
      assert.deepEqual(revocations(a), [atBexApi("access-2")], name);
    });
  }
});
test("a sign-in asks UserInfo once more when the answer broke off", async () => {
  for (const broken of [lost, () => html(503)]) {
    seed({ workspace: null });
    secure.delete(SESSION_KEY);
    const { "/userinfo": userInfo } = world.server;
    world.server["/userinfo"] = () => {
      world.server["/userinfo"] = userInfo;
      return broken();
    };
    await launched(async (a) => {
      await a.finish();
      const { result } = await beginSignIn();
      assert.equal(await a.finish(), "status of tea-a loaded");
      assert.equal(await result, "signed in");
      assert.equal(a.count("/userinfo"), 2);
      assert.equal(a.count("/token"), 1);
      assert.deepEqual(revocations(a), []);
    });
  }
});
test("a sign-in the phone cannot store ends, and so does the session it was to replace", async (t) => {
  mockClock(t);
  for (const before of ["expired", "signedOut"]) {
    seed({ workspace: null });
    if (before === "signedOut") secure.delete(SESSION_KEY);
    world.server["/token"] = lost;
    await launched(async (a) => {
      await a.finish();
      assert.equal(world.auth.state.status, before);
      Object.assign(world.server, newServer());
      a.requests.length = 0;
      world.storeRefuses = (_, key) => key === SESSION_KEY;
      const { result } = await beginSignIn();
      await a.finish();
      // Its last write, and then its removal of what was stored before.
      for (let pause = 0; pause < 24; pause += 1) await pass(t, 250);
      assert.equal(await a.finish(), "redirect /sign-in");
      assert.equal(await result, "storage");
      assert.deepEqual(
        revocations(a).sort(),
        before === "expired"
          ? [atBexApi("access-1"), atBexApi("access-2")]
          : [atBexApi("access-2")],
      );
      // The other observer of the callback does not open the ended grant.
      world.storeRefuses = undefined;
      assert.equal(
        await (
          await complete(world.server.callback)
        ).result,
        "replay",
      );
      assert.equal(await a.finish(), "redirect /sign-in");
      // The sign-in that failed says it. A session that ended says it itself.
      assert.equal(world.auth.state.unsaved, before === "expired" || undefined);
      await signInAs(a, "user");
    });
  }
});
test("a finished callback is answered for 30 s, and not once its session was refreshed", async (t) => {
  mockClock(t);
  const after = (ms) => t.mock.timers.setTime(Date.now() + ms);
  /** A session its own callback has just opened. */
  const signedInBy = async (a) => {
    await React.act(async () => void world.auth.signIn());
    while (!world.inFlight.some(({ name }) => name === "/userinfo"))
      await a.answer();
    // However long the exchange takes, its second observer shares it.
    after(31_000);
    const second = await complete(world.server.callback);
    assert.equal(await a.finish(), "status of tea-a loaded");
    assert.equal(await second.result, "signed in");
    after(29_000);
    assert.equal(
      await (
        await complete(world.server.callback)
      ).result,
      "signed in",
    );
    assert.equal(a.requests.filter(isExchange).length, 1);
  };
  const restore = async (a) => {
    await React.act(async () => void world.auth.retryRestore());
    await settle();
    await a.finish();
  };
  for (const [name, refreshToken, status, expire] of [
    [
      "refreshed, then the network went",
      "refresh-3",
      "expired",
      async (a) => {
        await restore(a);
        assert.equal(world.auth.state.status, "signedIn");
        world.server["/token"] = lost;
        await restore(a);
      },
    ],
    [
      "not refreshed, and the time is up",
      "refresh-2",
      "signedIn",
      async () => after(1_000),
    ],
  ]) {
    seed({ workspace: null });
    secure.delete(SESSION_KEY);
    await launched(async (a) => {
      await a.finish();
      await signedInBy(a);
      await expire(a);
      assert.equal(world.auth.state.status, status, name);
      a.requests.length = 0;
      assert.equal(
        await (
          await complete(world.server.callback)
        ).result,
        "replay",
      );
      await a.finish();
      assert.equal(world.auth.state.status, status, name);
      assert.equal(storedSession().refreshToken, refreshToken, name);
      assert.deepEqual(a.requests, [], name);
    });
  }
});
test("a refresh of the old session leaves the sign-in that replaces it to both its observers", async (t) => {
  mockClock(t);
  const callback = await killedInTheBrowser();
  world.server["/token"] = lost;
  await launched(async (a) => {
    await a.finish();
    assert.equal(world.auth.state.status, "expired");
    const { "/token": token } = newServer();
    world.server["/token"] = (request) =>
      isRefresh(request) ? lost() : token(request);
    const first = await complete(callback);
    while (!world.inFlight.some(isExchange)) await a.answer();
    await React.act(async () => void world.auth.retryRestore());
    await settle();
    assert.ok(world.inFlight.some(isRefresh));
    const second = await complete(callback);
    assert.equal(await a.finish(), "status of tea-a loaded");
    assert.equal(await first.result, "signed in");
    assert.equal(await second.result, "signed in");
    assert.equal(a.requests.filter(isExchange).length, 1);
  });
});
test("a sign-out forgets a sign-in left open in the browser, and a refused session does not", async (t) => {
  mockClock(t);
  let callback = await killedInTheBrowser();
  await launched(async (a) => {
    assert.equal(await a.finish(), "status of tea-a loaded");
    await signOut();
    assert.ok(!secure.has(PENDING_KEY));
    await a.finish();
    a.requests.length = 0;
    assert.equal(await (await complete(callback)).result, "replay");
    assert.equal(await a.finish(), "redirect /sign-in");
    assert.deepEqual(a.requests, []);
  });
  callback = await killedInTheBrowser();
  world.server["/token"] = refusing(world.server["/token"]);
  await launched(async (a) => {
    assert.equal(await a.finish(), "redirect /sign-in");
    const { result } = await complete(callback);
    assert.equal(await a.finish(), "status of tea-a loaded");
    assert.equal(await result, "signed in");
  });
});
test("a sign-out before the browser opens keeps it closed", async () => {
  seed({ workspace: null });
  await launched(async (a) => {
    await a.finish();
    world.server.prompt = () => assert.fail("the browser opened");
    let result;
    await React.act(async () => {
      result = world.auth.signIn().catch((error) => error.code);
    });
    await settle();
    assert.deepEqual(
      world.inFlight.map(({ name }) => name),
      [DISCOVER],
    );
    await signOut();
    assert.equal(await a.finish(), "redirect /sign-in");
    assert.equal(await result, "cancelled");
    assert.ok(!secure.has(PENDING_KEY));
  });
});
test("a sign-in over a session with an unconfirmed rotation revokes that too", async (t) => {
  mockClock(t);
  // The rotation waits for UserInfo, or its answer is still on the way.
  for (const point of ["held", "/token"]) {
    seed({ workspace: null });
    world.server[point === "held" ? "/userinfo" : "/token"] = lost;
    await launched(async (a) => {
      await a.finish();
      assert.equal(world.auth.state.status, "expired");
      Object.assign(world.server, newServer());
      let rotation;
      if (point === "/token") {
        await React.act(async () => void world.auth.retryRestore());
        await settle();
        [rotation] = world.inFlight.splice(0);
        assert.equal(rotation.name, "/token");
      }
      a.requests.length = 0;
      await signInAs(a, "user");
      if (rotation) {
        const answer = { access_token: "access-late", expires_in: 900 };
        world.server["/userinfo"] = lost;
        await React.act(async () => rotation.resolve(json(answer)));
        await settle();
        await a.finish();
      }
      const revoked = ended(a).map((line) => line.split(" ").at(-1));
      const other = rotation ? "access-late" : "access-2";
      assert.deepEqual(revoked.sort(), ["access-1", other].sort(), point);
      assert.equal(world.auth.state.status, "signedIn");
      // The callback of this sign-in still converges for a late observer.
      const late = await complete(world.server.callback);
      assert.equal(await late.result, "signed in");
    });
  }
});
test("a sign-in callback keeps its address until its screen is left", async (t) => {
  mockClock(t);
  t.after(resetRoute);
  const callback = await killedInTheBrowser();
  // Everything but the address is right, and a parameter names an invite.
  const elsewhere = `${callback.replace("co.bex.mobile:/", "bex://")}&invite=${"1".repeat(32)}`;
  world.server["/token"] = refusing(world.server["/token"]);
  world.linkingURL = elsewhere;
  await launched(async (a) => {
    // On Android the screen may open after the stored session was refused.
    await a.finish();
    assert.equal(world.auth.state.status, "signedOut");
    assert.equal(world.linkingURL, elsewhere);
    const show = async (screen) => {
      world.Screen = screen;
      await React.act(async () => world.auth.retryRestore());
      return a.finish();
    };
    const { default: OAuthRedirect } = require("../../app/oauth2redirect");
    const shown = await show(OAuthRedirect);
    assert.ok(shown.includes(translations.auth.signInError), shown);
    assert.ok(!a.requests.some(isExchange));
    assert.equal(world.linkingURL, elsewhere);
    await show(undefined);
    assert.equal(world.linkingURL, null);
  });
});
