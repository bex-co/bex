import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/services/components/service-environment-editor", () => ({
  ServiceEnvironmentEditor: ({
    service,
    externalUrlScope,
    datastoreUrlScope,
  }: {
    service?: { suspended?: boolean } | null;
    externalUrlScope?: { ownerId: string; region: string };
    datastoreUrlScope?: object;
  }) => (
    <div>
      {/* Environment Variables and Secret Files. */}
      <div data-slot="card" />
      <div data-slot="card" />
      environment editor{service?.suspended ? " (suspended)" : ""}
      {externalUrlScope ? (
        <output aria-label="External URL scope">
          {JSON.stringify(externalUrlScope)}
        </output>
      ) : null}
      {datastoreUrlScope ? (
        <output aria-label="Datastore URL scope">
          {JSON.stringify(datastoreUrlScope)}
        </output>
      ) : null}
    </div>
  ),
}));
const createGroup = vi.fn();
const refetch = vi.fn().mockResolvedValue([]);
const scopeState = {
  ownerId: "tea-a",
  ready: true,
  loading: false,
  error: undefined as Error | undefined,
  retry: vi.fn(),
  environments: [] as Array<{ id: string; name: string }>,
  serviceEnvironmentById: new Map<string, string>(),
};
vi.mock("@/features/env-groups/hooks/use-env-group-scope-index", () => ({
  useEnvGroupScopeIndex: () => scopeState,
}));
vi.mock(
  "@/features/env-groups/hooks/use-env-groups",
  async (importOriginal) => ({
    ...(await importOriginal<
      typeof import("@/features/env-groups/hooks/use-env-groups")
    >()),
    useEnvGroups: () => ({
      groups: [],
      loading: false,
      error: undefined,
      refetch,
    }),
  }),
);
vi.mock("@/features/env-groups/hooks/use-env-group-mutations", () => ({
  useEnvGroupMutations: () => ({ createGroup, busy: false }),
}));
vi.mock("@/features/services/hooks/use-env-vars", () => ({
  useEnvVarKeys: () => ({ keys: [] }),
  useRevealEnvVar: () => vi.fn(),
}));
vi.mock("@/features/services/hooks/use-secret-files", () => ({
  useSecretFileNames: () => ({ names: [] }),
  useRevealSecretFile: () => vi.fn(),
}));
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useNavigate: () => vi.fn(),
}));
const useServer = vi.fn();
vi.mock("@/features/services/hooks/use-server", () => ({
  useServer: (...args: unknown[]) => useServer(...args),
}));

import { ServiceEnvPage } from "@/features/services/components/service-env-page";
import { ServiceEnvironmentSkeleton } from "@/features/services/components/service-environment-skeleton";
import { expectSameSections } from "@/test/page-sections";

// w4/409: the detail header already gives the page its one h1 (the service
// name); the Environment tab's own title is a section heading.
describe("ServiceEnvPage heading structure", () => {
  it("leaves the tab's title to the layout and adds no h1", () => {
    useServer.mockReturnValue({
      service: { id: "srv-1", name: "qa-service", environmentId: "env-qa" },
      loading: false,
      refetch,
    });
    const { container } = render(<ServiceEnvPage serviceId="srv-1" />);
    // The detail layout's tab heading names the page (one h2 per tab);
    // the page itself opens with its description.
    expect(
      screen.queryByRole("heading", { level: 2, name: "Environment" }),
    ).toBeNull();
    expect(
      screen.getByText(
        "Everything this service reads at runtime. Values stay masked until you reveal one.",
      ),
    ).toBeInTheDocument();
    expect(container.querySelectorAll("h1")).toHaveLength(0);
  });
});

// A static site has no runtime: only its builds read the values
// (w3-routine/267).
describe("ServiceEnvPage introduction", () => {
  it.each([
    [
      "static_site",
      "Everything this site's builds read. Values stay masked until you reveal one.",
    ],
    [
      "web_service",
      "Everything this service reads at runtime. Values stay masked until you reveal one.",
    ],
  ])("says what reads a %s's values", (type, text) => {
    useServer.mockReturnValue({ service: { id: "srv-1", type } });
    render(<ServiceEnvPage serviceId="srv-1" />);
    expect(screen.getByText(/^Everything this/)).toHaveTextContent(text);
  });
});

// What the button copies, and that it links nothing, is
// env-groups-panel-create.test.tsx (w6/211).
describe("ServiceEnvPage group creation", () => {
  // The groups card holds the page's one Create environment group; a second
  // one above the variables was removed so they lead on a phone.
  it("offers Create environment group once, in the groups card", () => {
    useServer.mockReturnValue({
      service: { id: "srv-1", name: "qa-service", environmentId: "env-qa" },
      loading: false,
      refetch,
    });
    render(<ServiceEnvPage serviceId="srv-1" />);
    expect(
      screen.getAllByRole("button", { name: "Create environment group" }),
    ).toHaveLength(1);
  });
});

const NOTICE =
  "Saved changes aren't live yet. Use a standard deploy to apply them.";

// This page lists saved values. Save only, cancellation, rollback and a restart
// of that release can leave them different from the running configuration.
describe("ServiceEnvPage undeployed-changes notice", () => {
  beforeEach(() => useServer.mockReset());

  // w4/398: the notice lives in the shared service header only; the env
  // route does not print its own copy above the editor.
  it("does not repeat the header's undeployed-changes notice", () => {
    useServer.mockReturnValue({ service: { undeployedChanges: true } });
    render(<ServiceEnvPage serviceId="srv-1" />);
    expect(screen.queryByText(NOTICE)).not.toBeInTheDocument();
    expect(screen.getByText("environment editor")).toBeInTheDocument();
  });

  it("says nothing on an ordinary service, or before the service loads", () => {
    useServer.mockReturnValue({ service: { undeployedChanges: false } });
    const { unmount } = render(<ServiceEnvPage serviceId="srv-1" />);
    expect(screen.queryByText(NOTICE)).not.toBeInTheDocument();
    unmount();

    useServer.mockReturnValue({ service: null });
    render(<ServiceEnvPage serviceId="srv-1" />);
    expect(screen.queryByText(NOTICE)).not.toBeInTheDocument();
  });

  it("reads the layout's cached document without starting its own poll", () => {
    useServer.mockReturnValue({ service: null });
    render(<ServiceEnvPage serviceId="srv-1" />);
    // A second polling consumer drifts into separate round trips (use-server.ts);
    // the detail layout owns the cadence.
    expect(useServer).toHaveBeenCalledWith("srv-1", { poll: false });
  });

  it("never prints the notice itself, whatever the flag does", () => {
    useServer.mockReturnValue({ service: { undeployedChanges: false } });
    const { rerender } = render(<ServiceEnvPage serviceId="srv-1" />);
    expect(screen.queryByText(NOTICE)).not.toBeInTheDocument();

    useServer.mockReturnValue({ service: { undeployedChanges: true } });
    rerender(<ServiceEnvPage serviceId="srv-1" />);
    expect(screen.queryByText(NOTICE)).not.toBeInTheDocument();
  });
});

// w4/m234: the page hands the editor the service's suspension from its cached
// read, so the deploying save modes are gated without a second query, and the
// pending notice says to resume first.
describe("ServiceEnvPage on a suspended service", () => {
  it("gates the editor and says to resume before deploying", () => {
    useServer.mockReturnValue({
      service: {
        id: "srv-1",
        name: "qa-service",
        environmentId: "env-qa",
        suspended: true,
        undeployedChanges: true,
      },
      loading: false,
      refetch,
    });
    render(<ServiceEnvPage serviceId="srv-1" />);
    expect(
      screen.getByText("environment editor (suspended)"),
    ).toBeInTheDocument();
    // The resume-first notice is the shared header's (w4/398); the route
    // prints no status of its own.
    expect(screen.queryByRole("status")).not.toBeInTheDocument();
  });
});

// w1/m699: the editor checks variables for a datastore's External URL in the
// service's own workspace, whatever region it names (w10/066); the region marks
// a service's editor. A static site has no runtime to connect from, and a
// service whose region or workspace is not known yet gets none.
describe("ServiceEnvPage External URL scope", () => {
  beforeEach(() => useServer.mockReset());

  it("hands the editor the service's workspace and region", () => {
    useServer.mockReturnValue({
      service: { id: "srv-1", type: "web_service", region: "oregon" },
      ownerId: "tea-a",
    });
    render(<ServiceEnvPage serviceId="srv-1" />);
    expect(
      screen.getByRole("status", { name: "External URL scope" }),
    ).toHaveTextContent(JSON.stringify({ ownerId: "tea-a", region: "oregon" }));
  });

  it("hands none for a static site, a service with no region, or before the owner is known", () => {
    for (const read of [
      {
        service: { id: "srv-1", type: "static_site", region: "oregon" },
        ownerId: "tea-a",
      },
      {
        service: { id: "srv-1", type: "web_service", region: "" },
        ownerId: "tea-a",
      },
      {
        service: { id: "srv-1", type: "web_service", region: "oregon" },
        ownerId: null,
      },
      { service: null, ownerId: null },
    ]) {
      useServer.mockReturnValue(read);
      const { unmount } = render(<ServiceEnvPage serviceId="srv-1" />);
      expect(screen.getByText("environment editor")).toBeInTheDocument();
      expect(
        screen.queryByRole("status", { name: "External URL scope" }),
      ).toBeNull();
      unmount();
    }
  });
});

// w4/m1190: Render's Add variable menu offers Datastore URL when the service
// has a region and is not a static site, which covers web services, private
// services, background workers and cron jobs. The scope carries the service's
// environment, whose isolation picks what it reaches, and its data center,
// which picks each datastore's URL.
describe("ServiceEnvPage Datastore URL scope", () => {
  beforeEach(() => useServer.mockReset());

  it("hands a web service, private service, worker or cron job its workspace, environment and data center", () => {
    for (const type of [
      "web_service",
      "private_service",
      "background_worker",
      "cron_job",
    ]) {
      useServer.mockReturnValue({
        service: {
          id: "srv-1",
          type,
          region: "oregon",
          environmentId: "evm-stage",
          dataCenter: { id: "fsn1", name: "Falkenstein, Germany" },
        },
        ownerId: "tea-a",
      });
      const { unmount } = render(<ServiceEnvPage serviceId="srv-1" />);
      expect(
        screen.getByRole("status", { name: "Datastore URL scope" }),
      ).toHaveTextContent(
        JSON.stringify({
          ownerId: "tea-a",
          environmentId: "evm-stage",
          dataCenterId: "fsn1",
        }),
      );
      unmount();
    }
  });

  it("hands a service in no environment none to isolate it", () => {
    useServer.mockReturnValue({
      service: { id: "srv-1", type: "web_service", region: "frankfurt" },
      ownerId: "tea-a",
    });
    render(<ServiceEnvPage serviceId="srv-1" />);
    expect(
      screen.getByRole("status", { name: "Datastore URL scope" }),
    ).toHaveTextContent(
      JSON.stringify({
        ownerId: "tea-a",
        environmentId: null,
        dataCenterId: null,
      }),
    );
  });

  it("hands none for a static site, a service with no region, or before the owner is known", () => {
    for (const read of [
      {
        service: { id: "srv-1", type: "static_site", region: "oregon" },
        ownerId: "tea-a",
      },
      {
        service: { id: "srv-1", type: "web_service", region: "" },
        ownerId: "tea-a",
      },
      {
        service: { id: "srv-1", type: "web_service", region: "oregon" },
        ownerId: null,
      },
      { service: null, ownerId: null },
    ]) {
      useServer.mockReturnValue(read);
      const { unmount } = render(<ServiceEnvPage serviceId="srv-1" />);
      expect(screen.getByText("environment editor")).toBeInTheDocument();
      expect(
        screen.queryByRole("status", { name: "Datastore URL scope" }),
      ).toBeNull();
      unmount();
    }
  });
});

// w27/m1141: the page and its frame draw one list of sections, whatever the
// service.
describe("the Environment page and its loading frame", () => {
  it.each([
    ["a web service", { type: "web_service" }],
    ["a private service", { type: "private_service" }],
    ["a worker", { type: "background_worker" }],
    ["a cron job", { type: "cron_job" }],
    ["a static site", { type: "static_site" }],
    ["an image-backed service", { type: "web_service", runtime: "image" }],
    ["a suspended service", { type: "web_service", suspended: true }],
    ["a Free service", { type: "web_service", plan: "free" }],
    ["a service not loaded yet", null],
  ])("draw the same sections for %s", (_, service) => {
    useServer.mockReturnValue({
      service: service && { id: "srv-1", name: "qa-service", ...service },
      loading: service == null,
      refetch,
    });
    const page = render(<ServiceEnvPage serviceId="srv-1" />);
    const frame = render(<ServiceEnvironmentSkeleton />);
    expect(expectSameSections(page.container, frame.container)).toEqual([
      "description",
      "environment-editor (2 cards)",
      "environment-groups",
    ]);
  });
});
