// What `expo prebuild` makes of Expo's own Android project with the plugin of
// modules/bex-launcher. How Android then behaves is tested on an emulator:
// e2e/android/run.js.
const assert = require("node:assert/strict");
const { execFileSync } = require("node:child_process");
const { mkdtempSync, readFileSync, rmSync, writeFileSync } = require("node:fs");
const { tmpdir } = require("node:os");
const path = require("node:path");
const {
  AndroidConfig: { IntentFilters, Manifest },
  compileModsAsync,
} = require("expo/config-plugins");
const { expo: app } = require("../app.json");

const PLUGIN = "./modules/bex-launcher/app.plugin.js";
const MANIFEST = "android/app/src/main/AndroidManifest.xml";
const MAIN_ACTIVITY =
  "android/app/src/main/java/com/helloworld/MainActivity.kt";

/** Expo's template, in a folder that goes with the test. */
function newProject(t) {
  const root = mkdtempSync(path.join(tmpdir(), "bex-launcher-"));
  t.after(() => rmSync(root, { recursive: true }));
  const template = require.resolve("expo/template.tgz");
  execFileSync("tar", ["-xzf", template, "-C", root]);
  return path.join(root, "package");
}

/** Runs the plugin as prebuild does, with the app's links, and reads both files. */
async function prebuild(projectRoot) {
  const config = { name: app.name, slug: app.slug, android: app.android };
  const withLauncher = require(path.join("..", PLUGIN));
  await compileModsAsync(
    withLauncher(IntentFilters.withAndroidIntentFilters(config)),
    { projectRoot, platforms: ["android"] },
  );
  const manifest = await Manifest.readAndroidManifestAsync(
    path.join(projectRoot, MANIFEST),
  );
  return {
    activities: Manifest.getMainApplicationOrThrow(manifest).activity,
    main: Manifest.getMainActivityOrThrow(manifest),
    fromIcon: Manifest.getRunnableActivity(manifest),
    source: readFileSync(path.join(projectRoot, MAIN_ACTIVITY), "utf8"),
  };
}

test("the icon opens the activity of modules/bex-launcher, and MainActivity drops an old address", async (t) => {
  assert.ok(app.plugins.includes(PLUGIN));
  const root = newProject(t);
  await prebuild(root);
  // A second prebuild without --clean finds the work done.
  const { activities, main, fromIcon, source } = await prebuild(root);
  assert.equal(activities.length, 2);
  // The class is there, under the name in the manifest.
  assert.match(
    readFileSync(
      path.join(
        __dirname,
        "../modules/bex-launcher/android/src/main/java",
        `${fromIcon.$["android:name"].replaceAll(".", "/")}.kt`,
      ),
      "utf8",
    ),
    /^class LauncherActivity : Activity\(\)/m,
  );
  assert.equal(fromIcon.$["android:exported"], "true");
  assert.equal(fromIcon.$["android:theme"], main.$["android:theme"]);
  // Links and the browser's answer still go to MainActivity, and there is one.
  assert.equal(main.$["android:launchMode"], "singleTask");
  assert.deepEqual(
    main["intent-filter"].map(({ action }) => action[0].$["android:name"]),
    ["android.intent.action.VIEW"],
  );
  assert.match(source, /if \(isTaskRoot\) {\s+if \(!moveTaskToBack\(false\)\)/);
  // Before the app reads its address, and once.
  const [before] = source.split("super.onCreate(null)");
  assert.match(
    before,
    /co\.bex\.launcher\.dropOldAddress\(this, savedInstanceState\)\s+$/,
  );
  assert.equal(source.split("dropOldAddress").length, 2);
});

test("MainActivity keeps its page through a new font size, display size and bold text", async (t) => {
  const root = newProject(t);
  const changes = ({ main }) => main.$["android:configChanges"].split("|");
  const plain = changes({
    main: Manifest.getMainActivityOrThrow(
      await Manifest.readAndroidManifestAsync(path.join(root, MANIFEST)),
    ),
  });
  assert.ok(plain.includes("orientation"));
  // A second prebuild names none of them twice.
  await prebuild(root);
  assert.deepEqual(changes(await prebuild(root)), [
    ...plain,
    "fontScale",
    "density",
    "fontWeightAdjustment",
  ]);
});

test("an Expo whose MainActivity starts or handles Back in another way stops the build", async (t) => {
  for (const [line, other, reason] of [
    ["Build.VERSION_CODES.R", "30", /Back/],
    ["super.onCreate(null)", "super.onCreate(savedInstanceState)", /starts/],
  ]) {
    const root = newProject(t);
    const file = path.join(root, MAIN_ACTIVITY);
    writeFileSync(file, readFileSync(file, "utf8").replace(line, other));
    await assert.rejects(prebuild(root), reason);
  }
});
