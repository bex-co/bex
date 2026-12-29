// Invite links: the invite screen over the app, accepting and leaving.
const {
  world,
  AppBehindInvite,
  OFFER,
  acceptOverApp,
  adapters,
  appState,
  hold,
  html,
  inviteLink,
  invitePreview,
  joinable,
  json,
  launched,
  lost,
  newServer,
  openLink,
  opensInvite,
  preferences,
  redeemed,
  refused,
  refusing,
  resetRoute,
  secure,
  seed,
  settle,
  signInAs,
  signOut,
  translations,
  until,
} = require("./harness");
const { test } = require("../harness");
const assert = require("node:assert/strict");
const React = require("react");

const SELECTED_KEY = "bex.mobile.workspace.session-0000000001";
const listed = () => world.workspace.workspaces.map(({ id }) => id);
/** Leaving the invite screen goes back to the app, or opens it. */
function leavable(t) {
  const { router: pages } = adapters["expo-router"];
  const { replace } = pages;
  const opened = [];
  pages.replace = (href) => {
    opened.push(href);
    world.inviteOpen = false;
    world.redraw();
  };
  t.after(() => {
    pages.replace = replace;
    resetRoute();
  });
  return opened;
}
/** As after a cold start by a link: the app opens once the invite is left. */
function InviteBeforeApp() {
  [, world.redraw] = React.useReducer((count) => count + 1, 0);
  return React.createElement(
    world.inviteOpen ? world.app.InviteScreen : world.app.AppLayout,
  );
}
const { open: goToWorkspace } = translations.invite.received;
test("a workspace joined from a link opens, over a running app and after a cold start, and stays chosen", async (t) => {
  const opened = leavable(t);
  const { accept, openWorkspace } = translations.invite;
  for (const Screen of [AppBehindInvite, InviteBeforeApp]) {
    world.Screen = Screen;
    seed();
    joinable(["tea-a", "tea-b"]);
    world.linkingURL = inviteLink("1");
    world.inviteOpen = true;
    opened.length = 0;
    await launched(async (a) => {
      await a.finish();
      await a.press(accept);
      const shown = await a.finish();
      assert.ok(shown.endsWith(goToWorkspace), shown);
      assert.ok(!shown.includes(openWorkspace), shown);
      await a.press(goToWorkspace);
      assert.deepEqual(opened, ["/"], Screen.name);
      assert.equal(await a.finish(), "status of tea-new loaded", Screen.name);
      assert.deepEqual(listed(), ["tea-a", "tea-b", "tea-new"]);
    });
    assert.equal(preferences.get(SELECTED_KEY), "tea-new", Screen.name);
    await launched(async (a) =>
      assert.equal(await a.finish(), "status of tea-new loaded", Screen.name),
    );
  }
});
test("an invite names who invites to what before it can be accepted", async (t) => {
  t.after(resetRoute);
  const { accept, reading, readyBody, received } = translations.invite;
  for (const [answer, said] of [
    [invitePreview(), received.from],
    [invitePreview({ inviterName: null }), received.from],
    [invitePreview({ inviterName: null, inviterEmail: null }), received.to],
    [() => html(500), readyBody],
    [() => json({ data: null, errors: [{ message: "gone" }] }), readyBody],
  ])
    await launchedBy(inviteLink("1"), async (a) => {
      world.server.MobileWorkspaceInvitePreview = answer;
      await until(a, "MobileWorkspaceInvitePreview");
      assert.ok(a.screen().endsWith(`${reading}  ${OFFER}`), a.screen());
      await assert.rejects(a.press(accept), /waits on/);
      const shown = await a.finish();
      assert.ok(shown.endsWith(`${said} ${OFFER}`), shown);
      assert.deepEqual(
        a.requests
          .filter(({ name }) => name === "MobileWorkspaceInvitePreview")
          .map(({ variables }) => variables),
        [{ token: "1".repeat(32) }],
      );
      await a.press(accept);
      assert.ok((await a.finish()).endsWith(goToWorkspace));
    });
});
test("a link that no one can accept any more says so without a tap, and leads back", async (t) => {
  const opened = leavable(t);
  const { failedTitle, failures } = translations.invite;
  const { backToStatus } = translations.common;
  const token = "1".repeat(32);
  for (const [path, preview] of [
    ["team-invite", "MobileWorkspaceInvitePreview"],
    ["org-invite", "MobileOrganizationInvitePreview"],
  ])
    for (const [code, failure] of [
      ["INVITE_INVALID", "invalid"],
      ["INVITE_EXPIRED", "expired"],
      ["INVITE_ALREADY_ACCEPTED", "already-accepted"],
    ])
      await launchedBy(
        `https://dashboard.bex.co/${path}/${token}`,
        async (a) => {
          world.server[preview] = () =>
            json({ data: null, errors: [refused(code)] });
          const shown = await a.finish();
          const said = `${failedTitle} ${failures[failure]} ${backToStatus}`;
          assert.ok(shown.endsWith(said), shown);
          assert.equal(storedInvite(), null);
          opened.length = 0;
          await a.press(backToStatus);
          assert.deepEqual(opened, ["/"]);
          assert.equal(await a.finish(), "status of tea-b loaded");
          assert.equal(a.count(preview), 1);
          assert.deepEqual(redeemed(a), []);
        },
      );
});
test("a link that takes the place of one being read is read itself", async (t) => {
  t.after(resetRoute);
  // On a busy phone React draws once for all that a link changes.
  const atOnce = (link) => React.act(() => openLink(link));
  for (const open of [openLink, atOnce])
    await launchedBy(null, async (a) => {
      await a.finish();
      await openLink(inviteLink("1"));
      const early = hold("MobileWorkspaceInvitePreview");
      await open(inviteLink("2"));
      assert.equal(early.signal.aborted, true);
      assert.ok((await a.finish()).endsWith(OFFER));
      await a.press(translations.invite.accept);
      await a.finish();
      assert.deepEqual(redeemed(a), ["2".repeat(32)]);
    });
});
test("a member of the workspace already goes there and accepts nothing", async (t) => {
  const opened = leavable(t);
  const { title, alreadyMember, refreshFailed, openWorkspace } =
    translations.invite;
  for (const listFails of [false, true])
    await launchedBy(null, async (a) => {
      await a.finish();
      // Joined meanwhile, on another device.
      joinable(["tea-b", "tea-new"]);
      world.server.MobileWorkspaceInvitePreview = invitePreview({
        alreadyMember: true,
      });
      if (listFails) world.server.MobileWorkspaceAccess = () => html(500);
      await openLink(inviteLink("1"));
      const shown = await a.finish();
      const button = listFails ? openWorkspace : goToWorkspace;
      assert.ok(shown.endsWith(`${title} ${alreadyMember} ${button}`), shown);
      assert.ok(!shown.includes(refreshFailed));
      assert.equal(storedInvite(), null);
      opened.length = 0;
      await a.press(button);
      assert.deepEqual(opened, ["/"]);
      const next = listFails ? "tea-b" : "tea-new";
      assert.equal(await a.finish(), `status of ${next} loaded`);
      assert.deepEqual(redeemed(a), []);
    });
});
test("a workspace joined from a link is in the app behind the invite screen", async (t) => {
  t.after(resetRoute);
  await acceptOverApp(["tea-a", "tea-b"], async (a, accept) => {
    await accept();
    const { acceptedTitle, refreshFailed } = translations.invite;
    const shown = await a.finish();
    assert.ok(shown.includes(acceptedTitle));
    assert.ok(!shown.includes(refreshFailed));
    await openLink(null);
    assert.equal(a.screen(), "status of tea-b loaded");
    assert.deepEqual(listed(), ["tea-a", "tea-b", "tea-new"]);
  });
});
test("the first workspace, joined from a link, opens in the app behind the invite screen", async (t) => {
  t.after(resetRoute);
  await acceptOverApp([], async (a, accept) => {
    assert.ok(a.screen().startsWith(translations.workspace.emptyTitle));
    await accept();
    await a.finish();
    await openLink(null);
    assert.equal(a.screen(), "status of tea-new loaded");
  });
});
test("a joined workspace is listed when a newer link has replaced its invite", async (t) => {
  t.after(resetRoute);
  await acceptOverApp(["tea-b"], async (a, accept) => {
    await accept();
    await openLink(inviteLink("2"));
    const shown = await a.finish();
    assert.ok(shown.endsWith(OFFER), shown);
    assert.equal(a.count("MobileAcceptWorkspaceInvite"), 1);
    assert.deepEqual(listed(), ["tea-b", "tea-new"]);
  });
});
test("a list that cannot be read after a join says so and keeps what it had", async (t) => {
  t.after(resetRoute);
  await acceptOverApp(["tea-b"], async (a, accept) => {
    world.server.MobileWorkspaceAccess = () =>
      json({ data: null, errors: [{ message: "down" }] });
    await accept();
    const shown = await a.finish();
    const { refreshFailed, openWorkspace } = translations.invite;
    assert.ok(shown.endsWith(`${refreshFailed} ${openWorkspace}`), shown);
    await openLink(null);
    assert.equal(a.screen(), "status of tea-b loaded");
    assert.deepEqual(listed(), ["tea-b"]);
  });
});
test("a list read that began before the join is not taken for one after it", async (t) => {
  t.after(resetRoute);
  await acceptOverApp(["tea-b"], async (a, accept) => {
    await appState("inactive", "background", "active");
    const early = hold("MobileWorkspaceAccess");
    const before = world.server.MobileWorkspaceAccess();
    await accept();
    await a.answer();
    early.resolve(before);
    await settle();
    await a.finish();
    assert.deepEqual(listed(), ["tea-b", "tea-new"]);
  });
});
test("a workspace switch during the read after a join does not lose the joined one", async (t) => {
  t.after(resetRoute);
  await acceptOverApp(["tea-a", "tea-b"], async (a, accept) => {
    await accept();
    await a.answer();
    assert.deepEqual(
      world.inFlight.map(({ name }) => name),
      ["MobileWorkspaceAccess"],
    );
    await React.act(async () => void world.workspace.switchWorkspace("tea-a"));
    await settle();
    const shown = await a.finish();
    assert.ok(!shown.includes(translations.invite.refreshFailed), shown);
    await openLink(null);
    assert.equal(a.screen(), "status of tea-a loaded");
    assert.deepEqual(listed(), ["tea-a", "tea-b", "tea-new"]);
  });
});
test("signing out during the read after a join asks for no list again", async (t) => {
  t.after(resetRoute);
  await acceptOverApp(["tea-b"], async (a, accept) => {
    await accept();
    await a.answer();
    hold("MobileWorkspaceAccess");
    const { apolloClient } = require("../../src/common/apollo/apollo-client");
    // Without a token no request leaves the phone, whoever asks.
    const query = t.mock.method(apolloClient, "query");
    await signOut();
    await a.finish();
    assert.equal(query.mock.callCount(), 0);
  });
});
const INVITE_KEY = "bex.mobile.invite.v1";
const storedInvite = () => JSON.parse(secure.get(INVITE_KEY) ?? "null");
/** Launches with the app behind the invite screen, by `link` if there is one. */
async function launchedBy(link, run) {
  world.Screen = AppBehindInvite;
  seed();
  joinable(["tea-b"]);
  world.linkingURL = link;
  world.inviteOpen = opensInvite(link);
  await launched(run);
}
test("accepting takes the invite link opened last, whatever link came before it", async (t) => {
  t.after(resetRoute);
  const { accept } = translations.invite;
  for (const [cold, warm] of [
    [inviteLink("1"), null],
    [null, inviteLink("1")],
    [`https://dashboard.bex.co/invite?invite=${"1".repeat(32)}`, null],
    // Not an invite: it stays for the screen it opened.
    ["bex://services/srv-1", null],
    ["https://dashboard.bex.co/invite", null],
  ])
    await launchedBy(cold, async (a) => {
      const name = `${cold}, ${warm}`;
      const isInvite = cold?.includes("1".repeat(32));
      assert.equal(world.linkingURL, isInvite ? null : cold, name);
      await a.finish();
      if (warm) await openLink(warm);
      assert.equal(
        storedInvite()?.token,
        isInvite || warm ? "1".repeat(32) : undefined,
        name,
      );
      // Declined: the person goes back, and the invite screen is gone.
      await openLink(null);
      for (const [mark, digit] of [
        ["#invite=", "2"],
        ["?invite=", "3"],
      ]) {
        const token = digit.repeat(32);
        await openLink(`https://dashboard.bex.co/invite${mark}${token}`);
        assert.equal(storedInvite().token, token, name);
        await openLink(null);
      }
      await openLink(inviteLink("4"));
      assert.equal(world.linkingURL, null, name);
      await a.finish();
      await a.press(accept);
      const shown = await a.finish();
      assert.ok(shown.includes(translations.invite.acceptedTitle), shown);
      assert.deepEqual(redeemed(a), ["4".repeat(32)], name);
    });
});
test("leaving an invite sends nothing, and its link offers it again", async (t) => {
  const { router: pages } = adapters["expo-router"];
  const { replace } = pages;
  t.after(() => {
    pages.replace = replace;
    resetRoute();
  });
  const { accept, retry, signIn, notNow } = translations.invite;
  const { backToStatus } = translations.common;
  const token = "1".repeat(32);
  const leave = async (a, label) => {
    const sent = redeemed(a).length;
    const opened = [];
    pages.replace = (href) => opened.push(href);
    await a.press(label);
    assert.deepEqual(opened, ["/"]);
    await openLink(null);
    const shown = await a.finish();
    assert.equal(redeemed(a).length, sent);
    assert.equal(storedInvite().token, token);
    // The link that opened the app is not kept, so nothing opens it again.
    assert.equal(world.linkingURL, null);
    return shown;
  };
  const again = async (a) => {
    await openLink(inviteLink("1"));
    return a.finish();
  };

  await launchedBy(inviteLink("1"), async (a) => {
    assert.ok((await a.finish()).endsWith(OFFER));
    assert.equal(await leave(a, backToStatus), "status of tea-b loaded");
    assert.ok((await again(a)).endsWith(OFFER));
    const accepts = world.server.MobileAcceptWorkspaceInvite;
    world.server.MobileAcceptWorkspaceInvite = lost;
    await a.press(accept);
    assert.ok((await a.finish()).endsWith(`${retry} ${backToStatus}`));
    assert.equal(await leave(a, backToStatus), "status of tea-b loaded");
    world.server.MobileAcceptWorkspaceInvite = accepts;
    await again(a);
    await a.press(accept);
    await a.finish();
    assert.deepEqual(redeemed(a), [token, token]);
    assert.equal(storedInvite(), null);
  });

  // The stored session is refused after the link has opened the app.
  await launchedBy(inviteLink("1"), async (a) => {
    world.server["/token"] = refusing(world.server["/token"]);
    assert.ok((await a.finish()).endsWith(`${signIn} ${notNow}`));
    assert.equal(await leave(a, notNow), "redirect /sign-in");
    world.server["/token"] = newServer()["/token"];
    await signInAs(a, "user");
    assert.equal(a.screen(), "status of tea-b loaded");
    assert.ok((await again(a)).endsWith(OFFER));
    assert.deepEqual(redeemed(a), []);
  });
});
test("signing out leaves no opened link for the next person", async (t) => {
  t.after(resetRoute);
  await launchedBy(inviteLink("1"), async (a) => {
    await a.finish();
    await openLink(null);
    await openLink("bex://services/srv-1");
    await signOut();
    assert.equal(world.linkingURL, null);
    assert.equal(storedInvite(), null);
    await a.finish();
    await signInAs(a, "someone-else");
    await openLink(inviteLink("2"));
    const { token, subject } = storedInvite();
    assert.deepEqual([token, subject], ["2".repeat(32), "someone-else"]);
    await a.finish();
    await a.press(translations.invite.accept);
    await a.finish();
    assert.deepEqual(redeemed(a), ["2".repeat(32)]);
  });
});
test("a bad invite link says so once, and the waiting invite is one step away", async (t) => {
  t.after(resetRoute);
  const { accept, accepting, showWaiting, failures, empty } =
    translations.invite;
  const { backToStatus } = translations.common;
  const token = "1".repeat(32);
  const bad = `bex://invite?invite=${token}`;
  await launchedBy(bad, async (a) => {
    await a.finish();
    assert.ok(a.screen().endsWith(`${failures.invalid} ${backToStatus}`));
    assert.equal(world.linkingURL, null);
    assert.equal(storedInvite(), null, "a bad link is never captured");
    await openLink(null);
    await openLink("https://dashboard.bex.co/invite");
    assert.ok(a.screen().endsWith(`${empty} ${backToStatus}`), a.screen());

    await openLink(inviteLink("1"));
    assert.ok(a.screen().endsWith(OFFER));
    const waits = async (link, next) => {
      await openLink(link);
      assert.equal(world.linkingURL, null);
      assert.ok(a.screen().endsWith(`${failures.invalid} ${showWaiting}`));
      await a.press(showWaiting);
      assert.ok(a.screen().endsWith(next), a.screen());
      assert.ok(!a.screen().includes(failures.invalid));
    };
    await waits(bad, OFFER);
    await a.finish();
    await a.press(accept);
    await waits(
      `https://dashboard.bex.co/invite?a=b#invite=${token}`,
      accepting,
    );
    // A genuine link after a bad one is taken as before.
    await openLink(bad);
    await openLink(inviteLink("2"));
    assert.ok(a.screen().endsWith(OFFER));
    await a.finish();
  });
});
test("a bad invite link belongs to the session it was opened in", async (t) => {
  t.after(resetRoute);
  const { failures, empty } = translations.invite;
  const bad = inviteLink("x");
  // The stored session is refused after the link has opened the app.
  await launchedBy(bad, async (a) => {
    world.server["/token"] = refusing(world.server["/token"]);
    await a.finish();
    assert.equal(world.auth.state.status, "signedOut");
    assert.ok(a.screen().includes(failures.invalid), a.screen());
    world.server["/token"] = newServer()["/token"];
    await signInAs(a, "user");
    await openLink(bad);
    assert.ok(a.screen().includes(failures.invalid), a.screen());
    await signOut();
    assert.ok(a.screen().includes(empty), a.screen());
    await a.finish();
  });
});
test("an invite accepted in the app does not settle for a read that began before it", async (t) => {
  t.after(() => (world.withReceivedInvites = false));
  world.withReceivedInvites = true;
  seed({ workspace: null });
  joinable([]);
  world.server.MobileReceivedInvites = () =>
    json({
      data: {
        viewerWorkspaceInvites: [
          {
            __typename: "ViewerWorkspaceInvite",
            id: "inv-a",
            workspaceId: "tea-new",
            workspaceName: "New",
            inviterEmail: null,
            inviterName: null,
          },
        ],
        viewerOrganizationInvites: [],
      },
    });
  await launched(async (a) => {
    await a.finish();
    await appState("inactive", "background", "active");
    const at = world.inFlight.findIndex(
      ({ name }) => name === "MobileWorkspaces",
    );
    const [early] = world.inFlight.splice(at, 1);
    const before = world.server.MobileWorkspaces();
    await a.press(translations.invite.accept);
    await a.answer();
    early.resolve(before);
    await settle();
    assert.equal(await a.finish(), "status of tea-new loaded");
  });
});
