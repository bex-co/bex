import { beforeEach, describe, expect, it, vi } from "vitest";
import type { ReactNode } from "react";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ApolloClient, ApolloLink, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { CombinedGraphQLErrors } from "@apollo/client/errors";
import { of } from "rxjs";
import { WorkspaceContext } from "@/features/workspaces/context/context";
import { BlueprintSyncPage } from "@/features/blueprints/pages/blueprint-sync-page";
import { manualEnvVarKey } from "@/features/blueprints/lib/manual-env-var";
import type { BlueprintSyncDetailView } from "@/features/blueprints/types";

vi.mock("@tanstack/react-router", () => ({
  Link: ({ to, children }: { to: string; children: ReactNode }) => (
    <a href={to}>{children}</a>
  ),
  Navigate: () => null,
}));

const managedSource = { id: "bsr-owned", type: "build_source", name: "owned" };
const BLUEPRINT = {
  id: "exs-1",
  name: "app",
  ownerId: "tea-1",
  resourceSuffix: "",
  repo: "https://github.com/bex-co/app",
  branch: "main",
  path: "render.yaml",
  autoSync: true,
  manifest: "",
  status: "active",
  lastSync: null,
  resources: [managedSource],
  createdAt: null,
  updatedAt: null,
};

vi.mock("@/features/blueprints/lib/blueprint-detail", () => ({
  useBlueprintDetail: () => ({ blueprint: BLUEPRINT, linkId: "exs-1" }),
}));

vi.mock("@/features/capabilities/hooks/use-capability-gate", () => ({
  useCapabilityGate: () => ({ denied: false, reason: undefined }),
}));

const approve = vi.fn(async () => undefined);

const waitingSync: BlueprintSyncDetailView = {
  id: "exe-wait",
  commitId: "1234567890abcdef1234567890abcdef12345678",
  commitMessage: "Add sync:false secrets",
  state: "created",
  startedAt: "2026-11-29T10:00:00Z",
  completedAt: null,
  errorMessage: null,
  note: null,
  actionsRecorded: true,
  actions: [
    {
      action: {
        operation: "create",
        kind: "service",
        name: "api",
        sourcePath: "services[0]",
        resourceId: null,
        changedFields: [],
        message: null,
      },
      state: "created",
    },
  ],
  errors: [],
  requiredManualEnvVars: [
    { serviceType: "web", serviceName: "api", key: "SENTRY_DSN" },
    { serviceType: "web", serviceName: "api", key: "SESSION_SECRET" },
  ],
};

// read is what useBlueprintSync answers: the waiting plan, unless a test
// replaces it.
let read: { sync: BlueprintSyncDetailView | null; error: Error | undefined } = {
  sync: waitingSync,
  error: undefined,
};

vi.mock("@/features/blueprints/hooks/use-blueprint-sync", () => ({
  useBlueprintSync: () => ({
    sync: read.sync,
    loading: false,
    error: read.error,
    refetch: vi.fn(),
    approving: false,
    approveError: null,
    approve,
  }),
}));

describe("BlueprintSyncPage workspace Build Sources", () => {
  function review(
    sources: (owner: string, cursor?: string) => ApolloLink.Result,
  ) {
    const requests: ApolloLink.Operation["variables"][] = [];
    const client = new ApolloClient({
      cache: new InMemoryCache(),
      link: new ApolloLink(({ variables }) => {
        requests.push(variables);
        return of(sources(variables.ownerId, variables.cursor));
      }),
    });
    const page = (currentWorkspaceId: string) => (
      <ApolloProvider client={client}>
        <WorkspaceContext.Provider
          value={{
            currentWorkspaceId,
            currentWorkspace: null,
            workspaces: [],
            setCurrentWorkspaceId: vi.fn(),
            loading: false,
            error: undefined,
            refetch: vi.fn(),
          }}
        >
          <BlueprintSyncPage syncId={waitingSync.id} />
        </WorkspaceContext.Provider>
      </ApolloProvider>
    );
    const { rerender } = render(page("tea-2"));
    return {
      requests,
      select: (workspace: string) => rerender(page(workspace)),
    };
  }

  const source = (ownerId: string, name: string, id: string) => ({
    __typename: "BuildSource",
    ownerId,
    name,
    id,
    cursor: id,
    projectId: null,
    createdAt: null,
    updatedAt: null,
    dataCenter: null,
    git: null,
    image: null,
    serviceLinks: [],
    latestBuild: null,
  });
  const row = waitingSync.actions[0];
  const shared = { ...row, action: { ...row.action, buildSource: "shared" } };

  beforeEach(() => {
    read = { sync: { ...waitingSync, actions: [shared] }, error: undefined };
  });

  it("waits for workspace adoption, pages once for the sync and drops the old links on switch", async () => {
    read.sync = {
      ...waitingSync,
      actions: [
        shared,
        { ...shared, action: { ...shared.action, name: "worker" } },
      ],
    };
    const { requests, select } = review((owner, cursor) => ({
      data: {
        buildSources: cursor
          ? [source(owner, "shared", "bsr-visible")]
          : [
              source("tea-2", "shared", "bsr-wrong"),
              ...Array.from({ length: 99 }, (_, i) =>
                source(owner, "source-" + i, "bsr-" + i),
              ),
            ],
      },
    }));
    expect(requests).toHaveLength(0);
    select("tea-1");
    await waitFor(() =>
      expect(screen.getAllByRole("link", { name: "shared" })).toHaveLength(2),
    );
    for (const link of screen.getAllByRole("link", { name: "shared" }))
      expect(link).toHaveAttribute("href", "/build-sources/bsr-visible");
    expect(requests).toEqual([
      { ownerId: "tea-1" },
      { ownerId: "tea-1", cursor: "bsr-98" },
    ]);
    select("tea-2");
    expect(screen.queryByRole("link", { name: "shared" })).toBeNull();
    expect(screen.getAllByText("shared", { selector: "strong" })).toHaveLength(
      2,
    );
    expect(requests).toHaveLength(2);
    expect(BLUEPRINT.resources).toEqual([managedSource]);
  });

  it("links a changed source while ignoring a same-name match from another workspace", async () => {
    read.sync = {
      ...waitingSync,
      actions: [
        shared,
        {
          ...row,
          action: {
            ...row.action,
            name: "worker",
            operation: "update",
            changedFields: [{ path: "buildSource", from: "owned", to: "next" }],
          },
        },
      ],
    };
    const { select } = review((owner) => ({
      data: {
        buildSources: [
          source("tea-2", "shared", "bsr-hidden"),
          source(owner, "next", "bsr-next"),
        ],
      },
    }));
    select("tea-1");
    expect(await screen.findByRole("link", { name: "next" })).toHaveAttribute(
      "href",
      "/build-sources/bsr-next",
    );
    expect(screen.getByText("shared").tagName).toBe("STRONG");
  });

  it("looks up the former source on unlink even when no create names it", async () => {
    read.sync = {
      ...waitingSync,
      actions: [
        {
          ...row,
          action: {
            ...row.action,
            operation: "update",
            changedFields: [{ path: "buildSource", from: "former", to: null }],
          },
        },
      ],
    };
    const { select } = review((owner) => ({
      data: { buildSources: [source(owner, "former", "bsr-old")] },
    }));
    select("tea-1");
    expect(await screen.findByRole("link", { name: "former" })).toHaveAttribute(
      "href",
      "/build-sources/bsr-old",
    );
  });

  it("keeps a denied lookup as bold text, even if the response carries data", async () => {
    const { requests, select } = review((owner) => ({
      data: { buildSources: [source(owner, "shared", "bsr-unreadable")] },
      errors: [{ message: "unavailable" }],
    }));
    select("tea-1");
    await waitFor(() => expect(requests).toHaveLength(1));
    expect(screen.getByText("shared").tagName).toBe("STRONG");
    expect(screen.getByRole("button", { name: "Approve" })).toBeInTheDocument();
  });

  it("skips unrecorded, unrelated and already managed sources", () => {
    read.sync = { ...waitingSync, actionsRecorded: false, actions: [shared] };
    const { requests, select } = review(() => ({ data: { buildSources: [] } }));
    select("tea-1");
    read.sync = waitingSync;
    select("tea-1");
    read.sync = {
      ...waitingSync,
      actions: [{ ...row, action: { ...row.action, buildSource: "owned" } }],
    };
    select("tea-1");
    expect(screen.getByRole("link", { name: "owned" })).toHaveAttribute(
      "href",
      "/build-sources/bsr-owned",
    );
    expect(requests).toHaveLength(0);
  });
});

describe("BlueprintSyncPage ApproveSync secret inputs (w6/196)", () => {
  const [dsnKey, sessionKey] =
    waitingSync.requiredManualEnvVars.map(manualEnvVarKey);

  beforeEach(() => {
    approve.mockClear();
    read = { sync: waitingSync, error: undefined };
  });

  it("approves a new service without secret fields when the plan asks for none", async () => {
    read.sync = { ...waitingSync, requiredManualEnvVars: [] };
    const user = userEvent.setup();
    render(<BlueprintSyncPage syncId="exe-wait" />);

    expect(screen.queryByLabelText(/api: /)).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Approve" }));
    expect(approve).toHaveBeenCalledWith({});
  });

  it("reveals on focus/hover, masks on blur, toggles visibility, generates random values, and submits them", async () => {
    const user = userEvent.setup();
    render(<BlueprintSyncPage syncId="exe-wait" />);

    const dsnInput = screen.getByLabelText(
      "api: SENTRY_DSN",
    ) as HTMLInputElement;
    const secretInput = screen.getByLabelText(
      "api: SESSION_SECRET",
    ) as HTMLInputElement;
    const approveBtn = screen.getByRole("button", { name: "Approve" });

    expect(dsnInput).toHaveAttribute("type", "password");

    // Typing reveals while focused, hides Generate, and masks again on blur.
    await user.type(dsnInput, "https://key@sentry.example/1");
    expect(dsnInput).toHaveAttribute("type", "text");
    expect(
      screen.queryByRole("button", {
        name: "Generate value for api: SENTRY_DSN",
      }),
    ).not.toBeInTheDocument();

    await user.tab();
    expect(dsnInput).toHaveAttribute("type", "password");

    // Toggle button focused by Tab: Space reveals and clicking Hide masks.
    const showDsn = screen.getByRole("button", {
      name: "Show api: SENTRY_DSN",
    });
    expect(showDsn).toHaveFocus();
    await user.keyboard(" ");
    expect(dsnInput).toHaveAttribute("type", "text");
    await user.click(
      screen.getByRole("button", { name: "Hide api: SENTRY_DSN" }),
    );
    expect(dsnInput).toHaveAttribute("type", "password");

    // Hovering reveals and unhovering masks.
    await user.hover(dsnInput);
    expect(dsnInput).toHaveAttribute("type", "text");
    await user.unhover(dsnInput);
    expect(dsnInput).toHaveAttribute("type", "password");

    // Clicking Generate fills a non-empty random value and hides Generate.
    const generateSecret = screen.getByRole("button", {
      name: "Generate value for api: SESSION_SECRET",
    });
    await user.click(generateSecret);
    expect(secretInput.value.length).toBeGreaterThanOrEqual(32);
    expect(
      screen.queryByRole("button", {
        name: "Generate value for api: SESSION_SECRET",
      }),
    ).not.toBeInTheDocument();

    // Values remain in component memory only, never in URL or history state.
    expect(window.location.href).not.toContain("sentry.example");
    expect(JSON.stringify(window.history.state)).not.toContain(
      "sentry.example",
    );
    expect(JSON.stringify(window.history.state)).not.toContain(
      secretInput.value,
    );

    expect(approveBtn).toBeEnabled();
    await user.click(approveBtn);
    expect(approve).toHaveBeenCalledWith({
      [dsnKey]: "https://key@sentry.example/1",
      [sessionKey]: secretInput.value,
    });
  });

  it("approves with an optional value left blank, and says what a blank does", async () => {
    const user = userEvent.setup();
    render(<BlueprintSyncPage syncId="exe-wait" />);
    const blankWarning = () =>
      screen.queryByText(/Blank values deploy as unset/);

    await user.type(screen.getByLabelText("api: SESSION_SECRET"), "typed");
    expect(blankWarning()).toBeInTheDocument();
    const dsn = screen.getByLabelText("api: SENTRY_DSN");
    expect(dsn).not.toBeRequired();
    await user.type(dsn, "x");
    expect(blankWarning()).not.toBeInTheDocument();
    await user.clear(dsn);
    expect(blankWarning()).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Approve" }));
    expect(approve).toHaveBeenCalledWith({
      [dsnKey]: "",
      [sessionKey]: "typed",
    });
  });

  // w8-routine/607: a file can give a build source and a service one name.
  it("gives a build source and a service of one name each its own value", async () => {
    const required = ["buildSource", "web"].map((serviceType) => ({
      serviceType,
      serviceName: "shared",
      key: "TOKEN",
    }));
    read.sync = { ...waitingSync, requiredManualEnvVars: required };
    const user = userEvent.setup();
    render(<BlueprintSyncPage syncId="exe-wait" />);
    const ofSource = screen.getByLabelText("build source shared: TOKEN");
    const ofService = screen.getByLabelText("shared: TOKEN");

    await user.type(ofSource, "for the build");
    expect(ofService).toHaveValue("");
    await user.type(ofService, "for the service");
    expect(ofSource).toHaveValue("for the build");

    await user.click(screen.getByRole("button", { name: "Approve" }));
    expect(approve).toHaveBeenCalledWith({
      [manualEnvVarKey(required[0])]: "for the build",
      [manualEnvVarKey(required[1])]: "for the service",
    });
  });
});

// w34-routine/245: bex-api answers a plan a newer plan replaced, or one left
// waiting 24 hours, not found. Its page says the sync is gone and links
// Syncs, where the newest plan is, and offers no Approve.
describe("BlueprintSyncPage for a plan that is gone", () => {
  it("shows the not-found state linking Syncs, with no Approve", () => {
    read = {
      sync: null,
      error: new CombinedGraphQLErrors({
        data: { blueprintSync: null },
        errors: [
          {
            message: "Blueprint sync not found",
            extensions: { code: "NOT_FOUND" },
          },
        ],
      }),
    };
    render(<BlueprintSyncPage syncId="exe-wait" />);

    expect(
      screen.getByText(
        /A planned sync is deleted once a newer plan replaces it/,
      ),
    ).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Go to Syncs" })).toHaveAttribute(
      "href",
      "/blueprints/$blueprintId/syncs",
    );
    expect(
      screen.queryByRole("button", { name: "Approve" }),
    ).not.toBeInTheDocument();
  });
});

// w10/m1021 (ADR128): a plan waiting for approval says once where the regions
// its file names run; a file naming none says nothing of regions.
describe("BlueprintSyncPage regions", () => {
  const falkenstein = { id: "fsn1", name: "Falkenstein, Germany" };
  const regions = [
    { region: "oregon", dataCenter: falkenstein },
    { region: "virginia", dataCenter: falkenstein },
  ];

  it("says once that a waiting plan's regions run in Falkenstein, Germany", () => {
    read = { sync: { ...waitingSync, regions }, error: undefined };
    render(<BlueprintSyncPage syncId="exe-wait" />);
    expect(
      screen
        .getAllByTestId("blueprint-regions-note")
        .map((line) => line.textContent),
    ).toEqual([
      "region: oregon and virginia in this file run in bex's data center in Falkenstein, Germany.",
    ]);
  });

  it("says nothing of regions for a plan whose file names none", () => {
    read = { sync: { ...waitingSync, regions: [] }, error: undefined };
    render(<BlueprintSyncPage syncId="exe-wait" />);
    expect(screen.queryByTestId("blueprint-regions-note")).toBeNull();
    expect(screen.getByRole("button", { name: "Approve" })).toBeInTheDocument();
  });
});

vi.mock("@/features/blueprints/hooks/use-blueprint-file-at-commit", () => ({
  useBlueprintFileAtCommit: () => ({ manifest: null }),
}));

it("keeps a draft only for the same waiting review", async () => {
  read = { sync: waitingSync, error: undefined };
  const user = userEvent.setup();
  const page = render(<BlueprintSyncPage syncId={waitingSync.id} />);
  const input = () => screen.getByLabelText("api: SENTRY_DSN");
  await user.type(input(), "draft");
  read.sync = { ...waitingSync, note: "refreshed" };
  page.rerender(<BlueprintSyncPage syncId={waitingSync.id} />);
  expect(input()).toHaveValue("draft");
  read.sync = { ...waitingSync, id: "exe-new" };
  page.rerender(<BlueprintSyncPage syncId="exe-new" />);
  expect(input()).toHaveValue("");
});

it("shows the action refusal once while keeping separate file errors", () => {
  const row = waitingSync.actions[0]!;
  const refusal = {
    code: "",
    error: "quota reached",
    line: 0,
    column: 0,
    path: "",
  };
  read = {
    sync: {
      ...waitingSync,
      state: "error",
      errorMessage: refusal.error,
      actions: [
        { ...row, state: "success" },
        {
          action: { ...row.action, name: "worker" },
          state: "error",
          message: refusal.error,
        },
      ],
      errors: [
        refusal,
        { ...refusal, error: "invalid setting", line: 3, path: "services[1]" },
      ],
    },
    error: undefined,
  };
  render(<BlueprintSyncPage syncId={waitingSync.id} />);
  expect(screen.getByTestId("blueprint-sync-actions")).toHaveTextContent(
    "quota reached",
  );
  expect(screen.getAllByText("quota reached")).toHaveLength(1);
  expect(screen.getByTestId("blueprint-sync-errors")).toHaveTextContent(
    "invalid setting",
  );
  expect(screen.queryByRole("button", { name: "Approve" })).toBeNull();
});

// w8-routine/601: the page of a sync that waits for approval said nothing of
// what its plan warned about.
describe("BlueprintSyncPage warnings", () => {
  const warning = {
    code: "",
    error: `"prefix" does nothing here; the variable gets the service's host`,
    path: "services[1].envVars[0].fromService.prefix",
    line: 13,
    column: 11,
  };

  it("lists each at its line, and the plan can still be approved", () => {
    read = {
      sync: { ...waitingSync, requiredManualEnvVars: [], warnings: [warning] },
      error: undefined,
    };
    render(<BlueprintSyncPage syncId={waitingSync.id} />);

    const warnings = screen.getByRole("status");
    expect(warnings).toHaveTextContent("Blueprint file has warnings");
    expect(warnings).toHaveTextContent(
      `line 13, column 11 · ${warning.path}${warning.error}`,
    );
    expect(screen.queryByTestId("blueprint-sync-errors")).toBeNull();
    expect(screen.getByRole("button", { name: "Approve" })).toBeEnabled();
  });

  it("keeps them apart from the errors of the sync that failed", () => {
    read = {
      sync: {
        ...waitingSync,
        state: "error",
        errors: [{ ...warning, error: "a worker requires a paid plan" }],
        warnings: [warning],
      },
      error: undefined,
    };
    render(<BlueprintSyncPage syncId={waitingSync.id} />);

    const errors = screen.getByTestId("blueprint-sync-errors");
    expect(errors).toHaveTextContent("There was a problem syncing");
    expect(errors).not.toHaveTextContent("does nothing here");
    expect(screen.getByRole("status")).toHaveTextContent("does nothing here");
  });

  it("says nothing of warnings for a file with none", () => {
    read = { sync: { ...waitingSync, warnings: [] }, error: undefined };
    render(<BlueprintSyncPage syncId={waitingSync.id} />);

    expect(screen.queryByRole("status")).toBeNull();
    expect(screen.queryByText("Blueprint file has warnings")).toBeNull();
  });
});
