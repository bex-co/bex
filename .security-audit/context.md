# Security context: bex

<!--
The organisation context file of the vendored security-audit skill (.claude/skills/security-audit/ORG-CONTEXT-TEMPLATE.md).
Each topic is a posture the owners accepted and recorded in .pm/DO_NOT_DO.md under its anchor, or in the ADR section
it names: a finding whose only fix reverses it is an accepted residual, not open work. A packet gets at most 2 KB of
topics, chosen by the words of its Signals: line, so keep each topic short.
-->

## onbex.co is not on the Public Suffix List (#PSL)

Signals: onbex, bex_base_domain, base_domain, public_suffix, psl

- Accepted residual: tenant apps share `onbex.co`, which browsers treat as one site, so an app can set a cookie for `.onbex.co` (`.pm/DO_NOT_DO.md` `#PSL`, ADR080 #8). Unsetting `BEX_BASE_DOMAIN` is no fix: it removes every app's address. Is the finding more than this cookie scope?

## CI runs on GitHub-hosted runners (#CI-RUNNERS)

Signals: ubuntu, github_token, workflow_dispatch, pull_request, runner

- Every job runs on `ubuntu-24.04-arm`, or `ubuntu-latest` for amd64 image work (`.pm/DO_NOT_DO.md` `#CI-RUNNERS`, ADR083 §Amendment 2026-11-09, ADR019 §Decision 5). Moving jobs to self-hosted runners is no fix.
- `scripts/github-actions-validate.sh` checks the credential boundary per job: a credentialed job rejects `pull_request`, a registry publisher without an environment is main-only with only `GITHUB_TOKEN`, production secrets sit in main-only environments. Does this job break one? That is a real finding.

## OpenSandbox tenant keys are plaintext at rest (#SANDBOX-KEY-AT-REST)

Signals: sandbox_tenant_key, opensandbox, osk

- Accepted residual: each workspace's `osk-` key is stored in plaintext in `sandbox_tenant_keys`, and only bex-api reaches `opensandbox-server` (`.pm/DO_NOT_DO.md` `#SANDBOX-KEY-AT-REST`, ADR047, ADR090). A hash-only store would fail every sandbox call. Can anything but bex-api reach OpenSandbox or read the key?

## Kratos, Hydra and OpenFGA own authentication (#AUTH-UPSTREAM)

Signals: kratos, openfga, oauth, consent, challenge

- Kratos owns identity, sessions, recovery and second factors; Hydra owns OAuth2 clients, grants, tokens and consent; OpenFGA owns authorization (`.pm/DO_NOT_DO.md` `#AUTH-UPSTREAM`, ADR012). Give the upstream configuration, hook or release that fixes a finding, never a bex-side store, token or check beside theirs. Does bex code bypass an upstream decision?

## Account-security gaps the owner declined (#AUTH-DECLINED)

Signals: password, privileged, cliauth, logout

- Accepted divergences from Render (`.pm/DO_NOT_DO.md` `#AUTH-DECLINED`, ADR018 identity, workspaces and account): an account's email does not change at all until Kratos can confirm the new address first (user decision 2026-12-23, `#AUTH-UPSTREAM`, ADR012 §9b), so any way to change it is a finding; a password change asks for no current password (Kratos's privileged session is the step-up); the dashboard lists no per-login CLI tokens. Is the finding one of these, or a defect beside them?

## The mobile app's sign-in and its stored session (ADR012 §8b)

Signals: account_choice, select_account, screen_hint, auth_session, oauth2redirect, keychain, reinstall, uninstall

- Accepted: Log out ends the app's session and leaves the system browser's, so whoever holds the unlocked phone can continue as the previous account without a password. The next sign-in asks which account goes on (ADR012 §8b, 2026-12-24). A `prompt=login`, a private browser session and ending the browser's session were not chosen.
- Accepted: deleting the app on an iPhone does not sign it out. iOS keeps the Keychain item, so a reinstall on the same phone refreshes and opens the same session until the refresh token expires (ADR012 §8b, 2026-12-26). Ending that session at the first start after a reinstall was not chosen. Can the item reach another phone, or outlive a finished Log out?
- Accepted: the callback is a private-use scheme, `co.bex.mobile:/oauth2redirect`, not an https link (ADR012 §8b). The consent page shows on every authorization (`clientIdentityAssured`). Can an app get a code without that page, or redeem one without the verifier of its own request?

## Running code in a service implies its environment (#CODE-IMPLIES-ENV)

Signals: appjob, one_off, start_command, startcommand, build_command, buildcommand, jobs

- Accepted residual: a one-off job runs with the service's environment variables and secret files, for an API key with Services Read & write and for a Developer in a Protected Environment (`.pm/DO_NOT_DO.md` `#CODE-IMPLIES-ENV`, ADR118, ADR018 services lifecycle). Both can also change the start command or image. It holds on a suspended service there too, where such a change waits for an Admin's resume (user decision 2026-12-28).
- Accepted residual: a connected app with `bex.write` may change what a service runs, and so can reach its variables and secret files (user decision 2026-12-28, ADR012 §7). Does an app create a job or read the values without `bex.sensitive`, or does a caller reach the values of a service whose code it may not change?

## What a compromised operator already holds (#OPERATOR-COMPROMISE)

Signals: datadog, podrole, cnpg, egressdeny, endpointselector

- Accepted residual: the Datadog agent webhook trusts Pod annotations, and the tenant node and metadata denies choose Pods by labels; only the operator and the platform's controllers write either (`.pm/DO_NOT_DO.md` `#OPERATOR-COMPROMISE`). Can a tenant, or a component with less access than the operator, set one? Does a compromised operator pass a limit that `operator-workload-admission.yaml` states?

## Reading a child agent session (#CHILD-SESSION-READ)

Signals: childsession, child_session, spawn, descendant

- Accepted residual: a parent session reads the outcome of a session it started without a new check of its creator's role (`.pm/DO_NOT_DO.md` `#CHILD-SESSION-READ`, ADR102). The other child verbs act as the member the parent's current turn works for, who is its creator only when that turn is theirs (ADR102 D9). When a member's role or membership no longer lets them start agent turns, the turns they started end, on any session, and colleagues' turns go on (ADR047), so a parent that still runs after that works for someone who may open the child. Can a parent read a session outside its descendants?

## The exported .env file is Render's format (#ENV-EXPORT-FORMAT)

Signals: env_export, formatenvexport, dotenv, downloadenvfile

- Accepted residual: a value in an exported `.env` file can hold a command that runs if someone loads the file with a shell's `source`; the format is Render's, and parity comes first (`.pm/DO_NOT_DO.md` `#ENV-EXPORT-FORMAT`). Only someone who may change the variables can write such a value. Does bex itself, a script or a doc load the file that way, or does someone without that access reach a value?

## What a sign-out leaves in the browser (#SIGN-OUT-KEEPS)

Signals: pending_invite, recent_searches, forget_tab_records, clear_browser_account, selected_workspace

- Accepted residual: a sign-out keeps an invite that was opened and not answered (Switch accounts takes it up), the recent searches, the selected workspace's id and dismissed banners, as ADR012 §8c-2 lists (`.pm/DO_NOT_DO.md` `#SIGN-OUT-KEEPS`). An invite is accepted only by the address it was sent to, and the recent searches are shown to their own account only. Does a credential, a secret value or a draft stay, or is one account shown another's data?

## The consent form's CSRF secret is optional (#CONSENT-CSRF-OPTIONAL)

Signals: consent_csrf, csrf_token

- Accepted residual: without `CONSENT_CSRF_SECRET` the consent form's CSRF token is a plain hash of the challenge and the session id (`.pm/DO_NOT_DO.md` `#CONSENT-CSRF-OPTIONAL`, ADR131 Residuals). It is defense in depth behind the same-origin check and the subject check. Can a decision pass without one of those two?
