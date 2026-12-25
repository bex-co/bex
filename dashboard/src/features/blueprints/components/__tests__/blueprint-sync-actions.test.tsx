import { describe, expect, it, vi } from "vitest";
import type { ReactNode } from "react";
import { render, screen } from "@testing-library/react";
import { BlueprintSyncActions } from "@/features/blueprints/components/blueprint-sync-actions";
import type {
  BlueprintResource,
  BlueprintSyncAction,
} from "@/features/blueprints/types";

vi.mock("@tanstack/react-router", () => ({
  Link: ({
    to,
    children,
    className,
  }: {
    to: string;
    children: ReactNode;
    className?: string;
  }) => (
    <a href={to} className={className}>
      {children}
    </a>
  ),
}));

const makeAction = (
  overrides: Partial<BlueprintSyncAction["action"]>,
  state = "created",
  message?: string,
): BlueprintSyncAction => ({
  action: {
    operation: "create",
    kind: "service",
    name: "api",
    sourcePath: "#/services/0",
    resourceId: null,
    changedFields: null,
    message: null,
    ...overrides,
  },
  state,
  message,
});

describe("BlueprintSyncActions (w3/m719)", () => {
  it("words create actions by service type and resource kind, with paid plan in parentheses and build source", () => {
    const resources: BlueprintResource[] = [
      { id: "bsr-shared", name: "shared-src", type: "build_source" },
    ];
    render(
      <BlueprintSyncActions
        state="created"
        actionsRecorded
        hasErrors={false}
        resources={resources}
        actions={[
          makeAction({
            kind: "service",
            serviceType: "web_service",
            name: "api",
            plan: "starter",
            buildSource: "shared-src",
          }),
          makeAction({
            kind: "service",
            serviceType: "private_service",
            name: "internal",
            plan: "standard",
          }),
          makeAction({
            kind: "service",
            serviceType: "background_worker",
            name: "jobs",
            plan: "free",
          }),
          makeAction({
            kind: "service",
            serviceType: "cron_job",
            name: "nightly",
            plan: "starter",
          }),
          makeAction({
            kind: "service",
            serviceType: "static_site",
            name: "docs",
          }),
          makeAction({
            kind: "postgres",
            name: "orders-db",
            plan: "basic-256mb",
          }),
          makeAction({
            kind: "key_value",
            name: "cache-kv",
            plan: "starter",
          }),
          makeAction({ kind: "build_source", name: "new-src" }),
          makeAction({ kind: "env_var_group", name: "shared-env" }),
          makeAction({
            kind: "environment",
            project: "acme",
            name: "production",
          }),
        ]}
      />,
    );

    const items = screen.getAllByRole("listitem").map((el) => el.textContent);
    expect(items).toEqual([
      "Create web service api using build source shared-src (Starter)",
      "Create private service internal (Standard)",
      "Create background worker jobs",
      "Create cron job nightly (Starter)",
      "Create static site docs",
      "Create database orders-db (Basic-256mb)",
      "Create Key Value cache-kv (Starter)",
      "Create build source new-src",
      "Create environment group shared-env",
      "Create environment acme / production",
    ]);

    // Existing build source is linked; not-yet-created resources are bold (no link).
    expect(screen.getByRole("link", { name: "shared-src" })).toHaveAttribute(
      "href",
      "/build-sources/bsr-shared",
    );
    expect(screen.queryByRole("link", { name: "api" })).toBeNull();
  });

  it("links shared sources on create, change and unlink without treating them as managed", () => {
    const change = (from: string, to: string) =>
      makeAction({
        operation: "update",
        changedFields: [{ path: "buildSource", from, to }],
      });
    render(
      <BlueprintSyncActions
        state="created"
        actionsRecorded
        hasErrors={false}
        resources={[
          { type: "build_source", name: "managed", id: "bsr-managed" },
        ]}
        workspaceSourceIds={
          new Map([
            ["shared", "bsr-shared"],
            ["former", "bsr-former"],
            ["managed", "bsr-other"],
          ])
        }
        actions={[
          makeAction({ buildSource: "shared" }),
          change("managed", "shared"),
          change("former", ""),
          change("shared", "managed"),
          change("former", "missing"),
          makeAction({ kind: "build_source", name: "shared" }),
        ]}
      />,
    );
    expect(
      screen.getAllByRole("link").map((link) => link.getAttribute("href")),
    ).toEqual([
      "/build-sources/bsr-shared",
      "/build-sources/bsr-shared",
      "/build-sources/bsr-former",
      "/build-sources/bsr-managed",
    ]);
    expect(screen.getByText("missing").tagName).toBe("STRONG");
    expect(
      screen.getByText("shared", { selector: "strong" }),
    ).toBeInTheDocument();
  });

  it("links every existing resource kind to its detail page", () => {
    const resources: BlueprintResource[] = [
      { id: "srv-web", name: "web", type: "web_service" },
      { id: "srv-site", name: "docs", type: "static_site" },
      { id: "dpg-1", name: "db", type: "postgres" },
      { id: "red-1", name: "kv", type: "key_value" },
      { id: "evg-1", name: "shared", type: "environment_group" },
      { id: "bsr-1", name: "src", type: "build_source" },
    ];
    render(
      <BlueprintSyncActions
        state="success"
        actionsRecorded
        hasErrors={false}
        resources={resources}
        actions={[
          makeAction(
            { kind: "service", serviceType: "web_service", name: "web" },
            "success",
          ),
          makeAction(
            { kind: "service", serviceType: "static_site", name: "docs" },
            "success",
          ),
          makeAction({ kind: "postgres", name: "db" }, "success"),
          makeAction({ kind: "key_value", name: "kv" }, "success"),
          makeAction({ kind: "env_var_group", name: "shared" }, "success"),
          makeAction({ kind: "build_source", name: "src" }, "success"),
        ]}
      />,
    );

    expect(screen.getByRole("link", { name: "web" })).toHaveAttribute(
      "href",
      "/services/srv-web",
    );
    expect(screen.getByRole("link", { name: "docs" })).toHaveAttribute(
      "href",
      "/static/srv-site",
    );
    expect(screen.getByRole("link", { name: "db" })).toHaveAttribute(
      "href",
      "/databases/dpg-1",
    );
    expect(screen.getByRole("link", { name: "kv" })).toHaveAttribute(
      "href",
      "/keyvalue/red-1",
    );
    expect(screen.getByRole("link", { name: "shared" })).toHaveAttribute(
      "href",
      "/env-groups/evg-1",
    );
    expect(screen.getByRole("link", { name: "src" })).toHaveAttribute(
      "href",
      "/build-sources/bsr-1",
    );
  });

  // w34-routine/628: a disk that only grows leaves the mount path out of from
  // and to; the sync's page keeps Render's sentence, for a plan stored before
  // that too.
  it.each([
    {
      plan: "current",
      field: {
        path: "disk",
        diskChange: {
          from: { name: "d", mountPath: "/data", sizeGB: 5 },
          to: { name: "d", mountPath: "/data", sizeGB: 500 },
        },
      },
    },
    { plan: "older", field: { path: "disk", from: "/data", to: "/data" } },
  ])(
    "keeps Render's disk sentence for a grown disk ($plan plan)",
    ({ field }) => {
      render(
        <BlueprintSyncActions
          state="success"
          actionsRecorded
          hasErrors={false}
          actions={[
            makeAction(
              {
                operation: "update",
                kind: "service",
                serviceType: "web_service",
                name: "api",
                changedFields: [field],
              },
              "success",
            ),
          ]}
        />,
      );
      expect(screen.getByRole("listitem")).toHaveTextContent(
        /^Update disk on web service api to be mounted at \/data$/,
      );
    },
  );

  it("splits multi-field updates into Render per-field sentences and drops redundant project beside environment", () => {
    render(
      <BlueprintSyncActions
        state="error"
        actionsRecorded
        hasErrors={false}
        actions={[
          makeAction(
            {
              operation: "update",
              kind: "service",
              serviceType: "web_service",
              name: "api",
              resourceId: "srv-api",
              changedFields: [
                { path: "autoDeployTrigger", from: "commit", to: "checksPass" },
                { path: "plan", from: "starter", to: "standard" },
                { path: "maxShutdownDelaySeconds", from: "30", to: "60" },
                { path: "disk", from: "", to: "/var/data" },
                {
                  path: "scaling",
                  from: "",
                  to: "CPU: 70%, Instances: 1-3",
                },
                {
                  path: "environment",
                  from: "acme / dev",
                  to: "acme / prod",
                },
                { path: "project" },
                { path: "envVars" },
              ],
            },
            "error",
            "quota exceeded",
          ),
          makeAction(
            {
              operation: "update",
              kind: "postgres",
              name: "orders-db",
              resourceId: "dpg-1",
              changedFields: [
                { path: "diskSizeGB", from: "5", to: "20" },
                { path: "highAvailability", from: "false", to: "true" },
                {
                  path: "storageAutoscalingEnabled",
                  from: "true",
                  to: "false",
                },
                { path: "connectionPool", from: "false", to: "true" },
              ],
            },
            "success",
          ),
          makeAction(
            {
              operation: "update",
              kind: "environment",
              project: "acme",
              name: "prod",
              changedFields: [
                {
                  path: "networking.isolation",
                  from: "unisolated",
                  to: "isolated",
                },
                {
                  path: "permissions.protection",
                  from: "unprotected",
                  to: "protected",
                },
              ],
            },
            "success",
          ),
          makeAction(
            {
              operation: "detach",
              kind: "service",
              serviceType: "background_worker",
              name: "old-worker",
              resourceId: "srv-old",
            },
            "success",
          ),
          makeAction(
            {
              operation: "detach",
              kind: "env_var_group",
              name: "shared-cfg",
              resourceId: "evg-old",
            },
            "success",
          ),
        ]}
      />,
    );

    const items = screen.getAllByRole("listitem").map((el) => el.textContent);
    expect(items).toEqual([
      "Update web service api auto-deploy-trigger setting to checksPass",
      "Update web service api plan to standard",
      "Update web service api max shutdown delay to 60 seconds",
      "Add disk to web service api mounted at /var/data",
      "Add autoscaling to web service api · CPU: 70%, Instances: 1-3",
      "Update web service api environment from acme / dev to acme / prod",
      "Update environment variables for web service apiquota exceeded",
      "Update database orders-db disk size from 5 GB to 20 GB",
      "Enable high availability on database orders-db",
      "Disable storage autoscaling on database orders-db",
      "Enable connection pooling on database orders-db",
      "Update environment acme / prod to isolated",
      "Update environment acme / prod to protected",
      "Stop managing background worker old-workerIt keeps running and may incur charges.",
      "Stop managing environment group shared-cfgIt keeps running and may incur charges.",
    ]);
    expect(screen.getByRole("link", { name: "shared-cfg" })).toHaveAttribute(
      "href",
      "/env-groups/evg-old",
    );
  });

  it.each([
    ["enabled", "Enable maintenance mode on web service api"],
    [
      "uri:https://status.example.com/new",
      "Update maintenance mode URI on web service api to https://status.example.com/new",
    ],
    ["uri:", "Use the default maintenance page for web service api"],
  ])(
    "shows a single maintenance change for %s in a stored plan",
    (to, expected) => {
      render(
        <BlueprintSyncActions
          state="success"
          actionsRecorded
          hasErrors={false}
          actions={[
            makeAction(
              {
                operation: "update",
                serviceType: "web_service",
                changedFields: [{ path: "maintenanceMode", to }],
              },
              "success",
            ),
            makeAction(
              { operation: "noop", serviceType: "web_service" },
              "success",
            ),
          ]}
        />,
      );
      expect(screen.getByRole("listitem").textContent).toBe(expected);
    },
  );

  it.each([
    [
      "https://status.example.com/new",
      "Update maintenance mode URI on web service api to https://status.example.com/new",
    ],
    ["", "Use the default maintenance page for web service api"],
  ])(
    "keeps both maintenance edits under one service state and error (page %s)",
    (to, page) => {
      const message = "Service update failed";
      render(
        <BlueprintSyncActions
          state="error"
          actionsRecorded
          hasErrors
          actions={[
            makeAction(
              {
                operation: "update",
                serviceType: "web_service",
                resourceId: "srv-api",
                changedFields: [
                  {
                    path: "maintenanceMode",
                    from: "enabled",
                    to: "disabled",
                    maintenanceUriChange: {
                      from: "https://status.example.com/old",
                      to,
                    },
                  },
                ],
              },
              "error",
              message,
            ),
          ]}
        />,
      );
      const item = screen.getByRole("listitem");
      expect(item).toHaveTextContent(
        "Disable maintenance mode on web service api",
      );
      expect(item).toHaveTextContent(page);
      expect(item).not.toHaveTextContent("https://status.example.com/old");
      expect(screen.getByRole("img", { name: "Error" })).toBeInTheDocument();
      expect(screen.getByText(message)).toBeInTheDocument();
      expect(screen.getAllByRole("link", { name: "api" })).toHaveLength(2);
    },
  );

  it.each([
    ["created", "Awaiting approval"],
    ["success", "Success"],
    ["error", "Error"],
  ])(
    "keeps replica sentences in one %s field under the database",
    (state, label) => {
      const message = "The database update failed";
      render(
        <BlueprintSyncActions
          state={state}
          actionsRecorded
          hasErrors={state === "error"}
          actions={[
            makeAction(
              {
                operation: "update",
                kind: "postgres",
                name: "orders",
                resourceId: "dpg-orders",
                changedFields: [
                  { path: "diskSizeGB", from: "10", to: "15" },
                  {
                    path: "readReplicas",
                    replicaChanges: {
                      removed: ["west", "east"],
                      added: ["reporting", "analytics"],
                    },
                  },
                ],
              },
              state,
              message,
            ),
          ]}
        />,
      );
      const items = screen.getAllByRole("listitem");
      expect(items).toHaveLength(2);
      expect(items[0]).toHaveTextContent(
        "Update database orders disk size from 10 GB to 15 GB",
      );
      expect(items[1]).toHaveTextContent(
        /Remove read replica west from orders.*Remove read replica east from orders.*Add read replica reporting to orders.*Add read replica analytics to orders/,
      );
      expect(screen.getAllByRole("img", { name: label })).toHaveLength(2);
      const links = screen.getAllByRole("link");
      expect(links).toHaveLength(5);
      for (const link of links)
        expect(link).toHaveAttribute("href", "/databases/dpg-orders");
      expect(screen.queryAllByText(message)).toHaveLength(
        state === "error" ? 1 : 0,
      );
    },
  );

  it("shows every removal on clear and a generic label on a historical record", () => {
    const update = { operation: "update", kind: "postgres" };
    render(
      <BlueprintSyncActions
        state="success"
        actionsRecorded
        hasErrors={false}
        actions={[
          makeAction(
            {
              ...update,
              name: "orders",
              changedFields: [
                {
                  path: "readReplicas",
                  replicaChanges: { removed: ["east", "west"], added: [] },
                },
              ],
            },
            "success",
          ),
          makeAction(
            {
              ...update,
              name: "legacy",
              changedFields: [{ path: "readReplicas" }],
            },
            "success",
          ),
        ]}
      />,
    );
    const items = screen.getAllByRole("listitem");
    expect(items[0]).toHaveTextContent(
      /Remove read replica east from orders.*Remove read replica west from orders/,
    );
    expect(items[0]).not.toHaveTextContent("Add read replica");
    expect(items[1]).toHaveTextContent("Update database legacy read replicas");
  });

  it("renders pre-t002 legacy sync actions without serviceType or field values cleanly", () => {
    render(
      <BlueprintSyncActions
        state="success"
        actionsRecorded
        hasErrors={false}
        actions={[
          makeAction(
            { operation: "create", kind: "service", name: "legacy" },
            "success",
          ),
          makeAction(
            {
              operation: "update",
              kind: "postgres",
              name: "legacy-db",
              changedFields: [{ path: "plan" }],
            },
            "success",
          ),
        ]}
      />,
    );

    const items = screen.getAllByRole("listitem").map((el) => el.textContent);
    expect(items).toEqual([
      "Create service legacy",
      "Update database legacy-db plan",
    ]);
  });

  it("words Render's Associate sentence for each kind, linking the existing resource (w36/m950)", () => {
    render(
      <BlueprintSyncActions
        state="created"
        actionsRecorded
        hasErrors={false}
        actions={[
          makeAction({
            operation: "associate",
            kind: "service",
            serviceType: "web_service",
            name: "web",
            resourceId: "srv-web",
          }),
          makeAction({
            operation: "associate",
            kind: "postgres",
            name: "db",
            resourceId: "dpg-1",
          }),
          makeAction({
            operation: "associate",
            kind: "key_value",
            name: "kv",
            resourceId: "red-1",
          }),
          makeAction({
            operation: "associate",
            kind: "build_source",
            name: "src",
            resourceId: "bsr-1",
          }),
          makeAction({
            operation: "associate",
            kind: "env_var_group",
            name: "shared",
            resourceId: "evg-1",
          }),
        ]}
      />,
    );

    const items = screen.getAllByRole("listitem").map((el) => el.textContent);
    expect(items).toEqual([
      "Associate web service web with this Blueprint",
      "Associate database db with this Blueprint",
      "Associate Key Value kv with this Blueprint",
      "Associate build source src with this Blueprint",
      "Associate environment group shared with this Blueprint",
    ]);
    for (const [name, href] of [
      ["web", "/services/srv-web"],
      ["db", "/databases/dpg-1"],
      ["kv", "/keyvalue/red-1"],
      ["src", "/build-sources/bsr-1"],
      ["shared", "/env-groups/evg-1"],
    ]) {
      expect(screen.getByRole("link", { name })).toHaveAttribute("href", href);
    }
  });

  it("reads an update that also associates its resource as the association, then the update (w36/m950)", () => {
    render(
      <BlueprintSyncActions
        state="created"
        actionsRecorded
        hasErrors={false}
        actions={[
          makeAction({
            operation: "update",
            associate: true,
            kind: "service",
            serviceType: "web_service",
            name: "api",
            resourceId: "srv-api",
            changedFields: [{ path: "plan", from: "free", to: "starter" }],
          }),
        ]}
      />,
    );

    const items = screen.getAllByRole("listitem").map((el) => el.textContent);
    expect(items).toEqual([
      "Associate web service api with this Blueprint",
      "Update web service api plan to starter",
    ]);
  });

  it("shows each service change with its parent's state and only one failure", () => {
    render(
      <BlueprintSyncActions
        state="error"
        actionsRecorded
        hasErrors
        resources={[
          { id: "evg-shared", type: "environment_group", name: "shared" },
        ]}
        actions={[
          makeAction(
            {
              operation: "update",
              associate: true,
              serviceType: "web_service",
              resourceId: "srv-api",
              changedFields: [
                { path: "plan", to: "starter" },
                {
                  path: "envVars",
                  envChanges: {
                    addedGroups: ["shared"],
                    created: ["ADDED", "TOKEN"],
                    updated: ["APP_ENV"],
                    released: [],
                    partial: false,
                  },
                },
              ],
            },
            "error",
            "Update failed",
          ),
        ]}
      />,
    );
    const items = screen.getAllByRole("listitem");
    expect(items.map((el) => el.textContent)).toEqual([
      "Associate web service api with this Blueprint",
      "Update web service api plan to starter",
      "Add environment group shared to web service api",
      "Create environment variable with key ADDED for web service api",
      "Create environment variable with key TOKEN for web service api",
      "Update environment variable with key APP_ENV for web service apiUpdate failed",
    ]);
    expect(screen.getAllByRole("img", { name: "Error" })).toHaveLength(6);
    expect(screen.getByRole("link", { name: "shared" })).toHaveAttribute(
      "href",
      "/env-groups/evg-shared",
    );
    expect(screen.getAllByRole("link", { name: "api" })).toHaveLength(6);
    expect(screen.getByText("TOKEN").tagName).toBe("CODE");
  });

  it("distinguishes retained variables from uncertain writes and a group update", () => {
    render(
      <BlueprintSyncActions
        state="created"
        actionsRecorded
        hasErrors={false}
        actions={[
          makeAction({
            operation: "update",
            changedFields: [
              {
                path: "envVars",
                envChanges: {
                  addedGroups: [],
                  created: [],
                  updated: [],
                  released: ["KEPT"],
                  partial: true,
                },
              },
            ],
          }),
          makeAction({
            operation: "update",
            kind: "env_var_group",
            name: "shared",
            changedFields: [{ path: "envVars" }],
          }),
        ]}
      />,
    );
    expect(screen.getAllByRole("listitem").map((el) => el.textContent)).toEqual(
      [
        "Stop managing KEPT and keep it on service api",
        "Environment variables may change for service api",
        "Update environment group shared",
      ],
    );
  });

  it("reads the env writes a plan names for a service and a build source as their environment variables row (w36/m952)", () => {
    render(
      <BlueprintSyncActions
        state="created"
        actionsRecorded
        hasErrors={false}
        actions={[
          makeAction({
            operation: "update",
            kind: "service",
            serviceType: "web_service",
            name: "api",
            resourceId: "srv-api",
            changedFields: [{ path: "envVars" }],
            message:
              "adds environment group shared; creates environment variable SESSION_SECRET",
          }),
          makeAction({
            operation: "update",
            kind: "build_source",
            name: "mono",
            resourceId: "bsr-1",
            changedFields: [{ path: "git.envVars" }],
            message: "creates environment variable TOKEN",
          }),
        ]}
      />,
    );

    const items = screen.getAllByRole("listitem").map((el) => el.textContent);
    expect(items).toEqual([
      "Update environment variables for web service api",
      "Update environment variables for build source mono",
    ]);
  });
});

// w2/m1124: a failed sync with nothing to show says to contact support, as a link.
describe("BlueprintSyncActions failed sync with no actions", () => {
  it("links support beside the critical line", () => {
    render(
      <BlueprintSyncActions
        state="error"
        actionsRecorded
        hasErrors={false}
        actions={[]}
      />,
    );
    expect(screen.getByRole("alert")).toHaveTextContent(
      "If you continue to see this error, contact support.",
    );
    expect(
      screen.getByRole("link", { name: "contact support" }),
    ).toHaveAttribute("href", "mailto:support@bex.co");
  });
});
