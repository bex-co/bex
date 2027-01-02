// The sign-in and invitation screens.
const {
  world,
  accessData,
  adapters,
  disabled,
  fixture,
  followRedirects,
  headings,
  healthyAnswers,
  heard,
  linking,
  openLayout,
  press,
  readyInvite,
  routes,
  stops,
  translate,
  treeText,
} = require("./harness");
const { test } = require("../harness");
const assert = require("node:assert/strict");
const React = require("react");
const { getStateFromPath } = require("expo-router/build/fork/getStateFromPath");

test("canceling sign-in returns to the plain screen; a failure still says so", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const { default: SignInScreen } = require("../../app/sign-in");
  const { InviteScreen } = require("../../src/features/invites/invite-screen");
  const { AuthFailure } = require("../../src/features/auth/errors");
  let outcome;
  world.auth = {
    state: { status: "signedOut" },
    signIn: () => Promise.reject(outcome),
  };
  for (const [Screen, area, actionKey] of [
    [SignInScreen, "auth", "auth.signInAction"],
    [InviteScreen, "invite", "invite.signIn"],
  ]) {
    const f = await fixture(() => React.createElement(Screen));
    const attempt = async (error) => {
      outcome = error;
      await press(f, translate(actionKey));
      assert.equal(disabled(f, translate(actionKey)), false);
      return treeText(f.root);
    };
    try {
      const body = `${area}.signInBody`;
      const failed = `${area}.signInError`;
      let before = body;
      for (const [error, shown] of [
        [new AuthFailure("cancelled"), body],
        // The invitation is still there, whatever went wrong.
        [
          new AuthFailure("offline"),
          area === "auth" ? "auth.signInOffline" : failed,
        ],
        [new Error("unexpected"), failed],
        [new AuthFailure("storage"), "auth.signInUnsaved"],
        // A cancel after a failure clears the failure.
        [new AuthFailure("cancelled"), body],
      ]) {
        const text = await attempt(error);
        // Here a failure follows its press at once, so the same one again is no news.
        assert.deepEqual(
          await heard(t),
          [body, before].includes(shown) ? [] : [translate(shown)],
        );
        before = shown;
        for (const key of [body, failed, "auth.signInUnsaved"])
          assert.equal(text.includes(translate(key)), key === shown, text);
        assert.ok(text.includes(translate(shown)), text);
      }
    } finally {
      await f.close();
    }
  }
  // Nobody signed out: the phone could not keep the session.
  world.auth = { state: { status: "signedOut", unsaved: true } };
  const f = await fixture(() => React.createElement(SignInScreen));
  const text = treeText(f.root);
  await f.close();
  assert.ok(text.includes(translate("auth.signInUnsaved")), text);
  assert.ok(!text.includes(translate("auth.signInBody")), text);
  world.auth = {};
});
test("a full-screen message scrolls between margins, and every invitation has a way out", async () => {
  const { default: SignInScreen } = require("../../app/sign-in");
  const { default: NotFound } = require("../../app/+not-found");
  const { InviteScreen } = require("../../src/features/invites/invite-screen");
  const { StyleSheet } = adapters["react-native"];
  const retryable = {
    status: "retryable",
    kind: "workspace",
    failure: "transport",
  };
  const named = {
    ...readyInvite,
    preview: {
      membership: { kind: "workspace", id: "tea-a", name: "Acme" },
      inviter: "Ann",
      alreadyMember: false,
    },
  };
  const back = "common.backToStatus";
  const later = ["invite.signIn", "invite.notNow"];
  // The last button of a case that has a target leads there, and does no more.
  const cases = [
    [SignInScreen, "signedOut", readyInvite, ["auth.signInAction"]],
    [NotFound, "signedOut", readyInvite, [back], "/"],
    [NotFound, "signedIn", readyInvite, [back], "/"],
    [InviteScreen, "signedOut", readyInvite, later, "/"],
    [InviteScreen, "expired", readyInvite, later, "/"],
    [InviteScreen, "signedIn", readyInvite, ["invite.accept", back], "/"],
    [InviteScreen, "signedIn", named, ["invite.accept", back], "/"],
    [InviteScreen, "signedIn", retryable, ["invite.retry", back], "/"],
  ];
  for (const state of [
    { status: "terminal", failure: "invalid" },
    { status: "empty" },
  ]) {
    cases.push(
      [InviteScreen, "signedOut", state, ["auth.signInAction"], "/"],
      [InviteScreen, "expired", state, ["auth.signInAction"], "/"],
      [InviteScreen, "signedIn", state, [back], "/"],
    );
  }
  try {
    for (const [Screen, status, state, buttonKeys, target] of cases) {
      world.auth = status === "signedIn" ? {} : { state: { status } };
      world.inviteState = state;
      const f = await fixture(() => React.createElement(Screen));
      const name = `${Screen.name} ${status} ${state.status}`;
      try {
        const scrolls = f.root.container.queryAll(
          (node) => node.type === "ScrollView",
        );
        assert.equal(scrolls.length, 1, name);
        const [scroll] = scrolls;
        // Short content is centered; long content grows past the screen.
        const container = StyleSheet.flatten([
          scroll.props.contentContainerStyle,
        ]);
        assert.equal(container.flexGrow, 1, name);
        assert.equal(container.flex, undefined, name);
        assert.equal(container.justifyContent, "center", name);
        const [content] = scroll.children;
        const { paddingHorizontal } = StyleSheet.flatten([content.props.style]);
        assert.equal(paddingHorizontal, 16, name);
        const within = (type) =>
          scroll.queryAll((node) => node.type === type).length;
        const all = (type) =>
          f.root.container.queryAll((node) => node.type === type).length;
        assert.equal(within("Text"), all("Text"), name);
        // Its title, which comes first, is what a screen reader can jump to.
        const [title] = stops(scroll);
        assert.deepEqual(headings(scroll), [title], name);
        assert.equal(within("Pressable"), buttonKeys.length, name);
        for (const key of buttonKeys)
          assert.equal(disabled(f, translate(key)), false, `${name} ${key}`);
        if (target) {
          await press(f, translate(buttonKeys.at(-1)));
          assert.deepEqual(routes, [target], name);
        }
      } finally {
        await f.close();
      }
    }
  } finally {
    world.auth = {};
    world.inviteState = readyInvite;
  }
});
test("an invitation's screen says once what came of it, and not what it opens with", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const { InviteScreen } = require("../../src/features/invites/invite-screen");
  const membership = { kind: "workspace", id: "tea-b", name: "Acme" };
  const accepted = { status: "accepted", membership };
  const joined = translate("invite.acceptedBody", { name: "Acme" });
  const screen = () => React.createElement(InviteScreen);
  for (const [state, texts] of [
    [
      { status: "terminal", failure: "invalid" },
      [translate("invite.failures.invalid")],
    ],
    [
      { status: "retryable", kind: "workspace", failure: "expired" },
      [translate("invite.failures.expired")],
    ],
    [accepted, [joined]],
    [
      { ...accepted, refreshFailed: true },
      [joined, translate("invite.refreshFailed")],
    ],
  ]) {
    world.inviteState = readyInvite;
    const f = await fixture(screen);
    try {
      for (const status of ["accepting", state.status]) {
        assert.deepEqual(await heard(t), [], status);
        world.inviteState = status === "accepting" ? { status } : state;
        await f.update(() => screen());
      }
      assert.deepEqual(await heard(t), [texts.join(" ")]);
      const shown = stops(f.root.container);
      for (const text of texts) assert.ok(shown.includes(text), text);
    } finally {
      await f.close();
    }
  }
});
test("the router opens the invite screen for an invite link and never holds its token", () => {
  const { redirectSystemPath } = require("../../app/+native-intent");
  const token = "a".repeat(32);
  const config = linking();
  for (const link of [
    `https://dashboard.bex.co/invite?invite=${token}`,
    `https://dashboard.bex.co/invite#invite=${token}`,
    `https://dashboard.bex.co/invite?a=b#org-invite=${token}`,
    `https://dashboard.bex.co/team-invite/${token}`,
    `https://dashboard.bex.co/org-invite/${token}`,
    `bex://invite?invite=${token}`,
  ]) {
    const path = redirectSystemPath({ path: link, initial: true });
    let state = getStateFromPath(path, config, []);
    assert.ok(!JSON.stringify(state).includes(token), link);
    while (state.routes.at(-1).state) state = state.routes.at(-1).state;
    assert.equal(state.routes.at(-1).name, "invite", link);
  }
});
test("leaving an invitation opens Status, and leaves no other page or app open behind it", async (t) => {
  t.after(() => (world.inviteState = readyInvite));
  followRedirects();
  const accepted = (kind, id, refreshFailed) => ({
    status: "accepted",
    membership: { kind, id, name: "Acme" },
    refreshFailed,
    alreadyMember: false,
  });
  for (const [state, leaveKey, opens = "tea-a"] of [
    [readyInvite, "common.backToStatus"],
    [{ status: "terminal", failure: "invalid" }, "common.backToStatus"],
    [accepted("workspace", "tea-a", false), "invite.received.open"],
    [accepted("workspace", "tea-b", false), "invite.received.open", "tea-b"],
    [accepted("workspace", "tea-b", true), "invite.openWorkspace"],
    [accepted("organization", "org-a", false), "invite.openWorkspace"],
  ])
    for (const before of ["a cold start", "Status", "a service"]) {
      const name = `${state.status} ${opens} over ${before}`;
      world.inviteState = state;
      const cold = before === "a cold start";
      const lists = () => accessData("allowed", ["tea-a", "tea-b"]);
      const app = await openLayout(
        {
          ...healthyAnswers(),
          MobileWorkspaces: lists,
          MobileWorkspaceAccess: lists,
        },
        cold ? "/invite" : undefined,
        undefined,
        ["index", "invite"],
      );
      try {
        if (before === "a service") await app.link("/services/srv-a");
        if (!cold) await app.link("/invite");
        await app.answer();
        assert.equal(app.rootScreens().at(-1), "invite", name);
        await press(app, translate(leaveKey));
        await app.answer();
        // A second app would poll beside the first, and the swipe that opens
        // the drawer would go back to it.
        assert.deepEqual(app.rootScreens(), ["(app)"], name);
        assert.equal(app.text().trim(), "Tabs", name);
        assert.equal(app.selected(), opens, name);
      } finally {
        await app.close();
      }
    }
});
test("a link opened while signed out leaves one sign-in screen, and the app alone after it", async () => {
  followRedirects();
  const signedOut = { status: "signedOut" };
  const signedIn =
    adapters["@/features/auth/auth-provider"].authManager.getState();
  let state;
  const readers = new Set();
  adapters["@/features/auth/auth-provider"].useAuth = () => ({
    state: React.useSyncExternalStore(
      (reader) => {
        readers.add(reader);
        return () => readers.delete(reader);
      },
      () => state,
    ),
  });
  const become = (next) =>
    React.act(async () => {
      state = next;
      for (const reader of [...readers]) reader();
    });
  for (const [start, ...links] of [
    ["/sign-in", "/services/srv-a"],
    ["/sign-in", "/services/srv-a", "/databases/dpg-a", "/"],
    ["/sign-in", "/invite", "/services/srv-a"],
    // The link starts the app: there is no sign-in screen to go back to.
    ["/services/srv-a"],
    ["/"],
  ]) {
    const name = [start, ...links].join(" then ");
    state = signedOut;
    const app = await openLayout(healthyAnswers(), start, undefined, [
      "index",
      "invite",
      "sign-in",
    ]);
    try {
      for (const link of links) await app.link(link);
      assert.deepEqual(app.rootScreens(), ["sign-in"], name);
      await become(signedIn);
      await app.answer();
      assert.deepEqual(app.rootScreens(), ["(app)"], name);
      assert.equal(app.text().trim(), "Tabs", name);
      await become(signedOut);
      assert.deepEqual(app.rootScreens(), ["sign-in"], name);
    } finally {
      await app.close();
    }
  }
});
test("the sign-in callback hands on the address that arrived", async () => {
  const { default: OAuthRedirect } = require("../../app/oauth2redirect");
  const linking = adapters["expo-linking"];
  const router = adapters["expo-router"];
  const { useLocalSearchParams } = router;
  const params = { code: "c", state: "s" };
  const right = "co.bex.mobile:/oauth2redirect";
  let url;
  let cleared = 0;
  const completed = [];
  const { useLinkingURL, clearInitialURL } = linking;
  router.useLocalSearchParams = () => params;
  linking.useLinkingURL = () => url;
  linking.clearInitialURL = () => (cleared += 1);
  world.auth = {
    state: { status: "signedOut" },
    completeSignIn: async (address) => {
      completed.push(address);
      if (!address.startsWith(right)) throw new Error("refused");
    },
  };
  try {
    url = "bex://oauth2redirect?code=c&state=s";
    const f = await fixture(() => React.createElement(OAuthRedirect));
    try {
      assert.deepEqual(completed, [url]);
      assert.ok(treeText(f.root).includes(translate("auth.signInError")));
      // The real callback after it is still taken, once.
      url = `${right}?code=c&state=s&scope=openid&iss=x`;
      await f.update(() => React.createElement(OAuthRedirect));
      await f.update(() => React.createElement(OAuthRedirect));
      assert.deepEqual(completed.slice(1), [url]);
      assert.ok(treeText(f.root).includes(translate("auth.callbackTitle")));
      assert.equal(cleared, 0, "the open screen still checks it");
    } finally {
      await f.close();
    }
    assert.equal(cleared, 1);
    // A platform that gives no address does not break sign-in.
    completed.length = 0;
    url = null;
    const g = await fixture(() => React.createElement(OAuthRedirect));
    try {
      assert.deepEqual(completed, [`${right}?code=c&state=s`]);
    } finally {
      await g.close();
    }
  } finally {
    world.auth = {};
    router.useLocalSearchParams = useLocalSearchParams;
    Object.assign(linking, { useLinkingURL, clearInitialURL });
  }
});
