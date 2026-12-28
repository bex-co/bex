import { afterEach, describe, it, expect, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import i18n, { ensureLanguage } from "@/i18n/init";
import type { KeyValueView } from "@/features/keyvalue/types";

// The card reaches Apollo only through the instance-type catalog; the name row
// owns its own rename hook and its own test, so it is stubbed at the module
// boundary (the pattern the route test uses).
vi.mock("@/features/keyvalue/hooks/use-key-value-instance-types", () => ({
  useKeyValueInstanceTypes: () => ({
    instanceTypes: [
      {
        id: "starter",
        name: "Starter",
        cpu: "0.5",
        memory: "512 MB",
        storageGB: 1,
        connectionLimit: 250,
      },
      {
        id: "pro_plus",
        name: "Pro Plus",
        cpu: "2",
        memory: "10Gi",
        storageGB: 10,
        connectionLimit: 10000,
      },
      // A catalog that sent no limit for its plan (an older bex-api).
      {
        id: "standard",
        name: "Standard",
        cpu: "1",
        memory: "1Gi",
        storageGB: 1,
      },
    ],
    loading: false,
    error: undefined,
  }),
}));
vi.mock("@/features/keyvalue/components/key-value-name-row", () => ({
  KeyValueNameRow: ({ keyValue }: { keyValue: { name: string } }) => (
    <div>{keyValue.name}</div>
  ),
}));

import { KeyValueMetadataCard } from "@/features/keyvalue/components/key-value-metadata-card";

function kv(overrides: Partial<KeyValueView> = {}): KeyValueView {
  return {
    id: "red-sessions",
    name: "sessions-cache",
    status: "available",
    plan: "starter",
    version: "8",
    createdAt: null,
    externalHost: null,
    public: false,
    suspended: false,
    dataCenter: null,
    ...overrides,
  };
}

function renderCard(keyValue: KeyValueView) {
  render(<KeyValueMetadataCard keyValue={keyValue} onRenamed={vi.fn()} />);
}

describe("KeyValueMetadataCard", () => {
  // w5/m129: an unavailable store says why, translated by the reason's code;
  // bex-api's sentence is the fallback for a code this dashboard does not know.
  describe("unavailable reason", () => {
    afterEach(async () => {
      await i18n.changeLanguage("en");
    });

    // The list query refreshes a cached store's status without its reason, so
    // a store that recovered can still hold the old one.
    it("shows no reason beside a healthy store's status, even a stale one", () => {
      renderCard(
        kv({
          status: "available",
          statusReason: "The daily backup schedule could not be updated.",
          statusReasonCode: "BackupCronJobFailed",
        }),
      );
      expect(screen.getByText("Available")).toBeInTheDocument();
      expect(screen.queryByText(/backup schedule/)).not.toBeInTheDocument();
    });

    it("translates a known code", async () => {
      await i18n.changeLanguage("zh");
      renderCard(
        kv({
          status: "unavailable",
          statusReason: "The daily backup schedule could not be updated.",
          statusReasonCode: "BackupCronJobFailed",
        }),
      );
      expect(screen.getByText("无法更新每日备份计划。")).toBeInTheDocument();
      expect(screen.queryByText(/daily backup/)).not.toBeInTheDocument();
    });

    it("falls back to bex-api's sentence for an unknown code", async () => {
      await i18n.changeLanguage("zh");
      renderCard(
        kv({
          status: "unavailable",
          statusReason: "The Key Value failed to reconcile (SomethingNew).",
          statusReasonCode: "SomethingNew",
        }),
      );
      expect(
        screen.getByText("The Key Value failed to reconcile (SomethingNew)."),
      ).toBeInTheDocument();
    });
  });

  it("reads the suspended status, not a stale ready label (w1/m159)", () => {
    // deriveStatus prefers the suspended flag; with w5/061 the wire status is
    // also "suspended", so either input must keep this row aligned with the badge.
    renderCard(kv({ suspended: true }));

    expect(screen.getByText("Suspended")).toBeInTheDocument();
    expect(screen.queryByText("available")).not.toBeInTheDocument();
  });

  it("reads the plan's display name, not its id (w1/m159)", () => {
    renderCard(kv());

    expect(screen.getByText("Starter")).toBeInTheDocument();
    expect(screen.queryByText("starter")).not.toBeInTheDocument();
  });

  it("keeps a running store's status readable", () => {
    renderCard(kv());

    expect(screen.getByText("Available")).toBeInTheDocument();
  });

  // w4/m357: a public store has no external endpoint until its certificate
  // issues, so "Public access: Yes" alone read as reachable.
  it("qualifies Public access until the external endpoint is open", () => {
    const cases: [string | null | undefined, string][] = [
      ["pending", "Yes (external endpoint opening: certificate pending)"],
      ["failed", "Yes (not reachable yet: certificate issuance failed)"],
      ["publiclyTrusted", "Yes"],
      [undefined, "Yes"],
    ];
    for (const [externalCertificate, label] of cases) {
      const { unmount } = render(
        <KeyValueMetadataCard
          keyValue={kv({ public: true, externalCertificate })}
          onRenamed={vi.fn()}
        />,
      );
      expect(screen.getByText(label)).toBeInTheDocument();
      unmount();
    }
  });

  // w3-routine/274: a suspended store has no TLS listener, so bex-api answers
  // "pending" for a certificate issued long ago. Status says Suspended.
  it.each(["pending", "failed"])(
    "reads a plain Yes for a suspended store whose certificate is %s",
    (externalCertificate) => {
      render(
        <KeyValueMetadataCard
          keyValue={kv({ public: true, suspended: true, externalCertificate })}
          onRenamed={vi.fn()}
        />,
      );
      expect(screen.getByText("Public access").parentElement).toHaveTextContent(
        /^Public accessYes$/,
      );
      expect(screen.getByText("Suspended")).toBeInTheDocument();
      expect(screen.queryByText(/certificate/i)).not.toBeInTheDocument();
    },
  );

  // w3-routine/284: so has a restarting one, after a resume or a plan change.
  it.each(["pending", "failed"])(
    "reads a plain Yes for a restarting store whose certificate is %s",
    (externalCertificate) => {
      renderCard(
        kv({ public: true, status: "config_restart", externalCertificate }),
      );
      expect(screen.getByText("Public access").parentElement).toHaveTextContent(
        /^Public accessYes$/,
      );
      expect(screen.getByText("Restarting")).toBeInTheDocument();
      expect(screen.queryByText(/certificate/i)).not.toBeInTheDocument();
    },
  );

  // There the certificate really is being issued: a store created public, and
  // the first IP rule on a running one.
  it.each(["creating", "available"])(
    "keeps the pending certificate's words while the store is %s",
    (status) => {
      renderCard(kv({ public: true, status, externalCertificate: "pending" }));
      expect(
        screen.getByText(
          "Yes (external endpoint opening: certificate pending)",
        ),
      ).toBeInTheDocument();
    },
  );

  // w10/m1021: where Render's card has Region, the card names the data center
  // the API answers (ADR128), in the dashboard language for an id it knows
  // and as the API names it otherwise; no row when the API answers none.
  describe("data center", () => {
    afterEach(async () => {
      await i18n.changeLanguage("en");
    });

    /** The value beside the card's "Data center" label (`label` in `ja`). */
    function dataCenterValue(label = "Data center") {
      return screen.getByText(label, { selector: "dt" }).nextElementSibling;
    }

    it("names fsn1 in English", () => {
      renderCard(
        kv({ dataCenter: { id: "fsn1", name: "Falkenstein, Germany" } }),
      );
      expect(dataCenterValue()).toHaveTextContent("Falkenstein, Germany");
      expect(screen.queryByText("Region")).not.toBeInTheDocument();
    });

    it("names fsn1 in Japanese, not as the API's English name", async () => {
      await ensureLanguage("ja");
      await i18n.changeLanguage("ja");
      renderCard(
        kv({ dataCenter: { id: "fsn1", name: "Falkenstein, Germany" } }),
      );
      expect(dataCenterValue("データセンター")).toHaveTextContent(
        "ファルケンシュタイン（ドイツ）",
      );
      expect(
        screen.queryByText("Falkenstein, Germany"),
      ).not.toBeInTheDocument();
    });

    it("shows the API's name for a data center it does not know", () => {
      renderCard(kv({ dataCenter: { id: "xyz9", name: "Elsewhere, Mars" } }));
      expect(dataCenterValue()).toHaveTextContent("Elsewhere, Mars");
      expect(
        screen.queryByText("Falkenstein, Germany"),
      ).not.toBeInTheDocument();
    });

    it("omits the row when the API answers none", () => {
      renderCard(kv({ dataCenter: null }));
      expect(screen.queryByText("Data center")).not.toBeInTheDocument();
    });
  });
});

// w6/m459: the Details card states the plan's connection limit beside it, as
// Render's Key Value Instance card does, read from the plan catalog.
describe("KeyValueMetadataCard connection limit", () => {
  afterEach(async () => {
    await i18n.changeLanguage("en");
  });

  const row = (label: string) =>
    screen.getByText(label, { selector: "dt" }).nextElementSibling;

  it("reads the plan's limit from the catalog, after the plan row", () => {
    renderCard(kv({ plan: "pro_plus" }));
    expect(row("Compute plan")).toHaveTextContent("Pro Plus");
    expect(row("Connection limit")).toHaveTextContent(/^10,000$/);
    const labels = Array.from(document.querySelectorAll("dt")).map(
      (dt) => dt.textContent,
    );
    expect(labels.indexOf("Connection limit")).toBe(
      labels.indexOf("Compute plan") + 1,
    );
  });

  // A plan the catalog sent without a limit, and one not in it at all.
  it.each(["standard", "unknown-plan"])(
    "shows a dash, never a guess, for %s",
    (plan) => {
      renderCard(kv({ plan }));
      expect(row("Connection limit")).toHaveTextContent(/^—$/);
    },
  );

  it("formats the limit in the dashboard's language", async () => {
    await ensureLanguage("de");
    await i18n.changeLanguage("de");
    renderCard(kv({ plan: "pro_plus" }));
    expect(row("Verbindungslimit")).toHaveTextContent(/^10\.000$/);
  });
});
