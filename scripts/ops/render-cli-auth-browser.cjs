#!/usr/bin/env node
/*
 * Drive the browser half of the official Render CLI device flow. This helper
 * deliberately starts a real Chrome process; the shell verifier owns the CLI,
 * token assertions, and cleanup. `playwright-core` is supplied through
 * NODE_PATH by scripts/render-cli-auth-e2e.sh so the product does not gain a
 * runtime browser dependency.
 */
const { chromium } = require("playwright-core");

const [, , verificationURL] = process.argv;
if (!verificationURL) {
  console.error("usage: render-cli-auth-browser.cjs <verification-url>");
  process.exit(2);
}

async function credentialsFromStdin() {
  const chunks = [];
  for await (const chunk of process.stdin) chunks.push(chunk);
  const [email, password, end] = Buffer.concat(chunks).toString().split("\0");
  if (!email || !password || end !== "") {
    throw new Error(
      "expected NUL-delimited email and password on standard input",
    );
  }
  return { email, password };
}

const executablePath =
  process.env.CHROME_BIN ||
  (process.platform === "darwin"
    ? "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
    : undefined);

// Diagnostics never print page text, query strings, or field values — only
// the path and the shape of the form on it.
async function debugPage(page, path) {
  if (process.env.DEBUG_BROWSER !== "1") return;
  await page.waitForTimeout(1_000);
  const inputs = await page.locator("input").evaluateAll((nodes) =>
    nodes.map((node) => ({
      name: node.getAttribute("name"),
      type: node.getAttribute("type"),
    })),
  );
  console.error(`page ${path} inputs: ${JSON.stringify(inputs)}`);
}

// submitPasswordLogin fills and submits the password method. On a Hydra
// re-authentication (`?login_challenge=…`) the password field starts collapsed
// behind a plain `type="button"` disclosure (the Ory auth picker, accessible
// name "Password …") and the identifier is present but hidden. That collapsed
// page has NO `button[name="method"]` — the submit only appears once the
// disclosure expands — so the helper waits for whichever of the visible
// password field or the disclosure renders first, expands when needed, and
// fills the identifier only when it is fillable. On a first login both fields
// are visible and the extra click never happens (w9/062).
async function submitPasswordLogin(page, email, password) {
  const method = page.locator('button[name="method"][value="password"]');
  const passwordField = page.locator('input[name="password"]');
  const disclosure = page
    .locator('[data-testid="ory/form/auth-picker/password"]')
    .or(page.getByRole("button", { name: /^password\b/i }));
  await passwordField
    .or(disclosure)
    .first()
    .waitFor({ state: "visible", timeout: 30_000 });
  if (
    !(await passwordField
      .first()
      .isVisible()
      .catch(() => false))
  ) {
    await disclosure.first().click();
    await passwordField.first().waitFor({ state: "visible", timeout: 30_000 });
  }
  const identifier = page.locator('input[name="identifier"]');
  if (
    await identifier
      .first()
      .isVisible()
      .catch(() => false)
  ) {
    await identifier.first().fill(email);
  }
  await passwordField.first().fill(password);
  // The password method button specifically — production's login page also
  // renders social-login submit buttons (Sign in with GitHub), so a bare
  // button[type="submit"] is ambiguous there.
  await method.first().click();
}

// approveConsent clicks Approve, the one click of a device login, once the page
// names the account and shows the code the CLI printed.
async function approveConsent(page, email) {
  const code = new URL(verificationURL).searchParams.get("user_code");
  const shown = { account: email, "device code": code };
  for (const [what, text] of Object.entries(shown)) {
    await page
      .getByText(text, { exact: true })
      .first()
      .waitFor({ state: "visible", timeout: 30_000 })
      .catch(() => {
        throw new Error(`the consent page does not show the ${what}`);
      });
  }
  await page.locator('button[value="approve"]').first().click();
}

(async () => {
  const { email, password } = await credentialsFromStdin();
  const browser = await chromium.launch({
    executablePath,
    headless: process.env.HEADED !== "1",
  });
  try {
    // The dashboard answers in the browser's language; the checks read English.
    const context = await browser.newContext({ locale: "en-US" });
    const page = await context.newPage();
    if (process.env.DEBUG_BROWSER === "1") {
      page.on("response", (response) => {
        const url = new URL(response.url());
        if (
          url.hostname === "localhost" &&
          (url.pathname.startsWith("/oauth2/") ||
            url.pathname.startsWith("/auth/") ||
            url.pathname.startsWith("/self-service/"))
        ) {
          console.error(`response: ${response.status()} ${url.pathname}`);
        }
      });
    }
    await page.goto(verificationURL, { waitUntil: "domcontentloaded" });

    // The flow's legs differ per environment and per session state, so drive
    // whichever page is on screen instead of a fixed sequence. The device page
    // posts its code and moves on by itself, so it is not one of them. Each leg
    // is idempotent, so an environment that omits one simply never enters that
    // branch (w9/062).
    for (let leg = 0; leg < 8; leg += 1) {
      await page.waitForURL(
        /\/auth\/(?:login|device\/success|consent)(?:\?|$)/,
        { timeout: 30_000 },
      );
      const before = page.url();
      const path = new URL(before).pathname;
      await debugPage(page, path);
      if (path === "/auth/device/success") break;
      if (path === "/auth/login") {
        await submitPasswordLogin(page, email, password);
      } else {
        await approveConsent(page, email);
      }
      // A leg's submit navigates. Waiting for the URL to actually change keeps
      // the next iteration from re-reading the page it just left and acting on
      // a control that is already gone. A leg that legitimately stays put falls
      // through to the next iteration, which the loop bound covers.
      await page
        .waitForURL((url) => url.toString() !== before, { timeout: 30_000 })
        .catch(() => {});
    }

    await page.waitForURL(/\/auth\/device\/success(?:\?|$)/, {
      timeout: 30_000,
    });
    await page
      .getByText(/render cli|connected/i)
      .first()
      .waitFor({
        state: "visible",
        timeout: 10_000,
      });
    console.log("authorized browser session");
  } finally {
    await browser.close();
  }
})().catch((error) => {
  console.error(error instanceof Error ? error.stack : String(error));
  process.exit(1);
});
