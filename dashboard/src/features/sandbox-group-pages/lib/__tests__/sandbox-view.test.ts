import { describe, expect, it } from "vitest";
import { print } from "graphql";
import {
  SandboxDetailsDocument,
  SandboxGroupSandboxesPageDocument,
  SandboxesForGroupDocument,
} from "@/graphql/definitions";
import {
  erroredShare,
  formatSandboxCost,
  imageFailureKey,
  imageSourceStatus,
  newestCreatedFirst,
  rangeStart,
  sandboxDurationMs,
  shortDigest,
  snapshotFailureKey,
  snapshotNeverExpires,
  startedByLabel,
  statusFromSearch,
  suspendCause,
} from "@/features/sandbox-group-pages/lib/sandbox-view";
import {
  isSandboxGroupNavItemActive,
  sandboxGroupPageLabelKey,
} from "@/features/sandbox-group-pages/lib/nav";

const label = (key: string) =>
  ({ "sandboxGroupPages.statusRunning": "In Betrieb" })[key] ?? key;

describe("a sandbox group's page reads (w1/m658)", () => {
  it("turns a status word, bex's or its label, into a status filter", () => {
    expect(statusFromSearch(" Running ", label)).toBe("running");
    expect(statusFromSearch("in betrieb", label)).toBe("running");
    expect(statusFromSearch("alpha", label)).toBeNull();
    expect(statusFromSearch("", label)).toBeNull();
  });

  it("starts a range at the minute, and All time nowhere", () => {
    const now = Date.parse("2026-11-26T12:34:56.789Z");
    expect(rangeStart("1h", now)).toBe("2026-11-26T11:34:00.000Z");
    expect(rangeStart("7d", now)).toBe("2026-11-19T12:34:00.000Z");
    expect(rangeStart("all", now)).toBeUndefined();
  });

  it("words the Errored share as Render does", () => {
    expect(erroredShare(0, 0, "en")).toBeNull();
    expect(erroredShare(4, 1, "en")).toBe("25%");
    expect(erroredShare(5000, 1, "en")).toBe("<0.1%");
    expect(erroredShare(3, 0, "en")).toBe("0%");
  });

  it("measures a run from its start to its end, or to now", () => {
    const now = Date.parse("2026-11-26T10:10:00Z");
    expect(
      sandboxDurationMs(
        {
          createdAt: "2026-11-26T10:00:00Z",
          startedAt: "2026-11-26T10:00:05Z",
          endedAt: "2026-11-26T10:05:05Z",
        },
        now,
      ),
    ).toBe(300_000);
    expect(
      sandboxDurationMs(
        { createdAt: "2026-11-26T10:00:00Z", startedAt: null, endedAt: null },
        now,
      ),
    ).toBe(600_000);
    expect(
      sandboxDurationMs(
        { createdAt: null, startedAt: null, endedAt: null },
        now,
      ),
    ).toBeNull();
  });

  it("maps snapshot failure codes onto Render's texts, and ttl 0 onto Never", () => {
    expect(snapshotFailureKey("DEADLINE_EXCEEDED")).toBe(
      "sandboxGroupPages.snapshotFailureTimeout",
    );
    expect(snapshotFailureKey("INTERNAL_ERROR")).toBe(
      "sandboxGroupPages.snapshotFailureInternal",
    );
    expect(snapshotFailureKey(null)).toBe(
      "sandboxGroupPages.snapshotFailureInternal",
    );
    expect(
      snapshotNeverExpires({
        ttlSeconds: 0,
        expiresAt: "9999-12-31T23:59:59Z",
      }),
    ).toBe(true);
    expect(
      snapshotNeverExpires({
        ttlSeconds: 86400,
        expiresAt: "2026-12-01T00:00:00Z",
      }),
    ).toBe(false);
  });

  it("reads an image name's status from its newest and newest available builds", () => {
    expect(
      imageSourceStatus({
        latestBuild: { status: "running" },
        latestSucceededBuild: {},
      }),
    ).toBe("sandboxGroupPages.imageImporting");
    expect(
      imageSourceStatus({
        latestBuild: { status: "failed" },
        latestSucceededBuild: {},
      }),
    ).toBe("sandboxGroupPages.imageAvailable");
    expect(
      imageSourceStatus({
        latestBuild: { status: "failed" },
        latestSucceededBuild: null,
      }),
    ).toBe("sandboxGroupPages.imageUnavailable");
  });

  it("words an import failure as Render does, and keeps a reason it has no words for", () => {
    expect(
      imageFailureKey(
        "fetch source image: UNAUTHORIZED: authentication required",
      )?.key,
    ).toBe("sandboxGroupPages.imageFailureCredentials");
    expect(
      imageFailureKey("fetch source image: MANIFEST_UNKNOWN: manifest unknown")
        ?.key,
    ).toBe("sandboxGroupPages.imageFailureNotFound");
    expect(
      imageFailureKey(
        "source image is linux/arm64; only linux/amd64 is supported",
      ),
    ).toEqual({
      key: "sandboxGroupPages.imageFailurePlatform",
      params: { platform: "linux/arm64" },
    });
    expect(imageFailureKey("DeadlineExceeded: job ran too long")?.key).toBe(
      "sandboxGroupPages.imageFailureTimeout",
    );
    // bex-api's own reasons for Render's unsupported_platform,
    // missing_boot_tools and invalid_image (w22/m785).
    expect(
      imageFailureKey(
        "source image is linux/arm64,linux/arm/v7; only linux/amd64 is supported",
      ),
    ).toEqual({
      key: "sandboxGroupPages.imageFailurePlatform",
      params: { platform: "linux/arm64,linux/arm/v7" },
    });
    expect(
      imageFailureKey(
        "image lacks /bin/sh and pivot_root, which sandbox boot requires; sandbox images must include /bin/sh, and cat, mkdir, mount, pivot_root and umount on their PATH (this image's: /usr/bin:/bin)",
      ),
    ).toEqual({
      key: "sandboxGroupPages.imageFailureMissing",
      params: { what: "/bin/sh and pivot_root" },
    });
    expect(
      imageFailureKey(
        "read image tar: reading tar: archive/tar: invalid tar header",
      )?.key,
    ).toBe("sandboxGroupPages.imageFailureLayers");
    expect(imageFailureKey("something new")).toBeNull();
    expect(shortDigest(`sha256:${"ab".repeat(32)}`)).toBe("abababa");
  });

  it("opens Sandboxes on the group's bare URL and names each page", () => {
    const id = "sbg-dc44tha9086ovmjtv6c0";
    expect(sandboxGroupPageLabelKey(`/sandbox-groups/${id}`, id)).toBe(
      "sandboxGroupPages.navSandboxes",
    );
    expect(sandboxGroupPageLabelKey(`/sandbox-groups/${id}/images`, id)).toBe(
      "sandboxGroupPages.navImages",
    );
    expect(sandboxGroupPageLabelKey("/sandbox-groups", id)).toBeNull();
    expect(
      isSandboxGroupNavItemActive(
        `/sandbox-groups/${id}/snapshots`,
        id,
        "/sandbox-groups/$sandboxGroupId/snapshots",
      ),
    ).toBe(true);
    expect(
      isSandboxGroupNavItemActive(
        `/sandbox-groups/${id}/snapshots`,
        id,
        "/sandbox-groups/$sandboxGroupId",
      ),
    ).toBe(false);
  });
});

// w1/m759: a sandbox's Cost reads as Render's drawer reads one, two fraction
// digits in the reader's number format, from bex-api's micro-dollar decimal.
describe("a sandbox's Cost (w1/m759)", () => {
  const usd = (amountUsd: string, locale = "en") =>
    formatSandboxCost({ amountUsd, currency: "USD" }, locale);

  it("rounds the micro-dollar amount half up to the cent from its digits", () => {
    expect(usd("0.00")).toBe("$0.00");
    expect(usd("0.004999")).toBe("$0.00");
    expect(usd("0.005")).toBe("$0.01");
    expect(usd("0.2001")).toBe("$0.20");
    // 1.005 × 100 is 100.49999… in a float, which would read $1.00.
    expect(usd("1.005")).toBe("$1.01");
    expect(usd("12.00")).toBe("$12.00");
    expect(usd("1234.567891")).toBe("$1,234.57");
  });

  it("writes it in the reader's number format", () => {
    expect(usd("1234.5", "de").replace(/\s/g, " ")).toBe("1.234,50 $");
    expect(usd("0.2001", "ja")).toBe("$0.20");
  });

  // The list's 5 s poll never asks bex-api to price a sandbox: only the
  // drawer's own read selects the cost.
  it("is asked for by the drawer's read alone", () => {
    expect(print(SandboxDetailsDocument)).toMatch(
      /cost \{\s+amountUsd\s+currency\s+\}/,
    );
    for (const doc of [
      SandboxGroupSandboxesPageDocument,
      SandboxesForGroupDocument,
    ]) {
      expect(print(doc)).not.toMatch(/\bcost\b/);
    }
  });
});

describe("image versions newest first (w6/308)", () => {
  it("orders by the instant, not the text, with a missing time last", () => {
    // As text "…50.1Z" sorts above "…50.1234Z" and "…50Z" above both.
    const rows = [
      { id: "whole", createdAt: "2026-12-21T05:57:50Z" },
      { id: "none", createdAt: null },
      { id: "tenth", createdAt: "2026-12-21T05:57:50.1Z" },
      { id: "later", createdAt: "2026-12-21T05:57:50.1234Z" },
      { id: "latest", createdAt: "2026-12-21T05:57:51Z" },
    ];
    expect(newestCreatedFirst(rows).map((row) => row.id)).toEqual([
      "latest",
      "later",
      "tenth",
      "whole",
      "none",
    ]);
    expect(rows[0].id).toBe("whole");
  });
});

// Render's suspend line (bundle of 2026-12-24, w8-routine/m992): why a
// suspended sandbox is suspended, from its newest lifecycle event.
describe("a suspended sandbox's cause (w8-routine/m992)", () => {
  const lifecycle = (fields: Record<string, unknown>) => ({
    __typename: "SandboxLifecycleEvent",
    lifecycleType: "SUSPENDED",
    trigger: null,
    source: null,
    user: null,
    ...fields,
  });
  const ada = { email: "ada@example.com" };

  it.each([
    [
      "the idle timeout, with the sandbox's own",
      { trigger: "IDLE_TIMEOUT" },
      300,
      { key: "sandboxGroupPages.suspendCauseIdleTimeout", timeout: "5m" },
    ],
    [
      "the idle timeout, with none to show",
      { trigger: "IDLE_TIMEOUT" },
      0,
      { key: "sandboxGroupPages.suspendCauseIdleTimeoutBare" },
    ],
    [
      "its group's suspension",
      { trigger: "GROUP_SUSPENDED", source: "CLI", user: ada },
      300,
      { key: "sandboxGroupPages.triggerGroupSuspended" },
    ],
    [
      "its workspace's suspension",
      { trigger: "WORKSPACE_SUSPENDED" },
      300,
      { key: "sandboxGroupPages.triggerWorkspaceSuspended" },
    ],
    [
      "the platform",
      { trigger: "SYSTEM" },
      300,
      { key: "sandboxGroupPages.suspendCauseSystem" },
    ],
    [
      "a person through a surface",
      { trigger: "MANUAL", source: "CLI", user: ada },
      300,
      {
        key: "sandboxGroupPages.suspendCauseWhoVia",
        who: "ada@example.com",
        sourceKey: "sandboxGroupPages.sourceCli",
      },
    ],
    [
      "a person through no known surface",
      { trigger: "MANUAL", user: ada },
      300,
      {
        key: "sandboxGroupPages.suspendCauseRequestedBy",
        who: "ada@example.com",
      },
    ],
    [
      "a surface, the person withheld",
      { lifecycleType: "SUSPENDING", trigger: "MANUAL", source: "API" },
      300,
      {
        key: "sandboxGroupPages.suspendCauseRequestedVia",
        sourceKey: "sandboxGroupPages.sourceApi",
      },
    ],
  ])("names %s", (_, fields, idle, want) => {
    expect(suspendCause([lifecycle(fields)], idle)).toEqual(want);
  });

  it("names nothing for a request with neither a person nor a source, or a newest lifecycle event that is not a suspend", () => {
    expect(suspendCause([lifecycle({ trigger: "MANUAL" })], 300)).toBeNull();
    expect(
      suspendCause(
        [
          { __typename: "SandboxExecutionEvent" },
          lifecycle({ lifecycleType: "RESUMING", trigger: "CONNECTION" }),
          lifecycle({ trigger: "IDLE_TIMEOUT" }),
        ],
        300,
      ),
    ).toBeNull();
    // A resume a person asked for through the CLI, which left the sandbox
    // suspended, did not suspend it: its person and source are no cause.
    expect(
      suspendCause(
        [
          lifecycle({
            lifecycleType: "RESUMING",
            trigger: "CONNECTION",
            source: "CLI",
            user: ada,
          }),
          lifecycle({ trigger: "IDLE_TIMEOUT" }),
        ],
        300,
      ),
    ).toBeNull();
    expect(suspendCause([], 300)).toBeNull();
  });

  it("reads the newest lifecycle event, past the commands run after it", () => {
    expect(
      suspendCause(
        [
          { __typename: "SandboxExecutionEvent" },
          lifecycle({ trigger: "IDLE_TIMEOUT" }),
          lifecycle({ trigger: "MANUAL", source: "CLI", user: ada }),
        ],
        3600,
      ),
    ).toEqual({
      key: "sandboxGroupPages.suspendCauseIdleTimeout",
      timeout: "1h",
    });
  });

  it("labels the Details' Trigger with the surface that started the sandbox", () => {
    expect(startedByLabel("CLI")).toBe("sandboxGroupPages.sourceCli");
    expect(startedByLabel("SDK")).toBe("sandboxGroupPages.sourceSdk");
    expect(startedByLabel("SYSTEM")).toBe("sandboxGroupPages.triggerSystem");
    expect(startedByLabel(null)).toBeUndefined();
  });
});
