#!/usr/bin/env node
// Opens the app on a running Android emulator, signs in and walks the main
// screens against ../fixtures/server.js, as mobile-android.yml does nightly.
// Usage: node e2e/android/run.js <debug.apk> [evidence directory]
const { spawn } = require("node:child_process");
const { mkdirSync, openSync } = require("node:fs");
const path = require("node:path");
const {
  alertData,
  startServer,
  LIVE_LOG,
  NEWEST_LOG,
} = require("../fixtures/server");
const device = require("./device");

const { back, reach, see, tap, tapAt, tapTab } = device;
const PORT = 4010;
const ORIGIN = `http://localhost:${PORT}`;
const METRO_PORT = 8081;

const SERVICE_ROW = /^fixture-web, Web service, status Running$/;
const INVITATION = `https://dashboard.bex.co/team-invite/${"0".repeat(32)}`;

const postgresAlert = (session) =>
  alertData(session, "postgres_unavailable", "/databases/dpg-fixture");

/**
 * Status is in front: any page of a link or an alert would cover the tabs. A
 * start of the app can take a minute on a busy machine.
 */
async function seeStatus() {
  await tapTab("Alerts", 90);
  await tapTab("Status");
  await see(SERVICE_ROW);
}

/**
 * Tab goes round these buttons, here in the order of the alphabet, and to no
 * other. `reached` is what had the focus before, when that counts too.
 */
async function tabStaysOn(buttons, ...reached) {
  for (let press = 0; press < 3 * buttons.length; press++) {
    await device.pressKey("TAB");
    reached.push(await device.focused());
  }
  if (String([...new Set(reached)].sort()) !== String(buttons))
    throw new Error(`Tab went to ${reached.join(" | ")}`);
}

/** Each starts on Status and ends there. */
const journeys = {
  // The first start waits for Metro to build the bundle.
  "sign-in": async () => {
    await device.restartApp();
    await tap("Continue securely", 300);
    await tap("Allow fixture sign-in", 60);
    await see(SERVICE_ROW, 60);
  },
  status: async () => {
    await see("Resource health");
    await see("3 Healthy");
    await reach(SERVICE_ROW);
    await reach(/^fixture-postgres, .*Available$/);
    await reach(/^fixture-cache, .*Available$/);
  },
  service: async () => {
    await tapAt(await reach(SERVICE_ROW));
    await see("Current state");
    await see("Falkenstein, Germany");
    await reach("Restart service");
    await reach(/^CPU, current /);
    await reach("Serve the fixture page");
    await back();
  },
  // On 2026-12-29 Android handed over the half that came as if it were whole, and
  // its HTTP client sent one restart five times (modules/bex-http).
  "broken answers": async () => {
    server.breakOff("MobileServiceSupervision", 2);
    server.breakOff("MobileRestartService", Infinity, { unanswered: true });
    const before = server.asked("MobileServiceSupervision");
    await tapAt(await reach(SERVICE_ROW));
    await see("Current state");
    const reads = server.asked("MobileServiceSupervision") - before;
    if (reads < 3) throw new Error(`the page was read ${reads} times`);
    await tapAt(await reach("Restart service"));
    await tap("Confirm");
    await see(/^No answer came, and the action may have been carried out/);
    const restarts = server.asked("MobileRestartService");
    if (restarts !== 1) throw new Error(`restarted ${restarts} times`);
    await back();
  },
  logs: async () => {
    await tapAt(await reach(SERVICE_ROW));
    await tapAt(await reach("Inspect logs"));
    await see(NEWEST_LOG);
    await see("Live");
    await see(LIVE_LOG, 40);
    await back();
    await see("Inspect logs");
    await back();
  },
  postgres: async () => {
    await tapAt(await reach(/^fixture-postgres, /));
    await see("PostgreSQL 18");
    await see("Basic 256MB");
    await reach("Database responded");
    await reach("42 MB");
    await back();
  },
  "key-value": async () => {
    await tapAt(await reach(/^fixture-cache, /));
    await see("Valkey 8");
    await see("Starter");
    await reach("Key Value insights");
    await reach(/^Memory used, current .*, samples in the last hour: \d+$/);
    await back();
  },
  activity: async () => {
    await tapTab("Activity");
    await see("Explore service activity");
    await tapAt(await reach(SERVICE_ROW));
    await see("Current state");
    await back();
    await tapTab("Status");
  },
  sessions: async () => {
    await tapTab("Sessions");
    await reach("Fix the fixture page");
    await see("Completed");
    await tapTab("Status");
  },
  alerts: async () => {
    await tapTab("Alerts");
    // Its name for a screen reader.
    await see(/^Deploy failed for fixture-web, The build .*, unread$/);
    await tapTab("Status");
  },
  settings: async () => {
    await tap("Open menu");
    await tap(/^Signed in as Fixture Owner /);
    await see("Color scheme");
    await see("owner@example.com");
    await reach("Log out");
    await tap("Close settings");
    await see("Close menu");
    await back();
  },
  // For each of these Android ended the page and opened the app on Status again,
  // without the text that was being typed. React Native then told the JavaScript
  // a font size only when the app came to the front (modules/bex-launcher).
  "text size": async () => {
    const stacked = (wanted) =>
      device.stacked("Data center", "Falkenstein, Germany", wanted);
    await tapAt(await reach(SERVICE_ROW));
    await stacked(false);
    await device.keepWith(async () => {
      await device.setFontScale(2);
      await stacked(true);
      await device.setDensity(500);
      await stacked(true);
      await device.home();
      await device.setFontScale(1);
      await device.setDensity();
      await device.reopen();
      await stacked(false);
      // Android drew the bold letters in the box of the thin ones, which cut off
      // the last word. The screen's text says that word all the same.
      const { width } = await see("Data center");
      await device.setBoldText(true);
      await device.seeWidth("Data center", (bold) => bold > width);
      await stacked(false);
      await device.setBoldText(false);
      await device.seeWidth("Data center", (thin) => thin === width);
    });
    await back();

    await tapTab("Sessions");
    await tap("New session");
    await tap("Ask anything");
    await device.type("unsaved");
    await device.keepWith(async () => {
      for (const [fontScale, density] of [[2, 500], [1]]) {
        await device.setFontScale(fontScale);
        await device.setDensity(density);
        await see("unsaved");
        // It is at the right edge, which a page of the old size went past.
        await see("Assign task");
      }
    });
    await tap("Close");
    await tapTab("Status");
  },
  // React Native sent Android no new padding for a new display size, and the tab
  // bar's badge kept its letters too. A page under another one missed more: the
  // size of a field's letters, and bold text.
  "smaller display size": async () => {
    const open = async (density) => {
      await device.setDensity(density);
      await device.restartApp();
      await seeStatus();
    };
    const texts = ["Search resources", "1"];
    await open(374);
    const fresh = [];
    for (const text of texts) fresh.push(await device.lettersOf(text));
    const whole = async () => {
      for (const [index, { high, pixels }] of fresh.entries())
        await device.seeLetters(
          texts[index],
          (now) =>
            Math.abs(now.high - high) <= 2 &&
            Math.abs(now.pixels / pixels - 1) < 0.1,
        );
    };

    const underService = async (change) => {
      await tapAt(await reach(SERVICE_ROW));
      await see("Current state");
      await change();
      await see("Current state");
      await back();
    };

    await open(540);
    await device.keepWith(async () => {
      await underService(() => device.setDensity(374));
      await whole();
      await device.setDensity(540);
      await see("Resource health");
      await device.setDensity(374);
      await whole();

      await underService(() => device.setBoldText(true));
      const [{ pixels }] = fresh;
      await device.seeLetters(texts[0], (now) => now.pixels > pixels * 1.1);
      await device.setBoldText(false);
      await whole();
      await device.setDensity();
    });
  },
  // Android still builds the app again in its process for what bex does not handle
  // itself. A session restored a second time once left "Workspace unavailable",
  // in most tries but not all.
  "built again": async () => {
    for (let time = 0; time < 4; time++) {
      await device.rebuild();
      await tapAt(await reach(SERVICE_ROW));
      await see("Current state");
      await back();
    }
  },
  // Tab went on through the buttons of the page below the notice, and Enter pressed
  // one that nobody saw (modules/bex-covered).
  "keys on a covered page": async () => {
    await tapAt(await reach(SERVICE_ROW));
    await see("Current state");
    // Past the actions, which are off for a moment when the page is back.
    for (let press = 0; press < 4; press++) await device.pressKey("TAB");
    const before = await device.focused();
    server.breakOff("MobileViewerCapabilities", Infinity, { unanswered: true });
    await see("Access not confirmed", 90);
    await tabStaysOn(
      ["Back to Status", "Go back", "Try again"],
      await device.focused(),
    );
    server.breakOff("MobileViewerCapabilities", 0);
    await see("Current state", 60);
    const after = await device.focused();
    if (!/^CPU/.test(before) || after !== before)
      throw new Error(`the focus went from ${before} to ${after}`);
    await back();
  },
  // Tab went on through the page beside the menu too, and letters went into its
  // search field.
  "keys in the open menu": async () => {
    for (let press = 0; press < 10; press++) {
      if ((await device.focused()) === "Open menu") break;
      await device.pressKey("DPAD_UP");
    }
    await device.pressKey("ENTER");
    await see("Close menu");
    await tabStaysOn([
      "Close menu",
      "Fixture workspace, Admin · Pro",
      "Signed in as Fixture Owner owner@example.com",
    ]);
    await device.focusOn("Close menu");
    await device.pressKey("ENTER");
    await device.focusOn("Open menu");

    await tap("Search resources");
    await device.type("none");
    await see("Clear filters");
    await tap("Open menu");
    await see("Close menu");
    await device.type("more");
    await back();
    await see("none");
    await tap("Clear filters");
    await see(SERVICE_ROW);
  },
  // The keyboard app stayed connected to the field, which was gone with its page,
  // and took each Tab and the first Back (modules/bex-covered).
  "keys after a search": async () => {
    for (const open of [
      () => tap(SERVICE_ROW),
      () => device.openLink("bex:///services/srv-fixture"),
    ]) {
      await tap("Search resources");
      await device.type("web");
      await see("Clear search");
      await open();
      await see("Current state");
      await device.pressKey("TAB");
      await device.focusOn("Go back");
      await device.pressKey("TAB");
      await device.focusOn("Restart service");
      await back();
      await tap("Clear search");
    }
  },
  // Enter took the focus out of the field and gave it to the first button of the
  // page, which the next Enter pressed: in the logs that was Go back. The Done key
  // on the screen still has to close the keyboard (modules/bex-covered).
  "enter in a search": async () => {
    const search = async (field, word) => {
      await tap(field);
      await device.keyboardOpen(true);
      await device.type(word);
      for (let press = 0; press < 2; press++) {
        await device.focusOn(word);
        await device.pressKey("ENTER");
      }
      await device.focusOn(word);
      await tap(word);
      await device.keyboardOpen(true);
      await device.pressDone();
      await device.keyboardOpen(false);
      await see(word);
    };
    await search("Search resources", "web");
    await tap("Clear search");
    await tapAt(await reach(SERVICE_ROW));
    await tapAt(await reach("Inspect logs"));
    await search("Search logs", "fixture");
    await back();
    await see("Inspect logs");
    await back();
  },
  rotation: async () => {
    await tapAt(await reach(SERVICE_ROW));
    for (const quarter of [1, 0]) {
      await device.setRotation(quarter);
      await reach("Inspect logs");
      await reach("Current state");
    }
    await back();
  },
  // Android ends what Back leaves, unless modules/bex-launcher prevents it.
  back: async () => {
    await device.keepWith(async () => {
      await back();
      await device.homeInFront(true);
      await device.reopen();
      await see(SERVICE_ROW);
    });
  },
  // Android starts an ended app with the intent of its first start. When that held
  // an alert, it opened again at each way back, also in place of the one tapped
  // (modules/bex-launcher).
  "tapped alerts": async () => {
    const session = await device.sessionId();
    const cache = () =>
      alertData(session, "key_value_unhealthy", "/key-values/red-fixture");
    const read = () => server.asked("MobileMarkPushNotificationRead");
    const before = read();

    await device.stopApp();
    await device.tapAlert(postgresAlert(session));
    await see("Basic 256MB", 60);
    await device.home();
    await device.endApp();
    await device.tapAlert(cache());
    await see("Starter", 60);

    await device.home();
    await device.endApp();
    await device.reopen();
    await seeStatus();
    if (read() - before !== 2)
      throw new Error(`${read() - before} alerts opened, not 2`);

    await device.stopApp();
    await device.tapTwoAlerts(postgresAlert(session), cache());
    await see("Starter", 60);
    await back();
  },
  // The same with a link: its page opened at each way back, also after a log out.
  // And an alert waited behind an invitation that had started the app.
  "links that start the app": async () => {
    await device.stopApp();
    await device.openLink(INVITATION);
    await tap("Back to Status", 90);
    await see(SERVICE_ROW);
    await device.home();
    await device.endApp();
    await device.reopen();
    await seeStatus();
    // The one that brings an ended app back opens, and once too.
    await device.home();
    await device.endApp();
    await device.openLink("bex:///services/srv-fixture");
    await see("Current state", 90);
    for (let time = 0; time < 2; time++) {
      await device.rebuild();
      await seeStatus();
    }

    await device.stopApp();
    await device.openLink(INVITATION);
    await see("Accept invitation", 90);
    await device.home();
    await device.tapAlert(postgresAlert(await device.sessionId()));
    await see("Basic 256MB", 90);
    await back();
  },
  // The person leaves the browser for the code in an email and comes back by the
  // app's icon, closes the page and asks again, and then Android ends the app
  // behind the browser: each once lost the sign-in. Last, because a failure
  // leaves nobody signed in.
  "sign-in again": async () => {
    await tap("Open menu");
    await tap(/^Signed in as Fixture Owner /);
    await tapAt(await reach("Log out"));
    await tap("LOG OUT");
    await tap("Continue securely");
    await see("Allow fixture sign-in", 60);
    for (const store of [false, true]) {
      await device.reopen({ store });
      await see("Allow fixture sign-in");
    }
    await back();
    await tap("Continue securely");
    await see("Allow fixture sign-in", 60);
    await device.endApp();
    await device.reopen();
    await tap("Allow fixture sign-in");
    await see(SERVICE_ROW, 90);
  },
};

const problems = [];
let server;

/** Back to a known screen after a failure, whatever is open. */
async function recover() {
  await device.setRotation(0);
  await device.setFontScale(1);
  await device.setDensity();
  await device.setBoldText(false);
  await device.restartApp();
  await see(SERVICE_ROW, 90);
}

async function walk(evidence) {
  const failed = [];
  for (const [name, journey] of Object.entries(journeys)) {
    const started = Date.now();
    try {
      problems.length = 0;
      await journey();
      if (problems.length)
        throw new Error(`the fixture was asked:\n${problems.join("\n")}`);
      console.log(
        `ok   ${name} (${Math.round((Date.now() - started) / 1000)}s)`,
      );
    } catch (error) {
      failed.push(name);
      console.error(`FAIL ${name}: ${[error.message, ...problems].join("\n")}`);
      await device.keepEvidence(evidence, name.replace(" ", "-"));
      if (name === "sign-in") break;
      await recover().catch(({ message }) => console.error(message));
    }
  }
  return failed;
}

async function main([apk, evidence = "tmp/android-evidence"]) {
  if (!apk) throw new Error("usage: run.js <debug.apk> [evidence directory]");
  mkdirSync(evidence, { recursive: true });

  // The emulator reaches it through `adb reverse`, below.
  server = await startServer(PORT, {
    origin: ORIGIN,
    onProblem: (problem) => problems.push(problem),
  });

  const log = openSync(path.join(evidence, "metro.log"), "w");
  const metro = spawn("yarn", ["expo", "start", "--port", `${METRO_PORT}`], {
    cwd: path.join(__dirname, "../.."),
    detached: true,
    stdio: ["ignore", log, log],
    env: {
      ...process.env,
      CI: "1",
      EXPO_OFFLINE: "1",
      // Otherwise a notice of a console warning covers the tab bar.
      EXPO_PUBLIC_BEX_NO_DEVTOOLS: "1",
      EXPO_PUBLIC_BEX_API_URL: ORIGIN,
      EXPO_PUBLIC_BEX_DASHBOARD_URL: ORIGIN,
      EXPO_PUBLIC_BEX_OAUTH_ISSUER: ORIGIN,
      EXPO_PUBLIC_BEX_OAUTH_AUDIENCE: `${ORIGIN}/mcp`,
      EXPO_PUBLIC_BEX_OAUTH_CLIENT_ID: "bex-mobile",
    },
  });
  try {
    await device.prepare(apk);
    for (const port of [PORT, METRO_PORT])
      await device.adb("reverse", `tcp:${port}`, `tcp:${port}`);
    await device.waitForMetro(METRO_PORT);
    const failed = await walk(evidence);
    if (failed.length) throw new Error(`failed: ${failed.join(", ")}`);
  } finally {
    process.kill(-metro.pid);
    server.closeAllConnections();
    server.close();
  }
}

main(process.argv.slice(2)).catch((error) => {
  console.error(error.message);
  process.exitCode = 1;
});
