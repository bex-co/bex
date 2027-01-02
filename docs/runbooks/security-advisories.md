# Runbook: publish a bex security advisory or breach notice and notify affected workspaces

**What it is:** When a platform, base-image, CA-store, or native-runtime vulnerability needs customers to act — redeploying a service, bumping a pinned language version, or updating a Dockerfile or prebuilt image — bex publishes a security advisory on `bex.co/docs` and emails the admins of affected workspaces. This matches Render's security advisory practice (the four October–November 2026 advisories — `advisory-emudhra`, `advisory-php2shell`, `advisory-ruby2shell`, `advisory-upload2shell` — and Render's shared responsibility model, [render-artifacts/docs-pages.md](../render-artifacts/docs-pages.md#advisories)). Board: `w4/749`.

A breach of bex's own systems is a different case with its own promise: [§6](#6-tell-customers-about-a-breach-of-bexs-own-systems).

`status.bex.co` covers operational availability only. Security advisories live on `bex.co/docs/advisory-<slug>` (built from `docs/advisory-<slug>.md` in the private site repository `bex-co/eden-cms-v2`), and mandatory customer emails go through the [ADR052](../ADR052-notifications.md) notification path.

> **Approval gate:** Never publish a security advisory page, push to `bex-co/eden-cms-v2`, or send email to customer workspaces without explicit maintainer approval of the final wording and recipient list.

## 1. Decide whether a fix gets an advisory

Publish a security advisory when **any** of the following holds:

1. **Running native services stay vulnerable until rebuilt or redeployed.** A container keeps the toolchain, system package, or CA bundle it was built on until a fresh build runs (for example, Ghostscript in the common image for CVE-2026-125396 "Upload2Shell", or system CA certificates for eMudhra). Even when bex triggers a fleet rebuild through [`.github/workflows/platform-rebuild.yml`](../../.github/workflows/platform-rebuild.yml), an advisory records the fix, the UTC cutoff, and what Docker or prebuilt-image users still need to do.
2. **Customers must change their own repo, runtime pin, or container image.** A platform patch alone cannot move a service pinned to an older line in `.ruby-version` / `RUBY_VERSION` / `.node-version` / `NODE_VERSION` (such as Ruby2Shell), a language-managed dependency (such as Python `certifi` for eMudhra), a Dockerfile base image, or a prebuilt registry image.
3. **A static site's build toolchain or output is affected** (for example, a build-time Node.js or Ruby vulnerability where customers must update their runtime version and redeploy).

Routine dependency bumps with no security impact, and platform-internal patches that take effect automatically without customer action or risk of stale running containers, do not need a customer advisory.

## 2. Establish the fix, UTC cutoff, and affected workspaces (read-only first)

Before drafting anything, establish the exact facts from the repository and production:

1. **Fix commit and patched versions.** Record the CVE / GHSA / Debian DLA identifier, the exact patched package or runtime versions (for native toolchains and common-image packages, check `lego/operator/internal/build/native.go`, `lego/operator/internal/build/nativebases.go`, and [ADR060](../ADR060-build-worker-reliability-and-performance.md)), and the `main` commit SHA that introduced the fix.
2. **Production UTC cutoff.** Find the earliest `chore(deploy): pin platform images to <sha>` commit on `origin/main` whose pinned SHA contains the fix commit:

   ```bash
   git log --reverse --ancestry-path <fix-sha>..origin/main --oneline
   git log --grep='pin platform images' --format='%h %cI %s' -n 30 origin/main
   ```

   An operator rollout finishes 2–4 minutes after the pin lands. Record the pin timestamp as the public UTC cutoff (and round up a few minutes when running `platform-rebuild --since` so any build during the rollout counts as pending).

3. **Read-only fleet check.** Fetch the production app cluster kubeconfig (`bash scripts/ops/fetch-app-kubeconfig.sh <path outside the repo>`) and run the read-only plan:

   ```bash
   kubectl -n bex-system exec deploy/bex-api -c api -- \
     /api platform-rebuild --since <RFC3339-cutoff>
   ```

   Or trigger [`.github/workflows/platform-rebuild.yml`](../../.github/workflows/platform-rebuild.yml) with `mode: plan`. When a vulnerability lives in a specific base layer or package, verify running tenant images against the old and fixed layer digests (and `dpkg-query` / runtime version checks on first-party pods) rather than assuming every pending service carries the package.

4. **Classify affected workspaces.**
   - Exclude services that have never had a live deploy (no running container on the vulnerable image; their next successful build starts from the fixed image).
   - Separate first-party workspaces ([`scripts/lib/first_party_workspaces.txt`](../../scripts/lib/first_party_workspaces.txt)) from customer workspaces.
   - Keep other tenants' workspace IDs, service names, and emails out of public logs, `.pm/` notes, and `docs/`: hash them (IDs by piping the text through [`scripts/ops/lib/public_log.py`](../../scripts/ops/lib/public_log.py), each name or email with its `tag <kind> <value>` command) or report aggregate counts only.
5. **Decide whether bex rebuilds native services first.** For a transparent base-image or system-package fix that requires no customer config change, run `platform-rebuild` in `apply` batches (first-party services first, then customer services with maintainer approval) to clear running native services as quickly as possible. For a fix that requires a customer version bump or Dockerfile change, do not force-rebuild unpatched code; publish the advisory and email the affected workspaces instead.

## 3. Draft and publish the advisory page on `bex.co/docs`

Author one markdown page per advisory at `docs/advisory-<slug>.md` in `bex-co/eden-cms-v2`, served at `https://bex.co/docs/advisory-<slug>` (mirroring Render's `https://render.com/docs/advisory-<slug>` URLs).

Include these sections:

- **Frontmatter:** `id: advisory-<slug>`, `title: "Advisory: <short title>"`, `description`, `keywords: [bex, security, advisory, <cve-or-slug>, ...]`.
- **Summary:** disclosure date, CVE / GHSA / DLA links, what is affected and what an attacker can do, whether bex's own platform was affected or already patched, and a one-sentence call to action.
- **Affected services and fixed versions:** exact runtime lines / package versions (table when multiple branches exist) and the **UTC cutoff** after which a successful native build picks up the fix. Note whether bex has already rebuilt affected native services.
- **How to secure your service:** split clearly by runtime type, using bex's actual dashboard and doc labels:
  - **Native runtime:** how to check whether the service has deployed successfully since the UTC cutoff on its **Deploys** page in the [bex Dashboard](https://dashboard.bex.co), how to update the runtime version when pinned, and how to trigger **Manual Deploy → Deploy latest commit**.
  - **Docker (Dockerfile):** update the base image or package to the fixed version, commit and push, or select **Manual Deploy → Deploy latest commit**.
  - **Docker (prebuilt image):** push or point to a patched image tag/digest and select **Manual Deploy → Deploy latest image**.
  - **Static sites (when affected):** update the build runtime version and redeploy.
- **How to confirm (when practical):** a concrete command customers can run in the service's Shell or over SSH (for example `ruby -v` or `dpkg -s ghostscript`).
- **History of updates to this advisory:** a dated markdown table (`Date` | `Change`, ISO `YYYY-MM-DD`).

Obtain maintainer approval of the draft, push to `bex-co/eden-cms-v2` (adding it to the sidebar or security index if configured), and verify `https://bex.co/docs/advisory-<slug>` returns HTTP 200 before sending any customer email that links to it.

## 4. Email affected workspaces' owners (ADR052)

When one or more customer workspaces have an affected service (or had a service rebuilt on their behalf by `platform-rebuild`), email those workspaces' owners through the [ADR052](../ADR052-notifications.md) notification path after the advisory page is live:

- **Recipients:** human workspace admins (`tenant_members` with `role='admin' AND kind='user'`, the same set `PGStore.ListBillingOwnerSubjects` resolves). Never email API keys or machine bindings.
- **Mandatory stream:** like billing lifecycle notices and workspace invites in [ADR052](../ADR052-notifications.md), security advisories are mandatory operational messages and are **not** suppressed by a workspace's or member's deploy-notification preferences (`emailEnabled` or per-member deploy toggles).
- **Zero affected customers:** if the read-only production sweep proves no customer workspace ran an affected service (for example, `w4/750` for Ghostscript `deb12u8`, where only first-party `tianpan-v4-web` ran the old base), send **no** customer email unless a maintainer explicitly decides to notify a broader group (such as all Docker-service owners).
- **Email contents:** plain-text + branded HTML (`lego/backend/internal/email`), containing:
  - Subject: `[bex Security Advisory] <short title> (<CVE/GHSA>)`
  - Summary of the vulnerability and fixed version / UTC cutoff
  - Only **that workspace's** affected service names (never another workspace's)
  - What bex already did (patched the native runtime / rebuilt the service, if applicable) and the exact action the owner needs to take
  - Direct CTA link to `https://bex.co/docs/advisory-<slug>` and the report contact from [`SECURITY.md`](../../SECURITY.md)
- **Current delivery tooling status:** `lego/backend` already has the building blocks (`PGStore.ListBillingOwnerSubjects`, `IdentityEmailLookup.LookupEmails`, `internal/email.Message`, `internal/mailer.SMTP`), but does **not** yet have a dedicated `/api send-advisory` operator pod command with durable per-`(advisory_id, workspace_id, subject)` deduplication and ops-workspace audit logging. No open item tracks one: `w4/749` closed with the decision to build a dry-run-by-default `/api send-advisory` when a notice first needs it. Until then a notice, a breach notice (§6) included, goes out as a one-off send, and maintainer approval is required before it.

## 5. Close out the record

After publishing (and emailing, when applicable):

1. Update the relevant runtime or package row in [ADR060](../ADR060-build-worker-reliability-and-performance.md) with the fixed version, advisory ID, and production cutoff.
2. Update the matching row in [docs/render-artifacts/docs-pages.md](../render-artifacts/docs-pages.md#advisories).
3. Record the outcome (using only first-party names or `public_log.py` hashes) in the tracking board item.

## 6. Tell customers about a breach of bex's own systems

The [shared responsibility model](https://bex.co/docs/shared-responsibility-model) promises customers transparency about any security breach. The practice behind it (user decision 2026-12-23, `w4/748`):

> When bex confirms that someone gained unauthorized access to customer data or to the systems that hold it, bex emails the admins of every affected workspace without undue delay, says what happened, which data was involved and what to do, and publishes the notice on bex.co/docs.

- **It starts when the access is confirmed**, whether or not customers have anything to do. The tests in §1 decide vulnerability advisories, not this.
- **The email does not wait for the page.** §3's order (page first, then email) is for advisories.
- **The approval gate above still applies** to the wording, the recipients and the push. Ask for it as soon as the access is confirmed.
- **Recipients and delivery** are §4's: the human admins of each affected workspace, whatever their notification preferences, each told only about their own workspace. §4 also says which sending tool is still missing.
- **Keep the investigation out of this public repository**: no affected workspace, person or attack detail in `.pm/`, `docs/` or a commit message.
