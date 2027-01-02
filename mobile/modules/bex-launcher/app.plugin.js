// Puts LauncherActivity.kt behind the app's icon and OldAddress.kt at the start
// of MainActivity, which also keeps its page through a new text size, in the
// project that `expo prebuild` generates.
const {
  AndroidConfig,
  withAndroidManifest,
  withMainActivity,
} = require("expo/config-plugins");

const LAUNCHER_ACTIVITY = "co.bex.launcher.LauncherActivity";

const opensFromIcon = (filter) =>
  filter.category?.some(
    ({ $ }) => $["android:name"] === "android.intent.category.LAUNCHER",
  );

/** Moves the icon's intent filter from `MainActivity` to `LauncherActivity`. */
function moveIcon(manifest) {
  const main = AndroidConfig.Manifest.getMainActivityOrThrow(manifest);
  const filters = main["intent-filter"] ?? [];
  const icon = filters.filter(opensFromIcon);
  // An earlier prebuild has moved it.
  if (icon.length === 0) return;
  main["intent-filter"] = filters.filter((filter) => !opensFromIcon(filter));
  AndroidConfig.Manifest.getMainApplicationOrThrow(manifest).activity.push({
    $: {
      "android:name": LAUNCHER_ACTIVITY,
      // The splash screen, which stays until MainActivity takes over.
      "android:theme": main.$["android:theme"],
      "android:exported": "true",
    },
    "intent-filter": icon,
  });
}

// Android's names for a new font size, display size and bold text.
const KEEPS_PAGE = ["fontScale", "density", "fontWeightAdjustment"];

/**
 * Android ends an activity and builds it anew for each change of the phone that
 * the activity does not name. The app would open on Status again, without the
 * text that was being typed. Expo's template names a turn and dark mode.
 */
function keepPage(manifest) {
  const { $ } = AndroidConfig.Manifest.getMainActivityOrThrow(manifest);
  const named = $["android:configChanges"]?.split("|") ?? [];
  $["android:configChanges"] = [...new Set([...named, ...KEEPS_PAGE])].join(
    "|",
  );
}

const START = "super.onCreate(null)";
const DROP_OLD_ADDRESS =
  "co.bex.launcher.dropOldAddress(this, savedInstanceState)";

/** What reads the address does so from `START` on. */
function dropOldAddress(source) {
  if (source.includes(DROP_OLD_ADDRESS)) return source;
  if (!source.includes(START))
    throw new Error(
      "bex-launcher: Expo's MainActivity starts in another way now. Without the change in this plugin, the link that started the app would open again each time Android has ended it.",
    );
  return source.replace(START, `${DROP_OLD_ADDRESS}\n    ${START}`);
}

const OLD_ANDROID_ONLY =
  "if (Build.VERSION.SDK_INT <= Build.VERSION_CODES.R) {";
const FIRST_IN_TASK = "if (isTaskRoot) {";

/**
 * Back on the first page puts the app behind the others. Since Android 12 the
 * system does that by itself, but only for the activity that has the icon: it
 * would end MainActivity, and the app would open anew the next time.
 */
function keepOnBack(source) {
  if (source.includes(FIRST_IN_TASK)) return source;
  if (!source.includes(OLD_ANDROID_ONLY))
    throw new Error(
      "bex-launcher: Expo's MainActivity handles Back in another way now. Without the change in this plugin, Back would end the app instead of leaving it open.",
    );
  return source.replace(OLD_ANDROID_ONLY, FIRST_IN_TASK);
}

module.exports = (config) =>
  withMainActivity(
    withAndroidManifest(config, (mod) => {
      moveIcon(mod.modResults);
      keepPage(mod.modResults);
      return mod;
    }),
    (mod) => {
      mod.modResults.contents = keepOnBack(
        dropOldAddress(mod.modResults.contents),
      );
      return mod;
    },
  );
