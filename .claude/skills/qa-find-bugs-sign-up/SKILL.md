---
name: qa-find-bugs-sign-up
metadata:
  internal: true
description: "Sign up on production in a real browser, check each step, delete the accounts, file fixes through /pm. Use for the daily walk or to QA sign-up."
---

# Task: walk production's sign-up → delete the accounts → file what broke

Sign up at `https://dashboard.bex.co` in a real browser: the email, the emailed code, the password, the payment step ([ADR075 D8](../../../docs/ADR075-user-onboarding.md), [ADR012 § 9e](../../../docs/ADR012-auth.md)). Findings are filed, not fixed.

Parse `$ARGUMENTS`:

- `wN` — the workstream findings are filed to. **Default `w28-routine`.**
- `DRY_RUN=1` — walk, clean up and report; write nothing to `.pm/` and do not `/land`.

Read [`../qa-find-bugs/SKILL.md`](../qa-find-bugs/SKILL.md) first. Its Phase 0 (preflight), Phases 3 to 7 (triage, root cause, dedupe, `/pm`, `/land`) and non-negotiables hold here, with `<wN>` as the target. Its Phase 1 does not: never sign in as the QA user.

## The accounts

Two of its production rules, create only in the QA workspace and save no account setting, have one exception here: an account whose address is `qa-signup-<yyyymmdd>-<8 hex>@bex.co`, the date today's in UTC and the hex random. **Create, change and delete no other account.** Leave the Name field empty: the workspace is then named after the address, which is how a leftover is found.

`scripts/qa-sign-up-code.sh` answers for these addresses only (exit codes in its header):

- `bash scripts/qa-sign-up-code.sh <address>` prints the newest code emailed to it, a sign-up's or a recovery's. Exit 5 is a finding: stderr says what is wrong with the email.
- `bash scripts/qa-sign-up-code.sh --accounts` lists the accounts and workspaces that exist, or `none`.

Never press **Add payment method**: no card and no Stripe page.

Delete only through the product, never through the database or Kratos's admin API: on `/setup/payment`, **Delete this account and self-host**, type `sudo delete my account`, **Delete account and continue**. It ends on `github.com/bex-co/bex`. If that is broken, file it and use Account Settings (`/settings`, Danger zone).

## The browser

Work in the window that is already open: the Playwright MCP server's own, which `/qa-find-bugs` uses too. Each new window appears on the user's screen, so open none (`newContext()`, `newPage()`) and leave this one open at the end, where the session's next run finds it. With no window open, the first call opens it. Only one agent can work in it at a time: never walk while another agent of this session hunts in it.

Set the window up once per run with `browser_run_code_unsafe`. Later calls find all of it on `page.context()`:

```js
async (page) => {
  const ctx = page.context();
  const cut = (url) => url.split("?")[0]; // queries carry flow ids and tokens
  if (!ctx.qaLog) {
    // Only once per window: a second listener logs every error twice.
    ctx.qaLog = [];
    // The dashboard's Google Analytics marks an automated browser's hits internal, and reports leave those out.
    await ctx.addInitScript(() =>
      Object.defineProperty(navigator, "webdriver", { get: () => true }),
    );
    ctx.on(
      "console",
      (m) =>
        m.type() === "error" && ctx.qaLog.push(`console: ${cut(m.text())}`),
    );
    ctx.on("weberror", (e) => ctx.qaLog.push(`uncaught: ${e.error()}`));
    ctx.on("requestfailed", (r) =>
      ctx.qaLog.push(`failed: ${r.method()} ${cut(r.url())}`),
    );
    ctx.on(
      "response",
      (r) =>
        r.status() >= 400 &&
        ctx.qaLog.push(
          `${r.status()}: ${r.request().method()} ${cut(r.url())}`,
        ),
    );
  }
  ctx.qaBefore ??= await ctx.cookies(); // another run's session, put back by qaDone
  const clear = async (p) => {
    const origin = "https://dashboard.bex.co";
    await p.goto(`${origin}/logo.png`); // reaches the site's storage without running its app
    await p.evaluate(() => sessionStorage.clear()); // the only storage "all" leaves
    const cdp = await ctx.newCDPSession(p);
    await cdp.send("Storage.clearDataForOrigin", {
      origin,
      storageTypes: "all",
    });
    await cdp.send("Network.clearBrowserCache");
    await cdp.detach();
    await ctx.clearCookies();
    ctx.qaLog.length = 0;
  };
  ctx.qaFresh = async (p, width, height) => {
    await clear(p);
    await p.setViewportSize({ width, height });
    await p.goto("https://dashboard.bex.co/auth/sign-up");
    await p.getByRole("textbox", { name: "Email" }).waitFor();
  };
  ctx.qaDone = async (p) => {
    await clear(p);
    await ctx.addCookies(ctx.qaBefore);
    ctx.qaBefore = ctx.qaPassword = undefined;
    await p.setViewportSize({ width: 1280, height: 900 });
    await p.goto("about:blank");
  };
};
```

- **Start each sign-up, and each leftover's removal, with** `await page.context().qaFresh(page, 390, 844)`, or `1280, 900`. It clears every cookie, the site's storage, the cache and the log, then opens the sign-up page as a new visitor gets it. That drops the session of the account before, so delete that account first.
- **End every run with** `await page.context().qaDone(page)`, one that stopped early included. It puts back the cookies the window had before, such as a QA user's session, and a desktop size.
- **The password** is made in the page and stays on the context: `ctx.qaPassword = await page.evaluate(() => Array.from(crypto.getRandomValues(new Uint8Array(24)), (b) => b.toString(36)).join("-"))`. Return `innerText()` from a page with a password field, never `ariaSnapshot()`, and use no other `browser_*` tool there: most answer with a snapshot. Both print what the field holds. Do not press **Show password** before a screenshot.
- **The code field submits itself** at the sixth digit, on sign-up and on recovery. Type it with `pressSequentially` and do not press **Continue**, which submits a second, empty code.
- **Wait for the text you expect, never a fixed time**: a password check takes seconds, and fields stay grey until the page has drawn the answer. The payment step is drawn once it shows `Workspace:`.
- Screenshot each step with `page.screenshot({ path, animations: "disabled" })`, named as `/qa-find-bugs` names them, with the address's date and 8 hex as `<yyyymmdd>` and `<run>`, and `signup390` or `signup1280` as `<surface>`. Look at it: text cut off, overlap, a page that scrolls sideways. The code page shortens a long address on purpose.
- Snippets have no `URL`, `fetch` or `require`.

Expected in the log, so not a finding:

- `400` from `/self-service/registration`, `/login` and `/settings`: Kratos answers so for the next step and for a refused value. `422` is its redirect.
- `401` from `/sessions/whoami` once signed out. The CORS error on the fetch of `/self-service/logout` at sign-out and after a deletion, which the log cuts at the address and follows with `failed: GET https://dashboard.bex.co/`, or there a `401` from `/self-service/logout/browser`.
- `404` from gravatar.com, `failed` for google-analytics.com, and requests a page change cancelled.
- `409` from `/graphql` just after a deletion.

Traefik lets one client send 10 sign-up submits at once and then one every 30 seconds; a whole walk sends 12. Sign-in has the same limit and a walk sends 6, since the password step signs in once by itself. Recovery is 5, then one every 5 minutes. "Too many attempts" within those numbers is a finding, past them it is yours.

## 1. Before: leftovers of an interrupted run

Run `--accounts`. Leave an account under 30 minutes old: another run may be using it. Name it in the report, and the next run removes it if it is still there. Remove each older one:

1. After `qaFresh`, `/auth/forgot-password`: the address, **Continue**, the code from the script. It signs in and lands on `/settings`.
2. Go to `/setup/payment` and delete it as above.

A recovery is two submits, so more than two leftovers need waits. Name each one you removed in the report.

## 2. Walk, at 390 and then at 1280

Each width is one account, from `qaFresh` to its deletion in step 3.

| Step | What must hold |
| --- | --- |
| Submit the email | The page asks for the code and names the address. The script exits 0. `--accounts` does not list the address |
| A wrong code (the right one, last digit changed) | An error says so and what to do. Still no account |
| The right code | The password step, signed in. `--accounts` lists the account |
| Reload, then open `/` | Both come back to the password step |
| The password `password`, refused | The error says why |
| The generated password | The payment step, which names the workspace and offers **Delete this account and self-host** and **Sign out** |
| **Sign out**, and again on the page that asks | The sign-in page, and no `ory_kratos_session` cookie in the window |
| Sign in with a wrong password | An error that does not say whether the account exists |
| Sign in with the right one | The payment step again |

Once per run, at 1280 between **Sign out** and the wrong password, while the account exists and the window is signed out. Open `/auth/sign-up` for each without `qaFresh`:

- The **GitHub** button on the sign-up page reaches `github.com/login`. Stop there: there is no GitHub test account.
- Sign up with the account's own address. After the code, the page says the account exists and links to sign in and to reset the password, and there is no session.

The email's wording is in `deploy/gitops/base/values/kratos-email-templates.values.yaml`; the script compares its subject and text on the code only.

## 3. After: delete and confirm

Delete each account from its payment step before the next width starts. After the last one, run `--accounts` until it lists none of yours, for at most 2 minutes: it reads Kratos's identities and bex's workspaces, and a deletion takes seconds. Then `qaDone`, and leave the window open. A walk that stopped early cleans up too, as in step 1 when the password is lost.

## 4. Report

- **First: any account or workspace that is left,** with its address.
- Each step at both widths, and which were skipped and why. A sign-up that cannot be completed is a blocker.
- How long each email took to be sent, from the script's stderr.
- Leftovers removed, findings filed or deduped, and the shipped HEAD.
