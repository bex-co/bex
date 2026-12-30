import { describe, expect, it } from "vitest";
import type { EnvironmentView } from "@/features/environments/hooks/use-environments";
import { managesProtectedResource } from "@/features/blueprints/lib/protected-source";

function environment(
  protectedStatus: string,
  members: Partial<
    Pick<
      EnvironmentView,
      "serviceIds" | "databaseIds" | "keyValueIds" | "envGroupIds"
    >
  >,
): EnvironmentView {
  return {
    id: `evm-${protectedStatus}`,
    projectId: "prj-1",
    name: protectedStatus,
    ownerId: "tea-ws1",
    createdAt: null,
    serviceIds: [],
    databaseIds: [],
    keyValueIds: [],
    envGroupIds: [],
    protectedStatus,
    networkIsolationEnabled: false,
    ipAllowListEntries: [],
    ...members,
  };
}

const environments = [
  environment("protected", {
    serviceIds: ["srv-prod"],
    databaseIds: ["dpg-prod"],
    keyValueIds: ["red-prod"],
    envGroupIds: ["evg-prod"],
  }),
  environment("unprotected", {
    serviceIds: ["srv-staging"],
    databaseIds: ["dpg-staging"],
    envGroupIds: ["evg-staging"],
  }),
];

describe("managesProtectedResource", () => {
  it.each([
    ["a service", { id: "srv-prod", name: "web", type: "web_service" }],
    ["a cron job", { id: "srv-prod", name: "job", type: "cron_job" }],
    ["a Postgres", { id: "dpg-prod", name: "db", type: "postgres" }],
    ["a Key Value", { id: "red-prod", name: "kv", type: "key_value" }],
    [
      "an environment group",
      { id: "evg-prod", name: "env", type: "environment_group" },
    ],
  ])("counts %s in a protected environment", (_, resource) => {
    expect(
      managesProtectedResource(
        [{ id: "srv-staging", name: "api", type: "web_service" }, resource],
        environments,
        [],
      ),
    ).toBe(true);
  });

  it("does not count resources elsewhere, or an id another kind shares", () => {
    expect(
      managesProtectedResource(
        [
          { id: "srv-staging", name: "api", type: "web_service" },
          { id: "dpg-staging", name: "db", type: "postgres" },
          { id: "srv-ungrouped", name: "worker", type: "background_worker" },
          { id: "dpg-prod", name: "db", type: "key_value" },
          { id: "srv-prod", name: "mono", type: "build_source" },
        ],
        environments,
        [],
      ),
    ).toBe(false);
    expect(managesProtectedResource(null, environments, [])).toBe(false);
  });

  // bex-api's requireSourceAdmin counts a managed environment group that a
  // protected service links (GroupProtectedLink), whatever the group's own
  // environment: that service runs with its variables.
  it.each([
    ["no service", [], false],
    ["an unprotected service", ["srv-staging"], false],
    ["a service in no environment", ["srv-loose"], false],
    ["a protected service", ["srv-prod"], true],
    ["services of both kinds", ["srv-staging", "srv-prod"], true],
  ])("reads an environment group linked to %s", (_, serviceLinks, expected) => {
    const groups = [{ id: "evg-staging", serviceLinks }];
    const managed = (id: string) => [
      { id: "srv-staging", name: "api", type: "web_service" },
      { id, name: "env", type: "environment_group" },
    ];
    expect(
      managesProtectedResource(managed("evg-staging"), environments, groups),
    ).toBe(expected);
    // Another group's links say nothing about this one.
    expect(
      managesProtectedResource(managed("evg-other"), environments, groups),
    ).toBe(false);
  });
});
