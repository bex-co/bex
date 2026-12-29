import type { ReactElement } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { render, within } from "@testing-library/react";
import { KeyValueInfoSkeleton } from "../route-skeletons";
import { DatabaseInfoSkeleton } from "@/features/databases/components/database-info-skeleton";
import { DatabaseMetadataCard } from "@/features/databases/components/database-metadata-card";
import { ConnectionInfoPanel as DatabaseConnectionInfoPanel } from "@/features/databases/components/connection-info-panel";
import { KeyValueMetadataCard } from "@/features/keyvalue/components/key-value-metadata-card";
import { ConnectionInfoPanel as KeyValueConnectionInfoPanel } from "@/features/keyvalue/components/connection-info-panel";
import { KeyValueMaxmemoryPolicySection } from "@/features/keyvalue/components/key-value-maxmemory-policy-section";
import { KeyValuePersistenceModeSection } from "@/features/keyvalue/components/key-value-persistence-mode-section";
import { KeyValueNetworkingPanel } from "@/features/keyvalue/components/key-value-networking-panel";
import type { DatabaseDetailView } from "@/features/databases/types";
import type { KeyValueView } from "@/features/keyvalue/types";
import { shape } from "@/test/card-shape";

// The ready cards render for real (EditableFieldRow, MetadataList, the masked
// Connections panel, the read-replica field); only their data and mutation
// hooks are stubbed.
vi.mock("@apollo/client/react", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@apollo/client/react")>()),
  useMutation: () => [vi.fn(), { loading: false }],
}));
vi.mock("@/features/databases/hooks/use-database-instance-types", () => ({
  useDatabaseInstanceTypes: () => ({ instanceTypes: [], loading: false }),
}));
vi.mock("@/features/keyvalue/hooks/use-key-value-instance-types", () => ({
  useKeyValueInstanceTypes: () => ({ instanceTypes: [], loading: false }),
}));
vi.mock("@/features/databases/hooks/use-rename-database", () => ({
  useRenameDatabase: () => ({ rename: vi.fn(), busy: false }),
}));
vi.mock("@/features/keyvalue/hooks/use-rename-key-value", () => ({
  useRenameKeyValue: () => ({ rename: vi.fn(), busy: false }),
}));
// The version value links the guided upgrade page; the preview shows its text.
vi.mock("@/features/databases/components/database-upgrade-notices", () => ({
  DatabaseVersionValue: () => <span>PostgreSQL 18</span>,
}));
const policyState = { policy: "allkeys-lru", loading: false };
vi.mock("@/features/keyvalue/hooks/use-set-key-value-maxmemory-policy", () => ({
  useSetKeyValueMaxmemoryPolicy: () => ({
    ...policyState,
    saving: false,
    save: vi.fn(),
  }),
}));
const modeState = { mode: "journal-snapshot", loading: false };
vi.mock("@/features/keyvalue/hooks/use-set-key-value-persistence-mode", () => ({
  useSetKeyValuePersistenceMode: () => ({
    ...modeState,
    saving: false,
    save: vi.fn(),
  }),
}));
// The exercised private store with no rules.
const networkingState: { allowList: [] | null; allowListPending: boolean } = {
  allowList: [],
  allowListPending: false,
};
vi.mock("@/features/keyvalue/hooks/use-key-value-networking", () => ({
  useKeyValueNetworking: () => ({
    isPublic: false,
    ...networkingState,
    // A store that has never had external access (w4/m233).
    externalAccessRestarts: true,
    savingAllowList: false,
    saveAllowList: vi.fn(),
  }),
}));
const masked = { info: null, loading: false, error: undefined };
vi.mock("@/features/databases/hooks/use-connection-info", () => ({
  useConnectionInfo: () => ({ ...masked, reveal: vi.fn(), hide: vi.fn() }),
}));
vi.mock("@/features/keyvalue/hooks/use-enable-key-value-internal-auth", () => ({
  useEnableKeyValueInternalAuth: () => ({ enable: vi.fn(), loading: false }),
}));
vi.mock("@/features/keyvalue/hooks/use-connection-info", () => ({
  useConnectionInfo: () => ({ ...masked, reveal: vi.fn(), hide: vi.fn() }),
}));

const database: DatabaseDetailView = {
  id: "dpg-layout",
  name: "qa-layout",
  status: "available",
  plan: "free",
  version: "18",
  diskSizeGB: 1,
  createdAt: null,
  public: false,
  suspended: "not_suspended",
  databaseName: "qa_layout",
  databaseUser: "qa_layout_user",
  highAvailabilityEnabled: false,
  diskAutoscalingEnabled: false,
  poolerEnabled: false,
  readReplicas: [],
  externalHost: null,
  dataCenter: { id: "fsn1", name: "Falkenstein, Germany" },
  backupsEnabled: false,
};

const keyValue: KeyValueView = {
  id: "red-layout",
  name: "qa-layout",
  status: "available",
  plan: "free",
  version: "8",
  createdAt: null,
  externalHost: null,
  public: false,
  suspended: false,
  dataCenter: { id: "fsn1", name: "Falkenstein, Germany" },
};

/**
 * A Postgres Details card's read-replica field (w3/116): the "Read replicas"
 * header row's parent, or null on a card without one.
 */
function replicaField(card: Element): Element | null {
  const label = [...card.querySelectorAll("p")].find(
    (p) => p.textContent === "Read replicas",
  );
  return label?.parentElement?.parentElement ?? null;
}

/**
 * A Postgres General card's Datadog API Key field (w6/m1098): the row its
 * label heads, or null on a card without one.
 */
function datadogField(card: Element): Element | null {
  const label = [...card.querySelectorAll("span")].find(
    (span) => span.textContent === "Datadog API Key",
  );
  return label?.parentElement ?? null;
}

/**
 * The card without its data: the replica list, which the ready card lists
 * (or says there are none) where the preview holds one line, the Datadog API
 * Key switch with its Configured or Not configured (w6/m1098), and the
 * Connection Pool switch, whose positions the preview leaves to placeholders
 * (w6/m1096).
 */
function withoutReplicaList(card: Element): Element {
  const clone = card.cloneNode(true) as Element;
  replicaField(clone)?.lastElementChild?.remove();
  datadogField(clone)?.lastElementChild?.remove();
  clone
    .querySelector('[role="switch"], [data-preview="connection-pool-switch"]')
    ?.remove();
  return clone;
}

function card(ui: ReactElement, region?: string): Element {
  const { container } = render(ui);
  const root = region
    ? container.querySelector(`[data-skeleton-region="${region}"]`)
    : container;
  const found = root?.querySelector('[data-slot="card"]');
  expect(found).not.toBeNull();
  return found as Element;
}

describe("datastore Details and Connections previews (w4/298)", () => {
  for (const [name, Skeleton, readyDetails, readyConnections] of [
    [
      "Postgres",
      // A Postgres database's Details and Connections are its Info page's
      // (w3/m641).
      DatabaseInfoSkeleton,
      <DatabaseMetadataCard
        key="details"
        database={database}
        onRenamed={vi.fn()}
        onChanged={vi.fn()}
      />,
      <DatabaseConnectionInfoPanel
        key="connections"
        id={database.id}
        isPublic={database.public}
        poolerEnabled={database.poolerEnabled}
      />,
    ],
    [
      "Key Value",
      KeyValueInfoSkeleton,
      <KeyValueMetadataCard
        key="details"
        keyValue={keyValue}
        onRenamed={vi.fn()}
      />,
      <KeyValueConnectionInfoPanel
        key="connections"
        id={keyValue.id}
        name={keyValue.name}
        internalAuth={false}
        isPublic={false}
      />,
    ],
  ] as const) {
    it(`${name} Details preview ${name === "Postgres" ? "ends with" : "has no"} the read-replica field`, () => {
      const pending = replicaField(card(<Skeleton />, "metadata"));
      const ready = replicaField(card(readyDetails));
      if (name !== "Postgres") {
        expect(pending).toBeNull();
        expect(ready).toBeNull();
        return;
      }
      // The field is the card's last block, after the facts grid, with the
      // Add button disabled and one 20 px line where the ready card's empty
      // line ("No named read replicas.", text-sm) sits.
      expect(pending!.parentElement!.previousElementSibling!.tagName).toBe(
        "DL",
      );
      expect(ready!.parentElement!.previousElementSibling!.tagName).toBe("DL");
      expect(pending!.querySelector("button")!.disabled).toBe(true);
      expect(pending!.lastElementChild).toHaveClass("h-5");
      expect(ready!.lastElementChild).toHaveClass("text-sm");
      expect(ready!.lastElementChild!.textContent).toBe(
        "No named read replicas.",
      );
    });

    it(`${name} Details preview has the ready name lead and facts grid`, () => {
      const pending = card(<Skeleton />, "metadata");
      const ready = card(readyDetails);
      expect(shape(withoutReplicaList(pending))).toBe(
        shape(withoutReplicaList(ready)),
      );
      // Postgres's General has Render's Datadog API Key row in both frames
      // (w6/m1098); Key Value's has none.
      expect(datadogField(pending) == null).toBe(name !== "Postgres");
      expect(datadogField(ready) == null).toBe(name !== "Postgres");

      // Inert, with no entity value: the name input is empty and disabled.
      expect(pending.hasAttribute("inert")).toBe(true);
      const input = within(pending as HTMLElement).getByRole("textbox", {
        hidden: true,
      }) as HTMLInputElement;
      expect(input.value).toBe("");
      expect(input.disabled).toBe(true);
      expect(pending.textContent).not.toContain("qa-layout");

      // Each value slot keeps the ready 20px text-sm line.
      for (const dd of pending.querySelectorAll("dd")) {
        expect(dd).toHaveClass("h-5", "min-w-0", "text-sm", "font-medium");
      }
      // Every label keeps its one-line width in both frames, so a long value
      // wraps beside it instead of breaking the label inside a word
      // (w3-routine/235).
      for (const frame of [pending, ready]) {
        const labels = frame.querySelectorAll("dt");
        expect(labels.length).toBeGreaterThan(0);
        for (const dt of labels) expect(dt).toHaveClass("shrink-0");
      }
    });

    it(`${name} Connections preview is the masked ready card`, () => {
      const pending = card(<Skeleton />, "connection");
      const ready = card(readyConnections);
      expect(shape(pending)).toBe(shape(ready));
      expect(pending.hasAttribute("inert")).toBe(true);
      // Reveal (and, for Key Value, Enable Internal Authentication, w5/m268)
      // stay disabled in the preview.
      const buttons = within(pending as HTMLElement).getAllByRole("button", {
        hidden: true,
      }) as HTMLButtonElement[];
      expect(buttons.length).toBeGreaterThan(0);
      for (const button of buttons) {
        expect(button.disabled).toBe(true);
        // At 320 px some languages' labels are wider than the card (w6/488).
        expect(button).toHaveClass("whitespace-normal");
      }
    });
  }
});

function part(card: Element, slot: string): Element {
  const found = card.querySelector(`[data-slot="${slot}"]`);
  expect(found).not.toBeNull();
  return found as Element;
}

/** The ready select trigger's box: these classes set its bounds. */
const TRIGGER_BOX = [
  "flex",
  "min-h-8",
  "min-w-0",
  "flex-1",
  "items-center",
  "justify-between",
  "gap-2",
  "rounded-md",
  "border",
  "px-3",
  "py-2",
  "text-sm",
];

/**
 * A select-field preview against the ready EditableFieldRow: the same label
 * and hint block, control-row wrapping and pencil slot; a trigger box with the
 * ready sizing; `narrowLines` value lines below `sm` and one from `sm`.
 */
function expectSelectFieldPreview(
  preview: Element,
  ready: Element,
  narrowLines: number,
) {
  expect(preview.className).toBe(ready.className);
  const [previewLabel, previewControls] = [...preview.children];
  const [readyLabel, readyControls] = [...ready.children];
  expect(shape(previewLabel)).toBe(shape(readyLabel));
  expect(previewControls.className).toBe(readyControls.className);
  const [previewTrigger, previewPencil] = [...previewControls.children];
  const [readyTrigger, readyPencil] = [...readyControls.children];
  expect(readyTrigger).toHaveClass(...TRIGGER_BOX);
  expect(previewTrigger).toHaveClass(...TRIGGER_BOX);
  const lines = previewTrigger.querySelectorAll("span.h-5");
  expect(lines).toHaveLength(narrowLines);
  if (narrowLines === 2) expect(lines[1]).toHaveClass("sm:hidden");
  expect(shape(previewPencil)).toBe(shape(readyPencil));
  expect(previewControls.children).toHaveLength(2);
}

describe("Key Value policy previews (w4/299)", () => {
  afterEach(() => {
    policyState.policy = "allkeys-lru";
    policyState.loading = false;
    modeState.mode = "journal-snapshot";
    modeState.loading = false;
  });

  for (const [name, region, ready, unresolve, narrowLines] of [
    [
      "Maxmemory Policy",
      "maxmemory-policy",
      () => <KeyValueMaxmemoryPolicySection id={keyValue.id} />,
      () => Object.assign(policyState, { policy: "", loading: true }),
      2,
    ],
    [
      "Persistence Mode",
      "persistence-mode",
      () => <KeyValuePersistenceModeSection id={keyValue.id} />,
      () => Object.assign(modeState, { mode: "", loading: true }),
      1,
    ],
  ] as const) {
    it(`${name} route preview has the ready help and select field`, () => {
      const pending = card(<KeyValueInfoSkeleton />, region);
      const readyCard = card(ready());
      expect(pending.hasAttribute("inert")).toBe(true);
      expect(shape(part(pending, "card-header"))).toBe(
        shape(part(readyCard, "card-header")),
      );
      expect(part(pending, "card-content").className).toBe(
        part(readyCard, "card-content").className,
      );
      expectSelectFieldPreview(
        part(pending, "card-content").firstElementChild!,
        part(readyCard, "card-content").firstElementChild!,
        narrowLines,
      );
      // No value and no live control before the read resolves.
      expect(
        within(pending as HTMLElement).queryByRole("combobox", {
          hidden: true,
        }),
      ).toBeNull();
      const field = part(pending, "card-content");
      expect(field.textContent).not.toMatch(/allkeys|Journal \+ Snapshot/);
    });

    it(`${name} section keeps the field anatomy while its own query loads`, () => {
      const pending = card(<KeyValueInfoSkeleton />, region);
      unresolve();
      const loadingCard = card(ready());
      expect(shape(part(loadingCard, "card-content").firstElementChild!)).toBe(
        shape(part(pending, "card-content").firstElementChild!),
      );
      expect(
        within(loadingCard as HTMLElement).queryByRole("combobox"),
      ).toBeNull();
    });
  }
});

describe("Key Value Networking preview (w4/303)", () => {
  afterEach(() => {
    Object.assign(networkingState, { allowList: [], allowListPending: false });
  });

  it("keeps the preview while the panel's own allowlist read is pending", () => {
    const pending = card(<KeyValueInfoSkeleton />, "networking");
    Object.assign(networkingState, { allowList: null, allowListPending: true });
    const loadingCard = card(<KeyValueNetworkingPanel id={keyValue.id} />);
    expect(loadingCard.hasAttribute("inert")).toBe(true);
    expect(shape(loadingCard)).toBe(shape(pending));
    expect(loadingCard.textContent).not.toMatch(/No IP rules/);
  });

  it("previews the ready allowlist form, not one loading block", () => {
    const pending = card(<KeyValueInfoSkeleton />, "networking");
    const readyCard = card(<KeyValueNetworkingPanel id={keyValue.id} />);
    expect(pending.hasAttribute("inert")).toBe(true);
    expect(shape(part(pending, "card-header"))).toBe(
      shape(part(readyCard, "card-header")),
    );
    const content = part(pending, "card-content");
    const readyContent = part(readyCard, "card-content");
    expect(content.className).toBe(readyContent.className);

    // Status line, the higher levels of inbound IP rules (w4/m710), then the
    // editor section, as in the ready card.
    const [status, levels, section] = [...content.children];
    const [readyStatus, readyLevels, readySection] = [...readyContent.children];
    expect(content.children).toHaveLength(readyContent.children.length);
    expect(shape(levels)).toBe(shape(readyLevels));
    expect(readyStatus).toHaveClass("text-xs");
    expect(status).toHaveClass("text-xs");
    const statusLines = status.querySelectorAll('[data-slot="skeleton"]');
    expect(statusLines).toHaveLength(2);
    expect(statusLines[1].parentElement).toHaveClass("sm:hidden");

    // Static help, the inline rule-list slot and the add row.
    expect(section.className).toBe(readySection.className);
    const [hint, rules, addRow] = [...section.children];
    const [readyHint, readyRules, readyAddRow] = [...readySection.children];
    expect(section.children).toHaveLength(3);
    expect(shape(hint)).toBe(shape(readyHint));
    expect(rules.tagName).toBe(readyRules.tagName);
    expect(rules.className).toBe(readyRules.className);
    const ruleLines = rules.querySelectorAll('[data-slot="skeleton"]');
    expect(ruleLines).toHaveLength(2);
    expect(ruleLines[1]).toHaveClass("sm:hidden");
    expect(shape(addRow)).toBe(shape(readyAddRow));

    // Inert and value-free: empty disabled inputs, disabled actions, and no
    // resolved status or rule copy.
    for (const input of addRow.querySelectorAll("input")) {
      expect(input.value).toBe("");
      expect(input.disabled).toBe(true);
    }
    for (const button of addRow.querySelectorAll("button")) {
      expect(button.disabled).toBe(true);
    }
    expect(content.textContent).not.toContain(readyStatus.textContent!);
    expect(content.textContent).not.toContain(readyRules.textContent!);
  });
});
