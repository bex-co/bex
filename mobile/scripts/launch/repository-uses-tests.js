// The repositories a session composer counts, for each sign-in and workspace.
const {
  world,
  access,
  adapters,
  appState,
  json,
  launched,
  preferences,
  seed,
  settle,
  signOut,
  workspaces,
} = require("./harness");
const { test } = require("../harness");
const assert = require("node:assert/strict");
const React = require("react");

const repoUses = () =>
  [...preferences.keys()]
    .filter((key) => key.startsWith("agent-repo-frequency:"))
    .sort();
const repoFrequency = () =>
  require("../../src/features/agent-sessions/composer/repo-frequency");
const usesOf = (workspaceId, sessionId = "session-0000000001") =>
  `agent-repo-frequency:${sessionId}:${workspaceId}`;
test("no repository use outlives a sign-out, wherever its recording was", async (t) => {
  const storage = adapters["@react-native-async-storage/async-storage"];
  const start = async (a) => {
    await a.finish();
    await repoFrequency().recordRepoUse(usesOf("tea-b"), "org/one");
    assert.deepEqual(repoUses(), [usesOf("tea-b")]);
  };
  seed();
  await launched(async (a) => {
    await start(a);
    await React.act(async () => {
      const recording = repoFrequency().recordRepoUse(
        usesOf("tea-b"),
        "org/two",
      );
      void world.auth.signOut();
      await recording;
    });
    await settle();
    await a.finish();
    assert.deepEqual([...preferences.keys()], []);
    await repoFrequency().recordRepoUse(usesOf("tea-b"), "org/late");
    assert.deepEqual(repoUses(), [], "recorded after the sign-out");
  });
  seed();
  await launched(async (a) => {
    await start(a);
    const write = storage.setItem;
    let land;
    const slow = t.mock.method(storage, "setItem", async (key, value) => {
      await new Promise((resolve) => (land = resolve));
      return write(key, value);
    });
    const recording = repoFrequency().recordRepoUse(usesOf("tea-a"), "org/two");
    await settle();
    assert.ok(land, "the write is running");
    slow.mock.restore();
    await signOut();
    land();
    await recording;
    await settle();
    await a.finish();
    assert.equal(world.auth.state.status, "signedOut");
    assert.deepEqual([...preferences.keys()], []);
  });
});
test("repository uses last through a workspace switch, and go with the membership or the permission", async () => {
  const mayCreate = (outcome) => {
    const { viewerCapabilities } = access();
    const [view] = viewerCapabilities.grants;
    return {
      viewerCapabilities: {
        ...viewerCapabilities,
        grants: [view, { ...view, action: "can_create", outcome }],
      },
    };
  };
  const answers = (outcome, ...ids) => {
    world.server.MobileViewerCapabilities = () =>
      json({ data: mayCreate(outcome) });
    world.server.MobileWorkspaceAccess = () =>
      json({ data: { ...workspaces(...ids), ...mayCreate(outcome) } });
  };
  const both = [usesOf("tea-a"), usesOf("tea-b")];
  const start = async (a) => {
    answers("allowed", "tea-a", "tea-b");
    await a.finish();
    for (const key of both) await repoFrequency().recordRepoUse(key, "org/one");
    assert.deepEqual(repoUses(), both);
  };
  const comeBack = async (a) => {
    await appState("background", "active");
    await a.finish();
  };
  seed();
  // From the version before, from a session that ended without a cleanup, and
  // from this one before the app was closed.
  preferences.set("agent-repo-frequency:tea-b", "{}");
  preferences.set(usesOf("tea-b", "session-of-another"), "{}");
  preferences.set(usesOf("tea-b"), "{}");
  await launched(async (a) => {
    await a.finish();
    assert.deepEqual(repoUses(), [usesOf("tea-b")]);
    await start(a);
    for (const id of ["tea-a", "tea-b"]) {
      await React.act(async () => void world.workspace.switchWorkspace(id));
      await settle();
      assert.equal(await a.finish(), `status of ${id} loaded`);
      assert.deepEqual(repoUses(), both);
    }
    // A check that gets no answer is not a denial.
    answers("unavailable", "tea-a", "tea-b");
    await comeBack(a);
    world.server.MobileWorkspaceAccess = () =>
      json({ errors: [{ message: "down" }] });
    await comeBack(a);
    assert.deepEqual(repoUses(), both);

    answers("denied", "tea-a", "tea-b");
    await comeBack(a);
    assert.deepEqual(repoUses(), [usesOf("tea-a")]);
    await repoFrequency().recordRepoUse(usesOf("tea-b"), "org/late");
    assert.deepEqual(repoUses(), [usesOf("tea-a")]);
  });
  seed();
  await launched(async (a) => {
    await start(a);
    answers("allowed", "tea-b");
    await comeBack(a);
    assert.deepEqual(repoUses(), [usesOf("tea-b")]);
    await repoFrequency().recordRepoUse(usesOf("tea-a"), "org/late");
    assert.deepEqual(repoUses(), [usesOf("tea-b")]);
  });
});
