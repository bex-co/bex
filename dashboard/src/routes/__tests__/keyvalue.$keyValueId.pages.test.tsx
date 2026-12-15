import { beforeEach, describe, expect, it, vi } from "vitest";
import type { ReactNode } from "react";
import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Route as IndexRoute } from "../keyvalue.$keyValueId.index";
import { Route as InfoRoute } from "../keyvalue.$keyValueId.info";
import { Route as LogsRoute } from "../keyvalue.$keyValueId.logs";
import { Route as MetricsRoute } from "../keyvalue.$keyValueId.metrics";
import { Route as PlanRoute } from "../keyvalue.$keyValueId.plan";
import {
  datastoreDetailHeaderGeometry as headerGeometry,
  renderDatastorePendingFrame,
  renderKeyValuePages,
} from "@/test/datastore-pages";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { mockCapabilities } from "@/test/mocks/capabilities";

// w3/m649: a Key Value instance's one Overview, its section rail and its
// Overview/Metrics/Logs tab bar became Render's pages, each at its own URL
// under one layout. Each page opens with its heading and holds exactly the
// cards its Render counterpart holds, in Render's order
// (docs/render-artifacts/key-value.md § Page map), and no other page's. The
// real layout and page routes run; the data hooks are stubbed and every card
// stands in as a named marker.

const { card, kv, catalog, streams } = vi.hoisted(() => ({
  card: (name: string) => () => <div data-card={name} />,
  // What the workspace's plan allows a log stream override (w6/m1099):
  // nothing on Hobby, the default.
  streams: { eligibility: { canDrop: false, canRedirect: false } },
  // Whether an IP rule admits external traffic (w3/m675), its plan (w3/133),
  // and whether the cached instance is absent (cold pending frame).
  kv: { public: false, plan: "starter", missing: false },
  catalog: { current: [] as { id: string; name: string }[] },
}));

// The Log Stream sections read the workspace's plan; a Hobby workspace (no
// section) is the default, as in the service Settings tests. The section
// stands in as a marker naming the resource it edits.
vi.mock("@/features/observability/hooks/use-log-streams", () => ({
  useLogStreams: () => ({
    defaultStream: { endpoint: "", preview: "send", hasToken: false },
    overrides: [],
    eligibility: streams.eligibility,
    loading: false,
    error: undefined,
  }),
}));
vi.mock("@/features/observability/components/log-stream-section", () => ({
  LogStreamSection: ({ resourceId }: { resourceId: string }) => (
    <div data-card={`log-stream:${resourceId}`} />
  ),
}));

vi.mock("@/common/components/dashboard-layout", () => ({
  DashboardLayout: ({ children }: { children: ReactNode }) => (
    <main>{children}</main>
  ),
}));
vi.mock("@/features/workspaces/hooks/use-adopt-resource-workspace", () => ({
  useAdoptResourceWorkspace: () => false,
}));
vi.mock("@/features/keyvalue/hooks/use-key-value", () => ({
  useKeyValue: (id: string) => ({
    keyValue: kv.missing
      ? null
      : {
          id,
          name: "sessions-cache",
          ownerId: "tea-1",
          status: "available",
          plan: kv.plan,
          version: "8",
          createdAt: null,
          externalHost: null,
          public: kv.public,
          suspended: false,
          region: null,
        },
    loading: kv.missing,
    error: undefined,
    refetch: vi.fn(),
  }),
}));
vi.mock("@/features/keyvalue/hooks/use-key-value-instance-types", () => ({
  useKeyValueInstanceTypes: () => ({ instanceTypes: catalog.current }),
}));
// The header's Connect reads with the Info card's own fetch (w3/m675).
// One client for the whole file, as the provider's is.
const apolloClient = vi.hoisted(() => ({}));
vi.mock("@apollo/client/react", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@apollo/client/react")>()),
  useApolloClient: () => apolloClient,
}));
vi.mock("@/features/keyvalue/hooks/use-connection-info", () => ({
  fetchConnectionInfo: async () => ({
    internalConnectionString: "redis://red-main:6379",
    externalConnectionString: "rediss://red-main:pw@red-main.kv.bex.co:6379",
    cliCommand: "valkey-cli --tls",
  }),
}));
vi.mock("@/features/keyvalue/components/key-value-metadata-card", () => ({
  KeyValueMetadataCard: card("details"),
}));
vi.mock(
  "@/features/keyvalue/components/key-value-maxmemory-policy-section",
  () => ({ KeyValueMaxmemoryPolicySection: card("maxmemory-policy") }),
);
vi.mock(
  "@/features/keyvalue/components/key-value-persistence-mode-section",
  () => ({ KeyValuePersistenceModeSection: card("persistence-mode") }),
);
vi.mock("@/features/keyvalue/components/key-value-plan-section", () => ({
  KeyValuePlanSection: card("plan"),
}));
vi.mock("@/features/keyvalue/components/connection-info-panel", () => ({
  ConnectionInfoPanel: card("connections"),
}));
vi.mock("@/features/keyvalue/components/key-value-networking-panel", () => ({
  KeyValueNetworkingPanel: card("networking"),
}));
vi.mock("@/features/keyvalue/components/key-value-danger-actions", () => ({
  KeyValueDangerActions: card("danger-zone"),
}));
vi.mock("@/features/logs/components/datastore-log-viewer", () => ({
  DatastoreLogViewer: card("logs"),
}));
vi.mock("@/features/metrics/components/datastore-metrics-panel", () => ({
  DatastoreMetricsPanel: card("metrics"),
}));

const ROUTES = {
  "/": IndexRoute,
  "/info": InfoRoute,
  "/logs": LogsRoute,
  "/metrics": MetricsRoute,
  "/plan": PlanRoute,
};

// Render's Info: General (Maxmemory Policy and Persistence Mode are its
// fields), Compute, Connections, Networking, the delete card.
const INFO = [
  "details",
  "maxmemory-policy",
  "persistence-mode",
  "plan",
  "connections",
  "networking",
  "danger-zone",
];

const cards = () =>
  [...document.querySelectorAll<HTMLElement>("[data-card]")].map(
    (element) => element.dataset.card,
  );

beforeEach(() => {
  document.body.innerHTML = "";
  kv.public = false;
  kv.plan = "starter";
  kv.missing = false;
  catalog.current = [];
  streams.eligibility = { canDrop: false, canRedirect: false };
});

describe("a Key Value instance's pages (w3/m649)", () => {
  it.each([
    ["/keyvalue/red-main", "Info", 2, INFO],
    ["/keyvalue/red-main/info", "Info", 2, INFO],
    ["/keyvalue/red-main/logs", "Logs", 1, ["logs"]],
    ["/keyvalue/red-main/metrics", "Metrics", 1, ["metrics"]],
  ])(
    "%s opens %s with only its cards",
    async (href, heading, level, expected) => {
      await renderKeyValuePages(ROUTES, href);

      expect(
        await screen.findByRole("heading", { level, name: heading }),
      ).toBeVisible();
      if (level === 2) {
        expect(
          screen.getByRole("heading", { level: 1, name: "sessions-cache" }),
        ).toBeVisible();
      }
      await waitFor(() => expect(cards()).toEqual(expected));
      // The old tab bar and section rail are gone.
      expect(screen.queryByRole("button", { name: "Overview" })).toBeNull();
      expect(screen.queryByRole("navigation")).toBeNull();
    },
  );

  it("/keyvalue/red-main/plan opens the plan chooser with no page heading (w3/127)", async () => {
    await renderKeyValuePages(ROUTES, "/keyvalue/red-main/plan");

    expect(
      await screen.findByRole("heading", { level: 1, name: "sessions-cache" }),
    ).toBeVisible();
    await waitFor(() => expect(cards()).toEqual(["plan"]));
    expect(screen.queryByRole("heading", { level: 2 })).toBeNull();
  });

  it("draws the plan chooser's own pending frame while the layout loads /plan (w3/127)", async () => {
    await renderDatastorePendingFrame("keyValue", "/keyvalue/red-main/plan");

    await waitFor(() =>
      expect(
        document.querySelector('[data-route-skeleton="keyvalue-plan"]'),
      ).not.toBeNull(),
    );
    expect(screen.queryByRole("heading", { level: 2 })).toBeNull();
  });

  it.each([
    ["metadata", "metadata"],
    ["networking", "networking"],
    ["danger-zone", "danger-zone"],
    ["plan", "plan"],
    // Render's Upgrade instance link names the plan card #compute.
    ["compute", "plan"],
    // The Observability page's Overrides row (w6/m1099).
    ["service-log-stream", "service-log-stream"],
  ])("scrolls an Info link's #%s to its card", async (anchor, card) => {
    // A Scale workspace, whose Info carries the Log Stream section.
    streams.eligibility = { canDrop: true, canRedirect: true };
    const scrolled: string[] = [];
    const spy = vi
      .spyOn(Element.prototype, "scrollIntoView")
      .mockImplementation(function (this: Element) {
        scrolled.push(this.id);
      });
    try {
      const router = await renderKeyValuePages(
        ROUTES,
        `/keyvalue/red-main/info#${anchor}`,
      );
      // The router scrolls to a hash it can find as it navigates; the
      // layout scrolls again once the instance's cards render.
      await waitFor(() => expect(scrolled.at(-1)).toBe(card));
      expect(new Set(scrolled)).toEqual(new Set([card]));
      expect(router.state.location.pathname).toBe("/keyvalue/red-main/info");
      expect(router.state.location.hash).toBe(anchor);
    } finally {
      spy.mockRestore();
    }
  });
});

// w6/m1099: Render's Key Value page draws its Log Stream section after the
// Networking card, when the workspace's plan allows an override.
describe("a Key Value instance's Log Stream section (w6/m1099)", () => {
  const WITH_SECTION = [
    "details",
    "maxmemory-policy",
    "persistence-mode",
    "plan",
    "connections",
    "networking",
    "log-stream:red-main",
    "danger-zone",
  ];

  it.each([
    ["Scale", { canDrop: true, canRedirect: true }, WITH_SECTION],
    ["Pro", { canDrop: true, canRedirect: false }, WITH_SECTION],
    ["Hobby", { canDrop: false, canRedirect: false }, INFO],
  ])(
    "on %s, Info holds the section its plan allows",
    async (_plan, eligibility, expected) => {
      streams.eligibility = eligibility;
      await renderKeyValuePages(ROUTES, "/keyvalue/red-main/info");

      await waitFor(() => expect(cards()).toEqual(expected));
    },
  );
});

// w3/m675 + w3/133: every header-bearing page carries Render's header: the
// KEY VALUE eyebrow, the name and plan badge opening Info's plan card
// (Render's `/info#compute`), plus "Upgrade your instance" on Free, View docs
// and Connect, the Service ID row with a copy button, and no status badge
// (docs/render-artifacts/key-value.md § Header). Logs and Metrics have none
// (w3/128, below).
describe("a Key Value instance's header (w3/m675, w3/133)", () => {
  const PAGES = ["", "/info", "/plan"];

  it.each(PAGES)(
    "/keyvalue/red-main%s carries Render's header",
    async (page) => {
      catalog.current = [{ id: "starter", name: "Starter" }];
      await renderKeyValuePages(ROUTES, `/keyvalue/red-main${page}`);

      const heading = await screen.findByRole("heading", {
        level: 1,
        name: "sessions-cache",
      });
      const header = heading.closest<HTMLElement>(".border-b")!;
      // Eyebrow, Service ID row and copy button.
      expect(within(header).getByText("Key Value")).toBeVisible();
      expect(within(header).getByText("Service ID:")).toBeVisible();
      expect(within(header).getByText("red-main")).toBeVisible();
      expect(
        within(header).getByRole("button", { name: "Copy service ID" }),
      ).toBeEnabled();
      // Paid plan: badge links /info#compute, no "Upgrade your instance", no status badge.
      expect(
        within(header).getByRole("link", { name: "Starter" }),
      ).toHaveAttribute("href", "/keyvalue/red-main/info#compute");
      expect(
        within(header).queryByRole("link", { name: "Upgrade your instance" }),
      ).toBeNull();
      expect(within(header).queryByText("Available")).toBeNull();
      const docs = within(header).getByRole("link", { name: "View docs" });
      expect(docs).toHaveAttribute(
        "href",
        "https://bex.co/docs/platform/key-value",
      );
      expect(docs).toHaveAttribute("target", "_blank");
      expect(
        within(header).getByRole("button", { name: "Connect" }),
      ).toBeEnabled();
    },
  );

  it.each([
    ["by plan id", "free", [{ id: "free", name: "Free" }]],
    ["by catalogue name", "tier-0", [{ id: "tier-0", name: "Free" }]],
  ])(
    "adds 'Upgrade your instance' on a Free plan (%s), linking /info#compute",
    async (_case, plan, types) => {
      kv.plan = plan;
      catalog.current = types;
      await renderKeyValuePages(ROUTES, "/keyvalue/red-main/info");

      const upgrade = await screen.findByRole("link", {
        name: "Upgrade your instance",
      });
      expect(upgrade).toHaveAttribute(
        "href",
        "/keyvalue/red-main/info#compute",
      );
    },
  );

  it("connects a private instance's services, and sends the external URL to Networking", async () => {
    const user = userEvent.setup();
    const router = await renderKeyValuePages(ROUTES, "/keyvalue/red-main/plan");
    await user.click(await screen.findByRole("button", { name: "Connect" }));

    expect(await screen.findByText("redis://red-main:6379")).toBeVisible();
    expect(screen.getByText("Internal Redis URL")).toBeVisible();
    await user.click(screen.getByRole("tab", { name: "External" }));
    const panel = screen.getByRole("tabpanel", { name: "External" });
    expect(panel).toHaveTextContent(
      "External Redis URLExternal traffic not allowed. Add IP addresses in the Networking section.",
    );
    expect(within(panel).queryByText("Redis CLI Command")).toBeNull();

    await user.click(within(panel).getByRole("link", { name: "Networking" }));

    await waitFor(() =>
      expect(router.state.location.pathname).toBe("/keyvalue/red-main/info"),
    );
    expect(router.state.location.hash).toBe("networking");
  });

  it("offers a public instance's external URL and bex kv-cli", async () => {
    kv.public = true;
    const user = userEvent.setup();
    await renderKeyValuePages(ROUTES, "/keyvalue/red-main");
    await user.click(await screen.findByRole("button", { name: "Connect" }));
    await user.click(screen.getByRole("tab", { name: "External" }));

    expect(
      await screen.findByText("rediss://red-main:pw@red-main.kv.bex.co:6379"),
    ).toBeVisible();
    expect(
      screen.getByRole("group", { name: "Redis CLI Command" }),
    ).toHaveTextContent("bex kv-cli red-main");
  });

  it("disables Connect for a member who cannot reveal secrets", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({
        role: "VIEWER",
        canViewSensitive: false,
        reasonKey: (action) =>
          action === "can_view_sensitive"
            ? "capabilities.reasonCanViewSensitive"
            : undefined,
      }),
    );
    await renderKeyValuePages(ROUTES, "/keyvalue/red-main");

    expect(
      await screen.findByRole("button", { name: "Connect" }),
    ).toBeDisabled();
  });

  it.each([
    ["cold load", "starter", true],
    ["cached paid instance", "starter", false],
    ["cached Free instance", "free", false],
  ])(
    "reserves the ready header's rows and boxes while pending (%s)",
    async (_case, plan, coldPending) => {
      kv.plan = plan;
      catalog.current = [
        { id: plan, name: plan === "free" ? "Free" : "Starter" },
      ];
      await renderKeyValuePages(ROUTES, "/keyvalue/red-main");
      const ready = headerGeometry(
        (await screen.findByRole("heading", { level: 1 })).closest(
          ".border-b",
        )!,
      );
      document.body.innerHTML = "";

      kv.missing = coldPending;
      await renderDatastorePendingFrame("keyValue", "/keyvalue/red-main");
      const pending = headerGeometry(
        await waitFor(() => {
          const header = document.querySelector(
            '[data-skeleton-region="resource-header"]',
          );
          expect(header).not.toBeNull();
          return header!;
        }),
      );

      expect(pending).toEqual(ready);
      expect(ready.eyebrow.label).toBe("Key Value");
      expect(ready.serviceId.text).toBe("Service ID:red-main");
      expect(ready.serviceId.copySize).toBe("size-8");
    },
  );
});

// w3/128: Render's Key Value layout passes `hideResourceHeader` on its Logs
// and Metrics pages (the same hook the Postgres layout uses, w3/117), so the
// log explorer and the charts open at the page's top; the sidebar and the
// breadcrumb still name the instance. The pending frame leaves the header out
// too, so it opens where the ready page does.
describe("a Key Value instance's Logs and Metrics pages (w3/128)", () => {
  const resourceHeader = () =>
    document.querySelector('[data-skeleton-region="resource-header"]');

  it.each([
    ["logs", "Logs", ["logs"]],
    ["metrics", "Metrics", ["metrics"]],
  ])("/%s draws no Key Value header", async (page, heading, expected) => {
    catalog.current = [{ id: "starter", name: "Starter" }];
    await renderKeyValuePages(ROUTES, `/keyvalue/red-main/${page}`);

    // w3-routine/228: with DatastoreHeader omitted, the page heading promotes
    // to the sole `<h1>` so header-hidden routes keep a valid outline.
    const title = await screen.findByRole("heading", {
      level: 1,
      name: heading,
    });
    await waitFor(() => expect(cards()).toEqual(expected));
    expect(screen.getAllByRole("heading", { level: 1 })).toHaveLength(1);
    expect(
      screen.queryByRole("heading", { level: 2, name: heading }),
    ).toBeNull();
    expect(screen.queryByText("Key Value")).toBeNull();
    expect(screen.queryByText("sessions-cache")).toBeNull();
    expect(screen.queryByText("Service ID:")).toBeNull();
    expect(screen.queryByRole("link", { name: "Starter" })).toBeNull();
    expect(screen.queryByRole("link", { name: "View docs" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Connect" })).toBeNull();
    // The page's heading is the first thing in the scroller.
    const scroller = title.closest("[data-page-scroll]")!;
    expect(scroller.previousElementSibling).toBeNull();
  });

  it.each([
    ["logs", "Logs"],
    ["metrics", "Metrics"],
  ])(
    "/%s's pending frame draws no header frame either",
    async (page, heading) => {
      await renderDatastorePendingFrame(
        "keyValue",
        `/keyvalue/red-main/${page}`,
      );

      await waitFor(() =>
        expect(
          document.querySelector('[data-skeleton-region="active-page"]'),
        ).not.toBeNull(),
      );
      expect(resourceHeader()).toBeNull();
      expect(
        screen.getByRole("heading", { level: 1, name: heading }),
      ).toBeVisible();
      expect(
        document.querySelector('[data-route-skeleton="keyvalue-detail"]'),
      ).not.toBeNull();
    },
  );

  it.each(["", "/info", "/plan"])(
    "/keyvalue/red-main%s's pending frame keeps the header frame",
    async (page) => {
      await renderDatastorePendingFrame(
        "keyValue",
        `/keyvalue/red-main${page}`,
      );

      await waitFor(() => expect(resourceHeader()).not.toBeNull());
    },
  );

  // w3/173: the Logs loading frame reserves the stream status line only when
  // the URL names Live tail (`range=live` or Render's `r=live`).
  it.each([
    ["/keyvalue/red-main/logs", 1],
    ["/keyvalue/red-main/logs?range=live", 2],
    ["/keyvalue/red-main/logs?r=live", 2],
  ])(
    "%s's pending frame has %i element(s) in its log panel",
    async (href, expectedChildren) => {
      await renderDatastorePendingFrame("keyValue", href);

      const status = await waitFor(() => {
        const el = document.querySelector(
          '[data-skeleton-region="log-lines"] [role="status"]',
        );
        expect(el).not.toBeNull();
        return el!;
      });
      expect(status.children).toHaveLength(expectedChildren);
    },
  );
});
