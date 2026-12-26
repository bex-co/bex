import { describe, it, expect } from "vitest";
import { render, screen } from "@testing-library/react";
import { BlueprintPlanSummary } from "../blueprint-plan-summary";
import type { BlueprintPreviewPlan } from "../../types";

const plan: BlueprintPreviewPlan = {
  mode: "state_aware",
  services: ["new-api"],
  databases: [],
  keyValue: [],
  envGroups: [],
  syncFalseVars: [],
  totalActions: 2,
  actions: [
    {
      operation: "create",
      kind: "service",
      name: "new-api",
      sourcePath: "services[0]",
      resourceId: null,
      changedFields: [],
      message: null,
    },
    {
      operation: "detach",
      kind: "service",
      name: "old-api",
      sourcePath: "",
      resourceId: "srv-old",
      changedFields: [],
      message: null,
    },
  ],
};

describe("BlueprintPlanSummary detachment", () => {
  it("shows both the new service and the running resource leaving management", () => {
    render(<BlueprintPlanSummary plan={plan} pricing={null} />);
    expect(screen.getByText("new-api")).toBeInTheDocument();
    expect(screen.getByText("old-api")).toBeInTheDocument();
    expect(screen.getByText("srv-old")).toBeInTheDocument();
    expect(
      screen.getByText("Resources will stop being managed"),
    ).toBeInTheDocument();
    expect(
      screen.getByText(
        "These resources remain running and may continue to incur charges. This Blueprint will no longer manage them.",
      ),
    ).toBeInTheDocument();
  });
  it("leaves create-only previews without a detachment warning", () => {
    render(
      <BlueprintPlanSummary
        plan={{
          ...plan,
          actions: plan.actions!.filter(
            (action) => action.operation !== "detach",
          ),
        }}
        pricing={null}
      />,
    );
    expect(screen.getByText("new-api")).toBeInTheDocument();
    expect(
      screen.queryByText("Resources will stop being managed"),
    ).not.toBeInTheDocument();
  });
});

function action(
  operation: string,
  name: string,
  extra: Partial<NonNullable<BlueprintPreviewPlan["actions"]>[number]> = {},
) {
  return {
    operation,
    kind: "service",
    name,
    sourcePath: `services[${name}]`,
    resourceId: null,
    changedFields: [],
    message: null,
    ...extra,
  };
}

// w4/m138: the backend classifies each resource (create / update / noop /
// detach); the summary must show that, and count only real changes.
describe("BlueprintPlanSummary operations", () => {
  it("says there are no changes when every action is a no-op", () => {
    render(
      <BlueprintPlanSummary
        plan={{
          ...plan,
          totalActions: 1,
          actions: [
            action("noop", "static-site", { resourceId: "srv-static" }),
          ],
        }}
        pricing={null}
      />,
    );
    expect(
      screen.getByText(
        "Blueprint file parsed successfully — no changes. Every resource already matches this file.",
      ),
    ).toBeInTheDocument();
    expect(screen.queryByText(/resource.* to sync|will change/)).toBeNull();
    expect(screen.getByText("No change")).toBeInTheDocument();
    expect(screen.getByText("static-site")).toBeInTheDocument();
  });

  it("labels create, update (with changed field paths), and no-change distinctly, counting only changes", () => {
    render(
      <BlueprintPlanSummary
        plan={{
          ...plan,
          totalActions: 3,
          actions: [
            action("noop", "cache", { kind: "key_value" }),
            action("update", "api", {
              changedFields: [
                { path: "services[0].plan" },
                { path: "services[0].envVars" },
              ],
            }),
            action("create", "worker"),
          ],
        }}
        pricing={null}
      />,
    );
    expect(
      screen.getByText(
        "Blueprint file parsed successfully — 2 resources will change.",
      ),
    ).toBeInTheDocument();
    const rows = screen.getAllByRole("listitem");
    // Creates first, then updates, then what is already in place.
    expect(rows.map((row) => row.textContent)).toEqual([
      "CreateworkerService",
      "UpdateapiServiceChanges: services[0].plan, services[0].envVars",
      "No changecacheKey Value",
    ]);
  });

  // w36/m950: an existing resource no Blueprint manages is associated, and
  // counts as a change, since approving the plan brings it under this one.
  it("labels associations after updates, and an update that also associates", () => {
    render(
      <BlueprintPlanSummary
        plan={{
          ...plan,
          totalActions: 3,
          actions: [
            action("associate", "cache", { kind: "key_value" }),
            action("update", "api", {
              associate: true,
              changedFields: [{ path: "plan" }],
            }),
            action("noop", "db", { kind: "postgres" }),
          ],
        }}
        pricing={null}
      />,
    );
    expect(
      screen.getByText(
        "Blueprint file parsed successfully — 2 resources will change.",
      ),
    ).toBeInTheDocument();
    expect(
      screen.getAllByRole("listitem").map((row) => row.textContent),
    ).toEqual([
      "UpdateAssociateapiServiceChanges: plan",
      "AssociatecacheKey Value",
      "No changedbPostgres",
    ]);
  });

  it("names the service writes before approval without repeating the planner message", () => {
    render(
      <BlueprintPlanSummary
        pricing={null}
        plan={{
          ...plan,
          actions: [
            action("update", "api", {
              kind: "service",
              message:
                "creates environment variable TOKEN; replaces the running image nginx:1.24 with the declared nginx:1.27",
              changedFields: [
                { path: "image", from: "nginx:1.24", to: "nginx:1.27" },
                {
                  path: "envVars",
                  envChanges: {
                    addedGroups: ["shared"],
                    created: ["TOKEN"],
                    updated: ["APP_ENV"],
                    released: [],
                    partial: true,
                  },
                },
              ],
            }),
          ],
        }}
      />,
    );
    const item = screen.getByRole("listitem");
    expect(item).toHaveTextContent(
      /Add environment group shared to service api.*Create environment variable with key TOKEN for service api.*Update environment variable with key APP_ENV for service api/,
    );
    expect(item).toHaveTextContent(
      "Update image for service api from nginx:1.24 to nginx:1.27",
    );
    expect(item.textContent?.match(/TOKEN/g)).toHaveLength(1);
  });

  // w34-routine/644, w34-routine/650: the variables' sentences replace the
  // planner message, so what a rollback runs is named beside them.
  it.each([
    {
      message: "replaces the running build bld-1 with bld-2",
      change: { path: "build", from: "bld-1", to: "bld-2" },
      sentence: "Update build for service api from bld-1 to bld-2",
    },
    {
      message:
        "replaces the running commit 1a2b3c4 with the latest commit on main",
      change: { path: "commit", from: "1a2b3c4d5e6f", to: "main" },
      sentence:
        "Update commit for service api from 1a2b3c4 to the latest on main",
    },
  ])(
    "keeps the replaced $change.path beside the variables a sync writes",
    ({ message, change, sentence }) => {
      render(
        <BlueprintPlanSummary
          pricing={null}
          plan={{
            ...plan,
            actions: [
              action("update", "api", {
                kind: "service",
                message: `creates environment variable TOKEN; ${message}`,
                changedFields: [
                  change,
                  {
                    path: "envVars",
                    envChanges: {
                      addedGroups: [],
                      created: ["TOKEN"],
                      updated: [],
                      released: [],
                      partial: false,
                    },
                  },
                ],
              }),
            ],
          }}
        />,
      );
      const item = screen.getByRole("listitem");
      expect(item).toHaveTextContent(
        "Create environment variable with key TOKEN for service api",
      );
      expect(item).toHaveTextContent(sentence);
    },
  );

  it("shows the maintenance toggle and page under one path before approval", () => {
    render(
      <BlueprintPlanSummary
        pricing={null}
        plan={{
          ...plan,
          actions: [
            action("update", "api", {
              kind: "service",
              serviceType: "web_service",
              changedFields: [
                {
                  path: "maintenanceMode",
                  from: "disabled",
                  to: "enabled",
                  maintenanceUriChange: {
                    from: "",
                    to: "https://status.example.com/new",
                  },
                },
              ],
            }),
          ],
        }}
      />,
    );
    const item = screen.getByRole("listitem");
    expect(item.textContent?.match(/maintenanceMode/g)).toHaveLength(1);
    expect(item).toHaveTextContent(
      "Enable maintenance mode on web service api",
    );
    expect(item).toHaveTextContent(
      "Update maintenance mode URI on web service api to https://status.example.com/new",
    );
  });

  // w34-routine/628: a disk can only grow, so the review states the sizes, not
  // only that "disk" changes.
  it.each([
    {
      part: "size",
      field: {
        diskChange: {
          from: { name: "d", mountPath: "/data", sizeGB: 5 },
          to: { name: "d", mountPath: "/data", sizeGB: 500 },
        },
      },
      lines: ["Update web service api disk size from 5 GB to 500 GB"],
    },
    {
      part: "name",
      field: {
        diskChange: {
          from: { name: "d", mountPath: "/data", sizeGB: 5 },
          to: { name: "e", mountPath: "/data", sizeGB: 5 },
        },
      },
      lines: ["Rename disk on web service api from d to e"],
    },
    {
      part: "every part",
      field: {
        from: "/data",
        to: "/srv",
        diskChange: {
          from: { name: "d", mountPath: "/data", sizeGB: 5 },
          to: { name: "e", mountPath: "/srv", sizeGB: 6 },
        },
      },
      lines: [
        "Update disk on web service api to be mounted at /srv",
        "Update web service api disk size from 5 GB to 6 GB",
        "Rename disk on web service api from d to e",
      ],
    },
    {
      part: "new disk",
      field: {
        to: "/data",
        diskChange: {
          from: null,
          to: { name: "d", mountPath: "/data", sizeGB: 5 },
        },
      },
      lines: ["Add disk to web service api mounted at /data"],
    },
  ])("states what changes about a disk: $part", ({ field, lines }) => {
    render(
      <BlueprintPlanSummary
        pricing={null}
        plan={{
          ...plan,
          actions: [
            action("update", "api", {
              kind: "service",
              serviceType: "web_service",
              changedFields: [{ path: "disk", ...field }],
            }),
          ],
        }}
      />,
    );
    const item = screen.getByRole("listitem");
    expect(item).toHaveTextContent("Changes: disk");
    expect(
      [...item.querySelectorAll("p:last-of-type > span")].map(
        (line) => line.textContent,
      ),
    ).toEqual(lines);
  });

  it("lists replica removals before additions alongside the changed fields", () => {
    render(
      <BlueprintPlanSummary
        pricing={null}
        plan={{
          ...plan,
          actions: [
            action("update", "orders", {
              kind: "postgres",
              changedFields: [
                { path: "diskSizeGB" },
                {
                  path: "readReplicas",
                  replicaChanges: { removed: ["east"], added: ["reporting"] },
                },
              ],
            }),
          ],
        }}
      />,
    );
    const item = screen.getByRole("listitem");
    expect(item).toHaveTextContent("Changes: diskSizeGB, readReplicas");
    expect(item).toHaveTextContent(
      /Remove read replica east from orders.*Add read replica reporting to orders/,
    );
  });

  // w8/376: an env group plans as an update only when a declared variable
  // differs, so its row reads like any other update.
  it("lists an env group's changed variables, and shows a refused action's reason", () => {
    render(
      <BlueprintPlanSummary
        plan={{
          ...plan,
          actions: [
            action("update", "shared", {
              kind: "env_var_group",
              changedFields: [{ path: "envVarGroups[0].envVars" }],
            }),
            action("error", "db", {
              kind: "postgres",
              message: "plan cannot shrink storage",
            }),
          ],
        }}
        pricing={null}
      />,
    );
    expect(
      screen.getByText("Changes: envVarGroups[0].envVars"),
    ).toBeInTheDocument();
    expect(screen.queryByText(/write-only/)).not.toBeInTheDocument();
    expect(screen.getByText("Can't apply")).toBeInTheDocument();
    expect(screen.getByText("plan cannot shrink storage")).toBeInTheDocument();
  });

  // w4/m418: a sync that replaces a running image override says so.
  it("shows an update's message, such as the image override it replaces", () => {
    render(
      <BlueprintPlanSummary
        plan={{
          ...plan,
          totalActions: 1,
          actions: [
            action("update", "web", {
              changedFields: [{ path: "envVars" }, { path: "image" }],
              message:
                "replaces the running image docker.io/library/busybox:1.37 with the declared docker.io/library/busybox:1.36",
            }),
          ],
        }}
        pricing={null}
      />,
    );
    expect(screen.getByText("Changes: envVars, image")).toBeInTheDocument();
    expect(
      screen.getByText(
        "replaces the running image docker.io/library/busybox:1.37 with the declared docker.io/library/busybox:1.36",
      ),
    ).toBeInTheDocument();
  });

  it("labels a build source and the git fields its update changes", () => {
    render(
      <BlueprintPlanSummary
        plan={{
          ...plan,
          totalActions: 2,
          actions: [
            action("update", "mono", {
              kind: "build_source",
              changedFields: [{ path: "git.branch" }],
            }),
            action("create", "api"),
          ],
        }}
        pricing={null}
      />,
    );
    const rows = screen.getAllByRole("listitem");
    expect(rows.map((row) => row.textContent)).toEqual([
      "CreateapiService",
      "UpdatemonoBuild sourceChanges: git.branch",
    ]);
  });

  // w9/095: an environment's own settings plan as a change of the environment,
  // which the headline counts apart from the resources.
  it("labels an environment and counts it apart from the resources", () => {
    const environment = action("update", "production", {
      kind: "environment",
      resourceId: "evm-prod",
      changedFields: [{ path: "permissions.protection" }],
    });
    const { unmount } = render(
      <BlueprintPlanSummary
        plan={{
          ...plan,
          totalActions: 2,
          actions: [
            environment,
            action("noop", "web", { resourceId: "srv-web" }),
          ],
        }}
        pricing={null}
      />,
    );
    expect(
      screen.getByText(
        "Blueprint file parsed successfully — 1 environment will change.",
      ),
    ).toBeInTheDocument();
    const rows = screen.getAllByRole("listitem");
    expect(rows.map((row) => row.textContent)).toEqual([
      "UpdateproductionEnvironmentChanges: permissions.protection",
      "No changewebService",
    ]);
    unmount();

    render(
      <BlueprintPlanSummary
        plan={{
          ...plan,
          totalActions: 4,
          actions: [
            environment,
            action("create", "qa", { kind: "environment" }),
            action("create", "worker"),
            action("update", "api", { changedFields: [{ path: "plan" }] }),
          ],
        }}
        pricing={null}
      />,
    );
    expect(
      screen.getByText(
        "Blueprint file parsed successfully — 2 resources and 2 environments will change.",
      ),
    ).toBeInTheDocument();
  });

  it("falls back to name groups and totalActions when the plan has no actions", () => {
    render(
      <BlueprintPlanSummary
        plan={{ ...plan, actions: null, totalActions: 1 }}
        pricing={null}
      />,
    );
    expect(
      screen.getByText(
        "Blueprint file parsed successfully — 1 resource will change.",
      ),
    ).toBeInTheDocument();
    expect(screen.getByText("Services:")).toBeInTheDocument();
  });

  // w6/195: declared display names show on action rows, and per-service
  // prompts nest directly inside their service's Create row.
  it("shows action displayName and nests per-action prompts inside each create row", () => {
    render(
      <BlueprintPlanSummary
        plan={{
          ...plan,
          totalActions: 2,
          actions: [
            action("create", "pgadmin", { displayName: "pgAdmin" }),
            action("create", "worker"),
          ],
        }}
        pricing={null}
        promptIntro={<p>Enter secret values below</p>}
        promptFooter={<p>Blank values deploy as unset</p>}
        renderActionPrompts={(a) =>
          a.name === "pgadmin" ? (
            <div data-testid="pgadmin-prompts">PGADMIN_DEFAULT_PASSWORD</div>
          ) : null
        }
      />,
    );
    expect(screen.getByText("Enter secret values below")).toBeInTheDocument();
    expect(
      screen.getByText("Blank values deploy as unset"),
    ).toBeInTheDocument();
    const rows = screen.getAllByRole("listitem");
    expect(rows).toHaveLength(2);
    expect(rows[0]).toHaveTextContent("pgAdmin");
    expect(rows[0]).toHaveTextContent("PGADMIN_DEFAULT_PASSWORD");
    expect(rows[1]).toHaveTextContent("worker");
    expect(rows[1]).not.toHaveTextContent("PGADMIN_DEFAULT_PASSWORD");
  });
});

// w10/m1021 (ADR128): a file naming regions is accepted as before, and its
// plan says once where those resources run, from the regions the API lists.
describe("BlueprintPlanSummary regions", () => {
  const falkenstein = { id: "fsn1", name: "Falkenstein, Germany" };

  it("says once that the file's regions run in Falkenstein, Germany", () => {
    render(
      <BlueprintPlanSummary
        plan={{
          ...plan,
          regions: [
            { region: "oregon", dataCenter: falkenstein },
            { region: "virginia", dataCenter: falkenstein },
          ],
        }}
        pricing={null}
      />,
    );
    const lines = screen.getAllByTestId("blueprint-regions-note");
    expect(lines.map((line) => line.textContent)).toEqual([
      "region: oregon and virginia in this file run in bex's data center in Falkenstein, Germany.",
    ]);
    expect(
      Array.from(lines[0].querySelectorAll("code"), (code) => code.textContent),
    ).toEqual(["region: oregon", "virginia"]);
  });

  it("says nothing of regions for a file that names none", () => {
    const { rerender } = render(
      <BlueprintPlanSummary plan={{ ...plan, regions: [] }} pricing={null} />,
    );
    expect(screen.queryByTestId("blueprint-regions-note")).toBeNull();
    rerender(<BlueprintPlanSummary plan={plan} pricing={null} />);
    expect(screen.queryByTestId("blueprint-regions-note")).toBeNull();
  });
});
